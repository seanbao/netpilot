package provider

import (
	"bytes"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/metacubex/mihomo/component/resource"
	C "github.com/metacubex/mihomo/constant"
	P "github.com/metacubex/mihomo/constant/provider"
)

func completeContentTestProvider(t *testing.T, name string, behavior P.RuleBehavior, format P.RuleFormat, fallback []string) *RuleSetProvider {
	t.Helper()
	p := NewRuleSetProvider(name, behavior, format, 0, resource.NewFileVehicle(filepath.Join(t.TempDir(), "rules")), fallback, nil, nil).(*RuleSetProvider)
	t.Cleanup(func() { _ = p.Close() })
	return p
}

func acceptCompleteContentForTest(t *testing.T, p *RuleSetProvider, raw []byte) (string, uint64) {
	t.Helper()
	if _, _, err := p.Fetcher.SideUpdate(raw); err != nil {
		t.Fatal(err)
	}
	identity, generation := p.RuleProviderContentIdentity()
	if !ruleProviderContentSHA256(identity) || generation == 0 || generation != p.InspectionGeneration() {
		t.Fatal("successful actual parser/publication did not retain one complete content identity", identity, generation)
	}
	return identity, generation
}

func TestRuleProviderCompleteContentIdentityReadsActualPublishedTailBeyondProjection(t *testing.T) {
	var body strings.Builder
	// The changed actual rule is beyond both the old source-work budget and
	// the old 4096-rule projection. A bounded prefix cannot identify this body.
	body.WriteString(strings.Repeat("# padding\n", (4<<20)/10+1))
	for i := 0; i < 5000; i++ {
		_, _ = fmt.Fprintf(&body, "rule-%d.example\n", i)
	}
	prefix := body.String()
	a := []byte(prefix + "first-tail.example\n")
	b := []byte(prefix + "second-tail.example\n")
	p := completeContentTestProvider(t, "same-name", P.Domain, P.TextRule, nil)
	if identity, generation := p.RuleProviderContentIdentity(); identity != "" || generation != 0 {
		t.Fatal("uninitialized strategy manufactured proof", identity, generation)
	}
	first, firstGeneration := acceptCompleteContentForTest(t, p, a)
	if p.Count() != 5001 || !p.Match(&C.Metadata{Host: "first-tail.example"}, C.RuleMatchHelper{}) || p.InspectRules(1).UnknownReason != "provider_projection_budget" {
		t.Fatal("actual complete tail was not parsed independently of bounded projection")
	}
	second, secondGeneration := acceptCompleteContentForTest(t, p, b)
	if first == second || secondGeneration != firstGeneration+1 || p.Match(&C.Metadata{Host: "first-tail.example"}, C.RuleMatchHelper{}) ||
		!p.Match(&C.Metadata{Host: "second-tail.example"}, C.RuleMatchHelper{}) {
		t.Fatal("same-name update hid changed actual tail or mixed proof and strategy")
	}
	// An independently parsed owner has a fresh strategy and generation but
	// exactly the same proof. The compiled reconnect cache may rehydrate it.
	other := completeContentTestProvider(t, "different-owner-name", P.Domain, P.TextRule, nil)
	otherIdentity, _ := acceptCompleteContentForTest(t, other, b)
	if otherIdentity != second || other.Strategy() == p.Strategy() {
		t.Fatal("content identity depended on owner/name or shared a mutable strategy")
	}
}

func TestRuleProviderCompleteContentIdentityParseFailureAndUnknownPublication(t *testing.T) {
	p := completeContentTestProvider(t, "actual-parser", P.Domain, P.YamlRule, nil)
	first, generation := acceptCompleteContentForTest(t, p, []byte("payload:\n  - 'retained.example'\n"))
	if _, _, err := p.Fetcher.SideUpdate([]byte("invalid unframed yaml")); err == nil {
		t.Fatal("invalid actual source unexpectedly parsed")
	}
	if current, currentGeneration := p.RuleProviderContentIdentity(); current != first || currentGeneration != generation ||
		!p.Match(&C.Metadata{Host: "retained.example"}, C.RuleMatchHelper{}) {
		t.Fatal("failed preparation replaced the actual strategy proof")
	}
	p.publishStrategy(loadedDomain("unknown-origin.example"))
	if current, currentGeneration := p.RuleProviderContentIdentity(); current != "" || currentGeneration != generation+1 ||
		!p.Match(&C.Metadata{Host: "unknown-origin.example"}, C.RuleMatchHelper{}) {
		t.Fatal("unknown actual replacement inherited a previous source proof")
	}
}

func TestRuleProviderCompleteContentIdentityMRSAndOpaqueClassical(t *testing.T) {
	var encoded bytes.Buffer
	if err := ConvertToMrs([]byte("payload:\n  - 'complete.example'\n"), P.Domain, P.YamlRule, &encoded); err != nil {
		t.Fatal(err)
	}
	p := completeContentTestProvider(t, "actual-mrs", P.Domain, P.MrsRule, nil)
	identity, _ := acceptCompleteContentForTest(t, p, encoded.Bytes())
	if !p.Match(&C.Metadata{Host: "complete.example"}, C.RuleMatchHelper{}) || !ruleProviderContentSHA256(identity) {
		t.Fatal("actual complete MRS parse lost its deterministic domain proof")
	}
	// No parser callback or external GEO source identity accompanies a
	// classical strategy. Even an empty complete body cannot attest to the
	// behavior of that opaque parser for future nonempty payloads.
	opaque := NewInlineProvider("opaque", P.Classical, nil, nil).(*InlineProvider)
	if current, _ := opaque.RuleProviderContentIdentity(); current != "" {
		t.Fatal("opaque classical parser manufactured a complete semantic proof")
	}
}

func TestRuleProviderCompleteContentIdentityInlineFrozenOrderBehaviorAndFormat(t *testing.T) {
	payload := []string{"first.example", "second.example"}
	ip := NewInlineProvider("inline", P.Domain, payload, nil).(*InlineProvider)
	first, generation := ip.RuleProviderContentIdentity()
	if !ruleProviderContentSHA256(first) || generation != ip.InspectionGeneration() {
		t.Fatal("parsed inline payload has no complete identity")
	}
	payload[0] = "caller-mutated.example"
	if current, _ := ip.RuleProviderContentIdentity(); current != first || !ip.Match(&C.Metadata{Host: "first.example"}, C.RuleMatchHelper{}) || ip.payload[0] != "first.example" {
		t.Fatal("caller-owned payload changed frozen content or API metadata")
	}
	copy := NewInlineProvider("another-owner", P.Domain, []string{"first.example", "second.example"}, nil).(*InlineProvider)
	reordered := NewInlineProvider("inline", P.Domain, []string{"second.example", "first.example"}, nil).(*InlineProvider)
	copyIdentity, _ := copy.RuleProviderContentIdentity()
	reorderedIdentity, _ := reordered.RuleProviderContentIdentity()
	if copyIdentity != first || reorderedIdentity == first {
		t.Fatal("inline identity lost content order or included a display name")
	}
	fallback := completeContentTestProvider(t, "fallback", P.Domain, P.YamlRule, []string{"first.example", "second.example"})
	if fallbackIdentity, _ := fallback.RuleProviderContentIdentity(); fallbackIdentity != first {
		t.Fatal("actual inline fallback did not use the same complete payload proof")
	}
	// Empty successfully parsed inputs are legitimate, while an unfetched
	// default strategy above remains unknown. Behavior and format stay distinct.
	emptyInline := NewInlineProvider("empty", P.Domain, nil, nil).(*InlineProvider)
	if identity, _ := emptyInline.RuleProviderContentIdentity(); !ruleProviderContentSHA256(identity) || emptyInline.Count() != 0 {
		t.Fatal("successful empty inline parse lost its identity")
	}
	var identities []string
	for _, test := range []struct {
		behavior P.RuleBehavior
		format   P.RuleFormat
	}{{P.Domain, P.YamlRule}, {P.Domain, P.TextRule}, {P.IPCIDR, P.TextRule}} {
		p := completeContentTestProvider(t, "same", test.behavior, test.format, nil)
		identity, _ := acceptCompleteContentForTest(t, p, []byte("# empty complete source\n"))
		for _, previous := range identities {
			if previous == identity {
				t.Fatal("behavior or format did not participate in complete source identity")
			}
		}
		identities = append(identities, identity)
	}
}

func TestRuleProviderCompleteContentIdentityGenerationAndDigestStayAtomic(t *testing.T) {
	p := completeContentTestProvider(t, "actual-concurrent", P.Domain, P.YamlRule, nil)
	a := []byte("payload:\n  - 'first.example'\n")
	b := []byte("payload:\n  - 'second.example'\n")
	first, _ := acceptCompleteContentForTest(t, p, a)
	second, _ := acceptCompleteContentForTest(t, p, b)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 100; i++ {
			raw := a
			if i%2 != 0 {
				raw = b
			}
			if _, same, err := p.Fetcher.SideUpdate(raw); err != nil || same {
				t.Errorf("actual alternating source publication: same=%t error=%v", same, err)
				return
			}
		}
	}()
	for i := 0; i < 400; i++ {
		identity, generation := p.RuleProviderContentIdentity()
		if generation%2 == 1 && identity != first || generation%2 == 0 && identity != second {
			t.Errorf("content identity and generation came from different actual strategies: %d %s", generation, identity)
		}
	}
	wg.Wait()
}
