package app.netpilot.android

import java.nio.charset.StandardCharsets
import java.security.MessageDigest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidVpnNotificationStopRestoreChainPolicyTest {
    @Test
    fun `Stop atomically cancels a Ready Restore without phantom native cleanup`() {
        val initial = activeAuthority()
        val ready = readyRestore(initial, nonce = '1', nowUnixMs = 20_000)
        val target = ready.authority.cursor()
        val stop = stopCommand(target, nowUnixMs = 30_000, nonce = 'a')
        val stopped = AndroidPlatformHostCommandIdentityPolicy.stoppedSuccessorCursor(
            stop.ref,
            target,
            30_000,
        )

        val transition = policy.reserveActiveStop(
            current = ready.authority,
            command = stop,
            stopEffectID = AndroidPlatformHostCommandIdentityPolicy.effectID(stop.ref, 1),
            stoppedCursor = stopped,
            nowUnixMs = 30_000,
        ) as AndroidPlatformStateAuthorityTransition.Commit
        val next = transition.transaction.authority

        assertEquals(AndroidTunnelSessionPhase.Stopped, next.tunnelSession?.phase)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stopped, next.host.artifactLifecycle.phase)
        assertTrue(next.host.artifactLifecycle.cleanupOwners.isEmpty())
        assertEquals(
            AndroidHostCommandEffectState.Cancelled,
            next.effect(ready.effectID).state,
        )
        assertEquals(
            AndroidHostCommandState.RejectedTerminal,
            next.host.commands.getValue(ready.command.ref.logicalID).state,
        )
        assertEquals(
            AndroidHostCommandState.Committed,
            next.host.commands.getValue(stop.ref.logicalID).state,
        )
        assertTrue(next.host.effectHistories.getValue(stop.ref.logicalID).isEmpty())
        assertNull(next.host.lifecycleOwnership.executionOwner)
        assertNull(next.host.lifecycleOwnership.reservedStop)
        assertNull(transition.postCommitWork)
    }

    @Test
    fun `Stop remains Reserved while a claimed Restore has an unknown native owner`() {
        val initial = activeAuthority()
        val ready = readyRestore(initial, nonce = '1', nowUnixMs = 20_000)
        val claimed = claim(
            ready,
            nowUnixMs = 20_001,
            leaseUntilUnixMs = 40_000,
        )
        val target = claimed.authority.cursor()
        val stop = stopCommand(target, nowUnixMs = 30_000, nonce = 'b')
        val stopped = AndroidPlatformHostCommandIdentityPolicy.stoppedSuccessorCursor(
            stop.ref,
            target,
            30_000,
        )

        val transition = policy.reserveActiveStop(
            current = claimed.authority,
            command = stop,
            stopEffectID = AndroidPlatformHostCommandIdentityPolicy.effectID(stop.ref, 1),
            stoppedCursor = stopped,
            nowUnixMs = 30_000,
        ) as AndroidPlatformStateAuthorityTransition.Commit
        val next = transition.transaction.authority

        assertEquals(AndroidTunnelSessionPhase.Active, next.tunnelSession?.phase)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Applying, next.host.artifactLifecycle.phase)
        assertEquals(AndroidHostCommandEffectState.Claimed, next.effect(ready.effectID).state)
        assertEquals(
            AndroidHostCommandState.Reserved,
            next.host.commands.getValue(stop.ref.logicalID).state,
        )
        assertEquals(stop.ref, next.host.lifecycleOwnership.reservedStop?.command?.ref)
        assertEquals(ready.command.ref, next.host.lifecycleOwnership.executionOwner?.command?.ref)
        assertNull(transition.postCommitWork)
    }

    @Test
    fun `one terminal Restore retains its predecessor notification target`() {
        val initial = activeAuthority()
        val restored = terminalRestore(initial, nonce = '1', nowUnixMs = 20_000)

        assertEquals(
            setOf(target(initial.cursor())),
            policy.notificationStopRestoreRebindTargets(restored.authority),
        )
    }

    @Test
    fun `multiple terminal Restores retain one continuous predecessor chain`() {
        val initial = activeAuthority()
        val first = terminalRestore(initial, nonce = '1', nowUnixMs = 20_000)
        val second = terminalRestore(first.authority, nonce = '2', nowUnixMs = 30_000)

        assertEquals(
            setOf(target(initial.cursor()), target(first.authority.cursor())),
            policy.notificationStopRestoreRebindTargets(second.authority),
        )
    }

    @Test
    fun `terminal Restore predecessor remains valid after same-ref Reload changes revision and artifact`() {
        val initial = activeAuthority()
        val restored = terminalRestore(initial, nonce = '1', nowUnixMs = 20_000)
        val reloaded = terminalReload(restored.authority, nonce = 'a', nowUnixMs = 30_000)

        assertEquals(restored.authority.cursor().ref, reloaded.cursor().ref)
        assertTrue(restored.authority.cursor().revision < reloaded.cursor().revision)
        assertTrue(
            restored.authority.host.artifactLifecycle.applied?.artifact !=
                reloaded.host.artifactLifecycle.applied?.artifact,
        )
        assertEquals(
            setOf(target(initial.cursor())),
            policy.notificationStopRestoreRebindTargets(reloaded),
        )
    }

    @Test
    fun `two Restores remain connected across an intervening same-ref Reload`() {
        val initial = activeAuthority()
        val first = terminalRestore(initial, nonce = '1', nowUnixMs = 20_000)
        val reloaded = terminalReload(first.authority, nonce = 'a', nowUnixMs = 30_000)
        val second = terminalRestore(reloaded, nonce = '2', nowUnixMs = 40_000)

        assertEquals(
            setOf(target(initial.cursor()), target(first.authority.cursor())),
            policy.notificationStopRestoreRebindTargets(second.authority),
        )
    }

    @Test
    fun `sole current Ready Restore extends an older terminal chain`() {
        val initial = activeAuthority()
        val terminal = terminalRestore(initial, nonce = '1', nowUnixMs = 20_000)
        val ready = readyRestore(terminal.authority, nonce = '2', nowUnixMs = 30_000)

        assertEquals(AndroidHostCommandEffectState.Ready, ready.authority.effect(ready.effectID).state)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Recovering, ready.authority.host.artifactLifecycle.phase)
        assertEquals(
            setOf(target(initial.cursor()), target(terminal.authority.cursor())),
            policy.notificationStopRestoreRebindTargets(ready.authority),
        )
    }

    @Test
    fun `sole current Claimed Restore extends an older terminal chain`() {
        val initial = activeAuthority()
        val terminal = terminalRestore(initial, nonce = '1', nowUnixMs = 20_000)
        val ready = readyRestore(terminal.authority, nonce = '2', nowUnixMs = 30_000)
        val claimed = claim(ready, nowUnixMs = 30_100, leaseUntilUnixMs = 31_000)

        assertEquals(AndroidHostCommandEffectState.Claimed, claimed.authority.effect(ready.effectID).state)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Applying, claimed.authority.host.artifactLifecycle.phase)
        assertEquals(
            setOf(target(initial.cursor()), target(terminal.authority.cursor())),
            policy.notificationStopRestoreRebindTargets(claimed.authority),
        )
    }

    @Test
    fun `sole current Unknown Restore extends an older terminal chain without becoming executable`() {
        val initial = activeAuthority()
        val terminal = terminalRestore(initial, nonce = '1', nowUnixMs = 20_000)
        val ready = readyRestore(terminal.authority, nonce = '2', nowUnixMs = 30_000)
        val claimed = claim(ready, nowUnixMs = 30_100, leaseUntilUnixMs = 30_200)
        val proof = AndroidHostCommandEffectProof(
            proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(
                claimed.claim,
                AndroidHostCommandEffectProofOutcome.Unknown,
            ),
            claim = claimed.claim,
            outcome = AndroidHostCommandEffectProofOutcome.Unknown,
            observedUnixMs = 30_201,
            externalWitnessID = "native:restore-outcome-unknown",
            detail = "native Restore outcome is not yet observable",
        )
        val unknown = (
            AndroidPlatformStateAuthorityTransitionPolicy.expireNativeStartToUnknown(
                current = claimed.authority,
                unknownProof = proof,
                desired = ready.desired,
                nowUnixMs = 30_201,
            ) as AndroidPlatformStateAuthorityTransition.Commit
            ).transaction.authority

        assertEquals(AndroidHostCommandEffectState.Unknown, unknown.effect(ready.effectID).state)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Unknown, unknown.host.artifactLifecycle.phase)
        assertEquals(
            setOf(target(initial.cursor()), target(terminal.authority.cursor())),
            policy.notificationStopRestoreRebindTargets(unknown),
        )
    }

    @Test
    fun `compacted predecessor history closes the chain at the last retained edge`() {
        val initial = activeAuthority()
        val first = terminalRestore(initial, nonce = '1', nowUnixMs = 20_000)
        val second = terminalRestore(first.authority, nonce = '2', nowUnixMs = 30_000)
        val compacted = second.authority.copy(
            host = second.authority.host.copy(
                commands = second.authority.host.commands - first.commandID,
                effectHistories = second.authority.host.effectHistories - first.commandID,
            ),
        )

        val targets = policy.notificationStopRestoreRebindTargets(compacted)

        assertEquals(setOf(target(first.authority.cursor())), targets)
        assertFalse(target(initial.cursor()) in targets)
    }

    @Test
    fun `Host lineage replacement cannot inherit retained predecessor locators`() {
        val initial = activeAuthority()
        val restored = terminalRestore(initial, nonce = '1', nowUnixMs = 20_000).authority
        val replacementLineage = "h1:${"f".repeat(32)}"
        val replaced = restored.copy(
            host = restored.host.copy(
                version = AndroidHostStateVersion(
                    replacementLineage,
                    restored.host.version.generation,
                ),
            ),
        )

        val targets = policy.notificationStopRestoreRebindTargets(replaced)

        assertFalse(target(initial.cursor()) in targets)
        assertTrue(
            AndroidVpnNotificationStopTarget.derive(
                replacementLineage,
                initial.cursor().ref,
            ) in targets,
        )
    }

    @Test
    fun `explicit Start producer is a hard Restore-chain boundary`() {
        val started = terminalStart(nowUnixMs = 50_000)

        assertEquals(AndroidTunnelSessionPhase.Active, started.tunnelSession?.phase)
        assertTrue(
            started.host.commands.values.any {
                it.ref.operation == AndroidHostCommandOperation.StartTunnel
            },
        )
        assertTrue(policy.notificationStopRestoreRebindTargets(started).isEmpty())
    }

    @Test
    fun `Core snapshot cold replacement producer is a hard Restore-chain boundary`() {
        val replacement = readyCoreSnapshotReplacement(activeAuthority(), nowUnixMs = 50_000)

        assertEquals(AndroidTunnelArtifactLifecyclePhase.Recovering, replacement.host.artifactLifecycle.phase)
        assertTrue(
            replacement.host.commands.values.any {
                it.ref.operation == AndroidHostCommandOperation.ReconcileCoreRuntimeSnapshot
            },
        )
        assertTrue(policy.notificationStopRestoreRebindTargets(replacement).isEmpty())
    }

    @Test
    fun `an open Restore cannot be followed by another recovery edge`() {
        val ready = readyRestore(activeAuthority(), nonce = '1', nowUnixMs = 20_000)

        assertThrows(IllegalStateException::class.java) {
            readyRestore(ready.authority, nonce = '2', nowUnixMs = 30_000)
        }
    }

    @Test
    fun `open Restore with a non-deterministic successor cursor cannot rebind`() {
        val ready = readyRestore(activeAuthority(), nonce = '1', nowUnixMs = 20_000)
        val wrong = ready.desired.cursor.copy(
            ref = ready.desired.cursor.ref.copy(token = "e".repeat(64)),
        )
        val malformed = rewriteReadyRestore(
            ready = ready,
            successor = wrong,
            desiredDescriptor = ready.desired.descriptor,
            desiredConfig = ready.desired.config,
            retainHistoricalOwner = true,
        )

        assertTrue(policy.notificationStopRestoreRebindTargets(malformed).isEmpty())
    }

    @Test
    fun `open Restore that changes the historical artifact cannot rebind`() {
        val ready = readyRestore(activeAuthority(), nonce = '1', nowUnixMs = 20_000)
        val changedConfig = "{\"mode\":\"rule\",\"restore_changed_artifact\":true}"
        val changedBytes = changedConfig.toByteArray(StandardCharsets.UTF_8)
        val changedDescriptor = AndroidTunnelArtifactDescriptor(
            content = AndroidTunnelArtifactContentIdentity(
                sha256 = MessageDigest.getInstance("SHA-256")
                    .digest(changedBytes)
                    .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) },
                sizeBytes = changedBytes.size.toLong(),
            ),
            provenance = ready.desired.descriptor.provenance,
        )
        val malformed = rewriteReadyRestore(
            ready = ready,
            successor = ready.desired.cursor,
            desiredDescriptor = changedDescriptor,
            desiredConfig = changedConfig,
            retainHistoricalOwner = true,
        )

        assertTrue(policy.notificationStopRestoreRebindTargets(malformed).isEmpty())
    }

    @Test
    fun `open Restore without its historical owner fence cannot rebind`() {
        val ready = readyRestore(activeAuthority(), nonce = '1', nowUnixMs = 20_000)
        val malformed = rewriteReadyRestore(
            ready = ready,
            successor = ready.desired.cursor,
            desiredDescriptor = ready.desired.descriptor,
            desiredConfig = ready.desired.config,
            retainHistoricalOwner = false,
        )

        assertTrue(policy.notificationStopRestoreRebindTargets(malformed).isEmpty())
    }

    private fun terminalRestore(
        current: AndroidPlatformStateAuthority,
        nonce: Char,
        nowUnixMs: Long,
    ): TerminalRestore {
        val ready = readyRestore(current, nonce, nowUnixMs)
        val claimed = claim(
            ready,
            nowUnixMs = nowUnixMs + 1,
            leaseUntilUnixMs = nowUnixMs + 1_000,
        )
        val witness = "native:restore-success-$nonce"
        val fence = AndroidPlatformNativeRuntimeCommitFence(
            receiptKey = AndroidPlatformNativeRuntimeReceiptKey.forClaim(
                claimed.claim,
                ready.processEpoch,
                serviceGeneration = 1,
            ),
            receiptPhase = AndroidPlatformNativeRuntimeReceiptPhase.Succeeded,
            receiptRecordedUnixMs = nowUnixMs + 2,
            processEpoch = ready.processEpoch,
            serviceGeneration = 1,
            runtimeLifecycle = AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady,
            resourceRevision = 4,
            runtimeUpdatedUnixMs = nowUnixMs + 2,
            externalWitnessID = witness,
        )
        val proof = AndroidHostCommandEffectProof(
            proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(
                claimed.claim,
                AndroidHostCommandEffectProofOutcome.Succeeded,
            ),
            claim = claimed.claim,
            outcome = AndroidHostCommandEffectProofOutcome.Succeeded,
            observedUnixMs = nowUnixMs + 2,
            desiredArtifact = ready.desired.descriptor,
            externalWitnessID = witness,
            nativeRuntimeFence = fence,
        )
        val terminal = (
            AndroidPlatformStateAuthorityTransitionPolicy.completeNativeStartSuccess(
                current = claimed.authority,
                nativeProof = proof,
                desired = ready.desired,
                commandFence = ready.command,
                nowUnixMs = nowUnixMs + 3,
            ) as AndroidPlatformStateAuthorityTransition.Commit
            ).transaction.authority
        return TerminalRestore(terminal, ready.command.ref.logicalID)
    }

    private fun readyRestore(
        current: AndroidPlatformStateAuthority,
        nonce: Char,
        nowUnixMs: Long,
    ): ReadyRestore {
        val predecessor = current.cursor()
        val appliedOwner = requireNotNull(current.host.artifactLifecycle.applied)
        val processEpoch = AndroidPlatformNativeRuntimeProcessEpoch("pe1:${nonce.toString().repeat(64)}")
        val detachedFence = AndroidPlatformNativeRuntimeDetachedFence(
            processEpoch = processEpoch,
            processStartedUnixMs = nowUnixMs - 1_000,
            resourceRevision = 2,
            updatedUnixMs = nowUnixMs,
            externalWitnessID = "runtime:restore-detached-$nonce",
        )
        val identity = AndroidPlatformIdleNativeRuntimeRecoveryIdentityPolicy.create(
            fence = detachedFence,
            cursor = predecessor,
            dedupeFloorUnixMs = current.dedupeFloorUnixMs,
        )
        val successor = AndroidPlatformHostCommandIdentityPolicy.runtimeRecoveryDesiredCursor(
            command = identity.ref,
            current = predecessor,
            nowUnixMs = nowUnixMs,
        )
        val command = AndroidHostCommandRecord(
            ref = identity.ref,
            canonicalPayload = identity.canonicalPayload,
            phase = AndroidHostCommandPhase.Dispatched,
            state = AndroidHostCommandState.Running,
            createdUnixMs = identity.ref.createdUnixMs,
            updatedUnixMs = identity.ref.createdUnixMs,
            terminalUnixMs = null,
            targetSession = predecessor,
        )
        val effectID = AndroidPlatformHostCommandIdentityPolicy.effectID(command.ref, 1)
        val candidate = AndroidHostDurableAggregatePolicy.reserveAndEnqueue(
            aggregate = current.host,
            command = command,
            firstEffect = AndroidHostDurableEffectSpec(
                effectID = effectID,
                kind = AndroidHostCommandEffectKind.StartNativeTunnel,
                targetSession = predecessor,
                desiredSession = successor,
                desiredArtifact = appliedOwner.artifact,
            ),
            nowUnixMs = nowUnixMs,
        )
        val applied = current.materialization(predecessor, appliedOwner.artifact)
        val desired = current.materialization(successor, appliedOwner.artifact)
        val projection = AndroidPlatformTunnelSessionTransitionPolicy.runtimeRecoveryDesired(
            current = AndroidPlatformTunnelSessionProjection(
                current.host.version,
                current.tunnelSession,
                current.corruptTunnelSnapshot,
            ),
            committedHostStateVersion = candidate.next.version,
            applied = applied,
            desired = desired,
        )
        val authority = AndroidPlatformStateAuthority(
            host = candidate.next,
            tunnelSession = projection.tunnelSession,
            corruptTunnelSnapshot = projection.corruptTunnelSnapshot,
            preferences = current.preferences,
            permissionRequests = current.permissionRequests,
            dedupeFloorUnixMs = candidate.next.dedupeFloorUnixMs,
        )
        return ReadyRestore(authority, command, effectID, desired, processEpoch)
    }

    private fun terminalReload(
        current: AndroidPlatformStateAuthority,
        nonce: Char,
        nowUnixMs: Long,
    ): AndroidPlatformStateAuthority {
        val appliedOwner = requireNotNull(current.host.artifactLifecycle.applied)
        val applied = current.materialization(current.cursor(), appliedOwner.artifact)
        val payload = "{}"
        val payloadHash = MessageDigest.getInstance("SHA-256")
            .digest(payload.toByteArray(StandardCharsets.UTF_8))
            .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) }
        val ref = AndroidHostCommandRef(
            logicalID = "m1:$nowUnixMs:${nowUnixMs + 60_000}:${nonce.toString().repeat(32)}",
            operation = AndroidHostCommandOperation.ApplyTunnelPreferences,
            payloadFingerprint = "sha256:$payloadHash",
            createdUnixMs = nowUnixMs,
            expiresUnixMs = nowUnixMs + 60_000,
        )
        val command = AndroidHostCommandRecord(
            ref = ref,
            canonicalPayload = payload,
            phase = AndroidHostCommandPhase.Preparing,
            state = AndroidHostCommandState.Running,
            createdUnixMs = nowUnixMs,
            updatedUnixMs = nowUnixMs,
            terminalUnixMs = null,
            targetSession = applied.cursor,
        )
        val prepareID = AndroidPlatformHostCommandIdentityPolicy.effectID(ref, 1)
        val expectedPreferences = requireNotNull(current.preferences)
        val nextSmartRouting = !expectedPreferences.smartRouting
        val reserved = (
            AndroidPlatformReloadAuthorityTransitionPolicy.reserveReload(
                current = current,
                command = command,
                expectedHostStateVersion = current.host.version,
                expectedPreferencesGeneration = expectedPreferences.generation,
                newSmartRouting = nextSmartRouting,
                applied = applied,
                prepareEffectID = prepareID,
                nowUnixMs = nowUnixMs,
            ) as AndroidPlatformStateAuthorityTransition.Commit
            ).transaction.authority
        val preparation = AndroidHostDurableAggregatePolicy.claimEffect(
            aggregate = reserved.host,
            effectID = prepareID,
            leaseOwner = "reload-chain-worker-$nonce",
            leaseUntilUnixMs = nowUnixMs + 1_000,
            nowUnixMs = nowUnixMs + 1,
        )
        val prepared = reserved.copy(host = preparation.next)
        val desiredCursor = AndroidPlatformHostCommandIdentityPolicy.reloadDesiredCursor(
            command = ref,
            current = applied.cursor,
            nowUnixMs = nowUnixMs + 2,
        )
        val desiredConfig = "{\"mode\":\"rule\",\"reload\":\"$nonce\"}"
        val desiredBytes = desiredConfig.toByteArray(StandardCharsets.UTF_8)
        val desiredSource = AndroidCoreStateVersion(
            applied.descriptor.sourceStateVersion.lineage,
            applied.descriptor.sourceStateVersion.generation + 1,
        )
        val desiredDescriptor = AndroidTunnelArtifactDescriptor(
            content = AndroidTunnelArtifactContentIdentity(
                sha256 = MessageDigest.getInstance("SHA-256")
                    .digest(desiredBytes)
                    .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) },
                sizeBytes = desiredBytes.size.toLong(),
            ),
            provenance = AndroidTunnelArtifactProvenance(desiredSource, nextSmartRouting),
        )
        val desired = AndroidPlatformTunnelSessionMaterialization(
            cursor = desiredCursor,
            descriptor = desiredDescriptor,
            config = desiredConfig,
            profileID = applied.profileID,
            clashPort = applied.clashPort,
        )
        val prepareClaim = requireNotNull(preparation.claim)
        val prepareProof = AndroidHostCommandEffectProof(
            proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(
                prepareClaim,
                AndroidHostCommandEffectProofOutcome.Succeeded,
            ),
            claim = prepareClaim,
            outcome = AndroidHostCommandEffectProofOutcome.Succeeded,
            observedUnixMs = nowUnixMs + 2,
            desiredArtifact = desiredDescriptor,
            externalWitnessID = "core:reload-chain-$nonce",
        )
        val reloadID = AndroidPlatformHostCommandIdentityPolicy.effectID(ref, 2)
        val dispatched = (
            AndroidPlatformReloadAuthorityTransitionPolicy.continuePreparedReload(
                current = prepared,
                prepareProof = prepareProof,
                expectedPreferencesGeneration = expectedPreferences.generation,
                newSmartRouting = nextSmartRouting,
                applied = applied,
                desired = desired,
                reloadEffectID = reloadID,
                nowUnixMs = nowUnixMs + 3,
            ) as AndroidPlatformStateAuthorityTransition.Commit
            ).transaction.authority
        val native = AndroidHostDurableAggregatePolicy.claimEffect(
            aggregate = dispatched.host,
            effectID = reloadID,
            leaseOwner = "reload-chain-native-$nonce",
            leaseUntilUnixMs = nowUnixMs + 1_000,
            nowUnixMs = nowUnixMs + 4,
        )
        val claimed = dispatched.copy(host = native.next)
        val nativeClaim = requireNotNull(native.claim)
        val nativeProof = AndroidHostCommandEffectProof(
            proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(
                nativeClaim,
                AndroidHostCommandEffectProofOutcome.Succeeded,
            ),
            claim = nativeClaim,
            outcome = AndroidHostCommandEffectProofOutcome.Succeeded,
            observedUnixMs = nowUnixMs + 5,
            desiredArtifact = desiredDescriptor,
            externalWitnessID = "native:reload-chain-$nonce",
        )
        return (
            AndroidPlatformReloadAuthorityTransitionPolicy.completeNativeReloadSuccess(
                current = claimed,
                nativeProof = nativeProof,
                applied = applied,
                desired = desired,
                commandFence = requireNotNull(claimed.host.commands[ref.logicalID]),
                resultJSON = "{}",
                nowUnixMs = nowUnixMs + 6,
            ) as AndroidPlatformStateAuthorityTransition.Commit
            ).transaction.authority
    }

    private fun terminalStart(nowUnixMs: Long): AndroidPlatformStateAuthority {
        val initial = AndroidPlatformStateAuthorityPolicy.fromBootstrapEnvelope(
            AndroidPlatformStateEnvelope(
                hostStateVersion = AndroidHostStateVersion(HOST_LINEAGE, 1),
                tunnelSession = null,
                preferences = AndroidPlatformPreferences("zh-CN", false, 1),
                permissionRequests = emptyList(),
                hostCommands = emptyMap(),
                dedupeFloorUnixMs = 0,
            ),
        )
        val payload = "{}"
        val payloadHash = MessageDigest.getInstance("SHA-256")
            .digest(payload.toByteArray(StandardCharsets.UTF_8))
            .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) }
        val ref = AndroidHostCommandRef(
            logicalID = "m1:$nowUnixMs:${nowUnixMs + 60_000}:${"d".repeat(32)}",
            operation = AndroidHostCommandOperation.StartTunnel,
            payloadFingerprint = "sha256:$payloadHash",
            createdUnixMs = nowUnixMs,
            expiresUnixMs = nowUnixMs + 60_000,
        )
        val command = AndroidHostCommandRecord(
            ref = ref,
            canonicalPayload = payload,
            phase = AndroidHostCommandPhase.Preparing,
            state = AndroidHostCommandState.Running,
            createdUnixMs = nowUnixMs,
            updatedUnixMs = nowUnixMs,
            terminalUnixMs = null,
            targetSession = null,
        )
        val prepareID = AndroidPlatformHostCommandIdentityPolicy.effectID(ref, 1)
        val reserved = (
            AndroidPlatformStateAuthorityTransitionPolicy.reserveStart(
                current = initial,
                command = command,
                prepareEffectID = prepareID,
                nowUnixMs = nowUnixMs,
            ) as AndroidPlatformStateAuthorityTransition.Commit
            ).transaction.authority
        val preparation = AndroidHostDurableAggregatePolicy.claimEffect(
            aggregate = reserved.host,
            effectID = prepareID,
            leaseOwner = "start-chain-prepare",
            leaseUntilUnixMs = nowUnixMs + 1_000,
            nowUnixMs = nowUnixMs + 1,
        )
        val prepared = reserved.copy(host = preparation.next)
        val desiredCursor = AndroidPlatformHostCommandIdentityPolicy.startDesiredCursor(
            command = ref,
            current = null,
            nowUnixMs = prepared.effect(prepareID).updatedUnixMs,
        )
        val desired = AndroidPlatformTunnelSessionMaterialization(
            cursor = desiredCursor,
            descriptor = DESCRIPTOR,
            config = CONFIG,
            profileID = PROFILE_ID,
            clashPort = CLASH_PORT,
        )
        val prepareClaim = requireNotNull(preparation.claim)
        val prepareProof = AndroidHostCommandEffectProof(
            proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(
                prepareClaim,
                AndroidHostCommandEffectProofOutcome.Succeeded,
            ),
            claim = prepareClaim,
            outcome = AndroidHostCommandEffectProofOutcome.Succeeded,
            observedUnixMs = nowUnixMs + 2,
            desiredArtifact = DESCRIPTOR,
            externalWitnessID = "core:start-chain",
        )
        val nativeID = AndroidPlatformHostCommandIdentityPolicy.effectID(ref, 2)
        val dispatched = (
            AndroidPlatformStateAuthorityTransitionPolicy.continuePreparedStart(
                current = prepared,
                prepareProof = prepareProof,
                desired = desired,
                permissionRoute = AndroidPlatformStartPermissionRoute.AlreadyGranted(nativeID),
                nowUnixMs = nowUnixMs + 3,
            ) as AndroidPlatformStateAuthorityTransition.Commit
            ).transaction.authority
        val processEpoch = AndroidPlatformNativeRuntimeProcessEpoch("pe1:${"d".repeat(64)}")
        val native = AndroidHostDurableAggregatePolicy.claimEffect(
            aggregate = dispatched.host,
            effectID = nativeID,
            leaseOwner = processEpoch.leaseOwner(),
            leaseUntilUnixMs = nowUnixMs + 1_000,
            nowUnixMs = nowUnixMs + 4,
        )
        val claimed = dispatched.copy(host = native.next)
        val nativeClaim = requireNotNull(native.claim)
        val witness = "native:start-chain"
        val fence = AndroidPlatformNativeRuntimeCommitFence(
            receiptKey = AndroidPlatformNativeRuntimeReceiptKey.forClaim(
                nativeClaim,
                processEpoch,
                serviceGeneration = 1,
            ),
            receiptPhase = AndroidPlatformNativeRuntimeReceiptPhase.Succeeded,
            receiptRecordedUnixMs = nowUnixMs + 5,
            processEpoch = processEpoch,
            serviceGeneration = 1,
            runtimeLifecycle = AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady,
            resourceRevision = 4,
            runtimeUpdatedUnixMs = nowUnixMs + 5,
            externalWitnessID = witness,
        )
        val nativeProof = AndroidHostCommandEffectProof(
            proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(
                nativeClaim,
                AndroidHostCommandEffectProofOutcome.Succeeded,
            ),
            claim = nativeClaim,
            outcome = AndroidHostCommandEffectProofOutcome.Succeeded,
            observedUnixMs = nowUnixMs + 5,
            desiredArtifact = DESCRIPTOR,
            externalWitnessID = witness,
            nativeRuntimeFence = fence,
        )
        return (
            AndroidPlatformStateAuthorityTransitionPolicy.completeNativeStartSuccess(
                current = claimed,
                nativeProof = nativeProof,
                desired = desired,
                commandFence = requireNotNull(claimed.host.commands[ref.logicalID]),
                nowUnixMs = nowUnixMs + 6,
            ) as AndroidPlatformStateAuthorityTransition.Commit
            ).transaction.authority
    }

    private fun readyCoreSnapshotReplacement(
        current: AndroidPlatformStateAuthority,
        nowUnixMs: Long,
    ): AndroidPlatformStateAuthority {
        val appliedOwner = requireNotNull(current.host.artifactLifecycle.applied)
        val applied = current.materialization(current.cursor(), appliedOwner.artifact)
        val payload = "{}"
        val payloadHash = MessageDigest.getInstance("SHA-256")
            .digest(payload.toByteArray(StandardCharsets.UTF_8))
            .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) }
        val ref = AndroidHostCommandRef(
            logicalID = "m1:$nowUnixMs:${nowUnixMs + 60_000}:${"c".repeat(32)}",
            operation = AndroidHostCommandOperation.ReconcileCoreRuntimeSnapshot,
            payloadFingerprint = "sha256:$payloadHash",
            createdUnixMs = nowUnixMs,
            expiresUnixMs = nowUnixMs + 60_000,
        )
        val command = AndroidHostCommandRecord(
            ref = ref,
            canonicalPayload = payload,
            phase = AndroidHostCommandPhase.Preparing,
            state = AndroidHostCommandState.Running,
            createdUnixMs = nowUnixMs,
            updatedUnixMs = nowUnixMs,
            terminalUnixMs = null,
            targetSession = applied.cursor,
        )
        val prepareID = AndroidPlatformHostCommandIdentityPolicy.effectID(ref, 1)
        val reservedHost = AndroidHostDurableAggregatePolicy.reserveAndEnqueue(
            aggregate = current.host,
            command = command,
            firstEffect = AndroidHostDurableEffectSpec(
                effectID = prepareID,
                kind = AndroidHostCommandEffectKind.PrepareTunnelPreferencesArtifact,
                targetSession = applied.cursor,
                appliedArtifact = applied.descriptor,
            ),
            nowUnixMs = nowUnixMs,
        ).next
        val reserved = current.copy(host = reservedHost)
        val preparation = AndroidHostDurableAggregatePolicy.claimEffect(
            aggregate = reserved.host,
            effectID = prepareID,
            leaseOwner = "snapshot-chain-prepare",
            leaseUntilUnixMs = nowUnixMs + 1_000,
            nowUnixMs = nowUnixMs + 1,
        )
        val prepared = reserved.copy(host = preparation.next)
        val successor = AndroidPlatformHostCommandIdentityPolicy.coreSnapshotRecoveryDesiredCursor(
            command = ref,
            current = applied.cursor,
            nowUnixMs = nowUnixMs + 2,
        )
        val desiredConfig = "{\"mode\":\"rule\",\"core_snapshot\":true}"
        val desiredBytes = desiredConfig.toByteArray(StandardCharsets.UTF_8)
        val desiredSource = AndroidCoreStateVersion(
            applied.descriptor.sourceStateVersion.lineage,
            applied.descriptor.sourceStateVersion.generation + 1,
        )
        val desiredDescriptor = AndroidTunnelArtifactDescriptor(
            content = AndroidTunnelArtifactContentIdentity(
                sha256 = MessageDigest.getInstance("SHA-256")
                    .digest(desiredBytes)
                    .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) },
                sizeBytes = desiredBytes.size.toLong(),
            ),
            provenance = AndroidTunnelArtifactProvenance(
                sourceStateVersion = desiredSource,
                smartRouting = applied.descriptor.smartRouting,
            ),
        )
        val desired = AndroidPlatformTunnelSessionMaterialization(
            cursor = successor,
            descriptor = desiredDescriptor,
            config = desiredConfig,
            profileID = applied.profileID,
            clashPort = applied.clashPort,
        )
        val prepareClaim = requireNotNull(preparation.claim)
        val prepareProof = AndroidHostCommandEffectProof(
            proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(
                prepareClaim,
                AndroidHostCommandEffectProofOutcome.Succeeded,
            ),
            claim = prepareClaim,
            outcome = AndroidHostCommandEffectProofOutcome.Succeeded,
            observedUnixMs = nowUnixMs + 2,
            desiredArtifact = desiredDescriptor,
            externalWitnessID = "core:snapshot-chain",
        )
        val startID = AndroidPlatformHostCommandIdentityPolicy.effectID(ref, 2)
        val candidate = AndroidHostDurableAggregatePolicy
            .settleSnapshotPreparationAndEnqueueRecoveryStart(
                aggregate = prepared.host,
                effectID = prepareID,
                proof = prepareProof,
                nextSpec = AndroidHostDurableEffectSpec(
                    effectID = startID,
                    kind = AndroidHostCommandEffectKind.StartNativeTunnel,
                    desiredSession = successor,
                    desiredArtifact = desiredDescriptor,
                ),
                nowUnixMs = nowUnixMs + 3,
            )
        val projection = AndroidPlatformTunnelSessionTransitionPolicy.coreSnapshotRecoveryDesired(
            current = AndroidPlatformTunnelSessionProjection(
                hostStateVersion = prepared.host.version,
                tunnelSession = prepared.tunnelSession,
                corruptTunnelSnapshot = prepared.corruptTunnelSnapshot,
            ),
            committedHostStateVersion = candidate.next.version,
            applied = applied,
            desired = desired,
        )
        return AndroidPlatformStateAuthority(
            host = candidate.next,
            tunnelSession = projection.tunnelSession,
            corruptTunnelSnapshot = projection.corruptTunnelSnapshot,
            preferences = prepared.preferences,
            permissionRequests = prepared.permissionRequests,
            dedupeFloorUnixMs = candidate.next.dedupeFloorUnixMs,
        )
    }

    private fun claim(
        ready: ReadyRestore,
        nowUnixMs: Long,
        leaseUntilUnixMs: Long,
    ): ClaimedRestore {
        val candidate = AndroidHostDurableAggregatePolicy.claimEffect(
            aggregate = ready.authority.host,
            effectID = ready.effectID,
            leaseOwner = ready.processEpoch.leaseOwner(),
            leaseUntilUnixMs = leaseUntilUnixMs,
            nowUnixMs = nowUnixMs,
        )
        return ClaimedRestore(
            authority = ready.authority.copy(host = candidate.next),
            claim = requireNotNull(candidate.claim),
        )
    }

    private fun rewriteReadyRestore(
        ready: ReadyRestore,
        successor: AndroidTunnelSessionCursor,
        desiredDescriptor: AndroidTunnelArtifactDescriptor,
        desiredConfig: String,
        retainHistoricalOwner: Boolean,
    ): AndroidPlatformStateAuthority {
        val originalEffect = ready.authority.effect(ready.effectID)
        val rewrittenEffect = originalEffect.copy(
            desiredSession = successor,
            desiredArtifact = desiredDescriptor,
        )
        val history = listOf(rewrittenEffect)
        val originalOwner = requireNotNull(ready.authority.host.lifecycleOwnership.executionOwner)
        val originalLifecycle = ready.authority.host.artifactLifecycle
        val historical = originalLifecycle.applied.takeIf { retainHistoricalOwner }
        val lifecycle = originalLifecycle.copy(
            durableCursor = successor,
            desired = AndroidTunnelArtifactOwner(successor, desiredDescriptor),
            applied = historical,
            rollback = historical,
        )
        val session = requireNotNull(ready.authority.tunnelSession).copy(
            ref = successor.ref,
            revision = successor.revision,
            updatedAt = successor.updatedUnixMs,
            config = desiredConfig,
            configHash = desiredDescriptor.sha256,
            smartRouting = desiredDescriptor.smartRouting,
            configCoreStateVersion = desiredDescriptor.sourceStateVersion,
            runtimeApply = AndroidRuntimeApplyOutcome.pending(desiredDescriptor.sourceStateVersion),
        )
        return ready.authority.copy(
            host = ready.authority.host.copy(
                effectHistories = ready.authority.host.effectHistories +
                    (ready.command.ref.logicalID to history),
                lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(
                    AndroidHostLifecycleOwner(originalOwner.command, history),
                    ready.authority.host.lifecycleOwnership.reservedStop,
                ),
                artifactLifecycle = lifecycle,
            ),
            tunnelSession = session,
        )
    }

    private fun activeAuthority(): AndroidPlatformStateAuthority {
        val session = AndroidTunnelSession(
            phase = AndroidTunnelSessionPhase.Active,
            ref = INITIAL_CURSOR.ref,
            revision = INITIAL_CURSOR.revision,
            config = CONFIG,
            configHash = DESCRIPTOR.sha256,
            profileID = PROFILE_ID,
            smartRouting = DESCRIPTOR.smartRouting,
            clashPort = CLASH_PORT,
            updatedAt = INITIAL_CURSOR.updatedUnixMs,
            runtimeApply = AndroidRuntimeApplyOutcome.applied(CORE_VERSION),
            configCoreStateVersion = CORE_VERSION,
        )
        return AndroidPlatformStateAuthority(
            host = AndroidHostDurableAggregate(
                version = AndroidHostStateVersion(HOST_LINEAGE, 1),
                commands = emptyMap(),
                effectHistories = emptyMap(),
                lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(null, null),
                artifactLifecycle = AndroidTunnelArtifactLifecycle.restoreStable(
                    AndroidTunnelArtifactOwner(INITIAL_CURSOR, DESCRIPTOR),
                ),
                tunnelPhase = AndroidTunnelSessionPhase.Active,
            ),
            tunnelSession = session,
            corruptTunnelSnapshot = null,
            preferences = AndroidPlatformPreferences("zh-CN", false, 1),
            permissionRequests = emptyList(),
            dedupeFloorUnixMs = 0,
        )
    }

    private fun stopCommand(
        target: AndroidTunnelSessionCursor,
        nowUnixMs: Long,
        nonce: Char,
    ): AndroidHostCommandRecord {
        val payload = "{}"
        val payloadHash = MessageDigest.getInstance("SHA-256")
            .digest(payload.toByteArray(StandardCharsets.UTF_8))
            .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) }
        val ref = AndroidHostCommandRef(
            logicalID = "m1:$nowUnixMs:${nowUnixMs + 60_000}:${nonce.toString().repeat(32)}",
            operation = AndroidHostCommandOperation.StopTunnel,
            payloadFingerprint = "sha256:$payloadHash",
            createdUnixMs = nowUnixMs,
            expiresUnixMs = nowUnixMs + 60_000,
        )
        return AndroidHostCommandRecord(
            ref = ref,
            canonicalPayload = payload,
            phase = AndroidHostCommandPhase.Preparing,
            state = AndroidHostCommandState.Running,
            createdUnixMs = nowUnixMs,
            updatedUnixMs = nowUnixMs,
            terminalUnixMs = null,
            targetSession = target,
        )
    }

    private fun AndroidPlatformStateAuthority.materialization(
        cursor: AndroidTunnelSessionCursor,
        descriptor: AndroidTunnelArtifactDescriptor,
    ): AndroidPlatformTunnelSessionMaterialization {
        val session = requireNotNull(tunnelSession)
        return AndroidPlatformTunnelSessionMaterialization(
            cursor = cursor,
            descriptor = descriptor,
            config = requireNotNull(session.config),
            profileID = requireNotNull(session.profileID),
            clashPort = requireNotNull(session.clashPort),
        )
    }

    private fun AndroidPlatformStateAuthority.cursor(): AndroidTunnelSessionCursor {
        val session = requireNotNull(tunnelSession)
        return AndroidTunnelSessionCursor(session.ref, session.revision, session.updatedAt)
    }

    private fun AndroidPlatformStateAuthority.effect(effectID: String): AndroidHostCommandEffect =
        host.effectHistories.values.flatten().single { it.effectID == effectID }

    private fun target(cursor: AndroidTunnelSessionCursor) =
        AndroidVpnNotificationStopTarget.derive(HOST_LINEAGE, cursor.ref)

    private data class ReadyRestore(
        val authority: AndroidPlatformStateAuthority,
        val command: AndroidHostCommandRecord,
        val effectID: String,
        val desired: AndroidPlatformTunnelSessionMaterialization,
        val processEpoch: AndroidPlatformNativeRuntimeProcessEpoch,
    )

    private data class ClaimedRestore(
        val authority: AndroidPlatformStateAuthority,
        val claim: AndroidHostCommandEffectClaim,
    )

    private data class TerminalRestore(
        val authority: AndroidPlatformStateAuthority,
        val commandID: String,
    )

    private companion object {
        val policy = AndroidPlatformStopAuthorityTransitionPolicy
        const val HOST_LINEAGE = "h1:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
        const val CORE_LINEAGE = "s1:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
        const val PROFILE_ID = "restore-chain-profile"
        const val CLASH_PORT = 7890
        const val CONFIG = "{\"mode\":\"rule\",\"restore_chain\":true}"
        val CORE_VERSION = AndroidCoreStateVersion(CORE_LINEAGE, 7)
        val INITIAL_CURSOR = AndroidTunnelSessionCursor(
            ref = AndroidTunnelSessionRef("1".repeat(64), 1),
            revision = 3,
            updatedUnixMs = 10_000,
        )
        val DESCRIPTOR = CONFIG.toByteArray(StandardCharsets.UTF_8).let { bytes ->
            AndroidTunnelArtifactDescriptor(
                content = AndroidTunnelArtifactContentIdentity(
                    sha256 = MessageDigest.getInstance("SHA-256")
                        .digest(bytes)
                        .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) },
                    sizeBytes = bytes.size.toLong(),
                ),
                provenance = AndroidTunnelArtifactProvenance(
                    sourceStateVersion = CORE_VERSION,
                    smartRouting = false,
                ),
            )
        }
    }
}
