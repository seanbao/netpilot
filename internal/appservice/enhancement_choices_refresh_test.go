package appservice

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

// This trusted-port fixture proves the explicit choices composition and Core
// protections; native slot expiry is exercised by runtimecatalog's reader tests.
type enhancementChoicesRefreshTestReader struct {
	*enhancementRuntimeTestReader
	childExpired bool
	choiceReads  int
}

func (r *enhancementChoicesRefreshTestReader) ReadRuntimeEnhancementChoicesCapture(ctx context.Context, catalogID string, pub RuntimeCatalogPublication) (RuntimeEnhancementCapture, error) {
	r.choiceReads++
	if r.childExpired {
		if err := r.ValidateRuntimeRouteCatalog(ctx, catalogID, pub); err != nil {
			return RuntimeEnhancementCapture{}, err
		}
		capture, err := r.RefreshRuntimeEnhancementCapture(ctx, catalogID, pub)
		if err == nil {
			r.childExpired = false
		}
		return capture, err
	}
	return r.ReadRuntimeEnhancementCapture(ctx, catalogID, pub)
}

func TestEnhancementGroupChoicesFirstPageRefreshesExpiredChildWithoutChangingGrant(t *testing.T) {
	svc, q, base, now := enhancementRuntimeTestFixture(t, nil)
	t.Cleanup(func() { _ = svc.Close() })
	reader := &enhancementChoicesRefreshTestReader{enhancementRuntimeTestReader: base}
	store := svc.stateStore()
	store.runtimeCatalogAccepted.Reader = reader
	confirmed, outcome := enhancementRuntimeTestConfirm(t, svc, q, now, 896300)
	q.ExpectedStateVersion = store.versionLocked()
	oldReview, err := svc.previewEnhancementGroupGrant(t.Context(), q, func() time.Time { return now.Add(2 * time.Millisecond) })
	if err != nil {
		t.Fatal(err)
	}
	oldCapture := cloneEnhancementReviewCapture(reader.graph)
	oldLease := store.enhancementGrantPreviews[oldReview.ReviewID]
	before, version := cloneStateFile(store.state), store.versionLocked()
	parent := store.runtimeCatalogAccepted
	reader.fresh = cloneEnhancementReviewCapture(reader.graph)
	reader.fresh.CaptureID = strings.Repeat("3", 32)
	reader.childExpired, reader.readError = true, ErrRuntimeCatalogSource
	request := EnhancementGroupChoicesRequest{ProfileID: q.ProfileID, ExpectedStateVersion: version,
		ExpectedConfigurationRevision: q.ExpectedConfigurationRevision, CatalogIdentitySHA256: q.CatalogIdentitySHA256, Limit: 1}
	got, err := svc.ReadEnhancementGroupChoices(t.Context(), request)
	if err != nil || len(got.Choices) != 1 || got.Choices[0].Name != "AUTO" || reader.choiceReads != 1 || reader.refreshes != 1 {
		t.Fatalf("explicit first-page choices cannot recover expired child: choices=%+v err=%v choices_reads=%d refreshes=%d", got, err, reader.choiceReads, reader.refreshes)
	}
	if store.runtimeCatalogAccepted != parent || store.versionLocked() != version || !reflect.DeepEqual(before, store.state) ||
		len(store.enhancementGrantCommitted) != 1 || store.state.EnhancementGrants.Slots[0].Record.ID != outcome.EnhancementGrant.RecordID ||
		!reflect.DeepEqual(oldCapture, oldLease.Capture) || oldReview.ValidUntilUnixMS != oldLease.Review.ValidUntilUnixMS {
		t.Fatal("choices replaced the parent, changed durable grant/learning/user state or extended an old review")
	}
	if err := validateEnhancementGrantReviewLeaseLocked(t.Context(), store, oldLease, now.Add(3*time.Millisecond)); err == nil {
		t.Fatal("old preview remained usable after explicit child replacement")
	}
	refreshes := reader.refreshes
	if replay, err := svc.executeCoreMutationAt(t.Context(), confirmed, now.Add(4*time.Millisecond)); err != nil || !replay.Replayed || replay.State != MutationStateCommitted || reader.refreshes != refreshes {
		t.Fatal("query/replay of confirmed command refreshed metadata or resent consent", replay, err)
	}
}

func TestEnhancementGroupChoicesContinuationDoesNotRefreshChild(t *testing.T) {
	svc, q, base, _ := enhancementRuntimeTestFixture(t, nil)
	t.Cleanup(func() { _ = svc.Close() })
	reader := &enhancementChoicesRefreshTestReader{enhancementRuntimeTestReader: base, childExpired: true}
	reader.readError = ErrRuntimeCatalogSource
	svc.stateStore().runtimeCatalogAccepted.Reader = reader
	_, err := svc.ReadEnhancementGroupChoices(t.Context(), EnhancementGroupChoicesRequest{ProfileID: q.ProfileID,
		ExpectedStateVersion: q.ExpectedStateVersion, ExpectedConfigurationRevision: q.ExpectedConfigurationRevision,
		CatalogIdentitySHA256: q.CatalogIdentitySHA256, Offset: 1, Limit: 1})
	if !errors.Is(err, ErrRuntimeCatalogSource) || reader.choiceReads != 0 || reader.refreshes != 0 {
		t.Fatal("continuation acquired fresh metadata instead of rejecting the old read", err, reader.choiceReads, reader.refreshes)
	}
}
