package appservice

import (
	"reflect"
	"testing"
	"time"
)

func TestScopedLearningBusyReadKeepsOriginalEvidenceAndDoesNotRetireOrRenew(t *testing.T) {
	_, learner, lease, query, _, clock := enhancementLearningFixture(t)
	query.OriginalCandidateIdentity = query.Candidates[0].Identity
	now := clock.Add(10)
	facts := RuntimeEnhancementTargetOutcome{Query: query, CandidateIdentity: query.Candidates[0].Identity,
		AttemptID: "original-connect-before-busy-read", Kind: "target_tcp_connected", StartedAtUnixMS: now - 5, ObservedAtUnixMS: now}
	witness := &connectTimingTestWitness{enhancementLearningTestWitness: &enhancementLearningTestWitness{
		lease: lease, current: true, facts: facts}, elapsed: 5 * time.Millisecond, valid: true}
	result, err := learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{witness})
	if err != nil || result.Accepted != 1 {
		t.Fatal("original independently admitted timing unavailable", result, err)
	}
	originalView, originalBinding := learner.private.cache.view.Load(), lease.Binding()
	store := learner.private.collection.private.store
	store.mu.Lock()
	_, available := learner.Read(lease, query, now)
	store.mu.Unlock()
	if !available || learner.private.collection.private.retired.Load() || learner.private.cache.view.Load() != originalView {
		t.Fatal("unrelated Core read lock suppressed committed evidence, retired authority or changed raw evidence")
	}
	health, available := learner.Read(lease, query, now)
	if !available || len(health.Health) != 1 || health.Health[0].Health.ConnectLatencyP50MS != 5 ||
		!reflect.DeepEqual(originalBinding, lease.Binding()) || learner.private.cache.view.Load() != originalView {
		t.Fatal("same-source read after contention lost facts or renewed the original issuance", health)
	}
}
