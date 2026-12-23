package app.netpilot.android

import java.security.MessageDigest
import org.junit.Assert.assertEquals
import org.junit.Test

class AndroidPathProbeRuntimeAuthorityTest {
    @Test
    fun handoffDoesNotGrantManualOrStartupProbes() {
        val (authority, _, resources) = fixture()
        val offline = resources.copy(networkReady = false, networkHandoffPending = true)
        for (automatic in listOf(false, true)) {
            assertEquals(
                PathProbeRuntimeAccess("stopped", "", 0),
                durablePathProbeRuntimeAccess(authority, offline, startupCheck = automatic),
            )
        }
    }

    @Test
    fun `the same owner rejects automatic probes only when startup is disabled or the preference is absent`() {
        val (authority, _, resources) = fixture()
        val enabled = requireNotNull(authority.preferences)
        val disabled = authority.copy(preferences = enabled.copy(startupSelfTestDisabled = true))
        fun status(value: AndroidPlatformStateAuthority, automatic: Boolean) =
            durablePathProbeRuntimeAccess(value, resources, startupCheck = automatic).vpnStatus
        assertEquals("running", status(authority, true))
        assertEquals("stopped", status(disabled, true))
        assertEquals("running", status(disabled, false))
        assertEquals("stopped", status(authority.copy(preferences = null), true))
    }

    @Test
    fun `exact durable and complete native owner exposes running probe access`() {
        val fixture = fixture()

        assertEquals(
            PathProbeRuntimeAccess(
                "running",
                PROFILE_ID,
                CLASH_PORT,
                fixture.authority.tunnelSession?.ref,
                fixture.owner,
            ),
            durablePathProbeRuntimeAccess(fixture.authority, fixture.resources),
        )
    }

    @Test
    fun `missing partial or conflicting native evidence fails closed`() {
        val fixture = fixture()
        val unavailable = PathProbeRuntimeAccess("stopped", "", 0)

        assertEquals(unavailable, durablePathProbeRuntimeAccess(fixture.authority, null))
        assertEquals(
            unavailable,
            durablePathProbeRuntimeAccess(
                fixture.authority,
                fixture.resources.copy(runtimeMonitorActive = false),
            ),
        )
        val otherCursor = fixture.owner.sessionCursor.copy(
            ref = AndroidTunnelSessionRef("9".repeat(64), 2),
            revision = 1,
            updatedUnixMs = NOW + 1,
        )
        val otherOwner = fixture.owner.copy(sessionCursor = otherCursor)
        assertEquals(
            unavailable,
            durablePathProbeRuntimeAccess(
                fixture.authority,
                fixture.resources.copy(
                    declaredOwner = otherOwner,
                    commandOwner = otherCursor.ref,
                    monitorOwner = otherCursor.ref,
                    tunOwner = otherCursor.ref,
                ),
            ),
        )
    }

    private fun fixture(): Fixture {
        val coreVersion = AndroidCoreStateVersion("s1:${"1".repeat(32)}", 7)
        val cursor = AndroidTunnelSessionCursor(
            AndroidTunnelSessionRef("2".repeat(64), 3),
            revision = 5,
            updatedUnixMs = NOW,
        )
        val bytes = CONFIG.toByteArray()
        val descriptor = AndroidTunnelArtifactDescriptor(
            AndroidTunnelArtifactContentIdentity(sha256(bytes), bytes.size.toLong()),
            AndroidTunnelArtifactProvenance(coreVersion, smartRouting = true),
        )
        val owner = AndroidTunnelArtifactOwner(cursor, descriptor)
        val authority = AndroidPlatformStateAuthority(
            host = AndroidHostDurableAggregate(
                version = AndroidHostStateVersion("h1:${"3".repeat(32)}", 11),
                commands = emptyMap(),
                effectHistories = emptyMap(),
                lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(null, null),
                artifactLifecycle = AndroidTunnelArtifactLifecycle.restoreStable(owner),
                tunnelPhase = AndroidTunnelSessionPhase.Active,
                dedupeFloorUnixMs = 1,
                effectHistoryFloorUnixMs = 1,
            ),
            tunnelSession = AndroidTunnelSession(
                phase = AndroidTunnelSessionPhase.Active,
                ref = cursor.ref,
                revision = cursor.revision,
                config = CONFIG,
                configHash = descriptor.sha256,
                profileID = PROFILE_ID,
                smartRouting = true,
                clashPort = CLASH_PORT,
                updatedAt = cursor.updatedUnixMs,
                runtimeApply = AndroidRuntimeApplyOutcome.applied(coreVersion),
                configCoreStateVersion = coreVersion,
            ),
            corruptTunnelSnapshot = null,
            preferences = AndroidPlatformPreferences("en", true, 1),
            permissionRequests = emptyList(),
            dedupeFloorUnixMs = 1,
        )
        val resources = AndroidPlatformVpnServiceResourceEvidence(
            resourceRevision = 2,
            declaredOwner = owner,
            commandOwner = cursor.ref,
            monitorOwner = cursor.ref,
            tunOwner = cursor.ref,
            commandServerActive = true,
            runtimeMonitorActive = true,
            tunOpen = true,
            tunGeneration = 1L,
            networkMonitorRunning = true,
            networkReady = true,
        )
        return Fixture(authority, owner, resources)
    }

    private fun sha256(bytes: ByteArray): String = MessageDigest.getInstance("SHA-256")
        .digest(bytes)
        .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) }

    private data class Fixture(
        val authority: AndroidPlatformStateAuthority,
        val owner: AndroidTunnelArtifactOwner,
        val resources: AndroidPlatformVpnServiceResourceEvidence,
    )

    private companion object {
        const val NOW = 1_800_000_000_000L
        const val PROFILE_ID = "profile-path-probe"
        const val CLASH_PORT = 39_123
        const val CONFIG = "{}"
    }
}
