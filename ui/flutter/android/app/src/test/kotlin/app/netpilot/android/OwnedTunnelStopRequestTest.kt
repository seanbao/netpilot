package app.netpilot.android

import app.netpilot.contract.v1.HostStateVersion
import app.netpilot.contract.v1.TunnelLifecycleSnapshot
import app.netpilot.contract.v1.TunnelLifecycleState
import app.netpilot.contract.v1.TunnelSessionCursor
import app.netpilot.contract.v1.TunnelSessionExpectation
import app.netpilot.contract.v1.TunnelSessionRef
import app.netpilot.contract.v1.TunnelStatusResponse
import app.netpilot.contract.v1.TunnelStopReason
import org.junit.Assert.*
import org.junit.Test

class OwnedTunnelStopRequestTest {
    @Test fun `cleanup preserves the exact captured cursor and Host CAS without adopting a later snapshot`() {
        val captured = status("owned")
        val command = ownedTunnelStopRequest("owned", captured).stopTunnel
        val successor = captured.toBuilder().setLifecycle(captured.lifecycle.toBuilder()
            .setHostStateVersion(captured.lifecycle.hostStateVersion.toBuilder().setGeneration(12))
            .setSession(TunnelSessionExpectation.newBuilder().setSession(captured.lifecycle.session.session.toBuilder()
                .setRef(captured.lifecycle.session.session.ref.toBuilder().setGeneration(2))))).build()

        assertEquals(captured.lifecycle.session.session, command.expectedTunnel)
        assertEquals(captured.lifecycle.hostStateVersion, command.expectedHostStateVersion)
        assertNotEquals(successor.lifecycle.session.session, command.expectedTunnel)
        assertNotEquals(successor.lifecycle.hostStateVersion, command.expectedHostStateVersion)
        assertEquals(TunnelStopReason.TUNNEL_STOP_REASON_USER, command.reason)
    }

    @Test fun `a selected fixture profile cannot authorize stopping a foreign running profile`() {
        val foreign = status("user-profile")
        assertThrows(IllegalStateException::class.java) { ownedTunnelStopRequest("owned", foreign) }
        assertEquals("user-profile", foreign.lifecycle.profileId)
    }

    @Test fun `unknown status absent session and missing Host fence require manual review`() {
        assertThrows(IllegalStateException::class.java) {
            ownedTunnelStopRequest("owned", TunnelStatusResponse.getDefaultInstance())
        }
        val captured = status("owned")
        listOf(
            captured.toBuilder().setLifecycle(captured.lifecycle.toBuilder().clearSession()).build(),
            captured.toBuilder().setLifecycle(captured.lifecycle.toBuilder().clearHostStateVersion()).build(),
        ).forEach { unknown ->
            assertThrows(IllegalStateException::class.java) { ownedTunnelStopRequest("owned", unknown) }
        }
        assertThrows(IllegalArgumentException::class.java) { ownedTunnelStopRequest(" owned ", captured) }
    }

    private fun status(profile: String): TunnelStatusResponse = TunnelStatusResponse.newBuilder()
        .setLifecycle(TunnelLifecycleSnapshot.newBuilder()
            .setProfileId(profile)
            .setState(TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING)
            .setHostStateVersion(HostStateVersion.newBuilder().setLineage("h1:${"a".repeat(32)}").setGeneration(11))
            .setSession(TunnelSessionExpectation.newBuilder().setSession(TunnelSessionCursor.newBuilder()
                .setRef(TunnelSessionRef.newBuilder().setOpaqueId("b".repeat(64)).setGeneration(1))
                .setRevision(3).setUpdatedUnixMs(1000))))
        .build()
}
