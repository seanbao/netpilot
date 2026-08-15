package app.netpilot.android

import app.netpilot.contract.v1.AppendPutProfileContentRequest
import app.netpilot.contract.v1.BeginPutProfileContentRequest
import app.netpilot.contract.v1.ExecuteRequest
import app.netpilot.contract.v1.FinalizePutProfileContentRequest
import app.netpilot.contract.v1.Operation
import app.netpilot.contract.v1.ProfileContentDescriptor
import app.netpilot.contract.v1.ProfileContentLease
import app.netpilot.contract.v1.PutProfileContentRequest
import app.netpilot.contract.v1.PutProfileContentResponse
import app.netpilot.contract.v1.PutProfileContentState
import app.netpilot.contract.v1.ReleasePutProfileContentRequest
import com.google.protobuf.ByteString
import java.io.FileInputStream
import java.security.MessageDigest
import java.security.SecureRandom

/**
 * OP211-to-OP125 adapter. The selected body is transferred through bounded
 * control.v1 chunks and the Activity broker retains only the immutable lease.
 */
internal class AndroidCoreProfileContentUploader(
    private val core: AndroidHostInternalCoreClient,
    private val nowMs: () -> Long = System::currentTimeMillis,
    private val nonce: () -> String = {
        ByteArray(16).let { bytes ->
            SecureRandom().nextBytes(bytes)
            try {
                bytes.toLowercaseHex()
            } finally {
                bytes.fill(0)
            }
        }
    },
) : AndroidProfileContentUploader {
    override fun upload(
        staged: AndroidStagedProfileFileActivityResult,
    ): AndroidPickedProfileFileActivityResult = try {
        uploadStaged(staged)
    } finally {
        staged.close()
    }

    private fun uploadStaged(
        staged: AndroidStagedProfileFileActivityResult,
    ): AndroidPickedProfileFileActivityResult {
        require(
            staged.stagedFile.isFile &&
                staged.stagedFile.length() == staged.contentSizeBytes,
        ) {
            "Host profile staging file changed before Core upload"
        }
        val created = nowMs()
        val expires = Math.addExact(created, LEASE_TTL_MS)
        val suffix = nonce()
        require(NONCE.matches(suffix) && suffix != ZERO_NONCE) {
            "profile content upload nonce is invalid"
        }
        val descriptor = ProfileContentDescriptor.newBuilder()
            .setContentSizeBytes(staged.contentSizeBytes)
            .setContentSha256(staged.contentSha256)
            .build()
        val lease = ProfileContentLease.newBuilder()
            .setOpaqueToken("pc1:$created:$expires:$suffix")
            .setDescriptor(descriptor)
            .setCreatedUnixMs(created)
            .setExpiresUnixMs(expires)
            .build()
        var begun = false
        try {
            val begin = execute(
                PutProfileContentRequest.newBuilder()
                    .setBegin(BeginPutProfileContentRequest.newBuilder().setLease(lease))
                    .build(),
            )
            validateProgress(
                response = begin,
                lease = lease,
                expectedState = PutProfileContentState.PUT_PROFILE_CONTENT_STATE_UPLOADING,
                expectedBytes = 0,
            )
            begun = true

            val chunk = ByteArray(MAX_CHUNK_BYTES)
            var offset = 0L
            try {
                FileInputStream(staged.stagedFile).use { input ->
                    while (true) {
                        val read = input.read(chunk)
                        if (read < 0) break
                        if (read == 0) continue
                        val digest = MessageDigest.getInstance("SHA-256").run {
                            update(chunk, 0, read)
                            digest()
                        }
                        val chunkSHA = try {
                            "sha256:${digest.toLowercaseHex()}"
                        } finally {
                            digest.fill(0)
                        }
                        val end = Math.addExact(offset, read.toLong())
                        check(end <= staged.contentSizeBytes) {
                            "Host profile staging file grew during Core upload"
                        }
                        val append = execute(
                            PutProfileContentRequest.newBuilder()
                                .setAppend(
                                    AppendPutProfileContentRequest.newBuilder()
                                        .setLease(lease)
                                        .setOffsetBytes(offset)
                                        .setChunk(ByteString.copyFrom(chunk, 0, read))
                                        .setChunkSha256(chunkSHA),
                                )
                                .build(),
                        )
                        validateProgress(
                            response = append,
                            lease = lease,
                            expectedState = PutProfileContentState.PUT_PROFILE_CONTENT_STATE_UPLOADING,
                            expectedBytes = end,
                        )
                        chunk.fill(0)
                        offset = end
                    }
                }
            } finally {
                chunk.fill(0)
            }
            check(offset == staged.contentSizeBytes) {
                "Host profile staging file was truncated during Core upload"
            }

            val completed = execute(
                PutProfileContentRequest.newBuilder()
                    .setFinalize(FinalizePutProfileContentRequest.newBuilder().setLease(lease))
                    .build(),
            )
            validateProgress(
                response = completed,
                lease = lease,
                expectedState = PutProfileContentState.PUT_PROFILE_CONTENT_STATE_COMPLETE,
                expectedBytes = staged.contentSizeBytes,
            )
            return AndroidPickedProfileFileActivityResult(
                sourceName = staged.sourceName,
                contentLease = lease,
            )
        } catch (failure: Throwable) {
            if (begun) {
                runCatching {
                    execute(
                        PutProfileContentRequest.newBuilder()
                            .setRelease(
                                ReleasePutProfileContentRequest.newBuilder().setLease(lease),
                            )
                            .build(),
                    )
                }
            }
            throw failure
        }
    }

    override fun release(uploaded: AndroidPickedProfileFileActivityResult) {
        val released = execute(
            PutProfileContentRequest.newBuilder()
                .setRelease(
                    ReleasePutProfileContentRequest.newBuilder()
                        .setLease(uploaded.contentLease),
                )
                .build(),
        )
        validateProgress(
            response = released,
            lease = uploaded.contentLease,
            expectedState = PutProfileContentState.PUT_PROFILE_CONTENT_STATE_RELEASED,
            expectedBytes = 0,
        )
    }

    private fun execute(request: PutProfileContentRequest): PutProfileContentResponse =
        core.execute(
            operation = Operation.OPERATION_PUT_PROFILE_CONTENT,
            request = ExecuteRequest.newBuilder().setPutProfileContent(request).build(),
        ) { response ->
            check(response.hasPutProfileContent()) {
                "Core omitted OP125 progress"
            }
            response.putProfileContent
        }

    private fun validateProgress(
        response: PutProfileContentResponse,
        lease: ProfileContentLease,
        expectedState: PutProfileContentState,
        expectedBytes: Long,
    ) {
        check(
            response.hasLease() &&
                response.lease == lease &&
                response.hasState() &&
                response.state == expectedState &&
                response.hasBytesReceived() &&
                response.bytesReceived == expectedBytes &&
                response.hasReplayed()
        ) {
            "Core returned inconsistent OP125 upload progress"
        }
    }

    private companion object {
        const val MAX_CHUNK_BYTES = 48 * 1024
        const val LEASE_TTL_MS = 30L * 60L * 1_000L
        const val ZERO_NONCE = "00000000000000000000000000000000"
        val NONCE = Regex("[0-9a-f]{32}")
    }
}
