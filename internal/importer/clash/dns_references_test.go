package clash

import (
	"fmt"
	"slices"
	"testing"
)

func TestDNSReferencesAreAdvisoryAndPrivate(t *testing.T) {
	const prefix = "interface-name: mobile42\nproxies:\n- {name: relay, type: direct}\nproxy-groups:\n- {name: 'Team 蓝', type: select, proxies: [relay]}\nrules: ['MATCH,DIRECT']\ndns:\n"
	for _, tc := range []struct {
		value string
		warn  bool
	}{
		{"nameserver: ['https://dns.invalid/query?token=private#Old&h3=true']", true},
		{"nameserver: ['https://dns.invalid/query#h3=true&Team%20%E8%93%9D']", false},
		{"nameserver: ['1.1.1.1#mobile42','system','1.1.1.1#RULES','1.1.1.1#GLOBAL']", false},
		{"fallback: ['1.1.1.1#DIRECT','1.1.1.1#removed&relay&skip-cert-verify=false']", false},
		{"fallback: ['1.1.1.1#removed&']", false},
		{"default-nameserver: ['192.0.2.1#Other']", true},
		{"proxy-server-nameserver: ['tls://dns.invalid#team 蓝']", true},
		{"direct-nameserver: ['https://dns.invalid/query#device73']", true},
		{"nameserver-policy: {'+.private.invalid': 'https://resolver.invalid/#old'}", true},
		{"proxy-server-nameserver-policy: {test: ['1.1.1.1#relay','1.1.1.1#old']}", true},
		{"nameserver: ['1.1.1.1#Old', '1.1.1.1#Old', '1.1.1.1#Old2']", true},
		{"fake-ip-filter: ['1.1.1.1#Old']", false},
		{"nameserver: ['1.1.1.1#h3=true&ecs=foo', '1.1.1.1#relay']", false},
	} {
		p, cfg, err := ImportProfile("local", []byte(fmt.Sprintf("%s  %s\n", prefix, tc.value)))
		if err != nil {
			t.Fatalf("import failed %s: %v", tc.value, err)
		}
		if err = cfg.ValidateRuleTargets(); err != nil {
			t.Fatal(err)
		}
		var want []string
		if tc.warn {
			want = []string{"dns-outbound-reference"}
		}
		if !slices.Equal(p.Warnings, want) {
			t.Errorf("case %s warnings = %q, want %q", tc.value, p.Warnings, want)
		}
	}
}
