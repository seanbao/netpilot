package session

import (
	"context"
	"io"
	"net"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/transportstats"
	"github.com/metacubex/mihomo/transport/anytls/padding"
)

// Exercise the real stream pool, with the outer TLS record layer replaced
// by a loopback TCP connection so the kernel TCP_INFO values are testable.
func TestTransportAnyTLSIdleReuse(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "android" {
		t.Skip("Linux TCP_INFO")
	}
	var pad atomic.Pointer[padding.PaddingFactory]
	padding.UpdatePaddingScheme(padding.DefaultPaddingScheme, &pad)
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	client := NewClient(context.Background(), func(ctx context.Context) (net.Conn, error) {
		conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", ln.Addr().String())
		if err != nil {
			return nil, err
		}
		raw, err := ln.Accept()
		if err != nil {
			conn.Close()
			return nil, err
		}
		peer := NewServerSession(raw, func(s *Stream) {
			defer s.Close()
			var b [1]byte
			if _, err := io.ReadFull(s, b[:]); err == nil {
				_ = s.HandshakeSuccess()
				_, _ = s.Write(b[:])
			}
		}, &pad)
		go peer.Run()
		return conn, nil
	}, &pad, time.Minute, time.Minute, 0)
	defer client.Close()
	var first time.Time
	for n := 0; n < 2; n++ {
		var slot transportstats.Slot
		stream, err := client.CreateStream(slot.Context(context.Background()))
		if err != nil {
			t.Fatal(err)
		}
		meter := slot.Promote()
		_ = stream.SetDeadline(time.Now().Add(4 * time.Second))
		if _, err = stream.Write([]byte{7}); err != nil {
			t.Fatal(err)
		}
		var b [1]byte
		if _, err = io.ReadFull(stream, b[:]); err != nil || b[0] != 7 {
			t.Fatal("echo", b, err)
		}
		if _, err = stream.Read(b[:]); err != net.ErrClosed || !stream.(*Stream).PeerFIN() {
			t.Fatal("peer FIN was not retained", err)
		}
		if n == 0 {
			first = time.Now()
		}
		sample := meter.Sample(first)
		meter.End()
		_ = stream.Close()
		if sample.Kind != "tcp" || !sample.Shared || sample.Concurrent || sample.Reused != (n == 1) || n == 0 && sample.RTT <= 0 || n == 1 && !sample.Suppressed {
			t.Fatalf("stream %d: %+v", n, sample)
		}
		t.Logf("anytls session stream=%d rtt_us=%d reused=%t suppressed=%t", n, sample.RTT.Microseconds(), sample.Reused, sample.Suppressed)
	}
}
