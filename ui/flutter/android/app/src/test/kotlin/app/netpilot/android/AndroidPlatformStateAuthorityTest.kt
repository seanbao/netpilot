package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Test

class AndroidPlatformStateAuthorityTest {
    @Test
    fun `stopped bootstrap becomes one empty Host aggregate and round trips its envelope view`() {
        val envelope = envelope(stopped())

        val authority = AndroidPlatformStateAuthorityPolicy.fromBootstrapEnvelope(envelope)

        assertEquals(envelope, authority.envelopeView())
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stopped, authority.host.artifactLifecycle.phase)
        assertEquals(emptyMap<String, AndroidHostCommandRecord>(), authority.host.commands)
        assertEquals(emptyMap<String, List<AndroidHostCommandEffect>>(), authority.host.effectHistories)
    }

    @Test
    fun `absent corrupt session becomes empty artifact lifecycle without inventing ownership`() {
        val envelope = envelope(null).copy(
            corruptTunnelSnapshot = AndroidCorruptTunnelSnapshot("a".repeat(64), 17),
        )

        val authority = AndroidPlatformStateAuthorityPolicy.fromBootstrapEnvelope(envelope)

        assertEquals(AndroidTunnelArtifactLifecycle.empty(), authority.host.artifactLifecycle)
        assertEquals(envelope.corruptTunnelSnapshot, authority.corruptTunnelSnapshot)
    }

    @Test
    fun `bootstrap rejects active state because process death erased exact native ownership proof`() {
        val active = stopped().copy(
            phase = AndroidTunnelSessionPhase.Active,
            config = "{}",
            configHash = "4f53cda18c2baa0c0354bb5f9a3ecbe5ed12ab4d8e3f3d149e8b6d26c4f7d1f1",
            configCoreStateVersion = CORE_VERSION,
            profileID = "profile-1",
            smartRouting = true,
            clashPort = 39_100,
            runtimeApply = AndroidRuntimeApplyOutcome.applied(CORE_VERSION),
        )

        assertThrows(AndroidPlatformStateAuthorityException::class.java) {
            AndroidPlatformStateAuthorityPolicy.fromBootstrapEnvelope(envelope(active))
        }
    }

    @Test
    fun `bootstrap rejects command history that has no durable effects and ownership projection`() {
        val command = command()
        val envelope = envelope(stopped()).copy(hostCommands = mapOf(command.ref.logicalID to command))

        assertThrows(AndroidPlatformStateAuthorityException::class.java) {
            AndroidPlatformStateAuthorityPolicy.fromBootstrapEnvelope(envelope)
        }
    }

    @Test
    fun `authority rejects session cursor that differs from artifact lifecycle`() {
        val base = AndroidPlatformStateAuthorityPolicy.fromBootstrapEnvelope(envelope(stopped()))

        assertThrows(AndroidPlatformStateAuthorityException::class.java) {
            base.copy(tunnelSession = stopped().copy(revision = 2))
        }
    }

    @Test
    fun `authority rejects corrupt evidence beside a live session`() {
        val owner = AndroidTunnelArtifactOwner(cursor(), descriptor())
        val active = activeSession()
        val host = AndroidHostDurableAggregate(
            version = VERSION,
            commands = emptyMap(),
            effectHistories = emptyMap(),
            lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(null, null),
            artifactLifecycle = AndroidTunnelArtifactLifecycle.restoreStable(owner),
            tunnelPhase = AndroidTunnelSessionPhase.Active,
        )

        assertThrows(AndroidPlatformStateAuthorityException::class.java) {
            AndroidPlatformStateAuthority(
                host = host,
                tunnelSession = active,
                corruptTunnelSnapshot = AndroidCorruptTunnelSnapshot("b".repeat(64), 2),
                preferences = preferences(),
                permissionRequests = emptyList(),
                dedupeFloorUnixMs = 1,
            )
        }
    }

    @Test
    fun `active authority binds bytes size hash provenance and smart routing`() {
        val owner = AndroidTunnelArtifactOwner(cursor(), descriptor())
        val authority = AndroidPlatformStateAuthority(
            host = AndroidHostDurableAggregate(
                version = VERSION,
                commands = emptyMap(),
                effectHistories = emptyMap(),
                lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(null, null),
                artifactLifecycle = AndroidTunnelArtifactLifecycle.restoreStable(owner),
                tunnelPhase = AndroidTunnelSessionPhase.Active,
                dedupeFloorUnixMs = 1,
            ),
            tunnelSession = activeSession(),
            corruptTunnelSnapshot = null,
            preferences = preferences(),
            permissionRequests = emptyList(),
            dedupeFloorUnixMs = 1,
        )

        assertEquals(descriptor(), authority.host.artifactLifecycle.applied?.artifact)
    }

    @Test
    fun `active authority rejects same hash provenance with wrong content size`() {
        val wrong = descriptor().copy(
            content = descriptor().content.copy(sizeBytes = 3),
        )
        val owner = AndroidTunnelArtifactOwner(cursor(), wrong)

        assertThrows(AndroidPlatformStateAuthorityException::class.java) {
            AndroidPlatformStateAuthority(
                host = AndroidHostDurableAggregate(
                    version = VERSION,
                    commands = emptyMap(),
                    effectHistories = emptyMap(),
                    lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(null, null),
                    artifactLifecycle = AndroidTunnelArtifactLifecycle.restoreStable(owner),
                    tunnelPhase = AndroidTunnelSessionPhase.Active,
                ),
                tunnelSession = activeSession(),
                corruptTunnelSnapshot = null,
                preferences = preferences(),
                permissionRequests = emptyList(),
                dedupeFloorUnixMs = 1,
            )
        }
    }

    @Test
    fun `stable authority rejects a session that still claims native apply is pending`() {
        val authority = activeAuthority()

        assertThrows(AndroidPlatformStateAuthorityException::class.java) {
            authority.copy(
                tunnelSession = requireNotNull(authority.tunnelSession).copy(
                    runtimeApply = AndroidRuntimeApplyOutcome.pending(CORE_VERSION),
                ),
            )
        }
    }

    @Test
    fun `artifact write owns bytes and requires exact identity`() {
        val source = byteArrayOf(0x7b, 0x7d)
        val write = AndroidPlatformArtifactContentWrite(descriptor().content, source)
        source[0] = 0

        assertEquals(byteArrayOf(0x7b, 0x7d).toList(), write.bytes().toList())
        assertThrows(AndroidPlatformStateAuthorityException::class.java) {
            AndroidPlatformArtifactContentWrite(
                descriptor().content.copy(sizeBytes = 3),
                byteArrayOf(0x7b, 0x7d),
            )
        }
    }

    @Test
    fun `install rejects unpinned or duplicate artifact content writes`() {
        val stopped = AndroidPlatformStateAuthorityPolicy.fromBootstrapEnvelope(envelope(stopped()))
        val write = AndroidPlatformArtifactContentWrite(
            descriptor().content,
            byteArrayOf(0x7b, 0x7d),
        )
        assertThrows(AndroidPlatformStateAuthorityException::class.java) {
            AndroidPlatformStateAuthorityInstall(stopped, listOf(write))
        }

        val active = activeAuthority()
        assertThrows(AndroidPlatformStateAuthorityException::class.java) {
            AndroidPlatformStateAuthorityInstall(active, listOf(write, write))
        }
    }

    @Test
    fun `commit binds one Host generation and the exact prior artifact fence`() {
        val current = activeAuthority()
        val nextHost = current.host.copy(
            version = AndroidHostStateVersion(VERSION.lineage, VERSION.generation + 1),
        )
        val next = current.copy(host = nextHost)
        val write = AndroidPlatformArtifactContentWrite(
            descriptor().content,
            byteArrayOf(0x7b, 0x7d),
        )

        AndroidPlatformStateAuthorityCommit(
            expectedHostStateVersion = VERSION,
            expectedArtifactFence = AndroidTunnelArtifactLifecycle.ownerFence(
                current.host.artifactLifecycle,
            ),
            authority = next,
            artifactWrites = listOf(write),
        )
        assertThrows(AndroidPlatformStateAuthorityException::class.java) {
            AndroidPlatformStateAuthorityCommit(
                expectedHostStateVersion = AndroidHostStateVersion(VERSION.lineage, 9),
                expectedArtifactFence = AndroidTunnelArtifactLifecycle.ownerFence(
                    current.host.artifactLifecycle,
                ),
                authority = next,
                artifactWrites = listOf(write),
            )
        }
    }

    @Test
    fun `stopped session may atomically pin a prepared artifact before cursor dispatch`() {
        val current = AndroidPlatformStateAuthorityPolicy.fromBootstrapEnvelope(envelope(stopped()))
        val prepared = AndroidTunnelArtifactLifecycle.prepareStart(
            current.host.artifactLifecycle,
            descriptor(),
        )
        val next = current.copy(
            host = current.host.copy(
                version = AndroidHostStateVersion(VERSION.lineage, VERSION.generation + 1),
                artifactLifecycle = prepared,
            ),
        )
        val write = AndroidPlatformArtifactContentWrite(
            descriptor().content,
            byteArrayOf(0x7b, 0x7d),
        )

        AndroidPlatformStateAuthorityCommit(
            expectedHostStateVersion = VERSION,
            expectedArtifactFence = AndroidTunnelArtifactLifecycle.ownerFence(
                current.host.artifactLifecycle,
            ),
            authority = next,
            artifactWrites = listOf(write),
        )
    }

    @Test
    fun `pending permission binds one Start owner framework effect and desired artifact`() {
        val authority = pendingAuthority()

        assertEquals(AndroidTunnelSessionPhase.PendingPermission, authority.tunnelSession?.phase)
        assertEquals(
            AndroidTunnelArtifactLifecyclePhase.Prepared,
            authority.host.artifactLifecycle.phase,
        )
        assertEquals(
            descriptor(),
            authority.host.effectHistories.values.single().single().desiredArtifact,
        )
        assertEquals(
            descriptor(),
            authority.controlStateSnapshot().artifactLifecycle.preparedArtifact,
        )
    }

    @Test
    fun `permission callback result cannot appear before the framework effect is claimed`() {
        val authority = pendingAuthority()
        val request = authority.permissionRequests.single()

        assertThrows(AndroidPlatformStateAuthorityException::class.java) {
            authority.copy(
                permissionRequests = listOf(request.copy(resultGranted = true)),
            )
        }
    }

    @Test
    fun `pending permission rejects runtime state that already claims native application`() {
        val authority = pendingAuthority()

        assertThrows(AndroidPlatformStateAuthorityException::class.java) {
            authority.copy(
                tunnelSession = requireNotNull(authority.tunnelSession).copy(
                    runtimeApply = AndroidRuntimeApplyOutcome.applied(CORE_VERSION),
                ),
            )
        }
    }

    private fun envelope(session: AndroidTunnelSession?) = AndroidPlatformStateEnvelope(
        hostStateVersion = VERSION,
        tunnelSession = session,
        preferences = preferences(),
        permissionRequests = emptyList(),
        hostCommands = emptyMap(),
        dedupeFloorUnixMs = 1,
    )

    private fun preferences() = AndroidPlatformPreferences("zh", true, 1)

    private fun stopped() = AndroidTunnelSession(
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

    private fun cursor() = AndroidTunnelSessionCursor(
        AndroidTunnelSessionRef("2".repeat(64), 2),
        revision = 3,
        updatedUnixMs = NOW,
    )

    private fun descriptor() = AndroidTunnelArtifactDescriptor(
        content = AndroidTunnelArtifactContentIdentity(
            "44136fa355b3678a1146ad16f7e8649e94fb4fc21fe77e8310c060f61caaff8a",
            2,
        ),
        provenance = AndroidTunnelArtifactProvenance(CORE_VERSION, smartRouting = true),
    )

    private fun activeSession() = AndroidTunnelSession(
        phase = AndroidTunnelSessionPhase.Active,
        ref = cursor().ref,
        revision = cursor().revision,
        config = "{}",
        configHash = descriptor().sha256,
        configCoreStateVersion = CORE_VERSION,
        profileID = "profile-1",
        smartRouting = true,
        clashPort = 39_100,
        updatedAt = cursor().updatedUnixMs,
        runtimeApply = AndroidRuntimeApplyOutcome.applied(CORE_VERSION),
    )

    private fun activeAuthority(): AndroidPlatformStateAuthority {
        val owner = AndroidTunnelArtifactOwner(cursor(), descriptor())
        return AndroidPlatformStateAuthority(
            host = AndroidHostDurableAggregate(
                version = VERSION,
                commands = emptyMap(),
                effectHistories = emptyMap(),
                lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(null, null),
                artifactLifecycle = AndroidTunnelArtifactLifecycle.restoreStable(owner),
                tunnelPhase = AndroidTunnelSessionPhase.Active,
                dedupeFloorUnixMs = 1,
            ),
            tunnelSession = activeSession(),
            corruptTunnelSnapshot = null,
            preferences = preferences(),
            permissionRequests = emptyList(),
            dedupeFloorUnixMs = 1,
        )
    }

    private fun pendingAuthority(): AndroidPlatformStateAuthority {
        val session = activeSession().copy(
            phase = AndroidTunnelSessionPhase.PendingPermission,
            runtimeApply = AndroidRuntimeApplyOutcome.pending(CORE_VERSION),
        )
        val sessionCursor = AndroidTunnelSessionCursor(session.ref, session.revision, session.updatedAt)
        val ref = AndroidHostCommandRef(
            logicalID = "m1:${NOW - 1_000}:${NOW + 60_000}:${"7".repeat(32)}",
            operation = AndroidHostCommandOperation.StartTunnel,
            payloadFingerprint =
                "sha256:44136fa355b3678a1146ad16f7e8649e94fb4fc21fe77e8310c060f61caaff8a",
            createdUnixMs = NOW - 1_000,
            expiresUnixMs = NOW + 60_000,
        )
        val command = AndroidHostCommandRecord(
            ref = ref,
            canonicalPayload = "{}",
            phase = AndroidHostCommandPhase.WaitingExternal,
            state = AndroidHostCommandState.Running,
            createdUnixMs = ref.createdUnixMs,
            updatedUnixMs = NOW,
            terminalUnixMs = null,
            targetSession = sessionCursor,
        )
        val effect = AndroidHostCommandEffectPolicy.ready(
            effectID = "e1:${"9".repeat(32)}",
            commandRef = ref,
            kind = AndroidHostCommandEffectKind.RequestVpnPermission,
            desiredSession = sessionCursor,
            desiredArtifact = descriptor(),
            nowUnixMs = NOW,
        )
        val lifecycle = AndroidTunnelArtifactLifecycle.prepareStart(
            AndroidTunnelArtifactLifecycle.empty(),
            descriptor(),
        )
        return AndroidPlatformStateAuthority(
            host = AndroidHostDurableAggregate(
                version = VERSION,
                commands = mapOf(ref.logicalID to command),
                effectHistories = mapOf(ref.logicalID to listOf(effect)),
                lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(
                    AndroidHostLifecycleOwner(command, listOf(effect)),
                    null,
                ),
                artifactLifecycle = lifecycle,
                tunnelPhase = AndroidTunnelSessionPhase.PendingPermission,
                dedupeFloorUnixMs = 1,
            ),
            tunnelSession = session,
            corruptTunnelSnapshot = null,
            preferences = preferences(),
            permissionRequests = listOf(
                AndroidVpnPermissionRequestRegistration(
                    requestCode = 0x5001,
                    ref = session.ref,
                    resultGranted = null,
                    requestedAt = NOW + 1,
                ),
            ),
            dedupeFloorUnixMs = 1,
        )
    }

    private fun command(): AndroidHostCommandRecord {
        val ref = AndroidHostCommandRef(
            logicalID = "m1:${NOW - 1_000}:${NOW + 60_000}:${"3".repeat(32)}",
            operation = AndroidHostCommandOperation.StopTunnel,
            payloadFingerprint = "sha256:${"4".repeat(64)}",
            createdUnixMs = NOW - 1_000,
            expiresUnixMs = NOW + 60_000,
        )
        return AndroidHostCommandRecord(
            ref = ref,
            canonicalPayload = "{}",
            phase = AndroidHostCommandPhase.Preparing,
            state = AndroidHostCommandState.Running,
            createdUnixMs = ref.createdUnixMs,
            updatedUnixMs = ref.createdUnixMs,
            terminalUnixMs = null,
            targetSession = cursor(),
        )
    }

    private companion object {
        const val NOW = 1_735_689_600_000L
        val VERSION = AndroidHostStateVersion("h1:${"5".repeat(32)}", 1)
        val CORE_VERSION = AndroidCoreStateVersion("s1:${"6".repeat(32)}", 9)
    }
}
