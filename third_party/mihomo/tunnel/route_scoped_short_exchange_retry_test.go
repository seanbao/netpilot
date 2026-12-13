package tunnel_test

import (
	"bufio"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"testing"
	"time"
)

func TestScopedShortExchangeAfterTLS13HelloRetry(t *testing.T) {
	cert, roots := shortExchangeTLSConfig(t)
	for _, exchange := range []bool{false, true} {
		name := "handshake_only"
		if exchange {
			name = "verified_http_reply"
		}
		t.Run(name, func(t *testing.T) {
			const responseDelay = 50 * time.Millisecond
			// Client offers P-256 but its first key share is X25519. The server
			// selects P-256, requiring another ClientHello on the same connection.
			conn, permit, _ := responseWaitingSocket(t, func(peer net.Conn) {
				srv := tls.Server(peer, &tls.Config{MinVersion: tls.VersionTLS13, MaxVersion: tls.VersionTLS13,
					Certificates: []tls.Certificate{cert}, CurvePreferences: []tls.CurveID{tls.CurveP256}})
				if err := srv.Handshake(); err != nil {
					return
				}
				if exchange {
					q, err := http.ReadRequest(bufio.NewReader(srv))
					if err != nil || q.URL.Path != "/retry" {
						return
					}
					time.Sleep(responseDelay)
					_, _ = io.WriteString(srv, "HTTP/1.1 200 OK\r\nContent-Length: 2\r\nConnection: close\r\n\r\nok")
				} else {
					_, _ = io.WriteString(srv, "unsolicited")
				}
				_ = srv.CloseWrite()
				_ = peer.(*net.TCPConn).CloseWrite()
			})
			cli := tls.Client(conn, &tls.Config{MinVersion: tls.VersionTLS13, MaxVersion: tls.VersionTLS13,
				RootCAs: roots, ServerName: "exact.test", CurvePreferences: []tls.CurveID{tls.X25519, tls.CurveP256}})
			if err := cli.Handshake(); err != nil {
				t.Fatal(err)
			}
			if exchange {
				_, err := io.WriteString(cli, "GET /retry HTTP/1.1\r\nHost: exact.test\r\nConnection: close\r\n\r\n")
				if err != nil {
					t.Fatal(err)
				}
				resp, err := http.ReadResponse(bufio.NewReader(cli), nil)
				if err != nil {
					t.Fatal(err)
				}
				body, err := io.ReadAll(resp.Body)
				resp.Body.Close()
				if err != nil || resp.StatusCode != 200 || string(body) != "ok" {
					t.Fatal("controlled response mismatch", err)
				}
			} else {
				body, err := io.ReadAll(cli)
				if err != nil || string(body) != "unsolicited" {
					t.Fatal("controlled handshake-only stream mismatch", err)
				}
			}
			if _, err := io.Copy(io.Discard, conn); err != nil && !errors.Is(err, io.EOF) {
				t.Fatal(err)
			}
			closed := responseWaitingTerminal(t, conn, permit)
			first, _, _, ok := closed.ResponseStartWaiting()
			if !ok {
				t.Fatal("missing original response-start")
			}
			elapsed, ok := closed.ShortExchangeWaiting()
			if ok != exchange || exchange && elapsed < first+responseDelay {
				t.Fatalf("raw=%s exchange=%s valid=%t", first, elapsed, ok)
			}
		})
	}
}
