package app.netpilot.android

import java.nio.charset.StandardCharsets
import java.security.MessageDigest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Test

class AndroidPlatformNativeServiceAdmissionTest {
    @Test
    fun `admission rereads Repository and restores the one exact active native claim`() {
        val scenario = startScenario()
        val store = FakeStore(scenario.claimedAuthority)
        val ticket = AndroidPlatformNativeServiceDispatchTicketPolicy.issue(scenario.claim)

        val capability = admission(store, NOW + 2).admit(ticket)

        assertEquals(scenario.claim, capability.claim)
        assertEquals(scenario.claimedAuthority.host.version, capability.admittedHostStateVersion)
        assertEquals(1, store.loads)
    }

    @Test
    fun `all native effect kinds require and preserve the exact lifecycle execution owner`() {
        val start = startScenario()
        val scenarios = listOf(
            NativeScenario(start.claimedAuthority, start.claim),
            claimedReload(),
            claimedStop(AndroidHostCommandEffectKind.StopNativeTunnel),
            claimedStop(AndroidHostCommandEffectKind.CleanupSupersededTunnel),
            claimedRollback(),
        )

        assertEquals(
            setOf(
                AndroidHostCommandEffectKind.StartNativeTunnel,
                AndroidHostCommandEffectKind.ReloadNativeTunnel,
                AndroidHostCommandEffectKind.RollbackNativeTunnel,
                AndroidHostCommandEffectKind.StopNativeTunnel,
                AndroidHostCommandEffectKind.CleanupSupersededTunnel,
            ),
            scenarios.mapTo(mutableSetOf()) { it.claim.kind },
        )
        scenarios.forEach { scenario ->
            val capability = admission(FakeStore(scenario.authority), NOW + 30).admit(
                AndroidPlatformNativeServiceDispatchTicketPolicy.issue(scenario.claim),
            )
            val owner = scenario.authority.host.lifecycleOwnership.executionOwner
            assertEquals(scenario.claim, capability.claim)
            assertEquals(scenario.claim.commandRef, owner?.command?.ref)
            assertEquals(
                scenario.claim.effectID,
                owner?.effects?.single { it.effectID == scenario.claim.effectID }?.effectID,
            )
        }
    }

    @Test
    fun `stale attempt expired lease and tampered token fail closed`() {
        val scenario = startScenario()
        val currentTicket = AndroidPlatformNativeServiceDispatchTicketPolicy.issue(scenario.claim)

        assertThrows(AndroidPlatformNativeServiceDispatchException::class.java) {
            admission(FakeStore(scenario.claimedAuthority), scenario.claim.leaseUntilUnixMs)
                .admit(currentTicket)
        }
        val reclaimed = reclaimedStart(scenario)
        assertThrows(AndroidPlatformNativeServiceDispatchException::class.java) {
            admission(FakeStore(reclaimed.authority), NOW + 4).admit(currentTicket)
        }
        assertThrows(AndroidPlatformNativeServiceDispatchException::class.java) {
            admission(FakeStore(scenario.claimedAuthority), NOW + 2).admit(
                currentTicket.copy(claimDispatchToken = "sha256:${"f".repeat(64)}"),
            )
        }
        assertThrows(AndroidPlatformNativeServiceDispatchException::class.java) {
            admission(FakeStore(scenario.claimedAuthority), NOW + 2).admit(
                currentTicket.copy(effectID = "e1:${"e".repeat(32)}"),
            )
        }
    }

    @Test
    fun `Ready Unknown and terminal rows never admit an old native ticket`() {
        val scenario = startScenario()
        val ticket = AndroidPlatformNativeServiceDispatchTicketPolicy.issue(scenario.claim)
        val authorities = listOf(
            scenario.readyAuthority,
            unknownAuthority(scenario),
            succeededAuthority(scenario),
        )

        authorities.forEach { authority ->
            assertThrows(AndroidPlatformNativeServiceDispatchException::class.java) {
                admission(FakeStore(authority), NOW + 2).admit(ticket)
            }
        }
    }

    @Test
    fun `claimed non-native effect is rejected before token verification`() {
        val scenario = claimedNotification()
        val forgedNativeLocator = AndroidPlatformNativeServiceDispatchTicket(
            scenario.effectID,
            "sha256:${"a".repeat(64)}",
        )

        assertThrows(AndroidPlatformNativeServiceDispatchException::class.java) {
            admission(FakeStore(scenario.authority), NOW + 2).admit(forgedNativeLocator)
        }
    }

    private fun admission(store: FakeStore, nowUnixMs: Long) =
        AndroidPlatformNativeServiceAdmission(
            AndroidPlatformStateRepository(store),
            clock = { nowUnixMs },
        )

    private fun startScenario(): StartScenario {
        val initial = AndroidPlatformStateAuthorityPolicy.fromBootstrapEnvelope(
            AndroidPlatformStateEnvelope(
                hostStateVersion = version(1),
                tunnelSession = null,
                corruptTunnelSnapshot = null,
                preferences = AndroidPlatformPreferences("zh-CN", false, 1),
                permissionRequests = emptyList(),
                hostCommands = emptyMap(),
                dedupeFloorUnixMs = 0,
            ),
        )
        val command = AndroidHostCommandRecord(
            ref = COMMAND_REF,
            canonicalPayload = "{}",
            phase = AndroidHostCommandPhase.Dispatched,
            state = AndroidHostCommandState.Running,
            createdUnixMs = COMMAND_REF.createdUnixMs,
            updatedUnixMs = NOW,
            terminalUnixMs = null,
            targetSession = DESIRED_CURSOR,
        )
        val readyEffect = AndroidHostCommandEffectPolicy.ready(
            effectID = EFFECT_ID,
            commandRef = COMMAND_REF,
            kind = AndroidHostCommandEffectKind.StartNativeTunnel,
            desiredSession = DESIRED_CURSOR,
            desiredArtifact = DESCRIPTOR,
            nowUnixMs = NOW,
        )
        val readyHistory = listOf(readyEffect)
        val applying = AndroidTunnelArtifactLifecycle.dispatchPrepared(
            AndroidTunnelArtifactLifecycle.prepareStart(
                AndroidTunnelArtifactLifecycle.empty(),
                DESCRIPTOR,
            ),
            DESIRED_CURSOR,
        )
        val readyAuthority = AndroidPlatformStateAuthority(
            host = AndroidHostDurableAggregate(
                version = version(2),
                commands = mapOf(COMMAND_REF.logicalID to command),
                effectHistories = mapOf(COMMAND_REF.logicalID to readyHistory),
                lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(
                    AndroidHostLifecycleOwner(command, readyHistory),
                    null,
                ),
                artifactLifecycle = applying,
                tunnelPhase = AndroidTunnelSessionPhase.Active,
            ),
            tunnelSession = desiredSession(AndroidRuntimeApplyOutcome.pending(CORE_VERSION)),
            corruptTunnelSnapshot = null,
            preferences = initial.preferences,
            permissionRequests = emptyList(),
            dedupeFloorUnixMs = 0,
        )
        val claimed = AndroidHostDurableAggregatePolicy.claimEffect(
            aggregate = readyAuthority.host,
            effectID = EFFECT_ID,
            leaseOwner = "native-service-worker",
            leaseUntilUnixMs = NOW + 5_000,
            nowUnixMs = NOW + 1,
        )
        return StartScenario(
            readyAuthority = readyAuthority,
            claimedAuthority = readyAuthority.copy(host = claimed.next),
            claim = requireNotNull(claimed.claim),
            command = command,
        )
    }

    private fun unknownAuthority(scenario: StartScenario): AndroidPlatformStateAuthority {
        val detail = "native Service callback was not observed"
        val proof = AndroidHostCommandEffectProof(
            proofID = "p1:${"7".repeat(32)}",
            claim = scenario.claim,
            outcome = AndroidHostCommandEffectProofOutcome.Unknown,
            observedUnixMs = scenario.claim.leaseUntilUnixMs,
            externalWitnessID = "scheduler:native-lease-expired",
            detail = detail,
        )
        val expired = AndroidHostDurableAggregatePolicy.expireEffectToUnknown(
            aggregate = scenario.claimedAuthority.host,
            effectID = EFFECT_ID,
            proof = proof,
            nowUnixMs = scenario.claim.leaseUntilUnixMs,
        )
        return scenario.claimedAuthority.copy(
            host = expired.next,
            tunnelSession = desiredSession(
                AndroidRuntimeApplyOutcome.failed(
                    targetCoreStateVersion = CORE_VERSION,
                    appliedCoreStateVersion = null,
                    error = detail,
                    recoveryRequired = true,
                ),
            ),
        )
    }

    private fun reclaimedStart(scenario: StartScenario): NativeScenario {
        val proof = AndroidHostCommandEffectProof(
            proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(
                scenario.claim,
                AndroidHostCommandEffectProofOutcome.NotApplied,
            ),
            claim = scenario.claim,
            outcome = AndroidHostCommandEffectProofOutcome.NotApplied,
            observedUnixMs = NOW + 2,
            externalWitnessID = "native:service-not-accepted",
        )
        val released = AndroidPlatformNativePreDispatchReleaseAuthorityTransitionPolicy.release(
            current = scenario.claimedAuthority,
            proof = proof,
            nowUnixMs = NOW + 2,
        ) as AndroidPlatformStateAuthorityTransition.Commit
        return claimAuthority(
            authority = released.transaction.authority,
            effectID = scenario.claim.effectID,
            owner = "native-service-worker-2",
            nowUnixMs = NOW + 3,
        )
    }

    private fun succeededAuthority(scenario: StartScenario): AndroidPlatformStateAuthority {
        val proof = AndroidHostCommandEffectProof(
            proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(
                scenario.claim,
                AndroidHostCommandEffectProofOutcome.Succeeded,
            ),
            claim = scenario.claim,
            outcome = AndroidHostCommandEffectProofOutcome.Succeeded,
            observedUnixMs = NOW + 2,
            desiredArtifact = DESCRIPTOR,
            externalWitnessID = "native:service-started",
        )
        val transition = AndroidPlatformStateAuthorityTransitionPolicy.completeNativeStartSuccess(
            current = scenario.claimedAuthority,
            nativeProof = proof,
            desired = MATERIALIZATION,
            commandFence = scenario.command,
            nowUnixMs = NOW + 2,
        ) as AndroidPlatformStateAuthorityTransition.Commit
        return transition.transaction.authority
    }

    private fun claimedNotification(): NotificationScenario {
        val initial = AndroidPlatformStateAuthorityPolicy.fromBootstrapEnvelope(
            AndroidPlatformStateEnvelope(
                hostStateVersion = version(1),
                tunnelSession = null,
                corruptTunnelSnapshot = null,
                preferences = AndroidPlatformPreferences("zh-CN", false, 1),
                permissionRequests = emptyList(),
                hostCommands = emptyMap(),
                dedupeFloorUnixMs = 0,
            ),
        )
        val ref = COMMAND_REF.copy(
            logicalID = logicalID("9"),
            operation = AndroidHostCommandOperation.UpdateUiPreferences,
        )
        val command = AndroidHostCommandRecord(
            ref = ref,
            canonicalPayload = "{}",
            phase = AndroidHostCommandPhase.Preparing,
            state = AndroidHostCommandState.Running,
            createdUnixMs = ref.createdUnixMs,
            updatedUnixMs = ref.createdUnixMs,
            terminalUnixMs = null,
        )
        val effectID = "e1:${"9".repeat(32)}"
        val reserved = AndroidHostDurableAggregatePolicy.reserveAndEnqueue(
            initial.host,
            command,
            AndroidHostDurableEffectSpec(
                effectID = effectID,
                kind = AndroidHostCommandEffectKind.PublishNotification,
            ),
            NOW,
        )
        val claimed = AndroidHostDurableAggregatePolicy.claimEffect(
            reserved.next,
            effectID,
            "notification-worker",
            NOW + 5_000,
            NOW + 1,
        )
        return NotificationScenario(initial.copy(host = claimed.next), effectID)
    }

    private fun claimedReload(): NativeScenario {
        val ref = commandRef(AndroidHostCommandOperation.ApplyTunnelPreferences, "4")
        val command = runningCommand(ref, APPLIED_CURSOR)
        val effect = AndroidHostCommandEffectPolicy.ready(
            effectID = "e1:${"4".repeat(32)}",
            commandRef = ref,
            kind = AndroidHostCommandEffectKind.ReloadNativeTunnel,
            targetSession = APPLIED_CURSOR,
            desiredSession = RELOAD_DESIRED_CURSOR,
            desiredArtifact = RELOAD_DESIRED_DESCRIPTOR,
            appliedArtifact = APPLIED_DESCRIPTOR,
            nowUnixMs = NOW + 5,
        )
        val history = listOf(effect)
        val lifecycle = AndroidTunnelArtifactLifecycle.dispatchPrepared(
            AndroidTunnelArtifactLifecycle.prepareReload(
                AndroidTunnelArtifactLifecycle.restoreStable(APPLIED_OWNER),
                RELOAD_DESIRED_DESCRIPTOR,
            ),
            RELOAD_DESIRED_CURSOR,
        )
        val authority = authority(
            command = command,
            history = history,
            lifecycle = lifecycle,
            tunnelSession = materializedSession(
                RELOAD_DESIRED_MATERIALIZATION,
                AndroidRuntimeApplyOutcome.pending(CORE_RELOAD_VERSION, CORE_VERSION),
            ),
            preferences = AndroidPlatformPreferences("zh-CN", true, 4),
        )
        return claimAuthority(authority, effect.effectID, "native-reload-service", NOW + 10)
    }

    private fun claimedStop(kind: AndroidHostCommandEffectKind): NativeScenario {
        require(kind in setOf(
            AndroidHostCommandEffectKind.StopNativeTunnel,
            AndroidHostCommandEffectKind.CleanupSupersededTunnel,
        ))
        val nonce = if (kind == AndroidHostCommandEffectKind.StopNativeTunnel) "5" else "6"
        val ref = commandRef(AndroidHostCommandOperation.StopTunnel, nonce)
        val command = runningCommand(ref, APPLIED_CURSOR)
        val effect = AndroidHostCommandEffectPolicy.ready(
            effectID = "e1:${nonce.repeat(32)}",
            commandRef = ref,
            kind = kind,
            targetSession = APPLIED_CURSOR,
            desiredSession = STOPPED_CURSOR.takeIf {
                kind == AndroidHostCommandEffectKind.StopNativeTunnel
            },
            appliedArtifact = APPLIED_DESCRIPTOR,
            cleanupTarget = APPLIED_CURSOR,
            nowUnixMs = NOW + 5,
        )
        val history = listOf(effect)
        val lifecycle = AndroidTunnelArtifactLifecycle.beginStop(
            AndroidTunnelArtifactLifecycle.restoreStable(APPLIED_OWNER),
            STOPPED_CURSOR,
        )
        val authority = authority(
            command = command,
            history = history,
            lifecycle = lifecycle,
            tunnelSession = stoppedSession(),
            preferences = AndroidPlatformPreferences("zh-CN", false, 3),
        )
        return claimAuthority(authority, effect.effectID, "native-stop-service-$nonce", NOW + 10)
    }

    private fun claimedRollback(): NativeScenario {
        val reload = claimedReload()
        val command = reload.authority.host.commands.getValue(reload.claim.commandRef.logicalID)
        val proof = AndroidHostCommandEffectProof(
            proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(
                reload.claim,
                AndroidHostCommandEffectProofOutcome.FailedTerminal,
            ),
            claim = reload.claim,
            outcome = AndroidHostCommandEffectProofOutcome.FailedTerminal,
            observedUnixMs = NOW + 20,
            nativeOwnerObservation =
                AndroidHostCommandNativeOwnerObservation.PreviousOwnerRetained,
            externalWitnessID = "native:reload-owner-retained",
            detail = "native Reload rejected desired owner",
        )
        val rollbackID = AndroidPlatformHostCommandIdentityPolicy.effectID(
            reload.claim.commandRef,
            reload.claim.ordinal + 1,
        )
        val failed = AndroidPlatformReloadAuthorityTransitionPolicy.failNativeReloadAndEnqueueRollback(
            current = reload.authority,
            nativeProof = proof,
            applied = APPLIED_MATERIALIZATION,
            desired = RELOAD_DESIRED_MATERIALIZATION,
            commandFence = command,
            rollbackEffectID = rollbackID,
            nowUnixMs = NOW + 20,
        ) as AndroidPlatformStateAuthorityTransition.Commit
        return claimAuthority(
            failed.transaction.authority,
            rollbackID,
            "native-rollback-service",
            NOW + 21,
        )
    }

    private fun claimAuthority(
        authority: AndroidPlatformStateAuthority,
        effectID: String,
        owner: String,
        nowUnixMs: Long,
    ): NativeScenario {
        val claimed = AndroidHostDurableAggregatePolicy.claimEffect(
            aggregate = authority.host,
            effectID = effectID,
            leaseOwner = owner,
            leaseUntilUnixMs = NOW + 5_000,
            nowUnixMs = nowUnixMs,
        )
        return NativeScenario(
            authority = authority.copy(host = claimed.next),
            claim = requireNotNull(claimed.claim),
        )
    }

    private fun authority(
        command: AndroidHostCommandRecord,
        history: List<AndroidHostCommandEffect>,
        lifecycle: AndroidTunnelArtifactLifecycleState,
        tunnelSession: AndroidTunnelSession,
        preferences: AndroidPlatformPreferences,
    ): AndroidPlatformStateAuthority = AndroidPlatformStateAuthority(
        host = AndroidHostDurableAggregate(
            version = version(1),
            commands = mapOf(command.ref.logicalID to command),
            effectHistories = mapOf(command.ref.logicalID to history),
            lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(
                AndroidHostLifecycleOwner(command, history),
                null,
            ),
            artifactLifecycle = lifecycle,
            tunnelPhase = tunnelSession.phase,
        ),
        tunnelSession = tunnelSession,
        corruptTunnelSnapshot = null,
        preferences = preferences,
        permissionRequests = emptyList(),
        dedupeFloorUnixMs = 0,
    )

    private fun runningCommand(
        ref: AndroidHostCommandRef,
        target: AndroidTunnelSessionCursor,
    ) = AndroidHostCommandRecord(
        ref = ref,
        canonicalPayload = "{}",
        phase = AndroidHostCommandPhase.Dispatched,
        state = AndroidHostCommandState.Running,
        createdUnixMs = ref.createdUnixMs,
        updatedUnixMs = NOW + 5,
        terminalUnixMs = null,
        targetSession = target,
    )

    private fun materializedSession(
        materialization: AndroidPlatformTunnelSessionMaterialization,
        runtime: AndroidRuntimeApplyOutcome,
    ) = AndroidTunnelSession(
        phase = AndroidTunnelSessionPhase.Active,
        ref = materialization.cursor.ref,
        revision = materialization.cursor.revision,
        config = materialization.config,
        configHash = materialization.descriptor.sha256,
        profileID = materialization.profileID,
        smartRouting = materialization.descriptor.smartRouting,
        clashPort = materialization.clashPort,
        updatedAt = materialization.cursor.updatedUnixMs,
        runtimeApply = runtime,
        configCoreStateVersion = materialization.descriptor.sourceStateVersion,
    )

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
        runtimeApply = AndroidRuntimeApplyOutcome.notRequired(CORE_VERSION),
        configCoreStateVersion = null,
    )

    private fun commandRef(
        operation: AndroidHostCommandOperation,
        nonce: String,
    ) = AndroidHostCommandRef(
        logicalID = logicalID(nonce),
        operation = operation,
        payloadFingerprint = "sha256:${sha256("{}".toByteArray())}",
        createdUnixMs = NOW - 1_000,
        expiresUnixMs = NOW + 60_000,
    )

    private fun desiredSession(runtime: AndroidRuntimeApplyOutcome) = AndroidTunnelSession(
        phase = AndroidTunnelSessionPhase.Active,
        ref = DESIRED_CURSOR.ref,
        revision = DESIRED_CURSOR.revision,
        config = CONFIG,
        configHash = DESCRIPTOR.sha256,
        profileID = PROFILE_ID,
        smartRouting = DESCRIPTOR.smartRouting,
        clashPort = CLASH_PORT,
        updatedAt = DESIRED_CURSOR.updatedUnixMs,
        runtimeApply = runtime,
        configCoreStateVersion = CORE_VERSION,
    )

    private class FakeStore(initial: AndroidPlatformStateAuthority) : AndroidPlatformStateStore {
        var current = initial
        var loads = 0

        override fun load(): AndroidPlatformStateAuthority {
            loads += 1
            return current
        }

        override fun installIfAbsent(
            initial: AndroidPlatformStateAuthorityInstall,
        ): AndroidPlatformStateInstallResult = AndroidPlatformStateInstallResult.AlreadyInstalled(current)

        override fun commit(
            candidate: AndroidPlatformStateAuthorityCommit,
        ): AndroidPlatformStateCommitResult = AndroidPlatformStateCommitResult.Conflict(current.host.version)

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

    private data class StartScenario(
        val readyAuthority: AndroidPlatformStateAuthority,
        val claimedAuthority: AndroidPlatformStateAuthority,
        val claim: AndroidHostCommandEffectClaim,
        val command: AndroidHostCommandRecord,
    )

    private data class NotificationScenario(
        val authority: AndroidPlatformStateAuthority,
        val effectID: String,
    )

    private data class NativeScenario(
        val authority: AndroidPlatformStateAuthority,
        val claim: AndroidHostCommandEffectClaim,
    )

    private companion object {
        const val NOW = 10_000_000L
        const val HOST_LINEAGE = "h1:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
        const val CORE_LINEAGE = "s1:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
        const val EFFECT_ID = "e1:11111111111111111111111111111111"
        const val PROFILE_ID = "service-admission-profile"
        const val CLASH_PORT = 7890
        const val CONFIG = "{\"mode\":\"rule\",\"service\":true}"
        const val APPLIED_CONFIG = "{\"mode\":\"rule\",\"revision\":1}"
        const val RELOAD_DESIRED_CONFIG = "{\"mode\":\"rule\",\"revision\":2}"
        val CORE_VERSION = AndroidCoreStateVersion(CORE_LINEAGE, 1)
        val CORE_RELOAD_VERSION = AndroidCoreStateVersion(CORE_LINEAGE, 2)
        val COMMAND_REF = AndroidHostCommandRef(
            logicalID = logicalID("1"),
            operation = AndroidHostCommandOperation.StartTunnel,
            payloadFingerprint = "sha256:${sha256("{}".toByteArray())}",
            createdUnixMs = NOW - 1_000,
            expiresUnixMs = NOW + 60_000,
        )
        val DESIRED_CURSOR = AndroidTunnelSessionCursor(
            AndroidTunnelSessionRef("2".repeat(64), 1),
            1,
            NOW,
        )
        val DESCRIPTOR = descriptor(CONFIG)
        val MATERIALIZATION = AndroidPlatformTunnelSessionMaterialization(
            DESIRED_CURSOR,
            DESCRIPTOR,
            CONFIG,
            PROFILE_ID,
            CLASH_PORT,
        )
        val APPLIED_CURSOR = AndroidTunnelSessionCursor(
            AndroidTunnelSessionRef("4".repeat(64), 3),
            1,
            NOW - 100,
        )
        val RELOAD_DESIRED_CURSOR = AndroidTunnelSessionCursor(
            APPLIED_CURSOR.ref,
            2,
            NOW + 1,
        )
        val STOPPED_CURSOR = AndroidTunnelSessionCursor(
            AndroidTunnelSessionRef("8".repeat(64), 4),
            1,
            NOW + 2,
        )
        val APPLIED_DESCRIPTOR = descriptor(APPLIED_CONFIG, CORE_VERSION, false)
        val RELOAD_DESIRED_DESCRIPTOR = descriptor(
            RELOAD_DESIRED_CONFIG,
            CORE_RELOAD_VERSION,
            true,
        )
        val APPLIED_OWNER = AndroidTunnelArtifactOwner(APPLIED_CURSOR, APPLIED_DESCRIPTOR)
        val APPLIED_MATERIALIZATION = AndroidPlatformTunnelSessionMaterialization(
            APPLIED_CURSOR,
            APPLIED_DESCRIPTOR,
            APPLIED_CONFIG,
            PROFILE_ID,
            CLASH_PORT,
        )
        val RELOAD_DESIRED_MATERIALIZATION = AndroidPlatformTunnelSessionMaterialization(
            RELOAD_DESIRED_CURSOR,
            RELOAD_DESIRED_DESCRIPTOR,
            RELOAD_DESIRED_CONFIG,
            PROFILE_ID,
            CLASH_PORT,
        )

        fun version(generation: Long) = AndroidHostStateVersion(HOST_LINEAGE, generation)

        fun logicalID(nonce: String) =
            "m1:${NOW - 1_000}:${NOW + 60_000}:${nonce.repeat(32)}"

        fun descriptor(
            config: String,
            source: AndroidCoreStateVersion = CORE_VERSION,
            smartRouting: Boolean = false,
        ): AndroidTunnelArtifactDescriptor {
            val bytes = config.toByteArray(StandardCharsets.UTF_8)
            return AndroidTunnelArtifactDescriptor(
                AndroidTunnelArtifactContentIdentity(sha256(bytes), bytes.size.toLong()),
                AndroidTunnelArtifactProvenance(source, smartRouting),
            )
        }

        fun sha256(bytes: ByteArray): String = MessageDigest.getInstance("SHA-256")
            .digest(bytes)
            .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) }
    }
}
