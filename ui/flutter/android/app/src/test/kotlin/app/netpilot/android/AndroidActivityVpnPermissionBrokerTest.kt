package app.netpilot.android

import java.security.MessageDigest
import java.util.ArrayDeque
import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidActivityVpnPermissionBrokerTest {
    @Test
    fun durableClaimProducesExactFrameworkLaunchRequest() {
        val scenario = scenario()
        val broker = broker(FakeStore(scenario.claimed))

        val request = broker.launchRequest(scenario.claim)

        assertEquals(REQUEST_CODE, request.requestCode)
        assertEquals(DESIRED.ref, request.sessionRef)
        assertEquals(REQUESTED_AT, request.requestedAt)
        assertEquals(scenario.claimed.hostStateVersion, request.hostStateVersion)
        assertEquals(listOf(request), broker.scan())
    }

    @Test
    fun launchRejectsStaleClaimAndAlreadyCapturedRegistration() {
        val scenario = scenario()
        listOf(
            scenario.claim.copy(attempt = scenario.claim.attempt + 1),
            scenario.claim.copy(leaseOwner = "another-activity"),
            scenario.claim.copy(desiredSession = DESIRED.copy(revision = DESIRED.revision + 1)),
        ).forEach { stale ->
            assertThrows(AndroidActivityVpnPermissionBrokerException::class.java) {
                broker(FakeStore(scenario.claimed)).launchRequest(stale)
            }
        }

        val captured = scenario.claimed.copy(
            permissionRequests = listOf(
                scenario.claimed.permissionRequests.single().copy(resultGranted = true),
            ),
        )
        assertThrows(AndroidActivityVpnPermissionBrokerException::class.java) {
            broker(FakeStore(captured)).launchRequest(scenario.claim)
        }
    }

    @Test
    fun processDeathRecoveryAdoptsUnknownCorrelationWithoutTurningItIntoFrameworkLaunchWork() {
        val scenario = scenario()
        assertTrue(broker(FakeStore(scenario.ready)).scan().isEmpty())
        assertEquals(1, broker(FakeStore(scenario.claimed)).scan().size)

        val captured = scenario.claimed.copy(
            permissionRequests = listOf(
                scenario.claimed.permissionRequests.single().copy(resultGranted = false),
            ),
        )
        assertTrue(broker(FakeStore(captured)).scan().isEmpty())

        val unknownCandidate = AndroidHostDurableAggregatePolicy.expireEffectToUnknown(
            aggregate = scenario.claimed.host,
            effectID = EFFECT_ID,
            proof = AndroidHostCommandEffectProof(
                proofID = "p1:${"7".repeat(32)}",
                claim = scenario.claim,
                outcome = AndroidHostCommandEffectProofOutcome.Unknown,
                observedUnixMs = LEASE_UNTIL,
                externalWitnessID = "android:vpn-permission:lease-expired",
                detail = "permission Activity outcome is unavailable after process death",
            ),
            nowUnixMs = LEASE_UNTIL,
        )
        val unknown = scenario.claimed.copy(host = unknownCandidate.next)
        assertTrue(
            broker(FakeStore(unknown), nowUnixMs = LEASE_UNTIL + 1).scan().isEmpty(),
        )
        val recovery = broker(FakeStore(unknown), nowUnixMs = LEASE_UNTIL + 1)
            .scanRecoveries()
            .single()
        assertEquals(scenario.claim, recovery.claim)
        assertEquals(null, recovery.durableResultGranted)
        assertEquals(REQUEST_CODE, recovery.request.requestCode)
        assertThrows(AndroidActivityVpnPermissionBrokerException::class.java) {
            broker(FakeStore(unknown)).launchRequest(scenario.claim)
        }
    }

    @Test
    fun processDeathScanAndLaunchRejectExpiredClaimWithoutFrameworkWork() {
        val scenario = scenario()
        val expired = broker(FakeStore(scenario.claimed), nowUnixMs = LEASE_UNTIL)

        assertTrue(expired.scan().isEmpty())
        val recovery = expired.scanRecoveries().single()
        assertEquals(scenario.claim, recovery.claim)
        assertEquals(null, recovery.durableResultGranted)
        assertEquals(REQUEST_CODE, recovery.request.requestCode)
        assertThrows(AndroidActivityVpnPermissionBrokerException::class.java) {
            expired.launchRequest(scenario.claim)
        }
    }

    @Test
    fun callbackCaptureDelegatesOnlyExactRepositoryCasAndMapsEveryOutcome() {
        val scenario = scenario()
        val request = broker(FakeStore(scenario.claimed)).launchRequest(scenario.claim)
        val committedVersion = nextVersion(request.hostStateVersion)
        val store = FakeStore().apply {
            permissionResults += AndroidPlatformPermissionResultCommitResult.Committed(committedVersion)
            permissionResults += AndroidPlatformPermissionResultCommitResult.Replay(committedVersion)
            permissionResults += AndroidPlatformPermissionResultCommitResult.Conflict(
                request.hostStateVersion,
            )
        }
        val broker = broker(store)

        val committed = broker.captureCallback(request, granted = true)
        val replay = broker.captureCallback(request, granted = true)
        val conflict = broker.captureCallback(request, granted = false)

        assertEquals(
            AndroidActivityVpnPermissionCaptureResult.Committed(committedVersion),
            committed,
        )
        assertEquals(AndroidActivityVpnPermissionCaptureResult.Replay(committedVersion), replay)
        assertEquals(
            AndroidActivityVpnPermissionCaptureResult.Conflict(request.hostStateVersion),
            conflict,
        )
        assertEquals(3, store.permissionCalls.size)
        assertEquals(
            PermissionCall(
                request.hostStateVersion,
                request.requestCode,
                request.sessionRef,
                request.requestedAt,
                granted = true,
            ),
            store.permissionCalls.first(),
        )
        assertEquals(false, store.permissionCalls.last().granted)
        assertEquals(0, store.loadCount)
        assertEquals(0, store.commitCount)
        assertEquals(
            AndroidHostCommandEffectState.Claimed,
            scenario.claimed.host.effectHistories.values.flatten().single().state,
        )
        assertEquals(AndroidTunnelSessionPhase.PendingPermission, scenario.claimed.tunnelSession?.phase)
    }

    @Test
    fun callbackCaptureRebasesExactCorrelationAcrossConcurrentHostVersions() {
        val scenario = scenario()
        val request = broker(FakeStore(scenario.claimed)).launchRequest(scenario.claim)
        val concurrentVersion = AndroidHostStateVersion(request.hostStateVersion.lineage, 9)
        val committedVersion = nextVersion(concurrentVersion)
        val store = FakeStore().apply {
            permissionResults += AndroidPlatformPermissionResultCommitResult.Conflict(
                concurrentVersion,
            )
            permissionResults += AndroidPlatformPermissionResultCommitResult.Committed(
                committedVersion,
            )
        }

        val result = broker(store).captureCallback(request, granted = true)

        assertEquals(AndroidActivityVpnPermissionCaptureResult.Committed(committedVersion), result)
        assertEquals(2, store.permissionCalls.size)
        assertEquals(request.hostStateVersion, store.permissionCalls[0].version)
        assertEquals(concurrentVersion, store.permissionCalls[1].version)
        assertEquals(
            store.permissionCalls[0].copy(version = concurrentVersion),
            store.permissionCalls[1],
        )
        assertEquals(0, store.loadCount)
        assertEquals(0, store.commitCount)
    }

    @Test
    fun callbackCaptureBoundsContinuousVersionContentionWithoutAuthorityLoad() {
        val scenario = scenario()
        val request = broker(FakeStore(scenario.claimed)).launchRequest(scenario.claim)
        val store = FakeStore().apply {
            repeat(3) { offset ->
                permissionResults += AndroidPlatformPermissionResultCommitResult.Conflict(
                    AndroidHostStateVersion(
                        request.hostStateVersion.lineage,
                        request.hostStateVersion.generation + offset + 1L,
                    ),
                )
            }
        }
        val broker = AndroidActivityVpnPermissionBroker(
            repository = AndroidPlatformStateRepository(store),
            clock = { NOW + 3 },
            maxCallbackCommitAttempts = 3,
        )

        val result = broker.captureCallback(request, granted = false)

        assertEquals(
            AndroidActivityVpnPermissionCaptureResult.Conflict(
                AndroidHostStateVersion(
                    request.hostStateVersion.lineage,
                    request.hostStateVersion.generation + 3,
                ),
            ),
            result,
        )
        assertEquals(
            listOf(
                request.hostStateVersion.generation,
                request.hostStateVersion.generation + 1,
                request.hostStateVersion.generation + 2,
            ),
            store.permissionCalls.map { it.version.generation },
        )
        assertEquals(0, store.loadCount)
        assertEquals(0, store.commitCount)
    }

    private fun scenario(): Scenario {
        val commandRef = AndroidHostCommandRef(
            logicalID = "m1:${NOW - 1_000}:${NOW + 60_000}:${"1".repeat(32)}",
            operation = AndroidHostCommandOperation.StartTunnel,
            payloadFingerprint = EMPTY_OBJECT_FINGERPRINT,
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
            targetSession = DESIRED,
        )
        val effect = AndroidHostCommandEffectPolicy.ready(
            effectID = EFFECT_ID,
            commandRef = commandRef,
            kind = AndroidHostCommandEffectKind.RequestVpnPermission,
            desiredSession = DESIRED,
            desiredArtifact = DESCRIPTOR,
            nowUnixMs = NOW,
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
                artifactLifecycle = AndroidTunnelArtifactLifecycle.prepareStart(
                    AndroidTunnelArtifactLifecycle.empty(),
                    DESCRIPTOR,
                ),
                tunnelPhase = AndroidTunnelSessionPhase.PendingPermission,
                dedupeFloorUnixMs = 1,
            ),
            tunnelSession = pendingSession(),
            corruptTunnelSnapshot = null,
            preferences = AndroidPlatformPreferences("zh-CN", false, 1),
            permissionRequests = listOf(
                AndroidVpnPermissionRequestRegistration(
                    requestCode = REQUEST_CODE,
                    ref = DESIRED.ref,
                    resultGranted = null,
                    requestedAt = REQUESTED_AT,
                ),
            ),
            dedupeFloorUnixMs = 1,
        )
        val claimCandidate = AndroidHostDurableAggregatePolicy.claimEffect(
            aggregate = ready.host,
            effectID = EFFECT_ID,
            leaseOwner = "activity-permission-broker",
            leaseUntilUnixMs = LEASE_UNTIL,
            nowUnixMs = NOW + 2,
        )
        return Scenario(
            ready = ready,
            claimed = ready.copy(host = claimCandidate.next),
            claim = requireNotNull(claimCandidate.claim),
        )
    }

    private fun pendingSession() = AndroidTunnelSession(
        phase = AndroidTunnelSessionPhase.PendingPermission,
        ref = DESIRED.ref,
        revision = DESIRED.revision,
        config = CONFIG,
        configHash = DESCRIPTOR.sha256,
        profileID = "profile-permission",
        smartRouting = DESCRIPTOR.smartRouting,
        clashPort = 39_100,
        updatedAt = DESIRED.updatedUnixMs,
        runtimeApply = AndroidRuntimeApplyOutcome.pending(CORE_VERSION),
        configCoreStateVersion = CORE_VERSION,
    )

    private fun broker(
        store: FakeStore,
        nowUnixMs: Long = NOW + 3,
    ) = AndroidActivityVpnPermissionBroker(
        repository = AndroidPlatformStateRepository(store),
        clock = { nowUnixMs },
    )

    private fun nextVersion(version: AndroidHostStateVersion) =
        AndroidHostStateVersion(version.lineage, version.generation + 1)

    private data class Scenario(
        val ready: AndroidPlatformStateAuthority,
        val claimed: AndroidPlatformStateAuthority,
        val claim: AndroidHostCommandEffectClaim,
    )

    private data class PermissionCall(
        val version: AndroidHostStateVersion,
        val requestCode: Int,
        val sessionRef: AndroidTunnelSessionRef,
        val requestedUnixMs: Long,
        val granted: Boolean,
    )

    private class FakeStore(
        private val authority: AndroidPlatformStateAuthority? = null,
    ) : AndroidPlatformStateStore {
        val permissionResults = ArrayDeque<AndroidPlatformPermissionResultCommitResult>()
        val permissionCalls = mutableListOf<PermissionCall>()
        var loadCount = 0
        var commitCount = 0

        override fun load(): AndroidPlatformStateAuthority? {
            loadCount += 1
            return authority
        }

        override fun installIfAbsent(
            initial: AndroidPlatformStateAuthorityInstall,
        ): AndroidPlatformStateInstallResult = error("not used")

        override fun commit(
            candidate: AndroidPlatformStateAuthorityCommit,
        ): AndroidPlatformStateCommitResult {
            commitCount += 1
            error("broker must not commit a full Authority transition")
        }

        override fun readArtifact(identity: AndroidTunnelArtifactContentIdentity): ByteArray? = null

        override fun commitPermissionResult(
            expectedHostStateVersion: AndroidHostStateVersion,
            requestCode: Int,
            expectedSessionRef: AndroidTunnelSessionRef,
            expectedRequestedUnixMs: Long,
            granted: Boolean,
        ): AndroidPlatformPermissionResultCommitResult {
            permissionCalls += PermissionCall(
                expectedHostStateVersion,
                requestCode,
                expectedSessionRef,
                expectedRequestedUnixMs,
                granted,
            )
            return permissionResults.removeFirst()
        }

        override fun close() = Unit
    }

    private companion object {
        const val NOW = 1_735_689_600_000L
        const val REQUESTED_AT = NOW + 1
        const val LEASE_UNTIL = NOW + 60_000
        const val REQUEST_CODE = 0x5001
        const val EFFECT_ID = "e1:22222222222222222222222222222222"
        const val CONFIG = "{}"
        const val EMPTY_OBJECT_FINGERPRINT =
            "sha256:44136fa355b3678a1146ad16f7e8649e94fb4fc21fe77e8310c060f61caaff8a"
        val VERSION = AndroidHostStateVersion("h1:${"1".repeat(32)}", 1)
        val CORE_VERSION = AndroidCoreStateVersion("s1:${"3".repeat(32)}", 4)
        val DESIRED = AndroidTunnelSessionCursor(
            ref = AndroidTunnelSessionRef("2".repeat(64), 1),
            revision = 1,
            updatedUnixMs = NOW,
        )
        val CONFIG_BYTES = CONFIG.toByteArray()
        val DESCRIPTOR = AndroidTunnelArtifactDescriptor(
            content = AndroidTunnelArtifactContentIdentity(
                sha256 = MessageDigest.getInstance("SHA-256")
                    .digest(CONFIG_BYTES)
                    .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) },
                sizeBytes = CONFIG_BYTES.size.toLong(),
            ),
            provenance = AndroidTunnelArtifactProvenance(
                sourceStateVersion = CORE_VERSION,
                smartRouting = false,
            ),
        )
    }
}
