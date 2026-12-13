package tunnel_test

import (
	"bufio"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"sync/atomic"
	"testing"
	"time"
)

func shortExchangeTLSConfig(t *testing.T) (tls.Certificate, *x509.CertPool) {
	t.Helper()
	k, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	u := time.Now()
	crt := x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "exact.test"}, DNSNames: []string{"exact.test"}, NotBefore: u.Add(-time.Hour), NotAfter: u.Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	b, e := x509.CreateCertificate(rand.Reader, &crt, &crt, k.Public(), k)
	if e != nil {
		t.Fatal(e)
	}
	cert, e := x509.ParseCertificate(b)
	if e != nil {
		t.Fatal(e)
	}
	pool := x509.NewCertPool()
	pool.AddCert(cert)
	return tls.Certificate{Certificate: [][]byte{b}, PrivateKey: k}, pool
}
func TestScopedShortExchangeMeasuresRealTLSRoundTrip(t *testing.T) {
	cert, pool := shortExchangeTLSConfig(t)
	type timings struct{ firstRaw, exchange, complete time.Duration }
	var samples [2]timings
	for i, delays := range [][2]time.Duration{{5 * time.Millisecond, 160 * time.Millisecond}, {75 * time.Millisecond, 5 * time.Millisecond}} {
		t.Run(fmt.Sprintf("path%d", i), func(t *testing.T) {
			var seenGET atomic.Int64
			conn, permit, _ := responseWaitingSocket(t, func(peer net.Conn) {
				tlsPeer := tls.Server(peer, &tls.Config{MinVersion: tls.VersionTLS13, MaxVersion: tls.VersionTLS13, Certificates: []tls.Certificate{cert}, GetConfigForClient: func(*tls.ClientHelloInfo) (*tls.Config, error) { time.Sleep(delays[0]); return nil, nil }})
				if err := tlsPeer.Handshake(); err != nil {
					return
				}
				q, err := http.ReadRequest(bufio.NewReader(tlsPeer))
				if err != nil || q.URL.Path != "/timing" {
					return
				}
				seenGET.Store(time.Now().UnixMilli())
				time.Sleep(delays[1])
				_, _ = io.WriteString(tlsPeer, "HTTP/1.1 200 OK\r\nContent-Length: 2\r\nConnection: close\r\n\r\nok")
				_ = tlsPeer.CloseWrite()
				_ = peer.(*net.TCPConn).CloseWrite()
			})
			start := time.Now()
			client := tls.Client(conn, &tls.Config{MinVersion: tls.VersionTLS13, MaxVersion: tls.VersionTLS13, RootCAs: pool, ServerName: "exact.test"})
			if err := client.Handshake(); err != nil {
				t.Fatal(err)
			}
			if client.ConnectionState().Version != tls.VersionTLS13 {
				t.Fatal("wrong negotiated version")
			}
			// Keep the GET time strictly separated from the captured raw handshake read.
			time.Sleep(8 * time.Millisecond)
			if _, err := io.WriteString(client, "GET /timing HTTP/1.1\r\nHost: exact.test\r\nConnection: close\r\n\r\n"); err != nil {
				t.Fatal(err)
			}
			resp, err := http.ReadResponse(bufio.NewReader(client), nil)
			if err != nil {
				t.Fatal(err)
			}
			b, err := io.ReadAll(resp.Body)
			resp.Body.Close()
			if err != nil || resp.StatusCode != 200 || string(b) != "ok" {
				t.Fatal(resp.StatusCode, string(b), err)
			}
			elapsed := time.Since(start)
			// The production relay drains the remote TCP direction through EOF.
			if _, err = io.Copy(io.Discard, conn); err != nil {
				t.Fatal(err)
			}
			closed := responseWaitingTerminal(t, conn, permit)
			first, _, at, valid := closed.ResponseStartWaiting()
			if !valid || seenGET.Load() <= at {
				t.Fatalf("original terminal response start did not precede actual server-received GET: valid=%t first=%d GET=%d", valid, at, seenGET.Load())
			}
			exchange, ok := closed.ShortExchangeWaiting()
			if !ok {
				t.Fatal("short socket exchange unavailable")
			}
			samples[i] = timings{first, exchange, elapsed}
			t.Logf("terminal raw first-down=%s; verified TLS 1.3 + HTTP body=%s; first-down was %dms before HTTP GET reached origin, active short-exchange=%s", first, elapsed, seenGET.Load()-at, exchange)
		})
	}
	if samples[0].firstRaw >= samples[1].firstRaw || samples[0].complete <= samples[1].complete || samples[0].exchange <= samples[1].exchange {
		t.Fatalf("measured order did not invert: %+v", samples)
	}
}

func TestScopedShortExchangeHandshakeAndUnsolicitedDownRemainUnknown(t *testing.T) {
	cert, pool := shortExchangeTLSConfig(t)
	conn, permit, _ := responseWaitingSocket(t, func(peer net.Conn) {
		server := tls.Server(peer, &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{cert}})
		if server.Handshake() == nil {
			_, _ = server.Write([]byte("server banner"))
			_ = server.CloseWrite()
		}
		_ = peer.(*net.TCPConn).CloseWrite()
	})
	client := tls.Client(conn, &tls.Config{MinVersion: tls.VersionTLS13, RootCAs: pool, ServerName: "exact.test"})
	if err := client.Handshake(); err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(client)
	if err != nil || string(body) != "server banner" {
		t.Fatal(err, string(body))
	}
	if _, err = io.Copy(io.Discard, conn); err != nil {
		t.Fatal(err)
	}
	terminal := responseWaitingTerminal(t, conn, permit)
	if _, _, _, ok := terminal.ResponseStartWaiting(); !ok {
		t.Fatal("original first-down missing")
	}
	if _, ok := terminal.ShortExchangeWaiting(); ok {
		t.Fatal("handshake and unsolicited ciphertext supplied later phase")
	}
}
