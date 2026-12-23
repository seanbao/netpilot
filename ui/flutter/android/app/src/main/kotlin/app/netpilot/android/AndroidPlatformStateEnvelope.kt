package app.netpilot.android

import java.security.MessageDigest

/** Identity of corrupt bytes from the complete platform envelope, never tunnel recovery proof. */
internal data class AndroidCorruptPlatformStateSnapshot(
    val sha256: String,
    val sizeBytes: Long,
) {
    init {
        require(Regex("[0-9a-f]{64}").matches(sha256)) { "platform snapshot digest is invalid" }
        require(sizeBytes >= 0) { "platform snapshot size is invalid" }
    }

    companion object {
        fun fromBytes(bytes: ByteArray): AndroidCorruptPlatformStateSnapshot {
            val digest = MessageDigest.getInstance("SHA-256")
                .digest(bytes)
                .toLowercaseHex()
            return AndroidCorruptPlatformStateSnapshot(digest, bytes.size.toLong())
        }
    }
}

/**
 * Durable identity of one Android platform-state snapshot.
 *
 * This version is intentionally independent from Core's [AndroidCoreStateVersion]. Neither
 * generation can be used as evidence that a snapshot owned by the other authority was applied.
 */
internal data class AndroidHostStateVersion(
    val lineage: String,
    val generation: Long,
) {
    init {
        require(isCanonical(lineage, generation)) { "host state version is not canonical" }
    }

    fun sameLineage(other: AndroidHostStateVersion): Boolean = lineage == other.lineage

    companion object {
        private val LINEAGE_PATTERN = Regex("h1:[0-9a-f]{32}")

        fun isCanonical(lineage: String, generation: Long): Boolean =
            LINEAGE_PATTERN.matches(lineage) && generation > 0
    }
}

/** The single durable UI/tunnel preference revision owned by the Android host. */
internal data class AndroidPlatformPreferences(
    val languageTag: String,
    val smartRouting: Boolean,
    val generation: Long,
    val quickSettingsHintAcknowledged: Boolean = false,
    val profileIntroductionSha256: String = "",
    val startupSelfTestDisabled: Boolean = false,
) {
    init {
        require(languageTag.isNotBlank()) { "platform language tag is blank" }
        require(languageTag.length <= MAX_LANGUAGE_TAG_LENGTH) { "platform language tag is too long" }
        require(languageTag.none(Char::isISOControl)) { "platform language tag contains control characters" }
        require(generation > 0) { "platform preferences generation must be positive" }
        require(validProfileIntroductionSha256(profileIntroductionSha256)) {
            "platform profile introduction fingerprint is invalid"
        }
    }

    companion object {
        const val MAX_LANGUAGE_TAG_LENGTH = 64

        fun validProfileIntroductionSha256(value: String): Boolean =
            value.isEmpty() || value.length == 64 && value.all { it in '0'..'9' || it in 'a'..'f' }
    }
}

/** Platform-host operations whose effects must share the envelope's atomic commit boundary. */
internal enum class AndroidHostCommandOperation(
    val protoSymbol: String,
    val fieldNumber: Int,
) {
    UpdateUiPreferences("OPERATION_UPDATE_UI_PREFERENCES", 204),
    ApplyTunnelPreferences("OPERATION_APPLY_TUNNEL_PREFERENCES", 205),
    StartTunnel("OPERATION_START_TUNNEL", 212),
    StopTunnel("OPERATION_STOP_TUNNEL", 213),
    RecoverTunnelSession("OPERATION_RECOVER_TUNNEL_SESSION", 215),
    /** Android-internal consequence of an already committed Core runtime mutation. */
    ReconcileCoreRuntimeMutation("INTERNAL_RECONCILE_CORE_RUNTIME_MUTATION", 0),
    /** Android-internal durable watermark for an observed committed Core runtime snapshot. */
    ReconcileCoreRuntimeSnapshot("INTERNAL_RECONCILE_CORE_RUNTIME_SNAPSHOT", 0),
    /** Android-internal obligation to rebuild an Active durable owner after process loss. */
    RestoreNativeRuntime("INTERNAL_RESTORE_NATIVE_RUNTIME", 0),
    ;

    companion object {
        fun parse(value: String): AndroidHostCommandOperation =
            entries.singleOrNull { it.protoSymbol == value }
                ?: throw IllegalArgumentException("unsupported host command operation")
    }
}

internal fun AndroidHostCommandOperation.isReloadOperation(): Boolean =
    this == AndroidHostCommandOperation.ApplyTunnelPreferences ||
        this == AndroidHostCommandOperation.ReconcileCoreRuntimeMutation ||
        this == AndroidHostCommandOperation.ReconcileCoreRuntimeSnapshot

internal fun AndroidHostCommandOperation.isCoreRuntimeReconcileOperation(): Boolean =
    this == AndroidHostCommandOperation.ReconcileCoreRuntimeMutation ||
        this == AndroidHostCommandOperation.ReconcileCoreRuntimeSnapshot

/** Internal operations are durable Host evidence, never part of the control.v1 public surface. */
internal fun AndroidHostCommandOperation.isInternalOperation(): Boolean = fieldNumber == 0

/** Android projection of control.v1 MutationRef for a durable platform-host command. */
internal data class AndroidHostCommandRef(
    val logicalID: String,
    val operation: AndroidHostCommandOperation,
    val payloadFingerprint: String,
    val createdUnixMs: Long,
    val expiresUnixMs: Long,
)

internal enum class AndroidHostCommandPhase(val wireValue: String) {
    Preparing("preparing"),
    WaitingExternal("waiting_external"),
    Dispatched("dispatched"),
    Settled("settled"),
    ;

    companion object {
        fun parse(value: String): AndroidHostCommandPhase =
            entries.singleOrNull { it.wireValue == value }
                ?: throw IllegalArgumentException("unsupported host command phase")
    }
}

/** NOT_FOUND is a query outcome and is deliberately impossible inside the durable map. */
internal enum class AndroidHostCommandState(
    val wireValue: String,
    val terminal: Boolean,
) {
    Reserved("reserved", false),
    Running("running", false),
    Committed("committed", true),
    RejectedTerminal("rejected_terminal", true),
    Unknown("unknown", false),
    OutcomeEvicted("outcome_evicted", true),
    Expired("expired", true),
    ;

    companion object {
        fun parse(value: String): AndroidHostCommandState =
            entries.singleOrNull { it.wireValue == value }
                ?: throw IllegalArgumentException("unsupported host command state")
    }
}

/** Exact compare-and-set target captured when a host command is admitted. */
internal data class AndroidTunnelSessionCursor(
    val ref: AndroidTunnelSessionRef,
    val revision: Long,
    val updatedUnixMs: Long,
)

internal enum class AndroidHostCommandErrorCode(val wireValue: String) {
    InvalidArgument("invalid_argument"),
    NotFound("not_found"),
    Conflict("conflict"),
    FailedPrecondition("failed_precondition"),
    PermissionDenied("permission_denied"),
    Unavailable("unavailable"),
    DeadlineExceeded("deadline_exceeded"),
    Cancelled("cancelled"),
    UnsupportedOperation("unsupported_operation"),
    PersistenceFailed("persistence_failed"),
    Internal("internal"),
    ProtocolMismatch("protocol_mismatch"),
    ;

    companion object {
        fun parse(value: String): AndroidHostCommandErrorCode =
            entries.singleOrNull { it.wireValue == value }
                ?: throw IllegalArgumentException("unsupported host command error code")
    }
}

/** Redacted terminal platform-host error that is safe to replay across transport retries. */
internal data class AndroidHostCommandError(
    val code: AndroidHostCommandErrorCode,
    val message: String,
    val retryable: Boolean,
)

/**
 * One durable command record.
 *
 * [canonicalPayload] and [resultJSON] are canonical JSON values, not arbitrary presentation text.
 * The codec proves their byte bounds and binds the payload SHA-256 to [ref].
 */
internal data class AndroidHostCommandRecord(
    val ref: AndroidHostCommandRef,
    val canonicalPayload: String,
    val phase: AndroidHostCommandPhase,
    val state: AndroidHostCommandState,
    val createdUnixMs: Long,
    val updatedUnixMs: Long,
    val terminalUnixMs: Long?,
    val targetSession: AndroidTunnelSessionCursor? = null,
    val resultJSON: String? = null,
    val error: AndroidHostCommandError? = null,
)

/**
 * Compatibility-free read projection of [AndroidPlatformStateAuthority].
 *
 * This value is never persisted or written back. It intentionally omits effect histories,
 * lifecycle ownership, and artifact fences, so treating it as a mutation candidate would erase
 * parts of the SQLite authority.
 */
internal data class AndroidPlatformStateEnvelope(
    val hostStateVersion: AndroidHostStateVersion,
    val tunnelSession: AndroidTunnelSession?,
    val corruptTunnelSnapshot: AndroidCorruptTunnelSnapshot? = null,
    val preferences: AndroidPlatformPreferences?,
    val permissionRequests: List<AndroidVpnPermissionRequestRegistration>,
    val hostCommands: Map<String, AndroidHostCommandRecord>,
    val dedupeFloorUnixMs: Long,
)
