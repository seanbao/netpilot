package mihomo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"

	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
)

const (
	ConnectProbeFailurePathUnavailable = "path_unavailable"
	ConnectProbeFailureTimeout         = "timeout"
	ConnectProbeFailureCanceled        = "canceled"
	ConnectProbeFailureRefused         = "connection_refused"
	ConnectProbeFailureCapacity        = "capacity_unavailable"
	ConnectProbeFailureConnect         = "connect_failed"

	maxConnectProbeCandidates = 2
	maxConnectProbeTagBytes   = 512
	maxConnectProbeHostBytes  = 253
	minConnectProbeTimeoutMS  = 100
	maxConnectProbeTimeoutMS  = 30_000
)

var ErrConnectProbeInput = errors.New("mihomo connect probe input is invalid")

// A DialContext implementation is expected to honor cancellation, but the
// process still caps abandoned native dials if a third-party adapter violates
// that contract. A retained slot is released only when that dial returns.
var connectProbeDialSlots = make(chan struct{}, maxConnectProbeCandidates)

type ConnectProbeResult struct {
	FailureCode string `json:"failure_code,omitempty"`
	LatencyMS   int64  `json:"latency_ms"`
	Success     bool   `json:"success"`
	Tag         string `json:"tag"`
}

type connectProbeRequest struct {
	Host    string
	Port    uint16
	Tags    []string
	Timeout time.Duration
}

type connectProbeLookup func(string) (C.Proxy, bool)

// ConnectProbePathsJSON establishes at most two candidate TCP tunnels and
// closes them without writing application bytes. Remote failures are returned
// as bounded codes; errors are reserved for invalid input or inactive runtime.
func ConnectProbePathsJSON(tagsJSON string, host string, port int32, timeoutMS int32) (string, error) {
	request, err := parseConnectProbeRequest(tagsJSON, host, port, timeoutMS)
	if err != nil {
		return "", err
	}
	state.mu.RLock()
	initialized := state.initialized
	configLoaded := state.configLoaded
	state.mu.RUnlock()
	if !initialized || !configLoaded {
		return "", errors.New("mihomo configuration is not active")
	}
	proxies := tunnel.Proxies()
	results, err := connectProbePaths(
		context.Background(),
		request.Tags,
		request.Host,
		request.Port,
		request.Timeout,
		func(tag string) (C.Proxy, bool) {
			proxy, ok := proxies[tag]
			return proxy, ok
		},
	)
	if err != nil {
		return "", err
	}
	payload, err := json.Marshal(results)
	if err != nil {
		return "", fmt.Errorf("encode Mihomo connect probe result: %w", err)
	}
	return string(payload), nil
}

func parseConnectProbeRequest(tagsJSON string, host string, port int32, timeoutMS int32) (connectProbeRequest, error) {
	var tags []string
	if err := json.Unmarshal([]byte(tagsJSON), &tags); err != nil ||
		len(tags) == 0 || len(tags) > maxConnectProbeCandidates {
		return connectProbeRequest{}, fmt.Errorf("%w: candidate tags must be a JSON array of one or two values", ErrConnectProbeInput)
	}
	seen := make(map[string]struct{}, len(tags))
	for _, tag := range tags {
		if !validConnectProbeTag(tag) {
			return connectProbeRequest{}, fmt.Errorf("%w: candidate tag is invalid", ErrConnectProbeInput)
		}
		if _, duplicate := seen[tag]; duplicate {
			return connectProbeRequest{}, fmt.Errorf("%w: candidate tags are duplicated", ErrConnectProbeInput)
		}
		seen[tag] = struct{}{}
	}
	host, ok := canonicalConnectProbeHost(host)
	if !ok || port <= 0 || port > 65_535 ||
		timeoutMS < minConnectProbeTimeoutMS || timeoutMS > maxConnectProbeTimeoutMS {
		return connectProbeRequest{}, fmt.Errorf("%w: target or timeout is outside bounds", ErrConnectProbeInput)
	}
	return connectProbeRequest{
		Host:    host,
		Port:    uint16(port),
		Tags:    append([]string(nil), tags...),
		Timeout: time.Duration(timeoutMS) * time.Millisecond,
	}, nil
}

func connectProbePaths(
	parent context.Context,
	tags []string,
	host string,
	port uint16,
	timeout time.Duration,
	lookup connectProbeLookup,
) ([]ConnectProbeResult, error) {
	if parent == nil || lookup == nil || len(tags) == 0 || len(tags) > maxConnectProbeCandidates ||
		timeout < minConnectProbeTimeoutMS*time.Millisecond || timeout > maxConnectProbeTimeoutMS*time.Millisecond {
		return nil, ErrConnectProbeInput
	}
	canonicalHost, ok := canonicalConnectProbeHost(host)
	if !ok || port == 0 {
		return nil, ErrConnectProbeInput
	}
	seen := make(map[string]struct{}, len(tags))
	for _, tag := range tags {
		if !validConnectProbeTag(tag) {
			return nil, ErrConnectProbeInput
		}
		if _, duplicate := seen[tag]; duplicate {
			return nil, ErrConnectProbeInput
		}
		seen[tag] = struct{}{}
	}

	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	results := make([]ConnectProbeResult, len(tags))
	var workers sync.WaitGroup
	workers.Add(len(tags))
	for index, tag := range tags {
		index, tag := index, tag
		go func() {
			defer workers.Done()
			results[index] = connectProbePath(ctx, tag, canonicalHost, port, lookup)
		}()
	}
	workers.Wait()
	return results, nil
}

func connectProbePath(
	ctx context.Context,
	tag string,
	host string,
	port uint16,
	lookup connectProbeLookup,
) ConnectProbeResult {
	result := ConnectProbeResult{Tag: tag}
	proxy, ok := lookup(tag)
	if !ok || proxy == nil {
		result.FailureCode = ConnectProbeFailurePathUnavailable
		return result
	}
	started := time.Now()
	select {
	case connectProbeDialSlots <- struct{}{}:
	default:
		result.LatencyMS = max(time.Since(started).Milliseconds(), 0)
		result.FailureCode = ConnectProbeFailureCapacity
		return result
	}
	outcome := make(chan ConnectProbeResult, 1)
	go func() {
		defer func() { <-connectProbeDialSlots }()
		metadata := &C.Metadata{NetWork: C.TCP, Type: C.INNER, DstPort: port}
		if address, err := netip.ParseAddr(host); err == nil {
			metadata.DstIP = address.Unmap()
		} else {
			metadata.Host = host
		}
		connection, err := proxy.DialContext(ctx, metadata)
		completed := ConnectProbeResult{
			Tag:       tag,
			LatencyMS: max(time.Since(started).Milliseconds(), 0),
		}
		if connection != nil {
			_ = connection.Close()
		}
		if err != nil || connection == nil {
			completed.FailureCode = connectProbeFailureCode(ctx, err)
		} else {
			completed.Success = true
		}
		outcome <- completed
	}()
	select {
	case completed := <-outcome:
		return completed
	case <-ctx.Done():
		result.LatencyMS = max(time.Since(started).Milliseconds(), 0)
		result.FailureCode = connectProbeFailureCode(ctx, ctx.Err())
		return result
	}
}

func connectProbeFailureCode(ctx context.Context, err error) string {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) {
		return ConnectProbeFailureTimeout
	}
	if errors.Is(ctx.Err(), context.Canceled) || errors.Is(err, context.Canceled) {
		return ConnectProbeFailureCanceled
	}
	if errors.Is(err, syscall.ECONNREFUSED) {
		return ConnectProbeFailureRefused
	}
	var networkError net.Error
	if errors.As(err, &networkError) && networkError.Timeout() {
		return ConnectProbeFailureTimeout
	}
	return ConnectProbeFailureConnect
}

func validConnectProbeTag(value string) bool {
	if value == "" || value != strings.TrimSpace(value) || len(value) > maxConnectProbeTagBytes ||
		!utf8.ValidString(value) {
		return false
	}
	for _, character := range value {
		if character < 0x20 || character == 0x7f {
			return false
		}
	}
	return true
}

func canonicalConnectProbeHost(value string) (string, bool) {
	if value == "" || value != strings.TrimSpace(value) || len(value) > maxConnectProbeHostBytes ||
		!utf8.ValidString(value) {
		return "", false
	}
	if address, err := netip.ParseAddr(value); err == nil {
		return address.Unmap().String(), true
	}
	if strings.HasPrefix(value, ".") || strings.HasSuffix(value, ".") {
		return "", false
	}
	for _, label := range strings.Split(value, ".") {
		if len(label) == 0 || len(label) > 63 || strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") {
			return "", false
		}
		for _, character := range label {
			if character > 0x7f ||
				!(character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z' ||
					character >= '0' && character <= '9' || character == '-' || character == '_') {
				return "", false
			}
		}
	}
	return strings.ToLower(value), true
}
