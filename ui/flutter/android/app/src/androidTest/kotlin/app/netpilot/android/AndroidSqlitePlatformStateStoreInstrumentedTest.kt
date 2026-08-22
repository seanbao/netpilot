package app.netpilot.android

import android.os.SystemClock
import android.util.Log
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import app.netpilot.contract.v1.Operation
import java.security.MessageDigest
import java.util.UUID
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith

@RunWith(AndroidJUnit4::class)
class AndroidSqlitePlatformStateStoreInstrumentedTest {
    private val context = InstrumentationRegistry.getInstrumentation().targetContext
    private val databaseName = "platform-state-test-${UUID.randomUUID()}.db"
    private var store: AndroidSqlitePlatformStateStore? = null

    @Test
    fun legacyCompletedStoppedRecoveryConvergesInActualStoreAndReopens() {
        val opened = openStore()
        val active = activeAuthority(generation = 1, revision = 1, epoch = 1)
        val target = requireNotNull(active.tunnelSession).cursor()
        val command = admissionCommand(AndroidHostCommandOperation.StopTunnel, target, NOW + 10, "d")
        val effectID = AndroidPlatformHostCommandIdentityPolicy.effectID(command.ref, 1)
        val reserved = (AndroidPlatformStopAuthorityTransitionPolicy.reserveActiveStop(
            active, command, effectID,
            AndroidPlatformHostCommandIdentityPolicy.stoppedSuccessorCursor(command.ref, target, NOW + 11),
            NOW + 11,
        ) as AndroidPlatformStateAuthorityTransition.Commit).transaction.authority
        val claimed = AndroidHostDurableAggregatePolicy.claimEffect(
            reserved.host, effectID, "legacy-store-stop-worker", NOW + 1_000, NOW + 12,
        )
        val claim = requireNotNull(claimed.claim)
        val completed = (AndroidPlatformStopAuthorityTransitionPolicy.completeNativeStopSuccess(
            reserved.copy(host = claimed.next),
            AndroidHostCommandEffectProof(
                proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(claim, AndroidHostCommandEffectProofOutcome.Succeeded),
                claim = claim,
                outcome = AndroidHostCommandEffectProofOutcome.Succeeded,
                observedUnixMs = NOW + 13,
                cleanupTarget = target,
                externalWitnessID = "test:legacy-native-stop-completed",
            ),
            reserved.host.commands.getValue(command.ref.logicalID), NOW + 14,
        ) as AndroidPlatformStateAuthorityTransition.Commit).transaction.authority
        val legacy = completed.copy(
            host = completed.host.copy(artifactLifecycle = completed.host.artifactLifecycle.copy(
                retainedArtifacts = setOf(descriptor()),
            )),
            tunnelSession = requireNotNull(completed.tunnelSession).copy(
                runtimeApply = AndroidRuntimeApplyOutcome.failed(
                    AndroidCoreStateVersion(CORE_LINEAGE, 1), AndroidCoreStateVersion(CORE_LINEAGE, 1),
                    "historical native apply error", recoveryRequired = true,
                ),
            ),
        )
        assertEquals(AndroidPlatformStateInstallResult.Installed(legacy),
            opened.installIfAbsent(AndroidPlatformStateAuthorityInstall(
                legacy,
                listOf(AndroidPlatformArtifactContentWrite(descriptor().content, CONFIG.toByteArray())),
            )))
        val before = requireNotNull(opened.load())
        val transition = AndroidPlatformStoppedRuntimeRecoveryPolicy.reconcileLegacy(before)
            as AndroidPlatformStateAuthorityTransition.Commit
        assertEquals(AndroidPlatformStateCommitResult.Committed(transition.transaction.authority.host.version),
            opened.commit(transition.transaction))
        val durable = requireNotNull(opened.load())
        assertFalse(requireNotNull(durable.tunnelSession).runtimeApply.recoveryRequired)
        assertEquals(null, durable.tunnelSession?.runtimeApply?.appliedCoreStateVersion)
        assertEquals("historical native apply error", durable.tunnelSession?.runtimeApply?.error)
        assertEquals(before.host.commands, durable.host.commands)
        assertEquals(before.host.effectHistories, durable.host.effectHistories)
        assertEquals(before.host.artifactLifecycle, durable.host.artifactLifecycle)
        assertEquals(before.preferences, durable.preferences)
        opened.close()
        store = null
        val reopened = openStore()
        assertEquals(durable, reopened.load())
        assertEquals(CONFIG, String(requireNotNull(reopened.readArtifact(descriptor().content))))
        assertTrue(AndroidPlatformStoppedRuntimeRecoveryPolicy.reconcileLegacy(requireNotNull(reopened.load()))
            is AndroidPlatformStateAuthorityTransition.Replay)
    }

    /** Actual SQLite Store/table round trip in this test's UUID database, never the real Host DB. */
    @Test
    fun explicitStoppedRecoveryCommitsExactTopologyConsumptionAndReopensWithoutDataLoss() {
        val opened = openStore()
        val initial = stoppedRecoveryAuthority()
        assertEquals(AndroidPlatformStateInstallResult.Installed(initial),
            opened.installIfAbsent(AndroidPlatformStateAuthorityInstall(initial)))
        val fence = stoppedRecoveryFence(opened)
        val commit = explicitStoppedRecovery(initial, fence)

        // The real SQL reverse gate must require the fence, not merely accept the pure candidate.
        assertEquals(AndroidPlatformStateCommitResult.Conflict(initial.host.version),
            opened.commit(commit.copy(nativeRuntimeTopologyFence = null)))
        assertEquals(initial, opened.load())
        assertEquals(AndroidPlatformStateCommitResult.Committed(commit.authority.host.version),
            opened.commit(commit))
        val durable = requireNotNull(opened.load())
        assertEquals(commit.authority, durable)
        assertFalse(requireNotNull(durable.tunnelSession).runtimeApply.recoveryRequired)
        assertEquals(AndroidRuntimeApplyState.Failed, durable.tunnelSession?.runtimeApply?.state)
        assertEquals("historical native apply error", durable.tunnelSession?.runtimeApply?.error)
        assertEquals(initial.tunnelSession?.runtimeApply?.targetCoreStateVersion,
            durable.tunnelSession?.runtimeApply?.targetCoreStateVersion)
        assertEquals(null, durable.tunnelSession?.runtimeApply?.appliedCoreStateVersion)
        assertEquals(initial.tunnelSession?.cursor(), durable.tunnelSession?.cursor())
        assertEquals(initial.preferences, durable.preferences)
        initial.host.commands.forEach { (id, command) -> assertEquals(command, durable.host.commands[id]) }
        initial.host.effectHistories.forEach { (id, history) -> assertEquals(history, durable.host.effectHistories[id]) }
        assertEquals(fence.state, opened.readRuntime())

        opened.close()
        store = null
        val reopened = openStore()
        assertEquals(durable, reopened.load())
        assertEquals(fence.state, reopened.readRuntime())
    }

    @Test
    fun explicitStoppedRecoveryRejectsChangedNativeRowInsideActualStoreCas() {
        val opened = openStore()
        val initial = stoppedRecoveryAuthority()
        opened.installIfAbsent(AndroidPlatformStateAuthorityInstall(initial))
        val fence = stoppedRecoveryFence(opened)
        val commit = explicitStoppedRecovery(initial, fence)
        val attached = opened.attachService(
            identity = AndroidPlatformNativeRuntimeServiceIdentity(fence.state.processEpoch, 1),
            expectedRevision = fence.state.resourceRevision,
            nowUnixMs = NOW + 200_002,
            externalWitnessID = "test:recovery-native-row-changed",
        ) as AndroidPlatformNativeRuntimeStoreWriteResult.Applied

        assertEquals(AndroidPlatformStateCommitResult.Conflict(initial.host.version), opened.commit(commit))
        assertEquals(initial, opened.load())
        assertTrue(requireNotNull(opened.load()?.tunnelSession).runtimeApply.recoveryRequired)
        assertEquals(attached.value, opened.readRuntime())
        assertEquals(initial.host.commands.keys, opened.load()?.host?.commands?.keys)
    }

    @Test
    fun explicitStoppedRecoveryRejectsForgedFenceAndUnrelatedMutationInActualStore() {
        val opened = openStore()
        val initial = stoppedRecoveryAuthority()
        opened.installIfAbsent(AndroidPlatformStateAuthorityInstall(initial))
        val fence = stoppedRecoveryFence(opened)
        val commit = explicitStoppedRecovery(initial, fence)
        val forgedFence = fence.copy(
            state = fence.state.copy(resourceRevision = fence.state.resourceRevision + 2,
                updatedUnixMs = fence.state.updatedUnixMs + 1),
            observedUnixMs = fence.observedUnixMs + 1,
        )
        val unrelatedPreferences = commit.authority.copy(preferences =
            requireNotNull(initial.preferences).copy(languageTag = "en-US", generation = 2))
        for (rejected in listOf(
            commit.copy(nativeRuntimeTopologyFence = forgedFence),
            commit.copy(authority = unrelatedPreferences),
        )) {
            assertEquals(AndroidPlatformStateCommitResult.Conflict(initial.host.version), opened.commit(rejected))
            assertEquals(initial, opened.load())
            assertEquals(fence.state, opened.readRuntime())
        }
    }

    private fun stoppedRecoveryAuthority(): AndroidPlatformStateAuthority {
        val stopped = stoppedAuthority(HOST_LINEAGE)
        val session = requireNotNull(stopped.tunnelSession)
        return withRetainedNotificationHistory(stopped.copy(tunnelSession = session.copy(
            runtimeApply = AndroidRuntimeApplyOutcome.failed(
                AndroidCoreStateVersion(CORE_LINEAGE, 1),
                AndroidCoreStateVersion(CORE_LINEAGE, 1),
                "historical native apply error",
                recoveryRequired = true,
            ),
        )))
    }

    private fun stoppedRecoveryFence(opened: AndroidSqlitePlatformStateStore):
        AndroidPlatformNativeRuntimeStableStateFence {
        val activation = opened.activateProcess(
            AndroidPlatformNativeRuntimeProcessEpoch("pe1:${"c".repeat(64)}"),
            NOW + 200_000,
            "test:stopped-recovery-activation",
        )
        return AndroidPlatformNativeRuntimeStableStateFence(
            activation.state, NOW + 200_001, "test:stopped-recovery-owner-absence",
        )
    }

    private fun explicitStoppedRecovery(
        initial: AndroidPlatformStateAuthority,
        fence: AndroidPlatformNativeRuntimeStableStateFence,
    ): AndroidPlatformStateAuthorityCommit {
        val target = requireNotNull(initial.tunnelSession).cursor()
        val command = admissionCommand(AndroidHostCommandOperation.StopTunnel, target,
            NOW + 300_000, "c")
        return (AndroidPlatformStopAuthorityTransitionPolicy.completeAlreadyStoppedStopWithRecovery(
            initial, command, nowUnixMs = NOW + 300_001,
            ownerFreeRecovery = AndroidPlatformNativeRuntimeTopologyObservation.ExactNoOwner(fence),
        ) as AndroidPlatformStateAuthorityTransition.Commit).transaction
    }

    @Test
    fun currentSchemaAllowsAbsentPreferencesWithoutFabricatingRoutingPolicyHandoff() {
        val opened = openStore()
        val initial = stoppedAuthority(HOST_LINEAGE).copy(preferences = null)

        assertEquals(
            AndroidPlatformStateInstallResult.Installed(initial),
            opened.installIfAbsent(AndroidPlatformStateAuthorityInstall(initial)),
        )
        assertEquals(initial, opened.load())
    }

    @After
    fun cleanDatabase() {
        store?.close()
        store = null
        android.database.sqlite.SQLiteDatabase.deleteDatabase(
            AndroidSqlitePlatformStateStore.databaseFile(context, databaseName),
        )
    }

    @Test
    fun normalizedStoreUsesWalFullForeignKeysAndDoesNotRewriteSameArtifact() {
        val opened = openStore()
        val initial = activeAuthority(generation = 1, revision = 1, epoch = 1)
        val installed = opened.installIfAbsent(AndroidPlatformStateAuthorityInstall(initial))
        assertTrue(installed is AndroidPlatformStateInstallResult.Installed)
        assertEquals(initial, opened.load())

        val before = opened.sqliteDiagnostics()
        assertTrue(before.configuration.productionReady)
        assertEquals(1L, before.artifacts.count)
        assertEquals(CONFIG.toByteArray().size.toLong(), before.artifacts.totalBytes)

        val active = requireNotNull(initial.tunnelSession)
        val nextCursor = AndroidTunnelSessionCursor(active.ref, revision = 2, updatedUnixMs = NOW + 1)
        val next = initial.copy(
            host = initial.host.copy(
                version = AndroidHostStateVersion(HOST_LINEAGE, 2),
                artifactLifecycle = AndroidTunnelArtifactLifecycle.restoreStable(
                    AndroidTunnelArtifactOwner(nextCursor, descriptor()),
                    epoch = 2,
                ),
            ),
            tunnelSession = active.copy(revision = 2, updatedAt = NOW + 1),
        )
        val candidate = AndroidPlatformStateAuthorityCommit(
            expectedHostStateVersion = initial.hostStateVersion,
            expectedArtifactFence = AndroidTunnelArtifactLifecycle.ownerFence(
                initial.host.artifactLifecycle,
            ),
            authority = next,
        )
        val committed = opened.commit(candidate)
        assertEquals(AndroidPlatformStateCommitResult.Committed(next.hostStateVersion), committed)
        assertEquals(next, opened.load())
        assertTrue(opened.readArtifact(descriptor().content)!!.contentEquals(CONFIG.toByteArray()))
        assertEquals(before.artifacts, opened.sqliteDiagnostics().artifacts)

        val conflict = opened.commit(candidate)
        assertEquals(
            AndroidPlatformStateCommitResult.Conflict(next.hostStateVersion),
            conflict,
        )

        opened.close()
        store = null
        val reopened = openStore()
        assertEquals(next, reopened.load())
    }

    @Test
    fun repositoryAppendsActiveStopAdmissionThroughExactDifferentialCas() {
        val opened = openStore()
        val initial = activeAuthority(generation = 1, revision = 1, epoch = 1)
        assertTrue(
            opened.installIfAbsent(AndroidPlatformStateAuthorityInstall(initial)) is
                AndroidPlatformStateInstallResult.Installed,
        )
        val repository = AndroidPlatformStateRepository(opened)
        val current = repository.snapshotAuthority()
        val activeCursor = requireNotNull(current.tunnelSession).let { session ->
            AndroidTunnelSessionCursor(session.ref, session.revision, session.updatedAt)
        }
        val created = NOW + 20
        val expires = created + 60_000
        val payload = "{}"
        val ref = AndroidHostCommandRef(
            logicalID = "m1:$created:$expires:${"6".repeat(32)}",
            operation = AndroidHostCommandOperation.StopTunnel,
            payloadFingerprint = "sha256:${sha256(payload)}",
            createdUnixMs = created,
            expiresUnixMs = expires,
        )
        val command = AndroidHostCommandRecord(
            ref = ref,
            canonicalPayload = payload,
            phase = AndroidHostCommandPhase.Preparing,
            state = AndroidHostCommandState.Running,
            createdUnixMs = created,
            updatedUnixMs = created,
            terminalUnixMs = null,
            targetSession = activeCursor,
        )
        val transition = AndroidPlatformStopAuthorityTransitionPolicy.reserveActiveStop(
            current = current,
            command = command,
            stopEffectID = AndroidPlatformHostCommandIdentityPolicy.effectID(ref, 1),
            stoppedCursor = AndroidPlatformHostCommandIdentityPolicy.stoppedSuccessorCursor(
                ref,
                activeCursor,
                created + 1,
            ),
            nowUnixMs = created + 1,
        ) as AndroidPlatformStateAuthorityTransition.Commit

        val committed = repository.commit(transition.transaction)

        assertEquals(transition.transaction.authority, committed)
        assertEquals(transition.transaction.authority, opened.load())
        assertEquals(AndroidTunnelSessionPhase.Stopped, committed.tunnelSession?.phase)
        assertEquals(
            AndroidHostCommandEffectState.Ready,
            committed.host.effectHistories.getValue(ref.logicalID).single().state,
        )
    }

    @Test
    fun repositoryAppendsStartAdmissionWithoutRewritingRetainedHistory() {
        val opened = openStore()
        val initial = withRetainedNotificationHistory(stoppedAuthority(HOST_LINEAGE))
        assertEquals(
            AndroidPlatformStateInstallResult.Installed(initial),
            opened.installIfAbsent(AndroidPlatformStateAuthorityInstall(initial)),
        )
        val repository = AndroidPlatformStateRepository(opened)
        val current = repository.snapshotAuthority()
        val retainedLogicalID = initial.host.commands.keys.single()
        installRawTrigger(
            "reject_retained_effect_delete",
            """
            CREATE TRIGGER reject_retained_effect_delete
            BEFORE DELETE ON host_command_effects
            WHEN OLD.command_logical_id = '$retainedLogicalID'
            BEGIN
                SELECT RAISE(ABORT, 'retained effect history cannot be rewritten');
            END
            """.trimIndent(),
        )
        val target = requireNotNull(current.tunnelSession).cursor()
        val command = admissionCommand(
            operation = AndroidHostCommandOperation.StartTunnel,
            target = target,
            // Keep the retained terminal command inside its replay horizon so this admission must
            // append beside it rather than legally compacting it first.
            createdUnixMs = NOW + 120_000,
            nonce = "7",
        )
        val transition = AndroidPlatformStateAuthorityTransitionPolicy.reserveStart(
            current = current,
            command = command,
            prepareEffectID = AndroidPlatformHostCommandIdentityPolicy.effectID(command.ref, 1),
            nowUnixMs = command.createdUnixMs + 1,
        ) as AndroidPlatformStateAuthorityTransition.Commit
        assertEquals(
            AndroidPlatformStateAppendAdmission(command.ref.logicalID),
            AndroidPlatformStateAppendAdmissionPolicy.classify(current, transition.transaction),
        )

        val committed = repository.commit(transition.transaction)

        assertEquals(transition.transaction.authority, committed)
        assertEquals(transition.transaction.authority, opened.load())
        assertEquals(
            initial.host.commands.getValue(retainedLogicalID),
            committed.host.commands.getValue(retainedLogicalID),
        )
        assertEquals(
            initial.host.effectHistories.getValue(retainedLogicalID),
            committed.host.effectHistories.getValue(retainedLogicalID),
        )
        val startEffect = committed.host.effectHistories.getValue(command.ref.logicalID).single()
        assertEquals(AndroidHostCommandEffectKind.PrepareStartArtifact, startEffect.kind)
        assertEquals(AndroidHostCommandEffectState.Ready, startEffect.state)
        assertEquals(0L, startEffect.attempt)
    }

    @Test
    fun twoIndependentSqliteWritersArbitrateAlreadyStoppedStopAdmission() {
        val first = openStore()
        val initial = stoppedAuthority(HOST_LINEAGE)
        assertEquals(
            AndroidPlatformStateInstallResult.Installed(initial),
            first.installIfAbsent(AndroidPlatformStateAuthorityInstall(initial)),
        )
        val second = AndroidSqlitePlatformStateStore.open(context, databaseName)
        try {
            val firstRepository = AndroidPlatformStateRepository(first)
            val secondRepository = AndroidPlatformStateRepository(second)
            val firstCurrent = firstRepository.snapshotAuthority()
            val secondCurrent = secondRepository.snapshotAuthority()
            assertEquals(firstCurrent, secondCurrent)
            val target = requireNotNull(firstCurrent.tunnelSession).cursor()
            val winnerCommand = admissionCommand(
                operation = AndroidHostCommandOperation.StopTunnel,
                target = target,
                createdUnixMs = NOW + 300_000,
                nonce = "8",
            )
            val loserCommand = admissionCommand(
                operation = AndroidHostCommandOperation.StopTunnel,
                target = target,
                createdUnixMs = NOW + 300_001,
                nonce = "9",
            )
            val winner = AndroidPlatformStopAuthorityTransitionPolicy.completeAlreadyStoppedStop(
                current = firstCurrent,
                command = winnerCommand,
                nowUnixMs = winnerCommand.createdUnixMs + 1,
            ) as AndroidPlatformStateAuthorityTransition.Commit
            val loser = AndroidPlatformStopAuthorityTransitionPolicy.completeAlreadyStoppedStop(
                current = secondCurrent,
                command = loserCommand,
                nowUnixMs = loserCommand.createdUnixMs + 1,
            ) as AndroidPlatformStateAuthorityTransition.Commit
            assertEquals(
                AndroidPlatformStateAppendAdmission(winnerCommand.ref.logicalID),
                AndroidPlatformStateAppendAdmissionPolicy.classify(firstCurrent, winner.transaction),
            )
            assertEquals(
                AndroidPlatformStateAppendAdmission(loserCommand.ref.logicalID),
                AndroidPlatformStateAppendAdmissionPolicy.classify(secondCurrent, loser.transaction),
            )

            assertEquals(winner.transaction.authority, firstRepository.commit(winner.transaction))
            val conflict = assertThrows(AndroidPlatformStateConflictException::class.java) {
                secondRepository.commit(loser.transaction)
            }

            assertEquals(winner.transaction.authority.hostStateVersion, conflict.currentHostStateVersion)
            val durable = requireNotNull(first.load())
            assertEquals(winner.transaction.authority, durable)
            assertTrue(winnerCommand.ref.logicalID in durable.host.commands)
            assertTrue(loserCommand.ref.logicalID !in durable.host.commands)
            assertTrue(loserCommand.ref.logicalID !in durable.host.effectHistories)
        } finally {
            second.close()
        }
    }

    @Test
    fun lateDifferentialAdmissionFailureRollsBackEveryAuthorityProjection() {
        val opened = openStore()
        val initial = activeAuthority(generation = 1, revision = 1, epoch = 1)
        assertEquals(
            AndroidPlatformStateInstallResult.Installed(initial),
            opened.installIfAbsent(AndroidPlatformStateAuthorityInstall(initial)),
        )
        val activeCursor = requireNotNull(initial.tunnelSession).cursor()
        val command = admissionCommand(
            operation = AndroidHostCommandOperation.StopTunnel,
            target = activeCursor,
            createdUnixMs = NOW + 400_000,
            nonce = "a",
        )
        val transition = AndroidPlatformStopAuthorityTransitionPolicy.reserveActiveStop(
            current = initial,
            command = command,
            stopEffectID = AndroidPlatformHostCommandIdentityPolicy.effectID(command.ref, 1),
            stoppedCursor = AndroidPlatformHostCommandIdentityPolicy.stoppedSuccessorCursor(
                command.ref,
                activeCursor,
                command.createdUnixMs + 1,
            ),
            nowUnixMs = command.createdUnixMs + 1,
        ) as AndroidPlatformStateAuthorityTransition.Commit
        assertEquals(
            AndroidPlatformStateAppendAdmission(command.ref.logicalID),
            AndroidPlatformStateAppendAdmissionPolicy.classify(initial, transition.transaction),
        )
        installRawTrigger(
            "reject_differential_owner",
            """
            CREATE TRIGGER reject_differential_owner
            BEFORE INSERT ON host_lifecycle_ownership
            WHEN NEW.execution_owner_logical_id = '${command.ref.logicalID}'
            BEGIN
                SELECT RAISE(ABORT, 'injected late differential admission failure');
            END
            """.trimIndent(),
        )

        assertThrows(AndroidPlatformStateStoreWriteUncertainException::class.java) {
            opened.commitFromExpectedAuthority(initial, transition.transaction)
        }

        val durable = requireNotNull(opened.load())
        assertEquals(initial, durable)
        assertEquals(initial.hostStateVersion, durable.hostStateVersion)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stable, durable.host.artifactLifecycle.phase)
        assertEquals(
            initial.hostStateVersion.generation,
            rawScalarLong("SELECT host_generation FROM platform_meta WHERE singleton = 1"),
        )
        assertEquals(0L, rawRowCount("host_commands", "logical_id", command.ref.logicalID))
        assertEquals(
            0L,
            rawRowCount("host_command_effect_manifests", "command_logical_id", command.ref.logicalID),
        )
        assertEquals(
            0L,
            rawRowCount("host_command_effects", "command_logical_id", command.ref.logicalID),
        )
        assertEquals(
            0L,
            rawScalarLong(
                "SELECT count(*) FROM host_lifecycle_ownership " +
                    "WHERE execution_owner_logical_id IS NOT NULL",
            ),
        )
        assertEquals(1L, rawScalarLong("SELECT count(*) FROM host_lifecycle_ownership"))
    }

    /**
     * Capacity recovery contract, not a microbenchmark.
     *
     * The deliberately wide budgets catch accidental unbounded/O(n²) regressions while leaving
     * enough headroom for shared CI hosts and emulator scheduling noise. Correctness and the
     * durable footprint remain exact assertions.
     */
    @Test
    fun maximumV6HostAggregateReopensAndHydratesWithinRecoveryBudget() {
        val expected = maximumHostHistoryAuthority()
        assertEquals(MAX_COMMANDS, expected.host.commands.size)
        assertEquals(
            MAX_EFFECTS,
            expected.host.effectHistories.values.sumOf(List<AndroidHostCommandEffect>::size),
        )

        val opened = openStore()
        var installResult: AndroidPlatformStateInstallResult? = null
        val installElapsedMs = elapsedMillis {
            installResult = opened.installIfAbsent(AndroidPlatformStateAuthorityInstall(expected))
        }
        assertTrue(installResult is AndroidPlatformStateInstallResult.Installed)
        assertTrue(
            "maximum Host aggregate install took ${installElapsedMs}ms",
            installElapsedMs <= MAX_INSTALL_ELAPSED_MS,
        )

        opened.close()
        store = null
        val footprintBytes = databaseFootprintBytes()
        assertTrue("maximum Host aggregate footprint is $footprintBytes bytes", footprintBytes > 0)
        assertTrue(
            "maximum Host aggregate footprint is $footprintBytes bytes",
            footprintBytes <= MAX_DATABASE_FOOTPRINT_BYTES,
        )

        lateinit var reopened: AndroidSqlitePlatformStateStore
        val reopenElapsedMs = elapsedMillis {
            reopened = AndroidSqlitePlatformStateStore.open(context, databaseName)
            store = reopened
        }
        assertTrue(
            "maximum Host aggregate reopen took ${reopenElapsedMs}ms",
            reopenElapsedMs <= MAX_REOPEN_ELAPSED_MS,
        )

        lateinit var loaded: AndroidPlatformStateAuthority
        val firstLoadElapsedMs = elapsedMillis {
            loaded = requireNotNull(reopened.load())
        }
        assertEquals(expected, loaded)
        assertTrue(
            "maximum Host aggregate first load took ${firstLoadElapsedMs}ms",
            firstLoadElapsedMs <= MAX_FIRST_LOAD_ELAPSED_MS,
        )

        val repository = AndroidPlatformStateRepository(reopened)
        var hydrated = loaded
        val snapshotElapsedMs = elapsedMillis {
            repeat(SNAPSHOT_HYDRATION_PASSES) {
                hydrated = repository.snapshotAuthority()
            }
        }
        assertEquals(expected, hydrated)
        assertTrue(
            "$SNAPSHOT_HYDRATION_PASSES maximum Host snapshots took ${snapshotElapsedMs}ms",
            snapshotElapsedMs <= MAX_SNAPSHOT_HYDRATION_ELAPSED_MS,
        )

        Log.i(
            PERFORMANCE_LOG_TAG,
            "commands=$MAX_COMMANDS effects=$MAX_EFFECTS footprint_bytes=$footprintBytes " +
                "install_ms=$installElapsedMs reopen_ms=$reopenElapsedMs " +
                "first_load_ms=$firstLoadElapsedMs snapshot_passes=$SNAPSHOT_HYDRATION_PASSES " +
                "snapshot_total_ms=$snapshotElapsedMs",
        )
    }

    @Test
    fun permissionCallbackUpdatesOnlyExactEpochAndReplaysIdempotently() {
        val opened = openStore()
        val initial = pendingAuthority()
        val pending = requireNotNull(initial.tunnelSession)
        val permission = initial.permissionRequests.single()
        opened.installIfAbsent(AndroidPlatformStateAuthorityInstall(initial))
        val artifactBefore = opened.sqliteDiagnostics().artifacts

        val committed = opened.commitPermissionResult(
            initial.hostStateVersion,
            permission.requestCode,
            pending.ref,
            permission.requestedAt,
            granted = true,
        )
        assertEquals(
            AndroidPlatformPermissionResultCommitResult.Committed(
                AndroidHostStateVersion(HOST_LINEAGE, 2),
            ),
            committed,
        )
        val durable = requireNotNull(opened.load())
        assertEquals(true, durable.permissionRequests.single().resultGranted)
        assertEquals(artifactBefore, opened.sqliteDiagnostics().artifacts)

        val replay = opened.commitPermissionResult(
            initial.hostStateVersion,
            permission.requestCode,
            pending.ref,
            permission.requestedAt,
            granted = true,
        )
        assertEquals(
            AndroidPlatformPermissionResultCommitResult.Replay(durable.hostStateVersion),
            replay,
        )
        val futureVersion = opened.commitPermissionResult(
            AndroidHostStateVersion(HOST_LINEAGE, durable.hostStateVersion.generation + 1),
            permission.requestCode,
            pending.ref,
            permission.requestedAt,
            granted = true,
        )
        assertEquals(
            AndroidPlatformPermissionResultCommitResult.Conflict(durable.hostStateVersion),
            futureVersion,
        )
        val otherLineage = opened.commitPermissionResult(
            AndroidHostStateVersion(OTHER_HOST_LINEAGE, 1),
            permission.requestCode,
            pending.ref,
            permission.requestedAt,
            granted = true,
        )
        assertEquals(
            AndroidPlatformPermissionResultCommitResult.Conflict(durable.hostStateVersion),
            otherLineage,
        )
        val wrongEpoch = opened.commitPermissionResult(
            durable.hostStateVersion,
            permission.requestCode,
            pending.ref,
            permission.requestedAt - 1,
            granted = true,
        )
        assertEquals(
            AndroidPlatformPermissionResultCommitResult.Conflict(durable.hostStateVersion),
            wrongEpoch,
        )
    }

    @Test
    fun secondInstallerObservesExactDurableWinner() {
        val first = openStore()
        val initial = stoppedAuthority(HOST_LINEAGE)
        first.installIfAbsent(AndroidPlatformStateAuthorityInstall(initial))
        first.close()
        store = null

        val second = AndroidSqlitePlatformStateStore.open(context, databaseName)
        try {
            val result = second.installIfAbsent(
                AndroidPlatformStateAuthorityInstall(stoppedAuthority(OTHER_HOST_LINEAGE)),
            )
            assertEquals(
                AndroidPlatformStateInstallResult.AlreadyInstalled(initial),
                result,
            )
            assertNotNull(second.load())
        } finally {
            second.close()
        }
    }

    @Test
    fun reconcileCoreRuntimeCandidateRoundTripsWithRetainedStartCommand() {
        val opened = openStore()
        val active = activeAuthority(generation = 1, revision = 1, epoch = 1)
        val session = requireNotNull(active.tunnelSession)
        val cursor = AndroidTunnelSessionCursor(session.ref, session.revision, session.updatedAt)
        val retainedStart = terminalStartCommand(cursor)
        val initial = active.copy(
            host = active.host.copy(
                commands = mapOf(retainedStart.ref.logicalID to retainedStart),
                effectHistories = mapOf(retainedStart.ref.logicalID to emptyList()),
            ),
        )
        opened.installIfAbsent(AndroidPlatformStateAuthorityInstall(initial))

        val coreRef = AndroidCommittedCoreMutationRef(
            logicalID = "m1:${NOW + 10}:${NOW + 60_010}:${"6".repeat(32)}",
            operation = Operation.OPERATION_UPSERT_RUNTIME_POLICY,
            payloadFingerprint = "sha256:${"7".repeat(64)}",
            createdUnixMs = NOW + 10,
            expiresUnixMs = NOW + 60_010,
        )
        val payload = AndroidCoreRuntimeReloadPayloadCodec.encode(
            AndroidCoreRuntimeReloadPayload(
                coreRef = coreRef,
                profileID = requireNotNull(session.profileID),
                targetCoreStateVersion = AndroidCoreStateVersion(CORE_LINEAGE, 2),
            ),
        )
        val reconcileRef = AndroidHostCommandRef(
            logicalID = AndroidCoreRuntimeReloadPayloadCodec.internalLogicalID(coreRef),
            operation = AndroidHostCommandOperation.ReconcileCoreRuntimeMutation,
            payloadFingerprint = payload.fingerprint,
            createdUnixMs = coreRef.createdUnixMs,
            expiresUnixMs = coreRef.expiresUnixMs,
        )
        val reconcile = AndroidHostCommandRecord(
            ref = reconcileRef,
            canonicalPayload = payload.canonicalJSON,
            phase = AndroidHostCommandPhase.Preparing,
            state = AndroidHostCommandState.Running,
            createdUnixMs = reconcileRef.createdUnixMs,
            updatedUnixMs = reconcileRef.createdUnixMs,
            terminalUnixMs = null,
            targetSession = cursor,
        )
        val transition = AndroidPlatformCoreRuntimeCommitAuthorityTransitionPolicy.reserve(
            current = initial,
            command = reconcile,
            applied = AndroidPlatformTunnelSessionMaterialization(
                cursor = cursor,
                descriptor = descriptor(),
                config = requireNotNull(session.config),
                profileID = requireNotNull(session.profileID),
                clashPort = requireNotNull(session.clashPort),
            ),
            prepareEffectID = AndroidPlatformHostCommandIdentityPolicy.effectID(reconcileRef, 1),
            nowUnixMs = NOW + 10,
        ) as AndroidPlatformStateAuthorityTransition.Commit
        val expected = transition.transaction.authority

        assertEquals(
            AndroidPlatformStateCommitResult.Committed(expected.hostStateVersion),
            opened.commit(transition.transaction),
        )
        assertEquals(expected, opened.load())
        assertEquals(
            listOf(retainedStart.ref.logicalID, reconcile.ref.logicalID),
            AndroidPlatformStateAuthoritySqlRowCodec.encode(expected)
                .base.hostCommands
                .map(AndroidPlatformHostCommandRow::logicalID),
        )
    }

    @Test
    fun stoppedRetainedOwnerFailureSurvivesRealFileReopen() {
        val opened = openStore()
        val active = activeAuthority(generation = 1, revision = 1, epoch = 1)
        val activeCursor = requireNotNull(active.tunnelSession).let { session ->
            AndroidTunnelSessionCursor(session.ref, session.revision, session.updatedAt)
        }
        val payload = "{}"
        val ref = AndroidHostCommandRef(
            logicalID = "m1:$NOW:${NOW + 60_000}:${"5".repeat(32)}",
            operation = AndroidHostCommandOperation.StopTunnel,
            payloadFingerprint = "sha256:${sha256(payload)}",
            createdUnixMs = NOW,
            expiresUnixMs = NOW + 60_000,
        )
        val command = AndroidHostCommandRecord(
            ref = ref,
            canonicalPayload = payload,
            phase = AndroidHostCommandPhase.Preparing,
            state = AndroidHostCommandState.Running,
            createdUnixMs = ref.createdUnixMs,
            updatedUnixMs = ref.createdUnixMs,
            terminalUnixMs = null,
            targetSession = activeCursor,
        )
        val effectID = AndroidPlatformHostCommandIdentityPolicy.effectID(ref, 1)
        val stoppedCursor = AndroidPlatformHostCommandIdentityPolicy.stoppedSuccessorCursor(
            ref,
            activeCursor,
            NOW + 2,
        )
        val reserved = (
            AndroidPlatformStopAuthorityTransitionPolicy.reserveActiveStop(
                current = active,
                command = command,
                stopEffectID = effectID,
                stoppedCursor = stoppedCursor,
                nowUnixMs = NOW + 2,
            ) as AndroidPlatformStateAuthorityTransition.Commit
            ).transaction.authority
        val claimed = AndroidHostDurableAggregatePolicy.claimEffect(
            aggregate = reserved.host,
            effectID = effectID,
            leaseOwner = "file-reopen-stop-worker",
            leaseUntilUnixMs = NOW + 1_000,
            nowUnixMs = NOW + 3,
        )
        val claim = requireNotNull(claimed.claim)
        val claimedAuthority = reserved.copy(host = claimed.next)
        val proof = AndroidHostCommandEffectProof(
            proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(
                claim,
                AndroidHostCommandEffectProofOutcome.FailedTerminal,
            ),
            claim = claim,
            outcome = AndroidHostCommandEffectProofOutcome.FailedTerminal,
            observedUnixMs = NOW + 4,
            nativeOwnerObservation =
            AndroidHostCommandNativeOwnerObservation.CleanupOwnerRetained,
            externalWitnessID = "native:file-reopen-stop-failure",
            detail = "native cleanup retained exact owner",
        )
        val failed = (
            AndroidPlatformNativeFailureAuthorityTransitionPolicy.failStopOwnerRetained(
                current = claimedAuthority,
                proof = proof,
                nowUnixMs = NOW + 5,
            ) as AndroidPlatformStateAuthorityTransition.Commit
            ).transaction.authority
        val retainedOwner = AndroidTunnelArtifactOwner(activeCursor, descriptor())
        val installed = opened.installIfAbsent(
            AndroidPlatformStateAuthorityInstall(
                authority = failed,
                artifactWrites = listOf(
                    AndroidPlatformArtifactContentWrite(
                        retainedOwner.artifact.content,
                        CONFIG.toByteArray(),
                    ),
                ),
            ),
        )
        assertEquals(AndroidPlatformStateInstallResult.Installed(failed), installed)
        assertEquals(failed, opened.load())

        opened.close()
        store = null
        val reopened = openStore()
        assertEquals(failed, reopened.load())
        assertEquals(
            setOf(retainedOwner),
            reopened.load()?.host?.artifactLifecycle?.cleanupOwners,
        )
        assertEquals(
            AndroidHostCommandNativeOwnerObservation.CleanupOwnerRetained,
            reopened.load()?.host?.effectHistories?.values?.flatten()?.single()?.lastProof
                ?.nativeOwnerObservation,
        )
    }

    @Test
    fun sameNameSameColumnsCounterfeitTableFailsCanonicalSchemaValidation() {
        openStore().close()
        store = null
        android.database.sqlite.SQLiteDatabase.openDatabase(
            AndroidSqlitePlatformStateStore.databaseFile(context, databaseName).absolutePath,
            null,
            android.database.sqlite.SQLiteDatabase.OPEN_READWRITE,
        ).use { db ->
            db.execSQL("DROP TABLE platform_preferences")
            db.execSQL(
                """
                CREATE TABLE platform_preferences (
                    singleton INTEGER,
                    language_tag TEXT,
                    smart_routing INTEGER,
                    generation INTEGER
                )
                """.trimIndent(),
            )
        }

        assertThrows(AndroidPlatformStateStoreCorruptException::class.java) {
            AndroidSqlitePlatformStateStore.open(context, databaseName)
        }
    }

    private fun openStore(): AndroidSqlitePlatformStateStore =
        AndroidSqlitePlatformStateStore.open(context, databaseName).also { store = it }

    private fun withRetainedNotificationHistory(
        base: AndroidPlatformStateAuthority,
    ): AndroidPlatformStateAuthority {
        val command = capacityCommand(1)
        val effectCreated = command.createdUnixMs + 1
        val ready = AndroidHostCommandEffectPolicy.planNext(
            history = emptyList(),
            effectID = AndroidPlatformHostCommandIdentityPolicy.effectID(command.ref, 1),
            commandRef = command.ref,
            kind = AndroidHostCommandEffectKind.PublishNotification,
            nowUnixMs = effectCreated,
        ).nextEffect
        val claimed = AndroidHostCommandEffectPolicy.claim(
            effect = ready,
            leaseOwner = "retained-history",
            leaseUntilUnixMs = effectCreated + 30_000,
            nowUnixMs = effectCreated + 1,
        )
        val settled = AndroidHostCommandEffectPolicy.settle(
            effect = claimed.effect,
            proof = AndroidHostCommandEffectProof(
                proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(
                    claimed.claim,
                    AndroidHostCommandEffectProofOutcome.Succeeded,
                ),
                claim = claimed.claim,
                outcome = AndroidHostCommandEffectProofOutcome.Succeeded,
                observedUnixMs = effectCreated + 2,
                externalWitnessID = "history:retained-notification",
            ),
            nowUnixMs = effectCreated + 2,
        ).effect
        return base.copy(
            host = base.host.copy(
                commands = base.host.commands + (command.ref.logicalID to command),
                effectHistories = base.host.effectHistories +
                    (command.ref.logicalID to listOf(settled)),
            ),
        )
    }

    private fun admissionCommand(
        operation: AndroidHostCommandOperation,
        target: AndroidTunnelSessionCursor?,
        createdUnixMs: Long,
        nonce: String,
    ): AndroidHostCommandRecord {
        require(
            operation in setOf(
                AndroidHostCommandOperation.StartTunnel,
                AndroidHostCommandOperation.StopTunnel,
            ),
        )
        require(nonce.length == 1 && nonce.single() in '0'..'f')
        val expiresUnixMs = createdUnixMs + 60_000
        val payload = "{}"
        val ref = AndroidHostCommandRef(
            logicalID = "m1:$createdUnixMs:$expiresUnixMs:${nonce.repeat(32)}",
            operation = operation,
            payloadFingerprint = "sha256:${sha256(payload)}",
            createdUnixMs = createdUnixMs,
            expiresUnixMs = expiresUnixMs,
        )
        return AndroidHostCommandRecord(
            ref = ref,
            canonicalPayload = payload,
            phase = AndroidHostCommandPhase.Preparing,
            state = AndroidHostCommandState.Running,
            createdUnixMs = createdUnixMs,
            updatedUnixMs = createdUnixMs,
            terminalUnixMs = null,
            targetSession = target,
        )
    }

    private fun AndroidTunnelSession.cursor() = AndroidTunnelSessionCursor(
        ref = ref,
        revision = revision,
        updatedUnixMs = updatedAt,
    )

    private fun installRawTrigger(name: String, sql: String) {
        require(Regex("[a-z][a-z0-9_]*").matches(name))
        require(sql.contains("CREATE TRIGGER $name"))
        android.database.sqlite.SQLiteDatabase.openDatabase(
            AndroidSqlitePlatformStateStore.databaseFile(context, databaseName).absolutePath,
            null,
            android.database.sqlite.SQLiteDatabase.OPEN_READWRITE,
        ).use { database ->
            database.execSQL(sql)
        }
    }

    private fun rawRowCount(table: String, column: String, value: String): Long {
        val identifier = Regex("[a-z][a-z0-9_]*")
        require(identifier.matches(table) && identifier.matches(column))
        return rawScalarLong(
            sql = "SELECT count(*) FROM $table WHERE $column = ?",
            args = arrayOf(value),
        )
    }

    private fun rawScalarLong(sql: String, args: Array<String>? = null): Long =
        android.database.sqlite.SQLiteDatabase.openDatabase(
            AndroidSqlitePlatformStateStore.databaseFile(context, databaseName).absolutePath,
            null,
            android.database.sqlite.SQLiteDatabase.OPEN_READWRITE,
        ).use { database ->
            database.rawQuery(sql, args).use { cursor ->
                check(cursor.moveToFirst()) { "SQLite scalar query returned no row" }
                val value = cursor.getLong(0)
                check(!cursor.moveToNext()) { "SQLite scalar query returned duplicate rows" }
                value
            }
        }

    private fun session(
        phase: AndroidTunnelSessionPhase,
        revision: Long = 1,
        updatedAt: Long = NOW,
    ): AndroidTunnelSession = AndroidTunnelSession(
        phase = phase,
        ref = AndroidTunnelSessionRef(TOKEN, 1),
        revision = revision,
        config = CONFIG,
        configHash = sha256(CONFIG),
        configCoreStateVersion = AndroidCoreStateVersion(CORE_LINEAGE, 1),
        profileID = "profile-1",
        smartRouting = true,
        clashPort = 39100,
        updatedAt = updatedAt,
        runtimeApply = if (phase == AndroidTunnelSessionPhase.Active) {
            AndroidRuntimeApplyOutcome.applied(AndroidCoreStateVersion(CORE_LINEAGE, 1))
        } else {
            AndroidRuntimeApplyOutcome.pending(AndroidCoreStateVersion(CORE_LINEAGE, 1))
        },
    )

    private fun activeAuthority(
        generation: Long,
        revision: Long,
        epoch: Long,
    ): AndroidPlatformStateAuthority {
        val session = session(AndroidTunnelSessionPhase.Active, revision, NOW + revision - 1)
        val cursor = AndroidTunnelSessionCursor(session.ref, session.revision, session.updatedAt)
        return authority(
            version = AndroidHostStateVersion(HOST_LINEAGE, generation),
            session = session,
            artifactLifecycle = AndroidTunnelArtifactLifecycle.restoreStable(
                AndroidTunnelArtifactOwner(cursor, descriptor()),
                epoch,
            ),
        )
    }

    private fun maximumHostHistoryAuthority(): AndroidPlatformStateAuthority {
        val base = activeAuthority(generation = 1, revision = 1, epoch = 1)
        val commands = LinkedHashMap<String, AndroidHostCommandRecord>(MAX_COMMANDS)
        val histories = LinkedHashMap<String, List<AndroidHostCommandEffect>>(MAX_COMMANDS)
        var effectIndex = 1
        for (commandIndex in 1..MAX_COMMANDS) {
            val command = capacityCommand(commandIndex)
            val history = ArrayList<AndroidHostCommandEffect>(EFFECTS_PER_COMMAND)
            repeat(EFFECTS_PER_COMMAND) { offset ->
                val effectCreated = command.createdUnixMs + offset + 1L
                val effectID = "e1:${effectIndex.toString(16).padStart(32, '0')}"
                val ready = AndroidHostCommandEffectPolicy.planNext(
                    history = history,
                    effectID = effectID,
                    commandRef = command.ref,
                    kind = AndroidHostCommandEffectKind.PublishNotification,
                    nowUnixMs = effectCreated,
                ).nextEffect
                val claimed = AndroidHostCommandEffectPolicy.claim(
                    effect = ready,
                    leaseOwner = "capacity-recovery",
                    leaseUntilUnixMs = effectCreated + 30_000,
                    nowUnixMs = effectCreated + 1,
                )
                val settled = AndroidHostCommandEffectPolicy.settle(
                    effect = claimed.effect,
                    proof = AndroidHostCommandEffectProof(
                        proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(
                            claimed.claim,
                            AndroidHostCommandEffectProofOutcome.Succeeded,
                        ),
                        claim = claimed.claim,
                        outcome = AndroidHostCommandEffectProofOutcome.Succeeded,
                        observedUnixMs = effectCreated + 2,
                        externalWitnessID = "capacity:$effectIndex",
                    ),
                    nowUnixMs = effectCreated + 2,
                ).effect
                history += settled
                effectIndex += 1
            }
            commands[command.ref.logicalID] = command
            histories[command.ref.logicalID] = history
        }
        check(effectIndex == MAX_EFFECTS + 1)
        return base.copy(
            host = base.host.copy(
                commands = commands,
                effectHistories = histories,
            ),
        )
    }

    private fun capacityCommand(index: Int): AndroidHostCommandRecord {
        val created = NOW + 100_000 + index
        val expires = created + 60_000
        val payload = "{}"
        val ref = AndroidHostCommandRef(
            logicalID = "m1:$created:$expires:${index.toString(16).padStart(32, '0')}",
            operation = AndroidHostCommandOperation.UpdateUiPreferences,
            payloadFingerprint = "sha256:${sha256(payload)}",
            createdUnixMs = created,
            expiresUnixMs = expires,
        )
        return AndroidHostCommandRecord(
            ref = ref,
            canonicalPayload = payload,
            phase = AndroidHostCommandPhase.Settled,
            state = AndroidHostCommandState.Committed,
            createdUnixMs = created,
            updatedUnixMs = created + 20,
            terminalUnixMs = created + 20,
            targetSession = null,
            resultJSON = payload,
        )
    }

    private fun databaseFootprintBytes(): Long {
        val database = AndroidSqlitePlatformStateStore.databaseFile(context, databaseName)
        return listOf(database, java.io.File(database.path + "-wal"), java.io.File(database.path + "-shm"))
            .filter(java.io.File::exists)
            .sumOf(java.io.File::length)
    }

    private inline fun elapsedMillis(block: () -> Unit): Long {
        val started = SystemClock.elapsedRealtimeNanos()
        block()
        return (SystemClock.elapsedRealtimeNanos() - started) / 1_000_000
    }

    private fun pendingAuthority(): AndroidPlatformStateAuthority {
        val session = session(AndroidTunnelSessionPhase.PendingPermission)
        val cursor = AndroidTunnelSessionCursor(session.ref, session.revision, session.updatedAt)
        val command = waitingStartCommand(session)
        val effect = AndroidHostCommandEffectPolicy.ready(
            effectID = "e1:11111111111111111111111111111111",
            commandRef = command.ref,
            kind = AndroidHostCommandEffectKind.RequestVpnPermission,
            desiredSession = cursor,
            desiredArtifact = descriptor(),
            nowUnixMs = NOW,
        )
        val claimedEffect = AndroidHostCommandEffectPolicy.claim(
            effect = effect,
            leaseOwner = "activity-permission-worker",
            leaseUntilUnixMs = NOW + 30_000,
            nowUnixMs = REQUESTED_AT,
        ).effect
        val lifecycle = AndroidTunnelArtifactLifecycle.prepareStart(
            AndroidTunnelArtifactLifecycle.empty(),
            descriptor(),
        )
        return authority(
            version = AndroidHostStateVersion(HOST_LINEAGE, 1),
            session = session,
            artifactLifecycle = lifecycle,
            commands = mapOf(command.ref.logicalID to command),
            effects = mapOf(command.ref.logicalID to listOf(claimedEffect)),
            ownership = AndroidHostLifecycleOwnershipSnapshot(
                AndroidHostLifecycleOwner(command, listOf(claimedEffect)),
                null,
            ),
            permissionRequests = listOf(
                AndroidVpnPermissionRequestRegistration(
                    AndroidPlatformHostCommandIdentityPolicy.permissionRequestCode(command.ref),
                    session.ref,
                    resultGranted = null,
                    requestedAt = REQUESTED_AT,
                ),
            ),
        )
    }

    private fun stoppedAuthority(lineage: String): AndroidPlatformStateAuthority {
        val stopped = AndroidTunnelSession(
            phase = AndroidTunnelSessionPhase.Stopped,
            ref = AndroidTunnelSessionRef("f".repeat(64), 2),
            revision = 1,
            config = null,
            configHash = null,
            profileID = null,
            smartRouting = null,
            clashPort = null,
            updatedAt = NOW,
        )
        return authority(
            version = AndroidHostStateVersion(lineage, 1),
            session = stopped,
            artifactLifecycle = AndroidTunnelArtifactLifecycle.restoreStopped(
                AndroidTunnelSessionCursor(stopped.ref, stopped.revision, stopped.updatedAt),
            ),
        )
    }

    private fun authority(
        version: AndroidHostStateVersion,
        session: AndroidTunnelSession,
        artifactLifecycle: AndroidTunnelArtifactLifecycleState,
        commands: Map<String, AndroidHostCommandRecord> = emptyMap(),
        effects: Map<String, List<AndroidHostCommandEffect>> = commands.keys.associateWith { emptyList() },
        ownership: AndroidHostLifecycleOwnershipSnapshot = AndroidHostLifecycleOwnershipSnapshot(null, null),
        permissionRequests: List<AndroidVpnPermissionRequestRegistration> = emptyList(),
    ): AndroidPlatformStateAuthority = AndroidPlatformStateAuthority(
        host = AndroidHostDurableAggregate(
            version = version,
            commands = commands,
            effectHistories = effects,
            lifecycleOwnership = ownership,
            artifactLifecycle = artifactLifecycle,
            tunnelPhase = session.phase,
            dedupeFloorUnixMs = NOW - 1,
        ),
        tunnelSession = session,
        corruptTunnelSnapshot = null,
        preferences = AndroidPlatformPreferences("zh-CN", smartRouting = true, generation = 1),
        permissionRequests = permissionRequests,
        dedupeFloorUnixMs = NOW - 1,
    )

    private fun descriptor() = AndroidTunnelArtifactDescriptor(
        AndroidTunnelArtifactContentIdentity(CONFIG_HASH, CONFIG.toByteArray().size.toLong()),
        AndroidTunnelArtifactProvenance(
            AndroidCoreStateVersion(CORE_LINEAGE, 1),
            smartRouting = true,
        ),
    )

    private fun waitingStartCommand(session: AndroidTunnelSession): AndroidHostCommandRecord {
        val expires = NOW + 60_000
        val payload = "{}"
        return AndroidHostCommandRecord(
            ref = AndroidHostCommandRef(
                logicalID = "m1:$NOW:$expires:0123456789abcdef0123456789abcdef",
                operation = AndroidHostCommandOperation.StartTunnel,
                payloadFingerprint = "sha256:${sha256(payload)}",
                createdUnixMs = NOW,
                expiresUnixMs = expires,
            ),
            canonicalPayload = payload,
            phase = AndroidHostCommandPhase.WaitingExternal,
            state = AndroidHostCommandState.Running,
            createdUnixMs = NOW,
            updatedUnixMs = NOW,
            terminalUnixMs = null,
            targetSession = AndroidTunnelSessionCursor(
                session.ref,
                session.revision,
                session.updatedAt,
            ),
        )
    }

    private fun terminalStartCommand(
        cursor: AndroidTunnelSessionCursor,
    ): AndroidHostCommandRecord {
        val created = NOW
        val expires = NOW + 60_000
        val payload = "{}"
        return AndroidHostCommandRecord(
            ref = AndroidHostCommandRef(
                logicalID = "m1:$created:$expires:${"5".repeat(32)}",
                operation = AndroidHostCommandOperation.StartTunnel,
                payloadFingerprint = "sha256:${sha256(payload)}",
                createdUnixMs = created,
                expiresUnixMs = expires,
            ),
            canonicalPayload = payload,
            phase = AndroidHostCommandPhase.Settled,
            state = AndroidHostCommandState.Committed,
            createdUnixMs = created,
            updatedUnixMs = created + 1,
            terminalUnixMs = created + 1,
            targetSession = cursor,
            resultJSON = "{}",
        )
    }

    private fun sha256(value: String): String = MessageDigest.getInstance("SHA-256")
        .digest(value.toByteArray())
        .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) }

    private companion object {
        const val NOW = 1_700_000_000_000L
        const val REQUESTED_AT = NOW + 1
        const val HOST_LINEAGE = "h1:0123456789abcdef0123456789abcdef"
        const val OTHER_HOST_LINEAGE = "h1:abcdef0123456789abcdef0123456789"
        const val CORE_LINEAGE = "s1:0123456789abcdef0123456789abcdef"
        const val TOKEN = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
        const val CONFIG = "mixed-port: 7890\nmode: rule\n"
        const val MAX_COMMANDS = 256
        const val EFFECTS_PER_COMMAND = 8
        const val MAX_EFFECTS = MAX_COMMANDS * EFFECTS_PER_COMMAND
        const val SNAPSHOT_HYDRATION_PASSES = 3
        // Recovery-level ceilings, intentionally valid on the gate's TCG software fallback.
        // The logged measurements remain the regression signal; these bounds catch stalls and
        // accidental explosive complexity without turning host acceleration into correctness.
        const val MAX_INSTALL_ELAPSED_MS = 300_000L
        const val MAX_REOPEN_ELAPSED_MS = 60_000L
        const val MAX_FIRST_LOAD_ELAPSED_MS = 180_000L
        const val MAX_SNAPSHOT_HYDRATION_ELAPSED_MS = 300_000L
        const val MAX_DATABASE_FOOTPRINT_BYTES = 16L * 1024 * 1024
        const val PERFORMANCE_LOG_TAG = "NetpilotCapacity"
        val CONFIG_HASH = sha256Static(CONFIG)

        private fun sha256Static(value: String): String = MessageDigest.getInstance("SHA-256")
            .digest(value.toByteArray())
            .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) }
    }
}
