package app.netpilot.android

import android.Manifest
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Build
import androidx.work.Constraints
import androidx.work.ExistingPeriodicWorkPolicy
import androidx.work.NetworkType
import androidx.work.PeriodicWorkRequest
import androidx.work.WorkManager
import androidx.work.Worker
import androidx.work.WorkerParameters
import java.util.concurrent.TimeUnit

class AndroidSubscriptionCheckWorker(context: Context, parameters: WorkerParameters) :
    Worker(context, parameters) {
    override fun doWork(): Result {
        if (AndroidNetpilotDirectRecoveryWorkManagerBarrier.isActive()) return retryIfAvailable()
        return try {
            AndroidDailyUseProcessRuntime.subscriptionChecks(applicationContext).runDueChecks {
                isStopped || AndroidNetpilotDirectRecoveryWorkManagerBarrier.isActive()
            }
            Result.success()
        } catch (_: Exception) {
            // Private owner/download data never enters WorkManager output or logs.
            retryIfAvailable()
        }
    }

    private fun retryIfAvailable() = if (runAttemptCount < 2) Result.retry() else Result.success()
}

internal fun ensureAndroidSubscriptionCheckSchedule(context: Context) {
    AndroidNetpilotDirectRecoveryWorkManagerBarrier.runOrDefer(
        // Direct VPN recovery owns scheduler startup while its barrier is
        // active. No opt-in has been saved and there is no work to defer.
        prepareForDeferral = { error("subscription check scheduling is temporarily unavailable") },
        immediate = {
            val request = PeriodicWorkRequest.Builder(AndroidSubscriptionCheckWorker::class.java, 6, TimeUnit.HOURS)
                .setInitialDelay(1, TimeUnit.MINUTES)
                .setConstraints(Constraints.Builder().setRequiredNetworkType(NetworkType.CONNECTED).build())
                .build()
            WorkManager.getInstance(context).enqueueUniquePeriodicWork(
                "netpilot-subscription-checks", ExistingPeriodicWorkPolicy.KEEP, request,
            ).result.get(10, TimeUnit.SECONDS)
        },
        deferred = {},
    )
}

internal class AndroidSubscriptionUpdateNotifications(private val context: Context) {
    private val manager get() = requireNotNull(context.getSystemService(NotificationManager::class.java))

    fun show(owner: AndroidSubscriptionCheckOwner): Boolean {
        if (!manager.areNotificationsEnabled()) return false
        if (Build.VERSION.SDK_INT >= 33 &&
            context.checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED) return false
        val builder = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            manager.createNotificationChannel(NotificationChannel(CHANNEL_ID,
                context.getString(R.string.subscription_update_channel), NotificationManager.IMPORTANCE_LOW))
            if (manager.getNotificationChannel(CHANNEL_ID)?.importance == NotificationManager.IMPORTANCE_NONE) return false
            Notification.Builder(context, CHANNEL_ID)
        } else {
            @Suppress("DEPRECATION")
            Notification.Builder(context)
        }
        val review = AndroidLaunchHandoff.SubscriptionReview(owner.profileId, owner.sourceId, owner.urlSha256)
        val open = PendingIntent.getActivity(context, review.intentKey.hashCode(),
            Intent(context, MainActivity::class.java).setAction(AndroidLaunchHandoffParser.SUBSCRIPTION_REVIEW)
                .setData(android.net.Uri.parse(review.intentKey))
                .putExtra("profileId", review.profileId).putExtra("sourceId", review.sourceId)
                .putExtra("urlSha256", review.urlSha256)
                .addFlags(Intent.FLAG_ACTIVITY_CLEAR_TOP or Intent.FLAG_ACTIVITY_SINGLE_TOP),
            PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
        return runCatching {
            manager.notify(tag(owner.profileId), NOTIFICATION_ID, builder
                .setSmallIcon(smallIcon)
                .setContentTitle(context.getString(R.string.subscription_update_title))
                .setContentText(context.getString(R.string.subscription_update_body))
                .setVisibility(Notification.VISIBILITY_PRIVATE)
                .setContentIntent(open)
                .setAutoCancel(true)
                .build())
        }.isSuccess
    }

    fun cancel(profileId: String) {
        runCatching { manager.cancel(tag(profileId), NOTIFICATION_ID) }
    }

    private fun tag(profileId: String) = subscriptionSHA256(profileId.toByteArray(Charsets.UTF_8))

    companion object {
        val smallIcon = R.drawable.ic_quick_settings_netpilot
        private const val CHANNEL_ID = "netpilot.subscription.updates"
        private const val NOTIFICATION_ID = 228
    }
}
