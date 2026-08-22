package app.netpilot.android

import app.netpilot.contract.v1.ApplyTunnelPreferencesRequest
import app.netpilot.contract.v1.CorruptTunnelSnapshot
import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.ExecuteRequest
import app.netpilot.contract.v1.HostCommandPhase
import app.netpilot.contract.v1.HostStateVersion
import app.netpilot.contract.v1.MutationRef
import app.netpilot.contract.v1.MutationState
import app.netpilot.contract.v1.Operation
import app.netpilot.contract.v1.RecoverTunnelSessionRequest
import app.netpilot.contract.v1.RequestEnvelope
import app.netpilot.contract.v1.StartTunnelRequest
import app.netpilot.contract.v1.StopTunnelRequest
import app.netpilot.contract.v1.TunnelSessionCursor
import app.netpilot.contract.v1.TunnelSessionExpectation
import app.netpilot.contract.v1.TunnelLifecycleState
import app.netpilot.contract.v1.TunnelSessionRef
import app.netpilot.contract.v1.TunnelStopReason
import app.netpilot.contract.v1.UpdateUiPreferencesRequest
import java.nio.charset.StandardCharsets
import java.security.MessageDigest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidControlV1PlatformHostMutationOperationsTest {
    @Test
    fun `framework-managed VPN rejects a fresh user Stop without disabling recovery`() {
        val store = FakeStore(activeAuthority())
        val operations = AndroidRepositoryControlV1PlatformHostMutationOperations(
            repository = AndroidPlatformStateRepository(store),
            outboxScheduler = AndroidPlatformOutboxScheduler { _, done -> done() },
            clock = { NOW },
            frameworkAlwaysOn = { true },
        )
        val user = stopRequest(ACTIVE_CURSOR, expectedHostGeneration = 1)
        val rejected = runCatching { operations.execute(envelope(user, nonce = 91)) }.exceptionOrNull()
        assertTrue(rejected.isAndroidManagedStopRejection())
        assertEquals(0, store.commitCount)

        val recovered = user.toBuilder().setStopTunnel(user.stopTunnel.toBuilder()
            .setReason(TunnelStopReason.TUNNEL_STOP_REASON_RECOVERY)).build()
        assertEquals(MutationState.MUTATION_STATE_RUNNING,
            operations.execute(envelope(recovered, nonce = 92)).stopTunnel.command.state)
    }

    @Test
    fun `explicit stopped recovery uses typed owner absence and commits its native fence without new effects`() {
        val base = stoppedAuthority()
        val historical = base.copy(tunnelSession = requireNotNull(base.tunnelSession).copy(
            runtimeApply = AndroidRuntimeApplyOutcome.failed(
                CORE_VERSION, CORE_VERSION, "old native apply error", recoveryRequired = true,
            ),
        ))
        val store = FakeStore(historical)
        val noOwner = exactNoOwnerNativeRuntimeTopology().let {
            it.copy(fence = it.fence.copy(observedUnixMs = NOW))
        }
        var wakes = 0
        val operations = AndroidRepositoryControlV1PlatformHostMutationOperations(
            repository = AndroidPlatformStateRepository(store),
            outboxScheduler = AndroidPlatformOutboxScheduler { _, drained -> wakes++; drained() },
            nativeRuntimeTopology = AndroidPlatformNativeRuntimeTopologyObservationPort { noOwner },
            clock = { NOW },
        )
        val request = envelope(stopRequest(STOPPED_CURSOR, 1), nonce = 82)
        val result = operations.execute(request).stopTunnel
        assertEquals(MutationState.MUTATION_STATE_COMMITTED, result.command.state)
        assertEquals(TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED, result.tunnel.lifecycle.state)
        assertFalse(requireNotNull(store.authority.tunnelSession).runtimeApply.recoveryRequired)
        assertEquals("old native apply error", store.authority.tunnelSession?.runtimeApply?.error)
        assertEquals(historical.preferences, store.authority.preferences)
        assertEquals(noOwner.fence, store.lastCandidate?.nativeRuntimeTopologyFence)
        assertEquals(0, wakes)
        assertTrue(store.authority.host.effectHistories.values.flatten().isEmpty())
        operations.execute(request)
        assertEquals(1, store.commitCount)
    }

    @Test
    fun `unobserved or currently owned stopped recovery remains blocked without any durable change`() {
        val base = stoppedAuthority()
        val historical = base.copy(tunnelSession = requireNotNull(base.tunnelSession).copy(
            runtimeApply = AndroidRuntimeApplyOutcome.failed(
                CORE_VERSION, CORE_VERSION, "old native apply error", recoveryRequired = true,
            ),
        ))
        for (observation in listOf(
            AndroidPlatformNativeRuntimeTopologyObservation.Unknown("test:unknown", "receipt is unknown"),
            exactNativeRuntimeTopology(AndroidTunnelArtifactOwner(ACTIVE_CURSOR, ACTIVE_DESCRIPTOR)),
        )) {
            val store = FakeStore(historical)
            val operations = AndroidRepositoryControlV1PlatformHostMutationOperations(
                repository = AndroidPlatformStateRepository(store),
                outboxScheduler = AndroidPlatformOutboxScheduler { _, _ -> error("must not dispatch") },
                nativeRuntimeTopology = AndroidPlatformNativeRuntimeTopologyObservationPort { observation },
                clock = { NOW },
            )
            val error = assertThrows(AndroidControlV1OperationException::class.java) {
                operations.execute(envelope(stopRequest(STOPPED_CURSOR, 1), nonce = 83))
            }
            assertEquals(ErrorCode.ERROR_CODE_FAILED_PRECONDITION, error.code)
            assertEquals(historical, store.authority)
            assertEquals(0, store.commitCount)
        }
    }

    @Test
    fun `UpdateUI commits Ready notification and same-ref replay only re-wakes it`() {
        val store = FakeStore(absentAuthority(preferences = null))
        val fixture = fixture(store)
        val first = envelope(
            updateRequest(
                expectedHostGeneration = 1,
                expectedPreferencesGeneration = 0,
                language = "en-US",
                quickSettingsHintAcknowledged = true,
            ),
            nonce = 1,
        )

        val committed = fixture.operations.execute(first).updateUiPreferences

        assertEquals("en-US", committed.preferences.languageTag)
        assertEquals(1, committed.preferences.generation)
        assertTrue(committed.preferences.smartRouting)
        assertTrue(committed.preferences.quickSettingsHintAcknowledged)
        assertEquals(MutationState.MUTATION_STATE_RUNNING, committed.command.state)
        assertEquals(HostCommandPhase.HOST_COMMAND_PHASE_DISPATCHED, committed.command.phase)
        assertEquals(2, committed.command.hostStateVersion.generation)
        assertFalse(committed.command.replayed)
        assertEquals(1, store.commitCount)
        val firstEffect = store.authority.effect(first.mutationRef.logicalId)
        assertEquals(AndroidHostCommandEffectKind.PublishNotification, firstEffect.kind)
        assertEquals(AndroidHostCommandEffectState.Ready, firstEffect.state)
        assertEquals(listOf(firstEffect.effectID), fixture.delivered.map { it.effectID })

        val second = envelope(updateRequest(2, 1, "zh-CN"), nonce = 2)
        fixture.operations.execute(second)
        val preferencesAfterSecondCommit = store.authority.preferences
        val secondEffect = store.authority.effect(second.mutationRef.logicalId)
        val replay = fixture.operations.execute(first).updateUiPreferences

        assertEquals("zh-CN", replay.preferences.languageTag)
        assertEquals(2, replay.preferences.generation)
        assertTrue(replay.preferences.quickSettingsHintAcknowledged)
        assertEquals(3, replay.command.hostStateVersion.generation)
        assertEquals(MutationState.MUTATION_STATE_RUNNING, replay.command.state)
        assertFalse(replay.command.replayed)
        assertEquals(2, store.commitCount)
        assertEquals(preferencesAfterSecondCommit, store.authority.preferences)
        assertEquals(
            listOf(firstEffect.effectID, secondEffect.effectID, firstEffect.effectID),
            fixture.delivered.map { it.effectID },
        )
    }

    @Test
    fun `UpdateUI scheduler failure keeps Ready durable and same-ref retry re-wakes it`() {
        val store = FakeStore(absentAuthority(preferences = null))
        var wakeCalls = 0
        val delivered = mutableListOf<AndroidPlatformStatePostCommitWorkTicket>()
        val scheduler = AndroidPlatformOutboxScheduler { ticket, drained ->
            wakeCalls += 1
            if (wakeCalls == 1) error("injected notification scheduler failure")
            delivered += ticket
            drained()
        }
        val operations = operations(store, scheduler)
        val request = envelope(updateRequest(1, 0, "en-US"), nonce = 16)

        val failure = assertThrows(AndroidControlV1OperationException::class.java) {
            operations.execute(request)
        }

        assertEquals(ErrorCode.ERROR_CODE_UNAVAILABLE, failure.code)
        assertTrue(failure.retryable)
        assertEquals(1, store.commitCount)
        assertEquals(AndroidPlatformPreferences("en-US", true, 1), store.authority.preferences)
        val durableEffect = store.authority.effect(request.mutationRef.logicalId)
        assertEquals(AndroidHostCommandEffectState.Ready, durableEffect.state)
        assertEquals(AndroidHostCommandState.Running, store.authority.command(request).state)

        val replay = operations.execute(request).updateUiPreferences

        assertFalse(replay.command.replayed)
        assertEquals(MutationState.MUTATION_STATE_RUNNING, replay.command.state)
        assertEquals(1, store.commitCount)
        assertEquals(2, wakeCalls)
        assertEquals(listOf(durableEffect.effectID), delivered.map { it.effectID })
    }

    @Test
    fun `UpdateUI CAS exact winner becomes replay while a different winner conflicts`() {
        val initial = absentAuthority(preferences = null)
        val exactRequest = envelope(updateRequest(1, 0, "en-US"), nonce = 17)
        val exactWinnerStore = FakeStore(initial)
        fixture(exactWinnerStore).operations.execute(exactRequest)
        val exactLoserStore = FakeStore(initial).also {
            it.casConflictWinner = exactWinnerStore.authority
        }
        val exactLoser = fixture(exactLoserStore)

        val replay = exactLoser.operations.execute(exactRequest).updateUiPreferences

        assertFalse(replay.command.replayed)
        assertEquals(0, exactLoserStore.commitCount)
        assertEquals(AndroidPlatformPreferences("en-US", true, 1), exactLoserStore.authority.preferences)
        assertEquals(
            listOf(exactLoserStore.authority.effect(exactRequest.mutationRef.logicalId).effectID),
            exactLoser.delivered.map { it.effectID },
        )

        val differentWinnerRequest = envelope(updateRequest(1, 0, "zh-CN"), nonce = 18)
        val differentWinnerStore = FakeStore(initial)
        fixture(differentWinnerStore).operations.execute(differentWinnerRequest)
        val differentLoserStore = FakeStore(initial).also {
            it.casConflictWinner = differentWinnerStore.authority
        }
        val differentLoser = fixture(differentLoserStore)
        val losingRequest = envelope(updateRequest(1, 0, "fr-FR"), nonce = 19)

        val conflict = assertThrows(AndroidControlV1OperationException::class.java) {
            differentLoser.operations.execute(losingRequest)
        }

        assertEquals(ErrorCode.ERROR_CODE_CONFLICT, conflict.code)
        assertTrue(conflict.retryable)
        assertEquals(0, differentLoserStore.commitCount)
        assertEquals("zh-CN", differentLoserStore.authority.preferences?.languageTag)
        assertTrue(differentLoser.delivered.isEmpty())
    }

    @Test
    fun `process restart scan rebuilds lost UpdateUI notification wake`() {
        val store = FakeStore(absentAuthority(preferences = null))
        val request = envelope(updateRequest(1, 0, "en-US"), nonce = 20)
        val consumedWithoutClaim = AndroidPlatformOutboxScheduler { _, drained -> drained() }

        operations(store, consumedWithoutClaim).execute(request)

        val durableEffect = store.authority.effect(request.mutationRef.logicalId)
        assertEquals(AndroidHostCommandEffectState.Ready, durableEffect.state)
        val repository = AndroidPlatformStateRepository(store)
        val pump = AndroidPlatformOutboxPump(
            repository = repository,
            claimCoordinator = AndroidPlatformOutboxClaimCoordinator(repository),
            handlers = emptyMap(),
            clock = { NOW },
            leaseOwner = "restart-update-ui-test",
            claimLeasePolicy = AndroidPlatformOutboxClaimLeasePolicy.fixed(10_000),
        )
        val scheduled = mutableListOf<AndroidPlatformStatePostCommitWorkTicket>()

        val scan = pump.scanAndScheduleAtProcessStart { ticket ->
            scheduled += ticket
            AndroidPlatformOutboxWakeDisposition.Scheduled
        }

        assertEquals(listOf(durableEffect.effectID), scan.readyTickets.map { it.effectID })
        assertEquals(scan.readyTickets, scan.scheduledTickets)
        assertEquals(scan.readyTickets, scheduled)
        assertTrue(scan.scheduleFailures.isEmpty())
        assertEquals(1, store.commitCount)
    }

    @Test
    fun `absent and stopped Apply commit preferences without creating outbox work`() {
        listOf(
            absentAuthority(preferences()),
            stoppedAuthority(),
        ).forEachIndexed { index, initial ->
            val store = FakeStore(initial)
            val fixture = fixture(store)
            val expected = if (initial.tunnelSession == null) {
                absentExpectation()
            } else {
                sessionExpectation(STOPPED_CURSOR)
            }
            val response = fixture.operations.execute(
                envelope(
                    applyRequest(expected, expectedHostGeneration = 1, expectedPreferencesGeneration = 3),
                    nonce = index + 3,
                ),
            ).applyTunnelPreferences

            assertTrue(response.preferences.smartRouting)
            assertEquals(4, response.preferences.generation)
            assertEquals(MutationState.MUTATION_STATE_COMMITTED, response.command.state)
            assertEquals(HostCommandPhase.HOST_COMMAND_PHASE_SETTLED, response.command.phase)
            assertEquals(
                TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED,
                response.tunnel.lifecycle.state,
            )
            assertEquals(1, store.commitCount)
            assertTrue(fixture.delivered.isEmpty())
            assertTrue(store.authority.host.effectHistories.values.single().isEmpty())
        }
    }

    @Test
    fun `active Apply reserves Reload preparation and schedules its durable Ready ticket`() {
        val store = FakeStore(activeAuthority())
        val fixture = fixture(store)
        val response = fixture.operations.execute(
            envelope(
                applyRequest(
                    sessionExpectation(ACTIVE_CURSOR),
                    expectedHostGeneration = 1,
                    expectedPreferencesGeneration = 3,
                ),
                nonce = 5,
            ),
        ).applyTunnelPreferences

        val effect = store.authority.effect()
        assertEquals(MutationState.MUTATION_STATE_RUNNING, response.command.state)
        assertEquals(AndroidHostCommandEffectKind.PrepareTunnelPreferencesArtifact, effect.kind)
        assertEquals(AndroidHostCommandEffectState.Ready, effect.state)
        assertEquals(ACTIVE_CURSOR, effect.targetSession)
        assertEquals(ACTIVE_DESCRIPTOR, effect.appliedArtifact)
        assertEquals(3L, store.authority.preferences?.generation)
        assertEquals(1, store.commitCount)
        assertEquals(listOf(effect.effectID), fixture.delivered.map { it.effectID })
    }

    @Test
    fun `Start commit survives scheduler failure and exact replay re-wakes its Ready effect`() {
        val store = FakeStore(stoppedAuthority())
        var wakeCalls = 0
        val delivered = mutableListOf<AndroidPlatformStatePostCommitWorkTicket>()
        val scheduler = AndroidPlatformOutboxScheduler { ticket, drained ->
            wakeCalls += 1
            if (wakeCalls == 1) error("worker unavailable")
            delivered += ticket
            drained()
        }
        val operations = operations(store, scheduler)
        val request = envelope(
            startRequest(sessionExpectation(STOPPED_CURSOR), expectedHostGeneration = 1),
            nonce = 6,
        )

        val failure = assertThrows(AndroidControlV1OperationException::class.java) {
            operations.execute(request)
        }

        assertEquals(ErrorCode.ERROR_CODE_UNAVAILABLE, failure.code)
        assertTrue(failure.retryable)
        assertEquals(1, store.commitCount)
        assertEquals(AndroidHostCommandEffectState.Ready, store.authority.effect().state)

        operations.execute(
            envelope(
                applyRequest(
                    sessionExpectation(STOPPED_CURSOR),
                    expectedHostGeneration = 2,
                    expectedPreferencesGeneration = 3,
                ),
                nonce = 15,
            ),
        )
        val replay = operations.execute(request).startTunnel

        assertEquals(MutationState.MUTATION_STATE_RUNNING, replay.command.state)
        assertEquals(3, replay.command.hostStateVersion.generation)
        assertEquals(2, store.commitCount)
        assertEquals(2, wakeCalls)
        assertEquals(store.authority.effect().effectID, delivered.single().effectID)
    }

    @Test
    fun `framework Start stores its establish-only policy and public replay cannot remove it`() {
        val store = FakeStore(stoppedAuthority())
        val fixture = fixture(store)
        val request = envelope(
            startRequest(sessionExpectation(STOPPED_CURSOR), expectedHostGeneration = 1),
            nonce = 93,
        )
        val first = fixture.operations.executeFrameworkStart(request).startTunnel
        val command = store.authority.host.commands.getValue(request.mutationRef.logicalId)

        assertEquals(MutationState.MUTATION_STATE_RUNNING, first.command.state)
        assertTrue(command.canonicalPayload.endsWith("\"vpn_permission_mode\":\"establish_only\"}"))
        assertFalse(command.ref.payloadFingerprint == request.mutationRef.payloadFingerprint)
        assertThrows(AndroidControlV1OperationException::class.java) { fixture.operations.execute(request) }
        val replay = fixture.operations.executeFrameworkStart(request).startTunnel
        assertEquals(first.command, replay.command)
        assertEquals(1, store.commitCount)
        assertEquals(command, store.authority.host.commands.getValue(request.mutationRef.logicalId))
        assertEquals(2, fixture.delivered.size)
        assertEquals(fixture.delivered[0].effectID, fixture.delivered[1].effectID)
    }

    @Test
    fun `active Stop reserves cleanup while already-stopped Stop commits without work`() {
        val activeStore = FakeStore(activeAuthority())
        val activeFixture = fixture(activeStore)
        val activeResponse = activeFixture.operations.execute(
            envelope(stopRequest(ACTIVE_CURSOR, expectedHostGeneration = 1), nonce = 7),
        ).stopTunnel

        assertEquals(MutationState.MUTATION_STATE_RUNNING, activeResponse.command.state)
        assertEquals(
            TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPING,
            activeResponse.tunnel.lifecycle.state,
        )
        assertEquals(
            ACTIVE_CURSOR.ref.generation + 1,
            activeResponse.tunnel.lifecycle.session.session.ref.generation,
        )
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stopping, activeStore.authority.host.artifactLifecycle.phase)
        assertEquals(AndroidHostCommandEffectKind.StopNativeTunnel, activeStore.authority.effect().kind)
        assertEquals(1, activeFixture.delivered.size)

        val stoppedStore = FakeStore(stoppedAuthority())
        val stoppedFixture = fixture(stoppedStore)
        val stoppedResponse = stoppedFixture.operations.execute(
            envelope(stopRequest(STOPPED_CURSOR, expectedHostGeneration = 1), nonce = 8),
        ).stopTunnel

        assertEquals(MutationState.MUTATION_STATE_COMMITTED, stoppedResponse.command.state)
        assertEquals(HostCommandPhase.HOST_COMMAND_PHASE_SETTLED, stoppedResponse.command.phase)
        assertTrue(stoppedStore.authority.host.effectHistories.values.single().isEmpty())
        assertTrue(stoppedFixture.delivered.isEmpty())
    }

    @Test
    fun `pending permission Stop atomically cancels Start and fences a late callback`() {
        val scenario = pendingPermissionScenario()
        val store = FakeStore(scenario.authority)
        val broker = AndroidActivityVpnPermissionBroker(
            repository = AndroidPlatformStateRepository(store),
            clock = { NOW - 1 },
        )
        val launchRequest = broker.launchRequest(scenario.claim)
        val fixture = fixture(store)
        val pendingCursor = requireNotNull(scenario.claim.desiredSession)
        val request = envelope(
            stopRequest(
                pendingCursor,
                expectedHostGeneration = scenario.authority.host.version.generation,
            ),
            nonce = 23,
        )

        val response = fixture.operations.execute(request).stopTunnel

        assertEquals(MutationState.MUTATION_STATE_COMMITTED, response.command.state)
        assertEquals(HostCommandPhase.HOST_COMMAND_PHASE_SETTLED, response.command.phase)
        assertEquals(
            TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED,
            response.tunnel.lifecycle.state,
        )
        assertTrue(fixture.delivered.isEmpty())
        assertTrue(store.authority.permissionRequests.isEmpty())
        assertNull(store.authority.host.lifecycleOwnership.executionOwner)
        assertNull(store.authority.host.lifecycleOwnership.reservedStop)
        assertEquals(AndroidTunnelSessionPhase.Stopped, store.authority.tunnelSession?.phase)
        assertEquals(
            pendingCursor.ref.generation + 1,
            store.authority.tunnelSession?.ref?.generation,
        )
        val cancelledStart = store.authority.host.commands.getValue(
            scenario.claim.commandRef.logicalID,
        )
        val cancelledPermission = store.authority.host.effectHistories.getValue(
            scenario.claim.commandRef.logicalID,
        ).last()
        assertEquals(AndroidHostCommandState.RejectedTerminal, cancelledStart.state)
        assertEquals(AndroidHostCommandErrorCode.Cancelled, cancelledStart.error?.code)
        assertEquals(AndroidHostCommandEffectState.Cancelled, cancelledPermission.state)
        assertEquals(scenario.claim.effectID, cancelledPermission.effectID)
        assertEquals(
            AndroidHostCommandEffectProofOutcome.Cancelled,
            cancelledPermission.lastProof?.outcome,
        )
        val stop = store.authority.host.commands.getValue(request.mutationRef.logicalId)
        assertEquals(AndroidHostCommandState.Committed, stop.state)
        assertTrue(store.authority.host.effectHistories.getValue(stop.ref.logicalID).isEmpty())

        val stopped = store.authority
        val late = broker.captureCallback(launchRequest, granted = true)
        assertEquals(
            AndroidActivityVpnPermissionCaptureResult.Conflict(stopped.host.version),
            late,
        )
        assertEquals(stopped, store.authority)

        val commitCount = store.commitCount
        val replay = fixture.operations.execute(request).stopTunnel
        assertEquals(MutationState.MUTATION_STATE_COMMITTED, replay.command.state)
        assertEquals(commitCount, store.commitCount)
        assertTrue(fixture.delivered.isEmpty())
    }

    @Test
    fun `active Stop atomically cancels a claimed Core snapshot preparation and takes ownership`() {
        val initial = snapshotPreparationOwnedAuthority()
        val snapshot = initial.host.lifecycleOwnership.executionOwner?.command
            ?: error("snapshot preparation owner is absent")
        val snapshotEffect = initial.host.effectHistories.getValue(snapshot.ref.logicalID).single()
        assertEquals(AndroidHostCommandOperation.ReconcileCoreRuntimeSnapshot, snapshot.ref.operation)
        assertEquals(AndroidHostCommandEffectState.Claimed, snapshotEffect.state)
        val store = FakeStore(initial)
        val fixture = fixture(store)
        val request = envelope(
            stopRequest(ACTIVE_CURSOR, expectedHostGeneration = initial.host.version.generation),
            nonce = 21,
        )

        val response = fixture.operations.execute(request).stopTunnel

        assertEquals(MutationState.MUTATION_STATE_RUNNING, response.command.state)
        assertEquals(
            TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPING,
            response.tunnel.lifecycle.state,
        )
        val displaced = store.authority.host.commands.getValue(snapshot.ref.logicalID)
        val cancelled = store.authority.host.effectHistories.getValue(snapshot.ref.logicalID).single()
        assertEquals(AndroidHostCommandState.RejectedTerminal, displaced.state)
        assertEquals(AndroidHostCommandEffectState.Cancelled, cancelled.state)
        assertEquals(
            AndroidPlatformHostCommandIdentityPolicy.stopTakeoverCancellationProofID(
                store.authority.host.commands.getValue(request.mutationRef.logicalId).ref,
            ),
            cancelled.lastProof?.proofID,
        )
        val stop = store.authority.host.commands.getValue(request.mutationRef.logicalId)
        assertEquals(stop, store.authority.host.lifecycleOwnership.executionOwner?.command)
        assertNull(store.authority.host.lifecycleOwnership.reservedStop)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stopping, store.authority.host.artifactLifecycle.phase)
        val stopEffect = store.authority.host.effectHistories.getValue(stop.ref.logicalID).single()
        assertEquals(AndroidHostCommandEffectKind.StopNativeTunnel, stopEffect.kind)
        assertEquals(AndroidHostCommandEffectState.Ready, stopEffect.state)
        assertEquals(listOf(stopEffect.effectID), fixture.delivered.map { it.effectID })
    }

    @Test
    fun `active Stop advances its logical commit time when a Ready snapshot was staged in the same millisecond`() {
        val initial = snapshotPreparationReadyAtSameClockAuthority()
        val snapshot = requireNotNull(initial.host.lifecycleOwnership.executionOwner?.command)
        val store = FakeStore(initial)
        val fixture = fixture(store)
        val request = envelope(
            stopRequest(ACTIVE_CURSOR, expectedHostGeneration = initial.host.version.generation),
            nonce = 22,
        )

        fixture.operations.execute(request)

        val cancelled = store.authority.host.effectHistories.getValue(snapshot.ref.logicalID).single()
        assertEquals(AndroidHostCommandEffectState.Cancelled, cancelled.state)
        assertEquals(NOW + 1, cancelled.lastProof?.observedUnixMs)
        assertEquals(NOW + 1, store.authority.tunnelSession?.updatedAt)
        assertEquals(1, fixture.delivered.size)
    }

    @Test
    fun `corrupt Recover commits deterministic stopped fence and clears corrupt evidence`() {
        val store = FakeStore(corruptAuthority())
        val fixture = fixture(store)
        val response = fixture.operations.execute(
            envelope(recoverRequest(), nonce = 9),
        ).recoverTunnelSession

        assertEquals(MutationState.MUTATION_STATE_COMMITTED, response.command.state)
        assertEquals(
            TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED,
            response.tunnel.lifecycle.state,
        )
        assertTrue(response.tunnel.lifecycle.session.hasSession())
        assertFalse(response.tunnel.lifecycle.session.hasCorrupt())
        assertFalse(response.hasEvidence())
        assertNull(store.authority.corruptTunnelSnapshot)
        assertEquals(AndroidTunnelSessionPhase.Stopped, store.authority.tunnelSession?.phase)
        assertTrue(fixture.delivered.isEmpty())
    }

    @Test
    fun `new stale fences and reused logical identity return structured failures before persistence`() {
        val staleStore = FakeStore(stoppedAuthority())
        val stale = fixture(staleStore)
        val staleFailure = assertThrows(AndroidControlV1OperationException::class.java) {
            stale.operations.execute(
                envelope(
                    startRequest(sessionExpectation(STOPPED_CURSOR), expectedHostGeneration = 2),
                    nonce = 10,
                ),
            )
        }
        assertEquals(ErrorCode.ERROR_CODE_FAILED_PRECONDITION, staleFailure.code)
        assertEquals(
            "execute.start_tunnel.expected_host_state_version",
            staleFailure.violations.single().field,
        )
        assertEquals(0, staleStore.commitCount)

        val stalePreferencesStore = FakeStore(absentAuthority(preferences()))
        val stalePreferences = fixture(stalePreferencesStore)
        val stalePreferencesFailure = assertThrows(AndroidControlV1OperationException::class.java) {
            stalePreferences.operations.execute(
                envelope(
                    applyRequest(
                        absentExpectation(),
                        expectedHostGeneration = 1,
                        expectedPreferencesGeneration = 2,
                    ),
                    nonce = 13,
                ),
            )
        }
        assertEquals(ErrorCode.ERROR_CODE_FAILED_PRECONDITION, stalePreferencesFailure.code)
        assertEquals(
            "execute.apply_tunnel_preferences.expected_preferences_generation",
            stalePreferencesFailure.violations.single().field,
        )
        assertEquals(0, stalePreferencesStore.commitCount)

        val staleTunnelStore = FakeStore(stoppedAuthority())
        val staleTunnel = fixture(staleTunnelStore)
        val staleTunnelFailure = assertThrows(AndroidControlV1OperationException::class.java) {
            staleTunnel.operations.execute(
                envelope(
                    startRequest(absentExpectation(), expectedHostGeneration = 1),
                    nonce = 14,
                ),
            )
        }
        assertEquals(ErrorCode.ERROR_CODE_FAILED_PRECONDITION, staleTunnelFailure.code)
        assertEquals(
            "execute.start_tunnel.expected_tunnel",
            staleTunnelFailure.violations.single().field,
        )
        assertEquals(0, staleTunnelStore.commitCount)

        val conflictStore = FakeStore(absentAuthority(preferences = null))
        val conflict = fixture(conflictStore)
        conflict.operations.execute(
            envelope(updateRequest(1, 0, "en-US"), nonce = 11),
        )
        val reused = assertThrows(AndroidControlV1OperationException::class.java) {
            conflict.operations.execute(
                envelope(updateRequest(2, 1, "zh-CN"), nonce = 11),
            )
        }
        assertEquals(ErrorCode.ERROR_CODE_CONFLICT, reused.code)
        assertEquals("mutation_ref.logical_id", reused.violations.single().field)
        assertEquals(1, conflictStore.commitCount)
    }

    @Test
    fun `Store failures are mapped to retryable structured persistence errors`() {
        val store = FakeStore(absentAuthority(preferences = null)).also {
            it.commitFailure = AndroidPlatformStateStoreException("disk unavailable")
        }
        val fixture = fixture(store)

        val failure = assertThrows(AndroidControlV1OperationException::class.java) {
            fixture.operations.execute(
                envelope(updateRequest(1, 0, "en-US"), nonce = 12),
            )
        }

        assertEquals(ErrorCode.ERROR_CODE_PERSISTENCE_FAILED, failure.code)
        assertTrue(failure.retryable)
        assertEquals(0, store.commitCount)
    }

    private fun fixture(store: FakeStore): Fixture {
        val delivered = mutableListOf<AndroidPlatformStatePostCommitWorkTicket>()
        val scheduler = AndroidPlatformOutboxScheduler { ticket, drained ->
            delivered += ticket
            drained()
        }
        return Fixture(operations(store, scheduler), delivered)
    }

    private fun operations(
        store: FakeStore,
        scheduler: AndroidPlatformOutboxScheduler,
    ) = AndroidRepositoryControlV1PlatformHostMutationOperations(
        repository = AndroidPlatformStateRepository(store),
        outboxScheduler = scheduler,
        clock = { NOW },
    )

    private fun updateRequest(
        expectedHostGeneration: Long,
        expectedPreferencesGeneration: Long,
        language: String,
        quickSettingsHintAcknowledged: Boolean? = null,
    ): ExecuteRequest {
        val update = UpdateUiPreferencesRequest.newBuilder()
                .setExpectedHostStateVersion(hostVersion(expectedHostGeneration))
                .setExpectedGeneration(expectedPreferencesGeneration)
                .setLanguageTag(language)
        quickSettingsHintAcknowledged?.let(update::setQuickSettingsHintAcknowledged)
        return ExecuteRequest.newBuilder()
            .setUpdateUiPreferences(update)
            .build()
    }

    private fun applyRequest(
        expectedTunnel: TunnelSessionExpectation,
        expectedHostGeneration: Long,
        expectedPreferencesGeneration: Long,
    ): ExecuteRequest = ExecuteRequest.newBuilder()
        .setApplyTunnelPreferences(
            ApplyTunnelPreferencesRequest.newBuilder()
                .setExpectedHostStateVersion(hostVersion(expectedHostGeneration))
                .setExpectedPreferencesGeneration(expectedPreferencesGeneration)
                .setExpectedTunnel(expectedTunnel)
                .setSmartRouting(true),
        )
        .build()

    private fun startRequest(
        expectedTunnel: TunnelSessionExpectation,
        expectedHostGeneration: Long,
    ): ExecuteRequest = ExecuteRequest.newBuilder()
        .setStartTunnel(
            StartTunnelRequest.newBuilder()
                .setExpectedHostStateVersion(hostVersion(expectedHostGeneration))
                .setExpectedTunnel(expectedTunnel)
                .setProfileId("profile-start")
                .setSmartRouting(false),
        )
        .build()

    private fun stopRequest(
        expectedTunnel: AndroidTunnelSessionCursor,
        expectedHostGeneration: Long,
    ): ExecuteRequest = ExecuteRequest.newBuilder()
        .setStopTunnel(
            StopTunnelRequest.newBuilder()
                .setExpectedHostStateVersion(hostVersion(expectedHostGeneration))
                .setExpectedTunnel(expectedTunnel.protoCursor())
                .setReason(TunnelStopReason.TUNNEL_STOP_REASON_USER),
        )
        .build()

    private fun recoverRequest(): ExecuteRequest = ExecuteRequest.newBuilder()
        .setRecoverTunnelSession(
            RecoverTunnelSessionRequest.newBuilder()
                .setExpectedCorruptSnapshot(
                    CorruptTunnelSnapshot.newBuilder()
                        .setSha256(CORRUPT.sha256)
                        .setSizeBytes(CORRUPT.sizeBytes),
                ),
        )
        .build()

    private fun envelope(execute: ExecuteRequest, nonce: Int): RequestEnvelope {
        val canonical = AndroidControlV1HostCommandCanonicalizer.canonicalize(execute)
        val operation = when (execute.operationCase) {
            ExecuteRequest.OperationCase.UPDATE_UI_PREFERENCES -> Operation.OPERATION_UPDATE_UI_PREFERENCES
            ExecuteRequest.OperationCase.APPLY_TUNNEL_PREFERENCES ->
                Operation.OPERATION_APPLY_TUNNEL_PREFERENCES
            ExecuteRequest.OperationCase.START_TUNNEL -> Operation.OPERATION_START_TUNNEL
            ExecuteRequest.OperationCase.STOP_TUNNEL -> Operation.OPERATION_STOP_TUNNEL
            ExecuteRequest.OperationCase.RECOVER_TUNNEL_SESSION ->
                Operation.OPERATION_RECOVER_TUNNEL_SESSION
            else -> error("unsupported test operation")
        }
        return RequestEnvelope.newBuilder()
            .setRequestId("host-mutation-$nonce")
            .setExecute(execute)
            .setMutationRef(
                MutationRef.newBuilder()
                    .setLogicalId(
                        "m1:${NOW - 1_000}:${NOW + 60_000}:${nonce.toString(16).padStart(32, '0')}",
                    )
                    .setOperation(operation)
                    .setPayloadFingerprint(canonical.fingerprint)
                    .setCreatedUnixMs(NOW - 1_000)
                    .setExpiresUnixMs(NOW + 60_000),
            )
            .build()
    }

    private fun hostVersion(generation: Long): HostStateVersion = HostStateVersion.newBuilder()
        .setLineage(HOST_LINEAGE)
        .setGeneration(generation)
        .build()

    private fun absentExpectation(): TunnelSessionExpectation = TunnelSessionExpectation.newBuilder()
        .setAbsent(true)
        .build()

    private fun sessionExpectation(cursor: AndroidTunnelSessionCursor): TunnelSessionExpectation =
        TunnelSessionExpectation.newBuilder().setSession(cursor.protoCursor()).build()

    private fun AndroidTunnelSessionCursor.protoCursor(): TunnelSessionCursor =
        TunnelSessionCursor.newBuilder()
            .setRef(
                TunnelSessionRef.newBuilder()
                    .setOpaqueId(ref.token)
                    .setGeneration(ref.generation),
            )
            .setRevision(revision)
            .setUpdatedUnixMs(updatedUnixMs)
            .build()

    private fun AndroidPlatformStateAuthorityTransition.committedAuthority():
        AndroidPlatformStateAuthority =
        (this as AndroidPlatformStateAuthorityTransition.Commit).transaction.authority

    private fun absentAuthority(
        preferences: AndroidPlatformPreferences?,
    ): AndroidPlatformStateAuthority = AndroidPlatformStateAuthorityPolicy.fromBootstrapEnvelope(
        AndroidPlatformStateEnvelope(
            hostStateVersion = version(1),
            tunnelSession = null,
            preferences = preferences,
            permissionRequests = emptyList(),
            hostCommands = emptyMap(),
            dedupeFloorUnixMs = NOW - 100_000,
        ),
    )

    private fun stoppedAuthority(): AndroidPlatformStateAuthority =
        AndroidPlatformStateAuthorityPolicy.fromBootstrapEnvelope(
            AndroidPlatformStateEnvelope(
                hostStateVersion = version(1),
                tunnelSession = stoppedSession(),
                preferences = preferences(),
                permissionRequests = emptyList(),
                hostCommands = emptyMap(),
                dedupeFloorUnixMs = NOW - 100_000,
            ),
        )

    private fun corruptAuthority(): AndroidPlatformStateAuthority =
        AndroidPlatformStateAuthorityPolicy.fromBootstrapEnvelope(
            AndroidPlatformStateEnvelope(
                hostStateVersion = version(1),
                tunnelSession = null,
                corruptTunnelSnapshot = CORRUPT,
                preferences = preferences(),
                permissionRequests = emptyList(),
                hostCommands = emptyMap(),
                dedupeFloorUnixMs = NOW - 100_000,
            ),
        )

    private fun activeAuthority(): AndroidPlatformStateAuthority {
        val session = AndroidTunnelSession(
            phase = AndroidTunnelSessionPhase.Active,
            ref = ACTIVE_CURSOR.ref,
            revision = ACTIVE_CURSOR.revision,
            config = ACTIVE_CONFIG,
            configHash = ACTIVE_DESCRIPTOR.sha256,
            profileID = "profile-active",
            smartRouting = false,
            clashPort = 7890,
            updatedAt = ACTIVE_CURSOR.updatedUnixMs,
            runtimeApply = AndroidRuntimeApplyOutcome.applied(CORE_VERSION),
            configCoreStateVersion = CORE_VERSION,
        )
        return AndroidPlatformStateAuthority(
            host = AndroidHostDurableAggregate(
                version = version(1),
                commands = emptyMap(),
                effectHistories = emptyMap(),
                lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(null, null),
                artifactLifecycle = AndroidTunnelArtifactLifecycle.restoreStable(
                    AndroidTunnelArtifactOwner(ACTIVE_CURSOR, ACTIVE_DESCRIPTOR),
                ),
                tunnelPhase = AndroidTunnelSessionPhase.Active,
                dedupeFloorUnixMs = NOW - 100_000,
            ),
            tunnelSession = session,
            corruptTunnelSnapshot = null,
            preferences = preferences(),
            permissionRequests = emptyList(),
            dedupeFloorUnixMs = NOW - 100_000,
        )
    }

    private fun pendingPermissionScenario(): PendingPermissionScenario {
        val initial = stoppedAuthority()
        val payload = "{}"
        val fingerprint = MessageDigest.getInstance("SHA-256")
            .digest(payload.toByteArray(StandardCharsets.UTF_8))
            .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) }
        val ref = AndroidHostCommandRef(
            logicalID = "m1:${NOW - 5_000}:${NOW + 60_000}:${"a".repeat(32)}",
            operation = AndroidHostCommandOperation.StartTunnel,
            payloadFingerprint = "sha256:$fingerprint",
            createdUnixMs = NOW - 5_000,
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
            targetSession = STOPPED_CURSOR,
        )
        val prepareID = AndroidPlatformHostCommandIdentityPolicy.effectID(ref, 1)
        val reserved = AndroidPlatformStateAuthorityTransitionPolicy.reserveStart(
            current = initial,
            command = command,
            prepareEffectID = prepareID,
            nowUnixMs = NOW - 4_000,
        ).committedAuthority()
        val preparationClaim = AndroidHostDurableAggregatePolicy.claimEffect(
            aggregate = reserved.host,
            effectID = prepareID,
            leaseOwner = "pending-stop-preparation",
            leaseUntilUnixMs = NOW + 30_000,
            nowUnixMs = NOW - 3_900,
        )
        val prepared = reserved.copy(host = preparationClaim.next)
        val desiredCursor = AndroidPlatformHostCommandIdentityPolicy.startDesiredCursor(
            command = ref,
            current = STOPPED_CURSOR,
            nowUnixMs = NOW - 3_800,
        )
        val desired = AndroidPlatformTunnelSessionMaterialization(
            cursor = desiredCursor,
            descriptor = ACTIVE_DESCRIPTOR,
            config = ACTIVE_CONFIG,
            profileID = "profile-pending-stop",
            clashPort = 7890,
        )
        val permissionID = AndroidPlatformHostCommandIdentityPolicy.effectID(ref, 2)
        val exactPreparationClaim = requireNotNull(preparationClaim.claim)
        val pending = AndroidPlatformStateAuthorityTransitionPolicy.continuePreparedStart(
            current = prepared,
            prepareProof = AndroidHostCommandEffectProof(
                proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(
                    exactPreparationClaim,
                    AndroidHostCommandEffectProofOutcome.Succeeded,
                ),
                claim = exactPreparationClaim,
                outcome = AndroidHostCommandEffectProofOutcome.Succeeded,
                observedUnixMs = NOW - 3_700,
                desiredArtifact = ACTIVE_DESCRIPTOR,
                externalWitnessID = "test:pending-stop-artifact",
            ),
            desired = desired,
            permissionRoute = AndroidPlatformStartPermissionRoute.Request(
                successorEffectID = permissionID,
                registration = AndroidVpnPermissionRequestRegistration(
                    requestCode = AndroidPlatformHostCommandIdentityPolicy.permissionRequestCode(ref),
                    ref = desiredCursor.ref,
                    requestedAt = NOW - 3_600,
                ),
            ),
            nowUnixMs = NOW - 3_600,
        ).committedAuthority()
        val permissionClaim = AndroidHostDurableAggregatePolicy.claimEffect(
            aggregate = pending.host,
            effectID = permissionID,
            leaseOwner = "pending-stop-permission",
            leaseUntilUnixMs = NOW + 30_000,
            nowUnixMs = NOW - 3_500,
        )
        return PendingPermissionScenario(
            authority = pending.copy(host = permissionClaim.next),
            claim = requireNotNull(permissionClaim.claim),
        )
    }

    private fun snapshotPreparationOwnedAuthority(): AndroidPlatformStateAuthority {
        val initial = activeAuthority()
        val command = AndroidCoreRuntimeSnapshotReloadPayloadCodec.command(
            AndroidCoreRuntimeSnapshotReloadPayload(
                evidence = AndroidCoreRuntimeSnapshotEvidence.processObservation(
                    profileID = "profile-active",
                    targetCoreStateVersion = CORE_VERSION.copy(generation = CORE_VERSION.generation + 1),
                    observedUnixMs = NOW - 2_000,
                ),
                hostAdmissionUnixMs = NOW - 2_000,
                activeSession = ACTIVE_CURSOR,
            ),
        )
        val reserved = AndroidHostDurableAggregatePolicy.reserveAndEnqueue(
            aggregate = initial.host,
            command = command,
            firstEffect = AndroidHostDurableEffectSpec(
                effectID = AndroidPlatformHostCommandIdentityPolicy.effectID(command.ref, 1),
                kind = AndroidHostCommandEffectKind.PrepareTunnelPreferencesArtifact,
                targetSession = ACTIVE_CURSOR,
                appliedArtifact = ACTIVE_DESCRIPTOR,
            ),
            nowUnixMs = NOW - 1_500,
        )
        val claimed = AndroidHostDurableAggregatePolicy.claimEffect(
            aggregate = reserved.next,
            effectID = reserved.next.effectHistories.getValue(command.ref.logicalID).single().effectID,
            leaseOwner = "snapshot-stop-race-test",
            leaseUntilUnixMs = NOW + 10_000,
            nowUnixMs = NOW - 500,
        )
        return initial.copy(host = claimed.next, dedupeFloorUnixMs = claimed.next.dedupeFloorUnixMs)
    }

    private fun snapshotPreparationReadyAtSameClockAuthority(): AndroidPlatformStateAuthority {
        val initial = activeAuthority()
        val command = AndroidCoreRuntimeSnapshotReloadPayloadCodec.command(
            AndroidCoreRuntimeSnapshotReloadPayload(
                evidence = AndroidCoreRuntimeSnapshotEvidence.processObservation(
                    profileID = "profile-active",
                    targetCoreStateVersion = CORE_VERSION.copy(generation = CORE_VERSION.generation + 1),
                    observedUnixMs = NOW - 2_000,
                ),
                hostAdmissionUnixMs = NOW - 2_000,
                activeSession = ACTIVE_CURSOR,
            ),
        )
        val reserved = AndroidHostDurableAggregatePolicy.reserveAndEnqueue(
            aggregate = initial.host,
            command = command,
            firstEffect = AndroidHostDurableEffectSpec(
                effectID = AndroidPlatformHostCommandIdentityPolicy.effectID(command.ref, 1),
                kind = AndroidHostCommandEffectKind.PrepareTunnelPreferencesArtifact,
                targetSession = ACTIVE_CURSOR,
                appliedArtifact = ACTIVE_DESCRIPTOR,
            ),
            nowUnixMs = NOW,
        )
        return initial.copy(host = reserved.next, dedupeFloorUnixMs = reserved.next.dedupeFloorUnixMs)
    }

    private fun stoppedSession() = AndroidTunnelSession(
        phase = AndroidTunnelSessionPhase.Stopped,
        ref = STOPPED_CURSOR.ref,
        revision = STOPPED_CURSOR.revision,
        config = null,
        configHash = null,
        profileID = null,
        smartRouting = null,
        clashPort = null,
        updatedAt = STOPPED_CURSOR.updatedUnixMs,
        runtimeApply = AndroidRuntimeApplyOutcome.notRequired(),
        configCoreStateVersion = null,
    )

    private fun preferences() = AndroidPlatformPreferences("zh-CN", false, 3)

    private fun version(generation: Long) = AndroidHostStateVersion(HOST_LINEAGE, generation)

    private fun AndroidPlatformStateAuthority.effect() = host.effectHistories.values.flatten().single()

    private fun AndroidPlatformStateAuthority.effect(logicalID: String): AndroidHostCommandEffect =
        host.effectHistories.getValue(logicalID).single()

    private fun AndroidPlatformStateAuthority.command(
        request: RequestEnvelope,
    ): AndroidHostCommandRecord = host.commands.getValue(request.mutationRef.logicalId)

    private data class Fixture(
        val operations: AndroidRepositoryControlV1PlatformHostMutationOperations,
        val delivered: MutableList<AndroidPlatformStatePostCommitWorkTicket>,
    )

    private data class PendingPermissionScenario(
        val authority: AndroidPlatformStateAuthority,
        val claim: AndroidHostCommandEffectClaim,
    )

    private class FakeStore(initial: AndroidPlatformStateAuthority) : AndroidPlatformStateStore {
        var authority = initial
            private set
        var commitCount = 0
            private set
        var commitFailure: AndroidPlatformStateStoreException? = null
        var casConflictWinner: AndroidPlatformStateAuthority? = null
        var lastCandidate: AndroidPlatformStateAuthorityCommit? = null
            private set

        override fun load(): AndroidPlatformStateAuthority = authority

        override fun installIfAbsent(
            initial: AndroidPlatformStateAuthorityInstall,
        ): AndroidPlatformStateInstallResult = AndroidPlatformStateInstallResult.AlreadyInstalled(authority)

        override fun commit(
            candidate: AndroidPlatformStateAuthorityCommit,
        ): AndroidPlatformStateCommitResult {
            lastCandidate = candidate
            commitFailure?.let { throw it }
            casConflictWinner?.let { winner ->
                casConflictWinner = null
                authority = winner
                return AndroidPlatformStateCommitResult.Conflict(winner.host.version)
            }
            val fence = AndroidTunnelArtifactLifecycle.ownerFence(authority.host.artifactLifecycle)
            if (
                candidate.expectedHostStateVersion != authority.host.version ||
                candidate.expectedArtifactFence != fence
            ) {
                return AndroidPlatformStateCommitResult.Conflict(authority.host.version)
            }
            authority = candidate.authority
            commitCount += 1
            return AndroidPlatformStateCommitResult.Committed(authority.host.version)
        }

        override fun readArtifact(identity: AndroidTunnelArtifactContentIdentity): ByteArray? = null

        override fun commitPermissionResult(
            expectedHostStateVersion: AndroidHostStateVersion,
            requestCode: Int,
            expectedSessionRef: AndroidTunnelSessionRef,
            expectedRequestedUnixMs: Long,
            granted: Boolean,
        ): AndroidPlatformPermissionResultCommitResult =
            AndroidPlatformPermissionResultCommitResult.Conflict(authority.host.version)

        override fun close() = Unit
    }

    private companion object {
        const val NOW = 1_800_000_000_000L
        const val HOST_LINEAGE = "h1:11111111111111111111111111111111"
        const val ACTIVE_CONFIG = "{\"mode\":\"rule\"}"
        val CORE_VERSION = AndroidCoreStateVersion("s1:${"2".repeat(32)}", 7)
        val STOPPED_CURSOR = AndroidTunnelSessionCursor(
            ref = AndroidTunnelSessionRef("3".repeat(64), 4),
            revision = 1,
            updatedUnixMs = NOW - 20_000,
        )
        val ACTIVE_CURSOR = AndroidTunnelSessionCursor(
            ref = AndroidTunnelSessionRef("4".repeat(64), 5),
            revision = 2,
            updatedUnixMs = NOW - 10_000,
        )
        val ACTIVE_DESCRIPTOR = ACTIVE_CONFIG.toByteArray(StandardCharsets.UTF_8).let { bytes ->
            AndroidTunnelArtifactDescriptor(
                content = AndroidTunnelArtifactContentIdentity(
                    sha256 = MessageDigest.getInstance("SHA-256")
                        .digest(bytes)
                        .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) },
                    sizeBytes = bytes.size.toLong(),
                ),
                provenance = AndroidTunnelArtifactProvenance(CORE_VERSION, smartRouting = false),
            )
        }
        val CORRUPT = AndroidCorruptTunnelSnapshot("5".repeat(64), 41)
    }
}
