package clash

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"
)

func TestImportUTF8BOMPreservesExactContentIdentity(t *testing.T) {
	yaml := []byte("proxies: []\nrules: ['MATCH,DIRECT']\n")
	content := append([]byte("\xef\xbb\xbf"), yaml...)
	original := bytes.Clone(content)
	profile, cfg, err := ImportProfile("subscription", content)
	if err != nil || len(cfg.Rules) != 1 || !bytes.Equal(content, original) ||
		profile.ConfigHash != shortHash(original) || profile.ConfigHash == shortHash(yaml) {
		t.Fatalf("BOM import lost content or identity: %v", err)
	}
}

func TestParseSubscriptionFormats(t *testing.T) {
	uris := "ss://secret@fixture.test:443\ncustom://fixture.test/secret\n"
	encoded := base64.StdEncoding.EncodeToString([]byte(uris))
	for _, tc := range []struct{ content, diagnostic string }{
		{"  <!DoCtYpE HtMl>\n<html>secret</html>", "document looks like an HTML page instead of Mihomo YAML"},
		{"<HTML>secret: [", "document looks like an HTML page instead of Mihomo YAML"},
		{"<?xml version='1.0'?>", "document looks like an HTML page instead of Mihomo YAML"},
		{encoded[:12] + "\r\n" + encoded[12:], "document looks like a base64 proxy list instead of Mihomo YAML"},
		{base64.StdEncoding.EncodeToString([]byte(strings.Repeat(uris, 1100))), "document looks like a base64 proxy list instead of Mihomo YAML"},
		{"'" + base64.RawURLEncoding.EncodeToString([]byte("vless://secret@fixture.test")) + "'", "document looks like a base64 proxy list instead of Mihomo YAML"},
		{base64.StdEncoding.EncodeToString([]byte("anytls://secret@fixture.test")), "document looks like a base64 proxy list instead of Mihomo YAML"},
		{base64.StdEncoding.EncodeToString([]byte("ordinary words")), "document root must be a mapping"},
		{encoded + "!", "document root must be a mapping"},
		{encoded + "\n---\nproxies: []", "multiple documents are not supported"},
		{"\xef\xbb\xbf", "empty document"},
	} {
		if _, err := Parse([]byte(tc.content)); err == nil || err.Error() != "parse clash yaml: "+tc.diagnostic {
			t.Errorf("expected fixed diagnosis %q, got %v", tc.diagnostic, err)
		}
	}
}

func TestNodeProjectionUsesDecodedOutboundName(t *testing.T) {
	for _, tc := range []struct{ field, name string }{{"Name: Office", "Office"}, {"name: 101", "101"}} {
		source := "proxies: [{" + tc.field + ", type: direct}]\nrules: ['MATCH," + tc.name + "']\n"
		profile, cfg, err := ImportProfile("nodes.yaml", []byte(source))
		if err != nil {
			t.Fatal(err)
		}
		if err := cfg.ValidateRuleTargets(); err != nil {
			t.Fatal(err)
		}
		canonical := nodeFromProxy("nodes.yaml", map[string]any{"name": tc.name, "type": "direct"})
		if len(profile.Nodes) != 1 || profile.Nodes[0].DisplayName != tc.name || profile.Nodes[0].ID != canonical.ID {
			t.Fatalf("%s projected to %+v", tc.field, profile.Nodes)
		}
	}
}

func TestProviderOnlyProfileWarning(t *testing.T) {
	for _, tc := range []struct {
		providers   string
		wantWarning bool
	}{
		{"{feed: {type: inline, payload: []}}", false},
		{"{}", true},
	} {
		content := "proxies: []\nproxy-providers: " + tc.providers + "\nrules: ['MATCH,DIRECT']\n"
		profile, _, err := ImportProfile("providers.yaml", []byte(content))
		if err != nil {
			t.Fatal(err)
		}
		if slices.Contains(profile.Warnings, "no proxies found") != tc.wantWarning {
			t.Fatalf("providers %s: warnings %v", tc.providers, profile.Warnings)
		}
	}
}

func TestParseRejectsInvalidDocuments(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		content string
	}{
		{name: "empty", content: ""},
		{name: "only comments", content: "# no document\n"},
		{name: "malformed yaml", content: "proxies: ["},
		{name: "sequence root", content: "- proxy"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if cfg, err := Parse([]byte(tt.content)); err == nil {
				t.Fatalf("Parse() = %#v, nil error; want rejection", cfg)
			}
		})
	}
}

func TestProfileImportPreservesMinimalProfilesAndExtensions(t *testing.T) {
	for _, source := range []string{
		"{}",
		"rules: ['MATCH,DIRECT']",
		"dns: {enable: true}\nmsg: custom metadata",
		"proxy-providers: {edge: {type: http}}\nstatus: active",
		"format: {custom: true}\nproxies: []",
	} {
		if _, _, err := ImportProfile("source", []byte(source)); err != nil {
			t.Fatalf("valid profile rejected: %v", err)
		}
	}
}

func TestParseExtractsOnlyWellTypedSections(t *testing.T) {
	t.Parallel()

	content := []byte(`
proxies:
  - name: valid-node
    type: ss
  - ignored-scalar
proxy-groups:
  - name: valid-group
    type: select
  - 42
rule-providers:
  valid-provider:
    type: http
  ignored-provider: invalid
rules:
  - DOMAIN,example.invalid,DIRECT
  - 17
`)

	cfg, err := Parse(content)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if got, want := len(cfg.Proxies), 1; got != want {
		t.Fatalf("len(Proxies) = %d, want %d", got, want)
	}
	if got, want := len(cfg.ProxyGroups), 1; got != want {
		t.Fatalf("len(ProxyGroups) = %d, want %d", got, want)
	}
	if got, want := len(cfg.RuleProviders), 1; got != want {
		t.Fatalf("len(RuleProviders) = %d, want %d", got, want)
	}
	if got, want := len(cfg.Rules), 2; got != want {
		t.Fatalf("len(Rules) = %d, want %d", got, want)
	}
	if cfg.Raw["proxies"] == nil {
		t.Fatal("Raw does not retain the parsed document")
	}
}

func TestImportProfileBuildsStableSanitizedModel(t *testing.T) {
	t.Parallel()

	content := []byte(`
proxies:
  - name: node password=do-not-display
    type: ss
    server: proxy.example.invalid
    port: 8388
    password: execution-secret
proxy-groups:
  - name: SELECT
    type: select
    proxies: [node password=do-not-display, DIRECT]
rules:
  - DOMAIN-SUFFIX, example.invalid , SELECT
`)

	first, cfg, err := ImportProfile("fixture.yaml", content)
	if err != nil {
		t.Fatalf("ImportProfile() error = %v", err)
	}
	second, _, err := ImportProfile("fixture.yaml", content)
	if err != nil {
		t.Fatalf("second ImportProfile() error = %v", err)
	}

	wantHash := shortHash(content)
	if first.ID != "profile_"+wantHash || first.ConfigHash != wantHash {
		t.Fatalf("profile identity = (%q, %q), want deterministic hash %q", first.ID, first.ConfigHash, wantHash)
	}
	if first.ID != second.ID || first.ConfigHash != second.ConfigHash {
		t.Fatalf("re-import changed stable identity: first=%#v second=%#v", first, second)
	}
	if first.SourceName != "fixture.yaml" || first.SourceType != "mihomo_yaml" || first.Engine != "mihomo" {
		t.Fatalf("profile source metadata = %#v", first)
	}
	if first.ImportedAt <= 0 {
		t.Fatalf("ImportedAt = %d, want positive Unix timestamp", first.ImportedAt)
	}
	if len(first.Warnings) != 0 {
		t.Fatalf("Warnings = %#v, want none", first.Warnings)
	}
	if got, want := len(first.Nodes), 1; got != want {
		t.Fatalf("len(Nodes) = %d, want %d", got, want)
	}
	node := first.Nodes[0]
	if strings.Contains(node.DisplayName, "do-not-display") || node.DisplayName != "node password=<redacted>" {
		t.Fatalf("DisplayName = %q, want redacted display value", node.DisplayName)
	}
	if node.Source != "fixture.yaml" || node.Engine != "mihomo" || node.Type != "ss" {
		t.Fatalf("node metadata = %#v", node)
	}
	if node.EndpointHash == "" || strings.Contains(node.EndpointHash, "proxy.example.invalid") {
		t.Fatalf("EndpointHash = %q, want opaque non-empty hash", node.EndpointHash)
	}
	if !reflect.DeepEqual(node.Attributes, map[string]string{"type": "ss"}) {
		t.Fatalf("Attributes = %#v", node.Attributes)
	}
	if got, want := first.ProxyGroups, []struct {
		name string
	}{{name: "SELECT"}}; len(got) != len(want) || got[0].Name != want[0].name || got[0].Type != "select" {
		t.Fatalf("ProxyGroups = %#v", got)
	}
	if got, want := first.Rules, 1; len(got) != want {
		t.Fatalf("len(Rules) = %d, want %d", len(got), want)
	}
	if rule := first.Rules[0]; rule.Kind != "DOMAIN-SUFFIX" || rule.Target != "example.invalid" || rule.Policy != "SELECT" {
		t.Fatalf("rule = %#v, want parsed kind/target/policy", rule)
	}
	if got := cfg.Proxies[0]["password"]; got != "execution-secret" {
		t.Fatalf("executable config password = %#v, want source value retained", got)
	}
}

func TestImportProfileReportsMissingCoreSections(t *testing.T) {
	t.Parallel()

	profile, _, err := ImportProfile("empty.yaml", []byte("{}\n"))
	if err != nil {
		t.Fatalf("ImportProfile() error = %v", err)
	}
	want := []string{"no proxies found", "no proxy-groups found", "no rules found"}
	if !reflect.DeepEqual(profile.Warnings, want) {
		t.Fatalf("Warnings = %#v, want %#v", profile.Warnings, want)
	}
	if profile.Nodes == nil {
		t.Fatal("Nodes = nil, want an initialized empty collection")
	}
}

func TestImportProfileWarnsWithoutLeakingOwnerRulePayload(t *testing.T) {
	t.Parallel()

	content := []byte(`
proxies:
  - name: direct
    type: direct
proxy-groups:
  - name: select
    type: select
    proxies: [direct]
rules:
  - AND,((DOMAIN,example.com),(PROCESS-NAME,private.browser)),select
`)
	profile, cfg, err := ImportProfile("owner-rule.yaml", content)
	if err != nil {
		t.Fatalf("ImportProfile() error = %v", err)
	}
	if got, want := profile.Warnings, []string{
		ownerRuleCapabilityWarning,
		"owner-rule-locations-v1:1|PROCESS-NAME@rules[0].and[1]@0",
	}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Warnings = %#v, want %#v", got, want)
	}
	if strings.Contains(strings.Join(profile.Warnings, "\n"), "private.browser") {
		t.Fatalf("owner-rule warning leaked the rule payload: %#v", profile.Warnings)
	}
	requirements := OwnerRuleRequirements(cfg)
	if got, want := len(requirements), 1; got != want {
		t.Fatalf("owner-rule requirements = %#v, want %d item", requirements, want)
	}
	if requirements[0].Kind != "PROCESS-NAME" ||
		requirements[0].Location != "rules[0].and[1]" ||
		requirements[0].Unverified {
		t.Fatalf("owner-rule requirement = %#v", requirements[0])
	}
}

func TestImportProfileWarnsForUnauditableClassicalProviderWithoutClaimingContents(t *testing.T) {
	t.Parallel()

	content := []byte(`
proxies:
  - name: direct
    type: direct
proxy-groups:
  - name: select
    type: select
    proxies: [direct]
rules:
  - RULE-SET,private-provider,select
rule-providers:
  private-provider:
    type: http
    behavior: classical
    url: https://private.example.invalid/rules.yaml
`)
	profile, _, err := ImportProfile("classical-provider.yaml", content)
	if err != nil {
		t.Fatalf("ImportProfile() error = %v", err)
	}
	if got, want := profile.Warnings, []string{
		ownerRuleCapabilityWarning,
		"owner-rule-locations-v1:1|CLASSICAL-RULE-SET@rule-providers[referenced]@0",
	}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Warnings = %#v, want %#v", got, want)
	}
	joined := strings.Join(profile.Warnings, "\n")
	for _, secret := range []string{"private-provider", "private.example.invalid"} {
		if strings.Contains(joined, secret) {
			t.Fatalf("owner-rule warning leaked %q: %#v", secret, profile.Warnings)
		}
	}
}

func TestOwnerRuleRequirementsFollowOnlyReachableSubRulesAndProviders(t *testing.T) {
	t.Parallel()

	cfg, err := Parse([]byte(`
rules:
  - SUB-RULE,(NETWORK,TCP),used
  - RULE-SET,remote-used,DIRECT
  - RULE-SET,inline-used,DIRECT
sub-rules:
  used:
    - OR,((DOMAIN,example.com),(UID,1000)),DIRECT
  unused:
    - PROCESS-PATH,/private/unused,DIRECT
rule-providers:
  remote-used:
    type: http
    behavior: classical
    url: https://example.invalid/rules.yaml
  inline-used:
    type: inline
    behavior: classical
    payload:
      - PROCESS-NAME-WILDCARD,private.*
  remote-unused:
    type: file
    behavior: classical
    path: private.yaml
`))
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	requirements := OwnerRuleRequirements(cfg)
	if got, want := len(requirements), 3; got != want {
		t.Fatalf("owner-rule requirements = %#v, want %d items", requirements, want)
	}
	kinds := make([]string, 0, len(requirements))
	for _, requirement := range requirements {
		kinds = append(kinds, requirement.Kind)
		if strings.Contains(requirement.Location, "unused") {
			t.Fatalf("unreachable rule became a requirement: %#v", requirement)
		}
		wantReference := map[string]int{"UID": 0, "CLASSICAL-RULE-SET": 1, "PROCESS-NAME-WILDCARD": 2}
		if requirement.RootRuleIndex != wantReference[requirement.Kind] {
			t.Fatalf("root reference = %d for %q, want %d", requirement.RootRuleIndex,
				requirement.Kind, wantReference[requirement.Kind])
		}
	}
	sort.Strings(kinds)
	if want := []string{"CLASSICAL-RULE-SET", "PROCESS-NAME-WILDCARD", "UID"}; !reflect.DeepEqual(kinds, want) {
		t.Fatalf("owner-rule kinds = %#v, want %#v", kinds, want)
	}
}

func TestOwnerRuleLocationsWarningReportsMoreFindingsThanFit(t *testing.T) {
	t.Parallel()

	requirements := make([]OwnerRuleRequirement, 8)
	for index := range requirements {
		requirements[index] = OwnerRuleRequirement{
			Kind: "UID", Location: fmt.Sprintf("rules[%d]", index), RootRuleIndex: index,
		}
	}
	got := ownerRuleLocationsWarning(requirements)
	const want = "owner-rule-locations-v1:8|UID@rules[0]@0,UID@rules[1]@1,UID@rules[2]@2,UID@rules[3]@3,UID@rules[4]@4,UID@rules[5]@5"
	if got != want {
		t.Fatalf("owner rule detail = %q, want %q", got, want)
	}
}

func TestOwnerRuleRequirementsIncludeSubRuleCondition(t *testing.T) {
	t.Parallel()

	cfg, err := Parse([]byte(`
rules:
  - SUB-RULE,(AND,((NETWORK,TCP),(PROCESS-NAME,private.browser))),used
sub-rules:
  used:
    - MATCH,DIRECT
`))
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	requirements := OwnerRuleRequirements(cfg)
	if got, want := len(requirements), 1; got != want {
		t.Fatalf("owner-rule requirements = %#v, want %d item", requirements, want)
	}
	if requirement := requirements[0]; requirement.Kind != "PROCESS-NAME" ||
		requirement.Location != "rules[0].condition.and[1]" ||
		requirement.Unverified {
		t.Fatalf("owner-rule requirement = %#v", requirement)
	}
}

func TestOwnerRuleRequirementsFollowInlineProviderChainsToFixedPoint(t *testing.T) {
	t.Parallel()

	cfg, err := Parse([]byte(`
rules:
  - RULE-SET,inline-a,DIRECT
rule-providers:
  inline-a:
    type: inline
    behavior: classical
    payload:
      - AND,((DOMAIN,example.com),(RULE-SET,inline-b))
      - AND,((NETWORK,TCP),(RULE-SET,inline-b))
  inline-b:
    type: inline
    behavior: classical
    payload:
      - AND,((PROCESS-NAME,private.browser),(RULE-SET,inline-a))
`))
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	requirements := OwnerRuleRequirements(cfg)
	if got, want := len(requirements), 1; got != want {
		t.Fatalf("owner-rule requirements = %#v, want %d item", requirements, want)
	}
	if requirement := requirements[0]; requirement.Kind != "PROCESS-NAME" ||
		requirement.Location != "rule-providers[referenced].payload[0].and[0]" ||
		requirement.Unverified {
		t.Fatalf("owner-rule requirement = %#v", requirement)
	}
}

func TestOwnerRuleScannerFailsSafeForMalformedAndDuplicateReferences(t *testing.T) {
	t.Parallel()

	if got := OwnerRuleRequirements(nil); got != nil {
		t.Fatalf("OwnerRuleRequirements(nil) = %#v, want nil", got)
	}

	cfg := &Config{
		Rules: []any{
			"",
			"AND,DIRECT",
			"SUB-RULE,broken",
			"RULE-SET,missing,DIRECT",
			"RULE-SET,domain-only,DIRECT",
			"RULE-SET,remote,DIRECT",
			"RULE-SET,remote,DIRECT",
		},
		RuleProviders: map[string]map[string]any{
			"domain-only": {
				"type":     "http",
				"behavior": "domain",
			},
			"remote": {
				"type":     "file",
				"behavior": "classical",
			},
		},
		Raw: map[string]any{},
	}
	requirements := OwnerRuleRequirements(cfg)
	if got, want := len(requirements), 1; got != want {
		t.Fatalf("owner-rule requirements = %#v, want %d item", requirements, want)
	}
	if requirement := requirements[0]; requirement.Kind != "CLASSICAL-RULE-SET" ||
		requirement.Location != "rule-providers[referenced]" ||
		!requirement.Unverified {
		t.Fatalf("owner-rule requirement = %#v", requirement)
	}

	if got := directLogicChildren(""); got != nil {
		t.Fatalf("directLogicChildren(empty) = %#v, want nil", got)
	}
	if got := directLogicChildren(")"); len(got) != 0 {
		t.Fatalf("directLogicChildren(unbalanced close) = %#v, want empty", got)
	}
	if got := matchingClose("not-open", 0); got != -1 {
		t.Fatalf("matchingClose(invalid open) = %d, want -1", got)
	}
	if got := matchingClose("(", 0); got != -1 {
		t.Fatalf("matchingClose(unclosed) = %d, want -1", got)
	}

	scanner := ownerRuleScanner{deduplicated: make(map[string]struct{})}
	requirement := OwnerRuleRequirement{
		Kind:       "CLASSICAL-RULE-SET",
		Location:   "rule-providers[referenced]",
		Unverified: true,
	}
	scanner.add(requirement)
	scanner.add(requirement)
	if got, want := len(scanner.requirements), 1; got != want {
		t.Fatalf("deduplicated requirements = %#v, want %d item", scanner.requirements, want)
	}
}

func TestDebugRedactedJSONDoesNotMutateOrLeakSource(t *testing.T) {
	t.Parallel()

	cfg := &Config{Raw: map[string]any{
		"password": "top-secret",
		"proxies": []any{map[string]any{
			"name":     "safe-name",
			"password": "nested-secret",
			"url":      "https://token.example.invalid",
		}},
	}}

	debug := DebugRedactedJSON(cfg)
	if !json.Valid([]byte(debug)) {
		t.Fatalf("DebugRedactedJSON() returned invalid JSON: %q", debug)
	}
	for _, secret := range []string{"top-secret", "nested-secret", "token.example.invalid"} {
		if strings.Contains(debug, secret) {
			t.Fatalf("debug JSON leaked %q: %s", secret, debug)
		}
	}
	if got := cfg.Raw["password"]; got != "top-secret" {
		t.Fatalf("DebugRedactedJSON mutated source password to %#v", got)
	}
	if got := DebugRedactedJSON(nil); got != "{}" {
		t.Fatalf("DebugRedactedJSON(nil) = %q, want {}", got)
	}
}

func FuzzImportProfile(f *testing.F) {
	seeds := []string{
		"{}\n",
		"proxies: []\nproxy-groups: []\nrules: []\n",
		"proxies:\n  - name: node\n    type: ss\n    server: 127.0.0.1\n    port: 8388\n",
		"proxies: [",
	}
	for _, seed := range seeds {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, content string) {
		profile, cfg, err := ImportProfile("fuzz.yaml", []byte(content))
		if err != nil {
			return
		}
		if profile == nil || cfg == nil || cfg.Raw == nil {
			t.Fatalf("successful import returned nil state: profile=%#v cfg=%#v", profile, cfg)
		}
		if len(profile.ConfigHash) != 16 || profile.ID != "profile_"+profile.ConfigHash {
			t.Fatalf("invalid stable identity: ID=%q ConfigHash=%q", profile.ID, profile.ConfigHash)
		}
		if len(profile.Nodes) != len(cfg.Proxies) {
			t.Fatalf("node count = %d, parsed proxies = %d", len(profile.Nodes), len(cfg.Proxies))
		}
		if debug := DebugRedactedJSON(cfg); !json.Valid([]byte(debug)) {
			t.Fatalf("debug JSON is invalid: %q", debug)
		}
	})
}
