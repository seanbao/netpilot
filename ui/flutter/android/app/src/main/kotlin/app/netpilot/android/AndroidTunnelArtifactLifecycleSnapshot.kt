package app.netpilot.android

import java.io.ByteArrayInputStream
import java.io.ByteArrayOutputStream
import java.io.DataInputStream
import java.io.DataOutputStream
import java.nio.ByteBuffer
import java.nio.CharBuffer
import java.nio.charset.CodingErrorAction
import java.nio.charset.StandardCharsets
import java.security.MessageDigest

internal data class AndroidTunnelArtifactSnapshotStateVersion(
    val lineage: String,
    val generation: Long,
) {
    init {
        AndroidCoreStateVersion(lineage, generation)
    }
}

internal data class AndroidTunnelArtifactSnapshotCursor(
    val token: String,
    val generation: Long,
    val revision: Long,
    val updatedUnixMs: Long,
) {
    init {
        require(SNAPSHOT_TOKEN_PATTERN.matches(token) && token != ZERO_SNAPSHOT_TOKEN) {
            "artifact snapshot cursor token is invalid"
        }
        require(generation > 0) { "artifact snapshot cursor generation is invalid" }
        require(revision > 0) { "artifact snapshot cursor revision is invalid" }
        require(updatedUnixMs > 0) { "artifact snapshot cursor time is invalid" }
    }
}

internal data class AndroidTunnelArtifactSnapshotContent(
    val sha256: String,
    val sizeBytes: Long,
) {
    init {
        AndroidTunnelArtifactContentIdentity(sha256, sizeBytes)
    }
}

internal data class AndroidTunnelArtifactSnapshotProvenance(
    val sourceStateVersion: AndroidTunnelArtifactSnapshotStateVersion,
    val smartRouting: Boolean,
)

internal data class AndroidTunnelArtifactSnapshotDescriptor(
    val content: AndroidTunnelArtifactSnapshotContent,
    val provenance: AndroidTunnelArtifactSnapshotProvenance,
)

internal data class AndroidTunnelArtifactSnapshotOwner(
    val cursor: AndroidTunnelArtifactSnapshotCursor,
    val descriptor: AndroidTunnelArtifactSnapshotDescriptor,
)

internal data class AndroidTunnelArtifactSnapshotPrepared(
    val operation: String,
    val expectedCursor: AndroidTunnelArtifactSnapshotCursor?,
    val descriptor: AndroidTunnelArtifactSnapshotDescriptor,
) {
    init {
        require(operation == OPERATION_START || operation == OPERATION_RELOAD) {
            "artifact snapshot prepared operation is invalid"
        }
    }
}

/** Redundant exact owner projection used as the durable Store/outbox CAS witness. */
internal data class AndroidTunnelArtifactSnapshotOwnerFence(
    val epoch: Long,
    val phase: String,
    val operation: String?,
    val durableCursor: AndroidTunnelArtifactSnapshotCursor?,
    val transitionBaseCursor: AndroidTunnelArtifactSnapshotCursor?,
    val desired: AndroidTunnelArtifactSnapshotOwner?,
    val applied: AndroidTunnelArtifactSnapshotOwner?,
    val rollback: AndroidTunnelArtifactSnapshotOwner?,
    val cleanupOwners: List<AndroidTunnelArtifactSnapshotOwner>,
)

/**
 * Storage-neutral, versioned projection of every artifact ownership role.
 *
 * Lists are canonical ordered sets. The owner fence intentionally duplicates the native-owner
 * subset; decode rejects any mismatch instead of choosing one copy as truth.
 */
internal data class AndroidTunnelArtifactLifecycleSnapshot(
    val schemaVersion: Int,
    val epoch: Long,
    val phase: String,
    val durableCursor: AndroidTunnelArtifactSnapshotCursor?,
    val operation: String?,
    val transitionBaseCursor: AndroidTunnelArtifactSnapshotCursor?,
    val prepared: AndroidTunnelArtifactSnapshotPrepared?,
    val desired: AndroidTunnelArtifactSnapshotOwner?,
    val applied: AndroidTunnelArtifactSnapshotOwner?,
    val rollback: AndroidTunnelArtifactSnapshotOwner?,
    val cleanupOwners: List<AndroidTunnelArtifactSnapshotOwner>,
    val retainedDescriptors: List<AndroidTunnelArtifactSnapshotDescriptor>,
    val failureReason: String?,
    val ownerFence: AndroidTunnelArtifactSnapshotOwnerFence,
) {
    init {
        AndroidTunnelArtifactLifecycleSnapshotCodec.validateSnapshot(this)
    }
}

internal class AndroidTunnelArtifactLifecycleSnapshotCorruptException(
    message: String,
    cause: Throwable? = null,
) : IllegalStateException(message, cause)

/** Strict, checksummed, deterministic binary codec for the lifecycle snapshot DTO. */
internal object AndroidTunnelArtifactLifecycleSnapshotCodec {
    const val SCHEMA_VERSION = 1
    const val MAX_SNAPSHOT_BYTES = 256 * 1024
    const val MAX_CLEANUP_OWNERS = 64
    const val MAX_RETAINED_DESCRIPTORS = 256

    private val MAGIC = "NPTALC01".toByteArray(StandardCharsets.US_ASCII)
    private const val DIGEST_BYTES = 32
    private const val MAX_PHASE_BYTES = 16
    private const val MAX_OPERATION_BYTES = 16
    private const val MAX_TOKEN_BYTES = 64
    private const val MAX_HASH_BYTES = 64
    private const val MAX_LINEAGE_BYTES = 35
    private const val MAX_FAILURE_BYTES = 512

    fun snapshot(state: AndroidTunnelArtifactLifecycleState): AndroidTunnelArtifactLifecycleSnapshot =
        AndroidTunnelArtifactLifecycleSnapshot(
            schemaVersion = SCHEMA_VERSION,
            epoch = state.epoch,
            phase = phaseWire(state.phase),
            durableCursor = state.durableCursor?.snapshot(),
            operation = state.operation?.let(::operationWire),
            transitionBaseCursor = state.transitionBaseCursor?.snapshot(),
            prepared = state.prepared?.snapshot(),
            desired = state.desired?.snapshot(),
            applied = state.applied?.snapshot(),
            rollback = state.rollback?.snapshot(),
            cleanupOwners = canonicalOwners(state.cleanupOwners.map { it.snapshot() }),
            retainedDescriptors = canonicalDescriptors(state.retainedArtifacts.map { it.snapshot() }),
            failureReason = state.failureReason,
            ownerFence = AndroidTunnelArtifactLifecycle.ownerFence(state).snapshot(),
        )

    fun restore(snapshot: AndroidTunnelArtifactLifecycleSnapshot): AndroidTunnelArtifactLifecycleState {
        validateSnapshot(snapshot)
        return restoreUnchecked(snapshot)
    }

    fun encode(state: AndroidTunnelArtifactLifecycleState): ByteArray = encodeSnapshot(snapshot(state))

    fun encodeSnapshot(snapshot: AndroidTunnelArtifactLifecycleSnapshot): ByteArray {
        validateSnapshot(snapshot)
        val payload = ByteArrayOutputStream().use { bytes ->
            DataOutputStream(bytes).use { output ->
                output.write(MAGIC)
                output.writeInt(snapshot.schemaVersion)
                output.writeLong(snapshot.epoch)
                output.writeString(snapshot.phase, MAX_PHASE_BYTES, "phase")
                output.writeNullableCursor(snapshot.durableCursor)
                output.writeNullableString(snapshot.operation, MAX_OPERATION_BYTES, "operation")
                output.writeNullableCursor(snapshot.transitionBaseCursor)
                output.writeNullablePrepared(snapshot.prepared)
                output.writeNullableOwner(snapshot.desired)
                output.writeNullableOwner(snapshot.applied)
                output.writeNullableOwner(snapshot.rollback)
                output.writeOwners(snapshot.cleanupOwners)
                output.writeDescriptors(snapshot.retainedDescriptors)
                output.writeNullableString(snapshot.failureReason, MAX_FAILURE_BYTES, "failure reason")
                output.writeFence(snapshot.ownerFence)
            }
            bytes.toByteArray()
        }
        val encoded = payload + sha256(payload)
        require(encoded.size <= MAX_SNAPSHOT_BYTES) { "artifact lifecycle snapshot is too large" }
        return encoded
    }

    fun decodeSnapshot(bytes: ByteArray): AndroidTunnelArtifactLifecycleSnapshot = protect {
        if (bytes.size !in (MAGIC.size + DIGEST_BYTES + 1)..MAX_SNAPSHOT_BYTES) {
            corrupt("artifact lifecycle snapshot size is invalid")
        }
        val payload = bytes.copyOfRange(0, bytes.size - DIGEST_BYTES)
        val expectedDigest = bytes.copyOfRange(bytes.size - DIGEST_BYTES, bytes.size)
        if (!MessageDigest.isEqual(expectedDigest, sha256(payload))) {
            corrupt("artifact lifecycle snapshot checksum does not match")
        }
        DataInputStream(ByteArrayInputStream(payload)).use { input ->
            val magic = ByteArray(MAGIC.size)
            input.readFully(magic)
            if (!magic.contentEquals(MAGIC)) corrupt("artifact lifecycle snapshot magic does not match")
            val snapshot = AndroidTunnelArtifactLifecycleSnapshot(
                schemaVersion = input.readInt(),
                epoch = input.readLong(),
                phase = input.readString(MAX_PHASE_BYTES, "phase"),
                durableCursor = input.readNullableCursor("durable cursor"),
                operation = input.readNullableString(MAX_OPERATION_BYTES, "operation"),
                transitionBaseCursor = input.readNullableCursor("transition base cursor"),
                prepared = input.readNullablePrepared(),
                desired = input.readNullableOwner("desired owner"),
                applied = input.readNullableOwner("applied owner"),
                rollback = input.readNullableOwner("rollback owner"),
                cleanupOwners = input.readOwners("cleanup owners"),
                retainedDescriptors = input.readDescriptors("retained descriptors"),
                failureReason = input.readNullableString(MAX_FAILURE_BYTES, "failure reason"),
                ownerFence = input.readFence(),
            )
            if (input.available() != 0) corrupt("artifact lifecycle snapshot has trailing payload")
            snapshot
        }
    }

    fun decode(bytes: ByteArray): AndroidTunnelArtifactLifecycleState = restore(decodeSnapshot(bytes))

    internal fun validateSnapshot(snapshot: AndroidTunnelArtifactLifecycleSnapshot) {
        require(snapshot.schemaVersion == SCHEMA_VERSION) {
            "unsupported artifact lifecycle snapshot schema ${snapshot.schemaVersion}"
        }
        require(snapshot.epoch > 0) { "artifact lifecycle snapshot epoch must be positive" }
        validateCanonicalOwners(snapshot.cleanupOwners, "cleanup owners")
        validateCanonicalDescriptors(snapshot.retainedDescriptors, "retained descriptors")
        validateCanonicalOwners(snapshot.ownerFence.cleanupOwners, "fence cleanup owners")
        require(snapshot.ownerFence.epoch > 0) { "artifact lifecycle fence epoch must be positive" }
        snapshot.failureReason?.let { strictUtf8(it, MAX_FAILURE_BYTES, "failure reason") }
        val restored = restoreUnchecked(snapshot)
        val expectedFence = AndroidTunnelArtifactLifecycle.ownerFence(restored).snapshot()
        require(snapshot.ownerFence == expectedFence) {
            "artifact lifecycle snapshot owner fence does not match projected owners"
        }
    }

    private fun restoreUnchecked(
        snapshot: AndroidTunnelArtifactLifecycleSnapshot,
    ): AndroidTunnelArtifactLifecycleState = AndroidTunnelArtifactLifecycleState(
        epoch = snapshot.epoch,
        phase = parsePhase(snapshot.phase),
        durableCursor = snapshot.durableCursor?.domain(),
        operation = snapshot.operation?.let(::parseOperation),
        transitionBaseCursor = snapshot.transitionBaseCursor?.domain(),
        prepared = snapshot.prepared?.domain(),
        desired = snapshot.desired?.domain(),
        applied = snapshot.applied?.domain(),
        rollback = snapshot.rollback?.domain(),
        cleanupOwners = snapshot.cleanupOwners.mapTo(linkedSetOf()) { it.domain() },
        retainedArtifacts = snapshot.retainedDescriptors.mapTo(linkedSetOf()) { it.domain() },
        failureReason = snapshot.failureReason,
    )

    private fun DataOutputStream.writeFence(value: AndroidTunnelArtifactSnapshotOwnerFence) {
        writeLong(value.epoch)
        writeString(value.phase, MAX_PHASE_BYTES, "fence phase")
        writeNullableString(value.operation, MAX_OPERATION_BYTES, "fence operation")
        writeNullableCursor(value.durableCursor)
        writeNullableCursor(value.transitionBaseCursor)
        writeNullableOwner(value.desired)
        writeNullableOwner(value.applied)
        writeNullableOwner(value.rollback)
        writeOwners(value.cleanupOwners)
    }

    private fun DataInputStream.readFence(): AndroidTunnelArtifactSnapshotOwnerFence =
        AndroidTunnelArtifactSnapshotOwnerFence(
            epoch = readLong(),
            phase = readString(MAX_PHASE_BYTES, "fence phase"),
            operation = readNullableString(MAX_OPERATION_BYTES, "fence operation"),
            durableCursor = readNullableCursor("fence durable cursor"),
            transitionBaseCursor = readNullableCursor("fence transition base cursor"),
            desired = readNullableOwner("fence desired owner"),
            applied = readNullableOwner("fence applied owner"),
            rollback = readNullableOwner("fence rollback owner"),
            cleanupOwners = readOwners("fence cleanup owners"),
        )

    private fun DataOutputStream.writeNullablePrepared(value: AndroidTunnelArtifactSnapshotPrepared?) {
        writePresence(value)
        if (value != null) {
            writeString(value.operation, MAX_OPERATION_BYTES, "prepared operation")
            writeNullableCursor(value.expectedCursor)
            writeDescriptor(value.descriptor)
        }
    }

    private fun DataInputStream.readNullablePrepared(): AndroidTunnelArtifactSnapshotPrepared? {
        if (!readPresence("prepared owner")) return null
        return AndroidTunnelArtifactSnapshotPrepared(
            operation = readString(MAX_OPERATION_BYTES, "prepared operation"),
            expectedCursor = readNullableCursor("prepared expected cursor"),
            descriptor = readDescriptor(),
        )
    }

    private fun DataOutputStream.writeNullableOwner(value: AndroidTunnelArtifactSnapshotOwner?) {
        writePresence(value)
        if (value != null) writeOwner(value)
    }

    private fun DataInputStream.readNullableOwner(field: String): AndroidTunnelArtifactSnapshotOwner? =
        if (readPresence(field)) readOwner() else null

    private fun DataOutputStream.writeOwners(values: List<AndroidTunnelArtifactSnapshotOwner>) {
        writeInt(values.size)
        values.forEach { writeOwner(it) }
    }

    private fun DataInputStream.readOwners(field: String): List<AndroidTunnelArtifactSnapshotOwner> {
        val count = readCount(MAX_CLEANUP_OWNERS, field)
        return List(count) { readOwner() }
    }

    private fun DataOutputStream.writeOwner(value: AndroidTunnelArtifactSnapshotOwner) {
        writeCursor(value.cursor)
        writeDescriptor(value.descriptor)
    }

    private fun DataInputStream.readOwner(): AndroidTunnelArtifactSnapshotOwner =
        AndroidTunnelArtifactSnapshotOwner(readCursor(), readDescriptor())

    private fun DataOutputStream.writeDescriptors(values: List<AndroidTunnelArtifactSnapshotDescriptor>) {
        writeInt(values.size)
        values.forEach { writeDescriptor(it) }
    }

    private fun DataInputStream.readDescriptors(field: String): List<AndroidTunnelArtifactSnapshotDescriptor> {
        val count = readCount(MAX_RETAINED_DESCRIPTORS, field)
        return List(count) { readDescriptor() }
    }

    private fun DataOutputStream.writeDescriptor(value: AndroidTunnelArtifactSnapshotDescriptor) {
        writeString(value.content.sha256, MAX_HASH_BYTES, "content hash")
        writeLong(value.content.sizeBytes)
        writeString(
            value.provenance.sourceStateVersion.lineage,
            MAX_LINEAGE_BYTES,
            "Core lineage",
        )
        writeLong(value.provenance.sourceStateVersion.generation)
        writeByte(if (value.provenance.smartRouting) 1 else 0)
    }

    private fun DataInputStream.readDescriptor(): AndroidTunnelArtifactSnapshotDescriptor =
        AndroidTunnelArtifactSnapshotDescriptor(
            content = AndroidTunnelArtifactSnapshotContent(
                sha256 = readString(MAX_HASH_BYTES, "content hash"),
                sizeBytes = readLong(),
            ),
            provenance = AndroidTunnelArtifactSnapshotProvenance(
                sourceStateVersion = AndroidTunnelArtifactSnapshotStateVersion(
                    lineage = readString(MAX_LINEAGE_BYTES, "Core lineage"),
                    generation = readLong(),
                ),
                smartRouting = readBoolean("smart routing"),
            ),
        )

    private fun DataOutputStream.writeNullableCursor(value: AndroidTunnelArtifactSnapshotCursor?) {
        writePresence(value)
        if (value != null) writeCursor(value)
    }

    private fun DataInputStream.readNullableCursor(field: String): AndroidTunnelArtifactSnapshotCursor? =
        if (readPresence(field)) readCursor() else null

    private fun DataOutputStream.writeCursor(value: AndroidTunnelArtifactSnapshotCursor) {
        writeString(value.token, MAX_TOKEN_BYTES, "cursor token")
        writeLong(value.generation)
        writeLong(value.revision)
        writeLong(value.updatedUnixMs)
    }

    private fun DataInputStream.readCursor(): AndroidTunnelArtifactSnapshotCursor =
        AndroidTunnelArtifactSnapshotCursor(
            token = readString(MAX_TOKEN_BYTES, "cursor token"),
            generation = readLong(),
            revision = readLong(),
            updatedUnixMs = readLong(),
        )

    private fun DataOutputStream.writeNullableString(value: String?, limit: Int, field: String) {
        writePresence(value)
        if (value != null) writeString(value, limit, field)
    }

    private fun DataInputStream.readNullableString(limit: Int, field: String): String? =
        if (readPresence(field)) readString(limit, field) else null

    private fun DataOutputStream.writeString(value: String, limit: Int, field: String) {
        val bytes = strictUtf8(value, limit, field)
        writeInt(bytes.size)
        write(bytes)
    }

    private fun DataInputStream.readString(limit: Int, field: String): String {
        val length = readInt()
        if (length !in 1..limit || length > available()) corrupt("artifact snapshot $field length is invalid")
        val bytes = ByteArray(length)
        readFully(bytes)
        return try {
            StandardCharsets.UTF_8.newDecoder()
                .onMalformedInput(CodingErrorAction.REPORT)
                .onUnmappableCharacter(CodingErrorAction.REPORT)
                .decode(ByteBuffer.wrap(bytes))
                .toString()
        } catch (error: Exception) {
            throw AndroidTunnelArtifactLifecycleSnapshotCorruptException(
                "artifact snapshot $field is not valid UTF-8",
                error,
            )
        }
    }

    private fun DataOutputStream.writePresence(value: Any?) = writeByte(if (value == null) 0 else 1)

    private fun DataInputStream.readPresence(field: String): Boolean = when (readUnsignedByte()) {
        0 -> false
        1 -> true
        else -> corrupt("artifact snapshot $field presence is invalid")
    }

    private fun DataInputStream.readBoolean(field: String): Boolean = when (readUnsignedByte()) {
        0 -> false
        1 -> true
        else -> corrupt("artifact snapshot $field boolean is invalid")
    }

    private fun DataInputStream.readCount(limit: Int, field: String): Int = readInt().also { count ->
        if (count !in 0..limit) corrupt("artifact snapshot $field count is invalid")
    }

    private fun strictUtf8(value: String, limit: Int, field: String): ByteArray {
        val bytes = try {
            val encoded = StandardCharsets.UTF_8.newEncoder()
                .onMalformedInput(CodingErrorAction.REPORT)
                .onUnmappableCharacter(CodingErrorAction.REPORT)
                .encode(CharBuffer.wrap(value))
            ByteArray(encoded.remaining()).also(encoded::get)
        } catch (error: Exception) {
            throw IllegalArgumentException("artifact snapshot $field is not encodable UTF-8", error)
        }
        require(bytes.size in 1..limit) { "artifact snapshot $field size is invalid" }
        return bytes
    }

    private fun validateCanonicalOwners(
        values: List<AndroidTunnelArtifactSnapshotOwner>,
        field: String,
    ) {
        require(values.size <= MAX_CLEANUP_OWNERS) { "artifact snapshot $field exceeds its limit" }
        require(values == canonicalOwners(values) && values.distinct().size == values.size) {
            "artifact snapshot $field is not a canonical ordered set"
        }
    }

    private fun validateCanonicalDescriptors(
        values: List<AndroidTunnelArtifactSnapshotDescriptor>,
        field: String,
    ) {
        require(values.size <= MAX_RETAINED_DESCRIPTORS) { "artifact snapshot $field exceeds its limit" }
        require(values == canonicalDescriptors(values) && values.distinct().size == values.size) {
            "artifact snapshot $field is not a canonical ordered set"
        }
    }

    private fun canonicalOwners(
        values: Collection<AndroidTunnelArtifactSnapshotOwner>,
    ): List<AndroidTunnelArtifactSnapshotOwner> = values.sortedWith(OWNER_COMPARATOR)

    private fun canonicalDescriptors(
        values: Collection<AndroidTunnelArtifactSnapshotDescriptor>,
    ): List<AndroidTunnelArtifactSnapshotDescriptor> = values.sortedWith(DESCRIPTOR_COMPARATOR)

    private fun AndroidTunnelArtifactSnapshotCursor.domain(): AndroidTunnelSessionCursor =
        AndroidTunnelSessionCursor(
            ref = AndroidTunnelSessionRef(token, generation),
            revision = revision,
            updatedUnixMs = updatedUnixMs,
        )

    private fun AndroidTunnelSessionCursor.snapshot(): AndroidTunnelArtifactSnapshotCursor =
        AndroidTunnelArtifactSnapshotCursor(ref.token, ref.generation, revision, updatedUnixMs)

    private fun AndroidTunnelArtifactSnapshotDescriptor.domain(): AndroidTunnelArtifactDescriptor =
        AndroidTunnelArtifactDescriptor(
            content = AndroidTunnelArtifactContentIdentity(content.sha256, content.sizeBytes),
            provenance = AndroidTunnelArtifactProvenance(
                sourceStateVersion = AndroidCoreStateVersion(
                    provenance.sourceStateVersion.lineage,
                    provenance.sourceStateVersion.generation,
                ),
                smartRouting = provenance.smartRouting,
            ),
        )

    private fun AndroidTunnelArtifactDescriptor.snapshot(): AndroidTunnelArtifactSnapshotDescriptor =
        AndroidTunnelArtifactSnapshotDescriptor(
            content = AndroidTunnelArtifactSnapshotContent(content.sha256, content.sizeBytes),
            provenance = AndroidTunnelArtifactSnapshotProvenance(
                sourceStateVersion = AndroidTunnelArtifactSnapshotStateVersion(
                    sourceStateVersion.lineage,
                    sourceStateVersion.generation,
                ),
                smartRouting = smartRouting,
            ),
        )

    private fun AndroidTunnelArtifactSnapshotOwner.domain(): AndroidTunnelArtifactOwner =
        AndroidTunnelArtifactOwner(cursor.domain(), descriptor.domain())

    private fun AndroidTunnelArtifactOwner.snapshot(): AndroidTunnelArtifactSnapshotOwner =
        AndroidTunnelArtifactSnapshotOwner(sessionCursor.snapshot(), artifact.snapshot())

    private fun AndroidTunnelArtifactSnapshotPrepared.domain(): AndroidPreparedTunnelArtifactOwnership =
        AndroidPreparedTunnelArtifactOwnership(
            operation = parseOperation(operation),
            expectedCursor = expectedCursor?.domain(),
            artifact = descriptor.domain(),
        )

    private fun AndroidPreparedTunnelArtifactOwnership.snapshot(): AndroidTunnelArtifactSnapshotPrepared =
        AndroidTunnelArtifactSnapshotPrepared(
            operation = operationWire(operation),
            expectedCursor = expectedCursor?.snapshot(),
            descriptor = artifact.snapshot(),
        )

    private fun AndroidTunnelArtifactOwnerFence.snapshot(): AndroidTunnelArtifactSnapshotOwnerFence =
        AndroidTunnelArtifactSnapshotOwnerFence(
            epoch = epoch,
            phase = phaseWire(phase),
            operation = operation?.let(::operationWire),
            durableCursor = durableCursor?.snapshot(),
            transitionBaseCursor = transitionBaseCursor?.snapshot(),
            desired = desired?.snapshot(),
            applied = applied?.snapshot(),
            rollback = rollback?.snapshot(),
            cleanupOwners = canonicalOwners(cleanupOwners.map { it.snapshot() }),
        )

    private fun phaseWire(value: AndroidTunnelArtifactLifecyclePhase): String = when (value) {
        AndroidTunnelArtifactLifecyclePhase.Empty -> "empty"
        AndroidTunnelArtifactLifecyclePhase.Stopped -> "stopped"
        AndroidTunnelArtifactLifecyclePhase.Stable -> "stable"
        AndroidTunnelArtifactLifecyclePhase.Prepared -> "prepared"
        AndroidTunnelArtifactLifecyclePhase.Recovering -> "recovering"
        AndroidTunnelArtifactLifecyclePhase.Applying -> "applying"
        AndroidTunnelArtifactLifecyclePhase.Unknown -> "unknown"
        AndroidTunnelArtifactLifecyclePhase.Failed -> "failed"
        AndroidTunnelArtifactLifecyclePhase.Stopping -> "stopping"
    }

    private fun parsePhase(value: String): AndroidTunnelArtifactLifecyclePhase = when (value) {
        "empty" -> AndroidTunnelArtifactLifecyclePhase.Empty
        "stopped" -> AndroidTunnelArtifactLifecyclePhase.Stopped
        "stable" -> AndroidTunnelArtifactLifecyclePhase.Stable
        "prepared" -> AndroidTunnelArtifactLifecyclePhase.Prepared
        "recovering" -> AndroidTunnelArtifactLifecyclePhase.Recovering
        "applying" -> AndroidTunnelArtifactLifecyclePhase.Applying
        "unknown" -> AndroidTunnelArtifactLifecyclePhase.Unknown
        "failed" -> AndroidTunnelArtifactLifecyclePhase.Failed
        "stopping" -> AndroidTunnelArtifactLifecyclePhase.Stopping
        else -> throw IllegalArgumentException("artifact lifecycle snapshot phase is unsupported: $value")
    }

    private fun operationWire(value: AndroidTunnelArtifactLifecycleOperation): String = when (value) {
        AndroidTunnelArtifactLifecycleOperation.Start -> OPERATION_START
        AndroidTunnelArtifactLifecycleOperation.Reload -> OPERATION_RELOAD
        AndroidTunnelArtifactLifecycleOperation.Stop -> OPERATION_STOP
    }

    private fun parseOperation(value: String): AndroidTunnelArtifactLifecycleOperation = when (value) {
        OPERATION_START -> AndroidTunnelArtifactLifecycleOperation.Start
        OPERATION_RELOAD -> AndroidTunnelArtifactLifecycleOperation.Reload
        OPERATION_STOP -> AndroidTunnelArtifactLifecycleOperation.Stop
        else -> throw IllegalArgumentException("artifact lifecycle snapshot operation is unsupported: $value")
    }

    private inline fun <Value> protect(block: () -> Value): Value = try {
        block()
    } catch (error: AndroidTunnelArtifactLifecycleSnapshotCorruptException) {
        throw error
    } catch (error: Exception) {
        throw AndroidTunnelArtifactLifecycleSnapshotCorruptException(
            "artifact lifecycle snapshot is corrupt: ${error.message}",
            error,
        )
    }

    private fun corrupt(message: String): Nothing =
        throw AndroidTunnelArtifactLifecycleSnapshotCorruptException(message)

    private fun sha256(value: ByteArray): ByteArray =
        MessageDigest.getInstance("SHA-256").digest(value)

    private val DESCRIPTOR_COMPARATOR = compareBy<AndroidTunnelArtifactSnapshotDescriptor>(
        { it.content.sha256 },
        { it.content.sizeBytes },
        { it.provenance.sourceStateVersion.lineage },
        { it.provenance.sourceStateVersion.generation },
        { it.provenance.smartRouting },
    )
    private val OWNER_COMPARATOR = compareBy<AndroidTunnelArtifactSnapshotOwner>(
        { it.cursor.token },
        { it.cursor.generation },
        { it.cursor.revision },
        { it.cursor.updatedUnixMs },
        { it.descriptor.content.sha256 },
        { it.descriptor.content.sizeBytes },
        { it.descriptor.provenance.sourceStateVersion.lineage },
        { it.descriptor.provenance.sourceStateVersion.generation },
        { it.descriptor.provenance.smartRouting },
    )
}

private val SNAPSHOT_TOKEN_PATTERN = Regex("[0-9a-f]{64}")
private val ZERO_SNAPSHOT_TOKEN = "0".repeat(64)
private const val OPERATION_START = "start"
private const val OPERATION_RELOAD = "reload"
private const val OPERATION_STOP = "stop"
