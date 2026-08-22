package app.netpilot.android

import app.netpilot.contract.v1.*

/** Optional Wire observer: the original reference is retained before its only dispatch. */
internal interface ScopedDownloadCoreMutationRetention {
    fun beforeDispatch(ref: MutationRef)
    fun committed(receipt: MutationReceipt)
    fun beforeLeaseRelease()
}

/** Test-only causal custody. A new catalogue cannot resolve an unknown mutation or
 * authorize the next mutation before the exact committed snapshot is acknowledged.
 */
internal class OwnedScopedDownloadCoreFence(initial: StateVersion) {
    private var latest = initial
    private var pending: MutationRef? = null
    private var acknowledgementPending = false
    private val receipts = mutableListOf<MutationReceipt>()
    val unresolvedMutation: MutationRef? get() = pending
    val awaitingExactAcknowledgement: Boolean get() = acknowledgementPending
    val terminalReceipts: List<MutationReceipt> get() = receipts.toList()
    val acknowledgedVersion: StateVersion get() = latest
    init { check(initial.lineage.isNotBlank() && initial.generation != 0L) }
    fun restoreAcknowledgedHistory(retained: List<MutationReceipt>) {
        check(receipts.isEmpty() && pending == null && !acknowledgementPending)
        val seen = mutableSetOf<String>()
        var previous: StateVersion? = null
        retained.forEach { receipt ->
            check(receipt.hasRef() && seen.add(receipt.ref.logicalId) && receipt.ref.logicalId.isNotBlank() &&
                receipt.ref.operation in setOf(Operation.OPERATION_SAVE_PROFILE, Operation.OPERATION_UPDATE_APP_VPN_SCOPE,
                    Operation.OPERATION_CONFIRM_ENHANCEMENT_GRANT, Operation.OPERATION_REVOKE_ENHANCEMENT_GRANT,
                    Operation.OPERATION_DELETE_PROFILE) && receipt.ref.createdUnixMs > 0 && receipt.ref.expiresUnixMs > receipt.ref.createdUnixMs &&
                Regex("sha256:[0-9a-f]{64}").matches(receipt.ref.payloadFingerprint) &&
                receipt.state == MutationState.MUTATION_STATE_COMMITTED && receipt.terminalUnixMs > 0 && receipt.hasStateVersion() &&
                receipt.stateVersion.generation != 0L && receipt.stateVersion.lineage == latest.lineage && java.lang.Long.compareUnsigned(receipt.stateVersion.generation, latest.generation) <= 0)
            previous?.let { check(java.lang.Long.compareUnsigned(receipt.stateVersion.generation, it.generation) >= 0) }
            previous = receipt.stateVersion
        }
        receipts += retained
    }
    fun requireNoPending() { check(pending == null) { "original Core outcome unknown; no Stop/Delete or mutation replay" } }
    fun requireKnown() {
        requireNoPending()
        check(!acknowledgementPending) { "exact committed Core catalogue has not been acknowledged; no fresh-summary adoption" }
    }
    fun begin(ref: MutationRef) {
        requireKnown()
        check(ref.operation in setOf(Operation.OPERATION_SAVE_PROFILE, Operation.OPERATION_UPDATE_APP_VPN_SCOPE,
            Operation.OPERATION_CONFIRM_ENHANCEMENT_GRANT, Operation.OPERATION_REVOKE_ENHANCEMENT_GRANT,
            Operation.OPERATION_DELETE_PROFILE) && ref.logicalId.isNotBlank() &&
            Regex("sha256:[0-9a-f]{64}").matches(ref.payloadFingerprint) && ref.createdUnixMs > 0 && ref.expiresUnixMs > ref.createdUnixMs)
        pending = ref
    }
    fun committed(receipt: MutationReceipt) {
        check(pending != null && receipt.hasRef() && receipt.ref == pending &&
            receipt.state == MutationState.MUTATION_STATE_COMMITTED && receipt.terminalUnixMs > 0 && receipt.hasStateVersion()) {
            "only the original exact committed Core terminal can close its pending reference"
        }
        covers(receipt.stateVersion)
        latest = receipt.stateVersion
        receipts += receipt
        pending = null
        acknowledgementPending = true
    }
    fun requireExactSnapshot(observed: StateVersion) {
        requireNoPending()
        check(observed == latest) { "catalogue is not the original committed snapshot; retain fixture without adopting new metadata" }
    }
    fun acknowledged(observed: StateVersion) {
        check(acknowledgementPending)
        requireExactSnapshot(observed)
        acknowledgementPending = false
    }
    fun acceptUnchangedRead(observed: StateVersion) {
        requireKnown()
        covers(observed)
        latest = observed
    }
    private fun covers(observed: StateVersion) {
        check(observed.lineage == latest.lineage && java.lang.Long.compareUnsigned(observed.generation, latest.generation) >= 0) {
            "Core lineage changed or its unsigned version regressed"
        }
    }
}
