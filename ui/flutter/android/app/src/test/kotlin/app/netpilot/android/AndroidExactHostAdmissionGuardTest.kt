package app.netpilot.android

import app.netpilot.contract.v1.*
import java.nio.charset.StandardCharsets
import java.security.MessageDigest
import org.junit.Assert.*
import org.junit.Test

/** Typed provider/composition tests. FakeStore models the existing native+Host SQL CAS;
 * these tests do not claim real SQLite locking or Android/native execution.
 */
class AndroidExactHostAdmissionGuardTest {
    @Test fun `exact original Stop reaches composed provider with the same native fence`() {
        val request = stopRequest()
        val live = exactNativeRuntimeTopology(OWNER)
        val store = Store(active(), live.fence.state)
        var observations = 0; var wakes = 0
        val guard = guard(request, live.fence.state) { observations++; live }
        val boundary = AndroidPlatformDurableOutboxProviderBoundary(AndroidPlatformStateRepository(store),
            AndroidPlatformOutboxScheduler { _, drained -> wakes++; drained() })
        val bundle = boundary.controlV1PlatformStateBundleWithExactAdmission(
            runtimeTunnelStatus = AndroidTunnelRuntimeSnapshot::unobserved,
            nativeRuntimeConfirmed = { false }, exactAdmissionGuard = guard, clock = { NOW })
        val result = bundle.mutations.execute(request)
        assertTrue(result.hasStopTunnel());assertEquals(1, store.commits);assertEquals(1, observations);assertEquals(1, wakes)
        assertSame(live.fence, store.lastCandidate?.nativeRuntimeTopologyFence)
        assertEquals(request.mutationRef.logicalId, store.authority.host.commands.values.single().ref.logicalID)
    }

    @Test fun `guarded restore Start retains explicit original parameters and no owner fence`() {
        val request = startRequest();val live = exactNoOwnerNativeRuntimeTopology()
        val store = Store(stopped(), live.fence.state)
        val result = operations(store, guard(request, live.fence.state) { live }).execute(request)
        assertTrue(result.hasStartTunnel());assertEquals(1, store.commits)
        assertSame(live.fence, store.lastCandidate?.nativeRuntimeTopologyFence)
        assertEquals(stopped().preferences, store.authority.preferences)
    }

    @Test fun `missing reviewed state or actual topology port cannot authorize dispatch`() {
        val request = stopRequest();val state = exactNativeRuntimeTopology(OWNER).fence.state
        assertThrows(AndroidExactHostAdmissionGuardException::class.java) {
            AndroidExactHostAdmissionGuard(request, PROFILE, null, AndroidPlatformNativeRuntimeTopologyObservationPort { error("must not read") })
        }
        assertThrows(AndroidExactHostAdmissionGuardException::class.java) {
            AndroidExactHostAdmissionGuard(request, PROFILE, state, null)
        }
    }

    @Test fun `unknown topology consumes this attempt and never samples a later owner`() {
        val request = stopRequest();val live = exactNativeRuntimeTopology(OWNER)
        var reads = 0;val store = Store(active(), live.fence.state)
        val guarded = guard(request, live.fence.state) { reads++; AndroidPlatformNativeRuntimeTopologyObservation.Unknown("test:unknown", "unknown owner") }
        val provider = operations(store, guarded)
        refused { provider.execute(request) };refused { provider.execute(request) }
        assertEquals(1, reads);assertEquals(0, store.commits);assertEquals(active(), store.authority)
    }

    @Test fun `later native revision or process epoch is not adopted before admission`() {
        val request = stopRequest();val live = exactNativeRuntimeTopology(OWNER)
        val changes = listOf(live.fence.state.copy(resourceRevision = 4, updatedUnixMs = NOW),
            live.fence.state.copy(processEpoch = AndroidPlatformNativeRuntimeProcessEpoch("pe1:${"c".repeat(64)}")))
        for (changed in changes) {
            val store = Store(active(), changed)
            val fresh = AndroidPlatformNativeRuntimeTopologyObservation.ExactOwner(OWNER,
                live.fence.copy(state = changed, observedUnixMs = NOW))
            refused { operations(store, guard(request, live.fence.state) { fresh }).execute(request) }
            assertEquals(0, store.commits);assertEquals(active(), store.authority)
        }
    }

    @Test fun `different original request or ref is rejected before native read`() {
        val request = stopRequest();val live = exactNativeRuntimeTopology(OWNER);var reads = 0
        val store = Store(active(), live.fence.state)
        val provider = operations(store, guard(request, live.fence.state) { reads++; live })
        refused { provider.execute(stopRequest(nonce = 2)) }
        assertEquals(0, reads);assertEquals(0, store.commits)
    }

    @Test fun `foreign Host artifact and profile cannot borrow the reviewed native owner`() {
        val request = stopRequest();val live = exactNativeRuntimeTopology(OWNER)
        val other = owner("{\"mode\":\"global\"}")
        for ((authority, profile) in listOf(active(other, "{\"mode\":\"global\"}") to PROFILE, active() to "foreign-profile")) {
            val store = Store(authority, live.fence.state)
            val guarded = AndroidExactHostAdmissionGuard(request, profile, live.fence.state,
                AndroidPlatformNativeRuntimeTopologyObservationPort { live })
            refused { operations(store, guarded).execute(request) }
            assertEquals(0, store.commits);assertEquals(authority, store.authority)
        }
    }

    @Test fun `native change after observation but before Store CAS writes no Host command`() {
        val request = stopRequest();val live = exactNativeRuntimeTopology(OWNER);val store = Store(active(), live.fence.state)
        var wakes = 0
        store.beforeCommit = { store.native = live.fence.state.copy(resourceRevision = 4, updatedUnixMs = NOW) }
        val provider = operations(store, guard(request, live.fence.state) { live }) { wakes++ }
        refused { provider.execute(request) }
        assertSame(live.fence, store.lastCandidate?.nativeRuntimeTopologyFence)
        assertEquals(0, store.commits);assertEquals(0, wakes);assertTrue(store.authority.host.commands.isEmpty())
        assertEquals(active().hostStateVersion, store.authority.hostStateVersion)
    }

    @Test fun `same-ref CAS winner is not adopted or rewoken by the guarded attempt`() {
        val request = stopRequest();val live = exactNativeRuntimeTopology(OWNER)
        val winner = Store(active(), live.fence.state);operations(winner).execute(request)
        val store = Store(active(), live.fence.state);var wakes = 0
        store.casWinner = winner.authority
        refused { operations(store, guard(request, live.fence.state) { live }) { wakes++ }.execute(request) }
        assertEquals(0, store.commits);assertEquals(0, wakes);assertEquals(winner.authority, store.authority)
    }

    @Test fun `guarded replay cannot dispatch but legacy replay remains unchanged`() {
        val request = stopRequest();val live = exactNativeRuntimeTopology(OWNER);val store = Store(active(), live.fence.state)
        var wakes = 0;val normal = operations(store, null) { wakes++ }
        normal.execute(request);normal.execute(request);val normalWakes = wakes
        refused { operations(store, guard(request, live.fence.state) { live }) { wakes++ }.execute(request) }
        assertEquals(1, store.commits);assertEquals(normalWakes, wakes)
        assertTrue(normalWakes >= 1)
    }

    @Test fun `known storage failure does not make this guarded attempt retryable`() {
        val request = stopRequest();val live = exactNativeRuntimeTopology(OWNER);val store = Store(active(), live.fence.state)
        store.storageFailure = AndroidPlatformStateStoreException("fixture write unavailable")
        val provider = operations(store, guard(request, live.fence.state) { live })
        val failure = assertThrows(AndroidControlV1OperationException::class.java) { provider.execute(request) }
        assertFalse(failure.retryable);assertEquals(0, store.commits)
        refused { provider.execute(request) }
    }

    @Test fun `committed reply loss remains query only without reload or postcommit wake`() {
        val request=stopRequest();val live=exactNativeRuntimeTopology(OWNER);val store=Store(active(),live.fence.state)
        store.loseReplyAfterCommit=true;var wakes=0
        val provider=operations(store,guard(request,live.fence.state) { live }) { wakes++ }
        val failure=assertThrows(AndroidControlV1OperationException::class.java) { provider.execute(request) }
        assertFalse(failure.retryable);assertTrue(failure.message.orEmpty().contains("uncertain"))
        assertEquals(1,store.commits);assertEquals(1,store.loads);assertEquals(0,wakes)
        assertTrue(store.authority.host.commands.containsKey(request.mutationRef.logicalId))
        refused { provider.execute(request) }
        assertEquals(1,store.commits);assertEquals(1,store.loads);assertEquals(0,wakes)
    }

    @Test fun `guarded Start rejects missing policy while legacy Start still works`() {
        val live = exactNoOwnerNativeRuntimeTopology()
        val legacy = startRequest(policy = "")
        assertThrows(AndroidExactHostAdmissionGuardException::class.java) { guard(legacy, live.fence.state) { live } }
        val store = Store(stopped(), live.fence.state);operations(store).execute(legacy);assertEquals(1, store.commits)
    }

    @Test fun `original canonical Smart is not replaced by a retired Host preference`() {
        for ((legacy, smart) in listOf(false to true, true to false)) {
            val live = exactNoOwnerNativeRuntimeTopology();val initial = stopped()
            val before = initial.copy(preferences = checkNotNull(initial.preferences).copy(smartRouting = legacy))
            val original = startRequest(smart = smart);val store = Store(before, live.fence.state)
            val result = operations(store, guard(original, live.fence.state) { live }).execute(original)
            assertTrue(result.hasStartTunnel());assertEquals(1, store.commits)
            assertEquals(before.preferences, store.authority.preferences)
            assertTrue(store.authority.host.commands.values.single().canonicalPayload.contains("\"smart_routing\":$smart"))
            assertTrue(AndroidExactHostAdmissionReverseGate.accepts(before, store.authority, live.fence))
        }
    }

    @Test fun `guarded Start refuses a later live native owner`() {
        val request = startRequest();val reviewed = exactNoOwnerNativeRuntimeTopology();val live = exactNativeRuntimeTopology(OWNER)
        val store = Store(stopped(), live.fence.state)
        refused { operations(store, guard(request, reviewed.fence.state) { live }).execute(request) }
        assertEquals(0, store.commits)
    }

    @Test fun `production reverse gate accepts only exact new Start and active Stop with matching native role`() {
        val live = exactNativeRuntimeTopology(OWNER);val before = active();val stopStore = Store(before,live.fence.state)
        operations(stopStore,guard(stopRequest(),live.fence.state) { live }).execute(stopRequest())
        assertTrue(AndroidPlatformStateAuthorityTopologyFenceReverseGate.accepts(before,stopStore.authority,live.fence))
        assertFalse(AndroidPlatformStateAuthorityTopologyFenceReverseGate.accepts(before,stopStore.authority,exactNoOwnerNativeRuntimeTopology().fence))
        val absent = exactNoOwnerNativeRuntimeTopology();val idle = stopped();val startStore = Store(idle,absent.fence.state)
        operations(startStore,guard(startRequest(),absent.fence.state) { absent }).execute(startRequest())
        assertTrue(AndroidPlatformStateAuthorityTopologyFenceReverseGate.accepts(idle,startStore.authority,absent.fence))
        assertFalse(AndroidPlatformStateAuthorityTopologyFenceReverseGate.accepts(idle,startStore.authority,live.fence))
    }

    @Test fun `production reverse gate refuses unrelated preference write and forged timing`() {
        val before = active();val live = exactNativeRuntimeTopology(OWNER);val store = Store(before,live.fence.state)
        operations(store,guard(stopRequest(),live.fence.state) { live }).execute(stopRequest())
        val altered = store.authority.copy(preferences=checkNotNull(store.authority.preferences).copy(languageTag="en-US"))
        assertFalse(AndroidPlatformStateAuthorityTopologyFenceReverseGate.accepts(before,altered,live.fence))
        assertFalse(AndroidPlatformStateAuthorityTopologyFenceReverseGate.accepts(before,store.authority,live.fence.copy(observedUnixMs=NOW+1)))
    }

    @Test fun `production reverse gate cannot lend a fence to unrelated Authority update`() {
        val before = active();val live = exactNativeRuntimeTopology(OWNER)
        assertFalse(AndroidPlatformStateAuthorityTopologyFenceReverseGate.accepts(before,before,live.fence))
        assertTrue(AndroidPlatformStateAuthorityTopologyFenceReverseGate.accepts(before,before,null))
        assertFalse(AndroidExactHostAdmissionReverseGate.accepts(before,before,live.fence))
    }

    @Test fun `fresh restore Start consumes original activation predecessor without replacing its intent`() {
        val previous = exactNoOwnerNativeRuntimeTopology().fence.state
        val activation = freshActivation(previous)
        val live = AndroidPlatformNativeRuntimeTopologyObservation.ExactNoOwner(
            AndroidPlatformNativeRuntimeStableStateFence(activation.state, NOW, "test:fresh-topology"))
        val original = startRequest();val store = Store(stopped(), activation.state)
        val exact = AndroidExactHostAdmissionGuard(original, PROFILE, previous,
            AndroidPlatformNativeRuntimeTopologyObservationPort { live }, freshProcessActivation = activation)
        val result = operations(store, exact).execute(original)
        assertTrue(result.hasStartTunnel());assertEquals(1, store.commits)
        assertSame(live.fence, store.lastCandidate?.nativeRuntimeTopologyFence)
        assertEquals(original.mutationRef.logicalId, store.authority.host.commands.values.single().ref.logicalID)
    }

    @Test fun `fresh admission rejects missing replayed lost-receipt or foreign activation provenance`() {
        val previous = exactNoOwnerNativeRuntimeTopology().fence.state;val good = freshActivation(previous)
        val changedPredecessor = previous.copy(resourceRevision = previous.resourceRevision + 2)
        for (activation in listOf(good.copy(previousState = null), good.copy(changed = false),
            good.copy(runtimeLostReceipts = 1), good.copy(previousState = changedPredecessor),
            good.copy(state = good.state.copy(resourceRevision = good.state.resourceRevision + 2)))) {
            assertThrows(AndroidExactHostAdmissionGuardException::class.java) {
                AndroidExactHostAdmissionGuard(startRequest(), PROFILE, previous,
                    AndroidPlatformNativeRuntimeTopologyObservationPort { error("must not observe") }, activation)
            }
        }
    }

    @Test fun `fresh process provenance never authorizes Stop or replaces an original live owner`() {
        val previous = exactNativeRuntimeTopology(OWNER).fence.state
        val activation = freshActivation(previous.copy(observedOwner = null))
        assertThrows(AndroidExactHostAdmissionGuardException::class.java) {
            AndroidExactHostAdmissionGuard(stopRequest(), PROFILE, previous,
                AndroidPlatformNativeRuntimeTopologyObservationPort { error("must not observe") }, activation)
        }
        assertThrows(AndroidExactHostAdmissionGuardException::class.java) {
            AndroidExactHostAdmissionGuard(startRequest(), PROFILE, previous,
                AndroidPlatformNativeRuntimeTopologyObservationPort { error("must not observe") }, activation)
        }
    }

    @Test fun `native movement after fresh activation is never adopted for restore`() {
        val previous = exactNoOwnerNativeRuntimeTopology().fence.state;val activation = freshActivation(previous)
        val later = activation.state.copy(resourceRevision = activation.state.resourceRevision + 2)
        val live = AndroidPlatformNativeRuntimeTopologyObservation.ExactNoOwner(
            AndroidPlatformNativeRuntimeStableStateFence(later, NOW, "test:later-topology"))
        val original = startRequest();val store = Store(stopped(), later)
        val exact = AndroidExactHostAdmissionGuard(original, PROFILE, previous,
            AndroidPlatformNativeRuntimeTopologyObservationPort { live }, activation)
        refused { operations(store, exact).execute(original) };assertEquals(0, store.commits)
    }

    @Test fun `fresh process fence still participates in original Host and native SQL CAS`() {
        val previous = exactNoOwnerNativeRuntimeTopology().fence.state;val activation = freshActivation(previous)
        val live = AndroidPlatformNativeRuntimeTopologyObservation.ExactNoOwner(
            AndroidPlatformNativeRuntimeStableStateFence(activation.state, NOW, "test:cas-topology"))
        val store = Store(stopped(), activation.state)
        store.beforeCommit = { store.native = activation.state.copy(resourceRevision = activation.state.resourceRevision + 2) }
        var wakes = 0
        val exact = AndroidExactHostAdmissionGuard(startRequest(), PROFILE, previous,
            AndroidPlatformNativeRuntimeTopologyObservationPort { live }, activation)
        refused { operations(store, exact) { wakes++ }.execute(startRequest()) }
        assertEquals(0, store.commits);assertEquals(0, wakes)
    }

    private fun freshActivation(previous: AndroidPlatformNativeRuntimeDurableState): AndroidPlatformNativeRuntimeActivation {
        val next = previous.copy(processEpoch = AndroidPlatformNativeRuntimeProcessEpoch("pe1:${"f".repeat(64)}"),
            processStartedUnixMs = NOW, updatedUnixMs = NOW, serviceGeneration = null,
            lifecycle = AndroidPlatformNativeRuntimeDurableLifecycle.Detached, resourceRevision = previous.resourceRevision + 2,
            activeReceiptKey = null, observedOwner = null, externalWitnessID = "test:fresh-activation", detail = null)
        return AndroidPlatformNativeRuntimeActivation(next, 0, true, previousState = previous)
    }

    private fun refused(action: () -> Unit) {
        val failure = assertThrows(AndroidControlV1OperationException::class.java) { action() }
        assertEquals(ErrorCode.ERROR_CODE_FAILED_PRECONDITION, failure.code);assertFalse(failure.retryable)
    }
    private fun guard(request: RequestEnvelope, native: AndroidPlatformNativeRuntimeDurableState,
        observe: () -> AndroidPlatformNativeRuntimeTopologyObservation) = AndroidExactHostAdmissionGuard(request, PROFILE, native,
            AndroidPlatformNativeRuntimeTopologyObservationPort { observe() })
    private fun operations(store: Store, guarded: AndroidExactHostAdmissionGuard? = null,
        woke: () -> Unit = {}) = AndroidRepositoryControlV1PlatformHostMutationOperations(
            AndroidPlatformStateRepository(store), AndroidPlatformOutboxScheduler { _, drained -> woke();drained() },
            clock = { NOW }, exactAdmissionGuard = guarded)
    private fun stopRequest(nonce: Int = 1) = envelope(ExecuteRequest.newBuilder().setStopTunnel(StopTunnelRequest.newBuilder()
        .setExpectedHostStateVersion(protoVersion()).setExpectedTunnel(protoCursor(CURSOR)).setReason(TunnelStopReason.TUNNEL_STOP_REASON_USER)).build(), nonce)
    private fun startRequest(policy: String = "sha256:${"d".repeat(64)}", smart: Boolean = false) = envelope(ExecuteRequest.newBuilder()
        .setStartTunnel(StartTunnelRequest.newBuilder().setExpectedHostStateVersion(protoVersion()).setExpectedTunnel(
            TunnelSessionExpectation.newBuilder().setSession(protoCursor(STOPPED))).setProfileId(PROFILE).setSmartRouting(smart)
            .setExpectedRoutingPolicySha256(policy)).build(), 3)
    private fun envelope(execute: ExecuteRequest, nonce: Int): RequestEnvelope {
        val canonical = AndroidControlV1HostCommandCanonicalizer.canonicalize(execute)
        return RequestEnvelope.newBuilder().setRequestId("guarded-$nonce").setExecute(execute).setMutationRef(MutationRef.newBuilder()
            .setLogicalId("m1:${NOW-1_000}:${NOW+60_000}:${nonce.toString(16).padStart(32,'0')}")
            .setCreatedUnixMs(NOW-1_000).setExpiresUnixMs(NOW+60_000).setPayloadFingerprint(canonical.fingerprint)
            .setOperation(if (execute.hasStartTunnel()) Operation.OPERATION_START_TUNNEL else Operation.OPERATION_STOP_TUNNEL)).build()
    }
    private fun protoVersion() = HostStateVersion.newBuilder().setLineage(LINEAGE).setGeneration(1).build()
    private fun protoCursor(c: AndroidTunnelSessionCursor) = TunnelSessionCursor.newBuilder().setRef(TunnelSessionRef.newBuilder()
        .setOpaqueId(c.ref.token).setGeneration(c.ref.generation)).setRevision(c.revision).setUpdatedUnixMs(c.updatedUnixMs).build()
    private fun owner(config: String = CONFIG): AndroidTunnelArtifactOwner {
        val bytes = config.toByteArray(StandardCharsets.UTF_8)
        val descriptor = AndroidTunnelArtifactDescriptor(AndroidTunnelArtifactContentIdentity(
            MessageDigest.getInstance("SHA-256").digest(bytes).joinToString("") { "%02x".format(it.toInt() and 255) }, bytes.size.toLong()),
            AndroidTunnelArtifactProvenance(CORE, false))
        return AndroidTunnelArtifactOwner(CURSOR, descriptor)
    }
    private fun active(own: AndroidTunnelArtifactOwner = OWNER, config: String = CONFIG) = AndroidPlatformStateAuthority(
        host = AndroidHostDurableAggregate(AndroidHostStateVersion(LINEAGE,1), emptyMap(), emptyMap(),
            AndroidHostLifecycleOwnershipSnapshot(null,null), AndroidTunnelArtifactLifecycle.restoreStable(own),
            AndroidTunnelSessionPhase.Active, NOW-100_000),
        tunnelSession = AndroidTunnelSession(phase=AndroidTunnelSessionPhase.Active,ref=CURSOR.ref,revision=CURSOR.revision,
            config=config,configHash=own.artifact.sha256,profileID=PROFILE,smartRouting=false,clashPort=7890,
            updatedAt=CURSOR.updatedUnixMs,runtimeApply=AndroidRuntimeApplyOutcome.applied(CORE),configCoreStateVersion=CORE),
        corruptTunnelSnapshot=null,preferences=AndroidPlatformPreferences("zh-CN",false,3),permissionRequests=emptyList(),dedupeFloorUnixMs=NOW-100_000)
    private fun stopped() = AndroidPlatformStateAuthorityPolicy.fromBootstrapEnvelope(AndroidPlatformStateEnvelope(
        hostStateVersion=AndroidHostStateVersion(LINEAGE,1),tunnelSession=AndroidTunnelSession(phase=AndroidTunnelSessionPhase.Stopped,
            ref=STOPPED.ref,revision=STOPPED.revision,config=null,configHash=null,profileID=null,smartRouting=null,clashPort=null,
            updatedAt=STOPPED.updatedUnixMs,runtimeApply=AndroidRuntimeApplyOutcome.notRequired(),configCoreStateVersion=null),
        preferences=AndroidPlatformPreferences("zh-CN",false,3),permissionRequests=emptyList(),hostCommands=emptyMap(),dedupeFloorUnixMs=NOW-100_000))

    private class Store(initial: AndroidPlatformStateAuthority, var native: AndroidPlatformNativeRuntimeDurableState) : AndroidPlatformStateStore {
        var authority = initial;var commits = 0;var loads=0;var loseReplyAfterCommit=false
        var lastCandidate: AndroidPlatformStateAuthorityCommit? = null
        var beforeCommit: (() -> Unit)? = null;var casWinner: AndroidPlatformStateAuthority? = null
        var storageFailure: AndroidPlatformStateStoreException? = null
        override fun load(): AndroidPlatformStateAuthority { loads++;return authority }
        override fun installIfAbsent(initial: AndroidPlatformStateAuthorityInstall) = AndroidPlatformStateInstallResult.AlreadyInstalled(authority)
        override fun commit(candidate: AndroidPlatformStateAuthorityCommit): AndroidPlatformStateCommitResult {
            lastCandidate=candidate;storageFailure?.let { throw it };beforeCommit?.also { beforeCommit=null;it() }
            casWinner?.let { authority=it;casWinner=null;return AndroidPlatformStateCommitResult.Conflict(it.host.version) }
            if (candidate.expectedHostStateVersion!=authority.host.version ||
                candidate.expectedArtifactFence!=AndroidTunnelArtifactLifecycle.ownerFence(authority.host.artifactLifecycle) ||
                candidate.nativeRuntimeTopologyFence?.matches(native)==false ||
                !AndroidPlatformStateAuthorityTopologyFenceReverseGate.accepts(authority,candidate.authority,candidate.nativeRuntimeTopologyFence)
            ) return AndroidPlatformStateCommitResult.Conflict(authority.host.version)
            authority=candidate.authority;commits++
            if (loseReplyAfterCommit) throw AndroidPlatformStateStoreWriteUncertainException("actual commit reply lost",IllegalStateException("fixture transport"))
            return AndroidPlatformStateCommitResult.Committed(authority.host.version)
        }
        override fun readArtifact(identity: AndroidTunnelArtifactContentIdentity): ByteArray? = null
        override fun commitPermissionResult(expectedHostStateVersion: AndroidHostStateVersion,requestCode: Int,
            expectedSessionRef: AndroidTunnelSessionRef,expectedRequestedUnixMs: Long,granted: Boolean) =
            AndroidPlatformPermissionResultCommitResult.Conflict(authority.host.version)
        override fun close() = Unit
    }
    private companion object {
        const val NOW=1_800_000_000_000L;const val LINEAGE="h1:11111111111111111111111111111111";const val PROFILE="profile-original"
        const val CONFIG="{\"mode\":\"rule\"}"
        val CORE=AndroidCoreStateVersion("s1:${"2".repeat(32)}",7)
        val CURSOR=AndroidTunnelSessionCursor(AndroidTunnelSessionRef("4".repeat(64),5),2,NOW-10_000)
        val STOPPED=AndroidTunnelSessionCursor(AndroidTunnelSessionRef("3".repeat(64),4),1,NOW-20_000)
        val OWNER=run {
            val bytes=CONFIG.toByteArray(StandardCharsets.UTF_8)
            AndroidTunnelArtifactOwner(CURSOR,AndroidTunnelArtifactDescriptor(AndroidTunnelArtifactContentIdentity(
                MessageDigest.getInstance("SHA-256").digest(bytes).joinToString("") { "%02x".format(it.toInt() and 255) },bytes.size.toLong()),
                AndroidTunnelArtifactProvenance(CORE,false)))
        }
    }
}
