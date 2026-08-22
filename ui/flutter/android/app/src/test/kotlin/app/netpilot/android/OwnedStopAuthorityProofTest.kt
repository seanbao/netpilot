package app.netpilot.android

import app.netpilot.contract.v1.*
import java.security.MessageDigest
import org.junit.Assert.*
import org.junit.Test

/** The positive stopped cursor is produced by actual Stop policy transactions, not hand-written. */
class OwnedStopAuthorityProofTest {
    @Test fun `real reserve claim complete and production query bind the new stopped successor`() {
        val s = scenario()
        val actual = OwnedStopAuthorityProof.confirm(s.before, owner, s.terminal, s.after)
        assertNotEquals(s.before.lifecycle.session.session.ref, actual.ref)
        assertEquals(activeCursor.ref.generation + 1, actual.ref.generation)
        assertEquals(1L, actual.revision)
        assertEquals(proto(checkNotNull(s.after.tunnelSession).let { AndroidTunnelSessionCursor(it.ref, it.revision, it.updatedAt) }), actual)
        assertEquals(proto(activeCursor), s.terminal.tunnelSession) // The receipt keeps its original target.
        assertNotEquals(s.terminal.tunnelSession, actual)
    }

    @Test fun `same ref later revision and changed applied artifact cannot authorize any cleanup`() {
        val s = scenario()
        val changedCursor = s.before.toBuilder().setLifecycle(s.before.lifecycle.toBuilder()
            .setSession(TunnelSessionExpectation.newBuilder().setSession(s.before.lifecycle.session.session.toBuilder()
                .setRevision(activeCursor.revision + 1)))).build()
        val changedArtifact = s.before.toBuilder().setLifecycle(s.before.lifecycle.toBuilder()
            .setArtifactApply(s.before.lifecycle.artifactApply.toBuilder().setAppliedArtifact(
                s.before.lifecycle.artifactApply.appliedArtifact.toBuilder().setConfigSha256("f".repeat(64))))).build()
        for (before in listOf(changedCursor, changedArtifact)) {
            val actions = mutableListOf<String>()
            assertThrows(IllegalStateException::class.java) {
                OwnedStopAuthorityProof.confirm(before, owner, s.terminal, s.after)
                actions.add("revoke"); actions.add("Delete")
            }
            assertTrue(actions.isEmpty())
        }
    }

    @Test fun `unknown Stop terminal or an unrelated valid Stop cannot supply the original successor`() {
        val first = scenario('1')
        val other = scenario('2')
        val unknown = first.terminal.toBuilder().setState(MutationState.MUTATION_STATE_UNKNOWN).build()
        for ((receipt, authority) in listOf(unknown to first.after, first.terminal to other.after)) {
            val actions = mutableListOf<String>()
            assertThrows(IllegalStateException::class.java) {
                OwnedStopAuthorityProof.confirm(first.before, owner, receipt, authority)
                actions.add("revoke"); actions.add("Delete")
            }
            assertTrue(actions.isEmpty())
        }
    }

    @Test fun `an owner-free projection without the original command and effect is not Stop proof`() {
        val s = scenario()
        val absentHistory = AndroidPlatformStateAuthorityPolicy.fromBootstrapEnvelope(AndroidPlatformStateEnvelope(
            hostStateVersion = s.after.host.version, tunnelSession = s.after.tunnelSession,
            preferences = s.after.preferences, permissionRequests = emptyList(), hostCommands = emptyMap(),
            dedupeFloorUnixMs = now))
        assertThrows(IllegalStateException::class.java) {
            OwnedStopAuthorityProof.confirm(s.before, owner, s.terminal, absentHistory)
        }
    }

    private data class Scenario(val before: TunnelStatusResponse, val terminal: HostCommandReceipt, val after: AndroidPlatformStateAuthority)

    private fun scenario(nonce: Char = '1'): Scenario {
        val before = runningStatus()
        val canonical = AndroidControlV1HostCommandCanonicalizer.canonicalize(ownedTunnelStopRequest("profile-stop", before))
        val ref = AndroidHostCommandRef("m1:${now - 1000}:${now + 60000}:${nonce.toString().repeat(32)}",
            AndroidHostCommandOperation.StopTunnel, canonical.fingerprint, now - 1000, now + 60000)
        val command = AndroidHostCommandRecord(ref, canonical.canonicalJSON, AndroidHostCommandPhase.Preparing,
            AndroidHostCommandState.Running, ref.createdUnixMs, ref.createdUnixMs, null, targetSession = activeCursor)
        val successor = AndroidPlatformHostCommandIdentityPolicy.stoppedSuccessorCursor(ref, activeCursor, now)
        val effectID = AndroidPlatformHostCommandIdentityPolicy.effectID(ref, 1)
        val reserved = (AndroidPlatformStopAuthorityTransitionPolicy.reserveActiveStop(activeAuthority(), command,
            effectID, successor, now) as AndroidPlatformStateAuthorityTransition.Commit).transaction.authority
        val commandFence = checkNotNull(reserved.host.commands[ref.logicalID])
        val claimed = AndroidHostDurableAggregatePolicy.claimEffect(reserved.host, effectID,
            leaseOwner = "stop-test-worker", leaseUntilUnixMs = now + 1001, nowUnixMs = now + 1)
        val claimedAuthority = reserved.copy(host = claimed.next)
        val proof = AndroidHostCommandEffectProof("p1:${nonce.toString().repeat(32)}", checkNotNull(claimed.claim),
            AndroidHostCommandEffectProofOutcome.Succeeded, observedUnixMs = now + 2,
            cleanupTarget = activeCursor, externalWitnessID = "native:stop-cleanup")
        val completed = (AndroidPlatformStopAuthorityTransitionPolicy.completeNativeStopSuccess(claimedAuthority,
            proof, commandFence, now + 3) as AndroidPlatformStateAuthorityTransition.Commit).transaction.authority
        val repository = AndroidPlatformStateRepository(ReadOnlyStore(completed))
        val mappedRef = AndroidControlV1HostCommandProtoMapper.receipt(checkNotNull(completed.host.commands[ref.logicalID]),
            completed.host.version, now + 4, replayed = false).ref
        val terminal = AndroidRepositoryControlV1HostCommandQueries(repository) { now + 4 }
            .query(QueryHostCommandRequest.newBuilder().setRef(mappedRef).build()).command
        assertEquals(MutationState.MUTATION_STATE_COMMITTED, terminal.state)
        return Scenario(before, terminal, completed)
    }

    private class ReadOnlyStore(private val value: AndroidPlatformStateAuthority) : AndroidPlatformStateStore {
        override fun load() = value
        override fun installIfAbsent(initial: AndroidPlatformStateAuthorityInstall): AndroidPlatformStateInstallResult = error("unexpected install")
        override fun commit(candidate: AndroidPlatformStateAuthorityCommit): AndroidPlatformStateCommitResult = error("unexpected commit")
        override fun readArtifact(identity: AndroidTunnelArtifactContentIdentity): ByteArray? = error("unexpected artifact read")
        override fun commitPermissionResult(expectedHostStateVersion: AndroidHostStateVersion, requestCode: Int,
            expectedSessionRef: AndroidTunnelSessionRef, expectedRequestedUnixMs: Long, granted: Boolean): AndroidPlatformPermissionResultCommitResult = error("unexpected permission mutation")
        override fun close() = Unit
    }

    private fun runningStatus() = TunnelStatusResponse.newBuilder().setLifecycle(TunnelLifecycleSnapshot.newBuilder()
        .setProfileId("profile-stop").setState(TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING)
        .setHostStateVersion(HostStateVersion.newBuilder().setLineage(hostLineage).setGeneration(1))
        .setSession(TunnelSessionExpectation.newBuilder().setSession(proto(activeCursor)))
        .setArtifactApply(TunnelArtifactApplySnapshot.newBuilder().setState(TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_APPLIED)
            .setAppliedArtifact(TunnelArtifactIdentity.newBuilder().setConfigSha256(descriptor.sha256)
                .setSourceStateVersion(StateVersion.newBuilder().setLineage(core.lineage).setGeneration(core.generation)).setSmartRouting(false))))
        .setRuntime(TunnelRuntimeSnapshot.newBuilder().setHostRuntimeActive(true).setIngressActive(true).setControlEndpointActive(true)).build()

    private fun activeAuthority() = AndroidPlatformStateAuthority(
        host = AndroidHostDurableAggregate(AndroidHostStateVersion(hostLineage, 1), emptyMap(), emptyMap(),
            AndroidHostLifecycleOwnershipSnapshot(null, null), AndroidTunnelArtifactLifecycle.restoreStable(owner), AndroidTunnelSessionPhase.Active),
        tunnelSession = AndroidTunnelSession(AndroidTunnelSessionPhase.Active, activeCursor.ref, activeCursor.revision,
            config, descriptor.sha256, "profile-stop", false, 7890, activeCursor.updatedUnixMs,
            AndroidRuntimeApplyOutcome.applied(core), core), corruptTunnelSnapshot = null,
        preferences = AndroidPlatformPreferences("zh-CN", false, 3), permissionRequests = emptyList(), dedupeFloorUnixMs = 0)

    private fun proto(cursor: AndroidTunnelSessionCursor) = TunnelSessionCursor.newBuilder()
        .setRef(TunnelSessionRef.newBuilder().setOpaqueId(cursor.ref.token).setGeneration(cursor.ref.generation))
        .setRevision(cursor.revision).setUpdatedUnixMs(cursor.updatedUnixMs).build()

    private val now = 3_000_000L
    private val hostLineage = "h1:${"a".repeat(32)}"
    private val core = AndroidCoreStateVersion("s1:${"d".repeat(32)}", 5)
    private val config = "{\"mode\":\"rule\"}"
    private val activeCursor = AndroidTunnelSessionCursor(AndroidTunnelSessionRef("1".repeat(64), 7), 3, now - 100)
    private val descriptor = AndroidTunnelArtifactDescriptor(AndroidTunnelArtifactContentIdentity(
        MessageDigest.getInstance("SHA-256").digest(config.toByteArray()).joinToString("") { "%02x".format(it.toInt() and 255) },
        config.toByteArray().size.toLong()), AndroidTunnelArtifactProvenance(core, false))
    private val owner = AndroidTunnelArtifactOwner(activeCursor, descriptor)
}
