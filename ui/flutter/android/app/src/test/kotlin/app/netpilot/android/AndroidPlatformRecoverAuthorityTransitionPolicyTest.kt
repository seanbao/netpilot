package app.netpilot.android

import java.nio.charset.StandardCharsets
import java.security.MessageDigest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertSame
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidPlatformRecoverAuthorityTransitionPolicyTest {
    @Test
    fun absentCorruptRecoveryCommitsCommandAndFirstStoppedFenceInOneAuthorityCas() {
        val current = corruptAuthority(session = null)
        val command = command(target = null, nonce = "1")

        val commit = policy.recoverCorruptTunnelSession(
            current = current,
            command = command,
            expectedCorruptSnapshot = CORRUPT,
            resultJSON = RESULT,
            nowUnixMs = NOW,
        ).commit()
        val next = commit.transaction.authority
        val expectedStopped = AndroidPlatformHostCommandIdentityPolicy.recoverStoppedCursor(
            command.ref,
            current = null,
            nowUnixMs = NOW,
        )

        assertEquals(version(1), commit.transaction.expectedHostStateVersion)
        assertEquals(
            AndroidTunnelArtifactLifecycle.ownerFence(current.host.artifactLifecycle),
            commit.transaction.expectedArtifactFence,
        )
        assertEquals(version(2), next.host.version)
        assertEquals(AndroidHostCommandState.Committed, next.command().state)
        assertEquals(AndroidHostCommandPhase.Settled, next.command().phase)
        assertEquals(RESULT, next.command().resultJSON)
        assertTrue(next.host.effectHistories.getValue(command.ref.logicalID).isEmpty())
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stopped, next.host.artifactLifecycle.phase)
        assertEquals(expectedStopped, next.host.artifactLifecycle.durableCursor)
        assertEquals(AndroidTunnelSessionPhase.Stopped, next.host.tunnelPhase)
        assertEquals(expectedStopped, next.tunnelSession?.cursor())
        assertNull(next.corruptTunnelSnapshot)
        assertEquals(current.preferences, next.preferences)
        assertTrue(commit.transaction.artifactWrites.isEmpty())
        assertNull(commit.postCommitWork)

        val replay = policy.recoverCorruptTunnelSession(
            current = next,
            command = command.copy(ref = command.ref.copy()),
            expectedCorruptSnapshot = CORRUPT.copy(),
            resultJSON = RESULT,
            nowUnixMs = NOW + 100,
        )
        assertSame(next, (replay as AndroidPlatformStateAuthorityTransition.Replay).authority)
    }

    @Test
    fun stoppedCorruptRecoveryUsesDeterministicReplacementSuccessor() {
        val current = corruptAuthority(stoppedSession(BASELINE))
        val command = command(target = BASELINE, nonce = "2")
        val expectedStopped = AndroidPlatformHostCommandIdentityPolicy.recoverStoppedCursor(
            command.ref,
            current = BASELINE,
            nowUnixMs = NOW,
        )

        val commit = policy.recoverCorruptTunnelSession(
            current,
            command,
            expectedCorruptSnapshot = CORRUPT,
            resultJSON = RESULT,
            nowUnixMs = NOW,
        ).commit()
        val next = commit.transaction.authority

        assertEquals(BASELINE.ref.generation + 1, expectedStopped.ref.generation)
        assertEquals(1L, expectedStopped.revision)
        assertEquals(expectedStopped, next.tunnelSession?.cursor())
        assertEquals(expectedStopped, next.host.artifactLifecycle.durableCursor)
        assertEquals(AndroidTunnelSessionPhase.Stopped, next.tunnelSession?.phase)
        assertNull(next.corruptTunnelSnapshot)
        assertNull(commit.postCommitWork)
    }

    @Test
    fun staleSnapshotBaselineCommandAndReplayOutcomeAreRejected() {
        val current = corruptAuthority(session = null)
        val command = command(target = null, nonce = "3")

        assertThrows(AndroidPlatformRecoverAuthorityTransitionException::class.java) {
            policy.recoverCorruptTunnelSession(
                current,
                command,
                expectedCorruptSnapshot = CORRUPT.copy(sizeBytes = CORRUPT.sizeBytes + 1),
                resultJSON = RESULT,
                nowUnixMs = NOW,
            )
        }
        assertThrows(AndroidPlatformRecoverAuthorityTransitionException::class.java) {
            policy.recoverCorruptTunnelSession(
                corruptAuthority(
                    session = null,
                    corrupt = AndroidCorruptTunnelSnapshot("e".repeat(64), CORRUPT.sizeBytes),
                ),
                command,
                expectedCorruptSnapshot = CORRUPT,
                resultJSON = RESULT,
                nowUnixMs = NOW,
            )
        }
        assertThrows(AndroidPlatformRecoverAuthorityTransitionException::class.java) {
            policy.recoverCorruptTunnelSession(
                corruptAuthority(stoppedSession(BASELINE)),
                command,
                expectedCorruptSnapshot = CORRUPT,
                resultJSON = RESULT,
                nowUnixMs = NOW,
            )
        }

        val next = policy.recoverCorruptTunnelSession(
            current,
            command,
            expectedCorruptSnapshot = CORRUPT,
            resultJSON = RESULT,
            nowUnixMs = NOW,
        ).commit().transaction.authority
        assertThrows(AndroidHostDurableAggregateException::class.java) {
            policy.recoverCorruptTunnelSession(
                next,
                command,
                expectedCorruptSnapshot = CORRUPT,
                resultJSON = "{\"changed\":true}",
                nowUnixMs = NOW + 1,
            )
        }
    }

    @Test
    fun malformedOrWrongOperationRecoverCommandIsRejectedBeforeMutation() {
        val current = corruptAuthority(session = null)
        val valid = command(target = null, nonce = "4")

        listOf(
            valid.copy(canonicalPayload = "{}"),
            valid.copy(ref = valid.ref.copy(payloadFingerprint = "sha256:${"0".repeat(64)}")),
            valid.copy(
                ref = valid.ref.copy(operation = AndroidHostCommandOperation.UpdateUiPreferences),
            ),
        ).forEach { invalid ->
            assertThrows(AndroidPlatformRecoverAuthorityTransitionException::class.java) {
                policy.recoverCorruptTunnelSession(
                    current,
                    invalid,
                    expectedCorruptSnapshot = CORRUPT,
                    resultJSON = RESULT,
                    nowUnixMs = NOW,
                )
            }
        }
    }

    private fun corruptAuthority(
        session: AndroidTunnelSession?,
        corrupt: AndroidCorruptTunnelSnapshot = CORRUPT,
    ): AndroidPlatformStateAuthority = AndroidPlatformStateAuthorityPolicy.fromBootstrapEnvelope(
        AndroidPlatformStateEnvelope(
            hostStateVersion = version(1),
            tunnelSession = session,
            corruptTunnelSnapshot = corrupt,
            preferences = AndroidPlatformPreferences("zh-CN", false, 3),
            permissionRequests = emptyList(),
            hostCommands = emptyMap(),
            dedupeFloorUnixMs = NOW - 10_000,
        ),
    )

    private fun command(
        target: AndroidTunnelSessionCursor?,
        nonce: String,
    ): AndroidHostCommandRecord {
        val canonical = canonicalPayload(CORRUPT)
        val ref = AndroidHostCommandRef(
            logicalID = "m1:${NOW - 1_000}:${NOW + 60_000}:${nonce.repeat(32)}",
            operation = AndroidHostCommandOperation.RecoverTunnelSession,
            payloadFingerprint = "sha256:${sha256(canonical)}",
            createdUnixMs = NOW - 1_000,
            expiresUnixMs = NOW + 60_000,
        )
        return AndroidHostCommandRecord(
            ref = ref,
            canonicalPayload = canonical,
            phase = AndroidHostCommandPhase.Preparing,
            state = AndroidHostCommandState.Running,
            createdUnixMs = ref.createdUnixMs,
            updatedUnixMs = ref.createdUnixMs,
            terminalUnixMs = null,
            targetSession = target,
        )
    }

    private fun stoppedSession(cursor: AndroidTunnelSessionCursor) = AndroidTunnelSession(
        phase = AndroidTunnelSessionPhase.Stopped,
        ref = cursor.ref,
        revision = cursor.revision,
        config = null,
        configHash = null,
        profileID = null,
        smartRouting = null,
        clashPort = null,
        updatedAt = cursor.updatedUnixMs,
        runtimeApply = AndroidRuntimeApplyOutcome.notRequired(),
        configCoreStateVersion = null,
    )

    private fun canonicalPayload(snapshot: AndroidCorruptTunnelSnapshot): String =
        "{\"expected_corrupt_snapshot\":{\"sha256\":\"${snapshot.sha256}\"," +
            "\"size_bytes\":${snapshot.sizeBytes}}}"

    private fun sha256(value: String): String = MessageDigest.getInstance("SHA-256")
        .digest(value.toByteArray(StandardCharsets.UTF_8))
        .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) }

    private fun version(generation: Long) = AndroidHostStateVersion(HOST_LINEAGE, generation)

    private fun AndroidPlatformStateAuthority.command() = host.commands.values.single()

    private fun AndroidTunnelSession.cursor() = AndroidTunnelSessionCursor(ref, revision, updatedAt)

    private fun AndroidPlatformStateAuthorityTransition.commit() =
        this as AndroidPlatformStateAuthorityTransition.Commit

    private companion object {
        val policy = AndroidPlatformRecoverAuthorityTransitionPolicy
        const val NOW = 1_735_689_600_000L
        const val HOST_LINEAGE = "h1:11111111111111111111111111111111"
        const val RESULT = "{\"recovered\":true}"
        val CORRUPT = AndroidCorruptTunnelSnapshot("d".repeat(64), 4_096)
        val BASELINE = AndroidTunnelSessionCursor(
            ref = AndroidTunnelSessionRef("a".repeat(64), 7),
            revision = 9,
            updatedUnixMs = NOW - 100,
        )
    }
}
