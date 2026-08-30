package app.netpilot.android

import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.ErrorOrigin
import app.netpilot.contract.v1.Operation
import app.netpilot.contract.v1.ResetGroupSelection
import app.netpilot.contract.v1.SetSelectorGroupSelectionRequest
import java.nio.charset.StandardCharsets
import java.security.MessageDigest
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicReference
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidCoreRuntimeCommitStagerTest {
    @Test
    fun `active matching profile synchronously persists exact internal command and Ready prepare`() {
        val store = FakeStore(activeAuthority())
        val wakes = RecordingWakes()
        val stager = stager(store, wakes)

        val result = stager.stage(commit()) as AndroidCoreRuntimeCommitStageResult.Durable

        assertFalse(result.replayed)
        assertEquals(1, store.commitCount)
        assertEquals(version(2), result.committedHostStateVersion)
        val command = store.current.host.commands.values.single()
        val payload = AndroidCoreRuntimeReloadPayloadCodec.decode(command)
        assertEquals(CORE_REF, payload.coreRef)
        assertEquals(PROFILE_ID, payload.profileID)
        assertEquals(CORE_TARGET, payload.targetCoreStateVersion)
        assertEquals(AndroidHostCommandOperation.ReconcileCoreRuntimeMutation, command.ref.operation)
        assertEquals(
            AndroidCoreRuntimeReloadPayloadCodec.internalLogicalID(CORE_REF),
            command.ref.logicalID,
        )
        assertNotEquals(CORE_REF.logicalID, command.ref.logicalID)
        assertEquals(CORE_REF.createdUnixMs, command.ref.createdUnixMs)
        assertEquals(CORE_REF.expiresUnixMs, command.ref.expiresUnixMs)
        assertNotEquals(CORE_REF.payloadFingerprint, command.ref.payloadFingerprint)
        assertTrue(command.canonicalPayload.contains(CORE_REF.payloadFingerprint))
        assertEquals(APPLIED_CURSOR, command.targetSession)
        val effect = store.current.host.effectHistories.values.flatten().single()
        assertEquals(AndroidHostCommandEffectKind.PrepareTunnelPreferencesArtifact, effect.kind)
        assertEquals(AndroidHostCommandEffectState.Ready, effect.state)
        assertEquals(appliedDescriptor(), effect.appliedArtifact)
        assertEquals(AndroidPlatformPreferences("zh-CN", false, 3), store.current.preferences)
        assertEquals(activeAuthority().tunnelSession, store.current.tunnelSession)
        assertEquals(effect.effectID, wakes.tickets.single().effectID)
        assertEquals("commit", store.events.first())
        assertEquals("wake", wakes.events.single())
        val projection = AndroidHostDurableSqlProjection(
            commands = store.current.host.commands,
            effectHistories = store.current.host.effectHistories,
            lifecycleOwnership = store.current.host.lifecycleOwnership,
        )
        val rows = AndroidHostDurableSqlRowsCodec.encode(projection)
        assertEquals(
            AndroidHostCommandOperation.ReconcileCoreRuntimeMutation.protoSymbol,
            rows.effectManifests.single().command.operation,
        )
        assertEquals(projection, AndroidHostDurableSqlRowsCodec.decode(projection.commands, rows))
    }

    @Test
    fun `schedule rejection after durable CAS is nonfatal and same ref replay rewakes without write`() {
        val store = FakeStore(activeAuthority())
        val wakes = RecordingWakes(failuresRemaining = 1)
        val reports = mutableListOf<String>()
        val stager = stager(store, wakes, reports)

        val first = stager.stage(commit()) as AndroidCoreRuntimeCommitStageResult.Durable
        val replay = stager.stage(commit().copy(profileID = null))
            as AndroidCoreRuntimeCommitStageResult.Durable

        assertFalse(first.replayed)
        assertTrue(replay.replayed)
        assertEquals(1, store.commitCount)
        assertEquals(2, wakes.events.size)
        assertEquals(1, wakes.tickets.size)
        assertEquals(listOf("scheduler unavailable"), reports)
    }

    @Test
    fun `new summary without profile and inactive different or covered targets are explicit noops`() {
        assertNoOp(
            authority = activeAuthority(),
            commit = commit().copy(profileID = null),
            reason = AndroidCoreRuntimeCommitNoOpReason.MissingProfileEvidence,
        )
        assertNoOp(
            authority = activeAuthority().copy(
                host = activeAuthority().host.copy(
                    artifactLifecycle = AndroidTunnelArtifactLifecycle.restoreStopped(APPLIED_CURSOR),
                    tunnelPhase = AndroidTunnelSessionPhase.Stopped,
                ),
                tunnelSession = stoppedSession(),
            ),
            commit = commit(),
            reason = AndroidCoreRuntimeCommitNoOpReason.InactiveTunnel,
        )
        assertNoOp(
            authority = activeAuthority(),
            commit = commit().copy(profileID = "another-profile"),
            reason = AndroidCoreRuntimeCommitNoOpReason.DifferentProfile,
        )
        assertNoOp(
            authority = activeAuthority(),
            commit = commit().copy(stateVersion = CORE_APPLIED),
            reason = AndroidCoreRuntimeCommitNoOpReason.TargetAlreadyCovered,
        )
    }

    @Test
    fun `list summary is not recovery evidence but later exact query stages the same Core ref`() {
        val store = FakeStore(activeAuthority())
        val wakes = RecordingWakes()
        val stager = stager(store, wakes)

        val summary = stager.stage(commit().copy(profileID = null))
        val exactQuery = stager.stage(commit()) as AndroidCoreRuntimeCommitStageResult.Durable

        assertEquals(
            AndroidCoreRuntimeCommitStageResult.NoOp(
                AndroidCoreRuntimeCommitNoOpReason.MissingProfileEvidence,
            ),
            summary,
        )
        assertFalse(exactQuery.replayed)
        assertEquals(1, store.commitCount)
        assertEquals(1, wakes.tickets.size)
    }

    @Test
    fun `different Core lineage fails closed and requires explicit replacement lifecycle`() {
        val store = FakeStore(activeAuthority())
        val error = assertThrows(AndroidControlV1OperationException::class.java) {
            stager(store, RecordingWakes()).stage(
                commit().copy(
                    stateVersion = AndroidCoreStateVersion("s1:${"f".repeat(32)}", 1),
                ),
            )
        }

        assertEquals(ErrorCode.ERROR_CODE_FAILED_PRECONDITION, error.code)
        assertEquals(ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST, error.origin)
        assertFalse(error.retryable)
        assertTrue(error.message.contains("Stop and Start"))
        assertEquals(0, store.commitCount)
    }

    @Test
    fun `expired new ref and dedupe-floor eviction never create unexecutable work`() {
        val expired = FakeStore(activeAuthority())
        val expiredError = assertThrows(AndroidControlV1OperationException::class.java) {
            stager(expired, RecordingWakes(), nowUnixMs = CORE_REF.expiresUnixMs).stage(commit())
        }
        assertEquals(ErrorCode.ERROR_CODE_DEADLINE_EXCEEDED, expiredError.code)
        assertFalse(expiredError.retryable)

        val current = activeAuthority()
        val evicted = FakeStore(
            current.copy(
                host = current.host.copy(dedupeFloorUnixMs = CORE_REF.createdUnixMs),
                dedupeFloorUnixMs = CORE_REF.createdUnixMs,
            ),
        )
        val evictedError = assertThrows(AndroidControlV1OperationException::class.java) {
            stager(evicted, RecordingWakes()).stage(commit())
        }
        assertEquals(ErrorCode.ERROR_CODE_CONFLICT, evictedError.code)
        assertFalse(evictedError.retryable)
        assertEquals(0, expired.commitCount)
        assertEquals(0, evicted.commitCount)
    }

    @Test
    fun `scoped consent route and diagnostic cache mutations only refresh collection never compile or reload artifacts`() {
        for (operation in SCOPED_COLLECTION_OPERATIONS) {
            for (active in listOf(true, false)) {
                val state = activeAuthority()
                val store = FakeStore(if (active) state else state.copy(
                    host = state.host.copy(artifactLifecycle = AndroidTunnelArtifactLifecycle.restoreStopped(APPLIED_CURSOR),
                        tunnelPhase = AndroidTunnelSessionPhase.Stopped), tunnelSession = stoppedSession()))
                val refreshes = mutableListOf<Pair<String, AndroidCoreStateVersion>>()
                val router = AndroidAdaptiveRoutingEffectRouter(
                    repository = AndroidPlatformStateRepository(store),
                    coreArtifactSnapshot = AndroidCoreExecutableArtifactSnapshotPort { error("temporary mutation must not compile an artifact") },
                    artifactReload = stager(store, RecordingWakes()),
                    routePlanRefresh = AndroidRoutePlanSnapshotRefreshPort { profile, version -> refreshes += profile to version; true },
                )
                val mutation = commit().copy(operation = operation, ref = CORE_REF.copy(operation = operation))
                val result = router.route(mutation)
                assertEquals(if (active) AndroidRuntimeMutationEffectResult.RoutePlanRefresh(CORE_TARGET)
                    else AndroidRuntimeMutationEffectResult.TemporaryRouteDeferred, result)
                assertEquals(if (active) listOf(PROFILE_ID to CORE_TARGET) else emptyList<Pair<String, AndroidCoreStateVersion>>(), refreshes)
                assertEquals(AndroidRuntimeMutationEffectResult.TemporaryRouteDeferred, router.route(mutation.copy(profileID = null)))
                assertEquals(0, store.commitCount)
                assertTrue(store.current.host.commands.isEmpty())
            }
        }
    }

    @Test
    fun `committed selector applies to the active owner before RoutePlan refresh without staging Reload`() {
        val state = activeAuthority()
        val store = FakeStore(state)
        val wakes = RecordingWakes()
        val effects = mutableListOf<String>()
        var hasNativeOwner = true
        val operation = Operation.OPERATION_SET_SELECTOR_GROUP_SELECTION
        val command = SetSelectorGroupSelectionRequest.newBuilder()
            .setProfileId(PROFILE_ID)
            .setExpectedControlRevision(1)
            .setCloseExistingConnections(true)
            .setResetGroup(ResetGroupSelection.newBuilder().setGroupName("Gateway"))
            .build()
        val mutation = commit().copy(operation = operation, ref = CORE_REF.copy(operation = operation), selectorSelection = command)
        fun routerFor(store: FakeStore) = AndroidAdaptiveRoutingEffectRouter(
            repository = AndroidPlatformStateRepository(store),
            coreArtifactSnapshot = AndroidCoreExecutableArtifactSnapshotPort { error("selector must not compile an artifact") },
            artifactReload = stager(store, wakes),
            routePlanRefresh = AndroidRoutePlanSnapshotRefreshPort { profile, version ->
                assertEquals(PROFILE_ID, profile)
                assertEquals(CORE_TARGET, version)
                effects += "refresh"
                true
            },
            applySelectorSelection = { ref, selection ->
                assertEquals(APPLIED_CURSOR.ref, ref)
                assertEquals(command, selection)
                effects += "select"
                hasNativeOwner
            },
        )

        val router = routerFor(store)
        assertEquals(AndroidRuntimeMutationEffectResult.RoutePlanRefresh(CORE_TARGET), router.route(mutation))
        assertEquals(listOf("select", "refresh"), effects)
        effects.clear()
        hasNativeOwner = false
        assertEquals(AndroidRuntimeMutationEffectResult.TemporaryRouteDeferred, router.route(mutation))
        assertEquals(listOf("select", "refresh"), effects)
        effects.clear()
        val stopped = FakeStore(state.copy(
            host = state.host.copy(artifactLifecycle = AndroidTunnelArtifactLifecycle.restoreStopped(APPLIED_CURSOR),
                tunnelPhase = AndroidTunnelSessionPhase.Stopped), tunnelSession = stoppedSession(),
        ))
        assertEquals(AndroidRuntimeMutationEffectResult.TemporaryRouteDeferred, routerFor(stopped).route(mutation))
        assertTrue(effects.isEmpty())
        assertEquals(0, store.commitCount)
        assertTrue(store.current.host.commands.isEmpty())
        assertEquals(0, stopped.commitCount)
        assertTrue(wakes.tickets.isEmpty())
    }

    @Test
    fun `busy scoped publication preserves committed receipt and later refreshes without TUN reload`() {
        val store = FakeStore(activeAuthority())
        var ready = false
        val refreshes = mutableListOf<Pair<String, AndroidCoreStateVersion>>()
        val router = AndroidAdaptiveRoutingEffectRouter(
            repository = AndroidPlatformStateRepository(store),
            coreArtifactSnapshot = AndroidCoreExecutableArtifactSnapshotPort { error("must not compile") },
            artifactReload = stager(store, RecordingWakes()),
            routePlanRefresh = AndroidRoutePlanSnapshotRefreshPort { profile, version ->
                refreshes += profile to version
                ready
            },
        )
        for (operation in SCOPED_COLLECTION_OPERATIONS) {
            val committed = commit().copy(operation = operation, ref = CORE_REF.copy(operation = operation))
            ready = false
            assertEquals(AndroidRuntimeMutationEffectResult.TemporaryRouteDeferred, router.route(committed))
            ready = true
            assertEquals(AndroidRuntimeMutationEffectResult.RoutePlanRefresh(CORE_TARGET), router.route(committed))
        }
        assertEquals(List(SCOPED_COLLECTION_OPERATIONS.size * 2) { PROFILE_ID to CORE_TARGET }, refreshes)
        assertEquals(0, store.commitCount)
        assertTrue(store.current.host.commands.isEmpty())
    }

    @Test
    fun `adaptive effect router refreshes RoutePlan when executable artifact is unchanged`() {
        val store = FakeStore(activeAuthority())
        val repository = AndroidPlatformStateRepository(store)
        val refreshes = mutableListOf<Pair<String, AndroidCoreStateVersion>>()
        val router = AndroidAdaptiveRoutingEffectRouter(
            repository = repository,
            coreArtifactSnapshot = AndroidCoreExecutableArtifactSnapshotPort { applied ->
                AndroidCoreExecutableArtifactSnapshot(
                    profileID = applied.profileID,
                    sourceStateVersion = CORE_TARGET,
                    configHash = applied.descriptor.sha256,
                    effectiveSmartRouting = applied.descriptor.smartRouting,
                )
            },
            artifactReload = stager(store, RecordingWakes()),
            routePlanRefresh = AndroidRoutePlanSnapshotRefreshPort { profileID, version ->
                refreshes += profileID to version
                true
            },
        )

        val result = router.route(commit())

        assertEquals(
            AndroidRuntimeMutationEffectResult.RoutePlanRefresh(CORE_TARGET),
            result,
        )
        assertEquals(listOf(PROFILE_ID to CORE_TARGET), refreshes)
        assertEquals(0, store.commitCount)
        assertTrue(store.current.host.commands.isEmpty())
    }

    @Test
    fun `adaptive effect router reserves Reload only when executable artifact bytes changed`() {
        val store = FakeStore(activeAuthority())
        val wakes = RecordingWakes()
        val router = AndroidAdaptiveRoutingEffectRouter(
            repository = AndroidPlatformStateRepository(store),
            coreArtifactSnapshot = AndroidCoreExecutableArtifactSnapshotPort { applied ->
                AndroidCoreExecutableArtifactSnapshot(
                    profileID = applied.profileID,
                    sourceStateVersion = CORE_TARGET,
                    configHash = sha256("changed executable config".toByteArray()),
                    effectiveSmartRouting = applied.descriptor.smartRouting,
                )
            },
            artifactReload = stager(store, wakes),
            routePlanRefresh = AndroidRoutePlanSnapshotRefreshPort { _, _ ->
                error("changed artifact must not request RoutePlan-only refresh")
            },
        )

        val result = router.route(commit())
            as AndroidRuntimeMutationEffectResult.ArtifactConsequence

        assertTrue(result.result is AndroidCoreRuntimeCommitStageResult.Durable)
        assertEquals(1, store.commitCount)
        assertEquals(1, store.current.host.commands.size)
        assertEquals(1, wakes.tickets.size)
    }

    @Test
    fun `adaptive effect router retains committed receipt when RoutePlan refresh is unavailable`() {
        val store = FakeStore(activeAuthority())
        val router = AndroidAdaptiveRoutingEffectRouter(
            repository = AndroidPlatformStateRepository(store),
            coreArtifactSnapshot = AndroidCoreExecutableArtifactSnapshotPort { applied ->
                AndroidCoreExecutableArtifactSnapshot(
                    profileID = applied.profileID,
                    sourceStateVersion = CORE_TARGET,
                    configHash = applied.descriptor.sha256,
                    effectiveSmartRouting = applied.descriptor.smartRouting,
                )
            },
            artifactReload = stager(store, RecordingWakes()),
            routePlanRefresh = AndroidRoutePlanSnapshotRefreshPort { _, _ -> false },
        )

        val error = assertThrows(AndroidControlV1OperationException::class.java) {
            router.route(commit())
        }

        assertEquals(ErrorCode.ERROR_CODE_UNAVAILABLE, error.code)
        assertTrue(error.retryable)
        assertEquals(0, store.commitCount)
        assertTrue(store.current.host.commands.isEmpty())
    }

    @Test
    fun `Host CAS race is replanned and exact same-ref winner is a replay`() {
        val store = FakeStore(activeAuthority(), mode = CommitMode.ConflictThenApplyWinner)
        val wakes = RecordingWakes()

        val result = stager(store, wakes).stage(commit())
            as AndroidCoreRuntimeCommitStageResult.Durable

        assertTrue(result.replayed)
        assertEquals(1, store.commitAttempts)
        assertEquals(1, store.commitCount)
        assertEquals(version(2), store.current.host.version)
        assertEquals(1, wakes.tickets.size)
    }

    @Test
    fun `unrelated Store winner is preserved before reservation replans`() {
        val store = FakeStore(activeAuthority(), mode = CommitMode.UnrelatedWinnerConflictOnce)
        val result = stager(store, RecordingWakes()).stage(commit())
            as AndroidCoreRuntimeCommitStageResult.Durable

        assertFalse(result.replayed)
        assertEquals(2, store.commitAttempts)
        assertEquals(2, store.commitCount)
        assertEquals(version(3), result.committedHostStateVersion)
        assertEquals(AndroidPlatformPreferences("en-US", true, 4), store.current.preferences)
    }

    @Test
    fun `reservation planning and commit share one Repository writer owner`() {
        val initial = activeAuthority()
        val loadEntered = CountDownLatch(1)
        val releaseLoad = CountDownLatch(1)
        val store = FakeStore(
            initial = initial,
            loadEntered = loadEntered,
            releaseLoad = releaseLoad,
        )
        val repository = AndroidPlatformStateRepository(store)
        val stagerResult = AtomicReference<AndroidCoreRuntimeCommitStageResult?>()
        val stagerFailure = AtomicReference<Throwable?>()
        val directStarted = CountDownLatch(1)
        val directCompleted = CountDownLatch(1)
        val directFailure = AtomicReference<Throwable?>()
        val stagerThread = Thread {
            try {
                stager(repository, RecordingWakes()).stage(commit()).also(stagerResult::set)
            } catch (failure: Throwable) {
                stagerFailure.set(failure)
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
                            host = initial.host.copy(version = version(2)),
                            preferences = AndroidPlatformPreferences("en-US", true, 4),
                        ),
                    ),
                )
            } catch (failure: Throwable) {
                directFailure.set(failure)
            } finally {
                directCompleted.countDown()
            }
        }

        stagerThread.start()
        assertTrue(loadEntered.await(5, TimeUnit.SECONDS))
        directThread.start()
        assertTrue(directStarted.await(5, TimeUnit.SECONDS))
        assertFalse(directCompleted.await(100, TimeUnit.MILLISECONDS))
        releaseLoad.countDown()
        stagerThread.join(5_000)
        directThread.join(5_000)

        stagerFailure.get()?.let { throw AssertionError("Core reservation failed", it) }
        assertTrue(stagerResult.get() is AndroidCoreRuntimeCommitStageResult.Durable)
        assertTrue(directFailure.get() is AndroidPlatformStateConflictException)
        assertEquals(AndroidPlatformPreferences("zh-CN", false, 3), store.current.preferences)
        assertEquals(1, store.commitCount)
    }

    @Test
    fun `derived internal logical ID cannot collide with typed Host command namespace`() {
        val current = activeAuthority()
        val hostPayload = "{}"
        val hostRef = AndroidHostCommandRef(
            logicalID = CORE_REF.logicalID,
            operation = AndroidHostCommandOperation.UpdateUiPreferences,
            payloadFingerprint = "sha256:${sha256(hostPayload.toByteArray(StandardCharsets.UTF_8))}",
            createdUnixMs = CORE_REF.createdUnixMs,
            expiresUnixMs = CORE_REF.expiresUnixMs,
        )
        val hostCommand = AndroidHostCommandRecord(
            ref = hostRef,
            canonicalPayload = hostPayload,
            phase = AndroidHostCommandPhase.Preparing,
            state = AndroidHostCommandState.Running,
            createdUnixMs = hostRef.createdUnixMs,
            updatedUnixMs = hostRef.createdUnixMs,
            terminalUnixMs = null,
        )
        val existing = AndroidHostDurableAggregatePolicy.reserveAndComplete(
            aggregate = current.host,
            command = hostCommand,
            resultJSON = "{}",
            nowUnixMs = NOW - 10,
        )
        val store = FakeStore(current.copy(host = existing.next))

        val staged = stager(store, RecordingWakes()).stage(commit())
            as AndroidCoreRuntimeCommitStageResult.Durable

        assertFalse(staged.replayed)
        assertEquals(2, store.current.host.commands.size)
        assertTrue(store.current.host.commands.containsKey(CORE_REF.logicalID))
        assertTrue(
            store.current.host.commands.containsKey(
                AndroidCoreRuntimeReloadPayloadCodec.internalLogicalID(CORE_REF),
            ),
        )
    }

    @Test
    fun `write uncertainty returns only after exact durable candidate is reread`() {
        val store = FakeStore(activeAuthority(), mode = CommitMode.UncertainAfterApply)

        val result = stager(store, RecordingWakes()).stage(commit())
            as AndroidCoreRuntimeCommitStageResult.Durable

        assertFalse(result.replayed)
        assertEquals(1, store.commitCount)
        assertEquals(version(2), result.committedHostStateVersion)
    }

    @Test
    fun `same logical ref with different target is a terminal Host identity conflict`() {
        val store = FakeStore(activeAuthority())
        stager(store, RecordingWakes()).stage(commit())

        val error = assertThrows(AndroidControlV1OperationException::class.java) {
            stager(store, RecordingWakes()).stage(
                commit().copy(stateVersion = AndroidCoreStateVersion(CORE_TARGET.lineage, 10)),
            )
        }

        assertEquals(ErrorCode.ERROR_CODE_CONFLICT, error.code)
        assertFalse(error.retryable)
        assertEquals(1, store.commitCount)
    }

    @Test
    fun `same Core ref terminal Host replay preserves the committed Core receipt semantics`() {
        val store = FakeStore(activeAuthority())
        val stager = stager(store, RecordingWakes())
        stager.stage(commit())
        val ready = store.current.host.effectHistories.values.flatten().single()
        val claimed = AndroidHostDurableAggregatePolicy.claimEffect(
            aggregate = store.current.host,
            effectID = ready.effectID,
            leaseOwner = "terminal-prepare",
            leaseUntilUnixMs = NOW + 1_000,
            nowUnixMs = NOW + 1,
        )
        store.replace(store.current.copy(host = claimed.next))
        val worker = AndroidPlatformReloadPrepareOutboxWorker(
            repository = AndroidPlatformStateRepository(store),
            coreArtifact = AndroidPlatformReloadCoreArtifactPort {
                throw AndroidTunnelArtifactRejectedException("deterministic compile rejection")
            },
            scheduler = AndroidPlatformReloadPostCommitScheduler {
                error("terminal preparation must not wake native")
            },
            nativeTopology = exactNativeRuntimeTopologyPort {
                requireNotNull(store.current.host.artifactLifecycle.applied)
            },
            controllerSecret = TEST_MIHOMO_CONTROLLER_SECRET_PORT,
        )
        worker.execute(requireNotNull(claimed.claim), NOW + 2)
        val commitsBeforeReplay = store.commitCount

        val replay = stager.stage(commit()) as AndroidCoreRuntimeCommitStageResult.Durable

        assertTrue(replay.replayed)
        assertEquals(commitsBeforeReplay, store.commitCount)
        val command = store.current.host.commands.values.single()
        assertEquals(AndroidHostCommandState.RejectedTerminal, command.state)
        assertEquals(AndroidHostCommandPhase.Settled, command.phase)
    }

    @Test
    fun `another lifecycle owner yields retryable committed-but-not-staged result`() {
        val firstStore = FakeStore(activeAuthority())
        stager(firstStore, RecordingWakes()).stage(commit())
        val secondRef = coreRef(nonce = "b", created = NOW - 900, expires = NOW + 70_000)

        val error = assertThrows(AndroidControlV1OperationException::class.java) {
            stager(firstStore, RecordingWakes()).stage(
                commit().copy(
                    ref = secondRef,
                    operation = secondRef.operation,
                    stateVersion = AndroidCoreStateVersion(CORE_TARGET.lineage, 10),
                ),
            )
        }

        assertEquals(ErrorCode.ERROR_CODE_UNAVAILABLE, error.code)
        assertTrue(error.retryable)
        assertEquals(1, firstStore.commitCount)
    }

    @Test
    fun `internal prepare requests committed target and advances native reload without preferences`() {
        val store = FakeStore(activeAuthority())
        stager(store, RecordingWakes()).stage(commit())
        val ready = store.current.host.effectHistories.values.flatten().single()
        val claimed = AndroidHostDurableAggregatePolicy.claimEffect(
            aggregate = store.current.host,
            effectID = ready.effectID,
            leaseOwner = "core-runtime-prepare",
            leaseUntilUnixMs = NOW + 1_000,
            nowUnixMs = NOW + 1,
        )
        store.replace(store.current.copy(host = claimed.next))
        val requests = mutableListOf<AndroidTunnelArtifactRequest>()
        val successorWakes = mutableListOf<AndroidPlatformStatePostCommitWorkTicket>()
        val worker = AndroidPlatformReloadPrepareOutboxWorker(
            repository = AndroidPlatformStateRepository(store),
            coreArtifact = AndroidPlatformReloadCoreArtifactPort { request ->
                requests += request
                preparedArtifact(CORE_PREPARED)
            },
            scheduler = AndroidPlatformReloadPostCommitScheduler(successorWakes::add),
            nativeTopology = exactNativeRuntimeTopologyPort {
                requireNotNull(store.current.host.artifactLifecycle.applied)
            },
            controllerSecret = TEST_MIHOMO_CONTROLLER_SECRET_PORT,
        )
        val preparationClaimedAuthority = store.current

        val result = worker.execute(requireNotNull(claimed.claim), NOW + 2)
            as AndroidPlatformReloadPrepareWorkerResult.Committed
        val reloadCommit = requireNotNull(store.lastCandidate)
        assertTrue(
            AndroidPlatformStateAuthorityTopologyFenceReverseGate.accepts(
                preparationClaimedAuthority,
                reloadCommit.authority,
                reloadCommit.nativeRuntimeTopologyFence,
            ),
        )

        assertEquals(
            AndroidTunnelArtifactRequest(
                profileID = PROFILE_ID,
                minimumStateVersion = CORE_TARGET,
                smartRouting = false,
                clashPort = CLASH_PORT,
                controllerSecret = TEST_MIHOMO_CONTROLLER_SECRET,
            ),
            requests.single(),
        )
        assertEquals(AndroidPlatformPreferences("zh-CN", false, 3), result.authority.preferences)
        assertEquals(CORE_PREPARED, result.authority.tunnelSession?.configCoreStateVersion)
        assertEquals(AndroidRuntimeApplyOutcome.pending(CORE_PREPARED, CORE_APPLIED), result.authority.tunnelSession?.runtimeApply)
        val native = result.authority.host.effectHistories.values.flatten().last()
        assertEquals(AndroidHostCommandEffectKind.ReloadNativeTunnel, native.kind)
        assertEquals(AndroidHostCommandEffectState.Ready, native.state)
        assertEquals(native.effectID, successorWakes.single().effectID)

        val claimedNative = AndroidHostDurableAggregatePolicy.claimEffect(
            aggregate = result.authority.host,
            effectID = native.effectID,
            leaseOwner = "core-runtime-native",
            leaseUntilUnixMs = NOW + 2_000,
            nowUnixMs = NOW + 3,
        )
        val claimedAuthority = result.authority.copy(host = claimedNative.next)
        val nativeClaim = requireNotNull(claimedNative.claim)
        val desired = AndroidPlatformTunnelSessionMaterialization(
            cursor = requireNotNull(native.desiredSession),
            descriptor = requireNotNull(native.desiredArtifact),
            config = requireNotNull(result.authority.tunnelSession?.config),
            profileID = PROFILE_ID,
            clashPort = CLASH_PORT,
        )
        val proof = AndroidHostCommandEffectProof(
            proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(
                nativeClaim,
                AndroidHostCommandEffectProofOutcome.Succeeded,
            ),
            claim = nativeClaim,
            outcome = AndroidHostCommandEffectProofOutcome.Succeeded,
            observedUnixMs = NOW + 4,
            desiredArtifact = desired.descriptor,
            externalWitnessID = "native:exact-core-runtime-owner",
        )
        val settled = AndroidPlatformReloadAuthorityTransitionPolicy.completeNativeReloadSuccess(
            current = claimedAuthority,
            nativeProof = proof,
            applied = appliedMaterialization(),
            desired = desired,
            commandFence = claimedAuthority.host.commands.values.single(),
            resultJSON = "{}",
            nowUnixMs = NOW + 4,
        ) as AndroidPlatformStateAuthorityTransition.Commit
        val final = settled.transaction.authority
        assertEquals(AndroidPlatformPreferences("zh-CN", false, 3), final.preferences)
        assertEquals(AndroidRuntimeApplyOutcome.applied(CORE_PREPARED), final.tunnelSession?.runtimeApply)
        assertEquals(AndroidHostCommandState.Committed, final.host.commands.values.single().state)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stable, final.host.artifactLifecycle.phase)
    }

    private fun assertNoOp(
        authority: AndroidPlatformStateAuthority,
        commit: AndroidCommittedCoreMutation,
        reason: AndroidCoreRuntimeCommitNoOpReason,
    ) {
        val store = FakeStore(authority)
        val result = stager(store, RecordingWakes()).stage(commit)
        assertEquals(AndroidCoreRuntimeCommitStageResult.NoOp(reason), result)
        assertEquals(0, store.commitCount)
    }

    private fun stager(
        store: FakeStore,
        wakes: RecordingWakes,
        reports: MutableList<String> = mutableListOf(),
        nowUnixMs: Long = NOW,
    ) = stager(AndroidPlatformStateRepository(store), wakes, reports, nowUnixMs)

    private fun stager(
        repository: AndroidPlatformStateRepository,
        wakes: RecordingWakes,
        reports: MutableList<String> = mutableListOf(),
        nowUnixMs: Long = NOW,
    ) = AndroidCoreRuntimeCommitStager(
        repository = repository,
        outboxScheduler = AndroidPlatformOutboxScheduler { ticket, drained ->
            wakes.wake(ticket)
            drained()
        },
        clock = { nowUnixMs },
        scheduleFailureReporter = AndroidCoreRuntimeCommitScheduleFailureReporter { _, failure ->
            reports += failure.message.orEmpty()
        },
    )

    private fun commit() = AndroidCommittedCoreMutation(
        ref = CORE_REF,
        operation = CORE_REF.operation,
        profileID = PROFILE_ID,
        stateVersion = CORE_TARGET,
    )

    private fun activeAuthority(): AndroidPlatformStateAuthority {
        val owner = AndroidTunnelArtifactOwner(APPLIED_CURSOR, appliedDescriptor())
        return AndroidPlatformStateAuthority(
            host = AndroidHostDurableAggregate(
                version = version(1),
                commands = emptyMap(),
                effectHistories = emptyMap(),
                lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(null, null),
                artifactLifecycle = AndroidTunnelArtifactLifecycle.restoreStable(owner),
                tunnelPhase = AndroidTunnelSessionPhase.Active,
                dedupeFloorUnixMs = 1,
            ),
            tunnelSession = AndroidTunnelSession(
                phase = AndroidTunnelSessionPhase.Active,
                ref = APPLIED_CURSOR.ref,
                revision = APPLIED_CURSOR.revision,
                config = APPLIED_CONFIG,
                configHash = owner.artifact.sha256,
                profileID = PROFILE_ID,
                smartRouting = false,
                clashPort = CLASH_PORT,
                updatedAt = APPLIED_CURSOR.updatedUnixMs,
                runtimeApply = AndroidRuntimeApplyOutcome.applied(CORE_APPLIED),
                configCoreStateVersion = CORE_APPLIED,
            ),
            corruptTunnelSnapshot = null,
            preferences = AndroidPlatformPreferences("zh-CN", false, 3),
            permissionRequests = emptyList(),
            dedupeFloorUnixMs = 1,
        )
    }

    private fun stoppedSession() = AndroidTunnelSession(
        phase = AndroidTunnelSessionPhase.Stopped,
        ref = APPLIED_CURSOR.ref,
        revision = APPLIED_CURSOR.revision,
        config = null,
        configHash = null,
        profileID = null,
        smartRouting = null,
        clashPort = null,
        updatedAt = APPLIED_CURSOR.updatedUnixMs,
        runtimeApply = AndroidRuntimeApplyOutcome.notRequired(CORE_APPLIED),
        configCoreStateVersion = null,
    )

    private fun appliedDescriptor() = descriptor(APPLIED_CONFIG, CORE_APPLIED, false)

    private fun appliedMaterialization() = AndroidPlatformTunnelSessionMaterialization(
        cursor = APPLIED_CURSOR,
        descriptor = appliedDescriptor(),
        config = APPLIED_CONFIG,
        profileID = PROFILE_ID,
        clashPort = CLASH_PORT,
    )

    private fun descriptor(
        config: String,
        version: AndroidCoreStateVersion,
        smartRouting: Boolean,
    ): AndroidTunnelArtifactDescriptor {
        val bytes = config.toByteArray(StandardCharsets.UTF_8)
        return AndroidTunnelArtifactDescriptor(
            content = AndroidTunnelArtifactContentIdentity(sha256(bytes), bytes.size.toLong()),
            provenance = AndroidTunnelArtifactProvenance(version, smartRouting),
        )
    }

    private fun preparedArtifact(version: AndroidCoreStateVersion): AndroidPreparedTunnelArtifact {
        val config = "{\"mode\":\"rule\",\"core\":${version.generation}}"
        return AndroidPreparedTunnelArtifact(
            profileID = PROFILE_ID,
            sourceStateVersion = version,
            config = config,
            configHash = sha256(config.toByteArray(StandardCharsets.UTF_8)),
        )
    }

    private fun coreRef(
        nonce: String,
        created: Long,
        expires: Long,
    ) = AndroidCommittedCoreMutationRef(
        logicalID = "m1:$created:$expires:${nonce.repeat(32)}",
        operation = Operation.OPERATION_UPSERT_RUNTIME_POLICY,
        payloadFingerprint = "sha256:${"c".repeat(64)}",
        createdUnixMs = created,
        expiresUnixMs = expires,
    )

    private fun version(generation: Long) = AndroidHostStateVersion(HOST_LINEAGE, generation)

    private fun sha256(bytes: ByteArray): String = MessageDigest.getInstance("SHA-256")
        .digest(bytes)
        .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) }

    private class RecordingWakes(
        private var failuresRemaining: Int = 0,
    ) {
        val events = mutableListOf<String>()
        val tickets = mutableListOf<AndroidPlatformStatePostCommitWorkTicket>()

        fun wake(ticket: AndroidPlatformStatePostCommitWorkTicket) {
            events += "wake"
            if (failuresRemaining > 0) {
                failuresRemaining -= 1
                throw IllegalStateException("scheduler unavailable")
            }
            tickets += ticket
        }
    }

    private enum class CommitMode {
        Normal,
        ConflictThenApplyWinner,
        UnrelatedWinnerConflictOnce,
        UncertainAfterApply,
    }

    private class FakeStore(
        initial: AndroidPlatformStateAuthority,
        private val mode: CommitMode = CommitMode.Normal,
        private val loadEntered: CountDownLatch? = null,
        private val releaseLoad: CountDownLatch? = null,
    ) : AndroidPlatformStateStore {
        var current = initial
            private set
        var commitCount = 0
            private set
        var commitAttempts = 0
            private set
        var lastCandidate: AndroidPlatformStateAuthorityCommit? = null
            private set
        val events = mutableListOf<String>()

        fun replace(authority: AndroidPlatformStateAuthority) {
            current = authority
        }

        override fun load(): AndroidPlatformStateAuthority {
            loadEntered?.countDown()
            if (releaseLoad != null) {
                check(releaseLoad.await(5, TimeUnit.SECONDS)) {
                    "timed out waiting to release Core reservation load"
                }
            }
            return current
        }

        override fun installIfAbsent(
            initial: AndroidPlatformStateAuthorityInstall,
        ): AndroidPlatformStateInstallResult = AndroidPlatformStateInstallResult.AlreadyInstalled(current)

        override fun commit(candidate: AndroidPlatformStateAuthorityCommit): AndroidPlatformStateCommitResult {
            events += "commit"
            commitAttempts += 1
            lastCandidate = candidate
            if (
                candidate.expectedHostStateVersion != current.host.version ||
                candidate.expectedArtifactFence !=
                AndroidTunnelArtifactLifecycle.ownerFence(current.host.artifactLifecycle)
            ) {
                return AndroidPlatformStateCommitResult.Conflict(current.host.version)
            }
            if (mode == CommitMode.ConflictThenApplyWinner && commitAttempts == 1) {
                // Simulate another process winning with the exact same deterministic command.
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
                    preferences = AndroidPlatformPreferences("en-US", true, 4),
                )
                commitCount += 1
                return AndroidPlatformStateCommitResult.Conflict(current.host.version)
            }
            current = candidate.authority
            commitCount += 1
            if (mode == CommitMode.UncertainAfterApply) {
                throw AndroidPlatformStateStoreWriteUncertainException(
                    "commit acknowledgement lost",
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
        ): AndroidPlatformPermissionResultCommitResult =
            AndroidPlatformPermissionResultCommitResult.Conflict(current.host.version)

        override fun close() = Unit
    }

    private companion object {
        val SCOPED_COLLECTION_OPERATIONS = listOf(
            Operation.OPERATION_SET_SELECTOR_GROUP_SELECTION,
            Operation.OPERATION_SET_RUNTIME_TARGET_TRANSFER_PAUSED,
            Operation.OPERATION_CONFIRM_ENHANCEMENT_GRANT,
            Operation.OPERATION_REVOKE_ENHANCEMENT_GRANT,
            Operation.OPERATION_CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE,
            Operation.OPERATION_RESTORE_RUNTIME_ENHANCEMENT_TARGET_CACHE,
            Operation.OPERATION_APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE,
            Operation.OPERATION_REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE,
            Operation.OPERATION_APPLY_RUNTIME_PERSISTENT_REPAIR,
            Operation.OPERATION_REVOKE_RUNTIME_PERSISTENT_REPAIR,
            Operation.OPERATION_SET_RUNTIME_PERSISTENT_REPAIR_ENABLED,
        )
        const val NOW = 20_000_000L
        const val PROFILE_ID = "profile-runtime"
        const val CLASH_PORT = 7890
        const val HOST_LINEAGE = "h1:11111111111111111111111111111111"
        const val APPLIED_CONFIG = "{\"mode\":\"rule\",\"core\":8}"
        val CORE_APPLIED = AndroidCoreStateVersion("s1:${"2".repeat(32)}", 8)
        val CORE_TARGET = AndroidCoreStateVersion(CORE_APPLIED.lineage, 9)
        val CORE_PREPARED = AndroidCoreStateVersion(CORE_APPLIED.lineage, 10)
        val CORE_REF = AndroidCommittedCoreMutationRef(
            logicalID = "m1:${NOW - 1_000}:${NOW + 60_000}:${"a".repeat(32)}",
            operation = Operation.OPERATION_UPSERT_RUNTIME_POLICY,
            payloadFingerprint = "sha256:${"b".repeat(64)}",
            createdUnixMs = NOW - 1_000,
            expiresUnixMs = NOW + 60_000,
        )
        val APPLIED_CURSOR = AndroidTunnelSessionCursor(
            ref = AndroidTunnelSessionRef("a".repeat(64), 1),
            revision = 1,
            updatedUnixMs = NOW - 100,
        )
    }
}
