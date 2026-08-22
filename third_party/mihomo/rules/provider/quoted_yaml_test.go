package provider

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	P "github.com/metacubex/mihomo/constant/provider"
	"gopkg.in/yaml.v3"
)

func TestSimpleQuotedYAMLMatchesFullYAMLRuleSemantics(t *testing.T) {
	for _, header := range []string{"payload", "rules"} {
		for _, crlf := range []bool{false, true} {
			for _, cidr := range []bool{false, true} {
				var buf strings.Builder
				fmt.Fprintf(&buf, "# source\n%s:\n\n  # rules\n", header)
				for i := 0; i < 256; i++ {
					if cidr {
						fmt.Fprintf(&buf, "  - '192.0.%d.0/24'\n  - '2001:db8:%x::/48'\n", i, i)
					} else {
						fmt.Fprintf(&buf, "  - '+.host-%d.example'\n  - '*.wild-%d.example'\n", i, i)
					}
				}
				buf.WriteString("  - ''\n")
				data := buf.String()
				if crlf {
					data = strings.ReplaceAll(data, "\n", "\r\n")
				}
				assertYAMLStrategyEquivalent(t, []byte(data), cidr, true)
			}
		}
	}
}

func TestQuotedYAMLFallsBackForRichSyntaxWithoutPartialInsert(t *testing.T) {
	for _, row := range []string{
		`  - "second.example"`,
		`  - 'second.example' # comment`,
		`  - second.example`,
		`  - 'quoted''name.example'`,
		`  - '例子.example'`,
	} {
		assertYAMLStrategyEquivalent(t, []byte("payload:\n  - 'first.example'\n"+row+"\n"), false, false)
	}
	for _, input := range []string{"payload:", "\tpayload:\n  - 'example.com'\n", "payload:\n\t- 'example.com'\n", "payload:\n  - 'unterminated\n", "payload:\n  - 'one.example'\npayload:\n  - 'two.example'\n"} {
		if visitSimpleQuotedYAML([]byte(input), nil) {
			t.Fatalf("unsafe fast path: %q", input)
		}
	}
}

func assertYAMLStrategyEquivalent(t *testing.T, data []byte, cidr, simple bool) {
	t.Helper()
	if visitSimpleQuotedYAML(data, nil) != simple {
		t.Fatal("unexpected fast-path eligibility")
	}
	var decoded RulePayload
	if err := yaml.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	rules := decoded.Payload
	if len(decoded.Rules) > 0 {
		rules = decoded.Rules
	}
	fresh := func() ruleStrategy {
		if cidr {
			return NewIPCidrStrategy()
		}
		return NewDomainStrategy()
	}
	want := rulesParseInline(rules, fresh())
	got, err := rulesParse(data, fresh(), P.YamlRule)
	if err != nil || got.Count() != want.Count() {
		t.Fatalf("rule count differs: %v", err)
	}
	var a, b bytes.Buffer
	if err := want.(mrsRuleStrategy).WriteMrs(&a); err != nil {
		t.Fatal(err)
	}
	if err := got.(mrsRuleStrategy).WriteMrs(&b); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a.Bytes(), b.Bytes()) {
		t.Fatal("compiled matching semantics differ from full YAML parser")
	}
}
