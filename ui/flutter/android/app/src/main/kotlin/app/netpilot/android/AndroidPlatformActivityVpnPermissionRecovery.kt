package app.netpilot.android

/** One main-thread observation of Android's current VPN grant state. */
internal enum class AndroidActivityVpnPermissionGrantObservation {
    Granted,
    PermissionRequired,
    Unavailable,
}

/**
 * Correlation available while the foreground Activity observes an exact durable consent capability.
 *
 * [RecoveredPendingConsent] is used only when a newly attached Activity adopts a request that
 * predates that Activity and then becomes foreground; it does not prove that the dialog returned.
 * A plain resume with no exact pending request remains [None].
 */
internal enum class AndroidPlatformActivityVpnPermissionReturnEvidence {
    None,
    ExactConsentReturn,
    RecoveredPendingConsent,
}

internal sealed interface AndroidPlatformActivityVpnPermissionRecoveryDecision {
    data object SynthesizeGranted : AndroidPlatformActivityVpnPermissionRecoveryDecision

    data object SynthesizeDenied : AndroidPlatformActivityVpnPermissionRecoveryDecision

    data object AwaitExactReturn : AndroidPlatformActivityVpnPermissionRecoveryDecision

    data object RecoveryRequired : AndroidPlatformActivityVpnPermissionRecoveryDecision
}

/**
 * Fail-closed policy for a missing framework callback.
 *
 * A granted observation is globally safe because `VpnService.prepare(...) == null` is the Android
 * authority. A negative observation is terminal only after an exact consent return. Adopting a
 * pending request does not prove that its original framework dialog returned. Other observations
 * are bounded so the presentation can expose recovery-required plus Cancel instead of
 * reporting an unbounded `AwaitingCallback`. The bound counts distinct foreground observations;
 * it is deliberately not an elapsed-time deadline and makes no wall-clock recovery guarantee.
 */
internal object AndroidPlatformActivityVpnPermissionRecoveryPolicy {
    const val MAX_UNRESOLVED_FOREGROUND_OBSERVATIONS = 3

    fun decide(
        observation: AndroidActivityVpnPermissionGrantObservation,
        returnEvidence: AndroidPlatformActivityVpnPermissionReturnEvidence,
        unresolvedForegroundObservations: Int,
    ): AndroidPlatformActivityVpnPermissionRecoveryDecision {
        require(unresolvedForegroundObservations > 0) {
            "VPN permission recovery observation count must be positive"
        }
        return when {
            observation == AndroidActivityVpnPermissionGrantObservation.Granted ->
                AndroidPlatformActivityVpnPermissionRecoveryDecision.SynthesizeGranted
            observation == AndroidActivityVpnPermissionGrantObservation.PermissionRequired &&
                returnEvidence == AndroidPlatformActivityVpnPermissionReturnEvidence.ExactConsentReturn ->
                AndroidPlatformActivityVpnPermissionRecoveryDecision.SynthesizeDenied
            unresolvedForegroundObservations >= MAX_UNRESOLVED_FOREGROUND_OBSERVATIONS ->
                AndroidPlatformActivityVpnPermissionRecoveryDecision.RecoveryRequired
            else -> AndroidPlatformActivityVpnPermissionRecoveryDecision.AwaitExactReturn
        }
    }
}

internal class AndroidPlatformActivityVpnPermissionRecoveryRequiredException(
    request: AndroidActivityVpnPermissionLaunchRequest,
    observations: Int,
) : IllegalStateException(
    "VPN permission callback recovery requires user cancellation or a new exact consent result " +
        "after $observations foreground observations for request ${request.requestCode}",
)
