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
import java.util.concurrent.ConcurrentLinkedQueue
import java.util.concurrent.atomic.AtomicInteger
import java.util.concurrent.atomic.AtomicReference
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assume.assumeTrue
import org.junit.Test
import org.junit.runner.RunWith
import app.netpilot.android.AndroidScopedPublicLearningInstrumentedTest.Companion as Shared

/**
 * Explicitly opted-in physical owner-cycle evidence; a failed request remains a failure.
 * Actual owned VPN owner/framework-generation cycle, not radio loss or late-native ingestion.
 * An unchanged restart must revalidate consent on a fresh owner. A changed fixture revision
 * must retire execution until a new review and explicit confirmation on its current owner.
 * No old-review resend, fake Network/reducer publication, process binding or user data clearing.
 */
@RunWith(AndroidJUnit4::class)
class AndroidScopedPublicOwnerCycleInstrumentedTest {
    private val shared = AndroidScopedPublicLearningInstrumentedTest()

    private data class Epoch(
        val network: AndroidRoutingNetworkContext,
        val source: RouteAuthoritySource,
        val dns: AndroidDNSCaptureSource,
        val session: TunnelSessionCursor,
        val artifact: TunnelArtifactIdentity,
        val config: RuntimeConfigResponse,
        val choices: ReadEnhancementGrantChoicesResponse,
        val rule: EnhancementGrantRuleChoice,
    )

    private data class Authorized(
        val review: EnhancementGrantReview,
        val slot: EnhancementGrantSlot,
        val status: ScopedEnhancementExecutionStatus,
    )

    private data class EpochCapture(
        val running: TunnelStatusResponse,
        val network: AndroidRoutingNetworkContext,
        val source: RouteAuthoritySource,
        val dns: AndroidDNSCaptureSource,
    )

    @Test fun ownedStopStartRetiresOldSourceThenFreshReviewRestoresLearning() {
        ownerOrPhysicalNetworkCycle(false)
    }

    @Test fun actualWifiLossRestoreRetiresOldNetworkThenFreshReviewRelearns() {
        ownerOrPhysicalNetworkCycle(true)
    }

    @Test fun oldInFlightNativeResultCannotCreditRestoredNetwork() {
        ownerOrPhysicalNetworkCycle(true, true)
    }

    private fun ownerOrPhysicalNetworkCycle(physicalNetworkCycle: Boolean, inFlightSlice: Boolean = false) {
        val args = InstrumentationRegistry.getArguments()
        assumeTrue("explicit owned owner-cycle and NEW N2 review only",
            args.getString("netpilotScopedPublicOwnerCycle") == "true" &&
                args.getString("netpilotScopedPublicOwnerCycleFreshReview") == "true")
        if (physicalNetworkCycle) assumeTrue("explicit user-authorized real WiFi toggle only",
            args.getString("netpilotScopedPhysicalNetworkCycle") == "true")
        if (inFlightSlice) assumeTrue("dedicated old in-flight network result only", args.getString("netpilotScopedInFlightNetworkCycle") == "true")
        val run = Shared.runID(args) // same existing exact-run recovery path, distinct fresh ID
        val selectionCaptureEnabled = args.getString("netpilotRouteSelectionDiagnosticCapture") == "true"
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val file = Shared.checkpointFile(context, run)
        check(!Shared.checkpointExists(file)) { "fresh run; interruptions use existing exact-run recovery" }
        check(VpnService.prepare(context) == null)
        NetpilotRuntime.setup(context)
        val host = ProductionControlV1ConnectedTestClient(context)
        val core = CoreControlV1ConnectedTestClient(context)
        val runtime = TypedRuntimeTestClient(context)
        val grants = EnhancementGrantLifecycleConnectedTestClient(context)
        val before = shared.catalog(core)
        val original = before.profilesList.single { it.id == before.activeProfileId }
        check(before.profilesList.sortedWith(compareByDescending<ProfileSummary> { it.updatedUnixSeconds }.thenBy { it.id }).first().id == original.id)
        val initial = host.tunnelStatus()
        check(initial.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED &&
            !initial.runtime.hostRuntimeActive && !initial.runtime.ingressActive && !initial.runtime.controlEndpointActive)
        val manager = context.getSystemService(Context.CONNECTIVITY_SERVICE) as ConnectivityManager
        val underlay = checkNotNull(manager.activeNetwork)
        val caps = checkNotNull(manager.getNetworkCapabilities(underlay))
        check(caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET) &&
            caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_VALIDATED) && !caps.hasTransport(NetworkCapabilities.TRANSPORT_VPN))
        if (physicalNetworkCycle) check(caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI)) { "initial physical network must be actual WiFi" }
        val preferences = host.uiPreferences()
        val report = JSONObject().put("schema_version", 1).put("run_id", run)
            .put("purpose", "owned_runtime_owner_generation_retirement_and_explicit_new_review_recovery")
            .put("schema_fingerprint", SchemaMetadata.SCHEMA_FINGERPRINT)
            .put("installed_apk_sha256", Shared.fileSHA256(File(context.applicationInfo.sourceDir)))
            .put("original_active_profile_id", original.id).put("original_was_running", false)
            .put("original_preferences_sha256", Shared.preferenceHash(preferences))
            .put("original_profiles", shared.protectedProfiles(host, core, runtime, grants, before))
            .put("original_documents", shared.documents(context))
            .put("exchanges", JSONArray()).put("cache_page_exchanges", JSONArray()).put("public_requests", JSONArray())
            .put("cache_failed_page_exchanges", JSONArray())
            .put("native_flows", JSONArray()).put("cleanup", "pending").put("experiment_passed", false)
            .put("active_probes", 0).put("client_retries", 0).put("whole_goal_accepted", false)
            .put("wireless_loss_recovery_proved", false).put("late_native_custody_proved", false)
            .put("value_20_samples_proof", false).put("user_facing_new_review_prompt_proved", false)
            .put("route_selection_diagnostic_capture_enabled", selectionCaptureEnabled)
            .put("route_selection_diagnostics", JSONArray())
        report.put("physical_network_cycle", physicalNetworkCycle).put("network_change_is_StopStart", false)
        fun checkpoint(stage: String) {
            // Every existing write, including later failure/cleanup writes,
            // remains owner-private after adding exact error-wire evidence.
            Shared.checkpoint(file, report, stage)
            Os.chmod(file.absolutePath, 0b110000000)
        }
        checkpoint("owner_cycle_original_state_captured")
        val wire = AndroidScopedPublicLearningInstrumentedTest.Wire(context, file, report)
        val changes = ConcurrentLinkedQueue<Pair<Long, AndroidRoutingNetworkContext?>>()
        val changeCount = AtomicInteger()
        var subscription: AutoCloseable? = null
        var proxy: OwnedScopedConnectRejectProxy? = null
        var selectionCaptureToken: String? = null
        var deferredColdCaptureEnd: (() -> Unit)? = null
        var selectionCaptureCleanupUnknown = false
        var failure: Throwable? = null
        var testChangedWiFi = false
        try {
            val calibration = AndroidScopedPublicResponseProbe().request("cycle_baseline")
            report.getJSONArray("public_requests").put(scopedPublicResponseJSON(calibration).put("role", "calibration_not_product_optimization"))
            checkpoint("owner_cycle_calibration_retained")
            shared.full(calibration)
            val publicIP = checkNotNull(calibration.resolvedConnectIP)
            val probe = AndroidScopedPublicResponseProbe(checkNotNull(calibration.observedBodySHA256))
            val ownedProxy = OwnedScopedConnectRejectProxy(run, publicIP).also { proxy = it }
            // No same-exit-IP control is part of this owner-cycle slice. Keep just the actual
            // DOMAIN and hard MATCH-REJECT rather than changing the old test's own fixture.
            val yaml = shared.fixtureYAML(run, ownedProxy.port, publicIP).lineSequence()
                .filterNot { it.trimStart().startsWith("- IP-CIDR,") }.joinToString("\n")
            val sourceName = "scoped-public-owner-cycle-$run.yaml"
            report.put("fixture_source_name", sourceName).put("fixture_content_sha256", "sha256:" + Shared.sha256(yaml.toByteArray()))
                .put("owned_proxy", ownedProxy.snapshot())
            checkpoint("owner_cycle_exact_fixture_identity_before_save")
            val fixture = wire.saveFixture(sourceName, yaml)
            check(!report.getJSONObject("original_profiles").has(fixture))
            report.put("fixture_profile_id", fixture)
            checkpoint("owner_cycle_fixture_saved")
            val appScope = AppVpnScope.newBuilder().setMode(AppVpnScopeMode.APP_VPN_SCOPE_MODE_INCLUDE)
                .addPackageNames(context.packageName).build()
            wire.mutate("cycle_main_uid_scope", ExecuteRequest.newBuilder().setUpdateAppVpnScope(UpdateAppVpnScopeRequest.newBuilder()
                .setProfileId(fixture).setScope(appScope).setExpectedConfigurationRevision(host.appVpnScope(fixture).configurationRevision)).build(),
                Operation.OPERATION_UPDATE_APP_VPN_SCOPE)
            check(host.appVpnScope(fixture).scope == appScope)
            report.put("own_policy_before_start_base64", Shared.encoded(runtime.runtimeConfig(fixture).routingPolicy.toByteArray()))
                .put("original_smart_preference_value", preferences.smartRouting).put("global_smart_preference_mutated", false)
            subscription = AndroidRoutingNetworkContextAuthority.subscribe {
                // Observation only. No publish/reset/reducer, old payload reinstallation or IO
                // on the framework/coordinator callback lane. Overflow is explicit failure.
                val ordinal = changeCount.incrementAndGet()
                if (ordinal <= 64) changes.add(System.currentTimeMillis() to AndroidRoutingNetworkContextAuthority.snapshot())
            }
            fun retainChanges() {
                check(changeCount.get() <= 64) { "bounded network observation overflow; do not trim proof" }
                report.put("actual_network_context_observations", JSONArray(changes.map { (at, value) ->
                    JSONObject().put("observed_unix_ms", at).put("source", "production_service_framework_context_subscription")
                        .put("context_base64", value?.let { Shared.encoded(it.toProto().toByteArray()) } ?: JSONObject.NULL)
                }))
            }
            fun readEpoch(label: String, priorDescriptorOnly: Epoch? = null, recoveryDeadline: Long? = null): Epoch {
                val capture = if (recoveryDeadline == null) {
                    val running = shared.running(host, fixture)
                    val network = checkNotNull(AndroidRoutingNetworkContextAuthority.snapshot())
                    EpochCapture(running, network, shared.awaitSource(host, fixture, running.lifecycle.artifactApply.appliedArtifact.configSha256),
                        checkNotNull(AndroidDNSCaptureStatus.decode(AndroidNativeDNSCapture.status()).source))
                } else {
                    // Physical context publication precedes asynchronous native DNS capture.
                    // Observe their real matching tuple within the one original N2 recovery
                    // window; no helper may start another 30s/120s wait or install a source.
                    var ready: EpochCapture? = null
                    while (SystemClock.elapsedRealtime() < recoveryDeadline) {
                        val observed = host.tunnelStatus()
                        val network = AndroidRoutingNetworkContextAuthority.snapshot()
                        val monitor = observed.runtime.monitor
                        val source = if (monitor.hasRouteAuthoritySource()) monitor.routeAuthoritySource else null
                        val dns = AndroidDNSCaptureStatus.decode(AndroidNativeDNSCapture.status()).source
                        if (observed.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING && observed.lifecycle.profileId == fixture &&
                            observed.lifecycle.artifactApply.state == TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_APPLIED &&
                            observed.runtime.hostRuntimeActive && observed.runtime.ingressActive && observed.runtime.controlEndpointActive &&
                            network != null && source != null && dns != null && source.profileId == fixture &&
                            source.artifactSha256 == "sha256:${observed.lifecycle.artifactApply.appliedArtifact.configSha256}" &&
                            source.ownerEpoch.matches(Regex("rm1:[0-9a-f]{32}:[1-9][0-9]*")) &&
                            dns == AndroidDNSCaptureSource.forOwner(source.ownerEpoch, source.artifactSha256, network).copy(captureID = dns.captureID)) {
                            val after = host.tunnelStatus()
                            if (after.lifecycle == observed.lifecycle && after.runtime.hostRuntimeActive && after.runtime.ingressActive && after.runtime.controlEndpointActive &&
                                after.runtime.monitor.hasRouteAuthoritySource() && after.runtime.monitor.routeAuthoritySource == source &&
                                AndroidRoutingNetworkContextAuthority.snapshot() == network &&
                                AndroidDNSCaptureStatus.decode(AndroidNativeDNSCapture.status()).source == dns &&
                                SystemClock.elapsedRealtime() < recoveryDeadline) {
                                ready = EpochCapture(after, network, source, dns)
                                break
                            }
                        }
                        val remaining = recoveryDeadline - SystemClock.elapsedRealtime()
                        if (remaining > 0) SystemClock.sleep(minOf(100L, remaining))
                    }
                    checkNotNull(ready) { "original 8s N2 recovery window ended without matching actual network/owner/DNS capture" }
                }
                val running = capture.running
                val network = capture.network
                val session = running.lifecycle.session.session
                val artifact = running.lifecycle.artifactApply.appliedArtifact
                val source = capture.source
                val dns = capture.dns
                val config = runtime.runtimeConfig(fixture)
                check(dns.ownerEpoch == source.ownerEpoch && dns.artifactSHA256 == source.artifactSha256 &&
                    dns.androidNetworkGeneration == network.androidNetworkGeneration && dns.networkGeneration == network.revision && dns.dnsEpoch == network.dnsEpoch)
                val actual = checkNotNull(AndroidVpnProcessController.dataPlaneEvidenceBundle()).resources
                check(actual?.let { it.tunOpen && !it.selfExcludedFromVpn && it.declaredOwner?.artifact?.configSHA256 == artifact.configSha256 } == true)
                val applied = checkNotNull(AndroidNetpilotPlatformStateProcessRuntime.acquiredOrNull()).repository.snapshotAuthority().tunnelSession
                check(applied != null && applied.profileID == fixture && applied.ref.token == session.ref.opaqueId &&
                    applied.ref.generation == session.ref.generation && applied.revision == session.revision &&
                    Shared.sha256(checkNotNull(applied.config).toByteArray()) == artifact.configSha256)
                val choices = priorDescriptorOnly?.choices ?: wire.read("${label}_actual_choices", ExecuteRequest.newBuilder().setReadEnhancementGrantChoices(
                    ReadEnhancementGrantChoicesRequest.newBuilder().setProfileId(fixture).setExpectedStateVersion(config.stateVersion)
                        .setExpectedConfigurationRevision(config.configurationRevision).setExpectedArtifactSha256(source.artifactSha256)
                        .setExpectedOwnerEpoch(source.ownerEpoch).setKind(EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_RULE).setLimit(32)).build()).readEnhancementGrantChoices
                check(choices.nextOffset == choices.totalChoices && choices.configurationRevision == config.configurationRevision)
                val rule = choices.rulesList.single { it.kind.equals("DOMAIN", true) && it.value == Shared.HOST }
                check(rule.descriptorKnown && !rule.disabled && !rule.adapterIsGroup && rule.originalAdapter == Shared.NODE)
                report.put("${label}_network_base64", Shared.encoded(network.toProto().toByteArray()))
                    .put("${label}_source_base64", Shared.encoded(source.toByteArray())).put("${label}_dns_source_base64", Shared.encoded(dns.toProto().toByteArray()))
                    .put("${label}_session_base64", Shared.encoded(session.toByteArray())).put("${label}_artifact_base64", Shared.encoded(artifact.toByteArray()))
                    .put("${label}_choices_base64", Shared.encoded(choices.toByteArray()))
                retainChanges(); checkpoint("${label}_actual_framework_owner_captured")
                return Epoch(network, source, dns, session, artifact, config, choices, rule)
            }
            fun unchanged(epoch: Epoch, boundedRecovery: Boolean = false) {
                val now = host.tunnelStatus()
                check(now.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING && now.lifecycle.profileId == fixture &&
                    now.lifecycle.session.session == epoch.session && now.lifecycle.artifactApply.appliedArtifact == epoch.artifact)
                val source = if (boundedRecovery) {
                    check(now.runtime.monitor.hasRouteAuthoritySource())
                    now.runtime.monitor.routeAuthoritySource
                } else shared.awaitSource(host, fixture, epoch.artifact.configSha256)
                check(AndroidRoutingNetworkContextAuthority.snapshot() == epoch.network && source == epoch.source)
                check(AndroidDNSCaptureStatus.decode(AndroidNativeDNSCapture.status()).source == epoch.dns)
                check(runtime.runtimeConfig(fixture).configurationRevision == epoch.config.configurationRevision &&
                    Shared.preferenceHash(host.uiPreferences()) == report.getString("original_preferences_sha256"))
            }
            val domain = RuntimeTargetIdentity.newBuilder().setKind("domain").setValue(Shared.HOST).setPort(443).setProtocol("tcp").setFamily("any").build()
            fun cache(label: String): EnhancementGrantLifecycleConnectedTestClient.TargetCacheSnapshot = grants.readTargetCache(
                RuntimeEnhancementTargetCachePageFirst.newBuilder().setProfileId(fixture).setTarget(domain).setPageSize(2).build(),
                onFailureExchange = { failed ->
                    val failures = report.getJSONArray("cache_failed_page_exchanges")
                    check(failures.length() == 0) { "first original failed OP162 exchange only; no resend" }
                    failures.put(JSONObject().put("label", label)
                        .put("operation", Operation.OPERATION_READ_RUNTIME_ENHANCEMENT_TARGET_CACHE.name)
                        .put("request_base64", Shared.encoded(failed.request.toByteArray()))
                        .put("response_base64", Shared.encoded(failed.responseBytes()))
                        .put("response_kind", "error").put("original_failure_preserved", true)
                        .put("business_retry_count", 0).put("not_validated_cache_page", true))
                    // Existing AtomicFile/MAX_REPORT boundary owns the private
                    // checkpoint. The error is still thrown by the client.
                    checkpoint("${label}_original_failed_OP162_exchange_retained_before_throw")
                },
                onPage = { page ->
                    report.getJSONArray("cache_page_exchanges").put(JSONObject().put("label", label)
                        .put("request_base64", Shared.encoded(page.request.toByteArray())).put("response_base64", Shared.encoded(page.response.toByteArray())))
                    checkpoint("${label}_original_frozen_cache_page")
                },
            )
            fun boundedSelectionCapture(raw: String, epoch: Epoch): JSONObject {
                check(raw.toByteArray(Charsets.UTF_8).size <= 64 * 1024)
                return JSONObject(raw).also {
                    check(it.getInt("schema_version") == 1 && it.getInt("max_rows") == 128 && it.getInt("max_json_bytes") == 64 * 1024)
                    check(it.getString("owner_epoch") == epoch.source.ownerEpoch && it.getString("artifact_sha256") == epoch.source.artifactSha256)
                    check(!it.getBoolean("callbacks_joined") && !it.getBoolean("complete"))
                }
            }
            fun authorizeNewReview(label: String, epoch: Epoch): Authorized {
                unchanged(epoch)
                var reviewCapture: JSONObject? = null
                var reviewFailure: Throwable? = null
                try {
                    if (selectionCaptureEnabled) {
                        check(selectionCaptureToken == null)
                        val raw = Mihomo.beginRouteSelectionDiagnosticCaptureJSON(epoch.source.ownerEpoch, epoch.source.artifactSha256)
                        selectionCaptureCleanupUnknown = true
                        check(raw.toByteArray(Charsets.UTF_8).size <= 64 * 1024)
                        val token = JSONObject(raw).getString("capture_token")
                        check(Regex("rsdc1:[0-9a-f]{32}").matches(token))
                        selectionCaptureToken = token
                        selectionCaptureCleanupUnknown = false
                        reviewCapture = JSONObject().put("label", "${label}_review_validation")
                            .put("begin", boundedSelectionCapture(raw, epoch)).put("diagnostic_changes_route_authority", false)
                        report.getJSONArray("route_selection_diagnostics").put(reviewCapture)
                    }
                // Telemetry can advance state. These are fresh N1/N2 choices; no old review
                // envelope/logical ID is replayed across the owner transition.
                val config = runtime.runtimeConfig(fixture)
                val choices = wire.read("${label}_fresh_choices", ExecuteRequest.newBuilder().setReadEnhancementGrantChoices(
                    ReadEnhancementGrantChoicesRequest.newBuilder().setProfileId(fixture).setExpectedStateVersion(config.stateVersion)
                        .setExpectedConfigurationRevision(config.configurationRevision).setExpectedArtifactSha256(epoch.source.artifactSha256)
                        .setExpectedOwnerEpoch(epoch.source.ownerEpoch).setKind(EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_RULE).setLimit(32)).build()).readEnhancementGrantChoices
                check(choices.nextOffset == choices.totalChoices && choices.rulesList.single { it.ruleFingerprint == epoch.rule.ruleFingerprint } == epoch.rule)
                val review = wire.read("${label}_new_review", ExecuteRequest.newBuilder().setPreviewEnhancementGrant(PreviewEnhancementGrantRequest.newBuilder()
                    .setProfileId(fixture).setExpectedStateVersion(choices.sourceStateVersion).setExpectedConfigurationRevision(config.configurationRevision)
                    .setCatalogIdentitySha256(choices.catalogIdentitySha256).setRule(EnhancementGrantRuleReference.newBuilder().setBindingOrdinal(epoch.rule.bindingOrdinal))
                    .setPermissions(EnhancementGrantPermissionIntent.newBuilder().setProxyToDirect(true).setDirectToProxy(false)
                        .setWithinOriginalGroup(false).setActiveProbe(false).setHedge(false))).build()).previewEnhancementGrant.review
                shared.permissions(review.permissions)
                check(review.scope.hasRule() && review.scope.rule.ruleFingerprint == epoch.rule.ruleFingerprint && review.scope.rule.originalAdapter == Shared.NODE &&
                    review.validUntilUnixMs > System.currentTimeMillis())
                report.put("${label}_new_review_base64", Shared.encoded(review.toByteArray()))
                checkpoint("${label}_new_current_parent_review_before_explicit_confirmation")
                val confirmed = wire.mutate("${label}_NEW_explicit_confirm", ExecuteRequest.newBuilder().setConfirmEnhancementGrant(ConfirmEnhancementGrantRequest.newBuilder()
                    .setProfileId(fixture).setReviewId(review.reviewId).setReviewSha256(review.reviewSha256)
                    .setExpectedCollectionRevision(review.collectionRevision).setExpectedSlotRevision(review.slotRevision)).build(), Operation.OPERATION_CONFIRM_ENHANCEMENT_GRANT).confirmEnhancementGrant
                check(confirmed.mutation.state == MutationState.MUTATION_STATE_COMMITTED && confirmed.result.desiredState == "active")
                val slot = grants.readGrants(fixture).slotsList.single { it.record.recordId == confirmed.result.recordId }
                check(slot.record.identitySha256 == confirmed.result.recordSha256 && slot.record.origin == "explicit_review_confirm" && slot.record.scope == review.scope)
                shared.permissions(slot.record.permissions)
                val status = shared.awaitGrantInstalled(host, epoch.network, epoch.source)
                report.put("${label}_confirmed_slot_base64", Shared.encoded(slot.toByteArray())).put("${label}_actual_scoped_status_base64", Shared.encoded(status.toByteArray()))
                checkpoint("${label}_new_actual_authority_installed")
                return Authorized(review, slot, status)
                } catch (error: Throwable) {
                    reviewFailure = error
                    throw error
                } finally {
                    selectionCaptureToken?.let { token ->
                        val read = runCatching {
                            boundedSelectionCapture(Mihomo.readRouteSelectionDiagnosticCaptureJSON(token), epoch).also { reviewCapture?.put("before_end", it) }
                        }
                        val end = runCatching {
                            val ended = boundedSelectionCapture(Mihomo.endRouteSelectionDiagnosticCaptureJSON(token), epoch)
                            reviewCapture?.put("end", ended)
                            if (ended.getBoolean("closed") && ended.getBoolean("observer_released") && ended.getBoolean("timer_released")) selectionCaptureToken = null
                        }
                        var diagnosticFailure = read.exceptionOrNull() ?: end.exceptionOrNull()
                        diagnosticFailure?.let { reviewCapture?.put("failure_class", it.javaClass.simpleName) }
                        val saved = runCatching { checkpoint("${label}_actual_review_validator_observer_retired") }
                        saved.exceptionOrNull()?.let { error ->
                            val prior = diagnosticFailure
                            if (prior == null) diagnosticFailure = error else prior.addSuppressed(error)
                        }
                        if (diagnosticFailure != null) {
                            val originalFailure = reviewFailure
                            val retainedFailure = checkNotNull(diagnosticFailure)
                            if (originalFailure != null) originalFailure.addSuppressed(retainedFailure) else throw retainedFailure
                        }
                    }
                }
            }
            fun request(label: String, epoch: Epoch, expectedProxyAttempts: Int?, throughLearning: Boolean = false): AndroidScopedPublicResponseProbe.Report {
                unchanged(epoch)
                val beforeProxy = ownedProxy.settledSnapshot()
                var captureProof: JSONObject? = null
                var captureFailure: Throwable? = null
                if (selectionCaptureEnabled) {
                    check(selectionCaptureToken == null)
                    val beginRaw = Mihomo.beginRouteSelectionDiagnosticCaptureJSON(epoch.source.ownerEpoch, epoch.source.artifactSha256)
                    // The native registration already exists. Acquire the exact cleanup
                    // token before validating the remainder of its diagnostic descriptor.
                    selectionCaptureCleanupUnknown = true
                    check(beginRaw.toByteArray(Charsets.UTF_8).size <= 64 * 1024)
                    val token = JSONObject(beginRaw).getString("capture_token")
                    check(Regex("rsdc1:[0-9a-f]{32}").matches(token))
                    selectionCaptureToken = token
                    selectionCaptureCleanupUnknown = false
                    val began = boundedSelectionCapture(beginRaw, epoch)
                    captureProof = JSONObject().put("label", label).put("begin", began)
                        .put("allocator_owner_attested", false).put("diagnostic_changes_route_authority", false)
                    report.getJSONArray("route_selection_diagnostics").put(captureProof)
                }
                var requestFailure: Throwable? = null
                val row = try {
                    probe.request(label, onTLSVerified = if (expectedProxyAttempts != null) ({ facts: AndroidScopedPublicResponseProbe.Report ->
                        val flow = shared.captureFlow(facts, epoch.rule, epoch.source)
                        report.getJSONArray("native_flows").put(flow)
                    }) else null)
                } catch (error: Throwable) {
                    requestFailure = error
                    throw error
                } finally {
                    selectionCaptureToken?.let { token ->
                        // Retain the original post-return events even when TLS/business failed.
                        // Never replace absent or different actual rule/source with expectations.
                        val read = runCatching {
                            boundedSelectionCapture(Mihomo.readRouteSelectionDiagnosticCaptureJSON(token), epoch).also { captureProof?.put("before_end", it) }
                        }
                        val endCapture: () -> Unit = {
                            deferredColdCaptureEnd = null // Attempt once; an unclosed token remains owned by outer cleanup.
                            val end = runCatching {
                                val ended = boundedSelectionCapture(Mihomo.endRouteSelectionDiagnosticCaptureJSON(token), epoch)
                                captureProof?.put("end", ended)
                                check(ended.getBoolean("closed") && ended.getBoolean("observer_released") && ended.getBoolean("timer_released"))
                                selectionCaptureToken = null
                            }
                            captureFailure = read.exceptionOrNull() ?: end.exceptionOrNull()
                            if (read.exceptionOrNull() != null && end.exceptionOrNull() != null && read.exceptionOrNull() !== end.exceptionOrNull())
                                read.exceptionOrNull()!!.addSuppressed(end.exceptionOrNull()!!)
                            captureFailure?.let { captureProof?.put("failure_class", it.javaClass.simpleName) }
                            val saved = runCatching { checkpoint("${label}_actual_selection_observer_retired") }
                            saved.exceptionOrNull()?.let { error ->
                                val prior = captureFailure
                                if (prior == null) captureFailure = error else if (prior !== error) prior.addSuppressed(error)
                            }
                            captureFailure?.let { throw it }
                        }
                        if (throughLearning && requestFailure == null) {
                            check(deferredColdCaptureEnd == null)
                            deferredColdCaptureEnd = endCapture
                            captureFailure = read.exceptionOrNull()
                        } else {
                            val ended = runCatching { endCapture() }
                            val originalFailure = requestFailure
                            val retainedFailure = ended.exceptionOrNull()
                            if (originalFailure != null && retainedFailure != null && originalFailure !== retainedFailure) originalFailure.addSuppressed(retainedFailure)
                        }
                    }
                }
                val correlated = runCatching { captureProof?.let { proof ->
                    proof.put("request_id", row.requestID).put("application_local_port", row.applicationLocalPort)
                        .put("started_unix_ms", row.startedUnixMS).put("ended_unix_ms", row.endedUnixMS)
                        .put("correlation_kind", "actual_client_port_and_serial_request_window_not_attempt_custody")
                    val selected = proof.optJSONObject("before_end")?.getJSONArray("rows") ?: JSONArray()
                    val matches = JSONArray()
                    for (i in 0 until selected.length()) {
                        val value = selected.getJSONObject(i)
                        val portMatches = row.applicationLocalPort != null && value.getInt("source_port") == row.applicationLocalPort
                        val windowMatches = row.endedUnixMS != null && value.getLong("started_unix_ns") / 1_000_000 in row.startedUnixMS..row.endedUnixMS &&
                            value.getLong("finished_unix_ns") / 1_000_000 in row.startedUnixMS..row.endedUnixMS
                        if (portMatches && windowMatches) matches.put(value.getLong("sequence"))
                    }
                    proof.put("client_port_window_matching_sequences", matches)
                    // Zero/multiple rows and incomplete captures are retained honestly; they
                    // are not coerced into one matching/authorized/successful selection.
                } }
                correlated.exceptionOrNull()?.let {
                    if (captureFailure == null) captureFailure = it
                    captureProof?.put("failure_class", it.javaClass.simpleName)
                }
                val afterProxy = ownedProxy.settledSnapshot()
                val proof = scopedPublicResponseJSON(row).put("proxy_before", beforeProxy).put("proxy_after", afterProxy)
                    .put("request_correlation", "unique_serial_request_window_not_native_attempt_ID_equivalence")
                report.getJSONArray("public_requests").put(proof); checkpoint("${label}_actual_request_retained")
                if (selectionCaptureEnabled && !row.success && row.workerTerminated == true && !row.workerBusy &&
                    row.plainSocketClosed == true && row.socketCloseFailureTypes.isEmpty()) {
                    // One frozen read AFTER the original request has settled. This cannot
                    // select, renew or retry the failed request; it only preserves any
                    // already-published actual terminal adoption before owned cleanup.
                    val retained = runCatching { cache("${label}_failed_request_terminal_snapshot") }
                    retained.exceptionOrNull()?.let {
                        report.put("${label}_terminal_cache_failure_class", it.javaClass.simpleName)
                        checkpoint("${label}_terminal_cache_unknown_request_failure_unchanged")
                    }
                }
                captureFailure?.let { throw it }
                shared.settled(row); unchanged(epoch)
                val a = beforeProxy.getInt("accepted_connections"); val b = afterProxy.getInt("accepted_connections")
                if (expectedProxyAttempts == null) check(b > a) else check(b - a == expectedProxyAttempts)
                for (i in a until b) {
                    val receipt = afterProxy.getJSONArray("connections").getJSONObject(i)
                    check(receipt.getBoolean("approved_authority") && receipt.getBoolean("approved_run_header") &&
                        receipt.getBoolean("response_written") && receipt.getBoolean("socket_closed") && receipt.getInt("response_status") == 502 &&
                        receipt.getInt("upstream_connections") == 0 && receipt.getInt("business_forwarded_bytes") == 0 &&
                        receipt.getString("authority") == "${Shared.HOST}:443" &&
                        receipt.getLong("started_unix_ms") in row.startedUnixMS - 250..checkNotNull(row.endedUnixMS) + 250)
                }
                return row
            }
            fun awaitLearned(label: String, epoch: Epoch, auth: Authorized, row: AndroidScopedPublicResponseProbe.Report, cold: Boolean,
                priorIDs: Set<String> = emptySet()): RuntimeEnhancementTargetCacheEntry {
                val until = SystemClock.elapsedRealtime() + 8_000 // existing harness budget, not renewed traffic
                var awaitingNativeAck = false
                do {
                    val rows = cache("${label}_await_learning").entries.filter { it.recordId == auth.slot.record.recordId &&
                        it.source.publication.ownerEpoch == epoch.source.ownerEpoch && it.source.networkContextId == auth.status.networkContextId &&
                        it.source.dnsContextId == epoch.dns.dnsContextID }
                    check(rows.size <= 1)
                    if (rows.isNotEmpty()) {
                        val entry = rows.single()
                        check(entry.target == domain)
                        if (shared.sourceMatches(entry, auth.slot, auth.review, epoch.choices, epoch.rule, epoch.source, epoch.config, epoch.dns, auth.status)) {
                            val actual = entry.transfer.adoptionsList.filter { shared.inWindow(it, row) }
                            val complete = actual.filter { it.stage == "transport_closed" && "DIRECT" in it.adapterChainList }
                            val failed = actual.filter { it.stage == "adapter_error" }
                            if (cold && failed.size == 1 && complete.size == 1) {
                                val bad = failed.single(); val good = complete.single()
                                check(bad.selection.rankBasis == "original_rule_preferred" && bad.selection.actualAttemptLane == "rank_selected" && bad.uploadBytes == 0L && bad.downloadBytes == 0L)
                                check(good.selection.actualAttemptLane == "ordered_prebusiness_fallback" && good.candidateIdentity != bad.candidateIdentity &&
                                    good.selection.selectedCandidateIdentity == bad.candidateIdentity && good.selection.trialIdentitySha256.isEmpty() && good.selection.comparisonIdentitySha256.isEmpty())
                                if (!selectionCaptureEnabled) return entry
                                awaitingNativeAck = true
                                val token = checkNotNull(selectionCaptureToken) { "cold native ACK capture token missing" }
                                val observed = boundedSelectionCapture(Mihomo.readRouteSelectionDiagnosticCaptureJSON(token), epoch)
                                check(observed.getString("capture_token") == token && observed.getLong("dropped_count") == 0L)
                                val identity = good.candidateIdentity
                                val candidateSHA = if (Regex("sha256:[0-9a-f]{64}").matches(identity)) identity
                                    else "sha256:" + Shared.sha256(("route-selection-diagnostic-candidate-v1\u0000" + identity).toByteArray(Charsets.UTF_8))
                                val capturedRows = observed.getJSONArray("rows")
                                val beginSource = observed.getJSONObject("begin_source")
                                val settled = (0 until capturedRows.length()).map(capturedRows::getJSONObject).filter { event ->
                                    event.getString("event_kind") == "scoped_observation_return" &&
                                        event.getString("outcome_stage") == "mobile_terminal_settled" &&
                                        event.getBoolean("stage_accepted_known") && event.getBoolean("stage_accepted") &&
                                        event.getBoolean("connection_closed_known") && event.getBoolean("connection_closed") &&
                                        event.getInt("source_port") == row.applicationLocalPort && event.getInt("destination_port") == 443 &&
                                        event.getString("network") == "tcp" && event.getString("rule_fingerprint") == epoch.rule.ruleFingerprint &&
                                        event.getInt("rule_index") == epoch.rule.ruleIndex && event.getBoolean("source_matches_begin") &&
                                        event.getBoolean("owner_same_at_observation") && event.getJSONObject("source").toString() == beginSource.toString() &&
                                        event.getString("candidate_sha256") == candidateSHA
                                }
                                val captures = report.getJSONArray("route_selection_diagnostics")
                                val proof = (0 until captures.length()).map(captures::getJSONObject).single { it.getString("label") == label }
                                proof.put("cold_ack_read", observed).put("cold_native_ack_matched_count", settled.size)
                                checkpoint("${label}_actual_native_ACK_observation_read")
                                check(settled.size <= 1) { "cold native ACK correlation ambiguous" }
                                if (settled.size == 1) return entry
                            }
                            if (!cold && complete.any { it.attemptId !in priorIDs && it.selection.actualAttemptLane == "rank_selected" &&
                                    it.selection.selectedCandidateIdentity == it.candidateIdentity && it.selection.rankBasis != "original_rule_preferred" &&
                                    it.selection.trialIdentitySha256.isEmpty() && it.selection.comparisonIdentitySha256.isEmpty() }) return entry
                        }
                    }
                    SystemClock.sleep(100)
                } while (SystemClock.elapsedRealtime() < until)
                if (awaitingNativeAck) error("actual current-source $label raw adoption present but native ACK settlement missing within original budget")
                error("actual current-source $label adoption missing; no old-source or synthetic substitution")
            }
            fun learned(label: String, epoch: Epoch, auth: Authorized, row: AndroidScopedPublicResponseProbe.Report, cold: Boolean,
                priorIDs: Set<String> = emptySet()): RuntimeEnhancementTargetCacheEntry {
                var originalFailure: Throwable? = null
                try {
                    return awaitLearned(label, epoch, auth, row, cold, priorIDs)
                } catch (error: Throwable) {
                    originalFailure = error; throw error
                } finally {
                    if (cold) try { deferredColdCaptureEnd?.invoke() } catch (endFailure: Throwable) {
                        val prior = originalFailure
                        if (prior == null) throw endFailure
                        if (prior !== endFailure) prior.addSuppressed(endFailure)
                    }
                }
            }
            wire.start(fixture, preferences.smartRouting)
            val n1 = readEpoch("N1")
            check(grants.readGrants(fixture).slotsCount == 0 && cache("N1_before_confirmation").entries.isEmpty())
            val a1 = authorizeNewReview("N1", n1)
            if (inFlightSlice) {
                val beforeCache = cache("inflight_N1_before_original_request").entries
                check(beforeCache.isEmpty())
                val result = AtomicReference<AndroidScopedPublicResponseProbe.Report?>()
                val requestFailure = AtomicReference<Throwable?>()
                val beforePeer = ownedProxy.settledSnapshot()
                ownedProxy.holdNextApprovedConnect()
                selectionCaptureCleanupUnknown = true
                val beginRaw = Mihomo.beginRouteSelectionDiagnosticCaptureJSON(n1.source.ownerEpoch, n1.source.artifactSha256)
                check(beginRaw.toByteArray(Charsets.UTF_8).size <= 64 * 1024)
                val began = JSONObject(beginRaw)
                selectionCaptureToken = began.getString("capture_token")
                check(Regex("rsdc1:[0-9a-f]{32}").matches(checkNotNull(selectionCaptureToken)))
                selectionCaptureCleanupUnknown = false
                check(began.getString("owner_epoch") == n1.source.ownerEpoch && began.getString("artifact_sha256") == n1.source.artifactSha256)
                report.put("inflight_original_capture_begin", began)
                val caller = Thread({
                    try { result.set(probe.request("old_network_inflight_original")) }
                    catch (error: Throwable) { requestFailure.set(error) }
                }, "owned-network-inflight-original")
                fun wifi(enabled: Boolean) {
                    instrumentationShell(if (enabled) "svc wifi enable" else "svc wifi disable")
                }
                try {
                    caller.start()
                    check(ownedProxy.awaitHeldConnect(3_000)) { "actual original CONNECT must be held before network change" }
                    unchanged(n1)
                    val changeMarker = System.currentTimeMillis()
                    report.put("inflight_held_peer", ownedProxy.snapshot()).put("inflight_wifi_disable_requested_unix_ms", changeMarker)
                        .put("inflight_wifi_disable_requested_elapsed_ms", SystemClock.elapsedRealtime())
                    testChangedWiFi = true
                    wifi(false)
                    val deadline = SystemClock.elapsedRealtime() + 20_000
                    var loss: Pair<Long, AndroidRoutingNetworkContext?>? = null
                    do {
                        loss = changes.firstOrNull { it.first > changeMarker && (it.second == null || it.second?.transport != AndroidRoutingNetworkTransport.WIFI) }
                        if (loss != null) break
                        SystemClock.sleep(10)
                    } while (SystemClock.elapsedRealtime() < deadline)
                    wifi(true)
                    report.put("inflight_framework_loss_observed_unix_ms", checkNotNull(loss).first)
                        .put("inflight_no_caller_interrupt", true).put("inflight_no_peer_close", true)
                    caller.join(26_000) // Original25s request budget, never resent or extended.
                    check(!caller.isAlive) { "original request worker did not terminate within its original bound" }
                    requestFailure.get()?.let { throw it }
                    val original = checkNotNull(result.get())
                    shared.settled(original)
                    report.getJSONArray("public_requests").put(scopedPublicResponseJSON(original).put("role", "original_inflight_old_network_not_replayed")
                        .put("proxy_before", beforePeer).put("proxy_after", ownedProxy.settledSnapshot()))
                    check(!original.success && !original.httpRequestSent && !original.httpRequestWriteStarted && !original.completeResponse)
                    val nativeTerminalDeadline = SystemClock.elapsedRealtime() + 8_000
                    var returns = emptyList<JSONObject>()
                    do {
                    val captured = JSONObject(Mihomo.readRouteSelectionDiagnosticCaptureJSON(checkNotNull(selectionCaptureToken)))
                    report.put("inflight_original_capture_after_return", captured)
                    check(captured.getLong("dropped_count") == 0L)
                    val events = captured.getJSONArray("rows")
                    returns = (0 until events.length()).map(events::getJSONObject).filter {
                        it.getString("event_kind") == "scoped_whole_dial_return" && it.getInt("source_port") == original.applicationLocalPort &&
                            it.getInt("destination_port") == 443 && it.getString("rule_fingerprint") == n1.rule.ruleFingerprint &&
                            it.getBoolean("source_matches_begin") && it.getBoolean("owner_same_at_observation") &&
                            it.getJSONObject("source").toString() == began.getJSONObject("begin_source").toString() &&
                            it.getLong("started_unix_ns") / 1_000_000 >= original.startedUnixMS - 250
                    }
                    if (returns.isNotEmpty()) break
                    SystemClock.sleep(100)
                    } while (SystemClock.elapsedRealtime() < nativeTerminalDeadline)
                    check(returns.size == 1 && returns.single().getLong("finished_unix_ns") >= (checkNotNull(loss).first + 1) * 1_000_000 &&
                        !returns.single().getBoolean("returned_connection")) { "old native return must actually follow new network publication" }
                    val end = JSONObject(Mihomo.endRouteSelectionDiagnosticCaptureJSON(checkNotNull(selectionCaptureToken)))
                    report.put("inflight_original_capture_ended", end)
                    check(end.getBoolean("closed") && end.getBoolean("observer_released") && end.getBoolean("timer_released"))
                    selectionCaptureToken = null
                    val restoreUntil = SystemClock.elapsedRealtime() + 90_000
                    do {
                        val current = AndroidRoutingNetworkContextAuthority.snapshot()
                        if (current != null && current.transport == AndroidRoutingNetworkTransport.WIFI && current != n1.network &&
                            current.dnsEpoch > n1.network.dnsEpoch && current.routeEpoch > n1.network.routeEpoch) break
                        SystemClock.sleep(100)
                    } while (SystemClock.elapsedRealtime() < restoreUntil)
                    val current = checkNotNull(AndroidRoutingNetworkContextAuthority.snapshot())
                    check(current.transport == AndroidRoutingNetworkTransport.WIFI && current != n1.network && current.dnsEpoch > n1.network.dnsEpoch &&
                        current.routeEpoch > n1.network.routeEpoch)
                    val afterCache = cache("inflight_after_old_native_return_before_new_authority").entries
                    check(afterCache.isEmpty()) { "old network late result created scoped health or adopted credit" }
                    val oldSlot = grants.readGrants(fixture).slotsList.single { it.record.recordId == a1.slot.record.recordId }
                    check(oldSlot.record == a1.slot.record)
                    retainChanges()
                    report.put("old_inflight_result_no_new_learning_proved", true).put("actual_wifi_loss_restore_proved", true)
                        .put("experiment_passed", true).put("next_network_coldwarm_recovery_proved", false)
                        .put("late_native_custody_proved", false).put("post_return_frozen_cache_no_credit_proved", true)
                    checkpoint("actual_old_inflight_native_return_after_network_loss_no_new_credit")
                    return // Outer finally owns exact fixture/current resources and WiFi restore.
                } finally {
                    wifi(true)
                }
            }
            val cold1 = request("N1_cold", n1, 1, throughLearning = true); shared.full(cold1)
            val coldEntry1 = learned("N1_cold", n1, a1, cold1, true)
            val warm1 = request("N1_warm", n1, 0); shared.full(warm1)
            val warmEntry1 = learned("N1_warm", n1, a1, warm1, false, coldEntry1.transfer.adoptionsList.map { it.attemptId }.toSet())
            val oldIDs = warmEntry1.transfer.adoptionsList.map { it.attemptId }.toSet()
            report.put("N1_last_cache_entry_base64", Shared.encoded(warmEntry1.toByteArray()))
            var physicalRecoveryDeadline: Long? = null
            if (physicalNetworkCycle) {
                check(selectionCaptureToken == null && deferredColdCaptureEnd == null)
                report.put("network_cycle_original_session_base64", Shared.encoded(n1.session.toByteArray()))
                    .put("network_cycle_original_artifact_base64", Shared.encoded(n1.artifact.toByteArray()))
                checkpoint("N1_actual_cold_ACK_warm_complete_waiting_authorized_wifi_loss")
                val lossDeadline = SystemClock.elapsedRealtime() + 90_000
                var lost = false
                do {
                    check(changeCount.get() <= 64)
                    lost = changes.any { it.second == null || it.second?.transport != AndroidRoutingNetworkTransport.WIFI }
                    if (lost) break
                    SystemClock.sleep(100)
                } while (SystemClock.elapsedRealtime() < lossDeadline)
                check(lost) { "no actual framework WiFi loss/alternate-underlay observation" }
                retainChanges(); checkpoint("actual_framework_wifi_loss_observed_waiting_restore")
                val restoreDeadline = SystemClock.elapsedRealtime() + 90_000
                var restored = false
                do {
                    val current = AndroidRoutingNetworkContextAuthority.snapshot()
                    restored = current != null && current.transport == AndroidRoutingNetworkTransport.WIFI && current != n1.network &&
                        current.dnsEpoch > n1.network.dnsEpoch && current.routeEpoch > n1.network.routeEpoch
                    if (restored) {
                        physicalRecoveryDeadline = SystemClock.elapsedRealtime() + 8_000
                        break
                    }
                    SystemClock.sleep(100)
                } while (SystemClock.elapsedRealtime() < restoreDeadline)
                check(restored) { "no actual restored WiFi/new DNS-route generation" }
                retainChanges(); checkpoint("actual_framework_restored_wifi_new_generation_observed")
            } else {
                checkpoint("N1_actual_learning_retained_before_exact_owned_stop")
                wire.stop(host.tunnelStatus()); shared.stopped(host)
                val stop = host.tunnelStatus(); val nativeWorker = AndroidNetpilotTunnelNativeWorker.state()
                val data = runCatching { AndroidVpnProcessController.dataPlaneEvidenceBundle()?.resources }
                val native = runCatching { AndroidVpnProcessController.nativeRuntimeResourceEvidence() }
                check(stop.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED && AndroidVpnProcessController.activeService == null &&
                    data.isSuccess && data.getOrNull() == null && native.isSuccess && native.getOrNull() == null &&
                    !nativeWorker.operationActive && nativeWorker.acceptedOperationCount.toLong() == 0L && !nativeWorker.restartRequired)
                report.put("owned_stop_status_base64", Shared.encoded(stop.toByteArray())).put("owned_stop_resources_released", true)
                retainChanges(); checkpoint("N1_owned_stop_resources_verified_not_global_radio_loss")
                wire.start(fixture, preferences.smartRouting)
                val resumed = readEpoch("unchanged_restart")
                check(resumed.session.ref.opaqueId != n1.session.ref.opaqueId && resumed.source.ownerEpoch != n1.source.ownerEpoch &&
                    resumed.config.configurationRevision == n1.config.configurationRevision && resumed.rule == n1.rule)
                check(grants.readGrants(fixture).slotsList.single() == a1.slot)
                val rebound = shared.awaitGrantInstalled(host, resumed.network, resumed.source)
                // Start compiles a new session-scoped controller credential into the artifact.
                check(rebound.ownerEpoch != a1.status.ownerEpoch && rebound.ownerEpoch == resumed.source.ownerEpoch &&
                    rebound.loadedArtifactSha256 == "sha256:${resumed.artifact.configSha256}")
                val retained = cache("unchanged_restart_old_facts").entries.single { it.id == warmEntry1.id }
                check(retained.recordId == a1.slot.record.recordId && retained.source == warmEntry1.source &&
                    retained.observedAtUnixMs == warmEntry1.observedAtUnixMs && retained.validUntilUnixMs == warmEntry1.validUntilUnixMs &&
                    retained.transfer.adoptionsList == warmEntry1.transfer.adoptionsList)
                if (retained.transfer.hasCurrent()) {
                    val current = retained.transfer.current
                    check(!current.sourceCurrent && !current.receiptCustodyCurrent && !current.hasTrial())
                }
                report.put("unchanged_restart_status_base64", Shared.encoded(rebound.toByteArray()))
                checkpoint("unchanged_consent_revalidated_by_new_owner_without_confirm")

                wire.stop(host.tunnelStatus()); shared.stopped(host)
                // Exercise the separate fresh-review path with an actual change to this
                // disposable profile. The controlled target and its original YAML rule stay identical.
                val direct = PathRef.newBuilder().setType(PathType.PATH_TYPE_DIRECT).build()
                wire.mutate("owner_cycle_configuration_change", ExecuteRequest.newBuilder().setUpsertRuleOverlay(
                    UpsertRuleOverlayRequest.newBuilder().setProfileId(fixture).setExpectedConfigurationRevision(resumed.config.configurationRevision)
                        .setCreate(RuleOverlayCommand.newBuilder().setName("Owner cycle review boundary").setEnabled(true)
                            .setKind(RuntimeMatchKind.RUNTIME_MATCH_KIND_DOMAIN).setValue("unused-$run.invalid")
                            .addCandidatePaths(direct).setFixedPath(direct).setStrategy(RuntimeStrategy.RUNTIME_STRATEGY_MANUAL_ORDER)
                            .setCacheTtlSeconds(3600))).build(), Operation.OPERATION_UPSERT_RULE_OVERLAY)
                wire.start(fixture, preferences.smartRouting)
            }
            // Actual network retirement is observed before any new catalog admission/choices.
            // The old descriptor is only a read-only rule correlation, never authority.
            val n2RecoveryDeadline = if (physicalNetworkCycle) checkNotNull(physicalRecoveryDeadline) else null
            var n2 = readEpoch("N2", if (physicalNetworkCycle) n1 else null, n2RecoveryDeadline)
            if (physicalNetworkCycle) {
                check(n2.network != n1.network && n2.network.dnsEpoch > n1.network.dnsEpoch && n2.network.routeEpoch > n1.network.routeEpoch &&
                    n2.config.configurationRevision == n1.config.configurationRevision && n2.config.routingPolicy == n1.config.routingPolicy &&
                    n2.rule.ruleFingerprint == n1.rule.ruleFingerprint && n2.rule.originalAdapter == n1.rule.originalAdapter)
                report.put("network_cycle_session_changed", n2.session != n1.session).put("network_cycle_owner_changed", n2.source.ownerEpoch != n1.source.ownerEpoch)
                    .put("actual_wifi_loss_restore_proved", true)
            } else check(n2.network.androidNetworkGeneration > n1.network.androidNetworkGeneration && n2.source.ownerEpoch != n1.source.ownerEpoch &&
                n2.session.ref.opaqueId != n1.session.ref.opaqueId && n2.config.configurationRevision != n1.config.configurationRevision &&
                n2.config.routingPolicy == n1.config.routingPolicy && n2.rule == n1.rule)
            check(changes.any { it.second == n1.network } && changes.any { it.second == n2.network })
            val oldSlot = grants.readGrants(fixture).slotsList.single { it.record.recordId == a1.slot.record.recordId }
            check(oldSlot.record == a1.slot.record && oldSlot.record.permissions == a1.slot.record.permissions && oldSlot.desiredState in setOf("active", "needs_review"))
            if (!physicalNetworkCycle) check(oldSlot.desiredState == "needs_review" && oldSlot.reason == "configuration_changed" &&
                oldSlot.slotRevision != a1.slot.slotRevision && oldSlot.revision > a1.slot.revision)
            val requireSameScopeReissue = physicalNetworkCycle && !inFlightSlice
            val refreshObservations = JSONArray()
            report.put("N2_original_refresh_observations", refreshObservations)
                .put("N2_old_consent_desired_state", oldSlot.desiredState)
                .put("N2_old_consent_reason", oldSlot.reason)
                .put("N2_old_consent_slot_base64", Shared.encoded(oldSlot.toByteArray()))
            if (requireSameScopeReissue) report.put("N2_extra_Confirm_sent", false)
            val inactiveDeadline = n2RecoveryDeadline ?: (SystemClock.elapsedRealtime() + 8_000)
            var inactiveScoped: ScopedEnhancementExecutionStatus? = null
            while (SystemClock.elapsedRealtime() < inactiveDeadline) {
                unchanged(n2, boundedRecovery = physicalNetworkCycle)
                val monitor = host.tunnelStatus().runtime.monitor
                refreshObservations.put(JSONObject().put("observed_unix_ms", System.currentTimeMillis())
                    .put("refresh_state", monitor.adaptiveRoutePlanRefreshState.name)
                    .put("scoped_status_present", monitor.hasScopedEnhancement()))
                report.put("N2_last_scoped_status_base64", if (monitor.hasScopedEnhancement())
                    Shared.encoded(monitor.scopedEnhancement.toByteArray()) else JSONObject.NULL)
                if (monitor.hasScopedEnhancement()) {
                    val status = monitor.scopedEnhancement
                    val knownInert = status.hasInstalled() && !status.installed && status.scopeCount == 0
                    val validReissue = physicalNetworkCycle && status.hasInstalled() && status.installed && status.hasCurrent() && status.current &&
                        status.scopeCount == 1 && status.ownerEpoch == n2.source.ownerEpoch && status.loadedArtifactSha256 == n2.source.artifactSha256 &&
                        status.androidNetworkGeneration == n2.network.androidNetworkGeneration && status.networkGeneration == n2.network.revision &&
                        status.dnsEpoch == n2.network.dnsEpoch && status.routeEpoch == n2.network.routeEpoch
                    // A transient clear is expected while the same active scope is
                    // rebuilt. Only the unchanged 8s window decides recovery failure.
                    if ((validReissue || !requireSameScopeReissue && knownInert) && SystemClock.elapsedRealtime() < inactiveDeadline) inactiveScoped = status
                }
                if (inactiveScoped != null) break
                val remaining = inactiveDeadline - SystemClock.elapsedRealtime()
                if (remaining > 0) SystemClock.sleep(minOf(100L, remaining))
            }
            val finalOldSlot = if (requireSameScopeReissue && inactiveScoped == null) grants.readGrants(fixture).slotsList.singleOrNull {
                it.record.recordId == a1.slot.record.recordId
            } else oldSlot
            report.put("N2_last_old_consent_desired_state", finalOldSlot?.desiredState ?: JSONObject.NULL)
                .put("N2_last_old_consent_reason", finalOldSlot?.reason ?: JSONObject.NULL)
                .put("N2_last_old_consent_slot_base64", finalOldSlot?.let { Shared.encoded(it.toByteArray()) } ?: JSONObject.NULL)
            val sameScopeReissued = physicalNetworkCycle && inactiveScoped?.installed == true
            report.put("N2_before_new_review_inactive_scoped_status_base64", inactiveScoped?.let { Shared.encoded(it.toByteArray()) } ?: JSONObject.NULL)
                .put("N2_old_execution", if (sameScopeReissued) "old_learning_inert_same_consent_current_network_reissued"
                    else if (requireSameScopeReissue) "same_active_consent_current_network_reissue_not_observed"
                    else "inert_current_parent_changed_requires_NEW_review")
                .put("old_review_automatically_confirmed", false)
            checkpoint("N2_old_committed_intent_not_runtime_permission")
            val beforeInert = cache("N2_before_new_review").entries
            if (physicalNetworkCycle) {
                val retained = beforeInert.single()
                check(retained.id == warmEntry1.id && retained.observedAtUnixMs == warmEntry1.observedAtUnixMs &&
                    retained.validUntilUnixMs == warmEntry1.validUntilUnixMs &&
                    retained.transfer.toBuilder().clearCurrent().build() == warmEntry1.transfer.toBuilder().clearCurrent().build() &&
                    retained.datagramAttemptsList == warmEntry1.datagramAttemptsList)
                val readAt = System.currentTimeMillis()
                retained.setupPriorsList.forEach { prior ->
                    check((!prior.hasSourceCurrent() || !prior.sourceCurrent) && (!prior.hasEligibleForRank() || !prior.eligibleForRank))
                    check(warmEntry1.setupPriorsList.any { it.toBuilder().clearState().clearSourceCurrent().clearPermissionCurrent().clearEligibleForRank().build() ==
                        prior.toBuilder().clearState().clearSourceCurrent().clearPermissionCurrent().clearEligibleForRank().build() })
                }
                warmEntry1.setupPriorsList.filter { it.validUntilUnixMs > readAt }.forEach { old ->
                    check(retained.setupPriorsList.any { it.candidateIdentity == old.candidateIdentity && it.validUntilUnixMs == old.validUntilUnixMs })
                }
                retained.responseStartPriorsList.forEach { prior ->
                    check((!prior.hasSourceCurrent() || !prior.sourceCurrent) && (!prior.hasEligibleForRank() || !prior.eligibleForRank))
                    check(warmEntry1.responseStartPriorsList.any { it.toBuilder().clearState().clearSourceCurrent().clearPermissionCurrent().clearEligibleForRank().build() ==
                        prior.toBuilder().clearState().clearSourceCurrent().clearPermissionCurrent().clearEligibleForRank().build() })
                }
                warmEntry1.responseStartPriorsList.filter { it.validUntilUnixMs > readAt }.forEach { old ->
                    check(retained.responseStartPriorsList.any { it.candidateIdentity == old.candidateIdentity && it.validUntilUnixMs == old.validUntilUnixMs })
                }
            }
            check(beforeInert.all { it.source == warmEntry1.source && it.recordId == a1.slot.record.recordId })
            beforeInert.forEach { entry -> if (entry.hasTransfer() && entry.transfer.hasCurrent()) {
                val current = entry.transfer.current
                check(!current.hasSourceCurrent() || !current.sourceCurrent) // unknown is not true custody
                if (!sameScopeReissued) check(!current.hasPermissionCurrent() || !current.permissionCurrent)
                check(!current.hasReceiptCustodyCurrent() || !current.receiptCustodyCurrent)
                check(!current.hasTrial())
            } }
            checkpoint("N2_original_refresh_terminal_and_retained_old_facts")
            check(inactiveScoped != null) { "original 8s refresh window ended without required scoped status; see retained refresh/slot/cache evidence" }
            if (requireSameScopeReissue) check(oldSlot.desiredState == "active" && finalOldSlot == a1.slot && sameScopeReissued) {
                "physical network return did not reissue the unchanged active consent; no new Confirm will be sent"
            }
            val a2: Authorized
            if (sameScopeReissued) {
                // Observe old history first. Fresh choices below are only a descriptor read;
                // no new Confirm or grant mutation is sent for a valid existing scope.
                n2 = readEpoch("N2_current_same_scope")
                val currentSlot = grants.readGrants(fixture).slotsList.single { it.record.recordId == a1.slot.record.recordId }
                report.put("N2_last_old_consent_desired_state", currentSlot.desiredState)
                    .put("N2_last_old_consent_reason", currentSlot.reason)
                    .put("N2_last_old_consent_slot_base64", Shared.encoded(currentSlot.toByteArray()))
                check(currentSlot.desiredState == "active" && currentSlot == a1.slot)
                check(n2.choices.catalogIdentitySha256 == n1.choices.catalogIdentitySha256 &&
                    n2.choices.catalogIdentitySha256 == warmEntry1.source.catalogIdentitySha256 && n2.rule == n1.rule && n2.source == n1.source)
                val currentStatus = shared.awaitGrantInstalled(host, n2.network, n2.source)
                check(currentStatus.nativeEpoch == a1.status.nativeEpoch && currentStatus.ruleRevision == a1.status.ruleRevision &&
                    currentStatus.proxyRevision == a1.status.proxyRevision)
                a2 = Authorized(a1.review, currentSlot, currentStatus)
                report.put("same_explicit_scope_current_network_reissued", true).put("N2_extra_Confirm_sent", false)
                checkpoint("N2_existing_consent_revalidated_no_old_learning_or_new_Confirm")
            } else {
            val inert = request("N2_old_grant_inert", n2, null)
            check(!inert.success && !inert.tlsIdentityVerified && !inert.httpRequestWriteStarted && !inert.httpRequestSent && !inert.completeResponse)
            shared.readRawMatch(wire, file, report, fixture, domain, n2.network, n2.source, n2.config.configurationRevision, n2.rule, inert)
            val afterInert = cache("N2_inert_no_learning").entries
            check(afterInert.none { it.source.networkContextId != warmEntry1.source.networkContextId })
            afterInert.filter { it.recordId == a1.slot.record.recordId }.forEach { entry ->
                check(entry.transfer.adoptionsList.map { it.attemptId }.toSet() == oldIDs)
            }
            report.put("old_source_execution_inert_proved", true).put("new_review_needed_before_enhancement", true)
            checkpoint("N2_actual_original_failure_old_learning_not_borrowed")
            // Explicit NEW current N2 review/confirmation, not automatic network recovery.
            a2 = authorizeNewReview("N2", n2)
            check(a2.review.reviewId != a1.review.reviewId && a2.review.reviewSha256 != a1.review.reviewSha256 &&
                a2.slot.record.reviewSha256 == a2.review.reviewSha256 && a2.slot.record.permissions == a1.slot.record.permissions &&
                a2.slot.record.recordId != a1.slot.record.recordId && a2.slot.record.revision > a1.slot.record.revision)
            report.put("N2_extra_Confirm_sent", true)
            }
            val cold2 = request("N2_NEW_review_cold", n2, 1, throughLearning = true); shared.full(cold2)
            val coldEntry2 = learned("N2_NEW_review_cold", n2, a2, cold2, true)
            if (physicalNetworkCycle) {
                check(coldEntry2.id != warmEntry1.id && coldEntry2.transfer.adoptionsList.none { it.attemptId in oldIDs })
                check(coldEntry2.setupPriorsList.all { it.firstObservedUnixMs >= cold2.startedUnixMS - 250 } &&
                    coldEntry2.responseStartPriorsList.all { it.firstObservedUnixMs >= cold2.startedUnixMS - 250 })
            }
            check((physicalNetworkCycle || coldEntry2.source.publication.ownerEpoch != warmEntry1.source.publication.ownerEpoch) &&
                coldEntry2.source.networkContextId != warmEntry1.source.networkContextId && coldEntry2.source.dnsContextId != warmEntry1.source.dnsContextId)
            val warm2 = request("N2_NEW_review_warm", n2, 0); shared.full(warm2)
            val warmEntry2 = learned("N2_NEW_review_warm", n2, a2, warm2, false, coldEntry2.transfer.adoptionsList.map { it.attemptId }.toSet())
            // Explicit UI reading only, while this original exact owner is still
            // alive. No extra request, review, grant renewal or replacement flow.
            if (args.getString("netpilotScopedPublicOwnerCycleJ3Ui") == "true") {
                report.put("j3_ui_observer", "started").put("j3_ui_extra_business_requests", 0)
                checkpoint("N2_original_warm_complete_before_opt_in_J3_UI")
                OwnedScopedPublicJ3UiObserver.observe(context, run, fixture, domain,
                    n2.source, n2.config.configurationRevision, n2.session, n2.artifact, n2.network,
                    cold2, warm2, coldEntry2, warmEntry2, report,
                    readCache = ::cache,
                    readEvidence = { label, request -> wire.read(label, request) },
                    checkpoint = ::checkpoint)
            }
            report.put("N2_last_cache_entry_base64", Shared.encoded(warmEntry2.toByteArray()))
                .put("explicit_NEW_review_recovery_passed", !sameScopeReissued).put("automatic_old_authority_recovery_claimed", false)
                .put("experiment_passed", true)
            retainChanges(); checkpoint("owner_cycle_two_stage_current_source_learning_complete")
        } catch (error: Throwable) {
            failure = error
            report.put("failure_class", error.javaClass.simpleName)
            checkpoint("owner_cycle_failure_retained")
            throw error
        } finally {
            val restoredWiFi = runCatching { if (testChangedWiFi) {
                instrumentationShell("svc wifi enable")
                val until = SystemClock.elapsedRealtime() + 60_000
                var actualWiFi = false
                do {
                    actualWiFi = manager.allNetworks.any { candidate -> manager.getNetworkCapabilities(candidate)?.let {
                        it.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) && !it.hasTransport(NetworkCapabilities.TRANSPORT_VPN) &&
                            it.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET) && it.hasCapability(NetworkCapabilities.NET_CAPABILITY_VALIDATED)
                    } == true }
                    if (actualWiFi) break
                    SystemClock.sleep(100)
                } while (SystemClock.elapsedRealtime() < until)
                report.put("inflight_cleanup_actual_validated_WiFi_restored", actualWiFi)
                check(actualWiFi) { "WiFi enable requested but actual validated physical WiFi not restored" }
            } }
            val diagnosticClosed = runCatching {
                val deferredFailure = runCatching { deferredColdCaptureEnd?.invoke() }.exceptionOrNull()
                val fallback = runCatching {
                selectionCaptureToken?.let { token ->
                    val raw = Mihomo.endRouteSelectionDiagnosticCaptureJSON(token)
                    check(raw.toByteArray(Charsets.UTF_8).size <= 64 * 1024)
                    val ended = JSONObject(raw)
                    report.put("route_selection_diagnostic_cleanup", ended)
                    check(ended.getBoolean("closed") && ended.getBoolean("observer_released") && ended.getBoolean("timer_released"))
                    selectionCaptureToken = null
                }
                check(!selectionCaptureCleanupUnknown) { "native diagnostic registration cleanup unknown; data restore is not observer proof" }
                }
                if (deferredFailure != null) {
                    fallback.exceptionOrNull()?.let { if (it !== deferredFailure) deferredFailure.addSuppressed(it) }
                    throw deferredFailure
                }
                fallback.getOrThrow()
            }
            val unsubscribe = runCatching { subscription?.close() }
            val closed = runCatching {
                proxy?.close()
                proxy?.snapshot()?.let { report.put("owned_proxy_cleanup", it)
                    check(it.getBoolean("server_closed") && it.getBoolean("worker_terminated") && !it.getBoolean("socket_active")) }
            }
            // Existing exact-owned restore revokes every current owned slot, including either
            // generation if still present. A replaced old record is already non-current; never
            // send an old stale-CAS revoke or delete another user's grant.
            val cleaned = runCatching { shared.restore(context, host, core, runtime, grants, wire, file, report, false, awaitFullResources = true) }
            val cleanupFailure = restoredWiFi.exceptionOrNull() ?: diagnosticClosed.exceptionOrNull() ?: unsubscribe.exceptionOrNull() ?: closed.exceptionOrNull() ?: cleaned.exceptionOrNull()
            if (cleanupFailure != null) {
                report.put("cleanup", "failed").put("cleanup_failure_class", cleanupFailure.javaClass.simpleName)
                checkpoint("owner_cycle_cleanup_failed_recover_exact_run")
                if (failure != null) { if (failure !== cleanupFailure) failure.addSuppressed(cleanupFailure) } else throw cleanupFailure
            }
        }
    }

    private fun instrumentationShell(command: String) {
        require(command in setOf("svc wifi enable", "svc wifi disable"))
        InstrumentationRegistry.getInstrumentation().uiAutomation.executeShellCommand(command).use { descriptor ->
            android.os.ParcelFileDescriptor.AutoCloseInputStream(descriptor).use { it.readBytes() }
        }
    }
}
