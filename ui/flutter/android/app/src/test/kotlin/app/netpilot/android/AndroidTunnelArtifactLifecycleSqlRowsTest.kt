package app.netpilot.android

import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidTunnelArtifactLifecycleSqlRowsTest {
    @Test
    fun `round trip preserves snapshot epoch and every complete descriptor reference`() {
        val state = failedReplacementState().copy(
            retainedArtifacts = setOf(ARTIFACT_C, ARTIFACT_A_ALT_PROVENANCE),
        )

        val rows = AndroidTunnelArtifactLifecycleSqlRowCodec.encode(state)
        val decoded = AndroidTunnelArtifactLifecycleSqlRowCodec.decode(rows)

        assertEquals(state, decoded)
        assertEquals(state.epoch, rows.state.epoch)
        assertEquals(4, rows.descriptorPins.size)
        assertEquals(
            listOf(HASH_A, HASH_A, HASH_B, HASH_C),
            rows.descriptorPins.map { it.contentSha256 },
        )
        assertEquals(
            setOf(CORE_1, CORE_2, CORE_3),
            rows.descriptorPins.mapTo(mutableSetOf()) {
                AndroidCoreStateVersion(it.sourceLineage, it.sourceGeneration)
            },
        )
    }

    @Test
    fun `state row and row batch own caller bytes and lists defensively`() {
        val encoded = AndroidTunnelArtifactLifecycleSqlRowCodec.encode(failedReplacementState())
        val sourceBytes = encoded.state.canonicalSnapshotBytes()
        val stateRow = AndroidTunnelArtifactLifecycleStateSqlRow(encoded.state.epoch, sourceBytes)
        val expected = stateRow.canonicalSnapshotBytes()
        sourceBytes[0] = (sourceBytes[0].toInt() xor 0xff).toByte()
        assertArrayEquals(expected, stateRow.canonicalSnapshotBytes())

        val returned = stateRow.canonicalSnapshotBytes()
        returned[1] = (returned[1].toInt() xor 0xff).toByte()
        assertArrayEquals(expected, stateRow.canonicalSnapshotBytes())

        val mutablePins = encoded.descriptorPins.toMutableList()
        val rows = AndroidTunnelArtifactLifecycleSqlRows(stateRow, mutablePins)
        mutablePins.clear()
        assertEquals(encoded.descriptorPins, rows.descriptorPins)
        assertThrows(UnsupportedOperationException::class.java) {
            @Suppress("UNCHECKED_CAST")
            (rows.descriptorPins as MutableList<AndroidTunnelArtifactLifecycleDescriptorPinSqlRow>)
                .clear()
        }
    }

    @Test
    fun `projection is deterministic across role set insertion order`() {
        val base = failedReplacementState()
        val oldOwner = requireNotNull(base.applied)
        val extraOwner = owner(cursor(TOKEN_D, 9, 3, 99), ARTIFACT_C)
        val first = base.copy(
            cleanupOwners = linkedSetOf(extraOwner, oldOwner),
            retainedArtifacts = linkedSetOf(ARTIFACT_C, ARTIFACT_A_ALT_PROVENANCE),
        )
        val second = base.copy(
            cleanupOwners = linkedSetOf(oldOwner, extraOwner),
            retainedArtifacts = linkedSetOf(ARTIFACT_A_ALT_PROVENANCE, ARTIFACT_C),
        )

        val firstRows = AndroidTunnelArtifactLifecycleSqlRowCodec.encode(first)
        val secondRows = AndroidTunnelArtifactLifecycleSqlRowCodec.encode(second)

        assertEquals(firstRows, secondRows)
        assertArrayEquals(
            firstRows.state.canonicalSnapshotBytes(),
            secondRows.state.canonicalSnapshotBytes(),
        )
        assertEquals(firstRows.descriptorPins, secondRows.descriptorPins)
    }

    @Test
    fun `checksum and epoch mismatch fail closed`() {
        val valid = AndroidTunnelArtifactLifecycleSqlRowCodec.encode(failedReplacementState())
        val corruptBytes = valid.state.canonicalSnapshotBytes().also {
            it[it.lastIndex] = (it.last().toInt() xor 1).toByte()
        }
        val checksumMismatch = rows(
            AndroidTunnelArtifactLifecycleStateSqlRow(valid.state.epoch, corruptBytes),
            valid.descriptorPins,
        )
        val epochMismatch = rows(
            AndroidTunnelArtifactLifecycleStateSqlRow(valid.state.epoch + 1, valid.state.canonicalSnapshotBytes()),
            valid.descriptorPins,
        )

        assertCorrupt(checksumMismatch)
        assertCorrupt(epochMismatch)
    }

    @Test
    fun `missing extra and duplicate descriptor pins fail closed`() {
        val valid = AndroidTunnelArtifactLifecycleSqlRowCodec.encode(failedReplacementState())
        val missing = rows(valid.state, valid.descriptorPins.dropLast(1))
        val extraPin = pin(HASH_F, 999, CORE_3, smartRouting = false)
        val extra = rows(valid.state, valid.descriptorPins + extraPin)
        val duplicate = rows(
            valid.state,
            canonicalPins(valid.descriptorPins + valid.descriptorPins.first()),
        )

        assertCorrupt(missing)
        assertCorrupt(extra)
        assertCorrupt(duplicate)
    }

    @Test
    fun `pin order and same hash size conflict fail closed`() {
        val valid = AndroidTunnelArtifactLifecycleSqlRowCodec.encode(failedReplacementState())
        assertTrue(valid.descriptorPins.size > 1)
        val reversed = rows(valid.state, valid.descriptorPins.reversed())
        val first = valid.descriptorPins.first()
        val conflictingSize = first.copy(contentSizeBytes = first.contentSizeBytes + 1)
        val conflict = rows(
            valid.state,
            canonicalPins(valid.descriptorPins + conflictingSize),
        )

        assertCorrupt(reversed)
        assertCorrupt(conflict)
    }

    @Test
    fun `GC pins deduplicate content but retain every provenance row`() {
        val state = AndroidTunnelArtifactLifecycle.restoreStopped(
            cursor(TOKEN_A, 1, 1, 100),
            retainedArtifacts = setOf(ARTIFACT_A, ARTIFACT_A_ALT_PROVENANCE),
        )
        val rows = AndroidTunnelArtifactLifecycleSqlRowCodec.encode(state)
        val gcPins = AndroidTunnelArtifactLifecycleSqlRowCodec.gcPins(rows)

        assertEquals(2, rows.descriptorPins.size)
        assertEquals(setOf(HASH_A), gcPins.contentHashes)
        assertEquals(state.epoch, gcPins.epoch)

        val missingProvenance = rows(rows.state, rows.descriptorPins.dropLast(1))
        assertThrows(AndroidTunnelArtifactLifecycleSqlRowsCorruptException::class.java) {
            AndroidTunnelArtifactLifecycleSqlRowCodec.gcPins(missingProvenance)
        }

        val empty = AndroidTunnelArtifactLifecycleSqlRowCodec.gcPins(
            AndroidTunnelArtifactLifecycleSqlRowCodec.encode(AndroidTunnelArtifactLifecycle.empty()),
        )
        assertTrue(empty.contentHashes.isEmpty())
    }

    @Test
    fun `row capacity and primitive descriptor validation are bounded`() {
        assertThrows(IllegalArgumentException::class.java) {
            AndroidTunnelArtifactLifecycleStateSqlRow(1, ByteArray(0))
        }
        assertThrows(IllegalArgumentException::class.java) {
            AndroidTunnelArtifactLifecycleStateSqlRow(
                1,
                ByteArray(AndroidTunnelArtifactLifecycleSnapshotCodec.MAX_SNAPSHOT_BYTES + 1),
            )
        }
        assertThrows(IllegalArgumentException::class.java) {
            pin("A".repeat(64), 1, CORE_1, false)
        }
        assertThrows(IllegalArgumentException::class.java) {
            pin(HASH_A, 0, CORE_1, false)
        }
        assertThrows(IllegalArgumentException::class.java) {
            AndroidTunnelArtifactLifecycleDescriptorPinSqlRow(
                HASH_A,
                1,
                CORE_LINEAGE,
                0,
                false,
            )
        }

        val valid = AndroidTunnelArtifactLifecycleSqlRowCodec.encode(AndroidTunnelArtifactLifecycle.empty())
        val excessive = List(AndroidTunnelArtifactLifecycleSqlRowCodec.MAX_DESCRIPTOR_PINS + 1) {
            pin(HASH_F, 1, CORE_1, false)
        }
        assertCorrupt(rows(valid.state, excessive))
    }

    private fun failedReplacementState(): AndroidTunnelArtifactLifecycleState {
        val oldOwner = owner(cursor(TOKEN_A, 4, 7, 100), ARTIFACT_A)
        val desiredOwner = owner(cursor(TOKEN_B, 5, 1, 101), ARTIFACT_B)
        return AndroidTunnelArtifactLifecycle.markFailed(
            AndroidTunnelArtifactLifecycle.dispatchPrepared(
                AndroidTunnelArtifactLifecycle.prepareStart(
                    AndroidTunnelArtifactLifecycle.restoreStable(oldOwner),
                    ARTIFACT_B,
                ),
                desiredOwner.sessionCursor,
            ),
            "native replacement failed",
        )
    }

    private fun rows(
        state: AndroidTunnelArtifactLifecycleStateSqlRow,
        pins: List<AndroidTunnelArtifactLifecycleDescriptorPinSqlRow>,
    ): AndroidTunnelArtifactLifecycleSqlRows = AndroidTunnelArtifactLifecycleSqlRows(state, pins)

    private fun assertCorrupt(rows: AndroidTunnelArtifactLifecycleSqlRows) {
        assertThrows(AndroidTunnelArtifactLifecycleSqlRowsCorruptException::class.java) {
            AndroidTunnelArtifactLifecycleSqlRowCodec.decode(rows)
        }
    }

    private fun pin(
        hash: String,
        sizeBytes: Long,
        source: AndroidCoreStateVersion,
        smartRouting: Boolean,
    ): AndroidTunnelArtifactLifecycleDescriptorPinSqlRow =
        AndroidTunnelArtifactLifecycleDescriptorPinSqlRow(
            contentSha256 = hash,
            contentSizeBytes = sizeBytes,
            sourceLineage = source.lineage,
            sourceGeneration = source.generation,
            smartRouting = smartRouting,
        )

    private fun canonicalPins(
        pins: List<AndroidTunnelArtifactLifecycleDescriptorPinSqlRow>,
    ): List<AndroidTunnelArtifactLifecycleDescriptorPinSqlRow> = pins.sortedWith(compareBy(
        { it.contentSha256 },
        { it.contentSizeBytes },
        { it.sourceLineage },
        { it.sourceGeneration },
        { it.smartRouting },
    ))

    private fun owner(
        cursor: AndroidTunnelSessionCursor,
        artifact: AndroidTunnelArtifactDescriptor,
    ): AndroidTunnelArtifactOwner = AndroidTunnelArtifactOwner(cursor, artifact)

    private fun cursor(
        token: String,
        generation: Long,
        revision: Long,
        updatedUnixMs: Long,
    ): AndroidTunnelSessionCursor = AndroidTunnelSessionCursor(
        AndroidTunnelSessionRef(token, generation),
        revision,
        updatedUnixMs,
    )

    private companion object {
        const val CORE_LINEAGE = "s1:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
        const val TOKEN_A = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
        const val TOKEN_B = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
        const val TOKEN_D = "dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd"
        const val HASH_A = "1111111111111111111111111111111111111111111111111111111111111111"
        const val HASH_B = "2222222222222222222222222222222222222222222222222222222222222222"
        const val HASH_C = "3333333333333333333333333333333333333333333333333333333333333333"
        const val HASH_F = "ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff"
        val CORE_1 = AndroidCoreStateVersion(CORE_LINEAGE, 1)
        val CORE_2 = AndroidCoreStateVersion(CORE_LINEAGE, 2)
        val CORE_3 = AndroidCoreStateVersion(CORE_LINEAGE, 3)
        val ARTIFACT_A = AndroidTunnelArtifactDescriptor(
            AndroidTunnelArtifactContentIdentity(HASH_A, 128),
            AndroidTunnelArtifactProvenance(CORE_1, false),
        )
        val ARTIFACT_A_ALT_PROVENANCE = AndroidTunnelArtifactDescriptor(
            ARTIFACT_A.content,
            AndroidTunnelArtifactProvenance(CORE_2, true),
        )
        val ARTIFACT_B = AndroidTunnelArtifactDescriptor(
            AndroidTunnelArtifactContentIdentity(HASH_B, 256),
            AndroidTunnelArtifactProvenance(CORE_2, true),
        )
        val ARTIFACT_C = AndroidTunnelArtifactDescriptor(
            AndroidTunnelArtifactContentIdentity(HASH_C, 384),
            AndroidTunnelArtifactProvenance(CORE_3, false),
        )
    }
}
