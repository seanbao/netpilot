package netpilot

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
)

// These unprivileged deterministic queue rows test only the actual production
// batching algorithm. Real Native UDP/QUIC and the controller/Core composition
// must separately prove private source custody, sockets and learning.
type datagramControllerQueueRow struct{ protocol string }

type datagramControllerPendingRow struct {
	datagramControllerQueueRow
	settled atomic.Bool
	until   int64
}

func (r *datagramControllerPendingRow) DatagramObservationPending() bool {
	return !r.settled.Load() && time.Now().UnixMilli() < r.until
}
func (r *datagramControllerPendingRow) TerminalObservationRetryUntilUnixMS() int64 { return r.until }

func TestScopedDatagramControllerIgnoredNilErrorIsNotDurableAck(t *testing.T) {
	c, service, _, _, _, _ := scopedControllerFixture(t)
	learner := &appservice.RuntimeEnhancementTargetLearner{}
	c.learner, c.service = learner, service
	c.ports.learnerCurrent = func(*appservice.RuntimeEnhancementTargetLearner) bool { return true }
	w := &datagramControllerPendingRow{datagramControllerQueueRow: datagramControllerQueueRow{protocol: "datagram_bidirectional"}, until: time.Now().Add(500 * time.Millisecond).UnixMilli()}
	drained, ingested := 0, 0
	c.ports.drain = func(int) []appservice.RuntimeEnhancementTargetOutcomeWitness {
		drained++
		if drained == 1 {
			return []appservice.RuntimeEnhancementTargetOutcomeWitness{w}
		}
		return nil
	}
	c.ports.ingest = func(_ context.Context, owner *appservice.RuntimeEnhancementTargetLearner, rows []appservice.RuntimeEnhancementTargetOutcomeWitness) error {
		ingested++
		if owner != learner || len(rows) != 1 || rows[0] != w {
			t.Fatal("original ignored UDP witness/owner changed")
		}
		if ingested == 2 {
			w.settled.Store(true)
		}
		return nil
	}
	if err := c.flush(t.Context(), service); err == nil || len(c.pending) != 1 || ingested != 1 {
		t.Fatal("nilerror ignoredUDP treated as ACK", err)
	}
	originalDeadline := c.pendingUntil
	if err := c.flush(t.Context(), service); err != nil || len(c.pending) != 0 || ingested != 2 || drained != 1 || c.pendingUntil.After(originalDeadline) {
		t.Fatal("exact original ACKretry changed custody/deadline", err)
	}
}

func (datagramControllerQueueRow) Current() bool                                       { return false }
func (datagramControllerQueueRow) Lease() *appservice.RuntimeEnhancementExecutionLease { return nil }
func (r datagramControllerQueueRow) Facts() appservice.RuntimeEnhancementTargetOutcome {
	return appservice.RuntimeEnhancementTargetOutcome{Kind: r.protocol}
}

func TestScopedDatagramControllerPendingHintUsesBoundedExistingBackoff(t *testing.T) {
	c, service, _, _, _, _ := scopedControllerFixture(t)
	c.learner, c.service = &appservice.RuntimeEnhancementTargetLearner{}, service
	c.ports.learnerCurrent = func(*appservice.RuntimeEnhancementTargetLearner) bool { return true }
	c.ports.drain = func(int) []appservice.RuntimeEnhancementTargetOutcomeWitness { return nil }
	var reads atomic.Int64
	c.ports.observationPending = func() bool { reads.Add(1); return true }
	wake := make(chan struct{}, 1)
	done := make(chan struct{})
	go func() { defer close(done); c.runWorker(wake) }()
	wake <- struct{}{}
	until := time.Now().Add(180 * time.Millisecond)
	for time.Now().Before(until) {
		select {
		case wake <- struct{}{}:
		default:
		}
		time.Sleep(time.Millisecond)
	}
	c.mu.Lock()
	c.ports.observationPending = func() bool { return false }
	c.mu.Unlock()
	close(wake)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("existing retry worker did not close")
	}
	if got := reads.Load(); got < 2 || got > 6 {
		t.Fatalf("pending hint created busy-loop or lost retry: %d", got)
	}
}

func TestScopedDatagramControllerSharedDrainNeverExceedsCoreBatchAndServesBothProtocols(t *testing.T) {
	for _, size := range []int{-1, 0, 1, 2, 3, 32, 63, 64, 65, 256} {
		for _, count := range [][2]int{{0, 0}, {64, 0}, {0, 64}, {128, 128}, {1, 128}, {128, 1}} {
			tcpCount, udpCount := count[0], count[1]
			calls := 0
			drain := func(protocol string, available *int) func(int) []appservice.RuntimeEnhancementTargetOutcomeWitness {
				return func(limit int) []appservice.RuntimeEnhancementTargetOutcomeWitness {
					calls++
					if limit <= 0 || limit > 64 {
						t.Fatalf("invalid per-queue budget=%d", limit)
					}
					n := min(limit, *available)
					*available -= n
					rows := make([]appservice.RuntimeEnhancementTargetOutcomeWitness, n)
					for i := range rows {
						rows[i] = datagramControllerQueueRow{protocol: protocol}
					}
					return rows
				}
			}
			rows := drainScopedEnhancementOutcomeBatch(size, drain("tcp", &tcpCount), drain("udp", &udpCount))
			if size <= 0 {
				if calls != 0 || len(rows) != 0 {
					t.Fatal("non-positive batch drained authority queues")
				}
				continue
			}
			limit := min(size, 64)
			if len(rows) != min(limit, count[0]+count[1]) || len(rows) > 64 || calls > 3 {
				t.Fatalf("lost/unbounded shared drain size=%d counts=%v result=%d calls=%d", size, count, len(rows), calls)
			}
			if size >= 2 && count[0] > 0 && count[1] > 0 {
				seen := map[string]bool{}
				for _, row := range rows {
					seen[row.Facts().Kind] = true
				}
				if !seen["tcp"] || !seen["udp"] {
					t.Fatal("one live protocol starved")
				}
			}
		}
	}
}

func TestScopedDatagramControllerUsesExistingFourBatchFlushAndExactOwner(t *testing.T) {
	c, service, _, _, _, _ := scopedControllerFixture(t)
	learner := &appservice.RuntimeEnhancementTargetLearner{}
	c.learner, c.service = learner, service
	c.ports.learnerCurrent = func(*appservice.RuntimeEnhancementTargetLearner) bool { return true }
	tcpLeft, udpLeft, total := 128, 128, 0
	maker := func(protocol string, available *int) func(int) []appservice.RuntimeEnhancementTargetOutcomeWitness {
		return func(limit int) []appservice.RuntimeEnhancementTargetOutcomeWitness {
			n := min(limit, *available)
			*available -= n
			rows := make([]appservice.RuntimeEnhancementTargetOutcomeWitness, n)
			for i := range rows {
				rows[i] = datagramControllerQueueRow{protocol: protocol}
			}
			return rows
		}
	}
	c.ports.drain = func(limit int) []appservice.RuntimeEnhancementTargetOutcomeWitness {
		return drainScopedEnhancementOutcomeBatch(limit, maker("tcp", &tcpLeft), maker("udp", &udpLeft))
	}
	c.ports.ingest = func(_ context.Context, owner *appservice.RuntimeEnhancementTargetLearner, rows []appservice.RuntimeEnhancementTargetOutcomeWitness) error {
		if owner != learner || len(rows) != 64 {
			t.Fatal("mixed protocols lost original owned learner or batch budget")
		}
		total += len(rows)
		return nil
	}
	if err := c.flush(t.Context(), service); err != nil || total != 256 || tcpLeft != 0 || udpLeft != 0 {
		t.Fatal("production cooperative flush dropped/expanded bounded mixed queues", total, tcpLeft, udpLeft, err)
	}
}
