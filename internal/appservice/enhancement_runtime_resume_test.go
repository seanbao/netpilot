package appservice

import (
	"context"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

// The trusted-port reader stands in for a NEW native process, not a replayed
// catalog DTO. The production admission still verifies its actual publication,
// issued artifact and current profile/CAS before recovery can inspect a grant.
func enhancementResumeAdmit(t *testing.T, svc *Service, profile string, old *enhancementExecutionTestReader, now time.Time) *enhancementExecutionTestReader {
	return enhancementResumeAdmitOwner(t, svc, profile, old, now, "rm1:"+strings.Repeat("8", 32)+":2")
}

func enhancementResumeAdmitOwner(t *testing.T, svc *Service, profile string, old *enhancementExecutionTestReader, now time.Time, owner string) *enhancementExecutionTestReader {
	t.Helper()
	config := runtimeConfigForMutationTest(t, svc, profile)
	artifact := prepareTunnelArtifactForTest(t, svc, profile, config.StateVersion)
	return enhancementResumeAdmitArtifact(t, svc, config, old, now, owner, artifact)
}

func enhancementResumeAdmitArtifact(t *testing.T, svc *Service, config *model.RuntimeConfig, old *enhancementExecutionTestReader, now time.Time, owner string, artifact *model.PrepareTunnelArtifactResult) *enhancementExecutionTestReader {
	t.Helper()
	capture := old.capture
	capture.CaptureID = strings.Repeat("7", 32)
	capture.Publication.OwnerEpoch = owner
	capture.Publication.NativeEpoch += 2
	graph := cloneEnhancementReviewCapture(old.graph)
	graph.CaptureID, graph.CatalogCaptureID, graph.Publication = strings.Repeat("9", 32), capture.CaptureID, capture.Publication
	graph.IssuedAtUnixMS, graph.ValidUntilUnixMS = now.Add(-time.Millisecond).UnixMilli(), now.Add(29*time.Second).UnixMilli()
	for i := range graph.Objects {
		graph.Objects[i].RuntimeIdentity = "rn1:" + strings.Repeat(string(rune('d'+i)), 32)
	}
	reader := &enhancementExecutionTestReader{enhancementRuntimeTestReader: &enhancementRuntimeTestReader{enhancementReviewTestReader: &enhancementReviewTestReader{
		runtimeCatalogTestReader: &runtimeCatalogTestReader{capture: capture, valid: true}, graph: graph, graphValid: true}}}
	reader.capture.Publication.ArtifactSHA256 = "sha256:" + artifact.ConfigHash
	reader.graph.Publication = reader.capture.Publication
	_, err := svc.AdmitRuntimeRouteCatalog(t.Context(), RuntimeCatalogAdmissionRequest{ProfileID: config.ProfileID,
		ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
		ExpectedOwnerEpoch: reader.capture.Publication.OwnerEpoch, ExpectedArtifactSHA256: reader.capture.Publication.ArtifactSHA256,
		NowUnixMS: now.UnixMilli()}, reader)
	if err != nil {
		t.Fatal("new trusted native publication admission", err)
	}
	return reader
}

func TestRestartedGrantBindsToNewOwnersExecutableArtifact(t *testing.T) {
	svc, q, old, now := enhancementResumeReopen(t)
	grants := cloneEnhancementGrants(svc.stateStore().state.EnhancementGrants)
	config := runtimeConfigForMutationTest(t, svc, q.ProfileID)
	request := model.PrepareTunnelArtifactRequest{
		ProfileID: q.ProfileID, MinimumStateVersion: config.StateVersion,
		Target: model.TunnelArtifactTargetMihomo, HostExecutionCapability: testTunnelArtifactHostExecutionCapability(),
		ClashAPI: &model.ClashAPI{Enabled: true, ExternalController: "127.0.0.1:19090", Secret: "restarted-session"},
	}
	if svc.stateStore().state.RoutingPolicyAuthority.MigrationState == model.RoutingPolicyMigrationAdopted {
		request.ExpectedPolicySHA256 = config.RoutingPolicy.PolicySHA256
	} else {
		request.SmartRouting = legacySmartRoutingForTunnelArtifactTest()
	}
	artifact, err := svc.PrepareTunnelArtifact(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}
	owner := "rm1:" + strings.Repeat("8", 32) + ":2"
	native := enhancementResumeAdmitArtifact(t, svc, config, old, now, owner, artifact)
	if native.capture.Publication.OwnerEpoch == old.capture.Publication.OwnerEpoch ||
		native.capture.Publication.ArtifactSHA256 == old.capture.Publication.ArtifactSHA256 {
		t.Fatal("restarted publication must have a new owner and executable hash")
	}
	leases := enhancementCollectionPrepare(t, svc, q.ProfileID, func() time.Time { return now }).Leases()
	if len(leases) != 1 || !leases[0].Current() || leases[0].Binding().Publication != native.capture.Publication ||
		leases[0].Binding().RecordID != grants.Slots[0].Record.ID || !reflect.DeepEqual(grants, svc.stateStore().state.EnhancementGrants) {
		t.Fatal("the restarted owner did not bind the original permission to its own executable")
	}
}

func enhancementResumeReopen(t *testing.T) (*Service, EnhancementGroupGrantReviewRequest, *enhancementExecutionTestReader, time.Time) {
	return enhancementResumeReopenWith(t, nil)
}

func enhancementResumeReopenWith(t *testing.T, change func(*stateStore)) (*Service, EnhancementGroupGrantReviewRequest, *enhancementExecutionTestReader, time.Time) {
	t.Helper()
	dir := t.TempDir()
	store, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	svc, q, reader, now := enhancementExecutionFixture(t, store)
	enhancementRuntimeTestConfirm(t, svc, q, now, 864110)
	if change != nil {
		store.mu.Lock()
		err = store.mutateAndSaveLocked(func() { change(store) })
		store.mu.Unlock()
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := svc.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	fresh := newServiceWithStore(reopened)
	t.Cleanup(func() { _ = fresh.Close() })
	return fresh, q, reader, now.Add(time.Second)
}

func TestEnhancementConsentResumeOriginalPersistedExpiryIsNotRenewed(t *testing.T) {
	svc, q, old, now := enhancementResumeReopenWith(t, func(store *stateStore) {
		record := store.state.EnhancementGrants.Slots[0].Record
		record.ExpiresAtUnixMS = record.CreatedAtUnixMS + 500
		record.IdentitySHA256 = enhancementGrantRecordSHA256(*record)
	})
	store := svc.stateStore()
	want := cloneEnhancementGrants(store.state.EnhancementGrants)
	enhancementResumeAdmit(t, svc, q.ProfileID, old, now)
	q.CatalogIdentitySHA256 = store.runtimeCatalogAccepted.Catalog.IdentitySHA256
	id := store.state.EnhancementGrants.Slots[0].Record.ID
	if _, err := svc.prepareRuntimeEnhancementBinding(t.Context(), enhancementRuntimeTestRequest(t, svc, q, id), func() time.Time { return now }); err == nil || len(store.enhancementGrantCommitted) != 0 {
		t.Fatal("original persisted permission expiry was silently renewed")
	}
	if !reflect.DeepEqual(want, store.state.EnhancementGrants) {
		t.Fatal("expiry rejection rewrote the original user record")
	}
}

func TestEnhancementConsentResumeBusyUnknownAndStaleRequestsKeepOriginalCandidate(t *testing.T) {
	for _, reason := range []string{"no_catalog", "copied_old_catalog", "busy_capture", "unknown_capture", "unknown_native_identity", "expired_child", "cancelled", "stale_state", "wrong_configuration", "wrong_profile"} {
		t.Run(reason, func(t *testing.T) {
			svc, q, old, now := enhancementResumeReopen(t)
			store := svc.stateStore()
			reader := enhancementResumeAdmit(t, svc, q.ProfileID, old, now)
			q.CatalogIdentitySHA256 = store.runtimeCatalogAccepted.Catalog.IdentitySHA256
			id := store.state.EnhancementGrants.Slots[0].Record.ID
			request := enhancementRuntimeTestRequest(t, svc, q, id)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			accepted := store.runtimeCatalogAccepted
			originalGraph := cloneEnhancementReviewCapture(reader.graph)
			switch reason {
			case "no_catalog":
				store.runtimeCatalogAccepted = nil
			case "copied_old_catalog":
				copy := *accepted
				copy.admittedStore = nil
				store.runtimeCatalogAccepted = &copy
			case "busy_capture":
				reader.readError, reader.refreshError = context.DeadlineExceeded, context.DeadlineExceeded
			case "unknown_capture":
				reader.graph.Complete = false
			case "unknown_native_identity":
				reader.graph.Objects[0].RuntimeIdentity = ""
			case "expired_child":
				reader.graph.IssuedAtUnixMS = now.Add(-time.Second).UnixMilli()
				reader.graph.ValidUntilUnixMS = now.Add(-time.Millisecond).UnixMilli()
			case "cancelled":
				cancel()
			case "stale_state":
				request.ExpectedStateVersion.Generation--
			case "wrong_configuration":
				request.ExpectedConfigurationRevision = "sha256:" + strings.Repeat("b", 64)
			case "wrong_profile":
				request.ProfileID = "other-profile"
			}
			if _, err := svc.prepareRuntimeEnhancementBinding(ctx, request, func() time.Time { return now }); err == nil {
				t.Fatal("missing/currently unknown source or invalid caller reference became execution provenance")
			}
			if len(store.enhancementGrantResume) != 1 || len(store.enhancementGrantCommitted) != 0 {
				t.Fatal("temporary readiness/caller failure consumed valid user consent")
			}
			store.runtimeCatalogAccepted = accepted
			reader.readError, reader.refreshError = nil, nil
			reader.graph = originalGraph
			c := enhancementCollectionPrepare(t, svc, q.ProfileID, func() time.Time { return now })
			if len(c.Leases()) != 1 {
				t.Fatal("valid consent could not resume after readiness recovered")
			}
		})
	}
}

func TestEnhancementConsentResumeAdvancingRealClockDoesNotRequireFirstRetry(t *testing.T) {
	svc, q, old, now := enhancementResumeReopen(t)
	enhancementResumeAdmit(t, svc, q.ProfileID, old, now)
	current := now
	clock := func() time.Time { current = current.Add(time.Millisecond); return current }
	c := enhancementCollectionPrepare(t, svc, q.ProfileID, clock)
	if len(c.Leases()) != 1 {
		t.Fatal("first current preparation did not recover consent with an advancing clock")
	}
}

func TestEnhancementConsentResumeChangedOrTerminalDesiredStateCannotReactivate(t *testing.T) {
	for _, reason := range []string{"revoked", "expired", "needs_review", "imported_pending_review", "record_identity", "slot_revision", "configuration", "lineage", "semantic", "member_set", "other_group", "clock_poison", "clock_poison_during_read", "durability_uncertain"} {
		t.Run(reason, func(t *testing.T) {
			svc, q, old, now := enhancementResumeReopen(t)
			store := svc.stateStore()
			reader := enhancementResumeAdmit(t, svc, q.ProfileID, old, now)
			q.CatalogIdentitySHA256 = store.runtimeCatalogAccepted.Catalog.IdentitySHA256
			slot := &store.state.EnhancementGrants.Slots[0]
			id := slot.Record.ID
			request := enhancementRuntimeTestRequest(t, svc, q, id)
			switch reason {
			case "revoked", "needs_review", "imported_pending_review":
				slot.State = reason
			case "expired":
				slot.Record.ExpiresAtUnixMS = slot.Record.CreatedAtUnixMS + 500
				slot.Record.IdentitySHA256 = enhancementGrantRecordSHA256(*slot.Record)
			case "record_identity":
				slot.Record.IdentitySHA256 = "sha256:" + strings.Repeat("b", 64)
			case "slot_revision":
				slot.Revision++
			case "configuration":
				store.state.RuntimePolicy[q.ProfileID] = model.RuntimePolicy{Enabled: true, Strategy: "latency"}
			case "lineage":
				store.version.Lineage += "-changed"
			case "semantic":
				reader.graph.Objects[0].SemanticSHA256 = "sha256:" + strings.Repeat("b", 64)
			case "member_set":
				reader.graph.Objects[0].MemberSetSHA256 = "sha256:" + strings.Repeat("b", 64)
			case "other_group":
				slot.Record.Permissions.OtherGroups = []model.EnhancementGrantGroupBinding{{Name: "another", SemanticSHA256: "sha256:" + strings.Repeat("b", 64), MemberSetSHA256: "sha256:" + strings.Repeat("b", 64)}}
				slot.Record.IdentitySHA256 = enhancementGrantRecordSHA256(*slot.Record)
			case "clock_poison":
				poisonRuntimeEnhancementAuthorityClock(store)
			case "clock_poison_during_read":
				reader.onMetadataRead = func() {
					poisonRuntimeEnhancementAuthorityClock(store)
					reconcileRuntimeEnhancementAuthorityPoisonLocked(store)
				}
			case "durability_uncertain":
				store.durabilityUncertain = true
				publishRuntimeEnhancementAuthorityLocked(store)
			}
			if _, err := svc.prepareRuntimeEnhancementBinding(t.Context(), request, func() time.Time { return now }); err == nil || len(store.enhancementGrantCommitted) != 0 {
				t.Fatal("changed/revoked/expired/uncertain original consent acquired a new anchor")
			}
			if reason == "semantic" || reason == "member_set" {
				reader.graph = cloneEnhancementReviewCapture(old.graph)
				reader.graph.Publication, reader.graph.CatalogCaptureID = reader.capture.Publication, reader.capture.CaptureID
				reader.graph.IssuedAtUnixMS, reader.graph.ValidUntilUnixMS = now.Add(-time.Millisecond).UnixMilli(), now.Add(29*time.Second).UnixMilli()
				if _, err := svc.prepareRuntimeEnhancementBinding(t.Context(), request, func() time.Time { return now }); err == nil {
					t.Fatal("observed semantic A→B→A silently regained the original user permission")
				}
			}
		})
	}
}

func TestOwnerReentryCannotConsumeAnotherOwnersPendingConsent(t *testing.T) {
	svc, q, old, now := enhancementResumeReopen(t)
	store := svc.stateStore()
	id := store.state.EnhancementGrants.Slots[0].Record.ID
	bind := func() (RuntimeEnhancementBinding, error) {
		q.CatalogIdentitySHA256 = store.runtimeCatalogAccepted.Catalog.IdentitySHA256
		return svc.prepareRuntimeEnhancementBinding(t.Context(), enhancementRuntimeTestRequest(t, svc, q, id), func() time.Time { return now })
	}
	first := enhancementResumeAdmit(t, svc, q.ProfileID, old, now)
	initial, err := bind()
	if err != nil || initial.Publication != first.capture.Publication {
		t.Fatal("unchanged reviewed scope did not bind to the fresh owner", err)
	}
	newOwner := "rm1:" + strings.Repeat("c", 32) + ":3"
	enhancementResumeAdmitOwner(t, svc, q.ProfileID, first, now, newOwner)
	if _, ok := store.enhancementGrantCommitted[id]; ok {
		t.Fatal("retired owner's execution anchor survived")
	}
	enhancementResumeAdmitOwner(t, svc, q.ProfileID, first, now, first.capture.Publication.OwnerEpoch)
	if _, err := bind(); err == nil {
		t.Fatal("re-entered owner consumed the intervening owner's unused consent admission")
	}
	fresh := enhancementResumeAdmitOwner(t, svc, q.ProfileID, first, now, "rm1:"+strings.Repeat("a", 32)+":4")
	current, err := bind()
	if err != nil || current.Publication != fresh.capture.Publication || current.RecordSHA256 != initial.RecordSHA256 {
		t.Fatal("fresh owner failed to revalidate unchanged durable consent", err)
	}
}

func TestEnhancementConsentResumeConcurrentPreparationProducesOneFreshAnchor(t *testing.T) {
	svc, q, old, now := enhancementResumeReopen(t)
	enhancementResumeAdmit(t, svc, q.ProfileID, old, now)
	q.CatalogIdentitySHA256 = svc.stateStore().runtimeCatalogAccepted.Catalog.IdentitySHA256
	request := enhancementRuntimeTestRequest(t, svc, q, svc.stateStore().state.EnhancementGrants.Slots[0].Record.ID)
	var wg sync.WaitGroup
	errors := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := svc.prepareRuntimeEnhancementBinding(context.Background(), request, func() time.Time { return now })
			errors <- err
		}()
	}
	wg.Wait()
	close(errors)
	for err := range errors {
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(svc.stateStore().enhancementGrantCommitted) != 1 || len(svc.stateStore().enhancementGrantResume) != 0 {
		t.Fatal("concurrent resume duplicated or lost a user permission")
	}
}

func TestEnhancementConsentResumePassiveHealthChangesActualNewCandidateOrderWithoutRestoringCustody(t *testing.T) {
	svc, learner, lease, query, reader, clock, dir := enhancementQualifiedFixture(t)
	store := svc.stateStore()
	underlay := "sha256:" + strings.Repeat("4", 64) // Trusted Host-port fixture, not Android evidence.
	for _, id := range []string{"resume:1", "resume:2"} {
		w := &enhancementNonFlowSettlementWitness{enhancementLearningTestWitness: &enhancementLearningTestWitness{lease: lease, current: true,
			facts: enhancementNonFlowSettlementFacts(lease, query, clock.Add(10), id)}}
		if result, err := learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{w}); err != nil || result.Accepted != 1 || w.acknowledgements != 1 {
			t.Fatal("original typed failure did not settle", result, err)
		}
	}
	flow := scopedTransferOpened(t, learner, lease, query, clock, "resume:3", query.Candidates[1].Identity, nil)
	scopedTransferWindow(t, learner, flow, clock, 1, time.Second, 32<<10)
	terminal := scopedTransferNextFacts(flow, clock, 2, 10*time.Millisecond, 1024)
	terminal.Kind, terminal.Windows[0].Terminal = "transport_closed", true
	if result, err := learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{&enhancementLearningTestWitness{lease: lease, current: true, facts: terminal}}); err != nil || result.Accepted != 1 || !flow.TerminalSettled() {
		t.Fatal("original actual Core flow terminal did not settle", result, err)
	}
	wantCache := cloneRuntimeEnhancementTargetCacheState(store.state.RuntimeScopedTargetCache)
	wantGrants := cloneEnhancementGrants(store.state.EnhancementGrants)
	profile := lease.Binding().ProfileID
	if err := svc.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	fresh := newServiceWithStore(reopened)
	t.Cleanup(func() { _ = fresh.Close() })
	now := time.UnixMilli(clock.Load() + 1000)
	enhancementResumeAdmit(t, fresh, profile, reader, now)
	request := enhancementCollectionRequest(t, fresh, profile)
	request.NetworkContext.StableUnderlaySHA256 = underlay
	request.NetworkContext.AndroidNetworkGeneration, request.NetworkContext.Revision = 19, 11
	request.NetworkContext.DNSEpoch, request.NetworkContext.RouteEpoch = 11, 11
	collection, err := fresh.prepareRuntimeEnhancementExecutionCollection(t.Context(), request, func() time.Time { return now })
	if err != nil || len(collection.Leases()) != 1 {
		t.Fatal("resumed current network collection", err)
	}
	current, err := fresh.PrepareRuntimeEnhancementTargetLearning(t.Context(), collection)
	if err != nil {
		t.Fatal(err)
	}
	newQuery := query
	newQuery.DNSContextID = "fresh-native-dns-context"
	newQuery.Candidates = append([]routing.ScopedNativeRankCandidate{}, query.Candidates...)
	for i := range newQuery.Candidates {
		newQuery.Candidates[i].Identity = "new-native/" + newQuery.Candidates[i].Identity
	}
	newLease := collection.Leases()[0]
	health, ok := current.Read(newLease, newQuery, now.UnixMilli())
	if !ok || len(health.Health) != 2 || health.ObservedAtUnixMS != wantCache.Entries[0].Snapshot.ObservedAtUnixMS ||
		health.TransferComparison != nil || health.TransferTrialPreference != nil || health.TransferCollectionPreference != nil ||
		health.Trial != nil || health.ChainGuard != nil || health.ComparisonIdentitySHA256 != "" {
		t.Fatal("original pure passive health was not revalidated, or old private custody revived", health, ok)
	}
	ranker, err := routing.PrepareScopedNativeRank(current.private.profile, current.private.generation, collection.Planning().Behavior, newQuery.Candidates)
	if err != nil {
		t.Fatal(err)
	}
	cold, err := ranker.Rank(routing.ScopedNativeRankInput{NowUnixMS: now.UnixMilli(), ValidUntilUnixMS: newLease.Binding().ValidUntilUnixMS,
		Network: current.private.network, MatchKey: routing.RouteMatchKey{Kind: "MATCH"}, ColdOriginalIdentity: newQuery.Candidates[0].Identity})
	if err != nil || cold.OrderedCandidateIdentities[0] != newQuery.Candidates[0].Identity {
		t.Fatal("unlearned control did not keep original candidate", cold, err)
	}
	plan, err := ranker.Rank(routing.ScopedNativeRankInput{NowUnixMS: now.UnixMilli(), ValidUntilUnixMS: newLease.Binding().ValidUntilUnixMS,
		Network: current.private.network, MatchKey: routing.RouteMatchKey{Kind: "MATCH"},
		Health: health.Health, HealthObservedAtUnixMS: health.ObservedAtUnixMS, HealthValidUntilUnixMS: health.ValidUntilUnixMS})
	if err != nil || plan.OrderedCandidateIdentities[0] != newQuery.Candidates[1].Identity || lease.Current() {
		t.Fatal("old healthy alternate did not affect the real shared new-connection Rank", plan, err)
	}
	if !reflect.DeepEqual(wantCache, reopened.state.RuntimeScopedTargetCache) || !reflect.DeepEqual(wantGrants, reopened.state.EnhancementGrants) {
		t.Fatal("read-only resume rewrote original source, timestamps, deadlines, counts or user consent")
	}
	for _, row := range current.private.cache.view.Load().entries {
		if row.nativeAuthenticated || row.transferAuthenticated || row.trial != nil || len(row.proxySetups) != 0 || len(row.responseStarts) != 0 || len(row.chainCaptures) != 0 {
			t.Fatal("pure health projection authenticated the raw entry or recreated private I/O state")
		}
	}
	for _, reason := range []string{"legacy", "semantic", "duplicate", "direction", "target", "rule"} {
		t.Run(reason, func(t *testing.T) {
			changed := newQuery
			changed.Candidates = append([]routing.ScopedNativeRankCandidate{}, newQuery.Candidates...)
			switch reason {
			case "legacy":
				changed.Candidates[0].SemanticSHA256 = ""
			case "semantic":
				changed.Candidates[0].SemanticSHA256 = "sha256:" + strings.Repeat("3", 64)
			case "duplicate":
				changed.Candidates[0].SemanticSHA256 = changed.Candidates[1].SemanticSHA256
			case "direction":
				changed.Candidates[0].Direction = "direct"
			case "target":
				changed.Target.Identity.Value = "other.example"
			case "rule":
				changed.RuleFingerprint = "sha256:" + strings.Repeat("3", 64)
			}
			if _, ok := current.Read(newLease, changed, now.UnixMilli()); ok {
				t.Fatal("unproven branch or changed target/context reused old health")
			}
		})
	}
	key, _ := current.private.key(newLease, newQuery, now.UnixMilli())
	for _, proof := range []string{"", "sha256:" + strings.Repeat("5", 64)} {
		changed := key
		changed.Scope.Network.StableUnderlaySHA256 = proof
		if _, ok := current.private.resumedPassiveHealth(newLease, changed, newQuery, current.private.cache.view.Load(), now.UnixMilli(), now.UnixMilli()); ok {
			t.Fatal("missing or different real underlay proof reused prior network health")
		}
	}
	if _, ok := current.private.resumedPassiveHealth(newLease, key, newQuery, current.private.cache.view.Load(), now.Add(6*time.Minute).UnixMilli(), now.Add(6*time.Minute).UnixMilli()); ok {
		t.Fatal("resume renewed expired original passive facts")
	}
}

func TestEnhancementConsentResumeAfterSQLiteRestartRevalidatesCurrentNativeSource(t *testing.T) {
	dir := t.TempDir()
	store, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	svc, q, reader, now := enhancementExecutionFixture(t, store)
	_, confirmed := enhancementRuntimeTestConfirm(t, svc, q, now, 864100)
	old := enhancementCollectionPrepare(t, svc, q.ProfileID, func() time.Time { return now.Add(2 * time.Millisecond) })
	want := cloneEnhancementGrants(store.state.EnhancementGrants)
	if err := svc.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	fresh := newServiceWithStore(reopened)
	t.Cleanup(func() { _ = fresh.Close() })
	currentTime := now.Add(time.Second)
	native := enhancementResumeAdmit(t, fresh, q.ProfileID, reader, currentTime)
	version := reopened.versionLocked()
	collection, err := fresh.prepareRuntimeEnhancementExecutionCollection(context.Background(), enhancementCollectionRequest(t, fresh, q.ProfileID), func() time.Time { return currentTime })
	if err != nil || collection == nil || len(collection.Leases()) != 1 || !collection.Current() {
		t.Fatalf("unchanged durable consent did not resume under the new current source without another Confirm: %v", err)
	}
	binding := collection.Leases()[0].Binding()
	if binding.RecordID != confirmed.EnhancementGrant.RecordID || binding.Publication != native.capture.Publication ||
		binding.Publication == old.Binding().Publication || binding.Roots[0].RuntimeIdentity == old.Leases()[0].Binding().Roots[0].RuntimeIdentity ||
		old.Current() || old.Leases()[0].Current() {
		t.Fatal("recovery reused old source/actor/custody or changed user permission")
	}
	if !reflect.DeepEqual(want, reopened.state.EnhancementGrants) || reopened.versionLocked() != version || len(reopened.enhancementGrantPreviews) != 0 {
		t.Fatal("recovery changed original consent, deadline, state version or fabricated a review")
	}
}
