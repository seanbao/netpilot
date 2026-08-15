package app.netpilot.android

import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.ErrorOrigin
import app.netpilot.contract.v1.ExecuteResponse
import app.netpilot.contract.v1.FieldViolation
import app.netpilot.contract.v1.HostCommandReceipt
import app.netpilot.contract.v1.MutationState
import app.netpilot.contract.v1.RequestEnvelope
import app.netpilot.contract.v1.StopTunnelResponse
import app.netpilot.contract.v1.TunnelStopReason
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidVpnNotificationStopTest {
    @Test
    fun `terminal owner-free Stop is reported as committed rather than retained work`() {
        val requests = mutableListOf<RequestEnvelope>()
        val current = cursor(1)
        val coordinator = coordinator(
            snapshots = listOf(authority(3, current)),
            requests = requests,
            execute = { stopResponse(MutationState.MUTATION_STATE_COMMITTED) },
        )

        val result = coordinator.stopTarget(stopTarget(current))

        val committed = result as AndroidVpnNotificationStopResult.Committed
        assertEquals(requests.single().mutationRef.logicalId, committed.logicalID)
    }

    @Test
    fun `system revoke stages a recovery Stop rather than impersonating a user action`() {
        val requests = mutableListOf<RequestEnvelope>()
        val current = cursor(1)
        val coordinator = AndroidVpnNotificationStopCoordinator(
            authority = AndroidVpnNotificationStopAuthoritySource { authority(3, current) },
            mutations = AndroidControlV1PlatformHostMutationOperations { request ->
                requests += request
                stopResponse(MutationState.MUTATION_STATE_RUNNING)
            },
            reason = TunnelStopReason.TUNNEL_STOP_REASON_RECOVERY,
            clock = { 10_000L },
            nonceFactory = { "00000000000000000000000000000001" },
            retryWait = {},
        )

        assertTrue(
            coordinator.stopTarget(stopTarget(current)) is AndroidVpnNotificationStopResult.Staged,
        )
        assertEquals(
            TunnelStopReason.TUNNEL_STOP_REASON_RECOVERY,
            requests.single().execute.stopTunnel.reason,
        )
    }

    @Test
    fun `unspecified mutation response fails closed instead of retaining foreground work`() {
        val requests = mutableListOf<RequestEnvelope>()
        val current = cursor(1)
        val result = coordinator(
            snapshots = listOf(authority(3, current)),
            requests = requests,
            execute = { ExecuteResponse.getDefaultInstance() },
        ).stopTarget(stopTarget(current))

        assertTrue(result is AndroidVpnNotificationStopResult.Failed)
    }

    @Test
    fun `receiver contract accepts only the explicit target-bound broadcast`() {
        val target = stopTarget(cursor(1))
        val exact = AndroidVpnNotificationStopIntentContract.encode(target)

        assertEquals(target, AndroidVpnNotificationStopIntentContract.decode(exact))
        listOf(
            exact.copy(action = null),
            exact.copy(action = "app.netpilot.android.STOP"),
            exact.copy(componentPackage = "other.package"),
            exact.copy(componentClass = "other.Receiver"),
            exact.copy(data = null),
            exact.copy(data = exact.data?.replace("nst1:", "nst2:")),
            exact.copy(extras = setOf("session", "claim")),
        ).forEach { altered ->
            assertEquals(null, AndroidVpnNotificationStopIntentContract.decode(altered))
        }
    }

    @Test
    fun `A and B actions have stable distinct identities across logical tunnel replacement`() {
        val tunnelA = cursor(1)
        val tunnelB = cursor(2)
        val targetA = stopTarget(tunnelA)
        val targetB = stopTarget(tunnelB)

        assertEquals(targetA, stopTarget(tunnelA.copy(revision = 99, updatedUnixMs = 100)))
        assertNotEquals(targetA, targetB)

        val actionA = AndroidVpnNotificationStopIntentContract.encode(targetA)
        val actionB = AndroidVpnNotificationStopIntentContract.encode(targetB)
        assertNotEquals(actionA.data, actionB.data)
        assertEquals(targetA, AndroidVpnNotificationStopIntentContract.decode(actionA))
        assertEquals(targetB, AndroidVpnNotificationStopIntentContract.decode(actionB))
    }

    @Test
    fun `fresh Authority read rejects stale A before mutation and admits exact B`() {
        val requests = mutableListOf<RequestEnvelope>()
        val tunnelA = cursor(1)
        val tunnelB = cursor(2)
        val coordinator = coordinator(
            snapshots = listOf(authority(2, tunnelB)),
            requests = requests,
        )

        assertEquals(
            AndroidVpnNotificationStopResult.Superseded,
            coordinator.stopTarget(stopTarget(tunnelA)),
        )
        assertTrue(requests.isEmpty())

        assertTrue(coordinator.stopTarget(stopTarget(tunnelB)) is AndroidVpnNotificationStopResult.Staged)
        val admitted = requests.single().execute.stopTunnel.expectedTunnel
        assertEquals(tunnelB.ref.token, admitted.ref.opaqueId)
        assertEquals(tunnelB.ref.generation, admitted.ref.generation)
    }

    @Test
    fun `recovered Host lineage cannot inherit an old notification action`() {
        val requests = mutableListOf<RequestEnvelope>()
        val tunnel = cursor(3)
        val recoveredLineage = "h1:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
        val coordinator = coordinator(
            snapshots = listOf(authority(1, tunnel, hostLineage = recoveredLineage)),
            requests = requests,
        )

        assertEquals(
            AndroidVpnNotificationStopResult.Superseded,
            coordinator.stopTarget(stopTarget(tunnel)),
        )
        assertTrue(requests.isEmpty())
        assertNotEquals(
            stopTarget(tunnel),
            AndroidVpnNotificationStopTarget.derive(recoveredLineage, tunnel.ref),
        )
    }

    @Test
    fun `active Authority stages one exact typed user Stop`() {
        val requests = mutableListOf<RequestEnvelope>()
        val target = cursor(1)
        val coordinator = coordinator(
            snapshots = listOf(authority(3, target)),
            requests = requests,
        )

        val result = coordinator.stopTarget(stopTarget(target))

        assertTrue(result is AndroidVpnNotificationStopResult.Staged)
        val request = requests.single()
        assertEquals("notification-stop-00000000000000000000000000000001", request.requestId)
        assertEquals(
            app.netpilot.contract.v1.Operation.OPERATION_STOP_TUNNEL,
            request.mutationRef.operation,
        )
        assertTrue(request.mutationRef.logicalId.matches(Regex("m1:10000:310000:[0-9a-f]{32}")))
        assertEquals(3, request.execute.stopTunnel.expectedHostStateVersion.generation)
        assertEquals(target.ref.token, request.execute.stopTunnel.expectedTunnel.ref.opaqueId)
        assertEquals(target.ref.generation, request.execute.stopTunnel.expectedTunnel.ref.generation)
        assertEquals(target.revision, request.execute.stopTunnel.expectedTunnel.revision)
        assertEquals(target.updatedUnixMs, request.execute.stopTunnel.expectedTunnel.updatedUnixMs)
        assertEquals(TunnelStopReason.TUNNEL_STOP_REASON_USER, request.execute.stopTunnel.reason)
        assertEquals(
            AndroidControlV1HostCommandCanonicalizer.canonicalize(request.execute).fingerprint,
            request.mutationRef.payloadFingerprint,
        )
    }

    @Test
    fun `Host version race refreshes only while the exact tunnel remains current`() {
        val requests = mutableListOf<RequestEnvelope>()
        var calls = 0
        val target = cursor(4)
        val reloaded = target.copy(revision = target.revision + 1, updatedUnixMs = target.updatedUnixMs + 1)
        val coordinator = coordinator(
            snapshots = listOf(authority(10, target), authority(11, reloaded)),
            requests = requests,
            execute = {
                calls += 1
                if (calls == 1) throw conflict()
                stopResponse(MutationState.MUTATION_STATE_RUNNING)
            },
        )

        val result = coordinator.stopTarget(stopTarget(target))

        assertTrue(result is AndroidVpnNotificationStopResult.Staged)
        assertEquals(listOf(10L, 11L), requests.map { it.execute.stopTunnel.expectedHostStateVersion.generation })
        assertEquals(listOf(target.revision, reloaded.revision), requests.map { it.execute.stopTunnel.expectedTunnel.revision })
        assertNotEquals(requests[0].mutationRef.logicalId, requests[1].mutationRef.logicalId)
    }

    @Test
    fun `Host race cannot transfer an old notification click to a newer tunnel`() {
        val requests = mutableListOf<RequestEnvelope>()
        val old = cursor(5)
        val coordinator = coordinator(
            snapshots = listOf(authority(20, old), authority(21, cursor(6))),
            requests = requests,
            execute = { throw conflict() },
        )

        assertEquals(
            AndroidVpnNotificationStopResult.Superseded,
            coordinator.stopTarget(stopTarget(old)),
        )
        assertEquals(1, requests.size)
    }

    @Test
    fun `retained pure Restore target rebinds only to the exact current cursor`() {
        val requests = mutableListOf<RequestEnvelope>()
        val predecessor = cursor(5)
        val current = cursor(6)
        val coordinator = coordinator(
            snapshots = listOf(
                authority(
                    generation = 21,
                    cursor = current,
                    restoreRebindTargets = setOf(stopTarget(predecessor)),
                ),
            ),
            requests = requests,
        )

        assertTrue(
            coordinator.stopTarget(stopTarget(predecessor)) is
                AndroidVpnNotificationStopResult.Staged,
        )
        val admitted = requests.single().execute.stopTunnel.expectedTunnel
        assertEquals(current.ref.token, admitted.ref.opaqueId)
        assertEquals(current.ref.generation, admitted.ref.generation)
        assertEquals(current.revision, admitted.revision)
        assertEquals(current.updatedUnixMs, admitted.updatedUnixMs)
    }

    @Test
    fun `conflict refresh follows newly retained Restore successors without reusing a stale cursor`() {
        val requests = mutableListOf<RequestEnvelope>()
        var calls = 0
        val first = cursor(5)
        val second = cursor(6)
        val third = cursor(7)
        val coordinator = coordinator(
            snapshots = listOf(
                authority(20, first),
                authority(
                    generation = 21,
                    cursor = second,
                    restoreRebindTargets = setOf(stopTarget(first)),
                ),
                authority(
                    generation = 22,
                    cursor = third,
                    restoreRebindTargets = setOf(stopTarget(first), stopTarget(second)),
                ),
            ),
            requests = requests,
            execute = {
                calls += 1
                if (calls < 3) throw conflict()
                stopResponse(MutationState.MUTATION_STATE_RUNNING)
            },
        )

        assertTrue(
            coordinator.stopTarget(stopTarget(first)) is AndroidVpnNotificationStopResult.Staged,
        )
        assertEquals(
            listOf(first, second, third).map { it.ref.token },
            requests.map { it.execute.stopTunnel.expectedTunnel.ref.opaqueId },
        )
        assertEquals(
            listOf(first, second, third).map { it.ref.generation },
            requests.map { it.execute.stopTunnel.expectedTunnel.ref.generation },
        )
    }

    @Test
    fun `missing pending stopped or corrupt tunnel is a no-op`() {
        listOf(
            authority(1, null, phase = null),
            authority(1, cursor(1), phase = AndroidTunnelSessionPhase.PendingPermission),
            authority(1, cursor(1), phase = AndroidTunnelSessionPhase.Stopped),
            authority(1, cursor(1), corrupt = true),
        ).forEach { snapshot ->
            val requests = mutableListOf<RequestEnvelope>()
            assertEquals(
                AndroidVpnNotificationStopResult.NoActiveTunnel,
                coordinator(listOf(snapshot), requests).stopTarget(stopTarget(cursor(1))),
            )
            assertTrue(requests.isEmpty())
        }
    }

    @Test
    fun `post-commit wake failure replays the exact identity then defers to process recovery`() {
        val requests = mutableListOf<RequestEnvelope>()
        val coordinator = coordinator(
            snapshots = listOf(authority(8, cursor(8))),
            requests = requests,
            execute = { throw unavailable() },
        )

        val result = coordinator.stopTarget(stopTarget(cursor(8)))

        assertTrue(result is AndroidVpnNotificationStopResult.DurableWakeDeferred)
        assertEquals(2, requests.size)
        assertEquals(requests[0], requests[1])
        assertEquals(
            requests[0].mutationRef.logicalId,
            (result as AndroidVpnNotificationStopResult.DurableWakeDeferred).logicalID,
        )
    }

    @Test
    fun `expired execution permit prevents durable wake replay`() {
        val requests = mutableListOf<RequestEnvelope>()
        var permitted = true
        val coordinator = coordinator(
            snapshots = listOf(authority(8, cursor(8))),
            requests = requests,
            execute = {
                permitted = false
                throw unavailable()
            },
        )

        val result = coordinator.stopTarget(
            stopTarget(cursor(8)),
            AndroidVpnNotificationStopExecutionPermit { permitted },
        )

        assertEquals(AndroidVpnNotificationStopResult.Cancelled, result)
        assertEquals(1, requests.size)
    }

    @Test
    fun `expired execution permit prevents conflict wait and Authority refresh`() {
        val requests = mutableListOf<RequestEnvelope>()
        var permitted = true
        var snapshots = 0
        var waits = 0
        val target = cursor(4)
        val coordinator = AndroidVpnNotificationStopCoordinator(
            authority = AndroidVpnNotificationStopAuthoritySource {
                snapshots += 1
                authority(snapshots.toLong(), target)
            },
            mutations = AndroidControlV1PlatformHostMutationOperations { request ->
                requests += request
                permitted = false
                throw conflict()
            },
            clock = { 10_000L },
            nonceFactory = { "00000000000000000000000000000001" },
            retryWait = { waits += 1 },
        )

        val result = coordinator.stopTarget(
            stopTarget(target),
            AndroidVpnNotificationStopExecutionPermit { permitted },
        )

        assertEquals(AndroidVpnNotificationStopResult.Cancelled, result)
        assertEquals(1, snapshots)
        assertEquals(1, requests.size)
        assertEquals(0, waits)
    }

    @Test
    fun `cancelled execution permit performs no Authority read or mutation`() {
        val requests = mutableListOf<RequestEnvelope>()
        var snapshots = 0
        val coordinator = AndroidVpnNotificationStopCoordinator(
            authority = AndroidVpnNotificationStopAuthoritySource {
                snapshots += 1
                authority(1, cursor(1))
            },
            mutations = AndroidControlV1PlatformHostMutationOperations { request ->
                requests += request
                stopResponse(MutationState.MUTATION_STATE_RUNNING)
            },
        )

        assertEquals(
            AndroidVpnNotificationStopResult.Cancelled,
            coordinator.stopTarget(
                stopTarget(cursor(1)),
                AndroidVpnNotificationStopExecutionPermit { false },
            ),
        )
        assertEquals(0, snapshots)
        assertTrue(requests.isEmpty())
    }

    private fun coordinator(
        snapshots: List<AndroidVpnNotificationStopAuthority>,
        requests: MutableList<RequestEnvelope>,
        execute: (RequestEnvelope) -> ExecuteResponse = {
            stopResponse(MutationState.MUTATION_STATE_RUNNING)
        },
    ): AndroidVpnNotificationStopCoordinator {
        var snapshotIndex = 0
        var nonce = 0
        return AndroidVpnNotificationStopCoordinator(
            authority = AndroidVpnNotificationStopAuthoritySource {
                snapshots[snapshotIndex.coerceAtMost(snapshots.lastIndex)].also {
                    snapshotIndex += 1
                }
            },
            mutations = AndroidControlV1PlatformHostMutationOperations { request ->
                requests += request
                execute(request)
            },
            clock = { 10_000L },
            nonceFactory = {
                nonce += 1
                nonce.toString(16).padStart(32, '0')
            },
            retryWait = {},
        )
    }

    private fun authority(
        generation: Long,
        cursor: AndroidTunnelSessionCursor?,
        phase: AndroidTunnelSessionPhase? = if (cursor == null) null else AndroidTunnelSessionPhase.Active,
        corrupt: Boolean = false,
        hostLineage: String = HOST_LINEAGE,
        restoreRebindTargets: Set<AndroidVpnNotificationStopTarget> = emptySet(),
    ) = AndroidVpnNotificationStopAuthority(
        hostStateVersion = AndroidHostStateVersion(hostLineage, generation),
        tunnel = cursor,
        tunnelPhase = phase,
        corruptTunnelSnapshotPresent = corrupt,
        dedupeFloorUnixMs = 1,
        restoreRebindTargets = restoreRebindTargets,
    )

    private fun cursor(generation: Long) = AndroidTunnelSessionCursor(
        ref = AndroidTunnelSessionRef(generation.toString(16).padStart(64, '0'), generation),
        revision = generation + 10,
        updatedUnixMs = generation + 20,
    )

    private fun stopTarget(cursor: AndroidTunnelSessionCursor) =
        AndroidVpnNotificationStopTarget.derive(HOST_LINEAGE, cursor.ref)

    private fun stopResponse(state: MutationState): ExecuteResponse =
        ExecuteResponse.newBuilder()
            .setStopTunnel(
                StopTunnelResponse.newBuilder()
                    .setCommand(HostCommandReceipt.newBuilder().setState(state)),
            )
            .build()

    private fun conflict() = AndroidControlV1OperationException(
        code = ErrorCode.ERROR_CODE_CONFLICT,
        origin = ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
        message = "lost CAS",
        retryable = true,
        violations = listOf(
            FieldViolation.newBuilder()
                .setField("execute.stop_tunnel.expected_host_state_version")
                .setDescription("advanced")
                .build(),
        ),
    )

    private fun unavailable() = AndroidControlV1OperationException(
        code = ErrorCode.ERROR_CODE_UNAVAILABLE,
        origin = ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
        message = "wake rejected",
        retryable = true,
    )

    private companion object {
        const val HOST_LINEAGE = "h1:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
    }
}
