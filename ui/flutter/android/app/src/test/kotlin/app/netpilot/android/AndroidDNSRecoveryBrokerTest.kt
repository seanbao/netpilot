package app.netpilot.android

import app.netpilot.contract.v1.*
import java.io.IOException
import java.util.concurrent.Executor
import org.junit.Assert.*
import org.junit.Test

class AndroidDNSRecoveryBrokerTest {
    @Test fun `one immutable user ticket runs once while query remains read only`() {
        val f = Fixture()
        assertEquals("running", f.begin().disposition)
        assertEquals("running", f.begin().disposition)
        assertEquals(1, f.work.size)
        assertEquals("running", f.query().disposition)
        assertEquals(0, f.native.runs)
        f.work.removeFirst().run()
        assertEquals("applied", f.query().disposition)
        assertEquals(1, f.native.runs)
        assertTrue(f.begin().cacheApplied)
        assertEquals(1, f.native.runs)
        assertThrows(AndroidControlV1OperationException::class.java) { f.broker.execute(RecoverRuntimeDNSRequest.newBuilder()
            .setBegin(f.request.toBuilder().setMaxExchanges(3)).build()) }
    }
    @Test fun `cancel before queued invocation closes exact ticket without falsely reporting success`() {
        val f = Fixture()
        f.begin()
        assertEquals("cancelled", f.query(cancel = true).disposition)
        f.work.removeFirst().run()
        assertEquals("cancelled", f.query().disposition)
        assertFalse(f.query().cacheApplied)
        assertEquals(0, f.native.applied)
        assertEquals(listOf(f.request.ticket.source.ownerEpoch), f.native.cancelOwners)
    }
    @Test fun `uncertain native return recovers original receipt using pure query after owner change`() {
        val f = Fixture()
        f.native.throwAfterApply = true
        f.begin()
        f.work.removeFirst().run()
        f.authorized = false
        assertEquals("applied", f.query().disposition)
        assertEquals(1, f.native.runs)
        assertEquals(1, f.native.applied)
    }
    @Test fun `stale source malformed fields and queue capacity never schedule another action`() {
        val f = Fixture()
        f.authorized = false
        assertEquals("source_revoked", f.begin().reasonCode)
        assertTrue(f.work.isEmpty())
        f.authorized = true
        f.begin()
        val other = f.request.toBuilder().setTicket(f.request.ticket.toBuilder().setRecoveryId("recover:other")).build()
        assertEquals("capacity_exhausted", f.broker.execute(RecoverRuntimeDNSRequest.newBuilder().setBegin(other).build()).reasonCode)
        assertEquals(1, f.work.size)
        for (bad in listOf(f.request.toBuilder().setHost("https://secret.test/path"), f.request.toBuilder().setQueryType(65),
            f.request.toBuilder().setCandidateId("unconfigured"))) {
            assertThrows(AndroidControlV1OperationException::class.java) { f.broker.execute(RecoverRuntimeDNSRequest.newBuilder().setBegin(bad).build()) }
        }
    }
    @Test fun `unknown or expired Host receipt never adopts a ticket or claims no effects`() {
        val f = Fixture()
        assertEquals("not_found", f.query(cancel = true).disposition)
        assertEquals(0, f.native.queries)
        assertTrue(f.native.cancelOwners.isEmpty())
        f.begin(); f.work.removeFirst().run()
        f.now += 130_000
        assertEquals("not_found", f.query().disposition)
        assertEquals(1, f.native.runs)
    }

    private class Fixture {
        var now = 1_800_000_000_000L
        var authorized = true
        val work = ArrayDeque<Runnable>()
        val request = RuntimeDNSRecoveryBegin.newBuilder()
            .setTicket(RuntimeDNSRecoveryTicket.newBuilder().setRecoveryId("recover:one").setSource(AndroidDNSCaptureTest.source().toProto()))
            .setProfileId("profile-dns").setTriggerOperationId("dns:trigger").setCandidateId("configured_default")
            .setHost("target.controlled.test").setQueryType(1).setDeadlineUnixMs(now + 3_000).setMaxExchanges(2).build()
        val native = Native(request)
        val broker = AndroidDNSRecoveryBroker(native, { authorized }, Executor { work.addLast(it) }, { now })
        fun begin() = broker.execute(RecoverRuntimeDNSRequest.newBuilder().setBegin(request).build())
        fun query(cancel: Boolean = false) = broker.execute(RecoverRuntimeDNSRequest.newBuilder().apply {
            if (cancel) setCancel(request.ticket) else setQuery(request.ticket)
        }.build())
    }
    private class Native(private val begin: RuntimeDNSRecoveryBegin) : AndroidNativeDNSRecoveryPort {
        var runs = 0
        var queries = 0
        var applied = 0
        var cancelled = false
        var completed = false
        var throwAfterApply = false
        val cancelOwners = mutableListOf<String>()
        override fun run(encoded: String): String {
            runs++
            assertEquals(begin.ticket.recoveryId, BoundedNativeJSON(encoded).objectValue().string("recovery_id"))
            completed = true
            if (!cancelled) applied++
            if (throwAfterApply) throw IOException("uncertain native return")
            return receipt()
        }
        override fun query(ownerEpoch: String, captureID: String, recoveryID: String): String {
            queries++
            assertEquals(begin.ticket.source.ownerEpoch, ownerEpoch)
            assertEquals(begin.ticket.source.captureId, captureID)
            assertEquals(begin.ticket.recoveryId, recoveryID)
            return receipt()
        }
        override fun cancel(ownerEpoch: String, captureID: String, recoveryID: String) { cancelOwners += ownerEpoch; cancelled = true }
        private fun receipt(): String {
            val disposition = if (cancelled) "cancelled" else if (completed) "applied" else "not_found"
            return """{"recovery_id":"${begin.ticket.recoveryId}","trigger_operation_id":"${begin.triggerOperationId}","capture_id":"${begin.ticket.source.captureId}","candidate_id":"configured_default","disposition":"$disposition","reason":"${if (cancelled) "cancelled_before_admission" else if (completed) "native_cache_cas" else "receipt_unavailable"}","started_unix_ns":1800000000000000000,"ended_unix_ns":1800000000001000000,"exchange_attempts":${if (completed && !cancelled) 1 else 0},"cache_applied":${completed && !cancelled}}"""
        }
    }
}
