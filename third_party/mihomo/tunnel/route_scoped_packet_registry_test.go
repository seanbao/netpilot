package tunnel

import (
	"encoding/json"
	"fmt"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"testing"

	C "github.com/metacubex/mihomo/constant"
)

// These are registry/shape negative controls only, not real UDP execution or
// Core consent evidence. Socket/permission positives live in mobile's actual lab.
type scopedUDPRegistryPacket struct{ local *net.UDPAddr }

func (*scopedUDPRegistryPacket) Data() []byte                            { return nil }
func (p *scopedUDPRegistryPacket) LocalAddr() net.Addr                   { return p.local }
func (*scopedUDPRegistryPacket) Drop()                                   {}
func (*scopedUDPRegistryPacket) WriteBack([]byte, net.Addr) (int, error) { return 0, nil }

func scopedUDPRegistryIsolate(t *testing.T) {
	t.Helper()
	routeScopedUDPAssociations.Lock()
	previous, counts := routeScopedUDPAssociations.entries, routeScopedUDPAssociations.bySource
	routeScopedUDPAssociations.bySource = make(map[string]int)
	routeScopedUDPAssociations.entries = make(map[routeScopedUDPSlot]*routeScopedUDPEntry)
	routeScopedUDPAssociations.Unlock()
	t.Cleanup(func() {
		routeScopedUDPAssociations.Lock()
		for _, e := range routeScopedUDPAssociations.entries {
			if e.sender != nil {
				e.sender.Close()
			}
		}
		routeScopedUDPAssociations.entries, routeScopedUDPAssociations.bySource = previous, counts
		routeScopedUDPAssociations.Unlock()
	})
}

func TestRouteScopedUDPRegistryDuplicateCreatorAndCloseDeleteABA(t *testing.T) {
	scopedUDPRegistryIsolate(t)
	slot := routeScopedUDPSlot{source: "127.0.0.1:30001", host: "a.example", originalIP: "198.51.100.10", port: 443, ingress: C.INNER}
	var wg sync.WaitGroup
	var created atomic.Int64
	retained := make(chan *routeScopedUDPEntry, 32)
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			e := &routeScopedUDPEntry{slot: slot, sender: newPacketSender()}
			result, won := retainRouteScopedUDPEntry(e)
			if won {
				created.Add(1)
			} else {
				e.sender.Close()
			}
			retained <- result
		}()
	}
	wg.Wait()
	close(retained)
	var original *routeScopedUDPEntry
	for e := range retained {
		if original == nil {
			original = e
		}
		if e != original {
			t.Fatal("duplicate creator published a second slot")
		}
	}
	if original == nil || created.Load() != 1 {
		t.Fatal("one slot creator was not retained", created.Load())
	}
	original.remove()
	replacement := &routeScopedUDPEntry{slot: slot, sender: newPacketSender()}
	if e, won := retainRouteScopedUDPEntry(replacement); !won || e != replacement {
		t.Fatal("closed slot could not be replaced")
	}
	original.remove() // delayed old close must not delete the new generation.
	routeScopedUDPAssociations.Lock()
	current := routeScopedUDPAssociations.entries[slot]
	routeScopedUDPAssociations.Unlock()
	if current != replacement || replacement.closed.Load() {
		t.Fatal("old close deleted/revoked a replacement slot")
	}
	original.sender.Close()
	replacement.remove()
	replacement.sender.Close()
}

func TestRouteScopedUDPStableSlotSeparatesActualTargetsAndTransport(t *testing.T) {
	packet := &scopedUDPRegistryPacket{local: &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 30002}}
	base := &C.Metadata{Type: C.INNER, NetWork: C.UDP, Host: "A.Example.", DstIP: netip.MustParseAddr("198.51.100.10"), DstPort: 443}
	slot, ok := routeScopedUDPPacketSlot(C.NewPacketAdapter(packet, base))
	if !ok {
		t.Fatal("valid stable slot rejected")
	}
	for _, name := range []string{"host", "shared-ip-host", "ip", "port", "family", "ingress", "special-proxy"} {
		t.Run(name, func(t *testing.T) {
			m := base.Clone()
			switch name {
			case "host", "shared-ip-host":
				m.Host = "b.example"
			case "ip":
				m.DstIP = netip.MustParseAddr("198.51.100.11")
			case "port":
				m.DstPort = 80
			case "family":
				m.DstIP = netip.MustParseAddr("2001:db8::10")
			case "ingress":
				m.Type = C.TUN
			case "special-proxy":
				m.SpecialProxy = "different-owner"
			}
			other, valid := routeScopedUDPPacketSlot(C.NewPacketAdapter(packet, m))
			if !valid || other == slot {
				t.Fatal("another target/transport can borrow stable slot")
			}
		})
	}
	recapture := base.Clone()
	recapture.RouteTargetDNSValidUntilUnixMS = 1234
	if other, valid := routeScopedUDPPacketSlot(C.NewPacketAdapter(packet, recapture)); !valid || other != slot {
		t.Fatal("fresh DNS deadline renamed an existing association slot")
	}
	tcp := base.Clone()
	tcp.NetWork = C.TCP
	if _, valid := routeScopedUDPPacketSlot(C.NewPacketAdapter(packet, tcp)); valid {
		t.Fatal("TCP claimed a UDP association slot")
	}
	// No actor/native socket custody behind copied facts: it stays unavailable.
	o := &RouteScopedUDPOutcome{association: &RouteScopedUDPAssociation{}, matched: true, facts: RouteScopedUDPOutcomeFacts{
		Kind: "datagram_bidirectional", UploadBytes: 1, DownloadBytes: 1}}
	if o.Current() || o.MatchedBidirectional() || o.Claim() {
		t.Fatal("DTO bytes minted actual bidirectional authority")
	}
	if _, err := json.Marshal(o); err == nil {
		t.Fatal("opaque native outcome serialized")
	}
}

func TestRouteScopedUDPRegistryCapacityAndNativeReadReferenceDeleteABA(t *testing.T) {
	scopedUDPRegistryIsolate(t)
	for i := 0; i < MaxRouteScopedUDPAssociations; i++ {
		e := &routeScopedUDPEntry{slot: routeScopedUDPSlot{source: fmt.Sprint(i)}, sender: newPacketSender()}
		if _, created := retainRouteScopedUDPEntry(e); !created {
			t.Fatal("registry rejected within fixed bound")
		}
	}
	overflow := &routeScopedUDPEntry{slot: routeScopedUDPSlot{source: "overflow"}, sender: newPacketSender()}
	defer overflow.sender.Close()
	if e, created := retainRouteScopedUDPEntry(overflow); e != nil || created {
		t.Fatal("bounded registry grew beyond limit")
	}
	old, replacement := newPacketSender(), newPacketSender()
	defer old.Close()
	defer replacement.Close()
	key := "native-reference-aba-test"
	routeNativeUDPSourceRecords.Lock()
	prior, existed := routeNativeUDPSourceRecords.rows[key]
	routeNativeUDPSourceRecords.rows[key] = routeNativeUDPSource{sender: replacement}
	routeNativeUDPSourceRecords.Unlock()
	t.Cleanup(func() {
		routeNativeUDPSourceRecords.Lock()
		if existed {
			routeNativeUDPSourceRecords.rows[key] = prior
		} else {
			delete(routeNativeUDPSourceRecords.rows, key)
		}
		routeNativeUDPSourceRecords.Unlock()
	})
	forgetRouteNativeUDPSource(key, old)
	routeNativeUDPSourceRecords.Lock()
	current, found := routeNativeUDPSourceRecords.rows[key]
	routeNativeUDPSourceRecords.Unlock()
	if !found || current.sender != replacement {
		t.Fatal("old native close deleted a new read-only reference")
	}
	forgetRouteNativeUDPSource(key, replacement)
	routeNativeUDPSourceRecords.Lock()
	_, found = routeNativeUDPSourceRecords.rows[key]
	routeNativeUDPSourceRecords.Unlock()
	if found {
		t.Fatal("exact native close retained stale read-only reference")
	}
}

func TestRouteScopedUDPSourceCountsStayExactAcrossRetirement(t *testing.T) {
	scopedUDPRegistryIsolate(t)
	add := func(host string, scoped bool) *routeScopedUDPEntry {
		e := &routeScopedUDPEntry{slot: routeScopedUDPSlot{source: "shared", host: host}, sender: newPacketSender()}
		if scoped {
			e.actor = &routeScopedProxy{}
		}
		if _, won := retainRouteScopedUDPEntry(e); !won {
			t.Fatal("slot not admitted", host)
		}
		t.Cleanup(func() { e.remove(); e.sender.Close() })
		return e
	}
	assert := func(want int) {
		t.Helper()
		routeScopedUDPAssociations.Lock()
		defer routeScopedUDPAssociations.Unlock()
		got, ok := routeScopedUDPAssociations.bySource["shared"]
		if got != want || ok != (want != 0) || routeScopedUDPAssociations.bySource["other"] != 0 {
			t.Fatal("source index", routeScopedUDPAssociations.bySource)
		}
	}
	a := add("one", true)
	b := add("two", true)
	add("ordinary", false)
	assert(2)
	a.remove()
	assert(1)
	add("one", true)
	a.remove()
	assert(2)
	CloseRouteScopedUDPAssociations()
	assert(0)
	add("two", true)
	b.remove()
	assert(1)
}
