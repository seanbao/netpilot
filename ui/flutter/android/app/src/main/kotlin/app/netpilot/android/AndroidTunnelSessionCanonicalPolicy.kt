package app.netpilot.android

import java.nio.charset.StandardCharsets
import java.security.MessageDigest

/** Canonical model policy used by normalized SQLite rows and artifact preparation. */
internal object AndroidTunnelSessionCanonicalPolicy {
    fun configHash(config: String): String = MessageDigest.getInstance("SHA-256")
        .digest(config.toByteArray(StandardCharsets.UTF_8))
        .toLowercaseHex()

    fun validate(session: AndroidTunnelSession) {
        if (!TOKEN_PATTERN.matches(session.ref.token)) {
            corrupt("invalid tunnel session token")
        }
        if (session.ref.generation <= 0 || session.revision <= 0 || session.updatedAt <= 0) {
            corrupt("invalid tunnel session counters")
        }
        if (session.phase == AndroidTunnelSessionPhase.Stopped) {
            if (
                session.config != null ||
                session.configHash != null ||
                session.configCoreStateVersion != null ||
                session.profileID != null ||
                session.smartRouting != null ||
                session.clashPort != null
            ) {
                corrupt("stopped tunnel session contains active fields")
            }
        } else {
            val config = session.config
                ?.takeIf { it.isNotBlank() }
                ?: corrupt("active tunnel session config is missing")
            val hash = session.configHash
                ?.takeIf(HASH_PATTERN::matches)
                ?: corrupt("active tunnel session hash is invalid")
            if (
                !MessageDigest.isEqual(
                    hash.toByteArray(StandardCharsets.US_ASCII),
                    configHash(config).toByteArray(StandardCharsets.US_ASCII),
                )
            ) {
                corrupt("active tunnel session hash mismatch")
            }
            if (session.configCoreStateVersion == null) {
                corrupt("active tunnel session config StateVersion is missing")
            }
            if (session.profileID.isNullOrBlank()) {
                corrupt("active tunnel session profile is missing")
            }
            if (session.smartRouting == null || session.clashPort !in 0..65535) {
                corrupt("active tunnel session routing fields are invalid")
            }
        }
        validateRuntimeApply(session.phase, session.runtimeApply)
    }

    private fun validateRuntimeApply(
        phase: AndroidTunnelSessionPhase,
        outcome: AndroidRuntimeApplyOutcome,
    ) {
        val target = outcome.targetCoreStateVersion
        val applied = outcome.appliedCoreStateVersion
        val error = outcome.error
        if (target != null && applied != null && !target.sameLineage(applied)) {
            corrupt("runtime apply StateVersions use different lineages")
        }
        if (
            error.length > AndroidRuntimeApplyOutcome.MAX_ERROR_LENGTH ||
            AndroidRuntimeApplyOutcome.sanitizeError(error) != error
        ) {
            corrupt("runtime apply error is invalid")
        }
        when (outcome.state) {
            AndroidRuntimeApplyState.NotRequired -> if (
                applied != null || error.isNotEmpty() || outcome.recoveryRequired
            ) {
                corrupt("not-required runtime apply outcome is invalid")
            }
            AndroidRuntimeApplyState.Pending -> if (
                target == null ||
                (applied != null && applied.generation > target.generation) ||
                outcome.recoveryRequired
            ) {
                corrupt("pending runtime apply outcome is invalid")
            }
            AndroidRuntimeApplyState.Applied -> if (
                target == null || applied != target || error.isNotEmpty() || outcome.recoveryRequired
            ) {
                corrupt("applied runtime apply outcome is invalid")
            }
            AndroidRuntimeApplyState.Failed -> if (
                target == null ||
                (applied != null && applied.generation > target.generation) ||
                error.isEmpty() ||
                (
                    phase == AndroidTunnelSessionPhase.Stopped &&
                        applied == target &&
                        !outcome.recoveryRequired
                )
            ) {
                corrupt("failed runtime apply outcome is invalid")
            }
        }
    }

    private fun corrupt(message: String): Nothing = throw AndroidTunnelSessionCorruptException(message)

    private val TOKEN_PATTERN = Regex("[0-9a-f]{64}")
    private val HASH_PATTERN = Regex("[0-9a-f]{64}")
}
