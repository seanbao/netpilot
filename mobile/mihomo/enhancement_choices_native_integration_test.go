package mihomo

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/seanbao/netpilot/internal/appservice"
)

// Exercise natural child expiry with the actual parser, Core and trusted native
// transport. The retained TUN is a fixture; this does not prove Android UI or I/O.
func TestEnhancementChoicesActualNativeNaturalExpiryKeepsParentAndConsent(t *testing.T) {
	f := newEnhancementGrantNativeFixture(t)
	ctx := context.Background()
	initialReview := enhancementGrantNativePreview(t, f)
	committed, err := f.service.ExecuteCoreMutation(ctx, enhancementGrantNativeConfirm(t, f, initialReview, 896349))
	if err != nil || committed == nil || committed.State != appservice.MutationStateCommitted {
		t.Fatal("initial explicit desired grant could not commit", committed, err)
	}
	config := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
	req := appservice.EnhancementGroupChoicesRequest{ProfileID: f.profile.ID,
		ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
		CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256, Limit: 128}
	first, err := f.service.ReadEnhancementGroupChoices(ctx, req)
	if err != nil || len(first.Choices) == 0 {
		t.Fatal("initial actual-native group choices unavailable", first, err)
	}
	oldReview := enhancementGrantNativePreview(t, f)
	before, err := f.service.ReadEnhancementGrants(ctx, f.profile.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(before.Slots) != 1 || before.Slots[0].Record == nil ||
		before.Slots[0].Record.ID != committed.EnhancementGrant.RecordID {
		t.Fatal("test must retain an actual explicitly committed grant")
	}
	source := ruleauthority.Read()
	operations.Lock()
	parent, oldChild := currentRouteAuthorityRead, currentRouteNativeInspection
	operations.Unlock()
	if oldChild == nil {
		t.Fatal("first choices did not acquire the real native child")
	}
	oldID, deadline := oldChild.header.CaptureID, oldChild.header.ValidUntilUnixMS
	oldReviewDeadline := f.privateReviewSession(t).header.ValidUntilUnixMS
	// Keep the real 30-second lifetime. No clock injection, revoked-slot fixture,
	// new catalog admission, traffic, restart or deadline extension is involved.
	t.Logf("waiting for natural native child deadline %d", deadline)
	if wait := time.Until(time.UnixMilli(max(deadline, oldReviewDeadline)).Add(2 * time.Millisecond)); wait > 0 {
		timer := time.NewTimer(wait)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-t.Context().Done():
			t.Fatal(t.Context().Err())
		}
	}
	fresh, err := f.service.ReadEnhancementGroupChoices(ctx, req)
	if err != nil || !reflect.DeepEqual(first, fresh) {
		t.Fatal("fresh choices failed after real child expiry under unchanged parent", fresh, err)
	}
	operations.Lock()
	sameParent, child := currentRouteAuthorityRead == parent, currentRouteNativeInspection
	operations.Unlock()
	if !sameParent || child == nil || child == oldChild || child.header.CaptureID == oldID ||
		child.header.IssuedAtUnixMS < deadline || oldChild.header.ValidUntilUnixMS != deadline ||
		ruleauthority.Read() != source || installedRoutePlanSnapshot.Load() != nil {
		t.Fatal("choices changed authority/execution or renewed the old child")
	}
	after, err := f.service.ReadEnhancementGrants(ctx, f.profile.ID)
	if err != nil || !reflect.DeepEqual(before, after) ||
		!reflect.DeepEqual(config, enhancementGrantNativeConfig(t, f.service, f.profile.ID)) {
		t.Fatal("metadata read changed desired consent or imported configuration", err)
	}
	outcome, err := f.service.ExecuteCoreMutation(ctx, enhancementGrantNativeConfirm(t, f, oldReview, 896350))
	if err != nil || outcome == nil || outcome.State != appservice.MutationStateRejectedTerminal {
		t.Fatal("expired original review survived a new child metadata read", outcome, err)
	}
	grants, err := f.service.ReadEnhancementGrants(ctx, f.profile.ID)
	if err != nil || grants.ProfileID != before.ProfileID || grants.ConfigurationRevision != before.ConfigurationRevision ||
		grants.CollectionRevision != before.CollectionRevision || !reflect.DeepEqual(grants.Slots, before.Slots) ||
		!reflect.DeepEqual(grants.SlotRevisions, before.SlotRevisions) {
		t.Fatal("rejected old review created or altered desired consent", grants, err)
	}
	if next := enhancementGrantNativePreview(t, f); next.ReviewID == oldReview.ReviewID || next.ValidUntilUnixMS <= deadline {
		t.Fatal("fresh choices could not lead to a distinct current preview")
	}
}
