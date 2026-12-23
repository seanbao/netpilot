package appservice

import (
	"context"
	"math"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// Sampling a different proxy with a whole request costs more than a
// cancellable handshake. Bind that opportunity to the serving path and
// the independent replies that still show a need for a comparison.
type shortSerialDemand struct {
	source, attempt string
	cadence         responseMeasurement
	peerAttempt     string // Exact companion receipt for a paced lead or a second opening.
	missedOpening   string // Exact, unclaimed opening used only to validate the same slot.
	timeoutEvidence *shortTimeoutEvidence
	timeoutAt       int64  // A measured path may spend one review after an isolated dial timeout.
	openings        int    // Small, confirmed replies on a still-open original.
	baseline        uint16 // One-based debit for completing the original's missing short comparison.
}

// Each call owns its detached rows. Use the same phase in three independent
// rounds: a busy burst, a single outlier or an idle Close is not demand.
func (d shortSerialDemand) deadline(rows []runtimeScopedResponseStart, now int64) int64 {
	if len(rows) < shortExplorationSamples || len(rows) > maxResponseStartsPerCandidate {
		return 0
	}
	for i := range rows {
		if rows[i].ShortExchangeMS > 0 {
			rows[i].ObservedAtUnixMS = max(rows[i].ObservedAtUnixMS, rows[i].shortObserved)
		}
	}
	recent := recentResponseRounds(rows, d.attempt)
	if len(recent) == 0 {
		return 0
	}
	newest := recent[len(recent)-1]
	first, exchange := true, true
	until := min(newest.ObservedAtUnixMS+responseComparisonTTLMS, recent[0].ObservedAtUnixMS+shortSlowRetryMS)
	for _, s := range recent {
		if s.CandidateIdentity != d.source || s.explored || s.ObservedAtUnixMS > now {
			return 0
		}
		first = first && s.ElapsedMS > promptFirstResponseMS
		exchange = exchange && s.ShortExchangeMS > promptExchangeMS && s.shortObserved > 0
		until = min(until, s.ValidUntilUnixMS)
	}
	if !first && !exchange {
		return 0
	}
	return until
}

// The spent allowance survives storage and uncertainty. An unclaimed offer
// exists only in the live authenticated view that committed the triggering
// business receipt. Restoring bytes can never reissue that offer.
type runtimeShortExplorationBudget struct {
	StartedUnixMS int64
	Reserved      []uint16
	// Number of comparison rounds reserved in the original window.
	// A restored debit alone cannot start or continue a round.
	Rechecks uint16 `json:",omitempty"`
}

type runtimeShortExplorationOffer struct {
	endpointUsed        atomic.Bool  // One cold sibling may use this trial after a full independent quorum.
	waitSince           atomic.Int64 // Monotonic, never serialized or used as evidence.
	coverage            shortCoverageReservation
	backgroundStarted   atomic.Bool
	background          atomic.Pointer[backgroundHandshakeResult]
	deferredAt          atomic.Int64 // First actual deferral, never a renewed deadline or a second debit.
	original, candidate string
	confirmAttempt      string // Second completed short trial, used only to finish this pair.
	source              string // Serving path for a comparison against the exact original.
	recheck             *shortRecheck
	issued, until       int64
	firstMeasurement    bool
	postHello           bool
	retryOnly           bool // One natural retry after a long live wait, never a continuing preference.
	waits               postHelloPair
	measure             responseMeasurement
	sourceWindow        int64
	quiet               *scopedQuietHistory
	serial              *shortSerialDemand
	claimedAt           atomic.Int64
}

// Private to a single established flow under cache.mu. A failed final check
// publishes no offer. Retrying the original receipt reruns the same admission
// checks without consuming another candidate or extending either deadline.
type runtimeShortExplorationRetry struct {
	offer  *runtimeShortExplorationOffer
	budget *runtimeShortExplorationBudget
}

const (
	shortExplorationSamples = 3
	shortReviewRoundLimit   = 3
	promptFirstResponseMS   = 100
	promptExchangeMS        = 250
	shortSlowRetryMS        = 60_000
	shortTrialSpacingMS     = 15_000
)

// An extra measurement spends a real request. Give a clearly slower path a
// rest without changing its health, ordinary rank or eligibility for fallback.
// Use only live samples from this target and chain, compare like timings and
// expire from the alternative's observation, never from subsequent successes.
func deferSlowShortSample(primary, alternative []runtimeScopedResponseStart, now int64) bool {
	if len(primary) < shortExplorationSamples || len(alternative) == 0 {
		return false
	}
	var recent [shortExplorationSamples]runtimeScopedResponseStart
	for _, s := range primary {
		for i, prior := range recent {
			if s.ObservedAtUnixMS > prior.ObservedAtUnixMS {
				recent[i], s = s, prior
			}
		}
	}
	exchange := true
	for _, s := range recent {
		if s.ElapsedMS == 0 || s.ObservedAtUnixMS > now || now-s.ObservedAtUnixMS >= shortSlowRetryMS {
			return false
		}
		exchange = exchange && s.ShortExchangeMS > 0
	}
	// Coverage can keep observations longer than the pause. An old result
	// neither cancels a new pause nor counts toward the two-sample test.
	fresh := 0
	var latest int64
	bestReply, bestExchange := uint32(math.MaxUint32), uint32(math.MaxUint32)
	for _, s := range alternative {
		if s.ObservedAtUnixMS > now {
			return false
		}
		if now-s.ObservedAtUnixMS >= shortSlowRetryMS {
			continue
		}
		fresh++
		latest = max(latest, s.ObservedAtUnixMS)
		bestReply = min(bestReply, s.ElapsedMS)
		bestExchange = min(bestExchange, s.ShortExchangeMS)
	}
	if fresh == 0 || bestReply == 0 {
		return false
	}
	exchange = exchange && bestExchange > 0
	wait := func(s runtimeScopedResponseStart) uint32 {
		if exchange {
			return s.ShortExchangeMS
		}
		return s.ElapsedMS
	}
	// Even the best alternative must trail all three recent primary replies.
	a, b, c := wait(recent[0]), wait(recent[1]), wait(recent[2])
	slowest := max(a, b, c)
	threshold := max(2*slowest, slowest+350)
	// For one short interval after an actual loss, tolerate a single
	// moderate spike. Keep the full 350 ms margin over the worst reply,
	// and require twice the median across three disjoint observations.
	// Slow service, a new competitive reply or expiry ends this relief.
	if now-latest < shortTrialSpacingMS && slowest < 2*promptExchangeMS &&
		recent[2].StartedAtUnixMS > 0 &&
		max(recent[2].ObservedAtUnixMS, recent[2].StartedAtUnixMS+int64(c)) < recent[1].StartedAtUnixMS &&
		max(recent[1].ObservedAtUnixMS, recent[1].StartedAtUnixMS+int64(b)) < recent[0].StartedAtUnixMS {
		median := medianReplyMS(a, b, c)
		threshold = max(2*median, slowest+350)
	}
	// After two independent measurements, avoid a third slow request when
	// even the fastest alternative trails the worst of all three recent
	// primary samples by both 4x and 160 ms. This only spaces out trials.
	if fresh >= 2 {
		threshold = min(threshold, max(4*slowest, slowest+160))
	}
	if exchange {
		return bestExchange >= threshold
	}
	return bestReply >= threshold
}

// Use the slower of at most two observations to schedule confirmation.
// This does not supply health or a latency prior to Rank.
func backupSampleWait(samples []runtimeScopedResponseStart) uint32 {
	var wait uint32
	for _, s := range samples {
		w := s.ShortExchangeMS
		if w == 0 {
			w = s.ElapsedMS
		}
		wait = max(wait, w)
	}
	return wait
}

// DirectOpeningWindow is an observation hint for the original DIRECT
// path. It carries no dial permission, preference or lifetime extension.
func (t *RuntimeEnhancementTargetSelectionTicket) DirectOpeningWindow(candidate string) time.Duration {
	if t == nil || t.private == nil || candidate == "" {
		return 0
	}
	q := &t.private.facts.Query
	if q.OriginalAdapter != "DIRECT" || candidate != q.OriginalCandidateIdentity || len(q.Candidates) < 2 {
		return 0
	}
	return promptExchangeMS * time.Millisecond
}

func (p *runtimeEnhancementTargetLearner) stageShortExploration(e runtimeEnhancementTargetLearningEntry, f *runtimeScopedTransferFlow, facts RuntimeEnhancementTargetOutcome, now int64, receipt RuntimeEnhancementTargetOutcomeWitness) runtimeEnhancementTargetLearningEntry {
	q := facts.Query
	selection := facts.Selection
	completed := smallCompletedExchange(facts)
	if !completed && (!responseMeasurementAllowed(facts) || e.bulkActivity != nil && now < e.bulkActivity.until) {
		return e
	}
	collectionUntil := e.shortCollectionDeadline(now)
	if selection == nil || (selection.ActualAttemptLane != "rank_selected" && selection.ActualAttemptLane != "tls_hello_race") ||
		selection.RankBasis == string(routing.RoutePlanReasonPostHelloReply) ||
		facts.ClosedBulkProgress ||
		q.Target.Identity.Protocol != routing.TargetTCP || len(e.candidates) < 2 || f.trial != nil ||
		!p.collection.private.catalog.shortExplorationAllowed(f.lease, q) ||
		collectionUntil <= now || !scopedTransferControlEnabled(p.collection.private.store, p.profile.ID, q.Target.Identity) {
		return e
	}
	if selection.RankBasis == string(routing.RoutePlanReasonShortExploration) {
		if completed && !facts.CloseFailed && selection.ActualAttemptLane == "rank_selected" {
			return p.finishInteraction(e, f, facts, now, collectionUntil)
		}
		return e
	}
	if facts.CloseFailed {
		// A proxy may finish a response with FIN + STOP_SENDING(0). An
		// actual I/O failure, reset or unattested close remains ineligible.
		peer, ok := receipt.(interface{ TargetTCPPeerFinishedResponse() bool })
		if !ok || !peer.TargetTCPPeerFinishedResponse() {
			return e
		}
	}
	// A pending trial normally stops all staging. A concurrent completion
	// on the original DIRECT path may still veto an unclaimed first trial.
	pending := e.awaitingShortResult(now)
	if pending && (!completed || q.OriginalAdapter != "DIRECT" ||
		facts.CandidateIdentity != q.OriginalCandidateIdentity ||
		!e.shortOffer.firstMeasurement || e.shortOffer.claimedAt.Load() != 0) {
		return e
	}
	binding := &f.lease.private.binding
	backupGroup := q.OriginalAdapter == "DIRECT" && len(q.Candidates) > 2
	// The trigger must be an authenticated response on this exact attempt.
	// A dial result, a previous session or an upload alone cannot substitute.
	samples := scopedResponseStartSamples(e, facts.CandidateIdentity, now, true)
	sampleIndex := slices.IndexFunc(samples, func(s runtimeScopedResponseStart) bool { return s.AttemptID == facts.AttemptID })
	if sampleIndex < 0 {
		return e
	}
	sample := samples[sampleIndex]
	if sample.postHelloClosed > 0 {
		if (completed || sample.postHelloCancel != nil) && !pending && !facts.CloseFailed && sample.postHelloClosed == facts.ObservedAtUnixMS &&
			now >= sample.postHelloClosed && now-sample.postHelloClosed <= observationFreshnessMS &&
			p.collection.private.catalog.matchedProfileFallback(q) && binding.permitsFallbackComparison(q) &&
			sameEnhancementLearningCandidates(q.Candidates, e.candidates) {
			return e.offerAfterHello(f, facts, samples, now, collectionUntil)
		}
		return e
	}
	// A measured later burst can contradict a successful handshake. It
	// competes in the same data-boundary budget, never the cold dial budget.
	if sample.burst.ms > 0 && e.bulkActivity != nil && now < e.bulkActivity.until {
		return e
	}
	if completed && sample.burst.ms > 0 && binding.permitsFallbackComparison(q) &&
		p.collection.private.catalog.matchedProfileFallback(q) && !earlyBurst(samples, sample) {
		completed = false
	}
	if backupGroup {
		// A verified TLS race can compare another member on the next
		// handshake. Do not spend a whole request sampling its loser.
		if (completed && e.recentTLSRace(now) && e.backupSerial == 0) || !slices.ContainsFunc(q.Candidates, func(c routing.ScopedNativeRankCandidate) bool {
			return c.Identity == facts.CandidateIdentity
		}) {
			return e
		}
	}
	early := len(samples) < shortExplorationSamples
	short := qualifiesShortResponse(f.facts.StartedAtUnixMS, sample.ObservedAtUnixMS, facts)
	// A responsive DIRECT exchange leaves little room for a speculative
	// full request on a relay. Re-evaluate on every completion. A slow
	// response, even with a quick TLS first byte, can still earn a trial.
	match := p.collection.private.catalog.matchedProfileFallback(q)
	prompt := short && sample.ElapsedMS > 0 && sample.ElapsedMS <= promptFirstResponseMS && facts.ObservedAtUnixMS-f.facts.StartedAtUnixMS <= promptExchangeMS
	promptAt := facts.ObservedAtUnixMS
	if !prompt && completed && facts.ClosedPromptDelivery && !facts.CloseFailed && match &&
		facts.DownloadBytes > 0 && facts.DownloadBytes <= 256<<10 && facts.UploadBytes > 0 && facts.UploadBytes <= 256<<10 &&
		q.OriginalAdapter == "DIRECT" && q.OriginalCandidateIdentity == facts.CandidateIdentity &&
		sample.ElapsedMS > 0 && sample.ElapsedMS <= promptFirstResponseMS {
		// A prompt exchange can be followed by an idle open socket. Native
		// requires a second turn for small replies and bounds the tail.
		// This can veto a trial, never invent an exchange duration or
		// qualify a slow response.
		prompt = true
		promptAt = sample.ObservedAtUnixMS
		if promptAt > now || now-promptAt >= shortSlowRetryMS {
			return e // A delayed close cannot start or refresh a veto.
		}
	}
	promptDirect := prompt && match && slices.ContainsFunc(e.candidates, func(c routing.ScopedNativeRankCandidate) bool {
		return c.Identity == facts.CandidateIdentity && c.Direction == "direct"
	})
	if promptDirect && q.OriginalAdapter == "DIRECT" && facts.CandidateIdentity == q.OriginalCandidateIdentity {
		// Remember a complete prompt DIRECT exchange even when no TLS
		// timing exists (for example a plain HTTP request). This live
		// veto cannot promote an exit or survive a reload.
		e.promptDirectUntil = max(e.promptDirectUntil, min(sample.ValidUntilUnixMS, promptAt+shortSlowRetryMS))
		if o := e.shortOffer; o != nil && o.firstMeasurement && o.claimedAt.Load() == 0 {
			// A simultaneous exchange recovered before this offer was
			// claimed. Only the committed view can withdraw it.
			e.shortOffer = nil
		}
	}
	// Separate confirmation from discovery. Give the confirmed carrier
	// a normal observation window, but don't let a busy site renew that
	// protection or conceal a sustained reversal.
	if o := e.shortOffer; o != nil && o.confirmAttempt != "" && e.shortAttempt.answered && o.candidate == facts.CandidateIdentity &&
		e.shortAttempt.at > 0 && e.shortAttempt.at <= now && now-e.shortAttempt.at < shortTrialSpacingMS &&
		match && f.shortRetry == nil && sample.ElapsedMS > 0 && sample.ElapsedMS <= promptExchangeMS &&
		sample.InitialDataMS == 0 && sample.PayloadMS == 0 && facts.ObservedAtUnixMS-f.facts.StartedAtUnixMS <= promptExchangeMS &&
		facts.UploadBytes < 64<<10 && facts.DownloadBytes < 64<<10 && !facts.CloseFailed &&
		!confirmedWindowComplete(samples, e.shortAttempt.at) {
		return e
	}
	// Keep a just-delivered, fast small exchange on its measured path.
	// Issuing a new unknown-member reservation here would displace the
	// original receipt before the next Rank. A stall, a different phase or
	// a slower reply still enters normal review and can retract the lead.
	if d := e.recentDelivery; d != nil && !d.quorumOnly && f.shortRetry == nil && d.until > now && d.winner == facts.CandidateIdentity &&
		sample.ElapsedMS > 0 && sample.ElapsedMS <= promptFirstResponseMS && sample.InitialDataMS == 0 && sample.PayloadMS == 0 &&
		(!completed || prompt) {
		return e
	}
	if pending || promptDirect && f.shortRetry == nil && !e.recentShortReply(now) {
		return e
	}
	// A difference of a few milliseconds around the prompt boundary
	// cannot justify moving a complete responsive request to an unknown
	// relay. Sustained waits, slow ends, failures and TLS fallback keep
	// their own independent evidence and budgets.
	if early && short && match && q.OriginalAdapter == "DIRECT" && facts.CandidateIdentity == q.OriginalCandidateIdentity &&
		f.shortRetry == nil && sample.ElapsedMS > promptFirstResponseMS &&
		facts.ObservedAtUnixMS-f.facts.StartedAtUnixMS <= promptExchangeMS && !relayOpeningDemand(samples, sample, now) {
		return e
	}
	// A still-pending cold batch may already have spent the first visit.
	// Do not let the original's first read or close pay for a second one.
	if early && p.pendingOpeningTrial(f.key, now) {
		return e
	}
	// A group must not hide the separately granted DIRECT direction.
	// Before three normal samples, an original proxy can spend only one
	// first measurement on DIRECT, for the actual MATCH.
	earlyDirect := false
	var measure responseMeasurement
	var slowFloor uint32
	var paced *pacedVisits
	var serial *shortSerialDemand
	var openingUntil int64
	missedOpening := e.shortOffer.unusedOpening(now)
	if missedOpening != "" && (completed || facts.CandidateIdentity != q.OriginalCandidateIdentity || facts.UploadBytes >= 64<<10 || now < e.promptDirectUntil || e.recentTLSRace(now)) {
		missedOpening = ""
	}
	if !completed && early && missedOpening == "" {
		// First comparison only. No request on a different root can pay
		// for it. Ordinary budget and candidate filters still apply.
		if !match || !binding.permitsFallbackComparison(q) || !sameEnhancementLearningCandidates(q.Candidates, e.candidates) ||
			!e.nativeAuthenticated || facts.Kind != "transport_progress" || facts.DownloadBytes >= 64<<10 || facts.UploadBytes >= 64<<10 ||
			facts.CandidateIdentity != q.OriginalCandidateIdentity || selection.ActualAttemptLane != "rank_selected" ||
			selection.SelectedCandidateIdentity != facts.CandidateIdentity || e.recentTLSRace(now) || now < e.promptDirectUntil ||
			now-sample.ObservedAtUnixMS > observationFreshnessMS || e.shortBudget != nil && now < e.shortBudget.StartedUnixMS+defaultTransferDecisionTTLMS && f.shortRetry == nil {
			return e
		}
		serial = &shortSerialDemand{source: facts.CandidateIdentity, attempt: facts.AttemptID, openings: len(samples)}
		if len(samples) == 2 {
			serial.peerAttempt = samples[1-sampleIndex].AttemptID
		}
		openingUntil = serial.openingDeadline(samples, now)
		if openingUntil <= now {
			return e
		}
		measure, earlyDirect = measureFirstReply, q.OriginalAdapter != "DIRECT"
	} else if !completed {
		if !match || !binding.permitsFallbackComparison(q) || !sameEnhancementLearningCandidates(q.Candidates, e.candidates) {
			return e
		}
		if facts.Kind == "transport_progress" && waitForPayload(samples, sample, now) {
			return e
		}
		measure = measureFirstReply
		if sample.burst.ms > 0 {
			if !burstDemand(samples, sample, now) {
				return e
			}
			measure = sample.burst.phase
		} else if sample.PayloadMS > 0 {
			// A larger byte count by itself must not turn two prompt
			// phases into a new demand for a whole application request.
			if sample.InitialDataMS <= promptFirstResponseMS && sample.PayloadMS <= sample.InitialDataMS+promptFirstResponseMS {
				return e
			}
			measure = measurePayload
		} else if sample.InitialDataMS > 0 {
			measure = measureInitialData
		}
		// A race already compared the first reply. Only a slower later phase
		// can justify a different, serial comparison on a future request.
		if selection.ActualAttemptLane == "tls_hello_race" {
			if !measure.dataBoundary() {
				return e
			}
		} else if selection.SelectedCandidateIdentity != facts.CandidateIdentity {
			return e
		}
		// A 30-second offer can be unusable even before expiry: setup
		// itself must fit within that fence. Compare sparse visits before
		// filtering by size so a newer, different response can veto them.
		// Keep the normal timing and limits for larger transfers.
		opening := measure == measureFirstReply && facts.DownloadBytes < 64<<10
		block := measure == measureInitialData && facts.DownloadBytes >= 64<<10 && facts.DownloadBytes <= 256<<10
		if (opening || block) && measure.waiting(sample) > promptExchangeMS && facts.Kind == "transport_progress" &&
			selection.ActualAttemptLane == "rank_selected" && binding.pacedSource(q, facts.CandidateIdentity) {
			d := shortSerialDemand{source: facts.CandidateIdentity, attempt: sample.AttemptID, cadence: measure}
			visits := e.servingVisits(d, samples, now)
			if missedOpening != "" && visits.rounds == 2 && opening {
				d.missedOpening = missedOpening
				slowFloor, _ = visits.openingDemand(d, now)
				visits.missedOpening = missedOpening
			} else {
				slowFloor, _ = visits.demand(d, now, shortExplorationSamples)
			}
			if slowFloor != 0 {
				sample = *visits.trigger
				if now-sample.ObservedAtUnixMS <= observationFreshnessMS {
					paced = &visits
					samples = visits.rows
					early = early || visits.missedOpening != ""
				}
			}
		}
		if paced == nil {
			samples = measure.comparable(samples)
			index := slices.IndexFunc(samples, func(s runtimeScopedResponseStart) bool { return s.AttemptID == facts.AttemptID })
			if index < 0 {
				return e
			}
			sample = samples[index]
			slowFloor = slowResponseFloor(samples, sample, now)
		}
		if slowFloor == 0 {
			return e
		}
	} else if early || !short {
		within := binding.allowsShortDirection("proxy")
		earlyDirect = q.OriginalAdapter != "DIRECT" && within &&
			binding.permitsFallbackComparison(q) && sameEnhancementLearningCandidates(q.Candidates, e.candidates)
		dedicated := !within && (len(e.candidates) == 2 || backupGroup)
		if !match || !(dedicated || earlyDirect) ||
			(!backupGroup && (selection.ActualAttemptLane != "rank_selected" || facts.CandidateIdentity != q.OriginalCandidateIdentity)) ||
			selection.SelectedCandidateIdentity != facts.CandidateIdentity || sample.ElapsedMS == 0 ||
			f.facts.StartedAtUnixMS <= 0 || sample.ObservedAtUnixMS < f.facts.StartedAtUnixMS || sample.ObservedAtUnixMS > facts.ObservedAtUnixMS {
			return e
		}
	}
	b := e.shortBudget
	if b == nil || now >= b.StartedUnixMS+defaultTransferDecisionTTLMS {
		b = &runtimeShortExplorationBudget{StartedUnixMS: now, Reserved: make([]uint16, len(e.candidates))}
	}
	if len(b.Reserved) != len(e.candidates) {
		return e
	}
	retry := f.shortRetry
	if retry != nil && (retry.offer.measure != measure || retry.offer.sourceWindow != 0 && retry.offer.sourceWindow != facts.Windows[len(facts.Windows)-1].Sequence) {
		return e
	}
	if retry != nil && (retry.budget != b || e.shortOffer != nil || retry.offer.original != q.OriginalCandidateIdentity ||
		!sameEnhancementLearningCandidates(q.Candidates, e.candidates) ||
		now < retry.offer.issued || now >= retry.offer.until || retry.offer.claimedAt.Load() != 0) {
		return e
	}
	// First cover the approved branches. A measured slowdown or an active
	// confirmation can interrupt coverage. Steady demand cannot: the same
	// traffic that paid for a first comparison cannot also buy a revisit.
	var review responseReview
	// Every source of new demand competes in the same order. A progress
	// receipt can precede EOF and must not spend the next request on an
	// unknown sibling while a proved reversal still needs confirmation.
	if paced == nil && match && !early && (short || measure != measureNone) && selection.ActualAttemptLane == "rank_selected" && selection.SelectedCandidateIdentity == facts.CandidateIdentity {
		var slowed bool
		samples, slowed = responseRegime(samples)
		review, _ = reviewResponses(samples, slowed)
		review.measure, review.window = measure, facts.Windows[len(facts.Windows)-1].Sequence
		if b.Rechecks != 0 && measure.dataBoundary() {
			review = e.followDataRecheck(review, sample, retry, now)
		}
		follow := review.prompt() && short && (e.recentShortReply(now) || retry != nil)
		if review.fastest != 0 && (!review.steady || b.Rechecks > 0 || follow) {
			if next, ok := e.stageShortRecheck(q, binding, facts.CandidateIdentity, review, b, retry, now); ok {
				return next
			}
		}
	}
	// A grant for only one direction may still recheck its exact original
	// after a sustained slowdown. No other member gets a serial trial.
	if promptDirect || retry != nil && retry.offer.recheck != nil {
		return e
	}
	index := -1
	// An alternate can carry a whole new session after a restart, with no
	// local timing at all on the configured branch. A recheck needs an
	// existing peer window. Fill that gap from the normal coverage budget
	// before spending more user requests on an unmeasured sibling.
	finishing := completed && short && sample.interactionEnd == facts.ObservedAtUnixMS
	waiting := !completed && measure == measureFirstReply && facts.Kind == "transport_progress" && facts.DownloadBytes < 64<<10 && facts.UploadBytes < 64<<10
	if match && (finishing || waiting) && sample.ElapsedMS > promptFirstResponseMS && !facts.CloseFailed &&
		facts.CandidateIdentity != q.OriginalCandidateIdentity && selection.ActualAttemptLane == "rank_selected" &&
		selection.SelectedCandidateIdentity == facts.CandidateIdentity &&
		now >= facts.ObservedAtUnixMS && now-facts.ObservedAtUnixMS < observationFreshnessMS &&
		p.collection.private.planning.Behavior.PrefersInteraction() && binding.permitsFallbackComparison(q) &&
		sameEnhancementLearningCandidates(e.candidates, q.Candidates) && !e.recentTLSRace(now) {
		i := e.candidateIndex(q.OriginalCandidateIdentity)
		if i >= 0 && binding.allowsRecheck(q, facts.CandidateIdentity, e.candidates[i]) {
			// Wait for independent demand before visiting more relays when
			// the group is serving in place of an unmeasured DIRECT root.
			if early && backupGroup && retry == nil && b.Reserved[i] == 0 && len(scopedResponseStartSamples(e, q.OriginalCandidateIdentity, now, true)) == 0 {
				return e
			}
			d := &shortSerialDemand{source: facts.CandidateIdentity, attempt: sample.AttemptID, baseline: b.Reserved[i] + 1}
			if retry != nil {
				d = retry.offer.serial
			}
			if d != nil && d.baseline > 0 && d.attempt == sample.AttemptID {
				if bound := d.originalDeadline(e, q, now, waiting); bound > now {
					// Early progress may precede EOF in the very same writer
					// batch. It can defer a sibling, never buy this comparison.
					if waiting {
						return e
					}
					index, openingUntil, serial = i, bound, d
				}
			}
		}
	}
	// Delivering a 64 or 512 KiB block includes setup and response time.
	// A first-byte threshold alone can spend every other fast download on
	// an unknown relay. Require sustained delay at the measured boundary
	// for discovery. A previously measured peer can still earn a bounded
	// recheck through the reversal or steady-state policy.
	var coverage shortCoverageSelection
	discover := !measure.dataBoundary() || slowFloor > promptExchangeMS
	if index < 0 && discover && (paced != nil || backupGroup || binding.allowsShortDirection("proxy") || facts.CandidateIdentity == q.OriginalCandidateIdentity || measure.dataBoundary()) {
		plan := shortCoverage{
			view: p.cache.view.Load(), key: f.key, matchedFallback: match,
			binding: binding, query: q, budget: b, retry: retry, now: now, primary: sample, responses: samples,
			measure: measure, slowFloor: slowFloor, paced: paced, early: early, directOnly: earlyDirect, backupGroup: backupGroup,
			spaceTrials: prompt && match && !backupGroup && retry == nil,
			reviewGroup: match && !backupGroup && !prompt && !early && (short || measure != measureNone) && len(e.candidates) > 2,
		}
		coverage = e.nextShortSample(plan)
		index = coverage.index
	}
	if index < 0 {
		if review.steady && !review.prompt() && retry == nil && b.Rechecks == 0 && e.shortAttempt.at < review.since {
			next, _ := e.stageShortRecheck(q, binding, facts.CandidateIdentity, review, b, nil, now)
			return next
		}
		return e
	}
	until := min(b.StartedUnixMS+defaultTransferDecisionTTLMS, collectionUntil)
	if early || !short {
		until = min(until, sample.ValidUntilUnixMS)
	}
	if q.Target.DNSValidUntilUnixMS > 0 {
		until = min(until, q.Target.DNSValidUntilUnixMS)
	}
	// Keep initial discovery available when the transport cannot race.
	// After a handshake comparison or several responses on a chosen
	// route, trying an additional relay needs sustained, current demand.
	// A DIRECT rule with a reviewed group also has an established
	// route after three replies. Expiration of a previous race does
	// not turn one late close into a new need for a full relay visit.
	established := !early && (backupGroup || facts.CandidateIdentity != q.OriginalCandidateIdentity)
	// One slow close during startup is not sustained demand when this
	// target just answered promptly. Keep the same three-round check
	// used for an established path, including when there is only one relay.
	if q.OriginalAdapter == "DIRECT" && now < e.promptDirectUntil {
		established = true
	}
	supplement := match && e.candidates[index].Direction == "proxy" && (established || e.recentTLSRace(now))
	if openingUntil > 0 {
		until = min(until, openingUntil)
	} else if completed && (supplement || backupGroup && e.backupSerial != 0) {
		if !short || now < facts.ObservedAtUnixMS || now-facts.ObservedAtUnixMS > observationFreshnessMS {
			return e
		}
		serial = &shortSerialDemand{source: facts.CandidateIdentity, attempt: sample.AttemptID}
		until = min(until, serial.deadline(samples, now))
	} else if paced != nil {
		demand := coverage.demand
		serial = &demand
		until = min(until, coverage.until)
	} else if measure != measureNone {
		until = min(until, sample.ObservedAtUnixMS+responseComparisonTTLMS)
	}
	if measure.isBurst() {
		until = min(until, e.burstDeadline(facts.CandidateIdentity, facts.AttemptID, measure, now))
	}
	if until <= now {
		return e
	}
	if retry != nil {
		if retry.offer.until > until {
			return e
		}
		e.shortOffer = retry.offer
		return e
	}
	missed := coverage.missed
	replaced := missed != nil && missed.candidate == e.candidates[index].Identity
	// A replacement keeps the exact debit. Only the writer may transfer
	// it from the published offer to this still-private draft.
	if !replaced {
		copyBudget := *b
		if serial != nil && serial.timeoutAt > 0 {
			copyBudget.Rechecks++
		} else {
			copyBudget.Reserved = slices.Clone(b.Reserved)
			copyBudget.Reserved[index]++
		}
		e.shortBudget = &copyBudget
	}
	e.shortOffer = &runtimeShortExplorationOffer{
		candidate: e.candidates[index].Identity, original: q.OriginalCandidateIdentity,
		issued: now, until: until, firstMeasurement: early, serial: serial,
		measure: measure, sourceWindow: facts.Windows[len(facts.Windows)-1].Sequence,
	}
	if serial == nil || serial.baseline == 0 && serial.timeoutAt == 0 {
		e.shortOffer.coverage = shortCoverageReservation{source: facts.CandidateIdentity, attempt: facts.AttemptID, ordinal: e.shortBudget.Reserved[index], replaced: replaced}
	}
	if e.shortOffer.candidate == q.OriginalCandidateIdentity && measure.dataBoundary() {
		e.shortOffer.source = facts.CandidateIdentity
	}
	return e
}

// Do not spend a real short request on the loser of a recent handshake.
// A newer comparison also retires a pending offer even if the user
// returns after the cool-down. This is neither a health penalty nor a
// substitute for measuring delivery of actual data.
func (e *runtimeEnhancementTargetLearningEntry) lostCoverageRace(index int, issued, now int64) bool {
	if index < 0 || index >= len(e.tlsComparedAt) || e.tlsLost&(1<<uint(index)) == 0 {
		return false
	}
	at := e.tlsComparedAt[index]
	return at > 0 && at <= now && (now-at < shortSlowRetryMS || issued > 0 && at >= issued)
}

// A DIRECT rule may compare its fixed root with one explicitly reviewed
// backup group. Native candidate IDs bind that group's retained root and
// an eligible first edge. Native execution rechecks the full selection chain.
func (b *RuntimeEnhancementBinding) allowsDirectBackup(c routing.ScopedNativeRankCandidate) bool {
	if c.Direction != "proxy" || b.Permissions.DirectToProxy == nil || !*b.Permissions.DirectToProxy || len(b.Permissions.OtherGroups) != 1 {
		return false
	}
	group := b.Permissions.OtherGroups[0]
	root, member, ok := strings.Cut(c.Identity, "/")
	if !ok || root == member || !enhancementRuntimeIdentity(root) || !enhancementRuntimeIdentity(member) || !validateEnhancementGrantGroup(group) {
		return false
	}
	return slices.ContainsFunc(b.Roots, func(r RuntimeEnhancementRootBinding) bool {
		return r.RuntimeIdentity == root && r.Name == group.Name && r.SemanticSHA256 == group.SemanticSHA256 && r.MemberSetSHA256 == group.MemberSetSHA256
	})
}

// The same root may contribute several members. Neither an unrelated
// root nor a second DIRECT branch can inherit the comparison permission.
func (b *RuntimeEnhancementBinding) directBackupSet(q RuntimeEnhancementTargetQuery) bool {
	if len(q.Candidates) < 2 || len(q.Candidates) > routing.MaxRoutePlanCandidates {
		return false
	}
	original := false
	for i, c := range q.Candidates {
		if c.Identity == q.OriginalCandidateIdentity {
			if original || c.Direction != "direct" {
				return false
			}
			original = true
		} else if !b.allowsDirectBackup(c) {
			return false
		}
		for _, prev := range q.Candidates[:i] {
			if prev.Identity == c.Identity {
				return false
			}
		}
	}
	return original
}

// A fast handshake can leave the configured exit without a single
// measurement of the response body. Include that exact exit in the same
// finite sample budget as the other candidates. This never authorizes a
// new branch. Check the permission on the serving endpoint at both the
// proposal and the claim, just as for a later recheck.
func (b *RuntimeEnhancementBinding) allowsCoverage(q RuntimeEnhancementTargetQuery, source string, c routing.ScopedNativeRankCandidate, measure responseMeasurement) bool {
	if c.Identity != q.OriginalCandidateIdentity || !measure.dataBoundary() {
		return b.allowsShortCandidate(q, c)
	}
	return source != "" && b.permitsFallbackComparison(q) && b.allowsRecheck(q, source, c)
}

func (b *RuntimeEnhancementBinding) allowsShortCandidate(q RuntimeEnhancementTargetQuery, c routing.ScopedNativeRankCandidate) bool {
	if q.OriginalAdapter == "DIRECT" {
		return b.allowsDirectBackup(c)
	}
	return b.allowsShortDirection(c.Direction)
}

// For a group baseline the separately retained DIRECT root does not require
// permission to switch between group members.
func (b *RuntimeEnhancementBinding) allowsShortDirection(direction string) bool {
	switch direction {
	case "direct":
		return b.Permissions.ProxyToDirect != nil && *b.Permissions.ProxyToDirect
	case "proxy":
		return b.Permissions.WithinOriginalGroup != nil && *b.Permissions.WithinOriginalGroup
	default:
		return false
	}
}

func (c *runtimeCatalogAccepted) shortExplorationAllowed(lease *RuntimeEnhancementExecutionLease, q RuntimeEnhancementTargetQuery) bool {
	b := &lease.private.binding
	r := c.matchedRouteOccurrence(q)
	if r == nil || b.Permissions.WithinOriginalGroup == nil || (r.ResolutionKind != routing.RuleResolutionConcreteRule && r.ResolutionKind != routing.RuleResolutionProfileFallback) {
		return false
	}
	grant := enhancementScopeRule(b.Scope)
	if grant != nil && (grant.BindingOrdinal != r.BindingOrdinal || grant.RuleFingerprint != r.RuleFingerprint ||
		grant.RuleSpace != r.RuleSpace || grant.RuleProviderSemanticSHA256 != q.RuleProviderSemanticSHA256) {
		return false
	}
	if !r.AdapterIsGroup {
		if r.ResolutionKind != routing.RuleResolutionProfileFallback || r.OriginalAdapter != "DIRECT" || r.AdapterKind != "Direct" ||
			grant == nil || grant.OriginalAdapterType != "direct" || grant.OriginalAdapter != r.OriginalAdapter || grant.OriginalGroup != nil ||
			*b.Permissions.WithinOriginalGroup || !b.directBackupSet(q) {
			return false
		}
		return slices.ContainsFunc(b.Roots, func(root RuntimeEnhancementRootBinding) bool {
			return root.Name == "DIRECT" && root.Kind == "Direct" && root.SemanticSHA256 == grant.OriginalAdapterSHA256 &&
				enhancementRuntimeIdentity(root.RuntimeIdentity) && q.OriginalCandidateIdentity == root.RuntimeIdentity+"/"+root.RuntimeIdentity
		})
	}
	if !*b.Permissions.WithinOriginalGroup && (!b.allowsShortDirection("direct") || !slices.ContainsFunc(q.Candidates, func(c routing.ScopedNativeRankCandidate) bool {
		return c.Identity == q.OriginalCandidateIdentity && c.Direction == "proxy"
	})) {
		return false
	}
	if grant != nil {
		return grant.OriginalAdapterType == "group" && grant.OriginalGroup != nil && grant.OriginalGroup.Name == r.OriginalAdapter
	}
	return b.Scope.Kind == "group" && b.Scope.Group != nil && b.Scope.Group.Name == r.OriginalAdapter
}

func (o *runtimeShortExplorationOffer) eligible(health RuntimeEnhancementTargetHealth, now int64) bool {
	if o.claimedAt.Load() != 0 || now < o.issued || now >= o.until || o.retryOnly && now-o.issued > observationFreshnessMS {
		return false
	}
	if d := o.serial; d != nil && d.timeoutAt > 0 {
		for _, row := range health.Health {
			if row.Identity == o.candidate && row.Health.AllowsTimeoutReview(d.timeoutAt, now) {
				return true
			}
		}
		o.claimedAt.CompareAndSwap(0, -1)
		return false
	}
	for _, row := range health.Health {
		if row.Identity == o.candidate && shortPathFailed(row.Health, now) {
			// An unusable offer must not monopolize the rest of the live
			// budget. Withdraw only that opportunity and keep its debit.
			o.claimedAt.CompareAndSwap(0, -1)
			return false
		}
	}
	return true
}

func shortPathFailed(h routing.PathHealth, now int64) bool {
	return h.ConsecutiveFailures > 0 || h.CircuitOpenUntilUnixMS > now ||
		h.State == routing.PathHealthUnhealthy || h.State == routing.PathHealthQuarantined
}

func (t *runtimeScopedSelectionTicket) availableComparison(ctx context.Context, in *routing.ScopedNativeRankInput, health RuntimeEnhancementTargetHealth, cold bool, e *runtimeEnhancementTargetLearningEntry) *runtimeShortExplorationOffer {
	p, lease, key, q := t.learner, t.lease, t.key, t.facts.Query
	members, captures, now := in.OriginalGroup, t.captures, in.NowUnixMS
	offer := e.shortOffer
	// Most plans have no comparison, or have already spent it. Reject these
	// before inspecting the catalog or walking live samples. Only a
	// ranked, eligible measurement may claim the reservation.
	if !e.nativeAuthenticated || offer == nil || offer.claimedAt.Load() != 0 || cold && offer.quiet == nil ||
		offer.original != q.OriginalCandidateIdentity || now < offer.issued || now >= offer.until ||
		offer.until > e.shortCollectionDeadline(now) || e.bulkActivity != nil && now < e.bulkActivity.until ||
		e.trial != nil && now < e.trial.Metadata().ValidUntilUnixMS || !scopedComparisonWriteCurrent(*e) || scopedTransferChainWithdrawn(*e) {
		return nil
	}
	if !p.collection.private.catalog.shortExplorationAllowed(lease, q) ||
		!sameEnhancementLearningCandidates(q.Candidates, e.candidates) ||
		!scopedTransferControlEnabled(p.collection.private.store, p.profile.ID, key.Target) {
		return nil
	}
	if offer.measure.isBurst() && offer.recheck == nil && e.burstDeadline(offer.coverage.source, offer.coverage.attempt, offer.measure, now) < offer.until {
		offer.claimedAt.CompareAndSwap(0, -1)
		return nil
	}
	if (offer.postHello || offer.serial != nil && (offer.serial.cadence != measureNone || offer.serial.openings != 0)) &&
		(!p.collection.private.catalog.matchedProfileFallback(q) || !lease.private.binding.permitsFallbackComparison(q)) {
		offer.claimedAt.CompareAndSwap(0, -1)
		return nil
	}
	if offer.postHello {
		if !t.waitingSourceCurrent(e, offer, now) {
			offer.claimedAt.CompareAndSwap(0, -1)
			return nil
		}
	} else if offer.recheck == nil && offer.quiet == nil && !offer.measure.dataBoundary() {
		index := e.candidateIndex(offer.candidate)
		if e.lostCoverageRace(index, offer.issued, now) {
			offer.claimedAt.CompareAndSwap(0, -1)
			return nil
		}
	}
	if offer.confirmAttempt != "" && (!p.collection.private.catalog.matchedProfileFallback(q) || !lease.private.binding.permitsFallbackComparison(q) ||
		e.confirmationUntil(ctx, q, offer.candidate, offer.confirmAttempt, now) < offer.until) {
		offer.claimedAt.CompareAndSwap(0, -1)
		return nil
	}
	if d := offer.serial; d != nil {
		var deadline int64
		if d.baseline != 0 {
			if offer.candidate == q.OriginalCandidateIdentity && e.shortBudget != nil && p.collection.private.catalog.matchedProfileFallback(q) &&
				lease.private.binding.permitsFallbackComparison(q) && p.collection.private.planning.Behavior.PrefersInteraction() {
				deadline = d.originalDeadline(*e, q, now, false)
			}
		} else {
			rows := scopedResponseStartSamples(*e, d.source, now, true)
			if d.missedOpening != "" && (e.recentTLSRace(now) || now < e.promptDirectUntil) {
				deadline = 0
			} else if d.openings != 0 {
				if !e.recentTLSRace(now) && now >= e.promptDirectUntil {
					deadline = d.openingTrialDeadline(rows, offer.deferredAt.Load(), now)
				}
			} else if d.timeoutAt > 0 {
				if b := e.shortBudget; b != nil && b.Rechecks == 1 && b.StartedUnixMS <= offer.issued && offer.until <= b.StartedUnixMS+defaultTransferDecisionTTLMS {
					v := e.servingVisits(*d, rows, now)
					_, bound, proof := e.timeoutReviewProof(q, e.candidateIndex(offer.candidate), &v, *d, now)
					if prior := d.timeoutEvidence; proof != nil && prior != nil && proof.timeout == prior.timeout && slices.Equal(proof.attempts, prior.attempts) {
						deadline = bound
					}
				}
			} else if d.cadence != measureNone {
				v := e.servingVisits(*d, rows, now)
				deadline = v.deadline(*d, scopedResponseStartSamples(*e, offer.candidate, now, true), now)
			} else {
				deadline = d.deadline(rows, now)
			}
		}
		if deadline < offer.until {
			// A newer reply, a changed chain, or an expired measurement
			// cancels this particular visit without returning its debit.
			offer.claimedAt.CompareAndSwap(0, -1)
			return nil
		}
	}
	if change := offer.recheck; change != nil && (!p.collection.private.catalog.matchedProfileFallback(q) ||
		!lease.private.binding.permitsFallbackComparison(q) || !change.current(*e, offer.candidate, now)) {
		offer.claimedAt.CompareAndSwap(0, -1)
		return nil
	}
	if prior := offer.quiet; prior != nil && (e.quiet != prior ||
		!p.collection.private.catalog.matchedProfileFallback(q) ||
		!lease.private.binding.permitsFallbackComparison(q) ||
		!sameScopedSelectionChainMetadata(prior.chain.metadata, captures[offer.original].metadata) ||
		!scopedNativeChainCaptureCurrentWithContext(ctx, prior.chain) ||
		!prior.silentCurrent(ctx, captures) ||
		e.hasReplySince(offer.original, prior.started, now)) {
		return nil
	}
	// A concurrent ordinary connection may have filled the gap before this
	// claim. Do not sample twice or transfer a spent slot to another branch.
	if offer.firstMeasurement && (p.pendingOpeningTrial(key, now) || len(scopedResponseStartSamples(*e, offer.candidate, now, true)) != 0) {
		offer.claimedAt.CompareAndSwap(0, -1)
		return nil
	}
	// When a reviewed backup is already serving, an unrelated failed
	// default need not suspend comparisons within that same group.
	source := q.OriginalCandidateIdentity
	if offer.coverage.source != "" {
		source = offer.coverage.source
	} else if d := offer.serial; d != nil && d.cadence != measureNone {
		source = d.source
	}
	for _, row := range health.Health {
		if (row.Identity == source || offer.serial != nil && row.Identity == offer.serial.source) && shortPathFailed(row.Health, now) {
			return nil
		}
	}
	if !slices.ContainsFunc(q.Candidates, func(c routing.ScopedNativeRankCandidate) bool {
		if c.Identity != offer.candidate || q.OriginalAdapter != "DIRECT" && c.Direction != "direct" && !slices.Contains(members, c.Identity) {
			return false
		}
		if offer.postHello {
			return lease.private.binding.allowsRecheck(q, offer.source, c)
		}
		if source != q.OriginalCandidateIdentity {
			if q.OriginalAdapter != "DIRECT" && !slices.Contains(members, source) && slices.ContainsFunc(q.Candidates, func(src routing.ScopedNativeRankCandidate) bool {
				return src.Identity == source && src.Direction == "proxy"
			}) {
				return false
			}
			if !lease.private.binding.allowsRecheck(q, source, c) {
				return false
			}
		}
		if d := offer.serial; d != nil && d.cadence != measureNone {
			return lease.private.binding.allowsPaced(q, d.source, c)
		}
		if d := offer.serial; d != nil && d.baseline > 0 {
			i := slices.Index(e.candidates, c)
			return i >= 0 && i < len(e.shortBudget.Reserved) && e.shortBudget.Reserved[i] == d.baseline &&
				lease.private.binding.allowsRecheck(q, d.source, c)
		}
		if change := offer.recheck; change != nil {
			for _, sourceID := range change.sources() {
				if sourceID == "" {
					continue
				}
				if !lease.private.binding.allowsRecheck(q, sourceID, c) ||
					q.OriginalAdapter != "DIRECT" && slices.ContainsFunc(q.Candidates, func(source routing.ScopedNativeRankCandidate) bool {
						return source.Identity == sourceID && source.Direction == "proxy" && !slices.Contains(members, source.Identity)
					}) {
					return false
				}
			}
			return true
		}
		if offer.source != "" && !p.collection.private.catalog.matchedProfileFallback(q) {
			return false
		}
		return lease.private.binding.allowsCoverage(q, offer.source, c, offer.measure)
	}) {
		// A separately authorized proxy root cannot consume user traffic
		// for this original group's comparison.
		offer.claimedAt.CompareAndSwap(0, -1)
		return nil
	}
	return offer
}

func (offer *runtimeShortExplorationOffer) claim(ctx context.Context, now int64) bool {
	if offer == nil || ctx.Err() != nil || now < offer.issued || now >= offer.until || offer.postHello && !offer.waits.active() || !offer.claimedAt.CompareAndSwap(0, now) {
		return false
	}
	if offer.coverage.ordinal != 0 {
		learningCounts.coverageClaimed.Add(1)
		if offer.coverage.replaced {
			learningCounts.reusedSlotClaimed.Add(1)
		}
	}
	if offer.quiet != nil {
		learningCounts.quietClaimed.Add(1)
	} else if offer.postHello {
		learningCounts.postHelloClaimed.Add(1)
	} else if offer.serial != nil && offer.serial.cadence != measureNone {
		learningCounts.pacedReplyClaimed.Add(1)
		if offer.serial.timeoutAt > 0 {
			learningCounts.timeoutReviewClaimed.Add(1)
		}
	}
	return true
}

// The atomic claim is shared by readers, but progress belongs to the learning
// transaction. Updating it on the offer itself would leak a rolled-back close
// into the previous view. Diagnostics roll over independently of this state.
type shortAttemptState struct {
	postHelloReply bool
	steady         *answeredSteadyReview
	offer          *runtimeShortExplorationOffer
	id             string
	at             int64
	terminal       bool
	shortReply     bool
	answered       bool // A real two-way terminal, even when larger than a short exchange.
}

func (e *runtimeEnhancementTargetLearningEntry) closedShortTrial(now int64) bool {
	a, o := e.shortAttempt, e.shortOffer
	return o != nil && a.offer == o && a.terminal && a.shortReply && a.at <= now && now-a.at < responseComparisonTTLMS &&
		o.quiet == nil && !o.postHello && o.claimedAt.Load() > 0 && now < o.until
}

func (e *runtimeEnhancementTargetLearningEntry) recentShortReply(now int64) bool {
	if !e.closedShortTrial(now) {
		return false
	}
	o := e.shortOffer
	// An opening offer asks for early reporting. Once the same attempt
	// actually completes a short exchange, its terminal receipt has the
	// same meaning as one requested at EOF. Phase-only trials stay separate.
	return o.measure == measureNone || o.firstMeasurement && o.measure == measureFirstReply && o.serial != nil && o.serial.openings > 0
}

type shortAttemptWitness interface {
	TargetTCPSelectionTicket() *RuntimeEnhancementTargetSelectionTicket
}

// Called only for an admitted outcome. An old socket on the same candidate,
// a fallback actor and an unrelated attempt cannot settle this reservation.
func (e *runtimeEnhancementTargetLearningEntry) observeShortAttempt(w RuntimeEnhancementTargetOutcomeWitness, x RuntimeEnhancementTargetOutcome) {
	o, s := e.shortOffer, x.Selection
	if o == nil || s == nil || s.RankBasis != string(routing.RoutePlanReasonShortExploration) ||
		s.ActualAttemptLane != "rank_selected" || s.SelectedCandidateIdentity != o.candidate ||
		x.CandidateIdentity != o.candidate || x.AttemptID == "" || !validScopedAdoptionStage(x.Kind) {
		return
	}
	claimed := o.claimedAt.Load()
	source, ok := w.(shortAttemptWitness)
	if !ok || claimed <= 0 || x.ObservedAtUnixMS < claimed {
		return
	}
	t := source.TargetTCPSelectionTicket()
	if t == nil || t.private == nil || t.private.shortOffer != o {
		return
	}
	if a := e.shortAttempt; a.offer == o && (a.terminal || a.id != x.AttemptID) {
		return
	}
	answered := false
	if x.Kind == "transport_closed" && !x.CloseFailed && !x.TLSReplyExcluded && len(x.Windows) != 0 {
		end := x.Windows[len(x.Windows)-1]
		answered = end.Terminal && end.UploadEndBytes > 0 && end.DownloadEndBytes > 0
	}
	steady := e.shortAttempt.steady
	if review := o.recheck; review != nil {
		steady = nil
		if answered && review.steady && review.recovery == 0 && x.ObservedAtUnixMS < o.until && e.shortBudget != nil && o.issued >= e.shortBudget.StartedUnixMS {
			steady = &answeredSteadyReview{
				original: o.original, primary: review.primary, measure: review.measure, primaries: review.primaries,
				window: e.shortBudget.StartedUnixMS, round: e.shortBudget.Rechecks, answered: x.ObservedAtUnixMS,
			}
		}
	}
	var reply bool
	if o.postHello && answered {
		if receipt, ok := w.(interface{ TargetTCPPostHelloReply() bool }); ok {
			reply = receipt.TargetTCPPostHelloReply()
		}
	}
	e.shortAttempt = shortAttemptState{postHelloReply: reply, steady: steady, offer: o, id: x.AttemptID, at: x.ObservedAtUnixMS, answered: answered, terminal: x.Kind == "transport_closed" || x.Kind == "adapter_error",
		shortReply: smallCompletedExchange(x) && !x.CloseFailed && !x.ClosedBulkProgress && !x.ClosedDownloadActivity}
}

// Ordinary and quiet trials still require a terminal. An observation-only
// comparison can release its slot on the requested phase of the exact
// claimed socket. This does not retire the socket or confirm its close.
// Unconfirmed commits and restart never refund a debit.
func (e *runtimeEnhancementTargetLearningEntry) awaitingShortResult(now int64) bool {
	o := e.shortOffer
	if o == nil || now >= o.until {
		return false
	}
	claimed := o.claimedAt.Load()
	if claimed < 0 {
		return false
	}
	if claimed == 0 {
		return !o.retryOnly || now-o.issued <= observationFreshnessMS
	}
	if a := e.shortAttempt; a.offer == o {
		if o.measure != measureNone && slices.ContainsFunc(e.responseStarts, func(s runtimeScopedResponseStart) bool {
			return s.explored && s.AttemptID == a.id && s.CandidateIdentity == o.candidate && o.measure.waiting(s) > 0 &&
				s.ObservedAtUnixMS >= claimed && s.ObservedAtUnixMS <= now && s.ValidUntilUnixMS > now
		}) {
			return false
		}
		return !a.terminal
	}
	return now-claimed < 30_000
}

// Small responses may genuinely take seconds to start. Exclude a long-lived
// session or idle keepalive using its total life and the time after first
// downstream bytes, without mistaking a slow origin for a bulk transfer.
func qualifiesShortResponse(dialStartedMS, firstDownMS int64, f RuntimeEnhancementTargetOutcome) bool {
	return smallCompletedExchange(f) && dialStartedMS > 0 && f.ObservedAtUnixMS-dialStartedMS <= (30*time.Second).Milliseconds() &&
		firstDownMS >= dialStartedMS && firstDownMS <= f.ObservedAtUnixMS && f.ObservedAtUnixMS-firstDownMS <= 3_000
}

func smallCompletedExchange(f RuntimeEnhancementTargetOutcome) bool {
	if f.Kind != "transport_closed" || f.TLSReplyExcluded || len(f.Windows) == 0 {
		return false
	}
	tail := f.Windows[len(f.Windows)-1]
	return tail.Terminal && tail.UploadEndBytes > 0 && tail.UploadEndBytes <= 256<<10 && tail.DownloadEndBytes > 0 && tail.DownloadEndBytes <= 256<<10
}
