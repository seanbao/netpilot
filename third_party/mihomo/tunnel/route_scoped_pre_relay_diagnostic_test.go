package tunnel

import (
	"context"
	"net/netip"
	"reflect"
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"

	C "github.com/metacubex/mihomo/constant"
)

// Trusted-port orchestration spies, not Core consent or Native socket proof.
// The diagnostic facet delegates exactly once to the same Current body.
type scopedPreRelayPermitSpy struct {
	results                  []bool
	facts                    RouteScopedPermitFacts
	currentCalls, factsCalls int
	panicCurrent             int
	panicFacts               bool
	order                    []string
}

func (p *scopedPreRelayPermitSpy) Current() bool {
	p.currentCalls++
	p.order = append(p.order, "current")
	if p.currentCalls == p.panicCurrent {
		panic("original Current panic")
	}
	return p.results[p.currentCalls-1]
}
func (p *scopedPreRelayPermitSpy) Facts() RouteScopedPermitFacts {
	p.factsCalls++
	p.order = append(p.order, "facts")
	if p.panicFacts {
		panic("original Facts panic")
	}
	return p.facts
}

type scopedPreRelayDiagnosticPermitSpy struct {
	*scopedPreRelayPermitSpy
	reason     string
	facetCalls int
}

func (p *scopedPreRelayDiagnosticPermitSpy) CurrentWithReasonFor(original RouteScopedExecutionPermit) (bool, string) {
	p.facetCalls++
	if original != p {
		return original.Current(), "unspecified"
	}
	return p.Current(), p.reason
}

type scopedPreRelayOverridePermitSpy struct {
	*scopedPreRelayDiagnosticPermitSpy
	overrideCalls int
	panicOverride bool
}

func (p *scopedPreRelayOverridePermitSpy) Current() bool {
	p.overrideCalls++
	if p.panicOverride {
		panic("original wrapper Current panic")
	}
	return false
}

func TestScopedPreRelayDiagnosticPromotedFacetKeepsOriginalCurrentOverride(t *testing.T) {
	for _, panics := range []bool{false, true} {
		for _, enabled := range []bool{false, true} {
			base := &scopedPreRelayPermitSpy{results: []bool{true, true}}
			facet := &scopedPreRelayDiagnosticPermitSpy{scopedPreRelayPermitSpy: base, reason: "scoped_current_state_busy"}
			wrapper := &scopedPreRelayOverridePermitSpy{scopedPreRelayDiagnosticPermitSpy: facet, panicOverride: panics}
			var diagnostic *routeScopedCurrentDiagnostic
			if enabled {
				diagnostic = &routeScopedCurrentDiagnostic{}
			}
			if scopedPermitCurrentWithDiagnostic(wrapper, RouteScopedPermitFacts{}, diagnostic) || wrapper.overrideCalls != 1 || base.currentCalls != 0 || base.factsCalls != 0 {
				t.Fatal("promoted facet bypassed original Current override", enabled, panics, wrapper.overrideCalls, base.currentCalls, base.factsCalls)
			}
			if enabled {
				want := "unspecified"
				if panics {
					want = "permit_panic"
				}
				if diagnostic.permitStage != want || facet.facetCalls != 1 {
					t.Fatal("wrapper cause was invented from embedded receiver", diagnostic.permitStage, facet.facetCalls)
				}
			} else if facet.facetCalls != 0 {
				t.Fatal("disabled observer invoked optional facet")
			}
		}
	}
}

// Exact pre-change oracle, retained independently of the new helper.
func scopedPreRelayPermitOriginalOracle(p RouteScopedExecutionPermit, facts RouteScopedPermitFacts) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	if p == nil || reflect.ValueOf(p).Kind() == reflect.Pointer && reflect.ValueOf(p).IsNil() {
		return false
	}
	return p.Current() && p.Facts() == facts && p.Current()
}

func TestScopedPreRelayDiagnosticPermitOriginalCallParity(t *testing.T) {
	facts := RouteScopedPermitFacts{}
	for _, tc := range []struct {
		name         string
		results      []bool
		mismatch     bool
		panicCurrent int
		panicFacts   bool
		reason       string
	}{
		{name: "success", results: []bool{true, true}},
		{name: "first_false", results: []bool{false}, reason: "scoped_current_operations_busy"},
		{name: "second_false", results: []bool{true, false}, reason: "scoped_current_state_busy"},
		{name: "facts_mismatch", results: []bool{true}, mismatch: true},
		{name: "first_panic", results: []bool{true}, panicCurrent: 1},
		{name: "second_panic", results: []bool{true, true}, panicCurrent: 2},
		{name: "facts_panic", results: []bool{true}, panicFacts: true},
		{name: "unknown_reason", results: []bool{false}, reason: "private-unbounded-future-reason"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			makeSpy := func() *scopedPreRelayPermitSpy {
				value := facts
				if tc.mismatch {
					value.RecordID = "different-test-port-facts"
				}
				return &scopedPreRelayPermitSpy{results: tc.results, facts: value, panicCurrent: tc.panicCurrent, panicFacts: tc.panicFacts}
			}
			oracle := makeSpy()
			want := scopedPreRelayPermitOriginalOracle(oracle, facts)
			for _, enabled := range []bool{false, true} {
				for _, facet := range []bool{false, true} {
					spy := makeSpy()
					var permit RouteScopedExecutionPermit = spy
					wrapped := &scopedPreRelayDiagnosticPermitSpy{scopedPreRelayPermitSpy: spy, reason: tc.reason}
					if facet {
						permit = wrapped
					}
					previous := installedSelectionDiagnosticObserver.Swap(nil)
					var restore func()
					var diagnostic *routeScopedCurrentDiagnostic
					if enabled {
						restore = SetRouteSelectionDiagnosticObserver(func(RouteSelectionDiagnosticResult) {})
						diagnostic = &routeScopedCurrentDiagnostic{}
					}
					got := scopedPermitCurrentWithDiagnostic(permit, facts, diagnostic)
					if restore != nil {
						restore()
					}
					installedSelectionDiagnosticObserver.Store(previous)
					if got != want || spy.currentCalls != oracle.currentCalls || spy.factsCalls != oracle.factsCalls || !reflect.DeepEqual(spy.order, oracle.order) {
						t.Fatal("diagnostics changed original short circuit", enabled, facet, got, want, spy.order, oracle.order)
					}
					if !enabled && wrapped.facetCalls != 0 || enabled && facet && wrapped.facetCalls != spy.currentCalls {
						t.Fatal("facet replaced more than the original Current calls", enabled, facet, wrapped.facetCalls, spy.currentCalls)
					}
					if enabled && !got {
						stage := diagnostic.permitStage
						switch {
						case tc.panicCurrent != 0 || tc.panicFacts:
							if stage != "permit_panic" {
								t.Fatal("original panic was not retained", stage)
							}
						case tc.mismatch:
							if stage != "permit_facts_mismatch" {
								t.Fatal("original Facts mismatch not retained", stage)
							}
						case !facet || tc.name == "unknown_reason":
							if stage != "unspecified" {
								t.Fatal("unknown reason became invented/raw cause", stage)
							}
						default:
							if stage != tc.reason {
								t.Fatal("original closed reason changed", stage)
							}
						}
					}
				}
			}
		})
	}
}

func TestScopedPreRelayDiagnosticNilPermitAndPublisherPanicParity(t *testing.T) {
	var typedNil *scopedPreRelayPermitSpy
	for _, permit := range []RouteScopedExecutionPermit{nil, typedNil} {
		if scopedPermitCurrent(permit, RouteScopedPermitFacts{}) {
			t.Fatal("nil permit became current")
		}
		var diagnostic routeScopedCurrentDiagnostic
		if scopedPermitCurrentWithDiagnostic(permit, RouteScopedPermitFacts{}, &diagnostic) || diagnostic.permitStage != "permit_missing" {
			t.Fatal("nil diagnostic permit changed original rejection", diagnostic)
		}
	}
	for _, after := range []bool{false, true} {
		var captured RouteSelectionDiagnosticResult
		calls := 0
		restore := SetRouteSelectionDiagnosticObserver(func(value RouteSelectionDiagnosticResult) {
			calls++
			captured = value
			panic("passive observer panic")
		})
		err := admitRouteScopedPreRelay(context.Background(), &C.Metadata{}, nil, after)
		restore()
		if err != C.ErrScopedExecutionRevoked || calls != 1 || captured.EventKind != "scoped_pre_relay_guard_return" ||
			captured.GuardStage != "actor_identity" || !captured.GuardCurrentKnown || captured.GuardCurrent {
			t.Fatal("publisher changed the original guard error", err, calls, captured)
		}
		want := "pre_relay_before_handshake"
		if after {
			want = "pre_relay_after_handshake"
		}
		if captured.OutcomeStage != want {
			t.Fatal("original guard location changed", captured.OutcomeStage)
		}
	}
	if routeSelectionDiagnosticGuardStage("private-payload") != "unspecified" || routeSelectionDiagnosticPermitStage("private-payload") != "unspecified" ||
		routeSelectionDiagnosticPermitStage("scoped_current_unrecognized_private_payload") != "unspecified" {
		t.Fatal("diagnostic cause is not a closed mapping")
	}
}

// Literal actor scaffolding reaches only original negative gates. It cannot
// resolve a branch, create a selection, dial or prove live Native authority.
func scopedWholeFinalOriginalAdmitOracle(ctx context.Context, m *C.Metadata, candidate C.Proxy) error {
	p, ok := candidate.(*routeScopedProxy)
	if !ok || m == nil || m.RouteScopedExecution != p || !p.current(ctx, m) {
		return C.ErrScopedExecutionRevoked
	}
	return nil
}

func TestScopedPreRelayWholeFinalAdmitOriginalNegativeParity(t *testing.T) {
	for _, name := range []string{"nil", "metadata_wrong", "current_false", "facts_mismatch", "override_false", "override_panic", "current_panic"} {
		t.Run(name, func(t *testing.T) {
			build := func() (*routeScopedProxy, *C.Metadata, C.Proxy, *scopedPreRelayPermitSpy, *scopedPreRelayOverridePermitSpy) {
				facts := RouteScopedPermitFacts{Source: ruleauthority.Read().Source(), ValidUntilUnixMS: time.Now().Add(time.Minute).UnixMilli()}
				base := &scopedPreRelayPermitSpy{facts: facts, results: []bool{false}}
				facet := &scopedPreRelayDiagnosticPermitSpy{scopedPreRelayPermitSpy: base, reason: "scoped_current_operations_busy"}
				var permit RouteScopedExecutionPermit = facet
				var override *scopedPreRelayOverridePermitSpy
				if name == "facts_mismatch" {
					base.results = []bool{true}
					base.facts.RecordID = "different-test-facts"
				}
				if name == "current_panic" {
					base.panicCurrent = 1
				}
				if name == "override_false" || name == "override_panic" {
					override = &scopedPreRelayOverridePermitSpy{scopedPreRelayDiagnosticPermitSpy: facet, panicOverride: name == "override_panic"}
					permit = override
				}
				m := &C.Metadata{Host: "unit.invalid", DstIP: netip.MustParseAddr("8.8.8.8"), DstPort: 80, NetWork: C.TCP}
				p := &routeScopedProxy{execution: &RouteScopedExecution{facts: facts, permit: permit}, target: m.RouteTargetIdentity(), port: 80, network: C.TCP}
				p.leafInvoked.Store(true) // Negative final-admit model only: reach original permit gate, never dial authority.
				m.RouteScopedExecution = p
				m.RouteAuthorityEpoch, m.RouteAuthorityRuleRevision, m.RouteAuthorityProxyRevision = facts.Source.NativeEpoch, facts.Source.RuleRevision, facts.Source.ProxyRevision
				var candidate C.Proxy = p
				if name == "nil" {
					candidate = nil
				}
				if name == "metadata_wrong" {
					m.RouteScopedExecution = nil
				}
				return p, m, candidate, base, override
			}
			_, om, op, oracle, oo := build()
			want := scopedWholeFinalOriginalAdmitOracle(context.Background(), om, op)
			if want != C.ErrScopedExecutionRevoked {
				t.Fatal("negative oracle unexpectedly became executable", want)
			}
			for _, enabled := range []bool{false, true} {
				_, m, p, actual, override := build()
				var diagnostic *routeScopedCurrentDiagnostic
				if enabled {
					diagnostic = &routeScopedCurrentDiagnostic{}
				}
				previous := installedSelectionDiagnosticObserver.Swap(nil)
				callbacks := 0
				var restore func()
				if enabled {
					restore = SetRouteSelectionDiagnosticObserver(func(RouteSelectionDiagnosticResult) { callbacks++ })
				}
				got := admitRouteScopedDialWithDiagnostic(context.Background(), m, p, diagnostic)
				if restore != nil {
					restore()
				}
				installedSelectionDiagnosticObserver.Store(previous)
				if got != want || callbacks != 0 || actual.currentCalls != oracle.currentCalls || actual.factsCalls != oracle.factsCalls || !reflect.DeepEqual(actual.order, oracle.order) {
					t.Fatal("whole-final diagnostics repeated or changed original guard", enabled, got, callbacks, actual.order, oracle.order)
				}
				if override != nil && (override.overrideCalls != oo.overrideCalls || actual.currentCalls != 0) {
					t.Fatal("original override bypassed")
				}
				if enabled && (name == "nil" || name == "metadata_wrong") && diagnostic.stage != "actor_identity" {
					t.Fatal("identity location changed", diagnostic.stage)
				}
				if enabled && name == "current_false" && (diagnostic.stage != "execution_permit_initial" || diagnostic.permitStage != "scoped_current_operations_busy") {
					t.Fatal("original permit reason lost", diagnostic)
				}
			}
		})
	}
}

func TestScopedPreRelayWholeFinalPublisherCopiesClosedOriginalScalars(t *testing.T) {
	for _, panics := range []bool{false, true} {
		var captured RouteSelectionDiagnosticResult
		calls := 0
		observer := &routeSelectionDiagnosticObserver{observe: func(value RouteSelectionDiagnosticResult) {
			calls++
			captured = value
			if panics {
				panic("passive observer panic")
			}
		}}
		guard := routeScopedCurrentDiagnostic{stage: "execution_permit_initial", permitStage: "scoped_current_state_busy"}
		before := guard
		observer.publishScopedDialWithGuard("scoped_whole_dial_return", nil, nil, time.Time{}, diagnosticWholeFinalAdmission, 1, false, false, false, true, false, C.ErrScopedExecutionRevoked, nil, false, &guard)
		if calls != 1 || guard != before || captured.EventKind != "scoped_whole_dial_return" || captured.OutcomeStage != "whole_final_admission_declined" ||
			!captured.GuardCurrentKnown || captured.GuardCurrent || captured.GuardStage != guard.stage || captured.GuardPermitStage != guard.permitStage {
			t.Fatal("original final guard result changed", captured)
		}
		guard.stage, guard.permitStage = "private-payload", "scoped_current_private-payload"
		observer.publishScopedDialWithGuard("scoped_whole_dial_return", nil, nil, time.Time{}, diagnosticWholeFinalAdmission, 1, false, false, false, true, false, C.ErrScopedExecutionRevoked, nil, false, &guard)
		if captured.GuardStage != "unspecified" || captured.GuardPermitStage != "unspecified" {
			t.Fatal("unknown cause leaked or became authority", captured)
		}
	}
}
