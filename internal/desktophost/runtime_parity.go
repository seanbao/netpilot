//go:build (linux && !android) || windows

package desktophost

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/metacubex/mihomo/adapter/outboundgroup"
	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/common/utils"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/metacubex/mihomo/tunnel/statistic"
	"golang.org/x/sync/errgroup"
)

type selectorProbeRequest struct {
	NetworkOnly bool     `json:"network_only"`
	Owner       string   `json:"owner_epoch"`
	Profile     string   `json:"profile_id"`
	Group       string   `json:"group"`
	URL         string   `json:"url"`
	Expected    string   `json:"expected"`
	TimeoutMS   int      `json:"timeout_ms"`
	Members     []string `json:"members"`
	Revision    uint64   `json:"proxy_revision,string"`
	Selected    string   `json:"selected"`
}

func (h *Coordinator) runtimeInspection(ctx context.Context, mode byte, data []byte) any {
	h.mu.Lock()
	defer h.mu.Unlock()
	e := &h.engine
	switch mode {
	case 'S':
		var q selectorProbeRequest
		if json.Unmarshal(data, &q) != nil || h.closed {
			return nil
		}
		if q.NetworkOnly {
			return map[string]string{"network": e.networkFingerprint()}
		}
		return h.probeSelector(ctx, q)
	case 'K':
		var q struct {
			Owner   string `json:"owner_epoch"`
			Profile string `json:"profile_id"`
			ID      string `json:"id"`
			All     bool   `json:"all"`
		}
		status := "error"
		if json.Unmarshal(data, &q) != nil || h.closed || !e.owns(q.Owner, q.Profile) {
			return map[string]string{"status": status}
		}
		if q.All && q.ID == "" {
			var trackers []statistic.Tracker
			statistic.DefaultManager.Range(func(t statistic.Tracker) bool {
				if !t.Info().Start.Before(e.monitor.started) {
					trackers = append(trackers, t)
				}
				return true
			})
			h.mu.Unlock()
			count := 0
			failed := false
			for _, t := range trackers {
				closed, err := tunnel.CloseTrackedTransport(t)
				if err != nil {
					failed = true
				} else if closed {
					count++
				}
			}
			h.mu.Lock()
			if !failed && !h.closed && e.owns(q.Owner, q.Profile) {
				return map[string]any{"status": "closed", "closed_count": count}
			}
		} else if !q.All && trackerID.MatchString(q.ID) {
			status = "not_found"
			if t := statistic.DefaultManager.Get(q.ID); t != nil && !t.Info().Start.Before(e.monitor.started) {
				// The tracker belongs to this snapshot. Its transport can block on close.
				h.mu.Unlock()
				closed, err := tunnel.CloseTrackedTransport(t)
				h.mu.Lock()
				if err != nil || h.closed || !e.owns(q.Owner, q.Profile) {
					status = "error"
				} else if closed {
					status = "closed"
				}
			}
		}
		return map[string]string{"status": status}
	case 'U':
		var q struct {
			Action  string `json:"action"`
			Profile string `json:"profile_id"`
			Source  string `json:"source_url_sha256"`
		}
		if json.Unmarshal(data, &q) == nil && !h.closed && q.Profile != "" && quotaSourceID.MatchString(q.Source) {
			return h.quotas.lookup(q.Action, q.Profile, q.Source)
		}
	case 'L':
		var q lanRequest
		if json.Unmarshal(data, &q) == nil && !h.closed {
			return e.lanSharing(q)
		}
	}
	return nil
}

const selectorConcurrency = 16

var (
	selectorDialSlots = make(chan struct{}, selectorConcurrency)
	trackerID         = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	httpStatusList    = regexp.MustCompile(`^[1-5][0-9]{2}(-[1-5][0-9]{2})?([/,][1-5][0-9]{2}(-[1-5][0-9]{2})?)*$`)
)

func (e *engine) owns(epoch, profile string) bool {
	return e.in != nil && epoch != "" && e.epoch == epoch && (profile == "" || profile == e.profile)
}

// Called with h.mu held. Provider updates have their own structural revision.
// Capture the actual member adapters, including those supplied by providers.
func (h *Coordinator) probeSelector(ctx context.Context, q selectorProbeRequest) any {
	e := &h.engine
	u, err := url.ParseRequestURI(q.URL)
	if !e.owns(q.Owner, q.Profile) || e.probeCancel != nil || q.TimeoutMS < 1000 || q.TimeoutMS > 15000 ||
		len(q.Members) == 0 || len(q.Members) > 256 || err != nil || u.User != nil || u.Hostname() == "" ||
		(u.Scheme != "http" && u.Scheme != "https") {
		return nil
	}
	expected := expectedProbeStatus(strings.TrimSpace(q.Expected), u)
	codes, err := utils.NewUnsignedRanges[uint16](expected)
	if err != nil || !httpStatusList.MatchString(expected) {
		return nil
	}
	token := ruleauthority.Read()
	group := tunnel.Proxies()[q.Group]
	if group == nil || (q.Revision != 0 && token.Source().NativeEpoch != q.Revision) {
		return nil
	}
	selector, ok := group.Adapter().(*outboundgroup.Selector)
	if !ok {
		return nil
	}
	roster := selector.Proxies()
	selected := selector.CurrentMember(roster)
	members := make(map[string]C.Proxy, len(q.Members))
	for _, name := range q.Members {
		if name == "" {
			return nil
		}
		members[name] = nil
	}
	if len(members) != len(q.Members) {
		return nil
	}
	var found []string
	for _, proxy := range roster {
		if p, requested := members[proxy.Name()]; requested && p == nil {
			members[proxy.Name()] = proxy
			found = append(found, proxy.Name())
		}
	}
	if len(found) != len(members) || (q.Selected != "" && selected != q.Selected) ||
		(q.Revision != 0 && !slices.Equal(found, q.Members)) || !ruleauthority.Current(token) {
		return nil
	}
	epoch, profile, generation, network := e.epoch, e.profile, e.network.generation, e.networkFingerprint()
	timeout := time.Duration(q.TimeoutMS) * time.Millisecond
	waves := (len(members) + selectorConcurrency - 1) / selectorConcurrency
	batchCap := min(30*time.Second, max(timeout, time.Duration(waves)*timeout))
	batchCtx, cancel := context.WithTimeout(ctx, batchCap)
	e.probeCancel = cancel
	h.mu.Unlock()
	delays := make([]int64, len(q.Members))
	var workers errgroup.Group
	workers.SetLimit(selectorConcurrency)
	for i, name := range q.Members {
		proxy := members[name]
		workers.Go(func() error {
			delays[i] = -1
			if batchCtx.Err() != nil {
				return nil
			}
			memberCtx, memberCancel := context.WithTimeout(batchCtx, timeout)
			defer memberCancel()
			start := time.Now()
			status, err := probeHTTP(memberCtx, q.URL, func(ctx context.Context, m *C.Metadata) (C.Conn, error) {
				return dialSelectorMember(ctx, m, proxy)
			})
			if err == nil && codes.Check(status) {
				delays[i] = time.Since(start).Milliseconds()
			}
			return nil
		})
	}
	_ = workers.Wait()
	h.mu.Lock()
	defer cancel()
	e.probeCancel = nil
	if h.closed || !e.owns(epoch, profile) || e.network.generation != generation ||
		errors.Is(batchCtx.Err(), context.Canceled) || ctx.Err() != nil || !ruleauthority.Current(token) {
		return nil
	}
	results := make(map[string]int64, len(q.Members))
	for i, name := range q.Members {
		results[name] = delays[i]
	}
	return map[string]any{"owner_epoch": epoch, "group": q.Group, "network": network, "results": results}
}

// Group DialContext can advance load balancing or touch provider health checks.
// Follow Mihomo's read-only manual choice down to the leaf before the HTTP dial.
func dialSelectorMember(ctx context.Context, m *C.Metadata, proxy C.Proxy) (C.Conn, error) {
	// A cancelled HTTP exchange can finish while its adapter unwinds the dial.
	// Keep that dial in the budget even if another batch has already started.
	select {
	case selectorDialSlots <- struct{}{}:
		defer func() { <-selectorDialSlots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	for depth := 0; proxy != nil && depth < 64; depth++ {
		group, ok := proxy.Adapter().(interface{ ManualProbeChild(*C.Metadata) C.Proxy })
		if !ok {
			return proxy.DialContext(ctx, m)
		}
		proxy = group.ManualProbeChild(m)
	}
	return nil, errors.New("selector member has no probeable leaf")
}
