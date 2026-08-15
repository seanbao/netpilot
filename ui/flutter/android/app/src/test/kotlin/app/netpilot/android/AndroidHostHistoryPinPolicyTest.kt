package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidHostHistoryPinPolicyTest {
    @Test
    fun `pending permission derives lifecycle permission postcommit and artifact pins only`() {
        val ref = commandRef(AndroidHostCommandOperation.StartTunnel, nonce = "1")
        val command = runningCommand(
            ref = ref,
            phase = AndroidHostCommandPhase.WaitingExternal,
            target = DESIRED_CURSOR,
        )
        val permission = AndroidHostCommandEffectPolicy.ready(
            effectID = PERMISSION_EFFECT_ID,
            commandRef = ref,
            kind = AndroidHostCommandEffectKind.RequestVpnPermission,
            desiredSession = DESIRED_CURSOR,
            desiredArtifact = DESIRED_ARTIFACT,
            nowUnixMs = NOW,
        )
        val aggregate = AndroidHostDurableAggregate(
            version = VERSION,
            commands = mapOf(ref.logicalID to command),
            effectHistories = mapOf(ref.logicalID to listOf(permission)),
            lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(
                executionOwner = AndroidHostLifecycleOwner(command, listOf(permission)),
                reservedStop = null,
            ),
            artifactLifecycle = AndroidTunnelArtifactLifecycle.prepareStart(
                AndroidTunnelArtifactLifecycle.empty(),
                DESIRED_ARTIFACT,
            ),
            tunnelPhase = AndroidTunnelSessionPhase.PendingPermission,
        )

        val pins = AndroidHostHistoryPinPolicy.derive(aggregate).values

        assertEquals(
            setOf(AndroidHostHistoryPinReason.Lifecycle),
            pins.reasons(AndroidHostHistoryPinTarget.Command(ref.logicalID)),
        )
        assertEquals(
            setOf(
                AndroidHostHistoryPinReason.Lifecycle,
                AndroidHostHistoryPinReason.Permission,
                AndroidHostHistoryPinReason.PostCommit,
                AndroidHostHistoryPinReason.Artifact,
            ),
            pins.reasons(AndroidHostHistoryPinTarget.Effect(PERMISSION_EFFECT_ID)),
        )
        assertFalse(pins.any { it.reason == AndroidHostHistoryPinReason.NativeReceipt })
    }

    @Test
    fun `claimed native effect derives receipt and artifact pins without a postcommit pin`() {
        val ref = commandRef(AndroidHostCommandOperation.ApplyTunnelPreferences, nonce = "2")
        val command = runningCommand(ref, AndroidHostCommandPhase.Preparing, TARGET_CURSOR)
        val initial = AndroidHostDurableAggregate(
            version = VERSION,
            commands = emptyMap(),
            effectHistories = emptyMap(),
            lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(null, null),
            artifactLifecycle = AndroidTunnelArtifactLifecycle.restoreStable(
                AndroidTunnelArtifactOwner(TARGET_CURSOR, APPLIED_ARTIFACT),
            ),
            tunnelPhase = AndroidTunnelSessionPhase.Active,
        )
        val reserved = AndroidHostDurableAggregatePolicy.reserveAndEnqueue(
            aggregate = initial,
            command = command,
            firstEffect = AndroidHostDurableEffectSpec(
                effectID = PREPARE_EFFECT_ID,
                kind = AndroidHostCommandEffectKind.PrepareTunnelPreferencesArtifact,
                targetSession = TARGET_CURSOR,
                appliedArtifact = APPLIED_ARTIFACT,
            ),
            nowUnixMs = NOW,
        ).next
        val prepareClaim = AndroidHostDurableAggregatePolicy.claimEffect(
            aggregate = reserved,
            effectID = PREPARE_EFFECT_ID,
            leaseOwner = "history-pin-prepare",
            leaseUntilUnixMs = NOW + 100,
            nowUnixMs = NOW + 1,
        )
        val prepared = AndroidHostDurableAggregatePolicy.settleEffect(
            aggregate = prepareClaim.next,
            effectID = PREPARE_EFFECT_ID,
            proof = AndroidHostCommandEffectProof(
                proofID = PREPARE_PROOF_ID,
                claim = requireNotNull(prepareClaim.claim),
                outcome = AndroidHostCommandEffectProofOutcome.Succeeded,
                observedUnixMs = NOW + 2,
                desiredArtifact = DESIRED_ARTIFACT,
                externalWitnessID = "core:artifact:history-pin",
            ),
            nowUnixMs = NOW + 3,
        ).next
        val enqueued = AndroidHostDurableAggregatePolicy.enqueueEffect(
            aggregate = prepared,
            commandRef = ref,
            spec = AndroidHostDurableEffectSpec(
                effectID = NATIVE_EFFECT_ID,
                kind = AndroidHostCommandEffectKind.ReloadNativeTunnel,
                targetSession = TARGET_CURSOR,
                desiredSession = DESIRED_CURSOR,
                desiredArtifact = DESIRED_ARTIFACT,
                appliedArtifact = APPLIED_ARTIFACT,
            ),
            nowUnixMs = NOW + 4,
        ).next
        val claimed = AndroidHostDurableAggregatePolicy.claimEffect(
            aggregate = enqueued,
            effectID = NATIVE_EFFECT_ID,
            leaseOwner = "history-pin-native",
            leaseUntilUnixMs = NOW + 100,
            nowUnixMs = NOW + 5,
        ).next

        val pins = AndroidHostHistoryPinPolicy.derive(claimed).values
        val nativeReasons = pins.reasons(AndroidHostHistoryPinTarget.Effect(NATIVE_EFFECT_ID))

        assertEquals(
            setOf(
                AndroidHostHistoryPinReason.Lifecycle,
                AndroidHostHistoryPinReason.NativeReceipt,
                AndroidHostHistoryPinReason.Artifact,
            ),
            nativeReasons,
        )
        assertFalse(AndroidHostHistoryPinReason.PostCommit in nativeReasons)
        assertFalse(AndroidHostHistoryPinReason.Permission in nativeReasons)
        assertTrue(
            AndroidHostHistoryPin(
                AndroidHostHistoryPinReason.Lifecycle,
                AndroidHostHistoryPinTarget.Command(ref.logicalID),
            ) in pins,
        )
    }

    @Test
    fun `terminal owner-free history derives no stale pins`() {
        val ref = commandRef(AndroidHostCommandOperation.UpdateUiPreferences, nonce = "3")
        val ready = AndroidHostCommandEffectPolicy.ready(
            effectID = TERMINAL_EFFECT_ID,
            commandRef = ref,
            kind = AndroidHostCommandEffectKind.PublishNotification,
            nowUnixMs = NOW,
        )
        val claimed = AndroidHostCommandEffectPolicy.claim(
            effect = ready,
            leaseOwner = "history-pin-terminal",
            leaseUntilUnixMs = NOW + 100,
            nowUnixMs = NOW + 1,
        )
        val terminalEffect = AndroidHostCommandEffectPolicy.settle(
            effect = claimed.effect,
            proof = AndroidHostCommandEffectProof(
                proofID = TERMINAL_PROOF_ID,
                claim = claimed.claim,
                outcome = AndroidHostCommandEffectProofOutcome.Succeeded,
                observedUnixMs = NOW + 2,
                externalWitnessID = "notification:history-pin:terminal",
            ),
            nowUnixMs = NOW + 2,
        ).effect
        val terminalCommand = AndroidHostCommandRecord(
            ref = ref,
            canonicalPayload = "{}",
            phase = AndroidHostCommandPhase.Settled,
            state = AndroidHostCommandState.Committed,
            createdUnixMs = ref.createdUnixMs,
            updatedUnixMs = NOW + 2,
            terminalUnixMs = NOW + 2,
            resultJSON = "{}",
        )
        val aggregate = AndroidHostDurableAggregate(
            version = VERSION,
            commands = mapOf(ref.logicalID to terminalCommand),
            effectHistories = mapOf(ref.logicalID to listOf(terminalEffect)),
            lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(null, null),
            artifactLifecycle = AndroidTunnelArtifactLifecycle.empty(),
            tunnelPhase = null,
        )

        assertTrue(AndroidHostHistoryPinPolicy.derive(aggregate).values.isEmpty())
    }

    private fun Set<AndroidHostHistoryPin>.reasons(
        target: AndroidHostHistoryPinTarget,
    ): Set<AndroidHostHistoryPinReason> = filter { it.target == target }
        .mapTo(mutableSetOf(), AndroidHostHistoryPin::reason)

    private fun commandRef(
        operation: AndroidHostCommandOperation,
        nonce: String,
    ) = AndroidHostCommandRef(
        logicalID = "m1:${NOW - 1_000}:${NOW + 60_000}:${nonce.repeat(32)}",
        operation = operation,
        payloadFingerprint = "sha256:${nonce.repeat(64)}",
        createdUnixMs = NOW - 1_000,
        expiresUnixMs = NOW + 60_000,
    )

    private fun runningCommand(
        ref: AndroidHostCommandRef,
        phase: AndroidHostCommandPhase,
        target: AndroidTunnelSessionCursor,
    ) = AndroidHostCommandRecord(
        ref = ref,
        canonicalPayload = "{}",
        phase = phase,
        state = AndroidHostCommandState.Running,
        createdUnixMs = ref.createdUnixMs,
        updatedUnixMs = NOW,
        terminalUnixMs = null,
        targetSession = target,
    )

    private companion object {
        const val NOW = 1_735_689_600_000L
        const val PERMISSION_EFFECT_ID = "e1:11111111111111111111111111111111"
        const val PREPARE_EFFECT_ID = "e1:22222222222222222222222222222222"
        const val NATIVE_EFFECT_ID = "e1:33333333333333333333333333333333"
        const val TERMINAL_EFFECT_ID = "e1:44444444444444444444444444444444"
        const val PREPARE_PROOF_ID = "p1:11111111111111111111111111111111"
        const val TERMINAL_PROOF_ID = "p1:22222222222222222222222222222222"
        val VERSION = AndroidHostStateVersion("h1:${"1".repeat(32)}", 1)
        val TARGET_CURSOR = AndroidTunnelSessionCursor(
            ref = AndroidTunnelSessionRef("a".repeat(64), 1),
            revision = 1,
            updatedUnixMs = NOW - 100,
        )
        val DESIRED_CURSOR = AndroidTunnelSessionCursor(
            ref = TARGET_CURSOR.ref,
            revision = 2,
            updatedUnixMs = NOW - 50,
        )
        val APPLIED_ARTIFACT = AndroidTunnelArtifactDescriptor(
            content = AndroidTunnelArtifactContentIdentity("b".repeat(64), 1_024),
            provenance = AndroidTunnelArtifactProvenance(
                sourceStateVersion = AndroidCoreStateVersion("s1:${"c".repeat(32)}", 1),
                smartRouting = false,
            ),
        )
        val DESIRED_ARTIFACT = AndroidTunnelArtifactDescriptor(
            content = AndroidTunnelArtifactContentIdentity("d".repeat(64), 2_048),
            provenance = AndroidTunnelArtifactProvenance(
                sourceStateVersion = AndroidCoreStateVersion("s1:${"c".repeat(32)}", 2),
                smartRouting = true,
            ),
        )
    }
}
