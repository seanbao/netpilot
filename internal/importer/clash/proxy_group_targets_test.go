package clash

import (
	"errors"
	"strings"
	"testing"
)

func TestValidateProxyGroupTargetsFollowsExplicitMihomoMembership(t *testing.T) {
	const source = `proxies:
  - {name: 23, type: socks5, server: localhost, port: 1080}
proxy-providers:
  feed: {type: http, url: 'https://example.org/feed'}
proxy-groups:
  - {name: entry, type: select, proxies: [23, forward], empty-fallback: REJECT}
  - {name: forward, type: select, use: [feed]}
  - {name: auto, type: select, include-all-providers: true, use: [old-provider]}
rules: ['MATCH,GLOBAL']
`
	for _, test := range []struct{ old, replacement, field string }{
		{},
		{"[23, forward]", "[23, GLOBAL]", "proxy-groups[0].proxies[1]"},
		{"[23, forward]", "[23, Forward]", "proxy-groups[0].proxies[1]"},
		{"empty-fallback: REJECT", "empty-fallback: forward", "proxy-groups[0].empty-fallback"},
		{"use: [feed]", "use: [entry]", "proxy-groups[1].use[0]"},
		{"include-all-providers: true", "include-all-providers: false", "proxy-groups[2].use[0]"},
	} {
		cfg, err := Parse([]byte(strings.Replace(source, test.old, test.replacement, 1)))
		if err != nil {
			t.Fatal(err)
		}
		err = cfg.ValidateProxyGroupTargets()
		if test.field == "" {
			if err != nil {
				t.Fatal(err)
			}
			continue
		}
		var groupErr *ProxyGroupConfigError
		if !errors.As(err, &groupErr) || groupErr.FieldLocation() != test.field {
			t.Errorf("expected location %s, got %v", test.field, err)
		}
	}
}

func TestValidateProxyGroupTargetsReportsMalformedFields(t *testing.T) {
	for _, test := range []struct {
		name, yaml, field, message string
	}{
		{name: "omitted", yaml: "rules: ['MATCH,DIRECT']"},
		{name: "empty list", yaml: "proxy-groups: []"},
		{"not a list", "proxy-groups: {}", "proxy-groups", "must be a list of proxy groups"},
		{"not a group", "proxy-groups: [select]", "proxy-groups[0]", "must be a mapping"},
		{"invalid options", "proxy-groups: [{name: entry, include-all: {private-node: true}}]", "proxy-groups[0]", "has invalid proxy group options"},
	} {
		t.Run(test.name, func(t *testing.T) {
			cfg, err := Parse([]byte(test.yaml))
			if err != nil {
				t.Fatal(err)
			}
			err = cfg.ValidateProxyGroupTargets()
			if test.field == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			var fieldError *ProxyGroupConfigError
			if !errors.As(err, &fieldError) || fieldError.FieldLocation() != test.field ||
				err.Error() != test.field+" "+test.message {
				t.Fatalf("expected field %q and message %q, got %v", test.field, test.message, err)
			}
		})
	}
}
