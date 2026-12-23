package appservice

import (
	"cmp"
	"slices"

	"github.com/seanbao/netpilot/internal/routing"
)

// Only a change across independent rounds can retire a latency history.
// Group overlapping dial-to-first-byte intervals, including transitive overlap.
// All responses in each round participate in the bounds: a parallel burst
// cannot by itself prove a change or hide a conflicting reply.
func responseRegime(samples []runtimeScopedResponseStart) ([]runtimeScopedResponseStart, bool) {
	const run = shortExplorationSamples
	if len(samples) < 2*run || len(samples) > maxResponseStartsPerCandidate {
		return samples, false
	}
	// Callers provide a detached per-candidate window. The ledger and its
	// original receipt order remain intact even on a change.
	slices.SortFunc(samples, func(a, b runtimeScopedResponseStart) int {
		return cmp.Compare(a.StartedAtUnixMS, b.StartedAtUnixMS)
	})
	var cuts [maxResponseStartsPerCandidate + 1]int
	rounds := responseRounds(samples, cuts[:])
	for i := rounds - run; i >= run; i-- {
		oldMin, oldMax := responseRange(samples[cuts[i-run]:cuts[i]])
		newMin, newMax := responseRange(samples[cuts[i]:cuts[i+run]])
		if oldMin >= slowResponseThreshold(newMax) {
			return samples[cuts[i]:], false
		}
		if newMin >= slowResponseThreshold(oldMax) {
			low, _ := responseRange(samples[cuts[i]:])
			return samples[cuts[i]:], low >= slowResponseThreshold(oldMax)
		}
	}
	return samples, false
}

// Input is ordered by start. A round begins only after all earlier responses
// arrived. Callers needing only a count may omit the boundaries.
func responseRounds(samples []runtimeScopedResponseStart, cuts []int) int {
	var end int64
	n := 0
	for i, s := range samples {
		if s.ElapsedMS == 0 || s.StartedAtUnixMS <= 0 || s.ObservedAtUnixMS < s.StartedAtUnixMS {
			return 0
		}
		if s.StartedAtUnixMS >= end {
			if cuts != nil {
				cuts[n] = i
			}
			n++
		}
		// At millisecond resolution simultaneous sub-ms replies count once.
		end = max(end, s.ObservedAtUnixMS, s.StartedAtUnixMS+1)
	}
	if cuts != nil {
		cuts[n] = len(samples)
	}
	return n
}

func responseRange(samples []runtimeScopedResponseStart) (low, high uint32) {
	low, high = samples[0].ElapsedMS, samples[0].ElapsedMS
	for _, s := range samples[1:] {
		low = min(low, s.ElapsedMS)
		high = max(high, s.ElapsedMS)
	}
	return low, high
}

// Reopen a measured comparison only for both a twofold and a substantial
// absolute difference. Millisecond-scale changes cannot spend more requests.
func slowResponseThreshold(fast uint32) uint32 { return max(2*fast, fast+120) }

// The first recheck already costs a natural connection. Confirm it only
// when even the quickest new primary response is materially slower.
func confirmationThreshold(fast uint32) uint32 { return max(2*fast, fast+80) }

// A change and sustained demand share one comparison budget. An alternative
// may improve even when the incumbent is steady. Wait for at least three
// independent rounds and three ordinary replies per possible recheck. Do
// not probe a prompt incumbent. Its only exception is confirming an
// independent, recent turnaround already observed on an authorized trial.
type responseReview struct {
	measure      responseMeasurement
	responses    []runtimeScopedResponseStart // borrowed for this evaluation only
	window       int64
	since, until int64
	fastest      uint32
	steady       bool
	handover     bool // Only an existing, paid data comparison may cross incumbents.
}

func reviewResponses(active []runtimeScopedResponseStart, slowed bool) (responseReview, bool) {
	const demand = shortExplorationSamples * shortExplorationSamples
	if !slowed {
		if len(active) < demand {
			return responseReview{}, false
		}
		active = active[len(active)-demand:]
		if responseRounds(active, nil) < shortExplorationSamples {
			return responseReview{}, false
		}
	}
	low, _ := responseRange(active)
	at := active[0].ObservedAtUnixMS
	if !slowed {
		if low == 0 {
			return responseReview{}, false
		}
		latest, _ := latestResponseStart(active)
		at = latest.ObservedAtUnixMS
	}
	return responseReview{responses: active, since: active[0].StartedAtUnixMS, until: at + responseComparisonTTLMS, fastest: low, steady: !slowed}, true
}

// A burst can supply nine ordinary replies almost immediately. Keep a
// recently measured, distinctly slower peer out of that same burst, even
// when clock jitter puts it just inside the steady recheck cost ceiling.
// Discovery, a real slowdown, and confirmation of recovery are separate.
func (w responseReview) allowsSteadyRecheck(samples []runtimeScopedResponseStart, latest runtimeScopedResponseStart, now int64) bool {
	if exceedsRecheckCost(latest.ElapsedMS, w.fastest) {
		return false
	}
	return w.measure.dataBoundary() || now-latest.ObservedAtUnixMS >= shortTrialSpacingMS ||
		!deferSlowShortSample(w.responses, samples, now)
}

// A prompt incumbent cannot fund a speculative revisit. It can only
// confirm a peer that just delivered a substantially faster real response.
func (r responseReview) prompt() bool {
	return r.steady && r.fastest <= promptFirstResponseMS
}

// A response below the usual 100ms threshold can still halve waiting.
// Require two independently slow rounds before the improvement, and one
// or two distinct, non-overlapping completed trials after it. The first
// trial is the trigger and counts toward the three-sample limit.
func recoveryDeadline(samples []runtimeScopedResponseStart, recent uint16, primary uint32, now int64) int64 {
	if recent == 0 || recent >= shortExplorationSamples || len(samples) < int(recent)+2 {
		return 0
	}
	slices.SortFunc(samples, func(a, b runtimeScopedResponseStart) int { return cmp.Compare(a.StartedAtUnixMS, b.StartedAtUnixMS) })
	split := len(samples) - int(recent)
	before, after := samples[:split], samples[split:]
	if responseRounds(before, nil) < 2 || responseRounds(after, nil) != len(after) {
		return 0
	}
	_, slowest := responseRange(after)
	// Avoid trading a good route for a marginal single-digit gain.
	if primary < max(2*slowest, slowest+promptFirstResponseMS/4) {
		return 0
	}
	bound := after[0].ObservedAtUnixMS + responseComparisonTTLMS
	for _, s := range before {
		if s.ObservedAtUnixMS >= after[0].StartedAtUnixMS || s.ElapsedMS < slowResponseThreshold(slowest) {
			return 0
		}
		bound = min(bound, s.ValidUntilUnixMS)
	}
	for _, s := range after {
		if !s.explored || s.ObservedAtUnixMS > now {
			return 0
		}
		bound = min(bound, s.ValidUntilUnixMS)
	}
	if bound <= now {
		return 0
	}
	return bound
}

// Only the debit is durable. Keep the original comparison boundary and
// latest peer attempt on the live offer. A steady window can roll forward
// during confirmation but must not move the first offer's deadline.
type shortRecheck struct {
	attempts  uint16 // Including this offer. Only the live receipt can confirm it.
	primaries uint8  // Admitted candidate indices already reviewed in this window.
	measure   responseMeasurement
	// A different path may serve each of at most two confirmations.
	// Each adds a veto; none can create a round or renew its deadline.
	serving         [shortExplorationSamples - 1]string
	primary         string
	since           int64
	lastAlternative string
	steady          bool
	recovery        uint16 // number of actual improved trials before this offer
}

func (r shortRecheck) includes(id string) bool {
	return id != "" && (r.primary == id || slices.Contains(r.serving[:], id))
}

func (r shortRecheck) sources() (ids [shortExplorationSamples]string) {
	ids[0] = r.primary
	copy(ids[1:], r.serving[:])
	return ids
}

func (r shortRecheck) matches(w responseReview) bool {
	if (r.recovery > 0) != w.prompt() || r.steady != w.steady || r.measure != w.measure && (r.measure.dataBoundary() || w.measure.dataBoundary()) {
		return false
	}
	return w.since == r.since || r.steady && w.since > r.since
}

func (r shortRecheck) reference(e runtimeEnhancementTargetLearningEntry, id string, now int64) (responseReview, bool) {
	rows := r.measure.comparable(scopedResponseStartSamples(e, id, now, true))
	if id != r.primary && !r.steady && r.measure.dataBoundary() {
		// Another incumbent never funds a comparison. Its own ordinary,
		// post-change measurements can only tighten the lead required for
		// an already-paid round. Missing data or a quick recovery vetoes it.
		var fast uint32
		for _, s := range rows {
			if !s.explored && s.StartedAtUnixMS >= r.since && (fast == 0 || s.ElapsedMS < fast) {
				fast = s.ElapsedMS
			}
		}
		return responseReview{measure: r.measure, fastest: fast, since: r.since}, fast > 0
	}
	active, slow := responseRegime(rows)
	w, ok := reviewResponses(active, slow)
	w.measure = r.measure
	return w, ok && r.matches(w)
}

// A change in the ranking of the intervening ordinary connection
// cannot justify a new trial. It can confirm a paid trial only if both
// the original slowdown and the advantage over this successor still hold.
func (e *runtimeEnhancementTargetLearningEntry) followDataRecheck(w responseReview, s runtimeScopedResponseStart, retry *runtimeShortExplorationRetry, now int64) responseReview {
	last := e.shortOffer
	if retry != nil {
		last = retry.offer
	}
	if last == nil || last.recheck == nil || last.recheck.steady || last.measure != w.measure || last.until <= now ||
		last.candidate == s.CandidateIdentity || last.recheck.primary == s.CandidateIdentity {
		return w
	}
	prev := last.recheck
	if retry != nil {
		// A write retry reuses the exact sources, proof and bound of the
		// unpublished receipt. It cannot attach another incumbent.
		if !prev.includes(s.CandidateIdentity) {
			return w
		}
	} else if a := e.shortAttempt; a.offer != last || !a.answered || a.at >= s.StartedAtUnixMS || prev.attempts >= shortExplorationSamples {
		return w
	}
	orig, ok := prev.reference(*e, prev.primary, now)
	if !ok {
		return w
	}
	// The triggering observation already passed slowResponseDemand. The
	// full history of every incumbent is checked again before allocation.
	orig.window, orig.handover = w.window, true
	orig.fastest = min(orig.fastest, s.ElapsedMS)
	return orig
}

func (r shortRecheck) current(e runtimeEnhancementTargetLearningEntry, candidate string, now int64) bool {
	if scopedTransferChainWithdrawn(e) || !scopedComparisonWriteCurrent(e) || e.bulkActivity != nil && now < e.bulkActivity.until {
		return false
	}
	w, ok := r.reference(e, r.primary, now)
	if !ok {
		return false
	}
	for _, id := range r.serving {
		if id == "" {
			continue
		}
		other, live := r.reference(e, id, now)
		if !live {
			return false
		}
		w.fastest = min(w.fastest, other.fastest)
	}
	samples := r.measure.comparable(scopedResponseStartSamples(e, candidate, now, true))
	latest, ok := latestResponseStart(samples)
	if !ok || latest.AttemptID != r.lastAlternative || r.attempts == 0 || r.attempts > shortExplorationSamples {
		return false
	}
	if r.recovery != 0 {
		return recoveryDeadline(samples, r.recovery, w.fastest, now) > 0
	}
	if r.attempts == 1 {
		return !r.steady || w.allowsSteadyRecheck(samples, latest, now)
	}
	// An offer can wait while the serving path improves. At claim time
	// require the original measured lead to hold against the new window.
	return recheckResponsesMatch(samples, r.since, w.fastest, r.attempts-1)
}

func latestResponseStart(samples []runtimeScopedResponseStart) (runtimeScopedResponseStart, bool) {
	if len(samples) == 0 {
		return runtimeScopedResponseStart{}, false
	}
	return slices.MaxFunc(samples, func(a, b runtimeScopedResponseStart) int { return cmp.Compare(a.ObservedAtUnixMS, b.ObservedAtUnixMS) }), true
}

// The exact original needs no new direction grant. Require the live
// permission on the other endpoint, even when returning to that original.
// The caller rechecks the rule, candidate set and actual group membership.
func (b *RuntimeEnhancementBinding) allowsRecheck(q RuntimeEnhancementTargetQuery, primary string, c routing.ScopedNativeRankCandidate) bool {
	if primary == c.Identity || !slices.Contains(q.Candidates, c) ||
		c.Identity != q.OriginalCandidateIdentity && !b.allowsShortCandidate(q, c) {
		return false
	}
	return slices.ContainsFunc(q.Candidates, func(source routing.ScopedNativeRankCandidate) bool {
		return source.Identity == primary && (source.Identity == q.OriginalCandidateIdentity || b.allowsShortCandidate(q, source))
	})
}

// A routine check that settled before a real slowdown can be followed
// by a new review of the measured slowdown. Coverage of another member may replace
// the current offer. Retain only a receipt in the live learning view,
// with no trial or execution rights. Reloads cannot restore it.
type answeredSteadyReview struct {
	original, primary string
	measure           responseMeasurement
	primaries         uint8
	window, answered  int64
	round             uint16
}

// The allowance is shared by the target, not by every connection. A new
// serving primary can justify an independent comparison. It cannot move
// an existing trial or reset a spent primary. This state exists only in
// the live view. A cache reload restores the debits and none of the offers.
func (e *runtimeEnhancementTargetLearningEntry) recheckRound(q RuntimeEnhancementTargetQuery, primary string, review responseReview, b *runtimeShortExplorationBudget, now int64) (shortRecheck, bool) {
	var bit uint8
	for i, c := range e.candidates {
		if c.Identity == primary {
			bit = 1 << uint(i)
			break
		}
	}
	if bit == 0 {
		return shortRecheck{}, false
	}
	start := shortRecheck{primary: primary, primaries: bit, measure: review.measure, since: review.since, steady: review.steady}
	if b.Rechecks == 0 {
		return start, true
	}
	last, a := e.shortOffer, e.shortAttempt
	if last == nil || last.original != q.OriginalCandidateIdentity || last.issued < b.StartedUnixMS ||
		last.claimedAt.Load() <= 0 || a.offer != last || e.awaitingShortResult(now) {
		return shortRecheck{}, false
	}
	// A past steady check says nothing about three later independent
	// rounds that are now consistently slower. Only those rounds can trigger a fresh
	// comparison from the remaining budget, with a separate deadline.
	if paid := a.steady; !review.steady && b.Rechecks < shortReviewRoundLimit && paid != nil &&
		paid.round == b.Rechecks && paid.window == b.StartedUnixMS && paid.measure == review.measure &&
		paid.original == q.OriginalCandidateIdentity && paid.primary == primary &&
		paid.answered > 0 && paid.answered < review.since && a.answered && a.at < last.until {
		start.primaries |= paid.primaries
		return start, true
	}
	previous := last.recheck
	if previous == nil {
		return shortRecheck{}, false
	}
	// Evidence can redirect ordinary traffic while a much faster trial
	// still needs confirmation. Keep the fixed candidate, first deadline
	// and source. Each serving path can only tighten the required lead.
	if previous.includes(primary) {
		if !previous.steady && previous.primary != primary && !review.handover {
			return shortRecheck{}, false
		}
		if previous.attempts >= shortExplorationSamples || !previous.matches(review) || last.until <= now {
			return shortRecheck{}, false
		}
		return *previous, true
	}
	newSource := previous.steady && previous.serving[0] == "" && a.at < review.since ||
		!previous.steady && review.handover
	if newSource && previous.attempts > 0 && previous.recovery == 0 && last.candidate != primary &&
		previous.attempts < shortExplorationSamples && last.until > now && a.answered &&
		previous.matches(review) {
		check := *previous
		check.serving[previous.attempts-1], check.lastAlternative = primary, a.id
		check.attempts++
		if check.current(*e, last.candidate, now) {
			check.attempts--
			return check, true
		}
	}
	// The new primary must have earned a whole independent demand window
	// AFTER the preceding paid attempt finished. Never make up a missing
	// result, renew an expired offer or spend on a fast steady route.
	if b.Rechecks >= shortReviewRoundLimit || previous.primaries&bit != 0 || !review.steady || review.prompt() ||
		!a.answered || a.at >= last.until || a.at >= review.since {
		return shortRecheck{}, false
	}
	start.primaries |= previous.primaries
	return start, true
}

// The first offer reserves a round. At most two further real connections
// can confirm an actual lead on that exact candidate before the same deadline.
// A persistence retry can publish only the original, already paid offer.
// A quick handover may leave just one ordinary opening on the original.
// An empty original uses the baseline budget. Two or more receipts have
// the regular review path. This middle case still requires three separate
// slow rounds after three fast ones on the current exit, a fully closed
// earlier original and an actual change, never just steady demand.
func (e *runtimeEnhancementTargetLearningEntry) singleOriginalReview(q RuntimeEnhancementTargetQuery, b *runtimeShortExplorationBudget, review responseReview, round shortRecheck, i int, rows []runtimeScopedResponseStart, now int64) bool {
	if len(rows) != 1 || round.attempts != 0 || review.steady || review.measure.dataBoundary() ||
		review.fastest <= promptFirstResponseMS || b.Reserved[i] != 0 || b.Rechecks != 0 || i >= len(e.paths) ||
		e.candidates[i].Identity != q.OriginalCandidateIdentity || e.completedPassive == nil || !e.nativeAuthenticated || e.recentTLSRace(now) {
		return false
	}
	r := &rows[0]
	return !r.explored && r.CandidateIdentity == q.OriginalCandidateIdentity && r.completedInteraction(q, now) &&
		r.interactionEnd < review.since && !exceedsRecheckCost(r.ElapsedMS, review.fastest) &&
		qualifiedInteraction(e.completedPassive.snapshot, e.paths[i], *r, now)
}

func (e runtimeEnhancementTargetLearningEntry) stageShortRecheck(q RuntimeEnhancementTargetQuery, binding *RuntimeEnhancementBinding, primary string, review responseReview, b *runtimeShortExplorationBudget, retry *runtimeShortExplorationRetry, now int64) (runtimeEnhancementTargetLearningEntry, bool) {
	if !binding.permitsFallbackComparison(q) || !sameEnhancementLearningCandidates(q.Candidates, e.candidates) || e.bulkActivity != nil && now < e.bulkActivity.until || !scopedComparisonWriteCurrent(e) || scopedTransferChainWithdrawn(e) {
		return e, false
	}
	until := min(b.StartedUnixMS+defaultTransferDecisionTTLMS, review.until, e.shortCollectionDeadline(now))
	if q.Target.DNSValidUntilUnixMS > 0 {
		until = min(until, q.Target.DNSValidUntilUnixMS)
	}
	if until <= now {
		return e, false
	}
	if retry != nil {
		o := retry.offer
		if o.recheck == nil || !o.recheck.includes(primary) || o.until > until || b.Rechecks == 0 || !o.recheck.current(e, o.candidate, now) {
			return e, false
		}
		if !slices.ContainsFunc(q.Candidates, func(c routing.ScopedNativeRankCandidate) bool {
			return c.Identity == o.candidate && binding.allowsRecheck(q, primary, c)
		}) {
			return e, false
		}
		e.shortAttempt.steady = nil
		e.shortOffer = o
		return e, true
	}
	round, ok := e.recheckRound(q, primary, review, b, now)
	if !ok {
		return e, false
	}
	last := e.shortOffer
	continuing := round.attempts != 0
	if continuing {
		until = min(until, last.until)
	}
	var recovery uint16
	if review.prompt() {
		if review.measure != measureNone || !e.recentShortReply(now) || round.attempts >= shortExplorationSamples-1 {
			return e, false
		}
		recovery = round.attempts + 1
	}
	var primaryDirection string
	for _, c := range e.candidates {
		if c.Identity == primary {
			primaryDirection = c.Direction
			break
		}
	}
	var best runtimeScopedResponseStart
	var differentDirection, priorServingPath bool
	for i, c := range e.candidates {
		if (continuing || recovery > 0) && c.Identity != last.candidate || !binding.allowsRecheck(q, primary, c) {
			continue
		}
		samples := review.measure.comparable(scopedResponseStartSamples(e, c.Identity, now, true))
		if len(samples) < max(2, int(b.Reserved[i])+int(round.attempts)) && !e.singleOriginalReview(q, b, review, round, i, samples, now) {
			continue
		}
		latest, ok := latestResponseStart(samples)
		if !ok || latest.ElapsedMS == 0 || latest.StartedAtUnixMS <= 0 || continuing && (latest.StartedAtUnixMS < last.claimedAt.Load() || latest.AttemptID == last.recheck.lastAlternative) {
			continue
		}
		cross := c.Direction != primaryDirection
		if recovery > 0 {
			// Continue only the exact paid attempt. Do not give an unmeasured
			// sibling, a fallback or a merely fast historical peer this slot.
			if latest.AttemptID != e.shortAttempt.id || latest.StartedAtUnixMS < last.claimedAt.Load() {
				continue
			}
			bound := recoveryDeadline(samples, recovery, review.fastest, now)
			if bound == 0 {
				continue
			}
			best = latest
			until = min(until, bound)
			break
		}
		if !continuing && review.steady {
			// The peer must already be measured, entirely older than the
			// recent demand, and cheap enough for one bounded revisit. Very
			// slow peers must wait for a real change or normal expiry.
			if len(samples) < shortExplorationSamples || latest.ObservedAtUnixMS >= round.since ||
				!review.allowsSteadyRecheck(samples, latest, now) {
				continue
			}
		}
		if continuing && latest.AttemptID != e.shortAttempt.id {
			continue
		}
		if !recheckResponsesMatch(samples, round.since, review.fastest, round.attempts) {
			continue
		}
		// When delivery slows, prefer rechecking a comparable path
		// in the other direction to repeating a sibling.
		// An expensive historical loss does not earn that preference.
		prefer := best.ElapsedMS == 0 || latest.ElapsedMS < best.ElapsedMS
		cross = cross && (review.steady || review.measure.dataBoundary() && latest.ElapsedMS < confirmationThreshold(review.fastest))
		if best.ElapsedMS != 0 && cross != differentDirection {
			prefer = cross
		}
		// On a handover, compare a different eligible peer before
		// repeating the route that just proved slower.
		recent := !continuing && b.Rechecks > 0 && last.recheck != nil && c.Identity == last.recheck.primary &&
			now-latest.ObservedAtUnixMS < shortSlowRetryMS && latest.ElapsedMS > review.fastest
		if best.ElapsedMS != 0 && recent != priorServingPath {
			prefer = !recent
		}
		if prefer {
			best, differentDirection, priorServingPath = latest, cross, recent
		}
	}
	if best.ElapsedMS == 0 {
		return e, false
	}
	if !continuing {
		debit := *b
		debit.Rechecks++
		e.shortBudget = &debit
	}
	e.shortAttempt.steady = nil
	round.attempts++
	round.lastAlternative, round.recovery = best.AttemptID, recovery
	e.shortOffer = &runtimeShortExplorationOffer{candidate: best.CandidateIdentity, original: q.OriginalCandidateIdentity, issued: now, until: min(until, best.ValidUntilUnixMS),
		sourceWindow: review.window, measure: review.measure, recheck: &round}
	return e, true
}

func recheckResponsesMatch(samples []runtimeScopedResponseStart, since int64, slow uint32, claimed uint16) bool {
	var fresh uint16
	for _, s := range samples {
		if s.StartedAtUnixMS < since {
			if s.ObservedAtUnixMS >= since {
				return false
			}
			continue
		}
		if !s.explored || s.ElapsedMS == 0 || slow < confirmationThreshold(s.ElapsedMS) {
			return false
		}
		fresh++
	}
	// A normal authorized trial can finish while the primary is still
	// establishing the slowdown. Count this measurement towards the limit.
	return fresh >= claimed && fresh < shortExplorationSamples
}

// The normal request also takes time. Charge the historical *excess* over
// the fastest incumbent sample, not the cost of a request we would send
// anyway. Nine observed replies can justify up to three normal waits of
// extra cost on one trial. Keep subsequent confirmation much stricter.
func exceedsRecheckCost(alternative, primary uint32) bool {
	return primary == 0 || alternative > primary && uint64(alternative-primary) > uint64(shortExplorationSamples)*uint64(primary)
}
