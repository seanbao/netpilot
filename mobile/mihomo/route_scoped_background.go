package mihomo

import (
	"context"
	"hash/maphash"
	"net/netip"
	"strings"
	"sync/atomic"
	"time"

	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
)

// Process-wide and deliberately lossy. No queue, idle worker or periodic
// lookup. A missed opportunity never retries or delays application traffic.
// Only the successful CAS owner can read or change the bounded budget.
type scopedBackgroundScheduler struct {
	busy   atomic.Bool
	budget backgroundBudget
}

var backgroundChecks = scopedBackgroundScheduler{budget: backgroundBudget{seed: maphash.MakeSeed()}}

type backgroundDebit struct {
	at            time.Time
	name, address uint64
}
type backgroundBudget struct {
	seed   maphash.Seed
	recent [12]backgroundDebit
}

// The rate limit survives a plan refresh, a change of network and a change
// of endpoint under the same DNS name. Store no plaintext target history.
func (b *backgroundBudget) reserve(now time.Time, name, address string) bool {
	slot := b.available(now, name, address)
	if slot < 0 {
		return false
	}
	b.recent[slot] = backgroundDebit{now, maphash.String(b.seed, name), maphash.String(b.seed, address)}
	return true
}

func (b *backgroundBudget) available(now time.Time, name, address string) int {
	if name == "" || address == "" || now.IsZero() {
		return -1
	}
	key := backgroundDebit{now, maphash.String(b.seed, name), maphash.String(b.seed, address)}
	slot, minute := -1, 0
	for i, d := range b.recent {
		if d.at.IsZero() || now.Sub(d.at) >= time.Hour {
			slot = i
			continue
		}
		age := now.Sub(d.at)
		if age < 5*time.Second || age < 5*time.Minute && (d.name == key.name || d.address == key.address) {
			return -1
		}
		if age < time.Minute {
			minute++
		}
	}
	if minute >= 3 {
		return -1
	}
	return slot
}

type scopedBackgroundJob struct {
	mapping               resolver.FakeIPMappingObservation
	peer                  atomic.Pointer[backgroundResolvedPeer]
	session               *ScopedEnhancementExecution
	flow                  *tunnel.RouteScopedTCPFlow
	ticket                *appservice.RuntimeEnhancementTargetSelectionTicket
	comparison            *appservice.RuntimeBackgroundHandshake
	original, alternative *tunnel.RouteScopedSelection
	scheduler             *scopedBackgroundScheduler
	started               atomic.Bool
	targetName            string
	address               netip.Addr
	dnsUntil              int64
}

func (s *scopedBackgroundScheduler) schedule(o *ScopedEnhancementTCPOutcome) {
	// The exact terminal has already been acknowledged by Core. This
	// fast filter cannot issue a permit or touch Android, locks or IO.
	if !o.session.binding.Permissions.AllowsBackgroundHandshake() || !o.native.EstablishedFlow().BackgroundNameConfirmed() ||
		o.facts.CloseFailed || o.facts.ClosedBulkProgress || o.facts.ClosedDownloadActivity ||
		o.facts.UploadBytes == 0 || o.facts.DownloadBytes == 0 || o.facts.UploadBytes >= 64<<10 || o.facts.DownloadBytes >= 64<<10 ||
		o.facts.CandidateIdentity != o.facts.Query.OriginalCandidateIdentity {
		return
	}
	observedRoutes.backgroundObserved.Add(1)
	if !o.TargetTCPSelectionTicket().BackgroundTrialPending() {
		return
	}
	if !s.busy.CompareAndSwap(false, true) {
		observedRoutes.backgroundBusy.Add(1)
		return
	}
	// Check a full budget before starting a worker or calling Android.
	// One producer owns this array through the entire job. No raw name
	// or address is retained after that job releases its slot.
	query := o.facts.Query
	origin := query.SpeedDestination.OriginAddress
	if query.SpeedDestination.FakeIP {
		origin = query.Target.Identity.Value
	}
	if s.budget.available(time.Now(), query.Target.Identity.Value, origin) < 0 {
		observedRoutes.backgroundLimited.Add(1)
		s.busy.Store(false)
		return
	}
	go func() {
		defer s.busy.Store(false)
		defer func() {
			if recover() != nil {
				observedRoutes.backgroundCanceled.Add(1)
			}
		}()
		s.run(o)
	}()
}

func (s *scopedBackgroundScheduler) run(o *ScopedEnhancementTCPOutcome) {
	ticket := o.TargetTCPSelectionTicket()
	comparison := ticket.BackgroundHandshake(o.facts.Flow)
	if comparison == nil {
		return
	}
	admission, first, second := comparison.Pair()
	witness, ok := admission.(*scopedEnhancementSelectionAdmission)
	if !ok || witness == nil || witness.session != o.session {
		return
	}
	r := o.native.EstablishedFlow().Facts().Resolution
	ip, err := netip.ParseAddr(r.OriginalDestinationIP)
	target := o.facts.Query.Target
	if err != nil || r.DestinationIsFakeIP != o.facts.Query.SpeedDestination.FakeIP ||
		!r.DestinationIsFakeIP && ip.String() != o.facts.Query.SpeedDestination.OriginAddress || r.DNSValidUntilUnixMS != target.DNSValidUntilUnixMS ||
		!strings.EqualFold(strings.TrimSuffix(r.Host, "."), target.Identity.Value) {
		return
	}
	j := &scopedBackgroundJob{scheduler: s, flow: o.native.EstablishedFlow(), session: o.session, ticket: ticket, comparison: comparison,
		targetName: target.Identity.Value, address: ip, dnsUntil: r.DNSValidUntilUnixMS}
	for _, selection := range witness.selections {
		switch selection.CandidateIdentity() {
		case first:
			j.original = selection
		case second:
			j.alternative = selection
		}
	}
	if j.original == nil || j.alternative == nil {
		return
	}
	observedRoutes.backgroundEligible.Add(1)
	if r.DestinationIsFakeIP {
		pin := j.pinMapping()
		if pin == nil {
			observedRoutes.backgroundPaused.Add(1)
			return
		}
		defer pin.Release()
	}
	if !backgroundCapacityAvailable() || !j.environment() {
		observedRoutes.backgroundPaused.Add(1)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), comparison.Remaining())
	defer cancel()
	// Only this job owns a timer. Check for lifecycle, power, pressure or
	// source changes even while a proxy or the TLS peer hasn't responded.
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		defer func() {
			if recover() != nil {
				cancel()
			}
		}()
		ticker := time.NewTicker(125 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if !backgroundCapacityAvailable() || !j.BackgroundCurrent(ctx) {
					cancel()
					return
				}
			}
		}
	}()
	defer func() { cancel(); <-stopped }()
	pair := j.flow.CompareBackgroundTLS(ctx, j, j.original, j.alternative)
	observedRoutes.backgroundAttempts.Add(int64(pair.Attempts))
	observedRoutes.backgroundVerified.Add(int64(pair.Verified))
	observedRoutes.backgroundBytes.Add(pair.TLSBytes)
	if !j.started.Load() {
		return
	}
	if !j.environment() || ctx.Err() != nil || !comparison.Current(ctx) {
		observedRoutes.backgroundCanceled.Add(1)
		return
	}
	if pair.Original <= 0 || pair.Alternative <= 0 {
		observedRoutes.backgroundUnconfirmed.Add(1)
		return
	}
	observedRoutes.backgroundPaired.Add(1)
	var answer appservice.RuntimeBackgroundResolution
	if j.mapping != nil {
		answer = j.peer.Load()
	}
	if !comparison.Finish(ctx, pair.Original, pair.Alternative, answer) {
		return
	}
	if (pair.Original < pair.Alternative) == (j.original.Direction() == "direct") {
		observedRoutes.backgroundDirect.Add(1)
	} else {
		observedRoutes.backgroundProxy.Add(1)
	}
}

// Backpressure belongs to the pair's single coordinator. A pair of
// concurrent adapter guards must not mistake each other for user load.
func backgroundCapacityAvailable() bool {
	if !scopedTCPOutcomeQueue.mu.TryLock() {
		return false
	}
	loaded := scopedEnhancementOutcomeQueueLengthLocked() >= MaxScopedEnhancementTCPOutcomeDrain/2
	scopedTCPOutcomeQueue.mu.Unlock()
	return !loaded
}

func (j *scopedBackgroundJob) environment() (ok bool) {
	// Do not hold any Go lock across Android callbacks.
	if j == nil || j.session == nil || j.session.owner == nil || j.session.retired.Load() || !state.mu.TryRLock() {
		return false
	}
	platform := state.platform
	live := state.initialized && state.configLoaded && state.tun != nil && state.tun == j.session.owner.tun
	state.mu.RUnlock()
	if !live || platform == nil || !j.dnsCurrent() {
		return false
	}
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	n := j.session.context.Network
	return platform.BackgroundHandshakeAllowed(int64(n.AndroidNetworkGeneration), int64(n.Generation))
}

// Recheck the existing mapping without resolving a name or extending its
// original TTL. A conflicting or reassigned address immediately withdraws
// this job. The lifecycle guard protects the mapper during reconfiguration.
func (j *scopedBackgroundJob) dnsCurrent() bool {
	if !operations.TryRLock() {
		return false
	}
	defer operations.RUnlock()
	if j.flow == nil || dnsCapture != j.session.dns || dnsCapture == nil || dnsCapture.revoked.Load() {
		return false
	}
	if j.mapping != nil {
		peer := j.peer.Load()
		return dnsCapture.direct != nil && resolver.DirectHostResolver == dnsCapture.direct && j.mapping.Current() &&
			(peer == nil || time.Now().Before(peer.until) && !resolver.IsFakeIP(peer.address))
	}
	if j.dnsUntil <= time.Now().UnixMilli() {
		return false
	}
	m := resolver.FindHostMappingByIP(j.address)
	return !m.DestinationIsFakeIP && m.Source == "dns" && m.Confidence == "corroborated" && m.DNSValidUntilUnixMS == j.dnsUntil &&
		strings.EqualFold(strings.TrimSuffix(m.Host, "."), j.targetName)
}

func (j *scopedBackgroundJob) BackgroundCurrent(ctx context.Context) bool {
	return ctx != nil && ctx.Err() == nil && j.environment() && j.comparison.Current(ctx) && ctx.Err() == nil
}

func (j *scopedBackgroundJob) ClaimBackgroundPair(ctx context.Context, flow *tunnel.RouteScopedTCPFlow, original, alternative *tunnel.RouteScopedSelection) bool {
	if j == nil || j.flow != flow || j.original != original || j.alternative != alternative || j.flow.SelectionTicket() != j.ticket ||
		j.started.Load() || !j.BackgroundCurrent(ctx) {
		return false
	}
	if !j.scheduler.budget.reserve(time.Now(), j.targetName, j.address.String()) {
		observedRoutes.backgroundLimited.Add(1)
		return false
	}
	if !j.comparison.Start(ctx) || !j.started.CompareAndSwap(false, true) {
		return false
	}
	observedRoutes.backgroundStarted.Add(1)
	return j.mapping == nil || j.resolveMapped(ctx)
}
