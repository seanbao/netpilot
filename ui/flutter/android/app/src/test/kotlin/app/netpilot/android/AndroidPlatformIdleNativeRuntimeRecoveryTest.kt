package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidPlatformIdleNativeRuntimeRecoveryTest {
    @Test
    fun `process recovery barrier synthesizes before Ready scan`() {
        val events = mutableListOf<String>()
        val scanner = AndroidPlatformIdleRuntimeRecoveryReadyScanner(
            recovery = AndroidPlatformIdleNativeRuntimeRecoveryPort {
                events += "ensure"
                AndroidPlatformIdleNativeRuntimeRecoveryResult.NoOp(
                    AndroidPlatformIdleNativeRuntimeRecoveryNoOpReason.TunnelNotActive,
                )
            },
            readyScan = {
                events += "scan"
                emptyScan()
            },
        )

        scanner.scan()

        assertEquals(listOf("ensure", "scan"), events)
    }

    @Test
    fun `process recovery barrier never scans Ready when synthesis remains contended`() {
        var scans = 0
        val scanner = AndroidPlatformIdleRuntimeRecoveryReadyScanner(
            recovery = AndroidPlatformIdleNativeRuntimeRecoveryPort {
                throw AndroidPlatformIdleNativeRuntimeRecoveryContentionException()
            },
            readyScan = {
                scans += 1
                emptyScan()
            },
        )

        assertThrows(AndroidPlatformIdleNativeRuntimeRecoveryContentionException::class.java) {
            scanner.scan()
        }
        assertEquals(0, scans)
    }

    @Test
    fun `shared pre-attach boundary fences owner-free Stop around idle recovery`() {
        val events = mutableListOf<String>()
        val result = convergeOwnerFreeStopAroundIdleRecovery(
            recovery = AndroidPlatformIdleNativeRuntimeRecoveryPort {
                events += "ensure"
                AndroidPlatformIdleNativeRuntimeRecoveryResult.NoOp(
                    AndroidPlatformIdleNativeRuntimeRecoveryNoOpReason.VpnPermissionRevoked,
                )
            },
            ownerFreeStopConvergence = AndroidOwnerFreeStopProcessStartConvergencePort {
                events += "owner-free"
            },
        )

        assertEquals(listOf("owner-free", "ensure", "owner-free"), events)
        assertEquals(
            AndroidPlatformIdleNativeRuntimeRecoveryNoOpReason.VpnPermissionRevoked,
            (result as AndroidPlatformIdleNativeRuntimeRecoveryResult.NoOp).reason,
        )
    }

    @Test
    fun `preexisting owner-free Stop commits before process Ready scan even when session is Stopped`() {
        val store = FakeStateStore(
            activeAuthority(),
            conflicts = 0,
            requireDetachedFence = false,
        )
        val repository = AndroidPlatformStateRepository(store)
        val staged = AndroidRevokedVpnPermissionStopCoordinator(
            repository = repository,
            outboxScheduler = AndroidPlatformOutboxScheduler { _, drained -> drained() },
            clock = { 10_050L },
            wakeMode =
                AndroidRevokedVpnPermissionStopCoordinator.WakeMode
                    .DeferUntilOwnerFreeCheckpoint,
        ).stageActiveTunnel() as AndroidVpnNotificationStopResult.Staged
        assertEquals(AndroidTunnelSessionPhase.Stopped, store.authority.tunnelSession?.phase)
        assertEquals(
            AndroidHostCommandEffectState.Ready,
            store.authority.host.effectHistories.getValue(staged.logicalID).single().state,
        )

        val proofStore = FakeProofStore(detachedState(EPOCH))
        val events = mutableListOf<String>()
        val scanner = AndroidPlatformIdleRuntimeRecoveryReadyScanner(
            recovery = null,
            readyScan = {
                events += "ready-scan"
                val authority = repository.snapshotAuthority()
                assertEquals(
                    AndroidHostCommandState.Committed,
                    authority.host.commands.getValue(staged.logicalID).state,
                )
                assertEquals(
                    AndroidHostCommandEffectState.Succeeded,
                    authority.host.effectHistories.getValue(staged.logicalID).single().state,
                )
                emptyScan()
            },
            ownerFreeStopConvergence = AndroidOwnerFreeStopProcessStartConvergence(
                repository = repository,
                proofStore = proofStore,
                processEpoch = EPOCH,
                recoveryWakeScheduler =
                    object : AndroidPlatformDurableRecoveryWakeScheduler {
                        override fun arm(request: AndroidPlatformDurableRecoveryWakeArmRequest) {
                            events += "recovery-wake"
                        }
                    },
                clock = { 10_100L },
            ),
        )

        scanner.scan()

        assertEquals(listOf("recovery-wake", "ready-scan"), events)
    }

    @Test
    fun `lost VPN owner commits Stop before process Ready scan`() {
        val store = FakeStateStore(
            activeAuthority(),
            conflicts = 0,
            requireDetachedFence = false,
        )
        val repository = AndroidPlatformStateRepository(store)
        val proofStore = FakeProofStore(detachedState(EPOCH))
        val events = mutableListOf<String>()
        var ordinaryOutboxWakes = 0
        val permissionFence = AndroidRevokedVpnPermissionIdleRestoreFence(
            repository = repository,
            outboxScheduler = AndroidPlatformOutboxScheduler { _, drained ->
                ordinaryOutboxWakes += 1
                drained()
            },
            ownsActiveVpn = { false },
            clock = { 10_100L },
        )
        val scanner = AndroidPlatformIdleRuntimeRecoveryReadyScanner(
            recovery = AndroidPlatformIdleNativeRuntimeRecovery(
                repository = repository,
                proofStore = proofStore,
                currentProcessEpoch = EPOCH,
                permissionFence = permissionFence,
            ),
            ownerFreeStopConvergence = AndroidOwnerFreeStopProcessStartConvergence(
                repository = repository,
                proofStore = proofStore,
                processEpoch = EPOCH,
                recoveryWakeScheduler =
                    object : AndroidPlatformDurableRecoveryWakeScheduler {
                        override fun arm(request: AndroidPlatformDurableRecoveryWakeArmRequest) {
                            events += "recovery-wake"
                        }
                    },
                clock = { 10_100L },
            ),
            readyScan = {
                events += "ready-scan"
                val authority = repository.snapshotAuthority()
                assertEquals(
                    AndroidTunnelArtifactLifecyclePhase.Stopped,
                    authority.host.artifactLifecycle.phase,
                )
                assertTrue(authority.host.artifactLifecycle.cleanupOwners.isEmpty())
                assertNull(authority.host.lifecycleOwnership.executionOwner)
                assertTrue(authority.host.commands.values.single().state.terminal)
                assertTrue(
                    authority.host.effectHistories.values
                        .flatten()
                        .single()
                        .state
                        .terminal,
                )
                emptyScan()
            },
        )

        scanner.scan()

        assertEquals(listOf("recovery-wake", "ready-scan"), events)
        assertEquals(0, ordinaryOutboxWakes)
    }

    @Test
    fun `revoked VPN permission fences every idle Restore before detached proof synthesis`() {
        val store = FakeStateStore(activeAuthority(), conflicts = 0)
        val proof = FakeProofStore(detachedState(EPOCH))
        var permissionChecks = 0
        val recovery = AndroidPlatformIdleNativeRuntimeRecovery(
            repository = AndroidPlatformStateRepository(store),
            proofStore = proof,
            currentProcessEpoch = EPOCH,
            permissionFence = AndroidPlatformIdleNativeRuntimePermissionFence {
                permissionChecks += 1
                false
            },
        )

        repeat(2) {
            val result = recovery.ensureObligation()
            assertEquals(
                AndroidPlatformIdleNativeRuntimeRecoveryNoOpReason.VpnPermissionRevoked,
                (result as AndroidPlatformIdleNativeRuntimeRecoveryResult.NoOp).reason,
            )
        }

        assertEquals(2, permissionChecks)
        assertEquals(0, store.commitAttempts)
        assertTrue(store.authority.host.commands.isEmpty())
    }

    @Test
    fun `ineligible detached runtime never observes or changes Android VPN ownership`() {
        val staleEpoch =
            AndroidPlatformNativeRuntimeProcessEpoch("pe1:${"b".repeat(64)}")
        val store = FakeStateStore(activeAuthority(), conflicts = 0)
        val proof = FakeProofStore(detachedState(staleEpoch))
        var permissionChecks = 0
        val recovery = AndroidPlatformIdleNativeRuntimeRecovery(
            repository = AndroidPlatformStateRepository(store),
            proofStore = proof,
            currentProcessEpoch = EPOCH,
            permissionFence = AndroidPlatformIdleNativeRuntimePermissionFence {
                permissionChecks += 1
                error("ineligible recovery must not touch Android VPN ownership")
            },
        )

        val result = recovery.ensureObligation()

        assertEquals(
            AndroidPlatformIdleNativeRuntimeRecoveryNoOpReason.RuntimeNotDetached,
            (result as AndroidPlatformIdleNativeRuntimeRecoveryResult.NoOp).reason,
        )
        assertEquals(0, permissionChecks)
        assertEquals(0, store.commitAttempts)
    }

    @Test
    fun `detached Active Stable authority reserves one internal Ready Start before claim`() {
        val fixture = fixture()

        val result = fixture.recovery.ensureObligation()
        val durable = (result as AndroidPlatformIdleNativeRuntimeRecoveryResult.Durable).authority
        val command = durable.host.commands.values.single()
        val effect = durable.host.effectHistories.getValue(command.ref.logicalID).single()
        val lifecycle = durable.host.artifactLifecycle
        val session = requireNotNull(durable.tunnelSession)

        assertEquals(AndroidHostCommandOperation.RestoreNativeRuntime, command.ref.operation)
        assertTrue(command.ref.operation.isInternalOperation())
        assertEquals(OLD_CURSOR, command.targetSession)
        assertEquals(AndroidHostCommandEffectKind.StartNativeTunnel, effect.kind)
        assertEquals(AndroidHostCommandEffectState.Ready, effect.state)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Recovering, lifecycle.phase)
        assertEquals(OLD_OWNER, lifecycle.applied)
        assertEquals(OLD_OWNER, lifecycle.rollback)
        assertEquals(DESCRIPTOR, lifecycle.desired?.artifact)
        assertEquals(AndroidTunnelSessionPhase.Active, session.phase)
        assertEquals(AndroidRuntimeApplyOutcome.pending(CORE_VERSION), session.runtimeApply)
        assertEquals(CONFIG, session.config)
        assertEquals(HASH, session.configHash)
        assertEquals(OLD_CURSOR.ref.generation + 1, session.ref.generation)
        val fencedRestore = requireNotNull(fixture.store.lastCandidate)
        assertNull(
            AndroidPlatformStateAppendAdmissionPolicy.classify(
                activeAuthority(),
                fencedRestore,
            ),
        )
        val unsafeFenceOmission = fencedRestore.copy(
            nativeRuntimeDetachedFence = null,
        )
        assertNull(
            AndroidPlatformStateAppendAdmissionPolicy.classify(
                activeAuthority(),
                unsafeFenceOmission,
            ),
        )

        val claim = AndroidHostDurableAggregatePolicy.claimEffect(
            durable.host,
            effect.effectID,
            fixture.epoch.leaseOwner(),
            leaseUntilUnixMs = 20_000,
            nowUnixMs = 10_100,
        )
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Applying, claim.next.artifactLifecycle.phase)
        assertNull(claim.next.artifactLifecycle.applied)
        assertNull(claim.next.artifactLifecycle.rollback)
        assertTrue(claim.next.artifactLifecycle.cleanupOwners.isEmpty())

        val replay = fixture.recovery.ensureObligation()
        assertEquals(
            AndroidPlatformIdleNativeRuntimeRecoveryNoOpReason.ArtifactNotStable,
            (replay as AndroidPlatformIdleNativeRuntimeRecoveryResult.NoOp).reason,
        )
        assertEquals(1, fixture.store.authority.host.commands.size)
    }

    @Test
    fun `detached fence witness and exact update time are bound into internal identity`() {
        val baseline = activeAuthority()
        val current = baseline.copy(
            host = baseline.host.copy(dedupeFloorUnixMs = 9_500),
            dedupeFloorUnixMs = 9_500,
        )
        val fixture = fixtureForAuthority(current)

        fixture.recovery.ensureObligation()

        val command = fixture.store.authority.host.commands.values.single()
        assertEquals(10_000L, command.ref.createdUnixMs)
        val committed = requireNotNull(fixture.store.lastCandidate)
        assertThrows(AndroidPlatformStateAuthorityException::class.java) {
            committed.copy(
                nativeRuntimeDetachedFence = requireNotNull(committed.nativeRuntimeDetachedFence)
                    .copy(externalWitnessID = "runtime:aliased-detached-proof"),
            )
        }
    }

    @Test
    fun `cleanup Detached after process older than horizon gets a fresh unexpired command window`() {
        val fixture = fixture()
        val cleanupCompleted = 40L * 24 * 60 * 60 * 1_000
        fixture.proof.state = fixture.proof.state.copy(
            processStartedUnixMs = 1,
            resourceRevision = 8,
            updatedUnixMs = cleanupCompleted,
            externalWitnessID = "runtime:late-resources-abandoned",
        )

        fixture.recovery.ensureObligation()

        val ref = fixture.store.authority.host.commands.values.single().ref
        assertEquals(cleanupCompleted, ref.createdUnixMs)
        assertEquals(cleanupCompleted + 30L * 24 * 60 * 60 * 1_000, ref.expiresUnixMs)
        assertTrue(ref.expiresUnixMs > ref.createdUnixMs)
    }

    @Test
    fun `internal Restore Start claim settles success through ordinary native Start proof`() {
        val fixture = fixture()
        val durable = (fixture.recovery.ensureObligation() as
            AndroidPlatformIdleNativeRuntimeRecoveryResult.Durable).authority
        val effect = durable.host.effectHistories.values.single().single()
        val claimedCandidate = AndroidHostDurableAggregatePolicy.claimEffect(
            durable.host,
            effect.effectID,
            fixture.epoch.leaseOwner(),
            leaseUntilUnixMs = 20_000,
            nowUnixMs = 10_100,
        )
        val claimedHost = claimedCandidate.next
        val claimed = durable.copy(host = claimedHost)
        val claim = requireNotNull(claimedCandidate.claim)
        val desired = claimed.materialization(requireNotNull(claim.desiredSession))
        val proof = proof(claim, AndroidHostCommandEffectProofOutcome.Succeeded, 10_200)
            .copy(desiredArtifact = DESCRIPTOR)

        val transition = AndroidPlatformStateAuthorityTransitionPolicy.completeNativeStartSuccess(
            current = claimed,
            nativeProof = proof,
            desired = desired,
            commandFence = claimed.host.commands.values.single(),
            nowUnixMs = 10_200,
        ) as AndroidPlatformStateAuthorityTransition.Commit
        val next = transition.transaction.authority

        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stable, next.host.artifactLifecycle.phase)
        assertEquals(desired.cursor, next.host.artifactLifecycle.applied?.sessionCursor)
        assertEquals(AndroidRuntimeApplyOutcome.applied(CORE_VERSION), next.tunnelSession?.runtimeApply)
        assertEquals(AndroidHostCommandState.Committed, next.host.commands.values.single().state)
        assertNull(next.host.lifecycleOwnership.executionOwner)
    }

    @Test
    fun `internal Restore terminal Start failure stops and rejects without retaining an owner`() {
        val fixture = fixture()
        val durable = (fixture.recovery.ensureObligation() as
            AndroidPlatformIdleNativeRuntimeRecoveryResult.Durable).authority
        val effect = durable.host.effectHistories.values.single().single()
        val claimedCandidate = AndroidHostDurableAggregatePolicy.claimEffect(
            durable.host,
            effect.effectID,
            fixture.epoch.leaseOwner(),
            leaseUntilUnixMs = 20_000,
            nowUnixMs = 10_100,
        )
        val claimedHost = claimedCandidate.next
        val claimed = durable.copy(host = claimedHost)
        val claim = requireNotNull(claimedCandidate.claim)
        val desired = claimed.materialization(requireNotNull(claim.desiredSession))
        val failure = proof(claim, AndroidHostCommandEffectProofOutcome.FailedTerminal, 10_200)
            .copy(
                nativeOwnerObservation =
                    AndroidHostCommandNativeOwnerObservation.DesiredOwnerNotApplied,
                detail = "cold native restore failed",
            )
        val stopped = AndroidPlatformHostCommandIdentityPolicy.stoppedSuccessorCursor(
            claim.commandRef,
            desired.cursor,
            10_200,
        )

        val transition = AndroidPlatformNativeFailureAuthorityTransitionPolicy.failStartNotApplied(
            current = claimed,
            proof = failure,
            desired = desired,
            stoppedCursor = stopped,
            nowUnixMs = 10_200,
        ) as AndroidPlatformStateAuthorityTransition.Commit
        val next = transition.transaction.authority

        assertEquals(AndroidTunnelSessionPhase.Stopped, next.tunnelSession?.phase)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stopped, next.host.artifactLifecycle.phase)
        assertEquals(AndroidHostCommandState.RejectedTerminal, next.host.commands.values.single().state)
        assertNull(next.host.lifecycleOwnership.executionOwner)
        assertTrue(next.host.artifactLifecycle.cleanupOwners.isEmpty())
    }

    @Test
    fun `repeated eligible CAS conflicts fail recovery instead of silently scanning`() {
        val fixture = fixture(conflicts = Int.MAX_VALUE)

        assertThrows(AndroidPlatformIdleNativeRuntimeRecoveryContentionException::class.java) {
            fixture.recovery.ensureObligation()
        }
        assertEquals(4, fixture.store.commitAttempts)
        assertTrue(fixture.store.authority.host.commands.isEmpty())
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stable, fixture.store.authority.host.artifactLifecycle.phase)
    }

    @Test
    fun `Service attach winning detached fence race rebases to no-op without Restore`() {
        val fixture = fixture(conflicts = 1)
        fixture.store.onConflict = {
            fixture.proof.state = fixture.proof.state.copy(
                serviceGeneration = 1,
                lifecycle = AndroidPlatformNativeRuntimeDurableLifecycle.Attached,
                resourceRevision = 4,
                updatedUnixMs = 10_100,
                externalWitnessID = "runtime:service-attached",
            )
        }

        val result = fixture.recovery.ensureObligation()

        assertEquals(
            AndroidPlatformIdleNativeRuntimeRecoveryNoOpReason.RuntimeNotDetached,
            (result as AndroidPlatformIdleNativeRuntimeRecoveryResult.NoOp).reason,
        )
        assertTrue(fixture.store.authority.host.commands.isEmpty())
    }

    @Test
    fun `non-current process epoch and non-detached runtime never create Restore`() {
        val wrongEpoch = fixture(proofEpoch = AndroidPlatformNativeRuntimeProcessEpoch("pe1:${"b".repeat(64)}"))
        assertEquals(
            AndroidPlatformIdleNativeRuntimeRecoveryNoOpReason.RuntimeNotDetached,
            (wrongEpoch.recovery.ensureObligation() as
                AndroidPlatformIdleNativeRuntimeRecoveryResult.NoOp).reason,
        )
        assertTrue(wrongEpoch.store.authority.host.commands.isEmpty())

        val attached = fixture()
        attached.proof.state = attached.proof.state.copy(
            serviceGeneration = 1,
            lifecycle = AndroidPlatformNativeRuntimeDurableLifecycle.Attached,
            resourceRevision = 4,
        )
        assertEquals(
            AndroidPlatformIdleNativeRuntimeRecoveryNoOpReason.RuntimeNotDetached,
            (attached.recovery.ensureObligation() as
                AndroidPlatformIdleNativeRuntimeRecoveryResult.NoOp).reason,
        )
        assertTrue(attached.store.authority.host.commands.isEmpty())

        val unstable = fixture()
        unstable.proof.state = unstable.proof.state.copy(
            serviceGeneration = 1,
            lifecycle = AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady,
            resourceRevision = 3,
            activeReceiptKey = AndroidPlatformNativeRuntimeReceiptKey(
                effectID = "e1:${"7".repeat(32)}",
                attempt = 1,
                claimFingerprint = "sha256:${"8".repeat(64)}",
                kind = AndroidHostCommandEffectKind.StartNativeTunnel,
                processEpoch = EPOCH,
                serviceGeneration = 1,
            ),
        )
        assertEquals(
            AndroidPlatformIdleNativeRuntimeRecoveryNoOpReason.RuntimeNotDetached,
            (unstable.recovery.ensureObligation() as
                AndroidPlatformIdleNativeRuntimeRecoveryResult.NoOp).reason,
        )
        assertTrue(unstable.store.authority.host.commands.isEmpty())
    }

    @Test
    fun `plain Retired waits fail closed while cleanup-complete Detached is WorkManager eligible`() {
        val fixture = fixture()
        fixture.proof.state = fixture.proof.state.copy(
            serviceGeneration = 7,
            lifecycle = AndroidPlatformNativeRuntimeDurableLifecycle.Retired,
            resourceRevision = 4,
            updatedUnixMs = 10_100,
            externalWitnessID = "runtime:service-retired",
            detail = "physical abandonment pending",
        )

        val retired = fixture.recovery.ensureObligation()

        assertEquals(
            AndroidPlatformIdleNativeRuntimeRecoveryNoOpReason.RuntimeNotDetached,
            (retired as AndroidPlatformIdleNativeRuntimeRecoveryResult.NoOp).reason,
        )
        assertEquals(0, fixture.store.commitAttempts)
        assertTrue(fixture.store.authority.host.commands.isEmpty())

        fixture.proof.state = fixture.proof.state.copy(
            serviceGeneration = null,
            lifecycle = AndroidPlatformNativeRuntimeDurableLifecycle.Detached,
            resourceRevision = 6,
            updatedUnixMs = 10_200,
            externalWitnessID = "runtime:resources-abandoned",
            detail = null,
        )
        val cleaned = fixture.recovery.ensureObligation()
        assertTrue(cleaned is AndroidPlatformIdleNativeRuntimeRecoveryResult.Durable)
        assertEquals(1, fixture.store.authority.host.commands.size)
    }

    @Test
    fun `Stopped and Active non-Stable authorities never create Restore`() {
        val stopped = AndroidPlatformStateAuthorityPolicy.fromBootstrapEnvelope(
            AndroidPlatformStateEnvelope(
                hostStateVersion = HOST_VERSION,
                tunnelSession = AndroidTunnelSession(
                    phase = AndroidTunnelSessionPhase.Stopped,
                    ref = OLD_CURSOR.ref,
                    revision = OLD_CURSOR.revision,
                    config = null,
                    configHash = null,
                    profileID = null,
                    smartRouting = null,
                    clashPort = null,
                    updatedAt = OLD_CURSOR.updatedUnixMs,
                ),
                preferences = null,
                permissionRequests = emptyList(),
                hostCommands = emptyMap(),
                dedupeFloorUnixMs = 1,
            ),
        )
        val stoppedFixture = fixtureForAuthority(stopped)
        assertEquals(
            AndroidPlatformIdleNativeRuntimeRecoveryNoOpReason.TunnelNotActive,
            (stoppedFixture.recovery.ensureObligation() as
                AndroidPlatformIdleNativeRuntimeRecoveryResult.NoOp).reason,
        )
        assertEquals(0, stoppedFixture.store.commitAttempts)

        val first = fixture()
        val recovering = (first.recovery.ensureObligation() as
            AndroidPlatformIdleNativeRuntimeRecoveryResult.Durable).authority
        val nonStable = fixtureForAuthority(recovering)
        assertEquals(
            AndroidPlatformIdleNativeRuntimeRecoveryNoOpReason.ArtifactNotStable,
            (nonStable.recovery.ensureObligation() as
                AndroidPlatformIdleNativeRuntimeRecoveryResult.NoOp).reason,
        )
        assertEquals(0, nonStable.store.commitAttempts)
        assertEquals(1, nonStable.store.authority.host.commands.size)
    }

    @Test
    fun `existing lifecycle execution owner prevents idle Restore reservation`() {
        val current = activeAuthority()
        val commandRef = commandRef(AndroidHostCommandOperation.ApplyTunnelPreferences, "5")
        val command = AndroidHostCommandRecord(
            ref = commandRef,
            canonicalPayload = "{}",
            phase = AndroidHostCommandPhase.Preparing,
            state = AndroidHostCommandState.Running,
            createdUnixMs = commandRef.createdUnixMs,
            updatedUnixMs = commandRef.createdUnixMs,
            terminalUnixMs = null,
            targetSession = OLD_CURSOR,
        )
        val owned = AndroidHostDurableAggregatePolicy.reserveAndEnqueue(
            aggregate = current.host,
            command = command,
            firstEffect = AndroidHostDurableEffectSpec(
                effectID = AndroidPlatformHostCommandIdentityPolicy.effectID(commandRef, 1),
                kind = AndroidHostCommandEffectKind.PrepareTunnelPreferencesArtifact,
                targetSession = OLD_CURSOR,
                appliedArtifact = DESCRIPTOR,
            ),
            nowUnixMs = commandRef.createdUnixMs,
        ).next
        val fixture = fixtureForAuthority(current.copy(host = owned))

        val result = fixture.recovery.ensureObligation()

        assertEquals(
            AndroidPlatformIdleNativeRuntimeRecoveryNoOpReason.LifecycleOwned,
            (result as AndroidPlatformIdleNativeRuntimeRecoveryResult.NoOp).reason,
        )
        assertEquals(0, fixture.store.commitAttempts)
        assertEquals(command.ref, fixture.store.authority.host.lifecycleOwnership.executionOwner?.command?.ref)
    }

    @Test
    fun `reserved Stop and its execution owner prevent a second Restore`() {
        val first = fixture()
        val recovering = (first.recovery.ensureObligation() as
            AndroidPlatformIdleNativeRuntimeRecoveryResult.Durable).authority
        val effect = recovering.host.effectHistories.values.single().single()
        val claimed = AndroidHostDurableAggregatePolicy.claimEffect(
            recovering.host,
            effect.effectID,
            EPOCH.leaseOwner(),
            leaseUntilUnixMs = 20_000,
            nowUnixMs = 10_100,
        ).next
        val desiredCursor = requireNotNull(claimed.artifactLifecycle.desired).sessionCursor
        val stopRef = commandRef(AndroidHostCommandOperation.StopTunnel, "6", created = 10_150)
        val reserved = AndroidHostDurableAggregatePolicy.planStop(
            aggregate = claimed,
            stop = AndroidHostLifecycleIntent(stopRef, "{}", desiredCursor),
            stoppedCursor = null,
            cancellationEvidence = null,
            nowUnixMs = 10_150,
        ).next
        assertTrue(reserved.lifecycleOwnership.reservedStop != null)
        val fixture = fixtureForAuthority(recovering.copy(host = reserved))

        fixture.recovery.ensureObligation()

        assertEquals(0, fixture.store.commitAttempts)
        assertTrue(fixture.store.authority.host.lifecycleOwnership.executionOwner != null)
        assertTrue(fixture.store.authority.host.lifecycleOwnership.reservedStop != null)
        assertEquals(2, fixture.store.authority.host.commands.size)
    }

    @Test
    fun `repeated revoked-permission fence reuses the Stop waiting behind a claimed native effect`() {
        val first = fixture()
        val recovering = (first.recovery.ensureObligation() as
            AndroidPlatformIdleNativeRuntimeRecoveryResult.Durable).authority
        val effect = recovering.host.effectHistories.values.single().single()
        val claimed = AndroidHostDurableAggregatePolicy.claimEffect(
            recovering.host,
            effect.effectID,
            EPOCH.leaseOwner(),
            leaseUntilUnixMs = 20_000,
            nowUnixMs = 10_100,
        ).next
        val store = FakeStateStore(
            recovering.copy(host = claimed),
            conflicts = 0,
            requireDetachedFence = false,
        )
        val scheduler = AndroidPlatformOutboxScheduler { _, drained -> drained() }
        val coordinator = AndroidRevokedVpnPermissionStopCoordinator(
            repository = AndroidPlatformStateRepository(store),
            outboxScheduler = scheduler,
            clock = { 20_000L },
        )

        val firstFence = coordinator.stageActiveTunnel()
        val secondFence = coordinator.stageActiveTunnel()

        assertTrue(
            "first fence did not stage: $firstFence",
            firstFence is AndroidVpnNotificationStopResult.Staged,
        )
        assertTrue(
            "second fence did not reuse the staged Stop: $secondFence",
            secondFence is AndroidVpnNotificationStopResult.Staged,
        )
        assertEquals(
            (firstFence as AndroidVpnNotificationStopResult.Staged).logicalID,
            (secondFence as AndroidVpnNotificationStopResult.Staged).logicalID,
        )
        assertEquals(
            1,
            store.authority.host.commands.values.count {
                it.ref.operation == AndroidHostCommandOperation.StopTunnel
            },
        )
        assertTrue(store.authority.host.lifecycleOwnership.reservedStop != null)
    }

    @Test
    fun `repeated revoked-permission fence reuses the in-flight execution-owner Stop`() {
        val store = FakeStateStore(
            activeAuthority(),
            conflicts = 0,
            requireDetachedFence = false,
        )
        val coordinator = AndroidRevokedVpnPermissionStopCoordinator(
            repository = AndroidPlatformStateRepository(store),
            outboxScheduler = AndroidPlatformOutboxScheduler { _, drained -> drained() },
            clock = { 10_000L },
        )

        val firstFence = coordinator.stageActiveTunnel()
        val secondFence = coordinator.stageActiveTunnel()

        assertTrue(firstFence is AndroidVpnNotificationStopResult.Staged)
        assertTrue(secondFence is AndroidVpnNotificationStopResult.Staged)
        val stagedFirst = firstFence as AndroidVpnNotificationStopResult.Staged
        val stagedSecond = secondFence as AndroidVpnNotificationStopResult.Staged
        assertEquals(
            stagedFirst.logicalID,
            stagedSecond.logicalID,
        )
        assertEquals(
            stagedFirst.logicalID,
            store.authority.host.lifecycleOwnership.executionOwner?.command?.ref?.logicalID,
        )
        assertEquals(AndroidTunnelSessionPhase.Stopped, store.authority.tunnelSession?.phase)
        assertEquals(
            1,
            store.authority.host.commands.values.count {
                it.ref.operation == AndroidHostCommandOperation.StopTunnel
            },
        )
    }

    @Test
    fun `concurrent revoked-permission fence converges to the Stop that won its Authority CAS`() {
        val first = fixture()
        val recovering = (first.recovery.ensureObligation() as
            AndroidPlatformIdleNativeRuntimeRecoveryResult.Durable).authority
        val effect = recovering.host.effectHistories.values.single().single()
        val claimed = AndroidHostDurableAggregatePolicy.claimEffect(
            recovering.host,
            effect.effectID,
            EPOCH.leaseOwner(),
            leaseUntilUnixMs = 30_000,
            nowUnixMs = 10_100,
        ).next
        val initial = recovering.copy(host = claimed)
        val activeCursor = requireNotNull(initial.tunnelSession).cursor()
        val competingRef = commandRef(
            AndroidHostCommandOperation.StopTunnel,
            "7",
            created = 19_000,
        )
        val competingHost = AndroidHostDurableAggregatePolicy.planStop(
            aggregate = claimed,
            stop = AndroidHostLifecycleIntent(competingRef, "{}", activeCursor),
            stoppedCursor = null,
            cancellationEvidence = null,
            nowUnixMs = 19_000,
        ).next
        val store = FakeStateStore(
            initial,
            conflicts = 1,
            requireDetachedFence = false,
        ).also { fake ->
            fake.onConflict = {
                fake.authority = initial.copy(host = competingHost)
            }
        }
        val coordinator = AndroidRevokedVpnPermissionStopCoordinator(
            repository = AndroidPlatformStateRepository(store),
            outboxScheduler = AndroidPlatformOutboxScheduler { _, drained -> drained() },
            clock = { 20_000L },
        )

        val result = coordinator.stageActiveTunnel()

        assertTrue(
            "losing fence did not converge to the competing Stop: $result",
            result is AndroidVpnNotificationStopResult.Staged,
        )
        assertEquals(
            competingRef.logicalID,
            (result as AndroidVpnNotificationStopResult.Staged).logicalID,
        )
        assertEquals(
            1,
            store.authority.host.commands.values.count {
                it.ref.operation == AndroidHostCommandOperation.StopTunnel
            },
        )
        assertEquals(
            competingRef,
            store.authority.host.lifecycleOwnership.reservedStop?.command?.ref,
        )
    }

    @Test
    fun `reserved Stop remains the revoke fence after current cursor advances past its target`() {
        val first = fixture()
        val recovering = (first.recovery.ensureObligation() as
            AndroidPlatformIdleNativeRuntimeRecoveryResult.Durable).authority
        val effect = recovering.host.effectHistories.values.single().single()
        val claimed = AndroidHostDurableAggregatePolicy.claimEffect(
            recovering.host,
            effect.effectID,
            EPOCH.leaseOwner(),
            leaseUntilUnixMs = 30_000,
            nowUnixMs = 10_100,
        ).next
        val store = FakeStateStore(
            recovering.copy(host = claimed),
            conflicts = 0,
            requireDetachedFence = false,
        )
        val coordinator = AndroidRevokedVpnPermissionStopCoordinator(
            repository = AndroidPlatformStateRepository(store),
            outboxScheduler = AndroidPlatformOutboxScheduler { _, drained -> drained() },
            clock = { 20_000L },
        )
        val firstResult = coordinator.stageActiveTunnel()
        assertTrue(
            "initial fence did not stage: $firstResult",
            firstResult is AndroidVpnNotificationStopResult.Staged,
        )
        val firstFence = firstResult as AndroidVpnNotificationStopResult.Staged
        val waiter = requireNotNull(store.authority.host.lifecycleOwnership.reservedStop)
        val predecessor = requireNotNull(
            store.authority.host.lifecycleOwnership.executionOwner
                ?.effects
                ?.single()
                ?.targetSession,
        )
        val successor = requireNotNull(store.authority.tunnelSession).cursor()
        assertNotEquals(predecessor, successor)
        val predecessorCommand = waiter.command.copy(targetSession = predecessor)
        val predecessorWaiter = waiter.copy(
            command = predecessorCommand,
            cleanupTargetAtReservation = predecessor,
        )
        val host = store.authority.host.copy(
            commands = store.authority.host.commands +
                (predecessorCommand.ref.logicalID to predecessorCommand),
            lifecycleOwnership = store.authority.host.lifecycleOwnership.copy(
                reservedStop = predecessorWaiter,
            ),
        )
        store.authority = store.authority.copy(
            host = host,
        )
        val commitsBeforeReplay = store.commitAttempts

        val replay = coordinator.stageActiveTunnel()

        assertTrue(replay is AndroidVpnNotificationStopResult.Staged)
        assertEquals(
            firstFence.logicalID,
            (replay as AndroidVpnNotificationStopResult.Staged).logicalID,
        )
        assertEquals(commitsBeforeReplay, store.commitAttempts)
        assertEquals(
            predecessor,
            store.authority.host.lifecycleOwnership.reservedStop?.command?.targetSession,
        )
        assertEquals(successor, requireNotNull(store.authority.tunnelSession).cursor())
    }

    @Test
    fun `framework revoke can persist Stop without dispatching it back into retiring Service`() {
        val store = FakeStateStore(
            activeAuthority(),
            conflicts = 0,
            requireDetachedFence = false,
        )
        var dispatchedWakes = 0
        val result = AndroidRevokedVpnPermissionStopCoordinator(
            repository = AndroidPlatformStateRepository(store),
            outboxScheduler = AndroidPlatformOutboxScheduler { _, drained ->
                dispatchedWakes += 1
                drained()
            },
            clock = { 10_000L },
            wakeMode =
                AndroidRevokedVpnPermissionStopCoordinator.WakeMode
                    .DeferUntilOwnerFreeCheckpoint,
        ).stageActiveTunnel()

        assertTrue(result is AndroidVpnNotificationStopResult.Staged)
        assertEquals(0, dispatchedWakes)
        val logicalID = (result as AndroidVpnNotificationStopResult.Staged).logicalID
        val effect = store.authority.host.effectHistories.getValue(logicalID).single()
        assertEquals(AndroidHostCommandEffectState.Ready, effect.state)
        assertEquals(AndroidTunnelSessionPhase.Stopped, store.authority.tunnelSession?.phase)
    }

    @Test
    fun `expired owner-free Stop crosses Unknown without renewing or dispatching its claim`() {
        for (claimEpoch in listOf(EPOCH, AndroidPlatformNativeRuntimeProcessEpoch("pe1:${"b".repeat(64)}"))) {
            for (expireAfterSeal in listOf(false, true)) {
                val store = FakeStateStore(activeAuthority(), conflicts = 0, requireDetachedFence = false)
                val staged = AndroidRevokedVpnPermissionStopCoordinator(
                    repository = AndroidPlatformStateRepository(store),
                    outboxScheduler = AndroidPlatformOutboxScheduler { _, _ -> error("unexpected dispatch") },
                    clock = { 10_000L },
                    wakeMode = AndroidRevokedVpnPermissionStopCoordinator.WakeMode.DeferUntilOwnerFreeCheckpoint,
                ).stageActiveTunnel() as AndroidVpnNotificationStopResult.Staged
                val ready = store.authority.host.effectHistories.getValue(staged.logicalID).single()
                store.authority = store.authority.copy(host = AndroidHostDurableAggregatePolicy.claimEffect(
                    store.authority.host, ready.effectID, claimEpoch.leaseOwner(),
                    leaseUntilUnixMs = 10_100L, nowUnixMs = 10_001L,
                ).next)
                val retained = store.authority.host.effectHistories.getValue(staged.logicalID).single()
                store.committedAuthorities.clear()
                var now = if (expireAfterSeal) 10_050L else 10_101L
                val proofStore = FakeProofStore(detachedState(EPOCH)).apply {
                    afterSeal = { now = 10_101L }
                }
                val coordinator = AndroidRevokedVpnPermissionStopConvergenceCoordinator(
                    repository = AndroidPlatformStateRepository(store), proofStore = proofStore,
                    processEpoch = EPOCH,
                    recoveryWakeScheduler = object : AndroidPlatformDurableRecoveryWakeScheduler {
                        override fun arm(request: AndroidPlatformDurableRecoveryWakeArmRequest) {
                            error("expired claim must not be rearmed")
                        }
                    }, clock = { now },
                )
                val result = coordinator.converge(staged.logicalID, proofStore.state)
                assertTrue(result is AndroidRevokedVpnPermissionStopConvergenceResult.Committed)
                val history = store.committedAuthorities.map {
                    it.host.effectHistories.getValue(staged.logicalID).single()
                }
                assertEquals(listOf(AndroidHostCommandEffectState.Unknown, AndroidHostCommandEffectState.Succeeded),
                    history.map { it.state })
                assertEquals(AndroidHostCommandEffectProofOutcome.Unknown, history.first().lastProof?.outcome)
                assertEquals(retained.attempt, history.last().attempt)
                assertEquals(retained.leaseOwner, history.first().leaseOwner)
                assertEquals(retained.leaseUntilUnixMs, history.first().leaseUntilUnixMs)
                assertEquals(AndroidHostCommandState.Committed, store.authority.host.commands.getValue(staged.logicalID).state)
                assertNull(store.authority.host.lifecycleOwnership.executionOwner)
                assertTrue(store.authority.host.artifactLifecycle.cleanupOwners.isEmpty())
                assertTrue(store.lastCandidate?.nativeRuntimeFence != null)
            }
        }
    }

    @Test
    fun `owner-free revoke checkpoint commits deferred Stop before native lease expiry`() {
        val store = FakeStateStore(
            activeAuthority(),
            conflicts = 0,
            requireDetachedFence = false,
        )
        val repository = AndroidPlatformStateRepository(store)
        val staged = AndroidRevokedVpnPermissionStopCoordinator(
            repository = repository,
            outboxScheduler = AndroidPlatformOutboxScheduler { _, drained -> drained() },
            clock = { 10_000L },
            wakeMode =
                AndroidRevokedVpnPermissionStopCoordinator.WakeMode
                    .DeferUntilOwnerFreeCheckpoint,
        ).stageActiveTunnel() as AndroidVpnNotificationStopResult.Staged
        val proofStore = FakeProofStore(detachedState(EPOCH))
        val armed = mutableListOf<AndroidPlatformDurableRecoveryWakeArmRequest>()
        val result = AndroidRevokedVpnPermissionStopConvergenceCoordinator(
            repository = repository,
            proofStore = proofStore,
            processEpoch = EPOCH,
            recoveryWakeScheduler = object : AndroidPlatformDurableRecoveryWakeScheduler {
                override fun arm(request: AndroidPlatformDurableRecoveryWakeArmRequest) {
                    armed += request
                }
            },
            clock = { 10_100L },
        ).converge(staged.logicalID, proofStore.state)

        assertTrue(result is AndroidRevokedVpnPermissionStopConvergenceResult.Committed)
        assertEquals(1, armed.size)
        assertTrue(armed.single().leaseUntilUnixMs > proofStore.lastSealUnixMs)
        assertTrue(proofStore.lastSealUnixMs < requireNotNull(proofStore.lastSealedClaim).leaseUntilUnixMs)
        val command = store.authority.host.commands.getValue(staged.logicalID)
        val effect = store.authority.host.effectHistories.getValue(staged.logicalID).single()
        assertEquals(AndroidHostCommandState.Committed, command.state)
        assertEquals(AndroidHostCommandEffectState.Succeeded, effect.state)
        assertEquals(AndroidHostCommandEffectProofOutcome.Succeeded, effect.lastProof?.outcome)
        assertTrue(effect.lastProof?.nativeRuntimeFenceFingerprint != null)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stopped, store.authority.host.artifactLifecycle.phase)
        assertTrue(store.authority.host.artifactLifecycle.cleanupOwners.isEmpty())
        assertNull(store.authority.host.lifecycleOwnership.executionOwner)
        assertEquals(
            AndroidPlatformNativeRuntimeDurableLifecycle.Detached,
            proofStore.state.lifecycle,
        )
        assertTrue(store.lastCandidate?.nativeRuntimeFence != null)
    }

    private fun fixture(
        conflicts: Int = 0,
        proofEpoch: AndroidPlatformNativeRuntimeProcessEpoch = EPOCH,
    ): Fixture {
        val store = FakeStateStore(activeAuthority(), conflicts)
        val proof = FakeProofStore(detachedState(proofEpoch))
        return Fixture(
            store,
            proof,
            EPOCH,
            AndroidPlatformIdleNativeRuntimeRecovery(
                AndroidPlatformStateRepository(store),
                proof,
                EPOCH,
            ),
        )
    }

    private fun fixtureForAuthority(authority: AndroidPlatformStateAuthority): Fixture {
        val store = FakeStateStore(authority, 0)
        val proof = FakeProofStore(detachedState(EPOCH))
        return Fixture(
            store,
            proof,
            EPOCH,
            AndroidPlatformIdleNativeRuntimeRecovery(
                AndroidPlatformStateRepository(store),
                proof,
                EPOCH,
            ),
        )
    }

    private fun commandRef(
        operation: AndroidHostCommandOperation,
        nonce: String,
        created: Long = 10_000,
    ) = AndroidHostCommandRef(
        logicalID = "m1:$created:${created + 60_000}:${nonce.repeat(32)}",
        operation = operation,
        payloadFingerprint = "sha256:$HASH",
        createdUnixMs = created,
        expiresUnixMs = created + 60_000,
    )

    private fun activeAuthority(): AndroidPlatformStateAuthority = AndroidPlatformStateAuthority(
        host = AndroidHostDurableAggregate(
            version = HOST_VERSION,
            commands = emptyMap(),
            effectHistories = emptyMap(),
            lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(null, null),
            artifactLifecycle = AndroidTunnelArtifactLifecycle.restoreStable(OLD_OWNER),
            tunnelPhase = AndroidTunnelSessionPhase.Active,
            dedupeFloorUnixMs = 1,
        ),
        tunnelSession = AndroidTunnelSession(
            phase = AndroidTunnelSessionPhase.Active,
            ref = OLD_CURSOR.ref,
            revision = OLD_CURSOR.revision,
            config = CONFIG,
            configHash = HASH,
            profileID = "profile-1",
            smartRouting = true,
            clashPort = 39_100,
            updatedAt = OLD_CURSOR.updatedUnixMs,
            runtimeApply = AndroidRuntimeApplyOutcome.applied(CORE_VERSION),
            configCoreStateVersion = CORE_VERSION,
        ),
        corruptTunnelSnapshot = null,
        preferences = null,
        permissionRequests = emptyList(),
        dedupeFloorUnixMs = 1,
    )

    private fun detachedState(epoch: AndroidPlatformNativeRuntimeProcessEpoch) =
        AndroidPlatformNativeRuntimeDurableState(
            processEpoch = epoch,
            processStartedUnixMs = 10_000,
            serviceGeneration = null,
            lifecycle = AndroidPlatformNativeRuntimeDurableLifecycle.Detached,
            resourceRevision = 2,
            activeReceiptKey = null,
            observedOwner = null,
            updatedUnixMs = 10_000,
            externalWitnessID = "runtime:process-activated",
        )

    private fun AndroidPlatformStateAuthority.materialization(
        cursor: AndroidTunnelSessionCursor,
    ): AndroidPlatformTunnelSessionMaterialization {
        val session = requireNotNull(tunnelSession)
        return AndroidPlatformTunnelSessionMaterialization(
            cursor = cursor,
            descriptor = DESCRIPTOR,
            config = requireNotNull(session.config),
            profileID = requireNotNull(session.profileID),
            clashPort = requireNotNull(session.clashPort),
        )
    }

    private fun AndroidTunnelSession.cursor() =
        AndroidTunnelSessionCursor(ref, revision, updatedAt)

    private fun proof(
        claim: AndroidHostCommandEffectClaim,
        outcome: AndroidHostCommandEffectProofOutcome,
        observedUnixMs: Long,
    ) = AndroidHostCommandEffectProof(
        proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(claim, outcome),
        claim = claim,
        outcome = outcome,
        observedUnixMs = observedUnixMs,
        externalWitnessID = "native:restore-terminal",
    )

    private fun emptyScan() = AndroidPlatformOutboxProcessStartScan(
        scannedHostStateVersion = HOST_VERSION,
        readyTickets = emptyList(),
        scheduledTickets = emptyList(),
        duplicatePendingTickets = emptyList(),
        activeClaims = emptyList(),
        reconciliationRequired = emptyList(),
        scheduleFailures = emptyList(),
    )

    private data class Fixture(
        val store: FakeStateStore,
        val proof: FakeProofStore,
        val epoch: AndroidPlatformNativeRuntimeProcessEpoch,
        val recovery: AndroidPlatformIdleNativeRuntimeRecovery,
    )

    private class FakeStateStore(
        initial: AndroidPlatformStateAuthority,
        private var conflicts: Int,
        private val requireDetachedFence: Boolean = true,
    ) : AndroidPlatformStateStore {
        var authority = initial
        var commitAttempts = 0
        var onConflict: () -> Unit = {}
        var lastCandidate: AndroidPlatformStateAuthorityCommit? = null
        val committedAuthorities = mutableListOf<AndroidPlatformStateAuthority>()

        override fun load(): AndroidPlatformStateAuthority = authority
        override fun installIfAbsent(initial: AndroidPlatformStateAuthorityInstall) =
            AndroidPlatformStateInstallResult.AlreadyInstalled(authority)

        override fun commit(candidate: AndroidPlatformStateAuthorityCommit): AndroidPlatformStateCommitResult {
            commitAttempts += 1
            lastCandidate = candidate
            if (conflicts > 0) {
                conflicts -= 1
                onConflict()
                return AndroidPlatformStateCommitResult.Conflict(authority.host.version)
            }
            if (candidate.expectedHostStateVersion != authority.host.version) {
                return AndroidPlatformStateCommitResult.Conflict(authority.host.version)
            }
            if (requireDetachedFence) {
                assertTrue(candidate.nativeRuntimeDetachedFence != null)
            }
            authority = candidate.authority
            committedAuthorities += authority
            return AndroidPlatformStateCommitResult.Committed(authority.host.version)
        }

        override fun readArtifact(identity: AndroidTunnelArtifactContentIdentity): ByteArray? = null
        override fun commitPermissionResult(
            expectedHostStateVersion: AndroidHostStateVersion,
            requestCode: Int,
            expectedSessionRef: AndroidTunnelSessionRef,
            expectedRequestedUnixMs: Long,
            granted: Boolean,
        ) = AndroidPlatformPermissionResultCommitResult.Conflict(authority.host.version)
        override fun close() = Unit
    }

    private class FakeProofStore(var state: AndroidPlatformNativeRuntimeDurableState) :
        AndroidPlatformNativeRuntimeProofStore {
        var lastSealedClaim: AndroidHostCommandEffectClaim? = null
        var lastSealUnixMs: Long = 0
        var afterSeal: () -> Unit = {}
        private var sealedProof: AndroidPlatformNativeRuntimeProofSnapshot? = null

        override fun readRuntime() = state
        override fun activateProcess(
            processEpoch: AndroidPlatformNativeRuntimeProcessEpoch,
            nowUnixMs: Long,
            externalWitnessID: String,
        ) = unsupported<AndroidPlatformNativeRuntimeActivation>()
        override fun attachService(
            identity: AndroidPlatformNativeRuntimeServiceIdentity,
            expectedRevision: Long,
            nowUnixMs: Long,
            externalWitnessID: String,
        ) = unsupported<AndroidPlatformNativeRuntimeStoreWriteResult<AndroidPlatformNativeRuntimeDurableState>>()
        override fun publishForeground(
            identity: AndroidPlatformNativeRuntimeServiceIdentity,
            ready: Boolean,
            expectedRevision: Long,
            nowUnixMs: Long,
            externalWitnessID: String,
        ) = unsupported<AndroidPlatformNativeRuntimeStoreWriteResult<AndroidPlatformNativeRuntimeDurableState>>()
        override fun register(
            claim: AndroidHostCommandEffectClaim,
            receipt: AndroidPlatformNativeRuntimeReceipt,
            expectedStableRevision: Long,
        ) = unsupported<AndroidPlatformNativeRuntimeStoreWriteResult<AndroidPlatformNativeRuntimeReceiptWrite>>()
        override fun beginDispatch(
            key: AndroidPlatformNativeRuntimeReceiptKey,
            expectedEvenRevision: Long,
            nowUnixMs: Long,
            externalWitnessID: String,
        ) = unsupported<AndroidPlatformNativeRuntimeStoreWriteResult<AndroidPlatformNativeRuntimeReceiptWrite>>()
        override fun sealOwnerFreeStopNotObserved(
            claim: AndroidHostCommandEffectClaim,
            ownerFreeFence: AndroidPlatformNativeRuntimeDetachedFence,
            nowUnixMs: Long,
            externalWitnessID: String,
        ): AndroidPlatformNativeRuntimeStoreWriteResult<AndroidPlatformNativeRuntimeProofSnapshot> {
            sealedProof?.let { return AndroidPlatformNativeRuntimeStoreWriteResult.Replay(it) }
            if (
                claim.kind != AndroidHostCommandEffectKind.StopNativeTunnel ||
                !ownerFreeFence.matches(state)
            ) {
                return AndroidPlatformNativeRuntimeStoreWriteResult.Conflict(state)
            }
            val key = AndroidPlatformNativeRuntimeReceiptKey(
                effectID = claim.effectID,
                attempt = claim.attempt,
                claimFingerprint = AndroidHostCommandEffectPolicy.claimFingerprint(claim),
                kind = claim.kind,
                processEpoch =
                    AndroidPlatformNativeRuntimeProcessEpoch.fromLeaseOwner(claim.leaseOwner),
                serviceGeneration = 0,
            )
            val next = state.copy(
                resourceRevision = state.resourceRevision + 2,
                updatedUnixMs = nowUnixMs,
                externalWitnessID = externalWitnessID,
            )
            val receipt = AndroidPlatformNativeRuntimeReceipt(
                key = key,
                phase = AndroidPlatformNativeRuntimeReceiptPhase.NotObserved,
                origin = AndroidPlatformNativeRuntimeReceiptOrigin.SealedBeforeDispatch,
                resourceRevision = next.resourceRevision,
                recordedUnixMs = nowUnixMs,
                externalWitnessID = externalWitnessID,
            )
            val fence = AndroidPlatformNativeRuntimeCommitFence(
                receiptKey = key,
                receiptPhase = receipt.phase,
                receiptRecordedUnixMs = receipt.recordedUnixMs,
                processEpoch = next.processEpoch,
                serviceGeneration = next.serviceGeneration,
                runtimeLifecycle = next.lifecycle,
                resourceRevision = next.resourceRevision,
                runtimeUpdatedUnixMs = next.updatedUnixMs,
                externalWitnessID = receipt.externalWitnessID,
            )
            state = next
            lastSealedClaim = claim
            lastSealUnixMs = nowUnixMs
            afterSeal()
            return AndroidPlatformNativeRuntimeStoreWriteResult.Applied(
                AndroidPlatformNativeRuntimeProofSnapshot(next, receipt, fence)
                    .also { sealedProof = it },
            )
        }
        override fun completeDispatch(
            key: AndroidPlatformNativeRuntimeReceiptKey,
            expectedOddRevision: Long,
            terminalReceipt: AndroidPlatformNativeRuntimeReceipt,
        ) = unsupported<AndroidPlatformNativeRuntimeStoreWriteResult<AndroidPlatformNativeRuntimeReceiptWrite>>()
        override fun retireService(
            identity: AndroidPlatformNativeRuntimeServiceIdentity,
            expectedRevision: Long,
            nowUnixMs: Long,
            externalWitnessID: String,
            detail: String,
        ) = unsupported<AndroidPlatformNativeRuntimeStoreWriteResult<AndroidPlatformNativeRuntimeDurableState>>()
        override fun readReceipt(key: AndroidPlatformNativeRuntimeReceiptKey) =
            unsupported<AndroidPlatformNativeRuntimeReceipt?>()
        override fun readProof(key: AndroidPlatformNativeRuntimeReceiptKey) =
            unsupported<AndroidPlatformNativeRuntimeProofSnapshot?>()
        override fun readProof(claim: AndroidHostCommandEffectClaim) =
            unsupported<AndroidPlatformNativeRuntimeProofSnapshot?>()
        override fun pruneTerminalReceipts(updatedBeforeUnixMs: Long) = unsupported<Int>()

        private fun <Value> unsupported(): Value = throw UnsupportedOperationException()
    }

    private companion object {
        const val CONFIG = "{}"
        const val HASH = "44136fa355b3678a1146ad16f7e8649e94fb4fc21fe77e8310c060f61caaff8a"
        val EPOCH = AndroidPlatformNativeRuntimeProcessEpoch("pe1:${"a".repeat(64)}")
        val HOST_VERSION = AndroidHostStateVersion("h1:${"1".repeat(32)}", 1)
        val CORE_VERSION = AndroidCoreStateVersion("s1:${"2".repeat(32)}", 7)
        val OLD_CURSOR = AndroidTunnelSessionCursor(
            AndroidTunnelSessionRef("3".repeat(64), 4),
            revision = 9,
            updatedUnixMs = 9_000,
        )
        val DESCRIPTOR = AndroidTunnelArtifactDescriptor(
            AndroidTunnelArtifactContentIdentity(HASH, CONFIG.toByteArray().size.toLong()),
            AndroidTunnelArtifactProvenance(CORE_VERSION, smartRouting = true),
        )
        val OLD_OWNER = AndroidTunnelArtifactOwner(OLD_CURSOR, DESCRIPTOR)
    }
}
