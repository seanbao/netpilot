package app.netpilot.android

import java.nio.ByteBuffer
import java.security.MessageDigest
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidTunnelArtifactLifecycleSnapshotTest {
    @Test
    fun `every lifecycle phase has a lossless durable projection`() {
        val oldOwner = owner(cursor(TOKEN_A, 1, 3, 100), ARTIFACT_A)
        val stable = AndroidTunnelArtifactLifecycle.restoreStable(oldOwner)
        val prepared = AndroidTunnelArtifactLifecycle.prepareReload(stable, ARTIFACT_B)
        val applying = AndroidTunnelArtifactLifecycle.dispatchPrepared(
            prepared,
            cursor(TOKEN_A, 1, 4, 101),
        )
        val unknown = AndroidTunnelArtifactLifecycle.markUnknown(applying)
        val recovering = AndroidTunnelArtifactLifecycle.restoreForRuntimeLoss(
            unknown,
            checkNotNull(unknown.desired),
            oldOwner,
        )
        val failed = AndroidTunnelArtifactLifecycle.markFailed(unknown, "unknown apply failed")
        val stopping = AndroidTunnelArtifactLifecycle.beginStop(
            failed,
            cursor(TOKEN_B, 2, 1, 102),
        )
        val states = listOf(
            AndroidTunnelArtifactLifecycle.empty(),
            AndroidTunnelArtifactLifecycle.restoreStopped(cursor(TOKEN_A, 1, 1, 100)),
            stable,
            prepared,
            applying,
            unknown,
            recovering,
            failed,
            stopping,
        )

        states.forEach { state ->
            assertEquals(
                state,
                AndroidTunnelArtifactLifecycleSnapshotCodec.decode(
                    AndroidTunnelArtifactLifecycleSnapshotCodec.encode(state),
                ),
            )
        }
        assertEquals(AndroidTunnelArtifactLifecyclePhase.entries.size, states.size)
    }

    @Test
    fun `failed replacement round trips every live owner role and exact fence`() {
        val oldOwner = owner(cursor(TOKEN_A, 4, 7, 100), ARTIFACT_A)
        val desiredOwner = owner(cursor(TOKEN_B, 5, 1, 101), ARTIFACT_B)
        val failed = AndroidTunnelArtifactLifecycle.markFailed(
            AndroidTunnelArtifactLifecycle.dispatchPrepared(
                AndroidTunnelArtifactLifecycle.prepareStart(
                    AndroidTunnelArtifactLifecycle.restoreStable(oldOwner),
                    ARTIFACT_B,
                ),
                desiredOwner.sessionCursor,
            ),
            "native replacement failed",
        ).copy(retainedArtifacts = setOf(ARTIFACT_C, ARTIFACT_A_ALT_PROVENANCE))

        val snapshot = AndroidTunnelArtifactLifecycleSnapshotCodec.snapshot(failed)
        val encoded = AndroidTunnelArtifactLifecycleSnapshotCodec.encodeSnapshot(snapshot)
        val decodedSnapshot = AndroidTunnelArtifactLifecycleSnapshotCodec.decodeSnapshot(encoded)
        val decodedState = AndroidTunnelArtifactLifecycleSnapshotCodec.decode(encoded)

        assertEquals(snapshot, decodedSnapshot)
        assertEquals(failed, decodedState)
        assertEquals("failed", snapshot.phase)
        assertEquals("start", snapshot.operation)
        assertEquals(snapshot.desired, snapshot.ownerFence.desired)
        assertEquals(snapshot.applied, snapshot.ownerFence.applied)
        assertEquals(snapshot.rollback, snapshot.ownerFence.rollback)
        assertEquals(snapshot.cleanupOwners, snapshot.ownerFence.cleanupOwners)
        assertEquals(failed.epoch, snapshot.ownerFence.epoch)
        assertNotNull(snapshot.desired)
        assertNotNull(snapshot.applied)
        assertNotNull(snapshot.rollback)
        assertEquals(1, snapshot.cleanupOwners.size)
        assertEquals(2, snapshot.retainedDescriptors.size)
    }

    @Test
    fun `prepared reload round trips prepared ownership and applied baseline`() {
        val oldOwner = owner(cursor(TOKEN_A, 1, 8, 100), ARTIFACT_A)
        val prepared = AndroidTunnelArtifactLifecycle.prepareReload(
            AndroidTunnelArtifactLifecycle.restoreStable(oldOwner),
            ARTIFACT_B,
        )

        val snapshot = AndroidTunnelArtifactLifecycleSnapshotCodec.snapshot(prepared)
        val restored = AndroidTunnelArtifactLifecycleSnapshotCodec.restore(snapshot)

        assertEquals(prepared, restored)
        assertEquals("prepared", snapshot.phase)
        assertEquals("reload", snapshot.prepared?.operation)
        assertEquals(snapshot.durableCursor, snapshot.prepared?.expectedCursor)
        assertEquals(ARTIFACT_B.sha256, snapshot.prepared?.descriptor?.content?.sha256)
        assertNull(snapshot.desired)
        assertNotNull(snapshot.applied)
        assertNull(snapshot.rollback)
    }

    @Test
    fun `stopping snapshot preserves all cleanup owners and retained failure evidence`() {
        val oldOwner = owner(cursor(TOKEN_A, 1, 1, 100), ARTIFACT_A)
        val desiredOwner = owner(cursor(TOKEN_B, 2, 1, 101), ARTIFACT_B)
        val failed = AndroidTunnelArtifactLifecycle.markFailed(
            AndroidTunnelArtifactLifecycle.dispatchPrepared(
                AndroidTunnelArtifactLifecycle.prepareStart(
                    AndroidTunnelArtifactLifecycle.restoreStable(oldOwner),
                    ARTIFACT_B,
                ),
                desiredOwner.sessionCursor,
            ),
            "native outcome unavailable",
        )
        val stopping = AndroidTunnelArtifactLifecycle.beginStop(
            failed,
            cursor(TOKEN_C, 3, 1, 102),
        )

        val bytes = AndroidTunnelArtifactLifecycleSnapshotCodec.encode(stopping)
        val snapshot = AndroidTunnelArtifactLifecycleSnapshotCodec.decodeSnapshot(bytes)

        assertEquals(stopping, AndroidTunnelArtifactLifecycleSnapshotCodec.decode(bytes))
        assertEquals("stopping", snapshot.phase)
        assertEquals("stop", snapshot.operation)
        assertEquals(2, snapshot.cleanupOwners.size)
        assertEquals(snapshot.cleanupOwners, snapshot.ownerFence.cleanupOwners)
        assertEquals(2, snapshot.retainedDescriptors.size)
    }

    @Test
    fun `equal content with distinct provenance survives as two descriptors`() {
        val stopped = AndroidTunnelArtifactLifecycle.restoreStopped(
            cursor(TOKEN_A, 1, 1, 100),
            retainedArtifacts = setOf(ARTIFACT_A, ARTIFACT_A_ALT_PROVENANCE),
        )

        val decoded = AndroidTunnelArtifactLifecycleSnapshotCodec.decode(
            AndroidTunnelArtifactLifecycleSnapshotCodec.encode(stopped),
        )
        val descriptors = AndroidTunnelArtifactLifecycleSnapshotCodec.snapshot(decoded)
            .retainedDescriptors

        assertEquals(stopped, decoded)
        assertEquals(2, descriptors.size)
        assertEquals(setOf(HASH_A), descriptors.mapTo(mutableSetOf()) { it.content.sha256 })
        assertEquals(setOf(CORE_1, CORE_2), descriptors.mapTo(mutableSetOf()) {
            AndroidCoreStateVersion(
                it.provenance.sourceStateVersion.lineage,
                it.provenance.sourceStateVersion.generation,
            )
        })
    }

    @Test
    fun `encoding is deterministic across set insertion order`() {
        val oldOwner = owner(cursor(TOKEN_A, 1, 1, 100), ARTIFACT_A)
        val desiredOwner = owner(cursor(TOKEN_B, 2, 1, 101), ARTIFACT_B)
        val extraOwner = owner(cursor(TOKEN_D, 9, 4, 99), ARTIFACT_C)
        val base = AndroidTunnelArtifactLifecycle.markFailed(
            AndroidTunnelArtifactLifecycle.dispatchPrepared(
                AndroidTunnelArtifactLifecycle.prepareStart(
                    AndroidTunnelArtifactLifecycle.restoreStable(oldOwner),
                    ARTIFACT_B,
                ),
                desiredOwner.sessionCursor,
            ),
            "failed",
        )
        val first = base.copy(
            cleanupOwners = linkedSetOf(extraOwner, oldOwner),
            retainedArtifacts = linkedSetOf(ARTIFACT_C, ARTIFACT_A_ALT_PROVENANCE),
        )
        val second = base.copy(
            cleanupOwners = linkedSetOf(oldOwner, extraOwner),
            retainedArtifacts = linkedSetOf(ARTIFACT_A_ALT_PROVENANCE, ARTIFACT_C),
        )

        val firstBytes = AndroidTunnelArtifactLifecycleSnapshotCodec.encode(first)
        val secondBytes = AndroidTunnelArtifactLifecycleSnapshotCodec.encode(second)

        assertEquals(first, second)
        assertArrayEquals(firstBytes, secondBytes)
        assertEquals(
            AndroidTunnelArtifactLifecycleSnapshotCodec.snapshot(first).cleanupOwners,
            AndroidTunnelArtifactLifecycleSnapshotCodec.snapshot(second).cleanupOwners,
        )
    }

    @Test
    fun `snapshot rejects stale fence duplicate and noncanonical ordered roles`() {
        val stopping = stoppingState()
        val snapshot = AndroidTunnelArtifactLifecycleSnapshotCodec.snapshot(stopping)

        assertThrows(IllegalArgumentException::class.java) {
            snapshot.copy(ownerFence = snapshot.ownerFence.copy(epoch = snapshot.epoch + 1))
        }
        assertThrows(IllegalArgumentException::class.java) {
            snapshot.copy(
                ownerFence = snapshot.ownerFence.copy(desired = snapshot.cleanupOwners.first()),
            )
        }
        assertThrows(IllegalArgumentException::class.java) {
            snapshot.copy(cleanupOwners = snapshot.cleanupOwners.reversed())
        }
        assertThrows(IllegalArgumentException::class.java) {
            snapshot.copy(
                retainedDescriptors = snapshot.retainedDescriptors + snapshot.retainedDescriptors.first(),
            )
        }
    }

    @Test
    fun `DTO bounds reject invalid content provenance cursor and collection overflow`() {
        assertThrows(IllegalArgumentException::class.java) {
            AndroidTunnelArtifactSnapshotContent("A".repeat(64), 1)
        }
        assertThrows(IllegalArgumentException::class.java) {
            AndroidTunnelArtifactSnapshotStateVersion(CORE_LINEAGE, 0)
        }
        assertThrows(IllegalArgumentException::class.java) {
            AndroidTunnelArtifactSnapshotCursor(TOKEN_A, 1, 0, 100)
        }
        assertThrows(IllegalArgumentException::class.java) {
            AndroidTunnelArtifactSnapshotCursor("0".repeat(64), 1, 1, 100)
        }

        val snapshot = AndroidTunnelArtifactLifecycleSnapshotCodec.snapshot(
            AndroidTunnelArtifactLifecycle.restoreStopped(cursor(TOKEN_A, 1, 1, 100)),
        )
        val tooMany = (1..AndroidTunnelArtifactLifecycleSnapshotCodec.MAX_RETAINED_DESCRIPTORS + 1)
            .map { index ->
                descriptorSnapshot(
                    hash = "%064x".format(index),
                    sizeBytes = index.toLong(),
                    generation = index.toLong(),
                )
            }
        assertThrows(IllegalArgumentException::class.java) {
            snapshot.copy(retainedDescriptors = tooMany)
        }

        val retained = AndroidTunnelArtifactLifecycleSnapshotCodec.snapshot(
            AndroidTunnelArtifactLifecycle.restoreStopped(
                cursor(TOKEN_A, 1, 1, 100),
                retainedArtifacts = setOf(ARTIFACT_A),
            ),
        )
        val conflictingSize = descriptorSnapshot(HASH_A, 129, 2)
        assertThrows(IllegalArgumentException::class.java) {
            retained.copy(
                retainedDescriptors = retained.retainedDescriptors + conflictingSize,
            )
        }
    }

    @Test
    fun `maximum long values round trip without truncation and transition still fails overflow`() {
        val maxDescriptor = descriptor(HASH_C, 512, Long.MAX_VALUE, smartRouting = true)
        val stopped = AndroidTunnelArtifactLifecycle.restoreStopped(
            cursor(TOKEN_A, Long.MAX_VALUE, Long.MAX_VALUE, Long.MAX_VALUE),
            retainedArtifacts = setOf(maxDescriptor),
            epoch = Long.MAX_VALUE,
        )

        val decoded = AndroidTunnelArtifactLifecycleSnapshotCodec.decode(
            AndroidTunnelArtifactLifecycleSnapshotCodec.encode(stopped),
        )

        assertEquals(stopped, decoded)
        assertEquals(Long.MAX_VALUE, decoded.epoch)
        assertEquals(Long.MAX_VALUE, decoded.durableCursor?.ref?.generation)
        assertEquals(Long.MAX_VALUE, decoded.durableCursor?.revision)
        assertEquals(Long.MAX_VALUE, decoded.retainedArtifacts.single().sourceStateVersion.generation)
        assertThrows(IllegalStateException::class.java) {
            AndroidTunnelArtifactLifecycle.prepareStart(decoded, ARTIFACT_B)
        }
    }

    @Test
    fun `checksum truncation trailing bytes and semantic corruption fail closed`() {
        val bytes = AndroidTunnelArtifactLifecycleSnapshotCodec.encode(stoppingState())
        val flipped = bytes.copyOf().also { it[24] = (it[24].toInt() xor 1).toByte() }

        assertCorrupt(flipped)
        assertCorrupt(bytes.copyOf(bytes.size - 1))
        assertCorrupt(bytes + 0)
        assertCorrupt(rewritePayload(bytes) { ByteBuffer.wrap(it).putInt(8, Int.MAX_VALUE) })
        assertCorrupt(rewritePayload(bytes) { ByteBuffer.wrap(it).putLong(12, 0) })
        assertCorrupt(rewritePayload(bytes) { body ->
            val phaseLength = ByteBuffer.wrap(body).getInt(20)
            check(phaseLength > 0)
            body[24] = 0xff.toByte()
        })
        assertCorrupt(rewritePayload(bytes) { body ->
            val phaseLength = ByteBuffer.wrap(body).getInt(20)
            body[24 + phaseLength] = 2
        })
    }

    @Test
    fun `failure reason and exact owner provenance cannot be rewritten in DTO`() {
        val failed = failedReloadState()
        val snapshot = AndroidTunnelArtifactLifecycleSnapshotCodec.snapshot(failed)

        assertThrows(IllegalArgumentException::class.java) {
            snapshot.copy(failureReason = " changed")
        }
        val desired = requireNotNull(snapshot.desired)
        val rewritten = desired.copy(
            descriptor = desired.descriptor.copy(
                provenance = desired.descriptor.provenance.copy(
                    sourceStateVersion = AndroidTunnelArtifactSnapshotStateVersion(CORE_LINEAGE, 3),
                ),
            ),
        )
        assertThrows(IllegalArgumentException::class.java) {
            snapshot.copy(desired = rewritten)
        }
    }

    private fun stoppingState(): AndroidTunnelArtifactLifecycleState {
        val oldOwner = owner(cursor(TOKEN_A, 1, 1, 100), ARTIFACT_A)
        val desiredOwner = owner(cursor(TOKEN_B, 2, 1, 101), ARTIFACT_B)
        val failed = AndroidTunnelArtifactLifecycle.markFailed(
            AndroidTunnelArtifactLifecycle.dispatchPrepared(
                AndroidTunnelArtifactLifecycle.prepareStart(
                    AndroidTunnelArtifactLifecycle.restoreStable(oldOwner),
                    ARTIFACT_B,
                ),
                desiredOwner.sessionCursor,
            ),
            "failed",
        )
        return AndroidTunnelArtifactLifecycle.beginStop(failed, cursor(TOKEN_C, 3, 1, 102))
    }

    private fun failedReloadState(): AndroidTunnelArtifactLifecycleState {
        val oldOwner = owner(cursor(TOKEN_A, 1, 3, 100), ARTIFACT_A)
        return AndroidTunnelArtifactLifecycle.markFailed(
            AndroidTunnelArtifactLifecycle.dispatchPrepared(
                AndroidTunnelArtifactLifecycle.prepareReload(
                    AndroidTunnelArtifactLifecycle.restoreStable(oldOwner),
                    ARTIFACT_B,
                ),
                cursor(TOKEN_A, 1, 4, 101),
            ),
            "reload failed",
        )
    }

    private fun assertCorrupt(bytes: ByteArray) {
        assertThrows(AndroidTunnelArtifactLifecycleSnapshotCorruptException::class.java) {
            AndroidTunnelArtifactLifecycleSnapshotCodec.decodeSnapshot(bytes)
        }
    }

    private fun rewritePayload(bytes: ByteArray, rewrite: (ByteArray) -> Unit): ByteArray {
        val body = bytes.copyOfRange(0, bytes.size - 32)
        rewrite(body)
        return body + MessageDigest.getInstance("SHA-256").digest(body)
    }

    private fun descriptorSnapshot(
        hash: String,
        sizeBytes: Long,
        generation: Long,
    ): AndroidTunnelArtifactSnapshotDescriptor = AndroidTunnelArtifactSnapshotDescriptor(
        content = AndroidTunnelArtifactSnapshotContent(hash, sizeBytes),
        provenance = AndroidTunnelArtifactSnapshotProvenance(
            AndroidTunnelArtifactSnapshotStateVersion(CORE_LINEAGE, generation),
            smartRouting = generation % 2L == 0L,
        ),
    )

    private fun descriptor(
        hash: String,
        sizeBytes: Long,
        generation: Long,
        smartRouting: Boolean,
    ): AndroidTunnelArtifactDescriptor = AndroidTunnelArtifactDescriptor(
        AndroidTunnelArtifactContentIdentity(hash, sizeBytes),
        AndroidTunnelArtifactProvenance(
            AndroidCoreStateVersion(CORE_LINEAGE, generation),
            smartRouting,
        ),
    )

    private fun owner(
        cursor: AndroidTunnelSessionCursor,
        descriptor: AndroidTunnelArtifactDescriptor,
    ): AndroidTunnelArtifactOwner = AndroidTunnelArtifactOwner(cursor, descriptor)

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
        const val TOKEN_C = "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
        const val TOKEN_D = "dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd"
        const val HASH_A = "1111111111111111111111111111111111111111111111111111111111111111"
        const val HASH_B = "2222222222222222222222222222222222222222222222222222222222222222"
        const val HASH_C = "3333333333333333333333333333333333333333333333333333333333333333"
        val CORE_1 = AndroidCoreStateVersion(CORE_LINEAGE, 1)
        val CORE_2 = AndroidCoreStateVersion(CORE_LINEAGE, 2)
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
            AndroidTunnelArtifactProvenance(AndroidCoreStateVersion(CORE_LINEAGE, 3), false),
        )
    }
}
