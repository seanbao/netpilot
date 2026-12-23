package mihomo

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/seanbao/netpilot/internal/appservice"
)

// The actual parser, compiled catalog and trusted native transport are used.
// Revoking the private read slot is a host control fixture, not elapsed expiry,
// Android lifecycle proof, enhanced route admission or successful target I/O.
func nextEnhancementNativeIssuanceMillisecond(t *testing.T, previous int64) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().UnixMilli() <= previous {
		if !time.Now().Before(deadline) {
			t.Fatal("native wall clock did not advance past previous issuance")
		}
		time.Sleep(time.Millisecond)
	}
}

func TestEnhancementRefreshActualNativeRetiresOldReview(t *testing.T) {
	f := newEnhancementGrantNativeFixture(t)
	old := enhancementGrantNativePreview(t, f)
	source := ruleauthority.Read()
	previous := f.privateReviewSession(t)
	operations.Lock()
	if previous == nil {
		operations.Unlock()
		t.Fatal("preview did not acquire actual private native read slot")
	}
	oldCapture, oldIssued := previous.header.CaptureID, previous.header.IssuedAtUnixMS
	previous.revoked.Store(true)
	operations.Unlock()
	// Native timestamps have millisecond precision. Keep the production strict
	// retired-issuance floor rather than accepting same-ms reuse in this fixture.
	nextEnhancementNativeIssuanceMillisecond(t, oldIssued)
	fresh := enhancementGrantNativePreview(t, f)
	current := f.privateReviewSession(t)
	newCapture, newIssued := current.header.CaptureID, current.header.IssuedAtUnixMS
	if newCapture == oldCapture || newIssued <= oldIssued || fresh.ReviewID == old.ReviewID || ruleauthority.Read() != source {
		t.Fatal("new explicit preview did not acquire fresh metadata under unchanged original authority")
	}
	oldRequest := enhancementGrantNativeConfirm(t, f, old, 45001)
	oldOutcome, err := f.service.ExecuteCoreMutation(context.Background(), oldRequest)
	if err != nil || oldOutcome == nil || oldOutcome.State != appservice.MutationStateRejectedTerminal {
		t.Fatal("old review survived capture replacement", err, oldOutcome)
	}
	oldReplay, err := f.service.ExecuteCoreMutation(context.Background(), oldRequest)
	if err != nil || oldReplay == nil || !oldReplay.Replayed || oldReplay.State != appservice.MutationStateRejectedTerminal {
		t.Fatal("terminal old rejection renewed its metadata", err, oldReplay)
	}
	// Rejection writes the journal version but cannot rewrite desired consent or
	// invalidate this unchanged fresh review's native/collection/slot references.
	outcome, err := f.service.ExecuteCoreMutation(context.Background(), enhancementGrantNativeConfirm(t, f, fresh, 45002))
	if err != nil || outcome == nil || outcome.State != appservice.MutationStateCommitted || outcome.EnhancementGrant == nil {
		t.Fatal("fresh actual native review could not commit", err, outcome)
	}
	if ruleauthority.Read() != source || installedRoutePlanSnapshot.Load() != nil {
		t.Fatal("metadata refresh or desired confirm activated routing or changed original native authority")
	}
}

func TestEnhancementBindingActualNativeAfterNormalCommit(t *testing.T) {
	f := newEnhancementGrantNativeFixture(t)
	review := enhancementGrantNativePreview(t, f)
	source := ruleauthority.Read()
	confirm := enhancementGrantNativeConfirm(t, f, review, 45003)
	outcome, err := f.service.ExecuteCoreMutation(context.Background(), confirm)
	if err != nil || outcome == nil || outcome.State != appservice.MutationStateCommitted || outcome.EnhancementGrant == nil {
		t.Fatal(err, outcome)
	}
	config := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
	before, err := f.service.ReadEnhancementGrants(context.Background(), f.profile.ID)
	if err != nil {
		t.Fatal(err)
	}
	request := appservice.RuntimeEnhancementBindingRequest{ProfileID: f.profile.ID, RecordID: outcome.EnhancementGrant.RecordID,
		ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
		CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256}
	prepared, err := f.service.PrepareRuntimeEnhancementBinding(context.Background(), request)
	privateReview := f.privateReviewSession(t)
	operations.Lock()
	execution := currentRouteNativeInspection
	operations.Unlock()
	if err != nil || execution == nil || execution == privateReview || prepared.CaptureID != execution.header.CaptureID || prepared.IssuedAtUnixMS != execution.header.IssuedAtUnixMS || prepared.RecordID != request.RecordID || prepared.ScopeSHA256 != review.ScopeSHA256 || len(prepared.Roots) != 1 ||
		prepared.Roots[0].Name != "Review" || prepared.Roots[0].RuntimeIdentity == "" || prepared.Roots[0].ReachableIdentitySHA256 == "" || prepared.CaptureID == "" ||
		prepared.ValidUntilUnixMS != execution.header.ValidUntilUnixMS || prepared.Publication.OwnerEpoch != f.catalog.Catalog.Source.OwnerEpoch ||
		prepared.Publication.ArtifactSHA256 != f.catalog.Catalog.Source.ArtifactSHA256 {
		t.Fatal("actual normal commit lost exact native source/reference or fixed deadline", err, prepared)
	}
	prepared.Roots[0].RuntimeIdentity = "caller-edit"
	again, err := f.service.PrepareRuntimeEnhancementBinding(context.Background(), request)
	if err != nil || again.Roots[0].RuntimeIdentity == "caller-edit" || again.ValidUntilUnixMS != prepared.ValidUntilUnixMS {
		t.Fatal("prepared references alias private committed provenance or renew lease", err)
	}
	operations.Lock()
	currentRouteNativeInspection.revoked.Store(true)
	operations.Unlock()
	nextEnhancementNativeIssuanceMillisecond(t, again.IssuedAtUnixMS)
	refreshed, err := f.service.PrepareRuntimeEnhancementBinding(context.Background(), request)
	if err != nil || refreshed.CaptureID == again.CaptureID || refreshed.IssuedAtUnixMS <= again.IssuedAtUnixMS ||
		!reflect.DeepEqual(refreshed.Roots, again.Roots) || refreshed.Publication != again.Publication {
		t.Fatal("committed private anchor could not reacquire same-source metadata", err, refreshed)
	}
	after, err := f.service.ReadEnhancementGrants(context.Background(), f.profile.ID)
	if err != nil || !reflect.DeepEqual(before, after) || ruleauthority.Read() != source || installedRoutePlanSnapshot.Load() != nil {
		t.Fatal("Prepare changed desired state or installed an executable/global enhancement", err)
	}
	// A real manual group A -> B -> A updates source epochs; equal final names
	// or hashes cannot recreate the retired committed process-local provenance.
	f.inner.ForceSet("DIRECT")
	if _, err := f.service.PrepareRuntimeEnhancementBinding(context.Background(), request); err == nil {
		t.Fatal("manual source replacement accepted")
	}
	f.inner.ForceSet("local-proxy")
	if _, err := f.service.PrepareRuntimeEnhancementBinding(context.Background(), request); err == nil {
		t.Fatal("manual source ABA revived committed provenance")
	}
}
