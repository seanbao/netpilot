package app.netpilot.android

import android.os.SystemClock
import android.util.Base64
import androidx.test.platform.app.InstrumentationRegistry
import app.netpilot.contract.v1.*
import io.nekohasekai.mihomo.Mihomo
import java.io.File
import java.util.UUID
import java.util.concurrent.CountDownLatch
import java.util.concurrent.LinkedBlockingQueue
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicReference
import org.json.JSONArray
import org.json.JSONObject

/** P8 observer sends no UI verification, ACK, repair, or business retry. */
internal object AndroidTargetDetailsReadAcceptance {
    private data class Gate(val name: String, val done: CountDownLatch = CountDownLatch(1), val failure: AtomicReference<Throwable?> = AtomicReference())
    private fun b64(value: com.google.protobuf.MessageLite) = Base64.encodeToString(value.toByteArray(), Base64.NO_WRAP)

    fun run(host: ProductionControlV1ConnectedTestClient, core: CoreControlV1ConnectedTestClient,
        lab: AndroidTargetLabFixture, profile: String, configuration: String, report: JSONObject,
        evidence: PreservedTargetDetailsEvidence, publish: () -> Unit, captureFlow: (Int) -> JSONObject,
        unchanged: () -> Unit) {
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val public = checkNotNull(lab.publicProbe)
        val target = RuntimeTargetIdentity.newBuilder().setKind("domain").setValue(public.host)
            .setPort(443).setProtocol("tcp").setFamily("any").build()
        val result = JSONObject().put("mode", "target_details_ui").put("passed", false)
            .put("cold_before_first_business_or_UI_Begin", false)
            .put("P9_temporary_persistent_apply_or_revoke_executed", false).put("whole_retention_passed", false)
        report.put("target_details_ui", result)
        val reads = JSONArray(); val setup = JSONArray(); val ui = JSONArray(); val requests = JSONArray()
        result.put("read_only_exchanges", reads).put("scoped_preparation_exchanges", setup)
            .put("requests", requests).put("ui_read_only_intent_snapshots", ui)
        val store = AndroidTargetOperationIntentStore(File(context.noBackupFilesDir, "netpilot-target-intent/intent.pb"))
        val network = checkNotNull(AndroidRoutingNetworkContextAuthority.snapshot())
        val retainedSetup = mutableMapOf<String, JSONObject>()
        val scoped = AndroidScopedManualTargetAcceptance(profile, configuration, lab.proxyName, host,
            TypedRuntimeTestClient(context), EnhancementGrantLifecycleConnectedTestClient(context),
            AndroidManualTargetVerificationInstrumentedTest.ManualHostWire(context),
            retain = { label, request, response ->
                val row = retainedSetup.getOrPut(request.requestId) {
                    JSONObject().put("label", label).put("request_base64", b64(request)).also { setup.put(it) }
                }
                check(row.getString("request_base64") == b64(request))
                if (response != null) row.put("response_base64", b64(response))
                publish()
            }, unchanged = unchanged)
        var absoluteDeadline = 0L // Set once after the independent setup grant, preserving the full420s UI budget.
        fun budget() { check(SystemClock.elapsedRealtime() < absoluteDeadline && !Thread.currentThread().isInterrupted); unchanged() }
        fun selectedRead(label: String): ReadRuntimeTargetEvidenceResponse {
            budget(); check(AndroidRoutingNetworkContextAuthority.snapshot() == network)
            val execute = ExecuteRequest.newBuilder().setReadRuntimeTargetEvidence(ReadRuntimeTargetEvidenceRequest.newBuilder()
                .setFirstPage(RuntimeTargetEvidenceFirstPage.newBuilder().setProfileId(profile).setTarget(target)
                    .setPageSize(128).setNetworkContext(network.toProto()))).build()
            val request = core.readEnvelope(execute, "p8-$label")
            val row = JSONObject().put("label", label).put("request_base64", b64(request))
                .put("response_origin", "actual-typed-ExecuteResponse-not-original-ResponseEnvelope")
            reads.put(row); publish()
            val response = core.execute(request); row.put("execute_response_base64", b64(response)); publish()
            check(response.hasReadRuntimeTargetEvidence())
            val page = response.readRuntimeTargetEvidence
            check(page.profileId == profile && page.configurationRevision == configuration && page.selectedTarget == target &&
                page.hasSourceStateVersion() && AndroidRoutingNetworkContextAuthority.snapshot() == network)
            budget(); return page
        }
        var lastPendingBytes: ByteArray? = null
        fun pending(): TargetOperationIntentSnapshot = store.execute(TargetOperationIntentRequest.newBuilder().setRead(true).build()).snapshot.also {
            val bytes = it.toByteArray()
            if (lastPendingBytes?.contentEquals(bytes) != true) {
                lastPendingBytes = bytes.copyOf()
                ui.put(JSONObject().put("observed_unix_ms", System.currentTimeMillis()).put("snapshot_protobuf_base64", b64(it)))
            }
            if (it.hasIntent()) evidence.observeTypedIntent(it.intent)
        }
        fun scalar(value: AndroidControlV1UsageSnapshot) = JSONObject()
            .put("verification_actions", JSONObject(value.verificationActionAttempts))
            .put("mutation_refs", JSONObject(value.mutationRefAttempts.mapKeys { it.key.name }))
            .put("intent_actions", JSONObject(value.targetIntentActionAttempts))
        fun count(value: AndroidControlV1UsageSnapshot, action: String) = value.verificationActionAttempts[action] ?: 0L
        fun writes(value: AndroidControlV1UsageSnapshot, action: String) = value.targetIntentActionAttempts[action] ?: 0L
        val initialSlot = pending(); check(!initialSlot.hasIntent())
        var baseline: AndroidControlV1UsageSnapshot? = null
        var originalIntent: TargetOperationIntent? = null
        var originalSlot: TargetOperationIntentSnapshot? = null
        var originalReceipt: VerifyRuntimeTargetResponse? = null
        var explanationUntil = 0L
        var beforeBack: AndroidControlV1UsageSnapshot? = null
        var beforeBeginContextReads: Long? = null
        var originalContextReads: Long? = null
        var previousContextReads: Long? = null
        var previousQueryReads: Long? = null
        var unknown = false
        var actor: AndroidScopedRepairFlutterUiDriver? = null
        var joinedActor = false
        var failure: Throwable? = null
        var eventsRetained = false
        fun counters(begins: Long, creates: Long, deletes: Long): AndroidControlV1UsageSnapshot {
            val first = checkNotNull(baseline); val now = AndroidControlV1UsageTracker.snapshot()
            check(count(now, "BEGIN") == count(first, "BEGIN") + begins && count(now, "CANCEL") == count(first, "CANCEL"))
            val contextReads = count(now, "CONTEXT")
            val queryReads = count(now, "QUERY")
            check(contextReads >= (previousContextReads ?: count(first, "CONTEXT")) &&
                queryReads >= (previousQueryReads ?: count(first, "QUERY"))) { "read action counter regressed" }
            originalContextReads?.let { check(contextReads == it) { "original Begin cannot be rebound by another CONTEXT read" } }
            previousContextReads = contextReads; previousQueryReads = queryReads
            check(now.mutationRefAttempts == first.mutationRefAttempts) { "result read attempted a typed mutation" }
            check(writes(now, "CREATE") == writes(first, "CREATE") + creates && writes(now, "DELETE") == writes(first, "DELETE") + deletes)
            return now
        }
        fun queryOriginal(): VerifyRuntimeTargetResponse {
            val command = checkNotNull(originalIntent).verification
            val query = VerifyRuntimeTargetRequest.newBuilder().setQuery(command.ticket).build()
            val raw = Mihomo.targetVerificationStatusJSON(AndroidTargetVerificationCodec.ticketJSON(command.ticket))
            val receipt = AndroidTargetVerificationCodec.decode(query, raw)
            result.put("last_original_query_protobuf_base64", b64(query)).put("last_original_response_protobuf_base64", b64(receipt))
                .put("last_original_native_json", raw); publish()
            // Before actual UI Begin completes, NOT_FOUND is unknown, never proof of cleanup.
            check(receipt.ticket == command.ticket && (!receipt.hasTarget() || receipt.target == target))
            return receipt
        }
        fun assertComparison(receipt: VerifyRuntimeTargetResponse) {
            val command = checkNotNull(originalIntent).verification
            val contract = RuntimeTargetVerificationHTTPContract.newBuilder().setPath(public.path).setStatusCode(200)
                .setBodyLimit(lab.source.getJSONObject("public_probe").getInt("body_bytes"))
                .setBodySha256(lab.source.getJSONObject("public_probe").getString("body_sha256")).build()
            check(command.profileId == profile && command.target == target && command.httpContract == contract && command.timeoutMs in 100..15_000 &&
                command.scopedCaptureReference.isNotEmpty() && command.scopedSelectedCandidateReference.isNotEmpty() &&
                command.candidateTagsCount == 0 && !command.useRulePaths && command.fixedDestinationIp.isEmpty() &&
                command.ticket.routeSnapshotSha256.isEmpty() && command.ticket.routeSnapshotGeneration == 0L)
            check(command.ticket.source.ownerEpoch == report.getString("owner_epoch") &&
                command.ticket.source.artifactSha256.removePrefix("sha256:") == report.getString("applied_artifact_sha256"))
            check(receipt.disposition == "completed" && !receipt.nativeCallsPending && receipt.target == target &&
                receipt.fixedDestinationIp == public.address && receipt.resultsCount == 2)
            val selected = receipt.resultsList.single { it.path == command.scopedSelectedCandidateReference }
            val original = receipt.resultsList.single { it.path != command.scopedSelectedCandidateReference }
            check(selected.contextValid && selected.actualAdapter == "DIRECT" && selected.actualChainList.firstOrNull() == "DIRECT" &&
                selected.layersList.any { it.name == "tls" && it.outcome == "verified" } && selected.certificateSha256.matches(Regex("[0-9a-f]{64}")) &&
                selected.layersList.any { it.name == "http" && it.outcome == "verified" } && selected.httpStatus == 200 && selected.bodyComplete &&
                selected.bodyBytes == contract.bodyLimit && selected.bodySha256 == contract.bodySha256 &&
                selected.httpContractId == AndroidTargetVerificationCodec.httpContractID(command))
            check(original.contextValid && original.actualAdapter == lab.proxyName && original.layersCount == 2 &&
                original.layersList[0].name == "adapter" && original.layersList[0].outcome == "returned_connection" &&
                original.layersList[1].name == "tls" && original.layersList[1].outcome == "failed" && !original.bodyComplete)
            check(receipt.hasRuleExplanation() && receipt.ruleExplanation.status == "available" && receipt.ruleExplanation.matchedIndex == 0 &&
                receipt.ruleExplanation.originalPath == lab.proxyName && receipt.ruleExplanation.configurationRevision == configuration &&
                receipt.ruleExplanation.matchedFingerprint.isNotEmpty() &&
                receipt.ruleExplanation.laterList.any { it.index == 1 && it.path == "DIRECT" && it.predicateResult == "matches" })
        }
        fun business(label: String) {
            budget()
            val row = public.request(label, lab.timeoutMS, onConnected = {}, onTransportConnected = { value ->
                val flow = captureFlow(value.getInt("application_local_port"))
                value.put("native_flow", flow)
                val meta = flow.getJSONObject("metadata")
                check(flow.getJSONArray("chains").getString(0) == lab.proxyName &&
                    meta.getString("routeOwnerEpoch") == report.getString("owner_epoch") &&
                    meta.getString("routeOriginalAdapter") == lab.proxyName && meta.getString("routeMatchedAdapter") == lab.proxyName &&
                    meta.getString("routeResolutionKind") == "concrete_rule" && meta.getString("routeResolutionMode") == "rule" &&
                    meta.getString("routeRuleSpace") == "main" && meta.getBoolean("routeRuleIndexKnown") && meta.getInt("routeRuleIndex") == 0)
            })
            requests.put(row); publish()
            check(row.has("native_flow") && row.optBoolean("application_tcp_connected") && !row.getBoolean("success") &&
                row.getString("failure_phase") == "tls_identity" && !row.optBoolean("tls_identity_verified") && row.getString("http_request_state") == "not_started")
            budget()
        }
        fun noRepairs() {
            fun envelope(execute: ExecuteRequest) = RequestEnvelope.newBuilder().setProtocolVersion(1)
                .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT).setRequestId("p8-read:${UUID.randomUUID()}")
                .setDeadlineUnixMs(System.currentTimeMillis() + 10_000L).setExecute(execute).build()
            val temporary = envelope(ExecuteRequest.newBuilder().setReadRuntimeTemporaryTargetRoute(ReadRuntimeTemporaryTargetRouteRequest.newBuilder()
                .setTargetSlot(RuntimeTemporaryTargetSlotSelector.newBuilder().setProfileId(profile).setTarget(target))).build())
            val persistent = envelope(ExecuteRequest.newBuilder().setReadRuntimePersistentRepairs(ReadRuntimePersistentRepairsRequest.newBuilder().setProfileId(profile)).build())
            for ((label, request) in listOf("no_temporary_records" to temporary, "no_persistent_records" to persistent)) {
                unchanged(); val row = JSONObject().put("label", label).put("request_base64", b64(request)); reads.put(row); publish()
                val response = if (label == "no_temporary_records") host.temporaryTargetRouteExchange(request) else host.persistentRepairExchange(request)
                row.put("response_base64", b64(response)); publish(); check(!response.hasError())
                if (label == "no_temporary_records") check(response.execute.readRuntimeTemporaryTargetRoute.complete && response.execute.readRuntimeTemporaryTargetRoute.recordsCount == 0)
                else check(response.execute.readRuntimePersistentRepairs.complete && response.execute.readRuntimePersistentRepairs.recordsCount == 0)
                unchanged()
            }
        }
        val gates = LinkedBlockingQueue<Gate>(1)
        fun gate(name: String, driver: AndroidScopedRepairFlutterUiDriver) {
            driver.p8Record(name)
            val next = Gate(name); gates.put(next)
            while (!next.done.await(50, TimeUnit.MILLISECONDS)) check(SystemClock.elapsedRealtime() < absoluteDeadline && !Thread.currentThread().isInterrupted)
            next.failure.get()?.let { throw IllegalStateException("original P8 checkpoint failed; no next UI action", it) }
        }
        try {
            val grant = scoped.confirmRuleGrant(target, "p8-explicit-rule-test-setup", SystemClock.elapsedRealtime() + 30_000L)
            absoluteDeadline = SystemClock.elapsedRealtime() + 420_000L
            result.put("explicit_setup_grant_not_user_consent", true).put("setup_grant_id", grant.record.recordId)
                .put("setup_grant_sha256", grant.record.identitySha256); publish()
            check(!selectedRead("cold_before_UI").targetFound) { "target already hot; cannot relabel cold" }
            val driver = AndroidScopedRepairFlutterUiDriver(lab, absoluteDeadline, independentJourney = { d ->
                d.p8Foreground(report.getString("owned_source_name")); gate("cold_before_input", d)
                d.p8Tap("访问", "Activity"); d.p8Tap("检查一个地址", "Check an address")
                d.p8Field(listOf("域名或 IP 地址", "Domain or IP address"), public.host, setOf("", public.host))
                d.p8Read("输入访问地址，检查连接与证书。开始前不会发送请求。", "Enter an address to check its connection and certificate. No request is sent until you start.")
                gate("cold_unsubmitted", d)
                d.p8Tap("返回", "Back"); d.p8Tap("检查一个地址", "Check an address")
                d.p8Field(listOf("域名或 IP 地址", "Domain or IP address"), public.host, setOf("", public.host))
                gate("cold_reopened_without_begin", d)
                d.p8Tap("返回", "Back"); gate("prepare_hot_h1", d)
                d.p8Tap("重新读取", "Reload records"); d.p8TapTarget(); d.p8Unknown(); gate("hot_details_unknown", d)
                d.p8Tap("返回", "Back"); d.p8TapTarget(); d.p8Unknown(); gate("hot_details_reopened_no_probe", d)
                d.p8ComparisonForm(); gate("form_ready_before_independent_h2", d)
                d.p8BeginOnce(); gate("await_original_ui_ticket", d)
                d.p8Read("检查完成", "Check complete"); d.p8Read("证书检查失败", "Certificate check failed")
                d.p8Read("指定内容校验通过", "Specified content verified")
                d.p8Read("本次验证先命中第 1 条规则", "This check first matched rule 1", prefix = true)
                d.p8Read("后面的第 2 条规则也符合这个目标", "Later rule 2 also fits this target", prefix = true)
                d.p8Read("检查不会修改线路。应用是否恢复，仍需回到原应用确认。", "Checks do not change routes. Return to the original app to confirm whether it works.")
                gate("wait_real_explanation_expiry_without_rpc", d)
                d.p8Read("配置、网络或有效期已变化，这次规则解释已失效。", "The configuration, network or validity window changed. This explanation is no longer current.")
                gate("before_back_original_ticket", d)
                d.p8Tap("返回", "Back")
                d.p8Tap("查看", "Review", "核对操作", "Review operation")
                d.p8Tap("查看验证详情", "View verification details")
                d.p8Read("检查完成", "Check complete"); d.p8Read("指定内容校验通过", "Specified content verified")
                d.p8Read("这里是原请求记录，尚未用当前连接重新验证。", "These are the original request records; they have not been reverified on the current connection.")
                d.p8Read("配置、网络或有效期已变化，这次规则解释已失效。", "The configuration, network or validity window changed. This explanation is no longer current.")
                gate("reopened_same_ticket_read_only", d)
                d.p8Tap("完成并返回", "Done and return"); gate("done_acknowledged_original", d)
                d.p8Complete()
            })
            actor = driver; driver.start()
            while (true) {
                budget(); driver.checkHealthy()
                val next = gates.poll(50, TimeUnit.MILLISECONDS)
                if (next == null) {
                    if (!driver.stateEvidence().getBoolean("worker_alive")) break
                    continue
                }
                try {
                    val name = next.name
                    if (name == "cold_before_input") baseline = AndroidControlV1UsageTracker.snapshot()
                    val fact = JSONObject().put("stage", name).put("at_unix_ms", System.currentTimeMillis())
                    var checkpointCounts: AndroidControlV1UsageSnapshot? = null
                    when (name) {
                        "cold_before_input", "cold_unsubmitted", "cold_reopened_without_begin" -> {
                            counters(0, 0, 0); check(pending() == initialSlot)
                            val page = selectedRead(name); check(!page.targetFound)
                            fact.put("selected_page_protobuf_base64", b64(page)).put("actual_target_absent", true)
                            if (name == "cold_reopened_without_begin") result.put("cold_before_first_business_or_UI_Begin", true)
                        }
                        "prepare_hot_h1" -> {
                            counters(0, 0, 0); business("p8-H1-ordinary-history-after-real-cold-UI")
                            val end = minOf(absoluteDeadline, SystemClock.elapsedRealtime() + 8_000L)
                            var found = false
                            do {
                                val page = selectedRead("h1-observe")
                                if (page.targetFound) { found = true; fact.put("selected_page_protobuf_base64", b64(page)); break }
                                SystemClock.sleep(100)
                            } while (SystemClock.elapsedRealtime() < end)
                            check(found) { "actual H1 not retained; cannot claim hot" }
                        }
                        "hot_details_unknown", "hot_details_reopened_no_probe" -> {
                            counters(0, 0, 0); check(pending() == initialSlot)
                            val page = selectedRead(name); check(page.targetFound)
                            check(page.itemsList.none { it.target.hasRecentResult() && it.target.recentResult.outcome == "success" &&
                                it.target.recentResult.level in setOf("tls", "http", "application") }) { "raw transport promoted to app success" }
                            fact.put("selected_page_protobuf_base64", b64(page)).put("no_qualified_application_success", true)
                        }
                        "form_ready_before_independent_h2" -> {
                            counters(0, 0, 0); business("p8-H2-new-source-before-single-Begin")
                            val before = counters(0, 0, 0); checkpointCounts = before
                            beforeBeginContextReads = count(before, "CONTEXT")
                        }
                        "await_original_ui_ticket" -> {
                            do {
                                budget(); val slot = pending()
                                if (slot.hasIntent()) {
                                    check(slot.intent.hasVerification() && slot.intent.verification.profileId == profile && slot.intent.verification.target == target)
                                    if (originalIntent == null) { originalIntent = slot.intent; originalSlot = slot }
                                    else check(originalIntent == slot.intent && originalSlot == slot)
                                    val receipt = queryOriginal()
                                    if (receipt.disposition == "completed" && !receipt.nativeCallsPending) {
                                        assertComparison(receipt); originalReceipt = receipt
                                        explanationUntil = receipt.ruleExplanation.validUntilUnixMs
                                        val request = VerifyRuntimeTargetRequest.newBuilder().setQuery(checkNotNull(originalIntent).verification.ticket).build()
                                        result.put("ui_scoped_verification_request_protobuf_base64", b64(request))
                                            .put("ui_scoped_verification_response_protobuf_base64", b64(receipt))
                                            .put("ui_native_comparison_json_raw", result.getString("last_original_native_json")); publish(); break
                                    }
                                }
                                SystemClock.sleep(100)
                            } while (SystemClock.elapsedRealtime() < absoluteDeadline)
                            check(originalReceipt != null)
                            val originalCounts = counters(1, 1, 0)
                            val contextReads = count(originalCounts, "CONTEXT")
                            check(contextReads >= checkNotNull(beforeBeginContextReads) + 1L) { "actual UI Start did not read its own CONTEXT after the form checkpoint" }
                            originalContextReads = contextReads; checkpointCounts = originalCounts
                            fact.put("original_intent_protobuf_base64", b64(checkNotNull(originalIntent)))
                                .put("terminal_receipt_protobuf_base64", b64(checkNotNull(originalReceipt)))
                        }
                        "wait_real_explanation_expiry_without_rpc" -> {
                            counters(1, 1, 0); check(pending() == originalSlot)
                            val before = AndroidControlV1UsageTracker.snapshot()
                            val wall = System.currentTimeMillis(); val mono = SystemClock.elapsedRealtimeNanos()
                            check(explanationUntil > wall && explanationUntil - wall <= 30_000L)
                            // Actual existing Flutter expiry timer; no product/Core/Native query in this interval.
                            while (System.currentTimeMillis() <= explanationUntil) {
                                check(SystemClock.elapsedRealtime() < absoluteDeadline); SystemClock.sleep(25)
                            }
                            val endMono = SystemClock.elapsedRealtimeNanos(); val endWall = System.currentTimeMillis()
                            val elapsed = (endMono - mono) / 1_000_000L
                            check(kotlin.math.abs((endWall - wall) - elapsed) <= 250L)
                            val after = AndroidControlV1UsageTracker.snapshot()
                            check(after.verificationActionAttempts == before.verificationActionAttempts &&
                                after.mutationRefAttempts == before.mutationRefAttempts && after.targetIntentActionAttempts == before.targetIntentActionAttempts)
                            checkpointCounts = after
                            unchanged(); fact.put("expiry_before_counts", scalar(before)).put("expiry_after_counts", scalar(after))
                                .put("wait_start_elapsed_realtime_ns", mono).put("wait_end_elapsed_realtime_ns", endMono)
                                .put("wait_end_unix_ms", endWall)
                                .put("original_valid_until_unix_ms", explanationUntil).put("wait_start_unix_ms", wall)
                                .put("wait_elapsed_realtime_ms", elapsed).put("no_verification_or_write_RPC_in_expiry_interval", true).put("existing_background_read_RPC_not_disabled", true)
                        }
                        "before_back_original_ticket" -> {
                            beforeBack = counters(1, 1, 0); val slot = pending(); check(slot == originalSlot)
                            fact.put("pending_snapshot_protobuf_base64", b64(slot))
                                .put("original_ticket_protobuf_base64", b64(checkNotNull(originalReceipt).ticket))
                        }
                        "reopened_same_ticket_read_only" -> {
                            val before = checkNotNull(beforeBack)
                            check(pending() == originalSlot)
                            val receipt = queryOriginal(); val original = checkNotNull(originalReceipt)
                            check(receipt.ticket == original.ticket && receipt.resultsList == original.resultsList &&
                                receipt.disposition == original.disposition && !receipt.nativeCallsPending &&
                                receipt.hasRuleExplanation() && receipt.ruleExplanation.status == "unavailable" &&
                                receipt.ruleExplanation.reasonCode == "source_changed_or_expired")
                            // Direct Mihomo query is not a tracker QUERY, but Flutter may concurrently query.
                            // Sample after all reads once and use this same instance for both emitted fields.
                            val after = counters(1, 1, 0); checkpointCounts = after
                            check(after.verificationActionAttempts["BEGIN"] == before.verificationActionAttempts["BEGIN"] &&
                                count(after, "CONTEXT") == count(before, "CONTEXT") &&
                                after.mutationRefAttempts == before.mutationRefAttempts && after.targetIntentActionAttempts == before.targetIntentActionAttempts)
                            fact.put("before_back_counts", scalar(before)).put("after_reopen_counts", scalar(after))
                                .put("original_ticket_protobuf_base64", b64(original.ticket)).put("pending_snapshot_protobuf_base64", b64(checkNotNull(originalSlot)))
                                .put("read_only_receipt_protobuf_base64", b64(receipt)).put("query_may_increase", true)
                        }
                        "done_acknowledged_original" -> {
                            counters(1, 1, 1); val slot = pending(); check(!slot.hasIntent())
                            val receipt = queryOriginal(); check(receipt.disposition == "completed" && !receipt.nativeCallsPending)
                            fact.put("post_snapshot_protobuf_base64", b64(slot)).put("read_only_receipt_protobuf_base64", b64(receipt))
                        }
                        else -> error("unknown P8 checkpoint")
                    }
                    fact.put("at_unix_ms", System.currentTimeMillis())
                        .put("scalar_counts", scalar(checkpointCounts ?: AndroidControlV1UsageTracker.snapshot()))
                    evidence.checkpoint(name, fact); publish()
                } catch (checkpointFailure: Throwable) {
                    next.failure.set(checkpointFailure); throw checkpointFailure
                } finally { next.done.countDown() }
            }
            val joined = driver.stopAndJoin(); joinedActor = joined.threadTerminated
            check(joined.threadTerminated && joined.actorFailure == null && joined.stopFailure == null && joined.evidence.getBoolean("actions_completed"))
            check(originalReceipt != null && !pending().hasIntent()); counters(1, 1, 1); noRepairs()
            val eventsFile = File(lab.directory, "framework-ui-events.json")
            check(eventsFile.isFile && eventsFile.length() in 1..2L * 1024 * 1024)
            evidence.retainUIEvents(eventsFile.readBytes()); eventsRetained = true
            result.put("UI_thread_join", joined.evidence).put("passed", true)
                .put("cold_hot_details_TLS_content_unknown_next_step_Back_same_ticket", true); publish()
        } catch (caught: Throwable) {
            failure = caught; unknown = true; result.put("passed", false).put("failure_class", caught.javaClass.name)
            throw caught
        } finally {
            val joined = actor?.stopAndJoin(); if (joined != null) joinedActor = joinedActor || joined.threadTerminated
            result.put("actor_thread_terminated", joinedActor)
            val partialEvents = File(lab.directory, "framework-ui-events.json")
            if (joinedActor && !eventsRetained && partialEvents.isFile && partialEvents.length() in 1..2L * 1024 * 1024) {
                try { evidence.retainUIEvents(partialEvents.readBytes()); eventsRetained = true }
                catch (saveFailure: Throwable) { if (failure == null) throw saveFailure else failure.addSuppressed(saveFailure) }
            }
            // Unknown never causes UI ACK/Cancel or automatic lifecycle cleanup.
            val settled = !unknown && joinedActor && originalReceipt != null && !pending().hasIntent()
            result.put("owned_diagnostics_settled", settled).put("owned_route_mutations_cleanup_complete", settled)
            if (settled) {
                try {
                    scoped.revokeOwnedGrants("p8-original-setup-grant-cleanup", minOf(absoluteDeadline, SystemClock.elapsedRealtime() + 60_000L))
                    result.put("owned_setup_grants_cleanup_complete", true)
                } catch (cleanup: Throwable) {
                    result.put("owned_setup_grants_cleanup_complete", false)
                    if (failure == null) throw cleanup else failure.addSuppressed(cleanup)
                }
            } else result.put("owned_setup_grants_cleanup_complete", false)
            evidence.retainedFlowEvidence(result); publish()
        }
    }
}
