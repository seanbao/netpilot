package appservice

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

// Unit tests exercise the trusted in-process boundary, not actual native
// adapters, Android, execution admission or granted-route effects.
type enhancementReviewTestReader struct {
	*runtimeCatalogTestReader
	graph                                       RuntimeEnhancementCapture
	graphValid                                  bool
	graphReads, graphValidations, graphChangeAt int
	onRead                                      func()
}

type enhancementPrivateReviewTestReader struct {
	*enhancementRuntimeTestReader
	private      RuntimeCatalogReader
	factoryError error
	factories    int
}

func (r *enhancementPrivateReviewTestReader) NewRuntimeEnhancementReviewReader(ctx context.Context, catalogID string, publication RuntimeCatalogPublication) (RuntimeCatalogReader, error) {
	r.factories++
	if err := r.ValidateRuntimeRouteCatalog(ctx, catalogID, publication); err != nil {
		return nil, err
	}
	if r.factoryError != nil {
		return nil, r.factoryError
	}
	return r.private, nil
}

func TestEnhancementGrantNewPreviewOwnsFreshPrivateCaptureWithoutRenewingExecution(t *testing.T) {
	svc, q, execution, now := enhancementRuntimeTestFixture(t, nil)
	old, err := svc.previewEnhancementGroupGrant(t.Context(), q, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	store := svc.stateStore()
	oldLease := store.enhancementGrantPreviews[old.ReviewID]
	before, version := cloneStateFile(store.state), store.versionLocked()
	executionCapture := cloneEnhancementReviewCapture(execution.graph)
	executionReads := execution.graphReads
	// The choices/execution child is still valid, but has only two seconds left.
	// A new native issuance belongs to this explicit preview, not that child.
	previewAt := now.Add(27 * time.Second)
	private := &enhancementRuntimeTestReader{enhancementReviewTestReader: &enhancementReviewTestReader{
		runtimeCatalogTestReader: execution.runtimeCatalogTestReader,
		graph:                    cloneEnhancementReviewCapture(execution.graph), graphValid: true}}
	private.graph.CaptureID = strings.Repeat("4", 32)
	private.graph.IssuedAtUnixMS = previewAt.Add(time.Millisecond).UnixMilli()
	private.graph.ValidUntilUnixMS = private.graph.IssuedAtUnixMS + 30_000
	factory := &enhancementPrivateReviewTestReader{enhancementRuntimeTestReader: execution, private: private}
	store.runtimeCatalogAccepted.Reader = factory
	clockCalls := 0
	fresh, err := svc.previewEnhancementGroupGrant(t.Context(), q, func() time.Time {
		clockCalls++
		if clockCalls == 1 {
			return previewAt
		}
		return previewAt.Add(2 * time.Millisecond)
	})
	if err != nil {
		t.Fatal(err)
	}
	lease := store.enhancementGrantPreviews[fresh.ReviewID]
	if fresh.ValidUntilUnixMS != private.graph.ValidUntilUnixMS || fresh.ValidUntilUnixMS-previewAt.UnixMilli() != 30_001 ||
		lease.Reader != private || factory.factories != 1 || private.graphReads != 1 ||
		execution.graphReads != executionReads || !reflect.DeepEqual(execution.graph, executionCapture) ||
		old.ValidUntilUnixMS != oldLease.Review.ValidUntilUnixMS || !reflect.DeepEqual(oldLease.Capture, executionCapture) ||
		!reflect.DeepEqual(before, store.state) || version != store.versionLocked() {
		t.Fatal("new review reused/renewed execution metadata, changed old consent, or lost its own native deadline")
	}
	if err := validateEnhancementGrantReviewLeaseLocked(t.Context(), store, oldLease, previewAt.Add(3*time.Millisecond)); err != nil {
		t.Fatal("another explicit preview invalidated a still-current independently retained review", err)
	}
	if err := validateEnhancementGrantReviewLeaseLocked(t.Context(), store, oldLease, time.UnixMilli(old.ValidUntilUnixMS)); err == nil {
		t.Fatal("old review was extended by the new private capture")
	}
	if err := validateEnhancementGrantReviewLeaseLocked(t.Context(), store, oldLease, previewAt.Add(3*time.Millisecond)); err == nil {
		t.Fatal("expired old review revived after clock rollback")
	}
	// Confirmation validates the private reader. The committed anchor then uses
	// the original execution reader independently, without promoting its graph.
	confirmedAt := time.UnixMilli(old.ValidUntilUnixMS).Add(time.Millisecond)
	command := mutationRequestForTest(t, confirmedAt, 850080, CoreMutationConfirmEnhancementGrant,
		confirmEnhancementGrantMutationPayload{ProfileID: q.ProfileID, ReviewID: fresh.ReviewID, ReviewSHA256: fresh.ReviewSHA256,
			ExpectedCollectionRevision: fresh.CollectionRevision, ExpectedSlotRevision: fresh.SlotRevision})
	outcome, err := svc.executeCoreMutationAt(t.Context(), command, confirmedAt.Add(time.Millisecond))
	if err != nil || outcome == nil || outcome.State != MutationStateCommitted || outcome.EnhancementGrant == nil || factory.factories != 1 {
		t.Fatal("confirmation reacquired a review or lost its exact private source", outcome, err)
	}
	execution.readError = ErrRuntimeCatalogSource
	execution.fresh = cloneEnhancementReviewCapture(execution.graph)
	execution.fresh.CaptureID = strings.Repeat("5", 32)
	execution.fresh.IssuedAtUnixMS = confirmedAt.Add(2 * time.Millisecond).UnixMilli()
	execution.fresh.ValidUntilUnixMS = execution.fresh.IssuedAtUnixMS + 30_000
	config := runtimeConfigForMutationTest(t, svc, q.ProfileID)
	privateReads := private.graphReads
	binding, err := svc.prepareRuntimeEnhancementBinding(t.Context(), RuntimeEnhancementBindingRequest{
		ProfileID: q.ProfileID, RecordID: outcome.EnhancementGrant.RecordID, ExpectedStateVersion: config.StateVersion,
		ExpectedConfigurationRevision: config.ConfigurationRevision, CatalogIdentitySHA256: q.CatalogIdentitySHA256},
		func() time.Time { return confirmedAt.Add(3 * time.Millisecond) })
	if err != nil || binding.CaptureID != execution.fresh.CaptureID || binding.CaptureID == private.graph.CaptureID ||
		execution.refreshes != 1 || private.graphReads != privateReads || private.refreshes != 0 || factory.factories != 1 {
		t.Fatal("committed binding promoted/reused the private review instead of the execution reader", binding, err)
	}
}

func TestEnhancementGrantPrivateReviewFailureAndCapacityNeverFallBack(t *testing.T) {
	for _, reason := range []string{"factory_error", "nil_reader", "private_read_failure", "capacity"} {
		t.Run(reason, func(t *testing.T) {
			svc, q, execution, now := enhancementRuntimeTestFixture(t, nil)
			store := svc.stateStore()
			if reason == "capacity" {
				for i := 0; i < enhancementGrantReviewLimit; i++ {
					if _, err := svc.previewEnhancementGroupGrant(t.Context(), q, func() time.Time { return now }); err != nil {
						t.Fatal(err)
					}
				}
			}
			private := &enhancementRuntimeTestReader{enhancementReviewTestReader: &enhancementReviewTestReader{
				runtimeCatalogTestReader: execution.runtimeCatalogTestReader,
				graph:                    cloneEnhancementReviewCapture(execution.graph), graphValid: reason != "private_read_failure"}}
			factory := &enhancementPrivateReviewTestReader{enhancementRuntimeTestReader: execution, private: private}
			if reason == "factory_error" {
				factory.factoryError = ErrRuntimeCatalogSource
			} else if reason == "nil_reader" {
				factory.private = nil
			}
			store.runtimeCatalogAccepted.Reader = factory
			before, version, reads := cloneStateFile(store.state), store.versionLocked(), execution.graphReads
			if _, err := svc.previewEnhancementGroupGrant(t.Context(), q, func() time.Time { return now.Add(time.Millisecond) }); err == nil {
				t.Fatal("failed private acquisition fell back to the execution capture")
			}
			wantFactories, wantReviews := 1, 0
			if reason == "capacity" {
				wantFactories, wantReviews = 0, enhancementGrantReviewLimit
			}
			if factory.factories != wantFactories || execution.graphReads != reads || execution.refreshes != 0 || private.refreshes != 0 ||
				len(store.enhancementGrantPreviews) != wantReviews || !reflect.DeepEqual(before, store.state) || version != store.versionLocked() {
				t.Fatal("failed/full review acquisition read execution, evicted consent, or changed durable state")
			}
		})
	}
}

func TestEnhancementGrantReadOmitsOnlyRecordlessTerminalTombstonesWithoutLosingCAS(t *testing.T) {
	svc, id, _ := enhancementFixtureService(t, false)
	record := seedEnhancementStorageFixture(t, svc, id)
	store := svc.stateStore()
	scope := enhancementGrantScopeSHA256(record.Scope)
	oldCollection := enhancementGrantCollectionRevision(store.state.EnhancementGrants, store.version.Lineage)
	oldSlot := enhancementGrantSlotRevision(store.state.EnhancementGrants, store.version.Lineage, id, scope)
	store.mu.Lock()
	err := store.mutateAndSaveLocked(func() {
		v := store.state.EnhancementGrants
		v.Epoch++
		v.ClockUnixMS++
		v.Slots[0].Record = nil
		v.Slots[0].State = model.EnhancementGrantExpired
		v.Slots[0].Revision = v.Epoch
		v.Slots[0].ChangedAtUnixMS = v.ClockUnixMS
		v.Slots[0].Reason = "retained_terminal_tombstone"
	})
	store.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	before, version := cloneEnhancementGrants(store.state.EnhancementGrants), store.versionLocked()
	read, err := svc.ReadEnhancementGrants(context.Background(), id)
	if err != nil || len(read.Slots) != 0 || len(read.SlotRevisions) != 0 ||
		read.CollectionRevision != enhancementGrantCollectionRevision(before, store.version.Lineage) || read.CollectionRevision == oldCollection ||
		!reflect.DeepEqual(before, store.state.EnhancementGrants) || store.versionLocked() != version {
		t.Fatalf("management projection lost a tombstone/CAS fence or mutated storage: %v", err)
	}
	stale := revokeEnhancementGrantMutationPayload{ProfileID: id, RecordID: record.ID,
		ExpectedRecordRevision: record.Revision, ExpectedRecordSHA256: record.IdentitySHA256,
		ExpectedCollectionRevision: oldCollection, ExpectedSlotRevision: oldSlot}
	now := time.Now().Add(time.Second)
	result := executeMutationForTest(t, svc, mutationRequestForTest(t, now, 51700, CoreMutationRevokeEnhancementGrant, stale), now)
	if result.State != MutationStateRejectedTerminal || !reflect.DeepEqual(before, store.state.EnhancementGrants) {
		t.Fatal("hiding a terminal management row allowed a stale write or removed its durable fence")
	}
}

func (r *enhancementReviewTestReader) ReadRuntimeEnhancementCapture(_ context.Context, catalogID string, pub RuntimeCatalogPublication) (RuntimeEnhancementCapture, error) {
	r.graphReads++
	if r.onRead != nil {
		r.onRead()
	}
	if !r.graphValid || catalogID != r.graph.CatalogCaptureID || pub != r.graph.Publication {
		return RuntimeEnhancementCapture{}, ErrRuntimeCatalogSource
	}
	return r.graph, nil
}
func (r *enhancementReviewTestReader) ValidateRuntimeEnhancementCapture(_ context.Context, id, catalogID string, pub RuntimeCatalogPublication) error {
	r.graphValidations++
	if !r.graphValid || r.graphChangeAt == r.graphValidations || id != r.graph.CaptureID || catalogID != r.graph.CatalogCaptureID || pub != r.graph.Publication {
		return ErrRuntimeCatalogSource
	}
	return nil
}

func enhancementReviewTestFixture(t *testing.T, store *stateStore) (*Service, EnhancementGroupGrantReviewRequest, *enhancementReviewTestReader, time.Time) {
	t.Helper()
	svc, req, reader, _ := runtimeCatalogTestFixtureWithStore(t, store)
	now := time.Now()
	h := "sha256:" + strings.Repeat("a", 64)
	r := &enhancementReviewTestReader{runtimeCatalogTestReader: reader, graphValid: true,
		graph: RuntimeEnhancementCapture{SchemaVersion: 1, CaptureID: strings.Repeat("2", 32), CatalogCaptureID: reader.capture.CaptureID,
			Publication: reader.capture.Publication, IssuedAtUnixMS: now.Add(-time.Second).UnixMilli(), ValidUntilUnixMS: now.Add(29 * time.Second).UnixMilli(),
			ObjectCount: 2, Complete: true, SemanticSHA256: h,
			Roots: []RuntimeEnhancementRoot{{Name: "AUTO", ObjectID: "n0"}},
			Objects: []RuntimeEnhancementObject{{ObjectID: "n0", Name: "AUTO", Kind: "Selector", IsGroup: true, Complete: true,
				SemanticSHA256: h, MemberSetSHA256: h, SelectionMode: "selector", RawSelected: "DIRECT", EffectiveMembers: []string{"n1"},
				Providers: []RuntimeEnhancementProvider{{Name: "fixture-provider", Version: 1, AuthorityTracked: true}}},
				{ObjectID: "n1", Name: "DIRECT", Kind: "Direct", Complete: true, Direction: "direct", SemanticSHA256: h}}}}
	svc.stateStore().runtimeCatalogAccepted.Reader = r
	yes, no := true, false
	config := runtimeConfigForMutationTest(t, svc, req.ProfileID)
	return svc, EnhancementGroupGrantReviewRequest{ProfileID: req.ProfileID, ExpectedStateVersion: config.StateVersion,
		ExpectedConfigurationRevision: config.ConfigurationRevision, CatalogIdentitySHA256: req.CatalogIdentitySHA256,
		GroupName: "AUTO", Permissions: EnhancementGrantPermissionIntent{WithinOriginalGroup: &yes, OtherGroupNames: []string{},
			DirectToProxy: &no, ProxyToDirect: &no, ActiveProbe: &no, Hedge: &no}}, r, now
}

func TestEnhancementGrantReviewActualPrivateBindingAndNoConsent(t *testing.T) {
	svc, req, reader, now := enhancementReviewTestFixture(t, nil)
	store := svc.stateStore()
	before, version := cloneStateFile(store.state), store.versionLocked()
	review, err := svc.previewEnhancementGroupGrant(context.Background(), req, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	if review.Scope.Kind != "group" || review.Scope.Group.Name != "AUTO" || review.Scope.Group.SemanticSHA256 != reader.graph.Objects[0].SemanticSHA256 ||
		review.OriginalGroup.RawSelected != "DIRECT" || review.ValidUntilUnixMS > reader.graph.ValidUntilUnixMS ||
		*review.Permissions.DirectToProxy || *review.Permissions.ProxyToDirect || *review.Permissions.ActiveProbe || *review.Permissions.Hedge ||
		len(review.Permissions.OtherGroups) != 0 || reader.graphReads != 1 || reader.graphValidations == 0 {
		t.Fatal("review inferred permissions, changed native binding, or renewed issuance")
	}
	if !reflect.DeepEqual(before, store.state) || store.versionLocked() != version || len(store.state.EnhancementGrants.Slots) != 0 {
		t.Fatal("reading native metadata created consent or a Core mutation")
	}
	lease := store.enhancementGrantPreviews[review.ReviewID]
	*review.Permissions.WithinOriginalGroup = false
	review.Scope.Group.Name = "caller mutation"
	reader.graph.Objects[0].EffectiveMembers[0] = "reader buffer mutation"
	reader.graph.Objects[0].Providers[0].Version++
	if !*lease.Permissions.WithinOriginalGroup || lease.Scope.Group.Name != "AUTO" || lease.Capture.Objects[0].EffectiveMembers[0] != "n1" || lease.Capture.Objects[0].Providers[0].Version != 1 {
		t.Fatal("caller or reader buffer mutated private review")
	}
}

func TestEnhancementGrantReviewFirstNativeIssuanceOccursAfterRequestStart(t *testing.T) {
	svc, q, reader, now := enhancementReviewTestFixture(t, nil)
	reader.onRead = func() {
		reader.graph.IssuedAtUnixMS = now.Add(time.Millisecond).UnixMilli()
		reader.graph.ValidUntilUnixMS = now.Add(30*time.Second + time.Millisecond).UnixMilli()
	}
	calls := 0
	review, err := svc.previewEnhancementGroupGrant(context.Background(), q, func() time.Time {
		calls++
		if calls == 1 {
			return now
		}
		return now.Add(2 * time.Millisecond)
	})
	if err != nil {
		t.Fatalf("fresh native issuance rejected by pre-read clock: %v", err)
	}
	if review.ValidUntilUnixMS != reader.graph.ValidUntilUnixMS {
		t.Fatal("post-read clock renewed native deadline")
	}
}

func TestEnhancementGrantReviewRejectsImplicitAndUnsupportedChoices(t *testing.T) {
	for name, alter := range map[string]func(*EnhancementGroupGrantReviewRequest, *enhancementReviewTestReader){
		"missing_within": func(q *EnhancementGroupGrantReviewRequest, _ *enhancementReviewTestReader) {
			q.Permissions.WithinOriginalGroup = nil
		},
		"missing_cross_list": func(q *EnhancementGroupGrantReviewRequest, _ *enhancementReviewTestReader) {
			q.Permissions.OtherGroupNames = nil
		},
		"missing_direction": func(q *EnhancementGroupGrantReviewRequest, _ *enhancementReviewTestReader) {
			q.Permissions.ProxyToDirect = nil
		},
		"same_cross_group": func(q *EnhancementGroupGrantReviewRequest, _ *enhancementReviewTestReader) {
			q.Permissions.OtherGroupNames = []string{"AUTO"}
		},
		"duplicate_cross_group": func(q *EnhancementGroupGrantReviewRequest, _ *enhancementReviewTestReader) {
			q.Permissions.OtherGroupNames = []string{"OTHER", "OTHER"}
		},
		"unknown_group": func(q *EnhancementGroupGrantReviewRequest, _ *enhancementReviewTestReader) { q.GroupName = "GLOBAL" },
		"not_native_group": func(_ *EnhancementGroupGrantReviewRequest, r *enhancementReviewTestReader) {
			r.graph.Objects[0].IsGroup = false
		},
		"unsupported_kind": func(_ *EnhancementGroupGrantReviewRequest, r *enhancementReviewTestReader) {
			r.graph.Objects[0].Kind = "Relay"
		},
		"partial": func(_ *EnhancementGroupGrantReviewRequest, r *enhancementReviewTestReader) { r.graph.Complete = false },
		"no_native_issued": func(_ *EnhancementGroupGrantReviewRequest, r *enhancementReviewTestReader) {
			r.graph.IssuedAtUnixMS = 0
		},
		"extended_lifetime": func(_ *EnhancementGroupGrantReviewRequest, r *enhancementReviewTestReader) {
			r.graph.ValidUntilUnixMS = r.graph.IssuedAtUnixMS + 30_001
		},
		"stale_config": func(q *EnhancementGroupGrantReviewRequest, _ *enhancementReviewTestReader) {
			q.ExpectedConfigurationRevision = "sha256:" + strings.Repeat("e", 64)
		},
		"stale_state": func(q *EnhancementGroupGrantReviewRequest, _ *enhancementReviewTestReader) {
			q.ExpectedStateVersion.Generation++
		},
	} {
		t.Run(name, func(t *testing.T) {
			svc, q, r, now := enhancementReviewTestFixture(t, nil)
			alter(&q, r)
			if _, err := svc.previewEnhancementGroupGrant(context.Background(), q, func() time.Time { return now }); err == nil {
				t.Fatal("unsupported/implicit request admitted")
			}
			if len(svc.stateStore().state.EnhancementGrants.Slots) != 0 || len(svc.stateStore().enhancementGrantPreviews) != 0 {
				t.Fatal("rejection granted or retained review")
			}
		})
	}
}

func TestEnhancementGrantReviewSourceRetirementAndClockABA(t *testing.T) {
	for _, reason := range []string{"clock_rollback", "deadline", "native_source", "catalog_source", "owner", "lineage", "collection"} {
		t.Run(reason, func(t *testing.T) {
			svc, q, r, now := enhancementReviewTestFixture(t, nil)
			review, err := svc.previewEnhancementGroupGrant(context.Background(), q, func() time.Time { return now })
			if err != nil {
				t.Fatal(err)
			}
			store := svc.stateStore()
			lease := store.enhancementGrantPreviews[review.ReviewID]
			later := now.Add(time.Millisecond)
			switch reason {
			case "clock_rollback":
				later = now.Add(-time.Millisecond)
			case "deadline":
				later = time.UnixMilli(review.ValidUntilUnixMS)
			case "native_source":
				r.graphValid = false
			case "catalog_source":
				r.valid = false
			case "owner":
				store.runtimeCatalogAccepted.Publication.OwnerEpoch = "different-owner"
			case "lineage":
				store.version.Lineage = "different-lineage"
			case "collection":
				store.state.EnhancementGrants.Epoch++
			}
			if err := validateEnhancementGrantReviewLeaseLocked(context.Background(), store, lease, later); err == nil {
				t.Fatal("stale review survived")
			}
			if _, ok := store.enhancementGrantPreviews[review.ReviewID]; ok {
				t.Fatal("failed validation retained capability")
			}
			r.graphValid, r.valid = true, true
			store.version.Lineage = lease.SourceVersion.Lineage
			store.runtimeCatalogAccepted.Publication = lease.Capture.Publication
			if err := validateEnhancementGrantReviewLeaseLocked(context.Background(), store, lease, now.Add(time.Millisecond)); err == nil {
				t.Fatal("clock/source ABA revived consumed review")
			}
		})
	}
}

func TestEnhancementGrantReviewBoundedAndNativeDeadlineNotRenewed(t *testing.T) {
	svc, q, r, now := enhancementReviewTestFixture(t, nil)
	for i := 0; i < enhancementGrantReviewLimit; i++ {
		review, err := svc.previewEnhancementGroupGrant(context.Background(), q, func() time.Time { return now.Add(time.Duration(i) * time.Millisecond) })
		if err != nil {
			t.Fatal(err)
		}
		if review.ValidUntilUnixMS != r.graph.ValidUntilUnixMS {
			t.Fatal("reading cached capture renewed native lifetime")
		}
	}
	if _, err := svc.previewEnhancementGroupGrant(context.Background(), q, func() time.Time { return now.Add(10 * time.Millisecond) }); err == nil {
		t.Fatal("unbounded reviews retained")
	}
	if len(svc.stateStore().enhancementGrantPreviews) != enhancementGrantReviewLimit {
		t.Fatal("failed capacity read evicted existing review")
	}
	if _, err := svc.previewEnhancementGroupGrant(context.Background(), q, func() time.Time { return now.Add(31 * time.Second) }); err == nil {
		t.Fatal("expired native capture was given a fresh local lease")
	}
	if len(svc.stateStore().enhancementGrantPreviews) != 0 {
		t.Fatal("expired reviews were not boundedly retired")
	}
}

func TestEnhancementGrantReviewConfirmedDesiredOnlyAndFreshConsentAfterRevoke(t *testing.T) {
	svc, q, _, now := enhancementReviewTestFixture(t, nil)
	review, err := svc.previewEnhancementGroupGrant(context.Background(), q, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	payload := confirmEnhancementGrantMutationPayload{ProfileID: q.ProfileID, ReviewID: review.ReviewID, ReviewSHA256: review.ReviewSHA256,
		ExpectedCollectionRevision: review.CollectionRevision, ExpectedSlotRevision: review.SlotRevision}
	command := mutationRequestForTest(t, now, 850001, CoreMutationConfirmEnhancementGrant, payload)
	outcome, err := svc.executeCoreMutationAt(context.Background(), command, now.Add(time.Millisecond))
	if err != nil || outcome == nil || outcome.State != MutationStateCommitted || outcome.EnhancementGrant == nil {
		t.Fatalf("confirm: %v %+v", err, outcome)
	}
	store := svc.stateStore()
	if len(store.state.EnhancementGrants.Slots) != 1 || len(store.enhancementGrantPreviews) != 0 {
		t.Fatal("confirmation did not commit once and consume review")
	}
	first := cloneEnhancementGrantRecord(*store.state.EnhancementGrants.Slots[0].Record)
	if first.Origin != "explicit_review_confirm" || first.Scope.Group.Name != "AUTO" || *first.Permissions.ProxyToDirect || *first.Permissions.ActiveProbe || first.CreatedAtUnixMS != now.Add(time.Millisecond).UnixMilli() {
		t.Fatal("desired confirmation changed reviewed permission")
	}
	config := runtimeConfigForMutationTest(t, svc, q.ProfileID)
	if len(config.DecisionCache) != 0 || len(store.runtimeCatalogIssued) != 0 {
		t.Fatal("desired confirmation fabricated executable decision")
	}
	replay, err := svc.executeCoreMutationAt(context.Background(), command, now.Add(2*time.Millisecond))
	if err != nil || !replay.Replayed || replay.EnhancementGrant.RecordID != first.ID || len(store.state.EnhancementGrants.Slots) != 1 {
		t.Fatal("journal replay reacquired native authorization or duplicated consent")
	}
	revoke := mutationRequestForTest(t, now, 850002, CoreMutationRevokeEnhancementGrant,
		revokeEnhancementGrantMutationPayload{ProfileID: q.ProfileID, RecordID: first.ID, ExpectedRecordRevision: first.Revision, ExpectedRecordSHA256: first.IdentitySHA256,
			ExpectedCollectionRevision: enhancementGrantCollectionRevision(store.state.EnhancementGrants, store.version.Lineage), ExpectedSlotRevision: outcome.EnhancementGrant.SlotRevision})
	ended, err := svc.executeCoreMutationAt(context.Background(), revoke, now.Add(3*time.Millisecond))
	if err != nil || ended.State != MutationStateCommitted || store.state.EnhancementGrants.Slots[0].State != model.EnhancementGrantRevoked {
		t.Fatalf("revoke: %v %+v", err, ended)
	}
	q.ExpectedStateVersion = store.versionLocked()
	secondReview, err := svc.previewEnhancementGroupGrant(context.Background(), q, func() time.Time { return now.Add(4 * time.Millisecond) })
	if err != nil {
		t.Fatal(err)
	}
	if secondReview.ReplacesRecordID != first.ID || secondReview.ReplacesState != model.EnhancementGrantRevoked {
		t.Fatal("new review hid previous consent state")
	}
	second := mutationRequestForTest(t, now, 850003, CoreMutationConfirmEnhancementGrant,
		confirmEnhancementGrantMutationPayload{ProfileID: q.ProfileID, ReviewID: secondReview.ReviewID, ReviewSHA256: secondReview.ReviewSHA256,
			ExpectedCollectionRevision: secondReview.CollectionRevision, ExpectedSlotRevision: secondReview.SlotRevision})
	newOutcome, err := svc.executeCoreMutationAt(context.Background(), second, now.Add(5*time.Millisecond))
	if err != nil || newOutcome.State != MutationStateCommitted || newOutcome.EnhancementGrant.RecordID == first.ID || newOutcome.EnhancementGrant.Revision <= first.Revision {
		t.Fatalf("fresh consent did not create new identity: %v %+v", err, newOutcome)
	}
	if got := store.state.MutationJournal[command.LogicalID]; got.State != MutationStateCommitted || !strings.Contains(string(got.Result), first.ID) {
		t.Fatal("new confirmation rewrote immutable old journal receipt")
	}
	if first.IdentitySHA256 != enhancementGrantRecordSHA256(first) {
		t.Fatal(fmt.Errorf("old desired record provenance was edited"))
	}
}

func TestEnhancementGrantReviewConfirmationRechecksNativeBeforeTerminalCommit(t *testing.T) {
	for _, reason := range []string{"native_changed_after_apply", "deadline_after_apply", "configuration_aba", "another_scope_commit"} {
		t.Run(reason, func(t *testing.T) {
			svc, q, reader, now := enhancementReviewTestFixture(t, nil)
			review, err := svc.previewEnhancementGroupGrant(context.Background(), q, func() time.Time { return now })
			if err != nil {
				t.Fatal(err)
			}
			command := mutationRequestForTest(t, now, 850101, CoreMutationConfirmEnhancementGrant,
				confirmEnhancementGrantMutationPayload{ProfileID: q.ProfileID, ReviewID: review.ReviewID, ReviewSHA256: review.ReviewSHA256,
					ExpectedCollectionRevision: review.CollectionRevision, ExpectedSlotRevision: review.SlotRevision})
			store := svc.stateStore()
			clockCalls := 0
			clock := func() time.Time {
				clockCalls++
				if reason == "deadline_after_apply" && clockCalls >= 4 {
					return time.UnixMilli(review.ValidUntilUnixMS)
				}
				return now.Add(time.Millisecond)
			}
			switch reason {
			case "native_changed_after_apply":
				reader.graphChangeAt = reader.graphValidations + 2
			case "configuration_aba":
				original := store.state.Profiles[q.ProfileID].Profile.SourceName
				for _, value := range []string{"changed.yaml", original} {
					if err := store.mutateAndSaveLocked(func() {
						stored := store.state.Profiles[q.ProfileID]
						stored.Profile.SourceName = value
						store.state.Profiles[q.ProfileID] = stored
					}); err != nil {
						t.Fatal(err)
					}
				}
			case "another_scope_commit":
				store.state.EnhancementGrants.Epoch++
			}
			outcome, err := svc.executeCoreMutationWithClock(context.Background(), command, clock)
			if err != nil || outcome == nil || outcome.State != MutationStateRejectedTerminal || outcome.EnhancementGrant != nil || len(store.state.EnhancementGrants.Slots) != 0 {
				t.Fatalf("stale confirmation partially committed: %v %+v", err, outcome)
			}
		})
	}
}

func TestEnhancementGrantReviewSQLiteConfirmationRestartKeepsDesiredNotLease(t *testing.T) {
	dir := t.TempDir()
	store, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	svc, q, _, now := enhancementReviewTestFixture(t, store)
	review, err := svc.previewEnhancementGroupGrant(context.Background(), q, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	command := mutationRequestForTest(t, now, 850201, CoreMutationConfirmEnhancementGrant,
		confirmEnhancementGrantMutationPayload{ProfileID: q.ProfileID, ReviewID: review.ReviewID, ReviewSHA256: review.ReviewSHA256,
			ExpectedCollectionRevision: review.CollectionRevision, ExpectedSlotRevision: review.SlotRevision})
	outcome, err := svc.executeCoreMutationAt(context.Background(), command, now.Add(time.Millisecond))
	if err != nil || outcome == nil || outcome.State != MutationStateCommitted {
		t.Fatalf("SQLite confirm: %v %+v", err, outcome)
	}
	read, err := svc.ReadEnhancementGrants(context.Background(), q.ProfileID)
	if err != nil || len(read.Slots) != 1 || read.Slots[0].State != model.EnhancementGrantActive {
		t.Fatalf("desired read: %v %+v", err, read)
	}
	identity := read.Slots[0].Record.IdentitySHA256
	read.Slots[0].Record.Scope.Group.Name = "caller mutated desired read"
	if err := svc.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	fresh := newServiceWithStore(reopened)
	t.Cleanup(func() { _ = fresh.Close() })
	read, err = fresh.ReadEnhancementGrants(context.Background(), q.ProfileID)
	if err != nil || len(read.Slots) != 1 || read.Slots[0].Record.IdentitySHA256 != identity || read.Slots[0].Record.Scope.Group.Name != "AUTO" {
		t.Fatalf("durable desired metadata changed: %v %+v", err, read)
	}
	if len(reopened.enhancementGrantPreviews) != 0 || reopened.runtimeCatalogAccepted != nil {
		t.Fatal("restart recovered a native review or admission")
	}
	replayed, err := fresh.executeCoreMutationAt(context.Background(), command, now.Add(2*time.Millisecond))
	if err != nil || replayed == nil || !replayed.Replayed || replayed.EnhancementGrant.RecordID != outcome.EnhancementGrant.RecordID {
		t.Fatalf("durable replay: %v %+v", err, replayed)
	}
	q.ExpectedStateVersion = reopened.versionLocked()
	if _, err := fresh.previewEnhancementGroupGrant(context.Background(), q, func() time.Time { return now.Add(3 * time.Millisecond) }); err == nil {
		t.Fatal("desired record alone became current native authorization")
	}
}
