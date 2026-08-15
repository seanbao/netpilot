package app.netpilot.android

import android.Manifest
import android.annotation.SuppressLint
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.net.VpnService
import android.os.Build
import android.os.Handler
import android.os.Looper
import android.service.quicksettings.Tile
import android.service.quicksettings.TileService
import android.widget.Toast
import io.nekohasekai.netpilot.Netpilot
import java.util.concurrent.Executors
import java.util.concurrent.atomic.AtomicBoolean

/** Framework adapter for the NetPilot Quick Settings toggle. */
class NetpilotQuickSettingsTileService : TileService() {
    private val mainHandler = Handler(Looper.getMainLooper())

    @Volatile
    private var listening = false

    @Volatile
    private var destroyed = false

    override fun onTileAdded() {
        super.onTileAdded()
        AndroidQuickSettingsTileRefresh.request(applicationContext)
    }

    override fun onStartListening() {
        super.onStartListening()
        listening = true
        refreshAsync()
    }

    override fun onStopListening() {
        listening = false
        super.onStopListening()
    }

    override fun onClick() {
        super.onClick()
        if (isLocked) {
            // Turning a VPN off changes the device's traffic protection, so a lock-screen click
            // must never execute until Android has authenticated the device owner.
            unlockAndRun(::submitToggle)
        } else {
            submitToggle()
        }
    }

    override fun onDestroy() {
        destroyed = true
        listening = false
        super.onDestroy()
    }

    private fun submitToggle() {
        if (destroyed) return
        renderPendingAction()
        val applicationContext = applicationContext
        val accepted = AndroidQuickSettingsTileProcessRuntime.submitToggle(
            action = { productionCoordinator(applicationContext).toggle() },
            completion = { result ->
                mainHandler.post {
                    result.fold(
                        onSuccess = ::presentToggleResult,
                        onFailure = { failure ->
                            presentToggleResult(
                                AndroidQuickSettingsTileToggleResult.OpenApp(
                                    AndroidQuickSettingsTileOpenAppReason.ActionFailed,
                                    failure,
                                ),
                            )
                        },
                    )
                }
            },
        )
        if (!accepted) {
            showMessage(R.string.quick_settings_tile_busy_message)
            refreshAsync()
        }
    }

    private fun refreshAsync() {
        val applicationContext = applicationContext
        AndroidQuickSettingsTileProcessRuntime.submitRead(
            action = {
                val composition = AndroidNetpilotPlatformStateProcessRuntime.acquire(
                    applicationContext,
                )
                AndroidQuickSettingsTileStateProjector.project(
                    composition.repository.snapshotAuthority(),
                )
            },
            completion = { result ->
                mainHandler.post {
                    if (!destroyed && listening) {
                        render(
                            result.getOrElse { failure ->
                                logFailure("Quick Settings state refresh failed", failure)
                                AndroidQuickSettingsTilePhase.NeedsAttention
                            },
                        )
                    }
                }
            },
        )
    }

    private fun productionCoordinator(
        context: Context,
    ): AndroidQuickSettingsTileToggleCoordinator {
        val composition = AndroidNetpilotPlatformStateProcessRuntime.acquire(context)
        val snapshots = AndroidQuickSettingsTileActionSnapshotSource {
            AndroidQuickSettingsTileActionSnapshot.from(
                composition.repository.snapshotAuthority(),
            )
        }
        val mutations = AndroidRepositoryControlV1PlatformHostMutationOperations(
            repository = composition.repository,
            outboxScheduler = composition.outboxScheduler,
        )
        val core = AndroidCoreControlV1RuntimeOperations(
            ensureCoreInitialized = { AndroidNetpilotCoreRuntime.ensureInitialized(context) },
            executeCoreControlV1 = Netpilot::executeCoreControlV1,
            // The tile performs only OP105. Start artifact preparation remains owned by the
            // process Host graph and no Core mutation can arrive through this read-only client.
            onCommittedRuntimeMutation = {},
        )
        val start = AndroidQuickSettingsTileStartCoordinator(
            snapshots = snapshots,
            activeProfile = AndroidQuickSettingsCoreActiveProfileSource(core),
            mutations = mutations,
        )
        val stop = AndroidVpnNotificationStopCoordinator(
            authority = AndroidVpnNotificationStopAuthoritySource {
                composition.repository.snapshotAuthority().notificationStopAuthority()
            },
            mutations = mutations,
        )
        return AndroidQuickSettingsTileToggleCoordinator(
            recoverAuthority = { composition.recoverDurableAuthorityNow() },
            snapshots = snapshots,
            readiness = AndroidQuickSettingsTileStartReadinessSource {
                when {
                    VpnService.prepare(context) != null ->
                        AndroidQuickSettingsTileStartReadiness.VpnPermissionRequired
                    !context.getSystemService(NotificationManager::class.java)
                        .areNotificationsEnabled() ->
                        AndroidQuickSettingsTileStartReadiness.NotificationPermissionRequired
                    Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU &&
                        context.checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) !=
                        PackageManager.PERMISSION_GRANTED ->
                        AndroidQuickSettingsTileStartReadiness.NotificationPermissionRequired
                    else -> AndroidQuickSettingsTileStartReadiness.Ready
                }
            },
            startAction = start::start,
            stopAction = AndroidQuickSettingsTileStopAction(stop::stopTarget),
        )
    }

    private fun presentToggleResult(result: AndroidQuickSettingsTileToggleResult) {
        AndroidQuickSettingsTileRefresh.schedule(applicationContext)
        when (result) {
            is AndroidQuickSettingsTileToggleResult.Accepted -> {
                NetpilotLog.i(
                    TAG,
                    "Quick Settings ${result.direction.name.lowercase()} accepted",
                )
                refreshAsync()
            }
            is AndroidQuickSettingsTileToggleResult.NoChange -> {
                render(result.phase)
                if (
                    result.phase == AndroidQuickSettingsTilePhase.Starting ||
                    result.phase == AndroidQuickSettingsTilePhase.Stopping
                ) {
                    showMessage(R.string.quick_settings_tile_busy_message)
                }
            }
            is AndroidQuickSettingsTileToggleResult.OpenApp -> {
                result.failure?.let { failure ->
                    logFailure("Quick Settings toggle failed", failure)
                }
                showMessage(result.reason.messageResource())
                openMainActivity(result.reason)
                refreshAsync()
            }
        }
    }

    private fun render(phase: AndroidQuickSettingsTilePhase) {
        if (destroyed) return
        val tile = qsTile ?: return
        val stateText = getString(phase.stateResource())
        tile.label = getString(R.string.quick_settings_tile_label)
        tile.state = when (phase) {
            AndroidQuickSettingsTilePhase.On -> Tile.STATE_ACTIVE
            AndroidQuickSettingsTilePhase.Off,
            AndroidQuickSettingsTilePhase.NeedsAttention,
            -> Tile.STATE_INACTIVE
            AndroidQuickSettingsTilePhase.Starting,
            AndroidQuickSettingsTilePhase.Stopping,
            -> Tile.STATE_UNAVAILABLE
        }
        tile.contentDescription = getString(
            R.string.quick_settings_tile_content_description,
            stateText,
        )
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            tile.subtitle = stateText
        }
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            tile.stateDescription = stateText
        }
        tile.updateTile()
    }

    private fun renderPendingAction() {
        if (destroyed) return
        val tile = qsTile ?: return
        val stateText = getString(R.string.quick_settings_tile_state_working)
        tile.label = getString(R.string.quick_settings_tile_label)
        tile.state = Tile.STATE_UNAVAILABLE
        tile.contentDescription = getString(
            R.string.quick_settings_tile_content_description,
            stateText,
        )
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            tile.subtitle = stateText
        }
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            tile.stateDescription = stateText
        }
        tile.updateTile()
    }

    private fun showMessage(resource: Int) {
        if (destroyed) return
        Toast.makeText(applicationContext, resource, Toast.LENGTH_SHORT).show()
    }

    private fun openMainActivity(reason: AndroidQuickSettingsTileOpenAppReason) {
        val intent = Intent(applicationContext, MainActivity::class.java)
            .setAction(ACTION_OPEN_FROM_QUICK_SETTINGS)
            .putExtra(EXTRA_OPEN_REASON, reason.name)
            .addFlags(
                Intent.FLAG_ACTIVITY_NEW_TASK or
                    Intent.FLAG_ACTIVITY_CLEAR_TOP or
                    Intent.FLAG_ACTIVITY_SINGLE_TOP,
            )
        try {
            if (destroyed) {
                applicationContext.startActivity(intent)
            } else {
                startActivityAndCollapseCompat(intent)
            }
        } catch (failure: Throwable) {
            logFailure("Quick Settings could not open NetPilot", failure)
        }
    }

    @Suppress("DEPRECATION")
    @SuppressLint("StartActivityAndCollapseDeprecated")
    private fun startActivityAndCollapseCompat(intent: Intent) {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
            val pendingIntent = PendingIntent.getActivity(
                applicationContext,
                OPEN_APP_REQUEST_CODE,
                intent,
                PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
            )
            startActivityAndCollapse(pendingIntent)
        } else {
            startActivityAndCollapse(intent)
        }
    }

    private fun AndroidQuickSettingsTilePhase.stateResource(): Int = when (this) {
        AndroidQuickSettingsTilePhase.Off -> R.string.quick_settings_tile_state_off
        AndroidQuickSettingsTilePhase.On -> R.string.quick_settings_tile_state_on
        AndroidQuickSettingsTilePhase.Starting -> R.string.quick_settings_tile_state_starting
        AndroidQuickSettingsTilePhase.Stopping -> R.string.quick_settings_tile_state_stopping
        AndroidQuickSettingsTilePhase.NeedsAttention ->
            R.string.quick_settings_tile_state_needs_attention
    }

    private fun AndroidQuickSettingsTileOpenAppReason.messageResource(): Int = when (this) {
        AndroidQuickSettingsTileOpenAppReason.VpnPermissionRequired ->
            R.string.quick_settings_tile_vpn_permission_message
        AndroidQuickSettingsTileOpenAppReason.NotificationPermissionRequired ->
            R.string.quick_settings_tile_notification_permission_message
        AndroidQuickSettingsTileOpenAppReason.NoActiveProfile ->
            R.string.quick_settings_tile_profile_message
        AndroidQuickSettingsTileOpenAppReason.NeedsAttention,
        AndroidQuickSettingsTileOpenAppReason.ActionFailed,
        -> R.string.quick_settings_tile_attention_message
    }

    private fun logFailure(message: String, failure: Throwable) {
        NetpilotLog.e(TAG, message, failure)
    }

    private companion object {
        const val TAG = "NetpilotQuickTile"
        const val ACTION_OPEN_FROM_QUICK_SETTINGS =
            "app.netpilot.android.action.OPEN_FROM_QUICK_SETTINGS"
        const val EXTRA_OPEN_REASON = "app.netpilot.android.extra.QUICK_SETTINGS_REASON"
        const val OPEN_APP_REQUEST_CODE = 29
    }
}

/** Process-owned lane prevents rapid tile taps from minting concurrent lifecycle commands. */
internal object AndroidQuickSettingsTileProcessRuntime {
    private val executor = Executors.newSingleThreadExecutor(
        AndroidPlatformStateProcessNamedThreadFactory("netpilot-quick-tile"),
    )
    private val toggleInFlight = AtomicBoolean(false)

    fun submitToggle(
        action: () -> AndroidQuickSettingsTileToggleResult,
        completion: (Result<AndroidQuickSettingsTileToggleResult>) -> Unit,
    ): Boolean {
        if (!toggleInFlight.compareAndSet(false, true)) return false
        try {
            executor.execute {
                val result = runCatching(action)
                toggleInFlight.set(false)
                completion(result)
            }
        } catch (failure: Throwable) {
            toggleInFlight.set(false)
            completion(Result.failure(failure))
        }
        return true
    }

    fun submitRead(
        action: () -> AndroidQuickSettingsTilePhase,
        completion: (Result<AndroidQuickSettingsTilePhase>) -> Unit,
    ) {
        try {
            executor.execute { completion(runCatching(action)) }
        } catch (failure: Throwable) {
            completion(Result.failure(failure))
        }
    }
}

/** Bridges durable phase changes to Android's active-tile refresh protocol. */
internal class AndroidQuickSettingsTileAuthorityObserver(
    context: Context,
) : AndroidPlatformStateAuthorityPublicationObserver {
    private val applicationContext = context.applicationContext
    private val phaseChanges = AndroidQuickSettingsTilePhaseChangeNotifier {
        AndroidQuickSettingsTileRefresh.request(applicationContext)
    }

    override fun published(authority: AndroidPlatformStateAuthority) {
        phaseChanges.observe(AndroidQuickSettingsTileStateProjector.project(authority))
    }
}

/** Requests fresh SystemUI state now and after the bounded asynchronous Start/Stop stages. */
internal object AndroidQuickSettingsTileRefresh {
    private val delaysMs = longArrayOf(0L, 250L, 1_000L, 3_000L, 10_000L)

    fun request(context: Context): Boolean = runCatching {
        TileService.requestListeningState(
            context.applicationContext,
            ComponentName(
                context.applicationContext,
                NetpilotQuickSettingsTileService::class.java,
            ),
        )
        true
    }.getOrElse { failure ->
        NetpilotLog.w("NetpilotQuickTile", "Quick Settings refresh request failed", failure)
        false
    }

    fun schedule(context: Context) {
        val applicationContext = context.applicationContext
        val handler = Handler(Looper.getMainLooper())
        delaysMs.forEach { delayMs ->
            handler.postDelayed({ request(applicationContext) }, delayMs)
        }
    }
}
