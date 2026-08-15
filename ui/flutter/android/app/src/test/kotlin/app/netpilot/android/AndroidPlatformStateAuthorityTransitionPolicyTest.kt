package app.netpilot.android

import java.nio.charset.StandardCharsets
import java.security.MessageDigest
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertSame
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidPlatformStateAuthorityTransitionPolicyTest {
    @Test
    fun `Start reservation is one Authority CAS and exact retries are read-only`() {
        val initial = initialAuthority()
        val command = startCommand()

        val transition = policy.reserveStart(initial, command, PREPARE_ID, NOW)
        val commit = transition.commit()
        val next = commit.transaction.authority

        assertEquals(initial.host.version, commit.transaction.expectedHostStateVersion)
        assertEquals(
            AndroidTunnelArtifactLifecycle.ownerFence(initial.host.artifactLifecycle),
            commit.transaction.expectedArtifactFence,
        )
        assertEquals(version(2), next.host.version)
        assertNull(next.tunnelSession)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Empty, next.host.artifactLifecycle.phase)
        assertEquals(AndroidHostCommandPhase.Preparing, next.command().phase)
        assertNull(next.command().targetSession)
        assertEquals(AndroidHostCommandEffectState.Ready, next.effect(PREPARE_ID).state)
        assertEquals(AndroidHostCommandEffectKind.PrepareStartArtifact, commit.postCommitWork?.kind)
        assertTrue(commit.transaction.artifactWrites.isEmpty())
        assertEquals(
            AndroidPlatformStateAppendAdmission(command.ref.logicalID),
            AndroidPlatformStateAppendAdmissionPolicy.classify(initial, commit.transaction),
        )

        val replay = policy.reserveStart(next, command, PREPARE_ID, NOW + 1)
        assertSame(next, (replay as AndroidPlatformStateAuthorityTransition.Replay).authority)

        assertThrows(IllegalStateException::class.java) {
            policy.reserveStart(next, command, differentEffectID(9), NOW + 2)
        }
    }

    @Test
    fun `preparation success atomically persists PendingPermission and its exact artifact`() {
        val desired = desired()
        val prepared = claimedPreparation(desired)
        val registration = AndroidVpnPermissionRequestRegistration(
            requestCode = 0x5000,
            ref = desired.cursor.ref,
            requestedAt = NOW + 3,
        )
        val route = AndroidPlatformStartPermissionRoute.Request(PERMISSION_ID, registration)

        val transition = policy.continuePreparedStart(
            prepared.authority,
            prepared.proof,
            desired,
            route,
            NOW + 3,
        )
        val commit = transition.commit()
        val pending = commit.transaction.authority

        assertEquals(version(4), pending.host.version)
        assertEquals(AndroidTunnelSessionPhase.PendingPermission, pending.tunnelSession?.phase)
        assertEquals(desired.cursor, pending.tunnelSession?.cursor())
        assertEquals(AndroidRuntimeApplyState.Pending, pending.tunnelSession?.runtimeApply?.state)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Prepared, pending.host.artifactLifecycle.phase)
        assertEquals(desired.descriptor, pending.host.artifactLifecycle.prepared?.artifact)
        assertEquals(AndroidHostCommandPhase.WaitingExternal, pending.command().phase)
        assertEquals(desired.cursor, pending.command().targetSession)
        assertEquals(listOf(registration), pending.permissionRequests)
        assertEquals(AndroidHostCommandEffectKind.RequestVpnPermission, pending.effect(PERMISSION_ID).kind)
        assertEquals(AndroidHostCommandEffectState.Ready, pending.effect(PERMISSION_ID).state)
        assertEquals(PERMISSION_ID, commit.postCommitWork?.effectID)
        assertEquals(1, commit.transaction.artifactWrites.size)
        assertEquals(desired.descriptor.content, commit.transaction.artifactWrites.single().identity)
        assertArrayEquals(
            desired.config.toByteArray(StandardCharsets.UTF_8),
            commit.transaction.artifactWrites.single().bytes(),
        )

        val replay = policy.continuePreparedStart(
            pending,
            prepared.proof,
            desired,
            route,
            NOW + 20,
        )
        assertSame(pending, (replay as AndroidPlatformStateAuthorityTransition.Replay).authority)

        assertThrows(IllegalStateException::class.java) {
            policy.continuePreparedStart(
                pending,
                prepared.proof,
                desired,
                route.copy(successorEffectID = differentEffectID(7)),
                NOW + 21,
            )
        }
    }

    @Test
    fun `already-granted preparation dispatches native Start without a permission midpoint`() {
        val desired = desired()
        val prepared = claimedPreparation(desired)

        val transition = policy.continuePreparedStart(
            prepared.authority,
            prepared.proof,
            desired,
            AndroidPlatformStartPermissionRoute.AlreadyGranted(START_NATIVE_ID),
            NOW + 3,
        )
        val commit = transition.commit()
        val active = commit.transaction.authority

        assertEquals(AndroidTunnelSessionPhase.Active, active.tunnelSession?.phase)
        assertEquals(AndroidRuntimeApplyState.Pending, active.tunnelSession?.runtimeApply?.state)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Applying, active.host.artifactLifecycle.phase)
        assertEquals(desired.cursor, active.host.artifactLifecycle.desired?.sessionCursor)
        assertEquals(AndroidHostCommandPhase.Dispatched, active.command().phase)
        assertEquals(desired.cursor, active.command().targetSession)
        assertTrue(active.permissionRequests.isEmpty())
        assertEquals(AndroidHostCommandEffectKind.StartNativeTunnel, active.effect(START_NATIVE_ID).kind)
        assertEquals(START_NATIVE_ID, commit.postCommitWork?.effectID)
    }

    @Test
    fun `permission grant clears correlation and dispatches native Start in one CAS`() {
        val scenario = claimedPermission()
        val callbackCaptured = capturePermissionResult(scenario.authority, granted = true)
        val proof = permissionProof(
            scenario.claim,
            outcome = AndroidHostCommandEffectProofOutcome.Succeeded,
            granted = true,
            observedAt = NOW + 5,
        )

        val transition = policy.grantVpnPermission(
            callbackCaptured,
            proof,
            scenario.desired,
            START_NATIVE_ID,
            NOW + 6,
        )
        val commit = transition.commit()
        val active = commit.transaction.authority

        assertEquals(version(6), commit.transaction.expectedHostStateVersion)
        assertEquals(version(7), active.host.version)
        assertEquals(AndroidTunnelSessionPhase.Active, active.tunnelSession?.phase)
        assertEquals(AndroidRuntimeApplyState.Pending, active.tunnelSession?.runtimeApply?.state)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Applying, active.host.artifactLifecycle.phase)
        assertEquals(AndroidHostCommandPhase.Dispatched, active.command().phase)
        assertEquals(scenario.desired.cursor, active.command().targetSession)
        assertTrue(active.permissionRequests.isEmpty())
        assertEquals(AndroidHostCommandEffectState.Succeeded, active.effect(PERMISSION_ID).state)
        assertEquals(AndroidHostCommandEffectState.Ready, active.effect(START_NATIVE_ID).state)
        assertTrue(commit.transaction.artifactWrites.isEmpty())

        val replay = policy.grantVpnPermission(
            active,
            proof,
            scenario.desired,
            START_NATIVE_ID,
            NOW + 30,
        )
        assertSame(active, (replay as AndroidPlatformStateAuthorityTransition.Replay).authority)

        assertThrows(AndroidPlatformStateAuthorityTransitionException::class.java) {
            policy.grantVpnPermission(
                scenario.authority,
                proof,
                scenario.desired,
                START_NATIVE_ID,
                NOW + 7,
            )
        }
        val staleDesired = scenario.desired.copy(
            cursor = scenario.desired.cursor.copy(
                ref = AndroidTunnelSessionRef("c".repeat(64), 1),
                updatedUnixMs = scenario.desired.cursor.updatedUnixMs + 1,
            ),
        )
        assertThrows(IllegalStateException::class.java) {
            policy.grantVpnPermission(
                callbackCaptured,
                proof,
                staleDesired,
                START_NATIVE_ID,
                NOW + 8,
            )
        }
    }

    @Test
    fun `permission denial terminalizes Start and writes the exact stopped successor fence`() {
        val scenario = claimedPermission()
        val callbackCaptured = capturePermissionResult(scenario.authority, granted = false)
        val proof = permissionProof(
            scenario.claim,
            outcome = AndroidHostCommandEffectProofOutcome.Succeeded,
            granted = false,
            observedAt = NOW + 5,
        )
        val commandFence = callbackCaptured.command()
        val error = AndroidHostCommandError(
            AndroidHostCommandErrorCode.PermissionDenied,
            "VPN permission denied",
            retryable = false,
        )

        val transition = policy.rejectVpnPermission(
            callbackCaptured,
            proof,
            scenario.desired,
            STOPPED,
            commandFence,
            error,
            NOW + 6,
        )
        val commit = transition.commit()
        val stopped = commit.transaction.authority

        assertEquals(version(6), commit.transaction.expectedHostStateVersion)
        assertEquals(version(7), stopped.host.version)
        assertNull(commit.postCommitWork)
        assertEquals(AndroidTunnelSessionPhase.Stopped, stopped.tunnelSession?.phase)
        assertEquals(STOPPED, stopped.tunnelSession?.cursor())
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stopped, stopped.host.artifactLifecycle.phase)
        assertEquals(STOPPED, stopped.host.artifactLifecycle.durableCursor)
        assertEquals(AndroidHostCommandState.RejectedTerminal, stopped.command().state)
        assertEquals(error, stopped.command().error)
        assertNull(stopped.host.lifecycleOwnership.executionOwner)
        assertTrue(stopped.permissionRequests.isEmpty())
        assertTrue(commit.transaction.artifactWrites.isEmpty())

        val replay = policy.rejectVpnPermission(
            stopped,
            proof,
            scenario.desired,
            STOPPED,
            commandFence,
            error,
            NOW + 30,
        )
        assertSame(stopped, (replay as AndroidPlatformStateAuthorityTransition.Replay).authority)

        assertThrows(IllegalStateException::class.java) {
            policy.rejectVpnPermission(
                callbackCaptured,
                proof,
                scenario.desired,
                STOPPED,
                commandFence.copy(updatedUnixMs = commandFence.updatedUnixMs + 1),
                error,
                NOW + 7,
            )
        }
    }

    @Test
    fun `unknown permission cancellation converges to the same stopped terminal fence`() {
        val pending = pendingScenario()
        val claimed = claim(pending.authority, PERMISSION_ID, NOW + 4, leaseUntil = NOW + 10)
        val unknownProof = AndroidHostCommandEffectProof(
            proofID = proofID(6),
            claim = claimed.claim,
            outcome = AndroidHostCommandEffectProofOutcome.Unknown,
            observedUnixMs = NOW + 10,
            externalWitnessID = "activity:lease-expired",
            detail = "activity result ownership became uncertain",
        )
        val unknownCandidate = AndroidHostDurableAggregatePolicy.expireEffectToUnknown(
            claimed.authority.host,
            PERMISSION_ID,
            unknownProof,
            NOW + 10,
        )
        val unknown = claimed.authority.withHost(unknownCandidate.next)
        val cancelProof = permissionProof(
            claimed.claim,
            outcome = AndroidHostCommandEffectProofOutcome.Cancelled,
            granted = null,
            observedAt = NOW + 11,
            detail = "activity request was cancelled",
        )
        val error = AndroidHostCommandError(
            AndroidHostCommandErrorCode.Cancelled,
            "VPN permission request cancelled",
            retryable = false,
        )

        val stopped = policy.rejectVpnPermission(
            unknown,
            cancelProof,
            pending.desired,
            STOPPED,
            unknown.command(),
            error,
            NOW + 12,
        ).commit().transaction.authority

        assertEquals(AndroidHostCommandEffectState.Cancelled, stopped.effect(PERMISSION_ID).state)
        assertEquals(AndroidHostCommandState.RejectedTerminal, stopped.command().state)
        assertEquals(AndroidTunnelSessionPhase.Stopped, stopped.tunnelSession?.phase)
        assertEquals(STOPPED, stopped.host.artifactLifecycle.durableCursor)
    }

    @Test
    fun `terminal preparation failure releases ownership without inventing a session`() {
        val reserved = policy.reserveStart(initialAuthority(), startCommand(), PREPARE_ID, NOW)
            .commit().transaction.authority
        val claimed = claim(reserved, PREPARE_ID, NOW + 1)
        val proof = AndroidHostCommandEffectProof(
            proofID = proofID(8),
            claim = claimed.claim,
            outcome = AndroidHostCommandEffectProofOutcome.FailedTerminal,
            observedUnixMs = NOW + 2,
            externalWitnessID = "core:prepare-failed",
            detail = "Core artifact preparation failed",
        )
        val commandFence = claimed.authority.command()
        val error = AndroidHostCommandError(
            AndroidHostCommandErrorCode.Internal,
            "Core artifact preparation failed",
            retryable = false,
        )

        val transition = policy.rejectStartPreparation(
            claimed.authority,
            proof,
            commandFence,
            error,
            NOW + 3,
        )
        val failed = transition.commit().transaction.authority

        assertNull(failed.tunnelSession)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Empty, failed.host.artifactLifecycle.phase)
        assertEquals(AndroidHostCommandState.RejectedTerminal, failed.command().state)
        assertNull(failed.host.lifecycleOwnership.executionOwner)
        assertTrue(failed.permissionRequests.isEmpty())

        val replay = policy.rejectStartPreparation(
            failed,
            proof,
            commandFence,
            error,
            NOW + 20,
        )
        assertSame(failed, (replay as AndroidPlatformStateAuthorityTransition.Replay).authority)
    }

    @Test
    fun `expired native Start becomes Unknown then exact success closes the command in one CAS`() {
        val desired = desired()
        val prepared = claimedPreparation(desired)
        val dispatched = policy.continuePreparedStart(
            prepared.authority,
            prepared.proof,
            desired,
            AndroidPlatformStartPermissionRoute.AlreadyGranted(START_NATIVE_ID),
            NOW + 3,
        ).commit().transaction.authority
        val claimed = claim(dispatched, START_NATIVE_ID, NOW + 4, leaseUntil = NOW + 10)
        val unknownProof = AndroidHostCommandEffectProof(
            proofID = proofID(10),
            claim = claimed.claim,
            outcome = AndroidHostCommandEffectProofOutcome.Unknown,
            observedUnixMs = NOW + 10,
            externalWitnessID = "native:start-timeout",
            detail = "native Start outcome is uncertain",
        )

        val unknownTransition = policy.expireNativeStartToUnknown(
            claimed.authority,
            unknownProof,
            desired,
            NOW + 10,
        )
        val unknownCommit = unknownTransition.commit()
        val unknown = unknownCommit.transaction.authority

        assertEquals(version(5), unknownCommit.transaction.expectedHostStateVersion)
        assertEquals(version(6), unknown.host.version)
        assertEquals(AndroidHostCommandEffectState.Unknown, unknown.effect(START_NATIVE_ID).state)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Unknown, unknown.host.artifactLifecycle.phase)
        assertEquals(AndroidRuntimeApplyState.Failed, unknown.tunnelSession?.runtimeApply?.state)
        assertTrue(unknown.tunnelSession?.runtimeApply?.recoveryRequired == true)
        assertEquals(AndroidHostCommandState.Running, unknown.command().state)
        assertNull(unknownCommit.postCommitWork)

        val unknownReplay = policy.expireNativeStartToUnknown(
            unknown,
            unknownProof,
            desired,
            NOW + 20,
        )
        assertSame(unknown, (unknownReplay as AndroidPlatformStateAuthorityTransition.Replay).authority)

        val successProof = AndroidHostCommandEffectProof(
            proofID = proofID(11),
            claim = claimed.claim,
            outcome = AndroidHostCommandEffectProofOutcome.Succeeded,
            observedUnixMs = NOW + 11,
            desiredArtifact = desired.descriptor,
            externalWitnessID = "native:start-owner-observed",
        )
        val commandFence = unknown.command()
        val successTransition = policy.completeNativeStartSuccess(
            unknown,
            successProof,
            desired,
            commandFence,
            nowUnixMs = NOW + 12,
        )
        val successCommit = successTransition.commit()
        val stable = successCommit.transaction.authority

        assertEquals(version(6), successCommit.transaction.expectedHostStateVersion)
        assertEquals(version(7), stable.host.version)
        assertEquals(AndroidHostCommandEffectState.Succeeded, stable.effect(START_NATIVE_ID).state)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stable, stable.host.artifactLifecycle.phase)
        assertEquals(desired.descriptor, stable.host.artifactLifecycle.applied?.artifact)
        assertEquals(AndroidRuntimeApplyState.Applied, stable.tunnelSession?.runtimeApply?.state)
        assertEquals(AndroidHostCommandState.Committed, stable.command().state)
        assertEquals("{}", stable.command().resultJSON)
        assertNull(stable.host.lifecycleOwnership.executionOwner)
        assertNull(successCommit.postCommitWork)

        val successReplay = policy.completeNativeStartSuccess(
            stable,
            successProof,
            desired,
            commandFence,
            nowUnixMs = NOW + 30,
        )
        assertSame(stable, (successReplay as AndroidPlatformStateAuthorityTransition.Replay).authority)
    }

    private fun claimedPreparation(
        desired: AndroidPlatformTunnelSessionMaterialization,
    ): PreparedScenario {
        val reserved = policy.reserveStart(initialAuthority(), startCommand(), PREPARE_ID, NOW)
            .commit().transaction.authority
        val claimed = claim(reserved, PREPARE_ID, NOW + 1)
        val proof = AndroidHostCommandEffectProof(
            proofID = proofID(1),
            claim = claimed.claim,
            outcome = AndroidHostCommandEffectProofOutcome.Succeeded,
            observedUnixMs = NOW + 2,
            desiredArtifact = desired.descriptor,
            externalWitnessID = "core:artifact:prepared",
        )
        return PreparedScenario(claimed.authority, proof)
    }

    private fun pendingScenario(): PendingScenario {
        val desired = desired()
        val prepared = claimedPreparation(desired)
        val registration = AndroidVpnPermissionRequestRegistration(
            requestCode = 0x5000,
            ref = desired.cursor.ref,
            requestedAt = NOW + 3,
        )
        val pending = policy.continuePreparedStart(
            prepared.authority,
            prepared.proof,
            desired,
            AndroidPlatformStartPermissionRoute.Request(PERMISSION_ID, registration),
            NOW + 3,
        ).commit().transaction.authority
        return PendingScenario(pending, desired)
    }

    private fun claimedPermission(): PermissionScenario {
        val pending = pendingScenario()
        val claimed = claim(pending.authority, PERMISSION_ID, NOW + 4)
        return PermissionScenario(claimed.authority, pending.desired, claimed.claim)
    }

    private fun capturePermissionResult(
        authority: AndroidPlatformStateAuthority,
        granted: Boolean,
    ): AndroidPlatformStateAuthority {
        val nextVersion = version(authority.host.version.generation + 1)
        val host = authority.host.copy(version = nextVersion)
        val registration = authority.permissionRequests.single().copy(resultGranted = granted)
        return AndroidPlatformStateAuthority(
            host = host,
            tunnelSession = authority.tunnelSession,
            corruptTunnelSnapshot = authority.corruptTunnelSnapshot,
            preferences = authority.preferences,
            permissionRequests = listOf(registration),
            dedupeFloorUnixMs = authority.dedupeFloorUnixMs,
        )
    }

    private fun claim(
        authority: AndroidPlatformStateAuthority,
        effectID: String,
        now: Long,
        leaseUntil: Long = now + 1_000,
    ): ClaimedScenario {
        val candidate = AndroidHostDurableAggregatePolicy.claimEffect(
            authority.host,
            effectID,
            "test-worker",
            leaseUntil,
            now,
        )
        return ClaimedScenario(
            authority.withHost(candidate.next),
            requireNotNull(candidate.claim),
        )
    }

    private fun permissionProof(
        claim: AndroidHostCommandEffectClaim,
        outcome: AndroidHostCommandEffectProofOutcome,
        granted: Boolean?,
        observedAt: Long,
        detail: String? = null,
    ) = AndroidHostCommandEffectProof(
        proofID = proofID(if (outcome == AndroidHostCommandEffectProofOutcome.Cancelled) 7 else 2),
        claim = claim,
        outcome = outcome,
        observedUnixMs = observedAt,
        permissionGranted = granted,
        externalWitnessID = "activity:vpn-permission",
        detail = detail,
    )

    private fun initialAuthority() = AndroidPlatformStateAuthorityPolicy.fromBootstrapEnvelope(
        AndroidPlatformStateEnvelope(
            hostStateVersion = version(1),
            tunnelSession = null,
            preferences = null,
            permissionRequests = emptyList(),
            hostCommands = emptyMap(),
            dedupeFloorUnixMs = 0,
        ),
    )

    private fun startCommand(): AndroidHostCommandRecord {
        val payload = "{}"
        val ref = AndroidHostCommandRef(
            logicalID = "m1:${NOW - 1_000}:${NOW + 60_000}:${"1".repeat(32)}",
            operation = AndroidHostCommandOperation.StartTunnel,
            payloadFingerprint = "sha256:${sha256(payload.toByteArray())}",
            createdUnixMs = NOW - 1_000,
            expiresUnixMs = NOW + 60_000,
        )
        return AndroidHostCommandRecord(
            ref = ref,
            canonicalPayload = payload,
            phase = AndroidHostCommandPhase.Preparing,
            state = AndroidHostCommandState.Running,
            createdUnixMs = ref.createdUnixMs,
            updatedUnixMs = ref.createdUnixMs,
            terminalUnixMs = null,
            targetSession = null,
        )
    }

    private fun desired(): AndroidPlatformTunnelSessionMaterialization {
        val config = "{\"mode\":\"rule\"}"
        val bytes = config.toByteArray(StandardCharsets.UTF_8)
        return AndroidPlatformTunnelSessionMaterialization(
            cursor = DESIRED,
            descriptor = AndroidTunnelArtifactDescriptor(
                AndroidTunnelArtifactContentIdentity(sha256(bytes), bytes.size.toLong()),
                AndroidTunnelArtifactProvenance(CORE_VERSION, smartRouting = true),
            ),
            config = config,
            profileID = "profile-start",
            clashPort = 7890,
        )
    }

    private fun AndroidPlatformStateAuthority.withHost(
        host: AndroidHostDurableAggregate,
    ) = AndroidPlatformStateAuthority(
        host = host,
        tunnelSession = tunnelSession,
        corruptTunnelSnapshot = corruptTunnelSnapshot,
        preferences = preferences,
        permissionRequests = permissionRequests,
        dedupeFloorUnixMs = dedupeFloorUnixMs,
    )

    private fun AndroidPlatformStateAuthorityTransition.commit() =
        this as AndroidPlatformStateAuthorityTransition.Commit

    private fun AndroidPlatformStateAuthority.command() =
        host.commands.values.single()

    private fun AndroidPlatformStateAuthority.effect(effectID: String) =
        host.effectHistories.values.flatten().single { it.effectID == effectID }

    private fun AndroidTunnelSession.cursor() = AndroidTunnelSessionCursor(
        ref,
        revision,
        updatedAt,
    )

    private fun version(generation: Long) = AndroidHostStateVersion(HOST_LINEAGE, generation)

    private fun differentEffectID(value: Int) = "e1:${value.toString(16).repeat(32)}"

    private fun proofID(value: Int) = "p1:${value.toString(16).repeat(32)}"

    private fun sha256(bytes: ByteArray): String = MessageDigest.getInstance("SHA-256")
        .digest(bytes)
        .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) }

    private data class PreparedScenario(
        val authority: AndroidPlatformStateAuthority,
        val proof: AndroidHostCommandEffectProof,
    )

    private data class PendingScenario(
        val authority: AndroidPlatformStateAuthority,
        val desired: AndroidPlatformTunnelSessionMaterialization,
    )

    private data class ClaimedScenario(
        val authority: AndroidPlatformStateAuthority,
        val claim: AndroidHostCommandEffectClaim,
    )

    private data class PermissionScenario(
        val authority: AndroidPlatformStateAuthority,
        val desired: AndroidPlatformTunnelSessionMaterialization,
        val claim: AndroidHostCommandEffectClaim,
    )

    private companion object {
        val policy = AndroidPlatformStateAuthorityTransitionPolicy
        const val NOW = 2_000_000L
        const val HOST_LINEAGE = "h1:11111111111111111111111111111111"
        val CORE_VERSION = AndroidCoreStateVersion("s1:22222222222222222222222222222222", 7)
        val DESIRED = AndroidTunnelSessionCursor(
            AndroidTunnelSessionRef("a".repeat(64), 1),
            revision = 1,
            updatedUnixMs = NOW + 1,
        )
        val STOPPED = AndroidTunnelSessionCursor(
            AndroidTunnelSessionRef("b".repeat(64), 2),
            revision = 1,
            updatedUnixMs = NOW + 20,
        )
        const val PREPARE_ID = "e1:11111111111111111111111111111111"
        const val PERMISSION_ID = "e1:22222222222222222222222222222222"
        const val START_NATIVE_ID = "e1:33333333333333333333333333333333"
    }
}
