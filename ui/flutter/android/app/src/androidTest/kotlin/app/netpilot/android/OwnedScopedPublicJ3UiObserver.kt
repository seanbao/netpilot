package app.netpilot.android

import android.accessibilityservice.AccessibilityService
import android.accessibilityservice.AccessibilityServiceInfo
import android.content.Context
import android.content.Intent
import android.os.SystemClock
import android.view.accessibility.AccessibilityNodeInfo
import androidx.test.platform.app.InstrumentationRegistry
import app.netpilot.contract.v1.*
import java.util.Locale
import org.json.JSONObject
import app.netpilot.android.AndroidScopedPublicLearningInstrumentedTest.Companion as Shared

/** Draft: one opt-in reading arm inside the existing owner-cycle, never a
 * standalone producer, probe, grant confirmer or cleanup authority. Current
 * Android semantics shapes still require real same-artifact verification.
 */
internal object OwnedScopedPublicJ3UiObserver {
    private const val APP = "app.netpilot.android"
    private val ins get() = InstrumentationRegistry.getInstrumentation()
    private val ui get() = ins.uiAutomation
    private fun nodes(root: AccessibilityNodeInfo): List<AccessibilityNodeInfo> {
        val result = mutableListOf<AccessibilityNodeInfo>()
        val queue = java.util.ArrayDeque<AccessibilityNodeInfo>(); queue.add(root)
        while (queue.isNotEmpty()) {
            val item = queue.removeFirst(); result.add(item)
            repeat(item.childCount) { item.getChild(it)?.let(queue::addLast) }
        }
        return result
    }
    private fun ownLines(n: AccessibilityNodeInfo): Set<String> =
        listOfNotNull(n.text?.toString(), n.contentDescription?.toString())
            .flatMap { it.lineSequence().map(String::trim).filter(String::isNotEmpty).toList() }.toSet()
    private fun clickable(n: AccessibilityNodeInfo) = n.isEnabled && n.isClickable &&
        n.actionList.any { it.id == AccessibilityNodeInfo.ACTION_CLICK }
    private fun node(match: (AccessibilityNodeInfo) -> Boolean): AccessibilityNodeInfo {
        val until = SystemClock.elapsedRealtime() + 15_000 // UI wait only; no source/learning renewal.
        do {
            val root = ui.rootInActiveWindow
            check(root == null || root.packageName?.toString() == APP) { "foreign foreground; do not act" }
            if (root != null) {
                val found = nodes(root).filter(match)
                check(found.size <= 1) { "ambiguous exact UI owner; no guessed label/coordinate" }
                found.singleOrNull()?.let { return it }
            }
            SystemClock.sleep(100)
        } while (SystemClock.elapsedRealtime() < until)
        error("exact UI node absent; inspect same-artifact tree before changing matching")
    }
    private fun click(n: AccessibilityNodeInfo) {
        check(ui.rootInActiveWindow?.packageName?.toString() == APP && n.packageName?.toString() == APP)
        val candidates = if (clickable(n)) listOf(n) else nodes(n).drop(1).filter(::clickable)
        check(candidates.size == 1) { "no unique real action under exact identifier" }
        val action = candidates.single()
        action.performAction(AccessibilityNodeInfo.AccessibilityAction.ACTION_SHOW_ON_SCREEN.id)
        check(action.refresh() && action.packageName?.toString() == APP && action.isVisibleToUser &&
            action.performAction(AccessibilityNodeInfo.ACTION_CLICK))
    }
    private fun labels(vararg v: String) = node { ownLines(it) in v.map { value -> setOf(value) }.toSet() }
    private fun readLines(n: AccessibilityNodeInfo, vararg alternatives: String) {
        val exact = alternatives.map { setOf(it) }.toSet()
        val shown = nodes(n).firstOrNull { ownLines(it) in exact }
            ?: error("actual scoped UI text differs; no synthetic read result")
        shown.performAction(AccessibilityNodeInfo.AccessibilityAction.ACTION_SHOW_ON_SCREEN.id)
        check(shown.refresh() && shown.packageName?.toString() == APP && shown.isVisibleToUser && ownLines(shown) in exact)
    }
    private fun exactPanel(id: String) = node { it.viewIdResourceName == "netpilot.scoped-result.$id" }
    private fun expandPanel(id: String, zh: String, en: String) {
        val panel = exactPanel(id)
        val found = nodes(panel).filter { ownLines(it) in setOf(setOf(zh), setOf(en)) && clickable(it) }
        check(found.size == 1) { "scoped expansion action missing/ambiguous" }; click(found.single())
    }
    private fun basis(code: String): Pair<String, String> = when (code) {
        "original_rule_preferred" -> "优先保留原规则" to "Original rule preference"
        "highest_weighted_score" -> "已有依据的综合排序" to "Evidence-weighted ranking"
        "only_eligible_path" -> "唯一符合约束的路径" to "Only eligible path"
        "preference_tie_break" -> "相近路径的偏好判定" to "Preference tie-break"
        "previous_plan_hysteresis" -> "保持先前稳定选择" to "Previous-plan stability"
        else -> error("this actual warm rank basis has no audited cold/hot UI expectation")
    }
    fun observe(context: Context, run: String, profile: String, target: RuntimeTargetIdentity,
        source: RouteAuthoritySource, revision: String, session: TunnelSessionCursor,
        artifact: TunnelArtifactIdentity, network: AndroidRoutingNetworkContext,
        cold: AndroidScopedPublicResponseProbe.Report, warm: AndroidScopedPublicResponseProbe.Report,
        coldEntry: RuntimeEnhancementTargetCacheEntry, warmEntry: RuntimeEnhancementTargetCacheEntry,
        report: JSONObject,
        readCache: (String) -> EnhancementGrantLifecycleConnectedTestClient.TargetCacheSnapshot,
        readEvidence: (String, ExecuteRequest) -> ExecuteResponse,
        checkpoint: (String) -> Unit) {
        require(run.matches(Regex("[0-9a-f]{16}")))
        val shared = AndroidScopedPublicLearningInstrumentedTest()
        shared.full(cold); shared.full(warm) // Read the already-settled original receipts; no client invocation.
        check(coldEntry.id == warmEntry.id && coldEntry.source == warmEntry.source && warmEntry.target == target)
        check(warmEntry.source.configurationRevision == revision && warmEntry.source.publication.ownerEpoch == source.ownerEpoch &&
            warmEntry.source.publication.artifactSha256 == source.artifactSha256)
        val coldIDs = coldEntry.transfer.adoptionsList.map { it.attemptId }.toSet()
        val actualCold = coldEntry.transfer.adoptionsList.filter { shared.inWindow(it, cold) }
        val failed = actualCold.single { it.stage == "adapter_error" }
        val fallback = actualCold.single { it.stage == "transport_closed" && "DIRECT" in it.adapterChainList }
        val selected = warmEntry.transfer.adoptionsList.filter { shared.inWindow(it, warm) && it.attemptId !in coldIDs }
            .single { it.stage == "transport_closed" && it.selection.actualAttemptLane == "rank_selected" &&
                it.selection.selectedCandidateIdentity == it.candidateIdentity && "DIRECT" in it.adapterChainList }
        check(failed.selection.rankBasis == "original_rule_preferred" && failed.selection.actualAttemptLane == "rank_selected" &&
            failed.uploadBytes == 0L && failed.downloadBytes == 0L && fallback.selection.actualAttemptLane == "ordered_prebusiness_fallback")
        check(selected.selection.rankBasis != "original_rule_preferred")
        val actualBasis = basis(selected.selection.rankBasis)
        val host = ProductionControlV1ConnectedTestClient(context)
        val core = CoreControlV1ConnectedTestClient(context)
        val runtime = TypedRuntimeTestClient(context)
        fun current() {
            val catalog = shared.catalog(core)
            val owned = catalog.profilesList.single { it.id == profile }
            check(catalog.activeProfileId == profile && owned.sourceName == "scoped-public-owner-cycle-$run.yaml" &&
                owned.contentSha256 == report.getString("fixture_content_sha256") &&
                !report.getJSONObject("original_profiles").has(profile))
            check(runtime.runtimeConfig(profile).configurationRevision == revision)
            val status = host.tunnelStatus()
            check(status.hasRuntime() && status.hasLifecycle() &&
                status.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING && status.lifecycle.profileId == profile &&
                status.lifecycle.session.session == session && status.lifecycle.artifactApply.appliedArtifact == artifact &&
                status.runtime.hasNativeOwnerConfirmed() && status.runtime.nativeOwnerConfirmed &&
                status.runtime.hasMonitor() && status.runtime.monitor.hasRouteAuthoritySource() &&
                status.runtime.monitor.routeAuthoritySource == source)
        }
        fun cache(label: String): RuntimeEnhancementTargetCacheEntry {
            current()
            val entry = readCache(label).entries.single { it.id == warmEntry.id }
            check(entry.target == target && entry.source == warmEntry.source && entry.hasTransfer() &&
                entry.transfer.hasCurrent() && entry.transfer.current.hasSourceCurrent() && entry.transfer.current.sourceCurrent &&
                entry.transfer.current.hasPermissionCurrent() && entry.transfer.current.permissionCurrent &&
                entry.transfer.adoptionsList == warmEntry.transfer.adoptionsList)
            return entry
        }
        fun evidence(detail: Boolean): List<RuntimeTargetEvidenceItem> {
            val rows = mutableListOf<RuntimeTargetEvidenceItem>(); var baseline: ReadRuntimeTargetEvidenceResponse? = null
            val tokens = mutableSetOf<String>(); var offset = 0; var token = ""; var pages = 0
            do {
                val selector = ReadRuntimeTargetEvidenceRequest.newBuilder().apply {
                    if (token.isEmpty()) setFirstPage(RuntimeTargetEvidenceFirstPage.newBuilder().setProfileId(profile)
                        .setPageSize(if (detail) 2 else 8).setNetworkContext(network.toProto()).apply { if (detail) setTarget(target) })
                    else setPageToken(token)
                }
                val p = readEvidence("J3_owned_${if (detail) "detail" else "list"}_read",
                    ExecuteRequest.newBuilder().setReadRuntimeTargetEvidence(selector).build()).readRuntimeTargetEvidence
                check(p.profileId == profile && p.configurationRevision == revision && p.hasSelectedTarget() == detail &&
                    (!detail || p.selectedTarget == target) && p.offset == offset && p.hasRetention() && p.retention.retainedScopeOnly &&
                    p.complete == p.nextPageToken.isEmpty() && p.complete == (p.offset + p.itemsCount == p.totalRetainedItems))
                if (baseline == null) baseline = p else {
                    val first = checkNotNull(baseline)
                    check(p.snapshotId == first.snapshotId && p.sourceStateVersion == first.sourceStateVersion &&
                        p.totalRetainedItems == first.totalRetainedItems && p.scope == first.scope && p.scopeStatus == first.scopeStatus &&
                        p.currentNetworkVerified == first.currentNetworkVerified && p.observationOnly == first.observationOnly)
                }
                rows.addAll(p.itemsList); offset += p.itemsCount; token = p.nextPageToken
                check(++pages <= 32 && (token.isEmpty() || tokens.add(token))) { "bounded frozen evidence read exceeded" }
            } while (token.isNotEmpty())
            check(detail.not() || baseline!!.targetFound)
            return rows
        }
        cache("J3_original_source_before_UI")
        val summary = evidence(false).single { it.target.target == target }
        // Current owner-cycle's ordinary branch, not a guessed recent-success label.
        check(summary.observationOnly && summary.observationSourceSha256.matches(Regex("sha256:[0-9a-f]{64}")))
        val detail = evidence(true)
        check(detail.any { it.hasDetail() && it.detail.hasRawEvent() && it.detail.rawEvent.let { e ->
            e.ownerEpoch == source.ownerEpoch && e.hasOrdinaryObservation() &&
                e.ordinaryObservation.source.profileId == profile && e.ordinaryObservation.source.configurationRevision == revision &&
                e.ordinaryObservation.source.publication.ownerEpoch == source.ownerEpoch &&
                e.ordinaryObservation.source.publication.artifactSha256 == source.artifactSha256 &&
                e.ordinaryObservation.source.networkContext == network.toProto() } })
        val endpoint = if (target.kind == "ipv6") "[${target.value}]:${target.port}" else "${target.value}:${target.port}"
        val title = "$endpoint · ${target.protocol.uppercase(Locale.ROOT)} · ${target.family.uppercase(Locale.ROOT)}"
        var pushed = 0; var failure: Throwable? = null
        try {
            ui.serviceInfo = ui.serviceInfo.apply { flags = flags or AccessibilityServiceInfo.FLAG_REPORT_VIEW_IDS or
                AccessibilityServiceInfo.FLAG_RETRIEVE_INTERACTIVE_WINDOWS }
            context.startActivity(requireNotNull(context.packageManager.getLaunchIntentForPackage(APP))
                .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP))
            click(node { it.viewIdResourceName == "netpilot.nav.activity" })
            val rowLabels = setOf(setOf(title, "仅观察 · 原配置行为"), setOf(title, "Observation only · original configuration behavior"))
            current(); click(node { clickable(it) && ownLines(it) in rowLabels }); pushed = 1
            labels("目标详情", "Target details"); node { title in ownLines(it) }
            current(); click(labels("访问结果与增强学习", "Access results and learning")); pushed = 2
            val panel = exactPanel(warmEntry.id)
            readLines(panel, "原配置出口: ${warmEntry.source.originalAdapter}", "Original configuration egress: ${warmEntry.source.originalAdapter}")
            readLines(panel, "以下是传输历史，不是当前执行、网站或下载成功证明。",
                "The following is transfer history, not proof of current execution, website access or download success.")
            readLines(panel, "这次尝试未取得连接", "This attempt did not obtain a connection")
            readLines(panel, "排序依据: 优先保留原规则", "Rank basis: Original rule preference")
            readLines(panel, "实际尝试类别: 业务发送前的有序备选", "Actual attempt lane: Ordered pre-business fallback")
            readLines(panel, "排序依据: ${actualBasis.first}", "Rank basis: ${actualBasis.second}")
            readLines(panel, "实际尝试类别: 按排序首选尝试", "Actual attempt lane: Rank-selected attempt")
            readLines(panel, "最近读取时的来源: 有效", "Source at last read: Valid")
            readLines(panel, "最近读取时的授权: 有效", "Permission at last read: Valid")
            expandPanel(warmEntry.id, "记录来源与范围", "Record source and scope")
            readLines(exactPanel(warmEntry.id), "授权记录: ${warmEntry.recordId}", "Permission record: ${warmEntry.recordId}")
            readLines(exactPanel(warmEntry.id), "原规则来源标识: ${warmEntry.source.ruleSpace} · ${warmEntry.source.ruleFingerprint}",
                "Original rule source: ${warmEntry.source.ruleSpace} · ${warmEntry.source.ruleFingerprint}")
            readLines(exactPanel(warmEntry.id), "网络范围: ${warmEntry.source.networkContextId}", "Network context: ${warmEntry.source.networkContextId}")
            readLines(exactPanel(warmEntry.id), "解析范围: ${warmEntry.source.dnsContextId}", "DNS context: ${warmEntry.source.dnsContextId}")
            expandPanel(warmEntry.id, "查看传输片段", "View transfer segments")
            readLines(exactPanel(warmEntry.id), "实际连接的观察出口链: ${selected.adapterChainList.joinToString(" → ")}",
                "Observed actual connection chain: ${selected.adapterChainList.joinToString(" → ")}")
            cache("J3_same_source_after_UI")
            report.put("j3_ui_observer", "read_passed").put("j3_ui_record_id", warmEntry.id)
                .put("j3_ui_ordinary_source_sha256", summary.observationSourceSha256)
                .put("j3_ui_cold_request", cold.requestID).put("j3_ui_warm_request", warm.requestID)
                .put("j3_ui_extra_business_requests", 0).put("j3_full_acceptance_claimed", false)
            checkpoint("N2_owned_exact_target_UI_source_rank_and_evidence_read")
        } catch (e: Throwable) {
            failure = e; report.put("j3_ui_observer", "failed").put("j3_ui_failure_class", e.javaClass.simpleName)
            checkpoint("N2_owned_J3_UI_read_failed_no_traffic_retry"); throw e
        } finally {
            // UI Back only, not a clear/revoke/Stop. The original owner-cycle
            // finally remains the only exact-owned Stop/revoke/delete/restore.
            try {
                repeat(pushed) {
                    check(ui.rootInActiveWindow?.packageName?.toString() == APP)
                    check(ui.performGlobalAction(AccessibilityService.GLOBAL_ACTION_BACK))
                }
            } catch (e: Throwable) { if (failure == null) throw e else failure.addSuppressed(e) }
        }
    }
}
