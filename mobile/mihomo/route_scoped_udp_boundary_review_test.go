package mihomo

import (
	"bytes"
	"context"
	"crypto/sha256"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/metacubex/mihomo/component/fakeip"
	"github.com/metacubex/mihomo/component/resolver"
	componentSniffer "github.com/metacubex/mihomo/component/sniffer"
	"github.com/metacubex/mihomo/component/trie"
	C "github.com/metacubex/mihomo/constant"
	snifferTypes "github.com/metacubex/mihomo/constant/sniffer"
	"github.com/metacubex/mihomo/dns"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/metacubex/mihomo/tunnel/statistic"
)

// Independent current boundary review. These cases intentionally retain the
// required original-rule/target isolation assertions; a real wrong-lane reply
// is a failure, not an expected success or an authorization substitute.
func TestScopedUDPBoundaryReviewActualOriginalPolicyAndRawMapping(t *testing.T) {
	t.Run("probe_cleared_new_target_must_use_its_original_root", func(t *testing.T) {
		f, planning, a, b, originA, originB, destination := scopedUDPActualLab(t, "udp4")
		local, err := net.ListenPacket("udp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer local.Close()
		body := []byte("native B remains, cleared scope cannot mask a new original root")
		scopedUDPActualSend(t, local.LocalAddr(), "other.example", destination, body, "B:")
		ordinal := uint32(0)
		collection, _ := scopedMigrationInstall(t, f, planning, &ordinal, 50301)
		// A was never used, so there is no held scoped A security/transport
		// session whose continuation could justify bypassing a new match.
		scopedUDPActualRevoke(t, f, collection.private.core.Leases()[0])
		empty := scopedCollectionCore(t, f, planning)
		if len(empty.Leases()) != 0 || !empty.Current() {
			t.Fatal("public revoke did not issue an empty current cohort")
		}
		if err := ClearScopedEnhancementExecutionCollection(context.Background(), empty, collection); err != nil || !ScopedEnhancementExecutionRegistryEmpty() {
			t.Fatal("actual public-owned clear", err)
		}
		// Native YAML explicitly routes this new target to healthy-alt, not B.
		// A successful B reply would prove a different original root was borrowed.
		got := scopedUDPBoundaryReviewReply(t, local.LocalAddr(), "ungranted-alt.example", destination, body)
		if !bytes.Equal(got, append([]byte("A:"), body...)) || a.associations.Load() != 1 || b.associations.Load() != 1 ||
			originA.requests.Load() != 1 || originB.requests.Load() != 1 {
			t.Errorf("new original root borrowed old native source pc after exact scope clear: actual=%q Aassociations=%d Bassociations=%d originA=%d originB=%d", got, a.associations.Load(), b.associations.Load(), originA.requests.Load(), originB.requests.Load())
		}
	})

	t.Run("active_sniff_cannot_bypass_new_REJECT_on_protected_source", func(t *testing.T) {
		f, planning, a, b, _, originB, destination := scopedUDPActualLab(t, "udp4")
		local, err := net.ListenPacket("udp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer local.Close()
		body := []byte("actual protected source with new blocked target")
		scopedUDPActualSend(t, local.LocalAddr(), "other.example", destination, body, "B:")
		ordinal := uint32(0)
		_, _ = scopedMigrationInstall(t, f, planning, &ordinal, 50302)
		scopedUDPActualSend(t, local.LocalAddr(), "scope.example", destination, body, "A:")
		// Enable a genuine native QUIC sniffer after both sockets are admitted.
		// The new packet has a known explicit REJECT hostname; no successful
		// sniff or a new security session is fabricated by this setup.
		old := tunnel.IsSniffing()
		if old {
			t.Fatal("fixture expects sniff disabled; refusing to replace an unknown pre-existing sniffer configuration")
		}
		dispatcher, err := componentSniffer.NewDispatcher(&componentSniffer.Config{Enable: true, ParsePureIp: true,
			Sniffers: map[snifferTypes.Type]componentSniffer.SnifferConfig{snifferTypes.QUIC: {OverrideDest: false}}})
		if err != nil {
			t.Fatal(err)
		}
		tunnel.UpdateSniffer(dispatcher)
		t.Cleanup(func() {
			disabled, _ := componentSniffer.NewDispatcher(&componentSniffer.Config{Enable: old})
			tunnel.UpdateSniffer(disabled)
		})
		if !tunnel.IsSniffing() || tunnel.RouteScopedUDPAssociationLaneAvailable("") ||
			!tunnel.RouteScopedUDPAssociationLaneAvailable("blocked.example") {
			t.Fatal("actual active native sniff counterfactual missing")
		}
		packet := &scopedIngressPacket{payload: body, local: local.LocalAddr(), reply: make(chan []byte, 1), dropped: make(chan struct{})}
		tunnel.Tunnel.HandleUDPPacket(packet, &C.Metadata{Type: C.INNER, NetWork: C.UDP, Host: "blocked.example", DstIP: destination, DstPort: 80})
		select {
		case <-packet.dropped:
		case <-time.After(time.Second):
			t.Fatal("REJECT ownership did not settle")
		}
		select {
		case got := <-packet.reply:
			t.Errorf("known REJECT bypassed actual match while sniff enabled: reply=%q originB=%d", got, originB.requests.Load())
		case <-time.After(100 * time.Millisecond):
		}
		if originB.requests.Load() != 1 || b.forwarded.Load() != 1 || a.forwarded.Load() != 1 {
			t.Errorf("new blocked business datagram escaped: Borigin=%d Bforwarded=%d Aforwarded=%d", originB.requests.Load(), b.forwarded.Load(), a.forwarded.Load())
		}
	})

	t.Run("recycled_verified_fakeIP_cannot_borrow_old_domain_association", func(t *testing.T) {
		f, planning, a, b, originA, originB, destination := scopedUDPActualLab(t, "udp4")
		pool, err := fakeip.New(fakeip.Options{IPNet: netip.MustParsePrefix("198.18.0.0/16"), Size: 16})
		if err != nil {
			t.Fatal(err)
		}
		oldMapper, oldHosts := resolver.DefaultHostMapper, resolver.DefaultHosts
		mapper := dns.NewEnhancer(dns.EnhancerConfig{EnhancedMode: C.DNSFakeIP, FakeIPPool: pool})
		resolver.DefaultHostMapper = mapper
		// Never mutate the old live Hosts object's trie: restoring its pointer
		// would otherwise retain inserted records and pollute later fixtures.
		resolver.DefaultHosts = resolver.NewHosts(trie.New[resolver.HostValue]())
		t.Cleanup(func() { resolver.DefaultHostMapper, resolver.DefaultHosts = oldMapper, oldHosts })
		// Real host records supply the controlled global SOCKS destination; the
		// fake pool itself supplies an independently verified native reverse map.
		if err := resolver.DefaultHosts.Insert("scope.example", resolver.HostValue{IPs: []netip.Addr{destination}}); err != nil {
			t.Fatal(err)
		}
		if err := resolver.DefaultHosts.Insert("other.example", resolver.HostValue{IPs: []netip.Addr{destination}}); err != nil {
			t.Fatal(err)
		}
		fake := pool.Lookup("scope.example")
		if proof := resolver.FindHostMappingByIP(fake); proof.Host != "scope.example" || proof.Confidence != "current_mapping" || !proof.DestinationIsFakeIP {
			t.Fatal("original real verified reverse mapping missing", proof)
		}
		ordinal := uint32(0)
		_, _ = scopedMigrationInstall(t, f, planning, &ordinal, 50303)
		local, err := net.ListenPacket("udp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer local.Close()
		body := []byte("plain datagram for an independently verified current domain")
		got := scopedUDPBoundaryReviewReply(t, local.LocalAddr(), "", fake, body)
		if !bytes.Equal(got, append([]byte("A:"), body...)) || a.associations.Load() != 1 {
			t.Fatal("original fakeIP scope was not genuinely admitted", string(got))
		}
		if err := pool.FlushFakeIP(); err != nil {
			t.Fatal(err)
		}
		if proof := resolver.FindHostMappingByIP(fake); proof.Host != "scope.example" || proof.Confidence != "current_mapping" || !proof.DestinationIsFakeIP || pool.Lookup("scope.example") != fake {
			t.Fatal("flush recycled active A pin occupancy", proof)
		}
		other := pool.Lookup("other.example")
		proof := resolver.FindHostMappingByIP(other)
		if other == fake || proof.Host != "other.example" || proof.Confidence != "current_mapping" {
			t.Fatal("new B borrowed active A synthetic mapping", fake, other, proof)
		}
		// The same actual source now uses a different independently verified B
		// mapping. Active A must stay on its original pc/exit, not be revoked.
		got = scopedUDPBoundaryReviewReply(t, local.LocalAddr(), "", other, body)
		if !bytes.Equal(got, append([]byte("B:"), body...)) || a.forwarded.Load() != 1 || b.forwarded.Load() != 1 || originA.requests.Load() != 1 || originB.requests.Load() != 1 {
			t.Errorf("current verified B mapping borrowed old domain A private pc: actual=%q Aforwarded=%d Bforwarded=%d originA=%d originB=%d", got, a.forwarded.Load(), b.forwarded.Load(), originA.requests.Load(), originB.requests.Load())
		}
		got = scopedUDPBoundaryReviewReply(t, local.LocalAddr(), "", fake, body)
		if !bytes.Equal(got, append([]byte("A:"), body...)) || a.associations.Load() != 1 || b.associations.Load() != 1 || a.forwarded.Load() != 2 || originA.requests.Load() != 2 {
			t.Fatal("held pinned A session changed pc/exit or replayed", string(got))
		}
		var original statistic.Tracker
		statistic.DefaultManager.Range(func(tr statistic.Tracker) bool {
			m := tr.Info().Metadata
			if m != nil && m.NetWork == C.UDP && m.Host == "scope.example" && m.DstPort == 80 {
				original = tr
			}
			return true
		})
		if original == nil {
			t.Fatal("exact actual A association tracker absent")
		}
		_ = original.Close() // Real pcClose releases its exact pin, not consent/metadata manipulation.
		if err := pool.FlushFakeIP(); err != nil {
			t.Fatal(err)
		}
		recycled := pool.Lookup("other.example")
		if recycled != fake {
			t.Fatal("actual pcClose did not release old A occupancy", recycled, fake)
		}
		proof = resolver.FindHostMappingByIP(recycled)
		if proof.Host != "other.example" || proof.Confidence != "current_mapping" {
			t.Fatal("released address was not genuinely remapped to B", proof)
		}
		got = scopedUDPBoundaryReviewReply(t, local.LocalAddr(), "", recycled, body)
		if !bytes.Equal(got, append([]byte("B:"), body...)) || a.associations.Load() != 1 || b.associations.Load() != 1 || a.forwarded.Load() != 2 || b.forwarded.Load() != 2 || originA.requests.Load() != 2 || originB.requests.Load() != 2 {
			t.Fatal("released same-source/old-synthetic B reused A pc or replayed", string(got))
		}
		for _, origin := range []*scopedUDPEchoFixture{originA, originB} {
			origin.mu.Lock()
			if len(origin.sources) != 2 || origin.sources[0] != origin.sources[1] {
				t.Error("original actual lane source/association changed")
			}
			for _, hash := range origin.sha {
				if hash != sha256.Sum256(body) {
					t.Error("actual origin body/hash changed")
				}
			}
			origin.mu.Unlock()
		}
	})
}

func scopedUDPBoundaryReviewReply(t *testing.T, local net.Addr, host string, destination netip.Addr, body []byte) []byte {
	t.Helper()
	packet := &scopedIngressPacket{payload: append([]byte(nil), body...), local: local, reply: make(chan []byte, 1), dropped: make(chan struct{})}
	tunnel.Tunnel.HandleUDPPacket(packet, &C.Metadata{Type: C.INNER, NetWork: C.UDP, Host: host, DstIP: destination, DstPort: 80})
	select {
	case got := <-packet.reply:
		select {
		case <-packet.dropped:
		case <-time.After(time.Second):
			t.Fatal("actual packet ownership unsettled")
		}
		return got
	case <-time.After(3 * time.Second):
		t.Fatal("actual boundary-review reply missing", host, destination)
	}
	return nil
}
