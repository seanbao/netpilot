package appservice

import (
	"reflect"
	"testing"

	"github.com/seanbao/netpilot/internal/routing"
)

func TestExactTargetDialSuccessCanOverrideGlobalFailurePrior(t *testing.T) {
	path := routing.BoundPathRef{Type: routing.PathTypeDirect, ProfileID: "profile", GraphGeneration: 1}
	target := routing.TargetIdentity{Kind: routing.TargetDomain, Value: "available.example", Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny, Port: 443}
	base := routing.PathHealthSnapshot{ContextID: "network", Paths: []routing.PathHealth{{Path: path,
		ContextID: "network", State: routing.PathHealthUnhealthy, CircuitOpenUntilUnixMS: 5000,
		ConsecutiveFailures: 3, EvidenceCount: 3, LastObservedUnixMS: 500, LossRateBPS: 9000}}}
	before := base.Paths[0]
	evidence := routing.TargetEvidenceSnapshot{Records: []routing.TargetEvidenceRecord{{
		Key: routing.TargetEvidenceKey{Target: target, Path: path, Level: routing.TargetEvidenceDial},
		Summary: routing.TargetEvidenceSummary{State: routing.TargetEvidenceAvailable, SuccessCount: 1,
			ConfidenceBPS: 8500, LastObservedUnixMS: 900, ValidUntilUnixMS: 2000, LatencyP50MS: 25},
	}}}
	result := runtimeTargetRankHealth(base, evidence, target, 1000)
	got := result.Paths[0]
	if got.State != routing.PathHealthHealthy || got.CircuitOpenUntilUnixMS != 0 || got.ConsecutiveFailures != 0 ||
		got.AvailabilityConfidenceBPS != 8500 || got.LastObservedUnixMS != 900 || got.ConnectLatencyP50MS != 25 || result.ValidUntilUnixMS != 2000 {
		t.Fatalf("exact target evidence lost to global failure prior: %#v", result)
	}
	if base.Paths[0] != before {
		t.Fatal("modified global evidence")
	}
	// Positive target evidence is not authorization to ignore a quarantine.
	base.Paths[0].State = routing.PathHealthQuarantined
	if got := runtimeTargetRankHealth(base, evidence, target, 1000).Paths[0]; got != base.Paths[0] {
		t.Fatalf("target hint bypassed quarantine: %#v", got)
	}
}

func TestTargetCoolingDoesNotInheritStaleGlobalObservationTimestamp(t *testing.T) {
	path := routing.BoundPathRef{Type: routing.PathTypeDirect, ProfileID: "profile", GraphGeneration: 1}
	target := routing.TargetIdentity{Kind: routing.TargetDomain, Value: "cooling.example", Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny, Port: 443}
	base := routing.PathHealthSnapshot{ContextID: "network", Paths: []routing.PathHealth{{Path: path,
		ContextID: "network", State: routing.PathHealthHealthy, EvidenceCount: 20, LastObservedUnixMS: 1}}}
	evidence := routing.TargetEvidenceSnapshot{Records: []routing.TargetEvidenceRecord{{
		Key: routing.TargetEvidenceKey{Target: target, Path: path, Level: routing.TargetEvidenceDial},
		Summary: routing.TargetEvidenceSummary{State: routing.TargetEvidenceCooling, FailureCount: 2, ConsecutiveFailures: 2,
			LastObservedUnixMS: 99900, ValidUntilUnixMS: 101000, CooldownUntilUnixMS: 101000},
	}}}
	got := runtimeTargetRankHealth(base, evidence, target, 100000).Paths[0]
	if got.State != routing.PathHealthUnhealthy || got.LastObservedUnixMS != 99900 || got.EvidenceCount != 2 || got.CircuitOpenUntilUnixMS != 101000 {
		t.Fatalf("fresh cooling would be discarded as stale global health: %#v", got)
	}
	if got := runtimeTargetRankHealth(base, evidence, target, 101000); !reflect.DeepEqual(got, base) {
		t.Fatal("expired target cooling survived its own deadline")
	}
}

func TestTargetRankProjectionKeepsScopeAndProtocolLayerSeparate(t *testing.T) {
	target := routing.TargetIdentity{Kind: routing.TargetDomain, Value: "a.example", Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny, Port: 443}
	base := routing.PathHealthSnapshot{ContextID: "network", Paths: []routing.PathHealth{}}
	for _, mode := range []string{"other_target", "tls", "manual_verification", "future", "unknown"} {
		t.Run(mode, func(t *testing.T) {
			record := routing.TargetEvidenceRecord{Key: routing.TargetEvidenceKey{Target: target, Level: routing.TargetEvidenceDial},
				Summary: routing.TargetEvidenceSummary{State: routing.TargetEvidenceAvailable, SuccessCount: 1, LastObservedUnixMS: 900, ValidUntilUnixMS: 2000}}
			switch mode {
			case "other_target":
				record.Key.Target.Value = "b.example"
			case "tls":
				record.Key.Level = routing.TargetEvidenceTLS
			case "manual_verification":
				record.Key.VerificationID = "manual"
			case "future":
				record.Summary.LastObservedUnixMS = 1100
			case "unknown":
				record.Summary.State = routing.TargetEvidenceUnconfirmed
			}
			got := runtimeTargetRankHealth(base, routing.TargetEvidenceSnapshot{Records: []routing.TargetEvidenceRecord{record}}, target, 1000)
			if len(got.Paths) != 0 || got.ValidUntilUnixMS != 0 {
				t.Fatalf("unrelated evidence affected rank: %#v", got)
			}
		})
	}
}
