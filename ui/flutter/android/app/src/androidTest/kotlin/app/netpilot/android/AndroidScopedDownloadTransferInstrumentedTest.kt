package app.netpilot.android

import android.content.Context
import android.net.ConnectivityManager
import android.net.DnsResolver
import android.net.NetworkCapabilities
import android.net.VpnService
import android.os.Bundle
import android.os.CancellationSignal
import android.os.SystemClock
import android.util.AtomicFile
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import app.netpilot.contract.v1.*
import app.netpilot.android.AndroidScopedPublicLearningInstrumentedTest.Companion as Shared
import io.nekohasekai.mihomo.Mihomo
import java.io.File
import java.io.InputStream
import java.net.InetAddress
import java.net.InetSocketAddress
import java.net.Socket
import java.net.URI
import java.util.UUID
import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicReference
import javax.net.ssl.SNIHostName
import javax.net.ssl.SSLSocket
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assume.assumeTrue
import org.junit.Test
import org.junit.runner.RunWith

/**
 * Opt-in owned P10 positive and bounded control slices, never complete P10/Goal acceptance.
 * Ten real resources in the original Linux E4e order; no active probes, hedge,
 * caller-selected business adapter, manufactured trial, body witness or retries.
 * Independent original source/proxy receipts must still be joined by the runner.
 */
@RunWith(AndroidJUnit4::class)
class AndroidScopedDownloadTransferInstrumentedTest {
    private val shared = AndroidScopedPublicLearningInstrumentedTest()

    @Test fun explicitRuleDefaultPresetLearnsCompleteDownloadsAndPreservesHeldFlow() = runDownloadCase(false)

    @Test fun actualEarlyProgressBudgetStopsFutureTrialsAndOrdinaryUiPausesExactTarget() = runDownloadCase(true)

    private fun runDownloadCase(earlyProgress: Boolean) {
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val args = InstrumentationRegistry.getArguments()
        assumeTrue("explicit owned scoped download fixture only", args.getString("netpilotScopedDownload") == "true" &&
            (args.getString("netpilotP10EarlyProgress") == "true") == earlyProgress)
        val baseline1SelectionCapture = args.getString("netpilotP10Baseline1SelectionCapture") == "true"
        val resourceSelectionCapture = args.getString("netpilotP10ResourceSelectionCapture") == "true"
        check(!baseline1SelectionCapture || !resourceSelectionCapture) { "choose one owned P10 diagnostic mode" }
        val context = instrumentation.targetContext
        val input = Input.load(context, args)
        check((input.mode == CaseMode.EARLY_PROGRESS) == earlyProgress)
        check(!earlyProgress || !baseline1SelectionCapture && !resourceSelectionCapture)
        val entryBegan = SystemClock.elapsedRealtime()
        val entryDeadline = entryBegan + 240_000L // New case only:180s business +60s cleanup; old case unchanged.
        val uiDirectory = File(context.filesDir, "targetlab/" + input.run)
        val uiAck = File(uiDirectory, "finish-ui")
        if (earlyProgress) {
            check(uiDirectory.mkdirs() || uiDirectory.isDirectory)
            check(uiDirectory.canonicalFile == File(context.filesDir.canonicalFile, "targetlab/" + input.run) &&
                !java.nio.file.Files.isSymbolicLink(uiDirectory.toPath()) &&
                !java.nio.file.Files.exists(uiAck.toPath(), java.nio.file.LinkOption.NOFOLLOW_LINKS))
        }
        check(Shared.fileSHA256(File(context.applicationInfo.sourceDir)) == input.mainAPK)
        check(Shared.fileSHA256(File(instrumentation.context.applicationInfo.sourceDir)) == input.testAPK)
        check(VpnService.prepare(context) == null)
        NetpilotRuntime.setup(context)
        val host = ProductionControlV1ConnectedTestClient(context)
        val core = CoreControlV1ConnectedTestClient(context)
        val runtime = TypedRuntimeTestClient(context)
        val grants = EnhancementGrantLifecycleConnectedTestClient(context)
        val manager = checkNotNull(context.getSystemService(ConnectivityManager::class.java))
        check(manager.boundNetworkForProcess == null)
        val underlay = checkNotNull(manager.activeNetwork)
        val caps = checkNotNull(manager.getNetworkCapabilities(underlay))
        check(caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET) &&
            caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_VALIDATED) && !caps.hasTransport(NetworkCapabilities.TRANSPORT_VPN))
        shared.stopped(host, requireResources = true)
        val originals = shared.catalog(core)
        check(originals.profilesList.sortedWith(compareByDescending<ProfileSummary> { it.updatedUnixSeconds }.thenBy { it.id }).first().id == originals.activeProfileId)
        val preferences = host.uiPreferences()
        val file = Shared.checkpointFile(context, input.run)
        check(!Shared.checkpointExists(file)) { "fresh run only; recover the original exact checkpoint without replay" }
        check(!input.releaseFile(context).exists() && !input.releaseHash(context).exists())
        val labels = if (earlyProgress) listOf("cold", "learning-baseline-1", "learning-baseline-2", "early-trial-held",
            "post-budget-baseline", "other-after-budget", "post-pause-ordinary", "other-after-pause")
        else listOf("held-original", "cold", "other-cold", "learning-baseline-1", "learning-baseline-2",
            "learning-trial-0", "learning-trial-1", "learning-trial-2", "warm", "other-warm")
        val rows = JSONArray(labels.map { JSONObject().put("label", it).put("outcome", "not_started").put("success", false) })
        val report = JSONObject().put("schema_version", 1).put("run_id", input.run)
            .put("android_process_pid", android.os.Process.myPid()).put("android_process_started_elapsed_ms", android.os.Process.getStartElapsedRealtime())
            .put("purpose", if (earlyProgress) "explicit_RULE_default_preset_early_progress_budget_and_UI_pause_slice"
                else "explicit_RULE_default_preset_complete_download_positive_slice")
            .put("fixture_input_sha256", input.sha).put("manifest_sha256", input.peer.manifestSHA256)
            .put("main_apk_sha256", input.mainAPK).put("test_apk_sha256", input.testAPK)
            .put("schema_fingerprint", SchemaMetadata.SCHEMA_FINGERPRINT).put("planned_resource_labels", JSONArray(labels))
            .put("planned_resource_count", labels.size).put("resources", rows).put("exchanges", JSONArray()).put("cache_page_exchanges", JSONArray())
            .put("original_active_profile_id", originals.activeProfileId).put("original_was_running", false)
            .put("original_preferences_sha256", Shared.preferenceHash(preferences))
            .put("original_profiles", shared.protectedProfiles(host, core, runtime, grants, originals))
            .put("original_documents", shared.documents(context)).put("cleanup", "pending").put("experiment_passed", false)
            .put("business_retries", 0).put("active_probes", 0).put("hedges", 0)
            .put("independent_source_proxy_join_pending", true).put("P10_accepted", false).put("formal_proof", false).put("whole_goal", false)
        val resourceSelectionLabels = setOf("cold", "learning-baseline-1", "learning-baseline-2",
            "learning-trial-0", "learning-trial-1", "learning-trial-2", "warm")
        val resourceSelectionDiagnostics = if (resourceSelectionCapture) JSONArray().also {
            report.put("resource_selection_diagnostics", it)
        } else null
        Shared.checkpoint(file, report, if (earlyProgress) "eight_resources_and_original_state_retained_before_mutation"
            else "ten_resources_and_original_state_retained_before_mutation")
        val deadline = if (earlyProgress) entryDeadline - 60_000L else SystemClock.elapsedRealtime() + 180_000L
        if (earlyProgress) report.put("case_mode", input.mode.wireName).put("entry_budget_ms", 240_000L).put("entry_absolute_deadline_elapsed_ms", entryDeadline)
            .put("business_absolute_deadline_elapsed_ms", deadline).put("cleanup_reserved_ms", 60_000L)
            .put("ui_read_maximum_ms", 30_000L).put("held_socket_maximum_ms", 90_000L)
            .put("raw_native_window_sequence_exported", false).put("budget_stop_requires_production_predicate", true)
            .put("independent_ordinary_UI_join_pending", true)
        val custody = ScopedDownloadOwnedFixtureCustody.fresh(context, file, report, originals, host, preferences)
        val wire = AndroidScopedPublicLearningInstrumentedTest.Wire(context, file, report, absoluteDeadline = deadline,
            retainedCoreMutation = custody)
        custody.bind(wire)
        var held: SmallResource? = null
        var failure: Throwable? = null
        fun operationDeadline() = ScopedAuthorityReadFence.operationDeadline(deadline, held?.deadline)
        fun readDeadline(upstream: Long = operationDeadline()) =
            ScopedAuthorityReadFence.readDeadline(SystemClock.elapsedRealtime(), minOf(upstream, operationDeadline()))
        fun isolationWindow(entry: RuntimeEnhancementTargetCacheEntry): ScopedAuthorityReadFence.IsolationWindow {
            val expires = if (entry.transfer.current.hasTrial()) {
                check(entry.transfer.hasTrial() && entry.transfer.current.trial.identitySha256.isNotEmpty() &&
                    entry.transfer.current.trial.identitySha256 == entry.transfer.trial.identitySha256) {
                    "scope_isolation_trial_identity_unknown_or_changed"
                }
                entry.transfer.trial.validUntilUnixMs
            } else null
            return ScopedAuthorityReadFence.isolationWindow(SystemClock.elapsedRealtime(), System.currentTimeMillis(), deadline, expires)
        }
        fun checkIsolation(window: ScopedAuthorityReadFence.IsolationWindow) =
            ScopedAuthorityReadFence.checkIsolationWindow(window, SystemClock.elapsedRealtime(), System.currentTimeMillis())
        try {
            val yaml = input.yaml()
            report.put("fixture_source_name", "scoped-download-" + input.run + ".yaml")
                .put("fixture_content_sha256", "sha256:" + Shared.sha256(yaml.toByteArray()))
            Shared.checkpoint(file, report, "owned_fixture_identity_before_save")
            val profile = wire.saveFixture(report.getString("fixture_source_name"), yaml)
            check(!report.getJSONObject("original_profiles").has(profile))
            report.put("fixture_profile_id", profile)
            Shared.checkpoint(file, report, "owned_fixture_saved")
            custody.acknowledgedFixture(profile, created = true)
            val scope = AppVpnScope.newBuilder().setMode(AppVpnScopeMode.APP_VPN_SCOPE_MODE_INCLUDE).addPackageNames(context.packageName).build()
            wire.mutate("owned_app_scope", ExecuteRequest.newBuilder().setUpdateAppVpnScope(UpdateAppVpnScopeRequest.newBuilder()
                .setProfileId(profile).setScope(scope).setExpectedConfigurationRevision(host.appVpnScope(profile).configurationRevision)).build(),
                Operation.OPERATION_UPDATE_APP_VPN_SCOPE)
            custody.acknowledgedFixture(profile, created = false)
            val config = runtime.runtimeConfig(profile)
            check(config.routingPolicy.mode == RoutingPolicyMode.ROUTING_POLICY_MODE_BUILT_IN &&
                config.routingPolicy.builtIn.id == "smart-balanced-v1" && config.routingPolicy.builtIn.version == 2 &&
                config.adaptiveRoutingPolicy.optimizationEnabled && grants.readGrants(profile).slotsCount == 0)
            report.put("canonical_policy_base64", Shared.encoded(config.routingPolicy.toByteArray()))
            custody.start(profile, preferences.smartRouting)
            val running = shared.running(host, profile, deadline)
            check(running.lifecycle.artifactApply.appliedArtifact.smartRouting)
            val artifact = running.lifecycle.artifactApply.appliedArtifact
            val source = shared.awaitSource(host, profile, artifact.configSha256, deadline)
            val network = checkNotNull(AndroidRoutingNetworkContextAuthority.snapshot())
            val dns = checkNotNull(AndroidDNSCaptureStatus.decode(AndroidNativeDNSCapture.status()).source)
            check(dns.ownerEpoch == source.ownerEpoch && dns.artifactSHA256 == source.artifactSha256)
            val resources = checkNotNull(AndroidVpnProcessController.dataPlaneEvidenceBundle()).resources
            check(resources?.let { it.tunOpen && !it.selfExcludedFromVpn && it.declaredOwner?.artifact?.configSHA256 == artifact.configSha256 } == true)
            val frozenRunning = host.tunnelStatus()
            check(frozenRunning.lifecycle.session == running.lifecycle.session && frozenRunning.lifecycle.artifactApply.appliedArtifact == artifact &&
                frozenRunning.runtime.monitor.routeAuthoritySource == source)
            custody.bindRunning(frozenRunning)
            report.put("actual_source_base64", Shared.encoded(source.toByteArray()))
                .put("actual_network_base64", Shared.encoded(network.toProto().toByteArray()))
                .put("actual_dns_base64", Shared.encoded(dns.toProto().toByteArray()))
                .put("actual_session_base64", Shared.encoded(running.lifecycle.session.session.toByteArray()))
                .put("actual_artifact_base64", Shared.encoded(artifact.toByteArray()))

            fun unchanged() {
                check(SystemClock.elapsedRealtime() < operationDeadline() && !Thread.currentThread().isInterrupted) {
                    "scope_operation_deadline_or_interruption now_elapsed_ms=${SystemClock.elapsedRealtime()} operation_deadline_ms=${operationDeadline()}"
                }
                val current = host.tunnelStatus()
                check(current.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING &&
                    current.lifecycle.profileId == profile && current.lifecycle.session.session == running.lifecycle.session.session &&
                    current.lifecycle.artifactApply.appliedArtifact == artifact && current.runtime.monitor.routeAuthoritySource == source &&
                    AndroidRoutingNetworkContextAuthority.snapshot() == network &&
                    runtime.runtimeConfig(profile).configurationRevision == config.configurationRevision &&
                    Shared.preferenceHash(host.uiPreferences()) == report.getString("original_preferences_sha256"))
                check(SystemClock.elapsedRealtime() < operationDeadline() && !Thread.currentThread().isInterrupted) {
                    "scope_operation_deadline_after_state_read now_elapsed_ms=${SystemClock.elapsedRealtime()} operation_deadline_ms=${operationDeadline()}"
                }
            }
            val repository = checkNotNull(AndroidNetpilotPlatformStateProcessRuntime.acquiredOrNull()).repository
            val ownedSession = checkNotNull(repository.snapshotAuthority().tunnelSession)
            check(ownedSession.profileID == profile && ownedSession.phase == AndroidTunnelSessionPhase.Active &&
                ownedSession.ref.token == running.lifecycle.session.session.ref.opaqueId &&
                ownedSession.ref.generation == running.lifecycle.session.session.ref.generation &&
                ownedSession.revision == running.lifecycle.session.session.revision &&
                Shared.sha256(checkNotNull(ownedSession.config).toByteArray()) == artifact.configSha256)
            val originalGroup = OwnedManualSelectorControl(ownedSession, "Review", {
                unchanged()
                check(repository.snapshotAuthority().tunnelSession == ownedSession)
            }, readOnly = true)
            fun originalChoice() {
                val native = originalGroup.read()
                check(native.getString("now") == input.mode.originalMember)
                val members = native.getJSONArray("all")
                check((0 until members.length()).map(members::getString) == input.mode.members)
            }
            originalChoice() // Real default/native readback; no selector PUT is used.
            fun page(label: String, target: URI, absoluteUntil: Long = deadline): RuntimeEnhancementTargetCacheEntry? {
                val pageUntil = minOf(absoluteUntil, operationDeadline())
                check(SystemClock.elapsedRealtime() < pageUntil && !Thread.currentThread().isInterrupted)
                unchanged()
                check(SystemClock.elapsedRealtime() < pageUntil)
                val identity = identity(target)
                val snapshot = grants.readTargetCache(RuntimeEnhancementTargetCachePageFirst.newBuilder().setProfileId(profile)
                    .setTarget(identity).setPageSize(2).build(), onPage = { exchange ->
                    report.getJSONArray("cache_page_exchanges").put(JSONObject().put("label", label)
                        .put("request_base64", Shared.encoded(exchange.request.toByteArray()))
                        .put("response_base64", Shared.encoded(exchange.response.toByteArray())))
                })
                check(SystemClock.elapsedRealtime() < pageUntil)
                check(snapshot.first.complete && snapshot.first.selectedTarget == identity && snapshot.entries.size <= 1)
                Shared.checkpoint(file, report, label + "_original_OP162_retained")
                check(SystemClock.elapsedRealtime() < pageUntil)
                return snapshot.entries.singleOrNull()
            }
            check(page("before_consent", input.main.target.url) == null)
            lateinit var opened: SmallResource
            if (!earlyProgress) {
                val heldBudget = ScopedAuthorityReadFence.resourceBudget(SystemClock.elapsedRealtime(), deadline, input.heldTimeoutMS, 0)
                opened = SmallResource.open(context, input, input.main.target, "held-original",
                    input.heldBytes, input.heldSHA, input.heldPrefix, heldBudget.timeoutMS, heldBudget.absoluteDeadline, onStart = { row ->
                        rows.put(0, row); report.put("held_request_id", row.getString("request_id"))
                        Shared.checkpoint(file, report, "original_held_request_identity_retained_before_open")
                    }) { row ->
                    row.put("native_flow", flow(row, input.main.target.url, source, "Review", 0, null, heldBudget.absoluteDeadline))
                }
                held = opened
                wire.absoluteDeadline = operationDeadline()
                rows.put(0, opened.row)
                report.put("held_request_id", opened.row.getString("request_id"))
                Shared.checkpoint(file, report, "original_preconsent_TLS_HTTP_stream_first_byte_retained")
                check(grants.readGrants(profile).slotsCount == 0 && page("held_before_consent", input.main.target.url) == null)
            }

            // The last configuration read supplies the exact current state to the
            // one OP157. Neither Preview nor Confirm is retried or regenerated.
            unchanged()
            val fresh = runtime.runtimeConfig(profile)
            check(fresh.configurationRevision == config.configurationRevision && fresh.routingPolicy == config.routingPolicy)
            val choices = wire.read("actual157", ExecuteRequest.newBuilder().setReadEnhancementGrantChoices(ReadEnhancementGrantChoicesRequest.newBuilder()
                .setProfileId(profile).setExpectedStateVersion(fresh.stateVersion).setExpectedConfigurationRevision(config.configurationRevision)
                .setExpectedArtifactSha256(source.artifactSha256).setExpectedOwnerEpoch(source.ownerEpoch)
                .setKind(EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_RULE).setLimit(128)).build()).readEnhancementGrantChoices
            check(choices.rulesCount == 3 && choices.nextOffset == choices.totalChoices && choices.totalChoices == 3)
            val rule = choices.rulesList.single { it.kind.equals("DOMAIN", true) && it.value == input.main.target.url.host }
            check(rule.bindingOrdinal == 0 && rule.originalAdapter == "Review" && rule.adapterIsGroup && rule.descriptorKnown && !rule.disabled)
            if (!earlyProgress) check(opened.row.getJSONObject("native_flow").getJSONObject("connection").getJSONObject("metadata").getString("routeRuleFingerprint") == rule.ruleFingerprint)
            val intent = EnhancementGrantPermissionIntent.newBuilder().setWithinOriginalGroup(true).setProxyToDirect(input.mode.proxyToDirect)
                .setDirectToProxy(input.mode.directToProxy).setActiveProbe(false).setHedge(false)
            val review = wire.read("actual158", ExecuteRequest.newBuilder().setPreviewEnhancementGrant(PreviewEnhancementGrantRequest.newBuilder()
                .setProfileId(profile).setExpectedStateVersion(choices.sourceStateVersion).setExpectedConfigurationRevision(config.configurationRevision)
                .setCatalogIdentitySha256(choices.catalogIdentitySha256).setRule(EnhancementGrantRuleReference.newBuilder().setBindingOrdinal(rule.bindingOrdinal))
                .setPermissions(intent)).build()).previewEnhancementGrant.review
            check(review.scope.hasRule() && review.scope.rule.ruleFingerprint == rule.ruleFingerprint &&
                review.scope.rule.originalAdapter == "Review" && review.scope.rule.originalGroup.name == "Review")
            check(review.originalGroup.kind == "Selector" && review.originalGroup.selectionMode == "selector" &&
                review.originalGroup.effectiveMemberCount == input.mode.members.size &&
                review.originalGroup.rawSelected in setOf("", input.mode.originalMember))
            originalChoice()
            checkPermissions(review.permissions, input.mode)
            val confirmed = wire.mutate("actual159", ExecuteRequest.newBuilder().setConfirmEnhancementGrant(ConfirmEnhancementGrantRequest.newBuilder()
                .setProfileId(profile).setReviewId(review.reviewId).setReviewSha256(review.reviewSha256)
                .setExpectedCollectionRevision(review.collectionRevision).setExpectedSlotRevision(review.slotRevision)).build(),
                Operation.OPERATION_CONFIRM_ENHANCEMENT_GRANT).confirmEnhancementGrant
            val slot = grants.readGrants(profile).slotsList.single()
            check(slot.desiredState == "active" && slot.record.origin == "explicit_review_confirm" &&
                slot.record.recordId == confirmed.result.recordId && slot.record.identitySha256 == confirmed.result.recordSha256 &&
                slot.record.scope == review.scope && slot.record.permissions == review.permissions)
            checkPermissions(slot.record.permissions, input.mode)
            custody.acknowledgedFixture(profile, created = false)
            val installed = shared.awaitGrantInstalled(host, network, source, absoluteDeadline = operationDeadline())
            report.put("choices_base64", Shared.encoded(choices.toByteArray())).put("review_base64", Shared.encoded(review.toByteArray()))
                .put("grant_slot_base64", Shared.encoded(slot.toByteArray())).put("installed_scoped_base64", Shared.encoded(installed.toByteArray()))
            Shared.checkpoint(file, report, "exact_DOMAIN_RULE_confirmed_default_policy_unchanged")
            val seenClosed = mutableSetOf<String>()
            var excludedHeldAttempt = "" // New case: one separately accounted held request is never a later large resource.
            var frozenTrial: RuntimeEnhancementTargetTransferTrialSummary? = null

            fun currentEntry(label: String, absoluteUntil: Long = readDeadline()): RuntimeEnhancementTargetCacheEntry {
                data class ReadFence(val host: TunnelStatusResponse, val records: ReadEnhancementGrantsResponse, val observedUnixMS: Long)
                val expectedIdentity = ScopedAuthorityReadFence.Identity(source.ownerEpoch, source.artifactSha256,
                    installed.networkContextId, network.androidNetworkGeneration, network.revision, network.dnsEpoch, network.routeEpoch,
                    installed.nativeEpoch, installed.ruleRevision, installed.proxyRevision)
                fun fence(): ReadFence {
                    var lastDiagnostic = "no_observation"
                    while (true) {
                        check(SystemClock.elapsedRealtime() < absoluteUntil && !Thread.currentThread().isInterrupted) {
                            "scope_authority_read_phase_expired_or_interrupted label=$label elapsed_ms=${SystemClock.elapsedRealtime()}" +
                                " absolute_until_ms=$absoluteUntil interrupted=${Thread.currentThread().isInterrupted} $lastDiagnostic"
                        }
                        // Recheck lifecycle, Stop, owner and network on every read; never resend business work.
                        unchanged()
                        check(SystemClock.elapsedRealtime() < absoluteUntil) { "scope_authority_read_phase_expired_after_unchanged label=$label" }
                        val status = host.tunnelStatus()
                        val live = status.runtime.monitor.scopedEnhancement
                        val records = grants.readGrants(profile)
                        val observedUnixMS = System.currentTimeMillis()
                        val assessment = ScopedAuthorityReadFence.assess(ScopedAuthorityReadFence.Observation(
                            live.installed, live.current, live.scopeCount.toLong(), ScopedAuthorityReadFence.Identity(
                                live.ownerEpoch, live.loadedArtifactSha256, live.networkContextId, live.androidNetworkGeneration,
                                live.networkGeneration, live.dnsEpoch, live.routeEpoch, live.nativeEpoch, live.ruleRevision, live.proxyRevision),
                            live.validUntilUnixMs), expectedIdentity,
                            records.slotsCount == 1 && records.slotsList.single() == slot, slot.record.expiresAtUnixMs, observedUnixMS)
                        lastDiagnostic = assessment.diagnostic
                        val left = absoluteUntil - SystemClock.elapsedRealtime()
                        check(left > 0 && !Thread.currentThread().isInterrupted) {
                            "scope_authority_read_phase_expired_or_interrupted label=$label elapsed_ms=${SystemClock.elapsedRealtime()}" +
                                " absolute_until_ms=$absoluteUntil interrupted=${Thread.currentThread().isInterrupted} $lastDiagnostic"
                        }
                        if (assessment.readiness == ScopedAuthorityReadFence.Readiness.READY) return ReadFence(status, records, observedUnixMS)
                        SystemClock.sleep(minOf(50L, left))
                    }
                }
                do {
                    val before = fence()
                    val pageIndex = report.getJSONArray("cache_page_exchanges").length()
                    val entry = page(label, input.main.target.url, absoluteUntil)
                    if (entry != null) {
                        check(shared.sourceIdentityMatches(entry, slot, review, choices, rule, source, config, dns, before.host.runtime.monitor.scopedEnhancement,
                            expectedOriginalAdapter = "Review"))
                        check(entry.hasTransfer() && entry.validUntilUnixMs > System.currentTimeMillis())
                        if (entry.hasTransfer()) {
                            check(entry.transfer.validUntilUnixMs > System.currentTimeMillis())
                            if (entry.transfer.hasCurrent()) {
                                val current = entry.transfer.current
                                check(!current.hasSourceCurrent() || current.sourceCurrent) { "actual source_current=false; never replace with pending" }
                                check(!current.hasPermissionCurrent() || current.permissionCurrent) { "actual permission_current=false; never replace with pending" }
                            }
                        }
                    }
                    val after = fence()
                    val originalPages = report.getJSONArray("cache_page_exchanges")
                    check(originalPages.length() == pageIndex + 1)
                    originalPages.getJSONObject(pageIndex)
                        .put("authority_before_host_base64", Shared.encoded(before.host.toByteArray()))
                        .put("authority_before_grants_base64", Shared.encoded(before.records.toByteArray()))
                        .put("authority_before_observed_unix_ms", before.observedUnixMS)
                        .put("authority_after_host_base64", Shared.encoded(after.host.toByteArray()))
                        .put("authority_after_grants_base64", Shared.encoded(after.records.toByteArray()))
                        .put("authority_after_observed_unix_ms", after.observedUnixMS)
                    Shared.checkpoint(file, report, label + "_same_original_page_before_after_authority_retained")
                    check(SystemClock.elapsedRealtime() < absoluteUntil)
                    if (entry != null) {
                        check(shared.sourceIdentityMatches(entry, slot, review, choices, rule, source, config, dns, after.host.runtime.monitor.scopedEnhancement,
                            expectedOriginalAdapter = "Review"))
                        check(entry.validUntilUnixMs > System.currentTimeMillis() &&
                            (!entry.hasTransfer() || entry.transfer.validUntilUnixMs > System.currentTimeMillis()))
                        // Only this intact new Core page may establish both facets.
                        // Missing fields remain pending; no older page fills them in.
                        if (entry.hasTransfer() && entry.transfer.hasCurrent() && entry.transfer.current.hasSourceCurrent() &&
                            entry.transfer.current.sourceCurrent && entry.transfer.current.hasPermissionCurrent() && entry.transfer.current.permissionCurrent) {
                            check(SystemClock.elapsedRealtime() < absoluteUntil)
                            return entry
                        }
                    }
                    val left = absoluteUntil - SystemClock.elapsedRealtime()
                    check(left > 0 && !Thread.currentThread().isInterrupted) { "original source-readiness phase deadline; no business replay" }
                    SystemClock.sleep(minOf(50L, left))
                } while (SystemClock.elapsedRealtime() < absoluteUntil)
                error("source/permission fields remain unknown within original phase; no inferred currentness")
            }
            fun completeMain(label: String, lane: String, expectedMember: String): RuntimeEnhancementTargetCacheEntry {
                unchanged()
                originalChoice()
                val diagnostic = if (resourceSelectionDiagnostics != null) {
                    check(label in resourceSelectionLabels && resourceSelectionDiagnostics.length() < 7 &&
                        (0 until resourceSelectionDiagnostics.length()).none {
                            resourceSelectionDiagnostics.getJSONObject(it).getString("label") == label
                        })
                    Baseline1SelectionCapture(input, source, installed, rule, label, wholeResource = true).also {
                        resourceSelectionDiagnostics.put(it.proof)
                    }
                } else if (label == "learning-baseline-1" && baseline1SelectionCapture) {
                    Baseline1SelectionCapture(input, source, installed, rule).also {
                        report.put("baseline1_selection_diagnostic", it.proof)
                    }
                } else null
                var originalFailure: Throwable? = null
                try {
                    diagnostic?.begin()
                    val budget = ScopedAuthorityReadFence.resourceBudget(SystemClock.elapsedRealtime(), operationDeadline(), 24_000)
                    val row = AndroidTargetLabDownload.request(context, input.main, label, budget.timeoutMS, input.peer.tls.socketFactory,
                        input.trustFacts, onConnected = { value ->
                            if (resourceSelectionCapture) diagnostic?.retainClientPort(value) else diagnostic?.close(value)
                            value.put("native_flow", flow(value, input.main.target.url, source, "Review", 0, rule.ruleFingerprint, budget.absoluteDeadline, installed))
                        }, absoluteDeadline = budget.absoluteDeadline).put("resource_role", input.mode.largeRole).put("business_retries", 0).put("baseline_control", false)
                    rows.put(labels.indexOf(label), row)
                    Shared.checkpoint(file, report, label + "_original_complete_client_result_retained")
                    diagnostic?.retainClientPort(row)
                    check(row.getBoolean("success") && row.getBoolean("response_eof") &&
                        row.getInt("observed_body_bytes") == input.main.bodyBytes &&
                        row.getString("observed_body_sha256") == input.main.bodySHA256 &&
                        row.getBoolean("tls_identity_verified") && row.getString("tls_leaf_sha256") == input.peer.leafSHA256 &&
                        row.getBoolean("dns_network_is_vpn") && !row.getBoolean("process_network_bound") && !row.getBoolean("deadline_exceeded"))
                    val answers = row.getJSONArray("dns_addresses")
                    check(answers.length() == 1 && answers.getString(0) == input.peer.directIPv4)
                    val until = readDeadline()
                    var accepted: RuntimeEnhancementTargetCacheEntry? = null
                    do {
                        val entry = currentEntry(label + "_terminal", until)
                        val terminal = entry.transfer.adoptionsList.filter { it.stage == "transport_closed" && it.attemptId !in seenClosed &&
                            (!earlyProgress || it.attemptId != excludedHeldAttempt) && it.observedAtUnixMs in row.getLong("started_unix_ms") - 250..row.getLong("ended_unix_ms") + 2_000 }
                        check(terminal.size <= 1)
                        if (terminal.size == 1) {
                            val actual = terminal.single()
                            row.put("actual_terminal_adoption_base64", Shared.encoded(actual.toByteArray()))
                                .put("actual_cache_entry_base64", Shared.encoded(entry.toByteArray()))
                                .put("native_application_correlation", "single_serial_resource_window_exact_TUN_socket_and_rule_source_no_invented_attempt_ID_equivalence")
                            Shared.checkpoint(file, report, label + "_original_native_terminal_and_source_retained")
                            val chain = row.getJSONObject("native_flow").getJSONObject("connection").getJSONArray("chains")
                            val pausedOrdinary = earlyProgress && label == "post-pause-ordinary"
                            if (pausedOrdinary) {
                                // Pause removes transfer preference/credit, not authorized ordinary dial routing.
                                val members = (0 until chain.length()).map(chain::getString).filter { it in input.mode.members }
                                check(members.size == 1 && actual.adapterChainList.contains(members.single()) &&
                                    actual.selection.comparisonIdentitySha256.isEmpty() && actual.selection.rankBasis !in setOf(
                                        "transfer_baseline_collecting", "transfer_trial_collecting", "transfer_trial_ended",
                                        "target_transfer_preferred", "transfer_baseline_retained"))
                            } else check((0 until chain.length()).any { chain.getString(it) == expectedMember })
                            check(actual.selection.actualAttemptLane == lane && (pausedOrdinary || actual.adapterChainList.contains(expectedMember)) &&
                                actual.uploadBytes > 0 && actual.downloadBytes >= input.main.bodyBytes.toLong() &&
                                actual.selection.selectedCandidateIdentity.isNotEmpty())
                            if (lane == "trial_candidate") {
                                val original = checkNotNull(frozenTrial)
                                check(actual.selection.trialIdentitySha256 == original.identitySha256 && actual.candidateIdentity == original.candidateIdentity)
                            } else check(actual.selection.trialIdentitySha256.isEmpty())
                            if (label == "warm" && input.mode.hasTrial) {
                                val original = checkNotNull(frozenTrial)
                                check(entry.transfer.state == "comparison_ready" &&
                                    actual.selection.comparisonIdentitySha256 == entry.transfer.comparisonIdentitySha256 &&
                                    actual.selection.rankBasis != "original_rule_preferred" && actual.selection.selectedCandidateIdentity == actual.candidateIdentity &&
                                    actual.candidateIdentity == (if (input.mode == CaseMode.ORIGIN_LIMITED) original.baselineIdentity else original.candidateIdentity))
                                if (input.mode == CaseMode.ORIGIN_LIMITED) check(actual.selection.rankBasis == "transfer_baseline_retained")
                            }
                            if (!input.mode.hasTrial) {
                                check(!entry.transfer.hasTrial() && !entry.transfer.current.hasTrial() && entry.transfer.comparisonIdentitySha256.isEmpty() &&
                                    actual.selection.comparisonIdentitySha256.isEmpty() &&
                                    entry.pathsList.map { it.candidateIdentity }.toSet() == setOf(actual.candidateIdentity) &&
                                    entry.pathsList.map { it.path }.distinct().size == 1 &&
                                    entry.pathsList.all { it.identityKind == "scoped_branch" && it.path.type in setOf("node", "proxy_group") &&
                                        it.level in setOf("dns", "dial", "bidirectional", "tls", "http", "application") } &&
                                    entry.pathsList.map { it.candidateIdentity to it.level }.distinct().size == entry.pathsCount &&
                                    entry.transfer.pathsCount == 1 && entry.transfer.pathsList.single().direction == "proxy" &&
                                    entry.transfer.pathsList.single().candidateIdentity == actual.candidateIdentity)
                            }
                            seenClosed.add(actual.attemptId)
                            accepted = entry
                            break
                        }
                        check(SystemClock.elapsedRealtime() < until) { "complete body lacks original terminal adoption; never replay resource" }
                        SystemClock.sleep(50)
                    } while (true)
                    return checkNotNull(accepted)
                } catch (error: Throwable) {
                    originalFailure = error
                    throw error
                } finally {
                    if (diagnostic != null) {
                        var diagnosticFailure: Throwable? = null
                        try { diagnostic.close(null) } catch (_: Throwable) {
                            diagnosticFailure = IllegalStateException("bounded P10 selection diagnostic unavailable")
                        }
                        try { Shared.checkpoint(file, report, if (resourceSelectionCapture) label + "_selection_diagnostic_retained"
                            else "baseline1_selection_diagnostic_retained") } catch (_: Throwable) {
                            val checkpointFailure = IllegalStateException("bounded P10 selection diagnostic checkpoint failed")
                            diagnosticFailure?.addSuppressed(checkpointFailure) ?: run { diagnosticFailure = checkpointFailure }
                        }
                        diagnosticFailure?.let { secondary ->
                            originalFailure?.addSuppressed(secondary) ?: throw secondary
                        }
                    }
                }
            }
            fun protectedControl(label: String) {
                val before = currentEntry(label + "_main_before")
                val window = isolationWindow(before)
                checkIsolation(window)
                val budget = ScopedAuthorityReadFence.resourceBudget(SystemClock.elapsedRealtime(),
                    minOf(operationDeadline(), window.absoluteDeadline), if (earlyProgress) 8_000 else 24_000)
                SmallResource.open(context, input, input.other, label, input.otherBytes, input.otherSHA, "/v1/download/",
                    budget.timeoutMS, budget.absoluteDeadline, onStart = { row ->
                    rows.put(labels.indexOf(label), row)
                    Shared.checkpoint(file, report, label + "_original_request_identity_retained_before_open")
                }) { row ->
                    checkIsolation(window)
                    row.put("native_flow", flow(row, input.other.url, source, "controlled-proxy", 1, null, budget.absoluteDeadline, installed))
                }.use { client ->
                    val row = client.finish(budget.absoluteDeadline).put("resource_role", "ungranted_proxy_only")
                    rows.put(labels.indexOf(label), row)
                    checkIsolation(window)
                    check(row.getJSONObject("native_flow").getJSONObject("connection").getJSONArray("chains").getString(0) == "controlled-proxy")
                    val afterDeadline = readDeadline(window.absoluteDeadline)
                    check(page(label + "_other_no_scoped_cache", input.other.url, afterDeadline) == null)
                    val after = currentEntry(label + "_main_after", afterDeadline)
                    checkIsolation(window)
                    check(facts(before) == facts(after)) { "ungranted target changed main transfer samples, identities, quotas or deadlines" }
                }
                Shared.checkpoint(file, report, label + "_ungranted_original_proxy_body_and_main_isolation_retained")
            }

            val first = completeMain("cold", "rank_selected", input.mode.originalMember)
            check(!first.transfer.hasTrial())
            if (!earlyProgress) protectedControl("other-cold")
            val second = completeMain("learning-baseline-1", "rank_selected", input.mode.originalMember)
            check(!second.transfer.hasTrial())
            val third = completeMain("learning-baseline-2", "rank_selected", input.mode.originalMember)
            if (input.mode.hasTrial) {
                check(third.transfer.hasTrial() && third.transfer.pathsList.single { it.direction == input.mode.originalDirection }.sampleCount == 3)
                frozenTrial = third.transfer.trial
                val originalTrial = checkNotNull(frozenTrial)
                check(originalTrial.identitySha256.isNotEmpty() && originalTrial.decisionTrialIdentitySha256.isNotEmpty() &&
                    originalTrial.baselineIdentity != originalTrial.candidateIdentity && originalTrial.maxNewConnections == 3 &&
                    originalTrial.maxConcurrentConnections == 1 && originalTrial.dialTimeoutMs == 1000 &&
                    originalTrial.issuedAtUnixMs > 0 && originalTrial.validUntilUnixMs > System.currentTimeMillis())
                report.put("original_trial_base64", Shared.encoded(originalTrial.toByteArray()))
                if (earlyProgress) {
                    fun control(label: String, target: URI): ReadRuntimeTargetEvidenceResponse {
                        unchanged()
                        val selected = identity(target)
                        val response = wire.read(label, ExecuteRequest.newBuilder().setReadRuntimeTargetEvidence(
                            ReadRuntimeTargetEvidenceRequest.newBuilder().setFirstPage(RuntimeTargetEvidenceFirstPage.newBuilder()
                                .setProfileId(profile).setTarget(selected).setNetworkContext(network.toProto()).setPageSize(1))).build()).readRuntimeTargetEvidence
                        check(response.profileId == profile && response.selectedTarget == selected &&
                            response.configurationRevision == config.configurationRevision && response.hasTransferControl() &&
                            response.transferControl.hasPaused())
                        unchanged()
                        return response
                    }
                    val beforeControl = control("early_control_main_before", input.main.target.url)
                    val otherControl = control("early_control_other_before", input.other.url)
                    check(!beforeControl.transferControl.paused && !otherControl.transferControl.paused)
                    // Freeze90s before this sole held socket is opened; never extend it for UI or release.
                    val heldBudget = ScopedAuthorityReadFence.resourceBudget(SystemClock.elapsedRealtime(), deadline, 90_000, 0)
                    check(heldBudget.timeoutMS == 90_000) { "new case requires its full predeclared held budget before opening" }
                    val drip = SmallResource.open(context, input, input.main.target, "early-trial-held", input.heldBytes,
                        input.heldSHA, input.heldPrefix, heldBudget.timeoutMS, heldBudget.absoluteDeadline, onStart = { row ->
                            rows.put(labels.indexOf("early-trial-held"), row)
                            report.put("held_request_id", row.getString("request_id"))
                            Shared.checkpoint(file, report, "early_trial_held_original_request_retained_before_open")
                        }) { row -> row.put("native_flow", flow(row, input.main.target.url, source, "Review", 0,
                            rule.ruleFingerprint, heldBudget.absoluteDeadline, installed)) }
                    held = drip
                    wire.absoluteDeadline = operationDeadline()
                    val originalFlow = drip.row.getJSONObject("native_flow").getJSONObject("connection")
                    check(originalFlow.getJSONArray("chains").let { chain ->
                        (0 until chain.length()).any { chain.getString(it) == input.mode.candidateMember }
                    })
                    fun sameHeld(label: String) {
                        val actual = flow(drip.row, input.main.target.url, source, "Review", 0, rule.ruleFingerprint,
                            operationDeadline(), installed).getJSONObject("connection")
                        check(actual.getString("id") == originalFlow.getString("id") &&
                            actual.getJSONArray("chains").toString() == originalFlow.getJSONArray("chains").toString() &&
                            actual.getJSONObject("metadata").toString() == originalFlow.getJSONObject("metadata").toString())
                        report.put(label, actual)
                    }
                    // Reading Core cannot create a window: only real Native I/O calls its original callback.
                    val stopUntil = minOf(operationDeadline(), SystemClock.elapsedRealtime() + 20_000L,
                        SystemClock.elapsedRealtime() + originalTrial.validUntilUnixMs - System.currentTimeMillis())
                    var stopped: RuntimeEnhancementTargetCacheEntry? = null
                    var trialAttempt = ""
                    while (stopped == null) {
                        check(SystemClock.elapsedRealtime() < stopUntil && !Thread.currentThread().isInterrupted)
                        val entry = currentEntry("early_original_trial_progress", stopUntil)
                        check(entry.transfer.trial == originalTrial && entry.transfer.comparisonIdentitySha256.isEmpty())
                        val candidates = entry.transfer.adoptionsList.filter { it.selection.actualAttemptLane == "trial_candidate" &&
                            it.selection.trialIdentitySha256 == originalTrial.identitySha256 && it.candidateIdentity == originalTrial.candidateIdentity &&
                            it.observedAtUnixMs >= drip.row.getLong("started_unix_ms") - 250 }
                        check(candidates.map { it.attemptId }.toSet().size <= 1)
                        candidates.firstOrNull()?.let { trialAttempt = it.attemptId }
                        if (entry.transfer.state == "trial_stopped" && entry.transfer.hasWithdrawal() &&
                            entry.transfer.withdrawal.reasonCode == "early_progress_budget") {
                            check(System.currentTimeMillis() < originalTrial.validUntilUnixMs && trialAttempt.isNotEmpty())
                            val progress = candidates.filter { it.stage == "transport_progress" && it.uploadBytes > 0 && it.downloadBytes in 1L..65_535L }
                            check(progress.isNotEmpty() && progress.all { it.attemptId == trialAttempt })
                            val latest = progress.maxByOrNull { it.observedAtUnixMs }!!
                            check(latest.observedAtUnixMs - drip.row.getLong("started_unix_ms") >= 10_000L &&
                                latest.observedAtUnixMs < originalTrial.validUntilUnixMs &&
                                entry.transfer.withdrawal.observedAtUnixMs in originalTrial.issuedAtUnixMs until originalTrial.validUntilUnixMs)
                            report.put("early_progress_stopped_entry_base64", Shared.encoded(entry.toByteArray()))
                                .put("early_progress_actual_adoption_base64", Shared.encoded(latest.toByteArray()))
                                .put("early_progress_trial_attempt_id", trialAttempt)
                                .put("early_progress_window_proof", "original_production_stop_predicate_requires_three_contiguous_windows_ten_seconds_up_positive_down_under_64KiB_not_poll_count")
                            excludedHeldAttempt = trialAttempt
                            stopped = entry
                        } else {
                            check(entry.transfer.state != "trial_expired")
                            SystemClock.sleep(minOf(100L, maxOf(1L, stopUntil - SystemClock.elapsedRealtime())))
                        }
                    }
                    sameHeld("held_after_early_budget_stop")
                    val afterBudget = completeMain("post-budget-baseline", "rank_selected", input.mode.originalMember)
                    check(afterBudget.transfer.state == "trial_stopped" && afterBudget.transfer.trial == originalTrial &&
                        afterBudget.transfer.withdrawal.reasonCode == "early_progress_budget")
                    protectedControl("other-after-budget")
                    sameHeld("held_before_original_release")
                    val heldCompletionDeadline = minOf(deadline, drip.deadline)
                    report.put("held_absolute_deadline_elapsed_ms", drip.deadline)
                        .put("held_release_absolute_deadline_elapsed_ms", operationDeadline())
                        .put("held_completion_absolute_deadline_elapsed_ms", heldCompletionDeadline)
                    Shared.checkpoint(file, report, "awaiting_owned_held_release")
                    val release = input.awaitRelease(context, drip.row.getString("request_id"), operationDeadline())
                    report.put("original_held_release_ack_base64", Shared.encoded(release))
                    // operationDeadline reserves the final five seconds for this
                    // completion; do not discard that reserve or renew the socket.
                    val completed = drip.finish(heldCompletionDeadline).put("resource_role", "same_candidate_socket_after_budget_stop")
                    rows.put(labels.indexOf("early-trial-held"), completed); held = null; wire.absoluteDeadline = deadline
                    check(completed.getBoolean("success") && completed.getInt("observed_body_bytes") == input.heldBytes &&
                        completed.getString("observed_body_sha256") == input.heldSHA && completed.getBoolean("response_eof"))
                    report.put("held_released_before_UI", true)
                    check(currentEntry("early_after_held_complete").transfer.withdrawal.reasonCode == "early_progress_budget")
                    check(!control("early_control_before_UI", input.main.target.url).transferControl.paused)
                    check(!java.nio.file.Files.exists(uiAck.toPath(), java.nio.file.LinkOption.NOFOLLOW_LINKS))
                    val uiDeadline = minOf(deadline, SystemClock.elapsedRealtime() + 30_000L)
                    check(uiDeadline - SystemClock.elapsedRealtime() >= 25_000L) { "original business budget cannot contain ordinary UI; do not extend" }
                    wire.absoluteDeadline = uiDeadline
                    report.put("ui_ack_relative_path", "targetlab/" + input.run + "/finish-ui").put("ui_ack_exact_utf8", input.run)
                        .put("ui_absolute_deadline_elapsed_ms", uiDeadline).put("ui_ack_received", false)
                        .put("ui_expected_profile_id", profile).put("ui_expected_target_base64", Shared.encoded(identity(input.main.target.url).toByteArray()))
                        .put("ui_expected_target_endpoint", input.main.target.url.rawAuthority)
                        .put("ui_expected_host", input.main.target.url.host).put("ui_expected_port", input.main.target.url.port)
                        .put("ui_expected_source_name", report.getString("fixture_source_name")).put("ui_expected_UID", context.applicationInfo.uid)
                        .put("ui_expected_record_id", slot.record.recordId).put("ui_expected_entry_id", checkNotNull(stopped).id)
                        .put("UI_must_view_correct_target_then_explicitly_pause", true).put("Test_issues_pause_mutation", false)
                    custody.beginOrdinaryPause(identity(input.main.target.url), beforeControl.configurationRevision, beforeControl.transferControl.revision)
                    Shared.checkpoint(file, report, "awaiting_P10_ordinary_UI_pause")
                    while (!java.nio.file.Files.exists(uiAck.toPath(), java.nio.file.LinkOption.NOFOLLOW_LINKS)) {
                        check(SystemClock.elapsedRealtime() < uiDeadline && !Thread.currentThread().isInterrupted) { "P10 ordinary UI window expired" }
                        unchanged(); custody.observeOrdinaryPause(); SystemClock.sleep(250)
                    }
                    check(SystemClock.elapsedRealtime() < uiDeadline && !Thread.currentThread().isInterrupted &&
                        java.nio.file.Files.isRegularFile(uiAck.toPath(), java.nio.file.LinkOption.NOFOLLOW_LINKS) &&
                        uiAck.canonicalFile.parentFile == uiDirectory.canonicalFile && uiAck.length() == input.run.length.toLong())
                    val ack = ByteArray(input.run.length + 1); var count = 0
                    java.nio.file.Files.newInputStream(uiAck.toPath(), java.nio.file.StandardOpenOption.READ,
                        java.nio.file.LinkOption.NOFOLLOW_LINKS).use { stream ->
                        while (count < ack.size) { val n = stream.read(ack, count, ack.size-count); if (n < 0) break; count += n }
                    }
                    check(count == input.run.length && ack.copyOf(count).contentEquals(input.run.toByteArray(Charsets.UTF_8)))
                    custody.finishOrdinaryPause() // Ordinary UI Done must have deleted its exact captured intent; no test writes it.
                    val paused = control("early_independent_OP142_paused", input.main.target.url)
                    val otherPaused = control("early_independent_OP142_other_not_paused", input.other.url)
                    check(paused.transferControl.paused && paused.transferControl.revision > beforeControl.transferControl.revision &&
                        !otherPaused.transferControl.paused && otherPaused.transferControl.revision == paused.transferControl.revision)
                    check(SystemClock.elapsedRealtime() < uiDeadline && !Thread.currentThread().isInterrupted)
                    check(uiAck.delete())
                    check(SystemClock.elapsedRealtime() < uiDeadline && !Thread.currentThread().isInterrupted)
                    report.put("ui_ack_received", true).put("independent_OP142_paused_true", true)
                        .put("independent_OP142_other_paused_false", true)
                    wire.absoluteDeadline = operationDeadline()
                    completeMain("post-pause-ordinary", "rank_selected", input.mode.originalMember)
                    protectedControl("other-after-pause")
                    check(control("early_final_OP142_paused", input.main.target.url).transferControl.paused)
                    check((0 until rows.length()).all { rows.getJSONObject(it).getBoolean("success") } && rows.length() == 8 &&
                        (0 until rows.length()).map { rows.getJSONObject(it).getString("request_id") }.toSet().size == 8 && seenClosed.size == 5)
                    check(grants.readGrants(profile).slotsList.single() == slot && runtime.runtimeConfig(profile).routingPolicy == config.routingPolicy)
                    report.put("completed_resource_count", 8).put("accepted_terminal_resources", 5)
                        .put("held_original_connection_preserved", true).put("early_progress_budget_causal_slice_passed", true)
                        .put("ordinary_UI_pause_slice_passed", true).put("experiment_passed", true).put("source_state_machine_slice_passed", true)
                    Shared.checkpoint(file, report, "eight_original_resources_complete_source_proxy_UI_join_still_required")
                    return
                }
                for (i in 0..2) {
                    val entry = completeMain("learning-trial-" + i, "trial_candidate", checkNotNull(input.mode.candidateMember))
                    check(entry.transfer.trial == originalTrial && (i == 2 || entry.transfer.comparisonIdentitySha256.isEmpty()))
                    check(entry.transfer.current.hasTrial())
                    val budget = entry.transfer.current.trial
                    check(budget.identitySha256 == originalTrial.identitySha256 && budget.hasUsedConnections() && budget.usedConnections == i + 1 &&
                        budget.hasActiveConnections() && budget.activeConnections == 0 && budget.hasRemainingConnections() && budget.remainingConnections == 2 - i)
                }
                val comparison = currentEntry("comparison_ready")
                check(comparison.transfer.state == "comparison_ready" && comparison.transfer.pathsCount == 2 &&
                    comparison.transfer.comparisonIdentitySha256.isNotEmpty() && comparison.transfer.trial == originalTrial &&
                    comparison.transfer.pathsList.all { it.sampleCount == 3 } &&
                    comparison.transfer.pathsList.single { it.direction == input.mode.candidateDirection }.trialSampleCount == 3)
                report.put("original_comparison_identity", comparison.transfer.comparisonIdentitySha256)
                    .put("comparison_ready_entry_base64", Shared.encoded(comparison.toByteArray()))
            } else {
                check(!third.transfer.hasTrial() && third.transfer.comparisonIdentitySha256.isEmpty())
                for (i in 0..2) completeMain("learning-trial-" + i, "rank_selected", input.mode.originalMember)
            }
            completeMain("warm", "rank_selected", input.mode.warmMember)
            protectedControl("other-warm")

            unchanged()
            originalChoice()
            val beforeHeld = currentEntry("before_original_held_completion")
            val heldWindow = isolationWindow(beforeHeld)
            checkIsolation(heldWindow)
            val heldBefore = opened.row.getJSONObject("native_flow").getJSONObject("connection")
            val heldStill = flow(opened.row, input.main.target.url, source, "Review", 0, rule.ruleFingerprint,
                minOf(operationDeadline(), heldWindow.absoluteDeadline), installed)
            check(heldStill.getJSONObject("connection").getString("id") == heldBefore.getString("id") &&
                heldStill.getJSONObject("connection").getJSONArray("chains").toString() == heldBefore.getJSONArray("chains").toString() &&
                heldStill.getJSONObject("connection").getJSONObject("metadata").toString() == heldBefore.getJSONObject("metadata").toString())
            report.put("held_before_release_native_flow", heldStill)
            Shared.checkpoint(file, report, "awaiting_owned_held_release")
            checkIsolation(heldWindow)
            val ack = input.awaitRelease(context, opened.row.getString("request_id"), minOf(deadline, opened.deadline, heldWindow.absoluteDeadline))
            report.put("original_held_release_ack_base64", Shared.encoded(ack))
            checkIsolation(heldWindow)
            val completedHeld = opened.finish(heldWindow.absoluteDeadline).put("resource_role", "same_original_preconsent_connection")
            rows.put(0, completedHeld)
            held = null
            wire.absoluteDeadline = deadline
            check(completedHeld.getInt("observed_body_bytes") == input.heldBytes &&
                completedHeld.getString("observed_body_sha256") == input.heldSHA)
            val afterHeld = currentEntry("after_original_held_completion", readDeadline(heldWindow.absoluteDeadline))
            checkIsolation(heldWindow)
            originalChoice()
            checkIsolation(heldWindow)
            check(facts(beforeHeld) == facts(afterHeld)) { "preconsent existing flow acquired new scoped learning/trial/comparison credit" }
            check(grants.readGrants(profile).slotsList.single() == slot &&
                runtime.runtimeConfig(profile).routingPolicy == config.routingPolicy &&
                (0 until rows.length()).all { rows.getJSONObject(it).getBoolean("success") } && rows.length() == 10 &&
                (0 until rows.length()).map { rows.getJSONObject(it).getString("request_id") }.toSet().size == 10 &&
                seenClosed.size == 7)
            report.put("completed_resource_count", 10).put("accepted_terminal_resources", 7).put("held_original_connection_preserved", true)
                .put("experiment_passed", true).put("source_state_machine_slice_passed", true)
            Shared.checkpoint(file, report, "ten_original_resources_complete_source_proxy_independent_join_still_required")
        } catch (error: Throwable) {
            failure = error
            report.put("failure_class", error.javaClass.simpleName).put("experiment_passed", false)
            Shared.checkpoint(file, report, "original_failure_retained_no_resource_retry")
            throw error
        } finally {
            val priorInterrupt = earlyProgress && Thread.interrupted()
            try {
                // No producer may remain live before the exact-owned Stop/revoke/delete.
                var closeFailure: Throwable? = null
                try { held?.close() } catch (error: Throwable) { closeFailure = error }
                val smallClosed = (0 until rows.length()).map(rows::getJSONObject).filter { it.optString("control_reader") == "small_control" }.all {
                    it.optBoolean("plain_socket_closed") && (!it.optBoolean("dns_worker_started") || it.optBoolean("dns_worker_terminated")) &&
                        (!it.optBoolean("deadline_worker_started") || it.optBoolean("deadline_worker_terminated"))
                }
                if (!smallClosed && closeFailure == null) closeFailure = AssertionError("owned small resource producer cleanup unknown")
                if (closeFailure != null) {
                    failure?.addSuppressed(closeFailure)
                    report.put("owned_held_cleanup_unknown", true)
                    Shared.checkpoint(file, report, "held_transport_cleanup_unknown_no_Stop_or_delete")
                    if (failure != null) throw checkNotNull(failure)
                    throw AssertionError("owned original held transport not proven closed; preserve state for exact recovery", closeFailure)
                }
                report.put("owned_small_transports_closed", true)
                wire.absoluteDeadline = if (earlyProgress) entryDeadline else SystemClock.elapsedRealtime() + 5_000
                try { custody.cleanup() }
                catch (cleanup: Throwable) {
                    runCatching { ScopedDownloadOwnedFixtureCustody.queryOriginalOnly(core, wire, report) }
                        .exceptionOrNull()?.let(cleanup::addSuppressed)
                    failure?.addSuppressed(cleanup)
                    report.put("cleanup", "failed").put("cleanup_failure_class", cleanup.javaClass.simpleName)
                    Shared.checkpoint(file, report, "owned_cleanup_failure_original_failure_retained")
                    if (failure == null) throw cleanup
                }
            } finally { if (priorInterrupt) Thread.currentThread().interrupt() }
        }
    }

    @Test fun recoverExactInterruptedDownloadRunWithoutReplay() {
        val args = InstrumentationRegistry.getArguments()
        assumeTrue("exact interrupted scoped download recovery only", args.getString("netpilotScopedDownloadRecovery") == "true")
        val run = checkNotNull(args.getString("netpilotScopedDownloadRun")); check(Regex("[0-9a-f]{16}").matches(run))
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val file = Shared.checkpointFile(context, run); check(Shared.checkpointExists(file))
        val raw = AtomicFile(file).readFully(); check(raw.size in 1..Shared.MAX_REPORT)
        val report = JSONObject(raw.toString(Charsets.UTF_8))
        check(report.getString("run_id") == run && report.getString("purpose") in setOf("explicit_RULE_default_preset_complete_download_positive_slice",
            "explicit_RULE_default_preset_early_progress_budget_and_UI_pause_slice") &&
            report.getString("cleanup") != "passed")
        val sameProcess = report.getInt("android_process_pid") == android.os.Process.myPid() &&
            report.getLong("android_process_started_elapsed_ms") == android.os.Process.getStartElapsedRealtime()
        check(!sameProcess || report.optBoolean("owned_small_transports_closed")) {
            "same-process original held socket/timer custody unknown; do not Stop/delete under an unowned producer"
        }
        val earlyRecovery = report.getString("purpose") == "explicit_RULE_default_preset_early_progress_budget_and_UI_pause_slice"
        check(earlyRecovery == (report.optString("case_mode") == "early_progress"))
        val recoveryDeadline = if (earlyRecovery) {
            val original = report.getLong("entry_absolute_deadline_elapsed_ms")
            val supplied = checkNotNull(args.getString("netpilotP10OriginalCleanupDeadlineElapsedMS")?.toLongOrNull())
            check(report.getLong("entry_budget_ms") == 240_000L && supplied == original &&
                SystemClock.elapsedRealtime() >= original - 240_000L && SystemClock.elapsedRealtime() < original) {
                "P10 new-case recovery cannot renew its original monotonic cleanup deadline"
            }
            original
        } else Long.MAX_VALUE
        NetpilotRuntime.setup(context)
        val host = ProductionControlV1ConnectedTestClient(context)
        val core = CoreControlV1ConnectedTestClient(context)
        val runtime = TypedRuntimeTestClient(context)
        val grants = EnhancementGrantLifecycleConnectedTestClient(context)
        val custody = runCatching { ScopedDownloadOwnedFixtureCustody.recover(context, file, report) }.getOrElse { unknown ->
            val queryOnly = AndroidScopedPublicLearningInstrumentedTest.Wire(context, file, report, absoluteDeadline = recoveryDeadline)
            runCatching { ScopedDownloadOwnedFixtureCustody.queryOriginalOnly(core, queryOnly, report) }.exceptionOrNull()?.let(unknown::addSuppressed)
            Shared.checkpoint(file, report, "unknown_original_custody_query_only_no_Stop_Delete_or_replay")
            throw unknown
        }
        val wire = AndroidScopedPublicLearningInstrumentedTest.Wire(context, file, report, absoluteDeadline = recoveryDeadline,
            retainedCoreMutation = custody)
        custody.bind(wire)
        try { custody.cleanup() } catch (unknown: Throwable) {
            runCatching { ScopedDownloadOwnedFixtureCustody.queryOriginalOnly(core, wire, report) }.exceptionOrNull()?.let(unknown::addSuppressed)
            Shared.checkpoint(file, report, "original_cleanup_unknown_query_only_no_adoption")
            throw unknown
        }
        report.put("recovery_only", true).put("remote_fixture_cleanup_proven_by_this_entry", false)
        Shared.checkpoint(file, report, "exact_owned_data_restored_original_experiment_verdict_retained_remote_cleanup_separate")
    }

    /** Test-only bounded observation; no token/raw capture/owner metadata leaves this holder. */
    private class Baseline1SelectionCapture(private val input: Input, private val source: RouteAuthoritySource,
        private val installed: ScopedEnhancementExecutionStatus, private val rule: EnhancementGrantRuleChoice,
        label: String = "learning-baseline-1", wholeResource: Boolean = false) {
        val proof = JSONObject().put("schema_version", 1).put("label", label)
            .put("coverage", if (wholeResource) "original_request_and_terminal_wait_observation"
                else "selection_and_early_admission_only").put("missing_events_unknown", true)
            .put("main_apk_sha256", input.mainAPK).put("test_apk_sha256", input.testAPK)
            .put("schema_fingerprint", SchemaMetadata.SCHEMA_FINGERPRINT)
            .put("runtime_artifact_sha256", source.artifactSha256)
            .put("owner_epoch_sha256", "sha256:" + Shared.sha256(source.ownerEpoch.toByteArray(Charsets.UTF_8)))
            .put("rule_fingerprint", rule.ruleFingerprint).put("rule_index", 0).put("destination_port", input.main.target.url.port)
            .put("begin_succeeded", false).put("read_succeeded", false).put("end_succeeded", false)
            .put("cleanup_unknown", false).put("state", "not_begun")
        private var token: String? = null
        private var issued = 0L
        private var expires = 0L
        private var closed = false
        private var port: Int? = null
        init {
            check(if (wholeResource) label in setOf("cold", "learning-baseline-1", "learning-baseline-2",
                "learning-trial-0", "learning-trial-1", "learning-trial-2", "warm") else label == "learning-baseline-1")
            check(listOf(input.mainAPK, input.testAPK).all { it.matches(Regex("[0-9a-f]{64}")) })
            check(listOf(source.artifactSha256, rule.ruleFingerprint, installed.ruleRevision, installed.proxyRevision)
                .all { it.matches(Regex("sha256:[0-9a-f]{64}")) })
            check(source.ownerEpoch.matches(Regex("rm1:[0-9a-f]{32}:[1-9][0-9]{0,18}")) && installed.nativeEpoch > 0 &&
                installed.ownerEpoch == source.ownerEpoch && installed.loadedArtifactSha256 == source.artifactSha256 &&
                rule.bindingOrdinal == 0 && input.main.target.url.port in 1..65535)
        }

        private fun number(value: JSONObject, key: String): Long {
            val scalar = value.get(key)
            check(scalar is Int || scalar is Long)
            return (scalar as Number).toLong().also { check(it >= 0) }
        }
        private fun flag(value: JSONObject, key: String): Boolean {
            check(value.get(key) is Boolean)
            return value.getBoolean(key)
        }
        private fun text(value: JSONObject, key: String): String {
            check(value.get(key) is String)
            return value.getString(key)
        }
        private fun decode(raw: String): JSONObject {
            check(raw.toByteArray(Charsets.UTF_8).size in 1..65536)
            return JSONObject(raw)
        }
        private fun bind(value: JSONObject, ownToken: String) {
            check(number(value, "schema_version") == 1L && text(value, "capture_token") == ownToken &&
                text(value, "owner_epoch") == source.ownerEpoch && text(value, "artifact_sha256") == source.artifactSha256 &&
                number(value, "max_rows") == 128L && number(value, "max_json_bytes") == 65536L)
            val native = value.getJSONObject("begin_source")
            check(number(native, "native_epoch") == installed.nativeEpoch &&
                text(native, "rule_revision") == installed.ruleRevision && text(native, "proxy_revision") == installed.proxyRevision)
        }
        fun begin() {
            try {
                val value = decode(Mihomo.beginRouteSelectionDiagnosticCaptureJSON(source.ownerEpoch, source.artifactSha256))
                val ownToken = text(value, "capture_token")
                check(Regex("rsdc1:[0-9a-f]{32}").matches(ownToken))
                token = ownToken // Retain custody before subsequent validation can fail.
                bind(value, ownToken)
                issued = number(value, "issued_unix_ns"); expires = number(value, "expires_unix_ns")
                check(issued > 0 && expires > issued && expires - issued == 60_000_000_000L)
                proof.put("begin_succeeded", true).put("state", "observing_setup")
                    .put("native_epoch", installed.nativeEpoch).put("rule_revision", installed.ruleRevision).put("proxy_revision", installed.proxyRevision)
                    .put("issued_unix_ns", issued).put("expires_unix_ns", expires).put("max_rows", 128).put("max_json_bytes", 65536)
            } catch (_: Throwable) {
                proof.put("state", "begin_failed").put("cleanup_unknown", true)
                throw IllegalStateException("bounded P10 selection diagnostic begin failed")
            }
        }
        fun retainClientPort(client: JSONObject) {
            if (closed) return
            val actual = runCatching { number(client, "application_local_port") }.getOrNull()
            if (actual != null && actual in 1L..65535L) {
                port = actual.toInt(); proof.put("application_local_port", actual)
            }
        }
        /** Legacy setup mode ends at TLS; whole-resource mode ends only in the original completeMain finally. */
        fun close(client: JSONObject?) {
            if (closed) return
            client?.let(::retainClientPort)
            closed = true // A missing port stays unknown but cannot skip exact-token End.
            val ownToken = token ?: return
            var readOK = false
            var endOK = false
            try {
                try {
                    val read = decode(Mihomo.readRouteSelectionDiagnosticCaptureJSON(ownToken))
                    bind(read, ownToken); readOK = true; proof.put("read_succeeded", true)
                } catch (_: Throwable) { /* End still owns the one cleanup attempt. */ }
                try {
                    val end = decode(Mihomo.endRouteSelectionDiagnosticCaptureJSON(ownToken))
                    bind(end, ownToken)
                    check(number(end, "issued_unix_ns") == issued && number(end, "expires_unix_ns") == expires)
                    proof.put("capture", project(end))
                    endOK = flag(end, "closed") && flag(end, "observer_released") && flag(end, "timer_released")
                    proof.put("end_succeeded", endOK).put("cleanup_unknown", !endOK)
                } catch (_: Throwable) { proof.put("cleanup_unknown", true) }
            } finally { token = null }
            if (!readOK || !endOK) {
                proof.put("state", if (!endOK) "cleanup_unknown" else "read_failed")
                throw IllegalStateException("bounded P10 selection diagnostic read or cleanup failed")
            }
        }
        private fun project(value: JSONObject): JSONObject {
            val result = JSONObject(); val retained = JSONArray(); val rows = value.getJSONArray("rows")
            check(rows.length() <= 128 && number(value, "retained_count") == rows.length().toLong())
            val numbers = "received_count completed_callback_count retained_count dropped_count filtered_count callbacks_in_flight".split(' ')
            numbers.forEach { result.put(it, number(value, it)) }
            "closed observer_released timer_released snapshot_quiescent callbacks_joined complete".split(' ').forEach { result.put(it, flag(value, it)) }
            val reason = text(value, "close_reason"); check(reason in setOf("", "ended", "expired", "superseded")); result.put("close_reason", reason)
            var filtered = 0; var uncertain = port == null || number(value, "dropped_count") > 0 || reason != "ended"
            for (index in 0 until rows.length()) {
                val row = rows.getJSONObject(index)
                try {
                    if (number(row, "source_port") != port?.toLong()) { filtered++; continue }
                    val native = row.getJSONObject("source")
                    check(number(row, "destination_port") == input.main.target.url.port.toLong() && number(row, "rule_index") == 0L &&
                        text(row, "rule_fingerprint") == rule.ruleFingerprint && flag(row, "source_matches_begin") && flag(row, "owner_same_at_observation") &&
                        number(native, "native_epoch") == installed.nativeEpoch && text(native, "rule_revision") == installed.ruleRevision &&
                        text(native, "proxy_revision") == installed.proxyRevision && text(row, "network") == "tcp")
                    val selected = JSONObject()
                    captureStrings.forEach { (key, allowed) ->
                        val scalar = text(row, key)
                        check(if (key.endsWith("_sha256")) scalar.isEmpty() || scalar.matches(Regex("sha256:[0-9a-f]{64}")) else scalar in allowed)
                        selected.put(key, scalar)
                    }
                    val started = number(row, "started_unix_ns"); val finished = number(row, "finished_unix_ns")
                    val clockKnown = started >= issued && finished >= started && finished <= expires
                    check(clockKnown || started == 0L && finished == 0L && text(row, "event_kind") != "selection_return")
                    check(number(row, "elapsed_ns") == finished - started)
                    "sequence attempt_count source_port destination_port rule_index started_unix_ns finished_unix_ns elapsed_ns".split(' ')
                        .forEach { selected.put(it, number(row, it)) }
                    captureFlags.forEach { selected.put(it, flag(row, it)) }
                    selected.put("rule_fingerprint", rule.ruleFingerprint).put("clock_known", clockKnown)
                    uncertain = uncertain || flag(row, "fields_omitted") || !clockKnown
                    retained.put(selected)
                } catch (_: Throwable) { filtered++; uncertain = true }
            }
            uncertain = uncertain || retained.length() == 0
            result.put("rows", retained).put("projected_row_count", retained.length()).put("projected_filtered_count", filtered)
                .put("correlation_unknown", uncertain)
            proof.put("state", if (uncertain) "unknown" else "positive_rows_only")
            return result
        }
        private companion object {
            // Exact literals from the existing Native closed diagnostic mapper.
            // Unknown future strings are filtered, never copied or prefix-approved.
            private val codes by lazy { setOf(
                "", "cold_fallback", "confirmed_scoped_native_rank",
                "confirmed_scoped_native_udp_rank", "no_authorized_entry", "observe_only",
                "original_adapter_mismatch", "original_adapter_missing", "primary_adapter_missing",
                "primary_and_secondary_selected", "primary_selected", "primary_udp_unsupported",
                "recommended_adapter_empty", "rule_entry", "scoped_budget_exhausted",
                "scoped_candidate_check_declined", "scoped_candidate_set_declined", "scoped_check_cancelled",
                "scoped_cohort_current_after_binding_deadline", "scoped_cohort_current_after_clock_rollback", "scoped_cohort_current_after_deadline",
                "scoped_cohort_current_after_runtime_clock_rollback", "scoped_cohort_current_authority_unavailable", "scoped_cohort_current_before_issued",
                "scoped_cohort_current_binding_deadline", "scoped_cohort_current_catalog_capture", "scoped_cohort_current_catalog_identity",
                "scoped_cohort_current_catalog_nil", "scoped_cohort_current_catalog_pointer", "scoped_cohort_current_clock_nil",
                "scoped_cohort_current_collection_epoch", "scoped_cohort_current_collection_nil", "scoped_cohort_current_committed_capacity",
                "scoped_cohort_current_current", "scoped_cohort_current_deadline", "scoped_cohort_current_durability",
                "scoped_cohort_current_final_context", "scoped_cohort_current_final_retired", "scoped_cohort_current_generation",
                "scoped_cohort_current_grant_clock_rollback", "scoped_cohort_current_lease_capacity", "scoped_cohort_current_lease_context",
                "scoped_cohort_current_lease_core_current", "scoped_cohort_current_lease_nil", "scoped_cohort_current_lease_private_nil",
                "scoped_cohort_current_lease_retired", "scoped_cohort_current_lifecycle", "scoped_cohort_current_lineage",
                "scoped_cohort_current_nil", "scoped_cohort_current_profile_hash", "scoped_cohort_current_profile_missing",
                "scoped_cohort_current_profile_nil", "scoped_cohort_current_profile_ref_hash", "scoped_cohort_current_publication",
                "scoped_cohort_current_retired", "scoped_cohort_current_runtime_clock_rollback", "scoped_cohort_current_slot_capacity",
                "scoped_cohort_current_store_busy", "scoped_cohort_current_store_nil", "scoped_cohort_current_validator_context",
                "scoped_cohort_current_validator_nil", "scoped_cohort_current_validator_source", "scoped_cohort_current_validator_busy", "scoped_cohort_current_validator_transient",
                "scoped_current_artifact", "scoped_current_capture_id", "scoped_current_catalog_capture_id",
                "scoped_current_catalog_identity", "scoped_current_clock_invalid", "scoped_current_cohort_declined",
                "scoped_current_dns_artifact", "scoped_current_dns_identity", "scoped_current_dns_missing",
                "scoped_current_dns_revoked", "scoped_current_dns_revoked_locked", "scoped_current_dns_token",
                "scoped_current_final_dns_revoked", "scoped_current_final_installation_inactive", "scoped_current_final_retired",
                "scoped_current_header_source", "scoped_current_installation_inactive", "scoped_current_issued_at",
                "scoped_current_lease_declined", "scoped_current_lease_missing", "scoped_current_native_deadline",
                "scoped_current_native_identity", "scoped_current_native_inspection", "scoped_current_native_missing",
                "scoped_current_native_owner_identity", "scoped_current_native_revoked", "scoped_current_native_token",
                "scoped_current_nil", "scoped_current_operations_busy", "scoped_current_owner_epoch",
                "scoped_current_owner_identity", "scoped_current_retired", "scoped_current_state_busy",
                "scoped_current_state_config_unloaded", "scoped_current_state_uninitialized", "scoped_current_tun_identity",
                "scoped_declaration_check_declined", "scoped_declaration_conflict", "scoped_input_declined",
                "scoped_learning_read_accepted", "scoped_learning_read_candidates_changed", "scoped_learning_read_entry_missing",
                "scoped_learning_read_evidence_declined", "scoped_learning_read_final_current", "scoped_learning_read_health_chain_not_current",
                "scoped_learning_read_health_chain_withdrawn", "scoped_learning_read_health_empty", "scoped_learning_read_health_expired",
                "scoped_learning_read_key_invalid", "scoped_learning_read_learner_current", "scoped_learning_read_native_time",
                "scoped_learning_read_native_unauthenticated", "scoped_learning_read_native_unauthenticated_postpersist_flow_withdraw", "scoped_learning_read_native_unauthenticated_raw_load",
                "scoped_learning_read_native_unauthenticated_uncertain_persist", "scoped_learning_read_view_missing", "scoped_learning_read_view_time",
                "scoped_network_lane_declined", "scoped_owner_check_declined", "scoped_owner_return_declined",
                "scoped_rank_prepare_declined", "scoped_rank_result_declined", "scoped_selection_declined",
                "scoped_selection_facts_declined", "scoped_selection_mixed_lane", "scoped_selector_panic",
                "scoped_sequence_declined", "scoped_single_primary_selected", "scoped_source_check_declined",
                "scoped_target_prepare_admission_current", "scoped_target_prepare_candidate_chain_count", "scoped_target_prepare_chain_candidate_duplicate",
                "scoped_target_prepare_chain_candidate_missing", "scoped_target_prepare_chain_capture", "scoped_target_prepare_comparison_changed",
                "scoped_target_prepare_comparison_fence_missing", "scoped_target_prepare_comparison_transfer_missing", "scoped_target_prepare_comparison_view_missing",
                "scoped_target_prepare_comparison_write_current", "scoped_target_prepare_context_done", "scoped_target_prepare_context_missing",
                "scoped_target_prepare_declined", "scoped_target_prepare_key_invalid", "scoped_target_prepare_learner_current",
                "scoped_target_prepare_lease_current", "scoped_target_prepare_original_candidate_missing", "scoped_target_prepare_post_rank_admission_current",
                "scoped_target_prepare_post_rank_context_done", "scoped_target_prepare_post_rank_lease_current", "scoped_target_prepare_publish_store_busy",
                "scoped_target_prepare_publish_store_capacity", "scoped_target_prepare_publish_store_prune", "scoped_target_prepare_rank",
                "scoped_target_prepare_rank_expired", "scoped_target_prepare_rank_prepare", "scoped_target_prepare_store_busy",
                "scoped_target_prepare_store_capacity", "scoped_target_prepare_store_prune", "scoped_target_prepare_target_match_key",
                "scoped_target_prepare_ticket_current", "scoped_target_query_declined", "scoped_ticket_bind_declined",
                "scoped_udp_lane_unavailable", "secondary_adapter_missing", "selection_identity_invalid",
                "selection_scope_invalid", "selection_unavailable", "selector_missing",
                "selector_panic", "snapshot_expired", "snapshot_missing",
                "target_entry", "unspecified",
            ) }
            private val events by lazy { setOf(
                "", "enhancement_review_validation", "scoped_attempt_return",
                "scoped_observation_return", "scoped_select_return", "scoped_whole_dial_return",
                "selection_return",
                "scoped_trial_prepare_return", "scoped_trial_dial_gate_return", "scoped_pre_relay_guard_return",
            ) }
            private val outcomes by lazy { setOf(
                "", "actor_adapter_error", "actor_adapter_no_connection",
                "actor_adapter_return_error", "actor_attempt_replay_declined", "actor_initial_guard_declined",
                "actor_internal_attempt_budget", "actor_post_adapter_guard_declined", "actor_returned_connection",
                "actor_touch_guard_declined", "mobile_core_flow_admitted", "mobile_flow_capacity_full",
                "mobile_flow_core_declined", "mobile_flow_health_missing", "mobile_flow_lane_missing",
                "mobile_flow_lock_busy", "mobile_flow_native_declined", "mobile_flow_permit_declined",
                "mobile_flow_query_declined", "mobile_flow_session_declined", "mobile_flow_slot_full",
                "mobile_outcome_enqueued", "mobile_outcome_guard_declined", "mobile_outcome_queue_busy",
                "mobile_outcome_queue_full", "mobile_terminal_claim_declined", "mobile_terminal_claimed",
                "mobile_terminal_expired", "mobile_terminal_ingest_first_return", "mobile_terminal_settled",
                "native_close_admission_declined", "native_close_no_flow", "native_close_return",
                "native_close_window_busy", "native_flow_actor_declined", "native_flow_admission_busy",
                "native_flow_admission_expired", "native_flow_admitted", "native_flow_initial_guard_declined",
                "native_flow_native_declined", "native_flow_observer_declined", "native_flow_observer_missing",
                "native_flow_retry_declined", "native_flow_retry_retained", "native_terminal_already_captured",
                "native_terminal_cas_declined", "native_terminal_clock_declined", "native_terminal_counters_declined",
                "native_terminal_dispatched", "native_terminal_observer_missing", "select_active",
                "select_actor", "select_context", "select_local",
                "select_metadata", "select_network", "select_occurrence",
                "select_panic", "select_prepare", "select_qualified",
                "select_resolution", "select_resolve", "select_root",
                "select_rule", "select_source", "select_target",
                "unspecified", "whole_attempt_admission_declined", "whole_attempt_terminal",
                "whole_attempts_exhausted", "whole_final_admission_declined", "whole_fixed_metadata_declined",
                "whole_initial_admission_declined", "whole_returned_connection", "whole_returned_connection_error",
                "whole_sequence_capacity_declined", "whole_trial_wrapper_declined",
                "pre_relay_before_handshake", "pre_relay_after_handshake", "trial_prepare_context_missing",
                "trial_prepare_context_done", "trial_prepare_baseline_missing", "trial_prepare_candidate_missing",
                "trial_prepare_same_selection", "trial_prepare_permit_missing", "trial_prepare_permit_not_current",
                "trial_prepare_baseline_actor_missing", "trial_prepare_candidate_actor_missing", "trial_prepare_occurrence_missing",
                "trial_prepare_occurrence_mismatch", "trial_prepare_occurrence_inactive", "trial_prepare_baseline_consumed",
                "trial_prepare_candidate_consumed", "trial_prepare_candidate_has_trial", "trial_prepare_baseline_identity_mismatch",
                "trial_prepare_candidate_identity_mismatch", "trial_prepare_permit_mismatch", "trial_prepare_resolution_mismatch",
                "trial_prepare_candidate_not_current", "trial_prepare_timeout_below_min", "trial_prepare_timeout_above_max",
                "trial_prepare_accepted", "trial_gate_candidate_absent", "trial_gate_permit_absent",
                "trial_gate_permit_not_current", "trial_gate_candidate_not_current", "trial_gate_reserve_declined",
                "trial_gate_post_reserve_permit_not_current", "trial_gate_post_reserve_candidate_not_current", "trial_gate_candidate_activated",
            ) }
            private val applyStages by lazy { setOf(
                "", "scoped_apply_applied", "scoped_apply_primary_consume",
                "scoped_apply_primary_context_metadata", "scoped_apply_primary_execution", "scoped_apply_primary_identity",
                "scoped_apply_primary_target", "scoped_apply_primary_ticket", "scoped_apply_sequence_consume",
                "scoped_apply_sequence_context_metadata", "scoped_apply_sequence_execution", "scoped_apply_sequence_identity",
                "scoped_apply_sequence_target", "scoped_apply_sequence_ticket", "scoped_apply_trial_consume",
                "scoped_apply_trial_context_metadata", "scoped_apply_trial_execution", "scoped_apply_trial_identity",
                "scoped_apply_trial_permit", "scoped_apply_trial_target", "scoped_apply_trial_ticket",
            ) }
            private val ranks by lazy { setOf(
                "", "fixed_path", "highest_weighted_score",
                "only_eligible_path", "original_rule_preferred", "preference_tie_break",
                "previous_plan_hysteresis", "target_transfer_preferred", "transfer_baseline_collecting",
                "transfer_baseline_retained", "transfer_trial_collecting", "transfer_trial_ended",
                "unspecified",
            ) }
            private val errors by lazy { setOf(
                "", "attempt_budget", "cancelled",
                "connection_refused", "connection_reset", "context_cancelled",
                "context_deadline", "core_learning_unavailable", "deadline",
                "dns_failure", "dns_timeout", "end_of_stream",
                "native_authority_capacity", "native_authority_changed", "native_authority_unknown",
                "native_branch_unsupported", "network_unreachable", "other",
                "permission_denied", "proxy_connect_rejected", "returned_connection",
                "scoped_execution_revoked", "timeout", "transfer_path_changed",
                "unspecified", "unsupported",
            ) }
            private val guards by lazy { setOf(
                "", "accepted", "actor_identity",
                "execution_baseline_chain", "execution_baseline_resolve", "execution_candidate_chain",
                "execution_candidate_resolve", "execution_final_context", "execution_final_source",
                "execution_input", "execution_panic", "execution_permit_final",
                "execution_permit_initial", "execution_root", "execution_small_binding",
                "execution_source", "prepare_baseline_chain", "prepare_baseline_resolve",
                "prepare_candidate_chain", "prepare_candidate_index", "prepare_candidate_member",
                "prepare_candidate_override", "prepare_candidate_resolve", "prepare_candidate_root",
                "prepare_capture", "prepare_direct_tfo", "prepare_direction",
                "prepare_member_index", "prepare_network", "prepare_panic",
                "prepare_permit", "prepare_root_identity", "prepare_root_index",
                "prepare_root_scope", "prepare_udp_observer", "proxy_context_metadata",
                "proxy_target", "proxy_ticket", "unspecified",
            ) }
            private val captureStrings by lazy { mapOf(
                "event_kind" to events, "outcome_stage" to outcomes,
                "reason" to codes, "plan_reason" to codes, "plan_stage" to codes,
                "apply_stage" to applyStages, "rank_basis" to ranks,
                "error_code" to errors, "adapter_error_code" to errors,
                "guard_stage" to guards,
                "guard_permit_stage" to (codes.filter { it.startsWith("scoped_current_") || it.startsWith("scoped_cohort_current_") }.toSet() +
                    setOf("", "unspecified", "permit_missing", "permit_facts_mismatch", "permit_panic")),
                "rank_candidate_sha256" to emptySet(), "candidate_sha256" to emptySet()
            ) }
            private val captureFlags = ("selector_scoped metadata_scoped original_retained candidate_direct candidate_direction_known " +
                "adapter_invoked adapter_invoked_known returned_connection adapter_error_known guard_current_known guard_current " +
                "observation_admitted_known observation_admitted connection_closed_known connection_closed " +
                "terminal_captured_known terminal_captured terminal_pending_known terminal_pending terminal_claimed_known terminal_claimed " +
                "stage_accepted_known stage_accepted source_matches_begin owner_same_at_observation fields_omitted").split(' ')
        }
    }

    private fun checkPermissions(p: EnhancementGrantPermissions, mode: CaseMode) {
        check(p.hasWithinOriginalGroup() && p.hasProxyToDirect() && p.hasDirectToProxy() && p.hasActiveProbe() && p.hasHedge() &&
            p.withinOriginalGroup && p.proxyToDirect == mode.proxyToDirect && p.directToProxy == mode.directToProxy &&
            !p.activeProbe && !p.hedge && p.otherGroupsCount == 0)
    }

    private fun facts(entry: RuntimeEnhancementTargetCacheEntry): RuntimeEnhancementTargetCacheEntry {
        val current = entry.transfer.current.toBuilder().clearObservedAtUnixMs()
        if (entry.transfer.current.hasTrial()) current.setTrial(entry.transfer.current.trial.toBuilder().clearObservedAtUnixMs())
        return entry.toBuilder().setTransfer(entry.transfer.toBuilder().setCurrent(current)).build()
    }

    private fun identity(uri: URI) = RuntimeTargetIdentity.newBuilder().setKind("domain").setValue(uri.host)
        .setPort(uri.port).setProtocol("tcp").setFamily("any").build()

    private fun flow(row: JSONObject, uri: URI, source: RouteAuthoritySource, original: String, index: Int,
        fingerprint: String?, deadline: Long, publication: ScopedEnhancementExecutionStatus? = null): JSONObject {
        val until = minOf(deadline, SystemClock.elapsedRealtime() + 2_000)
        do {
            check(SystemClock.elapsedRealtime() < until && !Thread.currentThread().isInterrupted) { "original_flow_read_deadline" }
            val raw = Mihomo.connectionsJSON(); check(raw.toByteArray().size <= 2 * 1024 * 1024)
            val all = JSONObject(raw).optJSONArray("connections") ?: JSONArray()
            val matches = (0 until all.length()).map(all::getJSONObject).filter { value ->
                val m = value.getJSONObject("metadata")
                m.optInt("sourcePort") == row.getInt("application_local_port") && m.optInt("destinationPort") == uri.port &&
                    fair20NativeObservedHost(m) == uri.host && m.optString("network") == "tcp" && m.optString("type").equals("Tun", true)
            }
            check(matches.size <= 1)
            if (matches.size == 1) {
                val value = matches.single(); val m = value.getJSONObject("metadata")
                check(m.getString("routeOriginalAdapter") == original && m.getString("routeResolutionMode") == "rule" &&
                    m.getString("routeResolutionKind") == "concrete_rule" && m.getBoolean("routeRuleIndexKnown") &&
                    m.getString("routeRuleSpace") == "main" && m.optInt("routeRuleIndex") == index)
                fingerprint?.let { check(m.getString("routeRuleFingerprint") == it) }
                publication?.let { check(m.getLong("routeAuthorityEpoch") == it.nativeEpoch &&
                    m.getString("routeAuthorityRuleRevision") == it.ruleRevision && m.getString("routeAuthorityProxyRevision") == it.proxyRevision) }
                check(m.getString("routeTargetOriginalIP") == row.getString("resolved_address") && !m.optBoolean("routeTargetDestinationIsFakeIP") &&
                    java.time.Instant.parse(value.getString("start")).toEpochMilli() in row.getLong("started_unix_ms") - 250..System.currentTimeMillis())
                val ownerRaw = Mihomo.routeAuthorityOwnerJSON(); check(ownerRaw.toByteArray().size <= 65536)
                val owner = JSONObject(ownerRaw)
                check(owner.getString("owner_epoch") == source.ownerEpoch && owner.getString("artifact_sha256") == source.artifactSha256)
                check(SystemClock.elapsedRealtime() < until && !Thread.currentThread().isInterrupted) { "original_flow_read_deadline_after_owner" }
                return JSONObject().put("connection", value).put("actual_native_owner", owner)
                    .put("owner_source_base64", Shared.encoded(source.toByteArray()))
                    .put("correlation", "actual_application_source_port_target_and_same_live_TUN_window_not_attempt_ID_equivalence")
            }
            val left = until - SystemClock.elapsedRealtime()
            check(left > 0 && !Thread.currentThread().isInterrupted) { "original_flow_read_deadline" }
            SystemClock.sleep(minOf(10L, left))
        } while (true)
    }

    private enum class CaseMode(val wireName: String, val scene: String, val condition: String,
        val members: List<String>, val originalMember: String, val candidateMember: String?, val warmMember: String,
        val directToProxy: Boolean, val proxyToDirect: Boolean, val directDelayUS: Int, val proxyDelayUS: Int) {
        EARLY_PROGRESS("early_progress", "early_progress_budget_v1", "early_progress_budget",
            listOf("controlled-proxy", "DIRECT"), "controlled-proxy", "DIRECT", "controlled-proxy", false, true, 62500, 125000),
        POSITIVE("positive", "proxy_slow_direct_fast_v1", "proxy_slow_direct_fast",
            listOf("controlled-proxy", "DIRECT"), "controlled-proxy", "DIRECT", "DIRECT", false, true, 62500, 125000),
        REVERSE("reverse", "direct_slow_proxy_fast_v1", "direct_slow_proxy_fast",
            listOf("DIRECT", "controlled-proxy"), "DIRECT", "controlled-proxy", "controlled-proxy", true, false, 125000, 62500),
        ORIGIN_LIMITED("origin_limited", "origin_limited_v1", "origin_limited",
            listOf("controlled-proxy", "DIRECT"), "controlled-proxy", "DIRECT", "controlled-proxy", false, true, 125000, 125000),
        GROUP_NO_DIRECT("group_no_direct", "proxy_slow_direct_fast_v1", "proxy_slow_direct_fast",
            listOf("controlled-proxy"), "controlled-proxy", null, "controlled-proxy", false, false, 62500, 125000),
        UNGRANTED_DIRECT("ungranted_direct", "proxy_slow_direct_fast_v1", "proxy_slow_direct_fast",
            listOf("controlled-proxy", "DIRECT"), "controlled-proxy", null, "controlled-proxy", false, false, 62500, 125000);

        val hasTrial get() = candidateMember != null
        val originalDirection get() = if (originalMember == "DIRECT") "direct" else "proxy"
        val candidateDirection get() = if (candidateMember == "DIRECT") "direct" else "proxy"
        val largeRole get() = when (this) {
            GROUP_NO_DIRECT -> "no_direct_candidate_control"
            UNGRANTED_DIRECT -> "ungranted_direction_control"
            else -> "authorized_complete_download"
        }
        companion object {
            fun load(value: JSONObject): CaseMode {
                if (!value.has("case_mode")) return POSITIVE // Preserve historical hash-bound fixtures.
                check(value.get("case_mode") is String)
                return checkNotNull(values().singleOrNull { it.wireName == value.getString("case_mode") })
            }
        }
    }

    private data class Input(val run: String, val sha: String, val mainAPK: String, val testAPK: String, val mode: CaseMode,
        val peer: AndroidScopedAuthorityFair20Fixture.Peer, val main: AndroidTargetLabDownloadTarget,
        val other: AndroidTargetLabTarget, val otherBytes: Int, val otherSHA: String,
        val heldBytes: Int, val heldSHA: String, val heldPrefix: String, val heldTimeoutMS: Int) {
        val trustFacts get() = JSONObject().put("ca_sha256", peer.caSHA256).put("tls_leaf_sha256", peer.leafSHA256)
            .put("scope", "owned_exact_run_CA_only_platform_hostname_and_SNI")
        fun releaseFile(context: Context) = File(context.filesDir, "p10/" + run + "/release-held.json")
        fun releaseHash(context: Context) = File(context.filesDir, "p10/" + run + "/release-held.sha256")
        fun awaitRelease(context: Context, requestID: String, deadline: Long): ByteArray {
            val file = releaseFile(context); val hash = releaseHash(context)
            while (!file.isFile || !hash.isFile) {
                val left = deadline - SystemClock.elapsedRealtime()
                check(left > 0 && !Thread.currentThread().isInterrupted) { "original_held_release_deadline" }
                SystemClock.sleep(minOf(50L, left))
            }
            check(SystemClock.elapsedRealtime() < deadline && !Thread.currentThread().isInterrupted &&
                file.isFile && file.length() in 1..4096 && hash.isFile && hash.length() in 64..66) { "original_held_release_deadline_or_invalid_ACK" }
            for (path in listOf(file, hash)) check(path.canonicalFile.toPath().startsWith(context.filesDir.canonicalFile.toPath()) &&
                !java.nio.file.Files.isSymbolicLink(path.toPath()))
            val raw = file.readBytes(); check(Shared.sha256(raw) == hash.readText().trim())
            val ack = JSONObject(raw.toString(Charsets.UTF_8))
            check(ack.getInt("schema_version") == 1 && ack.getString("event") == "held-released" && ack.getString("run_id") == run &&
                ack.getString("request_id") == requestID && ack.getLong("request_sequence") > 0)
            check(SystemClock.elapsedRealtime() < deadline && !Thread.currentThread().isInterrupted) { "original_held_release_deadline_after_ACK" }
            return raw
        }
        fun yaml(): String {
            val prefix = peer.yaml(false, tlsIdentityEvidence = true, additionalTlsTargets = listOf(main.target.url, other.url), tlsOverrideDestination = true)
                .substringBefore("rules:\n")
            val original = "    proxies: [controlled-proxy, DIRECT]\n"
            check(prefix.indexOf(original) >= 0 && prefix.indexOf(original) == prefix.lastIndexOf(original))
            return prefix.replace(original, "    proxies: [" + mode.members.joinToString(", ") + "]\n") +
                "rules:\n  - DOMAIN," + main.target.url.host + ",Review\n  - DOMAIN," + other.url.host + ",controlled-proxy\n  - MATCH,REJECT\n"
        }
        companion object {
            fun load(context: Context, args: Bundle): Input {
                check(android.os.Build.VERSION.SDK_INT >= 29) { "bounded platform VPN DNS requires API29" }
                val run = checkNotNull(args.getString("netpilotScopedDownloadRun")); check(Regex("[0-9a-f]{16}").matches(run))
                val path = checkNotNull(args.getString("netpilotScopedDownloadFixture")); check(path == "p10/" + run + "/fixture.json")
                val file = File(context.filesDir, path)
                check(file.canonicalFile.toPath().startsWith(context.filesDir.canonicalFile.toPath()) && !java.nio.file.Files.isSymbolicLink(file.toPath()) &&
                    file.isFile && file.length() in 1..512 * 1024)
                val raw = file.readBytes(); val sha = Shared.sha256(raw); check(sha == args.getString("netpilotScopedDownloadFixtureSha256"))
                val value = JSONObject(raw.toString(Charsets.UTF_8)); check(value.getInt("schema_version") == 1 && value.getString("run_id") == run)
                val mode = CaseMode.load(value)
                val entry = value.getJSONObject("peer")
                val manifestRaw = android.util.Base64.decode(entry.getString("manifest_base64"), android.util.Base64.NO_WRAP)
                check(manifestRaw.size in 1..256 * 1024 && Shared.sha256(manifestRaw) == entry.getString("manifest_sha256"))
                val peer = AndroidScopedAuthorityFair20Fixture.Peer(run, JSONObject(manifestRaw.toString(Charsets.UTF_8)),
                    Shared.sha256(manifestRaw), entry.getString("direct_ipv4"), entry.getString("tls_leaf_sha256"),
                    entry.getString("ca_sha256"), entry.getString("origin_ipv4"))
                check(peer.manifest.getString("download_scenario") == mode.scene)
                val all = peer.manifest.getJSONArray("download_targets")
                val business = (0 until all.length()).map(all::getJSONObject).filter { it.getString("scope") == "business" }
                check(business.size == 2 && business.map { it.getString("name") }.toSet() == setOf("download", "download-proxy-only"))
                fun target(item: JSONObject): AndroidTargetLabTarget {
                    val name = item.getString("name"); val uri = URI(item.getString("url"))
                    check(uri.scheme == "https" && uri.host == name + ".business." + run + ".targetlab.test" &&
                        uri.port in 1..65535 && uri.rawUserInfo == null && uri.rawQuery == null && uri.rawFragment == null && uri.path.isNullOrEmpty())
                    check(item.getString("scenario") == mode.scene && item.getInt("stall_after_bytes") == 0 &&
                        item.getInt("max_stall_ms") == 0 && item.getInt("chunk_bytes") == 16384 &&
                        item.getInt("direct_chunk_delay_us") == mode.directDelayUS && item.getInt("proxy_chunk_delay_us") == mode.proxyDelayUS)
                    return AndroidTargetLabTarget(name, uri, if (name == "download" && mode.originalMember == "DIRECT") "DIRECT" else "CONTROLLED_PROXY", false)
                }
                val main = business.single { it.getString("name") == "download" }
                val other = business.single { it.getString("name") == "download-proxy-only" }
                check(main.getString("condition") == mode.condition && other.getString("condition") == "proxy_only")
                check(main.getInt("body_bytes") == 1081344 && main.getString("body_sha256") == "a6e806e7b04f7d732128fb6ada106a98e149f92fada3c89c089b36942bc6c962")
                check(other.getInt("body_bytes") == 25 && other.getString("body_sha256") == "394d641c3757a831e8836a2c77df4639e5d0bedad67cf1bff4ed5cbc4795999d")
                check(main.getInt("held_body_bytes") == 32 && main.getString("held_body_sha256") == "769fd15537f11bab308580b082d760babaef2a61ad19984e5f55f2847de71461" &&
                    main.getString("held_path_prefix") == "/v1/download-held/" && main.getInt("held_max_wait_ms") == 90000)
                val mainTarget = target(main); val otherTarget = target(other)
                val mainAPK = value.getString("main_apk_sha256"); val testAPK = value.getString("test_apk_sha256")
                check(Regex("[0-9a-f]{64}").matches(mainAPK) && Regex("[0-9a-f]{64}").matches(testAPK))
                return Input(run, sha, mainAPK, testAPK, mode, peer, AndroidTargetLabDownloadTarget(mainTarget, main.getInt("body_bytes"),
                    main.getString("body_sha256"), 0), otherTarget, other.getInt("body_bytes"), other.getString("body_sha256"),
                    main.getInt("held_body_bytes"), main.getString("held_body_sha256"), main.getString("held_path_prefix"), main.getInt("held_max_wait_ms"))
            }
        }
    }

    /** Only the 25B ungranted control and 32B held control use this private reader.
     * The seven large downloads retain the existing >=1MiB CompleteDownloadClient.
     */
    private class SmallResource private constructor(val row: JSONObject, val deadline: Long,
        private val plain: Socket, private val tls: SSLSocket, private val input: InputStream, private val first: Int,
        private val expectedBytes: Int, private val expectedSHA: String, private val started: Long,
        private val timer: java.util.concurrent.ScheduledExecutorService) : java.io.Closeable {
        private var closed = false
        fun finish(absoluteDeadline: Long = deadline): JSONObject {
            val until = minOf(deadline, absoluteDeadline)
            val body = ByteArray(expectedBytes); body[0] = first.toByte()
            var received = 1
            try {
                fun remaining(): Int {
                    val left = until - SystemClock.elapsedRealtime()
                    check(!closed && left > 0 && !Thread.currentThread().isInterrupted) {
                        "small_control_completion_deadline now_elapsed_ms=${SystemClock.elapsedRealtime()} absolute_deadline_ms=$until"
                    }
                    return left.coerceAtMost(Int.MAX_VALUE.toLong()).toInt()
                }
                if (until < deadline) timer.schedule({ runCatching { plain.close() } }, remaining().toLong(), TimeUnit.MILLISECONDS)
                while (received < body.size) {
                    tls.soTimeout = remaining()
                    val n = input.read(body, received, body.size - received); check(n > 0); received += n
                }
                tls.soTimeout = remaining()
                check(input.read() == -1 && Shared.sha256(body) == expectedSHA)
                remaining()
                row.put("success", true).put("outcome", "complete").put("observed_body_bytes", body.size)
                    .put("observed_body_sha256", Shared.sha256(body)).put("response_eof", true).put("http_status", 200)
                    .put("ended_unix_ms", System.currentTimeMillis()).put("elapsed_ms", SystemClock.elapsedRealtime() - started)
                return row
            } catch (error: Throwable) {
                row.put("success", false).put("outcome", "request_failed").put("failure_type", error.javaClass.simpleName)
                    .put("failure_phase", "complete_small_control_body").put("observed_body_bytes", received)
                    .put("observed_body_sha256", Shared.sha256(body.copyOf(received)))
                    .put("ended_unix_ms", System.currentTimeMillis()).put("elapsed_ms", SystemClock.elapsedRealtime() - started)
                throw error
            } finally { close() }
        }
        override fun close() {
            if (closed) return
            val failure = runCatching { plain.close() }.exceptionOrNull()
            runCatching { tls.close() }
            timer.shutdownNow()
            check(timer.awaitTermination(1, TimeUnit.SECONDS) && plain.isClosed)
            row.put("plain_socket_closed", true).put("deadline_worker_terminated", true)
            closed = true
            failure?.let { throw it }
        }
        companion object {
            fun open(context: Context, fixture: Input, target: AndroidTargetLabTarget, label: String, expectedBytes: Int,
                expectedSHA: String, prefix: String, timeout: Int, absoluteDeadline: Long,
                onStart: (JSONObject) -> Unit, onTLS: (JSONObject) -> Unit): SmallResource {
                check(expectedBytes in setOf(25, 32) && timeout in 1..(if (expectedBytes == 32) 90000 else 24000))
                check(prefix == (if (expectedBytes == 32) "/v1/download-held/" else "/v1/download/"))
                val began = SystemClock.elapsedRealtime()
                val until = ScopedAuthorityReadFence.childDeadline(began, timeout, absoluteDeadline)
                val id = "req-" + UUID.randomUUID().toString().replace("-", "")
                val row = JSONObject().put("request_id", id).put("target", target.name).put("label", label)
                    .put("authority", target.url.rawAuthority).put("started_unix_ms", System.currentTimeMillis())
                    .put("started_elapsed_ms", began).put("success", false).put("outcome", "not_complete").put("business_retries", 0)
                    .put("control_reader", "small_control").put("plain_socket_closed", true).put("dns_worker_started", false)
                    .put("deadline_worker_started", false)
                    .put("expected_body_bytes", expectedBytes).put("expected_body_sha256", expectedSHA)
                onStart(row)
                val address = try { vpnDNS(context, target.url.host, until, row) } catch (error: Throwable) {
                    row.put("outcome", "request_failed").put("failure_type", error.javaClass.simpleName).put("failure_phase", "system_vpn_dns")
                        .put("ended_unix_ms", System.currentTimeMillis()).put("elapsed_ms", SystemClock.elapsedRealtime() - began)
                    throw error
                }
                check(address.hostAddress == fixture.peer.directIPv4)
                row.put("resolved_address", address.hostAddress)
                val plain = Socket()
                row.put("plain_socket_closed", false)
                val timer = Executors.newSingleThreadScheduledExecutor { Thread(it, "p10-owned-small-resource-deadline").apply { isDaemon = true } }
                row.put("deadline_worker_started", true)
                var wrapped: SSLSocket? = null
                try {
                    fun remaining(): Int {
                        val left = until - SystemClock.elapsedRealtime()
                        check(left > 0 && !Thread.currentThread().isInterrupted) {
                            "small_control_request_deadline now_elapsed_ms=${SystemClock.elapsedRealtime()} absolute_deadline_ms=$until"
                        }
                        return left.coerceAtMost(Int.MAX_VALUE.toLong()).toInt()
                    }
                    timer.schedule({ runCatching { plain.close() }; timer.shutdown() }, remaining().toLong(), TimeUnit.MILLISECONDS)
                    plain.tcpNoDelay = true; plain.soTimeout = remaining()
                    plain.connect(InetSocketAddress(address, target.url.port), remaining())
                    row.put("application_local_port", plain.localPort).put("application_local_socket", plain.localSocketAddress.toString())
                        .put("application_peer_socket", plain.remoteSocketAddress.toString())
                    val socket = fixture.peer.tls.socketFactory.createSocket(plain, target.url.host, target.url.port, true) as SSLSocket
                    wrapped = socket
                    socket.soTimeout = remaining()
                    socket.sslParameters = socket.sslParameters.apply {
                        endpointIdentificationAlgorithm = "HTTPS"; serverNames = listOf(SNIHostName(target.url.host))
                    }
                    socket.startHandshake()
                    row.put("tls_identity_verified", true).put("tls_leaf_sha256", Shared.sha256(socket.session.peerCertificates.first().encoded))
                    check(row.getString("tls_leaf_sha256") == fixture.peer.leafSHA256)
                    onTLS(row)
                    socket.soTimeout = remaining()
                    socket.outputStream.write(("GET " + prefix + id + " HTTP/1.1\r\nHost: " + target.url.rawAuthority +
                        "\r\nConnection: close\r\nAccept-Encoding: identity\r\nCache-Control: no-cache\r\n\r\n").toByteArray(Charsets.US_ASCII))
                    socket.outputStream.flush(); row.put("http_request_state", "sent")
                    val input = socket.inputStream.buffered(); var count = 0
                    fun line(): String {
                        val value = StringBuilder()
                        while (true) {
                            val ch = input.read(); check(ch >= 0 && ++count <= 16384)
                            if (ch == 13) { check(input.read() == 10 && ++count <= 16384); return value.toString() }
                            check(ch in 32..126); value.append(ch.toChar())
                        }
                    }
                    socket.soTimeout = remaining()
                    check(line().matches(Regex("HTTP/1\\.[01] 200(?: .*)?")))
                    val headers = linkedMapOf<String, String>()
                    while (true) {
                        val value = line(); if (value.isEmpty()) break
                        val colon = value.indexOf(':'); check(colon > 0)
                        val name = value.substring(0, colon).lowercase(); check(name !in headers)
                        headers[name] = value.substring(colon + 1).trim()
                    }
                    check(headers["content-length"] == expectedBytes.toString() && "transfer-encoding" !in headers &&
                        headers["content-encoding"].let { it == null || it == "identity" })
                    val first = input.read(); check(first >= 0 && SystemClock.elapsedRealtime() < until)
                    row.put("first_body_byte_observed", true).put("observed_content_length", expectedBytes)
                    return SmallResource(row, until, plain, socket, input, first, expectedBytes, expectedSHA, began, timer)
                } catch (error: Throwable) {
                    row.put("outcome", "request_failed").put("failure_type", error.javaClass.simpleName)
                        .put("ended_unix_ms", System.currentTimeMillis()).put("elapsed_ms", SystemClock.elapsedRealtime() - began)
                    runCatching { plain.close() }.exceptionOrNull()?.let(error::addSuppressed)
                    runCatching { wrapped?.close() }; timer.shutdownNow()
                    val terminated = timer.awaitTermination(1, TimeUnit.SECONDS)
                    row.put("plain_socket_closed", plain.isClosed).put("deadline_worker_terminated", terminated)
                    check(terminated && plain.isClosed)
                    throw error
                }
            }

            private fun vpnDNS(context: Context, host: String, deadline: Long, row: JSONObject): InetAddress {
                val manager = checkNotNull(context.getSystemService(ConnectivityManager::class.java))
                val vpn = checkNotNull(manager.activeNetwork); val caps = checkNotNull(manager.getNetworkCapabilities(vpn))
                check(caps.hasTransport(NetworkCapabilities.TRANSPORT_VPN) && manager.boundNetworkForProcess == null)
                row.put("dns_network_handle", vpn.networkHandle).put("dns_network_is_vpn", true).put("process_network_bound", false)
                val done = CountDownLatch(1); val addresses = AtomicReference<List<InetAddress>>(); val failure = AtomicReference<Throwable>()
                val cancellation = CancellationSignal()
                val executor = Executors.newSingleThreadExecutor { Thread(it, "p10-owned-small-resource-dns").apply { isDaemon = true } }
                row.put("dns_worker_started", true)
                try {
                    val beforeQuery = deadline - SystemClock.elapsedRealtime()
                    check(beforeQuery > 0 && !Thread.currentThread().isInterrupted) { "small_control_deadline_before_DNS" }
                    DnsResolver.getInstance().query(vpn, host, DnsResolver.TYPE_A, DnsResolver.FLAG_EMPTY, executor, cancellation,
                        object : DnsResolver.Callback<List<InetAddress>> {
                            override fun onAnswer(answer: List<InetAddress>, rcode: Int) {
                                if (rcode == 0) addresses.set(answer) else failure.set(IllegalStateException("DNS rcode " + rcode))
                                done.countDown()
                            }
                            override fun onError(error: DnsResolver.DnsException) { failure.set(error); done.countDown() }
                        })
                    val left = deadline - SystemClock.elapsedRealtime()
                    check(left > 0 && done.await(left, TimeUnit.MILLISECONDS) && SystemClock.elapsedRealtime() < deadline &&
                        !Thread.currentThread().isInterrupted) { "small_control_DNS_deadline" }
                    failure.get()?.let { throw it }
                    val actual = checkNotNull(addresses.get()); check(actual.size == 1 && actual.single().address.size == 4 &&
                        manager.activeNetwork == vpn && manager.boundNetworkForProcess == null)
                    row.put("dns_addresses", JSONArray(actual.map { it.hostAddress }))
                    return actual.single()
                } finally {
                    cancellation.cancel(); executor.shutdownNow()
                    val terminated = executor.awaitTermination(1, TimeUnit.SECONDS); row.put("dns_worker_terminated", terminated)
                    check(terminated)
                }
            }
        }
    }
}
