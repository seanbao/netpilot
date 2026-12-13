package appservice

import (
	"context"
	"fmt"
	"reflect"
	"testing"
	"time"
)

func TestCompletedResponsePriorsSurviveUnrelatedReceiptWithdrawal(t *testing.T) {
	for _, boundary := range []string{"clear", "revoke", "runtime-generation", "expiry"} {
		t.Run(boundary, func(t *testing.T) { checkCompletedResponsePriors(t, boundary) })
	}
}

func checkCompletedResponsePriors(t *testing.T, boundary string) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, l, lease, q, reader, clock := enhancementLearningFixtureWithStore(t, store)
	t.Cleanup(func() { _ = svc.Close() })
	q.OriginalCandidateIdentity = q.Candidates[0].Identity
	key, ok := l.private.key(lease, q, clock.Load())
	if !ok {
		t.Fatal("no scoped key")
	}
	chains := [2]*scopedChainTestCustody{scopedChainCustodyForTest(q.Candidates[0].Identity, 1), scopedChainCustodyForTest(q.Candidates[1].Identity, 1)}
	for index, ms := range []int64{180, 75} {
		for i := 0; i < 3; i++ {
			id := fmt.Sprintf("settled-prior-%d-%d", index, i)
			flow := scopedChainOpenedForTest(t, l, lease, q, clock, id, q.Candidates[index].Identity, nil, chains[index])
			progress := responseStartFirstFacts(flow, time.Duration(ms)*time.Millisecond)
			clock.Store(progress.ObservedAtUnixMS)
			witness := &responseStartTestWitness{enhancementLearningTestWitness: &enhancementLearningTestWitness{lease: lease, current: true, facts: progress}, valid: true, timing: RuntimeEnhancementResponseStartTiming{AttemptID: id, CandidateIdentity: q.Candidates[index].Identity, StartedAtUnixMS: flow.private.facts.ObservedAtUnixMS, FinishedAtUnixMS: progress.ObservedAtUnixMS, Elapsed: time.Duration(ms) * time.Millisecond}}
			if r, e := l.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{witness}); e != nil || r.Accepted != 1 {
				t.Fatal("progress", r, e)
			}
			close := scopedTransferNextFacts(flow, clock, 2, 40*time.Millisecond, 1024)
			close.Kind = "transport_closed"
			close.Windows[0].Terminal = true
			if r, e := l.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{&enhancementLearningTestWitness{lease: lease, current: true, facts: close}}); e != nil || r.Accepted != 1 || !flow.TerminalSettled() {
				t.Fatal("genuine terminal", r, e)
			}
		}
	}
	before := l.private.cache.view.Load().entries[key]
	initial, ok := l.Read(lease, q, clock.Load())
	if !ok || len(initial.Health) != 2 || len(before.responseStarts) != 6 {
		t.Fatal("insufficient precondition", len(before.responseStarts), len(initial.Health))
	}
	for _, row := range initial.Health {
		if row.Health.ResponseStartSampleCount != 3 {
			t.Fatal("missing original current rank evidence", row.Health)
		}
	}
	// This stream's first I/O did settle, but the stream has never settled its terminal.
	f := scopedChainOpenedForTest(t, l, lease, q, clock, "active-broken", q.Candidates[0].Identity, nil, chains[0])
	p := responseStartFirstFacts(f, 20*time.Millisecond)
	clock.Store(p.ObservedAtUnixMS)
	wP := &responseStartTestWitness{enhancementLearningTestWitness: &enhancementLearningTestWitness{lease: lease, current: true, facts: p}, valid: true, timing: RuntimeEnhancementResponseStartTiming{AttemptID: p.AttemptID, CandidateIdentity: p.CandidateIdentity, StartedAtUnixMS: f.private.facts.ObservedAtUnixMS, FinishedAtUnixMS: p.ObservedAtUnixMS, Elapsed: 20 * time.Millisecond}}
	if r, e := l.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{wP}); e != nil || r.Accepted != 1 {
		t.Fatal(r, e)
	}
	facts := scopedTransferNextFacts(f, clock, 2, 100*time.Millisecond, 1024)
	w := &enhancementLearningTestWitness{lease: lease, current: true, facts: facts}
	didFail := false
	w.onCurrent = func() {
		for _, e := range store.state.RuntimeScopedTargetCache.Entries {
			if e.Key == key {
				for _, r := range e.Snapshot.Records {
					for _, event := range r.Events {
						if event.AttemptID == "active-broken:2" && event.ObservedAtUnixMS == facts.ObservedAtUnixMS {
							didFail = true
							w.current = false
						}
					}
				}
			}
		}
	}
	r, e := l.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{w})
	if !didFail || e != ErrRuntimeEnhancementTargetLearning || r.Accepted != 0 || f.TerminalSettled() || !lease.Current() {
		t.Fatal("failed to isolate a single late receipt", didFail, e, r)
	}
	current := l.private.cache.view.Load().entries[key]
	if !reflect.DeepEqual(before.responseStarts, current.responseStarts) {
		t.Fatalf("response starts after separate failed receipt: before=%d after=%d", len(before.responseStarts), len(current.responseStarts))
	}
	after, ok := l.Read(lease, q, clock.Load())
	if !ok || len(after.Health) != 2 {
		t.Fatal("no rank after withdrawal")
	}
	for _, row := range after.Health {
		if row.Health.ResponseStartSampleCount != 3 {
			t.Fatal("previous completed leaves lost their current ranking", row.Health)
		}
	}
	if current.shortOffer != nil || current.trial != nil {
		t.Fatal("withdrawal returned spendable authority")
	}
	for _, r := range newRuntimeEnhancementTargetLearningStore(runtimeEnhancementTargetCacheStateFromView(l.private.cache.view.Load())).view.Load().entries {
		if len(r.responseStarts) != 0 {
			t.Fatal("raw cold load reconstructed private prior")
		}
	}
	chains[0].current.Store(false)
	for i, candidate := range q.Candidates {
		got := len(scopedResponseStartSamples(current, candidate.Identity, clock.Load(), true))
		want := 3
		if i == 0 {
			want = 0
		}
		if got != want {
			t.Fatal("leaf current fence", i, got, want)
		}
	}

	b := lease.Binding()
	now := time.UnixMilli(clock.Add(1))
	switch boundary {
	case "clear":
		req := RuntimeEnhancementTargetCacheRequest{ProfileID: b.ProfileID, Target: &q.Target.Identity, NowUnixMS: now.UnixMilli()}
		out, err := svc.ClearRuntimeEnhancementTargetCache(t.Context(), req)
		if err != nil || out.AffectedTargets != 1 {
			t.Fatal("explicit clear", out, err)
		}
		req.SnapshotID = out.SnapshotID
		if _, err = svc.RestoreRuntimeEnhancementTargetCache(t.Context(), req); err != nil {
			t.Fatal(err)
		}
		entry := l.private.cache.view.Load().entries[key]
		if len(entry.responseStarts) != 0 || entry.completedPassive != nil {
			t.Fatal("historical restore minted private clock evidence")
		}
	case "revoke":
		request := mutationRequestForTest(t, now, 945010, CoreMutationRevokeEnhancementGrant, revokeEnhancementGrantMutationPayload{
			ProfileID: b.ProfileID, RecordID: b.RecordID, ExpectedRecordRevision: b.RecordRevision, ExpectedRecordSHA256: b.RecordSHA256,
			ExpectedCollectionRevision: b.CollectionRevision, ExpectedSlotRevision: b.SlotRevision})
		if out := executeMutationForTest(t, svc, request, now); out.State != MutationStateCommitted {
			t.Fatal(out)
		}
		if _, ok := l.Read(lease, q, now.UnixMilli()); ok {
			t.Fatal("revoked grant could still read old authority")
		}
	case "runtime-generation":
		reader.graph.CaptureID += "-next"
		if _, ok := l.Read(lease, q, now.UnixMilli()); ok {
			t.Fatal("new runtime capture reused old permission")
		}
	case "expiry":
		for _, start := range current.responseStarts {
			if got := len(scopedResponseStartSamples(current, start.CandidateIdentity, start.ValidUntilUnixMS+10000, true)); got != 0 {
				t.Fatal("expired prior was extended")
			}
		}
	}
}
