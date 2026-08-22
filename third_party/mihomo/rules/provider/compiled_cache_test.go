package provider

import (
	"bytes"
	"fmt"
	"strings"
	"sync"
	"testing"

	C "github.com/metacubex/mihomo/constant"
	P "github.com/metacubex/mihomo/constant/provider"
)

func cacheFixture(rule string) []byte {
	return []byte(strings.Repeat("# padding\n", 1024) + "payload:\n  - '" + rule + "'\n")
}

func TestCompiledRuleCacheIndependentStrategiesAndUpdatedContent(t *testing.T) {
	c := compiledRuleCache{limit: 1 << 20}
	buf := cacheFixture("+.example.com")
	first, err := c.parse(buf, NewDomainStrategy(), P.YamlRule)
	if err != nil || len(c.entries) != 1 {
		t.Fatalf("initial parse/cache: %v", err)
	}
	first.Reset() // A consumer must not mutate the cached representation.
	second, err := c.parse(buf, NewDomainStrategy(), P.YamlRule)
	if err != nil || second == first || second.Count() != 1 || !second.Match(&C.Metadata{Host: "sub.example.com"}, C.RuleMatchHelper{}) {
		t.Fatalf("independent cached result: %v", err)
	}
	updated, err := c.parse(cacheFixture("+.changed.example"), NewDomainStrategy(), P.YamlRule)
	if err != nil || updated.Match(&C.Metadata{Host: "sub.example.com"}, C.RuleMatchHelper{}) || !updated.Match(&C.Metadata{Host: "sub.changed.example"}, C.RuleMatchHelper{}) {
		t.Fatalf("changed source reused stale rules: %v", err)
	}
	if len(c.entries) != 2 {
		t.Fatal("content identity was not preserved")
	}
}

func TestCompiledRuleCacheFormatBehaviorAndInvalidSource(t *testing.T) {
	c := compiledRuleCache{limit: 1 << 20}
	buf := cacheFixture("+.example.com")
	for _, f := range []P.RuleFormat{P.YamlRule, P.TextRule} {
		for _, fresh := range []func() ruleStrategy{func() ruleStrategy { return NewDomainStrategy() }, func() ruleStrategy { return NewIPCidrStrategy() }} {
			before, e1 := rulesParse(buf, fresh(), f)
			after, e2 := c.parse(buf, fresh(), f)
			if e1 != nil || e2 != nil || before.Count() != after.Count() {
				t.Fatalf("format/behavior parse differs: %v %v", e1, e2)
			}
		}
	}
	if len(c.entries) != 4 {
		t.Fatal("format or behavior shared a key")
	}
	_, err := c.parse([]byte(strings.Repeat("x", 9000)), NewDomainStrategy(), P.YamlRule)
	if err == nil || len(c.entries) != 4 {
		t.Fatal("invalid source cached")
	}
}

func TestCompiledRuleCacheCorruptEntryFallsBackAndCapacityIsBounded(t *testing.T) {
	c := compiledRuleCache{limit: 1024}
	buf := cacheFixture("+.example.com")
	_, _ = c.parse(buf, NewDomainStrategy(), P.YamlRule)
	c.entries[0].data = nil
	c.bytes = 0
	result, err := c.parse(buf, NewDomainStrategy(), P.YamlRule)
	if err != nil || !result.Match(&C.Metadata{Host: "sub.example.com"}, C.RuleMatchHelper{}) {
		t.Fatalf("cache corruption blocked original source: %v", err)
	}
	for i := 0; i < 40; i++ {
		_, err := c.parse(cacheFixture(fmt.Sprintf("test%d.example", i)), NewDomainStrategy(), P.YamlRule)
		if err != nil {
			t.Fatal(err)
		}
		if c.bytes > c.limit || len(c.entries) > 16 {
			t.Fatal("unbounded cache")
		}
	}
	buffer := boundedRuleBuffer{limit: 5}
	if _, err := buffer.Write(bytes.Repeat([]byte("x"), 6)); err == nil || buffer.Len() != 0 {
		t.Fatal("entry exceeded byte limit")
	}
	for i := len(c.entries); i < cap(c.entries); i++ {
		if c.entries[:cap(c.entries)][i].data != nil {
			t.Fatal("eviction retained inaccessible bytes")
		}
	}
}

func TestCompiledRuleCacheConcurrentReadersOwnTheirResults(t *testing.T) {
	c := compiledRuleCache{limit: 1 << 20}
	buf := cacheFixture("+.example.com")
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 8; j++ {
				result, err := c.parse(buf, NewDomainStrategy(), P.YamlRule)
				if err != nil || !result.Match(&C.Metadata{Host: "sub.example.com"}, C.RuleMatchHelper{}) {
					t.Errorf("concurrent parse: %v", err)
					return
				}
				result.Reset()
			}
		}()
	}
	wg.Wait()
}

func BenchmarkCompiledRuleReconnect(b *testing.B) {
	var payload strings.Builder
	payload.WriteString("payload:\n")
	for i := 0; i < 10000; i++ {
		fmt.Fprintf(&payload, "  - '+.domain%d.example.com'\n", i)
	}
	buf := []byte(payload.String())
	for _, cached := range []bool{false, true} {
		b.Run(fmt.Sprintf("cached=%t", cached), func(b *testing.B) {
			c := compiledRuleCache{limit: 8 << 20}
			_, _ = c.parse(buf, NewDomainStrategy(), P.YamlRule)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				var err error
				if cached {
					_, err = c.parse(buf, NewDomainStrategy(), P.YamlRule)
				} else {
					_, err = rulesParse(buf, NewDomainStrategy(), P.YamlRule)
				}
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
