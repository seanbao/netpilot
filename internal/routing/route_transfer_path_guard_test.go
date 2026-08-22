package routing

import (
	"strings"
	"testing"
)

func transferPathGuardFixture(t *testing.T, plan RouteCatalogTargetPlan) *RouteTransferPathGuard {
	t.Helper()
	binding, err := RouteObservedBindingSHA256(plan.Binding)
	if err != nil {
		t.Fatal(err)
	}
	cohort := "sha256:" + strings.Repeat("a", 64)
	if plan.TransferTrial != nil {
		cohort = plan.TransferTrial.IdentitySHA256
	}
	g := &RouteTransferPathGuard{SchemaVersion: 1, CohortIdentitySHA256: cohort, BindingIdentitySHA256: binding, CreatedAtUnixMS: 1_000_000, ValidUntilUnixMS: 1_100_000}
	for _, path := range plan.Plan.OrderedCandidates[:2] {
		name := path.Name
		if path.Type == PathTypeDirect {
			name = "DIRECT"
		}
		chain := []string{name}
		if path.Type == PathTypeProxyGroup {
			chain = []string{"leaf-for-" + name, name}
		}
		g.Paths = append(g.Paths, RouteTransferPathChain{Path: path, AdapterChain: chain})
	}
	g.IdentitySHA256 = RouteTransferPathGuardSHA256(*g)
	return g
}

func TestTransferPathGuardRejectsRehashedInvalidEvidenceBinding(t *testing.T) {
	for _, reason := range []RoutePlanReasonCode{RoutePlanReasonTargetTransfer, RoutePlanReasonTransferBaselineRetained} {
		t.Run(string(reason), func(t *testing.T) {
			for name, change := range map[string]func(*RouteCatalogTargetPlan){
				"missing":          func(p *RouteCatalogTargetPlan) { p.TransferPathGuard = nil },
				"different target": func(p *RouteCatalogTargetPlan) { p.Binding.TargetIdentity.Value = "other.example" },
				"different epoch":  func(p *RouteCatalogTargetPlan) { p.Binding.TargetEpoch++ },
				"udp":              func(p *RouteCatalogTargetPlan) { p.Binding.TargetIdentity.Protocol = TargetUDP },
				"wrong cohort":     func(p *RouteCatalogTargetPlan) { p.TransferPathGuard.CohortIdentitySHA256 = "bad" },
				"extended expiry":  func(p *RouteCatalogTargetPlan) { p.TransferPathGuard.ValidUntilUnixMS = 1_300_001 },
				"no paths":         func(p *RouteCatalogTargetPlan) { p.TransferPathGuard.Paths = nil },
				"single path":      func(p *RouteCatalogTargetPlan) { p.TransferPathGuard.Paths = p.TransferPathGuard.Paths[:1] },
				"primary outside guard": func(p *RouteCatalogTargetPlan) {
					outside := p.Plan.Primary
					outside.Type, outside.Name = PathTypeNode, "unguarded-node"
					p.Scope.Candidates = append(p.Scope.Candidates, outside)
					p.Plan.Primary = outside
				},
				"duplicate paths": func(p *RouteCatalogTargetPlan) { p.TransferPathGuard.Paths[1] = p.TransferPathGuard.Paths[0] },
				"unlisted path":   func(p *RouteCatalogTargetPlan) { p.TransferPathGuard.Paths[0].Path.Name = "unknown" },
				"wrong root":      func(p *RouteCatalogTargetPlan) { p.TransferPathGuard.Paths[0].AdapterChain = []string{"unknown"} },
				"cyclic chain": func(p *RouteCatalogTargetPlan) {
					c := p.TransferPathGuard.Paths[0].AdapterChain
					p.TransferPathGuard.Paths[0].AdapterChain = append(c, c[len(c)-1])
				},
			} {
				t.Run(name, func(t *testing.T) {
					_, _, execution := catalogExecutionObservedFixture(t, RouteEnforcementEnforce)
					p := execution.TargetPlans[0]
					p.Plan.ReasonCode = reason
					p.TransferPathGuard = transferPathGuardFixture(t, p)
					if err := ValidateRouteTransferPathGuard(p); err != nil {
						t.Fatal(err)
					}
					change(&p)
					if p.TransferPathGuard != nil {
						p.TransferPathGuard.IdentitySHA256 = RouteTransferPathGuardSHA256(*p.TransferPathGuard)
					}
					if ValidateRouteTransferPathGuard(p) == nil {
						t.Fatal("invalid guard accepted")
					}
				})
			}
		})
	}
}
