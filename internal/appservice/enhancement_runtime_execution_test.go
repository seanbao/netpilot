package appservice

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

// These trusted-port controls prove Core issuance and revocation fences. They
// do not model an actual native occurrence, adapter branch or network/DNS lane.
type enhancementExecutionTestReader struct {
	*enhancementRuntimeTestReader
	sourceErr   error
	onSource    func(context.Context)
	sourceCalls atomic.Int64
	bounded     atomic.Bool
}

func (r *enhancementExecutionTestReader) ValidateRuntimeEnhancementExecutionSource(ctx context.Context, ref RuntimeEnhancementExecutionSourceReference) error {
	r.sourceCalls.Add(1)
	if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) <= runtimeEnhancementExecutionCheckBudget {
		r.bounded.Store(true)
	}
	if r.onSource != nil {
		r.onSource(ctx)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if r.sourceErr != nil {
		return r.sourceErr
	}
	if !r.valid || !r.graphValid || ref.CatalogCaptureID != r.graph.CatalogCaptureID || ref.CaptureID != r.graph.CaptureID ||
		ref.Publication != r.graph.Publication || ref.IssuedAtUnixMS != r.graph.IssuedAtUnixMS || ref.ValidUntilUnixMS != r.graph.ValidUntilUnixMS {
		return ErrRuntimeCatalogSource
	}
	return nil
}

func enhancementExecutionFixture(t *testing.T, store *stateStore) (*Service, EnhancementGroupGrantReviewRequest, *enhancementExecutionTestReader, time.Time) {
	t.Helper()
	svc, q, base, now := enhancementRuntimeTestFixture(t, store)
	r := &enhancementExecutionTestReader{enhancementRuntimeTestReader: base}
	svc.stateStore().runtimeCatalogAccepted.Reader = r
	return svc, q, r, now
}

func enhancementExecutionIssue(t *testing.T, svc *Service, q EnhancementGroupGrantReviewRequest, id string, clock func() time.Time) *RuntimeEnhancementExecutionLease {
	t.Helper()
	lease, err := svc.issueRuntimeEnhancementExecution(context.Background(), enhancementRuntimeTestRequest(t, svc, q, id), clock)
	if err != nil || lease == nil || !lease.Current() {
		t.Fatalf("issue current scoped lease: %v %+v", err, lease)
	}
	return lease
}

func TestEnhancementExecutionOnlyCommittedOpaqueAuthorityAndDetachedBinding(t *testing.T) {
	svc, q, reader, now := enhancementExecutionFixture(t, nil)
	store := svc.stateStore()
	review, err := svc.previewEnhancementGroupGrant(context.Background(), q, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	if review.Scope.Kind != "group" || len(store.enhancementGrantCommitted) != 0 ||
		(&RuntimeEnhancementExecutionLease{}).Current() || (*RuntimeEnhancementExecutionLease)(nil).Current() {
		t.Fatal("preview, literal or nil created execution authority")
	}
	_, outcome := enhancementRuntimeTestConfirm(t, svc, q, now.Add(time.Millisecond), 860200)
	currentTime := now.Add(3 * time.Millisecond)
	before, version := cloneStateFile(store.state), store.versionLocked()
	lease := enhancementExecutionIssue(t, svc, q, outcome.EnhancementGrant.RecordID, func() time.Time { return currentTime })
	b := lease.Binding()
	if b.Scope.Group == nil || b.Scope.Group.Name != "AUTO" || b.CaptureID != reader.graph.CaptureID ||
		b.ValidUntilUnixMS != reader.graph.ValidUntilUnixMS || b.RecordSHA256 != outcome.EnhancementGrant.RecordSHA256 ||
		b.ProfileContentSHA256 != store.state.Profiles[q.ProfileID].ContentRef.ContentSHA256 || b.ProfileContentSHA256 == b.Publication.ArtifactSHA256 ||
		len(b.Roots) != 1 || !reader.bounded.Load() {
		t.Fatal("issuer lost exact binding or bounded source validation", b)
	}
	b.Scope.Group.Name = "caller changed"
	*b.Permissions.WithinOriginalGroup = false
	b.Permissions.OtherGroups = append(b.Permissions.OtherGroups, model.EnhancementGrantGroupBinding{Name: "counterfeit"})
	b.Roots[0].RuntimeIdentity = "counterfeit"
	if fresh := lease.Binding(); fresh.Scope.Group.Name != "AUTO" || !*fresh.Permissions.WithinOriginalGroup || len(fresh.Permissions.OtherGroups) != 0 ||
		fresh.Roots[0].RuntimeIdentity == "counterfeit" || !lease.Current() {
		t.Fatal("display copy modified private execution authority")
	}
	if !reflect.DeepEqual(before, store.state) || store.versionLocked() != version || len(store.runtimeCatalogIssued) != 0 || len(store.runtimeTargetIssued) != 0 {
		t.Fatal("issuance mutated desired state or enabled shared route plans")
	}
	for _, value := range []any{lease, *lease} {
		if _, err := json.Marshal(value); !errors.Is(err, ErrRuntimeEnhancementExecution) {
			t.Fatal("opaque authority became JSON", err)
		}
	}
	var counterfeit RuntimeEnhancementExecutionLease
	if err := json.Unmarshal([]byte(`{}`), &counterfeit); !errors.Is(err, ErrRuntimeEnhancementExecution) || counterfeit.Current() {
		t.Fatal("JSON restored scoped execution authority", err)
	}
	if _, err := json.Marshal(lease.Binding()); err != nil {
		t.Fatal("binding display metadata should remain serializable", err)
	}
}

func TestEnhancementExecutionReferenceMissingAnchorAndUnsupportedFacetDeny(t *testing.T) {
	for _, reason := range []string{"unknown_record", "stale_state", "wrong_profile", "wrong_configuration", "wrong_catalog", "missing_anchor", "missing_facet", "cancelled", "uncertain"} {
		t.Run(reason, func(t *testing.T) {
			svc, q, r, now := enhancementExecutionFixture(t, nil)
			_, outcome := enhancementRuntimeTestConfirm(t, svc, q, now, 860210)
			store := svc.stateStore()
			request := enhancementRuntimeTestRequest(t, svc, q, outcome.EnhancementGrant.RecordID)
			ctx := context.Background()
			switch reason {
			case "unknown_record":
				request.RecordID = "egr1:" + strings.Repeat("e", 32)
			case "stale_state":
				request.ExpectedStateVersion.Generation++
			case "wrong_profile":
				request.ProfileID = "not-the-profile"
			case "wrong_configuration":
				request.ExpectedConfigurationRevision = "sha256:" + strings.Repeat("d", 64)
			case "wrong_catalog":
				request.CatalogIdentitySHA256 = "sha256:" + strings.Repeat("d", 64)
			case "missing_anchor":
				store.enhancementGrantCommitted = nil
			case "missing_facet":
				store.runtimeCatalogAccepted.Reader = r.enhancementRuntimeTestReader
			case "cancelled":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			case "uncertain":
				store.durabilityUncertain = true
			}
			if lease, err := svc.issueRuntimeEnhancementExecution(ctx, request, func() time.Time { return now.Add(2 * time.Millisecond) }); err == nil || lease != nil {
				t.Fatal("untrusted or unavailable provenance minted authority", lease, err)
			}
			if reason != "missing_anchor" && reason != "uncertain" && len(store.enhancementGrantCommitted) != 1 {
				t.Fatal("bad reference/cancellation consumed unrelated valid anchor")
			}
			if reason == "uncertain" && len(store.enhancementGrantCommitted) != 0 {
				t.Fatal("installed uncertainty retained process-local authority")
			}
		})
	}
}

func TestEnhancementExecutionTransientContentionAndSetupCancellationDoNotConsume(t *testing.T) {
	svc, q, r, now := enhancementExecutionFixture(t, nil)
	_, outcome := enhancementRuntimeTestConfirm(t, svc, q, now, 860220)
	clock := func() time.Time { return now.Add(2 * time.Millisecond) }
	request := enhancementRuntimeTestRequest(t, svc, q, outcome.EnhancementGrant.RecordID)
	ctx, cancel := context.WithCancel(context.Background())
	lease, err := svc.issueRuntimeEnhancementExecution(ctx, request, clock)
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	if !lease.Current() {
		t.Fatal("setup context cancellation revoked already issued scope")
	}
	store := svc.stateStore()
	store.mu.Lock()
	if !lease.Current() {
		t.Fatal("unrelated Core lock still blocks unchanged committed authority")
	}
	store.mu.Unlock()
	if !lease.Current() {
		t.Fatal("Core contention permanently consumed a valid lease")
	}
	for _, transient := range []error{context.Canceled, context.DeadlineExceeded} {
		r.sourceErr = transient
		if lease.Current() {
			t.Fatal("transient native validation error admitted a route")
		}
		r.sourceErr = nil
		if !lease.Current() {
			t.Fatal("transient native validation consumed valid custody")
		}
	}
	r.onSource = func(ctx context.Context) {
		// Force the bounded validator to finish at its deadline, without any
		// production Current path creating a background worker or native read.
		<-ctx.Done()
	}
	start := time.Now()
	if lease.Current() || time.Since(start) > 250*time.Millisecond {
		t.Fatal("bounded source deadline admitted or blocked excessively")
	}
	r.onSource = nil
	if !lease.Current() || len(store.enhancementGrantCommitted) != 1 {
		t.Fatal("source timeout consumed provenance instead of failing closed")
	}
}

func TestEnhancementExecutionCurrentMismatchRetiresSharedCopiesPermanently(t *testing.T) {
	for _, reason := range []string{"collection", "slot", "record", "record_expiry", "lineage", "configuration", "anchor", "lifecycle", "uncertain", "catalog_replacement", "owner", "source", "native_slot", "expiry", "clock"} {
		t.Run(reason, func(t *testing.T) {
			svc, q, r, now := enhancementExecutionFixture(t, nil)
			_, outcome := enhancementRuntimeTestConfirm(t, svc, q, now, 860230)
			currentTime := now.Add(2 * time.Millisecond)
			lease := enhancementExecutionIssue(t, svc, q, outcome.EnhancementGrant.RecordID, func() time.Time { return currentTime })
			copied := *lease
			store := svc.stateStore()
			restore := func() {}
			switch reason {
			case "collection":
				old := store.state.EnhancementGrants.Epoch
				store.state.EnhancementGrants.Epoch++
				restore = func() { store.state.EnhancementGrants.Epoch = old }
			case "slot":
				old := store.state.EnhancementGrants.Slots[0].Revision
				store.state.EnhancementGrants.Slots[0].Revision++
				restore = func() { store.state.EnhancementGrants.Slots[0].Revision = old }
			case "record":
				old := store.state.EnhancementGrants.Slots[0].Record.IdentitySHA256
				store.state.EnhancementGrants.Slots[0].Record.IdentitySHA256 = "sha256:" + strings.Repeat("f", 64)
				restore = func() { store.state.EnhancementGrants.Slots[0].Record.IdentitySHA256 = old }
			case "record_expiry":
				old := store.state.EnhancementGrants.Slots[0].Record.ExpiresAtUnixMS
				store.state.EnhancementGrants.Slots[0].Record.ExpiresAtUnixMS = currentTime.UnixMilli()
				restore = func() { store.state.EnhancementGrants.Slots[0].Record.ExpiresAtUnixMS = old }
			case "lineage":
				old := store.version.Lineage
				store.version.Lineage = "alternate-lineage"
				restore = func() { store.version.Lineage = old }
			case "configuration":
				old := store.state.RuntimePolicy[q.ProfileID]
				changed := old
				changed.Strategy = "latency"
				if err := store.mutateAndSaveLocked(func() { store.state.RuntimePolicy[q.ProfileID] = changed }); err != nil {
					t.Fatal(err)
				}
				restore = func() {
					if err := store.mutateAndSaveLocked(func() { store.state.RuntimePolicy[q.ProfileID] = old }); err != nil {
						t.Fatal(err)
					}
				}
			case "anchor":
				old := store.enhancementGrantCommitted
				store.enhancementGrantCommitted = nil
				restore = func() { store.enhancementGrantCommitted = old }
			case "lifecycle":
				old := store.lifecycle
				store.lifecycle = stateLifecycleClosed
				restore = func() { store.lifecycle = old }
			case "uncertain":
				store.durabilityUncertain = true
				restore = func() { store.durabilityUncertain = false }
			case "catalog_replacement":
				old := store.runtimeCatalogAccepted
				copy := *old
				store.runtimeCatalogAccepted = &copy
				restore = func() { store.runtimeCatalogAccepted = old }
			case "owner":
				old := store.runtimeCatalogAccepted.Publication.OwnerEpoch
				store.runtimeCatalogAccepted.Publication.OwnerEpoch = "new-owner"
				restore = func() { store.runtimeCatalogAccepted.Publication.OwnerEpoch = old }
			case "source":
				r.sourceErr = ErrRuntimeCatalogSource
				restore = func() { r.sourceErr = nil }
			case "native_slot":
				old := r.graph.CaptureID
				r.graph.CaptureID = strings.Repeat("e", 32)
				restore = func() { r.graph.CaptureID = old }
			case "expiry":
				currentTime = time.UnixMilli(lease.Binding().ValidUntilUnixMS)
				restore = func() { currentTime = now.Add(3 * time.Millisecond) }
			case "clock":
				currentTime = now.Add(-time.Millisecond)
				restore = func() { currentTime = now.Add(3 * time.Millisecond) }
			}
			store.mu.Lock()
			publishRuntimeEnhancementAuthorityLocked(store)
			store.mu.Unlock()
			if lease.Current() || copied.Current() {
				t.Fatal("changed authority retained current lease", reason)
			}
			restore()
			store.mu.Lock()
			publishRuntimeEnhancementAuthorityLocked(store)
			store.mu.Unlock()
			if lease.Current() || copied.Current() {
				t.Fatal("A-to-B-to-A restored retired execution authority", reason)
			}
		})
	}
}

func TestEnhancementExecutionNativeWindowRefreshDoesNotRenewOldLease(t *testing.T) {
	svc, q, r, now := enhancementExecutionFixture(t, nil)
	_, outcome := enhancementRuntimeTestConfirm(t, svc, q, now, 860240)
	currentTime := now.Add(2 * time.Millisecond)
	old := enhancementExecutionIssue(t, svc, q, outcome.EnhancementGrant.RecordID, func() time.Time { return currentTime })
	oldBinding := old.Binding()
	currentTime = now.Add(30 * time.Second)
	r.readError = ErrRuntimeCatalogSource
	r.fresh = cloneEnhancementReviewCapture(r.graph)
	r.fresh.CaptureID = strings.Repeat("7", 32)
	r.fresh.IssuedAtUnixMS = currentTime.Add(-time.Millisecond).UnixMilli()
	r.fresh.ValidUntilUnixMS = currentTime.Add(29 * time.Second).UnixMilli()
	fresh := enhancementExecutionIssue(t, svc, q, outcome.EnhancementGrant.RecordID, func() time.Time { return currentTime })
	if old.Current() || old.Binding().CaptureID != oldBinding.CaptureID || old.Binding().ValidUntilUnixMS != oldBinding.ValidUntilUnixMS ||
		fresh.Binding().CaptureID == oldBinding.CaptureID || r.refreshes != 1 || len(svc.stateStore().enhancementGrantCommitted) != 1 {
		t.Fatal("metadata refresh renewed old authority or recreated a missing anchor")
	}
}

func TestEnhancementExecutionActualJournalRevokeAndReplayCannotRevive(t *testing.T) {
	svc, q, _, now := enhancementExecutionFixture(t, nil)
	command, outcome := enhancementRuntimeTestConfirm(t, svc, q, now, 860250)
	store := svc.stateStore()
	clock := func() time.Time { return now.Add(2 * time.Millisecond) }
	lease := enhancementExecutionIssue(t, svc, q, outcome.EnhancementGrant.RecordID, clock)
	record := cloneEnhancementGrantRecord(*store.state.EnhancementGrants.Slots[0].Record)
	revoke := mutationRequestForTest(t, now, 860251, CoreMutationRevokeEnhancementGrant,
		revokeEnhancementGrantMutationPayload{ProfileID: q.ProfileID, RecordID: record.ID, ExpectedRecordRevision: record.Revision,
			ExpectedRecordSHA256: record.IdentitySHA256, ExpectedCollectionRevision: lease.Binding().CollectionRevision,
			ExpectedSlotRevision: lease.Binding().SlotRevision})
	ended, err := svc.executeCoreMutationAt(context.Background(), revoke, now.Add(3*time.Millisecond))
	if err != nil || ended.State != MutationStateCommitted || lease.Current() {
		t.Fatal("successful durable revoke retained execution lease", err, ended)
	}
	replayed, err := svc.executeCoreMutationAt(context.Background(), command, now.Add(4*time.Millisecond))
	if err != nil || !replayed.Replayed || lease.Current() || len(store.enhancementGrantCommitted) != 0 {
		t.Fatal("terminal replay revived scoped authority", err, replayed)
	}
	if next, err := svc.issueRuntimeEnhancementExecution(context.Background(), enhancementRuntimeTestRequest(t, svc, q, record.ID), clock); err == nil || next != nil {
		t.Fatal("revoked desired/replayed record reissued authority")
	}
}

func TestEnhancementExecutionConcurrentCurrentIsRaceFreeAndNoIO(t *testing.T) {
	svc, q, r, now := enhancementExecutionFixture(t, nil)
	_, outcome := enhancementRuntimeTestConfirm(t, svc, q, now, 860260)
	lease := enhancementExecutionIssue(t, svc, q, outcome.EnhancementGrant.RecordID, func() time.Time { return now.Add(2 * time.Millisecond) })
	reads, refreshes, graphValidations := r.graphReads, r.refreshes, r.graphValidations
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 32; j++ {
				_ = lease.Current() // Contention may reject this attempt, never grant more.
				b := lease.Binding()
				if b.Scope.Group == nil {
					t.Error("concurrent metadata lost its original scope")
				}
			}
		}()
	}
	wg.Wait()
	if !lease.Current() || r.graphReads != reads || r.refreshes != refreshes || r.graphValidations != graphValidations {
		t.Fatal("Current traversed/refreshed native metadata or consumed on contention")
	}
}

func TestEnhancementExecutionOtherScopeCommitRequiresNewLeaseButPreservesAnchor(t *testing.T) {
	svc, ruleReq, base, now := enhancementRuleReviewTestFixture(t, nil)
	enhancementRuntimeTestIDs(base)
	r := &enhancementExecutionTestReader{enhancementRuntimeTestReader: &enhancementRuntimeTestReader{enhancementReviewTestReader: base}}
	store := svc.stateStore()
	store.runtimeCatalogAccepted.Reader = r
	groupReq := EnhancementGroupGrantReviewRequest{ProfileID: ruleReq.ProfileID, ExpectedStateVersion: ruleReq.ExpectedStateVersion,
		ExpectedConfigurationRevision: ruleReq.ExpectedConfigurationRevision, CatalogIdentitySHA256: ruleReq.CatalogIdentitySHA256,
		GroupName: "AUTO", Permissions: ruleReq.Permissions}
	_, first := enhancementRuntimeTestConfirm(t, svc, groupReq, now, 860270)
	currentTime := now.Add(2 * time.Millisecond)
	old := enhancementExecutionIssue(t, svc, groupReq, first.EnhancementGrant.RecordID, func() time.Time { return currentTime })
	ruleReq.ExpectedStateVersion = store.versionLocked()
	review, err := svc.previewEnhancementRuleGrant(context.Background(), ruleReq, func() time.Time { return currentTime })
	if err != nil {
		t.Fatal(err)
	}
	command := mutationRequestForTest(t, now, 860271, CoreMutationConfirmEnhancementGrant,
		confirmEnhancementGrantMutationPayload{ProfileID: ruleReq.ProfileID, ReviewID: review.ReviewID, ReviewSHA256: review.ReviewSHA256,
			ExpectedCollectionRevision: review.CollectionRevision, ExpectedSlotRevision: review.SlotRevision})
	second, err := svc.executeCoreMutationAt(context.Background(), command, now.Add(3*time.Millisecond))
	currentTime = now.Add(4 * time.Millisecond)
	if err != nil || second.State != MutationStateCommitted || old.Current() || len(store.enhancementGrantCommitted) != 2 {
		t.Fatal("other scope commit retained old collection lease or erased original anchor", err, second)
	}
	fresh := enhancementExecutionIssue(t, svc, groupReq, first.EnhancementGrant.RecordID, func() time.Time { return currentTime })
	if old.Current() || fresh.Binding().CollectionRevision == old.Binding().CollectionRevision || fresh.Binding().SlotRevision != old.Binding().SlotRevision {
		t.Fatal("new collection authority revived old lease or changed unchanged exact slot")
	}
	ruleLease := enhancementExecutionIssue(t, svc, groupReq, second.EnhancementGrant.RecordID, func() time.Time { return currentTime })
	if b := ruleLease.Binding(); b.Scope.Rule == nil || b.Scope.Rule.BindingOrdinal != 0 || b.Scope.Kind != "rule" ||
		b.Scope.Rule.RuleFingerprint != base.capture.Rules[0].RuleFingerprint || b.Scope.Group != nil {
		t.Fatal("native rule occurrence authority became shared group/adapter authority", b)
	}
	// A normal diagnostic commit moves Core version, but neither editable
	// configuration nor the explicit committed scope collection changed.
	clear := mutationRequestForTest(t, now, 860272, CoreMutationClearRuntimeDiagnostics, clearRuntimeDiagnosticsMutationPayload{ProfileID: groupReq.ProfileID})
	cleared, err := svc.executeCoreMutationAt(context.Background(), clear, now.Add(5*time.Millisecond))
	currentTime = now.Add(6 * time.Millisecond)
	if err != nil || cleared.State != MutationStateCommitted || !fresh.Current() || !ruleLease.Current() || len(store.enhancementGrantCommitted) != 2 {
		t.Fatal("non-configuration diagnostics revoked unchanged committed scope", err, cleared)
	}
	_ = enhancementExecutionIssue(t, svc, groupReq, first.EnhancementGrant.RecordID, func() time.Time { return currentTime })
}

func TestEnhancementExecutionFinalSourceFailureAndCancellationDoNotLoseAnchor(t *testing.T) {
	for _, reason := range []string{"slot_retired", "cancelled"} {
		t.Run(reason, func(t *testing.T) {
			svc, q, r, now := enhancementExecutionFixture(t, nil)
			_, outcome := enhancementRuntimeTestConfirm(t, svc, q, now, 860280)
			request := enhancementRuntimeTestRequest(t, svc, q, outcome.EnhancementGrant.RecordID)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if reason == "cancelled" {
				r.onSource = func(context.Context) { cancel() }
			} else {
				r.sourceErr = ErrRuntimeEnhancementExecution
			}
			lease, err := svc.issueRuntimeEnhancementExecution(ctx, request, func() time.Time { return now.Add(2 * time.Millisecond) })
			if err == nil || lease != nil || len(svc.stateStore().enhancementGrantCommitted) != 1 {
				t.Fatal("failed final native ref published authority or consumed continuity anchor", err, lease)
			}
			r.onSource, r.sourceErr = nil, nil
			_ = enhancementExecutionIssue(t, svc, q, outcome.EnhancementGrant.RecordID, func() time.Time { return now.Add(3 * time.Millisecond) })
		})
	}
}

func TestEnhancementExecutionSQLiteRestartAndTerminalReplayNeverReissue(t *testing.T) {
	dir := t.TempDir()
	store, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	svc, q, _, now := enhancementExecutionFixture(t, store)
	command, outcome := enhancementRuntimeTestConfirm(t, svc, q, now, 860290)
	lease := enhancementExecutionIssue(t, svc, q, outcome.EnhancementGrant.RecordID, func() time.Time { return now.Add(2 * time.Millisecond) })
	if err := svc.Close(); err != nil || lease.Current() {
		t.Fatal("closing actual SQLite owner retained execution authority", err)
	}
	reopened, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	fresh := newServiceWithStore(reopened)
	t.Cleanup(func() { _ = fresh.Close() })
	if len(reopened.enhancementGrantCommitted) != 0 || reopened.state.EnhancementGrants.Slots[0].State != model.EnhancementGrantActive {
		t.Fatal("actual SQLite restart restored execution provenance or changed desired record")
	}
	replayed, err := fresh.executeCoreMutationAt(context.Background(), command, now.Add(3*time.Millisecond))
	if err != nil || !replayed.Replayed || replayed.EnhancementGrant.RecordID != outcome.EnhancementGrant.RecordID || lease.Current() {
		t.Fatal("terminal replay revived old execution lease", err, replayed)
	}
	if issued, err := fresh.issueRuntimeEnhancementExecution(context.Background(), enhancementRuntimeTestRequest(t, fresh, q, outcome.EnhancementGrant.RecordID), func() time.Time { return now.Add(4 * time.Millisecond) }); err == nil || issued != nil {
		t.Fatal("restored desired active record/journal receipt reissued authority")
	}
}
