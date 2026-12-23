package app.netpilot.android

/** Pure full-Authority transactions for preference mutations and their durable side effects. */
internal object AndroidPlatformPreferencesAuthorityTransitionPolicy {
    /**
     * Updates UI preferences while preserving the exact smart-routing value supplied by
     * the complete preference projection. A missing preference row is initialized at generation 1.
     */
    fun updateUiPreferences(
        current: AndroidPlatformStateAuthority,
        command: AndroidHostCommandRecord,
        expectedHostStateVersion: AndroidHostStateVersion,
        expectedPreferencesGeneration: Long,
        newLanguageTag: String,
        smartRouting: Boolean,
        quickSettingsHintAcknowledged: Boolean? = null,
        profileIntroductionSha256: String? = null,
        startupSelfTestDisabled: Boolean? = null,
        publishEffectID: String,
        nowUnixMs: Long,
    ): AndroidPlatformStateAuthorityTransition {
        requireCommand(
            command = command,
            operation = AndroidHostCommandOperation.UpdateUiPreferences,
            expectedTunnel = null,
        )
        current.preferences?.let { preferences ->
            if (preferences.smartRouting != smartRouting) {
                fail("UpdateUiPreferences cannot mutate smart routing")
            }
        }
        val desired = desiredPreferences(
            expectedGeneration = expectedPreferencesGeneration,
            languageTag = newLanguageTag,
            smartRouting = smartRouting,
            quickSettingsHintAcknowledged = quickSettingsHintAcknowledged
                ?: current.preferences?.quickSettingsHintAcknowledged
                ?: false,
            startupSelfTestDisabled = startupSelfTestDisabled ?: current.preferences?.startupSelfTestDisabled ?: false,
            profileIntroductionSha256 = profileIntroductionSha256
                ?: current.preferences?.profileIntroductionSha256.orEmpty(),
        )
        return reserveAndPublishNotification(
            current = current,
            command = command,
            expectedHostStateVersion = expectedHostStateVersion,
            expectedPreferencesGeneration = expectedPreferencesGeneration,
            desired = desired,
            publishEffectID = publishEffectID,
            nowUnixMs = nowUnixMs,
        )
    }

    /**
     * Applies smart routing without native work only when no live or transitional tunnel exists.
     * Active/pending/corrupt/transitional states must enter the separate reload/recovery policy.
     */
    fun applyTunnelPreferencesWithoutReload(
        current: AndroidPlatformStateAuthority,
        command: AndroidHostCommandRecord,
        expectedHostStateVersion: AndroidHostStateVersion,
        expectedPreferencesGeneration: Long,
        newSmartRouting: Boolean,
        resultJSON: String,
        nowUnixMs: Long,
    ): AndroidPlatformStateAuthorityTransition {
        requireQuiescentTunnel(current)
        val preferences = current.preferences
            ?: fail("ApplyTunnelPreferences requires an initialized language preference")
        requireCommand(
            command = command,
            operation = AndroidHostCommandOperation.ApplyTunnelPreferences,
            expectedTunnel = current.tunnelSession?.cursor(),
        )
        val desired = preferences.copy(
            smartRouting = newSmartRouting,
            generation = nextPreferencesGeneration(expectedPreferencesGeneration),
        )
        return reserveAndCompleteWithoutEffect(
            current = current,
            command = command,
            expectedHostStateVersion = expectedHostStateVersion,
            expectedPreferencesGeneration = expectedPreferencesGeneration,
            desired = desired,
            resultJSON = resultJSON,
            nowUnixMs = nowUnixMs,
        )
    }

    private fun reserveAndPublishNotification(
        current: AndroidPlatformStateAuthority,
        command: AndroidHostCommandRecord,
        expectedHostStateVersion: AndroidHostStateVersion,
        expectedPreferencesGeneration: Long,
        desired: AndroidPlatformPreferences,
        publishEffectID: String,
        nowUnixMs: Long,
    ): AndroidPlatformStateAuthorityTransition {
        val candidate = AndroidHostDurableAggregatePolicy.reserveAndEnqueue(
            aggregate = current.host,
            command = command,
            firstEffect = AndroidHostDurableEffectSpec(
                effectID = publishEffectID,
                kind = AndroidHostCommandEffectKind.PublishNotification,
            ),
            nowUnixMs = nowUnixMs,
        )
        if (!candidate.changed) {
            requireReplay(
                current = current,
                expectedHostStateVersion = expectedHostStateVersion,
                expectedPreferencesGeneration = expectedPreferencesGeneration,
                desired = desired,
            )
            requireNotificationReplay(current, command, publishEffectID)
            return AndroidPlatformStateAuthorityTransition.Replay(current)
        }
        requireMutationFence(
            current = current,
            candidate = candidate,
            expectedHostStateVersion = expectedHostStateVersion,
            expectedPreferencesGeneration = expectedPreferencesGeneration,
        )
        val next = AndroidPlatformStateAuthority(
            host = candidate.next,
            tunnelSession = current.tunnelSession,
            corruptTunnelSnapshot = current.corruptTunnelSnapshot,
            preferences = desired,
            permissionRequests = current.permissionRequests,
            dedupeFloorUnixMs = candidate.next.dedupeFloorUnixMs,
        )
        val effect = next.host.effectHistories[command.ref.logicalID]
            .orEmpty()
            .singleOrNull { it.effectID == publishEffectID }
            ?: fail("notification preference mutation omitted its durable effect")
        return AndroidPlatformStateAuthorityTransition.Commit(
            transaction = AndroidPlatformStateAuthorityCommit(
                expectedHostStateVersion = candidate.expectedVersion,
                expectedArtifactFence = candidate.expectedArtifactFence,
                authority = next,
                artifactWrites = emptyList(),
            ),
            postCommitWork = AndroidPlatformStatePostCommitWorkTicket(
                committedHostStateVersion = next.host.version,
                commandRef = effect.commandRef,
                effectID = effect.effectID,
                kind = effect.kind,
            ),
        )
    }

    private fun reserveAndCompleteWithoutEffect(
        current: AndroidPlatformStateAuthority,
        command: AndroidHostCommandRecord,
        expectedHostStateVersion: AndroidHostStateVersion,
        expectedPreferencesGeneration: Long,
        desired: AndroidPlatformPreferences,
        resultJSON: String,
        nowUnixMs: Long,
    ): AndroidPlatformStateAuthorityTransition {
        val candidate = AndroidHostDurableAggregatePolicy.reserveAndComplete(
            aggregate = current.host,
            command = command,
            resultJSON = resultJSON,
            nowUnixMs = nowUnixMs,
        )
        if (!candidate.changed) {
            requireReplay(
                current = current,
                expectedHostStateVersion = expectedHostStateVersion,
                expectedPreferencesGeneration = expectedPreferencesGeneration,
                desired = desired,
            )
            return AndroidPlatformStateAuthorityTransition.Replay(current)
        }
        requireMutationFence(
            current = current,
            candidate = candidate,
            expectedHostStateVersion = expectedHostStateVersion,
            expectedPreferencesGeneration = expectedPreferencesGeneration,
        )
        val next = AndroidPlatformStateAuthority(
            host = candidate.next,
            tunnelSession = current.tunnelSession,
            corruptTunnelSnapshot = current.corruptTunnelSnapshot,
            preferences = desired,
            permissionRequests = current.permissionRequests,
            dedupeFloorUnixMs = candidate.next.dedupeFloorUnixMs,
        )
        return AndroidPlatformStateAuthorityTransition.Commit(
            transaction = AndroidPlatformStateAuthorityCommit(
                expectedHostStateVersion = candidate.expectedVersion,
                expectedArtifactFence = candidate.expectedArtifactFence,
                authority = next,
                artifactWrites = emptyList(),
            ),
            postCommitWork = null,
        )
    }

    private fun requireNotificationReplay(
        current: AndroidPlatformStateAuthority,
        command: AndroidHostCommandRecord,
        publishEffectID: String,
    ) {
        val durable = current.host.commands[command.ref.logicalID]
        val effect = current.host.effectHistories[command.ref.logicalID]
            .orEmpty()
            .singleOrNull()
            ?: fail("UpdateUiPreferences replay omitted its notification effect")
        if (
            durable?.ref != command.ref ||
            durable.canonicalPayload != command.canonicalPayload ||
            effect.effectID != publishEffectID ||
            effect.ordinal != 1L ||
            effect.commandRef != command.ref ||
            effect.kind != AndroidHostCommandEffectKind.PublishNotification ||
            effect.targetSession != null ||
            effect.desiredSession != null ||
            effect.desiredArtifact != null ||
            effect.appliedArtifact != null ||
            effect.cleanupTarget != null
        ) {
            fail("UpdateUiPreferences replay does not retain its exact notification effect")
        }
    }

    private fun requireMutationFence(
        current: AndroidPlatformStateAuthority,
        candidate: AndroidHostDurableCasCandidate,
        expectedHostStateVersion: AndroidHostStateVersion,
        expectedPreferencesGeneration: Long,
    ) {
        if (
            current.host.version != expectedHostStateVersion ||
            candidate.expectedVersion != expectedHostStateVersion ||
            candidate.expectedArtifactFence !=
            AndroidTunnelArtifactLifecycle.ownerFence(current.host.artifactLifecycle) ||
            current.preferences.generationOrZero() != expectedPreferencesGeneration
        ) {
            fail("preference mutation compare-and-set fence is stale")
        }
    }

    private fun requireReplay(
        current: AndroidPlatformStateAuthority,
        expectedHostStateVersion: AndroidHostStateVersion,
        expectedPreferencesGeneration: Long,
        desired: AndroidPlatformPreferences,
    ) {
        val expectedCommittedVersion = nextHostVersion(expectedHostStateVersion)
        if (
            !current.host.version.sameLineage(expectedCommittedVersion) ||
            current.host.version.generation < expectedCommittedVersion.generation ||
            desired.generation != nextPreferencesGeneration(expectedPreferencesGeneration) ||
            current.preferences == null ||
            requireNotNull(current.preferences).generation < desired.generation ||
            (current.preferences.generation == desired.generation && current.preferences != desired)
        ) {
            fail("preference mutation replay differs from its exact committed outcome")
        }
    }

    private fun requireCommand(
        command: AndroidHostCommandRecord,
        operation: AndroidHostCommandOperation,
        expectedTunnel: AndroidTunnelSessionCursor?,
    ) {
        if (
            command.ref.operation != operation ||
            command.phase != AndroidHostCommandPhase.Preparing ||
            command.state != AndroidHostCommandState.Running ||
            command.terminalUnixMs != null ||
            command.resultJSON != null ||
            command.error != null ||
            command.targetSession != expectedTunnel
        ) {
            fail("preference mutation command is not the exact canonical reservation")
        }
    }

    private fun requireQuiescentTunnel(current: AndroidPlatformStateAuthority) {
        val allowed = when (current.tunnelSession?.phase) {
            null ->
                current.corruptTunnelSnapshot == null &&
                    current.host.artifactLifecycle.phase == AndroidTunnelArtifactLifecyclePhase.Empty
            AndroidTunnelSessionPhase.Stopped ->
                current.corruptTunnelSnapshot == null &&
                    current.host.artifactLifecycle.phase == AndroidTunnelArtifactLifecyclePhase.Stopped
            AndroidTunnelSessionPhase.PendingPermission,
            AndroidTunnelSessionPhase.Active,
            -> false
        }
        if (!allowed) {
            fail("ApplyTunnelPreferences requires an absent or quiescent stopped tunnel")
        }
    }

    private fun desiredPreferences(
        expectedGeneration: Long,
        languageTag: String,
        smartRouting: Boolean,
        quickSettingsHintAcknowledged: Boolean,
        profileIntroductionSha256: String,
        startupSelfTestDisabled: Boolean,
    ): AndroidPlatformPreferences = AndroidPlatformPreferences(
        languageTag = languageTag,
        smartRouting = smartRouting,
        generation = nextPreferencesGeneration(expectedGeneration),
        quickSettingsHintAcknowledged = quickSettingsHintAcknowledged,
        profileIntroductionSha256 = profileIntroductionSha256,
        startupSelfTestDisabled = startupSelfTestDisabled,
    )

    private fun nextPreferencesGeneration(generation: Long): Long {
        if (generation < 0 || generation == Long.MAX_VALUE) {
            fail("expected preference generation cannot advance")
        }
        return generation + 1
    }

    private fun nextHostVersion(version: AndroidHostStateVersion): AndroidHostStateVersion {
        if (version.generation == Long.MAX_VALUE) fail("expected HostStateVersion cannot advance")
        return AndroidHostStateVersion(version.lineage, version.generation + 1)
    }

    private fun AndroidPlatformPreferences?.generationOrZero(): Long = this?.generation ?: 0

    private fun AndroidTunnelSession.cursor() = AndroidTunnelSessionCursor(
        ref = ref,
        revision = revision,
        updatedUnixMs = updatedAt,
    )

    private fun fail(message: String): Nothing =
        throw AndroidPlatformPreferencesAuthorityTransitionException(message)
}

internal class AndroidPlatformPreferencesAuthorityTransitionException(
    message: String,
) : IllegalStateException(message)
