package app.netpilot.android

import android.content.Context
import java.util.Locale

internal object AndroidVpnNotificationSpeedPreference {
    private const val STORE = "netpilot_notification_display"
    private const val LIVE_SPEED = "live_speed"

    fun enabled(context: Context): Boolean = preferences(context).getBoolean(LIVE_SPEED, false)

    @Synchronized
    fun setEnabled(context: Context, enabled: Boolean): Boolean {
        val preferences = preferences(context)
        if (preferences.getBoolean(LIVE_SPEED, false) != enabled) {
            preferences.edit().putBoolean(LIVE_SPEED, enabled).apply()
            if (enabled) {
                AndroidVpnProcessController.activeService?.enableNotificationLiveSpeed()
            } else {
                AndroidVpnProcessController.clearNotificationLiveSpeed()
            }
        }
        return enabled
    }

    private fun preferences(context: Context) =
        context.applicationContext.getSharedPreferences(STORE, Context.MODE_PRIVATE)
}

internal data class AndroidVpnNotificationSpeed(val upload: Long, val download: Long) {
    fun subtext(): String = "↑ ${formatRate(upload)} · ↓ ${formatRate(download)}"

    private fun formatRate(bytes: Long): String {
        val kib = 1024.0
        val mib = kib * 1024
        return when {
            bytes >= mib -> String.format(Locale.ROOT, "%.1f MiB/s", bytes / mib)
            bytes >= kib -> String.format(Locale.ROOT, "%.1f KiB/s", bytes / kib)
            else -> "$bytes B/s"
        }
    }

    companion object {
        val Idle = AndroidVpnNotificationSpeed(0, 0)
    }
}

/** One optional cosmetic update in flight. The existing monitor supplies both traffic and idle ticks. */
internal class AndroidVpnLiveSpeedThrottle {
    class Update(val owner: String, val subtext: String, val idle: Boolean)

    @Volatile var interactive = true
        private set

    /** A rate from before screen-off cannot be published after wake. */
    @Synchronized
    fun setDisplayActive(active: Boolean): Boolean {
        if (interactive == active) return false
        interactive = active
        disable()
        return true
    }

    private var published: Update? = null
    private var pending: Update? = null
    private var lastAttemptMs: Long? = null
    private var lastTrafficReadMs: Long? = null
    private var idleFailures = 0

    fun readTrafficIfDue(nowMs: Long, read: () -> AndroidVpnNotificationSpeed): AndroidVpnNotificationSpeed? {
        synchronized(this) {
            if (!interactive || pending != null || remainingMs(nowMs) > 0 ||
                lastTrafficReadMs?.let { nowMs - it < 2_000 } == true
            ) return null
            // Even unchanged rates or a failed JNI read consume this sampling interval.
            lastTrafficReadMs = nowMs
        }
        return read()
    }

    @Synchronized
    fun sample(owner: String, speed: AndroidVpnNotificationSpeed, nowMs: Long): Update? {
        if (!interactive || pending != null || remainingMs(nowMs) > 0) return null
        val idle = speed == AndroidVpnNotificationSpeed.Idle
        if (idle && published?.idle != false) return null
        if (!idle) idleFailures = 0
        val previous = published?.takeIf { it.owner == owner }
        val subtext = speed.subtext()
        if (previous?.subtext == subtext) return null
        return Update(owner, subtext, idle).also {
            pending = it
            lastAttemptMs = nowMs
        }
    }

    @Synchronized
    fun unpublished(): Boolean = interactive && pending == null && published == null

    @Synchronized
    fun isPending(update: Update): Boolean = pending === update

    /** The monitor may already be parked when this acknowledgement arrives. */
    @Synchronized
    fun settle(update: Update, applied: Boolean, nowMs: Long): Boolean {
        if (pending !== update) return false
        pending = null
        if (applied) {
            published = update
            lastAttemptMs = nowMs
            idleFailures = 0
        } else if (update.idle) {
            idleFailures = minOf(2, idleFailures + 1)
            lastAttemptMs = nowMs
        }
        return idleDelayMs(nowMs) != null
    }

    // Allow one retry for a failed idle flush. Never poll indefinitely on a parked VPN.
    @Synchronized
    fun idleDelayMs(nowMs: Long): Long? =
        if (pending == null && published?.idle == false && idleFailures < 2) remainingMs(nowMs) else null

    private fun remainingMs(nowMs: Long): Long =
        lastAttemptMs?.let { (2_000 - (nowMs - it)).coerceAtLeast(0) } ?: 0

    @Synchronized
    fun disable(): Boolean {
        val needsClear = published != null || pending != null
        published = null
        pending = null
        lastAttemptMs = null
        lastTrafficReadMs = null
        idleFailures = 0
        return needsClear
    }
}

/** A compact, visible body on skins that suppress Notification.EXTRA_SUB_TEXT. */
internal object AndroidVpnSpeedLine {
    private const val RATE = """(?:[0-9]+ B/s|[0-9]+\.[0-9] [KM]iB/s)"""
    private val valid = Regex("↑ $RATE · ↓ $RATE")

    fun display(body: String, rate: String?): String =
        if (rate != null && valid.matches(rate)) "$rate  ·  $body" else body

    // Only remove a canonical speed decoration generated by this app.
    // Any changed status text still has to match its durable content hash.
    fun status(displayed: String, rate: String?): String =
        if (rate != null && valid.matches(rate)) displayed.removePrefix("$rate  ·  ") else displayed
}

/** Use the bytes between monitor reads, including short transfers that have already closed. */
internal class AndroidVpnSpeedSampler {
    private var epoch: String? = null
    private var timestamp = 0L
    private var previous = AndroidVpnNotificationSpeed.Idle

    @Synchronized
    fun sample(
        owner: String,
        now: Long,
        totals: AndroidVpnNotificationSpeed,
        current: AndroidVpnNotificationSpeed,
    ): AndroidVpnNotificationSpeed {
        val elapsed = now - timestamp
        val before = previous
        val continuous = epoch == owner && elapsed in 1L..6_000L &&
            totals.upload >= before.upload && totals.download >= before.download
        epoch = owner
        timestamp = now
        previous = totals
        if (!continuous) return current
        return AndroidVpnNotificationSpeed(
            ((totals.upload - before.upload) * 1000.0 / elapsed).toLong(),
            ((totals.download - before.download) * 1000.0 / elapsed).toLong(),
        )
    }

    @Synchronized
    fun reset() {
        epoch = null
    }
}
