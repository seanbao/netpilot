package app.netpilot.android

import app.netpilot.contract.v1.ActivityRequestRef as ContractActivityRequestRef
import app.netpilot.contract.v1.AppendDiagnosticsExportChunkRequest
import app.netpilot.contract.v1.BeginExportDiagnosticsRequest
import app.netpilot.contract.v1.DiagnosticsExportChunk
import app.netpilot.contract.v1.DiagnosticsExportManifest
import app.netpilot.contract.v1.ExportDiagnosticsRequest
import app.netpilot.contract.v1.ExportDiagnosticsResponse
import app.netpilot.contract.v1.Operation
import app.netpilot.contract.v1.QueryActivityRequest
import com.google.protobuf.ByteString
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Assert.assertThrows
import org.junit.Test

class AndroidControlV1DiagnosticsExportOperationsTest {
    @Test
    fun `OP210 begin append query preserves manifest and returns provider completion name`() {
        val fixture = fixture()
        val chunks = listOf(
            "netpilot ".toByteArray(),
            "diagnostics\n".toByteArray(),
        )
        val request = exportRequest(chunks)

        val begun = fixture.operations.exportDiagnostics(request.begin)
        assertEquals(1, begun.progress.chunksReceived)
        assertEquals(9L, begun.progress.bytesReceived)
        assertTrue(fixture.launcher.launches.isEmpty())

        val ready = fixture.operations.exportDiagnostics(request.appends.single())
        assertEquals(2, ready.progress.chunksReceived)
        assertEquals(21L, ready.progress.bytesReceived)
        assertEquals(1, fixture.launcher.launches.size)

        val claim = fixture.broker.claimDiagnosticsExportWrite(
            fixture.launcher.launches.single().callbackFence,
            "content://documents/netpilot-diagnostics.txt",
        ) as AndroidDiagnosticsExportWriteClaimResult.Claimed
        fixture.clock.nowUnixMs += 10
        fixture.broker.completeDiagnosticsExportWrite(
            claim.claim,
            AndroidDiagnosticsExportDocumentWriteReceipt("netpilot-diagnostics.plain"),
        )

        val completed = fixture.operations.exportDiagnostics(request.query)
        assertEquals(ExportDiagnosticsResponse.OutcomeCase.COMPLETED, completed.outcomeCase)
        assertEquals("netpilot-diagnostics.plain", completed.completed.fileName)
        assertEquals("content://documents/netpilot-diagnostics.txt", completed.completed.destinationUri)
        assertEquals(21L, completed.completed.bytesWritten)
        assertEquals(request.manifest.contentSha256, completed.completed.contentSha256)
        assertEquals(0L, fixture.broker.diagnosticsSensitiveByteCount())
        chunks.forEach { it.fill(0) }
    }

    @Test
    fun `OP210 accepts out of order chunks and exact replay without relaunch`() {
        val fixture = fixture()
        val chunks = listOf("aa".toByteArray(), "bb".toByteArray(), "cc".toByteArray())
        val request = exportRequest(chunks)

        fixture.operations.exportDiagnostics(request.begin)
        fixture.operations.exportDiagnostics(request.appends[1])
        val replay = fixture.operations.exportDiagnostics(request.appends[1])
        assertEquals(2, replay.progress.chunksReceived)
        assertTrue(fixture.launcher.launches.isEmpty())

        val ready = fixture.operations.exportDiagnostics(request.appends[0])
        assertEquals(3, ready.progress.chunksReceived)
        assertEquals(6L, ready.progress.bytesReceived)
        assertEquals(1, fixture.launcher.launches.size)
        chunks.forEach { it.fill(0) }
    }

    @Test
    fun `OP210 rejects bad first index and hash before broker then terminalizes conflicting replay`() {
        val fixture = fixture()
        val chunks = listOf("first".toByteArray(), "second".toByteArray())
        val request = exportRequest(chunks)
        val badIndex = request.begin.toBuilder()
            .setBegin(
                request.begin.begin.toBuilder()
                    .setFirstChunk(
                        request.begin.begin.firstChunk.toBuilder().setIndex(1),
                    ),
            )
            .build()
        val indexFailure = assertThrows(AndroidControlV1OperationException::class.java) {
            fixture.operations.exportDiagnostics(badIndex)
        }
        assertEquals(
            "export_diagnostics.begin.first_chunk.index",
            indexFailure.violations.single().field,
        )
        assertTrue(fixture.broker.snapshot().isEmpty())

        val badHash = request.begin.toBuilder()
            .setBegin(
                request.begin.begin.toBuilder()
                    .setFirstChunk(
                        request.begin.begin.firstChunk.toBuilder()
                            .setDataSha256("sha256:${"0".repeat(64)}"),
                    ),
            )
            .build()
        val hashFailure = assertThrows(AndroidControlV1OperationException::class.java) {
            fixture.operations.exportDiagnostics(badHash)
        }
        assertEquals("export_diagnostics.begin.first_chunk", hashFailure.violations.single().field)

        fixture.operations.exportDiagnostics(request.begin)
        val conflictBytes = "other".toByteArray()
        val conflict = fixture.operations.exportDiagnostics(
            ExportDiagnosticsRequest.newBuilder()
                .setAppendChunk(
                    AppendDiagnosticsExportChunkRequest.newBuilder()
                        .setRef(request.ref)
                        .setChunk(chunk(0, conflictBytes)),
                )
                .build(),
        )
        assertEquals(
            app.netpilot.contract.v1.ActivityRequestState.ACTIVITY_REQUEST_STATE_FAILED,
            conflict.receipt.state,
        )
        assertEquals(
            "DIAGNOSTICS_EXPORT_CHUNK_CONFLICT",
            conflict.receipt.terminalError.metadataMap["broker_code"],
        )
        assertEquals(0L, fixture.broker.diagnosticsSensitiveByteCount())
        conflictBytes.fill(0)
        chunks.forEach { it.fill(0) }
    }

    @Test
    fun `OP210 admits the independent 300s document fence and writes after 180s`() {
        val fixture = fixture()
        val chunks = listOf("bounded document".toByteArray())
        val request = exportRequest(chunks, ttlMs = 300_000)
        fixture.operations.exportDiagnostics(request.begin)
        fixture.clock.nowUnixMs = NOW + 180_000
        val pending = fixture.operations.exportDiagnostics(request.query)
        assertEquals(
            app.netpilot.contract.v1.ActivityRequestState.ACTIVITY_REQUEST_STATE_PENDING,
            pending.receipt.state,
        )
        val claim = fixture.broker.claimDiagnosticsExportWrite(
            fixture.launcher.launches.single().callbackFence,
            "content://documents/after-three-minutes",
        ) as AndroidDiagnosticsExportWriteClaimResult.Claimed
        fixture.broker.completeDiagnosticsExportWrite(
            claim.claim,
            AndroidDiagnosticsExportDocumentWriteReceipt("long-picker.txt"),
        )
        val completed = fixture.operations.exportDiagnostics(request.query)
        assertEquals(ExportDiagnosticsResponse.OutcomeCase.COMPLETED, completed.outcomeCase)
        assertEquals(request.manifest.contentSizeBytes, completed.completed.bytesWritten)
        assertEquals(request.manifest.contentSha256, completed.completed.contentSha256)
        assertEquals(1, fixture.launcher.launches.size)
        assertEquals(0L, fixture.broker.diagnosticsSensitiveByteCount())
        chunks.forEach { it.fill(0) }
    }

    @Test
    fun `OP210 rejects overlong admission and expires exactly without late write or replay`() {
        val fixture = fixture()
        val chunks = listOf("bounded document".toByteArray())
        val overlong = exportRequest(chunks, ttlMs = 300_001)
        val invalid = assertThrows(AndroidControlV1OperationException::class.java) {
            fixture.operations.exportDiagnostics(overlong.begin)
        }
        assertEquals("export_diagnostics.begin.ref.expires_unix_ms", invalid.violations.single().field)
        assertTrue(fixture.broker.snapshot().isEmpty())
        assertTrue(fixture.launcher.launches.isEmpty())

        // Exercise the broker limit independently of the protobuf admission check.
        val overlongIntent = AndroidActivityRequestIntent(
            ref = AndroidActivityRequestRef(
                logicalID = overlong.ref.logicalId,
                operation = AndroidActivityRequestOperation.ExportDiagnostics,
                payloadFingerprint = overlong.ref.payloadFingerprint,
                createdUnixMs = overlong.ref.createdUnixMs,
                expiresUnixMs = overlong.ref.expiresUnixMs,
            ),
            payload = AndroidActivityRequestPayload.ExportDiagnostics(
                AndroidActivityDiagnosticsExportManifest(
                    fileName = overlong.manifest.fileName,
                    mediaType = overlong.manifest.mediaType,
                    contentSizeBytes = overlong.manifest.contentSizeBytes,
                    contentSha256 = overlong.manifest.contentSha256,
                    chunkCount = overlong.manifest.chunkCount,
                ),
            ),
        )
        val rejected = fixture.broker.beginDiagnosticsExport(
            overlongIntent,
            AndroidActivityDiagnosticsExportChunk(
                index = 0,
                data = chunks.single(),
                dataSha256 = overlong.begin.begin.firstChunk.dataSha256,
            ),
        ) as AndroidActivityRequestBeginResult.Rejected
        assertEquals("ACTIVITY_TTL_EXCEEDED", rejected.failure.code)
        assertTrue(fixture.broker.snapshot().isEmpty())

        val request = exportRequest(chunks, ttlMs = 300_000)
        fixture.operations.exportDiagnostics(request.begin)
        val oldCallback = fixture.launcher.launches.single().callbackFence
        fixture.clock.nowUnixMs = request.ref.expiresUnixMs
        val expired = fixture.operations.exportDiagnostics(request.query)
        assertEquals(ExportDiagnosticsResponse.OutcomeCase.EXPIRED, expired.outcomeCase)
        assertEquals(request.ref.expiresUnixMs, expired.expired.expiredUnixMs)
        assertEquals(0L, fixture.broker.diagnosticsSensitiveByteCount())
        val late = fixture.broker.claimDiagnosticsExportWrite(oldCallback, "content://documents/late")
            as AndroidDiagnosticsExportWriteClaimResult.Rejected
        assertEquals(AndroidActivityRequestCallbackRejection.RequestExpired, late.reason)
        assertEquals(1, fixture.launcher.launches.size)

        // An explicit new operation has a new time/nonce; querying or a late callback
        // on the old ref cannot settle it or issue another launch.
        val fresh = exportRequest(chunks, ttlMs = 300_000, created = fixture.clock.nowUnixMs, index = 2)
        val begun = fixture.operations.exportDiagnostics(fresh.begin)
        assertEquals(app.netpilot.contract.v1.ActivityRequestState.ACTIVITY_REQUEST_STATE_PENDING, begun.receipt.state)
        assertEquals(2, fixture.launcher.launches.size)
        fixture.broker.claimDiagnosticsExportWrite(oldCallback, "content://documents/late-again")
        val stillPending = fixture.operations.exportDiagnostics(fresh.query)
        assertEquals(app.netpilot.contract.v1.ActivityRequestState.ACTIVITY_REQUEST_STATE_PENDING, stillPending.receipt.state)
        assertEquals(fresh.ref, stillPending.receipt.ref)
        assertEquals(2, fixture.launcher.launches.size)
        fixture.broker.close()
        assertEquals(0L, fixture.broker.diagnosticsSensitiveByteCount())
        chunks.forEach { it.fill(0) }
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

    private fun exportRequest(
        chunks: List<ByteArray>,
        ttlMs: Long = 90_000,
        created: Long = NOW,
        index: Int = 1,
    ): RequestFixture {
        val content = chunks.fold(ByteArray(0)) { aggregate, bytes -> aggregate + bytes }
        val manifest = DiagnosticsExportManifest.newBuilder()
            .setFileName("netpilot-diagnostics.txt")
            .setMediaType(AndroidActivityDiagnosticsExportManifest.MEDIA_TYPE_UTF8_TEXT)
            .setContentSizeBytes(content.size.toLong())
            .setContentSha256(AndroidActivityDiagnosticsExportChunk.sha256Fingerprint(content))
            .setChunkCount(chunks.size)
            .build()
        val payload = AndroidActivityRequestPayload.ExportDiagnostics(
            AndroidActivityDiagnosticsExportManifest(
                fileName = manifest.fileName,
                mediaType = manifest.mediaType,
                contentSizeBytes = manifest.contentSizeBytes,
                contentSha256 = manifest.contentSha256,
                chunkCount = manifest.chunkCount,
            ),
        )
        val expires = created + ttlMs
        val nonce = "210" + index.toString(16).padStart(29, '1')
        val ref = ContractActivityRequestRef.newBuilder()
            .setLogicalId("a1:210:$created:$expires:$nonce")
            .setOperation(Operation.OPERATION_EXPORT_DIAGNOSTICS)
            .setPayloadFingerprint(AndroidActivityRequestPayloadCanonicalizer.fingerprint(payload))
            .setCreatedUnixMs(created)
            .setExpiresUnixMs(expires)
            .build()
        val begin = ExportDiagnosticsRequest.newBuilder()
            .setBegin(
                BeginExportDiagnosticsRequest.newBuilder()
                    .setRef(ref)
                    .setManifest(manifest)
                    .setFirstChunk(chunk(0, chunks.first())),
            )
            .build()
        val appends = chunks.drop(1).mapIndexed { index, bytes ->
            ExportDiagnosticsRequest.newBuilder()
                .setAppendChunk(
                    AppendDiagnosticsExportChunkRequest.newBuilder()
                        .setRef(ref)
                        .setChunk(chunk(index + 1, bytes)),
                )
                .build()
        }
        content.fill(0)
        return RequestFixture(
            ref = ref,
            manifest = manifest,
            begin = begin,
            appends = appends,
            query = ExportDiagnosticsRequest.newBuilder()
                .setQuery(QueryActivityRequest.newBuilder().setRef(ref))
                .build(),
        )
    }

    private fun chunk(index: Int, bytes: ByteArray): DiagnosticsExportChunk =
        DiagnosticsExportChunk.newBuilder()
            .setIndex(index)
            .setData(ByteString.copyFrom(bytes))
            .setDataSha256(AndroidActivityDiagnosticsExportChunk.sha256Fingerprint(bytes))
            .build()

    private data class RequestFixture(
        val ref: ContractActivityRequestRef,
        val manifest: DiagnosticsExportManifest,
        val begin: ExportDiagnosticsRequest,
        val appends: List<ExportDiagnosticsRequest>,
        val query: ExportDiagnosticsRequest,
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
