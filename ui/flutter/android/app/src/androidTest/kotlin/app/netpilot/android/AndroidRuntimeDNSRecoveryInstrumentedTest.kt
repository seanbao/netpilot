package app.netpilot.android

import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import android.net.VpnService
import android.os.SystemClock
import android.util.Base64
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import app.netpilot.android.AndroidScopedPublicLearningInstrumentedTest.Companion as Shared
import app.netpilot.contract.v1.*
import java.io.File
import java.nio.file.Files
import java.nio.file.LinkOption
import java.nio.file.StandardOpenOption
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assume.assumeTrue
import org.junit.Test
import org.junit.runner.RunWith

/** One explicit physical DNS-cache recovery journey. Ordinary Flutter alone owns Begin. */
@RunWith(AndroidJUnit4::class)
class AndroidRuntimeDNSRecoveryInstrumentedTest {
    private val shared = AndroidScopedPublicLearningInstrumentedTest()

    @Test fun realFailureThenOrdinaryUiRecoveryAllowsNewCompleteRequest() {
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val args = InstrumentationRegistry.getArguments()
        assumeTrue("one exact prepared-peer DNS recovery fixture only", args.getString("netpilotDNSRecoveryPhysical") == "true")
        val began = SystemClock.elapsedRealtime()
        val entryDeadline = began + 300_000L
        val businessDeadline = began + 210_000L // Original remaining90s is cleanup only.
        val context = instrumentation.targetContext
        val run = Shared.runID(args)
        val mainSHA = Shared.fileSHA256(File(context.applicationInfo.sourceDir))
        val testSHA = Shared.fileSHA256(File(instrumentation.context.applicationInfo.sourceDir))
        check(mainSHA == args.getString("netpilotExpectedAppSHA256") && testSHA == args.getString("netpilotExpectedTestSHA256"))
        val origin = checkNotNull(AndroidScopedControlledOrigin.load(context, args, run, "P09_DNS_RECOVERY_TEST_ONLY"))
        val endpoint = origin.endpoint("alpha")
        check(origin.peer.dns.first == origin.peer.directIPv4)
        check(VpnService.prepare(context) == null)
        val file = Shared.checkpointFile(context, run)
        check(!Shared.checkpointExists(file)) { "fresh run only; exact recovery must not replay the business journey" }
        val uiDirectory = File(context.filesDir, "targetlab/$run")
        check(uiDirectory.mkdirs() || uiDirectory.isDirectory)
        check(uiDirectory.canonicalFile == File(context.filesDir.canonicalFile, "targetlab/$run") && !Files.isSymbolicLink(uiDirectory.toPath()))
        val ready = File(uiDirectory, "dns-ui-ready")
        val peerReady = File(uiDirectory, "dns-peer-ready")
        val uiDone = File(uiDirectory, "dns-ui-done")
        for (ack in listOf(ready, peerReady, uiDone)) check(!Files.exists(ack.toPath(), LinkOption.NOFOLLOW_LINKS))
        NetpilotRuntime.setup(context)
        val host = ProductionControlV1ConnectedTestClient(context)
        val core = CoreControlV1ConnectedTestClient(context)
        val runtime = TypedRuntimeTestClient(context)
        val grants = EnhancementGrantLifecycleConnectedTestClient(context)
        val manager = checkNotNull(context.getSystemService(ConnectivityManager::class.java))
        check(manager.boundNetworkForProcess == null)
        val underlay = checkNotNull(manager.activeNetwork)
        check(checkNotNull(manager.getNetworkCapabilities(underlay)).let {
            it.hasCapability(NetworkCapabilities.NET_CAPABILITY_VALIDATED) && !it.hasTransport(NetworkCapabilities.TRANSPORT_VPN)
        })
        shared.stopped(host, requireResources = true, absoluteDeadline = businessDeadline)
        val originals = shared.catalog(core)
        check(originals.profilesList.sortedWith(compareByDescending<ProfileSummary> { it.updatedUnixSeconds }.thenBy { it.id }).first().id == originals.activeProfileId)
        val preferences = host.uiPreferences()
        val report = JSONObject().put("schema_version", 1).put("run_id", run).put("purpose", "P09_DNS_RECOVERY_TEST_ONLY")
            .put("schema_fingerprint", SchemaMetadata.SCHEMA_FINGERPRINT).put("main_apk_sha256", mainSHA).put("test_apk_sha256", testSHA)
            .put("manifest_sha256", origin.peer.manifestSHA256).put("controlled_origin", origin.facts())
            .put("android_process_pid", android.os.Process.myPid()).put("android_uid", android.os.Process.myUid())
            .put("original_active_profile_id", originals.activeProfileId).put("original_was_running", false)
            .put("original_preferences_sha256", Shared.preferenceHash(preferences))
            .put("original_profiles", shared.protectedProfiles(host, core, runtime, grants, originals)).put("original_documents", shared.documents(context))
            .put("entry_budget_ms", 300_000).put("entry_absolute_deadline_elapsed_ms", entryDeadline)
            .put("business_absolute_deadline_elapsed_ms", businessDeadline).put("cleanup_reserve_ms", 90_000)
            .put("cleanup", "pending").put("experiment_passed", false).put("P09_accepted", false).put("whole_goal_accepted", false)
            .put("exchanges", JSONArray()).put("cache_page_exchanges", JSONArray()).put("public_requests", JSONArray())
            .put("backend_dns_begin_calls", 0).put("client_retries", 0).put("active_probes", 0).put("enhancement_grants_created", 0)
            .put("ui_completion_is_external_only", true).put("peer_DNS_packet_count_available", false)
        Shared.checkpoint(file, report, "p09_dns_original_state_captured_before_mutation")
        val wire = AndroidScopedPublicLearningInstrumentedTest.Wire(context, file, report, absoluteDeadline = businessDeadline, dnsOperations = true)
        var failure: Throwable? = null
        try {
            origin.requireCurrent()
            // Same existing controlled resolver and original Fake-IP flow; no hosts override,
            // selected proxy, calibration request or resolver endpoint change after failure.
            val prefix = shared.fixtureYAML(run, origin.peer.proxy.second, origin.peer.directIPv4, origin, endpoint.host).substringBefore("proxies:\n")
            val yaml = prefix + "proxies: []\nrules:\n  - DOMAIN,${endpoint.host},DIRECT\n  - MATCH,REJECT\n"
            check(!yaml.contains("hosts:") && yaml.contains("nameserver: [udp://${origin.peer.dns.first}:${origin.peer.dns.second}]"))
            report.put("fixture_source_name", "p09-dns-$run.yaml").put("fixture_content_sha256", "sha256:" + Shared.sha256(yaml.toByteArray()))
            val fixture = wire.saveFixture(report.getString("fixture_source_name"), yaml)
            report.put("fixture_profile_id", fixture)
            check(!report.getJSONObject("original_profiles").has(fixture))
            val ownScope = AppVpnScope.newBuilder().setMode(AppVpnScopeMode.APP_VPN_SCOPE_MODE_INCLUDE).addPackageNames(context.packageName).build()
            wire.mutate("p09_only_main_uid", ExecuteRequest.newBuilder().setUpdateAppVpnScope(UpdateAppVpnScopeRequest.newBuilder()
                .setProfileId(fixture).setScope(ownScope).setExpectedConfigurationRevision(host.appVpnScope(fixture).configurationRevision)).build(), Operation.OPERATION_UPDATE_APP_VPN_SCOPE)
            check(host.appVpnScope(fixture).scope == ownScope && grants.readGrants(fixture).slotsCount == 0)
            wire.start(fixture, preferences.smartRouting)
            val running = shared.running(host, fixture, businessDeadline)
            val session = running.lifecycle.session.session
            val artifact = running.lifecycle.artifactApply.appliedArtifact
            val network = checkNotNull(AndroidRoutingNetworkContextAuthority.snapshot())
            val source = shared.awaitSource(host, fixture, artifact.configSha256, businessDeadline)
            val config = runtime.runtimeConfig(fixture)
            val dns = checkNotNull(AndroidDNSCaptureStatus.decode(AndroidNativeDNSCapture.status()).source).toProto()
            check(dns.ownerEpoch == source.ownerEpoch && dns.artifactSha256 == source.artifactSha256 &&
                dns.androidNetworkGeneration == network.androidNetworkGeneration && dns.networkGeneration == network.revision && dns.dnsEpoch == network.dnsEpoch)
            report.put("fixture_configuration_revision", config.configurationRevision).put("source_base64", encoded(source.toByteArray()))
                .put("dns_source_base64", encoded(dns.toByteArray())).put("session_base64", encoded(session.toByteArray()))
                .put("artifact_base64", encoded(artifact.toByteArray())).put("network_base64", encoded(network.toProto().toByteArray()))
                .put("dns_target_host", endpoint.host).put("business_target_port", endpoint.port).put("dns_query_type", 1)
                .put("dns_resolver_literal_ip", origin.peer.dns.first).put("dns_resolver_port", origin.peer.dns.second)
            fun sameCapture() {
                check(AndroidDNSCaptureStatus.decode(AndroidNativeDNSCapture.status()).source?.toProto() == dns &&
                    AndroidRoutingNetworkContextAuthority.snapshot() == network)
            }
            fun unchanged() {
                checkTime(businessDeadline); origin.requireCurrent(); sameCapture()
                val status = host.tunnelStatus()
                check(status.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING && status.lifecycle.profileId == fixture &&
                    status.lifecycle.session.session == session && status.lifecycle.artifactApply.appliedArtifact == artifact &&
                    status.runtime.monitor.routeAuthoritySource == source)
                val current = runtime.runtimeConfig(fixture)
                check(current.configurationRevision == config.configurationRevision && current.profileContentSha256 == config.profileContentSha256 &&
                    grants.readGrants(fixture).slotsCount == 0 && Shared.preferenceHash(host.uiPreferences()) == report.getString("original_preferences_sha256"))
            }
            fun rows(): List<RuntimeDNSRetainedRecord> = readRows(wire, fixture, config.configurationRevision)
            report.put("ui_ready_relative_path", "targetlab/$run/dns-ui-ready").put("ui_ready_exact_utf8", "$run:dns-ui-ready")
                .put("peer_ready_relative_path", "targetlab/$run/dns-peer-ready").put("peer_ready_exact_utf8", "$run:dns-peer-ready:${origin.peer.manifestSHA256}")
                .put("ui_ack_relative_path", "targetlab/$run/dns-ui-done").put("ui_ack_exact_utf8", "$run:dns-ui-done")
                .put("ui_preposition_absolute_deadline_elapsed_ms", minOf(businessDeadline - 90_000, SystemClock.elapsedRealtime() + 60_000))
            Shared.checkpoint(file, report, "p09_dns_fixture_ready_for_ui_preposition")
            awaitAck(ready, report.getString("ui_ready_exact_utf8"), report.getLong("ui_preposition_absolute_deadline_elapsed_ms"), ::sameCapture)
            report.put("ui_ready_consumed", true)
            unchanged(); check(businessDeadline - SystemClock.elapsedRealtime() >= 90_000)
            check(rows().none { it.event.host == endpoint.host }) { "fresh target already has DNS evidence; do not manufacture a new failure" }
            Shared.checkpoint(file, report, "p09_dns_UI_ready_before_one_original_ordinary_failure")
            val failed = origin.probe("alpha").request("dns_initial_failure", businessDeadline)
            report.getJSONArray("public_requests").put(scopedPublicResponseJSON(failed))
            Shared.checkpoint(file, report, "p09_dns_original_request_terminal_facts_retained")
            shared.settled(failed)
            check(!failed.success && !failed.tlsIdentityVerified && !failed.httpRequestWriteStarted && !failed.httpRequestSent && !failed.completeResponse)
            unchanged()
            val triggerReadDeadline = minOf(businessDeadline, SystemClock.elapsedRealtime() + 6_000)
            wire.absoluteDeadline = triggerReadDeadline
            var trigger: RuntimeDNSRetainedRecord? = null
            while (trigger == null) {
                checkTime(triggerReadDeadline); sameCapture()
                trigger = rows().filter { row -> eligible(row, fixture, config.configurationRevision, dns, endpoint.host, failed) }
                    .maxByOrNull { it.event.endedUnixNs }
                if (trigger == null) SystemClock.sleep(100)
            }
            val original = checkNotNull(trigger)
            checkTime(triggerReadDeadline)
            wire.absoluteDeadline = businessDeadline
            val event = original.event
            val triggerEnd = event.endedUnixNs / 1_000_000L
            val triggerUntil = triggerEnd + 30_000L
            val mappedNow = SystemClock.elapsedRealtime()
            val triggerDeadline = mappedNow + triggerUntil - System.currentTimeMillis() // Once, never renewed.
            check(triggerDeadline - mappedNow >= 12_000 && businessDeadline - mappedNow >= 40_000) { "original failure leaves insufficient safe UI window" }
            val observationDeadline = minOf(businessDeadline, triggerDeadline + 15_000)
            report.put("dns_trigger_operation_id", event.operationId).put("dns_trigger_record_base64", encoded(original.toByteArray()))
                .put("dns_trigger_ended_unix_ms", triggerEnd).put("dns_trigger_absolute_deadline_unix_ms", triggerUntil)
                .put("dns_trigger_absolute_deadline_elapsed_ms", triggerDeadline).put("recovery_observation_absolute_deadline_elapsed_ms", observationDeadline)
                .put("dns_original_request_failure_proved", true).put("ui_ack_received", false)
            Shared.checkpoint(file, report, "p09_dns_original_failure_waiting_peer")
            awaitAck(peerReady, report.getString("peer_ready_exact_utf8"), triggerDeadline - 8_000, ::sameCapture)
            unchanged(); checkTime(triggerDeadline - 8_000)
            Shared.checkpoint(file, report, "p09_dns_peer_ready_for_ordinary_ui_confirmation")
            awaitAck(uiDone, report.getString("ui_ack_exact_utf8"), observationDeadline, ::sameCapture)
            report.put("ui_ack_received", true) // UI completion only; not a Native success assertion.
            unchanged()
            wire.absoluteDeadline = observationDeadline
            var recovered: RuntimeDNSRetainedRecord? = null
            while (recovered == null) {
                checkTime(observationDeadline); sameCapture()
                val candidates = rows().filter { row -> val e = row.event
                    row.reportScope.profileId == fixture && row.reportScope.configurationRevision == config.configurationRevision &&
                        row.reportScope.currentCaptureSource == dns && e.source == dns && e.phase == "dns_recovery" && e.stage == "completed" &&
                        e.host == endpoint.host && e.queryType == 1 && e.recoveryTriggerOperationId == event.operationId &&
                        e.recoveryCandidateId == "configured_default" && e.recoveryId.isNotEmpty() && e.startedUnixNs >= event.endedUnixNs
                }
                check(candidates.map { it.event.recoveryId }.distinct().size <= 1) { "more than one recovery for original trigger" }
                recovered = candidates.singleOrNull()
                if (recovered == null) SystemClock.sleep(100)
            }
            val recovery = checkNotNull(recovered)
            checkTime(observationDeadline); sameCapture()
            val ticket = RuntimeDNSRecoveryTicket.newBuilder().setSource(recovery.event.source).setRecoveryId(recovery.event.recoveryId).build()
            val receipt = wire.read("p09_original_UI_ticket_query", ExecuteRequest.newBuilder().setRecoverRuntimeDns(
                RecoverRuntimeDNSRequest.newBuilder().setQuery(ticket)).build()).recoverRuntimeDns
            report.put("dns_recovery_record_base64", encoded(recovery.toByteArray())).put("dns_original_ticket_base64", encoded(ticket.toByteArray()))
                .put("dns_recovery_query_receipt_base64", encoded(receipt.toByteArray())).put("dns_cache_applied_is_not_access_recovery", true)
            Shared.checkpoint(file, report, "p09_dns_real_lineage_and_original_ticket_query_retained")
            check(receipt.ticket == ticket && receipt.profileId == fixture && receipt.triggerOperationId == event.operationId &&
                receipt.candidateId == "configured_default" && receipt.disposition == "applied" && receipt.reasonCode == "native_cache_cas" &&
                receipt.cacheApplied && receipt.exchangeAttempts in 1..4 && receipt.startedUnixNs > 0 && receipt.endedUnixNs >= receipt.startedUnixNs)
            check(recovery.event.outcome == "applied" && recovery.event.failureKind == "native_cache_cas" &&
                recovery.event.endedUnixNs >= recovery.event.startedUnixNs && receipt.startedUnixNs <= recovery.event.startedUnixNs &&
                receipt.endedUnixNs <= recovery.event.endedUnixNs)
            checkTime(observationDeadline)
            wire.absoluteDeadline = businessDeadline // Only a new ordinary request uses the original business budget.
            unchanged()
            val full = origin.probe("alpha").request("dns_after_UI_recovery", businessDeadline)
            report.getJSONArray("public_requests").put(scopedPublicResponseJSON(full))
            Shared.checkpoint(file, report, "p09_dns_new_ordinary_complete_request_facts_retained")
            shared.full(full)
            check(full.requestID != failed.requestID && !full.literalIPControl && full.hostname == endpoint.host && full.controlledReceiptVerified == true)
            unchanged()
            val cacheReadDeadline = minOf(businessDeadline, SystemClock.elapsedRealtime() + 6_000)
            wire.absoluteDeadline = cacheReadDeadline
            var postRows = emptyList<RuntimeDNSRetainedRecord>()
            do {
                checkTime(cacheReadDeadline); sameCapture()
                postRows = rows().filter { row -> val e = row.event
                    row.reportScope.profileId == fixture && row.reportScope.configurationRevision == config.configurationRevision &&
                        row.reportScope.currentCaptureSource == dns && e.source == dns && e.host == endpoint.host && e.stage == "completed" &&
                        e.recoveryId.isEmpty() && e.recoveryTriggerOperationId.isEmpty() &&
                        e.startedUnixNs / 1_000_000 >= full.startedUnixMS && e.endedUnixNs / 1_000_000 <= checkNotNull(full.endedUnixMS)
                }
                report.put("post_request_DNS_records_base64", JSONArray(postRows.map { encoded(it.toByteArray()) }))
                    .put("post_request_fresh_cache_fact_count", postRows.count { it.event.cacheState == "fresh" })
                if (postRows.any { it.event.cacheState == "fresh" }) break
                SystemClock.sleep(100)
            } while (SystemClock.elapsedRealtime() < cacheReadDeadline)
            checkTime(cacheReadDeadline)
            check(postRows.any { it.event.cacheState == "fresh" }) { "no actual fresh-cache fact for the new complete ordinary request" }
            report.put("post_request_DNS_records_base64", JSONArray(postRows.map { encoded(it.toByteArray()) }))
                .put("post_request_fresh_cache_fact_count", postRows.count { it.event.cacheState == "fresh" })
                .put("post_request_DNS_record_count_is_not_peer_packet_count", true).put("controlled_server_receipt_join_required", true)
                .put("two_original_client_requests_only", report.getJSONArray("public_requests").length() == 2)
                .put("counterfactual_or_performance_improvement_claimed", false).put("experiment_passed", true)
            Shared.checkpoint(file, report, "p09_dns_backend_slice_passed_pending_independent_UI_and_peer_receipt_join")
        } catch (caught: Throwable) {
            failure = caught; report.put("failure_class", caught.javaClass.simpleName)
            Shared.checkpoint(file, report, "p09_dns_original_failure_retained_no_replay")
            throw caught
        } finally {
            val interrupted = Thread.interrupted()
            try {
                wire.absoluteDeadline = entryDeadline
                report.put("cleanup_interrupt_temporarily_cleared", interrupted)
                val cleanup = runCatching { shared.restore(context, host, core, runtime, grants, wire, file, report, false, awaitFullResources = true) }
                cleanup.exceptionOrNull()?.let { error ->
                    report.put("cleanup", "failed").put("cleanup_failure_class", error.javaClass.simpleName)
                    Shared.checkpoint(file, report, "p09_dns_cleanup_failed_exact_original_run_only")
                    if (failure != null) failure.addSuppressed(error) else throw error
                }
            } finally { if (interrupted) Thread.currentThread().interrupt() }
        }
    }

    private fun readRows(wire: AndroidScopedPublicLearningInstrumentedTest.Wire, profile: String, revision: String): List<RuntimeDNSRetainedRecord> {
        val rows = mutableListOf<RuntimeDNSRetainedRecord>()
        var token: String? = null
        var snapshot: ReadRuntimeDNSEvidenceResponse? = null
        repeat(4) {
            val selector = if (token == null) ReadRuntimeDNSEvidenceRequest.newBuilder().setFirstPage(
                RuntimeDNSEvidenceFirstPage.newBuilder().setProfileId(profile).setPageSize(8)).build()
            else ReadRuntimeDNSEvidenceRequest.newBuilder().setPageToken(token).build()
            val page = wire.read("p09_actual_DNS_read_page", ExecuteRequest.newBuilder().setReadRuntimeDnsEvidence(selector).build()).readRuntimeDnsEvidence
            check(page.profileId == profile && page.configurationRevision == revision && page.historicalScopeOnly && page.offset == rows.size)
            snapshot?.let { first -> check(page.snapshotId == first.snapshotId && page.snapshotUnixMs == first.snapshotUnixMs &&
                page.sourceStateVersion == first.sourceStateVersion && page.totalRetainedRecords == first.totalRetainedRecords) }
            if (snapshot == null) snapshot = page
            rows += page.recordsList
            if (page.complete) return rows
            check(page.nextPageToken.isNotEmpty() && page.nextPageToken != token)
            token = page.nextPageToken
        }
        error("owned DNS evidence exceeded bounded32-row read; no page omission or fresh snapshot substitution")
    }

    private fun eligible(row: RuntimeDNSRetainedRecord, profile: String, revision: String, source: RuntimeDNSCaptureSource,
        host: String, failed: AndroidScopedPublicResponseProbe.Report): Boolean {
        val e = row.event; val now = System.currentTimeMillis(); val ended = e.endedUnixNs / 1_000_000L
        return row.reportScope.profileId == profile && row.reportScope.configurationRevision == revision &&
            row.reportScope.currentCaptureSource == source && e.source == source && e.host == host && e.queryType == 1 &&
            e.phase in setOf("dns_exchange", "pre_match_resolve") && e.stage == "completed" && e.outcome in setOf("failed", "no_address") &&
            e.recoveryId.isEmpty() && e.contextState.isEmpty() && !e.identityOmitted && e.endedUnixNs > 0 && now >= ended && now - ended < 30_000 &&
            e.startedUnixNs / 1_000_000 >= failed.startedUnixMS && ended <= checkNotNull(failed.endedUnixMS)
    }

    private fun awaitAck(file: File, expected: String, deadline: Long, current: () -> Unit) {
        while (!Files.exists(file.toPath(), LinkOption.NOFOLLOW_LINKS)) { checkTime(deadline); current(); SystemClock.sleep(100) }
        checkTime(deadline); current()
        check(!Files.isSymbolicLink(file.toPath()) && Files.isRegularFile(file.toPath(), LinkOption.NOFOLLOW_LINKS))
        val raw = expected.toByteArray(Charsets.UTF_8)
        check(file.length() == raw.size.toLong())
        val observed = ByteArray(raw.size + 1)
        val count = Files.newInputStream(file.toPath(), StandardOpenOption.READ, LinkOption.NOFOLLOW_LINKS).use { input ->
            var size = 0
            while (size < observed.size) { val n = input.read(observed, size, observed.size - size); if (n < 0) break; size += n }
            size
        }
        check(count == raw.size && observed.copyOf(count).contentEquals(raw))
        checkTime(deadline); current(); check(file.delete()); checkTime(deadline)
    }
    private fun checkTime(deadline: Long) = check(SystemClock.elapsedRealtime() < deadline && !Thread.currentThread().isInterrupted) { "original DNS journey deadline exhausted" }
    private fun encoded(raw: ByteArray) = Base64.encodeToString(raw, Base64.NO_WRAP)
}
