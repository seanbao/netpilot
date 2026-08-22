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
