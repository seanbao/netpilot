package app.netpilot.android

/** Read-only control.v1 projection of one complete SQLite platform authority snapshot. */
internal class AndroidRepositoryControlV1PlatformStateReadProviders(
    private val repository: AndroidPlatformStateRepository,
    private val runtimeTunnelStatus: () -> AndroidTunnelRuntimeSnapshot,
    private val nativeRuntimeConfirmed: (AndroidTunnelSessionRef) -> Boolean,
) : AndroidUiPreferencesProvider, AndroidTunnelStatusProvider {
    override fun loadUiPreferences(): Map<String, Any?> {
        val preferences = repository.controlStateSnapshot().preferences
            ?: throw AndroidControlV1ProviderDataException(
                "load_ui_preferences.preferences",
                "platform preferences are not installed",
            )
        return mapOf(
            "language_tag" to preferences.languageTag,
            "smart_routing" to preferences.smartRouting,
            "generation" to preferences.generation,
            "quick_settings_hint_acknowledged" to
                preferences.quickSettingsHintAcknowledged,
            "profile_introduction_sha256" to preferences.profileIntroductionSha256,
            "startup_self_test_disabled" to preferences.startupSelfTestDisabled,
        )
    }

    override fun tunnelStatus(): AndroidTunnelStatusSnapshot {
        val durable = repository.controlStateSnapshot()
        val nativeConfirmed = durable.tunnelSession?.let { session ->
            runCatching { nativeRuntimeConfirmed(session.ref) }.getOrNull()
        }
        return AndroidTunnelStatusSnapshot(
            durable = durable,
            runtime = runtimeTunnelStatus().copy(nativeOwnerConfirmed = nativeConfirmed),
        )
    }
}
