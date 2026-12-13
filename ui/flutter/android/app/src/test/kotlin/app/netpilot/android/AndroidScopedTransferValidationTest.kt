package app.netpilot.android

import app.netpilot.contract.v1.*
import org.junit.Assert.*
import org.junit.Test

/** Synthetic boundary shapes, not native allowance or download proof. */
class AndroidScopedTransferValidationTest {
    private val hash = "sha256:" + "a".repeat(64)
    private val now = 1_800_000_000_000L
    private fun trial() = RuntimeEnhancementTargetTransferTrialSummary.newBuilder()
        .setIdentitySha256(hash).setDecisionTrialIdentitySha256("sha256:" + "b".repeat(64))
        .setBaselineIdentity("baseline").setCandidateIdentity("candidate")
        .setIssuedAtUnixMs(now).setValidUntilUnixMs(now + 60000).setMaxNewConnections(3)
        .setMaxConcurrentConnections(1).setDialTimeoutMs(1000).build()
    private fun history() = RuntimeEnhancementTargetTransferEvidence.newBuilder().setState("trial_issued")
        .setHistoricalOnly(true).setCreatedAtUnixMs(now).setValidUntilUnixMs(now + 300000).setTrial(trial())

    @Test fun `unknown current and issued ceiling are not zero remaining or adopted`() {
        val unknown = history().setCurrent(RuntimeEnhancementTargetTransferCurrent.newBuilder()
            .setObservedAtUnixMs(now + 1).setPermissionCurrent(false)).build()
        AndroidScopedTransferValidation.transfer(unknown)
        assertFalse(unknown.current.hasSourceCurrent())
        assertTrue(unknown.current.hasPermissionCurrent())
        assertFalse(unknown.current.hasTrial())
        assertEquals(3, unknown.trial.maxNewConnections)
        val zero = unknown.toBuilder().setCurrent(unknown.current.toBuilder().setTrial(
            RuntimeEnhancementTrialBudgetObservation.newBuilder().setIdentitySha256(hash).setObservedAtUnixMs(now + 1)
                .setUsedConnections(3).setActiveConnections(0).setRemainingConnections(0).setRetired(false))).build()
        AndroidScopedTransferValidation.transfer(zero)
        assertTrue(zero.current.trial.hasRemainingConnections())
        assertEquals(0, zero.current.trial.remainingConnections)
        assertThrows(AndroidControlV1ProviderDataException::class.java) {
            AndroidScopedTransferValidation.transfer(zero.toBuilder().setCurrent(zero.current.toBuilder()
                .setTrial(zero.current.trial.toBuilder().setRemainingConnections(3))).build())
        }
        assertThrows(AndroidControlV1ProviderDataException::class.java) {
            AndroidScopedTransferValidation.transfer(zero.toBuilder().setCurrent(zero.current.toBuilder()
                .setTrial(zero.current.trial.toBuilder().clearUsedConnections())).build())
        }
    }

    @Test fun `typical rate comparison belongs only to the actual selected candidate`() {
        val selection = RuntimeEnhancementTargetSelectionFacts.newBuilder().setRankBasis("transfer_consistency_preferred")
            .setActualAttemptLane("rank_selected").setSelectedCandidateIdentity("selected").setComparisonIdentitySha256(hash)
        val adoption = RuntimeEnhancementTargetTransferAdoption.newBuilder().setAttemptId("observed")
            .setStage("transport_closed").setCandidateIdentity("selected").setObservedAtUnixMs(now + 1)
            .addAdapterChain("proxy").setUploadBytes(100).setDownloadBytes(65536).setSelection(selection)
        AndroidScopedTransferValidation.transfer(history().addAdoptions(adoption).build())
        for (bad in listOf(adoption.clone().setCandidateIdentity("unrelated"),
            adoption.clone().setSelection(selection.clone().setActualAttemptLane("ordered_prebusiness_fallback")))) {
            assertThrows(AndroidControlV1ProviderDataException::class.java) {
                AndroidScopedTransferValidation.transfer(history().addAdoptions(bad).build())
            }
        }
    }

    @Test fun `actual fallback is separate from rank winner and cannot claim comparison adoption`() {
        val selection = RuntimeEnhancementTargetSelectionFacts.newBuilder().setRankBasis("target_transfer_preferred")
            .setActualAttemptLane("ordered_prebusiness_fallback").setSelectedCandidateIdentity("rank-winner")
        val a = RuntimeEnhancementTargetTransferAdoption.newBuilder().setAttemptId("actual-attempt")
            .setStage("adapter_return").setCandidateIdentity("actual-fallback").setObservedAtUnixMs(now + 1).setSelection(selection)
        val v = history().addAdoptions(a).build()
        AndroidScopedTransferValidation.transfer(v)
        for (bad in listOf(
            a.clone().setSelection(selection.clone().setComparisonIdentitySha256(hash)).build(),
            a.clone().setSelection(selection.clone().setActualAttemptLane("rank_selected")).build(),
            a.clone().setStage("http_completed").build(),
            a.clone().setDownloadBytes(1).build(),
        )) assertThrows(AndroidControlV1ProviderDataException::class.java) {
            AndroidScopedTransferValidation.transfer(history().addAdoptions(bad).build())
        }
    }

    @Test fun `no qualified samples still permits exact actual return facts not forged comparison`() {
        val a = RuntimeEnhancementTargetTransferAdoption.newBuilder().setAttemptId("actual-attempt")
            .setStage("transport_opened").setCandidateIdentity("baseline").setObservedAtUnixMs(now)
            .setSelection(RuntimeEnhancementTargetSelectionFacts.newBuilder().setRankBasis("original_rule_preferred")
                .setActualAttemptLane("rank_selected").setSelectedCandidateIdentity("baseline"))
        val v = RuntimeEnhancementTargetTransferEvidence.newBuilder().setState("no_qualified_samples")
            .setHistoricalOnly(true).setCreatedAtUnixMs(now).setValidUntilUnixMs(now + 300000).addAdoptions(a).build()
        AndroidScopedTransferValidation.transfer(v)
        assertThrows(AndroidControlV1ProviderDataException::class.java) {
            AndroidScopedTransferValidation.transfer(v.toBuilder().setComparisonIdentitySha256(hash).build())
        }
        assertThrows(AndroidControlV1ProviderDataException::class.java) {
            AndroidScopedTransferValidation.transfer(v.toBuilder().addAdoptions(a).build())
        }
        assertThrows(AndroidControlV1ProviderDataException::class.java) {
            AndroidScopedTransferValidation.transfer(v.toBuilder().setHistoricalOnly(false).build())
        }
    }

    @Test fun `snapshot capture time validates old facets not continuation decoding time`() {
        val budget = RuntimeEnhancementTrialBudgetObservation.newBuilder().setIdentitySha256(hash)
            .setObservedAtUnixMs(now + 1000).setUsedConnections(1).setActiveConnections(0)
            .setRemainingConnections(2).setRetired(false)
        val current = RuntimeEnhancementTargetTransferCurrent.newBuilder().setObservedAtUnixMs(now)
            .setPermissionCurrent(true).setSourceCurrent(true).setTrial(budget)
        val captured = history().setCurrent(current).build()
        AndroidScopedTransferValidation.transfer(captured, now)
        for (invalid in listOf(captured.toBuilder().setCurrent(current.clone().setObservedAtUnixMs(now + 1)).build(),
            captured.toBuilder().setCurrent(current.clone().setTrial(budget.clone().setObservedAtUnixMs(now + 1001))).build(),
            captured.toBuilder().setCurrent(current.clone().setTrial(budget.clone().setObservedAtUnixMs(now - 1001))).build(),
            captured.toBuilder().setCreatedAtUnixMs(now + 1).build())) {
            assertThrows(AndroidControlV1ProviderDataException::class.java) { AndroidScopedTransferValidation.transfer(invalid, now) }
        }
        assertThrows(AndroidControlV1ProviderDataException::class.java) { AndroidScopedTransferValidation.transfer(captured, now + 20000) }
    }
}
