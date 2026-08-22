package main

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/acceptance/targetlab"
)

// Model a socket close returning while the WriteTo caller is still completing.
// The final report must wait for that successful write's trace entry.
type closingPacketConn struct {
	net.PacketConn
	started, closed, release chan struct{}
	once                     sync.Once
}

func (p *closingPacketConn) WriteTo(b []byte, _ net.Addr) (int, error) {
	close(p.started)
	<-p.release
	return len(b), nil
}

func (p *closingPacketConn) Close() error {
	p.once.Do(func() { close(p.closed) })
	return nil
}

func TestFinalTraceClosesSocketAndWaitsForInflightWrite(t *testing.T) {
	conn := &closingPacketConn{started: make(chan struct{}), closed: make(chan struct{}), release: make(chan struct{})}
	packet := &tracedPacket{PacketConn: conn}
	written := make(chan error, 1)
	go func() { _, err := packet.WriteTo([]byte("late QUIC close packet"), nil); written <- err }()
	<-conn.started
	finished := make(chan []string, 1)
	go func() { hashes, _ := packet.closeAndSnapshot(); finished <- hashes }()
	select {
	case <-conn.closed:
	case <-time.After(time.Second):
		t.Fatal("closing the socket must not wait for the write lock")
	}
	select {
	case hashes := <-finished:
		close(conn.release)
		t.Fatalf("trace returned before the successful write finished: %v", hashes)
	case <-time.After(20 * time.Millisecond):
	}
	close(conn.release)
	if err := <-written; err != nil {
		t.Fatal(err)
	}
	select {
	case hashes := <-finished:
		if !reflect.DeepEqual(hashes, []string{digest([]byte("late QUIC close packet"))}) {
			t.Fatalf("final write missing from trace: %v", hashes)
		}
	case <-time.After(time.Second):
		t.Fatal("final trace did not finish after the write completed")
	}
}

func TestOrdinarySocketClientCompletesUDPAndHTTP3(t *testing.T) {
	lab, err := targetlab.Start(targetlab.Config{ListenIP: "127.0.0.1", AdvertiseIP: "127.0.0.1", EnableExtended: true})
	if err != nil {
		t.Fatal(err)
	}
	defer lab.Close()
	manifest := lab.Manifest()
	path := filepath.Join(t.TempDir(), "manifest.json")
	write := func() {
		data, err := json.Marshal(manifest)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write()
	for _, protocol := range []string{"udp_receipt", "http3_quic"} {
		report, err := run(path, manifest.DNSAddress, "alpha", protocol, "ipv4")
		if err != nil || report["passed"] != true {
			t.Fatalf("%s: %v, %v", protocol, err, report)
		}
		if len(report["responses"].([]map[string]any)) != 2 {
			t.Fatal("two distinct complete requests required")
		}
		if len(report["sent_datagram_sha256"].([]string)) == 0 {
			t.Fatal("actual UDP and QUIC writes must both be traced")
		}
		if report["write_trace_finalized"] != true {
			t.Fatal("actual socket must be closed before publishing its complete write trace")
		}
		assertSourceDatagramCounts(t, lab, report)
	}
	// A different trusted CA must fail before any application receipt is returned.
	other, err := targetlab.Start(targetlab.Config{ListenIP: "127.0.0.1", AdvertiseIP: "127.0.0.1"})
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	manifest.CA = other.Manifest().CA
	write()
	report, err := run(path, manifest.DNSAddress, "alpha", "http3_quic", "ipv4")
	if err == nil || report["passed"] != false || len(report["responses"].([]map[string]any)) != 0 {
		t.Fatalf("untrusted TLS result: %v, %v", err, report)
	}
}

func assertSourceDatagramCounts(t *testing.T, lab *targetlab.Lab, report map[string]any) {
	t.Helper()
	wanted := map[string]int{}
	for _, sha := range report["sent_datagram_sha256"].([]string) {
		wanted[sha]++
	}
	first := report["responses"].([]map[string]any)[0]["receipt"].(targetlab.ProtocolResponse)
	deadline := time.Now().Add(time.Second)
	for {
		evidence := lab.ProtocolEvidence()
		if evidence.DatagramTraceVersion != 2 || evidence.Dropped != 0 {
			t.Fatal("complete source datagram trace required")
		}
		observed := map[string]int{}
		for i, packet := range evidence.Datagrams {
			if packet.Sequence != uint64(i+1) || packet.ObservedAt.IsZero() {
				t.Fatal("wire receipt identity or time missing")
			}
			if packet.Stage == "source_received" && packet.Authority == first.Authority &&
				packet.ObservedPeer == first.ObservedPeer && packet.ObservedLocal == first.ObservedLocal {
				observed[packet.PayloadSHA256]++
			}
		}
		if reflect.DeepEqual(wanted, observed) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s source packet multiplicity differs: sent=%v received=%v", report["protocol"], wanted, observed)
		}
		time.Sleep(time.Millisecond)
	}
}
