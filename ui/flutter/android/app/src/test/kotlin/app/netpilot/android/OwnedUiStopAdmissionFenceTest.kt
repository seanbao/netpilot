package app.netpilot.android

import app.netpilot.contract.v1.*
import org.junit.Assert.*
import org.junit.Test

/** Admission validation only. The real replacement cursor positive is in OwnedStopAuthorityProofTest. */
class OwnedUiStopAdmissionFenceTest {
    @Test fun `no admission or multiple new admissions cannot authorize a guessed Stop`() {
        val fence = OwnedUiStopAdmissionFence(running, emptySet())
        assertNull(fence.observe(emptyList(), version))
        val row = row()
        assertThrows(IllegalStateException::class.java) {
            fence.observe(listOf(row, row.copy(reference = row.reference.toBuilder()
                .setLogicalId("m1:1000:61000:${"2".repeat(32)}").build())), version)
        }
        assertThrows(IllegalStateException::class.java) { fence.requireTerminal(terminal(row)) }
    }

    @Test fun `same ref later materialization cursor cannot be substituted in the actual Stop payload`() {
        val fence = OwnedUiStopAdmissionFence(running, emptySet())
        val later = cursor.toBuilder().setRevision(2).build()
        val canonical = AndroidControlV1HostCommandCanonicalizer.canonicalize(ExecuteRequest.newBuilder().setStopTunnel(
            StopTunnelRequest.newBuilder().setExpectedTunnel(later).setExpectedHostStateVersion(version)
                .setReason(TunnelStopReason.TUNNEL_STOP_REASON_USER)).build())
        val changed = row().copy(canonicalPayload = canonical.canonicalJSON,
            reference = row().reference.toBuilder().setPayloadFingerprint(canonical.fingerprint).build())
        assertThrows(IllegalStateException::class.java) { fence.observe(listOf(changed), version) }
    }

    @Test fun `only one original actual admission terminal for its complete old target is accepted`() {
        val fence = OwnedUiStopAdmissionFence(running, setOf("prior"))
        val row = row()
        assertEquals(row.reference, fence.observe(listOf(row), version))
        assertEquals(row.reference, fence.observe(emptyList(), version)) // Query the same ref, never rediscover another.
        fence.requireTerminal(terminal(row))
        for (bad in listOf(
            terminal(row).toBuilder().setState(MutationState.MUTATION_STATE_UNKNOWN).build(),
            terminal(row).toBuilder().setTunnelSession(cursor.toBuilder().setRevision(2)).build(),
            terminal(row).toBuilder().setRef(row.reference.toBuilder().setLogicalId("another-ref")).build(),
        )) assertThrows(IllegalStateException::class.java) { fence.requireTerminal(bad) }
    }

    private fun row(): ObservedUiStopAdmission {
        val canonical = AndroidControlV1HostCommandCanonicalizer.canonicalize(ExecuteRequest.newBuilder().setStopTunnel(
            StopTunnelRequest.newBuilder().setExpectedTunnel(cursor).setExpectedHostStateVersion(version)
                .setReason(TunnelStopReason.TUNNEL_STOP_REASON_USER)).build())
        return ObservedUiStopAdmission(MutationRef.newBuilder().setOperation(Operation.OPERATION_STOP_TUNNEL)
            .setLogicalId("m1:1000:61000:${"1".repeat(32)}").setCreatedUnixMs(1000).setExpiresUnixMs(61000)
            .setPayloadFingerprint(canonical.fingerprint).build(), canonical.canonicalJSON, version)
    }
    private fun terminal(row: ObservedUiStopAdmission) = HostCommandReceipt.newBuilder().setRef(row.reference)
        .setState(MutationState.MUTATION_STATE_COMMITTED).setPhase(HostCommandPhase.HOST_COMMAND_PHASE_SETTLED)
        .setTunnelSession(cursor).setHostStateVersion(version).setTerminalUnixMs(2000).setUpdatedUnixMs(2000).build()
    private val version = HostStateVersion.newBuilder().setLineage("h1:${"a".repeat(32)}").setGeneration(11).build()
    private val cursor = TunnelSessionCursor.newBuilder().setRef(TunnelSessionRef.newBuilder()
        .setOpaqueId("b".repeat(64)).setGeneration(1)).setRevision(1).setUpdatedUnixMs(1000).build()
    private val running = TunnelStatusResponse.newBuilder().setLifecycle(TunnelLifecycleSnapshot.newBuilder()
        .setState(TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING).setProfileId("owned")
        .setHostStateVersion(version).setSession(TunnelSessionExpectation.newBuilder().setSession(cursor))).build()
}
