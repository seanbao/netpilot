package app.netpilot.android

import app.netpilot.contract.v1.HostDiagnosticsResponse
import app.netpilot.contract.v1.HostDiagnosticsSnapshot
import app.netpilot.contract.v1.LoadUiPreferencesResponse
import app.netpilot.contract.v1.NotificationPermissionStatusResponse
import app.netpilot.contract.v1.TunnelStatusResponse
import app.netpilot.contract.v1.UiPreferences

internal fun interface AndroidUiPreferencesProvider {
    fun loadUiPreferences(): Map<String, Any?>
}

internal fun interface AndroidNotificationPermissionStatusProvider {
    fun notificationPermissionStatus(): Map<String, Any?>
}

internal fun interface AndroidTunnelStatusProvider {
    fun tunnelStatus(): AndroidTunnelStatusSnapshot
}

internal fun interface AndroidHostDiagnosticsProvider {
    fun hostDiagnostics(): HostDiagnosticsSnapshot
}

internal data class AndroidControlV1ReadProviders(
    val uiPreferences: AndroidUiPreferencesProvider,
    val notificationPermission: AndroidNotificationPermissionStatusProvider,
    val tunnelStatus: AndroidTunnelStatusProvider,
    val hostDiagnostics: AndroidHostDiagnosticsProvider? = null,
    val coreRuntimeOperations: AndroidControlV1CoreRuntimeOperations =
        UnsupportedAndroidControlV1CoreRuntimeOperations,
    val uiTelemetryOperations: AndroidControlV1UiTelemetryOperations? = null,
    val pathProbeOperations: AndroidControlV1PathProbeOperations? = null,
    val activityRequestOperations: AndroidControlV1ActivityRequestOperations? = null,
    val dnsRecoveryOperations: AndroidControlV1DNSRecoveryOperations? = null,
    val targetVerificationOperations: AndroidControlV1TargetVerificationOperations? = null,
    val targetOperationIntents: AndroidControlV1TargetOperationIntentOperations? = null,
    val dailyUseOperations: AndroidControlV1DailyUseOperations? = null,
    val platformState: AndroidControlV1PlatformStateProviderBundle? = null,
    val liveSelectorGroups: AndroidControlV1LiveSelectorGroups? = null,
) {
    val platformStateEnabled: Boolean
        get() = platformState != null

    val pathProbeEnabled: Boolean
        get() = pathProbeOperations != null

    val uiTelemetryEnabled: Boolean
        get() = uiTelemetryOperations != null

    val activityRequestsEnabled: Boolean
        get() = activityRequestOperations != null

    val hostDiagnosticsEnabled: Boolean
        get() = hostDiagnostics != null

    val effectiveUiPreferences: AndroidUiPreferencesProvider
        get() = platformState?.reads ?: uiPreferences

    val effectiveTunnelStatus: AndroidTunnelStatusProvider
        get() = platformState?.reads ?: tunnelStatus

    val platformHostMutations: AndroidControlV1PlatformHostMutationOperations
        get() = platformState?.mutations ?: UnsupportedAndroidControlV1PlatformHostMutationOperations

    val hostCommandQueries: AndroidControlV1HostCommandQueries
        get() = platformState?.queries ?: UnsupportedAndroidControlV1HostCommandQueries

    val hostSnapshot: AndroidControlV1HostSnapshotProvider
        get() = platformState?.snapshot ?: UnsupportedAndroidControlV1HostSnapshotProvider
}

internal class AndroidControlV1ProviderDataException(
    val field: String,
    message: String,
) : IllegalStateException(message)

internal object AndroidControlV1ReadMapper {
    fun uiPreferences(source: Map<String, Any?>): LoadUiPreferencesResponse {
        val languageTag = source.string("language_tag", fallback = "language")
        if (languageTag.isBlank() || languageTag.length > MAX_LANGUAGE_TAG_LENGTH) {
            throw AndroidControlV1ProviderDataException(
                "load_ui_preferences.preferences.language_tag",
                "UI language tag is missing or invalid",
            )
        }
        val checkpointKey = "profile_introduction_sha256"
        val checkpoint = if (source[checkpointKey] == null) "" else source.string(checkpointKey)
        if (!AndroidPlatformPreferences.validProfileIntroductionSha256(checkpoint)) {
            throw AndroidControlV1ProviderDataException(
                "load_ui_preferences.preferences.$checkpointKey",
                "Profile introduction fingerprint is invalid",
            )
        }
        return LoadUiPreferencesResponse.newBuilder()
            .setPreferences(
                UiPreferences.newBuilder()
                    .setLanguageTag(languageTag)
                    .setSmartRouting(source.boolean("smart_routing"))
                    .setGeneration(source.optionalUnsignedLong("generation") ?: 0L)
                    .setStartupSelfTestDisabled(source.optionalBoolean("startup_self_test_disabled") ?: false)
                    .setQuickSettingsHintAcknowledged(
                        source.optionalBoolean("quick_settings_hint_acknowledged") ?: false,
                    )
                    .apply {
                        if (checkpoint.isNotEmpty()) setProfileIntroductionSha256(checkpoint)
                    },
            )
            .build()
    }

    fun notificationPermission(source: Map<String, Any?>): NotificationPermissionStatusResponse {
        val builder = NotificationPermissionStatusResponse.newBuilder()
            .setGranted(source.boolean("granted"))
            .setRequired(source.boolean("required"))
            .setRequested(source.boolean("requested"))
        source.optionalBoolean("permanently_denied")?.let(builder::setPermanentlyDenied)
        return builder.build()
    }

    fun tunnelStatus(source: AndroidTunnelStatusSnapshot): TunnelStatusResponse =
        AndroidTunnelStatusProjector.project(source)

    fun hostDiagnostics(source: HostDiagnosticsSnapshot): HostDiagnosticsResponse =
        HostDiagnosticsResponse.newBuilder().setDiagnostics(source).build()

    private fun Map<String, Any?>.string(key: String, fallback: String? = null): String {
        val value = this[key] ?: fallback?.let(::get)
        return value as? String ?: throw AndroidControlV1ProviderDataException(
            key,
            "$key must be a string",
        )
    }

    private fun Map<String, Any?>.boolean(key: String): Boolean =
        optionalBoolean(key) ?: throw AndroidControlV1ProviderDataException(
            key,
            "$key must be a boolean",
        )

    private fun Map<String, Any?>.optionalBoolean(key: String): Boolean? {
        val value = this[key] ?: return null
        return value as? Boolean ?: throw AndroidControlV1ProviderDataException(
            key,
            "$key must be a boolean",
        )
    }

    private fun Map<String, Any?>.optionalUnsignedLong(key: String): Long? {
        val value = this[key] ?: return null
        val number = value as? Number ?: throw AndroidControlV1ProviderDataException(
            key,
            "$key must be an unsigned integer",
        )
        val converted = number.toLong()
        if (converted < 0 || number.toDouble() != converted.toDouble()) {
            throw AndroidControlV1ProviderDataException(key, "$key must be an unsigned integer")
        }
        return converted
    }

    private const val MAX_LANGUAGE_TAG_LENGTH = 64
}
