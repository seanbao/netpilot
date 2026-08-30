package app.netpilot.android

import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.ErrorOrigin
import app.netpilot.contract.v1.Operation
import app.netpilot.contract.v1.SetSelectorGroupSelectionRequest

internal sealed interface AndroidRuntimeMutationEffectResult {
    // Core already owns the durable directive; the next active publication will reconcile it.
    data object TemporaryRouteDeferred : AndroidRuntimeMutationEffectResult

    data class ArtifactConsequence(
        val result: AndroidCoreRuntimeCommitStageResult,
    ) : AndroidRuntimeMutationEffectResult

    data class RoutePlanRefresh(
        val sourceStateVersion: AndroidCoreStateVersion,
    ) : AndroidRuntimeMutationEffectResult
}

/**
 * Routes one committed Core mutation to exactly one Host effect.
 *
 * Temporary directives and selector choices stay on the live control path.
 * For configuration mutations, the decision is made from the candidate artifact produced by the same OP109 compiler used by
 * Start/Reload. Mutation names, strategy names, DecisionCache content, and global generation gaps
 * are never treated as executable-config evidence.
 */
internal class AndroidAdaptiveRoutingEffectRouter(
    private val repository: AndroidPlatformStateRepository,
    private val coreArtifactSnapshot: AndroidCoreExecutableArtifactSnapshotPort,
    private val artifactReload: AndroidCoreRuntimeCommitStager,
    private val routePlanRefresh: AndroidRoutePlanSnapshotRefreshPort,
    private val applySelectorSelection: (AndroidTunnelSessionRef, SetSelectorGroupSelectionRequest) -> Boolean =
        AndroidVpnProcessController::applySelectorGroupSelection,
) {
    fun route(commit: AndroidCommittedCoreMutation): AndroidRuntimeMutationEffectResult {
        if (commit.operation == Operation.OPERATION_CONFIRM_ENHANCEMENT_GRANT ||
            commit.operation == Operation.OPERATION_REVOKE_ENHANCEMENT_GRANT ||
            commit.operation == Operation.OPERATION_CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE ||
            commit.operation == Operation.OPERATION_RESTORE_RUNTIME_ENHANCEMENT_TARGET_CACHE ||
            commit.operation == Operation.OPERATION_SET_RUNTIME_TARGET_TRANSFER_PAUSED ||
            commit.operation == Operation.OPERATION_SET_SELECTOR_GROUP_SELECTION ||
            commit.operation == Operation.OPERATION_APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE ||
            commit.operation == Operation.OPERATION_REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE ||
            commit.operation == Operation.OPERATION_APPLY_RUNTIME_PERSISTENT_REPAIR ||
            commit.operation == Operation.OPERATION_REVOKE_RUNTIME_PERSISTENT_REPAIR ||
            commit.operation == Operation.OPERATION_SET_RUNTIME_PERSISTENT_REPAIR_ENABLED
        ) {
            val profileID = commit.profileID ?: return AndroidRuntimeMutationEffectResult.TemporaryRouteDeferred
            val active = stableActiveMaterialization(repository.snapshotAuthority(), profileID)
                ?: return AndroidRuntimeMutationEffectResult.TemporaryRouteDeferred
            if (commit.selectorSelection != null && !commit.stateVersion.sameLineage(active.descriptor.sourceStateVersion)) {
                return AndroidRuntimeMutationEffectResult.TemporaryRouteDeferred
            }
            val selectorApplied = commit.selectorSelection?.let { applySelectorSelection(active.cursor.ref, it) } ?: true
            if (!routePlanRefresh.request(profileID, commit.stateVersion) || !selectorApplied) {
                // A publication already in flight, a replaced monitor or a stale
                // runtime read cannot undo the committed Core directive. Preserve
                // its receipt; the normal publisher reconciles current Core state.
                // OP146 independently reports pending/unavailable until installed.
                return AndroidRuntimeMutationEffectResult.TemporaryRouteDeferred
            }
            return AndroidRuntimeMutationEffectResult.RoutePlanRefresh(commit.stateVersion)
        }
        val profileID = commit.profileID
            ?: return AndroidRuntimeMutationEffectResult.ArtifactConsequence(
                artifactReload.stage(commit),
            )
        val applied = stableActiveMaterialization(
            repository.snapshotAuthority(),
            profileID,
        ) ?: return AndroidRuntimeMutationEffectResult.ArtifactConsequence(
            artifactReload.stage(commit),
        )
        val candidate = coreArtifactSnapshot.prepare(applied)
        if (
            candidate.profileID != profileID ||
            !candidate.sourceStateVersion.covers(commit.stateVersion)
        ) {
            unavailable("Core executable artifact does not cover the committed mutation")
        }
        if (stableActiveMaterialization(repository.snapshotAuthority(), profileID) != applied) {
            unavailable("active tunnel changed while classifying the committed mutation effect")
        }
        if (
            !candidate.sourceStateVersion.sameLineage(applied.descriptor.sourceStateVersion) ||
            candidate.configHash != applied.descriptor.sha256 ||
            candidate.effectiveSmartRouting != applied.descriptor.smartRouting
        ) {
            return AndroidRuntimeMutationEffectResult.ArtifactConsequence(
                artifactReload.stage(commit),
            )
        }
        if (!routePlanRefresh.request(profileID, candidate.sourceStateVersion)) {
            unavailable("RoutePlanSnapshot refresh was not admitted by the active VPN runtime")
        }
        return AndroidRuntimeMutationEffectResult.RoutePlanRefresh(
            candidate.sourceStateVersion,
        )
    }

    private fun stableActiveMaterialization(
        authority: AndroidPlatformStateAuthority,
        profileID: String,
    ): AndroidPlatformTunnelSessionMaterialization? {
        val session = authority.tunnelSession ?: return null
        val lifecycle = authority.host.artifactLifecycle
        val owner = lifecycle.applied ?: return null
        val cursor = AndroidTunnelSessionCursor(session.ref, session.revision, session.updatedAt)
        if (
            authority.corruptTunnelSnapshot != null ||
            authority.host.tunnelPhase != AndroidTunnelSessionPhase.Active ||
            session.phase != AndroidTunnelSessionPhase.Active ||
            session.profileID != profileID ||
            lifecycle.phase != AndroidTunnelArtifactLifecyclePhase.Stable ||
            lifecycle.durableCursor != cursor ||
            owner.sessionCursor != cursor ||
            owner.artifact.sha256 != session.configHash ||
            owner.artifact.sourceStateVersion != session.configCoreStateVersion ||
            owner.artifact.smartRouting != session.smartRouting ||
            lifecycle.desired != null ||
            lifecycle.prepared != null ||
            lifecycle.rollback != null ||
            lifecycle.cleanupOwners.isNotEmpty() ||
            session.runtimeApply != AndroidRuntimeApplyOutcome.applied(owner.artifact.sourceStateVersion)
        ) {
            return null
        }
        return AndroidPlatformTunnelSessionMaterialization(
            cursor = cursor,
            descriptor = owner.artifact,
            config = session.config ?: return null,
            profileID = profileID,
            clashPort = session.clashPort ?: return null,
        )
    }

    private fun unavailable(message: String): Nothing =
        throw AndroidControlV1OperationException(
            code = ErrorCode.ERROR_CODE_UNAVAILABLE,
            origin = ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
            message = message,
            retryable = true,
        )
}
