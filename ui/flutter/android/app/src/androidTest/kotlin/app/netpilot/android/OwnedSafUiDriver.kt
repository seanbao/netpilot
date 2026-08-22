package app.netpilot.android

import android.accessibilityservice.AccessibilityService
import android.accessibilityservice.AccessibilityServiceInfo
import android.app.Instrumentation
import android.graphics.Rect
import android.os.Bundle
import android.os.ParcelFileDescriptor
import android.os.SystemClock
import android.view.MotionEvent
import android.view.accessibility.AccessibilityNodeInfo

/** Audited API29 DocumentsUI + current product UI only. It never invokes a broker callback. */
internal class OwnedSafUiDriver(private val instrumentation: Instrumentation) {
    private val ui get() = instrumentation.uiAutomation
    private val app = "app.netpilot.android"
    private val documents = setOf("com.android.documentsui", "com.google.android.documentsui")

    fun launch() {
        ui.serviceInfo = ui.serviceInfo.apply {
            flags = flags or AccessibilityServiceInfo.FLAG_REPORT_VIEW_IDS or AccessibilityServiceInfo.FLAG_RETRIEVE_INTERACTIVE_WINDOWS
        }
        val raw = ParcelFileDescriptor.AutoCloseInputStream(ui.executeShellCommand("am start -W -n $app/.MainActivity"))
            .use { input ->
                val body = ByteArray(16 * 1024 + 1); var used = 0
                while (used < body.size) {
                    val count = input.read(body, used, body.size - used)
                    if (count < 0) break
                    check(count > 0); used += count
                }
                check(used <= 16 * 1024); body.copyOf(used).also { body.fill(0) }
            }
        val text = raw.toString(Charsets.UTF_8)
        check(Regex("(?m)^Status: ok\\r?$").findAll(text).count() == 1)
        val activities = Regex("(?m)^Activity: ([^\\r\\n]+)\\r?$").findAll(text).map { it.groupValues[1] }.toList()
        check(activities.size == 1 && activities.single() in setOf("$app/.MainActivity", "$app/$app.MainActivity"))
        awaitApp()
    }

    private fun nodes(root: AccessibilityNodeInfo): List<AccessibilityNodeInfo> {
        val result = mutableListOf<AccessibilityNodeInfo>()
        val queue = java.util.ArrayDeque<AccessibilityNodeInfo>(); queue.add(root)
        while (queue.isNotEmpty()) {
            val node = queue.removeFirst(); result += node
            repeat(node.childCount) { node.getChild(it)?.let(queue::addLast) }
        }
        return result
    }
    private fun lines(node: AccessibilityNodeInfo) = listOfNotNull(node.text?.toString(), node.contentDescription?.toString())
        .flatMap { it.lines() }.map(String::trim).filter(String::isNotEmpty).toSet()
    private fun bounds(node: AccessibilityNodeInfo) = Rect().also(node::getBoundsInScreen)
    private fun <T : Any> await(owner: String, ms: Long = 15_000, find: (AccessibilityNodeInfo) -> T?): T {
        val end = SystemClock.elapsedRealtime() + ms
        while (SystemClock.elapsedRealtime() < end) {
            ui.rootInActiveWindow?.let { root ->
                check(root.packageName?.toString() == owner) { "unknown foreground; do not dismiss or retry business" }
                find(root)?.let { return it }
            }
            SystemClock.sleep(100)
        }
        error("audited UI control did not publish within its existing bound")
    }
    fun awaitApp() {
        val end = SystemClock.elapsedRealtime() + 15_000
        while (SystemClock.elapsedRealtime() < end) {
            val owner = ui.rootInActiveWindow?.packageName?.toString().orEmpty()
            if (owner == app) return
            check(owner.isEmpty() || owner in documents) { "unexpected foreground after owned picker" }
            SystemClock.sleep(100)
        }
        error("owned picker did not return to NetPilot")
    }
    private fun click(node: AccessibilityNodeInfo, owner: String) {
        val root = checkNotNull(ui.rootInActiveWindow)
        check(root.packageName?.toString() == owner && node.refresh() && node.packageName?.toString() == owner &&
            node.isEnabled && node.isVisibleToUser && node.windowId == root.windowId && bounds(root).contains(bounds(node)))
        if (node.isClickable && node.performAction(AccessibilityNodeInfo.ACTION_CLICK)) return
        check(owner in documents && node.viewIdResourceName == "$owner:id/item_root" && node.isFocusable) {
            "no fallback outside exact DocumentsUI item root"
        }
        val rect = bounds(node); check(rect.width() > 0 && rect.height() > 0 && rect.left >= 0 && rect.top >= 0)
        val down = SystemClock.uptimeMillis()
        for (action in listOf(MotionEvent.ACTION_DOWN, MotionEvent.ACTION_UP)) {
            val event = MotionEvent.obtain(down, SystemClock.uptimeMillis(), action, rect.exactCenterX(), rect.exactCenterY(), 0)
            try { check(ui.injectInputEvent(event, true)) } finally { event.recycle() }
        }
    }
    private fun unique(values: List<AccessibilityNodeInfo>): AccessibilityNodeInfo? {
        check(values.size <= 1) { "ambiguous audited UI control" }; return values.singleOrNull()
    }
    private fun scroll(root: AccessibilityNodeInfo) {
        val values = nodes(root).filter { it.isScrollable && it.isEnabled &&
            it.actionList.any { a -> a.id == AccessibilityNodeInfo.ACTION_SCROLL_FORWARD } && bounds(it).height() > bounds(it).width() }
        check(values.size <= 1) { "ambiguous scroll owner" }
        values.singleOrNull()?.performAction(AccessibilityNodeInfo.ACTION_SCROLL_FORWARD)
    }
    private fun boundary(identifier: String) = await(app) { root ->
        unique(nodes(root).filter { it.viewIdResourceName == identifier && it.packageName?.toString() == app })
            ?: run { scroll(root); null }
    }
    fun clickId(identifier: String) {
        // Readable semantics can precede their clickable child. Wait within the same
        // single 15s control budget; no click or business RPC is replayed here.
        val action = await(app) { root ->
            val node = unique(nodes(root).filter { it.viewIdResourceName == identifier && it.packageName?.toString() == app })
                ?: return@await run { scroll(root); null }
            val actions = if (node.isEnabled && node.isClickable) listOf(node) else nodes(node).drop(1).filter {
                it.isEnabled && it.isClickable && it.packageName?.toString() == app &&
                    (it.viewIdResourceName.isNullOrBlank() || !it.viewIdResourceName.orEmpty().startsWith("netpilot."))
            }
            val value = unique(actions) ?: return@await null
            if (!value.isVisibleToUser) {
                value.performAction(AccessibilityNodeInfo.AccessibilityAction.ACTION_SHOW_ON_SCREEN.id)
                return@await null
            }
            check(bounds(node).contains(bounds(value))) { "action escaped original semantic bounds" }
            value
        }
        click(action, app)
    }
    fun setTextId(identifier: String, value: String) {
        val node = boundary(identifier)
        val field = checkNotNull(unique(nodes(node).filter { it.isEditable && it.isEnabled && it.packageName?.toString() == app }))
        check(field.performAction(AccessibilityNodeInfo.ACTION_SET_TEXT, Bundle().apply {
            putCharSequence(AccessibilityNodeInfo.ACTION_ARGUMENT_SET_TEXT_CHARSEQUENCE, value)
        }))
    }
    fun clickText(vararg expected: String) {
        val action = await(app) { root ->
            val result = nodes(root).filter { lines(it).intersect(expected.toSet()).isNotEmpty() }.mapNotNull { start ->
                var current: AccessibilityNodeInfo? = start
                repeat(5) {
                    val value = current ?: return@mapNotNull null
                    check(value.packageName?.toString() == app)
                    if (value.isClickable && value.isEnabled) return@mapNotNull value
                    current = value.parent
                }
                null
            }.distinct()
            unique(result) ?: run { scroll(root); null }
        }
        click(action, app)
    }
    fun absentId(identifier: String) = await(app) { root ->
        true.takeIf { nodes(root).none { it.viewIdResourceName == identifier } }
    }
    fun expectText(vararg text: String) = await(app) { root ->
        true.takeIf { nodes(root).any { lines(it).intersect(text.toSet()).isNotEmpty() } }
    }
    fun backAppPage() {
        check(ui.rootInActiveWindow?.packageName?.toString() == app)
        check(ui.performGlobalAction(AccessibilityService.GLOBAL_ACTION_BACK)); awaitApp()
    }
    fun openFileSource() { clickId("netpilot.nav.profiles"); clickId("netpilot.config.sources"); clickId("netpilot.config.pick_profile_file") }
    fun openDiagnostics() { clickId("netpilot.nav.activity"); clickId("netpilot.activity.diagnostics") }

    private fun pickerOwner(): String {
        val end = SystemClock.elapsedRealtime() + 180_000
        while (SystemClock.elapsedRealtime() < end) {
            val owner = ui.rootInActiveWindow?.packageName?.toString().orEmpty()
            if (owner in documents) return owner
            check(owner.isEmpty() || owner == app) { "unsupported picker; never synthesize callback" }
            SystemClock.sleep(100)
        }
        error("real DocumentsUI picker did not appear")
    }
    fun cancelPicker() {
        val owner = pickerOwner(); check(ui.rootInActiveWindow?.packageName?.toString() == owner)
        check(ui.performGlobalAction(AccessibilityService.GLOBAL_ACTION_BACK)); awaitApp()
    }
    private fun ancestor(start: AccessibilityNodeInfo?, id: String): AccessibilityNodeInfo? {
        var current = start
        repeat(8) { val node = current ?: return null; if (node.viewIdResourceName == id) return node; current = node.parent }
        return null
    }
    private fun downloads(owner: String) {
        val roots = await(owner, 180_000) { root -> unique(nodes(root).filter {
            it.className?.toString() == "android.widget.ImageButton" && it.contentDescription?.toString() in setOf("Show roots", "显示根目录")
        }) }
        click(roots, owner)
        val row = await(owner, 180_000) { root ->
            val list = unique(nodes(root).filter { it.viewIdResourceName == "$owner:id/roots_list" }) ?: return@await null
            val matches = nodes(list).filter { it.viewIdResourceName == "android:id/title" && it.text?.toString() in setOf("Downloads", "下载内容") }
                .mapNotNull { n -> var p: AccessibilityNodeInfo? = n; repeat(5) { val v = p ?: return@mapNotNull null; if (v.isClickable && v.isEnabled) return@mapNotNull v; p = v.parent }; null }.distinct()
            unique(matches)
        }
        click(row, owner)
        await(owner, 180_000) { root -> true.takeIf { nodes(root).none { it.viewIdResourceName == "$owner:id/roots_list" } } }
    }
    fun pickExact(displayName: String) {
        check(Regex("[a-z0-9][a-z0-9.-]{1,100}").matches(displayName))
        val owner = pickerOwner(); downloads(owner)
        val row = await(owner, 180_000) { root ->
            val rows = nodes(root).filter { it.viewIdResourceName == "android:id/title" && it.text?.toString() == displayName && ancestor(it, "$owner:id/dir_list") != null }
                .mapNotNull { ancestor(it, "$owner:id/item_root") }.distinct()
            unique(rows) ?: run {
                unique(nodes(root).filter { it.isScrollable && it.actionList.any { a -> a.id == AccessibilityNodeInfo.ACTION_SCROLL_FORWARD } })
                    ?.performAction(AccessibilityNodeInfo.ACTION_SCROLL_FORWARD)
                null
            }
        }
        click(row, owner); awaitApp()
    }
    fun saveExact(fileName: String) {
        check(OwnedSafExportNames.accepted(fileName))
        val owner = pickerOwner(); downloads(owner)
        val save = await(owner, 180_000) { root ->
            val all = nodes(root)
            check(all.none { lines(it).intersect(setOf("Overwrite", "OVERWRITE", "Replace", "REPLACE", "覆盖", "替换")).isNotEmpty() }) {
                "existing document overwrite is never confirmed"
            }
            val field = unique(all.filter { it.isEditable && it.text?.toString() == fileName }) ?: return@await null
            check(field.packageName?.toString() == owner)
            unique(all.filter { it.isClickable && it.isEnabled && it.packageName?.toString() == owner &&
                (it.viewIdResourceName?.substringAfterLast('/') in setOf("action_menu_save", "btn_save", "button_save", "confirm") ||
                    lines(it).intersect(setOf("Save", "SAVE", "保存", "存储")).isNotEmpty()) })
        }
        click(save, owner); awaitApp()
    }
}
