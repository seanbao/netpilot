package app.netpilot.android

import org.json.JSONObject

/** Full original pure-work capability, captured before native observation and checked under writer. */
internal data class AndroidPreparingStartCancellationReview(
    val hostStateVersion: AndroidHostStateVersion,
    val command: AndroidHostCommandRecord,
    val effect: AndroidHostCommandEffect,
    val stoppedCursor: AndroidTunnelSessionCursor,
    val profileID: String,
    val routingPolicySHA256: String,
)

/** Only the first, pure Start preparation may be cancelled on an already-stopped baseline. */
internal object AndroidPreparingStartCancellation {
    fun capture(current: AndroidPlatformStateAuthority): AndroidPreparingStartCancellationReview? = try {
        captureExact(current)
    } catch (_: IllegalArgumentException) { null }
      catch (_: IllegalStateException) { null }
      catch (_: org.json.JSONException) { null }

    private fun captureExact(current: AndroidPlatformStateAuthority): AndroidPreparingStartCancellationReview? {
        val session = current.tunnelSession ?: return null
        val cursor = AndroidTunnelSessionCursor(session.ref, session.revision, session.updatedAt)
        val artifact = current.host.artifactLifecycle
        val owner = current.host.lifecycleOwnership.executionOwner ?: return null
        val command = owner.command
        val effect = owner.effects.singleOrNull() ?: return null
        if (current.corruptTunnelSnapshot != null || current.permissionRequests.isNotEmpty() ||
            session.phase != AndroidTunnelSessionPhase.Stopped || current.host.tunnelPhase != AndroidTunnelSessionPhase.Stopped ||
            current.host.lifecycleOwnership.reservedStop != null ||
            artifact.phase != AndroidTunnelArtifactLifecyclePhase.Stopped || artifact.durableCursor != cursor ||
            artifact.operation != null || artifact.transitionBaseCursor != null || artifact.prepared != null ||
            artifact.desired != null || artifact.applied != null || artifact.rollback != null || artifact.cleanupOwners.isNotEmpty() ||
            command.ref.operation != AndroidHostCommandOperation.StartTunnel || command.state != AndroidHostCommandState.Running ||
            command.phase != AndroidHostCommandPhase.Preparing || command.terminalUnixMs != null || command.error != null ||
            command.resultJSON != null || command.targetSession != cursor || current.host.commands[command.ref.logicalID] != command ||
            current.host.effectHistories[command.ref.logicalID] != owner.effects ||
            effect.kind != AndroidHostCommandEffectKind.PrepareStartArtifact || effect.ordinal != 1L || effect.commandRef != command.ref ||
            effect.state !in setOf(AndroidHostCommandEffectState.Ready, AndroidHostCommandEffectState.Claimed, AndroidHostCommandEffectState.Unknown) ||
            effect.targetSession != cursor || effect.desiredSession != null || effect.desiredArtifact != null ||
            effect.appliedArtifact != null || effect.cleanupTarget != null) return null
        // This verifies SHA-256 over the ENTIRE stored canonical payload, not just selected fields.
        val policy = AndroidStartRoutingPolicyExpectation.fromCommand(command) ?: return null
        val payload = JSONObject(command.canonicalPayload)
        val profile = payload.opt("profile_id") as? String ?: return null
        if (profile.isBlank() || profile != profile.trim() || payload.opt("smart_routing") !is Boolean) return null
        return AndroidPreparingStartCancellationReview(current.hostStateVersion, command, effect, cursor, profile, policy)
    }

    fun requireExact(current: AndroidPlatformStateAuthority, reviewed: AndroidPreparingStartCancellationReview) {
        check(capture(current) == reviewed) { "original preparing Start, policy, cursor or effect claim changed" }
    }

    fun requireNativeAbsence(fence: AndroidPlatformNativeRuntimeStableStateFence) {
        val native = fence.state
        check(native.stable && native.activeReceiptKey == null && native.observedOwner == null && native.detail == null &&
            native.lifecycle in setOf(AndroidPlatformNativeRuntimeDurableLifecycle.Detached,
                AndroidPlatformNativeRuntimeDurableLifecycle.Attached, AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady)) {
            "pure Start cancellation requires exact native owner absence"
        }
    }
}
