package tunnel

import (
	"bytes"
	"net"
	"net/netip"
	"reflect"
	"testing"
	"time"

	"github.com/metacubex/mihomo/component/sniffer"
)

func TestRouteScopedQUICProgress(t *testing.T) {
	initial := scopedQUICFixtureInitial(t)
	addr := net.UDPAddrFromAddrPort(scopedQUICFixturePeer)
	wrong := net.UDPAddrFromAddrPort(netip.MustParseAddrPort("192.0.2.54:1111"))
	short := bytes.Repeat([]byte{0x40}, 50)
	long := bytes.Repeat([]byte{0xc0}, 1180)
	for _, readWithBuffer := range []bool{true, false} {
		t.Run(map[bool]string{true: "ReadFrom", false: "WaitReadFrom"}[readWithBuffer], func(t *testing.T) {
			raw := newScopedQUICFixtureSocket()
			a := scopedQUICFixtureAttempt(raw, 1)
			c := scopedQUICFixtureConn(t, a, 1, nil)
			write := func(data []byte) {
				t.Helper()
				if n, err := c.WriteTo(data, addr); err != nil || n != len(data) {
					t.Fatal("write", n, err)
				}
				if !bytes.Equal(scopedQUICFixtureTake(t, raw.writes), data) {
					t.Fatal("wire changed")
				}
			}
			deliver := func(data []byte, peer net.Addr) {
				t.Helper()
				raw.incoming <- scopedQUICFixtureRead{data: data, peer: peer}
				if readWithBuffer {
					got := make([]byte, len(data))
					if n, _, err := c.ReadFrom(got); err != nil || n != len(data) || !bytes.Equal(got, data) {
						t.Fatal("packet changed", n, err)
					}
				} else {
					got, put, _, err := c.WaitReadFrom()
					if put != nil {
						defer put()
					}
					if err != nil || !bytes.Equal(got, data) {
						t.Fatal("unexpected packet", err)
					}
				}
			}
			write(initial)
			deliver(long, addr)
			o := a.association.MatchedOutcome()
			snapshot := o.QUICProgress()
			progress := func() bool { wait, _, _ := snapshot(); return wait != 0 }
			if snapshot == nil || progress() {
				t.Fatal("first response counted as a follow-up")
			}
			before := o.Facts()
			deliver(short, addr)
			write(long)
			deliver(short, addr)
			write(short[:20])
			deliver(short, addr)
			if progress() {
				t.Fatal("missing a complete short-header write")
			}
			write(short)
			deliver(short, wrong)
			deliver(short[:20], addr)
			deliver(long, addr)
			raw.incoming <- scopedQUICFixtureRead{data: short, peer: addr}
			if n, _, err := c.ReadFrom(make([]byte, len(short)-1)); err != nil || n != len(short)-1 {
				t.Fatal(n, err)
			}
			if progress() {
				t.Fatal("truncation, another address or long header completed the sample")
			}
			deliver(short, addr)
			if !progress() || o != a.association.MatchedOutcome() || !reflect.DeepEqual(o.Facts(), before) {
				t.Fatal("follow-up changed the original receipt")
			}
			deliver(short, addr)
			if len(raw.writes) != 0 || !progress() {
				t.Fatal("repeat receipt or replay")
			}
		})
	}
}

func TestRouteScopedQUICProgressOnlyForSingleInitial(t *testing.T) {
	for _, entry := range []struct {
		state          string
		ordinal        uint32
		fallback, want bool
	}{
		{sniffer.QUICInitialV1, 1, false, true}, {sniffer.QUICInitialV2, 1, false, true},
		{"", 1, false, false}, {"unknown", 1, false, false}, {sniffer.QUICInitialV1, 2, true, false}, {sniffer.QUICInitialV2, 1, true, false},
	} {
		a := scopedQUICFixtureAttempt(newScopedQUICFixtureSocket(), entry.ordinal)
		a.sent, a.received, a.fallbackUsed = 1250, 1280, entry.fallback
		o := a.matchedOutcome(entry.state)
		if (o.QUICProgress() != nil) != entry.want {
			t.Fatal("wrong progress source", entry)
		}
		different := &RouteScopedUDPOutcome{association: a.association, progress: o.progress}
		if different.QUICProgress() != nil {
			t.Fatal("another receipt borrowed progress")
		}
	}
}

func TestRouteScopedQUICActiveWaitDoesNotCountIdleOrOneWay(t *testing.T) {
	at := time.Unix(1_700_000_000, 0)
	for _, tc := range []string{"idle", "no-peer", "one-long", "only-long", "burst", "one-retry", "client-paused", "late-data", "no-short-reply"} {
		t.Run(tc, func(t *testing.T) {
			w := scopedQUICOpening{signal: &scopedQUICProgress{}}
			w.sent(at, tc != "only-long")
			if tc != "no-peer" {
				w.reply(at.Add(30*time.Millisecond), false, 1200)
			}
			if tc == "client-paused" {
				w.reply(at.Add(50*time.Millisecond), true, 50)
			}
			if tc == "late-data" {
				w.reply(at.Add(200*time.Millisecond), true, 100)
			}
			if tc != "idle" {
				d := defaultRouteScopedQUICInitialTimeout
				if tc == "burst" {
					d /= 10
				}
				w.sent(at.Add(d), false)
				if tc == "no-short-reply" {
					w.reply(at.Add(d+time.Millisecond), false, 800)
				}
				if tc != "one-retry" {
					if tc == "client-paused" {
						w.reply(at.Add(d+time.Millisecond), true, 21)
					}
					w.sent(at.Add(2*d), false)
				}
			}
			_, since, _ := w.signal.snapshot()
			if (since > 0) != (tc == "no-short-reply") {
				t.Fatal("incorrect comparison demand", since)
			}
			if tc == "no-short-reply" {
				if !w.lateDelivery(true, quicOpeningShortBytes) {
					t.Fatal("late delivery did not retire observer")
				}
				if wait, stamp, ok := w.signal.snapshot(); wait != 0 || stamp != 0 || !ok {
					t.Fatal("late arrival invented a speed sample or kept a wait", wait, stamp, ok)
				}
			}
		})
	}
}

func TestRouteScopedQUICRepeatedShortExchangesNeedSeparateWindows(t *testing.T) {
	for _, repeated := range []bool{false, true} {
		w := scopedQUICOpening{signal: &scopedQUICProgress{}}
		now := time.Unix(1_700_000_000, 0)
		w.sent(now, true)
		w.reply(now.Add(42*time.Millisecond), true, 41)
		for i := 0; i < 2; i++ {
			now = now.Add(2 * time.Second)
			w.sent(now, true)
			if repeated {
				w.sent(now.Add(600*time.Millisecond), true)
			}
			w.reply(now.Add(800*time.Millisecond), true, 59)
			wait, since, done := w.signal.snapshot()
			if wait != 42 || done || (since != 0) != (i == 1 && repeated) {
				t.Fatal("unrelated wait changed the receipt or reset its timer", i, wait, since, done)
			}
		}
		if !w.reply(now.Add(time.Second), true, 1200) {
			t.Fatal("body did not retire monitor")
		}
		if ms, since, delivered := w.signal.snapshot(); ms != 42 || since != 0 || !delivered {
			t.Fatal("late counterexample failed", ms, since, delivered)
		}
	}
}

func TestRouteScopedQUICOpeningMeasuresOutstandingWaitOnly(t *testing.T) {
	w := scopedQUICOpening{signal: &scopedQUICProgress{}}
	at := time.Unix(1_700_000_000, 0)
	w.sent(at, false)
	w.sent(at.Add(1200*time.Millisecond), false)
	w.reply(at.Add(1436*time.Millisecond), false, 1200)
	// No client write was outstanding over the following three seconds.
	w.sent(at.Add(5*time.Second), true)
	w.reply(at.Add(5150*time.Millisecond), true, 70)
	if wait, since, done := w.signal.snapshot(); wait != 1436 || since != 0 || done {
		t.Fatal(wait, since, done)
	}
}
