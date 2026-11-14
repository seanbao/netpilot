package mihomo

import (
	"reflect"
	"testing"

	engineconfig "github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	P "github.com/metacubex/mihomo/constant/provider"
	ruleproviders "github.com/metacubex/mihomo/rules/provider"
	nativetunnel "github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/importer/clash"
)

type configuredRuleProviders struct {
	P.Tunnel
	rules map[string]P.RuleProvider
}

func (providers configuredRuleProviders) RuleProviders() map[string]P.RuleProvider {
	return providers.rules
}

func TestWeakGroupNamesReachNativeRuleTargets(t *testing.T) {
	source := []byte(`proxy-groups:
  - {name: 100, type: select, proxies: [DIRECT]}
  - {Name: Auto, type: select, proxies: ['100']}
rules: ['DOMAIN,group.example,100', 'MATCH,Auto']
`)
	profile, cfg, err := clash.ImportProfile("groups.yaml", source)
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.ValidateRuleTargets(); err != nil {
		t.Fatal(err)
	}
	if err := cfg.ValidateProxyGroupTargets(); err != nil {
		t.Fatal(err)
	}
	if profile.ProxyGroups[0].Name != "100" || profile.ProxyGroups[1].Name != "Auto" ||
		!reflect.DeepEqual(cfg.SelectorGroupMembers(), map[string][]string{"100": {"DIRECT"}, "Auto": {"100"}}) {
		t.Fatalf("group names disagree across projections: %v, %v", profile.ProxyGroups, cfg.SelectorGroupMembers())
	}
	before := copyMap(cfg.Raw)
	artifact, err := CompileTunnel(profile, cfg, Options{
		SmartRouting: true, EvaluationUnixSeconds: 1, HostExecutionCapability: tunnelCapabilityForTest(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(cfg.Raw, before) {
		t.Fatal("group name normalization modified the source")
	}
	native, err := engineconfig.Parse([]byte(artifact.ConfigYAML))
	if err != nil {
		t.Fatal(err)
	}
	if native.Proxies["100"] == nil || native.Proxies["Auto"] == nil ||
		len(native.Rules) != 2 || native.Rules[0].Adapter() != "100" || native.Rules[1].Adapter() != "Auto" {
		t.Fatal("native rules did not retain both group targets")
	}
}

func TestTunnelConfigPreservesNestedRuleSetAndDNSBehavior(t *testing.T) {
	source := []byte(`
mode: rule
dns:
  enable: true
  enhanced-mode: fake-ip
  nameserver: [system]
  fake-ip-filter: ['rule-set:office-domains']
  nameserver-policy:
    'rule-set:office-domains': [system]
rule-providers:
  office-domains:
    type: inline
    behavior: domain
    payload: ['+.office.example']
proxies:
  - {name: OfficeNode, type: direct}
proxy-groups:
  - {name: Office, type: select, proxies: [OfficeNode, DIRECT]}
  - {name: Nested, type: select, proxies: [Office, DIRECT]}
sub-rules:
  office:
    - RULE-SET,office-domains,Nested
    - MATCH,DIRECT
rules:
  - SUB-RULE,(DOMAIN-SUFFIX,example),office
  - MATCH,DIRECT
`)
	profile, cfg, err := clash.ImportProfile("nested-dns.yaml", source)
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.ValidateRuleTargets(); err != nil {
		t.Fatal(err)
	}
	artifact, err := CompileTunnel(profile, cfg, Options{
		EvaluationUnixSeconds:   1_700_000_000,
		HostExecutionCapability: tunnelCapabilityForTest(),
	})
	if err != nil {
		t.Fatal(err)
	}
	compiled := decodeYAMLMap(t, artifact.ConfigYAML)
	for _, key := range []string{"dns", "rule-providers", "proxies", "proxy-groups", "sub-rules", "rules"} {
		if !reflect.DeepEqual(cfg.Raw[key], compiled[key]) {
			t.Fatalf("compiled Android artifact changed %s", key)
		}
	}

	// Parse the actual compiled artifact without starting listeners or fetching
	// remote rule sets. The inline provider participates in both rule matching
	// and DNS matching.
	native, err := engineconfig.Parse([]byte(artifact.ConfigYAML))
	if err != nil {
		t.Fatalf("compiled profile was not accepted by the engine: %v", err)
	}
	// RuleSet resolves its provider by name at match time. Supply only the
	// providers parsed from this artifact in place of a live tunnel.
	ruleproviders.SetTunnel(configuredRuleProviders{Tunnel: nativetunnel.Tunnel, rules: native.RuleProviders})
	t.Cleanup(func() { ruleproviders.SetTunnel(nativetunnel.Tunnel) })
	if native.Proxies["Nested"] == nil || native.Proxies["Office"] == nil {
		t.Fatal("nested proxy group is missing")
	}
	if !native.DNS.Enable || native.DNS.EnhancedMode != C.DNSFakeIP ||
		len(native.DNS.NameServerPolicy) != 1 || native.DNS.FakeIPSkipper == nil ||
		len(native.DNS.NameServerPolicy[0].NameServers) != 1 ||
		native.DNS.NameServerPolicy[0].NameServers[0].Net != "system" {
		t.Fatal("DNS policy or fake-IP filter was not loaded")
	}
	for _, tc := range []struct {
		host string
		path string
		skip bool
	}{
		{host: "app.office.example", path: "Nested", skip: true},
		{host: "public.example", path: "DIRECT"},
	} {
		if native.DNS.NameServerPolicy[0].Matcher.MatchDomain(tc.host) != tc.skip ||
			native.DNS.FakeIPSkipper.ShouldSkipped(tc.host) != tc.skip {
			t.Fatalf("compiled DNS split disagrees for %s", tc.host)
		}
		var chosen string
		for _, rule := range native.Rules {
			if matches, adapter := rule.Match(&C.Metadata{Host: tc.host}, C.RuleMatchHelper{}); matches {
				chosen = adapter
				break
			}
		}
		if chosen != tc.path {
			t.Fatalf("compiled native rule for %s = %q, want %q", tc.host, chosen, tc.path)
		}
	}
}
