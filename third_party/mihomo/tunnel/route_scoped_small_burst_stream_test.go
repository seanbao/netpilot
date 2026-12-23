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

	"golang.org/x/net/http2"
	"golang.org/x/net/http2/hpack"
)

// Real HTTPS over the same admitted native socket for every observation.
// Body length is known only to the test endpoints. The observer sees TLS.
func TestScopedSmallBurstHTTP2WaitingIsNotACompletedExchange(t *testing.T) {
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
