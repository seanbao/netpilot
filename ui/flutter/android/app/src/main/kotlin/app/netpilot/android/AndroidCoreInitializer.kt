package app.netpilot.android

import app.netpilot.contract.v1.CloseCoreRequest
import app.netpilot.contract.v1.CoreLifecycleResponse
import app.netpilot.contract.v1.CoreLifecycleState
import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.ErrorOrigin
import app.netpilot.contract.v1.ExecuteRequest
import app.netpilot.contract.v1.FlushCoreRequest
import app.netpilot.contract.v1.InitializeCoreRequest
import app.netpilot.contract.v1.Operation
import app.netpilot.contract.v1.RequestEnvelope
import app.netpilot.contract.v1.ResponseEnvelope
import app.netpilot.contract.v1.SchemaMetadata
import app.netpilot.contract.v1.StructuredError
import com.google.protobuf.InvalidProtocolBufferException
import java.io.File
import java.util.UUID

internal fun interface AndroidCoreInitialization {
    fun ensureInitialized()
}

/** Typed lifecycle boundary that deliberately does not depend on an initialized Core. */
internal interface AndroidCoreLifecyclePort {
    fun initialize(dataDir: String): CoreLifecycleResponse

    fun flush(): CoreLifecycleResponse

    fun close(): CoreLifecycleResponse
}

/**
 * Binary OP100/101/102 client used before or while changing the Core lifecycle state.
 *
 * The envelope is encoded once and only transport uncertainty or an explicitly retryable Core
 * error can replay those exact bytes. Received envelope and result invariants fail closed.
 */
internal class AndroidBinaryCoreLifecycleClient(
    private val executeCoreControlV1: (ByteArray) -> ByteArray,
    private val nowMs: () -> Long = System::currentTimeMillis,
    private val requestID: () -> String = {
        "core-lifecycle:${UUID.randomUUID().toString().replace("-", "").lowercase()}"
    },
    private val maxAttempts: Int = DEFAULT_MAX_ATTEMPTS,
) : AndroidCoreLifecyclePort {
    init {
        require(maxAttempts in 1..MAX_ATTEMPTS)
    }

    override fun initialize(dataDir: String): CoreLifecycleResponse {
        validateCoreDataDir(dataDir)
        return execute(
            operation = Operation.OPERATION_INITIALIZE_CORE,
            request = ExecuteRequest.newBuilder().setInitializeCore(
                InitializeCoreRequest.newBuilder().setDataDir(dataDir),
            ).build(),
            expectedState = CoreLifecycleState.CORE_LIFECYCLE_STATE_INITIALIZED,
        )
    }

    override fun flush(): CoreLifecycleResponse = execute(
        operation = Operation.OPERATION_FLUSH_CORE,
        request = ExecuteRequest.newBuilder().setFlushCore(FlushCoreRequest.getDefaultInstance()).build(),
        expectedState = CoreLifecycleState.CORE_LIFECYCLE_STATE_FLUSHED,
    )

    override fun close(): CoreLifecycleResponse = execute(
        operation = Operation.OPERATION_CLOSE_CORE,
        request = ExecuteRequest.newBuilder().setCloseCore(CloseCoreRequest.getDefaultInstance()).build(),
        expectedState = CoreLifecycleState.CORE_LIFECYCLE_STATE_CLOSED,
    )

    internal fun execute(
        operation: Operation,
        request: ExecuteRequest,
        expectedState: CoreLifecycleState,
    ): CoreLifecycleResponse {
        require(operation in LIFECYCLE_OPERATIONS)
        require(request.operationCase.number == operation.number)
        require(expectedState == operation.expectedLifecycleState())
        val now = nowMs()
        require(now > 0)
        val envelope = RequestEnvelope.newBuilder()
            .setProtocolVersion(AndroidControlV1Dispatcher.PROTOCOL_VERSION)
            .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
            .setRequestId(requestID())
            .setDeadlineUnixMs(Math.addExact(now, REQUEST_TIMEOUT_MS))
            .setExecute(request)
            .build()
        validateRequest(envelope)
        val encoded = envelope.toByteArray()
        require(encoded.isNotEmpty() && encoded.size <= AndroidControlV1Dispatcher.MAX_REQUEST_BYTES)

        var lastFailure: Exception? = null
        repeat(maxAttempts) { attempt ->
            val raw = try {
                executeCoreControlV1(encoded.copyOf())
            } catch (failure: Exception) {
                lastFailure = failure
                if (attempt + 1 >= maxAttempts) throw failure
                return@repeat
            }
            val response = parseResponse(envelope, raw)
            if (response.hasError()) {
                val failure = response.error.toOperationException()
                if (!response.error.retryable || attempt + 1 >= maxAttempts) throw failure
                lastFailure = failure
                return@repeat
            }
            if (!response.hasExecute() || response.execute.resultCase.number != operation.number) {
                throw data("execute.result", "Core returned a different lifecycle operation")
            }
            val lifecycle = when (operation) {
                Operation.OPERATION_INITIALIZE_CORE -> response.execute.initializeCore
                Operation.OPERATION_FLUSH_CORE -> response.execute.flushCore
                Operation.OPERATION_CLOSE_CORE -> response.execute.closeCore
                else -> error("unsupported lifecycle operation: $operation")
            }
            if (lifecycle.state != expectedState) {
                throw data("execute.${operation.lifecycleField()}.state", "Core lifecycle state differs from the request")
            }
            return lifecycle
        }
        throw requireNotNull(lastFailure)
    }

    private fun validateRequest(request: RequestEnvelope) {
        require(request.hasProtocolVersion() && request.protocolVersion == AndroidControlV1Dispatcher.PROTOCOL_VERSION)
        require(request.hasSchemaFingerprint() && request.schemaFingerprint == SchemaMetadata.SCHEMA_FINGERPRINT)
        require(request.hasRequestId() && REQUEST_ID.matches(request.requestId))
        require(request.hasDeadlineUnixMs() && request.deadlineUnixMs > 0)
        require(!request.hasMutationRef() && !request.hasTraceContext() && request.hasExecute())
    }

    private fun parseResponse(request: RequestEnvelope, raw: ByteArray): ResponseEnvelope {
        if (raw.isEmpty() || raw.size > AndroidControlV1Dispatcher.MAX_RESPONSE_BYTES) {
            throw data("core.response", "Core lifecycle response size is invalid")
        }
        val response = try {
            ResponseEnvelope.parseFrom(raw)
        } catch (failure: InvalidProtocolBufferException) {
            throw data("core.response", "Core lifecycle response is not protobuf", failure)
        }
        if (!response.hasProtocolVersion() || response.protocolVersion != request.protocolVersion) {
            throw data("protocol_version", "Core lifecycle response protocol version differs")
        }
        if (!response.hasSchemaFingerprint() || response.schemaFingerprint != request.schemaFingerprint) {
            throw data("schema_fingerprint", "Core lifecycle response schema differs")
        }
        if (!response.hasRequestId() || response.requestId != request.requestId) {
            throw data("request_id", "Core lifecycle response is correlated to another request")
        }
        if (!response.hasCompletedUnixMs() || response.completedUnixMs <= 0) {
            throw data("completed_unix_ms", "Core lifecycle response completion time is invalid")
        }
        if (response.hasTraceContext() != request.hasTraceContext()) {
            throw data("trace_context", "Core lifecycle response trace context differs")
        }
        return response
    }

    private fun StructuredError.toOperationException(): AndroidControlV1OperationException =
        AndroidControlV1OperationException(
            code = code.takeUnless {
                it == ErrorCode.ERROR_CODE_UNSPECIFIED || it == ErrorCode.UNRECOGNIZED
            } ?: ErrorCode.ERROR_CODE_INTERNAL,
            origin = origin.takeUnless {
                it == ErrorOrigin.ERROR_ORIGIN_UNSPECIFIED || it == ErrorOrigin.UNRECOGNIZED
            } ?: ErrorOrigin.ERROR_ORIGIN_CORE,
            message = message.takeIf(String::isNotBlank) ?: "Core lifecycle operation failed",
            retryable = retryable,
            violations = fieldViolationsList,
        )

    private fun data(
        field: String,
        message: String,
        cause: Throwable? = null,
    ): AndroidControlV1ProviderDataException =
        AndroidControlV1ProviderDataException(field, message).also { failure ->
            cause?.let(failure::initCause)
        }

    private fun Operation.expectedLifecycleState(): CoreLifecycleState = when (this) {
        Operation.OPERATION_INITIALIZE_CORE -> CoreLifecycleState.CORE_LIFECYCLE_STATE_INITIALIZED
        Operation.OPERATION_FLUSH_CORE -> CoreLifecycleState.CORE_LIFECYCLE_STATE_FLUSHED
        Operation.OPERATION_CLOSE_CORE -> CoreLifecycleState.CORE_LIFECYCLE_STATE_CLOSED
        else -> error("unsupported lifecycle operation: $this")
    }

    private fun Operation.lifecycleField(): String = when (this) {
        Operation.OPERATION_INITIALIZE_CORE -> "initialize_core"
        Operation.OPERATION_FLUSH_CORE -> "flush_core"
        Operation.OPERATION_CLOSE_CORE -> "close_core"
        else -> error("unsupported lifecycle operation: $this")
    }

    private companion object {
        const val REQUEST_TIMEOUT_MS = 5_000L
        const val DEFAULT_MAX_ATTEMPTS = 2
        const val MAX_ATTEMPTS = 3
        val REQUEST_ID = Regex("[A-Za-z0-9._:-]{1,64}")
        val LIFECYCLE_OPERATIONS = setOf(
            Operation.OPERATION_INITIALIZE_CORE,
            Operation.OPERATION_FLUSH_CORE,
            Operation.OPERATION_CLOSE_CORE,
        )
    }
}

internal class AndroidCoreInitializer(
    private val dataDirProvider: () -> String,
    private val setupRuntime: () -> Unit,
    private val lifecycle: AndroidCoreLifecyclePort,
) : AndroidCoreInitialization {
    private val lock = Any()

    @Volatile
    private var initialized = false

    override fun ensureInitialized() {
        if (initialized) return
        synchronized(lock) {
            if (initialized) return
            val dataDir = dataDirProvider().also(::validateCoreDataDir)
            setupRuntime()
            lifecycle.initialize(dataDir)
            initialized = true
        }
    }
}

private fun validateCoreDataDir(value: String) {
    val utf8 = value.toByteArray(Charsets.UTF_8)
    require(
        value.isNotBlank() &&
            value == value.trim() &&
            value.none(Char::isISOControl) &&
            utf8.size <= MAX_CORE_DATA_DIR_BYTES &&
            utf8.toString(Charsets.UTF_8) == value,
    ) {
        "Core data directory is invalid"
    }
    val file = File(value)
    require(file.isAbsolute) { "Core data directory must be absolute" }
    require(file.normalize().path == value) { "Core data directory must be normalized" }
}

private const val MAX_CORE_DATA_DIR_BYTES = 4096
