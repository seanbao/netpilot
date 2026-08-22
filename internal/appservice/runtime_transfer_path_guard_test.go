package appservice

import (
	"reflect"
	"strings"
	"testing"

	"github.com/seanbao/netpilot/internal/routing"
)

// This is a pure portable guard-projection model, not native custody, consent,
// or device throughput proof. It never installs the manufactured data as a plan.
func retainedTransferGuardModel(t *testing.T) (*runtimeTargetLearningState, RuntimeCatalogTargetPlan, int64) {
	t.Helper()
	now := int64(1_000_000)
	hash := "sha256:" + strings.Repeat("a", 64)
	baseline := routing.BoundPathRef{Type: routing.PathTypeProxyGroup, Name: "AUTO", ProfileID: "guard-model", ProfileContentSHA256: hash, GraphGeneration: 1}
	candidate := baseline
	candidate.Type, candidate.Name = routing.PathTypeDirect, ""
	index := uint32(0)
	binding := routing.RouteObservedBinding{CatalogIdentitySHA256: hash, RuleSpace: "main", RuleIndex: &index,
		RuleFingerprint: hash, OriginalPath: baseline, ScopeIdentitySHA256: hash, ScopeEpoch: 1,
		TargetIdentity: routing.TargetIdentity{Kind: routing.TargetDomain, Value: "download.example", Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny}, TargetEpoch: 1}
	trial := &routing.RouteTransferTrial{IdentitySHA256: hash, Candidate: candidate, IssuedAtUnixMS: now - 1_000, ValidUntilUnixMS: now + 10_000}
	decision := runtimeTransferDecision{Binding: binding, CreatedUnixMS: now - 5_000, ValidUntilUnixMS: now + 50_000, Baseline: &baseline, Trial: trial}
	for _, path := range []routing.BoundPathRef{baseline, candidate} {
		chain := []string{"node-a", "AUTO"}
		if path == candidate {
			chain = []string{"DIRECT"}
		}
		for n := 0; n < 3; n++ {
			decision.Samples = append(decision.Samples, runtimeTransferSample{Path: path, AdapterChain: chain})
		}
	}
	plan := RuntimeCatalogTargetPlan{Binding: binding, Scope: routing.CandidateScope{Candidates: []routing.BoundPathRef{baseline, candidate}},
		Plan: routing.RoutePlan{Primary: baseline, OrderedCandidates: []routing.BoundPathRef{baseline, candidate}, ReasonCode: routing.RoutePlanReasonTransferBaselineRetained, ValidUntilUnixMS: now + 1_000}}
	return &runtimeTargetLearningState{TransferDecisions: []runtimeTransferDecision{decision}}, plan, now
}

func TestRetainedTransferBaselineGuardPersistsWithoutExecutableTrial(t *testing.T) {
	for _, state := range []string{"no-plan-trial", "expired-trial", "stopped-trial", "retired-decision"} {
		t.Run(state, func(t *testing.T) {
			value, plan, now := retainedTransferGuardModel(t)
			item := &value.TransferDecisions[0]
			switch state {
			case "expired-trial":
				item.Trial.ValidUntilUnixMS = now
			case "stopped-trial":
				item.TrialStoppedBy = &runtimeTransferTrialStop{}
			case "retired-decision":
				item.RetiredAtUnixMS = now - 1
			}
			before := cloneRuntimeTargetLearning(value)
			attachRuntimeTransferPathGuard(value, &plan, now)
			g := plan.TransferPathGuard
			if plan.TransferTrial != nil || g == nil || len(g.Paths) != 2 || g.CohortIdentitySHA256 != item.Trial.IdentitySHA256 ||
				g.CreatedAtUnixMS != item.CreatedUnixMS || g.ValidUntilUnixMS != item.ValidUntilUnixMS {
				t.Fatal("retained baseline lost or renewed its original two-path guard", state, g)
			}
			if g.Paths[0].Path != *item.Baseline || g.Paths[1].Path != item.Trial.Candidate ||
				!reflect.DeepEqual(g.Paths[0].AdapterChain, []string{"node-a", "AUTO"}) || !reflect.DeepEqual(g.Paths[1].AdapterChain, []string{"DIRECT"}) {
				t.Fatal("guard did not retain exact original cohort chains", g)
			}
			if err := routing.ValidateRouteTransferPathGuard(plan); err != nil {
				t.Fatal("portable retained guard is invalid", err)
			}
			if !reflect.DeepEqual(value, before) {
				t.Fatal("guard projection mutated source evidence or trial")
			}
		})
	}
}

func TestRetainedTransferBaselineGuardRejectsStaleSourceAndChains(t *testing.T) {
	for _, state := range []string{"binding-changed", "expired-cohort", "before-cohort", "path-withdrawn", "review-withdrawn", "chain-mismatch"} {
		t.Run(state, func(t *testing.T) {
			value, plan, now := retainedTransferGuardModel(t)
			item := &value.TransferDecisions[0]
			switch state {
			case "binding-changed":
				item.Binding.TargetEpoch++
			case "expired-cohort":
				item.ValidUntilUnixMS = now
			case "before-cohort":
				item.CreatedUnixMS = now + 1
			case "path-withdrawn":
				item.PathInvalidatedBy = &routing.RouteTransferPathRetirement{}
			case "review-withdrawn":
				item.ReviewInvalidatedBy = &runtimeTransferReviewSample{}
			case "chain-mismatch":
				item.Samples[1].AdapterChain = []string{"node-b", "AUTO"}
			}
			attachRuntimeTransferPathGuard(value, &plan, now)
			if plan.TransferPathGuard != nil || routing.ValidateRouteTransferPathGuard(plan) == nil {
				t.Fatal("retained plan acquired a guard from unavailable source evidence", state)
			}
		})
	}
}
