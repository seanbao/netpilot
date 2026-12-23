package app.netpilot.android

import java.nio.charset.StandardCharsets
import java.security.MessageDigest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidPlatformNativeRuntimeLiveSnapshotAdapterTest {
    @Test
    fun topologyPreservesTheSameRegisteredOwnerAcrossLossButRejectsMissingRegistration() {
        val state = state(AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady, 8, OWNER)
        for (retained in listOf(false, true)) {
            val evidence = fullEvidence().copy(
                tunGeneration = 1L,
                networkReady = false,
                networkHandoffPending = retained,
            )
            val result = adapter(
                states = listOf(state, state),
                evidence = listOf(evidence, evidence),
            ).snapshot() as AndroidPlatformNativeRuntimeLiveSnapshotResult.Available
            val live = AndroidPlatformNativeRuntimeStableLiveStatePolicy.classify(result.snapshot)
            if (retained) {
                assertEquals(OWNER, live.ownerOrNull())
            } else {
                assertTrue(live is AndroidPlatformNativeRuntimeStableLiveState.Unusable)
            }
        }
    }

    @Test
    fun `foreground Service snapshot binds complete resources to one durable revision`() {
        val state = state(
            lifecycle = AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady,
            revision = 8,
            owner = OWNER,
        )
        val result = adapter(
            states = listOf(state, state),
            evidence = listOf(fullEvidence(), fullEvidence()),
        ).snapshot()

        assertTrue(result is AndroidPlatformNativeRuntimeLiveSnapshotResult.Available)
        val snapshot = (result as AndroidPlatformNativeRuntimeLiveSnapshotResult.Available).snapshot
        assertEquals(IDENTITY, snapshot.serviceIdentityBefore)
        assertEquals(IDENTITY, snapshot.serviceIdentityAfter)
        assertEquals(8L, snapshot.resourceRevisionBefore)
        assertEquals(8L, snapshot.resourceRevisionAfter)
        assertEquals(OWNER, snapshot.resources.commandOwner)
        assertEquals(OWNER, snapshot.resources.monitorOwner)
        assertEquals(OWNER, snapshot.resources.tunOwner)
        assertEquals(OWNER, snapshot.resources.networkOwner)
        assertFalse(snapshot.resources.operationInFlight)
        assertFalse(snapshot.resources.poisoned)
    }

    @Test
    fun `retired and detached checkpoints with no controller project exact NoService`() {
        val retired = state(
            lifecycle = AndroidPlatformNativeRuntimeDurableLifecycle.Retired,
            revision = 10,
            owner = null,
            detail = "Service retired",
        )
        val detached = AndroidPlatformNativeRuntimeDurableState(
            processEpoch = EPOCH,
            processStartedUnixMs = NOW,
            serviceGeneration = null,
            lifecycle = AndroidPlatformNativeRuntimeDurableLifecycle.Detached,
            resourceRevision = 12,
            activeReceiptKey = null,
            observedOwner = null,
            updatedUnixMs = NOW + 3,
            externalWitnessID = "runtime:detached",
        )

        listOf(retired, detached).forEach { checkpoint ->
            val result = adapter(
                states = listOf(checkpoint, checkpoint),
                evidence = listOf(null, null),
                workerState = AndroidTunnelNativeWorkerState(
                    operationActive = false,
                    activeOperation = "",
                    cancelling = true,
                    restartRequired = true,
                    reason = "retired",
                    acceptedOperationCount = 0,
                    shutdown = true,
                ),
            ).snapshot()

            assertTrue(result is AndroidPlatformNativeRuntimeLiveSnapshotResult.Available)
            val snapshot = (result as AndroidPlatformNativeRuntimeLiveSnapshotResult.Available).snapshot
            assertNull(snapshot.serviceIdentityBefore)
            assertNull(snapshot.serviceIdentityAfter)
            assertEquals(checkpoint.resourceRevision, snapshot.resourceRevisionBefore)
            assertEquals(checkpoint.resourceRevision, snapshot.resourceRevisionAfter)
            assertTrue(snapshot.resources.isCompletelyInactive())
        }
    }

    @Test
    fun `active Service without a resource controller fails closed`() {
        val active = state(
            lifecycle = AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady,
            revision = 8,
            owner = null,
        )

        val result = adapter(
            states = listOf(active, active),
            evidence = listOf(null, null),
        ).snapshot()

        assertTrue(result is AndroidPlatformNativeRuntimeLiveSnapshotResult.Unavailable)
        assertTrue(
            (result as AndroidPlatformNativeRuntimeLiveSnapshotResult.Unavailable)
                .detail.contains("no physical resource controller"),
        )
    }

    @Test
    fun `durable revision race and worker activity cannot become stable proof`() {
        val before = state(
            lifecycle = AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady,
            revision = 8,
            owner = OWNER,
        )
        val after = before.copy(
            resourceRevision = 10,
            updatedUnixMs = NOW + 4,
            externalWitnessID = "runtime:advanced",
        )
        val result = adapter(
            states = listOf(before, after),
            evidence = listOf(fullEvidence(), fullEvidence()),
            workerState = AndroidTunnelNativeWorkerState(
                operationActive = true,
                activeOperation = "reload",
                cancelling = false,
                restartRequired = false,
                reason = "",
                acceptedOperationCount = 1,
            ),
            workerQuiescent = false,
        ).snapshot()

        assertTrue(result is AndroidPlatformNativeRuntimeLiveSnapshotResult.Available)
        val snapshot = (result as AndroidPlatformNativeRuntimeLiveSnapshotResult.Available).snapshot
        assertEquals(8L, snapshot.resourceRevisionBefore)
        assertEquals(10L, snapshot.resourceRevisionAfter)
        assertTrue(snapshot.resources.operationInFlight)
    }

    @Test
    fun `two different physical vectors are rejected even at one raw revision`() {
        val state = state(
            lifecycle = AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady,
            revision = 8,
            owner = OWNER,
        )
        val result = adapter(
            states = listOf(state, state),
            evidence = listOf(
                fullEvidence(),
                fullEvidence().copy(networkReady = false),
            ),
        ).snapshot()

        assertTrue(result is AndroidPlatformNativeRuntimeLiveSnapshotResult.Unavailable)
    }

    private fun adapter(
        states: List<AndroidPlatformNativeRuntimeDurableState>,
        evidence: List<AndroidPlatformVpnServiceResourceEvidence?>,
        workerState: AndroidTunnelNativeWorkerState = AndroidTunnelNativeWorkerState(
            operationActive = false,
            activeOperation = "",
            cancelling = false,
            restartRequired = false,
            reason = "",
        ),
        workerQuiescent: Boolean = true,
    ): AndroidPlatformNativeRuntimeLiveSnapshotAdapter {
        val store = SnapshotStore(states)
        val evidenceQueue = ArrayDeque(evidence)
        return AndroidPlatformNativeRuntimeLiveSnapshotAdapter(
            currentProcessEpoch = EPOCH,
            store = store,
            resourceEvidence = AndroidPlatformNativeRuntimeResourceEvidenceProvider {
                evidenceQueue.removeFirst()
            },
            nativeWorker = FakeWorker(workerState, workerQuiescent),
            timeSource = AndroidPlatformNativeRuntimeReceiptTimeSource { NOW + 100 },
            witnessFactory = AndroidPlatformNativeRuntimeLiveWitnessFactory {
                "live:adapter"
            },
        )
    }

    private class SnapshotStore(
        states: List<AndroidPlatformNativeRuntimeDurableState>,
    ) : AndroidPlatformNativeRuntimeProofStore {
        private val states = ArrayDeque(states)

        override fun readRuntime(): AndroidPlatformNativeRuntimeDurableState? = states.removeFirst()

        override fun activateProcess(
            processEpoch: AndroidPlatformNativeRuntimeProcessEpoch,
            nowUnixMs: Long,
            externalWitnessID: String,
        ) = error("not used")

        override fun attachService(
            identity: AndroidPlatformNativeRuntimeServiceIdentity,
            expectedRevision: Long,
            nowUnixMs: Long,
            externalWitnessID: String,
        ) = error("not used")

        override fun publishForeground(
            identity: AndroidPlatformNativeRuntimeServiceIdentity,
            ready: Boolean,
            expectedRevision: Long,
            nowUnixMs: Long,
            externalWitnessID: String,
        ) = error("not used")

        override fun register(
            claim: AndroidHostCommandEffectClaim,
            receipt: AndroidPlatformNativeRuntimeReceipt,
            expectedStableRevision: Long,
        ) = error("not used")

        override fun registerRecovery(
            claim: AndroidHostCommandEffectClaim,
            receipt: AndroidPlatformNativeRuntimeReceipt,
            expectedStableRevision: Long,
            recoveryAuthorization: AndroidPlatformNativeRuntimeRecoveryAuthorization,
        ) = error("not used")

        override fun beginDispatch(
            key: AndroidPlatformNativeRuntimeReceiptKey,
            expectedEvenRevision: Long,
            nowUnixMs: Long,
            externalWitnessID: String,
        ) = error("not used")

        override fun completeDispatch(
            key: AndroidPlatformNativeRuntimeReceiptKey,
            expectedOddRevision: Long,
            terminalReceipt: AndroidPlatformNativeRuntimeReceipt,
        ) = error("not used")

        override fun retireService(
            identity: AndroidPlatformNativeRuntimeServiceIdentity,
            expectedRevision: Long,
            nowUnixMs: Long,
            externalWitnessID: String,
            detail: String,
        ) = error("not used")

        override fun readReceipt(key: AndroidPlatformNativeRuntimeReceiptKey) = null
        override fun readProof(key: AndroidPlatformNativeRuntimeReceiptKey) = null
        override fun readProof(claim: AndroidHostCommandEffectClaim) = null
        override fun pruneTerminalReceipts(updatedBeforeUnixMs: Long) = 0
    }

    private class FakeWorker(
        private val workerState: AndroidTunnelNativeWorkerState,
        private val quiescent: Boolean,
    ) : AndroidTunnelNativeDispatcher {
        override fun state() = workerState
        override fun awaitOperationQuiescence(timeoutMs: Long) = quiescent
        override fun dispatchOperation(
            name: String,
            onDiscardedBeforeStart: (String) -> Unit,
            action: () -> Unit,
        ) = error("not used")
        override fun cancelOutstandingOperations(reason: String) = error("not used")
        override fun completeCancellation(generation: Long) = error("not used")
        override fun markRestartRequired(reason: String) = error("not used")
    }

    private fun state(
        lifecycle: AndroidPlatformNativeRuntimeDurableLifecycle,
        revision: Long,
        owner: AndroidTunnelArtifactOwner?,
        detail: String? = null,
    ) = AndroidPlatformNativeRuntimeDurableState(
        processEpoch = EPOCH,
        processStartedUnixMs = NOW,
        serviceGeneration = SERVICE_GENERATION,
        lifecycle = lifecycle,
        resourceRevision = revision,
        activeReceiptKey = null,
        observedOwner = owner,
        updatedUnixMs = NOW + 2,
        externalWitnessID = "runtime:snapshot",
        detail = detail,
    )

    private fun fullEvidence() = AndroidPlatformVpnServiceResourceEvidence(
        resourceRevision = 2,
        declaredOwner = OWNER,
        commandOwner = OWNER.sessionCursor.ref,
        monitorOwner = OWNER.sessionCursor.ref,
        tunOwner = OWNER.sessionCursor.ref,
        commandServerActive = true,
        runtimeMonitorActive = true,
        tunOpen = true,
        networkMonitorRunning = true,
        networkReady = true,
    )

    private companion object {
        const val NOW = 62_000_000L
        const val SERVICE_GENERATION = 9L
        val EPOCH = AndroidPlatformNativeRuntimeProcessEpoch("pe1:${"d".repeat(64)}")
        val IDENTITY = AndroidPlatformNativeRuntimeServiceIdentity(EPOCH, SERVICE_GENERATION)
        val REF = AndroidTunnelSessionRef("3".repeat(64), 3)
        val CURSOR = AndroidTunnelSessionCursor(REF, 1, NOW)
        val DESCRIPTOR = run {
            val config = "{\"snapshot\":true}"
            val bytes = config.toByteArray(StandardCharsets.UTF_8)
            val hash = MessageDigest.getInstance("SHA-256")
                .digest(bytes)
                .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) }
            AndroidTunnelArtifactDescriptor(
                AndroidTunnelArtifactContentIdentity(hash, bytes.size.toLong()),
                AndroidTunnelArtifactProvenance(
                    AndroidCoreStateVersion("s1:${"e".repeat(32)}", 1),
                    smartRouting = false,
                ),
            )
        }
        val OWNER = AndroidTunnelArtifactOwner(CURSOR, DESCRIPTOR)
    }
}
