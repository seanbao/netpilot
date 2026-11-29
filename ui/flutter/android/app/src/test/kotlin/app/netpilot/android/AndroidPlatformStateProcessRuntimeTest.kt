package app.netpilot.android

import java.io.File
import java.nio.charset.StandardCharsets
import java.security.MessageDigest
import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicInteger
import java.util.concurrent.atomic.AtomicReference
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotSame
import org.junit.Assert.assertNull
import org.junit.Assert.assertSame
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

class AndroidPlatformStateProcessRuntimeTest {
    @get:Rule val temporary = TemporaryFolder()

    @Test
    fun `normal process graph repairs only retained completed Stop recovery metadata without work`() {
        val active = activeAuthority(coreGeneration = 8)
        val target = requireNotNull(active.tunnelSession).let {
            AndroidTunnelSessionCursor(it.ref, it.revision, it.updatedAt)
        }
        val ref = AndroidHostCommandRef(
            logicalID = "m1:${NOW - 1_000}:${NOW + 60_000}:${"e".repeat(32)}",
            operation = AndroidHostCommandOperation.StopTunnel,
            payloadFingerprint = "sha256:44136fa355b3678a1146ad16f7e8649e94fb4fc21fe77e8310c060f61caaff8a",
            createdUnixMs = NOW - 1_000,
            expiresUnixMs = NOW + 60_000,
        )
        val command = AndroidHostCommandRecord(
            ref, "{}", AndroidHostCommandPhase.Preparing, AndroidHostCommandState.Running,
            ref.createdUnixMs, ref.createdUnixMs, null, target,
        )
        val effectID = AndroidPlatformHostCommandIdentityPolicy.effectID(ref, 1)
        val reserved = (AndroidPlatformStopAuthorityTransitionPolicy.reserveActiveStop(
            active, command, effectID,
            AndroidPlatformHostCommandIdentityPolicy.stoppedSuccessorCursor(ref, target, NOW), NOW,
        ) as AndroidPlatformStateAuthorityTransition.Commit).transaction.authority
        val claimed = AndroidHostDurableAggregatePolicy.claimEffect(
            reserved.host, effectID, "process-stop-worker", NOW + 1_000, NOW + 1,
        )
        val claim = requireNotNull(claimed.claim)
        val completed = (AndroidPlatformStopAuthorityTransitionPolicy.completeNativeStopSuccess(
            reserved.copy(host = claimed.next),
            AndroidHostCommandEffectProof(
                proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(claim, AndroidHostCommandEffectProofOutcome.Succeeded),
                claim = claim,
                outcome = AndroidHostCommandEffectProofOutcome.Succeeded,
                observedUnixMs = NOW + 2,
                cleanupTarget = claim.cleanupTarget,
                externalWitnessID = "test:completed-native-stop",
            ),
            reserved.host.commands.getValue(ref.logicalID), NOW + 3,
        ) as AndroidPlatformStateAuthorityTransition.Commit).transaction.authority
        val legacy = completed.copy(tunnelSession = requireNotNull(completed.tunnelSession).copy(
            runtimeApply = AndroidRuntimeApplyOutcome.failed(
                requireNotNull(active.tunnelSession?.configCoreStateVersion),
                active.tunnelSession?.configCoreStateVersion,
                "old apply error", recoveryRequired = true,
            ),
        ))
        val fixture = Fixture(authority = legacy)
        val composition = fixture.runtime().acquire("activity")
        val repaired = composition.repository.snapshotAuthority()
        assertFalse(requireNotNull(repaired.tunnelSession).runtimeApply.recoveryRequired)
        assertEquals("old apply error", repaired.tunnelSession?.runtimeApply?.error)
        assertEquals(legacy.host.version.generation + 1, repaired.host.version.generation)
        assertEquals(legacy.host.commands, repaired.host.commands)
        assertEquals(legacy.host.effectHistories, repaired.host.effectHistories)
        assertEquals(legacy.preferences, repaired.preferences)
        assertTrue(composition.processStartScan.readyTickets.isEmpty())
        assertEquals(repaired, fixture.stores.single().current)
    }

    @Test
    fun `blocked storage prevents every Host factory and same root recovery publishes once`() {
        val parent = temporary.newFolder("host-storage")
        val root = File(parent, "no_backup").apply { writeText("retained storage blocker") }
        var preparations = 0
        val bootstrap = AndroidApplicationStorageBootstrap {
            preparations++
            AndroidEngineFamilyMigration.migrate(it)
        }
        val fixture = Fixture()
        val runtime = fixture.runtime(prepareStorage = { bootstrap.ensureReady(root) })

        assertFalse(bootstrap.prepareForApplication(root))
        assertThrows(AndroidApplicationStorageUnavailableException::class.java) {
            runtime.acquire("activity")
        }
        assertNull(runtime.acquiredOrNull())
        assertEquals(0, fixture.storeFactoryCalls.get())
        assertEquals(0, fixture.asyncFactoryCalls.get())
        assertEquals(0, fixture.handlerFactoryCalls.get())
        assertTrue(fixture.stores.isEmpty())
        assertTrue(fixture.asyncHandles.isEmpty())
        assertEquals("retained storage blocker", root.readText())

        assertTrue(root.delete())
        try {
            val recovered = runtime.acquire("service")
            assertSame(recovered, runtime.acquiredOrNull())
            assertSame(recovered, runtime.acquire("activity-retry"))
            assertEquals(3, preparations)
            assertEquals(1, fixture.storeFactoryCalls.get())
            assertEquals(1, fixture.asyncFactoryCalls.get())
            assertEquals(1, fixture.handlerFactoryCalls.get())
            assertEquals(
                AndroidEngineRuntimeMigrationIdentity.markerContent,
                File(root, ANDROID_ENGINE_RUNTIME_MARKER).readText(),
            )
        } finally {
            runtime.closeForTests()
        }
    }

    @Test
    fun `typed Stop interrupts blocked provider preparation and settles the durable tunnel within 500ms`() =
        cancelColdStart(duringPreparation = true)

    @Test
    fun `Stop reserved before the service publishes its handle prevents provider preparation`() =
        cancelColdStart(duringPreparation = false)

    private fun cancelColdStart(duringPreparation: Boolean) {
        val scenario = claimedNativeStart()
        val fixture = Fixture(authority = scenario.claimedAuthority)
        val process = fixture.runtime()
        val composition = process.acquire("service")
        val repository = composition.repository
        val preparing = CountDownLatch(1)
        val cancelled = CountDownLatch(1)
        val creating = CountDownLatch(1)
        val publish = CountDownLatch(if (duringPreparation) 0 else 1)
        val networkRunning = AtomicBoolean()
        val tunOpens = AtomicInteger()
        val coordinator = AndroidCommandServerCoordinator(
            setupRuntime = {},
            startNetworkMonitor = { networkRunning.set(true) },
            stopNetworkMonitor = { networkRunning.set(false) },
            stopReservedForStart = { cursor ->
                repository.snapshotAuthority().host.lifecycleOwnership.blockedNativeStartCursor() == cursor
            },
            createServer = {
                creating.countDown()
                check(publish.await(5, TimeUnit.SECONDS))
                AndroidMihomoEngineRuntimeHandle(
                    platformOwner = Any(),
                    withBootstrapPlatform = { _, checkActive, prepare -> checkActive(); prepare() },
                    attachPlatform = { error("unexpected attach") },
                    detachPlatform = { error("unexpected detach") },
                    beginPreparation = {
                        AndroidMihomoConfigPreparation(
                            prepareCandidateConfig = {
                                preparing.countDown()
                                check(cancelled.await(30, TimeUnit.SECONDS)) { "provider HTTP timeout" }
                                error("provider context cancelled")
                            },
                            loadConfig = { error("unexpected load") },
                            cancelConfigPreparation = cancelled::countDown,
                        )
                    },
                    openTun = { tunOpens.incrementAndGet() },
                    startTun = { error("unexpected TUN start") },
                    releaseTunAfterFailedStart = {},
                )
            },
        )
        val resources = AndroidPlatformVpnServiceResourceController(
            readArtifactAppScope = { AndroidAppVpnScope() },
            startCommandServerWithObservation = coordinator::start,
            startCommandServer = { _, _ -> error("missing Start cursor") },
            currentCommandServer = coordinator::currentHandle,
            stopCommandServer = coordinator::stopIfCurrent,
            reloadCommandServer = { _, _ -> error("unexpected reload") },
            startRuntimeMonitor = { error("unexpected monitor") },
            isRuntimeMonitorCurrent = { false },
            stopRuntimeMonitor = { error("unexpected monitor") },
            claimTunOwner = { error("unexpected TUN") },
            closeTunOwner = { true },
            tunSnapshot = { AndroidVpnTunResourceSnapshot(false, null, false) },
            networkMonitorState = { AndroidVpnPhysicalUnderlayRuntimeSnapshot.EMPTY.copy(running = networkRunning.get()) },
            abandonAll = coordinator::stop,
        )
        val worker = AndroidTunnelNativeWorker()
        val runtime = AndroidPlatformVpnServiceExactOwnerRuntime(
            resources, AndroidPlatformVpnServiceSettlingNativeOperationRunner(worker), { "test:provider" },
        )
        val service = composition.nativeServiceCommandExecutor(
            AndroidPlatformVpnServiceNativeEffectPort(
                AndroidVpnServiceOwnerLease(1),
                { AndroidPlatformVpnServiceNativeRuntimeEvidence(true, 1, true, runtime.snapshotOwner(), "test:service") },
                runtime,
            ),
            AndroidPlatformNativeTimeSource { NOW },
        )
        val stops = AndroidVpnNotificationStopCoordinator(
            authority = { repository.snapshotAuthority().notificationStopAuthority() },
            mutations = AndroidRepositoryControlV1PlatformHostMutationOperations(
                repository, composition.outboxScheduler, clock = { NOW },
                frameworkAlwaysOn = { false }, cancelStartPreparation = coordinator::cancelStartPreparation,
            ),
            clock = { NOW }, nonceFactory = { "8".repeat(32) },
        )
        val target = AndroidVpnNotificationStopTarget.derive(VERSION.lineage, scenario.desired.cursor.ref)
        val executor = Executors.newSingleThreadExecutor()
        try {
            val start = executor.submit<AndroidPlatformNativeServiceCommandResult> {
                service.execute(AndroidPlatformNativeServiceDispatchTicketPolicy.issue(scenario.claim))
            }
            val blocked = if (duringPreparation) preparing else creating
            assertTrue("native Start must be in flight", blocked.await(5, TimeUnit.SECONDS))
            coordinator.cancelStartPreparation(scenario.desired.cursor.copy(revision = 2))
            assertEquals("a different session cannot interrupt this provider", 1L, cancelled.count)
            val began = System.nanoTime()
            val stop = stops.stopTarget(target)
            assertTrue("Stop admission: $stop", stop is AndroidVpnNotificationStopResult.Staged)
            if (duringPreparation) {
                assertEquals("native cancel must run before Stop admission returns", 0L, cancelled.count)
            }
            publish.countDown()
            assertTrue(start.get(500, TimeUnit.MILLISECONDS) is AndroidPlatformNativeServiceCommandResult.Committed)
            val after = repository.snapshotAuthority()
            val stopID = (stop as AndroidVpnNotificationStopResult.Staged).logicalID
            assertEquals(AndroidTunnelSessionPhase.Stopped, after.tunnelSession?.phase)
            assertEquals(AndroidHostCommandState.Committed, after.host.commands[stopID]?.state)
            assertNull(after.host.lifecycleOwnership.reservedStop)
            assertNull(after.host.lifecycleOwnership.executionOwner)
            assertNull(resources.snapshot().requireCompleteOwner())
            assertEquals(0, tunOpens.get())
            if (!duringPreparation) assertEquals("cancelled before JNI", 1L, preparing.count)
            val elapsed = TimeUnit.NANOSECONDS.toMillis(System.nanoTime() - began)
            assertTrue("Stop took ${elapsed}ms", elapsed < 500)
        } finally {
            publish.countDown()
            cancelled.countDown()
            worker.shutdownNow()
            executor.shutdownNow()
            process.closeForTests()
        }
    }

    @Test
    fun `Host capability upgrade preserves Applying authority but refuses old executable bytes`() {
        val scenario = claimedNativeStart()
        var prepares = 0
        val fixture = Fixture(
            authority = scenario.claimedAuthority,
            coreArtifactSnapshot = AndroidCoreExecutableArtifactSnapshotPort {
                prepares += 1
                AndroidCoreExecutableArtifactSnapshot(
                    it.profileID, it.descriptor.sourceStateVersion,
                    "f".repeat(64), it.descriptor.smartRouting,
                )
            },
        )
        val composition = fixture.runtime().acquire("service")
        val originalLineage = composition.repository.snapshotAuthority().hostStateVersion.lineage
        var nativeCalls = 0
        val result = composition.nativeServiceCommandExecutor(
            nativeEffectPort = AndroidPlatformNativeEffectPort {
                nativeCalls += 1
                error("incompatible persisted artifact must never reach native execution")
            },
            timeSource = AndroidPlatformNativeTimeSource { NOW },
        ).execute(AndroidPlatformNativeServiceDispatchTicketPolicy.issue(scenario.claim))

        assertTrue(result is AndroidPlatformNativeServiceCommandResult.RetryableRejected)
        assertEquals(1, prepares)
        assertEquals(0, nativeCalls)
        assertEquals(originalLineage, composition.repository.snapshotAuthority().hostStateVersion.lineage)
        assertTrue(composition.repository.snapshotAuthority().host.commands.isNotEmpty())
    }

    @Test
    fun `Applying recovery uses real compiler port before native even when process scanner skips it`() {
        val scenario = claimedNativeStart()
        var prepares = 0
        val fixture = Fixture(
            authority = scenario.claimedAuthority,
            coreArtifactSnapshot = AndroidCoreExecutableArtifactSnapshotPort {
                prepares += 1
                assertEquals(scenario.desired, it)
                AndroidCoreExecutableArtifactSnapshot(
                    it.profileID, it.descriptor.sourceStateVersion,
                    it.descriptor.sha256, it.descriptor.smartRouting,
                )
            },
        )
        val composition = fixture.runtime().acquire("service")
        assertEquals(0, prepares) // Active+Stable-only process scanner cannot cover Applying.
        var nativeCalls = 0
        val result = composition.nativeServiceCommandExecutor(
            nativeEffectPort = AndroidPlatformNativeEffectPort {
                assertEquals(1, prepares)
                nativeCalls += 1
                AndroidPlatformNativeEffectOutcome.Succeeded("native:after-real-core-reissue")
            },
            timeSource = AndroidPlatformNativeTimeSource { NOW },
        ).execute(AndroidPlatformNativeServiceDispatchTicketPolicy.issue(scenario.claim))

        assertTrue(result is AndroidPlatformNativeServiceCommandResult.Committed)
        assertEquals(1, prepares)
        assertEquals(1, nativeCalls)
    }

    @Test
    fun `Core expiry is reconciled before artifact comparison without scheduling Reload`() {
        val events = mutableListOf<String>()
        val fixture = Fixture(
            authority = activeAuthority(coreGeneration = 8),
            lifecycleEvents = events,
            decisionCacheExpiryCore = AndroidDecisionCacheExpiryCorePort { profileID ->
                events += "expiry-core"
                AndroidDecisionCacheExpiryEvidence(
                    profileID = profileID,
                    changed = true,
                    expiredDecisionCount = 1,
                    stateVersion = AndroidCoreStateVersion("s1:${"4".repeat(32)}", 9),
                    committedUnixSeconds = NOW / 1_000L,
                    nextDecisionExpiryUnixSeconds = null,
                )
            },
            coreArtifactSnapshot = AndroidCoreExecutableArtifactSnapshotPort {
                events += "core-read"
                executableArtifactSnapshot(coreGeneration = 9, executableConfigGeneration = 8)
            },
        )

        val composition = fixture.runtime().acquire("activity")

        assertTrue(events.indexOf("expiry-core") < events.indexOf("core-read"))
        assertTrue(fixture.stores.single().current.host.commands.isEmpty())
        assertTrue(composition.processStartScan.readyTickets.isEmpty())
    }

    @Test
    fun `Core ahead snapshot is durable before idle recovery and Ready scan schedules Prepare`() {
        val events = mutableListOf<String>()
        val fixture = Fixture(
            authority = activeAuthority(coreGeneration = 8),
            lifecycleEvents = events,
            coreArtifactSnapshot = AndroidCoreExecutableArtifactSnapshotPort {
                events += "core-read"
                executableArtifactSnapshot(coreGeneration = 9, executableConfigGeneration = 9)
            },
        )

        val composition = fixture.runtime().acquire("activity")

        val store = fixture.stores.single()
        val command = store.current.host.commands.values.single()
        assertEquals(AndroidHostCommandOperation.ReconcileCoreRuntimeSnapshot, command.ref.operation)
        assertEquals(command, store.current.host.lifecycleOwnership.executionOwner?.command)
        assertEquals(AndroidHostCommandState.Running, command.state)
        assertEquals(1, composition.processStartScan.readyTickets.size)
        assertEquals(
            AndroidHostCommandEffectKind.PrepareTunnelPreferencesArtifact,
            composition.processStartScan.readyTickets.single().kind,
        )
        assertEquals(2, fixture.asyncHandles.single().executor.tasks.size)
        assertTrue(events.contains("core-read"))
    }

    @Test
    fun `Core lineage fork stages Recovery Stop before process Ready scan`() {
        val fork = AndroidCoreStateVersion("s1:${"f".repeat(32)}", 1)
        val fixture = Fixture(
            authority = activeAuthority(coreGeneration = 8),
            coreArtifactSnapshot = AndroidCoreExecutableArtifactSnapshotPort {
                executableArtifactSnapshot(fork, executableConfigGeneration = 8)
            },
        )

        val composition = fixture.runtime().acquire("activity")

        val commands = fixture.stores.single().current.host.commands.values
        val snapshot = commands.single {
            it.ref.operation == AndroidHostCommandOperation.ReconcileCoreRuntimeSnapshot
        }
        val stop = commands.single { it.ref.operation == AndroidHostCommandOperation.StopTunnel }
        assertEquals(AndroidHostCommandState.Reserved, snapshot.state)
        assertEquals(stop, fixture.stores.single().current.host.lifecycleOwnership.executionOwner?.command)
        assertEquals(1, composition.processStartScan.readyTickets.size)
        assertEquals(
            AndroidHostCommandEffectKind.StopNativeTunnel,
            composition.processStartScan.readyTickets.single().kind,
        )
        assertEquals(
            fixture.stores.single().current.host.version,
            composition.processStartScan.scannedHostStateVersion,
        )
    }

    @Test
    fun `runtime is lazy and repeated Activity Service acquisition publishes one complete graph`() {
        val fixture = Fixture()
        val runtime = fixture.runtime()

        assertEquals(0, fixture.storeFactoryCalls.get())
        assertEquals(0, fixture.asyncFactoryCalls.get())
        assertEquals(0, fixture.handlerFactoryCalls.get())

        val activity = runtime.acquire("activity")
        val service = runtime.acquire("service")

        assertSame(activity, service)
        assertSame(activity.repository, activity.providerBoundary.repository)
        assertSame(activity.outboxScheduler, activity.providerBoundary.outboxScheduler)
        assertSame(activity.permissionRegistry, activity.permissionRegistry)
        assertEquals(VERSION, activity.processStartScan.scannedHostStateVersion)
        assertTrue(activity.processStartScan.readyTickets.isEmpty())
        assertTrue(activity.processStartRecovery.reconciliationScheduled)
        assertEquals(1, fixture.storeFactoryCalls.get())
        assertEquals(1, fixture.asyncFactoryCalls.get())
        assertEquals(1, fixture.handlerFactoryCalls.get())
        val topology = fixture.suppliedTopologies.single().observe()
        assertTrue(topology is AndroidPlatformNativeRuntimeTopologyObservation.Unknown)
        assertTrue(
            (topology as AndroidPlatformNativeRuntimeTopologyObservation.Unknown)
                .detail.contains("unavailable"),
        )
        assertEquals(1, fixture.stores.single().loadCalls.get())
        assertEquals(1, fixture.asyncHandles.single().executor.tasks.size)
    }

    @Test
    fun `concurrent callers serialize one build scan and publication`() {
        val fixture = Fixture(storeOpenDelayMs = 15)
        val runtime = fixture.runtime()
        val callers = 16
        val ready = CountDownLatch(callers)
        val start = CountDownLatch(1)
        val finished = CountDownLatch(callers)
        val results = arrayOfNulls<AndroidPlatformStateProcessComposition>(callers)
        val executor = Executors.newFixedThreadPool(callers)

        repeat(callers) { index ->
            executor.execute {
                ready.countDown()
                start.await()
                results[index] = runtime.acquire("caller-$index")
                finished.countDown()
            }
        }
        assertTrue(ready.await(5, TimeUnit.SECONDS))
        start.countDown()
        assertTrue(finished.await(5, TimeUnit.SECONDS))
        executor.shutdownNow()

        val first = requireNotNull(results.first())
        assertTrue(results.all { it === first })
        assertEquals(1, fixture.storeFactoryCalls.get())
        assertEquals(1, fixture.stores.single().loadCalls.get())
        assertEquals(1, fixture.handlerFactoryCalls.get())
    }

    @Test
    fun `failed open is not cached and a later acquire retries from a clean attempt`() {
        val fixture = Fixture(failStoreOpenAttempts = 1)
        val runtime = fixture.runtime()

        val failure = assertThrows(IllegalStateException::class.java) {
            runtime.acquire("activity")
        }
        val recovered = runtime.acquire("service")

        assertEquals("database unavailable", failure.message)
        assertEquals(2, fixture.storeFactoryCalls.get())
        assertEquals(1, fixture.stores.size)
        assertEquals(1, fixture.asyncHandles.size)
        assertEquals(1, fixture.stores.single().loadCalls.get())
        assertSame(recovered.repository, recovered.providerBoundary.repository)
    }

    @Test
    fun `missing staged permission route aborts successful outbox composition and retries cleanly`() {
        val providerAttempt = AtomicInteger()
        val fixture = Fixture(
            handlerProvider = { permissionFactory, _, _ ->
                val attempt = providerAttempt.incrementAndGet()
                if (attempt == 1) {
                    exactHandlerFactory(AndroidPlatformOutboxClaimHandler { _, _ -> })
                } else {
                    exactHandlerFactory(permissionFactory)
                }
            },
        )
        val runtime = fixture.runtime()

        val failure = assertThrows(
            AndroidPlatformActivityVpnPermissionHandlerException::class.java,
        ) { runtime.acquire("activity") }
        val recovered = runtime.acquire("service")

        assertTrue(failure.message.orEmpty().contains("not staged"))
        assertEquals(2, providerAttempt.get())
        assertEquals(2, fixture.stores.size)
        assertEquals(1, fixture.stores[0].closeCalls.get())
        assertEquals(1, fixture.asyncHandles[0].closeCalls.get())
        assertSame(recovered.permissionRegistry, recovered.permissionRegistry)
    }

    @Test
    fun `partial effect graph is rejected before publication and all owned resources close`() {
        val fixture = Fixture(
            handlerProvider = { permissionFactory, _, _ ->
                AndroidPlatformDurableOutboxHandlerFactory { repository, scheduler ->
                    val permission = permissionFactory.create(repository, scheduler)
                    exactHandlers(permission) - AndroidHostCommandEffectKind.PublishNotification
                }
            },
        )

        val failure = assertThrows(AndroidPlatformDurableOutboxCompositionException::class.java) {
            fixture.runtime().acquire("activity")
        }

        assertTrue(failure.message.orEmpty().contains("exact all-or-nothing coverage"))
        assertEquals(1, fixture.stores.single().closeCalls.get())
        assertEquals(1, fixture.asyncHandles.single().closeCalls.get())
    }

    @Test
    fun `scan failure aborts published registry closes executors and store and is retryable`() {
        val firstPermissionHandler = AtomicReference<AndroidPlatformOutboxClaimHandler?>()
        val fixture = Fixture(
            failScanAttempts = 1,
            handlerProvider = { permissionFactory, _, _ ->
                exactHandlerFactory(permissionFactory) { handler ->
                    firstPermissionHandler.compareAndSet(null, handler)
                }
            },
        )
        val runtime = fixture.runtime()

        val failure = assertThrows(IllegalStateException::class.java) {
            runtime.acquire("activity")
        }
        val recovered = runtime.acquire("service")

        assertEquals("scan unavailable", failure.message)
        assertFalse(requireNotNull(firstPermissionHandler.get()).isReady())
        assertEquals(2, fixture.stores.size)
        assertEquals(1, fixture.stores[0].closeCalls.get())
        assertEquals(1, fixture.asyncHandles[0].closeCalls.get())
        assertEquals(0, fixture.stores[1].closeCalls.get())
        assertEquals(VERSION, recovered.processStartScan.scannedHostStateVersion)
    }

    @Test
    fun `permission graph keeps durable handler on outbox thread and hands off only launcher`() {
        val captured = AtomicReference<AndroidPlatformOutboxClaimHandler?>()
        val fixture = Fixture(
            handlerProvider = { permissionFactory, _, _ ->
                exactHandlerFactory(permissionFactory) { captured.set(it) }
            },
        )
        val runtime = fixture.runtime()
        val composition = runtime.acquire("activity")
        val handler = requireNotNull(captured.get())

        assertTrue(handler is AndroidPlatformActivityVpnPermissionOutboxHandler)
        assertFalse(handler.isReady())
        val attachment = composition.permissionRegistry.attach {
            AndroidActivityVpnPermissionLaunchOutcome.Launched
        }.attachment
        assertTrue(handler.isReady())
        assertTrue(attachment.detach())
        assertFalse(handler.isReady())
        assertEquals(0, fixture.handoffCalls.get())
    }

    @Test
    fun `permission stage stays launch ineligible until post framework activation`() {
        val captured = AtomicReference<AndroidPlatformOutboxClaimHandler?>()
        val fixture = Fixture(
            handlerProvider = { permissionFactory, _, _ ->
                exactHandlerFactory(permissionFactory) { captured.set(it) }
            },
        )
        val composition = fixture.runtime().acquire("activity")
        val handler = requireNotNull(captured.get())
        val async = fixture.asyncHandles.single()
        val rescanExecution = fixture.permissionRescanExecutions.single()
        // Drain the separately scheduled process-start reconciliation pass. The permission staging
        // assertions below then isolate the Activity Ready-rescan boundary.
        async.executor.runSingle()
        val loadCallsBeforeStage = fixture.stores.single().loadCalls.get()

        val staged = composition.permissionRegistry.stage {
            AndroidActivityVpnPermissionLaunchOutcome.Launched
        }

        assertFalse(handler.isReady())
        assertEquals(loadCallsBeforeStage, fixture.stores.single().loadCalls.get())
        assertTrue(async.executor.tasks.isEmpty())
        assertTrue(rescanExecution.tasks.isEmpty())

        val active = staged.activate()

        assertTrue(handler.isReady())
        assertFalse(active.readyRescan.isDone)
        assertEquals(1, rescanExecution.tasks.size)
        assertTrue(async.executor.tasks.isEmpty())
        assertThrows(IllegalStateException::class.java) { staged.activate() }
        assertNull(active.reactivate())
        assertTrue(active.deactivate())
        assertFalse(handler.isReady())
        val resumedScan = requireNotNull(active.reactivate())
        assertFalse(resumedScan.isDone)
        assertTrue(handler.isReady())
        assertSame(active.readyRescan, resumedScan)
        assertEquals(1, rescanExecution.tasks.size)
        assertEquals(1, fixture.permissionRescanSchedulers.single().snapshot().coalescedCount)
        assertTrue(active.attachment.detach())
        assertFalse(handler.isReady())
    }

    @Test
    fun `permission attach rescans a Ready row whose initial unattached wake was drained`() {
        val permission = readyPermissionAuthority()
        val fixture = Fixture(authority = permission)
        val runtime = fixture.runtime()
        val composition = runtime.acquire("activity")
        val async = fixture.asyncHandles.single()
        val rescanExecution = fixture.permissionRescanExecutions.single()

        assertEquals(1, composition.processStartScan.readyTickets.size)
        assertEquals(AndroidHostCommandEffectKind.RequestVpnPermission,
            composition.processStartScan.readyTickets.single().kind)
        assertEquals(2, async.executor.tasks.size)

        // The initial wake reaches readiness before Activity attachment. It claims nothing and its
        // scheduler token is drained by the async worker's finally block.
        async.executor.runSingle()
        // Uncertain-effect reconciliation is a separate pass behind the ordinary Ready wake.
        async.executor.runSingle()
        assertEquals(1, fixture.stores.single().loadCalls.get())
        assertTrue(async.executor.tasks.isEmpty())

        val attached = composition.permissionRegistry.attach {
            AndroidActivityVpnPermissionLaunchOutcome.Launched
        }

        assertFalse(attached.readyRescan.isDone)
        // attach itself remains O(1); the owned rescan reuses the immutable process snapshot.
        assertEquals(1, rescanExecution.tasks.size)
        assertTrue(async.executor.tasks.isEmpty())
        assertEquals(1, fixture.stores.single().loadCalls.get())

        rescanExecution.runSingle()
        val rescan = attached.readyRescan.get(1, TimeUnit.SECONDS)

        assertEquals(1, rescan.readyTickets.size)
        assertEquals(1, rescan.scheduledTickets.size)
        assertTrue(rescan.duplicatePendingTickets.isEmpty())
        // The rescan queued the ordinary permission wake behind itself.
        assertEquals(1, async.executor.tasks.size)
        assertEquals(1, fixture.stores.single().loadCalls.get())
        assertTrue(attached.attachment.detach())
    }

    @Test
    fun `asynchronous permission rescan failure is observable and retains valid attachment`() {
        val fixture = Fixture()
        val runtime = fixture.runtime()
        val composition = runtime.acquire("activity")
        fixture.asyncHandles.single().executor.runSingle()
        fixture.stores.single().nextLoadFailure = IllegalStateException("rescan unavailable")
        // Model an inexact O(1) permission CAS, which invalidates the process snapshot before the
        // asynchronous rescan. The failure is therefore observed on a real cache-miss load.
        composition.repository.commitPermissionResult(
            expectedHostStateVersion = VERSION,
            requestCode = 1,
            expectedSessionRef = AndroidTunnelSessionRef("0".repeat(64), 1),
            expectedRequestedUnixMs = 1,
            granted = false,
        )

        val attached = composition.permissionRegistry.attach {
            AndroidActivityVpnPermissionLaunchOutcome.Launched
        }
        fixture.permissionRescanExecutions.single().runSingle()

        val failure = assertThrows(java.util.concurrent.ExecutionException::class.java) {
            attached.readyRescan.get(1, TimeUnit.SECONDS)
        }
        assertEquals("rescan unavailable", failure.cause?.message)
        assertEquals(1, fixture.permissionRescanFailures.size)
        assertEquals("rescan unavailable", fixture.permissionRescanFailures.single().message)
        assertTrue(attached.attachment.detach())
    }

    @Test
    fun `native delayed retry wakes the one process outbox scheduler`() {
        val fixture = Fixture()
        val runtime = fixture.runtime()
        val composition = runtime.acquire("service")
        val ticket = nativeTicket()
        fixture.asyncHandles.single().executor.runSingle()

        composition.nativeDelayedRetryScheduler.schedule(
            ticket = ticket,
            notBeforeUnixMs = NOW + 10,
            rejectedAttempt = 1,
        )
        assertEquals(1, fixture.asyncHandles.single().timer.callbacks.size)
        assertEquals(0, fixture.asyncHandles.single().executor.tasks.size)

        fixture.asyncHandles.single().timer.fireSingle()

        assertEquals(1, fixture.asyncHandles.single().executor.tasks.size)
        assertSame(composition.outboxScheduler, composition.providerBoundary.outboxScheduler)
    }

    @Test
    fun `native Service executor uses process Repository and rejects admission to worker late race`() {
        val scenario = claimedNativeStart()
        val fixture = Fixture(authority = scenario.claimedAuthority)
        val composition = fixture.runtime().acquire("service")
        val store = fixture.stores.single()
        val nativeCalls = AtomicInteger()
        // Release the claim through the same process Repository after artifact read but before the
        // worker's final pre-native authorization. The opaque ticket must not release native work.
        store.afterArtifactRead = {
            val current = composition.repository.snapshotAuthority()
            val proof = AndroidHostCommandEffectProof(
                proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(
                    scenario.claim,
                    AndroidHostCommandEffectProofOutcome.NotApplied,
                ),
                claim = scenario.claim,
                outcome = AndroidHostCommandEffectProofOutcome.NotApplied,
                observedUnixMs = NOW,
                externalWitnessID = "test-process:claim-race-not-applied",
            )
            val transition = AndroidPlatformNativePreDispatchReleaseAuthorityTransitionPolicy
                .release(current, proof, NOW) as AndroidPlatformStateAuthorityTransition.Commit
            composition.repository.commit(transition.transaction)
        }
        val executor = composition.nativeServiceCommandExecutor(
            nativeEffectPort = AndroidPlatformNativeEffectPort {
                nativeCalls.incrementAndGet()
                AndroidPlatformNativeEffectOutcome.Succeeded("native:must-not-run")
            },
            timeSource = AndroidPlatformNativeTimeSource { NOW },
        )

        assertThrows(AndroidPlatformNativeOutboxException::class.java) {
            executor.execute(AndroidPlatformNativeServiceDispatchTicketPolicy.issue(scenario.claim))
        }

        assertEquals(0, nativeCalls.get())
        assertEquals(1, store.loadCalls.get())
        assertSame(composition.repository, composition.providerBoundary.repository)
    }

    @Test
    fun `builder gives reconciliation the published process graph and closes it first`() {
        val events = mutableListOf<String>()
        val seenRepository = AtomicReference<AndroidPlatformStateRepository?>()
        val seenScheduler = AtomicReference<AndroidPlatformOutboxScheduler?>()
        val seenExecutionOwner =
            AtomicReference<AndroidPlatformStateProcessOutboxExecutionOwner?>()
        val seenTimer = AtomicReference<AndroidPlatformDelayedOutboxTimer?>()
        val seenSupersessionPolicy =
            AtomicReference<AndroidPlatformOutboxClaimSupersessionPolicy?>()
        val reconciliationFactory = AndroidPlatformStateProcessReconciliationFactory {
                repository,
                scheduler,
                executionOwner,
                timer,
                supersessionPolicy,
            ->
            seenRepository.set(repository)
            seenScheduler.set(scheduler)
            seenExecutionOwner.set(executionOwner)
            seenTimer.set(timer)
            seenSupersessionPolicy.set(supersessionPolicy)
            object : AndroidPlatformOutboxProcessReconciliation {
                override fun startAtProcessStart(
                    readyScan: () -> AndroidPlatformOutboxProcessStartScan,
                ): AndroidPlatformOutboxProcessRecoveryStart {
                    val ready = readyScan()
                    events += "reconciliation-start"
                    return AndroidPlatformOutboxProcessRecoveryStart(ready, true)
                }

                override fun recoverNow(
                    readyScan: () -> AndroidPlatformOutboxProcessStartScan,
                ): AndroidPlatformOutboxProcessRecoveryNow {
                    val ready = readyScan()
                    events += "reconciliation-now"
                    return AndroidPlatformOutboxProcessRecoveryNow(
                        readyScan = ready,
                        reconciliationReport = emptyReconciliationReport(
                            ready.scannedHostStateVersion,
                        ),
                    )
                }

                override fun close() {
                    events += "reconciliation-close"
                }
            }
        }
        val fixture = Fixture(
            reconciliationFactory = reconciliationFactory,
            lifecycleEvents = events,
        )
        val runtime = fixture.runtime()

        val composition = runtime.acquire("activity")

        assertSame(composition.repository, seenRepository.get())
        assertSame(composition.outboxScheduler, seenScheduler.get())
        assertSame(fixture.asyncHandles.single().owner, seenExecutionOwner.get())
        assertSame(fixture.asyncHandles.single().timer, seenTimer.get())
        assertSame(
            AndroidPlatformNoOutboxClaimSupersessionPolicy,
            seenSupersessionPolicy.get(),
        )
        assertEquals(
            listOf("store-load", "reconciliation-start"),
            events,
        )

        val recoveredNow = composition.recoverDurableAuthorityNow()

        assertEquals(VERSION, recoveredNow.readyScan.scannedHostStateVersion)
        assertEquals(VERSION, recoveredNow.reconciliationReport.initialHostStateVersion)
        assertEquals(
            listOf(
                "store-load",
                "reconciliation-start",
                "reconciliation-now",
            ),
            events,
        )

        runtime.closeForTests()

        assertEquals(
            listOf(
                "store-load",
                "reconciliation-start",
                "reconciliation-now",
                "reconciliation-close",
                "async-close",
                "store-close",
            ),
            events,
        )
        assertThrows(AndroidPlatformActivityVpnPermissionHandlerException::class.java) {
            composition.permissionRegistry.attach {
                AndroidActivityVpnPermissionLaunchOutcome.Launched
            }
        }
    }

    @Test
    fun `reconciliation start failure closes the half graph and a later acquire rebuilds`() {
        val attempts = AtomicInteger()
        val closedAttempts = mutableListOf<Int>()
        val reconciliationFactory = AndroidPlatformStateProcessReconciliationFactory {
                _,
                _,
                _,
                _,
                _,
            ->
            val attempt = attempts.incrementAndGet()
            object : AndroidPlatformOutboxProcessReconciliation {
                override fun startAtProcessStart(
                    readyScan: () -> AndroidPlatformOutboxProcessStartScan,
                ): AndroidPlatformOutboxProcessRecoveryStart {
                    val ready = readyScan()
                    if (attempt == 1) error("reconciliation startup unavailable")
                    return AndroidPlatformOutboxProcessRecoveryStart(ready, true)
                }

                override fun close() {
                    closedAttempts += attempt
                }
            }
        }
        val fixture = Fixture(reconciliationFactory = reconciliationFactory)
        val runtime = fixture.runtime()

        val failure = assertThrows(IllegalStateException::class.java) {
            runtime.acquire("activity")
        }
        val recovered = runtime.acquire("service")

        assertEquals("reconciliation startup unavailable", failure.message)
        assertEquals(2, attempts.get())
        assertEquals(listOf(1), closedAttempts)
        assertEquals(2, fixture.stores.size)
        assertEquals(1, fixture.stores[0].closeCalls.get())
        assertEquals(1, fixture.asyncHandles[0].closeCalls.get())
        assertEquals(0, fixture.stores[1].closeCalls.get())
        assertSame(recovered.repository, recovered.providerBoundary.repository)
    }

    @Test
    fun `retained native wake failure precedes reconciliation and a later acquire rebuilds`() {
        val fixture = Fixture(
            authority = unknownNativeStartAuthority(),
            failRetainedWakeAttempts = 1,
        )
        val runtime = fixture.runtime()

        val failure = assertThrows(IllegalStateException::class.java) {
            runtime.acquire("service")
        }

        assertEquals("retained native wake unavailable", failure.message)
        assertEquals(1, fixture.retainedRecoveryWakeAttempts.get())
        assertEquals(0, fixture.authorityWideRecoveryWakeArms.get())
        assertEquals(0, fixture.asyncHandles.single().executor.executionAttempts.get())
        assertEquals(1, fixture.stores.single().closeCalls.get())
        assertEquals(1, fixture.asyncHandles.single().closeCalls.get())

        val recovered = runtime.acquire("service-retry")

        assertEquals(2, fixture.retainedRecoveryWakeAttempts.get())
        assertEquals(1, fixture.authorityWideRecoveryWakeArms.get())
        assertEquals(1, fixture.asyncHandles[1].executor.executionAttempts.get())
        assertEquals(2, fixture.stores.size)
        assertSame(recovered.repository, recovered.providerBoundary.repository)
    }

    @Test
    fun `default fail-closed reconciliation reports Unknown and its timer is inert after close`() {
        val fixture = Fixture(authority = unknownNativeStartAuthority())
        val runtime = fixture.runtime()
        val composition = runtime.acquire("service")
        val async = fixture.asyncHandles.single()

        assertEquals(1, composition.processStartScan.reconciliationRequired.size)
        assertEquals(1, async.executor.tasks.size)

        async.executor.runSingle()

        val report = fixture.reconciliationReports.single()
        assertEquals(1, report.first)
        assertEquals(
            listOf(AndroidPlatformOutboxReconciliationDisposition.StillUnknown),
            report.second.events.map(AndroidPlatformOutboxReconciliationEvent::disposition),
        )
        assertEquals(1, fixture.authorityWideRecoveryWakeArms.get())
        assertTrue(fixture.reconciliationFailures.isEmpty())
        assertEquals(1, async.timer.callbacks.size)
        assertTrue(async.executor.tasks.isEmpty())

        runtime.closeForTests()
        async.timer.fireSingle()

        assertTrue(async.executor.tasks.isEmpty())
        assertEquals(1, async.closeCalls.get())
        assertEquals(1, fixture.stores.single().closeCalls.get())
    }

    @Test
    fun `retained native Unknown rearms persistent wake again when process burst is exhausted`() {
        val fixture = Fixture(authority = unknownNativeStartAuthority())
        fixture.runtime().acquire("service")
        val async = fixture.asyncHandles.single()

        repeat(4) { passIndex ->
            async.executor.runSingle()
            if (passIndex < 3) async.timer.fireSingle()
        }

        assertEquals(1, fixture.reconciliationBudgetExhaustions.size)
        assertEquals(4, fixture.reconciliationBudgetExhaustions.single().first)
        assertEquals(2, fixture.authorityWideRecoveryWakeArms.get())
        assertTrue(fixture.reconciliationFailures.isEmpty())
    }

    @Test
    fun `reset closes Registry executors Store once and allows one fresh graph`() {
        val fixture = Fixture()
        val runtime = fixture.runtime()
        val first = runtime.acquire("activity")

        runtime.resetForTests()
        runtime.resetForTests()
        val second = runtime.acquire("service")

        assertNotSame(first, second)
        assertEquals(2, fixture.stores.size)
        assertEquals(1, fixture.stores[0].closeCalls.get())
        assertEquals(1, fixture.asyncHandles[0].closeCalls.get())
        assertEquals(0, fixture.stores[1].closeCalls.get())
        assertThrows(AndroidPlatformActivityVpnPermissionHandlerException::class.java) {
            first.permissionRegistry.attach {
                AndroidActivityVpnPermissionLaunchOutcome.Launched
            }
        }
    }

    @Test
    fun `terminal close is idempotent until explicit reset`() {
        val fixture = Fixture()
        val runtime = fixture.runtime()
        runtime.acquire("activity")

        runtime.closeForTests()
        runtime.closeForTests()

        assertEquals(1, fixture.stores.single().closeCalls.get())
        assertEquals(1, fixture.asyncHandles.single().closeCalls.get())
        assertThrows(IllegalStateException::class.java) { runtime.acquire("service") }

        runtime.resetForTests()
        runtime.acquire("service")
        assertEquals(2, fixture.stores.size)
    }

    @Test
    fun `partial production resource construction closes the outbox owner`() {
        val outbox = AndroidPlatformStateProcessOutboxExecutionOwner()
        val factory = AndroidPlatformStateProcessAsyncResourcesFactory(
            outboxExecutionOwnerFactory = { outbox },
            retryExecutorFactory = { error("timer unavailable") },
        )

        val failure = assertThrows(IllegalStateException::class.java) { factory.open() }

        assertEquals("timer unavailable", failure.message)
        assertTrue(outbox.snapshot().closed)
    }

    @Test
    fun `production resources use separate stable daemon lanes and close together`() {
        val handle = AndroidPlatformStateProcessAsyncResourcesFactory().open()
        val claimName = AtomicReference<String>()
        val reconciliationName = AtomicReference<String>()
        val retryName = AtomicReference<String>()
        val claimDaemon = AtomicReference<Boolean>()
        val reconciliationDaemon = AtomicReference<Boolean>()
        val retryDaemon = AtomicReference<Boolean>()
        val done = CountDownLatch(3)

        handle.outboxExecutionOwner.submitClaim(
            durableTicket = nativeTicket(),
            action = {
                claimName.set(Thread.currentThread().name)
                claimDaemon.set(Thread.currentThread().isDaemon)
            },
            completion = { done.countDown() },
        )
        handle.outboxExecutionOwner.submitReconciliation(
            pass = 1,
            action = {
                reconciliationName.set(Thread.currentThread().name)
                reconciliationDaemon.set(Thread.currentThread().isDaemon)
                AndroidPlatformOutboxReconciliationExecutionResult(
                    observedUnixMs = NOW,
                    report = emptyReconciliationReport(VERSION),
                )
            },
            completion = { done.countDown() },
        )
        handle.delayedRetryTimer.schedule(1) {
            retryName.set(Thread.currentThread().name)
            retryDaemon.set(Thread.currentThread().isDaemon)
            done.countDown()
        }
        assertTrue(done.await(5, TimeUnit.SECONDS))
        handle.close()
        handle.close()

        assertEquals("netpilot-durable-outbox-claim", claimName.get())
        assertEquals("netpilot-durable-outbox-reconciliation", reconciliationName.get())
        assertEquals("netpilot-durable-retry-1", retryName.get())
        assertEquals(true, claimDaemon.get())
        assertEquals(true, reconciliationDaemon.get())
        assertEquals(true, retryDaemon.get())
        assertThrows(java.util.concurrent.RejectedExecutionException::class.java) {
            handle.outboxExecutionOwner.submitClaim(nativeTicket(), {}, {})
        }
    }

    @Test
    fun `production outbox owner publishes fixed independent lane capacities`() {
        val handle = AndroidPlatformStateProcessAsyncResourcesFactory().open()
        try {
            val snapshot = handle.outboxExecutionOwner.snapshot()
            assertEquals(
                AndroidPlatformStateProcessOutboxExecutionOwner.CLAIM_CAPACITY,
                snapshot.durableClaims.capacity,
            )
            assertEquals(
                AndroidPlatformStateProcessOutboxExecutionOwner.RECONCILIATION_CAPACITY,
                snapshot.reconciliation.capacity,
            )
        } finally {
            handle.close()
        }
    }

    private fun recoveryNowResult(): AndroidPlatformOutboxProcessRecoveryNow {
        val readyScan = AndroidPlatformOutboxProcessStartScan(
            scannedHostStateVersion = VERSION,
            readyTickets = emptyList(),
            scheduledTickets = emptyList(),
            duplicatePendingTickets = emptyList(),
            activeClaims = emptyList(),
            reconciliationRequired = emptyList(),
            scheduleFailures = emptyList(),
        )
        return AndroidPlatformOutboxProcessRecoveryNow(
            readyScan = readyScan,
            reconciliationReport = emptyReconciliationReport(VERSION),
        )
    }

    private class Fixture(
        private val failStoreOpenAttempts: Int = 0,
        private val failScanAttempts: Int = 0,
        private val storeOpenDelayMs: Long = 0,
        private val authority: AndroidPlatformStateAuthority = stoppedAuthority(),
        private val reconciliationFactory: AndroidPlatformStateProcessReconciliationFactory? = null,
        private val lifecycleEvents: MutableList<String>? = null,
        private val coreArtifactSnapshot: AndroidCoreExecutableArtifactSnapshotPort? = null,
        private val decisionCacheExpiryCore: AndroidDecisionCacheExpiryCorePort? = null,
        private val failRetainedWakeAttempts: Int = 0,
        private val handlerProvider: (
            AndroidPlatformVpnPermissionOutboxHandlerFactory,
            AndroidPlatformDelayedOutboxTimer,
            AndroidPlatformNativeRuntimeTopologyObservationPort,
        ) -> AndroidPlatformDurableOutboxHandlerFactory = { permission, _, _ ->
            exactHandlerFactory(permission)
        },
    ) {
        val storeFactoryCalls = AtomicInteger()
        val asyncFactoryCalls = AtomicInteger()
        val handlerFactoryCalls = AtomicInteger()
        val handoffCalls = AtomicInteger()
        val permissionRescanFailures = mutableListOf<Throwable>()
        val reconciliationReports =
            mutableListOf<Pair<Int, AndroidPlatformOutboxReconciliationReport>>()
        val reconciliationFailures = mutableListOf<Pair<Int, Throwable>>()
        val reconciliationBudgetExhaustions =
            mutableListOf<Pair<Int, AndroidPlatformOutboxReconciliationReport>>()
        val retainedRecoveryWakeAttempts = AtomicInteger()
        val authorityWideRecoveryWakeArms = AtomicInteger()
        val stores = mutableListOf<FakeStore>()
        val asyncHandles = mutableListOf<FakeAsyncHandle>()
        val permissionRescanExecutions = mutableListOf<QueuedPermissionRescanExecution>()
        val permissionRescanDeadlines = mutableListOf<RecordingPermissionRescanDeadlines>()
        val permissionRescanSchedulers =
            mutableListOf<AndroidPlatformStateProcessPermissionReadyRescanScheduler>()
        val suppliedTopologies =
            mutableListOf<AndroidPlatformNativeRuntimeTopologyObservationPort>()

        fun runtime(
            prepareStorage: (String) -> Unit = {},
        ): AndroidPlatformStateProcessRuntime<String> {
            val builder = AndroidPlatformStateProcessCompositionBuilder<String>(
                storeFactory = AndroidPlatformStateProcessStoreFactory { _ ->
                    val attempt = storeFactoryCalls.incrementAndGet()
                    if (storeOpenDelayMs > 0) Thread.sleep(storeOpenDelayMs)
                    if (attempt <= failStoreOpenAttempts) error("database unavailable")
                    val store = FakeStore(
                        authority = authority,
                        loadFailure = if (attempt <= failStoreOpenAttempts + failScanAttempts) {
                            IllegalStateException("scan unavailable")
                        } else {
                            null
                        },
                        onLoad = { lifecycleEvents?.add("store-load") },
                        onClose = { lifecycleEvents?.add("store-close") },
                    )
                    stores += store
                    AndroidPlatformStateProcessStoreHandle(store)
                },
                asyncFactory = AndroidPlatformStateProcessAsyncFactory {
                    asyncFactoryCalls.incrementAndGet()
                    FakeAsyncHandle {
                        lifecycleEvents?.add("async-close")
                    }.also { asyncHandles += it }.handle
                },
                handlerFactoryProvider = AndroidPlatformDurableHostOutboxHandlerFactoryProvider {
                        permission,
                        timer,
                        nativeTopology,
                    ->
                    handlerFactoryCalls.incrementAndGet()
                    suppliedTopologies += nativeTopology
                    handlerProvider(permission, timer, nativeTopology)
                },
                recoveryWakeSchedulerFactory =
                    AndroidPlatformStateProcessRecoveryWakeSchedulerFactory {
                        object : AndroidPlatformDurableRecoveryWakeScheduler {
                            override fun arm(request: AndroidPlatformDurableRecoveryWakeArmRequest) =
                                Unit

                            override fun armRetainedNativeEffects() {
                                val attempt = retainedRecoveryWakeAttempts.incrementAndGet()
                                if (attempt <= failRetainedWakeAttempts) {
                                    error("retained native wake unavailable")
                                }
                                authorityWideRecoveryWakeArms.incrementAndGet()
                            }
                        }
                    },
                permissionThreadHandoffFactory = {
                    AndroidPlatformOutboxThreadHandoff { action ->
                        handoffCalls.incrementAndGet()
                        action()
                    }
                },
                clock = { NOW },
                leaseOwner = "test-process-owner",
                claimLeasePolicy = AndroidPlatformOutboxClaimLeasePolicy.fixed(1_000),
                permissionReadyRescanReporter =
                    AndroidPlatformStateProcessPermissionReadyRescanReporter(
                        permissionRescanFailures::add,
                    ),
                permissionReadyRescanSchedulerFactory =
                    AndroidPlatformPermissionReadyRescanSchedulerFactory { reporter ->
                        val execution = QueuedPermissionRescanExecution()
                        val deadlines = RecordingPermissionRescanDeadlines()
                        AndroidPlatformStateProcessPermissionReadyRescanScheduler(
                            execution = execution,
                            deadlines = deadlines,
                            reporter = reporter,
                        ).also { scheduler ->
                            permissionRescanExecutions += execution
                            permissionRescanDeadlines += deadlines
                            permissionRescanSchedulers += scheduler
                        }
                    },
                reconciliationReporter =
                    AndroidPlatformOutboxReconciliationScheduleReporter { pass, report ->
                        reconciliationReports += pass to report
                    },
                reconciliationFailureReporter =
                    AndroidPlatformOutboxReconciliationScheduleFailureReporter { pass, failure ->
                        reconciliationFailures += pass to failure
                    },
                reconciliationBudgetReporter =
                    AndroidPlatformOutboxReconciliationBudgetReporter { passes, report ->
                        reconciliationBudgetExhaustions += passes to report
                    },
                reconciliationFactory = reconciliationFactory,
                processStartCoreArtifactSnapshot = coreArtifactSnapshot,
                decisionCacheExpiryCore = decisionCacheExpiryCore,
            )
            return AndroidPlatformStateProcessRuntime(
                prepareStorage = prepareStorage,
                compositionFactory = builder::build,
            )
        }
    }

    private class FakeAsyncHandle(
        onClose: () -> Unit = {},
    ) {
        val executor = QueuedProcessOutboxExecution()
        private val deadlines = PassiveProcessOutboxDeadlines()
        val owner = AndroidPlatformStateProcessOutboxExecutionOwner(
            claimExecution = executor,
            reconciliationExecution = executor,
            deadlines = deadlines,
        )
        val timer = RecordingTimer()
        val closeCalls = AtomicInteger()
        val handle = AndroidPlatformStateProcessAsyncHandle(
            outboxExecutionOwner = owner,
            delayedRetryTimer = timer,
            closeAction = {
                owner.closeForTests()
                closeCalls.incrementAndGet()
                onClose()
            },
        )
    }

    private class QueuedProcessOutboxExecution : AndroidPlatformProcessOutboxExecutionLanePort {
        val tasks = mutableListOf<AndroidBoundedAsyncTask>()
        val executionAttempts = AtomicInteger()

        override fun execute(task: AndroidBoundedAsyncTask) {
            executionAttempts.incrementAndGet()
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

        fun runSingle() {
            tasks.removeAt(0).run()
        }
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

    private class QueuedPermissionRescanExecution :
        AndroidPlatformPermissionReadyRescanExecutionPort {
        val tasks = mutableListOf<AndroidBoundedAsyncTask>()

        override fun execute(task: AndroidBoundedAsyncTask) {
            tasks += task
        }

        override fun remove(task: AndroidBoundedAsyncTask): Boolean = tasks.remove(task)

        override fun recoverAfterNeverStartedTask(
            task: AndroidBoundedAsyncTask,
        ): AndroidBoundedAsyncRecoveryResult = AndroidBoundedAsyncRecoveryResult.Rotated

        override fun recoverAfterUnresponsiveTask(
            task: AndroidBoundedAsyncTask,
        ): AndroidBoundedAsyncRecoveryResult = AndroidBoundedAsyncRecoveryResult.Rotated

        override fun taskFinished(task: AndroidBoundedAsyncTask) = Unit

        override fun shutdownNow(): List<Runnable> = tasks.toList().also { tasks.clear() }

        override fun awaitTermination(timeoutMs: Long): Boolean = true

        fun runSingle() {
            tasks.removeAt(0).run()
        }
    }

    private class RecordingPermissionRescanDeadlines :
        AndroidPlatformPermissionReadyRescanDeadlinePort {
        data class Entry(
            val action: () -> Unit,
            var cancelled: Boolean = false,
        )

        val entries = mutableListOf<Entry>()

        override fun schedule(
            delayMs: Long,
            action: () -> Unit,
        ): AndroidBoundedDeadlineHandle {
            val entry = Entry(action)
            entries += entry
            return object : AndroidBoundedDeadlineHandle {
                override fun cancelAndAwait(timeoutMs: Long): Boolean {
                    entry.cancelled = true
                    return true
                }
            }
        }

        override fun shutdownNow() {
            entries.forEach { it.cancelled = true }
        }

        override fun awaitTermination(timeoutMs: Long): Boolean = true
    }

    private class RecordingTimer : AndroidPlatformDelayedOutboxTimer {
        val callbacks = mutableListOf<() -> Unit>()

        override fun schedule(delayMs: Long, callback: () -> Unit) {
            assertTrue(delayMs > 0)
            callbacks += callback
        }

        fun fireSingle() {
            callbacks.single().invoke()
            callbacks.clear()
        }
    }

    private class FakeStore(
        authority: AndroidPlatformStateAuthority,
        private val loadFailure: Throwable? = null,
        private val onLoad: () -> Unit = {},
        private val onClose: () -> Unit = {},
    ) : AndroidPlatformStateStore {
        var current = authority
            private set
        val loadCalls = AtomicInteger()
        val closeCalls = AtomicInteger()
        var nextLoadFailure: Throwable? = null
        var afterArtifactRead: (() -> Unit)? = null

        override fun load(): AndroidPlatformStateAuthority {
            loadCalls.incrementAndGet()
            onLoad()
            nextLoadFailure?.let {
                nextLoadFailure = null
                throw it
            }
            loadFailure?.let { throw it }
            return current
        }

        override fun installIfAbsent(
            initial: AndroidPlatformStateAuthorityInstall,
        ): AndroidPlatformStateInstallResult = error("not used")

        override fun commit(
            candidate: AndroidPlatformStateAuthorityCommit,
        ): AndroidPlatformStateCommitResult {
            if (
                candidate.expectedHostStateVersion != current.host.version ||
                candidate.expectedArtifactFence !=
                AndroidTunnelArtifactLifecycle.ownerFence(current.host.artifactLifecycle)
            ) {
                return AndroidPlatformStateCommitResult.Conflict(current.host.version)
            }
            current = candidate.authority
            return AndroidPlatformStateCommitResult.Committed(current.host.version)
        }

        override fun readArtifact(identity: AndroidTunnelArtifactContentIdentity): ByteArray? {
            val bytes = "{}".toByteArray()
            val result = bytes.takeIf {
                identity.sizeBytes == it.size.toLong() &&
                    identity.sha256 ==
                    "44136fa355b3678a1146ad16f7e8649e94fb4fc21fe77e8310c060f61caaff8a"
            }
            afterArtifactRead?.also { hook ->
                afterArtifactRead = null
                hook()
            }
            return result
        }

        override fun commitPermissionResult(
            expectedHostStateVersion: AndroidHostStateVersion,
            requestCode: Int,
            expectedSessionRef: AndroidTunnelSessionRef,
            expectedRequestedUnixMs: Long,
            granted: Boolean,
        ): AndroidPlatformPermissionResultCommitResult =
            AndroidPlatformPermissionResultCommitResult.Conflict(current.hostStateVersion)

        override fun close() {
            closeCalls.incrementAndGet()
            onClose()
        }
    }

    private companion object {
        const val NOW = 10_000L
        val VERSION = AndroidHostStateVersion("h1:${"1".repeat(32)}", 1)

        fun exactHandlerFactory(
            permission: AndroidPlatformVpnPermissionOutboxHandlerFactory,
            capture: (AndroidPlatformOutboxClaimHandler) -> Unit = {},
        ): AndroidPlatformDurableOutboxHandlerFactory =
            AndroidPlatformDurableOutboxHandlerFactory { repository, scheduler ->
                val permissionHandler = permission.create(repository, scheduler)
                capture(permissionHandler)
                exactHandlers(permissionHandler)
            }

        fun exactHandlerFactory(
            permission: AndroidPlatformOutboxClaimHandler,
        ): AndroidPlatformDurableOutboxHandlerFactory =
            AndroidPlatformDurableOutboxHandlerFactory { _, _ -> exactHandlers(permission) }

        fun exactHandlers(
            permission: AndroidPlatformOutboxClaimHandler,
        ): Map<AndroidHostCommandEffectKind, AndroidPlatformOutboxClaimHandler> {
            val ordinary = AndroidPlatformOutboxClaimHandler { _, _ -> }
            return AndroidHostCommandEffectKind.entries.associateWith { kind ->
                if (kind == AndroidHostCommandEffectKind.RequestVpnPermission) {
                    permission
                } else {
                    ordinary
                }
            }
        }

        fun stoppedAuthority(): AndroidPlatformStateAuthority = AndroidPlatformStateAuthority(
            host = AndroidHostDurableAggregate(
                version = VERSION,
                commands = emptyMap(),
                effectHistories = emptyMap(),
                lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(null, null),
                artifactLifecycle = AndroidTunnelArtifactLifecycle.empty(),
                tunnelPhase = null,
                dedupeFloorUnixMs = 1,
            ),
            tunnelSession = null,
            corruptTunnelSnapshot = null,
            preferences = AndroidPlatformPreferences("zh-CN", true, 1),
            permissionRequests = emptyList(),
            dedupeFloorUnixMs = 1,
        )

        fun activeAuthority(coreGeneration: Long): AndroidPlatformStateAuthority {
            val version = AndroidCoreStateVersion("s1:${"4".repeat(32)}", coreGeneration)
            val cursor = AndroidTunnelSessionCursor(
                AndroidTunnelSessionRef("9".repeat(64), 1),
                revision = 1,
                updatedUnixMs = NOW - 100,
            )
            val config = "{\"mode\":\"rule\",\"core\":$coreGeneration}"
            val bytes = config.toByteArray()
            val digest = java.security.MessageDigest.getInstance("SHA-256")
                .digest(bytes).joinToString("") { "%02x".format(it.toInt() and 0xff) }
            val descriptor = AndroidTunnelArtifactDescriptor(
                AndroidTunnelArtifactContentIdentity(digest, bytes.size.toLong()),
                AndroidTunnelArtifactProvenance(version, smartRouting = false),
            )
            val owner = AndroidTunnelArtifactOwner(cursor, descriptor)
            return AndroidPlatformStateAuthority(
                host = AndroidHostDurableAggregate(
                    version = VERSION,
                    commands = emptyMap(),
                    effectHistories = emptyMap(),
                    lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(null, null),
                    artifactLifecycle = AndroidTunnelArtifactLifecycle.restoreStable(owner),
                    tunnelPhase = AndroidTunnelSessionPhase.Active,
                    dedupeFloorUnixMs = 1,
                ),
                tunnelSession = AndroidTunnelSession(
                    phase = AndroidTunnelSessionPhase.Active,
                    ref = cursor.ref,
                    revision = cursor.revision,
                    config = config,
                    configHash = descriptor.sha256,
                    profileID = "profile-process",
                    smartRouting = false,
                    clashPort = 39_100,
                    updatedAt = cursor.updatedUnixMs,
                    runtimeApply = AndroidRuntimeApplyOutcome.applied(version),
                    configCoreStateVersion = version,
                ),
                corruptTunnelSnapshot = null,
                preferences = AndroidPlatformPreferences("zh-CN", false, 1),
                permissionRequests = emptyList(),
                dedupeFloorUnixMs = 1,
            )
        }

        fun executableArtifactSnapshot(
            coreGeneration: Long,
            executableConfigGeneration: Long,
        ): AndroidCoreExecutableArtifactSnapshot = executableArtifactSnapshot(
            AndroidCoreStateVersion("s1:${"4".repeat(32)}", coreGeneration),
            executableConfigGeneration,
        )

        fun executableArtifactSnapshot(
            version: AndroidCoreStateVersion,
            executableConfigGeneration: Long,
        ): AndroidCoreExecutableArtifactSnapshot {
            val config = "{\"mode\":\"rule\",\"core\":$executableConfigGeneration}"
            val hash = java.security.MessageDigest.getInstance("SHA-256")
                .digest(config.toByteArray()).joinToString("") {
                    "%02x".format(it.toInt() and 0xff)
                }
            return AndroidCoreExecutableArtifactSnapshot(
                profileID = "profile-process",
                sourceStateVersion = version,
                configHash = hash,
                effectiveSmartRouting = false,
            )
        }

        fun readyPermissionAuthority(): AndroidPlatformStateAuthority {
            val coreVersion = AndroidCoreStateVersion("s1:${"4".repeat(32)}", 1)
            val cursor = AndroidTunnelSessionCursor(
                ref = AndroidTunnelSessionRef("5".repeat(64), 1),
                revision = 1,
                updatedUnixMs = NOW,
            )
            val config = "{}"
            val descriptor = AndroidTunnelArtifactDescriptor(
                content = AndroidTunnelArtifactContentIdentity(
                    "44136fa355b3678a1146ad16f7e8649e94fb4fc21fe77e8310c060f61caaff8a",
                    2,
                ),
                provenance = AndroidTunnelArtifactProvenance(coreVersion, smartRouting = true),
            )
            val commandRef = AndroidHostCommandRef(
                logicalID = "m1:${NOW - 1_000}:${NOW + 60_000}:${"6".repeat(32)}",
                operation = AndroidHostCommandOperation.StartTunnel,
                payloadFingerprint = "sha256:${"7".repeat(64)}",
                createdUnixMs = NOW - 1_000,
                expiresUnixMs = NOW + 60_000,
            )
            val command = AndroidHostCommandRecord(
                ref = commandRef,
                canonicalPayload = "{}",
                phase = AndroidHostCommandPhase.WaitingExternal,
                state = AndroidHostCommandState.Running,
                createdUnixMs = commandRef.createdUnixMs,
                updatedUnixMs = NOW,
                terminalUnixMs = null,
                targetSession = cursor,
            )
            val effect = AndroidHostCommandEffectPolicy.ready(
                effectID = "e1:${"8".repeat(32)}",
                commandRef = commandRef,
                kind = AndroidHostCommandEffectKind.RequestVpnPermission,
                desiredSession = cursor,
                desiredArtifact = descriptor,
                nowUnixMs = NOW,
            )
            val history = listOf(effect)
            return AndroidPlatformStateAuthority(
                host = AndroidHostDurableAggregate(
                    version = VERSION,
                    commands = mapOf(commandRef.logicalID to command),
                    effectHistories = mapOf(commandRef.logicalID to history),
                    lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(
                        AndroidHostLifecycleOwner(command, history),
                        null,
                    ),
                    artifactLifecycle = AndroidTunnelArtifactLifecycle.prepareStart(
                        AndroidTunnelArtifactLifecycle.empty(),
                        descriptor,
                    ),
                    tunnelPhase = AndroidTunnelSessionPhase.PendingPermission,
                    dedupeFloorUnixMs = 1,
                ),
                tunnelSession = AndroidTunnelSession(
                    phase = AndroidTunnelSessionPhase.PendingPermission,
                    ref = cursor.ref,
                    revision = cursor.revision,
                    config = config,
                    configHash = descriptor.sha256,
                    configCoreStateVersion = coreVersion,
                    profileID = "permission-profile",
                    smartRouting = true,
                    clashPort = 39_100,
                    updatedAt = cursor.updatedUnixMs,
                    runtimeApply = AndroidRuntimeApplyOutcome.pending(coreVersion),
                ),
                corruptTunnelSnapshot = null,
                preferences = AndroidPlatformPreferences("zh-CN", true, 1),
                permissionRequests = listOf(
                    AndroidVpnPermissionRequestRegistration(
                        requestCode = 0x5001,
                        ref = cursor.ref,
                        resultGranted = null,
                        requestedAt = NOW + 1,
                    ),
                ),
                dedupeFloorUnixMs = 1,
            )
        }

        fun claimedNativeStart(
            leaseUntilUnixMs: Long = NOW + 5_000,
        ): NativeStartScenario {
            val coreVersion = AndroidCoreStateVersion("s1:${"9".repeat(32)}", 1)
            val config = "{}"
            val canonicalPayload = "{}" // Retained legacy Start intent; no field5 expectation.
            val cursor = AndroidTunnelSessionCursor(
                ref = AndroidTunnelSessionRef("a".repeat(64), 1),
                revision = 1,
                updatedUnixMs = NOW - 10,
            )
            val descriptor = AndroidTunnelArtifactDescriptor(
                content = AndroidTunnelArtifactContentIdentity(
                    "44136fa355b3678a1146ad16f7e8649e94fb4fc21fe77e8310c060f61caaff8a",
                    2,
                ),
                provenance = AndroidTunnelArtifactProvenance(coreVersion, smartRouting = true),
            )
            val desired = AndroidPlatformTunnelSessionMaterialization(
                cursor = cursor,
                descriptor = descriptor,
                config = config,
                profileID = "native-profile",
                clashPort = 39_100,
            )
            val commandRef = AndroidHostCommandRef(
                logicalID = "m1:${NOW - 1_000}:${NOW + 60_000}:${"b".repeat(32)}",
                operation = AndroidHostCommandOperation.StartTunnel,
                payloadFingerprint = "sha256:" + MessageDigest.getInstance("SHA-256")
                    .digest(canonicalPayload.toByteArray(StandardCharsets.UTF_8))
                    .joinToString("") { "%02x".format(it.toInt() and 0xff) },
                createdUnixMs = NOW - 1_000,
                expiresUnixMs = NOW + 60_000,
            )
            val command = AndroidHostCommandRecord(
                ref = commandRef,
                canonicalPayload = canonicalPayload,
                phase = AndroidHostCommandPhase.Dispatched,
                state = AndroidHostCommandState.Running,
                createdUnixMs = commandRef.createdUnixMs,
                updatedUnixMs = NOW - 2,
                terminalUnixMs = null,
                targetSession = cursor,
            )
            val effect = AndroidHostCommandEffectPolicy.ready(
                effectID = "e1:${"d".repeat(32)}",
                commandRef = commandRef,
                kind = AndroidHostCommandEffectKind.StartNativeTunnel,
                desiredSession = cursor,
                desiredArtifact = descriptor,
                nowUnixMs = NOW - 2,
            )
            val history = listOf(effect)
            val ready = AndroidPlatformStateAuthority(
                host = AndroidHostDurableAggregate(
                    version = VERSION,
                    commands = mapOf(commandRef.logicalID to command),
                    effectHistories = mapOf(commandRef.logicalID to history),
                    lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(
                        AndroidHostLifecycleOwner(command, history),
                        null,
                    ),
                    artifactLifecycle = AndroidTunnelArtifactLifecycle.dispatchPrepared(
                        AndroidTunnelArtifactLifecycle.prepareStart(
                            AndroidTunnelArtifactLifecycle.empty(),
                            descriptor,
                        ),
                        cursor,
                    ),
                    tunnelPhase = AndroidTunnelSessionPhase.Active,
                    dedupeFloorUnixMs = 1,
                ),
                tunnelSession = AndroidTunnelSession(
                    phase = AndroidTunnelSessionPhase.Active,
                    ref = cursor.ref,
                    revision = cursor.revision,
                    config = config,
                    configHash = descriptor.sha256,
                    configCoreStateVersion = coreVersion,
                    profileID = "native-profile",
                    smartRouting = true,
                    clashPort = 39_100,
                    updatedAt = cursor.updatedUnixMs,
                    runtimeApply = AndroidRuntimeApplyOutcome.pending(coreVersion),
                ),
                corruptTunnelSnapshot = null,
                preferences = AndroidPlatformPreferences("zh-CN", true, 1),
                permissionRequests = emptyList(),
                dedupeFloorUnixMs = 1,
            )
            val claimed = AndroidHostDurableAggregatePolicy.claimEffect(
                aggregate = ready.host,
                effectID = effect.effectID,
                leaseOwner = "native-process-service",
                leaseUntilUnixMs = leaseUntilUnixMs,
                nowUnixMs = NOW - 1,
            )
            return NativeStartScenario(
                readyAuthority = ready,
                claimedAuthority = ready.copy(host = claimed.next),
                claim = requireNotNull(claimed.claim),
                desired = desired,
            )
        }

        fun unknownNativeStartAuthority(): AndroidPlatformStateAuthority {
            val claimed = claimedNativeStart(leaseUntilUnixMs = NOW)
            val proof = AndroidHostCommandEffectProof(
                proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(
                    claimed.claim,
                    AndroidHostCommandEffectProofOutcome.Unknown,
                ),
                claim = claimed.claim,
                outcome = AndroidHostCommandEffectProofOutcome.Unknown,
                observedUnixMs = NOW,
                externalWitnessID = "test-process:expired-native-start",
                detail = "native Start outcome is uncertain after process recovery",
            )
            val expired = AndroidPlatformStateAuthorityTransitionPolicy.expireNativeStartToUnknown(
                current = claimed.claimedAuthority,
                unknownProof = proof,
                desired = claimed.desired,
                nowUnixMs = NOW,
            ) as AndroidPlatformStateAuthorityTransition.Commit
            return expired.transaction.authority
        }

        fun nativeTicket(): AndroidPlatformStatePostCommitWorkTicket {
            val commandRef = AndroidHostCommandRef(
                logicalID = "m1:11111111111111111111111111111111",
                operation = AndroidHostCommandOperation.StartTunnel,
                payloadFingerprint = "sha256:${"2".repeat(64)}",
                createdUnixMs = NOW - 1_000,
                expiresUnixMs = NOW + 60_000,
            )
            return AndroidPlatformStatePostCommitWorkTicket(
                committedHostStateVersion = VERSION,
                commandRef = commandRef,
                effectID = "e1:${"3".repeat(32)}",
                kind = AndroidHostCommandEffectKind.StartNativeTunnel,
            )
        }

        fun emptyReconciliationReport(
            version: AndroidHostStateVersion,
        ): AndroidPlatformOutboxReconciliationReport = AndroidPlatformOutboxReconciliationReport(
            initialHostStateVersion = version,
            finalHostStateVersion = version,
            authoritySnapshotCount = 1,
            eligibleEffectCount = 0,
            truncatedEffectCount = 0,
            activeClaimCount = 0,
            earliestActiveClaimLeaseUntilUnixMs = null,
            events = emptyList(),
            aborted = false,
        )

        data class NativeStartScenario(
            val readyAuthority: AndroidPlatformStateAuthority,
            val claimedAuthority: AndroidPlatformStateAuthority,
            val claim: AndroidHostCommandEffectClaim,
            val desired: AndroidPlatformTunnelSessionMaterialization,
        )
    }
}
