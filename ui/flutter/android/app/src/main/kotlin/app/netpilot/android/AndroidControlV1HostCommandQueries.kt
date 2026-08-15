package app.netpilot.android

import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.ErrorOrigin
import app.netpilot.contract.v1.FieldViolation
import app.netpilot.contract.v1.HostCommandPhase
import app.netpilot.contract.v1.HostCommandReceipt
import app.netpilot.contract.v1.HostStateVersion
import app.netpilot.contract.v1.ListHostCommandsRequest
import app.netpilot.contract.v1.ListHostCommandsResponse
import app.netpilot.contract.v1.MutationRef
import app.netpilot.contract.v1.MutationState
import app.netpilot.contract.v1.Operation
import app.netpilot.contract.v1.QueryHostCommandRequest
import app.netpilot.contract.v1.QueryHostCommandResponse
import app.netpilot.contract.v1.StructuredError
import app.netpilot.contract.v1.TunnelSessionCursor
import app.netpilot.contract.v1.TunnelSessionRef
import java.io.ByteArrayInputStream
import java.io.ByteArrayOutputStream
import java.io.DataInputStream
import java.io.DataOutputStream
import java.io.IOException
import java.nio.ByteBuffer
import java.nio.charset.CodingErrorAction
import java.nio.charset.StandardCharsets
import java.security.MessageDigest

internal interface AndroidControlV1HostCommandQueries {
    fun query(request: QueryHostCommandRequest): QueryHostCommandResponse
    fun list(request: ListHostCommandsRequest): ListHostCommandsResponse
}

internal object UnsupportedAndroidControlV1HostCommandQueries : AndroidControlV1HostCommandQueries {
    private fun unsupported(): Nothing = throw AndroidControlV1OperationException(
        code = ErrorCode.ERROR_CODE_UNSUPPORTED_OPERATION,
        origin = ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
        message = "durable platform-state query bundle is not enabled",
    )

    override fun query(request: QueryHostCommandRequest): QueryHostCommandResponse = unsupported()
    override fun list(request: ListHostCommandsRequest): ListHostCommandsResponse = unsupported()
}

/**
 * Read-only control.v1 projection of the single durable Android platform-state journal.
 *
 * The provider never cleans up, reserves, resumes, or settles a command. A list page is a snapshot
 * cursor: any HostStateVersion or dedupe-floor change makes the cursor stale instead of allowing a
 * caller to combine records from different durable snapshots.
 */
internal class AndroidRepositoryControlV1HostCommandQueries(
    private val repository: AndroidPlatformStateRepository,
    private val clock: () -> Long = System::currentTimeMillis,
) : AndroidControlV1HostCommandQueries {
    override fun query(request: QueryHostCommandRequest): QueryHostCommandResponse {
        if (!request.hasRef()) {
            invalid(
                "query_host_command.ref",
                "a durable host command reference is required",
            )
        }
        val requested = AndroidControlV1HostCommandProtoMapper.ref(
            request.ref,
            "query_host_command.ref",
        )
        val snapshot = snapshot { repository.hostCommandQuerySnapshot(requested.logicalID) }
        val observedAt = positiveClock("query_host_command.observed_unix_ms")
        val existing = snapshot.command?.takeUnless { record ->
            record.ref.operation.isInternalOperation()
        }
        val receipt = when {
            existing != null && existing.ref != requested -> throw AndroidControlV1OperationException(
                code = ErrorCode.ERROR_CODE_CONFLICT,
                origin = ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
                message = "logical host command ID is bound to different durable content",
                violations = listOf(
                    violation(
                        "query_host_command.ref",
                        "the logical ID already identifies a different host command",
                    ),
                ),
            )
            existing != null -> AndroidControlV1HostCommandProtoMapper.receipt(
                record = existing,
                witness = snapshot.hostStateVersion,
                observedUnixMs = observedAt,
                replayed = false,
            )
            observedAt >= requested.expiresUnixMs -> AndroidControlV1HostCommandProtoMapper.synthetic(
                ref = requested,
                state = AndroidHostCommandState.Expired,
                terminalUnixMs = requested.expiresUnixMs,
                witness = snapshot.hostStateVersion,
            )
            requested.createdUnixMs <= snapshot.dedupeFloorUnixMs ->
                AndroidControlV1HostCommandProtoMapper.synthetic(
                    ref = requested,
                    state = AndroidHostCommandState.OutcomeEvicted,
                    // The floor proves that an outcome is no longer recoverable, but it is a
                    // creation-time watermark rather than a completion timestamp. The first
                    // authoritative observation is therefore the only truthful terminal witness.
                    terminalUnixMs = observedAt,
                    witness = snapshot.hostStateVersion,
                )
            else -> throw AndroidControlV1OperationException(
                code = ErrorCode.ERROR_CODE_NOT_FOUND,
                origin = ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
                message = "host command was not found within its recovery window",
                violations = listOf(
                    violation(
                        "query_host_command.ref.logical_id",
                        "no durable host command has this logical ID",
                    ),
                ),
            )
        }
        return QueryHostCommandResponse.newBuilder().setCommand(receipt).build()
    }

    override fun list(request: ListHostCommandsRequest): ListHostCommandsResponse {
        val pageSize = request.pageSize
        if (pageSize < 0 || pageSize > MAX_PAGE_SIZE) {
            invalid(
                "list_host_commands.page_size",
                "page size must be zero or between 1 and $MAX_PAGE_SIZE",
            )
        }
        val requestedStates = request.statesList
        if (
            requestedStates.distinct().size != request.statesCount ||
            requestedStates.any { it !in LISTABLE_STATES }
        ) {
            invalid(
                "list_host_commands.states",
                "states must be distinct supported durable command states",
            )
        }
        if (request.pageToken.length > MAX_PAGE_TOKEN_CHARS) {
            invalid(
                "list_host_commands.page_token",
                "page token exceeds $MAX_PAGE_TOKEN_CHARS characters",
            )
        }

        val filterMask = stateMask(requestedStates)
        val cursor = if (request.pageToken.isEmpty()) {
            null
        } else {
            try {
                AndroidHostCommandPageTokenCodec.decode(request.pageToken)
            } catch (_: IllegalArgumentException) {
                invalid("list_host_commands.page_token", "page token is malformed")
            }
        }
        // Read the durable Authority before sampling the projection clock. Otherwise a command
        // committed between those two observations can legitimately have updated_unix_ms newer
        // than the advertised snapshot time.
        val snapshot = snapshot(repository::envelopeView)
        val now = positiveClock("list_host_commands.snapshot_unix_ms")
        if (cursor != null) {
            if (cursor.snapshotUnixMs > now && cursor.snapshotUnixMs - now > MAX_SNAPSHOT_FUTURE_SKEW_MS) {
                invalid("list_host_commands.page_token", "page token snapshot is too far in the future")
            }
            if (now > cursor.snapshotUnixMs && now - cursor.snapshotUnixMs > SNAPSHOT_TTL_MS) {
                stalePageToken("page token snapshot expired")
            }
            if (cursor.filterMask != filterMask) {
                stalePageToken("page token belongs to a different state filter")
            }
        }
        if (snapshot.dedupeFloorUnixMs <= 0) {
            throw AndroidControlV1ProviderDataException(
                "list_host_commands.dedupe_floor_unix_ms",
                "durable host command dedupe floor must be positive",
            )
        }
        val snapshotUnixMs = cursor?.snapshotUnixMs ?: now
        if (
            cursor != null &&
            (
                cursor.snapshotVersion != snapshot.hostStateVersion ||
                    cursor.dedupeFloorUnixMs != snapshot.dedupeFloorUnixMs
                )
        ) {
            stalePageToken("page token refers to a stale durable snapshot")
        }

        val projected = snapshot.hostCommands.values
            // Internal consequences are durable implementation evidence, not control.v1 Host
            // commands. They must never leak into negotiate/query/list or Flutter's public surface.
            .filter { record ->
                !record.ref.operation.isInternalOperation()
            }
            .map { record ->
                ProjectedCommand(
                    record = record,
                    receipt = AndroidControlV1HostCommandProtoMapper.receipt(
                        record = record,
                        witness = snapshot.hostStateVersion,
                        observedUnixMs = snapshotUnixMs,
                        replayed = false,
                    ),
                )
            }
            .filter { item -> filterMask == 0 || (stateBit(item.receipt.state) and filterMask) != 0 }
            .sortedWith(
                compareByDescending<ProjectedCommand> { it.record.createdUnixMs }
                    .thenBy { it.record.ref.logicalID },
            )

        val start = if (cursor == null) {
            0
        } else {
            val cursorIndex = projected.indexOfFirst { item ->
                item.record.createdUnixMs == cursor.createdUnixMs &&
                    item.record.ref.logicalID == cursor.logicalID
            }
            if (cursorIndex < 0) {
                stalePageToken("page token cursor no longer exists in its bound filter")
            }
            cursorIndex + 1
        }
        val effectivePageSize = if (pageSize == 0) DEFAULT_PAGE_SIZE else pageSize
        val end = (start + effectivePageSize).coerceAtMost(projected.size)
        val page = projected.subList(start.coerceAtMost(projected.size), end)
        val builder = ListHostCommandsResponse.newBuilder()
            .setDedupeFloorUnixMs(snapshot.dedupeFloorUnixMs)
            .setSnapshotVersion(AndroidControlV1HostCommandProtoMapper.hostStateVersion(snapshot.hostStateVersion))
            .setSnapshotUnixMs(snapshotUnixMs)
        page.forEach { item -> builder.addCommands(item.receipt) }
        if (end < projected.size && page.isNotEmpty()) {
            val last = page.last().record
            builder.nextPageToken = AndroidHostCommandPageTokenCodec.encode(
                AndroidHostCommandPageCursor(
                    createdUnixMs = last.createdUnixMs,
                    logicalID = last.ref.logicalID,
                    filterMask = filterMask,
                    snapshotVersion = snapshot.hostStateVersion,
                    snapshotUnixMs = snapshotUnixMs,
                    dedupeFloorUnixMs = snapshot.dedupeFloorUnixMs,
                ),
            )
        }
        return builder.build()
    }

    private inline fun <T> snapshot(read: () -> T): T = try {
        read()
    } catch (_: AndroidPlatformStateStoreCorruptException) {
        throw AndroidControlV1OperationException(
            code = ErrorCode.ERROR_CODE_PERSISTENCE_FAILED,
            origin = ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
            message = "durable Android SQLite authority is corrupt",
            retryable = false,
        )
    } catch (_: AndroidPlatformStateBootstrapRequiredException) {
        throw AndroidControlV1OperationException(
            code = ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
            origin = ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
            message = "Android platform state has not been bootstrapped",
            retryable = false,
        )
    } catch (_: AndroidPlatformStateStoreException) {
        throw AndroidControlV1OperationException(
            code = ErrorCode.ERROR_CODE_PERSISTENCE_FAILED,
            origin = ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
            message = "durable Android SQLite authority could not be read",
            retryable = true,
        )
    }

    private fun positiveClock(field: String): Long {
        val value = clock()
        if (value <= 0) {
            throw AndroidControlV1ProviderDataException(field, "platform clock must be positive")
        }
        return value
    }

    private fun stalePageToken(message: String): Nothing = throw AndroidControlV1OperationException(
        code = ErrorCode.ERROR_CODE_CONFLICT,
        origin = ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
        message = message,
        retryable = true,
        violations = listOf(violation("list_host_commands.page_token", message)),
    )

    private data class ProjectedCommand(
        val record: AndroidHostCommandRecord,
        val receipt: HostCommandReceipt,
    )

    private companion object {
        const val MAX_PAGE_SIZE = 256
        const val DEFAULT_PAGE_SIZE = 50
        const val MAX_PAGE_TOKEN_CHARS = 512
        const val SNAPSHOT_TTL_MS = 5L * 60 * 1_000
        const val MAX_SNAPSHOT_FUTURE_SKEW_MS = 5L * 60 * 1_000
        val LISTABLE_STATES = setOf(
            MutationState.MUTATION_STATE_RESERVED,
            MutationState.MUTATION_STATE_RUNNING,
            MutationState.MUTATION_STATE_COMMITTED,
            MutationState.MUTATION_STATE_REJECTED_TERMINAL,
            MutationState.MUTATION_STATE_UNKNOWN,
            MutationState.MUTATION_STATE_OUTCOME_EVICTED,
            MutationState.MUTATION_STATE_EXPIRED,
        )
    }
}

/** Strict domain-to-protobuf mapper shared by query/list and future host mutation responses. */
internal object AndroidControlV1HostCommandProtoMapper {
    fun ref(value: MutationRef, field: String): AndroidHostCommandRef {
        val operation = value.operation.androidHostOperation()
            ?: invalid("$field.operation", "operation is not a supported host command")
        if (!PAYLOAD_FINGERPRINT_PATTERN.matches(value.payloadFingerprint)) {
            invalid(
                "$field.payload_fingerprint",
                "use sha256 followed by 64 lowercase hexadecimal digits",
            )
        }
        val match = LOGICAL_ID_PATTERN.matchEntire(value.logicalId)
        val created = match?.groupValues?.getOrNull(1)?.toLongOrNull()
        val expires = match?.groupValues?.getOrNull(2)?.toLongOrNull()
        val nonce = match?.groupValues?.getOrNull(3)
        if (
            match == null ||
            created == null ||
            expires == null ||
            nonce == ZERO_NONCE ||
            created != value.createdUnixMs ||
            expires != value.expiresUnixMs
        ) {
            invalid(
                "$field.logical_id",
                "logical ID must canonically bind its timestamps and a non-zero nonce",
            )
        }
        if (
            value.createdUnixMs <= 0 ||
            value.expiresUnixMs <= value.createdUnixMs ||
            value.expiresUnixMs - value.createdUnixMs > RECOVERY_HORIZON_MS
        ) {
            invalid(
                "$field.expires_unix_ms",
                "recovery horizon must be positive and at most 30 days",
            )
        }
        return AndroidHostCommandRef(
            logicalID = value.logicalId,
            operation = operation,
            payloadFingerprint = value.payloadFingerprint,
            createdUnixMs = value.createdUnixMs,
            expiresUnixMs = value.expiresUnixMs,
        )
    }

    fun receipt(
        record: AndroidHostCommandRecord,
        witness: AndroidHostStateVersion,
        observedUnixMs: Long,
        replayed: Boolean,
    ): HostCommandReceipt {
        val terminalAfterRecoveryWindow =
            record.terminalUnixMs?.let { it > record.ref.expiresUnixMs } == true
        val projected = if (
            observedUnixMs >= record.ref.expiresUnixMs &&
            (!record.state.terminal || terminalAfterRecoveryWindow)
        ) {
            record.copy(
                phase = AndroidHostCommandPhase.Settled,
                state = AndroidHostCommandState.Expired,
                updatedUnixMs = record.ref.expiresUnixMs,
                terminalUnixMs = record.ref.expiresUnixMs,
                resultJSON = null,
                error = null,
            )
        } else {
            record
        }
        validateReceiptProjection(projected)
        return receiptBuilder(projected.ref, projected.state, projected.phase, witness)
            .setReplayed(replayed && projected.state.terminal)
            .setUpdatedUnixMs(projected.updatedUnixMs)
            .also { builder ->
                projected.terminalUnixMs?.let(builder::setTerminalUnixMs)
                projected.targetSession?.let { builder.tunnelSession = tunnelSession(it) }
                projected.error?.let { builder.terminalError = structuredError(it) }
            }
            .build()
    }

    fun synthetic(
        ref: AndroidHostCommandRef,
        state: AndroidHostCommandState,
        terminalUnixMs: Long,
        witness: AndroidHostStateVersion,
    ): HostCommandReceipt {
        require(state in setOf(AndroidHostCommandState.OutcomeEvicted, AndroidHostCommandState.Expired)) {
            "only identity-preserving terminal query outcomes may be synthetic"
        }
        if (terminalUnixMs !in ref.createdUnixMs..ref.expiresUnixMs) {
            throw AndroidControlV1ProviderDataException(
                "query_host_command.command.terminal_unix_ms",
                "synthetic host command terminal time is invalid",
            )
        }
        return receiptBuilder(ref, state, AndroidHostCommandPhase.Settled, witness)
            .setUpdatedUnixMs(terminalUnixMs)
            .setTerminalUnixMs(terminalUnixMs)
            .build()
    }

    fun hostStateVersion(value: AndroidHostStateVersion): HostStateVersion =
        HostStateVersion.newBuilder()
            .setLineage(value.lineage)
            .setGeneration(value.generation)
            .build()

    private fun receiptBuilder(
        ref: AndroidHostCommandRef,
        state: AndroidHostCommandState,
        phase: AndroidHostCommandPhase,
        witness: AndroidHostStateVersion,
    ): HostCommandReceipt.Builder = HostCommandReceipt.newBuilder()
        .setRef(mutationRef(ref))
        .setState(state.protoState())
        .setPhase(phase.protoPhase())
        .setHostStateVersion(hostStateVersion(witness))

    private fun validateReceiptProjection(record: AndroidHostCommandRecord) {
        if (record.updatedUnixMs <= 0 || record.updatedUnixMs < record.createdUnixMs) {
            data("host_command_receipt.updated_unix_ms", "host command update time is invalid")
        }
        if (record.state.terminal) {
            val terminalAt = record.terminalUnixMs
                ?: data("host_command_receipt.terminal_unix_ms", "terminal host command omitted its time")
            if (
                record.phase != AndroidHostCommandPhase.Settled ||
                terminalAt != record.updatedUnixMs ||
                terminalAt > record.ref.expiresUnixMs
            ) {
                data("host_command_receipt", "terminal host command metadata is inconsistent")
            }
        } else if (record.phase == AndroidHostCommandPhase.Settled || record.terminalUnixMs != null) {
            data("host_command_receipt", "non-terminal host command contains terminal metadata")
        }
        if ((record.state == AndroidHostCommandState.RejectedTerminal) != (record.error != null)) {
            data("host_command_receipt.terminal_error", "host command terminal error is inconsistent")
        }
    }

    private fun mutationRef(value: AndroidHostCommandRef): MutationRef = MutationRef.newBuilder()
        .setLogicalId(value.logicalID)
        .setOperation(value.operation.protoOperation())
        .setPayloadFingerprint(value.payloadFingerprint)
        .setCreatedUnixMs(value.createdUnixMs)
        .setExpiresUnixMs(value.expiresUnixMs)
        .build()

    private fun tunnelSession(value: AndroidTunnelSessionCursor): TunnelSessionCursor =
        TunnelSessionCursor.newBuilder()
            .setRef(
                TunnelSessionRef.newBuilder()
                    .setOpaqueId(value.ref.token)
                    .setGeneration(value.ref.generation),
            )
            .setRevision(value.revision)
            .setUpdatedUnixMs(value.updatedUnixMs)
            .build()

    private fun structuredError(value: AndroidHostCommandError): StructuredError =
        StructuredError.newBuilder()
            .setCode(value.code.protoErrorCode())
            .setOrigin(ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST)
            .setMessage(value.message)
            .setRetryable(value.retryable)
            .build()

    private fun data(field: String, message: String): Nothing =
        throw AndroidControlV1ProviderDataException(field, message)

    private const val RECOVERY_HORIZON_MS = 30L * 24 * 60 * 60 * 1_000
    private const val ZERO_NONCE = "00000000000000000000000000000000"
    private val LOGICAL_ID_PATTERN = Regex("m1:([1-9][0-9]*):([1-9][0-9]*):([0-9a-f]{32})")
    private val PAYLOAD_FINGERPRINT_PATTERN = Regex("sha256:[0-9a-f]{64}")
}

private data class AndroidHostCommandPageCursor(
    val createdUnixMs: Long,
    val logicalID: String,
    val filterMask: Int,
    val snapshotVersion: AndroidHostStateVersion,
    val snapshotUnixMs: Long,
    val dedupeFloorUnixMs: Long,
)

/** Canonical checksummed binary token; callers never parse journal cursors as presentation JSON. */
private object AndroidHostCommandPageTokenCodec {
    fun encode(cursor: AndroidHostCommandPageCursor): String {
        val payload = ByteArrayOutputStream().use { bytes ->
            DataOutputStream(bytes).use { output ->
                output.writeInt(MAGIC)
                output.writeLong(cursor.createdUnixMs)
                output.writeBoundedString(cursor.logicalID)
                output.writeInt(cursor.filterMask)
                output.writeBoundedString(cursor.snapshotVersion.lineage)
                output.writeLong(cursor.snapshotVersion.generation)
                output.writeLong(cursor.snapshotUnixMs)
                output.writeLong(cursor.dedupeFloorUnixMs)
            }
            bytes.toByteArray()
        }
        val token = encodeBase64UrlWithoutPadding(payload + sha256(payload))
        check(token.length <= MAX_TOKEN_CHARS) { "host command page token exceeds its wire limit" }
        return token
    }

    fun decode(token: String): AndroidHostCommandPageCursor {
        require(token.length in 1..MAX_TOKEN_CHARS && TOKEN_PATTERN.matches(token))
        val encoded = try {
            decodeBase64UrlWithoutPadding(token)
        } catch (_: IllegalArgumentException) {
            throw IllegalArgumentException("invalid base64url page token")
        }
        require(encoded.size in MIN_TOKEN_BYTES..MAX_TOKEN_BYTES)
        val payload = encoded.copyOfRange(0, encoded.size - SHA256_BYTES)
        val checksum = encoded.copyOfRange(encoded.size - SHA256_BYTES, encoded.size)
        require(MessageDigest.isEqual(checksum, sha256(payload)))
        return try {
            DataInputStream(ByteArrayInputStream(payload)).use { input ->
                require(input.readInt() == MAGIC)
                val created = input.readLong()
                val logicalID = input.readBoundedString(MAX_LOGICAL_ID_BYTES)
                val filterMask = input.readInt()
                val lineage = input.readBoundedString(MAX_LINEAGE_BYTES)
                val generation = input.readLong()
                val snapshotUnixMs = input.readLong()
                val floor = input.readLong()
                require(input.available() == 0)
                val version = AndroidHostStateVersion(lineage, generation)
                val match = LOGICAL_ID_PATTERN.matchEntire(logicalID)
                val logicalCreated = match?.groupValues?.getOrNull(1)?.toLongOrNull()
                val logicalExpires = match?.groupValues?.getOrNull(2)?.toLongOrNull()
                val nonce = match?.groupValues?.getOrNull(3)
                require(
                    logicalCreated == created &&
                        logicalExpires != null &&
                        logicalExpires > created &&
                        logicalExpires - created <= RECOVERY_HORIZON_MS &&
                        nonce != ZERO_NONCE
                )
                require(created > 0 && snapshotUnixMs > 0 && floor >= 0)
                require(filterMask and ALLOWED_FILTER_MASK.inv() == 0)
                AndroidHostCommandPageCursor(
                    createdUnixMs = created,
                    logicalID = logicalID,
                    filterMask = filterMask,
                    snapshotVersion = version,
                    snapshotUnixMs = snapshotUnixMs,
                    dedupeFloorUnixMs = floor,
                )
            }
        } catch (error: IOException) {
            throw IllegalArgumentException("truncated page token", error)
        }
    }

    private fun DataOutputStream.writeBoundedString(value: String) {
        val bytes = value.toByteArray(StandardCharsets.UTF_8)
        writeInt(bytes.size)
        write(bytes)
    }

    private fun DataInputStream.readBoundedString(limit: Int): String {
        val length = readInt()
        require(length in 1..limit)
        val bytes = ByteArray(length)
        readFully(bytes)
        return try {
            StandardCharsets.UTF_8.newDecoder()
                .onMalformedInput(CodingErrorAction.REPORT)
                .onUnmappableCharacter(CodingErrorAction.REPORT)
                .decode(ByteBuffer.wrap(bytes))
                .toString()
        } catch (error: Exception) {
            throw IllegalArgumentException("page token contains invalid UTF-8", error)
        }
    }

    private fun sha256(value: ByteArray): ByteArray = MessageDigest.getInstance("SHA-256").digest(value)

    /** RFC 4648 base64url without padding, implemented without the API-26 java.util.Base64 API. */
    private fun encodeBase64UrlWithoutPadding(value: ByteArray): String {
        val encoded = StringBuilder((value.size * 4 + 2) / 3)
        var index = 0
        while (index + 3 <= value.size) {
            val first = value[index++].toInt() and 0xff
            val second = value[index++].toInt() and 0xff
            val third = value[index++].toInt() and 0xff
            encoded.append(BASE64URL_ALPHABET[first ushr 2])
            encoded.append(BASE64URL_ALPHABET[((first and 0x03) shl 4) or (second ushr 4)])
            encoded.append(BASE64URL_ALPHABET[((second and 0x0f) shl 2) or (third ushr 6)])
            encoded.append(BASE64URL_ALPHABET[third and 0x3f])
        }
        when (value.size - index) {
            1 -> {
                val first = value[index].toInt() and 0xff
                encoded.append(BASE64URL_ALPHABET[first ushr 2])
                encoded.append(BASE64URL_ALPHABET[(first and 0x03) shl 4])
            }
            2 -> {
                val first = value[index].toInt() and 0xff
                val second = value[index + 1].toInt() and 0xff
                encoded.append(BASE64URL_ALPHABET[first ushr 2])
                encoded.append(BASE64URL_ALPHABET[((first and 0x03) shl 4) or (second ushr 4)])
                encoded.append(BASE64URL_ALPHABET[(second and 0x0f) shl 2])
            }
        }
        return encoded.toString()
    }

    private fun decodeBase64UrlWithoutPadding(value: String): ByteArray {
        require(value.isNotEmpty() && value.length % 4 != 1)
        val decoded = ByteArray(value.length * 6 / 8)
        var outputIndex = 0
        var buffer = 0
        var bufferedBits = 0
        value.forEach { character ->
            val sextet = when (character) {
                in 'A'..'Z' -> character.code - 'A'.code
                in 'a'..'z' -> character.code - 'a'.code + 26
                in '0'..'9' -> character.code - '0'.code + 52
                '-' -> 62
                '_' -> 63
                else -> throw IllegalArgumentException("invalid base64url character")
            }
            buffer = (buffer shl 6) or sextet
            bufferedBits += 6
            if (bufferedBits >= 8) {
                bufferedBits -= 8
                decoded[outputIndex++] = (buffer ushr bufferedBits).toByte()
                buffer = if (bufferedBits == 0) 0 else buffer and ((1 shl bufferedBits) - 1)
            }
        }
        require(outputIndex == decoded.size && buffer == 0)
        return decoded
    }

    private const val MAGIC = 0x4e504831
    private const val SHA256_BYTES = 32
    private const val MIN_TOKEN_BYTES = 96
    private const val MAX_TOKEN_BYTES = 512
    private const val MAX_TOKEN_CHARS = 512
    private const val MAX_LOGICAL_ID_BYTES = 128
    private const val MAX_LINEAGE_BYTES = 64
    private const val RECOVERY_HORIZON_MS = 30L * 24 * 60 * 60 * 1_000
    private const val ZERO_NONCE = "00000000000000000000000000000000"
    private const val BASE64URL_ALPHABET =
        "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
    private val TOKEN_PATTERN = Regex("[A-Za-z0-9_-]+")
    private val LOGICAL_ID_PATTERN = Regex("m1:([1-9][0-9]*):([1-9][0-9]*):([0-9a-f]{32})")
    private val ALLOWED_FILTER_MASK = (1..7).fold(0) { mask, state -> mask or (1 shl state) }
}

private fun stateMask(states: List<MutationState>): Int =
    states.fold(0) { mask, state -> mask or stateBit(state) }

private fun stateBit(state: MutationState): Int =
    if (state.number in 1..7) 1 shl state.number else 0

private fun AndroidHostCommandOperation.protoOperation(): Operation = when (this) {
    AndroidHostCommandOperation.UpdateUiPreferences -> Operation.OPERATION_UPDATE_UI_PREFERENCES
    AndroidHostCommandOperation.ApplyTunnelPreferences -> Operation.OPERATION_APPLY_TUNNEL_PREFERENCES
    AndroidHostCommandOperation.StartTunnel -> Operation.OPERATION_START_TUNNEL
    AndroidHostCommandOperation.StopTunnel -> Operation.OPERATION_STOP_TUNNEL
    AndroidHostCommandOperation.RecoverTunnelSession -> Operation.OPERATION_RECOVER_TUNNEL_SESSION
    AndroidHostCommandOperation.ReconcileCoreRuntimeMutation,
    AndroidHostCommandOperation.ReconcileCoreRuntimeSnapshot,
    AndroidHostCommandOperation.RestoreNativeRuntime,
    -> error("internal Host operation is not a control.v1 operation")
}

private fun Operation.androidHostOperation(): AndroidHostCommandOperation? = when (this) {
    Operation.OPERATION_UPDATE_UI_PREFERENCES -> AndroidHostCommandOperation.UpdateUiPreferences
    Operation.OPERATION_APPLY_TUNNEL_PREFERENCES -> AndroidHostCommandOperation.ApplyTunnelPreferences
    Operation.OPERATION_START_TUNNEL -> AndroidHostCommandOperation.StartTunnel
    Operation.OPERATION_STOP_TUNNEL -> AndroidHostCommandOperation.StopTunnel
    Operation.OPERATION_RECOVER_TUNNEL_SESSION -> AndroidHostCommandOperation.RecoverTunnelSession
    else -> null
}

private fun AndroidHostCommandState.protoState(): MutationState = when (this) {
    AndroidHostCommandState.Reserved -> MutationState.MUTATION_STATE_RESERVED
    AndroidHostCommandState.Running -> MutationState.MUTATION_STATE_RUNNING
    AndroidHostCommandState.Committed -> MutationState.MUTATION_STATE_COMMITTED
    AndroidHostCommandState.RejectedTerminal -> MutationState.MUTATION_STATE_REJECTED_TERMINAL
    AndroidHostCommandState.Unknown -> MutationState.MUTATION_STATE_UNKNOWN
    AndroidHostCommandState.OutcomeEvicted -> MutationState.MUTATION_STATE_OUTCOME_EVICTED
    AndroidHostCommandState.Expired -> MutationState.MUTATION_STATE_EXPIRED
}

private fun AndroidHostCommandPhase.protoPhase(): HostCommandPhase = when (this) {
    AndroidHostCommandPhase.Preparing -> HostCommandPhase.HOST_COMMAND_PHASE_PREPARING
    AndroidHostCommandPhase.WaitingExternal -> HostCommandPhase.HOST_COMMAND_PHASE_WAITING_EXTERNAL
    AndroidHostCommandPhase.Dispatched -> HostCommandPhase.HOST_COMMAND_PHASE_DISPATCHED
    AndroidHostCommandPhase.Settled -> HostCommandPhase.HOST_COMMAND_PHASE_SETTLED
}

private fun AndroidHostCommandErrorCode.protoErrorCode(): ErrorCode = when (this) {
    AndroidHostCommandErrorCode.InvalidArgument -> ErrorCode.ERROR_CODE_INVALID_ARGUMENT
    AndroidHostCommandErrorCode.NotFound -> ErrorCode.ERROR_CODE_NOT_FOUND
    AndroidHostCommandErrorCode.Conflict -> ErrorCode.ERROR_CODE_CONFLICT
    AndroidHostCommandErrorCode.FailedPrecondition -> ErrorCode.ERROR_CODE_FAILED_PRECONDITION
    AndroidHostCommandErrorCode.PermissionDenied -> ErrorCode.ERROR_CODE_PERMISSION_DENIED
    AndroidHostCommandErrorCode.Unavailable -> ErrorCode.ERROR_CODE_UNAVAILABLE
    AndroidHostCommandErrorCode.DeadlineExceeded -> ErrorCode.ERROR_CODE_DEADLINE_EXCEEDED
    AndroidHostCommandErrorCode.Cancelled -> ErrorCode.ERROR_CODE_CANCELLED
    AndroidHostCommandErrorCode.UnsupportedOperation -> ErrorCode.ERROR_CODE_UNSUPPORTED_OPERATION
    AndroidHostCommandErrorCode.PersistenceFailed -> ErrorCode.ERROR_CODE_PERSISTENCE_FAILED
    AndroidHostCommandErrorCode.Internal -> ErrorCode.ERROR_CODE_INTERNAL
    AndroidHostCommandErrorCode.ProtocolMismatch -> ErrorCode.ERROR_CODE_PROTOCOL_MISMATCH
}

private fun invalid(field: String, description: String): Nothing = throw AndroidControlV1OperationException(
    code = ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
    origin = ErrorOrigin.ERROR_ORIGIN_TRANSPORT,
    message = "typed host command query request is invalid",
    violations = listOf(violation(field, description)),
)

private fun violation(field: String, description: String): FieldViolation =
    FieldViolation.newBuilder().setField(field).setDescription(description).build()
