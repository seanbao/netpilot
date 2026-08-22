package app.netpilot.android

import app.netpilot.contract.v1.MutationState
import app.netpilot.contract.v1.Operation
import app.netpilot.contract.v1.HostSnapshotResponse
import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidControlV1HostSnapshotProviderTest {
    @Test
    fun `durable remains vN when vN plus one commits before runtime sampling completes`() {
        val command = record(
            nonce = 1,
            operation = AndroidHostCommandOperation.UpdateUiPreferences,
            state = AndroidHostCommandState.Reserved,
        )
        val current = authority(VERSION_N, listOf(command), preferencesGeneration = 1)
        val next = authority(VERSION_N1, listOf(command), preferencesGeneration = 2)
        val store = MutableStore(current)
        val repository = AndroidPlatformStateRepository(store)
        val runtimeEntered = CountDownLatch(1)
        val releaseRuntime = CountDownLatch(1)
        val provider = AndroidRepositoryControlV1HostSnapshotProvider(
            repository = repository,
            runtimeTunnelStatus = {
                runtimeEntered.countDown()
                check(releaseRuntime.await(5, TimeUnit.SECONDS)) {
                    "timed out waiting to release runtime observation"
                }
                tunnelRuntimeFixture(observedUnixMs = NOW + 1)
            },
            nativeRuntimeConfirmed = { error("no durable session") },
            clock = { NOW },
        )
        val executor = Executors.newSingleThreadExecutor()

        try {
            val responseFuture = executor.submit<HostSnapshotResponse> { provider.hostSnapshot() }
            assertTrue(runtimeEntered.await(2, TimeUnit.SECONDS))
            repository.commit(authorityCommit(current, next))
            releaseRuntime.countDown()

            val response = responseFuture.get(2, TimeUnit.SECONDS)
            val durable = response.durable
            assertEquals(VERSION_N.lineage, durable.hostStateVersion.lineage)
            assertEquals(VERSION_N.generation, durable.hostStateVersion.generation)
            assertEquals(durable.hostStateVersion, durable.tunnelLifecycle.hostStateVersion)
            assertEquals(1, durable.nonterminalPublicCommandsCount)
            assertEquals(
                durable.hostStateVersion,
                durable.nonterminalPublicCommandsList.single().hostStateVersion,
            )
            assertEquals(1, durable.preferences.generation)
            assertEquals(VERSION_N1, repository.hostSnapshotProjection().control.hostStateVersion)
            assertEquals(NOW + 1, response.runtime.observedUnixMs)
        } finally {
            releaseRuntime.countDown()
            executor.shutdownNow()
        }
    }

    @Test
    fun `snapshot filters terminal internal and expired commands then sorts live public commands`() {
        val sameCreated = NOW - 100
        val tieFirst = record(
            nonce = 0x10,
            created = sameCreated,
            operation = AndroidHostCommandOperation.UpdateUiPreferences,
            state = AndroidHostCommandState.Reserved,
        )
        val tieSecond = record(
            nonce = 0x20,
            created = sameCreated,
            operation = AndroidHostCommandOperation.ApplyTunnelPreferences,
            state = AndroidHostCommandState.Running,
        )
        val newest = record(
            nonce = 0x30,
            created = NOW - 10,
            operation = AndroidHostCommandOperation.RecoverTunnelSession,
            state = AndroidHostCommandState.Unknown,
        )
        val olderStop = record(
            nonce = 0x40,
            created = NOW - 200,
            operation = AndroidHostCommandOperation.StopTunnel,
            state = AndroidHostCommandState.Reserved,
        )
        val olderStart = record(
            nonce = 0x50,
            created = NOW - 300,
            operation = AndroidHostCommandOperation.StartTunnel,
            state = AndroidHostCommandState.Running,
        )
        val expired = record(
            nonce = 0x60,
            created = NOW - 2_000,
            expires = NOW - 1_000,
            operation = AndroidHostCommandOperation.UpdateUiPreferences,
            state = AndroidHostCommandState.Reserved,
        )
        val terminal = record(
            nonce = 0x70,
            operation = AndroidHostCommandOperation.UpdateUiPreferences,
            state = AndroidHostCommandState.Committed,
        )
        val internal = record(
            nonce = 0x80,
            operation = AndroidHostCommandOperation.RestoreNativeRuntime,
            state = AndroidHostCommandState.Running,
        )
        val provider = provider(
            projection(
                listOf(tieSecond, expired, internal, olderStart, terminal, newest, tieFirst, olderStop),
            ),
        )

        val response = provider.hostSnapshot()
        val durable = response.durable
        val commands = durable.nonterminalPublicCommandsList

        assertEquals(
            listOf(newest, tieFirst, tieSecond, olderStop, olderStart).map { it.ref.logicalID },
            commands.map { it.ref.logicalId },
        )
        assertEquals(
            setOf(
                Operation.OPERATION_UPDATE_UI_PREFERENCES,
                Operation.OPERATION_APPLY_TUNNEL_PREFERENCES,
                Operation.OPERATION_START_TUNNEL,
                Operation.OPERATION_STOP_TUNNEL,
                Operation.OPERATION_RECOVER_TUNNEL_SESSION,
            ),
            commands.map { it.ref.operation }.toSet(),
        )
        assertEquals(
            setOf(
                MutationState.MUTATION_STATE_RESERVED,
                MutationState.MUTATION_STATE_RUNNING,
                MutationState.MUTATION_STATE_UNKNOWN,
            ),
            commands.map { it.state }.toSet(),
        )
        assertEquals(FLOOR, durable.dedupeFloorUnixMs)
        assertEquals(NOW, durable.capturedUnixMs)
        assertEquals(durable.hostStateVersion, durable.tunnelLifecycle.hostStateVersion)
        assertTrue(response.hasRuntime())
    }

    @Test
    fun `maximum inventory is complete and remains below the two MiB response limit`() {
        val records = (1..256).map { index ->
            record(
                nonce = index,
                created = NOW - index,
                operation = AndroidHostCommandOperation.UpdateUiPreferences,
                state = AndroidHostCommandState.Reserved,
            )
        }

        val response = provider(projection(records)).hostSnapshot()

        assertEquals(records.size, response.durable.nonterminalPublicCommandsCount)
        assertEquals(
            records.sortedByDescending { it.createdUnixMs }.map { it.ref.logicalID },
            response.durable.nonterminalPublicCommandsList.map { it.ref.logicalId },
        )
        assertTrue(response.serializedSize <= AndroidControlV1Dispatcher.MAX_RESPONSE_BYTES)
    }

    @Test
    fun `inventory above 256 fails closed before runtime instead of truncating`() {
        val runtimeCalls = AtomicInteger()
        val records = (1..257).map { index ->
            record(
                nonce = index,
                created = NOW - index,
                operation = AndroidHostCommandOperation.UpdateUiPreferences,
                state = AndroidHostCommandState.Reserved,
            )
        }
        val provider = provider(projection(records), runtimeCalls = runtimeCalls)

        val failure = assertThrows(AndroidControlV1ProviderDataException::class.java) {
            provider.hostSnapshot()
        }

        assertEquals("get_host_snapshot.durable.nonterminal_public_commands", failure.field)
        assertEquals(0, runtimeCalls.get())
    }

    @Test
    fun `dedupe floor and capture time must both be positive`() {
        val invalidFloor = provider(projection(emptyList(), floor = 0))
        val floorFailure = assertThrows(AndroidControlV1ProviderDataException::class.java) {
            invalidFloor.hostSnapshot()
        }
        assertEquals("get_host_snapshot.durable.dedupe_floor_unix_ms", floorFailure.field)

        val invalidClock = provider(projection(emptyList()), clock = { 0 })
        val clockFailure = assertThrows(AndroidControlV1ProviderDataException::class.java) {
            invalidClock.hostSnapshot()
        }
        assertEquals("get_host_snapshot.durable.captured_unix_ms", clockFailure.field)
    }

    private fun provider(
        projection: AndroidPlatformHostSnapshotProjection,
        runtimeCalls: AtomicInteger = AtomicInteger(),
        clock: () -> Long = { NOW },
    ) = AndroidRepositoryControlV1HostSnapshotProvider(
        durableSource = { projection },
        runtimeTunnelStatus = {
            runtimeCalls.incrementAndGet()
            tunnelRuntimeFixture(observedUnixMs = NOW + 1)
        },
        nativeRuntimeConfirmed = { false },
        clock = clock,
    )

    private fun projection(
        commands: List<AndroidHostCommandRecord>,
        floor: Long = FLOOR,
        version: AndroidHostStateVersion = VERSION_N,
    ) = AndroidPlatformHostSnapshotProjection(
        control = AndroidPlatformControlStateSnapshot(
            hostStateVersion = version,
            preferences = AndroidPlatformPreferences("zh-CN", smartRouting = true, generation = 1),
            tunnelSession = null,
            corruptTunnelSnapshot = null,
            artifactLifecycle = AndroidTunnelArtifactLifecycle.empty()
                .toControlArtifactLifecycleSnapshot(),
            reservedStopPending = false,
        ),
        commands = commands,
        dedupeFloorUnixMs = floor,
    )

    private fun authority(
        version: AndroidHostStateVersion,
        commands: List<AndroidHostCommandRecord>,
        preferencesGeneration: Long,
    ): AndroidPlatformStateAuthority {
        val commandMap = commands.associateBy { it.ref.logicalID }
        return AndroidPlatformStateAuthority(
            host = AndroidHostDurableAggregate(
                version = version,
                commands = commandMap,
                effectHistories = commandMap.mapValues { emptyList<AndroidHostCommandEffect>() },
                lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(null, null),
                artifactLifecycle = AndroidTunnelArtifactLifecycle.empty(),
                tunnelPhase = null,
                dedupeFloorUnixMs = FLOOR,
            ),
            tunnelSession = null,
            corruptTunnelSnapshot = null,
            preferences = AndroidPlatformPreferences(
                "zh-CN",
                smartRouting = true,
                generation = preferencesGeneration,
            ),
            permissionRequests = emptyList(),
            dedupeFloorUnixMs = FLOOR,
        )
    }

    private fun authorityCommit(
        current: AndroidPlatformStateAuthority,
        next: AndroidPlatformStateAuthority,
    ) = AndroidPlatformStateAuthorityCommit(
        expectedHostStateVersion = current.hostStateVersion,
        expectedArtifactFence = AndroidTunnelArtifactLifecycle.ownerFence(
            current.host.artifactLifecycle,
        ),
        authority = next,
    )

    private fun record(
        nonce: Int,
        created: Long = NOW - 100,
        expires: Long = NOW + DAY,
        operation: AndroidHostCommandOperation,
        state: AndroidHostCommandState,
    ): AndroidHostCommandRecord {
        val updated = if (state.terminal) created + 1 else created
        return AndroidHostCommandRecord(
            ref = AndroidHostCommandRef(
                logicalID = "m1:$created:$expires:${nonce.toString(16).padStart(32, '0')}",
                operation = operation,
                payloadFingerprint = PAYLOAD_FINGERPRINT,
                createdUnixMs = created,
                expiresUnixMs = expires,
            ),
            canonicalPayload = "{}",
            phase = when {
                state.terminal -> AndroidHostCommandPhase.Settled
                state == AndroidHostCommandState.Reserved -> AndroidHostCommandPhase.Preparing
                else -> AndroidHostCommandPhase.Dispatched
            },
            state = state,
            createdUnixMs = created,
            updatedUnixMs = updated,
            terminalUnixMs = updated.takeIf { state.terminal },
            resultJSON = "{}".takeIf { state == AndroidHostCommandState.Committed },
        )
    }

    private class MutableStore(
        @Volatile private var authority: AndroidPlatformStateAuthority,
    ) : AndroidPlatformStateStore {
        override fun load(): AndroidPlatformStateAuthority = authority

        override fun installIfAbsent(
            initial: AndroidPlatformStateAuthorityInstall,
        ): AndroidPlatformStateInstallResult = error("already installed")

        @Synchronized
        override fun commit(
            candidate: AndroidPlatformStateAuthorityCommit,
        ): AndroidPlatformStateCommitResult {
            if (authority.hostStateVersion != candidate.expectedHostStateVersion) {
                return AndroidPlatformStateCommitResult.Conflict(authority.hostStateVersion)
            }
            authority = candidate.authority
            return AndroidPlatformStateCommitResult.Committed(authority.hostStateVersion)
        }

        override fun readArtifact(identity: AndroidTunnelArtifactContentIdentity): ByteArray? = null

        override fun commitPermissionResult(
            expectedHostStateVersion: AndroidHostStateVersion,
            requestCode: Int,
            expectedSessionRef: AndroidTunnelSessionRef,
            expectedRequestedUnixMs: Long,
            granted: Boolean,
        ): AndroidPlatformPermissionResultCommitResult = error("unused")

        override fun close() = Unit
    }

    private companion object {
        const val NOW = 1_735_689_600_000L
        const val DAY = 24L * 60 * 60 * 1_000
        const val FLOOR = NOW - 10_000
        const val PAYLOAD_FINGERPRINT =
            "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
        val VERSION_N = AndroidHostStateVersion("h1:${"1".repeat(32)}", 10)
        val VERSION_N1 = AndroidHostStateVersion(VERSION_N.lineage, 11)
    }
}
