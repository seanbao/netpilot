package app.netpilot.android

import android.app.KeyguardManager
import android.app.PendingIntent
import android.appwidget.AppWidgetManager
import android.appwidget.AppWidgetProvider
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Bundle

/** Launcher entry point. The system delivers updates and only our immutable intent can toggle. */
class NetpilotAppWidgetProvider : AppWidgetProvider() {
    override fun onUpdate(context: Context, manager: AppWidgetManager, appWidgetIds: IntArray) {
        if (appWidgetIds.isEmpty()) return
        val pending = goAsync()
        AndroidAppWidgetUpdater.enqueue(context.applicationContext, manager, appWidgetIds, true, pending::finish)
    }

    override fun onAppWidgetOptionsChanged(
        context: Context,
        manager: AppWidgetManager,
        appWidgetId: Int,
        newOptions: Bundle,
    ) = onUpdate(context, manager, intArrayOf(appWidgetId))

    override fun onDeleted(context: Context, appWidgetIds: IntArray) {
        AndroidAppWidgetUpdater.forget(appWidgetIds)
    }

    override fun onReceive(context: Context, intent: Intent) {
        if (intent.action != ACTION_TOGGLE) {
            super.onReceive(context, intent)
            return
        }
        val data = intent.data ?: return
        val segments = data.pathSegments
        if (intent.component != component(context) || segments.size != 2) return
        val id = segments[0].toIntOrNull() ?: return
        val key = segments[1]
        if (id <= 0 || !TOGGLE_KEY.matches(key) || data != toggleData(id, key)) return
        val application = context.applicationContext
        val mayToggle = runCatching {
            val manager = AppWidgetManager.getInstance(application) ?: return
            id in manager.getAppWidgetIds(component(application)) && !application.isWidgetDeviceLocked()
        }.getOrElse { failure ->
            logWidgetFailure("validate widget action", failure)
            false
        }
        if (!mayToggle) return

        val pending = goAsync()
        val accepted = AndroidQuickSettingsTileProcessRuntime.submitToggle(
            action = {
                if (application.isWidgetDeviceLocked()) {
                    AndroidQuickSettingsTileToggleResult.NoChange(AndroidQuickSettingsTilePhase.NeedsAttention)
                } else {
                    val control = AndroidQuickSettingsTileRuntimeControl(application)
                    AndroidAppWidgetControl.click(key, control.snapshot(), control::activeProfileSummary, control::toggle)
                }
            },
            completion = { result ->
                val outcome = result.getOrElse { failure ->
                    logWidgetFailure("handle widget action", failure)
                    AndroidQuickSettingsTileToggleResult.OpenApp(AndroidQuickSettingsTileOpenAppReason.ActionFailed)
                }
                AndroidAppWidgetControl.finishClick(
                    outcome,
                    refreshAll = { finish -> AndroidAppWidgetUpdater.request(application, force = true, finish = finish) },
                    openApp = {
                        try {
                            if (!application.isWidgetDeviceLocked()) {
                                AndroidAppWidgetUpdater.request(application)
                                application.startActivity(openAppIntent(application))
                            }
                        } catch (failure: RuntimeException) {
                            logWidgetFailure("open NetPilot from widget", failure)
                        }
                    },
                    finish = pending::finish,
                )
            },
        )
        if (!accepted) pending.finish()
    }

    private fun Context.isWidgetDeviceLocked(): Boolean {
        val keyguard = getSystemService(KeyguardManager::class.java) ?: return true
        return keyguard.isKeyguardLocked || keyguard.isDeviceLocked
    }

    internal companion object {
        private const val ACTION_TOGGLE = "app.netpilot.android.action.WIDGET_TOGGLE"
        private const val ACTION_OPEN = "app.netpilot.android.action.OPEN_FROM_WIDGET"
        private val TOGGLE_KEY = Regex("(?:start[12]|nst1):[0-9a-f]{64}")

        fun component(context: Context) = ComponentName(context, NetpilotAppWidgetProvider::class.java)

        fun openAppIntent(context: Context) = Intent(context, MainActivity::class.java)
            .setAction(ACTION_OPEN)
            .addFlags(
                Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP or Intent.FLAG_ACTIVITY_SINGLE_TOP,
            )

        fun toggleIntent(context: Context, id: Int, key: String): PendingIntent = PendingIntent.getBroadcast(
            context,
            id,
            Intent(context, NetpilotAppWidgetProvider::class.java)
                .setAction(ACTION_TOGGLE)
                .setData(toggleData(id, key)),
            PendingIntent.FLAG_IMMUTABLE,
        )

        private fun toggleData(id: Int, key: String): Uri = Uri.Builder()
            .scheme("netpilot-widget").authority("toggle").appendPath(id.toString()).appendPath(key).build()
    }
}
