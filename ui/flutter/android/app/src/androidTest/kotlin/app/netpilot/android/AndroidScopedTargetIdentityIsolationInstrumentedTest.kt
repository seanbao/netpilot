package app.netpilot.android

import android.content.Context
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import android.net.VpnService
import android.os.SystemClock
import android.system.Os
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import app.netpilot.contract.v1.*
import app.netpilot.android.AndroidScopedPublicLearningInstrumentedTest.Companion as Shared
import com.google.protobuf.MessageLite
import io.nekohasekai.mihomo.Mihomo
import java.io.File
import java.net.DatagramPacket
import java.net.DatagramSocket
import java.net.InetAddress
import java.net.InetSocketAddress
import java.net.Socket
import java.util.concurrent.FutureTask
import java.util.concurrent.TimeUnit
import java.util.concurrent.ConcurrentHashMap
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assume.assumeTrue
import org.junit.Test
import org.junit.runner.RunWith

/**
 * One same-source MATCH grant: actual warm TCP memory must not become another identity's memory.
 * A conflicted hosts reverse lookup proves safe IP fallback, not a second trusted domain.
 * Same-MATCH trusted-domain isolation remains required; reuse AndroidScopedControlledOrigin's
 * gamma/delta DNS and probes with one MATCH grant for that separate journey. The existing
 * two-DOMAIN/two-record P08 journey cannot substitute for it.
 */
@RunWith(AndroidJUnit4::class)
class AndroidScopedTargetIdentityIsolationInstrumentedTest {
    private val shared = AndroidScopedPublicLearningInstrumentedTest()
    private val negativeWorkers = mutableListOf<Thread>()
    private val negativeSockets = mutableListOf<Socket>()
    private val udpSockets = mutableListOf<DatagramSocket>()

    @Test fun actualPortDomainLiteralIPAndUDPDoNotBorrowLearnedTCPIdentity() {
        val args = InstrumentationRegistry.getArguments()
        assumeTrue("dedicated finite owned identity experiment only", args.getString("netpilotScopedTargetIdentityIsolation") == "true")
        val run = Shared.runID(args)
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val file = Shared.checkpointFile(context, run)
        check(!Shared.checkpointExists(file)) { "fresh exact run required" }
        val mainSHA = Shared.fileSHA256(File(context.applicationInfo.sourceDir))
        check(mainSHA == args.getString("netpilotExpectedAppSHA256") && VpnService.prepare(context) == null)
        NetpilotRuntime.setup(context)
        val host = ProductionControlV1ConnectedTestClient(context)
        val core = CoreControlV1ConnectedTestClient(context)
        val runtime = TypedRuntimeTestClient(context)
        val grants = EnhancementGrantLifecycleConnectedTestClient(context)
        shared.stopped(host, requireResources = true)
        val originalCatalog = shared.catalog(core)
        val original = originalCatalog.profilesList.single { it.id == originalCatalog.activeProfileId }
        check(originalCatalog.profilesList.sortedWith(compareByDescending<ProfileSummary> { it.updatedUnixSeconds }.thenBy { it.id }).first().id == original.id)
        val manager = context.getSystemService(Context.CONNECTIVITY_SERVICE) as ConnectivityManager
        val underlay = checkNotNull(manager.activeNetwork)
        val capabilities = checkNotNull(manager.getNetworkCapabilities(underlay))
        check(capabilities.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET) && capabilities.hasCapability(NetworkCapabilities.NET_CAPABILITY_VALIDATED) &&
            !capabilities.hasTransport(NetworkCapabilities.TRANSPORT_VPN))
        val preferences = host.uiPreferences()
        val report = IdentityCleanupReport().put("schema_version", 1).put("run_id", run).put("installed_apk_sha256", mainSHA)
            .put("schema_fingerprint", SchemaMetadata.SCHEMA_FINGERPRINT).put("purpose", "actual_same_MATCH_learning_key_identity_isolation")
            .put("original_active_profile_id", original.id).put("original_was_running", false)
            .put("original_preferences_sha256", Shared.preferenceHash(preferences))
            .put("original_profiles", shared.protectedProfiles(host, core, runtime, grants, originalCatalog)).put("original_documents", shared.documents(context))
            .put("exchanges", JSONArray()).put("cache_page_exchanges", JSONArray()).put("public_requests", JSONArray()).put("native_flows", JSONArray())
            .put("identity_requests", JSONArray()).put("actual_target_choices", JSONArray()).put("cleanup", "pending").put("experiment_passed", false)
            .put("identity_clients_registered", false).put("identity_peer_attempted", false).put("UDP_client_started", false)
            .put("identity_original_resources_verified", false)
            .put("active_probes", 0).put("client_retries", 0).put("P07_accepted", false).put("P08_accepted", false).put("whole_goal_accepted", false)
            .put("trusted_different_domain_same_MATCH", "REQUIRED_NOT_COVERED_BY_CONFLICTED_HOSTS")
            .put("trusted_different_domain_same_MATCH_accepted", false)
        fun checkpoint(stage: String) { Shared.checkpoint(file, report, stage); Os.chmod(file.absolutePath, 0b110000000) }
        checkpoint("identity_original_state_retained_before_any_owned_mutation")
        val wire = AndroidScopedPublicLearningInstrumentedTest.Wire(context, file, report)
        var peer: OwnedScopedIdentitySocksPeer? = null
        var captureToken: String? = null
        var failure: Throwable? = null
        fun closeCapture() {
            captureToken?.let { token ->
                val ended = json(Mihomo.endRouteSelectionDiagnosticCaptureJSON(token), 64 * 1024)
                report.put("${report.optString("capture_label")}_capture_ended", ended)
                check(ended.getString("capture_token") == token && ended.getBoolean("closed") && ended.getBoolean("observer_released") &&
                    ended.getBoolean("timer_released") && ended.getLong("dropped_count") == 0L)
                captureToken = null
            }
        }
        try {
            check(liveClients.putIfAbsent(run, this) == null) { "exact run already owns client objects" }
            report.put("identity_clients_registered", true)
            checkpoint("identity_exact_client_registry_owned_before_requests")
            val calibrationA = AndroidScopedPublicResponseProbe().request("identity_calibration_A")
            val calibrationB = AndroidScopedPublicResponseProbe(hostname = "cn.bing.com").request("identity_calibration_other_IP")
            listOf(calibrationA, calibrationB).forEach { shared.full(it); shared.settled(it); report.getJSONArray("public_requests").put(scopedPublicResponseJSON(it)) }
            val addressA = checkNotNull(calibrationA.resolvedConnectIP)
            val addressB = checkNotNull(calibrationB.resolvedConnectIP)
            val ipA = publicIPv4(addressA); publicIPv4(addressB)
            check(addressA != addressB && manager.activeNetwork == underlay)
            val alias = "identity-$run.netpilot.test"
            val node = "OwnedIdentitySocks-$run"
            report.put("identity_peer_attempted", true)
            checkpoint("identity_exact_peer_creation_pending")
            val actualPeer = OwnedScopedIdentitySocksPeer(run,
                setOf("${Shared.HOST}:443", "${Shared.HOST}:80", "$alias:443", "$addressA:443", "$addressA:80", "$addressB:443"),
                setOf("${Shared.HOST}:443", "$addressA:443"), addressA).also { peer = it }
            val yaml = """
                mode: rule
                log-level: info
                ipv6: false
                allow-lan: false
                sniffer:
                  enable: false
                hosts:
                  '${Shared.HOST}': $addressA
                  '$alias': $addressA
                dns:
                  enable: true
                  ipv6: false
                  enhanced-mode: fake-ip
                  fake-ip-range: 198.18.0.1/16
                  nameserver: [223.5.5.5, 119.29.29.29]
                proxies:
                  - name: $node
                    type: socks5
                    server: 127.0.0.1
                    port: ${actualPeer.port}
                    username: '${actualPeer.username}'
                    password: '${actualPeer.password}'
                    udp: true
                rules:
                  - MATCH,$node
            """.trimIndent()
            report.put("fixture_source_name", "scoped-identity-$run.yaml").put("fixture_content_sha256", "sha256:" + Shared.sha256(yaml.toByteArray()))
                .put("calibrated_A_IP", addressA).put("calibrated_raw_IP", addressB).put("owned_alias", alias).put("owned_peer", actualPeer.snapshot())
            checkpoint("identity_calibrated_and_exact_owned_fixture_retained")
            val profile = wire.saveFixture(report.getString("fixture_source_name"), yaml)
            check(profile.isNotBlank() && !report.getJSONObject("original_profiles").has(profile))
            report.put("fixture_profile_id", profile)
            val appScope = AppVpnScope.newBuilder().setMode(AppVpnScopeMode.APP_VPN_SCOPE_MODE_INCLUDE).addPackageNames(context.packageName).build()
            wire.mutate("identity_own_Main_UID", ExecuteRequest.newBuilder().setUpdateAppVpnScope(UpdateAppVpnScopeRequest.newBuilder()
                .setProfileId(profile).setScope(appScope).setExpectedConfigurationRevision(host.appVpnScope(profile).configurationRevision)).build(), Operation.OPERATION_UPDATE_APP_VPN_SCOPE)
            check(host.appVpnScope(profile).scope == appScope)
            wire.start(profile, preferences.smartRouting)
            val running = shared.running(host, profile)
            val config = runtime.runtimeConfig(profile)
            val network = checkNotNull(AndroidRoutingNetworkContextAuthority.snapshot())
            val source = shared.awaitSource(host, profile, running.lifecycle.artifactApply.appliedArtifact.configSha256)
            val dns = checkNotNull(AndroidDNSCaptureStatus.decode(AndroidNativeDNSCapture.status()).source)
            check(dns.ownerEpoch == source.ownerEpoch && dns.artifactSHA256 == source.artifactSha256 && dns.androidNetworkGeneration == network.androidNetworkGeneration &&
                dns.networkGeneration == network.revision && dns.dnsEpoch == network.dnsEpoch)
            check(AndroidVpnProcessController.dataPlaneEvidenceBundle()?.resources?.let { it.tunOpen && !it.selfExcludedFromVpn } == true)
            fun unchanged() {
                val status = host.tunnelStatus()
                check(status.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING && status.lifecycle.profileId == profile &&
                    status.lifecycle.session.session == running.lifecycle.session.session && status.lifecycle.artifactApply.appliedArtifact == running.lifecycle.artifactApply.appliedArtifact)
                check(runtime.runtimeConfig(profile).configurationRevision == config.configurationRevision && AndroidRoutingNetworkContextAuthority.snapshot() == network &&
                    shared.awaitSource(host, profile, running.lifecycle.artifactApply.appliedArtifact.configSha256) == source &&
                    AndroidDNSCaptureStatus.decode(AndroidNativeDNSCapture.status()).source == dns && Shared.preferenceHash(host.uiPreferences()) == Shared.preferenceHash(preferences))
            }
            fun choices(label: String, kind: EnhancementGrantChoiceKind): ReadEnhancementGrantChoicesResponse {
                val deadline = System.currentTimeMillis() + 3_000
                do {
                    unchanged()
                    val state = runtime.runtimeConfig(profile)
                    val command = ExecuteRequest.newBuilder().setReadEnhancementGrantChoices(ReadEnhancementGrantChoicesRequest.newBuilder()
                        .setProfileId(profile).setExpectedStateVersion(state.stateVersion).setExpectedConfigurationRevision(config.configurationRevision)
                        .setExpectedArtifactSha256(source.artifactSha256).setExpectedOwnerEpoch(source.ownerEpoch).setKind(kind).setLimit(32)).build()
                    val response = wire.readChoicesWithStateConflict(label, command, deadline)?.readEnhancementGrantChoices
                    if (response != null) {
                        check(response.profileId == profile && response.configurationRevision == config.configurationRevision && response.nextOffset == response.totalChoices)
                        return response
                    }
                    SystemClock.sleep(20)
                } while (System.currentTimeMillis() < deadline)
                error("fresh choices repeatedly conflicted within the original read deadline")
            }
            val ruleChoices = choices("identity_MATCH_fresh_choices", EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_RULE)
            val rule = ruleChoices.rulesList.single()
            check(rule.kind.equals("MATCH", true) && rule.descriptorKnown && !rule.disabled && !rule.adapterIsGroup && rule.originalAdapter == node)
            check(grants.readGrants(profile).slotsCount == 0)
            val review = wire.read("identity_MATCH_preview", ExecuteRequest.newBuilder().setPreviewEnhancementGrant(PreviewEnhancementGrantRequest.newBuilder()
                .setProfileId(profile).setExpectedStateVersion(ruleChoices.sourceStateVersion).setExpectedConfigurationRevision(config.configurationRevision)
                .setCatalogIdentitySha256(ruleChoices.catalogIdentitySha256).setRule(EnhancementGrantRuleReference.newBuilder().setBindingOrdinal(rule.bindingOrdinal))
                .setPermissions(EnhancementGrantPermissionIntent.newBuilder().setProxyToDirect(true).setDirectToProxy(false).setWithinOriginalGroup(false)
                    .setActiveProbe(false).setHedge(false))).build()).previewEnhancementGrant.review
            shared.permissions(review.permissions)
            check(review.scope.hasRule() && review.scope.rule.ruleFingerprint == rule.ruleFingerprint && review.scope.rule.originalAdapter == node)
            val confirmed = wire.mutate("identity_ONLY_MATCH_confirm", ExecuteRequest.newBuilder().setConfirmEnhancementGrant(ConfirmEnhancementGrantRequest.newBuilder()
                .setProfileId(profile).setReviewId(review.reviewId).setReviewSha256(review.reviewSha256).setExpectedCollectionRevision(review.collectionRevision)
                .setExpectedSlotRevision(review.slotRevision)).build(), Operation.OPERATION_CONFIRM_ENHANCEMENT_GRANT).confirmEnhancementGrant
            check(confirmed.mutation.state == MutationState.MUTATION_STATE_COMMITTED)
            val granted = grants.readGrants(profile)
            val slot = granted.slotsList.single()
            check(slot.desiredState == "active" && slot.record.recordId == confirmed.result.recordId && slot.record.scope == review.scope &&
                slot.record.identitySha256 == confirmed.result.recordSha256 && slot.record.origin == "explicit_review_confirm")
            val installed = shared.awaitGrantInstalled(host, network, source)
            report.put("source_base64", encoded(source)).put("network_base64", encoded(network.toProto())).put("dns_source_base64", encoded(dns.toProto()))
                .put("MATCH_rule_base64", encoded(rule)).put("MATCH_review_base64", encoded(review)).put("MATCH_slot_base64", encoded(slot)).put("scoped_status_base64", encoded(installed))
            fun sourceCurrent(label: String) {
                unchanged()
                val current = grants.readGrants(profile)
                check(current.collectionRevision == granted.collectionRevision && current.slotsList == granted.slotsList)
                val metadata = json(Mihomo.scopedEnhancementCaptureMetadataJSON(), 4096)
                report.put("${label}_actual_installed_metadata", metadata)
                check(metadata.getInt("schema_version") == 1 && metadata.getInt("scope_count") == 1 &&
                    metadata.getString("collection_revision") == granted.collectionRevision && metadata.getString("catalog_identity_sha256") == ruleChoices.catalogIdentitySha256 &&
                    metadata.getString("owner_epoch") == source.ownerEpoch && metadata.getString("artifact_sha256") == source.artifactSha256 &&
                    metadata.getLong("native_epoch") == installed.nativeEpoch && metadata.getString("rule_revision") == installed.ruleRevision &&
                    metadata.getString("proxy_revision") == installed.proxyRevision && metadata.getString("dns_context_id") == dns.dnsContextID &&
                    metadata.getLong("network_generation") == network.revision && metadata.getLong("dns_epoch") == network.dnsEpoch &&
                    metadata.getLong("valid_until_unix_ms") > System.currentTimeMillis())
            }
            fun cache(label: String, identity: RuntimeTargetIdentity): List<RuntimeEnhancementTargetCacheEntry> {
                return grants.readTargetCache(RuntimeEnhancementTargetCachePageFirst.newBuilder().setProfileId(profile).setTarget(identity).setPageSize(2).build()) { page ->
                    report.getJSONArray("cache_page_exchanges").put(JSONObject().put("label", label).put("request_base64", encoded(page.request)).put("response_base64", encoded(page.response)))
                }.entries.also { check(it.size <= 1) }
            }
            fun begin(label: String) {
                sourceCurrent(label); check(captureToken == null)
                report.put("capture_label", label).put("${label}_capture_started", true)
                checkpoint("${label}_original_capture_creation_pending")
                val value = json(Mihomo.beginRouteSelectionDiagnosticCaptureJSON(source.ownerEpoch, source.artifactSha256), 64 * 1024)
                captureToken = value.getString("capture_token")
                check(captureToken!!.matches(Regex("rsdc1:[0-9a-f]{32}")))
                report.put("capture_label", label).put("${label}_capture_begin", value)
                checkpoint("${label}_original_capture_token_retained")
            }
            fun capture(label: String): JSONObject = json(Mihomo.readRouteSelectionDiagnosticCaptureJSON(checkNotNull(captureToken)), 64 * 1024).also {
                check(it.getString("capture_token") == captureToken && it.getString("owner_epoch") == source.ownerEpoch &&
                    it.getString("artifact_sha256") == source.artifactSha256 && it.getLong("dropped_count") == 0L)
                report.put("${label}_capture_read", it)
            }
            fun rows(label: String, request: Request): List<JSONObject> {
                val value = capture(label); val all = value.getJSONArray("rows"); val firstSource = value.getJSONObject("begin_source")
                return (0 until all.length()).map(all::getJSONObject).filter { event ->
                    event.getInt("source_port") == request.localPort && event.getInt("destination_port") == request.port && event.getString("network") == request.protocol &&
                        event.getString("rule_fingerprint") == rule.ruleFingerprint && event.getInt("rule_index") == rule.ruleIndex &&
                        event.getBoolean("source_matches_begin") && event.getBoolean("owner_same_at_observation") && event.getJSONObject("source").toString() == firstSource.toString() &&
                        event.getLong("started_unix_ns") / 1_000_000 >= request.started - 250 && event.getLong("finished_unix_ns") >= event.getLong("started_unix_ns")
                }
            }
            fun selection(label: String, request: Request, cold: Boolean) {
                val actual = rows(label, request)
                val qualified = actual.filter { it.getString("event_kind") == "scoped_select_return" && it.getString("outcome_stage") == "select_qualified" &&
                    it.getBoolean("stage_accepted_known") && it.getBoolean("stage_accepted") }
                check(qualified.size == 2 && qualified.map { it.getString("candidate_sha256") }.toSet().size == 2 &&
                    qualified.all { it.getBoolean("candidate_direction_known") } && qualified.count { it.getBoolean("candidate_direct") } == 1) {
                    "two actual qualified directions required; absent permission or a single candidate is not identity isolation"
                }
                val chosen = actual.single { it.getString("event_kind") == "selection_return" }
                check(chosen.getBoolean("selector_scoped") && chosen.getBoolean("metadata_scoped"))
                val first = qualified.single { it.getBoolean("candidate_direct") != cold }
                check(chosen.getString("candidate_sha256") == first.getString("candidate_sha256"))
                if (request.protocol == "tcp") {
                    val stage = chosen.getString("plan_stage")
                    val expectedStage = if (cold) {
                        // Before the first retained observation there is no published view.
                        // A different target in an existing view has no matching entry.
                        stage == "scoped_learning_read_view_missing" || stage == "scoped_learning_read_entry_missing"
                    } else stage == "scoped_learning_read_accepted"
                    check(chosen.getString("apply_stage") == "scoped_apply_applied" &&
                        chosen.getString("plan_reason") == "confirmed_scoped_native_rank" && expectedStage) {
                        "$label TCP selection: apply=${chosen.getString("apply_stage")} plan=$stage"
                    }
                    check((chosen.getString("rank_basis") == "original_rule_preferred") == cold)
                } else {
                    check(cold && chosen.getString("plan_reason") == "confirmed_scoped_native_udp_rank")
                    report.put("UDP_health_read_stage_exported", false).put("UDP_two_actual_qualified_directions_and_original_selection", true)
                }
                report.put("${label}_two_qualified_candidates", JSONArray(qualified)).put("${label}_actual_selection", chosen)
            }
            fun actualIdentity(label: String, expected: RuntimeTargetIdentity, request: Request): ReadEnhancementGrantChoicesResponse {
                val value = choices("${label}_native_TARGET_choices", EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_TARGET)
                check(value.targetReviewSupported)
                val observed = value.targetsList.filter { it.target == expected && it.rule == rule && it.issuedAtUnixMs >= request.started - 250 &&
                    it.issuedAtUnixMs < it.validUntilUnixMs && it.validUntilUnixMs > System.currentTimeMillis() && it.observationRef.isNotEmpty() }
                check(observed.isNotEmpty()) { "actual native normalized target absent; request/query labels cannot substitute" }
                report.getJSONArray("actual_target_choices").put(JSONObject().put("label", label).put("response_base64", encoded(value))
                    .put("actual_observation_refs", JSONArray(observed.map { it.observationRef })))
                val monitor = AndroidVpnProcessController.runtimeSnapshot().monitor?.targetEvidence
                if (monitor != null) report.put("${label}_actual_admissions", targetAdmissionDiagnostics(monitor))
                return value
            }
            fun peerWindow(label: String, before: JSONObject, after: JSONObject, connects: Int) {
                check(after.getInt("accepted_connections") - before.getInt("accepted_connections") == connects)
                val all = after.getJSONArray("connections")
                val recent = (0 until all.length()).map(all::getJSONObject).filter { it.getInt("ordinal") > before.getInt("accepted_connections") }
                check(recent.size == connects && recent.all { it.getInt("command") == 1 && it.getBoolean("authentication_accepted") &&
                    it.getBoolean("approved_authority") && it.getBoolean("response_written") && it.getInt("response_status") == 5 &&
                    it.getBoolean("socket_closed") && it.getInt("upstream_connections") == 0 && it.getInt("business_forwarded_bytes") == 0 && !it.has("failure_class") })
                report.put("${label}_peer_before", before).put("${label}_peer_after", after)
            }
            val identityA = identity("domain", Shared.HOST, 443, "tcp")
            check(cache("A_before_business", identityA).isEmpty())
            val probe = AndroidScopedPublicResponseProbe(checkNotNull(calibrationA.observedBodySHA256))
            fun positive(label: String, cold: Boolean): RuntimeEnhancementTargetCacheEntry {
                begin(label)
                val before = actualPeer.snapshot()
                val result = probe.request(label, onTLSVerified = { row ->
                    val native = shared.captureFlow(row, rule, source, node)
                    check(native.getJSONObject("metadata").getString("destinationIP") == addressA) { "actual A and alias must share the same calibrated origin" }
                    report.getJSONArray("native_flows").put(native)
                })
                shared.full(result); shared.settled(result)
                val after = if (label == "A_final_warm") actualPeer.snapshot() else actualPeer.settledTCP()
                peerWindow(label, before, after, if (cold) 1 else 0)
                report.getJSONArray("public_requests").put(scopedPublicResponseJSON(result))
                val request = Request(label, Shared.HOST, 443, "tcp", checkNotNull(result.applicationLocalPort), result.startedUnixMS, checkNotNull(result.endedUnixMS))
                val deadline = SystemClock.elapsedRealtime() + 8_000
                do {
                    sourceCurrent(label)
                    val entry = cache(label, identityA).singleOrNull()
                    if (entry != null && shared.sourceMatches(entry, slot, review, ruleChoices, rule, source, config, dns, installed, node)) {
                        val adoption = entry.transfer.adoptionsList.filter { shared.inWindow(it, result) }
                        val good = adoption.singleOrNull { it.stage == "transport_closed" && it.adapterChainList == listOf("DIRECT") && it.uploadBytes > 0 && it.downloadBytes > 0 }
                        val bad = adoption.filter { it.stage == "adapter_error" }
                        val valid = good != null && if (cold) bad.size == 1 && bad.single().adapterChainList.isEmpty() &&
                            bad.single().selection.rankBasis == "original_rule_preferred" && bad.single().selection.actualAttemptLane == "rank_selected" &&
                            bad.single().uploadBytes == 0L && bad.single().downloadBytes == 0L && good.selection.actualAttemptLane == "ordered_prebusiness_fallback" &&
                            good.candidateIdentity != bad.single().candidateIdentity && good.selection.selectedCandidateIdentity == bad.single().candidateIdentity
                        else bad.isEmpty() && good.selection.actualAttemptLane == "rank_selected" && good.selection.selectedCandidateIdentity == good.candidateIdentity
                        if (valid && good != null) {
                            val digest = if (good.candidateIdentity.startsWith("sha256:")) good.candidateIdentity else
                                "sha256:" + Shared.sha256(("route-selection-diagnostic-candidate-v1\u0000" + good.candidateIdentity).toByteArray())
                            val ack = rows(label, request).filter { it.getString("event_kind") == "scoped_observation_return" && it.getString("outcome_stage") == "mobile_terminal_settled" &&
                                it.getBoolean("stage_accepted_known") && it.getBoolean("stage_accepted") && it.getBoolean("connection_closed_known") && it.getBoolean("connection_closed") &&
                                it.getString("candidate_sha256") == digest }
                            if (ack.isNotEmpty()) {
                                check(ack.size == 1)
                                selection(label, request, cold)
                                actualIdentity(label, identityA, request)
                                report.put("${label}_entry_base64", encoded(entry)).put("${label}_native_ACK_count", 1)
                                closeCapture(); checkpoint("${label}_actual_full_body_ACK_and_rank_passed")
                                return entry
                            }
                        }
                    }
                    SystemClock.sleep(50)
                } while (SystemClock.elapsedRealtime() < deadline)
                error("original A native terminal ACK/current learning missing")
            }
            positive("A_seed_cold", true)
            val originalA = positive("A_seed_warm", false)
            val originalWinner = shared.freezeScopedLearningWinner(report, "identity_A_original", originalA)
            val originalD = originalWinner.path.summary.validUntilUnixMs
            fun retainA(label: String,
                expected: AndroidScopedPublicLearningInstrumentedTest.ScopedLearningWinner = originalWinner) {
                sourceCurrent(label)
                // A later legitimate A request may add facts, but never restarts this experiment's
                // original settled winner window. Diagnostic paths retain independent deadlines.
                shared.scopedLearningWinnerWindow(originalWinner)
                val actual = cache(label, identityA).single()
                shared.sameScopedLearningReadFacts(report, label, expected.entry, actual)
                shared.scopedLearningWinnerCurrent(expected, actual)
            }
            var actualAResolvedAddress: String? = null
            for ((label, target) in listOf("A_other_port" to identity("domain", Shared.HOST, 80, "tcp"),
                "true_literal_IP" to identity("ipv4", addressB, 443, "tcp"))) {
                retainA("${label}_before"); check(cache("${label}_unlearned", target).isEmpty()); begin(label)
                val before = actualPeer.settledTCP()
                val request = negativeTCP(label, target, node, rule, source, report) { checkpoint(it) }
                if (label == "A_other_port") actualAResolvedAddress = request.resolvedIP
                val after = actualPeer.settledTCP()
                peerWindow(label, before, after, 1)
                selection(label, request, true)
                actualIdentity(label, target, request)
                val flow = report.getJSONObject("${label}_actual_native_flow").getJSONObject("metadata")
                if (label == "true_literal_IP") check(flow.optString("host").isEmpty() && flow.getString("destinationIP") == addressB)
                closeCapture(); retainA("${label}_after"); checkpoint("${label}_actual_distinct_native_identity_cold_original_attempt_passed")
            }
            val udpTarget = identity("domain", Shared.HOST, 443, "udp")
            retainA("UDP_before"); check(cache("UDP_unlearned", udpTarget).isEmpty()); begin("A_UDP")
            val payload = "NP_E9:$run:${Shared.nonce().take(16)}".toByteArray(Charsets.US_ASCII)
            val beforeUDP = actualPeer.snapshot()
            report.put("UDP_client_started", true)
            checkpoint("identity_one_original_UDP_client_creation_pending")
            val udp = DatagramSocket(null as java.net.SocketAddress?)
            var udpFailure: Throwable? = null
            val udpRequest: Request
            try {
                udpSockets.add(udp)
                udp.bind(InetSocketAddress(0))
                udp.soTimeout = 3_000
                val udpStarted = System.currentTimeMillis()
                // Reuse the actual A lookup from this unchanged DNS source, not a new unbounded lookup.
                // Native TARGET choices below must independently attest A/443/UDP from this packet.
                val address = OwnedScopedIdentitySocksPeer.numericIPv4(checkNotNull(actualAResolvedAddress))
                udp.connect(address, 443)
                udp.send(DatagramPacket(payload, payload.size))
                val response = DatagramPacket(ByteArray(256), 256)
                udp.receive(response)
                check(response.data.copyOfRange(response.offset, response.offset + response.length).contentEquals(OwnedScopedIdentitySocksPeer.receipt(run, payload)))
                udpRequest = Request("A_UDP", Shared.HOST, 443, "udp", udp.localPort, udpStarted, System.currentTimeMillis(), address.hostAddress!!)
                report.put("A_UDP_actual_native_flow", flow(udpRequest, node, rule, source, node)).put("UDP_received_owned_receipt", true)
                    .put("UDP_remote_application_success_claimed", false).put("UDP_payload_sha256", Shared.sha256(payload))
                selection("A_UDP", udpRequest, true)
                actualIdentity("A_UDP", udpTarget, udpRequest)
                val publicationDeadline = SystemClock.elapsedRealtime() + 500
                var afterUDP = actualPeer.snapshot()
                while (afterUDP.getJSONArray("udp_packets").length() == 0 && SystemClock.elapsedRealtime() < publicationDeadline) {
                    SystemClock.sleep(5); afterUDP = actualPeer.snapshot()
                }
                val packets = afterUDP.getJSONArray("udp_packets")
                check(afterUDP.getInt("accepted_connections") == beforeUDP.getInt("accepted_connections") + 1 && packets.length() == 1)
                val received = packets.getJSONObject(0)
                check(received.getBoolean("approved_authority") && received.getBoolean("response_written") && !received.has("failure_class") &&
                    received.getString("payload_sha256") == Shared.sha256(payload) && received.getInt("business_forwarded_bytes") == 0 && received.getInt("upstream_connections") == 0)
                report.put("A_UDP_peer_after", afterUDP)
            } catch (error: Throwable) {
                udpFailure = error
                throw error
            } finally {
                val cleanup = runCatching { udp.close(); report.put("UDP_client_socket_closed", udp.isClosed) }.exceptionOrNull()
                if (cleanup != null) {
                    if (udpFailure != null) udpFailure.addSuppressed(cleanup) else throw cleanup
                }
            }
            closeCapture(); retainA("UDP_after")
            val finalA = positive("A_final_warm", false)
            // This legitimate new A request adds its own facts. Fence the subsequent ambiguous
            // lookup against its complete new baseline without renewing the original A window.
            val finalWinner = shared.freezeScopedLearningWinner(report, "identity_A_final", finalA)
            check(finalWinner.path.candidateIdentity == originalWinner.path.candidateIdentity &&
                finalWinner.path.summary.validUntilUnixMs == originalD &&
                originalA.transfer.adoptionsList.all { it in finalA.transfer.adoptionsList }) {
                "a new A request changed the original winner deadline or discarded original adoptions"
            }
            retainA("A_final_warm_retained_before_conflicted_hosts", finalWinner)
            val conflictedLabel = "B_same_IP_conflicted_hosts"
            val requestedAlias = identity("domain", alias, 443, "tcp")
            val normalizedIP = identity("ipv4", addressA, 443, "tcp")
            check(cache("${conflictedLabel}_IP_unlearned", normalizedIP).isEmpty()) {
                "a previously learned IP cannot be presented as a cold conflicted-domain control"
            }
            begin(conflictedLabel)
            // UDP's already observed SOCKS association can remain open until Stop. Keep the
            // original settledTCP two-second bound, but settle only this new TCP receipt.
            val beforeConflicted = actualPeer.snapshot()
            check(beforeConflicted.getInt("accepted_connections") - beforeConflicted.getInt("completed_connections") in 0..1 &&
                beforeConflicted.getInt("active_control_sockets") in 0..1 && beforeConflicted.getInt("active_udp_sockets") in 0..1)
            val conflictedRequest = negativeTCP(conflictedLabel, requestedAlias, node, rule, source, report) { checkpoint(it) }
            val conflictedSettlementDeadline = SystemClock.elapsedRealtime() + 2_000
            var afterConflicted: JSONObject
            do {
                afterConflicted = actualPeer.snapshot()
                val all = afterConflicted.getJSONArray("connections")
                val recent = (0 until all.length()).map(all::getJSONObject).filter { it.getInt("ordinal") > beforeConflicted.getInt("accepted_connections") }
                if (recent.size == 1 && recent.single().optInt("command") == 1 && recent.single().optBoolean("socket_closed")) break
                SystemClock.sleep(20)
            } while (SystemClock.elapsedRealtime() < conflictedSettlementDeadline)
            peerWindow(conflictedLabel, beforeConflicted, afterConflicted, 1)
            check(afterConflicted.getJSONArray("udp_packets").toString() == beforeConflicted.getJSONArray("udp_packets").toString() &&
                afterConflicted.getInt("active_control_sockets") in 0..1 && afterConflicted.getInt("active_udp_sockets") in 0..1)
            val conflictedMetadata = report.getJSONObject("${conflictedLabel}_actual_native_flow").getJSONObject("metadata")
            check(conflictedRequest.resolvedIP == addressA && conflictedMetadata.getString("destinationIP") == ipA.hostAddress &&
                conflictedMetadata.getString("routeTargetOriginalIP") == addressA && conflictedMetadata.getString("host") == alias &&
                conflictedMetadata.getString("routeTargetHostSource") == "hosts" && conflictedMetadata.getString("routeTargetHostConfidence") == "conflicted" &&
                !conflictedMetadata.optBoolean("routeTargetDestinationIsFakeIP") && conflictedMetadata.optString("sniffHost").isEmpty() &&
                conflictedMetadata.getLong("routeTargetDnsValidUntilUnixMs") > conflictedRequest.started) {
                "the actual native flow must independently retain the conflicted real-IP hosts mapping"
            }
            selection(conflictedLabel, conflictedRequest, true)
            val conflictedChoices = actualIdentity(conflictedLabel, normalizedIP, conflictedRequest)
            check(conflictedChoices.targetsList.none { it.target == requestedAlias }) {
                "a conflicted hosts hint must not become a trusted domain choice"
            }
            report.put("conflicted_hosts_normalized_target_base64", encoded(normalizedIP))
                .put("conflicted_hosts_domain_choice_absent", true).put("conflicted_hosts_is_trusted_domain_isolation", false)
            closeCapture(); retainA("A_after_conflicted_hosts", finalWinner)
            report.put("original_A_deadline_unix_ms", originalD).put("actual_identity_subjourney_passed", true).put("experiment_passed", true)
            checkpoint("identity_port_literal_IP_UDP_final_A_warm_and_conflicted_hosts_IP_fallback_passed")
        } catch (error: Throwable) {
            failure = error; report.put("failure_class", error.javaClass.simpleName)
            runCatching { checkpoint("identity_original_failure_retained") }.exceptionOrNull()?.let(error::addSuppressed)
            throw error
        } finally {
            val problems = mutableListOf<Throwable>()
            runCatching { closeCapture() }.exceptionOrNull()?.let(problems::add)
            runCatching {
                retainClientCleanup(run, report)
                liveClients.remove(run, this)
                check(liveClients[run] == null) { "another exact run client owner remains" }
            }.exceptionOrNull()?.let(problems::add)
            runCatching {
                peer?.close(); peer?.snapshot()?.let { report.put("identity_peer_cleanup", it) }
            }.exceptionOrNull()?.let(problems::add)
            runCatching { requireOriginalIdentityResourcesClosed(run, report) }.exceptionOrNull()?.let(problems::add)
            report.put("identity_original_resources_verified", problems.isEmpty())
            runCatching { checkpoint("identity_original_resource_verdict_before_data_restore") }.exceptionOrNull()?.let(problems::add)
            // The report rejects shared.restore's final passed marker if exact original resources are unproved.
            runCatching { shared.restore(context, host, core, runtime, grants, wire, file, report, recovery = false, awaitFullResources = true) }.exceptionOrNull()?.let(problems::add)
            if (problems.isNotEmpty()) {
                val problem = problems.first(); problems.drop(1).filter { it !== problem }.forEach(problem::addSuppressed)
                report.put("cleanup", "failed").put("cleanup_failure_class", problem.javaClass.simpleName)
                runCatching { checkpoint("identity_cleanup_failed_exact_run_recovery_required") }
                if (failure != null) failure.addSuppressed(problem) else throw problem
            }
        }
    }

    @Test fun recoverExactInterruptedIdentityRunPreservesOriginalData() {
        val args = InstrumentationRegistry.getArguments()
        assumeTrue("exact owned identity recovery only", args.getString("netpilotScopedTargetIdentityRecovery") == "true")
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val run = Shared.runID(args); val file = Shared.checkpointFile(context, run)
        check(Shared.checkpointExists(file))
        val bytes = android.util.AtomicFile(file).readFully(); check(bytes.size in 1..Shared.MAX_REPORT)
        val report = IdentityCleanupReport(JSONObject(bytes.toString(Charsets.UTF_8)))
        check(report.getInt("schema_version") == 1 && report.getString("run_id") == run && report.getString("purpose") == "actual_same_MATCH_learning_key_identity_isolation")
        val actualMain = Shared.fileSHA256(File(context.applicationInfo.sourceDir))
        check(actualMain == args.getString("netpilotExpectedAppSHA256") && actualMain == report.getString("installed_apk_sha256"))
        report.put("cleanup_before_identity_recovery", report.getString("cleanup")).put("cleanup", "pending_identity_resource_recovery")
            .put("identity_original_resources_verified", false)
        Shared.checkpoint(file, report, "identity_recovery_rechecks_original_resource_proofs")
        NetpilotRuntime.setup(context)
        val problems = mutableListOf<Throwable>()
        val captureLabel = report.optString("capture_label")
        val captureCleanup = runCatching {
            check(!report.optBoolean("${captureLabel}_capture_started") || report.has("${captureLabel}_capture_begin")) {
                "original capture creation was pending without its exact token"
            }
            if (captureLabel.isNotEmpty() && report.has("${captureLabel}_capture_begin")) {
                val token = report.getJSONObject("${captureLabel}_capture_begin").getString("capture_token")
                val ended = if (report.has("${captureLabel}_capture_ended")) report.getJSONObject("${captureLabel}_capture_ended")
                    else json(Mihomo.endRouteSelectionDiagnosticCaptureJSON(token), 64 * 1024).also { report.put("${captureLabel}_capture_ended", it) }
                check(ended.getString("capture_token") == token && ended.getBoolean("closed") && ended.getBoolean("observer_released") &&
                    ended.getBoolean("timer_released") && ended.getLong("dropped_count") == 0L)
            }
        }
        captureCleanup.exceptionOrNull()?.let(problems::add)
        val clientCleanup = runCatching {
            val actual = liveClients[run]
            if (actual != null) {
                actual.retainClientCleanup(run, report)
                liveClients.remove(run, actual)
            } else if (report.has("identity_clients_cleanup")) {
                val retained = report.getJSONObject("identity_clients_cleanup")
                check(retained.getString("run_id") == run && retained.getBoolean("all_sockets_closed") && retained.getBoolean("all_workers_terminated"))
            } else if (report.optBoolean("identity_clients_registered") || report.optBoolean("negative_client_started") || report.optBoolean("UDP_client_started")) {
                error("original client objects/closure proof unavailable")
            }
            check(liveClients[run] == null) { "exact original client owner remains" }
        }
        clientCleanup.exceptionOrNull()?.let(problems::add)
        runCatching {
            val peer = OwnedScopedIdentitySocksPeer.closeExactRun(run)
            report.put("identity_recovery_peer", peer)
            if (peer.getBoolean("known")) report.put("identity_peer_cleanup", peer)
        }.exceptionOrNull()?.let(problems::add)
        runCatching { requireOriginalIdentityResourcesClosed(run, report) }.exceptionOrNull()?.let(problems::add)
        report.put("identity_original_resources_verified", problems.isEmpty())
        runCatching { Shared.checkpoint(file, report, "identity_recovery_original_resource_verdict_before_data_restore") }.exceptionOrNull()?.let(problems::add)
        runCatching {
            shared.restore(context, ProductionControlV1ConnectedTestClient(context), CoreControlV1ConnectedTestClient(context), TypedRuntimeTestClient(context),
                EnhancementGrantLifecycleConnectedTestClient(context), AndroidScopedPublicLearningInstrumentedTest.Wire(context, file, report), file, report, recovery = true, awaitFullResources = true)
        }.exceptionOrNull()?.let(problems::add)
        if (problems.isNotEmpty()) {
            val problem = problems.first(); problems.drop(1).filter { it !== problem }.forEach(problem::addSuppressed)
            report.put("cleanup", "unknown_identity_resources_after_interruption")
            runCatching { Shared.checkpoint(file, report, "identity_original_resources_or_data_restore_unproved") }.exceptionOrNull()?.let(problem::addSuppressed)
            throw problem
        }
        Shared.checkpoint(file, report, "identity_exact_recovery_complete_original_verdict_retained")
    }

    private data class Request(val label: String, val host: String, val port: Int, val protocol: String, val localPort: Int, val started: Long,
        val ended: Long, val resolvedIP: String = "")

    private fun negativeTCP(label: String, target: RuntimeTargetIdentity, node: String, rule: EnhancementGrantRuleChoice,
        source: RouteAuthoritySource, report: JSONObject, checkpoint: (String) -> Unit): Request {
        val socket = Socket()
        var task: FutureTask<Request>? = null
        var worker: Thread? = null
        var failure: Throwable? = null
        try {
            negativeSockets.add(socket)
            socket.soTimeout = 2_000
            socket.bind(InetSocketAddress(0))
            val started = System.currentTimeMillis(); val deadline = SystemClock.elapsedRealtime() + 8_000
            val localPort = socket.localPort
            fun remaining(): Int = (deadline - SystemClock.elapsedRealtime()).also { check(it > 0 && !Thread.currentThread().isInterrupted) }.toInt()
            val actualTask = FutureTask<Request> {
                val address = if (target.kind == "ipv4") OwnedScopedIdentitySocksPeer.numericIPv4(target.value) else InetAddress.getByName(target.value)
                socket.connect(InetSocketAddress(address, target.port), remaining())
                remaining(); socket.getOutputStream().write(0); socket.getOutputStream().flush()
                val request = Request(label, target.value, target.port, "tcp", localPort, started, System.currentTimeMillis(), address.hostAddress!!)
                val native = flow(request, node, rule, source, "DIRECT")
                report.put("${label}_actual_native_flow", native)
                if (target.kind == "ipv4") check(native.getJSONObject("metadata").optString("host").isEmpty()) { "literal IP acquired a DOMAIN hint" }
                request
            }
            task = actualTask
            val actualWorker = Thread(actualTask, "owned-identity-client-$label").apply { isDaemon = true }
            worker = actualWorker
            negativeWorkers.add(actualWorker)
            report.put("negative_client_started", true)
            checkpoint("${label}_one_new_unbound_Main_UID_TCP_request_pending"); actualWorker.start()
            val result = actualTask.get(remaining().toLong(), TimeUnit.MILLISECONDS)
            report.getJSONArray("identity_requests").put(JSONObject().put("label", label).put("local_port", localPort).put("destination_port", target.port)
                .put("started_unix_ms", started).put("ended_unix_ms", System.currentTimeMillis()).put("literal_no_DNS_SNI_Host", target.kind == "ipv4")
                .put("resolved_connect_IP", result.resolvedIP).put("application_bytes_written", 1).put("TLS_HTTP_business_success_claimed", false))
            return result.copy(ended = System.currentTimeMillis())
        } catch (error: Throwable) {
            failure = error
            throw error
        } finally {
            val cleanup = runCatching {
                try { task?.cancel(true) }
                finally {
                    try { socket.close() }
                    finally { worker?.let { if (it.isAlive) it.join(1_000) } }
                }
                check(socket.isClosed && worker?.isAlive != true) { "negative client worker/socket did not terminate" }
            }.exceptionOrNull()
            if (cleanup != null) {
                if (failure != null) failure.addSuppressed(cleanup) else throw cleanup
            }
        }
    }

    private fun flow(request: Request, node: String, rule: EnhancementGrantRuleChoice, source: RouteAuthoritySource, expectedMember: String): JSONObject {
        val deadline = SystemClock.elapsedRealtime() + 2_000
        do {
            val value = json(Mihomo.connectionsJSON(), 2 * 1024 * 1024)
            val all = if (value.isNull("connections")) JSONArray() else value.getJSONArray("connections")
            val actual = (0 until all.length()).map(all::getJSONObject).filter { row -> row.getJSONObject("metadata").let {
                it.optInt("sourcePort") == request.localPort && it.optInt("destinationPort") == request.port && it.optString("network").equals(request.protocol, true)
            } }
            if (actual.isNotEmpty()) {
                check(actual.size == 1)
                val row = actual.single(); val metadata = row.getJSONObject("metadata"); val chain = row.getJSONArray("chains")
                check(metadata.getString("type").equals("TUN", true) && metadata.getString("routeRuleFingerprint") == rule.ruleFingerprint &&
                    metadata.getString("routeOriginalAdapter") == node && metadata.optBoolean("routeRuleIndexKnown") &&
                    (0 until chain.length()).map(chain::getString).contains(expectedMember))
                return JSONObject().put("id", row.getString("id")).put("chains", chain).put("metadata", metadata)
                    .put("observed_owner_source_base64", encoded(source))
            }
            SystemClock.sleep(10)
        } while (SystemClock.elapsedRealtime() < deadline)
        error("actual correlated TUN flow absent; no caller identity or SOCKS receipt substitution")
    }

    private fun identity(kind: String, value: String, port: Int, protocol: String) = RuntimeTargetIdentity.newBuilder().setKind(kind).setValue(value)
        .setPort(port).setProtocol(protocol).setFamily(if (kind == "ipv4") "ipv4" else "any").build()
    private fun encoded(value: MessageLite) = Shared.encoded(value.toByteArray())
    private fun json(value: String, maximum: Int): JSONObject { check(value.toByteArray().size in 1..maximum); return JSONObject(value) }
    private fun publicIPv4(value: String): InetAddress = OwnedScopedIdentitySocksPeer.numericIPv4(value).also {
        check(!it.isAnyLocalAddress && !it.isLoopbackAddress && !it.isSiteLocalAddress && !it.isLinkLocalAddress && !it.isMulticastAddress)
    }

    private fun closeClients(run: String): JSONObject {
        val problems = mutableListOf<Throwable>()
        negativeSockets.forEach { socket -> runCatching { socket.close() }.exceptionOrNull()?.let(problems::add) }
        udpSockets.forEach { socket -> runCatching { socket.close() }.exceptionOrNull()?.let(problems::add) }
        negativeWorkers.forEach { worker -> runCatching { worker.interrupt(); if (worker.isAlive) worker.join(1_000) }.exceptionOrNull()?.let(problems::add) }
        val evidence = JSONObject().put("run_id", run).put("socket_count", negativeSockets.size).put("worker_count", negativeWorkers.size)
            .put("udp_socket_count", udpSockets.size).put("all_udp_sockets_closed", udpSockets.all { it.isClosed })
            .put("all_sockets_closed", negativeSockets.all { it.isClosed }).put("all_workers_terminated", negativeWorkers.none { it.isAlive })
        runCatching { check(evidence.getBoolean("all_sockets_closed") && evidence.getBoolean("all_udp_sockets_closed") && evidence.getBoolean("all_workers_terminated")) }
            .exceptionOrNull()?.let(problems::add)
        if (problems.isNotEmpty()) {
            val problem = problems.first(); problems.drop(1).filter { it !== problem }.forEach(problem::addSuppressed)
            throw problem
        }
        return evidence
    }

    private fun retainClientCleanup(run: String, report: JSONObject) {
        val evidence = closeClients(run)
        report.put("identity_clients_cleanup", evidence)
        if (report.optBoolean("UDP_client_started") && evidence.getInt("udp_socket_count") == 1) {
            report.put("UDP_client_socket_closed", evidence.getBoolean("all_udp_sockets_closed"))
        }
    }

    private fun requireOriginalIdentityResourcesClosed(run: String, report: JSONObject) {
        val captureLabels = report.keys().asSequence().filter { it.endsWith("_capture_started") || it.endsWith("_capture_begin") }
            .map { it.substringBeforeLast("_capture_") }.toSet()
        captureLabels.forEach { label ->
            val begun = report.getJSONObject("${label}_capture_begin")
            val ended = report.getJSONObject("${label}_capture_ended")
            check(ended.getString("capture_token") == begun.getString("capture_token") && ended.getBoolean("closed") &&
                ended.getBoolean("observer_released") && ended.getBoolean("timer_released") && ended.getLong("dropped_count") == 0L)
        }
        if (report.optBoolean("identity_clients_registered") || report.optBoolean("negative_client_started") || report.optBoolean("UDP_client_started") || report.has("identity_clients_cleanup")) {
            val clients = report.getJSONObject("identity_clients_cleanup")
            check(clients.getString("run_id") == run && clients.getBoolean("all_sockets_closed") && clients.getBoolean("all_workers_terminated"))
            if (report.optBoolean("UDP_client_started")) {
                check(clients.getInt("udp_socket_count") == 1 && clients.getBoolean("all_udp_sockets_closed") && report.getBoolean("UDP_client_socket_closed"))
            }
        }
        if (report.optBoolean("UDP_received_owned_receipt")) check(report.getBoolean("UDP_client_socket_closed"))
        if (report.optBoolean("identity_peer_attempted") || report.has("owned_peer") || report.optJSONObject("identity_recovery_peer")?.optBoolean("known") == true) {
            val peer = report.getJSONObject("identity_peer_cleanup")
            check(peer.getString("run_id") == run && peer.getBoolean("server_closed") && peer.getBoolean("workers_terminated") &&
                peer.getInt("active_control_sockets") == 0 && peer.getInt("active_udp_sockets") == 0 && peer.isNull("failure_class"))
            if (report.optBoolean("UDP_received_owned_receipt")) {
                val controls = peer.getJSONArray("connections")
                val association = (0 until controls.length()).map(controls::getJSONObject).filter { it.optInt("command") == 3 }
                check(association.size == 1 && association.single().getBoolean("authentication_accepted") &&
                    association.single().getInt("response_status") == 0 && association.single().getBoolean("response_written") &&
                    association.single().getBoolean("socket_closed") && association.single().getBoolean("relay_closed") &&
                    association.single().getBoolean("relay_worker_terminated") && !association.single().has("failure_class"))
                val packets = peer.getJSONArray("udp_packets")
                check(packets.length() == 1)
                val packet = packets.getJSONObject(0)
                check(packet.getInt("association") == association.single().getInt("ordinal") && !packet.has("failure_class"))
            }
        }
    }

    private class IdentityCleanupReport(retained: JSONObject? = null) : JSONObject() {
        init {
            if (retained != null) {
                val keys = retained.keys()
                while (keys.hasNext()) { val key = keys.next(); super.put(key, retained.get(key)) }
            }
        }
        override fun put(name: String, value: Any?): JSONObject {
            check(name != "cleanup" || value != "passed" || optBoolean("identity_original_resources_verified")) {
                "exact original identity resources are unproved; restored data cannot finalize cleanup"
            }
            return super.put(name, value)
        }
    }

    private companion object { val liveClients = ConcurrentHashMap<String, AndroidScopedTargetIdentityIsolationInstrumentedTest>() }
}
