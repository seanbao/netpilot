package app.netpilot.android

import android.app.NotificationChannel
import android.app.NotificationManager
import android.content.Context
import android.os.Build
import android.os.Handler
import android.os.Looper
import android.os.SystemClock
import androidx.core.app.NotificationCompat
import androidx.core.app.NotificationManagerCompat
import java.util.concurrent.atomic.AtomicInteger

internal class StallHintThrottle {
    private val lastByTarget = mutableMapOf<Pair<String, Int>, Long>()
    private var last: Long? = null

    @Synchronized
    fun admit(host: String, port: Int, now: Long): Boolean {
        if (last?.let { now - it < 10_000L } == true) return false
        lastByTarget.entries.removeAll { now - it.value >= 60_000L }
        val key = host.trimEnd('.').lowercase() to port
        if (key in lastByTarget) return false
        lastByTarget[key] = now
        last = now
        return true
    }
}

internal fun stallHintText(zh: Boolean): String =
    if (zh) "连接超时。重试时可按授权尝试备用线路。"
    else "Connection timed out. Retry to use a backup if your rules allow it."

// A successful retry can be in the same coalesced batch or arrive while
// its predecessor is being committed. Do not surface the old timeout when
// another path has already replied. This never changes Core evidence.
internal fun RuntimeConnectionSnapshot.hasReplyAfter(stall: RuntimeConnectionSnapshot): Boolean {
    if (download <= 0L || !network.equals("tcp", ignoreCase = true) ||
        !host.trimEnd('.').equals(stall.host.trimEnd('.'), ignoreCase = true)
    ) return false
    val samePort = if (destinationPort > 0 && stall.destinationPort > 0) {
        destinationPort == stall.destinationPort
    } else {
        destination.isNotBlank() && destination == stall.destination
    }
    val at = if (closed) closedAt else maxOf(createdAt, sampledAt)
    return samePort && at >= stall.closedAt
}

internal class AndroidStallHints(private val context: Context) {
    private val throttle = StallHintThrottle()

    fun show(snapshot: RuntimeConnectionSnapshot, languageTag: String) {
        if (!snapshot.stallFallbackRecorded || !RuntimeConnectionEventMapper.isSuspect(snapshot) ||
            visibleActivities.get() > 0 || !enabled(context) ||
            !NotificationManagerCompat.from(context).areNotificationsEnabled()) return
        val manager = context.getSystemService(NotificationManager::class.java) ?: return
        val zh = languageTag.startsWith("zh", ignoreCase = true)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            manager.createNotificationChannel(NotificationChannel(CHANNEL,
                if (zh) "连接无响应提示" else "Unresponsive connections", NotificationManager.IMPORTANCE_LOW).apply {
                setSound(null, null)
                enableVibration(false)
                setShowBadge(false)
            })
            if (manager.getNotificationChannel(CHANNEL)?.importance == NotificationManager.IMPORTANCE_NONE) return
        }
        if (!throttle.admit(snapshot.host, snapshot.destinationPort, SystemClock.elapsedRealtime())) return
        val message = stallHintText(zh)
        val notification = NotificationCompat.Builder(context, CHANNEL)
            .setSmallIcon(R.drawable.ic_quick_settings_netpilot)
            .setContentTitle("NetPilot").setContentText(message)
            .setStyle(NotificationCompat.BigTextStyle().bigText(message))
            .setSilent(true).setOnlyAlertOnce(true).setPriority(NotificationCompat.PRIORITY_LOW)
            .setVisibility(NotificationCompat.VISIBILITY_SECRET).setTimeoutAfter(DURATION_MS).build()
        if (visibleActivities.get() > 0 || !enabled(context)) return
        manager.notify(CHANNEL, ID, notification)
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.O) {
            Handler(Looper.getMainLooper()).postDelayed({ manager.cancel(CHANNEL, ID) }, DURATION_MS)
        }
    }

    companion object {
        val visibleActivities = AtomicInteger()
        const val DURATION_MS = 4_000L
        private const val CHANNEL = "netpilot_stall_hints"
        private const val ID = 1047
        private fun prefs(context: Context) =
            context.applicationContext.getSharedPreferences("netpilot_notification_display", Context.MODE_PRIVATE)
        fun enabled(context: Context): Boolean = prefs(context).getBoolean(CHANNEL, false)
        fun enterForeground(context: Context) {
            if (visibleActivities.incrementAndGet() == 1) {
                runCatching {
                    if (enabled(context)) context.getSystemService(NotificationManager::class.java)?.cancel(CHANNEL, ID)
                }
            }
        }

        fun setEnabled(context: Context, enabled: Boolean): Boolean {
            prefs(context).edit().putBoolean(CHANNEL, enabled).apply()
            if (!enabled) context.getSystemService(NotificationManager::class.java)?.cancel(CHANNEL, ID)
            return enabled
        }
    }
}
