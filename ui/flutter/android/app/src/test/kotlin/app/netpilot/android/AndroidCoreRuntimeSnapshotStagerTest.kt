package app.netpilot.android

import java.nio.charset.StandardCharsets
import java.security.MessageDigest
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicReference
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidCoreRuntimeSnapshotStagerTest {
    @Test
    fun `Host admission time is independent from second precision Core evidence and replays after wake failure`() {
        val store = FakeStore(activeAuthority(dedupeFloor = NOW - 400))
        val wakes = RecordingWakes(failuresRemaining = 1)
        val stager = stager(store, wakes)
        val evidence = evidence(9, EVIDENCE_SECONDS)

        val first = stager.stage(evidence) as AndroidCoreRuntimeSnapshotStageResult.Durable
        val replay = stager(store, wakes).stage(evidence) as AndroidCoreRuntimeSnapshotStageResult.Durable

        assertFalse(first.replayed)
        assertTrue(replay.replayed)
        assertEquals(1, store.commitCount)
        assertEquals(2, wakes.attempts)
        assertEquals(1, wakes.tickets.size)
        val command = store.current.host.commands.values.single()
        val payload = AndroidCoreRuntimeSnapshotReloadPayloadCodec.decode(command)
        assertEquals(EVIDENCE_SECONDS * 1_000L, payload.evidence.evidenceUnixMs)
        assertEquals(NOW, payload.hostAdmissionUnixMs)
        assertEquals(NOW, command.createdUnixMs)
        assertTrue(command.createdUnixMs > store.current.dedupeFloorUnixMs)
        assertEquals(AndroidHostCommandEffectState.Ready, store.current.host.effectHistories.values.flatten().single().state)
    }

    @Test
    fun `active older owner retains one higher pending watermark and coalesces duplicate and lower targets`() {
        val store = FakeStore(activeAuthority())
        val wakes = RecordingWakes()
        val stager = stager(store, wakes)

        stager.stage(evidence(9))
        val high = stager.stage(evidence(10)) as AndroidCoreRuntimeSnapshotStageResult.Durable
        val lower = stager.stage(evidence(9)) as AndroidCoreRuntimeSnapshotStageResult.Durable
        val highest = stager.stage(evidence(11)) as AndroidCoreRuntimeSnapshotStageResult.Durable

        assertTrue(high.pending)
        assertTrue(lower.replayed)
        assertTrue(highest.pending)
        val decoded = store.current.host.commands.values
            .filter { it.ref.operation == AndroidHostCommandOperation.ReconcileCoreRuntimeSnapshot }
            .associateWith(AndroidCoreRuntimeSnapshotReloadPayloadCodec::decode)
        assertEquals(3, decoded.size)
        assertEquals(
            listOf(11L),
            decoded.filterKeys { it.state == AndroidHostCommandState.Reserved }
                .values.map { it.evidence.targetCoreStateVersion.generation },
        )
        assertEquals(
            AndroidHostCommandState.Committed,
            decoded.entries.single { it.value.evidence.targetCoreStateVersion.generation == 10L }.key.state,
        )
        assertEquals(
            "{\"superseded_by_higher_snapshot\":true}",
            decoded.entries.single { it.value.evidence.targetCoreStateVersion.generation == 10L }.key.resultJSON,
        )
        assertEquals(1, store.current.host.effectHistories.values.count { it.isNotEmpty() })
        assertEquals(9L, decoded.entries.single { it.key.state == AndroidHostCommandState.Running }.value.evidence.targetCoreStateVersion.generation)
    }

    @Test
    fun `stale old session pending is terminally cleared before staging new active session`() {
        val initial = activeAuthority()
        val oldPayload = AndroidCoreRuntimeSnapshotReloadPayload(
            evidence = AndroidCoreRuntimeSnapshotEvidence.processObservation(
                PROFILE_ID,
                coreVersion(10),
                NOW - 10,
            ),
            hostAdmissionUnixMs = NOW - 10,
            activeSession = CURSOR,
        )
        val oldPending = AndroidCoreRuntimeSnapshotReloadPayloadCodec.command(oldPayload)
            .copy(state = AndroidHostCommandState.Reserved)
        val pendingHost = AndroidHostDurableAggregatePolicy.reserveSnapshotPending(
            initial.host,
            oldPending,
            nowUnixMs = NOW - 10,
        ).next
        val rebound = rebindActiveCursor(initial.copy(host = pendingHost), NEW_CURSOR)
        val store = FakeStore(rebound)

        stager(store, RecordingWakes()).stage(evidence(11))

        val old = store.current.host.commands.getValue(oldPending.ref.logicalID)
        assertEquals(AndroidHostCommandState.RejectedTerminal, old.state)
        val current = store.current.host.commands.values.single {
            it.ref.operation == AndroidHostCommandOperation.ReconcileCoreRuntimeSnapshot &&
                it.ref != oldPending.ref
        }
        assertEquals(NEW_CURSOR, current.targetSession)
        assertEquals(AndroidHostCommandState.Running, current.state)
        assertEquals(current, store.current.host.lifecycleOwnership.executionOwner?.command)
    }

    @Test
    fun `snapshot staging planning and commit share one Repository writer owner`() {
        val initial = activeAuthority()
        val loadEntered = CountDownLatch(1)
        val releaseLoad = CountDownLatch(1)
        val store = FakeStore(initial, loadEntered, releaseLoad)
        val repository = AndroidPlatformStateRepository(store)
        val stageResult = AtomicReference<AndroidCoreRuntimeSnapshotStageResult?>()
        val stageFailure = AtomicReference<Throwable?>()
        val directStarted = CountDownLatch(1)
        val directCompleted = CountDownLatch(1)
        val directFailure = AtomicReference<Throwable?>()
        val stageThread = Thread {
            try {
                stager(repository, RecordingWakes()).stage(evidence(9)).also(stageResult::set)
            } catch (failure: Throwable) {
                stageFailure.set(failure)
            }
        }
        val directThread = Thread {
            directStarted.countDown()
            try {
                repository.commit(
                    AndroidPlatformStateAuthorityCommit(
                        expectedHostStateVersion = initial.host.version,
                        expectedArtifactFence = AndroidTunnelArtifactLifecycle.ownerFence(
                            initial.host.artifactLifecycle,
                        ),
                        authority = initial.copy(
                            host = initial.host.copy(
                                version = AndroidHostStateVersion(HOST_LINEAGE, 2),
                            ),
                            preferences = AndroidPlatformPreferences("en-US", true, 2),
                        ),
                    ),
                )
            } catch (failure: Throwable) {
                directFailure.set(failure)
            } finally {
                directCompleted.countDown()
            }
        }

        stageThread.start()
        assertTrue(loadEntered.await(5, TimeUnit.SECONDS))
        directThread.start()
        assertTrue(directStarted.await(5, TimeUnit.SECONDS))
        val directFinishedBeforeStageOwner = directCompleted.await(100, TimeUnit.MILLISECONDS)
        releaseLoad.countDown()
        stageThread.join(5_000)
        directThread.join(5_000)

        assertFalse(directFinishedBeforeStageOwner)
        stageFailure.get()?.let { throw AssertionError("snapshot staging failed", it) }
        assertTrue(stageResult.get() is AndroidCoreRuntimeSnapshotStageResult.Durable)
        assertTrue(directFailure.get() is AndroidPlatformStateConflictException)
        assertEquals(AndroidPlatformPreferences("zh-CN", false, 1), store.current.preferences)
        assertEquals(1, store.commitCount)
    }

    @Test
    fun `lineage fail closed Stop planning and commit share one Repository writer owner`() {
        val fork = AndroidCoreStateVersion("s1:${"f".repeat(32)}", 1)
        val (initial, snapshotRef) = lineagePendingAuthority(fork)
        val loadEntered = CountDownLatch(1)
        val releaseLoad = CountDownLatch(1)
        val store = FakeStore(initial, loadEntered, releaseLoad)
        val repository = AndroidPlatformStateRepository(store)
        val scheduler = scheduler(RecordingWakes())
        val stopResult = AtomicReference<AndroidHostCommandRef?>()
        val stopFailure = AtomicReference<Throwable?>()
        val directStarted = CountDownLatch(1)
        val directCompleted = CountDownLatch(1)
        val directFailure = AtomicReference<Throwable?>()
        val stopThread = Thread {
            try {
                AndroidCoreRuntimeLineageFailClosedStopper(
                    repository,
                    scheduler,
                    clock = { NOW },
                ).stage(fork, snapshotRef).also(stopResult::set)
            } catch (failure: Throwable) {
                stopFailure.set(failure)
            }
        }
        val directThread = Thread {
            directStarted.countDown()
            try {
                repository.commit(
                    AndroidPlatformStateAuthorityCommit(
                        expectedHostStateVersion = initial.host.version,
                        expectedArtifactFence = AndroidTunnelArtifactLifecycle.ownerFence(
                            initial.host.artifactLifecycle,
                        ),
                        authority = initial.copy(
                            host = initial.host.copy(
                                version = AndroidHostStateVersion(
                                    HOST_LINEAGE,
                                    initial.host.version.generation + 1,
                                ),
                            ),
                            preferences = AndroidPlatformPreferences("en-US", true, 2),
                        ),
                    ),
                )
            } catch (failure: Throwable) {
                directFailure.set(failure)
            } finally {
                directCompleted.countDown()
            }
        }

        stopThread.start()
        assertTrue(loadEntered.await(5, TimeUnit.SECONDS))
        directThread.start()
        assertTrue(directStarted.await(5, TimeUnit.SECONDS))
        val directFinishedBeforeStopOwner = directCompleted.await(100, TimeUnit.MILLISECONDS)
        releaseLoad.countDown()
        stopThread.join(5_000)
        directThread.join(5_000)

        assertFalse(directFinishedBeforeStopOwner)
        stopFailure.get()?.let { throw AssertionError("lineage fail-closed Stop failed", it) }
        val stopRef = requireNotNull(stopResult.get())
        assertEquals(AndroidHostCommandOperation.StopTunnel, store.current.host.commands
            .getValue(stopRef.logicalID).ref.operation)
        assertTrue(directFailure.get() is AndroidPlatformStateConflictException)
        assertEquals(AndroidPlatformPreferences("zh-CN", false, 1), store.current.preferences)
        assertEquals(1, store.commitCount)
    }

    @Test
    fun `lineage Stop refuses replacement session winner after snapshot staging`() {
        val fork = AndroidCoreStateVersion("s1:${"f".repeat(32)}", 1)
        val (initial, snapshotRef) = lineagePendingAuthority(fork)
        val store = FakeStore(
            initial,
            mode = CommitMode.ReplacementSessionWinnerConflictOnce,
        )
        val repository = AndroidPlatformStateRepository(store)

        val failure = assertThrows(IllegalStateException::class.java) {
            AndroidCoreRuntimeLineageFailClosedStopper(
                repository,
                scheduler(RecordingWakes()),
                clock = { NOW },
            ).stage(fork, snapshotRef)
        }

        assertEquals(
            "lineage fail-closed Stop active session changed after snapshot staging",
            failure.message,
        )
        assertEquals(NEW_CURSOR.ref, store.current.tunnelSession?.ref)
        assertEquals(NEW_CURSOR.revision, store.current.tunnelSession?.revision)
        assertEquals(NEW_CURSOR.updatedUnixMs, store.current.tunnelSession?.updatedAt)
        assertEquals(NEW_CURSOR, store.current.host.artifactLifecycle.applied?.sessionCursor)
        assertEquals(1, store.current.host.commands.size)
        assertEquals(
            AndroidHostCommandOperation.ReconcileCoreRuntimeSnapshot,
            store.current.host.commands.getValue(snapshotRef.logicalID).ref.operation,
        )
        assertEquals(1, store.commitAttempts)
        assertEquals(1, store.commitCount)
    }

    @Test
    fun `unrelated Store winner is preserved before snapshot staging replans`() {
        val store = FakeStore(
            activeAuthority(),
            mode = CommitMode.UnrelatedWinnerConflictOnce,
        )

        val result = stager(store, RecordingWakes()).stage(evidence(9))
            as AndroidCoreRuntimeSnapshotStageResult.Durable

        assertFalse(result.replayed)
        assertEquals(2, store.commitAttempts)
        assertEquals(2, store.commitCount)
        assertEquals(AndroidHostStateVersion(HOST_LINEAGE, 3), result.committedHostStateVersion)
        assertEquals(AndroidPlatformPreferences("en-US", true, 2), store.current.preferences)
    }

    @Test
    fun `exact Store winner becomes a snapshot replay without a second write`() {
        val store = FakeStore(activeAuthority(), mode = CommitMode.ConflictThenApplyWinner)

        val result = stager(store, RecordingWakes()).stage(evidence(9))
            as AndroidCoreRuntimeSnapshotStageResult.Durable

        assertTrue(result.replayed)
        assertEquals(1, store.commitAttempts)
        assertEquals(1, store.commitCount)
        assertEquals(AndroidHostStateVersion(HOST_LINEAGE, 2), result.committedHostStateVersion)
    }

    @Test
    fun `write uncertainty returns only after exact snapshot candidate is reread`() {
        val store = FakeStore(activeAuthority(), mode = CommitMode.UncertainAfterApply)

        val result = stager(store, RecordingWakes()).stage(evidence(9))
            as AndroidCoreRuntimeSnapshotStageResult.Durable

        assertFalse(result.replayed)
        assertEquals(1, store.commitCount)
        assertEquals(AndroidHostStateVersion(HOST_LINEAGE, 2), result.committedHostStateVersion)
    }

    @Test
    fun `pending promotion planning and commit share one Repository writer owner`() {
        val initial = activeAuthority()
        val payload = AndroidCoreRuntimeSnapshotReloadPayload(
            evidence = AndroidCoreRuntimeSnapshotEvidence.processObservation(
                PROFILE_ID,
                coreVersion(9),
                NOW - 10,
            ),
            hostAdmissionUnixMs = NOW - 10,
            activeSession = CURSOR,
        )
        val pending = AndroidCoreRuntimeSnapshotReloadPayloadCodec.command(payload)
            .copy(state = AndroidHostCommandState.Reserved)
        val pendingAuthority = initial.copy(
            host = AndroidHostDurableAggregatePolicy.reserveSnapshotPending(
                initial.host,
                pending,
                nowUnixMs = NOW - 10,
            ).next,
        )
        val loadEntered = CountDownLatch(1)
        val releaseLoad = CountDownLatch(1)
        val store = FakeStore(pendingAuthority, loadEntered, releaseLoad)
        val repository = AndroidPlatformStateRepository(store)
        val promotionFailure = AtomicReference<Throwable?>()
        val directStarted = CountDownLatch(1)
        val directCompleted = CountDownLatch(1)
        val directFailure = AtomicReference<Throwable?>()
        val promotionThread = Thread {
            try {
                stager(repository, RecordingWakes()).promotePending()
            } catch (failure: Throwable) {
                promotionFailure.set(failure)
            }
        }
        val directThread = Thread {
            directStarted.countDown()
            try {
                repository.commit(
                    AndroidPlatformStateAuthorityCommit(
                        expectedHostStateVersion = pendingAuthority.host.version,
                        expectedArtifactFence = AndroidTunnelArtifactLifecycle.ownerFence(
                            pendingAuthority.host.artifactLifecycle,
                        ),
                        authority = pendingAuthority.copy(
                            host = pendingAuthority.host.copy(
                                version = AndroidHostStateVersion(HOST_LINEAGE, 3),
                            ),
                            preferences = AndroidPlatformPreferences("en-US", true, 2),
                        ),
                    ),
                )
            } catch (failure: Throwable) {
                directFailure.set(failure)
            } finally {
                directCompleted.countDown()
            }
        }

        promotionThread.start()
        assertTrue(loadEntered.await(5, TimeUnit.SECONDS))
        directThread.start()
        assertTrue(directStarted.await(5, TimeUnit.SECONDS))
        val directFinishedBeforePromotionOwner = directCompleted.await(100, TimeUnit.MILLISECONDS)
        releaseLoad.countDown()
        promotionThread.join(5_000)
        directThread.join(5_000)

        assertFalse(directFinishedBeforePromotionOwner)
        promotionFailure.get()?.let { throw AssertionError("snapshot promotion failed", it) }
        assertTrue(directFailure.get() is AndroidPlatformStateConflictException)
        assertEquals(AndroidHostCommandState.Running, store.current.host.commands
            .getValue(pending.ref.logicalID).state)
        assertEquals(AndroidHostCommandEffectState.Ready, store.current.host.effectHistories
            .getValue(pending.ref.logicalID).single().state)
        assertEquals(AndroidPlatformPreferences("zh-CN", false, 1), store.current.preferences)
        assertEquals(1, store.commitCount)
    }

    @Test
    fun `same hash settles coverage with no native successor and completion scan promotes pending high watermark`() {
        val store = FakeStore(activeAuthority(preferenceSmartRouting = true))
        val repository = AndroidPlatformStateRepository(store)
        val wakes = RecordingWakes()
        val stager = stager(repository, wakes)
        stager.stage(evidence(9))
        stager.stage(evidence(11))
        val first = snapshotCommand(store, 9)
        val claim = claimReady(repository, first)
        val successorWakes = mutableListOf<AndroidPlatformStatePostCommitWorkTicket>()
        val worker = AndroidPlatformReloadPrepareOutboxWorker(
            repository = repository,
            coreArtifact = AndroidPlatformReloadCoreArtifactPort {
                prepared(APPLIED_CONFIG, coreVersion(9))
            },
            scheduler = AndroidPlatformReloadPostCommitScheduler(successorWakes::add),
            nativeTopology = exactNativeRuntimeTopologyPort {
                requireNotNull(store.current.host.artifactLifecycle.applied)
            },
            controllerSecret = TEST_MIHOMO_CONTROLLER_SECRET_PORT,
        )
        val originalArtifactLifecycle = store.current.host.artifactLifecycle
        val claimedAuthority = store.current

        worker.execute(claim, NOW + 2)
        val coveredCommit = requireNotNull(store.lastCandidate)
        val topologyFence = requireNotNull(coveredCommit.nativeRuntimeTopologyFence)
        assertTrue(
            AndroidPlatformStateAuthorityTopologyFenceReverseGate.accepts(
                claimedAuthority,
                coveredCommit.authority,
                topologyFence,
            ),
        )
        assertFalse(
            AndroidPlatformStateAuthorityTopologyFenceReverseGate.accepts(
                claimedAuthority,
                coveredCommit.authority,
                null,
            ),
        )
        assertFalse(
            AndroidPlatformStateAuthorityTopologyFenceReverseGate.accepts(
                coveredCommit.authority,
                coveredCommit.authority,
                topologyFence,
            ),
        )
        assertEquals(originalArtifactLifecycle, store.current.host.artifactLifecycle)
        stager.promotePending()

        val covered = snapshotCommand(store, 9)
        val promoted = snapshotCommand(store, 11)
        assertEquals(AndroidHostCommandState.Committed, covered.state)
        assertEquals("{\"covered_without_native_reload\":true}", covered.resultJSON)
        assertEquals(1, store.current.host.effectHistories.getValue(covered.ref.logicalID).size)
        assertTrue(successorWakes.isEmpty())
        assertEquals(AndroidHostCommandState.Running, promoted.state)
        assertEquals(
            AndroidHostCommandEffectKind.PrepareTunnelPreferencesArtifact,
            store.current.host.effectHistories.getValue(promoted.ref.logicalID).single().kind,
        )
        assertEquals(CORE_APPLIED, store.current.host.artifactLifecycle.applied?.artifact?.sourceStateVersion)
        assertEquals(CORE_APPLIED, store.current.tunnelSession?.configCoreStateVersion)
        assertEquals(AndroidPlatformPreferences("zh-CN", true, 1), store.current.preferences)
    }

    @Test
    fun `different hash follows ordinary durable native reload successor`() {
        val store = FakeStore(activeAuthority())
        val repository = AndroidPlatformStateRepository(store)
        val stager = stager(repository, RecordingWakes())
        stager.stage(evidence(9))
        val command = snapshotCommand(store, 9)
        val claim = claimReady(repository, command)
        val successorWakes = mutableListOf<AndroidPlatformStatePostCommitWorkTicket>()
        val worker = AndroidPlatformReloadPrepareOutboxWorker(
            repository = repository,
            coreArtifact = AndroidPlatformReloadCoreArtifactPort {
                prepared("{\"mode\":\"rule\",\"core\":9}", coreVersion(9))
            },
            scheduler = AndroidPlatformReloadPostCommitScheduler(successorWakes::add),
            nativeTopology = exactNativeRuntimeTopologyPort {
                requireNotNull(store.current.host.artifactLifecycle.applied)
            },
            controllerSecret = TEST_MIHOMO_CONTROLLER_SECRET_PORT,
        )
        val claimedAuthority = store.current

        worker.execute(claim, NOW + 2)
        val reloadCommit = requireNotNull(store.lastCandidate)
        val topologyFence = requireNotNull(reloadCommit.nativeRuntimeTopologyFence)
        assertTrue(
            AndroidPlatformStateAuthorityTopologyFenceReverseGate.accepts(
                claimedAuthority,
                reloadCommit.authority,
                topologyFence,
            ),
        )
        assertFalse(
            AndroidPlatformStateAuthorityTopologyFenceReverseGate.accepts(
                claimedAuthority,
                reloadCommit.authority,
                exactNoOwnerNativeRuntimeTopology().fence,
            ),
        )

        val history = store.current.host.effectHistories.getValue(command.ref.logicalID)
        assertEquals(2, history.size)
        assertEquals(AndroidHostCommandEffectKind.ReloadNativeTunnel, history.last().kind)
        assertEquals(AndroidHostCommandEffectState.Ready, history.last().state)
        assertEquals(history.last().effectID, successorWakes.single().effectID)
        assertEquals(coreVersion(9), store.current.tunnelSession?.configCoreStateVersion)
    }

    @Test
    fun `Core snapshot reload preserves requested preference when adopted policy has a different effective mode`() {
        val initial = activeAuthority(preferenceSmartRouting = true)
        val store = FakeStore(initial)
        val repository = AndroidPlatformStateRepository(store)
        val stager = stager(repository, RecordingWakes())
        stager.stage(evidence(9))
        val command = snapshotCommand(store, 9)
        val claim = claimReady(repository, command)
        val successorWakes = mutableListOf<AndroidPlatformStatePostCommitWorkTicket>()
        val requests = mutableListOf<AndroidTunnelArtifactRequest>()
        val worker = AndroidPlatformReloadPrepareOutboxWorker(
            repository = repository,
            coreArtifact = AndroidPlatformReloadCoreArtifactPort { request ->
                requests += request
                prepared("{\"mode\":\"rule\",\"core\":9}", coreVersion(9)).copy(
                    effectiveSmartRouting = false,
                    routingPolicySHA256 = "sha256:${"3".repeat(64)}",
                )
            },
            scheduler = AndroidPlatformReloadPostCommitScheduler(successorWakes::add),
            nativeTopology = exactNativeRuntimeTopologyPort {
                requireNotNull(store.current.host.artifactLifecycle.applied)
            },
            controllerSecret = TEST_MIHOMO_CONTROLLER_SECRET_PORT,
        )

        worker.execute(claim, NOW + 2)

        assertEquals(listOf(false), requests.map(AndroidTunnelArtifactRequest::smartRouting))
        assertEquals(initial.preferences, store.current.preferences)
        assertEquals(false, store.current.tunnelSession?.smartRouting)
        assertEquals(false, store.current.host.artifactLifecycle.desired?.artifact?.smartRouting)
        assertEquals(1, successorWakes.size)
    }

    @Test
    fun `current Core fallback snapshot cannot wake or enqueue native work after full Stop`() {
        val active = activeAuthority()
        val stopped = active.copy(
            host = active.host.copy(
                artifactLifecycle = AndroidTunnelArtifactLifecycle.restoreStopped(CURSOR),
                tunnelPhase = AndroidTunnelSessionPhase.Stopped,
            ),
            tunnelSession = requireNotNull(active.tunnelSession).copy(
                phase = AndroidTunnelSessionPhase.Stopped,
                config = null,
                configHash = null,
                profileID = null,
                smartRouting = null,
                clashPort = null,
                runtimeApply = AndroidRuntimeApplyOutcome.notRequired(CORE_APPLIED),
                configCoreStateVersion = null,
            ),
        )
        val store = FakeStore(stopped)
        val repository = AndroidPlatformStateRepository(store)
        val wakes = RecordingWakes()
        val scheduler = scheduler(wakes)
        val stager = stager(repository, wakes)
        // A current Core read after deleting an owned fixture may expose the
        // original fallback profile and newer bytes; it is no Host Start intent.
        val fallback = AndroidCoreExecutableArtifactSnapshot(
            PROFILE_ID,
            coreVersion(9),
            sha256("fallback-after-fixture-deletion".toByteArray(StandardCharsets.UTF_8)),
            effectiveSmartRouting = false,
        )
        val staged = stager.stage(
            AndroidCoreRuntimeSnapshotEvidence.processObservation(
                fallback.profileID,
                fallback.sourceStateVersion,
                NOW,
            ),
            scheduleWake = true,
            mode = AndroidCoreRuntimeSnapshotStageMode.ProcessStart,
        )
        var artifactPreparations = 0
        val scanned = AndroidCoreRuntimeProcessStartSnapshotScanner(
            repository = repository,
            stager = stager,
            coreArtifactSnapshot = AndroidCoreExecutableArtifactSnapshotPort {
                artifactPreparations += 1
                fallback
            },
            failClosedStopper = AndroidCoreRuntimeLineageFailClosedStopper(repository, scheduler, clock = { NOW }),
            clock = { NOW },
            scheduleWake = true,
        ).scan()

        assertEquals(AndroidCoreRuntimeSnapshotStageResult.NoOp(AndroidCoreRuntimeSnapshotNoOpReason.InactiveTunnel), staged)
        assertEquals(AndroidCoreRuntimeProcessStartScanResult.NoOp(AndroidCoreRuntimeProcessStartScanNoOpReason.InactiveTunnel), scanned)
        assertEquals(0, artifactPreparations)
        assertEquals(0, store.commitCount)
        assertEquals(stopped, store.current)
        assertTrue(store.current.host.commands.isEmpty())
        assertTrue(store.current.host.effectHistories.isEmpty()) // No native-dispatchable outbox effect.
        assertEquals(0, wakes.attempts)
        assertTrue(wakes.tickets.isEmpty())
    }

    @Test
    fun `owner absent topology enqueues exact cold Start even when prepared bytes are unchanged`() {
        val store = FakeStore(activeAuthority(preferenceSmartRouting = true))
        val repository = AndroidPlatformStateRepository(store)
        val stager = stager(repository, RecordingWakes())
        stager.stage(evidence(9))
        val command = snapshotCommand(store, 9)
        val claim = claimReady(repository, command)
        val successorWakes = mutableListOf<AndroidPlatformStatePostCommitWorkTicket>()
        val worker = AndroidPlatformReloadPrepareOutboxWorker(
            repository = repository,
            coreArtifact = AndroidPlatformReloadCoreArtifactPort {
                prepared(APPLIED_CONFIG, coreVersion(9))
            },
            scheduler = AndroidPlatformReloadPostCommitScheduler(successorWakes::add),
            nativeTopology = AndroidPlatformNativeRuntimeTopologyObservationPort {
                exactNoOwnerNativeRuntimeTopology()
            },
            controllerSecret = TEST_MIHOMO_CONTROLLER_SECRET_PORT,
        )
        val claimedAuthority = store.current

        worker.execute(claim, NOW + 2)

        val startCommit = requireNotNull(store.lastCandidate)
        val topologyFence = requireNotNull(startCommit.nativeRuntimeTopologyFence)
        assertTrue(
            AndroidPlatformStateAuthorityTopologyFenceReverseGate.accepts(
                claimedAuthority,
                startCommit.authority,
                topologyFence,
            ),
        )
        assertFalse(
            AndroidPlatformStateAuthorityTopologyFenceReverseGate.accepts(
                claimedAuthority,
                startCommit.authority,
                exactNativeRuntimeTopology(
                    requireNotNull(claimedAuthority.host.artifactLifecycle.applied)
                ).fence,
            ),
        )
        val history = store.current.host.effectHistories.getValue(command.ref.logicalID)
        assertEquals(2, history.size)
        assertEquals(AndroidHostCommandEffectState.Succeeded, history.first().state)
        assertEquals(AndroidHostCommandEffectKind.StartNativeTunnel, history.last().kind)
        assertEquals(AndroidHostCommandEffectState.Ready, history.last().state)
        assertEquals(null, history.last().targetSession)
        assertEquals(null, history.last().appliedArtifact)
        assertEquals(history.last().effectID, successorWakes.single().effectID)
        assertEquals(
            AndroidTunnelArtifactLifecyclePhase.Recovering,
            store.current.host.artifactLifecycle.phase,
        )
        assertEquals(
            claimedAuthority.host.artifactLifecycle.applied,
            store.current.host.artifactLifecycle.applied,
        )
        assertEquals(
            claimedAuthority.host.artifactLifecycle.applied,
            store.current.host.artifactLifecycle.rollback,
        )
        assertTrue(store.current.host.artifactLifecycle.cleanupOwners.isEmpty())
        assertEquals(AndroidRuntimeApplyState.Pending, store.current.tunnelSession?.runtimeApply?.state)
        assertEquals(null, store.current.tunnelSession?.runtimeApply?.appliedCoreStateVersion)
        assertEquals(coreVersion(9), store.current.tunnelSession?.configCoreStateVersion)
        assertEquals(AndroidPlatformPreferences("zh-CN", true, 1), store.current.preferences)
    }

    @Test
    fun `process scanner does not reload when only Core learning state advanced`() {
        val store = FakeStore(activeAuthority())
        val repository = AndroidPlatformStateRepository(store)
        val wakes = RecordingWakes()
        val scheduler = scheduler(wakes)
        val scanner = AndroidCoreRuntimeProcessStartSnapshotScanner(
            repository = repository,
            stager = AndroidCoreRuntimeSnapshotStager(
                repository,
                scheduler,
                clock = { NOW },
            ),
            coreArtifactSnapshot = AndroidCoreExecutableArtifactSnapshotPort {
                AndroidCoreExecutableArtifactSnapshot(
                    profileID = PROFILE_ID,
                    sourceStateVersion = coreVersion(9),
                    configHash = sha256(APPLIED_CONFIG.toByteArray(StandardCharsets.UTF_8)),
                    effectiveSmartRouting = false,
                )
            },
            failClosedStopper = AndroidCoreRuntimeLineageFailClosedStopper(
                repository,
                scheduler,
                clock = { NOW },
            ),
            clock = { NOW },
        )

        val result = scanner.scan()

        assertEquals(
            AndroidCoreRuntimeProcessStartScanResult.NoOp(
                AndroidCoreRuntimeProcessStartScanNoOpReason.ExecutableConfigUnchanged,
            ),
            result,
        )
        assertTrue(store.current.host.commands.isEmpty())
        assertTrue(wakes.tickets.isEmpty())
    }

    @Test
    fun `process scanner still stages reload when executable artifact changed`() {
        val store = FakeStore(activeAuthority())
        val repository = AndroidPlatformStateRepository(store)
        val wakes = RecordingWakes()
        val scheduler = scheduler(wakes)
        val scanner = AndroidCoreRuntimeProcessStartSnapshotScanner(
            repository = repository,
            stager = AndroidCoreRuntimeSnapshotStager(
                repository,
                scheduler,
                clock = { NOW },
            ),
            coreArtifactSnapshot = AndroidCoreExecutableArtifactSnapshotPort {
                AndroidCoreExecutableArtifactSnapshot(
                    profileID = PROFILE_ID,
                    sourceStateVersion = coreVersion(9),
                    configHash = sha256("changed-config".toByteArray(StandardCharsets.UTF_8)),
                    effectiveSmartRouting = false,
                )
            },
            failClosedStopper = AndroidCoreRuntimeLineageFailClosedStopper(
                repository,
                scheduler,
                clock = { NOW },
            ),
            clock = { NOW },
        )

        val result = scanner.scan()

        assertTrue(result is AndroidCoreRuntimeProcessStartScanResult.Staged)
        assertEquals(1, store.current.host.commands.size)
    }

    @Test
    fun `process start relies on idle restore when executable artifact remains identical`() {
        val store = FakeStore(activeAuthority())
        val repository = AndroidPlatformStateRepository(store)
        val wakes = RecordingWakes()
        val scheduler = scheduler(wakes)
        val stager = stager(repository, wakes)
        stager.stage(evidence(9))
        val command = snapshotCommand(store, 9)
        val claim = claimReady(repository, command)
        AndroidPlatformReloadPrepareOutboxWorker(
            repository = repository,
            coreArtifact = AndroidPlatformReloadCoreArtifactPort {
                prepared(APPLIED_CONFIG, coreVersion(9))
            },
            scheduler = AndroidPlatformReloadPostCommitScheduler {},
            nativeTopology = exactNativeRuntimeTopologyPort {
                requireNotNull(store.current.host.artifactLifecycle.applied)
            },
            controllerSecret = TEST_MIHOMO_CONTROLLER_SECRET_PORT,
        ).execute(claim, NOW + 2)
        assertEquals(AndroidHostCommandState.Committed, snapshotCommand(store, 9).state)

        val scanner = AndroidCoreRuntimeProcessStartSnapshotScanner(
            repository = repository,
            stager = AndroidCoreRuntimeSnapshotStager(
                repository,
                scheduler,
                clock = { NOW + 3 },
            ),
            coreArtifactSnapshot = AndroidCoreExecutableArtifactSnapshotPort {
                AndroidCoreExecutableArtifactSnapshot(
                    PROFILE_ID,
                    coreVersion(9),
                    sha256(APPLIED_CONFIG.toByteArray(StandardCharsets.UTF_8)),
                    effectiveSmartRouting = false,
                )
            },
            failClosedStopper = AndroidCoreRuntimeLineageFailClosedStopper(
                repository,
                scheduler,
                clock = { NOW + 3 },
            ),
            clock = { NOW + 3 },
        )

        val result = scanner.scan()

        assertEquals(
            AndroidCoreRuntimeProcessStartScanResult.NoOp(
                AndroidCoreRuntimeProcessStartScanNoOpReason.ExecutableConfigUnchanged,
            ),
            result,
        )
        val snapshots = store.current.host.commands.values.filter {
            it.ref.operation == AndroidHostCommandOperation.ReconcileCoreRuntimeSnapshot
        }
        assertEquals(1, snapshots.size)
        assertEquals(AndroidHostCommandState.Committed, snapshots.single().state)
        assertEquals(null, store.current.host.lifecycleOwnership.executionOwner)
    }

    @Test
    fun `process scanner stages recoverable fail closed Stop for authoritative lineage change`() {
        val store = FakeStore(activeAuthority())
        val wakes = RecordingWakes()
        val scheduler = scheduler(wakes)
        val stager = AndroidCoreRuntimeSnapshotStager(
            AndroidPlatformStateRepository(store),
            scheduler,
            clock = { NOW },
        )
        val fork = AndroidCoreStateVersion("s1:${"f".repeat(32)}", 1)
        val scanner = AndroidCoreRuntimeProcessStartSnapshotScanner(
            repository = AndroidPlatformStateRepository(store),
            stager = stager,
            coreArtifactSnapshot = AndroidCoreExecutableArtifactSnapshotPort {
                AndroidCoreExecutableArtifactSnapshot(
                    PROFILE_ID,
                    fork,
                    sha256(APPLIED_CONFIG.toByteArray(StandardCharsets.UTF_8)),
                    effectiveSmartRouting = false,
                )
            },
            failClosedStopper = AndroidCoreRuntimeLineageFailClosedStopper(
                AndroidPlatformStateRepository(store),
                scheduler,
                clock = { NOW + 1 },
            ),
            clock = { NOW },
        )

        val result = scanner.scan() as AndroidCoreRuntimeProcessStartScanResult.FailClosedStopStaged

        assertTrue(result.snapshot is AndroidCoreRuntimeSnapshotStageResult.Durable)
        val snapshot = store.current.host.commands.values.single {
            it.ref.operation == AndroidHostCommandOperation.ReconcileCoreRuntimeSnapshot
        }
        assertEquals(AndroidHostCommandState.Reserved, snapshot.state)
        assertEquals(fork, AndroidCoreRuntimeSnapshotReloadPayloadCodec.decode(snapshot).evidence.targetCoreStateVersion)
        val stop = store.current.host.commands.getValue(result.stopCommandRef.logicalID)
        assertEquals(AndroidHostCommandOperation.StopTunnel, stop.ref.operation)
        assertEquals(AndroidHostCommandState.Running, stop.state)
        assertEquals(stop, store.current.host.lifecycleOwnership.executionOwner?.command)
        assertEquals(AndroidHostCommandEffectKind.StopNativeTunnel, store.current.host.effectHistories.getValue(stop.ref.logicalID).single().kind)
    }

    private fun stager(store: FakeStore, wakes: RecordingWakes) =
        stager(AndroidPlatformStateRepository(store), wakes)

    private fun stager(
        repository: AndroidPlatformStateRepository,
        wakes: RecordingWakes,
    ) =
        AndroidCoreRuntimeSnapshotStager(
            repository = repository,
            outboxScheduler = scheduler(wakes),
            clock = { NOW },
        )

    private fun scheduler(wakes: RecordingWakes) = AndroidPlatformOutboxScheduler { ticket, drained ->
        wakes.wake(ticket)
        drained()
    }

    private fun evidence(generation: Long, seconds: Long = EVIDENCE_SECONDS) =
        AndroidCoreRuntimeSnapshotEvidence.coreTransition(
            PROFILE_ID,
            coreVersion(generation),
            seconds,
        )

    private fun snapshotCommand(store: FakeStore, generation: Long): AndroidHostCommandRecord =
        store.current.host.commands.values.single { command ->
            command.ref.operation == AndroidHostCommandOperation.ReconcileCoreRuntimeSnapshot &&
                AndroidCoreRuntimeSnapshotReloadPayloadCodec.decode(command)
                    .evidence.targetCoreStateVersion.generation == generation
        }

    private fun claimReady(
        repository: AndroidPlatformStateRepository,
        command: AndroidHostCommandRecord,
    ): AndroidHostCommandEffectClaim {
        val authority = repository.snapshotAuthority()
        val effect = authority.host.effectHistories.getValue(command.ref.logicalID).single()
        val claimed = AndroidHostDurableAggregatePolicy.claimEffect(
            aggregate = authority.host,
            effectID = effect.effectID,
            leaseOwner = "snapshot-test",
            leaseUntilUnixMs = NOW + 1_000,
            nowUnixMs = NOW + 1,
        )
        repository.commit(
            claimed,
            authority.copy(host = claimed.next),
        )
        return requireNotNull(claimed.claim)
    }

    private fun activeAuthority(
        dedupeFloor: Long = 1,
        preferenceSmartRouting: Boolean = false,
    ): AndroidPlatformStateAuthority {
        val descriptor = descriptor(APPLIED_CONFIG, CORE_APPLIED)
        val owner = AndroidTunnelArtifactOwner(CURSOR, descriptor)
        return AndroidPlatformStateAuthority(
            host = AndroidHostDurableAggregate(
                version = AndroidHostStateVersion(HOST_LINEAGE, 1),
                commands = emptyMap(),
                effectHistories = emptyMap(),
                lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(null, null),
                artifactLifecycle = AndroidTunnelArtifactLifecycle.restoreStable(owner),
                tunnelPhase = AndroidTunnelSessionPhase.Active,
                dedupeFloorUnixMs = dedupeFloor,
            ),
            tunnelSession = AndroidTunnelSession(
                phase = AndroidTunnelSessionPhase.Active,
                ref = CURSOR.ref,
                revision = CURSOR.revision,
                config = APPLIED_CONFIG,
                configHash = descriptor.sha256,
                profileID = PROFILE_ID,
                smartRouting = false,
                clashPort = CLASH_PORT,
                updatedAt = CURSOR.updatedUnixMs,
                runtimeApply = AndroidRuntimeApplyOutcome.applied(CORE_APPLIED),
                configCoreStateVersion = CORE_APPLIED,
            ),
            corruptTunnelSnapshot = null,
            preferences = AndroidPlatformPreferences("zh-CN", preferenceSmartRouting, 1),
            permissionRequests = emptyList(),
            dedupeFloorUnixMs = dedupeFloor,
        )
    }

    private fun lineagePendingAuthority(
        fork: AndroidCoreStateVersion,
    ): Pair<AndroidPlatformStateAuthority, AndroidHostCommandRef> {
        val initial = activeAuthority()
        val payload = AndroidCoreRuntimeSnapshotReloadPayload(
            evidence = AndroidCoreRuntimeSnapshotEvidence.processObservation(
                PROFILE_ID,
                fork,
                NOW - 10,
            ),
            hostAdmissionUnixMs = NOW - 10,
            activeSession = CURSOR,
        )
        val command = AndroidCoreRuntimeSnapshotReloadPayloadCodec.command(payload)
            .copy(state = AndroidHostCommandState.Reserved)
        val host = AndroidHostDurableAggregatePolicy.reserveSnapshotPending(
            initial.host,
            command,
            nowUnixMs = NOW - 10,
        ).next
        return initial.copy(host = host) to command.ref
    }

    private fun rebindActiveCursor(
        authority: AndroidPlatformStateAuthority,
        cursor: AndroidTunnelSessionCursor,
    ): AndroidPlatformStateAuthority {
        val descriptor = descriptor(APPLIED_CONFIG, CORE_APPLIED)
        val owner = AndroidTunnelArtifactOwner(cursor, descriptor)
        return authority.copy(
            host = authority.host.copy(
                artifactLifecycle = AndroidTunnelArtifactLifecycle.restoreStable(owner),
                tunnelPhase = AndroidTunnelSessionPhase.Active,
            ),
            tunnelSession = authority.tunnelSession?.copy(
                ref = cursor.ref,
                revision = cursor.revision,
                updatedAt = cursor.updatedUnixMs,
            ),
        )
    }

    private fun runtimeSnapshot(version: AndroidCoreStateVersion) = AndroidRuntimeSnapshot(
        profileID = PROFILE_ID,
        stateVersion = version,
        policy = AndroidRuntimePolicySnapshot(
            enabled = true,
            candidatePaths = emptyList(),
            strategy = "balanced",
            logLevel = "error",
            cacheTTLSeconds = 0,
            suspectThreshold = 1,
            probeTimeoutMS = 1_000,
            probeExpected = "auto",
            bandwidthBytes = 0,
        ),
        availablePaths = emptyList(),
        rules = emptyList(),
        decisionCaches = emptyList(),
    )

    private fun descriptor(config: String, version: AndroidCoreStateVersion): AndroidTunnelArtifactDescriptor {
        val bytes = config.toByteArray(StandardCharsets.UTF_8)
        return AndroidTunnelArtifactDescriptor(
            AndroidTunnelArtifactContentIdentity(sha256(bytes), bytes.size.toLong()),
            AndroidTunnelArtifactProvenance(version, smartRouting = false),
        )
    }

    private fun prepared(config: String, version: AndroidCoreStateVersion) =
        AndroidPreparedTunnelArtifact(
            profileID = PROFILE_ID,
            sourceStateVersion = version,
            config = config,
            configHash = sha256(config.toByteArray(StandardCharsets.UTF_8)),
        )

    private fun coreVersion(generation: Long) = AndroidCoreStateVersion(CORE_LINEAGE, generation)

    private fun sha256(bytes: ByteArray): String = MessageDigest.getInstance("SHA-256")
        .digest(bytes).joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) }

    private class RecordingWakes(private var failuresRemaining: Int = 0) {
        var attempts = 0
        val tickets = mutableListOf<AndroidPlatformStatePostCommitWorkTicket>()

        fun wake(ticket: AndroidPlatformStatePostCommitWorkTicket) {
            attempts += 1
            if (failuresRemaining > 0) {
                failuresRemaining -= 1
                error("wake rejected")
            }
            tickets += ticket
        }
    }

    private enum class CommitMode {
        Normal,
        ConflictThenApplyWinner,
        UnrelatedWinnerConflictOnce,
        ReplacementSessionWinnerConflictOnce,
        UncertainAfterApply,
    }

    private class FakeStore(
        initial: AndroidPlatformStateAuthority,
        private val loadEntered: CountDownLatch? = null,
        private val releaseLoad: CountDownLatch? = null,
        private val mode: CommitMode = CommitMode.Normal,
    ) : AndroidPlatformStateStore {
        var current = initial
            private set
        var commitCount = 0
            private set
        var commitAttempts = 0
            private set
        var lastCandidate: AndroidPlatformStateAuthorityCommit? = null
            private set

        override fun load(): AndroidPlatformStateAuthority {
            loadEntered?.countDown()
            if (releaseLoad != null) {
                check(releaseLoad.await(5, TimeUnit.SECONDS)) {
                    "timed out waiting to release snapshot staging load"
                }
            }
            return current
        }

        override fun installIfAbsent(initial: AndroidPlatformStateAuthorityInstall) =
            AndroidPlatformStateInstallResult.AlreadyInstalled(current)

        override fun commit(candidate: AndroidPlatformStateAuthorityCommit): AndroidPlatformStateCommitResult {
            lastCandidate = candidate
            commitAttempts += 1
            if (
                candidate.expectedHostStateVersion != current.host.version ||
                candidate.expectedArtifactFence != AndroidTunnelArtifactLifecycle.ownerFence(current.host.artifactLifecycle)
            ) return AndroidPlatformStateCommitResult.Conflict(current.host.version)
            if (mode == CommitMode.ConflictThenApplyWinner && commitAttempts == 1) {
                current = candidate.authority
                commitCount += 1
                return AndroidPlatformStateCommitResult.Conflict(current.host.version)
            }
            if (mode == CommitMode.UnrelatedWinnerConflictOnce && commitAttempts == 1) {
                current = current.copy(
                    host = current.host.copy(
                        version = AndroidHostStateVersion(
                            current.host.version.lineage,
                            current.host.version.generation + 1,
                        ),
                    ),
                    preferences = AndroidPlatformPreferences("en-US", true, 2),
                )
                commitCount += 1
                return AndroidPlatformStateCommitResult.Conflict(current.host.version)
            }
            if (mode == CommitMode.ReplacementSessionWinnerConflictOnce && commitAttempts == 1) {
                val session = requireNotNull(current.tunnelSession)
                val descriptor = requireNotNull(current.host.artifactLifecycle.applied).artifact
                current = current.copy(
                    host = current.host.copy(
                        version = AndroidHostStateVersion(
                            current.host.version.lineage,
                            current.host.version.generation + 1,
                        ),
                        artifactLifecycle = AndroidTunnelArtifactLifecycle.restoreStable(
                            AndroidTunnelArtifactOwner(NEW_CURSOR, descriptor),
                        ),
                        tunnelPhase = AndroidTunnelSessionPhase.Active,
                    ),
                    tunnelSession = session.copy(
                        ref = NEW_CURSOR.ref,
                        revision = NEW_CURSOR.revision,
                        updatedAt = NEW_CURSOR.updatedUnixMs,
                    ),
                )
                commitCount += 1
                return AndroidPlatformStateCommitResult.Conflict(current.host.version)
            }
            current = candidate.authority
            commitCount += 1
            if (mode == CommitMode.UncertainAfterApply) {
                throw AndroidPlatformStateStoreWriteUncertainException(
                    "snapshot commit acknowledgement lost",
                    IllegalStateException("transport closed"),
                )
            }
            return AndroidPlatformStateCommitResult.Committed(current.host.version)
        }

        override fun readArtifact(identity: AndroidTunnelArtifactContentIdentity): ByteArray? = null

        override fun commitPermissionResult(
            expectedHostStateVersion: AndroidHostStateVersion,
            requestCode: Int,
            expectedSessionRef: AndroidTunnelSessionRef,
            expectedRequestedUnixMs: Long,
            granted: Boolean,
        ) = AndroidPlatformPermissionResultCommitResult.Conflict(current.host.version)

        override fun close() = Unit
    }

    private companion object {
        const val NOW = 20_000_900L
        const val EVIDENCE_SECONDS = 20_000L
        const val PROFILE_ID = "profile-runtime"
        const val CLASH_PORT = 7890
        const val HOST_LINEAGE = "h1:11111111111111111111111111111111"
        const val CORE_LINEAGE = "s1:22222222222222222222222222222222"
        const val APPLIED_CONFIG = "{\"mode\":\"rule\",\"core\":8}"
        val CORE_APPLIED = AndroidCoreStateVersion(CORE_LINEAGE, 8)
        val CURSOR = AndroidTunnelSessionCursor(
            AndroidTunnelSessionRef("a".repeat(64), 1),
            revision = 1,
            updatedUnixMs = NOW - 1_000,
        )
        val NEW_CURSOR = AndroidTunnelSessionCursor(
            AndroidTunnelSessionRef("b".repeat(64), 2),
            revision = 1,
            updatedUnixMs = NOW - 500,
        )
    }
}
