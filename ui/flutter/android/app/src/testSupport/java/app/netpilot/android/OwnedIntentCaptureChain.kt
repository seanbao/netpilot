package app.netpilot.android

import app.netpilot.contract.v1.Operation
import app.netpilot.contract.v1.TargetOperationIntent
import app.netpilot.contract.v1.TargetOperationIntentDiskRecord
import app.netpilot.contract.v1.TargetOperationIntentSnapshot
import java.nio.ByteBuffer
import java.security.MessageDigest

/** Test-only passive evidence. It cannot acknowledge, replay or publish a product operation. */
internal object OwnedIntentCaptureChain {
    fun decode(raw: ByteArray): TargetOperationIntentDiskRecord {
        check(raw.size in 40..40 * 1024) { "captured intent envelope size is invalid" }
        val header = ByteBuffer.wrap(raw)
        check(header.int == 0x4e505431 && header.int == raw.size - 40)
        val expected = ByteArray(32).also(header::get)
        val body = raw.copyOfRange(40, raw.size)
        check(MessageDigest.isEqual(expected, MessageDigest.getInstance("SHA-256").digest(body)))
        return TargetOperationIntentDiskRecord.parseFrom(body).also {
            check(it.schemaVersion == 1 && it.hasSnapshot())
        }
    }

    fun validate(initial: TargetOperationIntentSnapshot, final: TargetOperationIntentSnapshot,
        rows: List<ByteArray>, profileID: String) {
        check(!initial.hasIntent() && !final.hasIntent() && initial.revision.isNotBlank() && final.revision.isNotBlank())
        check(rows.size == 4) { "original Create/Delete capture chain is incomplete or has extra transitions" }
        var revision = initial.revision
        var pending: TargetOperationIntent? = null
        val operations = mutableListOf<Operation>()
        for (raw in rows) {
            val record = decode(raw)
            check(record.previousRevision == revision && record.snapshot.revision != revision) {
                "original intent revision chain has a missing or foreign transition"
            }
            if (record.snapshot.hasIntent()) {
                check(pending == null && record.deletedIntentId.isEmpty() && record.deletedIntentSha256.isEmpty())
                val intent = record.snapshot.intent
                val commandProfile: String
                val operation: Operation
                when (intent.commandCase) {
                    TargetOperationIntent.CommandCase.ENHANCEMENT_GRANT_CONFIRM -> {
                        commandProfile = intent.enhancementGrantConfirm.command.profileId
                        operation = intent.enhancementGrantConfirm.mutationRef.operation
                        check(operation == Operation.OPERATION_CONFIRM_ENHANCEMENT_GRANT)
                    }
                    TargetOperationIntent.CommandCase.ENHANCEMENT_GRANT_REVOKE -> {
                        commandProfile = intent.enhancementGrantRevoke.command.profileId
                        operation = intent.enhancementGrantRevoke.mutationRef.operation
                        check(operation == Operation.OPERATION_REVOKE_ENHANCEMENT_GRANT)
                    }
                    else -> error("captured intent is not this scenario's grant operation")
                }
                check(commandProfile == profileID) { "captured intent belongs to a user or foreign profile" }
                operations += operation
                pending = intent
            } else {
                val original = checkNotNull(pending) { "empty tombstone has no captured original Create" }
                val sha = MessageDigest.getInstance("SHA-256").digest(original.toByteArray())
                    .joinToString("") { "%02x".format(it.toInt() and 255) }
                check(record.deletedIntentId == original.intentId && record.deletedIntentSha256 == "sha256:$sha") {
                    "empty tombstone does not delete the exact captured original intent"
                }
                pending = null
            }
            revision = record.snapshot.revision
        }
        check(pending == null && revision == final.revision)
        check(operations == listOf(Operation.OPERATION_CONFIRM_ENHANCEMENT_GRANT, Operation.OPERATION_REVOKE_ENHANCEMENT_GRANT))
    }
}
