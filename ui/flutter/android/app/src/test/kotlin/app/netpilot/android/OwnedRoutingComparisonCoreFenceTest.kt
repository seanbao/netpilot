package app.netpilot.android

import app.netpilot.contract.v1.*
import org.junit.Assert.*
import org.junit.Test

class OwnedRoutingComparisonCoreFenceTest {
    private fun version(n: Long, lineage: String = "core") = StateVersion.newBuilder().setLineage(lineage).setGeneration(n).build()
    private fun ref(id: String = "own", op: Operation = Operation.OPERATION_UPSERT_RUNTIME_POLICY) = MutationRef.newBuilder()
        .setLogicalId(id).setPayloadFingerprint("payload").setOperation(op).build()
    private fun receipt(r: MutationRef, n: Long = 2, state: MutationState = MutationState.MUTATION_STATE_COMMITTED) =
        MutationReceipt.newBuilder().setRef(r).setState(state).setTerminalUnixMs(1).setStateVersion(version(n)).build()
    @Test fun unchangedTelemetryMayAdvanceKnownReadButCannotStandInForMutationAcknowledgement() {
        val f = OwnedRoutingComparisonCoreFence(version(1));f.acceptUnchangedRead(version(3))
        f.requireAcknowledgedSnapshot(version(3));assertThrows(IllegalStateException::class.java) { f.requireAcknowledgedSnapshot(version(4)) }
    }
    @Test fun unknownMutationBlocksReadsCleanupAndSecondDispatch() {
        val f = OwnedRoutingComparisonCoreFence(version(1));f.begin(ref())
        assertThrows(IllegalStateException::class.java) { f.requireKnown() }
        assertThrows(IllegalStateException::class.java) { f.acceptUnchangedRead(version(99)) }
        assertThrows(IllegalStateException::class.java) { f.begin(ref("later")) }
    }
    @Test fun onlyTheOriginalFullReferenceResolvesTheUnknownMutation() {
        val f = OwnedRoutingComparisonCoreFence(version(1));val original = ref();f.begin(original)
        assertThrows(IllegalStateException::class.java) { f.committed(receipt(ref("foreign"))) }
        assertThrows(IllegalStateException::class.java) { f.requireKnown() }
        f.committed(receipt(original));f.requireAcknowledgedSnapshot(version(2))
    }
    @Test fun rejectedOrMissingTerminalCannotAuthorizeCleanup() {
        val f = OwnedRoutingComparisonCoreFence(version(1));val r = ref();f.begin(r)
        assertThrows(IllegalStateException::class.java) { f.committed(receipt(r, state = MutationState.MUTATION_STATE_REJECTED_TERMINAL)) }
        assertThrows(IllegalStateException::class.java) { f.committed(receipt(r).toBuilder().setTerminalUnixMs(0).build()) }
        assertThrows(IllegalStateException::class.java) { f.requireKnown() }
    }
    @Test fun changedLineageOrRegressedGenerationCannotBeAdopted() {
        val f = OwnedRoutingComparisonCoreFence(version(5))
        assertThrows(IllegalStateException::class.java) { f.acceptUnchangedRead(version(6,"foreign")) }
        assertThrows(IllegalStateException::class.java) { f.acceptUnchangedRead(version(4)) }
    }
    @Test fun unsignedGenerationCrossingTheSignedBoundaryDoesNotRegress() {
        val f = OwnedRoutingComparisonCoreFence(version(Long.MAX_VALUE));f.acceptUnchangedRead(version(Long.MIN_VALUE))
        f.requireAcknowledgedSnapshot(version(Long.MIN_VALUE))
        assertThrows(IllegalStateException::class.java) { f.acceptUnchangedRead(version(Long.MAX_VALUE)) }
    }
    @Test fun unreviewedOperationCannotEnterTheMutationChain() {
        val f = OwnedRoutingComparisonCoreFence(version(1))
        assertThrows(IllegalStateException::class.java) { f.begin(ref(op = Operation.OPERATION_ACTIVATE_PROFILE)) }
        f.requireKnown()
    }
    @Test fun duplicateTerminalIsNotANewAcknowledgedMutation() {
        val f = OwnedRoutingComparisonCoreFence(version(1));val r = ref();f.begin(r);f.committed(receipt(r))
        assertThrows(IllegalStateException::class.java) { f.committed(receipt(r)) }
    }

    @Test fun completeFourArmSequenceRetainsEveryOriginalReferenceAndNaturalSelection() {
        val core = OwnedRoutingComparisonCoreFence(version(1))
        val original = summary("original", 10, true)
        var fixture = summary("fixture", 20, true)
        val profiles = OwnedDailyUseProfiles("original", listOf(original))
        var generation = 1L
        fun mutation(op: Operation, id: String) {
            val r = fullRef(id, op);core.begin(r);generation++
            core.committed(receipt(r, generation));core.requireAcknowledgedSnapshot(version(generation))
        }
        mutation(Operation.OPERATION_SAVE_PROFILE, "save")
        profiles.register("fixture", original.contentSha256, "fixture", listOf(original.toBuilder().setActive(false).build(), fixture))
        val arms = listOf(false, true, true, false)
        val rounds = mutableListOf<OwnedRoutingComparisonHostFence>()
        arms.forEachIndexed { index, _ ->
            mutation(Operation.OPERATION_UPSERT_RUNTIME_POLICY, "policy-$index")
            fixture = fixture.toBuilder().setUpdatedUnixSeconds(21L+index).build()
            profiles.changed("fixture", original.contentSha256, "fixture", listOf(original.toBuilder().setActive(false).build(), fixture))
            val host = OwnedRoutingComparisonHostFence();rounds += host
            val start = fullRef("start-$index", Operation.OPERATION_START_TUNNEL)
            val stop = fullRef("stop-$index", Operation.OPERATION_STOP_TUNNEL)
            val cursor = hostCursor(index)
            host.beforeStart(start);host.started(hostReceipt(start,cursor));host.beforeStop(stop);host.stopped(hostReceipt(stop,cursor));host.requireClosed()
        }
        assertEquals(listOf(false, true, true, false), arms)
        assertEquals(fixture, profiles.beforeDelete("fixture", "fixture", listOf(original.toBuilder().setActive(false).build(), fixture)))
        mutation(Operation.OPERATION_DELETE_PROFILE, "delete")
        profiles.deleted("fixture", "original", listOf(original));profiles.complete("original", listOf(original))
        assertEquals(6, core.terminalReceipts.size);assertEquals(4, rounds.size)
        assertEquals(4, rounds.map { it.startTerminal?.tunnelSession }.distinct().size)
        assertTrue(rounds.all { it.startTerminal?.ref==it.originalStartRef && it.stopTerminal?.ref==it.originalStopRef })
        assertNull(core.unresolvedMutation)
    }

    @Test fun unknownStartKeepsItsOriginalReferenceAndCannotAuthorizeStopDeleteOrAnotherStart() {
        val h = OwnedRoutingComparisonHostFence();val r = fullRef("start", Operation.OPERATION_START_TUNNEL);h.beforeStart(r)
        assertEquals(r, h.originalStartRef);assertNull(h.startTerminal)
        assertThrows(IllegalStateException::class.java) { h.beforeStart(fullRef("later", Operation.OPERATION_START_TUNNEL)) }
        assertThrows(IllegalStateException::class.java) { h.beforeStop(fullRef("stop", Operation.OPERATION_STOP_TUNNEL)) }
        assertThrows(IllegalStateException::class.java) { h.requireClosed() }
    }

    @Test fun unknownStopCannotBorrowFreshStatusOrRetryCleanup() {
        val h = startedHost();val r = fullRef("stop", Operation.OPERATION_STOP_TUNNEL);h.beforeStop(r)
        assertEquals(r, h.originalStopRef);assertNull(h.stopTerminal)
        assertThrows(IllegalStateException::class.java) { h.beforeStop(fullRef("later", Operation.OPERATION_STOP_TUNNEL)) }
        assertThrows(IllegalStateException::class.java) { h.requireClosed() }
    }

    @Test fun originalLogicalIDWithDifferentFingerprintCannotAcknowledgeHostStart() {
        val h = OwnedRoutingComparisonHostFence();val r = fullRef("start", Operation.OPERATION_START_TUNNEL);h.beforeStart(r)
        val changed = r.toBuilder().setPayloadFingerprint("sha256:${"b".repeat(64)}").build()
        assertThrows(IllegalStateException::class.java) { h.started(hostReceipt(changed)) }
        assertEquals(r,h.originalStartRef);assertNull(h.startTerminal)
    }

    @Test fun StopTerminalMustRetainTheCompleteCursorAndHostLineage() {
        for (changed in listOf(hostCursor().toBuilder().setRevision(3).build(),hostCursor().toBuilder().setUpdatedUnixMs(151).build())) {
            val h = startedHost();val r = fullRef("stop", Operation.OPERATION_STOP_TUNNEL);h.beforeStop(r)
            assertThrows(IllegalStateException::class.java) { h.stopped(hostReceipt(r).toBuilder().setTunnelSession(changed).build()) }
            assertNull(h.stopTerminal)
        }
        val h = startedHost();val r = fullRef("stop", Operation.OPERATION_STOP_TUNNEL);h.beforeStop(r)
        assertThrows(IllegalStateException::class.java) { h.stopped(hostReceipt(r).toBuilder()
            .setHostStateVersion(HostStateVersion.newBuilder().setLineage("foreign").setGeneration(3)).build()) }
    }

    @Test fun unknownCoreOrForeignFullSummaryPreventsDeleteBeforeAnyCleanupMutation() {
        val core = OwnedRoutingComparisonCoreFence(version(1));core.begin(ref())
        var deletes = 0
        assertThrows(IllegalStateException::class.java) { runKnownStoppedFixtureCleanup(
            quiesce = { core.requireKnown();TunnelStatusResponse.getDefaultInstance() }, revoke = {}, delete = { deletes++ }) }
        assertEquals(0,deletes)
        val original = summary("original",10,true);val fixture = summary("fixture",20,true)
        val p = OwnedDailyUseProfiles("original",listOf(original))
        p.register("fixture",original.contentSha256,"fixture",listOf(original.toBuilder().setActive(false).build(),fixture))
        assertThrows(IllegalStateException::class.java) { p.beforeDelete("fixture","fixture",listOf(
            original.toBuilder().setUpdatedUnixSeconds(11).setActive(false).build(),fixture)) }
    }

    private fun fullRef(id: String, op: Operation) = MutationRef.newBuilder().setLogicalId(id)
        .setPayloadFingerprint("sha256:${"a".repeat(64)}").setOperation(op).setCreatedUnixMs(100).setExpiresUnixMs(1000).build()
    private fun hostCursor(round: Int = 0) = TunnelSessionCursor.newBuilder().setRef(TunnelSessionRef.newBuilder()
        .setOpaqueId((round+4).toString(16).repeat(64)).setGeneration(5L+2*round)).setRevision(2).setUpdatedUnixMs(150).build()
    private fun hostReceipt(r: MutationRef, cursor: TunnelSessionCursor = hostCursor()) = HostCommandReceipt.newBuilder().setRef(r)
        .setState(MutationState.MUTATION_STATE_COMMITTED).setPhase(HostCommandPhase.HOST_COMMAND_PHASE_SETTLED)
        .setHostStateVersion(HostStateVersion.newBuilder().setLineage("host").setGeneration(3))
        .setTunnelSession(cursor).setTerminalUnixMs(200).build()
    private fun startedHost() = OwnedRoutingComparisonHostFence().also {
        val r = fullRef("start",Operation.OPERATION_START_TUNNEL);it.beforeStart(r);it.started(hostReceipt(r))
    }
    private fun summary(id: String, updated: Long, active: Boolean) = ProfileSummary.newBuilder().setId(id)
        .setSourceName("$id.yaml").setContentSha256("sha256:${"c".repeat(64)}").setContentSizeBytes(7)
        .setImportedUnixSeconds(1).setUpdatedUnixSeconds(updated).setActive(active).build()
}
