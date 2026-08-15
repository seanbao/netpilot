package app.netpilot.android

import java.nio.charset.StandardCharsets
import java.security.MessageDigest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidPlatformAuthorityOnlyOutboxObservationPortsTest {
    @Test
    fun `both preparation observers are locked to Authority-commit-only NotApplied`() {
        val ports = safePorts()
        val start = claimedStartPreparation()
        val reload = claimedReloadPreparation()

        val startObservation = ports.prepareStartArtifact.observe(
            start.request(AndroidPlatformOutboxObservationReason.ExpiredClaim, NOW + 10),
        )
        val reloadObservation = ports.prepareTunnelPreferencesArtifact.observe(
            reload.request(AndroidPlatformOutboxObservationReason.ExpiredClaim, NOW + 10),
        )

        assertTrue(startObservation is AndroidPlatformOutboxAuthoritativeObservation.NotApplied)
        assertTrue(reloadObservation is AndroidPlatformOutboxAuthoritativeObservation.NotApplied)
        assertTrue(startObservation.externalWitnessID.contains(start.effectID))
        assertTrue(reloadObservation.externalWitnessID.contains(reload.effectID))
    }

    @Test
    fun `expired preparation crosses Unknown then exact NotApplied returns it Ready`() {
        val scenario = claimedStartPreparation()
        val store = FakeStore(scenario.authority)
        val scheduled = mutableListOf<AndroidPlatformStatePostCommitWorkTicket>()

        val report = reconciler(store, scheduled).reconcileOnce(NOW + 10)

        assertEquals(
            listOf(
                AndroidPlatformOutboxReconciliationDisposition.ExpiredToUnknown,
                AndroidPlatformOutboxReconciliationDisposition.ResolvedReady,
            ),
            report.events.map(AndroidPlatformOutboxReconciliationEvent::disposition),
        )
        assertEquals(2, store.commits.size)
        assertEquals(
            AndroidHostCommandEffectState.Unknown,
            store.commits.first().authority.effect(scenario.effectID).state,
        )
        val ready = store.current.effect(scenario.effectID)
        assertEquals(AndroidHostCommandEffectState.Ready, ready.state)
        assertEquals(AndroidHostCommandEffectProofOutcome.NotApplied, ready.lastProof?.outcome)
        assertEquals(1, scheduled.size)
        assertEquals(scenario.effectID, scheduled.single().effectID)
        assertEquals(store.current.hostStateVersion, scheduled.single().committedHostStateVersion)
    }

    @Test
    fun `durable permission grant crosses Unknown and creates exact native successor`() {
        val scenario = claimedPermission(granted = true)
        val store = FakeStore(scenario.authority)
        val scheduled = mutableListOf<AndroidPlatformStatePostCommitWorkTicket>()

        val report = reconciler(store, scheduled).reconcileOnce(NOW + 10)

        assertEquals(
            listOf(
                AndroidPlatformOutboxReconciliationDisposition.ExpiredToUnknown,
                AndroidPlatformOutboxReconciliationDisposition.ResolvedSucceeded,
            ),
            report.events.map(AndroidPlatformOutboxReconciliationEvent::disposition),
        )
        assertEquals(2, store.commits.size)
        assertEquals(
            AndroidHostCommandEffectState.Unknown,
            store.commits.first().authority.effect(scenario.effectID).state,
        )
        val permission = store.current.effect(scenario.effectID)
        assertEquals(AndroidHostCommandEffectState.Succeeded, permission.state)
        assertEquals(true, permission.lastProof?.permissionGranted)
        val successor = store.current.host.effectHistories.values.flatten().single {
            it.ordinal == permission.ordinal + 1
        }
        assertEquals(AndroidHostCommandEffectKind.StartNativeTunnel, successor.kind)
        assertEquals(AndroidHostCommandEffectState.Ready, successor.state)
        assertEquals(permission.desiredSession, successor.desiredSession)
        assertEquals(permission.desiredArtifact, successor.desiredArtifact)
        assertTrue(store.current.permissionRequests.isEmpty())
        assertEquals(AndroidTunnelSessionPhase.Active, store.current.tunnelSession?.phase)
        assertEquals(successor.effectID, scheduled.single().effectID)
    }

    @Test
    fun `durable permission denial crosses Unknown and terminates Start without successor`() {
        val scenario = claimedPermission(granted = false)
        val store = FakeStore(scenario.authority)
        val scheduled = mutableListOf<AndroidPlatformStatePostCommitWorkTicket>()

        val report = reconciler(store, scheduled).reconcileOnce(NOW + 10)

        assertEquals(
            listOf(
                AndroidPlatformOutboxReconciliationDisposition.ExpiredToUnknown,
                AndroidPlatformOutboxReconciliationDisposition.ResolvedSucceeded,
            ),
            report.events.map(AndroidPlatformOutboxReconciliationEvent::disposition),
        )
        val permission = store.current.effect(scenario.effectID)
        assertEquals(AndroidHostCommandEffectState.Succeeded, permission.state)
        assertEquals(false, permission.lastProof?.permissionGranted)
        assertEquals(2, store.current.host.effectHistories.values.flatten().size)
        val command = store.current.host.commands.values.single()
        assertTrue(command.state.terminal)
        assertEquals(AndroidHostCommandErrorCode.PermissionDenied, command.error?.code)
        assertEquals(AndroidTunnelSessionPhase.Stopped, store.current.tunnelSession?.phase)
        assertTrue(store.current.permissionRequests.isEmpty())
        assertTrue(scheduled.isEmpty())
    }

    @Test
    fun `missing callback result remains Unknown without permission inference`() {
        val scenario = claimedPermission(granted = null)
        val store = FakeStore(scenario.authority)

        val report = reconciler(store).reconcileOnce(NOW + 10)

        assertEquals(
            listOf(
                AndroidPlatformOutboxReconciliationDisposition.ExpiredToUnknown,
                AndroidPlatformOutboxReconciliationDisposition.StillUnknown,
            ),
            report.events.map(AndroidPlatformOutboxReconciliationEvent::disposition),
        )
        assertEquals(1, store.commits.size)
        val unknown = store.current.effect(scenario.effectID)
        assertEquals(AndroidHostCommandEffectState.Unknown, unknown.state)
        assertNull(unknown.lastProof?.permissionGranted)
        assertEquals(null, store.current.permissionRequests.single().resultGranted)
    }

    @Test
    fun `contradictory registration timestamp or request code is rejected`() {
        val exact = claimedPermission(granted = true)
        val registration = exact.authority.permissionRequests.single()
        val badAuthorities = listOf(
            exact.authority.copy(
                permissionRequests = listOf(registration.copy(requestedAt = registration.requestedAt + 1)),
            ),
            exact.authority.copy(
                permissionRequests = listOf(
                    registration.copy(
                        requestCode = if (
                            registration.requestCode == AndroidHostVpnPermissionPolicy.LAST_REQUEST_CODE
                        ) {
                            registration.requestCode - 1
                        } else {
                            registration.requestCode + 1
                        },
                    ),
                ),
            ),
        )

        badAuthorities.forEach { authority ->
            val store = FakeStore(authority)
            val report = reconciler(store).reconcileOnce(NOW + 10)

            assertEquals(
                listOf(AndroidPlatformOutboxReconciliationDisposition.ObservationRejected),
                report.events.map(AndroidPlatformOutboxReconciliationEvent::disposition),
            )
            assertTrue(store.commits.isEmpty())
            assertEquals(AndroidHostCommandEffectState.Claimed, store.current.effect(exact.effectID).state)
        }
    }

    private fun safePorts() = AndroidPlatformOutboxAuthoritativeObservationPorts.failClosed()
        .withAuthorityOnlyPreparationAndPermissionObservers()

    private fun reconciler(
        store: FakeStore,
        scheduled: MutableList<AndroidPlatformStatePostCommitWorkTicket> = mutableListOf(),
    ) = AndroidPlatformDurableOutboxReconciler(
        repository = AndroidPlatformStateRepository(store),
        observer = AndroidPlatformNineKindOutboxAuthoritativeObserver(safePorts()),
        resolver = AndroidPlatformPolicyOutboxAuthoritativeResolver(
            AndroidPlatformStateRepository(store),
        ),
        postCommitScheduler = AndroidPlatformOutboxReconciliationPostCommitScheduler { ticket ->
            scheduled += ticket
        },
    )

    private fun claimedStartPreparation(): ClaimedScenario {
        val command = startCommand()
        val effectID = AndroidPlatformHostCommandIdentityPolicy.effectID(command.ref, 1)
        val reserved = AndroidPlatformStateAuthorityTransitionPolicy.reserveStart(
            current = emptyAuthority(),
            command = command,
            prepareEffectID = effectID,
            nowUnixMs = NOW,
        ).committedAuthority()
        return claim(reserved, effectID, "start-preparation")
    }

    private fun claimedReloadPreparation(): ClaimedScenario {
        val current = activeAuthority()
        val payload = "{}"
        val ref = AndroidHostCommandRef(
            logicalID = "m1:${NOW - 1_000}:${NOW + 60_000}:${"2".repeat(32)}",
            operation = AndroidHostCommandOperation.ApplyTunnelPreferences,
            payloadFingerprint = "sha256:${sha256(payload.toByteArray(StandardCharsets.UTF_8))}",
            createdUnixMs = NOW - 1_000,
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
            targetSession = ACTIVE_CURSOR,
        )
        val effectID = AndroidPlatformHostCommandIdentityPolicy.effectID(command.ref, 1)
        val reserved = AndroidPlatformReloadAuthorityTransitionPolicy.reserveReload(
            current = current,
            command = command,
            expectedHostStateVersion = current.hostStateVersion,
            expectedPreferencesGeneration = requireNotNull(current.preferences).generation,
            newSmartRouting = true,
            applied = activeMaterialization(),
            prepareEffectID = effectID,
            nowUnixMs = NOW,
        ).committedAuthority()
        return claim(reserved, effectID, "reload-preparation")
    }

    private fun claimedPermission(granted: Boolean?): ClaimedScenario {
        val command = startCommand()
        val prepareID = AndroidPlatformHostCommandIdentityPolicy.effectID(command.ref, 1)
        val reserved = AndroidPlatformStateAuthorityTransitionPolicy.reserveStart(
            current = emptyAuthority(),
            command = command,
            prepareEffectID = prepareID,
            nowUnixMs = NOW,
        ).committedAuthority()
        val preparation = claim(
            reserved,
            prepareID,
            owner = "start-preparation",
            leaseUntilUnixMs = NOW + 30_000,
        )
        val desired = startMaterialization(command.ref)
        val permissionID = AndroidPlatformHostCommandIdentityPolicy.effectID(command.ref, 2)
        val prepareProof = AndroidHostCommandEffectProof(
            proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(
                preparation.claim,
                AndroidHostCommandEffectProofOutcome.Succeeded,
            ),
            claim = preparation.claim,
            outcome = AndroidHostCommandEffectProofOutcome.Succeeded,
            observedUnixMs = NOW + 2,
            desiredArtifact = desired.descriptor,
            externalWitnessID = "core:start-artifact",
        )
        val pending = AndroidPlatformStateAuthorityTransitionPolicy.continuePreparedStart(
            current = preparation.authority,
            prepareProof = prepareProof,
            desired = desired,
            permissionRoute = AndroidPlatformStartPermissionRoute.Request(
                successorEffectID = permissionID,
                registration = AndroidVpnPermissionRequestRegistration(
                    requestCode = AndroidPlatformHostCommandIdentityPolicy.permissionRequestCode(
                        command.ref,
                    ),
                    ref = desired.cursor.ref,
                    resultGranted = null,
                    requestedAt = NOW + 3,
                ),
            ),
            nowUnixMs = NOW + 3,
        ).committedAuthority()
        val permission = claim(
            pending,
            permissionID,
            owner = "vpn-permission",
            nowUnixMs = NOW + 4,
        )
        val captured = if (granted == null) {
            permission.authority
        } else {
            permission.authority.copy(
                host = permission.authority.host.copy(
                    version = nextVersion(permission.authority.hostStateVersion),
                ),
                permissionRequests = listOf(
                    permission.authority.permissionRequests.single().copy(resultGranted = granted),
                ),
            )
        }
        return permission.copy(authority = captured)
    }

    private fun claim(
        authority: AndroidPlatformStateAuthority,
        effectID: String,
        owner: String,
        leaseUntilUnixMs: Long = NOW + 5,
        nowUnixMs: Long = NOW + 1,
    ): ClaimedScenario {
        val candidate = AndroidHostDurableAggregatePolicy.claimEffect(
            aggregate = authority.host,
            effectID = effectID,
            leaseOwner = owner,
            leaseUntilUnixMs = leaseUntilUnixMs,
            nowUnixMs = nowUnixMs,
        )
        return ClaimedScenario(
            authority = authority.copy(host = candidate.next),
            claim = requireNotNull(candidate.claim),
            effectID = effectID,
        )
    }

    private fun emptyAuthority() = AndroidPlatformStateAuthorityPolicy.fromBootstrapEnvelope(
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

    private fun activeAuthority(): AndroidPlatformStateAuthority {
        val applied = activeMaterialization()
        return AndroidPlatformStateAuthority(
            host = AndroidHostDurableAggregate(
                version = version(1),
                commands = emptyMap(),
                effectHistories = emptyMap(),
                lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(null, null),
                artifactLifecycle = AndroidTunnelArtifactLifecycle.restoreStable(
                    AndroidTunnelArtifactOwner(ACTIVE_CURSOR, applied.descriptor),
                ),
                tunnelPhase = AndroidTunnelSessionPhase.Active,
            ),
            tunnelSession = AndroidTunnelSession(
                phase = AndroidTunnelSessionPhase.Active,
                ref = ACTIVE_CURSOR.ref,
                revision = ACTIVE_CURSOR.revision,
                config = ACTIVE_CONFIG,
                configHash = applied.descriptor.sha256,
                profileID = PROFILE_ID,
                smartRouting = false,
                clashPort = CLASH_PORT,
                updatedAt = ACTIVE_CURSOR.updatedUnixMs,
                runtimeApply = AndroidRuntimeApplyOutcome.applied(CORE_VERSION),
                configCoreStateVersion = CORE_VERSION,
            ),
            corruptTunnelSnapshot = null,
            preferences = AndroidPlatformPreferences("zh-CN", false, 3),
            permissionRequests = emptyList(),
            dedupeFloorUnixMs = 0,
        )
    }

    private fun activeMaterialization() = AndroidPlatformTunnelSessionMaterialization(
        cursor = ACTIVE_CURSOR,
        descriptor = descriptor(ACTIVE_CONFIG, smartRouting = false),
        config = ACTIVE_CONFIG,
        profileID = PROFILE_ID,
        clashPort = CLASH_PORT,
    )

    private fun startMaterialization(command: AndroidHostCommandRef) =
        AndroidPlatformTunnelSessionMaterialization(
            cursor = AndroidPlatformHostCommandIdentityPolicy.startDesiredCursor(
                command = command,
                current = null,
                nowUnixMs = NOW + 1,
            ),
            descriptor = descriptor(START_CONFIG, smartRouting = false),
            config = START_CONFIG,
            profileID = PROFILE_ID,
            clashPort = CLASH_PORT,
        )

    private fun descriptor(
        config: String,
        smartRouting: Boolean,
    ): AndroidTunnelArtifactDescriptor {
        val bytes = config.toByteArray(StandardCharsets.UTF_8)
        return AndroidTunnelArtifactDescriptor(
            content = AndroidTunnelArtifactContentIdentity(sha256(bytes), bytes.size.toLong()),
            provenance = AndroidTunnelArtifactProvenance(CORE_VERSION, smartRouting),
        )
    }

    private fun startCommand(): AndroidHostCommandRecord {
        val payload = "{}"
        val ref = AndroidHostCommandRef(
            logicalID = "m1:${NOW - 1_000}:${NOW + 60_000}:${"1".repeat(32)}",
            operation = AndroidHostCommandOperation.StartTunnel,
            payloadFingerprint = "sha256:${sha256(payload.toByteArray(StandardCharsets.UTF_8))}",
            createdUnixMs = NOW - 1_000,
            expiresUnixMs = NOW + 60_000,
        )
        return AndroidHostCommandRecord(
            ref = ref,
            canonicalPayload = payload,
            phase = AndroidHostCommandPhase.Preparing,
            state = AndroidHostCommandState.Running,
            createdUnixMs = ref.createdUnixMs,
            updatedUnixMs = ref.createdUnixMs,
            terminalUnixMs = null,
            targetSession = null,
        )
    }

    private fun AndroidPlatformStateAuthorityTransition.committedAuthority() =
        (this as AndroidPlatformStateAuthorityTransition.Commit).transaction.authority

    private fun ClaimedScenario.request(
        reason: AndroidPlatformOutboxObservationReason,
        nowUnixMs: Long,
    ) = AndroidPlatformOutboxObservationRequest(
        authority = authority,
        effect = authority.effect(effectID),
        reason = reason,
        nowUnixMs = nowUnixMs,
    )

    private fun AndroidPlatformStateAuthority.effect(effectID: String) =
        host.effectHistories.values.flatten().single { it.effectID == effectID }

    private fun version(generation: Long) = AndroidHostStateVersion(HOST_LINEAGE, generation)

    private fun nextVersion(current: AndroidHostStateVersion) = AndroidHostStateVersion(
        current.lineage,
        current.generation + 1,
    )

    private fun sha256(bytes: ByteArray) = MessageDigest.getInstance("SHA-256")
        .digest(bytes)
        .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) }

    private data class ClaimedScenario(
        val authority: AndroidPlatformStateAuthority,
        val claim: AndroidHostCommandEffectClaim,
        val effectID: String,
    )

    private class FakeStore(initial: AndroidPlatformStateAuthority) : AndroidPlatformStateStore {
        var current = initial
            private set
        val commits = mutableListOf<AndroidPlatformStateAuthorityCommit>()

        override fun load(): AndroidPlatformStateAuthority = current

        override fun installIfAbsent(
            initial: AndroidPlatformStateAuthorityInstall,
        ): AndroidPlatformStateInstallResult = error("not used")

        override fun commit(
            candidate: AndroidPlatformStateAuthorityCommit,
        ): AndroidPlatformStateCommitResult {
            if (
                candidate.expectedHostStateVersion != current.hostStateVersion ||
                candidate.expectedArtifactFence !=
                AndroidTunnelArtifactLifecycle.ownerFence(current.host.artifactLifecycle)
            ) {
                return AndroidPlatformStateCommitResult.Conflict(current.hostStateVersion)
            }
            current = candidate.authority
            commits += candidate
            return AndroidPlatformStateCommitResult.Committed(current.hostStateVersion)
        }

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

    private companion object {
        const val NOW = 1_735_689_600_000L
        const val HOST_LINEAGE = "h1:11111111111111111111111111111111"
        const val PROFILE_ID = "profile-authority-observer"
        const val CLASH_PORT = 39_100
        const val START_CONFIG = "{\"mode\":\"rule\"}"
        const val ACTIVE_CONFIG = "{\"mode\":\"direct\"}"
        val CORE_VERSION = AndroidCoreStateVersion("s1:${"3".repeat(32)}", 4)
        val ACTIVE_CURSOR = AndroidTunnelSessionCursor(
            ref = AndroidTunnelSessionRef("a".repeat(64), 1),
            revision = 1,
            updatedUnixMs = NOW - 2_000,
        )
    }
}
