package app.netpilot.android

import java.nio.charset.StandardCharsets
import java.security.MessageDigest
import org.json.JSONObject

/** Presentation bytes whose exact publication is bound to one durable Host effect claim. */
internal sealed interface AndroidPlatformNotificationContent {
    data class Active(
        val title: String,
        val body: String,
    ) : AndroidPlatformNotificationContent {
        init {
            require(title.isNotBlank() && body.isNotBlank()) {
                "active notification content is blank"
            }
            require(title.none(Char::isISOControl) && body.none(Char::isISOControl)) {
                "active notification content contains control characters"
            }
        }
    }

    data object NoActive : AndroidPlatformNotificationContent
}

/** Exact framework receipt stamp persisted inside the Android [android.app.Notification] extras. */
internal data class AndroidPlatformNotificationReceiptStamp(
    val effectID: String,
    val claimFingerprint: String,
    val preferencesGeneration: Long,
    val hostStateVersion: AndroidHostStateVersion,
    val contentHash: String,
    val stopTarget: AndroidVpnNotificationStopTarget?,
) {
    init {
        require(EFFECT_ID_PATTERN.matches(effectID)) { "notification effect ID is invalid" }
        require(SHA256_PATTERN.matches(claimFingerprint)) {
            "notification claim fingerprint is invalid"
        }
        require(preferencesGeneration > 0) {
            "notification preferences generation is invalid"
        }
        require(SHA256_PATTERN.matches(contentHash)) { "notification content hash is invalid" }
    }

    private companion object {
        val EFFECT_ID_PATTERN = Regex("e1:[0-9a-f]{32}")
        val SHA256_PATTERN = Regex("sha256:[0-9a-f]{64}")
    }
}

/** Framework-neutral view of the app's one foreground notification ID. */
internal data class AndroidPlatformActiveNotificationSnapshot(
    val notificationID: Int,
    val title: String?,
    val body: String?,
    val stopActionPresent: Boolean,
    val stamp: AndroidPlatformNotificationReceiptStamp?,
    val stopActionMatchesStamp: Boolean,
)

internal sealed interface AndroidPlatformActiveNotificationObservation {
    data class Exact(
        val receiptHash: String,
    ) : AndroidPlatformActiveNotificationObservation

    data object Absent : AndroidPlatformActiveNotificationObservation

    data class Mismatch(
        val detail: String,
    ) : AndroidPlatformActiveNotificationObservation

    data class QueryFailed(
        val detail: String,
    ) : AndroidPlatformActiveNotificationObservation
}

/** Result exposed by the current Service/framework owner to the durable outbox adapter. */
internal sealed interface AndroidPlatformNotificationPublicationResult {
    data class Refreshed(
        val externalWitnessID: String,
    ) : AndroidPlatformNotificationPublicationResult

    data class NoActive(
        val externalWitnessID: String,
    ) : AndroidPlatformNotificationPublicationResult

    data class RejectedBeforeDispatch(
        val externalWitnessID: String,
        val detail: String,
    ) : AndroidPlatformNotificationPublicationResult

    data class OutcomeUncertain(
        val detail: String,
    ) : AndroidPlatformNotificationPublicationResult
}

/** Canonical content/stamp/receipt derivation shared by worker, Service, and reconciler. */
internal object AndroidPlatformNotificationReceiptPolicy {
    private const val RECEIPT_PREFIX = "android:notification"
    private val RECEIPT_WITNESS_PATTERN = Regex(
        "android:notification:(?:exact|no-active|expected|pre-dispatch|covered):([0-9a-f]{64})",
    )

    fun request(
        authority: AndroidPlatformStateAuthority,
        claim: AndroidHostCommandEffectClaim,
    ): AndroidPlatformPublishNotificationRequest {
        require(claim.kind == AndroidHostCommandEffectKind.PublishNotification) {
            "notification request requires a PublishNotification claim"
        }
        require(claim.commandRef.operation == AndroidHostCommandOperation.UpdateUiPreferences) {
            "notification request requires an UpdateUiPreferences command"
        }
        val preferences = requireNotNull(authority.preferences) {
            "notification request requires durable preferences"
        }
        val session = authority.tunnelSession
        val corrupt = authority.corruptTunnelSnapshot != null
        val stopTarget = AndroidVpnNotificationStopTarget.active(authority)
        val content = if (session?.phase == AndroidTunnelSessionPhase.Active && !corrupt) {
            AndroidPlatformNotificationContent.Active(
                title = nativeNotificationText(
                    preferences.languageTag,
                    NativeNotificationText.RUNNING_TITLE,
                ),
                body = nativeNotificationText(
                    preferences.languageTag,
                    NativeNotificationText.RUNNING_BODY,
                ),
            )
        } else {
            AndroidPlatformNotificationContent.NoActive
        }
        return AndroidPlatformPublishNotificationRequest(
            operation = claim.commandRef.operation,
            effectID = claim.effectID,
            claimFingerprint = AndroidHostCommandEffectPolicy.claimFingerprint(claim),
            preferencesGeneration = preferences.generation,
            hostStateVersion = authority.host.version,
            content = content,
            contentHash = contentHash(content),
            stopTarget = stopTarget,
            languageTag = preferences.languageTag,
            tunnelPhase = session?.phase,
            profileID = session?.profileID,
            recoveryRequired = corrupt || session?.runtimeApply?.recoveryRequired == true,
            corrupt = corrupt,
        )
    }

    fun stamp(request: AndroidPlatformPublishNotificationRequest):
        AndroidPlatformNotificationReceiptStamp {
        require(request.contentHash == contentHash(request.content)) {
            "notification request content hash is not canonical"
        }
        return AndroidPlatformNotificationReceiptStamp(
            effectID = request.effectID,
            claimFingerprint = request.claimFingerprint,
            preferencesGeneration = request.preferencesGeneration,
            hostStateVersion = request.hostStateVersion,
            contentHash = request.contentHash,
            stopTarget = request.stopTarget,
        )
    }

    /**
     * Derives a receipt for a Service-owned foreground refresh from the newest retained
     * PublishNotification claim. This closes the no-active publish -> crash -> later Service start
     * gap without inventing a Host expectation or a second durable ledger.
     */
    fun adoptableRetainedStamp(
        authority: AndroidPlatformStateAuthority,
        content: AndroidPlatformNotificationContent.Active,
    ): AndroidPlatformNotificationReceiptStamp? {
        val preferences = authority.preferences ?: return null
        val stopTarget = AndroidVpnNotificationStopTarget.active(authority) ?: return null
        val retained = authority.host.effectHistories.values
            .asSequence()
            .flatten()
            .filter { effect ->
                effect.kind == AndroidHostCommandEffectKind.PublishNotification &&
                    effect.state in setOf(
                        AndroidHostCommandEffectState.Claimed,
                        AndroidHostCommandEffectState.Unknown,
                    )
            }
            .mapNotNull { effect ->
                val command = authority.host.commands[effect.commandRef.logicalID]
                    ?: return@mapNotNull null
                val desiredGeneration = runCatching {
                    desiredPreferencesGeneration(command)
                }.getOrNull() ?: return@mapNotNull null
                if (desiredGeneration > preferences.generation) return@mapNotNull null
                val claim = effect.retainedClaimOrNull() ?: return@mapNotNull null
                RetainedNotificationClaim(effect, claim, desiredGeneration)
            }
            .maxWithOrNull(
                compareBy<RetainedNotificationClaim>(
                    RetainedNotificationClaim::desiredPreferencesGeneration,
                    { it.effect.updatedUnixMs },
                    { it.effect.effectID },
                ),
            )
            ?: return null
        return AndroidPlatformNotificationReceiptStamp(
            effectID = retained.effect.effectID,
            claimFingerprint = AndroidHostCommandEffectPolicy.claimFingerprint(retained.claim),
            preferencesGeneration = preferences.generation,
            hostStateVersion = authority.host.version,
            contentHash = contentHash(content),
            stopTarget = stopTarget,
        )
    }

    fun desiredPreferencesGeneration(command: AndroidHostCommandRecord): Long {
        require(command.ref.operation == AndroidHostCommandOperation.UpdateUiPreferences) {
            "notification command is not UpdateUiPreferences"
        }
        val expected = JSONObject(command.canonicalPayload).optLong("expected_generation", 0L)
        require(expected >= 0L && expected < Long.MAX_VALUE) {
            "notification expected preference generation is invalid"
        }
        return expected + 1L
    }

    fun contentHash(content: AndroidPlatformNotificationContent): String = when (content) {
        is AndroidPlatformNotificationContent.Active -> digest(
            domain = "android-platform-notification-content-v1",
            fields = listOf("active", content.title, content.body),
        )
        AndroidPlatformNotificationContent.NoActive -> digest(
            domain = "android-platform-notification-content-v1",
            fields = listOf("no-active"),
        )
    }

    fun receiptHash(stamp: AndroidPlatformNotificationReceiptStamp): String = digest(
        domain = "android-platform-notification-receipt-v1",
        fields = listOf(
            stamp.effectID,
            stamp.claimFingerprint,
            stamp.preferencesGeneration.toString(),
            stamp.hostStateVersion.lineage,
            stamp.hostStateVersion.generation.toString(),
            stamp.contentHash,
            stamp.stopTarget?.value ?: "none",
        ),
    )

    fun exactWitness(receiptHash: String): String =
        "$RECEIPT_PREFIX:exact:${rawDigest(receiptHash)}"

    fun noActiveWitness(receiptHash: String): String =
        "$RECEIPT_PREFIX:no-active:${rawDigest(receiptHash)}"

    fun expectedWitness(receiptHash: String): String =
        "$RECEIPT_PREFIX:expected:${rawDigest(receiptHash)}"

    fun preDispatchWitness(receiptHash: String): String =
        "$RECEIPT_PREFIX:pre-dispatch:${rawDigest(receiptHash)}"

    fun coveredWitness(receiptHash: String): String =
        "$RECEIPT_PREFIX:covered:${rawDigest(receiptHash)}"

    fun receiptHashFromWitness(witness: String?): String? {
        val raw = witness?.let(RECEIPT_WITNESS_PATTERN::matchEntire)
            ?.groupValues
            ?.get(1)
            ?: return null
        return "sha256:$raw"
    }

    fun observe(
        expectedReceiptHash: String,
        notificationID: Int,
        snapshots: List<AndroidPlatformActiveNotificationSnapshot>,
    ): AndroidPlatformActiveNotificationObservation {
        require(notificationID > 0) { "notification ID is invalid" }
        require(SHA256_PATTERN.matches(expectedReceiptHash)) {
            "expected notification receipt hash is invalid"
        }
        val matches = snapshots.filter { it.notificationID == notificationID }
        if (matches.isEmpty()) return AndroidPlatformActiveNotificationObservation.Absent
        if (matches.size != 1) {
            return AndroidPlatformActiveNotificationObservation.Mismatch(
                "active notification ID is ambiguous",
            )
        }
        val active = matches.single()
        val stamp = active.stamp ?: return AndroidPlatformActiveNotificationObservation.Mismatch(
            "active notification stamp is absent",
        )
        if (
            stamp.stopTarget == null ||
            !active.stopActionPresent ||
            !active.stopActionMatchesStamp
        ) {
            return AndroidPlatformActiveNotificationObservation.Mismatch(
                "active notification Stop action does not match its stamp",
            )
        }
        val actualContentHash = when {
            active.title == null || active.body == null -> null
            else -> contentHash(
                AndroidPlatformNotificationContent.Active(active.title, active.body),
            )
        }
        if (actualContentHash == null || actualContentHash != stamp.contentHash) {
            return AndroidPlatformActiveNotificationObservation.Mismatch(
                "active notification content does not match its stamp",
            )
        }
        val actualReceiptHash = receiptHash(stamp)
        return if (actualReceiptHash == expectedReceiptHash) {
            AndroidPlatformActiveNotificationObservation.Exact(actualReceiptHash)
        } else {
            AndroidPlatformActiveNotificationObservation.Mismatch(
                "active notification stamp does not match the durable effect",
            )
        }
    }

    /** Returns a receipt only when the stamp and the actual rendered title/body agree exactly. */
    fun selfConsistentReceiptHash(
        snapshot: AndroidPlatformActiveNotificationSnapshot,
    ): String? {
        val stamp = snapshot.stamp ?: return null
        if (
            stamp.stopTarget == null ||
            !snapshot.stopActionPresent ||
            !snapshot.stopActionMatchesStamp
        ) {
            return null
        }
        val title = snapshot.title ?: return null
        val body = snapshot.body ?: return null
        val actualContent = runCatching {
            AndroidPlatformNotificationContent.Active(title, body)
        }.getOrNull() ?: return null
        if (contentHash(actualContent) != stamp.contentHash) return null
        return receiptHash(stamp)
    }

    /** Only app-defined foreground copy pairs are valid durable receipt content. */
    fun isKnownForegroundContent(
        snapshot: AndroidPlatformActiveNotificationSnapshot,
    ): Boolean = listOf("en", "zh-CN").any { languageTag ->
        isForegroundContentForLanguage(snapshot, languageTag)
    }

    /**
     * Verifies the rendered copy against the exact durable language generation.
     *
     * A legacy/generic Service refresh may preserve a valid receipt stamp while rendering from an
     * older SharedPreferences language. When the stamp names the current Authority generation,
     * accepting merely "known NetPilot copy" would falsely complete the preference effect.
     */
    fun isForegroundContentForLanguage(
        snapshot: AndroidPlatformActiveNotificationSnapshot,
        languageTag: String,
    ): Boolean {
        val title = snapshot.title ?: return false
        val body = snapshot.body ?: return false
        val valid = listOf(
            NativeNotificationText.STARTING_BODY,
            NativeNotificationText.RUNNING_BODY,
            NativeNotificationText.ROUTING_UPDATED_BODY,
        ).map { bodyKey ->
            val titleKey = if (bodyKey == NativeNotificationText.STARTING_BODY) {
                NativeNotificationText.STARTING_TITLE
            } else {
                NativeNotificationText.RUNNING_TITLE
            }
            nativeNotificationText(languageTag, titleKey) to
                nativeNotificationText(languageTag, bodyKey)
        }.toSet()
        return title to body in valid
    }

    private fun rawDigest(value: String): String {
        require(SHA256_PATTERN.matches(value)) { "notification receipt hash is invalid" }
        return value.removePrefix("sha256:")
    }

    private fun digest(domain: String, fields: List<String>): String {
        val canonical = buildString {
            field(domain)
            fields.forEach { value -> field(value) }
        }
        val digest = MessageDigest.getInstance("SHA-256")
            .digest(canonical.toByteArray(StandardCharsets.UTF_8))
            .toLowercaseHex()
        return "sha256:$digest"
    }

    private fun StringBuilder.field(value: String) {
        append(value.length).append(':').append(value)
    }

    private val SHA256_PATTERN = Regex("sha256:[0-9a-f]{64}")

    private data class RetainedNotificationClaim(
        val effect: AndroidHostCommandEffect,
        val claim: AndroidHostCommandEffectClaim,
        val desiredPreferencesGeneration: Long,
    )

    private fun AndroidHostCommandEffect.retainedClaimOrNull(): AndroidHostCommandEffectClaim? {
        val owner = leaseOwner ?: return null
        val deadline = leaseUntilUnixMs ?: return null
        if (attempt <= 0) return null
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

/**
 * Executes the one framework dispatch and verifies the exact active-notification receipt.
 *
 * Everything before [notify] is provably pre-dispatch. Once [notify] is invoked, an exception or a
 * non-exact result after the bounded readback window is uncertain and must never authorize a blind
 * retry.
 */
internal class AndroidPlatformNotificationFrameworkPublisher<FrameworkNotification>(
    private val notificationsEnabled: () -> Boolean,
    private val buildNotification:
        (AndroidPlatformPublishNotificationRequest) -> FrameworkNotification,
    private val notify: (FrameworkNotification) -> Unit,
    private val observe: (String) -> AndroidPlatformActiveNotificationObservation,
    private val observeNoActive: (String) -> AndroidPlatformActiveNotificationObservation = observe,
    private val observeDisabled: (String) -> AndroidPlatformActiveNotificationObservation = observe,
    postDispatchObservationDelaysMs: List<Long> =
        DEFAULT_POST_DISPATCH_OBSERVATION_DELAYS_MS,
    private val pause: (Long) -> Unit = Thread::sleep,
) {
    private val postDispatchObservationDelaysMs = postDispatchObservationDelaysMs.toList()

    init {
        require(this.postDispatchObservationDelaysMs.size <= MAX_POST_DISPATCH_OBSERVATIONS) {
            "notification post-dispatch observation count is unbounded"
        }
        require(
            this.postDispatchObservationDelaysMs.all {
                it in 1..MAX_POST_DISPATCH_OBSERVATION_DELAY_MS
            },
        ) {
            "notification post-dispatch observation delay is invalid"
        }
        require(this.postDispatchObservationDelaysMs.sum() <= MAX_POST_DISPATCH_SETTLE_MS) {
            "notification post-dispatch settle window is unbounded"
        }
    }

    fun publish(
        request: AndroidPlatformPublishNotificationRequest,
    ): AndroidPlatformNotificationPublicationResult {
        val receiptHash = AndroidPlatformNotificationReceiptPolicy.receiptHash(
            AndroidPlatformNotificationReceiptPolicy.stamp(request),
        )
        if (request.content == AndroidPlatformNotificationContent.NoActive) {
            return noActiveResult(receiptHash, observeNoActiveSafely(receiptHash))
        }
        val enabled = try {
            notificationsEnabled()
        } catch (failure: Throwable) {
            return rejected(receiptHash, "notification capability check failed", failure)
        }
        if (!enabled) {
            return disabledResult(receiptHash, observeDisabledSafely(receiptHash))
        }
        val notification = try {
            buildNotification(request)
        } catch (failure: Throwable) {
            return rejected(receiptHash, "notification construction failed", failure)
        }
        try {
            notify(notification)
        } catch (failure: Throwable) {
            return uncertain("NotificationManager.notify outcome is uncertain", failure)
        }
        return when (val observation = observeAfterDispatch(receiptHash)) {
            is AndroidPlatformActiveNotificationObservation.Exact ->
                AndroidPlatformNotificationPublicationResult.Refreshed(
                    AndroidPlatformNotificationReceiptPolicy.exactWitness(
                        observation.receiptHash,
                    ),
                )
            AndroidPlatformActiveNotificationObservation.Absent -> uncertain(
                "notification disappeared after NotificationManager.notify",
                null,
            )
            is AndroidPlatformActiveNotificationObservation.Mismatch -> uncertain(
                observation.detail,
                null,
            )
            is AndroidPlatformActiveNotificationObservation.QueryFailed -> uncertain(
                observation.detail,
                null,
            )
        }
    }

    /**
     * Waits only for framework readback visibility after the single dispatch above. A transient
     * absent, stale, or failed query is safe to observe again; [notify] is never called here.
     */
    private fun observeAfterDispatch(
        receiptHash: String,
    ): AndroidPlatformActiveNotificationObservation {
        var observation = observeSafely(receiptHash)
        for (delayMs in postDispatchObservationDelaysMs) {
            if (observation is AndroidPlatformActiveNotificationObservation.Exact) {
                return observation
            }
            try {
                pause(delayMs)
            } catch (failure: Throwable) {
                if (failure is InterruptedException) Thread.currentThread().interrupt()
                return AndroidPlatformActiveNotificationObservation.QueryFailed(
                    sanitize("post-dispatch notification observation pause failed", failure),
                )
            }
            observation = observeSafely(receiptHash)
        }
        return observation
    }

    private fun observeSafely(receiptHash: String): AndroidPlatformActiveNotificationObservation =
        try {
            observe(receiptHash)
        } catch (failure: Throwable) {
            AndroidPlatformActiveNotificationObservation.QueryFailed(
                sanitize("active notification query failed", failure),
            )
        }

    private fun observeNoActiveSafely(
        receiptHash: String,
    ): AndroidPlatformActiveNotificationObservation = try {
        observeNoActive(receiptHash)
    } catch (failure: Throwable) {
        AndroidPlatformActiveNotificationObservation.QueryFailed(
            sanitize("active notification query failed", failure),
        )
    }

    private fun observeDisabledSafely(
        receiptHash: String,
    ): AndroidPlatformActiveNotificationObservation = try {
        observeDisabled(receiptHash)
    } catch (failure: Throwable) {
        AndroidPlatformActiveNotificationObservation.QueryFailed(
            sanitize("active notification query failed", failure),
        )
    }

    private fun noActiveResult(
        receiptHash: String,
        observation: AndroidPlatformActiveNotificationObservation,
    ): AndroidPlatformNotificationPublicationResult = when (observation) {
        AndroidPlatformActiveNotificationObservation.Absent ->
            AndroidPlatformNotificationPublicationResult.NoActive(
                AndroidPlatformNotificationReceiptPolicy.noActiveWitness(receiptHash),
            )
        is AndroidPlatformActiveNotificationObservation.Exact,
        is AndroidPlatformActiveNotificationObservation.Mismatch,
        -> uncertain("a foreground notification exists for a no-active request", null)
        is AndroidPlatformActiveNotificationObservation.QueryFailed -> uncertain(
            observation.detail,
            null,
        )
    }

    /** A stable user denial is not retried forever; exact absence means the effect is inapplicable. */
    private fun disabledResult(
        receiptHash: String,
        observation: AndroidPlatformActiveNotificationObservation,
    ): AndroidPlatformNotificationPublicationResult = when (observation) {
        AndroidPlatformActiveNotificationObservation.Absent ->
            AndroidPlatformNotificationPublicationResult.NoActive(
                AndroidPlatformNotificationReceiptPolicy.noActiveWitness(receiptHash),
            )
        is AndroidPlatformActiveNotificationObservation.Exact ->
            AndroidPlatformNotificationPublicationResult.Refreshed(
                AndroidPlatformNotificationReceiptPolicy.exactWitness(
                    observation.receiptHash,
                ),
            )
        is AndroidPlatformActiveNotificationObservation.Mismatch -> uncertain(
            "notifications are disabled and the retained notification receipt is different",
            null,
        )
        is AndroidPlatformActiveNotificationObservation.QueryFailed -> uncertain(
            observation.detail,
            null,
        )
    }

    private fun rejected(
        receiptHash: String,
        detail: String,
        failure: Throwable?,
    ) = AndroidPlatformNotificationPublicationResult.RejectedBeforeDispatch(
        externalWitnessID = AndroidPlatformNotificationReceiptPolicy.preDispatchWitness(receiptHash),
        detail = sanitize(detail, failure),
    )

    private fun uncertain(
        detail: String,
        failure: Throwable?,
    ) = AndroidPlatformNotificationPublicationResult.OutcomeUncertain(
        sanitize(detail, failure),
    )

    private fun sanitize(detail: String, failure: Throwable?): String =
        AndroidRuntimeApplyOutcome.sanitizeError(
            listOf(detail, failure?.message ?: failure?.javaClass?.simpleName.orEmpty())
                .filter(String::isNotBlank)
                .joinToString(": "),
        ).ifBlank { "notification framework outcome is uncertain" }

    private companion object {
        const val MAX_POST_DISPATCH_OBSERVATIONS = 7
        const val MAX_POST_DISPATCH_OBSERVATION_DELAY_MS = 1_000L
        const val MAX_POST_DISPATCH_SETTLE_MS = 2_100L

        val DEFAULT_POST_DISPATCH_OBSERVATION_DELAYS_MS = listOf(
            16L,
            32L,
            64L,
            128L,
            256L,
            512L,
            1_000L,
        )
    }
}

/** Process-owner fence around notification publication, including no-Service no-op proof. */
internal class AndroidPlatformActiveNotificationPublicationCoordinator<Service : Any>(
    private val currentService: () -> Service?,
    private val publishByService:
        (Service, AndroidPlatformPublishNotificationRequest) ->
            AndroidPlatformNotificationPublicationResult,
    private val observeWithoutService:
        (String) -> AndroidPlatformActiveNotificationObservation,
) {
    fun publish(
        request: AndroidPlatformPublishNotificationRequest,
    ): AndroidPlatformNotificationPublicationResult {
        val receiptHash = AndroidPlatformNotificationReceiptPolicy.receiptHash(
            AndroidPlatformNotificationReceiptPolicy.stamp(request),
        )
        val owner = currentService()
        if (owner == null) {
            val observation = try {
                observeWithoutService(receiptHash)
            } catch (failure: Throwable) {
                AndroidPlatformActiveNotificationObservation.QueryFailed(
                    failure.message ?: failure.javaClass.simpleName,
                )
            }
            if (currentService() != null) return replacementUncertain()
            return when (observation) {
                AndroidPlatformActiveNotificationObservation.Absent -> if (
                    request.content == AndroidPlatformNotificationContent.NoActive
                ) {
                    AndroidPlatformNotificationPublicationResult.NoActive(
                        AndroidPlatformNotificationReceiptPolicy.noActiveWitness(receiptHash),
                    )
                } else {
                    AndroidPlatformNotificationPublicationResult.RejectedBeforeDispatch(
                        externalWitnessID =
                            AndroidPlatformNotificationReceiptPolicy.preDispatchWitness(receiptHash),
                        detail = "active notification request has no in-process VPN Service owner",
                    )
                }
                is AndroidPlatformActiveNotificationObservation.Exact,
                is AndroidPlatformActiveNotificationObservation.Mismatch,
                -> AndroidPlatformNotificationPublicationResult.OutcomeUncertain(
                    "foreground notification exists without its in-process Service owner",
                )
                is AndroidPlatformActiveNotificationObservation.QueryFailed ->
                    AndroidPlatformNotificationPublicationResult.OutcomeUncertain(
                        observation.detail,
                    )
            }
        }
        val result = publishByService(owner, request)
        return if (currentService() === owner) result else replacementUncertain()
    }

    private fun replacementUncertain() =
        AndroidPlatformNotificationPublicationResult.OutcomeUncertain(
            "VPN Service owner changed during notification publication",
        )
}
