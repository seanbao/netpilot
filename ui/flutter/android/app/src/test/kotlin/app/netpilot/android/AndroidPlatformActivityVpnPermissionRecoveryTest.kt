package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Test

class AndroidPlatformActivityVpnPermissionRecoveryTest {
    @Test
    fun `granted framework observation recovers without return inference`() {
        assertEquals(
            AndroidPlatformActivityVpnPermissionRecoveryDecision.SynthesizeGranted,
            decide(
                observation = AndroidActivityVpnPermissionGrantObservation.Granted,
                evidence = AndroidPlatformActivityVpnPermissionReturnEvidence.None,
                observations = 1,
            ),
        )
    }

    @Test
    fun `negative observation requires an exact consent return`() {
        assertEquals(
            AndroidPlatformActivityVpnPermissionRecoveryDecision.AwaitExactReturn,
            decide(
                observation = AndroidActivityVpnPermissionGrantObservation.PermissionRequired,
                evidence = AndroidPlatformActivityVpnPermissionReturnEvidence.None,
                observations = 1,
            ),
        )
        assertEquals(
            AndroidPlatformActivityVpnPermissionRecoveryDecision.SynthesizeDenied,
            decide(
                observation = AndroidActivityVpnPermissionGrantObservation.PermissionRequired,
                evidence = AndroidPlatformActivityVpnPermissionReturnEvidence.ExactConsentReturn,
                observations = 1,
            ),
        )
    }

    @Test
    fun `adopted pending consent waits for a real result then exposes bounded recovery`() {
        val limit =
            AndroidPlatformActivityVpnPermissionRecoveryPolicy
                .MAX_UNRESOLVED_FOREGROUND_OBSERVATIONS
        for (observations in 1 until limit) {
            assertEquals(
                AndroidPlatformActivityVpnPermissionRecoveryDecision.AwaitExactReturn,
                decide(
                    observation = AndroidActivityVpnPermissionGrantObservation.PermissionRequired,
                    evidence = AndroidPlatformActivityVpnPermissionReturnEvidence.RecoveredPendingConsent,
                    observations = observations,
                ),
            )
        }
        assertEquals(
            AndroidPlatformActivityVpnPermissionRecoveryDecision.RecoveryRequired,
            decide(
                observation = AndroidActivityVpnPermissionGrantObservation.PermissionRequired,
                evidence = AndroidPlatformActivityVpnPermissionReturnEvidence.RecoveredPendingConsent,
                observations = limit,
            ),
        )
    }

    @Test
    fun `ordinary resumes become recovery required at the bounded observation limit`() {
        val limit =
            AndroidPlatformActivityVpnPermissionRecoveryPolicy
                .MAX_UNRESOLVED_FOREGROUND_OBSERVATIONS
        for (observations in 1 until limit) {
            assertEquals(
                AndroidPlatformActivityVpnPermissionRecoveryDecision.AwaitExactReturn,
                decide(
                    observation = AndroidActivityVpnPermissionGrantObservation.Unavailable,
                    evidence = AndroidPlatformActivityVpnPermissionReturnEvidence.None,
                    observations = observations,
                ),
            )
        }
        assertEquals(
            AndroidPlatformActivityVpnPermissionRecoveryDecision.RecoveryRequired,
            decide(
                observation = AndroidActivityVpnPermissionGrantObservation.Unavailable,
                evidence = AndroidPlatformActivityVpnPermissionReturnEvidence.None,
                observations = limit,
            ),
        )
    }

    private fun decide(
        observation: AndroidActivityVpnPermissionGrantObservation,
        evidence: AndroidPlatformActivityVpnPermissionReturnEvidence,
        observations: Int,
    ) = AndroidPlatformActivityVpnPermissionRecoveryPolicy.decide(
        observation = observation,
        returnEvidence = evidence,
        unresolvedForegroundObservations = observations,
    )
}
