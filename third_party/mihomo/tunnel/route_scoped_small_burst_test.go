package tunnel

import (
	"crypto/tls"
	"testing"
	"time"
)

func burstRecord(size int) []byte {
	return append([]byte{23, 3, 3, byte(size >> 8), byte(size)}, make([]byte, size)...)
}
func TestScopedSmallBurstOpeningEligibility(t *testing.T) {
	for _, test := range []struct {
		name    string
		version uint16
		protos  []string
		psks    int
		want    bool
	}{
		{"h1", tls.VersionTLS13, []string{"http/1.1"}, 0, true},
		{"h2", tls.VersionTLS13, []string{"h2", "http/1.1"}, 0, true},
		{"psk", tls.VersionTLS13, []string{"h2"}, 1, false},
		{"legacy", tls.VersionTLS12, []string{"h2"}, 0, false},
		{"unknown", tls.VersionTLS13, []string{"h2", "private"}, 0, false},
		{"opaque", tls.VersionTLS13, nil, 0, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			o := &tlsHelloOffer{versions: map[uint16]bool{test.version: true}, protocols: make(map[string]bool), psks: test.psks}
			for _, p := range test.protos {
				o.protocols[p] = true
			}
			if got := smallBurstOffer(o); got != test.want {
				t.Fatalf("wrong eligibility %t", got)
			}
		})
	}
}

func TestScopedSmallBurstBounds(t *testing.T) {
	for _, test := range []struct {
		size int
		band uint32
	}{
		{1023, 0}, {1024, 1}, {4095, 1}, {4096, 2}, {16383, 2}, {16384, 3}, {65536, 0},
	} {
		c := &routeScopedTCPConn{actor: &routeScopedProxy{}}
		start := time.Now()
		c.flow = &RouteScopedTCPFlow{actor: c.actor, dialStarted: start}
		c.flow.responseConn.Store(c)
		first := start.Add(10 * time.Millisecond)
		c.recordResponseWaiting(first)
		b := &scopedSmallBurst{}
		c.smallBurst.Store(b)
		write := append(burstRecord(53), burstRecord(103)...)
		r := c.flow.responseWaiting.Load()
		if !b.step(r, write, uint64(len(write)), time.Time{}, first.Add(time.Millisecond), true) {
			t.Fatal("valid write rejected")
		}
		buf := burstRecord(test.size - 5)
		if test.size == 65536 {
			buf = append(append(append(burstRecord(16379), burstRecord(16379)...), burstRecord(16379)...), burstRecord(16379)...)
		}
		if !b.step(r, buf[:113], 113, first, first.Add(11*time.Millisecond), false) ||
			!b.step(r, buf[113:], uint64(len(buf)), first.Add(12*time.Millisecond), first.Add(400*time.Millisecond), false) {
			t.Fatal("split record was not accepted", test.size)
		}
		d, band := c.captureSmallBurst(first.Add(410*time.Millisecond), uint64(len(write)), uint64(len(buf)))
		if band != test.band || (band == 0 && d != 0) || (band > 0 && d != 410*time.Millisecond) {
			t.Fatalf("size %d got %v / %d", test.size, d, band)
		}
		if d, band := c.captureSmallBurst(first.Add(411*time.Millisecond), uint64(len(write)), uint64(len(buf))); d != 0 || band != 0 {
			t.Fatal("a second observation was created")
		}
	}
}

func TestScopedSmallBurstRejectsAmbiguousAndIncompleteFlights(t *testing.T) {
	for _, name := range []string{"handshake_only", "late_upload", "late_read", "late_close", "truncated", "malformed", "new_request", "second_burst", "overlap", "bad_write", "failure", "uncommitted", "changed_counters", "concurrent_write", "wrong_owner", "busy"} {
		t.Run(name, func(t *testing.T) {
			start := time.Now()
			c := &routeScopedTCPConn{actor: &routeScopedProxy{}}
			c.flow = &RouteScopedTCPFlow{actor: c.actor, dialStarted: start}
			c.flow.responseConn.Store(c)
			first := start.Add(5 * time.Millisecond)
			c.recordResponseWaiting(first)
			b := &scopedSmallBurst{h2: true}
			c.smallBurst.Store(b)
			r := c.flow.responseWaiting.Load()
			up := append(burstRecord(53), burstRecord(75)...)
			firstWrite := first.Add(time.Millisecond)
			startRead := first
			data := burstRecord(1536)
			seen := first.Add(200 * time.Millisecond)
			closed := seen.Add(15 * time.Millisecond)
			switch name {
			case "handshake_only":
				up = burstRecord(53)
			case "late_upload":
				firstWrite = first.Add(time.Second)
			case "late_read":
				startRead = seen.Add(-10 * time.Millisecond)
			case "truncated":
				data = data[:1300]
			case "malformed":
				data[0] = 21
			case "bad_write":
				up = up[:len(up)-1]
			case "late_close":
				closed = seen.Add(time.Second)
			case "overlap":
				up = append(append(up, burstRecord(68)...), burstRecord(124)...)
			}
			if !b.step(r, up, uint64(len(up)), time.Time{}, firstWrite, true) || !b.step(r, data, uint64(len(data)), startRead, seen, false) {
				return
			}
			switch name {
			case "new_request":
				n := burstRecord(84)
				up = append(up, n...)
				if !b.step(r, n, uint64(len(up)), time.Time{}, seen.Add(time.Millisecond), true) {
					return
				}
			case "second_burst":
				n := burstRecord(1536)
				data = append(data, n...)
				closed = seen.Add(time.Second)
				if !b.step(r, n, uint64(len(data)), seen, closed, false) {
					return
				}
			case "failure":
				c.ioFailure.Store(scopedIOFailed)
			case "uncommitted":
				c.flow.responseConn.Store(nil)
			case "wrong_owner":
				r.conn = nil
			case "concurrent_write":
				c.ongoingWrites.Store(1)
			case "changed_counters":
				data = append(data, 1)
			case "busy":
				b.busy.Store(true)
			}
			if d, n := c.captureSmallBurst(closed, uint64(len(up)), uint64(len(data))); d != 0 || n != 0 {
				t.Fatalf("inadmissible burst %v/%d", d, n)
			}
		})
	}
}

// Opposite directions frequently overlap on real HTTP/2 sockets. Window
// updates inside the measured burst must not close the observer, re-anchor
// the clock, or create a new observation. Force each overlap deterministically.
func TestScopedSmallBurstIndependentControlWrites(t *testing.T) {
	c := &routeScopedTCPConn{actor: &routeScopedProxy{}}
	now := time.Now()
	start := now.Add(-100 * time.Millisecond)
	c.flow = &RouteScopedTCPFlow{actor: c.actor, dialStarted: start}
	c.flow.responseConn.Store(c)
	c.recordResponseWaiting(now.Add(-25 * time.Millisecond))
	b := &scopedSmallBurst{h2: true}
	c.smallBurst.Store(b)
	wire := append(append(burstRecord(53), burstRecord(87)...), burstRecord(64)...)
	up := uint64(len(wire))
	b.observe(c, wire, up, time.Time{}, true)
	stamp := b.published.Load()
	if stamp == 0 {
		t.Fatal("missing upload")
	}
	body, ack := burstRecord(8<<10), burstRecord(43)
	b.busy.Store(true)
	up += uint64(len(ack))
	b.observe(c, ack, up, time.Time{}, true)
	b.busy.Store(false)
	b.writing.Store(true)
	b.observe(c, body, uint64(len(body)), now, false)
	b.writing.Store(false)
	if c.smallBurst.Load() != b || b.published.Load() != stamp || b.seen != stamp {
		t.Fatal("opposite I/O lost the original observation")
	}
	if d, band := c.captureSmallBurst(time.Now(), up, uint64(len(body))); d < 100*time.Millisecond || band != 2 {
		t.Fatal("incorrect burst timing", d, band)
	}
}
