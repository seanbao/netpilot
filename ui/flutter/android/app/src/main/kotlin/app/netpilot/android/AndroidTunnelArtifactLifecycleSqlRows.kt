package app.netpilot.android

import java.security.MessageDigest
import java.util.Collections

/** One lifecycle authority row. Snapshot bytes are always owned defensively. */
internal class AndroidTunnelArtifactLifecycleStateSqlRow(
    val epoch: Long,
    canonicalSnapshotBytes: ByteArray,
) {
    private val ownedSnapshotBytes = canonicalSnapshotBytes.copyOf()

    init {
        require(epoch > 0) { "artifact lifecycle SQL epoch must be positive" }
        require(ownedSnapshotBytes.size in 1..AndroidTunnelArtifactLifecycleSnapshotCodec.MAX_SNAPSHOT_BYTES) {
            "artifact lifecycle SQL snapshot size is invalid"
        }
    }

    fun canonicalSnapshotBytes(): ByteArray = ownedSnapshotBytes.copyOf()

    override fun equals(other: Any?): Boolean =
        other is AndroidTunnelArtifactLifecycleStateSqlRow &&
            epoch == other.epoch &&
            ownedSnapshotBytes.contentEquals(other.ownedSnapshotBytes)

    override fun hashCode(): Int = 31 * epoch.hashCode() + ownedSnapshotBytes.contentHashCode()
}

/** One normalized descriptor reference; equal content may have multiple provenance pins. */
internal data class AndroidTunnelArtifactLifecycleDescriptorPinSqlRow(
    val contentSha256: String,
    val contentSizeBytes: Long,
    val sourceLineage: String,
    val sourceGeneration: Long,
    val smartRouting: Boolean,
) {
    init {
        descriptor()
    }

    internal fun descriptor(): AndroidTunnelArtifactDescriptor = AndroidTunnelArtifactDescriptor(
        content = AndroidTunnelArtifactContentIdentity(contentSha256, contentSizeBytes),
        provenance = AndroidTunnelArtifactProvenance(
            sourceStateVersion = AndroidCoreStateVersion(sourceLineage, sourceGeneration),
            smartRouting = smartRouting,
        ),
    )
}

/** Immutable row batch intended for one future SQLite transaction. */
internal class AndroidTunnelArtifactLifecycleSqlRows(
    val state: AndroidTunnelArtifactLifecycleStateSqlRow,
    descriptorPins: List<AndroidTunnelArtifactLifecycleDescriptorPinSqlRow>,
) {
    val descriptorPins: List<AndroidTunnelArtifactLifecycleDescriptorPinSqlRow> =
        Collections.unmodifiableList(ArrayList(descriptorPins))

    override fun equals(other: Any?): Boolean =
        other is AndroidTunnelArtifactLifecycleSqlRows &&
            state == other.state &&
            descriptorPins == other.descriptorPins

    override fun hashCode(): Int = 31 * state.hashCode() + descriptorPins.hashCode()
}

internal data class AndroidTunnelArtifactLifecycleGcPins(
    val epoch: Long,
    val contentHashes: Set<String>,
) {
    init {
        require(epoch > 0) { "artifact lifecycle GC pin epoch must be positive" }
        require(contentHashes == contentHashes.toSortedSet()) {
            "artifact lifecycle GC hashes are not canonical"
        }
        contentHashes.forEach { hash ->
            require(Regex("[0-9a-f]{64}").matches(hash)) { "artifact lifecycle GC hash is invalid" }
        }
    }
}

internal class AndroidTunnelArtifactLifecycleSqlRowsCorruptException(
    message: String,
    cause: Throwable? = null,
) : IllegalStateException(message, cause)

/** Pure state/snapshot-to-normalized-row projection. It performs no SQL or filesystem work. */
internal object AndroidTunnelArtifactLifecycleSqlRowCodec {
    const val MAX_DESCRIPTOR_PINS =
        AndroidTunnelArtifactLifecycleSnapshotCodec.MAX_CLEANUP_OWNERS +
            AndroidTunnelArtifactLifecycleSnapshotCodec.MAX_RETAINED_DESCRIPTORS + 4

    fun encode(state: AndroidTunnelArtifactLifecycleState): AndroidTunnelArtifactLifecycleSqlRows {
        val snapshotBytes = AndroidTunnelArtifactLifecycleSnapshotCodec.encode(state)
        val pins = canonicalPins(
            AndroidTunnelArtifactLifecycle.references(state).descriptors.map { it.pin() },
        )
        check(pins.size <= MAX_DESCRIPTOR_PINS) { "artifact lifecycle descriptor pin capacity exceeded" }
        return AndroidTunnelArtifactLifecycleSqlRows(
            state = AndroidTunnelArtifactLifecycleStateSqlRow(state.epoch, snapshotBytes),
            descriptorPins = pins,
        )
    }

    fun decode(rows: AndroidTunnelArtifactLifecycleSqlRows): AndroidTunnelArtifactLifecycleState = protect {
        val snapshotBytes = rows.state.canonicalSnapshotBytes()
        val snapshot = AndroidTunnelArtifactLifecycleSnapshotCodec.decodeSnapshot(snapshotBytes)
        if (snapshot.epoch != rows.state.epoch) {
            corrupt("artifact lifecycle SQL epoch does not match snapshot")
        }
        val canonicalSnapshot = AndroidTunnelArtifactLifecycleSnapshotCodec.encodeSnapshot(snapshot)
        if (!MessageDigest.isEqual(snapshotBytes, canonicalSnapshot)) {
            corrupt("artifact lifecycle SQL snapshot bytes are not canonical")
        }

        validatePins(rows.descriptorPins)
        val state = AndroidTunnelArtifactLifecycleSnapshotCodec.restore(snapshot)
        val expectedPins = canonicalPins(
            AndroidTunnelArtifactLifecycle.references(state).descriptors.map { it.pin() },
        )
        if (rows.descriptorPins != expectedPins) {
            val actual = rows.descriptorPins.toSet()
            val expected = expectedPins.toSet()
            val missing = expected - actual
            val extra = actual - expected
            corrupt(
                "artifact lifecycle SQL descriptor pins differ from complete references " +
                    "(missing=${missing.size}, extra=${extra.size})",
            )
        }
        state
    }

    /** GC must call this validating path; reading hash rows without the snapshot is unsafe. */
    fun gcPins(rows: AndroidTunnelArtifactLifecycleSqlRows): AndroidTunnelArtifactLifecycleGcPins {
        val state = decode(rows)
        val hashes = AndroidTunnelArtifactLifecycle.referencedHashes(state).toSortedSet()
        return AndroidTunnelArtifactLifecycleGcPins(
            epoch = state.epoch,
            contentHashes = Collections.unmodifiableSet(hashes),
        )
    }

    private fun validatePins(pins: List<AndroidTunnelArtifactLifecycleDescriptorPinSqlRow>) {
        if (pins.size > MAX_DESCRIPTOR_PINS) corrupt("artifact lifecycle SQL descriptor pin capacity exceeded")
        if (pins.distinct().size != pins.size) {
            corrupt("artifact lifecycle SQL descriptor pins contain a duplicate")
        }
        if (pins != canonicalPins(pins)) {
            corrupt("artifact lifecycle SQL descriptor pins are not canonically ordered")
        }
        pins.groupBy(AndroidTunnelArtifactLifecycleDescriptorPinSqlRow::contentSha256)
            .forEach { (hash, values) ->
                if (values.map { it.contentSizeBytes }.distinct().size != 1) {
                    corrupt("artifact lifecycle SQL content hash $hash has conflicting sizes")
                }
            }
    }

    private fun canonicalPins(
        pins: Collection<AndroidTunnelArtifactLifecycleDescriptorPinSqlRow>,
    ): List<AndroidTunnelArtifactLifecycleDescriptorPinSqlRow> = pins.sortedWith(PIN_COMPARATOR)

    private fun AndroidTunnelArtifactDescriptor.pin():
        AndroidTunnelArtifactLifecycleDescriptorPinSqlRow =
        AndroidTunnelArtifactLifecycleDescriptorPinSqlRow(
            contentSha256 = content.sha256,
            contentSizeBytes = content.sizeBytes,
            sourceLineage = sourceStateVersion.lineage,
            sourceGeneration = sourceStateVersion.generation,
            smartRouting = smartRouting,
        )

    private inline fun <Value> protect(block: () -> Value): Value = try {
        block()
    } catch (error: AndroidTunnelArtifactLifecycleSqlRowsCorruptException) {
        throw error
    } catch (error: Exception) {
        throw AndroidTunnelArtifactLifecycleSqlRowsCorruptException(
            "artifact lifecycle SQL rows are corrupt: ${error.message}",
            error,
        )
    }

    private fun corrupt(message: String): Nothing =
        throw AndroidTunnelArtifactLifecycleSqlRowsCorruptException(message)

    private val PIN_COMPARATOR = compareBy<AndroidTunnelArtifactLifecycleDescriptorPinSqlRow>(
        { it.contentSha256 },
        { it.contentSizeBytes },
        { it.sourceLineage },
        { it.sourceGeneration },
        { it.smartRouting },
    )
}
