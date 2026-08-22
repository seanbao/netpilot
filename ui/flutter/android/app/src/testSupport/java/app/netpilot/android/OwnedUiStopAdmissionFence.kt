package app.netpilot.android

import app.netpilot.contract.v1.*

/** All fields are copied from an actual durable UI Stop admission, never a generated request. */
internal data class ObservedUiStopAdmission(val reference: MutationRef, val canonicalPayload: String,
    val expectedHostStateVersion: HostStateVersion)

internal class OwnedUiStopAdmissionFence(private val running: TunnelStatusResponse, priorCommandIDs: Set<String>) {
    private val prior = priorCommandIDs.toSet()
    private var original: ObservedUiStopAdmission? = null

    init {
        check(running.hasLifecycle() && running.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING &&
            running.lifecycle.session.hasSession() && running.lifecycle.hasHostStateVersion())
    }

    fun observe(rows: List<ObservedUiStopAdmission>, witness: HostStateVersion): MutationRef? {
        covers(witness, running.lifecycle.hostStateVersion)
        val added = rows.filter { it.reference.operation == Operation.OPERATION_STOP_TUNNEL && it.reference.logicalId !in prior }
        check(added.size <= 1) { "multiple new UI Stop admissions; no cursor substitution" }
        val row = added.singleOrNull() ?: return original?.reference
        covers(row.expectedHostStateVersion, running.lifecycle.hostStateVersion)
        covers(witness, row.expectedHostStateVersion)
        val execute = ExecuteRequest.newBuilder().setStopTunnel(StopTunnelRequest.newBuilder()
            .setExpectedTunnel(running.lifecycle.session.session).setExpectedHostStateVersion(row.expectedHostStateVersion)
            .setReason(TunnelStopReason.TUNNEL_STOP_REASON_USER)).build()
        val canonical = AndroidControlV1HostCommandCanonicalizer.canonicalize(execute)
        check(canonical.canonicalJSON == row.canonicalPayload && canonical.fingerprint == row.reference.payloadFingerprint) {
            "actual UI Stop does not bind the original full running cursor" }
        AndroidControlV1HostCommandCanonicalizer.validateMutationAdmission(RequestEnvelope.newBuilder()
            .setRequestId("owned-ui-stop-admission-audit").setMutationRef(row.reference).setExecute(execute).build())
        original?.let { check(it == row) { "original UI Stop admission changed" } }
        original = row
        return row.reference
    }

    fun requireTerminal(receipt: HostCommandReceipt) {
        check(receipt.hasRef() && receipt.ref == checkNotNull(original).reference &&
            receipt.state == MutationState.MUTATION_STATE_COMMITTED && receipt.phase == HostCommandPhase.HOST_COMMAND_PHASE_SETTLED &&
            !receipt.hasTerminalError() && receipt.terminalUnixMs > 0 && receipt.updatedUnixMs == receipt.terminalUnixMs &&
            receipt.hasTunnelSession() && receipt.tunnelSession == running.lifecycle.session.session && receipt.hasHostStateVersion()) {
            "original UI Stop is not a known committed terminal for the frozen target" }
        covers(receipt.hostStateVersion, running.lifecycle.hostStateVersion)
    }

    private fun covers(actual: HostStateVersion, floor: HostStateVersion) {
        check(actual.lineage == floor.lineage && actual.lineage.isNotBlank() && actual.generation > 0 && floor.generation > 0 &&
            actual.generation >= floor.generation) { "UI Stop Host witness changed or regressed" }
    }
}
