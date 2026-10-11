package app.netpilot.android

import android.app.Notification
import android.content.Context
import android.content.Intent
import android.net.VpnService
import android.os.Build
import android.os.Handler

internal fun startAndroidVpnForeground(
    specialUseType: Int,
    createController: () -> AndroidForegroundServiceController,
    onFailure: (Throwable) -> Unit,
): Boolean {
    val controller = runCatching(createController)
        .onFailure(onFailure)
        .getOrNull() ?: return false
    return controller.start(specialUseType, onFailure)
}

internal fun runAndroidVpnFrameworkCleanup(
    cleanup: () -> Unit,
    onFailure: (Throwable) -> Unit,
): Boolean = runCatching(cleanup).onFailure(onFailure).isSuccess

/** Android notification and foreground-service boundary for the VPN framework shell. */
internal class AndroidVpnServiceFrameworkHost(
    private val service: VpnService,
    notificationID: Int,
    channelID: String,
    activityClass: Class<*>,
    private val createNotificationStopIntent:
        (Context, AndroidVpnNotificationStopTarget) -> Intent,
    private val languageProvider: () -> String?,
    private val logWarning: (String, Throwable) -> Unit,
    private val sdkInt: Int = Build.VERSION.SDK_INT,
    private val androidN: Int = Build.VERSION_CODES.N,
    private val androidUpsideDownCake: Int = Build.VERSION_CODES.UPSIDE_DOWN_CAKE,
    private val stopForegroundRemoveFlag: Int = VpnService.STOP_FOREGROUND_REMOVE,
    currentStopTarget: () -> AndroidVpnNotificationStopTarget? = { null },
) {
    private val mainHandler = Handler(service.mainLooper)
    private val notificationReplayOwner = AndroidVpnFrameworkNotificationReplayOwner(
        schedule = { callback -> mainHandler.post(callback) },
        cancel = { callback -> mainHandler.removeCallbacks(callback) },
    )
    private val notifications = AndroidVpnNotificationController(
        context = service,
        notificationID = notificationID,
        channelID = channelID,
        activityClass = activityClass,
        createStopIntent = { target -> createNotificationStopIntent(service, target) },
        languageProvider = languageProvider,
        onFailure = { error -> logWarning("notification update failed: ${error.message}", error) },
        currentStopTarget = currentStopTarget,
    )
    private val notificationID = notificationID

    fun text(key: NativeNotificationText): String = notifications.text(key)

    fun startingNotification(): Notification = notifications.notification(
        notifications.text(NativeNotificationText.STARTING_TITLE),
        notifications.text(NativeNotificationText.STARTING_BODY),
    )

    /** Durable Host path: copy and action language come from the explicit Authority value. */
    fun startingNotification(languageTag: String): Notification = notifications.notification(
        nativeNotificationText(languageTag, NativeNotificationText.STARTING_TITLE),
        nativeNotificationText(languageTag, NativeNotificationText.STARTING_BODY),
        languageTag,
    )

    fun notifyState(title: String, text: String) {
        notifications.notifyState(title, text)
    }

    fun notifyState(title: String, text: String, languageTag: String) {
        notifications.notifyState(title, text, languageTag)
    }

    fun updateLiveSpeed(expectedTarget: AndroidVpnNotificationStopTarget, subtext: String?): Boolean =
        notifications.updateLiveSpeed(expectedTarget, subtext)

    fun rearmFailedNotificationStop(
        expectedTarget: AndroidVpnNotificationStopTarget,
        currentTarget: () -> AndroidVpnNotificationStopTarget?,
    ): AndroidVpnNotificationStopRearmResult =
        notifications.rearmFailedStop(expectedTarget, currentTarget)

    fun refresh(status: String): Boolean {
        val copy = notifications.copyForStatus(status) ?: return false
        notifyState(copy.title, copy.body)
        return true
    }

    /** Refreshes from the durable Host preference supplied by the outbox request. */
    fun refresh(status: String, languageTag: String): Boolean {
        val copy = notifications.copyForStatus(status, languageTag) ?: return false
        notifications.notifyStateOrThrow(copy.title, copy.body, languageTag)
        return true
    }

    /** Exact durable publication path; unlike legacy notifyState it never swallows notify errors. */
    fun publishDurableNotification(
        request: AndroidPlatformPublishNotificationRequest,
    ): AndroidPlatformNotificationPublicationResult = notifications.publishDurable(request)

    fun observeDurableNotification(
        request: AndroidPlatformPublishNotificationRequest,
    ): AndroidPlatformActiveNotificationObservation = notifications.observeDurable(request)

    fun adoptDurableNotificationStamp(stamp: AndroidPlatformNotificationReceiptStamp?) {
        notifications.adoptDurableStamp(stamp)
    }

    fun foregroundController(notification: Notification? = null): AndroidForegroundServiceController =
        AndroidForegroundServiceController(
            sdkInt = sdkInt,
            androidN = androidN,
            androidUpsideDownCake = androidUpsideDownCake,
            stopForegroundRemoveFlag = stopForegroundRemoveFlag,
            startBasic = {
                service.startForeground(
                    notificationID,
                    notification ?: error("missing foreground notification"),
                )
            },
            startTyped = { foregroundServiceType ->
                val foregroundNotification = notification ?: error("missing foreground notification")
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                    service.startForeground(
                        notificationID,
                        foregroundNotification,
                        foregroundServiceType,
                    )
                } else {
                    service.startForeground(notificationID, foregroundNotification)
                }
            },
            stopLegacy = { removeNotification ->
                @Suppress("DEPRECATION")
                service.stopForeground(removeNotification)
            },
            stopWithFlag = service::stopForeground,
        )

    fun startForeground(specialUseType: Int, onFailure: (Throwable) -> Unit): Boolean =
        notifications.serialized {
            val notification = startingNotification()
            notifications.prepareFrameworkNotification(notification)
            startAndroidVpnForeground(
                specialUseType = specialUseType,
                createController = { foregroundController(notification) },
                onFailure = onFailure,
            )
        }

    fun startForeground(
        specialUseType: Int,
        languageTag: String,
        onFailure: (Throwable) -> Unit,
    ): Boolean = notifications.serialized {
        val notification = startingNotification(languageTag)
        notifications.prepareFrameworkNotification(notification)
        startAndroidVpnForeground(
            specialUseType = specialUseType,
            createController = { foregroundController(notification) },
            onFailure = onFailure,
        )
    }

    /** Fulfils Android's per-start FGS obligation without claiming durable VPN authority. */
    fun acknowledgeForegroundServiceStart(
        specialUseType: Int,
        languageTag: String,
        onFailure: (Throwable) -> Unit,
    ): Boolean {
        return notifications.acknowledgeFrameworkStart(
            nativeNotificationText(languageTag, NativeNotificationText.STARTING_TITLE),
            nativeNotificationText(languageTag, NativeNotificationText.STARTING_BODY),
            publish = { notification ->
                startAndroidVpnForeground(
                    specialUseType = specialUseType,
                    createController = { foregroundController(notification) },
                    onFailure = onFailure,
                )
            },
            scheduleStabilization = { replay -> notificationReplayOwner.schedule(replay) != null },
            onBootstrapFailure = onFailure,
        )
    }

    /** Permanently revokes this exact Service instance's deferred notification publication. */
    fun retireNotificationReplay(): Boolean = notificationReplayOwner.retire()

    fun stopForeground(): Boolean = runAndroidVpnFrameworkCleanup(
        cleanup = { foregroundController().stop() },
        onFailure = { error -> logWarning("stop foreground failed: ${error.message}", error) },
    )
}
