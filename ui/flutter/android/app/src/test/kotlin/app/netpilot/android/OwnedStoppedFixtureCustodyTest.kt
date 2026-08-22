package app.netpilot.android

import app.netpilot.contract.v1.*
import org.junit.Assert.*
import org.junit.Test

class OwnedStoppedFixtureCustodyTest {
    private val empty = TargetOperationIntentSnapshot.newBuilder().setRevision("pti1_empty").build()
    private val baseline = status(TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED, null)

    @Test fun `a live baseline or a pending operation causes zero mutation dispatches`() {
        assertThrows(IllegalStateException::class.java) {
            OwnedStoppedFixtureCustody(status(TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING), empty)
        }
        assertThrows(IllegalStateException::class.java) {
            OwnedStoppedFixtureCustody(baseline, empty.toBuilder().setIntent(TargetOperationIntent.getDefaultInstance()).build())
        }
    }

    @Test fun `fresh preflight cannot adopt a changed stopped cursor or pending revision`() {
        val custody = OwnedStoppedFixtureCustody(baseline, empty)
        var sends = 0
        listOf(
            baseline.toBuilder().setLifecycle(baseline.lifecycle.toBuilder().setSession(
                TunnelSessionExpectation.newBuilder().setSession(cursor()))).build() to empty,
            baseline to empty.toBuilder().setRevision("pti1_${"1".repeat(32)}").build(),
        ).forEach { (current, pending) ->
            assertThrows(IllegalStateException::class.java) {
                custody.start("owned", current, pending) { sends++; terminal(Operation.OPERATION_START_TUNNEL) }
            }
        }
        assertEquals(0, sends)
        assertFalse(custody.startAttempted)
    }

    @Test fun `a lost Start response never authorizes another Start Stop or Delete proof`() {
        val custody = OwnedStoppedFixtureCustody(baseline, empty)
        var starts = 0
        var stops = 0
        assertThrows(IllegalStateException::class.java) {
            custody.start("owned", baseline, empty) { starts++; error("lost terminal response") }
        }
        assertThrows(IllegalStateException::class.java) {
            custody.start("owned", baseline, empty) { starts++; terminal(Operation.OPERATION_START_TUNNEL) }
        }
        assertThrows(IllegalStateException::class.java) {
            custody.stopOnce(status(TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING)) { _, _ ->
                stops++; terminal(Operation.OPERATION_STOP_TUNNEL)
            }
        }
        val unprovedStopped = status(TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED)
        assertThrows(IllegalStateException::class.java) { custody.sameStopped(unprovedStopped, unprovedStopped) }
        assertEquals(1, starts)
        assertEquals(0, stops)
    }

    @Test fun `missing uncommitted or wrong-operation Start terminal cannot establish custody`() {
        listOf(
            terminal(Operation.OPERATION_START_TUNNEL).toBuilder().clearTunnelSession().build(),
            terminal(Operation.OPERATION_START_TUNNEL).toBuilder().setState(MutationState.MUTATION_STATE_RUNNING).build(),
            terminal(Operation.OPERATION_STOP_TUNNEL),
        ).forEach { receipt ->
            val custody = OwnedStoppedFixtureCustody(baseline, empty)
            assertThrows(IllegalStateException::class.java) { custody.start("owned", baseline, empty) { receipt } }
            assertThrows(IllegalStateException::class.java) { custody.owned(status(TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING)) }
        }
    }

    @Test fun `a foreign profile or a later same-profile session never receives Stop`() {
        val custody = started()
        var sends = 0
        val own = status(TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING)
        listOf(
            own.toBuilder().setLifecycle(own.lifecycle.toBuilder().setProfileId("user-profile")).build(),
            own.toBuilder().setLifecycle(own.lifecycle.toBuilder().setSession(TunnelSessionExpectation.newBuilder()
                .setSession(cursor().toBuilder().setRef(cursor().ref.toBuilder().setOpaqueId("later").setGeneration(2))))).build(),
        ).forEach { later -> assertThrows(IllegalStateException::class.java) {
            custody.stopOnce(later) { _, _ -> sends++; terminal(Operation.OPERATION_STOP_TUNNEL) }
        } }
        assertEquals(0, sends)
        assertFalse(custody.stopAttempted)
    }

    @Test fun `a failed owned Stop is not resent against a fresher cursor`() {
        val custody = started()
        var sends = 0
        val own = status(TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING)
        assertThrows(IllegalStateException::class.java) {
            custody.stopOnce(own) { profile, expected ->
                assertEquals("owned", profile); assertEquals(own, expected)
                sends++; error("Host CAS conflict or unknown terminal")
            }
        }
        val fresher = own.toBuilder().setLifecycle(own.lifecycle.toBuilder().setHostStateVersion(host(12))).build()
        assertThrows(IllegalStateException::class.java) {
            custody.stopOnce(fresher) { _, _ -> sends++; terminal(Operation.OPERATION_STOP_TUNNEL) }
        }
        assertEquals(1, sends)
    }

    @Test fun `fresh stopping or stopped status without the original Stop proof never dispatches another Stop`() {
        for (phase in listOf(TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPING, TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED)) {
            val custody = started()
            var sends = 0
            assertThrows(IllegalStateException::class.java) {
                custody.stopOnce(status(phase)) { _, _ -> sends++; terminal(Operation.OPERATION_STOP_TUNNEL) }
            }
            assertEquals(0, sends)
        }
    }

    @Test fun `one exact Stop keeps its target but a fresh quiet status is not its successor proof`() {
        val custody = started()
        var sends = 0
        val current = status(TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING)
        val receipt = custody.stopOnce(current) { profile, expected ->
            sends++; assertEquals("owned", profile); assertEquals(current, expected)
            terminal(Operation.OPERATION_STOP_TUNNEL)
        }
        assertEquals(1, sends)
        assertEquals(cursor(), receipt.tunnelSession)
        val stopped = status(TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED)
        assertThrows(IllegalStateException::class.java) { custody.sameStopped(stopped, stopped) }
    }

    @Test fun `same ref later revision artifact or native owner changes cause zero Stop dispatches`() {
        val current = status(TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING)
        val laterRevision = current.toBuilder().setLifecycle(current.lifecycle.toBuilder().setSession(
            TunnelSessionExpectation.newBuilder().setSession(cursor().toBuilder().setRevision(2)))).build()
        val laterArtifact = current.toBuilder().setLifecycle(current.lifecycle.toBuilder().setArtifactApply(
            current.lifecycle.artifactApply.toBuilder().setAppliedArtifact(current.lifecycle.artifactApply.appliedArtifact.toBuilder()
                .setConfigSha256("f".repeat(64))))).build()
        val laterNative = current.toBuilder().setRuntime(current.runtime.toBuilder().setMonitor(current.runtime.monitor.toBuilder()
            .setRouteAuthoritySource(current.runtime.monitor.routeAuthoritySource.toBuilder().setOwnerEpoch("later-native")))).build()
        for (later in listOf(laterRevision, laterArtifact, laterNative)) {
            val custody = started()
            var sends = 0
            assertThrows(IllegalStateException::class.java) {
                custody.stopOnce(later) { _, _ -> sends++; terminal(Operation.OPERATION_STOP_TUNNEL) }
            }
            assertEquals(0, sends)
        }
    }

    @Test fun `an unknown Start or later owner cannot reach revoke or Delete cleanup`() {
        val later = status(TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING).toBuilder()
            .setLifecycle(status(TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING).lifecycle.toBuilder()
                .setSession(TunnelSessionExpectation.newBuilder().setSession(cursor().toBuilder()
                    .setRef(cursor().ref.toBuilder().setGeneration(2))))).build()
        for ((custody, current) in listOf(OwnedStoppedFixtureCustody(baseline, empty) to later, started() to later)) {
            val actions = mutableListOf<String>()
            assertThrows(IllegalStateException::class.java) {
                runKnownStoppedFixtureCleanup(
                    quiesce = { custody.stopOnce(current) { _, _ -> actions.add("Stop"); terminal(Operation.OPERATION_STOP_TUNNEL) }; error("not a stopped proof") },
                    revoke = { actions.add("revoke") }, delete = { actions.add("Delete") })
            }
            assertTrue(actions.isEmpty())
        }
    }

    @Test fun `a Stop failure or revoke failure never falls through to later cleanup`() {
        val stopped = status(TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED)
        for (failed in listOf("Stop", "revoke")) {
            val actions = mutableListOf<String>()
            assertThrows(IllegalStateException::class.java) {
                runKnownStoppedFixtureCleanup(quiesce = {
                    actions.add("Stop"); if (failed == "Stop") error("unknown Stop terminal"); stopped
                }, revoke = { actions.add("revoke"); error("unknown revoke terminal") },
                    delete = { actions.add("Delete") })
            }
            assertEquals(if (failed == "Stop") listOf("Stop") else listOf("Stop", "revoke"), actions)
        }
    }

    @Test fun `confirmed cleanup preserves one stopped proof and original Stop revoke Delete order`() {
        val stopped = status(TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED)
        val actions = mutableListOf<String>()
        val result = runKnownStoppedFixtureCleanup(quiesce = { actions.add("Stop"); stopped },
            revoke = { assertEquals(stopped, it); actions.add("revoke") },
            delete = { assertEquals(stopped, it); actions.add("Delete") })
        assertEquals(stopped, result)
        assertEquals(listOf("Stop", "revoke", "Delete"), actions)
    }

    private fun started() = OwnedStoppedFixtureCustody(baseline, empty).also {
        it.start("owned", baseline, empty) { terminal(Operation.OPERATION_START_TUNNEL) }
        it.bindRunning(status(TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING), artifactOwner, artifactOwner)
    }

    private fun host(generation: Long = 11) = HostStateVersion.newBuilder()
        .setLineage("h1:${"a".repeat(32)}").setGeneration(generation).build()
    private fun cursor() = TunnelSessionCursor.newBuilder()
        .setRef(TunnelSessionRef.newBuilder().setOpaqueId("b".repeat(64)).setGeneration(1))
        .setRevision(1).setUpdatedUnixMs(1000).build()
    private fun terminal(operation: Operation) = HostCommandReceipt.newBuilder()
        .setRef(MutationRef.newBuilder().setOperation(operation).setLogicalId("owned-command"))
        .setState(MutationState.MUTATION_STATE_COMMITTED).setPhase(HostCommandPhase.HOST_COMMAND_PHASE_SETTLED)
        .setTunnelSession(cursor()).setHostStateVersion(host()).setTerminalUnixMs(1001).build()
    private fun status(state: TunnelLifecycleState, session: TunnelSessionCursor? = cursor()): TunnelStatusResponse {
        val quiet = state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED
        val lifecycle = TunnelLifecycleSnapshot.newBuilder()
            .setProfileId(if (session == null) "" else "owned").setState(state).setHostStateVersion(host())
            .setSession(TunnelSessionExpectation.newBuilder().apply { if (session == null) absent = true else setSession(session) })
        if (!quiet) lifecycle.setArtifactApply(TunnelArtifactApplySnapshot.newBuilder()
            .setState(TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_APPLIED)
            .setAppliedArtifact(TunnelArtifactIdentity.newBuilder().setConfigSha256("c".repeat(64))
                .setSourceStateVersion(StateVersion.newBuilder().setLineage("s1:${"d".repeat(32)}").setGeneration(1)).setSmartRouting(true)))
        return TunnelStatusResponse.newBuilder().setLifecycle(lifecycle)
            .setRuntime(TunnelRuntimeSnapshot.newBuilder().setHostRuntimeActive(!quiet).setNativeOwnerConfirmed(!quiet)
                .setIngressActive(!quiet).setControlEndpointActive(!quiet).setMonitor(RuntimeMonitorStatus.newBuilder()
                    .setRouteAuthoritySource(RouteAuthoritySource.newBuilder().setProfileId("owned")
                        .setOwnerEpoch("original-native").setArtifactSha256("c".repeat(64))))).build()
    }
    private val artifactOwner = AndroidTunnelArtifactOwner(AndroidTunnelSessionCursor(AndroidTunnelSessionRef("b".repeat(64), 1), 1, 1000),
        AndroidTunnelArtifactDescriptor(AndroidTunnelArtifactContentIdentity("c".repeat(64), 42),
            AndroidTunnelArtifactProvenance(AndroidCoreStateVersion("s1:${"d".repeat(32)}", 1), true)))
}
