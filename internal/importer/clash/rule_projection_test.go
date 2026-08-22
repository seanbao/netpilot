package clash

import (
	"fmt"
	"strings"
	"testing"

	"github.com/seanbao/netpilot/internal/model"
)

func TestImportProfilePreservesCommaBearingRulePayloads(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		raw     string
		kind    string
		payload string
		policy  string
	}{
		{"and", "AND,((DOMAIN,example.com),(NETWORK,TCP)),Proxy", "AND", "((DOMAIN,example.com),(NETWORK,TCP))", "Proxy"},
		{"nested or", "OR,((DOMAIN,example.com),(AND,((NETWORK,TCP),(DST-PORT,443)))),Proxy", "OR", "((DOMAIN,example.com),(AND,((NETWORK,TCP),(DST-PORT,443))))", "Proxy"},
		{"not", "NOT,(DOMAIN,example.com),DIRECT", "NOT", "(DOMAIN,example.com)", "DIRECT"},
		{"sub-rule", "SUB-RULE,(AND,((NETWORK,TCP),(DST-PORT,443))),business", "SUB-RULE", "(AND,((NETWORK,TCP),(DST-PORT,443)))", "business"},
		{"domain regex", `DOMAIN-REGEX,^api[0-9]{1,3}\.example$,Proxy`, "DOMAIN-REGEX", `^api[0-9]{1,3}\.example$`, "Proxy"},
		{"escaped regex parenthesis", `DOMAIN-REGEX,^\(api{1,3}\.example$,Proxy`, "DOMAIN-REGEX", `^\(api{1,3}\.example$`, "Proxy"},
		{"regex literal whitespace", "DOMAIN-REGEX,^api,\tservice$,Proxy", "DOMAIN-REGEX", "^api,\tservice$", "Proxy"},
		{"process name regex", `PROCESS-NAME-REGEX,^(browser|agent){1,2}$,Proxy`, "PROCESS-NAME-REGEX", `^(browser|agent){1,2}$`, "Proxy"},
		{"process path regex", `PROCESS-PATH-REGEX,^/apps/(browser|agent){1,2}$,Proxy`, "PROCESS-PATH-REGEX", `^/apps/(browser|agent){1,2}$`, "Proxy"},
		{"ordinary rule params", "IP-CIDR,192.0.2.0/24,Proxy,no-resolve", "IP-CIDR", "192.0.2.0/24", "Proxy"},
		{"source rule params", "IP-CIDR,192.0.2.0/24,DIRECT,src,no-resolve", "IP-CIDR", "192.0.2.0/24", "DIRECT"},
		{"match", "MATCH,Proxy", "MATCH", "", "Proxy"},
		{"case and whitespace", " and , ((DOMAIN,example.com),(NETWORK,TCP)) , Proxy ", "and", "((DOMAIN,example.com),(NETWORK,TCP))", "Proxy"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			// A quoted YAML scalar must retain the same routing fields after
			// YAML unescaping, including regex escapes and internal commas.
			profile, _, err := ImportProfile("rules.yaml", []byte(fmt.Sprintf("rules:\n  - %q\n", test.raw)))
			if err != nil {
				t.Fatal(err)
			}
			if len(profile.Rules) != 1 {
				t.Fatalf("rules = %#v", profile.Rules)
			}
			got := profile.Rules[0]
			if got.Raw != test.raw || got.Kind != test.kind || got.Target != test.payload || got.Policy != test.policy {
				t.Fatalf("imported rule = %#v; want raw %q, kind %q, payload %q, policy %q", got, test.raw, test.kind, test.payload, test.policy)
			}
		})
	}
}

func TestLegacyRuleProjectionRepairsOnlyRecognizedRawFields(t *testing.T) {
	for _, raw := range []string{"AND,((DOMAIN,a.example),(NETWORK,TCP)),Proxy", `DOMAIN-REGEX,^a{1,3}\.example$,Proxy`, "SUB-RULE,(NETWORK,TCP),business", "MATCH,Proxy"} {
		parts := strings.Split(raw, ",")
		legacy := model.RouteRule{Raw: raw, Kind: strings.TrimSpace(parts[0]), Target: strings.TrimSpace(parts[1])}
		if len(parts) > 2 {
			legacy.Policy = strings.TrimSpace(parts[2])
		}
		want := ruleFromAny(raw)
		if got, known := ReprojectLegacyRule(legacy); !known || got != want {
			t.Fatal("known legacy projection did not recover unchanged raw semantics", legacy, got, known)
		}
		if got, known := ReprojectLegacyRule(want); !known || got != want {
			t.Fatal("current projection changed", got, known)
		}
		for _, unknown := range []model.RouteRule{
			{Raw: raw, Kind: legacy.Kind, Target: legacy.Target, Policy: "unrelated-outlet"},
			{Raw: raw, Kind: "different-kind", Target: legacy.Target, Policy: legacy.Policy},
			{Raw: raw, Kind: legacy.Kind, Target: "different-payload", Policy: legacy.Policy},
			{Kind: legacy.Kind, Target: legacy.Target, Policy: legacy.Policy},
			{Raw: strings.Repeat("x", maxScalarBytes+1), Kind: legacy.Kind, Policy: "Proxy"},
			{Raw: raw + "\xff", Kind: legacy.Kind, Policy: "Proxy"},
		} {
			if got, known := ReprojectLegacyRule(unknown); known || got != unknown {
				t.Fatal("unknown/conflicting record was repaired or acquired source knowledge", unknown, got, known)
			}
		}
	}
}
