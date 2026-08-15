package app.netpilot.android

import app.netpilot.contract.v1.CancelDisposition
import app.netpilot.contract.v1.CancelRequest
import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.ErrorOrigin
import app.netpilot.contract.v1.ExecuteRequest
import app.netpilot.contract.v1.ExecuteResponse
import app.netpilot.contract.v1.MutationReceipt
import app.netpilot.contract.v1.MutationRef
import app.netpilot.contract.v1.MutationState
import app.netpilot.contract.v1.NegotiateRequest
import app.netpilot.contract.v1.Operation
import app.netpilot.contract.v1.Platform
import app.netpilot.contract.v1.ProfileContentDescriptor
import app.netpilot.contract.v1.ProfileContentLease
import app.netpilot.contract.v1.RequestEnvelope
import app.netpilot.contract.v1.ResponseEnvelope
import app.netpilot.contract.v1.SaveProfileRequest
import app.netpilot.contract.v1.SaveProfileResponse
import app.netpilot.contract.v1.SchemaMetadata
import java.security.MessageDigest
import java.util.concurrent.CompletableFuture
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import java.util.concurrent.atomic.AtomicReference
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidControlV1HostDispatcherDurableMutationTest {
    @Test
    fun `host deadline allows late durable commit and same-ref replay without duplicate effect`() {
        val durable = BlockingDurableCorePort()
        val dispatcher = AndroidControlV1Dispatcher(
            providers = AndroidControlV1ReadProviders(
                uiPreferences = AndroidUiPreferencesProvider {
                    mapOf("language" to "en", "smart_routing" to true)
                },
                notificationPermission = AndroidNotificationPermissionStatusProvider {
                    mapOf("granted" to true, "required" to false, "requested" to false)
                },
                tunnelStatus = AndroidTunnelStatusProvider { error("unused") },
                coreRuntimeOperations = TestCoreOperations(durable::execute),
            ),
            hostInfo = AndroidControlV1HostInfo("android-test", "core-test", 11),
            nowMs = { NOW },
        )
        // Smallest topology that preserves the production policy: one provider
        // admission plus one slot reserved for the bounded fast lane.
        val coordinator = AndroidControlV1HostCoordinator(
            dispatcher = dispatcher,
            nowMs = { NOW },
            fastQueueCapacity = 1,
            maxAdmittedRequests = 2,
        )
        var terminated = false
        try {
            negotiate(coordinator)
            val execute = ExecuteRequest.newBuilder()
                .setSaveProfile(
                    SaveProfileRequest.newBuilder()
                        .setSourceName("durable.yaml")
                        .setContentDescriptor(profileContentDescriptor()),
                )
                .build()
            val ref = mutationRef(execute)

            val firstCallbacks = AtomicInteger(0)
            val firstCallbackThread = AtomicReference<String>()
            val first = submit(
                coordinator,
                mutationRequest("durable-first", NOW + 500, ref, execute),
                firstCallbacks,
                firstCallbackThread,
            )
            assertEquals(AndroidControlV1Admission.ACCEPTED, first.admission)
            assertTrue("durable provider did not start", durable.started.await(1, TimeUnit.SECONDS))

            val capacityCallbacks = AtomicInteger(0)
            val capacity = submit(
                coordinator,
                mutationRequest("durable-capacity", NOW + 5_000, ref, execute),
                capacityCallbacks,
            )
            assertEquals(AndroidControlV1Admission.REJECTED_CAPACITY, capacity.admission)
            assertError(
                capacity.response.get(1, TimeUnit.SECONDS),
                requestID = "durable-capacity",
                code = ErrorCode.ERROR_CODE_UNAVAILABLE,
            )
            assertEquals(1, capacityCallbacks.get())
            assertEquals(1, durable.executeCalls.get())

            val cancelCallbacks = AtomicInteger(0)
            val cancelCallbackThread = AtomicReference<String>()
            val cancel = submit(
                coordinator,
                cancelRequest("durable-cancel", "durable-first"),
                cancelCallbacks,
                cancelCallbackThread,
            )
            assertEquals(AndroidControlV1Admission.ACCEPTED, cancel.admission)
            val cancelResponse = cancel.response.get(1, TimeUnit.SECONDS)
            assertEquals(ResponseEnvelope.ResponseCase.CANCEL, cancelResponse.responseCase)
            assertEquals(
                CancelDisposition.CANCEL_DISPOSITION_NOT_CANCELLABLE,
                cancelResponse.cancel.disposition,
            )
            assertEquals(1, cancelCallbacks.get())
            assertEquals("netpilot-control-v1-reply", cancelCallbackThread.get())

            val timedOut = first.response.get(2, TimeUnit.SECONDS)
            assertError(
                timedOut,
                requestID = "durable-first",
                code = ErrorCode.ERROR_CODE_DEADLINE_EXCEEDED,
            )
            assertEquals(ErrorOrigin.ERROR_ORIGIN_TRANSPORT, timedOut.error.origin)
            assertTrue(timedOut.error.message.contains("awaiting the Android host"))
            assertEquals("netpilot-control-v1-reply", firstCallbackThread.get())
            assertEquals(1, firstCallbacks.get())
            assertEquals(0, durable.businessEffects.get())

            durable.release.countDown()
            assertTrue("late durable completion did not finish", durable.completed.await(1, TimeUnit.SECONDS))
            assertEquals(1, durable.businessEffects.get())
            assertEquals(
                CancelDisposition.CANCEL_DISPOSITION_ALREADY_COMPLETED,
                awaitCancelDisposition(coordinator, "durable-first"),
            )
            assertEquals(1, firstCallbacks.get())

            val replayAdmission = awaitProviderAdmission(coordinator, ref, execute)
            val replay = replayAdmission.submission
            val replayCallbacks = replayAdmission.callbacks
            val replayCallbackThread = replayAdmission.callbackThread
            assertEquals(AndroidControlV1Admission.ACCEPTED, replay.admission)
            val replayResponse = replay.response.get(1, TimeUnit.SECONDS)
            assertEquals(ResponseEnvelope.ResponseCase.EXECUTE, replayResponse.responseCase)
            assertEquals(replayAdmission.requestID, replayResponse.requestId)
            assertEquals(ref, replayResponse.execute.saveProfile.mutation.ref)
            assertEquals(
                MutationState.MUTATION_STATE_COMMITTED,
                replayResponse.execute.saveProfile.mutation.state,
            )
            assertEquals(2, durable.executeCalls.get())
            assertEquals(1, durable.businessEffects.get())
            assertEquals(1, firstCallbacks.get())
            assertEquals(1, replayCallbacks.get())
            assertEquals("netpilot-control-v1-reply", replayCallbackThread.get())
        } finally {
            durable.release.countDown()
            coordinator.close()
            terminated = coordinator.awaitTermination(2_000)
        }
        assertTrue("owned execution/deadline/reply lanes did not terminate", terminated)
    }

    private fun negotiate(coordinator: AndroidControlV1HostCoordinator) {
        val request = envelope("durable-negotiate", NOW + 5_000)
            .setNegotiate(
                NegotiateRequest.newBuilder()
                    .addSupportedProtocolVersions(1)
                    .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
                    .setClientName("host-dispatcher-durable-test")
                    .setClientVersion("1")
                    .setPlatform(Platform.PLATFORM_ANDROID)
                    .addRequestedOperations(Operation.OPERATION_SAVE_PROFILE),
            )
            .build()
            .toByteArray()
        val response = submit(coordinator, request).response.get(1, TimeUnit.SECONDS)
        assertEquals(ResponseEnvelope.ResponseCase.NEGOTIATE, response.responseCase)
    }

    private fun mutationRequest(
        requestID: String,
        deadline: Long,
        ref: MutationRef,
        execute: ExecuteRequest,
    ): ByteArray = envelope(requestID, deadline)
        .setMutationRef(ref)
        .setProfileContentLease(profileContentLease(execute.saveProfile.contentDescriptor))
        .setExecute(execute)
        .build()
        .toByteArray()

    private fun cancelRequest(requestID: String, targetRequestID: String): ByteArray =
        envelope(requestID, NOW + 5_000)
            .setCancel(CancelRequest.newBuilder().setTargetRequestId(targetRequestID))
            .build()
            .toByteArray()

    private fun envelope(requestID: String, deadline: Long): RequestEnvelope.Builder =
        RequestEnvelope.newBuilder()
            .setProtocolVersion(1)
            .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
            .setRequestId(requestID)
            .setDeadlineUnixMs(deadline)

    private fun mutationRef(execute: ExecuteRequest): MutationRef {
        check(execute.operationCase == ExecuteRequest.OperationCase.SAVE_PROFILE)
        val fingerprint =
            AndroidControlV1MutationCanonicalizer.canonicalize(execute).fingerprint
        val expires = NOW + TimeUnit.DAYS.toMillis(1)
        return MutationRef.newBuilder()
            .setLogicalId("m1:$NOW:$expires:1234567890abcdef1234567890abcdef")
            .setOperation(Operation.OPERATION_SAVE_PROFILE)
            .setPayloadFingerprint(fingerprint)
            .setCreatedUnixMs(NOW)
            .setExpiresUnixMs(expires)
            .build()
    }

    private fun profileContentDescriptor(): ProfileContentDescriptor {
        val bytes = "rules: []".toByteArray(Charsets.UTF_8)
        return try {
            ProfileContentDescriptor.newBuilder()
                .setContentSizeBytes(bytes.size.toLong())
                .setContentSha256("sha256:${sha256(bytes)}")
                .build()
        } finally {
            bytes.fill(0)
        }
    }

    private fun profileContentLease(
        descriptor: ProfileContentDescriptor,
    ): ProfileContentLease =
        ProfileContentLease.newBuilder()
            .setOpaqueToken(
                "pc1:$NOW:${NOW + 30L * 60L * 1_000L}:${"8".repeat(32)}",
            )
            .setDescriptor(descriptor)
            .setCreatedUnixMs(NOW)
            .setExpiresUnixMs(NOW + 30L * 60L * 1_000L)
            .build()

    private fun submit(
        coordinator: AndroidControlV1HostCoordinator,
        request: ByteArray,
        callbackCount: AtomicInteger = AtomicInteger(0),
        callbackThread: AtomicReference<String>? = null,
    ): Submission {
        val response = CompletableFuture<ResponseEnvelope>()
        val admission = coordinator.submit(request) { bytes ->
            callbackCount.incrementAndGet()
            callbackThread?.set(Thread.currentThread().name)
            response.complete(ResponseEnvelope.parseFrom(bytes))
        }
        return Submission(admission, response)
    }

    private fun awaitCancelDisposition(
        coordinator: AndroidControlV1HostCoordinator,
        targetRequestID: String,
    ): CancelDisposition {
        var last = CancelDisposition.CANCEL_DISPOSITION_UNSPECIFIED
        repeat(200) { attempt ->
            val response = submit(
                coordinator,
                cancelRequest("durable-completion-$attempt", targetRequestID),
            ).response.get(1, TimeUnit.SECONDS)
            assertEquals(ResponseEnvelope.ResponseCase.CANCEL, response.responseCase)
            last = response.cancel.disposition
            if (last == CancelDisposition.CANCEL_DISPOSITION_ALREADY_COMPLETED) {
                return last
            }
            Thread.sleep(5)
        }
        error("request ledger did not complete; last disposition=$last")
    }

    /** The provider permit is released after execute returns, slightly after its durable ledger. */
    private fun awaitProviderAdmission(
        coordinator: AndroidControlV1HostCoordinator,
        ref: MutationRef,
        execute: ExecuteRequest,
    ): ReplayAdmission {
        repeat(200) { attempt ->
            val requestID = "durable-replay-$attempt"
            val callbacks = AtomicInteger(0)
            val callbackThread = AtomicReference<String>()
            val submission = submit(
                coordinator,
                mutationRequest(requestID, NOW + 5_000, ref, execute),
                callbacks,
                callbackThread,
            )
            if (submission.admission == AndroidControlV1Admission.ACCEPTED) {
                return ReplayAdmission(requestID, submission, callbacks, callbackThread)
            }
            assertEquals(AndroidControlV1Admission.REJECTED_CAPACITY, submission.admission)
            assertError(
                submission.response.get(1, TimeUnit.SECONDS),
                requestID,
                ErrorCode.ERROR_CODE_UNAVAILABLE,
            )
            assertEquals(1, callbacks.get())
            Thread.sleep(5)
        }
        error("provider admission did not recover after the late durable completion")
    }

    private fun assertError(
        response: ResponseEnvelope,
        requestID: String,
        code: ErrorCode,
    ) {
        assertEquals(requestID, response.requestId)
        assertEquals(ResponseEnvelope.ResponseCase.ERROR, response.responseCase)
        assertEquals(code, response.error.code)
    }

    private fun sha256(value: ByteArray): String =
        MessageDigest.getInstance("SHA-256")
            .digest(value)
            .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) }

    private data class Submission(
        val admission: AndroidControlV1Admission,
        val response: CompletableFuture<ResponseEnvelope>,
    )

    private data class ReplayAdmission(
        val requestID: String,
        val submission: Submission,
        val callbacks: AtomicInteger,
        val callbackThread: AtomicReference<String>,
    )

    private class BlockingDurableCorePort {
        val started = CountDownLatch(1)
        val release = CountDownLatch(1)
        val completed = CountDownLatch(1)
        val executeCalls = AtomicInteger(0)
        val businessEffects = AtomicInteger(0)

        private val lock = Any()
        private var boundRef: MutationRef? = null
        private var committed: ExecuteResponse? = null

        fun execute(envelope: RequestEnvelope): ExecuteResponse {
            val ref = envelope.mutationRef
            val request = envelope.execute
            executeCalls.incrementAndGet()
            synchronized(lock) {
                val existingRef = boundRef
                if (existingRef == null) {
                    boundRef = ref
                } else {
                    check(existingRef == ref) { "logical mutation was rebound" }
                }
                committed?.let { return it }
            }

            started.countDown()
            awaitIgnoringInterrupts(release)
            val response = committedResponse(ref, request)
            synchronized(lock) {
                committed?.let { return it }
                businessEffects.incrementAndGet()
                committed = response
            }
            completed.countDown()
            return response
        }

        private fun committedResponse(ref: MutationRef, request: ExecuteRequest): ExecuteResponse {
            check(request.operationCase == ExecuteRequest.OperationCase.SAVE_PROFILE)
            val receipt = MutationReceipt.newBuilder()
                .setRef(ref)
                .setState(MutationState.MUTATION_STATE_COMMITTED)
                .setStateVersion(testCoreStateVersionProto(7))
                .setTerminalUnixMs(ref.createdUnixMs + 1)
                .build()
            return ExecuteResponse.newBuilder()
                .setSaveProfile(
                    SaveProfileResponse.newBuilder()
                        .setProfileId("profile-durable")
                        .setMutation(receipt),
                )
                .build()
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
            if (interrupted) {
                Thread.currentThread().interrupt()
            }
        }
    }

    private companion object {
        const val NOW = 1_735_689_600_000L
    }
}
