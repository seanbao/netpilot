package app.netpilot.android

import java.nio.ByteBuffer
import java.nio.charset.CodingErrorAction
import java.nio.charset.StandardCharsets
import java.security.MessageDigest

internal data class AndroidPlatformMetaRow(
    val schemaVersion: Int,
    val hostLineage: String,
    val hostGeneration: Long,
    val dedupeFloorUnixMs: Long,
    val effectHistoryFloorUnixMs: Long = 0,
)

internal data class AndroidPlatformPreferencesRow(
    val languageTag: String,
    val smartRouting: Boolean,
    val generation: Long,
    val quickSettingsHintAcknowledged: Boolean = false,
    val profileIntroductionSha256: String = "",
    val startupSelfTestDisabled: Boolean = false,
)

internal class AndroidPlatformArtifactRow(
    val sha256: String,
    val sizeBytes: Long,
    config: ByteArray,
) {
    private val ownedConfig = config.copyOf()

    fun configBytes(): ByteArray = ownedConfig.copyOf()

    override fun equals(other: Any?): Boolean =
        other is AndroidPlatformArtifactRow &&
            sha256 == other.sha256 &&
            sizeBytes == other.sizeBytes &&
            ownedConfig.contentEquals(other.ownedConfig)

    override fun hashCode(): Int = 31 * (31 * sha256.hashCode() + sizeBytes.hashCode()) + ownedConfig.contentHashCode()
}

internal data class AndroidPlatformSessionRow(
    val phase: String,
    val token: String,
    val generation: Long,
    val revision: Long,
    val desiredArtifactSha256: String?,
    val appliedArtifactSha256: String?,
    val configCoreLineage: String?,
    val configCoreGeneration: Long?,
    val profileID: String?,
    val smartRouting: Boolean?,
    val clashPort: Int?,
    val updatedUnixMs: Long,
    val runtimeApplyState: String,
    val runtimeTargetLineage: String?,
    val runtimeTargetGeneration: Long?,
    val runtimeAppliedLineage: String?,
    val runtimeAppliedGeneration: Long?,
    val runtimeError: String,
    val runtimeRecoveryRequired: Boolean,
)

internal data class AndroidPlatformPermissionRow(
    val requestCode: Int,
    val sessionToken: String,
    val sessionGeneration: Long,
    val resultGranted: Boolean?,
    val requestedUnixMs: Long,
)

internal data class AndroidPlatformHostCommandRow(
    val logicalID: String,
    val operation: String,
    val payloadFingerprint: String,
    val canonicalPayload: String,
    val phase: String,
    val state: String,
    val createdUnixMs: Long,
    val updatedUnixMs: Long,
    val expiresUnixMs: Long,
    val terminalUnixMs: Long?,
    val targetToken: String?,
    val targetGeneration: Long?,
    val targetRevision: Long?,
    val targetUpdatedUnixMs: Long?,
    val resultJSON: String?,
    val errorCode: String?,
    val errorMessage: String?,
    val errorRetryable: Boolean?,
)

/** Digest/size status projection. Exact corrupt bytes remain owned by the write-once quarantine. */
internal data class AndroidPlatformCorruptSnapshotRow(
    val sha256: String,
    val sizeBytes: Long,
)

internal data class AndroidPlatformStateRows(
    val meta: AndroidPlatformMetaRow,
    val preferences: AndroidPlatformPreferencesRow?,
    val session: AndroidPlatformSessionRow?,
    val artifact: AndroidPlatformArtifactRow?,
    val permissions: List<AndroidPlatformPermissionRow>,
    val hostCommands: List<AndroidPlatformHostCommandRow>,
    val corruptSnapshot: AndroidPlatformCorruptSnapshotRow?,
)

/** Strict model/row conversion; no complete-envelope JSON serialization occurs here. */
internal object AndroidPlatformStateStoreRowCodec {
    const val SCHEMA_VERSION = 1
    const val MAX_ARTIFACT_BYTES = 4 * 1024 * 1024

    fun encode(value: AndroidPlatformStateEnvelope): AndroidPlatformStateRows = encodeProtect {
        val session = value.tunnelSession
        validateEnvelope(value)
        val artifact = session?.takeIf { it.phase != AndroidTunnelSessionPhase.Stopped }?.let { active ->
            val config = requireNotNull(active.config).toByteArray(StandardCharsets.UTF_8)
            if (config.isEmpty() || config.size > MAX_ARTIFACT_BYTES) {
                invalid("tunnel artifact byte size is outside the supported range")
            }
            AndroidPlatformArtifactRow(
                sha256 = requireNotNull(active.configHash),
                sizeBytes = config.size.toLong(),
                config = config,
            )
        }
        AndroidPlatformStateRows(
            meta = AndroidPlatformMetaRow(
                schemaVersion = SCHEMA_VERSION,
                hostLineage = value.hostStateVersion.lineage,
                hostGeneration = value.hostStateVersion.generation,
                dedupeFloorUnixMs = value.dedupeFloorUnixMs,
            ),
            preferences = value.preferences?.let {
                AndroidPlatformPreferencesRow(
                    it.languageTag,
                    it.smartRouting,
                    it.generation,
                    it.quickSettingsHintAcknowledged,
                    it.profileIntroductionSha256,
                    it.startupSelfTestDisabled,
                )
            },
            session = session?.toRow(),
            artifact = artifact,
            permissions = value.permissionRequests
                .sortedBy(AndroidVpnPermissionRequestRegistration::requestCode)
                .map { request ->
                    AndroidPlatformPermissionRow(
                        requestCode = request.requestCode,
                        sessionToken = request.ref.token,
                        sessionGeneration = request.ref.generation,
                        resultGranted = request.resultGranted,
                        requestedUnixMs = request.requestedAt,
                    )
                },
            hostCommands = value.hostCommands.values
                .sortedWith(
                    compareBy<AndroidHostCommandRecord>(AndroidHostCommandRecord::createdUnixMs)
                        .thenBy { command -> command.ref.logicalID },
                )
                .map { command -> command.toRow() },
            corruptSnapshot = value.corruptTunnelSnapshot?.let {
                AndroidPlatformCorruptSnapshotRow(it.sha256, it.sizeBytes)
            },
        )
    }

    fun decode(rows: AndroidPlatformStateRows): AndroidPlatformStateEnvelope = decodeProtect {
        if (rows.meta.schemaVersion != SCHEMA_VERSION) {
            corrupt("unsupported normalized platform-state schema ${rows.meta.schemaVersion}")
        }
        if (rows.meta.effectHistoryFloorUnixMs < 0) {
            corrupt("effect history floor is negative")
        }
        val session = rows.session?.toModel(rows.artifact)
        if (rows.session == null && rows.artifact != null) {
            corrupt("orphan tunnel artifact was supplied without a session")
        }
        val commands = rows.hostCommands.map { command -> command.toModel() }
        if (commands.map { it.ref.logicalID }.distinct().size != commands.size) {
            corrupt("normalized platform state contains duplicate host command IDs")
        }
        val value = AndroidPlatformStateEnvelope(
            hostStateVersion = AndroidHostStateVersion(
                rows.meta.hostLineage,
                rows.meta.hostGeneration,
            ),
            tunnelSession = session,
            corruptTunnelSnapshot = rows.corruptSnapshot?.let {
                AndroidCorruptTunnelSnapshot(it.sha256, it.sizeBytes)
            },
            preferences = rows.preferences?.let {
                AndroidPlatformPreferences(
                    it.languageTag,
                    it.smartRouting,
                    it.generation,
                    it.quickSettingsHintAcknowledged,
                    it.profileIntroductionSha256,
                    it.startupSelfTestDisabled,
                )
            },
            permissionRequests = rows.permissions.map { request ->
                AndroidVpnPermissionRequestRegistration(
                    requestCode = request.requestCode,
                    ref = AndroidTunnelSessionRef(request.sessionToken, request.sessionGeneration),
                    resultGranted = request.resultGranted,
                    requestedAt = request.requestedUnixMs,
                )
            },
            hostCommands = commands.associateBy { it.ref.logicalID },
            dedupeFloorUnixMs = rows.meta.dedupeFloorUnixMs,
        )
        validateEnvelope(value)
        owned(value)
    }

    private fun AndroidTunnelSession.toRow(): AndroidPlatformSessionRow = AndroidPlatformSessionRow(
        phase = phase.wireValue,
        token = ref.token,
        generation = ref.generation,
        revision = revision,
        desiredArtifactSha256 = configHash,
        appliedArtifactSha256 = if (runtimeApply.state == AndroidRuntimeApplyState.Applied) configHash else null,
        configCoreLineage = configCoreStateVersion?.lineage,
        configCoreGeneration = configCoreStateVersion?.generation,
        profileID = profileID,
        smartRouting = smartRouting,
        clashPort = clashPort,
        updatedUnixMs = updatedAt,
        runtimeApplyState = runtimeApply.state.wireValue,
        runtimeTargetLineage = runtimeApply.targetCoreStateVersion?.lineage,
        runtimeTargetGeneration = runtimeApply.targetCoreStateVersion?.generation,
        runtimeAppliedLineage = runtimeApply.appliedCoreStateVersion?.lineage,
        runtimeAppliedGeneration = runtimeApply.appliedCoreStateVersion?.generation,
        runtimeError = runtimeApply.error,
        runtimeRecoveryRequired = runtimeApply.recoveryRequired,
    )

    private fun AndroidPlatformSessionRow.toModel(
        artifact: AndroidPlatformArtifactRow?,
    ): AndroidTunnelSession {
        val parsedPhase = AndroidTunnelSessionPhase.parse(phase)
        if (
            appliedArtifactSha256 != null && !TOKEN_PATTERN.matches(appliedArtifactSha256) ||
            runtimeApplyState == AndroidRuntimeApplyState.Applied.wireValue &&
                appliedArtifactSha256 != desiredArtifactSha256
        ) {
            corrupt("normalized session applied artifact identity is invalid")
        }
        val config = if (parsedPhase == AndroidTunnelSessionPhase.Stopped) {
            if (artifact != null || desiredArtifactSha256 != null) {
                corrupt("stopped normalized session references a tunnel artifact")
            }
            null
        } else {
            val exactArtifact = artifact ?: corrupt("active normalized session has no tunnel artifact")
            if (exactArtifact.sha256 != desiredArtifactSha256) {
                corrupt("normalized session artifact reference does not match its row")
            }
            val bytes = exactArtifact.configBytes()
            if (
                bytes.isEmpty() ||
                bytes.size > MAX_ARTIFACT_BYTES ||
                exactArtifact.sizeBytes != bytes.size.toLong() ||
                sha256(bytes) != exactArtifact.sha256
            ) {
                corrupt("normalized tunnel artifact bytes do not match their immutable identity")
            }
            decodeUtf8(bytes, "tunnel artifact")
        }
        return AndroidTunnelSession(
            phase = parsedPhase,
            ref = AndroidTunnelSessionRef(token, generation),
            revision = revision,
            config = config,
            configHash = desiredArtifactSha256,
            configCoreStateVersion = stateVersion(configCoreLineage, configCoreGeneration, "config Core"),
            profileID = profileID,
            smartRouting = smartRouting,
            clashPort = clashPort,
            updatedAt = updatedUnixMs,
            runtimeApply = AndroidRuntimeApplyOutcome(
                state = AndroidRuntimeApplyState.parse(runtimeApplyState),
                targetCoreStateVersion = stateVersion(
                    runtimeTargetLineage,
                    runtimeTargetGeneration,
                    "runtime target",
                ),
                appliedCoreStateVersion = stateVersion(
                    runtimeAppliedLineage,
                    runtimeAppliedGeneration,
                    "runtime applied",
                ),
                error = runtimeError,
                recoveryRequired = runtimeRecoveryRequired,
            ),
        )
    }

    private fun AndroidHostCommandRecord.toRow(): AndroidPlatformHostCommandRow =
        AndroidPlatformHostCommandRow(
            logicalID = ref.logicalID,
            operation = ref.operation.protoSymbol,
            payloadFingerprint = ref.payloadFingerprint,
            canonicalPayload = canonicalPayload,
            phase = phase.wireValue,
            state = state.wireValue,
            createdUnixMs = createdUnixMs,
            updatedUnixMs = updatedUnixMs,
            expiresUnixMs = ref.expiresUnixMs,
            terminalUnixMs = terminalUnixMs,
            targetToken = targetSession?.ref?.token,
            targetGeneration = targetSession?.ref?.generation,
            targetRevision = targetSession?.revision,
            targetUpdatedUnixMs = targetSession?.updatedUnixMs,
            resultJSON = resultJSON,
            errorCode = error?.code?.wireValue,
            errorMessage = error?.message,
            errorRetryable = error?.retryable,
        )

    private fun AndroidPlatformHostCommandRow.toModel(): AndroidHostCommandRecord {
        val targetValues = listOf(targetToken, targetGeneration, targetRevision, targetUpdatedUnixMs)
        val target = when (targetValues.count { it != null }) {
            0 -> null
            4 -> AndroidTunnelSessionCursor(
                ref = AndroidTunnelSessionRef(requireNotNull(targetToken), requireNotNull(targetGeneration)),
                revision = requireNotNull(targetRevision),
                updatedUnixMs = requireNotNull(targetUpdatedUnixMs),
            )
            else -> corrupt("normalized host command contains a partial target cursor")
        }
        val errorValues = listOf(errorCode, errorMessage, errorRetryable)
        val error = when (errorValues.count { it != null }) {
            0 -> null
            3 -> AndroidHostCommandError(
                code = AndroidHostCommandErrorCode.parse(requireNotNull(errorCode)),
                message = requireNotNull(errorMessage),
                retryable = requireNotNull(errorRetryable),
            )
            else -> corrupt("normalized host command contains a partial error")
        }
        return AndroidHostCommandRecord(
            ref = AndroidHostCommandRef(
                logicalID = logicalID,
                operation = AndroidHostCommandOperation.parse(operation),
                payloadFingerprint = payloadFingerprint,
                createdUnixMs = createdUnixMs,
                expiresUnixMs = expiresUnixMs,
            ),
            canonicalPayload = canonicalPayload,
            phase = AndroidHostCommandPhase.parse(phase),
            state = AndroidHostCommandState.parse(state),
            createdUnixMs = createdUnixMs,
            updatedUnixMs = updatedUnixMs,
            terminalUnixMs = terminalUnixMs,
            targetSession = target,
            resultJSON = resultJSON,
            error = error,
        )
    }

    private fun validateEnvelope(value: AndroidPlatformStateEnvelope) {
        if (!AndroidHostStateVersion.isCanonical(
                value.hostStateVersion.lineage,
                value.hostStateVersion.generation,
            )
        ) {
            invalid("host state version is invalid")
        }
        if (value.dedupeFloorUnixMs < 0) invalid("dedupe floor is negative")
        if (value.tunnelSession != null && value.corruptTunnelSnapshot != null) {
            invalid("tunnel session and corrupt evidence are mutually exclusive")
        }
        value.preferences?.let { preferences ->
            if (
                preferences.languageTag.isBlank() ||
                preferences.languageTag.length > AndroidPlatformPreferences.MAX_LANGUAGE_TAG_LENGTH ||
                preferences.languageTag.any(Char::isISOControl) ||
                preferences.generation <= 0
            ) {
                invalid("platform preferences are invalid")
            }
        }
        value.tunnelSession?.let(AndroidTunnelSessionCanonicalPolicy::validate)
        validatePermissions(value)
        if (value.hostCommands.size > AndroidPlatformStateCanonicalPolicy.MAX_HOST_COMMAND_RECORDS) {
            invalid("platform state contains too many host commands")
        }
        value.hostCommands.forEach { (logicalID, command) ->
            if (logicalID != command.ref.logicalID) invalid("host command map key does not match logical ID")
            AndroidPlatformStateCanonicalPolicy.validateHostCommand(
                command,
                value.dedupeFloorUnixMs,
            )
        }
        validateWaitingStartOwnership(value)
    }

    private fun validatePermissions(value: AndroidPlatformStateEnvelope) {
        val permissions = value.permissionRequests
        if (permissions.size > AndroidPlatformStateCanonicalPolicy.MAX_PERMISSION_REQUESTS) {
            invalid("platform state contains too many VPN permission requests")
        }
        if (
            permissions.map { it.requestCode }.distinct().size != permissions.size ||
            permissions.map { it.ref }.distinct().size != permissions.size
        ) {
            invalid("platform state contains duplicate VPN permission requests")
        }
        permissions.forEach { request ->
            if (
                request.requestCode !in AndroidHostVpnPermissionPolicy.FIRST_REQUEST_CODE..
                AndroidHostVpnPermissionPolicy.LAST_REQUEST_CODE ||
                !TOKEN_PATTERN.matches(request.ref.token) ||
                request.ref.generation <= 0 ||
                request.requestedAt <= 0
            ) {
                invalid("VPN permission request is invalid")
            }
        }
        val session = value.tunnelSession
        if (session?.phase == AndroidTunnelSessionPhase.PendingPermission) {
            if (permissions.size != 1 || permissions.single().ref != session.ref) {
                invalid("pending tunnel session must own one exact VPN permission request")
            }
        } else if (permissions.isNotEmpty()) {
            invalid("VPN permission request has no exact pending tunnel session")
        }
    }

    private fun validateWaitingStartOwnership(value: AndroidPlatformStateEnvelope) {
        val waiting = value.hostCommands.values.filter { command ->
            command.ref.operation == AndroidHostCommandOperation.StartTunnel &&
                command.phase == AndroidHostCommandPhase.WaitingExternal &&
                command.state == AndroidHostCommandState.Running
        }
        if (value.permissionRequests.isEmpty()) {
            if (waiting.isNotEmpty()) invalid("waiting StartTunnel has no permission request")
            return
        }
        val pending = value.tunnelSession ?: invalid("permission request has no tunnel session")
        val cursor = AndroidTunnelSessionCursor(pending.ref, pending.revision, pending.updatedAt)
        if (waiting.size != 1 || waiting.single().targetSession != cursor) {
            invalid("VPN permission request does not have one exact waiting StartTunnel owner")
        }
    }

    private fun stateVersion(
        lineage: String?,
        generation: Long?,
        field: String,
    ): AndroidCoreStateVersion? {
        if ((lineage == null) != (generation == null)) corrupt("$field StateVersion is partial")
        if (lineage == null) return null
        if (!AndroidCoreStateVersion.isCanonical(lineage, requireNotNull(generation))) {
            corrupt("$field StateVersion is invalid")
        }
        return AndroidCoreStateVersion(lineage, generation)
    }

    private fun decodeUtf8(bytes: ByteArray, field: String): String = try {
        StandardCharsets.UTF_8.newDecoder()
            .onMalformedInput(CodingErrorAction.REPORT)
            .onUnmappableCharacter(CodingErrorAction.REPORT)
            .decode(ByteBuffer.wrap(bytes))
            .toString()
    } catch (error: Exception) {
        throw AndroidPlatformStateStoreCorruptException("$field is not valid UTF-8", error)
    }

    private fun sha256(bytes: ByteArray): String = MessageDigest.getInstance("SHA-256")
        .digest(bytes)
        .toLowercaseHex()

    private fun owned(value: AndroidPlatformStateEnvelope): AndroidPlatformStateEnvelope = value.copy(
        permissionRequests = value.permissionRequests.toList(),
        hostCommands = value.hostCommands.toMap(),
    )

    private inline fun <Value> encodeProtect(block: () -> Value): Value = try {
        block()
    } catch (error: AndroidPlatformStateStoreException) {
        throw error
    } catch (error: Exception) {
        throw AndroidPlatformStateStoreValidationException(
            "platform state cannot be encoded as normalized rows: ${error.message}",
            error,
        )
    }

    private inline fun <Value> decodeProtect(block: () -> Value): Value = try {
        block()
    } catch (error: AndroidPlatformStateStoreCorruptException) {
        throw error
    } catch (error: Exception) {
        throw AndroidPlatformStateStoreCorruptException(
            "normalized platform state is corrupt: ${error.message}",
            error,
        )
    }

    private fun invalid(message: String): Nothing =
        throw AndroidPlatformStateStoreValidationException(message)

    private fun corrupt(message: String): Nothing =
        throw AndroidPlatformStateStoreCorruptException(message)

    private val TOKEN_PATTERN = Regex("[0-9a-f]{64}")
}
