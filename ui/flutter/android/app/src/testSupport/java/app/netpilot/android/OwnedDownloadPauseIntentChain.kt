package app.netpilot.android

import app.netpilot.contract.v1.*
import java.security.MessageDigest

/** One ordinary UI pause. This proof never sends, deletes or restores a product intent. */
internal object OwnedDownloadPauseIntentChain {
    data class Proof(val pending: TargetOperationIntentSnapshot, val after: TargetOperationIntentSnapshot,
        val finalDiskSHA256: String, val originalRef: MutationRef, val terminal: MutationReceipt)
    fun validate(initial: TargetOperationIntentSnapshot, initialDisk: ByteArray?, typedPending: TargetOperationIntentSnapshot,
        after: TargetOperationIntentSnapshot, finalDisk: ByteArray, rows: List<ByteArray>, profile: String,
        target: RuntimeTargetIdentity, configuration: String, controlRevision: Long, coreLineage: String, query: QueryMutationResponse): Proof {
        check(!initial.hasIntent() && !after.hasIntent() && initial.revision.isNotBlank() && after.revision.isNotBlank())
        val revision = Regex("pti1_[0-9a-f]{32}")
        check((initial.revision == AndroidTargetOperationIntentStore.EMPTY_REVISION || revision.matches(initial.revision)) &&
            revision.matches(typedPending.revision) && revision.matches(after.revision) && coreLineage.isNotBlank())
        if (initialDisk == null) check(initial.revision == AndroidTargetOperationIntentStore.EMPTY_REVISION)
        else check(OwnedIntentCaptureChain.decode(initialDisk).snapshot == initial)
        check(rows.size == 2 && rows.last().contentEquals(finalDisk)) { "one original UI Create/Delete chain required" }
        val created = OwnedIntentCaptureChain.decode(rows[0]); val deleted = OwnedIntentCaptureChain.decode(rows[1])
        check(created.previousRevision == initial.revision && created.snapshot == typedPending && typedPending.hasIntent() &&
            created.snapshot.revision != initial.revision && created.deletedIntentId.isEmpty() && created.deletedIntentSha256.isEmpty())
        val intent = typedPending.intent
        check(Regex("toi1_[0-9a-f]{32}").matches(intent.intentId) && intent.intentId != "toi1_" + "0".repeat(32))
        check(intent.hasTargetTransferControl()) { "foreign UI operation is not this pause" }
        val pause = intent.targetTransferControl
        check(pause.hasCommand() && pause.hasMutationRef())
        val command = pause.command; val ref = pause.mutationRef
        check(command.profileId == profile && command.target == target && command.expectedConfigurationRevision == configuration &&
            command.expectedControlRevision == controlRevision && command.hasPaused() && command.paused)
        val request = ExecuteRequest.newBuilder().setSetRuntimeTargetTransferPaused(command).build()
        check(ref.payloadFingerprint == AndroidControlV1MutationCanonicalizer.canonicalize(request).fingerprint)
        val identity = Regex("m1:([1-9][0-9]*):([1-9][0-9]*):([0-9a-f]{32})").matchEntire(ref.logicalId)
        check(identity != null && identity.groupValues[1].toLongOrNull() == ref.createdUnixMs &&
            identity.groupValues[2].toLongOrNull() == ref.expiresUnixMs && identity.groupValues[3] != "0".repeat(32) && intent.createdUnixMs == ref.createdUnixMs)
        check(ref.operation == Operation.OPERATION_SET_RUNTIME_TARGET_TRANSFER_PAUSED && ref.logicalId.isNotBlank() &&
            ref.createdUnixMs > 0 && ref.expiresUnixMs > ref.createdUnixMs && Regex("sha256:[0-9a-f]{64}").matches(ref.payloadFingerprint))
        check(deleted.previousRevision == typedPending.revision && deleted.snapshot == after && after.revision != typedPending.revision &&
            deleted.deletedIntentId == intent.intentId && deleted.deletedIntentSha256 == "sha256:" + sha(intent.toByteArray()))
        AndroidRuntimeTargetTransferControlValidation.query(query)
        val terminal = query.receipt; val result = query.targetTransferControl
        check(query.hasCommittedProfileId() && query.committedProfileId == profile && !query.hasTerminalError() &&
            result.configurationRevision == configuration && result.previousControlRevision == controlRevision &&
            result.controlRevision == controlRevision + 1L && result.target == target && result.hasPaused() && result.paused && result.appliesToNewConnections)
        check(terminal.hasRef() && terminal.ref == ref && terminal.state == MutationState.MUTATION_STATE_COMMITTED &&
            terminal.terminalUnixMs > 0 && terminal.hasStateVersion() && terminal.stateVersion.generation != 0L && terminal.stateVersion.lineage == coreLineage)
        return Proof(typedPending, after, sha(finalDisk), ref, terminal)
    }
    private fun sha(raw: ByteArray) = MessageDigest.getInstance("SHA-256").digest(raw).joinToString("") { "%02x".format(it.toInt() and 255) }
}
