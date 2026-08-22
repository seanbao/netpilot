package mihomo

import (
	"strings"
	"testing"

	"github.com/seanbao/netpilot/internal/importer/clash"
	"gopkg.in/yaml.v3"
)

func TestLocalDefaultKeepsSourceAndIsolatesBackupNodes(t *testing.T) {
	source := "proxies:\n  - {name: daily, type: http, server: 127.0.0.1, port: 3128}\n  - {name: spare, type: http, server: 127.0.0.1, port: 3129}\n"
	for _, tc := range []struct {
		suffix string
		local  bool
	}{
		{"", true}, {"rules: []\n", true}, {"mode: Rule\n", true}, {"mode: RULE\n", true},
		{"mode: global\n", false}, {"mode: Direct\n", false},
		{"rules: [\"MATCH,daily\"]\n", false}, {"sub-rules: {extra: [\"MATCH,daily\"]}\n", false},
	} {
		p, cfg, err := clash.ImportProfile("sample.yaml", []byte(source+tc.suffix))
		if err != nil || cfg.LocalDirectDefault != tc.local {
			t.Fatalf("unexpected local plan for %q: %v", tc.suffix, err)
		}
		if !tc.local {
			continue
		}
		if _, changed := cfg.Raw["proxy-groups"]; changed || len(p.ProxyGroups) != 2 {
			t.Fatal("source changed or group missing")
		}
		result, err := Compile(p, cfg)
		if err != nil {
			t.Fatal(err)
		}
		var out struct {
			Rules  []string
			Groups []struct {
				Name    string
				Proxies []string
			} `yaml:"proxy-groups"`
		}
		if err = yaml.Unmarshal([]byte(result.ConfigYAML), &out); err != nil {
			t.Fatal(err)
		}
		if len(out.Rules) != 1 || out.Rules[0] != "MATCH,DIRECT" || len(out.Groups) != 2 {
			t.Fatal("unexpected plan", out)
		}
		for i, node := range []string{"daily", "spare"} {
			if len(out.Groups[i].Proxies) != 1 || out.Groups[i].Proxies[0] != node || !strings.Contains(out.Groups[i].Name, node) {
				t.Fatal("ambiguous backup", out.Groups)
			}
		}
	}
}
