package appservice

import "testing"

func temporaryProjectionBuild(t *testing.T, f temporaryTargetAuthorityFixture, now int64) RuntimeCatalogPlanResult {
	t.Helper()
	req := f.planReq
	req.NowUnixMS = now
	return runtimeCatalogTestBuild(t, f.svc, req)
}

func TestTemporaryTargetProjectionIsAtomicWithPlansAndIndependentOfLearning(t *testing.T) {
	// Current public scoped capability assertions replace the old named-plan
	// authority. This is assertion reuse, not additional unique coverage or
	// proof of native actors, actual fake-pool classification or Android.
	t.Run("current-public/TestScopedTemporaryExecutionOpaqueReprepareOriginalExpiryAndChainABA", TestScopedTemporaryExecutionOpaqueReprepareOriginalExpiryAndChainABA)
	t.Run("current-public/TestScopedTemporaryLegacyActiveHistoryRestartNeverPublishesExecutableEntry", TestScopedTemporaryLegacyActiveHistoryRestartNeverPublishesExecutableEntry)
	t.Run("current-public/TestScopedTemporaryTargetLearningClearRetainsDirectiveHolderAndUse", TestScopedTemporaryTargetLearningClearRetainsDirectiveHolderAndUse)
	t.Run("current-public/TestScopedTemporaryConcurrentReplacementRetiresInFlightExactSlot", TestScopedTemporaryConcurrentReplacementRetiresInFlightExactSlot)
}

func TestTemporaryTargetProjectionRevokePublishesEmptyFence(t *testing.T) {
	// Current public scoped capability assertions replace the old named-plan
	// authority. This is assertion reuse, not additional unique coverage or
	// proof of native actors, actual fake-pool classification or Android.
	t.Run("current-public/TestScopedTemporaryStatusRequiresActualOpaqueInstalledHolderAndRetirementAck", TestScopedTemporaryStatusRequiresActualOpaqueInstalledHolderAndRetirementAck)
}

func TestTemporaryTargetProjectionExpiryReconcilesBeforeCache(t *testing.T) {
	// Current public scoped capability assertions replace the old named-plan
	// authority. This is assertion reuse, not additional unique coverage or
	// proof of native actors, actual fake-pool classification or Android.
	t.Run("current-public/TestScopedTemporaryExecutionOpaqueReprepareOriginalExpiryAndChainABA", TestScopedTemporaryExecutionOpaqueReprepareOriginalExpiryAndChainABA)
	t.Run("current-public/TestScopedTemporaryOriginalLifetimesExpireAtBoundaryWithoutRenewal", TestScopedTemporaryOriginalLifetimesExpireAtBoundaryWithoutRenewal)
	t.Run("current-public/TestScopedTemporaryTargetLearningClearRetainsDirectiveHolderAndUse", TestScopedTemporaryTargetLearningClearRetainsDirectiveHolderAndUse)
}

func TestTemporaryTargetProjectionNetworkUndoCannotResurrect(t *testing.T) {
	// Current public scoped capability assertions replace the old named-plan
	// authority. This is assertion reuse, not additional unique coverage or
	// proof of native actors, actual fake-pool classification or Android.
	t.Run("current-public/TestScopedTemporaryExecutionOpaqueReprepareOriginalExpiryAndChainABA", TestScopedTemporaryExecutionOpaqueReprepareOriginalExpiryAndChainABA)
	t.Run("current-public/TestScopedTemporaryCurrentSourceABAAndFailedRetirementRetry", TestScopedTemporaryCurrentSourceABAAndFailedRetirementRetry)
	t.Run("current-public/TestScopedTemporaryCatalogReplacementAndForwardContentABARejectOldAuthority", TestScopedTemporaryCatalogReplacementAndForwardContentABARejectOldAuthority)
}
