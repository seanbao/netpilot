package appservice

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

// Trusted-port unit tests prove commit custody and bounded current metadata,
// not actual native adapters, execution permissions or device routing.
type enhancementRuntimeTestReader struct {
	*enhancementReviewTestReader
	readError, refreshError, exactError error
	fresh                               RuntimeEnhancementCapture
	refreshes, exactChecks              int
	onMetadataRead                      func()
}

type enhancementTraversalCancelContext struct {
	context.Context
	cancel context.CancelFunc
	armed  bool
	checks int
}

func (c *enhancementTraversalCancelContext) Err() error {
	if c.armed {
		c.checks++
		// Constructor check plus two index rows precede the first DFS visit.
		if c.checks == 4 {
			c.cancel()
		}
	}
	return c.Context.Err()
}

func (r *enhancementRuntimeTestReader) ReadRuntimeEnhancementCapture(ctx context.Context, catalogID string, pub RuntimeCatalogPublication) (RuntimeEnhancementCapture, error) {
	if r.onMetadataRead != nil {
		r.onMetadataRead()
	}
	if r.readError != nil {
		return RuntimeEnhancementCapture{}, r.readError
	}
	return r.enhancementReviewTestReader.ReadRuntimeEnhancementCapture(ctx, catalogID, pub)
}

func (r *enhancementRuntimeTestReader) RefreshRuntimeEnhancementCapture(_ context.Context, catalogID string, pub RuntimeCatalogPublication) (RuntimeEnhancementCapture, error) {
	r.refreshes++
	if r.refreshError != nil || !r.valid || catalogID != r.fresh.CatalogCaptureID || pub != r.fresh.Publication {
		return RuntimeEnhancementCapture{}, ErrRuntimeCatalogSource
	}
	r.graph, r.graphValid, r.readError = cloneEnhancementReviewCapture(r.fresh), true, nil
	return cloneEnhancementReviewCapture(r.graph), nil
}

func (r *enhancementRuntimeTestReader) ValidateRuntimeEnhancementCaptureBinding(ctx context.Context, capture RuntimeEnhancementCapture) error {
	r.exactChecks++
	if r.exactError != nil || !reflect.DeepEqual(capture, r.graph) {
		return ErrRuntimeCatalogSource
	}
	return r.ValidateRuntimeEnhancementCapture(ctx, capture.CaptureID, capture.CatalogCaptureID, capture.Publication)
}

func enhancementRuntimeTestIDs(reader *enhancementReviewTestReader) {
	for i := range reader.graph.Objects {
		reader.graph.Objects[i].RuntimeIdentity = "rn1:" + strings.Repeat(string(rune('a'+i)), 32)
	}
	reader.graph = cloneEnhancementReviewCapture(reader.graph)
}

func enhancementRuntimeTestFixture(t *testing.T, store *stateStore) (*Service, EnhancementGroupGrantReviewRequest, *enhancementRuntimeTestReader, time.Time) {
	t.Helper()
	svc, req, base, now := enhancementReviewTestFixture(t, store)
	enhancementRuntimeTestIDs(base)
	r := &enhancementRuntimeTestReader{enhancementReviewTestReader: base}
	svc.stateStore().runtimeCatalogAccepted.Reader = r
	return svc, req, r, now
}

func enhancementRuntimeTestConfirm(t *testing.T, svc *Service, q EnhancementGroupGrantReviewRequest, now time.Time, sequence int) (CoreMutationExecuteRequest, *CoreMutationOutcome) {
	t.Helper()
	review, err := svc.previewEnhancementGroupGrant(context.Background(), q, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	command := mutationRequestForTest(t, now, sequence, CoreMutationConfirmEnhancementGrant,
		confirmEnhancementGrantMutationPayload{ProfileID: q.ProfileID, ReviewID: review.ReviewID, ReviewSHA256: review.ReviewSHA256,
			ExpectedCollectionRevision: review.CollectionRevision, ExpectedSlotRevision: review.SlotRevision})
	outcome, err := svc.executeCoreMutationAt(context.Background(), command, now.Add(time.Millisecond))
	if err != nil || outcome == nil || outcome.State != MutationStateCommitted || outcome.EnhancementGrant == nil {
		t.Fatalf("confirm: %v %+v", err, outcome)
	}
	return command, outcome
}

func TestEnhancementRuntimeBindingRevocationReplacementAndReplayCannotRestore(t *testing.T) {
	svc, q, _, now := enhancementRuntimeTestFixture(t, nil)
	firstCommand, first := enhancementRuntimeTestConfirm(t, svc, q, now, 860020)
	store := svc.stateStore()
	record := cloneEnhancementGrantRecord(*store.state.EnhancementGrants.Slots[0].Record)
	revoke := mutationRequestForTest(t, now, 860021, CoreMutationRevokeEnhancementGrant,
		revokeEnhancementGrantMutationPayload{ProfileID: q.ProfileID, RecordID: record.ID, ExpectedRecordRevision: record.Revision,
			ExpectedRecordSHA256: record.IdentitySHA256, ExpectedCollectionRevision: enhancementGrantCollectionRevision(store.state.EnhancementGrants, store.version.Lineage),
			ExpectedSlotRevision: first.EnhancementGrant.SlotRevision})
	ended, err := svc.executeCoreMutationAt(context.Background(), revoke, now.Add(2*time.Millisecond))
	if err != nil || ended.State != MutationStateCommitted || len(store.enhancementGrantCommitted) != 0 {
		t.Fatal("revocation did not retire committed anchor", err, ended)
	}
	q.ExpectedStateVersion = store.versionLocked()
	_, second := enhancementRuntimeTestConfirm(t, svc, q, now.Add(3*time.Millisecond), 860022)
	if len(store.enhancementGrantCommitted) != 1 || second.EnhancementGrant.RecordID == first.EnhancementGrant.RecordID {
		t.Fatal("fresh review did not produce independent committed provenance")
	}
	oldReq := enhancementRuntimeTestRequest(t, svc, q, first.EnhancementGrant.RecordID)
	if _, err := svc.prepareRuntimeEnhancementBinding(context.Background(), oldReq, func() time.Time { return now.Add(5 * time.Millisecond) }); err == nil {
		t.Fatal("replaced/revoked record obtained current binding")
	}
	store.enhancementGrantCommitted = nil
	replayed, err := svc.executeCoreMutationAt(context.Background(), firstCommand, now.Add(6*time.Millisecond))
	if err != nil || !replayed.Replayed || len(store.enhancementGrantCommitted) != 0 {
		t.Fatal("old terminal replay rehydrated private provenance", err, replayed)
	}
	currentReq := enhancementRuntimeTestRequest(t, svc, q, second.EnhancementGrant.RecordID)
	if _, err := svc.prepareRuntimeEnhancementBinding(context.Background(), currentReq, func() time.Time { return now.Add(7 * time.Millisecond) }); err == nil {
		t.Fatal("current active desired record alone recreated provenance")
	}
}

func TestEnhancementRuntimeBindingCollectionChangePreservesExactOtherScope(t *testing.T) {
	svc, ruleReq, base, now := enhancementRuleReviewTestFixture(t, nil)
	enhancementRuntimeTestIDs(base)
	reader := &enhancementRuntimeTestReader{enhancementReviewTestReader: base}
	store := svc.stateStore()
	store.runtimeCatalogAccepted.Reader = reader
	groupReq := EnhancementGroupGrantReviewRequest{ProfileID: ruleReq.ProfileID, ExpectedStateVersion: ruleReq.ExpectedStateVersion,
		ExpectedConfigurationRevision: ruleReq.ExpectedConfigurationRevision, CatalogIdentitySHA256: ruleReq.CatalogIdentitySHA256,
		GroupName: "AUTO", Permissions: ruleReq.Permissions}
	_, first := enhancementRuntimeTestConfirm(t, svc, groupReq, now, 860030)
	oldCollection := enhancementGrantCollectionRevision(store.state.EnhancementGrants, store.version.Lineage)
	ruleReq.ExpectedStateVersion = store.versionLocked()
	review, err := svc.previewEnhancementRuleGrant(context.Background(), ruleReq, func() time.Time { return now.Add(2 * time.Millisecond) })
	if err != nil {
		t.Fatal(err)
	}
	command := mutationRequestForTest(t, now, 860031, CoreMutationConfirmEnhancementGrant,
		confirmEnhancementGrantMutationPayload{ProfileID: ruleReq.ProfileID, ReviewID: review.ReviewID, ReviewSHA256: review.ReviewSHA256,
			ExpectedCollectionRevision: review.CollectionRevision, ExpectedSlotRevision: review.SlotRevision})
	second, err := svc.executeCoreMutationAt(context.Background(), command, now.Add(3*time.Millisecond))
	if err != nil || second.State != MutationStateCommitted || len(store.enhancementGrantCommitted) != 2 {
		t.Fatal("second scope erased unchanged scope anchor", err, second)
	}
	request := enhancementRuntimeTestRequest(t, svc, groupReq, first.EnhancementGrant.RecordID)
	binding, err := svc.prepareRuntimeEnhancementBinding(context.Background(), request, func() time.Time { return now.Add(4 * time.Millisecond) })
	if err != nil || binding.CollectionRevision == oldCollection || binding.SlotRevision != first.EnhancementGrant.SlotRevision {
		t.Fatal("surviving exact slot did not get current collection metadata", err, binding)
	}
	request.RecordID = second.EnhancementGrant.RecordID
	ruleBinding, err := svc.prepareRuntimeEnhancementBinding(context.Background(), request, func() time.Time { return now.Add(5 * time.Millisecond) })
	if err != nil || ruleBinding.Scope.Rule == nil || ruleBinding.Scope.Rule.BindingOrdinal != 0 {
		t.Fatal("actual occurrence provenance did not prepare", err, ruleBinding)
	}
	store.runtimeCatalogAccepted.NativeRules[0].RuleIndex++
	if _, err := svc.prepareRuntimeEnhancementBinding(context.Background(), request, func() time.Time { return now.Add(6 * time.Millisecond) }); err == nil || len(store.enhancementGrantCommitted) != 1 {
		t.Fatal("changed actual occurrence digest survived or unrelated slot was erased")
	}
}

func TestEnhancementRuntimeBindingReferenceAndWindowFailuresGrantNothing(t *testing.T) {
	for _, reason := range []string{"unknown_record", "wrong_profile", "stale_state", "wrong_config", "wrong_catalog", "cancelled", "refresh_failure", "expired_window", "extended_window", "exact_reference_mismatch", "uncertain_durability"} {
		t.Run(reason, func(t *testing.T) {
			svc, q, reader, now := enhancementRuntimeTestFixture(t, nil)
			_, outcome := enhancementRuntimeTestConfirm(t, svc, q, now, 860040)
			request := enhancementRuntimeTestRequest(t, svc, q, outcome.EnhancementGrant.RecordID)
			ctx := context.Background()
			switch reason {
			case "unknown_record":
				request.RecordID = "egr1:" + strings.Repeat("1", 32)
			case "wrong_profile":
				request.ProfileID = "unknown"
			case "stale_state":
				request.ExpectedStateVersion.Generation--
			case "wrong_config":
				request.ExpectedConfigurationRevision = "sha256:" + strings.Repeat("e", 64)
			case "wrong_catalog":
				request.CatalogIdentitySHA256 = "sha256:" + strings.Repeat("e", 64)
			case "cancelled":
				cancelled, cancel := context.WithCancel(ctx)
				cancel()
				ctx = cancelled
			case "refresh_failure":
				reader.readError, reader.refreshError = ErrRuntimeCatalogSource, ErrRuntimeCatalogSource
			case "expired_window":
				reader.graph.ValidUntilUnixMS = now.UnixMilli()
			case "extended_window":
				reader.graph.ValidUntilUnixMS = reader.graph.IssuedAtUnixMS + 30_001
			case "exact_reference_mismatch":
				reader.exactError = ErrRuntimeCatalogSource
			case "uncertain_durability":
				svc.stateStore().durabilityUncertain = true
			}
			before := cloneStateFile(svc.stateStore().state)
			if _, err := svc.prepareRuntimeEnhancementBinding(ctx, request, func() time.Time { return now.Add(2 * time.Millisecond) }); err == nil {
				t.Fatal("invalid request/read window returned current metadata")
			}
			if !reflect.DeepEqual(before, svc.stateStore().state) || len(svc.stateStore().runtimeCatalogIssued) != 0 {
				t.Fatal("failed metadata preparation changed business state or issued routes")
			}
		})
	}
}

func TestEnhancementRuntimeBindingSQLiteTerminalFailureNeverPublishesAnchor(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, q, _, now := enhancementRuntimeTestFixture(t, store)
	t.Cleanup(func() { _ = svc.Close() })
	review, err := svc.previewEnhancementGroupGrant(context.Background(), q, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	command := mutationRequestForTest(t, now, 860050, CoreMutationConfirmEnhancementGrant,
		confirmEnhancementGrantMutationPayload{ProfileID: q.ProfileID, ReviewID: review.ReviewID, ReviewSHA256: review.ReviewSHA256,
			ExpectedCollectionRevision: review.CollectionRevision, ExpectedSlotRevision: review.SlotRevision})
	before := cloneEnhancementGrants(store.state.EnhancementGrants)
	_, err = store.coreState.history.db.Exec(`CREATE TRIGGER enhancement_runtime_terminal_fault BEFORE UPDATE ON core_mutation_journal
WHEN NEW.operation = 'confirm_enhancement_grant' AND NEW.state = 'committed'
BEGIN SELECT RAISE(ABORT, 'injected runtime anchor terminal failure'); END`)
	if err != nil {
		t.Fatal(err)
	}
	failed, err := svc.executeCoreMutationAt(context.Background(), command, now.Add(time.Millisecond))
	if err != nil || failed.State != MutationStateReserved || failed.ErrorCode != "persistence_failed" || len(store.enhancementGrantCommitted) != 0 ||
		!reflect.DeepEqual(before, store.state.EnhancementGrants) {
		t.Fatal("failed real SQLite atomic commit leaked business state/anchor", err, failed)
	}
	var durableState string
	if err := store.coreState.history.db.QueryRow("SELECT state FROM core_mutation_journal WHERE logical_id = ?", command.LogicalID).Scan(&durableState); err != nil || durableState != MutationStateReserved {
		t.Fatal("failed terminal write leaked a committed journal outcome", err, durableState)
	}
	var payload []byte
	if err := store.coreState.history.db.QueryRow("SELECT payload FROM core_business_state WHERE singleton = 1").Scan(&payload); err != nil {
		t.Fatal(err)
	}
	var business coreBusinessStateFileV13
	if err := json.Unmarshal(payload, &business); err != nil || !reflect.DeepEqual(before, business.EnhancementGrants) {
		t.Fatal("failed SQLite terminal write leaked candidate desired state", err)
	}
	if _, err := store.coreState.history.db.Exec("DROP TRIGGER enhancement_runtime_terminal_fault"); err != nil {
		t.Fatal(err)
	}
	resumed, err := svc.resumeCoreMutationAt(context.Background(), CoreMutationResumeRequest{LogicalID: command.LogicalID}, now.Add(2*time.Millisecond))
	if err != nil || resumed.State != MutationStateCommitted || len(store.enhancementGrantCommitted) != 1 {
		t.Fatal("same-process valid private review did not retain only after actual terminal success", err, resumed)
	}
}

func TestEnhancementRuntimeBindingSQLiteRestartAndTerminalReplayNeverRehydrate(t *testing.T) {
	dir := t.TempDir()
	store, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	svc, q, _, now := enhancementRuntimeTestFixture(t, store)
	command, outcome := enhancementRuntimeTestConfirm(t, svc, q, now, 860060)
	if len(store.enhancementGrantCommitted) != 1 {
		t.Fatal("successful SQLite commit did not retain same-process provenance")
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
	if len(reopened.enhancementGrantCommitted) != 0 || len(reopened.state.EnhancementGrants.Slots) != 1 ||
		reopened.state.EnhancementGrants.Slots[0].State != model.EnhancementGrantActive {
		t.Fatal("restart changed durable desired state or restored native provenance")
	}
	replayed, err := fresh.executeCoreMutationAt(context.Background(), command, now.Add(2*time.Millisecond))
	if err != nil || !replayed.Replayed || replayed.EnhancementGrant.RecordID != outcome.EnhancementGrant.RecordID || len(reopened.enhancementGrantCommitted) != 0 {
		t.Fatal("terminal replay reconstructed provenance", err, replayed)
	}
	request := enhancementRuntimeTestRequest(t, fresh, q, outcome.EnhancementGrant.RecordID)
	if _, err := fresh.prepareRuntimeEnhancementBinding(context.Background(), request, func() time.Time { return now.Add(3 * time.Millisecond) }); err == nil {
		t.Fatal("restarted desired active record became current binding")
	}
}

func TestEnhancementRuntimeBindingConcurrentPrepareIsDetachedAndNonMutating(t *testing.T) {
	svc, q, _, now := enhancementRuntimeTestFixture(t, nil)
	_, outcome := enhancementRuntimeTestConfirm(t, svc, q, now, 860070)
	request := enhancementRuntimeTestRequest(t, svc, q, outcome.EnhancementGrant.RecordID)
	before := cloneStateFile(svc.stateStore().state)
	var wg sync.WaitGroup
	failures := make(chan error, 16)
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			binding, err := svc.prepareRuntimeEnhancementBinding(context.Background(), request, func() time.Time { return now.Add(2 * time.Millisecond) })
			if err != nil {
				failures <- err
				return
			}
			binding.Roots[0].RuntimeIdentity = "caller concurrent mutation"
			*binding.Permissions.WithinOriginalGroup = false
		}()
	}
	wg.Wait()
	close(failures)
	for err := range failures {
		t.Error(err)
	}
	if !reflect.DeepEqual(before, svc.stateStore().state) || len(svc.stateStore().enhancementGrantCommitted) != 1 {
		t.Fatal("concurrent metadata preparation changed desired state or anchor")
	}
}

func TestEnhancementRuntimeBindingUnknownRuntimeIdentityNeverRetainsAnchor(t *testing.T) {
	svc, q, reader, now := enhancementRuntimeTestFixture(t, nil)
	reader.graph.Objects[0].RuntimeIdentity = ""
	_, outcome := enhancementRuntimeTestConfirm(t, svc, q, now, 860080)
	if len(svc.stateStore().enhancementGrantCommitted) != 0 {
		t.Fatal("unknown UUID became committed native provenance")
	}
	request := enhancementRuntimeTestRequest(t, svc, q, outcome.EnhancementGrant.RecordID)
	if _, err := svc.prepareRuntimeEnhancementBinding(context.Background(), request, func() time.Time { return now.Add(2 * time.Millisecond) }); !errors.Is(err, ErrRuntimeEnhancementBinding) {
		t.Fatal("desired consent with unknown native identity acquired metadata", err)
	}
}

func TestEnhancementRuntimeBindingMetadataReadFailureDistinguishesSourceChangeAndCancellation(t *testing.T) {
	for _, reason := range []string{"source_changed_during_read", "cancelled_during_read", "same_source_slot_unavailable"} {
		t.Run(reason, func(t *testing.T) {
			svc, q, reader, now := enhancementRuntimeTestFixture(t, nil)
			_, outcome := enhancementRuntimeTestConfirm(t, svc, q, now, 860090)
			request := enhancementRuntimeTestRequest(t, svc, q, outcome.EnhancementGrant.RecordID)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			reader.readError, reader.refreshError = ErrRuntimeCatalogSource, ErrRuntimeCatalogSource
			if reason == "source_changed_during_read" {
				reader.onMetadataRead = func() { reader.valid = false }
			} else if reason == "cancelled_during_read" {
				reader.onMetadataRead = cancel
			}
			if _, err := svc.prepareRuntimeEnhancementBinding(ctx, request, func() time.Time { return now.Add(2 * time.Millisecond) }); err == nil {
				t.Fatal("failed/cancelled metadata read returned a binding")
			}
			anchors := len(svc.stateStore().enhancementGrantCommitted)
			if reason == "source_changed_during_read" && anchors != 0 || reason != "source_changed_during_read" && anchors != 1 {
				t.Fatal("read-window or caller cancellation was confused with permanent source retirement", anchors)
			}
			reader.onMetadataRead, reader.readError, reader.refreshError, reader.valid = nil, nil, nil, true
			_, err := svc.prepareRuntimeEnhancementBinding(context.Background(), request, func() time.Time { return now.Add(3 * time.Millisecond) })
			if reason == "source_changed_during_read" && err == nil || reason != "source_changed_during_read" && err != nil {
				t.Fatal("source ABA revived provenance or transient/cancelled read destroyed same-source custody", err)
			}
		})
	}
}

func TestEnhancementRuntimeBindingRelatedDescendantUUIDABAAndUnrelatedRoot(t *testing.T) {
	for _, edge := range []string{"member", "fallback", "dialer", "unrelated_root"} {
		t.Run(edge, func(t *testing.T) {
			svc, q, reader, now := enhancementRuntimeTestFixture(t, nil)
			h := "sha256:" + strings.Repeat("c", 64)
			reader.graph.Objects = append(reader.graph.Objects, RuntimeEnhancementObject{ObjectID: "n2", Name: "other-leaf", Kind: "Direct",
				Complete: true, RuntimeIdentity: "rn1:" + strings.Repeat("c", 32), SemanticSHA256: h, Direction: "direct"})
			reader.graph.ObjectCount = 3
			switch edge {
			case "member":
				reader.graph.Objects[0].EffectiveMembers = append(reader.graph.Objects[0].EffectiveMembers, "n2")
			case "fallback":
				reader.graph.Objects[0].EmptyFallbackID = "n2"
			case "dialer":
				reader.graph.Objects[0].DialerObjectID = "n2"
			case "unrelated_root":
				reader.graph.Roots = append(reader.graph.Roots, RuntimeEnhancementRoot{Name: "other-leaf", ObjectID: "n2"})
			}
			reader.graph = cloneEnhancementReviewCapture(reader.graph)
			_, outcome := enhancementRuntimeTestConfirm(t, svc, q, now, 860100)
			request := enhancementRuntimeTestRequest(t, svc, q, outcome.EnhancementGrant.RecordID)
			old, err := svc.prepareRuntimeEnhancementBinding(context.Background(), request, func() time.Time { return now.Add(2 * time.Millisecond) })
			if err != nil || !validConfigurationRevision(old.Roots[0].ReachableIdentitySHA256) {
				t.Fatal("committed graph did not retain bounded reachable UUID identity", err, old)
			}
			original := reader.graph.Objects[2].RuntimeIdentity
			reader.fresh = cloneEnhancementReviewCapture(reader.graph)
			reader.fresh.CaptureID = strings.Repeat("3", 32)
			reader.fresh.IssuedAtUnixMS = now.Add(31 * time.Second).UnixMilli()
			reader.fresh.ValidUntilUnixMS = now.Add(61 * time.Second).UnixMilli()
			// Deliberately keep the same root UUID and semantic/member hashes.
			// A silent replacement child must still invalidate related custody.
			reader.fresh.Objects[2].RuntimeIdentity = "rn1:" + strings.Repeat("d", 32)
			reader.readError = ErrRuntimeCatalogSource
			next, err := svc.prepareRuntimeEnhancementBinding(context.Background(), request, func() time.Time { return now.Add(31 * time.Second) })
			if edge == "unrelated_root" {
				if err != nil || next.Roots[0].ReachableIdentitySHA256 != old.Roots[0].ReachableIdentitySHA256 || len(svc.stateStore().enhancementGrantCommitted) != 1 {
					t.Fatal("unrelated same-publication UUID changed a scope-local identity", err)
				}
				return
			}
			if err == nil || len(svc.stateStore().enhancementGrantCommitted) != 0 {
				t.Fatal("same-root/hash related descendant replacement retained provenance", err)
			}
			reader.graph.Objects[2].RuntimeIdentity = original
			if _, err := svc.prepareRuntimeEnhancementBinding(context.Background(), request, func() time.Time { return now.Add(32 * time.Second) }); err == nil {
				t.Fatal("related descendant UUID A-to-B-to-A rebuilt consumed anchor")
			}
		})
	}
}

func TestEnhancementRuntimeBindingCancellationDuringIdentityTraversalKeepsAnchor(t *testing.T) {
	svc, q, _, now := enhancementRuntimeTestFixture(t, nil)
	_, outcome := enhancementRuntimeTestConfirm(t, svc, q, now, 860110)
	request := enhancementRuntimeTestRequest(t, svc, q, outcome.EnhancementGrant.RecordID)
	base, cancel := context.WithCancel(context.Background())
	defer cancel()
	ctx := &enhancementTraversalCancelContext{Context: base, cancel: cancel}
	clockCalls := 0
	_, err := svc.prepareRuntimeEnhancementBinding(ctx, request, func() time.Time {
		clockCalls++
		if clockCalls == 2 {
			ctx.armed = true // Metadata has returned; cancellation occurs in DFS.
		}
		return now.Add(2 * time.Millisecond)
	})
	if !errors.Is(err, context.Canceled) || ctx.checks < 4 || len(svc.stateStore().enhancementGrantCommitted) != 1 {
		t.Fatal("caller cancellation during identity traversal consumed same-source provenance", err, ctx.checks)
	}
	if _, err := svc.prepareRuntimeEnhancementBinding(context.Background(), request, func() time.Time { return now.Add(3 * time.Millisecond) }); err != nil {
		t.Fatal("cancelled traversal prevented a fresh same-source preparation", err)
	}
}

func enhancementRuntimeTestRequest(t *testing.T, svc *Service, q EnhancementGroupGrantReviewRequest, id string) RuntimeEnhancementBindingRequest {
	t.Helper()
	config := runtimeConfigForMutationTest(t, svc, q.ProfileID)
	return RuntimeEnhancementBindingRequest{ProfileID: q.ProfileID, RecordID: id, ExpectedStateVersion: config.StateVersion,
		ExpectedConfigurationRevision: config.ConfigurationRevision, CatalogIdentitySHA256: q.CatalogIdentitySHA256}
}

func TestEnhancementRuntimeBindingOnlyCommittedAnchorPreparesMetadata(t *testing.T) {
	svc, q, reader, now := enhancementRuntimeTestFixture(t, nil)
	review, err := svc.previewEnhancementGroupGrant(context.Background(), q, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	store := svc.stateStore()
	if len(store.enhancementGrantCommitted) != 0 {
		t.Fatal("preview created committed provenance")
	}
	request := enhancementRuntimeTestRequest(t, svc, q, "egr1:"+strings.Repeat("1", 32))
	priorChecks := reader.exactChecks
	if _, err := svc.prepareRuntimeEnhancementBinding(context.Background(), request, func() time.Time { return now }); err == nil || reader.exactChecks != priorChecks {
		t.Fatal("reference or preview alone acquired current binding")
	}
	command := mutationRequestForTest(t, now, 860001, CoreMutationConfirmEnhancementGrant,
		confirmEnhancementGrantMutationPayload{ProfileID: q.ProfileID, ReviewID: review.ReviewID, ReviewSHA256: review.ReviewSHA256,
			ExpectedCollectionRevision: review.CollectionRevision, ExpectedSlotRevision: review.SlotRevision})
	outcome, err := svc.executeCoreMutationAt(context.Background(), command, now.Add(time.Millisecond))
	if err != nil || outcome.State != MutationStateCommitted || len(store.enhancementGrantCommitted) != 1 || len(store.enhancementGrantPreviews) != 0 {
		t.Fatal("complete terminal commit did not privately retain compact provenance", err, outcome)
	}
	request = enhancementRuntimeTestRequest(t, svc, q, outcome.EnhancementGrant.RecordID)
	before := cloneStateFile(store.state)
	priorChecks = reader.exactChecks
	binding, err := svc.prepareRuntimeEnhancementBinding(context.Background(), request, func() time.Time { return now.Add(2 * time.Millisecond) })
	if err != nil || binding.ValidUntilUnixMS != reader.graph.ValidUntilUnixMS || binding.IssuedAtUnixMS != reader.graph.IssuedAtUnixMS ||
		binding.Scope.Kind != "group" || len(binding.Roots) != 1 || binding.Roots[0].RuntimeIdentity != reader.graph.Objects[0].RuntimeIdentity ||
		binding.RecordID != outcome.EnhancementGrant.RecordID || binding.RecordSHA256 != outcome.EnhancementGrant.RecordSHA256 || reader.exactChecks != priorChecks+1 {
		t.Fatal("binding changed provenance or renewed native deadline", err, binding)
	}
	if !reflect.DeepEqual(before, store.state) || len(store.runtimeCatalogIssued) != 0 || len(store.runtimeTargetIssued) != 0 {
		t.Fatal("metadata preparation changed desired state or issued routing authority")
	}
	binding.Roots[0].RuntimeIdentity = "caller mutation"
	*binding.Permissions.WithinOriginalGroup = false
	binding.Scope.Group.Name = "caller mutation"
	reader.graph.Objects[0].Providers[0].Version++
	a := store.enhancementGrantCommitted[request.RecordID]
	if a.Roots[0].RuntimeIdentity != "rn1:"+strings.Repeat("a", 32) || !*store.state.EnhancementGrants.Slots[0].Record.Permissions.WithinOriginalGroup {
		t.Fatal("returned or reader-owned buffers mutated committed anchor or desired choices")
	}
}

func TestEnhancementRuntimeBindingRefreshesExpiredWindowWithoutRenewingOldMetadata(t *testing.T) {
	svc, q, reader, now := enhancementRuntimeTestFixture(t, nil)
	_, outcome := enhancementRuntimeTestConfirm(t, svc, q, now, 860002)
	request := enhancementRuntimeTestRequest(t, svc, q, outcome.EnhancementGrant.RecordID)
	old, err := svc.prepareRuntimeEnhancementBinding(context.Background(), request, func() time.Time { return now.Add(2 * time.Millisecond) })
	if err != nil {
		t.Fatal(err)
	}
	reader.readError = ErrRuntimeCatalogSource
	reader.fresh = cloneEnhancementReviewCapture(reader.graph)
	reader.fresh.CaptureID = strings.Repeat("3", 32)
	reader.fresh.IssuedAtUnixMS = now.Add(31 * time.Second).UnixMilli()
	reader.fresh.ValidUntilUnixMS = now.Add(61 * time.Second).UnixMilli()
	next, err := svc.prepareRuntimeEnhancementBinding(context.Background(), request, func() time.Time { return now.Add(31 * time.Second) })
	if err != nil || reader.refreshes != 1 || next.CaptureID == old.CaptureID || next.ValidUntilUnixMS != reader.fresh.ValidUntilUnixMS ||
		old.ValidUntilUnixMS != now.Add(29*time.Second).UnixMilli() || len(svc.stateStore().enhancementGrantCommitted) != 1 ||
		next.RecordID != old.RecordID || next.SlotRevision != old.SlotRevision {
		t.Fatal("fresh metadata renewed old window or changed consent", err, old, next)
	}
	if reader.ValidateRuntimeEnhancementCaptureBinding(context.Background(), RuntimeEnhancementCapture{CaptureID: old.CaptureID}) == nil {
		t.Fatal("new native window revived an old exact capture reference")
	}
}

func TestEnhancementRuntimeBindingNativeAndDesiredABAConsumesAnchor(t *testing.T) {
	for _, reason := range []string{"native_source", "owner", "uuid", "semantic", "member_set", "configuration_aba", "slot_revision", "record_identity", "lineage", "clock_rollback"} {
		t.Run(reason, func(t *testing.T) {
			svc, q, reader, now := enhancementRuntimeTestFixture(t, nil)
			_, outcome := enhancementRuntimeTestConfirm(t, svc, q, now, 860010)
			request := enhancementRuntimeTestRequest(t, svc, q, outcome.EnhancementGrant.RecordID)
			store := svc.stateStore()
			prior := cloneStateFile(store.state)
			priorVersion := store.versionLocked()
			priorAccepted := *store.runtimeCatalogAccepted
			oldPublication := store.runtimeCatalogAccepted.Publication
			oldGraph := cloneEnhancementReviewCapture(reader.graph)
			at := now.Add(2 * time.Millisecond)
			switch reason {
			case "native_source":
				reader.valid = false
			case "owner":
				store.runtimeCatalogAccepted.Publication.OwnerEpoch = "different-owner"
			case "uuid":
				reader.graph.Objects[0].RuntimeIdentity = "rn1:" + strings.Repeat("e", 32)
			case "semantic":
				reader.graph.Objects[0].SemanticSHA256 = "sha256:" + strings.Repeat("e", 64)
			case "member_set":
				reader.graph.Objects[0].MemberSetSHA256 = "sha256:" + strings.Repeat("e", 64)
			case "configuration_aba":
				original := store.state.Profiles[q.ProfileID].Profile.SourceName
				for _, name := range []string{"changed.yaml", original} {
					if err := store.mutateAndSaveLocked(func() {
						p := store.state.Profiles[q.ProfileID]
						p.Profile.SourceName = name
						store.state.Profiles[q.ProfileID] = p
					}); err != nil {
						t.Fatal(err)
					}
				}
				request.ExpectedStateVersion = store.versionLocked()
			case "slot_revision":
				store.state.EnhancementGrants.Slots[0].Revision++
			case "record_identity":
				store.state.EnhancementGrants.Slots[0].Record.IdentitySHA256 = "sha256:" + strings.Repeat("e", 64)
			case "lineage":
				store.version.Lineage = "different-lineage"
			case "clock_rollback":
				at = now
			}
			if _, err := svc.prepareRuntimeEnhancementBinding(context.Background(), request, func() time.Time { return at }); err == nil || len(store.enhancementGrantCommitted) != 0 {
				t.Fatal("changed source/desired fence retained committed provenance", err)
			}
			// Simulate equal values returning. The process-local consumed anchor
			// must not be reconstructed from hashes, desired state or a replay.
			store.state = prior
			store.version = priorVersion
			priorAccepted.Publication = oldPublication
			store.runtimeCatalogAccepted = &priorAccepted
			reader.valid, reader.graph = true, oldGraph
			request.ExpectedStateVersion = store.versionLocked()
			if _, err := svc.prepareRuntimeEnhancementBinding(context.Background(), request, func() time.Time { return now.Add(3 * time.Millisecond) }); err == nil {
				t.Fatal("source or clock ABA recreated consumed anchor")
			}
		})
	}
}
