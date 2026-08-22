package app.netpilot.android

import android.Manifest
import android.app.Notification
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.pm.PackageManager
import android.os.Build
import android.os.SystemClock
import androidx.test.platform.app.InstrumentationRegistry
import java.util.concurrent.CopyOnWriteArrayList
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidVpnNotificationReceiptInstrumentedTest {
    @Test
    fun durableNotificationExtrasBindExactReceiptAndRenderedContent() {
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val content = AndroidPlatformNotificationContent.Active(
            title = "Running",
            body = "NetPilot VPN is active",
        )
        val request = AndroidPlatformPublishNotificationRequest(
            operation = AndroidHostCommandOperation.UpdateUiPreferences,
            effectID = "e1:${"1".repeat(32)}",
            claimFingerprint = "sha256:${"2".repeat(64)}",
            preferencesGeneration = 17,
            hostStateVersion = AndroidHostStateVersion("h1:${"3".repeat(32)}", 23),
            content = content,
            contentHash = AndroidPlatformNotificationReceiptPolicy.contentHash(content),
            stopTarget = AndroidVpnNotificationStopTarget.derive(
                "h1:${"3".repeat(32)}",
                AndroidTunnelSessionRef("7".repeat(64), 11),
            ),
            languageTag = "en",
            tunnelPhase = AndroidTunnelSessionPhase.Active,
            profileID = "profile-1",
            recoveryRequired = false,
            corrupt = false,
        )
        val controller = AndroidVpnNotificationController(
            context = context,
            notificationID = NetpilotVpnService.NOTIFICATION_ID,
            channelID = "netpilot-receipt-contract-test",
            activityClass = MainActivity::class.java,
            createStopIntent = { target ->
                AndroidVpnNotificationStopIntentCodec.create(context, target)
            },
            languageProvider = { "en" },
            onFailure = { throw it },
        )

        val notification = controller.durableNotification(request)
        val extras = notification.extras

        assertEquals(content.title, extras.getCharSequence(Notification.EXTRA_TITLE).toString())
        assertEquals(content.body, extras.getCharSequence(Notification.EXTRA_TEXT).toString())
        assertEquals(
            request.effectID,
            extras.getString(AndroidVpnNotificationController.EXTRA_RECEIPT_EFFECT_ID),
        )
        assertEquals(
            request.claimFingerprint,
            extras.getString(AndroidVpnNotificationController.EXTRA_RECEIPT_CLAIM_FINGERPRINT),
        )
        assertEquals(
            request.preferencesGeneration,
            extras.getLong(AndroidVpnNotificationController.EXTRA_RECEIPT_PREFERENCES_GENERATION),
        )
        assertEquals(
            request.hostStateVersion.lineage,
            extras.getString(AndroidVpnNotificationController.EXTRA_RECEIPT_HOST_LINEAGE),
        )
        assertEquals(
            request.hostStateVersion.generation,
            extras.getLong(AndroidVpnNotificationController.EXTRA_RECEIPT_HOST_GENERATION),
        )
        assertEquals(
            request.contentHash,
            extras.getString(AndroidVpnNotificationController.EXTRA_RECEIPT_CONTENT_HASH),
        )
        assertEquals(
            request.stopTarget?.value,
            extras.getString(AndroidVpnNotificationController.EXTRA_RECEIPT_STOP_TARGET),
        )
        assertEquals(1, notification.actions.size)
        assertExactBroadcastIdentity(
            context,
            checkNotNull(request.stopTarget),
            notification.actions.single().actionIntent,
        )
        assertTrue(notification.flags and Notification.FLAG_ONGOING_EVENT != 0)
    }

    @Test
    fun durableNotificationPublishesAndSurvivesControllerRecreation() {
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val context = instrumentation.targetContext
        val manager = context.getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager
        val permissionWasGranted = Build.VERSION.SDK_INT < Build.VERSION_CODES.TIRAMISU ||
            context.checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) ==
            PackageManager.PERMISSION_GRANTED
        if (!permissionWasGranted && Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            instrumentation.uiAutomation.grantRuntimePermission(
                context.packageName,
                Manifest.permission.POST_NOTIFICATIONS,
            )
        }

        val notificationID = 42_041
        val channelID = "netpilot-receipt-framework-roundtrip"
        val content = AndroidPlatformNotificationContent.Active(
            title = "Receipt round-trip",
            body = "NetPilot durable notification evidence",
        )
        val request = AndroidPlatformPublishNotificationRequest(
            operation = AndroidHostCommandOperation.UpdateUiPreferences,
            effectID = "e1:${"4".repeat(32)}",
            claimFingerprint = "sha256:${"5".repeat(64)}",
            preferencesGeneration = 29,
            hostStateVersion = AndroidHostStateVersion("h1:${"6".repeat(32)}", 31),
            content = content,
            contentHash = AndroidPlatformNotificationReceiptPolicy.contentHash(content),
            stopTarget = AndroidVpnNotificationStopTarget.derive(
                "h1:${"6".repeat(32)}",
                AndroidTunnelSessionRef("8".repeat(64), 13),
            ),
            languageTag = "en",
            tunnelPhase = AndroidTunnelSessionPhase.Active,
            profileID = "profile-framework-roundtrip",
            recoveryRequired = false,
            corrupt = false,
        )
        val expectedReceiptHash = AndroidPlatformNotificationReceiptPolicy.receiptHash(
            AndroidPlatformNotificationReceiptPolicy.stamp(request),
        )
        fun controller() = AndroidVpnNotificationController(
            context = context,
            notificationID = notificationID,
            channelID = channelID,
            activityClass = MainActivity::class.java,
            createStopIntent = { target ->
                AndroidVpnNotificationStopIntentCodec.create(context, target)
            },
            languageProvider = { "en" },
            onFailure = { throw it },
        )

        manager.cancel(notificationID)
        try {
            assertTrue(
                "notification permission must be enabled for the framework contract",
                manager.areNotificationsEnabled(),
            )
            val publication = controller().publishDurable(request)
            assertTrue(publication is AndroidPlatformNotificationPublicationResult.Refreshed)
            assertEquals(
                AndroidPlatformNotificationReceiptPolicy.exactWitness(expectedReceiptHash),
                (publication as AndroidPlatformNotificationPublicationResult.Refreshed).externalWitnessID,
            )

            val active = manager.activeNotifications.filter { it.id == notificationID }
            assertEquals(1, active.size)
            assertEquals(
                content.title,
                active.single().notification.extras
                    .getCharSequence(Notification.EXTRA_TITLE).toString(),
            )
            assertEquals(
                content.body,
                active.single().notification.extras
                    .getCharSequence(Notification.EXTRA_TEXT).toString(),
            )

            // A fresh controller has no process-local retained stamp. Exact readback therefore
            // proves that the receipt survives owner reconstruction through framework state.
            assertEquals(
                AndroidPlatformActiveNotificationObservation.Exact(expectedReceiptHash),
                controller().observeDurable(request),
            )
        } finally {
            manager.cancel(notificationID)
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                manager.deleteNotificationChannel(channelID)
            }
            // Revoking a runtime permission kills the target process on current Android releases.
            // This instrumentation executes in that target process, so an in-test revoke would
            // terminate the runner before it can report the already completed assertions. The
            // connected-test installation is disposable and package uninstall restores the
            // original permission state after the run.
        }
    }

    @Test
    fun noActivePublicationClearsRetainedStopTargetBeforeGenericRefresh() {
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val manager = context.getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager
        val notificationID = 42_042
        val channelID = "netpilot-receipt-no-active-clear"
        val controller = AndroidVpnNotificationController(
            context = context,
            notificationID = notificationID,
            channelID = channelID,
            activityClass = MainActivity::class.java,
            createStopIntent = { target ->
                AndroidVpnNotificationStopIntentCodec.create(context, target)
            },
            languageProvider = { "en" },
            onFailure = { throw it },
        )
        controller.adoptDurableStamp(
            AndroidPlatformNotificationReceiptStamp(
                effectID = "e1:${"7".repeat(32)}",
                claimFingerprint = "sha256:${"8".repeat(64)}",
                preferencesGeneration = 30,
                hostStateVersion = AndroidHostStateVersion("h1:${"9".repeat(32)}", 32),
                contentHash = "sha256:${"a".repeat(64)}",
                stopTarget = AndroidVpnNotificationStopTarget.derive(
                    "h1:${"9".repeat(32)}",
                    AndroidTunnelSessionRef("b".repeat(64), 14),
                ),
            ),
        )
        val old = controller.notification("Running", "NetPilot VPN is active")
        assertEquals(1, old.actions.size)
        controller.prepareFrameworkNotification(old)
        val noActive = AndroidPlatformNotificationContent.NoActive
        val request = AndroidPlatformPublishNotificationRequest(
            operation = AndroidHostCommandOperation.UpdateUiPreferences,
            effectID = "e1:${"c".repeat(32)}",
            claimFingerprint = "sha256:${"d".repeat(64)}",
            preferencesGeneration = 31,
            hostStateVersion = AndroidHostStateVersion("h1:${"9".repeat(32)}", 33),
            content = noActive,
            contentHash = AndroidPlatformNotificationReceiptPolicy.contentHash(noActive),
            stopTarget = null,
            languageTag = "en",
            tunnelPhase = AndroidTunnelSessionPhase.Stopped,
            profileID = null,
            recoveryRequired = false,
            corrupt = false,
        )

        manager.cancel(notificationID)
        try {
            assertTrue(
                controller.publishDurable(request) is
                    AndroidPlatformNotificationPublicationResult.NoActive,
            )

            var acknowledged: Notification? = null
            assertTrue(
                controller.acknowledgeFrameworkStart(
                    title = "Starting",
                    text = "Preparing NetPilot VPN",
                    publish = { notification ->
                        acknowledged = notification
                        true
                    },
                    scheduleStabilization = { false },
                    onBootstrapFailure = { throw it },
                ),
            )
            assertTrue(checkNotNull(acknowledged).actions.isNullOrEmpty())

            val refreshed = controller.notification("Stopped", "NetPilot VPN is stopped")

            assertTrue(refreshed.actions.isNullOrEmpty())
        } finally {
            manager.cancel(notificationID)
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                manager.deleteNotificationChannel(channelID)
            }
        }
    }

    @Test
    fun replacementBRetainsExactReceiptWhenStaleAIsConsumedAndBIsOneShot() {
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val context = instrumentation.targetContext
        val manager = context.getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager
        if (
            Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU &&
            context.checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) !=
            PackageManager.PERMISSION_GRANTED
        ) {
            instrumentation.uiAutomation.grantRuntimePermission(
                context.packageName,
                Manifest.permission.POST_NOTIFICATIONS,
            )
        }
        assertTrue(
            "notification permission must be enabled for the A/B framework contract",
            manager.areNotificationsEnabled(),
        )

        val notificationID = 42_043
        val channelID = "netpilot-receipt-action-ab"
        val controller = AndroidVpnNotificationController(
            context = context,
            notificationID = notificationID,
            channelID = channelID,
            activityClass = MainActivity::class.java,
            createStopIntent = { target ->
                AndroidVpnNotificationStopIntentCodec.create(context, target)
            },
            languageProvider = { "en" },
            onFailure = { throw it },
        )
        val requestA = activeRequest(
            identity = '1',
            preferencesGeneration = 41,
            hostGeneration = 51,
            tunnelGeneration = 61,
            title = "Tunnel A",
        )
        val requestB = activeRequest(
            identity = '2',
            preferencesGeneration = 42,
            hostGeneration = 52,
            tunnelGeneration = 62,
            title = "Tunnel B",
        )
        val receiptA = AndroidPlatformNotificationReceiptPolicy.receiptHash(
            AndroidPlatformNotificationReceiptPolicy.stamp(requestA),
        )
        val receiptB = AndroidPlatformNotificationReceiptPolicy.receiptHash(
            AndroidPlatformNotificationReceiptPolicy.stamp(requestB),
        )
        val stopEvents = CopyOnWriteArrayList<AndroidVpnNotificationStopDiagnosticEvent>()
        AndroidVpnNotificationStopDiagnostics.install { event -> stopEvents += event }

        manager.cancel(notificationID)
        try {
            assertTrue(
                controller.publishDurable(requestA) is
                    AndroidPlatformNotificationPublicationResult.Refreshed,
            )
            val actionA = activeAction(manager, notificationID)
            assertExactBroadcastIdentity(context, checkNotNull(requestA.stopTarget), actionA)
            assertEquals(
                AndroidPlatformActiveNotificationObservation.Exact(receiptA),
                controller.observeDurable(requestA),
            )

            assertTrue(
                controller.publishDurable(requestB) is
                    AndroidPlatformNotificationPublicationResult.Refreshed,
            )
            val actionB = activeAction(manager, notificationID)
            assertExactBroadcastIdentity(context, checkNotNull(requestB.stopTarget), actionB)
            assertNotEquals(actionA, actionB)
            assertEquals(
                AndroidPlatformActiveNotificationObservation.Exact(receiptB),
                controller.observeDurable(requestB),
            )
            assertTrue(
                controller.observeDurable(requestA) is
                    AndroidPlatformActiveNotificationObservation.Mismatch,
            )

            // A notification replacement removes A from the shade, but an already-dispatched
            // framework click may still arrive. Consuming A must invalidate only A's one-shot
            // token; B's exact receipt/action pair remains authoritative.
            actionA.send()
            assertSecondSendIsCancelled(actionA)
            assertNull(findStopAction(context, checkNotNull(requestA.stopTarget)))
            assertEquals(
                AndroidPlatformActiveNotificationObservation.Exact(receiptB),
                controller.observeDurable(requestB),
            )

            // Once B itself is consumed, the still-rendered notification cannot be mistaken for
            // an actionable exact receipt. Reconciliation must publish a fresh one-shot token.
            actionB.send()
            assertSecondSendIsCancelled(actionB)
            assertNull(findStopAction(context, checkNotNull(requestB.stopTarget)))
            assertTrue(
                controller.observeDurable(requestB) is
                    AndroidPlatformActiveNotificationObservation.Mismatch,
            )
            assertTrue(
                "both terminal no-active notification Stop outcomes were not observed",
                waitUntil(30_000L) {
                    stopEvents.filterIsInstance<
                        AndroidVpnNotificationStopDiagnosticEvent.Outcome
                    >().count { outcome ->
                        outcome.target == requestA.stopTarget || outcome.target == requestB.stopTarget
                    } >= 2
                },
            )
            val outcomes = stopEvents.filterIsInstance<
                AndroidVpnNotificationStopDiagnosticEvent.Outcome
            >().filter { outcome ->
                outcome.target == requestA.stopTarget || outcome.target == requestB.stopTarget
            }
            assertEquals(2, outcomes.size)
            assertEquals(
                setOf(requestA.stopTarget, requestB.stopTarget),
                outcomes.map { it.target }.toSet(),
            )
            assertTrue(
                outcomes.all { it.result == AndroidVpnNotificationStopResult.NoActiveTunnel },
            )
            assertTrue(outcomes[0].serviceStartID < outcomes[1].serviceStartID)
            assertEquals(
                outcomes[0].serviceOwnerGeneration,
                outcomes[1].serviceOwnerGeneration,
            )
            assertTrue(
                "terminal no-active notification Stop starts did not retire the transient Service",
                waitUntil(30_000L) {
                    AndroidVpnProcessController.activeService == null
                },
            )
            val runtime = AndroidVpnProcessController.runtimeSnapshot()
            assertFalse(runtime.hostRuntimeActive == true)
            assertFalse(runtime.ingressActive == true)
            assertFalse(runtime.controlEndpointActive == true)
            assertTrue(
                manager.activeNotifications.none { it.id == NetpilotVpnService.NOTIFICATION_ID },
            )
        } finally {
            AndroidVpnNotificationStopDiagnostics.install { }
            manager.cancel(notificationID)
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                manager.deleteNotificationChannel(channelID)
            }
        }
    }

    private fun activeRequest(
        identity: Char,
        preferencesGeneration: Long,
        hostGeneration: Long,
        tunnelGeneration: Long,
        title: String,
    ): AndroidPlatformPublishNotificationRequest {
        val lineage = "h1:${identity.toString().repeat(32)}"
        val content = AndroidPlatformNotificationContent.Active(
            title = title,
            body = "$title is active",
        )
        return AndroidPlatformPublishNotificationRequest(
            operation = AndroidHostCommandOperation.UpdateUiPreferences,
            effectID = "e1:${identity.toString().repeat(32)}",
            claimFingerprint = "sha256:${identity.toString().repeat(64)}",
            preferencesGeneration = preferencesGeneration,
            hostStateVersion = AndroidHostStateVersion(lineage, hostGeneration),
            content = content,
            contentHash = AndroidPlatformNotificationReceiptPolicy.contentHash(content),
            stopTarget = AndroidVpnNotificationStopTarget.derive(
                lineage,
                AndroidTunnelSessionRef(
                    identity.toString().repeat(64),
                    tunnelGeneration,
                ),
            ),
            languageTag = "en",
            tunnelPhase = AndroidTunnelSessionPhase.Active,
            profileID = "profile-$identity",
            recoveryRequired = false,
            corrupt = false,
        )
    }

    private fun activeAction(
        manager: NotificationManager,
        notificationID: Int,
    ): PendingIntent = checkNotNull(
        manager.activeNotifications
            .single { it.id == notificationID }
            .notification
            .actions
            .single()
            .actionIntent,
    )

    private fun findStopAction(
        context: Context,
        target: AndroidVpnNotificationStopTarget,
    ): PendingIntent? = PendingIntent.getBroadcast(
        context,
        AndroidVpnNotificationStopIntentContract.PENDING_INTENT_REQUEST_CODE,
        AndroidVpnNotificationStopIntentCodec.create(context, target),
        PendingIntent.FLAG_NO_CREATE or
            PendingIntent.FLAG_ONE_SHOT or
            PendingIntent.FLAG_IMMUTABLE,
    )

    private fun assertSecondSendIsCancelled(action: PendingIntent) {
        var cancelled = false
        try {
            action.send()
        } catch (_: PendingIntent.CanceledException) {
            cancelled = true
        }
        assertTrue("one-shot notification action must reject its second send", cancelled)
    }

    private fun waitUntil(
        timeoutMs: Long,
        predicate: () -> Boolean,
    ): Boolean {
        val deadline = SystemClock.elapsedRealtime() + timeoutMs
        while (SystemClock.elapsedRealtime() < deadline) {
            if (predicate()) return true
            SystemClock.sleep(50L)
        }
        return predicate()
    }

    private fun assertExactBroadcastIdentity(
        context: Context,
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
