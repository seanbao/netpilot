package appservice

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/seanbao/netpilot/internal/routing"
)

// A lost source after write must not discard the diagnostic on the next
// unrelated commit, or resurrect a previously live receipt evicted by it.
func TestScopedWithdrawalSameKeyRetainsOnlySurvivingLiveFacts(t *testing.T) {
	for _, count := range []int{1, 16} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			store, err := newFileStore(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			svc, l, lease, q, _, clock := enhancementLearningFixtureWithStore(t, store)
			defer svc.Close()
			ingest := func(ws ...RuntimeEnhancementTargetOutcomeWitness) (RuntimeEnhancementTargetIngestResult, error) {
				return l.IngestPending(t.Context(), ws)
			}
			row := func(id string, query RuntimeEnhancementTargetQuery) *enhancementNonFlowSettlementWitness {
				facts := enhancementNonFlowSettlementFacts(lease, query, clock.Add(10), id)
				return &enhancementNonFlowSettlementWitness{enhancementLearningTestWitness: &enhancementLearningTestWitness{lease: lease, current: true, facts: facts}}
			}
			first := row("confirmed", q)
			if r, e := ingest(first); e != nil || r.Accepted != 1 || first.acknowledgements != 1 {
				t.Fatal(r, e)
			}
			key, ok := l.private.key(lease, q, clock.Load())
			if !ok {
				t.Fatal("missing key")
			}
			old := l.private.cache.view.Load().entries[key]
			denied := row("withheld", q)
			denied.onCurrent = func() {
				if events, adoptions := enhancementNonFlowRetainedCounts(store, "withheld"); events == 1 && adoptions == 1 {
					denied.current = false
				}
			}
			batch := []RuntimeEnhancementTargetOutcomeWitness{denied}
			for i := 1; i < count; i++ {
				batch = append(batch, row(fmt.Sprintf("attempt:%d", i), q))
			}
			if r, e := ingest(batch...); e != ErrRuntimeEnhancementObservationPending || r.Accepted != 0 || denied.acknowledgements != 0 || denied.current {
				t.Fatal("missing postcommit withdrawal", r, e)
			}
			contains := func(snapshot routing.TargetEvidenceSnapshot, id string) bool {
				for _, rec := range snapshot.Records {
					for _, ev := range rec.Events {
						if ev.AttemptID == id {
							return true
						}
					}
				}
				return false
			}
			current := l.private.cache.view.Load().entries[key]
			shouldRetain := count < 16
			if current.nativeAuthenticated && contains(current.snapshot, "withheld") || (current.nativeAuthenticated && contains(current.snapshot, "confirmed")) != shouldRetain {
				t.Fatal("withdrawal kept a pruned event or authenticated a new one")
			}
			if !contains(current.recordedEvidence(), "withheld") || contains(current.recordedEvidence(), "confirmed") != shouldRetain {
				t.Fatal("post-commit view lost durable receipts")
			}
			raw := cloneScopedCacheEntry(store.state.RuntimeScopedTargetCache.Entries[0])
			if !reflect.DeepEqual(raw, current.stored(key)) {
				t.Fatal("withdrawal changed the persisted row")
			}
			if !contains(old.snapshot, "confirmed") || contains(old.snapshot, "withheld") {
				t.Fatal("withdrawal mutated a published snapshot")
			}
			other := q
			other.Target.Identity.Value = "unrelated.example"
			if r, e := ingest(row("additional", other)); e != nil || r.Accepted != 1 {
				t.Fatal(r, e)
			}
			if a, b := enhancementNonFlowRetainedCounts(store, "withheld"); a != 1 || b != 1 {
				t.Fatal("unrelated commit dropped the diagnostic", a, b)
			}
			for _, v := range store.state.RuntimeScopedTargetCache.Entries {
				if v.Key == key && !reflect.DeepEqual(v, raw) {
					t.Fatal("unrelated commit changed an unconfirmed receipt")
				}
			}
			// A different event cannot confirm the withdrawn batch. The original
			// carrier can only settle its own event and never the other rows.
			denied.onCurrent = nil
			denied.current = true
			if r, e := ingest(denied); e != nil || r.Accepted != 1 || denied.acknowledgements != 1 {
				t.Fatal("original retry not settled", r, e)
			}
			confirmed := l.private.cache.view.Load().entries[key]
			if !confirmed.nativeAuthenticated || !contains(confirmed.snapshot, "withheld") || contains(confirmed.snapshot, "attempt:1") || contains(confirmed.snapshot, "confirmed") != shouldRetain {
				t.Fatal("unrelated receipts gained or lost authority")
			}
			if _, e := store.coreState.Load(); e != nil {
				t.Fatal(e)
			}
		})
	}
}

type revocableSetupFailure struct {
	*scopedDatagramSetupFailureTestWitness
	valid func() bool
}

func (w *revocableSetupFailure) TargetDatagramSetupFailed() bool { return w.valid() }

func TestScopedDatagramSetupProofMustSurviveCommit(t *testing.T) {
	for _, mode := range []string{"before", "after", "duplicate"} {
		t.Run(mode, func(t *testing.T) {
			f, original := scopedDatagramTest(t, false)
			original.facts.UploadBytes, original.facts.DownloadBytes, original.facts.ElapsedMS = 0, 0, 0
			original.facts.Kind, original.facts.ErrorKind = "adapter_error", "connection_refused"
			w := &revocableSetupFailure{scopedDatagramSetupFailureTestWitness: &scopedDatagramSetupFailureTestWitness{enhancementLearningTestWitness: original.enhancementLearningTestWitness}, valid: func() bool { return true }}
			store := f.svc.stateStore()
			run := func() (RuntimeEnhancementTargetIngestResult, error) {
				return f.learner.IngestPending(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{w})
			}
			if mode == "duplicate" {
				if r, e := run(); e != nil || r.Accepted != 1 || !w.settled {
					t.Fatal(r, e)
				}
				w.settled = false
			}
			v := store.version
			seen := false
			w.valid = func() bool {
				if mode == "after" {
					return store.version == v
				}
				if seen {
					return false
				}
				seen = true
				return true
			}
			r, err := run()
			if w.settled || r.Accepted != 0 {
				t.Fatal("setup proof disappeared but was acknowledged", r, err)
			}
			if mode != "duplicate" && err != ErrRuntimeEnhancementObservationPending {
				t.Fatal("lost retry", r, err)
			}
			if (mode == "after") != (store.version != v) {
				t.Fatal("lost transaction boundary")
			}
			w.valid = func() bool { return true }
			if r, e := run(); e != nil || !w.settled {
				t.Fatal("retry lost", r, e)
			}
		})
	}
}

func TestScopedDatagramDuplicateMustStillBeRetainedAfterBatch(t *testing.T) {
	f, w := scopedDatagramTest(t, false)
	if r, e := f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{w}); e != nil || r.Accepted != 1 || w.ack == nil {
		t.Fatal(r, e)
	}
	w.ack = nil
	rows := []RuntimeEnhancementTargetOutcomeWitness{w}
	for i := range 16 {
		rows = append(rows, datagramReceiptNext(f, w, fmt.Sprintf("new:%d", i), 1))
	}
	r, err := f.learner.Ingest(t.Context(), rows)
	if err != nil || r.Accepted != 16 || r.Ignored != 1 {
		t.Fatal(r, err)
	}
	if present, _ := scopedDatagramAttemptRetained(f.entry(t), w.exchange, nil); present || w.ack != nil {
		t.Fatal("early ACK for a receipt evicted by the same batch")
	}
	for _, v := range rows[1:] {
		if v.(*scopedDatagramTestWitness).ack == nil {
			t.Fatal("retained current exchange not acknowledged")
		}
	}
}
