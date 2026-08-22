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
import io.nekohasekai.mihomo.Mihomo
import java.io.File
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assume.assumeTrue
import org.junit.Test
import org.junit.runner.RunWith
import app.netpilot.android.AndroidScopedPublicLearningInstrumentedTest.Companion as Shared

/**
 * Opt-in real public TCP/TLS/HTTP sample expiry under the SAME committed RULE grant.
 * The native inspection child is genuinely recaptured under its observed existing parent;
 * production Core OP133 prepares the shared learner and replaces the native collection by CAS.
 * Pure installed-collection metadata supplies the actual capture references, without
 * temporary-route preparation, new confirmation, active probe, raw reload or cache restore.
 * Metadata is not permission: normal Core OP133 and current native status independently
 * validate the existing grant/source and replacement collection.
 * OP162 exposes no raw per-event expiry list. Freeze its original post-ACK page plus this
 * producer's policy TTL as a conservative all-original-facts-expired-by bound, not an exact
 * last-event deadline. No target traffic is sent while real time crosses that fixed bound.
 * Unchanged raw cacheRevision, the subsequent native health-empty reason and one actual cold
 * request independently prove natural loss of old ranking health. This is one F5/P08 case.
 */
@RunWith(AndroidJUnit4::class)
class AndroidScopedTargetNaturalExpiryInstrumentedTest {
    private val shared = AndroidScopedPublicLearningInstrumentedTest()

    @Test fun originalTargetDeadlineExpiresWhileSameGrantAndFreshSourceRemainCurrent() {
        // New, undispatched P08 case: freeze its existing 480/360/120 contract once.
        val enteredElapsed = SystemClock.elapsedRealtime()
        val entryDeadline = enteredElapsed + 480_000L
        val businessDeadline = entryDeadline - 120_000L
        val args = InstrumentationRegistry.getArguments()
        assumeTrue("dedicated genuine same-grant natural target expiry only",
            args.getString("netpilotScopedTargetNaturalExpiry") == "true")
        val run = Shared.runID(args)
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val origin = AndroidScopedControlledOrigin.load(context, args, run)
        val targetHost = origin?.endpoint("gamma")?.host ?: Shared.HOST
        val targetPort = origin?.endpoint("gamma")?.port ?: 443
        val file = Shared.checkpointFile(context, run)
        check(!Shared.checkpointExists(file)) { "fresh exact run required; interruptions use the existing exact-run recovery" }
        val mainSHA = Shared.fileSHA256(File(context.applicationInfo.sourceDir))
        check(mainSHA == args.getString("netpilotExpectedAppSHA256")) { "exact installed Main identity is required" }
        check(VpnService.prepare(context) == null)
        NetpilotRuntime.setup(context)
        val host = ProductionControlV1ConnectedTestClient(context)
        val core = CoreControlV1ConnectedTestClient(context)
        val runtime = TypedRuntimeTestClient(context)
        val grants = EnhancementGrantLifecycleConnectedTestClient(context)
        val before = shared.catalog(core)
        val original = before.profilesList.single { it.id == before.activeProfileId }
        check(before.profilesList.sortedWith(compareByDescending<ProfileSummary> { it.updatedUnixSeconds }.thenBy { it.id }).first().id == original.id)
        shared.stopped(host, requireResources = true, absoluteDeadline = businessDeadline)
        val manager = context.getSystemService(Context.CONNECTIVITY_SERVICE) as ConnectivityManager
        val underlay = checkNotNull(manager.activeNetwork)
        val caps = checkNotNull(manager.getNetworkCapabilities(underlay))
        check(caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET) &&
            caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_VALIDATED) && !caps.hasTransport(NetworkCapabilities.TRANSPORT_VPN))
        val preferences = host.uiPreferences()
        val report = JSONObject().put("schema_version", 1).put("run_id", run)
            .put("purpose", "same_grant_original_target_sample_natural_expiry_with_independent_current_source")
            .put("schema_fingerprint", SchemaMetadata.SCHEMA_FINGERPRINT).put("installed_apk_sha256", mainSHA)
            .put("original_active_profile_id", original.id).put("original_was_running", false)
            .put("original_preferences_sha256", Shared.preferenceHash(preferences))
            .put("original_profiles", shared.protectedProfiles(host, core, runtime, grants, before))
            .put("original_documents", shared.documents(context))
            .put("exchanges", JSONArray()).put("cache_page_exchanges", JSONArray()).put("public_requests", JSONArray())
            .put("native_flows", JSONArray()).put("natural_expiry_source_exchanges", JSONArray())
            .put("cleanup", "pending").put("experiment_passed", false).put("active_probes", 0).put("client_retries", 0)
            .put("new_confirmations_after_seed", 0).put("whole_goal_accepted", false).put("P08_accepted", false)
            .put("scoped_budget_boot_count", android.provider.Settings.Global.getInt(context.contentResolver, android.provider.Settings.Global.BOOT_COUNT).also { check(it >= 0) })
            .put("scoped_entry_started_elapsed_ms", enteredElapsed).put("scoped_entry_budget_ms", 480_000L)
            .put("scoped_entry_deadline_elapsed_ms", entryDeadline).put("scoped_business_deadline_elapsed_ms", businessDeadline)
            .put("new_undispatched_case_budget_contract", "480000/360000/120000; no prior experiment changed")
        origin?.let { report.put("controlled_origin", it.facts()) }
        fun checkpoint(stage: String) {
            Shared.checkpoint(file, report, stage)
            Os.chmod(file.absolutePath, 0b110000000)
        }
        checkpoint("natural_expiry_original_state_retained")
        val wire = AndroidScopedPublicLearningInstrumentedTest.Wire(context, file, report, absoluteDeadline = businessDeadline)
        var peer: OwnedScopedConnectRejectProxy? = null
        var captureToken: String? = null
        var captureCleanupUnknown = false
        var failure: Throwable? = null
        fun closeCapture() {
            captureToken?.let { token ->
                val ended = boundedJSON(Mihomo.endRouteSelectionDiagnosticCaptureJSON(token), 64 * 1024)
                report.put("${report.optString("capture_label")}_capture_ended", ended)
                check(ended.getString("capture_token") == token && ended.getBoolean("closed") &&
                    ended.getBoolean("observer_released") && ended.getBoolean("timer_released") && ended.getLong("dropped_count") == 0L)
                captureToken = null
                captureCleanupUnknown = false
            }
            check(!captureCleanupUnknown) { "native observer/timer cleanup unknown" }
        }
        try {
            val calibration = (origin?.probe("gamma") ?: AndroidScopedPublicResponseProbe()).request("natural_expiry_calibration", literalIPv4 = origin?.peer?.directIPv4, absoluteDeadline = businessDeadline)
            report.getJSONArray("public_requests").put(scopedPublicResponseJSON(calibration).put("role", "public_content_calibration"))
            checkpoint("natural_expiry_calibration_retained")
            shared.full(calibration)
            check(manager.activeNetwork == underlay)
            val address = checkNotNull(calibration.resolvedConnectIP)
            check(address.matches(Regex("[0-9.]{7,15}")))
            val expectedSHA = checkNotNull(calibration.observedBodySHA256)
            val probe = origin?.probe("gamma") ?: AndroidScopedPublicResponseProbe(expectedSHA)
            val ownedPeer = OwnedScopedConnectRejectProxy(run, address, approvedDomains = setOf(targetHost), controlled = origin,
                absoluteBusinessDeadlineElapsedMS = businessDeadline).also { peer = it }
            val yaml = shared.fixtureYAML(run, ownedPeer.port, address, origin).lineSequence()
                .filterNot { it.trimStart().startsWith("- IP-CIDR,") }.joinToString("\n")
            val sourceName = "scoped-target-natural-expiry-$run.yaml"
            report.put("fixture_source_name", sourceName).put("fixture_content_sha256", "sha256:" + Shared.sha256(yaml.toByteArray()))
                .put("calibrated_public_ipv4", address).put("calibrated_body_sha256", expectedSHA).put("owned_proxy", ownedPeer.snapshot())
            checkpoint("natural_expiry_exact_fixture_identity_before_save")
            origin?.requireCurrent()
            val fixture = wire.saveFixture(sourceName, yaml)
            check(!report.getJSONObject("original_profiles").has(fixture))
            report.put("fixture_profile_id", fixture)
            checkpoint("natural_expiry_owned_fixture_saved")
            val scope = AppVpnScope.newBuilder().setMode(AppVpnScopeMode.APP_VPN_SCOPE_MODE_INCLUDE).addPackageNames(context.packageName).build()
            wire.mutate("natural_expiry_main_uid_scope", ExecuteRequest.newBuilder().setUpdateAppVpnScope(UpdateAppVpnScopeRequest.newBuilder()
                .setProfileId(fixture).setScope(scope).setExpectedConfigurationRevision(host.appVpnScope(fixture).configurationRevision)).build(),
                Operation.OPERATION_UPDATE_APP_VPN_SCOPE)
            check(host.appVpnScope(fixture).scope == scope)
            origin?.requireCurrent()
            wire.start(fixture, preferences.smartRouting)
            val running = shared.running(host, fixture, businessDeadline)
            val session = running.lifecycle.session.session
            val artifact = running.lifecycle.artifactApply.appliedArtifact
            val network = checkNotNull(AndroidRoutingNetworkContextAuthority.snapshot())
            val source = shared.awaitSource(host, fixture, artifact.configSha256, businessDeadline)
            val dns = checkNotNull(AndroidDNSCaptureStatus.decode(AndroidNativeDNSCapture.status()).source)
            val config = runtime.runtimeConfig(fixture)
            check(dns.ownerEpoch == source.ownerEpoch && dns.artifactSHA256 == source.artifactSha256 &&
                dns.androidNetworkGeneration == network.androidNetworkGeneration && dns.networkGeneration == network.revision && dns.dnsEpoch == network.dnsEpoch)
            val physical = checkNotNull(AndroidVpnProcessController.dataPlaneEvidenceBundle()).resources
            check(physical?.let { it.tunOpen && !it.selfExcludedFromVpn && it.declaredOwner?.artifact?.configSHA256 == artifact.configSha256 } == true)
            val applied = checkNotNull(AndroidNetpilotPlatformStateProcessRuntime.acquiredOrNull()).repository.snapshotAuthority().tunnelSession
            check(applied != null && applied.profileID == fixture && applied.ref.token == session.ref.opaqueId &&
                applied.ref.generation == session.ref.generation && applied.revision == session.revision &&
                Shared.sha256(checkNotNull(applied.config).toByteArray()) == artifact.configSha256)
            report.put("fixture_configuration_revision", config.configurationRevision).put("source_base64", encoded(source))
                .put("network_base64", encoded(network.toProto())).put("dns_source_base64", encoded(dns.toProto()))
                .put("session_base64", encoded(session)).put("artifact_base64", encoded(artifact))
            fun unchanged() {
                check(SystemClock.elapsedRealtime() < businessDeadline && !Thread.currentThread().isInterrupted) { "original business budget exhausted; cleanup only" }
                origin?.requireCurrent()
                val now = host.tunnelStatus()
                check(now.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING && now.lifecycle.profileId == fixture &&
                    now.lifecycle.session.session == session && now.lifecycle.artifactApply.appliedArtifact == artifact &&
                    now.runtime.monitor.hasRouteAuthoritySource() && now.runtime.monitor.routeAuthoritySource == source)
                check(AndroidRoutingNetworkContextAuthority.snapshot() == network &&
                    AndroidDNSCaptureStatus.decode(AndroidNativeDNSCapture.status()).source == dns &&
                    runtime.runtimeConfig(fixture).configurationRevision == config.configurationRevision && host.appVpnScope(fixture).scope == scope &&
                    Shared.preferenceHash(host.uiPreferences()) == report.getString("original_preferences_sha256"))
            }
            val target = RuntimeTargetIdentity.newBuilder().setKind("domain").setValue(targetHost).setPort(targetPort).setProtocol("tcp").setFamily("any").build()
            fun choices(label: String): ReadEnhancementGrantChoicesResponse {
                val current = runtime.runtimeConfig(fixture)
                val request = ReadEnhancementGrantChoicesRequest.newBuilder().setProfileId(fixture).setExpectedStateVersion(current.stateVersion)
                    .setExpectedConfigurationRevision(config.configurationRevision).setExpectedArtifactSha256(source.artifactSha256)
                    .setExpectedOwnerEpoch(source.ownerEpoch).setKind(EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_RULE).setLimit(32)
                return wire.read(label, ExecuteRequest.newBuilder().setReadEnhancementGrantChoices(request).build()).readEnhancementGrantChoices.also {
                    check(it.profileId == fixture && it.configurationRevision == config.configurationRevision && it.nextOffset == it.totalChoices)
                }
            }
            val ruleChoices = choices("natural_expiry_RULE_choices")
            val rule = ruleChoices.rulesList.single { it.kind.equals("DOMAIN", true) && it.value == targetHost }
            check(rule.descriptorKnown && !rule.disabled && !rule.adapterIsGroup && rule.originalAdapter == Shared.NODE)
            val review = wire.read("natural_expiry_seed_review", ExecuteRequest.newBuilder().setPreviewEnhancementGrant(PreviewEnhancementGrantRequest.newBuilder()
                .setProfileId(fixture).setExpectedStateVersion(ruleChoices.sourceStateVersion).setExpectedConfigurationRevision(config.configurationRevision)
                .setCatalogIdentitySha256(ruleChoices.catalogIdentitySha256).setRule(EnhancementGrantRuleReference.newBuilder().setBindingOrdinal(rule.bindingOrdinal))
                .setPermissions(EnhancementGrantPermissionIntent.newBuilder().setProxyToDirect(true).setDirectToProxy(false)
                    .setWithinOriginalGroup(false).setActiveProbe(false).setHedge(false))).build()).previewEnhancementGrant.review
            shared.permissions(review.permissions)
            val confirm = wire.mutate("natural_expiry_ONLY_seed_confirm", ExecuteRequest.newBuilder().setConfirmEnhancementGrant(ConfirmEnhancementGrantRequest.newBuilder()
                .setProfileId(fixture).setReviewId(review.reviewId).setReviewSha256(review.reviewSha256)
                .setExpectedCollectionRevision(review.collectionRevision).setExpectedSlotRevision(review.slotRevision)).build(),
                Operation.OPERATION_CONFIRM_ENHANCEMENT_GRANT).confirmEnhancementGrant
            val granted = grants.readGrants(fixture)
            val slot = granted.slotsList.single()
            check(slot.desiredState == "active" && slot.record.recordId == confirm.result.recordId && slot.record.scope == review.scope &&
                slot.scopeSha256 == review.scopeSha256 && slot.record.identitySha256 == confirm.result.recordSha256 && slot.record.origin == "explicit_review_confirm")
            val initialStatus = shared.awaitGrantInstalled(host, network, source)
            report.put("original_grant_slot_base64", encoded(slot)).put("original_grant_collection_revision", granted.collectionRevision)
                .put("original_granted_status_base64", encoded(initialStatus)).put("original_rule_base64", encoded(rule))
            fun sameGrant() {
                val actual = grants.readGrants(fixture)
                check(actual.collectionRevision == granted.collectionRevision && actual.slotsList == granted.slotsList)
            }
            fun status(label: String): ScopedEnhancementExecutionStatus {
                unchanged(); sameGrant()
                val s = host.tunnelStatus().runtime.monitor.scopedEnhancement
                shared.sameScopedAuthority(initialStatus, s)
                check(s.scopeCount == 1)
                report.put("${label}_status_base64", encoded(s))
                return s
            }
            fun cache(label: String): EnhancementGrantLifecycleConnectedTestClient.TargetCacheSnapshot {
                unchanged(); sameGrant()
                return grants.readTargetCache(RuntimeEnhancementTargetCachePageFirst.newBuilder().setProfileId(fixture).setTarget(target).setPageSize(2).build()) { page ->
                    report.getJSONArray("cache_page_exchanges").put(JSONObject().put("label", label)
                        .put("request_base64", encoded(page.request)).put("response_base64", encoded(page.response)))
                    checkpoint("${label}_frozen_original_OP162_page_retained")
                }
            }
            check(cache("natural_expiry_before_cold").entries.isEmpty())
            fun beginCapture(label: String) {
                check(captureToken == null && !captureCleanupUnknown)
                captureCleanupUnknown = true
                val raw = boundedJSON(Mihomo.beginRouteSelectionDiagnosticCaptureJSON(source.ownerEpoch, source.artifactSha256), 64 * 1024)
                val token = raw.getString("capture_token")
                check(token.matches(Regex("rsdc1:[0-9a-f]{32}")))
                captureToken = token
                val actualSource = raw.getJSONObject("begin_source")
                check(actualSource.getLong("native_epoch") == initialStatus.nativeEpoch &&
                    actualSource.getString("rule_revision") == initialStatus.ruleRevision && actualSource.getString("proxy_revision") == initialStatus.proxyRevision)
                report.put("capture_label", label).put("${label}_capture_begin", raw)
                checkpoint("${label}_real_native_capture_started")
            }
            fun capture(label: String): JSONObject {
                val raw = boundedJSON(Mihomo.readRouteSelectionDiagnosticCaptureJSON(checkNotNull(captureToken)), 64 * 1024)
                check(raw.getString("capture_token") == captureToken && raw.getString("owner_epoch") == source.ownerEpoch &&
                    raw.getString("artifact_sha256") == source.artifactSha256 && raw.getLong("dropped_count") == 0L)
                report.put("${label}_capture_read", raw)
                return raw
            }
            fun request(label: String, connects: Int): AndroidScopedPublicResponseProbe.Report {
                unchanged(); sameGrant(); beginCapture(label)
                val a = ownedPeer.settledSnapshot()
                checkpoint("${label}_one_original_public_request_pending")
                val row = probe.request(label, onTLSVerified = { value ->
                    report.getJSONArray("native_flows").put(shared.captureFlow(value, rule, source, absoluteDeadline = businessDeadline))
                }, absoluteDeadline = businessDeadline)
                val b = ownedPeer.settledSnapshot()
                report.getJSONArray("public_requests").put(scopedPublicResponseJSON(row).put("proxy_before", a).put("proxy_after", b))
                checkpoint("${label}_actual_TLS_HTTP_body_EOF_and_peer_retained")
                shared.settled(row); shared.full(row); unchanged(); sameGrant()
                val first = a.getInt("accepted_connections"); val last = b.getInt("accepted_connections")
                check(last - first == connects) { "actual original CONNECT count differs" }
                for (i in first until last) b.getJSONArray("connections").getJSONObject(i).let {
                    check(it.getBoolean("approved_run_header") && it.getBoolean("approved_authority") && it.getBoolean("response_written") &&
                        it.getBoolean("socket_closed") && it.getInt("response_status") == 502 && it.getString("authority") == "${targetHost}:$targetPort" &&
                        it.getInt("upstream_connections") == 0 && it.getInt("business_forwarded_bytes") == 0 &&
                        it.getLong("started_unix_ms") in row.startedUnixMS - 250..checkNotNull(row.endedUnixMS) + 250)
                }
                return row
            }
            fun nativeRows(value: JSONObject, row: AndroidScopedPublicResponseProbe.Report): List<JSONObject> {
                val values = value.getJSONArray("rows"); val begin = value.getJSONObject("begin_source")
                return (0 until values.length()).map(values::getJSONObject).filter {
                    it.getInt("source_port") == row.applicationLocalPort && it.getInt("destination_port") == targetPort && it.getString("network") == "tcp" &&
                        it.getString("rule_fingerprint") == rule.ruleFingerprint && it.getInt("rule_index") == rule.ruleIndex &&
                        it.getBoolean("source_matches_begin") && it.getBoolean("owner_same_at_observation") && it.getJSONObject("source").toString() == begin.toString() &&
                        it.getLong("started_unix_ns") / 1_000_000 >= row.startedUnixMS - 250 &&
                        it.getLong("finished_unix_ns") >= it.getLong("started_unix_ns")
                }
            }
            fun learned(label: String, row: AndroidScopedPublicResponseProbe.Report, cold: Boolean,
                oldIDs: Set<String> = emptySet(), expired: Boolean = false): EnhancementGrantLifecycleConnectedTestClient.TargetCacheSnapshot {
                val until = minOf(businessDeadline, SystemClock.elapsedRealtime() + 8_000)
                do {
                    val read = cache(label)
                    check(read.entries.size <= 1)
                    val entry = read.entries.singleOrNull()
                    if (entry != null && shared.sourceMatches(entry, slot, review, ruleChoices, rule, source, config, dns, initialStatus)) {
                        val adopted = entry.transfer.adoptionsList.filter { shared.inWindow(it, row) }
                        val good = adopted.singleOrNull { it.stage == "transport_closed" && it.adapterChainList == listOf("DIRECT") &&
                            it.uploadBytes > 0L && it.downloadBytes > 0L && it.attemptId !in oldIDs }
                        val bad = adopted.filter { it.stage == "adapter_error" && it.attemptId !in oldIDs }
                        val valid = good != null && if (cold) bad.size == 1 && bad.single().selection.rankBasis == "original_rule_preferred" &&
                            bad.single().selection.actualAttemptLane == "rank_selected" && bad.single().uploadBytes == 0L && bad.single().downloadBytes == 0L &&
                            good.selection.actualAttemptLane == "ordered_prebusiness_fallback" && good.candidateIdentity != bad.single().candidateIdentity &&
                            good.selection.selectedCandidateIdentity == bad.single().candidateIdentity
                        else bad.isEmpty() && good.selection.actualAttemptLane == "rank_selected" && good.selection.selectedCandidateIdentity == good.candidateIdentity &&
                            good.selection.rankBasis != "original_rule_preferred"
                        if (valid && good != null) {
                            val diagnostic = capture(label)
                            val rows = nativeRows(diagnostic, row)
                            val digest = if (good.candidateIdentity.startsWith("sha256:")) good.candidateIdentity else
                                "sha256:" + Shared.sha256(("route-selection-diagnostic-candidate-v1\u0000" + good.candidateIdentity).toByteArray())
                            val ack = rows.filter { it.getString("event_kind") == "scoped_observation_return" && it.getString("outcome_stage") == "mobile_terminal_settled" &&
                                it.getBoolean("stage_accepted_known") && it.getBoolean("stage_accepted") && it.getBoolean("connection_closed_known") &&
                                it.getBoolean("connection_closed") && it.getString("candidate_sha256") == digest }
                            val selection = rows.filter { it.getString("event_kind") == "selection_return" }
                            check(ack.size <= 1 && selection.size <= 1) { "ambiguous original native ACK/selection correlation" }
                            report.put("${label}_native_ACK_count", ack.size).put("${label}_selection_count", selection.size)
                            checkpoint("${label}_raw_facts_and_actual_native_ACK_observed")
                            if (ack.size == 1 && selection.size == 1) {
                                val selected = selection.single()
                                if (expired) check(selected.getString("plan_stage") in setOf("scoped_learning_read_health_empty", "scoped_learning_read_health_expired") &&
                                    selected.getString("rank_basis") == "original_rule_preferred")
                                else if (!cold) check(selected.getString("plan_stage") == "scoped_learning_read_accepted" && selected.getString("rank_basis") != "original_rule_preferred")
                                report.put("${label}_entry_base64", encoded(entry))
                                closeCapture()
                                return read
                            }
                        }
                    }
                    SystemClock.sleep(100)
                } while (SystemClock.elapsedRealtime() < until)
                error("actual original learning, selection and native ACK missing within bounded budget")
            }
            val cold = request("natural_expiry_seed_cold", 1)
            val coldRead = learned("natural_expiry_seed_cold", cold, true)
            val coldIDs = coldRead.entries.single().transfer.adoptionsList.map { it.attemptId }.toSet()
            val warm = request("natural_expiry_seed_warm", 0)
            val warmRead = learned("natural_expiry_seed_warm", warm, false, coldIDs)
            // Freeze a real OP162 page AFTER both original terminal ACKs and observer release.
            // OP162 exposes reduced summaries/counts, not every raw Event deadline. Its
            // snapshot clock upper-bounds the admitted original observations below.
            val frozenRead = cache("natural_expiry_original_post_ACK_frozen_page")
            check(frozenRead.first.cacheRevision == warmRead.first.cacheRevision)
            val baseline = frozenRead.entries.single()
            shared.sameScopedLearningReadFacts(report, "post_ACK_original_facts", warmRead.entries.single(), baseline)
            val winner = shared.freezeScopedLearningWinner(report, "natural_expiry_original_winner", baseline)
            val frozenAt = frozenRead.first.snapshotUnixMs
            check(frozenAt > 0L && frozenAt <= System.currentTimeMillis() && baseline.observedAtUnixMs in 1L..frozenAt)
            check(baseline.pathsCount > 0 && baseline.pathsList.all {
                it.summary.lastObservedUnixMs in 1L..frozenAt && it.summary.validUntilUnixMs > frozenAt && it.summary.state != "cooling"
            })
            check(baseline.transfer.adoptionsList.isNotEmpty() && baseline.transfer.adoptionsList.all { it.observedAtUnixMs in 1L..frozenAt })
            check(baseline.setupPriorsList.all { it.lastObservedUnixMs in 1L..frozenAt } &&
                baseline.responseStartPriorsList.all { it.lastObservedUnixMs in 1L..frozenAt })
            for ((label, row) in listOf("natural_expiry_seed_cold" to cold, "natural_expiry_seed_warm" to warm)) {
                val captured = nativeRows(report.getJSONObject("${label}_capture_read"), row)
                check(captured.isNotEmpty() && captured.all { it.getLong("finished_unix_ns") / 1_000_000 in 1L..frozenAt }) {
                    "the original frozen page must follow every captured original ACK/observation"
                }
            }
            // This bound is pinned to this reviewed producer's actual policy, NOT a
            // replacement event deadline or an execution-lease TTL. Core creates scoped
            // facts with routing.DefaultTargetEvidenceLimits().TTLMS = 300000, using
            // observed/finished times; established flow health is additionally capped by
            // its original positiveUntil and DNS. DNS may shorten, never extend it.
            val originalPolicyTTLMS = 300_000L
            val allExpiredBy = Math.addExact(frozenAt, originalPolicyTTLMS)
            check(baseline.pathsList.all { it.summary.validUntilUnixMs <= allExpiredBy } &&
                baseline.setupPriorsList.all { it.validUntilUnixMs <= allExpiredBy } &&
                baseline.responseStartPriorsList.all { it.validUntilUnixMs <= allExpiredBy })
            check(winner.path.summary.validUntilUnixMs > initialStatus.validUntilUnixMs) { "settled learning still inherits the original short execution lease" }
            val refreshAt = allExpiredBy - 10_000L
            // All positive/mixed original rows must still be intact when we check the
            // final pre-bound page; no minimum summary is treated as all-events expiry.
            check(baseline.pathsList.all { it.summary.validUntilUnixMs > refreshAt } &&
                baseline.setupPriorsList.all { it.validUntilUnixMs > refreshAt } &&
                baseline.responseStartPriorsList.all { it.validUntilUnixMs > refreshAt }) {
                "actual seed observations do not fit the fixed final-current-cohort observation window; do not replay or extend facts"
            }
            val finalRequestAndAckReserveMS = AndroidScopedPublicResponseProbe.ABSOLUTE_BUDGET_MS + 8_000L + 5_000L
            check(allExpiredBy > System.currentTimeMillis() &&
                allExpiredBy - System.currentTimeMillis() + finalRequestAndAckReserveMS < businessDeadline - SystemClock.elapsedRealtime()) {
                "the original 360s business budget cannot cover the real policy bound plus final HTTP/ACK; cleanup only"
            }
            report.put("conservative_all_original_facts_expired_by", allExpiredBy)
                .put("original_frozen_snapshot_unix_ms", frozenAt).put("original_fact_policy_TTL_upper_bound_ms", originalPolicyTTLMS)
                .put("fact_policy_source", "internal/routing/target_evidence_types.go DefaultTargetEvidenceLimits; scopedPassiveFactDeadline; original flow positiveUntil/DNS only shorten")
                .put("exact_last_event_deadline_exposed_by_OP162", false).put("summary_minimum_used_as_all_events_expiry", false)
                .put("original_sample_entry_base64", encoded(baseline)).put("original_raw_cache_revision", frozenRead.first.cacheRevision)
                .put("original_winner_deadline_unix_ms", winner.path.summary.validUntilUnixMs)
                .put("final_HTTP_ACK_source_reserve_ms", finalRequestAndAckReserveMS)
            fun originalHistory(label: String, allOriginalFactsExpired: Boolean, requireCurrentScope: Boolean = true) {
                val read = cache(label)
                check(read.first.cacheRevision == frozenRead.first.cacheRevision) { "idle/read/source refresh changed original durable cache, events or adoption history" }
                val readAt = read.first.snapshotUnixMs
                check(readAt in frozenAt..System.currentTimeMillis())
                if (!allOriginalFactsExpired) {
                    check(readAt < allExpiredBy)
                    val entry = read.entries.single()
                    if (requireCurrentScope) {
                        shared.sameScopedLearningReadFacts(report, label, baseline, entry)
                        shared.scopedLearningWinnerCurrent(winner, entry)
                    } else {
                        // An old execution lease may already be expired here. Compare
                        // historical facts only; never replace false/unknown by true or
                        // use this detached comparison as execution permission.
                        fun factsWithoutCurrentMetadata(value: RuntimeEnhancementTargetCacheEntry) = value.toBuilder()
                            .clearPaths().setTransfer(value.transfer.toBuilder().clearCurrent())
                            .clearSetupPriors().addAllSetupPriors(value.setupPriorsList.map { prior ->
                                prior.toBuilder().clearState().clearSourceCurrent().clearPermissionCurrent().clearEligibleForRank().build()
                            }).clearResponseStartPriors().addAllResponseStartPriors(value.responseStartPriorsList.map { prior ->
                                prior.toBuilder().clearState().clearSourceCurrent().clearPermissionCurrent().clearEligibleForRank().build()
                            }).build()
                        check(factsWithoutCurrentMetadata(entry) == factsWithoutCurrentMetadata(baseline)) {
                            "expired short lease changed original historical facts, counters, priors or deadlines"
                        }
                        shared.sameScopedLearningPathFactsAtRead(report, label, baseline, entry, readAt)
                        shared.scopedLearningWinnerWindow(winner)
                        check(winner.path in entry.pathsList) { "old execution expiry lost or changed the still-live original winner facts" }
                        report.put("${label}_current_metadata_is_not_execution_authority", true)
                    }
                    report.put("${label}_entry_base64", encoded(entry))
                } else {
                    // Only AFTER the complete conservative policy bound can this pure
                    // time projection lose every old Event/row. The original full PB and
                    // unchanged raw cacheRevision remain retained; this is not a clear.
                    check(readAt > allExpiredBy && System.currentTimeMillis() > allExpiredBy)
                    check(read.entries.size <= 1)
                    read.entries.singleOrNull()?.let { entry ->
                        check(entry.id == baseline.id && entry.recordId == baseline.recordId && entry.target == baseline.target &&
                            entry.source == baseline.source && entry.observedAtUnixMs == baseline.observedAtUnixMs &&
                            entry.validUntilUnixMs == baseline.validUntilUnixMs)
                        check(entry.pathsList.all { it.retainedEventCount == 0 &&
                            it.summary == RuntimeTargetLayerSummary.newBuilder().setState("unconfirmed").build() })
                        check(entry.setupPriorsList.isEmpty() && entry.responseStartPriorsList.isEmpty() &&
                            (!entry.hasTransfer() || entry.transfer.adoptionsList.isEmpty()))
                        report.put("${label}_entry_base64", encoded(entry))
                    }
                    report.put("${label}_old_entry_naturally_absent", read.entries.isEmpty())
                }
                report.put("${label}_conservative_original_facts_bound_unix_ms", allExpiredBy)
            }
            val metadataKeys = setOf("schema_version", "scope_count", "catalog_capture_id", "capture_id", "issued_at_unix_ms", "valid_until_unix_ms",
                "collection_revision", "catalog_identity_sha256", "owner_epoch", "artifact_sha256", "native_epoch", "rule_revision", "proxy_revision",
                "network_context_id", "android_network_generation", "network_generation", "dns_epoch", "route_epoch", "dns_network_context_id", "dns_context_id")
            fun sourceMetadata(label: String, currentStatus: ScopedEnhancementExecutionStatus): JSONObject {
                unchanged(); sameGrant()
                checkpoint("${label}_pure_metadata_read_pending")
                val raw = Mihomo.scopedEnhancementCaptureMetadataJSON()
                val actual = boundedJSON(raw, 4096)
                report.put("${label}_capture_metadata_json", raw)
                checkpoint("${label}_actual_installed_capture_metadata_retained")
                check(actual.keys().asSequence().toSet() == metadataKeys && actual.getInt("schema_version") == 1 &&
                    actual.getInt("scope_count") == currentStatus.scopeCount && actual.getInt("scope_count") == 1 &&
                    actual.getString("catalog_capture_id").matches(Regex("[0-9a-f]{32}")) && actual.getString("capture_id").matches(Regex("[0-9a-f]{32}")) &&
                    actual.getString("collection_revision") == granted.collectionRevision && actual.getString("catalog_identity_sha256") == ruleChoices.catalogIdentitySha256 &&
                    actual.getString("owner_epoch") == source.ownerEpoch && actual.getString("artifact_sha256") == source.artifactSha256 &&
                    actual.getLong("native_epoch") == currentStatus.nativeEpoch && actual.getString("rule_revision") == currentStatus.ruleRevision &&
                    actual.getString("proxy_revision") == currentStatus.proxyRevision && actual.getString("network_context_id") == currentStatus.networkContextId &&
                    actual.getLong("android_network_generation") == network.androidNetworkGeneration && actual.getLong("network_generation") == network.revision &&
                    actual.getLong("dns_epoch") == network.dnsEpoch && actual.getLong("route_epoch") == network.routeEpoch &&
                    actual.getString("dns_network_context_id") == dns.networkContextID && actual.getString("dns_context_id") == dns.dnsContextID &&
                    actual.getLong("issued_at_unix_ms") > 0 && actual.getLong("issued_at_unix_ms") < actual.getLong("valid_until_unix_ms") &&
                    actual.getLong("valid_until_unix_ms") == currentStatus.validUntilUnixMs && actual.getLong("valid_until_unix_ms") > System.currentTimeMillis())
                // These IDs carry no permission. Current status and normal OP133 independently
                // own the Core/source/lease checks; metadata cannot install or refresh anything.
                unchanged(); sameGrant()
                return actual
            }
            fun validatedHeader(label: String, metadata: JSONObject): JSONObject {
                val actual = boundedJSON(Mihomo.validateRouteNativeInspectionReadJSON(metadata.getString("capture_id"),
                    metadata.getString("catalog_capture_id")), 64 * 1024)
                val nativeSource = actual.getJSONObject("source")
                check(actual.getString("capture_id") == metadata.getString("capture_id") && actual.getString("catalog_capture_id") == metadata.getString("catalog_capture_id") &&
                    actual.getLong("issued_at_unix_ms") == metadata.getLong("issued_at_unix_ms") && actual.getLong("valid_until_unix_ms") == metadata.getLong("valid_until_unix_ms") &&
                    actual.getString("owner_epoch") == metadata.getString("owner_epoch") && actual.getString("loaded_artifact_sha256") == metadata.getString("artifact_sha256") &&
                    nativeSource.getLong("native_epoch") == metadata.getLong("native_epoch") && nativeSource.getString("rule_revision") == metadata.getString("rule_revision") &&
                    nativeSource.getString("proxy_revision") == metadata.getString("proxy_revision"))
                report.put("${label}_native_child_header", actual)
                return actual
            }
            val originalMetadata = sourceMetadata("natural_expiry_original", status("natural_expiry_before_idle"))
            val oldChild = validatedHeader("original", originalMetadata)
            report.put("original_native_child_header", oldChild)
            val originalParentID = originalMetadata.getString("catalog_capture_id")
            val originalParentRaw = Mihomo.validateRouteAuthorityCatalogReadJSON(originalParentID)
            val originalParent = boundedJSON(originalParentRaw, 64 * 1024)
            val originalOwnerRaw = Mihomo.routeAuthorityOwnerJSON()
            val originalOwner = boundedJSON(originalOwnerRaw, 4096)
            check(originalParent.getInt("schema_version") == 2 && originalParent.getString("capture_id") == originalParentID &&
                originalParent.getString("loaded_artifact_sha256") == source.artifactSha256 &&
                originalParent.getJSONObject("source").toString() == oldChild.getJSONObject("source").toString() &&
                originalParent.getString("mode") == "rule" && originalParent.getBoolean("complete") &&
                originalOwner.getString("owner_epoch") == source.ownerEpoch && originalOwner.getString("artifact_sha256") == source.artifactSha256 &&
                originalOwner.getString("native_runtime_token") == originalParent.getString("native_runtime_token"))
            report.put("original_catalog_parent_header_json", originalParentRaw).put("original_catalog_owner_json", originalOwnerRaw)
            fun validateOriginalParent(label: String) {
                unchanged(); sameGrant()
                val actualParent = Mihomo.validateRouteAuthorityCatalogReadJSON(originalParentID)
                val actualOwner = Mihomo.routeAuthorityOwnerJSON()
                check(actualParent == originalParentRaw && actualOwner == originalOwnerRaw) {
                    "the exact original native catalog parent/owner/artifact/source changed"
                }
                report.put("${label}_actual_original_catalog_parent_json", actualParent)
                checkpoint("${label}_original_structural_parent_valid_without_old_child_lease")
            }
            originalHistory("natural_expiry_original_sample_before_idle", false)
            val requestsBeforeWait = report.getJSONArray("public_requests").length()
            val peerBeforeWait = ownedPeer.settledSnapshot().getInt("accepted_connections")
            val waitWallStart = System.currentTimeMillis(); val waitElapsedStart = SystemClock.elapsedRealtime()
            fun idleUntil(label: String, wallDeadline: Long) {
                val startWall = System.currentTimeMillis(); val startElapsed = SystemClock.elapsedRealtime()
                val duration = wallDeadline - startWall
                check(duration > 0L && duration <= originalPolicyTTLMS + 1_000L && startElapsed + duration < businessDeadline)
                var nextAuthorityRead = startElapsed
                checkpoint("${label}_pure_natural_wait_no_target_business")
                while (System.currentTimeMillis() <= wallDeadline) {
                    val elapsed = SystemClock.elapsedRealtime()
                    check(elapsed < businessDeadline && elapsed - startElapsed <= duration + 1_000L &&
                        System.currentTimeMillis() >= startWall) { "wall/elapsed clock left the original bounded observation" }
                    if (elapsed >= nextAuthorityRead) {
                        // Old short-lease Current may expire/refresh naturally. Only its
                        // unchanged grant/source/DNS and no business guard this long idle.
                        unchanged(); sameGrant(); nextAuthorityRead = elapsed + 1_000L
                    }
                    SystemClock.sleep(minOf(100L, wallDeadline + 1L - System.currentTimeMillis()).coerceAtLeast(1L))
                }
                val elapsed = SystemClock.elapsedRealtime() - startElapsed
                val wall = System.currentTimeMillis() - startWall
                check(elapsed >= duration && elapsed <= duration + 1_000L && wall >= duration && kotlin.math.abs(wall - elapsed) <= 1_000L) {
                    "wall time skipped the original real elapsed wait; no synthetic expiry proof"
                }
                check(report.getJSONArray("public_requests").length() == requestsBeforeWait &&
                    ownedPeer.settledSnapshot().getInt("accepted_connections") == peerBeforeWait)
            }
            report.put("natural_wait_started_unix_ms", waitWallStart).put("natural_wait_started_elapsed_ms", waitElapsedStart)
                .put("target_requests_during_wait", 0).put("test_initiated_refreshes_after_all_facts_bound", 0)
            idleUntil("before_final_real_child_refresh", refreshAt)
            originalHistory("natural_expiry_before_refresh_original_facts_unchanged", false, requireCurrentScope = false)
            // The original structural parent does not inherit its inspection child's
            // 30s lease. Revalidate its real original ID/owner/artifact/native source,
            // then capture a NEW child; no old-child Current is a fact-lifetime gate.
            validateOriginalParent("natural_expiry_before_real_child_begin")
            unchanged(); sameGrant(); check(System.currentTimeMillis() < allExpiredBy)
            val childBeginWall = System.currentTimeMillis()
            val child = boundedJSON(Mihomo.beginRouteNativeInspectionReadJSON(originalParentID), 64 * 1024)
            check(child.getString("catalog_capture_id") == originalParentID &&
                child.getString("capture_id") != originalMetadata.getString("capture_id") &&
                child.getLong("issued_at_unix_ms") >= childBeginWall &&
                child.getLong("valid_until_unix_ms") - child.getLong("issued_at_unix_ms") in 1L..30_000L &&
                child.getLong("valid_until_unix_ms") > allExpiredBy + 15_000L &&
                child.getJSONObject("source").toString() == originalParent.getJSONObject("source").toString() &&
                child.getString("owner_epoch") == source.ownerEpoch && child.getString("loaded_artifact_sha256") == source.artifactSha256)
            report.put("genuine_fresh_child_begin", child)
            checkpoint("same_existing_parent_genuine_fresh_child_captured_before_all_original_facts_bound")
            // Begin invalidates the installed cohort's old child. Do not read the getter here:
            // it correctly remains unavailable until normal OP133 installs a fresh collection.
            // The accepted reader still caches the old child, so OP133's ordinary refresh
            // captures another genuine child under this SAME parent; no ID is forced/adopted.
            val freshConfig = runtime.runtimeConfig(fixture)
            val planCommand = ExecuteRequest.newBuilder().setBuildRoutePlanSnapshot(BuildRoutePlanSnapshotRequest.newBuilder()
                .setArtifactSha256(source.artifactSha256).setContext(RuntimePathPlanningContext.newBuilder().setProfileId(fixture)
                    .setExpectedStateVersion(freshConfig.stateVersion).setNetworkContext(network.toProto()))).build()
            val planRequest = sourceEnvelope(planCommand, businessDeadline)
            val planRow = JSONObject().put("label", "production_Core_OP133_shared_learner_and_native_CAS").put("request_base64", encoded(planRequest))
            report.getJSONArray("natural_expiry_source_exchanges").put(planRow); checkpoint("normal_production_OP133_refresh_pending")
            val planExecute = core.execute(planRequest)
            val plan = planExecute.buildRoutePlanSnapshot
            planRow.put("execute_response_base64", encoded(planExecute))
            check(plan.profileId == fixture && plan.canonicalSnapshotJson.size() > 0 && plan.networkContextId == initialStatus.networkContextId)
            val refreshed = status("natural_expiry_refreshed")
            check(refreshed.validUntilUnixMs > allExpiredBy + 15_000L && System.currentTimeMillis() < allExpiredBy)
            val freshMetadata = sourceMetadata("natural_expiry_after_OP133", refreshed)
            check(freshMetadata.getString("catalog_capture_id") == originalParentID &&
                freshMetadata.getString("capture_id") != originalMetadata.getString("capture_id") &&
                freshMetadata.getLong("issued_at_unix_ms") >= child.getLong("issued_at_unix_ms") &&
                freshMetadata.getLong("valid_until_unix_ms") >= child.getLong("valid_until_unix_ms") &&
                freshMetadata.getLong("valid_until_unix_ms") > allExpiredBy + 15_000L)
            for (key in metadataKeys - setOf("capture_id", "issued_at_unix_ms", "valid_until_unix_ms"))
                check(freshMetadata.get(key) == originalMetadata.get(key)) { "fresh native source changed original collection/source identity" }
            val finalChild = validatedHeader("fresh", freshMetadata)
            check(finalChild.getJSONObject("source").toString() == oldChild.getJSONObject("source").toString() &&
                finalChild.getString("catalog_capture_id") == child.getString("catalog_capture_id"))
            check(validatedHeader("fresh_unchanged", freshMetadata).toString() == finalChild.toString()) { "fresh native source frame changed on a read" }
            val oldCaptureValidation = runCatching { Mihomo.validateRouteNativeInspectionReadJSON(
                originalMetadata.getString("capture_id"), originalMetadata.getString("catalog_capture_id")) }
            report.put("original_short_child_validation_rejected_after_real_refresh", oldCaptureValidation.isFailure)
                .put("original_short_child_validation_failure_class", oldCaptureValidation.exceptionOrNull()?.javaClass?.simpleName ?: JSONObject.NULL)
            check(oldCaptureValidation.isFailure) { "the fresh current cohort revived the old child witness" }
            originalHistory("natural_expiry_after_refresh_original_health_still_live", false)
            idleUntil("last_original_policy_bound", allExpiredBy + 30L)
            report.put("natural_wait_ended_unix_ms", System.currentTimeMillis()).put("natural_wait_ended_elapsed_ms", SystemClock.elapsedRealtime())
            check(SystemClock.elapsedRealtime() - waitElapsedStart >= allExpiredBy - waitWallStart &&
                kotlin.math.abs((System.currentTimeMillis() - waitWallStart) - (SystemClock.elapsedRealtime() - waitElapsedStart)) <= 1_000L)
            val afterBoundStatus = status("natural_expiry_after_all_original_facts_bound_source_current")
            val afterMetadata = sourceMetadata("natural_expiry_after_all_original_facts_bound", afterBoundStatus)
            check(afterBoundStatus.validUntilUnixMs > System.currentTimeMillis())
            for (key in metadataKeys - setOf("capture_id", "issued_at_unix_ms", "valid_until_unix_ms"))
                check(afterMetadata.get(key) == freshMetadata.get(key)) { "natural fact expiry changed independently current source authority" }
            check(afterMetadata.getLong("valid_until_unix_ms") >= freshMetadata.getLong("valid_until_unix_ms"))
            validatedHeader("after_all_original_facts_bound", afterMetadata)
            validateOriginalParent("natural_expiry_after_all_original_facts_bound")
            originalHistory("natural_expiry_after_bound_original_events_not_executable", true)
            checkpoint("same_grant_source_DNS_current_all_original_facts_past_conservative_policy_bound")
            val oldIDs = baseline.transfer.adoptionsList.map { it.attemptId }.toSet()
            val expiredCold = request("natural_expiry_NEW_cold_after_original_facts_bound", 1)
            check(expiredCold.startedUnixMS > allExpiredBy)
            val after = learned("natural_expiry_NEW_cold_after_original_facts_bound", expiredCold, true, oldIDs, expired = true).entries.single()
            check(after.id == baseline.id && after.source == baseline.source && after.recordId == baseline.recordId &&
                after.transfer.adoptionsList.any { it.attemptId !in oldIDs && shared.inWindow(it, expiredCold) })
            check(after.transfer.adoptionsList.filter { it.attemptId !in oldIDs && shared.inWindow(it, expiredCold) }.map { it.candidateIdentity }.toSet() ==
                baseline.transfer.adoptionsList.map { it.candidateIdentity }.toSet()) { "new cold request used different actual candidates" }
            check(after.transfer.adoptionsList.none { it.attemptId in oldIDs }) { "expired original adoption witnesses revived after the new cold request" }
            check(report.getJSONArray("public_requests").length() == requestsBeforeWait + 1 &&
                ownedPeer.settledSnapshot().getInt("accepted_connections") == peerBeforeWait + 1) { "original HTTP/CONNECT count changed or business replayed" }
            report.put("natural_expiry_proof_scope", "after the complete conservative original-facts policy bound; exact last-event deadline not exposed")
                .put("natural_sample_expiry_proved", true).put("same_committed_grant_preserved", true)
                .put("original_sample_deadline_was_not_extended", true).put("post_expiry_native_health_reason_checked", true)
                .put("experiment_passed", true)
            checkpoint("original_sample_naturally_expired_actual_NEW_cold_DIRECT_TLS_body_EOF_and_ACK_passed")
        } catch (error: Throwable) {
            failure = error
            report.put("failure_class", error.javaClass.simpleName)
            runCatching { checkpoint("natural_expiry_original_failure_retained") }.exceptionOrNull()?.let(error::addSuppressed)
            throw error
        } finally {
            wire.absoluteDeadline = entryDeadline
            val captureClosed = runCatching { closeCapture() }
            val peerClosed = runCatching { peer?.close(); peer?.snapshot()?.let {
                report.put("natural_expiry_peer_cleanup", it)
                check(it.getBoolean("server_closed") && it.getBoolean("worker_terminated") && !it.getBoolean("socket_active"))
            } }
            val restored = runCatching { shared.restore(context, host, core, runtime, grants, wire, file, report,
                recovery = false, awaitFullResources = true) }
            val problems = listOfNotNull(captureClosed.exceptionOrNull(), peerClosed.exceptionOrNull(), restored.exceptionOrNull())
            if (problems.isNotEmpty()) {
                val problem = problems.first()
                problems.drop(1).filter { it !== problem }.forEach(problem::addSuppressed)
                report.put("cleanup", "failed").put("cleanup_failure_class", problem.javaClass.simpleName)
                runCatching { checkpoint("natural_expiry_cleanup_failed_exact_run_recovery_required") }
                if (failure != null) failure.addSuppressed(problem) else throw problem
            }
        }
    }

    private fun encoded(value: com.google.protobuf.MessageLite) = Shared.encoded(value.toByteArray())
    /** Only supported production Core OP133; no public Wire operation or extra negotiation. */
    private fun sourceEnvelope(command: ExecuteRequest, businessDeadline: Long): RequestEnvelope {
        check(command.operationCase == ExecuteRequest.OperationCase.BUILD_ROUTE_PLAN_SNAPSHOT)
        val remaining = businessDeadline - SystemClock.elapsedRealtime()
        check(remaining > 0L) { "original business budget exhausted; no source refresh" }
        return RequestEnvelope.newBuilder().setProtocolVersion(AndroidControlV1Dispatcher.PROTOCOL_VERSION)
            .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT).setRequestId("natural-expiry:${Shared.nonce()}")
            .setDeadlineUnixMs(System.currentTimeMillis() + minOf(5_000L, remaining)).setExecute(command).build()
    }
    private fun boundedJSON(raw: String, maximumBytes: Int): JSONObject {
        check(raw.toByteArray(Charsets.UTF_8).size in 1..maximumBytes)
        return JSONObject(raw)
    }
}
