package appservice

import (
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// Keep data-arrival costs separate from both the first network read and
// application success. A size band is a comparability fence, not an app ID.
type deliveryBurst struct {
	phase  responseMeasurement
	ms     uint32
	closed int64
}

func (m responseMeasurement) isBurst() bool { return m >= measureSmall && m <= measureLarge }
func receiptBurst(w RuntimeEnhancementTargetOutcomeWitness, f RuntimeEnhancementTargetOutcome, timing RuntimeEnhancementResponseStartTiming) deliveryBurst {
	provider, ok := w.(interface {
		TargetTCPSmallBurst() (time.Duration, uint32, bool)
	})
	if !ok || f.Kind != "transport_closed" || f.TLSReplyExcluded || f.Trial != nil || f.Selection == nil || f.Selection.TrialIdentitySHA256 != "" || f.Selection.ComparisonIdentitySHA256 != "" ||
		!responseMeasurementAllowed(f) || f.DownloadBytes < 1024 || f.DownloadBytes >= 64<<10 || f.UploadBytes >= 64<<10 || timing.InitialDataElapsed != 0 {
		return deliveryBurst{}
	}
	d, band, ok := provider.TargetTCPSmallBurst()
	if !ok || band < 1 || band > 3 || d < timing.Elapsed || d < time.Millisecond || d > 3*time.Second || d.Milliseconds() > f.ObservedAtUnixMS-timing.StartedAtUnixMS+1 || f.ObservedAtUnixMS-timing.StartedAtUnixMS > 3000 {
		return deliveryBurst{}
	}
	return deliveryBurst{measureSmall + responseMeasurement(band-1), uint32(d.Milliseconds()), f.ObservedAtUnixMS}
}

// Take the newest three independent visits, requiring consistent phase and
// size on each one. Out-of-order writer handoff must not revive old demand.
func burstWindow(samples []runtimeScopedResponseStart, phase responseMeasurement, now int64) (lo, mid, hi uint32, until int64, last string) {
	var top burstRows
	for i := range samples {
		top.observe(&samples[i])
	}
	return top.bounds(phase, now)
}
func (top *burstRows) bounds(phase responseMeasurement, now int64) (lo, mid, hi uint32, until int64, last string) {
	return top.boundsWithin(phase, now, responseComparisonTTLMS)
}
func (top *burstRows) boundsWithin(phase responseMeasurement, now, horizon int64) (lo, mid, hi uint32, until int64, last string) {
	if !phase.isBurst() || top[2] == nil || top[0].burst.phase != phase || top[1].burst.phase != phase || top[2].burst.phase != phase {
		return
	}
	until = burstExpiry(top[:shortExplorationSamples], now, horizon)
	if until == 0 {
		return
	}
	a, b, c := top[0].burst.ms, top[1].burst.ms, top[2].burst.ms
	return min(a, b, c), medianReplyMS(a, b, c), max(a, b, c), until, top[0].AttemptID
}

func burstExpiry(rows []*runtimeScopedResponseStart, now, horizon int64) int64 {
	until := now + horizon
	end := now + 1
	for i, row := range rows {
		b := row.burst
		if !b.phase.isBurst() || b.ms == 0 || b.closed < row.ObservedAtUnixMS || b.closed >= end || row.StartedAtUnixMS <= 0 || row.ValidUntilUnixMS <= now ||
			b.closed+horizon <= now || row.AttemptID == "" || row.postHelloClosed > 0 || row.InitialDataMS > 0 ||
			!sameScopedSelectionChainMetadata(row.chain.metadata, rows[0].chain.metadata) {
			return 0
		}
		for _, prev := range rows[:i] {
			if prev.AttemptID == row.AttemptID {
				return 0
			}
		}
		end = row.StartedAtUnixMS
		until = min(until, b.closed+horizon, row.ValidUntilUnixMS)
	}
	return until
}

// A single stall can give control back to a much slower handshake winner.
// Only reconsider the displaced path after a newer paid visit to the best
// stable competitor confirms it still delivers slowly. Require three
// independent, tightly grouped receipts in the same band, and charge the
// full cost of the fourth if comparable. No sample is created or renewed.
func (top *burstRows) recovery(phase responseMeasurement, now, cut, checkedAt int64, rival uint32) (uint32, int64) {
	anchor := top[shortExplorationSamples]
	if anchor == nil || anchor.burst.phase != phase || anchor.StartedAtUnixMS < cut {
		return 0, 0
	}
	until := burstExpiry(top[:], now, responseComparisonTTLMS)
	if until <= now {
		return 0, 0
	}
	lo, hi := anchor.burst.ms, anchor.burst.ms
	var total, count uint32
	var exception int64
	for _, r := range top {
		if !scopedNativeChainCaptureCurrent(r.chain) {
			return 0, 0
		}
		b := r.burst
		if b.phase == phase {
			total += b.ms
			count++
		}
		if b.phase != phase || b.ms > anchor.burst.ms+anchor.burst.ms/2 {
			if exception != 0 {
				return 0, 0
			}
			exception = b.closed
			continue
		}
		lo, hi = min(lo, b.ms), max(hi, b.ms)
	}
	if exception == 0 || checkedAt <= exception || hi-lo > lo/2 || !clearInteractionLead(int64(hi), int64(rival)) {
		return 0, 0
	}
	price := max(hi, (total+count-1)/count)
	if !usefulConfirmation(price, rival) {
		return 0, 0
	}
	return price, until
}
func earlyBurst(rows []runtimeScopedResponseStart, s runtimeScopedResponseStart) bool {
	return len(rows) < shortExplorationSamples || s.burst.ms <= promptExchangeMS
}
func burstDemand(rows []runtimeScopedResponseStart, s runtimeScopedResponseStart, now int64) bool {
	lo, _, hi, until, latest := burstWindow(rows, s.burst.phase, now)
	return latest == s.AttemptID && until > now && lo > promptExchangeMS && hi-lo <= lo/2 && now-s.burst.closed <= observationFreshnessMS
}

// Computed on the learning writer. The hot reader consumes only a sealed,
// short-lived, target-specific comparison, with no historical promotion.
type burstCosts struct {
	phase  responseMeasurement
	best   string
	values map[string]uint32
	until  int64
}

func (e *runtimeEnhancementTargetLearningEntry) compareBursts(now int64) *burstCosts {
	if !e.nativeAuthenticated || e.completedPassive == nil || len(e.completedPassive.responseStarts) != len(e.responseStarts) || !scopedComparisonWriteCurrent(*e) || scopedTransferChainWithdrawn(*e) {
		return nil
	}
	var recent [routing.MaxRoutePlanCandidates]burstRows
	if len(e.candidates) > len(recent) {
		return nil
	}
	var latest runtimeScopedResponseStart
	for i := range e.responseStarts {
		s := &e.responseStarts[i]
		if j := e.candidateIndex(s.CandidateIdentity); j >= 0 {
			recent[j].observe(s)
		}
		if s.StartedAtUnixMS > latest.StartedAtUnixMS {
			latest = *s
		}
	}
	if !latest.burst.phase.isBurst() {
		return nil
	}
	cost := &burstCosts{until: now + responseComparisonTTLMS}
	// Discovery needs three fresh observations. Once both paths were
	// independently confirmed, keep an exceptionally clear lead while the
	// winner remains fresh. An old losing handshake must not take over
	// solely because an unrelated proposal timer ran out. Never renew a
	// receipt, learn from an idle stream, or cross a scope boundary.
	var slowestLo, fastestHi uint32
	var peerFloor uint32
	var peerStart int64
	fastID := ""
	var fastDeadline int64
	var weakDeadline int64 = now + responseComparisonTTLMS
	retaining := e.burstCosts != nil && e.burstCosts.until > now && e.burstCosts.phase == latest.burst.phase

	for i, c := range e.candidates {
		lo, mid, hi, until, _ := recent[i].boundsWithin(latest.burst.phase, now, 2*shortSlowRetryMS)
		if mid == 0 || hi-lo > lo/2 || !recent[i].current(e.responseCut(c.Identity)) {
			continue
		}
		if cost.values == nil {
			cost.values = make(map[string]uint32)
		}
		cost.values[c.Identity] = mid
		if retaining && e.burstCosts.values[c.Identity] == 0 {
			retaining = false
		}
		expiry := recent[i][2].burst.closed + responseComparisonTTLMS
		weakDeadline = min(weakDeadline, expiry)
		slowestLo = max(slowestLo, lo)
		if peerFloor == 0 || lo < peerFloor {
			peerFloor, peerStart = lo, recent[i][0].StartedAtUnixMS
		}
		if fastestHi == 0 || hi < fastestHi {
			fastestHi = hi
			fastID = c.Identity
			fastDeadline = expiry
		}
		cost.until = min(cost.until, until)
	}
	if peerFloor > 0 && len(cost.values) < len(e.candidates) {
		for i, c := range e.candidates {
			if cost.values[c.Identity] != 0 {
				continue
			}
			price, until := recent[i].recovery(latest.burst.phase, now, e.responseCut(c.Identity), peerStart, peerFloor)
			if price == 0 {
				continue
			}
			cost.values[c.Identity] = price
			retaining = false
			cost.until = min(cost.until, until)
			if price < fastestHi {
				fastestHi, fastID = price, c.Identity
			}
		}
	}
	if len(cost.values) < 2 || !usefulConfirmation(fastestHi, slowestLo) {
		return nil
	}
	cost.phase, cost.best = latest.burst.phase, fastID
	if !retaining || fastID != e.burstCosts.best || latest.CandidateIdentity != fastID || !clearInteractionLead(int64(fastestHi), int64(slowestLo)) {
		cost.until = min(cost.until, weakDeadline)
	} else {
		cost.until = min(cost.until, fastDeadline)
	}
	if cost.until <= now {
		return nil
	}
	return cost
}
func (e *runtimeEnhancementTargetLearningEntry) applyBurstCosts(t *runtimeScopedSelectionTicket, in *routing.ScopedNativeRankInput, through int64) bool {
	b := e.burstCosts
	if b == nil || b.until <= through || e.bulkActivity != nil && e.bulkActivity.until > in.NowUnixMS {
		return false
	}
	measured, complete := 0, 0
	for _, v := range in.Health {
		h := v.Health
		if h.State != routing.PathHealthHealthy || h.ResponseStartSampleCount < 3 || h.EvidenceCount < 3 {
			continue
		}
		if h.Initial64KiBSampleCount >= 3 {
			return false
		}
		if b.values[v.Identity] != 0 {
			measured++
		}
		if h.ShortExchangeSampleCount >= shortExplorationSamples {
			complete++
		}
	}
	// A path without a comparable burst still owns its first-read score.
	// Rank can reorder the remaining measured subset without fabricating
	// a cost for the missing path. Prefer complete exchanges when available.
	if measured < 2 || len(b.values) != measured || complete >= 2 {
		return false
	}
	in.ArrivalCosts = b.values
	in.ValidUntilUnixMS = min(in.ValidUntilUnixMS, b.until)
	t.phase = "interactive"
	return true
}

// A handshake that paid for three measured blocks has its own short
// lifetime. Sample eviction cannot consume or extend this proof.
type deliveryAnchor struct {
	attempt      string
	start, until int64
	chain        RuntimeEnhancementTargetNativeChainMetadata
}

func (e *runtimeEnhancementTargetLearningEntry) retainDeliveryAnchor(row runtimeScopedResponseStart, now int64) {
	win := e.lastTLSHelloRace
	if win == nil || win.WinnerAttemptID != row.AttemptID || win.WinnerCandidateIdentity != row.CandidateIdentity || row.StartedAtUnixMS > win.ObservedAtUnixMS {
		return
	}
	until := min(row.ValidUntilUnixMS, win.ObservedAtUnixMS+responseComparisonTTLMS)
	if until > now {
		e.deliveryAnchor = &deliveryAnchor{row.AttemptID, row.StartedAtUnixMS, until, row.chain.metadata}
	}
}
func (a *deliveryAnchor) current(win *RuntimeEnhancementTLSHelloRace, s runtimeScopedResponseStart, now, cut int64) bool {
	return a != nil && a.until > now && a.start >= cut && win.WinnerAttemptID == a.attempt && sameScopedSelectionChainMetadata(a.chain, s.chain.metadata)
}
func (r *runtimeScopedResponseStart) setupDominates() bool {
	// A finite segment spent at least four fifths of the wait reaching
	// the first block. Do not extrapolate this to a stream or idle tail.
	return r.tail.bytes >= 512<<10 && r.tail.bytes < 4<<20 && r.InitialDataMS >= promptExchangeMS+promptFirstResponseMS &&
		r.tail.closedMS >= r.InitialDataMS && r.tail.closedMS-r.InitialDataMS <= r.InitialDataMS/4
}

// A deferred offer can race a new request, a late close or a reset. Bind it
// to the same three windows at both issue and claim. A more recent response
// of any size invalidates the inference, even if this one was very slow.
func (e *runtimeEnhancementTargetLearningEntry) burstDeadline(source, attempt string, phase responseMeasurement, now int64) int64 {
	if source == "" || attempt == "" || !phase.isBurst() {
		return 0
	}
	var rows burstRows
	for i := range e.responseStarts {
		r := &e.responseStarts[i]
		if r.CandidateIdentity == source {
			rows.observe(r)
		}
	}
	lo, _, hi, until, latest := rows.bounds(phase, now)
	if latest != attempt || lo <= promptExchangeMS || hi-lo > lo/2 || !rows.current(e.responseCut(source)) {
		return 0
	}
	return until
}

// The fourth row is available for recovery only. It never contributes to
// discovery, changes the issue/claim window or increases the trial budget.
type burstRows [shortExplorationSamples + 1]*runtimeScopedResponseStart

func (top *burstRows) observe(row *runtimeScopedResponseStart) {
	for j, s := range top {
		if s == nil || s.StartedAtUnixMS <= row.StartedAtUnixMS {
			copy(top[j+1:], top[j:])
			top[j] = row
			return
		}
	}
}
func (top *burstRows) current(cut int64) bool {
	for _, r := range top[:shortExplorationSamples] {
		if r == nil || r.StartedAtUnixMS < cut || !scopedNativeChainCaptureCurrent(r.chain) {
			return false
		}
	}
	return true
}
