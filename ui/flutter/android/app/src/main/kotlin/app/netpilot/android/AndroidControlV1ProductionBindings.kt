package app.netpilot.android

import io.flutter.plugin.common.BinaryMessenger
import java.util.concurrent.atomic.AtomicReference

/** Production composition with an optional all-or-nothing durable platform-state cutover. */
internal class AndroidControlV1ProductionBindings(
    loadUiPreferences: (() -> Map<String, Any?>)? = null,
    notificationPermissionStatus: () -> Map<String, Any?>,
    uiTelemetrySink: UiTelemetrySink,
    tunnelStatus: (() -> AndroidTunnelStatusSnapshot)? = null,
    hostDiagnostics: AndroidHostDiagnosticsProvider? = null,
    coreRuntimeOperations: AndroidControlV1CoreRuntimeOperations,
    pathProbeOperations: AndroidControlV1PathProbeOperations? = null,
    activityRequestOperations: AndroidControlV1ActivityRequestOperations? = null,
    dnsRecoveryOperations: AndroidControlV1DNSRecoveryOperations? = null,
    targetVerificationOperations: AndroidControlV1TargetVerificationOperations? = null,
    targetOperationIntents: AndroidControlV1TargetOperationIntentOperations? = null,
    dailyUseOperations: AndroidControlV1DailyUseOperations? = null,
    hostInfo: AndroidControlV1HostInfo,
    platformState: AndroidControlV1PlatformStateProviderBundle? = null,
    unexpectedFailureReporter: (Throwable) -> Unit = {},
    liveSelectorGroups: AndroidControlV1LiveSelectorGroups? = null,
) {
    internal val dispatcher = AndroidControlV1Dispatcher(
        providers = AndroidControlV1ReadProviders(
            uiPreferences = platformState?.reads ?: AndroidUiPreferencesProvider(
                requireNotNull(loadUiPreferences) {
                    "loadUiPreferences is required without the platform-state authority"
                },
            ),
            notificationPermission = AndroidNotificationPermissionStatusProvider(
                notificationPermissionStatus,
            ),
            hostDiagnostics = hostDiagnostics,
            uiTelemetryOperations = AndroidUiTelemetrySinkControlV1Operations(uiTelemetrySink),
            tunnelStatus = platformState?.reads ?: AndroidTunnelStatusProvider(
                requireNotNull(tunnelStatus) {
                    "tunnelStatus is required without the platform-state authority"
                },
            ),
            coreRuntimeOperations = coreRuntimeOperations,
            pathProbeOperations = pathProbeOperations,
            activityRequestOperations = activityRequestOperations,
            dnsRecoveryOperations = dnsRecoveryOperations,
            targetVerificationOperations = targetVerificationOperations,
            targetOperationIntents = targetOperationIntents,
            dailyUseOperations = dailyUseOperations,
            platformState = platformState,
            liveSelectorGroups = liveSelectorGroups,
        ),
        hostInfo = hostInfo,
        observer = AndroidControlV1UsageTracker,
        unexpectedFailureReporter = unexpectedFailureReporter,
    )

    fun register(messenger: BinaryMessenger): AndroidControlV1Registration =
        AndroidControlV1Registrar.register(messenger, dispatcher)
}

/**
 * All-or-nothing production graph loader used by Activity registration.
 *
 * Registration installs only the binary channel. The factory is invoked by the Host coordinator's
 * background task on the first control.v1 exchange. A successful complete bindings graph is
 * process-locally cached by this owner; construction failures publish nothing and remain retryable.
 */
internal class AndroidControlV1DeferredProductionBindings(
    private val factory: () -> AndroidControlV1ProductionBindings,
) {
    private val lock = Any()
    private val current = AtomicReference<AndroidControlV1ProductionBindings?>()

    internal fun load(): AndroidControlV1ProductionBindings {
        current.get()?.let { return it }
        return synchronized(lock) {
            current.get()?.let { return@synchronized it }
            factory().also(current::set)
        }
    }

    fun register(messenger: BinaryMessenger): AndroidControlV1Registration =
        AndroidControlV1Registrar.registerDeferred(
            messenger = messenger,
            dispatcherLoader = { load().dispatcher },
            bootstrapFailureReporter = { failure ->
                NetpilotLog.e(
                    "NetpilotMain",
                    "control.v1 platform bootstrap failed before publication",
                    failure,
                )
            },
        )
}
