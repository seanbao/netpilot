package app.netpilot.android

import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.ErrorOrigin

internal sealed interface AndroidRuntimeMutationEffectResult {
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
 * The decision is made from the candidate artifact produced by the same OP109 compiler used by
 * Start/Reload. Mutation names, strategy names, DecisionCache content, and global generation gaps
 * are never treated as executable-config evidence.
 */
internal class AndroidAdaptiveRoutingEffectRouter(
    private val repository: AndroidPlatformStateRepository,
    private val coreArtifactSnapshot: AndroidCoreExecutableArtifactSnapshotPort,
    private val artifactReload: AndroidCoreRuntimeCommitStager,
    private val routePlanRefresh: AndroidRoutePlanSnapshotRefreshPort,
) {
    fun route(commit: AndroidCommittedCoreMutation): AndroidRuntimeMutationEffectResult {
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
