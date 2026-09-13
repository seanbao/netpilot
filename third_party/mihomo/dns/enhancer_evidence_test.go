package dns

import (
	"bytes"
	"context"
	"net"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/metacubex/mihomo/component/fakeip"
	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/component/trie"
	C "github.com/metacubex/mihomo/constant"
	icontext "github.com/metacubex/mihomo/context"
	D "github.com/miekg/dns"
)

func TestMappingEvidenceSharedIPConflictAndExpiryPreserveNativeHost(t *testing.T) {
	h := NewEnhancer(EnhancerConfig{EnhancedMode: C.DNSMapping})
	ip := netip.MustParseAddr("192.0.2.8")
	recordHostMapping(h.mapping, ip, "Alpha.Example", "dns", 2000, 1000, false)
	recordHostMapping(h.mapping, ip, "alpha.example.", "dns", 2100, 1100, false)
	record, _ := h.mapping.Get(ip)
	if got := mappingRecordEvidence(record, 1200); got.Confidence != "corroborated" {
		t.Fatalf("case-only name conflicted: %+v", got)
	}
	recordHostMapping(h.mapping, ip, "beta.example", "dns", 5000, 1200, false)
	record, _ = h.mapping.Get(ip)
	if got := mappingRecordEvidence(record, 1300); got.Confidence != "conflicted" || got.Host != "beta.example" {
		t.Fatalf("shared IP not ambiguous: %+v", got)
	}
	if got := mappingRecordEvidence(record, 2100); got.Confidence != "corroborated" {
		t.Fatalf("expired earlier owner retained conflict: %+v", got)
	}
	if got := mappingRecordEvidence(record, 5000); got.Confidence != "expired" {
		t.Fatalf("deadline accepted: %+v", got)
	}
	if host, ok := h.FindHostByIP(ip); !ok || host != "beta.example" {
		t.Fatalf("native last-write lookup changed: %q %t", host, ok)
	}
	if got := h.FindHostMappingByIP(ip); got.Confidence != "expired" {
		t.Fatalf("old native mapping promoted: %+v", got)
	}
}

func TestMappingMiddlewareCNAMEZeroTTLAndUnrelatedAnswerEvidence(t *testing.T) {
	for _, tc := range []struct {
		name, owner string
		cnameTTL    uint32
		want        string
		ttl         uint32
	}{
		{"chain-zero", "origin.example.", 0, "expired", 0},
		{"chain-shortest", "origin.example.", 2, "corroborated", 2},
		{"unrelated-answer", "unrelated.example.", 30, "unverified", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := NewEnhancer(EnhancerConfig{EnhancedMode: C.DNSMapping})
			query := new(D.Msg)
			query.SetQuestion("alias.example.", D.TypeA)
			response := new(D.Msg)
			response.SetReply(query)
			response.Answer = []D.RR{
				&D.CNAME{Hdr: D.RR_Header{Name: "alias.example.", Rrtype: D.TypeCNAME, Class: D.ClassINET, Ttl: tc.cnameTTL}, Target: "origin.example."},
				&D.A{Hdr: D.RR_Header{Name: tc.owner, Rrtype: D.TypeA, Class: D.ClassINET, Ttl: 60}, A: net.ParseIP("192.0.2.9")},
			}
			original, err := response.Pack()
			if err != nil {
				t.Fatal(err)
			}
			next := func(*icontext.DNSContext, *D.Msg) (*D.Msg, error) { return response, nil }
			before := time.Now().UnixMilli()
			actual, err := withMapping(h.mapping)(next)(icontext.NewDNSContext(context.Background()), query)
			after := time.Now().UnixMilli()
			if err != nil {
				t.Fatal(err)
			}
			encoded, err := actual.Pack()
			if err != nil || !bytes.Equal(encoded, original) {
				t.Fatalf("mapping changed DNS reply: %v", err)
			}
			evidence := h.FindHostMappingByIP(netip.MustParseAddr("192.0.2.9"))
			validDeadline := evidence.DNSValidUntilUnixMS >= before+int64(tc.ttl)*1000 && evidence.DNSValidUntilUnixMS <= after+int64(tc.ttl)*1000
			if tc.want == "unverified" {
				validDeadline = evidence.DNSValidUntilUnixMS == 0
			}
			wantAlias := ""
			if tc.want == "corroborated" {
				wantAlias = "origin.example"
			}
			if evidence.TerminalCNAME != wantAlias || evidence.Source != "dns" || evidence.Confidence != tc.want || !validDeadline {
				t.Fatalf("wrong answer provenance/TTL: %+v", evidence)
			}
		})
	}
}

func TestMappingAnswerRejectsConflictingOrCyclicCNAME(t *testing.T) {
	cname := func(owner, target string) *D.CNAME {
		return &D.CNAME{Hdr: D.RR_Header{Name: owner, Class: D.ClassINET, Rrtype: D.TypeCNAME, Ttl: 10}, Target: target}
	}
	for _, answers := range [][]D.RR{
		{cname("a.example.", "b.example."), cname("a.example.", "c.example.")},
		{cname("a.example.", "b.example."), cname("b.example.", "a.example.")},
	} {
		if _, ok := mappingAnswerTTL("a.example.", "origin.example.", 60, answers); ok {
			t.Fatal("ambiguous CNAME corroborated")
		}
	}
}

func TestMappingHostsReplyKeepsConfiguredSourceAndAdvertisedTTL(t *testing.T) {
	previousHosts, previousSystem := resolver.DefaultHosts, resolver.UseSystemHosts
	resolver.DefaultHosts, resolver.UseSystemHosts = resolver.NewHosts(trie.New[resolver.HostValue]()), false
	t.Cleanup(func() { resolver.DefaultHosts, resolver.UseSystemHosts = previousHosts, previousSystem })
	ip := netip.MustParseAddr("192.0.2.15")
	if err := resolver.DefaultHosts.Insert("configured.example", resolver.HostValue{IPs: []netip.Addr{ip}}); err != nil {
		t.Fatal(err)
	}
	h := NewEnhancer(EnhancerConfig{EnhancedMode: C.DNSMapping})
	query := new(D.Msg)
	query.SetQuestion("configured.example.", D.TypeA)
	before := time.Now().UnixMilli()
	response, err := withHosts(h.mapping)(func(*icontext.DNSContext, *D.Msg) (*D.Msg, error) {
		t.Fatal("configured hosts unexpectedly called resolver")
		return nil, nil
	})(icontext.NewDNSContext(context.Background()), query)
	after := time.Now().UnixMilli()
	if err != nil || len(response.Answer) != 1 || response.Answer[0].Header().Ttl != 10 {
		t.Fatalf("configured reply changed: response=%v err=%v", response, err)
	}
	evidence := h.FindHostMappingByIP(ip)
	if evidence.Source != "hosts" || evidence.Confidence != "corroborated" || evidence.DNSValidUntilUnixMS < before+10_000 || evidence.DNSValidUntilUnixMS > after+10_000 {
		t.Fatalf("configured origin/TTL lost: %+v", evidence)
	}
}

func TestFakeIPMappingEvidenceHasNoInventedLeaseAndTracksReallocation(t *testing.T) {
	for _, prefix := range []string{"198.18.0.0/29", "fd00::/125"} {
		t.Run(prefix, func(t *testing.T) {
			pool, err := fakeip.New(fakeip.Options{IPNet: netip.MustParsePrefix(prefix), Size: 8})
			if err != nil {
				t.Fatal(err)
			}
			cfg := EnhancerConfig{EnhancedMode: C.DNSFakeIP, FakeIPTTL: 3600}
			if pool.IPNet().Addr().Is6() {
				cfg.IPv6 = true
				cfg.FakeIPPool6 = pool
			} else {
				cfg.FakeIPPool = pool
			}
			h := NewEnhancer(cfg)
			original := pool.Lookup("alpha.example")
			got := h.FindHostMappingByIP(original)
			if got.Source != "fake_ip" || got.Confidence != "current_mapping" || got.DNSValidUntilUnixMS != 0 || !got.DestinationIsFakeIP || got.Host != "alpha.example" {
				t.Fatalf("fake lease invented: %+v", got)
			}
			pool.Lookup("beta.example")
			pool.Lookup("gamma.example")
			if next := pool.Lookup("delta.example"); next != original {
				t.Fatalf("test did not recycle: %v %v", next, original)
			}
			got = h.FindHostMappingByIP(original)
			if got.Host != "delta.example" || got.Confidence != "current_mapping" || got.DNSValidUntilUnixMS != 0 {
				t.Fatalf("stale synthetic owner reused: %+v", got)
			}
			if err = pool.FlushFakeIP(); err != nil {
				t.Fatal(err)
			}
			h.InsertHostByIP(original, "unrelated.example")
			got = h.FindHostMappingByIP(original)
			if got.Host != "" || got.Confidence != "missing" || !got.DestinationIsFakeIP {
				t.Fatalf("ordinary cache rescued missing fake mapping: %+v", got)
			}
		})
	}
}

func TestMappingEvidenceConcurrentWritesRemainConsistent(t *testing.T) {
	h := NewEnhancer(EnhancerConfig{EnhancedMode: C.DNSMapping})
	ip := netip.MustParseAddr("192.0.2.10")
	var workers sync.WaitGroup
	for _, host := range []string{"alpha.example", "beta.example"} {
		workers.Add(1)
		go func(host string) {
			defer workers.Done()
			for i := 0; i < 1000; i++ {
				recordHostMapping(h.mapping, ip, host, "dns", 5000, 1000, false)
			}
		}(host)
	}
	workers.Add(1)
	go func() {
		defer workers.Done()
		for i := 0; i < 1000; i++ {
			h.FindHostMappingByIP(ip)
			h.FindHostByIP(ip)
		}
	}()
	workers.Wait()
	record, _ := h.mapping.Get(ip)
	if got := mappingRecordEvidence(record, 2000); got.Confidence != "conflicted" {
		t.Fatalf("concurrent writers lost ambiguity: %+v", got)
	}
}

func TestManualMappingDoesNotAcquireDNSProvenance(t *testing.T) {
	h := NewEnhancer(EnhancerConfig{EnhancedMode: C.DNSMapping})
	ip := netip.MustParseAddr("192.0.2.11")
	h.InsertHostByIP(ip, "manual.example")
	if got := h.FindHostMappingByIP(ip); got.Source != "unknown" || got.Confidence != "unverified" || got.DNSValidUntilUnixMS != 0 {
		t.Fatalf("manual write became DNS proof: %+v", got)
	}
}

func TestTerminalAliasConflictDoesNotChangeNativeHost(t *testing.T) {
	h := NewEnhancer(EnhancerConfig{EnhancedMode: C.DNSMapping})
	ip := netip.MustParseAddr("8.8.8.8")
	recordDNSHostMapping(h.mapping, ip, "site.com", "dns", 2000, 1000, false, "one.net", "capture")
	recordDNSHostMapping(h.mapping, ip, "SITE.COM.", "dns", 3000, 1500, false, "two.net", "capture")
	record, _ := h.mapping.Get(ip)
	for _, c := range []struct {
		at    int64
		alias string
	}{{1501, ""}, {2000, "two.net"}, {3000, ""}} {
		if got := mappingRecordEvidence(record, c.at); got.TerminalCNAME != c.alias || got.Host != "SITE.COM." {
			t.Fatal(c, got)
		}
	}
}
