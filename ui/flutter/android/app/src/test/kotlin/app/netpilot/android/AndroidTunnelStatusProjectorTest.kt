package app.netpilot.android

import app.netpilot.contract.v1.TunnelArtifactApplyState
import app.netpilot.contract.v1.TunnelLifecycleState
import app.netpilot.contract.v1.TunnelRuntimeSnapshot
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidTunnelStatusProjectorTest {
    @Test
    fun `catalog status wire preserves every independent native plan count`() {
        listOf(
            Triple(0, 0, 0),
            Triple(0, 0, 1),
            Triple(1, 0, 0),
            Triple(0, 1, 0),
            Triple(1, 1, 1),
        ).forEach { (temporary, persistent, fixed) ->
            val plan = AndroidRoutePlanSnapshotStatus(
                installed = true,
                defaultEntryAbsent = true,
                catalogIdentitySHA256 = "sha256:" + "c".repeat(64),
                templateCount = 2,
                targetPlanCount = 1,
                overlayPlanCount = 1,
                temporaryPlanCount = temporary,
                persistentPlanCount = persistent,
                fixedOperationCount = fixed,
                enforcementMode = "enforce",
                profileID = "owned-catalog-counts",
                profileContentSHA256 = "sha256:" + "a".repeat(64),
                policySHA256 = "sha256:" + "b".repeat(64),
                networkContextID = "owned-network",
                generation = 1L,
                planCount = 4 + temporary + persistent + fixed,
                validUntilUnixMS = 30_000L,
            )
            val monitor = AndroidRuntimeMonitorSnapshot(
                connectionState = AndroidRuntimeMonitorConnectionState.Connected,
                eventCount = 0L,
                observationReports = 0L,
                observationsReported = 0L,
                metricReports = 0L,
                metricSamplesReported = 0L,
                successfulMetricSamplesSkipped = 0L,
                skippedEventCount = 0L,
                probeQueued = 0L,
                probeRun = 0L,
                snapshotStages = 0L,
                reportFailures = 0L,
                lastError = "",
                pendingEventBatches = 0L,
                droppedEventBatches = 0L,
                adaptiveRoutePlan = plan,
            )
            val encoded = AndroidTunnelStatusProjector.runtime(
                tunnelRuntimeFixture(monitor = monitor),
            ).toByteArray()
            val decoded = TunnelRuntimeSnapshot.parseFrom(encoded).monitor.adaptiveRoutePlan

            assertTrue(decoded.installed)
            assertTrue(decoded.defaultEntryAbsent)
            assertEquals(2, decoded.templateCount)
            assertEquals(1, decoded.targetPlanCount)
            assertEquals(1, decoded.overlayPlanCount)
            assertEquals(temporary, decoded.temporaryPlanCount)
            assertEquals(persistent, decoded.persistentPlanCount)
            assertEquals(fixed, decoded.fixedOperationCount)
            assertEquals(
                plan.planCount,
                decoded.templateCount + decoded.targetPlanCount + decoded.overlayPlanCount +
                    decoded.temporaryPlanCount + decoded.persistentPlanCount + decoded.fixedOperationCount,
            )
            assertFalse(decoded.hasPrimary())
            assertFalse(decoded.hasSecondary())
        }
    }

    @Test
    fun `reserved Stop projects stopping before its native blocker settles`() {
        val status = project(
            tunnelControlStateFixture(
                phase = AndroidTunnelSessionPhase.Active,
                profileID = "profile-1",
                runtimeApply = AndroidRuntimeApplyOutcome.pending(testCoreStateVersion(5)),
                reservedStopPending = true,
            ),
        )

        assertEquals(
            TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPING,
            status.lifecycle.state,
        )
        assertTrue(status.lifecycle.hasSession())
    }

    @Test
    fun `durable lifecycle is invariant under native owner observation`() {
        val version = testCoreStateVersion(19)
        val owner = artifactOwner(version)
        val durable = tunnelControlStateFixture(
            phase = AndroidTunnelSessionPhase.Active,
            profileID = "profile-1",
            runtimeApply = AndroidRuntimeApplyOutcome.applied(version),
            sessionRef = owner.sessionCursor.ref,
            sessionRevision = owner.sessionCursor.revision,
            sessionUpdatedUnixMs = owner.sessionCursor.updatedUnixMs,
            artifactPhase = AndroidTunnelArtifactLifecyclePhase.Stable,
            applied = owner,
        )

        val confirmed = AndroidTunnelStatusProjector.project(
            tunnelStatusFixture(
                durable = durable,
                runtime = tunnelRuntimeFixture(nativeOwnerConfirmed = true),
            ),
        )
        val unconfirmed = AndroidTunnelStatusProjector.project(
            tunnelStatusFixture(
                durable = durable,
                runtime = tunnelRuntimeFixture(nativeOwnerConfirmed = false),
            ),
        )

        assertEquals(confirmed.lifecycle, unconfirmed.lifecycle)
        assertEquals(
            TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING,
            confirmed.lifecycle.state,
        )
        assertTrue(confirmed.lifecycle.artifactApply.hasDesiredArtifact())
        assertTrue(confirmed.lifecycle.artifactApply.hasAppliedArtifact())
        assertEquals(
            confirmed.lifecycle.artifactApply.desiredArtifact,
            confirmed.lifecycle.artifactApply.appliedArtifact,
        )
        assertTrue(confirmed.runtime.nativeOwnerConfirmed)
        assertFalse(unconfirmed.runtime.nativeOwnerConfirmed)
    }

    @Test
    fun `recovery false remains explicitly present for stopped absent and corrupt authority`() {
        val stopped = project(
            tunnelControlStateFixture(phase = AndroidTunnelSessionPhase.Stopped),
        )
        val absent = project(tunnelControlStateFixture())
        val corrupt = project(
            tunnelControlStateFixture(
                corrupt = AndroidCorruptTunnelSnapshot("c".repeat(64), 17L),
            ),
        )

        listOf(stopped, absent, corrupt).forEach { status ->
            assertTrue(status.lifecycle.artifactApply.hasRecoveryRequired())
            assertFalse(status.lifecycle.artifactApply.recoveryRequired)
        }
    }

    @Test
    fun `stopped cleanup owner requiring recovery projects a typed failed lifecycle`() {
        val version = testCoreStateVersion(20)
        val failure = project(
            tunnelControlStateFixture(
                phase = AndroidTunnelSessionPhase.Stopped,
                runtimeApply = AndroidRuntimeApplyOutcome.failed(
                    targetCoreStateVersion = version,
                    appliedCoreStateVersion = version,
                    error = "native cleanup retained its exact owner",
                    recoveryRequired = true,
                ),
                artifactPhase = AndroidTunnelArtifactLifecyclePhase.Failed,
            ),
        )

        assertEquals(
            TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_FAILED,
            failure.lifecycle.state,
        )
        assertTrue(failure.lifecycle.hasFailure())
        assertEquals(
            "native cleanup retained its exact owner",
            failure.lifecycle.failure.message,
        )
        assertEquals(
            TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_FAILED,
            failure.lifecycle.artifactApply.state,
        )
        assertTrue(failure.lifecycle.artifactApply.recoveryRequired)
        assertTrue(failure.lifecycle.session.hasSession())
    }

    @Test
    fun `stopped not-applied failure without a retained owner remains retryable stopped`() {
        val version = testCoreStateVersion(20)
        val failure = project(
            tunnelControlStateFixture(
                phase = AndroidTunnelSessionPhase.Stopped,
                runtimeApply = AndroidRuntimeApplyOutcome.failed(
                    targetCoreStateVersion = version,
                    appliedCoreStateVersion = null,
                    error = "start was not applied",
                    recoveryRequired = false,
                ),
                artifactPhase = AndroidTunnelArtifactLifecyclePhase.Failed,
            ),
        )

        assertEquals(
            TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED,
            failure.lifecycle.state,
        )
        assertFalse(failure.lifecycle.artifactApply.recoveryRequired)
    }

    @Test
    fun `released startup failure keeps only an exact network reason without reactivating the session`() {
        fun stopped(detail: String) = project(
            tunnelControlStateFixture(
                phase = AndroidTunnelSessionPhase.Stopped,
                runtimeApply = AndroidRuntimeApplyOutcome.failed(
                    targetCoreStateVersion = testCoreStateVersion(20),
                    appliedCoreStateVersion = null,
                    error = detail,
                    recoveryRequired = false,
                ),
                artifactPhase = AndroidTunnelArtifactLifecyclePhase.Failed,
            ),
        ).lifecycle

        val prefix = "native operation failed after dispatch: "
        val observed = "no complete physical underlay became ready within 39999 ms (UNVALIDATED)"
        for (reason in AndroidPhysicalNetworkInvalidationReason.entries) {
            val timeout = AndroidBootstrapNetworkTimeout(39_999L, reason)
            val value = stopped(prefix + timeout.message)
            assertEquals(TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED, value.state)
            assertFalse(value.artifactApply.recoveryRequired)
            assertEquals(mapOf("vpn_start_network" to reason.name), value.failure.metadataMap)
            assertEquals(value.failure, value.artifactApply.failure)
        }
        assertEquals("UNVALIDATED", stopped(prefix + observed).failure.metadataMap["vpn_start_network"])
        val provider = "configuration provider unavailable"
        val failed = stopped(prefix + provider)
        assertEquals(mapOf("vpn_start_config" to "PROVIDERS_UNAVAILABLE"), failed.failure.metadataMap)
        assertEquals(failed.failure, failed.artifactApply.failure)
        for (text in listOf(provider, prefix + provider + " extra", prefix + "invalid provider")) {
            assertTrue(stopped(text).failure.metadataMap.isEmpty())
        }
        for (detail in listOf(observed, prefix + "UNVALIDATED", prefix + observed + " via node",
            prefix + observed.replace("UNVALIDATED", "OTHER"), "cancelled")) {
            assertTrue(stopped(detail).failure.metadataMap.isEmpty())
        }
    }

    @Test
    fun `pending permission publishes its exact prepared artifact as desired`() {
        val version = testCoreStateVersion(21)
        val owner = artifactOwner(version)
        val preparedLifecycle = AndroidTunnelArtifactLifecycle.prepareStart(
            AndroidTunnelArtifactLifecycle.empty(),
            owner.artifact,
        )
        val controlLifecycle = preparedLifecycle.toControlArtifactLifecycleSnapshot()
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Prepared, preparedLifecycle.phase)
        assertNull(preparedLifecycle.desired)
        val pending = project(
            tunnelControlStateFixture(
                phase = AndroidTunnelSessionPhase.PendingPermission,
                profileID = "profile-1",
                runtimeApply = AndroidRuntimeApplyOutcome.pending(version),
                sessionRef = owner.sessionCursor.ref,
                sessionRevision = owner.sessionCursor.revision,
                sessionUpdatedUnixMs = owner.sessionCursor.updatedUnixMs,
                artifactPhase = controlLifecycle.phase,
                preparedArtifact = controlLifecycle.preparedArtifact,
            ),
        ).lifecycle.artifactApply

        assertEquals(
            TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_PENDING,
            pending.state,
        )
        assertTrue(pending.hasDesiredArtifact())
        assertFalse(pending.hasAppliedArtifact())
        assertEquals(owner.artifact.sha256, pending.desiredArtifact.configSha256)
        assertEquals(
            pending.targetCoreStateVersion,
            pending.desiredArtifact.sourceStateVersion,
        )
        assertTrue(pending.desiredArtifact.hasSmartRouting())
        assertTrue(pending.desiredArtifact.smartRouting)
    }

    @Test
    fun `prepared artifact cannot cross its pending target state version`() {
        val target = testCoreStateVersion(22)
        val prepared = artifactOwner(testCoreStateVersion(21)).artifact
        val pending = project(
            tunnelControlStateFixture(
                phase = AndroidTunnelSessionPhase.PendingPermission,
                runtimeApply = AndroidRuntimeApplyOutcome.pending(target),
                artifactPhase = AndroidTunnelArtifactLifecyclePhase.Prepared,
                preparedArtifact = prepared,
            ),
        ).lifecycle.artifactApply

        assertEquals(
            TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_PENDING,
            pending.state,
        )
        assertFalse(pending.hasDesiredArtifact())
    }

    @Test
    fun `pending failure is retryable while not-required never publishes desired artifact`() {
        val version = testCoreStateVersion(23)
        val owner = artifactOwner(version)
        val pending = project(
            tunnelControlStateFixture(
                phase = AndroidTunnelSessionPhase.Active,
                runtimeApply = AndroidRuntimeApplyOutcome.pending(
                    targetCoreStateVersion = version,
                    error = "temporary native apply failure",
                ),
                artifactPhase = AndroidTunnelArtifactLifecyclePhase.Applying,
                desired = owner,
            ),
        ).lifecycle.artifactApply
        val notRequired = project(
            tunnelControlStateFixture(
                phase = AndroidTunnelSessionPhase.Active,
                runtimeApply = AndroidRuntimeApplyOutcome(
                    state = AndroidRuntimeApplyState.NotRequired,
                    targetCoreStateVersion = version,
                    appliedCoreStateVersion = null,
                    error = "",
                ),
                artifactPhase = AndroidTunnelArtifactLifecyclePhase.Stable,
                desired = owner,
            ),
        ).lifecycle.artifactApply

        assertEquals(
            TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_PENDING,
            pending.state,
        )
        assertTrue(pending.hasFailure())
        assertTrue(pending.failure.retryable)
        assertEquals("temporary native apply failure", pending.failure.message)
        assertEquals(
            TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_NOT_REQUIRED,
            notRequired.state,
        )
        assertFalse(notRequired.hasDesiredArtifact())
    }

    @Test
    fun `pending reload publishes distinct artifacts from one Core state version`() {
        val version = testCoreStateVersion(29)
        val applied = artifactOwner(version, configSHA256 = "a".repeat(64), revision = 1L)
        val desired = artifactOwner(version, configSHA256 = "b".repeat(64), revision = 2L)
        val pending = project(
            tunnelControlStateFixture(
                phase = AndroidTunnelSessionPhase.Active,
                runtimeApply = AndroidRuntimeApplyOutcome.pending(
                    targetCoreStateVersion = version,
                    appliedCoreStateVersion = version,
                ),
                sessionRef = desired.sessionCursor.ref,
                sessionRevision = desired.sessionCursor.revision,
                sessionUpdatedUnixMs = desired.sessionCursor.updatedUnixMs,
                artifactPhase = AndroidTunnelArtifactLifecyclePhase.Applying,
                desired = desired,
                applied = applied,
            ),
        ).lifecycle.artifactApply

        assertEquals(
            TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_PENDING,
            pending.state,
        )
        assertEquals(pending.targetCoreStateVersion, pending.appliedCoreStateVersion)
        assertTrue(pending.hasDesiredArtifact())
        assertTrue(pending.hasAppliedArtifact())
        assertFalse(pending.desiredArtifact == pending.appliedArtifact)
        assertEquals("b".repeat(64), pending.desiredArtifact.configSha256)
        assertEquals("a".repeat(64), pending.appliedArtifact.configSha256)
        assertEquals(
            pending.desiredArtifact.sourceStateVersion,
            pending.appliedArtifact.sourceStateVersion,
        )
    }

    private fun project(durable: AndroidPlatformControlStateSnapshot) =
        AndroidTunnelStatusProjector.project(tunnelStatusFixture(durable = durable))

    private fun artifactOwner(
        version: AndroidCoreStateVersion,
        configSHA256: String = "b".repeat(64),
        revision: Long = 1L,
    ): AndroidTunnelArtifactOwner =
        AndroidTunnelArtifactOwner(
            sessionCursor = AndroidTunnelSessionCursor(
                ref = AndroidTunnelSessionRef("d".repeat(64), 1L),
                revision = revision,
                updatedUnixMs = 900L,
            ),
            artifact = AndroidTunnelArtifactDescriptor(
                content = AndroidTunnelArtifactContentIdentity(configSHA256, 2L),
                provenance = AndroidTunnelArtifactProvenance(version, smartRouting = true),
            ),
        )
}
