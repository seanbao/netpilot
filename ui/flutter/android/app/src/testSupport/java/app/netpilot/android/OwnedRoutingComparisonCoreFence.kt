package app.netpilot.android

import app.netpilot.contract.v1.*

/** Test-only causal fence. A read may advance telemetry after the caller checks all
 * original/acknowledged desired data; it never resolves an unknown Core mutation.
 */
internal class OwnedRoutingComparisonCoreFence(initial: StateVersion) {
    private var latest = initial
    private var pending: MutationRef? = null
    private val acknowledged = mutableListOf<MutationReceipt>()
    val unresolvedMutation: MutationRef? get() = pending
    val terminalReceipts: List<MutationReceipt> get() = acknowledged.toList()
    init { check(initial.lineage.isNotBlank() && initial.generation != 0L) }
    fun requireKnown() { check(pending == null) { "Core outcome unknown; retain fixture without Stop/Delete/release/replay" } }
    fun acceptUnchangedRead(observed: StateVersion) {
        requireKnown(); covers(observed); latest = observed
    }
    fun begin(ref: MutationRef) {
        requireKnown()
        check(ref.logicalId.isNotBlank() && ref.payloadFingerprint.isNotBlank() && ref.operation in setOf(
            Operation.OPERATION_SAVE_PROFILE, Operation.OPERATION_UPSERT_RUNTIME_POLICY, Operation.OPERATION_DELETE_PROFILE))
        pending = ref
    }
    fun committed(receipt: MutationReceipt) {
        check(pending != null && receipt.hasRef() && receipt.ref == pending &&
            receipt.state == MutationState.MUTATION_STATE_COMMITTED && receipt.terminalUnixMs > 0 && receipt.hasStateVersion()) {
            "original exact committed Core terminal required; never resolve from a fresh catalogue"
        }
        covers(receipt.stateVersion); latest = receipt.stateVersion; acknowledged += receipt; pending = null
    }
    fun requireAcknowledgedSnapshot(observed: StateVersion) {
        requireKnown(); check(observed == latest) { "post-mutation catalogue is not its exact acknowledged source snapshot" }
    }
    private fun covers(observed: StateVersion) {
        check(observed.lineage == latest.lineage &&
            java.lang.Long.compareUnsigned(observed.generation, latest.generation) >= 0) {
            "Core source lineage changed or unsigned generation regressed"
        }
    }
}

/** One round's immutable original Host references, including a lost response. */
internal class OwnedRoutingComparisonHostFence {
    var originalStartRef: MutationRef? = null
        private set
    var originalStopRef: MutationRef? = null
        private set
    var startTerminal: HostCommandReceipt? = null
        private set
    var stopTerminal: HostCommandReceipt? = null
        private set

    fun beforeStart(ref: MutationRef) {
        check(originalStartRef == null && originalStopRef == null)
        requireRef(ref, Operation.OPERATION_START_TUNNEL)
        originalStartRef = ref
    }
    fun started(receipt: HostCommandReceipt) {
        check(startTerminal == null && originalStartRef != null)
        requireTerminal(receipt, checkNotNull(originalStartRef))
        startTerminal = receipt
    }
    fun beforeStop(ref: MutationRef) {
        check(startTerminal != null && originalStopRef == null) { "unknown Start cannot authorize Stop" }
        requireRef(ref, Operation.OPERATION_STOP_TUNNEL)
        originalStopRef = ref
    }
    fun stopped(receipt: HostCommandReceipt) {
        check(stopTerminal == null && originalStopRef != null)
        requireTerminal(receipt, checkNotNull(originalStopRef))
        val start = checkNotNull(startTerminal)
        check(receipt.tunnelSession == start.tunnelSession && receipt.hostStateVersion.lineage == start.hostStateVersion.lineage &&
            java.lang.Long.compareUnsigned(receipt.hostStateVersion.generation, start.hostStateVersion.generation) >= 0) {
            "Stop does not target the original complete Start cursor/Host lineage"
        }
        stopTerminal = receipt
    }
    fun requireClosed() {
        check(originalStartRef != null && startTerminal != null && originalStopRef != null && stopTerminal != null) {
            "unknown original Start/Stop outcome; retain fixture without Delete or mutation replay"
        }
    }
    private fun requireRef(ref: MutationRef, op: Operation) {
        check(ref.operation == op && ref.logicalId.isNotBlank() && Regex("sha256:[0-9a-f]{64}").matches(ref.payloadFingerprint) &&
            ref.createdUnixMs > 0 && ref.expiresUnixMs > ref.createdUnixMs) { "complete original Host reference required" }
    }
    private fun requireTerminal(receipt: HostCommandReceipt, ref: MutationRef) {
        check(receipt.hasRef() && receipt.ref == ref && receipt.state == MutationState.MUTATION_STATE_COMMITTED &&
            receipt.phase == HostCommandPhase.HOST_COMMAND_PHASE_SETTLED && !receipt.hasTerminalError() &&
            receipt.terminalUnixMs > 0 && receipt.hasHostStateVersion() && receipt.hostStateVersion.lineage.isNotBlank() &&
            receipt.hostStateVersion.generation != 0L && receipt.hasTunnelSession() && receipt.tunnelSession.hasRef() &&
            receipt.tunnelSession.ref.opaqueId.isNotBlank() && receipt.tunnelSession.ref.generation != 0L &&
            receipt.tunnelSession.revision != 0L && receipt.tunnelSession.updatedUnixMs > 0) { "exact original committed Host terminal required" }
    }
}
