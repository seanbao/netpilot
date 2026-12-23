package tunnel

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestSiblingPilotRollingBudget(t *testing.T) {
	var budget siblingTimingBudget
	burst := func(at time.Duration, want int32) {
		t.Helper()
		var wg sync.WaitGroup
		var granted atomic.Int32
		for i := 0; i < 256; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if budget.take(at) {
					granted.Add(1)
				}
			}()
		}
		wg.Wait()
		if granted.Load() != want {
			t.Fatalf("at %s granted %d want %d", at, granted.Load(), want)
		}
	}
	if !budget.take(0) {
		t.Fatal("missing first slot")
	}
	burst(10*time.Second, 7)
	burst(time.Minute-time.Nanosecond, 0)
	burst(time.Minute, 1)
	burst(70*time.Second, 7)
	burst(time.Minute, 0)
}

type forgedSiblingTicket struct{ invoked bool }

func (*forgedSiblingTicket) Current() bool                     { return true }
func (f *forgedSiblingTicket) SiblingTLSOpening() (bool, bool) { f.invoked = true; return true, true }

func TestSiblingOpeningRejectsForeignTickets(t *testing.T) {
	f := new(forgedSiblingTicket)
	p := &routeScopedProxy{selectionTicket: f}
	for _, d := range []time.Duration{scopedTLSOpeningDelay, 50 * time.Millisecond, time.Second} {
		r := scopedTLSRace{actors: []*routeScopedProxy{p, p}, stagger: d}
		if next, review := r.openingTimer(); next != d || review != nil || f.invoked {
			t.Fatal("foreign ticket changed the stagger")
		}
	}
}

func TestSiblingReviewCountsHandoffsNotLoserRTT(t *testing.T) {
	for _, tc := range []struct {
		kind                                                 string
		idle, primary, standby, other, direct, writes, bytes int64
	}{
		{"early", 1, 0, 0, 0, 0, 0, 0},
		{"not started", 1, 0, 0, 0, 0, 0, 0},
		{"primary", 0, 1, 0, 0, 0, 1, 1200},
		{"standby", 0, 0, 1, 0, 1, 1, 1200},
		{"failed handoff", 0, 0, 0, 1, 0, 1, 1200},
		{"primary failure", 0, 0, 0, 1, 0, 1, 1200},
		{"fatal alert", 0, 0, 0, 1, 0, 1, 1200},
		{"partial", 0, 0, 0, 1, 0, 1, 50},
		{"no overlap", 0, 0, 0, 1, 0, 0, 0},
		{"retry", 0, 0, 0, 1, 0, 1, 1200},
		{"replacement", 0, 0, 0, 1, 0, 2, 2400},
		{"single retry", 0, 0, 0, 1, 0, 0, 0},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			first := &scopedTLSAttempt{actor: &routeScopedProxy{execution: &RouteScopedExecution{direction: "proxy"}}}
			next := &scopedTLSAttempt{actor: &routeScopedProxy{execution: &RouteScopedExecution{direction: "direct"}}, peer: first, overlappedPeer: true, overlapBytes: 1200}
			attempts := []*scopedTLSAttempt{first, next}
			h := &scopedTLSHandoff{actor: first.actor}
			switch tc.kind {
			case "early", "single retry":
				attempts = attempts[:1]
				h.primaryOnly = true
				first.response.retry = tc.kind == "single retry"
			case "not started":
				next.overlapBytes = 0
				next.overlappedPeer = false
				h.primaryOnly = true
			case "standby":
				h.actor = next.actor
			case "failed handoff":
				h = nil
			case "primary failure":
				h.actor = next.actor
				first.transportFailed = true
			case "fatal alert":
				next.fatalAlert = true
			case "partial":
				next.overlapBytes = 50
			case "no overlap":
				next.overlapBytes = 0
				next.overlappedPeer = false
			case "retry":
				next.response.retry = true
			case "replacement":
				attempts = append(attempts, &scopedTLSAttempt{overlappedPeer: true, overlapBytes: 1200, replacement: true})
			}
			var c siblingRaceTotals
			c.record(attempts, h, 1200, 35*time.Millisecond)
			if c.idle.Load() != tc.idle || c.primary.Load() != tc.primary || c.standby.Load() != tc.standby || c.other.Load() != tc.other ||
				c.direct.Load() != tc.direct || c.writes.Load() != tc.writes || c.bytes.Load() != tc.bytes || c.handoffMicros.Load() != 35000*(1-tc.other) {
				t.Fatalf("classification idle=%d primary=%d standby=%d other=%d direct=%d cost=%d/%d time=%d",
					c.idle.Load(), c.primary.Load(), c.standby.Load(), c.other.Load(), c.direct.Load(), c.writes.Load(), c.bytes.Load(), c.handoffMicros.Load())
			}
		})
	}
}
