package app.netpilot.android

import android.app.PendingIntent
import android.os.Build
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith

@RunWith(AndroidJUnit4::class)
class AndroidVpnNotificationStopIntentInstrumentedTest {
    @Test
    fun notificationStopIntentHasFixedReceiverActionAndOpaqueTargetData() {
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val target = target(1)
        val intent = AndroidVpnNotificationStopIntentCodec.create(context, target)

        assertEquals(AndroidVpnNotificationStopIntentContract.ACTION, intent.action)
        assertEquals(context.packageName, intent.component?.packageName)
        assertEquals(AndroidVpnNotificationStopReceiver::class.java.name, intent.component?.className)
        assertNull(intent.extras)
        assertEquals(AndroidVpnNotificationStopIntentContract.data(target), intent.dataString)
        assertEquals(target, AndroidVpnNotificationStopIntentCodec.decode(intent))
        assertTrue(AndroidVpnNotificationStopIntentCodec.accepts(intent))
    }

    @Test
    fun notificationStopActionUsesBroadcastBoundary() {
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val stopTarget = target(1)
        val controller = AndroidVpnNotificationController(
            context,
            notificationID = 9911,
            channelID = "netpilot-notification-stop-test",
            activityClass = MainActivity::class.java,
            createStopIntent = { target ->
                AndroidVpnNotificationStopIntentCodec.create(context, target)
            },
            languageProvider = { "en" },
            onFailure = { throw it },
        )
        controller.adoptDurableStamp(stamp(stopTarget))
        val notification = controller.notification("Running", "NetPilot VPN is active")
        val action = notification.actions.single().actionIntent

        assertEquals(1, notification.actions.size)
        assertExactBroadcastIdentity(context, stopTarget, action)
    }

    @Test
    fun differentTunnelTargetsUseDifferentPendingIntentIdentities() {
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val controller = AndroidVpnNotificationController(
            context,
            notificationID = 9912,
            channelID = "netpilot-notification-stop-identity-test",
            activityClass = MainActivity::class.java,
            createStopIntent = { target ->
                AndroidVpnNotificationStopIntentCodec.create(context, target)
            },
            languageProvider = { "en" },
            onFailure = { throw it },
        )
        controller.adoptDurableStamp(stamp(target(1)))
        val first = controller.notification("Running", "NetPilot VPN is active")
        controller.adoptDurableStamp(stamp(target(2)))
        val second = controller.notification("Running", "NetPilot VPN is active")

        assertNotEquals(
            first.actions.single().actionIntent,
            second.actions.single().actionIntent,
        )
    }

    @Test
    fun sameTunnelTargetReusesPendingIntentWithoutCancellingTheVisibleAction() {
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val controller = AndroidVpnNotificationController(
            context,
            notificationID = 9913,
            channelID = "netpilot-notification-stop-same-target-test",
            activityClass = MainActivity::class.java,
            createStopIntent = { target ->
                AndroidVpnNotificationStopIntentCodec.create(context, target)
            },
            languageProvider = { "en" },
            onFailure = { throw it },
        )
        controller.adoptDurableStamp(stamp(target(1)))

        val first = controller.notification("Running", "NetPilot VPN is active")
        val refreshed = controller.notification("Running", "NetPilot VPN is active")

        assertEquals(
            first.actions.single().actionIntent,
            refreshed.actions.single().actionIntent,
        )
    }

    @Test
    fun ordinaryActiveNotificationHasStopWithoutInventingPreferencesReceipt() {
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val active = target(3)
        val id = 9914
        val channel = "netpilot-notification-stop-active-test"
        val controller = AndroidVpnNotificationController(
            context, notificationID = id, channelID = channel,
            activityClass = NotificationOpenTarget::class.java,
            createStopIntent = { AndroidVpnNotificationStopIntentCodec.create(context, it) },
            languageProvider = { "en" }, onFailure = { throw it }, currentStopTarget = { active },
        )
        try {
            controller.adoptDurableStamp(null)
            val notification = controller.notification("Running", "NetPilot VPN is active")
            assertExactBroadcastIdentity(context, active, notification.actions.single().actionIntent)
            assertEquals(active.value, notification.extras.getString(AndroidVpnNotificationController.EXTRA_ACTION_STOP_TARGET))
            assertTrue(!notification.extras.containsKey(AndroidVpnNotificationController.EXTRA_RECEIPT_EFFECT_ID))
            assertTrue(!notification.extras.containsKey(AndroidVpnNotificationController.EXTRA_RECEIPT_CLAIM_FINGERPRINT))
            assertTrue(!notification.extras.containsKey(AndroidVpnNotificationController.EXTRA_RECEIPT_STOP_TARGET))
        } finally {
            cleanupOwnedNotification(context, id, channel, listOf(active))
        }
    }

    @Test
    fun ordinaryNotificationTracksCurrentLogicalTargetAndOmitsActionWithoutActiveOwner() {
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val id = 9915
        val channel = "netpilot-notification-stop-owner-test"
        var active: AndroidVpnNotificationStopTarget? = null
        val controller = AndroidVpnNotificationController(
            context, notificationID = id, channelID = channel,
            activityClass = NotificationOpenTarget::class.java,
            createStopIntent = { AndroidVpnNotificationStopIntentCodec.create(context, it) },
            languageProvider = { "en" }, onFailure = { throw it }, currentStopTarget = { active },
        )
        try {
            assertTrue(controller.notification("Starting", "Preparing").actions.isNullOrEmpty())
            active = target(4)
            val first = controller.notification("Running", "Active")
            active = target(5)
            val second = controller.notification("Running", "Active")
            assertNotEquals(first.actions.single().actionIntent, second.actions.single().actionIntent)
            assertExactBroadcastIdentity(context, target(4), first.actions.single().actionIntent)
            assertExactBroadcastIdentity(context, target(5), second.actions.single().actionIntent)
            active = null
            assertTrue(controller.notification("Stopped", "Stopped").actions.isNullOrEmpty())
        } finally {
            cleanupOwnedNotification(context, id, channel, listOf(target(4), target(5)))
        }
    }

    @Test
    fun ordinaryActiveStopRearmPreservesTargetAndDoesNotMintAReceipt() {
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val active = target(6)
        val id = 9916
        val channel = "netpilot-notification-stop-rearm-active-test"
        val controller = AndroidVpnNotificationController(
            context, notificationID = id, channelID = channel, activityClass = NotificationOpenTarget::class.java,
            createStopIntent = { AndroidVpnNotificationStopIntentCodec.create(context, it) },
            languageProvider = { "en" }, onFailure = { throw it }, currentStopTarget = { active },
        )
        val manager = context.getSystemService(android.content.Context.NOTIFICATION_SERVICE) as android.app.NotificationManager
        try {
            controller.notifyState("Running", "NetPilot VPN is active")
            assertEquals(AndroidVpnNotificationStopRearmResult.Rearmed,
                controller.rearmFailedStop(active) { active })
            val observed = manager.activeNotifications.single { it.id == id }.notification
            assertExactBroadcastIdentity(context, active, observed.actions.single().actionIntent)
            assertEquals(active.value, observed.extras.getString(AndroidVpnNotificationController.EXTRA_ACTION_STOP_TARGET))
            assertTrue(!observed.extras.containsKey(AndroidVpnNotificationController.EXTRA_RECEIPT_EFFECT_ID))
        } finally {
            cleanupOwnedNotification(context, id, channel, listOf(active))
        }
    }

    // Only PendingIntent identity is tested; this isolated target is never launched.
    // It avoids creating/cancelling the user's shared MainActivity open intent.
    private class NotificationOpenTarget : android.app.Activity()

    private fun cleanupOwnedNotification(
        context: android.content.Context,
        id: Int,
        channel: String,
        targets: List<AndroidVpnNotificationStopTarget>,
    ) {
        check(id in 9914..9916 && channel.startsWith("netpilot-notification-stop-"))
        val manager = context.getSystemService(android.content.Context.NOTIFICATION_SERVICE) as android.app.NotificationManager
        try {
            manager.cancel(id)
        } finally {
            try {
                targets.forEach { target ->
                    PendingIntent.getBroadcast(
                        context,
                        AndroidVpnNotificationStopIntentContract.PENDING_INTENT_REQUEST_CODE,
                        AndroidVpnNotificationStopIntentCodec.create(context, target),
                        PendingIntent.FLAG_NO_CREATE or PendingIntent.FLAG_ONE_SHOT or PendingIntent.FLAG_IMMUTABLE,
                    )?.cancel()
                }
                PendingIntent.getActivity(
                    context, 0,
                    android.content.Intent(context, NotificationOpenTarget::class.java)
                        .setFlags(android.content.Intent.FLAG_ACTIVITY_REORDER_TO_FRONT),
                    PendingIntent.FLAG_NO_CREATE or PendingIntent.FLAG_IMMUTABLE,
                )?.cancel()
            } finally {
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) manager.deleteNotificationChannel(channel)
            }
        }
    }

    private fun target(generation: Long) = AndroidVpnNotificationStopTarget.derive(
        "h1:${"a".repeat(32)}",
        AndroidTunnelSessionRef(generation.toString(16).padStart(64, '0'), generation),
    )

    private fun stamp(target: AndroidVpnNotificationStopTarget) =
        AndroidPlatformNotificationReceiptStamp(
            effectID = "e1:${"1".repeat(32)}",
            claimFingerprint = "sha256:${"2".repeat(64)}",
            preferencesGeneration = 1,
            hostStateVersion = AndroidHostStateVersion("h1:${"a".repeat(32)}", 1),
            contentHash = "sha256:${"3".repeat(64)}",
            stopTarget = target,
        )

    private fun assertExactBroadcastIdentity(
        context: android.content.Context,
        target: AndroidVpnNotificationStopTarget,
        actual: PendingIntent,
    ) {
        val expected = PendingIntent.getBroadcast(
            context,
            AndroidVpnNotificationStopIntentContract.PENDING_INTENT_REQUEST_CODE,
            AndroidVpnNotificationStopIntentCodec.create(context, target),
            PendingIntent.FLAG_NO_CREATE or
                PendingIntent.FLAG_ONE_SHOT or
                PendingIntent.FLAG_IMMUTABLE,
        )
        assertNotNull(expected)
        assertEquals(context.packageName, actual.creatorPackage)
        assertEquals(expected, actual)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
            assertTrue(actual.isBroadcast)
            assertTrue(actual.isImmutable)
        }
    }
}
