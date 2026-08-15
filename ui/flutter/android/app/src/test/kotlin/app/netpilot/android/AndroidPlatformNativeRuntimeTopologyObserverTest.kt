package app.netpilot.android

import java.nio.charset.StandardCharsets
import java.security.MessageDigest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidPlatformNativeRuntimeTopologyObserverTest {
    @Test
    fun `Detached checkpoint and no process resources produce exact no-owner fence`() {
        val detached = detachedState(revision = 12)

        val observation = observer(
            states = listOf(detached, detached, detached, detached),
            evidence = listOf(null, null),
        ).observe()

        assertTrue(observation is AndroidPlatformNativeRuntimeTopologyObservation.ExactNoOwner)
        val fence = (observation as AndroidPlatformNativeRuntimeTopologyObservation.ExactNoOwner).fence
        assertEquals(detached, fence.state)
        assertEquals(12L, fence.state.resourceRevision)
        assertTrue(fence.matches(detached))
        assertFalse(fence.matches(detached.copy(resourceRevision = 14)))
    }

    @Test
    fun `empty current Service is exact no-owner while a complete runtime is exact owner`() {
        val attached = serviceState(
            lifecycle = AndroidPlatformNativeRuntimeDurableLifecycle.Attached,
            revision = 8,
            owner = null,
        )
        val empty = observer(
            states = List(4) { attached },
            evidence = listOf(emptyEvidence(), emptyEvidence()),
        ).observe()

        assertTrue(empty is AndroidPlatformNativeRuntimeTopologyObservation.ExactNoOwner)
        assertEquals(
            attached,
            (empty as AndroidPlatformNativeRuntimeTopologyObservation.ExactNoOwner).fence.state,
        )

        val ready = serviceState(
            lifecycle = AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady,
            revision = 10,
            owner = OWNER,
        )
        val applied = observer(
            states = List(4) { ready },
            evidence = listOf(fullEvidence(), fullEvidence()),
        ).observe()

        assertTrue(applied is AndroidPlatformNativeRuntimeTopologyObservation.ExactOwner)
        applied as AndroidPlatformNativeRuntimeTopologyObservation.ExactOwner
        assertEquals(OWNER, applied.owner)
        assertEquals(ready, applied.fence.state)
    }

    @Test
    fun `Retired checkpoint cannot become exact no-owner before abandonment confirmation`() {
        val retired = serviceState(
            lifecycle = AndroidPlatformNativeRuntimeDurableLifecycle.Retired,
            revision = 10,
            owner = null,
            detail = "Service retired",
        )

        val observation = observer(
            states = List(4) { retired },
            evidence = listOf(null, null),
        ).observe()

        assertTrue(observation is AndroidPlatformNativeRuntimeTopologyObservation.Unknown)
        assertTrue(
            (observation as AndroidPlatformNativeRuntimeTopologyObservation.Unknown)
                .detail.contains("retired native Service"),
        )
    }

    @Test
    fun `durable owner mismatch partial resources and outer revision race remain Unknown`() {
        val ready = serviceState(
            lifecycle = AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady,
            revision = 10,
            owner = OWNER,
        )
        val differentOwner = AndroidTunnelArtifactOwner(
            CURSOR.copy(revision = 2, updatedUnixMs = NOW + 1),
            DESCRIPTOR,
        )
        val mismatched = ready.copy(observedOwner = differentOwner)
        val ownerMismatch = observer(
            states = List(4) { mismatched },
            evidence = listOf(fullEvidence(), fullEvidence()),
        ).observe()
        assertTrue(ownerMismatch is AndroidPlatformNativeRuntimeTopologyObservation.Unknown)

        val partialEvidence = fullEvidence().copy(networkReady = false)
        val partial = observer(
            states = List(4) { ready },
            evidence = listOf(partialEvidence, partialEvidence),
        ).observe()
        assertTrue(partial is AndroidPlatformNativeRuntimeTopologyObservation.Unknown)

        val advanced = ready.copy(
            resourceRevision = 12,
            updatedUnixMs = NOW + 20,
            externalWitnessID = "runtime:advanced",
        )
        val raced = observer(
            states = listOf(ready, ready, ready, advanced),
            evidence = listOf(fullEvidence(), fullEvidence()),
        ).observe()
        assertTrue(raced is AndroidPlatformNativeRuntimeTopologyObservation.Unknown)
        assertTrue(
            (raced as AndroidPlatformNativeRuntimeTopologyObservation.Unknown)
                .detail.contains("changed during topology observation"),
        )
    }

    @Test
    fun `in-flight and poisoned resource vectors remain Unknown`() {
        val ready = serviceState(
            lifecycle = AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady,
            revision = 10,
            owner = OWNER,
        )
        val activeWorker = workerState(
            operationActive = true,
            acceptedOperationCount = 1,
        )
        val inFlight = observer(
            states = List(4) { ready },
            evidence = listOf(fullEvidence(), fullEvidence()),
            workerState = activeWorker,
            workerQuiescent = false,
        ).observe()
        assertTrue(inFlight is AndroidPlatformNativeRuntimeTopologyObservation.Unknown)

        val poisonedWorker = workerState(
            restartRequired = true,
            reason = "restart required",
        )
        val poisoned = observer(
            states = List(4) { ready },
            evidence = listOf(fullEvidence(), fullEvidence()),
            workerState = poisonedWorker,
        ).observe()
        assertTrue(poisoned is AndroidPlatformNativeRuntimeTopologyObservation.Unknown)
    }

    private fun observer(
        states: List<AndroidPlatformNativeRuntimeDurableState>,
        evidence: List<AndroidPlatformVpnServiceResourceEvidence?>,
        workerState: AndroidTunnelNativeWorkerState = workerState(),
        workerQuiescent: Boolean = true,
    ): AndroidPlatformNativeRuntimeTopologyObserver {
        val store = SnapshotStore(states)
        val evidenceQueue = ArrayDeque(evidence)
        val live = AndroidPlatformNativeRuntimeLiveSnapshotAdapter(
            currentProcessEpoch = EPOCH,
            store = store,
            resourceEvidence = AndroidPlatformNativeRuntimeResourceEvidenceProvider {
                evidenceQueue.removeFirst()
            },
            nativeWorker = FakeWorker(workerState, workerQuiescent),
            timeSource = AndroidPlatformNativeRuntimeReceiptTimeSource { NOW + 100 },
            witnessFactory = AndroidPlatformNativeRuntimeLiveWitnessFactory {
                "live:topology"
            },
        )
        return AndroidPlatformNativeRuntimeTopologyObserver(store, live)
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

    private fun detachedState(revision: Long) = AndroidPlatformNativeRuntimeDurableState(
        processEpoch = EPOCH,
        processStartedUnixMs = NOW,
        serviceGeneration = null,
        lifecycle = AndroidPlatformNativeRuntimeDurableLifecycle.Detached,
        resourceRevision = revision,
        activeReceiptKey = null,
        observedOwner = null,
        updatedUnixMs = NOW + 2,
        externalWitnessID = "runtime:detached",
    )

    private fun serviceState(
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
        externalWitnessID = "runtime:topology",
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

    private fun emptyEvidence() = AndroidPlatformVpnServiceResourceEvidence(
        resourceRevision = 2,
        declaredOwner = null,
        commandOwner = null,
        monitorOwner = null,
        tunOwner = null,
        commandServerActive = false,
        runtimeMonitorActive = false,
        tunOpen = false,
        networkMonitorRunning = false,
        networkReady = false,
    )

    private fun workerState(
        operationActive: Boolean = false,
        acceptedOperationCount: Int = if (operationActive) 1 else 0,
        restartRequired: Boolean = false,
        reason: String = "",
    ) = AndroidTunnelNativeWorkerState(
        operationActive = operationActive,
        activeOperation = if (operationActive) "reload" else "",
        cancelling = false,
        restartRequired = restartRequired,
        reason = reason,
        acceptedOperationCount = acceptedOperationCount,
    )

    private companion object {
        const val NOW = 74_000_000L
        const val SERVICE_GENERATION = 5L
        val EPOCH = AndroidPlatformNativeRuntimeProcessEpoch("pe1:${"7".repeat(64)}")
        val CURSOR = AndroidTunnelSessionCursor(
            AndroidTunnelSessionRef("8".repeat(64), 3),
            revision = 1,
            updatedUnixMs = NOW,
        )
        val DESCRIPTOR = run {
            val config = "{\"topology\":true}"
            val bytes = config.toByteArray(StandardCharsets.UTF_8)
            val hash = MessageDigest.getInstance("SHA-256")
                .digest(bytes)
                .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) }
            AndroidTunnelArtifactDescriptor(
                AndroidTunnelArtifactContentIdentity(hash, bytes.size.toLong()),
                AndroidTunnelArtifactProvenance(
                    AndroidCoreStateVersion("s1:${"9".repeat(32)}", 4),
                    smartRouting = false,
                ),
            )
        }
        val OWNER = AndroidTunnelArtifactOwner(CURSOR, DESCRIPTOR)
    }
}
