package app.netpilot.android

/** Exact framework request produced only after RequestVpnPermission is durably claimed. */
internal data class AndroidActivityVpnPermissionLaunchRequest(
    val requestCode: Int,
    val sessionRef: AndroidTunnelSessionRef,
    val requestedAt: Long,
    val hostStateVersion: AndroidHostStateVersion,
) {
    init {
        require(AndroidHostVpnPermissionPolicy.manages(requestCode)) {
            "VPN permission launch request code is unmanaged"
        }
        require(SESSION_TOKEN_PATTERN.matches(sessionRef.token) && sessionRef.generation > 0) {
            "VPN permission launch session is invalid"
        }
        require(requestedAt > 0) { "VPN permission launch request time is invalid" }
    }

    private companion object {
        val SESSION_TOKEN_PATTERN = Regex("[0-9a-f]{64}")
    }
}

/** Result of the O(1) durable callback capture; none of these states settle the effect. */
internal sealed interface AndroidActivityVpnPermissionCaptureResult {
    data class Committed(
        val hostStateVersion: AndroidHostStateVersion,
    ) : AndroidActivityVpnPermissionCaptureResult

    data class Replay(
        val hostStateVersion: AndroidHostStateVersion,
    ) : AndroidActivityVpnPermissionCaptureResult

    data class Conflict(
        val currentHostStateVersion: AndroidHostStateVersion,
    ) : AndroidActivityVpnPermissionCaptureResult
}

/** Exact pending callback correlation recovered without authorising a second framework launch. */
internal data class AndroidActivityVpnPermissionRecovery(
    val claim: AndroidHostCommandEffectClaim,
    val request: AndroidActivityVpnPermissionLaunchRequest,
    val durableResultGranted: Boolean?,
)

/** Lease-independent status of the exact framework callback correlation. */
internal enum class AndroidActivityVpnPermissionCorrelationStatus {
    Live,
    SupersededByStop,
    Corrupt,
}

/** Process-death recovery scans durable Authority only; it never claims a Ready effect itself. */
internal fun interface AndroidActivityVpnPermissionResumeScanner {
    fun scan(): List<AndroidActivityVpnPermissionLaunchRequest>
}

/**
 * Activity-facing VPN permission boundary.
 *
 * This broker can validate and describe framework work, or capture its one-shot callback. It has
 * no session/effect transition API: callback capture delegates only to the Repository's exact
 * permission-result CAS. A later Authority transition must re-read the durable result and settle
 * the claimed effect.
 */
internal class AndroidActivityVpnPermissionBroker(
    private val repository: AndroidPlatformStateRepository,
    private val clock: () -> Long = System::currentTimeMillis,
    private val maxCallbackCommitAttempts: Int = DEFAULT_CALLBACK_COMMIT_ATTEMPTS,
) : AndroidActivityVpnPermissionResumeScanner {
    init {
        require(maxCallbackCommitAttempts in 1..MAX_CALLBACK_COMMIT_ATTEMPTS) {
            "VPN permission callback commit attempt bound is invalid"
        }
    }

    fun launchRequest(
        claim: AndroidHostCommandEffectClaim,
    ): AndroidActivityVpnPermissionLaunchRequest = launchRequest(
        authority = repository.snapshotAuthority(),
        claim = claim,
        nowUnixMs = positiveClock(),
        requireUncapturedResult = true,
        requireActiveClaim = true,
    )

    private fun launchRequest(
        authority: AndroidPlatformStateAuthority,
        claim: AndroidHostCommandEffectClaim,
        nowUnixMs: Long,
        requireUncapturedResult: Boolean,
        requireActiveClaim: Boolean,
    ): AndroidActivityVpnPermissionLaunchRequest {
        val effect = authority.permissionEffect(claim.effectID)
        if (
            !effect.matchesClaimBase(claim) ||
            (requireActiveClaim && effect.state != AndroidHostCommandEffectState.Claimed) ||
            (!requireActiveClaim && effect.state !in RECOVERABLE_PERMISSION_STATES)
        ) {
            fail("VPN permission claim does not match the exact durable effect")
        }
        val desired = claim.desiredSession
            ?: fail("VPN permission claim omitted its desired session")
        val command = authority.host.commands[claim.commandRef.logicalID]
            ?.takeIf { it.ref == claim.commandRef }
            ?: fail("VPN permission claim command is stale")
        val registration = authority.permissionRequests.singleOrNull()
            ?: fail("VPN permission claim omitted its exact framework registration")
        val session = authority.tunnelSession
        if (
            authority.host.tunnelPhase != AndroidTunnelSessionPhase.PendingPermission ||
            session?.phase != AndroidTunnelSessionPhase.PendingPermission ||
            session.cursor() != desired ||
            command.ref.operation != AndroidHostCommandOperation.StartTunnel ||
            command.phase != AndroidHostCommandPhase.WaitingExternal ||
            command.state != AndroidHostCommandState.Running ||
            command.targetSession != desired ||
            registration.ref != desired.ref ||
            (requireUncapturedResult && registration.resultGranted != null) ||
            registration.requestedAt < effect.createdUnixMs ||
            registration.requestedAt > command.ref.expiresUnixMs ||
            nowUnixMs < effect.updatedUnixMs ||
            (requireActiveClaim && nowUnixMs >= claim.leaseUntilUnixMs)
        ) {
            fail("VPN permission claim does not bind the exact pending Authority")
        }
        return AndroidActivityVpnPermissionLaunchRequest(
            requestCode = registration.requestCode,
            sessionRef = registration.ref,
            requestedAt = registration.requestedAt,
            hostStateVersion = authority.hostStateVersion,
        )
    }

    /**
     * Captures only the callback correlation; it never advances session or effect state.
     *
     * A framework result is one-shot, while unrelated Host mutations may advance the Authority
     * after the permission Activity was launched. The Store returns the current version on a CAS
     * conflict, so retry that same exact correlation against the newer version without loading or
     * rewriting the complete Authority. A repeated version proves correlation conflict rather than
     * version contention and terminates immediately. The hard bound prevents hostile continuous
     * writers from monopolising the framework callback thread.
     */
    fun captureCallback(
        request: AndroidActivityVpnPermissionLaunchRequest,
        granted: Boolean,
    ): AndroidActivityVpnPermissionCaptureResult {
        var expectedVersion = request.hostStateVersion
        repeat(maxCallbackCommitAttempts) {
            when (
                val result = repository.commitPermissionResult(
                    expectedHostStateVersion = expectedVersion,
                    requestCode = request.requestCode,
                    expectedSessionRef = request.sessionRef,
                    expectedRequestedUnixMs = request.requestedAt,
                    granted = granted,
                )
            ) {
                is AndroidPlatformPermissionResultCommitResult.Committed ->
                    return AndroidActivityVpnPermissionCaptureResult.Committed(
                        result.hostStateVersion,
                    )
                is AndroidPlatformPermissionResultCommitResult.Replay ->
                    return AndroidActivityVpnPermissionCaptureResult.Replay(result.hostStateVersion)
                is AndroidPlatformPermissionResultCommitResult.Conflict -> {
                    val current = result.currentHostStateVersion
                    if (current == expectedVersion) {
                        return AndroidActivityVpnPermissionCaptureResult.Conflict(current)
                    }
                    expectedVersion = current
                }
            }
        }
        return AndroidActivityVpnPermissionCaptureResult.Conflict(expectedVersion)
    }

    /**
     * Classifies only durable correlation ownership; worker lease expiry is deliberately ignored.
     * A human callback can outlive any short claim lease, so only the exact terminal Stop shape may
     * retire its process-local binding. Every ambiguous/malformed shape remains fail-closed.
     */
    fun correlationStatus(
        claim: AndroidHostCommandEffectClaim,
        request: AndroidActivityVpnPermissionLaunchRequest,
    ): AndroidActivityVpnPermissionCorrelationStatus {
        val authority = repository.snapshotAuthority()
        val history = authority.host.effectHistories[claim.commandRef.logicalID].orEmpty()
        val effect = history.singleOrNull { candidate -> candidate.effectID == claim.effectID }
            ?: return AndroidActivityVpnPermissionCorrelationStatus.Corrupt
        val command = authority.host.commands[claim.commandRef.logicalID]
            ?: return AndroidActivityVpnPermissionCorrelationStatus.Corrupt
        val desired = claim.desiredSession
        if (
            !effect.matchesClaimBase(claim) ||
            command.ref != claim.commandRef ||
            request.requestCode != AndroidPlatformHostCommandIdentityPolicy.permissionRequestCode(
                claim.commandRef,
            ) ||
            request.sessionRef != desired?.ref
        ) {
            return AndroidActivityVpnPermissionCorrelationStatus.Corrupt
        }

        val session = authority.tunnelSession
        val registration = authority.permissionRequests.singleOrNull()
        val live = effect.state in RECOVERABLE_PERMISSION_STATES &&
            command.phase == AndroidHostCommandPhase.WaitingExternal &&
            command.state == AndroidHostCommandState.Running &&
            command.targetSession == claim.desiredSession &&
            authority.host.tunnelPhase == AndroidTunnelSessionPhase.PendingPermission &&
            session != null &&
            session.phase == AndroidTunnelSessionPhase.PendingPermission &&
            session.cursor() == claim.desiredSession &&
            registration != null &&
            registration.requestCode == request.requestCode &&
            registration.ref == request.sessionRef &&
            registration.requestedAt == request.requestedAt
        if (live) return AndroidActivityVpnPermissionCorrelationStatus.Live

        val stoppedCursor = session?.takeIf { it.phase == AndroidTunnelSessionPhase.Stopped }?.cursor()
        val superseded = effect.state == AndroidHostCommandEffectState.Cancelled &&
            effect.lastProof?.outcome == AndroidHostCommandEffectProofOutcome.Cancelled &&
            command.phase == AndroidHostCommandPhase.Settled &&
            command.state == AndroidHostCommandState.RejectedTerminal &&
            command.error?.code == AndroidHostCommandErrorCode.Cancelled &&
            authority.permissionRequests.isEmpty() &&
            authority.host.tunnelPhase == AndroidTunnelSessionPhase.Stopped &&
            stoppedCursor != null &&
            authority.host.artifactLifecycle.durableCursor == stoppedCursor &&
            desired.ref.generation < Long.MAX_VALUE &&
            stoppedCursor.ref.generation == desired.ref.generation + 1 &&
            stoppedCursor.ref != desired.ref &&
            stoppedCursor.updatedUnixMs > desired.updatedUnixMs
        return if (superseded) {
            AndroidActivityVpnPermissionCorrelationStatus.SupersededByStop
        } else {
            AndroidActivityVpnPermissionCorrelationStatus.Corrupt
        }
    }

    /**
     * Proves that a retained process binding belongs to an exactly cancelled Start while the same
     * durable snapshot contains a different, fully live replacement Start. This is intentionally
     * stricter than treating any newer session as evidence: the replacement request is rebuilt and
     * compared byte-for-byte, and its session must be at least one Stop successor plus one Start
     * successor beyond the retained request.
     */
    fun correlationStatusBeforeReplacement(
        retainedClaim: AndroidHostCommandEffectClaim,
        retainedRequest: AndroidActivityVpnPermissionLaunchRequest,
        replacementClaim: AndroidHostCommandEffectClaim,
        replacementRequest: AndroidActivityVpnPermissionLaunchRequest,
    ): AndroidActivityVpnPermissionCorrelationStatus {
        val authority = repository.snapshotAuthority()
        val verifiedReplacement = runCatching {
            launchRequest(
                authority = authority,
                claim = replacementClaim,
                nowUnixMs = positiveClock(),
                requireUncapturedResult = true,
                requireActiveClaim = true,
            )
        }.getOrNull() ?: return AndroidActivityVpnPermissionCorrelationStatus.Corrupt
        if (verifiedReplacement != replacementRequest) {
            return AndroidActivityVpnPermissionCorrelationStatus.Corrupt
        }

        val history = authority.host.effectHistories[
            retainedClaim.commandRef.logicalID
        ].orEmpty()
        val retainedEffect = history.singleOrNull { candidate ->
            candidate.effectID == retainedClaim.effectID
        } ?: return AndroidActivityVpnPermissionCorrelationStatus.Corrupt
        val retainedCommand = authority.host.commands[retainedClaim.commandRef.logicalID]
            ?: return AndroidActivityVpnPermissionCorrelationStatus.Corrupt
        val retainedDesired = retainedClaim.desiredSession
            ?: return AndroidActivityVpnPermissionCorrelationStatus.Corrupt
        val replacementDesired = replacementClaim.desiredSession
            ?: return AndroidActivityVpnPermissionCorrelationStatus.Corrupt
        if (
            !retainedEffect.matchesClaimBase(retainedClaim) ||
            retainedCommand.ref != retainedClaim.commandRef ||
            retainedRequest.requestCode !=
            AndroidPlatformHostCommandIdentityPolicy.permissionRequestCode(
                retainedClaim.commandRef,
            ) ||
            retainedRequest.sessionRef != retainedDesired.ref ||
            retainedRequest.requestedAt < retainedEffect.createdUnixMs ||
            retainedRequest.requestedAt > retainedCommand.ref.expiresUnixMs
        ) {
            return AndroidActivityVpnPermissionCorrelationStatus.Corrupt
        }

        val generationProvesStopThenStart =
            retainedDesired.ref.generation <= Long.MAX_VALUE - 2L &&
                replacementDesired.ref.generation >= retainedDesired.ref.generation + 2L &&
                replacementDesired.ref != retainedDesired.ref &&
                replacementDesired.updatedUnixMs > retainedDesired.updatedUnixMs
        val superseded =
            retainedEffect.state == AndroidHostCommandEffectState.Cancelled &&
                retainedEffect.lastProof?.outcome ==
                AndroidHostCommandEffectProofOutcome.Cancelled &&
                retainedCommand.phase == AndroidHostCommandPhase.Settled &&
                retainedCommand.state == AndroidHostCommandState.RejectedTerminal &&
                retainedCommand.error?.code == AndroidHostCommandErrorCode.Cancelled &&
                generationProvesStopThenStart
        return if (superseded) {
            AndroidActivityVpnPermissionCorrelationStatus.SupersededByStop
        } else {
            AndroidActivityVpnPermissionCorrelationStatus.Corrupt
        }
    }

    /**
     * Returns only exact active Claimed requests whose framework result is still absent. Ready rows
     * must be claimed by the outbox worker first; expired/Unknown rows are never launched again.
     */
    override fun scan(): List<AndroidActivityVpnPermissionLaunchRequest> {
        val nowUnixMs = positiveClock()
        val authority = repository.snapshotAuthority()
        return scanRecoveries(authority, nowUnixMs)
            .filter { recovery ->
                recovery.durableResultGranted == null &&
                    authority.permissionEffect(recovery.claim.effectID).state ==
                    AndroidHostCommandEffectState.Claimed &&
                    nowUnixMs < recovery.claim.leaseUntilUnixMs
            }
            .map(AndroidActivityVpnPermissionRecovery::request)
    }

    /**
     * Recovers the exact capability and callback correlation for an Activity/process rebuild. A
     * recovered row is adoption-only: callers must not infer that a second framework launch is
     * safe. Before the result arrives, expired Claimed and Unknown rows remain the only durable
     * route for the already-open framework dialog to deliver its callback. After capture, that
     * result likewise survives lease expiry and Unknown reconciliation without replaying its write.
     */
    fun scanRecoveries(): List<AndroidActivityVpnPermissionRecovery> {
        val nowUnixMs = positiveClock()
        return scanRecoveries(repository.snapshotAuthority(), nowUnixMs)
    }

    private fun scanRecoveries(
        authority: AndroidPlatformStateAuthority,
        nowUnixMs: Long,
    ): List<AndroidActivityVpnPermissionRecovery> {
        val effect = authority.host.effectHistories.values.flatten().singleOrNull { candidate ->
            candidate.kind == AndroidHostCommandEffectKind.RequestVpnPermission &&
                !candidate.state.terminal
        } ?: return emptyList()
        val registration = authority.permissionRequests.singleOrNull() ?: return emptyList()
        if (effect.state !in RECOVERABLE_PERMISSION_STATES) {
            return emptyList()
        }
        val claim = effect.claim()
        val durableResult = registration.resultGranted
        return listOf(
            AndroidActivityVpnPermissionRecovery(
                claim = claim,
                request = launchRequest(
                    authority = authority,
                    claim = claim,
                    nowUnixMs = nowUnixMs,
                    requireUncapturedResult = false,
                    requireActiveClaim = false,
                ),
                durableResultGranted = durableResult,
            ),
        )
    }

    private fun AndroidPlatformStateAuthority.permissionEffect(
        effectID: String,
    ): AndroidHostCommandEffect = host.effectHistories.values.flatten()
        .singleOrNull { effect ->
            effect.effectID == effectID &&
                effect.kind == AndroidHostCommandEffectKind.RequestVpnPermission
        }
        ?: fail("VPN permission effect is absent or duplicated")

    private fun AndroidHostCommandEffect.matchesClaimBase(
        claim: AndroidHostCommandEffectClaim,
    ): Boolean =
        effectID == claim.effectID &&
            ordinal == claim.ordinal &&
            commandRef == claim.commandRef &&
            kind == claim.kind &&
            kind == AndroidHostCommandEffectKind.RequestVpnPermission &&
            attempt == claim.attempt &&
            leaseOwner == claim.leaseOwner &&
            leaseUntilUnixMs == claim.leaseUntilUnixMs &&
            targetSession == claim.targetSession &&
            desiredSession == claim.desiredSession &&
            desiredArtifact == claim.desiredArtifact &&
            appliedArtifact == claim.appliedArtifact &&
            cleanupTarget == claim.cleanupTarget

    private fun AndroidHostCommandEffect.claim(): AndroidHostCommandEffectClaim =
        AndroidHostCommandEffectClaim(
            effectID = effectID,
            ordinal = ordinal,
            commandRef = commandRef,
            kind = kind,
            attempt = attempt,
            leaseOwner = leaseOwner ?: fail("claimed VPN permission effect omitted its owner"),
            leaseUntilUnixMs = leaseUntilUnixMs
                ?: fail("claimed VPN permission effect omitted its lease"),
            targetSession = targetSession,
            desiredSession = desiredSession,
            desiredArtifact = desiredArtifact,
            appliedArtifact = appliedArtifact,
            cleanupTarget = cleanupTarget,
        )

    private fun AndroidTunnelSession.cursor() = AndroidTunnelSessionCursor(
        ref = ref,
        revision = revision,
        updatedUnixMs = updatedAt,
    )

    private fun fail(message: String): Nothing =
        throw AndroidActivityVpnPermissionBrokerException(message)

    private fun positiveClock(): Long {
        val value = try {
            clock()
        } catch (failure: Throwable) {
            throw AndroidActivityVpnPermissionBrokerException(
                "VPN permission broker clock failed",
                failure,
            )
        }
        if (value <= 0) fail("VPN permission broker clock is not positive")
        return value
    }

    private companion object {
        const val DEFAULT_CALLBACK_COMMIT_ATTEMPTS = 8
        const val MAX_CALLBACK_COMMIT_ATTEMPTS = 64
        val RECOVERABLE_PERMISSION_STATES = setOf(
            AndroidHostCommandEffectState.Claimed,
            AndroidHostCommandEffectState.Unknown,
        )
    }
}

internal class AndroidActivityVpnPermissionBrokerException(
    message: String,
    cause: Throwable? = null,
) : IllegalStateException(message, cause)
