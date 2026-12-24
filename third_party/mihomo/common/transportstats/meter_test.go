package transportstats

import (
	"context"
	"net"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestTransportTCPInfoOnRealSocket(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "android" {
		t.Skip("TCP_INFO is platform specific")
	}
	for _, ep := range []string{"127.0.0.1:0", "[::1]:0"} {
		t.Run(ep, func(t *testing.T) {
			l, err := net.Listen("tcp", ep)
			if err != nil && ep[0] == '[' {
				t.Skip("no IPv6 loopback")
			}
			if err != nil {
				t.Fatal(err)
			}
			defer l.Close()
			c, err := net.DialTimeout("tcp", l.Addr().String(), 3*time.Second)
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			peer, err := l.Accept()
			if err != nil {
				t.Fatal(err)
			}
			defer peer.Close()
			deadline := time.Now().Add(4 * time.Second)
			_ = peer.SetDeadline(deadline)
			_ = c.SetDeadline(deadline)
			var buf [64]byte
			if _, err = c.Write(buf[:]); err != nil {
				t.Fatal(err)
			}
			if _, err = peer.Read(buf[:]); err != nil {
				t.Fatal(err)
			}
			if _, err = peer.Write(buf[:]); err != nil {
				t.Fatal(err)
			}
			if _, err = c.Read(buf[:]); err != nil {
				t.Fatal(err)
			}
			x := Dedicated(c)
			now := time.Now()
			v := x.Sample(now)
			want := uint8(4)
			if ep[0] == '[' {
				want = 6
			}
			if v.Kind != "tcp" || v.Shared || v.Reused || v.Family != want || v.RTT <= 0 || v.Window == 0 || v.Suppressed || v.AtUnixMS != now.UnixMilli() {
				t.Fatalf("TCP_INFO: %+v", v)
			}
			t.Logf("TCP_INFO ipv%d srtt_us=%d var_us=%d cwnd=%d segs=%d retrans=%d", v.Family, v.RTT.Microseconds(), v.Deviation.Microseconds(), v.Window, v.Sent, v.Retransmitted)
			if _, err = c.Write(buf[:]); err != nil {
				t.Fatal("measurement affected socket", err)
			}
			if err = c.Close(); err != nil {
				t.Fatal(err)
			}
			if x.Sample(now.Add(2*time.Second)).AtUnixMS != 0 {
				t.Fatal("descriptor outlived close")
			}
		})
	}
	x, y := net.Pipe()
	defer x.Close()
	defer y.Close()
	if Dedicated(x) != nil {
		t.Fatal("virtual stream masqueraded as TCP")
	}
}

func TestTransportSharedDisjointIntervals(t *testing.T) {
	now := time.Unix(1720000000, 0)
	r := reading{rtt: 36 * time.Millisecond, minimum: 20 * time.Millisecond, deviation: 4 * time.Millisecond, sent: 200, lost: 8}
	m := &Session{kind: "quic", family: 6, read: func() (reading, bool) { return r, true }}
	var first, second Slot
	m.Bind(first.Context(context.Background()), false)
	a := first.Promote()
	m.Bind(second.Context(context.Background()), true)
	b := second.Promote()
	if first.Promote() != nil || second.Promote() != nil {
		t.Fatal("dial slot was replayed")
	}
	v := a.Sample(now)
	if !v.Shared || v.Reused || !v.Concurrent || v.Lost != 8 || v.Sent != 200 {
		t.Fatal(v)
	}
	v = b.Sample(now.Add(999 * time.Millisecond))
	if !v.Reused || !v.Concurrent || !v.Suppressed || v.RTT != 0 || v.Lost != 0 {
		t.Fatal(v)
	}
	a.End()
	a.End()
	if m.active.Load() != 1 {
		t.Fatal("duplicate end")
	}
	r.sent = 351
	r.lost = 11
	v = b.Sample(now.Add(time.Second))
	if v.Sent != 151 || v.Lost != 3 || v.Correction {
		t.Fatal(v)
	}
	r.sent += 99
	r.lost--
	v = b.Sample(now.Add(2 * time.Second))
	if !v.Correction || v.Lost != 0 || v.Sent != 99 {
		t.Fatal("loss retraction", v)
	}
	r.sent = 1
	v = b.Sample(now.Add(3 * time.Second))
	if v.AtUnixMS != 0 || !v.Correction {
		t.Fatal("counter reset", v)
	}
	b.End()
	if b.Sample(now.Add(4*time.Second)).AtUnixMS != 0 || m.active.Load() != 0 {
		t.Fatal("closed stream voted")
	}
}

func TestTransportConcurrentWindowHasOneVote(t *testing.T) {
	now := time.Now()
	var reads, votes atomic.Int32
	m := &Session{kind: "tcp", family: 4, read: func() (reading, bool) {
		reads.Add(1)
		return reading{rtt: time.Millisecond, sent: 31, retransmitted: 2}, true
	}}
	var wg sync.WaitGroup
	ready := make(chan struct{})
	for i := 0; i < 100; i++ {
		var slot Slot
		m.Bind(slot.Context(context.Background()), false)
		s := slot.Promote()
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-ready
			if s.Sample(now).AtUnixMS > 0 {
				votes.Add(1)
			}
			s.End()
			s.End()
		}()
	}
	close(ready)
	wg.Wait()
	if votes.Load() != 1 || reads.Load() != 1 || m.active.Load() != 0 {
		t.Fatalf("votes=%d reads=%d active=%d", votes.Load(), reads.Load(), m.active.Load())
	}
}

func TestTransportPrewarmedSessionAndUnderlayFence(t *testing.T) {
	r := reading{rtt: 100 * time.Millisecond, sent: 12000, lost: 700}
	s := &Session{kind: "quic", family: 4, read: func() (reading, bool) { return r, true }}
	var first, second, changed Slot
	s.Bind(first.ContextForUnderlay(context.Background(), 0), true)
	x := first.Promote()
	r.sent += 22
	r.lost++
	now := time.Now()
	sample := x.Sample(now)
	x.End()
	if !sample.Reused || sample.Sent != 22 || sample.Lost != 1 || sample.Correction || sample.RTT != r.rtt {
		t.Fatal("prewarm counted", sample)
	}
	s.Bind(second.ContextForUnderlay(context.Background(), 0), true)
	y := second.Promote()
	if v := y.Sample(now); !v.Suppressed {
		t.Fatal("reused prewarm wasn't throttled", v)
	}
	y.End()
	s.Bind(changed.ContextForUnderlay(context.Background(), 1), true)
	if changed.Promote() != nil {
		t.Fatal("old network leaked a connection observation")
	}
}
