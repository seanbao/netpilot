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
import java.io.File
import java.security.MessageDigest
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assume.assumeTrue
import org.junit.Test
import org.junit.runner.RunWith

/**
 * Physical explicit-consent lifecycle slice, not F9/G7/G8 completion or a traffic/learning test.
 * Select this exact method with netpilotEnhancementGrantLifecycle=true and a fresh 16-hex
 * netpilotEnhancementGrantRunId. VPN permission must already exist; this test never clicks consent.
 * A non-secret temporary Profile includes only the main app UID, a static HTTP fixture node and
 * DOMAIN/MATCH-REJECT rules. No url-test, fallback health checks, target sockets or probes run.
 * Actual RUNNING/artifact/owner/native catalog references are mandatory for OP157/158; no synthetic
 * catalog, legacy global plan, all_rules, caller-filled grant or native installer can grant consent.
 *
 * Schema-1 checkpoint: no_backup/enhancement-grant-lifecycle/<run>/checkpoint.json. It retains
 * original IDs, configuration/lifecycle/policy/grant/document hashes, harmless UI preferences,
 * the fixture identity and exact mutation envelopes before send. AtomicFile checkpoints precede
 * every external mutation; an interrupted SAVE is recoverable by exact run source name AND hash.
 * After interruption select recoverInterruptedRunPreservesOriginalConfiguration with
 * netpilotEnhancementGrantRecovery=true and the same run ID. Recovery never confirms/regrants;
 * it revokes only this run's records, Stops only its owned VPN, restores the original active/running
 * state and deletes only its exact fixture. Historical command receipts/evidence remain retained.
 */
@RunWith(AndroidJUnit4::class)
class AndroidEnhancementGrantLifecycleInstrumentedTest {
    @Test
    fun productionRuleReviewConfirmRevokePreservesOriginalConfiguration() {
        val args = InstrumentationRegistry.getArguments()
        assumeTrue("dedicated explicit grant lifecycle only", args.getString("netpilotEnhancementGrantLifecycle") == "true")
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val run = runID(args)
        val file = checkpointFile(context, run)
        check(!checkpointExists(file)) { "run already exists; use the exact recovery entry point" }
        check(VpnService.prepare(context) == null) { "VPN authority must be granted before dedicated invocation" }
        NetpilotRuntime.setup(context)
        val host = ProductionControlV1ConnectedTestClient(context)
        val core = CoreControlV1ConnectedTestClient(context)
        val runtime = TypedRuntimeTestClient(context)
        val grants = EnhancementGrantLifecycleConnectedTestClient(context)
        val before = catalog(core)
        val original = before.profilesList.single { it.id == before.activeProfileId }
        val fallback = before.profilesList.sortedWith(
            compareByDescending<ProfileSummary> { it.updatedUnixSeconds }.thenBy { it.id },
        ).first()
        check(fallback.id == original.id) {
            "original active Profile must be the native deletion fallback before any test mutation"
        }
        val status = host.tunnelStatus()
        val wasRunning = status.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING
        check(wasRunning || status.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED)
        check(!wasRunning || status.lifecycle.profileId == original.id)
        val preferences = host.uiPreferences()
        val sourceName = "explicit-grant-lifecycle-$run.yaml"
        val yaml = fixtureYAML(run)
        val report = JSONObject().put("schema_version", 1).put("run_id", run)
            .put("purpose", "production_explicit_RULE_review_confirm_revoke_and_user_restoration")
            .put("schema_fingerprint", SchemaMetadata.SCHEMA_FINGERPRINT)
            .put("installed_apk_sha256", fileSHA256(File(context.applicationInfo.sourceDir)))
            .put("fixture_source_name", sourceName).put("fixture_content_sha256", "sha256:" + sha256(yaml.toByteArray()))
            .put("original_active_profile_id", original.id).put("original_was_running", wasRunning)
            .put("original_preferences_base64", encoded(preferences.toByteArray()))
            .put("original_preferences_sha256", preferenceHash(preferences))
            .put("original_core_lineage", runtime.runtimeConfig(original.id).stateVersion.lineage)
            .put("original_profiles", protectedProfiles(host, core, runtime, grants, before))
            .put("original_documents", documents(context))
            .put("exchanges", JSONArray()).put("cache_page_exchanges", JSONArray())
            .put("lifecycle_passed", false).put("cleanup", "pending")
            .put("first_business_traffic", "not_run").put("target_learning", "not_run")
            .put("public_requests", 0).put("active_probes", 0).put("full_goal_accepted", false)
        var failure: Throwable? = null
        try {
            checkpoint(file, report, "original_state_captured_before_mutation")
            stop(host)
            checkpoint(file, report, "fixture_save_pending")
            val fixture = core.saveProfile(sourceName, yaml).profileId
            check(fixture.isNotBlank() && !report.getJSONObject("original_profiles").has(fixture))
            report.put("fixture_profile_id", fixture)
            checkpoint(file, report, "fixture_saved")
            val scope = AppVpnScope.newBuilder().setMode(AppVpnScopeMode.APP_VPN_SCOPE_MODE_INCLUDE)
                .addPackageNames(context.packageName).build()
            host.updateAppVpnScope(fixture, scope, host.appVpnScope(fixture).configurationRevision)
            check(host.appVpnScope(fixture).scope == scope)
            checkpoint(file, report, "main_app_only_scope_committed_before_start")
            host.startTunnel(fixture, preferences.smartRouting)
            val running = running(host, fixture)
            val network = checkNotNull(AndroidRoutingNetworkContextAuthority.snapshot())
            val config = runtime.runtimeConfig(fixture)
            val session = running.lifecycle.session.session
            val artifact = running.lifecycle.artifactApply.appliedArtifact
            check(artifact.configSha256.matches(Regex("[0-9a-f]{64}")))
            val applied = checkNotNull(AndroidNetpilotPlatformStateProcessRuntime.acquiredOrNull()).repository.snapshotAuthority().tunnelSession
            checkNotNull(applied)
            check(applied.profileID == fixture && applied.ref.token == session.ref.opaqueId &&
                applied.ref.generation == session.ref.generation && applied.revision == session.revision)
            check(sha256(checkNotNull(applied.config).toByteArray()) == artifact.configSha256)
            val bundle = checkNotNull(AndroidVpnProcessController.dataPlaneEvidenceBundle())
            check(bundle.resources?.let { it.tunOpen && !it.selfExcludedFromVpn } == true)
            check(bundle.resources?.declaredOwner?.artifact?.configSHA256 == artifact.configSha256)
            report.put("fixture_configuration_revision", config.configurationRevision)
                .put("session_base64", encoded(session.toByteArray())).put("artifact_base64", encoded(artifact.toByteArray()))
                .put("network_base64", encoded(network.toProto().toByteArray()))
            checkpoint(file, report, "real_artifact_session_network_captured")

            fun unchanged() {
                val now = host.tunnelStatus()
                check(now.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING && now.lifecycle.profileId == fixture)
                check(now.lifecycle.session.session == session && now.lifecycle.artifactApply.appliedArtifact == artifact)
                check(AndroidRoutingNetworkContextAuthority.snapshot() == network)
                check(runtime.runtimeConfig(fixture).configurationRevision == config.configurationRevision)
            }
            fun readEmptyTargetCache(label: String) {
                unchanged()
                val snapshot = grants.readTargetCache(
                    RuntimeEnhancementTargetCachePageFirst.newBuilder().setProfileId(fixture).setPageSize(8).build(),
                ) { exchange ->
                    report.getJSONArray("cache_page_exchanges").put(JSONObject().put("label", label)
                        .put("request_base64", encoded(exchange.request.toByteArray()))
                        .put("response_base64", encoded(exchange.response.toByteArray())))
                    checkpoint(file, report, "$label-cache-page-retained")
                }
                check(snapshot.first.profileId == fixture && snapshot.first.totalEntries == 0 &&
                    snapshot.entries.isEmpty() && snapshot.pages.size == 1 && snapshot.first.complete) {
                    "grant lifecycle without business traffic must not fabricate target learning"
                }
                report.put("${label}_cache_empty", true)
                unchanged()
            }
            fun currentReview(): EnhancementGrantReview {
                unchanged()
                val source = awaitSource(host, fixture, artifact.configSha256)
                val current = runtime.runtimeConfig(fixture)
                val choices = grants.choices(ReadEnhancementGrantChoicesRequest.newBuilder()
                    .setProfileId(fixture).setExpectedStateVersion(current.stateVersion)
                    .setExpectedConfigurationRevision(current.configurationRevision)
                    .setExpectedArtifactSha256(source.artifactSha256).setExpectedOwnerEpoch(source.ownerEpoch)
                    .setKind(EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_RULE).setLimit(32).build())
                check(choices.profileId == fixture && choices.configurationRevision == current.configurationRevision &&
                    choices.catalogIdentitySha256.matches(HASH) && choices.nextOffset == choices.totalChoices &&
                    choices.rulesCount == choices.totalChoices)
                val rule = choices.rulesList.single { it.kind.equals("DOMAIN", true) && it.value == fixtureHost(run) }
                check(rule.descriptorKnown && !rule.disabled && !rule.adapterIsGroup && rule.originalAdapter == FIXTURE_NODE)
                report.put("native_owner_epoch", source.ownerEpoch).put("choices_base64", encoded(choices.toByteArray()))
                val permissions = EnhancementGrantPermissionIntent.newBuilder().setWithinOriginalGroup(false)
                    .setDirectToProxy(false).setProxyToDirect(true).setActiveProbe(false).setHedge(false).build()
                val review = grants.preview(PreviewEnhancementGrantRequest.newBuilder().setProfileId(fixture)
                    .setExpectedStateVersion(choices.sourceStateVersion).setExpectedConfigurationRevision(choices.configurationRevision)
                    .setCatalogIdentitySha256(choices.catalogIdentitySha256)
                    .setRule(EnhancementGrantRuleReference.newBuilder().setBindingOrdinal(rule.bindingOrdinal))
                    .setPermissions(permissions).build())
                check(review.hasScope() && review.scope.hasRule() && review.scope.rule.bindingOrdinal == rule.bindingOrdinal &&
                    review.scope.rule.ruleFingerprint == rule.ruleFingerprint && review.scope.rule.originalAdapter == FIXTURE_NODE)
                check(review.validUntilUnixMs > System.currentTimeMillis() && review.permissions.proxyToDirect &&
                    !review.permissions.directToProxy && !review.permissions.withinOriginalGroup &&
                    !review.permissions.activeProbe && !review.permissions.hedge && review.permissions.otherGroupsCount == 0)
                report.put("review_base64", encoded(review.toByteArray()))
                checkpoint(file, report, "production_choices_and_review_returned")
                return review
            }
            fun confirm(review: EnhancementGrantReview): ExecuteRequest = ExecuteRequest.newBuilder()
                .setConfirmEnhancementGrant(ConfirmEnhancementGrantRequest.newBuilder().setProfileId(fixture)
                    .setReviewId(review.reviewId).setReviewSha256(review.reviewSha256)
                    .setExpectedCollectionRevision(review.collectionRevision).setExpectedSlotRevision(review.slotRevision)).build()
            fun send(label: String, request: RequestEnvelope, error: ErrorCode? = null): ResponseEnvelope {
                unchanged()
                val row = JSONObject().put("label", label).put("request_base64", encoded(request.toByteArray()))
                report.getJSONArray("exchanges").put(row)
                checkpoint(file, report, "$label-send-pending")
                val response = grants.send(request, error)
                row.put("response_base64", encoded(response.toByteArray()))
                checkpoint(file, report, "$label-response-retained")
                unchanged()
                return response
            }
            check(grants.readGrants(fixture).slotsCount == 0)
            readEmptyTargetCache("before-grant")
            val reviewed = currentReview()
            check(grants.readGrants(fixture).slotsCount == 0) { "Preview minted consent" }
            val badReview = confirm(reviewed).toBuilder().setConfirmEnhancementGrant(
                confirm(reviewed).confirmEnhancementGrant.toBuilder().setReviewSha256(differentHash(reviewed.reviewSha256)),
            ).build()
            send("bad-review-hash", grants.prepare(badReview), ErrorCode.ERROR_CODE_CONFLICT)
            check(grants.readGrants(fixture).slotsCount == 0)
            val staleCAS = confirm(reviewed).toBuilder().setConfirmEnhancementGrant(
                confirm(reviewed).confirmEnhancementGrant.toBuilder().setExpectedSlotRevision(differentHash(reviewed.slotRevision)),
            ).build()
            send("bad-confirm-slot-cas", grants.prepare(staleCAS), ErrorCode.ERROR_CODE_CONFLICT)
            check(grants.readGrants(fixture).slotsCount == 0)
            val fresh = currentReview()
            val confirmation = grants.prepare(confirm(fresh))
            val committed = send("confirm", confirmation).execute.confirmEnhancementGrant
            check(committed.hasMutation() && committed.mutation.ref == confirmation.mutationRef &&
                committed.mutation.state == MutationState.MUTATION_STATE_COMMITTED && committed.result.desiredState == "active")
            val active = grants.readGrants(fixture)
            val slot = active.slotsList.single()
            check(slot.desiredState == "active" && slot.record.origin == "explicit_review_confirm" &&
                slot.record.recordId == committed.result.recordId && slot.record.identitySha256 == committed.result.recordSha256 &&
                slot.record.scope == fresh.scope && slot.record.permissions == fresh.permissions)
            report.put("confirmed_record_id", slot.record.recordId).put("confirmed_record_sha256", slot.record.identitySha256)
            readEmptyTargetCache("after-confirm-without-traffic")
            checkpoint(file, report, "confirmed_current_record_read")
            val revoke = revokeCommand(fixture, active, slot)
            val badRevoke = revoke.toBuilder().setRevokeEnhancementGrant(revoke.revokeEnhancementGrant.toBuilder()
                .setExpectedRecordRevision(slot.record.revision + 1)).build()
            send("bad-revoke-record-cas", grants.prepare(badRevoke), ErrorCode.ERROR_CODE_CONFLICT)
            check(grants.readGrants(fixture).slotsList.single().desiredState == "active")
            val currentSlots = grants.readGrants(fixture)
            val revoked = send("revoke", grants.prepare(revokeCommand(fixture, currentSlots, currentSlots.slotsList.single())))
                .execute.revokeEnhancementGrant
            check(revoked.mutation.state == MutationState.MUTATION_STATE_COMMITTED && revoked.result.desiredState == "revoked")
            check(grants.readGrants(fixture).slotsList.single().desiredState == "revoked")
            val replayed = send("exact-confirm-replay-after-revoke", grants.replay(confirmation)).execute.confirmEnhancementGrant
            check(replayed == committed) { "exact journal replay changed the historical receipt" }
            check(grants.readGrants(fixture).slotsList.single().desiredState == "revoked") { "historical Confirm revived consent" }
            readEmptyTargetCache("after-revoke-without-traffic")
            report.put("lifecycle_passed", true)
            checkpoint(file, report, "grant_lifecycle_complete_traffic_and_learning_not_run")
        } catch (error: Throwable) {
            failure = error
            report.put("failure_class", error.javaClass.simpleName)
            throw error
        } finally {
            val cleanup = runCatching { restore(context, host, core, runtime, grants, report, file, false) }
            if (cleanup.isFailure) {
                report.put("cleanup", "failed").put("cleanup_failure_class", cleanup.exceptionOrNull()!!.javaClass.simpleName)
                checkpoint(file, report, "cleanup_failed_recover_exact_run")
                if (failure != null) failure.addSuppressed(cleanup.exceptionOrNull()!!) else throw cleanup.exceptionOrNull()!!
            }
        }
    }

    @Test
    fun recoverInterruptedRunPreservesOriginalConfiguration() {
        val args = InstrumentationRegistry.getArguments()
        assumeTrue("explicit checkpoint recovery only", args.getString("netpilotEnhancementGrantRecovery") == "true")
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val file = checkpointFile(context, runID(args))
        val atomic = AtomicFile(file)
        check(checkpointExists(file))
        val bytes = atomic.readFully()
        check(bytes.size in 1..MAX_REPORT_BYTES)
        val report = JSONObject(bytes.toString(Charsets.UTF_8))
        check(report.getInt("schema_version") == 1 && report.getString("run_id") == runID(args))
        check(report.getString("cleanup") != "passed") { "completed run needs no recovery" }
        NetpilotRuntime.setup(context)
        restore(context, ProductionControlV1ConnectedTestClient(context), CoreControlV1ConnectedTestClient(context),
            TypedRuntimeTestClient(context), EnhancementGrantLifecycleConnectedTestClient(context), report, file, true)
        report.put("recovered_interruption", true)
        checkpoint(file, report, "recovery_only_complete_original_lifecycle_verdict_retained")
    }

    private fun restore(context: Context, host: ProductionControlV1ConnectedTestClient, core: CoreControlV1ConnectedTestClient,
        runtime: TypedRuntimeTestClient, grants: EnhancementGrantLifecycleConnectedTestClient, report: JSONObject, file: File,
        recovery: Boolean) {
        val originals = report.getJSONObject("original_profiles")
        val current = catalog(core)
        val owned = current.profilesList.filter { !originals.has(it.id) &&
            it.sourceName == report.getString("fixture_source_name") && it.contentSha256 == report.getString("fixture_content_sha256") }
        check(owned.size <= 1) { "ambiguous fixture identity; do not delete" }
        report.optString("fixture_profile_id").takeIf { it.isNotEmpty() }?.let { id ->
            check(!originals.has(id) && current.profilesList.none { it.id == id && it !in owned })
        }
        val status = host.tunnelStatus()
        if (status.lifecycle.state != TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED &&
            status.lifecycle.profileId in owned.map { it.id }) {
            checkpoint(file, report, "owned_fixture_stop_pending")
            stop(host)
        } else check(status.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED ||
            status.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING &&
                report.getBoolean("original_was_running") && status.lifecycle.profileId == report.getString("original_active_profile_id"))
        owned.forEach { profile ->
            val slots = grants.readGrants(profile.id)
            slots.slotsList.filter { it.desiredState != "revoked" }.forEach { slot ->
                val fresh = grants.readGrants(profile.id)
                val exact = fresh.slotsList.single { it.record.recordId == slot.record.recordId }
                val request = grants.prepare(revokeCommand(profile.id, fresh, exact))
                report.put("cleanup_revoke_request_base64", encoded(request.toByteArray()))
                checkpoint(file, report, "owned_grant_cleanup_revoke_pending")
                grants.send(request)
            }
        }
        val original = report.getString("original_active_profile_id")
        owned.forEach { profile ->
            val page = catalog(core)
            val summary = page.profilesList.single { it.id == profile.id }
            check(!originals.has(summary.id) && summary.contentSha256 == report.getString("fixture_content_sha256"))
            val command = ExecuteRequest.newBuilder().setDeleteProfile(DeleteProfileRequest.newBuilder().setProfileId(summary.id)
                .setOwner(ProfileCatalogMutationOwner.newBuilder().setCatalogStateVersion(page.stateVersion)
                    .setCatalogActiveProfileId(page.activeProfileId).setSummary(summary))).build()
            checkpoint(file, report, "owned_fixture_delete_pending")
            core.execute(core.mutationEnvelope(command, Operation.OPERATION_DELETE_PROFILE))
        }
        // Deleting the owned active fixture selects the verified original
        // fallback without writing its UpdatedAt. Do not Activate as a fallback:
        // that silently changes original metadata even while YAML stays equal.
        check(catalog(core).activeProfileId == original) {
            "native deletion did not restore the original active Profile; do not rewrite user metadata"
        }
        val preferences = UiPreferences.parseFrom(Base64.decode(report.getString("original_preferences_base64"), Base64.NO_WRAP))
        if (report.getBoolean("original_was_running") && host.tunnelStatus().lifecycle.state != TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING) {
            check(VpnService.prepare(context) == null) { "restore needs original VPN authority; do not fabricate it" }
            checkpoint(file, report, "original_running_state_restore_pending")
            host.startTunnel(original, preferences.smartRouting)
            running(host, original)
        }
        val after = catalog(core)
        check(after.activeProfileId == original && after.profilesCount == originals.length())
        val protectedAfter = protectedProfiles(host, core, runtime, grants, after)
        originals.keys().asSequence().forEach { id ->
            val a = originals.getJSONObject(id); val b = protectedAfter.getJSONObject(id)
            for (key in listOf("content_sha256", "policy_sha256", "rules_sha256", "lifecycle_sha256", "app_scope_sha256", "catalog_summary_sha256")) check(a.getString(key) == b.getString(key))
            check(a.getLong("updated_unix_seconds") == b.getLong("updated_unix_seconds"))
            check(a.getLong("imported_unix_seconds") == b.getLong("imported_unix_seconds"))
            if (!recovery) check(a.getString("configuration_revision") == b.getString("configuration_revision"))
            val oldSlots = a.getJSONObject("grants"); val newSlots = b.getJSONObject("grants")
            check(oldSlots.length() == newSlots.length())
            oldSlots.keys().asSequence().forEach { record ->
                val old = oldSlots.getJSONObject(record); val now = newSlots.getJSONObject(record)
                check(old.getString("record_sha256") == now.getString("record_sha256"))
                if (old.getString("slot_sha256") != now.getString("slot_sha256")) check(recovery &&
                    old.getString("state") == "active" && now.getString("state") == "needs_review" &&
                    now.getString("reason") == "recovered_lineage_requires_review")
            }
        }
        check(documents(context).toString() == report.getJSONObject("original_documents").toString())
        check(preferenceHash(host.uiPreferences()) == report.getString("original_preferences_sha256"))
        val final = host.tunnelStatus()
        val diagnostics = JSONObject().put("lifecycle_state", final.lifecycle.state.name)
            .put("host_runtime_active", final.runtime.hostRuntimeActive)
            .put("ingress_active", final.runtime.ingressActive)
            .put("control_endpoint_active", final.runtime.controlEndpointActive)
            .put("service_present", AndroidVpnProcessController.activeService != null)
        fun resources(label: String, capture: () -> AndroidPlatformVpnServiceResourceEvidence?) {
            val result = runCatching(capture)
            val row = JSONObject().put("known", result.isSuccess)
            if (result.isFailure) row.put("error_class", result.exceptionOrNull()!!.javaClass.simpleName)
            else {
                val value = result.getOrNull()
                row.put("present", value != null)
                if (value != null) row.put("resource_revision", value.resourceRevision)
                    .put("declared_owner_present", value.declaredOwner != null)
                    .put("command_owner_present", value.commandOwner != null)
                    .put("monitor_owner_present", value.monitorOwner != null)
                    .put("tun_owner_present", value.tunOwner != null)
                    .put("command_server_active", value.commandServerActive)
                    .put("runtime_monitor_active", value.runtimeMonitorActive)
                    .put("tun_open", value.tunOpen)
                    .put("network_monitor_running", value.networkMonitorRunning)
                    .put("tun_generation", value.tunGeneration ?: JSONObject.NULL)
                    .put("pending_tun_generation", value.pendingTunGeneration ?: JSONObject.NULL)
                    .put("closing_tun_generation", value.closingTunGeneration ?: JSONObject.NULL)
            }
            diagnostics.put(label, row)
        }
        resources("data_plane_resources") { AndroidVpnProcessController.dataPlaneEvidenceBundle()?.resources }
        resources("native_runtime_resources") { AndroidVpnProcessController.nativeRuntimeResourceEvidence() }
        val worker = AndroidNetpilotTunnelNativeWorker.state()
        diagnostics.put("worker_operation_active", worker.operationActive)
            .put("worker_active_operation", worker.activeOperation)
            .put("worker_accepted_operations", worker.acceptedOperationCount)
            .put("worker_restart_required", worker.restartRequired)
        report.put("final_runtime_diagnostic", diagnostics)
        checkpoint(file, report, "original_data_checked_before_final_runtime_assertion")
        check((final.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING) == report.getBoolean("original_was_running"))
        if (!report.getBoolean("original_was_running")) check(!final.runtime.hostRuntimeActive && !final.runtime.ingressActive && !final.runtime.controlEndpointActive)
        report.put("cleanup", "passed").put("original_profiles_preserved", true).put("original_running_state_restored", true)
        checkpoint(file, report, "restoration_verified")
    }

    private fun protectedProfiles(host: ProductionControlV1ConnectedTestClient, core: CoreControlV1ConnectedTestClient,
        runtime: TypedRuntimeTestClient, grants: EnhancementGrantLifecycleConnectedTestClient, catalog: ListProfilesResponse): JSONObject {
        val result = JSONObject()
        catalog.profilesList.forEach { profile ->
            val config = runtime.runtimeConfig(profile.id)
            val lifecycle = core.execute(core.readEnvelope(ExecuteRequest.newBuilder().setGetProfileLifecycle(
                GetProfileLifecycleRequest.newBuilder().setProfileId(profile.id)).build())).getProfileLifecycle
            val slots = JSONObject()
            grants.readGrants(profile.id).slotsList.forEach { slot -> slots.put(slot.record.recordId, JSONObject()
                .put("record_sha256", sha256(slot.record.toByteArray()))
                .put("slot_sha256", sha256(slot.toBuilder().clearSlotRevision().build().toByteArray()))
                .put("state", slot.desiredState).put("reason", slot.reason)) }
            result.put(profile.id, JSONObject().put("content_sha256", profile.contentSha256)
                .put("catalog_summary_sha256", sha256(profile.toByteArray()))
                .put("updated_unix_seconds", profile.updatedUnixSeconds)
                .put("imported_unix_seconds", profile.importedUnixSeconds)
                .put("configuration_revision", config.configurationRevision).put("policy_sha256", sha256(config.routingPolicy.toByteArray()))
                .put("rules_sha256", sha256(RuntimeConfigResponse.newBuilder().addAllRuleOverlays(config.ruleOverlaysList).build().toByteArray()))
                .put("lifecycle_sha256", sha256(lifecycle.toBuilder().clearConfigurationRevision().clearRepairStateRevision().build().toByteArray()))
                .put("app_scope_sha256", sha256(host.appVpnScope(profile.id).scope.toByteArray())).put("grants", slots))
        }
        return result
    }

    private fun catalog(core: CoreControlV1ConnectedTestClient): ListProfilesResponse =
        core.listProfiles(ListProfilesRequest.newBuilder().setPageSize(256).build()).also {
            check(it.nextPageToken.isEmpty()) { "bounded complete original catalog required" }
        }

    private fun revokeCommand(profile: String, read: ReadEnhancementGrantsResponse, slot: EnhancementGrantSlot): ExecuteRequest =
        ExecuteRequest.newBuilder().setRevokeEnhancementGrant(RevokeEnhancementGrantRequest.newBuilder().setProfileId(profile)
            .setRecordId(slot.record.recordId).setExpectedRecordRevision(slot.record.revision)
            .setExpectedRecordSha256(slot.record.identitySha256).setExpectedSlotRevision(slot.slotRevision)
            .setExpectedCollectionRevision(read.collectionRevision)).build()

    private fun awaitSource(host: ProductionControlV1ConnectedTestClient, profile: String, artifact: String): RouteAuthoritySource {
        val until = SystemClock.elapsedRealtime() + 30_000
        do {
            val status = host.tunnelStatus()
            if (status.runtime.hasMonitor() && status.runtime.monitor.hasRouteAuthoritySource()) {
                val source = status.runtime.monitor.routeAuthoritySource
                if (source.profileId == profile && source.artifactSha256 == "sha256:$artifact" &&
                    source.ownerEpoch.matches(Regex("rm1:[0-9a-f]{32}:[1-9][0-9]*"))) return source
            }
            SystemClock.sleep(200)
        } while (SystemClock.elapsedRealtime() < until)
        error("actual native route authority source unavailable; consent cannot be synthesized")
    }

    private fun running(host: ProductionControlV1ConnectedTestClient, profile: String): TunnelStatusResponse {
        val until = SystemClock.elapsedRealtime() + 120_000
        do {
            val value = host.tunnelStatus()
            if (value.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING && value.lifecycle.profileId == profile &&
                value.lifecycle.artifactApply.state == TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_APPLIED &&
                value.runtime.hostRuntimeActive && value.runtime.ingressActive && value.runtime.controlEndpointActive) return value
            SystemClock.sleep(200)
        } while (SystemClock.elapsedRealtime() < until)
        error("isolated lifecycle VPN did not reach real applied RUNNING")
    }

    private fun stop(host: ProductionControlV1ConnectedTestClient) {
        if (host.tunnelStatus().lifecycle.state != TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED) host.stopTunnel()
        val until = SystemClock.elapsedRealtime() + 120_000
        do {
            val status = host.tunnelStatus()
            if (status.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED &&
                !status.runtime.hostRuntimeActive && !status.runtime.ingressActive && !status.runtime.controlEndpointActive) return
            SystemClock.sleep(200)
        } while (SystemClock.elapsedRealtime() < until)
        error("owned lifecycle VPN Stop did not release runtime resources")
    }

    private fun documents(context: Context): JSONObject = JSONObject().apply {
        for (path in listOf("netpilot-rule-drafts/documents.pb", "netpilot-target-intent/intent.pb")) {
            val file = File(context.noBackupFilesDir, path)
            put(path, if (file.exists()) sha256(file.readBytes()) else "absent")
        }
    }

    private fun checkpointFile(context: Context, run: String): File {
        val directory = File(context.noBackupFilesDir, "enhancement-grant-lifecycle/$run").canonicalFile
        check(directory.parentFile?.parentFile == context.noBackupFilesDir.canonicalFile)
        check(directory.isDirectory || directory.mkdirs())
        return File(directory, "checkpoint.json")
    }

    private fun checkpointExists(file: File) = file.exists() || File(file.path + ".bak").exists() || File(file.path + ".new").exists()

    private fun checkpoint(file: File, report: JSONObject, stage: String) {
        report.put("checkpoint", stage).put("updated_unix_ms", System.currentTimeMillis())
        val bytes = report.toString(2).toByteArray(Charsets.UTF_8)
        check(bytes.size <= MAX_REPORT_BYTES)
        val atomic = AtomicFile(file)
        val stream = atomic.startWrite()
        try { stream.write(bytes); atomic.finishWrite(stream) } catch (error: Throwable) { atomic.failWrite(stream); throw error }
        InstrumentationRegistry.getInstrumentation().sendStatus(2, Bundle().apply {
            putString("netpilot_enhancement_grant_checkpoint", "enhancement-grant-lifecycle/${report.getString("run_id")}/checkpoint.json")
            putString("netpilot_enhancement_grant_stage", stage)
            putBoolean("netpilot_enhancement_grant_lifecycle_passed", report.getBoolean("lifecycle_passed"))
            putString("netpilot_enhancement_grant_cleanup", report.getString("cleanup"))
        })
    }

    private fun runID(args: Bundle): String = args.getString("netpilotEnhancementGrantRunId").orEmpty().also {
        require(it.matches(Regex("[0-9a-f]{16}"))) { "fresh exact 16-hex run ID required" }
    }
    private fun fixtureHost(run: String) = "scoped-grant-$run.invalid"
    private fun fixtureYAML(run: String) = """
        mode: rule
        log-level: info
        ipv6: false
        allow-lan: false
        proxies:
          - name: $FIXTURE_NODE
            type: http
            server: 127.0.0.1
            port: 65535
        rules:
          - DOMAIN,${fixtureHost(run)},$FIXTURE_NODE
          - MATCH,REJECT
    """.trimIndent()
    private fun preferenceHash(value: UiPreferences) = sha256(value.toBuilder().clearGeneration().build().toByteArray())
    private fun differentHash(value: String): String = value.dropLast(1) + if (value.last() == '0') "1" else "0"
    private fun encoded(value: ByteArray) = Base64.encodeToString(value, Base64.NO_WRAP)
    private fun sha256(value: ByteArray) = MessageDigest.getInstance("SHA-256").digest(value).joinToString("") { "%02x".format(it.toInt() and 255) }
    private fun fileSHA256(file: File): String = file.inputStream().buffered().use { input ->
        val digest = MessageDigest.getInstance("SHA-256")
        val buffer = ByteArray(64 * 1024)
        while (true) {
            val count = input.read(buffer)
            if (count < 0) break
            digest.update(buffer, 0, count)
        }
        digest.digest().joinToString("") { "%02x".format(it.toInt() and 255) }
    }
    private companion object {
        const val FIXTURE_NODE = "GrantLifecycleProxy"
        const val MAX_REPORT_BYTES = 1024 * 1024
        val HASH = Regex("sha256:[0-9a-f]{64}")
    }
}
