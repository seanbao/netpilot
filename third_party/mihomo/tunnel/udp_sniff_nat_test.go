package tunnel

import (
	"bytes"
	"context"
	"net"
	"sync"
	"testing"
	"time"

	N "github.com/metacubex/mihomo/common/net"
	"github.com/metacubex/mihomo/common/utils"
	"github.com/metacubex/mihomo/component/sniffer"
	"github.com/metacubex/mihomo/component/trie"
	C "github.com/metacubex/mihomo/constant"
	snifferTypes "github.com/metacubex/mihomo/constant/sniffer"
	"github.com/metacubex/mihomo/tunnel/statistic"
)

type sniffNATProxy struct{ C.Proxy }

func (*sniffNATProxy) Name() string                     { return "DIRECT" }
func (*sniffNATProxy) Type() C.AdapterType              { return C.Direct }
func (p *sniffNATProxy) Adapter() C.ProxyAdapter        { return p }
func (*sniffNATProxy) Unwrap(*C.Metadata, bool) C.Proxy { return nil }
func (*sniffNATProxy) ListenPacketContext(context.Context, *C.Metadata) (C.PacketConn, error) {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		return nil, err
	}
	return &sniffNATConn{EnhancePacketConn: N.NewEnhancePacketConn(conn)}, nil
}

type sniffNATConn struct{ N.EnhancePacketConn }

func (*sniffNATConn) Chains() C.Chain                               { return C.Chain{"DIRECT"} }
func (*sniffNATConn) ProviderChains() C.Chain                       { return nil }
func (*sniffNATConn) AppendToChains(C.ProxyAdapter)                 {}
func (*sniffNATConn) RemoteDestination() string                     { return "" }
func (*sniffNATConn) ResolveUDP(context.Context, *C.Metadata) error { return C.ErrNotSupport }

type sniffNATReply struct {
	data []byte
	peer string
	key  string
}

type sniffNATPacket struct {
	local   net.Addr
	ingress *net.UDPConn
	payload []byte
	reply   chan sniffNATReply
	dropped chan struct{}
}

func (p *sniffNATPacket) LocalAddr() net.Addr { return p.local }
func (p *sniffNATPacket) Data() []byte        { return p.payload }
func (p *sniffNATPacket) Drop()               { close(p.dropped) }
func (p *sniffNATPacket) WriteBack(data []byte, peer net.Addr) (int, error) {
	return p.WriteBackForNATKey(data, peer, "")
}
func (p *sniffNATPacket) WriteBackForNATKey(data []byte, peer net.Addr, key string) (int, error) {
	n, err := p.ingress.WriteTo(data, p.local)
	p.reply <- sniffNATReply{bytes.Clone(data), peer.String(), key}
	return n, err
}

func TestUDPSniffPreservesOrdinaryNATAndIsolatesMatchingDestinations(t *testing.T) {
	allocated := make(map[int]bool)
	listen := func(ip string) *net.UDPConn {
		t.Helper()
		for {
			conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP(ip)})
			if err != nil {
				t.Fatal(err)
			}
			port := conn.LocalAddr().(*net.UDPAddr).Port
			if allocated[port] {
				_ = conn.Close()
				continue
			}
			allocated[port] = true
			t.Cleanup(func() { _ = conn.Close() })
			return conn
		}
	}
	client := listen("127.0.0.1")
	ingress := listen("127.0.0.1")
	origins := []*net.UDPConn{listen("127.0.0.1"), listen("127.0.0.2"), listen("127.0.0.1"), listen("127.0.0.2")}
	var quicPorts, tlsPorts utils.IntRanges[uint16]
	for i, origin := range origins {
		port := origin.LocalAddr().(*net.UDPAddr).AddrPort().Port()
		ports := &tlsPorts
		if i >= 2 {
			ports = &quicPorts
		}
		*ports = append(*ports, utils.NewRange(port, port))
	}
	force := trie.New[struct{}]()
	if err := force.Insert("sniff.example", struct{}{}); err != nil {
		t.Fatal(err)
	}
	dispatcher, err := sniffer.NewDispatcher(&sniffer.Config{Enable: true, ParsePureIp: true, ForceDomain: []C.DomainMatcher{force.NewDomainSet()},
		Sniffers: map[snifferTypes.Type]sniffer.SnifferConfig{snifferTypes.TLS: {Ports: tlsPorts}, snifferTypes.QUIC: {Ports: quicPorts}}})
	if err != nil {
		t.Fatal(err)
	}
	oldDispatcher, oldEnabled, oldStatus := snifferDispatcher, sniffingEnable, Status()
	oldProxies, oldProviders, oldMode, oldProbe := Proxies(), Providers(), Mode(), scopedUDPLaneProbe.Load()
	t.Cleanup(func() {
		configMux.Lock()
		snifferDispatcher, sniffingEnable = oldDispatcher, oldEnabled
		configMux.Unlock()
		status.Store(oldStatus)
		UpdateProxies(oldProxies, oldProviders)
		SetMode(oldMode)
		scopedUDPLaneProbe.Store(oldProbe)
	})
	UpdateProxies(map[string]C.Proxy{"DIRECT": &sniffNATProxy{}}, nil)
	UpdateSniffer(dispatcher)
	SetMode(Direct)
	SetRouteScopedUDPLaneProbe(nil)
	OnRunning()

	source := client.LocalAddr().String()
	knownKeys := map[string]bool{source: true}
	t.Cleanup(func() {
		statistic.DefaultManager.Range(func(tracker statistic.Tracker) bool {
			for _, origin := range origins {
				if tracker.Info().Metadata.AddrPort() == origin.LocalAddr().(*net.UDPAddr).AddrPort() {
					_ = tracker.Close()
				}
			}
			return true
		})
		for deadline := time.Now().Add(time.Second); ; {
			settled := true
			for key := range knownKeys {
				_, _, exists := natTable.LoadNativeSource(key)
				settled = settled && !exists
			}
			routeScopedUDPAssociations.Lock()
			for slot := range routeScopedUDPAssociations.entries {
				settled = settled && slot.source != source
			}
			routeScopedUDPAssociations.Unlock()
			if settled {
				break
			}
			if time.Now().After(deadline) {
				t.Error("UDP senders did not settle")
				break
			}
			time.Sleep(time.Millisecond)
		}
	})

	for _, i := range []int{0, 1, 2, 3, 0} {
		origin := origins[i]
		peer := origin.LocalAddr().(*net.UDPAddr).AddrPort()
		payload := []byte{byte(i), 0x42}
		_ = client.SetDeadline(time.Now().Add(2 * time.Second))
		_ = ingress.SetReadDeadline(time.Now().Add(time.Second))
		if _, err := client.WriteTo(payload, ingress.LocalAddr()); err != nil {
			t.Fatal(err)
		}
		data := make([]byte, 64)
		n, local, err := ingress.ReadFromUDP(data)
		if err != nil || local.String() != source || !bytes.Equal(data[:n], payload) {
			t.Fatalf("ingress lost the reused client's datagram: %v", err)
		}
		packet := &sniffNATPacket{local: local, ingress: ingress, payload: bytes.Clone(data[:n]),
			reply: make(chan sniffNATReply, 1), dropped: make(chan struct{})}
		metadata := &C.Metadata{Type: C.INNER, NetWork: C.UDP, DstIP: peer.Addr(), DstPort: peer.Port()}
		if got := dispatcher.RequiresUDPSniff(metadata, ""); got != (i >= 2) {
			t.Fatalf("UDP packet matched the wrong sniffer at %s", peer)
		}
		if got := dispatcher.RequiresUDPSniff(metadata, "sniff.example"); got != (i >= 2) {
			t.Fatalf("forced domain bypassed the configured UDP ports at %s", peer)
		}
		handleUDPConn(C.NewPacketAdapter(packet, metadata))
		_ = origin.SetReadDeadline(time.Now().Add(time.Second))
		n, from, err := origin.ReadFromUDP(data)
		if err != nil || !bytes.Equal(data[:n], packet.payload) {
			t.Fatalf("reused source lost datagram to %s: %v", peer, err)
		}
		if _, err := origin.WriteToUDP(data[:n], from); err != nil {
			t.Fatal(err)
		}
		got := scopedQUICFixtureTake(t, packet.reply)
		if !bytes.Equal(got.data, packet.payload) || got.peer != peer.String() {
			t.Fatalf("wrong reply from %s: %+v", peer, got)
		}
		n, _, err = client.ReadFromUDP(data)
		if err != nil || !bytes.Equal(data[:n], payload) {
			t.Fatalf("reused client lost the reply from %s: %v", peer, err)
		}
		if i >= 2 {
			if got.key == "" || knownKeys[got.key] {
				t.Fatal("sniffed destination reused a different NAT entry")
			}
			knownKeys[got.key] = true
		} else if got.key != "" {
			t.Fatal("ordinary forwarding used a sniffed NAT entry")
		}
		scopedQUICFixtureTake(t, packet.dropped)
	}
}

func TestUDPPacketSenderCloseSettlesConcurrentPackets(t *testing.T) {
	for cycle := 0; cycle < 25; cycle++ {
		sender := newPacketSender()
		packets := make([]*sniffNATPacket, 32)
		start := make(chan struct{})
		var workers sync.WaitGroup
		for i := range packets {
			packet := &sniffNATPacket{local: &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 1234}, dropped: make(chan struct{})}
			packets[i] = packet
			workers.Add(1)
			go func() {
				defer workers.Done()
				<-start
				sender.Send(C.NewPacketAdapter(packet, &C.Metadata{}))
			}()
		}
		close(start)
		sender.Close()
		workers.Wait()
		for _, packet := range packets {
			select {
			case <-packet.dropped:
			default:
				t.Fatal("packet remained queued after sender closed")
			}
		}
	}
}
