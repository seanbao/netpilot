package tunnel_test

import (
	"bytes"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/tunnel"
	"golang.org/x/net/http2"
	"golang.org/x/net/http2/hpack"
)

// Real HTTPS over the same admitted native socket for every observation.
// Body length is known only to the test endpoints. The observer sees TLS.
func TestScopedSmallBurstHTTP2WaitingIsNotACompletedExchange(t *testing.T) {
	before := map[string]int64{}
	tunnel.AppendSelectionReviewCounts(before)
	cert, roots := shortExchangeTLSConfig(t)
	var hits atomic.Int32
	const delay = 180 * time.Millisecond
	const size = 8 << 10
	conn, permit, _ := responseWaitingSocket(t, func(peer net.Conn) {
		server := tls.Server(peer, &tls.Config{MinVersion: tls.VersionTLS13, NextProtos: []string{"h2"}, Certificates: []tls.Certificate{cert}})
		if server.Handshake() != nil {
			return
		}
		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hits.Add(1)
			time.Sleep(delay)
			_, _ = io.WriteString(w, strings.Repeat("x", size))
		})
		new(http2.Server).ServeConn(server, &http2.ServeConnOpts{Handler: handler})
	})
	// Drive the HTTP/2 client synchronously. A background transport reader
	// interrupted by a concurrent local close must remain unmeasured.
	if err := conn.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	client := tls.Client(conn, &tls.Config{MinVersion: tls.VersionTLS13, RootCAs: roots, ServerName: "exact.test", NextProtos: []string{"h2"}})
	if err := client.Handshake(); err != nil {
		t.Fatal(err)
	}
	if state := client.ConnectionState(); state.NegotiatedProtocol != "h2" || len(state.VerifiedChains) == 0 {
		t.Fatal("unauthenticated test socket")
	}
	var headers bytes.Buffer
	enc := hpack.NewEncoder(&headers)
	for _, f := range []hpack.HeaderField{
		{Name: ":method", Value: "GET"}, {Name: ":scheme", Value: "https"}, {Name: ":authority", Value: "exact.test"}, {Name: ":path", Value: "/small-response"},
	} {
		if err := enc.WriteField(f); err != nil {
			t.Fatal(err)
		}
	}
	frames := http2.NewFramer(client, client)
	frames.ReadMetaHeaders = hpack.NewDecoder(4096, nil)
	if _, err := io.WriteString(client, http2.ClientPreface); err != nil {
		t.Fatal(err)
	}
	if err := frames.WriteSettings(); err != nil {
		t.Fatal(err)
	}
	if err := frames.WriteHeaders(http2.HeadersFrameParam{StreamID: 1, BlockFragment: headers.Bytes(), EndStream: true, EndHeaders: true}); err != nil {
		t.Fatal(err)
	}
	var status string
	var received int
	for {
		f, err := frames.ReadFrame()
		if err != nil {
			t.Fatal(err)
		}
		if h, ok := f.(*http2.MetaHeadersFrame); ok {
			status = h.PseudoValue("status")
		}
		if data, ok := f.(*http2.DataFrame); ok {
			received += len(data.Data())
			if data.StreamEnded() {
				break
			}
		}
	}
	if status != "200" || received != size || hits.Load() != 1 {
		t.Fatal("wrong actual response", status, received, hits.Load())
	}
	current := map[string]int64{}
	tunnel.AppendSelectionReviewCounts(current)
	if current["tcpTLSHtwoFirst"] != before["tcpTLSHtwoFirst"]+1 || current["tcpTLSPSKFirst"] != before["tcpTLSPSKFirst"] {
		t.Fatal("incorrect HTTP/2 offer or PSK statistics before close")
	}
	out := responseWaitingTerminal(t, conn, permit)
	first, _, _, ok := out.ResponseStartWaiting()
	elapsed, band, burst := out.SmallBurstWaiting()
	if !ok || !burst || band != 2 || elapsed < first+delay {
		t.Fatal("missing real TLS burst", ok, burst, first, elapsed, band)
	}
	if _, valid := out.ShortExchangeWaiting(); valid {
		t.Fatal("multiplexed stream changed completion semantics")
	}
	if out.InitialDataWaiting() != 0 || out.PayloadWaiting() != 0 {
		t.Fatal("small burst changed bulk timing")
	}
	for _, row := range permit.allRows() {
		if row != out {
			if _, _, valid := row.SmallBurstWaiting(); valid {
				t.Fatal("timing escaped original terminal")
			}
		}
	}
}

// Prime the client's session cache off the observed socket. A real resumed
// TLS 1.3 exchange then crosses both byte milestones before closing. The
// client's h2 offer is deliberately not the protocol chosen by the server.
func TestScopedTLSPhasesResumptionBeforeClose(t *testing.T) {
	cert, roots := shortExchangeTLSConfig(t)
	server := &tls.Config{MinVersion: tls.VersionTLS13, NextProtos: []string{"http/1.1"}, Certificates: []tls.Certificate{cert}}
	client := &tls.Config{MinVersion: tls.VersionTLS13, RootCAs: roots, NextProtos: []string{"h2", "http/1.1"},
		ServerName: "exact.test", ClientSessionCache: tls.NewLRUClientSessionCache(1)}
	left, right := net.Pipe()
	defer left.Close()
	defer right.Close()
	left.SetDeadline(time.Now().Add(3 * time.Second))
	right.SetDeadline(time.Now().Add(3 * time.Second))
	go func() { _, _ = tls.Server(right, server).Write([]byte{1}) }()
	if _, err := io.ReadFull(tls.Client(left, client), make([]byte, 1)); err != nil {
		t.Fatal(err)
	}
	readCounts := func() map[string]int64 {
		dst := map[string]int64{}
		tunnel.AppendSelectionReviewCounts(dst)
		return dst
	}
	before := readCounts()
	const size = 600 << 10
	conn, permit, _ := responseWaitingSocket(t, func(peer net.Conn) {
		peer.SetDeadline(time.Now().Add(10 * time.Second))
		stream := tls.Server(peer, server)
		if _, err := io.ReadFull(stream, make([]byte, 1)); err == nil {
			_, _ = stream.Write(make([]byte, size))
		}
		for i := 0; i < 2; i++ {
			if _, err := io.ReadFull(stream, make([]byte, 1)); err != nil {
				return
			}
			time.Sleep(25 * time.Millisecond)
			_, _ = stream.Write([]byte{1})
		}
	})
	if err := conn.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
		t.Fatal(err)
	}
	resumed := tls.Client(conn, client)
	if _, err := resumed.Write([]byte{1}); err != nil {
		t.Fatal(err)
	}
	if state := resumed.ConnectionState(); !state.DidResume || state.NegotiatedProtocol != "http/1.1" {
		t.Fatal("missing resumed connection")
	}
	if _, err := io.CopyN(io.Discard, resumed, size); err != nil {
		t.Fatal(err)
	}
	time.Sleep(3 * time.Second)
	for i := 0; i < 2; i++ {
		if _, err := resumed.Write([]byte{1}); err != nil {
			t.Fatal(err)
		}
		if _, err := io.ReadFull(resumed, make([]byte, 1)); err != nil {
			t.Fatal(err)
		}
	}
	if permit.flow.TerminalOutcome() != nil {
		t.Fatal("premature close")
	}
	after := readCounts()
	for _, prefix := range []string{"tcpTLSPSK", "tcpTLSHtwo", "tcpTLSStream"} {
		for _, metric := range []string{"Observed", "First", "Block", "Payload", "LongWait"} {
			if after[prefix+metric]-before[prefix+metric] != 1 {
				t.Fatal("PSK phase missing on live socket", prefix, metric)
			}
		}
		if got := after[prefix+"LongWaitMicros"] - before[prefix+"LongWaitMicros"]; got < 20_000 || got >= 3_000_000 {
			t.Fatal("stream interval did not exclude the idle gap before upload", got)
		}
	}
	out := responseWaitingTerminal(t, conn, permit)
	if _, _, burst := out.SmallBurstWaiting(); burst {
		t.Fatal("PSK data manufactured a small-burst sample")
	}
}
