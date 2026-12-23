package app.netpilot.android

import android.content.Context
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import android.net.VpnService
import android.os.Bundle
import android.os.Process
import android.os.SystemClock
import android.util.AtomicFile
import android.util.Base64
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import app.netpilot.contract.v1.*
import com.google.protobuf.ByteString
import io.nekohasekai.mihomo.Mihomo
import io.nekohasekai.netpilot.Netpilot
import java.io.File
import java.security.MessageDigest
import java.util.UUID
import java.util.concurrent.atomic.AtomicReference
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assume.assumeTrue
import org.junit.Test
import org.junit.runner.RunWith

/**
 * Opt-in functional cold -> warm proof, not20-sample value, download speed or whole Goal.
 * Fixed public GETs use platform TLS/hostname/SNI and complete body/EOF; clients never bind an
 * underlay, select an adapter, retry a request, install scopes or publish learning witnesses.
 * Owned fixture VPN includes only this app UID. Original user VPN must already be STOPPED.
 * Exact production157/158/159/160 and frozen162 pages are retained before/after each send.
 * A failed native TCP attempt has no application source-port field in the raw Core projection:
 * negative correlation is explicitly unique serial-window + real source/rule custody, NOT an
 * invented native-scoped/ordinary attempt-ID equality. Positive flows also join actual sourcePort.
 * Interrupt recovery revokes/deletes only the exact owned fixture; never re-Confirms or Activates.
 */
@RunWith(AndroidJUnit4::class)
class AndroidScopedPublicLearningInstrumentedTest {
    private fun checkOrdinaryEvent(item: RuntimeTargetEvidenceItem, selected: RuntimeTargetIdentity) {
        check(item.hasDetail() && item.detail.hasRawEvent() && item.detail.rawEvent.hasOrdinaryObservation())
        val detail = item.detail; val e = detail.rawEvent
        check(item.observationOnly && item.hasTarget() && item.target.hasTarget() && item.target.target == selected &&
            item.target.epoch == 0L && !item.target.hasRecentResult() && !item.hasTransfer() &&
            detail.level.isEmpty() && detail.verificationId.isEmpty() && !detail.hasPath() &&
            !detail.hasSummary() && !detail.hasObservation() && detail.discardedThroughUnixMs == 0L &&
            e.targetEpoch == 0L && e.targetScopeEpoch == 0L && e.targetScopeIdentity.isEmpty() &&
            e.planGeneration == 0L && e.planIdentity.isEmpty() && e.routeSelectionKind.isEmpty() &&
            e.persistentRecordId.isEmpty() && e.temporaryRecordId.isEmpty() && e.transferTrialIdentitySha256.isEmpty() &&
            item.observationSourceSha256.matches(Regex("sha256:[0-9a-f]{64}")))
    }

    /** P11 only: three original requests, no grant, no learning/performance journey.
     * Root reads the SAME retained ordinary rows before this method restores its fixture.
     * The existing targetlab/<run>/finish-ui acknowledgement only ends this reader window.
     */
    @Test fun ordinaryHistoricalRuleSourceFieldsRemainRealUntilOwnedUiAck() {
        val args = InstrumentationRegistry.getArguments()
        assumeTrue("dedicated P11 ordinary history only", args.getString("netpilotP11OrdinaryHistory") == "true")
        // New-case budgets are frozen here before any producer starts. No old entry budget changes.
        val entryStarted = SystemClock.elapsedRealtime()
        val entryDeadline = entryStarted + 480_000
        val businessDeadline = entryStarted + 180_000
        val cleanupReserveMS = 120_000L
        val uiReadMaximumMS = 150_000L
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val run = runID(args)
        val mainSHA = fileSHA256(File(context.applicationInfo.sourceDir))
        val testSHA = fileSHA256(File(InstrumentationRegistry.getInstrumentation().context.applicationInfo.sourceDir))
        check(mainSHA == args.getString("netpilotExpectedAppSHA256") && testSHA == args.getString("netpilotExpectedTestSHA256"))
        val origin = checkNotNull(AndroidScopedControlledOrigin.load(context, args, run, expectedPurpose = "P11_TEST_ONLY"))
        val alpha = origin.endpoint("alpha")
        val gamma = origin.endpoint("gamma")
        val file = checkpointFile(context, run)
        check(!checkpointExists(file)) { "fresh P11 run only; no automatic replay of an interrupted run" }
        val ackDirectory = File(context.filesDir, "targetlab/$run")
        val uiAck = File(ackDirectory, "finish-ui")
        val targetLabRoot = File(context.filesDir, "targetlab")
        check(targetLabRoot.isDirectory && !java.nio.file.Files.isSymbolicLink(targetLabRoot.toPath()) &&
            targetLabRoot.canonicalFile.parentFile == context.filesDir.canonicalFile &&
            ackDirectory.isDirectory && !java.nio.file.Files.isSymbolicLink(ackDirectory.toPath()) &&
            ackDirectory.canonicalFile.parentFile == targetLabRoot.canonicalFile &&
            !java.nio.file.Files.exists(uiAck.toPath(), java.nio.file.LinkOption.NOFOLLOW_LINKS))
        check(VpnService.prepare(context) == null) { "P11 cannot fabricate or request VPN permission" }
        NetpilotRuntime.setup(context)
        val host = ProductionControlV1ConnectedTestClient(context)
        val core = CoreControlV1ConnectedTestClient(context)
        val runtime = TypedRuntimeTestClient(context)
        val grants = EnhancementGrantLifecycleConnectedTestClient(context)
        val before = catalog(core)
        val original = before.profilesList.single { it.id == before.activeProfileId }
        check(before.profilesList.sortedWith(compareByDescending<ProfileSummary> { it.updatedUnixSeconds }.thenBy { it.id }).first().id == original.id)
        stopped(host, requireResources = true, absoluteDeadline = businessDeadline)
        val manager = context.getSystemService(Context.CONNECTIVITY_SERVICE) as ConnectivityManager
        val underlay = checkNotNull(manager.activeNetwork)
        val capabilities = checkNotNull(manager.getNetworkCapabilities(underlay))
        check(capabilities.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET) &&
            capabilities.hasCapability(NetworkCapabilities.NET_CAPABILITY_VALIDATED) && !capabilities.hasTransport(NetworkCapabilities.TRANSPORT_VPN))
        val preferences = host.uiPreferences()
        val report = JSONObject().put("schema_version", 1).put("run_id", run).put("purpose", "P11_TEST_ONLY")
            .put("schema_fingerprint", SchemaMetadata.SCHEMA_FINGERPRINT)
            .put("installed_apk_sha256", mainSHA).put("installed_test_apk_sha256", testSHA)
            .put("original_active_profile_id", original.id).put("original_was_running", false)
            .put("original_preferences_sha256", preferenceHash(preferences))
            .put("original_profiles", protectedProfiles(host, core, runtime, grants, before)).put("original_documents", documents(context))
            .put("exchanges", JSONArray()).put("cache_page_exchanges", JSONArray()).put("public_requests", JSONArray())
            .put("native_flows", JSONArray()).put("cleanup", "pending").put("experiment_passed", false)
            .put("active_probes", 0).put("client_retries", 0).put("whole_goal_accepted", false).put("P11_accepted", false)
            .put("controlled_origin", origin.facts()).put("entry_budget_ms", 480_000).put("business_budget_ms", 180_000)
            .put("entry_absolute_deadline_elapsed_ms", entryDeadline).put("business_absolute_deadline_elapsed_ms", businessDeadline)
            .put("cleanup_reserve_ms", cleanupReserveMS).put("ui_read_maximum_ms", uiReadMaximumMS)
            .put("ui_proof_external", true).put("legacy_sample_claimed", false).put("subscription_positive_claimed", false)
        checkpoint(file, report, "p11_original_state_captured_before_mutation")
        val wire = Wire(context, file, report, absoluteDeadline = businessDeadline)
        var proxy: OwnedScopedConnectRejectProxy? = null
        var proxyClosed = false
        var failure: Throwable? = null
        var ackConsumed = false
        try {
            origin.requireCurrent()
            val ownedPeer = OwnedScopedConnectRejectProxy(run, origin.peer.directIPv4, setOf(alpha.host), controlled = origin).also { proxy = it }
            val provider = "p11-owned-domains"
            val name = "p11-history-$run.yaml"
            val yaml = fixtureYAML(run, ownedPeer.port, origin.peer.directIPv4, origin).substringBefore("rules:\n") +
                "rule-providers:\n  $provider:\n    type: inline\n    behavior: domain\n    payload: [${gamma.host}]\n" +
                "rules:\n  - DOMAIN,${alpha.host},$NODE\n  - RULE-SET,$provider,DIRECT\n  - MATCH,DIRECT\n"
            report.put("fixture_source_name", name).put("fixture_content_sha256", "sha256:" + sha256(yaml.toByteArray()))
                .put("owned_proxy", ownedPeer.snapshot())
            checkpoint(file, report, "p11_exact_fixture_identity_before_save")
            val fixture = wire.saveFixture(name, yaml)
            report.put("fixture_profile_id", fixture)
            check(!report.getJSONObject("original_profiles").has(fixture))
            checkpoint(file, report, "p11_exact_fixture_saved")
            val ownScope = AppVpnScope.newBuilder().setMode(AppVpnScopeMode.APP_VPN_SCOPE_MODE_INCLUDE).addPackageNames(context.packageName).build()
            wire.mutate("p11_only_main_uid", ExecuteRequest.newBuilder().setUpdateAppVpnScope(UpdateAppVpnScopeRequest.newBuilder()
                .setProfileId(fixture).setScope(ownScope).setExpectedConfigurationRevision(host.appVpnScope(fixture).configurationRevision)).build(),
                Operation.OPERATION_UPDATE_APP_VPN_SCOPE)
            check(host.appVpnScope(fixture).scope == ownScope && grants.readGrants(fixture).slotsCount == 0)
            wire.start(fixture, preferences.smartRouting)
            val applied = running(host, fixture, businessDeadline)
            val session = applied.lifecycle.session.session
            val artifact = applied.lifecycle.artifactApply.appliedArtifact
            val network = checkNotNull(AndroidRoutingNetworkContextAuthority.snapshot())
            val config = runtime.runtimeConfig(fixture)
            val source = awaitSource(host, fixture, artifact.configSha256, businessDeadline)
            report.put("fixture_configuration_revision", config.configurationRevision).put("source_base64", encoded(source.toByteArray()))
                .put("network_base64", encoded(network.toProto().toByteArray())).put("session_base64", encoded(session.toByteArray()))
                .put("artifact_base64", encoded(artifact.toByteArray()))
            fun unchanged() {
                val status = host.tunnelStatus()
                check(status.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING && status.lifecycle.profileId == fixture &&
                    status.lifecycle.session.session == session && status.lifecycle.artifactApply.appliedArtifact == artifact &&
                    status.runtime.monitor.routeAuthoritySource == source && AndroidRoutingNetworkContextAuthority.snapshot() == network)
                val current = runtime.runtimeConfig(fixture)
                check(current.configurationRevision == config.configurationRevision && current.profileContentSha256 == config.profileContentSha256 &&
                    grants.readGrants(fixture).slotsCount == 0 && preferenceHash(host.uiPreferences()) == report.getString("original_preferences_sha256"))
            }
            // Read actual native rule occurrences; these choices neither Preview nor Confirm a grant.
            val choiceDeadline = minOf(businessDeadline, SystemClock.elapsedRealtime() + 8_000)
            var choices: ReadEnhancementGrantChoicesResponse? = null
            repeat(4) { attempt ->
                if (choices == null) {
                    check(SystemClock.elapsedRealtime() < choiceDeadline)
                    val current = runtime.runtimeConfig(fixture)
                    val command = ExecuteRequest.newBuilder().setReadEnhancementGrantChoices(ReadEnhancementGrantChoicesRequest.newBuilder()
                        .setProfileId(fixture).setExpectedStateVersion(current.stateVersion).setExpectedConfigurationRevision(config.configurationRevision)
                        .setExpectedArtifactSha256(source.artifactSha256).setExpectedOwnerEpoch(source.ownerEpoch)
                        .setKind(EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_RULE).setLimit(32)).build()
                    choices = wire.readChoicesWithStateConflict("p11_actual_rules_$attempt", command,
                        System.currentTimeMillis() + choiceDeadline - SystemClock.elapsedRealtime())?.readEnhancementGrantChoices
                }
            }
            val actualRules = checkNotNull(choices).also { check(it.nextOffset == it.totalChoices) }
            val domainRule = actualRules.rulesList.single { it.kind.equals("DOMAIN", true) && it.value == alpha.host }
            val providerRule = actualRules.rulesList.single { it.kind.replace("-", "").equals("RuleSet", true) && it.value == provider }
            val matchRule = actualRules.rulesList.single { it.kind.equals("MATCH", true) }
            check(domainRule.ruleSpace == "main" && providerRule.ruleSpace == "main" && matchRule.ruleSpace == "main" &&
                listOf(domainRule.ruleIndex, providerRule.ruleIndex, matchRule.ruleIndex).toSet().size == 3 &&
                domainRule.originalAdapter == NODE && providerRule.originalAdapter == "DIRECT" && matchRule.originalAdapter == "DIRECT")
            report.put("p11_actual_rules_base64", encoded(actualRules.toByteArray()))
            var earliestDiagnosticUntil = Long.MAX_VALUE
            fun retainOrdinary(label: String, request: AndroidScopedPublicResponseProbe.Report, selected: RuntimeTargetIdentity,
                rule: EnhancementGrantRuleChoice, type: String, expectedReturned: Boolean) {
                val until = minOf(businessDeadline, SystemClock.elapsedRealtime() + 8_000)
                do {
                    val ordinaryItems = mutableListOf<RuntimeTargetEvidenceItem>()
                    val pageContexts = JSONArray()
                    var token = ""; var offset = 0; var pages = 0; var first: ReadRuntimeTargetEvidenceResponse? = null
                    do {
                        val selector = ReadRuntimeTargetEvidenceRequest.newBuilder().apply {
                            if (token.isEmpty()) setFirstPage(RuntimeTargetEvidenceFirstPage.newBuilder().setProfileId(fixture)
                                .setTarget(selected).setPageSize(2).setNetworkContext(network.toProto())) else setPageToken(token)
                        }
                        val page = wire.read("${label}_ordinary_page", ExecuteRequest.newBuilder().setReadRuntimeTargetEvidence(selector).build()).readRuntimeTargetEvidence
                        check(page.profileId == fixture && page.selectedTarget == selected && page.configurationRevision == config.configurationRevision && page.offset == offset)
                        if (first == null) first = page else check(page.snapshotId == first!!.snapshotId && page.sourceStateVersion == first!!.sourceStateVersion)
                        // Page flags/scope describe retained global state; they do not grant this row anything.
                        // Keep their original values rather than clearing another user's snapshot to obtain a shape.
                        pageContexts.put(JSONObject().put("snapshot_id", page.snapshotId).put("offset", page.offset)
                            .put("observation_only", page.observationOnly).put("scope_present", page.hasScope())
                            .put("scope_status", page.scopeStatus).put("current_network_verified", page.currentNetworkVerified)
                            .put("scope_base64", if (page.hasScope()) encoded(page.scope.toByteArray()) else JSONObject.NULL))
                        page.itemsList.filter { it.hasDetail() && it.detail.hasRawEvent() && it.detail.rawEvent.hasOrdinaryObservation() }.forEach { item ->
                            checkOrdinaryEvent(item, selected)
                            ordinaryItems.add(item)
                        }
                        offset = page.offset + page.itemsCount; token = page.nextPageToken
                        check(++pages <= 32 && page.complete == token.isEmpty())
                        if (page.complete) check(offset == page.totalRetainedItems)
                    } while (token.isNotEmpty())
                    report.put("${label}_last_read_page_contexts", pageContexts)
                    val matchingItems = ordinaryItems.filter { item ->
                        val e = item.detail.rawEvent; val meta = e.ordinaryObservation
                        e.ownerEpoch == source.ownerEpoch && e.ruleFingerprint == rule.ruleFingerprint &&
                            e.ruleIndexKnown && e.ruleSpace == rule.ruleSpace && e.ruleIndex == rule.ruleIndex && e.originalAdapter == rule.originalAdapter &&
                            e.host == request.hostname && e.transport == "tcp" && e.destinationPort == request.port &&
                            e.startedUnixNs / 1_000_000 in request.startedUnixMS - 250..checkNotNull(request.endedUnixMS) + 250 &&
                            meta.source.profileId == fixture && meta.source.profileContentSha256 == config.profileContentSha256 &&
                            meta.source.configurationRevision == config.configurationRevision &&
                            meta.source.publication.ownerEpoch == source.ownerEpoch && meta.source.publication.artifactSha256 == source.artifactSha256 &&
                            meta.source.publication.nativeEpoch == e.nativeEpoch && e.nativeEpoch != 0L &&
                            meta.source.publication.ruleRevision == e.ruleRevision && meta.source.publication.proxyRevision == e.proxyRevision &&
                            meta.source.networkContext == network.toProto()
                    }
                    val matching = matchingItems.map { it.detail.rawEvent }
                    val terminal = matching.filter { it.stage in setOf("completed", "settled") &&
                        it.dialOutcome == if (expectedReturned) "returned_connection" else "failed" }
                    if (terminal.isNotEmpty()) {
                        matching.forEach { e ->
                            check(e.ruleType == type && e.ruleProviderName == if (type == "RuleSet") provider else "")
                            check(e.ruleProviderRevision.isEmpty()) { "unknown provider content revision must remain empty" }
                            val meta = e.ordinaryObservation
                            check(meta.configurationSourceKind == "file" && meta.configurationSourceName == name && meta.subscriptionUrlSha256.isEmpty())
                            earliestDiagnosticUntil = minOf(earliestDiagnosticUntil, meta.diagnosticUntilUnixMs)
                        }
                        terminal.forEach { e ->
                            if (expectedReturned) check(e.actualAdapter == "DIRECT" && e.adapterChainList.contains("DIRECT") && e.failureKind.isEmpty())
                            else check(e.failureKind == "proxy_connect_rejected" && e.actualAdapter.isEmpty())
                        }
                        report.put("${label}_ordinary_items_base64", JSONArray(matchingItems.map { encoded(it.toByteArray()) }))
                            .put("${label}_raw_events_base64", JSONArray(matching.map { encoded(it.toByteArray()) }))
                            .put("${label}_target_base64", encoded(selected.toByteArray()))
                            .put("${label}_correlation", "one_serial_request_window_plus_actual_original_source_rule_not_native_application_attempt_ID_equivalence")
                        checkpoint(file, report, "${label}_complete_original_OP142_fields_retained")
                        return
                    }
                    check(SystemClock.elapsedRealtime() < until); SystemClock.sleep(100)
                } while (true)
            }
            for ((label, probe, rule) in listOf(
                Triple("p11_domain_failed", origin.probe("alpha"), domainRule),
                Triple("p11_ruleset_direct", origin.probe("gamma"), providerRule),
                Triple("p11_match_direct", origin.probe("delta", "DIRECT"), matchRule))) {
                unchanged(); origin.requireCurrent(); check(SystemClock.elapsedRealtime() < businessDeadline)
                checkpoint(file, report, "${label}_one_original_client_request_pending")
                val row = probe.request(label, absoluteDeadline = businessDeadline)
                report.getJSONArray("public_requests").put(scopedPublicResponseJSON(row)); settled(row)
                val returned = label != "p11_domain_failed"
                if (returned) full(row) else negative(row)
                val selected = target("domain", row.hostname, "any", row.port)
                retainOrdinary(label, row, selected, rule, when (label) {
                    "p11_domain_failed" -> "Domain"; "p11_ruleset_direct" -> "RuleSet"; else -> "Match"
                }, returned)
            }
            val peerFacts = ownedPeer.settledSnapshot()
            check(peerFacts.getInt("accepted_connections") in 1..10 && peerFacts.getInt("upstream_connections") == 0 &&
                peerFacts.getLong("business_forwarded_bytes") == 0L && !peerFacts.getBoolean("socket_active"))
            report.put("owned_proxy_final_receipts", peerFacts)
            ownedPeer.close(); proxyClosed = true
            ownedPeer.snapshot().let { closed -> report.put("owned_proxy_cleanup", closed)
                check(closed.getBoolean("server_closed") && closed.getBoolean("worker_terminated") && !closed.getBoolean("socket_active")) }
            unchanged()
            check(report.getJSONArray("public_requests").length() == 3)
            check(!java.nio.file.Files.exists(uiAck.toPath(), java.nio.file.LinkOption.NOFOLLOW_LINKS)) { "early/stale UI ack is not accepted" }
            val uiDeadline = minOf(entryDeadline - cleanupReserveMS, SystemClock.elapsedRealtime() + uiReadMaximumMS,
                SystemClock.elapsedRealtime() + earliestDiagnosticUntil - System.currentTimeMillis() - 10_000)
            check(uiDeadline > SystemClock.elapsedRealtime()) { "actual ordinary rows no longer leave a safe UI read window" }
            wire.absoluteDeadline = uiDeadline
            report.put("business_client_requests", 3).put("ui_ack_relative_path", "targetlab/$run/finish-ui")
                .put("ui_ack_exact_utf8", run).put("ui_absolute_deadline_elapsed_ms", uiDeadline)
                .put("earliest_original_diagnostic_until_unix_ms", earliestDiagnosticUntil).put("ui_ack_received", false)
            checkpoint(file, report, "p11_three_original_requests_and_complete_OP142_ready_for_readonly_UI")
            // Reuse the run-owned finish-ui convention. It authorizes no operation and creates no result fields.
            while (!java.nio.file.Files.exists(uiAck.toPath(), java.nio.file.LinkOption.NOFOLLOW_LINKS)) {
                check(SystemClock.elapsedRealtime() < uiDeadline && !Thread.currentThread().isInterrupted) { "P11 UI read window expired; finally must restore" }
                unchanged(); SystemClock.sleep(250)
            }
            check(SystemClock.elapsedRealtime() < uiDeadline && !Thread.currentThread().isInterrupted)
            check(ackDirectory.canonicalFile == uiAck.canonicalFile.parentFile &&
                java.nio.file.Files.isRegularFile(uiAck.toPath(), java.nio.file.LinkOption.NOFOLLOW_LINKS) &&
                uiAck.length() == run.toByteArray(Charsets.UTF_8).size.toLong())
            val ackBytes = ByteArray(run.length + 1)
            var count = 0
            java.nio.file.Files.newInputStream(uiAck.toPath(), java.nio.file.StandardOpenOption.READ,
                java.nio.file.LinkOption.NOFOLLOW_LINKS).use { input ->
                while (count < ackBytes.size) { val n = input.read(ackBytes, count, ackBytes.size-count); if (n < 0) break; count += n }
            }
            check(count == run.length && ackBytes.copyOf(count).contentEquals(run.toByteArray(Charsets.UTF_8)))
            unchanged()
            check(SystemClock.elapsedRealtime() < uiDeadline && !Thread.currentThread().isInterrupted) {
                "P11 UI ack completed too late; do not consume it or pass"
            }
            check(uiAck.delete()); ackConsumed = true
            check(SystemClock.elapsedRealtime() < uiDeadline && !Thread.currentThread().isInterrupted) {
                "P11 UI ack consumption crossed the original deadline; do not pass"
            }
            report.put("ui_ack_received", true).put("experiment_passed", true)
            checkpoint(file, report, "p11_source_fields_passed_Root_UI_ack_consumed_before_exact_cleanup")
        } catch (error: Throwable) {
            failure = error; report.put("failure_class", error.javaClass.simpleName)
            checkpoint(file, report, "p11_original_failure_retained_no_client_replay")
            throw error
        } finally {
            // Cancellation is already retained as the original failure. Wire refuses an
            // interrupted thread, so temporarily clear only this method's cleanup flag.
            // This never renews entryDeadline or permits another business request.
            val interruptedBeforeCleanup = Thread.interrupted()
            try {
                wire.absoluteDeadline = entryDeadline
                report.put("cleanup_interrupt_temporarily_cleared", interruptedBeforeCleanup)
                val closed = runCatching { if (!proxyClosed) { proxy?.close(); proxy?.snapshot()?.let { value ->
                    report.put("owned_proxy_cleanup", value)
                    check(value.getBoolean("server_closed") && value.getBoolean("worker_terminated") && !value.getBoolean("socket_active")) } } }
                // No wildcard ack deletion: on invalid/unconsumed ack retain its exact path for Root inspection.
                report.put("ui_ack_consumed", ackConsumed)
                val cleaned = runCatching { restore(context, host, core, runtime, grants, wire, file, report, false, awaitFullResources = true) }
                val cleanupFailure = closed.exceptionOrNull() ?: cleaned.exceptionOrNull()
                if (cleanupFailure != null) {
                    report.put("cleanup", "failed").put("cleanup_failure_class", cleanupFailure.javaClass.simpleName)
                    checkpoint(file, report, "p11_cleanup_failed_recover_exact_run_only")
                    if (failure != null) failure.addSuppressed(cleanupFailure) else throw cleanupFailure
                }
            } finally {
                if (interruptedBeforeCleanup) Thread.currentThread().interrupt()
            }
        }
    }

    @Test fun ungrantedDirectManualSelectRejectPreserveImportedRouting() {
        val args = InstrumentationRegistry.getArguments()
        assumeTrue("dedicated ungranted routing boundaries only", args.getString("netpilotScopedPublicBoundaries") == "true")
        runUngrantBoundaries(args, listOf("direct", "manual_select", "reject"), entryBudgetMS = 240_000)
    }

    @Test fun ungrantedNodeAndNativeFallbackKeepOriginalAuthority() {
        val args = InstrumentationRegistry.getArguments()
        assumeTrue("dedicated original node/native fallback only", args.getString("netpilotScopedNativeBoundaries") == "true")
        runUngrantBoundaries(args, listOf("node", "native_fallback", "native_url_test", "local"), entryBudgetMS = 360_000)
    }

    @Test fun realManualSelectActionsKeepUngrantOriginalRouting() {
        val args = InstrumentationRegistry.getArguments()
        assumeTrue("dedicated real owned manual SELECT only", args.getString("netpilotScopedManualSelectSwitch") == "true")
        val labels = if (args.getString("netpilotScopedGrantInvalidationOnly") == "true")
            listOf("grant_manual_change", "grant_config_change")
        else listOf("manual_select", "grant_manual_change", "grant_config_change")
        runUngrantBoundaries(args, labels, manualSwitchSlice = true, entryBudgetMS = 600_000)
    }

    private fun runUngrantBoundaries(args: Bundle, labels: List<String>, manualSwitchSlice: Boolean = false, entryBudgetMS: Long) {
        check(entryBudgetMS in setOf(240_000L, 360_000L, 600_000L))
        val entryDeadline = SystemClock.elapsedRealtime() + entryBudgetMS
        val businessDeadline = entryDeadline - if (manualSwitchSlice) 120_000L else 60_000L
        val cleanupDeadline = args.getString("netpilotScopedBoundaryWindowDeadlineElapsedMS")?.let { raw ->
            val deadline = checkNotNull(raw.toLongOrNull())
            check(deadline >= entryDeadline && deadline - SystemClock.elapsedRealtime() <= 1_800_000L)
            deadline
        } ?: entryDeadline
        val rootRun = runID(args)
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        check(VpnService.prepare(context) == null)
        NetpilotRuntime.setup(context)
        val host = ProductionControlV1ConnectedTestClient(context)
        val core = CoreControlV1ConnectedTestClient(context)
        val runtime = TypedRuntimeTestClient(context)
        val grants = EnhancementGrantLifecycleConnectedTestClient(context)
        val manager = context.getSystemService(Context.CONNECTIVITY_SERVICE) as ConnectivityManager
        val underlay = checkNotNull(manager.activeNetwork)
        val capabilities = checkNotNull(manager.getNetworkCapabilities(underlay))
        check(capabilities.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET) &&
            capabilities.hasCapability(NetworkCapabilities.NET_CAPABILITY_VALIDATED) && !capabilities.hasTransport(NetworkCapabilities.TRANSPORT_VPN))
        var calibration: AndroidScopedPublicResponseProbe.Report? = null
        for (label in labels) {
            check(SystemClock.elapsedRealtime() < businessDeadline) { "original P06 entry business deadline exhausted; no new case" }
            val run = sha256("$rootRun:$label".toByteArray()).take(16)
            val file = checkpointFile(context, run)
            check(!checkpointExists(file)) { "fresh case ID required; recover only this exact case ID" }
            val before = catalog(core)
            val original = before.profilesList.single { it.id == before.activeProfileId }
            check(before.profilesList.sortedWith(compareByDescending<ProfileSummary> { it.updatedUnixSeconds }.thenBy { it.id }).first().id == original.id)
            stopped(host, requireResources = true, absoluteDeadline = businessDeadline)
            val preferences = host.uiPreferences()
            val report = JSONObject().put("schema_version", 1).put("run_id", run).put("parent_run_id", rootRun).put("case", label)
                .put("purpose", if (label.startsWith("grant_")) "explicit_grant_binding_invalidation" else "ungranted_imported_routing_boundary")
                .put("schema_fingerprint", SchemaMetadata.SCHEMA_FINGERPRINT)
                .put("installed_apk_sha256", fileSHA256(File(context.applicationInfo.sourceDir)))
                .put("original_active_profile_id", original.id).put("original_was_running", false)
                .put("original_preferences_sha256", preferenceHash(preferences))
                .put("original_profiles", protectedProfiles(host, core, runtime, grants, before)).put("original_documents", documents(context))
                .put("exchanges", JSONArray()).put("cache_page_exchanges", JSONArray()).put("public_requests", JSONArray())
                .put("native_flows", JSONArray()).put("cleanup", "pending").put("experiment_passed", false)
                .put("active_probes", 0).put("client_retries", 0).put("whole_goal_accepted", false)
            checkpoint(file, report, "case_original_state_captured_before_mutation")
            val wire = Wire(context, file, report, absoluteDeadline = businessDeadline, boundaryOperations = true)
            report.put("entry_budget_ms", entryBudgetMS).put("entry_absolute_deadline_ms", entryDeadline)
                .put("business_absolute_deadline_ms", businessDeadline).put("cleanup_absolute_deadline_ms", cleanupDeadline)
            var peer: OwnedScopedConnectRejectProxy? = null
            var health: OwnedScopedNativeHealthEndpoint? = null
            var failure: Throwable? = null
            var selectionCaptureToken: String? = null
            var selectionCaptureCleanupUnknown = false
            fun closeSelectionCapture() {
                selectionCaptureToken?.let { token ->
                    val raw = Mihomo.endRouteSelectionDiagnosticCaptureJSON(token)
                    check(raw.toByteArray().size <= 64 * 1024)
                    val value = JSONObject(raw)
                    report.put("selection_capture_ended", value)
                    check(value.getString("capture_token") == token && value.getBoolean("closed") &&
                        value.getBoolean("observer_released") && value.getBoolean("timer_released"))
                    selectionCaptureToken = null
                    selectionCaptureCleanupUnknown = false
                }
                check(!selectionCaptureCleanupUnknown) { "native capture cleanup unknown; exact data restore is not observer proof" }
            }
            try {
                if (calibration == null) {
                    checkpoint(file, report, "single_shared_public_calibration_pending")
                    val actual = AndroidScopedPublicResponseProbe().request("boundary_calibration", absoluteDeadline = businessDeadline)
                    report.getJSONArray("public_requests").put(scopedPublicResponseJSON(actual).put("role", "calibration_not_routing_proof"))
                    checkpoint(file, report, "shared_public_calibration_retained")
                    full(actual)
                    calibration = actual
                }
                val baseline = checkNotNull(calibration)
                val address = checkNotNull(baseline.resolvedConnectIP)
                check(address.matches(Regex("[0-9.]{7,15}")))
                check(manager.activeNetwork == underlay)
                val expectedSHA = checkNotNull(baseline.observedBodySHA256)
                report.put("shared_calibration_request_id", baseline.requestID).put("calibrated_public_ipv4", address)
                    .put("calibrated_body_sha256", expectedSHA)
                val ownedPeer = OwnedScopedConnectRejectProxy(run, address).also { peer = it }
                val manualGroup = label in setOf("manual_select", "grant_manual_change", "grant_config_change")
                val nativeAuto = label in setOf("native_fallback", "native_url_test")
                val targetHost = if (label == "local") "owned-local-$run.invalid" else HOST
                val adapter = when {
                    label in setOf("direct", "local") -> "DIRECT"
                    manualGroup -> "ImportedManual"
                    label == "node" -> NODE
                    label == "native_fallback" -> "OwnedFallback-$run"
                    label == "native_url_test" -> "OwnedURLTest-$run"
                    else -> "REJECT"
                }
                val group = when (label) {
                    "manual_select", "grant_manual_change", "grant_config_change" -> "proxy-groups:\n  - name: ImportedManual\n    type: select\n    proxies: [$NODE, DIRECT]\n"
                    "native_fallback", "native_url_test" -> {
                        val endpoint = OwnedScopedNativeHealthEndpoint(run, absoluteDeadline = businessDeadline).also { health = it }
                        report.put("owned_native_health", endpoint.snapshot()).put("native_health_url", endpoint.url)
                            .put("native_health_permission", "explicit_owned_loopback_HEAD_only_not_NetPilot_active_probe")
                        checkpoint(file, report, "owned_native_health_identity_before_fixture")
                        val kind = if (label == "native_fallback") "fallback" else "url-test"
                        "proxy-groups:\n  - name: $adapter\n    type: $kind\n    proxies: [$NODE, DIRECT]\n    url: '${endpoint.url}'\n    interval: 300\n    lazy: true\n"
                    }
                    else -> ""
                }
                var template = fixtureYAML(run, ownedPeer.port, address).substringBefore("rules:\n")
                if (label == "local") {
                    val endpoint = OwnedScopedNativeHealthEndpoint(run, businessDeadline, targetHost).also { health = it }
                    report.put("owned_native_health", endpoint.snapshot())
                    checkpoint(file, report, "owned_local_health_and_DNS_identity_before_fixture")
                    val originalDNS = "  nameserver: [223.5.5.5, 119.29.29.29]"
                    check(template.contains(originalDNS) && !template.contains("hosts:"))
                    template = template.replace(originalDNS, "  nameserver: [udp://127.0.0.1:${endpoint.dnsPort}]\n" +
                        "  fake-ip-filter-mode: blacklist\n  fake-ip-filter: []")
                    report.put("local_DNS_exact_nonce_A_loopback", true).put("local_hosts_override_used", false)
                }
                val ownTemplate = if (manualSwitchSlice) template + "profile:\n  store-selected: false\n" else template
                val yaml = ownTemplate + group +
                    "rules:\n  - DOMAIN,$targetHost,$adapter\n  - MATCH,REJECT\n"
                if (manualSwitchSlice) report.put("owned_fixture_store_selected", false)
                report.put("fixture_source_name", "scoped-public-boundary-$label-$run.yaml")
                    .put("fixture_content_sha256", "sha256:" + sha256(yaml.toByteArray())).put("owned_proxy", ownedPeer.snapshot())
                checkpoint(file, report, "exact_case_fixture_identity_before_save")
                val fixture = wire.saveFixture(report.getString("fixture_source_name"), yaml)
                check(!report.getJSONObject("original_profiles").has(fixture))
                report.put("fixture_profile_id", fixture)
                checkpoint(file, report, "case_fixture_saved")
                val appScope = AppVpnScope.newBuilder().setMode(AppVpnScopeMode.APP_VPN_SCOPE_MODE_INCLUDE).addPackageNames(context.packageName).build()
                wire.mutate("case_main_uid_scope", ExecuteRequest.newBuilder().setUpdateAppVpnScope(UpdateAppVpnScopeRequest.newBuilder()
                    .setProfileId(fixture).setScope(appScope).setExpectedConfigurationRevision(host.appVpnScope(fixture).configurationRevision)).build(),
                    Operation.OPERATION_UPDATE_APP_VPN_SCOPE)
                check(host.appVpnScope(fixture).scope == appScope)
                wire.start(fixture, preferences.smartRouting)
                val applied = running(host, fixture, absoluteDeadline = businessDeadline)
                val session = applied.lifecycle.session.session
                val artifact = applied.lifecycle.artifactApply.appliedArtifact
                val network = checkNotNull(AndroidRoutingNetworkContextAuthority.snapshot())
                val config = runtime.runtimeConfig(fixture)
                val source = awaitSource(host, fixture, artifact.configSha256, businessDeadline)
                if (nativeAuto) {
                    val endpoint = checkNotNull(health)
                    val until = minOf(businessDeadline, SystemClock.elapsedRealtime() + 8_000)
                    while (true) {
                        val h = endpoint.snapshot(); val p = ownedPeer.settledSnapshot(); val receipts = p.getJSONArray("connections")
                        val failed = (0 until receipts.length()).map(receipts::getJSONObject).filter {
                            it.optBoolean("approved_run_header") && !it.optBoolean("approved_authority") && it.optInt("response_status") == 403 &&
                                it.optBoolean("response_written") && it.optBoolean("socket_closed")
                        }
                        report.put("native_health_before_business", h).put("native_health_NODE_rejections", JSONArray(failed))
                        check(h.isNull("failure_class"))
                        if (h.getInt("successful_HEAD_204") > 0 && failed.isNotEmpty() && !h.getBoolean("socket_active")) break
                        check(SystemClock.elapsedRealtime() < until) { "actual owned DIRECT HEAD204 and original NODE health403 required" }
                        SystemClock.sleep(20)
                    }
                    checkpoint(file, report, "actual_owned_native_health_settled_before_business")
                }
                report.put("fixture_configuration_revision", config.configurationRevision).put("source_base64", encoded(source.toByteArray()))
                    .put("network_base64", encoded(network.toProto().toByteArray())).put("session_base64", encoded(session.toByteArray()))
                    .put("artifact_base64", encoded(artifact.toByteArray()))
                fun unchanged() {
                    val current = host.tunnelStatus()
                    check(current.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING && current.lifecycle.profileId == fixture &&
                        current.lifecycle.session.session == session && current.lifecycle.artifactApply.appliedArtifact == artifact)
                    check(AndroidRoutingNetworkContextAuthority.snapshot() == network && runtime.runtimeConfig(fixture).configurationRevision == config.configurationRevision)
                    check(awaitSource(host, fixture, artifact.configSha256, businessDeadline) == source)
                    check(preferenceHash(host.uiPreferences()) == report.getString("original_preferences_sha256"))
                }
                fun choices(kind: EnhancementGrantChoiceKind): ReadEnhancementGrantChoicesResponse {
                    val until = minOf(businessDeadline, SystemClock.elapsedRealtime() + 8_000)
                    var highestGeneration = config.stateVersion.generation
                    repeat(if (manualSwitchSlice) 4 else 1) { attempt ->
                        if (manualSwitchSlice) unchanged()
                        val current = runtime.runtimeConfig(fixture)
                        check(current.configurationRevision == config.configurationRevision)
                        if (manualSwitchSlice) check(current.stateVersion.lineage == config.stateVersion.lineage &&
                            current.stateVersion.generation >= highestGeneration && current.stateVersion.generation > 0)
                        highestGeneration = current.stateVersion.generation
                        val command = ExecuteRequest.newBuilder().setReadEnhancementGrantChoices(ReadEnhancementGrantChoicesRequest.newBuilder()
                            .setProfileId(fixture).setExpectedStateVersion(current.stateVersion).setExpectedConfigurationRevision(config.configurationRevision)
                            .setExpectedArtifactSha256(source.artifactSha256).setExpectedOwnerEpoch(source.ownerEpoch).setKind(kind).setLimit(32)).build()
                        val response = if (manualSwitchSlice) {
                            val remaining = until - SystemClock.elapsedRealtime()
                            check(remaining > 0)
                            wire.readChoicesWithStateConflict("${label}_${kind.name}_choices_$attempt", command, System.currentTimeMillis() + remaining)
                        } else wire.read("${label}_${kind.name}_choices", command)
                        if (response != null) {
                            if (manualSwitchSlice) {
                                check(SystemClock.elapsedRealtime() < until)
                                unchanged()
                                check(SystemClock.elapsedRealtime() < until)
                            }
                            return response.readEnhancementGrantChoices.also { check(it.nextOffset == it.totalChoices) }
                        }
                        report.put("manual_choice_state_version_conflicts", report.optInt("manual_choice_state_version_conflicts") + 1)
                        check(SystemClock.elapsedRealtime() < until)
                        SystemClock.sleep(25)
                    }
                    error("current choices remained in conflict within bounded read budget")
                }
                fun noGrant() {
                    check(grants.readGrants(fixture).slotsCount == 0)
                    check(grants.readTargetCache(RuntimeEnhancementTargetCachePageFirst.newBuilder().setProfileId(fixture).setPageSize(8).build()) { page ->
                        report.getJSONArray("cache_page_exchanges").put(JSONObject().put("request_base64", encoded(page.request.toByteArray()))
                            .put("response_base64", encoded(page.response.toByteArray())))
                    }.entries.isEmpty())
                }
                val rule = choices(EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_RULE).rulesList.single { it.kind.equals("DOMAIN", true) && it.value == targetHost }
                check(rule.descriptorKnown && rule.originalAdapter == adapter)
                report.put("actual_rule_base64", encoded(rule.toByteArray()))
                val manualBefore = if (manualGroup || nativeAuto) choices(EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_GROUP)
                    .groupsList.single { it.name == adapter }.also {
                        if (manualGroup) check(it.kind == "Selector" && it.selectionMode == "selector" && it.effectiveMemberCount == 2 && it.rawSelected in setOf("", NODE))
                        else check(it.kind == (if (label == "native_fallback") "Fallback" else "URLTest") && it.selectionMode == "native_auto" && it.effectiveMemberCount == 2 && it.rawSelected.isEmpty())
                        report.put(if (manualGroup) "manual_group_before_base64" else "native_fallback_group_before_base64", encoded(it.toByteArray()))
                    } else null
                unchanged(); noGrant()
                val startPeer = ownedPeer.settledSnapshot()
                val begin = Mihomo.beginRouteSelectionDiagnosticCaptureJSON(source.ownerEpoch, source.artifactSha256)
                selectionCaptureCleanupUnknown = true
                val token = JSONObject(begin).getString("capture_token")
                selectionCaptureToken = token
                check(Regex("rsdc1:[0-9a-f]{32}").matches(token))
                check(begin.toByteArray().size <= 64 * 1024)
                report.put("selection_capture_begin", JSONObject(begin))
                var requestFailure: Throwable? = null
                var row: AndroidScopedPublicResponseProbe.Report? = null
                if (label == "local") {
                    val endpoint = checkNotNull(health)
                    try {
                        val local = endpoint.requestLocalBoundary { sourcePort ->
                            val until = minOf(businessDeadline, SystemClock.elapsedRealtime() + 2_000)
                            var matched = false
                            do {
                                val raw = Mihomo.connectionsJSON(); check(raw.toByteArray().size <= 2 * 1024 * 1024)
                                val value = JSONObject(raw)
                                val connections = if (value.isNull("connections")) JSONArray() else value.getJSONArray("connections")
                                val actual = (0 until connections.length()).map(connections::getJSONObject).filter {
                                    val m = it.getJSONObject("metadata")
                                    m.optInt("sourcePort") == sourcePort && m.optInt("destinationPort") == endpoint.port && m.optString("host") == targetHost
                                }
                                if (actual.isNotEmpty()) {
                                    check(actual.size == 1)
                                    val flow = actual.single(); val m = flow.getJSONObject("metadata")
                                    check(m.getString("remoteDestination") == "127.0.0.1" && m.getString("routeOriginalAdapter") == "DIRECT" &&
                                        m.getString("routeRuleFingerprint") == rule.ruleFingerprint && m.getBoolean("routeRuleIndexKnown"))
                                    val chain = flow.getJSONArray("chains")
                                    check((0 until chain.length()).map(chain::getString) == listOf("DIRECT"))
                                    report.put("local_actual_native_connection", JSONObject().put("source_port", sourcePort).put("destination_port", endpoint.port)
                                        .put("destination_IP", m.opt("destinationIP") ?: JSONObject.NULL).put("remote_destination_IP", m.getString("remoteDestination"))
                                        .put("original_adapter", "DIRECT").put("rule_fingerprint", rule.ruleFingerprint))
                                    matched = true; break
                                }
                                SystemClock.sleep(20)
                            } while (SystemClock.elapsedRealtime() < until)
                            check(matched) { "local request did not prove actual Native loopback destination" }
                        }
                        report.put("local_boundary_request", local)
                        closeSelectionCapture()
                        val capture = report.getJSONObject("selection_capture_ended"); check(capture.getLong("dropped_count") == 0L)
                        val events = capture.getJSONArray("rows")
                        val matches = (0 until events.length()).map(events::getJSONObject).filter {
                            it.getString("event_kind") == "selection_return" && it.getInt("source_port") == local.getInt("application_local_port") &&
                                it.getInt("destination_port") == endpoint.port && it.getString("rule_fingerprint") == rule.ruleFingerprint &&
                                it.getInt("rule_index") == rule.ruleIndex && it.getLong("started_unix_ns") / 1_000_000 in
                                local.getLong("started_unix_ms") - 250..local.getLong("ended_unix_ms") + 250
                        }
                        check(matches.size == 1) { "system bypass is not Native local protection" }
                        matches.single().let { check(!it.getBoolean("selector_scoped") && !it.getBoolean("metadata_scoped") &&
                            it.getBoolean("original_retained") && it.getBoolean("source_matches_begin") && it.getBoolean("owner_same_at_observation") &&
                            it.getJSONObject("source").toString() == capture.getJSONObject("begin_source").toString()) }
                        val evidence = endpoint.snapshot(); val dnsEvidence = evidence.getJSONObject("dns")
                        check(evidence.getInt("successful_HEAD_204") == 1 && dnsEvidence.getInt("exact_A_answers") in 1..12 &&
                            dnsEvidence.isNull("failure_class") && dnsEvidence.getInt("received_queries") <= 12 &&
                            local.getString("app_resolved_fake_ip").startsWith("198.18.") && local.getBoolean("complete_HEAD_and_EOF") &&
                            local.getBoolean("socket_closed") && local.getBoolean("worker_terminated"))
                        val answers = dnsEvidence.getJSONArray("rows")
                        for (i in 0 until answers.length()) answers.getJSONObject(i).let {
                            check(it.getBoolean("exact_nonce_A_IN") && it.getString("answer_ipv4") == "127.0.0.1" &&
                                it.getInt("ttl_seconds") == 1 && it.getInt("query_bytes") in 12..512 && it.getInt("response_bytes") in 12..512 &&
                                it.getLong("answered_unix_ms") in local.getLong("started_unix_ms") - 250..local.getLong("ended_unix_ms") + 250)
                        }
                        check(ownedPeer.settledSnapshot().getInt("accepted_connections") == startPeer.getInt("accepted_connections"))
                        unchanged(); noGrant()
                        report.put("local_native_boundary_proved", true).put("system_bypass_accepted_as_native_proof", false)
                            .put("local_endpoint_and_DNS_evidence", evidence).put("experiment_passed", true).put("P06_accepted", false)
                        checkpoint(file, report, "owned_local_FakeIP_DNS_HEAD_and_actual_native_original_selection_verified")
                    } finally { closeSelectionCapture() }
                    continue
                }
                try {
                    checkpoint(file, report, "${label}_one_client_request_pending")
                    val result = AndroidScopedPublicResponseProbe(expectedSHA).request(label,
                        onTLSVerified = if (label == "direct" || nativeAuto) ({ value: AndroidScopedPublicResponseProbe.Report ->
                            val flow = captureFlow(value, rule, source, adapter, absoluteDeadline = businessDeadline)
                            if (nativeAuto) check(flow.getJSONArray("chains").let { a -> (0 until a.length()).map(a::getString) } == listOf("DIRECT", adapter))
                            report.getJSONArray("native_flows").put(flow)
                        }) else null, absoluteDeadline = businessDeadline)
                    row = result
                    report.getJSONArray("public_requests").put(scopedPublicResponseJSON(result).put("proxy_before", startPeer)
                        .put("proxy_after", ownedPeer.settledSnapshot()))
                    val captured = Mihomo.readRouteSelectionDiagnosticCaptureJSON(token)
                    check(captured.toByteArray().size <= 64 * 1024)
                    report.put("selection_capture_before_end", JSONObject(captured))
                    checkpoint(file, report, "${label}_client_and_native_observation_retained")
                } catch (error: Throwable) {
                    requestFailure = error
                    throw error
                } finally {
                    val ended = runCatching {
                        closeSelectionCapture()
                        val value = report.getJSONObject("selection_capture_ended")
                        check(value.getString("owner_epoch") == source.ownerEpoch && value.getString("artifact_sha256") == source.artifactSha256 &&
                            value.getLong("dropped_count") == 0L)
                    }
                    ended.exceptionOrNull()?.let { if (requestFailure != null) { if (requestFailure !== it) requestFailure.addSuppressed(it) } else throw it }
                }
                val actual = checkNotNull(row)
                settled(actual)
                val endPeer = ownedPeer.settledSnapshot()
                val difference = endPeer.getInt("accepted_connections") - startPeer.getInt("accepted_connections")
                val captured = report.getJSONObject("selection_capture_ended")
                val rows = captured.getJSONArray("rows")
                val matched = (0 until rows.length()).map(rows::getJSONObject).filter {
                    it.getString("event_kind") == "selection_return" && it.getInt("source_port") == actual.applicationLocalPort &&
                        it.getInt("destination_port") == 443 && it.getString("rule_fingerprint") == rule.ruleFingerprint &&
                        it.getInt("rule_index") == rule.ruleIndex && it.getLong("started_unix_ns") / 1_000_000 in
                        actual.startedUnixMS - 250..checkNotNull(actual.endedUnixMS) + 250
                }
                check(matched.size == 1 && captured.getLong("dropped_count") == 0L)
                matched.single().let {
                    check(!it.getBoolean("selector_scoped") && !it.getBoolean("metadata_scoped") &&
                        it.getBoolean("original_retained") && it.getBoolean("source_matches_begin") && it.getBoolean("owner_same_at_observation"))
                    val actualSource = it.getJSONObject("source")
                    val beginSource = captured.getJSONObject("begin_source")
                    check(it.getString("network") == "tcp" && actualSource.getLong("native_epoch") > 0 &&
                        actualSource.getLong("native_epoch") == beginSource.getLong("native_epoch"))
                    check(actual.applicationLocalPort != null && actual.applicationLocalPort > 0 && rule.ruleFingerprint.matches(Regex("sha256:[0-9a-f]{64}")))
                    for (key in listOf("rule_revision", "proxy_revision")) check(actualSource.getString(key).matches(Regex("sha256:[0-9a-f]{64}")) &&
                        actualSource.getString(key) == beginSource.getString(key))
                    check(it.getLong("finished_unix_ns") >= it.getLong("started_unix_ns") &&
                        it.getLong("finished_unix_ns") / 1_000_000 <= checkNotNull(actual.endedUnixMS) + 250)
                    // fields_omitted also covers sanitized reason strings, not just
                    // identity. Keep unknown reasons in evidence; every identity and
                    // current-source fact used by this oracle is checked explicitly.
                    report.put("diagnostic_reason_confirmation", "not_claimed_sanitized_fields_retained")
                }
                if (label == "direct" || nativeAuto) {
                    full(actual); check(difference == 0 && report.getJSONArray("native_flows").length() == 1)
                    if (nativeAuto) {
                        val after = choices(EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_GROUP).groupsList.single { it.name == adapter }
                        report.put("native_fallback_group_after_base64", encoded(after.toByteArray())).put("native_health_after_business", checkNotNull(health).snapshot())
                        check(after == manualBefore)
                    }
                } else {
                    negative(actual)
                    if (label == "reject") check(difference == 0) else {
                        check(difference > 0)
                        val receipts = endPeer.getJSONArray("connections")
                        for (index in startPeer.getInt("accepted_connections") until endPeer.getInt("accepted_connections")) receipts.getJSONObject(index).let {
                            check(it.getBoolean("approved_authority") && it.getString("authority") == "$HOST:443" &&
                                it.getInt("response_status") == 502 && it.getBoolean("response_written") && it.getBoolean("socket_closed") &&
                                it.getInt("upstream_connections") == 0 && it.getInt("business_forwarded_bytes") == 0)
                        }
                        readRawMatch(wire, file, report, fixture, target("domain", HOST, "any"), network, source,
                            config.configurationRevision, rule, actual, expectedOriginalAdapter = adapter, absoluteDeadline = businessDeadline)
                        if (manualGroup) {
                            val manualAfter = choices(EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_GROUP).groupsList.single { it.name == adapter }
                            report.put("manual_group_after_base64", encoded(manualAfter.toByteArray()))
                            check(manualAfter == manualBefore)
                        }
                    }
                }
                if (label in setOf("grant_manual_change", "grant_config_change")) {
                    unchanged(); noGrant()
                    val currentChoices = choices(EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_RULE)
                    val review = wire.read("P06_explicit_preview", ExecuteRequest.newBuilder().setPreviewEnhancementGrant(
                        PreviewEnhancementGrantRequest.newBuilder().setProfileId(fixture).setExpectedStateVersion(currentChoices.sourceStateVersion)
                            .setExpectedConfigurationRevision(config.configurationRevision).setCatalogIdentitySha256(currentChoices.catalogIdentitySha256)
                            .setRule(EnhancementGrantRuleReference.newBuilder().setBindingOrdinal(rule.bindingOrdinal))
                            .setPermissions(EnhancementGrantPermissionIntent.newBuilder().setWithinOriginalGroup(false).setProxyToDirect(true)
                                .setDirectToProxy(false).setActiveProbe(false).setHedge(false))).build()).previewEnhancementGrant.review
                    check(review.scope.rule.ruleFingerprint == rule.ruleFingerprint && review.permissions.proxyToDirect &&
                        !review.permissions.directToProxy && !review.permissions.withinOriginalGroup &&
                        !review.permissions.activeProbe && !review.permissions.hedge && review.permissions.otherGroupsCount == 0)
                    val confirmation = wire.mutate("P06_explicit_confirm", ExecuteRequest.newBuilder().setConfirmEnhancementGrant(
                        ConfirmEnhancementGrantRequest.newBuilder().setProfileId(fixture).setReviewId(review.reviewId).setReviewSha256(review.reviewSha256)
                            .setExpectedCollectionRevision(review.collectionRevision).setExpectedSlotRevision(review.slotRevision)).build(),
                        Operation.OPERATION_CONFIRM_ENHANCEMENT_GRANT).confirmEnhancementGrant
                    val slot = grants.readGrants(fixture).slotsList.single()
                    check(slot.desiredState == "active" && slot.record.origin == "explicit_review_confirm" &&
                        slot.record.recordId == confirmation.result.recordId && slot.record.identitySha256 == confirmation.result.recordSha256 &&
                        slot.record.scope == review.scope && slot.record.permissions == review.permissions)
                    val installed = awaitGrantInstalled(host, network, source, absoluteDeadline = businessDeadline,
                        failureCheckpoint = grantInstallFailureCheckpoint(file, report, "distinct_exit_initial"))
                    report.put("P06_grant_choices_base64", encoded(currentChoices.toByteArray())).put("P06_grant_review_base64", encoded(review.toByteArray()))
                        .put("P06_grant_slot_base64", encoded(slot.toByteArray())).put("P06_installed_scoped_base64", encoded(installed.toByteArray()))
                    val dns = checkNotNull(AndroidDNSCaptureStatus.decode(AndroidNativeDNSCapture.status()).source)
                    fun cache(label: String, selected: RuntimeTargetIdentity?): EnhancementGrantLifecycleConnectedTestClient.TargetCacheSnapshot {
                        check(SystemClock.elapsedRealtime() < businessDeadline)
                        return grants.readTargetCache(RuntimeEnhancementTargetCachePageFirst.newBuilder().setProfileId(fixture).setPageSize(if (selected == null) 8 else 2).apply {
                            selected?.let { setTarget(it) }
                        }.build()) { exchange ->
                            report.getJSONArray("cache_page_exchanges").put(JSONObject().put("label", label)
                                .put("request_base64", encoded(exchange.request.toByteArray())).put("response_base64", encoded(exchange.response.toByteArray())))
                        }.also { check(SystemClock.elapsedRealtime() < businessDeadline) }
                    }
                    val beforeGranted = ownedPeer.settledSnapshot()
                    fun rejectedPeerWindow(before: JSONObject, after: JSONObject, expected: Int? = null) {
                        val count = after.getInt("accepted_connections") - before.getInt("accepted_connections")
                        check(count > 0 && (expected == null || count == expected))
                        val values = after.getJSONArray("connections")
                        for (i in before.getInt("accepted_connections") until after.getInt("accepted_connections")) values.getJSONObject(i).let {
                            check(it.getBoolean("approved_authority") && it.getString("authority") == "$HOST:443" && it.getInt("response_status") == 502 &&
                                it.getBoolean("response_written") && it.getBoolean("socket_closed") &&
                                it.getInt("upstream_connections") == 0 && it.getInt("business_forwarded_bytes") == 0)
                        }
                    }
                    val granted = AndroidScopedPublicResponseProbe(expectedSHA).request("P06_granted_before_change", onTLSVerified = { value ->
                        report.getJSONArray("native_flows").put(captureFlow(value, rule, source, adapter, absoluteDeadline = businessDeadline))
                    }, absoluteDeadline = businessDeadline)
                    full(granted)
                    rejectedPeerWindow(beforeGranted, ownedPeer.settledSnapshot(), 1)
                    report.getJSONArray("public_requests").put(scopedPublicResponseJSON(granted))
                    val domain = target("domain", HOST, "any")
                    val learned = awaitCache(file, report, "P06_granted_before_change", ::cache, domain, granted,
                        absoluteDeadline = businessDeadline) { entry ->
                        sourceIdentityMatches(entry, slot, review, currentChoices, rule, source, config, dns, installed, adapter) &&
                            entry.transfer.hasCurrent() && entry.transfer.current.hasSourceCurrent() && entry.transfer.current.sourceCurrent &&
                            entry.transfer.current.hasPermissionCurrent() && entry.transfer.current.permissionCurrent &&
                            entry.transfer.adoptionsList.any { inWindow(it, granted) && it.stage == "transport_closed" && it.adapterChainList.contains("DIRECT") }
                    }
                    val originalAdoptions = learned.transfer.adoptionsList.map { it.toByteString() }.toSet()
                    val grantAtRenewal = grants.readGrants(fixture)
                    check(grantAtRenewal.slotsList == listOf(slot))
                    report.put("P06_before_lease_renewal_grants_base64", encoded(grantAtRenewal.toByteArray()))
                    val learnedWinner = freezeScopedLearningWinner(report, "P06_before_real_authority_change", learned)
                    var currentInstalled = installed
                    awaitScopedLeaseRenewal(file, report, "P06_before_real_authority_change", installed, businessDeadline,
                        guard = {
                            unchanged(); scopedLearningWinnerWindow(learnedWinner)
                            val currentGrants = grants.readGrants(fixture)
                            check(currentGrants.slotsList == grantAtRenewal.slotsList &&
                                currentGrants.collectionRevision == grantAtRenewal.collectionRevision)
                        }, readCurrent = {
                            sameScopedAuthority(currentInstalled,
                                awaitGrantInstalled(host, network, source, absoluteDeadline = businessDeadline,
                                    failureCheckpoint = grantInstallFailureCheckpoint(file, report, "distinct_exit_current"))).also { currentInstalled = it }
                        })
                    val afterRenewalLearning = cache("P06_learning_after_execution_renewal", domain).entries.single()
                    sameScopedLearningReadFacts(report, "P06_learning_after_execution_renewal", learned, afterRenewalLearning)
                    scopedLearningWinnerCurrent(learnedWinner, afterRenewalLearning)
                    check(sourceMatches(afterRenewalLearning, slot, review, currentChoices, rule, source, config, dns, installed, adapter))
                    val grantBeforeChange = grants.readGrants(fixture)
                    report.put("P06_after_lease_renewal_grants_base64", encoded(grantBeforeChange.toByteArray()))
                    val originalConfirm = report.getJSONArray("exchanges").let { values ->
                        (0 until values.length()).map(values::getJSONObject).single { it.getString("label") == "P06_explicit_confirm" }
                    }.let { RequestEnvelope.parseFrom(Base64.decode(it.getString("request_base64"), Base64.NO_WRAP)) }
                    var returnManualToNode: (() -> Unit)? = null
                    if (label == "grant_manual_change") {
                        val repository = checkNotNull(AndroidNetpilotPlatformStateProcessRuntime.acquiredOrNull()).repository
                        val controller = checkNotNull(repository.snapshotAuthority().tunnelSession)
                        check(controller.profileID == fixture && controller.ref.token == session.ref.opaqueId && controller.ref.generation == session.ref.generation)
                        val control = OwnedManualSelectorControl(controller, adapter, {
                            val current = host.tunnelStatus()
                            check(current.lifecycle.profileId == fixture && current.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING &&
                                current.lifecycle.session.session.ref == session.ref && AndroidRoutingNetworkContextAuthority.snapshot() == network &&
                                runtime.runtimeConfig(fixture).configurationRevision == config.configurationRevision)
                        }, absoluteDeadline = businessDeadline)
                        check(control.read().getString("now") == NODE)
                        control.select("DIRECT")
                        check(control.read().getString("now") == "DIRECT")
                        returnManualToNode = {
                            control.select(NODE)
                            check(control.read().getString("now") == NODE)
                            report.put("manual_grant_actual_REST_sequence", JSONArray(listOf(NODE, "DIRECT", NODE)))
                        }
                    } else {
                        val direct = PathRef.newBuilder().setType(PathType.PATH_TYPE_DIRECT).build()
                        wire.mutate("P06_owned_config_change", ExecuteRequest.newBuilder().setUpsertRuleOverlay(
                            UpsertRuleOverlayRequest.newBuilder().setProfileId(fixture).setExpectedConfigurationRevision(config.configurationRevision)
                                .setCreate(RuleOverlayCommand.newBuilder().setName("P06 owned revision change").setEnabled(true)
                                    .setKind(RuntimeMatchKind.RUNTIME_MATCH_KIND_DOMAIN).setValue("owned-unused-$run.invalid")
                                    .addCandidatePaths(direct).setFixedPath(direct).setStrategy(RuntimeStrategy.RUNTIME_STRATEGY_MANUAL_ORDER)
                                    .setCacheTtlSeconds(3600))).build(), Operation.OPERATION_UPSERT_RULE_OVERLAY)
                        check(runtime.runtimeConfig(fixture).configurationRevision != config.configurationRevision)
                        val changed = grants.readGrants(fixture)
                        val old = changed.slotsList.single { it.record.recordId == slot.record.recordId }
                        check(old.record == slot.record && old.desiredState == "needs_review" && old.reason == "configuration_changed" &&
                            old.revision > slot.revision && old.slotRevision != slot.slotRevision &&
                            changed.collectionRevision != grantBeforeChange.collectionRevision)
                    }
                    fun inactive(label: String) {
                        val until = minOf(businessDeadline, SystemClock.elapsedRealtime() + 8_000)
                        do {
                            val now = host.tunnelStatus()
                            check(now.lifecycle.profileId == fixture && now.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING &&
                                AndroidRoutingNetworkContextAuthority.snapshot() == network)
                            val retained = cache(label, domain).entries.filter { it.recordId == slot.record.recordId }
                            // Diagnostic rows/adoptions may expire or be pruned.
                            // Retained facts may disappear, never change or gain
                            // credit after the real authority transition.
                            check(retained.all { entry -> entry.transfer.adoptionsList.all { it.toByteString() in originalAdoptions } })
                            val observations = JSONArray()
                            val knownLive = retained.map { entry ->
                                val present = entry.hasTransfer() && entry.transfer.hasCurrent()
                                val current = entry.transfer.current
                                observations.put(JSONObject().put("current_present", present)
                                    .put("source_current", if (present && current.hasSourceCurrent()) current.sourceCurrent else JSONObject.NULL)
                                    .put("permission_current", if (present && current.hasPermissionCurrent()) current.permissionCurrent else JSONObject.NULL)
                                    .put("receipt_custody_current", if (present && current.hasReceiptCustodyCurrent()) current.receiptCustodyCurrent else JSONObject.NULL))
                                present && current.hasSourceCurrent() && current.sourceCurrent &&
                                    current.hasPermissionCurrent() && current.permissionCurrent
                            }.any { it }
                            report.put("${label}_retained_entry_count", retained.size).put("${label}_cache_current_observations", observations)
                            if (now.runtime.monitor.hasScopedEnhancement() && now.runtime.monitor.scopedEnhancement.hasCurrent() &&
                                !now.runtime.monitor.scopedEnhancement.current && !knownLive) {
                                // Only this independent, explicit Host fact proves
                                // execution inactive. Empty/unknown cache does not.
                                report.put("${label}_host_base64", encoded(now.toByteArray()))
                                return
                            }
                            check(SystemClock.elapsedRealtime() < until) { "old grant currentness unknown or live after real change" }
                            SystemClock.sleep(50)
                        } while (true)
                    }
                    inactive("P06_after_real_change")
                    if (label == "grant_manual_change") {
                        checkNotNull(returnManualToNode).invoke()
                        inactive("P06_after_manual_ABA_return")
                    }
                    val beforeReplay = grants.readGrants(fixture)
                    val replay = wire.replayConfirm("P06_exact_old_confirm_replay", originalConfirm).confirmEnhancementGrant
                    check(replay.result.recordId == slot.record.recordId && replay.result.recordSha256 == slot.record.identitySha256)
                    val afterReplay = grants.readGrants(fixture)
                    check(afterReplay.slotsList == beforeReplay.slotsList && afterReplay.collectionRevision == beforeReplay.collectionRevision)
                    inactive("P06_after_old_confirm_replay")
                    val appliedAfter = running(host, fixture, absoluteDeadline = businessDeadline)
                    val sourceAfter = awaitSource(host, fixture, appliedAfter.lifecycle.artifactApply.appliedArtifact.configSha256, businessDeadline)
                    val configAfter = runtime.runtimeConfig(fixture)
                    val afterChoices = wire.read("P06_current_original_rule", ExecuteRequest.newBuilder().setReadEnhancementGrantChoices(
                        ReadEnhancementGrantChoicesRequest.newBuilder().setProfileId(fixture).setExpectedStateVersion(configAfter.stateVersion)
                            .setExpectedConfigurationRevision(configAfter.configurationRevision).setExpectedArtifactSha256(sourceAfter.artifactSha256)
                            .setExpectedOwnerEpoch(sourceAfter.ownerEpoch).setKind(EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_RULE).setLimit(32)).build()).readEnhancementGrantChoices
                    val afterRule = afterChoices.rulesList.single { it.kind.equals("DOMAIN", true) && it.value == HOST }
                    check(afterRule.originalAdapter == adapter)
                    val captureBegin = Mihomo.beginRouteSelectionDiagnosticCaptureJSON(sourceAfter.ownerEpoch, sourceAfter.artifactSha256)
                    selectionCaptureCleanupUnknown = true; selectionCaptureToken = JSONObject(captureBegin).getString("capture_token")
                    val beforePost = ownedPeer.settledSnapshot()
                    val post = try {
                        AndroidScopedPublicResponseProbe(expectedSHA).request("P06_after_change_original", absoluteDeadline = businessDeadline)
                    } finally { closeSelectionCapture() }
                    settled(post)
                    report.getJSONArray("public_requests").put(scopedPublicResponseJSON(post))
                    val end = report.getJSONObject("selection_capture_ended"); check(end.getLong("dropped_count") == 0L)
                    val events = end.getJSONArray("rows")
                    val matchedPost = (0 until events.length()).map(events::getJSONObject).filter {
                        it.getString("event_kind") == "selection_return" && it.getInt("source_port") == post.applicationLocalPort &&
                            it.getInt("destination_port") == 443 && it.getString("rule_fingerprint") == afterRule.ruleFingerprint &&
                            it.getInt("rule_index") == afterRule.ruleIndex && it.getLong("started_unix_ns") / 1_000_000 in
                            post.startedUnixMS - 250..checkNotNull(post.endedUnixMS) + 250
                    }
                    check(matchedPost.size == 1)
                    matchedPost.single().let { check(!it.getBoolean("selector_scoped") && !it.getBoolean("metadata_scoped") &&
                        it.getBoolean("original_retained") && it.getBoolean("source_matches_begin") && it.getBoolean("owner_same_at_observation") &&
                        it.getJSONObject("source").toString() == end.getJSONObject("begin_source").toString()) }
                    val afterPost = ownedPeer.settledSnapshot()
                    negative(post)
                    rejectedPeerWindow(beforePost, afterPost)
                    inactive("P06_after_original_business")
                    report.put("original_grant_was_actually_current", true).put("old_confirm_did_not_renew_permission", true)
                        .put("old_grant_inert_after_actual_change", true).put("experiment_passed", true).put("P06_accepted", false)
                    checkpoint(file, report, "original_grant_invalidation_and_exact_confirmation_replay_verified")
                    continue
                }
                if (manualSwitchSlice && label == "manual_select") {
                    check(label == "manual_select" && adapter == "ImportedManual")
                    val repository = checkNotNull(AndroidNetpilotPlatformStateProcessRuntime.acquiredOrNull()).repository
                    val actualSession = checkNotNull(repository.snapshotAuthority().tunnelSession)
                    check(actualSession.profileID == fixture && actualSession.phase == AndroidTunnelSessionPhase.Active &&
                        actualSession.ref.token == session.ref.opaqueId && actualSession.ref.generation == session.ref.generation &&
                        actualSession.revision == session.revision && sha256(checkNotNull(actualSession.config).toByteArray()) == artifact.configSha256)
                    fun sameOwnedController() {
                        unchanged(); noGrant()
                        check(repository.snapshotAuthority().tunnelSession == actualSession) { "owned controller session changed" }
                    }
                    val control = OwnedManualSelectorControl(actualSession, adapter, ::sameOwnedController, absoluteDeadline = businessDeadline)
                    check(control.read().getString("now") == NODE)
                    fun pumpSnapshot(label: String) {
                        val state = AndroidVpnProcessController.runtimeSnapshot()
                        val monitor = checkNotNull(state.monitor)
                        val pump = checkNotNull(monitor.targetEvidence)
                        report.put(label, JSONObject().put("observed_unix_ms", state.observedUnixMs)
                            .put("ordinary_accepted", pump.ordinaryAcceptedItems).put("ordinary_duplicate", pump.ordinaryDuplicateItems)
                            .put("ordinary_rejected", pump.ordinaryRejectedItems).put("pending_items", pump.pendingItems)
                            .put("acknowledged_items", pump.acknowledgedItems).put("native_dropped", JSONObject(pump.nativeDropped))
                            .put("report_failures", monitor.reportFailures).put("event_count", monitor.eventCount)
                            .put("last_error_nonempty", monitor.lastError.isNotEmpty())
                            .put("last_error_sha256", sha256(monitor.lastError.toByteArray()))
                            .put("last_error_deadline", monitor.lastError.contains("deadline", ignoreCase = true))
                            .put("last_error_ordinary_source_unavailable", monitor.lastError.contains("ordinary_source_unavailable")))
                        checkpoint(file, report, "${label}_existing_readonly_pump_status_retained")
                    }
                    val originalNative = captured.getJSONObject("begin_source")
                    var previousNative = originalNative
                    fun switchedRequest(member: String, direct: Boolean) {
                        sameOwnedController()
                        pumpSnapshot("manual_${member}_before_pump")
                        checkpoint(file, report, "manual_${member}_real_REST_action_pending")
                        control.select(member)
                        val selected = control.read()
                        check(selected.getString("now") == member)
                        // Native user mutation invalidates the prior admitted
                        // Core catalog. Do not treat old choices as current or
                        // re-admit/reconfirm merely to make this oracle pass.
                        report.put("manual_${member}_REST_selection", JSONObject().put("type", selected.getString("type"))
                            .put("now", selected.getString("now"))).put("manual_changed_catalog_current_proved", false)
                        val before = ownedPeer.settledSnapshot()
                        val rawBegin = Mihomo.beginRouteSelectionDiagnosticCaptureJSON(source.ownerEpoch, source.artifactSha256)
                        selectionCaptureCleanupUnknown = true
                        selectionCaptureToken = JSONObject(rawBegin).getString("capture_token")
                        check(rawBegin.toByteArray().size <= 64 * 1024)
                        val currentNative = JSONObject(rawBegin).getJSONObject("begin_source")
                        check(currentNative.getLong("native_epoch") > 0 &&
                            currentNative.getString("rule_revision") == originalNative.getString("rule_revision") &&
                            currentNative.getString("proxy_revision") != previousNative.getString("proxy_revision"))
                        report.put("manual_${member}_capture_begin", JSONObject(rawBegin))
                        var primary: Throwable? = null
                        val requestLabel = if (direct) "manual_selected_DIRECT" else "manual_selected_NODE"
                        val value = try {
                            AndroidScopedPublicResponseProbe(expectedSHA).request(requestLabel,
                                onTLSVerified = if (direct) ({ request: AndroidScopedPublicResponseProbe.Report ->
                                    val flow = captureFlow(request, rule, source, adapter, absoluteDeadline = businessDeadline)
                                    check(flow.getJSONArray("chains").let { a -> (0 until a.length()).map(a::getString) } == listOf("DIRECT", adapter))
                                    report.getJSONArray("native_flows").put(flow)
                                }) else null, absoluteDeadline = businessDeadline)
                        } catch (error: Throwable) { primary = error; throw error }
                        finally {
                            runCatching { closeSelectionCapture() }.exceptionOrNull()?.let {
                                if (primary != null) primary.addSuppressed(it) else throw it
                            }
                        }
                        val after = ownedPeer.settledSnapshot()
                        pumpSnapshot("manual_${member}_after_client_pump")
                        report.getJSONArray("public_requests").put(scopedPublicResponseJSON(value).put("proxy_before", before).put("proxy_after", after))
                        val diagnostic = report.getJSONObject("selection_capture_ended")
                        report.put("manual_${member}_capture_ended", diagnostic)
                        check(diagnostic.getLong("dropped_count") == 0L)
                        val events = diagnostic.getJSONArray("rows")
                        val matchedAction = (0 until events.length()).map(events::getJSONObject).filter {
                            it.getString("event_kind") == "selection_return" && it.getInt("source_port") == value.applicationLocalPort &&
                                it.getInt("destination_port") == 443 && it.getString("rule_fingerprint") == rule.ruleFingerprint &&
                                it.getInt("rule_index") == rule.ruleIndex && it.getLong("started_unix_ns") / 1_000_000 in
                                value.startedUnixMS - 250..checkNotNull(value.endedUnixMS) + 250
                        }
                        check(matchedAction.size == 1)
                        matchedAction.single().let {
                            check(!it.getBoolean("selector_scoped") && !it.getBoolean("metadata_scoped") && it.getBoolean("original_retained") &&
                                it.getBoolean("source_matches_begin") && it.getBoolean("owner_same_at_observation") &&
                                it.getJSONObject("source").toString() == currentNative.toString())
                            check(it.getString("network") == "tcp" && it.getLong("finished_unix_ns") >= it.getLong("started_unix_ns") &&
                                it.getLong("finished_unix_ns") / 1_000_000 <= checkNotNull(value.endedUnixMS) + 250)
                        }
                        val connects = after.getInt("accepted_connections") - before.getInt("accepted_connections")
                        if (direct) { full(value); check(connects == 0) }
                        else {
                            negative(value); settled(value); check(connects > 0)
                            val receipts = after.getJSONArray("connections")
                            for (index in before.getInt("accepted_connections") until after.getInt("accepted_connections")) receipts.getJSONObject(index).let {
                                check(it.getBoolean("approved_authority") && it.getString("authority") == "$HOST:443" &&
                                    it.getInt("response_status") == 502 && it.getBoolean("response_written") && it.getBoolean("socket_closed") &&
                                    it.getInt("upstream_connections") == 0 && it.getInt("business_forwarded_bytes") == 0)
                            }
                            try {
                                readRawMatch(wire, file, report, fixture, target("domain", HOST, "any"), network, source,
                                    config.configurationRevision, rule, value, expectedOriginalAdapter = adapter, absoluteDeadline = businessDeadline)
                            } finally {
                                pumpSnapshot("manual_${member}_after_raw_window_pump")
                            }
                        }
                        sameOwnedController()
                        previousNative = currentNative
                        checkpoint(file, report, "${requestLabel}_actual_native_original_intent_verified")
                    }
                    switchedRequest("DIRECT", true)
                    switchedRequest(NODE, false)
                    report.put("manual_rest_user_switch_proved", true).put("Flutter_manual_picker_UI_proved", false)
                }
                unchanged(); noGrant()
                report.put("owned_proxy", if (manualSwitchSlice) ownedPeer.settledSnapshot() else endPeer).put("experiment_passed", true)
                    .put("manual_user_switch_proved", manualSwitchSlice).put("native_fallback_proved", label == "native_fallback").put("P06_accepted", false)
                    .put("native_url_test_proved", label == "native_url_test").put("local_native_boundary_proved", false)
                    .put("native_dynamic_health_switch_proved", false)
                checkpoint(file, report, "${label}_actual_ungranted_boundary_complete_before_cleanup")
            } catch (error: Throwable) {
                failure = error; report.put("failure_class", error.javaClass.simpleName)
                runCatching { checkpoint(file, report, "boundary_primary_failure_retained") }.exceptionOrNull()?.let(error::addSuppressed)
                throw error
            } finally {
                // Business never borrows this budget. Exact Stop/revoke/delete
                // stays executable after the business phase, inside the lease.
                wire.absoluteDeadline = cleanupDeadline
                val diagnosticClosed = runCatching { closeSelectionCapture() }
                val healthClosed = runCatching { health?.close(cleanupDeadline); health?.snapshot()?.let {
                    report.put("owned_native_health_cleanup", it)
                    check(it.getBoolean("server_closed") && it.getBoolean("worker_terminated") && !it.getBoolean("socket_active"))
                    check(it.getBoolean("local_client_worker_terminated") && !it.getBoolean("local_client_socket_active"))
                    check(it.getJSONObject("dns").getBoolean("socket_closed") && it.getJSONObject("dns").getBoolean("worker_terminated"))
                } }
                val closed = runCatching { peer?.close(); peer?.snapshot()?.let {
                    report.put("owned_proxy_cleanup", it)
                    check(it.getBoolean("server_closed") && it.getBoolean("worker_terminated") && !it.getBoolean("socket_active"))
                } }
                val cleaned = runCatching { restore(context, host, core, runtime, grants, wire, file, report, false, awaitFullResources = true) }
                val cleanupFailure = diagnosticClosed.exceptionOrNull() ?: healthClosed.exceptionOrNull() ?: closed.exceptionOrNull() ?: cleaned.exceptionOrNull()
                cleanupFailure?.let { error ->
                    report.put("cleanup", "failed").put("cleanup_failure_class", error.javaClass.simpleName)
                    runCatching { checkpoint(file, report, "boundary_cleanup_failed_recover_exact_case") }.exceptionOrNull()?.let(error::addSuppressed)
                    if (failure != null) { if (failure !== error) failure.addSuppressed(error) } else throw error
                }
            }
        }
    }

    @Test fun confirmedRuleLearnsPublicTargetWithoutGrantingSameExitControl() = confirmedRuleJourney()

    @Test fun cancelledClientKeepsEvidenceLayersThenNewRequestRecovers() {
        assumeTrue("dedicated scoped cancellation only", InstrumentationRegistry.getArguments()
            .getString("netpilotScopedPublicCancellation") == "true")
        confirmedRuleJourney(cancellationSlice = true)
    }

    @Test fun exactOwnedCacheClearUndoThenDistinctRequestsRelearn() {
        assumeTrue("dedicated exact owned cache clear only", InstrumentationRegistry.getArguments()
            .getString("netpilotScopedLearningCacheClear") == "true")
        confirmedRuleJourney(cacheClearSlice = true)
    }

    @Test fun trustedDomainsOnOnePublicIPKeepIndependentLearningUnderOneMatchGrant() {
        val args = InstrumentationRegistry.getArguments()
        assumeTrue("dedicated two trusted domains / one MATCH grant only",
            args.getString("netpilotScopedTrustedDomainSameMatch") == "true")
        check(args.getString("netpilotScopedControlledOrigin") == "true")
        confirmedRuleJourney(trustedDomainSameMatchSlice = true)
    }

    @Test fun twoExplicitlyGrantedDomainsKeepOtherLearnedTargetAfterOwnedClear() {
        assumeTrue("dedicated two-domain isolation only", InstrumentationRegistry.getArguments()
            .getString("netpilotScopedTwoTargetIsolation") == "true")
        confirmedRuleJourney(cacheClearSlice = true, twoTargetIsolationSlice = true)
    }

    /** F3 functional slice: specific A goes DIRECT; real MATCH B keeps its own healthy proxy.
     * Owned local CONNECT forwarding is not a public-VPS or speed/value comparison.
     */
    @Test fun specificDomainAndMatchKeepDistinctActualExits() {
        val entryDeadline = SystemClock.elapsedRealtime() + 240_000L
        val businessDeadline = entryDeadline - 60_000L
        val args = InstrumentationRegistry.getArguments()
        assumeTrue("dedicated distinct DOMAIN/MATCH exits only", args.getString("netpilotScopedDistinctRuleExits") == "true" &&
            args.getString("netpilotScopedPublicLearning") == "true")
        val run = runID(args)
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val origin = AndroidScopedControlledOrigin.load(context, args, run)
        val HOST = origin?.endpoint("alpha")?.host ?: AndroidScopedPublicLearningInstrumentedTest.HOST
        val secondHost = origin?.endpoint("beta")?.host ?: "cn.bing.com"
        val rejectHost = origin?.endpoint("health")?.host ?: "www.bing.com"
        val file = checkpointFile(context, run)
        check(!checkpointExists(file)) { "fresh run required; interrupted run uses exact recovery only" }
        check(VpnService.prepare(context) == null)
        NetpilotRuntime.setup(context)
        val host = ProductionControlV1ConnectedTestClient(context)
        val core = CoreControlV1ConnectedTestClient(context)
        val runtime = TypedRuntimeTestClient(context)
        val grants = EnhancementGrantLifecycleConnectedTestClient(context)
        val before = catalog(core)
        val original = before.profilesList.single { it.id == before.activeProfileId }
        check(before.profilesList.sortedWith(compareByDescending<ProfileSummary> { it.updatedUnixSeconds }.thenBy { it.id }).first().id == original.id)
        stopped(host, requireResources = true)
        val manager = context.getSystemService(Context.CONNECTIVITY_SERVICE) as ConnectivityManager
        val underlay = checkNotNull(manager.activeNetwork)
        fun underlayCurrent(): Boolean = manager.getNetworkCapabilities(underlay)?.let {
            manager.allNetworks.contains(underlay) && it.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET) &&
                it.hasCapability(NetworkCapabilities.NET_CAPABILITY_VALIDATED) && !it.hasTransport(NetworkCapabilities.TRANSPORT_VPN)
        } == true
        check(underlayCurrent())
        val preferences = host.uiPreferences()
        val report = JSONObject().put("schema_version", 1).put("run_id", run).put("purpose", "distinct_specific_DOMAIN_DIRECT_and_real_MATCH_healthy_proxy")
            .put("schema_fingerprint", SchemaMetadata.SCHEMA_FINGERPRINT).put("installed_apk_sha256", fileSHA256(File(context.applicationInfo.sourceDir)))
            .put("original_active_profile_id", original.id).put("original_was_running", false)
            .put("original_preferences_sha256", preferenceHash(preferences)).put("original_profiles", protectedProfiles(host, core, runtime, grants, before))
            .put("original_documents", documents(context)).put("exchanges", JSONArray()).put("cache_page_exchanges", JSONArray())
            .put("public_requests", JSONArray()).put("native_flows", JSONArray()).put("cleanup", "pending").put("experiment_passed", false)
            .put("active_probes", 0).put("client_retries", 0).put("whole_goal_accepted", false).put("P07_accepted", false)
            .put("public_VPS_performance_proved", false).put("original_underlay_network_handle", underlay.networkHandle)
            .put("scoped_budget_boot_count", android.provider.Settings.Global.getInt(context.contentResolver, android.provider.Settings.Global.BOOT_COUNT).also { check(it >= 0) })
            .put("scoped_entry_started_elapsed_ms", entryDeadline - 240_000L).put("scoped_entry_budget_ms", 240_000L).put("scoped_entry_deadline_elapsed_ms", entryDeadline)
            .put("scoped_business_deadline_elapsed_ms", businessDeadline)
        origin?.let { report.put("controlled_origin", it.facts()) }
        checkpoint(file, report, "distinct_exit_original_state_captured_before_mutation")
        val wire = Wire(context, file, report, absoluteDeadline = businessDeadline)
        var rejectPeer: OwnedScopedConnectRejectProxy? = null
        var forwardPeer: OwnedScopedPublicConnectForwardProxy? = null
        var pinnedNetwork: AndroidRoutingNetworkContext? = null
        var failure: Throwable? = null
        var captureToken: String? = null
        var captureCleanupUnknown = false
        var currentScopedAuthority: (() -> Unit)? = null
        fun closeCapture() {
            captureToken?.let { token ->
                val raw = Mihomo.endRouteSelectionDiagnosticCaptureJSON(token); check(raw.toByteArray().size <= 64 * 1024)
                val ended = JSONObject(raw); report.put("distinct_selection_capture_ended", ended)
                check(ended.getString("capture_token") == token && ended.getBoolean("closed") && ended.getBoolean("observer_released") &&
                    ended.getBoolean("timer_released") && ended.getLong("dropped_count") == 0L)
                captureToken = null; captureCleanupUnknown = false
            }
            check(!captureCleanupUnknown) { "distinct observation capture cleanup unknown" }
        }
        try {
            val baselineA = (origin?.probe("alpha") ?: AndroidScopedPublicResponseProbe()).request("distinct_calibration_A", literalIPv4 = origin?.peer?.directIPv4, absoluteDeadline = businessDeadline)
            report.getJSONArray("public_requests").put(scopedPublicResponseJSON(baselineA).put("role", "calibration_not_routing_proof"))
            checkpoint(file, report, "distinct_A_public_calibration_retained"); full(baselineA)
            val baselineB = if (origin == null) AndroidScopedPublicResponseProbe(hostname = "cn.bing.com").request("distinct_calibration_B", absoluteDeadline = businessDeadline) else null
            if (baselineB != null) {
                report.getJSONArray("public_requests").put(scopedPublicResponseJSON(baselineB).put("role", "calibration_not_routing_proof")); full(baselineB)
            } else {
                report.put("controlled_proxy_calibration_started", true)
                checkpoint(file, report, "controlled_B_original_proxy_calibration_creation_pending")
                report.put("controlled_B_underlay_proxy_calibration", checkNotNull(origin).calibrateProxy(context, underlay, "beta"))
            }
            checkpoint(file, report, "distinct_B_public_calibration_retained")
            val ipA = checkNotNull(baselineA.resolvedConnectIP); val ipB = origin?.peer?.directIPv4 ?: checkNotNull(baselineB?.resolvedConnectIP)
            OwnedScopedPublicConnectForwardProxy.validatedPublicIPv4(ipA); OwnedScopedPublicConnectForwardProxy.validatedPublicIPv4(ipB)
            check(manager.activeNetwork == underlay && underlayCurrent()); stopped(host, requireResources = true)
            val aClient = origin?.probe("alpha") ?: AndroidScopedPublicResponseProbe(checkNotNull(baselineA.observedBodySHA256))
            val bClient = origin?.probe("beta") ?: AndroidScopedPublicResponseProbe(checkNotNull(baselineB?.observedBodySHA256), hostname = "cn.bing.com")
            val rejected = OwnedScopedConnectRejectProxy(run, ipA, approvedDomains = setOf(HOST), controlled = origin); rejectPeer = rejected
            val forwarded = if (origin == null) OwnedScopedPublicConnectForwardProxy(run, ipB, underlay, manager) {
                pinnedNetwork?.let { AndroidRoutingNetworkContextAuthority.snapshot() == it } ?: (manager.activeNetwork == underlay)
            } else null; forwardPeer = forwarded
            val forwardNode = if (origin == null) "OwnedPublicForwardProxy" else "controlled-proxy"
            val reviewGroup = "Review"
            val originalYAML = fixtureYAML(run, rejected.port, ipA, origin, HOST).let { yaml ->
                if (origin == null) yaml else yaml.lineSequence().filterNot { it.trimStart().startsWith("- IP-CIDR,") }.joinToString("\n")
            }
            val yaml = if (origin != null) "profile:\n  store-selected: false\n" + originalYAML.replace("rules:\n", """
                  - name: controlled-proxy
                    type: http
                    server: ${origin.peer.proxy.first}
                    port: ${origin.peer.proxy.second}
                proxy-groups:
                  - name: Review
                    type: select
                    proxies: [controlled-proxy]
                  - name: ImportedManual
                    type: select
                    proxies: [DIRECT, controlled-proxy]
                rules:
            """.trimIndent() + "\n").replace("  - MATCH,REJECT", "  - DOMAIN,${origin.endpoint("gamma").host},DIRECT\n  - DOMAIN,${origin.endpoint("delta").host},ImportedManual\n  - DOMAIN,$rejectHost,REJECT\n  - MATCH,Review")
            else originalYAML.replace("rules:\n", """
                  - name: $forwardNode
                    type: http
                    server: 127.0.0.1
                    port: ${checkNotNull(forwarded).port}
                    headers:
                      X-Netpilot-Test-Run: $run
                proxy-groups:
                  - name: $reviewGroup
                    type: select
                    proxies: [$forwardNode]
                rules:
            """.trimIndent() + "\n").replace("  - MATCH,REJECT", "  - DOMAIN,www.bing.com,REJECT\n  - MATCH,$reviewGroup")
            val sourceName = "scoped-public-distinct-exits-$run.yaml"
            report.put("fixture_source_name", sourceName).put("fixture_content_sha256", "sha256:" + sha256(yaml.toByteArray()))
                .put("owned_proxy", rejected.snapshot())
                .put("A_calibrated_public_ipv4", ipA).put("B_calibrated_public_ipv4", ipB)
            forwarded?.let { report.put("owned_forward_proxy", it.snapshot()) }
            checkpoint(file, report, "distinct_owned_fixture_identity_before_save")
            origin?.requireCurrent()
            val fixture = wire.saveFixture(sourceName, yaml)
            check(fixture.isNotBlank() && !report.getJSONObject("original_profiles").has(fixture)); report.put("fixture_profile_id", fixture)
            val ownScope = AppVpnScope.newBuilder().setMode(AppVpnScopeMode.APP_VPN_SCOPE_MODE_INCLUDE).addPackageNames(context.packageName).build()
            wire.mutate("distinct_own_uid_scope", ExecuteRequest.newBuilder().setUpdateAppVpnScope(UpdateAppVpnScopeRequest.newBuilder().setProfileId(fixture)
                .setScope(ownScope).setExpectedConfigurationRevision(host.appVpnScope(fixture).configurationRevision)).build(), Operation.OPERATION_UPDATE_APP_VPN_SCOPE)
            check(host.appVpnScope(fixture).scope == ownScope)
            origin?.requireCurrent()
            wire.start(fixture, preferences.smartRouting)
            val applied = running(host, fixture, businessDeadline)
            val network = checkNotNull(AndroidRoutingNetworkContextAuthority.snapshot()); pinnedNetwork = network
            val session = applied.lifecycle.session.session; val artifact = applied.lifecycle.artifactApply.appliedArtifact
            var lockedDChoice: JSONObject? = null
            if (origin != null) {
                val repository = checkNotNull(AndroidNetpilotPlatformStateProcessRuntime.acquiredOrNull()).repository
                val controller = checkNotNull(repository.snapshotAuthority().tunnelSession)
                check(controller.profileID == fixture && controller.phase == AndroidTunnelSessionPhase.Active &&
                    controller.ref.token == session.ref.opaqueId && controller.ref.generation == session.ref.generation &&
                    controller.revision == session.revision && sha256(checkNotNull(controller.config).toByteArray()) == artifact.configSha256)
                fun sameController() {
                    origin.requireCurrent()
                    check(repository.snapshotAuthority().tunnelSession == controller && host.tunnelStatus().lifecycle.profileId == fixture &&
                        grants.readGrants(fixture).slotsCount == 0 && AndroidRoutingNetworkContextAuthority.snapshot() == network)
                }
                fun setupNativeSource(label: String): JSONObject {
                    check(captureToken == null)
                    val initial = awaitSource(host, fixture, artifact.configSha256, businessDeadline)
                    captureCleanupUnknown = true
                    val raw = Mihomo.beginRouteSelectionDiagnosticCaptureJSON(initial.ownerEpoch, initial.artifactSha256)
                    check(raw.toByteArray().size <= 64 * 1024)
                    val begin = JSONObject(raw); captureToken = begin.getString("capture_token")
                    report.put("${label}_capture_begin", begin)
                    try { return begin.getJSONObject("begin_source") } finally {
                        closeCapture()
                        report.put("${label}_capture_end", report.getJSONObject("distinct_selection_capture_ended"))
                    }
                }
                val beforeManual = setupNativeSource("controlled_D_before_manual")
                val control = OwnedManualSelectorControl(controller, "ImportedManual", ::sameController, origin)
                check(control.read().getString("now") == "DIRECT")
                checkpoint(file, report, "controlled_D_exact_owned_manual_select_before_AB_authority")
                control.select("controlled-proxy")
                val selected = control.read()
                check(selected.getString("type") == "Selector" && selected.getString("now") == "controlled-proxy")
                lockedDChoice = selected
                val freshConfig = runtime.runtimeConfig(fixture)
                check(AndroidProductionRoutePlanSnapshotRefreshPort.request(fixture,
                    AndroidCoreStateVersion.fromProto(freshConfig.stateVersion, "controlled_D_manual_setup.state_version")))
                val afterManual = setupNativeSource("controlled_D_after_manual")
                check(afterManual.getLong("native_epoch") > beforeManual.getLong("native_epoch"))
                report.put("controlled_D_manual_choice", JSONObject().put("group", "ImportedManual").put("type", selected.getString("type"))
                    .put("now", selected.getString("now")).put("action", "real_owned_REST_PUT_then_GET_before_AB_confirm")
                    .put("native_before", beforeManual).put("native_after", afterManual).put("choice_changes_during_business", 0))
            }
            val config = runtime.runtimeConfig(fixture)
            val source = awaitSource(host, fixture, artifact.configSha256, businessDeadline)
            val dns = checkNotNull(AndroidDNSCaptureStatus.decode(AndroidNativeDNSCapture.status()).source)
            check(dns.ownerEpoch == source.ownerEpoch && dns.artifactSHA256 == source.artifactSha256 &&
                dns.androidNetworkGeneration == network.androidNetworkGeneration && dns.networkGeneration == network.revision && dns.dnsEpoch == network.dnsEpoch)
            val bundle = checkNotNull(AndroidVpnProcessController.dataPlaneEvidenceBundle())
            check(bundle.resources?.let { it.tunOpen && !it.selfExcludedFromVpn && it.declaredOwner?.artifact?.configSHA256 == artifact.configSha256 } == true)
            report.put("source_base64", encoded(source.toByteArray())).put("network_base64", encoded(network.toProto().toByteArray()))
                .put("dns_source_base64", encoded(dns.toProto().toByteArray())).put("session_base64", encoded(session.toByteArray()))
                .put("artifact_base64", encoded(artifact.toByteArray())).put("fixture_configuration_revision", config.configurationRevision)
            checkpoint(file, report, "distinct_actual_owned_VPN_source_captured")
            fun unchanged() {
                check(SystemClock.elapsedRealtime() < businessDeadline)
                origin?.requireCurrent()
                val now = host.tunnelStatus()
                check(now.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING && now.lifecycle.profileId == fixture &&
                    now.lifecycle.session.session == session && now.lifecycle.artifactApply.appliedArtifact == artifact)
                check(underlayCurrent() && AndroidRoutingNetworkContextAuthority.snapshot() == network &&
                    runtime.runtimeConfig(fixture).configurationRevision == config.configurationRevision)
                check(awaitSource(host, fixture, artifact.configSha256, businessDeadline) == source && AndroidDNSCaptureStatus.decode(AndroidNativeDNSCapture.status()).source == dns)
                check(preferenceHash(host.uiPreferences()) == report.getString("original_preferences_sha256"))
                currentScopedAuthority?.invoke()
            }
            fun choices(): ReadEnhancementGrantChoicesResponse {
                unchanged(); val current = runtime.runtimeConfig(fixture)
                return wire.read("distinct_real_rule_choices", ExecuteRequest.newBuilder().setReadEnhancementGrantChoices(ReadEnhancementGrantChoicesRequest.newBuilder()
                    .setProfileId(fixture).setExpectedStateVersion(current.stateVersion).setExpectedConfigurationRevision(config.configurationRevision)
                    .setExpectedArtifactSha256(source.artifactSha256).setExpectedOwnerEpoch(source.ownerEpoch)
                    .setKind(EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_RULE).setLimit(32)).build()).readEnhancementGrantChoices
                    .also { check(it.nextOffset == it.totalChoices) }
            }
            val firstChoices = choices()
            val aRule = firstChoices.rulesList.single { it.kind.equals("DOMAIN", true) && it.value == HOST }
            val bRule = firstChoices.rulesList.single { it.kind.equals("MATCH", true) }
            val rejectRule = firstChoices.rulesList.single { it.kind.equals("DOMAIN", true) && it.value == rejectHost }
            check(aRule.descriptorKnown && !aRule.disabled && !aRule.adapterIsGroup && aRule.originalAdapter == NODE)
            check(bRule.descriptorKnown && !bRule.disabled && bRule.adapterIsGroup && bRule.originalAdapter == reviewGroup &&
                bRule.bindingOrdinal != aRule.bindingOrdinal && bRule.ruleFingerprint != aRule.ruleFingerprint)
            // Native descriptor Disabled is separate from adapter disposition:
            // a real active REJECT rule is executable as denial, never consent.
            check(rejectRule.descriptorKnown && !rejectRule.disabled && !rejectRule.adapterIsGroup &&
                rejectRule.originalAdapter == "REJECT" && rejectRule.disposition == "reject")
            report.put("A_DOMAIN_rule_base64", encoded(aRule.toByteArray())).put("B_MATCH_rule_base64", encoded(bRule.toByteArray()))
                .put("ungranted_REJECT_rule_base64", encoded(rejectRule.toByteArray()))
            val aTarget = target("domain", HOST, "any", origin?.endpoint("alpha")?.port ?: 443)
            val bTarget = target("domain", secondHost, "any", origin?.endpoint("beta")?.port ?: 443)
            val cRule = origin?.let { firstChoices.rulesList.single { rule -> rule.kind.equals("DOMAIN", true) && rule.value == it.endpoint("gamma").host } }
            val dRule = origin?.let { firstChoices.rulesList.single { rule -> rule.kind.equals("DOMAIN", true) && rule.value == it.endpoint("delta").host } }
            if (origin != null) {
                check(checkNotNull(cRule).descriptorKnown && !cRule.disabled && !cRule.adapterIsGroup && cRule.originalAdapter == "DIRECT")
                check(checkNotNull(dRule).descriptorKnown && !dRule.disabled && dRule.adapterIsGroup && dRule.originalAdapter == "ImportedManual")
                report.put("controlled_C_rule_base64", encoded(cRule.toByteArray())).put("controlled_D_rule_base64", encoded(dRule.toByteArray()))
                    .put("controlled_D_lock_kind", "real_manual_Selector_choice_before_AB_authority")
            }
            fun cache(label: String, selected: RuntimeTargetIdentity? = null): EnhancementGrantLifecycleConnectedTestClient.TargetCacheSnapshot {
                unchanged(); val first = RuntimeEnhancementTargetCachePageFirst.newBuilder().setProfileId(fixture).setPageSize(if (selected == null) 8 else 2)
                selected?.let(first::setTarget)
                return grants.readTargetCache(first.build()) { page ->
                    report.getJSONArray("cache_page_exchanges").put(JSONObject().put("label", label).put("request_base64", encoded(page.request.toByteArray()))
                        .put("response_base64", encoded(page.response.toByteArray())))
                    checkpoint(file, report, "${label}_cache_page_retained")
                }
            }
            fun beginCapture(label: String) {
                check(captureToken == null)
                val raw = Mihomo.beginRouteSelectionDiagnosticCaptureJSON(source.ownerEpoch, source.artifactSha256)
                captureCleanupUnknown = true
                check(raw.toByteArray().size <= 64 * 1024)
                val value = JSONObject(raw); captureToken = value.getString("capture_token")
                check(Regex("rsdc1:[0-9a-f]{32}").matches(checkNotNull(captureToken)))
                report.put("${label}_selection_begin", value)
            }
            fun observed(label: String, row: AndroidScopedPublicResponseProbe.Report, rule: EnhancementGrantRuleChoice): List<JSONObject> {
                val raw = Mihomo.readRouteSelectionDiagnosticCaptureJSON(checkNotNull(captureToken)); check(raw.toByteArray().size <= 64 * 1024)
                val value = JSONObject(raw); report.put("${label}_selection_read", value)
                check(value.getString("owner_epoch") == source.ownerEpoch && value.getString("artifact_sha256") == source.artifactSha256 && value.getLong("dropped_count") == 0L)
                val rows = value.getJSONArray("rows"); val beginSource = value.getJSONObject("begin_source")
                return (0 until rows.length()).map(rows::getJSONObject).filter { event ->
                    event.getInt("source_port") == row.applicationLocalPort && event.getInt("destination_port") == row.port && event.getString("network") == "tcp" &&
                        event.getString("rule_fingerprint") == rule.ruleFingerprint && event.getInt("rule_index") == rule.ruleIndex &&
                        event.getBoolean("source_matches_begin") && event.getBoolean("owner_same_at_observation") &&
                        event.getJSONObject("source").toString() == beginSource.toString() &&
                        event.getLong("started_unix_ns") / 1_000_000 >= row.startedUnixMS - 250
                }
            }
            fun request(label: String, client: AndroidScopedPublicResponseProbe, rule: EnhancementGrantRuleChoice, chain: List<String>?, scoped: Boolean): AndroidScopedPublicResponseProbe.Report {
                unchanged(); val beforeReject = rejected.settledSnapshot(); val beforeForward = forwarded?.settledSnapshot()
                beginCapture(label); checkpoint(file, report, "${label}_one_original_public_request_pending")
                val flow = AtomicReference<JSONObject?>()
                val row = client.request(label, onTLSVerified = chain?.let { expected -> ({ actual: AndroidScopedPublicResponseProbe.Report ->
                    val native = captureFlow(actual, rule, source, rule.originalAdapter, expected.first(), businessDeadline)
                    check(native.getJSONArray("chains").let { array -> (0 until array.length()).map(array::getString) } == expected)
                    flow.set(native)
                }) }, absoluteDeadline = businessDeadline)
                val afterReject = rejected.settledSnapshot(); val afterForward = forwarded?.settledSnapshot()
                val proof = scopedPublicResponseJSON(row).put("reject_before", beforeReject).put("reject_after", afterReject)
                    .put("forward_before", beforeForward ?: JSONObject.NULL).put("forward_after", afterForward ?: JSONObject.NULL)
                flow.get()?.let { proof.put("actual_native_flow", it); report.getJSONArray("native_flows").put(it) }
                report.getJSONArray("public_requests").put(proof)
                report.put("owned_proxy", afterReject)
                afterForward?.let { report.put("owned_forward_proxy", it) }
                checkpoint(file, report, "${label}_actual_client_socket_and_peer_facts_retained"); settled(row)
                val actual = observed(label, row, rule).filter { it.getString("event_kind") == "selection_return" }
                check(actual.size == 1 && actual.single().getBoolean("selector_scoped") == scoped && actual.single().getBoolean("metadata_scoped") == scoped)
                if (scoped) check(!actual.single().getString("plan_stage").startsWith("scoped_target_prepare_") && actual.single().getString("apply_stage") == "scoped_apply_applied")
                else check(actual.single().getBoolean("original_retained"))
                unchanged(); return row
            }
            fun peerWindow(row: AndroidScopedPublicResponseProbe.Report, rejectCount: Int, forwardCount: Int, ungrantedNativeRejectRetries: Boolean = false) {
                val proof = report.getJSONArray("public_requests").getJSONObject(report.getJSONArray("public_requests").length() - 1)
                if (origin != null) {
                    if (row.success) {
                        check(row.controlledReceiptVerified == true)
                        val response = JSONObject(String(android.util.Base64.decode(checkNotNull(row.controlledResponseBodyBase64), android.util.Base64.NO_WRAP), Charsets.UTF_8))
                        check(response.getString("egress") == if (forwardCount == 1) "CONTROLLED_PROXY" else "DIRECT")
                        if (forwardCount == 1) check(response.getString("connection_id").matches(Regex("[0-9a-f]{32}")))
                        else check(!response.has("connection_id"))
                    } else check(forwardCount == 0 && row.controlledResponseBodyBase64 == null)
                }
                for ((prefix, expected) in if (origin == null) listOf("reject" to rejectCount, "forward" to forwardCount) else listOf("reject" to rejectCount)) {
                    val start = proof.getJSONObject("${prefix}_before").getInt("accepted_connections")
                    val end = proof.getJSONObject("${prefix}_after")
                    val actualCount = end.getInt("accepted_connections") - start
                    // The ungranted occurrence retains tunnel.retry's original
                    // at-most-ten pre-business dials (or earlier cancellation).
                    // Validate EVERY actual receipt; never apply this exception
                    // to scoped cold/warm selection or successful forwarding.
                    if (prefix == "reject" && ungrantedNativeRejectRetries) check(actualCount in 1..10)
                    else check(actualCount == expected)
                    val rows = end.getJSONArray("connections")
                    for (i in start until start + actualCount) {
                        val receipt = rows.getJSONObject(i)
                        check(receipt.getBoolean("approved_authority") && receipt.getBoolean("approved_run_header") && receipt.getBoolean("response_written") &&
                            receipt.getBoolean("socket_closed") && receipt.getLong("started_unix_ms") in row.startedUnixMS - 250..checkNotNull(row.endedUnixMS) + 250 &&
                            !receipt.has("failure_class"))
                        if (prefix == "reject") check(receipt.getString("authority") == "$HOST:${origin?.endpoint("alpha")?.port ?: 443}" && receipt.getInt("response_status") == 502 &&
                            receipt.getInt("upstream_connections") == 0 && receipt.getLong("business_forwarded_bytes") == 0L)
                        else check(receipt.getString("authority") == "cn.bing.com:443" && receipt.getInt("response_status") == 200 &&
                            receipt.getInt("upstream_connections") == 1 && receipt.getBoolean("upstream_network_bound_before_connect") &&
                            receipt.getLong("upstream_network_handle") == underlay.networkHandle && receipt.getString("upstream_peer_ip") == ipB && receipt.getInt("upstream_peer_port") == 443 &&
                            receipt.getBoolean("upstream_socket_closed") && receipt.getBoolean("relay_workers_joined") && receipt.getBoolean("client_eof_observed") &&
                            receipt.getBoolean("upstream_eof_observed") && receipt.getLong("client_to_upstream_bytes") > 0 && receipt.getLong("upstream_to_client_bytes") > checkNotNull(row.observedBodyBytes).toLong() &&
                            !receipt.has("relay_failure_class") && !receipt.has("client_close_failure_class") && !receipt.has("upstream_close_failure_class"))
                    }
                }
            }
            fun rawOriginal(row: AndroidScopedPublicResponseProbe.Report, rule: EnhancementGrantRuleChoice, selectedTarget: RuntimeTargetIdentity, adapterReturned: Boolean) {
                val until = SystemClock.elapsedRealtime() + 8_000
                do {
                    val events = mutableListOf<RuntimeTargetEvent>()
                    var token = ""; var first: ReadRuntimeTargetEvidenceResponse? = null; var offset = 0; var pages = 0
                    do {
                        val request = ReadRuntimeTargetEvidenceRequest.newBuilder().apply {
                            if (token.isEmpty()) setFirstPage(RuntimeTargetEvidenceFirstPage.newBuilder().setProfileId(fixture).setTarget(selectedTarget)
                                .setPageSize(2).setNetworkContext(network.toProto())) else setPageToken(token)
                        }
                        val page = wire.read("${row.label}_real_original_raw_page", ExecuteRequest.newBuilder().setReadRuntimeTargetEvidence(request).build()).readRuntimeTargetEvidence
                        check(page.profileId == fixture && page.selectedTarget == selectedTarget && page.configurationRevision == config.configurationRevision && page.offset == offset)
                        if (first == null) first = page else check(page.snapshotId == first!!.snapshotId && page.sourceStateVersion == first!!.sourceStateVersion)
                        // An active learning scope for a different target is valid.
                        // Every row for this ungranted target must be ordinary and inert.
                        page.itemsList.forEach { item ->
                            checkOrdinaryEvent(item, selectedTarget)
                            events.add(item.detail.rawEvent)
                        }
                        offset = page.offset + page.itemsCount; token = page.nextPageToken
                        check(++pages <= 32 && page.complete == token.isEmpty())
                        if (page.complete) check(offset == page.totalRetainedItems)
                    } while (token.isNotEmpty())
                    val matching = events.filter { event ->
                        event.ownerEpoch == source.ownerEpoch && event.ruleFingerprint == rule.ruleFingerprint && event.ruleIndexKnown &&
                            event.ruleIndex == rule.ruleIndex && event.ruleSpace == rule.ruleSpace && event.originalAdapter == rule.originalAdapter &&
                            event.destinationPort == row.port && event.startedUnixNs / 1_000_000 in row.startedUnixMS - 250..checkNotNull(row.endedUnixMS) + 250 &&
                            event.hasOrdinaryObservation() && event.ordinaryObservation.source.profileId == fixture &&
                            event.ordinaryObservation.source.configurationRevision == config.configurationRevision &&
                            event.ordinaryObservation.source.publication.ownerEpoch == source.ownerEpoch &&
                            event.ordinaryObservation.source.publication.artifactSha256 == source.artifactSha256 &&
                            event.ordinaryObservation.source.networkContext == network.toProto() &&
                            event.dialOutcome == (if (adapterReturned) "returned_connection" else "failed") &&
                            (rule.originalAdapter != "REJECT" || event.actualAdapter == "REJECT" && event.adapterChainList == listOf("REJECT"))
                    }
                    if (matching.isNotEmpty()) {
                        report.put("${row.label}_real_original_raw_match", JSONArray(matching.map { encoded(it.toByteArray()) }))
                            .put("${row.label}_raw_correlation", "single_serial_source_rule_window_not_shared_scoped_attempt_ID")
                        checkpoint(file, report, "${row.label}_actual_original_raw_rule_source_preserved")
                        return
                    }
                    SystemClock.sleep(100)
                } while (SystemClock.elapsedRealtime() < until)
                error("actual ungranted MATCH/REJECT raw rule/source facts missing")
            }
            fun originalGroup(): EnhancementGrantGroupChoice {
                unchanged(); val current = runtime.runtimeConfig(fixture)
                val groups = wire.read("distinct_actual_native_group", ExecuteRequest.newBuilder().setReadEnhancementGrantChoices(ReadEnhancementGrantChoicesRequest.newBuilder()
                    .setProfileId(fixture).setExpectedStateVersion(current.stateVersion).setExpectedConfigurationRevision(config.configurationRevision)
                    .setExpectedArtifactSha256(source.artifactSha256).setExpectedOwnerEpoch(source.ownerEpoch)
                    .setKind(EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_GROUP).setLimit(32)).build()).readEnhancementGrantChoices
                check(groups.nextOffset == groups.totalChoices)
                if (origin != null) {
                    val locked = groups.groupsList.single { it.name == "ImportedManual" }
                    check(locked.kind == "Selector" && locked.selectionMode == "selector" && locked.effectiveMemberCount == 2 &&
                        locked.rawSelected == "controlled-proxy" && checkNotNull(lockedDChoice).getString("now") == locked.rawSelected)
                    val old = report.optString("controlled_D_native_group_base64")
                    val actual = encoded(locked.toByteArray()); check(old.isEmpty() || actual == old)
                    report.put("controlled_D_native_group_base64", actual)
                }
                return groups.groupsList.single { it.name == reviewGroup }.also {
                    check(it.kind == "Selector" && it.selectionMode == "selector" && it.effectiveMemberCount == 1 && it.rawSelected in setOf("", forwardNode))
                }
            }
            check(grants.readGrants(fixture).slotsCount == 0 && cache("distinct_before_ungranted").entries.isEmpty())
            val ungrantedA = request("distinct_ungranted_A", aClient, aRule, null, false)
            negative(ungrantedA); peerWindow(ungrantedA, 1, 0, ungrantedNativeRejectRetries = true)
            readRawMatch(wire, file, report, fixture, aTarget, network, source, config.configurationRevision, aRule, ungrantedA, expectedOriginalAdapter = NODE)
            closeCapture(); check(cache("distinct_after_ungranted_A").entries.isEmpty())
            val ungrantedB = request("distinct_ungranted_MATCH_B", bClient, bRule, listOf(forwardNode, reviewGroup), false)
            full(ungrantedB); peerWindow(ungrantedB, 0, 1)
            rawOriginal(ungrantedB, bRule, bTarget, true); closeCapture()
            check(cache("distinct_after_ungranted_MATCH_B").entries.isEmpty())
            val reject = request("distinct_ungranted_REJECT", origin?.probe("health") ?: AndroidScopedPublicResponseProbe(hostname = "www.bing.com"), rejectRule, null, false)
            negative(reject); peerWindow(reject, 0, 0)
            // REJECT returns a local nopConn at the adapter API. This is NOT
            // remote TCP/TLS success: negative/noHTTP/zeroPeer/noLearning above
            // and below remain mandatory, with the exact real REJECT chain.
            rawOriginal(reject, rejectRule, target("domain", rejectHost, "any", origin?.endpoint("health")?.port ?: 443), true)
            closeCapture(); check(cache("distinct_REJECT_no_learning").entries.isEmpty())
            val groupBefore = originalGroup(); report.put("distinct_native_group_before_base64", encoded(groupBefore.toByteArray()))
            fun confirm(label: String, rule: EnhancementGrantRuleChoice, direct: Boolean): Triple<ReadEnhancementGrantChoicesResponse, EnhancementGrantReview, EnhancementGrantSlot> {
                val oldSlots = grants.readGrants(fixture).slotsList
                val (fresh, review) = wire.readRuleReviewWithConflicts(
                    "${label}_fresh_choices", "${label}_review", businessDeadline, rule,
                    EnhancementGrantPermissionIntent.newBuilder().setProxyToDirect(direct).setDirectToProxy(false).setWithinOriginalGroup(!direct)
                        .setActiveProbe(false).setHedge(false).build(), { unchanged() }) {
                    val current = runtime.runtimeConfig(fixture)
                    check(current.configurationRevision == config.configurationRevision)
                    ReadEnhancementGrantChoicesRequest.newBuilder().setProfileId(fixture).setExpectedStateVersion(current.stateVersion)
                        .setExpectedConfigurationRevision(config.configurationRevision).setExpectedArtifactSha256(source.artifactSha256)
                        .setExpectedOwnerEpoch(source.ownerEpoch).setKind(EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_RULE).setLimit(32).build()
                }
                check(review.scope.hasRule() && review.scope.rule.ruleFingerprint == rule.ruleFingerprint && review.scope.rule.originalAdapter == rule.originalAdapter)
                check(grants.readGrants(fixture).slotsList == oldSlots && cache("${label}_review_did_not_grant").entries.isEmpty())
                val committed = wire.mutate("${label}_confirm", ExecuteRequest.newBuilder().setConfirmEnhancementGrant(ConfirmEnhancementGrantRequest.newBuilder()
                    .setProfileId(fixture).setReviewId(review.reviewId).setReviewSha256(review.reviewSha256).setExpectedCollectionRevision(review.collectionRevision)
                    .setExpectedSlotRevision(review.slotRevision)).build(), Operation.OPERATION_CONFIRM_ENHANCEMENT_GRANT).confirmEnhancementGrant
                val all = grants.readGrants(fixture); check(all.slotsCount == oldSlots.size + 1 && oldSlots.all { it in all.slotsList })
                val slot = all.slotsList.single { it.record.recordId == committed.result.recordId }
                check(slot.desiredState == "active" && slot.scopeSha256 == review.scopeSha256 && slot.record.scope == review.scope && slot.record.origin == "explicit_review_confirm" &&
                    slot.record.identitySha256 == committed.result.recordSha256 && slot.record.permissions == review.permissions &&
                    slot.record.permissions.hasProxyToDirect() && slot.record.permissions.proxyToDirect == direct &&
                    slot.record.permissions.hasWithinOriginalGroup() && slot.record.permissions.withinOriginalGroup == !direct &&
                    !slot.record.permissions.directToProxy && !slot.record.permissions.activeProbe && !slot.record.permissions.hedge && slot.record.permissions.otherGroupsCount == 0)
                report.put("${label}_confirmed_slot_base64", encoded(slot.toByteArray())); return Triple(fresh, review, slot)
            }
            val a = confirm("distinct_A_DOMAIN", aRule, true); val b = confirm("distinct_B_MATCH", bRule, false)
            check(a.third.record.recordId != b.third.record.recordId && a.second.scopeSha256 != b.second.scopeSha256)
            val installed = awaitGrantInstalled(host, network, source, 2, businessDeadline,
                failureCheckpoint = grantInstallFailureCheckpoint(file, report, "two_target_initial"))
            report.put("distinct_installed_status_base64", encoded(installed.toByteArray()))
            check(cache("distinct_confirmed_before_business").entries.isEmpty())
            fun sameFacts(label: String, old: RuntimeEnhancementTargetCacheEntry, next: RuntimeEnhancementTargetCacheEntry) {
                sameScopedLearningReadFacts(report, label, old, next, normalizeCurrentFacets = origin != null)
            }
            var aEntry: RuntimeEnhancementTargetCacheEntry? = null; var bEntry: RuntimeEnhancementTargetCacheEntry? = null
            val originalGrants = grants.readGrants(fixture)
            val originalSlots = originalGrants.slotsList
            report.put("distinct_original_grants_base64", encoded(originalGrants.toByteArray()))
            var latestInstalled = installed
            currentScopedAuthority = {
                latestInstalled = sameScopedAuthority(latestInstalled,
                    awaitGrantInstalled(host, network, source, 2, businessDeadline,
                        failureCheckpoint = grantInstallFailureCheckpoint(file, report, "two_target_current")))
                val currentGrants = grants.readGrants(fixture)
                check(currentGrants.slotsList == originalSlots && currentGrants.collectionRevision == originalGrants.collectionRevision)
            }
            var renewalObserved = false
            val roles = if (origin == null) listOf("A", "B", "A", "B", "A", "B") else listOf("A", "C", "B", "D", "A", "B")
            for ((ordinal, role) in roles.withIndex()) {
                if (role in setOf("C", "D")) {
                    val currentOrigin = checkNotNull(origin)
                    val direct = role == "C"; val name = if (direct) "gamma" else "delta"
                    val rule = checkNotNull(if (direct) cRule else dRule)
                    val selected = target("domain", currentOrigin.endpoint(name).host, "any", currentOrigin.endpoint(name).port)
                    check(originalSlots.none { it.record.scope.hasRule() && it.record.scope.rule.ruleFingerprint == rule.ruleFingerprint })
                    val label = "controlled_${role}_original_$ordinal"
                    val row = request(label, currentOrigin.probe(name, if (direct) "DIRECT" else "CONTROLLED_PROXY"), rule,
                        if (direct) listOf("DIRECT") else listOf(forwardNode, "ImportedManual"), false)
                    full(row); peerWindow(row, 0, if (direct) 0 else 1)
                    rawOriginal(row, rule, selected, true); closeCapture()
                    check(cache("${label}_no_borrowed_AB_learning", selected).entries.isEmpty())
                    aEntry?.let { sameFacts(label, it, cache("${label}_A_retained", aTarget).entries.single()) }
                    bEntry?.let { sameFacts(label, it, cache("${label}_B_retained", bTarget).entries.single()) }
                    checkNotNull(currentScopedAuthority).invoke()
                    check(originalGroup() == groupBefore); unchanged()
                    checkpoint(file, report, "${label}_complete_same_runtime_source_no_scope_and_AB_facts_unchanged")
                    continue
                }
                val isA = role == "A"
                val prior = if (isA) aEntry else bEntry
                val other = if (isA) bEntry else aEntry
                val selectedTarget = if (isA) aTarget else bTarget
                val rule = if (isA) aRule else bRule
                val consent = if (isA) a else b
                val label = "distinct_${if (isA) "A" else "B"}_${if (prior == null) "cold" else "warm"}_$ordinal"
                if (isA && prior != null && !renewalObserved) {
                    val beforeA = checkNotNull(aEntry); val beforeB = checkNotNull(bEntry)
                    val winnerA = freezeScopedLearningWinner(report, "P07_A_before_existing_warm", beforeA)
                    val winnerB = freezeScopedLearningWinner(report, "P07_B_before_existing_warm", beforeB)
                    awaitScopedLeaseRenewal(file, report, "P07_before_existing_A_warm", installed, businessDeadline,
                        guard = { unchanged(); scopedLearningWinnerWindow(winnerA); scopedLearningWinnerWindow(winnerB) },
                        readCurrent = { latestInstalled })
                    val retainedA = cache("renewal_kept_A_learning", aTarget).entries.single()
                    val retainedB = cache("renewal_kept_B_learning", bTarget).entries.single()
                    sameFacts("renewal_kept_A_learning", beforeA, retainedA)
                    sameFacts("renewal_kept_B_learning", beforeB, retainedB)
                    scopedLearningWinnerCurrent(winnerA, retainedA); scopedLearningWinnerCurrent(winnerB, retainedB)
                    check(sourceMatches(retainedA, a.third, a.second, a.first, aRule, source, config, dns, installed, aRule.originalAdapter) &&
                        sourceMatches(retainedB, b.third, b.second, b.first, bRule, source, config, dns, installed, bRule.originalAdapter))
                    report.put("distinct_grants_after_lease_renewal_base64", encoded(grants.readGrants(fixture).toByteArray()))
                    renewalObserved = true
                }
                val row = request(label, if (isA) aClient else bClient, rule, if (isA) listOf("DIRECT") else listOf(forwardNode, reviewGroup), true)
                full(row); peerWindow(row, if (isA && prior == null) 1 else 0, if (isA) 0 else 1)
                val oldIDs = prior?.transfer?.adoptionsList?.map { it.attemptId }?.toSet().orEmpty()
                val entry = awaitCache(file, report, label, ::cache, selectedTarget, row) { candidate ->
                    if (!sourceMatches(candidate, consent.third, consent.second, consent.first, rule, source, config, dns, installed, rule.originalAdapter)) return@awaitCache false
                    val closed = candidate.transfer.adoptionsList.filter { inWindow(it, row) && it.attemptId !in oldIDs && it.stage == "transport_closed" }
                    val failures = candidate.transfer.adoptionsList.filter { inWindow(it, row) && it.attemptId !in oldIDs && it.stage == "adapter_error" }
                    if (closed.size != 1 || closed.single().adapterChainList != (if (isA) listOf("DIRECT") else listOf(forwardNode, reviewGroup)) ||
                        closed.single().selection.trialIdentitySha256.isNotEmpty() || closed.single().selection.comparisonIdentitySha256.isNotEmpty()) return@awaitCache false
                    if (isA && prior == null) {
                        // Failed DialContext returned no connection, so there
                        // is no returned chain to name. Preserve exact real
                        // candidate/rank/dial failure and the separate peer1
                        // proof; never fabricate a successful actor chain.
                        if (failures.size != 1 || failures.single().adapterChainCount != 0 || failures.single().selection.rankBasis != "original_rule_preferred" ||
                            failures.single().selection.actualAttemptLane != "rank_selected" || failures.single().uploadBytes != 0L || failures.single().downloadBytes != 0L ||
                            failures.single().selection.selectedCandidateIdentity != failures.single().candidateIdentity ||
                            candidate.pathsList.none { it.candidateIdentity == failures.single().candidateIdentity && it.level == "dial" && it.summary.failureCount == 1 } ||
                            closed.single().selection.actualAttemptLane != "ordered_prebusiness_fallback" || closed.single().candidateIdentity == failures.single().candidateIdentity ||
                            closed.single().selection.selectedCandidateIdentity != failures.single().candidateIdentity) return@awaitCache false
                    } else if (failures.isNotEmpty() || closed.single().selection.actualAttemptLane != "rank_selected" ||
                        closed.single().selection.selectedCandidateIdentity != closed.single().candidateIdentity ||
                        prior != null && isA && closed.single().selection.rankBasis == "original_rule_preferred") return@awaitCache false
                    val winner = closed.single().candidateIdentity
                    val digest = if (winner.matches(Regex("sha256:[0-9a-f]{64}"))) winner else "sha256:" + sha256(("route-selection-diagnostic-candidate-v1\u0000" + winner).toByteArray())
                    val ack = observed(label, row, rule).filter { it.getString("event_kind") == "scoped_observation_return" &&
                        it.getString("outcome_stage") == "mobile_terminal_settled" && it.getString("candidate_sha256") == digest &&
                        it.getBoolean("stage_accepted_known") && it.getBoolean("stage_accepted") && it.getBoolean("connection_closed_known") && it.getBoolean("connection_closed") }
                    check(ack.size <= 1); ack.size == 1
                }
                closeCapture()
                if (other != null) sameFacts(label, other, cache("${label}_other_unchanged", if (isA) bTarget else aTarget).entries.single())
                if (isA) aEntry = entry else bEntry = entry
                checkNotNull(currentScopedAuthority).invoke()
                unchanged(); checkpoint(file, report, "${label}_complete_exact_own_terminal_ACK_and_other_target_unchanged")
            }
            val finalA = checkNotNull(aEntry); val finalB = checkNotNull(bEntry)
            check(renewalObserved)
            check(finalA.recordId != finalB.recordId && finalA.source.scopeSha256 != finalB.source.scopeSha256 &&
                finalA.source.ruleFingerprint != finalB.source.ruleFingerprint && finalA.source.originalAdapter == NODE && finalB.source.originalAdapter == reviewGroup)
            val groupAfter = originalGroup(); check(groupAfter == groupBefore)
            report.put("distinct_native_group_after_base64", encoded(groupAfter.toByteArray()))
            report.put("experiment_passed", true).put("distinct_DOMAIN_DIRECT_MATCH_proxy_functional_proved", true)
                .put("alternating_actual_sequence", if (origin == null) "A_cold_B_cold_A_warm_B_warm_A_warm_B_warm" else "A_cold_C_DIRECT_B_cold_D_manual_proxy_A_warm_B_warm")
                .put("controlled_C_D_same_runtime_actual_exits_proved", origin != null)
                .put("same_exit_authority_leak_proved_absent_for_these_exact_sources", true).put("value_20_samples_proof", false)
                .put("useful_download_speed_proof", false).put("P07_accepted", false)
            checkpoint(file, report, "distinct_exit_functional_complete_before_exact_owned_cleanup")
        } catch (error: Throwable) {
            failure = error; report.put("failure_class", error.javaClass.simpleName)
            checkpoint(file, report, "distinct_exit_failed_assertion_preserved"); throw error
        } finally {
            wire.absoluteDeadline = entryDeadline
            val calibrationClosed = runCatching {
                if (report.optBoolean("controlled_proxy_calibration_started")) {
                    val verdict = AndroidScopedControlledOrigin.closeExactProxyCalibration(run)
                    report.put("controlled_proxy_calibration_cleanup", verdict)
                    verdict.optJSONObject("original_result")?.let { report.put("controlled_B_underlay_proxy_calibration", it) }
                    check(verdict.getBoolean("known") && verdict.getBoolean("worker_and_transport_closed"))
                }
            }
            val observationClosed = runCatching { closeCapture() }
            val forwardClosed = runCatching { forwardPeer?.close(); forwardPeer?.snapshot()?.let {
                report.put("owned_forward_proxy_cleanup", it)
                check(it.getBoolean("server_closed") && it.getBoolean("worker_terminated") && !it.getBoolean("socket_active"))
            } }
            val rejectedClosed = runCatching { rejectPeer?.close(); rejectPeer?.snapshot()?.let {
                report.put("owned_proxy_cleanup", it)
                check(it.getBoolean("server_closed") && it.getBoolean("worker_terminated") && !it.getBoolean("socket_active"))
            } }
            val cleaned = runCatching { restore(context, host, core, runtime, grants, wire, file, report, false, awaitFullResources = true) }
            val cleanupError = calibrationClosed.exceptionOrNull() ?: observationClosed.exceptionOrNull() ?: forwardClosed.exceptionOrNull() ?: rejectedClosed.exceptionOrNull() ?: cleaned.exceptionOrNull()
            cleanupError?.let {
                report.put("cleanup", "failed").put("cleanup_failure_class", it.javaClass.simpleName)
                checkpoint(file, report, "distinct_exit_cleanup_failed_recover_exact_run")
                if (failure != null) failure.addSuppressed(it) else throw it
            }
        }
    }

    @Test fun learnedOwnedTargetThenExactSelfSIGKILLSeedsRealRestart() {
        assumeTrue("dedicated owned real process death only", InstrumentationRegistry.getArguments()
            .getString("netpilotScopedLearningProcessDeath") == "true")
        confirmedRuleJourney(cacheClearSlice = true, processDeathSlice = true)
    }

    private fun confirmedRuleJourney(cancellationSlice: Boolean = false, cacheClearSlice: Boolean = false, twoTargetIsolationSlice: Boolean = false,
        processDeathSlice: Boolean = false, trustedDomainSameMatchSlice: Boolean = false) {
        val entryDeadline = SystemClock.elapsedRealtime() + 480_000L
        val businessDeadline = entryDeadline - 120_000L
        check(!trustedDomainSameMatchSlice || !cancellationSlice && !cacheClearSlice && !twoTargetIsolationSlice && !processDeathSlice)
        val twoDomainClients = twoTargetIsolationSlice || trustedDomainSameMatchSlice
        val args = InstrumentationRegistry.getArguments()
        assumeTrue("dedicated public scoped learning only", args.getString("netpilotScopedPublicLearning") == "true")
        val run = runID(args)
        val origin = AndroidScopedControlledOrigin.load(InstrumentationRegistry.getInstrumentation().targetContext, args, run)
        check(origin == null || !cancellationSlice && (twoTargetIsolationSlice || processDeathSlice || trustedDomainSameMatchSlice)) {
            "controlled origin is limited to the reviewed P08 / trusted-domain journeys"
        }
        if (trustedDomainSameMatchSlice) checkNotNull(origin) { "trusted domains require the exact controlled DNS / peer manifest" }
        val HOST = origin?.endpoint("gamma")?.host ?: AndroidScopedPublicLearningInstrumentedTest.HOST
        val secondHost = origin?.endpoint("delta")?.host ?: "cn.bing.com"
        val requestPort = origin?.endpoint("gamma")?.port ?: 443
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val file = checkpointFile(context, run)
        check(!checkpointExists(file)) { "fresh run required; interrupted run uses recovery only" }
        check(VpnService.prepare(context) == null) { "test never clicks or fabricates VPN permission" }
        NetpilotRuntime.setup(context)
        val host = ProductionControlV1ConnectedTestClient(context)
        val core = CoreControlV1ConnectedTestClient(context)
        val runtime = TypedRuntimeTestClient(context)
        val grants = EnhancementGrantLifecycleConnectedTestClient(context)
        val before = catalog(core)
        val original = before.profilesList.single { it.id == before.activeProfileId }
        check(before.profilesList.sortedWith(compareByDescending<ProfileSummary> { it.updatedUnixSeconds }.thenBy { it.id }).first().id == original.id) {
            "original active must be the native deletion fallback before any mutation"
        }
        val initial = host.tunnelStatus()
        check(initial.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED &&
            !initial.runtime.hostRuntimeActive && !initial.runtime.ingressActive && !initial.runtime.controlEndpointActive) {
            "do not stop or take over an original running/unknown user VPN"
        }
        val manager = context.getSystemService(Context.CONNECTIVITY_SERVICE) as ConnectivityManager
        val initialNetwork = checkNotNull(manager.activeNetwork)
        val caps = checkNotNull(manager.getNetworkCapabilities(initialNetwork))
        check(caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET) &&
            caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_VALIDATED) && !caps.hasTransport(NetworkCapabilities.TRANSPORT_VPN))
        val preferences = host.uiPreferences()
        val report = JSONObject().put("schema_version", 1).put("run_id", run)
            .put("purpose", "explicit_RULE_public_cold_warm_functional_and_same_exit_denial")
            .put("schema_fingerprint", SchemaMetadata.SCHEMA_FINGERPRINT)
            .put("installed_apk_sha256", fileSHA256(File(context.applicationInfo.sourceDir)))
            .put("original_active_profile_id", original.id).put("original_was_running", false)
            .put("original_preferences_sha256", preferenceHash(preferences))
            .put("original_profiles", protectedProfiles(host, core, runtime, grants, before)).put("original_documents", documents(context))
            .put("exchanges", JSONArray()).put("cache_page_exchanges", JSONArray()).put("public_requests", JSONArray())
            .put("native_flows", JSONArray()).put("cleanup", "pending").put("experiment_passed", false)
            .put("active_probes", 0).put("client_retries", 0).put("whole_goal_accepted", false)
            .put("negative_correlation", "unique_serial_window_and_original_source_rule_not_http_or_scoped_attempt_identity")
            .put("scoped_budget_boot_count", android.provider.Settings.Global.getInt(context.contentResolver, android.provider.Settings.Global.BOOT_COUNT).also { check(it >= 0) })
            .put("scoped_entry_started_elapsed_ms", entryDeadline - 480_000L).put("scoped_entry_budget_ms", 480_000L).put("scoped_entry_deadline_elapsed_ms", entryDeadline)
            .put("scoped_business_deadline_elapsed_ms", businessDeadline)
        if (trustedDomainSameMatchSlice) report.put("purpose", "actual_trusted_domains_same_MATCH_single_grant")
            .put("trusted_different_domain_same_MATCH_accepted", false).put("P07_accepted", false).put("P08_accepted", false)
        if (processDeathSlice) {
            check(args.getString("netpilotExpectedAppSHA256") == report.getString("installed_apk_sha256"))
            report.put("process_restart", true).put("process_restart_complete", false)
        }
        origin?.let { report.put("controlled_origin", it.facts()) }
        checkpoint(file, report, "original_state_captured_no_profile_or_grant_mutation")
        val wire = Wire(context, file, report, cacheClearOperations = cacheClearSlice, absoluteDeadline = businessDeadline)
        var proxy: OwnedScopedConnectRejectProxy? = null
        var failure: Throwable? = null
        var warmSelectionToken: String? = null
        var warmSelectionLabel: String? = null
        var sameMatchGrantSnapshot: ReadEnhancementGrantsResponse? = null
        var sameMatchOriginalADeadline = 0L
        var warmSelectionCleanupUnknown = false
        var currentScopedAuthority: (() -> Unit)? = null
        fun closeWarmSelectionCapture() {
            warmSelectionToken?.let { token ->
                val raw = Mihomo.endRouteSelectionDiagnosticCaptureJSON(token)
                check(raw.toByteArray().size <= 64 * 1024)
                val ended = JSONObject(raw)
                report.put(if (trustedDomainSameMatchSlice) "${checkNotNull(warmSelectionLabel)}_capture_ended"
                    else if (warmSelectionLabel == "warm") "warm_selection_capture_ended"
                    else "${checkNotNull(warmSelectionLabel)}_ack_capture_ended", ended)
                check(ended.getString("capture_token") == token && ended.getBoolean("closed") &&
                    ended.getBoolean("observer_released") && ended.getBoolean("timer_released"))
                warmSelectionToken = null; warmSelectionLabel = null; warmSelectionCleanupUnknown = false
                check(ended.getLong("dropped_count") == 0L) { "owned observation evidence incomplete after resource release" }
            }
            check(!warmSelectionCleanupUnknown) { "warm observation cleanup unknown" }
        }
        try {
            checkpoint(file, report, "baseline_public_calibration_pending_before_fixture_vpn")
            val calibration = (origin?.probe("gamma") ?: AndroidScopedPublicResponseProbe()).request("baseline_host", literalIPv4 = origin?.peer?.directIPv4, absoluteDeadline = businessDeadline)
            report.getJSONArray("public_requests").put(scopedPublicResponseJSON(calibration).put("role", "calibration_not_product_optimization"))
            checkpoint(file, report, "baseline_public_calibration_retained")
            full(calibration)
            val publicIP = checkNotNull(calibration.resolvedConnectIP)
            check(publicIP.matches(Regex("[0-9.]{7,15}"))) { "calibration must actually resolve a public IPv4 for same-exit control" }
            val expectedSHA = checkNotNull(calibration.observedBodySHA256)
            val probe = origin?.probe("gamma") ?: AndroidScopedPublicResponseProbe(expectedSHA)
            val secondProbe = if (twoDomainClients) {
                checkpoint(file, report, "second_fixed_domain_calibration_pending")
                val second = (origin?.probe("delta") ?: AndroidScopedPublicResponseProbe(hostname = "cn.bing.com")).request("baseline_second_domain", literalIPv4 = origin?.peer?.directIPv4, absoluteDeadline = businessDeadline)
                report.getJSONArray("public_requests").put(scopedPublicResponseJSON(second).put("role", "independent_second_domain_calibration_not_routing_proof"))
                checkpoint(file, report, "second_fixed_domain_calibration_retained")
                full(second)
                report.put("second_domain", secondHost).put("second_calibrated_body_sha256", checkNotNull(second.observedBodySHA256))
                origin?.probe("delta") ?: AndroidScopedPublicResponseProbe(second.observedBodySHA256, hostname = "cn.bing.com")
            } else null
            if (!trustedDomainSameMatchSlice) {
                checkpoint(file, report, "baseline_literal_ip_calibration_pending")
                val ipCalibration = probe.request("baseline_literal_ip", literalIPv4 = publicIP, absoluteDeadline = businessDeadline)
                report.getJSONArray("public_requests").put(scopedPublicResponseJSON(ipCalibration).put("role", "same_public_IP_content_calibration_not_routing_proof"))
                checkpoint(file, report, "baseline_literal_ip_calibration_retained")
                full(ipCalibration)
            } else {
                val controlled = checkNotNull(origin)
                check(HOST != secondHost && controlled.endpoint("gamma").port == controlled.endpoint("delta").port &&
                    publicIP == controlled.peer.directIPv4)
                report.put("same_MATCH_public_ipv4", publicIP).put("same_MATCH_public_port", requestPort)
                    .put("same_MATCH_domains", JSONArray(listOf(HOST, secondHost)))
            }
            check(manager.activeNetwork == initialNetwork && host.tunnelStatus().lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED)
            report.put("calibrated_public_ipv4", publicIP).put("calibrated_body_sha256", expectedSHA)
            checkpoint(file, report, "owned_connect_peer_start_pending")
            val ownedProxy = if (twoDomainClients) OwnedScopedConnectRejectProxy(run, publicIP,
                approvedDomains = setOf(HOST, secondHost), controlled = origin) else OwnedScopedConnectRejectProxy(run, publicIP, approvedDomains = setOf(HOST), controlled = origin)
            proxy = ownedProxy
            val originalYAML = fixtureYAML(run, ownedProxy.port, publicIP, origin)
            val yaml = when {
                trustedDomainSameMatchSlice -> originalYAML.substringBefore("rules:\n") + "rules:\n  - MATCH,$NODE\n"
                twoTargetIsolationSlice -> originalYAML.replace("  - DOMAIN,$HOST,$NODE",
                    "  - DOMAIN,$HOST,$NODE\n  - DOMAIN,$secondHost,$NODE")
                else -> originalYAML
            }
            val sourceName = "scoped-public-learning-$run.yaml"
            report.put("fixture_source_name", sourceName).put("fixture_content_sha256", "sha256:" + sha256(yaml.toByteArray()))
                .put("owned_proxy", ownedProxy.snapshot())
            checkpoint(file, report, "owned_fixture_identity_captured_before_save")
            origin?.requireCurrent()
            val fixture = wire.saveFixture(sourceName, yaml)
            check(fixture.isNotBlank() && !report.getJSONObject("original_profiles").has(fixture))
            report.put("fixture_profile_id", fixture)
            checkpoint(file, report, "owned_fixture_saved")
            val appScope = AppVpnScope.newBuilder().setMode(AppVpnScopeMode.APP_VPN_SCOPE_MODE_INCLUDE).addPackageNames(context.packageName).build()
            wire.mutate("own_main_uid_scope", ExecuteRequest.newBuilder().setUpdateAppVpnScope(UpdateAppVpnScopeRequest.newBuilder()
                .setProfileId(fixture).setScope(appScope).setExpectedConfigurationRevision(host.appVpnScope(fixture).configurationRevision)).build(),
                Operation.OPERATION_UPDATE_APP_VPN_SCOPE)
            check(host.appVpnScope(fixture).scope == appScope)
            // The versioned own Profile policy supplies behavior, never authorization. Its
            // global smart preference is unchanged; only a reviewed RULE can enable this exit.
            report.put("own_policy_before_start_base64", encoded(runtime.runtimeConfig(fixture).routingPolicy.toByteArray()))
                .put("original_smart_preference_value", preferences.smartRouting).put("global_smart_preference_mutated", false)
            origin?.requireCurrent()
            wire.start(fixture, preferences.smartRouting)
            val appliedStatus = running(host, fixture, businessDeadline)
            val network = checkNotNull(AndroidRoutingNetworkContextAuthority.snapshot())
            val config = runtime.runtimeConfig(fixture)
            val session = appliedStatus.lifecycle.session.session
            val artifact = appliedStatus.lifecycle.artifactApply.appliedArtifact
            val source = awaitSource(host, fixture, artifact.configSha256, businessDeadline)
            val dns = checkNotNull(AndroidDNSCaptureStatus.decode(AndroidNativeDNSCapture.status()).source)
            check(dns.ownerEpoch == source.ownerEpoch && dns.artifactSHA256 == source.artifactSha256 &&
                dns.androidNetworkGeneration == network.androidNetworkGeneration && dns.networkGeneration == network.revision && dns.dnsEpoch == network.dnsEpoch)
            val bundle = checkNotNull(AndroidVpnProcessController.dataPlaneEvidenceBundle())
            check(bundle.resources?.let { it.tunOpen && !it.selfExcludedFromVpn && it.declaredOwner?.artifact?.configSHA256 == artifact.configSha256 } == true)
            val applied = checkNotNull(AndroidNetpilotPlatformStateProcessRuntime.acquiredOrNull()).repository.snapshotAuthority().tunnelSession
            check(applied != null && applied.profileID == fixture && applied.ref.token == session.ref.opaqueId &&
                applied.ref.generation == session.ref.generation && applied.revision == session.revision &&
                sha256(checkNotNull(applied.config).toByteArray()) == artifact.configSha256)
            report.put("fixture_configuration_revision", config.configurationRevision).put("source_base64", encoded(source.toByteArray()))
                .put("network_base64", encoded(network.toProto().toByteArray())).put("dns_source_base64", encoded(dns.toProto().toByteArray()))
                .put("session_base64", encoded(session.toByteArray())).put("artifact_base64", encoded(artifact.toByteArray()))
            checkpoint(file, report, "actual_owned_vpn_applied_source_captured")
            fun unchanged() {
                check(SystemClock.elapsedRealtime() < businessDeadline)
                origin?.requireCurrent()
                if (trustedDomainSameMatchSlice && sameMatchOriginalADeadline > 0L)
                    check(System.currentTimeMillis() < sameMatchOriginalADeadline) { "no new business or isolation credit after original A deadline" }
                val status = host.tunnelStatus()
                check(status.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING && status.lifecycle.profileId == fixture &&
                    status.lifecycle.session.session == session && status.lifecycle.artifactApply.appliedArtifact == artifact)
                check(AndroidRoutingNetworkContextAuthority.snapshot() == network && runtime.runtimeConfig(fixture).configurationRevision == config.configurationRevision)
                check(awaitSource(host, fixture, artifact.configSha256, businessDeadline) == source)
                check(AndroidDNSCaptureStatus.decode(AndroidNativeDNSCapture.status()).source == dns)
                check(preferenceHash(host.uiPreferences()) == report.getString("original_preferences_sha256"))
                currentScopedAuthority?.invoke()
                sameMatchGrantSnapshot?.let { expected ->
                    val current = grants.readGrants(fixture)
                    check(current.collectionRevision == expected.collectionRevision && current.slotsList == expected.slotsList)
                    check(current.slotsCount == 1 && current.slotsList.single().desiredState == "active")
                }
            }
            val firstChoicesConfig = runtime.runtimeConfig(fixture)
            check(firstChoicesConfig.configurationRevision == config.configurationRevision)
            val choices = wire.read("real_rule_choices", ExecuteRequest.newBuilder().setReadEnhancementGrantChoices(ReadEnhancementGrantChoicesRequest.newBuilder()
                .setProfileId(fixture).setExpectedStateVersion(firstChoicesConfig.stateVersion).setExpectedConfigurationRevision(config.configurationRevision)
                .setExpectedArtifactSha256(source.artifactSha256).setExpectedOwnerEpoch(source.ownerEpoch)
                .setKind(EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_RULE).setLimit(32)).build()).readEnhancementGrantChoices
            check(choices.profileId == fixture && choices.configurationRevision == config.configurationRevision && choices.nextOffset == choices.totalChoices)
            val domainRule = if (trustedDomainSameMatchSlice) choices.rulesList.single().also {
                check(it.kind.equals("MATCH", true) && it.descriptorKnown && !it.disabled && !it.adapterIsGroup && it.originalAdapter == NODE)
            } else choices.rulesList.single { it.kind.equals("DOMAIN", true) && it.value == HOST }
            val secondDomainRule = if (trustedDomainSameMatchSlice) domainRule else if (twoTargetIsolationSlice) {
                val secondDomainRule = choices.rulesList.single { it.kind.equals("DOMAIN", true) && it.value == secondHost }
                check(secondProbe != null && secondDomainRule.descriptorKnown && !secondDomainRule.disabled &&
                    !secondDomainRule.adapterIsGroup && secondDomainRule.originalAdapter == NODE &&
                    secondDomainRule.bindingOrdinal != domainRule.bindingOrdinal && secondDomainRule.ruleFingerprint != domainRule.ruleFingerprint)
                report.put("second_domain_rule_base64", encoded(secondDomainRule.toByteArray())).put("P08_accepted", false)
                checkpoint(file, report, "second_actual_domain_rule_retained")
                secondDomainRule
            } else null
            val ipRule = if (trustedDomainSameMatchSlice) null else choices.rulesList.single {
                it.value == "$publicIP/32" && it.kind.replace("-", "").equals("IPCIDR", true)
            }
            for (rule in listOfNotNull(domainRule, ipRule)) check(rule.descriptorKnown && !rule.disabled && !rule.adapterIsGroup && rule.originalAdapter == NODE)
            report.put("domain_rule_base64", encoded(domainRule.toByteArray()))
            ipRule?.let { report.put("ip_rule_base64", encoded(it.toByteArray())) }
            if (trustedDomainSameMatchSlice) report.put("MATCH_rule_base64", encoded(domainRule.toByteArray()))
            val domain = target("domain", HOST, "any", requestPort)
            val ipTarget = target("ipv4", publicIP, "ipv4", requestPort)
            fun cache(label: String, selected: RuntimeTargetIdentity? = null): EnhancementGrantLifecycleConnectedTestClient.TargetCacheSnapshot {
                unchanged()
                val first = RuntimeEnhancementTargetCachePageFirst.newBuilder().setProfileId(fixture).setPageSize(if (selected == null) 8 else 2)
                selected?.let(first::setTarget)
                return grants.readTargetCache(first.build()) { page ->
                    report.getJSONArray("cache_page_exchanges").put(JSONObject().put("label", label)
                        .put("request_base64", encoded(page.request.toByteArray())).put("response_base64", encoded(page.response.toByteArray())))
                    checkpoint(file, report, "${label}_cache_page_retained")
                }.also { snapshot ->
                    if (trustedDomainSameMatchSlice && selected != null) check(snapshot.entries.all { it.target == selected })
                }
            }
            fun request(label: String, literal: String? = null, capture: Boolean = false,
                selectedProbe: AndroidScopedPublicResponseProbe = probe,
                selectedRule: EnhancementGrantRuleChoice = domainRule): AndroidScopedPublicResponseProbe.Report {
                unchanged()
                val startProxy = ownedProxy.settledSnapshot()
                report.put("pending_public_request", label).put("owned_proxy", startProxy)
                checkpoint(file, report, "${label}_single_client_request_pending")
                val flow = AtomicReference<JSONObject?>()
                val observeWarm = !cancellationSlice && (label == "warm" && args.getString("netpilotScopedWarmSelectionCapture") == "true" ||
                    trustedDomainSameMatchSlice && label in setOf("warm", "second_warm", "same_MATCH_A_warm_after_B"))
                val observeColdAck = (cacheClearSlice || trustedDomainSameMatchSlice) && label in setOf("cold", "cache_clear_new_cold", "second_cold")
                // Keep this serial isolation journey at an actual terminal boundary:
                // durable warm facts alone can precede that request's Native ACK.
                val observeWarmAck = twoTargetIsolationSlice && label in setOf("warm", "second_warm", "second_warm_after_A_clear", "cache_clear_new_warm")
                val observeTerminalAck = observeColdAck || observeWarmAck
                var warmFailure: Throwable? = null
                val row = try {
                    if (observeWarm || observeTerminalAck) {
                        if (observeTerminalAck) check(warmSelectionToken == null)
                        val raw = Mihomo.beginRouteSelectionDiagnosticCaptureJSON(source.ownerEpoch, source.artifactSha256)
                        warmSelectionCleanupUnknown = true
                        warmSelectionToken = JSONObject(raw).getString("capture_token")
                        warmSelectionLabel = label
                        check(Regex("rsdc1:[0-9a-f]{32}").matches(checkNotNull(warmSelectionToken)) && raw.toByteArray().size <= 64 * 1024)
                        report.put(if (trustedDomainSameMatchSlice) "${label}_capture_begin"
                            else if (observeColdAck) "cold_ack_capture_begin" else "warm_selection_capture_begin", JSONObject(raw))
                    }
                    selectedProbe.request(label, literalIPv4 = literal,
                        onTLSVerified = if (capture) ({ value: AndroidScopedPublicResponseProbe.Report -> flow.set(captureFlow(value, selectedRule, source, absoluteDeadline = businessDeadline)) }) else null, absoluteDeadline = businessDeadline).also { actual ->
                        if (observeWarm) {
                            report.put(if (trustedDomainSameMatchSlice) "${label}_capture_client_result" else "warm_selection_capture_client_result", scopedPublicResponseJSON(actual))
                            val raw = Mihomo.readRouteSelectionDiagnosticCaptureJSON(checkNotNull(warmSelectionToken))
                            check(raw.toByteArray().size <= 64 * 1024)
                            val observed = JSONObject(raw); report.put(if (trustedDomainSameMatchSlice) "${label}_capture_read" else "warm_selection_capture_before_end", observed)
                            val rows = observed.getJSONArray("rows"); val beginSource = observed.getJSONObject("begin_source")
                            val correlated = (0 until rows.length()).map(rows::getJSONObject).filter { event ->
                                val actualSource = event.getJSONObject("source")
                                observed.getString("owner_epoch") == source.ownerEpoch && observed.getString("artifact_sha256") == source.artifactSha256 &&
                                    event.getInt("source_port") == actual.applicationLocalPort && event.getInt("destination_port") == requestPort &&
                                    event.getString("rule_fingerprint") == selectedRule.ruleFingerprint && event.getInt("rule_index") == selectedRule.ruleIndex &&
                                    event.getBoolean("source_matches_begin") && event.getBoolean("owner_same_at_observation") &&
                                    actualSource.getLong("native_epoch") > 0 && actualSource.getLong("native_epoch") == beginSource.getLong("native_epoch") &&
                                    listOf("rule_revision", "proxy_revision").all { key -> actualSource.getString(key) == beginSource.getString(key) &&
                                        actualSource.getString(key).matches(Regex("sha256:[0-9a-f]{64}")) } &&
                                    event.getLong("started_unix_ns") / 1_000_000 >= actual.startedUnixMS - 250 &&
                                    event.getLong("finished_unix_ns") >= event.getLong("started_unix_ns") &&
                                    event.getLong("finished_unix_ns") / 1_000_000 <= checkNotNull(actual.endedUnixMS) + 250
                            }
                            report.put(if (trustedDomainSameMatchSlice) "${label}_selection_correlated_rows" else "warm_selection_correlated_rows", JSONArray(correlated))
                                .put(if (trustedDomainSameMatchSlice) "${label}_selection_correlated_count" else "warm_selection_correlated_count", correlated.size)
                                .put("warm_selection_correlation", "recorded_source_rule_port_window_no_shared_attempt_ID_or_inferred_missing_row")
                        }
                    }
                } catch (error: Throwable) { warmFailure = error; throw error }
                finally {
                    if (observeWarm && !observeTerminalAck || observeTerminalAck && warmFailure != null) runCatching { closeWarmSelectionCapture() }.exceptionOrNull()?.let {
                        if (warmFailure != null) { if (warmFailure !== it) warmFailure.addSuppressed(it) } else throw it
                    }
                }
                val endProxy = ownedProxy.settledSnapshot()
                val proof = scopedPublicResponseJSON(row).put("proxy_before", startProxy).put("proxy_after", endProxy)
                    .put("request_correlation", "single_serial_request_window_not_shared_attempt_ID")
                flow.get()?.let { proof.put("actual_native_flow", it); report.getJSONArray("native_flows").put(it) }
                report.getJSONArray("public_requests").put(proof); report.put("owned_proxy", endProxy)
                checkpoint(file, report, "${label}_actual_client_and_peer_facts_retained")
                settled(row)
                if (trustedDomainSameMatchSlice && capture) {
                    val native = checkNotNull(flow.get()).getJSONObject("metadata")
                    check(native.getString("host") == row.hostname && native.getString("network") == "tcp" &&
                        native.getString("type") == "Tun" && native.getString("routeTargetHostSource") == "fake_ip" &&
                        native.getString("routeTargetHostConfidence") == "current_mapping" && native.getBoolean("routeTargetDestinationIsFakeIP") &&
                        native.getString("routeTargetOriginalIP") == row.resolvedConnectIP &&
                        native.getString("routeRuleFingerprint") == domainRule.ruleFingerprint && native.getString("routeOriginalAdapter") == NODE)
                    report.put("${label}_current_trusted_domain_native_flow_proved", true)
                }
                unchanged()
                return row
            }
            fun coldNativeAck(entry: RuntimeEnhancementTargetCacheEntry, row: AndroidScopedPublicResponseProbe.Report,
                selectedRule: EnhancementGrantRuleChoice = domainRule): Boolean {
                if (!cacheClearSlice && !trustedDomainSameMatchSlice) return true
                val good = entry.transfer.adoptionsList.single { inWindow(it, row) && it.stage == "transport_closed" && "DIRECT" in it.adapterChainList }
                val token = checkNotNull(warmSelectionToken) { "owned cold native ACK capture token missing" }
                val raw = Mihomo.readRouteSelectionDiagnosticCaptureJSON(token)
                check(raw.toByteArray(Charsets.UTF_8).size <= 64 * 1024)
                val observed = JSONObject(raw)
                check(observed.getString("capture_token") == token && observed.getString("owner_epoch") == source.ownerEpoch &&
                    observed.getString("artifact_sha256") == source.artifactSha256 && observed.getLong("dropped_count") == 0L)
                val identity = good.candidateIdentity
                val candidateSHA = if (Regex("sha256:[0-9a-f]{64}").matches(identity)) identity
                    else "sha256:" + sha256(("route-selection-diagnostic-candidate-v1\u0000" + identity).toByteArray(Charsets.UTF_8))
                val rows = observed.getJSONArray("rows"); val beginSource = observed.getJSONObject("begin_source")
                val settled = (0 until rows.length()).map(rows::getJSONObject).filter { event ->
                    event.getString("event_kind") == "scoped_observation_return" && event.getString("outcome_stage") == "mobile_terminal_settled" &&
                        event.getBoolean("stage_accepted_known") && event.getBoolean("stage_accepted") &&
                        event.getBoolean("connection_closed_known") && event.getBoolean("connection_closed") &&
                        event.getInt("source_port") == row.applicationLocalPort && event.getInt("destination_port") == requestPort &&
                        event.getString("network") == "tcp" && event.getString("rule_fingerprint") == selectedRule.ruleFingerprint &&
                        event.getInt("rule_index") == selectedRule.ruleIndex && event.getBoolean("source_matches_begin") &&
                        event.getBoolean("owner_same_at_observation") && event.getJSONObject("source").toString() == beginSource.toString() &&
                        event.getString("candidate_sha256") == candidateSHA
                }
                report.put(if (trustedDomainSameMatchSlice) "${row.label}_capture_read" else "cold_ack_read", observed).put("cold_ack_request_id", row.requestID)
                    .put("cold_native_ack_matched_count", settled.size).put("cold_native_ack_pending", settled.isEmpty())
                checkpoint(file, report, if (settled.isEmpty()) "${row.label}_raw_present_native_ACK_pending" else "${row.label}_native_ACK_observed")
                check(settled.size <= 1) { "owned cold native ACK correlation ambiguous" }
                if (settled.isEmpty()) return false // Original awaitCache8s/100ms loop, no new deadline or traffic.
                report.put("${row.label}_published_native_ack_matched_count", 1)
                    .put("${row.label}_published_native_ack_request_id", row.requestID)
                closeWarmSelectionCapture()
                return true
            }
            fun proxyWindow(row: AndroidScopedPublicResponseProbe.Report, expectedStatus: Int, exact: Int? = null) {
                val proof = report.getJSONArray("public_requests").getJSONObject(report.getJSONArray("public_requests").length() - 1)
                val a = proof.getJSONObject("proxy_before").getInt("accepted_connections")
                val b = proof.getJSONObject("proxy_after").getInt("accepted_connections")
                if (exact != null) check(b - a == exact) { "actual CONNECT count differs; do not substitute inferred learning" }
                else check(b > a) { "original controlled proxy was not actually attempted" }
                val receipts = proof.getJSONObject("proxy_after").getJSONArray("connections")
                for (index in a until b) {
                    val receipt = receipts.getJSONObject(index)
                    check(receipt.getBoolean("approved_authority") && receipt.getBoolean("response_written") && receipt.getBoolean("socket_closed") &&
                        receipt.getInt("response_status") == expectedStatus &&
                        (if (row.literalIPControl) receipt.getString("authority") in setOf("$publicIP:$requestPort", "$HOST:$requestPort") && receipt.getBoolean("literal_ip_control_window")
                            else receipt.getString("authority") == "${row.hostname}:$requestPort" && !receipt.getBoolean("literal_ip_control_window")) &&
                        receipt.getLong("started_unix_ms") in row.startedUnixMS - 250..checkNotNull(row.endedUnixMS) + 250)
                }
            }
            check(grants.readGrants(fixture).slotsCount == 0 && cache("before_ungranted").entries.isEmpty())
            val ungranted = request("ungranted_original")
            negative(ungranted); proxyWindow(ungranted, 502)
            readRawMatch(wire, file, report, fixture, domain, network, source, config.configurationRevision, domainRule, ungranted)
            check(cache("after_ungranted").entries.isEmpty()) { "ungranted traffic manufactured scoped learning" }
            // Telemetry may advance StateVersion; preview must use fresh real choices, not the
            // older first request's version, and its RULE still joins the exact retained match.
            val (freshChoices, review) = wire.readRuleReviewWithConflicts(
                "fresh_choices_before_review", "RULE_review", businessDeadline, domainRule,
                EnhancementGrantPermissionIntent.newBuilder().setProxyToDirect(true).setDirectToProxy(false)
                    .setWithinOriginalGroup(false).setActiveProbe(false).setHedge(false).build(), { unchanged() }) {
                val current = runtime.runtimeConfig(fixture)
                check(current.configurationRevision == config.configurationRevision)
                ReadEnhancementGrantChoicesRequest.newBuilder().setProfileId(fixture).setExpectedStateVersion(current.stateVersion)
                    .setExpectedConfigurationRevision(config.configurationRevision).setExpectedArtifactSha256(source.artifactSha256)
                    .setExpectedOwnerEpoch(source.ownerEpoch).setKind(EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_RULE).setLimit(32).build()
            }
            check(review.scope.hasRule() && review.scope.rule.ruleFingerprint == domainRule.ruleFingerprint && review.scope.rule.originalAdapter == NODE)
            permissions(review.permissions)
            check(grants.readGrants(fixture).slotsCount == 0 && cache("review_did_not_grant").entries.isEmpty())
            val confirmed = wire.mutate("RULE_confirm", ExecuteRequest.newBuilder().setConfirmEnhancementGrant(ConfirmEnhancementGrantRequest.newBuilder()
                .setProfileId(fixture).setReviewId(review.reviewId).setReviewSha256(review.reviewSha256)
                .setExpectedCollectionRevision(review.collectionRevision).setExpectedSlotRevision(review.slotRevision)).build(),
                Operation.OPERATION_CONFIRM_ENHANCEMENT_GRANT).confirmEnhancementGrant
            check(confirmed.mutation.state == MutationState.MUTATION_STATE_COMMITTED && confirmed.result.desiredState == "active")
            val slot = grants.readGrants(fixture).slotsList.single()
            check(slot.desiredState == "active" && slot.record.recordId == confirmed.result.recordId && slot.scopeSha256 == review.scopeSha256 &&
                slot.record.identitySha256 == confirmed.result.recordSha256 && slot.record.origin == "explicit_review_confirm" && slot.record.scope == review.scope)
            permissions(slot.record.permissions)
            report.put("confirmed_record_id", slot.record.recordId).put("confirmed_record_sha256", slot.record.identitySha256)
            var secondChoices: ReadEnhancementGrantChoicesResponse? = null
            var secondReview: EnhancementGrantReview? = null
            var secondSlot: EnhancementGrantSlot? = null
            if (twoTargetIsolationSlice) {
                val secondRule = checkNotNull(secondDomainRule)
                val (fresh, reviewed) = wire.readRuleReviewWithConflicts(
                    "second_RULE_fresh_choices", "second_RULE_review", businessDeadline, secondRule,
                    EnhancementGrantPermissionIntent.newBuilder().setProxyToDirect(true).setDirectToProxy(false)
                        .setWithinOriginalGroup(false).setActiveProbe(false).setHedge(false).build(), { unchanged() }) {
                    val current = runtime.runtimeConfig(fixture)
                    check(current.configurationRevision == config.configurationRevision)
                    ReadEnhancementGrantChoicesRequest.newBuilder().setProfileId(fixture).setExpectedStateVersion(current.stateVersion)
                        .setExpectedConfigurationRevision(config.configurationRevision).setExpectedArtifactSha256(source.artifactSha256)
                        .setExpectedOwnerEpoch(source.ownerEpoch).setKind(EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_RULE).setLimit(32).build()
                }
                check(fresh.nextOffset == fresh.totalChoices && fresh.catalogIdentitySha256 == freshChoices.catalogIdentitySha256 &&
                    fresh.rulesList.single { it.ruleFingerprint == secondRule.ruleFingerprint } == secondRule)
                check(reviewed.scope.hasRule() && reviewed.scope.rule.ruleFingerprint == secondRule.ruleFingerprint &&
                    reviewed.scope.rule.originalAdapter == NODE && reviewed.scopeSha256 != review.scopeSha256)
                permissions(reviewed.permissions)
                check(grants.readGrants(fixture).slotsList == listOf(slot) && cache("second_review_no_grant_or_learning").entries.isEmpty())
                val secondConfirmed = wire.mutate("second_RULE_confirm", ExecuteRequest.newBuilder().setConfirmEnhancementGrant(
                    ConfirmEnhancementGrantRequest.newBuilder().setProfileId(fixture).setReviewId(reviewed.reviewId)
                        .setReviewSha256(reviewed.reviewSha256).setExpectedCollectionRevision(reviewed.collectionRevision)
                        .setExpectedSlotRevision(reviewed.slotRevision)).build(), Operation.OPERATION_CONFIRM_ENHANCEMENT_GRANT).confirmEnhancementGrant
                check(secondConfirmed.mutation.state == MutationState.MUTATION_STATE_COMMITTED && secondConfirmed.result.desiredState == "active")
                val all = grants.readGrants(fixture)
                check(all.slotsCount == 2 && all.slotsList.single { it.record.recordId == slot.record.recordId } == slot)
                val actual = all.slotsList.single { it.record.recordId == secondConfirmed.result.recordId }
                check(actual.desiredState == "active" && actual.scopeSha256 == reviewed.scopeSha256 &&
                    actual.record.identitySha256 == secondConfirmed.result.recordSha256 && actual.record.origin == "explicit_review_confirm" &&
                    actual.record.scope == reviewed.scope && actual.record.recordId != slot.record.recordId)
                permissions(actual.record.permissions)
                secondChoices = fresh; secondReview = reviewed; secondSlot = actual
                report.put("second_confirmed_record_id", actual.record.recordId).put("second_confirmed_record_sha256", actual.record.identitySha256)
                checkpoint(file, report, "both_RULEs_independently_confirmed_before_learning")
            }
            check(cache("confirmed_before_business").entries.isEmpty())
            val grantedStatus = awaitGrantInstalled(host, network, source, if (twoTargetIsolationSlice) 2 else 1, businessDeadline,
                failureCheckpoint = grantInstallFailureCheckpoint(file, report, "rule_initial"))
            report.put("actual_granted_status_base64", encoded(grantedStatus.toByteArray()))
            val originalGrants = grants.readGrants(fixture)
            report.put("actual_grants_before_cold_base64", encoded(originalGrants.toByteArray()))
            var latestInstalled = grantedStatus
            currentScopedAuthority = {
                latestInstalled = sameScopedAuthority(latestInstalled, awaitGrantInstalled(host, network, source,
                    if (twoTargetIsolationSlice) 2 else 1, businessDeadline,
                    failureCheckpoint = grantInstallFailureCheckpoint(file, report, "rule_current")))
                val currentGrants = grants.readGrants(fixture)
                check(currentGrants.slotsList == originalGrants.slotsList && currentGrants.collectionRevision == originalGrants.collectionRevision)
            }
            if (trustedDomainSameMatchSlice) {
                sameMatchGrantSnapshot = grants.readGrants(fixture)
                check(checkNotNull(sameMatchGrantSnapshot).slotsList == listOf(slot))
                report.put("MATCH_review_base64", encoded(review.toByteArray())).put("MATCH_slot_base64", encoded(slot.toByteArray()))
            }
            checkpoint(file, report, "confirmed_real_scoped_collection_current_before_cold")
            var cancelledRequestID: String? = null
            var cancelledPassiveSuccess = false
            var cancelledIDs = emptySet<String>()
            var cancelledFailure: RuntimeEnhancementTargetTransferAdoption? = null
            var cancelledAttempts = emptyList<JSONObject>()
            var cancelledCommittedTerminal: RuntimeEnhancementTargetTransferAdoption? = null
            if (cancellationSlice) {
                val result = AtomicReference<AndroidScopedPublicResponseProbe.Report?>()
                val callerFailure = AtomicReference<Throwable?>()
                val beforePeer = ownedProxy.settledSnapshot()
                ownedProxy.holdNextApprovedConnect()
                val caller = Thread({
                    try { result.set(probe.request("cancelled_cold")) }
                    catch (error: Throwable) { callerFailure.set(error) }
                }, "owned-scoped-public-cancel-caller")
                report.put("cancellation_slice", true).put("exact_native_cancel_propagation_proved", false)
                checkpoint(file, report, "cancelled_cold_held_peer_armed_before_client")
                var captureToken: String? = null
                var captureUnknown = false
                var cancellationFailure: Throwable? = null
                try {
                    captureUnknown = true
                    val begin = Mihomo.beginRouteSelectionDiagnosticCaptureJSON(source.ownerEpoch, source.artifactSha256)
                    val beginValue = JSONObject(begin)
                    captureToken = beginValue.getString("capture_token")
                    check(begin.toByteArray().size <= 64 * 1024 && Regex("rsdc1:[0-9a-f]{32}").matches(captureToken!!))
                    report.put("cancellation_capture_begin", beginValue)
                    caller.start()
                    check(ownedProxy.awaitHeldConnect(3_000)) { "actual approved CONNECT required before interruption" }
                    val interruptedAt = System.currentTimeMillis()
                    report.put("caller_interrupt_unix_ms", interruptedAt)
                    caller.interrupt()
                    caller.join(2_000)
                    check(!caller.isAlive) { "interrupted original caller did not terminate" }
                    callerFailure.get()?.let { throw it }
                    val failed = checkNotNull(result.get())
                    cancelledRequestID = failed.requestID
                    report.getJSONArray("public_requests").put(scopedPublicResponseJSON(failed)
                        .put("proxy_before", beforePeer).put("role", "interrupted_original_request_not_replayed"))
                    val until = SystemClock.elapsedRealtime() + 3_000
                    var worker = probe.workerStatus()
                    var peerState = ownedProxy.snapshot()
                    do {
                        worker = probe.workerStatus(); peerState = ownedProxy.snapshot()
                        if (!worker.busy && worker.terminated == true && !peerState.getBoolean("socket_active") &&
                            peerState.getInt("accepted_connections") == peerState.getInt("completed_connections")) break
                        SystemClock.sleep(20)
                    } while (SystemClock.elapsedRealtime() < until)
                    report.put("cancellation_terminal_worker", JSONObject().put("request_id", worker.requestID)
                        .put("terminated", worker.terminated ?: JSONObject.NULL).put("busy", worker.busy))
                        .put("cancellation_terminal_peer", peerState)
                    checkpoint(file, report, "cancelled_original_client_peer_and_worker_observations_retained")
                    negative(failed)
                    check(failed.failureCode == "caller_interrupted" && failed.plainSocketClosed == true &&
                        !caller.isAlive && worker.requestID == failed.requestID && worker.terminated == true && !worker.busy)
                    check(!peerState.getBoolean("socket_active") && peerState.getInt("accepted_connections") == peerState.getInt("completed_connections"))
                    val nativeDeadline = SystemClock.elapsedRealtime() + 8_000 // Six-second dial budget plus finite observation allowance.
                    var nativeSettled = false
                    do {
                        unchanged()
                        val raw = Mihomo.readRouteSelectionDiagnosticCaptureJSON(checkNotNull(captureToken))
                        check(raw.toByteArray().size <= 64 * 1024)
                        val observed = JSONObject(raw)
                        report.put("cancellation_capture_before_end", observed)
                        check(observed.getString("capture_token") == captureToken && observed.getString("owner_epoch") == source.ownerEpoch &&
                            observed.getString("artifact_sha256") == source.artifactSha256 && observed.getLong("dropped_count") == 0L)
                        val nativeRows = observed.getJSONArray("rows")
                        val beginSource = beginValue.getJSONObject("begin_source")
                        val correlated = (0 until nativeRows.length()).map(nativeRows::getJSONObject).filter { event ->
                            val actualSource = event.getJSONObject("source")
                            event.getInt("source_port") == failed.applicationLocalPort && event.getInt("destination_port") == requestPort &&
                                event.getString("network") == "tcp" && event.getString("rule_fingerprint") == domainRule.ruleFingerprint &&
                                event.getInt("rule_index") == domainRule.ruleIndex && event.getBoolean("source_matches_begin") &&
                                event.getBoolean("owner_same_at_observation") && actualSource.getLong("native_epoch") > 0 &&
                                actualSource.getLong("native_epoch") == beginSource.getLong("native_epoch") &&
                                listOf("rule_revision", "proxy_revision").all { actualSource.getString(it).matches(Regex("sha256:[0-9a-f]{64}")) &&
                                    actualSource.getString(it) == beginSource.getString(it) } &&
                                event.getLong("started_unix_ns") / 1_000_000 >= failed.startedUnixMS - 250 &&
                                event.getLong("finished_unix_ns") >= event.getLong("started_unix_ns")
                        }
                        val whole = correlated.filter { it.getString("event_kind") == "scoped_whole_dial_return" }
                        check(whole.size <= 1) { "ambiguous original native whole dial" }
                        nativeSettled = whole.size == 1 && !whole.single().getBoolean("returned_connection")
                        if (whole.size == 1 && whole.single().getBoolean("returned_connection")) {
                            val winner = whole.single().getString("candidate_sha256")
                            val closed = correlated.filter { it.getString("event_kind") == "scoped_observation_return" &&
                                it.getString("candidate_sha256") == winner && it.getBoolean("connection_closed_known") &&
                                it.getBoolean("connection_closed") }
                            if (closed.isNotEmpty()) {
                                // ACK releases its Native slot directly, before the drain's optional
                                // mobile_terminal_settled diagnostic. Require the actual durable
                                // terminal adoption instead; an empty page cannot satisfy this fence.
                                val terminalEntries = cache("cancelled_committed_terminal_fence", domain).entries
                                val closeMS = closed.minOf { it.getLong("started_unix_ns") / 1_000_000 }
                                val committed = terminalEntries.filter { sourceMatches(it, slot, review, freshChoices,
                                    domainRule, source, config, dns, grantedStatus) }.flatMap { it.transfer.adoptionsList }
                                    .filter { adoption ->
                                        val identity = adoption.candidateIdentity
                                        val digest = if (identity.matches(Regex("sha256:[0-9a-f]{64}"))) identity else
                                            "sha256:" + sha256(("route-selection-diagnostic-candidate-v1\u0000" + identity).toByteArray())
                                        adoption.stage == "transport_closed" && digest == winner && adoption.attemptId.isNotBlank() &&
                                            adoption.observedAtUnixMs in closeMS - 250..System.currentTimeMillis() &&
                                            adoption.adapterChainList == listOf("DIRECT")
                                    }
                                check(committed.size <= 1) { "ambiguous cancelled terminal adoption" }
                                nativeSettled = committed.size == 1
                                if (nativeSettled) {
                                    cancelledCommittedTerminal = committed.single()
                                    report.put("cancellation_committed_terminal_base64", encoded(committed.single().toByteArray()))
                                        .put("cancellation_terminal_correlation", "single_serial_native_port_source_candidate_and_committed_terminal_not_shared_attempt_ID")
                                }
                            }
                        }
                        if (nativeSettled) {
                            cancelledAttempts = correlated.filter { it.getString("event_kind") == "scoped_attempt_return" }
                            break
                        }
                        SystemClock.sleep(100)
                    } while (SystemClock.elapsedRealtime() < nativeDeadline)
                    report.put("cancellation_native_terminal_settlement_known", nativeSettled)
                    checkpoint(file, report, "cancelled_original_native_terminal_barrier_observed")
                    check(nativeSettled) { "original native terminal custody unknown; empty cache cannot prove cancellation isolation" }
                    val entries = cache("cancelled_after_actual_terminal_settlement").entries
                    report.put("cancellation_cache_entries", entries.size)
                    checkpoint(file, report, "cancelled_original_frozen_cache_projection_retained")
                    check(entries.all { entry -> entry.pathsList.all { it.level in setOf("dial", "bidirectional") } &&
                        (!entry.hasTransfer() || entry.transfer.comparisonIdentitySha256.isEmpty() &&
                            entry.transfer.trial.identitySha256.isEmpty() && entry.transfer.pathsCount == 0 &&
                            entry.transfer.adoptionsList.all { it.selection.comparisonIdentitySha256.isEmpty() &&
                                it.selection.trialIdentitySha256.isEmpty() }) }) {
                        "cancelled client bytes acquired unsupported verification or download credit"
                    }
                    cancelledPassiveSuccess = entries.any { entry -> entry.pathsList.any {
                        it.level == "bidirectional" && it.summary.successCount > 0 } }
                    if (cancelledPassiveSuccess) {
                        val terminal = checkNotNull(cancelledCommittedTerminal)
                        check(terminal.adapterChainList == listOf("DIRECT") && terminal.uploadBytes > 0L && terminal.downloadBytes > 0L)
                        check(entries.all { entry -> entry.pathsList.filter {
                            it.level == "bidirectional" && it.summary.successCount > 0 }.all { path ->
                                sourceMatches(entry, slot, review, freshChoices, domainRule, source, config, dns, grantedStatus) &&
                                    path.candidateIdentity == terminal.candidateIdentity && entry.transfer.adoptionsList.any { it == terminal }
                            } }) { "passive success belongs to another source or candidate, not the cancelled terminal" }
                    }
                    // Freeze the expectation before recovery. The 250 ms clock tolerance can
                    // overlap the previous socket even though its terminal has already settled.
                    cancelledIDs = entries.flatMap { it.transfer.adoptionsList }.map { it.attemptId }.toSet()
                    if (cancelledPassiveSuccess && entries.any { e -> e.pathsList.any { it.summary.failureCount > 0 } }) {
                        cancelledFailure = confirmedOriginalTimeout(entries.single(), checkNotNull(cancelledCommittedTerminal), cancelledAttempts)
                    }
                    report.put("cancellation_original_failure_confirmed", cancelledFailure != null)
                    report.put("cancelled_passive_bidirectional_fact_retained", cancelledPassiveSuccess)
                        .put("cancelled_TLS_HTTP_business_success_proved", false)
                        .put("cancelled_download_trial_or_comparison_credit", false)
                    val receipts = peerState.getJSONArray("connections")
                    val held = (beforePeer.getInt("accepted_connections") until receipts.length())
                        .map(receipts::getJSONObject).filter { it.optBoolean("held_response") }
                    check(held.size == 1 && held.single().getBoolean("approved_authority") &&
                        held.single().getString("authority") == "$HOST:$requestPort" && held.single().getBoolean("peer_eof_observed") &&
                        !held.single().getBoolean("response_written") && held.single().getBoolean("socket_closed") &&
                        held.single().getInt("upstream_connections") == 0 && held.single().getInt("business_forwarded_bytes") == 0)
                    report.put("interrupt_to_peer_eof_ms", held.single().getLong("peer_eof_unix_ms") - interruptedAt)
                    ownedProxy.resumeImmediateRejections()
                    unchanged()
                    checkpoint(file, report, "owned_peer_rejection_restored_before_distinct_new_request")
                } catch (error: Throwable) {
                    cancellationFailure = error
                    throw error
                } finally {
                    val callerClosed = runCatching {
                        if (caller.isAlive) { caller.interrupt(); caller.join(1_000) }
                        check(!caller.isAlive) { "original cancellation caller cleanup unknown" }
                    }
                    val ended = runCatching {
                        captureToken?.let { token ->
                            val raw = Mihomo.endRouteSelectionDiagnosticCaptureJSON(token)
                            check(raw.toByteArray().size <= 64 * 1024)
                            val value = JSONObject(raw)
                            report.put("cancellation_capture_ended", value)
                            check(value.getString("capture_token") == token && value.getBoolean("closed") &&
                                value.getBoolean("observer_released") && value.getBoolean("timer_released") && value.getLong("dropped_count") == 0L)
                            captureUnknown = false
                        }
                        check(!captureUnknown) { "original cancellation capture cleanup unknown" }
                    }
                    val cleanupError = ended.exceptionOrNull() ?: callerClosed.exceptionOrNull()
                    cleanupError?.let { if (cancellationFailure != null) cancellationFailure.addSuppressed(it) else throw it }
                }
            }
            fun sameLearningFactsAfterFreshRead(label: String, before: RuntimeEnhancementTargetCacheEntry,
                after: RuntimeEnhancementTargetCacheEntry) {
                sameScopedLearningReadFacts(report, label, before, after)
            }
            val cold = request("cold", capture = true)
            if (cancellationSlice) check(cold.requestID != cancelledRequestID)
            val priorFailure = cancelledFailure
            full(cold); proxyWindow(cold, 502, exact = if (priorFailure == null) 1 else 0)
            val coldEntry = awaitCache(file, report, "cold", ::cache, domain, cold) { entry ->
                if (!sourceMatches(entry, slot, review, freshChoices, domainRule, source, config, dns, grantedStatus)) return@awaitCache false
                val fresh = entry.transfer.adoptionsList.filter { inWindow(it, cold) && it.attemptId !in cancelledIDs }
                val failed = fresh.filter { it.stage == "adapter_error" }
                val returned = fresh.filter { it.stage == "transport_closed" && it.adapterChainList.contains("DIRECT") }
                if (priorFailure != null) {
                    val next = fresh.singleOrNull() ?: return@awaitCache false
                    return@awaitCache next.stage == "transport_closed" && next.adapterChainList == listOf("DIRECT") &&
                        next.candidateIdentity == cancelledCommittedTerminal?.candidateIdentity && next.attemptId.isNotBlank() &&
                        next.uploadBytes > 0 && next.downloadBytes > 0 && next.selection.actualAttemptLane == "rank_selected" &&
                        next.selection.selectedCandidateIdentity == next.candidateIdentity && next.selection.rankBasis.isNotBlank() &&
                        next.selection.rankBasis != "original_rule_preferred" && next.selection.trialIdentitySha256.isEmpty() &&
                        next.selection.comparisonIdentitySha256.isEmpty() && priorFailure in entry.transfer.adoptionsList &&
                        entry.pathsList.any { it.candidateIdentity == priorFailure.candidateIdentity && it.level == "dial" &&
                            it.summary.failureCount == 1 && it.summary.lastObservedUnixMs == priorFailure.observedAtUnixMs } &&
                        entry.pathsList.any { it.candidateIdentity == next.candidateIdentity && it.level == "bidirectional" &&
                            it.summary.successCount > 0 && it.summary.lastObservedUnixMs == next.observedAtUnixMs }
                }
                failed.size == 1 && failed.single().selection.rankBasis == "original_rule_preferred" &&
                    failed.single().selection.actualAttemptLane == "rank_selected" && failed.single().uploadBytes == 0L && failed.single().downloadBytes == 0L &&
                    returned.size == 1 && returned.single().selection.actualAttemptLane == "ordered_prebusiness_fallback" &&
                    returned.single().candidateIdentity != failed.single().candidateIdentity &&
                    returned.single().selection.selectedCandidateIdentity == failed.single().candidateIdentity &&
                    entry.pathsList.any { it.candidateIdentity == failed.single().candidateIdentity && it.level == "dial" && it.summary.failureCount == 1 } &&
                    entry.pathsList.any { it.candidateIdentity == returned.single().candidateIdentity && it.summary.successCount > 0 } && coldNativeAck(entry, cold)
            }
            val coldIDs = coldEntry.transfer.adoptionsList.map { it.attemptId }.toSet()
            if (cacheClearSlice || trustedDomainSameMatchSlice) {
                val coldWinner = freezeScopedLearningWinner(report, "P08_before_existing_warm", coldEntry)
                awaitScopedLeaseRenewal(file, report, "P08_before_existing_warm", grantedStatus, businessDeadline,
                    guard = { unchanged(); scopedLearningWinnerWindow(coldWinner) },
                    readCurrent = { latestInstalled })
                val retainedCold = cache("renewal_kept_cold_learning", domain).entries.single()
                sameLearningFactsAfterFreshRead("renewal_kept_cold_learning", coldEntry, retainedCold)
                scopedLearningWinnerCurrent(coldWinner, retainedCold)
                check(sourceMatches(retainedCold, slot, review, freshChoices, domainRule, source, config, dns, grantedStatus))
                report.put("actual_grants_after_lease_renewal_base64", encoded(grants.readGrants(fixture).toByteArray()))
            }
            val warm = request("warm", capture = true)
            if (cancellationSlice) check(warm.requestID != cold.requestID && warm.requestID != cancelledRequestID)
            full(warm); proxyWindow(warm, 502, exact = 0)
            val warmEntry = awaitCache(file, report, "warm", ::cache, domain, warm) { entry ->
                if (!sourceMatches(entry, slot, review, freshChoices, domainRule, source, config, dns, grantedStatus)) return@awaitCache false
                if (trustedDomainSameMatchSlice) {
                    val actual = entry.transfer.adoptionsList.filter { inWindow(it, warm) && it.attemptId !in coldIDs }
                    if (actual.any { it.stage == "adapter_error" } || actual.count { it.stage == "transport_closed" } != 1) return@awaitCache false
                }
                entry.transfer.adoptionsList.any { inWindow(it, warm) && it.attemptId !in coldIDs && it.stage == "transport_closed" &&
                    it.adapterChainList.contains("DIRECT") && it.selection.actualAttemptLane == "rank_selected" &&
                    it.selection.selectedCandidateIdentity == it.candidateIdentity && it.selection.rankBasis != "original_rule_preferred" &&
                    it.selection.trialIdentitySha256.isEmpty() && it.selection.comparisonIdentitySha256.isEmpty() } &&
                    (!twoTargetIsolationSlice || coldNativeAck(entry, warm))
            }
            if (processDeathSlice) {
                unchanged()
                check(Regex("sha256:[0-9a-f]{64}").matches(network.stableUnderlaySHA256)) {
                    "positive restart seed requires a current complete stable underlay proof before SIGKILL"
                }
                val preservedGrants = grants.readGrants(fixture)
                check(preservedGrants.slotsCount == 1 && preservedGrants.slotsList.single() == slot)
                val beforeStopWinner = freezeScopedLearningWinner(report, "normal_stop_start_before_stop", warmEntry)
                check(warmSelectionToken == null && !warmSelectionCleanupUnknown)
                val beforeStopIdentity = checkNotNull(NativeRuntimeProcessIdentityReader.read(Process.myPid()))
                report.put("restart_grant_slot_base64", encoded(slot.toByteArray()))
                    .put("restart_warm_entry_base64", encoded(warmEntry.toByteArray()))
                    .put("restart_old_rule_base64", encoded(domainRule.toByteArray())).put("restart_peer_port", ownedProxy.port)
                    .put("restart_grants_base64", encoded(preservedGrants.toByteArray()))
                    .put("restart_winner_path_base64", encoded(beforeStopWinner.path.toByteArray()))
                    .put("restart_stable_underlay_sha256", network.stableUnderlaySHA256)
                    .put("normal_stop_start_started_elapsed_ms", SystemClock.elapsedRealtime())
                checkpoint(file, report, "normal_stop_start_original_consent_and_learning_frozen")
                // Ordinary Stop/Start is part of the SAME original 480/360/120 window. Old
                // closures describe the stopped source and must not authenticate its successor.
                currentScopedAuthority = null
                wire.stop(host.tunnelStatus())
                stopped(host, requireResources = true, absoluteDeadline = businessDeadline)
                val stoppedGrants = grants.readGrants(fixture)
                check(stoppedGrants.slotsList == preservedGrants.slotsList && stoppedGrants.collectionRevision == preservedGrants.collectionRevision)
                origin?.requireCurrent()
                wire.start(fixture, preferences.smartRouting)
                val normalRestart = AndroidScopedLearningProcessRestartInstrumentedTest().verifyAutomaticPassiveRecovery(
                    file, report, wire, host, runtime, grants, ownedProxy, probe, businessDeadline,
                    phase = "normal_stop_start", requireRawReopen = false, guard = { origin?.requireCurrent() })
                val normalNetwork = RuntimeNetworkContextSnapshot.parseFrom(Base64.decode(report.getString("normal_stop_start_current_network_base64"), Base64.NO_WRAP))
                val normalSource = RouteAuthoritySource.parseFrom(Base64.decode(report.getString("normal_stop_start_new_source_base64"), Base64.NO_WRAP))
                val normalRule = ReadEnhancementGrantChoicesResponse.parseFrom(Base64.decode(report.getString("normal_stop_start_current_choices_base64"), Base64.NO_WRAP))
                    .rulesList.single { it.ruleFingerprint == domainRule.ruleFingerprint && it.bindingOrdinal == domainRule.bindingOrdinal }
                val winner = freezeScopedLearningWinner(report, "restart_before_SIGKILL", normalRestart)
                check(normalNetwork.stableUnderlaySha256 == network.stableUnderlaySHA256)
                val afterNormalGrants = grants.readGrants(fixture)
                check(afterNormalGrants.slotsList == preservedGrants.slotsList && afterNormalGrants.collectionRevision == preservedGrants.collectionRevision)
                report.put("restart_pre_stop_start_warm_entry_base64", encoded(warmEntry.toByteArray()))
                    .put("normal_stop_start_completed_elapsed_ms", SystemClock.elapsedRealtime())
                    .put("normal_stop_start_original_winner_deadline_unix_ms", beforeStopWinner.path.summary.validUntilUnixMs)
                    .put("normal_stop_start_new_actual_fact_deadline_unix_ms", winner.path.summary.validUntilUnixMs)
                    .put("normal_stop_start_complete", true)
                    .put("source_base64", encoded(normalSource.toByteArray())).put("network_base64", encoded(normalNetwork.toByteArray()))
                    .put("dns_source_base64", report.getString("normal_stop_start_new_dns_source_base64"))
                    .put("artifact_base64", report.getString("normal_stop_start_new_artifact_base64"))
                    .put("session_base64", report.getString("normal_stop_start_new_session_base64"))
                val worker = probe.workerStatus()
                check(!worker.busy && worker.terminated == true)
                val identity = checkNotNull(NativeRuntimeProcessIdentityReader.read(Process.myPid()))
                check(identity.pid == Process.myPid() && identity.uid == Process.myUid() && identity.processName == context.packageName &&
                    identity.state !in setOf('T', 't', 'Z', 'X', 'x') && identity.pid == beforeStopIdentity.pid &&
                    identity.startTicks == beforeStopIdentity.startTicks)
                check(SystemClock.elapsedRealtime() < businessDeadline) { "original business budget exhausted; no late SIGKILL or renewed continuation" }
                report.put("restart_old_pid", identity.pid).put("restart_old_start_ticks", identity.startTicks).put("restart_old_uid", identity.uid)
                    .put("restart_old_process_name", identity.processName).put("restart_grant_slot_base64", encoded(slot.toByteArray()))
                    .put("restart_warm_entry_base64", encoded(normalRestart.toByteArray())).put("restart_cold_entry_base64", encoded(coldEntry.toByteArray()))
                    .put("restart_old_rule_base64", encoded(normalRule.toByteArray())).put("restart_peer_port", ownedProxy.port)
                    .put("restart_grants_base64", encoded(preservedGrants.toByteArray()))
                    .put("restart_winner_path_base64", encoded(winner.path.toByteArray()))
                    .put("restart_stable_underlay_sha256", normalNetwork.stableUnderlaySha256)
                    .put("restart_passive_health_recovery_required", true)
                    .put("restart_kill_api", "android.os.Process.sendSignal").put("restart_kill_signal", 9)
                    .put("restart_kill_requested_unix_ms", System.currentTimeMillis()).put("restart_kill_requested_elapsed_ms", SystemClock.elapsedRealtime())
                    .put("restart_package_force_stopped", false).put("restart_seed_is_JUnit_PASS", false)
                // The runner must not finish (it would force-stop the target). A real same-process
                // SIGKILL follows this durable checkpoint; no finally/Stop/clear can run after it.
                checkpoint(file, report, "owned_cold_ACK_warm_complete_exact_SIGKILL_requested")
                Process.sendSignal(identity.pid, 9)
                error("exact same-process SIGKILL returned; no process-death proof")
            }
            val sameMatchWinner = if (trustedDomainSameMatchSlice)
                freezeScopedLearningWinner(report, "same_MATCH_A_before_B", warmEntry) else null
            if (trustedDomainSameMatchSlice) {
                sameMatchOriginalADeadline = checkNotNull(sameMatchWinner).path.summary.validUntilUnixMs
                report.put("same_MATCH_A_original_deadline_unix_ms", sameMatchOriginalADeadline)
                checkpoint(file, report, "same_MATCH_original_A_deadline_frozen_no_extension_before_B")
            }
            val secondTarget = target("domain", secondHost, "any", requestPort)
            fun secondSourceMatches(entry: RuntimeEnhancementTargetCacheEntry) = if (trustedDomainSameMatchSlice)
                sourceMatches(entry, slot, review, freshChoices, domainRule, source, config, dns, grantedStatus)
            else sourceMatches(entry, checkNotNull(secondSlot), checkNotNull(secondReview), checkNotNull(secondChoices),
                checkNotNull(secondDomainRule), source, config, dns, grantedStatus)
            var secondLearned: RuntimeEnhancementTargetCacheEntry? = null
            if (twoDomainClients) {
                check(cache("second_before_business", secondTarget).entries.isEmpty()) { "A learning leaked into B before B's first request" }
                val client = checkNotNull(secondProbe); val rule = checkNotNull(secondDomainRule)
                val secondCold = request("second_cold", capture = true, selectedProbe = client, selectedRule = rule)
                full(secondCold); proxyWindow(secondCold, 502, exact = 1)
                val actual = awaitCache(file, report, "second_cold", ::cache, secondTarget, secondCold) { entry ->
                    if (!secondSourceMatches(entry)) return@awaitCache false
                    val failed = entry.transfer.adoptionsList.filter { inWindow(it, secondCold) && it.stage == "adapter_error" }
                    val returned = entry.transfer.adoptionsList.filter { inWindow(it, secondCold) && it.stage == "transport_closed" && "DIRECT" in it.adapterChainList }
                    failed.size == 1 && failed.single().selection.rankBasis == "original_rule_preferred" &&
                        failed.single().selection.actualAttemptLane == "rank_selected" && failed.single().uploadBytes == 0L && failed.single().downloadBytes == 0L &&
                        returned.size == 1 && returned.single().selection.actualAttemptLane == "ordered_prebusiness_fallback" &&
                        returned.single().candidateIdentity != failed.single().candidateIdentity &&
                        returned.single().selection.selectedCandidateIdentity == failed.single().candidateIdentity &&
                        entry.pathsList.any { it.candidateIdentity == failed.single().candidateIdentity && it.level == "dial" && it.summary.failureCount == 1 } &&
                        entry.pathsList.any { it.candidateIdentity == returned.single().candidateIdentity && it.summary.successCount > 0 } &&
                        coldNativeAck(entry, secondCold, rule)
                }
                val ids = actual.transfer.adoptionsList.map { it.attemptId }.toSet()
                val secondWarm = request("second_warm", capture = true, selectedProbe = client, selectedRule = rule)
                full(secondWarm); proxyWindow(secondWarm, 502, exact = 0)
                secondLearned = awaitCache(file, report, "second_warm", ::cache, secondTarget, secondWarm) { entry ->
                    if (!secondSourceMatches(entry)) return@awaitCache false
                    if (trustedDomainSameMatchSlice) {
                        val actual = entry.transfer.adoptionsList.filter { inWindow(it, secondWarm) && it.attemptId !in ids }
                        if (actual.any { it.stage == "adapter_error" } || actual.count { it.stage == "transport_closed" } != 1) return@awaitCache false
                    }
                    entry.transfer.adoptionsList.any { inWindow(it, secondWarm) && it.attemptId !in ids &&
                        it.stage == "transport_closed" && "DIRECT" in it.adapterChainList && it.selection.actualAttemptLane == "rank_selected" &&
                        it.selection.selectedCandidateIdentity == it.candidateIdentity && it.selection.rankBasis != "original_rule_preferred" &&
                        it.selection.trialIdentitySha256.isEmpty() && it.selection.comparisonIdentitySha256.isEmpty() } &&
                        (!twoTargetIsolationSlice || coldNativeAck(entry, secondWarm, rule))
                }
                sameLearningFactsAfterFreshRead("A_after_B_learning", warmEntry, cache("A_after_B_learning", domain).entries.single())
                report.put("second_independent_cold_warm_proved", true)
                checkpoint(file, report, "both_distinct_targets_actually_learned_and_warm_before_A_clear")
            }
            if (trustedDomainSameMatchSlice) {
                unchanged()
                val beforeB = checkNotNull(secondLearned)
                check(domain != secondTarget && domain.port == secondTarget.port && domain.protocol == secondTarget.protocol && domain.family == secondTarget.family)
                check(warmEntry.recordId == beforeB.recordId && warmEntry.source == beforeB.source && beforeB.target == secondTarget)
                val retainedA = cache("same_MATCH_A_original_facts_after_B", domain).entries.single()
                sameLearningFactsAfterFreshRead("same_MATCH_A_original_facts_after_B", warmEntry, retainedA)
                scopedLearningWinnerCurrent(checkNotNull(sameMatchWinner), retainedA)
                check(System.currentTimeMillis() < sameMatchOriginalADeadline)
                val previousAIDs = retainedA.transfer.adoptionsList.map { it.attemptId }.toSet()
                val finalARequest = request("same_MATCH_A_warm_after_B", capture = true)
                full(finalARequest); proxyWindow(finalARequest, 502, exact = 0)
                val finalA = awaitCache(file, report, "same_MATCH_A_warm_after_B", ::cache, domain, finalARequest) { entry ->
                    sourceMatches(entry, slot, review, freshChoices, domainRule, source, config, dns, grantedStatus) &&
                        entry.transfer.adoptionsList.count { inWindow(it, finalARequest) && it.attemptId !in previousAIDs && it.stage == "transport_closed" } == 1 &&
                        entry.transfer.adoptionsList.none { inWindow(it, finalARequest) && it.attemptId !in previousAIDs && it.stage == "adapter_error" } &&
                        entry.transfer.adoptionsList.any { inWindow(it, finalARequest) && it.attemptId !in previousAIDs && it.stage == "transport_closed" &&
                            it.adapterChainList == listOf("DIRECT") && it.selection.actualAttemptLane == "rank_selected" &&
                            it.selection.selectedCandidateIdentity == it.candidateIdentity && it.selection.rankBasis != "original_rule_preferred" &&
                            it.selection.trialIdentitySha256.isEmpty() && it.selection.comparisonIdentitySha256.isEmpty() }
                }
                val finalAPath = finalA.pathsList.single { scopedLearningPathKey(it) == scopedLearningPathKey(checkNotNull(sameMatchWinner).path) }
                check(finalAPath.summary.state == "available" && finalAPath.summary.successCount > 0 &&
                    finalAPath.summary.validUntilUnixMs == sameMatchOriginalADeadline)
                sameLearningFactsAfterFreshRead("same_MATCH_B_facts_after_final_A", beforeB, cache("same_MATCH_B_facts_after_final_A", secondTarget).entries.single())
                val both = cache("same_MATCH_final_two_targets_one_record").entries
                check(both.size == 2 && both.map { it.target }.toSet() == setOf(domain, secondTarget) && both.all { it.recordId == slot.record.recordId })
                checkNotNull(currentScopedAuthority).invoke()
                unchanged()
                val requests = report.getJSONArray("public_requests").let { items -> (0 until items.length()).map(items::getJSONObject) }
                check(requests.size == 8 && requests.map { it.getString("request_id") }.toSet().size == requests.size)
                check(requests.map { it.getString("label") } == listOf("baseline_host", "baseline_second_domain", "ungranted_original",
                    "cold", "warm", "second_cold", "second_warm", "same_MATCH_A_warm_after_B"))
                report.put("same_MATCH_A_original_deadline_unix_ms", sameMatchOriginalADeadline)
                    .put("trusted_different_domain_same_MATCH_accepted", true).put("experiment_passed", true)
                    .put("alternating_actual_sequence", "A_cold_A_warm_B_cold_B_warm_A_still_warm")
                    .put("single_MATCH_single_record_same_source_proved", true).put("value_20_samples_proof", false)
                    .put("useful_download_speed_proof", false).put("P07_accepted", false).put("P08_accepted", false)
                checkpoint(file, report, "trusted_domains_one_MATCH_independent_learning_complete_before_exact_cleanup")
                // MATCH also covers literal IP. The old two-DOMAIN ungranted-IP assertion is inapplicable;
                // exact original finally still revokes only this grant and deletes only this fixture.
                return
            }
            fun secondUnchanged(label: String) {
                if (!twoTargetIsolationSlice) return
                val beforeB = checkNotNull(secondLearned)
                val actualB = cache(label, secondTarget).entries.single()
                sameLearningFactsAfterFreshRead(label, beforeB, actualB)
                check(secondSourceMatches(actualB)) { "A cache operation invalidated B source" }
                report.put("${label}_B_unchanged", true)
            }
            val finalLearnedEntry = if (cacheClearSlice) {
                report.put("cache_clear_scope", "exact_owned_fixture_DOMAIN_only").put("P08_complete", false)
                val prior = cache("owned_before_clear", domain)
                check(prior.entries.size == 1 && prior.entries.single().target == domain)
                val oldAttempts = prior.entries.single().transfer.adoptionsList.map { it.attemptId }.toSet()
                val cleared = wire.mutate("owned_target_clear", ExecuteRequest.newBuilder().setClearRuntimeEnhancementTargetCache(
                    ClearRuntimeEnhancementTargetCacheRequest.newBuilder().setProfileId(fixture)
                        .setExpectedCacheRevision(prior.first.cacheRevision).setTarget(domain)).build(),
                    Operation.OPERATION_CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE).clearRuntimeEnhancementTargetCache
                check(cleared.result.profileId == fixture && cleared.result.affectedTargets == 1)
                val empty = cache("owned_after_clear", domain)
                check(empty.entries.isEmpty())
                secondUnchanged("after_A_clear")
                check(empty.first.savedSnapshotId.isNotEmpty()) { "owned undo snapshot unavailable" }
                if (empty.first.savedSnapshotId.isNotEmpty()) {
                    check(empty.first.savedSnapshotId == cleared.result.snapshotId && empty.first.savedTargetsList == listOf(domain))
                    val restored = wire.mutate("owned_snapshot_restore", ExecuteRequest.newBuilder().setRestoreRuntimeEnhancementTargetCache(
                        RestoreRuntimeEnhancementTargetCacheRequest.newBuilder().setProfileId(fixture)
                            .setExpectedCacheRevision(empty.first.cacheRevision).setSnapshotId(empty.first.savedSnapshotId)).build(),
                        Operation.OPERATION_RESTORE_RUNTIME_ENHANCEMENT_TARGET_CACHE).restoreRuntimeEnhancementTargetCache
                    check(restored.result.profileId == fixture && restored.result.affectedTargets == 1)
                    val historical = cache("owned_restored_history_inert", domain).entries.single()
                    check(historical.target == domain && historical.transfer.historicalOnly &&
                        historical.transfer.adoptionsList == prior.entries.single().transfer.adoptionsList &&
                        historical.pathsList == prior.entries.single().pathsList &&
                        historical.transfer.hasCurrent() && historical.transfer.current.hasReceiptCustodyCurrent() &&
                        !historical.transfer.current.receiptCustodyCurrent && historical.transfer.comparisonIdentitySha256.isEmpty() &&
                        historical.transfer.trial.identitySha256.isEmpty()) { "same-source undo changed facts or created transfer credit" }
                    // Same-process undo may retain previously authenticated passive health;
                    // it is not a raw SQLite reload. Clear again before testing cold relearning.
                    report.put("owned_snapshot_restored_no_new_transfer_credit", true)
                        .put("raw_reload_inert_proved", false)
                    secondUnchanged("after_A_history_undo")
                    val restoredPage = cache("owned_before_second_clear", domain)
                    val clearAgain = wire.mutate("owned_target_clear_after_undo", ExecuteRequest.newBuilder().setClearRuntimeEnhancementTargetCache(
                        ClearRuntimeEnhancementTargetCacheRequest.newBuilder().setProfileId(fixture)
                            .setExpectedCacheRevision(restoredPage.first.cacheRevision).setTarget(domain)).build(),
                        Operation.OPERATION_CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE).clearRuntimeEnhancementTargetCache
                    check(clearAgain.result.profileId == fixture && clearAgain.result.affectedTargets == 1 &&
                        cache("owned_after_second_clear", domain).entries.isEmpty())
                    secondUnchanged("after_A_second_clear")
                }
                if (twoTargetIsolationSlice) {
                    val beforeB = checkNotNull(secondLearned)
                    val ids = beforeB.transfer.adoptionsList.map { it.attemptId }.toSet()
                    val client = checkNotNull(secondProbe); val rule = checkNotNull(secondDomainRule)
                    val secondAfter = request("second_warm_after_A_clear", capture = true, selectedProbe = client, selectedRule = rule)
                    full(secondAfter); proxyWindow(secondAfter, 502, exact = 0)
                    val afterB = awaitCache(file, report, "second_warm_after_A_clear", ::cache, secondTarget, secondAfter) { entry ->
                        secondSourceMatches(entry) && entry.transfer.adoptionsList.any { inWindow(it, secondAfter) && it.attemptId !in ids &&
                            it.stage == "transport_closed" && "DIRECT" in it.adapterChainList && it.selection.actualAttemptLane == "rank_selected" &&
                            it.selection.selectedCandidateIdentity == it.candidateIdentity && it.selection.rankBasis != "original_rule_preferred" &&
                            it.selection.trialIdentitySha256.isEmpty() && it.selection.comparisonIdentitySha256.isEmpty() } &&
                            coldNativeAck(entry, secondAfter, rule)
                    }
                    check(afterB.source == beforeB.source && beforeB.transfer.adoptionsList.all { it in afterB.transfer.adoptionsList })
                    check(cache("A_still_empty_after_new_B_warm", domain).entries.isEmpty()) { "B warm recreated cleared A learning" }
                    secondLearned = afterB
                    report.put("second_warm_after_A_clear_proved", true)
                    checkpoint(file, report, "new_B_actual_DIRECT_rank_selected_zero_original_CONNECT_A_still_empty")
                }
                val newCold = request("cache_clear_new_cold", capture = true)
                check(newCold.requestID !in setOf(cold.requestID, warm.requestID))
                full(newCold); proxyWindow(newCold, 502, exact = 1)
                val learned = awaitCache(file, report, "cache_clear_new_cold", ::cache, domain, newCold) { entry ->
                    if (!sourceMatches(entry, slot, review, freshChoices, domainRule, source, config, dns, grantedStatus)) return@awaitCache false
                    val failed = entry.transfer.adoptionsList.filter { inWindow(it, newCold) && it.attemptId !in oldAttempts && it.stage == "adapter_error" }
                    val returned = entry.transfer.adoptionsList.filter { inWindow(it, newCold) && it.attemptId !in oldAttempts &&
                        it.stage == "transport_closed" && it.adapterChainList.contains("DIRECT") }
                    failed.size == 1 && failed.single().selection.rankBasis == "original_rule_preferred" &&
                        returned.size == 1 && returned.single().selection.actualAttemptLane == "ordered_prebusiness_fallback" && coldNativeAck(entry, newCold)
                }
                val newColdIDs = learned.transfer.adoptionsList.map { it.attemptId }.toSet()
                val newWarm = request("cache_clear_new_warm", capture = true)
                check(newWarm.requestID !in setOf(cold.requestID, warm.requestID, newCold.requestID))
                full(newWarm); proxyWindow(newWarm, 502, exact = 0)
                awaitCache(file, report, "cache_clear_new_warm", ::cache, domain, newWarm) { entry ->
                    sourceMatches(entry, slot, review, freshChoices, domainRule, source, config, dns, grantedStatus) &&
                        entry.transfer.adoptionsList.any { inWindow(it, newWarm) && it.attemptId !in newColdIDs &&
                            it.stage == "transport_closed" && it.adapterChainList.contains("DIRECT") &&
                            it.selection.actualAttemptLane == "rank_selected" && it.selection.selectedCandidateIdentity == it.candidateIdentity &&
                            it.selection.rankBasis != "original_rule_preferred" && it.selection.trialIdentitySha256.isEmpty() &&
                            it.selection.comparisonIdentitySha256.isEmpty() } &&
                        (!twoTargetIsolationSlice || coldNativeAck(entry, newWarm))
                }
            } else warmEntry
            secondUnchanged("after_A_distinct_relearning")
            val beforeIPIDs = finalLearnedEntry.transfer.adoptionsList.map { it.attemptId }.toSet()
            checkpoint(file, report, "owned_peer_literal_control_fault_change_pending")
            ownedProxy.literalControlWindow(true)
            val control = request("same_exit_ip_ungranted", literal = publicIP)
            negative(control); proxyWindow(control, 403)
            val observedControlTarget = readRawMatch(wire, file, report, fixture, ipTarget, network, source, config.configurationRevision, checkNotNull(ipRule), control,
                alternateObservedTarget = domain)
            report.put("same_exit_actual_target_base64", encoded(observedControlTarget.toByteArray()))
                .put("same_exit_IP_identity_proved", observedControlTarget == ipTarget)
                .put("same_exit_boundary_proof", if (observedControlTarget == ipTarget) "actual_IP_identity_and_ungranted_IPCIDR_rule" else "ungranted_IPCIDR_rule_with_actual_DNS_hint_DOMAIN_identity_not_full_F2")
            check(cache("same_exit_ip_cache_denied", ipTarget).entries.isEmpty())
            val afterIP = cache("domain_cache_not_borrowed_by_IP", domain).entries.single()
            check(afterIP.transfer.adoptionsList.map { it.attemptId }.toSet() == beforeIPIDs) { "IP flow borrowed DOMAIN scoped admission" }
            checkpoint(file, report, "owned_peer_original_rejection_fault_restore_pending")
            ownedProxy.literalControlWindow(false)
            val active = grants.readGrants(fixture)
            currentScopedAuthority = null // The following explicit revoke intentionally changes authority.
            wire.mutate("RULE_revoke", revoke(fixture, active, active.slotsList.single { it.record.recordId == slot.record.recordId }), Operation.OPERATION_REVOKE_ENHANCEMENT_GRANT)
            check(grants.readGrants(fixture).slotsList.single { it.record.recordId == slot.record.recordId }.desiredState == "revoked")
            val revoked = request("revoked_original")
            negative(revoked); proxyWindow(revoked, 502)
            readRawMatch(wire, file, report, fixture, domain, network, source, config.configurationRevision, domainRule, revoked)
            val retained = cache("revoked_retained_history_inert", domain).entries
            check(retained.none { it.transfer.adoptionsList.any { adoption -> inWindow(adoption, revoked) } })
            retained.forEach { entry -> check(entry.transfer.hasCurrent() && entry.transfer.current.hasPermissionCurrent() && !entry.transfer.current.permissionCurrent) }
            report.put("experiment_passed", true).put("cold_warm_proof", when {
                priorFailure != null -> "confirmed_original_timeout_then_two_distinct_DIRECT_rank_selected_no_replay"
                cancelledPassiveSuccess -> "cancelled_passive_bytes_not_original_failure_then_distinct_full_cold1_warm0_no_replay"
                else -> "one_actual_original_rejection_and_successful_DIRECT_fallback_then_new_DIRECT_rank_selected"
            })
                .put("failure_cooldown_proof", false).put("value_20_samples_proof", false).put("useful_download_speed_proof", false)
                .put("two_learned_target_clear_isolation_proved", twoTargetIsolationSlice).put("P08_accepted", false)
            checkpoint(file, report, "functional_experiment_complete_before_owned_cleanup")
        } catch (error: Throwable) {
            failure = error; report.put("failure_class", error.javaClass.simpleName)
            checkpoint(file, report, "experiment_failed_assertion_preserved")
            throw error
        } finally {
            wire.absoluteDeadline = entryDeadline
            val observationClosed = runCatching { closeWarmSelectionCapture() }
            val closed = runCatching {
                proxy?.close()
                proxy?.snapshot()?.let { report.put("owned_proxy_cleanup", it); check(it.getBoolean("server_closed") && it.getBoolean("worker_terminated") && !it.getBoolean("socket_active")) }
            }
            val cleaned = runCatching { restore(context, host, core, runtime, grants, wire, file, report, false,
                awaitFullResources = cancellationSlice || twoTargetIsolationSlice || trustedDomainSameMatchSlice) }
            val observationFailure = observationClosed.exceptionOrNull()
            val cleanupFailure = observationFailure?.takeIf { warmSelectionCleanupUnknown } ?: closed.exceptionOrNull() ?: cleaned.exceptionOrNull()
            if (observationFailure != null && !warmSelectionCleanupUnknown) {
                report.put("capture_evidence_failure_class", observationFailure.javaClass.simpleName)
                checkpoint(file, report, "capture_evidence_failed_original_cleanup_result_preserved")
            }
            if (cleanupFailure != null) {
                report.put("cleanup", "failed").put("cleanup_failure_class", cleanupFailure.javaClass.simpleName)
                checkpoint(file, report, "cleanup_failed_recover_exact_run")
            }
            val finalFailure = cleanupFailure ?: observationFailure
            if (finalFailure != null) {
                if (observationFailure != null && observationFailure !== finalFailure) finalFailure.addSuppressed(observationFailure)
                if (failure != null) { if (failure !== finalFailure) failure.addSuppressed(finalFailure) } else throw finalFailure
            }
        }
    }

    @Test fun recoverInterruptedRunPreservesOriginalConfiguration() {
        val args = InstrumentationRegistry.getArguments()
        assumeTrue("exact interrupted run recovery only", args.getString("netpilotScopedPublicLearningRecovery") == "true")
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val file = checkpointFile(context, runID(args))
        check(checkpointExists(file))
        val bytes = AtomicFile(file).readFully(); check(bytes.size in 1..MAX_REPORT)
        val report = JSONObject(bytes.toString(Charsets.UTF_8))
        check(report.getInt("schema_version") == 1 && report.getString("run_id") == runID(args) && report.getString("cleanup") != "passed")
        val p11Recovery = report.optString("purpose") == "P11_TEST_ONLY"
        val p09Recovery = report.optString("purpose") == "P09_DNS_RECOVERY_TEST_ONLY"
        val scopedRecovery = report.has("scoped_entry_deadline_elapsed_ms")
        val boundaryRecovery = !p11Recovery && !p09Recovery && (report.has("entry_budget_ms") || report.has("cleanup_absolute_deadline_ms") ||
            args.containsKey("netpilotScopedBoundaryWindowDeadlineElapsedMS"))
        val cleanupDeadline = if (p09Recovery) {
            check(report.getLong("entry_budget_ms") == 300_000L)
            val originalDeadline = report.getLong("entry_absolute_deadline_elapsed_ms")
            val supplied = checkNotNull(args.getString("netpilotP09OriginalCleanupDeadlineElapsedMS")?.toLongOrNull())
            val now = SystemClock.elapsedRealtime()
            check(supplied == originalDeadline && now >= originalDeadline - 300_000L && originalDeadline - now <= 300_000L) {
                "P09 recovery keeps its original cleanup deadline and never restarts DNS business work"
            }
            report.put("recovery_cleanup_absolute_deadline_elapsed_ms", originalDeadline)
                .put("recovery_cleanup_deadline_expired", now >= originalDeadline)
            checkpoint(file, report, "recovery_original_P09_cleanup_deadline_retained")
            originalDeadline
        } else if (p11Recovery) {
            check(report.getLong("entry_budget_ms") == 480_000L)
            val originalDeadline = report.getLong("entry_absolute_deadline_elapsed_ms")
            val supplied = checkNotNull(args.getString("netpilotP11OriginalCleanupDeadlineElapsedMS")?.toLongOrNull())
            val now = SystemClock.elapsedRealtime()
            check(supplied == originalDeadline && now >= originalDeadline - 480_000L && originalDeadline - now <= 480_000L) {
                "P11 cleanup requires its exact original monotonic entry deadline; no renewed business window"
            }
            report.put("recovery_cleanup_absolute_deadline_elapsed_ms", originalDeadline)
                .put("recovery_cleanup_deadline_expired", now >= originalDeadline)
            checkpoint(file, report, "recovery_original_P11_cleanup_deadline_retained")
            originalDeadline
        } else if (scopedRecovery) {
            check(report.getString("purpose") in setOf("distinct_specific_DOMAIN_DIRECT_and_real_MATCH_healthy_proxy",
                "explicit_RULE_public_cold_warm_functional_and_same_exit_denial", "actual_trusted_domains_same_MATCH_single_grant",
                "same_grant_original_target_sample_natural_expiry_with_independent_current_source"))
            val budget = report.getLong("scoped_entry_budget_ms")
            val started = report.getLong("scoped_entry_started_elapsed_ms")
            val originalDeadline = report.getLong("scoped_entry_deadline_elapsed_ms")
            val businessDeadline = report.getLong("scoped_business_deadline_elapsed_ms")
            val supplied = checkNotNull(args.getString("netpilotScopedOriginalCleanupDeadlineElapsedMS")?.toLongOrNull())
            check(budget in setOf(240_000L, 480_000L) && started >= 0L && originalDeadline - started == budget &&
                originalDeadline - businessDeadline == (if (budget == 240_000L) 60_000L else 120_000L))
            check(report.getInt("scoped_budget_boot_count") >= 0 &&
                report.getInt("scoped_budget_boot_count") == android.provider.Settings.Global.getInt(context.contentResolver, android.provider.Settings.Global.BOOT_COUNT) &&
                supplied == originalDeadline && SystemClock.elapsedRealtime() >= started) {
                "scoped cleanup requires original same-boot monotonic budget; no new window"
            }
            report.put("recovery_cleanup_absolute_deadline_elapsed_ms", originalDeadline)
                .put("recovery_cleanup_deadline_expired", SystemClock.elapsedRealtime() >= originalDeadline)
            checkpoint(file, report, "recovery_original_scoped_cleanup_deadline_retained")
            originalDeadline
        } else if (boundaryRecovery) {
            check(report.getString("purpose") in setOf("ungranted_imported_routing_boundary", "explicit_grant_binding_invalidation"))
            val entryBudget = report.getLong("entry_budget_ms")
            check(entryBudget in setOf(240_000L, 360_000L, 600_000L))
            val entryDeadline = report.getLong("entry_absolute_deadline_ms")
            val originalDeadline = report.getLong("cleanup_absolute_deadline_ms")
            val supplied = checkNotNull(args.getString("netpilotScopedBoundaryWindowDeadlineElapsedMS")?.toLongOrNull())
            val now = SystemClock.elapsedRealtime()
            check(supplied == originalDeadline && originalDeadline >= entryDeadline &&
                now >= entryDeadline - entryBudget && originalDeadline - now <= 1_800_000L) {
                "recovery requires the unchanged original P06 cleanup deadline"
            }
            report.put("recovery_cleanup_absolute_deadline_ms", originalDeadline)
                .put("recovery_cleanup_deadline_expired", now >= originalDeadline)
            checkpoint(file, report, "recovery_original_P06_cleanup_deadline_retained")
            originalDeadline
        } else Long.MAX_VALUE
        NetpilotRuntime.setup(context)
        // Expiry still closes every exact owned socket/fence; it can never renew
        // the budget or turn this recovery into success.
        var cleanupFailure: Throwable? = if ((boundaryRecovery || p11Recovery || p09Recovery || scopedRecovery) && SystemClock.elapsedRealtime() >= cleanupDeadline)
            IllegalStateException(if (p11Recovery) "original P11 cleanup deadline expired" else if (p09Recovery) "original P09 cleanup deadline expired"
                else if (scopedRecovery) "original scoped cleanup deadline expired" else "original P06 cleanup deadline expired") else null
        fun cleanup(action: () -> Unit) {
            if (!boundaryRecovery && !p11Recovery && !p09Recovery && !scopedRecovery) { action(); return }
            try { action() } catch (error: Throwable) {
                val previous = cleanupFailure
                if (previous == null) cleanupFailure = error else if (previous !== error) previous.addSuppressed(error)
            }
        }
        cleanup {
            val peer = OwnedScopedConnectRejectProxy.closeExactInterruptedRun(runID(args))
            report.put("recovery_owned_peer_cleanup", peer)
            checkpoint(file, report, "recovery_exact_process_local_peer_observation_retained")
            if (peer.getBoolean("known")) check(peer.getBoolean("server_closed") && peer.getBoolean("worker_terminated") && !peer.getBoolean("socket_active"))
        }
        var forward: JSONObject? = null
        cleanup {
            val actual = OwnedScopedPublicConnectForwardProxy.closeExactInterruptedRun(runID(args)); forward = actual
            report.put("recovery_owned_forward_peer_cleanup", actual)
            if (actual.getBoolean("known")) check(actual.getBoolean("server_closed") && actual.getBoolean("worker_terminated") && !actual.getBoolean("socket_active"))
        }
        var health: JSONObject? = null
        cleanup {
            val actual = OwnedScopedNativeHealthEndpoint.closeExactInterruptedRun(runID(args), cleanupDeadline); health = actual
            report.put("recovery_owned_native_health_cleanup", actual)
            if (actual.getBoolean("known")) {
                check(actual.getBoolean("server_closed") && actual.getBoolean("worker_terminated") && !actual.getBoolean("socket_active"))
                if (boundaryRecovery) check(actual.getString("run_id") == runID(args) &&
                    actual.getJSONObject("dns").getBoolean("socket_closed") && actual.getJSONObject("dns").getBoolean("worker_terminated") &&
                    actual.getBoolean("local_client_worker_terminated") && !actual.getBoolean("local_client_socket_active"))
            }
        }
        cleanup {
            restore(context, ProductionControlV1ConnectedTestClient(context), CoreControlV1ConnectedTestClient(context), TypedRuntimeTestClient(context),
                EnhancementGrantLifecycleConnectedTestClient(context), Wire(context, file, report, absoluteDeadline = cleanupDeadline), file, report, true,
                awaitFullResources = boundaryRecovery || p11Recovery || p09Recovery || scopedRecovery)
        }
        cleanup {
            if (report.has("owned_native_health") && health?.optBoolean("known") != true) {
                report.put("cleanup", "unknown_owned_native_health_after_process_restart")
                checkpoint(file, report, "recovery_data_restored_owned_health_cleanup_unknown")
                error("no retained exact owned health object; do not infer resource cleanup")
            }
            if (report.has("owned_forward_proxy") && forward?.optBoolean("known") != true) {
                report.put("cleanup", "unknown_owned_forward_peer_after_process_restart")
                checkpoint(file, report, "recovery_data_restored_owned_forward_peer_cleanup_unknown")
                error("no retained exact owned forward object; do not infer socket/worker cleanup")
            }
        }
        cleanupFailure?.let { error ->
            report.put("cleanup", "failed").put("recovery_cleanup_failure_class", error.javaClass.simpleName)
            runCatching { checkpoint(file, report, "recovery_cleanup_failed_original_experiment_verdict_retained") }.exceptionOrNull()?.let(error::addSuppressed)
            throw error
        }
        report.put("recovery_only", true)
        checkpoint(file, report, "recovery_complete_original_experiment_verdict_retained")
    }

    internal fun restore(context: Context, host: ProductionControlV1ConnectedTestClient, core: CoreControlV1ConnectedTestClient,
        runtime: TypedRuntimeTestClient, grants: EnhancementGrantLifecycleConnectedTestClient, wire: Wire, file: File, report: JSONObject, recovery: Boolean,
        awaitFullResources: Boolean = false) {
        val originals = report.getJSONObject("original_profiles")
        val page = catalog(core)
        val owned = page.profilesList.filter { !originals.has(it.id) && it.sourceName == report.optString("fixture_source_name") && it.contentSha256 == report.optString("fixture_content_sha256") }
        check(owned.size <= 1) { "ambiguous owned fixture; do not delete" }
        report.optString("fixture_profile_id").takeIf { it.isNotEmpty() }?.let { id -> check(!originals.has(id) && page.profilesList.none { it.id == id && it !in owned }) }
        val status = host.tunnelStatus()
        if (status.lifecycle.state != TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED) {
            check(status.lifecycle.profileId in owned.map { it.id }) { "do not Stop an unrelated user session" }
            wire.stop(status); stopped(host, awaitFullResources, wire.absoluteDeadline)
        } else stopped(host, awaitFullResources, wire.absoluteDeadline)
        owned.forEach { profile ->
            grants.readGrants(profile.id).slotsList.filter { it.desiredState != "revoked" }.forEach { old ->
                val fresh = grants.readGrants(profile.id)
                wire.mutate("cleanup_own_revoke", revoke(profile.id, fresh, fresh.slotsList.single { it.record.recordId == old.record.recordId }), Operation.OPERATION_REVOKE_ENHANCEMENT_GRANT)
            }
            val current = catalog(core)
            val exact = current.profilesList.single { it.id == profile.id }
            check(exact.sourceName == report.getString("fixture_source_name") && exact.contentSha256 == report.getString("fixture_content_sha256"))
            wire.mutate("cleanup_own_delete", ExecuteRequest.newBuilder().setDeleteProfile(DeleteProfileRequest.newBuilder().setProfileId(exact.id)
                .setOwner(ProfileCatalogMutationOwner.newBuilder().setCatalogStateVersion(current.stateVersion).setCatalogActiveProfileId(current.activeProfileId).setSummary(exact))).build(),
                Operation.OPERATION_DELETE_PROFILE)
        }
        val after = catalog(core)
        check(after.activeProfileId == report.getString("original_active_profile_id") && after.profilesCount == originals.length()) {
            "native deletion must restore original without Activate or metadata rewriting"
        }
        val actual = protectedProfiles(host, core, runtime, grants, after)
        originals.keys().asSequence().forEach { id ->
            val a = originals.getJSONObject(id); val b = actual.getJSONObject(id)
            for (key in listOf("content_sha256", "policy_sha256", "rules_sha256", "lifecycle_sha256", "app_scope_sha256", "catalog_summary_sha256")) check(a.getString(key) == b.getString(key))
            check(a.getLong("updated_unix_seconds") == b.getLong("updated_unix_seconds") && a.getLong("imported_unix_seconds") == b.getLong("imported_unix_seconds"))
            if (!recovery) check(a.getString("configuration_revision") == b.getString("configuration_revision"))
            val old = a.getJSONObject("grants"); val now = b.getJSONObject("grants")
            check(old.length() == now.length())
            old.keys().asSequence().forEach { record ->
                val x = old.getJSONObject(record); val y = now.getJSONObject(record)
                check(x.getString("record_sha256") == y.getString("record_sha256"))
                if (x.getString("slot_sha256") != y.getString("slot_sha256")) check(recovery && x.getString("state") == "active" &&
                    y.getString("state") == "needs_review" && y.getString("reason") == "recovered_lineage_requires_review")
            }
        }
        check(documents(context).toString() == report.getJSONObject("original_documents").toString() && preferenceHash(host.uiPreferences()) == report.getString("original_preferences_sha256"))
        val final = host.tunnelStatus()
        val worker = AndroidNetpilotTunnelNativeWorker.state()
        val data = runCatching { AndroidVpnProcessController.dataPlaneEvidenceBundle()?.resources }
        val native = runCatching { AndroidVpnProcessController.nativeRuntimeResourceEvidence() }
        val publicWorker = AndroidScopedPublicResponseProbe().workerStatus()
        report.put("final_runtime_diagnostic", JSONObject().put("lifecycle_state", final.lifecycle.state.name)
            .put("host_runtime_active", final.runtime.hostRuntimeActive).put("ingress_active", final.runtime.ingressActive)
            .put("control_endpoint_active", final.runtime.controlEndpointActive).put("service_present", AndroidVpnProcessController.activeService != null)
            .put("data_plane_resources_known", data.isSuccess).put("data_plane_resources_present", if (data.isSuccess) data.getOrNull() != null else JSONObject.NULL)
            .put("data_plane_failure_class", data.exceptionOrNull()?.javaClass?.simpleName ?: JSONObject.NULL)
            .put("native_resources_known", native.isSuccess).put("native_resources_present", if (native.isSuccess) native.getOrNull() != null else JSONObject.NULL)
            .put("native_failure_class", native.exceptionOrNull()?.javaClass?.simpleName ?: JSONObject.NULL)
            .put("worker_accepted_operations", worker.acceptedOperationCount).put("worker_operation_active", worker.operationActive).put("worker_restart_required", worker.restartRequired)
            .put("public_worker_busy", publicWorker.busy).put("public_worker_terminated", publicWorker.terminated ?: JSONObject.NULL))
        checkpoint(file, report, "original_data_checked_before_final_runtime_assertion")
        check(final.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED && !final.runtime.hostRuntimeActive &&
            !final.runtime.ingressActive && !final.runtime.controlEndpointActive && AndroidVpnProcessController.activeService == null &&
            data.isSuccess && data.getOrNull() == null && native.isSuccess && native.getOrNull() == null &&
            !worker.operationActive && worker.acceptedOperationCount.toLong() == 0L && !worker.restartRequired && !publicWorker.busy &&
            (!publicWorker.started || publicWorker.terminated == true))
        if (report.optBoolean("controlled_proxy_calibration_started")) {
            val verdict = AndroidScopedControlledOrigin.closeExactProxyCalibration(report.getString("run_id"))
            report.put("controlled_proxy_calibration_cleanup", verdict)
            verdict.optJSONObject("original_result")?.let { report.put("controlled_B_underlay_proxy_calibration", it) }
            check(verdict.getBoolean("known") && verdict.getBoolean("worker_and_transport_closed"))
            AndroidScopedControlledOrigin.releaseClosedProxyCalibration(report.getString("run_id"))
            report.put("controlled_proxy_calibration_registry_released", true)
        }
        report.put("cleanup", "passed").put("original_profiles_preserved", true)
        checkpoint(file, report, "owned_fixture_deleted_original_data_and_stopped_resources_preserved")
    }

    internal fun readRawMatch(wire: Wire, file: File, report: JSONObject, profile: String, target: RuntimeTargetIdentity,
        network: AndroidRoutingNetworkContext, source: RouteAuthoritySource, revision: String, rule: EnhancementGrantRuleChoice,
        request: AndroidScopedPublicResponseProbe.Report, alternateObservedTarget: RuntimeTargetIdentity? = null,
        expectedOriginalAdapter: String = NODE, absoluteDeadline: Long = Long.MAX_VALUE): RuntimeTargetIdentity {
        val deadline = minOf(absoluteDeadline, SystemClock.elapsedRealtime() + 8_000)
        do {
          for (selectedTarget in listOfNotNull(target, alternateObservedTarget)) {
            val events = mutableListOf<RuntimeTargetEvent>()
            var token = ""; var first: ReadRuntimeTargetEvidenceResponse? = null; var offset = 0
            var pages = 0
            do {
                val selector = ReadRuntimeTargetEvidenceRequest.newBuilder().apply {
                    if (token.isEmpty()) setFirstPage(RuntimeTargetEvidenceFirstPage.newBuilder().setProfileId(profile).setTarget(selectedTarget).setPageSize(2).setNetworkContext(network.toProto()))
                    else setPageToken(token)
                }
                val page = wire.read("${request.label}_ordinary_raw_page", ExecuteRequest.newBuilder().setReadRuntimeTargetEvidence(selector).build()).readRuntimeTargetEvidence
                check(page.profileId == profile && page.selectedTarget == selectedTarget && page.configurationRevision == revision && page.offset == offset)
                if (first == null) first = page else check(page.snapshotId == first!!.snapshotId && page.sourceStateVersion == first!!.sourceStateVersion)
                page.itemsList.filter { it.hasDetail() && it.detail.hasRawEvent() }.forEach { events.add(it.detail.rawEvent) }
                offset = page.offset + page.itemsCount; token = page.nextPageToken
                check(++pages <= 32) { "bounded complete raw frozen snapshot required" }
                check(page.complete == token.isEmpty())
                if (page.complete) check(offset == page.totalRetainedItems)
            } while (token.isNotEmpty())
            check(token.isEmpty()) { "bounded complete raw frozen snapshot required" }
            val matched = events.filter { event -> event.ownerEpoch == source.ownerEpoch && event.ruleFingerprint == rule.ruleFingerprint &&
                event.ruleIndexKnown && event.ruleSpace == rule.ruleSpace && event.originalAdapter == expectedOriginalAdapter && event.destinationPort == request.port &&
                event.startedUnixNs / 1_000_000 in request.startedUnixMS - 250..checkNotNull(request.endedUnixMS) + 250 &&
                event.hasOrdinaryObservation() && event.ordinaryObservation.source.profileId == profile &&
                event.ordinaryObservation.source.configurationRevision == revision && event.ordinaryObservation.source.publication.artifactSha256 == source.artifactSha256 &&
                event.ordinaryObservation.source.publication.ownerEpoch == source.ownerEpoch &&
                event.ordinaryObservation.source.networkContext == network.toProto() }
            if (matched.any { it.dialOutcome == "failed" && it.failureKind == "proxy_connect_rejected" }) {
                report.put("${request.label}_actual_raw_match", JSONArray(matched.map { encoded(it.toByteArray()) }))
                report.put("${request.label}_actual_raw_target_base64", encoded(selectedTarget.toByteArray()))
                report.put("${request.label}_correlation", "real_rule_fingerprint_and_source_in_single_serial_window_no_exact_application_or_scoped_attempt_ID_join")
                checkpoint(file, report, "${request.label}_actual_original_failure_and_rule_match_verified")
                return selectedTarget
            }
          }
            SystemClock.sleep(200)
        } while (SystemClock.elapsedRealtime() < deadline)
        error("actual failed native rule/source facts missing; do not replace with proxy receipt inference")
    }

    private fun awaitCache(file: File, report: JSONObject, label: String,
        read: (String, RuntimeTargetIdentity?) -> EnhancementGrantLifecycleConnectedTestClient.TargetCacheSnapshot,
        target: RuntimeTargetIdentity, request: AndroidScopedPublicResponseProbe.Report, absoluteDeadline: Long = Long.MAX_VALUE,
        predicate: (RuntimeEnhancementTargetCacheEntry) -> Boolean): RuntimeEnhancementTargetCacheEntry {
        val deadline = minOf(absoluteDeadline, SystemClock.elapsedRealtime() + 8_000)
        do {
            val rows = read("${label}_await_actual_learning", target).entries
            check(rows.size <= 1)
            if (rows.isNotEmpty() && predicate(rows.single())) {
                report.put("${label}_cache_entry_base64", encoded(rows.single().toByteArray()))
                report.put("${label}_cache_request_window", JSONObject().put("started_unix_ms", request.startedUnixMS).put("ended_unix_ms", request.endedUnixMS))
                checkpoint(file, report, "${label}_actual_scoped_native_adoption_and_target_evidence_retained")
                return rows.single()
            }
            SystemClock.sleep(100)
        } while (SystemClock.elapsedRealtime() < deadline)
        error("actual scoped $label evidence did not satisfy strict source/adoption assertions")
    }

    internal fun sourceMatches(entry: RuntimeEnhancementTargetCacheEntry, slot: EnhancementGrantSlot, review: EnhancementGrantReview,
        choices: ReadEnhancementGrantChoicesResponse, rule: EnhancementGrantRuleChoice, source: RouteAuthoritySource,
        config: RuntimeConfigResponse, dns: AndroidDNSCaptureSource, status: ScopedEnhancementExecutionStatus,
        expectedOriginalAdapter: String = NODE): Boolean {
        check(sourceIdentityMatches(entry, slot, review, choices, rule, source, config, dns, status, expectedOriginalAdapter))
        // receiptCustodyCurrent authenticates transfer comparison/trial custody, not this
        // normal one-request adoption. Actual fresh warm selection proves its RAM consumption.
        return entry.hasTransfer() && entry.transfer.hasCurrent() && entry.transfer.current.hasPermissionCurrent() && entry.transfer.current.permissionCurrent &&
            entry.transfer.current.hasSourceCurrent() && entry.transfer.current.sourceCurrent
    }

    /** Test-only identity comparison, never authorization or currentness. */
    internal fun sourceIdentityMatches(entry: RuntimeEnhancementTargetCacheEntry, slot: EnhancementGrantSlot, review: EnhancementGrantReview,
        choices: ReadEnhancementGrantChoicesResponse, rule: EnhancementGrantRuleChoice, source: RouteAuthoritySource,
        config: RuntimeConfigResponse, dns: AndroidDNSCaptureSource, status: ScopedEnhancementExecutionStatus,
        expectedOriginalAdapter: String = NODE): Boolean {
        val s = entry.source
        return entry.recordId == slot.record.recordId && s.recordSha256 == slot.record.identitySha256 && s.scopeSha256 == review.scopeSha256 &&
            s.configurationRevision == config.configurationRevision && s.catalogIdentitySha256 == choices.catalogIdentitySha256 &&
            s.ruleSpace == rule.ruleSpace && s.bindingOrdinal == rule.bindingOrdinal && s.ruleFingerprint == rule.ruleFingerprint && s.originalAdapter == expectedOriginalAdapter &&
            s.publication.ownerEpoch == source.ownerEpoch && s.publication.artifactSha256 == source.artifactSha256 &&
            s.publication.nativeEpoch == status.nativeEpoch && s.publication.ruleRevision == status.ruleRevision && s.publication.proxyRevision == status.proxyRevision &&
            s.networkContextId == status.networkContextId && s.dnsContextId == dns.dnsContextID
    }

    internal fun captureFlow(request: AndroidScopedPublicResponseProbe.Report, rule: EnhancementGrantRuleChoice, source: RouteAuthoritySource,
        expectedOriginalAdapter: String = NODE, expectedChainMember: String = "DIRECT", absoluteDeadline: Long = Long.MAX_VALUE): JSONObject {
        val deadline = minOf(absoluteDeadline, SystemClock.elapsedRealtime() + 2_000)
        do {
            val raw = Mihomo.connectionsJSON(); check(raw.toByteArray().size <= 2 * 1024 * 1024)
            val objectValue = JSONObject(raw)
            val values = if (objectValue.isNull("connections")) JSONArray() else objectValue.getJSONArray("connections")
            val selected = (0 until values.length()).map(values::getJSONObject).filter {
                val m = it.getJSONObject("metadata")
                m.optInt("sourcePort") == request.applicationLocalPort && m.optInt("destinationPort") == request.port && m.optString("host") == request.hostname
            }
            if (selected.isNotEmpty()) {
                check(selected.size == 1)
                val actual = selected.single(); val m = actual.getJSONObject("metadata")
                check(m.getString("routeRuleFingerprint") == rule.ruleFingerprint && m.getString("routeOriginalAdapter") == expectedOriginalAdapter &&
                    m.optBoolean("routeRuleIndexKnown") && actual.getJSONArray("chains").let { a -> (0 until a.length()).map(a::getString).contains(expectedChainMember) })
                val safe = JSONObject()
                m.keys().asSequence().filter { it.startsWith("route") || it in setOf("host", "network", "type", "sourceIP", "sourcePort", "destinationIP", "destinationPort") }
                    .forEach { safe.put(it, m.get(it)) }
                return JSONObject().put("id", actual.getString("id")).put("start", actual.getString("start"))
                    .put("chains", actual.getJSONArray("chains")).put("rule", actual.getString("rule")).put("rulePayload", actual.optString("rulePayload"))
                    .put("metadata", safe).put("owner_source_base64", encoded(source.toByteArray()))
                    .put("correlation", "actual_application_source_port_and_live_native_chain_plus_pinned_source_not_scoped_attempt_ID_equivalence")
            }
            SystemClock.sleep(20)
        } while (SystemClock.elapsedRealtime() < deadline)
        error("public socket did not join one actual DIRECT system VPN flow")
    }

    // Only an independently observed proxy deadline with the matching committed
    // failure changes the expected next hop. Neither cancellation nor TLS bytes qualify.
    private fun confirmedOriginalTimeout(
        entry: RuntimeEnhancementTargetCacheEntry,
        terminal: RuntimeEnhancementTargetTransferAdoption,
        attempts: List<JSONObject>,
    ): RuntimeEnhancementTargetTransferAdoption {
        val failure = entry.transfer.adoptionsList.single { it.stage == "adapter_error" }
        val original = failure.candidateIdentity
        check(original.isNotBlank() && original != terminal.candidateIdentity && failure.attemptId.isNotBlank() &&
            failure.attemptId != terminal.attemptId && failure.uploadBytes == 0L && failure.downloadBytes == 0L &&
            failure.selection.rankBasis == "original_rule_preferred" && failure.selection.actualAttemptLane == "rank_selected" &&
            failure.selection.selectedCandidateIdentity == original && terminal.selection.selectedCandidateIdentity == original &&
            terminal.selection.actualAttemptLane == "ordered_prebusiness_fallback")
        val path = entry.pathsList.single { it.summary.failureCount > 0 }
        check(path.level == "dial" && path.candidateIdentity == original && path.summary.failureCount == 1 &&
            path.summary.lastObservedUnixMs == failure.observedAtUnixMs && path.summary.validUntilUnixMs > System.currentTimeMillis())
        val proxy = attempts.single { !it.getBoolean("candidate_direct") }
        val digest = if (original.matches(Regex("sha256:[0-9a-f]{64}"))) original else
            "sha256:" + sha256(("route-selection-diagnostic-candidate-v1\u0000" + original).toByteArray())
        check(proxy.getString("candidate_sha256") == digest && proxy.getBoolean("adapter_invoked") &&
            !proxy.getBoolean("returned_connection") && proxy.getString("outcome_stage") == "actor_internal_attempt_budget" &&
            proxy.getString("error_code") == "attempt_budget" && proxy.getString("adapter_error_code") == "deadline" &&
            failure.observedAtUnixMs in proxy.getLong("started_unix_ns") / 1_000_000..proxy.getLong("finished_unix_ns") / 1_000_000)
        return failure
    }

    internal fun inWindow(a: RuntimeEnhancementTargetTransferAdoption, r: AndroidScopedPublicResponseProbe.Report) =
        a.observedAtUnixMs in r.startedUnixMS - 250..checkNotNull(r.endedUnixMS) + 2_000
    internal fun permissions(p: EnhancementGrantPermissions) = check(p.hasProxyToDirect() && p.proxyToDirect && p.hasDirectToProxy() && !p.directToProxy &&
        p.hasWithinOriginalGroup() && !p.withinOriginalGroup && p.hasActiveProbe() && !p.activeProbe && p.hasHedge() && !p.hedge && p.otherGroupsCount == 0)
    internal fun settled(r: AndroidScopedPublicResponseProbe.Report) = check(r.workerTerminated == true && !r.workerBusy && r.plainSocketClosed == true && r.socketCloseFailureTypes.isEmpty())
    internal fun full(r: AndroidScopedPublicResponseProbe.Report) {
        settled(r)
        check(r.success && r.tlsIdentityVerified && r.httpStatus == 200 && r.completeResponse && r.responseEOF && !r.extraBodyByteObserved &&
            r.contentLength == r.observedBodyBytes && r.observedBodyBytes > 0 && r.observedBodySHA256?.matches(HASH) == true &&
            (if (r.controlledFixtureSHA256 == null) r.expectedBodyMatches == null || r.expectedBodyMatches == true
                else r.controlledReceiptVerified == true && r.expectedBodySHA256 == null && r.expectedBodyMatches == null && r.controlledResponseBodyBase64 != null) &&
            r.tlsSocketClosed == true)
    }
    private fun negative(r: AndroidScopedPublicResponseProbe.Report) = check(!r.success && !r.tlsIdentityVerified && !r.httpRequestWriteStarted && !r.httpRequestSent && !r.completeResponse)
    private fun target(kind: String, value: String, family: String, port: Int = 443) = RuntimeTargetIdentity.newBuilder().setKind(kind).setValue(value).setPort(port).setProtocol("tcp").setFamily(family).build()

    internal data class ScopedLearningWinner(val entry: RuntimeEnhancementTargetCacheEntry,
        val path: RuntimeEnhancementTargetCachePathSummary)

    private fun scopedLearningPathKey(path: RuntimeEnhancementTargetCachePathSummary): ByteString =
        path.toBuilder().clearSummary().clearRetainedEventCount().build().toByteString()

    /** Freeze the real settled winner's availability, not a diagnostic/unused path's lifetime. */
    internal fun freezeScopedLearningWinner(report: JSONObject, label: String,
        entry: RuntimeEnhancementTargetCacheEntry): ScopedLearningWinner {
        scopedLearningSourceCurrent(entry)
        val terminals = entry.transfer.adoptionsList.filter { it.stage == "transport_closed" }
        val latest = terminals.maxOfOrNull { it.observedAtUnixMs } ?: error("$label has no actual settled winner")
        check(latest > 0 && latest <= entry.transfer.current.observedAtUnixMs)
        val candidate = terminals.filter { it.observedAtUnixMs == latest }.map { it.candidateIdentity }.distinct().single()
        val path = entry.pathsList.single { it.candidateIdentity == candidate && it.level == "bidirectional" &&
            it.summary.state == "available" && it.summary.successCount > 0 }
        val winner = ScopedLearningWinner(entry, path)
        scopedLearningWinnerCurrent(winner, entry)
        report.put("${label}_fixed_winner_learning", JSONObject().put("entry_base64", encoded(entry.toByteArray()))
            .put("path_base64", encoded(path.toByteArray())).put("original_valid_until_unix_ms", path.summary.validUntilUnixMs))
        return winner
    }

    private fun scopedLearningSourceCurrent(entry: RuntimeEnhancementTargetCacheEntry) {
        check(entry.hasTransfer() && entry.transfer.hasCurrent())
        val current = entry.transfer.current
        check(current.hasSourceCurrent() && current.sourceCurrent && current.hasPermissionCurrent() && current.permissionCurrent)
    }

    internal fun scopedLearningWinnerWindow(winner: ScopedLearningWinner) {
        val now = System.currentTimeMillis()
        check(winner.path.retainedEventCount > 0 && winner.path.summary.lastObservedUnixMs in 1L..now &&
            winner.path.summary.validUntilUnixMs > now) { "original settled winner learning expired; no renewed fact or business retry" }
    }

    internal fun scopedLearningWinnerCurrent(winner: ScopedLearningWinner, current: RuntimeEnhancementTargetCacheEntry) {
        scopedLearningWinnerWindow(winner); scopedLearningSourceCurrent(current)
        check(current.id == winner.entry.id && current.recordId == winner.entry.recordId && current.target == winner.entry.target &&
            current.source == winner.entry.source && current.observedAtUnixMs == winner.entry.observedAtUnixMs &&
            current.validUntilUnixMs == winner.entry.validUntilUnixMs && current.transfer.adoptionsList == winner.entry.transfer.adoptionsList)
        check(current.pathsList.single { scopedLearningPathKey(it) == scopedLearningPathKey(winner.path) } == winner.path) {
            "read/lease renewal changed original winner facts, counts, observation time or deadline"
        }
        val now = System.currentTimeMillis()
        check(current.pathsList.none { it.candidateIdentity == winner.path.candidateIdentity && it.level == "dial" &&
            it.summary.state == "cooling" && it.summary.validUntilUnixMs > now && it.summary.cooldownUntilUnixMs > now }) {
            "a live target dial cooldown prevents consuming this winner"
        }
    }

    /** OP162 returns time-reduced summaries; it does not expose immutable raw event rows. */
    internal fun sameScopedLearningReadFacts(report: JSONObject, label: String, before: RuntimeEnhancementTargetCacheEntry,
        after: RuntimeEnhancementTargetCacheEntry, normalizeCurrentFacets: Boolean = true) {
        check(before.hasTransfer() && after.hasTransfer() && before.transfer.hasCurrent() && after.transfer.hasCurrent())
        val oldRead = before.transfer.current.observedAtUnixMs; val newRead = after.transfer.current.observedAtUnixMs
        check(oldRead > 0 && newRead >= oldRead && newRead <= System.currentTimeMillis()) { "Current evaluation read clock is invalid" }
        report.put("${label}_current_read_clock", JSONObject().put("before_unix_ms", oldRead).put("after_unix_ms", newRead))
        fun historicalFacts(entry: RuntimeEnhancementTargetCacheEntry): RuntimeEnhancementTargetCacheEntry = entry.toBuilder()
            .clearPaths().setTransfer(entry.transfer.toBuilder().clearCurrent())
            .clearResponseStartPriors().addAllResponseStartPriors(entry.responseStartPriorsList.map { prior ->
                prior.toBuilder().apply {
                    if (prior.hasSourceCurrent() && prior.sourceCurrent) clearSourceCurrent()
                    if (prior.hasPermissionCurrent() && prior.permissionCurrent) clearPermissionCurrent()
                }.build()
            }).build()
        if (normalizeCurrentFacets) {
            for (entry in listOf(before, after)) {
                val current = entry.transfer.current
                check(!current.hasSourceCurrent() || current.sourceCurrent)
                check(!current.hasPermissionCurrent() || current.permissionCurrent)
                entry.responseStartPriorsList.forEach { prior ->
                    check(!prior.hasSourceCurrent() || prior.sourceCurrent)
                    check(!prior.hasPermissionCurrent() || prior.permissionCurrent)
                }
            }
            check(historicalFacts(after) == historicalFacts(before)) { "$label changed historical source, IDs, deadlines, priors or adoptions" }
        } else {
            val normalized = after.toBuilder().clearPaths().setTransfer(after.transfer.toBuilder().setCurrent(after.transfer.current.toBuilder()
                .setObservedAtUnixMs(oldRead))).build()
            check(normalized == before.toBuilder().clearPaths().build()) { "$label changed other target facts/source/deadlines" }
        }
        sameScopedLearningPathFactsAtRead(report, label, before, after, newRead)
    }

    /** Keep each original path independently; a page summary cannot prove mixed-event expiry. */
    internal fun sameScopedLearningPathFactsAtRead(report: JSONObject, label: String,
        before: RuntimeEnhancementTargetCacheEntry, after: RuntimeEnhancementTargetCacheEntry, newRead: Long) {
        check(newRead > 0L && newRead <= System.currentTimeMillis()) { "Actual frozen page read clock is invalid" }
        val oldPaths = before.pathsList.associateBy(::scopedLearningPathKey)
        val nextPaths = after.pathsList.associateBy(::scopedLearningPathKey)
        check(oldPaths.size == before.pathsCount && nextPaths.size == after.pathsCount && nextPaths.keys.all { it in oldPaths })
        val aged = JSONArray()
        for ((key, old) in oldPaths) {
            val next = nextPaths[key]
            if (next == old) continue
            val a = old.summary
            // OP162 has no per-event deadlines. Only a single non-positive,
            // non-cooling event's expired summary proves complete natural
            // removal; mixed rows or a cooldown cannot reveal that proof.
            check(old.retainedEventCount == 1 && a.successCount == 0 && a.state in setOf("unconfirmed", "degraded") &&
                a.validUntilUnixMs > 0L && a.validUntilUnixMs <= newRead) {
                "$label changed learning without proof that its only diagnostic event expired"
            }
            check(next == null || next.retainedEventCount == 0 &&
                next.summary == RuntimeTargetLayerSummary.newBuilder().setState("unconfirmed").build()) {
                "$label changed diagnostic counts or deadlines instead of removing its expired event"
            }
            aged.put(JSONObject().put("before_path_base64", encoded(old.toByteArray()))
                .put("after_path_base64", next?.let { encoded(it.toByteArray()) } ?: JSONObject.NULL))
        }
        if (aged.length() > 0) report.put("${label}_natural_diagnostic_aging", aged)
    }

    internal fun grantInstallFailureCheckpoint(file: File, report: JSONObject, site: String): (JSONObject) -> Unit = { observation ->
        report.put("grant_install_failure", observation.put("site", site))
        checkpoint(file, report, "${site}_actual_scoped_install_failed")
    }

    internal fun awaitGrantInstalled(host: ProductionControlV1ConnectedTestClient, network: AndroidRoutingNetworkContext, source: RouteAuthoritySource,
        expectedScopeCount: Long = 1, absoluteDeadline: Long = Long.MAX_VALUE,
        failureCheckpoint: ((JSONObject) -> Unit)? = null): ScopedEnhancementExecutionStatus {
        val until = minOf(absoluteDeadline, SystemClock.elapsedRealtime() + 8_000)
        var lastStatus: TunnelStatusResponse? = null
        var lastObservedElapsedMS: Long? = null
        var lastPredicates: Map<String, Boolean> = emptyMap()
        var readAttempts = 0
        var observations = 0
        try {
            do {
                check(SystemClock.elapsedRealtime() < until && !Thread.currentThread().isInterrupted)
                readAttempts++
                val status = host.tunnelStatus()
                lastStatus = status
                lastObservedElapsedMS = SystemClock.elapsedRealtime()
                observations++
                val monitor = status.runtime.monitor
                val s = monitor.scopedEnhancement
                // These are the original positive conditions, named only so a
                // failed real observation cannot be mistaken for an empty registry.
                lastPredicates = linkedMapOf(
                    "scoped_status_present" to monitor.hasScopedEnhancement(),
                    "installed_present" to s.hasInstalled(), "installed" to s.installed,
                    "current_present" to s.hasCurrent(), "current" to s.current,
                    "scope_count_matches" to (s.scopeCount.toLong() == expectedScopeCount),
                    "owner_matches" to (s.ownerEpoch == source.ownerEpoch),
                    "artifact_matches" to (s.loadedArtifactSha256 == source.artifactSha256),
                    "android_network_generation_matches" to (s.androidNetworkGeneration == network.androidNetworkGeneration),
                    "network_generation_matches" to (s.networkGeneration == network.revision),
                    "dns_epoch_matches" to (s.dnsEpoch == network.dnsEpoch),
                    "route_epoch_matches" to (s.routeEpoch == network.routeEpoch),
                    "native_epoch_positive" to (s.nativeEpoch > 0),
                )
                if (lastPredicates.values.all { it }) return s
                SystemClock.sleep(100)
            } while (SystemClock.elapsedRealtime() < until)
            error("confirmed grant did not create actual current scoped collection; no synthetic installer fallback")
        } catch (failure: Throwable) {
            // No post-failure RPC, synthetic status or renewed wait. Retain the
            // last public response even when the final read itself failed.
            if (failureCheckpoint != null) runCatching {
                val status = lastStatus
                val monitor = status?.takeIf { it.hasRuntime() && it.runtime.hasMonitor() }?.runtime?.monitor
                val observation = JSONObject().put("schema_version", 1)
                    .put("wait_limit_ms", 8_000).put("wait_deadline_elapsed_ms", until)
                    .put("original_business_deadline_elapsed_ms", absoluteDeadline)
                    .put("failure_elapsed_ms", SystemClock.elapsedRealtime())
                    .put("last_observed_elapsed_ms", lastObservedElapsedMS ?: JSONObject.NULL)
                    .put("public_read_attempts", readAttempts).put("public_observations", observations)
                    .put("failure_class", failure.javaClass.simpleName)
                    .put("expected_scope_count", expectedScopeCount)
                    .put("expected_source_base64", encoded(source.toByteArray()))
                    .put("expected_network_base64", encoded(network.toProto().toByteArray()))
                    .put("last_public_status_base64", status?.let { encoded(it.toByteArray()) } ?: JSONObject.NULL)
                    .put("last_public_monitor_base64", monitor?.let { encoded(it.toByteArray()) } ?: JSONObject.NULL)
                    .put("last_public_scoped_status_base64", monitor?.takeIf { it.hasScopedEnhancement() }
                        ?.let { encoded(it.scopedEnhancement.toByteArray()) } ?: JSONObject.NULL)
                    .put("last_predicates", JSONObject(lastPredicates))
                    .put("unmet_predicates", JSONArray(if (status == null) listOf("no_public_status_observed")
                        else lastPredicates.filterValues { !it }.keys.toList()))
                failureCheckpoint(observation)
            }.exceptionOrNull()?.let { if (it !== failure) failure.addSuppressed(it) }
            throw failure
        }
    }

    /** A short executable lease may refresh; every authority/publication field stays exact. */
    internal fun sameScopedAuthority(previous: ScopedEnhancementExecutionStatus,
        current: ScopedEnhancementExecutionStatus): ScopedEnhancementExecutionStatus {
        val now = System.currentTimeMillis()
        check(current.hasInstalled() && current.installed && current.hasCurrent() && current.current &&
            current.validUntilUnixMs > now && current.validUntilUnixMs - now <= 30_000L &&
            current.validUntilUnixMs >= previous.validUntilUnixMs)
        check(current.toBuilder().clearValidUntilUnixMs().build() == previous.toBuilder().clearValidUntilUnixMs().build()) {
            "execution maintenance changed authority, scope, owner, network or native publication"
        }
        return current
    }

    /** Observe one real expiry/replacement without issuing a plan, probe, Confirm or business request. */
    private fun awaitScopedLeaseRenewal(file: File, report: JSONObject, label: String,
        initialAuthority: ScopedEnhancementExecutionStatus, absoluteDeadline: Long,
        guard: () -> Unit, readCurrent: () -> ScopedEnhancementExecutionStatus): ScopedEnhancementExecutionStatus {
        val until = minOf(absoluteDeadline, SystemClock.elapsedRealtime() + 45_000L)
        check(SystemClock.elapsedRealtime() < until)
        guard()
        // Earlier business may already have crossed the initial installation's
        // lease. Freeze ONE actual still-current lease now, so this observation
        // itself must span its expiry instead of accepting an already-old label.
        val original = sameScopedAuthority(initialAuthority, readCurrent())
        val beganElapsed = SystemClock.elapsedRealtime(); val beganUnix = System.currentTimeMillis()
        check(original.validUntilUnixMs > beganUnix && original.validUntilUnixMs - beganUnix <= 30_000L && beganElapsed < until)
        val earliestElapsed = beganElapsed + maxOf(0L, original.validUntilUnixMs - beganUnix)
        val proof = JSONObject().put("original_status_base64", encoded(original.toByteArray()))
            .put("initial_authority_status_base64", encoded(initialAuthority.toByteArray()))
            .put("began_unix_ms", beganUnix).put("began_elapsed_ms", beganElapsed)
            .put("original_valid_until_unix_ms", original.validUntilUnixMs)
            .put("observation_deadline_elapsed_ms", until).put("business_requests_added", 0)
            .put("probes_added", 0).put("confirmations_added", 0).put("completed", false)
        report.put("${label}_lease_renewal", proof)
        checkpoint(file, report, "${label}_original_execution_deadline_frozen_before_observation")
        var previous = original
        var lastUnix = beganUnix
        while (true) {
            check(!Thread.currentThread().isInterrupted && SystemClock.elapsedRealtime() < until) {
                "original lease observation budget exhausted; no new business or renewed wait"
            }
            guard()
            val current = sameScopedAuthority(previous, readCurrent())
            previous = current
            val nowElapsed = SystemClock.elapsedRealtime(); val nowUnix = System.currentTimeMillis()
            check(nowElapsed < until && nowUnix >= lastUnix)
            lastUnix = nowUnix
            if (nowElapsed >= earliestElapsed && nowUnix >= original.validUntilUnixMs &&
                current.validUntilUnixMs > original.validUntilUnixMs) {
                guard()
                proof.put("current_status_base64", encoded(current.toByteArray())).put("observed_unix_ms", nowUnix)
                    .put("observed_elapsed_ms", nowElapsed).put("completed", true)
                checkpoint(file, report, "${label}_original_execution_expired_current_replacement_observed")
                return current
            }
            SystemClock.sleep(minOf(200L, until - nowElapsed))
        }
    }
    internal fun awaitSource(host: ProductionControlV1ConnectedTestClient, profile: String, artifact: String, absoluteDeadline: Long = Long.MAX_VALUE): RouteAuthoritySource {
        val until = minOf(absoluteDeadline, SystemClock.elapsedRealtime() + 30_000)
        do {
            check(SystemClock.elapsedRealtime() < until && !Thread.currentThread().isInterrupted)
            val m = host.tunnelStatus().runtime.monitor
            if (m.hasRouteAuthoritySource()) m.routeAuthoritySource.let { if (it.profileId == profile && it.artifactSha256 == "sha256:$artifact" && it.ownerEpoch.matches(Regex("rm1:[0-9a-f]{32}:[1-9][0-9]*"))) return it }
            SystemClock.sleep(100)
        } while (SystemClock.elapsedRealtime() < until)
        error("actual native route authority unavailable")
    }
    internal fun running(host: ProductionControlV1ConnectedTestClient, profile: String, absoluteDeadline: Long = Long.MAX_VALUE): TunnelStatusResponse {
        val until = minOf(absoluteDeadline, SystemClock.elapsedRealtime() + 120_000)
        do { check(SystemClock.elapsedRealtime() < until && !Thread.currentThread().isInterrupted)
            val s = host.tunnelStatus(); if (s.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING && s.lifecycle.profileId == profile &&
                s.lifecycle.artifactApply.state == TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_APPLIED && s.runtime.hostRuntimeActive && s.runtime.ingressActive && s.runtime.controlEndpointActive) return s
            SystemClock.sleep(100)
        } while (SystemClock.elapsedRealtime() < until)
        error("owned VPN did not reach actual applied RUNNING")
    }
    internal fun stopped(host: ProductionControlV1ConnectedTestClient, requireResources: Boolean = false, absoluteDeadline: Long = Long.MAX_VALUE) {
        val until = minOf(absoluteDeadline, SystemClock.elapsedRealtime() + 120_000)
        do {
            check(SystemClock.elapsedRealtime() < until && !Thread.currentThread().isInterrupted)
            val s = host.tunnelStatus()
            val resourcesSettled = !requireResources || runCatching {
                val worker = AndroidNetpilotTunnelNativeWorker.state()
                val publicWorker = AndroidScopedPublicResponseProbe().workerStatus()
                AndroidVpnProcessController.activeService == null &&
                    AndroidVpnProcessController.dataPlaneEvidenceBundle()?.resources == null &&
                    AndroidVpnProcessController.nativeRuntimeResourceEvidence() == null &&
                    !worker.operationActive && worker.acceptedOperationCount.toLong() == 0L && !worker.restartRequired &&
                    !publicWorker.busy && (!publicWorker.started || publicWorker.terminated == true)
            }.getOrDefault(false)
            if (s.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED && !s.runtime.hostRuntimeActive &&
                !s.runtime.ingressActive && !s.runtime.controlEndpointActive && resourcesSettled) return
            SystemClock.sleep(100)
        } while (SystemClock.elapsedRealtime() < until)
        error("owned production Stop did not release actual runtime")
    }
    internal fun catalog(core: CoreControlV1ConnectedTestClient) = core.listProfiles(ListProfilesRequest.newBuilder().setPageSize(256).build()).also { check(it.nextPageToken.isEmpty()) }
    internal fun protectedProfiles(host: ProductionControlV1ConnectedTestClient, core: CoreControlV1ConnectedTestClient, runtime: TypedRuntimeTestClient,
        grants: EnhancementGrantLifecycleConnectedTestClient, catalog: ListProfilesResponse): JSONObject = JSONObject().apply {
        catalog.profilesList.forEach { profile ->
            val config = runtime.runtimeConfig(profile.id)
            val lifecycle = core.execute(core.readEnvelope(ExecuteRequest.newBuilder().setGetProfileLifecycle(GetProfileLifecycleRequest.newBuilder().setProfileId(profile.id)).build())).getProfileLifecycle
            val slots = JSONObject()
            grants.readGrants(profile.id).slotsList.forEach { slots.put(it.record.recordId, JSONObject().put("record_sha256", sha256(it.record.toByteArray()))
                .put("slot_sha256", sha256(it.toBuilder().clearSlotRevision().build().toByteArray())).put("state", it.desiredState).put("reason", it.reason)) }
            put(profile.id, JSONObject().put("content_sha256", profile.contentSha256).put("catalog_summary_sha256", sha256(profile.toByteArray()))
                .put("updated_unix_seconds", profile.updatedUnixSeconds).put("imported_unix_seconds", profile.importedUnixSeconds)
                .put("configuration_revision", config.configurationRevision).put("policy_sha256", sha256(config.routingPolicy.toByteArray()))
                .put("rules_sha256", sha256(RuntimeConfigResponse.newBuilder().addAllRuleOverlays(config.ruleOverlaysList).build().toByteArray()))
                .put("lifecycle_sha256", sha256(lifecycle.toBuilder().clearConfigurationRevision().clearRepairStateRevision().build().toByteArray()))
                .put("app_scope_sha256", sha256(host.appVpnScope(profile.id).scope.toByteArray())).put("grants", slots))
        }
    }
    internal fun documents(context: Context) = JSONObject().apply { for (path in listOf("netpilot-rule-drafts/documents.pb", "netpilot-target-intent/intent.pb")) {
        val f = File(context.noBackupFilesDir, path); put(path, if (f.exists()) sha256(f.readBytes()) else "absent") } }
    private fun revoke(profile: String, read: ReadEnhancementGrantsResponse, slot: EnhancementGrantSlot) = ExecuteRequest.newBuilder().setRevokeEnhancementGrant(
        RevokeEnhancementGrantRequest.newBuilder().setProfileId(profile).setRecordId(slot.record.recordId).setExpectedRecordRevision(slot.record.revision)
            .setExpectedRecordSha256(slot.record.identitySha256).setExpectedSlotRevision(slot.slotRevision).setExpectedCollectionRevision(read.collectionRevision)).build()
    internal fun fixtureYAML(run: String, port: Int, address: String, controlled: AndroidScopedControlledOrigin? = null,
        domain: String = controlled?.endpoint("gamma")?.host ?: HOST) = """
        mode: rule
        log-level: info
        ipv6: false
        allow-lan: false
        sniffer:
          enable: false
        dns:
          enable: true
          ipv6: false
          enhanced-mode: fake-ip
          fake-ip-range: 198.18.0.1/16
          nameserver: [${controlled?.peer?.dns?.let { "udp://${it.first}:${it.second}" } ?: "223.5.5.5, 119.29.29.29"}]
        proxies:
          - name: $NODE
            type: http
            server: 127.0.0.1
            port: $port
            headers:
              X-Netpilot-Test-Run: $run
        rules:
          - IP-CIDR,$address/32,$NODE,no-resolve
          - DOMAIN,$domain,$NODE
          - MATCH,REJECT
    """.trimIndent().let { yaml ->
        if (controlled == null) yaml else yaml.replace("  - IP-CIDR,$address/32,$NODE,no-resolve\n", "")
            .replace("  - MATCH,REJECT", "  - IP-CIDR,$address/32,$NODE,no-resolve\n  - MATCH,REJECT")
    }

    /** Transport capture around the existing real production bindings, not a second authority. */
    internal class Wire(context: Context, private val file: File, private val report: JSONObject, cacheClearOperations: Boolean = false,
        var absoluteDeadline: Long = Long.MAX_VALUE, boundaryOperations: Boolean = false, private val dnsOperations: Boolean = false,
        private val retainedCoreMutation: ScopedDownloadCoreMutationRetention? = null) {
        private val failure = AtomicReference<Throwable?>()
        private val bindings: AndroidControlV1ProductionBindings
        init {
            val app = context.applicationContext
            val state = AndroidNetpilotPlatformStateProcessRuntime.acquire(app)
            val router = AndroidAdaptiveRoutingEffectRouter(state.repository, checkNotNull(state.coreExecutableArtifactSnapshot),
                AndroidCoreRuntimeCommitStager(state.repository, state.outboxScheduler), AndroidProductionRoutePlanSnapshotRefreshPort)
            bindings = AndroidControlV1ProductionBindings(
                notificationPermissionStatus = { error("public experiment cannot alter notification authority") },
                uiTelemetrySink = object : UiTelemetrySink {
                    override fun submitHeartbeat(request: UiHeartbeatRequest): UiTelemetryReceipt = error("no UI telemetry")
                    override fun submitSessionEnd(request: UiSessionEndRequest): UiTelemetryReceipt = error("no UI telemetry")
                },
                coreRuntimeOperations = AndroidCoreControlV1RuntimeOperations(
                    ensureCoreInitialized = { AndroidNetpilotCoreRuntime.ensureInitialized(app) }, executeCoreControlV1 = Netpilot::executeCoreControlV1,
                    currentTargetEvidenceNetwork = { AndroidRoutingNetworkContextAuthority.snapshot()?.toProto() },
                    onCommittedRuntimeMutation = { commit -> try { router.route(commit) } catch (e: Throwable) { failure.set(e); throw e } }),
                dnsRecoveryOperations = if (dnsOperations) AndroidProductionDNSRecoveryOperations else null,
                targetOperationIntents = if (retainedCoreMutation != null) AndroidTargetOperationIntentStore(
                    File(app.noBackupFilesDir, "netpilot-target-intent/intent.pb")) else null,
                platformState = state.providerBoundary.controlV1PlatformStateBundle(runtimeTunnelStatus = AndroidVpnProcessController::runtimeSnapshot,
                    nativeRuntimeConfirmed = AndroidVpnProcessController::hasRuntimeSession),
                hostInfo = AndroidControlV1HostInfo("Android scoped public acceptance", "production-gomobile", AndroidRuntimeDiagnosticsCollector.DIAGNOSTIC_SCHEMA_VERSION),
                unexpectedFailureReporter = failure::set)
            val operations = setOf(
                Operation.OPERATION_PUT_PROFILE_CONTENT, Operation.OPERATION_SAVE_PROFILE,
                Operation.OPERATION_DELETE_PROFILE, Operation.OPERATION_UPDATE_APP_VPN_SCOPE,
                Operation.OPERATION_START_TUNNEL, Operation.OPERATION_STOP_TUNNEL,
                Operation.OPERATION_GET_TUNNEL_STATUS, Operation.OPERATION_QUERY_HOST_COMMAND,
                Operation.OPERATION_READ_ENHANCEMENT_GRANT_CHOICES, Operation.OPERATION_PREVIEW_ENHANCEMENT_GRANT,
                Operation.OPERATION_CONFIRM_ENHANCEMENT_GRANT, Operation.OPERATION_REVOKE_ENHANCEMENT_GRANT,
                Operation.OPERATION_READ_RUNTIME_TARGET_EVIDENCE,
            ) + (if (retainedCoreMutation != null) setOf(Operation.OPERATION_LIST_PROFILES,
                Operation.OPERATION_GET_RUNTIME_CONFIG, Operation.OPERATION_GET_PROFILE_LIFECYCLE,
                Operation.OPERATION_READ_ENHANCEMENT_GRANTS, Operation.OPERATION_GET_APP_VPN_SCOPE,
                Operation.OPERATION_LOAD_UI_PREFERENCES, Operation.OPERATION_TARGET_OPERATION_INTENT) else emptySet()) +
                (if (cacheClearOperations) setOf(Operation.OPERATION_CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE,
                Operation.OPERATION_RESTORE_RUNTIME_ENHANCEMENT_TARGET_CACHE) else emptySet()) +
                (if (boundaryOperations) setOf(Operation.OPERATION_UPSERT_RULE_OVERLAY) else emptySet()) +
                (if (dnsOperations) setOf(Operation.OPERATION_READ_RUNTIME_DNS_EVIDENCE, Operation.OPERATION_RECOVER_RUNTIME_DNS) else emptySet())
            val negotiated = exchange("production_channel_negotiate", envelope().setNegotiate(
                NegotiateRequest.newBuilder().addSupportedProtocolVersions(AndroidControlV1Dispatcher.PROTOCOL_VERSION)
                    .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT).setClientName("android-scoped-public-functional")
                    .setClientVersion("1").setPlatform(Platform.PLATFORM_ANDROID).addAllRequestedOperations(operations),
            ).build()).negotiate
            check(negotiated.selectedProtocolVersion == AndroidControlV1Dispatcher.PROTOCOL_VERSION &&
                negotiated.schemaFingerprint == SchemaMetadata.SCHEMA_FINGERPRINT &&
                negotiated.operationsList.map { it.operation }.toSet() == operations &&
                negotiated.operationsCount == operations.size && negotiated.operationsList.all { it.enabled })
        }
        fun read(label: String, command: ExecuteRequest): ExecuteResponse {
            if (command.hasRecoverRuntimeDns()) require(dnsOperations && command.recoverRuntimeDns.hasQuery()) {
                "instrumentation DNS transport is original-ticket query only; ordinary Flutter owns Begin"
            }
            return exchange(label, envelope().setExecute(command).build()).execute
        }
        fun replayConfirm(label: String, original: RequestEnvelope): ExecuteResponse {
            require(original.hasMutationRef() && original.hasExecute() &&
                original.execute.operationCase == ExecuteRequest.OperationCase.CONFIRM_ENHANCEMENT_GRANT &&
                original.mutationRef.operation == Operation.OPERATION_CONFIRM_ENHANCEMENT_GRANT)
            return exchange(label, envelope().setExecute(original.execute).setMutationRef(original.mutationRef).build()).execute
        }
        // Re-read only an explicitly rejected read-only pair after an actual
        // same-lineage version advance, with the original selection/source frozen.
        // CORE/CONFLICT does not identify which guard changed. This is not a
        // mutation retry: Confirm and all business requests remain outside.
        fun readRuleReviewWithConflicts(choicesLabel: String, reviewLabel: String, deadlineElapsed: Long,
            rule: EnhancementGrantRuleChoice, intent: EnhancementGrantPermissionIntent, beforeRead: () -> Unit,
            choicesRequest: () -> ReadEnhancementGrantChoicesRequest): Pair<ReadEnhancementGrantChoicesResponse, EnhancementGrantReview> {
            val until = minOf(deadlineElapsed, absoluteDeadline, SystemClock.elapsedRealtime() + 8_000L)
            var frozenRequest: ReadEnhancementGrantChoicesRequest? = null
            var frozenCatalog: String? = null
            var rejectedVersion: StateVersion? = null
            repeat(4) { attempt ->
                check(SystemClock.elapsedRealtime() < until)
                beforeRead() // Same original profile/source/network/lease and business deadline.
                val request = choicesRequest()
                require(request.kind == EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_RULE && request.offset == 0 && request.limit == 32)
                val stable = request.toBuilder().clearExpectedStateVersion().build()
                if (frozenRequest == null) frozenRequest = stable else check(stable == frozenRequest) { "read-only review source/configuration changed" }
                rejectedVersion?.let { previous ->
                    check(request.expectedStateVersion.lineage == previous.lineage && request.expectedStateVersion.generation > previous.generation) {
                        "CORE_CONFLICT without actual same-source StateVersion advance; preserve failure, no Preview or Confirm retried"
                    }
                }
                fun label(base: String) = if (attempt == 0) base else "${base}_read_retry_$attempt"
                fun deadline(): Long {
                    val remaining = until - SystemClock.elapsedRealtime(); check(remaining > 0)
                    return System.currentTimeMillis() + remaining
                }
                val choices = readChoicesWithStateConflict(label(choicesLabel), ExecuteRequest.newBuilder()
                    .setReadEnhancementGrantChoices(request).build(), deadline())?.readEnhancementGrantChoices
                if (choices != null) {
                    check(choices.profileId == request.profileId && choices.configurationRevision == request.expectedConfigurationRevision &&
                        choices.nextOffset == choices.totalChoices && choices.rulesList.single { it.ruleFingerprint == rule.ruleFingerprint } == rule)
                    if (frozenCatalog == null) frozenCatalog = choices.catalogIdentitySha256
                    else check(choices.catalogIdentitySha256 == frozenCatalog) { "read-only review catalog changed" }
                    rejectedVersion = choices.sourceStateVersion
                    val preview = readGrantReviewWithConflict(label(reviewLabel), ExecuteRequest.newBuilder().setPreviewEnhancementGrant(
                        PreviewEnhancementGrantRequest.newBuilder().setProfileId(request.profileId).setExpectedStateVersion(choices.sourceStateVersion)
                            .setExpectedConfigurationRevision(request.expectedConfigurationRevision).setCatalogIdentitySha256(choices.catalogIdentitySha256)
                            .setRule(EnhancementGrantRuleReference.newBuilder().setBindingOrdinal(rule.bindingOrdinal)).setPermissions(intent)).build(), deadline())
                    if (preview != null) {
                        check(SystemClock.elapsedRealtime() < until)
                        return Pair(choices, preview.previewEnhancementGrant.review)
                    }
                } else rejectedVersion = request.expectedStateVersion
                report.put("${reviewLabel}_read_only_core_conflicts", report.optInt("${reviewLabel}_read_only_core_conflicts") + 1)
                    .put("${reviewLabel}_conflict_cause", "CORE_CONFLICT_guard_not_identified")
                checkpoint(file, report, "${reviewLabel}_bounded_read_only_conflict_retained")
                if (attempt < 3) {
                    val remaining = until - SystemClock.elapsedRealtime(); check(remaining > 0)
                    SystemClock.sleep(minOf(25L, remaining))
                }
            }
            error("read-only grant choices/review remained in conflict within original bounded read budget; no Confirm retried")
        }
        private fun readGrantReviewWithConflict(label: String, command: ExecuteRequest, deadline: Long): ExecuteResponse? {
            require(command.operationCase == ExecuteRequest.OperationCase.PREVIEW_ENHANCEMENT_GRANT)
            val response = exchange(label, envelope().setDeadlineUnixMs(deadline).setExecute(command).build(), allowPreviewConflict = true)
            return if (response.hasError()) null else response.execute
        }
        fun readChoicesWithStateConflict(label: String, command: ExecuteRequest, deadline: Long): ExecuteResponse? {
            require(command.operationCase == ExecuteRequest.OperationCase.READ_ENHANCEMENT_GRANT_CHOICES)
            val response = exchange(label, envelope().setDeadlineUnixMs(deadline).setExecute(command).build(), allowChoiceStateConflict = true)
            return if (response.hasError()) null else response.execute
        }
        fun mutate(label: String, command: ExecuteRequest, op: Operation, lease: ProfileContentLease? = null): ExecuteResponse {
            require(command.operationCase.coreRuntimeOperation() == op)
            val now = System.currentTimeMillis(); val until = now + 86_400_000
            val canonical = AndroidControlV1MutationCanonicalizer.canonicalize(command)
            val request = envelope().setExecute(command).setMutationRef(MutationRef.newBuilder().setLogicalId("m1:$now:$until:${nonce()}")
                .setOperation(op).setCreatedUnixMs(now).setExpiresUnixMs(until).setPayloadFingerprint(canonical.fingerprint))
            lease?.let(request::setProfileContentLease)
            val envelope = request.build()
            retainedCoreMutation?.beforeDispatch(envelope.mutationRef)
            val response = exchange(label, envelope).execute
            val receipt = when (op) {
                Operation.OPERATION_SAVE_PROFILE -> response.saveProfile.mutation
                Operation.OPERATION_DELETE_PROFILE -> response.deleteProfile.mutation
                Operation.OPERATION_UPDATE_APP_VPN_SCOPE -> response.updateAppVpnScope.mutation
                Operation.OPERATION_UPSERT_RULE_OVERLAY -> response.upsertRuleOverlay.mutation
                Operation.OPERATION_CONFIRM_ENHANCEMENT_GRANT -> response.confirmEnhancementGrant.mutation
                Operation.OPERATION_REVOKE_ENHANCEMENT_GRANT -> response.revokeEnhancementGrant.mutation
                Operation.OPERATION_CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE -> response.clearRuntimeEnhancementTargetCache.mutation
                Operation.OPERATION_RESTORE_RUNTIME_ENHANCEMENT_TARGET_CACHE -> response.restoreRuntimeEnhancementTargetCache.mutation
                else -> error("unowned experiment mutation")
            }
            check(receipt.hasRef() && receipt.ref == envelope.mutationRef && receipt.state == MutationState.MUTATION_STATE_COMMITTED)
            retainedCoreMutation?.committed(receipt)
            return response
        }
        fun saveFixture(name: String, yaml: String): String {
            val body = yaml.toByteArray(Charsets.UTF_8); check(body.size in 1..48 * 1024)
            val now = System.currentTimeMillis()
            val lease = ProfileContentLease.newBuilder().setOpaqueToken("pc1:$now:${now + 1_800_000}:${nonce()}")
                .setCreatedUnixMs(now).setExpiresUnixMs(now + 1_800_000)
                .setDescriptor(ProfileContentDescriptor.newBuilder().setContentSizeBytes(body.size.toLong()).setContentSha256("sha256:" + sha256(body))).build()
            fun put(label: String, p: PutProfileContentRequest) = read(label, ExecuteRequest.newBuilder().setPutProfileContent(p).build()).putProfileContent
            var primaryFailure: Throwable? = null
            try {
                check(put("owned_content_begin", PutProfileContentRequest.newBuilder().setBegin(BeginPutProfileContentRequest.newBuilder().setLease(lease)).build()).lease == lease)
                check(put("owned_content_append", PutProfileContentRequest.newBuilder().setAppend(AppendPutProfileContentRequest.newBuilder().setLease(lease)
                    .setOffsetBytes(0).setChunk(ByteString.copyFrom(body)).setChunkSha256("sha256:" + sha256(body))).build()).bytesReceived == body.size.toLong())
                check(put("owned_content_finalize", PutProfileContentRequest.newBuilder().setFinalize(FinalizePutProfileContentRequest.newBuilder().setLease(lease)).build()).state == PutProfileContentState.PUT_PROFILE_CONTENT_STATE_COMPLETE)
                return mutate("owned_fixture_SAVE", ExecuteRequest.newBuilder().setSaveProfile(SaveProfileRequest.newBuilder().setSourceName(name).setContentDescriptor(lease.descriptor)
                    .setInitialRoutingPolicy(InitialRoutingPolicySelection.newBuilder().setBuiltIn(SelectBuiltInPolicyCommand.newBuilder()
                        .setRef(BuiltInPolicyRef.newBuilder().setId("smart-balanced-v1").setVersion(2)).setExpectedProfileContentSha256(lease.descriptor.contentSha256)))).build(),
                    Operation.OPERATION_SAVE_PROFILE, lease).saveProfile.profileId
            } catch (error: Throwable) {
                primaryFailure = error
                throw error
            } finally {
                body.fill(0)
                val release = runCatching {
                    retainedCoreMutation?.beforeLeaseRelease()
                    put("owned_content_release", PutProfileContentRequest.newBuilder().setRelease(ReleasePutProfileContentRequest.newBuilder().setLease(lease)).build())
                }
                release.exceptionOrNull()?.let { if (primaryFailure != null) primaryFailure.addSuppressed(it) else throw it }
            }
        }
        fun start(profile: String, smart: Boolean) {
            val status = read("pre_START_status", ExecuteRequest.newBuilder().setGetTunnelStatus(TunnelStatusRequest.getDefaultInstance()).build()).getTunnelStatus
            startOwnedAtStatus(profile, smart, status)
        }
        fun startOwnedAtStatus(profile: String, smart: Boolean, status: TunnelStatusResponse,
            expectedRoutingPolicySHA256: String? = null, beforeDispatch: ((MutationRef) -> Unit)? = null): HostCommandReceipt {
            check(status.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED)
            val expectation = TunnelSessionExpectation.newBuilder().apply {
                if (status.lifecycle.session.hasSession()) setSession(status.lifecycle.session.session) else setAbsent(true)
            }
            val start = StartTunnelRequest.newBuilder().setProfileId(profile).setSmartRouting(smart)
                .setExpectedTunnel(expectation).setExpectedHostStateVersion(status.lifecycle.hostStateVersion)
            expectedRoutingPolicySHA256?.let { check(Regex("sha256:[0-9a-f]{64}").matches(it)); start.setExpectedRoutingPolicySha256(it) }
            val command = ExecuteRequest.newBuilder().setStartTunnel(start).build()
            return settleHost(hostMutation("owned_START", command, Operation.OPERATION_START_TUNNEL, beforeDispatch).execute.startTunnel.command)
        }
        fun stop(status: TunnelStatusResponse) {
            stopOwnedAtStatus(status)
        }
        fun stopOwnedAtStatus(status: TunnelStatusResponse, beforeDispatch: ((MutationRef) -> Unit)? = null): HostCommandReceipt {
            val command = ExecuteRequest.newBuilder().setStopTunnel(StopTunnelRequest.newBuilder().setExpectedTunnel(status.lifecycle.session.session)
                .setExpectedHostStateVersion(status.lifecycle.hostStateVersion).setReason(TunnelStopReason.TUNNEL_STOP_REASON_USER)).build()
            return settleHost(hostMutation("owned_STOP", command, Operation.OPERATION_STOP_TUNNEL, beforeDispatch).execute.stopTunnel.command)
        }
        private fun hostMutation(label: String, command: ExecuteRequest, op: Operation,
            beforeDispatch: ((MutationRef) -> Unit)? = null): ResponseEnvelope {
            val now = System.currentTimeMillis(); val until = now + 86_400_000
            val canonical = AndroidControlV1HostCommandCanonicalizer.canonicalize(command)
            val request = envelope().setExecute(command).setMutationRef(MutationRef.newBuilder().setLogicalId("m1:$now:$until:${nonce()}")
                .setOperation(op).setCreatedUnixMs(now).setExpiresUnixMs(until).setPayloadFingerprint(canonical.fingerprint)).build()
            beforeDispatch?.invoke(request.mutationRef)
            return exchange(label, request)
        }
        private fun settleHost(initial: HostCommandReceipt): HostCommandReceipt {
            check(initial.hasRef())
            val deadline = minOf(absoluteDeadline, SystemClock.elapsedRealtime() + 120_000)
            var receipt = initial
            while (receipt.phase != HostCommandPhase.HOST_COMMAND_PHASE_SETTLED) {
                check(SystemClock.elapsedRealtime() < deadline && receipt.ref == initial.ref)
                SystemClock.sleep(200)
                receipt = read("owned_host_command_read", ExecuteRequest.newBuilder().setQueryHostCommand(QueryHostCommandRequest.newBuilder().setRef(initial.ref)).build()).queryHostCommand.command
            }
            check(receipt.ref == initial.ref && receipt.state == MutationState.MUTATION_STATE_COMMITTED && !receipt.hasTerminalError())
            return receipt
        }
        private fun envelope(): RequestEnvelope.Builder {
            val remaining = minOf(10_000L, absoluteDeadline-SystemClock.elapsedRealtime())
            check(remaining > 0 && !Thread.currentThread().isInterrupted) { "absolute owned exchange budget exhausted" }
            return RequestEnvelope.newBuilder().setProtocolVersion(AndroidControlV1Dispatcher.PROTOCOL_VERSION)
                .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT).setRequestId("scoped-public:${nonce()}")
                .setDeadlineUnixMs(System.currentTimeMillis()+remaining)
        }
        private fun exchange(label: String, request: RequestEnvelope, allowChoiceStateConflict: Boolean = false, allowPreviewConflict: Boolean = false): ResponseEnvelope {
            val left = minOf(10_000L, absoluteDeadline-SystemClock.elapsedRealtime())
            check(left > 0 && !Thread.currentThread().isInterrupted) { "absolute owned exchange budget exhausted" }
            val bounded = request.toBuilder().setDeadlineUnixMs(minOf(request.deadlineUnixMs, System.currentTimeMillis()+left)).build()
            val row = JSONObject().put("label", label).put("request_base64", encoded(bounded.toByteArray()))
            report.getJSONArray("exchanges").put(row); checkpoint(file, report, "${label}_send_pending")
            failure.set(null)
            val response = ResponseEnvelope.parseFrom(bindings.dispatcher.exchange(bounded.toByteArray()))
            row.put("response_base64", encoded(response.toByteArray())); checkpoint(file, report, "${label}_response_retained")
            val observedReadOnlyConflict = request.hasExecute() && !request.hasMutationRef() &&
                (allowChoiceStateConflict && request.execute.operationCase == ExecuteRequest.OperationCase.READ_ENHANCEMENT_GRANT_CHOICES ||
                    allowPreviewConflict && request.execute.operationCase == ExecuteRequest.OperationCase.PREVIEW_ENHANCEMENT_GRANT) &&
                response.hasError() && response.error.code == ErrorCode.ERROR_CODE_CONFLICT && response.error.origin == ErrorOrigin.ERROR_ORIGIN_CORE
            check(response.hasProtocolVersion() && response.protocolVersion == request.protocolVersion && response.hasSchemaFingerprint() &&
                response.schemaFingerprint == request.schemaFingerprint && response.hasRequestId() && response.requestId == request.requestId &&
                response.hasCompletedUnixMs() && response.completedUnixMs > 0 && (observedReadOnlyConflict || !response.hasError() &&
                (if (request.hasNegotiate()) response.hasNegotiate() else response.hasExecute() && response.execute.resultCase.number == request.execute.operationCase.number))) {
                "production scoped-public exchange rejected or lost correlation: ${response.error.code}/${response.error.origin}"
            }
            failure.getAndSet(null)?.let { throw AssertionError("production effect failure", it) }
            return response
        }
    }

    internal companion object {
        const val HOST = "www.baidu.com"
        const val NODE = "OwnedPublicRejectProxy"
        const val MAX_REPORT = 4 * 1024 * 1024
        val HASH = Regex("[0-9a-f]{64}")
        fun nonce() = UUID.randomUUID().toString().replace("-", "")
        fun encoded(bytes: ByteArray) = Base64.encodeToString(bytes, Base64.NO_WRAP)
        fun sha256(bytes: ByteArray) = MessageDigest.getInstance("SHA-256").digest(bytes).joinToString("") { "%02x".format(it.toInt() and 255) }
        fun preferenceHash(p: UiPreferences) = sha256(p.toBuilder().clearGeneration().build().toByteArray())
        fun fileSHA256(file: File): String = file.inputStream().buffered().use { input ->
            val hash = MessageDigest.getInstance("SHA-256"); val buffer = ByteArray(64 * 1024)
            while (true) { val size = input.read(buffer); if (size < 0) break; hash.update(buffer, 0, size) }
            hash.digest().joinToString("") { "%02x".format(it.toInt() and 255) }
        }
        fun runID(args: Bundle) = args.getString("netpilotScopedPublicLearningRunId").orEmpty().also { require(it.matches(Regex("[0-9a-f]{16}"))) }
        fun checkpointFile(context: Context, run: String): File {
            val directory = File(context.noBackupFilesDir, "scoped-public-learning/$run").canonicalFile
            check(directory.parentFile?.parentFile == context.noBackupFilesDir.canonicalFile)
            check(directory.isDirectory || directory.mkdirs()); return File(directory, "checkpoint.json")
        }
        fun checkpointExists(f: File) = f.exists() || File(f.path + ".bak").exists() || File(f.path + ".new").exists()
        fun checkpoint(file: File, report: JSONObject, stage: String) {
            report.put("checkpoint", stage).put("updated_unix_ms", System.currentTimeMillis())
            val bytes = report.toString(2).toByteArray(Charsets.UTF_8); check(bytes.size <= MAX_REPORT)
            val atomic = AtomicFile(file); val stream = atomic.startWrite()
            try { stream.write(bytes); atomic.finishWrite(stream) } catch (e: Throwable) { atomic.failWrite(stream); throw e }
            InstrumentationRegistry.getInstrumentation().sendStatus(2, Bundle().apply {
                putString("netpilot_scoped_public_checkpoint", "scoped-public-learning/${report.getString("run_id")}/checkpoint.json")
                putString("netpilot_scoped_public_stage", stage); putString("netpilot_scoped_public_cleanup", report.getString("cleanup"))
                putBoolean("netpilot_scoped_public_experiment_passed", report.getBoolean("experiment_passed"))
            })
        }
    }
}
