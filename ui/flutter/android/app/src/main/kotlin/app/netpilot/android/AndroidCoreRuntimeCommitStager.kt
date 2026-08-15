package app.netpilot.android

import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.ErrorOrigin
import app.netpilot.contract.v1.Operation
import java.nio.charset.StandardCharsets
import java.security.MessageDigest
import org.json.JSONObject

/** Durable consequence encoded inside an Android-internal Host command. */
internal data class AndroidCoreRuntimeReloadPayload(
    val coreRef: AndroidCommittedCoreMutationRef,
    val profileID: String,
    val targetCoreStateVersion: AndroidCoreStateVersion,
)

/**
 * Canonical codec for the bridge between Core's committed journal and Android's Host journal.
 *
 * The Host ref reuses Core's recovery timestamps but derives a domain-separated nonce from Core's
 * complete ref. Core and Host commands therefore cannot collide in the aggregate's logical-ID
 * namespace. The original ref remains inside the payload, so neither identity can be substituted.
 */
internal object AndroidCoreRuntimeReloadPayloadCodec {
    fun encode(payload: AndroidCoreRuntimeReloadPayload): AndroidCanonicalHostCommandPayload {
        requireValidProfile(payload.profileID)
        val ref = payload.coreRef
        val target = payload.targetCoreStateVersion
        val canonical = buildString {
            append("{\"core_mutation\":{")
            append("\"created_unix_ms\":").append(ref.createdUnixMs)
            append(",\"expires_unix_ms\":").append(ref.expiresUnixMs)
            append(",\"logical_id\":").append(goJSONString(ref.logicalID))
            append(",\"operation\":").append(goJSONString(ref.operation.name))
            append(",\"payload_fingerprint\":").append(goJSONString(ref.payloadFingerprint))
            append("},\"profile_id\":").append(goJSONString(payload.profileID))
            append(",\"target_core_state_version\":{")
            append("\"generation\":").append(target.generation)
            append(",\"lineage\":").append(goJSONString(target.lineage))
            append("}}")
        }
        val bytes = canonical.toByteArray(StandardCharsets.UTF_8)
        return AndroidCanonicalHostCommandPayload(canonical, sha256(bytes))
    }

    fun decode(command: AndroidHostCommandRecord): AndroidCoreRuntimeReloadPayload {
        if (command.ref.operation != AndroidHostCommandOperation.ReconcileCoreRuntimeMutation) {
            invalid("Core runtime reload payload belongs to a non-internal command")
        }
        val source = try {
            JSONObject(command.canonicalPayload)
        } catch (failure: Throwable) {
            throw AndroidCoreRuntimeReloadPayloadException(
                "Core runtime reload payload is not a JSON object",
                failure,
            )
        }
        if (source.keys().asSequence().toSet() != ROOT_FIELDS) {
            invalid("Core runtime reload payload has unknown or missing root fields")
        }
        val core = source.opt(CORE_MUTATION) as? JSONObject
            ?: invalid("Core runtime reload payload omitted its Core identity")
        if (core.keys().asSequence().toSet() != CORE_FIELDS) {
            invalid("Core runtime reload payload has an incomplete Core identity")
        }
        val target = source.opt(TARGET_CORE_STATE_VERSION) as? JSONObject
            ?: invalid("Core runtime reload payload omitted its target StateVersion")
        if (target.keys().asSequence().toSet() != STATE_VERSION_FIELDS) {
            invalid("Core runtime reload target StateVersion has unknown fields")
        }
        val operationName = core.strictString(CORE_OPERATION)
        val operation = try {
            Operation.valueOf(operationName)
        } catch (_: IllegalArgumentException) {
            invalid("Core runtime reload operation is unknown")
        }
        val payload = try {
            AndroidCoreRuntimeReloadPayload(
                coreRef = AndroidCommittedCoreMutationRef(
                    logicalID = core.strictString(CORE_LOGICAL_ID),
                    operation = operation,
                    payloadFingerprint = core.strictString(CORE_PAYLOAD_FINGERPRINT),
                    createdUnixMs = core.strictPositiveLong(CORE_CREATED_UNIX_MS),
                    expiresUnixMs = core.strictPositiveLong(CORE_EXPIRES_UNIX_MS),
                ),
                profileID = source.strictString(PROFILE_ID),
                targetCoreStateVersion = AndroidCoreStateVersion(
                    lineage = target.strictString(LINEAGE),
                    generation = target.strictPositiveLong(GENERATION),
                ),
            )
        } catch (failure: IllegalArgumentException) {
            throw AndroidCoreRuntimeReloadPayloadException(
                "Core runtime reload payload contains invalid durable identity",
                failure,
            )
        }
        requireValidProfile(payload.profileID)
        val canonical = encode(payload)
        if (
            canonical.canonicalJSON != command.canonicalPayload ||
            canonical.fingerprint != command.ref.payloadFingerprint ||
            command.ref.logicalID != internalLogicalID(payload.coreRef) ||
            command.ref.createdUnixMs != payload.coreRef.createdUnixMs ||
            command.ref.expiresUnixMs != payload.coreRef.expiresUnixMs
        ) {
            invalid("Core and Host runtime reload identities are not exactly bound")
        }
        return payload
    }

    fun internalLogicalID(ref: AndroidCommittedCoreMutationRef): String {
        val identity = buildString {
            append(ref.logicalID).append('\u0000')
            append(ref.operation.name).append('\u0000')
            append(ref.payloadFingerprint)
        }
        val nonce = sha256(
            "android-host-core-runtime-consequence-v1\u0000$identity"
                .toByteArray(StandardCharsets.UTF_8),
        ).take(32)
        return "m1:${ref.createdUnixMs}:${ref.expiresUnixMs}:$nonce"
    }

    private fun JSONObject.strictString(field: String): String =
        (opt(field) as? String)?.takeIf(String::isNotEmpty)
            ?: invalid("Core runtime reload $field is not a non-empty string")

    private fun JSONObject.strictPositiveLong(field: String): Long = when (val value = opt(field)) {
        is Byte -> value.toLong()
        is Short -> value.toLong()
        is Int -> value.toLong()
        is Long -> value
        else -> null
    }?.takeIf { it > 0 }
        ?: invalid("Core runtime reload $field is not a positive integer")

    private fun requireValidProfile(profileID: String) {
        if (
            profileID.isBlank() ||
            profileID.length > MAX_PROFILE_ID_LENGTH ||
            profileID != profileID.trim() ||
            profileID.any(Char::isISOControl)
        ) {
            invalid("Core runtime reload profile ID is invalid")
        }
    }

    private fun sha256(bytes: ByteArray): String = MessageDigest.getInstance("SHA-256")
        .digest(bytes)
        .toLowercaseHex()

    private fun invalid(message: String): Nothing =
        throw AndroidCoreRuntimeReloadPayloadException(message)

    private const val MAX_PROFILE_ID_LENGTH = 256
    private const val CORE_MUTATION = "core_mutation"
    private const val PROFILE_ID = "profile_id"
    private const val TARGET_CORE_STATE_VERSION = "target_core_state_version"
    private const val CORE_CREATED_UNIX_MS = "created_unix_ms"
    private const val CORE_EXPIRES_UNIX_MS = "expires_unix_ms"
    private const val CORE_LOGICAL_ID = "logical_id"
    private const val CORE_OPERATION = "operation"
    private const val CORE_PAYLOAD_FINGERPRINT = "payload_fingerprint"
    private const val GENERATION = "generation"
    private const val LINEAGE = "lineage"
    private val ROOT_FIELDS = setOf(CORE_MUTATION, PROFILE_ID, TARGET_CORE_STATE_VERSION)
    private val CORE_FIELDS = setOf(
        CORE_CREATED_UNIX_MS,
        CORE_EXPIRES_UNIX_MS,
        CORE_LOGICAL_ID,
        CORE_OPERATION,
        CORE_PAYLOAD_FINGERPRINT,
    )
    private val STATE_VERSION_FIELDS = setOf(GENERATION, LINEAGE)
}

internal class AndroidCoreRuntimeReloadPayloadException(
    message: String,
    cause: Throwable? = null,
) : IllegalArgumentException(message, cause)

internal enum class AndroidCoreRuntimeCommitNoOpReason {
    MissingProfileEvidence,
    InactiveTunnel,
    DifferentProfile,
    TargetAlreadyCovered,
}

internal sealed interface AndroidCoreRuntimeCommitStageResult {
    data class Durable(
        val commandRef: AndroidHostCommandRef,
        val committedHostStateVersion: AndroidHostStateVersion,
        val replayed: Boolean,
    ) : AndroidCoreRuntimeCommitStageResult

    data class NoOp(
        val reason: AndroidCoreRuntimeCommitNoOpReason,
    ) : AndroidCoreRuntimeCommitStageResult
}

internal fun interface AndroidCoreRuntimeCommitScheduleFailureReporter {
    fun failed(ticket: AndroidPlatformStatePostCommitWorkTicket, failure: Throwable)
}

/**
 * Synchronous Core-receipt barrier for Android's SQLite Host authority.
 *
 * The Core receipt and clock are frozen before entering the Repository transition owner. Exact-ref
 * replay, no-op classification, active materialization validation, reservation planning, and the
 * durable CAS share that owner. A wake remains an expendable post-commit hint: process-start
 * scanning and same-ref replay can re-submit the retained Ready row after a crash or rejection.
 */
internal class AndroidCoreRuntimeCommitStager(
    private val repository: AndroidPlatformStateRepository,
    private val outboxScheduler: AndroidPlatformOutboxScheduler,
    private val clock: () -> Long = System::currentTimeMillis,
    private val scheduleFailureReporter: AndroidCoreRuntimeCommitScheduleFailureReporter =
        AndroidCoreRuntimeCommitScheduleFailureReporter { _, _ -> },
) {
    fun stage(commit: AndroidCommittedCoreMutation): AndroidCoreRuntimeCommitStageResult {
        val nowUnixMs = positiveClock()
        val internalLogicalID = AndroidCoreRuntimeReloadPayloadCodec.internalLogicalID(commit.ref)
        repeat(MAX_CAS_ATTEMPTS) {
            val applied = try {
                repository.applyAuthorityTransition { current ->
                    planTransition(current, commit, internalLogicalID, nowUnixMs)
                }
            } catch (_: AndroidPlatformStateConflictException) {
                // A complete HostVersion/artifact-fence winner is re-read. An exact same-ref
                // winner becomes replay; unrelated Host progress is safely replanned.
                return@repeat
            } catch (failure: AndroidHostDurableAggregateException) {
                throw unavailable(
                    "Core committed, but another durable tunnel lifecycle command owns native convergence",
                    failure,
                )
            } catch (failure: AndroidHostLifecycleOwnershipException) {
                throw unavailable(
                    "Core committed, but another durable tunnel lifecycle command owns native convergence",
                    failure,
                )
            } catch (failure: AndroidPlatformStateBootstrapRequiredException) {
                throw failedPrecondition("Android platform authority is not bootstrapped", failure)
            } catch (failure: AndroidPlatformStateStoreCorruptException) {
                throw persistence("Android SQLite Host authority is corrupt", false, failure)
            } catch (failure: AndroidPlatformStateStoreValidationException) {
                throw persistence("Android rejected the Core runtime Host transaction", false, failure)
            } catch (failure: AndroidPlatformStateStoreException) {
                throw persistence("Android could not persist the Core runtime Host transaction", true, failure)
            } catch (failure: AndroidPlatformStateTransactionException) {
                throw persistence("Android rejected the Core runtime Host transaction", false, failure)
            }

            val existing = applied.authority.host.commands[internalLogicalID]
            if (existing != null) return durableResult(commit, applied, existing)
            if (applied.committed || applied.postCommitWork != null) {
                throw persistence(
                    "Core runtime transition committed without its exact Host consequence",
                    false,
                )
            }
            val profileID = commit.profileID
                ?: return AndroidCoreRuntimeCommitStageResult.NoOp(
                    AndroidCoreRuntimeCommitNoOpReason.MissingProfileEvidence,
                )
            return noOp(applied.authority, commit, profileID)
        }
        throw unavailable(
            "Core committed, but concurrent Host changes prevented a bounded durable reload reservation",
        )
    }

    /** Storage-neutral planner run only under [AndroidPlatformStateRepository]'s writer owner. */
    private fun planTransition(
        current: AndroidPlatformStateAuthority,
        commit: AndroidCommittedCoreMutation,
        internalLogicalID: String,
        nowUnixMs: Long,
    ): AndroidPlatformStateAuthorityTransition {
        current.host.commands[internalLogicalID]?.let { existing ->
            requireReplayIdentity(commit, existing)
            return AndroidPlatformStateAuthorityTransition.Replay(current)
        }
        val profileID = commit.profileID
            ?: return AndroidPlatformStateAuthorityTransition.Replay(current)
        val applied = classifyTarget(current, commit, profileID)
            ?: return AndroidPlatformStateAuthorityTransition.Replay(current)
        requireRecoverableIdentity(current, commit.ref, nowUnixMs)
        val payload = AndroidCoreRuntimeReloadPayloadCodec.encode(
            AndroidCoreRuntimeReloadPayload(commit.ref, profileID, commit.stateVersion),
        )
        val commandRef = AndroidHostCommandRef(
            logicalID = internalLogicalID,
            operation = AndroidHostCommandOperation.ReconcileCoreRuntimeMutation,
            payloadFingerprint = payload.fingerprint,
            createdUnixMs = commit.ref.createdUnixMs,
            expiresUnixMs = commit.ref.expiresUnixMs,
        )
        val command = AndroidHostCommandRecord(
            ref = commandRef,
            canonicalPayload = payload.canonicalJSON,
            phase = AndroidHostCommandPhase.Preparing,
            state = AndroidHostCommandState.Running,
            createdUnixMs = commandRef.createdUnixMs,
            updatedUnixMs = commandRef.createdUnixMs,
            terminalUnixMs = null,
            targetSession = applied.cursor,
        )
        return AndroidPlatformCoreRuntimeCommitAuthorityTransitionPolicy.reserve(
            current = current,
            command = command,
            applied = applied,
            prepareEffectID = AndroidPlatformHostCommandIdentityPolicy.effectID(commandRef, 1),
            nowUnixMs = nowUnixMs,
        )
    }

    private fun requireReplayIdentity(
        commit: AndroidCommittedCoreMutation,
        existing: AndroidHostCommandRecord,
    ) {
        val payload = try {
            AndroidCoreRuntimeReloadPayloadCodec.decode(existing)
        } catch (failure: AndroidCoreRuntimeReloadPayloadException) {
            throw conflict("Core mutation logical ID is bound to different Host content", failure)
        }
        if (
            payload.coreRef != commit.ref ||
            payload.targetCoreStateVersion != commit.stateVersion ||
            (commit.profileID != null && payload.profileID != commit.profileID)
        ) {
            throw conflict("Core mutation replay differs from its durable Host consequence")
        }
    }

    private fun durableResult(
        commit: AndroidCommittedCoreMutation,
        applied: AndroidPlatformStateAppliedAuthorityTransition,
        existing: AndroidHostCommandRecord,
    ): AndroidCoreRuntimeCommitStageResult.Durable {
        requireReplayIdentity(commit, existing)
        val ticket = readyTicket(applied.authority, existing.ref)
        if (applied.committed && (ticket == null || applied.postCommitWork != ticket)) {
            throw persistence(
                "Core runtime transition returned mismatched preparation work",
                false,
            )
        }
        ticket?.let(::scheduleSafely)
        return AndroidCoreRuntimeCommitStageResult.Durable(
            commandRef = existing.ref,
            committedHostStateVersion = applied.authority.host.version,
            replayed = !applied.committed,
        )
    }

    private fun noOp(
        current: AndroidPlatformStateAuthority,
        commit: AndroidCommittedCoreMutation,
        profileID: String,
    ): AndroidCoreRuntimeCommitStageResult.NoOp {
        val session = current.tunnelSession
        val reason = when {
            current.corruptTunnelSnapshot != null ||
                session == null ||
                session.phase != AndroidTunnelSessionPhase.Active ||
                current.host.tunnelPhase != AndroidTunnelSessionPhase.Active ->
                AndroidCoreRuntimeCommitNoOpReason.InactiveTunnel
            session.profileID != profileID -> AndroidCoreRuntimeCommitNoOpReason.DifferentProfile
            session.configCoreStateVersion?.covers(commit.stateVersion) == true ->
                AndroidCoreRuntimeCommitNoOpReason.TargetAlreadyCovered
            else -> throw unavailable(
                "Core committed, but the active tunnel owner is not stable enough to reserve reload",
            )
        }
        return AndroidCoreRuntimeCommitStageResult.NoOp(reason)
    }

    /** Returns exact stable applied materialization, null only for a provable no-op classification. */
    private fun classifyTarget(
        current: AndroidPlatformStateAuthority,
        commit: AndroidCommittedCoreMutation,
        profileID: String,
    ): AndroidPlatformTunnelSessionMaterialization? {
        val session = current.tunnelSession ?: return null
        if (
            current.corruptTunnelSnapshot != null ||
            session.phase != AndroidTunnelSessionPhase.Active ||
            current.host.tunnelPhase != AndroidTunnelSessionPhase.Active ||
            session.profileID != profileID
        ) {
            return null
        }
        val lifecycle = current.host.artifactLifecycle
        val owner = lifecycle.applied
        val cursor = AndroidTunnelSessionCursor(session.ref, session.revision, session.updatedAt)
        if (
            lifecycle.phase != AndroidTunnelArtifactLifecyclePhase.Stable ||
            lifecycle.durableCursor != cursor ||
            owner?.sessionCursor != cursor ||
            owner.artifact.sha256 != session.configHash ||
            owner.artifact.sourceStateVersion != session.configCoreStateVersion ||
            owner.artifact.smartRouting != session.smartRouting ||
            lifecycle.desired != null ||
            lifecycle.prepared != null ||
            lifecycle.rollback != null ||
            lifecycle.cleanupOwners.isNotEmpty() ||
            session.runtimeApply != AndroidRuntimeApplyOutcome.applied(owner.artifact.sourceStateVersion)
        ) {
            throw unavailable("Core committed, but the active tunnel has unresolved native ownership")
        }
        val appliedVersion = owner.artifact.sourceStateVersion
        if (!commit.stateVersion.sameLineage(appliedVersion)) {
            throw failedPrecondition(
                "Core committed a new StateVersion lineage; the active tunnel requires explicit Stop and Start",
            )
        }
        if (appliedVersion.generation >= commit.stateVersion.generation) return null
        return AndroidPlatformTunnelSessionMaterialization(
            cursor = cursor,
            descriptor = owner.artifact,
            config = requireNotNull(session.config),
            profileID = profileID,
            clashPort = requireNotNull(session.clashPort),
        )
    }

    private fun requireRecoverableIdentity(
        current: AndroidPlatformStateAuthority,
        ref: AndroidCommittedCoreMutationRef,
        nowUnixMs: Long,
    ) {
        if (ref.createdUnixMs <= current.dedupeFloorUnixMs) {
            throw conflict("Core mutation is older than Android's durable Host dedupe floor")
        }
        if (nowUnixMs < ref.createdUnixMs) {
            throw failedPrecondition("Core mutation creation time is still in the future")
        }
        if (nowUnixMs >= ref.expiresUnixMs) {
            throw AndroidControlV1OperationException(
                code = ErrorCode.ERROR_CODE_DEADLINE_EXCEEDED,
                origin = ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
                message = "Core committed, but its Host reload recovery window has expired",
                retryable = false,
            )
        }
    }

    private fun readyTicket(
        authority: AndroidPlatformStateAuthority,
        commandRef: AndroidHostCommandRef,
    ): AndroidPlatformStatePostCommitWorkTicket? {
        val ready = authority.host.effectHistories[commandRef.logicalID]
            .orEmpty()
            .filter { it.state == AndroidHostCommandEffectState.Ready }
        if (ready.size > 1) {
            throw persistence("Core runtime Host command contains multiple Ready effects", false)
        }
        return ready.singleOrNull()?.let { effect ->
            AndroidPlatformStatePostCommitWorkTicket(
                committedHostStateVersion = authority.host.version,
                commandRef = effect.commandRef,
                effectID = effect.effectID,
                kind = effect.kind,
            )
        }
    }

    private fun scheduleSafely(ticket: AndroidPlatformStatePostCommitWorkTicket) {
        try {
            outboxScheduler.schedule(ticket)
        } catch (failure: Throwable) {
            try {
                scheduleFailureReporter.failed(ticket, failure)
            } catch (reportFailure: Throwable) {
                if (reportFailure !== failure) failure.addSuppressed(reportFailure)
            }
        }
    }

    private fun positiveClock(): Long = try {
        clock().takeIf { it > 0 } ?: throw IllegalStateException("clock is not positive")
    } catch (failure: Throwable) {
        throw AndroidControlV1OperationException(
            code = ErrorCode.ERROR_CODE_INTERNAL,
            origin = ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
            message = "Core committed, but Android's Host clock is unavailable",
            retryable = true,
        ).also { mapped -> if (failure !== mapped) mapped.addSuppressed(failure) }
    }

    private fun conflict(message: String, cause: Throwable? = null) =
        AndroidControlV1OperationException(
            code = ErrorCode.ERROR_CODE_CONFLICT,
            origin = ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
            message = message,
            retryable = false,
        ).withCause(cause)

    private fun unavailable(message: String, cause: Throwable? = null) =
        AndroidControlV1OperationException(
            code = ErrorCode.ERROR_CODE_UNAVAILABLE,
            origin = ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
            message = message,
            retryable = true,
        ).withCause(cause)

    private fun failedPrecondition(message: String, cause: Throwable? = null) =
        AndroidControlV1OperationException(
            code = ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
            origin = ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
            message = message,
            retryable = false,
        ).withCause(cause)

    private fun persistence(message: String, retryable: Boolean, cause: Throwable? = null) =
        AndroidControlV1OperationException(
            code = ErrorCode.ERROR_CODE_PERSISTENCE_FAILED,
            origin = ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
            message = message,
            retryable = retryable,
        ).withCause(cause)

    private fun AndroidControlV1OperationException.withCause(
        cause: Throwable?,
    ): AndroidControlV1OperationException = apply {
        if (cause != null && cause !== this) addSuppressed(cause)
    }

    private companion object {
        const val MAX_CAS_ATTEMPTS = 8
    }
}

/** Pure first-CAS policy; no preference or tunnel projection is changed during reservation. */
internal object AndroidPlatformCoreRuntimeCommitAuthorityTransitionPolicy {
    fun reserve(
        current: AndroidPlatformStateAuthority,
        command: AndroidHostCommandRecord,
        applied: AndroidPlatformTunnelSessionMaterialization,
        prepareEffectID: String,
        nowUnixMs: Long,
    ): AndroidPlatformStateAuthorityTransition {
        if (
            !command.ref.operation.isCoreRuntimeReconcileOperation() ||
            command.phase != AndroidHostCommandPhase.Preparing ||
            command.state != AndroidHostCommandState.Running ||
            command.targetSession != applied.cursor ||
            command.terminalUnixMs != null ||
            command.resultJSON != null ||
            command.error != null
        ) {
            error("Core runtime reload command is not an exact preparation reservation")
        }
        val candidate = AndroidHostDurableAggregatePolicy.reserveAndEnqueue(
            aggregate = current.host,
            command = command,
            firstEffect = AndroidHostDurableEffectSpec(
                effectID = prepareEffectID,
                kind = AndroidHostCommandEffectKind.PrepareTunnelPreferencesArtifact,
                targetSession = applied.cursor,
                appliedArtifact = applied.descriptor,
            ),
            nowUnixMs = nowUnixMs,
        )
        if (!candidate.changed) return AndroidPlatformStateAuthorityTransition.Replay(current)
        val next = AndroidPlatformStateAuthority(
            host = candidate.next,
            tunnelSession = current.tunnelSession,
            corruptTunnelSnapshot = current.corruptTunnelSnapshot,
            preferences = current.preferences,
            permissionRequests = current.permissionRequests,
            dedupeFloorUnixMs = candidate.next.dedupeFloorUnixMs,
        )
        val transaction = AndroidPlatformStateAuthorityCommit(
            expectedHostStateVersion = candidate.expectedVersion,
            expectedArtifactFence = candidate.expectedArtifactFence,
            authority = next,
        )
        val effect = next.host.effectHistories[command.ref.logicalID]
            .orEmpty()
            .single { it.effectID == prepareEffectID }
        return AndroidPlatformStateAuthorityTransition.Commit(
            transaction = transaction,
            postCommitWork = AndroidPlatformStatePostCommitWorkTicket(
                committedHostStateVersion = next.host.version,
                commandRef = command.ref,
                effectID = effect.effectID,
                kind = effect.kind,
            ),
        )
    }
}
