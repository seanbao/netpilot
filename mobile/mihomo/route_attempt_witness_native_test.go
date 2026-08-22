package mihomo

import (
	"encoding/json"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/metacubex/mihomo/tunnel"
)

func TestOrdinaryRouteAttemptWitnessActualDirectUDPNativeSourceBatchAndACK(t *testing.T) {
	buffer, err := newRouteAttemptObservationBuffer(512)
	if err != nil {
		t.Fatal(err)
	}
	if err = tunnel.SetRouteAttemptWitnessObserver(buffer.offerWitness); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tunnel.SetRouteAttemptWitnessObserver(routeAttemptObservations.offerWitness) })
	socks := newScopedSOCKSFixture(t)
	yaml := strings.Replace(scopedSOCKSYAML(t, socks), "  - DOMAIN,direct.example,DIRECT", "  - DOMAIN,ordinary.example,DIRECT", 1)
	f := newEnhancementGrantNativeFixtureWithYAML(t, yaml)
	_ = scopedEnhancementDNSPlanning(t, f) // real native owner/DNS fixture, no grant
	scopedMigrationIngress(t)
	server, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	done := make(chan struct{})
	go func() {
		defer close(done)
		p := make([]byte, 256)
		n, peer, e := server.ReadFrom(p)
		if e == nil {
			_, _ = server.WriteTo(p[:n], peer)
		}
	}()
	front := scopedUDPActualIngress(t, "ordinary.example", server.LocalAddr().(*net.UDPAddr).AddrPort())
	client, err := net.Dial("udp4", front.LocalAddr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	_ = client.SetDeadline(time.Now().Add(3 * time.Second))
	payload := []byte("actual ordinary DIRECT no enhancement grant")
	if _, err = client.Write(payload); err != nil {
		t.Fatal(err)
	}
	p := make([]byte, 256)
	n, err := client.Read(p)
	if err != nil || string(p[:n]) != string(payload) {
		t.Fatal("actual original body", err)
	}
	<-done
	w, err := buffer.readWitness(128)
	if err != nil || w == nil {
		t.Fatal("real original pending witness", err)
	}
	if !w.Authentic() || !w.NativeCurrent() {
		t.Fatal("actual private source/owner custody unknown")
	}
	var matched bool
	for _, row := range w.Rows() {
		facts := row.Facts()
		source := row.SourceFacts()
		if !row.Authentic() || source.OriginalAdapter != "DIRECT" || source.MatchReference == "" || source.ContextIdentitySHA256 == "" {
			t.Fatal("auth/source missing", source)
		}
		if facts.Stage == "settled" && facts.Disposition == "bidirectional_datagram" {
			x, ok := row.MatchedDatagram()
			if !ok || x.PeerIP != "127.0.0.1" || x.PeerPort != uint16(server.LocalAddr().(*net.UDPAddr).Port) || x.SentBytes != uint64(len(payload)) || x.ReceivedBytes != uint64(len(payload)) {
				t.Fatal("actual exact UDP peer/byte proof", x, ok)
			}
			matched = true
		}
	}
	if !matched || socks.tcpConnects.Load() != 0 {
		t.Fatal("matched DIRECT absent or proxy used")
	}
	if _, err = json.Marshal(w); err == nil {
		t.Fatal("batch serialized authority")
	}
	var literal RouteAttemptObservationBatchWitness
	copyValue := *w
	if literal.Authentic() || copyValue.Authentic() || json.Unmarshal([]byte(`{}`), &literal) == nil {
		t.Fatal("literal/JSON/value copy minted batch")
	}
	first := w.Facts()
	first.Entries[0].Observation.Host = "forged.example"
	if w.Facts().Entries[0].Observation.Host == "forged.example" {
		t.Fatal("public facts aliases private pending")
	}
	w2, err := buffer.readWitness(1)
	if err != nil || w2.pending != w.pending || w2.Facts().BatchToken != w.Facts().BatchToken {
		t.Fatal("read renewed original pending batch", err)
	}
	wrong := testRouteAttemptAck(w.Facts())
	wrong.BatchToken += "wrong"
	if _, err = buffer.ack(wrong); err == nil || !w.NativeCurrent() {
		t.Fatal("wrong ack consumed exact batch")
	}
	if _, err = buffer.ack(testRouteAttemptAck(w.Facts())); err != nil || w.NativeCurrent() {
		t.Fatal("ACK did not retire original pending witness", err)
	}
	if result, err := buffer.ack(testRouteAttemptAck(w.Facts())); err != nil || !result.Replayed {
		t.Fatal("exact ACK replay", result, err)
	}
}

func TestOrdinaryRouteAttemptWitnessDTOOfferCannotAuthenticate(t *testing.T) {
	b, err := newRouteAttemptObservationBuffer(4)
	if err != nil {
		t.Fatal(err)
	}
	b.offer(testRouteAttemptEvent("raw-diagnostic-only"))
	w, err := b.readWitness(2)
	if err != nil || w == nil {
		t.Fatal(err)
	}
	if w.Authentic() || w.NativeCurrent() || w.Rows()[0] != nil {
		t.Fatal("JSON/value metadata minted original source")
	}
	if len(w.Facts().Entries) != 1 {
		t.Fatal("diagnostic compatibility lost")
	}
}
