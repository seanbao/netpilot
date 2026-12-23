package appservice

import (
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// A short request and the next large chunk can share an endpoint. Infer
// only a recent change in the kind of delivery, never an application or URL.
// The writer checks three consecutively completed, non-overlapping attempts.
// A pending body, missing phase or an overlapping burst is ambiguous.
type deliveryRun struct {
	payload bool
	until   int64
}

func (e *runtimeEnhancementTargetLearningEntry) deliveryRun(q RuntimeEnhancementTargetQuery, now int64) deliveryRun {
	if !e.nativeAuthenticated || e.completedPassive == nil || len(e.responseStarts) < 2*shortExplorationSamples ||
		len(e.completedPassive.responseStarts) != len(e.responseStarts) || !scopedComparisonWriteCurrent(*e) || scopedTransferChainWithdrawn(*e) {
		return deliveryRun{}
	}
	var recent [shortExplorationSamples + 1]*runtimeScopedResponseStart
	var haveBody, haveShort bool
	for i := range e.completedPassive.responseStarts {
		r := &e.completedPassive.responseStarts[i]
		if r.StartedAtUnixMS <= 0 || r.StartedAtUnixMS > now || r.ObservedAtUnixMS > now || r.ValidUntilUnixMS <= now {
			continue
		}
		haveBody = haveBody || r.PayloadMS > 0
		haveShort = haveShort || r.ShortExchangeMS > 0
		for j, old := range recent {
			if old == nil || old.StartedAtUnixMS <= r.StartedAtUnixMS {
				copy(recent[j+1:], recent[j:])
				recent[j] = r
				break
			}
		}
	}
	if !haveBody || !haveShort || recent[shortExplorationSamples-1] == nil {
		return deliveryRun{}
	}
	run := deliveryRun{payload: recent[0].PayloadMS != 0, until: recent[0].ObservedAtUnixMS + liveFetchWindowMS}
	for i, r := range recent {
		if r == nil {
			break
		}
		end := max(r.deliveryEnd(r.PayloadMS), r.shortObserved, r.interactionEnd)
		if end > now || i > 0 && (end >= recent[i-1].StartedAtUnixMS || recent[i-1].AttemptID == r.AttemptID) {
			return deliveryRun{}
		}
		if i == shortExplorationSamples {
			break
		}
		if r.AttemptID == "" || r.postHelloClosed != 0 || r.interactionOriginal != q.OriginalCandidateIdentity ||
			r.interactionFamily != q.SpeedDestination.Family || r.StartedAtUnixMS < e.responseCut(r.CandidateIdentity) ||
			run.payload != (r.PayloadMS > 0) || now-end >= responseComparisonTTLMS {
			return deliveryRun{}
		}
		if run.payload {
			if r.InitialDataMS == 0 || r.PayloadMS <= r.InitialDataMS {
				return deliveryRun{}
			}
		} else if r.ShortExchangeMS == 0 || r.shortObserved <= 0 || r.InitialDataMS != 0 {
			return deliveryRun{}
		}
		run.until = min(run.until, r.ValidUntilUnixMS)
	}
	if now >= run.until {
		return deliveryRun{}
	}
	return run
}

func (s selectionEvidence) adaptDeliveryPhase(t *runtimeScopedSelectionTicket, in *routing.ScopedNativeRankInput) {
	if s.view == nil || s.empty || s.restored || in.ProfileFallbackProtocol != routing.TargetTCP || len(in.Health) < 2 ||
		in.TransferComparison != nil || in.TransferTrialPreference != nil || in.TransferCollectionPreference != nil ||
		!t.learner.collection.private.planning.Behavior.PrefersInteraction() {
		return
	}
	e := s.view.entries[t.key]
	if e.applyBurstCosts(t, in, s.through) {
		return
	}
	r := e.recentWork
	if r.until <= s.through || e.bulkActivity != nil && e.bulkActivity.until > in.NowUnixMS {
		return
	}
	if in.PreferRecentDelivery(r.payload) {
		in.ValidUntilUnixMS = min(in.ValidUntilUnixMS, r.until)
		if r.payload {
			t.phase = "segments"
		} else {
			t.phase = "interactive"
		}
	}
}

// Extra proof for a bounded closed transfer. Milliseconds are measured
// from the same dial as both byte milestones. Keep only terminal counters,
// never a body, a content length, a normalized RTT or a new speed prior.
type deliveryTail struct {
	closedMS, bytes uint32
}

// An authenticated tail extends the interval during which another
// transfer shared the path. It never inflates the measured milestone.
// A later prefix on that same stream is also positive evidence of overlap.
func (r *runtimeScopedResponseStart) deliveryEnd(ms uint32) int64 {
	return max(r.ObservedAtUnixMS, r.StartedAtUnixMS+int64(max(ms, r.InitialDataMS, r.PayloadMS, r.tail.closedMS)))
}

// An out-of-order progress callback can leave MissingWindows sticky even
// after the terminal's authenticated window suffix supplies every gap.
// observeScopedTransfer counts each sequence once. Require the final count,
// byte totals and both clocks to reconcile before using the entire span.
// Do not clear MissingWindows or relax eligibility for any other learner.
func observedDeliveryTail(f RuntimeEnhancementTargetOutcome, start int64, p runtimeTargetTransferProgress) deliveryTail {
	if start <= 0 || f.ObservedAtUnixMS <= start || f.ObservedAtUnixMS-start > responseComparisonTTLMS ||
		f.Kind != "transport_closed" || f.DownloadBytes < 512<<10 || !responseMeasurementAllowed(f) {
		return deliveryTail{}
	}
	last := f.Windows[len(f.Windows)-1]
	if !p.Terminal || p.Windows <= 0 || last.Sequence != p.Windows ||
		p.UploadBytes != last.UploadEndBytes || p.DownloadBytes != last.DownloadEndBytes ||
		p.FirstObservedUnixNS <= 0 || p.FirstObservedUnixNS != f.StartedUnixNS || last.ObservedUnixNS != f.ObservedUnixNS ||
		p.LastObservedUnixNS != f.ObservedUnixNS || f.ObservedUnixNS/1_000_000 != f.ObservedAtUnixMS ||
		p.ElapsedNS <= 0 || p.ElapsedNS/1_000_000 != f.ElapsedMS || f.ObservedUnixNS <= f.StartedUnixNS {
		return deliveryTail{}
	}
	// Serial delivery comparisons cannot safely span a device clock step.
	if drift := f.ObservedUnixNS - f.StartedUnixNS - p.ElapsedNS; drift < -int64(time.Millisecond) || drift > int64(time.Millisecond) {
		return deliveryTail{}
	}
	return deliveryTail{uint32(f.ObservedAtUnixMS - start), uint32(f.DownloadBytes)}
}

// The cost of reaching a fixed prefix includes setup and server waiting.
// If we have at least two 448 KiB intervals after the first 64 KiB, bound
// the cost using the actual bytes through close. Both halves must make
// progress. A large fast tail cannot hide an early stall, or vice versa.
// This gate only defers an unmeasured full-request experiment. A previously
// measured peer, a recheck, bulk learning and failure recovery are separate.
func (r *runtimeScopedResponseStart) progressingDelivery() (int64, bool) {
	const (
		first     = 64 << 10
		second    = 512 << 10
		block     = second - first
		maxWindow = 3 * promptExchangeMS
	)
	if r.StartedAtUnixMS <= 0 || r.InitialDataMS == 0 || r.PayloadMS < r.InitialDataMS || r.InitialDataMS > 8*promptExchangeMS {
		return 0, false
	}
	body := r.PayloadMS - r.InitialDataMS
	budget := min(r.InitialDataMS, uint32(maxWindow))
	end := r.StartedAtUnixMS + int64(r.PayloadMS)
	t := r.tail
	if t.closedMS != 0 {
		if t.closedMS+1 < r.PayloadMS || t.closedMS > responseComparisonTTLMS || t.bytes < second || t.bytes >= 4<<20 {
			return 0, false
		}
		end = max(end, r.StartedAtUnixMS+int64(t.closedMS))
	}
	if t.bytes < second+block {
		return end, r.PayloadMS <= 8*promptExchangeMS && body <= budget
	}
	if t.closedMS < r.PayloadMS || body > 2*maxWindow {
		return 0, false
	}
	// Compare products directly. Ceil the close interval by one clock
	// tick, and include every idle gap rather than inferring network rate.
	bounded := func(ms, bytes, limit uint32) bool {
		return (uint64(ms)+1)*block <= uint64(bytes)*uint64(limit)
	}
	return end, bounded(t.closedMS-r.InitialDataMS, t.bytes-first, budget) &&
		bounded(t.closedMS-r.PayloadMS, t.bytes-second, 4*promptExchangeMS)
}

// Discovery lends the next *whole* request to an unmeasured carrier.
// A prefix of a longer reply is not an independent short workload. Use
// the deepest observed stage, even if the timing of a later byte crossing
// wasn't eligible for comparison. Byte counts alone never improve rank.
func (s *runtimeScopedResponseStart) advancedBeyond(m responseMeasurement) bool {
	switch m {
	case measureFirstReply:
		return s.InitialDataMS > 0 || s.PayloadMS > 0 || s.tail.bytes >= 512<<10
	case measureInitialData:
		return s.PayloadMS > 0 || s.tail.bytes >= 512<<10
	}
	return false
}

// The floor was computed on a detached time-ordered projection. A recent
// larger response can block a new prefix experiment, but cannot suppress a
// measured competitor, a timeout, or a retry. Three fresh, same-stage visits
// naturally displace the larger response; the veto never renews itself.
func (p *shortCoverage) transitioning() bool {
	if !p.matchedFallback || p.early || p.retry != nil || p.paced != nil ||
		(p.measure != measureFirstReply && p.measure != measureInitialData) ||
		len(p.responses) < shortExplorationSamples {
		return false
	}
	for i := len(p.responses) - shortExplorationSamples; i < len(p.responses); i++ {
		s := &p.responses[i]
		if s.CandidateIdentity == p.primary.CandidateIdentity && s.ValidUntilUnixMS > p.now && s.ObservedAtUnixMS <= p.now &&
			p.now-s.ObservedAtUnixMS < responseComparisonTTLMS && s.advancedBeyond(p.measure) &&
			sameScopedSelectionChainMetadata(s.chain.metadata, p.primary.chain.metadata) {
			return true
		}
	}
	return false
}

// A later block on the very same socket can overtake an unclaimed
// discovery before the next connection arrives. Retire it in the next
// immutable view. The original reservation remains spent. Do not mutate
// the published ticket or a concurrently claimed flow.
func (e *runtimeEnhancementTargetLearningEntry) retirePrefix(s *runtimeScopedResponseStart) {
	o := e.shortOffer
	if o != nil && o.coverage.ordinal == 1 && o.coverage.attempt == s.AttemptID && o.coverage.source == s.CandidateIdentity &&
		o.recheck == nil && o.confirmAttempt == "" && o.quiet == nil && !o.postHello && o.serial == nil && o.claimedAt.Load() == 0 &&
		s.advancedBeyond(o.measure) {
		e.shortOffer = nil
	}
}

// Count only independent fresh rounds on the same TLS winner.
func (e *runtimeEnhancementTargetLearningEntry) preserveMeasuredDelivery(p *shortCoverage) bool {
	if p.measure != measurePayload || p.retry != nil || !p.matchedFallback || !e.nativeAuthenticated ||
		len(p.responses) < shortExplorationSamples || e.lastTLSHelloRace == nil {
		return false
	}
	win := e.lastTLSHelloRace
	if win.WinnerCandidateIdentity != p.primary.CandidateIdentity || win.ClientHelloToServerHelloUS == 0 ||
		win.ObservedAtUnixMS > p.now || p.now-win.ObservedAtUnixMS >= responseComparisonTTLMS {
		return false
	}
	// The response floor has already sorted the detached projection.
	rows := p.responses[len(p.responses)-shortExplorationSamples:]
	if rows[len(rows)-1].AttemptID != p.primary.AttemptID {
		return false
	}
	var end int64
	// Keep the witness independently of the bounded response sample ring.
	// Losing that ring entry must neither grant nor revoke a visit.
	won := e.deliveryAnchor.current(win, p.primary, p.now, e.responseCut(p.primary.CandidateIdentity))
	startup := true
	for i := range rows {
		s := &rows[i]
		if s.CandidateIdentity != win.WinnerCandidateIdentity || s.explored || s.AttemptID == "" ||
			s.StartedAtUnixMS <= end || s.ValidUntilUnixMS <= p.now || s.ObservedAtUnixMS > p.now ||
			p.now-s.ObservedAtUnixMS >= responseComparisonTTLMS || s.postHelloClosed != 0 ||
			!sameScopedSelectionChainMetadata(s.chain.metadata, p.primary.chain.metadata) {
			return false
		}
		var ok bool
		end, ok = s.progressingDelivery()
		startup = startup && s.setupDominates()
		if !ok || end > p.now {
			return false
		}
	}
	// A more recent partial or different phase cannot disappear when
	// selecting only the exchanges that have reached the second boundary.
	for i := range e.responseStarts {
		s := &e.responseStarts[i]
		// Healthy repeats can intentionally skip another handshake race.
		// Keep the actual winning receipt under its own original expiry.
		if s.AttemptID == win.WinnerAttemptID && s.CandidateIdentity == win.WinnerCandidateIdentity &&
			s.ValidUntilUnixMS > p.now && s.StartedAtUnixMS >= e.responseCut(s.CandidateIdentity) &&
			s.StartedAtUnixMS <= win.ObservedAtUnixMS && sameScopedSelectionChainMetadata(s.chain.metadata, p.primary.chain.metadata) {
			won = true
		}
		if s.StartedAtUnixMS >= rows[0].StartedAtUnixMS && s.ValidUntilUnixMS > p.now &&
			(s.CandidateIdentity != win.WinnerCandidateIdentity || s.PayloadMS == 0) {
			return false
		}
	}
	// Sustained fast body delivery alone does not justify repeatedly paying
	// for slow startup on a finite, short segment. Allow just the usual
	// budgeted comparison after a coherent run, not on a single slow block.
	return won && !startup
}

// A small transfer can cross both byte milestones, stop making progress,
// and then be closed by the client. The same tail is possible on a healthy
// idle keep-alive. Neither lets the prefix qualify a delivery comparison.
// Use the validated, contiguous sampler windows already merged for this
// stream. Do not infer content length or degrade connectivity or health.
func ambiguousDeliveryTail(f RuntimeEnhancementTargetOutcome, stream *runtimeTargetTransferStream) bool {
	if f.Kind != "transport_closed" || f.DownloadBytes < 64<<10 || f.DownloadBytes >= 4<<20 ||
		f.UploadBytes == 0 || f.UploadBytes > 256<<10 || f.AttemptID == "" || f.CandidateIdentity == "" ||
		stream == nil || !stream.Progress.Terminal || stream.Last == nil || stream.Last.Transfer == nil {
		return false
	}
	rows := stream.Last.Transfer.Windows
	if len(rows) == 0 || !rows[len(rows)-1].Terminal {
		return false
	}
	var idle time.Duration
	for i := len(rows) - 1; i >= 0; i-- {
		w := &rows[i]
		if w.ElapsedNS <= 0 || w.UploadStartBytes != w.UploadEndBytes || w.DownloadStartBytes != w.DownloadEndBytes ||
			uint64(w.DownloadEndBytes) != f.DownloadBytes || uint64(w.UploadEndBytes) != f.UploadBytes ||
			i+1 < len(rows) && (rows[i+1].Sequence != w.Sequence+1 || rows[i+1].StartedUnixNS != w.ObservedUnixNS) {
			break
		}
		idle += time.Duration(w.ElapsedNS)
		if idle >= 5*time.Second {
			return true
		}
	}
	return false
}

// Discard only this socket's comparative timing, including an earlier
// provisional 64 KiB receipt. The immutable I/O ledger and all spent
// reservations survive. An unrelated completed attempt is untouched.
func (e *runtimeEnhancementTargetLearningEntry) withholdDelivery(f RuntimeEnhancementTargetOutcome) {
	for i, r := range e.responseStarts {
		if r.AttemptID != f.AttemptID || r.CandidateIdentity != f.CandidateIdentity {
			continue
		}
		next := make([]runtimeScopedResponseStart, 0, len(e.responseStarts)-1)
		e.responseStarts = append(append(next, e.responseStarts[:i]...), e.responseStarts[i+1:]...)
		break
	}
	if o := e.shortOffer; o != nil && o.coverage.attempt == f.AttemptID && o.coverage.source == f.CandidateIdentity && o.claimedAt.Load() == 0 {
		e.shortOffer = nil
	}
}
