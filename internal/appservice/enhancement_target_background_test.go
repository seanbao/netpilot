package appservice

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

func TestBackgroundDeferredOpeningReusesOnlyItsOriginalDemand(t *testing.T) {
	d := shortSerialDemand{source: "configured", attempt: "b", peerAttempt: "a", openings: 2}
	makeRow := func(id string, start int64, ms uint32) runtimeScopedResponseStart {
		return runtimeScopedResponseStart{
			AttemptID: id, CandidateIdentity: d.source, StartedAtUnixMS: start, ElapsedMS: ms,
			ObservedAtUnixMS: start + int64(ms), interactionEnd: start + int64(ms) + 1, ValidUntilUnixMS: start + 90_000,
		}
	}
	rows := []runtimeScopedResponseStart{makeRow("a", 1000, 170), makeRow("b", 1200, 170),
		makeRow("c", 2000, 165), makeRow("d", 2300, 525)}
	until := d.openingDeadline(rows[:2], 3000)
	if until <= 3000 || d.openingTrialDeadline(rows, 0, 3000) != 0 ||
		d.openingTrialDeadline(rows, 1800, 3000) != until || d.openingTrialDeadline(rows, 1800, until) != 0 {
		t.Fatal("deferral lost the original receipts, invented a trial or renewed its deadline")
	}
	for name, edit := range map[string]func([]runtimeScopedResponseStart){
		"different receipt": func(r []runtimeScopedResponseStart) { r[0].AttemptID = "x" },
		"too early":         func(r []runtimeScopedResponseStart) { r[2].StartedAtUnixMS = 1700 },
		"concurrent":        func(r []runtimeScopedResponseStart) { r[3].StartedAtUnixMS = 2100 },
		"prompt":            func(r []runtimeScopedResponseStart) { r[3] = makeRow("d", 2300, promptFirstResponseMS) },
		"source":            func(r []runtimeScopedResponseStart) { r[2].CandidateIdentity = "other" },
		"chain":             func(r []runtimeScopedResponseStart) { r[3].chain.metadata.AdapterChain = []string{"changed"} },
		"open":              func(r []runtimeScopedResponseStart) { r[3].interactionEnd = 0 },
		"payload":           func(r []runtimeScopedResponseStart) { r[3].InitialDataMS = 550 },
		"trial":             func(r []runtimeScopedResponseStart) { r[3].explored = true },
	} {
		v := append([]runtimeScopedResponseStart(nil), rows...)
		edit(v)
		if d.openingTrialDeadline(v, 1800, 3000) != 0 {
			t.Error(name, "should invalidate the reservation")
		}
	}
}

func TestBackgroundHandshakeRequiresSeparateConsent(t *testing.T) {
	yes, no := true, false
	p := model.EnhancementGrantPermissions{
		WithinOriginalGroup: &yes, OtherGroups: []model.EnhancementGrantGroupBinding{},
		DirectToProxy: &no, ProxyToDirect: &yes, ActiveProbe: &yes, Hedge: &yes,
	}
	original := model.EnhancementGrantRecord{Permissions: p}
	digest := enhancementGrantRecordSHA256(original)
	data, err := json.Marshal(original)
	if err != nil || strings.Contains(string(data), "background_handshake") {
		t.Fatal("legacy encoding changed")
	}
	var decoded model.EnhancementGrantRecord
	if json.Unmarshal(data, &decoded) != nil || enhancementGrantRecordSHA256(decoded) != digest || decoded.Permissions.AllowsBackgroundHandshake() {
		t.Fatal("old saved intent activated")
	}
	decoded.Permissions.BackgroundHandshake = true
	if enhancementGrantRecordSHA256(decoded) == digest || !decoded.Permissions.AllowsBackgroundHandshake() {
		t.Fatal("consent not committed in digest")
	}
	decoded.Permissions.ActiveProbe = &no
	if decoded.Permissions.AllowsBackgroundHandshake() {
		t.Fatal("permission inferred")
	}
	intent := EnhancementGrantPermissionIntent{WithinOriginalGroup: &yes, OtherGroupNames: []string{}, DirectToProxy: &no, ProxyToDirect: &yes, ActiveProbe: &yes, Hedge: &no, BackgroundHandshake: true}
	if !validEnhancementGrantIntent(intent) {
		t.Fatal("racing should be independent")
	}
	intent.ProxyToDirect = &no
	if validEnhancementGrantIntent(intent) {
		t.Fatal("no challenger")
	}
	intent.DirectToProxy = &yes
	if validEnhancementGrantIntent(intent) {
		t.Fatal("no backup group")
	}
	intent.OtherGroupNames = []string{"one"}
	if !validEnhancementGrantIntent(intent) {
		t.Fatal("named backup missing")
	}
	intent.OtherGroupNames = append(intent.OtherGroupNames, "two")
	if validEnhancementGrantIntent(intent) {
		t.Fatal("unbounded backup groups")
	}
	intent.ActiveProbe = &no
	intent.OtherGroupNames = []string{"one"}
	if validEnhancementGrantIntent(intent) {
		t.Fatal("explicit denial overridden")
	}
	var h *RuntimeBackgroundHandshake
	if h.Current(context.Background()) || h.Start(context.Background()) || h.Finish(context.Background(), 1, 2, nil) {
		t.Fatal("nil job acted")
	}
	if _, err := json.Marshal(RuntimeBackgroundHandshake{}); err == nil {
		t.Fatal("exportable permit")
	}
	if json.Unmarshal([]byte("{}"), &RuntimeBackgroundHandshake{}) == nil {
		t.Fatal("imported permit")
	}
}

func TestBackgroundPolicyCannotExpandLimits(t *testing.T) {
	f := newSelectionFixtureWithGrant(t, nil, "balanced", false, true)
	defer f.svc.Close()
	spec := f.learner.private.collection.private.planning.Behavior
	if backgroundTimeoutMS(spec) != 2000 {
		t.Fatal("expected process ceiling")
	}
	spec.ProbeBudget.TimeoutMS = 550
	if backgroundTimeoutMS(spec) != 550 {
		t.Fatal("user timeout not honored")
	}
	for _, withdraw := range []func(*routing.CanonicalPolicySpec){
		func(s *routing.CanonicalPolicySpec) { s.ProbeBudget.MaxConcurrent = 1 },
		func(s *routing.CanonicalPolicySpec) { s.ProbeBudget.MaxPerMinute = 0 },
		func(s *routing.CanonicalPolicySpec) { s.OptimizationEnabled = false },
		func(s *routing.CanonicalPolicySpec) { s.EnforcementMode = "observe" },
		func(s *routing.CanonicalPolicySpec) { s.Weights = routing.PolicyWeights{Availability: 10_000} },
	} {
		p := spec
		withdraw(&p)
		if backgroundTimeoutMS(p) != 0 {
			t.Fatal("inactive, manual or constrained policy started a pair")
		}
	}
}

func TestBackgroundGrantRejectsConcreteDomainRule(t *testing.T) {
	svc, req, _, now := enhancementRuleReviewTestFixture(t, nil)
	defer svc.Close()
	yes := true
	req.Permissions.ProxyToDirect = &yes
	req.Permissions.ActiveProbe = &yes
	req.Permissions.BackgroundHandshake = true
	_, err := svc.previewEnhancementRuleGrant(t.Context(), req, func() time.Time { return now })
	if err == nil || EnhancementGrantReadRejectionFieldSuffix(err) != "review.background_scope" {
		t.Fatal("unsupported scope accepted or lost reason", err, EnhancementGrantReadRejectionFieldSuffix(err))
	}
	if len(svc.stateStore().enhancementGrantPreviews) != 0 {
		t.Fatal("unusable scope acquired a review")
	}
	req.Permissions.BackgroundHandshake = false
	if _, err = svc.previewEnhancementRuleGrant(t.Context(), req, func() time.Time { return now }); err != nil {
		t.Fatal("read-only legacy consent changed", err)
	}
}

func backgroundExample() (runtimeEnhancementLearningKey, RuntimeEnhancementTargetQuery) {
	var k runtimeEnhancementLearningKey
	k.Target = routing.TargetIdentity{Kind: routing.TargetDomain, Value: "service.example", Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyIPv4}
	k.Scope.Network = routing.NetworkContext{StableUnderlaySHA256: "sha256:" + strings.Repeat("a", 64), AndroidNetworkGeneration: 1, Generation: 1, Transport: routing.NetworkTransportWiFi, IPv4Available: true}
	q := RuntimeEnhancementTargetQuery{Target: routing.TargetDescriptor{Identity: k.Target, Source: routing.TargetSourceDNS, Confidence: routing.TargetConfidenceCorroborated, DNSValidUntilUnixMS: 40000}, SpeedDestination: RuntimeSpeedPriorDestination{OriginAddress: "8.8.8.8", Family: "ipv4"}}
	return k, q
}

func TestBackgroundHandshakeTargetBoundaries(t *testing.T) {
	k, q := backgroundExample()
	if !backgroundTarget(k, q, 1000) || backgroundTarget(k, q, 40000) {
		t.Fatal("DNS fence")
	}
	for _, ip := range []string{"", "127.0.0.1", "169.254.1.1", "10.0.0.2", "100.64.0.1", "192.0.2.1", "198.18.0.1", "::1", "::ffff:8.8.8.8", "2606:4700:4700::1111"} {
		bad := q
		bad.SpeedDestination.OriginAddress = ip
		if backgroundTarget(k, bad, 1000) {
			t.Errorf("unsafe/mixed IP %s", ip)
		}
	}
	for _, mutate := range []func(*runtimeEnhancementLearningKey, *RuntimeEnhancementTargetQuery){
		func(k *runtimeEnhancementLearningKey, q *RuntimeEnhancementTargetQuery) {
			k.Scope.Network.Transport = routing.NetworkTransportCellular
		},
		func(k *runtimeEnhancementLearningKey, q *RuntimeEnhancementTargetQuery) {
			k.Scope.Network.Metered = true
		},
		func(k *runtimeEnhancementLearningKey, q *RuntimeEnhancementTargetQuery) {
			k.Scope.Network.StableUnderlaySHA256 = ""
		},
		func(k *runtimeEnhancementLearningKey, q *RuntimeEnhancementTargetQuery) {
			k.Scope.Network.IPv4Available = false
		},
		func(k *runtimeEnhancementLearningKey, q *RuntimeEnhancementTargetQuery) {
			q.SpeedDestination.FakeIP = true
		},
		func(k *runtimeEnhancementLearningKey, q *RuntimeEnhancementTargetQuery) {
			q.Target.Confidence = routing.TargetConfidenceObserved
		},
		func(k *runtimeEnhancementLearningKey, q *RuntimeEnhancementTargetQuery) {
			q.Target.Source = routing.TargetSourceSniffed
		},
		func(k *runtimeEnhancementLearningKey, q *RuntimeEnhancementTargetQuery) {
			q.Target.Identity.Protocol = routing.TargetUDP
			k.Target = q.Target.Identity
		},
		func(k *runtimeEnhancementLearningKey, q *RuntimeEnhancementTargetQuery) { q.Target.Identity.Port++ },
	} {
		bad, query := k, q
		mutate(&bad, &query)
		if backgroundTarget(bad, query, 1000) {
			t.Fatal("unstable or untrusted context accepted")
		}
	}
	k.Scope.Network.Transport = routing.NetworkTransportEthernet
	k.Scope.Network.IPv6Available = true
	k.Target.Family = routing.TargetFamilyIPv6
	q.Target.Identity = k.Target
	q.SpeedDestination = RuntimeSpeedPriorDestination{OriginAddress: "2606:4700:4700::1111", Family: "ipv6"}
	if !backgroundTarget(k, q, 1000) {
		t.Fatal("real IPv6 over unmetered ethernet rejected")
	}
}

func TestBackgroundComparisonMustYieldToUnmeasuredGroupMembers(t *testing.T) {
	k, q := backgroundExample()
	q.OriginalAdapter, q.OriginalCandidateIdentity = "group", "a"
	q.Candidates = []routing.ScopedNativeRankCandidate{{Identity: "a", Direction: "proxy"},
		{Identity: "b", Direction: "direct"}, {Identity: "c", Direction: "proxy"}}
	yes := true
	lease := &RuntimeEnhancementExecutionLease{private: &runtimeEnhancementExecutionLease{}}
	lease.private.binding.Permissions = model.EnhancementGrantPermissions{ActiveProbe: &yes,
		WithinOriginalGroup: &yes, ProxyToDirect: &yes, BackgroundHandshake: true}
	chain := runtimeScopedNativeChainCapture{metadata: RuntimeEnhancementTargetNativeChainMetadata{
		AdapterChain: []string{"c", "group"}, Generations: []RuntimeEnhancementNativeChainGeneration{
			{ObjectIdentity: "group", ChildIdentity: "c", Generation: 3},
		},
	}}
	ticket := &runtimeScopedSelectionTicket{key: k, lease: lease, facts: RuntimeEnhancementTargetSelectionAdmissionFacts{Query: q},
		captures: map[string]runtimeScopedNativeChainCapture{"c": chain}}
	o := &runtimeShortExplorationOffer{original: "a", candidate: "b"}
	e := &runtimeEnhancementTargetLearningEntry{shortOffer: o, responseStarts: []runtimeScopedResponseStart{
		{CandidateIdentity: "a", StartedAtUnixMS: 500, ObservedAtUnixMS: 630, interactionEnd: 650, ElapsedMS: 130, ValidUntilUnixMS: 30000},
		{CandidateIdentity: "a", StartedAtUnixMS: 800, ObservedAtUnixMS: 930, interactionEnd: 950, ElapsedMS: 130, ValidUntilUnixMS: 30000},
	}}
	result := &backgroundHandshakeResult{origin: q.SpeedDestination.OriginAddress, family: "ipv4", issued: 1000, until: 16000,
		originalFaster: true, ceilingMS: 200}
	if !o.missingCoverage(ticket, e, 1001) {
		t.Fatal("missing member was treated as observed")
	}
	e.responseStarts = append(e.responseStarts, runtimeScopedResponseStart{CandidateIdentity: "c", StartedAtUnixMS: 300,
		ObservedAtUnixMS: 410, interactionEnd: 450, ElapsedMS: 110, ValidUntilUnixMS: 1200, chain: chain})
	if o.missingCoverage(ticket, e, 1001) {
		t.Fatal("a complete current observation was ignored")
	}
	o.background.Store(result)
	if o.deferMeasuredTrial(ticket, e, 1200) || o.background.Load() != nil {
		t.Fatal("an expired third member delayed the trial")
	}
	e.responseStarts[2].chain.metadata.Generations = []RuntimeEnhancementNativeChainGeneration{
		{ObjectIdentity: "group", ChildIdentity: "c", Generation: 2},
	}
	if !o.missingCoverage(ticket, e, 1001) {
		t.Fatal("earlier generation counted for a new member")
	}
	e.responseStarts[2].chain = chain
	e.responseStarts[2].interactionEnd = 0
	if !o.missingCoverage(ticket, e, 1001) {
		t.Fatal("an incomplete response prevented normal discovery")
	}
	e.responseStarts[2].interactionEnd = 450
	o.background.Store(result)
	if !o.deferMeasuredTrial(ticket, e, 1001) || o.deferMeasuredTrial(ticket, e, 1002) || o.claimedAt.Load() != 0 {
		t.Fatal("covered group failed its one-deferral bound")
	}
}

func TestBackgroundHandshakeDeferralCannotOutliveOrMultiply(t *testing.T) {
	for _, tc := range []struct {
		left, right int
		want        bool
	}{{0, 120, false}, {10, 89, false}, {100, 179, false}, {100, 199, false}, {100, 200, true}, {180, 10, false}, {50, 2501, false}} {
		if clearHandshakeLead(time.Duration(tc.left)*time.Millisecond, time.Duration(tc.right)*time.Millisecond) != tc.want {
			t.Error(tc)
		}
	}
	k, q := backgroundExample()
	yes := true
	lease := &RuntimeEnhancementExecutionLease{private: &runtimeEnhancementExecutionLease{}}
	lease.private.binding.Permissions = model.EnhancementGrantPermissions{ActiveProbe: &yes, ProxyToDirect: &yes, BackgroundHandshake: true}
	ticket := &runtimeScopedSelectionTicket{key: k, lease: lease, facts: RuntimeEnhancementTargetSelectionAdmissionFacts{Query: q}}
	o := &runtimeShortExplorationOffer{original: "a", candidate: "b"}
	e := &runtimeEnhancementTargetLearningEntry{shortOffer: o, responseStarts: []runtimeScopedResponseStart{
		{CandidateIdentity: "a", StartedAtUnixMS: 500, ObservedAtUnixMS: 630, interactionEnd: 650, ElapsedMS: 130, ValidUntilUnixMS: 30000},
		{CandidateIdentity: "a", StartedAtUnixMS: 800, ObservedAtUnixMS: 930, interactionEnd: 950, ElapsedMS: 130, ValidUntilUnixMS: 30000},
	}}
	ticket.facts.Query.Candidates = make([]routing.ScopedNativeRankCandidate, 3)
	r := &backgroundHandshakeResult{origin: q.SpeedDestination.OriginAddress, family: "ipv4", issued: 1000, until: 16000, originalFaster: true, ceilingMS: 200}
	o.background.Store(r)
	if o.deferMeasuredTrial(ticket, e, 999) || o.deferMeasuredTrial(ticket, e, 16000) {
		t.Fatal("result used outside validity")
	}
	changed := ticket.facts.Query.SpeedDestination
	ticket.facts.Query.SpeedDestination.OriginAddress = "1.1.1.1"
	if o.deferMeasuredTrial(ticket, e, 1001) {
		t.Fatal("result followed changed origin")
	}
	ticket.facts.Query.SpeedDestination = changed
	var deferred atomic.Int32
	var wg sync.WaitGroup
	for range 96 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if o.deferMeasuredTrial(ticket, e, 1001) {
				deferred.Add(1)
			}
		}()
	}
	wg.Wait()
	if deferred.Load() != 1 || o.claimedAt.Load() != 0 || o.background.Load() != nil {
		t.Fatal("not a single-use, non-claiming hint", deferred.Load())
	}
	ticket.facts.Query.Candidates = ticket.facts.Query.Candidates[:2]
	o.background.Store(r)
	if !o.deferMeasuredTrial(ticket, e, 1001) || !o.deferMeasuredTrial(ticket, e, 15999) || o.deferMeasuredTrial(ticket, e, 16000) {
		t.Fatal("two-way hold extended itself or lost a live result")
	}
	for _, row := range []runtimeScopedResponseStart{
		{CandidateIdentity: "a", StartedAtUnixMS: 1200, ObservedAtUnixMS: 1300, interactionEnd: 1420, ElapsedMS: 100, ValidUntilUnixMS: 30000},
		{CandidateIdentity: "a", StartedAtUnixMS: 1200, ObservedAtUnixMS: 1300, ElapsedMS: 100, ValidUntilUnixMS: 30000},
		{CandidateIdentity: "b", StartedAtUnixMS: 1200, ObservedAtUnixMS: 1300, interactionEnd: 1320, ElapsedMS: 100, ValidUntilUnixMS: 30000},
	} {
		e.responseStarts = append(e.responseStarts[:2], row)
		o.background.Store(r)
		if o.deferMeasuredTrial(ticket, e, 1450) || o.background.Load() != nil {
			t.Fatal("ignored newer delivery, ambiguous or opposing data")
		}
	}
}
