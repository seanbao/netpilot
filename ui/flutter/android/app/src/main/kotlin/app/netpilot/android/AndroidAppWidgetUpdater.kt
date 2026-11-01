package app.netpilot.android

import android.app.PendingIntent
import android.appwidget.AppWidgetManager
import android.content.Context
import android.content.Intent
import android.os.Build
import android.util.SizeF
import android.widget.RemoteViews
import app.netpilot.contract.v1.ProfileSummary
import java.util.concurrent.Executors

/** Event-driven presentation. No executor or authority read is needed without a placed widget. */
internal object AndroidAppWidgetUpdater {
    private val executor by lazy {
        Executors.newSingleThreadExecutor(AndroidPlatformStateProcessNamedThreadFactory("netpilot-widget"))
    }
    private val updates by lazy { AndroidAppWidgetUpdates() }
    private val profiles = AndroidWidgetProfileCache()

    fun request(context: Context, force: Boolean = false, finish: () -> Unit = {}): Boolean = runCatching {
        val manager = AppWidgetManager.getInstance(context)
        if (manager == null) {
            finish()
        } else {
            val ids = manager.getAppWidgetIds(NetpilotAppWidgetProvider.component(context))
            enqueue(context, manager, ids, force, finish)
        }
        true
    }.getOrElse { failure ->
        logWidgetFailure("find widget instances", failure)
        finish()
        false
    }

    fun enqueue(
        context: Context,
        manager: AppWidgetManager,
        ids: IntArray,
        force: Boolean,
        finish: () -> Unit = {},
    ) {
        if (ids.isEmpty()) {
            finish()
            return
        }
        try {
            executor.execute {
                try {
                    updates.refresh(ids, force, { readPresentation(context) }) { id, presentation ->
                        runCatching {
                            manager.updateAppWidget(id, views(context, manager, id, presentation))
                        }.onFailure { logWidgetFailure("publish widget", it) }.isSuccess
                    }
                } finally {
                    finish()
                }
            }
        } catch (failure: RuntimeException) {
            logWidgetFailure("schedule widget update", failure)
            finish()
        }
    }

    fun forget(ids: IntArray) {
        executor.execute { updates.forget(ids) }
    }

    private fun readPresentation(context: Context): AndroidAppWidgetPresentation = runCatching {
        val control = AndroidQuickSettingsTileRuntimeControl(context)
        val (snapshot, profileID) = control.widgetSnapshot()
        val readiness = if (snapshot.phase == AndroidQuickSettingsTilePhase.Off) control.readiness()
        else AndroidQuickSettingsTileStartReadiness.Ready
        val profile = if (readiness == AndroidQuickSettingsTileStartReadiness.Ready) {
            profiles.read(snapshot.phase, profileID, control::activeProfileSummary)
        } else {
            Result.success(null)
        }
        AndroidAppWidgetControl.present(snapshot, readiness, profile)
    }.getOrElse { failure ->
        logWidgetFailure("read widget state", failure)
        AndroidAppWidgetPresentation()
    }

    private fun views(
        context: Context,
        manager: AppWidgetManager,
        id: Int,
        presentation: AndroidAppWidgetPresentation,
    ): RemoteViews {
        val open = PendingIntent.getActivity(
            context, 0, NetpilotAppWidgetProvider.openAppIntent(context), PendingIntent.FLAG_IMMUTABLE,
        )
        val action = when {
            !presentation.actionEnabled -> null
            presentation.toggleKey != null ->
                NetpilotAppWidgetProvider.toggleIntent(context, id, presentation.toggleKey)
            else -> open
        }
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
            return RemoteViews(
                mapOf(
                    SizeF(COMPACT_WIDTH_DP, HEIGHT_DP) to layout(context, presentation, false, open, action),
                    SizeF(WIDE_WIDTH_DP, HEIGHT_DP) to layout(context, presentation, true, open, action),
                ),
            )
        }
        val width = manager.getAppWidgetOptions(id).getInt(AppWidgetManager.OPTION_APPWIDGET_MIN_WIDTH)
        return layout(context, presentation, width >= WIDE_WIDTH_DP, open, action)
    }

    private fun layout(
        context: Context,
        presentation: AndroidAppWidgetPresentation,
        wide: Boolean,
        open: PendingIntent,
        action: PendingIntent?,
    ): RemoteViews {
        val resource = if (wide) R.layout.netpilot_widget_wide else R.layout.netpilot_widget_compact
        val status = context.getString(presentation.status)
        val detail = presentation.profileName ?: context.getString(presentation.hint)
        return RemoteViews(context.packageName, resource).apply {
            setTextViewText(R.id.netpilot_widget_status, status)
            if (wide) {
                setTextViewText(R.id.netpilot_widget_detail, detail)
                setContentDescription(R.id.netpilot_widget_detail, if (presentation.profileName == null) detail
                    else context.getString(R.string.widget_profile_description, detail))
                bindProfileLabel(presentation, open, { activity, shortcut ->
                    PendingIntent.getActivity(context, 0, Intent(context, activity).setAction(shortcut),
                        PendingIntent.FLAG_IMMUTABLE)
                }, ::setOnClickPendingIntent)
                setOnClickPendingIntent(android.R.id.background, open)
            }
            setContentDescription(R.id.netpilot_widget_body, context.getString(R.string.widget_body_description, status))
            setOnClickPendingIntent(R.id.netpilot_widget_body, open)
            setTextViewText(R.id.netpilot_widget_action, context.getString(presentation.action.label))
            setContentDescription(
                R.id.netpilot_widget_action,
                if (presentation.actionEnabled) context.getString(presentation.action.description) else status,
            )
            setBoolean(R.id.netpilot_widget_action, "setEnabled", presentation.actionEnabled)
            setOnClickPendingIntent(R.id.netpilot_widget_action, action)
        }
    }

    internal fun <T> bindProfileLabel(
        presentation: AndroidAppWidgetPresentation,
        open: T,
        activityIntent: (Class<AndroidShortcutActivity>, String) -> T,
        bind: (Int, T) -> Unit,
    ) {
        val tap = if (presentation.profileName == null) open else activityIntent(
            AndroidShortcutActivity::class.java, AndroidLaunchHandoff.Shortcut.PROFILES.action)
        bind(R.id.netpilot_widget_detail, tap)
    }

    private const val COMPACT_WIDTH_DP = 140f
    private const val WIDE_WIDTH_DP = 200f
    private const val HEIGHT_DP = 48f
}

/** Confined to the widget publication executor. */
internal class AndroidWidgetProfileCache {
    private var summary: ProfileSummary? = null

    fun read(phase: AndroidQuickSettingsTilePhase, profileID: String?, load: () -> ProfileSummary?): Result<ProfileSummary?> {
        val cached = summary
        if ((phase == AndroidQuickSettingsTilePhase.Starting || phase == AndroidQuickSettingsTilePhase.Stopping) &&
            cached != null && cached.id == profileID
        ) return Result.success(cached)
        return runCatching(load).also { summary = it.getOrNull() }
    }
}

internal fun logWidgetFailure(operation: String, failure: Throwable) {
    NetpilotLog.w("NetpilotWidget", "$operation failed (${failure.javaClass.simpleName})")
}
