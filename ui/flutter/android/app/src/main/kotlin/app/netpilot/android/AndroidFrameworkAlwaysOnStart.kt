package app.netpilot.android

import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.ErrorOrigin

internal const val ANDROID_ALWAYS_ON_STOP_FIELD = "execute.stop_tunnel.android_always_on"

internal fun Throwable?.isAndroidManagedStopRejection(): Boolean =
    this is AndroidControlV1OperationException && origin == ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST &&
        code == ErrorCode.ERROR_CODE_FAILED_PRECONDITION && violations.any { it.field == ANDROID_ALWAYS_ON_STOP_FIELD }

internal enum class AndroidFrameworkAlwaysOnStartSource {
    SystemVpnService,
    PostUnlockFallback,
}

/** One fresh private-service wake. Android alone decides ownership at TUN establishment. */
internal data class AndroidFrameworkAlwaysOnRequest(
    val source: AndroidFrameworkAlwaysOnStartSource,
    val receivedElapsedMs: Long,
) {
    fun canStage(
        nowElapsedMs: Long,
        isAlwaysOn: () -> Boolean,
    ): Boolean = receivedElapsedMs >= 0 && nowElapsedMs >= receivedElapsedMs &&
        nowElapsedMs - receivedElapsedMs <= FRESHNESS_MS &&
        (source == AndroidFrameworkAlwaysOnStartSource.SystemVpnService || isAlwaysOn())

    private companion object {
        const val FRESHNESS_MS = 10_000L
    }
}

/** A framework wake may request a new Start only after ordinary Authority recovery found no owner. */
internal class AndroidFrameworkAlwaysOnStart(
    private val ownerFree: () -> Boolean,
    private val activeProfile: () -> AndroidSavedCoreProfile?,
    private val prepare: (AndroidTunnelArtifactRequest) -> AndroidPreparedTunnelArtifact,
    private val starter: AndroidQuickSettingsTileStartCoordinator,
    private val onSkipped: (AndroidFrameworkAlwaysOnStartSkip) -> Unit = {},
) {
    fun stage(
        baseline: AndroidQuickSettingsTileStartBaseline,
        frameworkAdmissionCurrent: () -> Boolean,
    ): String? {
        if (!ownerFree()) return skip(AndroidFrameworkAlwaysOnStartSkip.OwnerUnconfirmed)
        if (!frameworkAdmissionCurrent()) return skip(AndroidFrameworkAlwaysOnStartSkip.AdmissionChanged)
        val selected = activeProfile() ?: return skip(AndroidFrameworkAlwaysOnStartSkip.NoSavedProfile)
        if (!DIGEST.matches(selected.contentSHA256)) return skip(AndroidFrameworkAlwaysOnStartSkip.InvalidProfileProof)
        if (!frameworkAdmissionCurrent()) return skip(AndroidFrameworkAlwaysOnStartSkip.AdmissionChanged)
        val prepared = prepare(
            AndroidTunnelArtifactRequest(
                profileID = selected.id,
                minimumStateVersion = selected.stateVersion,
                smartRouting = baseline.smartRouting,
                clashPort = 0,
            ),
        )
        val policy = prepared.routingPolicySHA256 ?: return skip(AndroidFrameworkAlwaysOnStartSkip.InvalidPreparationProof)
        val smartRouting = prepared.effectiveSmartRouting ?: return skip(AndroidFrameworkAlwaysOnStartSkip.InvalidPreparationProof)
        val current = activeProfile() ?: return skip(AndroidFrameworkAlwaysOnStartSkip.NoSavedProfile)
        if (prepared.profileID != selected.id || prepared.profileContentSHA256 != selected.contentSHA256 ||
            !prepared.sourceStateVersion.covers(selected.stateVersion) ||
            current.id != selected.id || current.contentSHA256 != selected.contentSHA256 ||
            !current.stateVersion.covers(prepared.sourceStateVersion) ||
            !DIGEST.matches(prepared.configurationRevision) || !DIGEST.matches(policy)
        ) return skip(AndroidFrameworkAlwaysOnStartSkip.InvalidPreparationProof)

        // The normal durable worker recompiles the selected profile using the latest complete
        // revision. This command binds the selected YAML and canonical policy, not preview bytes.
        val result = starter.startFromFramework(baseline, selected.id, smartRouting, policy) {
            ownerFree() && frameworkAdmissionCurrent()
        }
        return (result as? AndroidQuickSettingsTileStartResult.Accepted)?.logicalID
            ?: skip(AndroidFrameworkAlwaysOnStartSkip.DurableStartRejected)
    }

    private fun skip(reason: AndroidFrameworkAlwaysOnStartSkip): Nothing? {
        onSkipped(reason)
        return null
    }

    private companion object {
        val DIGEST = Regex("sha256:[0-9a-f]{64}")
    }
}

internal enum class AndroidFrameworkAlwaysOnStartSkip(val phase: String) {
    AdmissionChanged("start_admission_changed"),
    OwnerUnconfirmed("start_native_owner_unconfirmed"),
    NoSavedProfile("start_no_saved_profile"),
    InvalidProfileProof("start_invalid_profile_proof"),
    InvalidPreparationProof("start_invalid_preparation_proof"),
    DurableStartRejected("start_durable_command_rejected"),
}

internal fun AndroidPlatformStateAuthority.ownerFreeForFrameworkAlwaysOn(): Boolean {
    if (tunnelSession != null) {
        return AndroidPlatformStoppedRuntimeRecoveryPolicy.ownerFreeStopped(this) &&
            !tunnelSession.runtimeApply.recoveryRequired
    }
    return corruptTunnelSnapshot == null &&
        host.artifactLifecycle.phase == AndroidTunnelArtifactLifecyclePhase.Empty &&
        host.lifecycleOwnership.executionOwner == null && host.lifecycleOwnership.reservedStop == null &&
        permissionRequests.isEmpty() && host.commands.values.all { it.state.terminal } &&
        host.effectHistories.values.flatten().all { it.state.terminal }
}
