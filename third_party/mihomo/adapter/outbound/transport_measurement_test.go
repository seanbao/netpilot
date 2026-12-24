package outbound

import (
	"context"
	"io"
	"net"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"

	"github.com/metacubex/mihomo/adapter/inbound"
	"github.com/metacubex/mihomo/common/transportstats"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/transport/socks5"
	"github.com/metacubex/mihomo/transport/tuic"
	"github.com/metacubex/quic-go"
	"github.com/metacubex/tls"
)

// Both TUIC versions retain their actual QUIC connection behind a stream
// pool. The test endpoint echoes one byte locally and never dials a target.
func measuredTuic(t *testing.T, v4 bool) *Tuic {
	t.Helper()
	tlsServer := httptest.NewTLSServer(nil)
	cert := tlsServer.TLS.Certificates[0]
	tlsServer.Close()
	pc, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pc.Close() })
	o := &tuic.ServerOption{
		HandleTcpFn: func(c net.Conn, _ socks5.Addr, _ ...inbound.Addition) error {
			go func() {
				defer c.Close()
				var b [1]byte
				if _, err := io.ReadFull(c, b[:]); err == nil {
					_, _ = c.Write(b[:])
				}
			}()
			return nil
		},
		TlsConfig:             &tls.Config{Certificates: []tls.Certificate{{Certificate: cert.Certificate, PrivateKey: cert.PrivateKey}}, NextProtos: []string{"h3"}},
		QuicConfig:            &quic.Config{EnableDatagrams: true},
		AuthenticationTimeout: 3 * time.Second, MaxUdpRelayPacketSize: 1200,
	}
	option := TuicOption{Name: "test", Server: "127.0.0.1", Port: pc.LocalAddr().(*net.UDPAddr).Port, SkipCertVerify: true, RequestTimeout: 3000}
	if v4 {
		option.Token = "loopback-session"
		o.Tokens = [][32]byte{tuic.GenTKN(option.Token)}
	} else {
		option.UUID = "00000000-0000-0000-0000-000000000001"
		option.Password = "loopback-session"
		o.Users = map[[16]byte]string{{15: 1}: option.Password}
	}
	srv, err := tuic.NewServer(o, pc)
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = srv.Serve() }()
	t.Cleanup(func() { _ = srv.Close() })
	client, err := NewTuic(option)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return client
}

func TestTransportQUICSessionOnRealAdapters(t *testing.T) {
	for _, kind := range []string{"hy2", "tuic4", "tuic5"} {
		t.Run(kind, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			var adapter ProxyAdapter
			if kind == "hy2" {
				adapter, _ = newLoopbackHysteria2(t)
			} else {
				adapter = measuredTuic(t, kind == "tuic4")
			}
			var first time.Time
			for n := 0; n < 2; n++ {
				var slot transportstats.Slot
				c, err := adapter.DialContext(slot.Context(ctx), stageMetadata())
				if err != nil {
					t.Fatal(err)
				}
				defer c.Close()
				x := slot.Promote()
				if x == nil {
					t.Fatal("missing stream binding")
				}
				defer x.End()
				_ = c.SetDeadline(time.Now().Add(3 * time.Second))
				if _, err = c.Write([]byte{0x42}); err != nil {
					t.Fatal(err)
				}
				var b [1]byte
				if _, err = io.ReadFull(c, b[:]); err != nil || b[0] != 0x42 {
					t.Fatal("echo", b, err)
				}
				if n == 0 {
					first = time.Now()
				}
				v := x.Sample(first)
				if v.Kind != "quic" || !v.Shared || v.Reused != (n > 0) || v.Concurrent != (n > 0) || v.Family != 4 ||
					n == 0 && (v.RTT <= 0 || v.Sent == 0) || n != 0 && !v.Suppressed {
					t.Fatalf("shared session %d: %+v", n, v)
				}
				t.Logf("%s stream=%d rtt_us=%d sent=%d reused=%t concurrent=%t suppressed=%t", kind, n, v.RTT.Microseconds(), v.Sent, v.Reused, v.Concurrent, v.Suppressed)
			}
			if kind == "hy2" {
				ip := netip.MustParseAddr("192.0.2.1")
				var slot transportstats.Slot
				pc, err := adapter.ListenPacketContext(slot.Context(ctx), &C.Metadata{NetWork: C.UDP, DstIP: ip, DstPort: 443})
				if err != nil {
					t.Fatal(err)
				}
				defer pc.Close()
				x := slot.Promote()
				defer x.End()
				v := x.Sample(first)
				if !v.Suppressed || !v.Reused || !v.Concurrent {
					t.Fatal("shared UDP stream counted again", v)
				}
			}
		})
	}
}
