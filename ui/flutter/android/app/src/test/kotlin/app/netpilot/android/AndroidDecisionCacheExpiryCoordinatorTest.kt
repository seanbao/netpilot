package app.netpilot.android

import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.ErrorOrigin
import java.nio.charset.StandardCharsets
import java.security.MessageDigest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidDecisionCacheExpiryCoordinatorTest {
    @Test
    fun `changed expiry arms next deadline and refreshes RoutePlan without Host reload`() {
        val events = mutableListOf<String>()
        val store = FakeStore(activeAuthority(), events)
        val wakes = RecordingWakeScheduler(events)
        val coordinator = coordinator(
            store = store,
            wakes = wakes,
            events = events,
            evidence = evidence(
                changed = true,
                version = coreVersion(9),
                committedUnixSeconds = NOW_SECONDS,
                nextUnixSeconds = NOW_SECONDS + 60,
            ),
        )

        val result = coordinator.reconcile()

        assertEquals(AndroidDecisionCacheExpiryReconcileDisposition.Converged, result.disposition)
        assertNull(result.snapshot)
        assertTrue(result.routePlanRefreshRequested)
        assertEquals(listOf("core", "expiry-arm", "route-refresh"), events)
        assertEquals(
            AndroidPlatformDecisionCacheExpiryWakeArmRequest(
                PROFILE_ID,
                coreVersion(9),
                sessionProvenance(),
                (NOW_SECONDS + 60) * 1_000L,
            ),
            wakes.expiry.single(),
        )
        assertTrue(store.current.host.commands.isEmpty())
    }

    @Test
    fun `no-op replay rebinds future deadline without inventing a Host snapshot`() {
        val events = mutableListOf<String>()
        val store = FakeStore(activeAuthority(), events)
        val wakes = RecordingWakeScheduler(events)

        val result = coordinator(
            store,
            wakes,
            events,
            evidence(false, CORE_APPLIED, null, NOW_SECONDS + 120),
        ).reconcile()

        assertNull(result.snapshot)
        assertTrue(!result.routePlanRefreshRequested)
        assertEquals(listOf("core", "expiry-arm"), events)
        assertTrue(store.current.host.commands.isEmpty())
    }

    @Test
    fun `wall clock rollback retains the running exact obligation as retry`() {
        val events = mutableListOf<String>()
        val store = FakeStore(activeAuthority(), events)
        val wakes = RecordingWakeScheduler(events)
        val deadline = NOW_MS + 60_000
        val target = AndroidPlatformDecisionCacheExpiryWakeTarget(
            PROFILE_ID,
            CORE_APPLIED,
            sessionProvenance(),
            deadline,
        )

        val result = coordinator(
            store,
            wakes,
            events,
            evidence(false, CORE_APPLIED, null, deadline / 1_000L),
        ).reconcile(target)

        assertEquals(AndroidDecisionCacheExpiryReconcileDisposition.Retry, result.disposition)
        assertTrue(wakes.expiry.isEmpty())
        assertTrue(store.current.host.commands.isEmpty())
        assertEquals(listOf("core"), events)
    }

    @Test
    fun `same Core deadline remains retryable after Android crosses its millisecond boundary`() {
        val events = mutableListOf<String>()
        val store = FakeStore(activeAuthority(), events)
        val wakes = RecordingWakeScheduler(events)
        val deadline = NOW_MS + 60_000
        val target = AndroidPlatformDecisionCacheExpiryWakeTarget(
            PROFILE_ID,
            CORE_APPLIED,
            sessionProvenance(),
            deadline,
        )

        val result = coordinator(
            store,
            wakes,
            events,
            evidence(false, CORE_APPLIED, null, deadline / 1_000L),
            hostClock = deadline + 1,
        ).reconcile(target)

        assertEquals(AndroidDecisionCacheExpiryReconcileDisposition.Retry, result.disposition)
        assertTrue(wakes.expiry.isEmpty())
        assertEquals(listOf("core"), events)
    }

    @Test
    fun `expiry committed before pending Start CAS retains exact work until target can publish`() {
        val pending = claimedStartAuthority()
        val events = mutableListOf<String>()
        val store = FakeStore(pending.authority, events)
        val wakes = RecordingWakeScheduler(events)

        val result = coordinator(
            store,
            wakes,
            events,
            evidence(true, coreVersion(9), NOW_SECONDS, null),
        ).reconcile(pending.target)

        assertEquals(AndroidDecisionCacheExpiryReconcileDisposition.Retry, result.disposition)
        assertTrue(result.snapshot == null)
        assertTrue(wakes.expiry.isEmpty())
        assertEquals(listOf("core"), events)
        assertEquals(AndroidHostCommandEffectState.Claimed, store.current.host.effectHistories
            .values.flatten().single().state)
    }

    @Test
    fun `stale inactive target reconciles Core but cannot arm or revive Host`() {
        val active = activeAuthority()
        val descriptor = requireNotNull(active.host.artifactLifecycle.applied).artifact
        val stopped = active.copy(
            host = active.host.copy(
                artifactLifecycle = AndroidTunnelArtifactLifecycle.restoreStopped(
                    CURSOR,
                    retainedArtifacts = setOf(descriptor),
                ),
                tunnelPhase = AndroidTunnelSessionPhase.Stopped,
            ),
            tunnelSession = active.tunnelSession?.copy(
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
        val events = mutableListOf<String>()
        val store = FakeStore(stopped, events)
        val wakes = RecordingWakeScheduler(events)

        val result = coordinator(
            store,
            wakes,
            events,
            evidence(true, coreVersion(9), NOW_SECONDS, null),
        ).reconcile(
            AndroidPlatformDecisionCacheExpiryWakeTarget(
                PROFILE_ID,
                CORE_APPLIED,
                sessionProvenance(),
                NOW_MS,
            ),
        )

        assertEquals(AndroidDecisionCacheExpiryReconcileDisposition.Converged, result.disposition)
        assertNull(result.snapshot)
        assertTrue(wakes.expiry.isEmpty())
        assertTrue(store.current.host.commands.isEmpty())
        assertEquals(AndroidTunnelSessionPhase.Stopped, store.current.host.tunnelPhase)
    }

    @Test
    fun `inactive Core-only target re-arms the next Core deadline without reviving Host`() {
        val active = activeAuthority()
        val descriptor = requireNotNull(active.host.artifactLifecycle.applied).artifact
        val stopped = active.copy(
            host = active.host.copy(
                artifactLifecycle = AndroidTunnelArtifactLifecycle.restoreStopped(
                    CURSOR,
                    retainedArtifacts = setOf(descriptor),
                ),
                tunnelPhase = AndroidTunnelSessionPhase.Stopped,
            ),
            tunnelSession = active.tunnelSession?.copy(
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
        val events = mutableListOf<String>()
        val store = FakeStore(stopped, events)
        val wakes = RecordingWakeScheduler(events)
        val nextDeadline = NOW_MS + 120_000

        val result = coordinator(
            store,
            wakes,
            events,
            evidence(false, CORE_APPLIED, null, nextDeadline / 1_000L),
        ).reconcile(
            AndroidPlatformDecisionCacheExpiryWakeTarget(
                PROFILE_ID,
                CORE_APPLIED,
                AndroidPlatformDecisionCacheExpiryWakeProvenance.CoreOnly,
                NOW_MS,
            ),
        )

        assertEquals(AndroidDecisionCacheExpiryReconcileDisposition.Converged, result.disposition)
        assertNull(result.snapshot)
        assertEquals(
            AndroidPlatformDecisionCacheExpiryWakeArmRequest(
                PROFILE_ID,
                CORE_APPLIED,
                AndroidPlatformDecisionCacheExpiryWakeProvenance.CoreOnly,
                nextDeadline,
            ),
            wakes.expiry.single(),
        )
        assertEquals(listOf("core", "expiry-arm"), events)
        assertEquals(AndroidTunnelSessionPhase.Stopped, store.current.host.tunnelPhase)
    }

    @Test
    fun `timer persistence failure prevents Host snapshot publication`() {
        val events = mutableListOf<String>()
        val store = FakeStore(activeAuthority(), events)
        val wakes = RecordingWakeScheduler(events, failExpiry = true)
        val coordinator = coordinator(
            store,
            wakes,
            events,
            evidence(true, coreVersion(9), NOW_SECONDS, NOW_SECONDS + 60),
        )

        assertThrows(IllegalStateException::class.java) { coordinator.reconcile() }

        assertEquals(listOf("core", "expiry-arm"), events)
        assertTrue(store.current.host.commands.isEmpty())
    }

    @Test
    fun `live expiry retries exact Work when RoutePlan refresh is not admitted`() {
        val events = mutableListOf<String>()
        val store = FakeStore(activeAuthority(), events)
        val wakes = RecordingWakeScheduler(events)
        val target = AndroidPlatformDecisionCacheExpiryWakeTarget(
            PROFILE_ID,
            CORE_APPLIED,
            sessionProvenance(),
            NOW_MS,
        )
        val result = coordinator(
            store = store,
            wakes = wakes,
            events = events,
            evidence = evidence(true, coreVersion(9), NOW_SECONDS, null),
            routePlanRefreshResult = false,
        ).reconcile(target)

        assertEquals(AndroidDecisionCacheExpiryReconcileDisposition.Retry, result.disposition)
        assertNull(result.snapshot)
        assertTrue(!result.routePlanRefreshRequested)
        assertEquals(listOf("core", "route-refresh"), events)
        assertTrue(store.current.host.commands.isEmpty())
    }

    @Test
    fun `deleted stale profile converges when Authority proves target cannot return`() {
        val active = activeAuthority()
        val descriptor = requireNotNull(active.host.artifactLifecycle.applied).artifact
        val stopped = active.copy(
            host = active.host.copy(
                artifactLifecycle = AndroidTunnelArtifactLifecycle.restoreStopped(
                    CURSOR,
                    retainedArtifacts = setOf(descriptor),
                ),
                tunnelPhase = AndroidTunnelSessionPhase.Stopped,
            ),
            tunnelSession = active.tunnelSession?.copy(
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
        val events = mutableListOf<String>()
        val store = FakeStore(stopped, events)
        val wakes = RecordingWakeScheduler(events)
        val coordinator = coordinator(
            store = store,
            wakes = wakes,
            events = events,
            core = AndroidDecisionCacheExpiryCorePort {
                events += "core"
                throw AndroidControlV1OperationException(
                    ErrorCode.ERROR_CODE_NOT_FOUND,
                    ErrorOrigin.ERROR_ORIGIN_CORE,
                    "profile deleted",
                )
            },
        )

        val result = coordinator.reconcile(
            AndroidPlatformDecisionCacheExpiryWakeTarget(
                PROFILE_ID,
                CORE_APPLIED,
                sessionProvenance(),
                NOW_MS,
            ),
        )

        assertEquals(AndroidDecisionCacheExpiryReconcileDisposition.Converged, result.disposition)
        assertEquals(listOf("core"), events)
        assertTrue(store.current.host.commands.isEmpty())
    }

    @Test
    fun `live expiry lineage fork stages snapshot and invokes fail-closed Stop`() {
        val events = mutableListOf<String>()
        val store = FakeStore(activeAuthority(), events)
        val wakes = RecordingWakeScheduler(events)
        val fork = AndroidCoreStateVersion("s1:dddddddddddddddddddddddddddddddd", 1)

        val result = coordinator(
            store,
            wakes,
            events,
            evidence(true, fork, NOW_SECONDS, null),
        ).reconcile()

        assertEquals(AndroidDecisionCacheExpiryReconcileDisposition.Converged, result.disposition)
        assertTrue(result.snapshot is AndroidCoreRuntimeSnapshotStageResult.Durable)
        assertEquals(
            listOf("core", "host-commit", "fail-closed-stop"),
            events,
        )
        assertTrue(
            (result.snapshot as AndroidCoreRuntimeSnapshotStageResult.Durable).pending,
        )
    }

    @Test
    fun `expiry evidence rejects inconsistent fake port results`() {
        assertThrows(IllegalArgumentException::class.java) {
            AndroidDecisionCacheExpiryEvidence(
                PROFILE_ID,
                changed = false,
                expiredDecisionCount = 1,
                stateVersion = CORE_APPLIED,
                committedUnixSeconds = null,
                nextDecisionExpiryUnixSeconds = null,
            )
        }
        assertThrows(IllegalArgumentException::class.java) {
            AndroidDecisionCacheExpiryEvidence(
                PROFILE_ID,
                changed = true,
                expiredDecisionCount = 1,
                stateVersion = CORE_APPLIED,
                committedUnixSeconds = null,
                nextDecisionExpiryUnixSeconds = null,
            )
        }
        assertThrows(IllegalArgumentException::class.java) {
            evidence(false, CORE_APPLIED, null, 0)
        }
    }

    private fun coordinator(
        store: FakeStore,
        wakes: RecordingWakeScheduler,
        events: MutableList<String>,
        evidence: AndroidDecisionCacheExpiryEvidence,
        hostClock: Long = NOW_MS + 100,
        routePlanRefreshResult: Boolean = true,
    ) = coordinator(
        store = store,
        wakes = wakes,
        events = events,
        core = AndroidDecisionCacheExpiryCorePort {
            events += "core"
            evidence
        },
        hostClock = hostClock,
        routePlanRefreshResult = routePlanRefreshResult,
    )

    private fun coordinator(
        store: FakeStore,
        wakes: RecordingWakeScheduler,
        events: MutableList<String>,
        core: AndroidDecisionCacheExpiryCorePort,
        hostClock: Long = NOW_MS + 100,
        routePlanRefreshResult: Boolean = true,
    ) = AndroidDecisionCacheExpiryCoordinator(
        repository = AndroidPlatformStateRepository(store),
        core = core,
        snapshotStager = AndroidCoreRuntimeSnapshotStager(
            repository = AndroidPlatformStateRepository(store),
            outboxScheduler = AndroidPlatformOutboxScheduler { _, drained ->
                events += "host-wake"
                drained()
            },
            clock = { hostClock },
        ),
        wakeScheduler = wakes,
        failClosedStop = AndroidDecisionCacheExpiryFailClosedStopPort { _, snapshotRef ->
            assertEquals(
                snapshotRef,
                store.current.host.commands[snapshotRef.logicalID]?.ref,
            )
            events += "fail-closed-stop"
        },
        routePlanRefresh = AndroidRoutePlanSnapshotRefreshPort { _, _ ->
            events += "route-refresh"
            routePlanRefreshResult
        },
        clock = { hostClock },
    )

    private fun evidence(
        changed: Boolean,
        version: AndroidCoreStateVersion,
        committedUnixSeconds: Long?,
        nextUnixSeconds: Long?,
    ) = AndroidDecisionCacheExpiryEvidence(
        profileID = PROFILE_ID,
        changed = changed,
        expiredDecisionCount = if (changed) 1 else 0,
        stateVersion = version,
        committedUnixSeconds = committedUnixSeconds,
        nextDecisionExpiryUnixSeconds = nextUnixSeconds,
    )

    private fun claimedStartAuthority(): PendingStart {
        val initial = AndroidPlatformStateAuthorityPolicy.fromBootstrapEnvelope(
            AndroidPlatformStateEnvelope(
                hostStateVersion = AndroidHostStateVersion(HOST_LINEAGE, 1),
                tunnelSession = null,
                preferences = null,
                permissionRequests = emptyList(),
                hostCommands = emptyMap(),
                dedupeFloorUnixMs = 0,
            ),
        )
        val payload = "{\"expected_host_state_version\":{" +
            "\"generation\":1,\"lineage\":\"$HOST_LINEAGE\"}," +
            "\"expected_tunnel\":{\"absent\":true}," +
            "\"profile_id\":\"$PROFILE_ID\"}"
        val created = NOW_MS - 1_000
        val expires = NOW_MS + 60_000
        val ref = AndroidHostCommandRef(
            logicalID = "m1:$created:$expires:${"b".repeat(32)}",
            operation = AndroidHostCommandOperation.StartTunnel,
            payloadFingerprint = "sha256:${sha256(payload.toByteArray())}",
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
            targetSession = null,
        )
        val effectID = AndroidPlatformHostCommandIdentityPolicy.effectID(ref, 1)
        val reserved = (
            AndroidPlatformStateAuthorityTransitionPolicy.reserveStart(
                initial,
                command,
                effectID,
                NOW_MS,
            ) as AndroidPlatformStateAuthorityTransition.Commit
            ).transaction.authority
        val claimed = AndroidHostDurableAggregatePolicy.claimEffect(
            reserved.host,
            effectID,
            "expiry-pending-start",
            NOW_MS + 30_000,
            NOW_MS + 1,
        )
        val authority = reserved.copy(host = claimed.next)
        val effect = authority.host.effectHistories.values.flatten().single()
        val cursor = AndroidPlatformHostCommandIdentityPolicy.startDesiredCursor(
            command.ref,
            command.targetSession,
            effect.updatedUnixMs,
        )
        return PendingStart(
            authority,
            AndroidPlatformDecisionCacheExpiryWakeTarget(
                PROFILE_ID,
                CORE_APPLIED,
                sessionProvenance(cursor),
                NOW_MS,
            ),
        )
    }

    private fun activeAuthority(): AndroidPlatformStateAuthority {
        val descriptor = descriptor(CONFIG, CORE_APPLIED)
        val owner = AndroidTunnelArtifactOwner(CURSOR, descriptor)
        return AndroidPlatformStateAuthority(
            host = AndroidHostDurableAggregate(
                version = AndroidHostStateVersion(HOST_LINEAGE, 1),
                commands = emptyMap(),
                effectHistories = emptyMap(),
                lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(null, null),
                artifactLifecycle = AndroidTunnelArtifactLifecycle.restoreStable(owner),
                tunnelPhase = AndroidTunnelSessionPhase.Active,
                dedupeFloorUnixMs = 1,
            ),
            tunnelSession = AndroidTunnelSession(
                phase = AndroidTunnelSessionPhase.Active,
                ref = CURSOR.ref,
                revision = CURSOR.revision,
                config = CONFIG,
                configHash = descriptor.sha256,
                profileID = PROFILE_ID,
                smartRouting = false,
                clashPort = 7890,
                updatedAt = CURSOR.updatedUnixMs,
                runtimeApply = AndroidRuntimeApplyOutcome.applied(CORE_APPLIED),
                configCoreStateVersion = CORE_APPLIED,
            ),
            corruptTunnelSnapshot = null,
            preferences = AndroidPlatformPreferences("zh-CN", false, 1),
            permissionRequests = emptyList(),
            dedupeFloorUnixMs = 1,
        )
    }

    private fun sessionProvenance(
        cursor: AndroidTunnelSessionCursor = CURSOR,
    ) = AndroidPlatformDecisionCacheExpiryWakeProvenance.Session(cursor)

    private fun descriptor(
        config: String,
        version: AndroidCoreStateVersion,
    ): AndroidTunnelArtifactDescriptor {
        val bytes = config.toByteArray(StandardCharsets.UTF_8)
        val hash = MessageDigest.getInstance("SHA-256").digest(bytes)
            .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) }
        return AndroidTunnelArtifactDescriptor(
            AndroidTunnelArtifactContentIdentity(hash, bytes.size.toLong()),
            AndroidTunnelArtifactProvenance(version, false),
        )
    }

    private fun sha256(bytes: ByteArray): String = MessageDigest.getInstance("SHA-256")
        .digest(bytes)
        .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) }

    private fun coreVersion(generation: Long) = AndroidCoreStateVersion(CORE_LINEAGE, generation)

    private data class PendingStart(
        val authority: AndroidPlatformStateAuthority,
        val target: AndroidPlatformDecisionCacheExpiryWakeTarget,
    )

    private class RecordingWakeScheduler(
        private val events: MutableList<String>,
        private val failExpiry: Boolean = false,
    ) : AndroidPlatformDurableRecoveryWakeScheduler {
        val expiry = mutableListOf<AndroidPlatformDecisionCacheExpiryWakeArmRequest>()

        override fun arm(request: AndroidPlatformDurableRecoveryWakeArmRequest) = Unit

        override fun armDecisionCacheExpiry(
            request: AndroidPlatformDecisionCacheExpiryWakeArmRequest,
        ) {
            events += "expiry-arm"
            if (failExpiry) error("timer persistence failed")
            expiry += request
        }
    }

    private class FakeStore(
        initial: AndroidPlatformStateAuthority,
        private val events: MutableList<String>,
    ) : AndroidPlatformStateStore {
        var current = initial
            private set

        override fun load(): AndroidPlatformStateAuthority = current

        override fun installIfAbsent(initial: AndroidPlatformStateAuthorityInstall) =
            AndroidPlatformStateInstallResult.AlreadyInstalled(current)

        override fun commit(candidate: AndroidPlatformStateAuthorityCommit): AndroidPlatformStateCommitResult {
            if (
                candidate.expectedHostStateVersion != current.host.version ||
                candidate.expectedArtifactFence !=
                AndroidTunnelArtifactLifecycle.ownerFence(current.host.artifactLifecycle)
            ) {
                return AndroidPlatformStateCommitResult.Conflict(current.host.version)
            }
            events += "host-commit"
            current = candidate.authority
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
        const val NOW_SECONDS = 20_000L
        const val NOW_MS = NOW_SECONDS * 1_000L
        const val PROFILE_ID = "profile-expiry"
        const val HOST_LINEAGE = "h1:11111111111111111111111111111111"
        const val CORE_LINEAGE = "s1:22222222222222222222222222222222"
        const val CONFIG = "{\"mode\":\"rule\",\"cache\":8}"
        val CORE_APPLIED = AndroidCoreStateVersion(CORE_LINEAGE, 8)
        val CURSOR = AndroidTunnelSessionCursor(
            AndroidTunnelSessionRef("a".repeat(64), 1),
            revision = 1,
            updatedUnixMs = NOW_MS - 1_000,
        )
    }
}
