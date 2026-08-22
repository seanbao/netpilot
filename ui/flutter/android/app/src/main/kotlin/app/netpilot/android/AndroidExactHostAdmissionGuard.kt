package app.netpilot.android

import app.netpilot.contract.v1.ExecuteRequest
import app.netpilot.contract.v1.RequestEnvelope
import app.netpilot.contract.v1.TunnelSessionCursor
import app.netpilot.contract.v1.TunnelStopReason
import java.util.concurrent.atomic.AtomicBoolean

/** A failed observation does not permit another attempt or a fresh-owner adoption. */
internal class AndroidExactHostAdmissionGuardException(message: String) : IllegalStateException(message)

/**
 * Optional, one-attempt guard for a previously reviewed Start/Stop intent.
 *
 * The caller supplies the original request, profile and complete native row; the live topology
 * port must be the current process's authoritative observer. OS identity, authorization and full
 * Core/private-data provenance remain the outer controller's responsibilities. This object is
 * neither a native capability nor an alternative Start/Stop executor.
 */
internal class AndroidExactHostAdmissionGuard(
    reviewedRequest: RequestEnvelope,
    private val reviewedProfileID: String,
    reviewedNativeState: AndroidPlatformNativeRuntimeDurableState?,
    private val topology: AndroidPlatformNativeRuntimeTopologyObservationPort?,
    private val freshProcessActivation: AndroidPlatformNativeRuntimeActivation? = null,
    private val reviewedPreparingStart: AndroidPreparingStartCancellationReview? = null,
) {
    private val reviewed = AndroidControlV1HostCommandCanonicalizer.validateMutationAdmission(reviewedRequest)
    private val expectedNative = reviewedNativeState
        ?: throw AndroidExactHostAdmissionGuardException("reviewed native state is missing")
    private val admissionNative = freshProcessActivation?.let { activation ->
        requireGuard(reviewed.execute.operationCase == ExecuteRequest.OperationCase.START_TUNNEL,
            "fresh process activation may only guard an original restore Start")
        requireGuard(expectedNative.stable && expectedNative.observedOwner == null && expectedNative.activeReceiptKey == null,
            "reviewed predecessor has native resources or an unresolved receipt")
        requireGuard(activation.changed && activation.runtimeLostReceipts == 0 && activation.previousState == expectedNative,
            "fresh process activation did not consume the exact original ownerless predecessor")
        val next = activation.state
        requireGuard(next.processEpoch != expectedNative.processEpoch && next.stable && next.observedOwner == null &&
            next.activeReceiptKey == null && next.serviceGeneration == null &&
            next.lifecycle == AndroidPlatformNativeRuntimeDurableLifecycle.Detached &&
            expectedNative.resourceRevision <= Long.MAX_VALUE - 2L &&
            next.resourceRevision == expectedNative.resourceRevision + 2L &&
            next.processStartedUnixMs >= expectedNative.updatedUnixMs && next.updatedUnixMs == next.processStartedUnixMs,
            "fresh activation is not one untouched ownerless process transition")
        next
    } ?: expectedNative
    private val attempted = AtomicBoolean(false)

    init {
        requireGuard(reviewedProfileID.isNotBlank() && reviewedProfileID == reviewedProfileID.trim(),
            "reviewed original profile is missing")
        requireGuard(expectedNative.stable && expectedNative.activeReceiptKey == null,
            "reviewed native state is not a stable owner observation")
        requireGuard(topology != null, "authoritative live native topology port is missing")
        when (reviewed.execute.operationCase) {
            ExecuteRequest.OperationCase.STOP_TUNNEL -> {
                val request = reviewed.execute.stopTunnel
                val owner = expectedNative.observedOwner
                if (reviewedPreparingStart != null) {
                    AndroidPreparingStartCancellation.requireNativeAbsence(AndroidPlatformNativeRuntimeStableStateFence(
                        expectedNative, expectedNative.updatedUnixMs, "exact:preparing-start-review"))
                    requireGuard(owner == null && reviewedPreparingStart.profileID == reviewedProfileID &&
                        reviewedPreparingStart.stoppedCursor == exactCursor(request.expectedTunnel) &&
                        request.reason == TunnelStopReason.TUNNEL_STOP_REASON_USER,
                        "original Stop does not bind the reviewed preparing Start")
                } else requireGuard(owner != null && expectedNative.lifecycle == AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady &&
                    owner.sessionCursor == exactCursor(request.expectedTunnel) && request.reason == TunnelStopReason.TUNNEL_STOP_REASON_USER,
                    "original Stop does not bind the reviewed complete native owner")
            }
            ExecuteRequest.OperationCase.START_TUNNEL -> {
                val request = reviewed.execute.startTunnel
                requireGuard(expectedNative.observedOwner == null && expectedNative.lifecycle in setOf(
                    AndroidPlatformNativeRuntimeDurableLifecycle.Detached,
                    AndroidPlatformNativeRuntimeDurableLifecycle.Attached,
                    AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady) +
                    (if (freshProcessActivation != null) setOf(AndroidPlatformNativeRuntimeDurableLifecycle.Retired) else emptySet()),
                    "guarded Start requires reviewed owner absence")
                requireGuard(request.profileId == reviewedProfileID && request.hasSmartRouting() &&
                    Regex("sha256:[0-9a-f]{64}").matches(request.expectedRoutingPolicySha256),
                    "guarded Start omitted its original parameters or routing-policy expectation")
            }
            else -> throw AndroidExactHostAdmissionGuardException("only original Start or Stop may use exact native admission")
        }
    }

    fun observeOnce(actual: AndroidValidatedHostCommand): AndroidExactHostAdmissionObservation {
        requireGuard(attempted.compareAndSet(false, true), "exact native admission attempt is already consumed")
        requireGuard(actual.ref == reviewed.ref && actual.execute == reviewed.execute &&
            actual.canonicalPayload == reviewed.canonicalPayload, "request changed after original native review")
        val live = try {
            checkNotNull(topology).observe()
        } catch (failure: Exception) {
            throw AndroidExactHostAdmissionGuardException("authoritative native topology is unavailable; no dispatch authorized")
        }
        val fence = when (live) {
            is AndroidPlatformNativeRuntimeTopologyObservation.ExactOwner -> {
                requireGuard(reviewed.execute.operationCase == ExecuteRequest.OperationCase.STOP_TUNNEL &&
                    live.owner == expectedNative.observedOwner, "native owner differs from the original Stop review")
                live.fence
            }
            is AndroidPlatformNativeRuntimeTopologyObservation.ExactNoOwner -> {
                requireGuard(reviewed.execute.operationCase == ExecuteRequest.OperationCase.START_TUNNEL || reviewedPreparingStart != null,
                    "original Stop owner is no longer observed")
                live.fence
            }
            is AndroidPlatformNativeRuntimeTopologyObservation.Unknown ->
                throw AndroidExactHostAdmissionGuardException("native owner observation is unknown; no dispatch authorized")
        }
        requireGuard(fence.state == admissionNative, "native process, service or complete state changed after review")
        return AndroidExactHostAdmissionObservation(reviewed, reviewedProfileID, expectedNative.observedOwner, fence, reviewedPreparingStart)
    }
}

/** Carries the SAME observation into the Store's existing native+Host SQL CAS. No fresh read. */
internal class AndroidExactHostAdmissionObservation internal constructor(
    private val reviewed: AndroidValidatedHostCommand,
    private val reviewedProfileID: String,
    private val originalOwner: AndroidTunnelArtifactOwner?,
    private val fence: AndroidPlatformNativeRuntimeStableStateFence,
    internal val preparingStartReview: AndroidPreparingStartCancellationReview? = null,
) {
    internal val preparingStartOwnerFree: AndroidPlatformNativeRuntimeTopologyObservation.ExactNoOwner?
        get() = preparingStartReview?.let { AndroidPlatformNativeRuntimeTopologyObservation.ExactNoOwner(fence) }

    fun rejectReplay(): Nothing = throw AndroidExactHostAdmissionGuardException(
        "guarded command already exists; query its original outcome without a new dispatch")

    fun bind(
        current: AndroidPlatformStateAuthority,
        actual: AndroidValidatedHostCommand,
        planned: AndroidPlatformStateAuthorityTransition,
    ): AndroidPlatformStateAuthorityTransition.Commit {
        requireGuard(actual.ref == reviewed.ref && actual.execute == reviewed.execute &&
            actual.canonicalPayload == reviewed.canonicalPayload, "planned request differs from its original native review")
        if (preparingStartReview != null) {
            AndroidPreparingStartCancellation.requireExact(current, preparingStartReview)
            AndroidPreparingStartCancellation.requireNativeAbsence(fence)
            requireGuard(actual.execute.operationCase == ExecuteRequest.OperationCase.STOP_TUNNEL &&
                preparingStartReview.profileID == reviewedProfileID && originalOwner == null,
                "original preparing Start review does not authorize this Stop")
        } else requireGuard(current.corruptTunnelSnapshot == null && current.host.lifecycleOwnership.executionOwner == null &&
            current.host.lifecycleOwnership.reservedStop == null && current.host.artifactLifecycle.prepared == null &&
            current.host.artifactLifecycle.desired == null &&
            current.host.artifactLifecycle.rollback == null && current.host.artifactLifecycle.cleanupOwners.isEmpty(),
            "another lifecycle obligation exists; no original-owner admission authorized")
        when (actual.execute.operationCase) {
            ExecuteRequest.OperationCase.STOP_TUNNEL -> {
                val session = current.tunnelSession
                if (preparingStartReview == null) requireGuard(session != null && session.phase == AndroidTunnelSessionPhase.Active &&
                    session.profileID == reviewedProfileID && originalOwner != null &&
                    AndroidTunnelSessionCursor(session.ref, session.revision, session.updatedAt) == originalOwner.sessionCursor &&
                    current.host.artifactLifecycle.applied == originalOwner,
                    "Host materialization differs from the original complete owner")
            }
            ExecuteRequest.OperationCase.START_TUNNEL -> {
                requireGuard(originalOwner == null && current.host.artifactLifecycle.applied == null &&
                    (current.tunnelSession == null || current.tunnelSession.phase == AndroidTunnelSessionPhase.Stopped) &&
                    actual.execute.startTunnel.profileId == reviewedProfileID,
                    "guarded restore must retain original parameters and the reviewed stopped Host")
            }
            else -> throw AndroidExactHostAdmissionGuardException("unreviewed guarded operation")
        }
        val commit = planned as? AndroidPlatformStateAuthorityTransition.Commit
            ?: throw AndroidExactHostAdmissionGuardException("guarded admission did not produce one new Host commit")
        requireGuard(commit.transaction.expectedHostStateVersion == current.hostStateVersion &&
            (commit.transaction.nativeRuntimeTopologyFence == null || commit.transaction.nativeRuntimeTopologyFence == fence),
            "planned Host or native fence differs from the original observation")
        return commit.copy(transaction = commit.transaction.copy(nativeRuntimeTopologyFence = fence))
    }
}

private fun requireGuard(condition: Boolean, message: String) {
    if (!condition) throw AndroidExactHostAdmissionGuardException(message)
}

private fun exactCursor(cursor: TunnelSessionCursor): AndroidTunnelSessionCursor = AndroidTunnelSessionCursor(
    AndroidTunnelSessionRef(cursor.ref.opaqueId, cursor.ref.generation), cursor.revision, cursor.updatedUnixMs,
)
