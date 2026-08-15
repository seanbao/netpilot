package app.netpilot.android

import java.nio.CharBuffer
import java.nio.charset.CodingErrorAction
import java.nio.charset.StandardCharsets
import java.security.MessageDigest

/** Exact config/session materialization supplied to the pure projection policy. */
internal data class AndroidPlatformTunnelSessionMaterialization(
    val cursor: AndroidTunnelSessionCursor,
    val descriptor: AndroidTunnelArtifactDescriptor,
    val config: String,
    val profileID: String,
    val clashPort: Int,
) {
    init {
        validateMaterialization(this)
    }

    override fun toString(): String =
        "AndroidPlatformTunnelSessionMaterialization(cursor=$cursor, descriptor=$descriptor, " +
            "config=[redacted], profileID=$profileID, clashPort=$clashPort)"
}

/** Authority subset changed by tunnel-session transitions. */
internal data class AndroidPlatformTunnelSessionProjection(
    val hostStateVersion: AndroidHostStateVersion,
    val tunnelSession: AndroidTunnelSession?,
    val corruptTunnelSnapshot: AndroidCorruptTunnelSnapshot?,
) {
    init {
        require(
            corruptTunnelSnapshot == null ||
                tunnelSession?.phase in setOf(null, AndroidTunnelSessionPhase.Stopped),
        ) {
            "corrupt snapshot can coexist only with an absent or stopped tunnel session"
        }
    }
}

internal class AndroidPlatformTunnelSessionTransitionException(
    message: String,
) : IllegalStateException(message)

/**
 * Pure policy for the Authority's session/corrupt-evidence projection.
 *
 * The target HostVersion records every proof commit. Permission and native proof transitions never
 * invent a second session revision: once the artifact lifecycle has created a desired cursor, that
 * exact cursor remains the session cursor until an explicit rollback or replacement transition.
 */
internal object AndroidPlatformTunnelSessionTransitionPolicy {
    fun startDesired(
        current: AndroidPlatformTunnelSessionProjection,
        committedHostStateVersion: AndroidHostStateVersion,
        desired: AndroidPlatformTunnelSessionMaterialization,
        phase: AndroidTunnelSessionPhase,
    ): AndroidPlatformTunnelSessionProjection {
        if (phase !in START_DESIRED_PHASES) {
            fail("Start desired session phase must be pending-permission or active")
        }
        val expected = desired.pendingSession(phase, appliedSource = null)
        return commit(current, committedHostStateVersion, expected, corrupt = null) {
            requireProjection(current)
            if (current.corruptTunnelSnapshot != null) {
                fail("Start cannot replace corrupt tunnel evidence")
            }
            if (current.tunnelSession?.phase !in setOf(null, AndroidTunnelSessionPhase.Stopped)) {
                fail("Start requires an absent or stopped tunnel session")
            }
            validateReplacementCursor(current.tunnelSession?.cursor(), desired.cursor, "Start")
            current.tunnelSession?.configCoreStateVersion?.let { previousSource ->
                requireNonRegressingSource(previousSource, desired.descriptor.sourceStateVersion, "Start")
            }
        }
    }

    fun grantPermission(
        current: AndroidPlatformTunnelSessionProjection,
        committedHostStateVersion: AndroidHostStateVersion,
        desired: AndroidPlatformTunnelSessionMaterialization,
    ): AndroidPlatformTunnelSessionProjection {
        val pending = desired.pendingSession(AndroidTunnelSessionPhase.PendingPermission, null)
        val active = desired.pendingSession(AndroidTunnelSessionPhase.Active, null)
        return commit(current, committedHostStateVersion, active, corrupt = null) {
            requireExactSession(current, pending, "permission grant")
        }
    }

    fun denyPermission(
        current: AndroidPlatformTunnelSessionProjection,
        committedHostStateVersion: AndroidHostStateVersion,
        desired: AndroidPlatformTunnelSessionMaterialization,
        stoppedCursor: AndroidTunnelSessionCursor,
    ): AndroidPlatformTunnelSessionProjection {
        val pending = desired.pendingSession(AndroidTunnelSessionPhase.PendingPermission, null)
        val stopped = stoppedSession(
            stoppedCursor,
            AndroidRuntimeApplyOutcome.notRequired(desired.descriptor.sourceStateVersion),
        )
        return commit(current, committedHostStateVersion, stopped, corrupt = null) {
            requireExactSession(current, pending, "permission denial")
            validateReplacementCursor(desired.cursor, stoppedCursor, "permission denial")
        }
    }

    fun nativeStartSucceeded(
        current: AndroidPlatformTunnelSessionProjection,
        committedHostStateVersion: AndroidHostStateVersion,
        desired: AndroidPlatformTunnelSessionMaterialization,
    ): AndroidPlatformTunnelSessionProjection {
        val expected = desired.appliedSession()
        return commit(current, committedHostStateVersion, expected, corrupt = null) {
            requireNativeProofSource(
                current = current,
                desired = desired,
                appliedSource = null,
                operation = "native Start success",
                allowUnknownBaseline = true,
            )
        }
    }

    /**
     * Replaces only the process-owned session cursor while retaining the exact durable config.
     * The missing native owner is represented as Active/Pending with no applied source proof.
     */
    fun runtimeRecoveryDesired(
        current: AndroidPlatformTunnelSessionProjection,
        committedHostStateVersion: AndroidHostStateVersion,
        applied: AndroidPlatformTunnelSessionMaterialization,
        desired: AndroidPlatformTunnelSessionMaterialization,
    ): AndroidPlatformTunnelSessionProjection {
        if (
            desired.descriptor != applied.descriptor ||
            desired.config != applied.config ||
            desired.profileID != applied.profileID ||
            desired.clashPort != applied.clashPort
        ) {
            fail("native runtime recovery changed durable tunnel materialization")
        }
        val expected = desired.pendingSession(AndroidTunnelSessionPhase.Active, appliedSource = null)
        return commit(current, committedHostStateVersion, expected, corrupt = null) {
            requireExactSession(current, applied.appliedSession(), "native runtime recovery")
            validateReplacementCursor(applied.cursor, desired.cursor, "native runtime recovery")
        }
    }

    /**
     * Replaces an owner-absent active session with a newer Core snapshot materialization.
     *
     * The resulting Active session is still Pending native application. No historical applied
     * source is projected because the replacement path is a cold Start, not a live Reload.
     */
    fun coreSnapshotRecoveryDesired(
        current: AndroidPlatformTunnelSessionProjection,
        committedHostStateVersion: AndroidHostStateVersion,
        applied: AndroidPlatformTunnelSessionMaterialization,
        desired: AndroidPlatformTunnelSessionMaterialization,
    ): AndroidPlatformTunnelSessionProjection {
        val previousSource = applied.descriptor.sourceStateVersion
        val desiredSource = desired.descriptor.sourceStateVersion
        if (
            !desiredSource.sameLineage(previousSource) ||
            desiredSource.generation <= previousSource.generation ||
            desired.profileID != applied.profileID ||
            desired.clashPort != applied.clashPort ||
            desired.descriptor.smartRouting != applied.descriptor.smartRouting
        ) {
            fail("Core snapshot recovery changes immutable metadata or does not advance StateVersion")
        }
        validateReplacementCursor(applied.cursor, desired.cursor, "Core snapshot recovery")
        val expected = desired.pendingSession(
            AndroidTunnelSessionPhase.Active,
            appliedSource = null,
        )
        return commit(current, committedHostStateVersion, expected, corrupt = null) {
            requireExactSession(current, applied.appliedSession(), "Core snapshot recovery")
        }
    }

    fun nativeStartUnknown(
        current: AndroidPlatformTunnelSessionProjection,
        committedHostStateVersion: AndroidHostStateVersion,
        desired: AndroidPlatformTunnelSessionMaterialization,
        detail: String,
    ): AndroidPlatformTunnelSessionProjection = nativeStartFailure(
        current = current,
        committedHostStateVersion = committedHostStateVersion,
        desired = desired,
        detail = detail,
        recoveryRequired = true,
        allowUnknownBaseline = false,
    )

    fun nativeStartFailed(
        current: AndroidPlatformTunnelSessionProjection,
        committedHostStateVersion: AndroidHostStateVersion,
        desired: AndroidPlatformTunnelSessionMaterialization,
        detail: String,
        recoveryRequired: Boolean,
    ): AndroidPlatformTunnelSessionProjection = nativeStartFailure(
        current,
        committedHostStateVersion,
        desired,
        detail,
        recoveryRequired,
        allowUnknownBaseline = true,
    )

    fun reloadDesired(
        current: AndroidPlatformTunnelSessionProjection,
        committedHostStateVersion: AndroidHostStateVersion,
        applied: AndroidPlatformTunnelSessionMaterialization,
        desired: AndroidPlatformTunnelSessionMaterialization,
    ): AndroidPlatformTunnelSessionProjection {
        validateReloadPair(applied, desired)
        val expected = desired.pendingSession(
            AndroidTunnelSessionPhase.Active,
            applied.descriptor.sourceStateVersion,
        )
        return commit(current, committedHostStateVersion, expected, corrupt = null) {
            requireExactSession(current, applied.appliedSession(), "Reload desired")
        }
    }

    fun nativeReloadSucceeded(
        current: AndroidPlatformTunnelSessionProjection,
        committedHostStateVersion: AndroidHostStateVersion,
        applied: AndroidPlatformTunnelSessionMaterialization,
        desired: AndroidPlatformTunnelSessionMaterialization,
        previousRuntimeOwnerPresent: Boolean = true,
    ): AndroidPlatformTunnelSessionProjection {
        validateReloadPair(applied, desired)
        val expected = desired.appliedSession()
        return commit(current, committedHostStateVersion, expected, corrupt = null) {
            requireNativeProofSource(
                current = current,
                desired = desired,
                appliedSource = applied.descriptor.sourceStateVersion
                    .takeIf { previousRuntimeOwnerPresent },
                operation = "native Reload success",
                allowUnknownBaseline = true,
            )
        }
    }

    fun nativeReloadUnknown(
        current: AndroidPlatformTunnelSessionProjection,
        committedHostStateVersion: AndroidHostStateVersion,
        applied: AndroidPlatformTunnelSessionMaterialization,
        desired: AndroidPlatformTunnelSessionMaterialization,
        detail: String,
    ): AndroidPlatformTunnelSessionProjection = nativeReloadFailure(
        current = current,
        committedHostStateVersion = committedHostStateVersion,
        applied = applied,
        desired = desired,
        detail = detail,
        recoveryRequired = true,
        allowUnknownBaseline = false,
    )

    fun nativeReloadFailed(
        current: AndroidPlatformTunnelSessionProjection,
        committedHostStateVersion: AndroidHostStateVersion,
        applied: AndroidPlatformTunnelSessionMaterialization,
        desired: AndroidPlatformTunnelSessionMaterialization,
        detail: String,
        recoveryRequired: Boolean,
        previousRuntimeOwnerPresent: Boolean,
    ): AndroidPlatformTunnelSessionProjection = nativeReloadFailure(
        current,
        committedHostStateVersion,
        applied,
        desired,
        detail,
        recoveryRequired,
        allowUnknownBaseline = true,
        previousRuntimeOwnerPresent = previousRuntimeOwnerPresent,
    )

    fun rollbackReload(
        current: AndroidPlatformTunnelSessionProjection,
        committedHostStateVersion: AndroidHostStateVersion,
        desired: AndroidPlatformTunnelSessionMaterialization,
        exactApplied: AndroidPlatformTunnelSessionMaterialization,
        previousRuntimeOwnerPresent: Boolean,
    ): AndroidPlatformTunnelSessionProjection {
        validateReloadPair(exactApplied, desired)
        val expected = exactApplied.appliedSession()
        return commit(current, committedHostStateVersion, expected, corrupt = null) {
            val session = requireSession(current, "Reload rollback")
            requireMaterialization(session, desired, AndroidTunnelSessionPhase.Active, "Reload rollback")
            val runtime = session.runtimeApply
            if (
                runtime.state != AndroidRuntimeApplyState.Failed ||
                runtime.targetCoreStateVersion != desired.descriptor.sourceStateVersion ||
                runtime.appliedCoreStateVersion != exactApplied.descriptor.sourceStateVersion
                    .takeIf { previousRuntimeOwnerPresent } ||
                !runtime.recoveryRequired
            ) {
                fail("Reload rollback does not follow an exact failed desired session")
            }
        }
    }

    /** Keeps the failed desired session and records that restoring the old owner also failed. */
    fun nativeRollbackFailed(
        current: AndroidPlatformTunnelSessionProjection,
        committedHostStateVersion: AndroidHostStateVersion,
        applied: AndroidPlatformTunnelSessionMaterialization,
        desired: AndroidPlatformTunnelSessionMaterialization,
        detail: String,
        previousRuntimeOwnerPresent: Boolean,
    ): AndroidPlatformTunnelSessionProjection {
        validateReloadPair(applied, desired)
        requireFailureDetail(detail)
        val expected = desired.failedSession(
            appliedSource = applied.descriptor.sourceStateVersion
                .takeIf { previousRuntimeOwnerPresent },
            detail = detail,
            recoveryRequired = true,
        )
        return commit(current, committedHostStateVersion, expected, corrupt = null) {
            requireFailedReloadBaseline(
                current,
                applied,
                desired,
                "native Reload rollback failure",
                previousRuntimeOwnerPresent,
            )
        }
    }

    fun stopTombstone(
        current: AndroidPlatformTunnelSessionProjection,
        committedHostStateVersion: AndroidHostStateVersion,
        stoppedCursor: AndroidTunnelSessionCursor,
    ): AndroidPlatformTunnelSessionProjection {
        if (current.hostStateVersion == committedHostStateVersion) {
            requireStoppedReplay(current, stoppedCursor, "Stop")
            return current
        }
        requireNextHostVersion(current.hostStateVersion, committedHostStateVersion)
        requireProjection(current)
        val previous = requireSession(current, "Stop")
        if (previous.phase == AndroidTunnelSessionPhase.Stopped) {
            fail("Stop cannot replace an already stopped session with a new cursor")
        }
        validateReplacementCursor(previous.cursor(), stoppedCursor, "Stop")
        val runtime = if (previous.runtimeApply.state == AndroidRuntimeApplyState.Failed) {
            previous.runtimeApply
        } else {
            AndroidRuntimeApplyOutcome.notRequired(previous.runtimeApply.targetCoreStateVersion)
        }
        return AndroidPlatformTunnelSessionProjection(
            committedHostStateVersion,
            stoppedSession(stoppedCursor, runtime),
            null,
        )
    }

    fun nativeStartNotAppliedStopped(
        current: AndroidPlatformTunnelSessionProjection,
        committedHostStateVersion: AndroidHostStateVersion,
        desired: AndroidPlatformTunnelSessionMaterialization,
        stoppedCursor: AndroidTunnelSessionCursor,
        detail: String,
    ): AndroidPlatformTunnelSessionProjection {
        requireFailureDetail(detail)
        val stopped = stoppedSession(
            stoppedCursor,
            AndroidRuntimeApplyOutcome.failed(
                desired.descriptor.sourceStateVersion,
                appliedCoreStateVersion = null,
                error = detail,
                recoveryRequired = false,
            ),
        )
        return commit(current, committedHostStateVersion, stopped, corrupt = null) {
            requireNativeProofSource(
                current = current,
                desired = desired,
                appliedSource = null,
                operation = "native Start not-applied failure",
                allowUnknownBaseline = true,
            )
            validateReplacementCursor(desired.cursor, stoppedCursor, "native Start failure")
        }
    }

    fun nativeCleanupOwnerRetained(
        current: AndroidPlatformTunnelSessionProjection,
        committedHostStateVersion: AndroidHostStateVersion,
        stoppedCursor: AndroidTunnelSessionCursor,
        ownerSource: AndroidCoreStateVersion,
        detail: String,
    ): AndroidPlatformTunnelSessionProjection {
        requireFailureDetail(detail)
        val stopped = stoppedSession(
            stoppedCursor,
            AndroidRuntimeApplyOutcome.failed(
                targetCoreStateVersion = ownerSource,
                appliedCoreStateVersion = ownerSource,
                error = detail,
                recoveryRequired = true,
            ),
        )
        return commit(current, committedHostStateVersion, stopped, corrupt = null) {
            requireStoppedReplay(current, stoppedCursor, "native cleanup failure")
        }
    }

    fun recoverCorruptStoppedFence(
        current: AndroidPlatformTunnelSessionProjection,
        committedHostStateVersion: AndroidHostStateVersion,
        expectedCorruptSnapshot: AndroidCorruptTunnelSnapshot,
        stoppedCursor: AndroidTunnelSessionCursor,
    ): AndroidPlatformTunnelSessionProjection {
        if (current.hostStateVersion == committedHostStateVersion) {
            requireStoppedReplay(current, stoppedCursor, "corrupt recovery")
            return current
        }
        requireNextHostVersion(current.hostStateVersion, committedHostStateVersion)
        requireProjection(current)
        val previous = current.tunnelSession
        if (
            previous?.phase !in setOf(null, AndroidTunnelSessionPhase.Stopped) ||
            current.corruptTunnelSnapshot != expectedCorruptSnapshot
        ) {
            fail("corrupt recovery evidence does not match the current projection")
        }
        validateReplacementCursor(previous?.cursor(), stoppedCursor, "corrupt recovery")
        return AndroidPlatformTunnelSessionProjection(
            committedHostStateVersion,
            stoppedSession(stoppedCursor, AndroidRuntimeApplyOutcome.notRequired()),
            null,
        )
    }

    private fun nativeStartFailure(
        current: AndroidPlatformTunnelSessionProjection,
        committedHostStateVersion: AndroidHostStateVersion,
        desired: AndroidPlatformTunnelSessionMaterialization,
        detail: String,
        recoveryRequired: Boolean,
        allowUnknownBaseline: Boolean,
    ): AndroidPlatformTunnelSessionProjection {
        requireFailureDetail(detail)
        val expected = desired.failedSession(
            appliedSource = null,
            detail = detail,
            recoveryRequired = recoveryRequired,
        )
        return commit(current, committedHostStateVersion, expected, corrupt = null) {
            requireNativeProofSource(
                current = current,
                desired = desired,
                appliedSource = null,
                operation = "native Start failure",
                allowUnknownBaseline = allowUnknownBaseline,
            )
        }
    }

    private fun nativeReloadFailure(
        current: AndroidPlatformTunnelSessionProjection,
        committedHostStateVersion: AndroidHostStateVersion,
        applied: AndroidPlatformTunnelSessionMaterialization,
        desired: AndroidPlatformTunnelSessionMaterialization,
        detail: String,
        recoveryRequired: Boolean,
        allowUnknownBaseline: Boolean,
        previousRuntimeOwnerPresent: Boolean = true,
    ): AndroidPlatformTunnelSessionProjection {
        validateReloadPair(applied, desired)
        requireFailureDetail(detail)
        val expected = desired.failedSession(
            appliedSource = applied.descriptor.sourceStateVersion
                .takeIf { previousRuntimeOwnerPresent },
            detail = detail,
            recoveryRequired = recoveryRequired,
        )
        return commit(current, committedHostStateVersion, expected, corrupt = null) {
            requireNativeProofSource(
                current = current,
                desired = desired,
                appliedSource = applied.descriptor.sourceStateVersion
                    .takeIf { previousRuntimeOwnerPresent },
                operation = "native Reload failure",
                allowUnknownBaseline = allowUnknownBaseline,
            )
        }
    }

    private fun requireNativeProofSource(
        current: AndroidPlatformTunnelSessionProjection,
        desired: AndroidPlatformTunnelSessionMaterialization,
        appliedSource: AndroidCoreStateVersion?,
        operation: String,
        allowUnknownBaseline: Boolean,
    ) {
        requireProjection(current)
        if (current.corruptTunnelSnapshot != null) {
            fail("$operation cannot reconcile corrupt tunnel evidence")
        }
        val session = requireSession(current, operation)
        requireMaterialization(session, desired, AndroidTunnelSessionPhase.Active, operation)
        val runtime = session.runtimeApply
        val pending = runtime == AndroidRuntimeApplyOutcome.pending(
            desired.descriptor.sourceStateVersion,
            appliedSource,
        )
        val exactUnknown = allowUnknownBaseline &&
            runtime.state == AndroidRuntimeApplyState.Failed &&
            runtime.targetCoreStateVersion == desired.descriptor.sourceStateVersion &&
            runtime.appliedCoreStateVersion == appliedSource &&
            runtime.recoveryRequired &&
            runtime.error.isNotBlank() &&
            runtime.error == AndroidRuntimeApplyOutcome.sanitizeError(runtime.error)
        if (!pending && !exactUnknown) {
            fail("$operation does not follow its exact Pending or Unknown runtime baseline")
        }
    }

    private fun requireFailedReloadBaseline(
        current: AndroidPlatformTunnelSessionProjection,
        applied: AndroidPlatformTunnelSessionMaterialization,
        desired: AndroidPlatformTunnelSessionMaterialization,
        operation: String,
        previousRuntimeOwnerPresent: Boolean,
    ) {
        requireProjection(current)
        if (current.corruptTunnelSnapshot != null) {
            fail("$operation cannot reconcile corrupt tunnel evidence")
        }
        val session = requireSession(current, operation)
        requireMaterialization(session, desired, AndroidTunnelSessionPhase.Active, operation)
        val runtime = session.runtimeApply
        if (
            runtime.state != AndroidRuntimeApplyState.Failed ||
            runtime.targetCoreStateVersion != desired.descriptor.sourceStateVersion ||
            runtime.appliedCoreStateVersion != applied.descriptor.sourceStateVersion
                .takeIf { previousRuntimeOwnerPresent } ||
            !runtime.recoveryRequired ||
            runtime.error.isBlank() ||
            runtime.error != AndroidRuntimeApplyOutcome.sanitizeError(runtime.error)
        ) {
            fail("$operation does not follow the exact failed Reload evidence")
        }
    }

    private inline fun commit(
        current: AndroidPlatformTunnelSessionProjection,
        committedHostStateVersion: AndroidHostStateVersion,
        session: AndroidTunnelSession?,
        corrupt: AndroidCorruptTunnelSnapshot?,
        validateCurrent: () -> Unit,
    ): AndroidPlatformTunnelSessionProjection {
        if (current.hostStateVersion == committedHostStateVersion) {
            if (current.tunnelSession == session && current.corruptTunnelSnapshot == corrupt) {
                return current
            }
            fail("committed HostVersion is rebound to a different tunnel projection")
        }
        requireNextHostVersion(current.hostStateVersion, committedHostStateVersion)
        validateCurrent()
        return AndroidPlatformTunnelSessionProjection(
            committedHostStateVersion,
            session,
            corrupt,
        )
    }

    private fun requireProjection(current: AndroidPlatformTunnelSessionProjection) {
        if (
            current.corruptTunnelSnapshot != null &&
            current.tunnelSession?.phase !in setOf(null, AndroidTunnelSessionPhase.Stopped)
        ) {
            fail("current live tunnel projection contains corrupt evidence")
        }
        current.tunnelSession?.let { validateSessionCursor(it.cursor(), "current session") }
    }

    private fun requireExactSession(
        current: AndroidPlatformTunnelSessionProjection,
        expected: AndroidTunnelSession,
        operation: String,
    ) {
        requireProjection(current)
        if (current.corruptTunnelSnapshot != null || current.tunnelSession != expected) {
            fail("$operation does not bind the exact current session")
        }
    }

    private fun requireSession(
        current: AndroidPlatformTunnelSessionProjection,
        operation: String,
    ): AndroidTunnelSession = current.tunnelSession
        ?: fail("$operation requires a tunnel session")

    private fun requireStoppedReplay(
        current: AndroidPlatformTunnelSessionProjection,
        stoppedCursor: AndroidTunnelSessionCursor,
        operation: String,
    ) {
        requireProjection(current)
        val session = current.tunnelSession
        if (
            current.corruptTunnelSnapshot != null ||
            session?.phase != AndroidTunnelSessionPhase.Stopped ||
            session.cursor() != stoppedCursor ||
            session.config != null ||
            session.configHash != null ||
            session.configCoreStateVersion != null ||
            session.profileID != null ||
            session.smartRouting != null ||
            session.clashPort != null
        ) {
            fail("$operation replay does not match the exact stopped fence")
        }
    }

    private fun validateReloadPair(
        applied: AndroidPlatformTunnelSessionMaterialization,
        desired: AndroidPlatformTunnelSessionMaterialization,
    ) {
        validateRevisionCursor(applied.cursor, desired.cursor, "Reload")
        requireNonRegressingSource(
            applied.descriptor.sourceStateVersion,
            desired.descriptor.sourceStateVersion,
            "Reload",
        )
        if (
            applied.profileID != desired.profileID ||
            applied.clashPort != desired.clashPort ||
            applied.descriptor == desired.descriptor
        ) {
            fail("Reload changes immutable session metadata or reuses the applied descriptor")
        }
    }

    private fun requireNonRegressingSource(
        previous: AndroidCoreStateVersion,
        next: AndroidCoreStateVersion,
        operation: String,
    ) {
        if (!next.sameLineage(previous) || next.generation < previous.generation) {
            fail("$operation artifact StateVersion changes lineage or regresses")
        }
    }

    private fun requireNextHostVersion(
        current: AndroidHostStateVersion,
        committed: AndroidHostStateVersion,
    ) {
        if (
            current.lineage != committed.lineage ||
            current.generation == Long.MAX_VALUE ||
            committed.generation != current.generation + 1
        ) {
            fail("tunnel projection HostVersion does not advance exactly once")
        }
    }

    private fun requireFailureDetail(detail: String) {
        if (
            detail.isBlank() ||
            detail != detail.trim() ||
            detail != AndroidRuntimeApplyOutcome.sanitizeError(detail)
        ) {
            fail("native failure detail is not canonical")
        }
    }

    private val START_DESIRED_PHASES = setOf(
        AndroidTunnelSessionPhase.PendingPermission,
        AndroidTunnelSessionPhase.Active,
    )
}

private fun AndroidPlatformTunnelSessionMaterialization.pendingSession(
    phase: AndroidTunnelSessionPhase,
    appliedSource: AndroidCoreStateVersion?,
): AndroidTunnelSession = session(
    phase,
    AndroidRuntimeApplyOutcome.pending(descriptor.sourceStateVersion, appliedSource),
)

private fun AndroidPlatformTunnelSessionMaterialization.appliedSession(): AndroidTunnelSession =
    session(
        AndroidTunnelSessionPhase.Active,
        AndroidRuntimeApplyOutcome.applied(descriptor.sourceStateVersion),
    )

private fun AndroidPlatformTunnelSessionMaterialization.failedSession(
    appliedSource: AndroidCoreStateVersion?,
    detail: String,
    recoveryRequired: Boolean,
): AndroidTunnelSession = session(
    AndroidTunnelSessionPhase.Active,
    AndroidRuntimeApplyOutcome.failed(
        descriptor.sourceStateVersion,
        appliedSource,
        detail,
        recoveryRequired,
    ),
)

private fun AndroidPlatformTunnelSessionMaterialization.session(
    phase: AndroidTunnelSessionPhase,
    runtime: AndroidRuntimeApplyOutcome,
): AndroidTunnelSession = AndroidTunnelSession(
    phase = phase,
    ref = cursor.ref,
    revision = cursor.revision,
    config = config,
    configHash = descriptor.sha256,
    profileID = profileID,
    smartRouting = descriptor.smartRouting,
    clashPort = clashPort,
    updatedAt = cursor.updatedUnixMs,
    runtimeApply = runtime,
    configCoreStateVersion = descriptor.sourceStateVersion,
)

private fun stoppedSession(
    cursor: AndroidTunnelSessionCursor,
    runtime: AndroidRuntimeApplyOutcome,
): AndroidTunnelSession = AndroidTunnelSession(
    phase = AndroidTunnelSessionPhase.Stopped,
    ref = cursor.ref,
    revision = cursor.revision,
    config = null,
    configHash = null,
    profileID = null,
    smartRouting = null,
    clashPort = null,
    updatedAt = cursor.updatedUnixMs,
    runtimeApply = runtime,
    configCoreStateVersion = null,
)

private fun requireMaterialization(
    session: AndroidTunnelSession,
    expected: AndroidPlatformTunnelSessionMaterialization,
    phase: AndroidTunnelSessionPhase,
    operation: String,
) {
    if (
        session.phase != phase ||
        session.cursor() != expected.cursor ||
        session.config != expected.config ||
        session.configHash != expected.descriptor.sha256 ||
        session.configCoreStateVersion != expected.descriptor.sourceStateVersion ||
        session.profileID != expected.profileID ||
        session.smartRouting != expected.descriptor.smartRouting ||
        session.clashPort != expected.clashPort
    ) {
        transitionFailure("$operation session does not match its exact artifact materialization")
    }
}

private fun validateMaterialization(value: AndroidPlatformTunnelSessionMaterialization) {
    validateSessionCursor(value.cursor, "artifact materialization")
    val bytes = strictUtf8(value.config)
    if (
        value.config.isBlank() ||
        bytes.isEmpty() ||
        bytes.size.toLong() != value.descriptor.sizeBytes ||
        sha256(bytes) != value.descriptor.sha256
    ) {
        transitionFailure("artifact materialization config does not match its descriptor")
    }
    if (
        value.profileID.isBlank() ||
        value.profileID != value.profileID.trim() ||
        value.profileID.length > 256 ||
        value.clashPort !in 0..65535
    ) {
        transitionFailure("artifact materialization metadata is invalid")
    }
}

private fun strictUtf8(value: String): ByteArray = try {
    StandardCharsets.UTF_8.newEncoder()
        .onMalformedInput(CodingErrorAction.REPORT)
        .onUnmappableCharacter(CodingErrorAction.REPORT)
        .encode(CharBuffer.wrap(value))
    value.toByteArray(StandardCharsets.UTF_8)
} catch (error: Exception) {
    throw AndroidPlatformTunnelSessionTransitionException(
        "artifact materialization config is not canonical UTF-8",
    )
}

private fun validateReplacementCursor(
    previous: AndroidTunnelSessionCursor?,
    next: AndroidTunnelSessionCursor,
    operation: String,
) {
    validateSessionCursor(next, operation)
    if (previous == null) {
        validateFirstCursor(next, operation)
        return
    }
    validateSessionCursor(previous, operation)
    if (
        previous.ref.generation == Long.MAX_VALUE ||
        next.ref.token == previous.ref.token ||
        next.ref.generation != previous.ref.generation + 1 ||
        next.revision != 1L ||
        next.updatedUnixMs <= previous.updatedUnixMs
    ) {
        transitionFailure("$operation replacement cursor is not the exact successor")
    }
}

private fun validateRevisionCursor(
    previous: AndroidTunnelSessionCursor,
    next: AndroidTunnelSessionCursor,
    operation: String,
) {
    validateSessionCursor(previous, operation)
    validateSessionCursor(next, operation)
    if (
        previous.revision == Long.MAX_VALUE ||
        next.ref != previous.ref ||
        next.revision != previous.revision + 1 ||
        next.updatedUnixMs <= previous.updatedUnixMs
    ) {
        transitionFailure("$operation revision cursor is not the exact successor")
    }
}

private fun validateFirstCursor(cursor: AndroidTunnelSessionCursor, operation: String) {
    validateSessionCursor(cursor, operation)
    if (cursor.ref.generation != 1L || cursor.revision != 1L) {
        transitionFailure("$operation first cursor must start at generation and revision one")
    }
}

private fun validateSessionCursor(cursor: AndroidTunnelSessionCursor, operation: String) {
    if (
        !SESSION_TOKEN_PATTERN.matches(cursor.ref.token) ||
        cursor.ref.token == ZERO_TOKEN ||
        cursor.ref.generation <= 0 ||
        cursor.revision <= 0 ||
        cursor.updatedUnixMs <= 0
    ) {
        transitionFailure("$operation cursor is invalid")
    }
}

private fun AndroidTunnelSession.cursor(): AndroidTunnelSessionCursor = AndroidTunnelSessionCursor(
    ref,
    revision,
    updatedAt,
)

private fun sha256(bytes: ByteArray): String = MessageDigest.getInstance("SHA-256")
    .digest(bytes)
    .toLowercaseHex()

private fun transitionFailure(message: String): Nothing =
    throw AndroidPlatformTunnelSessionTransitionException(message)

private fun AndroidPlatformTunnelSessionTransitionPolicy.fail(message: String): Nothing =
    transitionFailure(message)

private val SESSION_TOKEN_PATTERN = Regex("[0-9a-f]{64}")
private const val ZERO_TOKEN =
    "0000000000000000000000000000000000000000000000000000000000000000"
