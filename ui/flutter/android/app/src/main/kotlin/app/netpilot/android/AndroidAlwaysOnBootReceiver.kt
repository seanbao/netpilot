package app.netpilot.android

import android.content.BroadcastReceiver
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.content.ServiceConnection
import android.content.pm.PackageManager
import android.database.ContentObserver
import android.os.Build
import android.os.Handler
import android.os.IBinder
import android.os.Looper
import android.os.UserManager
import android.provider.Settings
import androidx.annotation.ChecksSdkIntAtLeast
import java.util.concurrent.atomic.AtomicBoolean

/** Requests one recovery through Android's post-unlock foreground-service allowance. */
class AndroidAlwaysOnBootReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        if (intent.action != Intent.ACTION_BOOT_COMPLETED || !canUseAndroidAlwaysOnBoot(context)) return
        val app = context.applicationContext
        if (!AndroidAlwaysOnBootEnrollment.claimNewBoot(app)) return

        auditAndroidAlwaysOnBoot("broadcast_received")
        val pending = goAsync()
        AndroidAlwaysOnBootConnection(app, pending::finish).start()
    }
}

@ChecksSdkIntAtLeast(api = Build.VERSION_CODES.Q)
internal fun canUseAndroidAlwaysOnBoot(context: Context): Boolean =
    Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q && !context.isDeviceProtectedStorage &&
        context.getSystemService(UserManager::class.java)?.isUserUnlocked == true

/** The component enable bit allows delivery. The private marker also suppresses same-boot replay. */
internal object AndroidAlwaysOnBootEnrollment {
    @Synchronized
    fun update(context: Context, managed: Boolean) {
        if (!canUseAndroidAlwaysOnBoot(context)) return
        val component = ComponentName(context, AndroidAlwaysOnBootReceiver::class.java)
        val manager = context.packageManager
        val enabled = manager.getComponentEnabledSetting(component) == PackageManager.COMPONENT_ENABLED_STATE_ENABLED
        if (enabled == managed) return
        val marker = context.getSharedPreferences(PREFERENCES, Context.MODE_PRIVATE).edit()
        val written = if (managed) {
            val boot = readAndroidUnderlayBootIdentity(context.contentResolver) ?: return
            marker.putString(HANDLED_BOOT, boot).commit()
        } else {
            marker.remove(HANDLED_BOOT).commit()
        }
        if (managed && !written) return
        manager.setComponentEnabledSetting(
            component,
            if (managed) PackageManager.COMPONENT_ENABLED_STATE_ENABLED
            else PackageManager.COMPONENT_ENABLED_STATE_DEFAULT,
            PackageManager.DONT_KILL_APP,
        )
        auditAndroidAlwaysOnBoot(if (managed) "enrolled" else "disarmed")
    }

    @Synchronized
    fun claimNewBoot(context: Context): Boolean = runCatching {
        val boot = readAndroidUnderlayBootIdentity(context.contentResolver) ?: return false
        val store = context.getSharedPreferences(PREFERENCES, Context.MODE_PRIVATE)
        val previous = store.getString(HANDLED_BOOT, null)
        previous != null && previous != boot && store.edit().putString(HANDLED_BOOT, boot).commit()
    }.getOrDefault(false)

    private const val PREFERENCES = "netpilot_always_on_boot"
    private const val HANDLED_BOOT = "handled_boot"
}

/** Only a running VPN can enroll. A settings notification prompts a fresh public OS owner check. */
internal class AndroidAlwaysOnBootEnrollmentObserver(
    private val context: Context,
    private val managedIfRunning: () -> Boolean?,
) {
    private var observing = false
    private var closed = false
    private val observer = object : ContentObserver(Handler(Looper.getMainLooper())) {
        override fun onChange(selfChange: Boolean) {
            refresh()
        }
    }

    @Synchronized
    fun running() {
        if (closed || !runCatching { canUseAndroidAlwaysOnBoot(context) }.getOrDefault(false)) return
        if (!observing) {
            observing = runCatching {
                // This URI is a change notification only. Its value is never read and its
                // availability is optional. Some Android builds do not redeliver a start when
                // the Settings toggle changes for an already-established VPN.
                context.contentResolver.registerContentObserver(
                    Settings.Secure.getUriFor("always_on_vpn_app"),
                    false,
                    observer,
                )
            }.isSuccess
        }
        refresh()
    }

    @Synchronized
    fun close() {
        closed = true
        if (observing) runCatching { context.contentResolver.unregisterContentObserver(observer) }
        observing = false
    }

    @Synchronized
    private fun refresh() {
        if (closed) return
        runCatching { managedIfRunning()?.let { AndroidAlwaysOnBootEnrollment.update(context, it) } }
            .onFailure { auditAndroidAlwaysOnBoot("enrollment_unavailable") }
    }
}

/** Same-process authorization query. The binding cannot ask the service to use a profile. */
internal class AndroidAlwaysOnBootBinder(
    val requestRecovery: () -> AndroidAlwaysOnBootRequestResult,
) : android.os.Binder()

internal enum class AndroidAlwaysOnBootRequestResult {
    WaitingForAndroidGrant,
    AlreadyRunning,
    Skipped,
    Requested,
}

internal fun requestAndroidAlwaysOnBootRecovery(
    eligible: Boolean,
    currentAndroidGrant: () -> Boolean,
    alreadyRunning: () -> Boolean,
    requestForeground: () -> Boolean,
): AndroidAlwaysOnBootRequestResult = when {
    !eligible -> AndroidAlwaysOnBootRequestResult.Skipped
    !currentAndroidGrant() -> AndroidAlwaysOnBootRequestResult.WaitingForAndroidGrant
    alreadyRunning() -> AndroidAlwaysOnBootRequestResult.AlreadyRunning
    requestForeground() -> AndroidAlwaysOnBootRequestResult.Requested
    else -> AndroidAlwaysOnBootRequestResult.Skipped
}

internal const val ANDROID_ALWAYS_ON_BOOT_BIND_ACTION = "app.netpilot.android.action.CHECK_ALWAYS_ON_AFTER_BOOT"

/** Consumed only by the explicit, private matching Service action in the same process. */
internal class AndroidAlwaysOnBootWake {
    private val requested = AtomicBoolean()

    fun request(launch: () -> Boolean): Boolean {
        if (!requested.compareAndSet(false, true)) return false
        val accepted = runCatching(launch).getOrDefault(false)
        if (!accepted) requested.set(false)
        return accepted
    }

    fun consume(): Boolean = requested.compareAndSet(true, false)
}

/** Both Android binding callbacks and this deadline run on the main looper. */
private class AndroidAlwaysOnBootConnection(
    private val context: Context,
    private val finishBroadcast: () -> Unit,
) : ServiceConnection {
    private val handler = Handler(Looper.getMainLooper())
    private val timeout = Runnable {
        finish(if (pendingCheck != null) "android_grant_unconfirmed" else "authority_check_timed_out")
    }
    private val check = Runnable { checkCurrentGrant() }
    private var pendingCheck: AndroidAlwaysOnBootBinder? = null
    private var bound = false
    private var finished = false

    fun start() {
        handler.postDelayed(timeout, BROADCAST_BUDGET_MS)
        bound = runCatching {
            context.bindService(
                Intent(context, NetpilotVpnService::class.java).setAction(ANDROID_ALWAYS_ON_BOOT_BIND_ACTION),
                this,
                Context.BIND_AUTO_CREATE,
            )
        }.getOrDefault(false)
        if (!bound) finish("authority_check_unavailable")
    }

    override fun onServiceConnected(name: ComponentName, binder: IBinder) {
        if (finished) return
        pendingCheck = binder as? AndroidAlwaysOnBootBinder
        checkCurrentGrant()
    }

    private fun checkCurrentGrant() {
        val binder = pendingCheck ?: return finish("authority_check_unavailable")
        when (runCatching(binder.requestRecovery).getOrNull()) {
            AndroidAlwaysOnBootRequestResult.WaitingForAndroidGrant -> {
                // A cold VpnService can temporarily observe no grant even when Settings retained
                // the owner. Keep the verified enrollment, and recheck only within this broadcast.
                handler.removeCallbacks(check)
                handler.postDelayed(check, GRANT_RECHECK_MS)
            }
            AndroidAlwaysOnBootRequestResult.AlreadyRunning -> finish("already_running")
            AndroidAlwaysOnBootRequestResult.Requested -> finish("service_requested")
            AndroidAlwaysOnBootRequestResult.Skipped -> finish("service_request_skipped")
            null -> finish("authority_check_unavailable")
        }
    }

    override fun onServiceDisconnected(name: ComponentName) = finish("authority_check_disconnected")

    override fun onNullBinding(name: ComponentName) = finish("authority_check_unavailable")

    override fun onBindingDied(name: ComponentName) = finish("authority_check_disconnected")

    private fun finish(phase: String) {
        if (finished) return
        finished = true
        handler.removeCallbacks(timeout)
        handler.removeCallbacks(check)
        pendingCheck = null
        if (bound) runCatching { context.unbindService(this) }
        auditAndroidAlwaysOnBoot(phase)
        finishBroadcast()
    }

    private companion object {
        const val BROADCAST_BUDGET_MS = 7_000L
        const val GRANT_RECHECK_MS = 500L
    }
}

internal fun auditAndroidAlwaysOnBoot(phase: String) {
    NetpilotLog.audit("NetpilotAlwaysOn", "netpilot_always_on_boot schema=1 phase=$phase")
}
