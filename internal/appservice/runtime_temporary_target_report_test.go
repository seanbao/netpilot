package appservice

import (
	"context"
	"testing"
)

func temporaryUseFixture(t *testing.T) (temporaryTargetAuthorityFixture, RuntimeTargetReportRequest) {
	return temporaryUseFixtureStore(t, nil)
}

func temporaryUseFixtureStore(t *testing.T, store *stateStore) (temporaryTargetAuthorityFixture, RuntimeTargetReportRequest) {
	t.Helper()
	f := temporaryTargetAuthoritySetupAt(t, store, nil, mutationTestNow.UnixMilli())
	_, applied := f.applyTemporary(t, f.previewTemporary(t), 10301)
	if applied.TemporaryTargetRoute == nil {
		t.Fatal(applied)
	}
	plans := temporaryProjectionBuild(t, f, f.now+1)
	entry := plans.BaselineSnapshot.CatalogExecution.TemporaryTargetRoutes.Entries[0]
	e := runtimeCatalogTestEvent(t, plans, 0, "a.example", "DIRECT", "temporary-use:1", "returned_connection", f.now+2)
	e.OriginalIP, e.DestinationIP = "183.2.172.177", "183.2.172.177"
	e.RouteSelectionKind, e.TemporaryRecordID, e.TemporaryRecordRevision = "temporary", entry.Record.RecordID, entry.Record.Revision
	e.TemporaryRoutesEpoch = plans.BaselineSnapshot.CatalogExecution.TemporaryTargetRoutes.Epoch
	e.TemporaryExecutionIdentitySHA256, e.PlanIdentity = entry.IdentitySHA256, entry.IdentitySHA256
	e.PlanGeneration = plans.BaselineSnapshot.Generation
	e.TemplateIdentitySHA256, e.TargetScopeIdentity, e.TargetScopeEpoch, e.TargetEpoch = "", "", 0, 0
	return f, RuntimeTargetReportRequest{ProfileID: f.request.ProfileID, NetworkContext: f.planReq.NetworkContext,
		ArtifactSHA256: entry.Record.Authority.Source.ArtifactSHA256, ExpectedOwnerEpoch: entry.Record.Authority.Source.OwnerEpoch,
		NowUnixMS: f.now + 10, Events: []RuntimeTargetEvent{e}}
}

func TestTemporaryTargetUseSQLiteFailureRetryAndRestartPreservesExactFact(t *testing.T) {
	// Current public scoped capability assertions replace the old named-plan
	// authority. This is assertion reuse, not additional unique coverage or
	// proof of native actors, actual fake-pool classification or Android.
	t.Run("current-public/TestScopedTemporaryTypedUseDedupRetryLongFlowAndNoLearning", TestScopedTemporaryTypedUseDedupRetryLongFlowAndNoLearning)
	t.Run("current-public/TestScopedTemporaryTypedUseSQLiteRestartPreservesExactFactWithoutAuthority", TestScopedTemporaryTypedUseSQLiteRestartPreservesExactFactWithoutAuthority)
	t.Run("current-public/TestScopedTemporaryTypedUseFinalClockAndNativeLossCannotCommit", TestScopedTemporaryTypedUseFinalClockAndNativeLossCannotCommit)
}

func reportTemporaryUse(t *testing.T, f temporaryTargetAuthorityFixture, req RuntimeTargetReportRequest) RuntimeTargetReportResult {
	t.Helper()
	result, err := f.svc.ReportRuntimeTargetEvidence(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestTemporaryTargetUsesPersistWithoutChangingLearningOrDirective(t *testing.T) {
	// Current public scoped capability assertions replace the old named-plan
	// authority. This is assertion reuse, not additional unique coverage or
	// proof of native actors, actual fake-pool classification or Android.
	t.Run("current-public/TestScopedTemporaryTypedUseDedupRetryLongFlowAndNoLearning", TestScopedTemporaryTypedUseDedupRetryLongFlowAndNoLearning)
	t.Run("current-public/TestScopedTemporaryTypedUseSQLiteRestartPreservesExactFactWithoutAuthority", TestScopedTemporaryTypedUseSQLiteRestartPreservesExactFactWithoutAuthority)
	t.Run("current-public/TestScopedTemporaryTargetLearningClearRetainsDirectiveHolderAndUse", TestScopedTemporaryTargetLearningClearRetainsDirectiveHolderAndUse)
	t.Run("current-public/TestScopedTemporaryTypedUseFinalClockAndNativeLossCannotCommit", TestScopedTemporaryTypedUseFinalClockAndNativeLossCannotCommit)
}

func TestTemporaryTargetUseRemainsRecognizedAfterLearningClear(t *testing.T) {
	// Current public scoped capability assertions replace the old named-plan
	// authority. This is assertion reuse, not additional unique coverage or
	// proof of native actors, actual fake-pool classification or Android.
	t.Run("current-public/TestScopedTemporaryTypedUseDedupRetryLongFlowAndNoLearning", TestScopedTemporaryTypedUseDedupRetryLongFlowAndNoLearning)
	t.Run("current-public/TestScopedTemporaryTargetLearningClearRetainsDirectiveHolderAndUse", TestScopedTemporaryTargetLearningClearRetainsDirectiveHolderAndUse)
}

func TestTemporaryTargetUseRejectsForgedExpiredAndForeignExecution(t *testing.T) {
	// Current public scoped capability assertions replace the old named-plan
	// authority. This is assertion reuse, not additional unique coverage or
	// proof of native actors, actual fake-pool classification or Android.
	t.Run("current-public/TestScopedTemporaryTypedUseBoundsAndRejectsForgedExecution", TestScopedTemporaryTypedUseBoundsAndRejectsForgedExecution)
	t.Run("current-public/TestScopedTemporaryRejectsDNSAndProtocolProvenanceWithoutBroadening", TestScopedTemporaryRejectsDNSAndProtocolProvenanceWithoutBroadening)
	t.Run("current-public/TestScopedTemporaryCatalogReplacementAndForwardContentABARejectOldAuthority", TestScopedTemporaryCatalogReplacementAndForwardContentABARejectOldAuthority)
	t.Run("current-public/TestScopedTemporaryTypedUseFinalClockAndNativeLossCannotCommit", TestScopedTemporaryTypedUseFinalClockAndNativeLossCannotCommit)
	t.Run("current-public/TestScopedTemporaryTypedUseSQLiteRestartPreservesExactFactWithoutAuthority", TestScopedTemporaryTypedUseSQLiteRestartPreservesExactFactWithoutAuthority)
}

func TestTemporaryTargetUseWindowRetainsNewestAndDoesNotClaimEvictedReplay(t *testing.T) {
	// Current public scoped capability assertions replace the old named-plan
	// authority. This is assertion reuse, not additional unique coverage or
	// proof of native actors, actual fake-pool classification or Android.
	t.Run("current-public/TestScopedTemporaryTypedUseBoundsAndRejectsForgedExecution", TestScopedTemporaryTypedUseBoundsAndRejectsForgedExecution)
	t.Run("current-public/TestScopedTemporaryActiveCapacityAndGlobalUseNewestWindow", TestScopedTemporaryActiveCapacityAndGlobalUseNewestWindow)
}
