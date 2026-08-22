package appservice

import (
	"reflect"
	"testing"

	"github.com/seanbao/netpilot/internal/routing"
)

// Trusted-port Core regression, not physical transport proof: a later unknown
// observation may be retained, but cannot replace the original confirmed
// bidirectional evidence, invent path failure or renew its deadline.
func TestEnhancementTargetLearningNetworkNoiseKeepsOriginalQualifiedEvidence(t *testing.T) {
	for _, kind := range []string{"adapter_error", "cancelled", "no_attempt"} {
		t.Run(kind, func(t *testing.T) {
			f := newSelectionFixture(t)
			t.Cleanup(func() { _ = f.svc.Close() })
			f.sample(t, 0, "noise-original-completed", "transport_closed", 5)
			before, ok := f.learner.Read(f.lease, f.query, f.clock.Load())
			if !ok || len(before.Health) != 1 || before.Health[0].Identity != f.query.Candidates[0].Identity {
				t.Fatal("original qualified target evidence missing", before)
			}
			ranked, ticket := f.prepare(t)
			key := ticket.private.key
			original := f.learner.private.cache.view.Load().entries[key]
			if len(original.snapshot.Records) != 1 || original.snapshot.Records[0].Key.Level != routing.TargetEvidenceBidirectional ||
				original.snapshot.Records[0].Summary.SuccessCount != 1 || original.snapshot.Records[0].Summary.FailureCount != 0 {
				t.Fatal("fixture lacks independently qualified original bidirectional evidence")
			}
			binding := f.lease.Binding()
			profiles := cloneStateFile(f.svc.stateStore().state).Profiles
			for i := 0; i < 3; i++ {
				now := f.clock.Add(10)
				facts := RuntimeEnhancementTargetOutcome{Query: f.query, CandidateIdentity: f.query.Candidates[0].Identity,
					AttemptID: string(rune('a'+i)) + ":network-noise:" + kind, Kind: kind, ErrorKind: "dial_error",
					StartedAtUnixMS: now - 5, ObservedAtUnixMS: now, ElapsedMS: 5,
					NativeChain: f.chains[f.query.Candidates[0].Identity]}
				result, err := f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{
					&enhancementLearningTestWitness{lease: f.lease, current: true, facts: facts}})
				if err != nil || result.Accepted+result.Ignored != 1 {
					t.Fatal("bounded original unknown/control observation failed", result, err)
				}
				if kind != "adapter_error" && result.Accepted != 0 {
					t.Fatal("control-only occurrence gained learning authority", result)
				}
			}
			after, ok := f.learner.Read(f.lease, f.query, f.clock.Load())
			if !ok || !reflect.DeepEqual(before.Health, after.Health) || after.ValidUntilUnixMS != before.ValidUntilUnixMS {
				t.Fatal("network noise changed the qualified health or original deadline", before, after)
			}
			current := f.learner.private.cache.view.Load().entries[key]
			preserved := false
			for _, record := range current.snapshot.Records {
				if record.Summary.FailureCount != 0 {
					t.Fatal("unknown network/control occurrence became target path failure", record.Summary)
				}
				if record.Key == original.snapshot.Records[0].Key {
					preserved = reflect.DeepEqual(record, original.snapshot.Records[0])
				}
			}
			next, _ := f.prepare(t)
			if !preserved || !reflect.DeepEqual(next.OrderedCandidateIdentities, ranked.OrderedCandidateIdentities) ||
				!reflect.DeepEqual(binding, f.lease.Binding()) || !reflect.DeepEqual(profiles, f.svc.stateStore().state.Profiles) {
				t.Fatal("noise erased evidence, changed current ranking, consent or user profiles")
			}
		})
	}
}
