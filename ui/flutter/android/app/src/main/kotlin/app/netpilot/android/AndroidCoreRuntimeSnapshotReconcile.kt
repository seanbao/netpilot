package app.netpilot.android

import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.ErrorOrigin
import app.netpilot.contract.v1.ExecuteRequest
import app.netpilot.contract.v1.HostStateVersion
import app.netpilot.contract.v1.StopTunnelRequest
import app.netpilot.contract.v1.TunnelSessionCursor
import app.netpilot.contract.v1.TunnelSessionRef
import app.netpilot.contract.v1.TunnelStopReason
import java.nio.charset.StandardCharsets
import java.security.MessageDigest
import org.json.JSONObject

internal enum class AndroidCoreRuntimeSnapshotEvidenceOrigin(val wireValue: String) {
    CoreTransition("core_transition"),
    ProcessObservation("process_observation"),
    ;

    companion object {
        fun parse(value: String): AndroidCoreRuntimeSnapshotEvidenceOrigin =
            entries.singleOrNull { it.wireValue == value }
                ?: throw AndroidCoreRuntimeSnapshotPayloadException("snapshot evidence origin is unknown")
    }
}

/** Evidence captured outside Host; the time is part of identity and is never regenerated. */
internal data class AndroidCoreRuntimeSnapshotEvidence(
    val origin: AndroidCoreRuntimeSnapshotEvidenceOrigin,
    val evidenceUnixMs: Long,
    val profileID: String,
    val targetCoreStateVersion: AndroidCoreStateVersion,
) {
    init {
        require(evidenceUnixMs > 0) { "snapshot evidence time must be positive" }
        requireValidSnapshotProfile(profileID)
    }

    companion object {
        fun coreTransition(
            profileID: String,
            targetCoreStateVersion: AndroidCoreStateVersion,
            committedUnixSeconds: Long,
        ) = AndroidCoreRuntimeSnapshotEvidence(
            origin = AndroidCoreRuntimeSnapshotEvidenceOrigin.CoreTransition,
            evidenceUnixMs = secondsToExactMillis(committedUnixSeconds, "committed_unix_seconds"),
            profileID = profileID,
            targetCoreStateVersion = targetCoreStateVersion,
        )

        fun processObservation(
            profileID: String,
            targetCoreStateVersion: AndroidCoreStateVersion,
            observedUnixMs: Long,
        ) = AndroidCoreRuntimeSnapshotEvidence(
            origin = AndroidCoreRuntimeSnapshotEvidenceOrigin.ProcessObservation,
            evidenceUnixMs = observedUnixMs,
            profileID = profileID,
            targetCoreStateVersion = targetCoreStateVersion,
        )

        private fun secondsToExactMillis(seconds: Long, field: String): Long {
            if (seconds <= 0 || seconds > Long.MAX_VALUE / 1_000L) {
                throw AndroidCoreRuntimeSnapshotPayloadException("$field cannot be represented as positive Host milliseconds")
            }
            return seconds * 1_000L
        }
    }
}

internal data class AndroidCoreRuntimeSnapshotReloadPayload(
    val evidence: AndroidCoreRuntimeSnapshotEvidence,
    /** Host-local admission clock used only for ref/floor/retention semantics. */
    val hostAdmissionUnixMs: Long,
    val activeSession: AndroidTunnelSessionCursor,
) {
    init {
        require(hostAdmissionUnixMs > 0) { "snapshot Host admission time must be positive" }
    }
}

/** Strict canonical identity shared by direct transition receipts and recovery observations. */
internal object AndroidCoreRuntimeSnapshotReloadPayloadCodec {
    fun encode(payload: AndroidCoreRuntimeSnapshotReloadPayload): AndroidCanonicalHostCommandPayload {
        validate(payload)
        val evidence = payload.evidence
        val target = evidence.targetCoreStateVersion
        val session = payload.activeSession
        val canonical = buildString {
            append("{\"active_session\":{")
            append("\"generation\":").append(session.ref.generation)
            append(",\"revision\":").append(session.revision)
            append(",\"token\":").append(goJSONString(session.ref.token))
            append(",\"updated_unix_ms\":").append(session.updatedUnixMs)
            append("},\"evidence\":{")
            append("\"origin\":").append(goJSONString(evidence.origin.wireValue))
            append(",\"unix_ms\":").append(evidence.evidenceUnixMs)
            append("},\"host_admission_unix_ms\":").append(payload.hostAdmissionUnixMs)
            append(",\"profile_id\":").append(goJSONString(evidence.profileID))
            append(",\"target_core_state_version\":{")
            append("\"generation\":").append(target.generation)
            append(",\"lineage\":").append(goJSONString(target.lineage))
            append("}}")
        }
        return AndroidCanonicalHostCommandPayload(
            canonicalJSON = canonical,
            sha256 = sha256(canonical.toByteArray(StandardCharsets.UTF_8)),
        )
    }

    fun command(payload: AndroidCoreRuntimeSnapshotReloadPayload): AndroidHostCommandRecord {
        val encoded = encode(payload)
        val created = payload.hostAdmissionUnixMs
        if (created > Long.MAX_VALUE - AndroidPlatformStateCanonicalPolicy.HOST_COMMAND_RETENTION_MS) {
            invalid("snapshot Host recovery window overflows")
        }
        val expires = created + AndroidPlatformStateCanonicalPolicy.HOST_COMMAND_RETENTION_MS
        val ref = AndroidHostCommandRef(
            logicalID = internalLogicalID(created, expires, encoded.canonicalJSON),
            operation = AndroidHostCommandOperation.ReconcileCoreRuntimeSnapshot,
            payloadFingerprint = encoded.fingerprint,
            createdUnixMs = created,
            expiresUnixMs = expires,
        )
        return AndroidHostCommandRecord(
            ref = ref,
            canonicalPayload = encoded.canonicalJSON,
            phase = AndroidHostCommandPhase.Preparing,
            state = AndroidHostCommandState.Running,
            createdUnixMs = created,
            updatedUnixMs = created,
            terminalUnixMs = null,
            targetSession = payload.activeSession,
        )
    }

    fun decode(command: AndroidHostCommandRecord): AndroidCoreRuntimeSnapshotReloadPayload {
        if (command.ref.operation != AndroidHostCommandOperation.ReconcileCoreRuntimeSnapshot) {
            invalid("snapshot payload belongs to another Host operation")
        }
        val root = try {
            JSONObject(command.canonicalPayload)
        } catch (failure: Throwable) {
            throw AndroidCoreRuntimeSnapshotPayloadException("snapshot payload is not a JSON object", failure)
        }
        root.requireFields(ROOT_FIELDS, "snapshot payload")
        val evidenceObject = root.strictObject("evidence")
        evidenceObject.requireFields(EVIDENCE_FIELDS, "snapshot evidence")
        val sessionObject = root.strictObject("active_session")
        sessionObject.requireFields(SESSION_FIELDS, "snapshot active session")
        val targetObject = root.strictObject("target_core_state_version")
        targetObject.requireFields(STATE_VERSION_FIELDS, "snapshot target StateVersion")
        val payload = try {
            AndroidCoreRuntimeSnapshotReloadPayload(
                evidence = AndroidCoreRuntimeSnapshotEvidence(
                    origin = AndroidCoreRuntimeSnapshotEvidenceOrigin.parse(
                        evidenceObject.strictString("origin"),
                    ),
                    evidenceUnixMs = evidenceObject.strictPositiveLong("unix_ms"),
                    profileID = root.strictString("profile_id"),
                    targetCoreStateVersion = AndroidCoreStateVersion(
                        lineage = targetObject.strictString("lineage"),
                        generation = targetObject.strictPositiveLong("generation"),
                    ),
                ),
                hostAdmissionUnixMs = root.strictPositiveLong("host_admission_unix_ms"),
                activeSession = AndroidTunnelSessionCursor(
                    ref = AndroidTunnelSessionRef(
                        token = sessionObject.strictString("token"),
                        generation = sessionObject.strictPositiveLong("generation"),
                    ),
                    revision = sessionObject.strictPositiveLong("revision"),
                    updatedUnixMs = sessionObject.strictPositiveLong("updated_unix_ms"),
                ),
            )
        } catch (failure: IllegalArgumentException) {
            throw AndroidCoreRuntimeSnapshotPayloadException("snapshot payload contains invalid identity", failure)
        }
        val encoded = encode(payload)
        val expected = command(payload)
        if (
            encoded.canonicalJSON != command.canonicalPayload ||
            encoded.fingerprint != command.ref.payloadFingerprint ||
            expected.ref != command.ref ||
            command.createdUnixMs != command.ref.createdUnixMs ||
            command.targetSession != payload.activeSession
        ) {
            invalid("snapshot payload and Host identity are not exactly bound")
        }
        return payload
    }

    private fun internalLogicalID(created: Long, expires: Long, canonical: String): String {
        val nonce = sha256(
            "android-host-core-runtime-snapshot-v1\u0000$canonical".toByteArray(StandardCharsets.UTF_8),
        ).take(32)
        return "m1:$created:$expires:$nonce"
    }

    private fun validate(payload: AndroidCoreRuntimeSnapshotReloadPayload) {
        requireValidSnapshotProfile(payload.evidence.profileID)
        val cursor = payload.activeSession
        if (
            !SESSION_TOKEN.matches(cursor.ref.token) ||
            cursor.ref.generation <= 0 ||
            cursor.revision <= 0 ||
            cursor.updatedUnixMs <= 0
        ) {
            invalid("snapshot active session cursor is invalid")
        }
    }

    private fun JSONObject.requireFields(expected: Set<String>, field: String) {
        if (keys().asSequence().toSet() != expected) invalid("$field has unknown or missing fields")
    }

    private fun JSONObject.strictObject(field: String): JSONObject =
        opt(field) as? JSONObject ?: invalid("snapshot $field is not an object")

    private fun JSONObject.strictString(field: String): String =
        (opt(field) as? String)?.takeIf(String::isNotEmpty)
            ?: invalid("snapshot $field is not a non-empty string")

    private fun JSONObject.strictPositiveLong(field: String): Long = when (val value = opt(field)) {
        is Byte -> value.toLong()
        is Short -> value.toLong()
        is Int -> value.toLong()
        is Long -> value
        else -> null
    }?.takeIf { it > 0 } ?: invalid("snapshot $field is not a positive integer")

    private fun sha256(bytes: ByteArray): String = MessageDigest.getInstance("SHA-256")
        .digest(bytes)
        .toLowercaseHex()

    private fun invalid(message: String): Nothing = throw AndroidCoreRuntimeSnapshotPayloadException(message)

    private val ROOT_FIELDS = setOf(
        "active_session",
        "evidence",
        "host_admission_unix_ms",
        "profile_id",
        "target_core_state_version",
    )
    private val EVIDENCE_FIELDS = setOf("origin", "unix_ms")
    private val SESSION_FIELDS = setOf("generation", "revision", "token", "updated_unix_ms")
    private val STATE_VERSION_FIELDS = setOf("generation", "lineage")
    private val SESSION_TOKEN = Regex("[0-9a-f]{64}")
}

internal class AndroidCoreRuntimeSnapshotPayloadException(
    message: String,
    cause: Throwable? = null,
) : IllegalArgumentException(message, cause)

private fun requireValidSnapshotProfile(profileID: String) {
    require(
        profileID.isNotBlank() &&
            profileID.length <= 256 &&
            profileID == profileID.trim() &&
            profileID.none(Char::isISOControl),
    ) { "snapshot profile ID is invalid" }
}

internal enum class AndroidCoreRuntimeSnapshotNoOpReason {
    InactiveTunnel,
    DifferentProfile,
    TargetAlreadyCovered,
}

internal sealed interface AndroidCoreRuntimeSnapshotStageResult {
    data class Durable(
        val commandRef: AndroidHostCommandRef,
        val committedHostStateVersion: AndroidHostStateVersion,
        val replayed: Boolean,
        val pending: Boolean,
    ) : AndroidCoreRuntimeSnapshotStageResult

    data class NoOp(val reason: AndroidCoreRuntimeSnapshotNoOpReason) :
        AndroidCoreRuntimeSnapshotStageResult
}

/** Process start must not trust an older terminal snapshot as proof of current native coverage. */
internal enum class AndroidCoreRuntimeSnapshotStageMode {
    RuntimeTransition,
    ProcessStart,
}

internal enum class AndroidCoreRuntimeProcessStartScanNoOpReason {
    InactiveTunnel,
    MissingAppliedVersion,
    CoreNotAhead,
    ExecutableConfigUnchanged,
}

/** Exact executable artifact projection prepared from current Core and current Host inputs. */
internal data class AndroidCoreExecutableArtifactSnapshot(
    val profileID: String,
    val sourceStateVersion: AndroidCoreStateVersion,
    val configHash: String,
    val effectiveSmartRouting: Boolean,
    val profileContentSHA256: String = "",
    val configurationRevision: String = "",
    val routingPolicySHA256: String? = null,
    val appScope: AndroidAppVpnScope? = null,
) {
    init {
        require(
            profileID.isNotBlank() &&
                profileID == profileID.trim() &&
                profileID.length <= 256 &&
                profileID.none(Char::isISOControl),
        ) { "Core executable artifact profile ID is invalid" }
        require(CONFIG_SHA256.matches(configHash)) {
            "Core executable artifact config hash is invalid"
        }
    }

    private companion object {
        val CONFIG_SHA256 = Regex("[0-9a-f]{64}")
    }
}

internal fun interface AndroidCoreExecutableArtifactSnapshotPort {
    fun prepare(
        applied: AndroidPlatformTunnelSessionMaterialization,
    ): AndroidCoreExecutableArtifactSnapshot

    fun prepare(
        applied: AndroidPlatformTunnelSessionMaterialization,
        expectedRoutingPolicySHA256: String?,
    ): AndroidCoreExecutableArtifactSnapshot {
        check(expectedRoutingPolicySHA256 == null) {
            "this Core artifact port cannot prove an explicit Start routing-policy expectation"
        }
        return prepare(applied)
    }
}

/**
 * Uses the same OP109 compiler and Host capability as Start/Reload. This makes the effect decision
 * depend on exact executable bytes instead of operation names or the combined Core StateVersion.
 */
internal class AndroidPreparedCoreExecutableArtifactSnapshotPort(
    private val artifactPreparer: AndroidTunnelArtifactPreparer,
    private val controllerSecret: AndroidMihomoControllerSecretPort,
) : AndroidCoreExecutableArtifactSnapshotPort {
    override fun prepare(
        applied: AndroidPlatformTunnelSessionMaterialization,
    ): AndroidCoreExecutableArtifactSnapshot = prepare(applied, null)

    override fun prepare(
        applied: AndroidPlatformTunnelSessionMaterialization,
        expectedRoutingPolicySHA256: String?,
    ): AndroidCoreExecutableArtifactSnapshot {
        val current = artifactPreparer.currentStateVersion(applied.profileID)
        val prepared = artifactPreparer.prepare(
            AndroidTunnelArtifactRequest(
                profileID = applied.profileID,
                minimumStateVersion = current,
                smartRouting = applied.descriptor.smartRouting,
                expectedRoutingPolicySHA256 = expectedRoutingPolicySHA256,
                clashPort = applied.clashPort,
                controllerSecret = if (applied.clashPort > 0) {
                    controllerSecret.secretFor(applied.cursor.ref)
                } else {
                    ""
                },
            ),
        )
        check(prepared.profileID == applied.profileID) {
            "Core executable artifact belongs to another profile"
        }
        val effectiveSmartRouting = checkNotNull(prepared.effectiveSmartRouting) {
            "Core executable artifact omitted effective smart-routing state"
        }
        return AndroidCoreExecutableArtifactSnapshot(
            profileID = prepared.profileID,
            sourceStateVersion = prepared.sourceStateVersion,
            configHash = prepared.configHash,
            effectiveSmartRouting = effectiveSmartRouting,
            profileContentSHA256 = prepared.profileContentSHA256,
            configurationRevision = prepared.configurationRevision,
            routingPolicySHA256 = prepared.routingPolicySHA256,
            appScope = prepared.appScope,
        )
    }
}

internal sealed interface AndroidCoreRuntimeProcessStartScanResult {
    data class Staged(val result: AndroidCoreRuntimeSnapshotStageResult) :
        AndroidCoreRuntimeProcessStartScanResult

    data class NoOp(val reason: AndroidCoreRuntimeProcessStartScanNoOpReason) :
        AndroidCoreRuntimeProcessStartScanResult

    data class FailClosedStopStaged(
        val snapshot: AndroidCoreRuntimeSnapshotStageResult,
        val stopCommandRef: AndroidHostCommandRef,
    ) : AndroidCoreRuntimeProcessStartScanResult
}

internal data class AndroidCoreRuntimeProcessStartObservation(
    val profileID: String,
    val appliedStateVersion: AndroidCoreStateVersion,
    val coreStateVersion: AndroidCoreStateVersion,
    val executableConfigChanged: Boolean,
    val observedUnixMs: Long,
) {
    val lineageFork: Boolean
        get() = !coreStateVersion.sameLineage(appliedStateVersion)
}

/** Exact current executable-artifact/current-Host comparison at process recovery. */
internal class AndroidCoreRuntimeProcessStartSnapshotScanner(
    private val repository: AndroidPlatformStateRepository,
    private val stager: AndroidCoreRuntimeSnapshotStager,
    private val coreArtifactSnapshot: AndroidCoreExecutableArtifactSnapshotPort,
    private val failClosedStopper: AndroidCoreRuntimeLineageFailClosedStopper,
    private val clock: () -> Long = System::currentTimeMillis,
    private val scheduleWake: Boolean = false,
) {
    /** Prepares one exact candidate artifact, then revalidates the active Host owner. */
    fun observe(): AndroidCoreRuntimeProcessStartObservation? {
        val initial = activeMaterialization(repository.snapshotAuthority()) ?: return null
        stager.settleStalePending(initial.profileID, initial.cursor)
        val applied = activeMaterialization(repository.snapshotAuthority()) ?: return null
        val candidate = coreArtifactSnapshot.prepare(applied)
        if (candidate.profileID != applied.profileID) {
            throw IllegalStateException("process-start Core artifact belongs to another profile")
        }
        if (activeMaterialization(repository.snapshotAuthority()) != applied) {
            throw IllegalStateException("active tunnel changed during process-start Core artifact scan")
        }
        val observed = clock().takeIf { it > 0 }
            ?: throw IllegalStateException("process-start snapshot observation clock is not positive")
        return AndroidCoreRuntimeProcessStartObservation(
            profileID = applied.profileID,
            appliedStateVersion = applied.descriptor.sourceStateVersion,
            coreStateVersion = candidate.sourceStateVersion,
            executableConfigChanged = candidate.configHash != applied.descriptor.sha256 ||
                candidate.effectiveSmartRouting != applied.descriptor.smartRouting,
            observedUnixMs = observed,
        )
    }

    fun reconcile(
        observation: AndroidCoreRuntimeProcessStartObservation,
        releaseWake: Boolean = scheduleWake,
    ): AndroidCoreRuntimeProcessStartScanResult {
        if (observation.lineageFork) {
            val staged = stager.stage(
                AndroidCoreRuntimeSnapshotEvidence.processObservation(
                    profileID = observation.profileID,
                    targetCoreStateVersion = observation.coreStateVersion,
                    observedUnixMs = observation.observedUnixMs,
                ),
                scheduleWake = releaseWake,
                mode = AndroidCoreRuntimeSnapshotStageMode.ProcessStart,
            )
            if (staged is AndroidCoreRuntimeSnapshotStageResult.NoOp) {
                return AndroidCoreRuntimeProcessStartScanResult.NoOp(
                    when (staged.reason) {
                        AndroidCoreRuntimeSnapshotNoOpReason.TargetAlreadyCovered ->
                            AndroidCoreRuntimeProcessStartScanNoOpReason.CoreNotAhead
                        AndroidCoreRuntimeSnapshotNoOpReason.InactiveTunnel,
                        AndroidCoreRuntimeSnapshotNoOpReason.DifferentProfile,
                        -> AndroidCoreRuntimeProcessStartScanNoOpReason.InactiveTunnel
                    },
                )
            }
            staged as AndroidCoreRuntimeSnapshotStageResult.Durable
            return AndroidCoreRuntimeProcessStartScanResult.FailClosedStopStaged(
                snapshot = staged,
                stopCommandRef = failClosedStopper.stage(
                    observation.coreStateVersion,
                    staged.commandRef,
                    scheduleWake = releaseWake,
                ),
            )
        }
        if (observation.coreStateVersion.generation <= observation.appliedStateVersion.generation) {
            stager.promotePending(scheduleWake = releaseWake)
            return AndroidCoreRuntimeProcessStartScanResult.NoOp(
                AndroidCoreRuntimeProcessStartScanNoOpReason.CoreNotAhead,
            )
        }
        if (!observation.executableConfigChanged) {
            stager.promotePending(scheduleWake = releaseWake)
            return AndroidCoreRuntimeProcessStartScanResult.NoOp(
                AndroidCoreRuntimeProcessStartScanNoOpReason.ExecutableConfigUnchanged,
            )
        }
        val staged = stager.stage(
            AndroidCoreRuntimeSnapshotEvidence.processObservation(
                profileID = observation.profileID,
                targetCoreStateVersion = observation.coreStateVersion,
                observedUnixMs = observation.observedUnixMs,
            ),
            scheduleWake = releaseWake,
            mode = AndroidCoreRuntimeSnapshotStageMode.ProcessStart,
        )
        stager.promotePending(scheduleWake = releaseWake)
        return AndroidCoreRuntimeProcessStartScanResult.Staged(staged)
    }

    fun scan(): AndroidCoreRuntimeProcessStartScanResult = observe()?.let { reconcile(it) }
        ?: AndroidCoreRuntimeProcessStartScanResult.NoOp(
            AndroidCoreRuntimeProcessStartScanNoOpReason.InactiveTunnel,
        )

    private fun activeMaterialization(
        authority: AndroidPlatformStateAuthority,
    ): AndroidPlatformTunnelSessionMaterialization? {
        val session = authority.tunnelSession ?: return null
        val profileID = session.profileID?.takeIf(String::isNotBlank) ?: return null
        val lifecycle = authority.host.artifactLifecycle
        val owner = lifecycle.applied ?: return null
        val cursor = AndroidTunnelSessionCursor(session.ref, session.revision, session.updatedAt)
        if (
            authority.corruptTunnelSnapshot != null ||
            session.phase != AndroidTunnelSessionPhase.Active ||
            authority.host.tunnelPhase != AndroidTunnelSessionPhase.Active ||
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
}

/** Creates a real durable Host StopTunnel obligation for an unreloadable Core lineage fork. */
internal class AndroidCoreRuntimeLineageFailClosedStopper(
    private val repository: AndroidPlatformStateRepository,
    private val outboxScheduler: AndroidPlatformOutboxScheduler,
    private val clock: () -> Long = System::currentTimeMillis,
) {
    fun stage(
        authoritativeCoreVersion: AndroidCoreStateVersion,
        snapshotCommandRef: AndroidHostCommandRef,
        scheduleWake: Boolean = true,
    ): AndroidHostCommandRef {
        val admissionNow = clock().takeIf { it > 0 }
            ?: throw IllegalStateException("lineage fail-closed Stop clock is not positive")
        if (admissionNow > Long.MAX_VALUE - AndroidPlatformStateCanonicalPolicy.HOST_COMMAND_RETENTION_MS) {
            throw IllegalStateException("lineage fail-closed Stop recovery window overflows")
        }
        repeat(MAX_CAS_ATTEMPTS) {
            var plannedRef: AndroidHostCommandRef? = null
            val applied = try {
                repository.applyAuthorityTransition { current ->
                    val planned = planTransition(
                        current,
                        authoritativeCoreVersion,
                        snapshotCommandRef,
                        admissionNow,
                    )
                    plannedRef = planned.commandRef
                    planned.transition
                }
            } catch (_: AndroidPlatformStateConflictException) {
                // Rebind to the exact new Host/session fence on the next bounded attempt.
                return@repeat
            }
            val ref = requireNotNull(plannedRef) {
                "lineage fail-closed Stop planner omitted its command identity"
            }
            val retained = applied.authority.host.commands[ref.logicalID]
                ?.takeIf { it.ref == ref }
                ?: throw IllegalStateException(
                    "lineage fail-closed Stop transition omitted its exact durable command",
                )
            val ticket = readyTicket(applied.authority, retained.ref)
            if (applied.committed && applied.postCommitWork != ticket) {
                throw IllegalStateException(
                    "lineage fail-closed Stop returned mismatched post-commit work",
                )
            }
            ticket?.takeIf { scheduleWake }?.let { wake ->
                runCatching { outboxScheduler.schedule(wake) }
            }
            return retained.ref
        }
        throw IllegalStateException("lineage fail-closed Stop lost repeated Host CAS races")
    }

    /** Pure Stop admission planner run only under the Repository writer owner. */
    private fun planTransition(
        current: AndroidPlatformStateAuthority,
        authoritativeCoreVersion: AndroidCoreStateVersion,
        snapshotCommandRef: AndroidHostCommandRef,
        admissionNow: Long,
    ): PlannedStop {
        val snapshot = current.host.commands[snapshotCommandRef.logicalID]
            ?.takeIf { it.ref == snapshotCommandRef }
            ?: throw IllegalStateException(
                "lineage fail-closed Stop lost its exact snapshot command",
            )
        val snapshotPayload = try {
            AndroidCoreRuntimeSnapshotReloadPayloadCodec.decode(snapshot)
        } catch (failure: AndroidCoreRuntimeSnapshotPayloadException) {
            throw IllegalStateException(
                "lineage fail-closed Stop snapshot command is corrupt",
                failure,
            )
        }
        if (
            snapshot.state.terminal ||
            snapshotPayload.evidence.targetCoreStateVersion != authoritativeCoreVersion
        ) {
            throw IllegalStateException(
                "lineage fail-closed Stop snapshot command no longer proves the Core fork",
            )
        }
        val session = current.tunnelSession
            ?.takeIf {
                current.corruptTunnelSnapshot == null &&
                    it.phase == AndroidTunnelSessionPhase.Active &&
                    current.host.tunnelPhase == AndroidTunnelSessionPhase.Active &&
                    it.profileID == snapshotPayload.evidence.profileID
            }
            ?: throw IllegalStateException(
                "lineage fail-closed Stop lost its exact observed active tunnel",
            )
        val cursor = AndroidTunnelSessionCursor(session.ref, session.revision, session.updatedAt)
        if (cursor != snapshotPayload.activeSession) {
            throw IllegalStateException(
                "lineage fail-closed Stop active session changed after snapshot staging",
            )
        }
        val appliedVersion = current.host.artifactLifecycle.applied?.artifact?.sourceStateVersion
            ?: throw IllegalStateException(
                "lineage fail-closed Stop lost its applied Core version",
            )
        if (appliedVersion.sameLineage(authoritativeCoreVersion)) {
            throw IllegalStateException(
                "lineage fail-closed Stop no longer observes a Core lineage fork",
            )
        }
        current.host.commands.values.firstOrNull { command ->
            command.ref.operation == AndroidHostCommandOperation.StopTunnel &&
                !command.state.terminal &&
                command.targetSession == cursor
        }?.let { existing ->
            return PlannedStop(
                existing.ref,
                AndroidPlatformStateAuthorityTransition.Replay(current),
            )
        }
        val execute = ExecuteRequest.newBuilder().setStopTunnel(
            StopTunnelRequest.newBuilder()
                .setExpectedHostStateVersion(
                    HostStateVersion.newBuilder()
                        .setLineage(current.host.version.lineage)
                        .setGeneration(current.host.version.generation),
                )
                .setExpectedTunnel(cursor.toProtoCursor())
                .setReason(TunnelStopReason.TUNNEL_STOP_REASON_RECOVERY),
        ).build()
        val canonical = AndroidControlV1HostCommandCanonicalizer.canonicalize(execute)
        val expires = admissionNow + AndroidPlatformStateCanonicalPolicy.HOST_COMMAND_RETENTION_MS
        val nonce = sha256(
            buildString {
                append("android-core-lineage-fail-closed-stop-v1\u0000")
                append(authoritativeCoreVersion.lineage).append('\u0000')
                append(authoritativeCoreVersion.generation).append('\u0000')
                append(current.host.version.lineage).append('\u0000')
                append(current.host.version.generation).append('\u0000')
                append(cursor.ref.token).append('\u0000')
                append(cursor.ref.generation).append('\u0000')
                append(cursor.revision).append('\u0000')
                append(cursor.updatedUnixMs)
            }.toByteArray(StandardCharsets.UTF_8),
        ).take(32)
        val ref = AndroidHostCommandRef(
            logicalID = "m1:$admissionNow:$expires:$nonce",
            operation = AndroidHostCommandOperation.StopTunnel,
            payloadFingerprint = canonical.fingerprint,
            createdUnixMs = admissionNow,
            expiresUnixMs = expires,
        )
        val command = AndroidHostCommandRecord(
            ref = ref,
            canonicalPayload = canonical.canonicalJSON,
            phase = AndroidHostCommandPhase.Preparing,
            state = AndroidHostCommandState.Running,
            createdUnixMs = admissionNow,
            updatedUnixMs = admissionNow,
            terminalUnixMs = null,
            targetSession = cursor,
        )
        return PlannedStop(
            ref,
            AndroidPlatformStopAuthorityTransitionPolicy.reserveActiveStop(
                current = current,
                command = command,
                stopEffectID = AndroidPlatformHostCommandIdentityPolicy.effectID(ref, 1),
                stoppedCursor = AndroidPlatformHostCommandIdentityPolicy.stoppedSuccessorCursor(
                    ref,
                    cursor,
                    admissionNow,
                ),
                nowUnixMs = admissionNow,
            ),
        )
    }

    private fun readyTicket(
        authority: AndroidPlatformStateAuthority,
        commandRef: AndroidHostCommandRef,
    ): AndroidPlatformStatePostCommitWorkTicket? = authority.host.effectHistories[commandRef.logicalID]
        .orEmpty().singleOrNull { it.state == AndroidHostCommandEffectState.Ready }?.let { effect ->
            AndroidPlatformStatePostCommitWorkTicket(
                authority.host.version,
                effect.commandRef,
                effect.effectID,
                effect.kind,
            )
        }

    private fun AndroidTunnelSessionCursor.toProtoCursor(): TunnelSessionCursor =
        TunnelSessionCursor.newBuilder()
            .setRef(
                TunnelSessionRef.newBuilder()
                    .setOpaqueId(ref.token)
                    .setGeneration(ref.generation),
            )
            .setRevision(revision)
            .setUpdatedUnixMs(updatedUnixMs)
            .build()

    private fun sha256(bytes: ByteArray): String = MessageDigest.getInstance("SHA-256")
        .digest(bytes)
        .toLowercaseHex()

    private data class PlannedStop(
        val commandRef: AndroidHostCommandRef,
        val transition: AndroidPlatformStateAuthorityTransition,
    )

    private companion object {
        const val MAX_CAS_ATTEMPTS = 8
    }
}

/**
 * Synchronous Host durability barrier for Go's committed runtime snapshot evidence.
 *
 * A busy lifecycle owner never loses a higher target: the command is retained as the one pending
 * high-watermark and promoted by both process scans and every successful outbox-handler boundary.
 */
internal class AndroidCoreRuntimeSnapshotStager(
    private val repository: AndroidPlatformStateRepository,
    private val outboxScheduler: AndroidPlatformOutboxScheduler,
    private val clock: () -> Long = System::currentTimeMillis,
    private val scheduleFailureReporter: AndroidCoreRuntimeCommitScheduleFailureReporter =
        AndroidCoreRuntimeCommitScheduleFailureReporter { _, _ -> },
) {
    /** Terminally clears only a cross-profile/session pending row; never acquires execution. */
    fun settleStalePending(profileID: String, activeSession: AndroidTunnelSessionCursor) {
        val now = positiveClock()
        repeat(MAX_CAS_ATTEMPTS) {
            try {
                applyTransition { current ->
                    planSettleStalePending(current, profileID, activeSession, now)
                }
                return
            } catch (_: AndroidPlatformStateConflictException) {
                // Re-read the winner and reclassify its pending high-watermark.
            }
        }
        throw unavailable("stale pending Core snapshot could not settle after bounded CAS retries")
    }

    fun stage(
        evidence: AndroidCoreRuntimeSnapshotEvidence,
        scheduleWake: Boolean = true,
        mode: AndroidCoreRuntimeSnapshotStageMode =
            AndroidCoreRuntimeSnapshotStageMode.RuntimeTransition,
    ): AndroidCoreRuntimeSnapshotStageResult {
        val now = positiveClock()
        repeat(MAX_CAS_ATTEMPTS) {
            var plannedOutcome: SnapshotStagePlanOutcome? = null
            val applied = try {
                applyTransition { current ->
                    val planned = planStage(current, evidence, now, mode)
                    plannedOutcome = planned.outcome
                    planned.transition
                }
            } catch (_: AndroidPlatformStateConflictException) {
                // Re-read the complete winner and deterministically re-plan.
                return@repeat
            }
            when (val outcome = requireNotNull(plannedOutcome)) {
                is SnapshotStagePlanOutcome.NoOp -> {
                    requireReplayResult(applied, "snapshot no-op")
                    return AndroidCoreRuntimeSnapshotStageResult.NoOp(outcome.reason)
                }
                is SnapshotStagePlanOutcome.DurableReplay -> {
                    requireReplayResult(applied, "snapshot replay")
                    readyTicket(applied.authority, outcome.commandRef)
                        ?.takeIf { scheduleWake }
                        ?.let(::scheduleSafely)
                    return AndroidCoreRuntimeSnapshotStageResult.Durable(
                        commandRef = outcome.commandRef,
                        committedHostStateVersion = applied.authority.host.version,
                        replayed = true,
                        pending = outcome.pending,
                    )
                }
                SnapshotStagePlanOutcome.StalePendingSettled,
                SnapshotStagePlanOutcome.Retry,
                -> return@repeat
                is SnapshotStagePlanOutcome.Staged -> {
                    if (!applied.committed) {
                        throw persistence(
                            "Core snapshot staging returned a replay for a new command",
                            false,
                        )
                    }
                    val retained = applied.authority.host.commands[outcome.commandRef.logicalID]
                        ?.takeIf { it.ref == outcome.commandRef }
                        ?: throw persistence(
                            "Core snapshot staging omitted its exact durable command",
                            false,
                        )
                    val ticket = readyTicket(applied.authority, retained.ref)
                    if (applied.postCommitWork != ticket) {
                        throw persistence(
                            "Core snapshot staging returned mismatched post-commit work",
                            false,
                        )
                    }
                    ticket?.takeIf { scheduleWake }?.let(::scheduleSafely)
                    if (outcome.promoteAfterCommit) promotePending(scheduleWake)
                    val latest = snapshot()
                    val latestRetained = latest.host.commands[outcome.commandRef.logicalID]
                        ?.takeIf { it.ref == outcome.commandRef }
                        ?: retained
                    return AndroidCoreRuntimeSnapshotStageResult.Durable(
                        commandRef = latestRetained.ref,
                        committedHostStateVersion = latest.host.version,
                        replayed = false,
                        pending = latestRetained.state == AndroidHostCommandState.Reserved,
                    )
                }
            }
        }
        throw unavailable("concurrent Host changes prevented a bounded snapshot durability barrier")
    }

    /** Promotes at most one pending high-watermark; safe after every effect handler and at start. */
    fun promotePending(scheduleWake: Boolean = true) {
        val now = positiveClock()
        repeat(MAX_CAS_ATTEMPTS) {
            val applied = try {
                applyTransition { current ->
                    planPendingPromotion(current, now)
                }
            } catch (_: AndroidPlatformStateConflictException) {
                // Re-read the winner and re-plan the exact pending row.
                return@repeat
            }
            applied.postCommitWork?.takeIf { scheduleWake }?.let(::scheduleSafely)
            return
        }
    }

    /** Pure staging planner run only under the Repository writer owner. */
    private fun planStage(
        current: AndroidPlatformStateAuthority,
        evidence: AndroidCoreRuntimeSnapshotEvidence,
        now: Long,
        mode: AndroidCoreRuntimeSnapshotStageMode,
    ): PlannedSnapshotStage {
        val active = activeCursor(current, evidence)
            ?: return PlannedSnapshotStage(
                AndroidPlatformStateAuthorityTransition.Replay(current),
                SnapshotStagePlanOutcome.NoOp(classifyNoOp(current, evidence).reason),
            )
        val decoded = decodedSnapshotCommands(current)
        decoded.singleOrNull { it.command.state == AndroidHostCommandState.Reserved }
            ?.takeIf { pending ->
                pending.payload.activeSession != active ||
                    pending.payload.evidence.profileID != evidence.profileID
            }
            ?.let { stale ->
                return PlannedSnapshotStage(
                    completePendingStaleTransition(current, stale.command, now),
                    SnapshotStagePlanOutcome.StalePendingSettled,
                )
            }
        val snapshots = decoded
            .filter { it.payload.evidence.profileID == evidence.profileID }
            .filter { it.payload.activeSession == active }
        snapshots.firstOrNull { snapshot ->
            snapshot.covers(evidence.targetCoreStateVersion) &&
                (
                    mode != AndroidCoreRuntimeSnapshotStageMode.ProcessStart ||
                        !snapshot.command.state.terminal
                )
        }?.let { covered ->
            return PlannedSnapshotStage(
                AndroidPlatformStateAuthorityTransition.Replay(current),
                SnapshotStagePlanOutcome.DurableReplay(
                    covered.command.ref,
                    covered.command.state == AndroidHostCommandState.Reserved,
                ),
            )
        }

        requireEvidenceWindow(current, evidence, now)
        val appliedVersion = current.host.artifactLifecycle.applied?.artifact?.sourceStateVersion
        if (appliedVersion?.covers(evidence.targetCoreStateVersion) == true) {
            return PlannedSnapshotStage(
                AndroidPlatformStateAuthorityTransition.Replay(current),
                SnapshotStagePlanOutcome.NoOp(
                    AndroidCoreRuntimeSnapshotNoOpReason.TargetAlreadyCovered,
                ),
            )
        }
        val lineageChanged = appliedVersion != null &&
            !appliedVersion.sameLineage(evidence.targetCoreStateVersion)
        val payload = AndroidCoreRuntimeSnapshotReloadPayload(evidence, now, active)
        val running = AndroidCoreRuntimeSnapshotReloadPayloadCodec.command(payload)
        val pending = snapshots.singleOrNull { it.command.state == AndroidHostCommandState.Reserved }
        if (
            pending != null &&
            pending.payload.evidence.targetCoreStateVersion.sameLineage(
                evidence.targetCoreStateVersion,
            ) &&
            pending.payload.evidence.targetCoreStateVersion.generation >=
            evidence.targetCoreStateVersion.generation
        ) {
            return PlannedSnapshotStage(
                AndroidPlatformStateAuthorityTransition.Replay(current),
                SnapshotStagePlanOutcome.DurableReplay(pending.command.ref, pending = true),
            )
        }

        val applied = stableApplied(current, active, evidence.profileID)
        val busy = current.host.lifecycleOwnership.executionOwner != null ||
            current.host.lifecycleOwnership.reservedStop != null || applied == null ||
            pending != null || lineageChanged
        val transition = if (busy) {
            reservePending(
                current,
                running.copy(state = AndroidHostCommandState.Reserved),
                pending?.command,
                now,
            )
        } else {
            AndroidPlatformCoreRuntimeCommitAuthorityTransitionPolicy.reserve(
                current = current,
                command = running,
                applied = applied,
                prepareEffectID = AndroidPlatformHostCommandIdentityPolicy.effectID(running.ref, 1),
                nowUnixMs = now,
            )
        }
        return if (transition is AndroidPlatformStateAuthorityTransition.Commit) {
            PlannedSnapshotStage(
                transition,
                SnapshotStagePlanOutcome.Staged(
                    running.ref,
                    promoteAfterCommit = busy && !lineageChanged,
                ),
            )
        } else {
            PlannedSnapshotStage(transition, SnapshotStagePlanOutcome.Retry)
        }
    }

    private fun planSettleStalePending(
        current: AndroidPlatformStateAuthority,
        profileID: String,
        activeSession: AndroidTunnelSessionCursor,
        now: Long,
    ): AndroidPlatformStateAuthorityTransition {
        val pending = decodedSnapshotCommands(current)
            .singleOrNull { it.command.state == AndroidHostCommandState.Reserved }
            ?: return AndroidPlatformStateAuthorityTransition.Replay(current)
        if (
            pending.payload.evidence.profileID == profileID &&
            pending.payload.activeSession == activeSession
        ) {
            return AndroidPlatformStateAuthorityTransition.Replay(current)
        }
        return completePendingStaleTransition(current, pending.command, now)
    }

    private fun planPendingPromotion(
        current: AndroidPlatformStateAuthority,
        now: Long,
    ): AndroidPlatformStateAuthorityTransition {
        val pending = decodedSnapshotCommands(current)
            .singleOrNull { it.command.state == AndroidHostCommandState.Reserved }
            ?: return AndroidPlatformStateAuthorityTransition.Replay(current)
        if (
            current.host.lifecycleOwnership.executionOwner != null ||
            current.host.lifecycleOwnership.reservedStop != null
        ) {
            return AndroidPlatformStateAuthorityTransition.Replay(current)
        }
        val session = current.tunnelSession
        val activeCursor = session?.takeIf {
            current.corruptTunnelSnapshot == null &&
                it.phase == AndroidTunnelSessionPhase.Active &&
                current.host.tunnelPhase == AndroidTunnelSessionPhase.Active &&
                it.profileID == pending.payload.evidence.profileID
        }?.let { AndroidTunnelSessionCursor(it.ref, it.revision, it.updatedAt) }
        val applied = activeCursor?.let {
            stableApplied(current, it, pending.payload.evidence.profileID)
        }
        val target = pending.payload.evidence.targetCoreStateVersion
        if (applied?.descriptor?.sourceStateVersion?.covers(target) == true) {
            return completePendingCoveredTransition(current, pending.command, now)
        }
        if (activeCursor == null || activeCursor != pending.payload.activeSession || applied == null) {
            return completePendingStaleTransition(current, pending.command, now)
        }
        val candidate = try {
            AndroidHostDurableAggregatePolicy.promoteSnapshotPending(
                aggregate = current.host,
                expectedCommand = pending.command,
                firstEffect = AndroidHostDurableEffectSpec(
                    effectID = AndroidPlatformHostCommandIdentityPolicy.effectID(pending.command.ref, 1),
                    kind = AndroidHostCommandEffectKind.PrepareTunnelPreferencesArtifact,
                    targetSession = activeCursor,
                    appliedArtifact = applied.descriptor,
                ),
                nowUnixMs = now,
            )
        } catch (_: AndroidHostLifecycleOwnershipException) {
            return AndroidPlatformStateAuthorityTransition.Replay(current)
        } catch (_: AndroidHostDurableAggregateException) {
            return AndroidPlatformStateAuthorityTransition.Replay(current)
        }
        return commitTransition(
            current,
            candidate,
            candidate.next.effectHistories
                .getValue(pending.command.ref.logicalID)
                .single()
                .effectID,
        )
    }

    private fun applyTransition(
        planner: (AndroidPlatformStateAuthority) -> AndroidPlatformStateAuthorityTransition,
    ): AndroidPlatformStateAppliedAuthorityTransition {
        return try {
            repository.applyAuthorityTransition(planner)
        } catch (failure: AndroidPlatformStateBootstrapRequiredException) {
            throw failedPrecondition("Android platform authority is not bootstrapped", failure)
        } catch (failure: AndroidPlatformStateStoreCorruptException) {
            throw persistence("Android SQLite Host authority is corrupt", false, failure)
        } catch (failure: AndroidPlatformStateStoreValidationException) {
            throw persistence("Android rejected the Core snapshot Host transaction", false, failure)
        } catch (failure: AndroidPlatformStateStoreException) {
            throw persistence("Android could not persist the Core snapshot Host transaction", true, failure)
        } catch (failure: AndroidPlatformStateTransactionException) {
            throw persistence("Android rejected the Core snapshot Host transaction", false, failure)
        }
    }

    private fun requireReplayResult(
        applied: AndroidPlatformStateAppliedAuthorityTransition,
        label: String,
    ) {
        if (applied.committed || applied.postCommitWork != null) {
            throw persistence("$label unexpectedly changed Host authority", false)
        }
    }

    private fun reservePending(
        current: AndroidPlatformStateAuthority,
        command: AndroidHostCommandRecord,
        superseded: AndroidHostCommandRecord?,
        now: Long,
    ): AndroidPlatformStateAuthorityTransition {
        val candidate = AndroidHostDurableAggregatePolicy.reserveSnapshotPending(
            current.host,
            command,
            superseded,
            now,
        )
        return commitTransition(current, candidate, wakeEffectID = null)
    }

    private fun completePendingCoveredTransition(
        current: AndroidPlatformStateAuthority,
        command: AndroidHostCommandRecord,
        now: Long,
    ): AndroidPlatformStateAuthorityTransition = completePendingTransition(
        current,
        command,
        resultJSON = "{\"covered_by_current_owner\":true}",
        error = null,
        now = now,
    )

    private fun completePendingStaleTransition(
        current: AndroidPlatformStateAuthority,
        command: AndroidHostCommandRecord,
        now: Long,
    ): AndroidPlatformStateAuthorityTransition = completePendingTransition(
        current,
        command,
        resultJSON = null,
        error = AndroidHostCommandError(
            AndroidHostCommandErrorCode.Conflict,
            "snapshot active session changed before lifecycle promotion",
            retryable = false,
        ),
        now = now,
    )

    private fun completePendingTransition(
        current: AndroidPlatformStateAuthority,
        command: AndroidHostCommandRecord,
        resultJSON: String?,
        error: AndroidHostCommandError?,
        now: Long,
    ): AndroidPlatformStateAuthorityTransition {
        val candidate = AndroidHostDurableAggregatePolicy.completeCommand(
            current.host,
            command,
            resultJSON,
            error,
            now,
        )
        return commitTransition(current, candidate, null)
    }

    private fun commitTransition(
        current: AndroidPlatformStateAuthority,
        candidate: AndroidHostDurableCasCandidate,
        wakeEffectID: String?,
    ): AndroidPlatformStateAuthorityTransition.Commit {
        val next = AndroidPlatformStateAuthority(
            host = candidate.next,
            tunnelSession = current.tunnelSession,
            corruptTunnelSnapshot = current.corruptTunnelSnapshot,
            preferences = current.preferences,
            permissionRequests = current.permissionRequests,
            dedupeFloorUnixMs = candidate.next.dedupeFloorUnixMs,
        )
        val ticket = wakeEffectID?.let { effectID ->
            val effect = next.host.effectHistories.values.flatten().single { it.effectID == effectID }
            AndroidPlatformStatePostCommitWorkTicket(
                next.host.version,
                effect.commandRef,
                effect.effectID,
                effect.kind,
            )
        }
        return AndroidPlatformStateAuthorityTransition.Commit(
            AndroidPlatformStateAuthorityCommit(
                candidate.expectedVersion,
                candidate.expectedArtifactFence,
                next,
            ),
            ticket,
        )
    }

    private fun stableApplied(
        current: AndroidPlatformStateAuthority,
        cursor: AndroidTunnelSessionCursor,
        profileID: String,
    ): AndroidPlatformTunnelSessionMaterialization? {
        val session = current.tunnelSession ?: return null
        val lifecycle = current.host.artifactLifecycle
        val owner = lifecycle.applied ?: return null
        if (
            current.corruptTunnelSnapshot != null ||
            session.phase != AndroidTunnelSessionPhase.Active ||
            current.host.tunnelPhase != AndroidTunnelSessionPhase.Active ||
            session.profileID != profileID ||
            AndroidTunnelSessionCursor(session.ref, session.revision, session.updatedAt) != cursor ||
            lifecycle.phase != AndroidTunnelArtifactLifecyclePhase.Stable ||
            lifecycle.durableCursor != cursor ||
            owner.sessionCursor != cursor ||
            owner.artifact.sha256 != session.configHash ||
            owner.artifact.sourceStateVersion != session.configCoreStateVersion ||
            owner.artifact.smartRouting != session.smartRouting ||
            lifecycle.desired != null || lifecycle.prepared != null || lifecycle.rollback != null ||
            lifecycle.cleanupOwners.isNotEmpty() ||
            session.runtimeApply != AndroidRuntimeApplyOutcome.applied(owner.artifact.sourceStateVersion)
        ) return null
        return AndroidPlatformTunnelSessionMaterialization(
            cursor,
            owner.artifact,
            session.config ?: return null,
            profileID,
            session.clashPort ?: return null,
        )
    }

    private fun activeCursor(
        current: AndroidPlatformStateAuthority,
        evidence: AndroidCoreRuntimeSnapshotEvidence,
    ): AndroidTunnelSessionCursor? {
        val session = current.tunnelSession ?: return null
        if (
            current.corruptTunnelSnapshot != null ||
            session.phase != AndroidTunnelSessionPhase.Active ||
            current.host.tunnelPhase != AndroidTunnelSessionPhase.Active ||
            session.profileID != evidence.profileID
        ) return null
        return AndroidTunnelSessionCursor(session.ref, session.revision, session.updatedAt)
    }

    private fun classifyNoOp(
        current: AndroidPlatformStateAuthority,
        evidence: AndroidCoreRuntimeSnapshotEvidence,
    ): AndroidCoreRuntimeSnapshotStageResult.NoOp {
        val session = current.tunnelSession
        return AndroidCoreRuntimeSnapshotStageResult.NoOp(
            if (
                session == null || session.phase != AndroidTunnelSessionPhase.Active ||
                current.host.tunnelPhase != AndroidTunnelSessionPhase.Active ||
                current.corruptTunnelSnapshot != null
            ) AndroidCoreRuntimeSnapshotNoOpReason.InactiveTunnel
            else AndroidCoreRuntimeSnapshotNoOpReason.DifferentProfile,
        )
    }

    private data class PlannedSnapshotStage(
        val transition: AndroidPlatformStateAuthorityTransition,
        val outcome: SnapshotStagePlanOutcome,
    )

    private sealed interface SnapshotStagePlanOutcome {
        data class NoOp(
            val reason: AndroidCoreRuntimeSnapshotNoOpReason,
        ) : SnapshotStagePlanOutcome

        data class DurableReplay(
            val commandRef: AndroidHostCommandRef,
            val pending: Boolean,
        ) : SnapshotStagePlanOutcome

        data class Staged(
            val commandRef: AndroidHostCommandRef,
            val promoteAfterCommit: Boolean,
        ) : SnapshotStagePlanOutcome

        data object StalePendingSettled : SnapshotStagePlanOutcome

        data object Retry : SnapshotStagePlanOutcome
    }

    private data class DecodedSnapshot(
        val command: AndroidHostCommandRecord,
        val payload: AndroidCoreRuntimeSnapshotReloadPayload,
    ) {
        fun covers(target: AndroidCoreStateVersion): Boolean =
            (
                command.state in setOf(
                    AndroidHostCommandState.Reserved,
                    AndroidHostCommandState.Running,
                ) ||
                    command.state == AndroidHostCommandState.Committed &&
                    command.resultJSON != "{\"superseded_by_higher_snapshot\":true}"
            ) && payload.evidence.targetCoreStateVersion.covers(target)
    }

    private fun decodedSnapshotCommands(current: AndroidPlatformStateAuthority): List<DecodedSnapshot> =
        current.host.commands.values
            .filter { it.ref.operation == AndroidHostCommandOperation.ReconcileCoreRuntimeSnapshot }
            .map { command ->
                try {
                    DecodedSnapshot(command, AndroidCoreRuntimeSnapshotReloadPayloadCodec.decode(command))
                } catch (failure: Throwable) {
                    throw persistence("durable Core snapshot command is corrupt", false, failure)
                }
            }

    private fun requireEvidenceWindow(
        current: AndroidPlatformStateAuthority,
        evidence: AndroidCoreRuntimeSnapshotEvidence,
        now: Long,
    ) {
        if (now <= current.dedupeFloorUnixMs) {
            throw conflict("Host snapshot admission time is not above its durable dedupe floor")
        }
        if (evidence.evidenceUnixMs > now) {
            throw failedPrecondition("Core snapshot evidence time is in the future")
        }
        if (now > Long.MAX_VALUE - AndroidPlatformStateCanonicalPolicy.HOST_COMMAND_RETENTION_MS) {
            throw failedPrecondition("Core snapshot Host recovery window overflows")
        }
    }

    private fun readyTicket(
        authority: AndroidPlatformStateAuthority,
        commandRef: AndroidHostCommandRef,
    ): AndroidPlatformStatePostCommitWorkTicket? = authority.host.effectHistories[commandRef.logicalID]
        .orEmpty().singleOrNull { it.state == AndroidHostCommandEffectState.Ready }?.let { effect ->
            AndroidPlatformStatePostCommitWorkTicket(authority.host.version, effect.commandRef, effect.effectID, effect.kind)
        }

    private fun scheduleSafely(ticket: AndroidPlatformStatePostCommitWorkTicket) {
        try {
            outboxScheduler.schedule(ticket)
        } catch (failure: Throwable) {
            runCatching { scheduleFailureReporter.failed(ticket, failure) }
                .onFailure { if (it !== failure) failure.addSuppressed(it) }
        }
    }

    private fun snapshot(): AndroidPlatformStateAuthority = try {
        repository.snapshotAuthority()
    } catch (failure: AndroidPlatformStateStoreException) {
        throw persistence("Android SQLite Host authority could not be read", true, failure)
    }

    private fun positiveClock(): Long = try {
        clock().takeIf { it > 0 } ?: error("clock is not positive")
    } catch (failure: Throwable) {
        throw AndroidControlV1OperationException(
            ErrorCode.ERROR_CODE_INTERNAL,
            ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
            "Android Host clock is unavailable",
            retryable = true,
        ).also { it.addSuppressed(failure) }
    }

    private fun conflict(message: String, cause: Throwable? = null) = operationFailure(
        ErrorCode.ERROR_CODE_CONFLICT, message, retryable = false, cause,
    )

    private fun unavailable(message: String, cause: Throwable? = null) = operationFailure(
        ErrorCode.ERROR_CODE_UNAVAILABLE, message, retryable = true, cause,
    )

    private fun failedPrecondition(message: String, cause: Throwable? = null) = operationFailure(
        ErrorCode.ERROR_CODE_FAILED_PRECONDITION, message, retryable = false, cause,
    )

    private fun persistence(message: String, retryable: Boolean, cause: Throwable? = null) = operationFailure(
        ErrorCode.ERROR_CODE_PERSISTENCE_FAILED, message, retryable, cause,
    )

    private fun operationFailure(
        code: ErrorCode,
        message: String,
        retryable: Boolean,
        cause: Throwable?,
    ) = AndroidControlV1OperationException(
        code,
        ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
        message,
        retryable,
    ).also { if (cause != null) it.addSuppressed(cause) }

    private companion object {
        const val MAX_CAS_ATTEMPTS = 8
    }
}
