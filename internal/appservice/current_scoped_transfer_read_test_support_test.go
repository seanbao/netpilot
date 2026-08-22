package appservice

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// Diagnostic for the existing public page seam, not new execution coverage.
// The actual public rule Confirm and opaque flow constructors are supplied by
// the current default fixture; no legacy permission or named actor is seeded.
func TestCurrentScopedTransferPublicPaginationProjectionRequired(t *testing.T) {
	f := newDefaultScopedTransfer(t, nil, 0, false)
	f.three(t)
	trial := f.health(t).Trial
	if trial == nil || !trial.Current() {
		t.Fatal("actual public-consent opaque trial prerequisite missing")
	}
	store := f.svc.stateStore()
	before := cloneRuntimeEnhancementTargetCacheState(store.state.RuntimeScopedTargetCache)
	version := store.versionLocked()
	current, err := f.svc.ReadRuntimeEnhancementTargetCache(t.Context(), RuntimeEnhancementTargetCacheRequest{
		ProfileID: f.lease.Binding().ProfileID, Target: &f.query.Target.Identity, NowUnixMS: f.clock.Load(),
	})
	if err != nil || len(current.Entries) != 1 || current.Entries[0].Transfer == nil || current.Entries[0].Transfer.Trial == nil ||
		current.Entries[0].Transfer.Trial.IdentitySHA256 != trial.Metadata().IdentitySHA256 || len(current.Entries[0].Transfer.Paths) != 1 ||
		current.Entries[0].Transfer.Paths[0].SampleCount != 3 {
		t.Fatal("genuine current scoped public transport read prerequisite missing", err)
	}
	page, err := f.svc.ListRuntimeEnhancementTargetCachePage(t.Context(), RuntimeEnhancementTargetCachePageRequest{First: &RuntimeEnhancementTargetCachePageFirst{
		ProfileID: f.lease.Binding().ProfileID, Target: &f.query.Target.Identity, PageSize: 1,
	}}, time.UnixMilli(f.clock.Load()))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, store.state.RuntimeScopedTargetCache) || version != store.versionLocked() {
		t.Fatal("read/page issued a trial or saved business state")
	}
	if len(page.Read.Entries) != 1 || page.Read.Entries[0].Transfer == nil || page.Read.Entries[0].Transfer.Trial == nil ||
		page.Read.Entries[0].Transfer.Trial.IdentitySHA256 != trial.Metadata().IdentitySHA256 || page.SelectedTarget == nil ||
		*page.SelectedTarget != f.query.Target.Identity || page.ProfileID != f.lease.Binding().ProfileID || page.SnapshotID == "" || !page.Complete {
		t.Fatal("public frozen target page omitted exact scoped transfer", page)
	}
}

type scopedTransferReadFixture struct {
	rule, group, other *defaultScopedTransferFixture
}

func newScopedTransferReadFixture(t *testing.T) scopedTransferReadFixture {
	t.Helper()
	f := newDefaultScopedTransfer(t, nil, 0, false, 1)
	// Before virtual transport windows, let the constructor's five-ms
	// controlled clock pass so the additional PUBLIC review uses wall time.
	if wait := time.Until(time.UnixMilli(f.clock.Load())); wait > 0 {
		time.Sleep(wait + time.Millisecond)
	}
	config := runtimeConfigForMutationTest(t, f.svc, f.lease.Binding().ProfileID)
	yes, no := true, false
	review, err := f.svc.PreviewEnhancementGroupGrant(t.Context(), EnhancementGroupGrantReviewRequest{ProfileID: config.ProfileID,
		ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
		CatalogIdentitySHA256: f.lease.Binding().CatalogIdentitySHA256, GroupName: "AUTO",
		Permissions: EnhancementGrantPermissionIntent{WithinOriginalGroup: &yes, OtherGroupNames: []string{}, DirectToProxy: &no, ProxyToDirect: &yes, ActiveProbe: &no, Hedge: &no}})
	if err != nil || review.Scope.Kind != "group" {
		t.Fatal("independent exact original group review", err)
	}
	command := mutationRequestForTest(t, time.Now(), 985100, CoreMutationConfirmEnhancementGrant,
		confirmEnhancementGrantMutationPayload{ProfileID: config.ProfileID, ReviewID: review.ReviewID, ReviewSHA256: review.ReviewSHA256,
			ExpectedCollectionRevision: review.CollectionRevision, ExpectedSlotRevision: review.SlotRevision})
	result, err := f.svc.ExecuteCoreMutation(t.Context(), command)
	if err != nil || result.State != MutationStateCommitted || result.Replayed {
		t.Fatal("separate public group consent failed", result, err)
	}
	f.clock.Store(time.Now().Add(time.Millisecond).UnixMilli())
	f.prepare(t, config.ProfileID)
	group := *f
	group.lease = nil
	for _, lease := range f.collection.Leases() {
		if b := lease.Binding(); b.Scope.Group != nil && b.Scope.Group.Name == "AUTO" {
			group.lease = lease
		}
	}
	if group.lease == nil || !group.lease.Current() || group.lease == f.lease {
		t.Fatal("overlapping sources were flattened or hand-created")
	}
	return scopedTransferReadFixture{rule: f, group: &group, other: f.forRow(t, 1)}
}

func scopedReadThree(t *testing.T, f *defaultScopedTransferFixture, prefix string) {
	t.Helper()
	for i := 0; i < 3; i++ {
		flow := f.open(t, fmt.Sprintf("%s-%d", prefix, i), 0, nil)
		for sequence := int64(1); sequence <= 3; sequence++ {
			f.window(t, flow, sequence, 256_000)
		}
	}
}

func scopedReadSetPaused(t *testing.T, f *defaultScopedTransferFixture, paused bool, nonce int) {
	t.Helper()
	target := f.query.Target.Identity
	// This page supplies only the user's explicit target control CAS, never
	// a named execution plan or old diagnostic authorization.
	page := targetPageForTest(t, f.svc, RuntimeTargetPageRequest{First: &RuntimeTargetPageFirst{ProfileID: f.lease.Binding().ProfileID, Target: &target}}, f.clock.Load())
	command := mutationRequestForTest(t, time.UnixMilli(f.clock.Load()), nonce, CoreMutationSetRuntimeTargetTransferPaused, transferControlPayloadForTest(page, target, paused))
	outcome := executeMutationForTest(t, f.svc, command, time.UnixMilli(f.clock.Load()))
	if outcome.State != MutationStateCommitted || outcome.TargetTransferControl == nil || outcome.TargetTransferControl.Paused != paused {
		t.Fatal("explicit target pause/resume failed", outcome)
	}
}

func scopedReadPage(t *testing.T, f *defaultScopedTransferFixture, target *routing.TargetIdentity, token string, now int64) *RuntimeEnhancementTargetCachePageResult {
	t.Helper()
	request := RuntimeEnhancementTargetCachePageRequest{PageToken: token}
	if token == "" {
		request.First = &RuntimeEnhancementTargetCachePageFirst{ProfileID: f.lease.Binding().ProfileID, Target: target, PageSize: 1}
	}
	page, err := f.svc.ListRuntimeEnhancementTargetCachePage(t.Context(), request, time.UnixMilli(now))
	if err != nil {
		t.Fatal("typed scoped frozen read", err)
	}
	return page
}

func TestExactScopedTargetReadOrdersCurrentFirstBeforeFreezing(t *testing.T) {
	service := New()
	now := time.UnixMilli(1_790_000_000_000)
	target := routing.TargetIdentity{Kind: routing.TargetDomain, Value: "example.test", Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny}
	yes, no := true, false
	// These are detached display rows. They never enter the state store and
	// cannot establish real transfer results or authorization for any path.
	newRead := func() RuntimeEnhancementTargetCachePageResult {
		return RuntimeEnhancementTargetCachePageResult{ProfileID: "profile", SelectedTarget: &target, Read: RuntimeEnhancementTargetCacheReadResult{
			Entries: []RuntimeEnhancementTargetCacheEntry{
				{ID: "first-stored", Target: target, ObservedAtUnixMS: now.UnixMilli() - 10},
				{ID: "second-stored", Target: target, ObservedAtUnixMS: now.UnixMilli() - 10, Transfer: &RuntimeEnhancementTargetTransferEvidence{
					Current: &RuntimeEnhancementTargetTransferCurrent{SourceCurrent: &yes, PermissionCurrent: &no}}},
				{ID: "current", Target: target, ObservedAtUnixMS: now.UnixMilli() - 20, Transfer: &RuntimeEnhancementTargetTransferEvidence{
					Current: &RuntimeEnhancementTargetTransferCurrent{SourceCurrent: &yes, PermissionCurrent: &yes}}},
			},
		}}
	}
	read := newRead()
	orderScopedTargetCacheEntries(read.Read.Entries)
	first, err := service.freezeRuntimeEnhancementTargetCachePage(read, MaxRuntimeEnhancementTargetCacheDetailPageSize, now)
	if err != nil || len(first.Read.Entries) != 2 || first.Complete || first.NextPageToken == "" ||
		first.TotalRetainedEntries != 3 || first.Read.Entries[0].ID != "current" || first.Read.Entries[1].ID != "first-stored" {
		t.Fatal("current third record must be promoted, retaining order for tied history", first, err)
	}
	if first.Read.Entries[0].Transfer.Current.ReceiptCustodyCurrent != nil {
		t.Fatal("display ordering must not infer receipt custody")
	}

	laterRead := newRead()
	laterRead.Read.Entries[1].ObservedAtUnixMS = now.UnixMilli()
	laterRead.Read.Entries[2].Transfer.Current.PermissionCurrent = &no
	orderScopedTargetCacheEntries(laterRead.Read.Entries)
	later, err := service.freezeRuntimeEnhancementTargetCachePage(laterRead, MaxRuntimeEnhancementTargetCacheDetailPageSize, now.Add(time.Millisecond))
	if err != nil || len(later.Read.Entries) != 2 || later.SnapshotID == first.SnapshotID ||
		later.Read.Entries[0].ID != "second-stored" || later.Read.Entries[1].ID != "first-stored" {
		t.Fatal("fresh read must sort by observation time when authority is absent", later, err)
	}

	tail, err := service.ListRuntimeEnhancementTargetCachePage(t.Context(), RuntimeEnhancementTargetCachePageRequest{
		PageToken: first.NextPageToken,
	}, now.Add(2*time.Millisecond))
	if err != nil || tail.SnapshotID != first.SnapshotID || tail.SnapshotUnixMS != first.SnapshotUnixMS ||
		tail.TotalRetainedEntries != 3 || tail.Offset != 2 || !tail.Complete || len(tail.Read.Entries) != 1 ||
		!reflect.DeepEqual(tail.Read.Entries[0], read.Read.Entries[2]) {
		t.Fatal("continuation must contain exactly the frozen third record, preserving original facets", tail, err)
	}
}

func TestCurrentScopedTransferPageWholeReadAndDeepDetach(t *testing.T) {
	f := newDefaultScopedTransfer(t, nil, 0, false, 1)
	f.three(t)
	other := f.forRow(t, 1)
	other.three(t)
	store := f.svc.stateStore()
	before := cloneRuntimeEnhancementTargetCacheState(store.state.RuntimeScopedTargetCache)
	version := store.versionLocked()
	whole, err := f.svc.ReadRuntimeEnhancementTargetCache(t.Context(), RuntimeEnhancementTargetCacheRequest{ProfileID: f.lease.Binding().ProfileID, NowUnixMS: f.clock.Load()})
	if err != nil || len(whole.Entries) != 2 {
		t.Fatal("two real independent rule sources missing", err)
	}
	target := whole.Entries[1].Target
	address := routing.TargetAddressFilter{Kind: target.Kind, Value: target.Value, Port: target.Port}
	filtered, err := f.svc.ListRuntimeEnhancementTargetCachePage(t.Context(), RuntimeEnhancementTargetCachePageRequest{
		First: &RuntimeEnhancementTargetCachePageFirst{ProfileID: f.lease.Binding().ProfileID, Address: &address},
	}, time.UnixMilli(f.clock.Load()))
	if err != nil || filtered.SelectedTarget != nil || filtered.SelectedAddress == nil || *filtered.SelectedAddress != address ||
		!filtered.Complete || len(filtered.Read.Entries) != 1 || filtered.Read.Entries[0].ID != whole.Entries[1].ID {
		t.Fatal("address lookup escaped scoped history", filtered, err)
	}
	first, err := f.svc.ListRuntimeEnhancementTargetCachePage(t.Context(), RuntimeEnhancementTargetCachePageRequest{First: &RuntimeEnhancementTargetCachePageFirst{
		ProfileID: f.lease.Binding().ProfileID, PageSize: 1, MinimumStateVersion: &version,
	}}, time.UnixMilli(f.clock.Load()))
	if err != nil || len(first.Read.Entries) != 1 || first.NextPageToken == "" || first.TotalRetainedEntries != 2 || first.Read.SourceStateVersion != version {
		t.Fatal("whole typed read did not produce real bounded continuation", first, err)
	}
	token := first.NextPageToken
	first.Read.Entries[0].Transfer.Paths[0].AdapterChain[0] = "caller-mutated"
	last, err := f.svc.ListRuntimeEnhancementTargetCachePage(t.Context(), RuntimeEnhancementTargetCachePageRequest{PageToken: token}, time.UnixMilli(f.clock.Load()+1))
	if err != nil || last.SnapshotID != first.SnapshotID || last.SnapshotUnixMS != first.SnapshotUnixMS || len(last.Read.Entries) != 1 || !last.Complete || last.Offset != 1 {
		t.Fatal("frozen continuation changed its exact original read", last, err)
	}
	if !reflect.DeepEqual(last.Read.Entries[0], whole.Entries[1]) || !reflect.DeepEqual(before, store.state.RuntimeScopedTargetCache) || store.versionLocked() != version {
		t.Fatal("page changed captured source, saved state or original trial")
	}
	last.Read.Entries[0].Transfer.Paths[0].AdapterChain[0] = "caller-mutated"
	again, err := f.svc.ListRuntimeEnhancementTargetCachePage(t.Context(), RuntimeEnhancementTargetCachePageRequest{PageToken: token}, time.UnixMilli(f.clock.Load()+2))
	if err != nil || !reflect.DeepEqual(again.Read.Entries[0], whole.Entries[1]) {
		t.Fatal("returned continuation aliases frozen custody", err)
	}
}

func TestCurrentScopedTransferPageCapturesCurrentFacetsOnce(t *testing.T) {
	f := newDefaultScopedTransfer(t, nil, 0, false, 1)
	scopedReadThree(t, f, "captured-a")
	other := f.forRow(t, 1)
	scopedReadThree(t, other, "captured-b")
	expected := map[string]*RuntimeEnhancementTransferTrial{f.lease.Binding().RecordID: f.health(t).Trial, other.lease.Binding().RecordID: other.health(t).Trial}
	for _, trial := range expected {
		if trial == nil || !trial.Current() {
			t.Fatal("current opaque trial prerequisite missing")
		}
	}
	config := runtimeConfigForMutationTest(t, f.svc, f.lease.Binding().ProfileID)
	pub := f.reader.runtimeCatalogTestReader.capture.Publication
	reader := &scopedTransferCurrentTestReader{enhancementExecutionTestReader: f.reader.enhancementExecutionTestReader, clock: f.clock.Load}
	if _, err := f.svc.AdmitRuntimeRouteCatalog(t.Context(), RuntimeCatalogAdmissionRequest{ProfileID: config.ProfileID,
		ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
		ExpectedOwnerEpoch: pub.OwnerEpoch, ExpectedArtifactSHA256: pub.ArtifactSHA256, NowUnixMS: f.clock.Load()}, reader); err != nil {
		t.Fatal(err)
	}
	reads, sourceCurrent := 0, true
	reader.read = func(_ context.Context, q RuntimeEnhancementTargetTransferCurrentRequest) (RuntimeEnhancementTargetTransferCurrentObservation, error) {
		reads++
		// Native read facets run under Core's read lock: join the retained
		// exact opaque pointer, never re-enter Core via trial.Current().
		if q.ProfileID != config.ProfileID || q.Publication != pub || expected[q.RecordID] == nil || q.Trial != expected[q.RecordID] {
			t.Fatal("trusted current read lost exact actual source/opaque trial")
		}
		return RuntimeEnhancementTargetTransferCurrentObservation{SourceCurrent: &sourceCurrent, ObservedAtUnixMS: f.clock.Load()}, nil
	}
	first := scopedReadPage(t, f, nil, "", f.clock.Load())
	if reads != 2 || first.NextPageToken == "" || first.Read.Entries[0].Transfer.Current.SourceCurrent == nil || !*first.Read.Entries[0].Transfer.Current.SourceCurrent {
		t.Fatal("original captured current facet missing")
	}
	sourceCurrent = false
	tail := scopedReadPage(t, f, nil, first.NextPageToken, f.clock.Load()+1)
	if reads != 2 || tail.SnapshotUnixMS != first.SnapshotUnixMS || tail.Read.Entries[0].Transfer.Current.SourceCurrent == nil || !*tail.Read.Entries[0].Transfer.Current.SourceCurrent ||
		tail.Read.Entries[0].Transfer.Current.ObservedAtUnixMS != first.SnapshotUnixMS {
		t.Fatal("continuation re-read or upgraded the captured current observation")
	}
	fresh := scopedReadPage(t, f, nil, "", f.clock.Load()+1)
	if reads != 4 || fresh.Read.Entries[0].Transfer.Current.SourceCurrent == nil || *fresh.Read.Entries[0].Transfer.Current.SourceCurrent {
		t.Fatal("new independent read hid the actual changed source facet")
	}
}

func TestCurrentScopedTransferPageSelectorTokenMinimumAndTTL(t *testing.T) {
	f := newDefaultScopedTransfer(t, nil, 0, false, 1)
	scopedReadThree(t, f, "selector-a")
	scopedReadThree(t, f.forRow(t, 1), "selector-b")
	profile, target, now := f.lease.Binding().ProfileID, f.query.Target.Identity, time.UnixMilli(f.clock.Load())
	first := scopedReadPage(t, f, nil, "", now.UnixMilli())
	for name, req := range map[string]RuntimeEnhancementTargetCachePageRequest{
		"empty": {}, "both": {First: &RuntimeEnhancementTargetCachePageFirst{ProfileID: profile}, PageToken: first.NextPageToken},
		"too-large-list":   {First: &RuntimeEnhancementTargetCachePageFirst{ProfileID: profile, PageSize: MaxRuntimeEnhancementTargetCacheListPageSize + 1}},
		"too-large-detail": {First: &RuntimeEnhancementTargetCachePageFirst{ProfileID: profile, Target: &target, PageSize: MaxRuntimeEnhancementTargetCacheDetailPageSize + 1}},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := f.svc.ListRuntimeEnhancementTargetCachePage(t.Context(), req, now); !errors.Is(err, ErrRuntimeEnhancementTargetCachePageRequest) {
				t.Fatal("selector did not fail closed", err)
			}
		})
	}
	future := first.Read.SourceStateVersion
	future.Generation++
	if _, err := f.svc.ListRuntimeEnhancementTargetCachePage(t.Context(), RuntimeEnhancementTargetCachePageRequest{First: &RuntimeEnhancementTargetCachePageFirst{
		ProfileID: profile, MinimumStateVersion: &future,
	}}, now); !errors.Is(err, ErrRuntimeEnhancementTargetCachePageMinimumVersion) {
		t.Fatal("snapshot borrowed a future minimum version", err)
	}
	for name, token := range map[string]string{"forged": "recpc1_" + strings.Repeat("x", 32), "overlength": strings.Repeat("x", maxRuntimePageTokenBytes+1)} {
		t.Run(name, func(t *testing.T) {
			if _, err := f.svc.ListRuntimeEnhancementTargetCachePage(t.Context(), RuntimeEnhancementTargetCachePageRequest{PageToken: token}, now); !errors.Is(err, ErrRuntimeEnhancementTargetCachePageToken) {
				t.Fatal("forged cursor accepted", err)
			}
		})
	}
	foreign := newServiceWithStore(newMemoryStore())
	t.Cleanup(func() { _ = foreign.Close() })
	if _, err := foreign.ListRuntimeEnhancementTargetCachePage(t.Context(), RuntimeEnhancementTargetCachePageRequest{PageToken: first.NextPageToken}, now); !errors.Is(err, ErrRuntimeEnhancementTargetCachePageToken) {
		t.Fatal("another process store borrowed the read cursor", err)
	}
	if _, err := f.svc.ListRuntimeTargetEvidencePage(t.Context(), RuntimeTargetPageRequest{PageToken: first.NextPageToken}, now); !errors.Is(err, ErrRuntimeTargetPageToken) {
		t.Fatal("different read kind borrowed scoped cursor", err)
	}
	if _, err := f.svc.ListRuntimeEnhancementTargetCachePage(t.Context(), RuntimeEnhancementTargetCachePageRequest{PageToken: first.NextPageToken}, now.Add(-time.Millisecond)); !errors.Is(err, ErrRuntimeEnhancementTargetCachePageToken) {
		t.Fatal("cursor clock rollback accepted", err)
	}
	if _, err := f.svc.ListRuntimeEnhancementTargetCachePage(t.Context(), RuntimeEnhancementTargetCachePageRequest{PageToken: first.NextPageToken}, now.Add(defaultRuntimePageSnapshotTTL)); !errors.Is(err, ErrRuntimeEnhancementTargetCachePageToken) {
		t.Fatal("original cursor TTL renewed", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := f.svc.ListRuntimeEnhancementTargetCachePage(ctx, RuntimeEnhancementTargetCachePageRequest{First: &RuntimeEnhancementTargetCachePageFirst{ProfileID: profile}}, now); !errors.Is(err, context.Canceled) {
		t.Fatal("original context error was remapped", err)
	}
}

func TestCurrentScopedTransferPageSharedCapacityAndSnapshotByteCeiling(t *testing.T) {
	f := newDefaultScopedTransfer(t, nil, 0, false, 1)
	scopedReadThree(t, f, "capacity-a")
	scopedReadThree(t, f.forRow(t, 1), "capacity-b")
	before := cloneRuntimeEnhancementTargetCacheState(f.svc.stateStore().state.RuntimeScopedTargetCache)
	version := f.svc.stateStore().versionLocked()
	now := time.UnixMilli(f.clock.Load())
	first := scopedReadPage(t, f, nil, "", now.UnixMilli())
	f.svc.runtimePages.mu.Lock()
	f.svc.runtimePages.capacity = 1
	f.svc.runtimePages.mu.Unlock()
	second := scopedReadPage(t, f, nil, "", now.UnixMilli()+1)
	if second.NextPageToken == "" || second.SnapshotID == first.SnapshotID {
		t.Fatal("new real whole-read snapshot did not use independent custody")
	}
	if _, err := f.svc.ListRuntimeEnhancementTargetCachePage(t.Context(), RuntimeEnhancementTargetCachePageRequest{PageToken: first.NextPageToken}, now.Add(time.Millisecond)); !errors.Is(err, ErrRuntimeEnhancementTargetCachePageToken) {
		t.Fatal("evicted snapshot retained a live cursor", err)
	}
	f.svc.runtimePages.mu.Lock()
	f.svc.runtimePages.byteCapacity = 1
	f.svc.runtimePages.mu.Unlock()
	if _, err := f.svc.ListRuntimeEnhancementTargetCachePage(t.Context(), RuntimeEnhancementTargetCachePageRequest{First: &RuntimeEnhancementTargetCachePageFirst{
		ProfileID: f.lease.Binding().ProfileID, PageSize: 1,
	}}, now.Add(time.Millisecond)); !errors.Is(err, ErrRuntimeEnhancementTargetCachePageCapacity) {
		t.Fatal("actual typed whole read bypassed shared byte budget", err)
	}
	// Pure size-boundary negative over a detached DTO, not a new native fact or
	// actor. This tests the NEW 2MiB per-scoped-snapshot ceiling independently.
	oversized := *second
	oversized.ProfileID = strings.Repeat("x", MaxRuntimeEnhancementTargetCacheSnapshotBytes+1)
	if _, err := f.svc.freezeRuntimeEnhancementTargetCachePage(oversized, 1, now); !errors.Is(err, ErrRuntimeEnhancementTargetCachePageCapacity) {
		t.Fatal("scoped snapshot exceeded its own byte ceiling", err)
	}
	if defaultRuntimePageSnapshotCapacity != 32 || defaultRuntimePageByteCapacity != 32*1024*1024 || defaultRuntimePageRecordCapacity != 4096 || defaultRuntimePageSnapshotTTL != 2*time.Minute ||
		!reflect.DeepEqual(before, f.svc.stateStore().state.RuntimeScopedTargetCache) || f.svc.stateStore().versionLocked() != version {
		t.Fatal("read capacity changed shared defaults, evidence or permissions")
	}
}
