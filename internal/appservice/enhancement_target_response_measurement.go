package appservice

import (
	"cmp"
	"slices"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// A measurement is the phase to observe on a real TCP request. No new
// endpoint, background request, packet replay or concurrent dial is implied.
type responseMeasurement uint8

const (
	measureNone responseMeasurement = iota // ordinary trials still require a terminal
	measureFirstReply
	measureInitialData
	measurePayload
	measureSmall
	measureMiddle
	measureLarge
)

func (m responseMeasurement) dataBoundary() bool {
	return m == measureInitialData || m == measurePayload || m.isBurst()
}

const (
	responseComparisonTTLMS = 30_000
	observationFreshnessMS  = 3_000
)

// A ticket may ask the native reader to publish sooner. This is only an
// observation hint. The worker rechecks the original flow, lease and chain
// before accepting a receipt. A fast incumbent normally adds no window.
func (t *RuntimeEnhancementTargetSelectionTicket) ResponseObservation() (after time.Duration, blockOnly bool) {
	if t == nil || t.private == nil {
		return 0, false
	}
	p := t.private
	if p.observation == measureNone || p.ranked.StrongL1(p.issued) {
		return 0, false
	}
	if o := p.shortOffer; o != nil {
		if o.measure == measureNone && o.coverage.source == "" {
			return 0, false
		}
		// A fast coverage trial on a persistent socket must be visible
		// before EOF too. An ordinary trial still needs its terminal to
		// settle. No observation hint grants a second visit.
		return time.Nanosecond, o.measure.dataBoundary()
	}
	if p.refreshReply {
		return time.Nanosecond, p.observation.dataBoundary()
	}
	return promptFirstResponseMS * time.Millisecond, p.observation.dataBoundary()
}

// A target/path has one bounded history shared by dials and transfers.
// Many fresh dials on idle keep-alive sockets can crowd out all actual
// replies. Ask for an early window on the next real read when dials are
// ahead and at least half of the history is occupied. No observation is
// copied, pinned, refreshed or treated as evidence by this check.
func (e *runtimeEnhancementTargetLearningEntry) deliveryAtRisk(target routing.TargetIdentity, path routing.BoundPathRef, now int64) bool {
	if !e.nativeAuthenticated || len(e.responseStarts) < shortExplorationSamples || e.snapshot.Limits.EventsPerEntry == 0 {
		return false
	}
	var dial, delivery int64
	count := 0
	for i := range e.snapshot.Records {
		r := &e.snapshot.Records[i]
		if r.Key.Path != path || r.Key.Target != target || r.Key.VerificationID != "" || r.Summary.ValidUntilUnixMS <= now {
			continue
		}
		count += len(r.Events)
		switch r.Key.Level {
		case routing.TargetEvidenceDial:
			dial = r.Summary.LastObservedUnixMS
		case routing.TargetEvidenceBidirectional:
			delivery = r.Summary.LastObservedUnixMS
		}
	}
	return count*2 >= int(e.snapshot.Limits.EventsPerEntry) && dial > delivery && dial <= now && now-dial < responseComparisonTTLMS
}

// A fast reply on a persistent connection can otherwise stay invisible
// until EOF. When three current replies qualified this path and visits
// are spaced apart, request one window on the next real read. This is
// only a reporting hint: no synthetic evidence, extra packet or timer.
func (e *runtimeEnhancementTargetLearningEntry) pacedReplyDue(id string, health []routing.ScopedNativeRankHealth, now int64) bool {
	if !e.nativeAuthenticated || id == "" || len(e.responseStarts) < shortExplorationSamples {
		return false
	}
	// Publication order may differ from receipt time. A recently
	// arrived older window must not conceal a newer, live reply.
	var last *runtimeScopedResponseStart
	for i := len(e.responseStarts) - 1; i >= 0; i-- {
		r := &e.responseStarts[i]
		if r.CandidateIdentity != id {
			continue
		}
		if r.ObservedAtUnixMS > now || now-r.ObservedAtUnixMS < shortTrialSpacingMS {
			return false
		}
		if last == nil || last.ObservedAtUnixMS < r.ObservedAtUnixMS {
			last = r
		}
	}
	if last == nil || now-last.ObservedAtUnixMS >= 2*shortSlowRetryMS || last.ValidUntilUnixMS <= now ||
		last.ElapsedMS == 0 || last.ElapsedMS > promptFirstResponseMS || last.postHelloClosed != 0 || last.InitialDataMS != 0 {
		return false
	}
	for i := range health {
		h := &health[i]
		if h.Identity == id {
			return h.Health.State == routing.PathHealthHealthy && !shortPathFailed(h.Health, now) &&
				h.Health.ResponseStartSampleCount >= shortExplorationSamples && h.Health.ResponseStartWaitingP50MS > 0 &&
				h.Health.ResponseStartWaitingP50MS <= promptFirstResponseMS
		}
	}
	return false
}

// Prefer one early window at a meaningful data boundary when the same
// target recently reached one. A change back to small replies must not
// be hidden indefinitely. This hint has no effect on scoring or debits.
func (e *runtimeEnhancementTargetLearningEntry) nextObservation(now int64) responseMeasurement {
	if n := len(e.responseStarts); n > 0 {
		last := e.responseStarts[n-1]
		if last.InitialDataMS > 0 && last.ObservedAtUnixMS <= now && now-last.ObservedAtUnixMS < responseComparisonTTLMS && now < last.ValidUntilUnixMS {
			return measureInitialData
		}
	}
	return measureFirstReply
}

func (m responseMeasurement) waiting(s runtimeScopedResponseStart) uint32 {
	switch m {
	case measureFirstReply:
		return s.ElapsedMS
	case measureInitialData:
		return s.InitialDataMS
	case measurePayload:
		return s.PayloadMS
	case measureSmall, measureMiddle, measureLarge:
		if s.burst.phase == m {
			return s.burst.ms
		}
		return 0
	default:
		return 0
	}
}

// Project the detached samples onto a common end point. A fast ServerHello
// alone must not qualify or win a comparison of received data. Never change
// the first-byte ledger or extend a sample's original validity.
func (m responseMeasurement) comparable(samples []runtimeScopedResponseStart) []runtimeScopedResponseStart {
	if m == measureNone {
		return samples
	}
	out := samples[:0]
	for _, s := range samples {
		ms := m.waiting(s)
		if ms == 0 {
			continue
		}
		if m.dataBoundary() {
			s.ObservedAtUnixMS = max(s.ObservedAtUnixMS, s.StartedAtUnixMS+int64(ms))
		}
		s.ElapsedMS, s.ShortExchangeMS = ms, 0
		out = append(out, s)
	}
	return out
}

// Check independent rounds at each boundary without changing the
// detached samples needed for the next phase. A burst contributes at
// most one round even if reads overlap only in their later phase.
func (m responseMeasurement) independent(samples []runtimeScopedResponseStart) bool {
	if len(samples) > maxResponseStartsPerCandidate {
		return false
	}
	var tmp [maxResponseStartsPerCandidate]runtimeScopedResponseStart
	n := copy(tmp[:], samples)
	projected := m.comparable(tmp[:n])
	// Only the last phase can stand for sustained delivery. A
	// measured body tail may overlap the next 512 KiB, while the
	// corresponding early 64 KiB intervals remain independent.
	if m == measurePayload {
		for i := range projected {
			r := &projected[i]
			r.ObservedAtUnixMS = r.deliveryEnd(r.ElapsedMS)
		}
	}
	slices.SortFunc(projected, func(a, b runtimeScopedResponseStart) int { return cmp.Compare(a.StartedAtUnixMS, b.StartedAtUnixMS) })
	return responseRounds(projected, nil) >= shortExplorationSamples
}

func independentInitialData(samples []runtimeScopedResponseStart) bool {
	return measureInitialData.independent(samples)
}

// The progress window for a fast first block can arrive long before
// the rest of a response. Two recent, non-overlapping larger replies on
// this path let the next one reach its own boundary before it spends a
// comparison. This is a hint to wait, never a reason to issue an offer.
// A change in demand or expiration restores ordinary progress handling.
func waitForPayload(samples []runtimeScopedResponseStart, current runtimeScopedResponseStart, now int64) bool {
	var earliestEnd, latestStart int64
	var bodies, other int
	for _, s := range samples {
		if s.AttemptID == current.AttemptID || s.StartedAtUnixMS <= 0 || s.StartedAtUnixMS >= current.StartedAtUnixMS || s.ValidUntilUnixMS <= now ||
			s.ObservedAtUnixMS > now || now-s.ObservedAtUnixMS >= responseComparisonTTLMS {
			continue
		}
		if s.PayloadMS == 0 {
			other++
			continue
		}
		end := s.deliveryEnd(s.PayloadMS)
		if end > current.StartedAtUnixMS {
			continue
		}
		bodies++
		latestStart = max(latestStart, s.StartedAtUnixMS)
		if earliestEnd == 0 || end < earliestEnd {
			earliestEnd = end
		}
	}
	return bodies >= shortExplorationSamples-1 && bodies > other && latestStart >= earliestEnd
}

// Work on a detached phase projection. A single slow exchange or
// several requests in flight at once cannot establish persistent demand.
// A late receipt must not reopen the opportunity behind a newer sample.
func recentResponseRounds(samples []runtimeScopedResponseStart, attempt string) []runtimeScopedResponseStart {
	if len(samples) < shortExplorationSamples || len(samples) > maxResponseStartsPerCandidate {
		return nil
	}
	slices.SortFunc(samples, func(a, b runtimeScopedResponseStart) int { return cmp.Compare(a.StartedAtUnixMS, b.StartedAtUnixMS) })
	if samples[len(samples)-1].AttemptID != attempt {
		return nil
	}
	var cuts [maxResponseStartsPerCandidate + 1]int
	rounds := responseRounds(samples, cuts[:])
	if rounds < shortExplorationSamples {
		return nil
	}
	return samples[cuts[rounds-shortExplorationSamples]:]
}

// A lone slow stream or parallel burst does not justify another request.
// Require three independent intervals, including the current, fresh
// observation. An older, out-of-order receipt cannot restart this window.
// Return the fastest wait used for admission so coverage can reuse this
// exact evidence without sorting the same response window again.
func slowResponseFloor(samples []runtimeScopedResponseStart, current runtimeScopedResponseStart, now int64) uint32 {
	if len(samples) < shortExplorationSamples || current.ElapsedMS <= promptFirstResponseMS || current.ObservedAtUnixMS > now || now-current.ObservedAtUnixMS > observationFreshnessMS {
		return 0
	}
	recent := recentResponseRounds(samples, current.AttemptID)
	if len(recent) == 0 {
		return 0
	}
	low, _ := responseRange(recent)
	// Sparse requests may span more than one offer lifetime. Use the same
	// bounded lookback as other slow paths, without extending the offer:
	// all three rounds must still be individually live, and the newest
	// must be fresh. No cancelled race or missing reply contributes a time.
	if low <= promptFirstResponseMS || now-recent[0].ObservedAtUnixMS >= shortSlowRetryMS {
		return 0
	}
	return low
}

// At claim time rows are still the raw receipts. Keep every row: a
// missing or changed phase must invalidate, not silently skip, a newer
// attempt. Only detached copies are normalized, with no added lifetime.
func (d shortSerialDemand) projectPaced(rows []runtimeScopedResponseStart) {
	for i := range rows {
		r := &rows[i]
		r.ShortExchangeMS = 0
		if d.cadence == measureInitialData {
			r.ElapsedMS = r.InitialDataMS
			r.ObservedAtUnixMS = max(r.ObservedAtUnixMS, r.StartedAtUnixMS+int64(r.InitialDataMS))
		}
	}
}

func (d shortSerialDemand) matchesPhase(r runtimeScopedResponseStart) bool {
	return r.PayloadMS == 0 && r.postHelloClosed == 0 && ((d.cadence == measureFirstReply && r.InitialDataMS == 0) ||
		(d.cadence == measureInitialData && r.InitialDataMS > 0 && r.ElapsedMS == r.InitialDataMS))
}

// A visit can use several concurrent sockets. Keep every member of the
// recent visits for the phase, freshness and fastest-reply checks, but
// credit just one interval per connected group of overlapping reads.
type pacedVisits struct {
	notBefore     int64
	rows          []runtimeScopedResponseStart
	cuts          [maxVisitRows + 1]int
	rounds        int
	trigger       *runtimeScopedResponseStart
	missedOpening string
}

func (d shortSerialDemand) visits(rows []runtimeScopedResponseStart) (v pacedVisits) {
	if len(rows) < 2 || len(rows) > maxVisitRows {
		return v
	}
	d.projectPaced(rows)
	slices.SortFunc(rows, func(a, b runtimeScopedResponseStart) int { return cmp.Compare(a.StartedAtUnixMS, b.StartedAtUnixMS) })
	v.rows = rows
	v.rounds = responseRounds(rows, v.cuts[:])
	if v.rounds > 0 {
		latest := v.round(v.rounds - 1)
		for i := range latest {
			if latest[i].AttemptID == d.attempt {
				v.trigger = &latest[i]
				break
			}
		}
	}
	return v
}

func (v *pacedVisits) round(i int) []runtimeScopedResponseStart {
	return v.rows[v.cuts[i]:v.cuts[i+1]]
}

// The triggering attempt must still belong to the final visit. A later
// simultaneous reply can veto a slow opening, never extend its deadline.
// The caller owns detached receipts, already filtered by native custody.
func (v *pacedVisits) demand(d shortSerialDemand, now int64, count int) (uint32, int64) {
	if v.rounds < count || v.trigger == nil {
		return 0, 0
	}
	trigger := v.trigger
	low, until := trigger.ElapsedMS, trigger.ValidUntilUnixMS
	minGap := int64(2 * shortSlowRetryMS)
	first := v.cuts[v.rounds-count]
	if v.rows[first].StartedAtUnixMS < v.notBefore {
		return 0, 0
	}
	for n := v.rounds - count; n < v.rounds; n++ {
		group := v.round(n)
		if n > v.rounds-count {
			// A real trial may take one of the natural visits.
			gap := group[0].StartedAtUnixMS - v.round(n - 1)[0].StartedAtUnixMS
			if gap > 2*shortSlowRetryMS {
				return 0, 0
			}
			minGap = min(minGap, gap)
		}
		for j := range group {
			row := &group[j]
			if row.CandidateIdentity != d.source || row.explored || row.ElapsedMS <= promptExchangeMS ||
				row.ObservedAtUnixMS > now || row.ValidUntilUnixMS <= now || !d.matchesPhase(*row) ||
				!sameScopedSelectionChainMetadata(row.chain.metadata, trigger.chain.metadata) {
				return 0, 0
			}
			until = min(until, row.ValidUntilUnixMS)
			low = min(low, row.ElapsedMS)
		}
	}
	// When every interval approaches a minute, a fixed one-minute
	// offer cannot fit both the next visit and its setup. Allow 20%
	// slack on the shortest gap, bounded by every original receipt.
	window := min(2*shortSlowRetryMS, max(shortSlowRetryMS, minGap+minGap/5))
	if minGap < shortTrialSpacingMS {
		// Recover only dense demand displaced by socket count. This case
		// must fit the ordinary three-round horizon and its short deadline.
		if count < shortExplorationSamples || d.timeoutAt != 0 || len(v.rows)-first <= maxResponseStartsPerCandidate || now-v.rows[first].ObservedAtUnixMS >= shortSlowRetryMS {
			return 0, 0
		}
		window = responseComparisonTTLMS
	}
	return low, min(until, trigger.ObservedAtUnixMS+window)
}

// A very slow first visit can already pay for one trial. If it timed
// out unused, a second independent visit meeting the same severe bar
// can schedule that exact slot once. Both visits, including every
// concurrent socket, must still be present at claim time.
func (v *pacedVisits) openingDemand(d shortSerialDemand, now int64) (uint32, int64) {
	if d.cadence != measureFirstReply || d.missedOpening == "" || v.rounds != 2 ||
		!slices.ContainsFunc(v.round(0), func(s runtimeScopedResponseStart) bool { return s.AttemptID == d.missedOpening }) {
		return 0, 0
	}
	low, until := v.demand(d, now, 2)
	if low < 2*promptExchangeMS {
		return 0, 0
	}
	return low, until
}

// A trial in a gap contributes a separate visit. A trial alongside an
// ordinary socket is useful timing evidence, but that visit counts once.
// Require the fourth independent slow source visit in the latter case.
func (v *pacedVisits) confirmationRounds(peer runtimeScopedResponseStart) int {
	if peer.StartedAtUnixMS <= 0 || peer.ObservedAtUnixMS < peer.StartedAtUnixMS {
		return 0
	}
	start := v.rounds - shortExplorationSamples
	for i := start; i < v.rounds; i++ {
		group := v.round(i)
		if peer.ObservedAtUnixMS <= group[0].StartedAtUnixMS {
			if i == start {
				return 0
			}
			return shortExplorationSamples
		}
		for _, s := range group {
			if peer.StartedAtUnixMS < s.ObservedAtUnixMS {
				if i+1 < v.rounds && peer.ObservedAtUnixMS > v.round(i + 1)[0].StartedAtUnixMS {
					return 0
				}
				return shortExplorationSamples + 1
			}
		}
	}
	return 0
}

func (d shortSerialDemand) pacedDeadline(rows, peer []runtimeScopedResponseStart, now int64) int64 {
	v := d.visits(rows)
	return v.deadline(d, peer, now)
}

func (v *pacedVisits) deadline(d shortSerialDemand, peer []runtimeScopedResponseStart, now int64) int64 {
	if d.missedOpening != "" {
		if len(peer) != 0 || d.peerAttempt != "" {
			return 0
		}
		_, until := v.openingDemand(d, now)
		return until
	}
	if v.rounds < shortExplorationSamples {
		return 0
	}
	if d.peerAttempt == "" {
		if len(peer) != 0 {
			return 0
		}
		_, until := v.demand(d, now, shortExplorationSamples+1)
		return until
	}
	if len(peer) == 0 || len(peer) >= shortExplorationSamples || peer[len(peer)-1].AttemptID != d.peerAttempt {
		return 0
	}
	d.projectPaced(peer)
	count := v.confirmationRounds(peer[len(peer)-1])
	if count == 0 {
		return 0
	}
	low, until := v.demand(d, now, count)
	if low == 0 {
		return 0
	}
	for _, a := range peer {
		if !a.explored || a.postHelloClosed != 0 || a.ElapsedMS == 0 || low < slowResponseThreshold(a.ElapsedMS) ||
			!d.matchesPhase(a) || a.ValidUntilUnixMS <= now || a.ObservedAtUnixMS > now {
			return 0
		}
		until = min(until, a.ValidUntilUnixMS)
	}
	return until
}

// These are response measurements, not completed short exchanges or speed
// samples. A sustained download, failure or large upload stays in its own lane.
func responseMeasurementAllowed(f RuntimeEnhancementTargetOutcome) bool {
	if f.Kind != "transport_progress" && f.Kind != "transport_closed" || len(f.Windows) == 0 || f.CloseFailed || f.ClosedBulkProgress || f.ClosedDownloadActivity {
		return false
	}
	w := f.Windows[len(f.Windows)-1]
	return w.Terminal == (f.Kind == "transport_closed") && w.UploadEndBytes > 0 && w.UploadEndBytes <= 256<<10 && w.DownloadEndBytes > 0 && w.DownloadEndBytes < 4<<20 &&
		uint64(w.UploadEndBytes) == f.UploadBytes && uint64(w.DownloadEndBytes) == f.DownloadBytes
}

// A server can continue to return its TLS handshake immediately while
// the cost of delivering the same amount of data reverses. Use the
// latest independently proven boundary of either phase. Keep the
// original clocks and attempt IDs in both the score and the detail view.
func currentResponseTimings(samples []runtimeScopedResponseStart) []runtimeScopedResponseStart {
	samples, _ = responseRegime(deliveredTimings(samples))
	samples = measureInitialData.currentTimings(samples)
	return measurePayload.currentTimings(samples)
}

func (m responseMeasurement) currentTimings(samples []runtimeScopedResponseStart) []runtimeScopedResponseStart {
	if len(samples) < 2*shortExplorationSamples || len(samples) > maxResponseStartsPerCandidate {
		return samples
	}
	var times [maxResponseStartsPerCandidate]runtimeScopedResponseStart
	n := 0
	for i := range samples {
		s := &samples[i]
		ms := m.waiting(*s)
		if ms == 0 {
			continue
		}
		end := max(s.ObservedAtUnixMS, s.StartedAtUnixMS+int64(ms))
		if m == measurePayload {
			end = s.deliveryEnd(ms)
		}
		times[n] = runtimeScopedResponseStart{StartedAtUnixMS: s.StartedAtUnixMS, ObservedAtUnixMS: end, ElapsedMS: ms}
		n++
	}
	if n < 2*shortExplorationSamples || 2*n < len(samples) {
		return samples
	}
	recent, _ := responseRegime(times[:n])
	if len(recent) < n {
		since := recent[0].StartedAtUnixMS
		for i := range samples {
			if samples[i].StartedAtUnixMS >= since {
				return samples[i:]
			}
		}
	}
	return samples
}
