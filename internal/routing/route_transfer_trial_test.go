package routing

import (
	"reflect"
	"testing"
)

func TestTransferTrialCanonicalContractKeepsBaselineAndOwnsInput(t *testing.T) {
	input, catalog, execution := catalogExecutionObservedFixture(t, RouteEnforcementEnforce)
	hot := &execution.TargetPlans[0]
	baseline := hot.Plan.Primary
	candidate := hot.Plan.OrderedCandidates[1]
	trial, err := BuildRouteTransferTrial(*hot, candidate, 1_000_000, 1_020_000, 3, 1, 500)
	if err != nil {
		t.Fatal(err)
	}
	hot.TransferTrial = &trial
	hot.TransferPathGuard = transferPathGuardFixture(t, *hot)
	hot.PlanIdentitySHA256, err = RouteCatalogTargetPlanIdentitySHA256(*hot)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := BuildRouteCatalogOnlySnapshot(input, catalog, execution)
	if err != nil {
		t.Fatal(err)
	}
	data, err := CanonicalRoutePlanSnapshotBytes(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := ParseCanonicalRoutePlanSnapshot(data)
	if err != nil || !reflect.DeepEqual(snapshot, parsed) {
		t.Fatal("trial canonical round trip", err)
	}
	if parsed.CatalogExecution.TargetPlans[0].Plan.Primary != baseline {
		t.Fatal("trial replaced unlimited baseline plan")
	}
	trial.MaxNewConnections = 8
	if parsed.CatalogExecution.TargetPlans[0].TransferTrial.MaxNewConnections != 3 {
		t.Fatal("input alias changed installed budget")
	}
	parsed.CatalogExecution.TargetPlans[0].TransferTrial.MaxNewConnections = 8
	if _, err := CanonicalRoutePlanSnapshotBytes(parsed); err == nil {
		t.Fatal("mutated unsigned budget accepted")
	}
}

func TestTransferTrialRejectsRehashedPermissionAndBudgetExpansion(t *testing.T) {
	for name, change := range map[string]func(*RouteCatalogTargetPlan){
		"cold":       func(p *RouteCatalogTargetPlan) { p.Binding.TargetEpoch = 0 },
		"udp":        func(p *RouteCatalogTargetPlan) { p.Binding.TargetIdentity.Protocol = TargetUDP },
		"target":     func(p *RouteCatalogTargetPlan) { p.Binding.TargetIdentity.Value = "another.example" },
		"fixed":      func(p *RouteCatalogTargetPlan) { p.Constraint.Class = RuleConstraintFixed },
		"observe":    func(p *RouteCatalogTargetPlan) { p.Constraint.EnforcementMode = RouteEnforcementObserve },
		"unlisted":   func(p *RouteCatalogTargetPlan) { p.TransferTrial.Candidate.Name = "unlisted" },
		"baseline":   func(p *RouteCatalogTargetPlan) { p.TransferTrial.Candidate = p.Plan.Primary },
		"unbounded":  func(p *RouteCatalogTargetPlan) { p.TransferTrial.MaxNewConnections = 9 },
		"concurrent": func(p *RouteCatalogTargetPlan) { p.TransferTrial.MaxConcurrentConnections = 3 },
		"no_budget":  func(p *RouteCatalogTargetPlan) { p.TransferTrial.MaxNewConnections = 0 },
		"expiry":     func(p *RouteCatalogTargetPlan) { p.TransferTrial.ValidUntilUnixMS = p.TransferTrial.IssuedAtUnixMS },
		"lifetime": func(p *RouteCatalogTargetPlan) {
			p.TransferTrial.ValidUntilUnixMS = p.TransferTrial.IssuedAtUnixMS + MaxTransferTrialLifetimeMS + 1
		},
		"timeout": func(p *RouteCatalogTargetPlan) { p.TransferTrial.DialTimeoutMS = 5001 },
	} {
		t.Run(name, func(t *testing.T) {
			_, _, execution := catalogExecutionObservedFixture(t, RouteEnforcementEnforce)
			plan := execution.TargetPlans[0]
			trial, err := BuildRouteTransferTrial(plan, plan.Plan.OrderedCandidates[1], 1_000_000, 1_020_000, 3, 1, 500)
			if err != nil {
				t.Fatal(err)
			}
			plan.TransferTrial = &trial
			change(&plan)
			plan.TransferTrial.IdentitySHA256 = RouteTransferTrialIdentitySHA256(*plan.TransferTrial)
			if ValidateRouteTransferTrial(plan) == nil {
				t.Fatal("rehashed invalid trial accepted")
			}
		})
	}
}
