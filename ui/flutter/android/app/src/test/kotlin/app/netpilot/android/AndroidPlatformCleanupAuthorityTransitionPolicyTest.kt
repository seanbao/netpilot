package app.netpilot.android

import java.nio.charset.StandardCharsets
import java.security.MessageDigest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertSame
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidPlatformCleanupAuthorityTransitionPolicyTest {
    @Test
    fun `only final proven cleanup clears stale recovery while intermediate and history remain exact`() {
        val original = claimedCleanup(listOf(OWNER_A, OWNER_B))
        val failure = AndroidRuntimeApplyOutcome.failed(
            CORE_B, CORE_B, "historical reload failed", recoveryRequired = true,
        )
        val first = original.copy(authority = original.authority.copy(
            tunnelSession = requireNotNull(original.authority.tunnelSession).copy(runtimeApply = failure),
        ))
        val once = policy.settleCleanup(first.authority, success(first.claim, NOW + 2), NOW + 3)
            .commit().transaction.authority
        assertEquals(failure, once.tunnelSession?.runtimeApply)
        val successorID = AndroidPlatformHostCommandIdentityPolicy.effectID(COMMAND_REF, 2)
        val second = claim(once, successorID, "cleanup-worker-2", NOW + 4)
        val commit = policy.settleCleanup(second.authority, success(second.claim, NOW + 5), NOW + 6).commit()
        val stopped = commit.transaction.authority
        assertFalse(requireNotNull(stopped.tunnelSession).runtimeApply.recoveryRequired)
        assertEquals(failure.copy(appliedCoreStateVersion = null, recoveryRequired = false), stopped.tunnelSession?.runtimeApply)
        assertEquals(STOPPED_CURSOR, stopped.tunnelSession?.cursor())
        assertEquals(AndroidHostCommandState.Committed, stopped.command().state)
        assertTrue(stopped.host.artifactLifecycle.cleanupOwners.isEmpty())
        assertNull(stopped.host.lifecycleOwnership.executionOwner)
        assertNull(commit.postCommitWork)
        assertEquals(stopped, AndroidPlatformStateAuthoritySqlRowCodec.decode(
            AndroidPlatformStateAuthoritySqlRowCodec.encode(stopped),
        ))
    }

    @Test
    fun `success releases stable first owner and atomically enqueues exact successor`() {
        val scenario = claimedCleanup(listOf(OWNER_B, OWNER_A))
        val proof = success(scenario.claim, NOW + 2)

        val commit = policy.settleCleanup(
            scenario.authority,
            proof,
            NOW + 3,
        ).commit()
        val next = commit.transaction.authority
        val successorID = AndroidPlatformHostCommandIdentityPolicy.effectID(COMMAND_REF, 2)
        val successor = next.effect(successorID)

        assertEquals(version(2), commit.transaction.expectedHostStateVersion)
        assertEquals(version(3), next.host.version)
        assertEquals(setOf(OWNER_B), next.host.artifactLifecycle.cleanupOwners)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stopping, next.host.artifactLifecycle.phase)
        assertEquals(AndroidHostCommandEffectState.Succeeded, next.effect(FIRST_EFFECT_ID).state)
        assertEquals(AndroidHostCommandEffectKind.CleanupSupersededTunnel, successor.kind)
        assertEquals(AndroidHostCommandEffectState.Ready, successor.state)
        assertEquals(OWNER_B.sessionCursor, successor.cleanupTarget)
        assertEquals(OWNER_B.artifact, successor.appliedArtifact)
        assertEquals(successorID, commit.postCommitWork?.effectID)
        assertEquals(scenario.authority.tunnelSession, next.tunnelSession)
        assertEquals(scenario.authority.preferences, next.preferences)

        val replay = policy.settleCleanup(next, proof, NOW + 4)
        assertSame(next, (replay as AndroidPlatformStateAuthorityTransition.Replay).authority)
    }

    @Test
    fun `SQL restart claims successor and final cleanup atomically commits Stop`() {
        val first = claimedCleanup(listOf(OWNER_A, OWNER_B))
        val once = policy.settleCleanup(
            first.authority,
            success(first.claim, NOW + 2),
            NOW + 3,
        ).commit().transaction.authority
        val restarted = AndroidPlatformStateAuthoritySqlRowCodec.decode(
            AndroidPlatformStateAuthoritySqlRowCodec.encode(once),
        )
        assertEquals(once, restarted)

        val successorID = AndroidPlatformHostCommandIdentityPolicy.effectID(COMMAND_REF, 2)
        val second = claim(restarted, successorID, "cleanup-worker-2", NOW + 4)
        val finalProof = success(second.claim, NOW + 5)
        val finalCommit = policy.settleCleanup(
            second.authority,
            finalProof,
            NOW + 6,
        ).commit()
        val stopped = finalCommit.transaction.authority

        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stopped, stopped.host.artifactLifecycle.phase)
        assertTrue(stopped.host.artifactLifecycle.cleanupOwners.isEmpty())
        assertEquals(AndroidHostCommandPhase.Settled, stopped.command().phase)
        assertEquals(AndroidHostCommandState.Committed, stopped.command().state)
        assertEquals("{}", stopped.command().resultJSON)
        assertNull(stopped.host.lifecycleOwnership.executionOwner)
        assertNull(finalCommit.postCommitWork)
        assertEquals(restarted.tunnelSession, stopped.tunnelSession)
        assertEquals(restarted.preferences, stopped.preferences)

        val replay = policy.settleCleanup(stopped, finalProof, NOW + 7)
        assertSame(stopped, (replay as AndroidPlatformStateAuthorityTransition.Replay).authority)
    }

    @Test
    fun `terminal failure retains exact owner and recovery evidence across SQL restart`() {
        val scenario = claimedCleanup(listOf(OWNER_A, OWNER_B))
        val proof = failure(scenario.claim, NOW + 2)
        val commit = policy.settleCleanup(
            scenario.authority,
            proof,
            NOW + 3,
        ).commit()
        val failed = commit.transaction.authority

        assertEquals(AndroidTunnelArtifactLifecyclePhase.Failed, failed.host.artifactLifecycle.phase)
        assertEquals(AndroidTunnelArtifactLifecycleOperation.Stop, failed.host.artifactLifecycle.operation)
        assertEquals("native cleanup rejected exact owner", failed.host.artifactLifecycle.failureReason)
        assertEquals(setOf(OWNER_A, OWNER_B), failed.host.artifactLifecycle.cleanupOwners)
        assertEquals(AndroidHostCommandEffectState.FailedTerminal, failed.effect(FIRST_EFFECT_ID).state)
        assertEquals("native cleanup rejected exact owner", failed.effect(FIRST_EFFECT_ID).detail)
        assertEquals(AndroidHostCommandState.Running, failed.command().state)
        assertEquals(COMMAND_REF, failed.host.lifecycleOwnership.executionOwner?.command?.ref)
        assertEquals(
            AndroidRuntimeApplyOutcome.failed(
                targetCoreStateVersion = OWNER_A.artifact.sourceStateVersion,
                appliedCoreStateVersion = OWNER_A.artifact.sourceStateVersion,
                error = "native cleanup rejected exact owner",
                recoveryRequired = true,
            ),
            failed.tunnelSession?.runtimeApply,
        )
        assertNull(commit.postCommitWork)

        val restarted = AndroidPlatformStateAuthoritySqlRowCodec.decode(
            AndroidPlatformStateAuthoritySqlRowCodec.encode(failed),
        )
        assertEquals(failed, restarted)
        assertSame(restarted, (AndroidPlatformStoppedRuntimeRecoveryPolicy.reconcileLegacy(restarted)
            as AndroidPlatformStateAuthorityTransition.Replay).authority)
        val rows = AndroidPlatformStateAuthoritySqlRowCodec.encode(failed)
        val forgedSession = requireNotNull(rows.base.session).copy(
            runtimeTargetLineage = OWNER_B.artifact.sourceStateVersion.lineage,
            runtimeTargetGeneration = OWNER_B.artifact.sourceStateVersion.generation,
            runtimeAppliedLineage = OWNER_B.artifact.sourceStateVersion.lineage,
            runtimeAppliedGeneration = OWNER_B.artifact.sourceStateVersion.generation,
        )
        assertThrows(AndroidPlatformStateAuthoritySqlRowsException::class.java) {
            AndroidPlatformStateAuthoritySqlRowCodec.decode(
                rows.copy(base = rows.base.copy(session = forgedSession)),
            )
        }
        val replay = policy.settleCleanup(restarted, proof, NOW + 4)
        assertSame(restarted, (replay as AndroidPlatformStateAuthorityTransition.Replay).authority)

        assertThrows(IllegalStateException::class.java) {
            policy.settleCleanup(restarted, success(scenario.claim, NOW + 5), NOW + 6)
        }
    }

    @Test
    fun `out of order owner fails closed before changing the Stop fence`() {
        val outOfOrder = claimedCleanup(
            owners = listOf(OWNER_A, OWNER_B),
            firstOwner = OWNER_B,
            nonce = "2",
        )
        assertThrows(IllegalStateException::class.java) {
            policy.settleCleanup(
                outOfOrder.authority,
                success(outOfOrder.claim, NOW + 2),
                NOW + 3,
            )
        }
    }

    private fun claimedCleanup(
        owners: List<AndroidTunnelArtifactOwner>,
        firstOwner: AndroidTunnelArtifactOwner = OWNER_A,
        nonce: String = "1",
    ): Scenario {
        val ref = commandRef(nonce)
        val command = AndroidHostCommandRecord(
            ref = ref,
            canonicalPayload = PAYLOAD,
            phase = AndroidHostCommandPhase.Dispatched,
            state = AndroidHostCommandState.Running,
            createdUnixMs = ref.createdUnixMs,
            updatedUnixMs = NOW,
            terminalUnixMs = null,
            targetSession = OWNER_B.sessionCursor,
        )
        val effectID = AndroidPlatformHostCommandIdentityPolicy.effectID(ref, 1)
        val effect = AndroidHostCommandEffectPolicy.ready(
            effectID = effectID,
            commandRef = ref,
            kind = AndroidHostCommandEffectKind.CleanupSupersededTunnel,
            targetSession = firstOwner.sessionCursor,
            appliedArtifact = firstOwner.artifact,
            cleanupTarget = firstOwner.sessionCursor,
            nowUnixMs = NOW,
        )
        val history = listOf(effect)
        val authority = AndroidPlatformStateAuthority(
            host = AndroidHostDurableAggregate(
                version = version(1),
                commands = mapOf(ref.logicalID to command),
                effectHistories = mapOf(ref.logicalID to history),
                lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(
                    AndroidHostLifecycleOwner(command, history),
                    null,
                ),
                artifactLifecycle = AndroidTunnelArtifactLifecycleState(
                    epoch = 8,
                    phase = AndroidTunnelArtifactLifecyclePhase.Stopping,
                    durableCursor = STOPPED_CURSOR,
                    operation = AndroidTunnelArtifactLifecycleOperation.Stop,
                    cleanupOwners = owners.toSet(),
                ),
                tunnelPhase = AndroidTunnelSessionPhase.Stopped,
            ),
            tunnelSession = stoppedSession(),
            corruptTunnelSnapshot = null,
            preferences = PREFERENCES,
            permissionRequests = emptyList(),
            dedupeFloorUnixMs = 0,
        )
        return claim(authority, effectID, "cleanup-worker-1", NOW + 1)
    }

    private fun claim(
        authority: AndroidPlatformStateAuthority,
        effectID: String,
        owner: String,
        nowUnixMs: Long,
    ): Scenario {
        val candidate = AndroidHostDurableAggregatePolicy.claimEffect(
            authority.host,
            effectID,
            owner,
            NOW + 1_000,
            nowUnixMs,
        )
        return Scenario(authority.copy(host = candidate.next), requireNotNull(candidate.claim))
    }

    private fun success(claim: AndroidHostCommandEffectClaim, observed: Long) =
        AndroidHostCommandEffectProof(
            proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(
                claim,
                AndroidHostCommandEffectProofOutcome.Succeeded,
            ),
            claim = claim,
            outcome = AndroidHostCommandEffectProofOutcome.Succeeded,
            observedUnixMs = observed,
            cleanupTarget = claim.cleanupTarget,
            externalWitnessID = "native:cleanup-success",
        )

    private fun failure(claim: AndroidHostCommandEffectClaim, observed: Long) =
        AndroidHostCommandEffectProof(
            proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(
                claim,
                AndroidHostCommandEffectProofOutcome.FailedTerminal,
            ),
            claim = claim,
            outcome = AndroidHostCommandEffectProofOutcome.FailedTerminal,
            observedUnixMs = observed,
            nativeOwnerObservation =
            AndroidHostCommandNativeOwnerObservation.CleanupOwnerRetained,
            externalWitnessID = "native:cleanup-failure",
            detail = "native cleanup rejected exact owner",
        )

    private fun stoppedSession() = AndroidTunnelSession(
        phase = AndroidTunnelSessionPhase.Stopped,
        ref = STOPPED_CURSOR.ref,
        revision = STOPPED_CURSOR.revision,
        config = null,
        configHash = null,
        profileID = null,
        smartRouting = null,
        clashPort = null,
        updatedAt = STOPPED_CURSOR.updatedUnixMs,
        runtimeApply = AndroidRuntimeApplyOutcome.notRequired(CORE_B),
        configCoreStateVersion = null,
    )

    private fun commandRef(nonce: String) = AndroidHostCommandRef(
        logicalID = "m1:${NOW - 1_000}:${NOW + 60_000}:${nonce.repeat(32)}",
        operation = AndroidHostCommandOperation.StopTunnel,
        payloadFingerprint = "sha256:${sha256(PAYLOAD.toByteArray())}",
        createdUnixMs = NOW - 1_000,
        expiresUnixMs = NOW + 60_000,
    )

    private fun AndroidPlatformStateAuthority.command() = host.commands.values.single()
    private fun AndroidPlatformStateAuthority.history() = host.effectHistories.values.single()
    private fun AndroidPlatformStateAuthority.effect(id: String) = history().single { it.effectID == id }

    private fun AndroidTunnelSession.cursor() = AndroidTunnelSessionCursor(ref, revision, updatedAt)

    private fun AndroidPlatformStateAuthorityTransition.commit() =
        this as AndroidPlatformStateAuthorityTransition.Commit

    private data class Scenario(
        val authority: AndroidPlatformStateAuthority,
        val claim: AndroidHostCommandEffectClaim,
    )

    private companion object {
        val policy = AndroidPlatformCleanupAuthorityTransitionPolicy
        const val NOW = 8_000_000L
        const val HOST_LINEAGE = "h1:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
        const val CORE_LINEAGE = "s1:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
        const val PAYLOAD = "{\"reason\":\"cleanup\"}"
        val CORE_A = AndroidCoreStateVersion(CORE_LINEAGE, 1)
        val CORE_B = AndroidCoreStateVersion(CORE_LINEAGE, 2)
        val CURSOR_A = AndroidTunnelSessionCursor(
            AndroidTunnelSessionRef("1".repeat(64), 1),
            1,
            NOW - 200,
        )
        val CURSOR_B = AndroidTunnelSessionCursor(
            CURSOR_A.ref,
            2,
            NOW - 100,
        )
        val STOPPED_CURSOR = AndroidTunnelSessionCursor(
            AndroidTunnelSessionRef("9".repeat(64), 2),
            1,
            NOW,
        )
        val ARTIFACT_A = descriptor("{\"owner\":1}", CORE_A, false)
        val ARTIFACT_B = descriptor("{\"owner\":2}", CORE_B, true)
        val OWNER_A = AndroidTunnelArtifactOwner(CURSOR_A, ARTIFACT_A)
        val OWNER_B = AndroidTunnelArtifactOwner(CURSOR_B, ARTIFACT_B)
        val PREFERENCES = AndroidPlatformPreferences("zh-CN", true, 4)
        val COMMAND_REF = commandRefStatic("1")
        val FIRST_EFFECT_ID = AndroidPlatformHostCommandIdentityPolicy.effectID(COMMAND_REF, 1)

        fun version(generation: Long) = AndroidHostStateVersion(HOST_LINEAGE, generation)

        fun descriptor(
            config: String,
            source: AndroidCoreStateVersion,
            smartRouting: Boolean,
        ): AndroidTunnelArtifactDescriptor {
            val bytes = config.toByteArray(StandardCharsets.UTF_8)
            return AndroidTunnelArtifactDescriptor(
                AndroidTunnelArtifactContentIdentity(sha256(bytes), bytes.size.toLong()),
                AndroidTunnelArtifactProvenance(source, smartRouting),
            )
        }

        fun commandRefStatic(nonce: String) = AndroidHostCommandRef(
            logicalID = "m1:${NOW - 1_000}:${NOW + 60_000}:${nonce.repeat(32)}",
            operation = AndroidHostCommandOperation.StopTunnel,
            payloadFingerprint = "sha256:${sha256(PAYLOAD.toByteArray())}",
            createdUnixMs = NOW - 1_000,
            expiresUnixMs = NOW + 60_000,
        )

        fun sha256(bytes: ByteArray): String = MessageDigest.getInstance("SHA-256")
            .digest(bytes)
            .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) }
    }
}
