package mihomo

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"net"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/metacubex/mihomo/tunnel/statistic"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/routing"
)

type scopedUDPSettlementOrigin struct {
	pc       *net.UDPConn
	received chan []byte
	release  chan struct{}
	once     sync.Once
	requests atomic.Int64
}

func newScopedUDPSettlementOrigin(t *testing.T) *scopedUDPSettlementOrigin {
	t.Helper()
	pc, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	o := &scopedUDPSettlementOrigin{pc: pc, received: make(chan []byte, 1), release: make(chan struct{})}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			body := make([]byte, 65536)
			n, peer, err := pc.ReadFromUDP(body)
			if err != nil {
				return
			}
			sequence := o.requests.Add(1)
			if sequence == 1 {
				o.received <- append([]byte(nil), body[:n]...)
				<-o.release
			}
			_, _ = pc.WriteToUDP(append([]byte("SETTLED:"), body[:n]...), peer)
		}
	}()
	t.Cleanup(func() { o.once.Do(func() { close(o.release) }); _ = pc.Close(); <-done })
	return o
}

type scopedUDPSettlementActual struct {
	f           enhancementGrantNativeFixture
	collection  *ScopedEnhancementExecutionCollection
	learner     *appservice.RuntimeEnhancementTargetLearner
	relay       *scopedUDPRelayFixture
	origin      *scopedUDPSettlementOrigin
	association *tunnel.RouteScopedUDPAssociation
	pc          C.PacketConn
	packet      *scopedIngressPacket
	body        []byte
}

// The origin gate is AFTER a real native association/WriteTo, never before
// selection/admission. Neither a receipt nor a permission is hand-constructed.
func scopedUDPSettlementStart(t *testing.T, nonce uint64) *scopedUDPSettlementActual {
	t.Helper()
	f, planning, relay, _, _, _, destination := scopedUDPActualLab(t, "udp4")
	origin := newScopedUDPSettlementOrigin(t)
	relay.mu.Lock()
	relay.allowed[net.JoinHostPort(destination.String(), "80")] = origin.pc.LocalAddr().(*net.UDPAddr)
	relay.mu.Unlock()
	ordinal := uint32(0)
	collection, learner := scopedMigrationInstall(t, f, planning, &ordinal, nonce)
	local, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = local.Close() })
	body := bytes.Repeat([]byte("actual native datagram settled once\n"), 64)
	packet := &scopedIngressPacket{payload: body, local: local.LocalAddr(), reply: make(chan []byte, 1), dropped: make(chan struct{})}
	tunnel.Tunnel.HandleUDPPacket(packet, &C.Metadata{Type: C.INNER, NetWork: C.UDP, Host: "scope.example", DstIP: destination, DstPort: 80})
	select {
	case got := <-origin.received:
		if sha256.Sum256(got) != sha256.Sum256(body) {
			t.Fatal("origin received an incomplete business datagram")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("real native association did not send to the gated origin")
	}
	var association *tunnel.RouteScopedUDPAssociation
	scopedTCPOutcomeQueue.mu.Lock()
	for a, item := range scopedTCPOutcomeQueue.udpPending {
		if item.session.lease == collection.private.core.Leases()[0] {
			association = a
			break
		}
	}
	scopedTCPOutcomeQueue.mu.Unlock()
	if association == nil || association.MatchedOutcome() != nil || !association.NativeCurrent() {
		t.Fatal("real pre-reply native custody/reservation absent")
	}
	// A normal datagram has pinned the actual socket. No further allocation
	// can use its selection, but the genuine association must still learn.
	ticket, ok := association.SelectionTicket().(*appservice.RuntimeEnhancementTargetSelectionTicket)
	if !ok || ticket.SelectionPending() || !ticket.Current() {
		t.Fatal("pinned association needs observation custody without a pending allocation")
	}
	var actual C.PacketConn
	statistic.DefaultManager.Range(func(tracker statistic.Tracker) bool {
		m := tracker.Info().Metadata
		if m != nil && m.NetWork == C.UDP && m.Host == "scope.example" && m.DstPort == 80 {
			if m.RouteSelectionBasis != "fallback" || m.RouteDirectRaced || m.RouteServerHelloUS != 0 || m.RouteCandidateCount < 1 {
				t.Errorf("UDP lost rank or claimed a TLS comparison: basis=%q count=%d race=%t", m.RouteSelectionBasis, m.RouteCandidateCount, m.RouteDirectRaced)
			}
			if upstream, ok := tracker.(interface{ Upstream() any }); ok {
				actual, _ = upstream.Upstream().(C.PacketConn)
			}
		}
		return true
	})
	if actual == nil {
		t.Fatal("exact original real native pc not retained by tracker")
	}
	return &scopedUDPSettlementActual{f: f, collection: collection, learner: learner, relay: relay, origin: origin,
		association: association, pc: actual, packet: packet, body: body}
}

func (a *scopedUDPSettlementActual) releaseReply(t *testing.T) *tunnel.RouteScopedUDPOutcome {
	t.Helper()
	a.origin.once.Do(func() { close(a.origin.release) })
	select {
	case got := <-a.packet.reply:
		if !bytes.Equal(got, append([]byte("SETTLED:"), a.body...)) {
			t.Fatal("actual complete reply/hash changed")
		}
	case <-time.After(time.Second):
		t.Fatal("real origin reply did not complete while observation was busy")
	}
	select {
	case <-a.packet.dropped:
	case <-time.After(time.Second):
		t.Fatal("actual business packet ownership not settled")
	}
	original := a.association.MatchedOutcome()
	if original == nil || original.Facts().UploadBytes != uint64(len(a.body)) || original.Facts().DownloadBytes != uint64(len(a.body)+8) {
		t.Fatal("actual matched opaque receipt missing/wrong bytes")
	}
	return original
}

func scopedUDPSettlementDrainExact(t *testing.T, original *tunnel.RouteScopedUDPOutcome) *ScopedEnhancementUDPOutcome {
	t.Helper()
	rows := DrainScopedEnhancementUDPOutcomes(64)
	if len(rows) != 1 {
		t.Fatalf("exact original matched receipt drain count=%d want1", len(rows))
	}
	w, ok := rows[0].(*ScopedEnhancementUDPOutcome)
	if !ok || w.native != original || w.native.Association().MatchedOutcome() != original || !w.Current() ||
		!w.DatagramObservationPending() || w.TerminalObservationRetryUntilUnixMS() != original.Facts().ObservedAtUnixMS+500 {
		t.Fatal("original receipt/pointer/deadline was replaced or pre-ACKed")
	}
	return w
}

func TestScopedUDPSettlementActualMatchedCloseAndContendedObserver(t *testing.T) {
	for _, lock := range []string{"queue", "operations"} {
		t.Run(lock, func(t *testing.T) {
			a := scopedUDPSettlementStart(t, 50401)
			if lock == "queue" {
				scopedTCPOutcomeQueue.mu.Lock()
			} else {
				operations.Lock()
			}
			var unlockOnce sync.Once
			unlock := func() {
				unlockOnce.Do(func() {
					if lock == "queue" {
						scopedTCPOutcomeQueue.mu.Unlock()
					} else {
						operations.Unlock()
					}
				})
			}
			t.Cleanup(unlock)
			original := a.releaseReply(t)
			frozen := original.Facts()
			// Only the actual original pc is closed, AFTER complete matched reply.
			// No new allocation/business retransmission creates the retry fact.
			// The native SOCKS control-close goroutine may already close the UDP
			// fd; accept only that concrete normal-close race, not other errors.
			if err := a.pc.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
				t.Fatal(err)
			}
			if a.association.ClosedAtUnixMS() == 0 || a.association.MatchedOutcome() != original {
				t.Fatal("close lost original matched custody")
			}
			unlock()
			w := scopedUDPSettlementDrainExact(t, original)
			if !reflect.DeepEqual(original.Facts(), frozen) {
				t.Fatal("retry rewrote original time/peer/counters")
			}
			if a.origin.requests.Load() != 1 || a.relay.forwarded.Load() != 1 || a.relay.associations.Load() != 1 {
				t.Fatal("real business datagram/association was replayed")
			}
			result, err := a.learner.Ingest(context.Background(), []appservice.RuntimeEnhancementTargetOutcomeWitness{w})
			if err != nil || result.Accepted != 1 || result.Ignored != 0 || w.DatagramObservationPending() || !w.settled.Load() {
				t.Fatal("durable exact private ACK missing", result, err)
			}
			if health, ok := a.learner.Read(w.Lease(), w.Facts().Query, time.Now().UnixMilli()); !ok || len(health.Health) != 1 || health.Health[0].Health.State != routing.PathHealthHealthy || health.Health[0].Health.ConnectLatencyP50MS != 0 || health.Trial != nil {
				t.Fatal("real ACK fabricated RTT/transfer or lost availability", health)
			}
			duplicate, err := a.learner.Ingest(context.Background(), []appservice.RuntimeEnhancementTargetOutcomeWitness{w})
			if err != nil || duplicate.Accepted != 0 || duplicate.Ignored != 1 || a.origin.requests.Load() != 1 || a.association.MatchedOutcome() != original {
				t.Fatal("exact authenticated duplicate repeated evidence/business", duplicate, err)
			}
			t.Logf("actual native pc matched+closed during %s contention, retained same pointer/ObservedAt=%d/bytes%d/%d, durable ACK and exactduplicate, one origin request", lock, frozen.ObservedAtUnixMS, frozen.UploadBytes, frozen.DownloadBytes)
		})
	}
}

func TestScopedUDPSettlementActualInvalidSourceCannotACKOrCloseHeldTransport(t *testing.T) {
	for _, invalid := range []string{"public_revoke", "native_dns_context_replacement"} {
		t.Run(invalid, func(t *testing.T) {
			a := scopedUDPSettlementStart(t, 50402)
			operations.Lock()
			var unlockOnce sync.Once
			unlock := func() { unlockOnce.Do(func() { operations.Unlock() }) }
			t.Cleanup(unlock)
			original := a.releaseReply(t)
			frozen := original.Facts()
			unlock()
			w := scopedUDPSettlementDrainExact(t, original)
			if invalid == "public_revoke" {
				scopedUDPActualRevoke(t, a.f, w.Lease())
			} else {
				operations.Lock()
				source := dnsCapture.source
				request := dnsCaptureInstall{ExpectedRuntimeToken: dnsRuntimeToken, ExpectedSystemDNSPublicationToken: dnsSystemDNSPublicationToken}
				operations.Unlock()
				source.CaptureID = ""
				source.NetworkGeneration++
				source.DNSEpoch++
				source.NetworkContextID = "dns-network-v1:7:4"
				source.DNSContextID = "dns-network-v1:7:4:dns:3"
				request.Source = source
				encoded, err := json.Marshal(request)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := InstallDNSCaptureContextJSON(string(encoded)); err != nil {
					t.Fatal("actual Native DNS context replacement", err)
				}
			}
			if w.Current() {
				t.Fatal("invalid current source/lease retained observation authority")
			}
			result, _ := a.learner.Ingest(context.Background(), []appservice.RuntimeEnhancementTargetOutcomeWitness{w})
			if result.Accepted != 0 || w.settled.Load() || !reflect.DeepEqual(original.Facts(), frozen) || a.association.ClosedAtUnixMS() != 0 {
				t.Fatal("invalid source ACKed, rewrote receipt or closed held transport", result)
			}
			if _, ok := a.learner.Read(w.Lease(), w.Facts().Query, time.Now().UnixMilli()); ok {
				t.Fatal("invalid source revived current target health")
			}
			// Existing admitted transport remains usable; source invalidation is
			// not a new dial permit and cannot create a new learning receipt.
			destination := w.native.Facts().RequestedAddress
			address, err := net.ResolveUDPAddr("udp", net.JoinHostPort(destination, "80"))
			if err != nil {
				t.Fatal(err)
			}
			second := []byte("held admitted socket still completes without new authority")
			if n, err := a.pc.WriteTo(second, address); err != nil || n != len(second) {
				t.Fatal("held actual socket was closed/re-routed by observation rejection", n, err)
			}
			select {
			case got := <-a.packet.reply:
				if !bytes.Equal(got, append([]byte("SETTLED:"), second...)) {
					t.Fatal("held actual reply changed")
				}
			case <-time.After(time.Second):
				t.Fatal("held actual transport did not complete after source loss")
			}
			if a.origin.requests.Load() != 2 || a.relay.associations.Load() != 1 || a.association.MatchedOutcome() != original || w.settled.Load() {
				t.Fatal("source loss replayed/reallocated or minted new ACK")
			}
		})
	}
}
