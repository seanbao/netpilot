package app.netpilot.android

import android.os.Process
import android.os.SystemClock
import android.util.Base64
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import app.netpilot.contract.v1.*
import io.nekohasekai.mihomo.Mihomo
import java.io.File
import org.json.JSONObject
import org.junit.Assume.assumeTrue
import org.junit.Test
import org.junit.runner.RunWith
import app.netpilot.android.AndroidScopedPublicLearningInstrumentedTest.Companion as Shared

/** Same installed Main and real SIGKILL; fresh native authority may reuse only passive health. */
@RunWith(AndroidJUnit4::class)
class AndroidScopedLearningProcessRestartInstrumentedTest {
    private val shared = AndroidScopedPublicLearningInstrumentedTest()
    private fun bytes(value: String) = Base64.decode(value, Base64.NO_WRAP)

    @Test fun sameValidGrantAutomaticallyWarmsFirstRequestAfterRealDeath() = resumeAfterRealDeath(restorePassiveHealth = true)

    /** Historical no-proof seeds remain cold; this is not the expected fresh-product journey. */
    @Test fun legacyUnprovenHistoryNeedsNewReviewAfterRealDeath() = resumeAfterRealDeath(restorePassiveHealth = false)

    private fun resumeAfterRealDeath(restorePassiveHealth: Boolean) {
        val args = InstrumentationRegistry.getArguments()
        assumeTrue("dedicated exact owned SIGKILL continuation only", args.getString("netpilotScopedLearningProcessRestart") == "true")
        val run = Shared.runID(args)
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val origin = AndroidScopedControlledOrigin.load(context, args, run)
        val targetHost = origin?.endpoint("gamma")?.host ?: Shared.HOST
        val targetPort = origin?.endpoint("gamma")?.port ?: 443
        val file = Shared.checkpointFile(context, run)
        check(file.isFile && file.length() in 1..2_000_000)
        val report = JSONObject(file.readText())
        check(report.optBoolean("restart_passive_health_recovery_required") == restorePassiveHealth) {
            "seed/continuation capability differs; never replay or reinterpret a consumed legacy run"
        }
        check(report.getInt("schema_version") == 1 && report.getString("run_id") == run && report.getBoolean("process_restart") &&
            !report.getBoolean("process_restart_complete") && report.getString("cleanup") == "pending" &&
            report.getString("checkpoint") == "owned_cold_ACK_warm_complete_exact_SIGKILL_requested")
        check(report.has("controlled_origin") == (origin != null))
        origin?.verifyRetainedFacts(report.getJSONObject("controlled_origin"))
        val expectedMain = report.getString("installed_apk_sha256")
        check(expectedMain == args.getString("netpilotExpectedAppSHA256") && expectedMain == Shared.fileSHA256(File(context.applicationInfo.sourceDir)))
        val oldPID = report.getInt("restart_old_pid")
        val oldTicks = report.getLong("restart_old_start_ticks")
        val identity = checkNotNull(NativeRuntimeProcessIdentityReader.read(Process.myPid()))
        check(identity.processName == context.packageName && identity.uid == report.getInt("restart_old_uid") &&
            (identity.pid != oldPID || identity.startTicks != oldTicks))
        check(NativeRuntimeProcessIdentityReader.read(oldPID)?.startTicks != oldTicks)
        check(report.getString("restart_kill_api") == "android.os.Process.sendSignal" && report.getInt("restart_kill_signal") == 9 &&
            !report.getBoolean("restart_package_force_stopped"))
        fun checkpoint(stage: String) = Shared.checkpoint(file, report, stage)
        report.put("restart_new_pid", identity.pid).put("restart_new_start_ticks", identity.startTicks)
            .put("restart_old_identity_absent", true).put("restart_automatic_sticky_recovery_proved", false)
        checkpoint("old_process_identity_absent_new_main_process_verified")
        val originalStarted = report.getLong("scoped_entry_started_elapsed_ms")
        val entryDeadline = report.getLong("scoped_entry_deadline_elapsed_ms")
        val businessDeadline = report.getLong("scoped_business_deadline_elapsed_ms")
        val bootCount = android.provider.Settings.Global.getInt(context.contentResolver, android.provider.Settings.Global.BOOT_COUNT)
        val sameBoot = bootCount >= 0 && bootCount == report.getInt("scoped_budget_boot_count")
        val nowElapsed = SystemClock.elapsedRealtime()
        val killElapsed = report.getLong("restart_kill_requested_elapsed_ms")
        val budgetShapeKnown = report.getLong("scoped_entry_budget_ms") == 480_000L && originalStarted >= 0L &&
            entryDeadline - originalStarted == 480_000L && entryDeadline - businessDeadline == 120_000L &&
            killElapsed >= originalStarted && killElapsed < businessDeadline && nowElapsed >= killElapsed
        report.put("restart_original_budget", JSONObject().put("same_boot", sameBoot).put("current_boot_count", bootCount)
            .put("seed_boot_count", report.getInt("scoped_budget_boot_count")).put("observed_elapsed_ms", nowElapsed)
            .put("original_started_elapsed_ms", originalStarted).put("business_deadline_elapsed_ms", businessDeadline)
            .put("seed_kill_requested_elapsed_ms", killElapsed)
            .put("cleanup_deadline_elapsed_ms", entryDeadline).put("budget_shape_known", budgetShapeKnown)
            .put("new_business_allowed", sameBoot && budgetShapeKnown && nowElapsed >= originalStarted && nowElapsed < businessDeadline))
        checkpoint("restart_original_same_boot_budget_observed_without_extension")
        check(sameBoot && budgetShapeKnown && nowElapsed >= originalStarted && nowElapsed < entryDeadline) {
            "original same-boot cleanup budget unavailable; no new business and exact pending cleanup retained"
        }
        NetpilotRuntime.setup(context)
        val host = ProductionControlV1ConnectedTestClient(context)
        val core = CoreControlV1ConnectedTestClient(context)
        val runtime = TypedRuntimeTestClient(context)
        val grants = EnhancementGrantLifecycleConnectedTestClient(context)
        val wire = AndroidScopedPublicLearningInstrumentedTest.Wire(context, file, report,
            absoluteDeadline = if (nowElapsed < businessDeadline) businessDeadline else entryDeadline)
        val fixture = report.getString("fixture_profile_id")
        val domain = RuntimeTargetIdentity.newBuilder().setKind("domain").setValue(targetHost).setPort(targetPort).setProtocol("tcp").setFamily("any").build()
        val oldSlot = EnhancementGrantSlot.parseFrom(bytes(report.getString("restart_grant_slot_base64")))
        val oldEntry = RuntimeEnhancementTargetCacheEntry.parseFrom(bytes(report.getString("restart_warm_entry_base64")))
        val oldRule = EnhancementGrantRuleChoice.parseFrom(bytes(report.getString("restart_old_rule_base64")))
        val oldSource = RouteAuthoritySource.parseFrom(bytes(report.getString("source_base64")))
        val oldNetwork = RuntimeNetworkContextSnapshot.parseFrom(bytes(report.getString("network_base64")))
        if (restorePassiveHealth) {
            check(Regex("sha256:[0-9a-f]{64}").matches(oldNetwork.stableUnderlaySha256))
            check(report.getString("restart_stable_underlay_sha256") == oldNetwork.stableUnderlaySha256)
        } else check(oldNetwork.stableUnderlaySha256.isEmpty()) { "legacy negative requires missing stable underlay proof" }
        val continuationExchangeStart = report.getJSONArray("exchanges").length()
        var peer: OwnedScopedConnectRejectProxy? = null
        var captureToken: String? = null
        var failure: Throwable? = null
        var currentScopedAuthority: (() -> Unit)? = null
        fun closeCapture() {
            captureToken?.let { token ->
                val value = JSONObject(Mihomo.endRouteSelectionDiagnosticCaptureJSON(token))
                report.put("restart_capture_ended", value)
                check(value.getString("capture_token") == token && value.getBoolean("closed") && value.getBoolean("observer_released") &&
                    value.getBoolean("timer_released") && value.getLong("dropped_count") == 0L)
                captureToken = null
            }
        }
        fun cache(label: String) = grants.readTargetCache(RuntimeEnhancementTargetCachePageFirst.newBuilder()
            .setProfileId(fixture).setTarget(domain).setPageSize(2).build()) { page ->
            report.put("${label}_snapshot_unix_ms", page.page.snapshotUnixMs)
            report.getJSONArray("cache_page_exchanges").put(JSONObject().put("label", label)
                .put("request_base64", Shared.encoded(page.request.toByteArray())).put("response_base64", Shared.encoded(page.response.toByteArray())))
            checkpoint("${label}_original_frozen_page_retained")
        }.entries
        fun retainedInert(label: String) {
            val retained = cache(label).single { it.id == oldEntry.id }
            check(retained.id == oldEntry.id && retained.source == oldEntry.source && retained.recordId == oldEntry.recordId && retained.target == oldEntry.target &&
                retained.observedAtUnixMs == oldEntry.observedAtUnixMs && retained.validUntilUnixMs == oldEntry.validUntilUnixMs &&
                retained.transfer.toBuilder().clearCurrent().build() == oldEntry.transfer.toBuilder().clearCurrent().build())
            // Each path keeps its own original observation deadline. Reduce only
            // at this actual frozen page time; raw history grants no permission.
            val readAt = report.getLong("${label}_snapshot_unix_ms")
            check(readAt > 0 && readAt < oldEntry.validUntilUnixMs)
            shared.sameScopedLearningPathFactsAtRead(report, label, oldEntry, retained, readAt)
            // Unlike public history, these private response/setup inputs never survive raw_load.
            check(retained.setupPriorsList.isEmpty() && retained.responseStartPriorsList.isEmpty())
            check(retained.hasTransfer() && retained.transfer.hasCurrent() && retained.transfer.current.hasPermissionCurrent() &&
                !retained.transfer.current.permissionCurrent && (!retained.transfer.current.hasSourceCurrent() || !retained.transfer.current.sourceCurrent) &&
                (!retained.transfer.current.hasReceiptCustodyCurrent() || !retained.transfer.current.receiptCustodyCurrent) && !retained.transfer.current.hasTrial())
            report.put("${label}_entry_base64", Shared.encoded(retained.toByteArray()))
            checkpoint("${label}_old_raw_retained_without_current_permission")
        }
        try {
            check(SystemClock.elapsedRealtime() < businessDeadline) { "original business budget exhausted; cleanup only" }
            val exact = shared.catalog(core).profilesList.single { it.id == fixture }
            check(!report.getJSONObject("original_profiles").has(fixture) && exact.sourceName == report.getString("fixture_source_name") &&
                exact.contentSha256 == report.getString("fixture_content_sha256"))
            val reopen = runtime.runtimeConfig(fixture)
            check(reopen.configurationRevision == report.getString("fixture_configuration_revision"))
            val savedConsent = grants.readGrants(fixture)
            check(savedConsent.slotsCount == 1 && savedConsent.slotsList.single() == oldSlot)
            report.put("restart_preserved_consent_base64", Shared.encoded(savedConsent.toByteArray()))
            // First OP162 precedes any new choices/catalog admission/review/Confirm.
            retainedInert("restart_before_any_new_authority")
            val lostPeer = OwnedScopedConnectRejectProxy.closeExactInterruptedRun(run)
            check(!lostPeer.getBoolean("known"))
            report.put("restart_old_process_local_peer", lostPeer).put("restart_new_peer_is_old_worker_survival", false)
            val ownedPeer = OwnedScopedConnectRejectProxy.resumeExactRun(run, report.getString("calibrated_public_ipv4"), report.getInt("restart_peer_port"), controlled = origin)
                .also { peer = it }
            check(ownedPeer.port == report.getInt("restart_peer_port"))
            report.put("restart_exact_new_peer", ownedPeer.snapshot())
            checkpoint("same_run_same_127_port_new_fault_worker_not_old_survival")
            val state = host.tunnelStatus()
            if (state.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED) {
                origin?.requireCurrent(); wire.start(fixture, host.uiPreferences().smartRouting)
            }
            else check(state.lifecycle.profileId == fixture) { "cannot take over unrelated or unknown user session" }
            val running = shared.running(host, fixture, businessDeadline)
            val network = checkNotNull(AndroidRoutingNetworkContextAuthority.snapshot())
            val source = shared.awaitSource(host, fixture, running.lifecycle.artifactApply.appliedArtifact.configSha256, businessDeadline)
            val dns = checkNotNull(AndroidDNSCaptureStatus.decode(AndroidNativeDNSCapture.status()).source)
            val config = runtime.runtimeConfig(fixture)
            report.put("restart_new_source_base64", Shared.encoded(source.toByteArray()))
                .put("restart_new_artifact_base64", Shared.encoded(running.lifecycle.artifactApply.appliedArtifact.toByteArray()))
                .put("restart_new_session_base64", Shared.encoded(running.lifecycle.session.session.toByteArray()))
                .put("restart_new_configuration_revision", config.configurationRevision)
                .put("restart_runtime_artifact_equal_to_old", source.artifactSha256 == oldSource.artifactSha256)
            checkpoint("actual_new_runtime_source_and_artifact_retained_before_identity_checks")
            check(source.ownerEpoch != oldSource.ownerEpoch) { "new process reused old runtime owner" }
            // New sessions rotate controller credentials in the real Core-issued compiled
            // artifact. Preserve original YAML/config identity, not an old runtime artifact.
            val currentArtifact = running.lifecycle.artifactApply.appliedArtifact
            check(source.artifactSha256 == "sha256:${currentArtifact.configSha256}" && dns.ownerEpoch == source.ownerEpoch &&
                dns.artifactSHA256 == source.artifactSha256) { "new native/DNS source differs from actual applied artifact" }
            check(config.configurationRevision == report.getString("fixture_configuration_revision")) { "editable configuration changed after new Start" }
            if (restorePassiveHealth) {
                check(network.stableUnderlaySHA256 == oldNetwork.stableUnderlaySha256) { "actual underlay changed or is unknown; no automatic warm recovery proof" }
                report.put("restart_current_network_base64", Shared.encoded(network.toProto().toByteArray()))
                    .put("restart_same_stable_underlay_proved", true)
                checkpoint("new_current_native_source_and_same_underlay_proof_observed")
            }
            val liveSession = checkNotNull(AndroidNetpilotPlatformStateProcessRuntime.acquiredOrNull()).repository.snapshotAuthority().tunnelSession
            check(liveSession != null && liveSession.profileID == fixture && liveSession.ref.token == running.lifecycle.session.session.ref.opaqueId &&
                liveSession.ref.generation == running.lifecycle.session.session.ref.generation &&
                Shared.sha256(checkNotNull(liveSession.config).toByteArray()) == currentArtifact.configSha256)
            check(AndroidVpnProcessController.dataPlaneEvidenceBundle()?.resources?.declaredOwner?.artifact?.configSHA256 == currentArtifact.configSha256)
            fun unchanged(readDeadline: Long = businessDeadline) {
                val until = minOf(readDeadline, businessDeadline)
                check(SystemClock.elapsedRealtime() < until)
                origin?.requireCurrent()
                val current = host.tunnelStatus()
                check(current.lifecycle.session.session == running.lifecycle.session.session &&
                    current.lifecycle.artifactApply.appliedArtifact == running.lifecycle.artifactApply.appliedArtifact &&
                    current.lifecycle.profileId == fixture && current.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING &&
                    AndroidRoutingNetworkContextAuthority.snapshot() == network &&
                    shared.awaitSource(host, fixture, running.lifecycle.artifactApply.appliedArtifact.configSha256, until) == source &&
                    AndroidDNSCaptureStatus.decode(AndroidNativeDNSCapture.status()).source == dns)
                check(SystemClock.elapsedRealtime() < until)
                currentScopedAuthority?.invoke()
            }
            val probe = origin?.probe("gamma") ?: AndroidScopedPublicResponseProbe(report.getString("calibrated_body_sha256"))
            fun request(label: String, expectedConnects: Int?, rule: EnhancementGrantRuleChoice): AndroidScopedPublicResponseProbe.Report {
                unchanged()
                val before = ownedPeer.settledSnapshot()
                val result = probe.request(label, onTLSVerified = if (expectedConnects != null) ({ row: AndroidScopedPublicResponseProbe.Report ->
                    report.getJSONArray("native_flows").put(shared.captureFlow(row, rule, source, absoluteDeadline = businessDeadline))
                }) else null, absoluteDeadline = businessDeadline)
                val after = ownedPeer.settledSnapshot()
                report.getJSONArray("public_requests").put(scopedPublicResponseJSON(result).put("proxy_before", before).put("proxy_after", after))
                checkpoint("${label}_real_request_and_exact_peer_receipts_retained")
                shared.settled(result); unchanged()
                val first = before.getInt("accepted_connections"); val last = after.getInt("accepted_connections")
                if (expectedConnects == null) check(last > first) else check(last - first == expectedConnects)
                for (i in first until last) after.getJSONArray("connections").getJSONObject(i).let {
                    check(it.getBoolean("approved_run_header") && it.getBoolean("approved_authority") && it.getBoolean("socket_closed") &&
                        it.getBoolean("response_written") && it.getInt("response_status") == 502 && it.getString("authority") == "${targetHost}:$targetPort" &&
                        it.getInt("upstream_connections") == 0 && it.getInt("business_forwarded_bytes") == 0 &&
                        it.getLong("started_unix_ms") in result.startedUnixMS - 250..checkNotNull(result.endedUnixMS) + 250)
                }
                return result
            }
            if (restorePassiveHealth) {
                val recovered = verifyAutomaticPassiveRecovery(file, report, wire, host, runtime, grants, ownedPeer, probe,
                    businessDeadline, phase = "real_process_restart", requireRawReopen = true, guard = { origin?.requireCurrent() })
                report.put("restart_automatic_first_new_entry_base64", Shared.encoded(recovered.toByteArray()))
                    .put("process_restart_complete", true).put("experiment_passed", true).put("P08_accepted", false)
                checkpoint("true_death_same_consent_fresh_native_same_underlay_first_warm_full_response_no_confirm")
                return
            }
            val inert = request("restart_old_learning_inert_original_NODE", null, oldRule)
            check(!inert.success && !inert.tlsIdentityVerified && !inert.httpRequestWriteStarted && !inert.httpRequestSent && !inert.completeResponse)
            shared.readRawMatch(wire, file, report, fixture, domain, network, source, config.configurationRevision, oldRule, inert,
                absoluteDeadline = businessDeadline)
            retainedInert("restart_after_original_failure_before_new_review")
            report.put("restart_old_learning_execution_inert", true)
            checkpoint("old_raw_and_consent_cannot_supply_current_execution")
            // Fresh public choices/review/explicit Confirm are separate NEW authority, not recovery of old RAM custody.
            // Freeze one read-only window inside the original seed business budget.
            // Existing Wire owns the same-source/generation-only 4-read-pair policy;
            // neither Confirm nor any business request enters that bounded reread.
            val reviewDeadline = minOf(businessDeadline, SystemClock.elapsedRealtime() + 8_000L)
            val (choices, review) = wire.readRuleReviewWithConflicts(
                "restart_NEW_choices", "restart_NEW_review", reviewDeadline, oldRule,
                EnhancementGrantPermissionIntent.newBuilder().setProxyToDirect(true).setDirectToProxy(false).setWithinOriginalGroup(false)
                    .setActiveProbe(false).setHedge(false).build(), { unchanged(reviewDeadline) }) {
                val freshConfig = runtime.runtimeConfig(fixture, absoluteDeadline = reviewDeadline)
                check(freshConfig.configurationRevision == config.configurationRevision)
                ReadEnhancementGrantChoicesRequest.newBuilder().setProfileId(fixture).setExpectedStateVersion(freshConfig.stateVersion)
                    .setExpectedConfigurationRevision(config.configurationRevision).setExpectedArtifactSha256(source.artifactSha256)
                    .setExpectedOwnerEpoch(source.ownerEpoch).setKind(EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_RULE).setLimit(32).build()
            }
            check(choices.nextOffset == choices.totalChoices)
            val rule = choices.rulesList.single { it.kind.equals("DOMAIN", true) && it.value == targetHost }
            check(rule.descriptorKnown && !rule.disabled && rule.ruleFingerprint == oldRule.ruleFingerprint && rule.originalAdapter == Shared.NODE)
            shared.permissions(review.permissions)
            val confirmed = wire.mutate("restart_NEW_explicit_confirm", ExecuteRequest.newBuilder().setConfirmEnhancementGrant(ConfirmEnhancementGrantRequest.newBuilder()
                .setProfileId(fixture).setReviewId(review.reviewId).setReviewSha256(review.reviewSha256).setExpectedCollectionRevision(review.collectionRevision)
                .setExpectedSlotRevision(review.slotRevision)).build(), Operation.OPERATION_CONFIRM_ENHANCEMENT_GRANT).confirmEnhancementGrant
            val slot = grants.readGrants(fixture).slotsList.single { it.record.recordId == confirmed.result.recordId }
            check(slot.record.recordId != oldSlot.record.recordId && slot.record.revision > oldSlot.record.revision &&
                slot.record.permissions == oldSlot.record.permissions && slot.record.reviewSha256 == review.reviewSha256)
            val status = shared.awaitGrantInstalled(host, network, source, absoluteDeadline = businessDeadline,
                failureCheckpoint = shared.grantInstallFailureCheckpoint(file, report, "restart_new_initial"))
            val newGrants = grants.readGrants(fixture)
            var latestInstalled = status
            currentScopedAuthority = {
                latestInstalled = shared.sameScopedAuthority(latestInstalled,
                    shared.awaitGrantInstalled(host, network, source, absoluteDeadline = businessDeadline,
                        failureCheckpoint = shared.grantInstallFailureCheckpoint(file, report, "restart_new_current")))
                val currentGrants = grants.readGrants(fixture)
                check(currentGrants.slotsList == newGrants.slotsList && currentGrants.collectionRevision == newGrants.collectionRevision)
            }
            report.put("restart_new_review_base64", Shared.encoded(review.toByteArray())).put("restart_new_slot_base64", Shared.encoded(slot.toByteArray()))
            checkpoint("new_explicit_authority_installed_without_old_custody_revival")
            fun learned(label: String, row: AndroidScopedPublicResponseProbe.Report, cold: Boolean, oldIDs: Set<String> = emptySet()): RuntimeEnhancementTargetCacheEntry {
                val until = minOf(businessDeadline, SystemClock.elapsedRealtime() + 8_000)
                do {
                    unchanged()
                    val entry = cache(label).singleOrNull { it.recordId == slot.record.recordId && it.source.publication.ownerEpoch == source.ownerEpoch }
                    if (entry != null && shared.sourceMatches(entry, slot, review, choices, rule, source, config, dns, status)) {
                        val adopted = entry.transfer.adoptionsList.filter { shared.inWindow(it, row) }
                        val good = adopted.singleOrNull { it.stage == "transport_closed" && "DIRECT" in it.adapterChainList }
                        val bad = adopted.filter { it.stage == "adapter_error" }
                        if (good != null && !cold && good.attemptId !in oldIDs && good.selection.actualAttemptLane == "rank_selected" &&
                            good.selection.selectedCandidateIdentity == good.candidateIdentity && good.selection.rankBasis != "original_rule_preferred") return entry
                        if (good != null && cold && bad.size == 1 && bad.single().selection.rankBasis == "original_rule_preferred" &&
                            bad.single().selection.actualAttemptLane == "rank_selected" && bad.single().uploadBytes == 0L && bad.single().downloadBytes == 0L &&
                            good.selection.actualAttemptLane == "ordered_prebusiness_fallback" && good.candidateIdentity != bad.single().candidateIdentity &&
                            good.selection.selectedCandidateIdentity == bad.single().candidateIdentity) {
                            val captured = JSONObject(Mihomo.readRouteSelectionDiagnosticCaptureJSON(checkNotNull(captureToken)))
                            check(captured.getLong("dropped_count") == 0L)
                            val values = captured.getJSONArray("rows"); val begin = captured.getJSONObject("begin_source")
                            val candidate = if (good.candidateIdentity.startsWith("sha256:")) good.candidateIdentity else
                                "sha256:" + Shared.sha256(("route-selection-diagnostic-candidate-v1\u0000" + good.candidateIdentity).toByteArray())
                            val ack = (0 until values.length()).map(values::getJSONObject).filter {
                                it.getString("event_kind") == "scoped_observation_return" && it.getString("outcome_stage") == "mobile_terminal_settled" &&
                                    it.getBoolean("stage_accepted_known") && it.getBoolean("stage_accepted") && it.getBoolean("connection_closed_known") &&
                                    it.getBoolean("connection_closed") && it.getInt("source_port") == row.applicationLocalPort && it.getInt("destination_port") == targetPort &&
                                    it.getString("rule_fingerprint") == rule.ruleFingerprint && it.getInt("rule_index") == rule.ruleIndex &&
                                    it.getBoolean("source_matches_begin") && it.getBoolean("owner_same_at_observation") &&
                                    it.getJSONObject("source").toString() == begin.toString() && it.getString("candidate_sha256") == candidate
                            }
                            check(ack.size <= 1)
                            report.put("restart_new_cold_native_ACK_count", ack.size).put("restart_new_cold_native_ACK_read", captured)
                            checkpoint("restart_new_cold_original_raw_and_native_ACK_observation")
                            if (ack.size == 1) return entry
                        }
                    }
                    SystemClock.sleep(100)
                } while (SystemClock.elapsedRealtime() < until)
                error("new actual request learning/ACK missing within original budget")
            }
            val begin = JSONObject(Mihomo.beginRouteSelectionDiagnosticCaptureJSON(source.ownerEpoch, source.artifactSha256))
            captureToken = begin.getString("capture_token")
            report.put("restart_new_cold_capture_begin", begin)
            val cold = request("restart_NEW_cold", 1, rule); shared.full(cold)
            val coldEntry = learned("restart_NEW_cold", cold, true)
            closeCapture()
            val warm = request("restart_NEW_warm", 0, rule); shared.full(warm)
            val warmEntry = learned("restart_NEW_warm", warm, false, coldEntry.transfer.adoptionsList.map { it.attemptId }.toSet())
            // Native scoped IDs are process-local counters, not global identities. The full
            // current record/source owner and actual observation time fence the new facts.
            val oldLastObservation = oldEntry.transfer.adoptionsList.maxOf { it.observedAtUnixMs }
            check(warmEntry.source != oldEntry.source && warmEntry.recordId != oldEntry.recordId &&
                warmEntry.source.publication.ownerEpoch != oldEntry.source.publication.ownerEpoch &&
                warmEntry.transfer.adoptionsList.all { it.observedAtUnixMs > oldLastObservation })
            report.put("restart_attempt_identity_scope", "current_record_source_owner_and_observation_not_process_local_counter")
            report.put("restart_new_warm_entry_base64", Shared.encoded(warmEntry.toByteArray()))
                .put("process_restart_complete", true).put("experiment_passed", true).put("P08_accepted", false)
            checkpoint("true_process_death_old_history_inert_new_confirmation_cold_ACK_warm_complete")
        } catch (error: Throwable) {
            failure = error; report.put("failure_class", error.javaClass.simpleName)
            runCatching { checkpoint("restart_original_failure_retained") }.exceptionOrNull()?.let(error::addSuppressed)
            throw error
        } finally {
            wire.absoluteDeadline = entryDeadline
            val closedCapture = runCatching { closeCapture() }
            val closedPeer = runCatching { peer?.close(); peer?.snapshot()?.let {
                report.put("restart_new_peer_cleanup", it)
                check(it.getBoolean("server_closed") && it.getBoolean("worker_terminated") && !it.getBoolean("socket_active"))
            } }
            val restored = runCatching { shared.restore(context, host, core, runtime, grants, wire, file, report, recovery = true, awaitFullResources = true) }
            val problem = closedCapture.exceptionOrNull() ?: closedPeer.exceptionOrNull() ?: restored.exceptionOrNull()
            problem?.let {
                report.put("cleanup", "failed").put("cleanup_failure_class", it.javaClass.simpleName)
                runCatching { checkpoint("restart_cleanup_failed_exact_run_recovery_required") }
                if (failure != null) failure.addSuppressed(it) else throw it
            }
        }
    }

    /** One evidence path for ordinary Stop/Start and a real-process reopen; never sends consent. */
    internal fun verifyAutomaticPassiveRecovery(
        file: File, report: JSONObject, wire: AndroidScopedPublicLearningInstrumentedTest.Wire,
        host: ProductionControlV1ConnectedTestClient, runtime: TypedRuntimeTestClient,
        grants: EnhancementGrantLifecycleConnectedTestClient, ownedPeer: OwnedScopedConnectRejectProxy,
        probe: AndroidScopedPublicResponseProbe, businessDeadline: Long, phase: String, requireRawReopen: Boolean, guard: () -> Unit,
    ): RuntimeEnhancementTargetCacheEntry {
        val fixture = report.getString("fixture_profile_id")
        val oldEntry = RuntimeEnhancementTargetCacheEntry.parseFrom(bytes(report.getString("restart_warm_entry_base64")))
        val oldSlot = EnhancementGrantSlot.parseFrom(bytes(report.getString("restart_grant_slot_base64")))
        val oldRule = EnhancementGrantRuleChoice.parseFrom(bytes(report.getString("restart_old_rule_base64")))
        val oldNetwork = RuntimeNetworkContextSnapshot.parseFrom(bytes(report.getString("network_base64")))
        val oldSource = RouteAuthoritySource.parseFrom(bytes(report.getString("source_base64")))
        val oldSession = TunnelSessionCursor.parseFrom(bytes(report.getString("session_base64")))
        val domain = oldEntry.target
        val targetPort = domain.port
        val running = shared.running(host, fixture, businessDeadline)
        val network = checkNotNull(AndroidRoutingNetworkContextAuthority.snapshot())
        val source = shared.awaitSource(host, fixture, running.lifecycle.artifactApply.appliedArtifact.configSha256, businessDeadline)
        val dns = checkNotNull(AndroidDNSCaptureStatus.decode(AndroidNativeDNSCapture.status()).source)
        val config = runtime.runtimeConfig(fixture)
        val savedConsent = grants.readGrants(fixture)
        check(source.ownerEpoch != oldSource.ownerEpoch && running.lifecycle.session.session.ref != oldSession.ref &&
            source.artifactSha256 == "sha256:${running.lifecycle.artifactApply.appliedArtifact.configSha256}" &&
            dns.ownerEpoch == source.ownerEpoch && dns.artifactSHA256 == source.artifactSha256 &&
            config.configurationRevision == report.getString("fixture_configuration_revision") &&
            Regex("sha256:[0-9a-f]{64}").matches(network.stableUnderlaySHA256) && network.stableUnderlaySHA256 == oldNetwork.stableUnderlaySha256)
        val liveSession = checkNotNull(AndroidNetpilotPlatformStateProcessRuntime.acquiredOrNull()).repository.snapshotAuthority().tunnelSession
        check(liveSession != null && liveSession.profileID == fixture && liveSession.ref.token == running.lifecycle.session.session.ref.opaqueId &&
            liveSession.ref.generation == running.lifecycle.session.session.ref.generation &&
            Shared.sha256(checkNotNull(liveSession.config).toByteArray()) == running.lifecycle.artifactApply.appliedArtifact.configSha256)
        check(AndroidVpnProcessController.dataPlaneEvidenceBundle()?.resources?.let {
            it.tunOpen && !it.selfExcludedFromVpn && it.declaredOwner?.artifact?.configSHA256 == running.lifecycle.artifactApply.appliedArtifact.configSha256
        } == true)
        report.put("${phase}_current_network_base64", Shared.encoded(network.toProto().toByteArray()))
            .put("${phase}_new_source_base64", Shared.encoded(source.toByteArray()))
            .put("${phase}_new_artifact_base64", Shared.encoded(running.lifecycle.artifactApply.appliedArtifact.toByteArray()))
            .put("${phase}_new_session_base64", Shared.encoded(running.lifecycle.session.session.toByteArray()))
            .put("${phase}_new_dns_source_base64", Shared.encoded(dns.toProto().toByteArray()))
        var captureToken: String? = null
        var failure: Throwable? = null
        var currentScopedAuthority: (() -> Unit)? = null
        fun checkpoint(stage: String) = Shared.checkpoint(file, report, "${phase}_$stage")
        fun closeCapture() {
            captureToken?.let { token ->
                val value = JSONObject(Mihomo.endRouteSelectionDiagnosticCaptureJSON(token))
                report.put("${phase}_capture_ended", value)
                check(value.getString("capture_token") == token && value.getBoolean("closed") && value.getBoolean("observer_released") &&
                    value.getBoolean("timer_released") && value.getLong("dropped_count") == 0L)
                captureToken = null
            }
        }
        fun unchanged() {
            check(SystemClock.elapsedRealtime() < businessDeadline)
            guard()
            val current = host.tunnelStatus()
            check(current.lifecycle.session.session == running.lifecycle.session.session &&
                current.lifecycle.artifactApply.appliedArtifact == running.lifecycle.artifactApply.appliedArtifact &&
                current.lifecycle.profileId == fixture && current.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING &&
                AndroidRoutingNetworkContextAuthority.snapshot() == network &&
                shared.awaitSource(host, fixture, running.lifecycle.artifactApply.appliedArtifact.configSha256, businessDeadline) == source &&
                AndroidDNSCaptureStatus.decode(AndroidNativeDNSCapture.status()).source == dns)
            check(SystemClock.elapsedRealtime() < businessDeadline)
            currentScopedAuthority?.invoke()
        }
        fun cache(label: String): List<RuntimeEnhancementTargetCacheEntry> = grants.readTargetCache(
            RuntimeEnhancementTargetCachePageFirst.newBuilder().setProfileId(fixture).setTarget(domain).setPageSize(2).build()) { page ->
            report.put("${label}_snapshot_unix_ms", page.page.snapshotUnixMs)
            report.getJSONArray("cache_page_exchanges").put(JSONObject().put("label", label)
                .put("request_base64", Shared.encoded(page.request.toByteArray())).put("response_base64", Shared.encoded(page.response.toByteArray())))
            checkpoint("${label}_original_frozen_page_retained")
        }.entries
        fun retainedInert(label: String) {
            val values = cache(label)
            val originals = listOfNotNull(oldEntry, report.optString("restart_pre_stop_start_warm_entry_base64").takeIf(String::isNotEmpty)
                ?.let { RuntimeEnhancementTargetCacheEntry.parseFrom(bytes(it)) }).distinctBy { it.id }
            for (original in originals) {
                val retained = values.single { it.id == original.id }
                check(retained.source == original.source && retained.recordId == original.recordId && retained.target == original.target &&
                    retained.observedAtUnixMs == original.observedAtUnixMs && retained.validUntilUnixMs == original.validUntilUnixMs &&
                    retained.transfer.toBuilder().clearCurrent().build() == original.transfer.toBuilder().clearCurrent().build())
                val readAt = report.getLong("${label}_snapshot_unix_ms")
                check(readAt > 0 && readAt < original.validUntilUnixMs)
                shared.sameScopedLearningPathFactsAtRead(report, "${label}_${original.id}", original, retained, readAt)
                if (requireRawReopen) check(retained.setupPriorsList.isEmpty() && retained.responseStartPriorsList.isEmpty())
                else {
                    check(retained.setupPriorsList.none { it.hasSourceCurrent() && it.sourceCurrent || it.hasPermissionCurrent() && it.permissionCurrent ||
                        it.hasEligibleForRank() && it.eligibleForRank })
                    check(retained.responseStartPriorsList.none { it.hasSourceCurrent() && it.sourceCurrent || it.hasPermissionCurrent() && it.permissionCurrent ||
                        it.hasEligibleForRank() && it.eligibleForRank })
                }
                check(retained.transfer.hasCurrent() && retained.transfer.current.hasPermissionCurrent() && !retained.transfer.current.permissionCurrent &&
                    (!retained.transfer.current.hasSourceCurrent() || !retained.transfer.current.sourceCurrent) &&
                    (!retained.transfer.current.hasReceiptCustodyCurrent() || !retained.transfer.current.receiptCustodyCurrent) && !retained.transfer.current.hasTrial())
                report.put("${label}_${original.id}_entry_base64", Shared.encoded(retained.toByteArray()))
            }
            checkpoint("${label}_original_facts_retained_without_old_current_custody")
        }
        fun request(label: String, expectedConnects: Int, rule: EnhancementGrantRuleChoice): AndroidScopedPublicResponseProbe.Report {
            unchanged()
            val before = ownedPeer.settledSnapshot()
            val result = probe.request(label, onTLSVerified = { row ->
                report.getJSONArray("native_flows").put(shared.captureFlow(row, rule, source, absoluteDeadline = businessDeadline))
            }, absoluteDeadline = businessDeadline)
            val after = ownedPeer.settledSnapshot()
            report.getJSONArray("public_requests").put(scopedPublicResponseJSON(result).put("proxy_before", before).put("proxy_after", after))
            checkpoint("${label}_real_request_and_exact_peer_receipts_retained")
            shared.settled(result); unchanged()
            check(after.getInt("accepted_connections") - before.getInt("accepted_connections") == expectedConnects)
            return result
        }
        val continuationExchangeStart = report.getJSONArray("exchanges").length()
        try {
            val seedGrants = ReadEnhancementGrantsResponse.parseFrom(bytes(report.getString("restart_grants_base64")))
            check(seedGrants.slotsCount == 1 && seedGrants.slotsList.single() == oldSlot &&
                savedConsent.slotsList == seedGrants.slotsList && savedConsent.collectionRevision == seedGrants.collectionRevision)
            val winner = RuntimeEnhancementTargetCachePathSummary.parseFrom(bytes(report.getString("restart_winner_path_base64")))
            check(oldEntry.pathsList.contains(winner) && winner.level == "bidirectional" && winner.summary.state == "available" &&
                winner.summary.successCount > 0 && winner.retainedEventCount > 0)
            fun originalHealthWindow() {
                val now = System.currentTimeMillis()
                check(now < oldEntry.validUntilUnixMs && now < winner.summary.validUntilUnixMs &&
                    winner.summary.lastObservedUnixMs in 1L..now) { "original passive health expired; never renew old facts to pass restart" }
                check(oldSlot.record.expiresAtUnixMs == 0L || now < oldSlot.record.expiresAtUnixMs)
            }
            originalHealthWindow()
            var installed = shared.awaitGrantInstalled(host, network, source, absoluteDeadline = businessDeadline,
                failureCheckpoint = shared.grantInstallFailureCheckpoint(file, report, "${phase}_automatic_initial"))
            currentScopedAuthority = {
                installed = shared.sameScopedAuthority(installed,
                    shared.awaitGrantInstalled(host, network, source, absoluteDeadline = businessDeadline,
                        failureCheckpoint = shared.grantInstallFailureCheckpoint(file, report, "${phase}_automatic_current")))
                val current = grants.readGrants(fixture)
                check(current.slotsList == seedGrants.slotsList && current.collectionRevision == seedGrants.collectionRevision)
                originalHealthWindow()
            }
            // A sticky Service may already have installed this NEW source. Its presence alone
            // is not recovery proof: require current Native installation, original consent,
            // same private underlay proof, and actual resumed-health selection below.
            unchanged()
            retainedInert("${phase}_original_history_after_fresh_install_before_business")
            val choicesConfig = runtime.runtimeConfig(fixture)
            val choices = wire.read("${phase}_current_read_only_rule_choices", ExecuteRequest.newBuilder()
                .setReadEnhancementGrantChoices(ReadEnhancementGrantChoicesRequest.newBuilder().setProfileId(fixture)
                    .setExpectedStateVersion(choicesConfig.stateVersion).setExpectedConfigurationRevision(config.configurationRevision)
                    .setExpectedArtifactSha256(source.artifactSha256).setExpectedOwnerEpoch(source.ownerEpoch)
                    .setKind(EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_RULE).setLimit(32)).build())
                .readEnhancementGrantChoices
            check(choices.configurationRevision == config.configurationRevision && choices.nextOffset == choices.totalChoices)
            val rule = choices.rulesList.single { it.ruleFingerprint == oldRule.ruleFingerprint &&
                it.ruleSpace == oldRule.ruleSpace && it.bindingOrdinal == oldRule.bindingOrdinal }
            check(rule.descriptorKnown && !rule.disabled && rule.kind == oldRule.kind && rule.value == oldRule.value &&
                rule.originalAdapter == oldRule.originalAdapter && rule.originalAdapter == Shared.NODE)
            report.put("${phase}_automatic_installed_base64", Shared.encoded(installed.toByteArray()))
                .put("${phase}_current_choices_base64", Shared.encoded(choices.toByteArray()))
                .put("${phase}_preserved_collection_revision", seedGrants.collectionRevision)
            checkpoint("same_original_consent_automatically_current_without_review_or_confirm")
            val begin = JSONObject(Mihomo.beginRouteSelectionDiagnosticCaptureJSON(source.ownerEpoch, source.artifactSha256))
            captureToken = begin.getString("capture_token")
            check(Regex("rsdc1:[0-9a-f]{32}").matches(checkNotNull(captureToken)))
            report.put("${phase}_resumed_first_capture_begin", begin)
            checkpoint("first_new_business_pending_with_original_passive_health_window")
            val first = request("${phase}_automatic_FIRST_warm", 0, rule)
            shared.full(first)
            val until = minOf(businessDeadline, SystemClock.elapsedRealtime() + 8_000L)
            var newEntry: RuntimeEnhancementTargetCacheEntry? = null
            do {
                unchanged()
                val values = cache("${phase}_automatic_first_current_facts")
                val entry = values.singleOrNull { it.recordId == oldSlot.record.recordId &&
                    it.source.publication.ownerEpoch == source.ownerEpoch && it.source.publication.artifactSha256 == source.artifactSha256 }
                val capturedRaw = Mihomo.readRouteSelectionDiagnosticCaptureJSON(checkNotNull(captureToken))
                check(capturedRaw.toByteArray().size <= 64 * 1024)
                val captured = JSONObject(capturedRaw)
                check(captured.getString("capture_token") == captureToken && captured.getString("owner_epoch") == source.ownerEpoch &&
                    captured.getString("artifact_sha256") == source.artifactSha256 && captured.getLong("dropped_count") == 0L)
                report.put("${phase}_resumed_first_capture_read", captured)
                if (entry != null) {
                    val s = entry.source
                    check(entry.id != oldEntry.id && entry.source != oldEntry.source && entry.target == oldEntry.target &&
                        s.recordSha256 == oldSlot.record.identitySha256 && s.scopeSha256 == oldSlot.scopeSha256 &&
                        s.configurationRevision == config.configurationRevision && s.catalogIdentitySha256 == choices.catalogIdentitySha256 &&
                        s.ruleSpace == rule.ruleSpace && s.bindingOrdinal == rule.bindingOrdinal && s.ruleFingerprint == rule.ruleFingerprint &&
                        s.originalAdapter == rule.originalAdapter && s.publication.nativeEpoch == installed.nativeEpoch &&
                        s.publication.ruleRevision == installed.ruleRevision && s.publication.proxyRevision == installed.proxyRevision &&
                        s.networkContextId == installed.networkContextId && s.dnsContextId == dns.dnsContextID)
                    check(entry.transfer.current.hasPermissionCurrent() && entry.transfer.current.permissionCurrent &&
                        entry.transfer.current.hasSourceCurrent() && entry.transfer.current.sourceCurrent)
                    val actual = entry.transfer.adoptionsList.filter { shared.inWindow(it, first) }
                    val good = actual.singleOrNull { it.stage == "transport_closed" && "DIRECT" in it.adapterChainList }
                    check(actual.none { it.stage == "adapter_error" })
                    if (good != null) {
                        check(good.selection.actualAttemptLane == "rank_selected" &&
                            good.selection.selectedCandidateIdentity == good.candidateIdentity &&
                            good.selection.rankBasis.isNotEmpty() && good.selection.rankBasis != "original_rule_preferred" &&
                            good.selection.trialIdentitySha256.isEmpty() && good.selection.comparisonIdentitySha256.isEmpty() &&
                            entry.transfer.adoptionsList.all { it.observedAtUnixMs > oldEntry.transfer.adoptionsList.maxOf { old -> old.observedAtUnixMs } })
                        val candidate = if (good.candidateIdentity.startsWith("sha256:")) good.candidateIdentity else
                            "sha256:" + Shared.sha256(("route-selection-diagnostic-candidate-v1\u0000" + good.candidateIdentity).toByteArray())
                        val rows = captured.getJSONArray("rows"); val beginSource = captured.getJSONObject("begin_source")
                        val correlated = (0 until rows.length()).map(rows::getJSONObject).filter { event ->
                            event.getInt("source_port") == first.applicationLocalPort && event.getInt("destination_port") == targetPort &&
                                event.getString("network") == "tcp" && event.getString("rule_fingerprint") == rule.ruleFingerprint &&
                                event.getInt("rule_index") == rule.ruleIndex && event.getBoolean("source_matches_begin") &&
                                event.getBoolean("owner_same_at_observation") && event.getJSONObject("source").toString() == beginSource.toString() &&
                                event.getString("candidate_sha256") == candidate &&
                                event.getLong("started_unix_ns") / 1_000_000 >= first.startedUnixMS - 250 &&
                                event.getLong("finished_unix_ns") >= event.getLong("started_unix_ns") &&
                                event.getLong("finished_unix_ns") / 1_000_000 <= checkNotNull(first.endedUnixMS) + 2_000
                        }
                        val selected = correlated.filter { it.getString("event_kind") == "selection_return" &&
                            it.getString("plan_stage") == "scoped_learning_read_resumed_passive_health" &&
                            it.getString("apply_stage") == "scoped_apply_applied" && it.getBoolean("selector_scoped") &&
                            it.getBoolean("metadata_scoped") && !it.getBoolean("original_retained") &&
                            it.getBoolean("candidate_direction_known") && it.getBoolean("candidate_direct") &&
                            it.getString("rank_candidate_sha256") == candidate &&
                            it.getString("rank_basis") == good.selection.rankBasis && it.getString("rank_basis") != "original_rule_preferred" }
                        val ack = correlated.filter { it.getString("event_kind") == "scoped_observation_return" &&
                            it.getString("outcome_stage") == "mobile_terminal_settled" && it.getBoolean("stage_accepted_known") &&
                            it.getBoolean("stage_accepted") && it.getBoolean("connection_closed_known") && it.getBoolean("connection_closed") }
                        check(selected.size <= 1 && ack.size <= 1)
                        report.put("${phase}_resumed_first_selection_count", selected.size).put("${phase}_resumed_first_native_ACK_count", ack.size)
                        if (selected.size == 1 && ack.size == 1) newEntry = entry
                    }
                }
                checkpoint("first_new_request_actual_facts_resumed_health_selection_and_ACK_observed")
                if (newEntry != null) break
                SystemClock.sleep(100)
            } while (SystemClock.elapsedRealtime() < until)
            checkNotNull(newEntry) { "first request did not prove automatic passive-health recovery within original budget" }
            closeCapture()
            retainedInert("${phase}_original_history_after_first_new_business")
            unchanged()
            // Only actual new I/O may add new facts. The original record and raw facts remain
            // unchanged; process-local candidate/attempt counters need not be globally unique.
            val exchanges = report.getJSONArray("exchanges")
            var confirmationCount = 0
            var previewCount = 0
            for (index in continuationExchangeStart until exchanges.length()) {
                val request = RequestEnvelope.parseFrom(bytes(exchanges.getJSONObject(index).getString("request_base64")))
                if (request.hasExecute()) {
                    if (request.execute.operationCase == ExecuteRequest.OperationCase.CONFIRM_ENHANCEMENT_GRANT) confirmationCount++
                    if (request.execute.operationCase == ExecuteRequest.OperationCase.PREVIEW_ENHANCEMENT_GRANT) previewCount++
                }
            }
            check(confirmationCount == 0 && previewCount == 0)
            report.put("${phase}_automatic_first_new_entry_base64", Shared.encoded(checkNotNull(newEntry).toByteArray()))
                .put("${phase}_new_confirmation_count", confirmationCount).put("${phase}_new_preview_count", previewCount)
                .put("${phase}_original_passive_health_reused_without_confirm", true)
                .put("${phase}_old_RAM_custody_restored", false).put("${phase}_old_fact_TTL_extended", false)

            checkpoint("same_consent_fresh_native_same_underlay_first_warm_full_response_no_confirm")
            return checkNotNull(newEntry)
        } catch (error: Throwable) {
            failure = error
            throw error
        } finally {
            runCatching { closeCapture() }.exceptionOrNull()?.let {
                if (failure != null) failure.addSuppressed(it) else throw it
            }
        }
    }
}
