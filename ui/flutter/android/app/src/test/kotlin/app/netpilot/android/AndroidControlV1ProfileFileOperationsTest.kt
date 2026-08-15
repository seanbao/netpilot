package app.netpilot.android

import app.netpilot.contract.v1.ActivityRequestRef as ContractActivityRequestRef
import app.netpilot.contract.v1.BeginPickProfileFileRequest
import app.netpilot.contract.v1.Operation
import app.netpilot.contract.v1.PickProfileFileRequest
import app.netpilot.contract.v1.PickProfileFileResponse
import app.netpilot.contract.v1.ProfileContentDescriptor
import app.netpilot.contract.v1.ProfileContentLease
import app.netpilot.contract.v1.QueryActivityRequest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Assert.assertThrows
import org.junit.Test

class AndroidControlV1ProfileFileOperationsTest {
    @Test
    fun `OP211 begin claim async completion and query preserve exact evidence`() {
        val fixture = fixture()
        val request = requests(ttlMs = 300_000)

        val pending = fixture.operations.pickProfileFile(request.begin)
        assertEquals(PickProfileFileResponse.OutcomeCase.OUTCOME_NOT_SET, pending.outcomeCase)
        assertEquals(1, fixture.launcher.launches.size)

        val claim = fixture.broker.claimProfileFileRead(
            fixture.launcher.launches.single().callbackFence,
            "content://profiles/profile.yaml",
        ) as AndroidProfileFileReadClaimResult.Claimed
        fixture.clock.nowUnixMs += 10
        fixture.broker.completeProfileFileRead(
            claim.claim,
            profileResult(),
        )

        val completed = fixture.operations.pickProfileFile(request.query)
        assertEquals(PickProfileFileResponse.OutcomeCase.COMPLETED, completed.outcomeCase)
        assertEquals("profile.yaml", completed.completed.sourceName)
        assertTrue(completed.completed.hasContentLease())
        assertEquals(22L, completed.completed.contentLease.descriptor.contentSizeBytes)
        assertTrue(
            completed.completed.contentLease.descriptor.contentSha256.matches(
                Regex("^sha256:[0-9a-f]{64}$"),
            ),
        )
    }

    @Test
    fun `OP211 maps cancellation expiry and reader failure without URI evidence`() {
        run {
            val fixture = fixture()
            val request = requests()
            fixture.operations.pickProfileFile(request.begin)
            fixture.broker.onActivityResult(
                fixture.launcher.launches.single().callbackFence,
                AndroidActivityRequestActivityResult.Cancelled(),
            )
            assertEquals(
                PickProfileFileResponse.OutcomeCase.CANCELLED,
                fixture.operations.pickProfileFile(request.query).outcomeCase,
            )
        }
        run {
            val fixture = fixture()
            val request = requests(ttlMs = 10)
            fixture.operations.pickProfileFile(request.begin)
            fixture.clock.nowUnixMs += 10
            val expired = fixture.operations.pickProfileFile(request.query)
            assertEquals(PickProfileFileResponse.OutcomeCase.EXPIRED, expired.outcomeCase)
            assertEquals(request.ref.expiresUnixMs, expired.expired.expiredUnixMs)
        }
        run {
            val fixture = fixture()
            val request = requests()
            fixture.operations.pickProfileFile(request.begin)
            val claim = fixture.broker.claimProfileFileRead(
                fixture.launcher.launches.single().callbackFence,
                "content://profiles/failure",
            ) as AndroidProfileFileReadClaimResult.Claimed
            fixture.broker.failProfileFileRead(
                claim.claim,
                AndroidActivityRequestFailure(
                    code = "PROFILE_FILE_READ_FAILED",
                    message = "profile file read failed",
                    retryable = true,
                ),
            )
            val failed = fixture.operations.pickProfileFile(request.query)
            assertEquals(PickProfileFileResponse.OutcomeCase.OUTCOME_NOT_SET, failed.outcomeCase)
            assertEquals("PROFILE_FILE_READ_FAILED", failed.receipt.terminalError.metadataMap["broker_code"])
        }
    }

    @Test
    fun `OP211 accepts exact 300 second TTL and rejects longer refs or missing action`() {
        fixture().operations.pickProfileFile(requests(ttlMs = 300_000).begin)

        val tooLong = assertThrows(AndroidControlV1OperationException::class.java) {
            fixture().operations.pickProfileFile(requests(ttlMs = 300_001).begin)
        }
        assertEquals("pick_profile_file.begin.ref.expires_unix_ms", tooLong.violations.single().field)

        val missing = assertThrows(AndroidControlV1OperationException::class.java) {
            fixture().operations.pickProfileFile(PickProfileFileRequest.getDefaultInstance())
        }
        assertEquals("pick_profile_file.action", missing.violations.single().field)
    }

    private fun fixture(): Fixture {
        val clock = MutableClock(NOW)
        val launcher = RecordingLauncher()
        val broker = AndroidActivityRequestBroker(
            clock = clock,
            scheduler = AndroidActivityRequestScheduler { _, _ ->
                AndroidActivityRequestScheduledTask {}
            },
        )
        broker.attachActivity(1, 2, launcher)
        return Fixture(
            clock = clock,
            launcher = launcher,
            broker = broker,
            operations = AndroidTypedControlV1ActivityRequestOperations(broker),
        )
    }

    private fun requests(ttlMs: Long = 300_000): Requests {
        val payload = AndroidActivityRequestPayload.PickProfileFile
        val expires = NOW + ttlMs
        val ref = ContractActivityRequestRef.newBuilder()
            .setLogicalId("a1:211:$NOW:$expires:21111111111111111111111111111111")
            .setOperation(Operation.OPERATION_PICK_PROFILE_FILE)
            .setPayloadFingerprint(AndroidActivityRequestPayloadCanonicalizer.fingerprint(payload))
            .setCreatedUnixMs(NOW)
            .setExpiresUnixMs(expires)
            .build()
        return Requests(
            ref = ref,
            begin = PickProfileFileRequest.newBuilder()
                .setBegin(BeginPickProfileFileRequest.newBuilder().setRef(ref))
                .build(),
            query = PickProfileFileRequest.newBuilder()
                .setQuery(QueryActivityRequest.newBuilder().setRef(ref))
                .build(),
        )
    }

    private fun profileResult(): AndroidPickedProfileFileActivityResult {
        val bytes = "proxies: []\nrules: []\n".toByteArray()
        return try {
            AndroidPickedProfileFileActivityResult(
                sourceName = "profile.yaml",
                contentLease = ProfileContentLease.newBuilder()
                    .setOpaqueToken(
                        "pc1:$NOW:${NOW + 30L * 60L * 1_000L}:${"2".repeat(32)}",
                    )
                    .setDescriptor(
                        ProfileContentDescriptor.newBuilder()
                            .setContentSizeBytes(bytes.size.toLong())
                            .setContentSha256(
                                AndroidActivityDiagnosticsExportChunk.sha256Fingerprint(bytes),
                            ),
                    )
                    .setCreatedUnixMs(NOW)
                    .setExpiresUnixMs(NOW + 30L * 60L * 1_000L)
                    .build(),
            )
        } finally {
            bytes.fill(0)
        }
    }

    private data class Requests(
        val ref: ContractActivityRequestRef,
        val begin: PickProfileFileRequest,
        val query: PickProfileFileRequest,
    )

    private data class Fixture(
        val clock: MutableClock,
        val launcher: RecordingLauncher,
        val broker: AndroidActivityRequestBroker,
        val operations: AndroidTypedControlV1ActivityRequestOperations,
    )

    private class MutableClock(
        var nowUnixMs: Long,
    ) : AndroidActivityRequestClock {
        override fun nowUnixMs(): Long = nowUnixMs
    }

    private class RecordingLauncher : AndroidActivityRequestLauncher {
        val launches = mutableListOf<AndroidActivityRequestLaunch>()

        override fun launch(request: AndroidActivityRequestLaunch): AndroidActivityRequestLaunchOutcome {
            launches += request
            return AndroidActivityRequestLaunchOutcome.Launched
        }
    }

    private companion object {
        const val NOW = 1_735_689_600_000L
    }
}
