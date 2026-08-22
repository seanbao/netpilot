package app.netpilot.android

import app.netpilot.contract.v1.*

/** Test-only lifecycle custody. It never discovers a new owner or retries a mutation. */
internal class OwnedStoppedFixtureCustody(
    private val baseline: TunnelStatusResponse,
    private val emptyPending: TargetOperationIntentSnapshot,
) {
    var startAttempted = false
        private set
    var stopAttempted = false
        private set
    private var profile: String? = null
    private var committedStart: HostCommandReceipt? = null
    private var materialized: TunnelStatusResponse? = null
    private var applied: AndroidTunnelArtifactOwner? = null
    private var committedStop: HostCommandReceipt? = null
    private var confirmedStopped: TunnelSessionExpectation? = null

    val startReceipt: HostCommandReceipt
        get() = checkNotNull(committedStart) { "no confirmed fixture Start cursor; retain the fixture" }
    val appliedOwner: AndroidTunnelArtifactOwner
        get() = checkNotNull(applied) { "actual applied/native owner has not been frozen" }

    init {
        requireStopped(baseline, baseline.lifecycle.session)
        check(!emptyPending.hasIntent() && emptyPending.revision.isNotBlank()) {
            "a known empty pending slot is required before the fixture"
        }
    }

    fun beforeStart(current: TunnelStatusResponse, pending: TargetOperationIntentSnapshot): TunnelStatusResponse {
        check(!startAttempted) { "never dispatch a second Start for the fixture" }
        requireStopped(current, baseline.lifecycle.session)
        check(pending == emptyPending && !pending.hasIntent()) {
            "pending ownership changed before the fixture Start"
        }
        return current
    }

    fun start(
        profileID: String,
        current: TunnelStatusResponse,
        pending: TargetOperationIntentSnapshot,
        dispatch: (TunnelStatusResponse) -> HostCommandReceipt,
    ): HostCommandReceipt {
        require(profileID.isNotBlank() && profileID == profileID.trim())
        val reviewed = beforeStart(current, pending)
        // A thrown/lost response still consumes this attempt. It cannot authorize Stop/Delete.
        startAttempted = true
        profile = profileID
        val terminal = dispatch(reviewed)
        requireTerminal(terminal, Operation.OPERATION_START_TUNNEL)
        check(terminal.hasTunnelSession() && terminal.tunnelSession.hasRef() &&
            terminal.tunnelSession.ref.opaqueId.isNotBlank() && terminal.tunnelSession.ref.generation != 0L &&
            terminal.tunnelSession.revision != 0L) { "committed Start omitted its actual session cursor" }
        if (baseline.lifecycle.session.hasSession()) {
            check(java.lang.Long.compareUnsigned(terminal.tunnelSession.ref.generation,
                baseline.lifecycle.session.session.ref.generation) > 0) { "Start did not allocate a later session generation" }
        }
        committedStart = terminal
        return terminal
    }

    fun owned(current: TunnelStatusResponse): TunnelStatusResponse {
        val terminal = startReceipt
        check(current.hasLifecycle() && current.hasRuntime() && current.lifecycle.hasHostStateVersion() &&
            current.lifecycle.profileId == profile && current.lifecycle.session.hasSession() &&
            current.lifecycle.session.session == terminal.tunnelSession &&
            current.lifecycle.state != TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_UNSPECIFIED &&
            current.lifecycle.state != TunnelLifecycleState.UNRECOGNIZED) {
            "fixture owner changed or is unknown; never adopt a later session"
        }
        requireHostLineage(current)
        check(java.lang.Long.compareUnsigned(current.lifecycle.hostStateVersion.generation,
            terminal.hostStateVersion.generation) >= 0) { "fixture Host version regressed" }
        materialized?.let { running ->
            check(current.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING &&
                current.lifecycle.artifactApply.state == TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_APPLIED &&
                current.lifecycle.artifactApply.appliedArtifact == running.lifecycle.artifactApply.appliedArtifact &&
                current.runtime.hasNativeOwnerConfirmed() && current.runtime.nativeOwnerConfirmed &&
                current.runtime.hasMonitor() && current.runtime.monitor.hasRouteAuthoritySource() &&
                current.runtime.monitor.routeAuthoritySource == running.runtime.monitor.routeAuthoritySource) {
                "fixture materialization or native owner changed; no later revision/artifact is adopted"
            }
        }
        return current
    }

    fun bindRunning(current: TunnelStatusResponse, actualApplied: AndroidTunnelArtifactOwner, actualNative: AndroidTunnelArtifactOwner) {
        check(materialized == null && applied == null) { "running materialization is frozen once" }
        owned(current)
        val cursor = actualApplied.sessionCursor
        val controlCursor = TunnelSessionCursor.newBuilder().setRef(TunnelSessionRef.newBuilder()
            .setOpaqueId(cursor.ref.token).setGeneration(cursor.ref.generation))
            .setRevision(cursor.revision).setUpdatedUnixMs(cursor.updatedUnixMs).build()
        val artifact = current.lifecycle.artifactApply.appliedArtifact
        check(current.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING &&
            current.lifecycle.artifactApply.state == TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_APPLIED &&
            current.lifecycle.artifactApply.hasAppliedArtifact() && controlCursor == startReceipt.tunnelSession &&
            actualNative == actualApplied && artifact.configSha256 == actualApplied.artifact.sha256 &&
            artifact.sourceStateVersion.lineage == actualApplied.artifact.sourceStateVersion.lineage &&
            artifact.sourceStateVersion.generation == actualApplied.artifact.sourceStateVersion.generation &&
            artifact.hasSmartRouting() && artifact.smartRouting == actualApplied.artifact.smartRouting &&
            current.runtime.hasNativeOwnerConfirmed() && current.runtime.nativeOwnerConfirmed &&
            current.runtime.hasMonitor() && current.runtime.monitor.hasRouteAuthoritySource() &&
            current.runtime.monitor.routeAuthoritySource.profileId == profile &&
            current.runtime.monitor.routeAuthoritySource.ownerEpoch.isNotBlank() &&
            current.runtime.monitor.routeAuthoritySource.artifactSha256.isNotBlank()) { "actual running artifact/native proof is incomplete" }
        materialized = current
        applied = actualApplied
    }

    fun stopOnce(
        current: TunnelStatusResponse,
        dispatch: (String, TunnelStatusResponse) -> HostCommandReceipt,
    ): HostCommandReceipt {
        val expected = owned(current)
        check(materialized != null && applied != null && expected.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING) {
            "only the frozen actual running materialization authorizes this Stop"
        }
        check(!stopAttempted) { "original Stop is already attempted; never resend or adopt another cursor" }
        stopAttempted = true
        val terminal = dispatch(checkNotNull(profile), expected)
        requireTerminal(terminal, Operation.OPERATION_STOP_TUNNEL)
        check(terminal.hasTunnelSession() && terminal.tunnelSession == expected.lifecycle.session.session) {
            "owned Stop returned a different target cursor"
        }
        committedStop = terminal
        return terminal
    }

    /** The successor must come from OwnedStopAuthorityProof for the original terminal Stop. */
    fun stoppedFromProof(current: TunnelStatusResponse, successor: TunnelSessionCursor, terminal: HostCommandReceipt): TunnelStatusResponse {
        check(stopAttempted && committedStop == terminal && successor != startReceipt.tunnelSession) { "original Stop terminal/proven successor required" }
        check(current.lifecycle.hostStateVersion.lineage == terminal.hostStateVersion.lineage &&
            java.lang.Long.compareUnsigned(current.lifecycle.hostStateVersion.generation, terminal.hostStateVersion.generation) >= 0)
        val expected = TunnelSessionExpectation.newBuilder().setSession(successor).build()
        requireStopped(current, expected)
        confirmedStopped?.let { check(it == expected) { "Stop successor changed during resource wait" } }
        confirmedStopped = expected
        return current
    }

    /** After owned Delete, selection may change; the same stopped session must remain. */
    fun sameStopped(current: TunnelStatusResponse, stopped: TunnelStatusResponse): TunnelStatusResponse {
        check(if (startAttempted) confirmedStopped == stopped.lifecycle.session else stopped.lifecycle.session == baseline.lifecycle.session) {
            "only the original proven stopped successor can authorize cleanup"
        }
        return requireStopped(current, stopped.lifecycle.session)
    }

    private fun requireStopped(current: TunnelStatusResponse, session: TunnelSessionExpectation): TunnelStatusResponse {
        check(current.hasLifecycle() && current.hasRuntime() && current.lifecycle.hasHostStateVersion() &&
            current.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED &&
            (session.hasSession() || session.currentCase == TunnelSessionExpectation.CurrentCase.ABSENT && session.absent) &&
            current.lifecycle.session == session && current.runtime.hasHostRuntimeActive() &&
            current.runtime.hasIngressActive() && current.runtime.hasControlEndpointActive() &&
            !current.runtime.hostRuntimeActive && !current.runtime.ingressActive && !current.runtime.controlEndpointActive) {
            "known stopped resources and the reviewed session baseline are required"
        }
        requireHostLineage(current)
        return current
    }

    private fun requireHostLineage(current: TunnelStatusResponse) {
        check(baseline.lifecycle.hasHostStateVersion() && baseline.lifecycle.hostStateVersion.lineage.isNotBlank() &&
            current.lifecycle.hostStateVersion.lineage == baseline.lifecycle.hostStateVersion.lineage &&
            java.lang.Long.compareUnsigned(current.lifecycle.hostStateVersion.generation,
                baseline.lifecycle.hostStateVersion.generation) >= 0) { "Host lineage changed or its version regressed" }
    }

    private fun requireTerminal(receipt: HostCommandReceipt, operation: Operation) {
        check(receipt.hasRef() && receipt.ref.operation == operation &&
            receipt.phase == HostCommandPhase.HOST_COMMAND_PHASE_SETTLED &&
            receipt.state == MutationState.MUTATION_STATE_COMMITTED && !receipt.hasTerminalError() &&
            receipt.terminalUnixMs > 0 && receipt.hasHostStateVersion() &&
            receipt.hostStateVersion.lineage == baseline.lifecycle.hostStateVersion.lineage &&
            java.lang.Long.compareUnsigned(receipt.hostStateVersion.generation,
                baseline.lifecycle.hostStateVersion.generation) >= 0) { "actual committed original Host terminal receipt required" }
    }
}

/** Actual cleanup coordination: a failed/unknown Stop or revoke cannot fall through to Delete. */
internal fun runKnownStoppedFixtureCleanup(
    quiesce: () -> TunnelStatusResponse,
    revoke: (TunnelStatusResponse) -> Unit,
    delete: (TunnelStatusResponse) -> Unit,
): TunnelStatusResponse {
    val stopped = quiesce()
    revoke(stopped)
    delete(stopped)
    return stopped
}
