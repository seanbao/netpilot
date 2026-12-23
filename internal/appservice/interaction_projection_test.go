package appservice

import (
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/seanbao/netpilot/internal/routing"
)

// Digests produced from the same synthetic cases by the unmodified 8360
// lookup. Cover exact, service, private suffix, IP, alias and fake IP keys.
// A new learner must be able to read persisted observations before warming.
func TestInteractionProjectionRetains8360Keys(t *testing.T) {
	hash := func(v string) string { return "sha256:" + strings.Repeat(v, 64) }
	k := runtimeEnhancementLearningKey{Scope: runtimeEnhancementLearningScopeKey{
		ProfileID: "sample", Lineage: "test", ConfigurationRevision: hash("a"), RecordSHA256: hash("b"),
		Network: routing.NetworkContext{IPv4Available: true, IPv6Available: true, DNSEpoch: 7, StableUnderlaySHA256: hash("c")}},
		DNSContextID: "test-dns", OriginalAdapter: "Case", RuleFingerprint: hash("d"), RuleSpace: "main"}
	p := &runtimeEnhancementTargetLearner{}
	expected := map[string]string{
		"one.customer.com":  "sha256:27f7dd95e67a361111b04bd87569f57e3c1d253acd7a99967eef5ecfa8a0a27c",
		"two.customer.com":  "sha256:9979cc452c507669da64b75adcb8e3ef6c8512238e5f98f71a429909f3065bcf",
		"test.github.io":    "sha256:ce0c21e271e14a370760a5c12d0f242b02b8a0325cee952c4f064b6249d1e6ca",
		"8.8.4.4":           "sha256:3679eceabe8217ced7ee6c595ac6ec580b1744a3a477456b802fa94f50e5d08a",
		"edge.customer.com": "sha256:d534c0135210bca250e5610d36ce1e099f6b12e1ab851f226ac229bd07c7b1d5",
		"fake.customer.com": "sha256:e0510855c246e1d86167dd19014c8bf4089351ece1ebebbcf333abaeb827b2ba",
	}
	for name, want := range expected {
		k.Target = routing.TargetIdentity{Kind: routing.TargetDomain, Value: name, Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny}
		d := RuntimeSpeedPriorDestination{Family: "ipv4", TerminalCNAME: "edge.customer.com"}
		if name == "8.8.4.4" {
			k.Target.Kind = routing.TargetIPv4
			k.Target.Family = routing.TargetFamilyIPv4
			d.OriginAddress = name
		}
		if name == "fake.customer.com" {
			d.FakeIP = true
		}
		q := RuntimeEnhancementTargetQuery{Target: routing.TargetDescriptor{Identity: k.Target, DNSValidUntilUnixMS: 120000}, SpeedDestination: d, OriginalCandidateIdentity: "proxy",
			Candidates: []routing.ScopedNativeRankCandidate{{Identity: "proxy", Direction: "proxy", SemanticSHA256: hash("e")}, {Identity: "direct", Direction: "direct", SemanticSHA256: hash("f")}}}
		z, ok := p.interactionLookup(k, q, 10000, true)
		if !ok {
			t.Fatal("query")
		}
		if got := speedPriorHash([]string{z.key, z.target, z.service, z.alias, z.grant}); got != want {
			t.Fatalf("%s: projection digest changed: %s", name, got)
		}
	}
}

// A caller can release its candidate buffer immediately after a lookup.
// A reader racing another scope must return its own digest, even on CAS loss.
func TestInteractionProjectionConcurrentScopes(t *testing.T) {
	st := newSiblingFixture(t, false).ticket.private
	p, k, q, now := st.learner, st.key, st.facts.Query, st.issued
	q.Candidates = slices.Clone(q.Candidates)
	p.interactionScope.Store(nil)
	before, ok := p.interactionLookup(k, q, now, true)
	if !ok {
		t.Fatal("valid initial scope rejected")
	}
	q.Candidates[1].SemanticSHA256 = speedPriorHash("different member")
	after, ok := p.interactionLookup(k, q, now, true)
	if !ok || after.key == before.key || after.service == before.service {
		t.Fatal("reused a mutated candidate buffer")
	}
	var group sync.WaitGroup
	for i := range 16 {
		group.Go(func() {
			a, b := k, q
			b.Candidates = slices.Clone(q.Candidates)
			switch i % 8 {
			case 0:
				a.Scope.Network.StableUnderlaySHA256 = speedPriorHash("different link")
			case 1:
				a.Scope.RecordSHA256 = speedPriorHash("different grant")
			case 2:
				a.OriginalAdapter = "different"
			case 3:
				slices.Reverse(b.Candidates)
			case 4:
				b.Target.DNSValidUntilUnixMS = now
			case 5:
				a.DNSContextID = ""
			case 6:
				b.Candidates[0].SemanticSHA256 = ""
			case 7:
				b.SpeedDestination.FakeIP = true
			}
			if i >= 8 {
				a.Target.Value = "another.customer.com"
				b.Target.Identity = a.Target
			}
			want, valid := (&runtimeEnhancementTargetLearner{}).interactionLookup(a, b, now, true)
			if valid != (i%8 < 4 || i%8 == 7) {
				t.Errorf("unexpected fixture validity for case %d", i)
				return
			}
			for range 128 {
				got, ok := p.interactionLookup(a, b, now, true)
				if ok != valid || got != want {
					t.Errorf("lookup leaked a concurrent context in case %d", i)
					return
				}
			}
		})
	}
	group.Wait()
}
