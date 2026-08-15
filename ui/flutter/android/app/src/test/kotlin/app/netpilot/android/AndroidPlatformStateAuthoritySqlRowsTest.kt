package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Test

class AndroidPlatformStateAuthoritySqlRowsTest {
    @Test
    fun `stopped authority round trips all three normalized projections`() {
        val authority = stoppedAuthority()

        val rows = AndroidPlatformStateAuthoritySqlRowCodec.encode(authority)

        assertEquals(authority, AndroidPlatformStateAuthoritySqlRowCodec.decode(rows))
        assertEquals(1, rows.host.lifecycleOwnership.size)
        assertEquals(0, rows.artifactLifecycle.descriptorPins.size)
    }

    @Test
    fun `Host command and effect floors round trip through platform meta`() {
        val commandFloor = NOW - 100
        val effectFloor = NOW - 90
        val current = stoppedAuthority()
        val authority = current.copy(
            host = current.host.copy(
                dedupeFloorUnixMs = commandFloor,
                effectHistoryFloorUnixMs = effectFloor,
            ),
            dedupeFloorUnixMs = commandFloor,
        )

        val rows = AndroidPlatformStateAuthoritySqlRowCodec.encode(authority)
        val restored = AndroidPlatformStateAuthoritySqlRowCodec.decode(rows)

        assertEquals(commandFloor, rows.base.meta.dedupeFloorUnixMs)
        assertEquals(effectFloor, rows.base.meta.effectHistoryFloorUnixMs)
        assertEquals(commandFloor, restored.host.dedupeFloorUnixMs)
        assertEquals(effectFloor, restored.host.effectHistoryFloorUnixMs)
        assertEquals(authority, restored)
    }

    @Test
    fun `active authority keeps exact applied descriptor and desired config bytes`() {
        val authority = activeAuthority()

        val rows = AndroidPlatformStateAuthoritySqlRowCodec.encode(authority)
        val restored = AndroidPlatformStateAuthoritySqlRowCodec.decode(rows)

        assertEquals(DESCRIPTOR.sha256, rows.base.session?.appliedArtifactSha256)
        assertEquals("{}", restored.tunnelSession?.config)
        assertEquals(DESCRIPTOR, restored.host.artifactLifecycle.applied?.artifact)
    }

    @Test
    fun `prepared stopped authority persists descriptor pin before native cursor dispatch`() {
        val current = stoppedAuthority()
        val prepared = AndroidTunnelArtifactLifecycle.prepareStart(
            current.host.artifactLifecycle,
            DESCRIPTOR,
        )
        val authority = current.copy(
            host = current.host.copy(artifactLifecycle = prepared),
        )

        val rows = AndroidPlatformStateAuthoritySqlRowCodec.encode(authority)
        val restored = AndroidPlatformStateAuthoritySqlRowCodec.decode(rows)

        assertEquals(1, rows.artifactLifecycle.descriptorPins.size)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Prepared, restored.host.artifactLifecycle.phase)
    }

    @Test
    fun `generic Host command and effect history round trip without lifecycle ownership`() {
        val current = stoppedAuthority()
        val command = genericCommand()
        val candidate = AndroidHostDurableAggregatePolicy.reserveAndEnqueue(
            aggregate = current.host,
            command = command,
            firstEffect = AndroidHostDurableEffectSpec(
                effectID = "e1:${"8".repeat(32)}",
                kind = AndroidHostCommandEffectKind.PublishNotification,
            ),
            nowUnixMs = NOW,
        )
        val authority = current.copy(host = candidate.next)

        val rows = AndroidPlatformStateAuthoritySqlRowCodec.encode(authority)
        val restored = AndroidPlatformStateAuthoritySqlRowCodec.decode(rows)

        assertEquals(1, rows.host.effects.size)
        assertEquals(command.ref.logicalID, rows.host.effects.single().command.logicalID)
        assertEquals(command, restored.host.commands.getValue(command.ref.logicalID))
        assertEquals(1, restored.host.effectHistories.getValue(command.ref.logicalID).size)
        assertEquals(null, restored.host.lifecycleOwnership.executionOwner)
    }

    @Test
    fun `decode rejects lifecycle pin omission before constructing authority`() {
        val current = stoppedAuthority()
        val authority = current.copy(
            host = current.host.copy(
                artifactLifecycle = AndroidTunnelArtifactLifecycle.prepareStart(
                    current.host.artifactLifecycle,
                    DESCRIPTOR,
                ),
            ),
        )
        val rows = AndroidPlatformStateAuthoritySqlRowCodec.encode(authority)
        val forged = rows.copy(
            artifactLifecycle = AndroidTunnelArtifactLifecycleSqlRows(
                rows.artifactLifecycle.state,
                emptyList(),
            ),
        )

        assertThrows(AndroidPlatformStateAuthoritySqlRowsException::class.java) {
            AndroidPlatformStateAuthoritySqlRowCodec.decode(forged)
        }
    }

    @Test
    fun `decode rejects applied session pin that differs from lifecycle`() {
        val rows = AndroidPlatformStateAuthoritySqlRowCodec.encode(activeAuthority())
        val forged = rows.copy(
            base = rows.base.copy(
                session = requireNotNull(rows.base.session).copy(
                    appliedArtifactSha256 = "9".repeat(64),
                ),
            ),
        )

        assertThrows(AndroidPlatformStateAuthoritySqlRowsException::class.java) {
            AndroidPlatformStateAuthoritySqlRowCodec.decode(forged)
        }
    }

    private fun stoppedAuthority(): AndroidPlatformStateAuthority =
        AndroidPlatformStateAuthorityPolicy.fromBootstrapEnvelope(
            AndroidPlatformStateEnvelope(
                hostStateVersion = VERSION,
                tunnelSession = stoppedSession(),
                preferences = AndroidPlatformPreferences("zh", true, 1),
                permissionRequests = emptyList(),
                hostCommands = emptyMap(),
                dedupeFloorUnixMs = 1,
            ),
        )

    private fun activeAuthority(): AndroidPlatformStateAuthority {
        val session = AndroidTunnelSession(
            phase = AndroidTunnelSessionPhase.Active,
            ref = ACTIVE_CURSOR.ref,
            revision = ACTIVE_CURSOR.revision,
            config = "{}",
            configHash = DESCRIPTOR.sha256,
            profileID = "profile-1",
            smartRouting = DESCRIPTOR.smartRouting,
            clashPort = 39_100,
            updatedAt = ACTIVE_CURSOR.updatedUnixMs,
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
                    AndroidTunnelArtifactOwner(ACTIVE_CURSOR, DESCRIPTOR),
                ),
                tunnelPhase = AndroidTunnelSessionPhase.Active,
                dedupeFloorUnixMs = 1,
            ),
            tunnelSession = session,
            corruptTunnelSnapshot = null,
            preferences = AndroidPlatformPreferences("zh", true, 1),
            permissionRequests = emptyList(),
            dedupeFloorUnixMs = 1,
        )
    }

    private fun stoppedSession() = AndroidTunnelSession(
        phase = AndroidTunnelSessionPhase.Stopped,
        ref = AndroidTunnelSessionRef("1".repeat(64), 1),
        revision = 1,
        config = null,
        configHash = null,
        profileID = null,
        smartRouting = null,
        clashPort = null,
        updatedAt = NOW,
    )

    private fun genericCommand(): AndroidHostCommandRecord {
        val ref = AndroidHostCommandRef(
            logicalID = "m1:${NOW - 1}:${NOW + 60_000}:${"7".repeat(32)}",
            operation = AndroidHostCommandOperation.UpdateUiPreferences,
            payloadFingerprint = EMPTY_OBJECT_FINGERPRINT,
            createdUnixMs = NOW - 1,
            expiresUnixMs = NOW + 60_000,
        )
        return AndroidHostCommandRecord(
            ref = ref,
            canonicalPayload = "{}",
            phase = AndroidHostCommandPhase.Dispatched,
            state = AndroidHostCommandState.Running,
            createdUnixMs = ref.createdUnixMs,
            updatedUnixMs = NOW,
            terminalUnixMs = null,
        )
    }

    private companion object {
        const val NOW = 1_735_689_600_000L
        val VERSION = AndroidHostStateVersion("h1:${"2".repeat(32)}", 1)
        val CORE_VERSION = AndroidCoreStateVersion("s1:${"3".repeat(32)}", 4)
        val ACTIVE_CURSOR = AndroidTunnelSessionCursor(
            AndroidTunnelSessionRef("4".repeat(64), 5),
            revision = 6,
            updatedUnixMs = NOW,
        )
        val DESCRIPTOR = AndroidTunnelArtifactDescriptor(
            AndroidTunnelArtifactContentIdentity(
                "44136fa355b3678a1146ad16f7e8649e94fb4fc21fe77e8310c060f61caaff8a",
                2,
            ),
            AndroidTunnelArtifactProvenance(CORE_VERSION, smartRouting = true),
        )
        const val EMPTY_OBJECT_FINGERPRINT =
            "sha256:44136fa355b3678a1146ad16f7e8649e94fb4fc21fe77e8310c060f61caaff8a"
    }
}
