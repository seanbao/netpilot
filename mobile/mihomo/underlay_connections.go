package mihomo

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"time"

	mhttp "github.com/metacubex/http"
	C "github.com/metacubex/mihomo/constant"
	mdns "github.com/metacubex/mihomo/dns"
	"github.com/metacubex/mihomo/listener/sing_tun"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/metacubex/mihomo/tunnel/statistic"
)

var errUnderlayRetired = errors.New("underlay recovery TUN retired")

// A live capability, never a global ready flag. Finishing a stale callback
// cannot wake a different listener or even a later change of the same TUN.
type UnderlayStartPause struct {
	pause    *sing_tun.UnderlayHandoff
	listener *sing_tun.Listener
	hadRules bool
}

func PauseUnderlayStarts() *UnderlayStartPause {
	state.mu.RLock()
	listener, _ := state.tun.(*sing_tun.Listener)
	state.mu.RUnlock()
	if pause := listener.PauseForUnderlay(); pause != nil {
		return &UnderlayStartPause{pause: pause, listener: listener, hadRules: scopedListener(installedScopedEnhancements.Load()) == listener}
	}
	return nil
}

func (p *UnderlayStartPause) Finish(ready bool) {
	if p == nil {
		return
	}
	if !ready {
		// Host retirement precedes StopTun. Only the exact outstanding
		// pause may preserve the final pre-cancellation observation.
		state.mu.Lock()
		if state.tun == p.listener {
			stopped := sampleTunLocked()
			if p.pause.Finish(false) && stopped != nil {
				state.underlay.continuity.retiring = stopped
			}
		} else {
			p.pause.Finish(false)
		}
		state.mu.Unlock()
		return
	}
	p.pause.RouteCommitted(p.hadRules)
	// Installation may have won the race with the physical commit callback.
	releaseUnderlayStarts(p.listener)
}

func scopedListener(s *installedScopedEnhancementSet) *sing_tun.Listener {
	if s == nil || len(s.sessions) == 0 || s.sessions[0] == nil || s.sessions[0].owner == nil {
		return nil
	}
	listener, _ := s.sessions[0].owner.tun.(*sing_tun.Listener)
	return listener
}

// A wake is only a scheduling hint. No candidate, lease or DNS publication
// crosses the handoff. Every connection still validates all three itself.
func releaseUnderlayStarts(listener *sing_tun.Listener) {
	if pending := listener.PendingRouteRefresh(); pending != nil {
		set := installedScopedEnhancements.Load()
		if scopedListener(set) != listener {
			return
		}
		first := set.sessions[0]
		if !first.retired.Load() && first.owner == currentRouteAuthorityOwner.Load() &&
			first.dns != nil && !first.dns.revoked.Load() {
			pending.RoutePublished()
		}
	}
}

type underlaySession struct {
	continuity *tunContinuity
	first      uint64
	mu         sync.Mutex
	jobs       map[string]*underlayCloseJob
	queue      []*underlayCloseJob
	workers    int
}

type underlayCloseJob struct {
	tracker statistic.Tracker
	done    chan struct{}
	closed  bool
	err     error
}

// UnderlayConnectionCutoff belongs to one TUN. Retries join the same cleanup.
type UnderlayConnectionCutoff struct {
	session    *underlaySession
	generation uint64
	flushOnce  sync.Once
	once       sync.Once
	done       chan struct{}
	closed     int32
	err        error
}

func retireUnderlayLocked() (first, cutoff uint64) {
	clearConnectionOwnerCacheLocked()
	if state.underlay != nil {
		first, cutoff = state.underlay.first, statistic.AdvanceUnderlayGeneration()
		state.underlay = nil
	}
	return first, cutoff
}

func CaptureUnderlayConnectionCutoff() *UnderlayConnectionCutoff {
	state.mu.Lock()
	defer state.mu.Unlock()
	if state.tun == nil || state.underlay == nil {
		return nil
	}
	// Dials starting after this point belong to the new generation.
	return &UnderlayConnectionCutoff{session: state.underlay, generation: statistic.AdvanceUnderlayGeneration()}
}

// UnderlayRecoverySession pins the TUN observed by an Android broadcast. Capturing
// it does no network work and does not advance the tracker generation.
type UnderlayRecoverySession struct{ session *underlaySession }

func CaptureUnderlayRecoverySession() *UnderlayRecoverySession {
	state.mu.RLock()
	defer state.mu.RUnlock()
	if state.tun == nil || state.underlay == nil {
		return nil
	}
	return &UnderlayRecoverySession{state.underlay}
}

// RefreshIdlePools refreshes DNS and reusable transports for this exact TUN.
// Healthy streams and dials in progress retain their underlay generation.
func (owner *UnderlayRecoverySession) RefreshIdlePools() error {
	operations.Lock()
	defer operations.Unlock()
	if owner == nil || !owner.session.current() {
		return errUnderlayRetired
	}
	flushWakeTransportPools(0)
	if c := owner.session.continuity; c != nil {
		c.refreshes.Add(1)
	}
	return nil
}

// PrepareWakeRecoveryCutoff also handles a route restored with unchanged DNS.
func PrepareWakeRecoveryCutoff() *UnderlayConnectionCutoff {
	return CaptureUnderlayRecoverySession().PrepareWakeRecoveryCutoff()
}

func (owner *UnderlayRecoverySession) PrepareWakeRecoveryCutoff() *UnderlayConnectionCutoff {
	if owner == nil {
		return nil
	}
	// Serialize resolver/proxy access with LoadConfig, system DNS updates and TUN retirement.
	operations.Lock()
	defer operations.Unlock()
	if !owner.session.current() {
		return nil
	}
	cutoff := &UnderlayConnectionCutoff{session: owner.session, generation: statistic.AdvanceUnderlayGeneration()}
	cutoff.flushOnce.Do(func() { flushWakeTransportPools(cutoff.generation) })
	return cutoff
}

// FlushPoolsAndCloseStale runs on the wake worker. Retries share the broadcast's
// generation and its single pool flush, even if closing tracked sockets times out.
func (c *UnderlayConnectionCutoff) FlushPoolsAndCloseStale() (int32, error) {
	if c == nil {
		return 0, errUnderlayRetired
	}
	c.flushOnce.Do(func() {
		operations.Lock()
		defer operations.Unlock()
		if c.session.current() {
			flushWakeTransportPools(c.generation)
		}
	})
	return c.CloseStaleConnections()
}

// Caller holds operations to serialize with configuration changes and TUN retirement.
// A zero cutoff denotes idle wake and never retires a shared proxy session.
func flushWakeTransportPools(cutoff uint64) {
	mdns.FlushCacheWithDefaultResolver()
	closeIdlePool(http.DefaultTransport)
	closeIdlePool(mhttp.DefaultTransport)
	visitTransportProxies(func(p C.Proxy) {
		var pool any = p
		if !closeIdlePool(pool) {
			pool = p.Adapter()
			closeIdlePool(pool)
		}
		if stale, ok := pool.(interface{ RetireUnderlayBefore(uint64) }); ok && cutoff != 0 {
			stale.RetireUnderlayBefore(cutoff)
		}
	})
}

// No active tracker owns a pooled QUIC tunnel between requests. Detach just
// the retired TUN's sessions under operations, then close their sockets off
// the lifecycle path. Never reset DNS, shared HTTP pools or a live adapter.
func retireTunTransportPools(first, cutoff uint64) {
	if first == 0 || first >= cutoff {
		return
	}
	var releases []func()
	visitTransportProxies(func(p C.Proxy) {
		if pool, ok := p.Adapter().(interface{ DetachUnderlay(uint64, uint64) func() }); ok {
			if release := pool.DetachUnderlay(first, cutoff); release != nil {
				releases = append(releases, release)
			}
		}
	})
	if len(releases) > 0 {
		go func() {
			for _, release := range releases {
				release()
			}
		}()
	}
}

func visitTransportProxies(visit func(C.Proxy)) {
	seen := make(map[C.Proxy]bool)
	resetProxy := func(p C.Proxy) {
		if p == nil || seen[p] {
			return
		}
		seen[p] = true
		visit(p)
	}
	for _, p := range tunnel.Proxies() {
		resetProxy(p)
	}
	for _, provider := range tunnel.Providers() {
		for _, p := range provider.Proxies() {
			resetProxy(p)
		}
	}
}

// Only use reusable pool operations. Closing a ProxyAdapter retires the adapter.
func closeIdlePool(pool any) bool {
	switch p := pool.(type) {
	case interface{ CloseIdleConnections() }:
		p.CloseIdleConnections()
	case interface{ ResetConnections() }:
		p.ResetConnections()
	default:
		return false
	}
	return true
}

func (s *underlaySession) current() bool {
	state.mu.RLock()
	defer state.mu.RUnlock()
	return s != nil && state.underlay == s && state.tun != nil
}

// CloseStaleConnections returns -1 while cleanup is still running. Android can
// retry this same cutoff without parsing a translated gomobile exception.
func (c *UnderlayConnectionCutoff) CloseStaleConnections() (int32, error) {
	count, err := c.closeStaleConnections(statistic.DefaultManager, time.Second)
	if errors.Is(err, context.DeadlineExceeded) {
		return -1, nil
	}
	return count, err
}

func (c *UnderlayConnectionCutoff) closeStaleConnections(manager *statistic.Manager, timeout time.Duration) (int32, error) {
	if c == nil || !c.session.current() {
		return 0, errUnderlayRetired
	}
	c.once.Do(func() {
		c.done = make(chan struct{})
		go func() {
			defer close(c.done)
			for _, job := range c.session.schedule(manager, c.generation) {
				<-job.done
				if job.err != nil {
					c.err = job.err
				} else if job.closed {
					c.closed++
				}
			}
		}()
	})
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-timer.C:
		return 0, context.DeadlineExceeded
	case <-c.done:
		return c.closed, c.err
	}
}

func (s *underlaySession) schedule(manager *statistic.Manager, cutoff uint64) []*underlayCloseJob {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.jobs == nil {
		s.jobs = make(map[string]*underlayCloseJob)
	}
	manager.Range(func(t statistic.Tracker) bool {
		metadata := t.Info().Metadata
		if metadata == nil {
			return true
		}
		generation := metadata.UnderlayGeneration
		id := t.ID()
		if generation >= s.first && generation < cutoff && s.jobs[id] == nil {
			job := &underlayCloseJob{tracker: t, done: make(chan struct{})}
			s.jobs[id] = job
			s.queue = append(s.queue, job)
		}
		return true
	})
	// Include closes that have already left the tracker registry but still own a socket.
	var batch []*underlayCloseJob
	for _, job := range s.jobs {
		if job.tracker.Info().Metadata.UnderlayGeneration < cutoff {
			batch = append(batch, job)
		}
	}
	for count := min(len(s.queue), 4-s.workers); count > 0; count-- {
		s.workers++
		go s.worker(manager)
	}
	return batch
}

func (s *underlaySession) worker(manager *statistic.Manager) {
	for {
		s.mu.Lock()
		if len(s.queue) == 0 {
			s.workers--
			s.mu.Unlock()
			return
		}
		job := s.queue[0]
		s.queue[0] = nil
		s.queue = s.queue[1:]
		s.mu.Unlock()

		id := job.tracker.ID()
		if !s.current() {
			job.err = errUnderlayRetired
		} else if manager.Get(id) == job.tracker {
			job.closed, job.err = tunnel.CloseTrackedTransport(job.tracker)
		}
		s.mu.Lock()
		delete(s.jobs, id)
		close(job.done)
		s.mu.Unlock()
	}
}
