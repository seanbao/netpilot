package app.netpilot.android

import android.accessibilityservice.AccessibilityServiceInfo
import android.accessibilityservice.AccessibilityService
import android.app.UiAutomation
import android.content.ContentValues
import android.content.Intent
import android.graphics.Rect
import android.net.Uri
import android.provider.MediaStore
import android.os.Bundle
import android.os.SystemClock
import android.system.Os
import android.util.Base64
import android.view.accessibility.AccessibilityNodeInfo
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import app.netpilot.contract.v1.*
import java.io.File
import java.io.FileOutputStream
import java.security.MessageDigest
import java.util.concurrent.TimeoutException
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Assume.assumeTrue
import org.junit.Test
import org.junit.runner.RunWith

/** Safe UI slice only. No fabricated target, HTTP client, probe or cold/hot pass.
 * No clear/uninstall, production route hook or changes to the existing empty-state gate.
 * OEM picker drift/ambiguous controls fail; this draft initially supports audited DocumentsUI.
 */
@RunWith(AndroidJUnit4::class)
class PreservedPhysicalUiAuthorizationInstrumentedTest {
    private val ins get() = InstrumentationRegistry.getInstrumentation()
    private val ctx get() = ins.targetContext
    private val ui get() = ins.uiAutomation
    private val packageName = "app.netpilot.android"
    private val staticControlIdentifiers = setOf(
        "netpilot.nav.profiles", "netpilot.nav.home", "netpilot.nav.activity",
        "netpilot.config.sources", "netpilot.config.pick_profile_file",
        "netpilot.import_preview.confirm", "netpilot.import_preview.cancel",
        "netpilot.advanced.policy", "netpilot.routing.permissions", "netpilot.permissions.preset.custom",
        "netpilot.start_tunnel", "netpilot.stop_tunnel",
    )
    private val token get() = InstrumentationRegistry.getArguments().getString("netpilotPreservedUiRun")
        ?.also { require(Regex("[0-9a-f]{32}").matches(it)) } ?: error("run ID required")
    private val evidenceDirectory get() = File(ctx.noBackupFilesDir, "preserved-ui/$token").also {
        check(it.isDirectory || it.mkdirs()) { "owned private UI evidence directory unavailable" }
    }
    private val manifestFile get() = File(evidenceDirectory, "manifest.json")
    private val core get() = CoreControlV1ConnectedTestClient(ctx)
    private fun targetIntentSnapshot(): TargetOperationIntentSnapshot {
        return ProductionControlV1ConnectedTestClient(ctx).readTargetIntentSnapshot()
    }
    private fun privateDocumentProjection(relative: String): JSONObject {
        check(relative in setOf("netpilot-target-intent/intent.pb", "netpilot-rule-drafts/documents.pb"))
        val file = File(ctx.noBackupFilesDir, relative)
        if (!file.exists()) return JSONObject().put("state", "absent")
        // A persisted empty ReadRuleDraftResponse is a valid zero-byte protobuf.
        // The target-intent store always uses its nonempty integrity envelope.
        val minimumBytes = if (relative == "netpilot-rule-drafts/documents.pb") 0L else 40L
        check(file.isFile && file.length() in minimumBytes..(16L * 1024 * 1024)) { "protected working document is unknown" }
        val bytes = file.readBytes()
        return try {
            JSONObject().put("state", "present").put("size_bytes", bytes.size).put("content_sha256", hash(bytes))
        } finally { bytes.fill(0) }
    }
    private fun catalog() = core.listProfiles(ListProfilesRequest.newBuilder().setPageSize(256).build())
        .also { check(it.nextPageToken.isEmpty()) { "complete bounded profile set required" } }
    private fun grants(profile: String): ReadEnhancementGrantsResponse {
        val c = core
        val request = ExecuteRequest.newBuilder().setReadEnhancementGrants(
            ReadEnhancementGrantsRequest.newBuilder().setProfileId(profile)).build()
        return c.execute(c.readEnvelope(request, "preserved-ui-grants")).readEnhancementGrants
    }
    private fun save(manifest: JSONObject) {
        val temporary = File(manifestFile.parentFile, manifestFile.name + ".tmp")
        FileOutputStream(temporary).use { it.write(manifest.toString().toByteArray()); it.fd.sync() }
        Os.chmod(temporary.path, 0x180) // 0600: metadata may include private original profile labels.
        Os.rename(temporary.path, manifestFile.path)
    }
    private fun hash(bytes: ByteArray) = MessageDigest.getInstance("SHA-256").digest(bytes)
        .joinToString("") { "%02x".format(it.toInt() and 255) }
    private data class OwnedDocumentRow(val uri: Uri, val name: String, val relativePath: String, val owner: String)
    private val documentProjection get() = arrayOf(MediaStore.MediaColumns._ID,
        MediaStore.MediaColumns.DISPLAY_NAME, MediaStore.MediaColumns.RELATIVE_PATH, MediaStore.MediaColumns.OWNER_PACKAGE_NAME)
    private fun ownedDocuments(name: String): List<OwnedDocumentRow> = ctx.contentResolver.query(
        MediaStore.Downloads.EXTERNAL_CONTENT_URI, documentProjection,
        "${MediaStore.MediaColumns.DISPLAY_NAME}=? AND ${MediaStore.MediaColumns.RELATIVE_PATH}=? AND ${MediaStore.MediaColumns.OWNER_PACKAGE_NAME}=?",
        arrayOf(name, "Download/", ctx.packageName), null)?.use { cursor ->
            buildList { while (cursor.moveToNext()) add(OwnedDocumentRow(
                android.content.ContentUris.withAppendedId(MediaStore.Downloads.EXTERNAL_CONTENT_URI,
                    cursor.getLong(cursor.getColumnIndexOrThrow(MediaStore.MediaColumns._ID))),
                cursor.getString(cursor.getColumnIndexOrThrow(MediaStore.MediaColumns.DISPLAY_NAME)) ?: error("unknown document name"),
                cursor.getString(cursor.getColumnIndexOrThrow(MediaStore.MediaColumns.RELATIVE_PATH)) ?: error("unknown document path"),
                cursor.getString(cursor.getColumnIndexOrThrow(MediaStore.MediaColumns.OWNER_PACKAGE_NAME)) ?: error("unknown document owner"))) }
        } ?: error("owned document query unavailable; manual recovery required")
    private fun requireDocumentProof(uri: Uri, manifest: JSONObject) {
        check(uri.scheme == "content" && uri.authority == "media") { "unproved document provider; manual recovery required" }
        val expectedName = "netpilot-ui-$token.yaml"
        check(manifest.getString("documentName") == expectedName && manifest.getString("documentPublisher") == ctx.packageName)
        ctx.contentResolver.query(uri, documentProjection, null, null, null)?.use { cursor ->
            check(cursor.count == 1 && cursor.moveToFirst()) { "document absent/ambiguous; manual recovery required" }
            check(cursor.getString(cursor.getColumnIndexOrThrow(MediaStore.MediaColumns.DISPLAY_NAME)) == expectedName)
            check(cursor.getString(cursor.getColumnIndexOrThrow(MediaStore.MediaColumns.RELATIVE_PATH)) == "Download/")
            check(cursor.getString(cursor.getColumnIndexOrThrow(MediaStore.MediaColumns.OWNER_PACKAGE_NAME)) == ctx.packageName) {
                "document provider-owner unknown or foreign; manual recovery required"
            }
        } ?: error("document identity unreadable; manual recovery required")
        val expectedBytes = manifest.getInt("documentExpectedBytes")
        check(expectedBytes in 1..65536)
        val bytes = ctx.contentResolver.openInputStream(uri)?.use { input ->
            val buffer = ByteArray(expectedBytes + 1); var used = 0
            while (used < buffer.size) {
                val count = input.read(buffer, used, buffer.size - used)
                if (count < 0) break
                check(count > 0) { "document read made no progress; manual recovery required" }
                used += count
            }
            buffer.copyOf(used).also { buffer.fill(0) }
        } ?: error("document content unreadable; manual recovery required")
        try {
            check(bytes.size == expectedBytes && "sha256:" + hash(bytes) == manifest.getString("fixtureSha")) {
                "document body hash unproved; refuse deletion and retain manifest for manual recovery"
            }
        } finally { bytes.fill(0) }
    }
    private fun ownedProfileSourceName(manifest: JSONObject): String {
        val expected = "netpilot-ui-$token"
        check(manifest.getString("documentName") == "$expected.yaml") { "owned document name differs from this exact run" }
        // A 6168 failure manifest predates this separate field. Its exact,
        // run-bound document name is sufficient to derive only this fixed stem.
        if (manifest.has("ownedProfileSourceName")) {
            check(manifest.getString("ownedProfileSourceName") == expected) { "owned profile source name differs from this exact run" }
        }
        return expected
    }
    private fun publishOwned(manifest: JSONObject, yaml: String): FullPhysicalUiPublishedDocument {
        val sourceName = "netpilot-ui-$token"
        val name = "$sourceName.yaml"
        check(ownedDocuments(name).isEmpty()) { "run-owned name already exists; never overwrite" }
        manifest.put("documentName", name).put("ownedProfileSourceName", sourceName).put("documentNameAbsentBefore", true)
            .put("documentPublisher", ctx.packageName).put("documentRelativePath", "Download/")
            .put("documentExpectedBytes", yaml.toByteArray().size); save(manifest)
        val uri = ctx.contentResolver.insert(MediaStore.Downloads.EXTERNAL_CONTENT_URI, ContentValues().apply {
            put(MediaStore.MediaColumns.DISPLAY_NAME, name); put(MediaStore.MediaColumns.MIME_TYPE, "application/x-yaml")
            put(MediaStore.MediaColumns.RELATIVE_PATH, "Download/"); put(MediaStore.MediaColumns.IS_PENDING, 1)
        }) ?: error("owned fixture document insert failed")
        // Persist actual URI before body/publication. After a process crash in the
        // insert-to-save gap, cleanup requires actual owner/path and full-body SHA,
        // not only this name. Partial/unknown content is left for explicit manual recovery.
        manifest.put("documentUri", uri.toString()); save(manifest)
        ctx.contentResolver.openOutputStream(uri, "w")?.use { it.write(yaml.toByteArray()) }
            ?: error("owned fixture output unavailable")
        requireDocumentProof(uri, manifest)
        check(ctx.contentResolver.update(uri, ContentValues().apply { put(MediaStore.MediaColumns.IS_PENDING, 0) }, null, null) == 1)
        return FullPhysicalUiPublishedDocument(uri, name)
    }
    private fun stage(name: String, manifest: JSONObject) {
        manifest.put("stage", name); save(manifest)
        ui.takeScreenshot()?.let { bitmap ->
            FileOutputStream(File(evidenceDirectory, "$name.png")).use {
                bitmap.compress(android.graphics.Bitmap.CompressFormat.PNG, 100, it)
            }
        }
        ins.sendStatus(0, Bundle().apply { putString("netpilot_preserved_ui_stage", name) })
    }
    private fun enableUi() {
        ui.serviceInfo = ui.serviceInfo.apply {
            flags = flags or AccessibilityServiceInfo.FLAG_REPORT_VIEW_IDS or
                AccessibilityServiceInfo.FLAG_RETRIEVE_INTERACTIVE_WINDOWS
        }
        check(ctx.packageName == packageName)
        // Start through the real system launcher boundary. Context.startActivity
        // from an instrumentation-only process can remain behind the launcher
        // under OEM background-activity restrictions.
        val launch = android.os.ParcelFileDescriptor.AutoCloseInputStream(
            ui.executeShellCommand("am start -W -n $packageName/.MainActivity"),
        ).use { input ->
            val bytes = ByteArray(16 * 1024 + 1)
            var used = 0
            while (used < bytes.size) {
                val count = input.read(bytes, used, bytes.size - used)
                if (count < 0) break
                check(count > 0)
                used += count
            }
            check(used <= 16 * 1024) { "system launch response exceeded its bound" }
            String(bytes, 0, used, Charsets.UTF_8)
        }
        check(launch.lineSequence().any { it.trim() == "Status: ok" } && !launch.contains("Error:")) {
            "system did not confirm the target application launch"
        }
        val foregroundDeadline = SystemClock.elapsedRealtime() + 15_000
        while (SystemClock.elapsedRealtime() < foregroundDeadline) {
            if (ui.rootInActiveWindow?.packageName?.toString() == packageName) return
            SystemClock.sleep(100)
        }
        error("target application did not reach the foreground; no owned UI objects were created")
    }
    private fun nodes(root: AccessibilityNodeInfo): List<AccessibilityNodeInfo> {
        val out = mutableListOf<AccessibilityNodeInfo>(); val queue = java.util.ArrayDeque<AccessibilityNodeInfo>()
        queue.add(root)
        while (queue.isNotEmpty()) {
            val n = queue.removeFirst(); out.add(n)
            repeat(n.childCount) { n.getChild(it)?.let(queue::addLast) }
        }
        return out
    }
    private fun awaitNode(owner: String, end: Long = SystemClock.elapsedRealtime() + 15_000,
        matches: (AccessibilityNodeInfo) -> Boolean): AccessibilityNodeInfo {
        var direction = AccessibilityNodeInfo.ACTION_SCROLL_FORWARD
        var scrollOwner: Pair<Int, Int>? = null
        var previousGeometry: List<List<Int>>? = null
        var awaitingScrollResult = false
        var unchangedReads = 0
        fun pause() {
            val remaining = end - SystemClock.elapsedRealtime()
            if (remaining > 0) SystemClock.sleep(minOf(100L, remaining))
        }
        fun reverse() {
            direction = if (direction == AccessibilityNodeInfo.ACTION_SCROLL_FORWARD)
                AccessibilityNodeInfo.ACTION_SCROLL_BACKWARD else AccessibilityNodeInfo.ACTION_SCROLL_FORWARD
            previousGeometry = null
            awaitingScrollResult = false
            unchangedReads = 0
        }
        fun vertical(node: AccessibilityNodeInfo) = node.isScrollable &&
            (node.className?.toString() == "android.widget.ScrollView" || node.actionList.any {
                it.id == AccessibilityNodeInfo.AccessibilityAction.ACTION_SCROLL_UP.id ||
                    it.id == AccessibilityNodeInfo.AccessibilityAction.ACTION_SCROLL_DOWN.id
            })
        fun geometry(node: AccessibilityNodeInfo) = nodes(node).map {
            val rect = bounds(it)
            listOf(it.windowId, it.hashCode(), rect.left, rect.top, rect.right, rect.bottom)
        }
        try {
            while (SystemClock.elapsedRealtime() < end) {
                val remaining = end - SystemClock.elapsedRealtime()
                if (remaining <= 0) break
                try {
                    ui.waitForIdle(100L, minOf(1000L, remaining))
                } catch (_: TimeoutException) {
                    continue // No navigation or scroll while the page is changing.
                }
                if (SystemClock.elapsedRealtime() >= end) break
                val root = ui.rootInActiveWindow
                if (root == null || root.packageName?.toString() != owner) {
                    pause(); continue
                }
                val current = nodes(root)
                val found = current.filter(matches)
                check(found.size <= 1) { "ambiguous UI selector; no guessed coordinate click" }
                val target = found.singleOrNull()
                if (target != null) {
                    if (!target.refresh() || !matches(target) || target.packageName?.toString() != owner ||
                        target.windowId != root.windowId) { pause(); continue }
                    val active = ui.rootInActiveWindow
                    if (active == null || active.packageName?.toString() != owner || active.windowId != target.windowId) {
                        pause(); continue
                    }
                    if (!target.isEnabled) { pause(); continue } // A disabled target is not a reason to scroll past it.
                    val rect = bounds(target)
                    if (SystemClock.elapsedRealtime() < end && target.isVisibleToUser &&
                        !rect.isEmpty && bounds(active).contains(rect)) return target
                }
                val scrollables = current.filter { vertical(it) && it.packageName?.toString() == owner && it.windowId == root.windowId }
                check(scrollables.size <= 1) { "vertical UI scroll owner is ambiguous" }
                val scrollable = scrollables.singleOrNull()
                if (scrollable == null || !scrollable.isEnabled || !scrollable.isVisibleToUser) {
                    pause(); continue
                }
                val identity = scrollable.windowId to scrollable.hashCode()
                if (scrollOwner != identity) {
                    scrollOwner = identity
                    direction = AccessibilityNodeInfo.ACTION_SCROLL_FORWARD
                    previousGeometry = null
                    awaitingScrollResult = false
                    unchangedReads = 0
                }
                val actualGeometry = geometry(scrollable)
                if (awaitingScrollResult && actualGeometry == previousGeometry) {
                    unchangedReads++
                    if (unchangedReads < 2) { pause(); continue }
                    reverse() // Two quiet reads still match the pre-scroll geometry: this direction reached its edge.
                } else if (awaitingScrollResult) {
                    awaitingScrollResult = false
                    unchangedReads = 0
                }
                check(ui.rootInActiveWindow?.let { it.packageName?.toString() == owner && it.windowId == root.windowId } == true) {
                    "vertical UI scroll owner changed"
                }
                if (!scrollable.refresh() || !vertical(scrollable) || !scrollable.isEnabled || !scrollable.isVisibleToUser ||
                    scrollable.packageName?.toString() != owner ||
                    scrollable.windowId != root.windowId) { pause(); continue }
                if (scrollable.actionList.none { it.id == direction }) {
                    reverse(); pause(); continue
                }
                if (SystemClock.elapsedRealtime() >= end) break
                if (scrollable.performAction(direction)) {
                    previousGeometry = actualGeometry
                    awaitingScrollResult = true
                    unchangedReads = 0
                } else {
                    reverse()
                }
                pause()
            }
            error("required UI control unavailable in audited package")
        } catch (failure: RuntimeException) {
            if (owner == packageName) saveStaticControlFailureScreenshot()
            throw failure
        }
    }
    private fun text(vararg values: String) = awaitNode(packageName) {
        it.text?.toString() in values || it.contentDescription?.toString() in values
    }
    private fun canClick(node: AccessibilityNodeInfo) = node.isEnabled && node.isClickable &&
        node.actionList.any { it.id == AccessibilityNodeInfo.ACTION_CLICK }
    private fun bounds(node: AccessibilityNodeInfo) = Rect().also { node.getBoundsInScreen(it) }
    private fun click(node: AccessibilityNodeInfo, expectedOwner: String = packageName,
        viewportBounds: Rect? = null, deadline: Long? = null) {
        check(ui.rootInActiveWindow?.packageName?.toString() == expectedOwner && node.packageName?.toString() == expectedOwner) {
            "click owner changed; refuse stale/foreign control"
        }
        val action = if (canClick(node)) node else {
            val actions = nodes(node).drop(1).filter { canClick(it) }
            check(actions.size == 1) { "identifier container has no unique actual clickable descendant; inspect read-only tree" }
            actions.single()
        }
        if (!action.isVisibleToUser) {
            check(action.performAction(AccessibilityNodeInfo.AccessibilityAction.ACTION_SHOW_ON_SCREEN.id)) {
                "static UI show request rejected"
            }
        }
        check(action.refresh() && ui.rootInActiveWindow?.packageName?.toString() == expectedOwner &&
            action.packageName?.toString() == expectedOwner && action.isVisibleToUser && canClick(action)) {
            "static UI action unavailable after refresh"
        }
        val currentRoot = ui.rootInActiveWindow ?: error("static UI action unavailable after refresh")
        val actionBounds = bounds(action)
        val allowedBounds = viewportBounds ?: bounds(currentRoot)
        check(action.windowId == currentRoot.windowId && !actionBounds.isEmpty && !allowedBounds.isEmpty &&
            bounds(currentRoot).contains(actionBounds) && allowedBounds.contains(actionBounds)) {
            "static UI action outside audited viewport"
        }
        check(deadline == null || SystemClock.elapsedRealtime() < deadline) { "static UI click budget expired" }
        check(action.packageName?.toString() == expectedOwner && action.performAction(AccessibilityNodeInfo.ACTION_CLICK)) {
            "static UI click rejected or action owner changed"
        }
    }
    private fun staticControlFailureCategory(failure: RuntimeException): String = when (failure.message) {
        "ambiguous UI selector; no guessed coordinate click" -> "identifier_ambiguous_during_wait"
        "required UI control unavailable in audited package" -> "identifier_absent_at_deadline"
        "static UI identifier is ambiguous" -> "identifier_ambiguous_before_click"
        "static UI identifier has ambiguous actual click actions" -> "click_actions_ambiguous"
        "click owner changed; refuse stale/foreign control" -> "foreground_or_node_owner_changed"
        "identifier container has no unique actual clickable descendant; inspect read-only tree" -> "click_descendant_not_unique"
        "static UI show request rejected" -> "show_request_rejected"
        "static UI action unavailable after refresh" -> "action_stale_or_unavailable_before_click"
        "static UI action outside audited viewport" -> "action_outside_viewport_before_click"
        "static UI click budget expired" -> "deadline_before_click"
        "static UI click rejected or action owner changed" -> "click_rejected_or_action_owner_changed"
        "configuration page identity is ambiguous" -> "configuration_page_ambiguous"
        "configuration scroll identity is ambiguous" -> "configuration_scroll_ambiguous"
        "configuration scroll owner changed" -> "configuration_scroll_owner_changed"
        "static UI identifier did not become actionable within its existing budget" -> "not_actionable_at_deadline"
        else -> "other_runtime_failure"
    }
    private fun id(value: String) {
        // Only reviewed constants may enter diagnostics; never echo UI text,
        // profile labels, file names or other dynamic private state.
        require(value in staticControlIdentifiers) { "UI identifier is outside the static audited set" }
        var lastRead: JSONObject? = null
        try {
            val deadline = SystemClock.elapsedRealtime() + 15_000
            var sawIdentifier = false
            var revealRequested = false
            // A page transition may expose readable nodes before its semantics
            // accept actions. Quiet time belongs to this same original budget.
            while (SystemClock.elapsedRealtime() < deadline) {
                val remaining = deadline - SystemClock.elapsedRealtime()
                if (remaining <= 0) break
                try {
                    ui.waitForIdle(100L, minOf(1000L, remaining))
                } catch (_: TimeoutException) {
                    lastRead = staticControlFacts(value)
                    continue // Reads only while events have not become quiet.
                }
                if (SystemClock.elapsedRealtime() >= deadline) break
                // Never act on a root/action obtained before the quiet wait.
                val root = ui.rootInActiveWindow
                if (root?.packageName?.toString() == packageName) {
                    lastRead = staticControlFacts(value, root)
                    val matches = nodes(root).filter { it.viewIdResourceName == value }
                    check(matches.size <= 1) { "static UI identifier is ambiguous" }
                    matches.singleOrNull()?.let { node ->
                        sawIdentifier = true
                        val actions = if (canClick(node)) listOf(node) else nodes(node).drop(1).filter { canClick(it) }
                        check(actions.size <= 1) { "static UI identifier has ambiguous actual click actions" }
                        actions.singleOrNull()?.let { action ->
                            val viewport = if (isConfigurationScrollTarget(value)) configurationViewport(root) else root
                            val viewportBounds = viewport?.let(::bounds)
                            val actionBounds = bounds(action)
                            if (action.isVisibleToUser && !actionBounds.isEmpty && viewportBounds != null &&
                                !viewportBounds.isEmpty && bounds(root).contains(actionBounds) && viewportBounds.contains(actionBounds)) {
                                if (SystemClock.elapsedRealtime() < deadline) {
                                    click(action, viewportBounds = viewportBounds, deadline = deadline)
                                    return
                                }
                            } else if (isConfigurationScrollTarget(value)) {
                                scrollConfigurationTarget(root, value, deadline)
                            } else if (!revealRequested && value in setOf(
                                "netpilot.routing.permissions", "netpilot.permissions.preset.custom",
                            ) && SystemClock.elapsedRealtime() < deadline) {
                                // Reveal only this exact control; re-read its identity and bounds before tapping.
                                revealRequested = true
                                action.performAction(AccessibilityNodeInfo.AccessibilityAction.ACTION_SHOW_ON_SCREEN.id)
                            }
                        }
                    }
                    if (matches.isEmpty()) scrollConfigurationTarget(root, value, deadline)
                }
                val pause = deadline - SystemClock.elapsedRealtime()
                if (pause > 0) SystemClock.sleep(minOf(100L, pause))
            }
            if (!sawIdentifier) error("required UI control unavailable in audited package")
            error("static UI identifier did not become actionable within its existing budget")
        } catch (failure: RuntimeException) {
            saveStaticControlFailureFacts(value, staticControlFailureCategory(failure), lastRead)
            saveStaticControlFailureScreenshot()
            val category = staticControlFailureCategory(failure)
            throw AssertionError("static UI identifier unavailable or not actionable: $value ($category)")
        }
    }
    private fun isConfigurationScrollTarget(identifier: String) =
        identifier == "netpilot.config.sources" || identifier == "netpilot.advanced.policy"
    private fun configurationViewport(root: AccessibilityNodeInfo): AccessibilityNodeInfo? {
        val current = nodes(root)
        val destinations = current.filter { it.viewIdResourceName == "netpilot.nav.profiles" }
        val pages = current.filter { it.viewIdResourceName == "netpilot.config.scroll" }
        check(destinations.size <= 1 && pages.size <= 1) { "configuration page identity is ambiguous" }
        if (destinations.singleOrNull()?.isSelected != true) return null
        val page = pages.singleOrNull() ?: return null
        val scrollables = nodes(page).filter { it.isScrollable }
        check(scrollables.size <= 1) { "configuration scroll identity is ambiguous" }
        val scrollable = scrollables.singleOrNull() ?: return null
        check(ui.rootInActiveWindow?.packageName?.toString() == packageName &&
            page.packageName?.toString() == packageName && scrollable.packageName?.toString() == packageName) {
            "configuration scroll owner changed"
        }
        return scrollable
    }
    private fun scrollConfigurationTarget(root: AccessibilityNodeInfo, identifier: String, deadline: Long) {
        val direction = when (identifier) {
            "netpilot.config.sources" -> AccessibilityNodeInfo.ACTION_SCROLL_BACKWARD
            "netpilot.advanced.policy" -> AccessibilityNodeInfo.ACTION_SCROLL_FORWARD
            else -> return
        }
        val scrollable = configurationViewport(root) ?: return
        if (SystemClock.elapsedRealtime() < deadline && scrollable.isEnabled && scrollable.isVisibleToUser &&
            scrollable.actionList.any { it.id == direction }) scrollable.performAction(direction)
    }
    private fun rectFacts(rect: Rect) = JSONObject().put("left", rect.left).put("top", rect.top)
        .put("right", rect.right).put("bottom", rect.bottom)
    private fun staticControlFacts(identifier: String, root: AccessibilityNodeInfo? = ui.rootInActiveWindow): JSONObject {
        require(identifier in staticControlIdentifiers)
        val report = JSONObject().put("identifier", identifier)
            .put("foregroundOwnerMatches", root?.packageName?.toString() == packageName)
        if (root == null || root.packageName?.toString() != packageName) return report
        val current = nodes(root)
        val matches = current.filter { it.viewIdResourceName == identifier }
        val destinations = current.filter { it.viewIdResourceName == "netpilot.nav.profiles" }
        val pages = current.filter { it.viewIdResourceName == "netpilot.config.scroll" }
        val scrollables = pages.singleOrNull()?.let { nodes(it).filter { child -> child.isScrollable } }.orEmpty()
        val viewport = if (destinations.singleOrNull()?.isSelected == true) scrollables.singleOrNull() else null
        val viewportBounds = viewport?.let(::bounds)
        fun nodeFacts(node: AccessibilityNodeInfo): JSONObject {
            val rect = bounds(node)
            return JSONObject().put("nodeHash", node.hashCode()).put("windowId", node.windowId)
                .put("enabled", node.isEnabled).put("clickable", node.isClickable)
                .put("actionClick", node.actionList.any { it.id == AccessibilityNodeInfo.ACTION_CLICK })
                .put("visible", node.isVisibleToUser).put("bounds", rectFacts(rect))
                .put("viewportContains", viewportBounds?.contains(rect) == true)
                .put("viewportIntersects", viewportBounds?.let { Rect.intersects(it, rect) } == true)
                .put("windowContains", bounds(root).contains(rect))
                .put("windowIntersects", Rect.intersects(bounds(root), rect))
        }
        return report.put("windowBounds", rectFacts(bounds(root))).put("matchCount", matches.size)
            .put("viewportKnown", viewport != null)
            .put("viewportBounds", viewportBounds?.let(::rectFacts) ?: JSONObject.NULL)
            .put("matches", JSONArray().apply {
                matches.take(4).forEach { node ->
                    val actions = if (canClick(node)) listOf(node) else nodes(node).drop(1).filter { canClick(it) }
                    put(nodeFacts(node).put("actionCount", actions.size).put("actions", JSONArray().apply {
                        actions.take(8).forEach { put(nodeFacts(it)) }
                    }))
                }
            })
    }
    private fun saveStaticControlFailureFacts(identifier: String, category: String, lastRead: JSONObject?) {
        runCatching {
            val target = File(evidenceDirectory, "static-control-failure.json")
            if (target.exists()) return
            val report = JSONObject().put("schema", "netpilot-static-control-failure-v1")
                .put("identifier", identifier).put("category", category)
                .put("lastRead", lastRead ?: JSONObject.NULL).put("atFailure", staticControlFacts(identifier))
            val bytes = report.toString().toByteArray(Charsets.UTF_8)
            check(bytes.size <= 32 * 1024) { "static diagnostic exceeded its byte bound" }
            val flags = android.system.OsConstants.O_WRONLY or android.system.OsConstants.O_CREAT or android.system.OsConstants.O_EXCL
            FileOutputStream(Os.open(target.path, flags, 0x180)).use { output ->
                output.write(bytes)
                output.fd.sync()
            }
        } // Diagnostics cannot replace the original safe failure category.
    }
    private data class StaticControlNode(val node: AccessibilityNodeInfo, val depth: Int, val parentIndex: Int)
    private fun staticControlNodes(root: AccessibilityNodeInfo): List<StaticControlNode> {
        val out = mutableListOf<StaticControlNode>()
        val queue = java.util.ArrayDeque<StaticControlNode>()
        queue.add(StaticControlNode(root, 0, -1))
        while (queue.isNotEmpty()) {
            check(out.size + queue.size <= 4096) { "static control diagnostic exceeded its node bound" }
            val entry = queue.removeFirst()
            val index = out.size
            out.add(entry)
            repeat(entry.node.childCount) {
                entry.node.getChild(it)?.let { child ->
                    queue.addLast(StaticControlNode(child, entry.depth + 1, index))
                }
            }
        }
        return out
    }
    private fun saveStaticControlFailureScreenshot() {
        runCatching {
            if (ui.rootInActiveWindow?.packageName?.toString() != packageName) return
            val target = File(evidenceDirectory, "static-control-failure.png")
            if (target.exists()) return
            val bitmap = ui.takeScreenshot() ?: return
            try {
                if (ui.rootInActiveWindow?.packageName?.toString() != packageName) return
                val flags = android.system.OsConstants.O_WRONLY or
                    android.system.OsConstants.O_CREAT or android.system.OsConstants.O_EXCL
                FileOutputStream(Os.open(target.path, flags, 0x180)).use { output ->
                    check(bitmap.compress(android.graphics.Bitmap.CompressFormat.PNG, 100, output))
                    output.fd.sync()
                }
            } finally { bitmap.recycle() }
        } // Screenshot failure must not replace the original static-ID assertion.
    }
    private fun ownSemanticLines(node: AccessibilityNodeInfo): Set<String> =
        listOfNotNull(node.text?.toString(), node.contentDescription?.toString())
            .flatMap { it.lineSequence().map(String::trim).filter(String::isNotEmpty).toList() }.toSet()
    private fun selectWithinOriginalGroupPermission() {
        val variants = setOf(
            setOf("允许在原组有效候选内自动改善"),
            setOf("Allow automatic improvement within original group candidates"),
        )
        fun isKnownCheckboxRow(node: AccessibilityNodeInfo): Boolean {
            if (node.packageName?.toString() != packageName || !node.isCheckable || !canClick(node)) return false
            val branch = nodes(node)
            // A label may be below its merged checkbox semantics. Accept only
            // this exact checkbox row, never an ancestor containing other rows.
            return branch.flatMap { ownSemanticLines(it) }.toSet() in variants
        }
        val deadline = SystemClock.elapsedRealtime() + 15_000
        var revealRequested = false
        var clickSent = false
        try {
            while (SystemClock.elapsedRealtime() < deadline) {
                val remaining = deadline - SystemClock.elapsedRealtime()
                if (remaining <= 0) break
                try {
                    ui.waitForIdle(100L, minOf(1000L, remaining))
                } catch (_: TimeoutException) {
                    continue // No scroll or click while the page is still changing.
                }
                if (SystemClock.elapsedRealtime() >= deadline) break
                val root = ui.rootInActiveWindow
                if (root?.packageName?.toString() == packageName) {
                    val matches = nodes(root).filter(::isKnownCheckboxRow)
                    check(matches.size <= 1) { "known within-group checkbox row is ambiguous" }
                    matches.singleOrNull()?.let { row ->
                        if (!row.refresh() || !isKnownCheckboxRow(row)) return@let
                        val rowBounds = bounds(row)
                        if (!row.isVisibleToUser || rowBounds.isEmpty || !bounds(root).contains(rowBounds)) {
                            if (!revealRequested && SystemClock.elapsedRealtime() < deadline) {
                                check(row.performAction(AccessibilityNodeInfo.AccessibilityAction.ACTION_SHOW_ON_SCREEN.id)) {
                                    "known within-group checkbox reveal was rejected"
                                }
                                revealRequested = true
                            }
                        } else {
                            check(ui.rootInActiveWindow?.packageName?.toString() == packageName &&
                                row.windowId == root.windowId) { "known within-group checkbox owner changed" }
                            if (row.isChecked) return // Preserve the requested permission, never toggle it off.
                            if (!clickSent && SystemClock.elapsedRealtime() < deadline) {
                                check(row.performAction(AccessibilityNodeInfo.ACTION_CLICK)) {
                                    "known within-group checkbox click was rejected"
                                }
                                clickSent = true // Confirm by subsequent reads; never resend the click.
                            }
                        }
                    }
                }
                val pause = deadline - SystemClock.elapsedRealtime()
                if (pause > 0) SystemClock.sleep(minOf(100L, pause))
            }
            error(if (clickSent) "known within-group checkbox selection was not confirmed"
                else "known within-group checkbox did not become actionable within its existing budget")
        } catch (failure: RuntimeException) {
            saveStaticControlFailureScreenshot()
            throw failure
        }
    }
    private fun revokeOwnedGroupGrant(profileID: String, contentSHA: String, group: String, expected: EnhancementGrantSlot) {
        check(group == "PreservedUi-$token" && expected.profileId == profileID &&
            expected.record.source.profileId == profileID && expected.record.source.contentSha256 == contentSHA &&
            expected.record.scope.hasGroup() && expected.record.scope.group.name == group) {
            "saved grant is not owned by this exact run"
        }
        fun verifyOwnedRecord() {
            auditedProfile(profileID, contentSHA)
            check(catalog().activeProfileId == profileID) { "owned grant profile is no longer active" }
            val current = grants(profileID)
            check(current.profileId == profileID && current.slotsCount == 1) { "owned grant is not the unique saved slot" }
            val slot = current.slotsList.single()
            check(slot.profileId == profileID && slot.desiredState == "active" && slot.record == expected.record &&
                slot.scopeSha256 == expected.scopeSha256 && slot.revision == expected.revision &&
                slot.slotRevision == expected.slotRevision) { "owned saved grant changed before its UI revoke" }
        }
        val rowVariants = setOf(
            setOf(group, "保存状态: 已授权", "保存不等于正在执行或已改善访问"),
            setOf(group, "Saved state: Authorized", "Saved does not mean executing or improved access"),
        )
        val revokeVariants = setOf(setOf("撤销"), setOf("Revoke"))
        fun isRevokeButton(node: AccessibilityNodeInfo) = node.packageName?.toString() == packageName &&
            node.className?.toString() == "android.widget.Button" && canClick(node) &&
            nodes(node).flatMap { ownSemanticLines(it) }.toSet() in revokeVariants
        val deadline = SystemClock.elapsedRealtime() + 15_000
        var revealRequested = false
        try {
            verifyOwnedRecord()
            while (SystemClock.elapsedRealtime() < deadline) {
                val remaining = deadline - SystemClock.elapsedRealtime()
                if (remaining <= 0) break
                try {
                    ui.waitForIdle(100L, minOf(1000L, remaining))
                } catch (_: TimeoutException) {
                    continue
                }
                if (SystemClock.elapsedRealtime() >= deadline) break
                val root = ui.rootInActiveWindow
                if (root?.packageName?.toString() == packageName) {
                    val rows = nodes(root).filter { it.packageName?.toString() == packageName && ownSemanticLines(it) in rowVariants }
                    check(rows.size <= 1) { "owned saved grant UI row is ambiguous" }
                    rows.singleOrNull()?.let { row ->
                        val buttons = nodes(row).filter(::isRevokeButton)
                        check(buttons.size <= 1) { "owned grant revoke button is ambiguous" }
                        // A disabled Revoke label grants no action. Wait by reads;
                        // do not scroll it away while _load finishes this page.
                        buttons.singleOrNull()?.let buttonReady@ { button ->
                            if (!button.refresh() || !isRevokeButton(button)) return@buttonReady
                            val rect = bounds(button)
                            if (!button.isVisibleToUser || rect.isEmpty || !bounds(root).contains(rect)) {
                                if (!revealRequested && SystemClock.elapsedRealtime() < deadline) {
                                    check(button.performAction(AccessibilityNodeInfo.AccessibilityAction.ACTION_SHOW_ON_SCREEN.id)) {
                                        "owned grant revoke reveal was rejected"
                                    }
                                    revealRequested = true
                                }
                            } else {
                                verifyOwnedRecord()
                                if (SystemClock.elapsedRealtime() < deadline) {
                                    click(button, deadline = deadline)
                                    return // Exactly one click; outcome reads below never resend it.
                                }
                            }
                        }
                    }
                }
                val pause = deadline - SystemClock.elapsedRealtime()
                if (pause > 0) SystemClock.sleep(minOf(100L, pause))
            }
            error("owned grant revoke did not become actionable within its existing budget")
        } catch (failure: RuntimeException) {
            saveStaticControlFailureScreenshot()
            throw failure
        }
    }
    private fun awaitActivityPage() {
        val deadline = SystemClock.elapsedRealtime() + 15_000
        while (SystemClock.elapsedRealtime() < deadline) {
            val root = ui.rootInActiveWindow
            if (root?.packageName?.toString() == packageName) {
                val current = nodes(root)
                val destinations = current.filter { it.viewIdResourceName == "netpilot.nav.activity" }
                val pages = current.filter { it.viewIdResourceName == "netpilot.activity.records" }
                check(destinations.size <= 1 && pages.size <= 1) { "activity page identity is ambiguous" }
                if (destinations.singleOrNull()?.isSelected == true &&
                    pages.singleOrNull()?.isVisibleToUser == true) return
            }
            SystemClock.sleep(100)
        }
        error("activity destination did not expose selected navigation and a visible records page")
    }
    private fun auditedProfile(profileID: String, contentSHA: String): ProfileSummary {
        val current = catalog()
        val row = current.profilesList.single { it.id == profileID }
        check(row.contentSha256 == contentSHA)
        check(current.profilesList.count { it.sourceName == row.sourceName } == 1) { "UI name cannot uniquely bind the exact Core profile ID" }
        return row
    }
    private data class GrantUsageObservation(
        val stage: String,
        val elapsedRealtimeNanos: Long,
        val snapshot: AndroidControlV1UsageSnapshot,
    )
    private val grantReadDiagnosticSamples = mutableListOf<GrantUsageObservation>()
    /** Memory only during the original flow; snapshot reads AtomicReference, never Core or files. */
    private fun recordPassiveGrantUsage(stage: String) {
        runCatching {
            if (InstrumentationRegistry.getArguments().getString("netpilotGrantReadFailureDiagnostic") != "true") return
            if (grantReadDiagnosticSamples.size >= 6) return
            check(stage in setOf("before_page", "after_own_group_row", "before_first_preview",
                "after_first_preview_review", "scenario_catch", "before_cleanup"))
            val snapshot = AndroidControlV1UsageTracker.snapshot()
            grantReadDiagnosticSamples.add(GrantUsageObservation(stage, SystemClock.elapsedRealtimeNanos(), snapshot))
        } // Observability must not change an original assertion or failure.
    }
    /** Called only after the original try/catch has completed, before its unchanged cleanup. */
    private fun writePassiveGrantUsageEvidence(originalFailure: Throwable?) {
        val observedOperations = listOf(Operation.OPERATION_READ_ENHANCEMENT_GRANTS,
            Operation.OPERATION_READ_ENHANCEMENT_GRANT_CHOICES, Operation.OPERATION_PREVIEW_ENHANCEMENT_GRANT,
            Operation.OPERATION_GET_RUNTIME_CONFIG, Operation.OPERATION_GET_TUNNEL_STATUS,
            Operation.OPERATION_GET_HOST_SNAPSHOT)
        // Budget JSON-quoted UTF-8 bytes, including escaped control characters; avoid splitting a surrogate pair.
        fun bounded(value: String, maximumBytes: Int): String {
            var low = 0
            var high = minOf(value.length, maximumBytes)
            while (low < high) {
                val middle = (low + high + 1) / 2
                if (JSONObject.quote(value.substring(0, middle)).toByteArray(Charsets.UTF_8).size <= maximumBytes) low = middle
                else high = middle - 1
            }
            if (low > 0 && Character.isHighSurrogate(value[low - 1])) low--
            return value.substring(0, low)
        }
        val rows = JSONArray()
        grantReadDiagnosticSamples.take(6).forEach { sample ->
            val value = sample.snapshot
            fun counts(source: Map<Operation, Long>) = JSONArray(observedOperations.map { source[it] ?: 0L })
            val message = bounded(value.lastFailureMessage, 512)
            val violations = JSONArray()
            var violationsTruncated = value.lastFailureViolations.size > 2
            value.lastFailureViolations.entries.take(2).forEach { entry ->
                val key = bounded(entry.key, 128)
                val description = bounded(entry.value, 128)
                violationsTruncated = violationsTruncated || key != entry.key || description != entry.value
                violations.put(JSONObject().put("field", key).put("description", description))
            }
            rows.put(JSONObject().put("stage", sample.stage).put("elapsed_realtime_nanos", sample.elapsedRealtimeNanos)
                .put("negotiation_count", value.negotiationCount)
                .put("attempts", counts(value.attemptCounts)).put("executed", counts(value.operationCounts))
                .put("failures", counts(value.failureCounts))
                .put("last_failure_operation", value.lastFailureOperation?.name ?: JSONObject.NULL)
                .put("last_failure_code", value.lastFailureCode?.name ?: JSONObject.NULL)
                .put("last_failure_origin", value.lastFailureOrigin?.name ?: JSONObject.NULL)
                .put("last_failure_message", message).put("last_failure_message_truncated", message != value.lastFailureMessage)
                .put("last_failure_violations", violations).put("last_failure_violations_truncated", violationsTruncated))
        }
        val report = JSONObject().put("schema", "netpilot.owned-grant-flow-observation.v1")
            .put("run", token).put("diagnostic_only", true).put("formal_acceptance", false)
            .put("original_flow_failed", originalFailure != null)
            .put("original_failure_class", originalFailure?.javaClass?.name ?: JSONObject.NULL)
            .put("outcome_scope", "original try/catch only; later intent capture and cleanup may still fail")
            .put("operations", JSONArray(observedOperations.map { it.name }))
            .put("count_array_order", "operations").put("max_samples", 6).put("samples", rows)
            .put("observer_limit", "process-wide counters may include background work; last failure may be overwritten; no response or CAS correlation")
        val bytes = report.toString().toByteArray(Charsets.UTF_8)
        check(bytes.size <= 16 * 1024) { "passive grant evidence exceeded its private byte bound" }
        val flags = android.system.OsConstants.O_WRONLY or android.system.OsConstants.O_CREAT or android.system.OsConstants.O_EXCL
        FileOutputStream(Os.open(File(evidenceDirectory, "passive-grant-usage.json").path, flags, 0x180)).use {
            it.write(bytes); it.fd.sync()
        }
    }
    private fun clickOwnGroupRow(profileID: String, group: String, contentSHA: String, startedSession: TunnelSessionRef) {
        val deadline = SystemClock.elapsedRealtime() + 15_000
        try {
            check(group == "PreservedUi-$token") { "group is not owned by this exact run" }
            check(startedSession.opaqueId.isNotBlank() && startedSession.generation > 0) { "started session ref is unavailable" }
            fun budget() {
                check(SystemClock.elapsedRealtime() < deadline && !Thread.currentThread().isInterrupted) {
                    "original group row read and UI budget exhausted"
                }
            }
            val groupDescriptor = Regex(".+ · .* · [0-9]+ (有效成员|effective members)")
            fun publishedGroupShape(node: AccessibilityNodeInfo): Boolean {
                val lines = ownSemanticLines(node)
                return lines.size == 2 && group in lines &&
                    groupDescriptor.matches(lines.single { it != group })
            }
            fun ownGroupOptionsPublished(): Boolean {
                val root = ui.rootInActiveWindow ?: return false
                if (root.packageName?.toString() != packageName) return false
                val rows = nodes(root).filter { node ->
                    node.packageName?.toString() == packageName && node.windowId == root.windowId &&
                        node.isCheckable && node.isEnabled && publishedGroupShape(node)
                }
                check(rows.size <= 1) { "owned group readiness row is ambiguous; audit not started" }
                val row = rows.singleOrNull() ?: return false
                if (!row.refresh() || row.packageName?.toString() != packageName ||
                    !row.isCheckable || !row.isEnabled || !publishedGroupShape(row)) return false
                val active = ui.rootInActiveWindow ?: return false
                return active.packageName?.toString() == packageName && row.windowId == active.windowId
            }
            // Only read the current UI until Flutter has published this run's
            // option. No Core call, scroll, click or permission is issued here.
            // A real offscreen row is allowed: the final metadata-bound lookup
            // below still owns the existing safe reveal and visible click.
            while (true) {
                budget()
                if (ownGroupOptionsPublished()) break
                val remaining = deadline - SystemClock.elapsedRealtime()
                if (remaining > 0) SystemClock.sleep(minOf(100L, remaining))
            }
            budget()
            val c = core
            val runtime = TypedRuntimeTestClient(ctx)
            val host = ProductionControlV1ConnectedTestClient(ctx)
            fun auditRead(request: ExecuteRequest, prefix: String): ExecuteResponse {
                check(request.operationCase in setOf(ExecuteRequest.OperationCase.LIST_PROFILES,
                    ExecuteRequest.OperationCase.READ_ENHANCEMENT_GRANT_CHOICES)) { "group row audit is read-only" }
                budget()
                val envelope = c.readEnvelope(request, prefix)
                val remaining = deadline - SystemClock.elapsedRealtime()
                check(remaining > 0) { "original group row read and UI budget exhausted" }
                val bounded = envelope.toBuilder().setDeadlineUnixMs(
                    minOf(envelope.deadlineUnixMs, System.currentTimeMillis() + remaining)).build()
                val response = c.execute(bounded)
                budget()
                return response
            }
            fun readSource(): Pair<RuntimeConfigResponse, TunnelStatusResponse> {
                val catalog = auditRead(ExecuteRequest.newBuilder().setListProfiles(
                    ListProfilesRequest.newBuilder().setPageSize(256)).build(), "preserved-ui-group-profile-audit").listProfiles
                check(catalog.nextPageToken.isEmpty() && catalog.activeProfileId == profileID) { "owned group profile is not current" }
                val own = catalog.profilesList.single { it.id == profileID }
                check(own.contentSha256 == contentSHA && catalog.profilesList.count { it.sourceName == own.sourceName } == 1) {
                    "owned group profile content or UI binding changed"
                }
                val status = host.tunnelStatus()
                budget()
                val config = runtime.runtimeConfig(profileID, observationLimit = 1,
                    metricSampleLimit = 1, changeHistoryLimit = 1, absoluteDeadline = deadline)
                check(config.profileId == profileID) { "owned group configuration belongs to another profile" }
                budget()
                check(status.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING &&
                    status.lifecycle.profileId == profileID && status.lifecycle.session.hasSession() &&
                    status.lifecycle.session.session.ref == startedSession) { "owned group started session changed" }
                check(status.runtime.hasMonitor() && status.runtime.monitor.hasRouteAuthoritySource()) { "actual UI choice source unavailable" }
                check(status.runtime.monitor.routeAuthoritySource.profileId == profileID) { "owned group Host source changed" }
                return config to status
            }
            val initial = readSource()
            fun sameOwner(source: Pair<RuntimeConfigResponse, TunnelStatusResponse>) {
                check(source.first.configurationRevision == initial.first.configurationRevision &&
                    source.first.stateVersion.lineage == initial.first.stateVersion.lineage &&
                    source.second.runtime.monitor.routeAuthoritySource == initial.second.runtime.monitor.routeAuthoritySource) {
                    "owned group configuration or Host authority changed during read audit"
                }
            }
            var source = initial
            var choices: ReadEnhancementGrantChoicesResponse? = null
            for (attempt in 0..1) {
                budget()
                val config = source.first
                val authority = source.second.runtime.monitor.routeAuthoritySource
                val request = ExecuteRequest.newBuilder().setReadEnhancementGrantChoices(
                    ReadEnhancementGrantChoicesRequest.newBuilder().setProfileId(profileID)
                        .setExpectedStateVersion(config.stateVersion).setExpectedConfigurationRevision(config.configurationRevision)
                        .setExpectedArtifactSha256(authority.artifactSha256).setExpectedOwnerEpoch(authority.ownerEpoch)
                        .setKind(EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_GROUP).setOffset(0).setLimit(128)).build()
                try {
                    choices = auditRead(request, "preserved-ui-group-row-audit").readEnhancementGrantChoices
                    break
                } catch (failure: CoreControlV1StructuredAssertionError) {
                    val error = failure.structuredError
                    if (attempt != 0 || error.origin != ErrorOrigin.ERROR_ORIGIN_CORE || error.code !in setOf(
                        ErrorCode.ERROR_CODE_CONFLICT, ErrorCode.ERROR_CODE_FAILED_PRECONDITION, ErrorCode.ERROR_CODE_UNAVAILABLE)) throw failure
                    // One OP157 read-only retry, from fresh Core/Host facts.
                    // This never retries Review, Confirm, a mutation or a click.
                    val fresh = readSource()
                    runCatching {
                        val diagnostic = JSONObject().put("attempt", attempt + 1)
                            .put("error_code", error.code.name).put("error_origin", error.origin.name)
                            .put("expected_generation", config.stateVersion.generation)
                            .put("fresh_generation", fresh.first.stateVersion.generation)
                            .put("same_lineage", config.stateVersion.lineage == fresh.first.stateVersion.lineage)
                            .put("same_configuration", config.configurationRevision == fresh.first.configurationRevision)
                            .put("same_owner", authority == fresh.second.runtime.monitor.routeAuthoritySource)
                        ins.sendStatus(0, Bundle().apply {
                            putString("netpilot_preserved_ui_group_read_retry", diagnostic.toString())
                        })
                    } // Diagnostic failure cannot replace the original typed read outcome.
                    source = fresh
                    sameOwner(source)
                }
            }
            val actual = choices ?: error("owned group read audit produced no choices")
            check(actual.profileId == profileID && actual.configurationRevision == source.first.configurationRevision &&
                actual.nextOffset == actual.totalChoices) { "owned group choices owner or completeness differs" }
            val choice = actual.groupsList.single { it.name == group }
            // RawSelected remains exact display metadata from this real OP157
            // snapshot; it never becomes permission or execution authority.
            val variants = setOf(setOf(group, "${choice.kind} · ${choice.rawSelected} · ${choice.effectiveMemberCount} 有效成员"),
                setOf(group, "${choice.kind} · ${choice.rawSelected} · ${choice.effectiveMemberCount} effective members"))
            val row = awaitNode(packageName, deadline) { it.isCheckable && ownSemanticLines(it) in variants }
            sameOwner(readSource())
            budget()
            click(row, deadline = deadline)
        } catch (failure: Throwable) {
            saveStaticControlFailureScreenshot() // Includes typed Core AssertionError evidence; never replaces it.
            throw failure
        }
    }
    private fun clickProfileRow(profileID: String, contentSHA: String) {
        val expected = auditedProfile(profileID, contentSHA)
        val counts = setOf("${expected.nodeCount} 节点 · ${expected.proxyGroupCount} 代理组 · ${expected.ruleCount} 静态规则",
            "${expected.nodeCount} Nodes · ${expected.proxyGroupCount} Groups · ${expected.ruleCount} Static rules")
        val badges = if (expected.active) listOf("当前选择", "Selected") else listOf("编辑器已载入", "Loaded in editor")
        val variants = counts.flatMap { line ->
            val base = setOf(expected.sourceName, line)
            listOf(base) + badges.map { base + it }
        }.toSet()
        // Match only the row's own exact merged label and explicit selection
        // action; never aggregate a page or click its trailing actions menu.
        val row = awaitNode(packageName) { canClick(it) && ownSemanticLines(it) in variants }
        check(auditedProfile(profileID, contentSHA) == expected) { "profile owner changed while reading UI row" }
        click(row)
    }
    private fun back() { check(ui.performGlobalAction(AccessibilityService.GLOBAL_ACTION_BACK)) }
    private fun awaitFact(fact: () -> Boolean) {
        val end = SystemClock.elapsedRealtime() + 15_000
        while (SystemClock.elapsedRealtime() < end) { if (fact()) return; SystemClock.sleep(100) }
        error("actual receipt did not settle")
    }
    private data class StopObservation(val known: Boolean, val absent: Boolean, val evidence: JSONObject,
        val status: TunnelStatusResponse, val readFailure: Throwable?)
    private fun isResourceReadTransition(failure: Throwable?): Boolean =
        failure is IllegalStateException && failure.message in setOf(
            "VpnService resource mutation is still in flight",
            "VpnService resource snapshot raced a physical-resource mutation",
        ) && failure.stackTrace.any { frame ->
            frame.className == "app.netpilot.android.AndroidPlatformVpnServiceResourceController" &&
                (frame.methodName == "requireStableEvenRevision" || frame.methodName.startsWith("diagnosticSnapshot"))
        }
    private fun observeStop(): StopObservation {
        val status = ProductionControlV1ConnectedTestClient(ctx).tunnelStatus()
        val runtime = status.runtime
        val data = runCatching { AndroidVpnProcessController.dataPlaneEvidenceBundle()?.resources }
        val native = runCatching { AndroidVpnProcessController.nativeRuntimeResourceEvidence() }
        val worker = runCatching { AndroidNetpilotTunnelNativeWorker.state() }
        // OP214 has no runtimeMonitorActive field. Read the actual typed Service
        // source used by runtimeSnapshot, with the same exact Service identity
        // before/after. A successful no-Service observation proves its inactive
        // fallback; an absent protobuf monitor alone never proves inactivity.
        val serviceBefore = AndroidVpnProcessController.activeService
        val serviceStatus = runCatching { serviceBefore?.volatileProcessRuntimeStatus() }
        val serviceAfter = AndroidVpnProcessController.activeService
        val monitorActiveKnown = serviceStatus.isSuccess && serviceBefore === serviceAfter &&
            (serviceBefore == null || serviceStatus.getOrNull() != null)
        val monitorActive: Boolean? = if (!monitorActiveKnown) null else
            if (serviceBefore == null) false else serviceStatus.getOrNull()?.service?.runtimeMonitorActive
        val monitorStopped = monitorActiveKnown && monitorActive == false &&
            (if (runtime.hasMonitor()) runtime.monitor.connectionState == RuntimeMonitorConnectionState.RUNTIME_MONITOR_CONNECTION_STATE_STOPPED
            else serviceBefore == null && serviceAfter == null && serviceStatus.getOrNull() == null)
        val known = status.hasLifecycle() && status.hasRuntime() && runtime.hasHostRuntimeActive() &&
            runtime.hasIngressActive() && runtime.hasControlEndpointActive() && runtime.hasNativeOwnerConfirmed() &&
            monitorActiveKnown && data.isSuccess && native.isSuccess && worker.isSuccess
        val absent = known && status.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED &&
            !runtime.hostRuntimeActive && !runtime.ingressActive && !runtime.controlEndpointActive && !runtime.nativeOwnerConfirmed &&
            monitorStopped &&
            AndroidVpnProcessController.activeService == null && data.getOrNull() == null && native.getOrNull() == null &&
            worker.getOrNull()?.let { !it.operationActive && it.acceptedOperationCount.toLong() == 0L && !it.restartRequired } == true
        // The resource API explicitly rejects an in-flight/raced revision.
        // Keep these failed reads unknown, as in ExistingOwnerNativeTuple;
        // only this exact source may wait. Other API failures still escape.
        val dataTransition = isResourceReadTransition(data.exceptionOrNull())
        val nativeTransition = isResourceReadTransition(native.exceptionOrNull())
        val readFailure = data.exceptionOrNull()?.takeUnless { dataTransition } ?:
            native.exceptionOrNull()?.takeUnless { nativeTransition } ?:
            worker.exceptionOrNull() ?: serviceStatus.exceptionOrNull()
        val evidence = JSONObject().put("known", known).put("absent", absent)
            .put("runtime_booleans_present", runtime.hasHostRuntimeActive() && runtime.hasIngressActive() && runtime.hasControlEndpointActive())
            .put("native_owner_field_present", runtime.hasNativeOwnerConfirmed()).put("monitor_present", runtime.hasMonitor())
            .put("runtime_monitor_active_known", monitorActiveKnown).put("runtime_monitor_active", monitorActive ?: JSONObject.NULL)
            .put("monitor_stopped_from_actual_source", monitorStopped)
            .put("data_plane_resources_known", data.isSuccess).put("native_resources_known", native.isSuccess)
            .put("worker_known", worker.isSuccess).put("full_native_resource_gate_accepted", false)
            .put("lifecycle_present", status.hasLifecycle())
            .put("lifecycle_state", if (status.hasLifecycle()) status.lifecycle.state.name else JSONObject.NULL)
            .put("host_runtime_active", if (runtime.hasHostRuntimeActive()) runtime.hostRuntimeActive else JSONObject.NULL)
            .put("ingress_active", if (runtime.hasIngressActive()) runtime.ingressActive else JSONObject.NULL)
            .put("control_endpoint_active", if (runtime.hasControlEndpointActive()) runtime.controlEndpointActive else JSONObject.NULL)
            .put("native_owner_confirmed", if (runtime.hasNativeOwnerConfirmed()) runtime.nativeOwnerConfirmed else JSONObject.NULL)
            .put("monitor_connection_state", if (runtime.hasMonitor()) runtime.monitor.connectionState.name else JSONObject.NULL)
            .put("service_before_present", serviceBefore != null).put("service_after_present", serviceAfter != null)
            .put("service_identity_stable", serviceBefore === serviceAfter)
            .put("data_plane_resources_present", if (data.isSuccess) data.getOrNull() != null else JSONObject.NULL)
            .put("native_resources_present", if (native.isSuccess) native.getOrNull() != null else JSONObject.NULL)
            .put("worker_operation_active", worker.getOrNull()?.operationActive ?: JSONObject.NULL)
            .put("worker_accepted_operation_count", worker.getOrNull()?.acceptedOperationCount ?: JSONObject.NULL)
            .put("worker_cancelling", worker.getOrNull()?.cancelling ?: JSONObject.NULL)
            .put("worker_restart_required", worker.getOrNull()?.restartRequired ?: JSONObject.NULL)
            .put("worker_shutdown", worker.getOrNull()?.shutdown ?: JSONObject.NULL)
            .put("data_plane_resources_transition", dataTransition).put("native_resources_transition", nativeTransition)
            .put("lifecycle_profile_id_sha256", status.lifecycle.profileId.takeIf { it.isNotBlank() }
                ?.let { hash(it.toByteArray(Charsets.UTF_8)) } ?: JSONObject.NULL)
            .put("session_opaque_id_sha256", status.lifecycle.session.takeIf { it.hasSession() }?.session?.ref?.opaqueId
                ?.takeIf { it.isNotBlank() }?.let { hash(it.toByteArray(Charsets.UTF_8)) } ?: JSONObject.NULL)
            .put("session_generation", status.lifecycle.session.takeIf { it.hasSession() }?.session?.ref?.generation ?: JSONObject.NULL)
            .put("read_api_failed", readFailure != null)
        return StopObservation(known, absent, evidence, status, readFailure)
    }
    private fun awaitStoppedResources(end: Long = SystemClock.elapsedRealtime() + 15_000,
        assertOwner: (StopObservation) -> Unit = {}): StopObservation {
        var unknownReported = false
        var latest: StopObservation? = null
        while (SystemClock.elapsedRealtime() < end) {
            // No command, click, owner adoption or deadline reset on this lane.
            // A typed unknown is not absence. API exceptions remain failures.
            val observed = observeStop()
            assertOwner(observed)
            latest = observed
            observed.readFailure?.let { throw it }
            if (!observed.known && !unknownReported) {
                ins.sendStatus(0, Bundle().apply {
                    putString("netpilot_preserved_ui_stop_wait_first_unknown", observed.evidence.toString())
                })
                unknownReported = true
            }
            if (SystemClock.elapsedRealtime() < end && observed.known && observed.absent) {
                ins.sendStatus(0, Bundle().apply {
                    putString("netpilot_preserved_ui_stop_wait_final", observed.evidence.toString())
                })
                return observed
            }
            val remaining = end - SystemClock.elapsedRealtime()
            if (remaining > 0) SystemClock.sleep(minOf(100L, remaining))
        }
        latest?.let { observed -> ins.sendStatus(0, Bundle().apply {
            putString("netpilot_preserved_ui_stop_wait_final", observed.evidence.toString())
        }) }
        error("actual stopped resource/owner/monitor receipt did not settle within its original budget")
    }
    private fun stopState(): Boolean = observeStop().let {
        check(it.known) { "stopped resource/owner/monitor observation unknown; no absence claim" }; it.absent
    }
    private data class UiStartObservation(val fence: OwnedUiStartAdmissionFence, val prior: Set<String>)
    private fun uiRepository() = checkNotNull(AndroidNetpilotPlatformStateProcessRuntime.acquiredOrNull()).repository
    private fun hostWitness(snapshot: AndroidPlatformHostSnapshotProjection) =
        AndroidControlV1HostCommandProtoMapper.hostStateVersion(snapshot.control.hostStateVersion)
    private fun actualRef(record: AndroidHostCommandRecord, snapshot: AndroidPlatformHostSnapshotProjection) =
        AndroidControlV1HostCommandProtoMapper.receipt(record, snapshot.control.hostStateVersion, System.currentTimeMillis(), false).ref
    private fun actualPayloadVersion(raw: String): HostStateVersion {
        val value = JSONObject(raw).getJSONObject("expected_host_state_version")
        check(value.keys().asSequence().toSet() == setOf("lineage", "generation"))
        return HostStateVersion.newBuilder().setLineage(value.getString("lineage"))
            .setGeneration(java.lang.Long.parseUnsignedLong(value.get("generation").toString())).build()
    }
    private fun recordedCommandIDs(manifest: JSONObject, key: String): Set<String> =
        manifest.getJSONArray(key).let { values -> (0 until values.length()).map { values.getString(it) }.toSet().also {
            check(it.size == values.length()) { "duplicate recorded Host command identity" }
        } }
    private fun actualStartRows(snapshot: AndroidPlatformHostSnapshotProjection, prior: Set<String>) = snapshot.commands
        .filter { it.ref.operation == AndroidHostCommandOperation.StartTunnel && it.ref.logicalID !in prior }.map { row ->
            val payload = JSONObject(row.canonicalPayload)
            ObservedUiStartAdmission(actualRef(row, snapshot), row.canonicalPayload, actualPayloadVersion(row.canonicalPayload),
                payload.getBoolean("smart_routing"), if (payload.has("expected_routing_policy_sha256"))
                    payload.getString("expected_routing_policy_sha256") else null)
        }
    private fun actualStopRows(snapshot: AndroidPlatformHostSnapshotProjection, prior: Set<String>) = snapshot.commands
        .filter { it.ref.operation == AndroidHostCommandOperation.StopTunnel && it.ref.logicalID !in prior }.map { row ->
            ObservedUiStopAdmission(actualRef(row, snapshot), row.canonicalPayload, actualPayloadVersion(row.canonicalPayload))
        }
    private fun queryOriginalHost(ref: MutationRef): HostCommandReceipt =
        AndroidRepositoryControlV1HostCommandQueries(uiRepository()).query(QueryHostCommandRequest.newBuilder().setRef(ref).build())
            .also { check(it.hasCommand() && it.command.hasRef() && it.command.ref == ref) }.command
    private fun b64(value: com.google.protobuf.MessageLite) = Base64.encodeToString(value.toByteArray(), Base64.NO_WRAP)
    private fun uiHostCursor(cursor: AndroidTunnelSessionCursor) = TunnelSessionCursor.newBuilder()
        .setRef(TunnelSessionRef.newBuilder().setOpaqueId(cursor.ref.token).setGeneration(cursor.ref.generation))
        .setRevision(cursor.revision).setUpdatedUnixMs(cursor.updatedUnixMs).build()
    private fun ownerJson(owner: AndroidTunnelArtifactOwner) = JSONObject().put("cursor", b64(uiHostCursor(owner.sessionCursor)))
        .put("contentSha256", owner.artifact.sha256).put("contentBytes", owner.artifact.sizeBytes)
        .put("coreLineage", owner.artifact.sourceStateVersion.lineage).put("coreGeneration", owner.artifact.sourceStateVersion.generation)
        .put("smartRouting", owner.artifact.smartRouting)
    private fun originalOwner(manifest: JSONObject): AndroidTunnelArtifactOwner {
        val value = manifest.getJSONObject("ownedUiStartMaterialization")
        val cursor = TunnelSessionCursor.parseFrom(Base64.decode(value.getString("cursor"), Base64.NO_WRAP))
        return AndroidTunnelArtifactOwner(AndroidTunnelSessionCursor(AndroidTunnelSessionRef(cursor.ref.opaqueId, cursor.ref.generation),
            cursor.revision, cursor.updatedUnixMs), AndroidTunnelArtifactDescriptor(
            AndroidTunnelArtifactContentIdentity(value.getString("contentSha256"), value.getLong("contentBytes")),
            AndroidTunnelArtifactProvenance(AndroidCoreStateVersion(value.getString("coreLineage"), value.getLong("coreGeneration")),
                value.getBoolean("smartRouting"))))
    }
    private fun beginActualUiStart(profile: String, manifest: JSONObject): UiStartObservation {
        val stopped = observeStop()
        stopped.readFailure?.let { throw it }
        check(stopped.known && stopped.absent) { "real UI Start requires a fresh stopped baseline" }
        check(!targetIntentSnapshot().hasIntent()) { "pending operation changed before UI Start" }
        val snapshot = uiRepository().hostSnapshotProjection()
        val prior = snapshot.commands.map { it.ref.logicalID }.toSet()
        manifest.put("originalUiStartBaselineStatus", b64(stopped.status)).put("originalUiStartPriorCommandIds", JSONArray(prior.sorted()))
            .put("uiStartClickAttempted", true); save(manifest)
        return UiStartObservation(OwnedUiStartAdmissionFence(profile, stopped.status, prior), prior)
    }
    private fun saveActualUiStart(row: ObservedUiStartAdmission, terminal: HostCommandReceipt, running: TunnelStatusResponse,
        manifest: JSONObject) {
        val authority = uiRepository().snapshotAuthority()
        val applied = checkNotNull(authority.host.artifactLifecycle.applied)
        val native = checkNotNull(AndroidVpnProcessController.dataPlaneEvidenceBundle()?.resources?.declaredOwner)
        check(applied == native && uiHostCursor(applied.sessionCursor) == terminal.tunnelSession &&
            running.lifecycle.artifactApply.appliedArtifact.configSha256 == applied.artifact.sha256)
        manifest.put("ownedUiStartAdmission", JSONObject().put("origin", "actual-ui-host-durable-admission")
            .put("reference", b64(row.reference)).put("canonicalPayload", row.canonicalPayload)
            .put("expectedHostStateVersion", b64(row.expectedHostStateVersion)).put("smartRouting", row.smartRouting))
            .put("ownedUiStartTerminal", b64(terminal)).put("ownedUiStartMaterialization", ownerJson(applied))
            .put("ownedRunningStatus", b64(running)); save(manifest)
    }
    private fun originalUiStart(manifest: JSONObject): Pair<HostCommandReceipt, TunnelStatusResponse> {
        val original = HostCommandReceipt.parseFrom(Base64.decode(manifest.getString("ownedUiStartTerminal"), Base64.NO_WRAP))
        val running = TunnelStatusResponse.parseFrom(Base64.decode(manifest.getString("ownedRunningStatus"), Base64.NO_WRAP))
        val admission = manifest.getJSONObject("ownedUiStartAdmission")
        check(admission.getString("origin") == "actual-ui-host-durable-admission")
        check(MutationRef.parseFrom(Base64.decode(admission.getString("reference"), Base64.NO_WRAP)) == original.ref)
        val snapshot = uiRepository().hostSnapshotProjection()
        val row = snapshot.commands.single { it.ref.logicalID == original.ref.logicalId }
        check(actualRef(row, snapshot) == original.ref && row.canonicalPayload == admission.getString("canonicalPayload"))
        val stopped = TunnelStatusResponse.parseFrom(Base64.decode(manifest.getString("originalUiStartBaselineStatus"), Base64.NO_WRAP))
        val fence = OwnedUiStartAdmissionFence(manifest.getString("ownedProfile"), stopped,
            recordedCommandIDs(manifest, "originalUiStartPriorCommandIds"))
        check(fence.observe(actualStartRows(snapshot, recordedCommandIDs(manifest, "originalUiStartPriorCommandIds")), hostWitness(snapshot)) == original.ref)
        val queried = queryOriginalHost(original.ref)
        check(queried.state == MutationState.MUTATION_STATE_COMMITTED && queried.phase == HostCommandPhase.HOST_COMMAND_PHASE_SETTLED &&
            !queried.hasTerminalError() && queried.tunnelSession == original.tunnelSession &&
            queried.terminalUnixMs == original.terminalUnixMs && queried.updatedUnixMs == original.updatedUnixMs &&
            queried.hostStateVersion.lineage == original.hostStateVersion.lineage &&
            queried.hostStateVersion.generation >= original.hostStateVersion.generation) { "original UI Start terminal identity is no longer proven" }
        OwnedUiStartAdmissionFence.requireOwned(original, running, running)
        return original to running
    }
    private fun requireActualOriginalRunning(manifest: JSONObject, current: TunnelStatusResponse) {
        val (terminal, running) = originalUiStart(manifest)
        OwnedUiStartAdmissionFence.requireOwned(terminal, running, current)
        val owner = originalOwner(manifest)
        check(uiHostCursor(owner.sessionCursor) == terminal.tunnelSession &&
            uiRepository().snapshotAuthority().host.artifactLifecycle.applied == owner &&
            AndroidVpnProcessController.dataPlaneEvidenceBundle()?.resources?.declaredOwner == owner) {
            "actual applied/native owner no longer belongs to the original UI Start"
        }
    }
    private fun requireStoppedSuccessor(observed: StopObservation, successor: TunnelSessionCursor, terminal: HostCommandReceipt) {
        observed.readFailure?.let { throw it }
        val status = observed.status
        check(status.hasLifecycle() && status.lifecycle.hasHostStateVersion() && status.lifecycle.session.hasSession() &&
            status.lifecycle.session.session == successor && status.lifecycle.hostStateVersion.lineage == terminal.hostStateVersion.lineage &&
            status.lifecycle.hostStateVersion.generation >= terminal.hostStateVersion.generation) {
            "stopped observation belongs to another or unproven successor"
        }
    }
    private fun awaitActualUiStop(manifest: JSONObject, prefix: String, expected: TunnelStatusResponse): StopObservation {
        val end = SystemClock.elapsedRealtime() + 15_000 // Admission/query/resources share the original one wait.
        val prior = recordedCommandIDs(manifest, prefix + "PriorCommandIds")
        val fence = OwnedUiStopAdmissionFence(expected, prior)
        while (SystemClock.elapsedRealtime() < end) {
            val snapshot = uiRepository().hostSnapshotProjection()
            val rows = actualStopRows(snapshot, prior)
            val ref = fence.observe(rows, hostWitness(snapshot))
            if (ref != null) {
                val terminal = queryOriginalHost(ref)
                check(terminal.state in setOf(MutationState.MUTATION_STATE_RESERVED, MutationState.MUTATION_STATE_RUNNING,
                    MutationState.MUTATION_STATE_COMMITTED)) { "original Stop is unknown/rejected/expired; no replacement Stop" }
                if (terminal.state == MutationState.MUTATION_STATE_COMMITTED && terminal.phase == HostCommandPhase.HOST_COMMAND_PHASE_SETTLED) {
                    fence.requireTerminal(terminal)
                    val row = rows.single { it.reference == ref }
                    val successor = OwnedStopAuthorityProof.confirm(expected, originalOwner(manifest), terminal, uiRepository().snapshotAuthority())
                    manifest.put(prefix + "Admission", JSONObject().put("origin", "actual-ui-host-durable-admission")
                        .put("reference", b64(ref)).put("canonicalPayload", row.canonicalPayload)
                        .put("expectedHostStateVersion", b64(row.expectedHostStateVersion)))
                        .put(prefix + "Terminal", b64(terminal)).put("lastOwnedStopExpectedStatus", b64(expected))
                        .put("lastOwnedStopTerminal", b64(terminal)).put("lastOwnedStoppedCursor", b64(successor)); save(manifest)
                    return awaitStoppedResources(end) { requireStoppedSuccessor(it, successor, terminal) }
                }
            }
            SystemClock.sleep(minOf(100L, (end - SystemClock.elapsedRealtime()).coerceAtLeast(0L)))
        }
        error("original UI Stop receipt/resources not proven within its original budget; reads only")
    }
    private fun recordedStopped(manifest: JSONObject): StopObservation {
        check(!targetIntentSnapshot().hasIntent()) { "pending operation changed; do not clean up its source" }
        originalUiStart(manifest) // Original UI Start must remain independently recoverable.
        val expected = TunnelStatusResponse.parseFrom(Base64.decode(manifest.getString("lastOwnedStopExpectedStatus"), Base64.NO_WRAP))
        val saved = HostCommandReceipt.parseFrom(Base64.decode(manifest.getString("lastOwnedStopTerminal"), Base64.NO_WRAP))
        val terminal = queryOriginalHost(saved.ref)
        check(terminal.state == MutationState.MUTATION_STATE_COMMITTED && terminal.phase == HostCommandPhase.HOST_COMMAND_PHASE_SETTLED &&
            terminal.ref == saved.ref && terminal.tunnelSession == saved.tunnelSession && terminal.terminalUnixMs == saved.terminalUnixMs &&
            terminal.updatedUnixMs == saved.updatedUnixMs && !terminal.hasTerminalError())
        val successor = OwnedStopAuthorityProof.confirm(expected, originalOwner(manifest), terminal, uiRepository().snapshotAuthority())
        check(successor == TunnelSessionCursor.parseFrom(Base64.decode(manifest.getString("lastOwnedStoppedCursor"), Base64.NO_WRAP)))
        return awaitStoppedResources { requireStoppedSuccessor(it, successor, terminal) }
    }

    private fun awaitActualRunningOrVpnConsent(ownedProfileID: String, original: UiStartObservation,
        manifest: JSONObject): TunnelStatusResponse {
        val end = SystemClock.elapsedRealtime() + 15_000
        var consentClicked = false
        while (SystemClock.elapsedRealtime() < end) {
            val snapshot = uiRepository().hostSnapshotProjection()
            val rows = actualStartRows(snapshot, original.prior)
            val ref = original.fence.observe(rows, hostWitness(snapshot))
            // Only query the reference admitted by actual UI. No Start/request/ref is created here.
            val receipt = ref?.let(::queryOriginalHost)
            val status = ProductionControlV1ConnectedTestClient(ctx).tunnelStatus()
            val allocated = receipt?.let { original.fence.requireReceipt(it, status, false) } == true
            if (allocated && receipt!!.state == MutationState.MUTATION_STATE_COMMITTED &&
                receipt.phase == HostCommandPhase.HOST_COMMAND_PHASE_SETTLED &&
                status.hasLifecycle() && status.hasRuntime() &&
                status.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING &&
                status.lifecycle.artifactApply.state == TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_APPLIED &&
                status.runtime.hasHostRuntimeActive() && status.runtime.hostRuntimeActive &&
                status.runtime.hasIngressActive() && status.runtime.ingressActive &&
                status.runtime.hasControlEndpointActive() && status.runtime.controlEndpointActive &&
                status.runtime.hasNativeOwnerConfirmed() && status.runtime.nativeOwnerConfirmed &&
                status.runtime.hasMonitor() && status.runtime.monitor.hasRouteAuthoritySource()) {
                check(SystemClock.elapsedRealtime() < end)
                check(original.fence.requireReceipt(receipt, status, true))
                saveActualUiStart(rows.single { it.reference == ref }, receipt, status, manifest)
                return status
            }
            val root = ui.rootInActiveWindow
            val owner = root?.packageName?.toString()
            if (owner in setOf("com.android.vpndialogs", "com.android.systemui")) {
                if (allocated) {
                    check(status.hasLifecycle() && status.lifecycle.profileId == ownedProfileID &&
                        status.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_AWAITING_AUTHORIZATION &&
                        status.lifecycle.session.hasSession()) { "VPN consent lacks the actual UI admission cursor" }
                    val consentPackage = android.net.VpnService.prepare(ctx)?.resolveActivity(ctx.packageManager)?.packageName
                    check(consentPackage == owner) { "foreground dialog is not the actual prepared VPN consent Activity" }
                    val buttons = nodes(requireNotNull(root)).filter {
                        it.viewIdResourceName == "android:id/button1" && it.isEnabled && it.isClickable
                    }
                    check(buttons.size <= 1) { "VPN consent dialog is ambiguous" }
                    if (buttons.size == 1 && !consentClicked) {
                        check(SystemClock.elapsedRealtime() < end)
                        click(buttons.single(), checkNotNull(owner)); consentClicked = true
                        ins.sendStatus(0, Bundle().apply { putString("netpilot_preserved_ui_vpn_consent", "actual_system_dialog_clicked") })
                    }
                } // An unallocated/unknown admission only permits reads, never consent for a fresh owner.
            } else check(owner == null || owner == packageName) {
                "unexpected foreground dialog; do not grant unrelated permission"
            }
            SystemClock.sleep(minOf(100L, (end - SystemClock.elapsedRealtime()).coerceAtLeast(0L)))
        }
        error("original UI Start/consent did not reach its actual terminal within the original budget")
    }
    // DocumentsUI selectors/flows mirror FullPhysicalFlutterUiJourneyInstrumentedTest:
    // API 29 Downloads navigation; later APIs exact search + retention/key fallback;
    // android:id/title -> dir_list/item_root binding and a tap derived from that audited row.
    private val documentsUiPackages = setOf("com.android.documentsui", "com.google.android.documentsui")
    private val documentsUiTimeoutMs = 180_000L

    private fun picker(document: FullPhysicalUiPublishedDocument) {
        val deadline = SystemClock.elapsedRealtime() + documentsUiTimeoutMs
        var owner = ""
        while (SystemClock.elapsedRealtime() < deadline) {
            val current = ui.rootInActiveWindow?.packageName?.toString().orEmpty()
            if (current in documentsUiPackages) { owner = current; break }
            check(current.isEmpty() || current == packageName) {
                "unsupported OEM picker: extend audited selector, never fake callback"
            }
            SystemClock.sleep(100)
        }
        check(owner in documentsUiPackages) { "audited DocumentsUI picker did not open" }
        if (android.os.Build.VERSION.SDK_INT == android.os.Build.VERSION_CODES.Q) {
            openDocumentsUiDownloads(owner)
        } else {
            enterDocumentsUiSearch(owner, document.displayName)
        }
        awaitDocumentsUi(owner) { root ->
            val rows = nodes(root).filter { node ->
                node.viewIdResourceName == "android:id/title" &&
                    node.text?.toString() == document.displayName &&
                    documentsUiAncestor(node.parent) {
                        it.viewIdResourceName == "$owner:id/dir_list"
                    } != null
            }.mapNotNull { title ->
                documentsUiAncestor(title) { it.viewIdResourceName == "$owner:id/item_root" }
                    ?.takeIf { it.isEnabled && it.isFocusable }
            }.distinct()
            check(rows.size <= 1) { "DocumentsUI exposed multiple exact private YAML rows" }
            val row = rows.singleOrNull()
            if (row == null) {
                nodes(root).firstOrNull { node ->
                    node.isScrollable && node.actionList.any {
                        it.id == AccessibilityNodeInfo.ACTION_SCROLL_FORWARD
                    }
                }?.performAction(AccessibilityNodeInfo.ACTION_SCROLL_FORWARD)
                null
            } else {
                tapDocumentsUiRow(owner, root, row)
                true
            }
        }
        val returnDeadline = SystemClock.elapsedRealtime() + documentsUiTimeoutMs
        while (SystemClock.elapsedRealtime() < returnDeadline) {
            val current = ui.rootInActiveWindow?.packageName?.toString().orEmpty()
            if (current == packageName) return
            check(current.isEmpty() || current == owner) { "unexpected package after DocumentsUI selection" }
            SystemClock.sleep(100)
        }
        error("DocumentsUI did not return to NetPilot import preview")
    }

    private fun <T : Any> awaitDocumentsUi(
        owner: String,
        find: (AccessibilityNodeInfo) -> T?,
    ): T {
        check(owner in documentsUiPackages)
        val deadline = SystemClock.elapsedRealtime() + documentsUiTimeoutMs
        while (SystemClock.elapsedRealtime() < deadline) {
            ui.rootInActiveWindow?.let { root ->
                check(root.packageName?.toString() == owner) { "DocumentsUI owner changed during audited picker operation" }
                find(root)?.let { return it }
            }
            SystemClock.sleep(100)
        }
        error("DocumentsUI did not expose the required audited picker control")
    }

    private fun documentsUiOne(
        root: AccessibilityNodeInfo,
        matches: (AccessibilityNodeInfo) -> Boolean,
    ): AccessibilityNodeInfo? = nodes(root).filter(matches).also {
        check(it.size <= 1) { "DocumentsUI exposed ambiguous audited picker controls" }
    }.singleOrNull()

    private fun documentsUiAncestor(
        node: AccessibilityNodeInfo?,
        matches: (AccessibilityNodeInfo) -> Boolean,
    ): AccessibilityNodeInfo? {
        var current = node
        repeat(8) {
            val candidate = current ?: return null
            if (matches(candidate)) return candidate
            current = candidate.parent
        }
        return null
    }

    private fun openDocumentsUiDownloads(owner: String) {
        awaitDocumentsUi(owner) { root ->
            documentsUiOne(root) {
                it.className?.toString() == "android.widget.ImageButton" &&
                    it.contentDescription?.toString() in setOf("Show roots", "显示根目录")
            }?.let { button ->
                check(canClick(button)) { "DocumentsUI roots button is not enabled/clickable" }
                click(button, owner)
                true
            }
        }
        awaitDocumentsUi(owner) { root ->
            documentsUiOne(root) { it.viewIdResourceName == "$owner:id/roots_list" }?.let { roots ->
                val rows = nodes(roots).filter {
                    it.viewIdResourceName == "android:id/title" &&
                        it.text?.toString() in setOf("Downloads", "下载内容")
                }.mapNotNull { documentsUiAncestor(it, ::canClick) }.distinct()
                check(rows.size <= 1) { "DocumentsUI exposed multiple Downloads roots" }
                rows.singleOrNull()?.let { row -> click(row, owner); true }
            }
        }
        awaitDocumentsUi(owner) { root ->
            val all = nodes(root)
            val rootsVisible = all.any { it.viewIdResourceName == "$owner:id/roots_list" }
            val headingCount = all.count {
                it.text?.toString() in setOf("Downloads", "下载内容") &&
                    it.viewIdResourceName.isNullOrBlank() &&
                    it.className?.toString() == "android.widget.TextView" && !it.isClickable
            }
            check(headingCount <= 1) { "DocumentsUI Downloads heading became ambiguous" }
            true.takeIf { !rootsVisible && headingCount == 1 }
        }
    }

    private fun enterDocumentsUiSearch(owner: String, displayName: String) {
        val button = awaitDocumentsUi(owner) { root ->
            documentsUiOne(root) { it.viewIdResourceName == "$owner:id/option_menu_search" }
        }
        check(canClick(button) && button.contentDescription?.toString() in setOf("Search", "SEARCH", "搜索")) {
            "DocumentsUI search button action/label drifted"
        }
        click(button, owner)
        val fieldID = "$owner:id/search_src_text"
        val field = awaitDocumentsUi(owner) { root ->
            documentsUiOne(root) { it.viewIdResourceName == fieldID }
        }
        check(field.packageName?.toString() == owner && field.className?.toString() == "android.widget.EditText" &&
            field.isEditable && field.isEnabled && field.isFocusable &&
            field.actionList.any { it.id == AccessibilityNodeInfo.ACTION_SET_TEXT }) {
            "DocumentsUI exact search field action/class drifted"
        }
        check(ui.rootInActiveWindow?.packageName?.toString() == owner)
        check(field.performAction(AccessibilityNodeInfo.ACTION_SET_TEXT, Bundle().apply {
            putCharSequence(AccessibilityNodeInfo.ACTION_ARGUMENT_SET_TEXT_CHARSEQUENCE, displayName)
        })) { "DocumentsUI search field rejected exact filename ACTION_SET_TEXT" }
        if (documentsUiSearchText(owner, fieldID, displayName, 2_000L) != displayName) {
            // Same restricted generated-filename fallback as the existing full UI harness.
            check(Regex("[a-z0-9][a-z0-9.-]{1,80}").matches(displayName)) {
                "DocumentsUI key fallback rejected an unsafe generated filename"
            }
            check(field.isFocused || field.performAction(AccessibilityNodeInfo.ACTION_FOCUS)) {
                "DocumentsUI exact search field rejected ACTION_FOCUS"
            }
            documentsUiShell(owner, "input text $displayName")
            check(documentsUiSearchText(owner, fieldID, displayName, documentsUiTimeoutMs) == displayName) {
                "DocumentsUI did not retain the exact key-injected filename search"
            }
        }
    }

    private fun documentsUiSearchText(owner: String, fieldID: String, expected: String, timeoutMs: Long): String {
        val deadline = SystemClock.elapsedRealtime() + timeoutMs
        var lastText = ""
        while (SystemClock.elapsedRealtime() < deadline) {
            ui.rootInActiveWindow?.let { root ->
                check(root.packageName?.toString() == owner) { "DocumentsUI owner changed while verifying search text" }
                documentsUiOne(root) { it.viewIdResourceName == fieldID }?.let { field ->
                    lastText = field.text?.toString().orEmpty()
                    if (lastText == expected) return lastText
                }
            }
            SystemClock.sleep(100)
        }
        return lastText
    }

    private fun tapDocumentsUiRow(owner: String, root: AccessibilityNodeInfo, row: AccessibilityNodeInfo) {
        check(owner in documentsUiPackages && root.packageName?.toString() == owner &&
            row.packageName?.toString() == owner && ui.rootInActiveWindow?.packageName?.toString() == owner)
        val rootBounds = android.graphics.Rect().also(root::getBoundsInScreen)
        val rowBounds = android.graphics.Rect().also(row::getBoundsInScreen)
        val x = rowBounds.centerX()
        val y = rowBounds.centerY()
        check(rowBounds.width() > 0 && rowBounds.height() > 0 && rootBounds.contains(x, y)) {
            "DocumentsUI exact private YAML row is outside the audited active window"
        }
        // The coordinates come only from the exact title-bound item_root above, never a guessed location.
        documentsUiShell(owner, "input tap $x $y")
    }

    private fun documentsUiShell(owner: String, command: String) {
        check(owner in documentsUiPackages && ui.rootInActiveWindow?.packageName?.toString() == owner)
        val output = android.os.ParcelFileDescriptor.AutoCloseInputStream(ui.executeShellCommand(command)).use { input ->
            val bytes = ByteArray(16 * 1024 + 1)
            var used = 0
            while (used < bytes.size) {
                val count = input.read(bytes, used, bytes.size - used)
                if (count < 0) break
                check(count > 0)
                used += count
            }
            check(used <= 16 * 1024) { "DocumentsUI shell response exceeded its bound" }
            String(bytes, 0, used, Charsets.UTF_8)
        }
        check(!output.contains("Error:")) { "DocumentsUI exact input command failed" }
    }
    private fun importViaUi(document: FullPhysicalUiPublishedDocument, confirm: Boolean) {
        id("netpilot.nav.profiles"); id("netpilot.config.sources"); id("netpilot.config.pick_profile_file")
        picker(document)
        id(if (confirm) "netpilot.import_preview.confirm" else "netpilot.import_preview.cancel")
    }
    @Test fun inspectStaticUiControlReadOnly() {
        val arguments = InstrumentationRegistry.getArguments()
        assumeTrue(arguments.getString("netpilotPreservedUiStaticControlDiagnostics") == "true")
        val identifier = arguments.getString("netpilotPreservedUiStaticControlId") ?: "netpilot.config.sources"
        require(identifier in staticControlIdentifiers) { "UI identifier is outside the static audited set" }
        val navigateConfig = arguments.getString("netpilotPreservedUiStaticControlNavigateConfig") == "true"
        // Default diagnostics only restore the application. The separate
        // opt-in permits exactly the existing configuration-page navigation;
        // reading the target never scrolls, clicks, or creates owned data.
        enableUi()
        val deadline = SystemClock.elapsedRealtime() + 15_000
        if (navigateConfig) id("netpilot.nav.profiles")
        var matches: List<StaticControlNode>
        do {
            val root = ui.rootInActiveWindow ?: error("static diagnostic root unavailable")
            check(root.packageName?.toString() == packageName) { "static diagnostic foreground owner changed" }
            matches = staticControlNodes(root).filter { it.node.viewIdResourceName == identifier }
            if (matches.isNotEmpty() || SystemClock.elapsedRealtime() >= deadline) break
            SystemClock.sleep(100)
        } while (SystemClock.elapsedRealtime() < deadline)
        val report = JSONObject().put("schema", "netpilot-static-control-diagnostics-v1")
            .put("identifier", identifier).put("didNavigateConfig", navigateConfig)
            .put("matchCount", matches.size)
            .put("matches", JSONArray().apply {
                matches.forEach { match ->
                    val branch = staticControlNodes(match.node)
                    put(JSONObject().put("rootDepth", match.depth)
                        .put("clickActionCount", branch.count { canClick(it.node) })
                        .put("nodes", JSONArray().apply {
                            branch.forEachIndexed { index, entry ->
                                val node = entry.node
                                put(JSONObject().put("index", index).put("parentIndex", entry.parentIndex)
                                    .put("depth", entry.depth).put("enabled", node.isEnabled)
                                    .put("clickable", node.isClickable)
                                    .put("actionClick", node.actionList.any { it.id == AccessibilityNodeInfo.ACTION_CLICK })
                                    .put("visible", node.isVisibleToUser))
                            }
                        }))
                }
            })
        check(ui.rootInActiveWindow?.packageName?.toString() == packageName) { "static diagnostic foreground owner changed" }
        ins.sendStatus(0, Bundle().apply {
            putString("netpilot_preserved_ui_static_control_diagnostics", report.toString())
        })
    }
    @Test fun proveStoppedOwnerAndEmptyPendingSlotBeforePrivateCapture() {
        assumeTrue(InstrumentationRegistry.getArguments().getString("netpilotPreservedUiPreflight") == "true")
        AndroidNetpilotCoreRuntime.ensureInitialized(ctx); NetpilotRuntime.setup(ctx)
        val observed = observeStop()
        ins.sendStatus(0, Bundle().apply {
            putString("netpilot_preserved_ui_preflight_observation", observed.evidence.toString())
        })
        check(observed.known) { "stopped resource/owner/monitor observation unknown; no absence claim" }
        check(observed.absent) { "operator must stop the existing VPN; preflight cannot stop it" }
        check(!targetIntentSnapshot().hasIntent()) { "user pending operation requires review before the preservation scenario" }
        ins.sendStatus(0, Bundle().apply {
            putString("netpilot_preserved_ui_preflight", "passed")
            putString("netpilot_preserved_vpn_permission", if (android.net.VpnService.prepare(ctx) == null) "granted" else "required")
        })
    }
    @Test fun preservedImportPreviewBackConfirmAndStop() {
        assumeTrue(InstrumentationRegistry.getArguments().getString("netpilotPreservedUiScenario") == "true")
        val readPreviewOnly = InstrumentationRegistry.getArguments().getString("netpilotPreservedUiReadPreviewOnly") == "true"
        check(!manifestFile.exists()) { "unfinished owned manifest exists: cleanup/review first" }
        AndroidNetpilotCoreRuntime.ensureInitialized(ctx); NetpilotRuntime.setup(ctx)
        check(stopState()) { "operator must stop the existing VPN before this scenario" }
        enableUi()
        check(android.os.Build.VERSION.SDK_INT >= 29) { "this MediaStore scenario requires API29+" }
        ui.rootInActiveWindow?.let { root -> check(nodes(root).none {
            it.text?.toString() in setOf("查看", "Review", "重试", "Retry", "核对操作", "Review operation")
        }) { "pre-existing recovery/action needs user review; do not hijack it" } }
        val original = catalog()
        val originalIntent = targetIntentSnapshot()
        check(!originalIntent.hasIntent()) { "a pre-existing user operation requires review; refuse to replace its slot" }
        check(original.activeProfileId.isNotBlank()) { "this preservation scenario requires an existing active profile" }
        check(original.profilesList.sortedWith(compareByDescending<ProfileSummary> { it.updatedUnixSeconds }.thenBy { it.id }).first().id == original.activeProfileId) {
            "native owned-profile deletion must return to the original without activating or editing it"
        }
        check(original.profilesList.count { it.sourceName == original.profilesList.single { p -> p.id == original.activeProfileId }.sourceName } == 1)
        val group = "PreservedUi-$token"
        val yaml = "mode: rule\nproxy-groups:\n  - name: $group\n    type: select\n    proxies: [DIRECT]\nrules:\n  - MATCH,$group\n"
        val manifest = JSONObject().put("schema", "preserved-ui-v1").put("run", token)
            .put("controlSchemaFingerprint", SchemaMetadata.SCHEMA_FINGERPRINT)
            .put("originalActive", original.activeProfileId).put("fixtureSha", "sha256:" + hash(yaml.toByteArray()))
            .put("group", group).put("originalProfiles", JSONArray(original.profilesList.map {
                Base64.encodeToString(it.toByteArray(), Base64.NO_WRAP)
            })).put("originalGrantSnapshots", JSONObject().apply {
                original.profilesList.forEach { put(it.id, Base64.encodeToString(grants(it.id).toByteArray(), Base64.NO_WRAP)) }
            }).put("originalTargetIntentSnapshot", Base64.encodeToString(originalIntent.toByteArray(), Base64.NO_WRAP))
            .put("originalTargetIntentFile", privateDocumentProjection("netpilot-target-intent/intent.pb"))
            .put("originalRuleDraftFile", privateDocumentProjection("netpilot-rule-drafts/documents.pb"))
            .put("businessRequestsIssuedByScenario", 0).put("j3ColdHotAccepted", false).put("fullGoalAccepted", false)
        save(manifest) // Persist ownership before public document creation/import mutation.
        var failure: Throwable? = null
        var intentCapture: OwnedIntentDiskCapture? = null
        try {
            val doc = publishOwned(manifest, yaml)
            importViaUi(doc, false)
            assertEquals(original.profilesList.toSet(), catalog().profilesList.toSet())
            stage("import_preview_cancel_preserved", manifest)
            importViaUi(doc, true)
            awaitFact { catalog().profilesCount == original.profilesCount + 1 }
            val own = catalog().profilesList.filter { p -> original.profilesList.none { it.id == p.id } }.single()
            check(own.contentSha256 == manifest.getString("fixtureSha"))
            check(own.sourceName == ownedProfileSourceName(manifest)) { "saved profile source name differs from this exact run" }
            manifest.put("ownedProfile", own.id); save(manifest)
            assertEquals(own.id, catalog().activeProfileId)
            if (!readPreviewOnly) {
                intentCapture = OwnedIntentDiskCapture(File(ctx.noBackupFilesDir, "netpilot-target-intent/intent.pb")).also { it.startWatching() }
            }
            id("netpilot.nav.home")
            val uiStart = beginActualUiStart(own.id, manifest)
            id("netpilot.start_tunnel")
            val running = awaitActualRunningOrVpnConsent(own.id, uiStart, manifest)
            manifest.put("ownedRunningStatus", Base64.encodeToString(running.toByteArray(), Base64.NO_WRAP)); save(manifest)
            id("netpilot.nav.profiles"); id("netpilot.advanced.policy")
            recordPassiveGrantUsage("before_page")
            id("netpilot.routing.permissions")
            clickOwnGroupRow(own.id, group, own.contentSha256, running.lifecycle.session.session.ref)
            recordPassiveGrantUsage("after_own_group_row")
            // Only the custom editor exposes the individual checkbox.
            id("netpilot.permissions.preset.custom")
            selectWithinOriginalGroupPermission()
            recordPassiveGrantUsage("before_first_preview")
            try {
                click(text("预览授权范围", "Preview permission scope")); text("审阅并保存授权", "Review and save permission", "授权预览", "Review")
            } finally {
                recordPassiveGrantUsage("after_first_preview_review")
            }
            assertEquals(0, grants(own.id).slotsCount); stage("grant_preview_no_permission", manifest)
            back(); assertEquals(0, grants(own.id).slotsCount)
            if (readPreviewOnly) {
                assertEquals(originalIntent, targetIntentSnapshot())
                assertEquals(manifest.getJSONObject("originalTargetIntentFile").toString(),
                    privateDocumentProjection("netpilot-target-intent/intent.pb").toString())
                ins.sendStatus(0, Bundle().apply {
                    putString("netpilot_preserved_ui_read_preview_only", "passed")
                })
                return // The original finally must still stop/delete only this run's owned state.
            }
            // Returning from the independent review retains the explicit scope
            // and checkbox draft. Do not toggle the retained permission off.
            click(text("预览授权范围", "Preview permission scope")); click(text("确认并保存授权", "Confirm and save permission"))
            awaitFact { grants(own.id).slotsCount == 1 }
            val granted = grants(own.id).slotsList.single()
            assertEquals("active", granted.desiredState); assertEquals(group, granted.record.scope.group.name)
            assertTrue(granted.record.permissions.withinOriginalGroup)
            assertFalse(granted.record.permissions.proxyToDirect); assertFalse(granted.record.permissions.directToProxy)
            assertFalse(granted.record.permissions.activeProbe); assertFalse(granted.record.permissions.hedge)
            assertFalse(granted.record.permissions.backgroundHandshake)
            assertEquals(0, granted.record.permissions.otherGroupsCount)
            manifest.put("ownedGrant", granted.record.recordId); stage("explicit_ui_grant_saved_not_execution_proof", manifest)
            text("换线授权已保存。后续连接是否使用了它，可在「访问」中查看。", "Permission saved. Check Access to see whether a new connection used it.")
            click(text("完成，查看已保存授权", "Done — view saved permissions"))
            revokeOwnedGroupGrant(own.id, own.contentSha256, group, granted)
            awaitFact {
                val current = grants(own.id)
                current.profileId == own.id && current.slotsCount == 1 &&
                    current.slotsList.single().record.recordId == granted.record.recordId &&
                    current.slotsList.single().desiredState == "revoked"
            }
            text("授权已撤销。", "Permission revoked.")
            back(); id("netpilot.nav.activity")
            awaitActivityPage()
            // Do not manufacture a target detail or successful empty state. A real
            // controlled endpoint/cold-hot UI arm remains a separate open gate.
            stage("access_read_only_no_synthetic_target", manifest)
            val stopOwner = ProductionControlV1ConnectedTestClient(ctx).tunnelStatus()
            requireActualOriginalRunning(manifest, stopOwner)
            check(!targetIntentSnapshot().hasIntent()) { "pending operation remains; do not dispatch UI Stop" }
            val beforeUiStop = uiRepository().hostSnapshotProjection()
            manifest.put("ownedUiStopStatus", Base64.encodeToString(stopOwner.toByteArray(), Base64.NO_WRAP))
                .put("ownedUiStopPriorCommandIds", JSONArray(beforeUiStop.commands.map { it.ref.logicalID }.sorted()))
                .put("uiStopClickAttempted", true); save(manifest)
            id("netpilot.stop_tunnel")
            val stoppedObservation = awaitActualUiStop(manifest, "ownedUiStop", stopOwner)
            check(stoppedObservation.known && stoppedObservation.absent) { "latest Stop observation is unknown or still owns resources" }
            manifest.put("uiStopObservation", stoppedObservation.evidence)
            stage("ui_stop_known_typed_owner_monitor_resource_reads_absent", manifest)
            awaitFact { !targetIntentSnapshot().hasIntent() && intentCapture!!.containsCurrentBytes() }
        } catch (e: Throwable) {
            failure = e
            recordPassiveGrantUsage("scenario_catch")
            throw e
        }
        finally {
            runCatching {
                if (InstrumentationRegistry.getArguments().getString("netpilotGrantReadFailureDiagnostic") == "true") {
                    recordPassiveGrantUsage("before_cleanup")
                    writePassiveGrantUsageEvidence(failure)
                }
            } // Private evidence failures must not replace the original result or bypass cleanup.
            val captureFailure = runCatching {
                intentCapture?.finish()?.let { captured ->
                    val entries = JSONArray()
                    captured.forEachIndexed { index, (sha, raw) ->
                        val name = "intent-capture-$index-$sha.pb"
                        val destination = File(evidenceDirectory, name)
                        check(!destination.exists() && destination.createNewFile())
                        Os.chmod(destination.path, 0x180)
                        FileOutputStream(destination).use { it.write(raw); it.fd.sync() }
                        entries.put(JSONObject().put("name", name).put("sha256", sha).put("bytes", raw.size))
                    }
                    manifest.put("intentCaptureRecords", entries); save(manifest)
                    check(intentCapture?.failureObserved() != true) { "passive intent capture failed; partial original evidence retained" }
                    val initial = TargetOperationIntentSnapshot.parseFrom(Base64.decode(
                        manifest.getString("originalTargetIntentSnapshot"), Base64.NO_WRAP))
                    OwnedIntentCaptureChain.validate(initial, targetIntentSnapshot(), captured.map { it.second }, manifest.getString("ownedProfile"))
                    manifest.put("intentCaptureChainVerified", true); save(manifest)
                }
            }.exceptionOrNull()
            captureFailure?.let { if (failure == null) failure = it else failure!!.addSuppressed(it) }
            try { cleanup(manifest) } catch (e: Throwable) { if (failure == null) throw e else failure?.addSuppressed(e) }
            if (captureFailure != null && failure === captureFailure) throw captureFailure
        }
        ins.sendStatus(0, Bundle().apply { putString("netpilot_preserved_ui_safe_slice", "passed"); putString("netpilot_j3_cold_hot", "open") })
    }
    @Test fun cleanupOwnedManifestWithoutClearingUserData() {
        assumeTrue(InstrumentationRegistry.getArguments().getString("netpilotPreservedUiCleanup") == "true")
        if (!manifestFile.exists()) return
        cleanup(JSONObject(manifestFile.readText()))
    }
    /** Root-only document cleanup AFTER ordinary UI Stop and profile deletion.
     * No lifecycle/profile mutation, navigation, fabricated running DTO or old-run pass. */
    @Test fun cleanupOnlyRootReviewedRunOwnedDocumentAfterPublicUiCleanup() {
        val args = InstrumentationRegistry.getArguments()
        assumeTrue(args.getString("rootOwnedUiDocumentCleanup") == "AUTHORIZE_ONLY_EXACT_RECORDED_DOCUMENT")
        check(manifestFile.isFile && manifestFile.length() in 1..(2L * 1024 * 1024))
        val bytes = manifestFile.readBytes()
        check("sha256:" + hash(bytes) == args.getString("expectedOwnedUiManifestSHA256"))
        val manifest = JSONObject(bytes.toString(Charsets.UTF_8))
        check(manifest.getString("schema") == "preserved-ui-v1" && manifest.getString("run") == token &&
            manifest.getBoolean("documentNameAbsentBefore") && manifest.getString("documentPublisher") == ctx.packageName &&
            manifest.getString("documentRelativePath") == "Download/")
        val name = "netpilot-ui-$token.yaml"
        check(manifest.getString("documentName") == name && ownedProfileSourceName(manifest) == "netpilot-ui-$token")
        val expected = TunnelSessionCursor.parseFrom(Base64.decode(checkNotNull(args.getString("expectedStoppedCursorBase64")), Base64.NO_WRAP))
        val stopRef = MutationRef.parseFrom(Base64.decode(checkNotNull(args.getString("expectedOriginalStopRefBase64")), Base64.NO_WRAP))
        check(stopRef.operation == Operation.OPERATION_STOP_TUNNEL && expected.hasRef())
        val stopped = observeStop(); stopped.readFailure?.let { throw it }
        check(stopped.known && stopped.absent && stopped.status.lifecycle.session.hasSession() &&
            stopped.status.lifecycle.session.session == expected && !targetIntentSnapshot().hasIntent())
        val terminal = queryOriginalHost(stopRef)
        check(terminal.state == MutationState.MUTATION_STATE_COMMITTED && terminal.phase == HostCommandPhase.HOST_COMMAND_PHASE_SETTLED &&
            !terminal.hasTerminalError() && terminal.terminalUnixMs == terminal.updatedUnixMs && terminal.terminalUnixMs > 0)
        val authority = uiRepository().snapshotAuthority(); val row = checkNotNull(authority.host.commands[stopRef.logicalId])
        // Same exact effect/created-time proof as OwnedStopAuthorityProof.confirm:
        // native settlement updates the command later than successor creation.
        val nativeStop = checkNotNull(authority.host.effectHistories[row.ref.logicalID])
            .filter { it.kind == AndroidHostCommandEffectKind.StopNativeTunnel }.single()
        val cleanupProof = checkNotNull(nativeStop.lastProof)
        val predecessor = checkNotNull(row.targetSession)
        check(nativeStop.commandRef == row.ref && nativeStop.state == AndroidHostCommandEffectState.Succeeded &&
            nativeStop.ordinal > 0 && nativeStop.effectID == AndroidPlatformHostCommandIdentityPolicy.effectID(row.ref, nativeStop.ordinal) &&
            nativeStop.targetSession == predecessor && nativeStop.cleanupTarget == predecessor && nativeStop.appliedArtifact != null &&
            nativeStop.desiredArtifact == null && uiHostCursor(checkNotNull(nativeStop.desiredSession)) == expected &&
            nativeStop.terminalUnixMs != null && cleanupProof.outcome == AndroidHostCommandEffectProofOutcome.Succeeded &&
            cleanupProof.cleanupTarget == predecessor)
        check(actualRef(row, uiRepository().hostSnapshotProjection()) == stopRef &&
            uiHostCursor(AndroidPlatformHostCommandIdentityPolicy.stoppedSuccessorCursor(row.ref,
                predecessor, nativeStop.createdUnixMs)) == expected &&
            uiHostCursor(checkNotNull(authority.host.artifactLifecycle.durableCursor)) == expected &&
            authority.host.lifecycleOwnership.executionOwner == null && authority.host.lifecycleOwnership.reservedStop == null &&
            authority.host.artifactLifecycle.phase == AndroidTunnelArtifactLifecyclePhase.Stopped && authority.host.artifactLifecycle.cleanupOwners.isEmpty())
        val originals = manifest.getJSONArray("originalProfiles").let { a -> (0 until a.length()).map {
            ProfileSummary.parseFrom(Base64.decode(a.getString(it), Base64.NO_WRAP)) } }
        val current = catalog()
        check(current.profilesList.toSet() == originals.toSet() && current.activeProfileId == manifest.getString("originalActive"))
        originals.forEach { p -> check(grants(p.id).slotsList == ReadEnhancementGrantsResponse.parseFrom(
            Base64.decode(manifest.getJSONObject("originalGrantSnapshots").getString(p.id), Base64.NO_WRAP)).slotsList) }
        val uri = Uri.parse(manifest.getString("documentUri")); check(uri.scheme == "content" && uri.authority == "media")
        val rows = ownedDocuments(name); check(rows.size <= 1)
        val exists = ctx.contentResolver.query(uri, documentProjection, null, null, null)?.use { c -> check(c.count <= 1); c.count == 1 }
            ?: error("recorded owned document state is unknown")
        val finalStopped = observeStop(); finalStopped.readFailure?.let { throw it }
        check(finalStopped.known && finalStopped.absent && finalStopped.status.lifecycle.session.session == expected && !targetIntentSnapshot().hasIntent())
        if (exists) {
            check(rows.single().uri == uri); requireDocumentProof(uri, manifest)
            FullPhysicalUiFixtureDocuments.deleteIfPresentAndConfirm(ctx, uri)
        } else check(rows.isEmpty()) { "recorded URI is absent but a replacement document exists" }
        check(ownedDocuments(name).isEmpty() && manifestFile.readBytes().contentEquals(bytes))
        ins.sendStatus(0, Bundle().apply { putString("root_exact_owned_ui_document_cleanup", "verified_absent_old_ui_verdict_unchanged") })
    }
    @Test fun verifyAlreadyCleanedManifestReadOnly() {
        assumeTrue(InstrumentationRegistry.getArguments().getString("netpilotPreservedUiVerifyCleaned") == "true")
        check(manifestFile.isFile && manifestFile.length() in 1..(2L * 1024 * 1024)) {
            "completed owned manifest is unavailable"
        }
        val originalBytes = manifestFile.readBytes()
        val manifest = JSONObject(String(originalBytes, Charsets.UTF_8))
        check(manifest.getString("schema") == "preserved-ui-v1" && manifest.getString("run") == token)
        check(manifest.optBoolean("cleanupVerified") && manifest.getJSONArray("cleanupFailedSteps").length() == 0 &&
            !manifest.getBoolean("fullNativeResourceGateAccepted")) { "prior owned cleanup was not verified" }
        AndroidNetpilotCoreRuntime.ensureInitialized(ctx)
        // A new instrumentation process may observe transient framework cleanup.
        // Only the recorded original Stop successor can satisfy read-only absence.
        recordedStopped(manifest)
        val baseline = manifest.getJSONArray("originalProfiles").let { a -> (0 until a.length()).map {
            ProfileSummary.parseFrom(Base64.decode(a.getString(it), Base64.NO_WRAP))
        } }
        val current = catalog()
        assertEquals(baseline.toSet(), current.profilesList.toSet())
        assertEquals(manifest.getString("originalActive"), current.activeProfileId)
        val prior = manifest.getJSONObject("originalGrantSnapshots")
        baseline.forEach { profile ->
            val before = ReadEnhancementGrantsResponse.parseFrom(Base64.decode(prior.getString(profile.id), Base64.NO_WRAP))
            assertEquals(before.slotsList, grants(profile.id).slotsList)
        }
        val expectedIntent = TargetOperationIntentSnapshot.parseFrom(Base64.decode(
            manifest.getString("finalTargetIntentSnapshot"), Base64.NO_WRAP))
        check(!expectedIntent.hasIntent())
        assertEquals(expectedIntent, targetIntentSnapshot())
        check(privateDocumentProjection("netpilot-target-intent/intent.pb").toString() ==
            manifest.getJSONObject("finalTargetIntentFile").toString()) { "final intent bytes changed after cleanup" }
        val originalDraft = manifest.getJSONObject("originalRuleDraftFile").toString()
        check(originalDraft == manifest.getJSONObject("finalRuleDraftFile").toString() &&
            originalDraft == privateDocumentProjection("netpilot-rule-drafts/documents.pb").toString()) {
            "original rule draft bytes changed after cleanup"
        }
        if (manifest.has("documentName")) {
            check(manifest.getString("documentName") == "netpilot-ui-$token.yaml" &&
                manifest.getBoolean("documentCleanupVerified") && ownedDocuments(manifest.getString("documentName")).isEmpty()) {
                "run-owned fixture document remains after cleanup"
            }
        }
        check(recordedStopped(manifest).known) { "original stopped successor changed during read-only verification" }
        check(manifestFile.readBytes().contentEquals(originalBytes)) { "completed manifest changed during read-only verification" }
        ins.sendStatus(0, Bundle().apply { putString("netpilot_preserved_ui_cleaned_read_only", "passed") })
    }
    private fun cleanup(manifest: JSONObject) {
        check(manifest.getString("run") == token && manifest.getString("schema") == "preserved-ui-v1")
        val failures = mutableListOf<Throwable>(); val failedSteps = JSONArray()
        fun attempt(label: String, action: () -> Unit) {
            try { action() } catch (failure: Throwable) {
                failures.add(failure); failedSteps.put(JSONObject().put("step", label).put("failureClass", failure.javaClass.simpleName))
            }
        }
        var original: List<ProfileSummary>? = null; var owned: ProfileSummary? = null
        var ownershipKnown = false; var stoppedVerified = false; var selectionRestored = false
        attempt("read_original_manifest") {
            original = manifest.getJSONArray("originalProfiles").let { a -> (0 until a.length()).map {
                ProfileSummary.parseFrom(Base64.decode(a.getString(it), Base64.NO_WRAP))
            } }
        }
        attempt("resolve_exact_owned_profile") {
            val baseline = checkNotNull(original) { "original profile set unknown; do not delete profiles" }
            val candidates = catalog().profilesList.filter { p -> baseline.none { it.id == p.id } &&
                p.contentSha256 == manifest.getString("fixtureSha") && p.sourceName == ownedProfileSourceName(manifest) }
            check(candidates.size <= 1) { "owned profile ambiguous; manual recovery required" }
            owned = candidates.singleOrNull()
            owned?.let { p -> if (manifest.has("ownedProfile")) check(p.id == manifest.getString("ownedProfile")) }
            ownershipKnown = true
        }
        attempt("stop_only_owned_runtime") {
            // Saved UI status is not authority by itself: requery its original journal ref.
            check(!targetIntentSnapshot().hasIntent()) { "pending operation remains; lifecycle cleanup is not authorized" }
            originalUiStart(manifest)
            val settled = when {
                manifest.has("lastOwnedStoppedCursor") -> recordedStopped(manifest)
                manifest.optBoolean("uiStopClickAttempted") -> {
                    val expected = TunnelStatusResponse.parseFrom(Base64.decode(manifest.getString("ownedUiStopStatus"), Base64.NO_WRAP))
                    awaitActualUiStop(manifest, "ownedUiStop", expected) // Only queries that original actual UI Stop.
                }
                else -> {
                    check(!manifest.optBoolean("cleanupStopAttempted")) { "cleanup Stop outcome unknown; never resend" }
                    val observed = observeStop(); manifest.put("cleanupStopObservation", observed.evidence)
                    observed.readFailure?.let { throw it }
                    check(observed.known && !observed.absent && ownershipKnown && owned != null &&
                        catalog().activeProfileId == owned!!.id) { "original active UI owner is unproven; reads only" }
                    requireActualOriginalRunning(manifest, observed.status)
                    manifest.put("cleanupStopAttempted", true)
                        .put("ownedCleanupStopExpectedStatus", b64(observed.status)); save(manifest)
                    // One API cleanup Stop for the already-audited UI Start; never an API replacement Start.
                    val terminal = ProductionControlV1ConnectedTestClient(ctx).stopOwnedTunnel(owned!!.id, observed.status)
                    val successor = OwnedStopAuthorityProof.confirm(observed.status, originalOwner(manifest), terminal,
                        uiRepository().snapshotAuthority())
                    manifest.put("ownedCleanupStopTerminal", b64(terminal)).put("lastOwnedStopExpectedStatus", b64(observed.status))
                        .put("lastOwnedStopTerminal", b64(terminal)).put("lastOwnedStoppedCursor", b64(successor)); save(manifest)
                    awaitStoppedResources { requireStoppedSuccessor(it, successor, terminal) }
                }
            }
            manifest.put("cleanupStopObservation", settled.evidence)
            stoppedVerified = settled.known && settled.absent
            check(stoppedVerified)
        }
        attempt("verify_selection_before_owned_deletion") {
            check(stoppedVerified) { "unknown/active resources: refuse owned deletion" }
            val active = checkNotNull(original).single { it.id == manifest.getString("originalActive") }
            val current = catalog().activeProfileId
            check(current == active.id || ownershipKnown && owned != null && current == owned!!.id) { "foreign selection changed; manual review required" }
            check(checkNotNull(original).sortedWith(compareByDescending<ProfileSummary> { it.updatedUnixSeconds }.thenBy { it.id }).first().id == active.id)
        }
        attempt("delete_only_owned_profile") {
            check(stoppedVerified && ownershipKnown) { "profile cleanup prerequisites unproved" }
            recordedStopped(manifest)
            val current = catalog()
            val selected = current.activeProfileId
            check(selected == manifest.getString("originalActive") || owned != null && selected == owned!!.id)
            val baseline = checkNotNull(original)
            val remaining = current.profilesList.filter { it.id != owned?.id }
            check(remaining.map { it.toBuilder().clearActive().build() }.toSet() == baseline.map { it.toBuilder().clearActive().build() }.toSet()) {
                "original directory changed; refuse deletion that could choose a different fallback"
            }
            check(remaining.sortedWith(compareByDescending<ProfileSummary> { it.updatedUnixSeconds }.thenBy { it.id }).first().id == manifest.getString("originalActive"))
            owned?.let { p ->
                check(p.id !in checkNotNull(original).map { it.id })
                val fresh = current.profilesList.singleOrNull { it.id == p.id }
                if (fresh != null) {
                    check(fresh.contentSha256 == manifest.getString("fixtureSha") && fresh.sourceName == ownedProfileSourceName(manifest))
                    val delete = ExecuteRequest.newBuilder().setDeleteProfile(DeleteProfileRequest.newBuilder().setProfileId(fresh.id)
                        .setOwner(ProfileCatalogMutationOwner.newBuilder().setCatalogStateVersion(current.stateVersion)
                            .setCatalogActiveProfileId(current.activeProfileId).setSummary(fresh))).build()
                    // The same verified catalog owns the CAS; no intervening fresh read may
                    // silently adopt a changed fallback directory.
                    core.execute(core.mutationEnvelope(delete, Operation.OPERATION_DELETE_PROFILE))
                }
            }
        }
        attempt("verify_native_original_selection_restored") {
            selectionRestored = catalog().activeProfileId == manifest.getString("originalActive")
            check(selectionRestored) { "native deletion did not restore original selection; do not Activate or rewrite metadata" }
        }
        // Independent of Stop/navigation/profile failures. Never broaden ownership
        // to compensate for UI failure; content/owner proof must still be complete.
        attempt("delete_only_proven_owned_document") {
            check(stoppedVerified && ownershipKnown) { "unknown Start/Stop or later owner: retain the owned document" }
            recordedStopped(manifest)
            if (manifest.has("documentName")) {
                val name = manifest.getString("documentName")
                check(manifest.optBoolean("documentNameAbsentBefore") && name == "netpilot-ui-$token.yaml")
                check(manifest.getString("documentRelativePath") == "Download/" && manifest.getString("documentPublisher") == ctx.packageName)
                val rows = ownedDocuments(name)
                check(rows.size <= 1) { "document identity ambiguous; manual recovery required" }
                val uri = if (manifest.has("documentUri")) Uri.parse(manifest.getString("documentUri")) else {
                    check(rows.size == 1) { "missing URI and complete owner/path candidate proof; manual recovery required" }
                    rows.single().uri
                }
                check(uri.scheme == "content" && uri.authority == "media")
                val exists = ctx.contentResolver.query(uri, documentProjection, null, null, null)?.use { cursor ->
                    check(cursor.count <= 1); cursor.count == 1
                } ?: error("recorded URI state unknown; manual recovery required")
                if (exists) {
                    check(rows.size == 1 && rows.single().uri == uri) { "recorded URI does not match exact provider-owner/path query" }
                    requireDocumentProof(uri, manifest) // Actual bounded full-content hash, also on recorded URI path.
                    FullPhysicalUiFixtureDocuments.deleteIfPresentAndConfirm(ctx, uri)
                } else check(rows.isEmpty()) { "unexpected replacement document: refuse deletion" }
                check(ownedDocuments(name).isEmpty())
                manifest.put("documentCleanupVerified", true)
            }
        }
        attempt("verify_original_data") {
            val baseline = checkNotNull(original); val after = catalog()
            assertEquals(baseline.toSet(), after.profilesList.toSet())
            assertEquals(manifest.getString("originalActive"), after.activeProfileId)
            val prior = manifest.getJSONObject("originalGrantSnapshots")
            baseline.forEach { p ->
                val before = ReadEnhancementGrantsResponse.parseFrom(Base64.decode(prior.getString(p.id), Base64.NO_WRAP))
                assertEquals(before.slotsList, grants(p.id).slotsList)
            }
            val originalIntent = TargetOperationIntentSnapshot.parseFrom(Base64.decode(
                manifest.getString("originalTargetIntentSnapshot"), Base64.NO_WRAP))
            check(!originalIntent.hasIntent()) { "original pending operation was not empty" }
            val finalIntent = targetIntentSnapshot()
            check(!finalIntent.hasIntent()) { "pending operation remains; never overwrite it for cleanup" }
            manifest.put("finalTargetIntentSnapshot", Base64.encodeToString(finalIntent.toByteArray(), Base64.NO_WRAP))
                .put("finalTargetIntentFile", privateDocumentProjection("netpilot-target-intent/intent.pb"))
            val finalDraft = privateDocumentProjection("netpilot-rule-drafts/documents.pb")
            check(finalDraft.toString() == manifest.getJSONObject("originalRuleDraftFile").toString()) {
                "original rule drafts changed; no automatic restoration is allowed"
            }
            manifest.put("finalRuleDraftFile", finalDraft)
        }
        manifest.put("cleanupVerified", failures.isEmpty()).put("cleanupFailedSteps", failedSteps)
        manifest.put("fullNativeResourceGateAccepted", false)
        attempt("persist_cleanup_outcome") { save(manifest) }
        if (failures.isNotEmpty()) {
            val failure = AssertionError("owned cleanup incomplete; manifest retained for explicit manual recovery")
            failures.forEach(failure::addSuppressed); throw failure
        }
        stage("owned_cleanup_user_profiles_preserved", manifest)
    }
}
