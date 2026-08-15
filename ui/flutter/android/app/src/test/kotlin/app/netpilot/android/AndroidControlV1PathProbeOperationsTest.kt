package app.netpilot.android

import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.ExecuteRequest
import app.netpilot.contract.v1.NegotiateRequest
import app.netpilot.contract.v1.Operation
import app.netpilot.contract.v1.PathProbeSampleMode as ContractPathProbeSampleMode
import app.netpilot.contract.v1.PathProbeSource as ContractPathProbeSource
import app.netpilot.contract.v1.PathType
import app.netpilot.contract.v1.Platform
import app.netpilot.contract.v1.ProbePathsRequest
import app.netpilot.contract.v1.RequestEnvelope
import app.netpilot.contract.v1.ResponseEnvelope
import app.netpilot.contract.v1.SchemaMetadata
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidControlV1PathProbeOperationsTest {
    @Test
    fun `maps optional request defaults and complete partial response presence`() {
        var captured: PathProbeRequest? = null
        val operations = AndroidTypedControlV1PathProbeOperations { request ->
            captured = request
            response(
                recordSamples = true,
                samplesRecorded = false,
                sampleError = "store offline",
            )
        }

        val mapped = operations.probePaths(
            ProbePathsRequest.newBuilder()
                .setMaxPaths(16)
                .build(),
        )

        assertEquals(
            PathProbeRequest(
                timeoutMS = PathProbeRequest.DEFAULT_TIMEOUT_MS,
                recordSamples = true,
                maxPaths = 16,
            ),
            captured,
        )
        assertTrue(mapped.hasProfileId())
        assertTrue(mapped.hasUrl())
        assertTrue(mapped.hasTimeoutMs())
        assertTrue(mapped.hasExpected())
        assertTrue(mapped.hasPathSource())
        assertTrue(mapped.hasPathCount())
        assertTrue(mapped.hasPathCountTotal())
        assertTrue(mapped.hasMaxPaths())
        assertTrue(mapped.hasPathsTruncated())
        assertTrue(mapped.hasRecordSamples())
        assertTrue(mapped.hasSampleMode())
        assertTrue(mapped.hasSamplesRecorded())
        assertTrue(mapped.hasSampleCount())
        assertTrue(mapped.hasSampleError())
        assertTrue(mapped.hasCacheUpdated())
        assertTrue(mapped.hasReloadRequested())
        assertEquals(ContractPathProbeSource.PATH_PROBE_SOURCE_RUNTIME_POLICY, mapped.pathSource)
        assertEquals(ContractPathProbeSampleMode.PATH_PROBE_SAMPLE_MODE_MANUAL, mapped.sampleMode)
        assertFalse(mapped.samplesRecorded)
        assertEquals(2, mapped.sampleCount)
        assertEquals("store offline", mapped.sampleError)

        val failed = mapped.resultsList[0]
        assertEquals(PathType.PATH_TYPE_DIRECT, failed.path.type)
        assertTrue(failed.hasStatusCode())
        assertFalse(failed.hasDelayMs())
        assertTrue(failed.hasError())
        val succeeded = mapped.resultsList[1]
        assertEquals(PathType.PATH_TYPE_PROXY_GROUP, succeeded.path.type)
        assertEquals("Proxy", succeeded.path.name)
        assertTrue(succeeded.hasStatusCode())
        assertTrue(succeeded.hasDelayMs())
        assertFalse(succeeded.hasError())
    }

    @Test
    fun `strictly validates request presence URL timeout and max path budget`() {
        val operations = AndroidTypedControlV1PathProbeOperations { response() }

        assertInvalid("execute.probe_paths.max_paths") {
            operations.probePaths(ProbePathsRequest.getDefaultInstance())
        }
        assertInvalid("execute.probe_paths.max_paths") {
            operations.probePaths(ProbePathsRequest.newBuilder().setMaxPaths(0).build())
        }
        assertInvalid("execute.probe_paths.max_paths") {
            operations.probePaths(ProbePathsRequest.newBuilder().setMaxPaths(65).build())
        }
        assertInvalid("execute.probe_paths.url") {
            operations.probePaths(
                ProbePathsRequest.newBuilder().setMaxPaths(16).setUrl("ftp://example.com").build(),
            )
        }
        assertInvalid("execute.probe_paths.url") {
            operations.probePaths(
                ProbePathsRequest.newBuilder().setMaxPaths(16).setUrl(" ").build(),
            )
        }
        assertInvalid("execute.probe_paths.timeout_ms") {
            operations.probePaths(
                ProbePathsRequest.newBuilder().setMaxPaths(16).setTimeoutMs(999).build(),
            )
        }
        assertInvalid("execute.probe_paths.timeout_ms") {
            operations.probePaths(
                ProbePathsRequest.newBuilder().setMaxPaths(16).setTimeoutMs(30_001).build(),
            )
        }
        assertInvalid("execute.probe_paths.timeout_ms") {
            operations.probePaths(
                ProbePathsRequest.newBuilder().setMaxPaths(16).setTimeoutMs(-1).build(),
            )
        }
    }

    @Test
    fun `maps typed validation and precondition failures to structured operation errors`() {
        val validation = AndroidTypedControlV1PathProbeOperations {
            throw PathProbeValidationError("url", "bad target")
        }
        val invalid = assertThrows(AndroidControlV1OperationException::class.java) {
            validation.probePaths(validRequest())
        }
        assertEquals(ErrorCode.ERROR_CODE_INVALID_ARGUMENT, invalid.code)
        assertEquals("execute.probe_paths.url", invalid.violations.single().field)

        val precondition = AndroidTypedControlV1PathProbeOperations {
            throw PathProbeOperationError(
                PathProbeOperation.VpnPrecondition,
                "VPN is not running",
                retryable = true,
            )
        }
        val failed = assertThrows(AndroidControlV1OperationException::class.java) {
            precondition.probePaths(validRequest())
        }
        assertEquals(ErrorCode.ERROR_CODE_FAILED_PRECONDITION, failed.code)
        assertTrue(failed.retryable)
        assertEquals("execute.probe_paths", failed.violations.single().field)
    }

    @Test
    fun `rejects inconsistent core response PathRef optional and cache fields`() {
        assertProviderData("probe_paths.results[0].path.type") {
            response().copy(
                results = response().results.toMutableList().apply {
                    this[0] = this[0].copy(
                        path = AndroidRuntimePath("unknown", "bad"),
                        tag = "bad",
                    )
                },
            )
        }
        assertProviderData("probe_paths.results[1].delay_ms") {
            response().copy(
                results = response().results.toMutableList().apply {
                    this[1] = this[1].copy(delayMS = null)
                },
            )
        }
        assertProviderData("probe_paths.reload_requested") {
            response(recordSamples = true, samplesRecorded = false).copy(
                cacheUpdated = false,
                reloadRequested = true,
            )
        }
        assertProviderData(
            field = "probe_paths.sample_mode",
            request = validRequest().toBuilder().setRecordSamples(false).build(),
        ) {
            response(recordSamples = false).copy(sampleMode = PathProbeSampleMode.Manual)
        }
    }

    @Test
    fun `dispatcher negotiates OP202 and returns StructuredError for invalid request`() {
        val dispatcher = dispatcher(
            AndroidTypedControlV1PathProbeOperations { request ->
                response(
                    timeoutMS = request.timeoutMS,
                    maxPaths = request.maxPaths,
                    recordSamples = request.recordSamples,
                )
            },
        )
        val negotiated = exchange(
            dispatcher,
            envelope("probe-negotiate")
                .setNegotiate(
                    NegotiateRequest.newBuilder()
                        .addSupportedProtocolVersions(AndroidControlV1Dispatcher.PROTOCOL_VERSION)
                        .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
                        .setClientName("path-probe-test")
                        .setClientVersion("1")
                        .setPlatform(Platform.PLATFORM_ANDROID)
                        .addRequestedOperations(Operation.OPERATION_PROBE_PATHS),
                )
                .build(),
        )
        assertEquals(ResponseEnvelope.ResponseCase.NEGOTIATE, negotiated.responseCase)
        val capability = negotiated.negotiate.operationsList.single()
        assertEquals(Operation.OPERATION_PROBE_PATHS, capability.operation)
        assertTrue(capability.enabled)
        assertTrue("typed_path_probe" in negotiated.negotiate.featuresList)

        val invalid = exchange(
            dispatcher,
            envelope("probe-invalid")
                .setDeadlineUnixMs(NOW + 5_000)
                .setExecute(
                    ExecuteRequest.newBuilder().setProbePaths(
                        ProbePathsRequest.getDefaultInstance(),
                    ),
                )
                .build(),
        )
        assertEquals(ResponseEnvelope.ResponseCase.ERROR, invalid.responseCase)
        assertEquals(ErrorCode.ERROR_CODE_INVALID_ARGUMENT, invalid.error.code)
        assertEquals("execute.probe_paths.max_paths", invalid.error.fieldViolationsList.single().field)
    }

    private fun assertInvalid(field: String, block: () -> Unit) {
        val failure = assertThrows(AndroidControlV1OperationException::class.java, block)
        assertEquals(ErrorCode.ERROR_CODE_INVALID_ARGUMENT, failure.code)
        assertEquals(field, failure.violations.single().field)
    }

    private fun assertProviderData(
        field: String,
        request: ProbePathsRequest = validRequest(),
        response: () -> PathProbeResponse,
    ) {
        val operations = AndroidTypedControlV1PathProbeOperations { response() }
        val failure = assertThrows(AndroidControlV1ProviderDataException::class.java) {
            operations.probePaths(request)
        }
        assertEquals(field, failure.field)
    }

    private fun validRequest(): ProbePathsRequest = ProbePathsRequest.newBuilder()
        .setMaxPaths(16)
        .build()

    private fun response(
        timeoutMS: Int = PathProbeRequest.DEFAULT_TIMEOUT_MS,
        maxPaths: Int = 16,
        recordSamples: Boolean = true,
        samplesRecorded: Boolean = true,
        sampleError: String = "",
    ): PathProbeResponse {
        val results = listOf(
            PathProbeResult(
                path = AndroidRuntimePath("direct"),
                tag = "DIRECT",
                elapsedMS = 7,
                ok = false,
                expected = "204",
                statusCode = 503,
                error = "blocked",
            ),
            PathProbeResult(
                path = AndroidRuntimePath("proxy_group", "Proxy"),
                tag = "Proxy",
                elapsedMS = 9,
                ok = true,
                expected = "204",
                statusCode = 200,
                delayMS = 123,
            ),
        )
        return PathProbeResponse(
            profileID = "profile-1",
            url = "https://www.google.com/generate_204",
            timeoutMS = timeoutMS,
            expected = "204",
            pathSource = PathProbeSource.RuntimePolicy,
            pathCount = results.size,
            pathCountTotal = results.size,
            maxPaths = maxPaths,
            pathsTruncated = false,
            recordSamples = recordSamples,
            sampleMode = if (recordSamples) {
                PathProbeSampleMode.Manual
            } else {
                PathProbeSampleMode.StartupSelfTest
            },
            samplesRecorded = samplesRecorded && recordSamples,
            sampleCount = if (recordSamples) results.size else 0,
            sampleError = if (recordSamples) sampleError else "",
            cacheUpdated = false,
            reloadRequested = false,
            provenance = exactRuntimeTestProvenance(
                profileID = "profile-1",
                kind = if (recordSamples) {
                    AndroidRuntimeEvidenceProducerKind.ManualProbe
                } else {
                    AndroidRuntimeEvidenceProducerKind.StartupSelfTest
                },
            ),
            results = results,
        )
    }

    private fun dispatcher(pathProbe: AndroidControlV1PathProbeOperations): AndroidControlV1Dispatcher =
        AndroidControlV1Dispatcher(
            providers = AndroidControlV1ReadProviders(
                uiPreferences = AndroidUiPreferencesProvider {
                    mapOf("language" to "en", "smart_routing" to false)
                },
                notificationPermission = AndroidNotificationPermissionStatusProvider {
                    mapOf("granted" to true, "required" to false, "requested" to false)
                },
                tunnelStatus = AndroidTunnelStatusProvider { tunnelStatusFixture() },
                pathProbeOperations = pathProbe,
            ),
            hostInfo = AndroidControlV1HostInfo("android-test", "core-test", 1),
            nowMs = { NOW },
        )

    private fun envelope(requestID: String): RequestEnvelope.Builder = RequestEnvelope.newBuilder()
        .setProtocolVersion(AndroidControlV1Dispatcher.PROTOCOL_VERSION)
        .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
        .setRequestId(requestID)

    private fun exchange(
        dispatcher: AndroidControlV1Dispatcher,
        request: RequestEnvelope,
    ): ResponseEnvelope = ResponseEnvelope.parseFrom(dispatcher.exchange(request.toByteArray()))

    private companion object {
        const val NOW = 1_735_689_600_000L
    }
}
