package app.netpilot.android

import app.netpilot.contract.v1.CoreLifecycleResponse
import app.netpilot.contract.v1.CoreLifecycleState
import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.ErrorOrigin
import app.netpilot.contract.v1.ExecuteRequest
import app.netpilot.contract.v1.ExecuteResponse
import app.netpilot.contract.v1.RequestEnvelope
import app.netpilot.contract.v1.ResponseEnvelope
import app.netpilot.contract.v1.SchemaMetadata
import app.netpilot.contract.v1.StructuredError
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidCoreInitializerTest {
    @Test
    fun `initializer sets up runtime and sends one typed OP100 request`() {
        var setupCount = 0
        val requests = mutableListOf<RequestEnvelope>()
        val initializer = AndroidCoreInitializer(
            dataDirProvider = { DATA_DIR },
            setupRuntime = { setupCount += 1 },
            lifecycle = client { raw ->
                val request = RequestEnvelope.parseFrom(raw).also(requests::add)
                success(request, CoreLifecycleState.CORE_LIFECYCLE_STATE_INITIALIZED).toByteArray()
            },
        )

        initializer.ensureInitialized()
        initializer.ensureInitialized()

        assertEquals(1, setupCount)
        assertEquals(1, requests.size)
        val request = requests.single()
        assertEquals(ExecuteRequest.OperationCase.INITIALIZE_CORE, request.execute.operationCase)
        assertEquals(DATA_DIR, request.execute.initializeCore.dataDir)
        assertEquals(AndroidControlV1Dispatcher.PROTOCOL_VERSION, request.protocolVersion)
        assertEquals(SchemaMetadata.SCHEMA_FINGERPRINT, request.schemaFingerprint)
        assertEquals("core-lifecycle-test", request.requestId)
        assertEquals(NOW_MS + 5_000, request.deadlineUnixMs)
        assertFalse(request.hasMutationRef())
    }

    @Test
    fun `failed typed initialization preserves Core error and outer ensure can retry`() {
        var setupCount = 0
        var calls = 0
        val initializer = AndroidCoreInitializer(
            dataDirProvider = { DATA_DIR },
            setupRuntime = { setupCount += 1 },
            lifecycle = client(maxAttempts = 1) { raw ->
                calls += 1
                val request = RequestEnvelope.parseFrom(raw)
                if (calls == 1) {
                    errorResponse(request, retryable = false, message = "state file is corrupt").toByteArray()
                } else {
                    success(request, CoreLifecycleState.CORE_LIFECYCLE_STATE_INITIALIZED).toByteArray()
                }
            },
        )

        val first = assertThrows(AndroidControlV1OperationException::class.java) {
            initializer.ensureInitialized()
        }
        initializer.ensureInitialized()

        assertEquals("state file is corrupt", first.message)
        assertEquals(2, setupCount)
        assertEquals(2, calls)
    }

    @Test
    fun `transport retry reuses the exact OP100 envelope bytes`() {
        val requests = mutableListOf<ByteArray>()
        val client = client(maxAttempts = 2) { raw ->
            requests += raw.copyOf()
            if (requests.size == 1) error("native response was lost")
            success(
                RequestEnvelope.parseFrom(raw),
                CoreLifecycleState.CORE_LIFECYCLE_STATE_INITIALIZED,
            ).toByteArray()
        }

        val response = client.initialize(DATA_DIR)

        assertEquals(CoreLifecycleState.CORE_LIFECYCLE_STATE_INITIALIZED, response.state)
        assertEquals(2, requests.size)
        assertArrayEquals(requests[0], requests[1])
    }

    @Test
    fun `retryable Core error reuses the exact lifecycle request`() {
        val requests = mutableListOf<ByteArray>()
        val client = client(maxAttempts = 2) { raw ->
            requests += raw.copyOf()
            val request = RequestEnvelope.parseFrom(raw)
            if (requests.size == 1) {
                errorResponse(request, retryable = true, message = "Core is starting").toByteArray()
            } else {
                success(request, CoreLifecycleState.CORE_LIFECYCLE_STATE_INITIALIZED).toByteArray()
            }
        }

        client.initialize(DATA_DIR)

        assertEquals(2, requests.size)
        assertArrayEquals(requests[0], requests[1])
    }

    @Test
    fun `non retryable Core error is definitive`() {
        var calls = 0
        val client = client(maxAttempts = 3) { raw ->
            calls += 1
            errorResponse(
                RequestEnvelope.parseFrom(raw),
                retryable = false,
                message = "invalid data directory",
            ).toByteArray()
        }

        val failure = assertThrows(AndroidControlV1OperationException::class.java) {
            client.initialize(DATA_DIR)
        }

        assertEquals(1, calls)
        assertEquals(ErrorCode.ERROR_CODE_FAILED_PRECONDITION, failure.code)
        assertFalse(failure.retryable)
    }

    @Test
    fun `received correlation failure is definitive`() {
        var calls = 0
        val client = client(maxAttempts = 3) { raw ->
            calls += 1
            val request = RequestEnvelope.parseFrom(raw)
            success(request, CoreLifecycleState.CORE_LIFECYCLE_STATE_INITIALIZED)
                .toBuilder()
                .setRequestId("another-request")
                .build()
                .toByteArray()
        }

        val failure = assertThrows(AndroidControlV1ProviderDataException::class.java) {
            client.initialize(DATA_DIR)
        }

        assertEquals(1, calls)
        assertEquals("request_id", failure.field)
    }

    @Test
    fun `lifecycle result must carry the state requested by its operation`() {
        var calls = 0
        val client = client(maxAttempts = 3) { raw ->
            calls += 1
            success(
                RequestEnvelope.parseFrom(raw),
                CoreLifecycleState.CORE_LIFECYCLE_STATE_FLUSHED,
            ).toByteArray()
        }

        val failure = assertThrows(AndroidControlV1ProviderDataException::class.java) {
            client.initialize(DATA_DIR)
        }

        assertEquals(1, calls)
        assertEquals("execute.initialize_core.state", failure.field)
    }

    @Test
    fun `typed lifecycle client also supports OP101 and OP102`() {
        val operations = mutableListOf<ExecuteRequest.OperationCase>()
        val client = client { raw ->
            val request = RequestEnvelope.parseFrom(raw)
            operations += request.execute.operationCase
            val state = when (request.execute.operationCase) {
                ExecuteRequest.OperationCase.FLUSH_CORE -> CoreLifecycleState.CORE_LIFECYCLE_STATE_FLUSHED
                ExecuteRequest.OperationCase.CLOSE_CORE -> CoreLifecycleState.CORE_LIFECYCLE_STATE_CLOSED
                else -> error("unexpected test operation")
            }
            success(request, state).toByteArray()
        }

        assertEquals(CoreLifecycleState.CORE_LIFECYCLE_STATE_FLUSHED, client.flush().state)
        assertEquals(CoreLifecycleState.CORE_LIFECYCLE_STATE_CLOSED, client.close().state)
        assertEquals(
            listOf(ExecuteRequest.OperationCase.FLUSH_CORE, ExecuteRequest.OperationCase.CLOSE_CORE),
            operations,
        )
    }

    @Test
    fun `initializer rejects a relative data directory before runtime setup or transport`() {
        var setupCount = 0
        var transportCount = 0
        val initializer = AndroidCoreInitializer(
            dataDirProvider = { "relative/netpilot" },
            setupRuntime = { setupCount += 1 },
            lifecycle = client { transportCount += 1; error("must not execute") },
        )

        val failure = assertThrows(IllegalArgumentException::class.java) {
            initializer.ensureInitialized()
        }

        assertTrue(failure.message.orEmpty().contains("absolute"))
        assertEquals(0, setupCount)
        assertEquals(0, transportCount)
    }

    @Test
    fun `initializer rejects non canonical or oversized data directories before setup`() {
        listOf(
            "/data/user/0/app.netpilot.android/no_backup/../netpilot",
            "/" + "a".repeat(4096),
        ).forEach { dataDir ->
            var setupCount = 0
            var transportCount = 0
            val initializer = AndroidCoreInitializer(
                dataDirProvider = { dataDir },
                setupRuntime = { setupCount += 1 },
                lifecycle = client { transportCount += 1; error("must not execute") },
            )

            assertThrows(IllegalArgumentException::class.java) {
                initializer.ensureInitialized()
            }
            assertEquals(0, setupCount)
            assertEquals(0, transportCount)
        }
    }

    private fun client(
        maxAttempts: Int = 2,
        exchange: (ByteArray) -> ByteArray,
    ): AndroidBinaryCoreLifecycleClient = AndroidBinaryCoreLifecycleClient(
        executeCoreControlV1 = exchange,
        nowMs = { NOW_MS },
        requestID = { "core-lifecycle-test" },
        maxAttempts = maxAttempts,
    )

    private fun success(
        request: RequestEnvelope,
        state: CoreLifecycleState,
    ): ResponseEnvelope {
        val lifecycle = CoreLifecycleResponse.newBuilder().setState(state)
        val execute = ExecuteResponse.newBuilder().apply {
            when (request.execute.operationCase) {
                ExecuteRequest.OperationCase.INITIALIZE_CORE -> setInitializeCore(lifecycle)
                ExecuteRequest.OperationCase.FLUSH_CORE -> setFlushCore(lifecycle)
                ExecuteRequest.OperationCase.CLOSE_CORE -> setCloseCore(lifecycle)
                else -> error("unexpected test operation")
            }
        }
        return envelope(request).setExecute(execute).build()
    }

    private fun errorResponse(
        request: RequestEnvelope,
        retryable: Boolean,
        message: String,
    ): ResponseEnvelope = envelope(request).setError(
        StructuredError.newBuilder()
            .setCode(ErrorCode.ERROR_CODE_FAILED_PRECONDITION)
            .setOrigin(ErrorOrigin.ERROR_ORIGIN_CORE)
            .setMessage(message)
            .setRetryable(retryable),
    ).build()

    private fun envelope(request: RequestEnvelope): ResponseEnvelope.Builder = ResponseEnvelope.newBuilder()
        .setProtocolVersion(AndroidControlV1Dispatcher.PROTOCOL_VERSION)
        .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
        .setRequestId(request.requestId)
        .setCompletedUnixMs(NOW_MS + 1)

    private companion object {
        const val DATA_DIR = "/data/user/0/app.netpilot.android/no_backup/netpilot"
        const val NOW_MS = 1_735_689_600_000L
    }
}
