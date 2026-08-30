// Package targetverify performs explicit, bounded checks of one target over
// paths already authorized by the caller. It neither chooses permissions nor
// turns a diagnostic result into a routing observation. The production owner
// must fence requests/results with its current configuration and network.
package targetverify

import (
	"bufio"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

const (
	MaxPaths           = routing.TargetVerificationMaxPaths
	MaxConcurrentPaths = 2
	MaxReadBytes       = routing.TargetVerificationMaxReadBytes
	MaxWriteBytes      = routing.TargetVerificationMaxWriteBytes
	MaxBodyBytes       = routing.TargetVerificationMaxBodyBytes
	MaxDuration        = routing.TargetVerificationMaxDuration
	MaxJobsPerMinute   = 4
	quicCleanupWait    = 100 * time.Millisecond
)

var (
	ErrInput  = errors.New("invalid target verification request")
	ErrBusy   = errors.New("target verification is busy")
	ErrBudget = errors.New("target verification byte budget exhausted")
	ErrRate   = errors.New("target verification rate limit reached")
)

// HTTPContract is an explicit GET-only verification contract. It is not a
// captured business request: there are no cookies, credentials, query string,
// redirects, client certificates, custom headers or request body. The Host
// supplies a trusted contract after the user chooses this stronger check.
type HTTPContract = routing.TargetVerificationHTTPContract

// A nil HTTP contract requests certificate-verified TLS only.
type Request = routing.TargetVerificationRequest

type Layer = routing.TargetVerificationLayer
type Result = routing.TargetVerificationResult

// Dial must use the specified authorized native path. A returned net.Conn can
// be a lazy adapter, so it is recorded only as returned_connection. It is not
// evidence of a TCP handshake with, or usable HTTP from, the target.
type Dial func(context.Context, string, routing.TargetIdentity) (net.Conn, error)

// QUICCheck runs an authorized UDP path. Call packetReady only after setup is
// complete and the packet transport can be shut down by the action context.
// Once ready, the engine collects the final layer facts after transport cleanup.
type QUICCheck func(ctx context.Context, req Request, result Result, roots *x509.CertPool, packetReady func()) Result

// Engine bounds abandoned adapters as well as cooperating work. Construct one
// per process, not per request. A slot survives cancellation until the adapter
// actually exits, preventing an uncooperative adapter from growing workers.
type Engine struct {
	job        chan struct{}
	slots      chan struct{}
	roots      *x509.CertPool
	now        func() time.Time
	window     time.Time
	windowJobs int
}

// New uses system trust when roots is nil. A nonnil pool is for a separately
// trusted controlled fixture; it never disables hostname or chain validation.
// A production bridge must not accept arbitrary roots from a UI request.
func New(roots *x509.CertPool) *Engine {
	if roots != nil {
		roots = roots.Clone()
	}
	return &Engine{job: make(chan struct{}, 1), slots: make(chan struct{}, MaxConcurrentPaths), roots: roots, now: time.Now}
}

// InFlightCalls counts native calls whose cleanup has not yet returned. A
// bridge must keep its job admitted while this is nonzero after cancellation;
// returning a bounded result is not proof an uncooperative adapter has exited.
func (e *Engine) InFlightCalls() int { return len(e.slots) }

// ValidateRequest checks a frozen request before a production bridge performs
// rule-resolution DNS. It grants no path permission and starts no work.
func ValidateRequest(req Request) error { return validate(req) }

func (e *Engine) Verify(parent context.Context, req Request, dial Dial, current func() bool) ([]Result, error) {
	if dial == nil || req.Target.Protocol != routing.TargetTCP {
		return nil, ErrInput
	}
	return e.verify(parent, req, current, func(ctx context.Context, req Request, base Result, _ func()) Result {
		return e.check(ctx, req, base, dial, current)
	})
}

func (e *Engine) VerifyQUIC(parent context.Context, req Request, probe QUICCheck, current func() bool) ([]Result, error) {
	if probe == nil || req.Target.Protocol != routing.TargetUDP {
		return nil, ErrInput
	}
	return e.verify(parent, req, current, func(ctx context.Context, req Request, base Result, packetReady func()) Result {
		return probe(ctx, req, base, e.roots, packetReady)
	})
}

func (e *Engine) verify(parent context.Context, req Request, current func() bool, check func(context.Context, Request, Result, func()) Result) ([]Result, error) {
	if parent == nil || current == nil || validate(req) != nil {
		return nil, ErrInput
	}
	// Freeze caller-owned slices and the contract before asynchronous use.
	req.Paths = append([]string(nil), req.Paths...)
	if req.HTTP != nil {
		contract := *req.HTTP
		req.HTTP = &contract
	}
	select {
	case e.job <- struct{}{}:
	default:
		return nil, ErrBusy
	}
	defer func() { <-e.job }()
	now := e.now()
	if e.window.IsZero() || now.Sub(e.window) >= time.Minute {
		e.window, e.windowJobs = now, 0
	}
	if e.windowJobs >= MaxJobsPerMinute {
		return nil, ErrRate
	}
	e.windowJobs++
	ctx, cancel := context.WithTimeout(parent, req.Timeout)
	defer cancel()
	results := make([]Result, len(req.Paths))
	jobs := make(chan int, len(req.Paths))
	for i := range req.Paths {
		jobs <- i
	}
	close(jobs)
	var workers sync.WaitGroup
	for range min(MaxConcurrentPaths, len(req.Paths)) {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for i := range jobs {
				results[i] = e.attempt(ctx, req, req.Paths[i], current, check)
			}
		}()
	}
	workers.Wait()
	return results, nil
}

func (e *Engine) attempt(ctx context.Context, req Request, path string, current func() bool, check func(context.Context, Request, Result, func()) Result) Result {
	started := time.Now()
	base := Result{Path: path, Target: req.Target, Layers: []Layer{}, ContextValid: current()}
	finish := func(r Result) Result { r.ElapsedMS = max(time.Since(started).Milliseconds(), 0); return r }
	if !base.ContextValid {
		base.Layers = append(base.Layers, Layer{Name: "check", Outcome: "unknown", Failure: "context_changed"})
		return finish(base)
	}
	if ctx.Err() != nil {
		base.Layers = append(base.Layers, Layer{Name: "check", Outcome: "unknown", Failure: failure(ctx, ctx.Err())})
		return finish(base)
	}
	select {
	case e.slots <- struct{}{}:
	default:
		base.Layers = append(base.Layers, Layer{Name: "check", Outcome: "unknown", Failure: "capacity_unavailable"})
		return finish(base)
	}
	done := make(chan Result, 1)
	ready := make(chan struct{})
	go func() {
		defer func() { <-e.slots }()
		done <- check(ctx, req, base, func() { close(ready) })
	}()
	complete := func(result Result) Result {
		if ctx.Err() != nil || !current() {
			result.ContextValid = current()
			code := failure(ctx, ctx.Err())
			if !result.ContextValid {
				code = "context_changed"
				if req.Target.Protocol == routing.TargetUDP {
					result = base
					result.ContextValid = false
				}
			}
			if req.Target.Protocol == routing.TargetTCP || len(result.Layers) == 0 || result.Layers[len(result.Layers)-1].Failure != code {
				result.Layers = append(result.Layers, Layer{Name: "check", Outcome: "unknown", Failure: code})
			}
		}
		return finish(result)
	}
	select {
	case result := <-done:
		return complete(result)
	case <-ctx.Done():
		select {
		case <-ready:
			// Collect the completed layer facts if the socket closes promptly.
			// A stalled Close must retain its slot without blocking this result.
			timer := time.NewTimer(quicCleanupWait)
			defer timer.Stop()
			select {
			case result := <-done:
				return complete(result)
			case <-timer.C:
			}
		default:
		}
		base.ContextValid = current()
		base.Layers = append(base.Layers, Layer{Name: "check", Outcome: "unknown", Failure: failure(ctx, ctx.Err())})
		return finish(base)
	}
}

func (e *Engine) check(ctx context.Context, req Request, result Result, dial Dial, current func() bool) Result {
	addError := func(layer string, err error) {
		code, outcome := failure(ctx, err), "failed"
		result.ContextValid = current()
		if !result.ContextValid {
			code = "context_changed"
		}
		if code == "context_changed" || code == "canceled" || code == "timeout" || code == "byte_budget_exhausted" {
			outcome = "unknown"
		}
		result.Layers = append(result.Layers, Layer{Name: layer, Outcome: outcome, Failure: code})
	}
	conn, err := dial(ctx, result.Path, req.Target)
	if conn != nil {
		defer conn.Close()
	}
	if ctx.Err() != nil || !current() {
		addError("adapter", ctx.Err())
		return result
	}
	if err != nil || conn == nil {
		addError("adapter", err)
		return result
	}
	result.Layers = append(result.Layers, Layer{Name: "adapter", Outcome: "returned_connection", Failure: ""})
	deadline, _ := ctx.Deadline()
	if err = conn.SetDeadline(deadline); err != nil {
		addError("tls", err)
		return result
	}
	stopClose := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stopClose()
	bounded := &budgetConn{Conn: conn, readLeft: MaxReadBytes, writeLeft: MaxWriteBytes}
	tlsConn := tls.Client(bounded, &tls.Config{
		ServerName: req.Target.Value, RootCAs: e.roots, MinVersion: tls.VersionTLS12,
		NextProtos: []string{"http/1.1"},
	})
	if err = tlsConn.HandshakeContext(ctx); err != nil {
		result.ReadBytes, result.WrittenBytes = bounded.counts()
		addError("tls", err)
		return result
	}
	state := tlsConn.ConnectionState()
	if ctx.Err() != nil || !current() {
		addError("tls", ctx.Err())
		return result
	}
	if len(state.VerifiedChains) == 0 || len(state.PeerCertificates) == 0 {
		addError("tls", errors.New("unverified certificate"))
		return result
	}
	result.CertificateSHA256 = hash(state.PeerCertificates[0].Raw)
	result.Layers = append(result.Layers, Layer{Name: "tls", Outcome: "verified", Failure: ""})
	if req.HTTP != nil {
		contract := req.HTTP
		result.HTTPContractID = contract.ID
		httpReq := &http.Request{Method: http.MethodGet, URL: &url.URL{Scheme: "https", Host: net.JoinHostPort(req.Target.Value, fmt.Sprint(req.Target.Port)), Path: contract.Path}, Header: make(http.Header), Close: true}
		httpReq.Host = httpReq.URL.Host
		httpReq.Header.Set("Accept-Encoding", "identity")
		httpReq.Header.Set("User-Agent", "NetPilot-Target-Verification/1")
		if err = httpReq.Write(tlsConn); err != nil {
			addError("http", err)
		} else {
			response, readErr := http.ReadResponse(bufio.NewReader(tlsConn), httpReq)
			if readErr != nil {
				addError("http", readErr)
			} else {
				result.HTTPStatus = response.StatusCode
				body, bodyErr := io.ReadAll(io.LimitReader(response.Body, contract.BodyLimit+1))
				// ReadResponse's Body.Close may drain unread bytes. This check
				// never reuses a connection, so stop transport before closing it.
				_ = conn.Close()
				_ = response.Body.Close()
				result.BodyBytes = int64(len(body))
				result.BodyComplete = bodyErr == nil && int64(len(body)) <= contract.BodyLimit
				result.BodySHA256 = hash(body)
				switch {
				case ctx.Err() != nil || !current():
					addError("http", ctx.Err())
				case bodyErr != nil:
					addError("http", bodyErr)
				case int64(len(body)) > contract.BodyLimit:
					addError("http", ErrBudget)
				case response.StatusCode != contract.StatusCode || (response.Header.Get("Content-Encoding") != "" && response.Header.Get("Content-Encoding") != "identity") || result.BodySHA256 != contract.BodySHA256:
					result.Layers = append(result.Layers, Layer{Name: "http", Outcome: "failed", Failure: "contract_mismatch"})
				default:
					result.Layers = append(result.Layers, Layer{Name: "http", Outcome: "verified", Failure: ""})
				}
			}
		}
	}
	result.ReadBytes, result.WrittenBytes = bounded.counts()
	result.ContextValid = current()
	return result
}

func validate(req Request) error {
	if routing.ValidateTargetVerificationRequest(req) != nil {
		return ErrInput
	}
	return nil
}

// ContractID binds the complete HTTP assertion to its exact target; an ID
// cannot be reused for another address, body, method, path or status contract.
func ContractID(target routing.TargetIdentity, contract HTTPContract) string {
	return routing.TargetVerificationContractID(target, contract)
}

func validHash(value string) bool {
	decoded, err := hex.DecodeString(value)
	return err == nil && len(decoded) == sha256.Size && value == strings.ToLower(value)
}
func hash(value []byte) string { sum := sha256.Sum256(value); return hex.EncodeToString(sum[:]) }

func failure(ctx context.Context, err error) string {
	if errors.Is(ctx.Err(), context.Canceled) || errors.Is(err, context.Canceled) {
		return "canceled"
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) {
		return "timeout"
	}
	if errors.Is(err, ErrBudget) {
		return "byte_budget_exhausted"
	}
	var certificateError *tls.CertificateVerificationError
	if errors.As(err, &certificateError) {
		return "certificate_invalid"
	}
	var netError net.Error
	if errors.As(err, &netError) && netError.Timeout() {
		return "timeout"
	}
	return "transport_failed"
}

type budgetConn struct {
	net.Conn
	readLeft, writeLeft int64
}

func (c *budgetConn) Read(p []byte) (int, error) {
	if c.readLeft <= 0 {
		return 0, ErrBudget
	}
	if int64(len(p)) > c.readLeft {
		p = p[:c.readLeft]
	}
	n, err := c.Conn.Read(p)
	c.readLeft -= int64(n)
	return n, err
}
func (c *budgetConn) Write(p []byte) (int, error) {
	if c.writeLeft <= 0 {
		return 0, ErrBudget
	}
	truncated := int64(len(p)) > c.writeLeft
	if truncated {
		p = p[:c.writeLeft]
	}
	n, err := c.Conn.Write(p)
	c.writeLeft -= int64(n)
	if truncated && err == nil {
		err = ErrBudget
	}
	return n, err
}
func (c *budgetConn) counts() (int64, int64) {
	return MaxReadBytes - c.readLeft, MaxWriteBytes - c.writeLeft
}
