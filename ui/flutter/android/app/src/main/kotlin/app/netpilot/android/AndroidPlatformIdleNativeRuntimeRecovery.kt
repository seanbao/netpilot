package app.netpilot.android

import java.nio.charset.StandardCharsets
import java.security.MessageDigest

internal enum class AndroidPlatformIdleNativeRuntimeRecoveryNoOpReason {
    MissingRuntimeProof,
    RuntimeNotDetached,
    TunnelNotActive,
    ArtifactNotStable,
    LifecycleOwned,
    VpnPermissionRevoked,
}

internal sealed interface AndroidPlatformIdleNativeRuntimeRecoveryResult {
    data class Durable(val authority: AndroidPlatformStateAuthority) :
        AndroidPlatformIdleNativeRuntimeRecoveryResult

    data class NoOp(val reason: AndroidPlatformIdleNativeRuntimeRecoveryNoOpReason) :
        AndroidPlatformIdleNativeRuntimeRecoveryResult
}

internal class AndroidPlatformIdleNativeRuntimeRecoveryContentionException : IllegalStateException(
    "idle native runtime recovery remained eligible after repeated Authority CAS conflicts",
)

internal fun interface AndroidPlatformIdleNativeRuntimeRecoveryPort {
    fun ensureObligation(): AndroidPlatformIdleNativeRuntimeRecoveryResult
}

/**
 * Rechecked only after detached Active/Stable recovery eligibility is proven.
 *
 * Production implements this as a read-only active-VPN owner check. False means a durable
 * fail-closed Stop was staged instead; it must never claim Android VPN authorization merely to
 * observe it.
 */
internal fun interface AndroidPlatformIdleNativeRuntimePermissionFence {
    fun mayRestore(detachedFence: AndroidPlatformNativeRuntimeDetachedFence): Boolean
}

/**
 * Shared process-start/Service-pre-attach recovery boundary.
 *
 * The first owner-free pass settles a Stop retained from an older process even though Stop
 * admission already projected the session to Stopped. Idle recovery may then either stage Restore
 * or have its permission fence stage a fresh fail-closed Stop. The second owner-free pass settles
 * that fresh Stop before the caller may attach Service ownership or scan ordinary Ready work.
 */
internal fun convergeOwnerFreeStopAroundIdleRecovery(
    recovery: AndroidPlatformIdleNativeRuntimeRecoveryPort?,
    ownerFreeStopConvergence: AndroidOwnerFreeStopProcessStartConvergencePort?,
): AndroidPlatformIdleNativeRuntimeRecoveryResult {
    ownerFreeStopConvergence?.converge()
    val result = recovery?.ensureObligation()
        ?: AndroidPlatformIdleNativeRuntimeRecoveryResult.NoOp(
            AndroidPlatformIdleNativeRuntimeRecoveryNoOpReason.MissingRuntimeProof,
        )
    ownerFreeStopConvergence?.converge()
    return result
}

/** Shared process-start ordering barrier: complete durable synthesis before the Ready scan. */
internal class AndroidPlatformIdleRuntimeRecoveryReadyScanner(
    private val recovery: AndroidPlatformIdleNativeRuntimeRecoveryPort?,
    private val readyScan: () -> AndroidPlatformOutboxProcessStartScan,
    private val ownerFreeStopConvergence:
        AndroidOwnerFreeStopProcessStartConvergencePort? = null,
) {
    fun scan(): AndroidPlatformOutboxProcessStartScan {
        convergeOwnerFreeStopAroundIdleRecovery(
            recovery = recovery,
            ownerFreeStopConvergence = ownerFreeStopConvergence,
        )
        return readyScan()
    }
}

internal data class AndroidPlatformIdleNativeRuntimeRecoveryIdentity(
    val ref: AndroidHostCommandRef,
    val canonicalPayload: String,
)

/** Complete deterministic binding from a detached checkpoint and Stable session to Host identity. */
internal object AndroidPlatformIdleNativeRuntimeRecoveryIdentityPolicy {
    fun create(
        fence: AndroidPlatformNativeRuntimeDetachedFence,
        cursor: AndroidTunnelSessionCursor,
        dedupeFloorUnixMs: Long,
    ): AndroidPlatformIdleNativeRuntimeRecoveryIdentity {
        require(dedupeFloorUnixMs >= 0) { "idle recovery dedupe floor is negative" }
        val canonicalPayload = buildString {
            append("{\"detail\":null")
            append(",\"external_witness_id\":").append(goJSONString(fence.externalWitnessID))
            append(",\"lifecycle\":\"detached\"")
            append(",\"process_epoch\":").append(goJSONString(fence.processEpoch.value))
            append(",\"process_started_unix_ms\":").append(fence.processStartedUnixMs)
            append(",\"resource_revision\":").append(fence.resourceRevision)
            append(",\"runtime_updated_unix_ms\":").append(fence.updatedUnixMs)
            append(",\"service_generation\":null")
            append(",\"session\":{")
            append("\"generation\":").append(cursor.ref.generation)
            append(",\"revision\":").append(cursor.revision)
            append(",\"token\":").append(goJSONString(cursor.ref.token))
            append(",\"updated_unix_ms\":").append(cursor.updatedUnixMs)
            append("}}")
        }
        check(fence.updatedUnixMs > dedupeFloorUnixMs) {
            "detached runtime fence is not newer than the Host dedupe floor"
        }
        val created = fence.updatedUnixMs
        check(created <= Long.MAX_VALUE - RECOVERY_HORIZON_MS) {
            "idle native runtime recovery identity expires beyond Long.MAX_VALUE"
        }
        val expires = created + RECOVERY_HORIZON_MS
        val nonce = digest(
            "android-host-idle-native-runtime-recovery-id-v1",
            canonicalPayload,
        ).take(32)
        return AndroidPlatformIdleNativeRuntimeRecoveryIdentity(
            ref = AndroidHostCommandRef(
                logicalID = "m1:$created:$expires:$nonce",
                operation = AndroidHostCommandOperation.RestoreNativeRuntime,
                payloadFingerprint = "sha256:${digestBytes(canonicalPayload)}",
                createdUnixMs = created,
                expiresUnixMs = expires,
            ),
            canonicalPayload = canonicalPayload,
        )
    }

    private fun digest(domain: String, value: String): String = digestBytes("$domain\u0000$value")

    private fun digestBytes(value: String): String = MessageDigest.getInstance("SHA-256")
        .digest(value.toByteArray(StandardCharsets.UTF_8))
        .toLowercaseHex()

    private const val RECOVERY_HORIZON_MS = 30L * 24 * 60 * 60 * 1_000
}

/**
 * Synthesizes the missing write-before-dispatch obligation for an idle Active tunnel.
 *
 * This component never invokes native code and never schedules an effect directly. Its only write
 * is one complete Host/Artifact/Session CAS carrying a detached-runtime reverse fence. The caller
 * performs the ordinary Ready scan afterwards, preserving the Host outbox as the sole executor.
 */
internal class AndroidPlatformIdleNativeRuntimeRecovery(
    private val repository: AndroidPlatformStateRepository,
    private val proofStore: AndroidPlatformNativeRuntimeProofStore,
    private val currentProcessEpoch: AndroidPlatformNativeRuntimeProcessEpoch,
    private val permissionFence: AndroidPlatformIdleNativeRuntimePermissionFence =
        AndroidPlatformIdleNativeRuntimePermissionFence { true },
) : AndroidPlatformIdleNativeRuntimeRecoveryPort {
    override fun ensureObligation(): AndroidPlatformIdleNativeRuntimeRecoveryResult {
        repeat(MAX_CAS_ATTEMPTS) {
            val runtime = proofStore.readRuntime()
                ?: return noOp(AndroidPlatformIdleNativeRuntimeRecoveryNoOpReason.MissingRuntimeProof)
            val detachedFence = AndroidPlatformNativeRuntimeDetachedFence.from(
                runtime,
                currentProcessEpoch,
            ) ?: return noOp(
                AndroidPlatformIdleNativeRuntimeRecoveryNoOpReason.RuntimeNotDetached,
            )
            val observed = repository.snapshotAuthority()
            if (plan(observed, detachedFence) == null) {
                return classifyNoOp(observed)
            }
            if (!permissionFence.mayRestore(detachedFence)) {
                return noOp(AndroidPlatformIdleNativeRuntimeRecoveryNoOpReason.VpnPermissionRevoked)
            }
            try {
                val applied = repository.applyAuthorityTransition { current ->
                    plan(current, detachedFence)?.let { transaction ->
                        AndroidPlatformStateAuthorityTransition.Commit(
                            transaction = transaction,
                            postCommitWork = null,
                        )
                    } ?: AndroidPlatformStateAuthorityTransition.Replay(current)
                }
                if (!applied.committed) return classifyNoOp(applied.authority)
                return AndroidPlatformIdleNativeRuntimeRecoveryResult.Durable(applied.authority)
            } catch (_: AndroidPlatformStateConflictException) {
                // Either Host advanced or the exact detached row changed (for example Service
                // attached first). Re-read both authorities and classify the winner.
            }
        }
        val runtime = proofStore.readRuntime()
            ?: return noOp(AndroidPlatformIdleNativeRuntimeRecoveryNoOpReason.MissingRuntimeProof)
        val detachedFence = AndroidPlatformNativeRuntimeDetachedFence.from(
            runtime,
            currentProcessEpoch,
        ) ?: return noOp(AndroidPlatformIdleNativeRuntimeRecoveryNoOpReason.RuntimeNotDetached)
        val classified = repository.applyAuthorityTransition { current ->
            if (plan(current, detachedFence) != null) {
                throw AndroidPlatformIdleNativeRuntimeRecoveryContentionException()
            }
            AndroidPlatformStateAuthorityTransition.Replay(current)
        }
        return classifyNoOp(classified.authority)
    }

    private fun plan(
        current: AndroidPlatformStateAuthority,
        detachedFence: AndroidPlatformNativeRuntimeDetachedFence,
    ): AndroidPlatformStateAuthorityCommit? {
        val session = current.tunnelSession
            ?.takeIf { it.phase == AndroidTunnelSessionPhase.Active }
            ?: return null
        val lifecycle = current.host.artifactLifecycle
        if (lifecycle.phase != AndroidTunnelArtifactLifecyclePhase.Stable) return null
        if (
            current.host.lifecycleOwnership.executionOwner != null ||
            current.host.lifecycleOwnership.reservedStop != null
        ) {
            return null
        }
        val appliedOwner = lifecycle.applied ?: return null
        val currentCursor = session.cursor()
        if (appliedOwner.sessionCursor != currentCursor) return null

        val identity = AndroidPlatformIdleNativeRuntimeRecoveryIdentityPolicy.create(
            detachedFence,
            currentCursor,
            current.dedupeFloorUnixMs,
        )
        val commandRef = identity.ref
        val desiredCursor = AndroidPlatformHostCommandIdentityPolicy.runtimeRecoveryDesiredCursor(
            command = commandRef,
            current = currentCursor,
            nowUnixMs = maxOf(detachedFence.updatedUnixMs, currentCursor.updatedUnixMs + 1),
        )
        val command = AndroidHostCommandRecord(
            ref = commandRef,
            canonicalPayload = identity.canonicalPayload,
            phase = AndroidHostCommandPhase.Dispatched,
            state = AndroidHostCommandState.Running,
            createdUnixMs = commandRef.createdUnixMs,
            updatedUnixMs = commandRef.createdUnixMs,
            terminalUnixMs = null,
            // The command expectation remains the historical Stable owner. The effect carries the
            // replacement desired cursor and lifecycle validation binds both.
            targetSession = currentCursor,
        )
        val candidate = AndroidHostDurableAggregatePolicy.reserveAndEnqueue(
            aggregate = current.host,
            command = command,
            firstEffect = AndroidHostDurableEffectSpec(
                effectID = AndroidPlatformHostCommandIdentityPolicy.effectID(commandRef, 1),
                kind = AndroidHostCommandEffectKind.StartNativeTunnel,
                targetSession = currentCursor,
                desiredSession = desiredCursor,
                desiredArtifact = appliedOwner.artifact,
            ),
            nowUnixMs = maxOf(commandRef.createdUnixMs, desiredCursor.updatedUnixMs),
        )
        if (!candidate.changed) return null

        val applied = session.materialization(currentCursor, appliedOwner.artifact)
        val desired = session.materialization(desiredCursor, appliedOwner.artifact)
        val projection = AndroidPlatformTunnelSessionTransitionPolicy.runtimeRecoveryDesired(
            current = AndroidPlatformTunnelSessionProjection(
                hostStateVersion = current.host.version,
                tunnelSession = session,
                corruptTunnelSnapshot = current.corruptTunnelSnapshot,
            ),
            committedHostStateVersion = candidate.next.version,
            applied = applied,
            desired = desired,
        )
        val next = AndroidPlatformStateAuthority(
            host = candidate.next,
            tunnelSession = projection.tunnelSession,
            corruptTunnelSnapshot = projection.corruptTunnelSnapshot,
            preferences = current.preferences,
            permissionRequests = current.permissionRequests,
            dedupeFloorUnixMs = candidate.next.dedupeFloorUnixMs,
        )
        return AndroidPlatformStateAuthorityCommit(
            expectedHostStateVersion = current.host.version,
            expectedArtifactFence = AndroidTunnelArtifactLifecycle.ownerFence(lifecycle),
            authority = next,
            nativeRuntimeDetachedFence = detachedFence,
        )
    }

    private fun classifyNoOp(
        current: AndroidPlatformStateAuthority,
    ): AndroidPlatformIdleNativeRuntimeRecoveryResult.NoOp = noOp(
        when {
            current.tunnelSession?.phase != AndroidTunnelSessionPhase.Active ->
                AndroidPlatformIdleNativeRuntimeRecoveryNoOpReason.TunnelNotActive
            current.host.artifactLifecycle.phase != AndroidTunnelArtifactLifecyclePhase.Stable ->
                AndroidPlatformIdleNativeRuntimeRecoveryNoOpReason.ArtifactNotStable
            current.host.lifecycleOwnership.executionOwner != null ||
                current.host.lifecycleOwnership.reservedStop != null ->
                AndroidPlatformIdleNativeRuntimeRecoveryNoOpReason.LifecycleOwned
            else -> AndroidPlatformIdleNativeRuntimeRecoveryNoOpReason.ArtifactNotStable
        },
    )

    private fun AndroidTunnelSession.materialization(
        cursor: AndroidTunnelSessionCursor,
        descriptor: AndroidTunnelArtifactDescriptor,
    ): AndroidPlatformTunnelSessionMaterialization = AndroidPlatformTunnelSessionMaterialization(
        cursor = cursor,
        descriptor = descriptor,
        config = requireNotNull(config),
        profileID = requireNotNull(profileID),
        clashPort = requireNotNull(clashPort),
    )

    private fun AndroidTunnelSession.cursor() = AndroidTunnelSessionCursor(ref, revision, updatedAt)

    private fun noOp(reason: AndroidPlatformIdleNativeRuntimeRecoveryNoOpReason) =
        AndroidPlatformIdleNativeRuntimeRecoveryResult.NoOp(reason)

    private companion object {
        const val MAX_CAS_ATTEMPTS = 4
    }
}
