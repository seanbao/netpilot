package mihomo

import (
	"reflect"
	"testing"

	"github.com/seanbao/netpilot/internal/importer/clash"
	"github.com/seanbao/netpilot/internal/model"
)

func TestExplicitFixedOperationsNeverPrependOriginalNativeRules(t *testing.T) {
	for _, sourceRules := range []string{
		"  - DOMAIN,blocked.example,REJECT\n  - MATCH,DIRECT\n",
		"  - DOMAIN,allowed.example,AUTO\n  - DOMAIN-SUFFIX,example,REJECT\n  - MATCH,DIRECT\n",
		"  - IP-CIDR,10.0.0.0/8,DIRECT,no-resolve\n  - IP-CIDR6,fc00::/7,DIRECT,no-resolve\n  - MATCH,AUTO\n",
	} {
		content := "proxies:\n  - name: node\n    type: socks5\n    server: 127.0.0.1\n    port: 1080\nproxy-groups:\n  - name: AUTO\n    type: select\n    proxies: [node, DIRECT]\nrules:\n" + sourceRules
		profile, cfg, err := clash.ImportProfile("original.yaml", []byte(content))
		if err != nil {
			t.Fatal(err)
		}
		before := copyMap(cfg.Raw)
		fixed := []model.RuleOverlay{
			{ID: "reject-overlap", Enabled: true, Kind: "DOMAIN", Value: "blocked.example", FixedPath: &model.PathRef{Type: "direct"}},
			{ID: "local-overlap", Enabled: true, Kind: "MATCH", FixedPath: &model.PathRef{Type: "proxy_group", Name: "AUTO"}},
		}
		result, err := CompileTunnel(profile, cfg, Options{SmartRouting: true, EvaluationUnixSeconds: 1_700_000_000,
			HostExecutionCapability: tunnelCapabilityForTest(), Runtime: RuntimeOptions{RuleOverlays: fixed}})
		if err != nil {
			t.Fatal(err)
		}
		compiled := decodeYAMLMap(t, result.ConfigYAML)
		if !reflect.DeepEqual(compiled["rules"], before["rules"]) || !reflect.DeepEqual(cfg.Raw, before) || len(result.RuntimeRulesApplied) != 0 || len(fixed) != 2 || fixed[0].FixedPath == nil {
			t.Fatalf("fixed instruction altered original first-match source: %#v", compiled["rules"])
		}
	}
}
