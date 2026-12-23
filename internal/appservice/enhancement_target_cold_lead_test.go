package appservice

import (
	"slices"
	"testing"

	"github.com/seanbao/netpilot/internal/routing"
)

func TestFirstTrialLeadNeedsFastCompletedExchange(t *testing.T) {
	p, e, f, x := shortExplorationFixture(t)
	now := x.ObservedAtUnixMS
	e.nativeAuthenticated = true
	ticket := &runtimeScopedSelectionTicket{learner: p, lease: f.lease, facts: RuntimeEnhancementTargetSelectionAdmissionFacts{Query: x.Query}, captures: make(map[string]runtimeScopedNativeChainCapture)}
	for _, c := range e.candidates {
		v, ok := scopedNativeChainCapture(scopedChainCustodyForTest(c.Identity, 1))
		if !ok {
			t.Fatal("no controlled chain")
		}
		ticket.captures[c.Identity] = v
	}
	e.responseStarts = []runtimeScopedResponseStart{
		{AttemptID: "baseline", CandidateIdentity: "US", StartedAtUnixMS: now - 2000, ObservedAtUnixMS: now - 1250, ElapsedMS: 750, ValidUntilUnixMS: now + 60000, chain: ticket.captures["US"]},
		{AttemptID: "trial", CandidateIdentity: "DIRECT", StartedAtUnixMS: now - 110, ObservedAtUnixMS: now - 70, ElapsedMS: 40, ValidUntilUnixMS: now + 7000, chain: ticket.captures["DIRECT"], explored: true},
	}
	o := &runtimeShortExplorationOffer{original: "US", candidate: "DIRECT", firstMeasurement: true, issued: now - 1200, until: now + 30000}
	o.claimedAt.Store(now - 110)
	e.shortOffer = o
	e.shortAttempt = shortAttemptState{offer: o, id: "trial", terminal: true, answered: true, shortReply: true, at: now}
	if id, until := e.fastFirstTrial(t.Context(), ticket, now, now+1000); id != "DIRECT" || until != now+7000 {
		t.Fatal("unusable independent fast trial", id, until)
	}
	if id, _ := e.fastFirstTrial(t.Context(), ticket, now, now+7000); id != "" {
		t.Fatal("expires during setup")
	}
	for label, change := range map[string]func(*runtimeEnhancementTargetLearningEntry){
		"not settled":          func(e *runtimeEnhancementTargetLearningEntry) { e.shortAttempt.terminal = false },
		"wrong receipt":        func(e *runtimeEnhancementTargetLearningEntry) { e.shortAttempt.id = "other" },
		"not a full exchange":  func(e *runtimeEnhancementTargetLearningEntry) { e.shortAttempt.shortReply = false },
		"no trial":             func(e *runtimeEnhancementTargetLearningEntry) { e.responseStarts[1].explored = false },
		"marginal":             func(e *runtimeEnhancementTargetLearningEntry) { e.responseStarts[0].ElapsedMS = 140 },
		"fast first byte only": func(e *runtimeEnhancementTargetLearningEntry) { e.responseStarts[1].StartedAtUnixMS = now - 500 },
		"extra sample": func(e *runtimeEnhancementTargetLearningEntry) {
			e.responseStarts = append(e.responseStarts, e.responseStarts[0])
		},
		"uncertain":   func(e *runtimeEnhancementTargetLearningEntry) { e.nativeAuthenticated = false },
		"loser":       func(e *runtimeEnhancementTargetLearningEntry) { e.responseStarts[1].ElapsedMS = 680 },
		"other chain": func(e *runtimeEnhancementTargetLearningEntry) { e.responseStarts[1].chain = ticket.captures["US"] },
	} {
		v := e
		v.responseStarts = append([]runtimeScopedResponseStart(nil), e.responseStarts...)
		change(&v)
		if id, _ := v.fastFirstTrial(t.Context(), ticket, now, now+1000); id != "" {
			t.Fatal("weakened stability without enough evidence", label)
		}
	}
}

func TestFirstTrialLeadConcurrentOriginals(t *testing.T) {
	p, e, flow, x := shortExplorationFixture(t)
	now := x.ObservedAtUnixMS
	key := runtimeEnhancementLearningKey{Target: x.Query.Target.Identity}
	ticket := &runtimeScopedSelectionTicket{learner: p, lease: flow.lease, key: key,
		facts: RuntimeEnhancementTargetSelectionAdmissionFacts{Query: x.Query}, captures: make(map[string]runtimeScopedNativeChainCapture)}
	for _, c := range e.candidates {
		ticket.captures[c.Identity], _ = scopedNativeChainCapture(scopedChainCustodyForTest(c.Identity, 1))
	}
	entry := func() *runtimeEnhancementTargetLearningView {
		return &runtimeEnhancementTargetLearningView{entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{key: e}}
	}
	e.nativeAuthenticated = true
	// Two replies before the offer. The third original overlaps both but
	// finishes later. It must be checked without counting as another round.
	base := runtimeScopedResponseStart{AttemptID: x.AttemptID, CandidateIdentity: "US", StartedAtUnixMS: now - 755,
		ObservedAtUnixMS: now - 5, ElapsedMS: 750, ValidUntilUnixMS: now + 60000, chain: ticket.captures["US"]}
	peer := base
	peer.AttemptID, peer.StartedAtUnixMS, peer.ObservedAtUnixMS = "peer", now-760, now-10
	e.responseStarts = []runtimeScopedResponseStart{base, peer}
	e = p.stageShortExploration(e, flow, x, now, nil)
	p.cache.view.Store(entry())
	o := p.claimShortExploration(t.Context(), flow.lease, key, x.Query, []string{"US", "HK"}, RuntimeEnhancementTargetHealth{}, now+10)
	if o == nil || !o.firstMeasurement || o.candidate != "DIRECT" {
		t.Fatal("overlapping originals did not earn one first measurement")
	}
	trial := runtimeScopedResponseStart{AttemptID: "trial", CandidateIdentity: o.candidate, StartedAtUnixMS: now + 10,
		ObservedAtUnixMS: now + 50, ElapsedMS: 40, ValidUntilUnixMS: now + 7000, chain: ticket.captures[o.candidate], explored: true}
	end := shortAttemptFacts(o, trial.AttemptID, "transport_closed", now+120)
	end.Windows = x.Windows
	e.observeShortAttempt(shortAttemptReceipt{offer: o}, end)
	late := base
	late.AttemptID, late.StartedAtUnixMS, late.ObservedAtUnixMS, late.ValidUntilUnixMS = "late", now-650, now+100, now+5000
	at, through := now+121, now+1121
	e.responseStarts = []runtimeScopedResponseStart{base, peer, trial}
	if id, _ := e.fastFirstTrial(t.Context(), ticket, at, through); id != o.candidate {
		t.Fatal("two overlapping originals blocked an otherwise eligible first measurement")
	}
	e.responseStarts = []runtimeScopedResponseStart{trial, late, base, peer}
	if id, until := e.fastFirstTrial(t.Context(), ticket, at, through); id != o.candidate || until != late.ValidUntilUnixMS {
		t.Fatal("expected a lead bounded by the earliest expiry", id, until)
	}
	for label, change := range map[string]func(*runtimeScopedResponseStart){
		"duplicate attempt": func(s *runtimeScopedResponseStart) { s.AttemptID = peer.AttemptID },
		"trial replay":      func(s *runtimeScopedResponseStart) { *s = trial },
		"new round":         func(s *runtimeScopedResponseStart) { s.StartedAtUnixMS = peer.ObservedAtUnixMS },
		"recovered": func(s *runtimeScopedResponseStart) {
			s.ElapsedMS = 100
			s.StartedAtUnixMS = now - 80
			s.ObservedAtUnixMS = now + 20
		},
		"expired during setup": func(s *runtimeScopedResponseStart) { s.ValidUntilUnixMS = through },
		"later receipt":        func(s *runtimeScopedResponseStart) { s.ObservedAtUnixMS = at + 1 },
		"other member":         func(s *runtimeScopedResponseStart) { s.CandidateIdentity = "HK"; s.chain = ticket.captures["HK"] },
		"changed chain":        func(s *runtimeScopedResponseStart) { s.chain = ticket.captures["HK"] },
		"second trial":         func(s *runtimeScopedResponseStart) { s.explored = true },
	} {
		s := late
		change(&s)
		v := e
		v.responseStarts = []runtimeScopedResponseStart{trial, s, base, peer}
		if id, _ := v.fastFirstTrial(t.Context(), ticket, at, through); id != "" {
			t.Fatal("unexpected lead", label)
		}
	}

	ranker, err := p.candidateRanker(e.candidates, false)
	if err != nil {
		t.Fatal(err)
	}
	match, _ := routing.RoutePlanTargetMatchKey(key.Target)
	in := routing.ScopedNativeRankInput{NowUnixMS: now, ValidUntilUnixMS: now + 10000, Network: p.network, MatchKey: match,
		ProfileFallbackProtocol: routing.TargetTCP, ColdOriginalIdentity: "US"}
	prior, err := ranker.Rank(in)
	if err != nil || prior.OrderedCandidateIdentities[0] != "US" {
		t.Fatal("missing original plan", err)
	}
	prior.Plan.MatchKey = match // Adoption binds the cold plan to this exact target.
	in.ColdOriginalIdentity, in.PreviousRoutePlan = "", &prior.Plan
	in.NowUnixMS, in.HealthObservedAtUnixMS, in.HealthValidUntilUnixMS = at, end.ObservedAtUnixMS, now+9000
	for i, c := range e.candidates {
		in.Health = append(in.Health, routing.ScopedNativeRankHealth{Identity: c.Identity, Health: routing.PathHealth{
			State: routing.PathHealthHealthy, ContextID: p.network.OpaqueID, EvidenceCount: 3, LastObservedUnixMS: end.ObservedAtUnixMS,
			AvailabilityConfidenceBPS: []uint16{9000, 8500, 9100}[i]}})
	}
	normal, err := ranker.Rank(in)
	if err != nil || normal.Plan.ReasonCode != routing.RoutePlanReasonPreviousHysteresis {
		t.Fatal("missing sticky baseline", normal.Plan.ReasonCode, err)
	}
	source := selectionEvidence{view: entry(), through: through}
	r, m, err := ticket.rankWithMeasurements(t.Context(), ranker, in, RuntimeEnhancementTargetHealth{}, source)
	if err != nil || r.OrderedCandidateIdentities[0] != o.candidate || r.Plan.ReasonCode != routing.RoutePlanReasonWeightedScore || r.Plan.ValidUntilUnixMS > late.ValidUntilUnixMS || m.offer != nil {
		t.Fatal("did not release hysteresis to the already highest scored measured path", r.Plan.ReasonCode, r.OrderedCandidateIdentities, err)
	}
	// The first completed exchange can prove a large advantage before
	// either endpoint has a median or a trusted connect latency.
	tie := in
	tie.Health = slices.Clone(in.Health)
	tie.Health[2].Health = tie.Health[0].Health
	tied, measurement, tieErr := ticket.rankWithMeasurements(t.Context(), ranker, tie, RuntimeEnhancementTargetHealth{}, source)
	if tieErr != nil || tied.Plan.ReasonCode != routing.RoutePlanReasonPreferenceTieBreak || tied.OrderedCandidateIdentities[0] != o.candidate ||
		tied.Plan.ValidUntilUnixMS > late.ValidUntilUnixMS || measurement.offer != nil {
		t.Fatal("tie kept a much slower original or spent another trial", tied.Plan.ReasonCode, tied.OrderedCandidateIdentities, tieErr)
	}
	// A single measured TCP setup, with no comparable peer setup, should
	// not outweigh the actual first exchange. The recorded dial must survive
	// both the rerank and a rejected trial.
	tie.Health[0].Health.ConnectLatencyP50MS = 1
	tie.Health[0].Health.ConnectLatencyP95MS = 1
	measured, baseErr := ranker.Rank(tie)
	if baseErr != nil || measured.OrderedCandidateIdentities[0] != "US" || measured.Plan.ReasonCode != routing.RoutePlanReasonWeightedScore {
		t.Fatal("expected a lone dial to lead without the first exchange", baseErr, measured.Plan.ReasonCode)
	}
	review, _, err := ticket.rankWithMeasurements(t.Context(), ranker, tie, RuntimeEnhancementTargetHealth{}, source)
	if err != nil || review.OrderedCandidateIdentities[0] != o.candidate || tie.Health[0].Health.ConnectLatencyP50MS != 1 {
		t.Fatal("setup-only lead kept a slower original or mutated health", err)
	}
	veto := e
	veto.shortAttempt.answered = false
	rejected := source
	rejected.view = &runtimeEnhancementTargetLearningView{entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{key: veto}}
	kept, _, tieErr := ticket.rankWithMeasurements(t.Context(), ranker, tie, RuntimeEnhancementTargetHealth{}, rejected)
	if tieErr != nil || kept.OrderedCandidateIdentities[0] != "US" {
		t.Fatal("unanswered trial bypassed hysteresis", tieErr)
	}
	path := func(id string) routing.BoundPathRef {
		for i, candidate := range prior.OrderedCandidateIdentities {
			if candidate == id {
				return prior.Plan.OrderedCandidates[i]
			}
		}
		t.Fatal("missing candidate", id)
		return routing.BoundPathRef{}
	}
	// Both old pairs favor the baseline, but their absolute rates cannot
	// establish a current speed advantage. Only an applied prior vetoes a
	// live lead. The same candidate pair alone remains authoritative.
	in.SpeedPriors = []routing.SpeedPriorPair{
		{Tier: routing.SpeedPriorTarget, Winner: routing.SpeedPriorSide{Path: path("US"), Lower: 80, Upper: 80},
			Other: routing.SpeedPriorSide{Path: path("DIRECT"), Lower: 30, Upper: 30}, ObservedMS: now - 3000, ExpiresMS: now + 10000},
		{Tier: routing.SpeedPriorTarget, Winner: routing.SpeedPriorSide{Path: path("US"), Lower: 20, Upper: 20},
			Other: routing.SpeedPriorSide{Path: path("DIRECT"), Lower: 5, Upper: 5}, ObservedMS: now - 5000, ExpiresMS: now + 10000},
	}
	r, _, err = ticket.rankWithMeasurements(t.Context(), ranker, in, RuntimeEnhancementTargetHealth{}, source)
	if err != nil || len(r.SpeedPriorPairs) != 0 || r.OrderedCandidateIdentities[0] != o.candidate {
		t.Fatal("unused priors vetoed the live measurement", r.Plan.ReasonCode, err)
	}
	in.SpeedPriors = in.SpeedPriors[:1]
	r, _, err = ticket.rankWithMeasurements(t.Context(), ranker, in, RuntimeEnhancementTargetHealth{}, source)
	if err != nil || len(r.SpeedPriorPairs) != 1 || r.OrderedCandidateIdentities[0] != "US" {
		t.Fatal("lost an applied speed prior", r.Plan.ReasonCode, err)
	}
	in.SpeedPriors = nil
	in.Health[1].Health.AvailabilityConfidenceBPS = 9200
	r, _, err = ticket.rankWithMeasurements(t.Context(), ranker, in, RuntimeEnhancementTargetHealth{}, source)
	if err != nil || r.Plan.ReasonCode != routing.RoutePlanReasonPreviousHysteresis || r.OrderedCandidateIdentities[0] != "US" {
		t.Fatal("unmeasured third path inherited a lead", r.Plan.ReasonCode, r.OrderedCandidateIdentities, err)
	}
}

func TestScopedRelearningUsesOnlyFreshNaturalBaseline(t *testing.T) {
	slow, fast := routing.BoundPathRef{Type: routing.PathTypeNode, Name: "old"}, routing.BoundPathRef{Type: routing.PathTypeDirect}
	d := runtimeTransferDecision{CreatedUnixMS: 10000, Binding: routing.RouteObservedBinding{OriginalPath: slow},
		Samples: []runtimeTransferSample{{Path: fast, StartedUnixNS: 8100 * 1e6, ObservedUnixNS: 9300 * 1e6}}}
	if scopedInitialBaseline(&d) != slow {
		t.Fatal("cold start bypassed original baseline")
	}
	d.RelearnAfterUnixMS = 8000
	if scopedInitialBaseline(&d) != fast || d.Binding.OriginalPath != slow {
		t.Fatal("renewal moved measurement to another path or changed rule")
	}
	if !scopedTransferCandidateAlreadyTried(&runtimeScopedTransferState{Decision: d}, fast) || scopedTransferCandidateAlreadyTried(&runtimeScopedTransferState{Decision: d}, slow) {
		t.Fatal("original cannot be skipped during remeasurement")
	}
	d.Samples[0].TrialIdentitySHA256 = "older"
	if scopedInitialBaseline(&d) != slow {
		t.Fatal("old trial became new natural baseline")
	}
	d.Samples[0].TrialIdentitySHA256 = ""
	d.Samples[0].StartedUnixNS = 8000 * 1e6
	if scopedInitialBaseline(&d) != slow {
		t.Fatal("reused stream admitted by old decision")
	}
	d.Samples[0].StartedUnixNS = 8100 * 1e6
	d.Baseline = &slow
	v := &runtimeScopedTransferState{CompletedRounds: []runtimeScopedTransferCompletedRound{{Decision: d}}}
	if !scopedTransferCandidateAlreadyTried(v, slow) {
		t.Fatal("changed a sealed historical round")
	}
}

func TestFirstTrialReusedReservationRequiresBothSlowOpenings(t *testing.T) {
	for _, mode := range []string{"two closed", "second without receipt", "late winner", "drift", "new slot", "no transfer", "overlap", "new source", "other trigger", "extra visit", "not slow", "different member", "repeated debit", "older than horizon", "bulk", "stale coverage"} {
		t.Run(mode, func(t *testing.T) {
			const now = int64(190000)
			a := shortChangeSamples(t, "US", now-73000, 600)[0]
			b := shortChangeSamples(t, "US", now-2300, 560)[0]
			c := shortChangeSamples(t, "DIRECT", now-110, 40)[0]
			a.delayedClose, b.delayedClose = a.ObservedAtUnixMS+1000, b.ObservedAtUnixMS+1000
			c.explored, c.interactionEnd = true, now
			a.interactionOriginal, b.interactionOriginal, c.interactionOriginal = "US", "US", "US"
			d := shortSerialDemand{source: "US", attempt: b.AttemptID, missedOpening: a.AttemptID, cadence: measureFirstReply}
			o := &runtimeShortExplorationOffer{original: "US", candidate: "DIRECT", firstMeasurement: true, serial: &d, measure: measureFirstReply,
				coverage: shortCoverageReservation{source: "US", attempt: b.AttemptID, ordinal: 1, replaced: true}}
			switch mode {
			case "second without receipt":
				b.delayedClose = 0
			case "late winner":
				c.interactionEnd, c.delayedClose = 0, now
			case "drift":
				b.chain, _ = scopedNativeChainCapture(scopedChainCustodyForTest("US", 2))
			case "new slot":
				o.coverage.replaced = false
			case "no transfer":
				d.missedOpening = ""
			case "overlap":
				b.delayedClose = c.StartedAtUnixMS + 1
			case "new source":
				d.source = "HK"
			case "other trigger":
				d.attempt = a.AttemptID
			case "not slow":
				a.ElapsedMS = 119
			case "different member":
				b.CandidateIdentity = "HK"
			case "repeated debit":
				o.coverage.ordinal++
			case "older than horizon":
				a.ObservedAtUnixMS = now - 2*shortSlowRetryMS
				a.StartedAtUnixMS = a.ObservedAtUnixMS - 600
				a.delayedClose = a.ObservedAtUnixMS + 1000
			case "bulk":
				b.InitialDataMS = b.ElapsedMS + 20
			case "stale coverage":
				o.coverage.attempt = a.AttemptID
			}
			rows := []runtimeScopedResponseStart{a, b, c}
			if mode == "extra visit" {
				rows = append(rows, a)
			}
			if o.paidAfterTwoOpenings(rows, &rows[2], now) != (mode == "two closed") {
				t.Fatal("invalid reserved comparison proof")
			}
		})
	}
}
