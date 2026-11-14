package clash

import (
	"fmt"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestParseRejectsAdversarialDocumentsWithinBoundedWork(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		content     func() []byte
		wantMessage string
	}{
		{
			name: "duplicate key",
			content: func() []byte {
				return []byte("proxies: []\nproxies: []\n")
			},
			wantMessage: "duplicate key",
		},
		{
			name: "alias expansion",
			content: func() []byte {
				var document strings.Builder
				document.WriteString("defaults: &defaults\n")
				for index := 0; index < 1_000; index++ {
					fmt.Fprintf(&document, "  - value-%04d\n", index)
				}
				document.WriteString("uses:\n")
				for index := 0; index < 250; index++ {
					document.WriteString("  - *defaults\n")
				}
				return []byte(document.String())
			},
			wantMessage: "alias expansion exceeds",
		},
		{
			name: "deep nesting",
			content: func() []byte {
				var document strings.Builder
				for depth := 0; depth < maxDocumentDepth+2; depth++ {
					fmt.Fprintf(&document, "%sk%d:\n", strings.Repeat("  ", depth), depth)
				}
				document.WriteString(strings.Repeat("  ", maxDocumentDepth+2) + "terminal: true\n")
				return []byte(document.String())
			},
			wantMessage: "nesting exceeds depth",
		},
		{
			name: "too many sequence items",
			content: func() []byte {
				return []byte("proxies:\n" + strings.Repeat("  - {}\n", maxCollectionItems+1))
			},
			wantMessage: "sequence exceeds",
		},
		{
			name: "overlong scalar",
			content: func() []byte {
				return []byte("value: " + strings.Repeat("x", maxScalarBytes+1) + "\n")
			},
			wantMessage: "scalar exceeds",
		},
		{
			name: "invalid UTF-8",
			content: func() []byte {
				return []byte{'v', 'a', 'l', 'u', 'e', ':', ' ', 0xff, '\n'}
			},
			wantMessage: "not valid UTF-8",
		},
		{
			name: "oversized document",
			content: func() []byte {
				return []byte("value: " + strings.Repeat("x", maxDocumentBytes))
			},
			wantMessage: "document exceeds",
		},
		{
			name: "multiple documents",
			content: func() []byte {
				return []byte("{}\n---\n{}\n")
			},
			wantMessage: "multiple documents",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			if cfg, err := Parse(test.content()); err == nil || !strings.Contains(err.Error(), test.wantMessage) {
				t.Fatalf("Parse() = %#v, %v; want error containing %q", cfg, err, test.wantMessage)
			}
		})
	}
}

func TestParseAllowsBoundedAnchorReuse(t *testing.T) {
	t.Parallel()

	content := []byte(`
defaults: &proxy_defaults
  type: ss
  server: proxy.example.invalid
  port: 8388
  cipher: aes-128-gcm
proxies:
  - <<: *proxy_defaults
    name: node-one
proxy-groups: []
rules: []
`)
	cfg, err := Parse(content)
	if err != nil {
		t.Fatalf("Parse() bounded alias error = %v", err)
	}
	if len(cfg.Proxies) != 1 || cfg.Proxies[0]["server"] != "proxy.example.invalid" {
		t.Fatalf("bounded alias projection = %#v", cfg.Proxies)
	}
}

func TestImportRuleListBudgets(t *testing.T) {
	const profile = "proxies: [{name: local, type: direct}]\nproxy-groups: [{name: group, type: select, proxies: [local]}]\n"
	for _, table := range []string{"rules", "sub-rules.my_table"} {
		for _, count := range []int{5000, 8191, 8192, 8193} {
			t.Run(fmt.Sprintf("%s/%d", table, count), func(t *testing.T) {
				header, row := "rules:\n", "  - MATCH,DIRECT\n"
				if table != "rules" {
					header, row = "rules: ['SUB-RULE,(NETWORK,TCP),my_table']\nsub-rules:\n  my_table:\n", "    - MATCH,DIRECT\n"
				}
				p, cfg, err := ImportProfile("rules.yaml", []byte(profile+header+strings.Repeat(row, count)))
				if count == 8193 || table != "rules" && count == 8192 {
					if err == nil || !strings.Contains(err.Error(), "8192-item limit") {
						t.Fatalf("oversized list error = %v", err)
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				if err := cfg.ValidateRuleTargets(); err != nil {
					t.Fatal(err)
				}
				n := len(p.Rules)
				if table != "rules" {
					n = len(cfg.subRules["my_table"].Content)
				}
				if n != count {
					t.Fatalf("imported %d rules, want %d", n, count)
				}
			})
		}
	}
}

func TestAggregateBudgetCountsAliasedAndMergedTables(t *testing.T) {
	source := "rules: ['MATCH,DIRECT']\nsub-rules:\n  first: &rows\n" + strings.Repeat("    - MATCH,DIRECT\n", 4096)
	for _, extra := range []string{"  second: *rows\n", "  <<: {second: *rows}\n", "  2: *rows\n"} {
		if _, _, err := ImportProfile("aliases.yaml", []byte(source+extra)); err == nil || !strings.Contains(err.Error(), "8192-item limit") {
			t.Fatalf("aggregate with alias: %v", err)
		}
	}
}

func TestRuleBudgetDoesNotExtendToOtherCollections(t *testing.T) {
	list := "[" + strings.Repeat("'MATCH,DIRECT',", 4097) + "]\n"
	for name, source := range map[string]string{
		"proxies":          "proxies: " + list,
		"nested rules":     "extension:\n  rules: " + list,
		"nested sub-rules": "sub-rules:\n  table:\n    rules: " + list,
		"sub-rules list":   "sub-rules: " + list,
		"alias to rules":   "rules: &list " + list + "proxies: *list\n",
		"alias to tables":  "sub-rules: &tables\n  table: " + list + "extension: *tables\n",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Parse([]byte(source)); err == nil || !strings.Contains(err.Error(), "sequence exceeds 4096-item limit") {
				t.Fatalf("expected ordinary sequence limit, got %v", err)
			}
		})
	}
	var mapping strings.Builder
	mapping.WriteString("sub-rules:\n")
	for i := 0; i < 4097; i++ {
		fmt.Fprintf(&mapping, "  table%d: []\n", i)
	}
	if _, err := Parse([]byte(mapping.String())); err == nil || !strings.Contains(err.Error(), "mapping exceeds 4096-item limit") {
		t.Fatalf("expected mapping limit, got %v", err)
	}
}

func TestImportProfileAcceptsLargeProfileWithinAllBudgets(t *testing.T) {
	t.Parallel()

	const proxyCount = 2_048
	var content strings.Builder
	content.Grow(proxyCount * 120)
	content.WriteString("proxies:\n")
	for index := 0; index < proxyCount; index++ {
		fmt.Fprintf(
			&content,
			"  - {name: node-%04d, type: ss, server: node-%04d.example.invalid, port: 8388, cipher: aes-128-gcm}\n",
			index,
			index,
		)
	}
	content.WriteString("proxy-groups: []\nrules: []\n")
	if content.Len() >= maxDocumentBytes {
		t.Fatalf("large valid fixture size = %d, want below %d", content.Len(), maxDocumentBytes)
	}

	profile, cfg, err := ImportProfile("large-valid.yaml", []byte(content.String()))
	if err != nil {
		t.Fatalf("ImportProfile() large valid error = %v", err)
	}
	if len(cfg.Proxies) != proxyCount || len(profile.Nodes) != proxyCount {
		t.Fatalf("large valid profile counts = proxies %d nodes %d, want %d", len(cfg.Proxies), len(profile.Nodes), proxyCount)
	}
	if profile.Nodes[0].DisplayName != "node-0000" || profile.Nodes[proxyCount-1].DisplayName != "node-2047" {
		t.Fatalf("large valid profile boundary nodes = %#v / %#v", profile.Nodes[0], profile.Nodes[proxyCount-1])
	}
}

func TestDocumentBudgetRejectsMalformedAndExhaustedNodes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		run  func() error
		want string
	}{
		{
			name: "nil syntax node",
			run: func() error {
				return validateSyntaxNode(nil, 0, &documentBudget{})
			},
			want: "unresolved alias",
		},
		{
			name: "syntax node budget",
			run: func() error {
				return validateSyntaxNode(&yaml.Node{Kind: yaml.ScalarNode}, 0, &documentBudget{nodes: maxDocumentNodes})
			},
			want: "node limit",
		},
		{
			name: "alias budget",
			run: func() error {
				return validateSyntaxNode(
					&yaml.Node{Kind: yaml.AliasNode, Alias: &yaml.Node{Kind: yaml.ScalarNode}},
					0,
					&documentBudget{aliases: maxAliasReferences},
				)
			},
			want: "alias limit",
		},
		{
			name: "nil alias target",
			run: func() error {
				return validateSyntaxNode(&yaml.Node{Kind: yaml.AliasNode}, 0, &documentBudget{})
			},
			want: "unresolved alias",
		},
		{
			name: "incomplete mapping",
			run: func() error {
				return validateSyntaxNode(
					&yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{{Kind: yaml.ScalarNode}}},
					0,
					&documentBudget{},
				)
			},
			want: "incomplete key/value pair",
		},
		{
			name: "mapping item budget",
			run: func() error {
				return validateSyntaxNode(
					&yaml.Node{Kind: yaml.MappingNode, Content: make([]*yaml.Node, (maxCollectionItems+1)*2)},
					0,
					&documentBudget{},
				)
			},
			want: "mapping exceeds",
		},
		{
			name: "non scalar mapping key",
			run: func() error {
				return validateSyntaxNode(
					&yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{
						{Kind: yaml.SequenceNode},
						{Kind: yaml.ScalarNode},
					}},
					0,
					&documentBudget{},
				)
			},
			want: "keys must be scalars",
		},
		{
			name: "nil expanded node",
			run: func() error {
				count := 0
				return countExpandedNodes(nil, 0, map[*yaml.Node]bool{}, &count)
			},
			want: "unresolved alias",
		},
		{
			name: "expanded depth",
			run: func() error {
				count := 0
				return countExpandedNodes(
					&yaml.Node{Kind: yaml.ScalarNode},
					maxDocumentDepth+1,
					map[*yaml.Node]bool{},
					&count,
				)
			},
			want: "expanded document nesting",
		},
		{
			name: "recursive expanded node",
			run: func() error {
				node := &yaml.Node{Kind: yaml.SequenceNode}
				node.Content = []*yaml.Node{node}
				count := 0
				return countExpandedNodes(node, 0, map[*yaml.Node]bool{}, &count)
			},
			want: "recursive alias",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			if err := test.run(); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("budget error = %v, want %q", err, test.want)
			}
		})
	}
}

func TestParseRejectsExplicitEmptyAndBrokenTrailingDocument(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name    string
		content string
		want    string
	}{
		{name: "explicit empty", content: "---\n", want: "document root must be a mapping"},
		{name: "broken trailing", content: "{}\n---\n[", want: "trailing document"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			if _, err := Parse([]byte(test.content)); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("Parse() error = %v, want %q", err, test.want)
			}
		})
	}
}

func TestDebugRedactedJSONRejectsUnencodableFixture(t *testing.T) {
	t.Parallel()

	if got := DebugRedactedJSON(&Config{Raw: map[string]any{"unsupported": make(chan int)}}); got != "{}" {
		t.Fatalf("DebugRedactedJSON() = %q, want empty object", got)
	}
}
