package appservice

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

func TestTargetTransferReadIsSideEffectFreeFrozenAndClearedWithTarget(t *testing.T) {
	x := newScopedTransferReadFixture(t)
	f, store := x.rule, x.rule.svc.stateStore()
	target := f.query.Target.Identity
	scopedReadSetPaused(t, f, true, 985101)
	scopedReadThree(t, f, "rule-collecting")
	scopedReadThree(t, x.group, "group-collecting")
	scopedReadThree(t, x.other, "other-target")
	before := cloneRuntimeEnhancementTargetCacheState(store.state.RuntimeScopedTargetCache)
	version := store.versionLocked()
	page := scopedReadPage(t, f, &target, "", f.clock.Load())
	fact := page.Read.Entries[0].Transfer
	if fact == nil || fact.State != "collecting" || fact.Trial != nil || len(fact.Paths) != 1 || fact.Paths[0].SampleCount != 3 ||
		fact.Current.SourceCurrent != nil || page.NextPageToken == "" || page.TotalRetainedEntries != 2 || page.SelectedTarget == nil || *page.SelectedTarget != target {
		t.Fatalf("wrong retained transport facts: %+v", fact)
	}
	if !reflect.DeepEqual(before, store.state.RuntimeScopedTargetCache) || store.versionLocked() != version {
		t.Fatal("reading evidence issued a trial or mutated learning")
	}
	scopedReadSetPaused(t, f, false, 985102)
	if f.health(t).Trial != nil || x.group.health(t).Trial != nil {
		t.Fatal("read/resume issued credit without a new qualified observation")
	}
	f.freshCapture(t)
	request := enhancementCollectionRequest(t, f.svc, f.lease.Binding().ProfileID)
	collection, err := f.svc.prepareRuntimeEnhancementExecutionCollection(t.Context(), request, func() time.Time { return time.UnixMilli(f.clock.Load()) })
	if err != nil {
		t.Fatal(err)
	}
	for _, lease := range collection.Leases() {
		if lease.Binding().Scope.Group != nil {
			x.group.lease = lease
		}
		if rule := lease.Binding().Scope.Rule; rule != nil && rule.BindingOrdinal == 1 {
			x.other.lease = lease
		}
	}
	learner, err := f.svc.PrepareRuntimeEnhancementTargetLearning(t.Context(), collection)
	if err != nil {
		t.Fatal(err)
	}
	x.group.collection, x.group.learner = collection, learner
	x.other.collection, x.other.learner = collection, learner
	for _, source := range []*defaultScopedTransferFixture{f, x.group} {
		flow := source.open(t, "post-resume-"+source.lease.Binding().Scope.Kind, 0, nil)
		for sequence := int64(1); sequence <= 3; sequence++ {
			source.window(t, flow, sequence, 256_000)
		}
	}
	issued := scopedReadPage(t, f, &target, "", f.clock.Load())
	if issued.Read.Entries[0].Transfer.Trial == nil || issued.NextPageToken == "" {
		t.Fatal("actual issued scoped identity absent from frozen read")
	}
	for _, entry := range issued.Read.Entries {
		trial := f.health(t).Trial
		if entry.RecordID == x.group.lease.Binding().RecordID {
			trial = x.group.health(t).Trial
		}
		if trial == nil || entry.Transfer.Trial.IdentitySHA256 != trial.Metadata().IdentitySHA256 {
			t.Fatal("read lost actual issued opaque identity")
		}
	}
	if page.Read.Entries[0].Transfer.Trial != nil {
		t.Fatal("frozen page changed after issuance")
	}
	page.Read.Entries[0].Transfer.Paths[0].AdapterChain[0] = "caller-mutated"
	current := scopedReadPage(t, f, &target, "", f.clock.Load())
	if current.Read.Entries[0].Transfer.Paths[0].AdapterChain[0] == "caller-mutated" {
		t.Fatal("returned alias mutated Core")
	}
	frozenTail := scopedReadPage(t, f, nil, issued.NextPageToken, f.clock.Load())
	otherBefore := defaultScopedTransferStoredEntry(t, x.other)
	command := mutationRequestForTest(t, time.UnixMilli(f.clock.Load()), 985103, CoreMutationClearEnhancementTargetCache, map[string]any{
		"profile_id": f.lease.Binding().ProfileID, "expected_cache_revision": current.Read.CacheRevision,
		"target": map[string]any{"kind": target.Kind, "value": target.Value, "port": target.Port, "protocol": target.Protocol, "family": target.Family},
	})
	result := executeMutationForTest(t, f.svc, command, time.UnixMilli(f.clock.Load()))
	receipt, err := DecodeRuntimeEnhancementTargetCacheMutationResult(result.Result)
	if err != nil || result.State != MutationStateCommitted || receipt.AffectedTargets != 1 {
		t.Fatalf("clear failed: %+v %v", result, err)
	}
	cleared := scopedReadPage(t, f, &target, "", f.clock.Load())
	if len(cleared.Read.Entries) != 0 || cleared.SelectedTarget == nil || *cleared.SelectedTarget != target ||
		!reflect.DeepEqual(otherBefore, defaultScopedTransferStoredEntry(t, x.other)) || x.other.health(t).Trial == nil {
		t.Fatal("clear retained target learning or damaged another actual target")
	}
	if _, ok := f.learner.Read(f.lease, f.query, f.clock.Load()); ok {
		t.Fatal("clear retained current target learning")
	}
	continued := scopedReadPage(t, f, nil, issued.NextPageToken, f.clock.Load()+1)
	if !reflect.DeepEqual(frozenTail, continued) || continued.SnapshotID != issued.SnapshotID || continued.Read.SourceStateVersion != issued.Read.SourceStateVersion {
		t.Fatal("clear changed exact frozen continuation")
	}
}

func TestTargetTransferReadMixedIdentityExpiryAndEpochFence(t *testing.T) {
	x := newScopedTransferReadFixture(t)
	f := x.rule
	scopedReadThree(t, f, "mixed-fixture")
	entry := defaultScopedTransferStoredEntry(t, f)
	d := &entry.Transfer.Decision
	// Detached projection negatives over an actually committed sample cohort.
	// Mutating this copy creates no native source, grant or actor.
	d.Samples[1].AdapterChain = []string{"new-leaf", "AUTO"}
	d.Samples[1].RequestedAddress = "198.51.100.2"
	fact := scopedTransferReadEvidence(entry, f.clock.Load())
	if fact.State != "incomparable" || fact.Paths[0].ConsistentIdentity || len(fact.Paths[0].AdapterChain) != 0 || fact.Paths[0].RequestedAddress != "" {
		t.Fatal("mixed samples labelled with one actual node/address")
	}
	if scopedTransferReadEvidence(entry, d.ValidUntilUnixMS).State != "expired" || scopedTransferReadEvidence(entry, d.CreatedUnixMS-1).State != "expired" {
		t.Fatal("expiry or clock rollback treated as current")
	}
	if _, err := f.svc.ListRuntimeEnhancementTargetCachePage(t.Context(), RuntimeEnhancementTargetCachePageRequest{First: &RuntimeEnhancementTargetCachePageFirst{
		ProfileID: f.lease.Binding().ProfileID, Target: &f.query.Target.Identity,
	}}, time.UnixMilli(d.CreatedUnixMS-1)); !errors.Is(err, routing.ErrTargetEvidenceClock) {
		t.Fatal("public clock rollback did not retain original read error", err)
	}
	oldBinding := f.lease.Binding()
	command := mutationRequestForTest(t, time.UnixMilli(f.clock.Load()), 985104, CoreMutationRevokeEnhancementGrant, revokeEnhancementGrantMutationPayload{
		ProfileID: oldBinding.ProfileID, RecordID: oldBinding.RecordID, ExpectedRecordRevision: oldBinding.RecordRevision,
		ExpectedRecordSHA256:       oldBinding.RecordSHA256,
		ExpectedCollectionRevision: oldBinding.CollectionRevision, ExpectedSlotRevision: oldBinding.SlotRevision,
	})
	result := executeMutationForTest(t, f.svc, command, time.UnixMilli(f.clock.Load()))
	if result.State != MutationStateCommitted || f.lease.Current() {
		t.Fatal("actual independent record epoch transition failed", result)
	}
	if _, ok := f.learner.Read(f.lease, f.query, f.clock.Load()); ok {
		t.Fatal("old scope epoch retained current learning")
	}
	request := enhancementCollectionRequest(t, f.svc, oldBinding.ProfileID)
	collection, err := f.svc.prepareRuntimeEnhancementExecutionCollection(t.Context(), request, func() time.Time { return time.UnixMilli(f.clock.Load()) })
	if err != nil {
		t.Fatal("surviving independent current scope", err)
	}
	learner, err := f.svc.PrepareRuntimeEnhancementTargetLearning(t.Context(), collection)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, lease := range collection.Leases() {
		if lease.Binding().Scope.Group == nil {
			continue
		}
		found = true
		if !lease.Current() {
			t.Fatal("surviving actual group grant unexpectedly unavailable")
		}
		if _, ok := learner.Read(lease, f.query, f.clock.Load()); ok {
			t.Fatal("old epoch borrowed by newly current source")
		}
	}
	if !found {
		t.Fatal("positive surviving current group source missing")
	}
}
