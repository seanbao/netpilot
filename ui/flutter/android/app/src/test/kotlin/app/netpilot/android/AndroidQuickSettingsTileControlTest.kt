package app.netpilot.android

import android.service.quicksettings.Tile
import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.ErrorOrigin
import app.netpilot.contract.v1.ExecuteResponse
import app.netpilot.contract.v1.FieldViolation
import app.netpilot.contract.v1.HostCommandReceipt
import app.netpilot.contract.v1.ListProfilesResponse
import app.netpilot.contract.v1.MutationState
import app.netpilot.contract.v1.ProfileSummary
import app.netpilot.contract.v1.RequestEnvelope
import app.netpilot.contract.v1.StartTunnelResponse
import app.netpilot.contract.v1.StateVersion
import app.netpilot.contract.v1.TunnelLifecycleState
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidQuickSettingsTileControlTest {
    @Test fun earlyClickConsumesTheFirstPresentedOwnerOnceAndRevalidatesAfterUnlock() {
        val a = onSnapshot(stopTarget(4))
        val b = onSnapshot(stopTarget(5))
        var locked = true
        var unlock: (() -> Unit)? = null
        val received = mutableListOf<AndroidQuickSettingsTileActionSnapshot>()
        val tap = AndroidQuickSettingsTileTap({ locked }, { unlock = it }, { received.add(it) })
        tap.click(null)
        tap.click(null)
        tap.presented(a)
        tap.presented(b)
        assertTrue(received.isEmpty())
        locked = false
        requireNotNull(unlock).invoke()
        assertEquals(listOf(a), received)
        val coordinator = toggleCoordinator(snapshot = b, stop = { error("replacement owner stopped") })
        assertEquals(AndroidQuickSettingsTileToggleResult.NoChange(b.phase), coordinator.toggle(received.single()))

        tap.click(null)
        tap.stopListening()
        tap.presented(b)
        assertEquals(listOf(a), received)
        tap.click(null)
        tap.presented(b)
        tap.presented(b)
        assertEquals(listOf(a, b), received)

        locked = true
        tap.click(a)
        val cancelled = requireNotNull(unlock)
        tap.click(b)
        locked = false
        cancelled()
        requireNotNull(unlock).invoke()
        assertEquals(listOf(a, b, b), received)
    }

    @Test fun `tile delayed refreshes coalesce and terminal publications cancel them`() {
        val queued = mutableListOf<Runnable>()
        val wakeups = AndroidTileWakeups({ task, _ -> queued += task }, { task -> queued.removeAll { it === task } })
        for (settled in listOf(AndroidQuickSettingsTilePhase.On, AndroidQuickSettingsTilePhase.Off,
            AndroidQuickSettingsTilePhase.NeedsAttention)) {
            wakeups.observe(AndroidQuickSettingsTilePhase.Starting)
            wakeups.schedule {}
            val first = queued.toList()
            assertEquals(4, first.size)
            wakeups.schedule {}
            assertEquals(4, queued.size)
            assertTrue(queued.none { it in first })
            wakeups.cancel()
            assertTrue(queued.isEmpty())
            wakeups.schedule {}
            wakeups.observe(settled)
            assertTrue(queued.isEmpty())
            wakeups.schedule {}
            assertTrue(queued.isEmpty())
        }
    }

    @Test
    fun `tile can receive the first click while displaying the working status`() {
        assertEquals(Tile.STATE_INACTIVE, null.systemTileState())
        assertEquals(Tile.STATE_ACTIVE, AndroidQuickSettingsTilePhase.On.systemTileState())
        assertEquals(Tile.STATE_INACTIVE, AndroidQuickSettingsTilePhase.Off.systemTileState())
    }

    @Test
    fun `tile subtitle uses a localized status resource for every displayed phase`() {
        val statuses = mapOf(
            null to R.string.quick_settings_tile_state_working,
            AndroidQuickSettingsTilePhase.Off to R.string.quick_settings_tile_state_off,
            AndroidQuickSettingsTilePhase.On to R.string.quick_settings_tile_state_on,
            AndroidQuickSettingsTilePhase.Starting to R.string.quick_settings_tile_state_starting,
            AndroidQuickSettingsTilePhase.Stopping to R.string.quick_settings_tile_state_stopping,
            AndroidQuickSettingsTilePhase.NeedsAttention to R.string.quick_settings_tile_state_needs_attention,
        )
        statuses.forEach { (phase, resource) ->
            assertEquals("Subtitle for $phase", resource, phase.systemTileStatusResource())
        }
    }

    @Test
    fun `framework bootstrap never uses a new Core selection or rebases its Host baseline`() {
        val old = offSnapshot(hostGeneration = 7, stopped = cursor(3))
        val newer = offSnapshot(hostGeneration = 8, stopped = cursor(3))
        val exact = requireNotNull(old.startBaseline)
        val version = AndroidCoreStateVersion.fromProto(coreVersion(), "fixture")
        val original = AndroidSavedCoreProfile("profile-a", "sha256:${"b".repeat(64)}", version)
        val requests = mutableListOf<RequestEnvelope>()
        var selected = original
        var reselectDuringCompile = false
        var readCount = 0
        val bootstrap = AndroidFrameworkAlwaysOnStart(
            ownerFree = { true },
            activeProfile = { selected.also { readCount++ } },
            prepare = {
                if (reselectDuringCompile) selected = original.copy(id = "profile-b")
                alwaysOnArtifact(original)
            },
            starter = startCoordinator(listOf(newer), requests),
        )

        assertEquals(null, bootstrap.stage(exact) { false })
        assertEquals(0, readCount)
        assertEquals(null, bootstrap.stage(exact) { true })
        reselectDuringCompile = true
        assertEquals(null, bootstrap.stage(exact) { true })
        assertTrue(requests.isEmpty())
    }

    @Test
    fun `framework bootstrap submits one validated saved profile with its real policy`() {
        val stopped = offSnapshot(hostGeneration = 7, stopped = cursor(3))
        val original = AndroidSavedCoreProfile("profile-a", "sha256:${"b".repeat(64)}",
            AndroidCoreStateVersion.fromProto(coreVersion(), "fixture"))
        val requests = mutableListOf<RequestEnvelope>()
        val prepared = alwaysOnArtifact(original)
        val bootstrap = AndroidFrameworkAlwaysOnStart(
            ownerFree = { true },
            activeProfile = { original },
            prepare = { prepared },
            starter = startCoordinator(listOf(stopped), requests),
        )

        assertTrue(bootstrap.stage(requireNotNull(stopped.startBaseline)) { true } != null)
        val submitted = requests.single().execute.startTunnel
        assertEquals(original.id, submitted.profileId)
        assertEquals(7L, submitted.expectedHostStateVersion.generation)
        assertEquals(prepared.routingPolicySHA256, submitted.expectedRoutingPolicySha256)
        assertFalse(submitted.smartRouting)
    }

    private fun alwaysOnArtifact(profile: AndroidSavedCoreProfile) = AndroidPreparedTunnelArtifact(
        profileID = profile.id,
        sourceStateVersion = profile.stateVersion,
        config = "rules: [MATCH,DIRECT]",
        configHash = "a".repeat(64),
        effectiveSmartRouting = false,
        routingPolicySHA256 = "sha256:${"c".repeat(64)}",
        profileContentSHA256 = profile.contentSHA256,
        configurationRevision = "sha256:${"d".repeat(64)}",
    )

    @Test
    fun `tile projector covers stable transition and failure states`() {
        val projector = AndroidQuickSettingsTileStateProjector

        assertEquals(
            AndroidQuickSettingsTilePhase.Off,
            projector.project(TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED),
        )
        assertEquals(
            AndroidQuickSettingsTilePhase.On,
            projector.project(TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING),
        )
        assertEquals(
            AndroidQuickSettingsTilePhase.Starting,
            projector.project(TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STARTING),
        )
        assertEquals(
            AndroidQuickSettingsTilePhase.Starting,
            projector.project(TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_AWAITING_AUTHORIZATION),
        )
        assertEquals(
            AndroidQuickSettingsTilePhase.Stopping,
            projector.project(TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPING),
        )
        assertEquals(
            AndroidQuickSettingsTilePhase.NeedsAttention,
            projector.project(TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_FAILED),
        )
    }

    @Test
    fun `open lifecycle command covers the pre-session Start and reserved Stop windows`() {
        assertEquals(
            AndroidQuickSettingsTilePhase.Starting,
            AndroidQuickSettingsTileStateProjector.project(
                TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED,
                setOf(AndroidHostCommandOperation.StartTunnel),
            ),
        )
        assertEquals(
            AndroidQuickSettingsTilePhase.Stopping,
            AndroidQuickSettingsTileStateProjector.project(
                TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING,
                setOf(
                    AndroidHostCommandOperation.StartTunnel,
                    AndroidHostCommandOperation.StopTunnel,
                ),
            ),
        )
        assertEquals(
            AndroidQuickSettingsTilePhase.NeedsAttention,
            AndroidQuickSettingsTileStateProjector.project(
                TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED,
                setOf(AndroidHostCommandOperation.RecoverTunnelSession),
            ),
        )
    }

    @Test
    fun `phase change notifier deduplicates success and retries a failed refresh hint`() {
        var refreshes = 0
        var allowRefresh = false
        val notifier = AndroidQuickSettingsTilePhaseChangeNotifier {
            refreshes += 1
            allowRefresh
        }

        notifier.observe(AndroidQuickSettingsTilePhase.Off)
        assertEquals(1, refreshes)
        allowRefresh = true
        notifier.observe(AndroidQuickSettingsTilePhase.Off)
        assertEquals(2, refreshes)
        notifier.observe(AndroidQuickSettingsTilePhase.Off)
        assertEquals(2, refreshes)
        notifier.observe(AndroidQuickSettingsTilePhase.On)
        assertEquals(3, refreshes)
    }

    @Test
    fun `Core active profile read uses one bounded exact catalog`() {
        val requests = mutableListOf<RequestEnvelope>()
        val source = AndroidQuickSettingsCoreActiveProfileSource(
            core = object : AndroidControlV1CoreRuntimeOperations {
                override fun execute(request: RequestEnvelope): ExecuteResponse {
                    requests += request
                    return profileResponse("profile-a")
                }
            },
            clock = { NOW },
        )

        assertEquals("profile-a", source.activeProfileID())
        val request = requests.single()
        assertEquals(1, request.protocolVersion)
        assertTrue(request.schemaFingerprint.isNotEmpty())
        assertEquals(NOW + 5_000L, request.deadlineUnixMs)
        assertEquals(256, request.execute.listProfiles.pageSize)
        assertTrue(request.execute.listProfiles.pageToken.isEmpty())
    }

    @Test
    fun `Core catalog without an active profile returns no tile start recipe`() {
        val source = AndroidQuickSettingsCoreActiveProfileSource(
            core = object : AndroidControlV1CoreRuntimeOperations {
                override fun execute(request: RequestEnvelope): ExecuteResponse =
                    ExecuteResponse.newBuilder()
                    .setListProfiles(
                        ListProfilesResponse.newBuilder()
                            .setStateVersion(coreVersion())
                            .addProfiles(profile("profile-a", active = false)),
                    )
                    .build()
            },
            clock = { NOW },
        )

        assertEquals(null, source.activeProfileID())
    }

    @Test
    fun `Core catalog rejects an ambiguous active Profile witness`() {
        val source = AndroidQuickSettingsCoreActiveProfileSource(
            core = object : AndroidControlV1CoreRuntimeOperations {
                override fun execute(request: RequestEnvelope): ExecuteResponse =
                    ExecuteResponse.newBuilder()
                        .setListProfiles(
                            ListProfilesResponse.newBuilder()
                                .setActiveProfileId("profile-a")
                                .setStateVersion(coreVersion())
                                .addProfiles(profile("profile-a", active = true))
                                .addProfiles(profile("profile-b", active = true)),
                        )
                        .build()
            },
            clock = { NOW },
        )

        val failure = runCatching { source.activeProfileID() }.exceptionOrNull()

        assertTrue(failure is AndroidControlV1ProviderDataException)
    }

    @Test
    fun `Start from stopped successor stages one exact typed Host command`() {
        val requests = mutableListOf<RequestEnvelope>()
        val stopped = cursor(4)
        val snapshot = offSnapshot(3, stopped)
        val coordinator = startCoordinator(
            snapshots = listOf(snapshot),
            requests = requests,
        )

        val result = coordinator.start(checkNotNull(snapshot.startBaseline))

        assertTrue(result is AndroidQuickSettingsTileStartResult.Accepted)
        val request = requests.single()
        assertEquals("profile-a", request.execute.startTunnel.profileId)
        assertTrue(request.execute.startTunnel.smartRouting)
        assertEquals(3, request.execute.startTunnel.expectedHostStateVersion.generation)
        assertEquals(
            stopped.ref.token,
            request.execute.startTunnel.expectedTunnel.session.ref.opaqueId,
        )
        assertEquals(stopped.revision, request.execute.startTunnel.expectedTunnel.session.revision)
        assertEquals(
            AndroidControlV1HostCommandCanonicalizer.canonicalize(request.execute).fingerprint,
            request.mutationRef.payloadFingerprint,
        )
        assertEquals(app.netpilot.contract.v1.Operation.OPERATION_START_TUNNEL, request.mutationRef.operation)
        assertTrue(request.requestId.startsWith("quick-tile-start-"))
    }

    @Test
    fun `Start with no previous session uses an exact absent expectation`() {
        val requests = mutableListOf<RequestEnvelope>()
        val snapshot = offSnapshot(1, null)
        val result = startCoordinator(
            snapshots = listOf(snapshot),
            requests = requests,
        ).start(checkNotNull(snapshot.startBaseline))

        assertTrue(result is AndroidQuickSettingsTileStartResult.Accepted)
        assertTrue(requests.single().execute.startTunnel.expectedTunnel.absent)
    }

    @Test
    fun `Host admission race refreshes baseline without reusing mutation identity`() {
        val requests = mutableListOf<RequestEnvelope>()
        var calls = 0
        val snapshot = offSnapshot(7, cursor(1))
        val coordinator = startCoordinator(
            snapshots = listOf(snapshot, offSnapshot(8, cursor(1))),
            requests = requests,
            execute = {
                calls += 1
                if (calls == 1) throw hostRace()
                startResponse()
            },
        )

        assertTrue(
            coordinator.start(checkNotNull(snapshot.startBaseline)) is AndroidQuickSettingsTileStartResult.Accepted,
        )
        assertEquals(
            listOf(7L, 8L),
            requests.map { request -> request.execute.startTunnel.expectedHostStateVersion.generation },
        )
        assertNotEquals(requests[0].mutationRef.logicalId, requests[1].mutationRef.logicalId)
    }

    @Test
    fun `widget profile revision must still match when host admission retries`() {
        val requests = mutableListOf<RequestEnvelope>()
        val snapshot = offSnapshot(7, cursor(1))
        var revision = "shown"
        val starter = startCoordinator(listOf(snapshot), requests) {
            revision = "edited"
            throw hostRace()
        }
        assertEquals(
            AndroidQuickSettingsTileStartResult.NotStartable(snapshot.phase),
            starter.start(checkNotNull(snapshot.startBaseline)) { revision == "shown" },
        )
        assertEquals("profile-a", requests.single().execute.startTunnel.profileId)
    }

    @Test
    fun `durable wake replay keeps the same Start mutation identity`() {
        val requests = mutableListOf<RequestEnvelope>()
        val snapshot = offSnapshot(7, null)
        val coordinator = startCoordinator(
            snapshots = listOf(snapshot),
            requests = requests,
            execute = { throw unavailable() },
        )

        val result = coordinator.start(checkNotNull(snapshot.startBaseline))

        assertTrue(result is AndroidQuickSettingsTileStartResult.Accepted)
        assertEquals(2, requests.size)
        assertEquals(requests[0], requests[1])
    }

    @Test
    fun `missing active Profile never submits a Host Start`() {
        val requests = mutableListOf<RequestEnvelope>()
        val snapshot = offSnapshot(1, null)
        val coordinator = AndroidQuickSettingsTileStartCoordinator(
            snapshots = AndroidQuickSettingsTileActionSnapshotSource { snapshot },
            activeProfile = AndroidQuickSettingsActiveProfileSource { null },
            mutations = AndroidControlV1PlatformHostMutationOperations { request ->
                requests += request
                startResponse()
            },
            clock = { NOW },
            nonceFactory = { NONCE },
            retryWait = {},
        )

        assertEquals(
            AndroidQuickSettingsTileStartResult.NoActiveProfile,
            coordinator.start(checkNotNull(snapshot.startBaseline)),
        )
        assertTrue(requests.isEmpty())
    }

    @Test
    fun `tile Stop reuses the exact target-bound notification admission`() {
        val target = stopTarget(5)
        val stopped = mutableListOf<AndroidVpnNotificationStopTarget>()
        val coordinator = toggleCoordinator(
            snapshot = onSnapshot(target),
            stop = {
                stopped += it
                AndroidVpnNotificationStopResult.Staged("stop-logical-id")
            },
        )

        val result = coordinator.toggle(onSnapshot(target))

        assertEquals(listOf(target), stopped)
        assertEquals(
            AndroidQuickSettingsTileToggleResult.Accepted(
                AndroidQuickSettingsTileDirection.Stop,
                "stop-logical-id",
            ),
            result,
        )
    }

    @Test
    fun `tile Start opens the app instead of staging when VPN permission is absent`() {
        var starts = 0
        val coordinator = toggleCoordinator(
            snapshot = offSnapshot(1, null),
            readiness = AndroidQuickSettingsTileStartReadiness.VpnPermissionRequired,
            start = {
                starts += 1
                AndroidQuickSettingsTileStartResult.Accepted("start", false)
            },
        )

        assertEquals(
            AndroidQuickSettingsTileToggleResult.OpenApp(
                AndroidQuickSettingsTileOpenAppReason.VpnPermissionRequired,
            ),
            coordinator.toggle(offSnapshot(1, null)),
        )
        assertEquals(0, starts)
    }

    @Test
    fun `tile Start opens the app instead of staging when notifications are disabled`() {
        var starts = 0
        val coordinator = toggleCoordinator(
            snapshot = offSnapshot(1, null),
            readiness = AndroidQuickSettingsTileStartReadiness.NotificationPermissionRequired,
            start = {
                starts += 1
                AndroidQuickSettingsTileStartResult.Accepted("start", false)
            },
        )

        assertEquals(
            AndroidQuickSettingsTileToggleResult.OpenApp(
                AndroidQuickSettingsTileOpenAppReason.NotificationPermissionRequired,
            ),
            coordinator.toggle(offSnapshot(1, null)),
        )
        assertEquals(0, starts)
    }

    @Test
    fun `missing active Profile is translated into an actionable App fallback`() {
        val coordinator = toggleCoordinator(
            snapshot = offSnapshot(1, null),
            start = { AndroidQuickSettingsTileStartResult.NoActiveProfile },
        )

        assertEquals(
            AndroidQuickSettingsTileToggleResult.OpenApp(
                AndroidQuickSettingsTileOpenAppReason.NoActiveProfile,
            ),
            coordinator.toggle(offSnapshot(1, null)),
        )
    }

    @Test
    fun `Start failure is translated into an App fallback without a second mutation`() {
        val failure = IllegalStateException("fixture failure")
        var starts = 0
        val coordinator = toggleCoordinator(
            snapshot = offSnapshot(1, null),
            start = {
                starts += 1
                AndroidQuickSettingsTileStartResult.Failed("failed", failure)
            },
        )

        assertEquals(
            AndroidQuickSettingsTileToggleResult.OpenApp(
                AndroidQuickSettingsTileOpenAppReason.ActionFailed,
                failure,
            ),
            coordinator.toggle(offSnapshot(1, null)),
        )
        assertEquals(1, starts)
    }

    @Test
    fun `rapid click during transition performs no second mutation`() {
        var starts = 0
        var stops = 0
        val snapshot = AndroidQuickSettingsTileActionSnapshot(
            AndroidQuickSettingsTilePhase.Starting,
        )
        val coordinator = toggleCoordinator(
            snapshot = snapshot,
            start = {
                starts += 1
                AndroidQuickSettingsTileStartResult.Accepted("start", false)
            },
            stop = {
                stops += 1
                AndroidVpnNotificationStopResult.Staged("stop")
            },
        )

        assertEquals(
            AndroidQuickSettingsTileToggleResult.NoChange(
                AndroidQuickSettingsTilePhase.Starting,
            ),
            coordinator.toggle(snapshot),
        )
        assertEquals(0, starts)
        assertEquals(0, stops)
    }

    @Test
    fun `Authority recovery runs before every tile action`() {
        var recovered = false
        val baseline = offSnapshot(1, null)
        val coordinator = AndroidQuickSettingsTileToggleCoordinator(
            recoverAuthority = { recovered = true },
            snapshots = AndroidQuickSettingsTileActionSnapshotSource {
                assertTrue(recovered)
                baseline
            },
            readiness = AndroidQuickSettingsTileStartReadinessSource {
                AndroidQuickSettingsTileStartReadiness.Ready
            },
            startAction = { AndroidQuickSettingsTileStartResult.Accepted("start", false) },
            stopAction = AndroidQuickSettingsTileStopAction {
                AndroidVpnNotificationStopResult.NoActiveTunnel
            },
        )

        assertTrue(coordinator.toggle(baseline) is AndroidQuickSettingsTileToggleResult.Accepted)
        assertTrue(recovered)
    }

    @Test
    fun `stale tile tap cannot reverse the visible direction or stop a replacement session`() {
        val oldOn = onSnapshot(stopTarget(4))
        val newOn = onSnapshot(stopTarget(5))
        val oldOff = offSnapshot(4, cursor(4))
        val newOff = offSnapshot(5, cursor(5))
        for ((shown, current) in listOf(
            oldOn to newOff,
            oldOff to newOn,
            oldOn to newOn,
            oldOff to newOff,
        )) {
            var starts = 0
            var stops = 0
            val coordinator = toggleCoordinator(
                snapshot = current,
                start = {
                    starts += 1
                    AndroidQuickSettingsTileStartResult.Accepted("unexpected-start", false)
                },
                stop = {
                    stops += 1
                    AndroidVpnNotificationStopResult.Staged("unexpected-stop")
                },
            )
            assertEquals(
                AndroidQuickSettingsTileToggleResult.NoChange(current.phase),
                coordinator.toggle(shown),
            )
            assertEquals(0, starts)
            assertEquals(0, stops)
        }
    }

    @Test
    fun `Start retry stops when the visible stopped owner was replaced`() {
        val shown = offSnapshot(7, cursor(1))
        val requests = mutableListOf<RequestEnvelope>()
        val coordinator = startCoordinator(
            snapshots = listOf(shown, offSnapshot(8, cursor(2))),
            requests = requests,
            execute = { throw hostRace() },
        )
        val result = coordinator.start(checkNotNull(shown.startBaseline))
        assertEquals(1, requests.size)
        assertEquals(AndroidQuickSettingsTileStartResult.NotStartable(AndroidQuickSettingsTilePhase.Off), result)
    }

    private fun startCoordinator(
        snapshots: List<AndroidQuickSettingsTileActionSnapshot>,
        requests: MutableList<RequestEnvelope>,
        execute: (RequestEnvelope) -> ExecuteResponse = { startResponse() },
    ): AndroidQuickSettingsTileStartCoordinator {
        var snapshotIndex = 0
        var nonce = 0
        return AndroidQuickSettingsTileStartCoordinator(
            snapshots = AndroidQuickSettingsTileActionSnapshotSource {
                snapshots[snapshotIndex.coerceAtMost(snapshots.lastIndex)].also {
                    snapshotIndex += 1
                }
            },
            activeProfile = AndroidQuickSettingsActiveProfileSource { "profile-a" },
            mutations = AndroidControlV1PlatformHostMutationOperations { request ->
                requests += request
                execute(request)
            },
            clock = { NOW },
            nonceFactory = {
                nonce += 1
                nonce.toString(16).padStart(32, '0')
            },
            retryWait = {},
        )
    }

    private fun toggleCoordinator(
        snapshot: AndroidQuickSettingsTileActionSnapshot,
        readiness: AndroidQuickSettingsTileStartReadiness =
            AndroidQuickSettingsTileStartReadiness.Ready,
        start: () -> AndroidQuickSettingsTileStartResult = {
            AndroidQuickSettingsTileStartResult.Accepted("start", false)
        },
        stop: (AndroidVpnNotificationStopTarget) -> AndroidVpnNotificationStopResult = {
            AndroidVpnNotificationStopResult.NoActiveTunnel
        },
    ) = AndroidQuickSettingsTileToggleCoordinator(
        recoverAuthority = {},
        snapshots = AndroidQuickSettingsTileActionSnapshotSource { snapshot },
        readiness = AndroidQuickSettingsTileStartReadinessSource { readiness },
        startAction = { start() },
        stopAction = AndroidQuickSettingsTileStopAction(stop),
    )

    private fun offSnapshot(
        hostGeneration: Long,
        stopped: AndroidTunnelSessionCursor?,
    ) = AndroidQuickSettingsTileActionSnapshot(
        phase = AndroidQuickSettingsTilePhase.Off,
        startBaseline = AndroidQuickSettingsTileStartBaseline(
            hostStateVersion = AndroidHostStateVersion(HOST_LINEAGE, hostGeneration),
            expectedTunnel = stopped,
            smartRouting = true,
            dedupeFloorUnixMs = 1,
        ),
    )

    private fun onSnapshot(
        target: AndroidVpnNotificationStopTarget,
    ) = AndroidQuickSettingsTileActionSnapshot(
        phase = AndroidQuickSettingsTilePhase.On,
        stopTarget = target,
    )

    private fun profileResponse(activeID: String): ExecuteResponse = ExecuteResponse.newBuilder()
        .setListProfiles(
            ListProfilesResponse.newBuilder()
                .setActiveProfileId(activeID)
                .addProfiles(profile(activeID, active = true))
                .setStateVersion(coreVersion()),
        )
        .build()

    private fun profile(id: String, active: Boolean): ProfileSummary = ProfileSummary.newBuilder()
        .setId(id)
        .setSourceName("fixture.yaml")
        .setEngine("mihomo")
        .setConfigHash("sha256:${"a".repeat(64)}")
        .setContentSha256("sha256:${"b".repeat(64)}")
        .setContentSizeBytes(1)
        .setImportedUnixSeconds(1)
        .setUpdatedUnixSeconds(1)
        .setActive(active)
        .build()

    private fun coreVersion(): StateVersion = StateVersion.newBuilder()
        .setLineage("s1:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")
        .setGeneration(1)
        .build()

    private fun startResponse(
        state: MutationState = MutationState.MUTATION_STATE_RUNNING,
    ): ExecuteResponse = ExecuteResponse.newBuilder()
        .setStartTunnel(
            StartTunnelResponse.newBuilder()
                .setCommand(HostCommandReceipt.newBuilder().setState(state)),
        )
        .build()

    private fun hostRace() = AndroidControlV1OperationException(
        code = ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
        origin = ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
        message = "Host advanced",
        retryable = false,
        violations = listOf(
            FieldViolation.newBuilder()
                .setField("execute.start_tunnel.expected_host_state_version")
                .setDescription("advanced")
                .build(),
        ),
    )

    private fun unavailable() = AndroidControlV1OperationException(
        code = ErrorCode.ERROR_CODE_UNAVAILABLE,
        origin = ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
        message = "durable wake failed",
        retryable = true,
    )

    private fun cursor(generation: Long) = AndroidTunnelSessionCursor(
        ref = AndroidTunnelSessionRef(
            generation.toString(16).padStart(64, '0'),
            generation,
        ),
        revision = generation + 10,
        updatedUnixMs = generation + 20,
    )

    private fun stopTarget(generation: Long) = AndroidVpnNotificationStopTarget.derive(
        HOST_LINEAGE,
        cursor(generation).ref,
    )

    private companion object {
        const val NOW = 10_000L
        const val NONCE = "00000000000000000000000000000001"
        const val HOST_LINEAGE = "h1:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
    }
}
