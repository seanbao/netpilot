package app.netpilot.android

import app.netpilot.contract.v1.ExecuteRequest
import app.netpilot.contract.v1.HostCommandPhase
import app.netpilot.contract.v1.HostCommandReceipt
import app.netpilot.contract.v1.HostStateVersion
import app.netpilot.contract.v1.MutationRef
import app.netpilot.contract.v1.MutationState
import app.netpilot.contract.v1.Operation
import app.netpilot.contract.v1.RequestEnvelope
import app.netpilot.contract.v1.StartTunnelRequest
import app.netpilot.contract.v1.TunnelArtifactApplyState
import app.netpilot.contract.v1.TunnelLifecycleState
import app.netpilot.contract.v1.TunnelSessionCursor
import app.netpilot.contract.v1.TunnelSessionExpectation
import app.netpilot.contract.v1.TunnelStatusResponse

/** Values projected from one actual, newly admitted UI journal record.
 * The adapter parses the typed values from canonicalPayload; reconstruction
 * below must still equal those original bytes and the actual reference digest.
 */
internal data class ObservedUiStartAdmission(
    val reference: MutationRef,
    val canonicalPayload: String,
    val expectedHostStateVersion: HostStateVersion,
    val smartRouting: Boolean,
    val expectedRoutingPolicySha256: String? = null,
)

/** Pure reads-only proof. It never creates/adopts/sends a Start or its reference. */
internal class OwnedUiStartAdmissionFence(
    private val profile: String,
    private val stopped: TunnelStatusResponse,
    priorCommandIDs: Set<String>,
) {
    private val priorIDs = priorCommandIDs.toSet()
    private val baselineVersion = stopped.lifecycle.hostStateVersion
    private val baselineSession = stopped.lifecycle.session
    private var actual: ObservedUiStartAdmission? = null
    private var witnessFloor = baselineVersion
    private var allocated: TunnelSessionCursor? = null
    private var terminal: HostCommandReceipt? = null
    private var active: TunnelStatusResponse? = null

    init {
        require(profile.isNotBlank() && profile.trim() == profile)
        check(stopped.hasLifecycle() && stopped.hasRuntime() && stopped.lifecycle.hasHostStateVersion())
        check(stopped.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED)
        check(stopped.runtime.hasHostRuntimeActive() && !stopped.runtime.hostRuntimeActive &&
            stopped.runtime.hasIngressActive() && !stopped.runtime.ingressActive &&
            stopped.runtime.hasControlEndpointActive() && !stopped.runtime.controlEndpointActive)
        check(baselineSession.hasSession() ||
            baselineSession.currentCase == TunnelSessionExpectation.CurrentCase.ABSENT && baselineSession.absent)
        validVersion(baselineVersion)
        if (baselineSession.hasSession()) validCursor(baselineSession.session)
        // A stopped tombstone may belong to the original profile. It is an exact
        // CAS baseline, not authority to require the next Start use that profile.
    }

    fun observe(candidates: List<ObservedUiStartAdmission>, witness: HostStateVersion): MutationRef? {
        covers(witness, witnessFloor)
        val newStarts = candidates.filter {
            it.reference.operation == Operation.OPERATION_START_TUNNEL && it.reference.logicalId !in priorIDs
        }
        check(newStarts.size <= 1) { "multiple new UI Start admissions; do not select a later command" }
        val next = newStarts.singleOrNull() ?: return actual?.reference
        covers(next.expectedHostStateVersion, baselineVersion)
        covers(witness, next.expectedHostStateVersion)
        val request = StartTunnelRequest.newBuilder()
            .setProfileId(profile).setSmartRouting(next.smartRouting)
            .setExpectedHostStateVersion(next.expectedHostStateVersion).setExpectedTunnel(baselineSession)
        // Preserve the actual UI's optional policy fence. Omitting it changes
        // the canonical bytes even when profile and stopped cursor are exact.
        next.expectedRoutingPolicySha256?.let { request.setExpectedRoutingPolicySha256(it) }
        val execute = ExecuteRequest.newBuilder().setStartTunnel(request).build()
        val canonical = AndroidControlV1HostCommandCanonicalizer.canonicalize(execute)
        check(canonical.canonicalJSON == next.canonicalPayload && canonical.fingerprint == next.reference.payloadFingerprint) {
            "actual UI Start payload does not bind the original profile/stopped cursor/policy expectation" }
        // This is validation of an already observed record, never dispatch or
        // manufacture of a MutationRef. All reference fields are the actual DTO.
        AndroidControlV1HostCommandCanonicalizer.validateMutationAdmission(RequestEnvelope.newBuilder()
            .setRequestId("owned-ui-start-admission-audit").setMutationRef(next.reference).setExecute(execute).build())
        actual?.let { check(it == next) { "observed UI Start identity changed" } }
        actual = next
        witnessFloor = witness
        return next.reference
    }

    /** false means the actual Start has not yet allocated its new cursor.
     * true with requireTerminal=false binds only that actual admission's assigned
     * cursor (e.g. audited consent); it does not authorize body Stop or cleanup.
     */
    fun requireReceipt(receipt: HostCommandReceipt, status: TunnelStatusResponse, requireTerminal: Boolean): Boolean {
        val admitted = checkNotNull(actual) { "no actual UI Start admission; reads only" }
        check(receipt.hasRef() && receipt.ref == admitted.reference) { "UI Start query changed reference" }
        check(receipt.hasHostStateVersion())
        covers(receipt.hostStateVersion, witnessFloor)
        check(receipt.state in setOf(MutationState.MUTATION_STATE_RESERVED,
            MutationState.MUTATION_STATE_RUNNING, MutationState.MUTATION_STATE_COMMITTED)) {
            "UI Start outcome is not a known accepted execution" }
        if (!receipt.hasTunnelSession() || baselineSession.hasSession() && receipt.tunnelSession == baselineSession.session) {
            check(!requireTerminal) { "terminal UI Start omitted its allocated cursor" }
            return false
        }
        val cursor = receipt.tunnelSession
        validCursor(cursor)
        val oldGeneration = if (baselineSession.hasSession()) baselineSession.session.ref.generation else 0L
        check(oldGeneration != Long.MAX_VALUE && cursor.ref.generation == oldGeneration + 1 && cursor.revision == 1L &&
            (!baselineSession.hasSession() || cursor.ref.opaqueId != baselineSession.session.ref.opaqueId &&
                cursor.updatedUnixMs > baselineSession.session.updatedUnixMs)) { "Start cursor is not its one allocated successor" }
        allocated?.let { check(it == cursor) { "Start allocated cursor changed" } }
        allocated = cursor
        check(status.hasLifecycle() && status.lifecycle.hasHostStateVersion() &&
            status.lifecycle.profileId == profile && status.lifecycle.session.hasSession() &&
            status.lifecycle.session.session == cursor) { "current status does not belong to this exact UI Start cursor" }
        covers(status.lifecycle.hostStateVersion, receipt.hostStateVersion)
        if (!requireTerminal) {
            check(status.lifecycle.state in setOf(TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_AWAITING_AUTHORIZATION,
                TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STARTING, TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING))
            return true
        }
        knownTerminal(receipt)
        activeStatus(status, profile)
        terminal?.let { previous ->
            check(previous.ref == receipt.ref && previous.tunnelSession == receipt.tunnelSession &&
                previous.terminalUnixMs == receipt.terminalUnixMs) { "Start terminal execution identity changed" }
        }
        terminal = receipt
        if (active == null) active = status else requireOwned(receipt, checkNotNull(active), status)
        witnessFloor = receipt.hostStateVersion
        return true
    }

    fun requireOwned(status: TunnelStatusResponse) =
        requireOwned(checkNotNull(terminal) { "Start terminal receipt unproven" },
            checkNotNull(active) { "Start running artifact/owner unproven" }, status)

    companion object {
        /** Active/sending-Stop only. A Stop successor needs its separate command
         * transition proof and is never accepted by this Start-owner function.
         */
        fun requireOwned(terminal: HostCommandReceipt, ownedRunning: TunnelStatusResponse, current: TunnelStatusResponse) {
            knownTerminal(terminal)
            check(ownedRunning.hasLifecycle() && ownedRunning.lifecycle.session.hasSession() &&
                ownedRunning.lifecycle.session.session == terminal.tunnelSession)
            val profile = ownedRunning.lifecycle.profileId
            activeStatus(ownedRunning, profile)
            activeStatus(current, profile)
            covers(ownedRunning.lifecycle.hostStateVersion, terminal.hostStateVersion)
            covers(current.lifecycle.hostStateVersion, ownedRunning.lifecycle.hostStateVersion)
            check(current.lifecycle.session.session == terminal.tunnelSession &&
                current.lifecycle.artifactApply.appliedArtifact == ownedRunning.lifecycle.artifactApply.appliedArtifact &&
                current.runtime.monitor.routeAuthoritySource == ownedRunning.runtime.monitor.routeAuthoritySource) {
                "UI fixture full cursor, artifact or native owner changed; do not Stop or delete" }
        }

        private fun knownTerminal(receipt: HostCommandReceipt) {
            check(receipt.hasRef() && receipt.ref.operation == Operation.OPERATION_START_TUNNEL &&
                receipt.state == MutationState.MUTATION_STATE_COMMITTED &&
                receipt.phase == HostCommandPhase.HOST_COMMAND_PHASE_SETTLED && receipt.hasTunnelSession() &&
                receipt.hasHostStateVersion() && !receipt.hasTerminalError() && receipt.terminalUnixMs > 0 &&
                receipt.terminalUnixMs == receipt.updatedUnixMs &&
                receipt.terminalUnixMs in receipt.ref.createdUnixMs..receipt.ref.expiresUnixMs)
            validCursor(receipt.tunnelSession)
        }

        private fun activeStatus(status: TunnelStatusResponse, profile: String) {
            check(profile.isNotBlank() && status.hasLifecycle() && status.hasRuntime() &&
                status.lifecycle.hasHostStateVersion() && status.lifecycle.profileId == profile &&
                status.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING &&
                status.lifecycle.session.hasSession() && status.lifecycle.hasArtifactApply() &&
                status.lifecycle.artifactApply.state == TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_APPLIED &&
                status.lifecycle.artifactApply.hasAppliedArtifact() &&
                status.runtime.hasHostRuntimeActive() && status.runtime.hostRuntimeActive &&
                status.runtime.hasIngressActive() && status.runtime.ingressActive &&
                status.runtime.hasControlEndpointActive() && status.runtime.controlEndpointActive &&
                status.runtime.hasNativeOwnerConfirmed() && status.runtime.nativeOwnerConfirmed &&
                status.runtime.hasMonitor() && status.runtime.monitor.hasRouteAuthoritySource())
            val owner = status.runtime.monitor.routeAuthoritySource
            val artifact = status.lifecycle.artifactApply.appliedArtifact.configSha256
            check(owner.profileId == profile && owner.ownerEpoch.isNotBlank() && owner.artifactSha256.isNotBlank() &&
                Regex("[0-9a-f]{64}").matches(artifact) && owner.artifactSha256 == "sha256:$artifact")
        }

        private fun validCursor(cursor: TunnelSessionCursor) {
            check(cursor.hasRef() && Regex("[0-9a-f]{64}").matches(cursor.ref.opaqueId) &&
                cursor.ref.generation > 0L && cursor.revision > 0L && cursor.updatedUnixMs > 0)
        }

        private fun validVersion(version: HostStateVersion) {
            check(Regex("h1:[0-9a-f]{32}").matches(version.lineage) && version.generation > 0L)
        }

        private fun covers(actual: HostStateVersion, floor: HostStateVersion) {
            validVersion(actual); validVersion(floor)
            check(actual.lineage == floor.lineage && java.lang.Long.compareUnsigned(actual.generation, floor.generation) >= 0) {
                "Host lineage changed or witness regressed" }
        }
    }
}
