package routing

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sync"
	"testing"
)

func targetEvidenceFixture(t *testing.T) (TargetEvidenceSnapshot, TargetDescriptor, TargetDescriptor) {
	t.Helper()
	scope := TargetEvidenceScope{
		Profile: ProfileIdentity{ID: "profile:target-test", ContentSHA256: testProfileContentSHA256}, ConfigurationRevision: testProfileContentSHA256,
		PolicySHA256: testProfileContentSHA256, PathGraphSHA256: testProfileContentSHA256,
		NetworkContextID: "network:test", DNSContextID: "dns:test:1",
	}
	paths := []BoundPathRef{
		{Type: PathTypeDirect, ProfileID: scope.Profile.ID, ProfileContentSHA256: scope.Profile.ContentSHA256, GraphGeneration: 4},
		{Type: PathTypeProxyGroup, Name: "Allowed", ProfileID: scope.Profile.ID, ProfileContentSHA256: scope.Profile.ContentSHA256, GraphGeneration: 4},
	}
	snapshot, err := NewTargetEvidenceSnapshot(scope, 3, paths, DefaultTargetEvidenceLimits(), 1000)
	if err != nil {
		t.Fatal(err)
	}
	targets := make([]TargetDescriptor, 2)
	for i, name := range []string{"a.example", "b.example"} {
		targets[i], err = NormalizeTarget(TargetInput{Hostname: name, Port: 443, Protocol: TargetTCP,
			Source: TargetSourceExplicit, Confidence: TargetConfidenceObserved, NowUnixMS: 1000})
		if err != nil {
			t.Fatal(err)
		}
		snapshot, _, err = AcquireTargetEvidenceLease(snapshot, targets[i].Identity, 1000)
		if err != nil {
			t.Fatal(err)
		}
	}
	return snapshot, targets[0], targets[1]
}

func targetTestObservation(snapshot TargetEvidenceSnapshot, target TargetDescriptor, path BoundPathRef,
	id string, outcome TargetEvidenceOutcome, at int64) TargetObservation {
	lease, _ := targetEvidenceLease(snapshot, target.Identity)
	result := TargetObservation{
		Key: TargetEvidenceKey{Target: target.Identity, Path: path, Level: TargetEvidenceDial}, Target: target,
		Scope: snapshot.Scope, ScopeEpoch: snapshot.ScopeEpoch, TargetEpoch: lease.Epoch, PlanGeneration: 11,
		RequestID: "request:" + id, AttemptID: "attempt:" + id, ArtifactSHA256: testProfileContentSHA256,
		PlanIdentitySHA256: testProfileContentSHA256,
		Source:             TargetEvidencePassive, Outcome: outcome, ConfidenceBPS: 10000,
		StartedAtUnixMS: max(lease.IssuedAtUnixMS, at-10), ObservedAtUnixMS: at, ValidUntilUnixMS: at + snapshot.Limits.TTLMS, LatencyMS: 10,
	}
	if outcome == TargetEvidenceFailure {
		result.FailureCode = "dial_timeout"
	}
	if outcome == TargetEvidenceUnknown || outcome == TargetEvidenceCancelled {
		result.ConfidenceBPS = 0
	}
	return result
}

func reduceTargetTest(t *testing.T, previous TargetEvidenceSnapshot, now int64, events ...TargetObservation) TargetEvidenceSnapshot {
	t.Helper()
	result, err := ReduceTargetEvidence(ReduceTargetEvidenceInput{Previous: previous, Scope: previous.Scope,
		ScopeEpoch: previous.ScopeEpoch, NowUnixMS: now, Events: events})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestZeroDownloadStallOnlyAdmittedForPassiveBidirectionalTCP(t *testing.T) {
	base, target, _ := targetEvidenceFixture(t)
	for _, protocol := range []TargetProtocol{TargetTCP, TargetUDP} {
		d := target
		d.Identity.Protocol = protocol
		snapshot, _, err := AcquireTargetEvidenceLease(base, d.Identity, 1000)
		if err != nil {
			t.Fatal(err)
		}
		for _, level := range []TargetEvidenceLevel{TargetEvidenceDial, TargetEvidenceBidirectional} {
			for _, source := range []TargetEvidenceSource{TargetEvidencePassive, TargetEvidenceActiveProbe} {
				for _, code := range []string{TargetFailureZeroDownloadStall, TargetFailureTCPResponseTimeout} {
					event := targetTestObservation(snapshot, d, snapshot.Paths[0], "stall", TargetEvidenceFailure, 6100)
					event.Key.Level, event.FailureCode, event.ConfidenceBPS, event.Source = level, code, 8500, source
					err := validateTargetObservation(snapshot, event, 6100)
					valid := protocol == TargetTCP && level == TargetEvidenceBidirectional && source == TargetEvidencePassive
					if (err == nil) != valid {
						t.Fatal(code, protocol, level, source, err)
					}
				}
			}
		}
	}
}

func TestLegacyUploadOnlyReceiptsCannotReopenCooldown(t *testing.T) {
	base, target, _ := targetEvidenceFixture(t)
	event := func(id, code string, at int64) TargetObservation {
		e := targetTestObservation(base, target, base.Paths[0], id, TargetEvidenceFailure, at)
		e.Key.Level, e.FailureCode, e.ConfidenceBPS = TargetEvidenceBidirectional, code, 8500
		return e
	}
	old := event("old", TargetFailureZeroDownloadStall, 1100)
	state := reduceTargetTest(t, base, 1200, old, event("old2", TargetFailureZeroDownloadStall, 1200))
	// Simulate an old cache whose summary was populated by the prior code.
	state.Records[0].Summary = TargetEvidenceSummary{FailureCount: 2, State: TargetEvidenceCooling, CooldownUntilUnixMS: 6000}
	got := targetTestLookup(t, state, old.Key, 1200)
	if got.Events[0] != old || got.Summary.UnknownCount != 2 || got.Summary.FailureCount != 0 || got.Summary.State != TargetEvidenceUnconfirmed {
		t.Fatal("stale summary reused or raw receipt modified", got)
	}
	state = reduceTargetTest(t, state, 1300, event("new", TargetFailureTCPResponseTimeout, 1300))
	summary := targetTestLookup(t, state, old.Key, 1300).Summary
	if summary.UnknownCount != 2 || summary.FailureCount != 1 || summary.ConsecutiveFailures != 1 || summary.CooldownUntilUnixMS != 0 || summary.State != TargetEvidenceDegraded {
		t.Fatal("old receipts contributed to cooldown", summary)
	}
}

func targetTestLookup(t *testing.T, snapshot TargetEvidenceSnapshot, key TargetEvidenceKey, now int64) TargetEvidenceRecord {
	t.Helper()
	lease, _ := targetEvidenceLease(snapshot, key.Target)
	record, ok := LookupTargetEvidence(snapshot, TargetEvidenceQuery{Scope: snapshot.Scope, ScopeEpoch: snapshot.ScopeEpoch,
		TargetEpoch: lease.Epoch, Key: key, NowUnixMS: now})
	if !ok {
		t.Fatalf("missing key %+v", key)
	}
	return record
}

func TestTargetEvidenceIsolatesTargetsPathsAndProtocolLayers(t *testing.T) {
	base, a, b := targetEvidenceFixture(t)
	aDirectFail := targetTestObservation(base, a, base.Paths[0], "a-direct", TargetEvidenceFailure, 1100)
	aProxyOK := targetTestObservation(base, a, base.Paths[1], "a-proxy", TargetEvidenceSuccess, 1200)
	bDirectOK := targetTestObservation(base, b, base.Paths[0], "b-direct", TargetEvidenceSuccess, 1300)
	aTLSFail := targetTestObservation(base, a, base.Paths[1], "a-tls", TargetEvidenceFailure, 1400)
	aTLSFail.Key.Level, aTLSFail.Key.VerificationID = TargetEvidenceTLS, "tls:identity:v1"
	aTLSFail.Source, aTLSFail.FailureCode = TargetEvidenceActiveProbe, "tls_identity"
	result := reduceTargetTest(t, base, 1500, aDirectFail, aProxyOK, bDirectOK, aTLSFail)
	if len(result.Records) != 4 {
		t.Fatalf("records = %d", len(result.Records))
	}
	for _, test := range []struct {
		event TargetObservation
		state TargetEvidenceState
	}{
		{aDirectFail, TargetEvidenceDegraded}, {aProxyOK, TargetEvidenceAvailable},
		{bDirectOK, TargetEvidenceAvailable}, {aTLSFail, TargetEvidenceDegraded},
	} {
		if got := targetTestLookup(t, result, test.event.Key, 1500).Summary.State; got != test.state {
			t.Fatalf("%+v state = %s", test.event.Key, got)
		}
	}
	for _, mutate := range []func(*TargetEvidenceKey){
		func(key *TargetEvidenceKey) { key.Target.Port = 8443 },
		func(key *TargetEvidenceKey) { key.Target.Protocol = TargetUDP },
		func(key *TargetEvidenceKey) { key.Target.Family = TargetFamilyIPv6 },
		func(key *TargetEvidenceKey) { key.VerificationID = "tls:another-contract" },
		func(key *TargetEvidenceKey) { key.Level = TargetEvidenceHTTP },
	} {
		key := aTLSFail.Key
		mutate(&key)
		if _, ok := LookupTargetEvidence(result, TargetEvidenceQuery{Scope: result.Scope, ScopeEpoch: result.ScopeEpoch,
			TargetEpoch: aTLSFail.TargetEpoch, Key: key, NowUnixMS: 1500}); ok {
			t.Fatalf("cross-key hit: %+v", key)
		}
	}
	if len(base.Records) != 0 {
		t.Fatal("reducer mutated its input")
	}
}

func TestTargetEvidenceRejectsUnsupportedSuccessAndFailureClaims(t *testing.T) {
	base, a, _ := targetEvidenceFixture(t)
	valid := targetTestObservation(base, a, base.Paths[0], "valid", TargetEvidenceSuccess, 1100)
	for name, mutate := range map[string]func(*TargetObservation){
		"passive_tls":  func(e *TargetObservation) { e.Key.Level = TargetEvidenceTLS; e.Key.VerificationID = "tls:v1" },
		"passive_http": func(e *TargetObservation) { e.Key.Level = TargetEvidenceHTTP; e.Key.VerificationID = "http:v1" },
		"probe_application": func(e *TargetObservation) {
			e.Key.Level = TargetEvidenceApplication
			e.Key.VerificationID = "task:v1"
			e.Source = TargetEvidenceActiveProbe
		},
		"missing_downstream_is_not_failure": func(e *TargetObservation) {
			e.Key.Level = TargetEvidenceBidirectional
			e.Outcome = TargetEvidenceFailure
			e.FailureCode = "no_downstream"
		},
		"orderly_close_is_not_failure": func(e *TargetObservation) { e.Outcome = TargetEvidenceFailure; e.FailureCode = "closed" },
		"unknown_is_not_confirmed":     func(e *TargetObservation) { e.Outcome = TargetEvidenceUnknown },
		"no_request_url":               func(e *TargetObservation) { e.RequestID = "https://example.com/private" },
		"no_verification_url": func(e *TargetObservation) {
			e.Key.Level = TargetEvidenceHTTP
			e.Key.VerificationID = "https://example.com/private"
			e.Source = TargetEvidenceActiveProbe
		},
		"unbound_path":            func(e *TargetObservation) { e.Key.Path.Name = "NotAllowed" },
		"other_domain_provenance": func(e *TargetObservation) { e.Target.Identity.Value = "other.example" },
		"unbounded_ttl":           func(e *TargetObservation) { e.ValidUntilUnixMS++ },
		"zero_plan":               func(e *TargetObservation) { e.PlanGeneration = 0 },
	} {
		t.Run(name, func(t *testing.T) {
			event := valid
			mutate(&event)
			if _, err := ReduceTargetEvidence(ReduceTargetEvidenceInput{Previous: base, Scope: base.Scope,
				ScopeEpoch: base.ScopeEpoch, NowUnixMS: 1200, Events: []TargetObservation{event}}); err == nil {
				t.Fatal("accepted ungrounded observation")
			}
		})
	}
	unknown := targetTestObservation(base, a, base.Paths[0], "unknown", TargetEvidenceUnknown, 1110)
	cancelled := targetTestObservation(base, a, base.Paths[0], "cancelled", TargetEvidenceCancelled, 1120)
	result := reduceTargetTest(t, base, 1200, unknown, cancelled)
	got := targetTestLookup(t, result, unknown.Key, 1200).Summary
	if got.State != TargetEvidenceUnconfirmed || got.FailureCount != 0 || got.SuccessCount != 0 || got.UnknownCount != 1 || got.CancelledCount != 1 {
		t.Fatalf("unknown/cancelled became failure: %+v", got)
	}
}

func TestTargetEvidenceClearFencesOnlyThatTargetAndPreservesOtherInflight(t *testing.T) {
	base, a, b := targetEvidenceFixture(t)
	aOK := targetTestObservation(base, a, base.Paths[0], "a-old", TargetEvidenceSuccess, 1100)
	bOK := targetTestObservation(base, b, base.Paths[0], "b-old", TargetEvidenceSuccess, 1200)
	base = reduceTargetTest(t, base, 1300, aOK, bOK)
	cleared, newA, err := ClearTargetEvidence(base, a.Identity, 2000)
	if err != nil {
		t.Fatal(err)
	}
	if newA.Epoch <= aOK.TargetEpoch || len(cleared.Records) != 1 || cleared.Records[0].Key.Target != b.Identity {
		t.Fatal("clear did not remain target-local")
	}
	lateA := targetTestObservation(base, a, base.Paths[0], "a-late", TargetEvidenceSuccess, 2100)
	lateA.StartedAtUnixMS = 1250
	if _, err := ReduceTargetEvidence(ReduceTargetEvidenceInput{Previous: cleared, Scope: cleared.Scope,
		ScopeEpoch: cleared.ScopeEpoch, NowUnixMS: 2200, Events: []TargetObservation{lateA}}); !errors.Is(err, ErrTargetEvidenceFence) {
		t.Fatalf("old A receipt resurrected memory: %v", err)
	}
	lateB := targetTestObservation(base, b, base.Paths[0], "b-late", TargetEvidenceSuccess, 2100)
	lateB.StartedAtUnixMS = 1250
	result := reduceTargetTest(t, cleared, 2200, lateB)
	if got := targetTestLookup(t, result, bOK.Key, 2200).Summary.SuccessCount; got != 2 {
		t.Fatalf("lost B in-flight feedback: %d", got)
	}
	newOK := targetTestObservation(result, a, base.Paths[1], "a-new", TargetEvidenceSuccess, 2300)
	result = reduceTargetTest(t, result, 2400, newOK)
	if got := targetTestLookup(t, result, newOK.Key, 2400); got.TargetEpoch != newA.Epoch {
		t.Fatal("new A epoch did not learn")
	}
	result.Limits.MaxEntries = 2
	absent := a.Identity
	absent.Value = "never-admitted.example"
	unchanged, absentLease, err := ClearTargetEvidence(result, absent, 2500)
	if err != nil || absentLease.Epoch != 0 || !reflect.DeepEqual(unchanged.Leases, result.Leases) || !reflect.DeepEqual(unchanged.Records, result.Records) {
		t.Fatalf("clearing an absent target affected other targets: %v", err)
	}
}

func TestTargetEvidenceIdentityEpochAndClockFences(t *testing.T) {
	base, a, _ := targetEvidenceFixture(t)
	event := targetTestObservation(base, a, base.Paths[0], "first", TargetEvidenceSuccess, 1100)
	base = reduceTargetTest(t, base, 1200, event)
	for name, mutate := range map[string]func(*TargetEvidenceScope){
		"profile": func(s *TargetEvidenceScope) { s.Profile.ID = "profile:other" },
		"profile_content": func(s *TargetEvidenceScope) {
			s.Profile.ContentSHA256 = "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
		},
		"revision": func(s *TargetEvidenceScope) {
			s.ConfigurationRevision = "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
		},
		"policy": func(s *TargetEvidenceScope) {
			s.PolicySHA256 = "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
		},
		"provider_graph": func(s *TargetEvidenceScope) {
			s.PathGraphSHA256 = "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
		},
		"network": func(s *TargetEvidenceScope) { s.NetworkContextID = "network:other" },
		"dns":     func(s *TargetEvidenceScope) { s.DNSContextID = "dns:other" },
	} {
		t.Run(name, func(t *testing.T) {
			scope := base.Scope
			mutate(&scope)
			if err := ValidateTargetEvidenceSnapshot(base, scope, base.ScopeEpoch, 1300); !errors.Is(err, ErrTargetEvidenceFence) {
				t.Fatalf("fence = %v", err)
			}
			if _, ok := LookupTargetEvidence(base, TargetEvidenceQuery{Scope: scope, ScopeEpoch: base.ScopeEpoch,
				TargetEpoch: event.TargetEpoch, Key: event.Key, NowUnixMS: 1300}); ok {
				t.Fatal("stale lookup passed")
			}
		})
	}
	if err := ValidateTargetEvidenceSnapshot(base, base.Scope, base.ScopeEpoch+1, 1300); !errors.Is(err, ErrTargetEvidenceFence) {
		t.Fatal(err)
	}
	if err := ValidateTargetEvidenceSnapshot(base, base.Scope, base.ScopeEpoch, 1199); !errors.Is(err, ErrTargetEvidenceClock) {
		t.Fatal(err)
	}
	if _, _, err := ClearTargetEvidence(base, a.Identity, 1199); !errors.Is(err, ErrTargetEvidenceClock) {
		t.Fatal(err)
	}
}

func TestTargetEvidenceCooldownExpiryRecoveryAndEarliestTransition(t *testing.T) {
	base, a, _ := targetEvidenceFixture(t)
	first := targetTestObservation(base, a, base.Paths[0], "fail-1", TargetEvidenceFailure, 1100)
	second := targetTestObservation(base, a, base.Paths[0], "fail-2", TargetEvidenceFailure, 1200)
	base = reduceTargetTest(t, base, 1300, second, first)
	summary := targetTestLookup(t, base, first.Key, 1300).Summary
	if summary.State != TargetEvidenceCooling || summary.ConsecutiveFailures != 2 || summary.ValidUntilUnixMS != 31200 {
		t.Fatalf("cooldown = %+v", summary)
	}
	queried := reduceTargetTest(t, base, 2000)
	if got := targetTestLookup(t, queried, first.Key, 2000).Summary.CooldownUntilUnixMS; got != 31200 {
		t.Fatalf("query extended cooldown: %d", got)
	}
	queried = reduceTargetTest(t, queried, 31200)
	if got := targetTestLookup(t, queried, first.Key, 31200).Summary; got.State != TargetEvidenceUnconfirmed || got.ConsecutiveFailures != 0 {
		t.Fatalf("no half-open transition: %+v", got)
	}
	third := targetTestObservation(queried, a, base.Paths[0], "fail-3", TargetEvidenceFailure, 31300)
	queried = reduceTargetTest(t, queried, 31350, third)
	if got := targetTestLookup(t, queried, first.Key, 31350).Summary; got.State != TargetEvidenceDegraded || got.ConsecutiveFailures != 1 {
		t.Fatalf("old episode poisoned fresh failure: %+v", got)
	}
	success := targetTestObservation(queried, a, base.Paths[0], "recovered", TargetEvidenceSuccess, 31400)
	queried = reduceTargetTest(t, queried, 31500, success)
	if got := targetTestLookup(t, queried, first.Key, 31500).Summary; got.State != TargetEvidenceAvailable || got.ConsecutiveFailures != 0 {
		t.Fatalf("no recovery: %+v", got)
	}

	base, a, _ = targetEvidenceFixture(t)
	first = targetTestObservation(base, a, base.Paths[0], "expires-first", TargetEvidenceFailure, 1100)
	first.ValidUntilUnixMS = 1500
	second = targetTestObservation(base, a, base.Paths[0], "expires-later", TargetEvidenceFailure, 1200)
	second.ValidUntilUnixMS = 5000
	base = reduceTargetTest(t, base, 1300, first, second)
	if got := targetTestLookup(t, base, first.Key, 1300).Summary.ValidUntilUnixMS; got != 1500 {
		t.Fatalf("deadline ignored earliest evidence expiry: %d", got)
	}
	if got := targetTestLookup(t, base, first.Key, 1500).Summary; got.FailureCount != 1 || got.State != TargetEvidenceDegraded {
		t.Fatalf("expired failure affected state: %+v", got)
	}
	if _, ok := LookupTargetEvidence(base, TargetEvidenceQuery{Scope: base.Scope, ScopeEpoch: base.ScopeEpoch,
		TargetEpoch: first.TargetEpoch, Key: first.Key, NowUnixMS: 5000}); ok {
		t.Fatal("expired evidence remained executable")
	}
}

func TestTargetEvidenceSimultaneousDialOutcomesDoNotDependOnReceiptNames(t *testing.T) {
	for _, successID := range []string{"a-success", "z-success"} {
		base, target, _ := targetEvidenceFixture(t)
		success := targetTestObservation(base, target, base.Paths[0], successID, TargetEvidenceSuccess, 1200)
		first := targetTestObservation(base, target, base.Paths[0], "failure-1", TargetEvidenceFailure, 1200)
		second := targetTestObservation(base, target, base.Paths[0], "failure-2", TargetEvidenceFailure, 1200)
		success.ValidUntilUnixMS = 1500
		result := reduceTargetTest(t, base, 1250, success, first, second)
		got := targetTestLookup(t, result, success.Key, 1250).Summary
		if got.State != TargetEvidenceAvailable || got.ConsecutiveFailures != 0 || got.SuccessCount != 1 || got.FailureCount != 2 || got.ValidUntilUnixMS != 1500 {
			t.Fatalf("%s: simultaneous successful dial did not break the failure streak: %+v", successID, got)
		}
		if got := targetTestLookup(t, result, success.Key, 1500).Summary; got.State != TargetEvidenceCooling || got.CooldownUntilUnixMS != 31200 {
			t.Fatalf("%s: expired success hid still-live refusals: %+v", successID, got)
		}
	}
}

func TestTargetEvidenceBoundedEvictionAndReplayProtection(t *testing.T) {
	base, a, b := targetEvidenceFixture(t)
	base.Limits.MaxEntries = 2
	base.Limits.EventsPerEntry = 2
	first := targetTestObservation(base, a, base.Paths[0], "a-1", TargetEvidenceFailure, 1100)
	second := targetTestObservation(base, a, base.Paths[0], "a-2", TargetEvidenceFailure, 1200)
	third := targetTestObservation(base, a, base.Paths[0], "a-3", TargetEvidenceSuccess, 1300)
	base = reduceTargetTest(t, base, 1400, first, second, third)
	if len(base.Records[0].Events) != 2 || base.Records[0].DiscardThroughUnixMS != 1100 {
		t.Fatal("history was not bounded")
	}
	if _, err := ReduceTargetEvidence(ReduceTargetEvidenceInput{Previous: base, Scope: base.Scope,
		ScopeEpoch: base.ScopeEpoch, NowUnixMS: 1500, Events: []TargetObservation{first}}); !errors.Is(err, ErrTargetEvidenceFence) {
		t.Fatalf("trimmed replay = %v", err)
	}
	duplicate := reduceTargetTest(t, base, 1500, third)
	if got := duplicate.Records[0].Summary.SuccessCount; got != 1 {
		t.Fatalf("duplicate counted twice: %d", got)
	}
	badDuplicate := third
	badDuplicate.LatencyMS++
	if _, err := ReduceTargetEvidence(ReduceTargetEvidenceInput{Previous: base, Scope: base.Scope,
		ScopeEpoch: base.ScopeEpoch, NowUnixMS: 1500, Events: []TargetObservation{badDuplicate}}); !errors.Is(err, ErrInvalidTargetEvidence) {
		t.Fatalf("conflicting replay = %v", err)
	}
	bEvent := targetTestObservation(base, b, base.Paths[0], "b-1", TargetEvidenceSuccess, 1600)
	base = reduceTargetTest(t, base, 1700, bEvent)
	c := a
	c.Identity.Value = "c.example"
	oldAEpoch := third.TargetEpoch
	var err error
	base, _, err = AcquireTargetEvidenceLease(base, c.Identity, 1800)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := targetEvidenceLease(base, a.Identity); ok {
		t.Fatal("LRU target was not evicted")
	}
	base, newA, err := AcquireTargetEvidenceLease(base, a.Identity, 1900)
	if err != nil || newA.Epoch <= oldAEpoch {
		t.Fatalf("epoch reused: %+v %v", newA, err)
	}
	if _, err := ReduceTargetEvidence(ReduceTargetEvidenceInput{Previous: base, Scope: base.Scope,
		ScopeEpoch: base.ScopeEpoch, NowUnixMS: 2000, Events: []TargetObservation{third}}); !errors.Is(err, ErrTargetEvidenceFence) {
		t.Fatalf("evicted target replay = %v", err)
	}
}

func TestTargetEvidenceRestartRevalidatesRawFactsAndRejectsLegacyOrFutureState(t *testing.T) {
	base, a, _ := targetEvidenceFixture(t)
	event := targetTestObservation(base, a, base.Paths[0], "first", TargetEvidenceFailure, 1100)
	base = reduceTargetTest(t, base, 1200, event)
	encoded, err := json.Marshal(base)
	if err != nil {
		t.Fatal(err)
	}
	var restored TargetEvidenceSnapshot
	if err := json.Unmarshal(encoded, &restored); err != nil {
		t.Fatal(err)
	}
	restored.Records[0].Summary.State = TargetEvidenceAvailable
	restored.Records[0].Summary.SuccessCount = 100
	checked := reduceTargetTest(t, restored, 1300)
	if checked.Records[0].Summary.State != TargetEvidenceDegraded || checked.Records[0].Summary.SuccessCount != 0 {
		t.Fatal("persisted summary became authority")
	}
	restored.SchemaVersion = 0
	if err := ValidateTargetEvidenceSnapshot(restored, restored.Scope, restored.ScopeEpoch, 1300); !errors.Is(err, ErrTargetEvidenceFence) {
		t.Fatalf("legacy snapshot = %v", err)
	}
	restored = base
	restored.NextTargetEpoch = 0
	if err := ValidateTargetEvidenceSnapshot(restored, restored.Scope, restored.ScopeEpoch, 1300); !errors.Is(err, ErrTargetEvidenceFence) {
		t.Fatalf("epoch rewind = %v", err)
	}
}

func TestTargetEvidenceLayersShareTheTargetPathHistoryBudget(t *testing.T) {
	base, a, _ := targetEvidenceFixture(t)
	base.Limits.MaxEntries, base.Limits.EventsPerEntry = 1, 2
	base.Leases = base.Leases[:1]
	dial := targetTestObservation(base, a, base.Paths[0], "dial", TargetEvidenceSuccess, 1100)
	http := targetTestObservation(base, a, base.Paths[0], "http", TargetEvidenceSuccess, 1200)
	http.Key.Level, http.Key.VerificationID, http.Source = TargetEvidenceHTTP, "http:v1", TargetEvidenceActiveProbe
	tls := targetTestObservation(base, a, base.Paths[0], "tls", TargetEvidenceSuccess, 1300)
	tls.Key.Level, tls.Key.VerificationID, tls.Source = TargetEvidenceTLS, "tls:v1", TargetEvidenceActiveProbe
	result := reduceTargetTest(t, base, 1400, dial, http, tls)
	if len(result.Records) != 2 {
		t.Fatalf("protocol layers consumed independent pair capacity: %d", len(result.Records))
	}
	eventCount := 0
	for _, record := range result.Records {
		eventCount += len(record.Events)
		if record.DiscardThroughUnixMS != 1100 {
			t.Fatal("shared replay watermark was not retained")
		}
	}
	if eventCount != 2 {
		t.Fatalf("layers multiplied event capacity: %d", eventCount)
	}
	if _, err := ReduceTargetEvidence(ReduceTargetEvidenceInput{Previous: result, Scope: result.Scope,
		ScopeEpoch: result.ScopeEpoch, NowUnixMS: 1500, Events: []TargetObservation{dial}}); !errors.Is(err, ErrTargetEvidenceFence) {
		t.Fatalf("trimmed protocol record replayed: %v", err)
	}
	otherPath := targetTestObservation(result, a, result.Paths[1], "other-path", TargetEvidenceSuccess, 1500)
	if _, err := ReduceTargetEvidence(ReduceTargetEvidenceInput{Previous: result, Scope: result.Scope,
		ScopeEpoch: result.ScopeEpoch, NowUnixMS: 1600, Events: []TargetObservation{otherPath}}); !errors.Is(err, ErrTargetEvidenceCapacity) {
		t.Fatalf("distinct path exceeded pair capacity: %v", err)
	}
}

func TestTargetEvidenceDNSMappingBoundsEvidenceAndValidationContracts(t *testing.T) {
	base, a, _ := targetEvidenceFixture(t)
	event := targetTestObservation(base, a, base.Paths[0], "dns-bound", TargetEvidenceSuccess, 1100)
	event.Target.Source, event.Target.DNSValidUntilUnixMS = TargetSourceDNS, 2000
	if _, err := ReduceTargetEvidence(ReduceTargetEvidenceInput{Previous: base, Scope: base.Scope,
		ScopeEpoch: base.ScopeEpoch, NowUnixMS: 1200, Events: []TargetObservation{event}}); !errors.Is(err, ErrTargetEvidenceFence) {
		t.Fatalf("outlived DNS mapping: %v", err)
	}
	event.ValidUntilUnixMS = 2000
	base = reduceTargetTest(t, base, 1200, event)
	if got := targetTestLookup(t, base, event.Key, 1200).Summary.ValidUntilUnixMS; got != 2000 {
		t.Fatal(got)
	}
	http := targetTestObservation(base, a, base.Paths[0], "http", TargetEvidenceSuccess, 1300)
	http.Key.Level, http.Key.VerificationID, http.Source = TargetEvidenceHTTP, "http:fixture:v1", TargetEvidenceActiveProbe
	base = reduceTargetTest(t, base, 1400, http)
	other := http.Key
	other.VerificationID = "http:fixture:v2"
	if _, ok := LookupTargetEvidence(base, TargetEvidenceQuery{Scope: base.Scope, ScopeEpoch: base.ScopeEpoch,
		TargetEpoch: http.TargetEpoch, Key: other, NowUnixMS: 1400}); ok {
		t.Fatal("HTTP contract evidence crossed check identity")
	}
}

func TestTargetEvidenceCurrentFakeIPFactKeepsDomainLearningWithoutDNSLease(t *testing.T) {
	base, a, _ := targetEvidenceFixture(t)
	event := targetTestObservation(base, a, base.Paths[0], "fake-current", TargetEvidenceSuccess, 1100)
	event.Target.Source, event.Target.Confidence = TargetSourceFakeIP, TargetConfidenceCurrentMapping
	event.Target.DNSValidUntilUnixMS = 0
	result := reduceTargetTest(t, base, 1200, event)
	got := targetTestLookup(t, result, event.Key, 1200)
	if got.Events[0].Target.DNSValidUntilUnixMS != 0 || got.Key.Target.Kind != TargetDomain || got.Summary.ValidUntilUnixMS != event.ValidUntilUnixMS {
		t.Fatal("domain-learning TTL was confused with a synthetic-address mapping lease")
	}
	forged := event
	forged.Target.DNSValidUntilUnixMS = event.ValidUntilUnixMS
	if _, err := ReduceTargetEvidence(ReduceTargetEvidenceInput{Previous: base, Scope: base.Scope, ScopeEpoch: base.ScopeEpoch,
		NowUnixMS: 1200, Events: []TargetObservation{forged}}); !errors.Is(err, ErrInvalidTargetEvidence) {
		t.Fatalf("fake-IP TTL invented: %v", err)
	}
}

func TestTargetEvidenceConcurrentReadersAndReducersDoNotMutateSharedInput(t *testing.T) {
	base, a, _ := targetEvidenceFixture(t)
	before := cloneTargetEvidenceSnapshot(base)
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			event := targetTestObservation(base, a, base.Paths[0], fmt.Sprint(i), TargetEvidenceSuccess, 1100)
			result, err := ReduceTargetEvidence(ReduceTargetEvidenceInput{Previous: base, Scope: base.Scope,
				ScopeEpoch: base.ScopeEpoch, NowUnixMS: 1200, Events: []TargetObservation{event}})
			if err != nil {
				t.Error(err)
				return
			}
			if _, ok := LookupTargetEvidence(result, TargetEvidenceQuery{Scope: result.Scope, ScopeEpoch: result.ScopeEpoch,
				TargetEpoch: event.TargetEpoch, Key: event.Key, NowUnixMS: 1200}); !ok {
				t.Error("missing concurrent lookup")
			}
		}(i)
	}
	wg.Wait()
	if !reflect.DeepEqual(base, before) {
		t.Fatal("shared immutable snapshot was mutated")
	}
}

func TestReadOnlyTargetEvidenceStillValidatesHistoryAndRebuildsSummaries(t *testing.T) {
	base, target, _ := targetEvidenceFixture(t)
	fail := targetTestObservation(base, target, base.Paths[0], "fail", TargetEvidenceFailure, 1100)
	success := targetTestObservation(base, target, base.Paths[1], "success", TargetEvidenceSuccess, 1200)
	snapshot := reduceTargetTest(t, base, 1200, fail, success)
	pristine := cloneTargetEvidenceSnapshot(snapshot)
	snapshot.Records[0], snapshot.Records[1] = snapshot.Records[1], snapshot.Records[0]
	snapshot.Records[0].Summary = TargetEvidenceSummary{SuccessCount: 32}
	for _, now := range []int64{1200, 1201, fail.ValidUntilUnixMS - 1, fail.ValidUntilUnixMS, success.ValidUntilUnixMS, success.ValidUntilUnixMS + 1} {
		got := reduceTargetTest(t, snapshot, now)
		if err := ValidateTargetEvidenceSnapshot(got, got.Scope, got.ScopeEpoch, now); err != nil {
			t.Fatal(now, err)
		}
		want := reduceTargetTest(t, pristine, now)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("raw record order or stored summary changed projection at %d", now)
		}
		if now == 1200 && !reflect.DeepEqual(got, pristine) {
			t.Fatal("unexpired evidence did not reproduce the accepted batch")
		}
	}
	read := reduceTargetTest(t, snapshot, 1201)
	read.Records[0].Events[0].AttemptID = "mutated"
	if snapshot.Records[1].Events[0].AttemptID == "mutated" || snapshot.Records[0].Summary.SuccessCount != 32 {
		t.Fatal("read changed or aliased the input")
	}
	snapshot.Records[0].Events[0].ObservedAtUnixMS = 1201
	if _, err := ReduceTargetEvidence(ReduceTargetEvidenceInput{Previous: snapshot, Scope: snapshot.Scope, ScopeEpoch: snapshot.ScopeEpoch, NowUnixMS: 1201}); err == nil {
		t.Fatal("forward read clock hid a future event in retained history")
	}
}

func TestTargetEvidenceSetupWindowOnlyProjectsNewDecisions(t *testing.T) {
	base, target, _ := targetEvidenceFixture(t)
	soon := targetTestObservation(base, target, base.Paths[0], "last", TargetEvidenceSuccess, 1100)
	later := targetTestObservation(base, target, base.Paths[0], "current", TargetEvidenceSuccess, 1200)
	peer := targetTestObservation(base, target, base.Paths[1], "peer", TargetEvidenceSuccess, 1200)
	soon.ValidUntilUnixMS = 1236
	snapshot := reduceTargetTest(t, base, 1200, soon, later, peer)
	original := cloneTargetEvidenceSnapshot(snapshot)
	for _, tc := range []struct {
		through int64
		want    int
	}{{1200, 2}, {1235, 2}, {1236, 1}, {7000, 1}} {
		got, err := ProjectTargetEvidence(snapshot, 1200, tc.through)
		if err != nil || got.ObservedAtUnixMS != 1200 {
			t.Fatalf("clock changed at %d: %v", tc.through, err)
		}
		if err = ValidateTargetEvidenceSnapshot(got, got.Scope, got.ScopeEpoch, 1200); err != nil {
			t.Fatal(err)
		}
		if len(got.Records) != 2 || len(got.Records[0].Events) != tc.want || len(got.Records[1].Events) != 1 {
			t.Fatalf("incorrect expiry projection at %d: %+v", tc.through, got.Records)
		}
		if tc.want == 1 && (got.Records[0].Summary.ValidUntilUnixMS != later.ValidUntilUnixMS || got.Records[0].Events[0].AttemptID != later.AttemptID) {
			t.Fatal("unrelated record shortened or deadline renewed")
		}
		got.Records[0].Events[0].AttemptID = "other"
		if !reflect.DeepEqual(original, snapshot) {
			t.Fatal("a projection edited the source history")
		}
	}
	if _, err := ProjectTargetEvidence(snapshot, 1200, 1199); err == nil {
		t.Fatal("backwards setup boundary")
	}
	if _, err := ProjectTargetEvidence(snapshot, 1199, 7000); err == nil {
		t.Fatal("future source time admitted by lookahead")
	}
}

func TestTargetEvidenceDuplicateReceiptAcrossSmallAndLargeHistories(t *testing.T) {
	for _, n := range []int{1, MaxTargetEvidencePerEntry - 1, MaxTargetEvidencePerEntry, MaxTargetEvidencePerEntry + 1, 2*MaxTargetEvidencePerEntry - 1, 2 * MaxTargetEvidencePerEntry} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			snapshot, a, b := targetEvidenceFixture(t)
			for i := 0; i < n; i++ {
				event := targetTestObservation(snapshot, a, snapshot.Paths[i/MaxTargetEvidencePerEntry], fmt.Sprint(i), TargetEvidenceSuccess, 1100+int64(i))
				snapshot = reduceTargetTest(t, snapshot, event.ObservedAtUnixMS, event)
			}
			last := targetTestObservation(snapshot, b, snapshot.Paths[1], "last", TargetEvidenceSuccess, 1200)
			snapshot = reduceTargetTest(t, snapshot, 1200, last)
			for i := range snapshot.Records {
				r := &snapshot.Records[i]
				if r.Key.Target != b.Identity {
					continue
				}
				for _, id := range []string{"0", fmt.Sprint(n - 1)} {
					r.Events[0] = targetTestObservation(snapshot, b, snapshot.Paths[1], id, TargetEvidenceSuccess, 1200)
					if err := ValidateTargetEvidenceSnapshot(snapshot, snapshot.Scope, snapshot.ScopeEpoch, 1200); !errors.Is(err, ErrInvalidTargetEvidence) {
						t.Fatalf("accepted duplicate %s across targets: %v", id, err)
					}
				}
				r.Events[0].Key.Level = TargetEvidenceBidirectional
				r.Key.Level = TargetEvidenceBidirectional
				if err := ValidateTargetEvidenceSnapshot(snapshot, snapshot.Scope, snapshot.ScopeEpoch, 1200); err != nil {
					t.Fatalf("different layer rejected: %v", err)
				}
				return
			}
			t.Fatal("second target missing")
		})
	}
}
