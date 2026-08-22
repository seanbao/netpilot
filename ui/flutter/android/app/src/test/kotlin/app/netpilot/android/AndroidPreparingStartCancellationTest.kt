package app.netpilot.android

import app.netpilot.contract.v1.*
import java.nio.charset.StandardCharsets
import java.security.MessageDigest
import org.junit.Assert.*
import org.junit.Test

/** Exact observed 8198 identities, exercised through typed production Stop and Store reverse CAS.
 * JVM fakes prove policy/call ordering; they do not claim Android, SQLite-lock or device success. */
class AndroidPreparingStartCancellationTest {
    @Test fun `actual stopped 314 and claimed pure prepare cancel atomically without native work`() {
        val before = actualPreparing()
        val reviewed = requireNotNull(AndroidPreparingStartCancellation.capture(before))
        assertEquals(ORIGINAL_ID, reviewed.command.ref.logicalID)
        assertEquals("sha256:c962a0f33eb347c76dd880bf7c201a8fe597687fcf9a7b9aae35045b193fdad6", reviewed.command.ref.payloadFingerprint)
        assertEquals("e1:832a3bda163b26270cb26d9dc2d875bd", reviewed.effect.effectID)
        assertEquals(1L, reviewed.effect.attempt)
        val native = exactNoOwnerNativeRuntimeTopology()
        val store = Store(before, native.fence.state)
        var wakes = 0
        val request = stop(before)
        val guard = exactGuard(request, reviewed, native)
        val result = operations(AndroidPlatformStateRepository(store), native, guard) { wakes++ }.execute(request)
        assertTrue(result.hasStopTunnel()); assertEquals(1, store.commits); assertEquals(0, wakes)
        val after = store.authority
        assertEquals(AndroidHostCommandState.RejectedTerminal, after.host.commands[ORIGINAL_ID]?.state)
        assertEquals(AndroidHostCommandErrorCode.Cancelled, after.host.commands[ORIGINAL_ID]?.error?.code)
        assertEquals(AndroidHostCommandEffectState.Cancelled, after.host.effectHistories[ORIGINAL_ID]?.single()?.state)
        assertEquals(AndroidHostCommandState.Committed, after.host.commands[request.mutationRef.logicalId]?.state)
        assertTrue(after.host.effectHistories[request.mutationRef.logicalId].orEmpty().isEmpty())
        assertNull(after.host.lifecycleOwnership.executionOwner); assertNull(after.host.lifecycleOwnership.reservedStop)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stopped, after.host.artifactLifecycle.phase)
        assertEquals(315L, after.tunnelSession?.ref?.generation)
        assertEquals(native.fence, store.lastCandidate?.nativeRuntimeTopologyFence)
        assertFalse(AndroidPlatformStateAuthorityTopologyFenceReverseGate.accepts(before, after, null))
        assertTrue(AndroidPlatformStateAuthorityTopologyFenceReverseGate.accepts(before, after, native.fence))
        assertFalse(AndroidPlatformStateAuthorityTopologyFenceReverseGate.accepts(before,
            after.copy(preferences = requireNotNull(after.preferences).copy(languageTag = "en-US")), native.fence))
        assertEquals(before.preferences, after.preferences)
        assertTrue(store.lastCandidate?.artifactWrites.orEmpty().isEmpty())
    }

    @Test fun `ordinary product Stop takes the same bounded path after exact native observation`() {
        val before = actualPreparing(); val native = exactNoOwnerNativeRuntimeTopology(); val store = Store(before, native.fence.state)
        operations(AndroidPlatformStateRepository(store), native).execute(stop(before))
        assertEquals(1, store.commits); assertEquals(AndroidHostCommandEffectState.Cancelled,
            store.authority.host.effectHistories[ORIGINAL_ID]?.single()?.state)
    }

    @Test fun `wrong original ref policy cursor and full effect claim cannot borrow cancellation`() {
        val before = actualPreparing(); val native = exactNoOwnerNativeRuntimeTopology()
        val exact = requireNotNull(AndroidPreparingStartCancellation.capture(before))
        val changes = listOf(
            exact.copy(command = exact.command.copy(ref = exact.command.ref.copy(payloadFingerprint = "sha256:${"a".repeat(64)}"))),
            exact.copy(routingPolicySHA256 = "sha256:${"b".repeat(64)}"),
            exact.copy(stoppedCursor = exact.stoppedCursor.copy(revision = 2)),
            exact.copy(effect = exact.effect.copy(leaseOwner = "foreign-prepare-worker")),
            exact.copy(effect = exact.effect.copy(attempt = exact.effect.attempt + 1)),
        )
        for (reviewed in changes) {
            val store = Store(before, native.fence.state); val request = stop(before)
            assertThrows(IllegalStateException::class.java) {
                operations(AndroidPlatformStateRepository(store), native, exactGuard(request, reviewed, native)).execute(request)
            }
            assertEquals(0, store.commits); assertEquals(before, store.authority)
        }
    }

    @Test fun `native owner appearance and resource revision race reject at final CAS`() {
        val before = actualPreparing(); val native = exactNoOwnerNativeRuntimeTopology()
        for (changed in listOf(native.fence.state.copy(resourceRevision = 4),
            exactNativeRuntimeTopology(nativeOwner()).fence.state)) {
            val store = Store(before, native.fence.state); val request = stop(before)
            store.beforeCommit = { store.native = changed }
            assertThrows(AndroidControlV1OperationException::class.java) {
                operations(AndroidPlatformStateRepository(store), native,
                    exactGuard(request, requireNotNull(AndroidPreparingStartCancellation.capture(before)), native)).execute(request)
            }
            assertEquals(0, store.commits); assertEquals(before, store.authority)
        }
    }

    @Test fun `unknown or owned native topology cannot authorize product cancellation`() {
        val before = actualPreparing()
        for (observed in listOf(AndroidPlatformNativeRuntimeTopologyObservation.Unknown("test:unknown", "unknown"),
            exactNativeRuntimeTopology(nativeOwner()))) {
            val store = Store(before, exactNoOwnerNativeRuntimeTopology().fence.state)
            assertThrows(AndroidControlV1OperationException::class.java) {
                operations(AndroidPlatformStateRepository(store), observed).execute(stop(before))
            }
            assertEquals(0, store.commits)
        }
    }

    @Test fun `late preparation result cannot allocate successor or publish artifact after cancellation`() {
        val before = actualPreparing(); val native = exactNoOwnerNativeRuntimeTopology(); val store = Store(before, native.fence.state)
        val repository = AndroidPlatformStateRepository(store); val reviewed = requireNotNull(AndroidPreparingStartCancellation.capture(before))
        val claim = AndroidHostCommandEffectClaim(reviewed.effect.effectID, 1, reviewed.command.ref,
            AndroidHostCommandEffectKind.PrepareStartArtifact, reviewed.effect.attempt,
            requireNotNull(reviewed.effect.leaseOwner), requireNotNull(reviewed.effect.leaseUntilUnixMs),
            reviewed.stoppedCursor, null, null, null, null)
        var wakes = 0
        val worker = AndroidPlatformStartPrepareOutboxWorker(repository,
            AndroidPlatformStartCoreArtifactPort {
                val request = stop(before)
                operations(repository, native, exactGuard(request, reviewed, native)).execute(request)
                AndroidPreparedTunnelArtifact(PROFILE, CORE, CONFIG, sha(CONFIG), effectiveSmartRouting = true,
                    routingPolicySHA256 = POLICY)
            }, AndroidPlatformStartPermissionDecisionPort { AndroidPlatformStartPermissionDecision.Granted },
            AndroidPlatformStartClashPortPort { 0 }, AndroidMihomoControllerSecretPort { error("port zero needs no secret") },
            AndroidPlatformStartPostCommitScheduler { wakes++ })
        assertThrows(AndroidPlatformStartPrepareWorkerException::class.java) { worker.execute(claim, NOW) }
        assertEquals(0, wakes); assertEquals(1, store.commits)
        assertEquals(AndroidHostCommandEffectState.Cancelled, store.authority.host.effectHistories[ORIGINAL_ID]?.single()?.state)
        assertTrue(store.authority.host.effectHistories.values.flatten().none { it.kind == AndroidHostCommandEffectKind.StartNativeTunnel })
        assertTrue(store.lastCandidate?.artifactWrites.orEmpty().isEmpty())
    }

    @Test fun `uncertain cancellation is queried by original Stop and cannot dispatch a replacement`() {
        val before = actualPreparing(); val native = exactNoOwnerNativeRuntimeTopology(); val store = Store(before, native.fence.state)
        val request = stop(before); store.loseReplyAfterCommit = true
        val repository = AndroidPlatformStateRepository(store)
        val provider = operations(repository, native, exactGuard(request,
            requireNotNull(AndroidPreparingStartCancellation.capture(before)), native))
        assertThrows(AndroidControlV1OperationException::class.java) { provider.execute(request) }
        assertEquals(1, store.commits)
        assertThrows(AndroidControlV1OperationException::class.java) { provider.execute(request) }
        assertEquals(1, store.commits)
        // A fresh repository/query reads precisely that Stop; no execute/re-wake is needed.
        assertEquals(AndroidHostCommandState.Committed,
            AndroidPlatformStateRepository(store).hostCommandQuerySnapshot(request.mutationRef.logicalId).command?.state)
    }

    private fun actualPreparing(): AndroidPlatformStateAuthority {
        val initial = AndroidPlatformStateAuthorityPolicy.fromBootstrapEnvelope(AndroidPlatformStateEnvelope(
            hostStateVersion = AndroidHostStateVersion(LINEAGE, 1262),
            tunnelSession = AndroidTunnelSession(AndroidTunnelSessionPhase.Stopped, CURSOR.ref, CURSOR.revision,
                null, null, null, null, null, CURSOR.updatedUnixMs, AndroidRuntimeApplyOutcome.notRequired(), null),
            preferences = AndroidPlatformPreferences("zh-CN", true, 3), permissionRequests = emptyList(),
            hostCommands = emptyMap(), dedupeFloorUnixMs = 0))
        val ref = AndroidHostCommandRef(ORIGINAL_ID, AndroidHostCommandOperation.StartTunnel,
            "sha256:${sha(PAYLOAD)}", 1793093899610, 1795685899610)
        val command = AndroidHostCommandRecord(ref, PAYLOAD, AndroidHostCommandPhase.Preparing,
            AndroidHostCommandState.Running, ref.createdUnixMs, ref.createdUnixMs, null, targetSession = CURSOR)
        val effectID = AndroidPlatformHostCommandIdentityPolicy.effectID(ref, 1)
        val reserved = (AndroidPlatformStateAuthorityTransitionPolicy.reserveStart(initial, command, effectID,
            1793093899639) as AndroidPlatformStateAuthorityTransition.Commit).transaction.authority
        val claimed = AndroidHostDurableAggregatePolicy.claimEffect(reserved.host, effectID,
            "android-durable-host:pe1:3abee918d45e9b51734b90c6e3aa8e7d255c29031693e253efd66c1341203b8a",
            1793093960055, 1793093900055)
        return reserved.copy(host = claimed.next)
    }

    private fun stop(current: AndroidPlatformStateAuthority): RequestEnvelope {
        val execute = ExecuteRequest.newBuilder().setStopTunnel(StopTunnelRequest.newBuilder()
            .setExpectedHostStateVersion(HostStateVersion.newBuilder().setLineage(current.host.version.lineage)
                .setGeneration(current.host.version.generation)).setExpectedTunnel(proto(CURSOR))
            .setReason(TunnelStopReason.TUNNEL_STOP_REASON_USER)).build()
        val canonical = AndroidControlV1HostCommandCanonicalizer.canonicalize(execute)
        return RequestEnvelope.newBuilder().setRequestId("cancel-exact-original-prepare").setExecute(execute)
            .setMutationRef(MutationRef.newBuilder().setLogicalId("m1:${NOW-1}:${NOW+60000}:${"f".repeat(32)}")
                .setOperation(Operation.OPERATION_STOP_TUNNEL).setCreatedUnixMs(NOW-1).setExpiresUnixMs(NOW+60000)
                .setPayloadFingerprint(canonical.fingerprint)).build()
    }
    private fun proto(c: AndroidTunnelSessionCursor) = TunnelSessionCursor.newBuilder().setRef(TunnelSessionRef.newBuilder()
        .setOpaqueId(c.ref.token).setGeneration(c.ref.generation)).setRevision(c.revision).setUpdatedUnixMs(c.updatedUnixMs).build()
    private fun exactGuard(request: RequestEnvelope, reviewed: AndroidPreparingStartCancellationReview,
        native: AndroidPlatformNativeRuntimeTopologyObservation.ExactNoOwner) =
        AndroidExactHostAdmissionGuard(request, PROFILE, native.fence.state,
            AndroidPlatformNativeRuntimeTopologyObservationPort { native }, reviewedPreparingStart = reviewed)
    private fun operations(repository: AndroidPlatformStateRepository, observed: AndroidPlatformNativeRuntimeTopologyObservation,
        guarded: AndroidExactHostAdmissionGuard? = null, wake: () -> Unit = {}) =
        AndroidRepositoryControlV1PlatformHostMutationOperations(repository,
            AndroidPlatformOutboxScheduler { _, drained -> wake(); drained() }, clock = { NOW },
            nativeRuntimeTopology = AndroidPlatformNativeRuntimeTopologyObservationPort { observed }, exactAdmissionGuard = guarded)
    private fun nativeOwner() = AndroidTunnelArtifactOwner(CURSOR, AndroidTunnelArtifactDescriptor(
        AndroidTunnelArtifactContentIdentity(sha(CONFIG), CONFIG.toByteArray().size.toLong()), AndroidTunnelArtifactProvenance(CORE, true)))
    private fun sha(value: String) = MessageDigest.getInstance("SHA-256").digest(value.toByteArray(StandardCharsets.UTF_8))
        .joinToString("") { "%02x".format(it.toInt() and 255) }

    private class Store(initial: AndroidPlatformStateAuthority, var native: AndroidPlatformNativeRuntimeDurableState) : AndroidPlatformStateStore {
        var authority = initial; var commits = 0; var beforeCommit: (() -> Unit)? = null
        var lastCandidate: AndroidPlatformStateAuthorityCommit? = null; var loseReplyAfterCommit = false
        override fun load() = authority
        override fun installIfAbsent(initial: AndroidPlatformStateAuthorityInstall) = AndroidPlatformStateInstallResult.AlreadyInstalled(authority)
        override fun commit(candidate: AndroidPlatformStateAuthorityCommit): AndroidPlatformStateCommitResult {
            lastCandidate = candidate; beforeCommit?.also { beforeCommit = null; it() }
            if (candidate.expectedHostStateVersion != authority.hostStateVersion ||
                candidate.expectedArtifactFence != AndroidTunnelArtifactLifecycle.ownerFence(authority.host.artifactLifecycle) ||
                candidate.nativeRuntimeTopologyFence?.matches(native) == false ||
                !AndroidPlatformStateAuthorityTopologyFenceReverseGate.accepts(authority, candidate.authority, candidate.nativeRuntimeTopologyFence))
                return AndroidPlatformStateCommitResult.Conflict(authority.hostStateVersion)
            authority = candidate.authority; commits++
            if (loseReplyAfterCommit) throw AndroidPlatformStateStoreWriteUncertainException("lost cancellation reply", IllegalStateException("test"))
            return AndroidPlatformStateCommitResult.Committed(authority.hostStateVersion)
        }
        override fun readArtifact(identity: AndroidTunnelArtifactContentIdentity): ByteArray? = null
        override fun commitPermissionResult(expectedHostStateVersion: AndroidHostStateVersion, requestCode: Int,
            expectedSessionRef: AndroidTunnelSessionRef, expectedRequestedUnixMs: Long, granted: Boolean) =
            AndroidPlatformPermissionResultCommitResult.Conflict(authority.hostStateVersion)
        override fun close() = Unit
    }
    private companion object {
        const val NOW = 1793093900060L
        const val LINEAGE = "h1:3b8005913200af95642d95cc2433b99e"
        const val ORIGINAL_ID = "m1:1793093899610:1795685899610:4cb0ec70cba474fe9e3121c5a7fd7f32"
        const val PROFILE = "profile_64ccbd5b57e6c53094c696145eb8adf0"
        const val POLICY = "sha256:3914cb816b67240c61f3dee31c45135ecf2b69570549bf085d0a38a89a6ccbdf"
        const val CONFIG = "{\"mode\":\"rule\"}"
        val CORE = AndroidCoreStateVersion("s1:${"2".repeat(32)}", 7)
        val CURSOR = AndroidTunnelSessionCursor(AndroidTunnelSessionRef(
            "36a8ed44aa31ad54aa5b5aa4f7dba50da636f4989813ea77c06c015b11a20ac0", 314), 1, 1793091819559)
        const val PAYLOAD = """{"expected_host_state_version":{"generation":1262,"lineage":"h1:3b8005913200af95642d95cc2433b99e"},"expected_routing_policy_sha256":"sha256:3914cb816b67240c61f3dee31c45135ecf2b69570549bf085d0a38a89a6ccbdf","expected_tunnel":{"session":{"ref":{"generation":314,"opaque_id":"36a8ed44aa31ad54aa5b5aa4f7dba50da636f4989813ea77c06c015b11a20ac0"},"revision":1,"updated_unix_ms":1793091819559}},"profile_id":"profile_64ccbd5b57e6c53094c696145eb8adf0","smart_routing":true}"""
    }
}
