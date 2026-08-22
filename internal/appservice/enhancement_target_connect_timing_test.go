package appservice

import (
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// Trusted Native port, not actual socket proof. The separate vendor/Native
// constructor tests must establish the timing's real origin and actor join.
type connectTimingTestWitness struct {
	*enhancementLearningTestWitness
	elapsed time.Duration
	valid   bool
	foreign bool
}

func (w *connectTimingTestWitness) TargetTCPConnectTiming() (RuntimeEnhancementTargetConnectTiming, bool) {
	attempt := w.facts.AttemptID
	if w.foreign {
		attempt = "another-native-attempt"
	}
	return RuntimeEnhancementTargetConnectTiming{AttemptID: attempt, CandidateIdentity: w.facts.CandidateIdentity, Elapsed: w.elapsed,
		StartedAtUnixMS: w.facts.StartedAtUnixMS, FinishedAtUnixMS: w.facts.ObservedAtUnixMS}, w.valid
}

func TestScopedConnectTimingRequiresIndependentReceiptAndKeepsCloseDurationSeparate(t *testing.T) {
	svc, learner, lease, query, _, clock := enhancementLearningFixture(t)
	query.OriginalCandidateIdentity = query.Candidates[0].Identity
	now := clock.Add(10)
	facts := RuntimeEnhancementTargetOutcome{Query: query, CandidateIdentity: query.Candidates[0].Identity,
		AttemptID: "connect-receipt-1", Kind: "target_tcp_connected", StartedAtUnixMS: now - 5, ObservedAtUnixMS: now, ElapsedMS: 90_000}
	metadataOnly := &enhancementLearningTestWitness{lease: lease, current: true, facts: facts}
	result, err := learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{metadataOnly})
	if err != nil || result.Accepted != 0 || result.Ignored != 1 {
		t.Fatal("caller timing metadata became success", result, err)
	}
	witness := &connectTimingTestWitness{enhancementLearningTestWitness: metadataOnly, elapsed: 7 * time.Millisecond, valid: true}
	result, err = learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{witness})
	if err != nil || result.Accepted != 1 {
		t.Fatal("independently authenticated timing not admitted", result, err)
	}
	health, ok := learner.Read(lease, query, clock.Load())
	if !ok || len(health.Health) != 1 || health.Health[0].Health.ConnectLatencyP50MS != 7 || health.Health[0].Health.ConnectLatencyP95MS != 0 {
		t.Fatal("actual connect timing lost or duration/tail fabricated", health)
	}
	enhancementLearningIngest(t, learner, lease, query, clock, "long-established-close", query.Candidates[0].Identity, "two_way", "")
	health, ok = learner.Read(lease, query, clock.Load())
	if !ok || health.Health[0].Health.ConnectLatencyP50MS != 7 || health.Health[0].Health.ConnectLatencyP95MS != 0 {
		t.Fatal("closing an established stream erased/replaced independent timing", health)
	}
	read, err := svc.ReadRuntimeEnhancementTargetCache(t.Context(), RuntimeEnhancementTargetCacheRequest{ProfileID: lease.Binding().ProfileID, NowUnixMS: clock.Load()})
	if err != nil || len(read.Entries) != 1 {
		t.Fatal(err)
	}
	for _, record := range read.Entries[0].Evidence.Records {
		if record.Key.Level == routing.TargetEvidenceDial && record.Summary.LatencyP50MS != 7 {
			t.Fatal("stored original timing was replaced by DTO elapsed")
		}
	}
	enhancementLearningIngest(t, learner, lease, query, clock, "new-refusal-1", query.Candidates[0].Identity, "adapter_error", "connection_refused")
	enhancementLearningIngest(t, learner, lease, query, clock, "new-refusal-2", query.Candidates[0].Identity, "adapter_error", "connection_refused")
	enhancementLearningIngest(t, learner, lease, query, clock, "old-flow-late-close", query.Candidates[0].Identity, "two_way", "")
	health, ok = learner.Read(lease, query, clock.Load())
	if !ok || health.Health[0].Health.State != routing.PathHealthUnhealthy {
		t.Fatal("old connected bytes/timing bypassed newer target-local cooldown", health)
	}
}

func TestScopedConnectTimingInvalidPrivateFacetDoesNotBecomeHealth(t *testing.T) {
	for _, elapsed := range []time.Duration{-time.Nanosecond, 121 * time.Second} {
		_, learner, lease, query, _, clock := enhancementLearningFixture(t)
		now := clock.Add(10)
		witness := &connectTimingTestWitness{enhancementLearningTestWitness: &enhancementLearningTestWitness{lease: lease, current: true,
			facts: RuntimeEnhancementTargetOutcome{Query: query, CandidateIdentity: query.Candidates[0].Identity, AttemptID: "invalid-timing", Kind: "target_tcp_connected",
				StartedAtUnixMS: now - 5, ObservedAtUnixMS: now}}, elapsed: elapsed, valid: true}
		result, err := learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{witness})
		if err != nil || result.Accepted != 0 || result.Ignored != 1 {
			t.Fatal("invalid private timing accepted", result, err)
		}
	}
}

func TestScopedConnectTimingForeignAttemptCannotBorrowReceipt(t *testing.T) {
	_, learner, lease, query, _, clock := enhancementLearningFixture(t)
	now := clock.Add(10)
	witness := &connectTimingTestWitness{enhancementLearningTestWitness: &enhancementLearningTestWitness{lease: lease, current: true,
		facts: RuntimeEnhancementTargetOutcome{Query: query, CandidateIdentity: query.Candidates[0].Identity, AttemptID: "this-native-attempt", Kind: "target_tcp_connected",
			StartedAtUnixMS: now - 5, ObservedAtUnixMS: now}}, elapsed: time.Millisecond, valid: true, foreign: true}
	result, err := learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{witness})
	if err != nil || result.Accepted != 0 || result.Ignored != 1 {
		t.Fatal("foreign native receipt was joined by similar target/name", result, err)
	}
}
