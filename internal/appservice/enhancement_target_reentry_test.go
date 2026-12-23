package appservice

import (
	"testing"

	"github.com/seanbao/netpilot/internal/routing"
)

// A raw row and a fresh observation can share a key after a lost final
// receipt fence. One genuine witness cannot vouch for a different attempt.
func TestScopedColdRowDoesNotInheritTrustFromAnotherAttempt(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, l, lease, q, _, clock := enhancementLearningFixtureWithStore(t, store)
	defer svc.Close()
	first, other := q.Candidates[0].Identity, q.Candidates[1].Identity
	enhancementLearningIngest(t, l, lease, q, clock, "earlier-1", first, "adapter_error", "connection_refused")
	enhancementLearningIngest(t, l, lease, q, clock, "earlier-2", first, "adapter_error", "connection_refused")
	view := newRuntimeEnhancementTargetLearningStore(store.state.RuntimeScopedTargetCache).view.Load()
	l.private.cache.view.Store(view)
	if _, ok := l.Read(lease, q, clock.Load()); ok {
		t.Fatal("raw row affected routing")
	}
	for i, attempt := range []string{"fresh-1", "fresh-2"} {
		enhancementLearningIngest(t, l, lease, q, clock, attempt, other, "two_way", "")
		health, ok := l.Read(lease, q, clock.Load())
		if !ok || len(health.Health) != 1 || health.Health[0].Identity != other || health.Health[0].Health.State != routing.PathHealthHealthy {
			t.Fatalf("saw %d paths after fresh attempt %d, expected only newly witnessed path", len(health.Health), i)
		}
	}
	loaded, err := store.coreState.Load()
	if err != nil {
		t.Fatal(err)
	}
	requests := map[string]bool{}
	for _, entry := range loaded.state.RuntimeScopedTargetCache.Entries {
		for _, record := range entry.Snapshot.Records {
			for _, event := range record.Events {
				requests[event.RequestID] = true
			}
		}
	}
	if len(requests) != 4 {
		t.Fatal("lost inert diagnostic history", requests)
	}
}
