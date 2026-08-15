package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertSame
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidPlatformTunnelSessionTransitionPolicyTest {
    @Test
    fun `initial Start materializes pending or active desired at the exact first cursor`() {
        val current = projection(1)
        val desired = materialization(FIRST, "start-config", sourceGeneration = 1, smartRouting = true)

        val pending = policy.startDesired(
            current,
            version(2),
            desired,
            AndroidTunnelSessionPhase.PendingPermission,
        )
        val active = policy.startDesired(
            current,
            version(2),
            desired,
            AndroidTunnelSessionPhase.Active,
        )

        assertEquals(version(2), pending.hostStateVersion)
        assertEquals(AndroidTunnelSessionPhase.PendingPermission, pending.tunnelSession?.phase)
        assertEquals(AndroidTunnelSessionPhase.Active, active.tunnelSession?.phase)
        assertEquals(FIRST, pending.tunnelSession?.cursor())
        assertEquals(FIRST, active.tunnelSession?.cursor())
        assertEquals(AndroidRuntimeApplyState.Pending, pending.tunnelSession?.runtimeApply?.state)
        assertEquals(desired.descriptor.sourceStateVersion, pending.tunnelSession?.configCoreStateVersion)
        assertSame(
            pending,
            policy.startDesired(
                pending,
                version(2),
                desired,
                AndroidTunnelSessionPhase.PendingPermission,
            ),
        )

        assertThrows(AndroidPlatformTunnelSessionTransitionException::class.java) {
            policy.startDesired(
                current,
                version(2),
                desired,
                AndroidTunnelSessionPhase.Stopped,
            )
        }
        assertThrows(AndroidPlatformTunnelSessionTransitionException::class.java) {
            policy.startDesired(
                current,
                version(3),
                desired,
                AndroidTunnelSessionPhase.Active,
            )
        }
    }

    @Test
    fun `replacement Start requires an exact generation cursor and non-regressing Core lineage`() {
        val recovered = policy.recoverCorruptStoppedFence(
            projection(1, corrupt = CORRUPT),
            version(2),
            CORRUPT,
            FIRST,
        )
        val replacement = materialization(
            REPLACEMENT,
            "replacement-config",
            sourceGeneration = 2,
            smartRouting = false,
        )

        val active = policy.startDesired(
            recovered,
            version(3),
            replacement,
            AndroidTunnelSessionPhase.Active,
        )

        assertEquals(REPLACEMENT, active.tunnelSession?.cursor())
        assertThrows(AndroidPlatformTunnelSessionTransitionException::class.java) {
            policy.startDesired(
                recovered,
                version(3),
                replacement.copy(cursor = REPLACEMENT.copy(ref = FIRST.ref)),
                AndroidTunnelSessionPhase.Active,
            )
        }
        val wrongLineage = materialization(
            REPLACEMENT,
            "other-lineage",
            sourceGeneration = 2,
            smartRouting = false,
            sourceLineage = OTHER_CORE_LINEAGE,
        )
        assertThrows(AndroidPlatformTunnelSessionTransitionException::class.java) {
            policy.startDesired(
                recovered.copy(
                    tunnelSession = recovered.tunnelSession?.copy(
                        configCoreStateVersion = AndroidCoreStateVersion(CORE_LINEAGE, 1),
                    ),
                ),
                version(3),
                wrongLineage,
                AndroidTunnelSessionPhase.Active,
            )
        }
    }

    @Test
    fun `Core snapshot recovery replaces active config with pending cold-start provenance`() {
        val applied = materialization(FIRST, "snapshot-old", 1, false)
        val desired = materialization(REPLACEMENT, "snapshot-new", 2, false)
        val started = policy.startDesired(
            projection(1),
            version(2),
            applied,
            AndroidTunnelSessionPhase.Active,
        )
        val stable = policy.nativeStartSucceeded(started, version(3), applied)

        val recovering = policy.coreSnapshotRecoveryDesired(
            stable,
            version(4),
            applied,
            desired,
        )

        assertEquals(AndroidTunnelSessionPhase.Active, recovering.tunnelSession?.phase)
        assertEquals(REPLACEMENT, recovering.tunnelSession?.cursor())
        assertEquals(desired.config, recovering.tunnelSession?.config)
        assertEquals(
            desired.descriptor.sourceStateVersion,
            recovering.tunnelSession?.configCoreStateVersion,
        )
        assertEquals(AndroidRuntimeApplyState.Pending, recovering.tunnelSession?.runtimeApply?.state)
        assertNull(recovering.tunnelSession?.runtimeApply?.appliedCoreStateVersion)
    }

    @Test
    fun `Core snapshot recovery rejects stale lineage metadata and nonreplacement cursor`() {
        val applied = materialization(FIRST, "snapshot-old", 1, false)
        val started = policy.startDesired(
            projection(1),
            version(2),
            applied,
            AndroidTunnelSessionPhase.Active,
        )
        val stable = policy.nativeStartSucceeded(started, version(3), applied)
        val valid = materialization(REPLACEMENT, "snapshot-new", 2, false)
        val invalid = listOf(
            materialization(REPLACEMENT, "same-generation", 1, false),
            materialization(
                REPLACEMENT,
                "other-lineage",
                2,
                false,
                sourceLineage = OTHER_CORE_LINEAGE,
            ),
            materialization(REPLACEMENT, "changed-preference", 2, true),
            materialization(
                REPLACEMENT,
                "changed-profile",
                2,
                false,
                profileID = "profile-2",
            ),
            valid.copy(cursor = RELOAD),
            valid.copy(clashPort = valid.clashPort + 1),
        )

        invalid.forEach { desired ->
            assertThrows(AndroidPlatformTunnelSessionTransitionException::class.java) {
                policy.coreSnapshotRecoveryDesired(stable, version(4), applied, desired)
            }
        }
    }

    @Test
    fun `Start rejects an Active session until an explicit Stop fence exists`() {
        val applied = materialization(FIRST, "active-before-start", 1, false)
        val activeDesired = policy.startDesired(
            projection(1),
            version(2),
            applied,
            AndroidTunnelSessionPhase.Active,
        )
        val active = policy.nativeStartSucceeded(activeDesired, version(3), applied)
        val replacement = materialization(
            REPLACEMENT,
            "active-replacement",
            2,
            true,
        )

        assertThrows(AndroidPlatformTunnelSessionTransitionException::class.java) {
            policy.startDesired(
                active,
                version(4),
                replacement,
                AndroidTunnelSessionPhase.PendingPermission,
            )
        }
        assertThrows(AndroidPlatformTunnelSessionTransitionException::class.java) {
            policy.startDesired(
                active,
                version(4),
                replacement,
                AndroidTunnelSessionPhase.Active,
            )
        }
    }

    @Test
    fun `permission result advances HostVersion while retaining the desired cursor exactly`() {
        val desired = materialization(FIRST, "permission-config", 1, true)
        val pending = policy.startDesired(
            projection(1),
            version(2),
            desired,
            AndroidTunnelSessionPhase.PendingPermission,
        )

        val granted = policy.grantPermission(pending, version(3), desired)
        assertEquals(version(3), granted.hostStateVersion)
        assertEquals(FIRST, granted.tunnelSession?.cursor())
        assertEquals(AndroidTunnelSessionPhase.Active, granted.tunnelSession?.phase)
        assertEquals(AndroidRuntimeApplyState.Pending, granted.tunnelSession?.runtimeApply?.state)
        assertSame(granted, policy.grantPermission(granted, version(3), desired))

        val denied = policy.denyPermission(pending, version(3), desired, REPLACEMENT)
        assertEquals(REPLACEMENT, denied.tunnelSession?.cursor())
        assertEquals(AndroidTunnelSessionPhase.Stopped, denied.tunnelSession?.phase)
        assertNull(denied.tunnelSession?.config)
        assertEquals(AndroidRuntimeApplyState.NotRequired, denied.tunnelSession?.runtimeApply?.state)

        assertThrows(AndroidPlatformTunnelSessionTransitionException::class.java) {
            policy.grantPermission(granted, version(4), desired)
        }
    }

    @Test
    fun `native Start proof changes runtime outcome but never advances the desired cursor`() {
        val desired = materialization(FIRST, "native-start", 1, true)
        val active = policy.startDesired(
            projection(1),
            version(2),
            desired,
            AndroidTunnelSessionPhase.Active,
        )

        val succeeded = policy.nativeStartSucceeded(active, version(3), desired)
        assertEquals(FIRST, succeeded.tunnelSession?.cursor())
        assertEquals(AndroidRuntimeApplyState.Applied, succeeded.tunnelSession?.runtimeApply?.state)

        val unknown = policy.nativeStartUnknown(
            active,
            version(3),
            desired,
            "native Start result unavailable",
        )
        assertEquals(FIRST, unknown.tunnelSession?.cursor())
        assertEquals(AndroidRuntimeApplyState.Failed, unknown.tunnelSession?.runtimeApply?.state)
        assertTrue(requireNotNull(unknown.tunnelSession).runtimeApply.recoveryRequired)
        val reconciledSuccess = policy.nativeStartSucceeded(unknown, version(4), desired)
        assertEquals(FIRST, reconciledSuccess.tunnelSession?.cursor())
        assertEquals(
            AndroidRuntimeApplyState.Applied,
            reconciledSuccess.tunnelSession?.runtimeApply?.state,
        )
        val reconciledFailure = policy.nativeStartFailed(
            unknown,
            version(4),
            desired,
            "native Start absence was disproved",
            recoveryRequired = false,
        )
        assertEquals(FIRST, reconciledFailure.tunnelSession?.cursor())
        assertFalse(requireNotNull(reconciledFailure.tunnelSession).runtimeApply.recoveryRequired)

        val failed = policy.nativeStartFailed(
            active,
            version(3),
            desired,
            "native Start rejected config",
            recoveryRequired = false,
        )
        assertEquals(FIRST, failed.tunnelSession?.cursor())
        assertFalse(requireNotNull(failed.tunnelSession).runtimeApply.recoveryRequired)
        assertSame(
            failed,
            policy.nativeStartFailed(
                failed,
                version(3),
                desired,
                "native Start rejected config",
                recoveryRequired = false,
            ),
        )

        assertThrows(AndroidPlatformTunnelSessionTransitionException::class.java) {
            policy.nativeStartUnknown(active, version(3), desired, "bad\nerror")
        }
        val unrelatedFailure = unknown.copy(
            tunnelSession = unknown.tunnelSession?.copy(
                runtimeApply = AndroidRuntimeApplyOutcome.failed(
                    targetCoreStateVersion = AndroidCoreStateVersion(CORE_LINEAGE, 99),
                    appliedCoreStateVersion = null,
                    error = "another target failed",
                    recoveryRequired = true,
                ),
            ),
        )
        assertThrows(AndroidPlatformTunnelSessionTransitionException::class.java) {
            policy.nativeStartSucceeded(unrelatedFailure, version(4), desired)
        }
    }

    @Test
    fun `Reload desired and proofs preserve one desired revision and exact provenance`() {
        val applied = materialization(FIRST, "reload-old", 1, false)
        val desired = materialization(RELOAD, "reload-new", 2, true)
        val started = policy.startDesired(
            projection(1),
            version(2),
            applied,
            AndroidTunnelSessionPhase.Active,
        )
        val stable = policy.nativeStartSucceeded(started, version(3), applied)

        val reloading = policy.reloadDesired(stable, version(4), applied, desired)
        assertEquals(RELOAD, reloading.tunnelSession?.cursor())
        assertEquals(AndroidRuntimeApplyState.Pending, reloading.tunnelSession?.runtimeApply?.state)
        assertEquals(
            applied.descriptor.sourceStateVersion,
            reloading.tunnelSession?.runtimeApply?.appliedCoreStateVersion,
        )

        val succeeded = policy.nativeReloadSucceeded(
            reloading,
            version(5),
            applied,
            desired,
        )
        assertEquals(RELOAD, succeeded.tunnelSession?.cursor())
        assertEquals(AndroidRuntimeApplyState.Applied, succeeded.tunnelSession?.runtimeApply?.state)

        val coldRecovery = reloading.copy(
            tunnelSession = requireNotNull(reloading.tunnelSession).copy(
                runtimeApply = AndroidRuntimeApplyOutcome.pending(
                    desired.descriptor.sourceStateVersion,
                    appliedCoreStateVersion = null,
                ),
            ),
        )
        val coldSucceeded = policy.nativeReloadSucceeded(
            coldRecovery,
            version(5),
            applied,
            desired,
            previousRuntimeOwnerPresent = false,
        )
        assertEquals(
            AndroidRuntimeApplyState.Applied,
            coldSucceeded.tunnelSession?.runtimeApply?.state,
        )
        assertThrows(AndroidPlatformTunnelSessionTransitionException::class.java) {
            policy.nativeReloadSucceeded(
                coldRecovery,
                version(5),
                applied,
                desired,
                previousRuntimeOwnerPresent = true,
            )
        }

        val unknown = policy.nativeReloadUnknown(
            reloading,
            version(5),
            applied,
            desired,
            "Reload result unavailable",
        )
        val failed = policy.nativeReloadFailed(
            reloading,
            version(5),
            applied,
            desired,
            "Reload failed",
            recoveryRequired = false,
            previousRuntimeOwnerPresent = true,
        )
        assertEquals(RELOAD, unknown.tunnelSession?.cursor())
        assertEquals(RELOAD, failed.tunnelSession?.cursor())
        assertTrue(requireNotNull(unknown.tunnelSession).runtimeApply.recoveryRequired)
        assertFalse(requireNotNull(failed.tunnelSession).runtimeApply.recoveryRequired)

        val reconciledSuccess = policy.nativeReloadSucceeded(
            unknown,
            version(6),
            applied,
            desired,
        )
        assertEquals(RELOAD, reconciledSuccess.tunnelSession?.cursor())
        assertEquals(
            AndroidRuntimeApplyState.Applied,
            reconciledSuccess.tunnelSession?.runtimeApply?.state,
        )
        val reconciledFailure = policy.nativeReloadFailed(
            unknown,
            version(6),
            applied,
            desired,
            "Reload inspection proved terminal failure",
            recoveryRequired = false,
            previousRuntimeOwnerPresent = true,
        )
        assertEquals(RELOAD, reconciledFailure.tunnelSession?.cursor())
        assertFalse(requireNotNull(reconciledFailure.tunnelSession).runtimeApply.recoveryRequired)

        val unrelatedFailure = unknown.copy(
            tunnelSession = unknown.tunnelSession?.copy(
                runtimeApply = AndroidRuntimeApplyOutcome.failed(
                    targetCoreStateVersion = desired.descriptor.sourceStateVersion,
                    appliedCoreStateVersion = AndroidCoreStateVersion(CORE_LINEAGE, 99),
                    error = "another applied baseline failed",
                    recoveryRequired = true,
                ),
            ),
        )
        assertThrows(AndroidPlatformTunnelSessionTransitionException::class.java) {
            policy.nativeReloadSucceeded(
                unrelatedFailure,
                version(6),
                applied,
                desired,
            )
        }
    }

    @Test
    fun `exact Reload rollback restores the old applied cursor without inventing a revision`() {
        val applied = materialization(FIRST, "rollback-old", 4, false)
        val desired = materialization(RELOAD, "rollback-new", 5, true)
        val started = policy.startDesired(
            projection(1),
            version(2),
            applied,
            AndroidTunnelSessionPhase.Active,
        )
        val stable = policy.nativeStartSucceeded(started, version(3), applied)
        val reloading = policy.reloadDesired(stable, version(4), applied, desired)
        val unknown = policy.nativeReloadUnknown(
            reloading,
            version(5),
            applied,
            desired,
            "rollback proof required",
        )

        val rolledBack = policy.rollbackReload(
            unknown,
            version(6),
            desired,
            applied,
            previousRuntimeOwnerPresent = true,
        )

        assertEquals(FIRST, rolledBack.tunnelSession?.cursor())
        assertEquals(applied.config, rolledBack.tunnelSession?.config)
        assertEquals(AndroidRuntimeApplyState.Applied, rolledBack.tunnelSession?.runtimeApply?.state)
        assertSame(
            rolledBack,
            policy.rollbackReload(
                rolledBack,
                version(6),
                desired,
                applied,
                previousRuntimeOwnerPresent = true,
            ),
        )
        assertThrows(AndroidPlatformTunnelSessionTransitionException::class.java) {
            policy.rollbackReload(
                reloading,
                version(5),
                desired,
                applied,
                previousRuntimeOwnerPresent = true,
            )
        }
    }

    @Test
    fun `Reload rejects cursor gaps metadata changes and StateVersion lineage changes`() {
        val applied = materialization(FIRST, "strict-old", 2, false)
        val started = policy.startDesired(
            projection(1),
            version(2),
            applied,
            AndroidTunnelSessionPhase.Active,
        )
        val stable = policy.nativeStartSucceeded(started, version(3), applied)

        val revisionGap = materialization(
            RELOAD.copy(revision = 3),
            "strict-gap",
            3,
            true,
        )
        assertThrows(AndroidPlatformTunnelSessionTransitionException::class.java) {
            policy.reloadDesired(stable, version(4), applied, revisionGap)
        }
        val otherProfile = materialization(
            RELOAD,
            "strict-profile",
            3,
            true,
            profileID = "other-profile",
        )
        assertThrows(AndroidPlatformTunnelSessionTransitionException::class.java) {
            policy.reloadDesired(stable, version(4), applied, otherProfile)
        }
        val otherLineage = materialization(
            RELOAD,
            "strict-lineage",
            3,
            true,
            sourceLineage = OTHER_CORE_LINEAGE,
        )
        assertThrows(AndroidPlatformTunnelSessionTransitionException::class.java) {
            policy.reloadDesired(stable, version(4), applied, otherLineage)
        }
    }

    @Test
    fun `Stop tombstone rotates the exact generation and retains a failed runtime witness`() {
        val desired = materialization(FIRST, "stop-config", 1, true)
        val active = policy.startDesired(
            projection(1),
            version(2),
            desired,
            AndroidTunnelSessionPhase.Active,
        )
        val failed = policy.nativeStartFailed(
            active,
            version(3),
            desired,
            "native owner requires cleanup",
            recoveryRequired = true,
        )

        val stopped = policy.stopTombstone(failed, version(4), REPLACEMENT)

        assertEquals(REPLACEMENT, stopped.tunnelSession?.cursor())
        assertEquals(AndroidTunnelSessionPhase.Stopped, stopped.tunnelSession?.phase)
        assertEquals(failed.tunnelSession?.runtimeApply, stopped.tunnelSession?.runtimeApply)
        assertNull(stopped.tunnelSession?.config)
        assertSame(stopped, policy.stopTombstone(stopped, version(4), REPLACEMENT))

        assertThrows(AndroidPlatformTunnelSessionTransitionException::class.java) {
            policy.stopTombstone(failed, version(4), REPLACEMENT.copy(updatedUnixMs = FIRST.updatedUnixMs))
        }
    }

    @Test
    fun `corrupt Recover creates an explicit first stopped fence and is idempotent by HostVersion`() {
        val current = projection(1, corrupt = CORRUPT)

        val recovered = policy.recoverCorruptStoppedFence(
            current,
            version(2),
            CORRUPT,
            FIRST,
        )

        assertNull(recovered.corruptTunnelSnapshot)
        assertEquals(FIRST, recovered.tunnelSession?.cursor())
        assertEquals(AndroidTunnelSessionPhase.Stopped, recovered.tunnelSession?.phase)
        assertSame(
            recovered,
            policy.recoverCorruptStoppedFence(recovered, version(2), CORRUPT, FIRST),
        )

        assertThrows(AndroidPlatformTunnelSessionTransitionException::class.java) {
            policy.recoverCorruptStoppedFence(
                current,
                version(2),
                CORRUPT.copy(sizeBytes = CORRUPT.sizeBytes + 1),
                FIRST,
            )
        }
        assertThrows(AndroidPlatformTunnelSessionTransitionException::class.java) {
            policy.recoverCorruptStoppedFence(current, version(2), CORRUPT, REPLACEMENT)
        }

        val stoppedBaseline = projection(
            generation = 7,
            session = stoppedSession(FIRST),
            corrupt = CORRUPT,
        )
        val replacement = policy.recoverCorruptStoppedFence(
            stoppedBaseline,
            version(8),
            CORRUPT,
            REPLACEMENT,
        )
        assertNull(replacement.corruptTunnelSnapshot)
        assertEquals(REPLACEMENT, replacement.tunnelSession?.cursor())
        assertEquals(AndroidTunnelSessionPhase.Stopped, replacement.tunnelSession?.phase)

        assertThrows(AndroidPlatformTunnelSessionTransitionException::class.java) {
            policy.recoverCorruptStoppedFence(
                stoppedBaseline,
                version(8),
                CORRUPT,
                FIRST.copy(updatedUnixMs = FIRST.updatedUnixMs + 1),
            )
        }
    }

    @Test
    fun `materialization rejects nonmatching bytes malformed UTF-8 and invalid metadata`() {
        val valid = materialization(FIRST, "validated", 1, true)

        assertThrows(AndroidPlatformTunnelSessionTransitionException::class.java) {
            valid.copy(config = "different")
        }
        assertThrows(AndroidPlatformTunnelSessionTransitionException::class.java) {
            valid.copy(config = "\uD800")
        }
        assertThrows(AndroidPlatformTunnelSessionTransitionException::class.java) {
            valid.copy(profileID = " ")
        }
        assertThrows(AndroidPlatformTunnelSessionTransitionException::class.java) {
            valid.copy(clashPort = 65_536)
        }
    }

    private fun projection(
        generation: Long,
        session: AndroidTunnelSession? = null,
        corrupt: AndroidCorruptTunnelSnapshot? = null,
    ): AndroidPlatformTunnelSessionProjection = AndroidPlatformTunnelSessionProjection(
        version(generation),
        session,
        corrupt,
    )

    private fun stoppedSession(cursor: AndroidTunnelSessionCursor) = AndroidTunnelSession(
        phase = AndroidTunnelSessionPhase.Stopped,
        ref = cursor.ref,
        revision = cursor.revision,
        config = null,
        configHash = null,
        profileID = null,
        smartRouting = null,
        clashPort = null,
        updatedAt = cursor.updatedUnixMs,
        runtimeApply = AndroidRuntimeApplyOutcome.notRequired(),
        configCoreStateVersion = null,
    )

    private fun version(generation: Long): AndroidHostStateVersion =
        AndroidHostStateVersion(HOST_LINEAGE, generation)

    private fun materialization(
        cursor: AndroidTunnelSessionCursor,
        config: String,
        sourceGeneration: Long,
        smartRouting: Boolean,
        profileID: String = "profile-1",
        sourceLineage: String = CORE_LINEAGE,
    ): AndroidPlatformTunnelSessionMaterialization {
        val bytes = config.toByteArray()
        return AndroidPlatformTunnelSessionMaterialization(
            cursor = cursor,
            descriptor = AndroidTunnelArtifactDescriptor(
                content = AndroidTunnelArtifactContentIdentity(
                    sha256(bytes),
                    bytes.size.toLong(),
                ),
                provenance = AndroidTunnelArtifactProvenance(
                    AndroidCoreStateVersion(sourceLineage, sourceGeneration),
                    smartRouting,
                ),
            ),
            config = config,
            profileID = profileID,
            clashPort = 39_100,
        )
    }

    private fun AndroidTunnelSession.cursor(): AndroidTunnelSessionCursor =
        AndroidTunnelSessionCursor(ref, revision, updatedAt)

    private fun sha256(bytes: ByteArray): String = java.security.MessageDigest
        .getInstance("SHA-256")
        .digest(bytes)
        .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) }

    private companion object {
        val policy = AndroidPlatformTunnelSessionTransitionPolicy
        const val HOST_LINEAGE = "h1:0123456789abcdef0123456789abcdef"
        const val CORE_LINEAGE = "s1:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
        const val OTHER_CORE_LINEAGE = "s1:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
        val FIRST = AndroidTunnelSessionCursor(
            AndroidTunnelSessionRef("1".repeat(64), 1),
            revision = 1,
            updatedUnixMs = 100,
        )
        val REPLACEMENT = AndroidTunnelSessionCursor(
            AndroidTunnelSessionRef("2".repeat(64), 2),
            revision = 1,
            updatedUnixMs = 200,
        )
        val RELOAD = AndroidTunnelSessionCursor(
            FIRST.ref,
            revision = 2,
            updatedUnixMs = 150,
        )
        val CORRUPT = AndroidCorruptTunnelSnapshot("f".repeat(64), 128)
    }
}
