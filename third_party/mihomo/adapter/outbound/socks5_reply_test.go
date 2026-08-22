package outbound

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/netip"
	"strconv"
	"testing"
	"time"

	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/transport/socks5"
)

func TestSOCKS5ActualAdapterHonorsReplyAndReleasesRejectedSocket(t *testing.T) {
	for _, code := range []byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 255} {
		t.Run(strconv.Itoa(int(code)), func(t *testing.T) {
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			serverDone := make(chan error, 1)
			go func() {
				conn, err := listener.Accept()
				if err != nil {
					serverDone <- err
					return
				}
				defer conn.Close()
				_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
				var greeting [3]byte
				if _, err = io.ReadFull(conn, greeting[:]); err != nil {
					serverDone <- err
					return
				}
				if !bytes.Equal(greeting[:], []byte{5, 1, 0}) {
					serverDone <- errors.New("unexpected handshake count or method")
					return
				}
				_, _ = conn.Write([]byte{5, 0})
				var request [3]byte
				if _, err = io.ReadFull(conn, request[:]); err != nil {
					serverDone <- err
					return
				}
				address, err := socks5.ReadAddr(conn, make([]byte, socks5.MaxAddrLen))
				if err != nil || request != [3]byte{5, socks5.CmdConnect, 0} || address.String() != "192.0.2.1:443" {
					serverDone <- errors.New("original target/request changed")
					return
				}
				reply := []byte{5, code, 0, socks5.AtypIPv4, 127, 0, 0, 1, 0, 80}
				if _, err = conn.Write(reply); err != nil {
					serverDone <- err
					return
				}
				if code == 0 {
					_, err = conn.Write([]byte("exact-successful-stream-body"))
				} else {
					// Production DialContext must close a rejected socket instead
					// of returning it or sending any application bytes.
					var extra [1]byte
					if n, readErr := conn.Read(extra[:]); n != 0 || readErr == nil {
						err = errors.New("rejected socket carried business data")
					} else if timeout, ok := readErr.(net.Error); ok && timeout.Timeout() {
						err = errors.New("rejected socket was not released")
					}
				}
				serverDone <- err
			}()
			_, port, _ := net.SplitHostPort(listener.Addr().String())
			portNumber, err := strconv.Atoi(port)
			if err != nil {
				t.Fatal(err)
			}
			proxy, err := NewSocks5(Socks5Option{Name: "controlled-socks-reply", Server: "127.0.0.1", Port: portNumber})
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
			defer cancel()
			conn, err := proxy.DialContext(ctx, &C.Metadata{NetWork: C.TCP, DstIP: netip.MustParseAddr("192.0.2.1"), DstPort: 443})
			if code == 0 {
				if err != nil || conn == nil {
					t.Fatal("valid adapter reply failed", err)
				}
				body, readErr := io.ReadAll(conn)
				_ = conn.Close()
				if readErr != nil || string(body) != "exact-successful-stream-body" {
					t.Fatal("valid application bytes changed", body, readErr)
				}
			} else {
				var status socks5.Error
				if conn != nil || !errors.As(err, &status) || status != socks5.Error(code) {
					t.Fatal("actual rejected adapter returned success or lost typed status", conn != nil, err)
				}
			}
			if err := <-serverDone; err != nil {
				t.Fatal(err)
			}
		})
	}
}
