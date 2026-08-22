package app.netpilot.android

import app.netpilot.contract.v1.*
import java.nio.ByteBuffer
import java.security.MessageDigest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Test

class OwnedIntentCaptureChainTest {
    private val initial = TargetOperationIntentSnapshot.newBuilder().setRevision("pti1_empty").build()
    private val final = TargetOperationIntentSnapshot.newBuilder().setRevision("pti1_${"4".repeat(32)}").build()

    @Test fun `actual Create Delete bytes bind both owned grant commands and final tombstone`() {
        val rows = chain()
        OwnedIntentCaptureChain.validate(initial, final, rows, "owned")
        assertEquals("toi1_${"2".repeat(32)}", OwnedIntentCaptureChain.decode(rows.last()).deletedIntentId)
    }

    @Test fun `foreign profile or unrelated pending operation cannot gain an empty slot exception`() {
        assertThrows(IllegalStateException::class.java) {
            OwnedIntentCaptureChain.validate(initial, final, chain("foreign"), "owned")
        }
        val rows = chain().toMutableList()
        val original = OwnedIntentCaptureChain.decode(rows.first())
        val foreign = original.snapshot.intent.toBuilder().clearEnhancementGrantConfirm()
            .setClear(PendingTargetClearIntent.getDefaultInstance()).build()
        rows[0] = envelope(original.toBuilder().setSnapshot(original.snapshot.toBuilder().setIntent(foreign)).build())
        assertThrows(IllegalStateException::class.java) {
            OwnedIntentCaptureChain.validate(initial, final, rows, "owned")
        }
    }

    @Test fun `missing tampered reordered or unrelated final records fail closed`() {
        val good = chain()
        val wrongDeleted = OwnedIntentCaptureChain.decode(good.last()).toBuilder().setDeletedIntentSha256("sha256:${"f".repeat(64)}").build()
        val cases = listOf(good.drop(1), good.reversed(), good.dropLast(1) + envelope(wrongDeleted),
            good.toMutableList().apply { this[0] = this[0].copyOf().also { it[it.lastIndex] = (it.last().toInt() xor 1).toByte() } })
        cases.forEach { rows -> assertThrows(IllegalStateException::class.java) {
            OwnedIntentCaptureChain.validate(initial, final, rows, "owned")
        } }
    }

    private fun chain(profile: String = "owned"): List<ByteArray> {
        fun intent(revoke: Boolean): TargetOperationIntent {
            val builder = TargetOperationIntent.newBuilder().setIntentId("toi1_${(if (revoke) "2" else "1").repeat(32)}")
            val ref = MutationRef.newBuilder().setOperation(if (revoke) Operation.OPERATION_REVOKE_ENHANCEMENT_GRANT else Operation.OPERATION_CONFIRM_ENHANCEMENT_GRANT)
            if (revoke) builder.setEnhancementGrantRevoke(PendingEnhancementGrantRevokeIntent.newBuilder()
                .setCommand(RevokeEnhancementGrantRequest.newBuilder().setProfileId(profile)).setMutationRef(ref))
            else builder.setEnhancementGrantConfirm(PendingEnhancementGrantConfirmIntent.newBuilder()
                .setCommand(ConfirmEnhancementGrantRequest.newBuilder().setProfileId(profile)).setMutationRef(ref))
            return builder.build()
        }
        fun created(value: TargetOperationIntent, revision: String, previous: String) = TargetOperationIntentDiskRecord.newBuilder()
            .setSchemaVersion(1).setPreviousRevision(previous)
            .setSnapshot(TargetOperationIntentSnapshot.newBuilder().setRevision(revision).setIntent(value)).build()
        fun deleted(value: TargetOperationIntent, revision: String, previous: String): TargetOperationIntentDiskRecord {
            val sha = MessageDigest.getInstance("SHA-256").digest(value.toByteArray()).joinToString("") { "%02x".format(it.toInt() and 255) }
            return TargetOperationIntentDiskRecord.newBuilder().setSchemaVersion(1).setPreviousRevision(previous)
                .setSnapshot(TargetOperationIntentSnapshot.newBuilder().setRevision(revision))
                .setDeletedIntentId(value.intentId).setDeletedIntentSha256("sha256:$sha").build()
        }
        val confirm = intent(false); val revoke = intent(true)
        val r1 = "pti1_${"1".repeat(32)}"; val r2 = "pti1_${"2".repeat(32)}"; val r3 = "pti1_${"3".repeat(32)}"
        return listOf(created(confirm, r1, initial.revision), deleted(confirm, r2, r1),
            created(revoke, r3, r2), deleted(revoke, final.revision, r3)).map(::envelope)
    }

    private fun envelope(record: TargetOperationIntentDiskRecord): ByteArray {
        val body = record.toByteArray()
        return ByteBuffer.allocate(40 + body.size).putInt(0x4e505431).putInt(body.size)
            .put(MessageDigest.getInstance("SHA-256").digest(body)).put(body).array()
    }
}
