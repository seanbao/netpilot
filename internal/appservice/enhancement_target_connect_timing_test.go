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

// The target socket can open quickly but yield no downstream bytes. A
// verified connect and an answered exchange are different observations.
func TestScopedUnansweredChallengerCannotBeatWorkingOriginalOnDialAlone(t *testing.T) {
	for _, direction := range []string{"direct", "proxy"} {
		t.Run(direction, func(t *testing.T) {
			_, l, lease, q, _, clock := enhancementLearningFixture(t)
			q.Candidates[1].Direction = direction
			a, b := q.Candidates[0].Identity, q.Candidates[1].Identity
			q.OriginalCandidateIdentity = a
			enhancementLearningIngest(t, l, lease, q, clock, "answered", a, "two_way", "")
			ingest := func(w RuntimeEnhancementTargetOutcomeWitness) {
				t.Helper()
				if r, err := l.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{w}); err != nil || r.Accepted != 1 {
					t.Fatal("observation", r, err)
				}
			}
			start := clock.Load()
			connect := &enhancementLearningTestWitness{lease: lease, current: true, facts: RuntimeEnhancementTargetOutcome{
				Query: q, AttemptID: "trial-socket", CandidateIdentity: b, Kind: "target_tcp_connected",
				StartedAtUnixMS: start, ObservedAtUnixMS: clock.Add(17), ElapsedMS: 17,
			}}
			ingest(&connectTimingTestWitness{enhancementLearningTestWitness: connect, valid: true, elapsed: 17 * time.Millisecond})
			if h, ok := l.Read(lease, q, clock.Load()); !ok || len(h.Health) != 1 || h.Health[0].Identity != a {
				t.Fatal("in-flight comparison prematurely displaced the responding original", h.Health)
			}
			terminal := connect.facts
			terminal.Kind, terminal.UploadBytes, terminal.ElapsedMS, terminal.ObservedAtUnixMS = "transport_closed", 2308, 700, clock.Add(683)
			ingest(&enhancementLearningTestWitness{lease: lease, current: true, facts: terminal})
			h, ok := l.Read(lease, q, clock.Load())
			if !ok {
				t.Fatal("working original evidence lost")
			}
			ranker, err := routing.PrepareScopedNativeRank(l.private.profile, l.private.generation, l.private.collection.Planning().Behavior, q.Candidates)
			if err != nil {
				t.Fatal(err)
			}
			input := routing.ScopedNativeRankInput{NowUnixMS: clock.Load(), ValidUntilUnixMS: lease.Binding().ValidUntilUnixMS, Network: l.private.network,
				MatchKey: routing.RouteMatchKey{Kind: "MATCH"}, Health: h.Health, HealthObservedAtUnixMS: h.ObservedAtUnixMS, HealthValidUntilUnixMS: h.ValidUntilUnixMS}
			r, err := ranker.Rank(input)
			if err != nil || len(r.OrderedCandidateIdentities) != 2 || r.OrderedCandidateIdentities[0] != a {
				t.Fatalf("dial without a reply displaced working path: order=%v err=%v", r.OrderedCandidateIdentities, err)
			}
			if len(h.Health) != 1 || h.Health[0].Identity != a {
				t.Fatal("dial-only evidence still gave a ranking bonus or penalty", h.Health)
			}
			enhancementLearningIngest(t, l, lease, q, clock, "later-reply", b, "two_way", "")
			h, ok = l.Read(lease, q, clock.Load())
			if !ok || len(h.Health) != 2 {
				t.Fatal("a later reply did not restore the candidate", h.Health)
			}
			for _, row := range h.Health {
				if row.Identity == b && (row.Health.ConnectLatencyP50MS != 17 || row.Health.State != routing.PathHealthHealthy || row.Health.ConsecutiveFailures != 0) {
					t.Fatal("timing lost or silence treated as a failure", row.Health)
				}
			}
		})
	}
}
