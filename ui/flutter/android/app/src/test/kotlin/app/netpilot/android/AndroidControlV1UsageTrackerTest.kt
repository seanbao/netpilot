package app.netpilot.android

import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.ErrorOrigin
import app.netpilot.contract.v1.FieldViolation
import app.netpilot.contract.v1.Operation
import app.netpilot.contract.v1.SchemaMetadata
import app.netpilot.contract.v1.StructuredError
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Test
import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit

class AndroidControlV1UsageTrackerTest {
    @After
    fun resetTracker() {
        AndroidControlV1UsageTracker.resetForConnectedTest()
    }

    @Test
    fun recordsNegotiationIdentityAndTheThreeProductionReads() {
        AndroidControlV1UsageTracker.resetForConnectedTest()

        AndroidControlV1UsageTracker.negotiated(
            SchemaMetadata.SCHEMA_FINGERPRINT,
            "netpilot-flutter",
        )
        AndroidControlV1UsageTracker.attempted(Operation.OPERATION_LOAD_UI_PREFERENCES)
        AndroidControlV1UsageTracker.executed(Operation.OPERATION_LOAD_UI_PREFERENCES)
        AndroidControlV1UsageTracker.attempted(
            Operation.OPERATION_GET_NOTIFICATION_PERMISSION_STATUS,
        )
        AndroidControlV1UsageTracker.executed(
            Operation.OPERATION_GET_NOTIFICATION_PERMISSION_STATUS,
        )
        AndroidControlV1UsageTracker.attempted(Operation.OPERATION_GET_TUNNEL_STATUS)
        AndroidControlV1UsageTracker.attempted(Operation.OPERATION_GET_TUNNEL_STATUS)
        AndroidControlV1UsageTracker.executed(Operation.OPERATION_GET_TUNNEL_STATUS)
        AndroidControlV1UsageTracker.executed(Operation.OPERATION_GET_TUNNEL_STATUS)

        val snapshot = AndroidControlV1UsageTracker.snapshot()
        assertEquals(1L, snapshot.negotiationCount)
        assertEquals(SchemaMetadata.SCHEMA_FINGERPRINT, snapshot.schemaFingerprint)
        assertEquals("netpilot-flutter", snapshot.clientName)
        assertEquals(1L, snapshot.attemptCounts[Operation.OPERATION_LOAD_UI_PREFERENCES])
        assertEquals(1L, snapshot.operationCounts[Operation.OPERATION_LOAD_UI_PREFERENCES])
        assertEquals(
            1L,
            snapshot.operationCounts[Operation.OPERATION_GET_NOTIFICATION_PERMISSION_STATUS],
        )
        assertEquals(2L, snapshot.operationCounts[Operation.OPERATION_GET_TUNNEL_STATUS])
    }

    @Test
    fun resetClearsIdentityAndCounters() {
        AndroidControlV1UsageTracker.negotiated("fingerprint", "client")
        AndroidControlV1UsageTracker.attempted(Operation.OPERATION_GET_TUNNEL_STATUS)
        AndroidControlV1UsageTracker.executed(Operation.OPERATION_GET_TUNNEL_STATUS)
        AndroidControlV1UsageTracker.failed(
            Operation.OPERATION_GET_TUNNEL_STATUS,
            failure(),
        )

        AndroidControlV1UsageTracker.resetForConnectedTest()

        val snapshot = AndroidControlV1UsageTracker.snapshot()
        assertEquals(0L, snapshot.negotiationCount)
        assertEquals("", snapshot.schemaFingerprint)
        assertEquals("", snapshot.clientName)
        assertEquals(emptyMap<Operation, Long>(), snapshot.attemptCounts)
        assertEquals(emptyMap<Operation, Long>(), snapshot.operationCounts)
        assertEquals(emptyMap<Operation, Long>(), snapshot.failureCounts)
        assertEquals(null, snapshot.lastFailureOperation)
        assertEquals(null, snapshot.lastFailureCode)
        assertEquals(null, snapshot.lastFailureOrigin)
        assertEquals("", snapshot.lastFailureMessage)
        assertEquals(emptyMap<String, String>(), snapshot.lastFailureViolations)
    }

    @Test
    fun recordsFailureCountsAndLastStructuredError() {
        AndroidControlV1UsageTracker.attempted(Operation.OPERATION_LIST_PROFILES)
        AndroidControlV1UsageTracker.failed(
            Operation.OPERATION_LIST_PROFILES,
            failure(
                origin = ErrorOrigin.ERROR_ORIGIN_CORE,
                message = "core read failed",
                field = "execute.list_profiles",
                description = "workspace unavailable",
            ),
        )

        val snapshot = AndroidControlV1UsageTracker.snapshot()
        assertEquals(1L, snapshot.attemptCounts[Operation.OPERATION_LIST_PROFILES])
        assertEquals(1L, snapshot.failureCounts[Operation.OPERATION_LIST_PROFILES])
        assertEquals(Operation.OPERATION_LIST_PROFILES, snapshot.lastFailureOperation)
        assertEquals(ErrorCode.ERROR_CODE_INTERNAL, snapshot.lastFailureCode)
        assertEquals(ErrorOrigin.ERROR_ORIGIN_CORE, snapshot.lastFailureOrigin)
        assertEquals("core read failed", snapshot.lastFailureMessage)
        assertEquals(
            mapOf("execute.list_profiles" to "workspace unavailable"),
            snapshot.lastFailureViolations,
        )
    }

    @Test
    fun typedSnapshotPreservesOperationAndFailureDimensions() {
        AndroidControlV1UsageTracker.resetForConnectedTest()
        AndroidControlV1UsageTracker.negotiated("fingerprint", "client")
        AndroidControlV1UsageTracker.attempted(Operation.OPERATION_LOAD_UI_PREFERENCES)
        AndroidControlV1UsageTracker.attempted(Operation.OPERATION_LIST_PROFILES)
        AndroidControlV1UsageTracker.executed(Operation.OPERATION_LOAD_UI_PREFERENCES)
        AndroidControlV1UsageTracker.failed(
            Operation.OPERATION_LIST_PROFILES,
            failure(
                code = ErrorCode.ERROR_CODE_UNAVAILABLE,
                message = "workspace unavailable",
            ),
        )

        val snapshot = AndroidControlV1UsageTracker.snapshot()
        assertEquals(1L, snapshot.negotiationCount)
        assertEquals("fingerprint", snapshot.schemaFingerprint)
        assertEquals("client", snapshot.clientName)
        assertEquals(
            mapOf(
                Operation.OPERATION_LOAD_UI_PREFERENCES to 1L,
                Operation.OPERATION_LIST_PROFILES to 1L,
            ),
            snapshot.attemptCounts,
        )
        assertEquals(
            mapOf(Operation.OPERATION_LOAD_UI_PREFERENCES to 1L),
            snapshot.operationCounts,
        )
        assertEquals(
            mapOf(Operation.OPERATION_LIST_PROFILES to 1L),
            snapshot.failureCounts,
        )
        assertEquals(Operation.OPERATION_LIST_PROFILES, snapshot.lastFailureOperation)
        assertEquals(ErrorCode.ERROR_CODE_UNAVAILABLE, snapshot.lastFailureCode)
        assertEquals(ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST, snapshot.lastFailureOrigin)
        assertEquals("workspace unavailable", snapshot.lastFailureMessage)
        assertEquals(emptyMap<String, String>(), snapshot.lastFailureViolations)
    }

    @Test
    fun concurrentEventsPublishExactImmutableSnapshots() {
        val workers = 8
        val eventsPerWorker = 250
        val ready = CountDownLatch(workers)
        val start = CountDownLatch(1)
        val executor = Executors.newFixedThreadPool(workers)
        try {
            val futures = (0 until workers).map {
                executor.submit {
                    ready.countDown()
                    check(start.await(2, TimeUnit.SECONDS))
                    repeat(eventsPerWorker) {
                        AndroidControlV1UsageTracker.attempted(Operation.OPERATION_LIST_PROFILES)
                    }
                }
            }
            assertEquals(true, ready.await(2, TimeUnit.SECONDS))
            start.countDown()
            futures.forEach { it.get(5, TimeUnit.SECONDS) }

            val first = AndroidControlV1UsageTracker.snapshot()
            assertEquals(
                (workers * eventsPerWorker).toLong(),
                first.attemptCounts[Operation.OPERATION_LIST_PROFILES],
            )

            AndroidControlV1UsageTracker.attempted(Operation.OPERATION_GET_TUNNEL_STATUS)
            val second = AndroidControlV1UsageTracker.snapshot()
            assertEquals(null, first.attemptCounts[Operation.OPERATION_GET_TUNNEL_STATUS])
            assertEquals(1L, second.attemptCounts[Operation.OPERATION_GET_TUNNEL_STATUS])
        } finally {
            start.countDown()
            executor.shutdownNow()
        }
    }

    @Test
    fun recordsEveryActualVerificationActionIncludingContextWithoutRetainingPayload() {
        AndroidControlV1UsageTracker.resetForConnectedTest()
        val actions = app.netpilot.contract.v1.VerifyRuntimeTargetRequest.ActionCase.values()
        for (action in actions) {
            AndroidControlV1UsageTracker.observedAction(
                action.name,
                false,
                Operation.OPERATION_VERIFY_RUNTIME_TARGET,
            )
        }
        val original = AndroidControlV1UsageTracker.snapshot()
        assertEquals(actions.associate { it.name to 1L }, original.verificationActionAttempts)
        assertEquals(1L, original.verificationActionAttempts["CONTEXT"])
        assertEquals(emptyMap<Operation, Long>(), original.mutationRefAttempts)
        assertEquals(emptyMap<Operation, Long>(), original.attemptCounts)
        AndroidControlV1UsageTracker.observedAction("CONTEXT", false, Operation.OPERATION_VERIFY_RUNTIME_TARGET)
        assertEquals(1L, original.verificationActionAttempts["CONTEXT"])
        assertEquals(2L, AndroidControlV1UsageTracker.snapshot().verificationActionAttempts["CONTEXT"])
        AndroidControlV1UsageTracker.resetForConnectedTest()
        assertEquals(emptyMap<String, Long>(), AndroidControlV1UsageTracker.snapshot().verificationActionAttempts)
    }

    private fun failure(
        code: ErrorCode = ErrorCode.ERROR_CODE_INTERNAL,
        origin: ErrorOrigin = ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
        message: String = "platform provider failed",
        field: String = "",
        description: String = "",
    ): StructuredError = StructuredError.newBuilder()
        .setCode(code)
        .setOrigin(origin)
        .setMessage(message)
        .apply {
            if (field.isNotEmpty()) {
                addFieldViolations(
                    FieldViolation.newBuilder()
                        .setField(field)
                        .setDescription(description),
                )
            }
        }
        .build()
}
