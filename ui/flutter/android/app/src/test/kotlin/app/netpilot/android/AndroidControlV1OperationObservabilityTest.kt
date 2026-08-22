package app.netpilot.android

import app.netpilot.contract.v1.*
import java.io.File
import java.nio.channels.FileChannel
import java.nio.file.Files
import java.nio.file.StandardOpenOption
import java.util.concurrent.Executor
import org.junit.Assert.*
import org.junit.Test

/** Real binary admission and production observers; no native execution or network work. */
class AndroidControlV1OperationObservabilityTest {
    private var now = 1_800_000_000_000L

    @Test fun `intent dispatch counts durable slot outcomes without claiming rejected actions reached the store`() = observed {
        val directory = Files.createTempDirectory("intent-observation-").toFile()
        try {
            val store = AndroidTargetOperationIntentStore(File(directory, "private/intent.pb"), nowMs = { now },
                syncDirectory = { FileChannel.open(it.toPath(), StandardOpenOption.READ).use { channel -> channel.force(true) } })
            var calls = 0
            val instance = dispatcher(providers().copy(targetOperationIntents = AndroidControlV1TargetOperationIntentOperations {
                calls++
                store.execute(it)
            }))
            negotiate(instance, Operation.OPERATION_TARGET_OPERATION_INTENT)
            fun request(value: TargetOperationIntentRequest) = ExecuteRequest.newBuilder().setTargetOperationIntent(value).build()
            val read = request(TargetOperationIntentRequest.newBuilder().setRead(true).build())
            val empty = exchange(instance, envelope("intent-read", read)).execute.targetOperationIntent.snapshot
            val intent = clearIntent()
            val create = request(TargetOperationIntentRequest.newBuilder().setCreate(CreateTargetOperationIntent.newBuilder()
                .setExpectedRevision(empty.revision).setIntent(intent)).build())
            val savedResponse = exchange(instance, envelope("intent-create", create))
            assertFalse(savedResponse.hasError())
            val saved = savedResponse.execute.targetOperationIntent.snapshot
            assertEquals(intent, saved.intent)
            val delete = request(TargetOperationIntentRequest.newBuilder().setDelete(DeleteTargetOperationIntent.newBuilder()
                .setExpectedRevision(saved.revision).setExpectedIntentId(intent.intentId)
                .setExpectedIntentSha256(AndroidTargetOperationIntentStore.intentSHA256(intent))).build())

            assertError(exchange(instance, envelope("intent-schema", delete).setSchemaFingerprint("wrong")),
                ErrorCode.ERROR_CODE_PROTOCOL_MISMATCH, ErrorOrigin.ERROR_ORIGIN_TRANSPORT)
            assertError(exchange(instance, envelope("intent-wrapper", delete).setMutationRef(MutationRef.getDefaultInstance())),
                ErrorCode.ERROR_CODE_INVALID_ARGUMENT, ErrorOrigin.ERROR_ORIGIN_TRANSPORT)
            assertEquals(2, calls)
            assertEquals(mapOf("CREATE" to 1L), AndroidControlV1UsageTracker.snapshot().targetIntentActionAttempts)

            val conflicting = create.toBuilder().setTargetOperationIntent(create.targetOperationIntent.toBuilder()
                .setCreate(create.targetOperationIntent.create.toBuilder().setIntent(intent.toBuilder()
                    .setIntentId("toi1_" + "c".repeat(32))))).build()
            assertError(exchange(instance, envelope("intent-conflict", conflicting)),
                ErrorCode.ERROR_CODE_FAILED_PRECONDITION, ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST)
            assertEquals(saved, exchange(instance, envelope("intent-read-retained", read)).execute.targetOperationIntent.snapshot)
            val removed = exchange(instance, envelope("intent-delete", delete))
            assertFalse(removed.hasError())
            assertFalse(removed.execute.targetOperationIntent.snapshot.hasIntent())
            val malformed = request(TargetOperationIntentRequest.newBuilder().setRead(false).build())
            assertError(exchange(instance, envelope("intent-invalid", malformed)),
                ErrorCode.ERROR_CODE_INVALID_ARGUMENT, ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST)
            assertEquals(5, calls)
            assertCounts(Operation.OPERATION_TARGET_OPERATION_INTENT, attempts = 8, executed = 4, failed = 4)
            val usage = AndroidControlV1UsageTracker.snapshot()
            assertEquals(mapOf("CREATE" to 2L, "DELETE" to 1L), usage.targetIntentActionAttempts)
            assertEquals(mapOf(Operation.OPERATION_TARGET_OPERATION_INTENT to 1L), usage.mutationRefAttempts)
            assertTrue(usage.verificationActionAttempts.isEmpty())
            assertFalse(usage.toString().contains("private-target.example"))
            assertFalse(usage.toString().contains("Private profile display"))
        } finally {
            assertTrue(directory.deleteRecursively())
        }
    }

    @Test fun `DNS query and invalid ticket count actual broker outcomes while rejected envelopes remain provider free`() = observed {
        var providerCalls = 0
        var nativeCalls = 0
        var authorizeCalls = 0
        var workerCalls = 0
        val native = object : AndroidNativeDNSRecoveryPort {
            override fun run(encoded: String): String { nativeCalls++; error("query must not execute native work") }
            override fun query(ownerEpoch: String, captureID: String, recoveryID: String): String {
                nativeCalls++; error("unknown query must not call native")
            }
            override fun cancel(ownerEpoch: String, captureID: String, recoveryID: String) {
                nativeCalls++; error("query must not cancel native work")
            }
        }
        val broker = AndroidDNSRecoveryBroker(native, { authorizeCalls++; false }, Executor { workerCalls++ }, { now })
        var advanceDuringDispatch = false
        val provider = object : AndroidControlV1DNSRecoveryOperations {
            override fun execute(request: RecoverRuntimeDNSRequest): RecoverRuntimeDNSResponse {
                providerCalls++
                return broker.execute(request).also { if (advanceDuringDispatch) now += 5_001 }
            }
        }
        val instance = dispatcher(providers().copy(dnsRecoveryOperations = provider))
        negotiate(instance, Operation.OPERATION_RECOVER_RUNTIME_DNS)
        val execute = dnsQuery()
        val accepted = exchange(instance, envelope("dns-query", execute))
        assertFalse(accepted.hasError())
        assertEquals("not_found", accepted.execute.recoverRuntimeDns.disposition)
        assertFalse(accepted.execute.recoverRuntimeDns.cacheApplied)
        assertEquals(execute.recoverRuntimeDns.query, accepted.execute.recoverRuntimeDns.ticket)
        assertError(exchange(instance, envelope("dns-query", execute)),
            ErrorCode.ERROR_CODE_CONFLICT, ErrorOrigin.ERROR_ORIGIN_TRANSPORT)
        assertError(exchange(instance, envelope("dns-schema", execute).setSchemaFingerprint("wrong")),
            ErrorCode.ERROR_CODE_PROTOCOL_MISMATCH, ErrorOrigin.ERROR_ORIGIN_TRANSPORT)
        assertError(exchange(instance, envelope("dns-wrapper", execute).setMutationRef(MutationRef.getDefaultInstance())),
            ErrorCode.ERROR_CODE_INVALID_ARGUMENT, ErrorOrigin.ERROR_ORIGIN_TRANSPORT)
        assertEquals(1, providerCalls)

        val invalid = execute.toBuilder().setRecoverRuntimeDns(RecoverRuntimeDNSRequest.newBuilder()
            .setQuery(RuntimeDNSRecoveryTicket.newBuilder().setRecoveryId("recover:no-source"))).build()
        assertError(exchange(instance, envelope("dns-invalid-ticket", invalid)),
            ErrorCode.ERROR_CODE_INVALID_ARGUMENT, ErrorOrigin.ERROR_ORIGIN_TRANSPORT)
        advanceDuringDispatch = true
        assertError(exchange(instance, envelope("dns-post-dispatch-deadline", execute)),
            ErrorCode.ERROR_CODE_DEADLINE_EXCEEDED, ErrorOrigin.ERROR_ORIGIN_TRANSPORT)
        assertEquals(3, providerCalls)
        assertCounts(Operation.OPERATION_RECOVER_RUNTIME_DNS, attempts = 6, executed = 2, failed = 5)
        assertEquals(0, nativeCalls)
        assertEquals(0, authorizeCalls)
        assertEquals(0, workerCalls)
        val usage = AndroidControlV1UsageTracker.snapshot()
        assertEquals(mapOf(Operation.OPERATION_RECOVER_RUNTIME_DNS to 1L), usage.mutationRefAttempts)
        assertTrue(usage.targetIntentActionAttempts.isEmpty())
        assertTrue(usage.verificationActionAttempts.isEmpty())
        assertFalse(usage.toString().contains("recover:private-ticket"))
    }

    @Test fun `missing host providers report one failed attempt and no successful execution`() {
        for ((operation, execute) in operationRequests()) observed {
            val instance = dispatcher(providers())
            negotiate(instance, operation)
            assertError(exchange(instance, envelope("missing-provider", execute)),
                ErrorCode.ERROR_CODE_UNSUPPORTED_OPERATION, ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST)
            assertCounts(operation, attempts = 1, executed = 0, failed = 1)
            assertTrue(AndroidControlV1UsageTracker.snapshot().targetIntentActionAttempts.isEmpty())
        }
    }

    @Test fun `invalid provider receipts are failed attempts without successful execution or raw exception data`() {
        for ((operation, execute) in operationRequests()) observed {
            var calls = 0
            val instance = dispatcher(providers().copy(
                targetOperationIntents = AndroidControlV1TargetOperationIntentOperations {
                    calls++; TargetOperationIntentResponse.getDefaultInstance()
                },
                dnsRecoveryOperations = object : AndroidControlV1DNSRecoveryOperations {
                    override fun execute(request: RecoverRuntimeDNSRequest): RecoverRuntimeDNSResponse {
                        calls++; return RecoverRuntimeDNSResponse.getDefaultInstance()
                    }
                },
            ))
            negotiate(instance, operation)
            assertError(exchange(instance, envelope("invalid-provider-receipt", execute)),
                ErrorCode.ERROR_CODE_INTERNAL, ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST)
            assertEquals(1, calls)
            assertCounts(operation, attempts = 1, executed = 0, failed = 1)
        }
    }

    @Test fun `provider exceptions preserve failure accounting and fixed privacy safe errors`() {
        for ((operation, execute) in operationRequests()) observed {
            var calls = 0
            val instance = dispatcher(providers().copy(
                targetOperationIntents = AndroidControlV1TargetOperationIntentOperations {
                    calls++; throw java.io.IOException("https://private.example/feed?token=never-export")
                },
                dnsRecoveryOperations = object : AndroidControlV1DNSRecoveryOperations {
                    override fun execute(request: RecoverRuntimeDNSRequest): RecoverRuntimeDNSResponse {
                        calls++; throw java.io.IOException("https://private.example/feed?token=never-export")
                    }
                },
            ))
            negotiate(instance, operation)
            val response = exchange(instance, envelope("provider-exception", execute))
            assertError(response, if (operation == Operation.OPERATION_TARGET_OPERATION_INTENT)
                ErrorCode.ERROR_CODE_UNAVAILABLE else ErrorCode.ERROR_CODE_INTERNAL, ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST)
            assertEquals(1, calls)
            assertCounts(operation, attempts = 1, executed = 0, failed = 1)
            assertFalse(response.toString().contains("private.example"))
            assertFalse(AndroidControlV1UsageTracker.snapshot().toString().contains("never-export"))
        }
    }

    private fun operationRequests() = listOf(
        Operation.OPERATION_TARGET_OPERATION_INTENT to ExecuteRequest.newBuilder()
            .setTargetOperationIntent(TargetOperationIntentRequest.newBuilder().setRead(true)).build(),
        Operation.OPERATION_RECOVER_RUNTIME_DNS to dnsQuery(),
    )

    private fun dnsQuery(): ExecuteRequest {
        val source = AndroidDNSCaptureSource.forOwner("rm1:" + "a".repeat(32) + ":1", "sha256:" + "b".repeat(64),
            AndroidRoutingNetworkContext(1, 2, AndroidRoutingNetworkTransport.WIFI, false, true, false, 3, 2))
            .copy(captureID = "e".repeat(32)).toProto()
        return ExecuteRequest.newBuilder().setRecoverRuntimeDns(RecoverRuntimeDNSRequest.newBuilder()
            .setQuery(RuntimeDNSRecoveryTicket.newBuilder().setRecoveryId("recover:private-ticket").setSource(source))).build()
    }

    private fun clearIntent(): TargetOperationIntent {
        val command = ClearRuntimeTargetEvidenceRequest.newBuilder().setProfileId("private-profile")
            .setExpectedConfigurationRevision("sha256:" + "a".repeat(64)).setExpectedScopeIdentitySha256("sha256:" + "b".repeat(64))
            .setExpectedScopeEpoch(4).setExpectedTargetEpoch(5)
            .setTarget(RuntimeTargetIdentity.newBuilder().setKind("domain").setValue("private-target.example")
                .setPort(443).setProtocol("tcp").setFamily("any")).build()
        val fingerprint = AndroidControlV1MutationCanonicalizer.canonicalize(
            ExecuteRequest.newBuilder().setClearRuntimeTargetEvidence(command).build()).fingerprint
        val expires = now + 30L * 24 * 60 * 60 * 1000
        return TargetOperationIntent.newBuilder().setIntentId("toi1_" + "a".repeat(32)).setCreatedUnixMs(now)
            .setProfileDisplayName("Private profile display").setClear(PendingTargetClearIntent.newBuilder().setCommand(command)
                .setMutationRef(MutationRef.newBuilder().setOperation(Operation.OPERATION_CLEAR_RUNTIME_TARGET_EVIDENCE)
                    .setLogicalId("m1:$now:$expires:${"a".repeat(32)}").setCreatedUnixMs(now).setExpiresUnixMs(expires)
                    .setPayloadFingerprint(fingerprint))).build()
    }

    private fun providers() = AndroidControlV1ReadProviders(
        uiPreferences = AndroidUiPreferencesProvider { error("unexpected preferences read") },
        notificationPermission = AndroidNotificationPermissionStatusProvider { error("unexpected permission read") },
        tunnelStatus = AndroidTunnelStatusProvider { error("unexpected tunnel read") },
    )

    private fun dispatcher(providers: AndroidControlV1ReadProviders) = AndroidControlV1Dispatcher(providers,
        AndroidControlV1HostInfo("test", "test", 11), nowMs = { now }, observer = AndroidControlV1UsageTracker)

    private fun envelope(id: String, execute: ExecuteRequest) = RequestEnvelope.newBuilder().setProtocolVersion(1)
        .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT).setRequestId(id).setDeadlineUnixMs(now + 5000).setExecute(execute)

    private fun negotiate(instance: AndroidControlV1Dispatcher, operation: Operation) {
        val request = RequestEnvelope.newBuilder().setProtocolVersion(1).setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
            .setRequestId("observability-negotiate").setNegotiate(NegotiateRequest.newBuilder().addSupportedProtocolVersions(1)
                .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT).setClientName("netpilot-flutter").setClientVersion("test")
                .setPlatform(Platform.PLATFORM_ANDROID).addRequestedOperations(operation))
        assertFalse(exchange(instance, request).hasError())
    }

    private fun exchange(instance: AndroidControlV1Dispatcher, request: RequestEnvelope.Builder) =
        ResponseEnvelope.parseFrom(instance.exchange(request.build().toByteArray()))

    private fun assertError(response: ResponseEnvelope, code: ErrorCode, origin: ErrorOrigin) {
        assertTrue(response.hasError())
        assertEquals(code, response.error.code)
        assertEquals(origin, response.error.origin)
    }

    private fun assertCounts(operation: Operation, attempts: Long, executed: Long, failed: Long) {
        val usage = AndroidControlV1UsageTracker.snapshot()
        assertEquals(mapOf(operation to attempts), usage.attemptCounts)
        assertEquals(if (executed == 0L) emptyMap<Operation, Long>() else mapOf(operation to executed), usage.operationCounts)
        assertEquals(mapOf(operation to failed), usage.failureCounts)
    }

    private inline fun observed(block: () -> Unit) {
        AndroidControlV1UsageTracker.resetForConnectedTest()
        try { block() } finally { AndroidControlV1UsageTracker.resetForConnectedTest() }
    }
}
