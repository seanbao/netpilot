package appservice

import (
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

func scopedAdapterHistoryFixture(t *testing.T, store *stateStore) *currentScopedCollection {
	t.Helper()
	c := &currentScopedCollection{f: newLegacyPositiveScopedTransfer(t, store, false), chains: map[string]*scopedChainTestCustody{}}
	for _, candidate := range c.f.query.Candidates {
		c.chains[candidate.Identity] = scopedChainCustodyForTest(candidate.Identity, 1)
	}
	c.newDNS(t, c.f.query.DNSContextID)
	return c
}

// Actual public Core consent and opaque selection tickets over independently
// current trusted Native test ports. This is not Native socket/device evidence.
func scopedAdapterHistoryOutcome(t *testing.T, c *currentScopedCollection, id, kind, errorKind string) {
	t.Helper()
	ranked, ticket := c.prepare(t)
	if !ticket.Current() || len(ranked.OrderedCandidateIdentities) == 0 {
		t.Fatal("missing actual current scoped Rank/ticket")
	}
	actual := ranked.OrderedCandidateIdentities[0]
	now := c.f.clock.Add(10)
	facts := RuntimeEnhancementTargetOutcome{Query: c.occurrence.query, CandidateIdentity: actual,
		AttemptID: id, Kind: kind, ErrorKind: errorKind, StartedAtUnixMS: now - 5, ObservedAtUnixMS: now,
		Selection: &RuntimeEnhancementTargetSelectionFacts{RankBasis: string(ranked.Plan.ReasonCode),
			ActualAttemptLane: "rank_selected", SelectedCandidateIdentity: actual},
		AdapterChain: c.chains[actual].Metadata().AdapterChain}
	got, err := c.f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{
		&enhancementLearningTestWitness{lease: c.f.lease, current: true, facts: facts},
	})
	if err != nil || got.Accepted != 1 || got.Ignored != 0 {
		t.Fatal("original authenticated adapter outcome not admitted", got, err)
	}
}

func TestScopedAdapterHistoryJournalUndoAndSQLiteRestartPreserveOnlyOriginalFacts(t *testing.T) {
	dir := t.TempDir()
	store, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	c := scopedAdapterHistoryFixture(t, store)
	scopedAdapterHistoryOutcome(t, c, "durable-original-adapter", "adapter_return", "")
	original := c.occurrence
	facts := cloneScopedAdoptions(scopedTransferReadForTest(t, c.f.svc, c.f.lease, c.f.clock.Load()).Transfer.Adoptions)
	c.f.clock.Store(original.query.Target.DNSValidUntilUnixMS + 1)
	req := RuntimeEnhancementTargetCacheRequest{ProfileID: c.f.lease.Binding().ProfileID, NowUnixMS: c.f.clock.Load()}
	read, err := c.f.svc.ReadRuntimeEnhancementTargetCache(t.Context(), req)
	if err != nil || len(read.Entries) != 1 {
		t.Fatal("inert history missing before undo", len(read.Entries), err)
	}
	clear := mutationRequestForTest(t, time.UnixMilli(req.NowUnixMS), 984001, CoreMutationClearEnhancementTargetCache,
		ClearRuntimeEnhancementTargetCacheMutationRequest{ProfileID: req.ProfileID, ExpectedCacheRevision: read.CacheRevision, All: &struct{}{}})
	out := executeMutationForTest(t, c.f.svc, clear, time.UnixMilli(req.NowUnixMS))
	receipt, err := DecodeRuntimeEnhancementTargetCacheMutationResult(out.Result)
	if err != nil || out.State != MutationStateCommitted || receipt.AffectedTargets != 1 || receipt.SnapshotID == "" {
		t.Fatal("real journal clear did not capture bounded history", out, err)
	}
	req.NowUnixMS = c.f.clock.Add(10)
	read, err = c.f.svc.ReadRuntimeEnhancementTargetCache(t.Context(), req)
	if err != nil || len(read.Entries) != 0 || read.SavedSnapshotID != receipt.SnapshotID {
		t.Fatal("clear left visible history or lost exact undo snapshot", len(read.Entries), err)
	}
	restore := mutationRequestForTest(t, time.UnixMilli(req.NowUnixMS), 984002, CoreMutationRestoreEnhancementTargetCache,
		RestoreRuntimeEnhancementTargetCacheMutationRequest{ProfileID: req.ProfileID, ExpectedCacheRevision: read.CacheRevision, SnapshotID: receipt.SnapshotID})
	out = executeMutationForTest(t, c.f.svc, restore, time.UnixMilli(req.NowUnixMS))
	if out.State != MutationStateCommitted {
		t.Fatal("real journal history undo failed", out)
	}
	read, err = c.f.svc.ReadRuntimeEnhancementTargetCache(t.Context(), req)
	if err != nil || len(read.Entries) != 1 || !reflect.DeepEqual(facts, read.Entries[0].Transfer.Adoptions) ||
		read.Entries[0].ValidUntilUnixMS != facts[0].ObservedAtUnixMS+routing.DefaultTargetEvidenceLimits().TTLMS {
		t.Fatal("undo lost facts or renewed independent retention", len(read.Entries), err)
	}
	if _, hot := c.f.learner.Read(c.f.lease, original.query, req.NowUnixMS); hot {
		t.Fatal("undo revived original expired DNS learning")
	}
	before := cloneRuntimeEnhancementTargetCacheState(store.state.RuntimeScopedTargetCache)
	replay := executeMutationForTest(t, c.f.svc, restore, time.UnixMilli(c.f.clock.Add(10)))
	if !replay.Replayed || !reflect.DeepEqual(before, store.state.RuntimeScopedTargetCache) {
		t.Fatal("terminal undo replay changed facts/deadlines")
	}
	if err := c.f.svc.Close(); err != nil {
		t.Fatal(err)
	}
	loaded, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	fresh := newServiceWithStore(loaded)
	t.Cleanup(func() { _ = fresh.Close() })
	req.NowUnixMS = c.f.clock.Add(10)
	read, err = fresh.ReadRuntimeEnhancementTargetCache(t.Context(), req)
	if err != nil || len(read.Entries) != 1 || !reflect.DeepEqual(facts, read.Entries[0].Transfer.Adoptions) || len(loaded.enhancementGrantCommitted) != 0 {
		t.Fatal("SQLite restart lost history or revived execution consent", len(read.Entries), err)
	}
	if loaded.scopedEnhancementLearning != nil {
		t.Fatal("a pure diagnostic read allocated an execution learning owner")
	}
	inert := newRuntimeEnhancementTargetLearningStore(loaded.state.RuntimeScopedTargetCache)
	for _, entry := range inert.view.Load().entries {
		if entry.nativeAuthenticated || entry.transferAuthenticated || entry.trial != nil {
			t.Fatal("persisted history reconstructed opaque receipt/trial custody")
		}
	}
}

func TestScopedAdapterHistoryRetainsExpiredDNSFactsWithoutRenewingLearning(t *testing.T) {
	for _, kind := range []string{"adapter_return", "adapter_error"} {
		t.Run(kind, func(t *testing.T) {
			c := newCurrentScopedCollection(t, false)
			original := c.occurrence
			errorKind := ""
			if kind == "adapter_error" {
				errorKind = "connection_refused"
			}
			scopedAdapterHistoryOutcome(t, c, "original-adapter", kind, errorKind)
			before := scopedTransferReadForTest(t, c.f.svc, c.f.lease, c.f.clock.Load())
			if before.Transfer == nil || len(before.Transfer.Adoptions) != 1 || !before.Transfer.HistoricalOnly {
				t.Fatal("admitted actual attempt lacks original inert diagnostic facts")
			}
			facts := cloneScopedAdoptions(before.Transfer.Adoptions)
			c.f.clock.Store(original.query.Target.DNSValidUntilUnixMS + 1)
			state := cloneStateFile(c.f.svc.stateStore().state)
			version := c.f.svc.stateStore().versionLocked()
			if _, ok := c.f.learner.Read(c.f.lease, original.query, c.f.clock.Load()); ok {
				t.Fatal("expired DNS occurrence revived executable health")
			}
			read, err := c.f.svc.ReadRuntimeEnhancementTargetCache(t.Context(), RuntimeEnhancementTargetCacheRequest{
				ProfileID: c.f.lease.Binding().ProfileID, Target: &original.query.Target.Identity, NowUnixMS: c.f.clock.Load(),
			})
			if err != nil || len(read.Entries) != 1 {
				t.Fatalf("expired DNS hid original adapter history: entries=%d err=%v", len(read.Entries), err)
			}
			row := read.Entries[0]
			if row.Transfer == nil || !reflect.DeepEqual(facts, row.Transfer.Adoptions) ||
				row.Transfer.Trial != nil || row.Transfer.ComparisonIdentitySHA256 != "" {
				t.Fatal("historical producer facts changed or became a trial/comparison")
			}
			for _, record := range row.Evidence.Records {
				if len(record.Events) != 0 || record.Summary.SuccessCount != 0 || record.Summary.FailureCount != 0 || record.Summary.ValidUntilUnixMS != 0 {
					t.Fatal("history renewed expired health or replayed a failure")
				}
			}
			if version != c.f.svc.stateStore().versionLocked() || !reflect.DeepEqual(state, c.f.svc.stateStore().state) {
				t.Fatal("diagnostic read changed storage/version/original source deadline")
			}
			// A new independent target occurrence writes through the same cache.
			other := original.query.Target.Identity
			other.Value = "unrelated-history.example"
			c.newDNSTarget(t, original.query.DNSContextID, other)
			scopedAdapterHistoryOutcome(t, c, "unrelated-adapter", "adapter_return", "")
			read, err = c.f.svc.ReadRuntimeEnhancementTargetCache(t.Context(), RuntimeEnhancementTargetCacheRequest{
				ProfileID: c.f.lease.Binding().ProfileID, Target: &original.query.Target.Identity, NowUnixMS: c.f.clock.Load(),
			})
			if err != nil || len(read.Entries) != 1 || !reflect.DeepEqual(facts, read.Entries[0].Transfer.Adoptions) {
				t.Fatal("unrelated accepted write discarded original bounded history", len(read.Entries), err)
			}
			c.f.clock.Store(facts[0].ObservedAtUnixMS + routing.DefaultTargetEvidenceLimits().TTLMS)
			read, err = c.f.svc.ReadRuntimeEnhancementTargetCache(t.Context(), RuntimeEnhancementTargetCacheRequest{
				ProfileID: c.f.lease.Binding().ProfileID, Target: &original.query.Target.Identity, NowUnixMS: c.f.clock.Load(),
			})
			if err != nil || len(read.Entries) != 0 {
				t.Fatal("history outlived its original independent diagnostic retention window", len(read.Entries), err)
			}
		})
	}
}

func TestScopedAdapterHistoryBoundsAndPurePartialExpiry(t *testing.T) {
	c := newCurrentScopedCollection(t, false)
	for i := 0; i < 20; i++ {
		scopedAdapterHistoryOutcome(t, c, fmt.Sprintf("bounded-%02d", i), "adapter_return", "")
	}
	row := scopedTransferReadForTest(t, c.f.svc, c.f.lease, c.f.clock.Load())
	if len(row.Transfer.Adoptions) != 16 || row.Transfer.Adoptions[0].AttemptID != "bounded-04" || row.Transfer.Adoptions[15].AttemptID != "bounded-19" {
		t.Fatal("actual attempt history exceeded original per-target budget or order")
	}
	first := row.Transfer.Adoptions[0]
	want := cloneScopedAdoptions(row.Transfer.Adoptions[1:])
	c.f.clock.Store(first.ObservedAtUnixMS + routing.DefaultTargetEvidenceLimits().TTLMS)
	before := cloneStateFile(c.f.svc.stateStore().state)
	version := c.f.svc.stateStore().versionLocked()
	row = scopedTransferReadForTest(t, c.f.svc, c.f.lease, c.f.clock.Load())
	if !reflect.DeepEqual(want, row.Transfer.Adoptions) || row.Transfer.State != "no_qualified_samples" || row.Transfer.Trial != nil || row.Transfer.ComparisonIdentitySHA256 != "" {
		t.Fatal("expiry renewed old facts or revived an execution result")
	}
	if version != c.f.svc.stateStore().versionLocked() || !reflect.DeepEqual(before, c.f.svc.stateStore().state) {
		t.Fatal("time-only history projection mutated raw CAS or storage")
	}
	if _, ok := c.f.learner.Read(c.f.lease, c.occurrence.query, c.f.clock.Load()); ok {
		t.Fatal("bounded retained history became current health after original lease expiry")
	}
}
