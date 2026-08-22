package app.netpilot.android

import app.netpilot.contract.v1.ExecuteRequest
import app.netpilot.contract.v1.HostStateVersion
import app.netpilot.contract.v1.MutationRef
import app.netpilot.contract.v1.Operation
import app.netpilot.contract.v1.RequestEnvelope
import app.netpilot.contract.v1.StartTunnelRequest
import app.netpilot.contract.v1.TunnelSessionExpectation
import app.netpilot.contract.v1.StopTunnelRequest
import app.netpilot.contract.v1.TunnelSessionCursor
import app.netpilot.contract.v1.TunnelSessionRef
import app.netpilot.contract.v1.TunnelStopReason
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Test

class AndroidExactHostControlDebugCodecTest {
    @Test fun preservesOriginalEnvelopeBytesFullNativeRowAndExternalProcessFacts() {
        val original = request()
        val decoded = decode(original = original)
        assertArrayEquals(original, decoded.request.toByteArray())
        assertEquals("profile-original", decoded.profileID)
        assertEquals(12_345L, decoded.expectedPID)
        assertEquals(67_890L, decoded.expectedStartTicks)
        assertEquals(BOOT, decoded.expectedBootID)
        assertEquals("pe1:${"a".repeat(64)}", decoded.nativeState.processEpoch.value)
        assertEquals(1_800_000_000_000L, decoded.nativeState.updatedUnixMs)
        assertNull(decoded.nativeState.observedOwner)
    }
    @Test fun missingNativeColumnIsNotFilledFromCurrentState() {
        assertThrows(IllegalArgumentException::class.java) { decode(native = native().replace("\"detail\":null,", "")) }
    }
    @Test fun duplicateNativeColumnIsRejectedBeforeCollapse() {
        assertThrows(IllegalArgumentException::class.java) { decode(native = native().replace("\"singleton\":1", "\"singleton\":1,\"singleton\":1")) }
    }
    @Test fun unknownNativeColumnIsRejected() {
        assertThrows(IllegalArgumentException::class.java) { decode(native = native().replace("\"singleton\":1", "\"singleton\":1,\"owner_absent\":true")) }
    }
    @Test fun floatCoercionAndPartialNativeOwnerAreRejected() {
        assertThrows(IllegalArgumentException::class.java) { decode(native = native().replace("\"resource_revision\":0", "\"resource_revision\":0.0")) }
        assertThrows(AndroidPlatformNativeRuntimeSqlRowsException::class.java) { decode(native = native().replace("\"observed_generation\":null", "\"observed_generation\":1")) }
    }
    @Test fun processBootAndStartTicksMustBeOriginalCanonicalPositiveFacts() {
        for (pid in listOf("0", "-1", "0123", "9223372036854775808")) {
            assertThrows(IllegalArgumentException::class.java) { decode(pid = pid) }
        }
        assertThrows(IllegalArgumentException::class.java) { decode(ticks = "0") }
        assertThrows(IllegalArgumentException::class.java) { decode(boot = "guessed") }
    }
    @Test fun malformedRequestCannotTurnIntoAReplacementRequest() {
        assertThrows(Exception::class.java) { decode(original = byteArrayOf(0xff.toByte())) }
        assertThrows(Exception::class.java) { decode(original = RequestEnvelope.getDefaultInstance().toByteArray()) }
    }
    @Test fun oversizedAndUntrimmedInputsAreRejected() {
        assertThrows(IllegalArgumentException::class.java) { decode(original = ByteArray(16_385)) }
        assertThrows(IllegalArgumentException::class.java) { decode(profile = " profile-original") }
        assertThrows(IllegalArgumentException::class.java) { decode(native = " ".repeat(16_385)) }
    }
    @Test fun changingTransportRequestIDDoesNotCreateAnotherOriginalMutationTombstone() {
        val original = RequestEnvelope.parseFrom(request())
        val anotherTokenSameMutation = original.toBuilder().setRequestId("another-debug-transport-id").build()
        assertEquals(AndroidExactHostControlDebugStore.mutationKey(original),
            AndroidExactHostControlDebugStore.mutationKey(anotherTokenSameMutation))
    }
    @Test fun tombstoneIdentityDoesNotDependOnRepackagedMutationFingerprint() {
        val original = RequestEnvelope.parseFrom(request())
        val altered = original.toBuilder().setMutationRef(original.mutationRef.toBuilder()
            .setPayloadFingerprint("sha256:${"f".repeat(64)}")).build()
        assertEquals(AndroidExactHostControlDebugStore.mutationKey(original),
            AndroidExactHostControlDebugStore.mutationKey(altered))
    }
    @Test fun absentToFreshModeRetainsTheOriginalStartIntentAndAbsenceMarker() {
        val original = startRequest()
        val decoded = AndroidExactHostControlDebugCodec.decode(original, "profile-original", native(), BOOT,
            "absent", "absent", absentToFresh = true)
        assertEquals(true, decoded.absentToFresh)
        assertEquals(0L, decoded.expectedPID); assertEquals(0L, decoded.expectedStartTicks)
        assertArrayEquals(original, decoded.request.toByteArray())
    }
    @Test fun absentProcessNeverAuthorizesStopOrAReplacementPid() {
        assertThrows(IllegalArgumentException::class.java) {
            AndroidExactHostControlDebugCodec.decode(request(), "profile-original", native(), BOOT,
                "absent", "absent", absentToFresh = true)
        }
        assertThrows(IllegalArgumentException::class.java) {
            AndroidExactHostControlDebugCodec.decode(startRequest(), "profile-original", native(), BOOT,
                "12345", "67890", absentToFresh = true)
        }
    }
    @Test fun legacyModeDoesNotAcceptAnAbsentProcessAsItsOriginalPid() {
        assertThrows(IllegalArgumentException::class.java) {
            AndroidExactHostControlDebugCodec.decode(startRequest(), "profile-original", native(), BOOT,
                "absent", "absent")
        }
    }

    private fun startRequest(): ByteArray {
        val stop = RequestEnvelope.parseFrom(request())
        val execute = ExecuteRequest.newBuilder().setStartTunnel(StartTunnelRequest.newBuilder()
            .setExpectedHostStateVersion(stop.execute.stopTunnel.expectedHostStateVersion)
            .setExpectedTunnel(TunnelSessionExpectation.newBuilder().setSession(stop.execute.stopTunnel.expectedTunnel))
            .setProfileId("profile-original").setSmartRouting(false).setExpectedRoutingPolicySha256("sha256:${"d".repeat(64)}")).build()
        val canonical = AndroidControlV1HostCommandCanonicalizer.canonicalize(execute)
        return stop.toBuilder().setExecute(execute).setMutationRef(stop.mutationRef.toBuilder()
            .setOperation(Operation.OPERATION_START_TUNNEL).setPayloadFingerprint(canonical.fingerprint)).build().toByteArray()
    }

    @Test fun stoppedJobNeverCompletesOrAsksForRetry() {
        val lease = AndroidExactHostControlDebugLease()
        var calls = 0
        lease.stop(); lease.finish { calls++ }; lease.stop(); lease.finish { calls++ }
        assertEquals(0, calls)
        assertEquals(true, lease.stopped)
    }
    @Test fun completedJobCompletesOnceDespiteLateFrameworkStop() {
        val lease = AndroidExactHostControlDebugLease()
        var calls = 0
        lease.finish { calls++ }; lease.stop(); lease.finish { calls++ }
        assertEquals(1, calls)
    }

    private fun decode(original: ByteArray = request(), native: String = native(), profile: String = "profile-original",
                       boot: String = BOOT, pid: String = "12345", ticks: String = "67890") =
        AndroidExactHostControlDebugCodec.decode(original, profile, native, boot, pid, ticks)

    private fun request(): ByteArray {
        val execute = ExecuteRequest.newBuilder().setStopTunnel(StopTunnelRequest.newBuilder()
            .setExpectedHostStateVersion(HostStateVersion.newBuilder().setLineage("h1:${"1".repeat(32)}").setGeneration(1))
            .setExpectedTunnel(TunnelSessionCursor.newBuilder().setRef(TunnelSessionRef.newBuilder()
                .setOpaqueId("4".repeat(64)).setGeneration(5)).setRevision(2).setUpdatedUnixMs(NOW - 10_000))
            .setReason(TunnelStopReason.TUNNEL_STOP_REASON_USER)).build()
        val canonical = AndroidControlV1HostCommandCanonicalizer.canonicalize(execute)
        return RequestEnvelope.newBuilder().setRequestId("exact-debug-original").setExecute(execute)
            .setMutationRef(MutationRef.newBuilder().setLogicalId("m1:${NOW - 1_000}:${NOW + 60_000}:${"1".repeat(32)}")
                .setOperation(Operation.OPERATION_STOP_TUNNEL).setCreatedUnixMs(NOW - 1_000)
                .setExpiresUnixMs(NOW + 60_000).setPayloadFingerprint(canonical.fingerprint)).build().toByteArray()
    }
    private fun native(): String = """{"singleton":1,"process_epoch":"pe1:${"a".repeat(64)}",
        "process_started_unix_ms":1799999900000,"service_generation":null,"lifecycle":"detached","resource_revision":0,
        "active_effect_id":null,"active_attempt":null,"active_claim_fingerprint":null,"active_kind":null,
        "active_process_epoch":null,"active_service_generation":null,"observed_token":null,"observed_generation":null,
        "observed_revision":null,"observed_updated_unix_ms":null,"observed_artifact_sha256":null,
        "observed_artifact_size_bytes":null,"observed_source_lineage":null,"observed_source_generation":null,
        "observed_smart_routing":null,"detail":null,"updated_unix_ms":1800000000000,"external_witness_id":"original-proof"}"""
    private companion object {
        const val NOW = 1_800_000_000_000L
        const val BOOT = "11111111-1111-1111-1111-111111111111"
    }
}
