package routing

import (
	"errors"
	"testing"
)

// dns.withHosts emits a 10-second DNS answer and records source=hosts;
// mappingRecordEvidence exposes the finite reverse mapping as corroborated.
// That is different from a static current_mapping host entry without a lease.
func TestNormalizeTargetAcceptsNativeHostsAnswerLeaseWithoutExtendingIt(t *testing.T) {
	input := TargetInput{Hostname: "www.baidu.com", DestinationIP: "183.2.172.177", Port: 443, Protocol: TargetTCP,
		Source: TargetSourceHosts, Confidence: TargetConfidenceCorroborated, DNSValidUntilUnixMS: 11000, NowUnixMS: 1000}
	target, err := NormalizeTarget(input)
	if err != nil || target.Identity.Kind != TargetDomain || target.Identity.Value != input.Hostname || target.Source != TargetSourceHosts || target.DNSValidUntilUnixMS != 11000 {
		t.Fatalf("native hosts DNS answer lost its domain or lease: %+v err=%v", target, err)
	}
	input.NowUnixMS = 11000
	expired, err := NormalizeTarget(input)
	if err != nil || expired.Identity.Kind != TargetIPv4 || expired.Identity.Value != input.DestinationIP || expired.DNSValidUntilUnixMS != 0 {
		t.Fatalf("expired real-IP mapping must stop claiming domain identity: %+v err=%v", expired, err)
	}
	for _, change := range []func(*TargetInput){
		func(in *TargetInput) { in.Confidence = TargetConfidenceCurrentMapping },
		func(in *TargetInput) { in.Confidence = TargetConfidence("conflicted") },
		func(in *TargetInput) { in.DestinationIP = "198.18.0.4"; in.DestinationIsFakeIP = true },
	} {
		invalid := input
		invalid.NowUnixMS = 1000
		change(&invalid)
		if _, err := NormalizeTarget(invalid); !errors.Is(err, ErrInvalidTarget) {
			t.Fatalf("invented/untrusted hosts lease accepted: %+v err=%v", invalid, err)
		}
	}
}

func TestTargetEvidenceHostsAnswerLeaseExpiresAndCannotBeRehashedLonger(t *testing.T) {
	base, a, _ := targetEvidenceFixture(t)
	a.Source, a.Confidence, a.DNSValidUntilUnixMS = TargetSourceHosts, TargetConfidenceCorroborated, 2000
	event := targetTestObservation(base, a, base.Paths[0], "hosts-answer", TargetEvidenceSuccess, 1100)
	event.ValidUntilUnixMS = 2000
	learned, err := ReduceTargetEvidence(ReduceTargetEvidenceInput{Previous: base, Scope: base.Scope, ScopeEpoch: base.ScopeEpoch, NowUnixMS: 1200, Events: []TargetObservation{event}})
	if err != nil {
		t.Fatalf("native hosts lease rejected by evidence admission: %v", err)
	}
	if record := targetTestLookup(t, learned, event.Key, 1200); record.Summary.ValidUntilUnixMS != 2000 || record.Events[0].Target.DNSValidUntilUnixMS != 2000 {
		t.Fatal("hosts lease was extended or erased")
	}
	if _, ok := LookupTargetEvidence(learned, TargetEvidenceQuery{Scope: base.Scope, ScopeEpoch: base.ScopeEpoch, TargetEpoch: event.TargetEpoch, Key: event.Key, NowUnixMS: 2000}); ok {
		t.Fatal("expired hosts answer remained available")
	}
	for _, kind := range []string{"extends-lease", "settles-after-expiry", "invented-static-lease"} {
		bad := event
		switch kind {
		case "extends-lease":
			bad.ValidUntilUnixMS = 2001
		case "settles-after-expiry":
			bad.ObservedAtUnixMS = 2000
			bad.ValidUntilUnixMS = 2100
		case "invented-static-lease":
			bad.Target.Confidence = TargetConfidenceCurrentMapping
		}
		if _, err := ReduceTargetEvidence(ReduceTargetEvidenceInput{Previous: base, Scope: base.Scope, ScopeEpoch: base.ScopeEpoch, NowUnixMS: 2100, Events: []TargetObservation{bad}}); err == nil {
			t.Fatalf("accepted %s", kind)
		}
	}
}

func TestHostsFiniteLeaseRejectsWrongConfidenceAndNegativeDeadline(t *testing.T) {
	for _, tc := range []struct {
		name       string
		confidence TargetConfidence
		deadline   int64
	}{
		{"observed-is-not-a-DNS-answer", TargetConfidenceObserved, 2000},
		{"current-static-mapping-cannot-invent-lease", TargetConfidenceCurrentMapping, 2000},
		{"negative-deadline", TargetConfidenceCorroborated, -1},
		{"conflicted-answer", TargetConfidence("conflicted"), 2000},
		{"unverified-answer", TargetConfidence("unverified"), 2000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := TargetInput{Hostname: "a.example", DestinationIP: "183.2.172.177", Port: 443, Protocol: TargetTCP, Source: TargetSourceHosts,
				Confidence: tc.confidence, DNSValidUntilUnixMS: tc.deadline, NowUnixMS: 1000}
			if _, err := NormalizeTarget(input); !errors.Is(err, ErrInvalidTarget) {
				t.Fatalf("invalid native lease accepted: %+v err=%v", input, err)
			}
			base, a, _ := targetEvidenceFixture(t)
			a.Source, a.Confidence, a.DNSValidUntilUnixMS = TargetSourceHosts, tc.confidence, tc.deadline
			event := targetTestObservation(base, a, base.Paths[0], tc.name, TargetEvidenceSuccess, 1100)
			event.ValidUntilUnixMS = 2000
			if _, err := ReduceTargetEvidence(ReduceTargetEvidenceInput{Previous: base, Scope: base.Scope, ScopeEpoch: base.ScopeEpoch, NowUnixMS: 1200, Events: []TargetObservation{event}}); !errors.Is(err, ErrInvalidTargetEvidence) {
				t.Fatalf("persisted descriptor bypassed source/lease checks: %v", err)
			}
		})
	}
}
