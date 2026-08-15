package app.netpilot.android

import java.nio.charset.StandardCharsets
import java.security.MessageDigest

/** Pure full-Authority corrupt-session recovery with no native or framework side effect. */
internal object AndroidPlatformRecoverAuthorityTransitionPolicy {
    /**
     * Atomically commits the Recover command, installs a deterministic stopped fence, and clears
     * the exact corrupt snapshot. An owner-free migration baseline emits no outbox work.
     */
    fun recoverCorruptTunnelSession(
        current: AndroidPlatformStateAuthority,
        command: AndroidHostCommandRecord,
        expectedCorruptSnapshot: AndroidCorruptTunnelSnapshot,
        resultJSON: String,
        nowUnixMs: Long,
    ): AndroidPlatformStateAuthorityTransition {
        requireRecoverCommand(command, expectedCorruptSnapshot)
        current.host.commands[command.ref.logicalID]?.let {
            return replay(
                current = current,
                command = command,
                expectedCorruptSnapshot = expectedCorruptSnapshot,
                resultJSON = resultJSON,
                nowUnixMs = nowUnixMs,
            )
        }
        if (current.corruptTunnelSnapshot != expectedCorruptSnapshot) {
            fail("Recover corrupt snapshot does not match the current Authority")
        }
        val baseline = current.tunnelSession?.also { session ->
            if (session.phase != AndroidTunnelSessionPhase.Stopped) {
                fail("Recover cannot replace a live tunnel session")
            }
        }?.cursor()
        if (command.targetSession != baseline) {
            fail("Recover command does not bind the exact current stopped baseline")
        }
        val stoppedCursor = AndroidPlatformHostCommandIdentityPolicy.recoverStoppedCursor(
            command = command.ref,
            current = baseline,
            nowUnixMs = nowUnixMs,
        )
        val hostCandidate = AndroidHostDurableAggregatePolicy.reserveRecoverAndComplete(
            aggregate = current.host,
            command = command,
            stoppedCursor = stoppedCursor,
            resultJSON = resultJSON,
            nowUnixMs = nowUnixMs,
        )
        if (!hostCandidate.changed) fail("new Recover unexpectedly produced a Host replay")
        requireExactHostFence(current, hostCandidate)

        val projection = AndroidPlatformTunnelSessionTransitionPolicy.recoverCorruptStoppedFence(
            current = current.tunnelProjection(),
            committedHostStateVersion = hostCandidate.next.version,
            expectedCorruptSnapshot = expectedCorruptSnapshot,
            stoppedCursor = stoppedCursor,
        )
        if (
            hostCandidate.next.artifactLifecycle.durableCursor !=
            projection.tunnelSession?.cursor() ||
            hostCandidate.next.tunnelPhase != AndroidTunnelSessionPhase.Stopped
        ) {
            fail("Recover Host and tunnel stopped fences disagree")
        }
        val next = AndroidPlatformStateAuthority(
            host = hostCandidate.next,
            tunnelSession = projection.tunnelSession,
            corruptTunnelSnapshot = projection.corruptTunnelSnapshot,
            preferences = current.preferences,
            permissionRequests = current.permissionRequests,
            dedupeFloorUnixMs = hostCandidate.next.dedupeFloorUnixMs,
        )
        return AndroidPlatformStateAuthorityTransition.Commit(
            transaction = AndroidPlatformStateAuthorityCommit(
                expectedHostStateVersion = hostCandidate.expectedVersion,
                expectedArtifactFence = hostCandidate.expectedArtifactFence,
                authority = next,
                artifactWrites = emptyList(),
            ),
            postCommitWork = null,
        )
    }

    private fun replay(
        current: AndroidPlatformStateAuthority,
        command: AndroidHostCommandRecord,
        expectedCorruptSnapshot: AndroidCorruptTunnelSnapshot,
        resultJSON: String,
        nowUnixMs: Long,
    ): AndroidPlatformStateAuthorityTransition.Replay {
        // The canonical command binds the cleared evidence; a replay must bind the exact fence it
        // installed, reconstructed from the retained command baseline and durable fence time.
        requireRecoverCommand(command, expectedCorruptSnapshot)
        if (current.corruptTunnelSnapshot != null) {
            fail("Recover replay did not clear the corrupt snapshot")
        }
        val stopped = current.tunnelSession
            ?.takeIf { it.phase == AndroidTunnelSessionPhase.Stopped }
            ?.cursor()
            ?: fail("Recover replay omitted its stopped session fence")
        val expectedStopped = AndroidPlatformHostCommandIdentityPolicy.recoverStoppedCursor(
            command = command.ref,
            current = command.targetSession,
            nowUnixMs = stopped.updatedUnixMs,
        )
        if (stopped != expectedStopped) {
            fail("Recover replay differs from its deterministic stopped cursor")
        }
        val candidate = AndroidHostDurableAggregatePolicy.reserveRecoverAndComplete(
            aggregate = current.host,
            command = command,
            stoppedCursor = stopped,
            resultJSON = resultJSON,
            nowUnixMs = nowUnixMs,
        )
        if (candidate.changed || candidate.next !== current.host) {
            fail("Recover replay attempted another Host mutation")
        }
        return AndroidPlatformStateAuthorityTransition.Replay(current)
    }

    private fun requireRecoverCommand(
        command: AndroidHostCommandRecord,
        expectedCorruptSnapshot: AndroidCorruptTunnelSnapshot,
    ) {
        val canonical = "{\"expected_corrupt_snapshot\":{\"sha256\":\"" +
            expectedCorruptSnapshot.sha256 +
            "\",\"size_bytes\":" + expectedCorruptSnapshot.sizeBytes + "}}"
        if (
            command.ref.operation != AndroidHostCommandOperation.RecoverTunnelSession ||
            command.phase != AndroidHostCommandPhase.Preparing ||
            command.state != AndroidHostCommandState.Running ||
            command.terminalUnixMs != null ||
            command.resultJSON != null ||
            command.error != null ||
            command.createdUnixMs != command.ref.createdUnixMs ||
            command.canonicalPayload != canonical ||
            command.ref.payloadFingerprint != "sha256:${sha256(canonical)}"
        ) {
            fail("Recover command is not the exact validated corrupt-snapshot reservation")
        }
    }

    private fun requireExactHostFence(
        current: AndroidPlatformStateAuthority,
        candidate: AndroidHostDurableCasCandidate,
    ) {
        if (
            candidate.expectedVersion != current.host.version ||
            candidate.expectedArtifactFence !=
            AndroidTunnelArtifactLifecycle.ownerFence(current.host.artifactLifecycle)
        ) {
            fail("Recover Host candidate does not bind the exact current Authority fence")
        }
    }

    private fun AndroidPlatformStateAuthority.tunnelProjection() =
        AndroidPlatformTunnelSessionProjection(
            hostStateVersion = host.version,
            tunnelSession = tunnelSession,
            corruptTunnelSnapshot = corruptTunnelSnapshot,
        )

    private fun AndroidTunnelSession.cursor() = AndroidTunnelSessionCursor(
        ref = ref,
        revision = revision,
        updatedUnixMs = updatedAt,
    )

    private fun sha256(value: String): String = MessageDigest.getInstance("SHA-256")
        .digest(value.toByteArray(StandardCharsets.UTF_8))
        .toLowercaseHex()

    private fun fail(message: String): Nothing =
        throw AndroidPlatformRecoverAuthorityTransitionException(message)
}

internal class AndroidPlatformRecoverAuthorityTransitionException(
    message: String,
) : IllegalStateException(message)
