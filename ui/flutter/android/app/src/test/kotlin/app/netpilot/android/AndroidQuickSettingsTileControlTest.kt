package app.netpilot.android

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
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidQuickSettingsTileControlTest {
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
        val coordinator = startCoordinator(
            snapshots = listOf(offSnapshot(3, stopped)),
            requests = requests,
        )

        val result = coordinator.start()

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
        val result = startCoordinator(
            snapshots = listOf(offSnapshot(1, null)),
            requests = requests,
        ).start()

        assertTrue(result is AndroidQuickSettingsTileStartResult.Accepted)
        assertTrue(requests.single().execute.startTunnel.expectedTunnel.absent)
    }

    @Test
    fun `Host admission race refreshes baseline without reusing mutation identity`() {
        val requests = mutableListOf<RequestEnvelope>()
        var calls = 0
        val coordinator = startCoordinator(
            snapshots = listOf(offSnapshot(7, cursor(1)), offSnapshot(8, cursor(2))),
            requests = requests,
            execute = {
                calls += 1
                if (calls == 1) throw hostRace()
                startResponse()
            },
        )

        assertTrue(coordinator.start() is AndroidQuickSettingsTileStartResult.Accepted)
        assertEquals(
            listOf(7L, 8L),
            requests.map { request -> request.execute.startTunnel.expectedHostStateVersion.generation },
        )
        assertNotEquals(requests[0].mutationRef.logicalId, requests[1].mutationRef.logicalId)
    }

    @Test
    fun `durable wake replay keeps the same Start mutation identity`() {
        val requests = mutableListOf<RequestEnvelope>()
        val coordinator = startCoordinator(
            snapshots = listOf(offSnapshot(7, null)),
            requests = requests,
            execute = { throw unavailable() },
        )

        val result = coordinator.start()

        assertTrue(result is AndroidQuickSettingsTileStartResult.Accepted)
        assertEquals(2, requests.size)
        assertEquals(requests[0], requests[1])
    }

    @Test
    fun `missing active Profile never submits a Host Start`() {
        val requests = mutableListOf<RequestEnvelope>()
        val coordinator = AndroidQuickSettingsTileStartCoordinator(
            snapshots = AndroidQuickSettingsTileActionSnapshotSource { offSnapshot(1, null) },
            activeProfile = AndroidQuickSettingsActiveProfileSource { null },
            mutations = AndroidControlV1PlatformHostMutationOperations { request ->
                requests += request
                startResponse()
            },
            clock = { NOW },
            nonceFactory = { NONCE },
            retryWait = {},
        )

        assertEquals(AndroidQuickSettingsTileStartResult.NoActiveProfile, coordinator.start())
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

        val result = coordinator.toggle()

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
            coordinator.toggle(),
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
            coordinator.toggle(),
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
            coordinator.toggle(),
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
            coordinator.toggle(),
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
            coordinator.toggle(),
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

        assertTrue(coordinator.toggle() is AndroidQuickSettingsTileToggleResult.Accepted)
        assertTrue(recovered)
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
        startAction = start,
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
