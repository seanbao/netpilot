package app.netpilot.android

import java.nio.charset.StandardCharsets
import java.security.MessageDigest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertSame
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidPlatformStopAuthorityTransitionPolicyTest {
    @Test
    fun `active Stop atomically publishes its stopped fence and first native cleanup effect`() {
        val initial = activeAuthority()
        val command = stopCommand(ACTIVE_CURSOR)

        val transition = policy.reserveActiveStop(
            current = initial,
            command = command,
            stopEffectID = STOP_EFFECT_ID,
            stoppedCursor = STOPPED_CURSOR,
            nowUnixMs = NOW,
        )
        val commit = transition.commit()
        val next = commit.transaction.authority
        val durable = next.command()
        val effect = next.effect()

        assertEquals(initial.host.version, commit.transaction.expectedHostStateVersion)
        assertEquals(
            AndroidTunnelArtifactLifecycle.ownerFence(initial.host.artifactLifecycle),
            commit.transaction.expectedArtifactFence,
        )
        assertEquals(version(2), next.host.version)
        assertEquals(AndroidTunnelSessionPhase.Stopped, next.tunnelSession?.phase)
        assertEquals(STOPPED_CURSOR, next.tunnelSession?.cursor())
        assertNull(next.tunnelSession?.config)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stopping, next.host.artifactLifecycle.phase)
        assertEquals(STOPPED_CURSOR, next.host.artifactLifecycle.durableCursor)
        assertEquals(setOf(ACTIVE_OWNER), next.host.artifactLifecycle.cleanupOwners)
        assertEquals(AndroidHostCommandPhase.Dispatched, durable.phase)
        assertEquals(AndroidHostCommandState.Running, durable.state)
        assertEquals(ACTIVE_CURSOR, durable.targetSession)
        assertEquals(AndroidHostCommandEffectState.Ready, effect.state)
        assertEquals(AndroidHostCommandEffectKind.StopNativeTunnel, effect.kind)
        assertEquals(ACTIVE_CURSOR, effect.targetSession)
        assertEquals(STOPPED_CURSOR, effect.desiredSession)
        assertEquals(ACTIVE_DESCRIPTOR, effect.appliedArtifact)
        assertEquals(ACTIVE_CURSOR, effect.cleanupTarget)
        assertEquals(command.ref, next.host.lifecycleOwnership.executionOwner?.command?.ref)
        assertEquals(STOP_EFFECT_ID, commit.postCommitWork?.effectID)
        assertEquals(next.host.version, commit.postCommitWork?.committedHostStateVersion)
        assertTrue(commit.transaction.artifactWrites.isEmpty())
        assertEquals(
            AndroidPlatformStateAppendAdmission(command.ref.logicalID),
            AndroidPlatformStateAppendAdmissionPolicy.classify(initial, commit.transaction),
        )

        val replay = policy.reserveActiveStop(
            current = next,
            command = command,
            stopEffectID = STOP_EFFECT_ID,
            stoppedCursor = STOPPED_CURSOR,
            nowUnixMs = NOW + 1,
        )
        assertSame(next, (replay as AndroidPlatformStateAuthorityTransition.Replay).authority)
    }

    @Test
    fun `already stopped Stop writes a terminal receipt without native work and replays`() {
        val initial = stoppedAuthority()
        val command = stopCommand(STOPPED_CURSOR)

        val transition = policy.completeAlreadyStoppedStop(
            current = initial,
            command = command,
            nowUnixMs = NOW,
        )
        val commit = transition.commit()
        val next = commit.transaction.authority
        val durable = next.command()

        assertEquals(version(2), next.host.version)
        assertEquals(AndroidHostCommandPhase.Settled, durable.phase)
        assertEquals(AndroidHostCommandState.Committed, durable.state)
        assertEquals("{}", durable.resultJSON)
        assertEquals(emptyList<AndroidHostCommandEffect>(), next.host.effectHistories.getValue(command.ref.logicalID))
        assertEquals(initial.tunnelSession, next.tunnelSession)
        assertEquals(initial.host.artifactLifecycle, next.host.artifactLifecycle)
        assertNull(next.host.lifecycleOwnership.executionOwner)
        assertNull(commit.postCommitWork)
        assertEquals(
            AndroidPlatformStateAppendAdmission(command.ref.logicalID),
            AndroidPlatformStateAppendAdmissionPolicy.classify(initial, commit.transaction),
        )

        val replay = policy.completeAlreadyStoppedStop(
            current = next,
            command = command,
            nowUnixMs = NOW + 1,
        )
        assertSame(next, (replay as AndroidPlatformStateAuthorityTransition.Replay).authority)
    }

    @Test
    fun `native Stop success releases cleanup and commits command in one Authority CAS`() {
        val reserved = policy.reserveActiveStop(
            current = activeAuthority(),
            command = stopCommand(ACTIVE_CURSOR),
            stopEffectID = STOP_EFFECT_ID,
            stoppedCursor = STOPPED_CURSOR,
            nowUnixMs = NOW,
        ).commit().transaction.authority
        val commandFence = reserved.command()
        val claimed = claim(reserved, NOW + 1)
        val proof = AndroidHostCommandEffectProof(
            proofID = PROOF_ID,
            claim = claimed.claim,
            outcome = AndroidHostCommandEffectProofOutcome.Succeeded,
            observedUnixMs = NOW + 2,
            cleanupTarget = ACTIVE_CURSOR,
            externalWitnessID = "native:stop-cleanup",
        )

        val transition = policy.completeNativeStopSuccess(
            current = claimed.authority,
            proof = proof,
            commandFence = commandFence,
            nowUnixMs = NOW + 3,
        )
        val commit = transition.commit()
        val stopped = commit.transaction.authority

        assertEquals(version(3), commit.transaction.expectedHostStateVersion)
        assertEquals(version(4), stopped.host.version)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stopped, stopped.host.artifactLifecycle.phase)
        assertEquals(STOPPED_CURSOR, stopped.host.artifactLifecycle.durableCursor)
        assertTrue(stopped.host.artifactLifecycle.cleanupOwners.isEmpty())
        assertEquals(AndroidHostCommandEffectState.Succeeded, stopped.effect().state)
        assertEquals(AndroidHostCommandPhase.Settled, stopped.command().phase)
        assertEquals(AndroidHostCommandState.Committed, stopped.command().state)
        assertEquals("{}", stopped.command().resultJSON)
        assertNull(stopped.host.lifecycleOwnership.executionOwner)
        assertEquals(STOPPED_CURSOR, stopped.tunnelSession?.cursor())
        assertNull(commit.postCommitWork)

        val replay = policy.completeNativeStopSuccess(
            current = stopped,
            proof = proof,
            commandFence = commandFence,
            nowUnixMs = NOW + 4,
        )
        assertSame(stopped, (replay as AndroidPlatformStateAuthorityTransition.Replay).authority)
    }

    @Test
    fun `unknown native Stop success closes cleanup command and ownership in one Authority CAS`() {
        val reserved = policy.reserveActiveStop(
            current = activeAuthority(),
            command = stopCommand(ACTIVE_CURSOR),
            stopEffectID = STOP_EFFECT_ID,
            stoppedCursor = STOPPED_CURSOR,
            nowUnixMs = NOW,
        ).commit().transaction.authority
        val commandFence = reserved.command()
        val claimed = claim(reserved, NOW + 1)
        val unknown = AndroidHostDurableAggregatePolicy.expireEffectToUnknown(
            aggregate = claimed.authority.host,
            effectID = STOP_EFFECT_ID,
            proof = AndroidHostCommandEffectProof(
                proofID = "p1:${"d".repeat(32)}",
                claim = claimed.claim,
                outcome = AndroidHostCommandEffectProofOutcome.Unknown,
                observedUnixMs = NOW + 1_001,
                externalWitnessID = "native:stop-lease-expired",
                detail = "native Stop worker lease elapsed",
            ),
            nowUnixMs = NOW + 1_001,
        ).next.let { claimed.authority.copy(host = it) }
        val proof = AndroidHostCommandEffectProof(
            proofID = PROOF_ID,
            claim = claimed.claim,
            outcome = AndroidHostCommandEffectProofOutcome.Succeeded,
            observedUnixMs = NOW + 1_002,
            cleanupTarget = ACTIVE_CURSOR,
            externalWitnessID = "native:stop-owner-absent",
        )

        val transition = policy.completeNativeStopSuccess(
            current = unknown,
            proof = proof,
            commandFence = commandFence,
            nowUnixMs = NOW + 1_003,
        )
        val commit = transition.commit()
        val stopped = commit.transaction.authority

        assertEquals(version(4), commit.transaction.expectedHostStateVersion)
        assertEquals(version(5), stopped.host.version)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stopped, stopped.host.artifactLifecycle.phase)
        assertEquals(STOPPED_CURSOR, stopped.host.artifactLifecycle.durableCursor)
        assertTrue(stopped.host.artifactLifecycle.cleanupOwners.isEmpty())
        assertEquals(AndroidHostCommandEffectState.Succeeded, stopped.effect().state)
        assertEquals(AndroidHostCommandPhase.Settled, stopped.command().phase)
        assertEquals(AndroidHostCommandState.Committed, stopped.command().state)
        assertEquals("{}", stopped.command().resultJSON)
        assertNull(stopped.host.lifecycleOwnership.executionOwner)
        assertEquals(STOPPED_CURSOR, stopped.tunnelSession?.cursor())
        assertNull(commit.postCommitWork)

        val replay = policy.completeNativeStopSuccess(
            current = stopped,
            proof = proof,
            commandFence = commandFence,
            nowUnixMs = NOW + 1_004,
        )
        assertSame(stopped, (replay as AndroidPlatformStateAuthorityTransition.Replay).authority)
    }

    @Test
    fun `active Stop rejects a stopped cursor that skips the exact replacement generation`() {
        val skipped = STOPPED_CURSOR.copy(
            ref = STOPPED_CURSOR.ref.copy(generation = ACTIVE_CURSOR.ref.generation + 2),
        )

        assertThrows(IllegalStateException::class.java) {
            policy.reserveActiveStop(
                current = activeAuthority(),
                command = stopCommand(ACTIVE_CURSOR),
                stopEffectID = STOP_EFFECT_ID,
                stoppedCursor = skipped,
                nowUnixMs = NOW,
            )
        }
    }

    private fun claim(
        authority: AndroidPlatformStateAuthority,
        nowUnixMs: Long,
    ): ClaimedScenario {
        val candidate = AndroidHostDurableAggregatePolicy.claimEffect(
            aggregate = authority.host,
            effectID = STOP_EFFECT_ID,
            leaseOwner = "stop-test-worker",
            leaseUntilUnixMs = nowUnixMs + 1_000,
            nowUnixMs = nowUnixMs,
        )
        return ClaimedScenario(
            authority = authority.copy(host = candidate.next),
            claim = requireNotNull(candidate.claim),
        )
    }

    private fun activeAuthority(): AndroidPlatformStateAuthority {
        val session = AndroidTunnelSession(
            phase = AndroidTunnelSessionPhase.Active,
            ref = ACTIVE_CURSOR.ref,
            revision = ACTIVE_CURSOR.revision,
            config = ACTIVE_CONFIG,
            configHash = ACTIVE_DESCRIPTOR.sha256,
            profileID = "profile-stop",
            smartRouting = ACTIVE_DESCRIPTOR.smartRouting,
            clashPort = 7890,
            updatedAt = ACTIVE_CURSOR.updatedUnixMs,
            runtimeApply = AndroidRuntimeApplyOutcome.applied(CORE_VERSION),
            configCoreStateVersion = CORE_VERSION,
        )
        return AndroidPlatformStateAuthority(
            host = AndroidHostDurableAggregate(
                version = version(1),
                commands = emptyMap(),
                effectHistories = emptyMap(),
                lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(null, null),
                artifactLifecycle = AndroidTunnelArtifactLifecycle.restoreStable(ACTIVE_OWNER),
                tunnelPhase = AndroidTunnelSessionPhase.Active,
            ),
            tunnelSession = session,
            corruptTunnelSnapshot = null,
            preferences = AndroidPlatformPreferences("zh-CN", false, 3),
            permissionRequests = emptyList(),
            dedupeFloorUnixMs = 0,
        )
    }

    private fun stoppedAuthority(): AndroidPlatformStateAuthority {
        val session = AndroidTunnelSession(
            phase = AndroidTunnelSessionPhase.Stopped,
            ref = STOPPED_CURSOR.ref,
            revision = STOPPED_CURSOR.revision,
            config = null,
            configHash = null,
            profileID = null,
            smartRouting = null,
            clashPort = null,
            updatedAt = STOPPED_CURSOR.updatedUnixMs,
            runtimeApply = AndroidRuntimeApplyOutcome.notRequired(CORE_VERSION),
            configCoreStateVersion = null,
        )
        return AndroidPlatformStateAuthorityPolicy.fromBootstrapEnvelope(
            AndroidPlatformStateEnvelope(
                hostStateVersion = version(1),
                tunnelSession = session,
                preferences = AndroidPlatformPreferences("zh-CN", false, 3),
                permissionRequests = emptyList(),
                hostCommands = emptyMap(),
                dedupeFloorUnixMs = 0,
            ),
        )
    }

    private fun stopCommand(target: AndroidTunnelSessionCursor): AndroidHostCommandRecord {
        val ref = AndroidHostCommandRef(
            logicalID = "m1:${NOW - 1_000}:${NOW + 60_000}:${"1".repeat(32)}",
            operation = AndroidHostCommandOperation.StopTunnel,
            payloadFingerprint = "sha256:${sha256(STOP_PAYLOAD.toByteArray())}",
            createdUnixMs = NOW - 1_000,
            expiresUnixMs = NOW + 60_000,
        )
        return AndroidHostCommandRecord(
            ref = ref,
            canonicalPayload = STOP_PAYLOAD,
            phase = AndroidHostCommandPhase.Preparing,
            state = AndroidHostCommandState.Running,
            createdUnixMs = ref.createdUnixMs,
            updatedUnixMs = ref.createdUnixMs,
            terminalUnixMs = null,
            targetSession = target,
        )
    }

    private fun AndroidPlatformStateAuthorityTransition.commit() =
        this as AndroidPlatformStateAuthorityTransition.Commit

    private fun AndroidPlatformStateAuthority.command() = host.commands.values.single()

    private fun AndroidPlatformStateAuthority.effect() = host.effectHistories.values.flatten().single()

    private fun AndroidTunnelSession.cursor() = AndroidTunnelSessionCursor(ref, revision, updatedAt)

    private fun version(generation: Long) = AndroidHostStateVersion(HOST_LINEAGE, generation)

    private fun sha256(bytes: ByteArray): String = MessageDigest.getInstance("SHA-256")
        .digest(bytes)
        .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) }

    private data class ClaimedScenario(
        val authority: AndroidPlatformStateAuthority,
        val claim: AndroidHostCommandEffectClaim,
    )

    private companion object {
        val policy = AndroidPlatformStopAuthorityTransitionPolicy
        const val NOW = 3_000_000L
        const val HOST_LINEAGE = "h1:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
        const val ACTIVE_CONFIG = "{\"mode\":\"rule\"}"
        const val STOP_PAYLOAD = "{}"
        const val STOP_EFFECT_ID = "e1:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
        const val PROOF_ID = "p1:cccccccccccccccccccccccccccccccc"
        val CORE_VERSION = AndroidCoreStateVersion("s1:dddddddddddddddddddddddddddddddd", 5)
        val ACTIVE_CURSOR = AndroidTunnelSessionCursor(
            ref = AndroidTunnelSessionRef("1".repeat(64), 7),
            revision = 3,
            updatedUnixMs = NOW - 100,
        )
        val STOPPED_CURSOR = AndroidTunnelSessionCursor(
            ref = AndroidTunnelSessionRef("2".repeat(64), 8),
            revision = 1,
            updatedUnixMs = NOW - 10,
        )
        val ACTIVE_DESCRIPTOR = ACTIVE_CONFIG.toByteArray(StandardCharsets.UTF_8).let { bytes ->
            AndroidTunnelArtifactDescriptor(
                content = AndroidTunnelArtifactContentIdentity(
                    sha256 = MessageDigest.getInstance("SHA-256")
                        .digest(bytes)
                        .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) },
                    sizeBytes = bytes.size.toLong(),
                ),
                provenance = AndroidTunnelArtifactProvenance(CORE_VERSION, smartRouting = false),
            )
        }
        val ACTIVE_OWNER = AndroidTunnelArtifactOwner(ACTIVE_CURSOR, ACTIVE_DESCRIPTOR)
    }
}
