package app.netpilot.android

import java.util.concurrent.Executors
import java.util.concurrent.atomic.AtomicInteger
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotSame
import org.junit.Assert.assertNull
import org.junit.Assert.assertSame
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidPlatformNativeRuntimeProductionWiringTest {
    @Test
    fun `process composition activates native epoch before recovery and reset does not rotate it`() {
        val epoch = epoch()
        val store = FakeProofStore()
        val queued = QueuedProcessOutboxExecution()
        val configuration = nativeConfiguration(epoch)
        val recoveryFactoryCalls = AtomicInteger()
        val recoverySchedulers = mutableListOf<AndroidPlatformDurableRecoveryWakeScheduler>()
        val suppliedTopologies =
            mutableListOf<AndroidPlatformNativeRuntimeTopologyObservationPort>()
        val builder = AndroidPlatformStateProcessCompositionBuilder<String>(
            storeFactory = AndroidPlatformStateProcessStoreFactory {
                AndroidPlatformStateProcessStoreHandle(store)
            },
            asyncFactory = AndroidPlatformStateProcessAsyncFactory {
                val outboxOwner = AndroidPlatformStateProcessOutboxExecutionOwner(
                    claimExecution = queued,
                    reconciliationExecution = queued,
                    deadlines = PassiveProcessOutboxDeadlines(),
                )
                AndroidPlatformStateProcessAsyncHandle(
                    outboxExecutionOwner = outboxOwner,
                    delayedRetryTimer = AndroidPlatformDelayedOutboxTimer { _, _ -> },
                    closeAction = {},
                )
            },
            handlerFactoryProvider = AndroidPlatformDurableHostOutboxHandlerFactoryProvider {
                    permissionFactory,
                    _,
                    nativeTopology,
                ->
                suppliedTopologies += nativeTopology
                AndroidPlatformDurableOutboxHandlerFactory { repository, scheduler ->
                    val permission = permissionFactory.create(repository, scheduler)
                    val ordinary = AndroidPlatformOutboxClaimHandler { _, _ -> }
                    AndroidHostCommandEffectKind.entries.associateWith { kind ->
                        if (kind == AndroidHostCommandEffectKind.RequestVpnPermission) {
                            permission
                        } else {
                            ordinary
                        }
                    }
                }
            },
            recoveryWakeSchedulerFactory =
                AndroidPlatformStateProcessRecoveryWakeSchedulerFactory {
                    recoveryFactoryCalls.incrementAndGet()
                    object : AndroidPlatformDurableRecoveryWakeScheduler {
                        override fun arm(request: AndroidPlatformDurableRecoveryWakeArmRequest) = Unit
                    }.also(recoverySchedulers::add)
                },
            permissionThreadHandoffFactory = {
                AndroidPlatformOutboxThreadHandoff { action -> action() }
            },
            clock = { NOW },
            leaseOwner = "fallback-owner",
            claimLeasePolicy = AndroidPlatformOutboxClaimLeasePolicy.fixed(1_000),
            nativeRuntimeConfiguration = configuration,
        )
        val runtime = AndroidPlatformStateProcessRuntime(builder::build)

        val first = runtime.acquire("activity")
        val repeated = runtime.acquire("service-retry")
        val serviceLease = AndroidVpnServiceOwnerLease(generation = 7)
        val commandExecutor = Executors.newSingleThreadExecutor()
        val capability = AndroidPlatformVpnServiceBoundCapability.bind(
            processComposition = first,
            ownerLease = serviceLease,
            commandTaskExecutorFactory = { commandExecutor },
            clock = { NOW },
            witnessFactory = { stage -> "capability:$stage" },
        )
        runtime.resetForTests()
        val second = runtime.acquire("service")
        capability.shutdownCommandTaskExecutor()
        runtime.closeForTests()
        runtime.closeForTests()

        assertSame(first, repeated)
        assertNotSame(first, second)
        assertSame(first, capability.processComposition)
        assertSame(first.nativeRuntimeProofStore, capability.nativeRuntimeProofStore)
        assertSame(first.durableRecoveryWakeScheduler, capability.recoveryWakeScheduler)
        assertEquals(first.nativeRuntimeProcessEpoch, capability.processEpoch)
        assertEquals(serviceLease, capability.ownerLease)
        assertEquals(serviceLease.generation, capability.serviceIdentity.serviceGeneration)
        assertTrue(capability.isExactBinding(first, serviceLease))
        assertFalse(capability.isExactBinding(first, AndroidVpnServiceOwnerLease(8)))
        assertFalse(capability.isExactBinding(second, serviceLease))
        assertTrue(commandExecutor.isShutdown)
        assertEquals(2, recoveryFactoryCalls.get())
        assertEquals(2, recoverySchedulers.size)
        assertSame(recoverySchedulers[0], first.durableRecoveryWakeScheduler)
        assertSame(recoverySchedulers[1], second.durableRecoveryWakeScheduler)
        assertNotSame(first.durableRecoveryWakeScheduler, second.durableRecoveryWakeScheduler)
        assertSame(store, first.nativeRuntimeProofStore)
        assertSame(store, second.nativeRuntimeProofStore)
        assertEquals(2, store.activations.size)
        assertSame(store.activations[0], first.nativeRuntimeActivation)
        assertSame(first.nativeRuntimeActivation, repeated.nativeRuntimeActivation)
        assertSame(store.activations[1], second.nativeRuntimeActivation)
        assertTrue(requireNotNull(first.nativeRuntimeActivation).changed)
        assertNull(requireNotNull(first.nativeRuntimeActivation).previousState)
        // Reset rebuilt the composition, not the Linux process. Its retained activation must never
        // be represented as a new process replacing an externally captured predecessor.
        assertFalse(requireNotNull(second.nativeRuntimeActivation).changed)
        assertEquals(
            requireNotNull(first.nativeRuntimeActivation).state,
            requireNotNull(second.nativeRuntimeActivation).previousState,
        )
        assertEquals(epoch, first.nativeRuntimeProcessEpoch)
        assertEquals(epoch, second.nativeRuntimeProcessEpoch)
        assertEquals(2, suppliedTopologies.size)
        assertTrue(
            suppliedTopologies.all {
                it.observe() is AndroidPlatformNativeRuntimeTopologyObservation.ExactNoOwner
            },
        )
        // Each process graph activates its native epoch before publishing one immutable Authority
        // snapshot; the remaining process-start scans share that Repository snapshot.
        assertEquals(
            listOf(
                "activate",
                "load",
                "activate",
                "load",
            ),
            store.events,
        )
        // Each construction scheduled one reconciliation only after its synchronous Ready scan.
        assertEquals(2, queued.tasks.size)
    }

    private class QueuedProcessOutboxExecution : AndroidPlatformProcessOutboxExecutionLanePort {
        val tasks = mutableListOf<AndroidBoundedAsyncTask>()

        override fun execute(task: AndroidBoundedAsyncTask) {
            tasks += task
        }

        override fun remove(task: AndroidBoundedAsyncTask): Boolean = tasks.remove(task)

        override fun recoverAfterNeverStartedTask(
            task: AndroidBoundedAsyncTask,
        ): AndroidBoundedAsyncRecoveryResult = AndroidBoundedAsyncRecoveryResult.NotRunning

        override fun recoverAfterUnresponsiveTask(
            task: AndroidBoundedAsyncTask,
        ): AndroidBoundedAsyncRecoveryResult = AndroidBoundedAsyncRecoveryResult.NotRunning

        override fun taskFinished(task: AndroidBoundedAsyncTask) = Unit

        override fun shutdownNow(): List<Runnable> = tasks.toList().also { tasks.clear() }

        override fun awaitTermination(timeoutMs: Long): Boolean = true
    }

    private class PassiveProcessOutboxDeadlines : AndroidPlatformProcessOutboxDeadlinePort {
        override fun schedule(
            delayMs: Long,
            action: () -> Unit,
        ): AndroidBoundedDeadlineHandle = object : AndroidBoundedDeadlineHandle {
            override fun cancelAndAwait(timeoutMs: Long): Boolean = true
        }

        override fun shutdownNow() = Unit

        override fun awaitTermination(timeoutMs: Long): Boolean = true
    }

    @Test
    fun `process bootstrap activates and republishes the exact proof Store with one stable epoch`() {
        val identity = AndroidPlatformNativeRuntimeProcessIdentity {
            ByteArray(it) { index -> (index + 1).toByte() }
        }
        val epoch = identity.epoch()
        val configuration = nativeConfiguration(epoch)
        val bootstrap = AndroidPlatformStateProcessNativeRuntimeBootstrap(configuration) { NOW }
        val firstStore = FakeProofStore()
        val first = bootstrap.activate(
            AndroidPlatformStateProcessStoreHandle(firstStore),
        )

        // A composition reset may replace every owned graph/Store object, but not process identity.
        val secondStore = FakeProofStore()
        val second = bootstrap.activate(
            AndroidPlatformStateProcessStoreHandle(secondStore),
        )

        assertSame(firstStore, first.proofStore)
        assertSame(secondStore, second.proofStore)
        assertSame(firstStore.activations.single(), first.activation)
        assertSame(secondStore.activations.single(), second.activation)
        assertSame(epoch, first.processEpoch)
        assertSame(epoch, second.processEpoch)
        assertSame(epoch, identity.epoch())
        assertEquals(epoch.leaseOwner(), first.processEpoch.leaseOwner())
        assertTrue(
            first.topologyObservationPort.observe() is
                AndroidPlatformNativeRuntimeTopologyObservation.ExactNoOwner,
        )
        assertTrue(
            second.topologyObservationPort.observe() is
                AndroidPlatformNativeRuntimeTopologyObservation.ExactNoOwner,
        )
        assertEquals(listOf("activate"), firstStore.events)
        assertEquals(listOf("activate"), secondStore.events)
    }

    @Test
    fun `bootstrap retains the returned predecessor without a later proof Store read`() {
        val oldEpoch = AndroidPlatformNativeRuntimeProcessEpoch("pe1:${"8".repeat(64)}")
        val oldState = AndroidPlatformNativeRuntimeDurableState(
            processEpoch = oldEpoch,
            processStartedUnixMs = NOW - 20,
            serviceGeneration = null,
            lifecycle = AndroidPlatformNativeRuntimeDurableLifecycle.Detached,
            resourceRevision = 12,
            activeReceiptKey = null,
            observedOwner = null,
            updatedUnixMs = NOW - 10,
            externalWitnessID = "test-process:original-passive-row",
        )
        val store = FakeProofStore(initialRuntime = oldState)
        val unreadableProofPort = object : AndroidPlatformNativeRuntimeProofStore by store {
            override fun readRuntime(): AndroidPlatformNativeRuntimeDurableState? =
                error("bootstrap must retain activateProcess result instead of reading a predecessor")
        }
        val boundary = AndroidPlatformStateProcessNativeRuntimeBootstrap(
            nativeConfiguration(epoch()),
        ) { NOW }.activate(
            AndroidPlatformStateProcessStoreHandle(store, unreadableProofPort),
        )

        val returned = store.activations.single()
        assertSame(returned, boundary.activation)
        assertSame(oldState, requireNotNull(boundary.activation).previousState)
        assertEquals(epoch(), requireNotNull(boundary.activation).state.processEpoch)
        assertTrue(requireNotNull(boundary.activation).changed)
        assertEquals(listOf("activate"), store.events)
    }

    @Test
    fun `legacy activation construction omits provenance and same epoch replay is not fresh`() {
        val store = FakeProofStore()
        val bootstrap = AndroidPlatformStateProcessNativeRuntimeBootstrap(
            nativeConfiguration(epoch()),
        ) { NOW }
        val first = bootstrap.activate(AndroidPlatformStateProcessStoreHandle(store))
        val replay = bootstrap.activate(AndroidPlatformStateProcessStoreHandle(store))
        val firstResult = requireNotNull(first.activation)
        val replayResult = requireNotNull(replay.activation)

        assertTrue(firstResult.changed)
        assertFalse(replayResult.changed)
        assertSame(firstResult.state, replayResult.state)
        assertSame(firstResult.state, replayResult.previousState)
        assertNull(AndroidPlatformNativeRuntimeActivation(firstResult.state, 0, true).previousState)
        assertEquals(0, replayResult.runtimeLostReceipts)
    }

    @Test
    fun `Service ledger attaches foregrounds retires and fences a stale generation`() {
        val epoch = epoch()
        val store = FakeProofStore().also {
            it.activateProcess(epoch, NOW, "test-process:activation")
        }
        var now = NOW + 1
        val first = AndroidPlatformVpnServiceNativeRuntimeLedgerCoordinator(
            identity = AndroidPlatformNativeRuntimeServiceIdentity(epoch, 1),
            store = store,
            clock = { now++ },
            witnessFactory = { stage -> "test-service:1:$stage" },
        )

        assertEquals(AndroidPlatformNativeRuntimeDurableLifecycle.Attached, first.attach().lifecycle)
        assertEquals(
            AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady,
            first.publishForegroundReady().lifecycle,
        )
        // Repeated Android start callbacks replay locally and cannot rotate the generation/revision.
        val readyRevision = requireNotNull(store.readRuntime()).resourceRevision
        assertEquals(readyRevision, first.attach().resourceRevision)
        assertEquals(readyRevision, first.publishForegroundReady().resourceRevision)
        assertTrue(first.retire("服务已替换".repeat(200)))
        assertTrue(requireNotNull(store.readRuntime()?.detail).toByteArray().size <= 512)
        assertTrue(first.retire("duplicate callback"))

        val second = AndroidPlatformVpnServiceNativeRuntimeLedgerCoordinator(
            identity = AndroidPlatformNativeRuntimeServiceIdentity(epoch, 2),
            store = store,
            clock = { now++ },
            witnessFactory = { stage -> "test-service:2:$stage" },
        )
        assertTrue(runCatching { second.attach() }.isFailure)
        assertEquals(
            AndroidPlatformNativeRuntimeDurableLifecycle.Detached,
            first.confirmResourcesAbandoned().lifecycle,
        )
        second.attach()

        assertFalse(first.retire("late destruction"))
        assertEquals(2L, store.readRuntime()?.serviceGeneration)
        assertEquals(
            listOf(
                "activate",
                "attach:1",
                "foreground:1:true",
                "retire:1",
                "confirm-abandoned:1",
                "attach:2",
            ),
            store.events,
        )
    }

    @Test
    fun `Service cleanup confirmation re-reads an exact Detached successor after uncertain write`() {
        val epoch = epoch()
        val store = FakeProofStore(throwAfterAbandonmentConfirmationOnce = true).also {
            it.activateProcess(epoch, NOW, "test-process:activation")
        }
        var now = NOW + 1
        val ledger = AndroidPlatformVpnServiceNativeRuntimeLedgerCoordinator(
            identity = AndroidPlatformNativeRuntimeServiceIdentity(epoch, 1),
            store = store,
            clock = { now++ },
            witnessFactory = { stage -> "test-service:1:$stage" },
        )
        ledger.attach()
        assertTrue(ledger.retire("cleanup"))

        assertTrue(runCatching { ledger.confirmResourcesAbandoned() }.isFailure)
        assertEquals(
            AndroidPlatformNativeRuntimeDurableLifecycle.Detached,
            store.readRuntime()?.lifecycle,
        )

        assertEquals(
            AndroidPlatformNativeRuntimeDurableLifecycle.Detached,
            ledger.confirmResourcesAbandoned().lifecycle,
        )
        assertEquals(1, store.events.count { it == "confirm-abandoned:1" })
    }

    @Test
    fun `uncertain Service attach is compensatable and cannot strand Attached state`() {
        val epoch = epoch()
        val store = FakeProofStore(throwAfterAttachOnce = true).also {
            it.activateProcess(epoch, NOW, "test-process:activation")
        }
        var now = NOW + 1
        val ledger = AndroidPlatformVpnServiceNativeRuntimeLedgerCoordinator(
            identity = AndroidPlatformNativeRuntimeServiceIdentity(epoch, 1),
            store = store,
            clock = { now++ },
            witnessFactory = { stage -> "test-service:1:$stage" },
        )
        val cleanup = AndroidVpnServiceDurableLogicalCleanupTracker().also {
            // Production marks this before invoking the write-uncertain Store call.
            it.markLedgerAttached()
        }

        assertTrue(runCatching { ledger.attach() }.isFailure)
        assertEquals(
            AndroidPlatformNativeRuntimeDurableLifecycle.Attached,
            store.readRuntime()?.lifecycle,
        )
        val retired = cleanup.attempt(
            retireLedger = { assertTrue(ledger.retire("uncertain attach cleanup")) },
            stopForeground = { true },
        )

        assertTrue(retired.failures.isEmpty())
        assertFalse(retired.ledgerRetirementPending)
        assertEquals(
            AndroidPlatformNativeRuntimeDurableLifecycle.Retired,
            store.readRuntime()?.lifecycle,
        )
        assertEquals(
            AndroidPlatformNativeRuntimeDurableLifecycle.Detached,
            ledger.confirmResourcesAbandoned().lifecycle,
        )
    }

    @Test
    fun `uncertain cleanup confirmation accepts a later Service generation as successor proof`() {
        val epoch = epoch()
        val store = FakeProofStore(throwAfterAbandonmentConfirmationOnce = true).also {
            it.activateProcess(epoch, NOW, "test-process:activation")
        }
        var now = NOW + 1
        val first = AndroidPlatformVpnServiceNativeRuntimeLedgerCoordinator(
            identity = AndroidPlatformNativeRuntimeServiceIdentity(epoch, 1),
            store = store,
            clock = { now++ },
            witnessFactory = { stage -> "test-service:1:$stage" },
        )
        first.attach()
        first.retire("cleanup")
        assertTrue(runCatching { first.confirmResourcesAbandoned() }.isFailure)
        val second = AndroidPlatformVpnServiceNativeRuntimeLedgerCoordinator(
            identity = AndroidPlatformNativeRuntimeServiceIdentity(epoch, 2),
            store = store,
            clock = { now++ },
            witnessFactory = { stage -> "test-service:2:$stage" },
        )
        second.attach()

        val successor = first.confirmResourcesAbandoned()

        assertEquals(2L, successor.serviceGeneration)
        assertEquals(AndroidPlatformNativeRuntimeDurableLifecycle.Attached, successor.lifecycle)
    }

    @Test
    fun `cleanup confirmation rejects a Detached successor with mismatched timestamp`() {
        val epoch = epoch()
        val store = FakeProofStore(confirmationTimestampOffsetMs = 1).also {
            it.activateProcess(epoch, NOW, "test-process:activation")
        }
        var now = NOW + 1
        val ledger = AndroidPlatformVpnServiceNativeRuntimeLedgerCoordinator(
            identity = AndroidPlatformNativeRuntimeServiceIdentity(epoch, 1),
            store = store,
            clock = { now++ },
            witnessFactory = { stage -> "test-service:1:$stage" },
        )
        ledger.attach()
        ledger.retire("cleanup")

        assertTrue(runCatching { ledger.confirmResourcesAbandoned() }.isFailure)
        assertTrue(runCatching { ledger.confirmResourcesAbandoned() }.isFailure)
    }

    @Test
    fun `native authoritative adapter preserves kind evidence and every narrow disposition`() {
        val start = request(AndroidHostCommandEffectKind.StartNativeTunnel)
        val restoreStart = request(
            AndroidHostCommandEffectKind.StartNativeTunnel,
            operation = AndroidHostCommandOperation.RestoreNativeRuntime,
        )
        val cleanup = request(AndroidHostCommandEffectKind.CleanupSupersededTunnel)
        val owner = AndroidTunnelArtifactOwner(DESIRED, ARTIFACT)

        fun map(
            request: AndroidPlatformOutboxObservationRequest,
            result: AndroidPlatformNativeRuntimeProofObservation,
        ) = AndroidPlatformNativeRuntimeStoreAuthoritativeObservationPort { result }.observe(request)

        val appliedStart = map(
            start,
            AndroidPlatformNativeRuntimeProofObservation.Applied("native-proof:applied", owner),
        ) as AndroidPlatformOutboxAuthoritativeObservation.Applied
        val appliedCleanup = map(
            cleanup,
            AndroidPlatformNativeRuntimeProofObservation.Applied(
                "native-proof:cleanup",
                observedOwner = null,
                releasedOwner = owner,
            ),
        ) as AndroidPlatformOutboxAuthoritativeObservation.Applied
        val failed = map(
            start,
            AndroidPlatformNativeRuntimeProofObservation.Failed(
                externalWitnessID = "native-proof:failed",
                detail = "native apply failed",
                observedOwner = null,
                nativeOwnerObservation =
                    AndroidHostCommandNativeOwnerObservation.DesiredOwnerNotApplied,
            ),
        )
        val notObserved = map(
            start,
            AndroidPlatformNativeRuntimeProofObservation.NotObserved(
                "native-proof:not-observed",
                null,
            ),
        )
        val runtimeLost = AndroidPlatformNativeRuntimeProofObservation.RuntimeLost(
            externalWitnessID = "native-proof:runtime-lost",
            detail = "native process disappeared",
            expectedOwnerBefore = null,
            desiredOwner = owner,
        )
        val startFence = supersededProcessFence(start, runtimeLost.externalWitnessID)
        val restoreFence = supersededProcessFence(restoreStart, runtimeLost.externalWitnessID)
        val unknown = map(
            start,
            AndroidPlatformNativeRuntimeProofObservation.Unknown(
                "native-proof:unknown",
                "native evidence is racing",
            ),
        )

        assertEquals(ARTIFACT, appliedStart.desiredArtifact)
        assertEquals(null, appliedStart.cleanupTarget)
        assertEquals(CLEANUP, appliedCleanup.cleanupTarget)
        assertEquals(null, appliedCleanup.desiredArtifact)
        assertTrue(failed is AndroidPlatformOutboxAuthoritativeObservation.FailedTerminal)
        assertTrue(notObserved is AndroidPlatformOutboxAuthoritativeObservation.NotApplied)
        assertEquals(
            AndroidPlatformOutboxAuthoritativeObservation.RuntimeLost(
                externalWitnessID = runtimeLost.externalWitnessID,
                detail = runtimeLost.detail,
            ),
            map(start, runtimeLost),
        )
        assertEquals(
            AndroidPlatformOutboxAuthoritativeObservation.FailedTerminal(
                externalWitnessID = runtimeLost.externalWitnessID,
                detail = runtimeLost.detail,
                nativeOwnerObservation = AndroidHostCommandNativeOwnerObservation.DesiredOwnerNotApplied,
                nativeRuntimeFence = startFence,
            ),
            map(start, runtimeLost.copy(commitFence = startFence)),
        )
        assertEquals(
            AndroidPlatformOutboxAuthoritativeObservation.RuntimeLost(
                externalWitnessID = runtimeLost.externalWitnessID,
                detail = runtimeLost.detail,
                nativeRuntimeFence = restoreFence,
            ),
            map(restoreStart, runtimeLost.copy(commitFence = restoreFence)),
        )
        assertTrue(unknown is AndroidPlatformOutboxAuthoritativeObservation.StillUnknown)
    }

    @Test
    fun `native observer reports a durable settlement race instead of inventing an absent receipt`() {
        val processEpoch = epoch()
        val store = FakeProofStore().also {
            it.activateProcess(processEpoch, NOW, "test-process:activation")
        }
        val observer = AndroidPlatformNativeRuntimeStoreObserver(
            store = store,
            liveSnapshot = AndroidPlatformNativeRuntimeLiveSnapshotAdapter(
                currentProcessEpoch = processEpoch,
                store = store,
                resourceEvidence = AndroidPlatformNativeRuntimeResourceEvidenceProvider { null },
                nativeWorker = CleanNativeWorker,
                timeSource = AndroidPlatformNativeRuntimeReceiptTimeSource { NOW + 1 },
                witnessFactory = AndroidPlatformNativeRuntimeLiveWitnessFactory { stage ->
                    "test-process:$stage"
                },
            ),
        )

        val result = observer.observe(request(AndroidHostCommandEffectKind.StartNativeTunnel))

        val unknown = result as AndroidPlatformNativeRuntimeProofObservation.Unknown
        assertEquals("native-proof:receipt-in-flight", unknown.externalWitnessID)
        assertEquals(
            "native receipt settlement raced another durable state transition; retrying observation",
            unknown.detail,
        )
    }

    private fun supersededProcessFence(
        request: AndroidPlatformOutboxObservationRequest,
        witness: String,
    ): AndroidPlatformNativeRuntimeCommitFence {
        val effect = request.effect
        val claim = AndroidHostCommandEffectClaim(
            effectID = effect.effectID,
            ordinal = effect.ordinal,
            commandRef = effect.commandRef,
            kind = effect.kind,
            attempt = effect.attempt,
            leaseOwner = requireNotNull(effect.leaseOwner),
            leaseUntilUnixMs = requireNotNull(effect.leaseUntilUnixMs),
            targetSession = effect.targetSession,
            desiredSession = effect.desiredSession,
            desiredArtifact = effect.desiredArtifact,
            appliedArtifact = effect.appliedArtifact,
            cleanupTarget = effect.cleanupTarget,
        )
        return AndroidPlatformNativeRuntimeCommitFence(
            receiptKey = AndroidPlatformNativeRuntimeReceiptKey.forClaim(
                claim,
                AndroidPlatformNativeRuntimeProcessEpoch.fromLeaseOwner(claim.leaseOwner),
                serviceGeneration = 7,
            ),
            receiptPhase = AndroidPlatformNativeRuntimeReceiptPhase.RuntimeLost,
            receiptRecordedUnixMs = request.nowUnixMs,
            processEpoch = AndroidPlatformNativeRuntimeProcessEpoch("pe1:${"a".repeat(64)}"),
            serviceGeneration = null,
            runtimeLifecycle = AndroidPlatformNativeRuntimeDurableLifecycle.Detached,
            resourceRevision = 4,
            runtimeUpdatedUnixMs = request.nowUnixMs,
            externalWitnessID = witness,
        )
    }

    private fun request(
        kind: AndroidHostCommandEffectKind,
        operation: AndroidHostCommandOperation? = null,
    ): AndroidPlatformOutboxObservationRequest {
        val commandRef = AndroidHostCommandRef(
            logicalID = "m1:${NOW - 10}:${NOW + 10_000}:${"1".repeat(32)}",
            operation = operation ?: if (
                kind == AndroidHostCommandEffectKind.CleanupSupersededTunnel
            ) {
                AndroidHostCommandOperation.StopTunnel
            } else {
                AndroidHostCommandOperation.StartTunnel
            },
            payloadFingerprint = "sha256:${"2".repeat(64)}",
            createdUnixMs = NOW - 10,
            expiresUnixMs = NOW + 10_000,
        )
        val effect = AndroidHostCommandEffect(
            effectID = "e1:${"3".repeat(32)}",
            ordinal = 1,
            commandRef = commandRef,
            kind = kind,
            state = AndroidHostCommandEffectState.Unknown,
            attempt = 1,
            leaseOwner = epoch().leaseOwner(),
            leaseUntilUnixMs = NOW,
            targetSession = CLEANUP.takeIf {
                kind == AndroidHostCommandEffectKind.CleanupSupersededTunnel
            },
            desiredSession = DESIRED.takeIf {
                kind == AndroidHostCommandEffectKind.StartNativeTunnel
            },
            desiredArtifact = ARTIFACT.takeIf {
                kind == AndroidHostCommandEffectKind.StartNativeTunnel
            },
            appliedArtifact = ARTIFACT.takeIf {
                kind == AndroidHostCommandEffectKind.CleanupSupersededTunnel
            },
            cleanupTarget = CLEANUP.takeIf {
                kind == AndroidHostCommandEffectKind.CleanupSupersededTunnel
            },
            createdUnixMs = NOW - 5,
            updatedUnixMs = NOW,
            terminalUnixMs = null,
            detail = "retained for direct adapter test",
            lastProof = null,
        )
        return AndroidPlatformOutboxObservationRequest(
            authority = EMPTY_AUTHORITY,
            effect = effect,
            reason = AndroidPlatformOutboxObservationReason.ResolveUnknown,
            nowUnixMs = NOW + 1,
        )
    }

    private class FakeProofStore(
        private val throwAfterAbandonmentConfirmationOnce: Boolean = false,
        private val throwAfterAttachOnce: Boolean = false,
        private val confirmationTimestampOffsetMs: Long = 0,
        initialRuntime: AndroidPlatformNativeRuntimeDurableState? = null,
    ) : AndroidPlatformStateStore, AndroidPlatformNativeRuntimeProofStore {
        val events = mutableListOf<String>()
        val activations = mutableListOf<AndroidPlatformNativeRuntimeActivation>()
        private var runtime: AndroidPlatformNativeRuntimeDurableState? = initialRuntime
        private var abandonmentConfirmationThrown = false
        private var attachThrown = false
        private var failNextRuntimeRead = false

        override fun activateProcess(
            processEpoch: AndroidPlatformNativeRuntimeProcessEpoch,
            nowUnixMs: Long,
            externalWitnessID: String,
        ): AndroidPlatformNativeRuntimeActivation {
            events += "activate"
            val existing = runtime
            if (existing?.processEpoch == processEpoch) {
                return AndroidPlatformNativeRuntimeActivation(
                    existing,
                    0,
                    false,
                    previousState = existing,
                ).also(activations::add)
            }
            val next = AndroidPlatformNativeRuntimeDurableState(
                processEpoch = processEpoch,
                processStartedUnixMs = nowUnixMs,
                serviceGeneration = null,
                lifecycle = AndroidPlatformNativeRuntimeDurableLifecycle.Detached,
                resourceRevision = 0,
                activeReceiptKey = null,
                observedOwner = null,
                updatedUnixMs = nowUnixMs,
                externalWitnessID = externalWitnessID,
            )
            runtime = next
            return AndroidPlatformNativeRuntimeActivation(
                next,
                0,
                true,
                previousState = existing,
            ).also(activations::add)
        }

        override fun attachService(
            identity: AndroidPlatformNativeRuntimeServiceIdentity,
            expectedRevision: Long,
            nowUnixMs: Long,
            externalWitnessID: String,
        ): AndroidPlatformNativeRuntimeStoreWriteResult<AndroidPlatformNativeRuntimeDurableState> {
            val current = runtime ?: return conflict()
            if (
                current.processEpoch != identity.processEpoch ||
                current.resourceRevision != expectedRevision ||
                current.lifecycle != AndroidPlatformNativeRuntimeDurableLifecycle.Detached ||
                identity.serviceGeneration <= (current.serviceGeneration ?: 0)
            ) return conflict()
            events += "attach:${identity.serviceGeneration}"
            val result = applied(
                current.copy(
                    serviceGeneration = identity.serviceGeneration,
                    lifecycle = AndroidPlatformNativeRuntimeDurableLifecycle.Attached,
                    resourceRevision = nextStable(current.resourceRevision),
                    updatedUnixMs = nowUnixMs,
                    externalWitnessID = externalWitnessID,
                    detail = null,
                ),
            )
            if (throwAfterAttachOnce && !attachThrown) {
                attachThrown = true
                failNextRuntimeRead = true
                throw IllegalStateException("injected uncertain attach result")
            }
            return result
        }

        override fun publishForeground(
            identity: AndroidPlatformNativeRuntimeServiceIdentity,
            ready: Boolean,
            expectedRevision: Long,
            nowUnixMs: Long,
            externalWitnessID: String,
        ): AndroidPlatformNativeRuntimeStoreWriteResult<AndroidPlatformNativeRuntimeDurableState> {
            val current = runtime ?: return conflict()
            if (current.serviceIdentity != identity || current.resourceRevision != expectedRevision) {
                return conflict()
            }
            events += "foreground:${identity.serviceGeneration}:$ready"
            return applied(
                current.copy(
                    lifecycle = if (ready) {
                        AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady
                    } else {
                        AndroidPlatformNativeRuntimeDurableLifecycle.Attached
                    },
                    resourceRevision = nextStable(current.resourceRevision),
                    updatedUnixMs = nowUnixMs,
                    externalWitnessID = externalWitnessID,
                ),
            )
        }

        override fun retireService(
            identity: AndroidPlatformNativeRuntimeServiceIdentity,
            expectedRevision: Long,
            nowUnixMs: Long,
            externalWitnessID: String,
            detail: String,
        ): AndroidPlatformNativeRuntimeStoreWriteResult<AndroidPlatformNativeRuntimeDurableState> {
            val current = runtime ?: return conflict()
            if (current.serviceIdentity != identity || current.resourceRevision != expectedRevision) {
                return conflict()
            }
            events += "retire:${identity.serviceGeneration}"
            return applied(
                current.copy(
                    lifecycle = AndroidPlatformNativeRuntimeDurableLifecycle.Retired,
                    resourceRevision = nextStable(current.resourceRevision),
                    activeReceiptKey = null,
                    observedOwner = null,
                    updatedUnixMs = nowUnixMs,
                    externalWitnessID = externalWitnessID,
                    detail = detail,
                ),
            )
        }

        override fun confirmRetiredResourcesAbandoned(
            identity: AndroidPlatformNativeRuntimeServiceIdentity,
            expectedRevision: Long,
            nowUnixMs: Long,
            externalWitnessID: String,
        ): AndroidPlatformNativeRuntimeStoreWriteResult<AndroidPlatformNativeRuntimeDurableState> {
            val current = runtime ?: return conflict()
            if (
                current.serviceIdentity != identity ||
                current.resourceRevision != expectedRevision ||
                current.lifecycle != AndroidPlatformNativeRuntimeDurableLifecycle.Retired ||
                !current.stable ||
                current.activeReceiptKey != null ||
                current.observedOwner != null
            ) return conflict()
            events += "confirm-abandoned:${identity.serviceGeneration}"
            val result = applied(
                current.copy(
                    serviceGeneration = null,
                    lifecycle = AndroidPlatformNativeRuntimeDurableLifecycle.Detached,
                    resourceRevision = nextStable(current.resourceRevision),
                    updatedUnixMs = nowUnixMs + confirmationTimestampOffsetMs,
                    externalWitnessID = externalWitnessID,
                    detail = null,
                ),
            )
            if (throwAfterAbandonmentConfirmationOnce && !abandonmentConfirmationThrown) {
                abandonmentConfirmationThrown = true
                throw IllegalStateException("injected uncertain confirmation result")
            }
            return result
        }

        override fun readRuntime(): AndroidPlatformNativeRuntimeDurableState? {
            if (failNextRuntimeRead) {
                failNextRuntimeRead = false
                throw IllegalStateException("injected attach replay read failure")
            }
            return runtime
        }

        private fun applied(
            value: AndroidPlatformNativeRuntimeDurableState,
        ): AndroidPlatformNativeRuntimeStoreWriteResult<AndroidPlatformNativeRuntimeDurableState> {
            runtime = value
            return AndroidPlatformNativeRuntimeStoreWriteResult.Applied(value)
        }

        private fun conflict() = AndroidPlatformNativeRuntimeStoreWriteResult.Conflict(runtime)

        private fun nextStable(revision: Long): Long = if (revision % 2L == 0L) {
            revision + 2
        } else {
            revision + 1
        }

        override fun register(
            claim: AndroidHostCommandEffectClaim,
            receipt: AndroidPlatformNativeRuntimeReceipt,
            expectedStableRevision: Long,
        ): AndroidPlatformNativeRuntimeStoreWriteResult<AndroidPlatformNativeRuntimeReceiptWrite> =
            error("not used")

        override fun registerRecovery(
            claim: AndroidHostCommandEffectClaim,
            receipt: AndroidPlatformNativeRuntimeReceipt,
            expectedStableRevision: Long,
            recoveryAuthorization: AndroidPlatformNativeRuntimeRecoveryAuthorization,
        ): AndroidPlatformNativeRuntimeStoreWriteResult<AndroidPlatformNativeRuntimeReceiptWrite> =
            error("not used")

        override fun beginDispatch(
            key: AndroidPlatformNativeRuntimeReceiptKey,
            expectedEvenRevision: Long,
            nowUnixMs: Long,
            externalWitnessID: String,
        ): AndroidPlatformNativeRuntimeStoreWriteResult<AndroidPlatformNativeRuntimeReceiptWrite> =
            error("not used")

        override fun completeDispatch(
            key: AndroidPlatformNativeRuntimeReceiptKey,
            expectedOddRevision: Long,
            terminalReceipt: AndroidPlatformNativeRuntimeReceipt,
        ): AndroidPlatformNativeRuntimeStoreWriteResult<AndroidPlatformNativeRuntimeReceiptWrite> =
            error("not used")

        override fun readReceipt(
            key: AndroidPlatformNativeRuntimeReceiptKey,
        ): AndroidPlatformNativeRuntimeReceipt? = null

        override fun readProof(
            key: AndroidPlatformNativeRuntimeReceiptKey,
        ): AndroidPlatformNativeRuntimeProofSnapshot? = null

        override fun readProof(
            claim: AndroidHostCommandEffectClaim,
        ): AndroidPlatformNativeRuntimeProofSnapshot? = null

        override fun pruneTerminalReceipts(updatedBeforeUnixMs: Long): Int = 0

        override fun load(): AndroidPlatformStateAuthority {
            events += "load"
            return EMPTY_AUTHORITY
        }

        override fun installIfAbsent(
            initial: AndroidPlatformStateAuthorityInstall,
        ): AndroidPlatformStateInstallResult = error("not used")

        override fun commit(
            candidate: AndroidPlatformStateAuthorityCommit,
        ): AndroidPlatformStateCommitResult = error("not used")

        override fun readArtifact(identity: AndroidTunnelArtifactContentIdentity): ByteArray? = null

        override fun commitPermissionResult(
            expectedHostStateVersion: AndroidHostStateVersion,
            requestCode: Int,
            expectedSessionRef: AndroidTunnelSessionRef,
            expectedRequestedUnixMs: Long,
            granted: Boolean,
        ): AndroidPlatformPermissionResultCommitResult = error("not used")

        override fun close() = Unit
    }

    private object CleanNativeWorker : AndroidTunnelNativeDispatcher {
        override fun dispatchOperation(
            name: String,
            onDiscardedBeforeStart: (String) -> Unit,
            action: () -> Unit,
        ): Boolean = false
        override fun cancelOutstandingOperations(reason: String): Long = 1
        override fun completeCancellation(generation: Long) = Unit
        override fun awaitOperationQuiescence(timeoutMs: Long): Boolean = true
        override fun markRestartRequired(reason: String) = Unit
        override fun state() = AndroidTunnelNativeWorkerState(
            operationActive = false,
            activeOperation = "",
            cancelling = false,
            restartRequired = false,
            reason = "",
        )
    }

    private companion object {
        const val NOW = 50_000L
        val DESIRED = AndroidTunnelSessionCursor(
            AndroidTunnelSessionRef("4".repeat(64), 2),
            revision = 2,
            updatedUnixMs = NOW - 2,
        )
        val CLEANUP = AndroidTunnelSessionCursor(
            AndroidTunnelSessionRef("5".repeat(64), 1),
            revision = 1,
            updatedUnixMs = NOW - 3,
        )
        val ARTIFACT = AndroidTunnelArtifactDescriptor(
            AndroidTunnelArtifactContentIdentity("6".repeat(64), 2),
            AndroidTunnelArtifactProvenance(
                AndroidCoreStateVersion("s1:${"7".repeat(32)}", 1),
                smartRouting = true,
            ),
        )
        val EMPTY_AUTHORITY = AndroidPlatformStateAuthorityPolicy.fromBootstrapEnvelope(
            AndroidPlatformStateEnvelope(
                hostStateVersion = AndroidHostStateVersion("h1:${"8".repeat(32)}", 1),
                tunnelSession = null,
                preferences = AndroidPlatformPreferences("zh-CN", true, 1),
                permissionRequests = emptyList(),
                hostCommands = emptyMap(),
                dedupeFloorUnixMs = 0,
            ),
        )

        fun epoch() = AndroidPlatformNativeRuntimeProcessEpoch("pe1:${"9".repeat(64)}")

        fun nativeConfiguration(
            epoch: AndroidPlatformNativeRuntimeProcessEpoch,
        ) = AndroidPlatformStateProcessNativeRuntimeConfiguration(
            processEpoch = epoch,
            resourceEvidence = AndroidPlatformNativeRuntimeResourceEvidenceProvider { null },
            nativeWorker = CleanNativeWorker,
            activationWitness = { "test-process:activation" },
            liveWitness = AndroidPlatformNativeRuntimeLiveWitnessFactory { stage ->
                "test-process:$stage"
            },
        )
    }
}
