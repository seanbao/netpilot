package tunnel_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/adapter/outbound"
	C "github.com/metacubex/mihomo/constant"
	P "github.com/metacubex/mihomo/constant/provider"
	R "github.com/metacubex/mihomo/rules"
	RP "github.com/metacubex/mihomo/rules/provider"
	. "github.com/metacubex/mihomo/tunnel"
)

func capturedProviderSemantic(t *testing.T, payload []string, source, noResolve, logical bool) (*RouteAuthorityCatalog, string, string) {
	t.Helper()
	provider := RP.NewInlineProvider("domains", P.Domain, payload, R.ParseRule)
	if closer, ok := provider.(interface{ Close() error }); ok {
		t.Cleanup(func() { _ = closer.Close() })
	}
	var rule C.Rule
	var err error
	if logical {
		options := ""
		if source {
			options += ",src"
		}
		if noResolve {
			options += ",no-resolve"
		}
		rule, err = R.ParseRule("AND", "((RULE-SET,domains"+options+"),(DOMAIN-SUFFIX,example))", "DIRECT", nil, nil)
	} else {
		rule, err = RP.NewRuleSet("domains", "DIRECT", source, noResolve)
	}
	if err != nil {
		t.Fatal(err)
	}
	UpdateProxies(map[string]C.Proxy{"DIRECT": adapter.NewProxy(outbound.NewDirect())}, nil)
	UpdateRules([]C.Rule{rule}, nil, map[string]P.RuleProvider{"domains": provider})
	capture, err := CaptureRouteAuthorityCatalog()
	if err != nil {
		t.Fatal(err)
	}
	rows, err := capture.Page(0, 1)
	if err != nil || len(rows) != 1 {
		t.Fatal("actual provider catalog", err)
	}
	// JSON keeps this regression buildable on the real pre-change Native:
	// its absence is a behavioral RED, rather than a new-field compile failure.
	raw, err := json.Marshal(rows[0])
	if err != nil {
		t.Fatal(err)
	}
	var row map[string]any
	if err := json.Unmarshal(raw, &row); err != nil {
		t.Fatal(err)
	}
	semantic, _ := row["rule_provider_semantic_sha256"].(string)
	return capture, semantic, rows[0].RuleFingerprint
}

func TestRuleProviderSemanticComesFromCompleteActualContentAndRuleOptions(t *testing.T) {
	scopedTestConfig(t)
	first, semantic, fingerprint := capturedProviderSemantic(t, []string{"+.example", "first.test"}, false, false, false)
	if len(semantic) != 71 || !strings.HasPrefix(semantic, "sha256:") {
		t.Fatal("actual RULE-SET has no complete stable provider semantic proof")
	}
	_, repeated, sameFingerprint := capturedProviderSemantic(t, []string{"+.example", "first.test"}, false, false, false)
	if first.Current() || repeated != semantic || fingerprint != sameFingerprint {
		t.Fatal("same content retained an old source or lost stable semantics")
	}
	for _, tc := range []struct {
		name              string
		payload           []string
		source, noResolve bool
	}{
		{"content", []string{"+.example", "changed.test"}, false, false},
		{"source_option", []string{"+.example", "first.test"}, true, false},
		{"resolve_option", []string{"+.example", "first.test"}, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, actual, oldFingerprint := capturedProviderSemantic(t, tc.payload, tc.source, tc.noResolve, false)
			if actual == "" || actual == semantic || oldFingerprint != fingerprint {
				t.Fatal("same kind/value/adapter concealed changed content or behavior")
			}
		})
	}
	t.Run("logical_child_options", func(t *testing.T) {
		_, a, _ := capturedProviderSemantic(t, []string{"+.example"}, false, false, true)
		_, b, _ := capturedProviderSemantic(t, []string{"+.example"}, false, true, true)
		if a == "" || b == "" || a == b {
			t.Fatal("logical provider child lost its actual no-resolve option")
		}
	})
}
