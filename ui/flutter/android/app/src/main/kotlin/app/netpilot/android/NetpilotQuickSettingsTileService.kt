package app.netpilot.android

import android.annotation.SuppressLint
import android.app.PendingIntent
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.os.Build
import android.os.Handler
import android.os.Looper
import android.service.quicksettings.Tile
import android.service.quicksettings.TileService
import android.widget.Toast
import java.util.concurrent.CopyOnWriteArraySet
import java.util.concurrent.Executors

/** Main-thread, one pending click per listening session. Bind before requesting unlock. */
internal class AndroidQuickSettingsTileTap(
    private val locked: () -> Boolean,
    private val unlock: (() -> Unit) -> Unit,
    private val submit: (AndroidQuickSettingsTileActionSnapshot) -> Unit,
) {
    private var waitingForRead = false
    private var lockedAtTap = false
    private var unlockRequest: Any? = null

    fun click(snapshot: AndroidQuickSettingsTileActionSnapshot?) {
        if (waitingForRead) return
        // A cancelled system unlock has no completion callback. A later
        // explicit tap supersedes that request, even if its callback arrives.
        unlockRequest = null
        waitingForRead = true
        lockedAtTap = locked()
        snapshot?.let(::presented)
    }

    fun presented(snapshot: AndroidQuickSettingsTileActionSnapshot) {
        if (!waitingForRead) return
        waitingForRead = false
        if (lockedAtTap || locked()) {
            val request = Any()
            unlockRequest = request
            unlock {
                if (unlockRequest !== request) return@unlock
                unlockRequest = null
                if (!locked()) submit(snapshot)
            }
        } else {
            submit(snapshot)
        }
    }

    fun stopListening() { waitingForRead = false }
}

/** Framework adapter for the NetPilot Quick Settings toggle. */
class NetpilotQuickSettingsTileService : TileService() {
    private val mainHandler = Handler(Looper.getMainLooper())

    @Volatile
    private var listening = false

    @Volatile
    private var destroyed = false

    // Framework callbacks and posted worker completions use the main thread.
    private var presentedSnapshot: AndroidQuickSettingsTileActionSnapshot? = null
    private var readFence = Any()
    private var togglePending = false
    private val tap = AndroidQuickSettingsTileTap({ isLocked }, { unlockAndRun(it) }, ::submitToggle)

    private val authorityRefresh: () -> Unit = {
        mainHandler.post {
            if (!destroyed && listening) refreshAsync()
        }
        Unit
    }

    override fun onTileAdded() {
        super.onTileAdded()
        AndroidQuickSettingsTileRefresh.request(applicationContext)
    }

    override fun onStartListening() {
        super.onStartListening()
        listening = true
        // SystemUI may still have the previous process's active tile.
        if (presentedSnapshot == null) render(null)
        AndroidQuickSettingsTileRefresh.addListener(authorityRefresh)
        refreshAsync()
    }

    override fun onStopListening() {
        listening = false
        invalidatePresentedSnapshot()
        AndroidQuickSettingsTileRefresh.removeListener(authorityRefresh)
        super.onStopListening()
    }

    override fun onClick() {
        super.onClick()
        if (!destroyed && listening && !togglePending) tap.click(presentedSnapshot)
    }

    override fun onDestroy() {
        destroyed = true
        listening = false
        invalidatePresentedSnapshot()
        AndroidQuickSettingsTileRefresh.removeListener(authorityRefresh)
        super.onDestroy()
    }

    private fun invalidatePresentedSnapshot() {
        tap.stopListening()
        presentedSnapshot = null
        readFence = Any()
    }

    private fun submitToggle(presented: AndroidQuickSettingsTileActionSnapshot) {
        if (destroyed) return
        if (togglePending) {
            showMessage(R.string.quick_settings_tile_busy_message)
            return
        }
        togglePending = true
        invalidatePresentedSnapshot()
        render(null)
        val applicationContext = applicationContext
        val accepted = AndroidQuickSettingsTileProcessRuntime.submitToggle(
            action = { AndroidQuickSettingsTileRuntimeControl(applicationContext).toggle(presented) },
            completion = { result ->
                mainHandler.post {
                    togglePending = false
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
            togglePending = false
            showMessage(R.string.quick_settings_tile_busy_message)
            refreshAsync()
        }
    }

    private fun refreshAsync() {
        if (destroyed || !listening || togglePending) return
        val applicationContext = applicationContext
        val fence = readFence
        AndroidQuickSettingsTileProcessRuntime.submitRead(
            action = { AndroidQuickSettingsTileRuntimeControl(applicationContext).snapshot() },
            completion = { result ->
                mainHandler.post {
                    if (!destroyed && listening && readFence === fence) {
                        render(
                            result.getOrElse { failure ->
                                logFailure("Quick Settings state refresh failed", failure)
                                AndroidQuickSettingsTileActionSnapshot(
                                    AndroidQuickSettingsTilePhase.NeedsAttention,
                                )
                            },
                        )
                    }
                }
            },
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
                if (
                    result.phase == AndroidQuickSettingsTilePhase.Starting ||
                    result.phase == AndroidQuickSettingsTilePhase.Stopping
                ) {
                    showMessage(R.string.quick_settings_tile_busy_message)
                }
                refreshAsync()
            }
            is AndroidQuickSettingsTileToggleResult.OpenApp -> {
                result.failure?.let { failure ->
                    logFailure("Quick Settings toggle failed", failure)
                }
                showMessage(if (result.failure.isAndroidManagedStopRejection())
                    R.string.vpn_android_always_on_stop else result.reason.messageResource())
                openMainActivity(result.reason)
                refreshAsync()
            }
        }
    }

    private fun render(snapshot: AndroidQuickSettingsTileActionSnapshot?) {
        if (destroyed) return
        val tile = qsTile ?: return
        val phase = snapshot?.phase
        val stateText = getString(phase.systemTileStatusResource())
        tile.label = getString(R.string.quick_settings_tile_label)
        tile.state = if (togglePending) Tile.STATE_UNAVAILABLE else phase.systemTileState()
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
        presentedSnapshot = snapshot
        snapshot?.let(tap::presented)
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

internal fun AndroidQuickSettingsTileOpenAppReason.messageResource(): Int = when (this) {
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

internal fun AndroidQuickSettingsTilePhase?.systemTileState(): Int = when (this) {
    null -> Tile.STATE_INACTIVE
    AndroidQuickSettingsTilePhase.On -> Tile.STATE_ACTIVE
    else -> Tile.STATE_INACTIVE
}

internal fun AndroidQuickSettingsTilePhase?.systemTileStatusResource(): Int = when (this) {
    null -> R.string.quick_settings_tile_state_working
    AndroidQuickSettingsTilePhase.Off -> R.string.quick_settings_tile_state_off
    AndroidQuickSettingsTilePhase.On -> R.string.quick_settings_tile_state_on
    AndroidQuickSettingsTilePhase.Starting -> R.string.quick_settings_tile_state_starting
    AndroidQuickSettingsTilePhase.Stopping -> R.string.quick_settings_tile_state_stopping
    AndroidQuickSettingsTilePhase.NeedsAttention -> R.string.quick_settings_tile_state_needs_attention
}

/** Process-owned lane prevents tile and widget taps from racing lifecycle commands. */
internal object AndroidQuickSettingsTileProcessRuntime {
    private val lane = AndroidQuickSettingsTileTaskLane(
        toggleExecutor = Executors.newSingleThreadExecutor(
            AndroidPlatformStateProcessNamedThreadFactory("netpilot-quick-tile-action"),
        ),
        readExecutor = Executors.newSingleThreadExecutor(
            AndroidPlatformStateProcessNamedThreadFactory("netpilot-quick-tile-read"),
        ),
    )

    fun submitToggle(
        action: () -> AndroidQuickSettingsTileToggleResult,
        completion: (Result<AndroidQuickSettingsTileToggleResult>) -> Unit,
    ): Boolean = lane.submitToggle(action, completion)

    fun submitRead(
        action: () -> AndroidQuickSettingsTileActionSnapshot,
        completion: (Result<AndroidQuickSettingsTileActionSnapshot>) -> Unit,
    ) = lane.submitRead(action, completion)
}

/** Bridges durable phase changes to Android's active-tile refresh protocol. */
internal class AndroidQuickSettingsTileAuthorityObserver(
    context: Context,
) : AndroidPlatformStateAuthorityPublicationObserver {
    private val applicationContext = context.applicationContext
    private val phaseChanges = AndroidQuickSettingsTilePhaseChangeNotifier {
        AndroidQuickSettingsTileRefresh.request(applicationContext)
    }
    private val widgetPhaseChanges = AndroidQuickSettingsTilePhaseChangeNotifier {
        AndroidAppWidgetUpdater.request(applicationContext)
    }

    override fun published(authority: AndroidPlatformStateAuthority) {
        val phase = AndroidQuickSettingsTileStateProjector.project(authority)
        AndroidQuickSettingsTileRefresh.observe(phase)
        phaseChanges.observe(phase)
        widgetPhaseChanges.observe(phase)
    }
}

/** Requests fresh SystemUI state now and after the bounded asynchronous Start/Stop stages. */
internal object AndroidQuickSettingsTileRefresh {
    private val handler by lazy { Handler(Looper.getMainLooper()) }
    private val wakeups = AndroidTileWakeups({ task, delay -> handler.postDelayed(task, delay) },
        { task -> handler.removeCallbacks(task) })
    private val listeners = CopyOnWriteArraySet<() -> Unit>()

    fun observe(phase: AndroidQuickSettingsTilePhase) = wakeups.observe(phase)

    fun addListener(listener: () -> Unit) { listeners.add(listener) }

    fun removeListener(listener: () -> Unit) { listeners.remove(listener) }

    fun request(context: Context): Boolean {
        wakeups.cancel()
        return requestNow(context)
    }

    private fun requestNow(context: Context): Boolean = runCatching {
        listeners.forEach { it() }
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
        wakeups.schedule { requestNow(applicationContext) }
        requestNow(applicationContext)
    }
}

internal class AndroidTileWakeups(
    private val post: (Runnable, Long) -> Unit,
    private val remove: (Runnable) -> Unit,
) {
    private var phase: AndroidQuickSettingsTilePhase? = null
    private var pending: Runnable? = null

    @Synchronized
    fun observe(current: AndroidQuickSettingsTilePhase) {
        phase = current
        if (!needsFollowup()) cancel()
    }

    @Synchronized
    fun schedule(wake: () -> Unit) {
        cancel()
        if (!needsFollowup()) return
        val task = Runnable(wake)
        pending = task
        for (delay in longArrayOf(250L, 1_000L, 3_000L, 10_000L)) post(task, delay)
    }

    private fun needsFollowup() = phase == null || phase == AndroidQuickSettingsTilePhase.Starting ||
        phase == AndroidQuickSettingsTilePhase.Stopping

    @Synchronized
    fun cancel() {
        pending?.let(remove)
        pending = null
    }
}
