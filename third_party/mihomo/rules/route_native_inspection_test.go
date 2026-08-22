package rules

import (
	"errors"
	"strings"
	"testing"

	C "github.com/metacubex/mihomo/constant"
	RC "github.com/metacubex/mihomo/rules/common"
	RL "github.com/metacubex/mihomo/rules/logic"
	RW "github.com/metacubex/mihomo/rules/wrapper"
)

func TestRouteNativeRuleInspectionActualBuiltinPayloadParity(t *testing.T) {
	// These constructors use no geodata download or provider initialization.
	for _, tc := range []struct {
		kind, value string
		params      []string
	}{
		{"DOMAIN", "Example.TEST", nil}, {"DOMAIN-SUFFIX", "Example.TEST", nil},
		{"DOMAIN-KEYWORD", "Example", nil}, {"DOMAIN-REGEX", "^.+\\.example$", nil},
		{"DOMAIN-WILDCARD", "*.Example.test", nil},
		{"GEOIP", "lan", nil}, {"SRC-GEOIP", "lan", nil},
		{"IP-CIDR", "192.0.2.42/24", nil}, {"IP-CIDR6", "2001:db8::1/64", []string{"no-resolve"}},
		{"SRC-IP-CIDR", "192.0.2.42/24", nil},
		{"IP-SUFFIX", "192.0.2.42/24", nil}, {"SRC-IP-SUFFIX", "192.0.2.42/24", nil},
		{"SRC-PORT", "80/443", nil}, {"DST-PORT", "443-445", nil}, {"IN-PORT", "7890", nil},
		{"DSCP", "0-63", nil}, {"PROCESS-NAME", "sample.exe", nil},
		{"PROCESS-PATH", "/sample/path", nil}, {"PROCESS-NAME-REGEX", "sample.*", nil},
		{"PROCESS-PATH-REGEX", "/sample/.*", nil}, {"PROCESS-NAME-WILDCARD", "sample*", nil},
		{"PROCESS-PATH-WILDCARD", "/sample/*", nil}, {"NETWORK", "UDP", nil}, {"UID", "1000-1001", nil},
		{"IN-TYPE", "socks/HTTP", nil}, {"IN-USER", "sample/another", nil},
		{"IN-NAME", "sample/another", nil}, {"REMATCH-NAME", "sample/another", nil},
		{"RULE-SET", "uninitialized-provider", []string{"no-resolve"}}, {"MATCH", "", nil},
		{"AND", "((DOMAIN-SUFFIX,example),(DST-PORT,443))", nil},
		{"OR", "((DOMAIN-SUFFIX,example),(NETWORK,UDP))", nil},
		{"NOT", "((DOMAIN-SUFFIX,example))", nil},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			rule, err := ParseRule(tc.kind, tc.value, "DIRECT", tc.params, nil)
			if err != nil {
				t.Fatal(err)
			}
			wrapped := RW.NewRuleWrapper(rule)
			inspector := NewRouteNativeRuleInspector(128, 64)
			got, err := inspector.Inspect(wrapped)
			if err != nil {
				t.Fatal(err)
			}
			if got.Kind != rule.RuleType() || got.Value != rule.Payload() || got.Adapter != rule.Adapter() || got.Disabled {
				t.Fatalf("pure native descriptor differs from actual built-in: %+v", got)
			}
			if tc.kind == "RULE-SET" && (len(got.ProviderNames) != 1 || got.ProviderNames[0] != tc.value) {
				t.Fatalf("actual provider reference lost: %+v", got)
			}
		})
	}
}

type routeNativeCustomRule struct{ C.Rule }

func (*routeNativeCustomRule) RuleType() C.RuleType    { panic("unknown rule type getter") }
func (*routeNativeCustomRule) Payload() string         { panic("unknown rule payload getter") }
func (*routeNativeCustomRule) Adapter() string         { panic("unknown rule adapter getter") }
func (*routeNativeCustomRule) ProviderNames() []string { panic("unknown provider getter") }
func (*routeNativeCustomRule) Match(*C.Metadata, C.RuleMatchHelper) (bool, string) {
	panic("predicate replay")
}

type routeNativeCustomWrapper struct{ C.RuleWrapper }

func (*routeNativeCustomWrapper) Unwrap() C.Rule   { panic("unknown wrapper callback") }
func (*routeNativeCustomWrapper) IsDisabled() bool { panic("unknown wrapper flag callback") }

func TestRouteNativeRuleInspectionUnknownConcreteTypesNeverRunCallbacks(t *testing.T) {
	unknown := &routeNativeCustomRule{}
	customWrapper := &routeNativeCustomWrapper{RW.NewRuleWrapper(RC.NewMatch("DIRECT"))}
	logic, err := RL.NewAND("((DOMAIN,example))", "DIRECT", func(string, string, string, []string, map[string][]C.Rule) (C.Rule, error) {
		return unknown, nil // actual built-in container with an unknown predicate
	})
	if err != nil {
		t.Fatal(err)
	}
	var nilDomain *RC.Domain
	for _, rule := range []C.Rule{unknown, customWrapper, RW.NewRuleWrapper(unknown), logic, nilDomain, nil} {
		if _, err := NewRouteNativeRuleInspector(128, 64).Inspect(rule); !errors.Is(err, ErrRouteNativeRuleInspection) {
			t.Fatalf("unknown/nil object acquired a descriptor: %T %v", rule, err)
		}
	}
}

func TestRouteNativeRuleInspectionActualSubRuleReferencesAreCopied(t *testing.T) {
	subRules := map[string][]C.Rule{"actual": {RC.NewMatch("DIRECT"), RC.NewMatch("REJECT")}}
	rule, err := ParseRule("SUB-RULE", "(DOMAIN-SUFFIX,example)", "actual", nil, subRules)
	if err != nil {
		t.Fatal(err)
	}
	inspector := NewRouteNativeRuleInspector(128, 64)
	got, err := inspector.Inspect(rule)
	if err != nil || got.Kind != C.SubRules || got.Value != rule.Payload() || len(got.ReferencedRules) != 2 {
		t.Fatalf("actual table unavailable: %+v %v", got, err)
	}
	got.ReferencedRules[0] = RC.NewMatch("caller-mutated")
	again, err := inspector.Inspect(rule)
	if err != nil || again.ReferencedRules[0] != subRules["actual"][0] {
		t.Fatal("caller modified the actual or retained table references")
	}
}

func TestRouteNativeRuleInspectionBudgetsAreBoundedAndMemoHitsDoNotRenew(t *testing.T) {
	leaf := RC.NewMatch("DIRECT")
	inspector := NewRouteNativeRuleInspector(1, 64)
	if _, err := inspector.Inspect(leaf); err != nil {
		t.Fatal(err)
	}
	if _, err := inspector.Inspect(leaf); err != nil {
		t.Fatal("exact memo read consumed another node")
	}
	if _, err := inspector.Inspect(RC.NewMatch("DIRECT")); !errors.Is(err, ErrRouteNativeRuleInspection) {
		t.Fatal("capture-wide node budget renewed")
	}
	var rule C.Rule = leaf
	for n := 0; n < 65; n++ {
		rule = RW.NewRuleWrapper(rule)
	}
	if _, err := NewRouteNativeRuleInspector(128, 64).Inspect(rule); !errors.Is(err, ErrRouteNativeRuleInspection) {
		t.Fatal("wrapper depth unbounded")
	}
	if _, err := NewRouteNativeRuleInspector(128, 64).Inspect(RC.NewDomain(strings.Repeat("a", MaxRouteNativeRuleValueBytes+1), "DIRECT")); !errors.Is(err, ErrRouteNativeRuleInspection) {
		t.Fatal("native value budget unbounded")
	}
}

func TestRouteNativeRuleInspectionSharedSubtreeCannotBypassDepthLimit(t *testing.T) {
	var shared C.Rule = RC.NewMatch("DIRECT")
	for n := 0; n < 10; n++ {
		shared = RW.NewRuleWrapper(shared)
	}
	inspector := NewRouteNativeRuleInspector(128, 64)
	if _, err := inspector.Inspect(shared); err != nil {
		t.Fatal(err)
	}
	var deep C.Rule = shared
	for n := 0; n < 55; n++ {
		deep = RW.NewRuleWrapper(deep)
	}
	if _, err := inspector.Inspect(deep); !errors.Is(err, ErrRouteNativeRuleInspection) {
		t.Fatal("shallow memo bypassed the composed wrapper subtree depth")
	}
}

func TestRouteNativeRuleInspectionWorkBudgetDoesNotRenewAcrossMemoAndHashes(t *testing.T) {
	inspector := NewRouteNativeRuleInspector(128, 64)
	leaf := RC.NewDomain(strings.Repeat("a", MaxRouteNativeRuleValueBytes), "DIRECT")
	if _, err := inspector.Inspect(leaf); err != nil {
		t.Fatal(err)
	}
	initial := inspector.remainingWork
	for n := 0; n < 5; n++ {
		if _, err := inspector.Inspect(leaf); err != nil {
			t.Fatal(err)
		}
	}
	if inspector.remainingWork != initial {
		t.Fatal("memo read recreated or renewed work budget")
	}
	if err := inspector.ConsumeWork(initial); err != nil {
		t.Fatal(err)
	}
	if err := inspector.ConsumeWork(1); !errors.Is(err, ErrRouteNativeRuleInspection) {
		t.Fatal("descriptor/hash budget exceeded")
	}
	if _, err := inspector.Inspect(leaf); !errors.Is(err, ErrRouteNativeRuleInspection) {
		t.Fatal("exhausted inspector revived a memo entry")
	}
}

func TestRouteNativeRuleInspectionMemoReferenceCopiesHaveHardByteBudget(t *testing.T) {
	rows := make([]C.Rule, 8192)
	for n := range rows {
		rows[n] = RC.NewMatch("DIRECT")
	}
	sub, err := ParseRule("SUB-RULE", "(DOMAIN-SUFFIX,example)", "actual", nil, map[string][]C.Rule{"actual": rows})
	if err != nil {
		t.Fatal(err)
	}
	inspector := NewRouteNativeRuleInspector(128, 64)
	got, err := inspector.Inspect(sub)
	if err != nil || len(got.ReferencedRules) != len(rows) {
		t.Fatalf("valid actual references unavailable: %v", err)
	}
	before := inspector.remainingWork
	if _, err := inspector.Inspect(sub); err != nil {
		t.Fatal(err)
	}
	copyBytes := len(rows) * routeNativeReferenceSlotBytes
	if before-inspector.remainingWork != copyBytes {
		t.Fatal("memo reference clone was not charged before copying")
	}
	if err := inspector.ConsumeWork(inspector.remainingWork - copyBytes + 1); err != nil {
		t.Fatal(err)
	}
	if _, err := inspector.Inspect(sub); !errors.Is(err, ErrRouteNativeRuleInspection) {
		t.Fatal("memo clone exceeded remaining hard byte budget")
	}
	if allocs := testing.AllocsPerRun(100, func() {
		if _, err := inspector.Inspect(sub); !errors.Is(err, ErrRouteNativeRuleInspection) {
			t.Fatal("exhausted memo clone revived")
		}
	}); allocs != 0 {
		t.Fatalf("exhausted clone allocated %f times", allocs)
	}
	if rows[0] != got.ReferencedRules[0] {
		t.Fatal("budget rejection changed original actual table")
	}
}

func TestRouteNativeRuleInspectionLogicalPartsCheckLimitsBeforeAllocation(t *testing.T) {
	rule, err := ParseRule("AND", "((DOMAIN-SUFFIX,example),(DST-PORT,443))", "DIRECT", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	inspector := NewRouteNativeRuleInspector(2, 64) // object plus only one of the two predicates
	if allocs := testing.AllocsPerRun(100, func() {
		inspector.remaining = 2
		if _, err := inspector.Inspect(rule); !errors.Is(err, ErrRouteNativeRuleInspection) {
			t.Fatal("logical parts exceeded remaining node count")
		}
	}); allocs != 0 {
		t.Fatalf("oversized logical parts allocated %f times before rejecting lengths", allocs)
	}
}
