package app.netpilot.android

import android.content.Context
import android.net.VpnService
import android.os.Bundle
import android.os.SystemClock
import android.util.AtomicFile
import android.util.Base64
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import app.netpilot.contract.v1.*
import io.nekohasekai.mihomo.Mihomo
import io.nekohasekai.netpilot.Netpilot
import java.io.File
import java.net.InetAddress
import java.net.ServerSocket
import java.net.Socket
import java.util.UUID
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicReference
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assume.assumeTrue
import org.junit.Test
import org.junit.runner.RunWith

/** Production OP226 acceptance, separate from automatic learning and Flutter UI acceptance. */
@RunWith(AndroidJUnit4::class)
class AndroidManualTargetVerificationInstrumentedTest {
    @Test
    fun publicTargetChecksAndCancellationUseProductionHostContext() {
        val args = InstrumentationRegistry.getArguments()
        assumeTrue("dedicated manual target acceptance only", args.getString("netpilotManualTargetVerification") == "true")
        val persistentScenario = args.getString("netpilotPersistentScopedAcceptance") == "true"
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val context = instrumentation.targetContext
        val lab = AndroidTargetLabFixture.load(context, args)
        check(!persistentScenario || lab.source.optString("public_fault_kind") == "tls_identity") {
            "persistent acceptance requires the explicitly selected existing TLS-failure fixture"
        }
        val public = checkNotNull(lab.publicProbe) { "manual acceptance requires the calibrated public fixture" }
        val probe = lab.source.getJSONObject("public_probe")
        val fixedAddress = if (args.getString("netpilotFixedTargetVerification") == "true") probe.getString("address") else ""
        check(VpnService.prepare(context) == null) { "VPN consent must already be granted" }
        val output = File(lab.directory, "manual-report.json")
        check(!output.exists()) { "a previous manual report must be retained before another run" }
        NetpilotRuntime.setup(context)
        AndroidNetpilotCoreRuntime.ensureInitialized(context)
        val host = ProductionControlV1ConnectedTestClient(context)
        val core = CoreControlV1ConnectedTestClient(context)
        val runtime = TypedRuntimeTestClient(context)
        val wire = ManualHostWire(context)
        val grants = EnhancementGrantLifecycleConnectedTestClient(context)
        val originalCatalog = core.listProfiles(ListProfilesRequest.newBuilder().setPageSize(256).build())
        check(originalCatalog.nextPageToken.isEmpty())
        val original = originalCatalog.profilesList.single { it.id == originalCatalog.activeProfileId }
        val originalProfiles = originalCatalog.profilesList.associate { it.id to it.contentSha256 }
        val originalConfig = runtime.runtimeConfig(original.id)
        val preferences = host.uiPreferences()
        val originalStatus = host.tunnelStatus()
        val wasRunning = originalStatus.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING
        check(wasRunning || originalStatus.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED)
        check(!wasRunning || originalStatus.lifecycle.profileId == original.id)
        val tickets = mutableListOf<RuntimeTargetVerificationTicket>()
        val attempts = JSONArray()
        val report = JSONObject().put("schema_version", 1).put("run_id", lab.runID)
            .put("fixture_sha256", lab.sourceSHA256).put("passed", false)
            .put("scope", "production_OP226_scoped_comparison_and_original_rule_cancellation; not_automatic_learning_or_Flutter_UI")
            .put("temporary_egress_and_restore_auto", "not_run_in_this_suite")
            .put("fixed_destination_ip", fixedAddress)
            .put("scoped_fixed_observed_address", public.address)
            .put("destination_resolution", "scoped_observed_fixed_address; cancellation_uses_original_rule_and_requested_plain_mode")
            .put("original_profile_id", original.id).put("original_catalog", JSONObject(originalProfiles))
            .put("original_configuration_revision", originalConfig.configurationRevision)
            .put("original_policy_sha256", originalConfig.routingPolicy.policySha256)
            .put("original_preferences_sha256", targetLabSHA256(preferences.toByteArray()))
            .put("original_was_running", wasRunning).put("attempts", attempts)
            .put("checkpoint", "baseline_before_mutation")
        write(output, report)
        var temporary: String? = null
        var stall: ManualStallProxy? = null
        var scoped: AndroidScopedManualTargetAcceptance? = null
        var failure: Throwable? = null
        try {
            stop(host)
            val cancelHost = "manual-cancel-${lab.runID}.invalid"
            val cancelProxy = ManualStallProxy(fixedAddress.ifEmpty { cancelHost }).also { stall = it }
            val cancelName = "ManualCancelProxy-${lab.runID}"
            // This is a real configured proxy transport, not a local target or an adapter
            // injected into the verifier. Its ordinary control rule also enters the catalog.
            val extra = "  - name: $cancelName\n    type: http\n    server: 127.0.0.1\n    port: ${cancelProxy.port}\n"
            val yaml = lab.yaml(isolatePublicTarget = true).replace("rules:\n", "$extra" + "rules:\n")
                .replace("  - MATCH,REJECT\n", "  - DOMAIN,$cancelHost,$cancelName\n  - MATCH,REJECT\n")
            val profile = core.saveProfile("manual-target-${lab.runID}-${UUID.randomUUID()}.yaml", yaml).profileId
            check(profile.isNotBlank() && profile !in originalProfiles)
            temporary = profile
            report.put("temporary_profile_id", profile).put("temporary_yaml_sha256", targetLabSHA256(yaml.toByteArray()))
                .put("checkpoint", "temporary_profile_saved")
            write(output, report)
            val before = runtime.runtimeConfig(profile)
            val policy = RuntimePolicyCommand.newBuilder().setEnabled(true)
                .addCandidatePaths(PathRef.newBuilder().setType(PathType.PATH_TYPE_DIRECT))
                .addCandidatePaths(PathRef.newBuilder().setType(PathType.PATH_TYPE_NODE).setName(lab.proxyName))
                .addCandidatePaths(PathRef.newBuilder().setType(PathType.PATH_TYPE_NODE).setName(cancelName))
                .setStrategy(RuntimeStrategy.RUNTIME_STRATEGY_BALANCED).setLogLevel(RuntimeLogLevel.RUNTIME_LOG_LEVEL_DEBUG)
                .setCacheTtlSeconds(300).setSuspectThreshold(100).setProbeTimeoutMs(3000)
                .setProbeExpected("auto").setBandwidthBytes(64 * 1024).build()
            host.upsertCustomRoutingPolicy(profile, UpsertCustomRoutingPolicyCommand.newBuilder()
                .setRuntimePolicy(policy).setDynamicRulesEnabled(true)
                .setExpectedProfileContentSha256("sha256:" + targetLabSHA256(yaml.toByteArray()))
                .setExpectedCurrentPolicySha256(before.routingPolicy.policySha256).build())
            val config = runtime.runtimeConfig(profile)
            check(config.adaptiveRoutingPolicy.optimizationEnabled)
            host.startTunnel(profile, preferences.smartRouting)
            val active = running(host, profile)
            val sourceOwner = checkNotNull(AndroidVpnProcessController.dataPlaneEvidenceBundle()?.resources?.declaredOwner)
            check(sourceOwner.artifact.configSHA256 == active.lifecycle.artifactApply.appliedArtifact.configSha256)
            val underlay = route()
            report.put("applied_artifact_sha256", sourceOwner.artifact.configSHA256)
                .put("configuration_revision", config.configurationRevision)
                .put("policy_sha256", config.adaptiveRoutingPolicy.canonicalPolicySha256)
                .put("underlay_network_handle", underlay.networkHandle).put("checkpoint", "temporary_running")
            write(output, report)
            val target = RuntimeTargetIdentity.newBuilder().setKind("domain").setValue(public.host).setPort(443)
                .setProtocol("tcp").setFamily("any").build()
            fun unchanged() {
                val current = host.tunnelStatus()
                check(current.lifecycle.session.session == active.lifecycle.session.session)
                check(current.lifecycle.artifactApply.appliedArtifact == active.lifecycle.artifactApply.appliedArtifact)
                check(runtime.runtimeConfig(profile).configurationRevision == config.configurationRevision)
                check(AndroidVpnProcessController.dataPlaneEvidenceBundle()?.resources?.declaredOwner == sourceOwner)
                val actual = route()
                check(actual.networkHandle == underlay.networkHandle && actual.dnsServers == underlay.dnsServers &&
                    actual.networkRevision == underlay.networkRevision && actual.physicalEpoch == underlay.physicalEpoch)
            }
            val exchanges = JSONArray(); report.put("scoped_exchanges", exchanges)
            val pending = mutableMapOf<String, JSONObject>()
            fun retain(label: String, request: RequestEnvelope, response: ResponseEnvelope?) {
                if (response == null) {
                    check(request.requestId !in pending)
                    val row = JSONObject().put("label", label).put("request_protobuf_base64", Base64.encodeToString(request.toByteArray(), Base64.NO_WRAP))
                    pending[request.requestId] = row; exchanges.put(row)
                } else checkNotNull(pending[request.requestId]).put("response_protobuf_base64", Base64.encodeToString(response.toByteArray(), Base64.NO_WRAP))
                write(output, report)
            }
            val scopedClient = AndroidScopedManualTargetAcceptance(profile, config.configurationRevision, lab.proxyName,
                host, runtime, grants, wire, ::retain, ::unchanged).also { scoped = it }
            if (persistentScenario) {
                report.put("scope", "production_scoped_persistent_original_TLS_failure_independent_consent_intent_apply_future_body_conflicts_revoke; not_TCP_failure_partial_body_manual_cancel_or_Flutter_UI")
                AndroidPersistentRepairScopedAcceptance.run(host, core, lab, profile, config.configurationRevision, report,
                    persistentPermissions = RuntimeScopedPersistentPermissionIntent.newBuilder().setWithinOriginalGroup(false)
                        .setAllowSelectedOtherRoot(true).setDirectToProxy(false).setProxyToDirect(true).build(),
                    absoluteDeadline = SystemClock.elapsedRealtime() + 120_000,
                    publish = { write(output, report) }, captureFlow = { port -> captureManualFlow(target, port) }, unchanged = ::unchanged)
                check(report.getJSONObject("persistent_scoped_acceptance").getBoolean("cleanup_passed"))
                report.put("passed", true).put("checkpoint", "scoped_persistent_owned_journey_and_cleanup_completed")
                return
            }
            fun request(label: String, requestedTarget: RuntimeTargetIdentity): Pair<RuntimeTargetVerificationBegin, JSONObject> {
                unchanged()
                val observed = awaitContext(wire, profile) { request, response -> retain("$label-context", request, response) }
                check(observed.source.artifactSha256 == "sha256:" + sourceOwner.artifact.configSHA256)
                val ticket = RuntimeTargetVerificationTicket.newBuilder().setVerificationId("mv1:${UUID.randomUUID().toString().replace("-", "")}")
                    .setSource(observed.source).setRouteSnapshotSha256(observed.routeSnapshotSha256)
                    .setRouteSnapshotGeneration(observed.routeSnapshotGeneration).build()
                tickets += ticket
                val begin = RuntimeTargetVerificationBegin.newBuilder().setTicket(ticket).setProfileId(profile).setTarget(requestedTarget)
                    .setFixedDestinationIp(fixedAddress).setUseRulePaths(true).setTimeoutMs(8000)
                    .setDeadlineUnixMs(minOf(System.currentTimeMillis() + 8000, observed.validUntilUnixMs)).build()
                val row = JSONObject().put("label", label).put("context", contextJSON(observed))
                    .put("request_protobuf_base64", Base64.encodeToString(begin.toByteArray(), Base64.NO_WRAP)).put("queries", JSONArray())
                attempts.put(row); write(output, report)
                return begin to row
            }
            fun invoke(begin: RuntimeTargetVerificationBegin, row: JSONObject): VerifyRuntimeTargetResponse {
                val result = scopedClient.execute("${row.getString("label")}-begin", VerifyRuntimeTargetRequest.newBuilder().setBegin(begin).build())
                row.put("begin", receiptJSON(result)); write(output, report)
                check(result.ticket == begin.ticket && result.disposition == "running" && result.reasonCode == "admitted")
                check(result.fixedDestinationIp == fixedAddress)
                return result
            }
            fun settle(begin: RuntimeTargetVerificationBegin, row: JSONObject): VerifyRuntimeTargetResponse {
                val end = SystemClock.elapsedRealtime() + 12_000
                do {
                    val receipt = scopedClient.execute("${row.getString("label")}-query", VerifyRuntimeTargetRequest.newBuilder().setQuery(begin.ticket).build())
                    row.getJSONArray("queries").put(receiptJSON(receipt))
                    write(output, report)
                    if (receipt.hasTarget()) check(receipt.fixedDestinationIp == begin.fixedDestinationIp)
                    if (receipt.disposition in setOf("completed", "cancelled", "rejected") && !receipt.nativeCallsPending) return receipt
                    check(receipt.disposition in setOf("running", "unknown")) { "verification lost its exact retained receipt" }
                    SystemClock.sleep(50)
                } while (SystemClock.elapsedRealtime() < end)
                error("verification did not settle within its bounded cleanup allowance")
            }

            fun originalBusiness(label: String): JSONObject {
                unchanged()
                val row = public.request(label, lab.timeoutMS, {})
                report.put(label, row); write(output, report)
                check(!row.getBoolean("success") &&
                    row.optBoolean("application_tcp_connected") && row.getString("http_request_state") == "not_started")
                unchanged()
                return row
            }
            val originalFailure = originalBusiness("ungranted_original_business_failure")
            val grantReviewStartedAtUnixMs = System.currentTimeMillis()
            check(originalFailure.getLong("ended_unix_ms") <= grantReviewStartedAtUnixMs)
            val grantDeadline = SystemClock.elapsedRealtime() + 30_000
            val granted = scopedClient.confirmRuleGrant(target, "manual-exact-RULE", grantDeadline)
            val grantInstalledAtUnixMs = System.currentTimeMillis()
            report.put("setup_explicit_grant_not_UI_consent", true).put("owned_grant_record_id", granted.record.recordId)
                .put("original_business_completed_before_grant_review", true)
                .put("grant_review_started_at_unix_ms", grantReviewStartedAtUnixMs)
                .put("grant_installed_at_unix_ms", grantInstalledAtUnixMs)
            write(output, report)
            // The ordinary failure precedes consent. OP147 must still revalidate that
            // exact native original actor under the now-installed explicit grant.
            val prepared = scopedClient.prepare(target, "manual-scoped", SystemClock.elapsedRealtime() + 30_000,
                minimumObservedAtUnixMs = originalFailure.getLong("started_unix_ms") - 250)
            val source = prepared.context
            check(source.originalObservedAtUnixMs >= originalFailure.getLong("started_unix_ms") - 250 &&
                source.originalObservedAtUnixMs <= originalFailure.getLong("ended_unix_ms") + 250 &&
                source.observation.startedAtUnixMs >= originalFailure.getLong("started_unix_ms") - 250 &&
                source.observation.settledAtUnixMs <= originalFailure.getLong("ended_unix_ms") + 250 &&
                source.grant.recordId == granted.record.recordId &&
                source.originalAdapter == lab.proxyName && source.observation.dialOutcome == "failed")
            report.put("ordinary_observation_correlation", "original_pre_grant_business_window_revalidated_under_current_explicit_grant; not_application_or_scoped_attempt_ID_equality")
            val directCandidate = source.candidatesList.single { it.direction == "direct" && it.rootName == "DIRECT" }
            val contract = RuntimeTargetVerificationHTTPContract.newBuilder().setPath(public.path).setStatusCode(200)
                .setBodyLimit(probe.getInt("body_bytes")).setBodySha256(probe.getString("body_sha256")).build()
            val comparisonNotBeforeUnixMs = System.currentTimeMillis()
            check(comparisonNotBeforeUnixMs >= grantInstalledAtUnixMs)
            report.put("comparison_call_not_before_unix_ms", comparisonNotBeforeUnixMs)
            write(output, report)
            val compared = scopedClient.compare(prepared, directCandidate, contract, "public_tls_and_full_http", SystemClock.elapsedRealtime() + 12_000)
            val checks = compared.begin
            val checked = compared.receipt
            tickets += checks.ticket
            check(checked.disposition == "completed" && checked.reasonCode == "checks_finished" && !checked.nativeCallsPending)
            check(checked.target == target && checked.originalAdapter == lab.proxyName && checked.constraintClass == "scoped")
            check(checked.ruleFingerprint == source.ruleFingerprint && checked.planIdentitySha256.isEmpty())
            check(checked.resultsList.map { it.path } == listOf(source.originalCandidateReference, directCandidate.candidateReference))
            val direct = checked.resultsList.single { it.path == directCandidate.candidateReference }
            check(direct.contextValid && direct.actualAdapter == "DIRECT" && direct.actualChainList.firstOrNull() == "DIRECT")
            check(direct.layersList.any { it.name == "tls" && it.outcome == "verified" } && direct.certificateSha256.matches(Regex("[0-9a-f]{64}")))
            check(direct.layersList.any { it.name == "http" && it.outcome == "verified" } && direct.bodyComplete)
            check(direct.httpStatus == 200 && direct.bodyBytes == probe.getInt("body_bytes") && direct.bodySha256 == probe.getString("body_sha256"))
            check(direct.httpContractId == AndroidTargetVerificationCodec.httpContractID(checks))
            val originalPath = checked.resultsList.single { it.path == source.originalCandidateReference }
            check(originalPath.contextValid && originalPath.layersList.any { it.name == "adapter" && it.outcome == "failed" })
            check(originalPath.layersList.none { it.outcome == "verified" } && !originalPath.bodyComplete)
            check(checked.hasRuleExplanation() && checked.ruleExplanation.status == "available" &&
                checked.ruleExplanation.matchedFingerprint == source.ruleFingerprint && checked.ruleExplanation.matchedIndex == source.actualRuleIndex &&
                checked.ruleExplanation.originalPath == lab.proxyName)
            if (lab.source.optBoolean("rule_shadow_check", false)) check(checked.ruleExplanation.laterList.first().let {
                it.index == source.actualRuleIndex + 1 && it.path == "DIRECT" && it.predicateResult == "matches" })
            attempts.put(JSONObject().put("label", "public_tls_and_full_http").put("passed", true)
                .put("diagnostic_begin_after_explicit_grant_install", true)
                .put("request_protobuf_base64", Base64.encodeToString(checks.toByteArray(), Base64.NO_WRAP))
                .put("terminal", receiptJSON(checked)).put("tls_trust", "production_default_roots_and_target_hostname"))
            write(output, report)

            scopedClient.revokeOwnedGrants("manual-before-cancellation", SystemClock.elapsedRealtime() + 30_000)

            val (cancel, cancelRow) = request("cancel_after_real_proxy_connect", target.toBuilder().setValue(cancelHost).build())
            invoke(cancel, cancelRow)
            check(cancelProxy.awaitConnect(4000)) { "the configured cancellation proxy did not receive CONNECT" }
            cancelRow.put("proxy_connect_observed", true).put("proxy_connect_target", "${fixedAddress.ifEmpty { cancelHost }}:443")
            val cancelled = scopedClient.execute("cancel_after_real_proxy_connect-cancel", VerifyRuntimeTargetRequest.newBuilder().setCancel(cancel.ticket).build())
            cancelRow.put("cancel", receiptJSON(cancelled)); write(output, report)
            val cancelledTerminal = settle(cancel, cancelRow)
            check(cancelledTerminal.disposition == "cancelled" && cancelledTerminal.reasonCode == "cancelled" && !cancelledTerminal.nativeCallsPending)
            check(cancelProxy.awaitPeerEOF(2000)) { "native cancellation did not close the actual proxy socket" }
            cancelRow.put("proxy_peer_eof", true).put("proxy_worker_finished", true).put("passed", true)
            unchanged()
            write(output, report)

            val (preCancelled, preRow) = request("cancel_before_begin", target)
            val pre = scopedClient.execute("cancel_before_begin-cancel", VerifyRuntimeTargetRequest.newBuilder().setCancel(preCancelled.ticket).build())
            preRow.put("cancel", receiptJSON(pre)); write(output, report)
            check(pre.disposition == "cancelled" && pre.reasonCode == "cancelled_before_admission" && !pre.nativeCallsPending)
            val late = scopedClient.execute("cancel_before_begin-late-begin", VerifyRuntimeTargetRequest.newBuilder().setBegin(preCancelled).build())
            preRow.put("late_begin", receiptJSON(late))
            check(late == pre && late.resultsCount == 0 && late.dnsExchanges == 0)
            val again = scopedClient.execute("cancel_before_begin-query", VerifyRuntimeTargetRequest.newBuilder().setQuery(preCancelled.ticket).build())
            check(again == pre)
            preRow.put("query", receiptJSON(again)).put("passed", true)
            unchanged()
            report.put("passed", true).put("checkpoint", "manual_checks_and_cancellation_completed")
        } catch (caught: Throwable) {
            failure = caught
            report.put("failure_type", caught.javaClass.simpleName)
                .put("failure_causes", AndroidTargetFailureEvidence.causes(caught))
            throw caught
        } finally {
            val cleanupErrors = mutableListOf<Throwable>()
            fun cleanup(label: String, action: () -> Unit) {
                runCatching(action).onSuccess { report.put(label, true) }.onFailure { error ->
                    cleanupErrors += error; report.put(label, false).put("${label}_failure", error.javaClass.simpleName)
                }
            }
            // An uncertain cancellation is never relabelled as cleanup. Preserve each receipt;
            // stop the owned tunnel afterwards even if exact-ticket cleanup was unsuccessful.
            var verificationTicketsSettled = false
            cleanup("verification_tickets_settled") {
                val receipts = JSONArray(); report.put("cleanup_receipts", receipts)
                tickets.forEach { ticket ->
                    var value = checkNotNull(scoped).execute("manual-cleanup-ticket-cancel", VerifyRuntimeTargetRequest.newBuilder().setCancel(ticket).build())
                    val until = SystemClock.elapsedRealtime() + 10_000
                    while (value.disposition == "running" || value.disposition == "unknown") {
                        receipts.put(receiptJSON(value)); write(output, report)
                        check(SystemClock.elapsedRealtime() < until)
                        SystemClock.sleep(50)
                        value = checkNotNull(scoped).execute("manual-cleanup-ticket-query", VerifyRuntimeTargetRequest.newBuilder().setQuery(ticket).build())
                    }
                    receipts.put(receiptJSON(value))
                    check(value.disposition in setOf("completed", "cancelled", "rejected") && !value.nativeCallsPending)
                }
                check(scoped?.hasUnsettledDiagnostics != true) { "original scoped diagnostic is still unresolved" }
                verificationTicketsSettled = true
            }
            cleanup("test_proxy_closed") { stall?.close() }
            var ownedGrantsSettled = false
            cleanup("owned_grants_revoked") { scoped?.revokeOwnedGrants("manual-cleanup", SystemClock.elapsedRealtime() + 30_000); ownedGrantsSettled = true }
            var stoppedForRestore = false
            cleanup("temporary_tunnel_stopped") { stop(host); stoppedForRestore = true }
            cleanup("original_profile_restored_and_temporary_deleted") {
                check(stoppedForRestore && verificationTicketsSettled && scoped?.hasUnsettledDiagnostics != true && ownedGrantsSettled && (!persistentScenario ||
                    report.optJSONObject("persistent_scoped_acceptance")?.optBoolean("cleanup_passed", false) == true)) { "retain the fixture while physical stop or owned grant outcome is unconfirmed" }
                temporary?.let { id ->
                    check(id !in originalProfiles)
                    val now = core.listProfiles(ListProfilesRequest.newBuilder().setPageSize(256).build())
                    check(now.nextPageToken.isEmpty())
                    val summary = now.profilesList.single { it.id == id }
                    core.execute(core.mutationEnvelope(ExecuteRequest.newBuilder().setDeleteProfile(DeleteProfileRequest.newBuilder().setProfileId(id)
                        .setOwner(ProfileCatalogMutationOwner.newBuilder().setCatalogStateVersion(now.stateVersion)
                            .setCatalogActiveProfileId(now.activeProfileId).setSummary(summary))).build(), Operation.OPERATION_DELETE_PROFILE))
                }
                check(core.listProfiles().activeProfileId == original.id) { "owned deletion did not restore original selection; do not rewrite user metadata" }
            }
            cleanup("original_running_state_restored") {
                check(stoppedForRestore && verificationTicketsSettled && scoped?.hasUnsettledDiagnostics != true && ownedGrantsSettled &&
                    (!persistentScenario || report.optJSONObject("persistent_scoped_acceptance")?.optBoolean("cleanup_passed", false) == true)) {
                    "do not start another owner before original diagnostic and owned scenario cleanup is confirmed" }
                if (wasRunning || host.uiPreferences().smartRouting != preferences.smartRouting) {
                    host.startTunnel(original.id, preferences.smartRouting); running(host, original.id)
                    if (!wasRunning) stop(host)
                }
                check((host.tunnelStatus().lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING) == wasRunning)
            }
            cleanup("original_configuration_preserved") {
                val now = core.listProfiles(ListProfilesRequest.newBuilder().setPageSize(256).build())
                check(now.nextPageToken.isEmpty() && now.activeProfileId == original.id)
                check(now.profilesList.associate { it.id to it.contentSha256 } == originalProfiles)
                val restored = runtime.runtimeConfig(original.id)
                check(restored.configurationRevision == originalConfig.configurationRevision && restored.routingPolicy == originalConfig.routingPolicy)
                check(host.uiPreferences().toBuilder().clearGeneration().build() == preferences.toBuilder().clearGeneration().build())
            }
            if (cleanupErrors.isNotEmpty()) report.put("passed", false)
            write(output, report)
            instrumentation.sendStatus(2, Bundle().apply {
                putString("netpilot_manual_report_path", "targetlab/${lab.runID}/manual-report.json")
                putString("netpilot_manual_report_sha256", targetLabSHA256(output.readBytes()))
                putBoolean("netpilot_manual_target_passed", report.optBoolean("passed"))
            })
            if (cleanupErrors.isNotEmpty()) {
                val combined = failure ?: AssertionError("manual target cleanup failed; inspect retained report")
                cleanupErrors.forEach(combined::addSuppressed)
                if (failure == null) throw combined
            }
        }
    }

    private fun captureManualFlow(target: RuntimeTargetIdentity, localPort: Int): JSONObject {
        val deadline = SystemClock.elapsedRealtime() + 2_000
        do {
            val raw = Mihomo.connectionsJSON(); check(raw.toByteArray().size <= 2 * 1024 * 1024)
            val snapshot = JSONObject(raw)
            val connections = if (snapshot.isNull("connections")) JSONArray() else snapshot.getJSONArray("connections")
            val matches = (0 until connections.length()).map(connections::getJSONObject).filter {
                val metadata = it.getJSONObject("metadata")
                metadata.optString("host") == target.value && metadata.optInt("destinationPort") == target.port &&
                    metadata.optInt("sourcePort") == localPort
            }
            if (matches.isNotEmpty()) {
                check(matches.size == 1)
                val value = matches.single(); val metadata = value.getJSONObject("metadata"); val safe = JSONObject()
                metadata.keys().asSequence().filter { it.startsWith("route") || it in setOf("host", "network", "type", "sourceIP", "sourcePort", "destinationIP", "destinationPort") }
                    .forEach { safe.put(it, metadata.get(it)) }
                return JSONObject().put("id", value.getString("id")).put("start", value.getString("start"))
                    .put("chains", value.getJSONArray("chains")).put("rule", value.getString("rule")).put("metadata", safe)
                    .put("correlation", "actual_application_source_port_and_target_live_native_flow; not_scoped_attempt_ID_equality")
            }
            SystemClock.sleep(20)
        } while (SystemClock.elapsedRealtime() < deadline)
        error("application TCP socket did not match one bounded native flow")
    }

    private fun awaitContext(wire: ManualHostWire, profile: String, retain: ((RequestEnvelope, ResponseEnvelope?) -> Unit)? = null): RuntimeTargetVerificationContext {
        val until = SystemClock.elapsedRealtime() + 30_000
        do {
            val response = wire.execute(VerifyRuntimeTargetRequest.newBuilder().setContext(
                RuntimeTargetVerificationContextRequest.newBuilder().setProfileId(profile)).build(), retain)
            if (response.disposition == "ready" && response.context.validUntilUnixMs > System.currentTimeMillis() + 3000) return response.context
            SystemClock.sleep(100)
        } while (SystemClock.elapsedRealtime() < until)
        error("production monitor did not publish a usable verification context")
    }

    private fun route(): AndroidVpnPhysicalUnderlayRuntimeSnapshot {
        val bundle = checkNotNull(AndroidVpnProcessController.dataPlaneEvidenceBundle())
        check(bundle.resources?.let { it.tunOpen && !it.selfExcludedFromVpn && it.declaredOwner != null } == true)
        return checkNotNull(bundle.physicalUnderlay).also { check(it.ready && it.running && !it.cleanupPending && it.networkHandle != null) }
    }

    private fun stop(host: ProductionControlV1ConnectedTestClient) {
        if (host.tunnelStatus().lifecycle.state != TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED) host.stopTunnel()
        val until = SystemClock.elapsedRealtime() + 120_000
        do {
            val value = host.tunnelStatus()
            if (value.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED && !value.runtime.hostRuntimeActive && !value.runtime.ingressActive) return
            SystemClock.sleep(200)
        } while (SystemClock.elapsedRealtime() < until)
        error("manual acceptance tunnel stop did not converge")
    }

    private fun running(host: ProductionControlV1ConnectedTestClient, profile: String): TunnelStatusResponse {
        val until = SystemClock.elapsedRealtime() + 120_000
        do {
            val value = host.tunnelStatus()
            if (value.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING && value.lifecycle.profileId == profile &&
                value.runtime.hostRuntimeActive && value.runtime.ingressActive && value.runtime.controlEndpointActive &&
                value.lifecycle.artifactApply.state == TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_APPLIED) return value
            SystemClock.sleep(200)
        } while (SystemClock.elapsedRealtime() < until)
        error("manual acceptance tunnel start did not converge")
    }

    private fun write(file: File, report: JSONObject) {
        val bytes = report.toString(2).toByteArray()
        check(bytes.size <= 2 * 1024 * 1024)
        val atomic = AtomicFile(file)
        val stream = atomic.startWrite()
        try { stream.write(bytes); atomic.finishWrite(stream) } catch (error: Throwable) { atomic.failWrite(stream); throw error }
    }

    private fun contextJSON(value: RuntimeTargetVerificationContext) = JSONObject()
        .put("profile_id", value.profileId).put("source", JSONObject(value.source.toAndroid().json()))
        .put("route_snapshot_sha256", value.routeSnapshotSha256)
        .put("route_snapshot_generation", java.lang.Long.toUnsignedString(value.routeSnapshotGeneration))
        .put("valid_until_unix_ms", value.validUntilUnixMs)

    private fun receiptJSON(value: VerifyRuntimeTargetResponse): JSONObject = JSONObject()
        .put("verification_id", value.ticket.verificationId).put("disposition", value.disposition).put("reason_code", value.reasonCode)
        .put("native_calls_pending", value.nativeCallsPending).put("started_unix_ns", value.startedUnixNs.toString())
        .put("ended_unix_ns", value.endedUnixNs.toString()).put("manual_scope", value.manualScope)
        .put("original_adapter", value.originalAdapter).put("constraint_class", value.constraintClass)
        .put("rule_fingerprint", value.ruleFingerprint).put("plan_identity_sha256", value.planIdentitySha256)
        .put("learning_scope_identity", value.learningScopeIdentity).put("learning_scope_epoch", java.lang.Long.toUnsignedString(value.learningScopeEpoch))
        .put("target_epoch", java.lang.Long.toUnsignedString(value.targetEpoch)).put("dns_exchanges", value.dnsExchanges)
        .put("response_protobuf_base64", Base64.encodeToString(value.toByteArray(), Base64.NO_WRAP))
        .put("results", JSONArray(value.resultsList.map { row -> JSONObject()
            .put("path", row.path).put("actual_adapter", row.actualAdapter).put("actual_chain", JSONArray(row.actualChainList))
            .put("context_valid", row.contextValid).put("elapsed_ms", row.elapsedMs).put("read_bytes", row.readBytes).put("written_bytes", row.writtenBytes)
            .put("certificate_sha256", row.certificateSha256).put("http_contract_id", row.httpContractId).put("http_status", row.httpStatus)
            .put("body_complete", row.bodyComplete).put("body_bytes", row.bodyBytes).put("body_sha256", row.bodySha256)
            .put("layers", JSONArray(row.layersList.map { JSONObject().put("name", it.name).put("outcome", it.outcome).put("failure", it.failure) })) }))

    /** Production dispatcher and exact OP226 provider, with the real process authorities. */
    internal class ManualHostWire(context: Context) {
        private val state = AndroidNetpilotPlatformStateProcessRuntime.acquire(context.applicationContext)
        private val bindings = AndroidControlV1ProductionBindings(
            notificationPermissionStatus = { error("manual test must not change permissions") },
            uiTelemetrySink = object : UiTelemetrySink {
                override fun submitHeartbeat(request: UiHeartbeatRequest): UiTelemetryReceipt = error("manual test has no UI heartbeat")
                override fun submitSessionEnd(request: UiSessionEndRequest): UiTelemetryReceipt = error("manual test has no UI session")
            },
            coreRuntimeOperations = AndroidCoreControlV1RuntimeOperations(
                ensureCoreInitialized = { AndroidNetpilotCoreRuntime.ensureInitialized(context.applicationContext) },
                executeCoreControlV1 = Netpilot::executeCoreControlV1,
                onCommittedRuntimeMutation = { error("manual verification must not mutate Core configuration") }),
            targetVerificationOperations = AndroidProductionTargetVerificationOperations,
            platformState = state.providerBoundary.controlV1PlatformStateBundle(
                runtimeTunnelStatus = AndroidVpnProcessController::runtimeSnapshot,
                nativeRuntimeConfirmed = AndroidVpnProcessController::hasRuntimeSession),
            hostInfo = AndroidControlV1HostInfo("Android manual acceptance", "production-gomobile", AndroidRuntimeDiagnosticsCollector.DIAGNOSTIC_SCHEMA_VERSION))
        init {
            val response = exchange(envelope().setNegotiate(NegotiateRequest.newBuilder().addSupportedProtocolVersions(1)
                .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT).setClientName("manual-target-acceptance").setClientVersion("1")
                .setPlatform(Platform.PLATFORM_ANDROID).addRequestedOperations(Operation.OPERATION_VERIFY_RUNTIME_TARGET)).build())
            check(response.negotiate.selectedProtocolVersion == 1 && response.negotiate.schemaFingerprint == SchemaMetadata.SCHEMA_FINGERPRINT)
            check(response.negotiate.operationsList.single().let { it.operation == Operation.OPERATION_VERIFY_RUNTIME_TARGET && it.enabled })
        }
        fun execute(request: VerifyRuntimeTargetRequest, retain: ((RequestEnvelope, ResponseEnvelope?) -> Unit)? = null): VerifyRuntimeTargetResponse {
            val original = envelope().setExecute(ExecuteRequest.newBuilder().setVerifyRuntimeTarget(request)).build()
            retain?.invoke(original, null)
            val response = exchange(original) { value -> retain?.invoke(original, value) }
            check(response.hasExecute() && response.execute.hasVerifyRuntimeTarget())
            return response.execute.verifyRuntimeTarget.also { AndroidTargetVerificationCodec.validateResponse(request, it) }
        }
        private fun envelope() = RequestEnvelope.newBuilder().setProtocolVersion(1).setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
            .setRequestId("manual:${UUID.randomUUID()}").setDeadlineUnixMs(System.currentTimeMillis() + 10_000)
        private fun exchange(request: RequestEnvelope, onResponse: ((ResponseEnvelope) -> Unit)? = null): ResponseEnvelope {
            val response = ResponseEnvelope.parseFrom(bindings.dispatcher.exchange(request.toByteArray()))
            onResponse?.invoke(response)
            check(response.requestId == request.requestId && response.protocolVersion == request.protocolVersion && response.schemaFingerprint == request.schemaFingerprint)
            check(!response.hasError()) { "manual Host operation rejected: ${response.error.code}" }
            return response
        }
    }

    /** Owned loopback proxy transport for its exact configured cancellation domain on port 443. */
    private class ManualStallProxy(private val host: String) : AutoCloseable {
        // Setup can legitimately include the 120-second tunnel-start budget. The owner
        // closes this listener in finally, which also releases a blocked accept and joins it.
        private val listener = ServerSocket(0, 1, InetAddress.getByName("127.0.0.1"))
        val port: Int get() = listener.localPort
        private val peer = AtomicReference<Socket?>()
        private val connect = CountDownLatch(1)
        private val done = CountDownLatch(1)
        private val eof = AtomicBoolean(false)
        private val closing = AtomicBoolean(false)
        private val error = AtomicReference<Throwable?>()
        private val worker = Thread({
            try {
                listener.accept().use { socket ->
                    peer.set(socket)
                    // close can win between accept returning and publication of peer.
                    // Once published, either this check or close owns socket shutdown.
                    if (closing.get()) return@use
                    socket.soTimeout = 15_000
                    val input = socket.getInputStream()
                    val header = StringBuilder()
                    while (!header.endsWith("\r\n\r\n")) {
                        val next = input.read(); check(next >= 0 && header.length < 8192)
                        check(next in 9..13 || next in 32..126)
                        header.append(next.toChar())
                    }
                    check(header.startsWith("CONNECT $host:443 HTTP/1.1\r\n")) { "proxy received another target or method" }
                    val lower = header.toString().lowercase()
                    check(!lower.contains("\r\nauthorization:") && !lower.contains("\r\nproxy-authorization:") && !lower.contains("\r\ncookie:"))
                    connect.countDown()
                    // Never send CONNECT success: cancellation must close the real native dial.
                    if (input.read() == -1 && !closing.get()) eof.set(true)
                }
            } catch (caught: Throwable) { if (!closing.get()) error.set(caught) }
            finally { done.countDown() }
        }, "netpilot-manual-cancel-proxy").apply { isDaemon = true; start() }
        fun awaitConnect(timeoutMS: Long): Boolean {
            val ready = connect.await(timeoutMS, TimeUnit.MILLISECONDS)
            error.get()?.let { throw AssertionError("controlled proxy failed", it) }
            return ready
        }
        fun awaitPeerEOF(timeoutMS: Long): Boolean {
            val finished = done.await(timeoutMS, TimeUnit.MILLISECONDS)
            error.get()?.let { throw AssertionError("controlled proxy failed", it) }
            return finished && eof.get()
        }
        override fun close() {
            closing.set(true)
            listener.close(); peer.get()?.close()
            worker.join(2000)
            check(!worker.isAlive) { "controlled proxy thread failed to exit" }
        }
    }
}


/** Narrow consumer of the existing grant, OP147 and OP226 production clients. */
internal class AndroidScopedManualTargetAcceptance(
    private val profile: String,
    private val configuration: String,
    private val originalAdapter: String,
    private val host: ProductionControlV1ConnectedTestClient,
    private val runtime: TypedRuntimeTestClient,
    private val grants: EnhancementGrantLifecycleConnectedTestClient,
    private val wire: AndroidManualTargetVerificationInstrumentedTest.ManualHostWire,
    private val retain: (String, RequestEnvelope, ResponseEnvelope?) -> Unit,
    private val unchanged: () -> Unit,
) {
    data class Prepared(val reference: RuntimeTemporaryTargetScopedReference, val preview: PreviewRuntimeTemporaryTargetRouteResponse) {
        val context: RuntimeTemporaryTargetScopedContext get() = preview.scoped
    }
    data class Comparison(val begin: RuntimeTargetVerificationBegin, val receipt: VerifyRuntimeTargetResponse)
    private val ownedConfirmations = mutableListOf<Pair<RequestEnvelope, EnhancementGrantReview>>()
    private val ownedRevocations = mutableMapOf<String, RequestEnvelope>()
    private val unsettledDiagnostics = mutableMapOf<String, RuntimeTargetVerificationTicket>()
    val hasUnsettledDiagnostics: Boolean get() = unsettledDiagnostics.isNotEmpty()

    private fun budget(deadline: Long) {
        check(SystemClock.elapsedRealtime() < deadline && !Thread.currentThread().isInterrupted) { "original scoped acceptance budget exhausted" }
    }
    private fun capturedRead(label: String, command: ExecuteRequest): ExecuteResponse {
        var request: RequestEnvelope? = null
        return grants.readCaptured(command, { value -> request = value; retain(label, value, null) },
            { response, _ -> retain(label, checkNotNull(request), response) }).execute
    }
    private fun grantState(label: String) = capturedRead(label, ExecuteRequest.newBuilder().setReadEnhancementGrants(
        ReadEnhancementGrantsRequest.newBuilder().setProfileId(profile)).build()).readEnhancementGrants
    private fun choices(target: RuntimeTargetIdentity, kind: EnhancementGrantChoiceKind, label: String, deadline: Long): ReadEnhancementGrantChoicesResponse {
        do {
            budget(deadline); unchanged()
            val state = runtime.runtimeConfig(profile)
            val status = host.tunnelStatus()
            check(state.configurationRevision == configuration && status.lifecycle.profileId == profile &&
                status.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING && status.runtime.monitor.hasRouteAuthoritySource())
            val source = status.runtime.monitor.routeAuthoritySource
            check(source.profileId == profile)
            val command = ExecuteRequest.newBuilder().setReadEnhancementGrantChoices(ReadEnhancementGrantChoicesRequest.newBuilder()
                .setProfileId(profile).setExpectedStateVersion(state.stateVersion).setExpectedConfigurationRevision(configuration)
                .setExpectedArtifactSha256(source.artifactSha256).setExpectedOwnerEpoch(source.ownerEpoch)
                .setKind(kind).setLimit(128).apply { if (kind == EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_TARGET) setTarget(target) }).build()
            var original: RequestEnvelope? = null
            val response = grants.readChoicesWithStateConflict(command, deadline,
                { request -> original = request; retain(label, request, null) },
                { value, _ -> retain(label, checkNotNull(original), value) })
            if (!response.hasError()) return response.execute.readEnhancementGrantChoices.also {
                check(it.profileId == profile && it.configurationRevision == configuration && it.nextOffset == it.totalChoices)
            }
            SystemClock.sleep(minOf(50L, (deadline - SystemClock.elapsedRealtime()).coerceAtLeast(0L)))
        } while (SystemClock.elapsedRealtime() < deadline)
        error("current choices did not stabilize in the original budget")
    }
    private fun sameRule(binding: EnhancementGrantRuleBinding, rule: EnhancementGrantRuleChoice) =
        binding.ruleSpace == rule.ruleSpace && binding.bindingOrdinal == rule.bindingOrdinal &&
            binding.ruleFingerprint == rule.ruleFingerprint && binding.originalAdapter == rule.originalAdapter
    private fun current(slot: EnhancementGrantSlot, now: Long) = slot.desiredState == "active" &&
        slot.record.origin == "explicit_review_confirm" && slot.record.source.profileId == profile &&
        slot.record.source.configurationRevision == configuration &&
        (slot.record.expiresAtUnixMs == 0L || slot.record.expiresAtUnixMs > now)

    /** Explicit fixture consent, never represented as an actual Flutter authorization action. */
    fun confirmRuleGrant(target: RuntimeTargetIdentity, label: String, absoluteDeadline: Long): EnhancementGrantSlot {
        budget(absoluteDeadline)
        val choice = choices(target, EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_RULE, "$label-choices", absoluteDeadline)
        val rule = choice.rulesList.single { it.kind.equals("DOMAIN", true) && it.value == target.value && it.originalAdapter == originalAdapter }
        check(rule.descriptorKnown && !rule.disabled && rule.disposition == "route")
        val before = grantState("$label-before")
        val same = before.slotsList.filter { it.record.scope.hasRule() && sameRule(it.record.scope.rule, rule) }
        val active = same.filter { current(it, System.currentTimeMillis()) }
        val slot = if (active.isNotEmpty()) {
            check(active.size == 1)
            active.single().also { AndroidScopedPublicLearningInstrumentedTest().permissions(it.record.permissions) }
        } else {
            check(same.isEmpty()) { "existing inactive/changed RULE needs independent review; do not replace it" }
            val review = capturedRead("$label-preview", ExecuteRequest.newBuilder().setPreviewEnhancementGrant(PreviewEnhancementGrantRequest.newBuilder()
                .setProfileId(profile).setExpectedStateVersion(choice.sourceStateVersion).setExpectedConfigurationRevision(configuration)
                .setCatalogIdentitySha256(choice.catalogIdentitySha256)
                .setRule(EnhancementGrantRuleReference.newBuilder().setBindingOrdinal(rule.bindingOrdinal))
                .setPermissions(EnhancementGrantPermissionIntent.newBuilder().setWithinOriginalGroup(false).setProxyToDirect(true)
                    .setDirectToProxy(false).setActiveProbe(false).setHedge(false))).build()).previewEnhancementGrant.review
            check(review.scope.hasRule() && sameRule(review.scope.rule, rule) && review.validUntilUnixMs > System.currentTimeMillis())
            AndroidScopedPublicLearningInstrumentedTest().permissions(review.permissions)
            val command = ExecuteRequest.newBuilder().setConfirmEnhancementGrant(ConfirmEnhancementGrantRequest.newBuilder().setProfileId(profile)
                .setReviewId(review.reviewId).setReviewSha256(review.reviewSha256).setExpectedCollectionRevision(review.collectionRevision)
                .setExpectedSlotRevision(review.slotRevision)).build()
            budget(absoluteDeadline)
            val request = grants.prepare(command).toBuilder().setDeadlineUnixMs(System.currentTimeMillis() +
                minOf(10_000L, absoluteDeadline - SystemClock.elapsedRealtime())).build()
            ownedConfirmations += request to review
            retain("$label-confirm", request, null)
            budget(absoluteDeadline)
            val response = grants.send(request, onResponse = { value, _ -> retain("$label-confirm", request, value) }).execute.confirmEnhancementGrant
            check(response.mutation.ref == request.mutationRef && response.mutation.state == MutationState.MUTATION_STATE_COMMITTED)
            grantState("$label-confirmed").slotsList.single { it.record.recordId == response.result.recordId }.also {
                check(current(it, System.currentTimeMillis()) && it.record.identitySha256 == response.result.recordSha256 &&
                    it.record.scope == review.scope && it.record.permissions == review.permissions)
            }
        }
        val status = host.tunnelStatus()
        val source = status.runtime.monitor.routeAuthoritySource
        val network = checkNotNull(AndroidRoutingNetworkContextAuthority.snapshot())
        val desired = grantState("$label-install-source")
        check(desired.slotsList.single { it.record.recordId == slot.record.recordId } == slot)
        AndroidScopedPublicLearningInstrumentedTest().awaitGrantInstalled(host, network, source,
            desired.slotsList.count { current(it, System.currentTimeMillis()) }.toLong(), absoluteDeadline)
        unchanged(); budget(absoluteDeadline)
        return slot
    }

    /** Reads an existing grant and actual retained observation; never confirms, probes or renews it. */
    fun prepare(target: RuntimeTargetIdentity, label: String, absoluteDeadline: Long, minimumObservedAtUnixMs: Long = 0L): Prepared {
        val olderObservations = mutableSetOf<String>()
        do {
            val choice = choices(target, EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_TARGET, "$label-targets", absoluteDeadline)
            check(choice.targetReviewSupported)
            val now = System.currentTimeMillis()
            val observations = choice.targetsList.filter { it.target == target && it.issuedAtUnixMs <= now && it.validUntilUnixMs > now && it.observationRef !in olderObservations }
            if (observations.isEmpty()) {
                budget(absoluteDeadline); SystemClock.sleep(50); continue
            }
            val observed = observations.maxBy { it.issuedAtUnixMs }
            check(observed.rule.originalAdapter == originalAdapter && observations.all { it.rule == observed.rule })
            val state = grantState("$label-grants")
            if (state.sourceStateVersion != choice.sourceStateVersion) { budget(absoluteDeadline); continue }
            fun targetOwner(slot: EnhancementGrantSlot): Boolean {
                if (!slot.record.scope.hasTarget()) return false
                val value = slot.record.scope.target
                return value.kind == target.kind && value.value == target.value && value.port == target.port && value.protocol == target.protocol && value.family == target.family
            }
            var owners = state.slotsList.filter(::targetOwner)
            if (owners.isEmpty()) owners = state.slotsList.filter { it.record.scope.hasRule() && sameRule(it.record.scope.rule, observed.rule) }
            if (owners.isEmpty() && observed.rule.adapterIsGroup) owners = state.slotsList.filter {
                it.record.scope.hasGroup() && it.record.scope.group.name == observed.rule.originalAdapter }
            val owner = owners.filter { current(it, now) }.single()
            if (owner.record.scope.hasTarget()) check(sameRule(owner.record.scope.target.rule, observed.rule))
            val reference = RuntimeTemporaryTargetScopedReference.newBuilder().setExpectedStateVersion(choice.sourceStateVersion)
                .setCatalogIdentitySha256(choice.catalogIdentitySha256).setObservationReference(observed.observationRef).setTarget(target)
                .setGrantRecordId(owner.record.recordId).setGrantRecordRevision(owner.record.revision)
                .setGrantRecordSha256(owner.record.identitySha256).setGrantSlotRevision(owner.slotRevision).build()
            val read = temporary("$label-slot", ExecuteRequest.newBuilder().setReadRuntimeTemporaryTargetRoute(ReadRuntimeTemporaryTargetRouteRequest.newBuilder()
                .setTargetSlot(RuntimeTemporaryTargetSlotSelector.newBuilder().setProfileId(profile).setTarget(target))).build(), absoluteDeadline).readRuntimeTemporaryTargetRoute
            val preview = temporary("$label-candidates", ExecuteRequest.newBuilder().setPreviewRuntimeTemporaryTargetRoute(PreviewRuntimeTemporaryTargetRouteRequest.newBuilder()
                .setProfileId(profile).setExpectedConfigurationRevision(configuration).setExpectedSlotRevision(read.slotRevision)
                .setScoped(reference).setDurationSeconds(300)).build(), absoluteDeadline).previewRuntimeTemporaryTargetRoute
            check(preview.hasScoped() && !preview.scoped.hasSelectedCandidate() && preview.previewId.isEmpty() && preview.scoped.target == target &&
                preview.scoped.observationReference == observed.observationRef && preview.scoped.grant.recordId == owner.record.recordId &&
                preview.scoped.ruleFingerprint == observed.rule.ruleFingerprint && preview.scoped.originalAdapter == originalAdapter &&
                preview.scoped.validUntilUnixMs <= observed.validUntilUnixMs && preview.scoped.observationValidUntilUnixMs >= observed.validUntilUnixMs)
            // TARGET choice issue time is capture-read time. Only the actual
            // prepared native observation can establish a required business window.
            if (preview.scoped.originalObservedAtUnixMs < minimumObservedAtUnixMs) {
                check(olderObservations.add(observed.observationRef) && olderObservations.size <= 128)
                budget(absoluteDeadline); continue
            }
            unchanged(); budget(absoluteDeadline)
            return Prepared(reference, preview)
        } while (SystemClock.elapsedRealtime() < absoluteDeadline)
        error("no current observed target within its original acceptance budget")
    }
    private fun temporary(label: String, command: ExecuteRequest, deadline: Long): ExecuteResponse {
        budget(deadline); unchanged()
        val request = RequestEnvelope.newBuilder().setProtocolVersion(AndroidControlV1Dispatcher.PROTOCOL_VERSION)
            .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT).setRequestId("manual-scoped:${UUID.randomUUID()}")
            .setDeadlineUnixMs(System.currentTimeMillis() + minOf(10_000L, deadline - SystemClock.elapsedRealtime())).setExecute(command).build()
        retain(label, request, null)
        budget(deadline)
        val response = host.temporaryTargetRouteExchange(request)
        retain(label, request, response)
        unchanged(); budget(deadline)
        return response.execute
    }
    fun execute(label: String, request: VerifyRuntimeTargetRequest): VerifyRuntimeTargetResponse {
        val expected = when {
            request.hasBegin() -> request.begin.ticket
            request.hasQuery() -> request.query
            request.hasCancel() -> request.cancel
            else -> null
        }
        if (request.hasBegin()) {
            val ticket = checkNotNull(expected)
            val old = unsettledDiagnostics[ticket.verificationId]
            check(old == null || old == ticket)
            // Register before the first potentially uncertain invocation, not
            // after compare returns. Transport/cleanup failures retain custody.
            unsettledDiagnostics[ticket.verificationId] = ticket
        }
        val value = wire.execute(request) { envelope, response -> retain(label, envelope, response) }
        if (expected != null && value.ticket == expected && value.disposition in setOf("completed", "cancelled", "rejected") && !value.nativeCallsPending &&
            unsettledDiagnostics[expected.verificationId] == expected) unsettledDiagnostics.remove(expected.verificationId)
        return value
    }

    /** One new explicit Begin; every recovery operation below uses that original ticket. */
    fun compare(prepared: Prepared, selected: RuntimeTemporaryTargetScopedCandidate, contract: RuntimeTargetVerificationHTTPContract?,
        label: String, absoluteDeadline: Long): Comparison {
        budget(absoluteDeadline); unchanged()
        val p = prepared.context
        check(p.candidatesList.any { it == selected } && selected.candidateReference != p.originalCandidateReference &&
            p.validUntilUnixMs > System.currentTimeMillis())
        val observed = execute("$label-context", VerifyRuntimeTargetRequest.newBuilder().setContext(
            RuntimeTargetVerificationContextRequest.newBuilder().setProfileId(profile)).build())
        check(observed.disposition == "ready" && observed.context.profileId == profile && observed.context.source.ownerEpoch == p.publication.ownerEpoch &&
            observed.context.source.artifactSha256 == p.publication.artifactSha256 && observed.context.source.networkContextId == p.networkContextId &&
            observed.context.source.dnsContextId == p.dnsContextId)
        val ticket = RuntimeTargetVerificationTicket.newBuilder().setVerificationId("mv1:${UUID.randomUUID().toString().replace("-", "")}")
            .setSource(observed.context.source).build()
        val remaining = minOf(8_000L, absoluteDeadline - SystemClock.elapsedRealtime(), p.validUntilUnixMs - System.currentTimeMillis())
        check(remaining >= 100)
        val begin = RuntimeTargetVerificationBegin.newBuilder().setProfileId(profile).setTarget(p.target).setTicket(ticket)
            .setScopedCaptureReference(p.captureReference).setScopedSelectedCandidateReference(selected.candidateReference)
            .setTimeoutMs(remaining.toInt()).setDeadlineUnixMs(System.currentTimeMillis() + remaining).apply { if (contract != null) setHttpContract(contract) }.build()
        var terminal = false
        var failure: Throwable? = null
        try {
            val admitted = execute("$label-begin", VerifyRuntimeTargetRequest.newBuilder().setBegin(begin).build())
            check(admitted.ticket == ticket && admitted.disposition == "running")
            do {
                budget(absoluteDeadline)
                val value = execute("$label-query", VerifyRuntimeTargetRequest.newBuilder().setQuery(ticket).build())
                if (value.disposition in setOf("completed", "cancelled", "rejected") && !value.nativeCallsPending) {
                    terminal = true
                    check(value.disposition == "completed" && value.comparisonIdentitySha256.isNotEmpty() && value.fixedDestinationIp == p.observation.destinationIp &&
                        value.resultsList.map { it.path } == listOf(p.originalCandidateReference, selected.candidateReference))
                    unchanged()
                    return Comparison(begin, value)
                }
                check(value.disposition in setOf("running", "unknown")); SystemClock.sleep(50)
            } while (SystemClock.elapsedRealtime() < absoluteDeadline)
            error("original scoped diagnostic did not settle")
        } catch (caught: Throwable) { failure = caught; throw caught }
        finally {
            if (!terminal) {
                try {
                    var value = execute("$label-cleanup-cancel", VerifyRuntimeTargetRequest.newBuilder().setCancel(ticket).build())
                    val end = SystemClock.elapsedRealtime() + 12_000
                    while (value.disposition in setOf("running", "unknown") || value.nativeCallsPending) {
                        budget(end); SystemClock.sleep(50)
                        value = execute("$label-cleanup-query", VerifyRuntimeTargetRequest.newBuilder().setQuery(ticket).build())
                    }
                    check(value.disposition in setOf("completed", "cancelled", "rejected") && !value.nativeCallsPending)
                } catch (cleanup: Throwable) { if (failure == null) throw cleanup else failure.addSuppressed(cleanup) }
            }
        }
    }

    /** Unknown Confirm is resolved by its original journal handle, never resent or broadly revoked. */
    fun revokeOwnedGrants(label: String, absoluteDeadline: Long) {
        check(!hasUnsettledDiagnostics) { "retain source and grant while an original diagnostic remains unresolved" }
        for ((confirmation, review) in ownedConfirmations) {
            budget(absoluteDeadline)
            val outcome = capturedRead("$label-original-confirm-query", ExecuteRequest.newBuilder().setQueryMutation(
                QueryMutationRequest.newBuilder().setRef(confirmation.mutationRef)).build()).queryMutation
            check(outcome.receipt.ref == confirmation.mutationRef && outcome.receipt.state == MutationState.MUTATION_STATE_COMMITTED && outcome.hasEnhancementGrant()) {
                "original grant confirmation is unresolved; retain its owned fixture" }
            val read = grantState("$label-current")
            val slot = read.slotsList.single { it.record.recordId == outcome.enhancementGrant.recordId }
            check(slot.record.identitySha256 == outcome.enhancementGrant.recordSha256 && slot.record.scope == review.scope && slot.record.permissions == review.permissions)
            val oldRequest = ownedRevocations[slot.record.recordId]
            if (oldRequest != null) {
                val prior = capturedRead("$label-original-revoke-query", ExecuteRequest.newBuilder().setQueryMutation(
                    QueryMutationRequest.newBuilder().setRef(oldRequest.mutationRef)).build()).queryMutation
                check(prior.receipt.ref == oldRequest.mutationRef && prior.receipt.state == MutationState.MUTATION_STATE_COMMITTED &&
                    prior.hasEnhancementGrant() && prior.enhancementGrant.recordId == slot.record.recordId && prior.enhancementGrant.desiredState == "revoked") {
                    "original owned revoke remains unresolved; never send a new revoke" }
                check(grantState("$label-revoked-after-query").slotsList.single { it.record.recordId == slot.record.recordId }.desiredState == "revoked")
                continue
            }
            if (slot.desiredState == "revoked") continue
            val command = ExecuteRequest.newBuilder().setRevokeEnhancementGrant(RevokeEnhancementGrantRequest.newBuilder().setProfileId(profile)
                .setRecordId(slot.record.recordId).setExpectedRecordRevision(slot.record.revision).setExpectedRecordSha256(slot.record.identitySha256)
                .setExpectedSlotRevision(slot.slotRevision).setExpectedCollectionRevision(read.collectionRevision)).build()
            budget(absoluteDeadline)
            val request = grants.prepare(command).toBuilder().setDeadlineUnixMs(System.currentTimeMillis() +
                minOf(10_000L, absoluteDeadline - SystemClock.elapsedRealtime())).build()
            ownedRevocations[slot.record.recordId] = request
            retain("$label-revoke", request, null)
            budget(absoluteDeadline)
            val response = grants.send(request, onResponse = { value, _ -> retain("$label-revoke", request, value) }).execute.revokeEnhancementGrant
            check(response.mutation.ref == request.mutationRef && response.mutation.state == MutationState.MUTATION_STATE_COMMITTED &&
                response.result.recordId == slot.record.recordId && response.result.desiredState == "revoked")
            check(grantState("$label-revoked").slotsList.single { it.record.recordId == slot.record.recordId }.desiredState == "revoked")
        }
    }
}
