package appservice

import (
	"strconv"
	"testing"

	"github.com/seanbao/netpilot/internal/routing"
)

func TestOpeningShadowShortDeliveryLearning(t *testing.T) {
	f := newSiblingFixture(t, false)
	ticket := f.ticket.private
	q, k := ticket.facts.Query, ticket.key
	i := len(q.Candidates) - 1
	c := q.Candidates[i]
	chain, ok := scopedNativeChainCapture(scopedChainCustodyForTest(c.Identity, 1))
	if !ok {
		t.Fatal("chain")
	}
	e := runtimeEnhancementTargetLearningEntry{candidates: q.Candidates, paths: make([]routing.BoundPathRef, len(q.Candidates))}
	for j, c := range q.Candidates {
		e.paths[j].Name = c.Identity
	}
	key := speedPriorHash("short")
	var receipt routing.TargetObservation
	submit := func(r *openingPrior, at, first, end int64, kind string) *openingPrior {
		id := strconv.FormatInt(at, 10)
		s := runtimeScopedResponseStart{chain: chain, AttemptID: id, CandidateIdentity: c.Identity,
			StartedAtUnixMS: at, ObservedAtUnixMS: at + first, ValidUntilUnixMS: at + 60000, ElapsedMS: uint32(first),
			interactionEnd: at + end, interactionOriginal: q.OriginalCandidateIdentity, interactionFamily: q.SpeedDestination.Family}
		event := routing.TargetObservation{Key: routing.TargetEvidenceKey{Target: k.Target, Path: e.paths[i], Level: routing.TargetEvidenceBidirectional},
			RequestID: id, Source: routing.TargetEvidencePassive, Outcome: routing.TargetEvidenceSuccess, Target: q.Target,
			StartedAtUnixMS: at, ObservedAtUnixMS: at + end, ValidUntilUnixMS: at + 60000}
		e.lastTLSHelloRace = nil
		switch kind {
		case "win", "reverse":
			e.lastTLSHelloRace = &RuntimeEnhancementTLSHelloRace{WinnerAttemptID: id, WinnerCandidateIdentity: c.Identity,
				PrimaryCandidateIdentity: q.OriginalCandidateIdentity, SecondaryCandidateIdentity: c.Identity,
				UnansweredLeadMS: 10, PeerWaitLowerBoundMS: first + 10, ObservedAtUnixMS: at + first}
			if kind == "reverse" {
				e.lastTLSHelloRace.WinnerCandidateIdentity = q.OriginalCandidateIdentity
				event.Key.Path = e.paths[e.candidateIndex(q.OriginalCandidateIdentity)]
			}
		case "block":
			s.interactionEnd, s.InitialDataMS = 0, 1060
		case "payload":
			s.interactionEnd, s.InitialDataMS, s.PayloadMS = 0, 100, 1800
		case "open":
			s.interactionEnd = 0
		case "stall":
			s.interactionEnd, s.postHelloClosed = 0, at+end
		case "serial":
		default:
			t.Fatal(kind)
		}
		e.responseStarts = []runtimeScopedResponseStart{s}
		receipt = event
		return r.revise(&e, map[routing.TargetObservation]bool{event: true}, k, q, key, at+end, t.Context())
	}
	at := ticket.issued
	initial := submit(nil, at, 110, 260, "win")
	if initial == nil || initial.firstByte != 110 || initial.completion != 260 {
		t.Fatalf("valid short reply rejected at a promptness boundary: %+v", initial)
	}
	for _, kind := range []string{"open", "block", "payload"} {
		if row := submit(initial, at+1000, 110, 2000, kind); row != nil {
			t.Fatalf("%s changed confidence: %+v", kind, row)
		}
	}
	for _, kind := range []string{"stall", "reverse"} {
		if row := submit(initial, at+1000, 30, 2000, kind); row == nil || row.winner != "" {
			t.Fatalf("%s did not withdraw: %+v", kind, row)
		}
	}
	r := initial
	for n := int64(2); n <= 32; n++ {
		r = submit(r, r.observed+1, 30, 60, "serial")
		if r == nil || r.deliveries != n || r.races != 1 || r.lastRace != initial.lastRace || r.expires != initial.expires {
			t.Fatalf("delivery %d: %+v", n, r)
		}
	}
	jitter := submit(r, r.observed+1, 105, 270, "serial")
	if jitter == nil || jitter.deliveries != 32 || jitter.firstByte <= r.firstByte || jitter.firstByte >= 105 || jitter.completion <= r.completion || jitter.completion >= 270 {
		t.Fatalf("jitter: %+v -> %+v", r, jitter)
	}
	recovered := submit(jitter, jitter.observed+1, 30, 60, "serial")
	if recovered == nil || recovered.firstByte >= jitter.firstByte || recovered.completion >= jitter.completion {
		t.Fatalf("no recovery: %+v -> %+v", jitter, recovered)
	}
	if row := submit(r, r.observed, 60, 120, "serial"); row != nil {
		t.Fatal("overlapping sample reinforced availability")
	}
	boundary := r.lastRace + responseComparisonTTLMS
	early := submit(r, boundary-1, 60, 120, "win")
	next := submit(r, boundary, 60, 120, "win")
	if early == nil || early.races != 1 || early.lastRace != r.lastRace || next == nil || next.races != 2 ||
		next.lastRace != boundary+60 || next.expires != r.expires {
		t.Fatalf("race independence: %+v / %+v", early, next)
	}
	if got := submit(next, next.expires-60, 30, 60, "serial"); got != nil {
		t.Fatal("natural delivery revived an expired win")
	}
	t.Run("unordered batch", func(t *testing.T) {
		var samples []runtimeScopedResponseStart
		events := map[routing.TargetObservation]bool{}
		// One overlapping delivery, two independent ones, and a duplicate
		// receipt for the same socket must still yield three observations.
		for _, offset := range []int64{300, 20, 150, 0} {
			kind := "serial"
			if offset == 0 {
				kind = "win"
			}
			submit(nil, at+offset, 30, 60, kind)
			samples = append(samples, e.responseStarts[0])
			events[receipt] = true
		}
		receipt.ObservedAtUnixMS--
		events[receipt] = true
		e.responseStarts = samples
		got := (*openingPrior)(nil).revise(&e, events, k, q, key, at+500, t.Context())
		if got == nil || got.races != 1 || got.deliveries != 3 || got.observed != at+360 {
			t.Fatalf("lost or duplicated independent deliveries: %+v", got)
		}
	})
}

func TestOpeningShadowForecastBands(t *testing.T) {
	f := newSiblingFixture(t, false)
	f.rank(t)
	ticket := f.ticket.private
	now := ticket.issued + interactionLifetimeMS
	q := &ticket.facts.Query
	q.Target.DNSValidUntilUnixMS = now + 60000
	n := &ticket.key.Scope.Network
	n.AndroidNetworkGeneration, n.Generation = 1, 1
	old := currentLearningEnvironment.Swap(nil)
	defer currentLearningEnvironment.Store(old)
	ObserveLearningEnvironment(1, 1, n.StableUnderlaySHA256, speedPriorHash("similar"))
	keys := openingLookup(ticket.key, *q, now)
	if keys.exact == "" || keys.similar == "" {
		t.Fatal("missing opening keys")
	}
	c := q.Candidates[len(q.Candidates)-1]
	v := emptyInteractionView()
	check := func(name string, row *openingPrior, band string) {
		t.Helper()
		if row != nil {
			v.addOpening(row)
		}
		choice := v.predictOpening(ticket, now)
		if band == "BelowFloor" || band == "Absent" {
			if choice.id != "" || choice.source != nil || (choice.weight > 0) != (band == "BelowFloor") {
				t.Fatalf("%s: expected %s, got %+v", name, band, choice)
			}
		} else if choice.id != c.Identity || choice.source == nil {
			t.Fatalf("%s: expected an eligible candidate, got %+v", name, choice)
		}
		before, after := map[string]int64{}, map[string]int64{}
		appendShadowCounts(before)
		ticket.shadow = ""
		ticket.publishShadow(choice)
		appendShadowCounts(after)
		for _, key := range []string{"Eligible", "Weak", "Medium", "Strong", "Abstain", "BelowFloor"} {
			want := int64(0)
			if key == "Eligible" || key == band || (key == "Abstain" && choice.id == "") {
				want = 1
			}
			if got := after["learningShadow"+key] - before["learningShadow"+key]; got != want {
				t.Fatalf("%s: %s +%d, want +%d at weight %.6f", name, key, got, want, choice.weight)
			}
		}
	}
	check("no history", nil, "Absent")
	stale := openingForTest(keys.similar, now-23*3600000)
	stale.winner = c.SemanticSHA256
	check("old similar win", stale, "BelowFloor")
	fresh := openingForTest(keys.similar, now-1000)
	fresh.winner, fresh.deliveries, fresh.completion = c.SemanticSHA256, 3, 220
	check("similar 30/220", fresh, "Weak")
	exact := *fresh
	exact.key = keys.exact
	check("exact 30/220", &exact, "Medium")
	fast := exact
	fast.races, fast.firstByte, fast.completion = 3, 20, 40
	check("independent wins", &fast, "Strong")
	bounded := fast
	bounded.peerFloor *= 2
	if bounded.weight(now) != fast.weight(now)/2 || bounded.weight(bounded.expires) != 0 || bounded.weight(bounded.observed-1) != 0 {
		t.Fatal("misused censored duration or stale clock")
	}
}

func TestOpeningShadowCompareSources(t *testing.T) {
	f := newSiblingFixture(t, false)
	f.rank(t)
	ticket := f.ticket.private
	q, now := ticket.facts.Query, ticket.issued
	key := openingLookup(ticket.key, q, now).exact
	weak := openingForTest(key, now-500)
	weak.winner, weak.firstByte, weak.completion = q.Candidates[0].SemanticSHA256, 450, 500
	f.v.addOpening(weak)
	if got := f.v.predictOpening(ticket, now); got.source != &shadowCounts.sibling {
		t.Fatalf("subfloor record hid corroborated history: %+v", got)
	}
	fast := openingForTest(key, now-500)
	fast.winner = weak.winner
	f.v.addOpening(fast)
	if got := f.v.predictOpening(ticket, now); got.source != &shadowCounts.exact {
		t.Fatalf("lost applicable target evidence: %+v", got)
	}
	paired := testInteractionRow(4, now-100)
	paired.interactionKeys = f.keys
	peer := q.Candidates[len(q.Candidates)-1]
	paired.winner, paired.other = peer.SemanticSHA256, fast.winner
	f.v.add(&paired)
	if got := f.v.predictOpening(ticket, now); got.source != &shadowCounts.paired || got.id != peer.Identity {
		t.Fatalf("stronger direct comparison lost to weak opening: %+v", got)
	}
}
