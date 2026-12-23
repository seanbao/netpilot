package app.netpilot.android

import java.nio.charset.StandardCharsets
import java.security.MessageDigest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertSame
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidPlatformPreferencesAuthorityTransitionPolicyTest {
    @Test
    fun `UpdateUiPreferences commits preference and Ready notification in one CAS`() {
        val corrupt = AndroidCorruptTunnelSnapshot("d".repeat(64), 41)
        val current = absentAuthority(preferences(), corrupt)
        val command = command(AndroidHostCommandOperation.UpdateUiPreferences, null, nonce = "1")
        val publishEffectID = effectID(command)

        val transition = policy.updateUiPreferences(
            current = current,
            command = command,
            expectedHostStateVersion = version(1),
            expectedPreferencesGeneration = 3,
            newLanguageTag = "en-US",
            smartRouting = false,
            quickSettingsHintAcknowledged = true,
            publishEffectID = publishEffectID,
            nowUnixMs = NOW,
        )
        val commit = transition.commit()
        val next = commit.transaction.authority

        assertEquals(version(1), commit.transaction.expectedHostStateVersion)
        assertEquals(
            AndroidTunnelArtifactLifecycle.ownerFence(current.host.artifactLifecycle),
            commit.transaction.expectedArtifactFence,
        )
        assertEquals(version(2), next.host.version)
        assertEquals(AndroidPlatformPreferences("en-US", false, 4, true), next.preferences)
        assertNull(next.tunnelSession)
        assertEquals(corrupt, next.corruptTunnelSnapshot)
        assertEquals(current.host.artifactLifecycle, next.host.artifactLifecycle)
        assertEquals(AndroidHostCommandState.Running, next.command().state)
        assertEquals(AndroidHostCommandPhase.Dispatched, next.command().phase)
        assertNull(next.command().resultJSON)
        val effect = next.host.effectHistories.values.single().single()
        assertEquals(publishEffectID, effect.effectID)
        assertEquals(AndroidHostCommandEffectKind.PublishNotification, effect.kind)
        assertEquals(AndroidHostCommandEffectState.Ready, effect.state)
        assertTrue(commit.transaction.artifactWrites.isEmpty())
        assertEquals(
            AndroidPlatformStatePostCommitWorkTicket(
                committedHostStateVersion = version(2),
                commandRef = command.ref,
                effectID = publishEffectID,
                kind = AndroidHostCommandEffectKind.PublishNotification,
            ),
            commit.postCommitWork,
        )

        val replay = policy.updateUiPreferences(
            current = next,
            command = command,
            expectedHostStateVersion = version(1),
            expectedPreferencesGeneration = 3,
            newLanguageTag = "en-US",
            smartRouting = false,
            quickSettingsHintAcknowledged = true,
            publishEffectID = publishEffectID,
            nowUnixMs = NOW + 20,
        )
        assertSame(next, (replay as AndroidPlatformStateAuthorityTransition.Replay).authority)

        val advancedCommand = command(
            AndroidHostCommandOperation.UpdateUiPreferences,
            null,
            nonce = "9",
        )
        val advanced = policy.updateUiPreferences(
            current = next,
            command = advancedCommand,
            expectedHostStateVersion = version(2),
            expectedPreferencesGeneration = 4,
            newLanguageTag = "zh-CN",
            smartRouting = false,
            publishEffectID = effectID(advancedCommand),
            nowUnixMs = NOW + 30,
        ).commit().transaction.authority
        assertTrue(requireNotNull(advanced.preferences).quickSettingsHintAcknowledged)
        val lateReplay = policy.updateUiPreferences(
            current = advanced,
            command = command,
            expectedHostStateVersion = version(1),
            expectedPreferencesGeneration = 3,
            newLanguageTag = "en-US",
            smartRouting = false,
            quickSettingsHintAcknowledged = true,
            publishEffectID = publishEffectID,
            nowUnixMs = NOW + 40,
        )
        assertSame(advanced, (lateReplay as AndroidPlatformStateAuthorityTransition.Replay).authority)
    }

    @Test
    fun `UpdateUiPreferences initializes an absent preference row at generation one`() {
        val current = absentAuthority(preferences = null)
        val command = command(AndroidHostCommandOperation.UpdateUiPreferences, null, nonce = "2")

        val next = policy.updateUiPreferences(
            current,
            command,
            expectedHostStateVersion = version(1),
            expectedPreferencesGeneration = 0,
            newLanguageTag = "zh-CN",
            smartRouting = true,
            publishEffectID = effectID(command),
            nowUnixMs = NOW,
        ).commit().transaction.authority

        assertEquals(AndroidPlatformPreferences("zh-CN", true, 1), next.preferences)
        assertEquals(version(2), next.host.version)
        assertEquals(AndroidHostCommandEffectState.Ready, next.host.effectHistories.values.single().single().state)
    }

    @Test
    fun `startup preference survives unrelated writes and explicit false clears the opt-out`() {
        val initial = preferences().copy(quickSettingsHintAcknowledged = true,
            profileIntroductionSha256 = "ab".repeat(32))
        var current = absentAuthority(initial)
        for ((index, disabled) in listOf(true, null, false).withIndex()) {
            val previous = requireNotNull(current.preferences)
            val command = command(AndroidHostCommandOperation.UpdateUiPreferences, null, (index + 1).toString())
            current = policy.updateUiPreferences(
                current = current,
                command = command,
                expectedHostStateVersion = current.host.version,
                expectedPreferencesGeneration = previous.generation,
                newLanguageTag = "en-US",
                smartRouting = previous.smartRouting,
                startupSelfTestDisabled = disabled,
                publishEffectID = effectID(command),
                nowUnixMs = NOW + previous.generation,
            ).commit().transaction.authority
            assertEquals(initial.copy(languageTag = "en-US", generation = previous.generation + 1,
                startupSelfTestDisabled = index != 2), current.preferences)
        }
    }

    @Test
    fun `profile guide patch is preserved by omitted preference updates and cleared explicitly`() {
        val current = absentAuthority(preferences().copy(quickSettingsHintAcknowledged = true))
        val checkpoint = "a9b8c7d6".repeat(8)

        fun update(
            authority: AndroidPlatformStateAuthority,
            nonce: String,
            languageTag: String,
            introduction: String? = null,
        ): AndroidPlatformStateAuthority {
            val before = requireNotNull(authority.preferences)
            val command = command(AndroidHostCommandOperation.UpdateUiPreferences, null, nonce)
            return policy.updateUiPreferences(
                current = authority,
                command = command,
                expectedHostStateVersion = authority.host.version,
                expectedPreferencesGeneration = before.generation,
                newLanguageTag = languageTag,
                smartRouting = before.smartRouting,
                profileIntroductionSha256 = introduction,
                publishEffectID = effectID(command),
                nowUnixMs = NOW + before.generation,
            ).commit().transaction.authority
        }

        val registered = update(current, "1", "zh-CN", checkpoint)
        val changedLanguage = update(registered, "2", "en-US")
        assertEquals(
            AndroidPlatformPreferences("en-US", false, 5, true, checkpoint),
            changedLanguage.preferences,
        )
        val cleared = update(changedLanguage, "3", "en-US", "")
        assertEquals(AndroidPlatformPreferences("en-US", false, 6, true), cleared.preferences)

        val original = command(AndroidHostCommandOperation.UpdateUiPreferences, null, nonce = "1")
        val replay = policy.updateUiPreferences(
            current = cleared,
            command = original,
            expectedHostStateVersion = current.host.version,
            expectedPreferencesGeneration = 3,
            newLanguageTag = "zh-CN",
            smartRouting = false,
            profileIntroductionSha256 = checkpoint,
            publishEffectID = effectID(original),
            nowUnixMs = NOW + 12,
        )
        assertSame(cleared, (replay as AndroidPlatformStateAuthorityTransition.Replay).authority)
    }

    @Test
    fun `preference mutation rejects stale Host preference and complete-value fences`() {
        val current = absentAuthority(preferences())
        val staleHostCommand = command(
            AndroidHostCommandOperation.UpdateUiPreferences,
            null,
            nonce = "3",
        )

        assertThrows(AndroidPlatformPreferencesAuthorityTransitionException::class.java) {
            policy.updateUiPreferences(
                current,
                staleHostCommand,
                expectedHostStateVersion = version(9),
                expectedPreferencesGeneration = 3,
                newLanguageTag = "en",
                smartRouting = false,
                publishEffectID = effectID(staleHostCommand),
                nowUnixMs = NOW,
            )
        }
        val stalePreferencesCommand = command(
            AndroidHostCommandOperation.UpdateUiPreferences,
            null,
            nonce = "4",
        )
        assertThrows(AndroidPlatformPreferencesAuthorityTransitionException::class.java) {
            policy.updateUiPreferences(
                current,
                stalePreferencesCommand,
                expectedHostStateVersion = version(1),
                expectedPreferencesGeneration = 2,
                newLanguageTag = "en",
                smartRouting = false,
                publishEffectID = effectID(stalePreferencesCommand),
                nowUnixMs = NOW,
            )
        }
        val smartRoutingCommand = command(
            AndroidHostCommandOperation.UpdateUiPreferences,
            null,
            nonce = "5",
        )
        assertThrows(AndroidPlatformPreferencesAuthorityTransitionException::class.java) {
            policy.updateUiPreferences(
                current,
                smartRoutingCommand,
                expectedHostStateVersion = version(1),
                expectedPreferencesGeneration = 3,
                newLanguageTag = "en",
                smartRouting = true,
                publishEffectID = effectID(smartRoutingCommand),
                nowUnixMs = NOW,
            )
        }
    }

    @Test
    fun `ApplyTunnelPreferences without reload supports absent and stopped exact baselines`() {
        val checkpoint = "d".repeat(64)
        val absent = absentAuthority(preferences().copy(profileIntroductionSha256 = checkpoint))
        val absentCommand = command(
            AndroidHostCommandOperation.ApplyTunnelPreferences,
            target = null,
            nonce = "6",
        )
        val absentCommit = policy.applyTunnelPreferencesWithoutReload(
            absent,
            absentCommand,
            expectedHostStateVersion = version(1),
            expectedPreferencesGeneration = 3,
            newSmartRouting = true,
            resultJSON = RESULT,
            nowUnixMs = NOW,
        ).commit()
        val absentNext = absentCommit.transaction.authority

        assertEquals(
            AndroidPlatformPreferences("zh-CN", true, 4, profileIntroductionSha256 = checkpoint),
            absentNext.preferences,
        )
        assertNull(absentNext.tunnelSession)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Empty, absentNext.host.artifactLifecycle.phase)

        val stopped = stoppedAuthority()
        val stoppedCommand = command(
            AndroidHostCommandOperation.ApplyTunnelPreferences,
            target = STOPPED_CURSOR,
            nonce = "7",
        )
        val stoppedCommit = policy.applyTunnelPreferencesWithoutReload(
            stopped,
            stoppedCommand,
            expectedHostStateVersion = version(1),
            expectedPreferencesGeneration = 3,
            newSmartRouting = true,
            resultJSON = RESULT,
            nowUnixMs = NOW,
        ).commit()
        val stoppedNext = stoppedCommit.transaction.authority

        assertEquals(version(2), stoppedNext.host.version)
        assertEquals(AndroidPlatformPreferences("zh-CN", true, 4), stoppedNext.preferences)
        assertEquals(stopped.tunnelSession, stoppedNext.tunnelSession)
        assertEquals(stopped.host.artifactLifecycle, stoppedNext.host.artifactLifecycle)
        assertEquals(AndroidHostCommandState.Committed, stoppedNext.command().state)
        assertNull(stoppedCommit.postCommitWork)

        val replay = policy.applyTunnelPreferencesWithoutReload(
            stoppedNext,
            stoppedCommand,
            expectedHostStateVersion = version(1),
            expectedPreferencesGeneration = 3,
            newSmartRouting = true,
            resultJSON = RESULT,
            nowUnixMs = NOW + 20,
        )
        assertSame(
            stoppedNext,
            (replay as AndroidPlatformStateAuthorityTransition.Replay).authority,
        )
    }

    @Test
    fun `ApplyTunnelPreferences rejects active corrupt and mismatched stopped baselines`() {
        val active = activeAuthority()
        assertThrows(AndroidPlatformPreferencesAuthorityTransitionException::class.java) {
            policy.applyTunnelPreferencesWithoutReload(
                active,
                command(
                    AndroidHostCommandOperation.ApplyTunnelPreferences,
                    ACTIVE_CURSOR,
                    nonce = "8",
                ),
                expectedHostStateVersion = version(1),
                expectedPreferencesGeneration = 3,
                newSmartRouting = true,
                resultJSON = RESULT,
                nowUnixMs = NOW,
            )
        }

        val corrupt = absentAuthority(
            preferences(),
            AndroidCorruptTunnelSnapshot("e".repeat(64), 9),
        )
        assertThrows(AndroidPlatformPreferencesAuthorityTransitionException::class.java) {
            policy.applyTunnelPreferencesWithoutReload(
                corrupt,
                command(AndroidHostCommandOperation.ApplyTunnelPreferences, null, nonce = "9"),
                expectedHostStateVersion = version(1),
                expectedPreferencesGeneration = 3,
                newSmartRouting = true,
                resultJSON = RESULT,
                nowUnixMs = NOW,
            )
        }

        val stopped = stoppedAuthority()
        assertThrows(AndroidPlatformPreferencesAuthorityTransitionException::class.java) {
            policy.applyTunnelPreferencesWithoutReload(
                stopped,
                command(AndroidHostCommandOperation.ApplyTunnelPreferences, null, nonce = "a"),
                expectedHostStateVersion = version(1),
                expectedPreferencesGeneration = 3,
                newSmartRouting = true,
                resultJSON = RESULT,
                nowUnixMs = NOW,
            )
        }
    }

    private fun absentAuthority(
        preferences: AndroidPlatformPreferences?,
        corrupt: AndroidCorruptTunnelSnapshot? = null,
    ) = AndroidPlatformStateAuthorityPolicy.fromBootstrapEnvelope(
        AndroidPlatformStateEnvelope(
            hostStateVersion = version(1),
            tunnelSession = null,
            corruptTunnelSnapshot = corrupt,
            preferences = preferences,
            permissionRequests = emptyList(),
            hostCommands = emptyMap(),
            dedupeFloorUnixMs = 0,
        ),
    )

    private fun stoppedAuthority() = AndroidPlatformStateAuthorityPolicy.fromBootstrapEnvelope(
        AndroidPlatformStateEnvelope(
            hostStateVersion = version(1),
            tunnelSession = stoppedSession(),
            preferences = preferences(),
            permissionRequests = emptyList(),
            hostCommands = emptyMap(),
            dedupeFloorUnixMs = 0,
        ),
    )

    private fun activeAuthority(): AndroidPlatformStateAuthority {
        val config = "{}"
        val bytes = config.toByteArray(StandardCharsets.UTF_8)
        val descriptor = AndroidTunnelArtifactDescriptor(
            AndroidTunnelArtifactContentIdentity(sha256(bytes), bytes.size.toLong()),
            AndroidTunnelArtifactProvenance(CORE_VERSION, smartRouting = false),
        )
        val session = AndroidTunnelSession(
            phase = AndroidTunnelSessionPhase.Active,
            ref = ACTIVE_CURSOR.ref,
            revision = ACTIVE_CURSOR.revision,
            config = config,
            configHash = descriptor.sha256,
            profileID = "profile-active",
            smartRouting = false,
            clashPort = 7890,
            updatedAt = ACTIVE_CURSOR.updatedUnixMs,
            runtimeApply = AndroidRuntimeApplyOutcome.applied(CORE_VERSION),
            configCoreStateVersion = CORE_VERSION,
        )
        val host = AndroidHostDurableAggregate(
            version = version(1),
            commands = emptyMap(),
            effectHistories = emptyMap(),
            lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(null, null),
            artifactLifecycle = AndroidTunnelArtifactLifecycle.restoreStable(
                AndroidTunnelArtifactOwner(ACTIVE_CURSOR, descriptor),
            ),
            tunnelPhase = AndroidTunnelSessionPhase.Active,
        )
        return AndroidPlatformStateAuthority(
            host = host,
            tunnelSession = session,
            corruptTunnelSnapshot = null,
            preferences = preferences(),
            permissionRequests = emptyList(),
            dedupeFloorUnixMs = 0,
        )
    }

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
        runtimeApply = AndroidRuntimeApplyOutcome.notRequired(),
        configCoreStateVersion = null,
    )

    private fun preferences() = AndroidPlatformPreferences("zh-CN", false, 3)

    private fun command(
        operation: AndroidHostCommandOperation,
        target: AndroidTunnelSessionCursor?,
        nonce: String,
    ): AndroidHostCommandRecord {
        val payload = "{}"
        val ref = AndroidHostCommandRef(
            logicalID = "m1:${NOW - 1_000}:${NOW + 60_000}:${nonce.repeat(32)}",
            operation = operation,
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
            targetSession = target,
        )
    }

    private fun AndroidPlatformStateAuthorityTransition.commit() =
        this as AndroidPlatformStateAuthorityTransition.Commit

    private fun AndroidPlatformStateAuthority.command() = host.commands.values.single()

    private fun effectID(command: AndroidHostCommandRecord): String =
        AndroidPlatformHostCommandIdentityPolicy.effectID(command.ref, 1)

    private fun version(generation: Long) = AndroidHostStateVersion(HOST_LINEAGE, generation)

    private fun sha256(bytes: ByteArray): String = MessageDigest.getInstance("SHA-256")
        .digest(bytes)
        .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) }

    private companion object {
        val policy = AndroidPlatformPreferencesAuthorityTransitionPolicy
        const val NOW = 3_000_000L
        const val RESULT = "{\"ok\":true}"
        const val HOST_LINEAGE = "h1:44444444444444444444444444444444"
        val CORE_VERSION = AndroidCoreStateVersion("s1:55555555555555555555555555555555", 8)
        val STOPPED_CURSOR = AndroidTunnelSessionCursor(
            AndroidTunnelSessionRef("6".repeat(64), 1),
            revision = 1,
            updatedUnixMs = NOW - 100,
        )
        val ACTIVE_CURSOR = AndroidTunnelSessionCursor(
            AndroidTunnelSessionRef("7".repeat(64), 1),
            revision = 1,
            updatedUnixMs = NOW - 100,
        )
    }
}
