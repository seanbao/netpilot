package app.netpilot.android

import app.netpilot.contract.v1.TunnelArtifactApplyState
import app.netpilot.contract.v1.TunnelLifecycleState
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidControlV1PlatformStateReadProvidersTest {
    @Test
    fun `preferences and stopped status come only from one Authority snapshot`() {
        val authority = stoppedAuthority()
        val provider = provider(
            authority,
            runtime = runtimeObservation(),
            nativeConfirmed = true,
        )

        val preferences = AndroidControlV1ReadMapper.uiPreferences(provider.loadUiPreferences())
        val status = AndroidControlV1ReadMapper.tunnelStatus(provider.tunnelStatus())

        assertEquals("zh-CN", preferences.preferences.languageTag)
        assertEquals(true, preferences.preferences.smartRouting)
        assertEquals(7L, preferences.preferences.generation)
        assertTrue(preferences.preferences.quickSettingsHintAcknowledged)
        assertFalse(preferences.preferences.hasProfileIntroductionSha256())
        assertEquals(
            TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED,
            status.lifecycle.state,
        )
        assertFalse(status.lifecycle.hasProfileId())
        assertEquals(VERSION.lineage, status.lifecycle.hostStateVersion.lineage)
        assertEquals(VERSION.generation, status.lifecycle.hostStateVersion.generation)
        assertEquals(true, status.runtime.hostRuntimeActive)
        assertEquals(1, status.runtime.controlEndpoint.port)
    }

    @Test
    fun `profile guide checkpoint is read from the same durable preferences`() {
        val checkpoint = "a2".repeat(32)
        val original = stoppedAuthority()
        val authority = original.copy(
            preferences = requireNotNull(original.preferences).copy(profileIntroductionSha256 = checkpoint),
        )
        val provider = provider(authority, runtimeObservation(), nativeConfirmed = true)
        val projection = provider.loadUiPreferences()
        val preferences = AndroidControlV1ReadMapper.uiPreferences(projection).preferences

        assertEquals(checkpoint, preferences.profileIntroductionSha256)
        assertEquals("zh-CN", preferences.languageTag)
        assertTrue(preferences.quickSettingsHintAcknowledged)
        assertThrows(AndroidControlV1ProviderDataException::class.java) {
            AndroidControlV1ReadMapper.uiPreferences(
                projection + ("profile_introduction_sha256" to "A".repeat(64)),
            )
        }
    }

    @Test
    fun `volatile native observation cannot rewrite durable lifecycle`() {
        val durable = activeAuthority()
        val unconfirmed = provider(
            durable,
            runtime = runtimeObservation(),
            nativeConfirmed = false,
        )
        val confirmed = provider(
            durable,
            runtime = runtimeObservation().copy(hostRuntimeActive = false),
            nativeConfirmed = true,
        )

        val first = AndroidControlV1ReadMapper.tunnelStatus(unconfirmed.tunnelStatus())
        val second = AndroidControlV1ReadMapper.tunnelStatus(confirmed.tunnelStatus())

        assertEquals(first.lifecycle, second.lifecycle)
        assertEquals(
            TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING,
            first.lifecycle.state,
        )
        assertEquals(
            TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_APPLIED,
            first.lifecycle.artifactApply.state,
        )
        assertTrue(first.lifecycle.artifactApply.hasDesiredArtifact())
        assertTrue(first.lifecycle.artifactApply.hasAppliedArtifact())
        assertEquals(
            first.lifecycle.artifactApply.desiredArtifact,
            first.lifecycle.artifactApply.appliedArtifact,
        )
        assertEquals("profile-1", first.lifecycle.profileId)
        assertFalse(first.runtime.nativeOwnerConfirmed)
        assertEquals(true, second.runtime.nativeOwnerConfirmed)
        assertEquals(true, first.runtime.hostRuntimeActive)
        assertEquals(false, second.runtime.hostRuntimeActive)
    }

    @Test
    fun `corrupt Authority hides every stale session and artifact field`() {
        val corrupt = AndroidCorruptTunnelSnapshot("a".repeat(64), 91)
        val authority = AndroidPlatformStateAuthorityPolicy.fromBootstrapEnvelope(
            AndroidPlatformStateEnvelope(
                hostStateVersion = VERSION,
                tunnelSession = null,
                corruptTunnelSnapshot = corrupt,
                preferences = AndroidPlatformPreferences("en", false, 2),
                permissionRequests = emptyList(),
                hostCommands = emptyMap(),
                dedupeFloorUnixMs = 1,
            ),
        )
        val status = AndroidControlV1ReadMapper.tunnelStatus(
            provider(authority, runtimeObservation(), nativeConfirmed = true).tunnelStatus(),
        )

        assertEquals(
            TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_FAILED,
            status.lifecycle.state,
        )
        assertEquals(corrupt.sha256, status.lifecycle.session.corrupt.sha256)
        assertEquals(corrupt.sizeBytes, status.lifecycle.session.corrupt.sizeBytes)
        assertFalse(status.lifecycle.session.hasSession())
        assertFalse(status.lifecycle.artifactApply.hasDesiredArtifact())
        assertFalse(status.lifecycle.artifactApply.hasAppliedArtifact())
    }

    @Test
    fun `missing durable preferences fails closed instead of reading SharedPreferences`() {
        val authority = stoppedAuthority().copy(preferences = null)
        val provider = provider(authority, runtimeObservation(), nativeConfirmed = true)

        val failure = assertThrows(AndroidControlV1ProviderDataException::class.java) {
            provider.loadUiPreferences()
        }

        assertEquals("load_ui_preferences.preferences", failure.field)
    }

    @Test
    fun `preferences and tunnel status share one cached lightweight Authority projection`() {
        val store = ReadOnlyStore(activeAuthority())
        val repository = AndroidPlatformStateRepository(store)
        val provider = AndroidRepositoryControlV1PlatformStateReadProviders(
            repository = repository,
            runtimeTunnelStatus = { runtimeObservation() },
            nativeRuntimeConfirmed = { true },
        )

        provider.loadUiPreferences()
        provider.tunnelStatus()
        provider.tunnelStatus()

        assertEquals(1, store.loadCount)
        assertEquals(
            repository.controlStateSnapshot(),
            repository.controlStateSnapshot(),
        )
    }

    private fun provider(
        authority: AndroidPlatformStateAuthority,
        runtime: AndroidTunnelRuntimeSnapshot,
        nativeConfirmed: Boolean,
    ) = AndroidRepositoryControlV1PlatformStateReadProviders(
        repository = AndroidPlatformStateRepository(ReadOnlyStore(authority)),
        runtimeTunnelStatus = { runtime },
        nativeRuntimeConfirmed = { nativeConfirmed },
    )

    private fun stoppedAuthority(): AndroidPlatformStateAuthority {
        val cursor = cursor("1", generation = 1, revision = 1)
        val session = AndroidTunnelSession(
            phase = AndroidTunnelSessionPhase.Stopped,
            ref = cursor.ref,
            revision = cursor.revision,
            config = null,
            configHash = null,
            profileID = null,
            smartRouting = null,
            clashPort = null,
            updatedAt = cursor.updatedUnixMs,
        )
        return AndroidPlatformStateAuthority(
            host = AndroidHostDurableAggregate(
                version = VERSION,
                commands = emptyMap(),
                effectHistories = emptyMap(),
                lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(null, null),
                artifactLifecycle = AndroidTunnelArtifactLifecycle.restoreStopped(cursor),
                tunnelPhase = AndroidTunnelSessionPhase.Stopped,
                dedupeFloorUnixMs = 1,
            ),
            tunnelSession = session,
            corruptTunnelSnapshot = null,
            preferences = AndroidPlatformPreferences("zh-CN", true, 7, true),
            permissionRequests = emptyList(),
            dedupeFloorUnixMs = 1,
        )
    }

    private fun activeAuthority(): AndroidPlatformStateAuthority {
        val cursor = cursor("2", generation = 2, revision = 3)
        val descriptor = descriptor()
        val session = AndroidTunnelSession(
            phase = AndroidTunnelSessionPhase.Active,
            ref = cursor.ref,
            revision = cursor.revision,
            config = "{}",
            configHash = descriptor.sha256,
            profileID = "profile-1",
            smartRouting = true,
            clashPort = 39_100,
            updatedAt = cursor.updatedUnixMs,
            runtimeApply = AndroidRuntimeApplyOutcome.applied(CORE_VERSION),
            configCoreStateVersion = CORE_VERSION,
        )
        return AndroidPlatformStateAuthority(
            host = AndroidHostDurableAggregate(
                version = VERSION,
                commands = emptyMap(),
                effectHistories = emptyMap(),
                lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(null, null),
                artifactLifecycle = AndroidTunnelArtifactLifecycle.restoreStable(
                    AndroidTunnelArtifactOwner(cursor, descriptor),
                ),
                tunnelPhase = AndroidTunnelSessionPhase.Active,
                dedupeFloorUnixMs = 1,
            ),
            tunnelSession = session,
            corruptTunnelSnapshot = null,
            preferences = AndroidPlatformPreferences("zh-CN", true, 7),
            permissionRequests = emptyList(),
            dedupeFloorUnixMs = 1,
        )
    }

    private fun descriptor() = AndroidTunnelArtifactDescriptor(
        content = AndroidTunnelArtifactContentIdentity(
            sha256 = "44136fa355b3678a1146ad16f7e8649e94fb4fc21fe77e8310c060f61caaff8a",
            sizeBytes = 2,
        ),
        provenance = AndroidTunnelArtifactProvenance(CORE_VERSION, smartRouting = true),
    )

    private fun cursor(digit: String, generation: Long, revision: Long) =
        AndroidTunnelSessionCursor(
            ref = AndroidTunnelSessionRef(digit.repeat(64), generation),
            revision = revision,
            updatedUnixMs = NOW,
        )

    private fun runtimeObservation(): AndroidTunnelRuntimeSnapshot = tunnelRuntimeFixture(
        hostRuntimeActive = true,
        ingressActive = true,
        controlEndpointActive = true,
        controlHost = "127.0.0.1",
        controlPort = 1,
        observedUnixMs = NOW,
    )

    private class ReadOnlyStore(
        private val authority: AndroidPlatformStateAuthority,
    ) : AndroidPlatformStateStore {
        var loadCount = 0

        override fun load(): AndroidPlatformStateAuthority {
            loadCount += 1
            return authority
        }

        override fun installIfAbsent(initial: AndroidPlatformStateAuthorityInstall): AndroidPlatformStateInstallResult =
            error("read-only test Store")

        override fun commit(candidate: AndroidPlatformStateAuthorityCommit): AndroidPlatformStateCommitResult =
            error("read-only test Store")

        override fun readArtifact(identity: AndroidTunnelArtifactContentIdentity): ByteArray? = null

        override fun commitPermissionResult(
            expectedHostStateVersion: AndroidHostStateVersion,
            requestCode: Int,
            expectedSessionRef: AndroidTunnelSessionRef,
            expectedRequestedUnixMs: Long,
            granted: Boolean,
        ): AndroidPlatformPermissionResultCommitResult = error("read-only test Store")

        override fun close() = Unit
    }

    private companion object {
        const val NOW = 1_735_689_600_000L
        val VERSION = AndroidHostStateVersion("h1:${"5".repeat(32)}", 4)
        val CORE_VERSION = AndroidCoreStateVersion("s1:${"6".repeat(32)}", 9)
    }
}
