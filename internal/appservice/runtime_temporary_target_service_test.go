package appservice

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

func (f temporaryTargetAuthorityFixture) readTemporary(t *testing.T) RuntimeTemporaryTargetRouteReadResult {
	t.Helper()
	result, err := f.svc.readRuntimeTemporaryTargetRoute(context.Background(), RuntimeTemporaryTargetRouteReadRequest{ProfileID: f.request.ProfileID, Target: &f.request.Observation.Target}, func() time.Time { return time.UnixMilli(f.now) })
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func (f temporaryTargetAuthorityFixture) previewTemporary(t *testing.T) RuntimeTemporaryTargetRoutePreview {
	t.Helper()
	read := f.readTemporary(t)
	result, err := f.svc.previewRuntimeTemporaryTargetRoute(context.Background(), RuntimeTemporaryTargetRoutePreviewRequest{Context: f.request, ExpectedSlotRevision: read.SlotRevision,
		SelectedPath: &model.PathRef{Type: "direct"}, DurationSeconds: 300}, f.reader, func() time.Time { return time.UnixMilli(f.now) })
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func (f temporaryTargetAuthorityFixture) applyTemporary(t *testing.T, preview RuntimeTemporaryTargetRoutePreview, nonce int) (CoreMutationExecuteRequest, *CoreMutationOutcome) {
	t.Helper()
	command := mutationRequestForTest(t, time.UnixMilli(f.now), nonce, CoreMutationApplyRuntimeTemporaryTargetRoute,
		applyRuntimeTemporaryTargetMutationPayload{ProfileID: preview.ProfileID, PreviewID: preview.PreviewID, PreviewSHA256: preview.PreviewSHA256, ExpectedSlotRevision: preview.SlotRevision})
	return command, executeMutationForTest(t, f.svc, command, time.UnixMilli(f.now))
}

func TestTemporaryTargetPreviewIsReadOnlyAndDoesNotClaimVerification(t *testing.T) {
	// Current public scoped capability assertions replace the old named-plan
	// authority. This is assertion reuse, not additional unique coverage or
	// proof of native actors, actual fake-pool classification or Android.
	t.Run("current-public/TestScopedTemporaryPublicPreviewApplyReplayRevokeAndIndependentLifetime", TestScopedTemporaryPublicPreviewApplyReplayRevokeAndIndependentLifetime)
	t.Run("current-public/TestScopedTemporaryPreviewDetachesRequestAndDisplayPointers", TestScopedTemporaryPreviewDetachesRequestAndDisplayPointers)
}

func TestTemporaryTargetApplyReplayRevokePreservesRulesAndLearning(t *testing.T) {
	// Current public scoped capability assertions replace the old named-plan
	// authority. This is assertion reuse, not additional unique coverage or
	// proof of native actors, actual fake-pool classification or Android.
	t.Run("current-public/TestScopedTemporaryPublicPreviewApplyReplayRevokeAndIndependentLifetime", TestScopedTemporaryPublicPreviewApplyReplayRevokeAndIndependentLifetime)
}

func TestTemporaryTargetApplyRejectsExpiredChangedOrLostReview(t *testing.T) {
	// Current public scoped capability assertions replace the old named-plan
	// authority. This is assertion reuse, not additional unique coverage or
	// proof of native actors, actual fake-pool classification or Android.
	t.Run("current-public/TestScopedTemporaryFinalNativeDeadlineCancelAndSQLiteExactRetry", TestScopedTemporaryFinalNativeDeadlineCancelAndSQLiteExactRetry)
}

func TestTemporaryTargetExpiryAndConfigurationUndoCannotReviveRecord(t *testing.T) {
	// Current public scoped capability assertions replace the old named-plan
	// authority. This is assertion reuse, not additional unique coverage or
	// proof of native actors, actual fake-pool classification or Android.
	t.Run("current-public/TestScopedTemporaryExecutionOpaqueReprepareOriginalExpiryAndChainABA", TestScopedTemporaryExecutionOpaqueReprepareOriginalExpiryAndChainABA)
	t.Run("current-public/TestScopedTemporaryOriginalLifetimesExpireAtBoundaryWithoutRenewal", TestScopedTemporaryOriginalLifetimesExpireAtBoundaryWithoutRenewal)
	t.Run("current-public/TestScopedTemporaryConfigurationEditUndoAndConcurrentPrepareCannotRevive", TestScopedTemporaryConfigurationEditUndoAndConcurrentPrepareCannotRevive)
	t.Run("current-public/TestScopedTemporaryCurrentSourceABAAndFailedRetirementRetry", TestScopedTemporaryCurrentSourceABAAndFailedRetirementRetry)
}

func TestTemporaryTargetSQLite17PersistsAtomicOutcomeWithoutPreviewCapability(t *testing.T) {
	// Current public scoped capability assertions replace the old named-plan
	// authority. This is assertion reuse, not additional unique coverage or
	// proof of native actors, actual fake-pool classification or Android.
	t.Run("current-public/TestScopedTemporarySQLiteInertRecordAndQuerySurviveRestart", TestScopedTemporarySQLiteInertRecordAndQuerySurviveRestart)
}

func TestTemporaryTargetSchema16MigrationPreservesPayloadAndDoesNotInventRoutes(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer newServiceWithStore(store).Close()
	_, _ = runtimeTargetTestService(t, store)
	db := store.coreState.history.db
	preparePreEnhancementMigrationFixture(t, db)
	var before, after []byte
	if err := db.QueryRow("SELECT payload FROM core_business_state WHERE singleton=1").Scan(&before); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE core_state_meta SET state_schema=16 WHERE singleton=1"); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.coreState.Load()
	if err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT payload FROM core_business_state WHERE singleton=1").Scan(&after); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, preEnhancementMigrationProjection(t, db, after)) || loaded.state.RuntimeTemporaryTargetRoutes != nil {
		t.Fatal("migration changed existing payload or created active permission")
	}
}

func TestTemporaryTargetJournalReceiptBoundAtMaximumCounters(t *testing.T) {
	value := runtimeTemporaryTargetMutationReceipt{RecordID: "ttr1:" + strings.Repeat("f", 32), Revision: math.MaxUint64, Epoch: math.MaxUint64,
		RecordSHA256: "sha256:" + strings.Repeat("f", 64), SlotRevision: "sha256:" + strings.Repeat("f", 64), ExpiresAtUnixMS: math.MaxInt64, State: RuntimeTemporaryTargetInvalidated}
	encoded, err := json.Marshal(value)
	if err != nil || len(encoded) > 512 {
		t.Fatalf("receipt is %d bytes: %v", len(encoded), err)
	}
	if _, err := decodeRuntimeTemporaryTargetMutationReceipt(encoded); err != nil {
		t.Fatal(err)
	}
}

func TestTemporaryTargetRepeatedReplacementKeepsOneActiveAndBoundedHistory(t *testing.T) {
	// Current public scoped capability assertions replace the old named-plan
	// authority. This is assertion reuse, not additional unique coverage or
	// proof of native actors, actual fake-pool classification or Android.
	t.Run("current-public/TestScopedTemporaryRepeatedReplacementExactCASAndBoundedTombstones", TestScopedTemporaryRepeatedReplacementExactCASAndBoundedTombstones)
	t.Run("current-public/TestScopedTemporaryActiveCapacityAndGlobalUseNewestWindow", TestScopedTemporaryActiveCapacityAndGlobalUseNewestWindow)
}

func TestTemporaryTargetClearLearningPreservesDirectiveAndExpiry(t *testing.T) {
	// Current public scoped capability assertions replace the old named-plan
	// authority. This is assertion reuse, not additional unique coverage or
	// proof of native actors, actual fake-pool classification or Android.
	t.Run("current-public/TestScopedTemporaryTypedUseDedupRetryLongFlowAndNoLearning", TestScopedTemporaryTypedUseDedupRetryLongFlowAndNoLearning)
	t.Run("current-public/TestScopedTemporaryTargetLearningClearRetainsDirectiveHolderAndUse", TestScopedTemporaryTargetLearningClearRetainsDirectiveHolderAndUse)
	t.Run("current-public/TestScopedTemporaryOriginalLifetimesExpireAtBoundaryWithoutRenewal", TestScopedTemporaryOriginalLifetimesExpireAtBoundaryWithoutRenewal)
}

func TestTemporaryTargetSQLiteFailureCannotCommitReceiptWithoutDirective(t *testing.T) {
	// Current public scoped capability assertions replace the old named-plan
	// authority. This is assertion reuse, not additional unique coverage or
	// proof of native actors, actual fake-pool classification or Android.
	t.Run("current-public/TestScopedTemporaryFinalNativeDeadlineCancelAndSQLiteExactRetry", TestScopedTemporaryFinalNativeDeadlineCancelAndSQLiteExactRetry)
}

func TestTemporaryTargetPreviewDeadlineRecheckedBeforeTerminalCommit(t *testing.T) {
	// Current public scoped capability assertions replace the old named-plan
	// authority. This is assertion reuse, not additional unique coverage or
	// proof of native actors, actual fake-pool classification or Android.
	t.Run("current-public/TestScopedTemporaryFinalNativeDeadlineCancelAndSQLiteExactRetry", TestScopedTemporaryFinalNativeDeadlineCancelAndSQLiteExactRetry)
	t.Run("current-public/TestScopedTemporaryNativeValidationClockCrossingCannotExtendCapture", TestScopedTemporaryNativeValidationClockCrossingCannotExtendCapture)
}
