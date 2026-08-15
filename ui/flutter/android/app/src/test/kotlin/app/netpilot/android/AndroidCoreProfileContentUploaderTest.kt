package app.netpilot.android

import app.netpilot.contract.v1.ExecuteResponse
import app.netpilot.contract.v1.PutProfileContentRequest
import app.netpilot.contract.v1.PutProfileContentResponse
import app.netpilot.contract.v1.PutProfileContentState
import app.netpilot.contract.v1.RequestEnvelope
import app.netpilot.contract.v1.ResponseEnvelope
import java.io.ByteArrayInputStream
import java.nio.file.Files
import java.security.MessageDigest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidCoreProfileContentUploaderTest {
    @Test
    fun `uploader streams private file through bounded ordered OP125 chunks`() {
        val content = ByteArray(100_000) { 'a'.code.toByte() }
        val staged = stagedProfile(content)
        val stagedFile = staged.stagedFile
        val actions = mutableListOf<PutProfileContentRequest.ActionCase>()
        val requestSizes = mutableListOf<Int>()
        val chunkSizes = mutableListOf<Int>()
        var received = 0L

        val client = client { request, encodedSize ->
            requestSizes += encodedSize
            val put = request.execute.putProfileContent
            actions += put.actionCase
            val response = when (put.actionCase) {
                PutProfileContentRequest.ActionCase.BEGIN -> {
                    assertEquals(staged.contentSizeBytes, put.begin.lease.descriptor.contentSizeBytes)
                    received = 0
                    progress(
                        put.begin.lease,
                        PutProfileContentState.PUT_PROFILE_CONTENT_STATE_UPLOADING,
                        received,
                    )
                }
                PutProfileContentRequest.ActionCase.APPEND -> {
                    assertEquals(received, put.append.offsetBytes)
                    val chunk = put.append.chunk.toByteArray()
                    try {
                        assertTrue(chunk.isNotEmpty())
                        assertTrue(chunk.size <= 48 * 1_024)
                        assertEquals(sha256(chunk), put.append.chunkSha256)
                        chunkSizes += chunk.size
                        received += chunk.size
                    } finally {
                        chunk.fill(0)
                    }
                    progress(
                        put.append.lease,
                        PutProfileContentState.PUT_PROFILE_CONTENT_STATE_UPLOADING,
                        received,
                    )
                }
                PutProfileContentRequest.ActionCase.FINALIZE -> {
                    assertEquals(staged.contentSizeBytes, received)
                    progress(
                        put.finalize.lease,
                        PutProfileContentState.PUT_PROFILE_CONTENT_STATE_COMPLETE,
                        received,
                    )
                }
                PutProfileContentRequest.ActionCase.RELEASE -> progress(
                    put.release.lease,
                    PutProfileContentState.PUT_PROFILE_CONTENT_STATE_RELEASED,
                    0,
                )
                else -> error("unexpected action ${put.actionCase}")
            }
            success(request, response)
        }

        val uploader = AndroidCoreProfileContentUploader(
            core = client,
            nowMs = { NOW },
            nonce = { "a".repeat(32) },
        )
        val result = uploader.upload(staged)
        uploader.release(result)

        assertEquals(
            listOf(
                PutProfileContentRequest.ActionCase.BEGIN,
                PutProfileContentRequest.ActionCase.APPEND,
                PutProfileContentRequest.ActionCase.APPEND,
                PutProfileContentRequest.ActionCase.APPEND,
                PutProfileContentRequest.ActionCase.FINALIZE,
                PutProfileContentRequest.ActionCase.RELEASE,
            ),
            actions,
        )
        assertEquals(listOf(48 * 1_024, 48 * 1_024, 1_696), chunkSizes)
        assertTrue(requestSizes.all { size -> size in 1..AndroidControlV1Dispatcher.MAX_REQUEST_BYTES })
        assertEquals(staged.contentSha256, result.contentLease.descriptor.contentSha256)
        assertFalse(stagedFile.exists())
        content.fill(0)
    }

    @Test
    fun `uploader releases Core lease and deletes private file after append failure`() {
        val content = ByteArray(60_000) { 'b'.code.toByte() }
        val staged = stagedProfile(content)
        val stagedFile = staged.stagedFile
        val actions = mutableListOf<PutProfileContentRequest.ActionCase>()

        val client = client { request, _ ->
            val put = request.execute.putProfileContent
            actions += put.actionCase
            when (put.actionCase) {
                PutProfileContentRequest.ActionCase.BEGIN -> success(
                    request,
                    progress(
                        put.begin.lease,
                        PutProfileContentState.PUT_PROFILE_CONTENT_STATE_UPLOADING,
                        0,
                    ),
                )
                PutProfileContentRequest.ActionCase.APPEND ->
                    throw IllegalStateException("simulated Core transport failure")
                PutProfileContentRequest.ActionCase.RELEASE -> success(
                    request,
                    progress(
                        put.release.lease,
                        PutProfileContentState.PUT_PROFILE_CONTENT_STATE_RELEASED,
                        0,
                    ),
                )
                else -> error("unexpected action ${put.actionCase}")
            }
        }

        assertThrows(IllegalStateException::class.java) {
            AndroidCoreProfileContentUploader(
                core = client,
                nowMs = { NOW },
                nonce = { "b".repeat(32) },
            ).upload(staged)
        }

        assertEquals(
            listOf(
                PutProfileContentRequest.ActionCase.BEGIN,
                PutProfileContentRequest.ActionCase.APPEND,
                PutProfileContentRequest.ActionCase.RELEASE,
            ),
            actions,
        )
        assertFalse(stagedFile.exists())
        content.fill(0)
    }

    @Test
    fun `uploader deletes private file when lease construction fails before Core admission`() {
        val content = "rules: []".toByteArray()
        val staged = stagedProfile(content)
        val stagedFile = staged.stagedFile
        val client = client { _, _ -> error("Core must not be called") }

        assertThrows(IllegalArgumentException::class.java) {
            AndroidCoreProfileContentUploader(
                core = client,
                nowMs = { NOW },
                nonce = { "0".repeat(32) },
            ).upload(staged)
        }

        assertFalse(stagedFile.exists())
        content.fill(0)
    }

    private fun stagedProfile(content: ByteArray): AndroidStagedProfileFileActivityResult {
        val directory = Files.createTempDirectory("netpilot-uploader-").toFile().canonicalFile
        directory.deleteOnExit()
        return AndroidProfileFileDocumentDecoder(
            stagingDirectory = directory,
            nonce = { "c".repeat(32) },
        ).decode(
            sourceName = "profile.yaml",
            input = ByteArrayInputStream(content),
        )
    }

    private fun client(
        execute: (RequestEnvelope, Int) -> ResponseEnvelope,
    ): AndroidHostInternalCoreClient = AndroidHostInternalCoreClient(
        ensureCoreInitialized = {},
        executeCoreControlV1 = { encoded ->
            val request = RequestEnvelope.parseFrom(encoded)
            execute(request, encoded.size).toByteArray()
        },
        nowMs = { NOW },
        requestID = { "host-internal:profile-upload" },
        maxAttempts = 1,
    )

    private fun progress(
        lease: app.netpilot.contract.v1.ProfileContentLease,
        state: PutProfileContentState,
        bytesReceived: Long,
    ): PutProfileContentResponse = PutProfileContentResponse.newBuilder()
        .setLease(lease)
        .setState(state)
        .setBytesReceived(bytesReceived)
        .setReplayed(false)
        .build()

    private fun success(
        request: RequestEnvelope,
        response: PutProfileContentResponse,
    ): ResponseEnvelope = ResponseEnvelope.newBuilder()
        .setProtocolVersion(request.protocolVersion)
        .setSchemaFingerprint(request.schemaFingerprint)
        .setRequestId(request.requestId)
        .setCompletedUnixMs(NOW)
        .setExecute(
            ExecuteResponse.newBuilder()
                .setPutProfileContent(response),
        )
        .build()

    private fun sha256(value: ByteArray): String {
        val digest = MessageDigest.getInstance("SHA-256").digest(value)
        return try {
            "sha256:" + digest.toLowercaseHex()
        } finally {
            digest.fill(0)
        }
    }

    private companion object {
        const val NOW = 1_800_000_000_000L
    }
}
