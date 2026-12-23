package appservice

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

type enhancementCollectionValidationReader struct {
	*enhancementExecutionTestReader
	validation func(context.Context) error
}

func (r *enhancementCollectionValidationReader) ValidateRuntimeRouteCatalog(ctx context.Context, id string, publication RuntimeCatalogPublication) error {
	if r.validation != nil {
		if err := r.validation(ctx); err != nil {
			return err
		}
	}
	return r.enhancementExecutionTestReader.ValidateRuntimeRouteCatalog(ctx, id, publication)
}

func enhancementCollectionRequest(t *testing.T, svc *Service, profileID string) RuntimeEnhancementExecutionCollectionRequest {
	t.Helper()
	store := svc.stateStore()
	revision, err := profileConfigurationRevision(store.state, profileID, store.version.Lineage)
	if err != nil {
		t.Fatal(err)
	}
	return RuntimeEnhancementExecutionCollectionRequest{ProfileID: profileID, ExpectedStateVersion: store.versionLocked(),
		ExpectedConfigurationRevision: revision, CatalogIdentitySHA256: store.runtimeCatalogAccepted.Catalog.IdentitySHA256,
		NetworkContext: &model.RuntimeNetworkContextObservation{AndroidNetworkGeneration: 3, Revision: 2, Transport: "wifi", IPv4Available: true, IPv6Available: true, DNSEpoch: 1, RouteEpoch: 1}}
}

func enhancementCollectionPrepare(t *testing.T, svc *Service, profileID string, clock func() time.Time) *RuntimeEnhancementExecutionCollection {
	t.Helper()
	collection, err := svc.prepareRuntimeEnhancementExecutionCollection(context.Background(), enhancementCollectionRequest(t, svc, profileID), clock)
	if err != nil || collection == nil || !collection.Current() {
		t.Fatalf("prepare committed cohort: %v", err)
	}
	return collection
}

func enhancementCollectionTwoScopes(t *testing.T) (*Service, EnhancementGroupGrantReviewRequest, *enhancementExecutionTestReader, time.Time) {
	t.Helper()
	svc, ruleReq, base, now := enhancementRuleReviewTestFixture(t, nil)
	enhancementRuntimeTestIDs(base)
	reader := &enhancementExecutionTestReader{enhancementRuntimeTestReader: &enhancementRuntimeTestReader{enhancementReviewTestReader: base}}
	store := svc.stateStore()
	store.runtimeCatalogAccepted.Reader = reader
	group := EnhancementGroupGrantReviewRequest{ProfileID: ruleReq.ProfileID, ExpectedStateVersion: ruleReq.ExpectedStateVersion,
		ExpectedConfigurationRevision: ruleReq.ExpectedConfigurationRevision, CatalogIdentitySHA256: ruleReq.CatalogIdentitySHA256,
		GroupName: "AUTO", Permissions: ruleReq.Permissions}
	enhancementRuntimeTestConfirm(t, svc, group, now, 861010)
	ruleReq.ExpectedStateVersion = store.versionLocked()
	review, err := svc.previewEnhancementRuleGrant(context.Background(), ruleReq, func() time.Time { return now.Add(2 * time.Millisecond) })
	if err != nil {
		t.Fatal(err)
	}
	command := mutationRequestForTest(t, now, 861011, CoreMutationConfirmEnhancementGrant, confirmEnhancementGrantMutationPayload{
		ProfileID: ruleReq.ProfileID, ReviewID: review.ReviewID, ReviewSHA256: review.ReviewSHA256,
		ExpectedCollectionRevision: review.CollectionRevision, ExpectedSlotRevision: review.SlotRevision})
	result, err := svc.executeCoreMutationAt(context.Background(), command, now.Add(3*time.Millisecond))
	if err != nil || result.State != MutationStateCommitted || len(store.enhancementGrantCommitted) != 2 {
		t.Fatal("second normal scope confirm", err)
	}
	return svc, group, reader, now
}

func TestEnhancementExecutionCollectionOpaqueAllAnchorsAndDetachedPlanning(t *testing.T) {
	svc, q, reader, now := enhancementCollectionTwoScopes(t)
	store := svc.stateStore()
	before, version := cloneStateFile(store.state), store.versionLocked()
	c := enhancementCollectionPrepare(t, svc, q.ProfileID, func() time.Time { return now.Add(5 * time.Millisecond) })
	if len(c.Leases()) != 2 || c.Binding().CaptureID != reader.graph.CaptureID || c.Binding().SourceStateVersion != version {
		t.Fatal("cohort omitted a committed overlapping scope")
	}
	seen := map[string]bool{}
	for _, lease := range c.Leases() {
		b := lease.Binding()
		seen[b.Scope.Kind] = true
		if b.CollectionRevision != c.Binding().CollectionRevision || b.CaptureID != c.Binding().CaptureID || b.Publication != c.Binding().Publication || !lease.Current() {
			t.Fatal("mixed native or desired cohort")
		}
	}
	if !seen["group"] || !seen["rule"] {
		t.Fatal("scope overlap was flattened to an adapter-wide grant")
	}
	p := c.Planning()
	if p.Profile.ID != q.ProfileID || p.Profile.ContentSHA256 != c.Binding().ProfileContentSHA256 || p.Generation == 0 || p.Behavior.GraphGeneration != p.Generation ||
		p.Network.ProfileContentSHA256 != p.Profile.ContentSHA256 || p.Network.AndroidNetworkGeneration != 3 || p.Network.DNSEpoch != 1 {
		t.Fatal("planning did not derive authoritative profile/network context", p)
	}
	p.Profile.ID = "caller"
	if len(p.Behavior.AllowedPaths) > 0 {
		p.Behavior.AllowedPaths[0].Name = "caller"
	}
	leases := c.Leases()
	leases[0] = nil
	if c.Planning().Profile.ID == "caller" || c.Leases()[0] == nil || !c.Current() {
		t.Fatal("detached getters altered private cohort")
	}
	if !reflect.DeepEqual(before, store.state) || store.versionLocked() != version || len(store.runtimeCatalogIssued) != 0 {
		t.Fatal("collection issuance mutated desired state/global templates")
	}
	for _, v := range []any{c, *c} {
		if _, err := json.Marshal(v); !errors.Is(err, ErrRuntimeEnhancementExecution) {
			t.Fatal("cohort serialized", err)
		}
	}
	var literal RuntimeEnhancementExecutionCollection
	if json.Unmarshal([]byte(`{}`), &literal) == nil || literal.Current() || (&RuntimeEnhancementExecutionCollection{}).Current() || (*RuntimeEnhancementExecutionCollection)(nil).Current() {
		t.Fatal("literal or JSON minted collection")
	}
}

func TestEnhancementExecutionCollectionTelemetryAndDiagnosticsDoNotRevoke(t *testing.T) {
	svc, q, _, now := enhancementExecutionFixture(t, nil)
	enhancementRuntimeTestConfirm(t, svc, q, now, 861020)
	currentTime := now.Add(2 * time.Millisecond)
	c := enhancementCollectionPrepare(t, svc, q.ProfileID, func() time.Time { return currentTime })
	store := svc.stateStore()
	request := enhancementCollectionRequest(t, svc, q.ProfileID)
	epoch, version := store.state.EnhancementGrants.Epoch, store.versionLocked()
	if _, err := reportRuntimeObservationsWithEvidenceForTest(svc, context.Background(), model.ReportRuntimeObservationRequest{ProfileID: q.ProfileID,
		Observations: []model.RuntimeObservation{{ID: "scoped-telemetry", State: "closed", Network: "tcp", Host: "a.example", Destination: "192.0.2.80:443", Outbound: "AUTO",
			CreatedAt: now.Unix(), ObservedAt: now.Unix(), ClosedAt: now.Unix(), Suspect: true, Reason: "test diagnostic"}}}); err != nil {
		t.Fatal(err)
	}
	if store.versionLocked().Generation <= version.Generation || store.state.EnhancementGrants.Epoch != epoch || !c.Current() || !c.Leases()[0].Current() {
		t.Fatal("actual runtime history telemetry revoked a confirmed scope")
	}
	stale, err := svc.prepareRuntimeEnhancementExecutionCollection(t.Context(), request, func() time.Time { return currentTime })
	if stale != nil || !errors.Is(err, ErrRuntimeEnhancementCollectionStateAdvanced) || !errors.Is(err, ErrRuntimeEnhancementExecution) ||
		!c.Current() || !c.Leases()[0].Current() || store.state.EnhancementGrants.Epoch != epoch {
		t.Fatal("lost collection CAS issued authority, revoked the installed scope or lost its error category", err)
	}
	command := mutationRequestForTest(t, now, 861021, CoreMutationClearRuntimeDiagnostics, clearRuntimeDiagnosticsMutationPayload{ProfileID: q.ProfileID})
	result, err := svc.executeCoreMutationAt(context.Background(), command, now.Add(3*time.Millisecond))
	currentTime = now.Add(4 * time.Millisecond)
	if err != nil || result.State != MutationStateCommitted || !c.Current() || !c.Leases()[0].Current() || store.state.EnhancementGrants.Epoch != epoch {
		t.Fatal("diagnostic journal commit revoked unchanged cohort", err)
	}
	store.mu.Lock()
	store.version.Generation = version.Generation   // Deliberately observed invalid rollback, never a product write.
	publishRuntimeEnhancementAuthorityLocked(store) // Explicit negative committed-head publication.
	store.mu.Unlock()
	if c.Current() || c.Leases()[0].Current() {
		t.Fatal("observed Core generation rollback revived custody")
	}
}

func TestEnhancementExecutionCollectionConfigurationABAPermanentlyNeedsReview(t *testing.T) {
	svc, q, _, now := enhancementExecutionFixture(t, nil)
	enhancementRuntimeTestConfirm(t, svc, q, now, 861030)
	c := enhancementCollectionPrepare(t, svc, q.ProfileID, func() time.Time { return now.Add(2 * time.Millisecond) })
	store := svc.stateStore()
	old := store.state.RuntimePolicy[q.ProfileID]
	changed := old
	changed.Strategy = "latency"
	store.mu.Lock()
	err := store.mutateAndSaveLocked(func() { store.state.RuntimePolicy[q.ProfileID] = changed })
	if err == nil {
		err = store.mutateAndSaveLocked(func() { store.state.RuntimePolicy[q.ProfileID] = old })
	}
	store.mu.Unlock()
	if err != nil || c.Current() || c.Leases()[0].Current() || store.state.EnhancementGrants.Slots[0].State == model.EnhancementGrantActive {
		t.Fatal("real config A-B-A restored old consent", err)
	}
	// Re-admitting a current equivalent native catalog is not a new Confirm.
	copyCatalog := *store.runtimeCatalogAccepted
	store.runtimeCatalogAccepted = &copyCatalog
	next := enhancementCollectionPrepare(t, svc, q.ProfileID, func() time.Time { return now.Add(3 * time.Millisecond) })
	if len(next.Leases()) != 0 || len(store.enhancementGrantCommitted) != 0 || c.Current() {
		t.Fatal("equivalent configuration re-admission reissued old anchor")
	}
}

func TestEnhancementExecutionCollectionRefreshAndFreshAcceptedCatalogNeverRenewOld(t *testing.T) {
	svc, q, r, now := enhancementExecutionFixture(t, nil)
	enhancementRuntimeTestConfirm(t, svc, q, now, 861040)
	currentTime := now.Add(2 * time.Millisecond)
	clock := func() time.Time { return currentTime }
	old := enhancementCollectionPrepare(t, svc, q.ProfileID, clock)
	currentTime = now.Add(31 * time.Second)
	if old.Current() {
		t.Fatal("old collection exceeded native fixed deadline")
	}
	r.fresh = cloneEnhancementReviewCapture(r.graph)
	r.fresh.CaptureID = strings.Repeat("b", 32)
	r.fresh.IssuedAtUnixMS = currentTime.Add(-time.Millisecond).UnixMilli()
	r.fresh.ValidUntilUnixMS = currentTime.Add(29 * time.Second).UnixMilli()
	r.readError = ErrRuntimeCatalogSource
	copyCatalog := *svc.stateStore().runtimeCatalogAccepted
	svc.stateStore().runtimeCatalogAccepted = &copyCatalog
	fresh := enhancementCollectionPrepare(t, svc, q.ProfileID, clock)
	if len(fresh.Leases()) != 1 || fresh.Binding().CaptureID == old.Binding().CaptureID || fresh.Binding().ValidUntilUnixMS <= old.Binding().ValidUntilUnixMS || old.Current() || r.refreshes != 1 {
		t.Fatal("same-source refresh failed or renewed old authority")
	}
	// A changed native parent may not borrow the successful prior commit.
	r.graph.Objects[1].RuntimeIdentity = "rn1:" + strings.Repeat("f", 32)
	copyCatalog = *svc.stateStore().runtimeCatalogAccepted
	svc.stateStore().runtimeCatalogAccepted = &copyCatalog
	if c, err := svc.prepareRuntimeEnhancementExecutionCollection(context.Background(), enhancementCollectionRequest(t, svc, q.ProfileID), clock); err == nil || c != nil || len(svc.stateStore().enhancementGrantCommitted) != 0 {
		t.Fatal("new child UUID reissued stale confirmed native lineage", err)
	}
}

func TestEnhancementExecutionCollectionNoPartialMixedCaptureOrCancellation(t *testing.T) {
	for _, reason := range []string{"mixed_capture", "cancelled", "transient_source"} {
		t.Run(reason, func(t *testing.T) {
			svc, q, r, now := enhancementCollectionTwoScopes(t)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			r.onMetadataRead = func() {
				if reason == "cancelled" {
					cancel()
				}
			}
			// All scopes use the same frozen graph. Change the live slot
			// between that one read and the actual final source check.
			if reason == "mixed_capture" {
				r.onSource = func(context.Context) { r.graph.CaptureID = strings.Repeat("c", 32) }
			}
			if reason == "transient_source" {
				r.sourceErr = context.DeadlineExceeded
			}
			c, err := svc.prepareRuntimeEnhancementExecutionCollection(ctx, enhancementCollectionRequest(t, svc, q.ProfileID), func() time.Time { return now.Add(5 * time.Millisecond) })
			if err == nil || c != nil || len(svc.stateStore().enhancementGrantCommitted) != 2 {
				t.Fatal("partial/mixed/cancelled cohort escaped or lost unchanged anchors", err)
			}
			r.onMetadataRead = nil
			r.onSource = nil
			r.sourceErr = nil
			fresh := enhancementCollectionPrepare(t, svc, q.ProfileID, func() time.Time { return now.Add(6 * time.Millisecond) })
			if len(fresh.Leases()) != 2 {
				t.Fatal("failed control request silently omitted a committed declaration")
			}
		})
	}
}

func TestEnhancementExecutionCollectionBadReferencesAndNetworkNeverMint(t *testing.T) {
	for _, reason := range []string{"state", "config", "catalog", "profile", "network_nil", "network_generation", "network_dns", "network_transport", "network_stack", "uncertain", "closed",
		"stale_lineage", "stale_config", "stale_catalog", "stale_profile", "stale_uncertain"} {
		t.Run(reason, func(t *testing.T) {
			svc, q, _, now := enhancementExecutionFixture(t, nil)
			enhancementRuntimeTestConfirm(t, svc, q, now, 861050)
			request := enhancementCollectionRequest(t, svc, q.ProfileID)
			if strings.HasPrefix(reason, "stale_") {
				request.ExpectedStateVersion.Generation--
				if request.ExpectedStateVersion.ValidateCommitted() != nil {
					t.Fatal("fixture requires a valid older version")
				}
			}
			switch strings.TrimPrefix(reason, "stale_") {
			case "state":
				request.ExpectedStateVersion.Generation++
			case "lineage":
				request.ExpectedStateVersion.Lineage = "s1:" + strings.Repeat("a", 32)
			case "config":
				request.ExpectedConfigurationRevision = "sha256:" + strings.Repeat("d", 64)
			case "catalog":
				request.CatalogIdentitySHA256 = "sha256:" + strings.Repeat("d", 64)
			case "profile":
				request.ProfileID = "other"
			case "network_nil":
				request.NetworkContext = nil
			case "network_generation":
				request.NetworkContext.AndroidNetworkGeneration = 0
			case "network_dns":
				request.NetworkContext.DNSEpoch = 0
			case "network_transport":
				request.NetworkContext.Transport = "invented"
			case "network_stack":
				request.NetworkContext.IPv4Available = false
				request.NetworkContext.IPv6Available = false
			case "uncertain":
				svc.stateStore().durabilityUncertain = true
			case "closed":
				svc.stateStore().lifecycle = stateLifecycleClosed
			}
			if c, err := svc.prepareRuntimeEnhancementExecutionCollection(context.Background(), request, func() time.Time { return now.Add(2 * time.Millisecond) }); err == nil || c != nil || errors.Is(err, ErrRuntimeEnhancementCollectionStateAdvanced) {
				t.Fatal("bad collection references/network minted authority or looked like a forward CAS race", err)
			}
			if len(svc.stateStore().enhancementGrantCommitted) != 1 {
				t.Fatal("invalid request consumed unrelated private commit")
			}
		})
	}
}

func TestEnhancementExecutionCollectionSQLiteRestartReplayAndRevokeEmpty(t *testing.T) {
	dir := t.TempDir()
	store, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	svc, q, reader, now := enhancementExecutionFixture(t, store)
	command, result := enhancementRuntimeTestConfirm(t, svc, q, now, 861060)
	old := enhancementCollectionPrepare(t, svc, q.ProfileID, func() time.Time { return now.Add(2 * time.Millisecond) })
	if err := svc.Close(); err != nil || old.Current() {
		t.Fatal("close retained cohort", err)
	}
	reopened, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	fresh := newServiceWithStore(reopened)
	t.Cleanup(func() { _ = fresh.Close() })
	if len(reopened.enhancementGrantCommitted) != 0 || reopened.state.EnhancementGrants.Slots[0].State != model.EnhancementGrantActive {
		t.Fatal("restart changed desired or restored private authority")
	}
	copyCatalog := *store.runtimeCatalogAccepted
	reopened.runtimeCatalogAccepted = &copyCatalog
	copyCatalog.Reader = reader
	c := enhancementCollectionPrepare(t, fresh, q.ProfileID, func() time.Time { return now.Add(3 * time.Millisecond) })
	if len(c.Leases()) != 0 {
		t.Fatal("restart desired-active minted cohort")
	}
	replayed, err := fresh.executeCoreMutationAt(context.Background(), command, now.Add(4*time.Millisecond))
	if err != nil || !replayed.Replayed || replayed.EnhancementGrant.RecordID != result.EnhancementGrant.RecordID || len(reopened.enhancementGrantCommitted) != 0 {
		t.Fatal("terminal replay restored execution cohort", err)
	}
	if len(enhancementCollectionPrepare(t, fresh, q.ProfileID, func() time.Time { return now.Add(5 * time.Millisecond) }).Leases()) != 0 {
		t.Fatal("replayed desired state acquired consent")
	}
}

func TestEnhancementExecutionCollectionActualRevokeEmptyAndNoReplayConsent(t *testing.T) {
	svc, q, _, now := enhancementExecutionFixture(t, nil)
	confirm, result := enhancementRuntimeTestConfirm(t, svc, q, now, 861070)
	old := enhancementCollectionPrepare(t, svc, q.ProfileID, func() time.Time { return now.Add(2 * time.Millisecond) })
	store := svc.stateStore()
	r := cloneEnhancementGrantRecord(*store.state.EnhancementGrants.Slots[0].Record)
	revoke := mutationRequestForTest(t, now, 861071, CoreMutationRevokeEnhancementGrant, revokeEnhancementGrantMutationPayload{ProfileID: q.ProfileID, RecordID: r.ID,
		ExpectedRecordRevision: r.Revision, ExpectedRecordSHA256: r.IdentitySHA256, ExpectedCollectionRevision: old.Binding().CollectionRevision, ExpectedSlotRevision: result.EnhancementGrant.SlotRevision})
	outcome, err := svc.executeCoreMutationAt(context.Background(), revoke, now.Add(3*time.Millisecond))
	if err != nil || outcome.State != MutationStateCommitted || old.Current() || old.Leases()[0].Current() {
		t.Fatal("normal durable revoke retained cohort", err)
	}
	empty := enhancementCollectionPrepare(t, svc, q.ProfileID, func() time.Time { return now.Add(4 * time.Millisecond) })
	if len(empty.Leases()) != 0 || len(store.enhancementGrantCommitted) != 0 {
		t.Fatal("revoke did not produce empty committed collection")
	}
	replayed, err := svc.executeCoreMutationAt(context.Background(), confirm, now.Add(5*time.Millisecond))
	if err != nil || !replayed.Replayed || len(store.enhancementGrantCommitted) != 0 || old.Current() {
		t.Fatal("terminal Confirm replay restored revoked scope", err)
	}
	if len(enhancementCollectionPrepare(t, svc, q.ProfileID, func() time.Time { return now.Add(6 * time.Millisecond) }).Leases()) != 0 {
		t.Fatal("replay minted missing committed anchor")
	}
}

func TestEnhancementExecutionCollectionRevokedEmptyRefreshAfterOriginalChildDeadline(t *testing.T) {
	svc, q, reader, now := enhancementExecutionFixture(t, nil)
	confirm, result := enhancementRuntimeTestConfirm(t, svc, q, now, 861074)
	old := enhancementCollectionPrepare(t, svc, q.ProfileID, func() time.Time { return now.Add(2 * time.Millisecond) })
	original := old.Binding()
	store := svc.stateStore()
	parent := store.runtimeCatalogAccepted
	r := cloneEnhancementGrantRecord(*store.state.EnhancementGrants.Slots[0].Record)
	revoke := mutationRequestForTest(t, now, 861075, CoreMutationRevokeEnhancementGrant, revokeEnhancementGrantMutationPayload{ProfileID: q.ProfileID, RecordID: r.ID,
		ExpectedRecordRevision: r.Revision, ExpectedRecordSHA256: r.IdentitySHA256, ExpectedCollectionRevision: original.CollectionRevision, ExpectedSlotRevision: result.EnhancementGrant.SlotRevision})
	outcome, err := svc.executeCoreMutationAt(t.Context(), revoke, now.Add(3*time.Millisecond))
	if err != nil || outcome.State != MutationStateCommitted || old.Current() || len(store.enhancementGrantCommitted) != 0 {
		t.Fatal("actual revoke fixture did not withdraw all committed leases", err)
	}
	afterDeadline := now.Add(31 * time.Second)
	if afterDeadline.UnixMilli() <= original.ValidUntilUnixMS {
		t.Fatal("fixture did not cross original fixed child deadline")
	}
	reader.readError = ErrRuntimeCatalogSource // The existing trusted port models the expired child read.
	reader.fresh = cloneEnhancementReviewCapture(reader.graph)
	reader.fresh.CaptureID = strings.Repeat("3", 32)
	reader.fresh.IssuedAtUnixMS = afterDeadline.Add(-time.Millisecond).UnixMilli()
	reader.fresh.ValidUntilUnixMS = afterDeadline.Add(29 * time.Second).UnixMilli()
	empty, err := svc.prepareRuntimeEnhancementExecutionCollection(t.Context(), enhancementCollectionRequest(t, svc, q.ProfileID), func() time.Time { return afterDeadline })
	if err != nil || empty == nil || !empty.Current() || len(empty.Leases()) != 0 || reader.refreshes != 1 ||
		len(store.enhancementGrantCommitted) != 0 || store.runtimeCatalogAccepted != parent || empty.Binding().CatalogCaptureID != original.CatalogCaptureID ||
		empty.Binding().CaptureID == original.CaptureID || old.Current() || old.Leases()[0].Current() || !reflect.DeepEqual(old.Binding(), original) {
		t.Fatal("explicit current empty cohort could not refresh expired metadata without restoring consent", err)
	}
	replayed, err := svc.executeCoreMutationAt(t.Context(), confirm, afterDeadline.Add(time.Millisecond))
	if err != nil || !replayed.Replayed || len(store.enhancementGrantCommitted) != 0 || old.Current() || len(empty.Leases()) != 0 {
		t.Fatal("new metadata or terminal confirm replay restored withdrawn authority", err)
	}
}

func TestEnhancementExecutionCollectionCatalogCancellationPreservesActualAnchor(t *testing.T) {
	for _, reason := range []string{"cancelled", "budget", "source"} {
		t.Run(reason, func(t *testing.T) {
			svc, q, base, now := enhancementExecutionFixture(t, nil)
			_, result := enhancementRuntimeTestConfirm(t, svc, q, now, 861080)
			r := &enhancementCollectionValidationReader{enhancementExecutionTestReader: base}
			store := svc.stateStore()
			store.runtimeCatalogAccepted.Reader = r
			currentTime := now.Add(2 * time.Millisecond)
			clock := func() time.Time { return currentTime }
			old := enhancementCollectionPrepare(t, svc, q.ProfileID, clock)
			accepted := store.runtimeCatalogAccepted
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			r.validation = func(context.Context) error {
				switch reason {
				case "cancelled":
					cancel()
					return context.Canceled
				case "budget":
					return context.DeadlineExceeded
				default:
					return ErrRuntimeCatalogSource
				}
			}
			_, err := svc.prepareRuntimeEnhancementBinding(ctx, enhancementRuntimeTestRequest(t, svc, q, result.EnhancementGrant.RecordID), clock)
			if err == nil {
				t.Fatal("unavailable current-source validation minted binding")
			}
			if reason == "source" {
				if store.runtimeCatalogAccepted != nil || len(store.enhancementGrantCommitted) != 0 || old.Current() {
					t.Fatal("real source error retained custody")
				}
				return
			}
			if store.runtimeCatalogAccepted != accepted || len(store.enhancementGrantCommitted) != 1 {
				t.Fatal("request cancellation/native budget consumed unchanged anchor")
			}
			r.validation = nil
			if !old.Current() {
				t.Fatal("cancelled request retired old valid collection")
			}
			if _, err := svc.prepareRuntimeEnhancementBinding(context.Background(), enhancementRuntimeTestRequest(t, svc, q, result.EnhancementGrant.RecordID), clock); err != nil {
				t.Fatal("same actual anchor cannot Prepare after cancellation", err)
			}
			currentTime = now.Add(31 * time.Second)
			if old.Current() {
				t.Fatal("transient validation extended expired source deadline")
			}
		})
	}
}

func TestEnhancementExecutionCollectionFirstCaptureAfterRequestClockAndHotNoRead(t *testing.T) {
	svc, q, r, now := enhancementExecutionFixture(t, nil)
	enhancementRuntimeTestConfirm(t, svc, q, now, 861090)
	currentTime := now.Add(2 * time.Millisecond)
	r.onMetadataRead = func() {
		currentTime = now.Add(4 * time.Millisecond)
		r.graph.IssuedAtUnixMS = now.Add(3 * time.Millisecond).UnixMilli()
		r.graph.ValidUntilUnixMS = now.Add(29 * time.Second).UnixMilli()
	}
	c := enhancementCollectionPrepare(t, svc, q.ProfileID, func() time.Time { return currentTime })
	reads, refreshes := r.graphReads, r.refreshes
	r.onMetadataRead = func() { t.Fatal("hot collection check read or refreshed native metadata") }
	for i := 0; i < 5; i++ {
		if !c.Current() || !c.Leases()[0].Current() {
			t.Fatal("fresh capture requested after start was unavailable")
		}
	}
	if r.graphReads != reads || r.refreshes != refreshes {
		t.Fatal("hot current multiplied metadata work")
	}
	store := svc.stateStore()
	store.mu.Lock()
	busy, err := svc.prepareRuntimeEnhancementExecutionCollection(context.Background(), enhancementCollectionRequest(t, svc, q.ProfileID), func() time.Time { return currentTime })
	store.mu.Unlock()
	if busy != nil || !errors.Is(err, context.DeadlineExceeded) || !c.Current() {
		t.Fatal("busy control lane blocked or retired current cohort", err)
	}
}

func TestEnhancementExecutionCollectionClassifiedSourceABANeverRecreatesAnchors(t *testing.T) {
	svc, q, base, now := enhancementCollectionTwoScopes(t)
	r := &enhancementCollectionValidationReader{enhancementExecutionTestReader: base}
	store := svc.stateStore()
	store.runtimeCatalogAccepted.Reader = r
	currentTime := now.Add(5 * time.Millisecond)
	clock := func() time.Time { return currentTime }
	old := enhancementCollectionPrepare(t, svc, q.ProfileID, clock)
	accepted := store.runtimeCatalogAccepted
	request := enhancementCollectionRequest(t, svc, q.ProfileID)
	r.validation = func(context.Context) error { return ErrRuntimeCatalogSource }
	if c, err := svc.prepareRuntimeEnhancementExecutionCollection(context.Background(), request, clock); err == nil || c != nil || store.runtimeCatalogAccepted != nil || len(store.enhancementGrantCommitted) != 0 {
		t.Fatal("classified native parent source failure retained a publication anchor", err)
	}
	if old.Current() {
		t.Fatal("old source cohort remained current")
	}
	// The port models an observed source failure, then equivalent publication
	// labels reappear. This is not an actual native integration/ABA assertion.
	r.validation = nil
	copyCatalog := *accepted
	store.runtimeCatalogAccepted = &copyCatalog
	currentTime = now.Add(6 * time.Millisecond)
	fresh := enhancementCollectionPrepare(t, svc, q.ProfileID, clock)
	if len(fresh.Leases()) != 0 || old.Current() {
		t.Fatal("new same-hash admitted catalog reconstructed consumed source provenance")
	}
}

func TestEnhancementCollectionValidatesOneSharedSourceAndEveryOriginalLease(t *testing.T) {
	svc, q, reader, now := enhancementCollectionTwoScopes(t)
	c := enhancementCollectionPrepare(t, svc, q.ProfileID, func() time.Time { return now.Add(5 * time.Millisecond) })
	leases := c.Leases()
	if len(leases) != 2 || !c.ContainsLease(leases[0]) || !c.ContainsLease(leases[1]) || c.ContainsLease(nil) {
		t.Fatal("collection membership must be the exact issued set")
	}
	copyOfLease := *leases[0]
	if c.ContainsLease(&copyOfLease) {
		t.Fatal("detached handle treated as an original lease")
	}
	for range 3 {
		calls := reader.sourceCalls.Load()
		if !c.Current() || reader.sourceCalls.Load() != calls+1 {
			t.Fatal("one fresh source validation per full check is required")
		}
	}
	// The source check is external to the head read. Retirement during it
	// must withdraw the whole cohort before the result can be used.
	reader.onSource = func(context.Context) { leases[1].private.retired.Store(true) }
	if c.Current() || !c.private.retired.Load() {
		t.Fatal("sibling retirement during validation was missed")
	}
}

func TestEnhancementCollectionIssuesEveryAnchorFromASingleCapture(t *testing.T) {
	svc, q, reader, now := enhancementCollectionTwoScopes(t)
	for range 2 {
		reads, checks, sources := reader.graphReads, reader.exactChecks, reader.sourceCalls.Load()
		c, err := svc.prepareRuntimeEnhancementExecutionCollection(t.Context(), enhancementCollectionRequest(t, svc, q.ProfileID), func() time.Time { return now.Add(6 * time.Millisecond) })
		if err != nil || c == nil || len(c.Leases()) != 2 {
			t.Fatal("incomplete authorized set", err)
		}
		if reader.graphReads-reads != 1 || reader.exactChecks-checks != 1 || reader.sourceCalls.Load()-sources != 1 {
			t.Fatalf("multiple acquisitions for one issuance: graph=%d exact=%d source=%d", reader.graphReads-reads, reader.exactChecks-checks, reader.sourceCalls.Load()-sources)
		}
		for _, l := range c.Leases() {
			if l.private.source != c.private.source || !l.Current() {
				t.Fatal("not the exact original child")
			}
		}
		if !c.Current() {
			t.Fatal("incomplete source after issuance")
		}
	}
}

func TestEnhancementCollectionRejectsChangeDuringFinalSourceCheck(t *testing.T) {
	for _, change := range []string{"published_child", "record", "anchor", "catalog", "clock", "cancel"} {
		t.Run(change, func(t *testing.T) {
			svc, q, reader, now := enhancementCollectionTwoScopes(t)
			store := svc.stateStore()
			plan := enhancementCollectionRequest(t, svc, q.ProfileID)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			reader.onSource = func(context.Context) {
				reader.onSource = nil
				switch change {
				case "published_child":
					reader.graph.CaptureID = strings.Repeat("a", 32)
				case "anchor":
					for id := range store.enhancementGrantCommitted {
						delete(store.enhancementGrantCommitted, id)
						break
					}
				case "record":
					for _, slot := range store.state.EnhancementGrants.Slots {
						if slot.Record != nil {
							slot.Record.Revision++
							break
						}
					}
				case "catalog":
					copy := *store.runtimeCatalogAccepted
					store.runtimeCatalogAccepted = &copy
				case "clock":
					poisonRuntimeEnhancementAuthorityClock(store)
				case "cancel":
					cancel()
				}
			}
			c, err := svc.prepareRuntimeEnhancementExecutionCollection(ctx, plan, func() time.Time { return now.Add(7 * time.Millisecond) })
			if err == nil || c != nil {
				t.Fatal("mixed or partial cohort escaped")
			}
		})
	}
}

func TestEnhancementExecutionCollectionControlContentionIsSpecificAndNonRetiring(t *testing.T) {
	svc, q, reader, now := enhancementCollectionTwoScopes(t)
	core := enhancementCollectionPrepare(t, svc, q.ProfileID, func() time.Time { return now.Add(5 * time.Millisecond) })
	member := core.Leases()[0]
	for _, tc := range []struct {
		err    error
		cohort string
		lease  string
	}{
		{RuntimeEnhancementSourceContention(t.Context()), "scoped_cohort_current_validator_busy", "lease_validator_busy"},
		{context.DeadlineExceeded, "scoped_cohort_current_validator_transient", "lease_validator_context_or_cancellation"},
		{context.Canceled, "scoped_cohort_current_validator_transient", "lease_validator_context_or_cancellation"},
	} {
		reader.sourceErr = tc.err
		if ok, stage := core.CurrentWithReason(); ok || stage != tc.cohort {
			t.Fatal("incorrect collection classification", ok, stage)
		}
		if ok, stage := member.CurrentWithContextAndReason(t.Context()); ok || stage != tc.lease {
			t.Fatal("incorrect lease classification", ok, stage)
		}
		reader.sourceErr = nil
		if !core.Current() || !member.Current() {
			t.Fatal("transient read revoked original source")
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := RuntimeEnhancementSourceContention(ctx); !errors.Is(err, context.Canceled) || errors.Is(err, ErrRuntimeEnhancementControlBusy) {
		t.Fatal("cancellation hidden as busy", err)
	}
	reader.sourceErr = ErrRuntimeCatalogSource
	if core.Current() {
		t.Fatal("real source loss was accepted")
	}
	reader.sourceErr = nil
	if core.Current() {
		t.Fatal("retired source revived")
	}
}
