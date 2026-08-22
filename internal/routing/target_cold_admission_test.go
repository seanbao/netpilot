package routing

import (
	"errors"
	"testing"
)

func TestAdmitColdTargetEvidencePreservesProducerEpochAndTimes(t *testing.T) {
	base, a, _ := targetEvidenceFixture(t)
	base.Leases, base.NextTargetEpoch = nil, 0
	event := targetTestObservation(base, a, base.Paths[0], "cold", TargetEvidenceSuccess, 1100)
	event.TargetEpoch = 0
	event.StartedAtUnixMS = 1050
	input := ColdTargetEvidenceInput{Previous: base, Scope: base.Scope, ScopeEpoch: base.ScopeEpoch, Target: a.Identity,
		SourcePlanIdentitySHA256: event.PlanIdentitySHA256, SourcePlanGeneration: event.PlanGeneration, MinimumPlanGeneration: 1,
		NowUnixMS: 1200, Events: []TargetObservation{event}}
	result, err := AdmitColdTargetEvidence(input)
	if err != nil {
		t.Fatal(err)
	}
	got := result.Records[0].Events[0]
	if got.TargetEpoch != 0 || got.StartedAtUnixMS != event.StartedAtUnixMS || got.ObservedAtUnixMS != event.ObservedAtUnixMS ||
		got.CoreAdmission.TargetEpoch != result.Leases[0].Epoch || got.CoreAdmission.AdmittedAtUnixMS != 1200 || result.Records[0].TargetEpoch == 0 {
		t.Fatalf("producer facts were rewritten instead of separately admitted: %+v", got)
	}
	if _, err := ReduceTargetEvidence(ReduceTargetEvidenceInput{Previous: result, Scope: result.Scope, ScopeEpoch: result.ScopeEpoch,
		NowUnixMS: 1300, Events: []TargetObservation{got}}); !errors.Is(err, ErrTargetEvidenceFence) {
		t.Fatalf("ordinary intake forged admission: %v", err)
	}
	input.Previous, input.NowUnixMS = result, 1300
	result, err = AdmitColdTargetEvidence(input)
	if err != nil || len(result.Records[0].Events) != 1 || result.Records[0].Events[0].CoreAdmission.AdmittedAtUnixMS != 1200 {
		t.Fatalf("cold transport replay was not idempotent: %+v %v", result, err)
	}
	input.MinimumPlanGeneration = event.PlanGeneration + 1
	if _, err := AdmitColdTargetEvidence(input); !errors.Is(err, ErrTargetEvidenceFence) {
		t.Fatalf("cold generation barrier bypassed: %v", err)
	}
}

func TestAdmitColdTargetEvidenceRejectsWrongSourceWithoutMutation(t *testing.T) {
	base, a, _ := targetEvidenceFixture(t)
	event := targetTestObservation(base, a, base.Paths[0], "cold", TargetEvidenceSuccess, 1100)
	event.TargetEpoch = 0
	input := ColdTargetEvidenceInput{Previous: base, Scope: base.Scope, ScopeEpoch: base.ScopeEpoch, Target: a.Identity,
		SourcePlanIdentitySHA256: event.PlanIdentitySHA256, SourcePlanGeneration: event.PlanGeneration + 1,
		NowUnixMS: 1200, Events: []TargetObservation{event}}
	if _, err := AdmitColdTargetEvidence(input); !errors.Is(err, ErrTargetEvidenceFence) {
		t.Fatalf("wrong source generation admitted: %v", err)
	}
	if len(base.Records) != 0 || base.ObservedAtUnixMS != 1000 {
		t.Fatal("failed admission mutated source")
	}
}
