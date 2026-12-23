package app.netpilot.android

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.graphics.drawable.Icon
import android.os.Build
import android.os.Bundle
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicReference
import java.util.concurrent.locks.ReentrantLock
import kotlin.concurrent.withLock

internal enum class AndroidVpnFrameworkNotificationReplayLifecycle {
    Active,
    Retired,
}

internal data class AndroidVpnFrameworkNotificationReplayLease(
    val generation: Long,
) {
    init {
        require(generation > 0) { "framework notification replay generation must be positive" }
    }
}

internal data class AndroidVpnFrameworkNotificationReplaySnapshot(
    val lifecycle: AndroidVpnFrameworkNotificationReplayLifecycle,
    val generation: Long,
    val pendingLease: AndroidVpnFrameworkNotificationReplayLease?,
)

/**
 * Exact lifecycle owner for the single deferred framework-notification replay.
 *
 * Scheduling, callback claim, and retirement are linearized by one lock. Retirement removes the
 * exact queued [Runnable] and permanently invalidates its lease; even a scheduler which invokes a
 * cancelled callback cannot cross the retired generation. Repeated scheduling coalesces onto the
 * one physical callback while replacing its replay body with the newest request.
 */
internal class AndroidVpnFrameworkNotificationReplayOwner(
    private val schedule: (Runnable) -> Boolean,
    private val cancel: (Runnable) -> Unit,
) {
    private val lock = Any()
    private var state: State = State.Active(generation = 0, pending = null)

    fun schedule(replay: () -> Unit): AndroidVpnFrameworkNotificationReplayLease? =
        synchronized(lock) {
            val active = state as? State.Active ?: return@synchronized null
            active.pending?.let { pending ->
                pending.replay = replay
                return@synchronized pending.lease
            }
            check(active.generation < Long.MAX_VALUE) {
                "framework notification replay generation exhausted"
            }
            val lease = AndroidVpnFrameworkNotificationReplayLease(active.generation + 1)
            val callback = Runnable { runPending(lease) }
            val pending = PendingReplay(lease, callback, replay)
            state = active.copy(generation = lease.generation, pending = pending)
            val accepted = try {
                schedule(callback)
            } catch (failure: Throwable) {
                clearPendingLocked(lease)
                throw failure
            }
            if (!accepted) {
                clearPendingLocked(lease)
                return@synchronized null
            }
            lease
        }

    /** Returns true only for the first Active -> Retired transition. */
    fun retire(): Boolean {
        val pending = synchronized(lock) {
            val active = state as? State.Active ?: return false
            check(active.generation < Long.MAX_VALUE) {
                "framework notification replay generation exhausted"
            }
            state = State.Retired(active.generation + 1)
            active.pending
        }
        pending?.let { cancel(it.callback) }
        return true
    }

    fun snapshot(): AndroidVpnFrameworkNotificationReplaySnapshot = synchronized(lock) {
        when (val current = state) {
            is State.Active -> AndroidVpnFrameworkNotificationReplaySnapshot(
                lifecycle = AndroidVpnFrameworkNotificationReplayLifecycle.Active,
                generation = current.generation,
                pendingLease = current.pending?.lease,
            )
            is State.Retired -> AndroidVpnFrameworkNotificationReplaySnapshot(
                lifecycle = AndroidVpnFrameworkNotificationReplayLifecycle.Retired,
                generation = current.generation,
                pendingLease = null,
            )
        }
    }

    private fun runPending(lease: AndroidVpnFrameworkNotificationReplayLease) {
        synchronized(lock) {
            val active = state as? State.Active ?: return
            val pending = active.pending?.takeIf { it.lease == lease } ?: return
            state = active.copy(pending = null)
            // Holding the lifecycle lock makes retire() a completion barrier for a callback which
            // has already been dequeued: once retirement returns, no old replay is still running.
            pending.replay()
        }
    }

    private fun clearPendingLocked(lease: AndroidVpnFrameworkNotificationReplayLease) {
        val active = state as? State.Active ?: return
        if (active.pending?.lease == lease) {
            state = active.copy(pending = null)
        }
    }

    private sealed interface State {
        data class Active(
            val generation: Long,
            val pending: PendingReplay?,
        ) : State

        data class Retired(val generation: Long) : State
    }

    private data class PendingReplay(
        val lease: AndroidVpnFrameworkNotificationReplayLease,
        val callback: Runnable,
        var replay: () -> Unit,
    )
}

/**
 * Framework-publication arbiter. Writers install their candidate before touching Android; a
 * concurrent foreground acknowledgement replays the newest candidate within a fixed synchronous
 * bound and defers at most one final stabilization. Candidate order is monotonic until an exact
 * no-active readback deliberately forgets the old framework value behind an acknowledgement fence.
 * A later writer always performs its own framework publication after installation, so a bootstrap
 * notification cannot remain over a newer durable notification.
 */
internal class AndroidVpnFrameworkNotificationArbiter<Value : Any> {
    private val latest = AtomicReference<Value?>(null)
    private val acknowledgementLock = ReentrantLock(true)
    private val acknowledgementsIdle = acknowledgementLock.newCondition()
    private var activeAcknowledgements = 0

    fun prepareForPublication(value: Value) {
        latest.set(value)
    }

    /** Waits for an older acknowledgement/replay, then atomically forgets its publication. */
    fun forgetLatest(): Value? = withAcknowledgementsFenced {
        latest.getAndSet(null)
    }

    /** Keeps later acknowledgements behind the same fence until post-forget readback completes. */
    fun <Result> forgetLatestAndRun(block: () -> Result): Result = withAcknowledgementsFenced {
        latest.set(null)
        block()
    }

    /** Fences readback and forgets only when that exact observation proves it is safe. */
    fun <Result> runAndForgetLatestWhen(
        block: () -> Result,
        shouldForget: (Result) -> Boolean,
    ): Result = withAcknowledgementsFenced {
        block().also { result ->
            if (shouldForget(result)) latest.set(null)
        }
    }

    private fun <Result> withAcknowledgementsFenced(block: () -> Result): Result =
        acknowledgementLock.withLock {
            while (activeAcknowledgements > 0) {
                acknowledgementsIdle.awaitUninterruptibly()
            }
            block()
        }

    fun acknowledge(
        createBootstrap: () -> Value,
        publish: (Value) -> Boolean,
        scheduleStabilization: (() -> Unit) -> Boolean,
        onBootstrapFailure: (Throwable) -> Unit = {},
    ): Boolean = withAcknowledgement {
        var candidate = latest.get()
        if (candidate == null) {
            val bootstrap = try {
                createBootstrap()
            } catch (failure: Throwable) {
                // Nothing has been published by this acknowledgement yet. Keep
                // later publish/replay failures outside this pre-publication boundary.
                onBootstrapFailure(failure)
                return@withAcknowledgement false
            }
            if (latest.compareAndSet(null, bootstrap)) {
                candidate = bootstrap
            } else {
                candidate = checkNotNull(latest.get()) {
                    "framework notification publication regressed to empty"
                }
            }
        }
        repeat(MAX_SYNCHRONOUS_ACKNOWLEDGEMENT_ATTEMPTS) {
            if (!publish(checkNotNull(candidate))) return false
            val current = checkNotNull(latest.get()) {
                "framework notification publication regressed to empty"
            }
            if (current === candidate) return true
            candidate = current
        }
        // The first successful publication already fulfils Android's foreground-Service deadline.
        // A writer that installed a newer value also publishes it itself, so one deferred replay is
        // sufficient to stabilize the framework value without holding onStartCommand's ingress lock.
        scheduleStabilization replay@{
            withAcknowledgement {
                val newest = latest.get() ?: return@withAcknowledgement
                publish(newest)
            }
        }
        return true
    }

    private inline fun <Result> withAcknowledgement(block: () -> Result): Result {
        acknowledgementLock.withLock { activeAcknowledgements += 1 }
        return try {
            block()
        } finally {
            acknowledgementLock.withLock {
                activeAcknowledgements -= 1
                check(activeAcknowledgements >= 0) {
                    "framework notification acknowledgement count underflowed"
                }
                if (activeAcknowledgements == 0) acknowledgementsIdle.signalAll()
            }
        }
    }

    private companion object {
        const val MAX_SYNCHRONOUS_ACKNOWLEDGEMENT_ATTEMPTS = 2
    }
}

internal enum class NativeNotificationText {
    STARTING_TITLE,
    STARTING_BODY,
    RUNNING_TITLE,
    RUNNING_BODY,
    ROUTING_UPDATED_BODY,
    STOP_ACTION,
}

internal data class NativeNotificationCopy(val title: String, val body: String)

/** Fields owned by an ordinary VPN status refresh, including both immutable action tokens. */
internal data class AndroidVpnNotificationPresentation<Token : Any>(
    val title: String,
    val text: String,
    val channel: String?,
    val open: Token,
    val stopLabel: String?,
    val stop: Token?,
    val stopTarget: String?,
    val stamp: AndroidPlatformNotificationReceiptStamp?,
    val subtext: String? = null,
)

internal fun <Token : Any> publishChangedVpnNotification(
    desired: AndroidVpnNotificationPresentation<Token>?,
    readActive: () -> AndroidVpnNotificationPresentation<Token>?,
    publish: () -> Unit,
) {
    if (desired == null || desired != runCatching(readActive).getOrNull()) publish()
}

internal fun nativeNotificationText(language: String?, key: NativeNotificationText): String {
    val zh = language?.trim()?.lowercase() != "en"
    return when (key) {
        NativeNotificationText.STARTING_TITLE -> if (zh) "启动中" else "Starting"
        NativeNotificationText.STARTING_BODY -> if (zh) "正在准备 NetPilot VPN" else "Preparing NetPilot VPN"
        NativeNotificationText.RUNNING_TITLE -> if (zh) "运行中" else "Running"
        NativeNotificationText.RUNNING_BODY -> if (zh) "NetPilot VPN 已运行" else "NetPilot VPN is active"
        NativeNotificationText.ROUTING_UPDATED_BODY -> if (zh) "NetPilot 已更新路由" else "NetPilot updated routing"
        NativeNotificationText.STOP_ACTION -> if (zh) "断开连接" else "Disconnect"
    }
}

internal fun nativeNotificationCopyForStatus(language: String?, status: String): NativeNotificationCopy? {
    return when (status) {
        "starting" -> NativeNotificationCopy(
            nativeNotificationText(language, NativeNotificationText.STARTING_TITLE),
            nativeNotificationText(language, NativeNotificationText.STARTING_BODY),
        )
        "running" -> NativeNotificationCopy(
            nativeNotificationText(language, NativeNotificationText.RUNNING_TITLE),
            nativeNotificationText(language, NativeNotificationText.RUNNING_BODY),
        )
        else -> null
    }
}

internal class AndroidVpnNotificationSettings(
    sdkInt: Int,
    createChannel: (showBadge: Boolean) -> Unit,
) {
    private val channel: Unit by lazy { if (sdkInt >= Build.VERSION_CODES.O) createChannel(false) }
    fun ensureChannel() = channel
    val category = Notification.CATEGORY_SERVICE
    val onlyAlertOnce = true
    val foregroundBehavior = if (sdkInt >= Build.VERSION_CODES.S) Notification.FOREGROUND_SERVICE_IMMEDIATE else null
}

internal class AndroidVpnNotificationController(
    private val context: Context,
    private val notificationID: Int,
    private val channelID: String,
    private val activityClass: Class<*>,
    private val createStopIntent: (AndroidVpnNotificationStopTarget) -> Intent,
    private val languageProvider: () -> String?,
    private val onFailure: (Throwable) -> Unit,
    private val currentStopTarget: () -> AndroidVpnNotificationStopTarget? = { null },
) {
    private val publicationLock = Any()
    private val retainedDurableStamp = AtomicReference<AndroidPlatformNotificationReceiptStamp?>(null)
    private val durableStampAdopted = AtomicBoolean(false)
    private val frameworkNotifications = AndroidVpnFrameworkNotificationArbiter<Notification>()
    private var liveSpeedSubtext: Pair<AndroidVpnNotificationStopTarget, String>? = null
    private val settings = AndroidVpnNotificationSettings(Build.VERSION.SDK_INT) { showBadge ->
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            notificationManager().createNotificationChannel(
                NotificationChannel(channelID, "NetPilot VPN", NotificationManager.IMPORTANCE_LOW).apply {
                    setShowBadge(showBadge)
                },
            )
        }
    }

    fun text(key: NativeNotificationText): String {
        return nativeNotificationText(languageProvider(), key)
    }

    fun copyForStatus(status: String): NativeNotificationCopy? =
        copyForStatus(status, languageProvider())

    fun copyForStatus(status: String, language: String?): NativeNotificationCopy? =
        nativeNotificationCopyForStatus(language, status)

    fun notifyState(title: String, text: String) {
        runCatching { notifyStateOrThrow(title, text, languageProvider()) }.onFailure(onFailure)
    }

    fun notifyState(title: String, text: String, language: String?) {
        runCatching { notifyStateOrThrow(title, text, language) }.onFailure(onFailure)
    }

    /** Authority-aware refresh: notify failure is propagated to its explicit result boundary. */
    fun notifyStateOrThrow(title: String, text: String, language: String?) {
        synchronized(publicationLock) {
            val notification = notificationLocked(title, text, language)
            frameworkNotifications.prepareForPublication(notification)
            val manager = notificationManager()
            publishChangedVpnNotification(notification.presentation(), readActive = {
                manager.activeNotifications.singleOrNull { it.id == notificationID && it.tag == null }
                    ?.notification?.presentation()
            }) { manager.notify(notificationID, notification) }
        }
    }

    /** Reuses the exact active notification's actions and receipt. Only the optional rate is cosmetic. */
    fun updateLiveSpeed(expectedTarget: AndroidVpnNotificationStopTarget, subtext: String?): Boolean =
        synchronized(publicationLock) {
            if (subtext == null) liveSpeedSubtext = null
            val manager = notificationManager()
            val active = manager.activeNotifications.singleOrNull { it.id == notificationID && it.tag == null }
                ?.notification ?: return@synchronized false
            val current = active.presentation() ?: return@synchronized false
            val target = current.stamp?.stopTarget ?: standaloneStopTarget(active.extras)
            if (target != expectedTarget || !isRunningTitle(current.title) ||
                !stopActionMatchesTarget(context, current.stop, target)
            ) return@synchronized false
            if (current.subtext != subtext) {
                // Older builders merge the recovered extras over addExtras() at build time.
                // Discard only our previous rate marker so it cannot outlive its text.
                val copy = active.clone().apply { extras.remove(EXTRA_SPEED_LINE) }
                val updated = Notification.Builder.recoverBuilder(context, copy)
                    .withLiveSpeed(current.text, subtext)
                    .setOnlyAlertOnce(true)
                    .build()
                frameworkNotifications.prepareForPublication(updated)
                manager.notify(notificationID, updated)
            }
            liveSpeedSubtext = subtext?.let { expectedTarget to it }
            true
        }

    private fun Notification.Builder.withLiveSpeed(body: String, speed: String?): Notification.Builder =
        setSubText(null)
            .setContentText(AndroidVpnSpeedLine.display(body, speed))
            .addExtras(Bundle().apply { putString(EXTRA_SPEED_LINE, speed) })

    private fun isRunningTitle(title: String): Boolean =
        title == nativeNotificationText("zh", NativeNotificationText.RUNNING_TITLE) ||
            title == nativeNotificationText("en", NativeNotificationText.RUNNING_TITLE)

    private fun Notification.presentation(): AndroidVpnNotificationPresentation<PendingIntent>? {
        if (flags and Notification.FLAG_ONGOING_EVENT == 0 || (actions?.size ?: 0) > 1) return null
        val action = actions?.singleOrNull()
        val stamp = receiptStamp(extras)
        if (extras.containsKey(EXTRA_RECEIPT_EFFECT_ID) && stamp == null) return null
        return AndroidVpnNotificationPresentation(
            title = extras.getCharSequence(Notification.EXTRA_TITLE)?.toString() ?: return null,
            text = statusBody(extras) ?: return null,
            channel = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) channelId else null,
            open = contentIntent ?: return null,
            stopLabel = action?.title?.toString(),
            stop = action?.actionIntent,
            stopTarget = extras.getString(EXTRA_ACTION_STOP_TARGET),
            stamp = stamp,
            subtext = extras.getString(EXTRA_SPEED_LINE),
        )
    }

    fun notification(
        title: String,
        text: String,
        language: String? = languageProvider(),
    ): Notification = synchronized(publicationLock) {
        notificationLocked(title, text, language)
    }

    /**
     * Minimal framework-only notification for the startForegroundService acknowledgement.
     *
     * This deliberately bypasses the durable publication lock, active-notification observation,
     * receipt preservation, preferences, and PendingIntent creation. A stamped durable
     * notification with the same ID replaces it after Authority admission.
     */
    fun bootstrapNotification(title: String, text: String): Notification {
        val builder = serviceNotificationBuilder(title, text)
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.O) {
            @Suppress("DEPRECATION")
            builder.setPriority(Notification.PRIORITY_LOW)
        }
        return builder.build()
    }

    private fun serviceNotificationBuilder(title: String, text: String): Notification.Builder {
        settings.ensureChannel()
        val builder = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            Notification.Builder(context, channelID)
        } else {
            @Suppress("DEPRECATION")
            Notification.Builder(context)
        }
        builder
            .setContentTitle(title)
            .setContentText(text)
            .setSmallIcon(R.drawable.ic_quick_settings_netpilot)
            .setOngoing(true)
            .setCategory(settings.category)
            .setOnlyAlertOnce(settings.onlyAlertOnce)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
            settings.foregroundBehavior?.let(builder::setForegroundServiceBehavior)
        }
        return builder
    }

    /** Uses a bounded foreground acknowledgement and defers one replay when writers keep churning. */
    fun acknowledgeFrameworkStart(
        title: String,
        text: String,
        publish: (Notification) -> Boolean,
        scheduleStabilization: (() -> Unit) -> Boolean,
        onBootstrapFailure: (Throwable) -> Unit,
    ): Boolean = frameworkNotifications.acknowledge(
        createBootstrap = { bootstrapNotification(title, text) },
        publish = publish,
        scheduleStabilization = scheduleStabilization,
        onBootstrapFailure = onBootstrapFailure,
    )

    fun prepareFrameworkNotification(notification: Notification) {
        frameworkNotifications.prepareForPublication(notification)
    }

    fun <Result> serialized(block: () -> Result): Result = synchronized(publicationLock, block)

    /** Repairs only the consumed Stop action whose exact foreground owner is still current. */
    fun rearmFailedStop(
        expectedTarget: AndroidVpnNotificationStopTarget,
        currentTarget: () -> AndroidVpnNotificationStopTarget?,
    ): AndroidVpnNotificationStopRearmResult = synchronized(publicationLock) {
        var originalContent: AndroidPlatformNotificationContent.Active? = null
        var originalStamp: AndroidPlatformNotificationReceiptStamp? = null
        rearmFailedAndroidVpnNotificationStop(
            expectedTarget = expectedTarget,
            currentTarget = currentTarget,
            notificationTarget = {
                val active = notificationManager().activeNotifications
                    .filter { it.id == notificationID }.singleOrNull()?.notification
                val stamp = receiptStamp(active?.extras)
                val title = active?.extras?.getCharSequence(Notification.EXTRA_TITLE)?.toString()
                val body = statusBody(active?.extras)
                val content = if (title != null && body != null) {
                    AndroidPlatformNotificationContent.Active(title, body)
                } else {
                    null
                }
                val actionTarget = stamp?.stopTarget ?: standaloneStopTarget(active?.extras)
                if (
                    actionTarget != expectedTarget ||
                    content == null ||
                    active?.actions?.size != 1 ||
                    (stamp != null && AndroidPlatformNotificationReceiptPolicy.contentHash(content) != stamp.contentHash)
                ) {
                    null
                } else {
                    originalContent = content
                    originalStamp = stamp
                    actionTarget
                }
            },
            publishSameTarget = {
                val content = checkNotNull(originalContent)
                val stamp = originalStamp
                // Preserve the rendered receipt, if any, and exact target. Creating the same immutable
                // ONE_SHOT identity replaces the action consumed by the failed handoff.
                val notification = notification(
                    title = content.title,
                    text = content.body,
                    language = languageProvider(),
                    explicitStamp = stamp,
                    preserveExistingStamp = false,
                    explicitStopTarget = expectedTarget,
                )
                frameworkNotifications.prepareForPublication(notification)
                notificationManager().notify(notificationID, notification)
                if (stamp != null) {
                    check(
                        observeActiveNotification(
                            context,
                            notificationID,
                            AndroidPlatformNotificationReceiptPolicy.receiptHash(stamp),
                        ) is AndroidPlatformActiveNotificationObservation.Exact,
                    ) { "notification Stop rearm was not observed at its original receipt" }
                } else {
                    val observed = notificationManager().activeNotifications
                        .filter { it.id == notificationID }.singleOrNull()?.notification
                    check(observed != null && receiptStamp(observed.extras) == null &&
                        standaloneStopTarget(observed.extras) == expectedTarget &&
                        observed.extras?.getCharSequence(Notification.EXTRA_TITLE)?.toString() == content.title &&
                        statusBody(observed.extras) == content.body &&
                        stopActionMatchesTarget(context, observed.actions?.singleOrNull()?.actionIntent, expectedTarget)
                    ) { "notification Stop rearm was not observed at its original active target" }
                }
            },
        )
    }

    /** Publishes once and verifies exact stamp plus rendered content through activeNotifications. */
    fun publishDurable(
        request: AndroidPlatformPublishNotificationRequest,
    ): AndroidPlatformNotificationPublicationResult = synchronized(publicationLock) {
        val publisher = AndroidPlatformNotificationFrameworkPublisher(
            notificationsEnabled = {
                notificationManager().areNotificationsEnabled()
            },
            buildNotification = { exactRequest ->
                durableNotificationLocked(exactRequest)
            },
            notify = { notification ->
                frameworkNotifications.prepareForPublication(notification)
                notificationManager().notify(notificationID, notification)
            },
            observe = { expectedReceiptHash ->
                observeActiveNotification(context, notificationID, expectedReceiptHash)
            },
            observeNoActive = { expectedReceiptHash ->
                frameworkNotifications.forgetLatestAndRun {
                    observeActiveNotification(context, notificationID, expectedReceiptHash)
                }
            },
            observeDisabled = { expectedReceiptHash ->
                frameworkNotifications.runAndForgetLatestWhen(
                    block = {
                        observeActiveNotification(context, notificationID, expectedReceiptHash)
                    },
                    shouldForget = { observation ->
                        observation == AndroidPlatformActiveNotificationObservation.Absent
                    },
                )
            },
        )
        val result = publisher.publish(request)
        when (result) {
            is AndroidPlatformNotificationPublicationResult.Refreshed -> {
                retainedDurableStamp.set(AndroidPlatformNotificationReceiptPolicy.stamp(request))
                durableStampAdopted.set(true)
            }
            is AndroidPlatformNotificationPublicationResult.NoActive -> {
                retainedDurableStamp.set(null)
                durableStampAdopted.set(true)
            }
            is AndroidPlatformNotificationPublicationResult.OutcomeUncertain,
            is AndroidPlatformNotificationPublicationResult.RejectedBeforeDispatch,
            -> Unit
        }
        result
    }

    /** Exact stamped builder shared with framework publication and Android contract tests. */
    internal fun durableNotification(
        request: AndroidPlatformPublishNotificationRequest,
    ): Notification = synchronized(publicationLock) { durableNotificationLocked(request) }

    fun adoptDurableStamp(stamp: AndroidPlatformNotificationReceiptStamp?) {
        synchronized(publicationLock) {
            retainedDurableStamp.set(stamp)
            durableStampAdopted.set(true)
        }
    }

    /** No-dispatch observation used while this exact Service owner is still fenced. */
    fun observeDurable(
        request: AndroidPlatformPublishNotificationRequest,
    ): AndroidPlatformActiveNotificationObservation {
        val expected = AndroidPlatformNotificationReceiptPolicy.receiptHash(
            AndroidPlatformNotificationReceiptPolicy.stamp(request),
        )
        return observeActiveNotification(context, notificationID, expected)
    }

    private fun notificationLocked(
        title: String,
        text: String,
        language: String? = languageProvider(),
    ): Notification = notification(
        title = title,
        text = text,
        language = language,
        explicitStamp = null,
        preserveExistingStamp = true,
    )

    private fun durableNotificationLocked(
        request: AndroidPlatformPublishNotificationRequest,
    ): Notification {
        val active = request.content as? AndroidPlatformNotificationContent.Active
            ?: error("durable notification request has no active content")
        return notification(
            title = active.title,
            text = active.body,
            language = request.languageTag,
            explicitStamp = AndroidPlatformNotificationReceiptPolicy.stamp(request),
            preserveExistingStamp = false,
        )
    }

    private fun notification(
        title: String,
        text: String,
        language: String?,
        explicitStamp: AndroidPlatformNotificationReceiptStamp?,
        preserveExistingStamp: Boolean,
        explicitStopTarget: AndroidVpnNotificationStopTarget? = null,
    ): Notification {
        val openFlags = PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
        val openIntent = PendingIntent.getActivity(
            context,
            0,
            Intent(context, activityClass).setFlags(Intent.FLAG_ACTIVITY_REORDER_TO_FRONT),
            openFlags,
        )
        val stamp = explicitStamp ?: if (preserveExistingStamp) {
            preservedStampFor(title, text)
        } else {
            null
        }
        val builder = serviceNotificationBuilder(title, text).setContentIntent(openIntent)
        // A normal Start has no UpdateUiPreferences publication claim. Its
        // current logical tunnel still needs Stop; this locator is revalidated
        // by the receiver and is deliberately separate from durable receipts.
        val actionTarget = stamp?.stopTarget ?: explicitStopTarget ?: currentStopTarget()
        actionTarget?.let { stopTarget ->
            val stopCommand = createStopIntent(stopTarget)
            val stopFlags = PendingIntent.FLAG_ONE_SHOT or PendingIntent.FLAG_IMMUTABLE
            val stopIntent = PendingIntent.getBroadcast(
                context,
                AndroidVpnNotificationStopIntentContract.PENDING_INTENT_REQUEST_CODE,
                stopCommand,
                stopFlags,
            )
            builder.addAction(
                Notification.Action.Builder(
                    Icon.createWithResource(
                        context,
                        android.R.drawable.ic_menu_close_clear_cancel,
                    ),
                    nativeNotificationText(language, NativeNotificationText.STOP_ACTION),
                    stopIntent,
                ).build(),
            )
        }
        actionTarget?.let { target ->
            builder.addExtras(Bundle().apply { putString(EXTRA_ACTION_STOP_TARGET, target.value) })
        }
        stamp?.let { builder.addExtras(receiptExtras(it)) }
        if (actionTarget != null && isRunningTitle(title) &&
            runCatching { AndroidVpnNotificationSpeedPreference.enabled(context) }.getOrDefault(false)
        ) {
            val rate = liveSpeedSubtext?.takeIf { it.first == actionTarget }?.second
            builder.withLiveSpeed(text, rate ?: AndroidVpnNotificationSpeed.Idle.subtext())
        }
        return builder.build()
    }

    /**
     * Any later starting/running/routing refresh upgrades the latest valid stamp to its new
     * content hash instead of erasing the receipt during the worker's publish-to-CAS window.
     */
    private fun preservedStampFor(
        title: String,
        text: String,
    ): AndroidPlatformNotificationReceiptStamp? {
        val active = activeNotificationSnapshots(context)
            .filter { it.notificationID == notificationID }
        if (active.size > 1) error("active notification ID is ambiguous")
        val candidate = active.singleOrNull()
        val activeStamp = candidate?.stamp?.takeIf {
            AndroidPlatformNotificationReceiptPolicy.selfConsistentReceiptHash(candidate) != null
        }
        val retained = retainedDurableStamp.get()
        val newest = if (durableStampAdopted.get()) {
            newerStamp(
                retained,
                activeStamp?.takeIf { retained != null && it.stopTarget == retained.stopTarget },
            )
        } else {
            newerStamp(retained, activeStamp)
        }
        if (newest != null) retainedDurableStamp.set(newest)
        return newest?.copy(
            contentHash = AndroidPlatformNotificationReceiptPolicy.contentHash(
                AndroidPlatformNotificationContent.Active(title, text),
            ),
        )
    }

    /** Never let a replaced/older Service downgrade a newer receipt already visible to Android. */
    private fun newerStamp(
        retained: AndroidPlatformNotificationReceiptStamp?,
        active: AndroidPlatformNotificationReceiptStamp?,
    ): AndroidPlatformNotificationReceiptStamp? = when {
        retained == null -> active
        active == null -> retained
        retained.stopTarget != active.stopTarget -> retained
        retained.hostStateVersion.lineage != active.hostStateVersion.lineage -> active
        active.preferencesGeneration != retained.preferencesGeneration ->
            if (active.preferencesGeneration > retained.preferencesGeneration) active else retained
        active.hostStateVersion.generation != retained.hostStateVersion.generation ->
            if (active.hostStateVersion.generation > retained.hostStateVersion.generation) active else retained
        active.effectID != retained.effectID -> active
        else -> retained
    }

    private fun notificationManager(): NotificationManager =
        context.getSystemService(Context.NOTIFICATION_SERVICE) as? NotificationManager
            ?: error("NotificationManager is unavailable")

    private fun receiptExtras(stamp: AndroidPlatformNotificationReceiptStamp): Bundle = Bundle().apply {
        putString(EXTRA_RECEIPT_EFFECT_ID, stamp.effectID)
        putString(EXTRA_RECEIPT_CLAIM_FINGERPRINT, stamp.claimFingerprint)
        putLong(EXTRA_RECEIPT_PREFERENCES_GENERATION, stamp.preferencesGeneration)
        putString(EXTRA_RECEIPT_HOST_LINEAGE, stamp.hostStateVersion.lineage)
        putLong(EXTRA_RECEIPT_HOST_GENERATION, stamp.hostStateVersion.generation)
        putString(EXTRA_RECEIPT_CONTENT_HASH, stamp.contentHash)
        stamp.stopTarget?.let { putString(EXTRA_RECEIPT_STOP_TARGET, it.value) }
    }

    companion object {
        private const val EXTRA_SPEED_LINE = "app.netpilot.notification.live_rate"

        private fun statusBody(extras: Bundle?): String? {
            val displayed = extras?.getCharSequence(Notification.EXTRA_TEXT)?.toString() ?: return null
            return AndroidVpnSpeedLine.status(displayed, extras.getString(EXTRA_SPEED_LINE))
        }

        internal const val EXTRA_ACTION_STOP_TARGET = "app.netpilot.notification.stop.target"
        internal const val EXTRA_RECEIPT_EFFECT_ID =
            "app.netpilot.notification.receipt.effect_id"
        internal const val EXTRA_RECEIPT_CLAIM_FINGERPRINT =
            "app.netpilot.notification.receipt.claim_fingerprint"
        internal const val EXTRA_RECEIPT_PREFERENCES_GENERATION =
            "app.netpilot.notification.receipt.preferences_generation"
        internal const val EXTRA_RECEIPT_HOST_LINEAGE =
            "app.netpilot.notification.receipt.host_lineage"
        internal const val EXTRA_RECEIPT_HOST_GENERATION =
            "app.netpilot.notification.receipt.host_generation"
        internal const val EXTRA_RECEIPT_CONTENT_HASH =
            "app.netpilot.notification.receipt.content_hash"
        internal const val EXTRA_RECEIPT_STOP_TARGET =
            "app.netpilot.notification.receipt.stop_target"

        fun observeActiveNotification(
            context: Context,
            notificationID: Int,
            expectedReceiptHash: String,
        ): AndroidPlatformActiveNotificationObservation = try {
            AndroidPlatformNotificationReceiptPolicy.observe(
                expectedReceiptHash = expectedReceiptHash,
                notificationID = notificationID,
                snapshots = activeNotificationSnapshots(context),
            )
        } catch (failure: Throwable) {
            AndroidPlatformActiveNotificationObservation.QueryFailed(
                AndroidRuntimeApplyOutcome.sanitizeError(
                    "active notification query failed: " +
                        (failure.message ?: failure.javaClass.simpleName),
                ),
            )
        }

        fun activeNotificationSnapshots(
            context: Context,
        ): List<AndroidPlatformActiveNotificationSnapshot> {
            val manager = context.getSystemService(Context.NOTIFICATION_SERVICE) as? NotificationManager
                ?: error("NotificationManager is unavailable")
            return manager.activeNotifications.map { active ->
                val notification = active.notification
                val stamp = receiptStamp(notification.extras)
                val stopAction = notification.actions?.singleOrNull()?.actionIntent
                AndroidPlatformActiveNotificationSnapshot(
                    notificationID = active.id,
                    title = notification.extras
                        ?.getCharSequence(Notification.EXTRA_TITLE)
                        ?.toString(),
                    body = statusBody(notification.extras),
                    stopActionPresent = notification.actions
                        ?.singleOrNull()
                        ?.actionIntent != null,
                    stamp = stamp,
                    stopActionMatchesStamp = stopActionMatchesStamp(
                        context,
                        stopAction,
                        stamp,
                    ),
                )
            }
        }

        private fun stopActionMatchesStamp(
            context: Context,
            action: PendingIntent?,
            stamp: AndroidPlatformNotificationReceiptStamp?,
        ): Boolean {
            return stopActionMatchesTarget(context, action, stamp?.stopTarget)
        }

        private fun standaloneStopTarget(extras: Bundle?): AndroidVpnNotificationStopTarget? =
            extras?.getString(EXTRA_ACTION_STOP_TARGET)?.let { value ->
                runCatching { AndroidVpnNotificationStopTarget(value) }.getOrNull()
            }

        private fun stopActionMatchesTarget(
            context: Context,
            action: PendingIntent?,
            target: AndroidVpnNotificationStopTarget?,
        ): Boolean {
            target ?: return false
            val expected = runCatching {
                PendingIntent.getBroadcast(
                    context,
                    AndroidVpnNotificationStopIntentContract.PENDING_INTENT_REQUEST_CODE,
                    AndroidVpnNotificationStopIntentCodec.create(context, target),
                    PendingIntent.FLAG_NO_CREATE or
                        PendingIntent.FLAG_ONE_SHOT or
                        PendingIntent.FLAG_IMMUTABLE,
                )
            }.getOrNull()
            return expected != null && expected == action
        }

        private fun receiptStamp(extras: Bundle?): AndroidPlatformNotificationReceiptStamp? {
            extras ?: return null
            val required = setOf(
                EXTRA_RECEIPT_EFFECT_ID,
                EXTRA_RECEIPT_CLAIM_FINGERPRINT,
                EXTRA_RECEIPT_PREFERENCES_GENERATION,
                EXTRA_RECEIPT_HOST_LINEAGE,
                EXTRA_RECEIPT_HOST_GENERATION,
                EXTRA_RECEIPT_CONTENT_HASH,
                EXTRA_RECEIPT_STOP_TARGET,
            )
            if (!required.all(extras::containsKey)) return null
            return runCatching {
                AndroidPlatformNotificationReceiptStamp(
                    effectID = requireNotNull(extras.getString(EXTRA_RECEIPT_EFFECT_ID)),
                    claimFingerprint = requireNotNull(
                        extras.getString(EXTRA_RECEIPT_CLAIM_FINGERPRINT),
                    ),
                    preferencesGeneration = extras.getLong(
                        EXTRA_RECEIPT_PREFERENCES_GENERATION,
                    ),
                    hostStateVersion = AndroidHostStateVersion(
                        lineage = requireNotNull(extras.getString(EXTRA_RECEIPT_HOST_LINEAGE)),
                        generation = extras.getLong(EXTRA_RECEIPT_HOST_GENERATION),
                    ),
                    contentHash = requireNotNull(extras.getString(EXTRA_RECEIPT_CONTENT_HASH)),
                    stopTarget = AndroidVpnNotificationStopTarget(
                        requireNotNull(extras.getString(EXTRA_RECEIPT_STOP_TARGET)),
                    ),
                )
            }.getOrNull()
        }
    }
}
