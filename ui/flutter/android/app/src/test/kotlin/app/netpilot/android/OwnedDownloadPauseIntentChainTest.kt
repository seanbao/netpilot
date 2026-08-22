package app.netpilot.android

import app.netpilot.contract.v1.*
import java.nio.ByteBuffer
import java.security.MessageDigest
import org.junit.Assert.*
import org.junit.Test

/** Staged JVM regressions; execution belongs to the next reviewed source epoch. */
class OwnedDownloadPauseIntentChainTest {
    private val initial = TargetOperationIntentSnapshot.newBuilder().setRevision("pti1_empty").build()
    private val target = RuntimeTargetIdentity.newBuilder().setKind("domain").setValue("download.example").setPort(443).setProtocol("tcp").setFamily("any").build()
    private val configuration = "sha256:" + "c".repeat(64)
    private data class Case(val pending: TargetOperationIntentSnapshot, val after: TargetOperationIntentSnapshot,
        val rows: List<ByteArray>, val query: QueryMutationResponse)
    private fun case(control: Long = 0): Case {
        val command = SetRuntimeTargetTransferPausedRequest.newBuilder().setProfileId("owned").setTarget(target)
            .setExpectedConfigurationRevision(configuration).setExpectedControlRevision(control).setPaused(true).build()
        val request = ExecuteRequest.newBuilder().setSetRuntimeTargetTransferPaused(command).build()
        val ref = MutationRef.newBuilder().setLogicalId("m1:100:200:${"a".repeat(32)}")
            .setOperation(Operation.OPERATION_SET_RUNTIME_TARGET_TRANSFER_PAUSED)
            .setPayloadFingerprint(AndroidControlV1MutationCanonicalizer.canonicalize(request).fingerprint).setCreatedUnixMs(100).setExpiresUnixMs(200).build()
        val intent = TargetOperationIntent.newBuilder().setIntentId("toi1_${"b".repeat(32)}").setCreatedUnixMs(100)
            .setTargetTransferControl(PendingTargetTransferControlIntent.newBuilder().setCommand(command).setMutationRef(ref)).build()
        val pending = TargetOperationIntentSnapshot.newBuilder().setRevision("pti1_${"1".repeat(32)}").setIntent(intent).build()
        val after = TargetOperationIntentSnapshot.newBuilder().setRevision("pti1_${"2".repeat(32)}").build()
        val create = TargetOperationIntentDiskRecord.newBuilder().setSchemaVersion(1).setPreviousRevision(initial.revision).setSnapshot(pending).build()
        val delete = TargetOperationIntentDiskRecord.newBuilder().setSchemaVersion(1).setPreviousRevision(pending.revision).setSnapshot(after)
            .setDeletedIntentId(intent.intentId).setDeletedIntentSha256("sha256:" + sha(intent.toByteArray())).build()
        val receipt = MutationReceipt.newBuilder().setRef(ref).setState(MutationState.MUTATION_STATE_COMMITTED).setTerminalUnixMs(150)
            .setStateVersion(StateVersion.newBuilder().setLineage("core-original").setGeneration(10)).build()
        val query = QueryMutationResponse.newBuilder().setReceipt(receipt).setCommittedProfileId("owned")
            .setTargetTransferControl(RuntimeTargetTransferControlMutationResult.newBuilder().setConfigurationRevision(configuration)
                .setPreviousControlRevision(control).setControlRevision(control+1).setTarget(target).setPaused(true).setAppliesToNewConnections(true)).build()
        return Case(pending, after, listOf(envelope(create), envelope(delete)), query)
    }
    private fun proof(value: Case, profile: String = "owned") = OwnedDownloadPauseIntentChain.validate(initial, null,
        value.pending, value.after, value.rows.last(), value.rows, profile, target, configuration,
        value.pending.intent.targetTransferControl.command.expectedControlRevision, "core-original", value.query)
    @Test fun `ordinary pause original two records derive exact post empty slot`() {
        for (revision in listOf(0L,7L)) {
            val c=case(revision);val p=proof(c)
            assertEquals(c.after,p.after);assertEquals(c.pending.intent.targetTransferControl.mutationRef,p.originalRef)
            assertEquals(sha(c.rows.last()),p.finalDiskSHA256)
            assertNotEquals(initial,c.after) // The old exact-empty assertion rejects this valid owned lifecycle.
        }
    }
    @Test fun `foreign fixture or missing raw transition cannot authorize Stop`() {
        assertThrows(IllegalStateException::class.java) { proof(case(),"foreign") }
        val c=case();assertThrows(IllegalStateException::class.java) { proof(c.copy(rows=c.rows.take(1))) }
    }
    @Test fun `changed typed original or later empty revision cannot be adopted`() {
        val c=case()
        assertThrows(IllegalStateException::class.java) { proof(c.copy(pending=c.pending.toBuilder().setRevision("pti1_${"f".repeat(32)}").build())) }
        assertThrows(IllegalStateException::class.java) { proof(c.copy(after=c.after.toBuilder().setRevision("pti1_${"f".repeat(32)}").build())) }
    }
    @Test fun `unknown or another original receipt keeps cleanup blocked`() {
        val c=case()
        assertThrows(Exception::class.java) { proof(c.copy(query=c.query.toBuilder().setReceipt(c.query.receipt.toBuilder().setState(MutationState.MUTATION_STATE_RUNNING)).build())) }
        assertThrows(Exception::class.java) { proof(c.copy(query=c.query.toBuilder().setReceipt(c.query.receipt.toBuilder()
            .setRef(c.query.receipt.ref.toBuilder().setLogicalId("foreign"))).build())) }
    }
    @Test fun `foreign result and tampered raw disk cannot gain document projection`() {
        val c=case()
        assertThrows(Exception::class.java) { proof(c.copy(query=c.query.toBuilder().setTargetTransferControl(c.query.targetTransferControl.toBuilder().setPaused(false)).build())) }
        val bad=c.rows[0].copyOf().also { it[it.lastIndex]=(it.last().toInt() xor 1).toByte() }
        assertThrows(Exception::class.java) { proof(c.copy(rows=listOf(bad,c.rows.last()))) }
    }
    private fun envelope(record: TargetOperationIntentDiskRecord): ByteArray {
        val raw=record.toByteArray();return ByteBuffer.allocate(40+raw.size).putInt(0x4e505431).putInt(raw.size)
            .put(MessageDigest.getInstance("SHA-256").digest(raw)).put(raw).array()
    }
    private fun sha(raw: ByteArray)=MessageDigest.getInstance("SHA-256").digest(raw).joinToString("") { "%02x".format(it.toInt() and 255) }
}
