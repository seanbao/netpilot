package mihomo

import (
	"reflect"
	"testing"

	"github.com/seanbao/netpilot/internal/importer/clash"
	"github.com/seanbao/netpilot/internal/model"
)

func TestNoScopeGrantCompilerPreservesOriginalRulesAndRetainedCandidateRecords(t *testing.T) {
	profile, cfg, err := clash.ImportProfile("native-authority.yaml", []byte(`mode: rule
proxies:
  - name: test-node
    type: ss
    server: example.invalid
    port: 8388
    cipher: aes-128-gcm
    password: fixture-only
proxy-groups:
  - name: AUTO
    type: select
    proxies: [test-node, DIRECT]
rules:
  - DOMAIN,direct.example,DIRECT
  - DOMAIN,node.example,test-node
  - MATCH,AUTO
`))
	if err != nil {
		t.Fatal(err)
	}
	before := copyMap(cfg.Raw)
	candidates := []model.RuleOverlay{
		{ID: "legacy-direct", ProfileID: profile.ID, Enabled: true, Kind: "DOMAIN", Value: "direct.example", CandidatePaths: []model.PathRef{{Type: "proxy_group", Name: "AUTO"}, {Type: "direct"}}},
		{ID: "legacy-match", ProfileID: profile.ID, Enabled: true, Kind: "MATCH", CandidatePaths: []model.PathRef{{Type: "direct"}, {Type: "proxy_group", Name: "AUTO"}}},
	}
	for _, withFixed := range []bool{false, true} {
		overlays := append([]model.RuleOverlay(nil), candidates...)
		if withFixed {
			overlays = append(overlays, model.RuleOverlay{ID: "explicit-fixed", ProfileID: profile.ID, Enabled: true, Kind: "DOMAIN", Value: "manual.example", FixedPath: &model.PathRef{Type: "proxy_group", Name: "AUTO"}})
		}
		beforeOverlays := append([]model.RuleOverlay(nil), overlays...)
		result, err := CompileTunnel(profile, cfg, Options{SmartRouting: true, EvaluationUnixSeconds: 1_700_000_000,
			HostExecutionCapability: tunnelCapabilityForTest(), Runtime: RuntimeOptions{RuleOverlays: overlays,
				RuntimePolicy: &model.RuntimePolicy{ProfileID: profile.ID, Enabled: true, CandidatePaths: []model.PathRef{{Type: "direct"}, {Type: "proxy_group", Name: "AUTO"}}}}})
		if err != nil {
			t.Fatal(err)
		}
		compiled := decodeYAMLMap(t, result.ConfigYAML)
		wantRules := []any{"DOMAIN,direct.example,DIRECT", "DOMAIN,node.example,test-node", "MATCH,AUTO"}
		if len(result.RuntimeRulesApplied) != 0 {
			t.Fatalf("independent fixed instruction or ungranted candidate became a prepended native rule: %+v", result.RuntimeRulesApplied)
		}
		if !reflect.DeepEqual(wantRules, compiled["rules"]) || !reflect.DeepEqual(before, cfg.Raw) || !reflect.DeepEqual(beforeOverlays, overlays) {
			t.Fatal("native rules or retained source/candidate records changed")
		}
		for _, key := range []string{"proxies", "proxy-groups"} {
			if !reflect.DeepEqual(before[key], compiled[key]) {
				t.Fatalf("native %s was flattened or rewritten", key)
			}
		}
	}
}
