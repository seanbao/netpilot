package app.netpilot.android

import app.netpilot.contract.v1.*
import org.json.JSONObject

/**
 * Reverse proof for ONLY one new, idle, native-fenced Start or active Stop.
 * Rebuild the exact production plan from the stored canonical original request,
 * then compare the entire candidate Authority. No unrelated write can borrow
 * this route. The Store separately compares the full native row in its SQL CAS.
 */
internal object AndroidExactHostAdmissionReverseGate {
    fun accepts(
        current: AndroidPlatformStateAuthority,
        candidate: AndroidPlatformStateAuthority,
        fence: AndroidPlatformNativeRuntimeStableStateFence?,
    ): Boolean {
        val exact = fence ?: return false
        return try { acceptsExact(current, candidate, exact) }
        catch (_: IllegalArgumentException) { false }
        catch (_: IllegalStateException) { false }
        catch (_: org.json.JSONException) { false }
    }

    private fun acceptsExact(
        current: AndroidPlatformStateAuthority,
        candidate: AndroidPlatformStateAuthority,
        fence: AndroidPlatformNativeRuntimeStableStateFence,
    ): Boolean {
        AndroidPreparingStartCancellation.capture(current)?.let { reviewed ->
            return acceptsPreparingStartCancellation(current, candidate, fence, reviewed)
        }
        if (current.corruptTunnelSnapshot != null || candidate.corruptTunnelSnapshot != null ||
            current.host.lifecycleOwnership.executionOwner != null || current.host.lifecycleOwnership.reservedStop != null ||
            current.host.artifactLifecycle.prepared != null || current.host.artifactLifecycle.desired != null ||
            current.host.artifactLifecycle.rollback != null || current.host.artifactLifecycle.cleanupOwners.isNotEmpty()) return false
        val commandID = (candidate.host.commands.keys-current.host.commands.keys).singleOrNull() ?: return false
        val record = candidate.host.commands[commandID] ?: return false
        val effects = candidate.host.effectHistories[commandID] ?: return false
        val first = effects.singleOrNull() ?: return false
        val now = first.createdUnixMs
        if (record.ref.logicalID != commandID || record.ref.createdUnixMs <= current.dedupeFloorUnixMs ||
            now < record.ref.createdUnixMs || now >= record.ref.expiresUnixMs ||
            fence.observedUnixMs > now || fence.state.detail != null) return false
        val currentCursor = current.tunnelSession?.let { AndroidTunnelSessionCursor(it.ref,it.revision,it.updatedAt) }
        val version = HostStateVersion.newBuilder().setLineage(current.host.version.lineage)
            .setGeneration(current.host.version.generation).build()
        val execute = when (record.ref.operation) {
            AndroidHostCommandOperation.StartTunnel -> {
                if (current.host.artifactLifecycle.applied != null ||
                    current.tunnelSession?.phase !in setOf(null,AndroidTunnelSessionPhase.Stopped) ||
                    fence.state.observedOwner != null || fence.state.lifecycle !in setOf(
                        AndroidPlatformNativeRuntimeDurableLifecycle.Detached,
                        AndroidPlatformNativeRuntimeDurableLifecycle.Attached,
                        AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady)) return false
                val source = JSONObject(record.canonicalPayload)
                val profile = source.opt("profile_id") as? String ?: return false
                val smart = source.opt("smart_routing") as? Boolean ?: return false
                val policy = source.opt(AndroidStartRoutingPolicyExpectation.FIELD) as? String ?: return false
                if (!Regex("sha256:[0-9a-f]{64}").matches(policy)) return false
                val expected = TunnelSessionExpectation.newBuilder()
                if (currentCursor == null) expected.setAbsent(true) else expected.setSession(proto(currentCursor))
                ExecuteRequest.newBuilder().setStartTunnel(StartTunnelRequest.newBuilder().setProfileId(profile)
                    .setSmartRouting(smart).setExpectedRoutingPolicySha256(policy)
                    .setExpectedHostStateVersion(version).setExpectedTunnel(expected)).build()
            }
            AndroidHostCommandOperation.StopTunnel -> {
                val applied = current.host.artifactLifecycle.applied ?: return false
                if (current.tunnelSession?.phase != AndroidTunnelSessionPhase.Active || currentCursor != applied.sessionCursor ||
                    fence.state.lifecycle != AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady ||
                    fence.state.observedOwner != applied) return false
                ExecuteRequest.newBuilder().setStopTunnel(StopTunnelRequest.newBuilder()
                    .setExpectedTunnel(proto(applied.sessionCursor)).setExpectedHostStateVersion(version)
                    .setReason(TunnelStopReason.TUNNEL_STOP_REASON_USER)).build()
            }
            else -> return false
        }
        val envelope = RequestEnvelope.newBuilder().setRequestId("exact-native-admission-reverse")
            .setExecute(execute).setMutationRef(MutationRef.newBuilder().setLogicalId(record.ref.logicalID)
                .setOperation(if (execute.hasStartTunnel()) Operation.OPERATION_START_TUNNEL else Operation.OPERATION_STOP_TUNNEL)
                .setPayloadFingerprint(record.ref.payloadFingerprint).setCreatedUnixMs(record.ref.createdUnixMs)
                .setExpiresUnixMs(record.ref.expiresUnixMs)).build()
        val validated = AndroidControlV1HostCommandCanonicalizer.validateMutationAdmission(envelope)
        if (record.canonicalPayload != validated.canonicalPayload.canonicalJSON || record.ref != validated.ref) return false
        val original = AndroidHostCommandRecord(ref=validated.ref,canonicalPayload=validated.canonicalPayload.canonicalJSON,
            phase=AndroidHostCommandPhase.Preparing,state=AndroidHostCommandState.Running,
            createdUnixMs=validated.ref.createdUnixMs,updatedUnixMs=validated.ref.createdUnixMs,terminalUnixMs=null,targetSession=currentCursor)
        val effectID = AndroidPlatformHostCommandIdentityPolicy.effectID(validated.ref,1)
        val planned = if (execute.hasStartTunnel()) AndroidPlatformStateAuthorityTransitionPolicy.reserveStart(
            current, original, effectID, now)
        else AndroidPlatformStopAuthorityTransitionPolicy.reserveActiveStop(current,original,effectID,
            AndroidPlatformHostCommandIdentityPolicy.stoppedSuccessorCursor(validated.ref,checkNotNull(currentCursor),now),now)
        return (planned as? AndroidPlatformStateAuthorityTransition.Commit)?.transaction?.authority == candidate
    }

    /** Rebuilds the whole cancellation, including original full payload and retained claim proof. */
    private fun acceptsPreparingStartCancellation(
        current: AndroidPlatformStateAuthority,
        candidate: AndroidPlatformStateAuthority,
        fence: AndroidPlatformNativeRuntimeStableStateFence,
        reviewed: AndroidPreparingStartCancellationReview,
    ): Boolean {
        AndroidPreparingStartCancellation.requireNativeAbsence(fence)
        val commandID = (candidate.host.commands.keys - current.host.commands.keys).singleOrNull() ?: return false
        val record = candidate.host.commands[commandID] ?: return false
        if (record.ref.operation != AndroidHostCommandOperation.StopTunnel || record.ref.logicalID != commandID ||
            record.state != AndroidHostCommandState.Committed || record.phase != AndroidHostCommandPhase.Settled ||
            record.terminalUnixMs != record.updatedUnixMs || candidate.host.effectHistories[commandID] != emptyList<AndroidHostCommandEffect>()) return false
        val now = record.updatedUnixMs
        if (record.ref.createdUnixMs <= current.dedupeFloorUnixMs || now < record.ref.createdUnixMs ||
            now >= record.ref.expiresUnixMs || fence.observedUnixMs > now) return false
        val execute = ExecuteRequest.newBuilder().setStopTunnel(StopTunnelRequest.newBuilder()
            .setExpectedTunnel(proto(reviewed.stoppedCursor)).setExpectedHostStateVersion(HostStateVersion.newBuilder()
                .setLineage(current.host.version.lineage).setGeneration(current.host.version.generation))
            .setReason(TunnelStopReason.TUNNEL_STOP_REASON_USER)).build()
        val request = RequestEnvelope.newBuilder().setRequestId("exact-preparing-cancel-reverse").setExecute(execute)
            .setMutationRef(MutationRef.newBuilder().setLogicalId(record.ref.logicalID).setOperation(Operation.OPERATION_STOP_TUNNEL)
                .setCreatedUnixMs(record.ref.createdUnixMs).setExpiresUnixMs(record.ref.expiresUnixMs)
                .setPayloadFingerprint(record.ref.payloadFingerprint)).build()
        val validated = AndroidControlV1HostCommandCanonicalizer.validateMutationAdmission(request)
        if (validated.ref != record.ref || validated.canonicalPayload.canonicalJSON != record.canonicalPayload) return false
        val command = AndroidHostCommandRecord(validated.ref, validated.canonicalPayload.canonicalJSON,
            AndroidHostCommandPhase.Preparing, AndroidHostCommandState.Running,
            validated.ref.createdUnixMs, validated.ref.createdUnixMs, null, targetSession = reviewed.stoppedCursor)
        val planned = AndroidPlatformStopAuthorityTransitionPolicy.cancelPreparingStart(current, command,
            AndroidPlatformHostCommandIdentityPolicy.effectID(validated.ref, 1),
            AndroidPlatformHostCommandIdentityPolicy.stoppedSuccessorCursor(validated.ref, reviewed.stoppedCursor, now),
            reviewed, AndroidPlatformNativeRuntimeTopologyObservation.ExactNoOwner(fence), now)
        return (planned as? AndroidPlatformStateAuthorityTransition.Commit)?.transaction?.authority == candidate
    }

    private fun proto(c: AndroidTunnelSessionCursor): TunnelSessionCursor = TunnelSessionCursor.newBuilder()
        .setRef(TunnelSessionRef.newBuilder().setOpaqueId(c.ref.token).setGeneration(c.ref.generation))
        .setRevision(c.revision).setUpdatedUnixMs(c.updatedUnixMs).build()
}
