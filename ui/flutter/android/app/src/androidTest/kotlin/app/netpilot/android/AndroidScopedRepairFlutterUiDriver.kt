package app.netpilot.android

import android.accessibilityservice.AccessibilityServiceInfo
import android.app.KeyguardManager
import android.content.Context
import android.content.Intent
import android.graphics.Rect
import android.os.Build
import android.os.Bundle
import android.os.ParcelFileDescriptor
import android.os.SystemClock
import android.system.Os
import android.system.ErrnoException
import android.system.OsConstants
import android.system.StructPollfd
import android.util.AtomicFile
import android.view.KeyEvent
import android.view.KeyCharacterMap
import android.view.InputDevice
import android.view.MotionEvent
import android.view.ViewConfiguration
import android.view.WindowManager
import android.view.accessibility.AccessibilityNodeInfo
import android.view.accessibility.AccessibilityWindowInfo
import androidx.test.platform.app.InstrumentationRegistry
import androidx.test.runner.lifecycle.ActivityLifecycleMonitorRegistry
import androidx.test.runner.lifecycle.Stage
import java.io.ByteArrayOutputStream
import java.io.File
import java.io.FileOutputStream
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicLong
import java.util.concurrent.atomic.AtomicReference
import org.json.JSONArray
import org.json.JSONObject

/** One opt-in real Flutter actor inside the existing physical observer.
 * No Core/Native client, business request or product intent-store write.
 */
internal class AndroidScopedRepairFlutterUiDriver(
    private val lab: AndroidTargetLabFixture,
    private val absoluteDeadline: Long,
    private val persistentRepair: Boolean = false,
    private val independentJourney: ((AndroidScopedRepairFlutterUiDriver) -> Unit)? = null,
) {
    private val ins = InstrumentationRegistry.getInstrumentation()
    private val context = ins.targetContext
    private val ui get() = ins.uiAutomation
    private val app = "app.netpilot.android"
    private val public = checkNotNull(lab.publicProbe)
    private val contract = lab.source.getJSONObject("public_probe")
    private val stopped = AtomicBoolean()
    private val started = AtomicBoolean()
    private val actionsCompleted = AtomicBoolean()
    private val failure = AtomicReference<Throwable?>()
    private val stopFailure = AtomicReference<Throwable?>()
    private val actorPhase = AtomicReference("created")
    private val failurePhase = AtomicReference<String?>()
    private val activePackage = AtomicReference<String?>()
    private val lastForeignPackage = AtomicReference<String?>()
    private val lastObservedElapsed = AtomicLong()
    private val keyguardObserved = AtomicBoolean()
    private val keyguardLocked = AtomicBoolean()
    private val keyguardSecure = AtomicBoolean()
    private val screenActivity = AtomicReference<MainActivity?>()
    private val originalKeepScreenOn = AtomicBoolean()
    private val screenFlagApplied = AtomicBoolean()
    private val screenFlagRestored = AtomicBoolean()
    private val formReady = CountDownLatch(1)
    private val freshSource = CountDownLatch(1)
    private val comparisonObserved = CountDownLatch(1)
    private val repairVerified = CountDownLatch(1)
    private val revokeVerified = CountDownLatch(1)
    private val events = JSONArray() // Actor-only JSON; never the observer report.
    private val output = AtomicFile(File(lab.directory, "framework-ui-events.json"))
    private var originalMainWindowId: Int? = null
    private var historyListOwner: AccessibilityNodeInfo? = null // Actor-only, one history lookup.
    private var historyScrollChannel: String? = null
    private var historyScrollAttempts = 0
    private var historyScrollAccepted = 0
    private var historyLastScrollAccepted: Boolean? = null
    private var historyLastScrollAction: Int? = null
    private var historyTouchAttempted = false
    private var historyTouchCompleted = false
    private var historyTouchMovesAccepted = 0
    private var historyTouchCancelAccepted: Boolean? = null
    private var historyTouchGeometry: JSONObject? = null
    private var historyShowAttempts = 0
    private var historyLastShowAccepted: Boolean? = null
    private val worker = Thread({
        try { independentJourney?.invoke(this) ?: journey() }
        catch (caught: Throwable) {
            if (!stopped.get()) {
                failure.compareAndSet(null, caught)
                failurePhase.compareAndSet(null, actorPhase.get())
            }
            try {
                event("actor_stopped", JSONObject().put("failure_class", caught.javaClass.simpleName)
                    .put("failure_message", caught.message.orEmpty().take(1000)).put("actor_state", stateEvidence()))
            } catch (evidenceFailure: Throwable) { stopFailure.compareAndSet(null, evidenceFailure) }
        } finally {
            actorPhase.set("restoring_original_window_flag")
            try { restoreScreenFlag() }
            catch (restoreFailure: Throwable) { stopFailure.compareAndSet(null, restoreFailure) }
            actorPhase.set("thread_ended")
        }
    }, "netpilot-owned-scoped-flutter-ui")

    fun start() {
        check(started.compareAndSet(false, true))
        check(lab.directory.canonicalFile == File(context.filesDir, "targetlab/" + lab.runID).canonicalFile)
        for (suffix in listOf("", ".bak", ".new")) check(absent(File(output.baseFile.path + suffix))) {
            "retain previous UI events; never restart this actor"
        }
        worker.start()
    }
    fun checkHealthy() {
        failure.get()?.let { throw IllegalStateException("original framework UI actor failed", it) }
        check(!stopped.get())
    }
    fun awaitFormPrepared() {
        while (!formReady.await(50, TimeUnit.MILLISECONDS)) {
            checkHealthy(); check(SystemClock.elapsedRealtime() < absoluteDeadline)
        }
        checkHealthy()
    }
    fun releaseFreshSource() = freshSource.countDown()
    fun markComparisonObserved() = comparisonObserved.countDown()
    fun markRepairVerified() = repairVerified.countDown()
    fun markRevokeVerified() = revokeVerified.countDown()
    internal data class StopResult(
        val threadTerminated: Boolean,
        val actorFailure: Throwable?,
        val stopFailure: Throwable?,
        val evidence: JSONObject,
    )
    /** A historical assertion failure cannot turn a joined actor into unknown I/O. */
    fun stopAndJoin(): StopResult {
        stopped.set(true)
        listOf(formReady, freshSource, comparisonObserved, repairVerified, revokeVerified).forEach { it.countDown() }
        var joined = !started.get()
        if (started.get()) {
            if (!actionsCompleted.get()) worker.interrupt()
            try { worker.join(5_000); joined = true }
            catch (interrupted: InterruptedException) {
                stopFailure.compareAndSet(null, interrupted)
                Thread.currentThread().interrupt()
            }
        }
        val ended = joined && !worker.isAlive
        if (!ended) stopFailure.compareAndSet(null, IllegalStateException("retain fixture while original UI actor has not joined"))
        return StopResult(ended, failure.get(), stopFailure.get(), stateEvidence().put("join_completed", joined)
            .put("thread_terminated", ended))
    }
    /** Scalar-only snapshot; no UI, Core, Native, intent query or mutation. */
    fun stateEvidence(): JSONObject = JSONObject().put("phase", actorPhase.get())
        .put("failure_phase", failurePhase.get() ?: JSONObject.NULL)
        .put("worker_started", started.get()).put("worker_alive", worker.isAlive).put("worker_state", worker.state.name)
        .put("stop_requested", stopped.get()).put("actions_completed", actionsCompleted.get())
        .put("active_package", activePackage.get() ?: JSONObject.NULL)
        .put("last_foreign_package", lastForeignPackage.get() ?: JSONObject.NULL)
        .put("last_ui_observed_elapsed_ms", lastObservedElapsed.get())
        .put("keyguard_observed", keyguardObserved.get()).put("keyguard_locked", keyguardLocked.get()).put("keyguard_secure", keyguardSecure.get())
        .put("original_keep_screen_on", originalKeepScreenOn.get()).put("keep_screen_on_applied", screenFlagApplied.get())
        .put("keep_screen_on_restored", screenFlagRestored.get())
        .put("actor_failure_class", failure.get()?.javaClass?.simpleName ?: JSONObject.NULL)
        .put("stop_failure_class", stopFailure.get()?.javaClass?.simpleName ?: JSONObject.NULL)
    private fun phase(value: String) {
        actorPhase.set(value)
        event("actor_phase", JSONObject().put("phase", value))
    }
    private fun guard() {
        check(!stopped.get() && !Thread.currentThread().isInterrupted && SystemClock.elapsedRealtime() < absoluteDeadline) {
            "original UI budget exhausted; no further actions"
        }
    }
    private fun absent(file: File): Boolean = try { Os.lstat(file.path); false }
        catch (error: ErrnoException) { if (error.errno == OsConstants.ENOENT) true else throw error }
    private fun event(action: String, value: JSONObject = JSONObject()) {
        events.put(value.put("at_unix_ms", System.currentTimeMillis()).put("action", action).put("actor_phase", actorPhase.get()))
        val bytes = (JSONObject().put("run_id", lab.runID).put("fixture_sha256", lab.sourceSHA256)
            .put("driver", "framework").put("events", events).put("business_or_product_API_dispatches", 0).toString() + "\n").toByteArray()
        val stream = output.startWrite()
        try { stream.write(bytes); stream.fd.sync(); output.finishWrite(stream) }
        catch (caught: Throwable) { output.failWrite(stream); throw caught }
    }
    private fun awaitSignal(signal: CountDownLatch, name: String) {
        while (true) { guard(); if (signal.await(50, TimeUnit.MILLISECONDS)) break }
        guard(); event("observer_phase", JSONObject().put("phase", name))
    }
    private fun nodes(root: AccessibilityNodeInfo): List<AccessibilityNodeInfo> {
        val rows = mutableListOf<AccessibilityNodeInfo>()
        fun visit(n: AccessibilityNodeInfo) {
            check(rows.size < 6000); rows += n
            repeat(n.childCount) { n.getChild(it)?.let(::visit) }
        }
        visit(root); return rows
    }
    private fun lines(n: AccessibilityNodeInfo): Set<String> =
        listOfNotNull(n.text?.toString(), n.contentDescription?.toString())
            .flatMap { it.lineSequence().map(String::trim).filter(String::isNotEmpty).toList() }.toSet()
    private fun matches(n: AccessibilityNodeInfo, labels: List<String>, prefix: Boolean = false, contains: Boolean = false) =
        lines(n).any { actual -> labels.any { if (contains) actual.contains(it) else if (prefix) actual.startsWith(it) else actual == it } }
    private fun root(): AccessibilityNodeInfo? {
        guard()
        val current = ui.rootInActiveWindow
        val actual = current?.packageName?.toString()
        lastObservedElapsed.set(SystemClock.elapsedRealtime())
        if (activePackage.getAndSet(actual) != actual) {
            if (actual != null && actual != app) lastForeignPackage.set(actual)
            event("active_window_observed", JSONObject().put("package", actual ?: JSONObject.NULL)
                .put("owned_app", actual == app).put("foreign_action", false))
        }
        return current?.takeIf { actual == app }
    }
    private fun keepScreenOnForActualMain(): Boolean {
        var resumed = false
        ins.runOnMainSync {
            val monitor = ActivityLifecycleMonitorRegistry.getInstance()
            val foreground = monitor.getActivitiesInStage(Stage.RESUMED).filterIsInstance<MainActivity>()
            check(foreground.size <= 1) { "ambiguous resumed MainActivity" }
            val main = foreground.singleOrNull() ?: listOf(Stage.STARTED, Stage.PAUSED, Stage.STOPPED)
                .firstNotNullOfOrNull { stage ->
                    monitor.getActivitiesInStage(stage).filterIsInstance<MainActivity>().also {
                        check(it.size <= 1) { "ambiguous retained MainActivity" }
                    }.singleOrNull()
                }
            if (main != null) {
                val prior = screenActivity.get()
                check(prior == null || prior === main) { "MainActivity identity changed during owned UI actor" }
                if (prior == null) {
                    originalKeepScreenOn.set(main.window.attributes.flags and WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON != 0)
                    screenActivity.set(main)
                    main.window.addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
                    screenFlagApplied.set(true)
                }
                resumed = foreground.singleOrNull() === main && main.hasWindowFocus()
            }
        }
        return resumed
    }
    private fun restoreScreenFlag() {
        ins.runOnMainSync {
            val main = screenActivity.getAndSet(null)
            if (main != null) {
                if (originalKeepScreenOn.get()) main.window.addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
                else main.window.clearFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
                check((main.window.attributes.flags and WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON != 0) == originalKeepScreenOn.get()) {
                    "original MainActivity screen flag was not restored"
                }
            }
            screenFlagRestored.set(true)
        }
    }
    private fun observeKeyguard(): KeyguardManager {
        val manager = context.getSystemService(Context.KEYGUARD_SERVICE) as KeyguardManager
        keyguardLocked.set(manager.isKeyguardLocked)
        keyguardSecure.set(manager.isKeyguardSecure)
        keyguardObserved.set(true)
        return manager
    }
    private fun dismissNonSecureKeyguard(manager: KeyguardManager) {
        guard()
        check(manager.isKeyguardLocked && !manager.isKeyguardSecure &&
            ui.rootInActiveWindow?.packageName?.toString() == "com.android.systemui") {
            "normal swipe requires the actual nonsecure system keyguard"
        }
        event("normal_nonsecure_keyguard_swipe", JSONObject().put("secure_unlock_attempted", false))
        val metrics = context.resources.displayMetrics
        val x = metrics.widthPixels / 2f
        val startY = metrics.heightPixels * .82f
        val endY = metrics.heightPixels * .22f
        val down = SystemClock.uptimeMillis()
        fun inject(action: Int, y: Float): Boolean {
            val event = MotionEvent.obtain(down, SystemClock.uptimeMillis(), action, x, y, 0).apply { source = InputDevice.SOURCE_TOUCHSCREEN }
            return try { ui.injectInputEvent(event, true) } finally { event.recycle() }
        }
        var released = false
        check(inject(MotionEvent.ACTION_DOWN, startY)) { "normal keyguard swipe was not accepted" }
        try {
            for (step in 1..8) {
                guard(); check(!manager.isKeyguardSecure) { "secure keyguard; no unlock action" }
                SystemClock.sleep(35)
                val action = if (step == 8) MotionEvent.ACTION_UP else MotionEvent.ACTION_MOVE
                check(inject(action, startY + (endY - startY) * step / 8)) { "normal keyguard swipe did not complete" }
                if (action == MotionEvent.ACTION_UP) released = true
            }
        } finally { if (!released) inject(MotionEvent.ACTION_CANCEL, startY) }
    }
    private fun launchMainForForeground(deadline: Long) {
        guard()
        val launch = checkNotNull(context.packageManager.getLaunchIntentForPackage(app))
            .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP)
        val component = checkNotNull(launch.component)
        check(component.packageName == app && component.className == MainActivity::class.java.name &&
            launch.action == Intent.ACTION_MAIN && launch.categories.orEmpty() == setOf(Intent.CATEGORY_LAUNCHER))
        // Reuse the ordinary connected-test Launcher bridge. MIUI API29 can accept
        // an app-UID cross-task start without foregrounding it. This replaces the
        // original single start; no force-stop, clear-task, fallback or retry.
        val command = "am start -a ${Intent.ACTION_MAIN} -c ${Intent.CATEGORY_LAUNCHER}" +
            " -f 0x${launch.flags.toString(16)} -n ${component.flattenToShortString()}" +
            "; rc=\$?; echo netpilot_activity_launch_rc=\$rc"
        event("normal_launcher_intent_attempt", JSONObject().put("channel", "UiAutomation")
            .put("component", component.flattenToShortString()).put("automatic_retry", false))
        val output = ByteArrayOutputStream()
        ParcelFileDescriptor.AutoCloseInputStream(ui.executeShellCommand(encodedUiAutomationShellCommand(command))).use { input ->
            val poll = StructPollfd().apply { fd = input.fd; events = (OsConstants.POLLIN or OsConstants.POLLHUP).toShort() }
            val buffer = ByteArray(1024)
            while (true) {
                guard()
                val remaining = deadline - SystemClock.elapsedRealtime()
                check(remaining > 0) { "original foreground budget ended before Launcher acknowledgement; no relaunch" }
                if (Os.poll(arrayOf(poll), minOf(remaining, 100).toInt()) == 0) continue
                check((poll.revents.toInt() and (OsConstants.POLLERR or OsConstants.POLLNVAL)) == 0)
                val count = input.read(buffer)
                check(count > 0 && output.size() + count <= 4096) { "bounded Launcher receipt absent or oversized; no relaunch" }
                output.write(buffer, 0, count)
                val text = output.toString(Charsets.UTF_8.name())
                if (Regex("(?m)^netpilot_activity_launch_rc=[0-9]+\\s*$").containsMatchIn(text)) {
                    check(Regex("(?m)^netpilot_activity_launch_rc=0\\s*$").containsMatchIn(text) &&
                        !text.contains("Error:") && !text.contains("Permission Denial")) { "ordinary Launcher start failed: ${text.take(1000)}" }
                    event("normal_launcher_intent_acknowledged", JSONObject().put("channel", "UiAutomation")
                        .put("component", component.flattenToShortString()).put("exit", 0)
                        .put("actual_foreground_still_required", true))
                    break
                }
            }
        }
    }
    private fun awaitActualForeground() {
        val end = minOf(absoluteDeadline, SystemClock.elapsedRealtime() + 20_000)
        phase("normal_wake_before_foreground")
        injectNormalUiKey(KeyEvent.KEYCODE_WAKEUP)
        phase("single_normal_launcher_intent")
        launchMainForForeground(end)
        phase("awaiting_actual_MainActivity_foreground")
        var swiped = false
        while (SystemClock.elapsedRealtime() < end) {
            guard()
            val current = root()
            val keyguard = observeKeyguard()
            check(!keyguard.isKeyguardLocked || !keyguard.isKeyguardSecure) { "secure keyguard is locked; actor will not unlock it" }
            val resumed = keepScreenOnForActualMain()
            if (keyguard.isKeyguardLocked) {
                if (!swiped && ui.rootInActiveWindow?.packageName?.toString() == "com.android.systemui") {
                    swiped = true
                    dismissNonSecureKeyguard(keyguard)
                }
            } else if (current != null && resumed) {
                originalMainWindowId = current.windowId
                event("actual_MainActivity_foreground", JSONObject().put("keep_screen_on_applied", screenFlagApplied.get())
                    .put("activity_class", checkNotNull(screenActivity.get()).javaClass.name)
                    .put("original_window_id", current.windowId)
                    .put("actual_resumed_and_window_focused", true))
                return
            }
            SystemClock.sleep(100) // Foreign windows are observed, never clicked.
        }
        error("actual MainActivity not foreground; active=${activePackage.get()}, foreign=${lastForeignPackage.get()}, phase=${actorPhase.get()}")
    }
    private fun awaitOwnRoot(): AccessibilityNodeInfo {
        val end = minOf(absoluteDeadline, SystemClock.elapsedRealtime() + 15_000)
        while (SystemClock.elapsedRealtime() < end) {
            root()?.let { return it }
            SystemClock.sleep(100)
        }
        error("own app UI unavailable; active=${activePackage.get()}, foreign=${lastForeignPackage.get()}, phase=${actorPhase.get()}")
    }
    /** UiAutomation owns the shell input bridge; Instrumentation key injection
     * cannot target the system wake window or another UID's input method.
     * Only wake may precede own foreground. Back only hides our visible IME.
     */
    private fun injectNormalUiKey(code: Int) {
        guard()
        check(code == KeyEvent.KEYCODE_WAKEUP || code == KeyEvent.KEYCODE_BACK)
        if (code == KeyEvent.KEYCODE_BACK) {
            val end = minOf(absoluteDeadline, SystemClock.elapsedRealtime() + 15_000)
            while (true) {
                guard()
                if (ui.windows.none { it.type == AccessibilityWindowInfo.TYPE_INPUT_METHOD }) return
                if (root() != null && ui.windows.any { it.type == AccessibilityWindowInfo.TYPE_INPUT_METHOD }) break
                check(SystemClock.elapsedRealtime() < end) { "own keyboard UI unavailable; foreign=${lastForeignPackage.get()}" }
                SystemClock.sleep(100) // Never send Back into a foreign window.
            }
        }
        val down = SystemClock.uptimeMillis()
        fun key(action: Int) = KeyEvent(down, SystemClock.uptimeMillis(), action, code, 0, 0,
            KeyCharacterMap.VIRTUAL_KEYBOARD, 0, 0, InputDevice.SOURCE_KEYBOARD)
        event("normal_UI_key_pair_attempt", JSONObject().put("key_code", code).put("channel", "UiAutomation")
            .put("own_IME_guard", code == KeyEvent.KEYCODE_BACK).put("automatic_retry", false))
        if (code == KeyEvent.KEYCODE_BACK) check(root() != null &&
            ui.windows.any { it.type == AccessibilityWindowInfo.TYPE_INPUT_METHOD }) { "own keyboard focus changed; no Back injected" }
        check(ui.injectInputEvent(key(KeyEvent.ACTION_DOWN), true)) { "normal key Down rejected; no fallback or resend" }
        // Complete the admitted pair even if stop/budget changes after Down.
        // No second guard may strand the original key before its one release.
        check(ui.injectInputEvent(key(KeyEvent.ACTION_UP), true)) { "normal key Up rejected; no fallback or resend" }
        event("normal_UI_key_pair_completed", JSONObject().put("key_code", code).put("channel", "UiAutomation"))
    }
    private fun clickable(n: AccessibilityNodeInfo) = n.packageName?.toString() == app && n.isEnabled && n.isClickable &&
        n.actionList.any { it.id == AccessibilityNodeInfo.ACTION_CLICK }
    private fun action(n: AccessibilityNodeInfo): AccessibilityNodeInfo? {
        if (clickable(n)) return n
        val children = nodes(n).drop(1).filter(::clickable)
        check(children.size <= 1) { "ambiguous action under exact semantic owner" }
        if (children.size == 1) return children.single()
        var parent = n.parent
        repeat(3) {
            val current = parent ?: return null
            if (clickable(current) && nodes(current).filter(::clickable).size == 1) return current
            parent = current.parent
        }
        return null
    }
    private fun node(labels: List<String>, click: Boolean = false, prefix: Boolean = false, contains: Boolean = false, direction: Int = 1,
        historyList: Boolean = false, identifier: String? = null): AccessibilityNodeInfo {
        val end = minOf(absoluteDeadline, SystemClock.elapsedRealtime() + 15_000)
        var scrolls = 0
        while (SystemClock.elapsedRealtime() < end) {
            val current = root()
            if (current != null) {
                val all = nodes(current)
                val identifiers = if (historyList) historyListIdentifiers(all) else emptyList()
                check(identifiers.size <= 1) { "ambiguous access-list semantic identifier" }
                val records = identifiers.singleOrNull()
                // Target identity belongs to this exact semantic boundary even
                // when Android exposes no accessibility scroll action for it.
                val scope = if (historyList) records?.let(::nodes).orEmpty() else all
                val matching = scope.filter { it.packageName?.toString() == app &&
                    if (identifier != null) it.viewIdResourceName == identifier
                    else (click || nodes(it).drop(1).none { child -> lines(child).isNotEmpty() }) && matches(it, labels, prefix, contains) }
                if (identifier != null) check(matching.size <= 1) { "ambiguous static navigation identifier" }
                val visible = matching.filter { it.isVisibleToUser }
                val owned = if (visible.isNotEmpty()) visible else matching
                val direct = if (click) owned.filter(::clickable) else owned
                val found = (if (direct.isNotEmpty() || !click) direct else owned.mapNotNull(::action)).distinct()
                check(found.size <= 1) { "ambiguous current semantic control: $labels" }
                if (historyList) check(found.all { control -> scope.any { it == control } }) {
                    "exact target action escaped the access-list semantic boundary"
                }
                found.singleOrNull()?.let {
                    guard()
                    val shown = it.performAction(AccessibilityNodeInfo.AccessibilityAction.ACTION_SHOW_ON_SCREEN.id)
                    if (historyList) {
                        historyShowAttempts++; historyLastShowAccepted = shown
                        historyListState("target_show_on_screen_action")
                    }
                    if (it.refresh() && it.isVisibleToUser) return it
                }
                if (found.isEmpty() && scrolls < 6) {
                    if (historyList && records != null) {
                        val owners = historyListOwners(all)
                        check(owners.size <= 1) { "ambiguous access-list vertical actions; no touch fallback" }
                        if (historyScrollChannel == null) {
                            historyListOwner = owners.singleOrNull()
                            historyScrollChannel = if (historyListOwner == null) "normal_touch" else "accessibility_action"
                        }
                        if (historyScrollChannel == "accessibility_action") {
                            check(owners.singleOrNull() == historyListOwner) { "original vertical-action owner changed; no fallback" }
                            val owner = checkNotNull(owners.singleOrNull())
                            check(owner.isVisibleToUser) { "original vertical-action owner is not visible; no fallback" }
                            val choices = if (direction > 0) listOf(AccessibilityNodeInfo.AccessibilityAction.ACTION_SCROLL_DOWN.id,
                                AccessibilityNodeInfo.ACTION_SCROLL_FORWARD) else listOf(AccessibilityNodeInfo.AccessibilityAction.ACTION_SCROLL_UP.id,
                                AccessibilityNodeInfo.ACTION_SCROLL_BACKWARD)
                            val actionId = checkNotNull(choices.firstOrNull { it in historyVerticalActions(owner) }) {
                                "identified list has no requested vertical action; no touch fallback"
                            }
                            guard(); scrolls++; historyScrollAttempts++; historyLastScrollAction = actionId
                            historyLastScrollAccepted = false
                            val accepted = owner.performAction(actionId)
                            historyLastScrollAccepted = accepted
                            if (accepted) historyScrollAccepted++
                            historyListState("target_list_scroll_action")
                            check(accepted) { "original vertical action rejected; never resend or switch to touch" }
                        } else if (!historyTouchAttempted) {
                            check(owners.isEmpty()) { "vertical actions changed before preselected touch; no gesture" }
                            scrolls++; historyLastScrollAccepted = false
                            normalHistorySwipe(records, direction, end)
                            historyLastScrollAccepted = true; historyScrollAccepted++
                            historyListState("target_list_touch_action")
                        }
                    } else if (!historyList) {
                        val owners = all.filter { it.packageName?.toString() == app && it.isVisibleToUser && it.isScrollable }
                        if (owners.size == 1) {
                            guard()
                            val accepted = owners.single().performAction(if (direction > 0) AccessibilityNodeInfo.ACTION_SCROLL_FORWARD else AccessibilityNodeInfo.ACTION_SCROLL_BACKWARD)
                            scrolls++
                            check(accepted)
                        }
                    }
                }
            }
            SystemClock.sleep(100)
        }
        error("required exact Flutter control unavailable: $labels; active=${activePackage.get()}, foreign=${lastForeignPackage.get()}, phase=${actorPhase.get()}")
    }
    private fun tapNavigation(identifier: String) {
        require(identifier == "netpilot.nav.profiles" || identifier == "netpilot.advanced.rules")
        val control = node(emptyList(), click = true, identifier = identifier)
        guard()
        val current = awaitOwnRoot()
        val boundary = nodes(current).single { it.packageName?.toString() == app && it.viewIdResourceName == identifier }
        check(control.refresh() && control.isVisibleToUser && clickable(control) &&
            control.windowId == current.windowId && action(boundary) == control) { "navigation owner changed" }
        event("real_UI_click", JSONObject().put("identifier", identifier))
        check(control.performAction(AccessibilityNodeInfo.ACTION_CLICK)) { "real UI rejected navigation; never resend" }
    }
    private fun tap(vararg labels: String, direction: Int = 1, prefix: Boolean = false, historyList: Boolean = false) {
        val n = node(labels.toList(), click = true, prefix = prefix, direction = direction, historyList = historyList)
        guard(); val current = awaitOwnRoot(); check(n.refresh() && n.isVisibleToUser && clickable(n))
        if (historyList) {
            val records = checkNotNull(historyListIdentifiers(nodes(current)).singleOrNull())
            check(current.windowId == originalMainWindowId && nodes(records).any { it == n } &&
                nodes(n).any { matches(it, labels.toList(), prefix = prefix) }) { "exact target identity or records owner changed before click" }
        }
        event("real_UI_click", JSONObject().put("labels", JSONArray(labels.toList())))
        check(n.performAction(AccessibilityNodeInfo.ACTION_CLICK)) { "real UI rejected action; never resend" }
    }
    private fun read(vararg labels: String, prefix: Boolean = false, contains: Boolean = false, direction: Int = 1) {
        val n = node(labels.toList(), prefix = prefix, contains = contains, direction = direction)
        event("real_UI_read", JSONObject().put("semantic_lines", JSONArray(lines(n).toList())))
    }
    /** Product Semantics identifies the ListView boundary; Dart Keys and
     * page headings never authorize a global scrollable fallback.
     */
    private fun historyListIdentifiers(all: List<AccessibilityNodeInfo>): List<AccessibilityNodeInfo> = all.filter {
        it.packageName?.toString() == app && it.isVisibleToUser && it.viewIdResourceName == "netpilot.activity.records"
    }
    private fun historyVerticalActions(n: AccessibilityNodeInfo): Set<Int> = n.actionList.map { it.id }.filter {
        it in setOf(AccessibilityNodeInfo.ACTION_SCROLL_FORWARD, AccessibilityNodeInfo.ACTION_SCROLL_BACKWARD,
            AccessibilityNodeInfo.AccessibilityAction.ACTION_SCROLL_UP.id, AccessibilityNodeInfo.AccessibilityAction.ACTION_SCROLL_DOWN.id)
    }.toSet()
    private fun historyListOwners(all: List<AccessibilityNodeInfo>): List<AccessibilityNodeInfo> {
        val identified = historyListIdentifiers(all).singleOrNull() ?: return emptyList()
        return nodes(identified).filter { it.packageName?.toString() == app && !it.isEditable && historyVerticalActions(it).isNotEmpty() }
    }
    private fun nodeBounds(n: AccessibilityNodeInfo) = Rect().also(n::getBoundsInScreen)
    private fun windowBounds(w: AccessibilityWindowInfo) = Rect().also(w::getBoundsInScreen)
    private fun rectEvidence(r: Rect) = JSONArray(listOf(r.left, r.top, r.right, r.bottom))
    private fun historyWindowFacts(records: AccessibilityNodeInfo?): JSONObject {
        val windows = ui.windows
        val owned = records?.let { n -> windows.singleOrNull { it.id == n.windowId } }
        val bounds = records?.let(::nodeBounds)
        return JSONObject().put("service_flags", ui.serviceInfo.flags)
            .put("original_main_window_id", originalMainWindowId ?: JSONObject.NULL)
            .put("records_window_id", records?.windowId ?: JSONObject.NULL)
            .put("records_bounds", bounds?.let(::rectEvidence) ?: JSONObject.NULL)
            .put("owned_window_bounds", owned?.let(::windowBounds)?.let(::rectEvidence) ?: JSONObject.NULL)
            .put("active_focused_owned_window_count", windows.count { it.id == records?.windowId &&
                it.type == AccessibilityWindowInfo.TYPE_APPLICATION && it.isActive && it.isFocused })
            .put("ime_window_count", windows.count { it.type == AccessibilityWindowInfo.TYPE_INPUT_METHOD })
            .put("overlapping_higher_window_count", if (bounds == null || owned == null) JSONObject.NULL else
                windows.count { it.id != owned.id && it.layer > owned.layer && Rect.intersects(bounds, windowBounds(it)) })
    }
    /** One preselected ordinary gesture inside the exact records viewport.
     * This is touch navigation, never a TalkBack/accessibility-scroll pass.
     * A rejected accessibility action can never enter this channel.
     */
    private fun normalHistorySwipe(records: AccessibilityNodeInfo, direction: Int, lookupDeadline: Long) {
        fun budget() {
            guard(); check(SystemClock.elapsedRealtime() < lookupDeadline) { "original target lookup budget ended; no touch" }
        }
        budget(); check(historyScrollChannel == "normal_touch" && !historyTouchAttempted && historyListOwner == null)
        val current = checkNotNull(root())
        val windowId = checkNotNull(originalMainWindowId)
        check(current.windowId == windowId && records.windowId == windowId &&
            historyListIdentifiers(nodes(current)).singleOrNull() == records) { "original exact records window changed; no touch" }
        val windows = ui.windows
        check(windows.none { it.type == AccessibilityWindowInfo.TYPE_INPUT_METHOD }) { "IME present; no records touch" }
        val window = checkNotNull(windows.singleOrNull { it.id == windowId && it.type == AccessibilityWindowInfo.TYPE_APPLICATION &&
            it.isActive && it.isFocused && it.root?.packageName?.toString() == app }) { "original Main window not active and focused" }
        check(keepScreenOnForActualMain() && !observeKeyguard().isKeyguardLocked) { "original Main foreground lost; no touch" }
        val recordsBounds = nodeBounds(records)
        val visibleFrame = Rect()
        ins.runOnMainSync {
            val main = checkNotNull(screenActivity.get())
            check(main.hasWindowFocus())
            main.window.decorView.getWindowVisibleDisplayFrame(visibleFrame)
        }
        val metrics = context.resources.displayMetrics
        historyTouchGeometry = historyWindowFacts(records).put("root_bounds", rectEvidence(nodeBounds(current)))
            .put("visible_app_frame", rectEvidence(visibleFrame))
            .put("physical_screen_bounds", rectEvidence(Rect(0, 0, metrics.widthPixels, metrics.heightPixels)))
            .put("accessibility_scroll_proven", false)
        val safe = Rect(recordsBounds)
        val intersectionValid = !safe.isEmpty && safe.intersect(nodeBounds(current)) && safe.intersect(windowBounds(window)) &&
            safe.intersect(visibleFrame) && safe.intersect(Rect(0, 0, metrics.widthPixels, metrics.heightPixels))
        checkNotNull(historyTouchGeometry).put("viewport_intersection_valid", intersectionValid).put("viewport_intersection", rectEvidence(safe))
        check(intersectionValid) {
            "records viewport has no safe visible intersection"
        }
        val slop = ViewConfiguration.get(context).scaledTouchSlop
        val margin = maxOf((16 * metrics.density).toInt(), slop * 2)
        safe.inset(margin, margin)
        val editors = nodes(records).filter { it.packageName?.toString() == app && it.isVisibleToUser && it.isEditable }
            .map(::nodeBounds).filter { Rect.intersects(safe, it) }
        // The source-audited search editor is above the rows. Never drag through
        // any visible editor, including one with an unexpected retained value.
        for (editor in editors) safe.top = maxOf(safe.top, editor.bottom + margin)
        val distance = maxOf(slop * 4, (48 * metrics.density).toInt())
        checkNotNull(historyTouchGeometry).put("gesture_corridor", rectEvidence(safe))
            .put("visible_editors_avoided", editors.size).put("minimum_corridor_height_px", distance * 2)
        check(safe.width() > margin && safe.height() >= distance * 2) { "no adequate records-only touch corridor" }
        val x = safe.exactCenterX()
        val upper = safe.top + safe.height() * .1f
        val lower = safe.bottom - safe.height() * .1f
        val startY = if (direction > 0) lower else upper
        val endY = if (direction > 0) upper else lower
        check(editors.none { it.contains(x.toInt(), startY.toInt()) || it.contains(x.toInt(), endY.toInt()) })
        fun validateWindow() {
            budget()
            check(keepScreenOnForActualMain() && !observeKeyguard().isKeyguardLocked) { "Main foreground changed during records gesture" }
            val now = checkNotNull(root())
            check(now.windowId == windowId)
            val boundary = checkNotNull(historyListIdentifiers(nodes(now)).singleOrNull())
            check(boundary == records && nodeBounds(boundary) == recordsBounds) { "records viewport changed during gesture" }
            val currentWindows = ui.windows
            check(currentWindows.none { it.type == AccessibilityWindowInfo.TYPE_INPUT_METHOD })
            val mainWindow = checkNotNull(currentWindows.singleOrNull { it.id == windowId &&
                it.type == AccessibilityWindowInfo.TYPE_APPLICATION && it.isActive && it.isFocused &&
                it.root?.packageName?.toString() == app })
            check(windowBounds(mainWindow).contains(safe) && nodeBounds(now).contains(safe)) {
                "gesture corridor left the original visible window"
            }
            check(currentWindows.none { it.id != windowId && it.layer > mainWindow.layer && Rect.intersects(safe, windowBounds(it)) }) {
                "window overlaps records gesture; no further touch"
            }
        }
        validateWindow()
        check(historyListOwners(nodes(checkNotNull(root()))).isEmpty()) { "vertical actions appeared before preselected touch; no gesture" }
        checkNotNull(historyTouchGeometry).put("start_y", startY.toDouble()).put("end_y", endY.toDouble())
            .put("x", x.toDouble()).put("gesture_overlapping_higher_window_count", ui.windows.count {
                it.id != windowId && it.layer > window.layer && Rect.intersects(safe, windowBounds(it)) })
            .put("accessibility_scroll_proven", false)
        var down = 0L
        fun inject(action: Int, y: Float): Boolean {
            val motion = MotionEvent.obtain(down, SystemClock.uptimeMillis(), action, x, y, 0).apply { source = InputDevice.SOURCE_TOUCHSCREEN }
            return try { ui.injectInputEvent(motion, true) } finally { motion.recycle() }
        }
        var released = false
        var downAttempted = false
        var lastY = startY
        var originalFailure: Throwable? = null
        try {
            validateWindow()
            down = SystemClock.uptimeMillis()
            downAttempted = true; historyTouchAttempted = true; historyScrollAttempts++
            check(inject(MotionEvent.ACTION_DOWN, startY)) { "records touch Down rejected; no retry" }
            for (step in 1..8) {
                SystemClock.sleep(35); validateWindow()
                lastY = startY + (endY - startY) * step / 8
                val action = if (step == 8) MotionEvent.ACTION_UP else MotionEvent.ACTION_MOVE
                check(inject(action, lastY)) { "records gesture injection rejected; no retry" }
                if (action == MotionEvent.ACTION_UP) released = true else historyTouchMovesAccepted++
            }
            historyTouchCompleted = true
        } catch (caught: Throwable) {
            originalFailure = caught; throw caught
        } finally {
            if (downAttempted && !released) {
                val canceled = runCatching { inject(MotionEvent.ACTION_CANCEL, lastY) }
                historyTouchCancelAccepted = canceled.getOrDefault(false)
                if (historyTouchCancelAccepted != true) {
                    val cancelFailure = canceled.exceptionOrNull() ?: IllegalStateException("original records touch Cancel rejected")
                    stopFailure.compareAndSet(null, cancelFailure); originalFailure?.addSuppressed(cancelFailure)
                }
            }
            // No UI read or guard here: the original pointer must be canceled and
            // its finite receipt retained even after Stop or the lookup deadline.
            try { event("history_list_state", JSONObject().put("stage", "target_touch_sequence_terminal")
                .put("touch_geometry", historyTouchGeometry ?: JSONObject.NULL)
                .put("target_touch_attempted", historyTouchAttempted).put("target_touch_completed", historyTouchCompleted)
                .put("target_touch_moves_accepted", historyTouchMovesAccepted)
                .put("target_touch_cancel_accepted", historyTouchCancelAccepted ?: JSONObject.NULL)
                .put("arbitrary_UI_text_exported", false)) }
            catch (receiptFailure: Throwable) { if (originalFailure != null) originalFailure.addSuppressed(receiptFailure) else throw receiptFailure }
        }
    }
    /** Finite current-page facts only: never exports arbitrary text or another target. */
    private fun historyListState(stage: String) {
        val current = root()
        val owned = current?.let(::nodes).orEmpty().filter { it.packageName?.toString() == app }
        val text = owned.flatMap(::lines).toSet()
        fun has(vararg labels: String) = labels.any { it in text }
        val targetLabels = listOf(public.host + ":443")
        val matching = owned.filter { matches(it, targetLabels, prefix = true) }
        val knownIpEndpoint = if (public.address.contains(':')) "[${public.address}]:443" else public.address + ":443"
        val knownIpMatching = owned.filter { n -> lines(n).any { it == knownIpEndpoint || it.startsWith("$knownIpEndpoint · ") } }
        val records = historyListIdentifiers(owned).singleOrNull()
        val recordNodes = records?.let(::nodes).orEmpty().filter { it.packageName?.toString() == app }
        val verticalNodes = recordNodes.filter { historyVerticalActions(it).isNotEmpty() }
        var ambiguousActions = 0
        val actions = matching.mapNotNull { n ->
            runCatching { action(n) }.getOrElse { ambiguousActions++; null }
        }.distinct()
        val counts = text.mapNotNull { line ->
            Regex("^已加载 ([0-9]{1,4}) / ([0-9]{1,4}) 个保留目标$").matchEntire(line)
                ?: Regex("^([0-9]{1,4}) of ([0-9]{1,4}) retained targets loaded$").matchEntire(line)
        }.map { listOf(it.groupValues[1].toInt(), it.groupValues[2].toInt()) }.distinct()
        val search = owned.filter { it.isEditable && !it.isPassword &&
            listOf("查找域名、IP 或端口", "Find a domain, IP, or port").any { label -> hint(it) == label || matches(it, listOf(label)) } }
        event("history_list_state", JSONObject().put("stage", stage).put("owned_root", current != null)
            .put("list_heading_present", has("访问记录", "Access"))
            .put("loading_present", has("正在读取目标记录…", "Loading target records…"))
            .put("read_error_present", has("未能完整读取记录", "Records could not be fully loaded"))
            .put("initial_empty_present", has("还没有访问记录", "No access records yet", "连接后查看记录", "Connect to see records"))
            .put("scope_empty_present", has("这个范围没有保留目标", "No targets retained in this scope"))
            .put("filtered_empty_present", has("已加载记录中没有匹配目标", "No matching targets in loaded records"))
            .put("loaded_total_counts", JSONArray(counts.map { JSONArray(it) }))
            .put("search_nodes", search.size).put("search_nonempty_observed", search.any { n ->
                val value = n.text?.toString().orEmpty()
                value.isNotBlank() && value != hint(n) })
            .put("selected_known_protocols", JSONArray(owned.filter { it.isCheckable && it.isChecked }
                .flatMap(::lines).filter { it in setOf("全部协议", "All protocols", "TCP", "UDP") }.distinct()))
            .put("target_matching_nodes", matching.size).put("target_visible_nodes", matching.count { it.isVisibleToUser })
            .put("target_clickable_nodes", matching.count(::clickable)).put("target_action_owners", actions.size)
            .put("target_action_ambiguities", ambiguousActions)
            .put("target_host_line_present", public.host in text)
            .put("target_port_label_present", has("端口 443", "Port 443"))
            .put("target_complete_endpoint_line_present", public.host + ":443" in text)
            .put("target_endpoint_with_metadata_present", text.any { it.startsWith(public.host + ":443 · ") })
            .put("known_ip_complete_endpoint_present", knownIpMatching.isNotEmpty())
            .put("known_ip_complete_endpoint_nodes", knownIpMatching.size)
            // Contains is diagnostic only. Target selection still uses the
            // original exact endpoint contract inside the identified subtree.
            .put("known_domain_endpoint_token_present", text.any { it.contains(public.host + ":443") })
            .put("known_ip_endpoint_token_present", text.any { it.contains(knownIpEndpoint) })
            .put("owned_root_nodes", owned.size)
            .put("visible_scrollable_nodes", owned.count { it.isVisibleToUser && it.isScrollable })
            .put("access_list_identifier_nodes", historyListIdentifiers(owned).size)
            .put("records_descendant_nodes", maxOf(0, recordNodes.size - 1))
            .put("records_visible_nodes", recordNodes.count { it.isVisibleToUser })
            .put("records_vertical_action_nodes", verticalNodes.size)
            .put("records_noneditable_vertical_action_nodes", verticalNodes.count { !it.isEditable })
            .put("records_scroll_forward_actions", verticalNodes.count { AccessibilityNodeInfo.ACTION_SCROLL_FORWARD in historyVerticalActions(it) })
            .put("records_scroll_backward_actions", verticalNodes.count { AccessibilityNodeInfo.ACTION_SCROLL_BACKWARD in historyVerticalActions(it) })
            .put("records_scroll_up_actions", verticalNodes.count { AccessibilityNodeInfo.AccessibilityAction.ACTION_SCROLL_UP.id in historyVerticalActions(it) })
            .put("records_scroll_down_actions", verticalNodes.count { AccessibilityNodeInfo.AccessibilityAction.ACTION_SCROLL_DOWN.id in historyVerticalActions(it) })
            .put("records_window_facts", historyWindowFacts(records))
            .put("access_list_owner_candidates", historyListOwners(owned).size)
            .put("access_list_owner_identified", historyListOwner != null)
            .put("access_list_owner_in_current_root", historyListOwner != null && owned.any { it == historyListOwner })
            .put("access_list_owner_in_identified_subtree", historyListOwner != null &&
                historyListIdentifiers(owned).singleOrNull()?.let { nodes(it).any { n -> n == historyListOwner } } == true)
            .put("target_scroll_attempts", historyScrollAttempts).put("target_scroll_accepted", historyScrollAccepted)
            .put("target_last_scroll_accepted", historyLastScrollAccepted ?: JSONObject.NULL)
            .put("target_scroll_channel", historyScrollChannel ?: JSONObject.NULL)
            .put("target_last_scroll_action_id", historyLastScrollAction ?: JSONObject.NULL)
            .put("target_touch_attempted", historyTouchAttempted).put("target_touch_completed", historyTouchCompleted)
            .put("target_touch_moves_accepted", historyTouchMovesAccepted)
            .put("target_touch_cancel_accepted", historyTouchCancelAccepted ?: JSONObject.NULL)
            .put("touch_geometry", historyTouchGeometry ?: JSONObject.NULL)
            .put("target_show_attempts", historyShowAttempts).put("target_last_show_accepted", historyLastShowAccepted ?: JSONObject.NULL)
            .put("arbitrary_UI_text_exported", false))
    }
    private val fieldLabels = listOf(
        listOf("GET 路径", "GET path"), listOf("预期内容 SHA-256", "Expected content SHA-256"),
        listOf("预期 HTTP 状态码", "Expected HTTP status"), listOf("内容上限（字节）", "Content limit (bytes)"))
    private val wanted get() = listOf(public.path, contract.getString("body_sha256"), "200", contract.getInt("body_bytes").toString())
    private fun hint(n: AccessibilityNodeInfo) = if (Build.VERSION.SDK_INT >= 26) n.hintText?.toString().orEmpty() else ""
    private fun edit(n: AccessibilityNodeInfo) = n.packageName?.toString() == app && n.isEditable && n.isEnabled && !n.isPassword &&
        n.actionList.any { it.id == AccessibilityNodeInfo.ACTION_SET_TEXT }
    private fun fields(current: AccessibilityNodeInfo): List<AccessibilityNodeInfo>? {
        val all = nodes(current)
        val byLabel = fieldLabels.mapIndexed { index, titles ->
            val values = all.filter { edit(it) && (matches(it, titles) || titles.any { title -> hint(it).contains(title) } ||
                index == 0 && hint(it) == "/health") }
            check(values.size <= 1) { "ambiguous semantic HTTP field" }; values.singleOrNull()
        }
        if (byLabel.all { it != null }) return byLabel.map { checkNotNull(it) }
        // Only the audited local HTTP-switch -> Start subtree; never global
        // EditText indices. Current source order, values and geometry all join.
        val switches = all.filter { it.isCheckable && matches(it, listOf("同时验证已知 HTTP 内容", "Also verify known HTTP content")) }
        check(switches.size <= 1)
        val toggle = switches.singleOrNull() ?: return null
        check(toggle.isChecked && toggle.isEnabled)
        var owner: AccessibilityNodeInfo? = toggle.parent
        while (owner != null) {
            val scope = nodes(owner)
            val starts = scope.filter { it.packageName?.toString() == app && it.className?.toString() == "android.widget.Button" &&
                matches(it, listOf("开始检查", "Start check")) }
            check(starts.size <= 1)
            if (starts.size == 1) {
                val start = starts.single(); val a = scope.indexOf(toggle); val b = scope.indexOf(start)
                if (a < 0 || b <= a) return null
                val controls = scope.subList(a + 1, b).filter { it.isEditable || it.isCheckable ||
                    it.className?.toString() in setOf("android.widget.Button", "android.widget.Spinner") }
                if (controls.size != 4 || !controls.all(::edit)) return null
                check(controls.indices.all { index ->
                    val field = controls[index]
                    (hint(field).isBlank() || fieldLabels[index].any { hint(field).contains(it) } || index == 0 && hint(field) == "/health") &&
                        (field.contentDescription.isNullOrBlank() || field.contentDescription == field.text || matches(field, fieldLabels[index])) &&
                        (byLabel[index] == null || byLabel[index] == field)
                }) {
                    "unrecognized HTTP hints; do not guess field indices"
                }
                val boxes = controls.map { n -> Rect().also(n::getBoundsInScreen) }
                val top = Rect().also(toggle::getBoundsInScreen); val bottom = Rect().also(start::getBoundsInScreen)
                if (boxes.any { it.width() <= 0 || it.height() <= 0 } || top.bottom > boxes.first().top ||
                    boxes.last().bottom > bottom.top || boxes.zipWithNext().any { (x, y) -> x.bottom > y.top } ||
                    boxes.map { it.left to it.right }.toSet().size != 1) return null
                val allowed = listOf(setOf("", wanted[0]), setOf("", wanted[1]), setOf("200"), setOf("65536", wanted[3]))
                check(controls.indices.all { controls[it].text?.toString().orEmpty() in allowed[it] }) { "unexpected owned HTTP input; preserve it" }
                event("audited_local_HTTP_sequence", JSONObject().put("field_order", JSONArray(fieldLabels.map { it.first() }))
                    .put("actual_values", JSONArray(controls.map { it.text?.toString().orEmpty() })))
                return controls
            }
            owner = owner.parent
        }
        return null
    }
    private fun httpFields(): List<AccessibilityNodeInfo> {
        val end = minOf(absoluteDeadline, SystemClock.elapsedRealtime() + 15_000)
        while (SystemClock.elapsedRealtime() < end) {
            val current = root()
            if (current != null) fields(current)?.let { result ->
                if (result.all { it.isVisibleToUser }) return result
                result.firstOrNull { !it.isVisibleToUser }?.performAction(AccessibilityNodeInfo.AccessibilityAction.ACTION_SHOW_ON_SCREEN.id)
            }
            SystemClock.sleep(100)
        }
        error("HTTP fields not exposed by exact labels or audited local structure")
    }
    private fun fillContract() {
        val allowed = listOf(setOf("", wanted[0]), setOf("", wanted[1]), setOf("200"), setOf("65536", wanted[3]))
        for (index in wanted.indices) {
            val field = httpFields()[index]; val old = field.text?.toString().orEmpty()
            check(old in allowed[index]) { "unexpected existing form value; no replacement" }
            if (old != wanted[index]) {
                guard()
                check(field.performAction(AccessibilityNodeInfo.ACTION_SET_TEXT, Bundle().apply {
                    putCharSequence(AccessibilityNodeInfo.ACTION_ARGUMENT_SET_TEXT_CHARSEQUENCE, wanted[index])
                }))
            }
            hideKeyboard()
            check(httpFields()[index].text?.toString() == wanted[index])
            event("actual_HTTP_field", JSONObject().put("label", fieldLabels[index].first()).put("value", wanted[index]))
        }
        hideKeyboard()
        check(httpFields().map { it.text?.toString() } == wanted)
    }
    private fun hideKeyboard() {
        if (ui.windows.any { it.type == AccessibilityWindowInfo.TYPE_INPUT_METHOD }) {
            injectNormalUiKey(KeyEvent.KEYCODE_BACK)
        }
    }
    private fun finishSignal() {
        val file = File(lab.directory, "finish-ui"); val pending = File(file.path + ".pending")
        guard()
        check(file.parentFile?.canonicalFile == lab.directory.canonicalFile && absent(file) && absent(pending))
        check(pending.createNewFile()); Os.chmod(pending.path, 0b110000000)
        FileOutputStream(pending).use { it.write(lab.runID.toByteArray()); it.fd.sync() }
        check(pending.readText() == lab.runID && absent(file) && pending.renameTo(file))
        event("actual_Done_atomic_finish_handoff", JSONObject().put("product_mutation", false))
    }
    /** Separate durable consent; no temporary preview/apply is dispatched on this branch. */
    private fun persistentJourney() {
        phase("independent_persistent_permission_review")
        tap("查看修复方案", "Review repair options", direction = -1)
        tap("DIRECT", prefix = true)
        tap("审阅长期修复", "Review persistent repair", direction = -1)
        read("保存访问修复", "Save access repair")
        read(public.host, contains = true)
        fun confirmUnchecked(vararg labels: String) {
            val checkbox = node(labels.toList(), click = true, prefix = true)
            check(checkbox.isCheckable && !checkbox.isChecked) { "durable permission must require a fresh explicit user choice" }
            tap(*labels, prefix = true)
            check(node(labels.toList(), click = true, prefix = true).isChecked)
        }
        confirmUnchecked("确认长期使用所选其他线路", "Confirm the selected other route")
        confirmUnchecked("确认此范围由代理改为直连", "Confirm proxy to DIRECT for this scope")
        phase("single_persistent_proposal_refresh")
        tap("刷新方案", "Refresh proposal")
        read("审阅生效范围", "Review scope")
        // The target also appears in the page heading; avoid ambiguous global
        // text matching after the exact-scope card is rendered.
        read(public.address + "/32")
        read("并且匹配以下任一地址", "And match any of these addresses")
        read("仅 TCP 443 · 后续新连接", "TCP 443 only · New connections")
        confirmUnchecked("确认长期保存这份修复", "Confirm saving this durable repair")
        phase("single_persistent_save_and_future_business_observer")
        tap("保存长期修复", "Save persistent repair")
        awaitSignal(repairVerified, "observer_persistent_active_independent_HTTP_and_actual_Native_use_verified")
        read("修复已保存", "Repair saved")
        tap("完成", "Done")
        // Done returns to the original unsubmitted temporary-choice page. Only
        // normal Back navigation follows; no second Begin, preview or mutation.
        read("选择线路", "Choose a route")
        event("real_UI_back_after_persistent_Done"); tap("返回", "Back")
        read("检查访问", "Check access")
        event("real_UI_back_to_primary_activity"); tap("返回", "Back")
        tapNavigation("netpilot.nav.profiles")
        read(lab.runID, contains = true)
        tapNavigation("netpilot.advanced.rules")
        phase("single_persistent_revoke_from_Rules")
        tap(public.host)
        read(public.address + "/32")
        read("保留原规则，仅调整新连接的路径。", "Keeps the original rules; changes the path for new connections.")
        tap("撤销修复", "Remove repair")
        read("撤销这条长期修复？", "Remove this persistent repair?")
        read(public.host, contains = true)
        read(public.address + "/32", contains = true)
        tap("确认撤销", "Confirm Remove")
        awaitSignal(revokeVerified, "observer_persistent_inactive_and_new_original_rule_request_verified")
        phase("persistent_actual_terminal_Done")
        tap("查看", "Review")
        read("长期修复已撤销", "Persistent repair removed")
        read(public.host, contains = true)
        tap("完成", "Done")
        val end = minOf(absoluteDeadline, SystemClock.elapsedRealtime() + 10_000)
        while (true) {
            guard(); val current = root()
            if (current != null && nodes(current).none { matches(it, listOf("长期修复已撤销", "Persistent repair removed")) }) break
            check(SystemClock.elapsedRealtime() < end) { "persistent terminal Done did not leave its outcome" }; SystemClock.sleep(100)
        }
    }
    // Dedicated test-only P8 adapter. Existing P9 callers use the untouched default journey.
    internal fun p8Foreground(expectedSource: String) { awaitActualForeground(); read(expectedSource, contains = true) }
    internal fun p8Tap(vararg labels: String) = tap(*labels)
    internal fun p8Read(vararg labels: String, prefix: Boolean = false) = read(*labels, prefix = prefix)
    internal fun p8TapTarget() = tap(public.host + ":443", prefix = true, historyList = true)
    internal fun p8Unknown() {
        read("最近一次观察", "Latest observation")
        val current = awaitOwnRoot()
        val unknown = listOf("暂无可用的访问记录", "No usable access records yet",
            "连接已建立，尚未检查能否访问", "Connection opened. Access has not been checked.",
            "访问结果待确认", "Access outcome unconfirmed", "没有可显示的访问结果", "No access result to show",
            "域名已解析，尚未检查能否访问", "Domain resolved. Access has not been checked.",
            "已记录收发数据，尚未检查能否访问", "Data was sent and received. Access has not been checked.",
            "记录已过期，请重新检查", "Record expired. Run a new check.",
            "记录时间不一致，请重新读取", "Record time does not match. Reload to check again.",
            "同时有多条记录，无法判定结果", "Several records share the same time. No single result is shown.")
        val honest = unknown + unknown.map { "保留记录：$it" } + unknown.map { "Retained: $it" }
        check(nodes(current).any { matches(it, honest) }) { "raw observation did not have an honest unconfirmed UI conclusion" }
        read(*honest.toTypedArray()) // Preserve the actual matching semantic_lines, not only the caption.
        read("检查访问", "Check access")
    }
    internal fun p8Field(labels: List<String>, value: String, allowed: Set<String>) {
        val end = minOf(absoluteDeadline, SystemClock.elapsedRealtime() + 15_000L)
        while (SystemClock.elapsedRealtime() < end) {
            guard()
            val current = root()
            val candidates = current?.let { nodes(it).filter { n -> edit(n) &&
                (matches(n, labels) || labels.any { label -> hint(n).contains(label) }) } }.orEmpty()
            check(candidates.size <= 1) { "ambiguous P8 semantic input; no index fallback" }
            val field = candidates.singleOrNull()
            if (field != null) {
                check(field.text?.toString().orEmpty() in allowed) { "unrecognized existing P8 draft; preserve it" }
                check(field.performAction(AccessibilityNodeInfo.ACTION_SET_TEXT, Bundle().apply {
                    putCharSequence(AccessibilityNodeInfo.ACTION_ARGUMENT_SET_TEXT_CHARSEQUENCE, value)
                }))
                hideKeyboard(); return
            }
            SystemClock.sleep(100)
        }
        error("exact P8 input unavailable")
    }
    internal fun p8ComparisonForm() {
        tap("检查访问", "Check access")
        tap("对比原路径与获准备选", "Compare original and permitted alternative", prefix = true)
        tap("检查选项", "Check options", prefix = true)
        val toggle = node(listOf("同时验证已知 HTTP 内容", "Also verify known HTTP content"), click = true, prefix = true)
        check(toggle.isCheckable)
        if (!toggle.isChecked) tap("同时验证已知 HTTP 内容", "Also verify known HTTP content", prefix = true)
        fillContract()
    }
    internal fun p8BeginOnce() { tap("重新读取候选", "Reload choices", direction = -1); tap("DIRECT", prefix = true); tap("开始检查", "Start check") }
    internal fun p8Record(stage: String) {
        guard(); phase("p8_" + stage); val current = awaitOwnRoot()
        event("P8_UI_checkpoint_reached", JSONObject().put("stage", stage)
            .put("active_package", current.packageName.toString()).put("window_id", current.windowId))
    }
    internal fun p8Complete() { guard(); actionsCompleted.set(true); event("P8_actor_actions_complete_not_whole_acceptance") }

    private fun journey() {
        guard(); check(lab.source.optBoolean("rule_shadow_check", false))
        ui.serviceInfo = ui.serviceInfo.apply { flags = flags or AccessibilityServiceInfo.FLAG_REPORT_VIEW_IDS or AccessibilityServiceInfo.FLAG_RETRIEVE_INTERACTIVE_WINDOWS }
        awaitActualForeground()
        phase("current_owned_profile_read")
        read(lab.runID, contains = true)
        phase("history_target_and_comparison_form")
        tap("访问", "Activity")
        // An explicit normal read freezes the list after the predetermined history request.
        // This is neither another business request nor a verification/mutation retry.
        tap("重新读取", "Reload records")
        historyListState("after_single_explicit_reload")
        try { tap(public.host + ":443", prefix = true, historyList = true) }
        catch (failure: Throwable) {
            try { historyListState("target_row_unavailable") }
            catch (snapshotFailure: Throwable) { failure.addSuppressed(snapshotFailure) }
            throw failure
        }
        tap("检查访问", "Check access")
        tap("对比原路径与获准备选", "Compare original and permitted alternative", prefix = true)
        tap("检查选项", "Check options", prefix = true)
        val toggle = node(listOf("同时验证已知 HTTP 内容", "Also verify known HTTP content"), click = true, prefix = true)
        check(toggle.isCheckable)
        if (!toggle.isChecked) tap("同时验证已知 HTTP 内容", "Also verify known HTTP content", prefix = true)
        fillContract()
        phase("form_prepared_waiting_for_independent_business")
        event("form_prepared_before_new_business"); formReady.countDown()
        awaitSignal(freshSource, "one_new_explicit_original_business_settled")
        phase("fresh_candidates_and_single_verification_begin")
        tap("重新读取候选", "Reload choices", direction = -1)
        tap("DIRECT", prefix = true)
        check(httpFields().map { it.text?.toString() } == wanted)
        tap("开始检查", "Start check")
        phase("comparison_receipt")
        read("检查完成", "Check complete")
        awaitSignal(comparisonObserved, "observer_retained_actual_Flutter_ticket_and_completed_receipt")
        read("证书检查失败", "Certificate check failed")
        read("指定内容校验通过", "Specified content verified")
        read("本次验证先命中第 1 条规则", "This check first matched rule 1", prefix = true)
        read("后面的第 2 条规则也符合这个目标", "Later rule 2 also fits this target", prefix = true)
        if (persistentRepair) {
            persistentJourney()
            finishSignal()
            actionsCompleted.set(true)
            event("actor_actions_complete", JSONObject().put("journey", "persistent").put("independent_observer_acceptance_required", true))
            return
        }
        phase("temporary_repair_preview")
        tap("查看修复方案", "Review repair options", direction = -1)
        tap("DIRECT", prefix = true)
        tap("5 分钟", "5 min")
        tap("预览这次修改", "Review this change")
        read(public.host + ":443", contains = true)
        read(public.address, contains = true)
        read("并且仅限已核验的地址", "AND only the verified addresses", contains = true)
        read("原配置线路: " + lab.proxyName, "Original route: " + lab.proxyName, contains = true)
        read("临时线路: DIRECT", "Temporary route: DIRECT", contains = true)
        read("持续 5 分钟", "5 min", contains = true)
        read("仅后续新连接", "new connections only", contains = true)
        phase("single_temporary_apply_and_future_business_observer")
        tap("确认临时使用", "Use temporarily")
        awaitSignal(repairVerified, "observer_complete_future_HTTP_and_owned_use_verified")
        tap("完成，查看目标", "Done, view target")
        read("临时线路已生效", "Temporary route installed")
        phase("single_restore_automatic_and_observer")
        tap("恢复自动", "Restore automatic")
        read("恢复自动选择？", "Restore automatic routing?")
        read(public.host + ":443", contains = true)
        read(public.address, contains = true)
        tap("恢复自动", "Restore automatic")
        awaitSignal(revokeVerified, "observer_ordinary_routing_and_inactive_record_verified")
        phase("actual_terminal_Done")
        tap("查看", "Review")
        read("恢复自动的设置已保存", "Automatic routing setting saved")
        read(public.host, contains = true)
        tap("完成", "Done")
        val end = minOf(absoluteDeadline, SystemClock.elapsedRealtime() + 10_000)
        while (true) {
            guard(); val current = root()
            if (current != null && nodes(current).none { matches(it, listOf("恢复自动的设置已保存", "Automatic routing setting saved")) }) break
            check(SystemClock.elapsedRealtime() < end) { "terminal Done did not leave its outcome" }; SystemClock.sleep(100)
        }
        finishSignal()
        actionsCompleted.set(true)
        event("actor_actions_complete", JSONObject().put("independent_observer_acceptance_required", true))
    }
}
