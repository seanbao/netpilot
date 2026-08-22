package app.netpilot.android

import android.content.Context
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import android.net.VpnService
import android.os.Debug
import android.os.Process
import android.os.SystemClock
import android.system.Os
import android.util.AtomicFile
import android.util.Base64
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import app.netpilot.contract.v1.*
import io.nekohasekai.mihomo.Mihomo
import java.io.File
import java.net.URI
import java.util.concurrent.FutureTask
import java.util.concurrent.TimeUnit
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assume.assumeTrue
import org.junit.Test
import org.junit.runner.RunWith
import app.netpilot.android.AndroidScopedPublicLearningInstrumentedTest.Companion as Shared
import app.netpilot.android.AndroidScopedAuthorityFair20Receipts.objects

/** A scrubbed facet is pending. Only this complete page's two known truths are ready. */
internal fun fair20LearningPageCurrentness(entry: RuntimeEnhancementTargetCacheEntry, nowUnixMS: Long): Boolean {
    check(entry.observedAtUnixMs > 0 && entry.validUntilUnixMs > nowUnixMS && entry.hasTransfer() &&
        entry.transfer.validUntilUnixMs > nowUnixMS) { "original scoped learning entry expired or incomplete" }
    if (!entry.transfer.hasCurrent()) return false
    val current = entry.transfer.current
    check(!current.hasSourceCurrent() || current.sourceCurrent) { "scoped learning source is explicitly not current" }
    check(!current.hasPermissionCurrent() || current.permissionCurrent) { "scoped learning permission is explicitly not current" }
    return current.hasSourceCurrent() && current.hasPermissionCurrent()
}

/** Opt-in actual Android transport. Neither smoke nor JUnit alone awards formal acceptance. */
@RunWith(AndroidJUnit4::class)
class AndroidScopedAuthorityFair20InstrumentedTest {
    @Test fun logicalSniffIdentityAndProgressSnapshotsDoNotBorrowMutableFacts() {
        val metadata = JSONObject().put("network", "tcp").put("host", "beta.example")
            .put("sniffHost", "alpha.example").put("routeTargetHostSource", "sniffed")
            .put("routeTargetHostConfidence", "observed")
        check(fair20NativeObservedHost(metadata) == "alpha.example")
        metadata.put("routeTargetHostConfidence", "conflicted")
        check(fair20NativeObservedHost(metadata) == "beta.example")
        metadata.put("routeTargetHostSource", "explicit").put("routeTargetHostConfidence", "observed")
        check(fair20NativeObservedHost(metadata) == "beta.example")
        metadata.put("network", "udp").put("routeTargetHostSource", "sniffed")
        check(fair20NativeObservedHost(metadata) == "beta.example")
        val progress = Fair20RequestProgress()
        check(progress.snapshot() == null)
        val row = JSONObject().put("stage", "TLS").put("complete", false)
        progress.publish(row)
        row.put("stage", "HTTP_BODY").put("complete", true)
        val detached = checkNotNull(progress.snapshot())
        check(detached.getString("stage") == "TLS" && !detached.getBoolean("complete"))
        detached.put("stage", "changed-reader-copy")
        check(progress.snapshot()!!.getString("stage") == "TLS")
        progress.publish(row)
        check(progress.snapshot()!!.getString("stage") == "HTTP_BODY" && progress.snapshot()!!.getBoolean("complete"))
    }

    private val shared = AndroidScopedPublicLearningInstrumentedTest()

    /** Pure opt-in/port boundary; no Profile, network, native state or business request. */
    @Test fun tlsIdentityEvidenceIsOptInAndUsesOnlyFrozenHttpsTcpPorts() {
        val targets = listOf(URI("https://alpha.business.0123456789abcdef.targetlab.test:34723"),
            URI("https://download.business.0123456789abcdef.targetlab.test:34725"),
            URI("https://download-proxy-only.business.0123456789abcdef.targetlab.test:34726"),
            URI("https://health.business.0123456789abcdef.targetlab.test:34723"))
        check(fair20TlsIdentitySnifferYaml(targets).isEmpty() && fair20TlsIdentitySnifferYaml(targets, false).isEmpty())
        val yaml = fair20TlsIdentitySnifferYaml(targets, true)
        check(yaml.contains("  enable: true\n  force-dns-mapping: true\n  parse-pure-ip: false\n"))
        check(yaml.contains("      ports: ['34723', '34725', '34726']\n"))
        check(yaml.lines().count { it.trim() == "override-destination: false" } == 2)
        check(yaml.contains("    TLS:\n") && !yaml.contains("HTTP") && !yaml.contains("QUIC") && !yaml.contains("443"))
        check(yaml == fair20TlsIdentitySnifferYaml(targets.reversed(), true))
        for (invalid in listOf(emptyList(), listOf(URI("https://targetlab.test")), listOf(URI("https://targetlab.test:0")),
            listOf(URI("https://targetlab.test:65536")), listOf(URI("http://targetlab.test:34723")))) {
            check(runCatching { fair20TlsIdentitySnifferYaml(invalid, true) }.isFailure)
        }
        val v1 = JSONObject().put("schema_version", 1).put("kind", "android-scoped-fair20-physical-v1")
        val v2 = JSONObject().put("schema_version", 2).put("kind", "android-scoped-fair20-physical-v2").put("tls_identity_evidence", true)
        check(!fair20PhysicalTlsIdentityEvidence(v1) && fair20PhysicalTlsIdentityEvidence(v2))
        for (invalid in listOf(JSONObject(v1.toString()).put("tls_identity_evidence", true),
            JSONObject(v2.toString()).apply { remove("tls_identity_evidence") },
            JSONObject(v2.toString()).put("kind", "android-scoped-fair20-physical-v1"),
            JSONObject(v2.toString()).put("schema_version", 3)) +
            listOf(false, 1, "true").map { JSONObject(v2.toString()).put("tls_identity_evidence", it) }) {
            check(runCatching { fair20PhysicalTlsIdentityEvidence(invalid) }.isFailure)
        }
    }

    @Test fun physicalThreeArmColdWarmMatrixUsesExplicitCurrentAuthority() {
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val args = InstrumentationRegistry.getArguments()
        assumeTrue("explicit owned physical matrix only", args.getString("netpilotScopedFair20") == "true")
        val context = instrumentation.targetContext
        // All manifests, hashes, trust and nonlocal conditions fail BEFORE any
        // Profile/permission/native mutation. LAN is never relabeled a positive.
        val input = AndroidScopedAuthorityFair20Fixture.load(context, args)
        check(Shared.fileSHA256(File(context.applicationInfo.sourceDir)) == input.expectedAPK)
        check(Shared.fileSHA256(File(instrumentation.context.applicationInfo.sourceDir)) == input.expectedTestAPK)
        check(VpnService.prepare(context) == null)
        val schedule = AndroidScopedAuthorityFair20Schedule.schedule(input.global)
        val selected = schedule.filter { input.mode == "full" || it.block == 1 }
        val directory = File(context.noBackupFilesDir, "scoped-fair20/${input.global}")
        check(!File(directory, "index.json").exists()) { "fresh matrix only; interrupted arms use their existing exact-run recovery" }
        check(directory.mkdirs() || directory.isDirectory); Os.chmod(directory.absolutePath, 0b111000000)
        val scheduled = JSONObject().put("global_run_id", input.global).put("pairs", JSONArray(schedule.map { it.json() }))
        val scheduleFile = File(directory, "schedule.json"); check(!scheduleFile.exists())
        write(scheduleFile, scheduled, 512*1024)
        val index = JSONObject().put("schema_version", 1).put("global_run_id", input.global).put("mode", input.mode)
            .put("input_sha256", input.inputSHA256).put("physical_extension_sha256", input.extensionSHA256)
            .put("contract_v1_sha256", AndroidScopedAuthorityFair20Schedule.V1_SHA).put("contract_v2_sha256", AndroidScopedAuthorityFair20Schedule.V2_SHA)
            .put("main_apk_sha256", input.expectedAPK).put("test_apk_sha256", input.expectedTestAPK)
            .put("schedule_file", "schedule.json").put("schedule_sha256", Shared.sha256(scheduleFile.readBytes())).put("planned_formal_rows", 480)
            .put("scheduled_rows", selected.sumOf { it.cells.values.sumOf(List<AndroidScopedAuthorityFair20Schedule.Cell>::size) })
            .put("arms", JSONArray()).put("receipt_joins", JSONArray()).put("formal_proof", false)
            .put("whole_goal", false).put("source_custody_claim", "normal production Core receipts plus bounded observations; no complete diagnostic capture claim")
        fun save(stage: String) {
            index.put("stage", stage).put("updated_unix_ms", System.currentTimeMillis())
            write(File(directory, "index.json"), index, 256*1024)
            instrumentation.sendStatus(2, android.os.Bundle().apply {
                putString("netpilot_fair20_stage", stage); putString("netpilot_fair20_index", "scoped-fair20/${input.global}/index.json")
            })
        }
        save("all_planned_cells_retained_before_dispatch")
        val wholeDeadline = SystemClock.elapsedRealtime()+AndroidScopedAuthorityFair20Schedule.RUN_MS
        NetpilotRuntime.setup(context)
        val host = ProductionControlV1ConnectedTestClient(context)
        val core = CoreControlV1ConnectedTestClient(context)
        val runtime = TypedRuntimeTestClient(context)
        val grants = EnhancementGrantLifecycleConnectedTestClient(context)
        val manager = context.getSystemService(ConnectivityManager::class.java)
        check(manager.boundNetworkForProcess == null)
        val initial = host.tunnelStatus()
        check(initial.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED &&
            !initial.runtime.hostRuntimeActive && !initial.runtime.ingressActive && !initial.runtime.controlEndpointActive)
        val underlay = checkNotNull(manager.activeNetwork)
        val caps = checkNotNull(manager.getNetworkCapabilities(underlay))
        check(!caps.hasTransport(NetworkCapabilities.TRANSPORT_VPN) && caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_VALIDATED))
        val originals = shared.catalog(core)
        check(originals.profilesCount in 1..256 && originals.profilesList.sortedWith(compareByDescending<ProfileSummary> { it.updatedUnixSeconds }.thenBy { it.id }).first().id == originals.activeProfileId)
        val preferences = host.uiPreferences()
        try {
            for (pair in selected) {
                check(SystemClock.elapsedRealtime() < wholeDeadline)
                val peer = input.pairs.getValue(pair.pairID)
                val completedArms = mutableListOf<JSONObject>()
                for (arm in pair.armOrder) {
                    check(SystemClock.elapsedRealtime() < wholeDeadline && manager.activeNetwork == underlay)
                    val armRun = Shared.sha256("${input.global}/${pair.pairID}/$arm".toByteArray()).take(16)
                    val file = Shared.checkpointFile(context, armRun)
                    check(!Shared.checkpointExists(file))
                    val report = JSONObject().put("schema_version", 1).put("run_id", armRun).put("global_run_id", input.global)
                        .put("pair_id", pair.pairID).put("scenario", pair.scenario).put("block", pair.block).put("arm", arm)
                        .put("manifest_sha256", peer.manifestSHA256).put("mode", input.mode).put("formal_proof", false)
                        .put("started_unix_ms", System.currentTimeMillis()).put("exchanges", JSONArray()).put("cache_page_exchanges", JSONArray())
                        .put("rows", JSONArray(pair.cells.getValue(arm).map { cell -> cell.json().put("cell", cell.json()).put("outcome", "not_started").put("complete", false) }))
                        .put("calibration_rows", JSONArray()).put("cleanup", "pending").put("experiment_passed", false)
                        .put("original_active_profile_id", originals.activeProfileId).put("original_was_running", false)
                        .put("original_preferences_sha256", Shared.preferenceHash(preferences))
                        .put("original_profiles", shared.protectedProfiles(host, core, runtime, grants, originals)).put("original_documents", shared.documents(context))
                    val entry = JSONObject().put("pair_id", pair.pairID).put("arm", arm).put("run_id", armRun)
                        .put("private_checkpoint", "scoped-public-learning/$armRun/checkpoint.json").put("state", "not_started")
                    index.getJSONArray("arms").put(entry); save("next_arm_identity_retained")
                    val deadline = minOf(wholeDeadline, SystemClock.elapsedRealtime()+AndroidScopedAuthorityFair20Schedule.ARM_MS)
                    val wire = AndroidScopedPublicLearningInstrumentedTest.Wire(context, file, report, absoluteDeadline = deadline)
                    val client = AndroidScopedAuthorityFair20Probe(context, peer)
                    var failure: Throwable? = null
                    var selectionCaptureCleanupUnknown = false
                    val armTask = FutureTask<Unit> {
                        for (target in peer.targets.filter { it.scope == "calibration" }) for (proxy in listOf(false, true)) {
                            check(SystemClock.elapsedRealtime() < deadline && manager.activeNetwork == underlay)
                            val id = "cal-" + Shared.sha256("${input.global}/${pair.pairID}/$arm/${target.name}/$proxy".toByteArray()).take(32)
                            val row = client.request(target, id, underlay, proxy, armDeadline = deadline)
                            report.getJSONArray("calibration_rows").put(row)
                            Shared.checkpoint(file, report, "independent_calibration_row_retained")
                            val success = if (proxy) target.condition != "direct_only" else target.condition != "proxy_only"
                            check(row.getBoolean("worker_terminated") && row.getBoolean("plain_socket_closed"))
                            check(if (success) row.getBoolean("complete") && row.getJSONObject("server_response").getString("egress") ==
                                (if (proxy) "CONTROLLED_PROXY" else "DIRECT") else row.getString("outcome") == (if (proxy) "proxy_denied" else "tcp_refused")) {
                                "independent calibration failed; do not turn product failures into replacement samples"
                            }
                        }
                        check(report.getJSONArray("calibration_rows").length() == 10)
                        val yaml = peer.yaml(arm == "native_fallback", tlsIdentityEvidence = input.tlsIdentityEvidence)
                        report.put("fixture_source_name", "fair20-${input.global}-${pair.scenario}-${pair.block}-$arm.yaml")
                            .put("fixture_content_sha256", "sha256:"+Shared.sha256(yaml.toByteArray())).put("original_yaml_sha256", Shared.sha256(peer.yaml(false, tlsIdentityEvidence = input.tlsIdentityEvidence).toByteArray()))
                            .put("before_cost", cost())
                        Shared.checkpoint(file, report, "owned_fixture_identity_before_save")
                        val profile = wire.saveFixture(report.getString("fixture_source_name"), yaml)
                        check(!report.getJSONObject("original_profiles").has(profile)); report.put("fixture_profile_id", profile)
                        Shared.checkpoint(file, report, "owned_profile_saved")
                        val scope = AppVpnScope.newBuilder().setMode(AppVpnScopeMode.APP_VPN_SCOPE_MODE_INCLUDE).addPackageNames(context.packageName).build()
                        wire.mutate("own_app_scope", ExecuteRequest.newBuilder().setUpdateAppVpnScope(UpdateAppVpnScopeRequest.newBuilder()
                            .setProfileId(profile).setScope(scope).setExpectedConfigurationRevision(host.appVpnScope(profile).configurationRevision)).build(), Operation.OPERATION_UPDATE_APP_VPN_SCOPE)
                        val builtIn = runtime.runtimeConfig(profile).routingPolicy
                        check(builtIn.mode == RoutingPolicyMode.ROUTING_POLICY_MODE_BUILT_IN && builtIn.builtIn.id == "smart-balanced-v1" && builtIn.builtIn.version == 2)
                        if (arm != "scoped_netpilot") {
                            val p = builtIn.runtimePolicy
                            val disabled = RuntimePolicyCommand.newBuilder().setEnabled(false).addAllCandidatePaths(p.candidatePathsList)
                                .setStrategy(p.strategy).setLogLevel(p.logLevel).setCacheTtlSeconds(p.cacheTtlSeconds).setSuspectThreshold(p.suspectThreshold)
                                .setProbeTimeoutMs(p.probeTimeoutMs).setProbeExpected(p.probeExpected).setBandwidthBytes(p.bandwidthBytes).build()
                            host.upsertCustomRoutingPolicy(profile, UpsertCustomRoutingPolicyCommand.newBuilder().setRuntimePolicy(disabled)
                                .setDynamicRulesEnabled(false).setExpectedProfileContentSha256(report.getString("fixture_content_sha256"))
                                .setExpectedCurrentPolicySha256(builtIn.policySha256).build())
                        }
                        val config = runtime.runtimeConfig(profile)
                        check(config.adaptiveRoutingPolicy.optimizationEnabled == (arm == "scoped_netpilot") && grants.readGrants(profile).slotsCount == 0)
                        report.put("canonical_policy_base64", Shared.encoded(config.routingPolicy.toByteArray()))
                        wire.start(profile, preferences.smartRouting)
                        val running = shared.running(host, profile, deadline)
                        check(running.lifecycle.artifactApply.appliedArtifact.smartRouting == (arm == "scoped_netpilot"))
                        val artifact = running.lifecycle.artifactApply.appliedArtifact
                        val source = shared.awaitSource(host, profile, artifact.configSha256, deadline)
                        val network = checkNotNull(AndroidRoutingNetworkContextAuthority.snapshot())
                        val dns = checkNotNull(AndroidDNSCaptureStatus.decode(AndroidNativeDNSCapture.status()).source)
                        check(dns.ownerEpoch == source.ownerEpoch && dns.artifactSHA256 == source.artifactSha256)
                        val resources = checkNotNull(AndroidVpnProcessController.dataPlaneEvidenceBundle()).resources
                        check(resources?.let { it.tunOpen && !it.selfExcludedFromVpn && it.declaredOwner?.artifact?.configSHA256 == artifact.configSha256 } == true)
                        val applied = checkNotNull(AndroidNetpilotPlatformStateProcessRuntime.acquiredOrNull()).repository.snapshotAuthority().tunnelSession
                        check(applied != null && applied.profileID == profile && applied.ref.token == running.lifecycle.session.session.ref.opaqueId &&
                            Shared.sha256(checkNotNull(applied.config).toByteArray()) == artifact.configSha256)
                        report.put("actual_source_base64", Shared.encoded(source.toByteArray())).put("actual_network_base64", Shared.encoded(network.toProto().toByteArray()))
                            .put("actual_dns_base64", Shared.encoded(dns.toProto().toByteArray())).put("actual_session_base64", Shared.encoded(running.lifecycle.session.session.toByteArray()))
                            .put("actual_artifact_base64", Shared.encoded(artifact.toByteArray()))
                        val confirmed = if (arm == "scoped_netpilot") confirm(wire, runtime, grants, host, profile, source, network, report, deadline) else null
                        val slot = confirmed?.slot
                        val actualRule = if (slot == null) baselineRule(source, report) else {
                            val installed = host.tunnelStatus().runtime.monitor.scopedEnhancement
                            JSONObject().put("fingerprint", slot.record.scope.rule.ruleFingerprint).put("native_epoch", installed.nativeEpoch)
                                .put("rule_revision", installed.ruleRevision).put("proxy_revision", installed.proxyRevision)
                                .put("catalog_identity", checkNotNull(confirmed).choices.catalogIdentitySha256)
                                .put("rule_space", confirmed.rule.ruleSpace).put("binding_ordinal", confirmed.rule.bindingOrdinal)
                        }
                        if (arm == "native_fallback") {
                            report.put("native_health_authority", peer.health.rawAuthority)
                            Shared.checkpoint(file, report, "awaiting_owned_native_health_receipt_snapshot_before_business")
                            val awaitingSHA256 = Shared.sha256(AtomicFile(file).readFully())
                            val snapshot = awaitRaw(context, input.global, "health/$armRun", minOf(deadline, SystemClock.elapsedRealtime()+15_000))
                            val value = JSONObject(snapshot.toString(Charsets.UTF_8))
                            check(value.getInt("schema_version") == 1 && value.getString("pair_id") == pair.pairID && value.getString("arm_run_id") == armRun &&
                                value.getString("manifest_sha256") == peer.manifestSHA256)
                            report.put("native_health_before_business", AndroidScopedAuthorityFair20Receipts.verifyCausalHealth(value,
                                input.global, peer.pairID, armRun, peer.manifestSHA256, awaitingSHA256, report,
                                peer.directIPv4, peer.health.rawAuthority, peer.originIPv4))
                                .put("native_health_snapshot_sha256", Shared.sha256(snapshot))
                            Shared.checkpoint(file, report, "actual_native_both_path_health_verified_before_business")
                        }
                        val oldAttempts = mutableMapOf<String, Set<String>>()
                        val lastEntries = mutableMapOf<String, RuntimeEnhancementTargetCacheEntry>()
                        for ((i, cell) in pair.cells.getValue(arm).withIndex()) {
                            check(SystemClock.elapsedRealtime() < deadline)
                            unchanged(host, runtime, profile, running, source, network, config.configurationRevision)
                            val target = peer.business(cell.target)
                            val capture = if (args.getString("netpilotScopedFair20SelectionCapture") == "true" &&
                                arm == "scoped_netpilot") {
                                JSONObject().put("request_id", cell.requestID).put("cell", cell.json())
                                    .put("global_run_id", input.global).put("pair_id", pair.pairID).put("arm_run_id", armRun)
                                    .put("target_uri", target.uri.toASCIIString()).put("source_base64", Shared.encoded(source.toByteArray()))
                                    .put("owner_epoch", source.ownerEpoch).put("artifact_sha256", source.artifactSha256)
                                    .put("expected_rule", JSONObject(actualRule.toString())).put("errors", JSONArray())
                                    .put("control_call_costs", JSONArray()).put("native_callback_incremental_cost_isolated", false)
                                    .put("cost_scope", "control API plus retention cost; capture window also includes the original request")
                                    .put("cleanup_known", false).put("callback_lifecycle_proof", false).also {
                                        if (!report.has("selection_captures")) report.put("selection_captures", JSONArray())
                                        report.getJSONArray("selection_captures").put(it)
                                    }
                            } else null
                            var captureToken: String? = null
                            var requestFailure: Throwable? = null
                            var selectionCaptureFailure: Throwable? = null
                            val captureWindowStartedNS = if (capture != null) SystemClock.elapsedRealtimeNanos() else 0L
                            val captureWindowStartedCPU = if (capture != null) Process.getElapsedCpuTime() else 0L
                            capture?.put("window_started_unix_ms", System.currentTimeMillis())
                                ?.put("window_started_elapsed_ns", captureWindowStartedNS)
                            fun captureRaw(label: String, read: () -> String): JSONObject {
                                val startedNS = SystemClock.elapsedRealtimeNanos()
                                val startedCPU = SystemClock.currentThreadTimeMillis()
                                try {
                                    val raw = read(); val bytes = raw.toByteArray(); check(bytes.size in 1..64 * 1024)
                                    checkNotNull(capture).put("${label}_raw_base64", Shared.encoded(bytes))
                                        .put("${label}_sha256", Shared.sha256(bytes)).put("${label}_bytes", bytes.size)
                                    return JSONObject(raw)
                                } finally {
                                    checkNotNull(capture).getJSONArray("control_call_costs").put(JSONObject().put("phase", label)
                                        .put("wall_elapsed_ns", SystemClock.elapsedRealtimeNanos() - startedNS)
                                        .put("calling_thread_cpu_ms", SystemClock.currentThreadTimeMillis() - startedCPU))
                                }
                            }
                            fun captureError(label: String, error: Throwable) {
                                checkNotNull(capture).getJSONArray("errors").put(JSONObject().put("phase", label)
                                    .put("failure_class", error.javaClass.simpleName).put("message", error.message ?: JSONObject.NULL))
                                val first = selectionCaptureFailure
                                if (first == null) selectionCaptureFailure = error else if (first !== error) first.addSuppressed(error)
                            }
                            var requestRow: JSONObject? = null
                            val row = try {
                                if (capture != null) {
                                    selectionCaptureCleanupUnknown = true
                                    try {
                                        val begun = captureRaw("begin") { Mihomo.beginRouteSelectionDiagnosticCaptureJSON(source.ownerEpoch, source.artifactSha256) }
                                        val token = begun.getString("capture_token")
                                        check(Regex("rsdc1:[0-9a-f]{32}").matches(token) && begun.getString("owner_epoch") == source.ownerEpoch &&
                                            begun.getString("artifact_sha256") == source.artifactSha256)
                                        captureToken = token
                                    } catch (error: Throwable) { captureError("begin", error) }
                                }
                                client.request(target, cell.requestID, armDeadline = deadline, onResponse = { value, end ->
                                    value.put("native_flow", flow(value, target, source, actualRule, end, peer.directIPv4))
                                }).put("cell", cell.json()).also { requestRow = it }
                            } catch (error: Throwable) {
                                requestFailure = error
                                throw error
                            } finally {
                                if (capture != null) {
                                    captureToken?.let { token ->
                                        try {
                                            val read = captureRaw("read") { Mihomo.readRouteSelectionDiagnosticCaptureJSON(token) }
                                            check(read.getString("capture_token") == token && read.getString("owner_epoch") == source.ownerEpoch &&
                                                read.getString("artifact_sha256") == source.artifactSha256)
                                        } catch (error: Throwable) { captureError("read", error) }
                                        try {
                                            val ended = captureRaw("end") { Mihomo.endRouteSelectionDiagnosticCaptureJSON(token) }
                                            check(ended.getString("capture_token") == token && ended.getString("owner_epoch") == source.ownerEpoch &&
                                                ended.getString("artifact_sha256") == source.artifactSha256 && ended.getBoolean("closed") &&
                                                ended.getBoolean("observer_released") && ended.getBoolean("timer_released"))
                                            selectionCaptureCleanupUnknown = false
                                            capture.put("cleanup_known", true)
                                            val observed = requestRow
                                            capture.put("application_local_port", observed?.opt("application_local_port") ?: JSONObject.NULL)
                                            val port = observed?.optInt("application_local_port", -1) ?: -1
                                            val started = observed?.optLong("started_unix_ms", 0L) ?: 0L
                                            val finished = observed?.optLong("ended_unix_ms", 0L) ?: 0L
                                            val rows = ended.getJSONArray("rows")
                                            // Keep every original row, including unknown/source-mismatch fields. Index only;
                                            // End does not join paused producers and never supplies complete/callbacks_joined.
                                            capture.put("joined_end_row_indexes", JSONArray((0 until rows.length()).filter { at ->
                                                rows.getJSONObject(at).let { value -> port > 0 && started > 0 && finished >= started &&
                                                    value.optString("network") == "tcp" && value.optInt("source_port") == port &&
                                                    value.optInt("destination_port") == target.uri.port &&
                                                    value.optString("rule_fingerprint") == actualRule.getString("fingerprint") &&
                                                    value.optLong("started_unix_ns") / 1_000_000 in started - 250..finished + 250 &&
                                                    value.optLong("finished_unix_ns") >= value.optLong("started_unix_ns") &&
                                                    value.optLong("finished_unix_ns") / 1_000_000 <= finished + 250 }
                                            }))
                                        } catch (error: Throwable) { captureError("end", error) }
                                    }
                                    val observed = requestRow
                                    capture.put("request_started_unix_ms", observed?.opt("started_unix_ms") ?: JSONObject.NULL)
                                        .put("request_ended_unix_ms", observed?.opt("ended_unix_ms") ?: JSONObject.NULL)
                                        .put("application_local_port", observed?.opt("application_local_port") ?: JSONObject.NULL)
                                        .put("window_ended_unix_ms", System.currentTimeMillis())
                                        .put("window_wall_elapsed_ns", SystemClock.elapsedRealtimeNanos() - captureWindowStartedNS)
                                        .put("window_process_cpu_delta_ms", Process.getElapsedCpuTime() - captureWindowStartedCPU)
                                    requestFailure?.let { original -> selectionCaptureFailure?.let { if (original !== it) original.addSuppressed(it) } }
                                }
                            }
                            report.getJSONArray("rows").put(i, row)
                            Shared.checkpoint(file, report, "${cell.phase}_${cell.target}_original_business_result_retained")
                            check(row.getBoolean("worker_terminated") && row.getBoolean("plain_socket_closed"))
                            check(!row.optBoolean("business_response_complete") || row.getBoolean("complete")) {
                                "HTTP response completed, but strict Native evidence failed within the original request budget"
                            }
                            unchanged(host, runtime, profile, running, source, network, config.configurationRevision)
                            if (row.getBoolean("complete")) {
                                val expected = if (row.getJSONObject("server_response").getString("egress") == "DIRECT") "DIRECT" else "controlled-proxy"
                                val chain = row.getJSONObject("native_flow").getJSONObject("connection").getJSONArray("chains")
                                check((0 until chain.length()).map(chain::getString).contains(expected))
                            }
                            if (slot == null) {
                                check(row.getBoolean("complete") == (cell.target == "B")) {
                                    "calibrated original/native-fallback control did not retain its actual original proxy behavior"
                                }
                            }
                            if (slot != null) {
                                try {
                                    check(row.getBoolean("complete")) { "validly calibrated scoped request failed; no retry or replacement" }
                                } catch (original: Throwable) {
                                    selectionCaptureFailure?.let { if (original !== it) original.addSuppressed(it) }
                                    throw original
                                }
                                check(!selectionCaptureCleanupUnknown) { "selection capture cleanup unknown; do not start learning or another request" }
                                val targetIdentity = RuntimeTargetIdentity.newBuilder().setKind("domain").setValue(target.uri.host).setPort(target.uri.port).setProtocol("tcp").setFamily("any").build()
                                val learning = learning(grants, host, profile, targetIdentity, row, checkNotNull(confirmed), source, network, dns, deadline, oldAttempts[cell.target].orEmpty(), report, file,
                                    lastEntries.filterKeys { it != cell.target })
                                row.put("scoped_learning", learning.first)
                                if (cell.phase == "cold") oldAttempts[cell.target] = learning.second
                                lastEntries[cell.target] = RuntimeEnhancementTargetCacheEntry.parseFrom(Base64.decode(learning.first.getString("entry_base64"), Base64.NO_WRAP))
                                check(grants.readGrants(profile).slotsList.single() == slot) { "request changed or renewed explicit grant" }
                            } else check(grants.readGrants(profile).slotsCount == 0)
                        }
                        report.put("after_cost", cost()).put("arm_elapsed_ms", AndroidScopedAuthorityFair20Schedule.ARM_MS-(deadline-SystemClock.elapsedRealtime()))
                            .put("experiment_passed", true)
                        check(SystemClock.elapsedRealtime() <= deadline)
                    }
                    val armThread = Thread(armTask, "fair20-owned-arm-$armRun").apply { isDaemon = true }; armThread.start()
                    try {
                        armTask.get(maxOf(1L, deadline-SystemClock.elapsedRealtime()), TimeUnit.MILLISECONDS)
                    } catch (error: Throwable) {
                        failure = error; armTask.cancel(true)
                    } finally {
                        // Existing exact-owned restoration; a timed-out worker retains
                        // this same arm checkpoint/command identity for recovery.
                        val cleanupDeadline = SystemClock.elapsedRealtime()+AndroidScopedAuthorityFair20Schedule.CLEANUP_MS
                        val probeClosed = runCatching { client.closeAndAwait(cleanupDeadline) }.getOrDefault(false)
                        val armRemaining = cleanupDeadline-SystemClock.elapsedRealtime()
                        if (armThread.isAlive && armRemaining > 0) armThread.join(armRemaining)
                        if (!probeClosed || armThread.isAlive) {
                            entry.put("state", "owned_worker_unknown").put("arm_worker_alive", armThread.isAlive).put("probe_closed", probeClosed)
                            save("exact_arm_worker_unknown_no_restore_or_next_dispatch")
                            throw AssertionError("owned arm or request still active; retain exact checkpoint and do not Stop/delete under an in-flight operation", failure)
                        }
                        // Only the terminated arm can release ownership of its mutable report.
                        failure?.let {
                            report.put("failure_class", it.javaClass.simpleName).put("experiment_passed", false)
                            Shared.checkpoint(file, report, "arm_original_failure_retained")
                        }
                        if (selectionCaptureCleanupUnknown) {
                            report.put("selection_capture_cleanup_unknown", true)
                            entry.put("state", "cleanup_unknown").put("selection_capture_cleanup_unknown", true)
                            val captureError = AssertionError("native selection capture release is unknown; retain the original owner/checkpoint")
                            val primary = failure ?: captureError
                            if (primary !== captureError) primary.addSuppressed(captureError)
                            listOf(runCatching { Shared.checkpoint(file, report, "selection_capture_cleanup_unknown_retained") },
                                runCatching { save("exact_selection_capture_cleanup_unknown_no_restore_or_next_dispatch") })
                                .mapNotNull { it.exceptionOrNull() }.forEach { if (primary !== it) primary.addSuppressed(it) }
                            throw primary
                        }
                        wire.absoluteDeadline = cleanupDeadline
                        val cleanup = FutureTask { shared.restore(context, host, core, runtime, grants, wire, file, report, false, awaitFullResources = true) }
                        val thread = Thread(cleanup, "fair20-exact-arm-cleanup").apply { isDaemon = true }; thread.start()
                        val cleanupFailure = runCatching {
                            cleanup.get(maxOf(1L, cleanupDeadline-SystemClock.elapsedRealtime()), TimeUnit.MILLISECONDS)
                            val left = cleanupDeadline-SystemClock.elapsedRealtime(); if (thread.isAlive && left > 0) thread.join(left)
                        }.exceptionOrNull()
                        if (cleanupFailure != null || thread.isAlive) {
                            cleanup.cancel(true); entry.put("state", "cleanup_unknown").put("cleanup_worker_alive", thread.isAlive)
                            save("exact_arm_cleanup_unknown_no_next_dispatch")
                            throw AssertionError("owned cleanup did not settle within frozen budget; inspect this exact arm", cleanupFailure)
                        }
                        entry.put("state", if (failure == null) "completed" else "failed").put("checkpoint_sha256", Shared.sha256(AtomicFile(file).readFully()))
                        save("arm_terminal_and_owned_cleanup_retained")
                    }
                    completedArms += report
                    if (failure != null) throw failure
                }
                // targetlab exports receipts on its own close. The root controller
                // closes only this owned peer, then stages the unmodified export.
                save("pair_${pair.pairID}_awaiting_independent_peer_receipts")
                val bytes = awaitRaw(context, input.global, "receipts/${pair.pairID}", minOf(wholeDeadline, SystemClock.elapsedRealtime()+60_000))
                index.getJSONArray("receipt_joins").put(AndroidScopedAuthorityFair20Receipts.verify(peer.pairID, peer.manifestSHA256, completedArms, bytes, peer.directIPv4, peer.originIPv4))
                save("pair_independent_receipts_verified")
            }
            index.put("android_transport_chain_passed", true).put("scheduled_dispatch_complete", true)
                .put("formal_proof", false).put("independent_full_matrix_audit_required", true)
            save(if (input.mode == "smoke") "smoke_complete_not_formal_twenty_samples" else "full_dispatch_complete_external_formal_audit_required")
        } catch (error: Throwable) {
            index.put("failure_class", error.javaClass.simpleName).put("android_transport_chain_passed", false)
            save("original_failure_and_remaining_not_started_cells_retained")
            throw error
        }
    }

    private data class Confirmed(val slot: EnhancementGrantSlot, val choices: ReadEnhancementGrantChoicesResponse,
        val review: EnhancementGrantReview, val rule: EnhancementGrantRuleChoice, val config: RuntimeConfigResponse)

    private fun awaitRaw(context: Context, global: String, name: String, deadline: Long): ByteArray {
        val file = File(context.filesDir, "fair20/$global/$name.json")
        val hash = File(context.filesDir, "fair20/$global/$name.sha256")
        while ((!file.isFile || !hash.isFile) && SystemClock.elapsedRealtime() < deadline && !Thread.currentThread().isInterrupted) SystemClock.sleep(100)
        check(SystemClock.elapsedRealtime() <= deadline && !Thread.currentThread().isInterrupted && file.isFile && file.length() in 1..4*1024*1024 &&
            hash.isFile && hash.length() in 64..66) { "independent peer receipt snapshot unavailable within original budget" }
        for (candidate in listOf(file, hash)) check(candidate.canonicalFile.toPath().startsWith(context.filesDir.canonicalFile.toPath()) &&
            !java.nio.file.Files.isSymbolicLink(candidate.toPath()))
        val bytes = file.readBytes(); check(Shared.sha256(bytes) == hash.readText().trim()); return bytes
    }

    private fun confirm(wire: AndroidScopedPublicLearningInstrumentedTest.Wire, runtime: TypedRuntimeTestClient,
        grants: EnhancementGrantLifecycleConnectedTestClient, host: ProductionControlV1ConnectedTestClient, profile: String,
        source: RouteAuthoritySource, network: AndroidRoutingNetworkContext, report: JSONObject, deadline: Long): Confirmed {
        val config = runtime.runtimeConfig(profile)
        val choices = wire.read("actual157", ExecuteRequest.newBuilder().setReadEnhancementGrantChoices(ReadEnhancementGrantChoicesRequest.newBuilder()
            .setProfileId(profile).setExpectedStateVersion(config.stateVersion).setExpectedConfigurationRevision(config.configurationRevision)
            .setExpectedArtifactSha256(source.artifactSha256).setExpectedOwnerEpoch(source.ownerEpoch)
            .setKind(EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_RULE).setLimit(128)).build()).readEnhancementGrantChoices
        check(choices.rulesCount == 1 && choices.nextOffset == choices.totalChoices)
        val rule = choices.rulesList.single(); check(rule.kind.equals("MATCH", true) && rule.originalAdapter == "Review" && rule.adapterIsGroup && rule.descriptorKnown && !rule.disabled)
        val review = wire.read("actual158", ExecuteRequest.newBuilder().setPreviewEnhancementGrant(PreviewEnhancementGrantRequest.newBuilder()
            .setProfileId(profile).setExpectedStateVersion(choices.sourceStateVersion).setExpectedConfigurationRevision(config.configurationRevision)
            .setCatalogIdentitySha256(choices.catalogIdentitySha256).setRule(EnhancementGrantRuleReference.newBuilder().setBindingOrdinal(rule.bindingOrdinal))
            .setPermissions(EnhancementGrantPermissionIntent.newBuilder().setWithinOriginalGroup(true).setProxyToDirect(true).setDirectToProxy(false)
                .setActiveProbe(false).setHedge(false))).build()).previewEnhancementGrant.review
        check(review.scope.hasRule() && review.scope.rule.ruleFingerprint == rule.ruleFingerprint && review.permissions.otherGroupsCount == 0)
        val result = wire.mutate("actual159", ExecuteRequest.newBuilder().setConfirmEnhancementGrant(ConfirmEnhancementGrantRequest.newBuilder()
            .setProfileId(profile).setReviewId(review.reviewId).setReviewSha256(review.reviewSha256)
            .setExpectedCollectionRevision(review.collectionRevision).setExpectedSlotRevision(review.slotRevision)).build(), Operation.OPERATION_CONFIRM_ENHANCEMENT_GRANT).confirmEnhancementGrant
        val slot = grants.readGrants(profile).slotsList.single()
        check(slot.record.recordId == result.result.recordId && slot.record.origin == "explicit_review_confirm" && slot.desiredState == "active")
        val installed = shared.awaitGrantInstalled(host, network, source, absoluteDeadline = deadline)
        report.put("grant_slot_base64", Shared.encoded(slot.toByteArray())).put("review_base64", Shared.encoded(review.toByteArray()))
            .put("choices_base64", Shared.encoded(choices.toByteArray())).put("installed_scoped_base64", Shared.encoded(installed.toByteArray()))
        return Confirmed(slot, choices, review, rule, config)
    }

    private fun unchanged(host: ProductionControlV1ConnectedTestClient, runtime: TypedRuntimeTestClient, profile: String,
        original: TunnelStatusResponse, source: RouteAuthoritySource, network: AndroidRoutingNetworkContext, revision: String) {
        val current = host.tunnelStatus()
        check(current.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING && current.lifecycle.profileId == profile &&
            current.lifecycle.session.session == original.lifecycle.session.session && current.lifecycle.artifactApply.appliedArtifact == original.lifecycle.artifactApply.appliedArtifact &&
            current.runtime.monitor.routeAuthoritySource == source && AndroidRoutingNetworkContextAuthority.snapshot() == network &&
            runtime.runtimeConfig(profile).configurationRevision == revision)
    }

    private fun baselineRule(source: RouteAuthoritySource, report: JSONObject): JSONObject {
        val owner = Mihomo.routeAuthorityOwnerJSON()
        val ownerFields = JSONObject(owner)
        check(ownerFields.getString("owner_epoch") == source.ownerEpoch && ownerFields.getString("artifact_sha256") == source.artifactSha256)
        val raw = Mihomo.beginRouteAuthorityCatalogReadJSON(); check(raw.toByteArray().size <= 65536)
        val header = JSONObject(raw)
        check(header.getBoolean("complete") && header.getString("loaded_artifact_sha256") == source.artifactSha256 &&
            header.getString("native_runtime_token") == ownerFields.getString("native_runtime_token"))
        val rows = mutableListOf<JSONObject>()
        for (page in header.getJSONArray("pages").objects()) {
            val bytes = Mihomo.readRouteAuthorityCatalogPageJSON(header.getString("capture_id"), page.getInt("offset")).toByteArray()
            check(bytes.size == page.getInt("size_bytes") && "sha256:"+Shared.sha256(bytes) == page.getString("sha256"))
            rows += JSONObject(bytes.toString(Charsets.UTF_8)).getJSONArray("rows").objects()
        }
        check(rows.size == 1 && rows.single().getString("rule_kind").equals("MATCH", true) && rows.single().getString("original_adapter") == "Review")
        check(Mihomo.validateRouteAuthorityCatalogReadJSON(header.getString("capture_id")) == raw && Mihomo.routeAuthorityOwnerJSON() == owner)
        report.put("baseline_original_native_catalog_base64", Shared.encoded(raw.toByteArray()))
            .put("baseline_original_native_rule", rows.single())
        val native = header.getJSONObject("source")
        return JSONObject().put("fingerprint", rows.single().getString("rule_fingerprint")).put("native_epoch", native.getLong("native_epoch"))
            .put("rule_revision", native.getString("rule_revision")).put("proxy_revision", native.getString("proxy_revision"))
    }

    private fun flow(row: JSONObject, target: AndroidScopedAuthorityFair20Fixture.Target, source: RouteAuthoritySource, rule: JSONObject, deadline: Long, directIPv4: String): JSONObject {
        do {
            val raw = Mihomo.connectionsJSON(); check(raw.toByteArray().size <= 2*1024*1024)
            val values = JSONObject(raw).optJSONArray("connections") ?: JSONArray()
            val found = values.objects().filter { it.getJSONObject("metadata").let { m -> m.optInt("sourcePort") == row.getInt("application_local_port") &&
                m.optInt("destinationPort") == target.uri.port && fair20NativeObservedHost(m) == target.uri.host && m.optString("network") == "tcp" && m.optString("type").equals("Tun", true) } }
            check(found.size <= 1)
            if (found.size == 1) {
                val value = found.single(); val metadata = value.getJSONObject("metadata")
                check(metadata.getString("routeOriginalAdapter") == "Review" && metadata.getString("routeResolutionMode") == "rule" &&
                    metadata.getString("routeResolutionKind") == "profile_fallback" && metadata.getBoolean("routeRuleIndexKnown") &&
                    metadata.getString("routeRuleFingerprint") == rule.getString("fingerprint") && metadata.getLong("routeAuthorityEpoch") == rule.getLong("native_epoch") &&
                    metadata.getString("routeAuthorityRuleRevision") == rule.getString("rule_revision") &&
                    metadata.getString("routeAuthorityProxyRevision") == rule.getString("proxy_revision"))
                check(metadata.getString("routeTargetOriginalIP") == directIPv4 && !metadata.optBoolean("routeTargetDestinationIsFakeIP"))
                if (rule.has("rule_space")) {
                    // This generated fixture contains exactly one main MATCH.
                    // A general binding ordinal is not a native rule index.
                    check(rule.getLong("binding_ordinal") == 0L && metadata.getString("routeRuleSpace") == rule.getString("rule_space") &&
                        metadata.optInt("routeRuleIndex") == 0)
                }
                val ownerRaw = Mihomo.routeAuthorityOwnerJSON(); check(ownerRaw.toByteArray().size <= 65536)
                val owner = JSONObject(ownerRaw)
                check(owner.getString("owner_epoch") == source.ownerEpoch && owner.getString("artifact_sha256") == source.artifactSha256)
                check(java.time.Instant.parse(value.getString("start")).toEpochMilli() in row.getLong("started_unix_ms")-250..System.currentTimeMillis())
                return JSONObject().put("connection", value).put("actual_native_owner", owner).put("owner_source_base64", Shared.encoded(source.toByteArray()))
                    .put("correlation", "actual_application_source_port_target_and_same_live_TUN_window_not_attempt_ID_equivalence")
            }
            SystemClock.sleep(10)
        } while (SystemClock.elapsedRealtime() < deadline)
        error("actual TUN flow missing within original request deadline")
    }

    private fun learning(grants: EnhancementGrantLifecycleConnectedTestClient, host: ProductionControlV1ConnectedTestClient, profile: String, target: RuntimeTargetIdentity,
        row: JSONObject, confirmed: Confirmed, source: RouteAuthoritySource, network: AndroidRoutingNetworkContext, dns: AndroidDNSCaptureSource,
        armDeadline: Long, old: Set<String>, report: JSONObject, file: File,
        otherEntries: Map<String, RuntimeEnhancementTargetCacheEntry>): Pair<JSONObject, Set<String>> {
        val slot = confirmed.slot
        val until = minOf(armDeadline, SystemClock.elapsedRealtime()+8_000)
        var collectionRevision: String? = null
        fun inPhase() = check(SystemClock.elapsedRealtime() < until && !Thread.currentThread().isInterrupted) {
            "original learning observation budget exhausted; no late page credit"
        }
        fun authority(label: String): Pair<TunnelStatusResponse, ReadEnhancementGrantsResponse> {
            inPhase()
            val status = host.tunnelStatus()
            inPhase()
            val records = grants.readGrants(profile)
            inPhase()
            if (!report.has("learning_authority_observations")) report.put("learning_authority_observations", JSONArray())
            report.getJSONArray("learning_authority_observations").put(JSONObject().put("label", label)
                .put("host_response_base64", Shared.encoded(status.toByteArray())).put("grants_response_base64", Shared.encoded(records.toByteArray())))
            Shared.checkpoint(file, report, "original_${label}_learning_authority_retained")
            inPhase()
            val monitor = status.runtime.monitor
            check(status.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING && status.lifecycle.profileId == profile &&
                status.runtime.hostRuntimeActive && status.runtime.ingressActive && status.runtime.controlEndpointActive &&
                monitor.hasRouteAuthoritySource() && monitor.routeAuthoritySource == source && monitor.hasScopedEnhancement())
            val live = monitor.scopedEnhancement
            check(live.hasInstalled() && live.installed && live.hasCurrent() && live.current && live.scopeCount.toLong() == 1L &&
                live.ownerEpoch == source.ownerEpoch && live.loadedArtifactSha256 == source.artifactSha256 &&
                live.androidNetworkGeneration == network.androidNetworkGeneration && live.networkGeneration == network.revision &&
                live.dnsEpoch == network.dnsEpoch && live.routeEpoch == network.routeEpoch && live.validUntilUnixMs > System.currentTimeMillis())
            check(records.profileId == profile && records.configurationRevision == confirmed.config.configurationRevision &&
                records.collectionRevision.isNotBlank() && records.slotsCount == 1 && records.slotsList.single() == slot && slot.desiredState == "active")
            collectionRevision?.let { check(records.collectionRevision == it) }
            collectionRevision = records.collectionRevision
            return status to records
        }
        fun unchangedAuthority(before: Pair<TunnelStatusResponse, ReadEnhancementGrantsResponse>, after: Pair<TunnelStatusResponse, ReadEnhancementGrantsResponse>) {
            check(before.first.lifecycle.session == after.first.lifecycle.session && before.first.lifecycle.artifactApply == after.first.lifecycle.artifactApply &&
                before.first.runtime.monitor.scopedEnhancement == after.first.runtime.monitor.scopedEnhancement &&
                before.second.collectionRevision == after.second.collectionRevision && before.second.slotsList == after.second.slotsList)
            inPhase()
        }
        fun otherTargetsUnchanged() {
            for ((otherName, other) in otherEntries) {
                while (true) {
                    val before = authority("before_other_OP162_$otherName")
                    inPhase()
                    val snapshot = grants.readTargetCache(RuntimeEnhancementTargetCachePageFirst.newBuilder()
                        .setProfileId(profile).setTarget(other.target).setPageSize(2).build(),
                        onPage = { page -> report.getJSONArray("cache_page_exchanges").put(JSONObject()
                            .put("other_target", otherName).put("request_base64", Shared.encoded(page.request.toByteArray()))
                            .put("response_base64", Shared.encoded(page.response.toByteArray()))); Shared.checkpoint(file, report, "original_other_OP162_page_retained") })
                    inPhase()
                    val retained = snapshot.entries.single()
                    check(retained.target == other.target && shared.sourceIdentityMatches(retained, slot, confirmed.review, confirmed.choices,
                        confirmed.rule, source, confirmed.config, dns, before.first.runtime.monitor.scopedEnhancement, expectedOriginalAdapter = "Review"))
                    val ready = fair20LearningPageCurrentness(retained, System.currentTimeMillis())
                    unchangedAuthority(before, authority("after_other_OP162_$otherName"))
                    if (ready) {
                        // Only the read-time currentness observation timestamp may move.
                        fun facts(value: RuntimeEnhancementTargetCacheEntry) = value.toBuilder().setTransfer(value.transfer.toBuilder()
                            .setCurrent(value.transfer.current.toBuilder().clearObservedAtUnixMs())).build()
                        check(facts(retained) == facts(other)) { "another target changed stored paths, counters, priors, deadlines or transfer facts" }
                        inPhase()
                        break
                    }
                    SystemClock.sleep(50)
                }
            }
        }
        do {
            val before = authority("before_OP162")
            val live = before.first.runtime.monitor.scopedEnhancement
            inPhase()
            val snapshot = grants.readTargetCache(RuntimeEnhancementTargetCachePageFirst.newBuilder().setProfileId(profile).setTarget(target).setPageSize(2).build(),
                onPage = { page -> report.getJSONArray("cache_page_exchanges").put(JSONObject().put("request_base64", Shared.encoded(page.request.toByteArray()))
                    .put("response_base64", Shared.encoded(page.response.toByteArray()))); Shared.checkpoint(file, report, "original_OP162_page_retained") })
            inPhase()
            val entries = snapshot.entries
            check(entries.size <= 1 && entries.all { it.target == target })
            val ready = entries.map { entry ->
                check(shared.sourceIdentityMatches(entry, slot, confirmed.review, confirmed.choices, confirmed.rule,
                    source, confirmed.config, dns, live, expectedOriginalAdapter = "Review"))
                fair20LearningPageCurrentness(entry, System.currentTimeMillis())
            }
            val after = authority("after_OP162")
            unchangedAuthority(before, after)
            if (entries.isNotEmpty() && ready.single()) {
                val entry = entries.single()
                val attempts = entry.transfer.adoptionsList.filter { it.attemptId !in old &&
                    it.observedAtUnixMs in row.getLong("started_unix_ms")-250..row.getLong("ended_unix_ms")+2_000 }
                val closed = attempts.filter { it.stage == "transport_closed" && it.attemptId !in old }
                if (closed.size == 1) {
                    val success = closed.single(); val expected = if (row.getJSONObject("cell").getString("target") == "A") "DIRECT" else "controlled-proxy"
                    check(expected in success.adapterChainList && success.selection.selectedCandidateIdentity.isNotEmpty() &&
                        success.selection.trialIdentitySha256.isEmpty() && success.selection.comparisonIdentitySha256.isEmpty() &&
                        success.uploadBytes > 0 && success.downloadBytes >= row.getInt("body_bytes"))
                    val failed = attempts.filter { it.stage == "adapter_error" }.map { it.attemptId }.toSet()
                    if (row.getJSONObject("cell").getString("target") == "B") check(failed.isEmpty())
                    val cell = row.getJSONObject("cell")
                    if (cell.getString("phase") == "warm") {
                        check(success.selection.actualAttemptLane == "rank_selected" && success.selection.selectedCandidateIdentity == success.candidateIdentity)
                        if (cell.getString("target") == "A") check(success.selection.rankBasis != "original_rule_preferred" && failed.isEmpty())
                    } else if (cell.getString("target") == "A") check(failed.size == 1 && success.selection.actualAttemptLane == "ordered_prebusiness_fallback")
                    val result = JSONObject().put("entry_base64", Shared.encoded(entry.toByteArray())).put("failed_attempts", failed.size)
                        .put("terminal_attempt_id", success.attemptId).put("actual_attempt_lane", success.selection.actualAttemptLane)
                        .put("rank_basis", success.selection.rankBasis).put("entry_valid_until_unix_ms", entry.validUntilUnixMs)
                    val ids = entry.transfer.adoptionsList.map { it.attemptId }.toSet()
                    otherTargetsUnchanged()
                    check(fair20LearningPageCurrentness(entry, System.currentTimeMillis()))
                    inPhase()
                    return result to ids
                }
            }
            SystemClock.sleep(50)
        } while (SystemClock.elapsedRealtime() < until)
        error("original current-scope terminal adoption missing; no manufactured learning or repeated business")
    }

    private fun cost() = JSONObject().put("process_cpu_ms", Process.getElapsedCpuTime()).put("pss_kib", Debug.getPss())
        .put("native_heap_bytes", Debug.getNativeHeapAllocatedSize()).put("fd_count", File("/proc/self/fd").list()?.size ?: -1)
        .put("thread_count", Thread.getAllStackTraces().size).put("debug_build", true).put("energy_measured", false)

    private fun write(file: File, value: JSONObject, maximum: Int) {
        val bytes = value.toString(2).toByteArray(); check(bytes.size <= maximum)
        val atomic = AtomicFile(file); val stream = atomic.startWrite()
        try { stream.write(bytes); atomic.finishWrite(stream) } catch (error: Throwable) { atomic.failWrite(stream); throw error }
        Os.chmod(file.absolutePath, 0b110000000)
    }
}
