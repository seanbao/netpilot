package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidTunnelArtifactLifecycleTest {
    @Test
    fun `Stop cancels an unclaimed runtime recovery without inventing native cleanup owners`() {
        val historical = owner(cursor(TOKEN_A, 4, 7, 100), ARTIFACT_A)
        val desired = owner(cursor(TOKEN_B, 5, 1, 101), ARTIFACT_A)
        val recovering = AndroidTunnelArtifactLifecycle.beginStableRuntimeRecovery(
            AndroidTunnelArtifactLifecycle.restoreStable(historical),
            desired,
        )

        val stopped = AndroidTunnelArtifactLifecycle.beginStop(
            recovering,
            cursor(HASH_C, 6, 1, 102),
        )

        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stopped, stopped.phase)
        assertEquals(cursor(HASH_C, 6, 1, 102), stopped.durableCursor)
        assertTrue(stopped.cleanupOwners.isEmpty())
        assertTrue(stopped.retainedArtifacts.isEmpty())
        assertNull(stopped.desired)
        assertNull(stopped.applied)
        assertNull(stopped.rollback)
    }

    @Test
    fun `stable idle runtime recovery retains historical owner until claim then cold starts same artifact`() {
        val oldOwner = owner(cursor(TOKEN_A, 4, 7, 100), ARTIFACT_A)
        val desiredOwner = owner(cursor(TOKEN_B, 5, 1, 101), ARTIFACT_A)

        val recovering = AndroidTunnelArtifactLifecycle.beginStableRuntimeRecovery(
            AndroidTunnelArtifactLifecycle.restoreStable(oldOwner),
            desiredOwner,
        )

        assertEquals(AndroidTunnelArtifactLifecyclePhase.Recovering, recovering.phase)
        assertEquals(AndroidTunnelArtifactLifecycleOperation.Start, recovering.operation)
        assertEquals(oldOwner.sessionCursor, recovering.transitionBaseCursor)
        assertEquals(desiredOwner, recovering.desired)
        assertEquals(oldOwner, recovering.applied)
        assertEquals(oldOwner, recovering.rollback)
        assertTrue(recovering.cleanupOwners.isEmpty())
        assertEquals(setOf(HASH_A), AndroidTunnelArtifactLifecycle.referencedHashes(recovering))

        val claimed = AndroidTunnelArtifactLifecycle.dispatchRuntimeRecovery(
            recovering,
            desiredOwner,
        )
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Applying, claimed.phase)
        assertEquals(desiredOwner, claimed.desired)
        assertNull(claimed.applied)
        assertNull(claimed.rollback)
        assertTrue(claimed.cleanupOwners.isEmpty())

        assertThrows(IllegalStateException::class.java) {
            AndroidTunnelArtifactLifecycle.beginStableRuntimeRecovery(
                AndroidTunnelArtifactLifecycle.restoreStable(oldOwner),
                owner(desiredOwner.sessionCursor, ARTIFACT_B),
            )
        }
    }

    @Test
    fun `stable Core snapshot recovery cold starts newer same-lineage content without cleanup`() {
        val oldOwner = owner(cursor(TOKEN_A, 4, 7, 100), ARTIFACT_A)
        val replacementCursor = cursor(TOKEN_B, 5, 1, 101)
        val sameContent = descriptor(HASH_A, 128, CORE_2, smartRouting = false)
        val differentContent = descriptor(HASH_B, 256, CORE_2, smartRouting = false)

        listOf(sameContent, differentContent).forEach { descriptor ->
            val desiredOwner = owner(replacementCursor, descriptor)
            val recovering = AndroidTunnelArtifactLifecycle.beginStableSnapshotRecovery(
                AndroidTunnelArtifactLifecycle.restoreStable(oldOwner),
                desiredOwner,
            )

            assertEquals(AndroidTunnelArtifactLifecyclePhase.Recovering, recovering.phase)
            assertEquals(AndroidTunnelArtifactLifecycleOperation.Start, recovering.operation)
            assertEquals(oldOwner.sessionCursor, recovering.transitionBaseCursor)
            assertEquals(desiredOwner, recovering.desired)
            assertEquals(oldOwner, recovering.applied)
            assertEquals(oldOwner, recovering.rollback)
            assertTrue(recovering.cleanupOwners.isEmpty())

            val claimed = AndroidTunnelArtifactLifecycle.dispatchRuntimeRecovery(
                recovering,
                desiredOwner,
            )
            assertEquals(AndroidTunnelArtifactLifecyclePhase.Applying, claimed.phase)
            assertNull(claimed.applied)
            assertNull(claimed.rollback)
            assertTrue(claimed.cleanupOwners.isEmpty())
        }
    }

    @Test
    fun `stable Core snapshot recovery rejects stale lineage preference and cursor evidence`() {
        val oldOwner = owner(cursor(TOKEN_A, 4, 7, 100), ARTIFACT_A)
        val stable = AndroidTunnelArtifactLifecycle.restoreStable(oldOwner)
        val replacementCursor = cursor(TOKEN_B, 5, 1, 101)

        listOf(
            descriptor(HASH_A, 128, CORE_1, smartRouting = false),
            descriptor(
                HASH_A,
                128,
                AndroidCoreStateVersion("s1:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", 2),
                smartRouting = false,
            ),
            descriptor(HASH_A, 128, CORE_2, smartRouting = true),
        ).forEach { invalid ->
            assertThrows(IllegalStateException::class.java) {
                AndroidTunnelArtifactLifecycle.beginStableSnapshotRecovery(
                    stable,
                    owner(replacementCursor, invalid),
                )
            }
        }
        assertThrows(IllegalStateException::class.java) {
            AndroidTunnelArtifactLifecycle.beginStableSnapshotRecovery(
                stable,
                owner(
                    replacementCursor.copy(ref = oldOwner.sessionCursor.ref),
                    descriptor(HASH_A, 128, CORE_2, smartRouting = false),
                ),
            )
        }
    }

    @Test
    fun `reload retains desired and old applied until exact proof promotes desired`() {
        val oldOwner = owner(cursor(TOKEN_A, 1, 1, 100), ARTIFACT_A)
        val desiredCursor = cursor(TOKEN_A, 1, 2, 101)
        val desiredOwner = owner(desiredCursor, ARTIFACT_B)
        val applying = AndroidTunnelArtifactLifecycle.dispatchPrepared(
            AndroidTunnelArtifactLifecycle.prepareReload(
                AndroidTunnelArtifactLifecycle.restoreStable(oldOwner),
                ARTIFACT_B,
            ),
            desiredCursor,
        )

        assertEquals(AndroidTunnelArtifactLifecyclePhase.Applying, applying.phase)
        assertEquals(desiredOwner, applying.desired)
        assertEquals(oldOwner, applying.applied)
        assertEquals(oldOwner, applying.rollback)
        assertEquals(setOf(HASH_A, HASH_B), AndroidTunnelArtifactLifecycle.referencedHashes(applying))
        assertTrue(applying.cleanupOwners.isEmpty())

        val beforeProof = AndroidTunnelArtifactLifecycle.planGc(
            applying,
            setOf(HASH_A, HASH_B, HASH_C),
        )
        assertTrue(beforeProof.executable)
        assertEquals(setOf(HASH_A, HASH_B), beforeProof.keepHashes)
        assertEquals(setOf(HASH_C), beforeProof.deleteHashes)

        val stable = AndroidTunnelArtifactLifecycle.proveDesired(
            applying,
            applyProof(desiredOwner, 102),
        )

        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stable, stable.phase)
        assertEquals(desiredOwner, stable.applied)
        assertNull(stable.desired)
        assertNull(stable.rollback)
        assertEquals(setOf(HASH_B), AndroidTunnelArtifactLifecycle.referencedHashes(stable))
        assertEquals(
            setOf(HASH_A, HASH_C),
            AndroidTunnelArtifactLifecycle.planGc(stable, setOf(HASH_A, HASH_B, HASH_C)).deleteHashes,
        )
    }

    @Test
    fun `start replacement keeps old owner cleanup-owned after new proof`() {
        val oldOwner = owner(cursor(TOKEN_A, 4, 7, 100), ARTIFACT_A)
        val desiredOwner = owner(cursor(TOKEN_B, 5, 1, 101), ARTIFACT_B)
        val applying = AndroidTunnelArtifactLifecycle.dispatchPrepared(
            AndroidTunnelArtifactLifecycle.prepareStart(
                AndroidTunnelArtifactLifecycle.restoreStable(oldOwner),
                ARTIFACT_B,
            ),
            desiredOwner.sessionCursor,
        )

        assertEquals(setOf(oldOwner), applying.cleanupOwners)
        assertEquals(oldOwner, applying.applied)
        assertEquals(desiredOwner, applying.desired)

        val promoted = AndroidTunnelArtifactLifecycle.proveDesired(
            applying,
            applyProof(desiredOwner, 102),
        )
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stable, promoted.phase)
        assertEquals(desiredOwner, promoted.applied)
        assertEquals(setOf(oldOwner), promoted.cleanupOwners)
        assertEquals(setOf(HASH_A, HASH_B), AndroidTunnelArtifactLifecycle.referencedHashes(promoted))
        assertTrue(
            AndroidTunnelArtifactLifecycle.planGc(promoted, setOf(HASH_A, HASH_B))
                .deleteHashes.isEmpty(),
        )

        val cleaned = AndroidTunnelArtifactLifecycle.proveCleanup(
            promoted,
            cleanupProof(oldOwner, 103),
        )
        assertTrue(cleaned.cleanupOwners.isEmpty())
        assertEquals(setOf(HASH_B), AndroidTunnelArtifactLifecycle.referencedHashes(cleaned))
        assertEquals(
            setOf(HASH_A),
            AndroidTunnelArtifactLifecycle.planGc(cleaned, setOf(HASH_A, HASH_B)).deleteHashes,
        )
    }

    @Test
    fun `undispatched replacement Start restores the exact old owner Prepared baseline`() {
        val oldOwner = owner(cursor(TOKEN_A, 4, 7, 100), ARTIFACT_A)
        val desiredOwner = owner(cursor(TOKEN_B, 5, 1, 101), ARTIFACT_B)
        val applying = AndroidTunnelArtifactLifecycle.dispatchPrepared(
            AndroidTunnelArtifactLifecycle.prepareStart(
                AndroidTunnelArtifactLifecycle.restoreStable(oldOwner),
                ARTIFACT_B,
            ),
            desiredOwner.sessionCursor,
        )

        val restored = AndroidTunnelArtifactLifecycle.restorePreparedAfterNotDispatched(
            applying,
            desiredOwner,
            oldOwner,
        )

        assertEquals(AndroidTunnelArtifactLifecyclePhase.Prepared, restored.phase)
        assertEquals(AndroidTunnelArtifactLifecycleOperation.Start, restored.operation)
        assertEquals(oldOwner.sessionCursor, restored.durableCursor)
        assertEquals(oldOwner, restored.applied)
        assertEquals(oldOwner.sessionCursor, restored.prepared?.expectedCursor)
        assertEquals(ARTIFACT_B, restored.prepared?.artifact)
        assertNull(restored.desired)
        assertNull(restored.rollback)
        assertTrue(restored.cleanupOwners.isEmpty())
        assertEquals(setOf(HASH_A, HASH_B), AndroidTunnelArtifactLifecycle.referencedHashes(restored))

        val retried = AndroidTunnelArtifactLifecycle.dispatchPrepared(
            restored,
            desiredOwner.sessionCursor,
        )
        assertEquals(desiredOwner, retried.desired)
        assertEquals(oldOwner, retried.applied)
        assertEquals(oldOwner, retried.rollback)
        assertEquals(setOf(oldOwner), retried.cleanupOwners)
    }

    @Test
    fun `runtime loss preserves replacement history until a cold Start claim drops process owners`() {
        val oldOwner = owner(cursor(TOKEN_A, 4, 7, 100), ARTIFACT_A)
        val desiredOwner = owner(cursor(TOKEN_B, 5, 1, 101), ARTIFACT_B)
        val unknown = AndroidTunnelArtifactLifecycle.markUnknown(
            AndroidTunnelArtifactLifecycle.dispatchPrepared(
                AndroidTunnelArtifactLifecycle.prepareStart(
                    AndroidTunnelArtifactLifecycle.restoreStable(oldOwner),
                    ARTIFACT_B,
                ),
                desiredOwner.sessionCursor,
            ),
        )

        val recovering = AndroidTunnelArtifactLifecycle.restoreForRuntimeLoss(
            unknown,
            desiredOwner,
            oldOwner,
        )

        assertEquals(AndroidTunnelArtifactLifecyclePhase.Recovering, recovering.phase)
        assertEquals(oldOwner.sessionCursor, recovering.transitionBaseCursor)
        assertEquals(oldOwner, recovering.applied)
        assertEquals(oldOwner, recovering.rollback)
        assertTrue(recovering.cleanupOwners.isEmpty())
        assertEquals(setOf(HASH_A, HASH_B), AndroidTunnelArtifactLifecycle.referencedHashes(recovering))

        val coldApplying = AndroidTunnelArtifactLifecycle.dispatchRuntimeRecovery(
            recovering,
            desiredOwner,
        )
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Applying, coldApplying.phase)
        assertNull(coldApplying.applied)
        assertNull(coldApplying.rollback)
        assertTrue(coldApplying.cleanupOwners.isEmpty())
        assertEquals(setOf(HASH_B), AndroidTunnelArtifactLifecycle.referencedHashes(coldApplying))

        val promoted = AndroidTunnelArtifactLifecycle.proveDesired(
            coldApplying,
            applyProof(desiredOwner, 102),
        )
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stable, promoted.phase)
        assertEquals(desiredOwner, promoted.applied)
    }

    @Test
    fun `runtime loss keeps Reload rollback metadata but never recreates a cleanup owner`() {
        val oldOwner = owner(cursor(TOKEN_A, 1, 4, 100), ARTIFACT_A)
        val desiredOwner = owner(cursor(TOKEN_A, 1, 5, 101), ARTIFACT_B)
        val unknown = AndroidTunnelArtifactLifecycle.markUnknown(
            AndroidTunnelArtifactLifecycle.dispatchPrepared(
                AndroidTunnelArtifactLifecycle.prepareReload(
                    AndroidTunnelArtifactLifecycle.restoreStable(oldOwner),
                    ARTIFACT_B,
                ),
                desiredOwner.sessionCursor,
            ),
        )

        val recovering = AndroidTunnelArtifactLifecycle.restoreForRuntimeLoss(
            unknown,
            desiredOwner,
            oldOwner,
        )
        val coldApplying = AndroidTunnelArtifactLifecycle.dispatchRuntimeRecovery(
            recovering,
            desiredOwner,
        )

        assertEquals(AndroidTunnelArtifactLifecyclePhase.Applying, coldApplying.phase)
        assertEquals(oldOwner, coldApplying.applied)
        assertEquals(oldOwner, coldApplying.rollback)
        assertTrue(coldApplying.cleanupOwners.isEmpty())
        assertThrows(IllegalStateException::class.java) {
            AndroidTunnelArtifactLifecycle.restoreForRuntimeLoss(
                unknown,
                desiredOwner,
                null,
            )
        }
    }

    @Test
    fun `same content hash remains referenced until every session owner is released`() {
        val oldOwner = owner(cursor(TOKEN_A, 1, 1, 100), ARTIFACT_A)
        val newOwner = owner(cursor(TOKEN_B, 2, 1, 101), ARTIFACT_A)
        val promoted = AndroidTunnelArtifactLifecycle.proveDesired(
            AndroidTunnelArtifactLifecycle.dispatchPrepared(
                AndroidTunnelArtifactLifecycle.prepareStart(
                    AndroidTunnelArtifactLifecycle.restoreStable(oldOwner),
                    ARTIFACT_A,
                ),
                newOwner.sessionCursor,
            ),
            applyProof(newOwner, 102),
        )

        assertEquals(setOf(HASH_A), AndroidTunnelArtifactLifecycle.referencedHashes(promoted))
        assertEquals(setOf(oldOwner), promoted.cleanupOwners)
        val cleaned = AndroidTunnelArtifactLifecycle.proveCleanup(
            promoted,
            cleanupProof(oldOwner, 103),
        )
        assertEquals(setOf(HASH_A), AndroidTunnelArtifactLifecycle.referencedHashes(cleaned))
        assertTrue(AndroidTunnelArtifactLifecycle.planGc(cleaned, setOf(HASH_A)).deleteHashes.isEmpty())
    }

    @Test
    fun `failed unknown flow retains rollback and desired evidence through stop`() {
        val oldOwner = owner(cursor(TOKEN_A, 1, 4, 100), ARTIFACT_A)
        val desiredOwner = owner(cursor(TOKEN_A, 1, 5, 101), ARTIFACT_B)
        val applying = AndroidTunnelArtifactLifecycle.dispatchPrepared(
            AndroidTunnelArtifactLifecycle.prepareReload(
                AndroidTunnelArtifactLifecycle.restoreStable(oldOwner),
                ARTIFACT_B,
            ),
            desiredOwner.sessionCursor,
        )
        val unknown = AndroidTunnelArtifactLifecycle.markUnknown(applying)
        val failed = AndroidTunnelArtifactLifecycle.markFailed(unknown, "native outcome unavailable")
        val rolledBack = AndroidTunnelArtifactLifecycle.proveRollback(
            failed,
            applyProof(oldOwner, 102),
        )

        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stable, rolledBack.phase)
        assertEquals(oldOwner, rolledBack.applied)
        assertEquals(setOf(ARTIFACT_B), rolledBack.retainedArtifacts)
        assertEquals(setOf(HASH_A, HASH_B), AndroidTunnelArtifactLifecycle.referencedHashes(rolledBack))
        assertThrows(IllegalStateException::class.java) {
            AndroidTunnelArtifactLifecycle.proveDesired(rolledBack, applyProof(desiredOwner, 103))
        }

        val stopping = AndroidTunnelArtifactLifecycle.beginStop(
            rolledBack,
            cursor(TOKEN_B, 2, 1, 104),
        )
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stopping, stopping.phase)
        assertEquals(setOf(oldOwner), stopping.cleanupOwners)
        assertEquals(setOf(ARTIFACT_B), stopping.retainedArtifacts)
        val stopped = AndroidTunnelArtifactLifecycle.proveCleanup(
            stopping,
            cleanupProof(oldOwner, 105),
        )
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stopped, stopped.phase)
        assertEquals(setOf(HASH_B), AndroidTunnelArtifactLifecycle.referencedHashes(stopped))
        assertEquals(
            setOf(HASH_A),
            AndroidTunnelArtifactLifecycle.planGc(stopped, setOf(HASH_A, HASH_B)).deleteHashes,
        )

        val releasable = AndroidTunnelArtifactLifecycle.releaseRetained(
            stopped,
            setOf(HASH_B),
        )
        assertTrue(AndroidTunnelArtifactLifecycle.referencedHashes(releasable).isEmpty())
        assertEquals(
            setOf(HASH_A, HASH_B),
            AndroidTunnelArtifactLifecycle.planGc(releasable, setOf(HASH_A, HASH_B)).deleteHashes,
        )
    }

    @Test
    fun `stop reaches stopped only after exact cleanup proof`() {
        val owner = owner(cursor(TOKEN_A, 7, 3, 100), ARTIFACT_A)
        val stopping = AndroidTunnelArtifactLifecycle.beginStop(
            AndroidTunnelArtifactLifecycle.restoreStable(owner),
            cursor(TOKEN_B, 8, 1, 101),
        )
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stopping, stopping.phase)

        val wrongOwner = owner(cursor(TOKEN_A, 7, 2, 99), ARTIFACT_A)
        assertThrows(IllegalStateException::class.java) {
            AndroidTunnelArtifactLifecycle.proveCleanup(stopping, cleanupProof(wrongOwner, 102))
        }
        assertEquals(setOf(owner), stopping.cleanupOwners)

        val stopped = AndroidTunnelArtifactLifecycle.proveCleanup(
            stopping,
            cleanupProof(owner, 102),
        )
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stopped, stopped.phase)
        assertTrue(stopped.cleanupOwners.isEmpty())
        assertTrue(AndroidTunnelArtifactLifecycle.referencedHashes(stopped).isEmpty())
        assertEquals(
            setOf(HASH_A),
            AndroidTunnelArtifactLifecycle.planGc(stopped, setOf(HASH_A)).deleteHashes,
        )
    }

    @Test
    fun `proof and content identity are exact rather than hash or StateVersion ranges`() {
        assertThrows(IllegalArgumentException::class.java) {
            AndroidTunnelArtifactContentIdentity("A".repeat(64), 1)
        }
        assertThrows(IllegalArgumentException::class.java) {
            AndroidTunnelArtifactContentIdentity(HASH_A, 0)
        }
        assertThrows(IllegalArgumentException::class.java) {
            AndroidCoreStateVersion("s1:" + "a".repeat(31), 1)
        }

        val oldOwner = owner(cursor(TOKEN_A, 1, 1, 100), ARTIFACT_A)
        val desiredOwner = owner(cursor(TOKEN_A, 1, 2, 101), ARTIFACT_B)
        val applying = AndroidTunnelArtifactLifecycle.dispatchPrepared(
            AndroidTunnelArtifactLifecycle.prepareReload(
                AndroidTunnelArtifactLifecycle.restoreStable(oldOwner),
                ARTIFACT_B,
            ),
            desiredOwner.sessionCursor,
        )
        val proofWithNewerSource = applyProof(
            desiredOwner.copy(
                artifact = ARTIFACT_B.copy(
                    provenance = AndroidTunnelArtifactProvenance(CORE_3, ARTIFACT_B.smartRouting),
                ),
            ),
            102,
        )
        assertThrows(IllegalStateException::class.java) {
            AndroidTunnelArtifactLifecycle.proveDesired(applying, proofWithNewerSource)
        }

        val conflictingIdentity = descriptor(HASH_A, 129, CORE_2, true)
        assertThrows(IllegalArgumentException::class.java) {
            AndroidTunnelArtifactLifecycle.prepareStart(
                AndroidTunnelArtifactLifecycle.restoreStable(oldOwner),
                conflictingIdentity,
            )
        }
    }

    @Test
    fun `equal content with different provenance is legal while equal hash with different size fails`() {
        val oldOwner = owner(cursor(TOKEN_A, 1, 1, 100), ARTIFACT_A)
        val alternateProvenance = descriptor(HASH_A, 128, CORE_2, true)
        val desiredOwner = owner(cursor(TOKEN_B, 2, 1, 101), alternateProvenance)
        val applying = AndroidTunnelArtifactLifecycle.dispatchPrepared(
            AndroidTunnelArtifactLifecycle.prepareStart(
                AndroidTunnelArtifactLifecycle.restoreStable(oldOwner),
                alternateProvenance,
            ),
            desiredOwner.sessionCursor,
        )

        assertEquals(setOf(HASH_A), AndroidTunnelArtifactLifecycle.referencedHashes(applying))
        val references = AndroidTunnelArtifactLifecycle.references(applying)
        assertEquals(applying.epoch, references.epoch)
        assertEquals(setOf(ARTIFACT_A, alternateProvenance), references.descriptors)
        assertEquals(setOf(ARTIFACT_A.content), references.contents)
        assertEquals(setOf(HASH_A), references.hashes)
        assertEquals(
            desiredOwner,
            AndroidTunnelArtifactLifecycle.proveDesired(
                applying,
                applyProof(desiredOwner, 102),
            ).applied,
        )

        val conflictingSize = descriptor(HASH_A, 129, CORE_2, true)
        assertThrows(IllegalArgumentException::class.java) {
            AndroidTunnelArtifactLifecycle.prepareStart(
                AndroidTunnelArtifactLifecycle.restoreStable(oldOwner),
                conflictingSize,
            )
        }
    }

    @Test
    fun `start replacement rollback restores old stable owner and keeps failed desired releasable`() {
        val oldOwner = owner(cursor(TOKEN_A, 4, 8, 100), ARTIFACT_A)
        val desiredOwner = owner(cursor(TOKEN_B, 5, 1, 101), ARTIFACT_B)
        val failed = AndroidTunnelArtifactLifecycle.markFailed(
            AndroidTunnelArtifactLifecycle.dispatchPrepared(
                AndroidTunnelArtifactLifecycle.prepareStart(
                    AndroidTunnelArtifactLifecycle.restoreStable(oldOwner),
                    ARTIFACT_B,
                ),
                desiredOwner.sessionCursor,
            ),
            "replacement failed",
        )

        val restored = AndroidTunnelArtifactLifecycle.proveRollback(
            failed,
            applyProof(oldOwner, 102),
        )
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stable, restored.phase)
        assertEquals(oldOwner, restored.applied)
        assertEquals(oldOwner.sessionCursor, restored.durableCursor)
        assertTrue(restored.cleanupOwners.isEmpty())
        assertEquals(setOf(ARTIFACT_B), restored.retainedArtifacts)

        val released = AndroidTunnelArtifactLifecycle.releaseRetained(restored, setOf(HASH_B))
        assertEquals(setOf(HASH_A), AndroidTunnelArtifactLifecycle.referencedHashes(released))
        assertEquals(
            AndroidTunnelArtifactLifecyclePhase.Prepared,
            AndroidTunnelArtifactLifecycle.prepareReload(released, ARTIFACT_C).phase,
        )
    }

    @Test
    fun `cursor and lifecycle counters reject gaps regression and overflow`() {
        val base = AndroidTunnelArtifactLifecycle.restoreStable(
            owner(cursor(TOKEN_A, 3, 8, 100), ARTIFACT_A),
        )
        val preparedReload = AndroidTunnelArtifactLifecycle.prepareReload(base, ARTIFACT_B)
        assertThrows(IllegalStateException::class.java) {
            AndroidTunnelArtifactLifecycle.dispatchPrepared(
                preparedReload,
                cursor(TOKEN_A, 3, 10, 101),
            )
        }
        assertThrows(IllegalStateException::class.java) {
            AndroidTunnelArtifactLifecycle.dispatchPrepared(
                preparedReload,
                cursor(TOKEN_A, 3, 9, 100),
            )
        }

        val revisionMax = AndroidTunnelArtifactLifecycle.restoreStable(
            owner(cursor(TOKEN_A, 3, Long.MAX_VALUE, 100), ARTIFACT_A),
        )
        assertThrows(IllegalStateException::class.java) {
            AndroidTunnelArtifactLifecycle.dispatchPrepared(
                AndroidTunnelArtifactLifecycle.prepareReload(revisionMax, ARTIFACT_B),
                cursor(TOKEN_A, 3, 1, 101),
            )
        }

        val generationMax = AndroidTunnelArtifactLifecycle.restoreStable(
            owner(cursor(TOKEN_A, Long.MAX_VALUE, 1, 100), ARTIFACT_A),
        )
        assertThrows(IllegalStateException::class.java) {
            AndroidTunnelArtifactLifecycle.dispatchPrepared(
                AndroidTunnelArtifactLifecycle.prepareStart(generationMax, ARTIFACT_B),
                cursor(TOKEN_B, 1, 1, 101),
            )
        }

        val epochMax = base.copy(epoch = Long.MAX_VALUE)
        assertThrows(IllegalStateException::class.java) {
            AndroidTunnelArtifactLifecycle.prepareStart(epochMax, ARTIFACT_B)
        }
    }

    @Test
    fun `illegal transitions fail without mutating the prior state`() {
        val stopped = AndroidTunnelArtifactLifecycle.restoreStopped(cursor(TOKEN_A, 1, 1, 100))
        assertThrows(IllegalStateException::class.java) {
            AndroidTunnelArtifactLifecycle.prepareReload(stopped, ARTIFACT_B)
        }
        assertThrows(IllegalStateException::class.java) {
            AndroidTunnelArtifactLifecycle.proveCleanup(
                stopped,
                cleanupProof(owner(cursor(TOKEN_A, 1, 1, 100), ARTIFACT_A), 101),
            )
        }
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stopped, stopped.phase)
        assertTrue(stopped.retainedArtifacts.isEmpty())

        val stable = AndroidTunnelArtifactLifecycle.restoreStable(
            owner(cursor(TOKEN_A, 1, 1, 100), ARTIFACT_A),
        )
        assertThrows(IllegalStateException::class.java) {
            AndroidTunnelArtifactLifecycle.prepareReload(stable, ARTIFACT_A)
        }
        val prepared = AndroidTunnelArtifactLifecycle.prepareStart(stable, ARTIFACT_B)
        assertThrows(IllegalStateException::class.java) {
            AndroidTunnelArtifactLifecycle.prepareStart(prepared, ARTIFACT_C)
        }
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Prepared, prepared.phase)
    }

    @Test
    fun `GC inventory fails closed when a required hash is missing or malformed`() {
        val state = AndroidTunnelArtifactLifecycle.restoreStable(
            owner(cursor(TOKEN_A, 1, 1, 100), ARTIFACT_A),
        )
        val missing = AndroidTunnelArtifactLifecycle.planGc(state, setOf(HASH_B, HASH_C))
        assertFalse(missing.executable)
        assertEquals(setOf(HASH_A), missing.missingRequiredHashes)
        assertTrue(missing.deleteHashes.isEmpty())

        assertThrows(IllegalArgumentException::class.java) {
            AndroidTunnelArtifactLifecycle.planGc(state, setOf("A".repeat(64)))
        }
        assertThrows(IllegalStateException::class.java) {
            AndroidTunnelArtifactLifecycle.planGc(
                state,
                (1..4097).mapTo(mutableSetOf()) { value -> "%064x".format(value) },
            )
        }
    }

    @Test
    fun `owner fence binds epoch phase and every native ownership role`() {
        val oldOwner = owner(cursor(TOKEN_A, 1, 1, 100), ARTIFACT_A)
        val desiredOwner = owner(cursor(TOKEN_A, 1, 2, 101), ARTIFACT_B)
        val applying = AndroidTunnelArtifactLifecycle.dispatchPrepared(
            AndroidTunnelArtifactLifecycle.prepareReload(
                AndroidTunnelArtifactLifecycle.restoreStable(oldOwner),
                ARTIFACT_B,
            ),
            desiredOwner.sessionCursor,
        )
        val fence = AndroidTunnelArtifactLifecycle.ownerFence(applying)

        AndroidTunnelArtifactLifecycle.requireOwnerFence(applying, fence)
        assertEquals(desiredOwner, fence.desired)
        assertEquals(oldOwner, fence.applied)
        assertEquals(oldOwner, fence.rollback)

        val unknown = AndroidTunnelArtifactLifecycle.markUnknown(applying)
        assertThrows(IllegalStateException::class.java) {
            AndroidTunnelArtifactLifecycle.requireOwnerFence(unknown, fence)
        }
    }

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
        ref = AndroidTunnelSessionRef(token, generation),
        revision = revision,
        updatedUnixMs = updatedUnixMs,
    )

    private fun applyProof(
        owner: AndroidTunnelArtifactOwner,
        observedUnixMs: Long,
    ): AndroidTunnelArtifactApplyProof = AndroidTunnelArtifactApplyProof(owner, observedUnixMs)

    private fun cleanupProof(
        owner: AndroidTunnelArtifactOwner,
        observedUnixMs: Long,
    ): AndroidTunnelArtifactCleanupProof = AndroidTunnelArtifactCleanupProof(owner, observedUnixMs)

    private fun descriptor(
        hash: String,
        sizeBytes: Long,
        source: AndroidCoreStateVersion,
        smartRouting: Boolean,
    ): AndroidTunnelArtifactDescriptor = AndroidTunnelArtifactDescriptor(
        content = AndroidTunnelArtifactContentIdentity(hash, sizeBytes),
        provenance = AndroidTunnelArtifactProvenance(source, smartRouting),
    )

    private companion object {
        const val TOKEN_A =
            "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
        const val TOKEN_B =
            "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
        const val HASH_A =
            "1111111111111111111111111111111111111111111111111111111111111111"
        const val HASH_B =
            "2222222222222222222222222222222222222222222222222222222222222222"
        const val HASH_C =
            "3333333333333333333333333333333333333333333333333333333333333333"
        val CORE_1 = AndroidCoreStateVersion("s1:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", 1)
        val CORE_2 = AndroidCoreStateVersion("s1:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", 2)
        val CORE_3 = AndroidCoreStateVersion("s1:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", 3)
        val ARTIFACT_A = AndroidTunnelArtifactDescriptor(
            AndroidTunnelArtifactContentIdentity(HASH_A, 128),
            AndroidTunnelArtifactProvenance(CORE_1, false),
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
