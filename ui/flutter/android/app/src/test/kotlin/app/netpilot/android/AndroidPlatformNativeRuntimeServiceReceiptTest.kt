package app.netpilot.android

import java.nio.charset.StandardCharsets
import java.security.MessageDigest
import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicLong
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidPlatformNativeRuntimeServiceReceiptTest {
    @Test
    fun `five native kinds are write-ahead registered dispatching and terminal fenced`() {
        val store = FakeProofStore(initialOwner = null)
        val calls = mutableListOf<AndroidHostCommandEffectKind>()
        val port = receiptPort(store) { request ->
            calls += request.claim.kind
            AndroidPlatformNativeEffectOutcome.Succeeded("physical:${request.claim.kind.wireValue}")
        }

        val start = port.execute(startRequest(1))
        val reload = port.execute(reloadRequest(2))
        val rollback = port.execute(rollbackRequest(3))
        val stop = port.execute(stopRequest(4))
        store.forceStableOwner(APPLIED_OWNER)
        val cleanup = port.execute(cleanupRequest(5))

        listOf(start, reload, rollback, stop, cleanup).forEach { outcome ->
            assertTrue(outcome is AndroidPlatformNativeEffectOutcome.Succeeded)
            assertNotNull(outcome.commitFence)
            assertEquals(
                (outcome as AndroidPlatformNativeEffectOutcome.Succeeded).externalWitnessID,
                outcome.commitFence?.externalWitnessID,
            )
            assertTrue(requireNotNull(outcome.commitFence).resourceRevision % 2L == 0L)
            assertTrue(requireNotNull(outcome.commitFence).fingerprint().startsWith("sha256:"))
        }
        assertEquals(
            listOf(
                AndroidHostCommandEffectKind.StartNativeTunnel,
                AndroidHostCommandEffectKind.ReloadNativeTunnel,
                AndroidHostCommandEffectKind.RollbackNativeTunnel,
                AndroidHostCommandEffectKind.StopNativeTunnel,
                AndroidHostCommandEffectKind.CleanupSupersededTunnel,
            ),
            calls,
        )
        assertEquals(
            calls.flatMap { kind ->
                listOf(
                    "${kind.wireValue}:registered",
                    "${kind.wireValue}:dispatching",
                    "${kind.wireValue}:succeeded",
                )
            },
            store.transitions,
        )
        assertNull(store.readRuntime().observedOwner)
        assertTrue(store.readRuntime().stable)
    }

    @Test
    fun `queue rejection is terminal NotObserved and permits no false success`() {
        val store = FakeProofStore(APPLIED_OWNER)
        val result = receiptPort(store) {
            AndroidPlatformNativeEffectOutcome.RetryableRejectedBeforeDispatch(
                "physical:queue-rejected",
                "native worker is shut down",
            )
        }.execute(reloadRequest(10))

        assertTrue(result is AndroidPlatformNativeEffectOutcome.RetryableRejectedBeforeDispatch)
        assertNotNull(result.commitFence)
        val receipt = store.receipts.single()
        assertEquals(AndroidPlatformNativeRuntimeReceiptPhase.NotObserved, receipt.phase)
        assertEquals(APPLIED_OWNER, receipt.outcomeOwner)
        assertEquals(APPLIED_OWNER, store.readRuntime().observedOwner)
        assertEquals(0L, store.readRuntime().resourceRevision % 2L)
    }

    @Test
    fun `adapter exception is terminal Unknown behind one stable fence`() {
        val store = FakeProofStore(null)
        val result = receiptPort(store) { error("native binder vanished") }
            .execute(startRequest(11))

        assertTrue(result is AndroidPlatformNativeEffectOutcome.OutcomeUncertain)
        assertNotNull(result.commitFence)
        val receipt = store.receipts.single()
        assertEquals(AndroidPlatformNativeRuntimeReceiptPhase.Unknown, receipt.phase)
        assertTrue(requireNotNull(receipt.detail).contains("native Service adapter threw"))
        assertTrue(store.readRuntime().stable)
    }

    @Test
    fun `retirement tombstone fences a late physical success`() {
        val store = FakeProofStore(null)
        val entered = CountDownLatch(1)
        val release = CountDownLatch(1)
        val port = receiptPort(store) {
            entered.countDown()
            assertTrue(release.await(1, TimeUnit.SECONDS))
            AndroidPlatformNativeEffectOutcome.Succeeded("physical:late-success")
        }
        val executor = Executors.newSingleThreadExecutor()
        try {
            val future = executor.submit<AndroidPlatformNativeEffectOutcome> {
                port.execute(startRequest(12))
            }
            assertTrue(entered.await(1, TimeUnit.SECONDS))
            store.retireActive("Service was replaced")
            release.countDown()

            val result = future.get(1, TimeUnit.SECONDS)
            assertTrue(result is AndroidPlatformNativeEffectOutcome.OutcomeUncertain)
            assertNotNull(result.commitFence)
            assertEquals(
                AndroidPlatformNativeRuntimeReceiptPhase.RuntimeLost,
                store.receipts.single().phase,
            )
            assertEquals(
                AndroidPlatformNativeRuntimeDurableLifecycle.Retired,
                store.readRuntime().lifecycle,
            )
            assertNull(store.readRuntime().observedOwner)
            assertTrue(store.transitions.none { it.endsWith(":succeeded") })
        } finally {
            release.countDown()
            executor.shutdownNow()
        }
    }

    @Test
    fun `registered replay may dispatch once but dispatching replay never invokes native twice`() {
        val request = startRequest(13)
        val store = FakeProofStore(null)
        store.replayNextRegistration = true
        var calls = 0
        val first = receiptPort(store) {
            calls += 1
            AndroidPlatformNativeEffectOutcome.Succeeded("physical:registered-replay")
        }.execute(request)
        assertTrue(first is AndroidPlatformNativeEffectOutcome.Succeeded)
        assertEquals(1, calls)

        val dispatching = FakeProofStore(null)
        dispatching.replayNextDispatch = true
        val second = receiptPort(dispatching) {
            calls += 1
            AndroidPlatformNativeEffectOutcome.Succeeded("physical:must-not-run")
        }.execute(startRequest(14))
        assertTrue(second is AndroidPlatformNativeEffectOutcome.OutcomeUncertain)
        assertEquals(1, calls)
        assertEquals(AndroidPlatformNativeRuntimeReceiptPhase.Dispatching, dispatching.receipts.single().phase)
    }

    @Test
    fun `authorized reload and rollback recover only by cold starting an empty runtime`() {
        listOf(
            AndroidHostCommandEffectKind.ReloadNativeTunnel,
            AndroidHostCommandEffectKind.RollbackNativeTunnel,
        ).forEachIndexed { index, kind ->
            val id = 30 + index
            val store = FakeProofStore(null)
            val base = if (kind == AndroidHostCommandEffectKind.ReloadNativeTunnel) {
                reloadRequest(id)
            } else {
                rollbackRequest(id)
            }
            val authorization = recoveryAuthorization(base.claim.effectID)
            store.recoveryProof = recoveryProof(store, authorization, kind)
            val request = when (base) {
                is AndroidPlatformNativeEffectRequest.Reload -> base.copy(
                    claim = base.claim.copy(attempt = 2),
                    recoveryAuthorization = authorization,
                )
                is AndroidPlatformNativeEffectRequest.Rollback -> base.copy(
                    claim = base.claim.copy(attempt = 2),
                    recoveryAuthorization = authorization,
                )
                else -> error("unexpected recovery request")
            }
            val resources = RecoveryResources()
            val runtime = AndroidPlatformVpnServiceExactOwnerRuntime(
                resources = resources,
                operationRunner = AndroidPlatformVpnServiceNativeOperationRunner { _, operation ->
                    operation()
                    AndroidPlatformVpnServiceNativeOperationResult.Completed
                },
                witnessFactory = { "runtime:recovery-$id" },
                serviceIdentity = IDENTITY,
            )
            var evidenceReads = 0
            val native = AndroidPlatformVpnServiceNativeEffectPort(
                expectedServiceOwnerLease = AndroidVpnServiceOwnerLease(SERVICE_GENERATION),
                evidenceProvider = AndroidPlatformVpnServiceNativeRuntimeEvidenceProvider {
                    evidenceReads += 1
                    AndroidPlatformVpnServiceNativeRuntimeEvidence(
                        isCurrentServiceInstance = true,
                        serviceOwnerGeneration = SERVICE_GENERATION,
                        foregroundReady = true,
                        activeOwner = runtime.snapshotOwner(),
                        observationWitnessID = "service:recovery-$id-$evidenceReads",
                    )
                },
                runtime = runtime,
            )

            val result = AndroidPlatformNativeRuntimeServiceReceiptEffectPort(
                identity = IDENTITY,
                store = store,
                delegate = native,
                timeSource = AndroidPlatformNativeRuntimeReceiptTimeSource(store.clock::incrementAndGet),
                witnessFactory = AndroidPlatformNativeRuntimeReceiptWitnessFactory { stage, key ->
                    "receipt:$stage-${key.attempt}"
                },
            ).execute(request)

            assertTrue(result is AndroidPlatformNativeEffectOutcome.Succeeded)
            assertEquals(listOf("start"), resources.calls)
            assertEquals(
                if (kind == AndroidHostCommandEffectKind.ReloadNativeTunnel) DESIRED_OWNER else APPLIED_OWNER,
                runtime.snapshotOwner(),
            )
            val currentReceipt = store.receipts.single()
            assertEquals(authorization.fingerprint(), currentReceipt.recoveryAuthorizationFingerprint)
            assertNotNull(result.commitFence)
        }
    }

    @Test
    fun `cold recovery terminal validation failure reports owner absent instead of old owner retained`() {
        val store = FakeProofStore(null)
        val base = reloadRequest(40)
        val authorization = recoveryAuthorization(base.claim.effectID)
        store.recoveryProof = recoveryProof(
            store,
            authorization,
            AndroidHostCommandEffectKind.ReloadNativeTunnel,
        )
        val request = base.copy(
            claim = base.claim.copy(attempt = 2),
            clashPort = 0,
            recoveryAuthorization = authorization,
        )
        val resources = RecoveryResources()
        val runtime = AndroidPlatformVpnServiceExactOwnerRuntime(
            resources = resources,
            operationRunner = AndroidPlatformVpnServiceNativeOperationRunner { _, operation ->
                operation()
                AndroidPlatformVpnServiceNativeOperationResult.Completed
            },
            witnessFactory = { "runtime:recovery-invalid" },
            serviceIdentity = IDENTITY,
        )
        val native = AndroidPlatformVpnServiceNativeEffectPort(
            expectedServiceOwnerLease = AndroidVpnServiceOwnerLease(SERVICE_GENERATION),
            evidenceProvider = AndroidPlatformVpnServiceNativeRuntimeEvidenceProvider {
                AndroidPlatformVpnServiceNativeRuntimeEvidence(
                    isCurrentServiceInstance = true,
                    serviceOwnerGeneration = SERVICE_GENERATION,
                    foregroundReady = true,
                    activeOwner = runtime.snapshotOwner(),
                    observationWitnessID = "service:recovery-invalid",
                )
            },
            runtime = runtime,
        )

        val result = AndroidPlatformNativeRuntimeServiceReceiptEffectPort(
            identity = IDENTITY,
            store = store,
            delegate = native,
            timeSource = AndroidPlatformNativeRuntimeReceiptTimeSource(store.clock::incrementAndGet),
            witnessFactory = AndroidPlatformNativeRuntimeReceiptWitnessFactory { stage, key ->
                "receipt:$stage-${key.attempt}"
            },
        ).execute(request)

        assertTrue(result is AndroidPlatformNativeEffectOutcome.FailedTerminal)
        result as AndroidPlatformNativeEffectOutcome.FailedTerminal
        assertEquals(
            AndroidHostCommandNativeOwnerObservation.RuntimeRecoveryOwnerAbsent,
            result.nativeOwnerObservation,
        )
        assertNull(store.receipts.single().outcomeOwner)
        assertTrue(resources.calls.isEmpty())
    }

    @Test
    fun `already absent Cleanup commits a succeeded receipt without physical release`() {
        val store = FakeProofStore(null)
        val resources = RecoveryResources()
        val runtime = AndroidPlatformVpnServiceExactOwnerRuntime(
            resources = resources,
            operationRunner = AndroidPlatformVpnServiceNativeOperationRunner { _, operation ->
                operation()
                AndroidPlatformVpnServiceNativeOperationResult.Completed
            },
            witnessFactory = { "runtime:cleanup-must-not-run" },
            serviceIdentity = IDENTITY,
        )
        var evidenceReads = 0
        val native = AndroidPlatformVpnServiceNativeEffectPort(
            expectedServiceOwnerLease = AndroidVpnServiceOwnerLease(SERVICE_GENERATION),
            evidenceProvider = AndroidPlatformVpnServiceNativeRuntimeEvidenceProvider {
                evidenceReads += 1
                AndroidPlatformVpnServiceNativeRuntimeEvidence(
                    isCurrentServiceInstance = true,
                    serviceOwnerGeneration = SERVICE_GENERATION,
                    foregroundReady = true,
                    activeOwner = runtime.snapshotOwner(),
                    observationWitnessID = "service:cleanup-absent-$evidenceReads",
                )
            },
            runtime = runtime,
        )

        val result = AndroidPlatformNativeRuntimeServiceReceiptEffectPort(
            identity = IDENTITY,
            store = store,
            delegate = native,
            timeSource = AndroidPlatformNativeRuntimeReceiptTimeSource(store.clock::incrementAndGet),
            witnessFactory = AndroidPlatformNativeRuntimeReceiptWitnessFactory { stage, key ->
                "receipt:$stage-${key.attempt}"
            },
        ).execute(cleanupRequest(41))

        assertTrue(result is AndroidPlatformNativeEffectOutcome.Succeeded)
        assertNotNull(result.commitFence)
        assertEquals(2, evidenceReads)
        assertTrue(resources.calls.isEmpty())
        assertEquals(AndroidPlatformNativeRuntimeReceiptPhase.Succeeded, store.receipts.single().phase)
        assertNull(store.receipts.single().outcomeOwner)
        assertNull(store.readRuntime().observedOwner)
    }

    private fun receiptPort(
        store: FakeProofStore,
        execute: (AndroidPlatformNativeEffectRequest) -> AndroidPlatformNativeEffectOutcome,
    ) = AndroidPlatformNativeRuntimeServiceReceiptEffectPort(
        identity = IDENTITY,
        store = store,
        delegate = AndroidPlatformNativeEffectPort(execute),
        timeSource = AndroidPlatformNativeRuntimeReceiptTimeSource(store.clock::incrementAndGet),
        witnessFactory = AndroidPlatformNativeRuntimeReceiptWitnessFactory { stage, key ->
            "receipt:$stage-${key.attempt}"
        },
    )

    private class FakeProofStore(
        initialOwner: AndroidTunnelArtifactOwner?,
    ) : AndroidPlatformNativeRuntimeProofStore {
        val clock = AtomicLong(NOW + 100)
        val transitions = mutableListOf<String>()
        val receipts: List<AndroidPlatformNativeRuntimeReceipt>
            get() = receiptRows.values.toList()
        var replayNextRegistration = false
        var replayNextDispatch = false
        var recoveryProof: AndroidPlatformNativeRuntimeProofSnapshot? = null
        private val receiptRows = linkedMapOf<AndroidPlatformNativeRuntimeReceiptKey, AndroidPlatformNativeRuntimeReceipt>()
        private var state = AndroidPlatformNativeRuntimeDurableState(
            processEpoch = EPOCH,
            processStartedUnixMs = NOW,
            serviceGeneration = SERVICE_GENERATION,
            lifecycle = AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady,
            resourceRevision = 4,
            activeReceiptKey = null,
            observedOwner = initialOwner,
            updatedUnixMs = NOW + 1,
            externalWitnessID = "runtime:initial",
        )

        override fun activateProcess(
            processEpoch: AndroidPlatformNativeRuntimeProcessEpoch,
            nowUnixMs: Long,
            externalWitnessID: String,
        ) = AndroidPlatformNativeRuntimeActivation(state, 0, false)

        override fun attachService(
            identity: AndroidPlatformNativeRuntimeServiceIdentity,
            expectedRevision: Long,
            nowUnixMs: Long,
            externalWitnessID: String,
        ) = conflict<AndroidPlatformNativeRuntimeDurableState>()

        override fun publishForeground(
            identity: AndroidPlatformNativeRuntimeServiceIdentity,
            ready: Boolean,
            expectedRevision: Long,
            nowUnixMs: Long,
            externalWitnessID: String,
        ) = conflict<AndroidPlatformNativeRuntimeDurableState>()

        override fun register(
            claim: AndroidHostCommandEffectClaim,
            receipt: AndroidPlatformNativeRuntimeReceipt,
            expectedStableRevision: Long,
        ): AndroidPlatformNativeRuntimeStoreWriteResult<AndroidPlatformNativeRuntimeReceiptWrite> {
            if (
                expectedStableRevision != state.resourceRevision ||
                !state.stable ||
                state.lifecycle != AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady ||
                receipt.key.claimFingerprint != AndroidHostCommandEffectPolicy.claimFingerprint(claim)
            ) {
                return conflict()
            }
            val existing = receiptRows[receipt.key]
            if (existing != null) return replay(write(existing, changed = false))
            receiptRows[receipt.key] = receipt
            transitions += "${claim.kind.wireValue}:registered"
            val write = write(receipt, changed = true)
            return if (replayNextRegistration.also { replayNextRegistration = false }) {
                replay(write.copy(changed = false))
            } else {
                applied(write)
            }
        }

        override fun registerRecovery(
            claim: AndroidHostCommandEffectClaim,
            receipt: AndroidPlatformNativeRuntimeReceipt,
            expectedStableRevision: Long,
            recoveryAuthorization: AndroidPlatformNativeRuntimeRecoveryAuthorization,
        ): AndroidPlatformNativeRuntimeStoreWriteResult<AndroidPlatformNativeRuntimeReceiptWrite> {
            if (receipt.recoveryAuthorizationFingerprint != recoveryAuthorization.fingerprint()) {
                return conflict()
            }
            return register(claim, receipt, expectedStableRevision)
        }

        override fun beginDispatch(
            key: AndroidPlatformNativeRuntimeReceiptKey,
            expectedEvenRevision: Long,
            nowUnixMs: Long,
            externalWitnessID: String,
        ): AndroidPlatformNativeRuntimeStoreWriteResult<AndroidPlatformNativeRuntimeReceiptWrite> {
            val before = receiptRows[key]
            if (
                before?.phase != AndroidPlatformNativeRuntimeReceiptPhase.Registered ||
                expectedEvenRevision != state.resourceRevision ||
                !state.stable
            ) {
                return conflict()
            }
            val dispatching = before.copy(
                phase = AndroidPlatformNativeRuntimeReceiptPhase.Dispatching,
                resourceRevision = state.resourceRevision + 1,
                recordedUnixMs = nowUnixMs,
                externalWitnessID = externalWitnessID,
            )
            state = state.copy(
                resourceRevision = dispatching.resourceRevision,
                activeReceiptKey = key,
                updatedUnixMs = nowUnixMs,
                externalWitnessID = externalWitnessID,
            )
            receiptRows[key] = dispatching
            transitions += "${key.kind.wireValue}:dispatching"
            val write = write(dispatching, changed = true)
            return if (replayNextDispatch.also { replayNextDispatch = false }) {
                replay(write.copy(changed = false))
            } else {
                applied(write)
            }
        }

        override fun completeDispatch(
            key: AndroidPlatformNativeRuntimeReceiptKey,
            expectedOddRevision: Long,
            terminalReceipt: AndroidPlatformNativeRuntimeReceipt,
        ): AndroidPlatformNativeRuntimeStoreWriteResult<AndroidPlatformNativeRuntimeReceiptWrite> {
            val before = receiptRows[key]
            if (
                state.lifecycle != AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady ||
                state.activeReceiptKey != key ||
                state.resourceRevision != expectedOddRevision ||
                before?.phase != AndroidPlatformNativeRuntimeReceiptPhase.Dispatching ||
                terminalReceipt.key != key ||
                !terminalReceipt.phase.terminal ||
                terminalReceipt.resourceRevision != expectedOddRevision + 1
            ) {
                return conflict()
            }
            state = state.copy(
                resourceRevision = terminalReceipt.resourceRevision,
                activeReceiptKey = null,
                observedOwner = terminalReceipt.outcomeOwner,
                updatedUnixMs = terminalReceipt.recordedUnixMs,
                externalWitnessID = terminalReceipt.externalWitnessID,
            )
            receiptRows[key] = terminalReceipt
            transitions += "${key.kind.wireValue}:${terminalReceipt.phase.wireValue}"
            return applied(write(terminalReceipt, changed = true))
        }

        override fun retireService(
            identity: AndroidPlatformNativeRuntimeServiceIdentity,
            expectedRevision: Long,
            nowUnixMs: Long,
            externalWitnessID: String,
            detail: String,
        ): AndroidPlatformNativeRuntimeStoreWriteResult<AndroidPlatformNativeRuntimeDurableState> {
            if (identity != IDENTITY || expectedRevision != state.resourceRevision) return conflict()
            retireActive(detail, nowUnixMs, externalWitnessID)
            return applied(state)
        }

        fun retireActive(
            detail: String,
            nowUnixMs: Long = clock.incrementAndGet(),
            witness: String = "runtime:retired",
        ) {
            val active = state.activeReceiptKey
            val next = if (state.resourceRevision % 2L == 0L) {
                state.resourceRevision + 2
            } else {
                state.resourceRevision + 1
            }
            if (active != null) {
                val before = requireNotNull(receiptRows[active])
                receiptRows[active] = before.copy(
                    phase = AndroidPlatformNativeRuntimeReceiptPhase.RuntimeLost,
                    resourceRevision = next,
                    recordedUnixMs = nowUnixMs,
                    externalWitnessID = witness,
                    outcomeOwner = null,
                    detail = detail,
                )
                transitions += "${active.kind.wireValue}:runtime_lost"
            }
            state = state.copy(
                lifecycle = AndroidPlatformNativeRuntimeDurableLifecycle.Retired,
                resourceRevision = next,
                activeReceiptKey = null,
                observedOwner = null,
                updatedUnixMs = nowUnixMs,
                externalWitnessID = witness,
                detail = detail,
            )
        }

        fun forceStableOwner(owner: AndroidTunnelArtifactOwner?) {
            check(state.stable)
            state = state.copy(observedOwner = owner)
        }

        override fun readRuntime() = state

        override fun readReceipt(key: AndroidPlatformNativeRuntimeReceiptKey) = receiptRows[key]

        override fun readProof(
            key: AndroidPlatformNativeRuntimeReceiptKey,
        ): AndroidPlatformNativeRuntimeProofSnapshot? = receiptRows[key]
            ?.takeIf { it.phase.terminal }
            ?.let { receipt -> proof(state, receipt) }

        override fun readProof(
            claim: AndroidHostCommandEffectClaim,
        ): AndroidPlatformNativeRuntimeProofSnapshot? {
            val fingerprint = AndroidHostCommandEffectPolicy.claimFingerprint(claim)
            return receiptRows.values.singleOrNull { receipt ->
                receipt.key.effectID == claim.effectID &&
                    receipt.key.attempt == claim.attempt &&
                    receipt.key.claimFingerprint == fingerprint &&
                    receipt.key.kind == claim.kind
            }?.takeIf { it.phase.terminal }?.let { proof(state, it) }
        }

        override fun readRecoveryProof(
            authorization: AndroidPlatformNativeRuntimeRecoveryAuthorization,
            currentProcessEpoch: AndroidPlatformNativeRuntimeProcessEpoch,
        ): AndroidPlatformNativeRuntimeProofSnapshot? = recoveryProof?.takeIf { proof ->
            currentProcessEpoch == EPOCH &&
                proof.receipt.key.effectID == authorization.effectID &&
                proof.receipt.key.attempt == authorization.priorAttempt &&
                proof.receipt.key.claimFingerprint == authorization.priorClaimFingerprint &&
                proof.receipt.externalWitnessID == authorization.externalWitnessID &&
                proof.receipt.key.processEpoch != currentProcessEpoch &&
                state.stable &&
                state.observedOwner == null
        }

        override fun pruneTerminalReceipts(updatedBeforeUnixMs: Long): Int = 0

        private fun proof(
            current: AndroidPlatformNativeRuntimeDurableState,
            receipt: AndroidPlatformNativeRuntimeReceipt,
        ): AndroidPlatformNativeRuntimeProofSnapshot {
            val fence = AndroidPlatformNativeRuntimeCommitFence(
                receiptKey = receipt.key,
                receiptPhase = receipt.phase,
                receiptRecordedUnixMs = receipt.recordedUnixMs,
                processEpoch = current.processEpoch,
                serviceGeneration = current.serviceGeneration,
                runtimeLifecycle = current.lifecycle,
                resourceRevision = current.resourceRevision,
                runtimeUpdatedUnixMs = current.updatedUnixMs,
                externalWitnessID = receipt.externalWitnessID,
            )
            return AndroidPlatformNativeRuntimeProofSnapshot(current, receipt, fence)
        }

        private fun write(
            receipt: AndroidPlatformNativeRuntimeReceipt,
            changed: Boolean,
        ) = AndroidPlatformNativeRuntimeReceiptWrite(
            state = state,
            receipt = receipt,
            commitFence = receipt.takeIf { it.phase.terminal }?.let { proof(state, it).commitFence },
            changed = changed,
        )

        private fun <T> applied(value: T) =
            AndroidPlatformNativeRuntimeStoreWriteResult.Applied(value)

        private fun <T> replay(value: T) =
            AndroidPlatformNativeRuntimeStoreWriteResult.Replay(value)

        private fun <T> conflict(): AndroidPlatformNativeRuntimeStoreWriteResult<T> =
            AndroidPlatformNativeRuntimeStoreWriteResult.Conflict(state)
    }

    private class RecoveryResources : AndroidPlatformVpnServiceExactOwnerResources {
        val calls = mutableListOf<String>()
        private var owner: AndroidTunnelArtifactOwner? = null

        override fun snapshot(): AndroidPlatformVpnServiceResourceEvidence = owner?.let { current ->
            AndroidPlatformVpnServiceResourceEvidence(
                resourceRevision = 2,
                declaredOwner = current,
                commandOwner = current.sessionCursor.ref,
                monitorOwner = current.sessionCursor.ref,
                tunOwner = current.sessionCursor.ref,
                commandServerActive = true,
                runtimeMonitorActive = true,
                tunOpen = true,
                tunGeneration = 1L,
                networkMonitorRunning = true,
                networkReady = true,
            )
        } ?: AndroidPlatformVpnServiceResourceEvidence(
            resourceRevision = 0,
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

        override fun start(command: AndroidPlatformVpnServiceNativeCommand.Start, config: String) {
            calls += "start"
            owner = command.desiredOwner
        }

        override fun reload(command: AndroidPlatformVpnServiceNativeCommand.Reload, config: String) {
            calls += "reload"
            owner = command.desiredOwner
        }

        override fun rollback(command: AndroidPlatformVpnServiceNativeCommand.Rollback, config: String) {
            calls += "rollback"
            owner = command.restoredOwner
        }

        override fun release(owner: AndroidTunnelArtifactOwner) {
            calls += "release"
            this.owner = null
        }

        override fun abandon() {
            calls += "abandon"
            owner = null
        }
    }

    private fun startRequest(id: Int) = AndroidPlatformNativeEffectRequest.Start(
        claim(AndroidHostCommandEffectKind.StartNativeTunnel, id),
        APPLIED_CURSOR,
        APPLIED_ARTIFACT,
        PROFILE_ID,
        CLASH_PORT,
    )

    private fun reloadRequest(id: Int) = AndroidPlatformNativeEffectRequest.Reload(
        claim(AndroidHostCommandEffectKind.ReloadNativeTunnel, id),
        APPLIED_CURSOR,
        APPLIED_ARTIFACT,
        DESIRED_CURSOR,
        DESIRED_ARTIFACT,
        PROFILE_ID,
        CLASH_PORT,
    )

    private fun rollbackRequest(id: Int) = AndroidPlatformNativeEffectRequest.Rollback(
        claim(AndroidHostCommandEffectKind.RollbackNativeTunnel, id),
        DESIRED_CURSOR,
        DESIRED_ARTIFACT,
        APPLIED_CURSOR,
        APPLIED_ARTIFACT,
        PROFILE_ID,
        CLASH_PORT,
    )

    private fun stopRequest(id: Int) = AndroidPlatformNativeEffectRequest.Stop(
        claim(AndroidHostCommandEffectKind.StopNativeTunnel, id),
        APPLIED_OWNER,
        STOPPED_CURSOR,
    )

    private fun cleanupRequest(id: Int) = AndroidPlatformNativeEffectRequest.Cleanup(
        claim(AndroidHostCommandEffectKind.CleanupSupersededTunnel, id),
        APPLIED_OWNER,
        STOPPED_CURSOR,
    )

    private fun claim(kind: AndroidHostCommandEffectKind, id: Int) =
        AndroidHostCommandEffectClaim(
            effectID = "e1:${id.toString(16).padStart(32, '0')}",
            ordinal = id.toLong(),
            commandRef = COMMAND_REF,
            kind = kind,
            attempt = 1,
            leaseOwner = EPOCH.leaseOwner(),
            leaseUntilUnixMs = NOW + 10_000,
            targetSession = null,
            desiredSession = null,
            desiredArtifact = null,
            appliedArtifact = null,
            cleanupTarget = null,
        )

    private fun recoveryAuthorization(effectID: String) =
        AndroidPlatformNativeRuntimeRecoveryAuthorization(
            effectID = effectID,
            priorAttempt = 1,
            priorClaimFingerprint = "sha256:${"8".repeat(64)}",
            priorFenceFingerprint = "sha256:${"9".repeat(64)}",
            externalWitnessID = "receipt:prior-runtime-lost",
        )

    private fun recoveryProof(
        store: FakeProofStore,
        authorization: AndroidPlatformNativeRuntimeRecoveryAuthorization,
        kind: AndroidHostCommandEffectKind,
    ): AndroidPlatformNativeRuntimeProofSnapshot {
        val oldEpoch = AndroidPlatformNativeRuntimeProcessEpoch("pe1:${"f".repeat(64)}")
        val receipt = AndroidPlatformNativeRuntimeReceipt(
            key = AndroidPlatformNativeRuntimeReceiptKey(
                effectID = authorization.effectID,
                attempt = authorization.priorAttempt,
                claimFingerprint = authorization.priorClaimFingerprint,
                kind = kind,
                processEpoch = oldEpoch,
                serviceGeneration = 3,
            ),
            phase = AndroidPlatformNativeRuntimeReceiptPhase.RuntimeLost,
            resourceRevision = 6,
            recordedUnixMs = NOW + 20,
            externalWitnessID = authorization.externalWitnessID,
            detail = "old native process was lost",
        )
        val current = requireNotNull(store.readRuntime())
        val fence = AndroidPlatformNativeRuntimeCommitFence(
            receiptKey = receipt.key,
            receiptPhase = receipt.phase,
            receiptRecordedUnixMs = receipt.recordedUnixMs,
            processEpoch = current.processEpoch,
            serviceGeneration = current.serviceGeneration,
            runtimeLifecycle = current.lifecycle,
            resourceRevision = current.resourceRevision,
            runtimeUpdatedUnixMs = current.updatedUnixMs.coerceAtLeast(receipt.recordedUnixMs),
            externalWitnessID = receipt.externalWitnessID,
        )
        val aligned = current.copy(updatedUnixMs = fence.runtimeUpdatedUnixMs)
        return AndroidPlatformNativeRuntimeProofSnapshot(aligned, receipt, fence)
    }

    private companion object {
        const val NOW = 61_000_000L
        const val SERVICE_GENERATION = 7L
        const val PROFILE_ID = "receipt-profile"
        const val CLASH_PORT = 7890
        val EPOCH = AndroidPlatformNativeRuntimeProcessEpoch("pe1:${"a".repeat(64)}")
        val IDENTITY = AndroidPlatformNativeRuntimeServiceIdentity(EPOCH, SERVICE_GENERATION)
        val REF = AndroidTunnelSessionRef("1".repeat(64), 1)
        val STOP_REF = AndroidTunnelSessionRef("2".repeat(64), 2)
        val APPLIED_CURSOR = AndroidTunnelSessionCursor(REF, 1, NOW)
        val DESIRED_CURSOR = AndroidTunnelSessionCursor(REF, 2, NOW + 1)
        val STOPPED_CURSOR = AndroidTunnelSessionCursor(STOP_REF, 1, NOW + 2)
        val APPLIED_DESCRIPTOR = descriptor("{\"revision\":1}", 1)
        val DESIRED_DESCRIPTOR = descriptor("{\"revision\":2}", 2)
        val APPLIED_OWNER = AndroidTunnelArtifactOwner(APPLIED_CURSOR, APPLIED_DESCRIPTOR)
        val DESIRED_OWNER = AndroidTunnelArtifactOwner(DESIRED_CURSOR, DESIRED_DESCRIPTOR)
        val APPLIED_ARTIFACT = artifact("{\"revision\":1}", APPLIED_DESCRIPTOR)
        val DESIRED_ARTIFACT = artifact("{\"revision\":2}", DESIRED_DESCRIPTOR)
        val COMMAND_REF = AndroidHostCommandRef(
            logicalID = "cmd-native-receipt",
            operation = AndroidHostCommandOperation.StartTunnel,
            payloadFingerprint = "sha256:${"b".repeat(64)}",
            createdUnixMs = NOW,
            expiresUnixMs = NOW + 20_000,
        )

        fun descriptor(config: String, generation: Long): AndroidTunnelArtifactDescriptor {
            val bytes = config.toByteArray(StandardCharsets.UTF_8)
            val hash = MessageDigest.getInstance("SHA-256")
                .digest(bytes)
                .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) }
            return AndroidTunnelArtifactDescriptor(
                AndroidTunnelArtifactContentIdentity(hash, bytes.size.toLong()),
                AndroidTunnelArtifactProvenance(
                    AndroidCoreStateVersion("s1:${"c".repeat(32)}", generation),
                    smartRouting = generation > 1,
                ),
            )
        }

        fun artifact(config: String, descriptor: AndroidTunnelArtifactDescriptor) =
            AndroidPlatformNativeArtifact(descriptor, config.toByteArray(StandardCharsets.UTF_8))
    }
}
