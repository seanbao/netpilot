package tunnel_test

import (
	"context"
	"strconv"
	"testing"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/adapter/outbound"
	C "github.com/metacubex/mihomo/constant"
	RC "github.com/metacubex/mihomo/rules/common"
	. "github.com/metacubex/mihomo/tunnel"
)

// Explicit unit-negative permit model, not genuine Core consent. The native
// capture/rule/objects are real. It is never used to dial; the test requires
// final admission=false and preserves the ordinary native route.
type applyFinalContextNegativePermit struct {
	*scopedTestPermit
	armed             bool
	originalContext   context.Context // Exact selector owner, this synchronous unit case only.
	finalTargetGuards int
	currentCalls      int
	factsCalls        int
}

func (p *applyFinalContextNegativePermit) Current() bool {
	p.currentCalls++
	return p.scopedTestPermit.Current()
}
func (p *applyFinalContextNegativePermit) Facts() RouteScopedPermitFacts {
	p.factsCalls++
	return p.scopedTestPermit.Facts()
}
func (p *applyFinalContextNegativePermit) MatchesRouteScopedTarget(r RouteResolution) bool {
	matched := r.Host == p.facts.Target.Value && r.DestinationPort == p.facts.Target.Port && r.Network == p.facts.Target.Protocol
	if matched && p.armed {
		p.finalTargetGuards++
		// All original actor source/execution checks precede this actual target
		// guard. Await the original occurrence's real cancellation notification;
		// returning the unit target match then reaches the original final Err.
		<-p.originalContext.Done()
	}
	return matched
}

func TestScopedApplyFinalContextFalsePreservesOriginalReasonAndRejectsAdmission(t *testing.T) {
	var originalCurrentCalls, originalFactsCalls int
	for _, observe := range []bool{false, true} {
		t.Run(strconv.FormatBool(observe), func(t *testing.T) {
			scopedTestConfig(t)
			direct := adapter.NewProxy(outbound.NewDirect())
			_, rootProxy := nativeInspectionSelector(t, "final-context-root", "DIRECT", direct, []C.Proxy{direct})
			UpdateProxies(map[string]C.Proxy{"final-context-root": rootProxy, "DIRECT": direct}, nil)
			UpdateRules([]C.Rule{RC.NewMatch("final-context-root")}, nil, nil)
			catalog, err := CaptureRouteAuthorityCatalog()
			if err != nil {
				t.Fatal(err)
			}
			bindings, err := catalog.Page(0, 1)
			if err != nil || len(bindings) != 1 {
				t.Fatal("actual rule binding missing", err)
			}
			capture, rows := nativeBindingCapture(t)
			root := nativeInspectionNamed(t, rows, "final-context-root")
			facts := scopedTestFacts(capture, root)
			facts.ScopeKind, facts.RuleSpace, facts.RuleFingerprint, facts.OriginalAdapter = "target", bindings[0].RuleSpace, bindings[0].RuleFingerprint, "final-context-root"
			facts.ScopeBindingOrdinal = bindings[0].BindingOrdinal
			facts.Target = RouteScopedCanonicalTarget{Kind: "domain", Value: "learning.example", Port: 443, Protocol: "tcp", Family: "any"}
			permit := &applyFinalContextNegativePermit{scopedTestPermit: &scopedTestPermit{facts: facts}}
			permit.live.Store(true) // Unit fixture input only; never Core/device proof.
			execution, err := PrepareRouteScopedExecution(context.Background(), permit, capture, RouteScopedExecutionRequest{RootObjectID: root.ObjectID, Network: C.TCP, AddressFamily: "any"})
			if err != nil {
				t.Fatal(err)
			}
			permit.currentCalls, permit.factsCalls = 0, 0
			var event RouteSelectionDiagnosticResult
			var events int
			if observe {
				t.Cleanup(SetRouteSelectionDiagnosticObserver(func(row RouteSelectionDiagnosticResult) {
					if row.EventKind == "selection_return" {
						event = row
						events++
					}
				}))
			}
			qualified := false
			defer func() { permit.armed = false; permit.originalContext = nil }()
			SetRouteResolutionSelector(func(r RouteResolution) RouteResolutionSelection {
				// The actor keeps a plain resolution with nativeRuleContext stripped.
				// Borrow only this original selector owner's existing context; no child,
				// replacement deadline or second occurrence is created.
				permit.originalContext = r.ScopedValidationContext()
				if permit.originalContext == nil {
					t.Fatal("original selector validation context missing")
				}
				selected := execution.Select(r)
				qualified = selected != nil
				permit.armed = true
				return RouteResolutionSelection{ScopedExecution: selected}
			})
			metadata := scopedTestMetadata(C.TCP)
			// Resolve only: no TCP/UDP, socket worker, business operation or dial is run.
			selected, err := ScopedExecutionTestResolve(metadata)
			if err != nil || !qualified || permit.finalTargetGuards != 1 || selected != rootProxy || metadata.RouteScopedExecution != nil {
				t.Fatal("final negative branch did not preserve original route/zero admission", err, qualified, permit.finalTargetGuards, selected == rootProxy, metadata.RouteScopedExecution != nil)
			}
			if !observe {
				originalCurrentCalls, originalFactsCalls = permit.currentCalls, permit.factsCalls
			} else {
				if permit.currentCalls != originalCurrentCalls || permit.factsCalls != originalFactsCalls {
					t.Fatal("trace changed original permit call counts", permit.currentCalls, originalCurrentCalls, permit.factsCalls, originalFactsCalls)
				}
				if events != 1 || !event.ApplyGuardKnown || event.ApplyGuardStage != "proxy_context_final" || event.ApplyStage != "unspecified" || event.Reason != "scoped_selection_declined" || !event.OriginalRetained || event.MetadataScoped || event.AdmissionTimingKnown {
					t.Fatal("final context false was mislabeled or changed the original outer reason/admission", events, event)
				}
			}
		})
	}
}
