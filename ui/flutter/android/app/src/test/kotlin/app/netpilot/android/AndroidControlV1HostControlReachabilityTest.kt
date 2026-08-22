package app.netpilot.android

import app.netpilot.contract.v1.*
import java.util.concurrent.CompletableFuture
import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidControlV1HostControlReachabilityTest {
    @Test
    fun `Stop and exact authority reads remain reachable behind a blocked full provider queue`() {
        val entered = CountDownLatch(1)
        val release = CountDownLatch(1)
        val fixture = Fixture(notification = {
            entered.countDown()
            check(release.await(5, TimeUnit.SECONDS))
        })
        val coordinator = AndroidControlV1HostCoordinator(fixture.dispatcher, nowMs = { NOW })
        negotiate(coordinator)
        try {
            submit(coordinator, notification("blocked"))
            assertTrue(entered.await(1, TimeUnit.SECONDS))
            repeat(9) { index ->
                assertEquals(AndroidControlV1Admission.ACCEPTED,
                    submit(coordinator, notification("queued-$index")).first)
            }
            assertEquals(AndroidControlV1Admission.REJECTED_CAPACITY,
                submit(coordinator, notification("over-capacity")).first)

            val before = submit(coordinator, snapshot("before-stop"))
            assertEquals(AndroidControlV1Admission.ACCEPTED, before.first)
            assertEquals(1L, before.second.get(1, TimeUnit.SECONDS)
                .execute.getHostSnapshot.durable.hostStateVersion.generation)
            val stop = stop("stop")
            val accepted = submit(coordinator, stop)
            assertEquals(AndroidControlV1Admission.ACCEPTED, accepted.first)
            val receipt = accepted.second.get(1, TimeUnit.SECONDS).execute.stopTunnel.command
            assertEquals(MutationState.MUTATION_STATE_COMMITTED, receipt.state)
            assertEquals(1, fixture.store.commits.get())
            val query = envelope("read-stop").setExecute(ExecuteRequest.newBuilder()
                .setQueryHostCommand(QueryHostCommandRequest.newBuilder().setRef(stop.mutationRef)))
                .build()
            assertEquals(receipt.ref, submit(coordinator, query).second.get(1, TimeUnit.SECONDS)
                .execute.queryHostCommand.command.ref)
            assertEquals(1L, release.count)
        } finally {
            release.countDown()
            coordinator.close()
            assertTrue(coordinator.awaitTermination(2_000))
        }
    }

    @Test
    fun `blocked authority observation cannot consume the reserved Stop slot`() {
        val entered = CountDownLatch(1)
        val release = CountDownLatch(1)
        val fixture = Fixture(snapshotBeforeRead = {
            entered.countDown()
            check(release.await(5, TimeUnit.SECONDS))
        })
        val coordinator = AndroidControlV1HostCoordinator(fixture.dispatcher, nowMs = { NOW })
        negotiate(coordinator)
        try {
            val blocked = submit(coordinator, snapshot("blocked-snapshot"))
            assertTrue(entered.await(1, TimeUnit.SECONDS))
            assertEquals(AndroidControlV1Admission.REJECTED_CAPACITY,
                submit(coordinator, snapshot("snapshot-over-capacity")).first)
            val accepted = submit(coordinator, stop("stop-behind-snapshot"))
            assertEquals(AndroidControlV1Admission.ACCEPTED, accepted.first)
            assertEquals(MutationState.MUTATION_STATE_COMMITTED,
                accepted.second.get(1, TimeUnit.SECONDS).execute.stopTunnel.command.state)
            assertFalse(blocked.second.isDone)
        } finally {
            release.countDown()
            coordinator.close()
            assertTrue(coordinator.awaitTermination(2_000))
        }
    }

    @Test
    fun `dispatcher retains Stop and authority read budgets while ordinary execution is full`() {
        val entered = CountDownLatch(AndroidControlV1Dispatcher.MAX_IN_FLIGHT_REQUESTS)
        val release = CountDownLatch(1)
        val fixture = Fixture(notification = {
            entered.countDown()
            check(release.await(5, TimeUnit.SECONDS))
        })
        assertEquals(ResponseEnvelope.ResponseCase.NEGOTIATE,
            fixture.exchange(negotiateRequest()).responseCase)
        val executor = Executors.newFixedThreadPool(AndroidControlV1Dispatcher.MAX_IN_FLIGHT_REQUESTS)
        try {
            val running = List(AndroidControlV1Dispatcher.MAX_IN_FLIGHT_REQUESTS) { index ->
                executor.submit<ResponseEnvelope> { fixture.exchange(notification("running-$index")) }
            }
            assertTrue(entered.await(1, TimeUnit.SECONDS))
            assertEquals(ErrorCode.ERROR_CODE_UNAVAILABLE,
                fixture.exchange(notification("ordinary-full")).error.code)
            val before = fixture.exchange(snapshot("budget-snapshot"))
            assertEquals(ResponseEnvelope.ResponseCase.EXECUTE, before.responseCase)
            val response = fixture.exchange(stop("budget-stop"))
            assertEquals(ResponseEnvelope.ResponseCase.EXECUTE, response.responseCase)
            assertEquals(MutationState.MUTATION_STATE_COMMITTED, response.execute.stopTunnel.command.state)
            assertTrue(running.none { it.isDone })
        } finally {
            release.countDown()
            executor.shutdownNow()
            assertTrue(executor.awaitTermination(2, TimeUnit.SECONDS))
        }
    }

    @Test
    fun `Stop admission stays bounded and close fences its late receipt while authority reads continue`() {
        val entered = CountDownLatch(1)
        val release = CountDownLatch(1)
        val fixture = Fixture(stopBeforeMutation = {
            entered.countDown()
            var finished = false
            while (!finished) {
                try {
                    finished = release.await(5, TimeUnit.SECONDS)
                    check(finished)
                } catch (_: InterruptedException) {
                    // Model the accepted durable provider completing after Activity detachment.
                }
            }
        })
        val coordinator = AndroidControlV1HostCoordinator(fixture.dispatcher, nowMs = { NOW })
        negotiate(coordinator)
        val replies = AtomicInteger()
        val response = CompletableFuture<ResponseEnvelope>()
        val request = stop("late-stop")
        try {
            assertEquals(AndroidControlV1Admission.ACCEPTED,
                coordinator.submit(request.toByteArray()) { bytes ->
                    replies.incrementAndGet()
                    response.complete(ResponseEnvelope.parseFrom(bytes))
                })
            assertTrue(entered.await(1, TimeUnit.SECONDS))
            assertEquals(AndroidControlV1Admission.REJECTED_CAPACITY,
                submit(coordinator, stop("stop-over-capacity")).first)
            assertEquals(ResponseEnvelope.ResponseCase.EXECUTE,
                submit(coordinator, snapshot("read-with-blocked-stop")).second
                    .get(1, TimeUnit.SECONDS).responseCase)
            coordinator.close()
            assertEquals(ErrorCode.ERROR_CODE_UNAVAILABLE,
                response.get(1, TimeUnit.SECONDS).error.code)
        } finally {
            release.countDown()
            coordinator.close()
            assertTrue(coordinator.awaitTermination(2_000))
        }
        assertEquals(1, fixture.store.commits.get())
        assertEquals(1, replies.get())
        val query = envelope("recover-late-stop").setExecute(ExecuteRequest.newBuilder()
            .setQueryHostCommand(QueryHostCommandRequest.newBuilder().setRef(request.mutationRef)))
            .build()
        val receipt = fixture.exchange(query).execute.queryHostCommand.command
        assertEquals(request.mutationRef, receipt.ref)
        assertEquals(MutationState.MUTATION_STATE_COMMITTED, receipt.state)
    }

    private class Fixture(
        notification: () -> Unit = {},
        snapshotBeforeRead: () -> Unit = {},
        stopBeforeMutation: () -> Unit = {},
    ) {
        val store = Store()
        private val repository = AndroidPlatformStateRepository(store)
        private val bundle = AndroidControlV1PlatformStateProviderBundle.repositoryBacked(
            repository = repository,
            outboxScheduler = AndroidPlatformOutboxScheduler { _, drained -> drained() },
            runtimeTunnelStatus = AndroidTunnelRuntimeSnapshot::unobserved,
            nativeRuntimeConfirmed = { false },
            clock = { NOW },
        )
        val dispatcher = AndroidControlV1Dispatcher(
            providers = AndroidControlV1ReadProviders(
                uiPreferences = AndroidUiPreferencesProvider { error("uses durable preferences") },
                notificationPermission = AndroidNotificationPermissionStatusProvider {
                    notification()
                    mapOf("granted" to true, "required" to false, "requested" to false)
                },
                tunnelStatus = AndroidTunnelStatusProvider { error("uses durable tunnel") },
                platformState = bundle.copy(
                    mutations = AndroidControlV1PlatformHostMutationOperations { request ->
                        if (request.execute.operationCase == ExecuteRequest.OperationCase.STOP_TUNNEL) {
                            stopBeforeMutation()
                        }
                        bundle.mutations.execute(request)
                    },
                    snapshot = AndroidControlV1HostSnapshotProvider {
                        snapshotBeforeRead()
                        bundle.snapshot.hostSnapshot()
                    },
                ),
            ),
            hostInfo = AndroidControlV1HostInfo("android-test", "core-test", 11),
            nowMs = { NOW },
        )

        fun exchange(request: RequestEnvelope): ResponseEnvelope =
            ResponseEnvelope.parseFrom(dispatcher.exchange(request.toByteArray()))
    }

    private class Store : AndroidPlatformStateStore {
        private var authority = AndroidPlatformStateAuthorityPolicy.fromBootstrapEnvelope(
            AndroidPlatformStateEnvelope(
                hostStateVersion = AndroidHostStateVersion(LINEAGE, 1),
                tunnelSession = AndroidTunnelSession(
                    phase = AndroidTunnelSessionPhase.Stopped,
                    ref = AndroidTunnelSessionRef("3".repeat(64), 1),
                    revision = 1,
                    config = null,
                    configHash = null,
                    profileID = null,
                    smartRouting = null,
                    clashPort = null,
                    updatedAt = NOW - 2_000,
                    runtimeApply = AndroidRuntimeApplyOutcome.notRequired(),
                    configCoreStateVersion = null,
                ),
                preferences = AndroidPlatformPreferences("en", true, 1),
                permissionRequests = emptyList(),
                hostCommands = emptyMap(),
                dedupeFloorUnixMs = NOW - 100_000,
            ),
        )
        val commits = AtomicInteger()
        @Synchronized override fun load() = authority
        @Synchronized override fun commit(candidate: AndroidPlatformStateAuthorityCommit): AndroidPlatformStateCommitResult {
            if (candidate.expectedHostStateVersion != authority.hostStateVersion ||
                candidate.expectedArtifactFence != AndroidTunnelArtifactLifecycle.ownerFence(authority.host.artifactLifecycle)) {
                return AndroidPlatformStateCommitResult.Conflict(authority.hostStateVersion)
            }
            authority = candidate.authority
            commits.incrementAndGet()
            return AndroidPlatformStateCommitResult.Committed(authority.hostStateVersion)
        }
        override fun installIfAbsent(initial: AndroidPlatformStateAuthorityInstall) = error("unused")
        override fun readArtifact(identity: AndroidTunnelArtifactContentIdentity): ByteArray? = null
        override fun commitPermissionResult(expectedHostStateVersion: AndroidHostStateVersion,
            requestCode: Int, expectedSessionRef: AndroidTunnelSessionRef,
            expectedRequestedUnixMs: Long, granted: Boolean): AndroidPlatformPermissionResultCommitResult = error("unused")
        override fun close() = Unit
    }

    private fun negotiate(coordinator: AndroidControlV1HostCoordinator) {
        assertEquals(ResponseEnvelope.ResponseCase.NEGOTIATE,
            submit(coordinator, negotiateRequest()).second.get(1, TimeUnit.SECONDS).responseCase)
    }

    private fun submit(coordinator: AndroidControlV1HostCoordinator, request: RequestEnvelope):
        Pair<AndroidControlV1Admission, CompletableFuture<ResponseEnvelope>> {
        val reply = CompletableFuture<ResponseEnvelope>()
        val admission = coordinator.submit(request.toByteArray()) { reply.complete(ResponseEnvelope.parseFrom(it)) }
        return admission to reply
    }

    private fun negotiateRequest() = envelope("negotiate").setNegotiate(NegotiateRequest.newBuilder()
        .addSupportedProtocolVersions(1).setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
        .setClientName("host-reachability-test").setClientVersion("1").setPlatform(Platform.PLATFORM_ANDROID)).build()

    private fun notification(id: String) = envelope(id).setExecute(ExecuteRequest.newBuilder()
        .setGetNotificationPermissionStatus(NotificationPermissionStatusRequest.getDefaultInstance())).build()

    private fun snapshot(id: String) = envelope(id).setExecute(ExecuteRequest.newBuilder()
        .setGetHostSnapshot(HostSnapshotRequest.getDefaultInstance())).build()

    private fun stop(id: String): RequestEnvelope {
        val execute = ExecuteRequest.newBuilder().setStopTunnel(StopTunnelRequest.newBuilder()
            .setExpectedHostStateVersion(HostStateVersion.newBuilder().setLineage(LINEAGE).setGeneration(1))
            .setExpectedTunnel(TunnelSessionCursor.newBuilder()
                .setRef(TunnelSessionRef.newBuilder().setOpaqueId("3".repeat(64)).setGeneration(1))
                .setRevision(1).setUpdatedUnixMs(NOW - 2_000))
            .setReason(TunnelStopReason.TUNNEL_STOP_REASON_USER)).build()
        val canonical = AndroidControlV1HostCommandCanonicalizer.canonicalize(execute)
        return envelope(id).setExecute(execute).setMutationRef(MutationRef.newBuilder()
            .setLogicalId("m1:${NOW - 1_000}:${NOW + 60_000}:${"a".repeat(32)}")
            .setOperation(Operation.OPERATION_STOP_TUNNEL).setPayloadFingerprint(canonical.fingerprint)
            .setCreatedUnixMs(NOW - 1_000).setExpiresUnixMs(NOW + 60_000)).build()
    }

    private fun envelope(id: String) = RequestEnvelope.newBuilder().setProtocolVersion(1)
        .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT).setRequestId(id).setDeadlineUnixMs(NOW + 30_000)

    private companion object {
        const val NOW = 1_735_689_600_000L
        const val LINEAGE = "h1:11111111111111111111111111111111"
    }
}
