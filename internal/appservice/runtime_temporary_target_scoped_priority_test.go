package appservice

import (
	"context"
	"reflect"
	"testing"
	"time"
)

func TestScopedTemporaryRuleOwnsMatchOverGroup(t *testing.T) {
	svc, req, port, reader := temporaryScopedFixture(t, nil)
	yes, no := true, false
	review, err := svc.PreviewEnhancementRuleGrant(context.Background(), EnhancementRuleGrantReviewRequest{ProfileID: req.ProfileID,
		ExpectedStateVersion: svc.stateStore().versionLocked(), ExpectedConfigurationRevision: req.ExpectedConfigurationRevision,
		CatalogIdentitySHA256: req.Scoped.CatalogIdentitySHA256, BindingOrdinal: reader.capture.Rules[0].BindingOrdinal,
		Permissions: EnhancementGrantPermissionIntent{WithinOriginalGroup: &yes, OtherGroupNames: []string{}, DirectToProxy: &no, ProxyToDirect: &no, ActiveProbe: &no, Hedge: &no}})
	if err != nil {
		t.Fatal(err)
	}
	command := mutationRequestForTest(t, time.Now(), 899021, CoreMutationConfirmEnhancementGrant, confirmEnhancementGrantMutationPayload{ProfileID: req.ProfileID,
		ReviewID: review.ReviewID, ReviewSHA256: review.ReviewSHA256, ExpectedCollectionRevision: review.CollectionRevision, ExpectedSlotRevision: review.SlotRevision})
	confirmed, err := svc.ExecuteCoreMutation(context.Background(), command)
	if err != nil || confirmed.State != MutationStateCommitted {
		t.Fatal(confirmed, err)
	}
	req.Scoped.ExpectedStateVersion = svc.stateStore().versionLocked()
	lower := *req.Scoped
	if _, err := svc.ResolveRuntimeScopedTemporaryTargetRouteContext(context.Background(), req, port); err == nil {
		t.Fatal("caller bypassed the matching rule by selecting its group")
	}
	req.Scoped.GrantRecordID, req.Scoped.GrantRecordRevision = confirmed.EnhancementGrant.RecordID, confirmed.EnhancementGrant.Revision
	req.Scoped.GrantRecordSHA256, req.Scoped.GrantSlotRevision = confirmed.EnhancementGrant.RecordSHA256, confirmed.EnhancementGrant.SlotRevision
	result, err := svc.ResolveRuntimeScopedTemporaryTargetRouteContext(context.Background(), req, port)
	if err != nil || result.Scoped == nil || result.Scoped.Grant.Scope.Kind != "rule" || result.Scoped.Grant.RecordID != confirmed.EnhancementGrant.RecordID {
		t.Fatal("matching rule was not the unique owner", err)
	}
	delete(svc.stateStore().enhancementGrantCommitted, confirmed.EnhancementGrant.RecordID)
	req.Scoped = &lower
	if _, err := svc.ResolveRuntimeScopedTemporaryTargetRouteContext(context.Background(), req, port); err == nil {
		t.Fatal("missing rule anchor enabled the broader group")
	}
}

type temporaryScopedTargetReviewTestReader struct {
	*enhancementExecutionTestReader
	capture RuntimeEnhancementTargetCapture
}

func (r *temporaryScopedTargetReviewTestReader) ReadRuntimeEnhancementTargetCapture(_ context.Context, req RuntimeEnhancementTargetCaptureRequest) (RuntimeEnhancementTargetCapture, error) {
	if req.CatalogCaptureID != r.capture.CatalogCaptureID || req.EnhancementCaptureID != r.capture.EnhancementCaptureID || req.Publication != r.capture.Publication || req.ObservationReference != r.capture.ObservationReference || req.Target != r.capture.Target.Identity {
		return RuntimeEnhancementTargetCapture{}, ErrRuntimeCatalogSource
	}
	return r.capture, nil
}
func (r *temporaryScopedTargetReviewTestReader) ValidateRuntimeEnhancementTargetCapture(_ context.Context, actual RuntimeEnhancementTargetCapture) error {
	if !reflect.DeepEqual(actual, r.capture) {
		return ErrRuntimeCatalogSource
	}
	return nil
}
func TestScopedTemporaryExactTargetIsUniqueOwnerAndCannotBorrowLower(t *testing.T) {
	svc, req, port, base := temporaryScopedFixture(t, nil)
	r := &temporaryScopedTargetReviewTestReader{enhancementExecutionTestReader: base, capture: RuntimeEnhancementTargetCapture{SchemaVersion: 1, Complete: true,
		CaptureID: "native-target-capture:fixture", CatalogCaptureID: port.facts.CatalogCaptureID, EnhancementCaptureID: port.facts.EnhancementCaptureID,
		Publication: port.facts.Publication, ObservationReference: port.facts.ObservationReference, IssuedAtUnixMS: port.facts.IssuedAtUnixMS,
		ValidUntilUnixMS: port.facts.ValidUntilUnixMS, Target: port.facts.Target, DNSContextID: port.facts.DNSContextID, Rule: port.facts.Rule}}
	svc.stateStore().runtimeCatalogAccepted.Reader = r // Trusted composition port, not a private committed anchor.
	yes, no := true, false
	review, err := svc.PreviewEnhancementTargetGrant(context.Background(), EnhancementTargetGrantReviewRequest{ProfileID: req.ProfileID,
		ExpectedStateVersion: svc.stateStore().versionLocked(), ExpectedConfigurationRevision: req.ExpectedConfigurationRevision, CatalogIdentitySHA256: req.Scoped.CatalogIdentitySHA256,
		ObservationReference: req.Scoped.ObservationReference, Target: req.Scoped.Target,
		Permissions: EnhancementGrantPermissionIntent{WithinOriginalGroup: &yes, OtherGroupNames: []string{}, DirectToProxy: &no, ProxyToDirect: &no, ActiveProbe: &no, Hedge: &no}})
	if err != nil {
		t.Fatal(err)
	}
	command := mutationRequestForTest(t, time.Now(), 899023, CoreMutationConfirmEnhancementGrant, confirmEnhancementGrantMutationPayload{ProfileID: req.ProfileID,
		ReviewID: review.ReviewID, ReviewSHA256: review.ReviewSHA256, ExpectedCollectionRevision: review.CollectionRevision, ExpectedSlotRevision: review.SlotRevision})
	confirmed, err := svc.ExecuteCoreMutation(context.Background(), command)
	if err != nil || confirmed.State != MutationStateCommitted {
		t.Fatal(confirmed, err)
	}
	req.Scoped.ExpectedStateVersion = svc.stateStore().versionLocked()
	if _, err := svc.ResolveRuntimeScopedTemporaryTargetRouteContext(context.Background(), req, port); err == nil {
		t.Fatal("lower GROUP borrowed TARGET permission")
	}
	lower := *req.Scoped
	req.Scoped.GrantRecordID, req.Scoped.GrantRecordRevision = confirmed.EnhancementGrant.RecordID, confirmed.EnhancementGrant.Revision
	req.Scoped.GrantRecordSHA256, req.Scoped.GrantSlotRevision = confirmed.EnhancementGrant.RecordSHA256, confirmed.EnhancementGrant.SlotRevision
	if result, err := svc.ResolveRuntimeScopedTemporaryTargetRouteContext(context.Background(), req, port); err != nil || result.Scoped.Grant.Scope.Kind != "target" {
		t.Fatal("unique actual TARGET owner declined", result, err)
	}
	delete(svc.stateStore().enhancementGrantCommitted, confirmed.EnhancementGrant.RecordID) // Negative only: source loss must not borrow lower permission.
	req.Scoped = &lower
	if _, err := svc.ResolveRuntimeScopedTemporaryTargetRouteContext(context.Background(), req, port); err == nil {
		t.Fatal("missing higher runtime anchor enabled lower GROUP")
	}
}

func TestScopedTemporaryPreviewDetachesRequestAndDisplayPointers(t *testing.T) {
	svc, req, port, _ := temporaryScopedFixture(t, nil)
	preview := temporaryScopedPreview(t, svc, req, port, 900)
	req.Scoped.Target.Port++
	preview.Scoped.SelectedCandidate.LeafName = "caller mutation"
	preview.Scoped.Source.Target.Identity.Value = "foreign.example"
	lease := svc.stateStore().runtimeTemporaryTargetPreviews[preview.PreviewID]
	if lease.Request.Scoped.Target.Port == req.Scoped.Target.Port || lease.Preview.Scoped.SelectedCandidate.LeafName == "caller mutation" || lease.Preview.Scoped.Source.Target.Identity.Value == "foreign.example" {
		t.Fatal("caller modified frozen review")
	}
	_, outcome := temporaryScopedApply(t, svc, preview, 899024)
	if outcome.State != MutationStateCommitted {
		t.Fatal("display metadata pointer mutation replaced private review", outcome)
	}
}

func TestScopedTemporaryLatePreparationPreservesOriginalObservationDeadline(t *testing.T) {
	svc, req, port, _ := temporaryScopedFixture(t, nil)
	now := time.Now()
	port.facts.OriginalObservedAtUnixMS = now.Add(-20 * time.Second).UnixMilli()
	port.facts.ObservationValidUntilUnixMS = port.facts.OriginalObservedAtUnixMS + 30_000
	port.facts.Observation.StartedAtUnixMS = port.facts.OriginalObservedAtUnixMS + 1
	port.facts.Observation.SettledAtUnixMS = port.facts.OriginalObservedAtUnixMS + 2
	port.facts.IssuedAtUnixMS = now.UnixMilli()
	port.facts.ValidUntilUnixMS = port.facts.ObservationValidUntilUnixMS
	first := temporaryScopedPreview(t, svc, req, port, 900)
	if first.ValidUntilUnixMS != port.facts.ObservationValidUntilUnixMS || first.Scoped.Source.Observation.SettledAtUnixMS >= first.Scoped.Source.IssuedAtUnixMS {
		t.Fatal("late capture rewrote/declined original settled source", first)
	}
	originalSettled := port.facts.Observation.SettledAtUnixMS
	later := now.Add(time.Second)
	port.facts.IssuedAtUnixMS = later.UnixMilli()
	port.facts.CaptureReference = "native-prepared:late-second"
	read, err := svc.readRuntimeTemporaryTargetRoute(context.Background(), RuntimeTemporaryTargetRouteReadRequest{ProfileID: req.ProfileID, Target: &req.Scoped.Target}, func() time.Time { return later })
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.previewRuntimeScopedTemporaryTargetRoute(context.Background(), RuntimeTemporaryTargetRoutePreviewRequest{Context: req, ExpectedSlotRevision: read.SlotRevision,
		SelectedCandidateReference: port.facts.OriginalCandidateReference, DurationSeconds: 900}, port, func() time.Time { return later })
	if err != nil || second.ValidUntilUnixMS != first.ValidUntilUnixMS || second.Scoped.Source.Observation.SettledAtUnixMS != originalSettled {
		t.Fatal("new preparation renewed original reference", second, err)
	}
}

func TestScopedTemporaryNativeValidationClockCrossingCannotExtendCapture(t *testing.T) {
	for _, phase := range []string{"context", "preview", "execution_current"} {
		t.Run(phase, func(t *testing.T) {
			svc, req, port, _ := temporaryScopedFixture(t, nil)
			at := time.Now().Add(time.Millisecond)
			port.facts.ValidUntilUnixMS = at.Add(2 * time.Second).UnixMilli()
			clock := func() time.Time { return at }
			calls := 0
			if phase == "execution_current" {
				_, outcome := temporaryScopedApply(t, svc, temporaryScopedPreview(t, svc, req, port, 900), 899025)
				if outcome.State != MutationStateCommitted {
					t.Fatal(outcome)
				}
				lease, err := svc.PrepareRuntimeScopedTemporaryTargetExecution(context.Background(), temporaryScopedExecutionRequest(svc, req, outcome), port)
				if err != nil || !lease.Current() {
					t.Fatal(lease, err)
				}
				at = time.Now().Add(time.Millisecond)
				lease.private.clock = clock
				port.onCurrent = func() { at = time.UnixMilli(lease.ValidUntilUnixMS()) }
				if lease.Current() {
					t.Fatal("native check crossed executable deadline but Core allocation gate stayed current")
				}
				return
			}
			port.onCurrent = func() {
				calls++
				limit := 2
				if phase == "preview" {
					limit = 3
				}
				if calls >= limit {
					at = time.UnixMilli(port.facts.ValidUntilUnixMS)
				}
			}
			if phase == "context" {
				if _, _, err := svc.resolveRuntimeScopedTemporaryTargetRouteContext(context.Background(), req, port, clock, ""); err == nil {
					t.Fatal("late actual-source validation returned expired context")
				}
			} else {
				read, err := svc.ReadRuntimeTemporaryTargetRoute(context.Background(), RuntimeTemporaryTargetRouteReadRequest{ProfileID: req.ProfileID, Target: &req.Scoped.Target})
				if err != nil {
					t.Fatal(err)
				}
				if _, err := svc.previewRuntimeScopedTemporaryTargetRoute(context.Background(), RuntimeTemporaryTargetRoutePreviewRequest{Context: req, ExpectedSlotRevision: read.SlotRevision,
					SelectedCandidateReference: port.facts.OriginalCandidateReference, DurationSeconds: 900}, port, clock); err == nil || len(svc.stateStore().runtimeTemporaryTargetPreviews) != 0 {
					t.Fatal("late native validation minted already expired review", err)
				}
			}
		})
	}
}
