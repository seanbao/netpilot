package tunnel

import (
	"encoding/json"
	"net/netip"
	"testing"

	C "github.com/metacubex/mihomo/constant"
	RC "github.com/metacubex/mihomo/rules/common"
)

type nativeContextTestRule struct {
	routeResolutionTestRule
	match func(*C.Metadata, C.RuleMatchHelper) (bool, string)
}

func (r nativeContextTestRule) Match(m *C.Metadata, h C.RuleMatchHelper) (bool, string) {
	return r.match(m, h)
}

func TestNativeRuleContextOnlyWorksDuringActualSelector(t *testing.T) {
	preserveAuthorityConfig(t)
	UpdateRules([]C.Rule{RC.NewMatch("DIRECT")}, nil, nil)
	operation := RC.NewDomain("context.example", "DIRECT")
	var observed, retained RouteResolution
	SetRouteResolutionObserver(func(r RouteResolution) {
		observed = r
		if _, _, valid := r.MatchNativeRule(operation); valid {
			t.Fatal("observer obtained matching capability")
		}
	})
	SetRouteResolutionSelector(func(r RouteResolution) RouteResolutionSelection {
		retained = r
		matched, adapter, valid := r.MatchNativeRule(operation)
		if !valid || !matched || adapter != "DIRECT" {
			t.Fatalf("real native selector cannot match: %t %q %t", matched, adapter, valid)
		}
		tampered := r
		tampered.Host = "other.example"
		if _, _, valid := tampered.MatchNativeRule(operation); valid {
			t.Fatal("edited receipt borrowed matching context")
		}
		encoded, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		var decoded RouteResolution
		if err := json.Unmarshal(encoded, &decoded); err != nil {
			t.Fatal(err)
		}
		if _, _, valid := decoded.MatchNativeRule(operation); valid {
			t.Fatal("JSON receipt forged matching context")
		}
		return RouteResolutionSelection{}
	})
	m := &C.Metadata{NetWork: C.TCP, Type: C.INNER, Host: "context.example", DstPort: 443}
	if _, _, err := resolveMetadata(m); err != nil {
		t.Fatal(err)
	}
	if observed.nativeRuleContext != nil {
		t.Fatal("observer retained private context")
	}
	if _, _, valid := retained.MatchNativeRule(operation); valid {
		t.Fatal("selector return left matching context live")
	}
	if _, _, valid := (RouteResolution{Host: "context.example"}).MatchNativeRule(operation); valid {
		t.Fatal("literal receipt forged matching context")
	}
}

func TestNativeRuleContextCannotRunFromAdmissionAfterSelectorReturn(t *testing.T) {
	preserveAuthorityConfig(t)
	ps := Proxies()
	ps["SECONDARY"] = &routeResolutionTestProxy{name: "SECONDARY", adapterType: C.Direct}
	UpdateProxies(ps, nil)
	UpdateRules([]C.Rule{RC.NewMatch("DIRECT")}, nil, nil)
	var checks int
	SetRouteResolutionSelector(func(r RouteResolution) RouteResolutionSelection {
		if matched, _, valid := r.MatchNativeRule(RC.NewMatch("SECONDARY")); !matched || !valid {
			t.Fatal("actual selector match invalid")
		}
		return fixedTestSelection(r, fixedContextAdmission{resolution: r, checked: func() { checks++ }})
	})
	m := &C.Metadata{NetWork: C.TCP, Type: C.INNER, Host: "context.example", DstPort: 443}
	selected, _, err := resolveMetadata(m)
	if err != nil || selected.Name() != "SECONDARY" || checks == 0 {
		t.Fatalf("fixed admission positive failed: %v %v checks=%d", selected, err, checks)
	}
}

type fixedContextAdmission struct {
	resolution RouteResolution
	checked    func()
}

func (a fixedContextAdmission) Allows(*C.Metadata, string) bool {
	_, _, valid := a.resolution.MatchNativeRule(RC.NewMatch("SECONDARY"))
	if valid {
		panic("matching context survived selector return")
	}
	a.checked()
	return true
}

func TestNativeRuleContextRejectsChangedSourceOrNewLocalFacts(t *testing.T) {
	for _, scenario := range []string{"public", "local_after_predicate", "target_changed", "source_changed", "panic", "nil_rule"} {
		t.Run(scenario, func(t *testing.T) {
			preserveAuthorityConfig(t)
			UpdateRules([]C.Rule{RC.NewMatch("DIRECT")}, nil, nil)
			SetRouteResolutionSelector(func(r RouteResolution) RouteResolutionSelection {
				operation := C.Rule(nativeContextTestRule{routeResolutionTestRule: routeResolutionTestRule{adapter: "DIRECT"}, match: func(m *C.Metadata, _ C.RuleMatchHelper) (bool, string) {
					// This host-unit fixture injects the fact a native DNS/IP
					// predicate can discover; genuine DNS/socket is a separate gate.
					switch scenario {
					case "local_after_predicate":
						m.DstIP = netip.MustParseAddr("10.0.0.7")
					case "target_changed":
						m.Host = "different.example"
					case "source_changed":
						UpdateRules([]C.Rule{RC.NewMatch("REJECT")}, nil, nil)
					case "panic":
						panic("native rule test")
					}
					return true, "DIRECT"
				}})
				if scenario == "nil_rule" {
					operation = nil
				}
				matched, adapter, valid := r.MatchNativeRule(operation)
				if scenario == "public" {
					if !matched || adapter != "DIRECT" || !valid {
						t.Fatal("public native predicate declined")
					}
				} else if matched || adapter != "" || valid {
					t.Fatalf("invalid actual-flow predicate retained result: %t %q %t", matched, adapter, valid)
				}
				return RouteResolutionSelection{}
			})
			if _, _, err := resolveMetadata(&C.Metadata{NetWork: C.TCP, Type: C.INNER, Host: "context.example", DstPort: 443}); err != nil {
				t.Fatal(err)
			}
		})
	}
}
