package appservice

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

// These tests trigger original Service/lease guards through trusted-port Core
// fixtures. They are not actual Native, Android, scheduler or wire evidence.
func assertPreviewReadRejectionForTest(t *testing.T, err, sentinel error, reason string) {
	t.Helper()
	if !errors.Is(err, sentinel) || err.Error() != sentinel.Error() || EnhancementGrantReadRejectionFieldSuffix(err) != reason {
		t.Fatalf("original Preview guard lost sentinel/text or exact safe reason: err=%v reason=%q", err, EnhancementGrantReadRejectionFieldSuffix(err))
	}
}

func TestEnhancementGrantPreviewStateVersionReasonFromRealCoreMutation(t *testing.T) {
	svc, q, reader, now := enhancementReviewTestFixture(t, nil)
	before := runtimeConfigForMutationTest(t, svc, q.ProfileID)
	if _, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "unrelated-generation.yaml", Content: "mixed-port: 7890\nproxies: []\nproxy-groups: []\nrules:\n  - MATCH,DIRECT\n",
	}); err != nil {
		t.Fatal(err)
	}
	after := runtimeConfigForMutationTest(t, svc, q.ProfileID)
	if after.StateVersion.Lineage != before.StateVersion.Lineage || after.StateVersion.Generation <= before.StateVersion.Generation ||
		after.ConfigurationRevision != before.ConfigurationRevision {
		t.Fatal("fixture did not commit a real unrelated Core generation")
	}
	_, err := svc.previewEnhancementGroupGrant(context.Background(), q, func() time.Time { return now })
	assertPreviewReadRejectionForTest(t, err, ErrEnhancementGrantReview, "review.state_version")
	if reader.graphReads != 0 || len(svc.stateStore().enhancementGrantPreviews) != 0 {
		t.Fatal("stale source read Native or created a review")
	}
}

func TestEnhancementGrantPreviewCapacityReasonKeepsOriginalShortCircuitPriority(t *testing.T) {
	svc, q, reader, now := enhancementReviewTestFixture(t, nil)
	for i := 0; i < enhancementGrantReviewLimit; i++ {
		if _, err := svc.previewEnhancementGroupGrant(context.Background(), q, func() time.Time { return now }); err != nil {
			t.Fatal("real bounded review acquisition", err)
		}
	}
	beforeReads := reader.graphReads
	q.ExpectedStateVersion.Generation++ // Both original predicates reject; capacity remains first.
	_, err := svc.previewEnhancementGroupGrant(context.Background(), q, func() time.Time { return now })
	assertPreviewReadRejectionForTest(t, err, ErrEnhancementGrantReview, "review.capacity")
	if len(svc.stateStore().enhancementGrantPreviews) != enhancementGrantReviewLimit || reader.graphReads != beforeReads {
		t.Fatal("capacity rejection evicted a current review or added a Native read")
	}
}

func TestEnhancementGrantPreviewConfigurationCatalogAndGroupReasons(t *testing.T) {
	for _, reason := range []string{"review.configuration", "review.catalog", "review.group_binding"} {
		t.Run(reason, func(t *testing.T) {
			svc, q, _, now := enhancementReviewTestFixture(t, nil)
			sentinel := ErrEnhancementGrantReview
			switch reason {
			case "review.configuration":
				q.ExpectedConfigurationRevision = "sha256:" + strings.Repeat("e", 64)
			case "review.catalog":
				q.CatalogIdentitySHA256 = "sha256:" + strings.Repeat("e", 64)
				sentinel = ErrRuntimeCatalogFence
			case "review.group_binding":
				q.GroupName = "not-the-actual-profile-group"
			}
			_, err := svc.previewEnhancementGroupGrant(context.Background(), q, func() time.Time { return now })
			assertPreviewReadRejectionForTest(t, err, sentinel, reason)
			if len(svc.stateStore().enhancementGrantPreviews) != 0 || len(svc.stateStore().state.EnhancementGrants.Slots) != 0 {
				t.Fatal("rejected source minted a review or consent")
			}
		})
	}
}

// Returns an actual trusted-port capture value with a changed field, not a
// premanufactured root error; the production Preview guard selects the reason.
type enhancementPreviewReadValueReader struct {
	*enhancementReviewTestReader
	transform func(RuntimeEnhancementCapture) RuntimeEnhancementCapture
}

func (r *enhancementPreviewReadValueReader) ReadRuntimeEnhancementCapture(ctx context.Context, catalog string, publication RuntimeCatalogPublication) (RuntimeEnhancementCapture, error) {
	capture, err := r.enhancementReviewTestReader.ReadRuntimeEnhancementCapture(ctx, catalog, publication)
	if err != nil {
		return capture, err
	}
	return r.transform(cloneEnhancementReviewCapture(capture)), nil
}

func TestEnhancementGrantPreviewCaptureReasonsUseReturnedSourceFacts(t *testing.T) {
	for _, reason := range []string{"review.capture_shape", "review.capture_publication", "review.capture_clock", "review.capture_expired"} {
		t.Run(reason, func(t *testing.T) {
			svc, q, reader, now := enhancementReviewTestFixture(t, nil)
			returned := &enhancementPreviewReadValueReader{enhancementReviewTestReader: reader, transform: func(capture RuntimeEnhancementCapture) RuntimeEnhancementCapture {
				switch reason {
				case "review.capture_shape":
					capture.Complete = false
				case "review.capture_publication":
					capture.Publication.OwnerEpoch = "a-different-returned-publication"
				case "review.capture_clock":
					capture.IssuedAtUnixMS = now.Add(time.Millisecond).UnixMilli()
					capture.ValidUntilUnixMS = capture.IssuedAtUnixMS + 30_000
				case "review.capture_expired":
					capture.IssuedAtUnixMS = now.Add(-30 * time.Second).UnixMilli()
					capture.ValidUntilUnixMS = now.UnixMilli()
				}
				return capture
			}}
			svc.stateStore().runtimeCatalogAccepted.Reader = returned
			before := cloneStateFile(svc.stateStore().state)
			_, err := svc.previewEnhancementGroupGrant(context.Background(), q, func() time.Time { return now })
			assertPreviewReadRejectionForTest(t, err, ErrEnhancementGrantReview, reason)
			if reader.graphReads != 1 || reader.graphValidations != 0 || len(svc.stateStore().enhancementGrantPreviews) != 0 || !reflect.DeepEqual(before, svc.stateStore().state) {
				t.Fatal("reason added a call, review, state write or final lease validation")
			}
		})
	}
}

func TestEnhancementGrantPreviewNativeSourceReasonFromDeclinedRead(t *testing.T) {
	svc, q, reader, now := enhancementReviewTestFixture(t, nil)
	reader.graphValid = false // Existing trusted-port source validation actually declines.
	_, err := svc.previewEnhancementGroupGrant(context.Background(), q, func() time.Time { return now })
	assertPreviewReadRejectionForTest(t, err, ErrRuntimeCatalogSource, "review.native_source")
	if reader.graphReads != 1 || len(svc.stateStore().enhancementGrantPreviews) != 0 {
		t.Fatal("Native rejection retried or minted a review")
	}
}

func TestEnhancementGrantPreviewClockAndAbsentStateKeepOriginalReviewClear(t *testing.T) {
	for _, absent := range []bool{false, true} {
		t.Run(map[bool]string{false: "clock", true: "state_absent"}[absent], func(t *testing.T) {
			svc, q, reader, now := enhancementReviewTestFixture(t, nil)
			if _, err := svc.previewEnhancementGroupGrant(context.Background(), q, func() time.Time { return now }); err != nil {
				t.Fatal(err)
			}
			store := svc.stateStore()
			grants := store.state.EnhancementGrants
			defer func() { store.state.EnhancementGrants = grants }()
			at, reason := now.Add(-time.Millisecond), "review.clock"
			if absent {
				store.state.EnhancementGrants = nil // Existing model-only nil-state guard, not a forged error.
				at, reason = now, "review.state_absent"
			}
			reads := reader.graphReads
			_, err := svc.previewEnhancementGroupGrant(context.Background(), q, func() time.Time { return at })
			assertPreviewReadRejectionForTest(t, err, ErrEnhancementGrantReview, reason)
			if store.enhancementGrantPreviews != nil || reader.graphReads != reads {
				t.Fatal("original clear/short-circuit semantics changed")
			}
		})
	}
}

func TestEnhancementGrantPreviewImportedPendingReasonDoesNotAcquireAnotherReview(t *testing.T) {
	svc, q, _, now := enhancementReviewTestFixture(t, nil)
	review, err := svc.previewEnhancementGroupGrant(context.Background(), q, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	request := mutationRequestForTest(t, now, 869101, CoreMutationConfirmEnhancementGrant,
		confirmEnhancementGrantMutationPayload{ProfileID: q.ProfileID, ReviewID: review.ReviewID, ReviewSHA256: review.ReviewSHA256,
			ExpectedCollectionRevision: review.CollectionRevision, ExpectedSlotRevision: review.SlotRevision})
	outcome, err := svc.executeCoreMutationAt(context.Background(), request, now.Add(time.Millisecond))
	if err != nil || outcome.State != MutationStateCommitted {
		t.Fatal("real retained record fixture", outcome, err)
	}
	store := svc.stateStore()
	store.state.EnhancementGrants.Slots[0].State = model.EnhancementGrantImportedPendingReview // Model state condition, not an import round-trip claim.
	q.ExpectedStateVersion = store.versionLocked()
	_, err = svc.previewEnhancementGroupGrant(context.Background(), q, func() time.Time { return now.Add(2 * time.Millisecond) })
	assertPreviewReadRejectionForTest(t, err, ErrEnhancementGrantReview, "review.imported_pending")
	if len(store.enhancementGrantPreviews) != 0 || len(store.state.EnhancementGrants.Slots) != 1 || store.state.EnhancementGrants.Slots[0].State != model.EnhancementGrantImportedPendingReview {
		t.Fatal("read-only pending rejection changed desired state or acquired a review")
	}
}
