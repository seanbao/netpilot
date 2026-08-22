package app.netpilot.android

import android.net.VpnService
import android.os.Bundle
import android.os.SystemClock
import android.util.Base64
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import app.netpilot.contract.v1.*
import io.nekohasekai.mihomo.Mihomo
import java.io.File
import java.util.UUID
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Assume.assumeTrue
import org.junit.Test
import org.junit.runner.RunWith

/** Dedicated P8 cold/hot read journey. No temporary/persistent repair actions. */
@RunWith(AndroidJUnit4::class)
class AndroidTargetDetailsReadJourneyInstrumentedTest {
    @Test fun coldHotTargetDetailsNeverReplayChecks() {
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val args = InstrumentationRegistry.getArguments()
        assumeTrue("dedicated preserved P8 UI only", args.getString("netpilotP8TargetDetails") == "true")
        val context = instrumentation.targetContext
        val lab = AndroidTargetLabFixture.load(context, args)
        check(lab.publicProbe != null && lab.source.optString("physical_ui_driver") == "framework" &&
            lab.source.optString("public_fault_kind") == "tls_identity" && lab.source.optBoolean("rule_shadow_check"))
        assertNull("VPN permission must already be granted", VpnService.prepare(context))
        NetpilotRuntime.setup(context)
        AndroidNetpilotCoreRuntime.ensureInitialized(context)
        val host = ProductionControlV1ConnectedTestClient(context)
        val core = CoreControlV1ConnectedTestClient(context)
        val runtime = TypedRuntimeTestClient(context)
        val catalog = core.listProfiles(ListProfilesRequest.newBuilder().setPageSize(256).build())
        check(catalog.nextPageToken.isEmpty())
        val originalProfile = catalog.profilesList.single { it.id == catalog.activeProfileId }
        check(catalog.profilesList.sortedWith(compareByDescending<ProfileSummary> { it.updatedUnixSeconds }.thenBy { it.id }).first().id == originalProfile.id) {
            "owned deletion must restore the original selection without Activate or metadata rewriting"
        }
        val originalSummaries = catalog.profilesList.associateBy { it.id }
        val originalMetadata = originalSummaries.mapValues { it.value.toBuilder().clearActive().build() }
        val originalProfiles = catalog.profilesList.associate { it.id to it.contentSha256 }
        val originalConfig = runtime.runtimeConfig(originalProfile.id)
        val preferences = host.uiPreferences()
        val original = host.tunnelStatus()
        val originalPending = host.readTargetIntentSnapshot()
        val custody = OwnedStoppedFixtureCustody(original, originalPending)
        val repairEvidence = PreservedTargetDetailsEvidence(context,
            requireNotNull(args.getString("netpilotPreservedP8Run")), lab.runID, "target_details_ui", catalog, preferences, originalPending)
        repairEvidence.let { evidence ->
            // Retain Loader's actual original file bytes, never JSONObject re-encoding.
            val loaded = File(lab.directory, "fixture.json")
            check(loaded.isFile && loaded.length() in 1..256L * 1024)
            evidence.retainLoadedFixture(loaded.readBytes(), lab.sourceSHA256)
        }
        val report = JSONObject().put("schema_version", 1).put("run_id", lab.runID)
            .put("fixture_sha256", lab.sourceSHA256).put("engine_condition", "netpilot_p8_target_details_ui")
            .put("optimization_scope", "explicit_RULE_setup_for_manual_diagnostic_only")
            .put("authorization_basis", "explicit_RULE_test_setup_not_user_repair_consent")
            .put("network_scope", "single_calibrated_public_resource_and_original_native_flow; not_generic_Internet_or_application_success")
            .put("sample_design", "real_cold_unsubmitted_UI_before_H1; hot_unknown_details_and_readonly_reopen; independent_H2; one_UI_diagnostic_TLS_content_and_real_explanation_expiry; Back_same_ticket_Query_only; explicit_Done")
            .put("P9_route_Apply_Revoke_or_persistent_save_performed", false)
            .put("original_profile_id", originalProfile.id).put("original_profile_content_sha256", originalProfile.contentSha256)
            .put("original_catalog_content_sha256", JSONObject(originalProfiles))
            .put("original_configuration_revision", originalConfig.configurationRevision)
            .put("original_policy_sha256", originalConfig.routingPolicy.policySha256)
            .put("original_preferences_sha256", targetLabSHA256(preferences.toByteArray()))
            .put("original_was_running", false).put("checkpoint", "baseline_captured_before_mutation").put("passed", false)
        // A native process abort cannot execute finally. Persist the original
        // state before the first mutation so a failed run remains recoverable
        // and never mistakes "restoration succeeded" for "was running".
        writeReport(lab, report)
        var temporaryProfile: String? = null
        var fixtureSummary: ProfileSummary? = null
        val fixtureSource = "targetlab-${lab.runID}-${UUID.randomUUID()}.yaml"
        var failure: Throwable? = null
        var originalStartRef: MutationRef? = null
        fun stoppedBeforeStart(): TunnelStatusResponse {
            check(host.uiPreferences() == preferences) {
                "preferences changed before Start; never start another profile to restore them"
            }
            return custody.beforeStart(host.tunnelStatus(), host.readTargetIntentSnapshot())
        }
        fun fixtureCatalog(): ListProfilesResponse {
            val id = checkNotNull(temporaryProfile)
            val expected = checkNotNull(fixtureSummary)
            val current = core.listProfiles(ListProfilesRequest.newBuilder().setPageSize(256).build())
            check(current.nextPageToken.isEmpty() && current.activeProfileId == id &&
                current.profilesList.map { it.id }.toSet() == originalSummaries.keys + id) {
                "fixture catalogue changed; do not mutate or delete it"
            }
            check(current.profilesList.filter { it.id != id }.associate { it.id to it.toBuilder().clearActive().build() } == originalMetadata) {
                "original full profile metadata changed; do not rewrite it"
            }
            val own = current.profilesList.single { it.id == id }
            check(own.sourceName == fixtureSource && own.contentSha256 == expected.contentSha256 &&
                own.contentSizeBytes == expected.contentSizeBytes && id !in originalSummaries) {
                "owned fixture source identity changed"
            }
            return current
        }
        try {
            repairEvidence.startWatching()
            stoppedBeforeStart()
            val yaml = lab.yaml(isolatePublicTarget = true, downloadControls = false)
            report.put("unrelated_fixture_traffic_rejected", true)
            repairEvidence.saveCallArguments(fixtureSource, yaml)
            val saved = core.saveProfile(fixtureSource, yaml)
            check(saved.profileId.isNotBlank() && saved.profileId !in originalProfiles)
            repairEvidence.coreOutcome("fixture_save", "SaveProfileResponse", saved, saved.mutation)
            temporaryProfile = saved.profileId
            fixtureSummary = core.listProfiles(ListProfilesRequest.newBuilder().setPageSize(256).build())
                .also { check(it.nextPageToken.isEmpty()) }.profilesList.single { it.id == saved.profileId }
            fixtureCatalog()
            check(originalSummaries.values.none { it.sourceName == checkNotNull(fixtureSummary).sourceName })
            report.put("owned_source_name", checkNotNull(fixtureSummary).sourceName)
            report.put("temporary_profile_id", saved.profileId).put("checkpoint", "temporary_profile_saved")
            writeReport(lab, report)
            val before = runtime.runtimeConfig(saved.profileId)
            val command = RuntimePolicyCommand.newBuilder().setEnabled(true)
                .addCandidatePaths(PathRef.newBuilder().setType(PathType.PATH_TYPE_DIRECT))
                .addCandidatePaths(PathRef.newBuilder().setType(PathType.PATH_TYPE_NODE).setName(lab.proxyName))
                .setStrategy(RuntimeStrategy.RUNTIME_STRATEGY_BALANCED).setLogLevel(RuntimeLogLevel.RUNTIME_LOG_LEVEL_DEBUG)
                .setCacheTtlSeconds(300).setSuspectThreshold(100).setProbeTimeoutMs(3000).setProbeExpected("auto").setBandwidthBytes(64 * 1024)
                .build()
            stoppedBeforeStart(); fixtureCatalog()
            val custom = UpsertCustomRoutingPolicyCommand.newBuilder()
                .setRuntimePolicy(command).setDynamicRulesEnabled(true)
                .setExpectedProfileContentSha256("sha256:" + targetLabSHA256(yaml.toByteArray()))
                .setExpectedCurrentPolicySha256(before.routingPolicy.policySha256).build()
            repairEvidence.policyCallArguments(saved.profileId, custom)
            val changed = host.upsertCustomRoutingPolicy(saved.profileId, custom)
            repairEvidence.coreOutcome("fixture_policy", "RuntimeMutationResponse", changed, changed.mutation)
            val config = runtime.runtimeConfig(saved.profileId)
            repairEvidence.let { evidence ->
                val publicTarget = checkNotNull(lab.publicProbe)
                evidence.bindFixture(saved.profileId, fixtureSource, yaml, checkNotNull(fixtureSummary), config,
                    RuntimeTargetIdentity.newBuilder().setKind("domain").setValue(publicTarget.host).setPort(443)
                        .setProtocol("tcp").setFamily("any").build())
            }
            check(config.adaptiveRoutingPolicy.optimizationEnabled)
            // Core fixture policy is the execution authority. The complete legacy
            // Host preferences remain unchanged, including smartRouting=false.
            check(config.hasRoutingPolicy())
            val policy = config.routingPolicy
            check(policy.profileId == saved.profileId && policy.mode == RoutingPolicyMode.ROUTING_POLICY_MODE_CUSTOM &&
                policy.hasDynamicRulesEnabled() && policy.dynamicRulesEnabled && policy.hasRuntimePolicy() &&
                policy.runtimePolicy.profileId == saved.profileId && policy.runtimePolicy.enabled &&
                policy.resolvedProfileContentSha256 == checkNotNull(fixtureSummary).contentSha256 &&
                Regex("sha256:[0-9a-f]{64}").matches(policy.policySha256))
            val originalPolicySHA256 = policy.policySha256
            val effectiveDynamicRules = policy.dynamicRulesEnabled
            stoppedBeforeStart(); fixtureCatalog()
            val projection = host.prepareTunnelArtifact(saved.profileId, runtime.stateVersion(config), 9090, "a".repeat(64))
            repairEvidence.retainPreparedArtifact(projection)
            val projectedPolicy = projection.routingPolicyEvidence
            check(projection.profileId == saved.profileId && projection.hasRoutingPolicyEvidence() &&
                projectedPolicy.policySha256 == originalPolicySHA256 && projectedPolicy.mode == policy.mode &&
                projectedPolicy.hasDynamicRulesEnabled() && projectedPolicy.dynamicRulesEnabled == effectiveDynamicRules &&
                projectedPolicy.profileContentSha256 == policy.resolvedProfileContentSha256 &&
                projectedPolicy.hasBuiltIn() == policy.hasBuiltIn() &&
                (!policy.hasBuiltIn() || projectedPolicy.builtIn == policy.builtIn))
            report.put("checkpoint", "temporary_artifact_prepared_before_start")
            writeReport(lab, report)
            fixtureCatalog()
            val startBaseline = stoppedBeforeStart()
            val start = custody.start(saved.profileId, startBaseline, host.readTargetIntentSnapshot()) { reviewed ->
                host.startOwnedStoppedTunnel(saved.profileId, smartRouting = effectiveDynamicRules,
                    expectedStoppedStatus = reviewed, expectedRoutingPolicySHA256 = originalPolicySHA256) { ref ->
                    check(originalStartRef == null) { "never allocate or dispatch a second fixture Start" }
                    originalStartRef = ref
                    report.put("owned_start_ref_protobuf_base64", Base64.encodeToString(ref.toByteArray(), Base64.NO_WRAP))
                        .put("owned_start_ref_origin", "actual-test-client-mutation-ref-before-dispatch-not-wire-envelope")
                    repairEvidence.retainStartRef(ref)
                    writeReport(lab, report)
                }
            }
            check(start.ref == checkNotNull(originalStartRef)) { "Start terminal did not retain its original before-dispatch ref" }
            report.put("owned_start_terminal_protobuf_base64", Base64.encodeToString(start.toByteArray(), Base64.NO_WRAP))
                .put("owned_start_baseline_protobuf_base64", Base64.encodeToString(startBaseline.toByteArray(), Base64.NO_WRAP))
            writeReport(lab, report)
            val running = running(host, saved.profileId, custody)
            val session = running.lifecycle.session.session
            val artifact = running.lifecycle.artifactApply.appliedArtifact
            check(artifact.smartRouting == effectiveDynamicRules)
            val authority = checkNotNull(AndroidNetpilotPlatformStateProcessRuntime.acquiredOrNull()).repository.snapshotAuthority()
            val applied = checkNotNull(authority.tunnelSession)
            check(applied.profileID == saved.profileId && applied.ref.token == session.ref.opaqueId)
            check(applied.ref.generation == session.ref.generation && applied.revision == session.revision)
            val appliedYaml = checkNotNull(applied.config)
            check(targetLabSHA256(appliedYaml.toByteArray()) == artifact.configSha256 && applied.configHash == artifact.configSha256)
            check(businessBinding(appliedYaml) == businessBinding(projection.configYaml))
            check(Regex("(?m)^log-level: (?:debug|'debug'|\"debug\")\\s*$").containsMatchIn(appliedYaml)) { "controlled native DEBUG logging was not applied" }
            report.put("applied_native_log_level", "debug")
            val route = route()
            val owner = checkNotNull(AndroidVpnProcessController.dataPlaneEvidenceBundle()?.resources?.declaredOwner)
            check(owner == authority.host.artifactLifecycle.applied)
            check(owner.artifact.configSHA256 == artifact.configSha256 && owner.artifact.smartRouting == effectiveDynamicRules)
            val initialNative = waitNative(1, null)
            val ownerEpoch = initialNative.getString("owner_epoch")
            check(Regex("rm1:[0-9a-f]{32}:[1-9][0-9]*").matches(ownerEpoch))
            check(initialNative.getString("profile_id") == saved.profileId)
            check(initialNative.getString("profile_content_sha256") == "sha256:" + targetLabSHA256(yaml.toByteArray()))
            val materialized = custody.owned(host.tunnelStatus())
            check(materialized.runtime.monitor.routeAuthoritySource.ownerEpoch == ownerEpoch)
            custody.bindRunning(materialized, checkNotNull(authority.host.artifactLifecycle.applied), owner)
            report.put("temporary_profile_id", saved.profileId).put("configuration_revision", config.configurationRevision)
                .put("profile_yaml_sha256", targetLabSHA256(yaml.toByteArray()))
                .put("applied_artifact_sha256", artifact.configSha256).put("applied_business_sha256", businessBinding(appliedYaml))
                .put("policy_sha256", config.adaptiveRoutingPolicy.canonicalPolicySha256)
                .put("saved_routing_policy_sha256", config.routingPolicy.policySha256).put("owner_epoch", ownerEpoch)
                .put("session_generation", session.ref.generation).put("session_revision", session.revision)
                .put("underlay_network_handle", route.networkHandle).put("initial_native_snapshot", initialNative)
                .put("checkpoint", "native_plan_observed_before_first_sample")
            writeReport(lab, report)
            AndroidTargetDetailsReadAcceptance.run(host, core, lab, saved.profileId, config.configurationRevision, report,
                checkNotNull(repairEvidence), publish = { writeReport(lab, report) },
                captureFlow = { port -> captureFlow(lab.alpha, port) }, unchanged = {
                    checkRoute(route)
                    val current = custody.owned(host.tunnelStatus())
                    check(current.lifecycle.session.session == session && current.lifecycle.artifactApply.appliedArtifact == artifact)
                    check(AndroidVpnProcessController.dataPlaneEvidenceBundle()?.resources?.declaredOwner == owner)
                    check(runtime.runtimeConfig(saved.profileId).configurationRevision == config.configurationRevision)
                })
            report.put("passed", true)
        } catch (caught: Throwable) {
            failure = caught
            report.put("failure_type", caught.javaClass.simpleName).put("failure_causes", AndroidTargetFailureEvidence.causes(caught))
            // Startup can fail before there is a business target/socket scope.
            // Capture the production monitor's read-only state before cleanup
            // removes it; do not issue a plan or run probes to manufacture one.
            runCatching {
                val runtimeState = AndroidVpnProcessController.runtimeSnapshot()
                val monitor = runtimeState.monitor
                val facts = JSONObject().put("observed_unix_ms", runtimeState.observedUnixMs)
                    .put("host_runtime_active", runtimeState.hostRuntimeActive)
                    .put("ingress_active", runtimeState.ingressActive)
                    .put("monitor_present", monitor != null)
                if (monitor != null) {
                    facts.put("connection_state", monitor.connectionState.name)
                        .put("refresh_state", monitor.adaptiveRoutePlanRefreshState.name)
                        .put("event_count", monitor.eventCount).put("snapshot_stages", monitor.snapshotStages)
                        .put("report_failures", monitor.reportFailures)
                        .put("last_error", sanitizeNetpilotLogText(monitor.lastError).take(2048))
                        .put("pending_event_batches", monitor.pendingEventBatches)
                        .put("dropped_event_batches", monitor.droppedEventBatches)
                    monitor.targetEvidence?.let { facts.put("target_admission", targetAdmissionDiagnostics(it)) }
                    monitor.adaptiveRoutePlan?.let { status ->
                        facts.put("native_installed", status.installed).put("native_generation", status.generation)
                            .put("native_owner", status.ownerEpoch).put("native_valid_until_unix_ms", status.validUntilUnixMS)
                    }
                }
                report.put("failure_runtime_monitor", facts)
            }.onFailure { report.put("failure_runtime_monitor_read", AndroidTargetFailureEvidence.causes(it)) }
            throw caught
        } finally {
            val captureFailure = run {
                val observed = runCatching { host.readTargetIntentSnapshot() }
                val closed = runCatching { repairEvidence.close(observed.getOrNull()).also { report.put("preserved_target_details_capture", it) } }
                val readError = observed.exceptionOrNull()
                if (readError != null) closed.exceptionOrNull()?.let { readError.addSuppressed(it) }
                readError ?: closed.exceptionOrNull()
            }
            captureFailure?.let { error ->
                report.put("passed", false).put("raw_capture_failure_type", error.javaClass.simpleName)
                if (failure == null) failure = error else failure!!.addSuppressed(error)
            }
            try {
                // An unsettled actor/intent retains its source before any lifecycle cleanup.
                for (name in listOf("target_details_ui")) {
                    val cleanup = report.optJSONObject(name)
                    check(cleanup == null ||
                        cleanup.optBoolean("owned_diagnostics_settled", false) &&
                        cleanup.optBoolean("owned_setup_grants_cleanup_complete", false) &&
                        cleanup.optBoolean("owned_route_mutations_cleanup_complete", false)) {
                        "retain the owned fixture while its original diagnostics or grant mutations are unresolved"
                    }
                }
                val id = temporaryProfile
                val stopped = if (id != null) {
                    fixtureCatalog()
                    // Unknown Start, a later owner or failed Stop cannot authorize another mutation.
                    val current = custody.owned(host.tunnelStatus())
                    val terminal = custody.stopOnce(current) { ownedProfile, expected ->
                        report.put("owned_stop_expected_protobuf_base64", Base64.encodeToString(expected.toByteArray(), Base64.NO_WRAP))
                        writeReport(lab, report)
                        host.stopOwnedTunnel(ownedProfile, expected)
                    }
                    report.put("owned_stop_terminal_protobuf_base64", Base64.encodeToString(terminal.toByteArray(), Base64.NO_WRAP))
                    val after = checkNotNull(AndroidNetpilotPlatformStateProcessRuntime.acquiredOrNull()).repository.snapshotAuthority()
                    val successor = OwnedStopAuthorityProof.confirm(current, custody.appliedOwner, terminal, after)
                    report.put("owned_stop_successor_protobuf_base64", Base64.encodeToString(successor.toByteArray(), Base64.NO_WRAP))
                    stoppedOwned(host, custody, current, terminal, successor)
                } else stoppedBeforeStart()
                check(!host.readTargetIntentSnapshot().hasIntent()) { "pending owner remains; do not delete the fixture" }
                check(host.uiPreferences() == preferences) {
                    "preferences changed; never Start the original profile as compensation"
                }
                id?.let {
                    val current = fixtureCatalog()
                    custody.sameStopped(host.tunnelStatus(), stopped)
                    val summary = current.profilesList.single { it.id == id }
                    val delete = ExecuteRequest.newBuilder().setDeleteProfile(DeleteProfileRequest.newBuilder().setProfileId(id)
                        .setOwner(ProfileCatalogMutationOwner.newBuilder().setCatalogStateVersion(current.stateVersion)
                            .setCatalogActiveProfileId(current.activeProfileId).setSummary(summary))).build()
                    val request = core.mutationEnvelope(delete, Operation.OPERATION_DELETE_PROFILE)
                    repairEvidence.retainDeleteRequest(request)
                    val deleted = core.execute(request).deleteProfile
                    check(deleted.profileId == id && deleted.hasMutation() && deleted.mutation.hasRef() &&
                        deleted.mutation.ref == request.mutationRef && deleted.mutation.state == MutationState.MUTATION_STATE_COMMITTED)
                    repairEvidence.coreOutcome("fixture_delete", "DeleteProfileResponse", deleted, deleted.mutation)
                }
                check(core.listProfiles().activeProfileId == originalProfile.id) {
                    "owned deletion did not restore original selection; do not rewrite user profile metadata"
                }
                // The original user profile stays stopped; no lifecycle operation restores preferences.
                custody.sameStopped(host.tunnelStatus(), stopped)
                val restored = core.listProfiles(ListProfilesRequest.newBuilder().setPageSize(256).build())
                check(restored.nextPageToken.isEmpty() && restored.activeProfileId == originalProfile.id)
                check(restored.profilesList.associateBy { it.id } == originalSummaries)
                val restoredConfig = runtime.runtimeConfig(originalProfile.id)
                check(restoredConfig.configurationRevision == originalConfig.configurationRevision && restoredConfig.routingPolicy == originalConfig.routingPolicy)
                check(host.uiPreferences() == preferences)
                custody.sameStopped(host.tunnelStatus(), stopped)
                check(!host.readTargetIntentSnapshot().hasIntent())
                report.put("temporary_profile_deleted", true).put("original_configuration_preserved", true).put("original_stopped_state_preserved", true)
            } catch (cleanup: Throwable) {
                report.put("cleanup_failure_type", cleanup.javaClass.simpleName).put("passed", false)
                if (failure != null) failure.addSuppressed(cleanup) else { failure = cleanup; throw cleanup }
            } finally {
                val finalEvidenceFailure = runCatching {
                    writeReport(lab, report)
                    val finalBytes = File(lab.directory, "android-report.json").readBytes()
                    repairEvidence.retainFinalOuterReport(finalBytes)
                    instrumentation.sendStatus(2, Bundle().apply {
                        putString("netpilot_target_report_path", "targetlab/${lab.runID}/android-report.json")
                        putString("netpilot_target_report_sha256", targetLabSHA256(finalBytes))
                        putBoolean("netpilot_p8_target_details_passed", report.optBoolean("passed"))
                    })
                }.exceptionOrNull()
                finalEvidenceFailure?.let { error ->
                    val first = failure
                    if (first == null) throw error else if (first !== error) first.addSuppressed(error)
                }
            }
            if (captureFailure != null && failure === captureFailure) throw captureFailure
        }
    }

    private fun captureFlow(target: AndroidTargetLabTarget, localPort: Int): JSONObject {
        val deadline = SystemClock.elapsedRealtime() + 2_000
        do {
            val snapshot = JSONObject(Mihomo.connectionsJSON())
            // An empty native snapshot serializes its nil slice as null. A
            // just-connected socket can precede insertion into that snapshot.
            // Wait within the existing deadline; malformed non-null data still fails.
            val connections = if (snapshot.has("connections") && snapshot.isNull("connections")) JSONArray()
                else snapshot.getJSONArray("connections")
            val matches = (0 until connections.length()).map(connections::getJSONObject).filter { connection ->
                val metadata = connection.getJSONObject("metadata")
                metadata.optString("host") == target.url.host && metadata.optInt("destinationPort") == target.url.port && metadata.optInt("sourcePort") == localPort
            }
            if (matches.isNotEmpty()) {
                check(matches.size == 1)
                val source = matches.single()
                val metadata = source.getJSONObject("metadata")
                val filtered = JSONObject()
                val keys = metadata.keys()
                while (keys.hasNext()) {
                    val key = keys.next()
                    if (key.startsWith("route") || key in setOf("host", "network", "type", "sourceIP", "sourcePort", "destinationIP", "destinationPort")) filtered.put(key, metadata.get(key))
                }
                return JSONObject().put("id", source.getString("id")).put("start", source.getString("start"))
                    .put("state", if (source.has("closedAt")) "recently_closed" else "active")
                    .apply { if (source.has("closedAt")) put("closed_at", source.getString("closedAt")) }
                    .put("rule", source.getString("rule")).put("rulePayload", source.optString("rulePayload"))
                    .put("chains", source.getJSONArray("chains")).put("metadata", filtered)
            }
            SystemClock.sleep(20)
        } while (SystemClock.elapsedRealtime() < deadline)
        error("application TCP socket did not match one live system VPN flow")
    }

    private fun waitNative(minimumGeneration: Long, owner: String?): JSONObject {
        val deadline = SystemClock.elapsedRealtime() + 30_000
        do {
            val native = JSONObject(Mihomo.routePlanSnapshotStatusJSON())
            if (native.optBoolean("installed") && native.optLong("generation") >= minimumGeneration &&
                native.optLong("valid_until_unix_ms") > System.currentTimeMillis() &&
                native.optString("owner_epoch").isNotEmpty() && (owner == null || owner == native.optString("owner_epoch"))) return native
            SystemClock.sleep(100)
        } while (SystemClock.elapsedRealtime() < deadline)
        error("production monitor did not install the current target plan generation")
    }

    private fun route(): AndroidVpnPhysicalUnderlayRuntimeSnapshot {
        val bundle = checkNotNull(AndroidVpnProcessController.dataPlaneEvidenceBundle())
        val resources = checkNotNull(bundle.resources)
        check(resources.tunOpen && !resources.selfExcludedFromVpn && resources.declaredOwner != null)
        return checkNotNull(bundle.physicalUnderlay).also { check(it.ready && it.running && !it.cleanupPending && it.networkHandle != null) }
    }
    private fun checkRoute(expected: AndroidVpnPhysicalUnderlayRuntimeSnapshot) {
        val current = route()
        check(current.networkHandle == expected.networkHandle && current.dnsServers == expected.dnsServers)
        check(current.networkRevision == expected.networkRevision && current.physicalEpoch == expected.physicalEpoch)
    }
    private fun businessBinding(yaml: String): String {
        val normalized = yaml.replace("\r\n", "\n")
        val controller = Regex("(?m)^external-controller:.*$")
        val secret = Regex("(?m)^secret:.*$")
        check(controller.findAll(normalized).count() == 1 && secret.findAll(normalized).count() == 1)
        return targetLabSHA256(secret.replace(controller.replace(normalized, "external-controller: <host>"), "secret: <host>").toByteArray())
    }
    private fun writeReport(lab: AndroidTargetLabFixture, report: JSONObject) {
        val bytes = report.toString(2).toByteArray()
        check(bytes.size <= 2 * 1024 * 1024)
        File(lab.directory, "android-report.json").writeBytes(bytes)
    }
    private fun stoppedOwned(client: ProductionControlV1ConnectedTestClient, custody: OwnedStoppedFixtureCustody,
        expected: TunnelStatusResponse, terminal: HostCommandReceipt, successor: TunnelSessionCursor): TunnelStatusResponse {
        val deadline = SystemClock.elapsedRealtime() + 120_000
        do {
            val authority = checkNotNull(AndroidNetpilotPlatformStateProcessRuntime.acquiredOrNull()).repository.snapshotAuthority()
            check(OwnedStopAuthorityProof.confirm(expected, custody.appliedOwner, terminal, authority) == successor)
            val status = client.tunnelStatus()
            check(status.lifecycle.session.hasSession() && status.lifecycle.session.session == successor) { "Stop successor changed; no later cursor is adopted" }
            if (status.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED &&
                !status.runtime.hostRuntimeActive && !status.runtime.ingressActive && !status.runtime.controlEndpointActive) {
                return custody.stoppedFromProof(status, successor, terminal)
            }
            SystemClock.sleep(200)
        } while (SystemClock.elapsedRealtime() < deadline)
        error("owned target experiment Stop did not converge; retain its fixture")
    }
    private fun running(client: ProductionControlV1ConnectedTestClient, profile: String, custody: OwnedStoppedFixtureCustody): TunnelStatusResponse {
        val deadline = SystemClock.elapsedRealtime() + 120_000
        do {
            val status = custody.owned(client.tunnelStatus())
            if (status.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING && status.lifecycle.profileId == profile &&
                status.runtime.hostRuntimeActive && status.runtime.ingressActive && status.runtime.controlEndpointActive &&
                status.lifecycle.artifactApply.state == TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_APPLIED) return status
            SystemClock.sleep(200)
        } while (SystemClock.elapsedRealtime() < deadline)
        error("target experiment VPN start did not converge")
    }
}
