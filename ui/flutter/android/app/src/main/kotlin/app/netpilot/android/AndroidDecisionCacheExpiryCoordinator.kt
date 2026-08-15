package app.netpilot.android

import app.netpilot.contract.v1.ExecuteRequest
import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.ReconcileExpiredDecisionCachesRequest
import app.netpilot.contract.v1.RequestEnvelope
import app.netpilot.contract.v1.SchemaMetadata
import java.nio.charset.StandardCharsets
import java.security.MessageDigest
import java.util.UUID
import org.json.JSONObject

/** Strict Core-clocked OP122 evidence. It is maintenance state, not a user MutationRef. */
internal data class AndroidDecisionCacheExpiryEvidence(
    val profileID: String,
    val changed: Boolean,
    val expiredDecisionCount: Long,
    val stateVersion: AndroidCoreStateVersion,
    val committedUnixSeconds: Long?,
    val nextDecisionExpiryUnixSeconds: Long?,
) {
    init {
        require(
            profileID.isNotBlank() &&
                profileID == profileID.trim() &&
                profileID.length <= 256 &&
                profileID.none(Char::isISOControl),
        ) { "decision-cache expiry evidence profile ID is invalid" }
        require(expiredDecisionCount >= 0) {
            "decision-cache expiry evidence count is invalid"
        }
        require(changed == (expiredDecisionCount > 0)) {
            "decision-cache expiry evidence change flag differs from its count"
        }
        require(changed == (committedUnixSeconds != null)) {
            "decision-cache expiry evidence commit presence is inconsistent"
        }
        require(committedUnixSeconds == null || committedUnixSeconds > 0) {
            "decision-cache expiry evidence commit time is invalid"
        }
        require(nextDecisionExpiryUnixSeconds == null || nextDecisionExpiryUnixSeconds > 0) {
            "decision-cache expiry evidence next deadline is invalid"
        }
        require(
            committedUnixSeconds == null ||
                nextDecisionExpiryUnixSeconds == null ||
                nextDecisionExpiryUnixSeconds > committedUnixSeconds,
        ) { "decision-cache expiry evidence next deadline does not follow its commit" }
    }
}

internal fun interface AndroidDecisionCacheExpiryCorePort {
    fun reconcile(profileID: String): AndroidDecisionCacheExpiryEvidence
}

/** Stages the existing durable fail-closed Stop path for a live Core lineage fork. */
internal fun interface AndroidDecisionCacheExpiryFailClosedStopPort {
    fun stage(
        authoritativeCoreVersion: AndroidCoreStateVersion,
        snapshotCommandRef: AndroidHostCommandRef,
    )
}

internal fun interface AndroidRoutePlanSnapshotRefreshPort {
    fun request(profileID: String, stateVersion: AndroidCoreStateVersion): Boolean
}

internal object AndroidProductionRoutePlanSnapshotRefreshPort :
    AndroidRoutePlanSnapshotRefreshPort {
    override fun request(
        profileID: String,
        stateVersion: AndroidCoreStateVersion,
    ): Boolean = AndroidVpnProcessController.requestRoutePlanSnapshotRefresh(
        profileID,
        stateVersion,
    )
}

/** Generated-protobuf OP122 client used only by the process-owned Android maintenance graph. */
internal class AndroidControlV1DecisionCacheExpiryCorePort(
    private val core: AndroidControlV1CoreRuntimeOperations,
    private val nowMs: () -> Long = System::currentTimeMillis,
    private val requestID: () -> String = {
        "decision-cache-expiry-${UUID.randomUUID().toString().replace("-", "")}".take(64)
    },
) : AndroidDecisionCacheExpiryCorePort {
    override fun reconcile(profileID: String): AndroidDecisionCacheExpiryEvidence {
        require(profileID.isNotBlank() && profileID == profileID.trim()) {
            "decision-cache expiry profile ID is invalid"
        }
        val now = nowMs().takeIf { it > 0 }
            ?: throw IllegalStateException("decision-cache expiry clock is invalid")
        val request = RequestEnvelope.newBuilder()
            .setProtocolVersion(AndroidControlV1Dispatcher.PROTOCOL_VERSION)
            .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
            .setRequestId(requestID())
            .setDeadlineUnixMs(saturatedAdd(now, REQUEST_DEADLINE_MS))
            .setExecute(
                ExecuteRequest.newBuilder().setReconcileExpiredDecisionCaches(
                    ReconcileExpiredDecisionCachesRequest.newBuilder().setProfileId(profileID),
                ),
            )
            .build()
        val response = core.execute(request).reconcileExpiredDecisionCaches
        val committed = response.takeIf { it.hasCommittedUnixSeconds() }
            ?.committedUnixSeconds
        val next = response.takeIf { it.hasNextDecisionExpiryUnixSeconds() }
            ?.nextDecisionExpiryUnixSeconds
        return AndroidDecisionCacheExpiryEvidence(
            profileID = response.profileId,
            changed = response.changed,
            expiredDecisionCount = response.expiredDecisionCount.toLong(),
            stateVersion = AndroidCoreStateVersion.fromProto(
                response.stateVersion,
                "reconcile_expired_decision_caches.state_version",
            ),
            committedUnixSeconds = committed,
            nextDecisionExpiryUnixSeconds = next,
        )
    }

    private fun saturatedAdd(value: Long, increment: Long): Long =
        if (value > Long.MAX_VALUE - increment) Long.MAX_VALUE else value + increment

    private companion object {
        const val REQUEST_DEADLINE_MS = 30_000L
    }
}

internal enum class AndroidDecisionCacheExpiryReconcileDisposition {
    Converged,
    Retry,
}

internal data class AndroidDecisionCacheExpiryReconcileResult(
    val disposition: AndroidDecisionCacheExpiryReconcileDisposition,
    val evidence: AndroidDecisionCacheExpiryEvidence? = null,
    val snapshot: AndroidCoreRuntimeSnapshotStageResult? = null,
    val routePlanRefreshRequested: Boolean = false,
    val armedDeadlineUnixMs: Long? = null,
)

/**
 * Turns one OS timer wake into a Core expiry transaction and a lightweight RoutePlan refresh.
 *
 * The Work request is provenance only. This coordinator always re-reads current Authority, lets
 * Core choose its own wall clock, arms the next timer before requesting the active monitor's
 * atomically verified snapshot install, and reserves durable Host Stop work only for lineage fork.
 */
internal class AndroidDecisionCacheExpiryCoordinator(
    private val repository: AndroidPlatformStateRepository,
    private val core: AndroidDecisionCacheExpiryCorePort,
    private val snapshotStager: AndroidCoreRuntimeSnapshotStager,
    private val wakeScheduler: AndroidPlatformDurableRecoveryWakeScheduler,
    private val failClosedStop: AndroidDecisionCacheExpiryFailClosedStopPort,
    private val routePlanRefresh: AndroidRoutePlanSnapshotRefreshPort =
        AndroidProductionRoutePlanSnapshotRefreshPort,
    private val clock: () -> Long = System::currentTimeMillis,
) {
    fun reconcile(
        target: AndroidPlatformDecisionCacheExpiryWakeTarget? = null,
    ): AndroidDecisionCacheExpiryReconcileResult {
        val before = repository.snapshotAuthority()
        val activeBefore = before.activeSession()
        val profileID = target?.profileID ?: activeBefore?.profileID
            ?: return AndroidDecisionCacheExpiryReconcileResult(
                AndroidDecisionCacheExpiryReconcileDisposition.Converged,
            )
        val evidence = try {
            core.reconcile(profileID)
        } catch (failure: AndroidControlV1OperationException) {
            if (
                target != null &&
                failure.code == ErrorCode.ERROR_CODE_NOT_FOUND &&
                !repository.snapshotAuthority().canStillPublish(target)
            ) {
                return AndroidDecisionCacheExpiryReconcileResult(
                    AndroidDecisionCacheExpiryReconcileDisposition.Converged,
                )
            }
            throw failure
        }
        val now = clock().takeIf { it > 0 }
            ?: throw IllegalStateException("decision-cache expiry Host clock is invalid")
        val nextDeadline = evidence.nextDecisionExpiryUnixSeconds?.toUnixMilliseconds()

        // Core is the only expiry clock. If it still returns this exact deadline, enqueueing the
        // same KEEP identity while its Worker is RUNNING cannot create a successor: returning
        // success would terminalize the only obligation. This also covers a call that crosses the
        // Unix-second boundary between Core's decision and the later Android clock read.
        if (
            target != null &&
            !evidence.changed &&
            nextDeadline == target.deadlineUnixMs
        ) {
            return AndroidDecisionCacheExpiryReconcileResult(
                disposition = AndroidDecisionCacheExpiryReconcileDisposition.Retry,
                evidence = evidence,
                armedDeadlineUnixMs = target.deadlineUnixMs,
            )
        }

        val current = repository.snapshotAuthority()
        val currentActive = current.activeSession()
        if (
            target != null &&
            currentActive?.profileID != profileID &&
            current.canStillPublish(target)
        ) {
            // Core may already have committed expiry while a Start preparation still owns the
            // future session cursor, or while that cursor waits for VPN permission. Retain this
            // exact Work until the session becomes Active; only then can the ordinary snapshot
            // stager publish the native consequence. If Start terminalizes, the next retry sees an
            // unrecoverable target and converges without resurrecting it.
            return AndroidDecisionCacheExpiryReconcileResult(
                disposition = AndroidDecisionCacheExpiryReconcileDisposition.Retry,
                evidence = evidence,
                armedDeadlineUnixMs = target.deadlineUnixMs,
            )
        }
        val armed = if (nextDeadline != null) {
            val provenance = currentActive
                ?.takeIf { active -> active.profileID == profileID }
                ?.let { active ->
                    AndroidPlatformDecisionCacheExpiryWakeProvenance.Session(active.cursor)
                }
                ?: AndroidPlatformDecisionCacheExpiryWakeProvenance.CoreOnly
            wakeScheduler.armDecisionCacheExpiry(
                AndroidPlatformDecisionCacheExpiryWakeArmRequest(
                    profileID = profileID,
                    sourceStateVersion = evidence.stateVersion,
                    provenance = provenance,
                    deadlineUnixMs = nextDeadline,
                ),
            )
            nextDeadline
        } else {
            null
        }
        if (
            currentActive?.profileID == profileID &&
            !currentActive.appliedStateVersion.sameLineage(evidence.stateVersion)
        ) {
            val snapshot = snapshotStager.stage(
                AndroidCoreRuntimeSnapshotEvidence.processObservation(
                    profileID = profileID,
                    targetCoreStateVersion = evidence.stateVersion,
                    observedUnixMs = now,
                ),
            )
            if (snapshot is AndroidCoreRuntimeSnapshotStageResult.Durable) {
                failClosedStop.stage(evidence.stateVersion, snapshot.commandRef)
            }
            return AndroidDecisionCacheExpiryReconcileResult(
                disposition = AndroidDecisionCacheExpiryReconcileDisposition.Converged,
                evidence = evidence,
                snapshot = snapshot,
                armedDeadlineUnixMs = armed,
            )
        }
        val refreshRequired = currentActive?.profileID == profileID &&
            evidence.stateVersion.sameLineage(currentActive.appliedStateVersion) &&
            evidence.stateVersion.generation > currentActive.appliedStateVersion.generation
        val refreshRequested = refreshRequired && routePlanRefresh.request(
            profileID,
            evidence.stateVersion,
        )
        if (target != null && refreshRequired && !refreshRequested) {
            return AndroidDecisionCacheExpiryReconcileResult(
                disposition = AndroidDecisionCacheExpiryReconcileDisposition.Retry,
                evidence = evidence,
                routePlanRefreshRequested = false,
                armedDeadlineUnixMs = armed,
            )
        }
        return AndroidDecisionCacheExpiryReconcileResult(
            disposition = AndroidDecisionCacheExpiryReconcileDisposition.Converged,
            evidence = evidence,
            routePlanRefreshRequested = refreshRequested,
            armedDeadlineUnixMs = armed,
        )
    }

    private fun AndroidPlatformStateAuthority.activeSession(): ActiveSession? {
        val session = tunnelSession ?: return null
        if (
            corruptTunnelSnapshot != null ||
            host.tunnelPhase != AndroidTunnelSessionPhase.Active ||
            session.phase != AndroidTunnelSessionPhase.Active ||
            session.profileID.isNullOrBlank() ||
            session.configCoreStateVersion == null
        ) {
            return null
        }
        return ActiveSession(
            profileID = requireNotNull(session.profileID),
            cursor = AndroidTunnelSessionCursor(session.ref, session.revision, session.updatedAt),
            appliedStateVersion = requireNotNull(session.configCoreStateVersion),
        )
    }

    private fun AndroidPlatformStateAuthority.canStillPublish(
        target: AndroidPlatformDecisionCacheExpiryWakeTarget,
    ): Boolean {
        val targetCursor = when (val provenance = target.provenance) {
            AndroidPlatformDecisionCacheExpiryWakeProvenance.CoreOnly -> return false
            is AndroidPlatformDecisionCacheExpiryWakeProvenance.Session -> provenance.cursor
        }
        activeSession()?.let { active ->
            if (active.profileID == target.profileID) return true
        }
        val session = tunnelSession
        if (
            corruptTunnelSnapshot == null &&
            session?.profileID == target.profileID &&
            session.cursor() == targetCursor &&
            session.phase == AndroidTunnelSessionPhase.PendingPermission &&
            host.tunnelPhase == AndroidTunnelSessionPhase.PendingPermission
        ) {
            return true
        }
        return host.commands.values.any { command ->
            if (
                command.ref.operation != AndroidHostCommandOperation.StartTunnel ||
                command.state.terminal ||
                command.phase != AndroidHostCommandPhase.Preparing
            ) {
                return@any false
            }
            val preparation = host.effectHistories[command.ref.logicalID]
                .orEmpty()
                .singleOrNull { effect ->
                    effect.kind == AndroidHostCommandEffectKind.PrepareStartArtifact &&
                        effect.state == AndroidHostCommandEffectState.Claimed
                } ?: return@any false
            if (!command.matchesPendingStartProfile(target.profileID)) return@any false
            runCatching {
                AndroidPlatformHostCommandIdentityPolicy.startDesiredCursor(
                    command.ref,
                    command.targetSession,
                    preparation.updatedUnixMs,
                )
            }.getOrNull() == targetCursor
        }
    }

    private fun AndroidHostCommandRecord.matchesPendingStartProfile(profileID: String): Boolean {
        val expectedFingerprint = MessageDigest.getInstance("SHA-256")
            .digest(canonicalPayload.toByteArray(StandardCharsets.UTF_8))
            .toLowercaseHex()
            .let { digest -> "sha256:$digest" }
        if (ref.payloadFingerprint != expectedFingerprint) return false
        return runCatching {
            val payload = JSONObject(canonicalPayload)
            (payload.opt("profile_id") as? String) == profileID
        }.getOrDefault(false)
    }

    private fun AndroidTunnelSession.cursor() =
        AndroidTunnelSessionCursor(ref, revision, updatedAt)

    private fun Long.toUnixMilliseconds(): Long {
        if (this <= 0 || this > Long.MAX_VALUE / 1_000L) {
            throw IllegalStateException("decision-cache expiry deadline cannot be represented")
        }
        return this * 1_000L
    }

    private data class ActiveSession(
        val profileID: String,
        val cursor: AndroidTunnelSessionCursor,
        val appliedStateVersion: AndroidCoreStateVersion,
    )
}
