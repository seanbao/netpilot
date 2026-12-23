package app.netpilot.android

import android.app.Activity
import android.content.Context
import android.os.Build
import android.os.Handler
import android.os.Looper
import io.flutter.plugin.common.BinaryMessenger
import io.nekohasekai.netpilot.Netpilot
import java.util.concurrent.Executor
import java.util.concurrent.Executors
import java.util.concurrent.atomic.AtomicBoolean

/**
 * Activity-resource owner kept independent from Android lifecycle callbacks.
 *
 * The Activity calls [beginDestroy] before detaching framework capabilities and calls [close]
 * afterwards. That split deliberately preserves the existing race fence: an already queued
 * diagnostics start observes destruction before the framework detach work completes, while the
 * VPN lifecycle executor remains alive long enough to enqueue its final detach.
 */
internal class AndroidMainActivityOwnedResources<MessengerRef>(
    private val diagnosticsOwner: Lazy<AndroidActivityDiagnostics>,
    private val diagnosticsExecutor: Executor,
    private val shutdownDiagnosticsExecutor: () -> Unit,
    private val closeVpnPermissionLifecycle: () -> Unit,
    private val registerControlV1: (MessengerRef) -> AutoCloseable,
) : AutoCloseable {
    private val activityDestroyed = AtomicBoolean(false)
    private val closed = AtomicBoolean(false)
    private var diagnosticsScheduled = false
    @Volatile private var visible = true
    private var controlV1Registration: AutoCloseable? = null

    fun configureControlV1(messenger: MessengerRef) {
        controlV1Registration?.close()
        controlV1Registration = registerControlV1(messenger)
    }

    fun onFlutterUiDisplayed() {
        if (diagnosticsScheduled || activityDestroyed.get()) return
        diagnosticsScheduled = true
        diagnosticsExecutor.execute {
            if (activityDestroyed.get()) return@execute
            val diagnostics = diagnosticsOwner.value
            diagnostics.setVisible(visible)
            diagnostics.start()
            if (activityDestroyed.get()) {
                diagnostics.stop()
            }
        }
    }

    // Keep watchdog lifecycle work off the UI thread. A delayed callback
    // observes the latest visibility, including a stop before initialization.
    fun setVisible(value: Boolean) {
        if (activityDestroyed.get() || visible == value) return
        visible = value
        if (diagnosticsScheduled) diagnosticsExecutor.execute {
            if (!activityDestroyed.get()) diagnosticsOwner.value.setVisible(visible)
        }
    }

    fun recordMotionAction(action: Int) {
        if (!activityDestroyed.get() && diagnosticsOwner.isInitialized()) {
            diagnosticsOwner.value.recordMotionAction(action)
        }
    }

    fun beginDestroy() {
        activityDestroyed.set(true)
    }

    /** Matches the create-failure path, which has only promised VPN lifecycle ownership. */
    fun abortCreate() {
        closeVpnPermissionLifecycle()
    }

    override fun close() {
        beginDestroy()
        if (!closed.compareAndSet(false, true)) {
            return
        }
        // Preserve the Activity's historical teardown order after lifecycle detach was enqueued.
        closeVpnPermissionLifecycle()
        controlV1Registration?.close()
        controlV1Registration = null
        if (diagnosticsOwner.isInitialized()) {
            diagnosticsOwner.value.stop()
        }
        shutdownDiagnosticsExecutor()
    }
}

/** Production graph used by MainActivity; process-owned runtimes stay behind their acquire ports. */
internal class AndroidMainActivityComposition private constructor(
    val vpnPermissionLifecycle: AndroidPlatformActivityVpnPermissionLifecycleCoordinator,
    val frameworkEvents: AndroidMainActivityFrameworkEventPresenter,
    private val resources: AndroidMainActivityOwnedResources<BinaryMessenger>,
) : AutoCloseable {
    fun configureControlV1(messenger: BinaryMessenger) {
        resources.configureControlV1(messenger)
    }

    fun onFlutterUiDisplayed() = resources.onFlutterUiDisplayed()

    fun setVisible(visible: Boolean) = resources.setVisible(visible)

    fun recordMotionAction(action: Int) {
        resources.recordMotionAction(action)
    }

    fun beginDestroy() {
        resources.beginDestroy()
    }

    fun abortCreate() {
        resources.abortCreate()
    }

    override fun close() {
        resources.close()
    }

    companion object {
        fun create(activity: Activity): AndroidMainActivityComposition {
            val applicationContext = activity.applicationContext
            val mainHandler = Handler(Looper.getMainLooper())
            val diagnosticsExecutor = Executors.newSingleThreadExecutor { runnable ->
                Thread(runnable, "netpilot-diagnostics").apply { isDaemon = true }
            }
            val frameworkEvents = AndroidMainActivityFrameworkEventPresenter.production()
            val activityDiagnosticsOwner = lazy {
                AndroidActivityDiagnostics.create(
                    context = applicationContext,
                    preferences = activity.getSharedPreferences(APP_PREFS, Context.MODE_PRIVATE),
                    mainThreadPoster = { runnable -> mainHandler.post(runnable) },
                    mainThreadStackProvider = { Looper.getMainLooper().thread.stackTrace },
                    onError = { label, error ->
                        NetpilotLog.w(
                            "NetpilotMain",
                            "collect android runtime diagnostics failed: $label",
                            error,
                        )
                    },
                )
            }
            val coreRuntimeCommitStager by lazy {
                val composition = AndroidNetpilotPlatformStateProcessRuntime.acquire(
                    applicationContext,
                )
                AndroidCoreRuntimeCommitStager(
                    repository = composition.repository,
                    outboxScheduler = composition.outboxScheduler,
                    scheduleFailureReporter =
                        AndroidCoreRuntimeCommitScheduleFailureReporter { ticket, error ->
                            NetpilotLog.w(
                                "NetpilotMain",
                                "durable Core runtime reload wake failed: ${ticket.effectID}",
                                error,
                            )
                        },
                )
            }
            val adaptiveRoutingEffectRouter by lazy {
                val composition = AndroidNetpilotPlatformStateProcessRuntime.acquire(
                    applicationContext,
                )
                AndroidAdaptiveRoutingEffectRouter(
                    repository = composition.repository,
                    coreArtifactSnapshot = checkNotNull(
                        composition.coreExecutableArtifactSnapshot,
                    ) {
                        "Core executable artifact snapshot port is unavailable"
                    },
                    artifactReload = coreRuntimeCommitStager,
                    routePlanRefresh = AndroidProductionRoutePlanSnapshotRefreshPort,
                )
            }
            val coreRuntimeOperations by lazy {
                AndroidCoreControlV1RuntimeOperations(
                    ensureCoreInitialized = {
                        AndroidNetpilotCoreRuntime.ensureInitialized(applicationContext)
                    },
                    executeCoreControlV1 = Netpilot::executeCoreControlV1,
                    currentTargetEvidenceNetwork = {
                        AndroidRoutingNetworkContextAuthority.snapshot()?.toProto()
                    },
                    onCommittedRuntimeMutation = { commit ->
                        adaptiveRoutingEffectRouter.route(commit)
                    },
                    onProfileCatalogChanged = { AndroidAppWidgetUpdater.request(applicationContext) },
                    onReconcileFailure = { error ->
                        NetpilotLog.w(
                            "NetpilotMain",
                            "stage committed runtime reconcile failed",
                            error,
                        )
                    },
                )
            }
            val notificationPermissionStatus by lazy {
                AndroidFrameworkNotificationPermissionStatusSource(activity)
            }
            val deferredControlV1ProductionBindings = AndroidControlV1DeferredProductionBindings {
                val composition = AndroidNetpilotPlatformStateProcessRuntime.acquire(
                    applicationContext,
                )
                // Negotiation advertises Core-owned operations only after the process Core is
                // ready. This keeps one-time gomobile/library/state bootstrap inside the 60-second
                // negotiation readiness budget instead of charging the first 5-second business
                // request and making cold startup depend on OS page-cache warmth.
                AndroidNetpilotCoreRuntime.ensureInitialized(applicationContext)
                val platformState = composition.providerBoundary.controlV1PlatformStateBundleWithNativeTopology(
                    runtimeTunnelStatus = { AndroidVpnProcessController.runtimeSnapshot() },
                    nativeRuntimeConfirmed = AndroidVpnProcessController::hasRuntimeSession,
                    nativeRuntimeTopology = composition.nativeRuntimeTopology,
                )
                AndroidControlV1ProductionBindings(
                    uiTelemetrySink = activityDiagnosticsOwner.value.uiTelemetrySink,
                    hostDiagnostics = activityDiagnosticsOwner.value,
                    notificationPermissionStatus = notificationPermissionStatus::statusMap,
                    coreRuntimeOperations = coreRuntimeOperations,
                    dailyUseOperations = AndroidDailyUseProcessRuntime.acquire(applicationContext),
                    dnsRecoveryOperations = AndroidProductionDNSRecoveryOperations,
                    targetVerificationOperations = AndroidProductionTargetVerificationOperations,
                    liveSelectorGroups = AndroidControlV1LiveSelectorGroups(AndroidVpnProcessController::readLiveSelectorGroups),
                    targetOperationIntents = AndroidTargetOperationIntentStore(
                        java.io.File(activity.noBackupFilesDir, "netpilot-target-intent/intent.pb"),
                    ),
                    pathProbeOperations = AndroidTypedControlV1PathProbeOperations(
                        NetpilotPathDiagnostics.typedRunner,
                    ),
                    activityRequestOperations = AndroidTypedControlV1ActivityRequestOperations(
                        AndroidNetpilotActivityRequestProcessRuntime.acquire().broker,
                    ),
                    hostInfo = AndroidControlV1HostInfo(
                        platformVersion =
                            "Android ${Build.VERSION.RELEASE} (API ${Build.VERSION.SDK_INT})",
                        coreVersion = applicationVersion(activity),
                        diagnosticSchemaVersion =
                            AndroidRuntimeDiagnosticsCollector.DIAGNOSTIC_SCHEMA_VERSION,
                    ),
                    platformState = platformState,
                )
            }
            val vpnPermissionLifecycle = vpnPermissionLifecycle(
                applicationContext = applicationContext,
                frameworkEvents = frameworkEvents,
                mainHandler = mainHandler,
            )
            val resources = AndroidMainActivityOwnedResources<BinaryMessenger>(
                diagnosticsOwner = activityDiagnosticsOwner,
                diagnosticsExecutor = diagnosticsExecutor,
                shutdownDiagnosticsExecutor = { diagnosticsExecutor.shutdownNow() },
                closeVpnPermissionLifecycle = vpnPermissionLifecycle::close,
                registerControlV1 = { messenger: BinaryMessenger ->
                    val authorityEvents = AndroidTunnelAuthorityEventRegistrar.register(messenger)
                    var inspections: AutoCloseable? = null
                    try {
                        inspections = AndroidInspections.register(messenger, applicationContext)
                        val controlV1 = deferredControlV1ProductionBindings.register(messenger)
                        AndroidCompositeFlutterChannelRegistration(
                            authorityEvents,
                            inspections,
                            controlV1,
                        )
                    } catch (failure: Throwable) {
                        runCatching { inspections?.close() }
                            .onFailure(failure::addSuppressed)
                        runCatching { authorityEvents.close() }
                            .onFailure(failure::addSuppressed)
                        throw failure
                    }
                },
            )
            return AndroidMainActivityComposition(
                vpnPermissionLifecycle = vpnPermissionLifecycle,
                frameworkEvents = frameworkEvents,
                resources = resources,
            )
        }

        private fun vpnPermissionLifecycle(
            applicationContext: Context,
            frameworkEvents: AndroidMainActivityFrameworkEventPresenter,
            mainHandler: Handler,
        ): AndroidPlatformActivityVpnPermissionLifecycleCoordinator {
            val permissionObservationMainThread = AndroidActivityRequestMainThreadHandoff(
                AndroidHandlerActivityRequestMainThreadPort(mainHandler),
            )
            return AndroidPlatformActivityVpnPermissionLifecycleCoordinator(
                permissionRegistryLoader = {
                    AndroidNetpilotPlatformStateProcessRuntime
                        .acquire(applicationContext)
                        .permissionRegistry
                },
                callbackMailbox = AndroidNetpilotVpnPermissionCallbackMailbox.instance,
                permissionObservationHandoff =
                    AndroidPlatformActivityVpnPermissionObservationHandoff { action ->
                        permissionObservationMainThread.run(action)
                    },
                reporter = AndroidPlatformActivityVpnPermissionLifecycleReporter(
                    frameworkEvents::present,
                ),
            )
        }

        @Suppress("DEPRECATION")
        private fun applicationVersion(activity: Activity): String = runCatching {
            activity.packageManager.getPackageInfo(activity.packageName, 0).versionName.orEmpty()
        }.getOrDefault("").ifBlank { "unknown" }

        private const val APP_PREFS = "netpilot_app"
    }
}
