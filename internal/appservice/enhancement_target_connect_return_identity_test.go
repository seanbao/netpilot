package appservice

import (
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

func TestScopedConnectTimingAndAdapterReturnKeepOnePhysicalAttemptAndDistinctFacts(t *testing.T) {
	for _, reverse := range []bool{false, true} {
		t.Run(map[bool]string{false: "timing-first", true: "return-first"}[reverse], func(t *testing.T) {
			svc, learner, lease, query, _, clock := enhancementLearningFixture(t)
			query.OriginalCandidateIdentity = query.Candidates[0].Identity
			now := clock.Add(10)
			facts := RuntimeEnhancementTargetOutcome{Query: query, CandidateIdentity: query.Candidates[0].Identity,
				AttemptID: "one-real-private-flow", Kind: "target_tcp_connected", StartedAtUnixMS: now - 5, ObservedAtUnixMS: now}
			timing := &connectTimingTestWitness{enhancementLearningTestWitness: &enhancementLearningTestWitness{
				lease: lease, current: true, facts: facts}, elapsed: 5 * time.Millisecond, valid: true}
			returnFacts := facts
			returnFacts.Kind = "adapter_return"
			returned := &enhancementLearningTestWitness{lease: lease, current: true, facts: returnFacts}
			order := []RuntimeEnhancementTargetOutcomeWitness{timing, returned}
			if reverse {
				order[0], order[1] = order[1], order[0]
			}
			for _, witness := range order {
				result, err := learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{witness})
				if err != nil || result.Accepted != 1 || result.Ignored != 0 {
					t.Fatal("same physical attempt's distinct authenticated facts collided", result, err)
				}
			}
			before, err := svc.ReadRuntimeEnhancementTargetCache(t.Context(), RuntimeEnhancementTargetCacheRequest{ProfileID: lease.Binding().ProfileID, NowUnixMS: now})
			if err != nil || len(before.Entries) != 1 {
				t.Fatal(err, before)
			}
			known, unknown := 0, 0
			for _, record := range before.Entries[0].Evidence.Records {
				if record.Key.Level != routing.TargetEvidenceDial {
					continue
				}
				known += int(record.Summary.SuccessCount)
				unknown += int(record.Summary.UnknownCount)
				for _, event := range record.Events {
					if event.AttemptID != facts.AttemptID {
						t.Fatal("physical identity was rebased", event)
					}
				}
			}
			if known != 1 || unknown != 1 {
				t.Fatal("unknown return duplicated or replaced known timing", known, unknown)
			}
			for _, witness := range order {
				if _, err := learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{witness}); err != nil {
					t.Fatal(err)
				}
			}
			after, err := svc.ReadRuntimeEnhancementTargetCache(t.Context(), RuntimeEnhancementTargetCacheRequest{ProfileID: lease.Binding().ProfileID, NowUnixMS: now})
			if err != nil || len(after.Entries) != 1 {
				t.Fatal(err)
			}
			for _, record := range after.Entries[0].Evidence.Records {
				if record.Key.Level == routing.TargetEvidenceDial && (record.Summary.SuccessCount != 1 || record.Summary.UnknownCount != 1) {
					t.Fatal("replay increased evidence", record.Summary)
				}
			}
			conflict := *timing
			conflict.elapsed = 9 * time.Millisecond
			result, err := learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{&conflict})
			if err != nil || result.Accepted != 0 || result.Ignored != 1 {
				t.Fatal("changed actual timing bypassed duplicate protection", result, err)
			}
		})
	}
}
