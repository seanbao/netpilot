package clash

import (
	"errors"
	"strings"
	"testing"
)

func TestValidateRuleTargetsUsesMihomoRuleAndOutboundNamespaces(t *testing.T) {
	source := `proxies:
  - {name: 'token=private-node', type: socks5, server: localhost, port: 1080}
  - {name: 23, type: socks5, server: localhost, port: 1080}
proxy-providers:
  feed: {type: http, url: 'https://example.org/feed'}
proxy-groups:
  - {name: Group, type: select, use: [feed]}
rule-providers:
  domains: {type: inline, behavior: domain, payload: ['example.org']}
rules:
  - 'match, token=private-node'
  - 'MATCH,23'
  - 'RULE-SET,domains,Group'
  - 'IP-CIDR,192.0.2.0/24,DIRECT,no-resolve'
  - 'AND,((DOMAIN,example.org),(DST-PORT,443)),REJECT'
  - 'DOMAIN-REGEX,x{1,2}.example,REJECT-DROP'
  - 'SUB-RULE,(NETWORK,TCP),z-last'
  - 'MATCH,COMPATIBLE'
  - 'MATCH,PASS'
  - 'MATCH,PASS-RULE'
  - 'MATCH,GLOBAL'
sub-rules:
  z-last: ['SUB-RULE,(NETWORK,TCP),a-first']
  a-first: ['MATCH,Group']
`
	for _, tc := range []struct{ old, replacement, location string }{
		{},
		{"'MATCH,23'", "'MATCH,feed'", "rules[1]"},
		{"'MATCH,23'", "'MATCH,group'", "rules[1]"},
		{"'MATCH,23'", "\"MATCH,23\\t\"", "rules[1]"},
		{"TCP),z-last'", "TCP),Group'", "rules[6]"},
		{"TCP),a-first'", "TCP),missing'", "sub-rules[0].rules[0]"},
		{"['MATCH,Group']", "['MATCH,Group','MATCH,token=private-error']", "sub-rules[1].rules[1]"},
	} {
		cfg, err := Parse([]byte(strings.Replace(source, tc.old, tc.replacement, 1)))
		if err != nil {
			t.Fatal(err)
		}
		err = cfg.ValidateRuleTargets()
		if tc.location == "" {
			if err != nil {
				t.Fatal(err)
			}
			continue
		}
		var invalid *RuleTargetError
		if !errors.As(err, &invalid) || invalid.FieldLocation() != tc.location || strings.Contains(err.Error(), "private") {
			t.Fatalf("invalid reference at %s: %v", tc.location, err)
		}
	}
}

func TestValidateRuleTargetsReportsMalformedTables(t *testing.T) {
	for _, test := range []struct{ name, yaml, message string }{
		{"rules mapping", "rules: {private-rule: DIRECT}", "rules must be a list"},
		{"missing outbound", "rules: ['DOMAIN,private.example']", "rules[0] requires an existing outbound or sub-rule"},
		{"sub-rule list", "sub-rules: ['MATCH,DIRECT']", "sub-rules must be a mapping of rule lists"},
		{"sub-rule mapping value", "sub-rules: {private-table: {rules: ['MATCH,DIRECT']}}", "sub-rules must contain named lists of rules"},
	} {
		t.Run(test.name, func(t *testing.T) {
			cfg, err := Parse([]byte(test.yaml))
			if err != nil {
				t.Fatal(err)
			}
			if err := cfg.ValidateRuleTargets(); err == nil || err.Error() != test.message {
				t.Fatalf("expected %q, got %v", test.message, err)
			}
		})
	}
}
