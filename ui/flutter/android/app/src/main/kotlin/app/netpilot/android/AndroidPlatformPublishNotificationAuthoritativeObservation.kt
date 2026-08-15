package app.netpilot.android

/** Framework boundary used by reconciliation; it returns observations, never Host expectations. */
internal fun interface AndroidPlatformActiveNotificationSnapshotPort {
    fun snapshots(): List<AndroidPlatformActiveNotificationSnapshot>
}

/**
 * Authoritative observer for an uncertain PublishNotification effect.
 *
 * A receipt is accepted only when its stamp names a retained exact claim in the current Authority,
 * its rendered content matches its content hash, and its preference/Host versions are bounded by
 * that Authority. A later valid notification effect may cover an older one, which prevents a
 * superseded language update from remaining Unknown forever. Absence is the defined no-active
 * Applied result. A malformed, foreign, future, or unqueryable receipt remains Unknown.
 */
internal class AndroidPlatformPublishNotificationAuthoritativeObservationPort(
    private val notificationID: Int,
    private val activeNotifications: AndroidPlatformActiveNotificationSnapshotPort,
) : AndroidPlatformOutboxKindAuthoritativeObservationPort {
    init {
        require(notificationID > 0) { "notification observer ID is invalid" }
    }

    override fun observe(
        request: AndroidPlatformOutboxObservationRequest,
    ): AndroidPlatformOutboxAuthoritativeObservation {
        val effect = request.effect
        if (effect.kind != AndroidHostCommandEffectKind.PublishNotification) {
            return stillUnknown(effect, "notification observer received another effect kind")
        }
        val claim = runCatching { effect.retainedNotificationClaim() }.getOrElse { failure ->
            return stillUnknown(effect, failure.message ?: "notification claim is unavailable")
        }
        val claimFingerprint = AndroidHostCommandEffectPolicy.claimFingerprint(claim)
        val targetGeneration = runCatching {
            AndroidPlatformNotificationReceiptPolicy.desiredPreferencesGeneration(
                requireNotNull(request.authority.host.commands[claim.commandRef.logicalID]) {
                    "notification command is absent"
                },
            )
        }.getOrElse { failure ->
            return stillUnknown(effect, failure.message ?: "notification command is invalid")
        }
        val snapshots = try {
            activeNotifications.snapshots()
        } catch (failure: Throwable) {
            return stillUnknown(
                effect,
                AndroidRuntimeApplyOutcome.sanitizeError(
                    "active notification query failed: " +
                        (failure.message ?: failure.javaClass.simpleName),
                ),
            )
        }
        val candidates = snapshots.filter { it.notificationID == notificationID }
        if (candidates.isEmpty()) {
            return AndroidPlatformOutboxAuthoritativeObservation.Applied(
                externalWitnessID = AndroidPlatformNotificationReceiptPolicy.noActiveWitness(
                    claimFingerprint,
                ),
            )
        }
        if (candidates.size != 1) {
            return stillUnknown(effect, "active notification ID is ambiguous")
        }
        val active = candidates.single()
        val stamp = active.stamp
            ?: return stillUnknown(effect, "active notification stamp is absent")
        val receiptHash = AndroidPlatformNotificationReceiptPolicy
            .selfConsistentReceiptHash(active)
            ?: return stillUnknown(effect, "active notification content does not match its stamp")
        if (!AndroidPlatformNotificationReceiptPolicy.isKnownForegroundContent(active)) {
            return stillUnknown(effect, "active notification content is not a NetPilot foreground state")
        }
        val currentPreferences = request.authority.preferences
            ?: return stillUnknown(effect, "current notification preferences are absent")
        val currentStopTarget = AndroidVpnNotificationStopTarget.active(request.authority)
        if (stamp.stopTarget == null || stamp.stopTarget != currentStopTarget) {
            return stillUnknown(
                effect,
                "active notification Stop target does not match the current tunnel generation",
            )
        }
        if (
            !stamp.hostStateVersion.sameLineage(request.authority.host.version) ||
            stamp.hostStateVersion.generation > request.authority.host.version.generation ||
            stamp.preferencesGeneration < targetGeneration ||
            stamp.preferencesGeneration > currentPreferences.generation
        ) {
            return stillUnknown(effect, "active notification receipt has an invalid Authority fence")
        }
        if (
            stamp.preferencesGeneration == currentPreferences.generation &&
            !AndroidPlatformNotificationReceiptPolicy.isForegroundContentForLanguage(
                active,
                currentPreferences.languageTag,
            )
        ) {
            return stillUnknown(
                effect,
                "active notification content does not match the current Authority language",
            )
        }

        if (
            stamp.effectID == effect.effectID &&
            stamp.claimFingerprint == claimFingerprint
        ) {
            return AndroidPlatformOutboxAuthoritativeObservation.Applied(
                AndroidPlatformNotificationReceiptPolicy.exactWitness(receiptHash),
            )
        }

        val coveringEffect = request.authority.host.effectHistories.values
            .asSequence()
            .flatten()
            .singleOrNull { candidate -> candidate.effectID == stamp.effectID }
            ?: return stillUnknown(effect, "active notification receipt names an unknown effect")
        val coveringClaim = runCatching { coveringEffect.retainedNotificationClaim() }
            .getOrElse { failure ->
                return stillUnknown(
                    effect,
                    failure.message ?: "covering notification claim is unavailable",
                )
            }
        if (
            coveringEffect.kind != AndroidHostCommandEffectKind.PublishNotification ||
            AndroidHostCommandEffectPolicy.claimFingerprint(coveringClaim) != stamp.claimFingerprint
        ) {
            return stillUnknown(effect, "active notification covering claim does not match its stamp")
        }
        val coveringCommand = request.authority.host.commands[coveringEffect.commandRef.logicalID]
            ?: return stillUnknown(effect, "covering notification command is absent")
        val coveringGeneration = runCatching {
            AndroidPlatformNotificationReceiptPolicy.desiredPreferencesGeneration(coveringCommand)
        }
            .getOrElse { failure ->
                return stillUnknown(
                    effect,
                    failure.message ?: "covering notification command is invalid",
                )
            }
        if (stamp.preferencesGeneration < coveringGeneration) {
            return stillUnknown(effect, "active notification predates its stamped preference update")
        }
        // The stamped worker always renders the Authority preference generation it names. A
        // retained older effect that ran later can therefore cover this effect too; requiring the
        // stamped command itself to be newer would strand crash recovery after retry reordering.
        return AndroidPlatformOutboxAuthoritativeObservation.Applied(
            AndroidPlatformNotificationReceiptPolicy.coveredWitness(receiptHash),
        )
    }

    private fun stillUnknown(
        effect: AndroidHostCommandEffect,
        detail: String,
    ): AndroidPlatformOutboxAuthoritativeObservation.StillUnknown {
        val digest = runCatching {
            AndroidHostCommandEffectPolicy.claimFingerprint(effect.retainedNotificationClaim())
        }.getOrDefault("sha256:${"0".repeat(64)}")
        return AndroidPlatformOutboxAuthoritativeObservation.StillUnknown(
            externalWitnessID = AndroidPlatformNotificationReceiptPolicy.expectedWitness(digest),
            detail = AndroidRuntimeApplyOutcome.sanitizeError(detail)
                .ifBlank { "notification receipt remains unknown" },
        )
    }

    private fun AndroidHostCommandEffect.retainedNotificationClaim():
        AndroidHostCommandEffectClaim {
        val owner = leaseOwner ?: error("notification retained claim owner is absent")
        val deadline = leaseUntilUnixMs ?: error("notification retained claim deadline is absent")
        require(attempt > 0) { "notification retained claim attempt is invalid" }
        return AndroidHostCommandEffectClaim(
            effectID = effectID,
            ordinal = ordinal,
            commandRef = commandRef,
            kind = kind,
            attempt = attempt,
            leaseOwner = owner,
            leaseUntilUnixMs = deadline,
            targetSession = targetSession,
            desiredSession = desiredSession,
            desiredArtifact = desiredArtifact,
            appliedArtifact = appliedArtifact,
            cleanupTarget = cleanupTarget,
        )
    }
}
