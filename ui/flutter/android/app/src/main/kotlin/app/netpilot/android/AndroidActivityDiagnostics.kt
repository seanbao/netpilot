package app.netpilot.android

import android.content.Context
import android.content.SharedPreferences
import app.netpilot.contract.v1.AndroidVpnContinuityDiagnostics
import app.netpilot.contract.v1.HostDiagnosticsSnapshot
import io.nekohasekai.mihomo.Mihomo
import java.util.concurrent.Executors

/** Activity-scoped owner for input, watchdog, Flutter heartbeat, and runtime diagnostics. */
internal class AndroidActivityDiagnostics private constructor(
    private val startWatchdogs: () -> Unit,
    private val updateWatchdogVisibility: (Boolean) -> Unit = {},
    private val stopOwners: () -> Unit,
    private val recordMotionAction: (Int) -> Unit,
    internal val uiTelemetrySink: UiTelemetrySink,
    private val hostDiagnosticsProvider: () -> HostDiagnosticsSnapshot,
) : AndroidHostDiagnosticsProvider {
    private val lifecycleLock = Any()
    private var started = false
    private var disposed = false

    fun start() {
        val shouldStart = synchronized(lifecycleLock) {
            if (started || disposed) {
                false
            } else {
                started = true
                true
            }
        }
        if (shouldStart) {
            startWatchdogs()
        }
    }

    fun setVisible(value: Boolean) = updateWatchdogVisibility(value)

    fun stop() {
        val shouldStop = synchronized(lifecycleLock) {
            if (disposed) {
                false
            } else {
                disposed = true
                started = false
                true
            }
        }
        if (shouldStop) {
            stopOwners()
        }
    }

    fun recordMotionAction(action: Int) {
        if (!synchronized(lifecycleLock) { disposed }) {
            recordMotionAction.invoke(action)
        }
    }

    override fun hostDiagnostics(): HostDiagnosticsSnapshot = hostDiagnosticsProvider()

    companion object {
        fun create(
            context: Context,
            preferences: SharedPreferences,
            mainThreadPoster: (Runnable) -> Unit,
            mainThreadStackProvider: () -> Array<StackTraceElement>,
            onError: (String, Throwable) -> Unit,
        ): AndroidActivityDiagnostics {
            val inputDiagnostics = AndroidInputDiagnostics(preferences)
            val mainThreadWatchdog = AndroidMainThreadWatchdog(
                preferences,
                mainThreadPoster = mainThreadPoster,
                stackProvider = mainThreadStackProvider,
            )
            val heartbeatDiagnostics = FlutterHeartbeatDiagnostics(preferences, inputDiagnostics)
            val telemetryLane = CoalescingUiTelemetrySink(heartbeatDiagnostics)
            val watchdogExecutor = Executors.newSingleThreadScheduledExecutor { runnable ->
                Thread(runnable, "netpilot-main-watchdog").apply { isDaemon = true }
            }
            val watchdogCoordinator = AndroidWatchdogCoordinator(
                mainThreadWatchdog = mainThreadWatchdog,
                flutterHeartbeatDiagnostics = heartbeatDiagnostics,
                scheduler = ExecutorAndroidWatchdogTaskScheduler(watchdogExecutor),
            )
            val runtimeDiagnostics = AndroidRuntimeDiagnosticsCollector.fromContext(
                context,
                onError = onError,
            )
            return AndroidActivityDiagnostics(
                startWatchdogs = watchdogCoordinator::start,
                updateWatchdogVisibility = watchdogCoordinator::setVisible,
                stopOwners = {
                    watchdogCoordinator.stop()
                    telemetryLane.close()
                },
                recordMotionAction = inputDiagnostics::recordMotionAction,
                uiTelemetrySink = telemetryLane,
                hostDiagnosticsProvider = {
                    val failures = mutableListOf<AndroidDiagnosticsCollectionFailure>()
                    val runtime = captureNullable("android_runtime", failures) {
                        runtimeDiagnostics.snapshot()
                    } ?: AndroidRuntimeDiagnosticsSnapshot(
                        app = null,
                        device = null,
                        batteryOptimizationIgnored = null,
                        processExits = null,
                        collectionFailures = emptyList(),
                    )
                    AndroidHostDiagnosticsProjector.project(
                        AndroidActivityDiagnosticsObservation(
                            runtime = runtime,
                            flutter = captureNullable("flutter_ui", failures) {
                                heartbeatDiagnostics.snapshot()
                            },
                            uiTelemetryOwner = captureNullable("ui_telemetry_owner", failures) {
                                telemetryLane.snapshot()
                            },
                            nativeInput = captureNullable("android_input", failures) {
                                inputDiagnostics.snapshot()
                            },
                            mainLooper = captureNullable("android_main_looper", failures) {
                                mainThreadWatchdog.snapshot()
                            },
                            vpnDataPlane = captureNullable("android_vpn_data_plane", failures) {
                                AndroidVpnDataPlaneDiagnosticsCollector.snapshot()
                            },
                            vpnContinuity = captureNullable("android_vpn_continuity", failures) {
                                Mihomo.tunnelContinuity()?.takeIf { it.isNotEmpty() }?.let {
                                    AndroidVpnContinuityDiagnostics.parseFrom(it)
                                }
                            },
                            collectionFailures = failures.toList(),
                            observedUnixMs = System.currentTimeMillis(),
                        ),
                    )
                },
            )
        }

        internal fun forTest(
            startWatchdogs: () -> Unit = {},
            stopWatchdogs: () -> Unit = {},
            recordMotionAction: (Int) -> Unit = {},
            telemetrySink: UiTelemetrySink = object : UiTelemetrySink {
                override fun submitHeartbeat(request: UiHeartbeatRequest): UiTelemetryReceipt =
                    UiTelemetryReceipt(
                        request.sessionID,
                        request.sequence,
                        UiTelemetryDisposition.RejectedInvalid,
                    )

                override fun submitSessionEnd(request: UiSessionEndRequest): UiTelemetryReceipt =
                    UiTelemetryReceipt(
                        request.sessionID,
                        request.lastSequence,
                        UiTelemetryDisposition.RejectedInvalid,
                    )
            },
            hostDiagnosticsProvider: () -> HostDiagnosticsSnapshot = {
                HostDiagnosticsSnapshot.getDefaultInstance()
            },
        ): AndroidActivityDiagnostics = AndroidActivityDiagnostics(
            startWatchdogs = startWatchdogs,
            stopOwners = stopWatchdogs,
            recordMotionAction = recordMotionAction,
            uiTelemetrySink = telemetrySink,
            hostDiagnosticsProvider = hostDiagnosticsProvider,
        )

        private fun <T> captureNullable(
            label: String,
            failures: MutableList<AndroidDiagnosticsCollectionFailure>,
            provider: () -> T,
        ): T? = try {
            provider()
        } catch (error: Throwable) {
            failures += AndroidDiagnosticsCollectionFailure(
                label = label,
                message = error.message ?: error.javaClass.simpleName,
            )
            null
        }
    }
}
