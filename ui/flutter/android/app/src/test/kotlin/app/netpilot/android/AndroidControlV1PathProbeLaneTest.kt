package app.netpilot.android

import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.ExecuteRequest
import app.netpilot.contract.v1.LoadUiPreferencesRequest
import app.netpilot.contract.v1.NegotiateRequest
import app.netpilot.contract.v1.Operation
import app.netpilot.contract.v1.Platform
import app.netpilot.contract.v1.ProbePathsRequest
import app.netpilot.contract.v1.ProbePathsResponse
import app.netpilot.contract.v1.ReportUiHeartbeatRequest
import app.netpilot.contract.v1.ReportUiHeartbeatResponse
import app.netpilot.contract.v1.ReportUiSessionEndRequest
import app.netpilot.contract.v1.ReportUiSessionEndResponse
import app.netpilot.contract.v1.RequestEnvelope
import app.netpilot.contract.v1.ResponseEnvelope
import app.netpilot.contract.v1.SchemaMetadata
import java.util.concurrent.CompletableFuture
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidControlV1PathProbeLaneTest {
    @Test
    fun `blocked path probe does not block ordinary read or telemetry provider work`() {
        val pathStarted = CountDownLatch(1)
        val releasePath = CountDownLatch(1)
        val path = AndroidControlV1PathProbeOperations {
            pathStarted.countDown()
            awaitIgnoringInterrupts(releasePath)
            ProbePathsResponse.getDefaultInstance()
        }
        val coordinator = coordinator(path)
        negotiate(coordinator)
        val blocked = submit(coordinator, pathRequest("isolated-path", NOW + 5_000))
        assertTrue(pathStarted.await(1, TimeUnit.SECONDS))

        try {
            val read = submit(coordinator, readRequest("ordinary-read", NOW + 5_000))
            assertEquals(AndroidControlV1Admission.ACCEPTED, read.admission)
            assertEquals(
                ResponseEnvelope.ResponseCase.EXECUTE,
                read.response.get(1, TimeUnit.SECONDS).responseCase,
            )

            val telemetry = submit(coordinator, telemetryRequest("ordinary-telemetry", NOW + 5_000))
            assertEquals(AndroidControlV1Admission.ACCEPTED, telemetry.admission)
            assertEquals(
                ResponseEnvelope.ResponseCase.EXECUTE,
                telemetry.response.get(1, TimeUnit.SECONDS).responseCase,
            )
            assertFalse(blocked.response.isDone)
        } finally {
            releasePath.countDown()
        }
        assertEquals(
            ResponseEnvelope.ResponseCase.EXECUTE,
            blocked.response.get(1, TimeUnit.SECONDS).responseCase,
        )
        coordinator.close()
        assertTrue(coordinator.awaitTermination(2_000))
    }

    @Test
    fun `path deadline retires only path lane and late completion cannot reply twice`() {
        val firstStarted = CountDownLatch(1)
        val firstFinished = CountDownLatch(1)
        val releaseFirst = CountDownLatch(1)
        val calls = AtomicInteger(0)
        val path = AndroidControlV1PathProbeOperations {
            if (calls.incrementAndGet() == 1) {
                firstStarted.countDown()
                awaitIgnoringInterrupts(releaseFirst)
                firstFinished.countDown()
            }
            ProbePathsResponse.getDefaultInstance()
        }
        val coordinator = coordinator(path)
        negotiate(coordinator)
        val firstReplyCount = AtomicInteger(0)
        val first = submit(
            coordinator,
            pathRequest("path-timeout-first", NOW + 100),
            firstReplyCount,
        )
        assertTrue(firstStarted.await(1, TimeUnit.SECONDS))
        assertError(first.response.get(2, TimeUnit.SECONDS), ErrorCode.ERROR_CODE_DEADLINE_EXCEEDED)

        val replacement = submit(
            coordinator,
            pathRequest("path-replacement-second", NOW + 5_000),
        )
        assertEquals(AndroidControlV1Admission.ACCEPTED, replacement.admission)
        assertEquals(
            ResponseEnvelope.ResponseCase.EXECUTE,
            replacement.response.get(1, TimeUnit.SECONDS).responseCase,
        )
        assertEquals(2, calls.get())

        releaseFirst.countDown()
        assertTrue(firstFinished.await(1, TimeUnit.SECONDS))
        assertEquals(1, firstReplyCount.get())
        val read = submit(coordinator, readRequest("read-after-path-timeout", NOW + 5_000))
        assertEquals(ResponseEnvelope.ResponseCase.EXECUTE, read.response.get(1, TimeUnit.SECONDS).responseCase)
        coordinator.close()
        assertTrue(coordinator.awaitTermination(2_000))
    }

    @Test
    fun `path lane capacity is bounded independently of shared admission`() {
        val pathStarted = CountDownLatch(1)
        val releasePath = CountDownLatch(1)
        val path = AndroidControlV1PathProbeOperations {
            pathStarted.countDown()
            awaitIgnoringInterrupts(releasePath)
            ProbePathsResponse.getDefaultInstance()
        }
        val coordinator = coordinator(path)
        negotiate(coordinator)

        val first = submit(coordinator, pathRequest("capacity-path-1", NOW + 5_000))
        assertTrue(pathStarted.await(1, TimeUnit.SECONDS))
        val second = submit(coordinator, pathRequest("capacity-path-2", NOW + 5_000))
        val third = submit(coordinator, pathRequest("capacity-path-3", NOW + 5_000))
        val rejected = submit(coordinator, pathRequest("capacity-path-4", NOW + 5_000))

        assertEquals(AndroidControlV1Admission.ACCEPTED, first.admission)
        assertEquals(AndroidControlV1Admission.ACCEPTED, second.admission)
        assertEquals(AndroidControlV1Admission.ACCEPTED, third.admission)
        assertEquals(AndroidControlV1Admission.REJECTED_CAPACITY, rejected.admission)
        assertError(rejected.response.get(1, TimeUnit.SECONDS), ErrorCode.ERROR_CODE_UNAVAILABLE)

        coordinator.close()
        assertError(first.response.get(1, TimeUnit.SECONDS), ErrorCode.ERROR_CODE_UNAVAILABLE)
        assertError(second.response.get(1, TimeUnit.SECONDS), ErrorCode.ERROR_CODE_UNAVAILABLE)
        assertError(third.response.get(1, TimeUnit.SECONDS), ErrorCode.ERROR_CODE_UNAVAILABLE)
        assertFalse(coordinator.awaitTermination(50))
        releasePath.countDown()
        assertTrue(coordinator.awaitTermination(2_000))
    }

    @Test
    fun `close rejects new path work and drains the exact running request once`() {
        val pathStarted = CountDownLatch(1)
        val releasePath = CountDownLatch(1)
        val replyCount = AtomicInteger(0)
        val coordinator = coordinator(
            AndroidControlV1PathProbeOperations {
                pathStarted.countDown()
                awaitIgnoringInterrupts(releasePath)
                ProbePathsResponse.getDefaultInstance()
            },
        )
        negotiate(coordinator)
        val running = submit(
            coordinator,
            pathRequest("close-running-path", NOW + 5_000),
            replyCount,
        )
        assertTrue(pathStarted.await(1, TimeUnit.SECONDS))

        coordinator.close()
        assertError(running.response.get(1, TimeUnit.SECONDS), ErrorCode.ERROR_CODE_UNAVAILABLE)
        val afterClose = submit(coordinator, pathRequest("close-rejected-path", NOW + 5_000))
        assertEquals(AndroidControlV1Admission.REJECTED_CLOSED, afterClose.admission)
        assertFalse(afterClose.response.isDone)
        assertEquals(1, replyCount.get())

        releasePath.countDown()
        assertTrue(coordinator.awaitTermination(2_000))
        assertEquals(1, replyCount.get())
    }

    private fun coordinator(path: AndroidControlV1PathProbeOperations): AndroidControlV1HostCoordinator =
        AndroidControlV1HostCoordinator(
            dispatcher = AndroidControlV1Dispatcher(
                providers = AndroidControlV1ReadProviders(
                    uiPreferences = AndroidUiPreferencesProvider {
                        mapOf("language" to "en", "smart_routing" to false)
                    },
                    notificationPermission = AndroidNotificationPermissionStatusProvider {
                        mapOf("granted" to true, "required" to false, "requested" to false)
                    },
                    tunnelStatus = AndroidTunnelStatusProvider { error("unused") },
                    uiTelemetryOperations = object : AndroidControlV1UiTelemetryOperations {
                        override fun reportHeartbeat(
                            request: ReportUiHeartbeatRequest,
                        ): ReportUiHeartbeatResponse = ReportUiHeartbeatResponse.getDefaultInstance()

                        override fun reportSessionEnd(
                            request: ReportUiSessionEndRequest,
                        ): ReportUiSessionEndResponse = ReportUiSessionEndResponse.getDefaultInstance()
                    },
                    pathProbeOperations = path,
                ),
                hostInfo = AndroidControlV1HostInfo("android-test", "core-test", 1),
                nowMs = { NOW },
            ),
            nowMs = { NOW },
        )

    private fun negotiate(coordinator: AndroidControlV1HostCoordinator) {
        val request = envelope("path-lane-negotiate", NOW + 5_000)
            .setNegotiate(
                NegotiateRequest.newBuilder()
                    .addSupportedProtocolVersions(AndroidControlV1Dispatcher.PROTOCOL_VERSION)
                    .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
                    .setClientName("path-lane-test")
                    .setClientVersion("1")
                    .setPlatform(Platform.PLATFORM_ANDROID)
                    .addRequestedOperations(Operation.OPERATION_PROBE_PATHS)
                    .addRequestedOperations(Operation.OPERATION_LOAD_UI_PREFERENCES)
                    .addRequestedOperations(Operation.OPERATION_REPORT_UI_HEARTBEAT),
            )
            .build()
            .toByteArray()
        val response = submit(coordinator, request).response.get(1, TimeUnit.SECONDS)
        assertEquals(ResponseEnvelope.ResponseCase.NEGOTIATE, response.responseCase)
    }

    private fun pathRequest(requestID: String, deadline: Long): ByteArray =
        envelope(requestID, deadline)
            .setExecute(
                ExecuteRequest.newBuilder().setProbePaths(
                    ProbePathsRequest.newBuilder().setMaxPaths(16),
                ),
            )
            .build()
            .toByteArray()

    private fun readRequest(requestID: String, deadline: Long): ByteArray =
        envelope(requestID, deadline)
            .setExecute(
                ExecuteRequest.newBuilder().setLoadUiPreferences(
                    LoadUiPreferencesRequest.getDefaultInstance(),
                ),
            )
            .build()
            .toByteArray()

    private fun telemetryRequest(requestID: String, deadline: Long): ByteArray =
        envelope(requestID, deadline)
            .setExecute(
                ExecuteRequest.newBuilder().setReportUiHeartbeat(
                    ReportUiHeartbeatRequest.getDefaultInstance(),
                ),
            )
            .build()
            .toByteArray()

    private fun envelope(requestID: String, deadline: Long): RequestEnvelope.Builder =
        RequestEnvelope.newBuilder()
            .setProtocolVersion(AndroidControlV1Dispatcher.PROTOCOL_VERSION)
            .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
            .setRequestId(requestID)
            .setDeadlineUnixMs(deadline)

    private fun submit(
        coordinator: AndroidControlV1HostCoordinator,
        request: ByteArray,
        replyCount: AtomicInteger = AtomicInteger(0),
    ): Submission {
        val response = CompletableFuture<ResponseEnvelope>()
        val admission = coordinator.submit(request) { bytes ->
            replyCount.incrementAndGet()
            response.complete(ResponseEnvelope.parseFrom(bytes))
        }
        return Submission(admission, response)
    }

    private fun assertError(response: ResponseEnvelope, code: ErrorCode) {
        assertEquals(ResponseEnvelope.ResponseCase.ERROR, response.responseCase)
        assertEquals(code, response.error.code)
    }

    private fun awaitIgnoringInterrupts(latch: CountDownLatch) {
        var interrupted = false
        while (true) {
            try {
                latch.await()
                break
            } catch (_: InterruptedException) {
                interrupted = true
            }
        }
        if (interrupted) Thread.currentThread().interrupt()
    }

    private data class Submission(
        val admission: AndroidControlV1Admission,
        val response: CompletableFuture<ResponseEnvelope>,
    )

    private companion object {
        const val NOW = 1_735_689_600_000L
    }
}
