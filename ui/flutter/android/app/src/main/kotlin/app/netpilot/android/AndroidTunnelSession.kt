package app.netpilot.android

import java.security.MessageDigest

internal enum class AndroidTunnelSessionPhase(val wireValue: String) {
    PendingPermission("pending_permission"),
    Active("active"),
    Stopped("stopped"),
    ;

    companion object {
        fun parse(value: String): AndroidTunnelSessionPhase =
            entries.singleOrNull { it.wireValue == value }
                ?: throw AndroidTunnelSessionCorruptException("unknown tunnel session phase")
    }
}

internal data class AndroidTunnelSessionRef(
    val token: String,
    val generation: Long,
)

/** Stable identity of the exact undecodable session bytes presented for recovery. */
internal data class AndroidCorruptTunnelSnapshot(
    val sha256: String,
    val sizeBytes: Long,
) {
    init {
        require(SHA256_PATTERN.matches(sha256)) { "corrupt tunnel snapshot digest is invalid" }
        require(sizeBytes >= 0) { "corrupt tunnel snapshot size is invalid" }
    }

    companion object {
        private val SHA256_PATTERN = Regex("[0-9a-f]{64}")

        fun fromBytes(bytes: ByteArray): AndroidCorruptTunnelSnapshot {
            val digest = MessageDigest.getInstance("SHA-256")
                .digest(bytes)
                .toLowercaseHex()
            return AndroidCorruptTunnelSnapshot(digest, bytes.size.toLong())
        }
    }
}

internal enum class AndroidRuntimeApplyState(val wireValue: String) {
    NotRequired("not_required"),
    Pending("pending"),
    Applied("applied"),
    Failed("failed"),
    ;

    companion object {
        fun parse(value: String): AndroidRuntimeApplyState =
            entries.singleOrNull { it.wireValue == value }
                ?: throw AndroidTunnelSessionCorruptException("unknown runtime apply state")
    }
}

internal data class AndroidRuntimeApplyOutcome(
    val state: AndroidRuntimeApplyState,
    val targetCoreStateVersion: AndroidCoreStateVersion?,
    val appliedCoreStateVersion: AndroidCoreStateVersion?,
    val error: String,
    val recoveryRequired: Boolean = false,
) {
    companion object {
        const val MAX_ERROR_LENGTH = 512

        fun notRequired(targetCoreStateVersion: AndroidCoreStateVersion? = null): AndroidRuntimeApplyOutcome =
            AndroidRuntimeApplyOutcome(
                state = AndroidRuntimeApplyState.NotRequired,
                targetCoreStateVersion = targetCoreStateVersion,
                appliedCoreStateVersion = null,
                error = "",
            )

        fun pending(
            targetCoreStateVersion: AndroidCoreStateVersion,
            appliedCoreStateVersion: AndroidCoreStateVersion? = null,
            error: String = "",
        ): AndroidRuntimeApplyOutcome = AndroidRuntimeApplyOutcome(
            state = AndroidRuntimeApplyState.Pending,
            targetCoreStateVersion = targetCoreStateVersion,
            appliedCoreStateVersion = appliedCoreStateVersion,
            error = sanitizeError(error),
        )

        fun applied(coreStateVersion: AndroidCoreStateVersion): AndroidRuntimeApplyOutcome =
            AndroidRuntimeApplyOutcome(
                state = AndroidRuntimeApplyState.Applied,
                targetCoreStateVersion = coreStateVersion,
                appliedCoreStateVersion = coreStateVersion,
                error = "",
            )

        fun failed(
            targetCoreStateVersion: AndroidCoreStateVersion,
            appliedCoreStateVersion: AndroidCoreStateVersion?,
            error: String,
            recoveryRequired: Boolean = false,
        ): AndroidRuntimeApplyOutcome = AndroidRuntimeApplyOutcome(
            state = AndroidRuntimeApplyState.Failed,
            targetCoreStateVersion = targetCoreStateVersion,
            appliedCoreStateVersion = appliedCoreStateVersion,
            error = sanitizeError(error).ifBlank { "runtime apply failed" },
            recoveryRequired = recoveryRequired,
        )

        fun sanitizeError(value: String): String = redactHttpUrlSecrets(value)
            .replace(Regex("[\\r\\n\\t\\u0000-\\u001f\\u007f]+"), " ")
            .replace(Regex(" +"), " ")
            .trim()
            .take(MAX_ERROR_LENGTH)
    }
}

internal data class AndroidTunnelSession(
    val phase: AndroidTunnelSessionPhase,
    val ref: AndroidTunnelSessionRef,
    val revision: Long,
    val config: String?,
    val configHash: String?,
    val profileID: String?,
    val smartRouting: Boolean?,
    val clashPort: Int?,
    val updatedAt: Long,
    /** Sole durable owner of the post-commit Android native-apply stage. */
    val runtimeApply: AndroidRuntimeApplyOutcome = AndroidRuntimeApplyOutcome.notRequired(),
    /** Provenance of [config], independent from the current process-native APPLIED proof. */
    val configCoreStateVersion: AndroidCoreStateVersion? = null,
) {
    override fun toString(): String =
        "AndroidTunnelSession(phase=$phase, ref=$ref, revision=$revision, config=[redacted], " +
            "configHash=$configHash, profileID=$profileID, smartRouting=$smartRouting, " +
            "clashPort=$clashPort, updatedAt=$updatedAt, runtimeApply=$runtimeApply, " +
            "configCoreStateVersion=$configCoreStateVersion)"
}

internal class AndroidTunnelSessionCorruptException(
    message: String,
    cause: Throwable? = null,
    val snapshot: AndroidCorruptTunnelSnapshot? = null,
) : IllegalStateException(message, cause)
