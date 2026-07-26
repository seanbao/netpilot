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
