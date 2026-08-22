package app.netpilot.android

import android.net.VpnService
import android.os.Bundle
import android.os.SystemClock
import android.util.Base64
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import app.netpilot.contract.v1.*
import app.netpilot.contract.v1.ExecuteRequest
import app.netpilot.contract.v1.ListProfilesRequest
import app.netpilot.contract.v1.Operation
import app.netpilot.contract.v1.ProfileCatalogMutationOwner
import app.netpilot.contract.v1.RoutingPolicyMode
import app.netpilot.contract.v1.RuntimePolicy
import app.netpilot.contract.v1.RuntimePolicyCommand
import app.netpilot.contract.v1.TunnelArtifactApplyState
import app.netpilot.contract.v1.TunnelLifecycleState
import app.netpilot.contract.v1.TunnelStatusResponse
import app.netpilot.contract.v1.UpsertCustomRoutingPolicyCommand
import java.net.HttpURLConnection
import java.net.URI
import java.io.File
import java.io.FileOutputStream
import java.security.MessageDigest
import java.util.UUID
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Assume.assumeTrue
import org.junit.Test
import org.junit.runner.RunWith

/**
 * Same-fixture ABBA observation, not a synthetic ranking benchmark or a claim of energy savings.
 * Opt in with netpilotAdaptiveComparison=true and the existing live-YAML hash/size arguments.
 * netpilotComparisonUrls is a comma-separated list of 1..4 HTTPS read-only probe endpoints.
 * The active profile must match the private asset. A temporary copy uses the standard balanced
 * policy's paths/settings; only its canonical optimization/dynamic-rule flags change between arms.
 * User profile policy, overlays, scope and subscription are never mutated by this test.
 * This owned-fixture slice requires a genuinely stopped entry. Full D5 still requires the outer
 * exact-owner RUNNING controller to stop and later restore the original user's runtime; this
 * instrumentation body cannot infer or waive the pre-instrumentation RUNNING requirement.
 */
@RunWith(AndroidJUnit4::class)
class AndroidAdaptiveRoutingComparisonInstrumentedTest {
    @Test
    fun sameFixtureAndUnderlayMeasureOffOnOnOff() {
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val args = InstrumentationRegistry.getArguments()
        assumeTrue("dedicated physical comparison only", args.getString("netpilotAdaptiveComparison") == "true")
        val fixtureHash = args.getString("netpilotLiveYamlSha256").orEmpty()
        val fixtureBytes = args.getString("netpilotLiveYamlBytes")?.toLongOrNull()
        check(fixtureHash.matches(Regex("[0-9a-f]{64}")) && fixtureBytes != null && fixtureBytes in 1..(1024 * 1024))
        val bytes = instrumentation.context.assets.open("clash-meta-android.yaml").use { it.readBytes() }
        try {
            assertEquals(fixtureBytes, bytes.size.toLong())
            assertEquals(fixtureHash, sha256(bytes))
        } finally { bytes.fill(0) }
        val targets = args.getString("netpilotComparisonUrls").orEmpty().split(',').map { URI(it) }
        check(targets.size in 1..4 && targets.all {
            it.scheme == "https" && !it.host.isNullOrBlank() && it.userInfo == null &&
                it.fragment == null && it.toString().length <= 2048
        }) { "comparison needs 1..4 HTTPS probe endpoints" }
        val context = instrumentation.targetContext
        assertNull("VPN permission must already be granted", VpnService.prepare(context))
        NetpilotRuntime.setup(context)
        AndroidNetpilotCoreRuntime.ensureInitialized(context)
        val host = ProductionControlV1ConnectedTestClient(context)
        val core = CoreControlV1ConnectedTestClient(context)
        val runtime = TypedRuntimeTestClient(context)
        val catalog = core.listProfiles(ListProfilesRequest.newBuilder().setPageSize(256).build())
        check(catalog.nextPageToken.isEmpty()) { "comparison needs a complete bounded profile catalog" }
        val profile = catalog.profilesList.singleOrNull { it.id == catalog.activeProfileId }
            ?: error("active profile must be present in the bounded catalog")
        assertEquals("active profile must be the exact private fixture", "sha256:$fixtureHash", profile.contentSha256)
        val source = core.getProfileContent(profile.id, profile.contentSha256).content
        assertEquals(fixtureHash, sha256(source.toByteArray(Charsets.UTF_8)))
        val originalProfiles = catalog.profilesList.associate { it.id to it.contentSha256 }
        val originalSummaries = catalog.profilesList.associateBy { it.id }
        val custody = OwnedDailyUseProfiles(profile.id, catalog.profilesList)
        val originalConfiguration = runtime.runtimeConfig(profile.id)
        val original = host.tunnelStatus()
        val originalPreferences = host.uiPreferences()
        val originalSmartRouting = originalPreferences.smartRouting
        val originalRunning = original.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING
        // Instrumentation restarts its target before the test body. A running user
        // VPN needs a separate authorized outer owner/restore protocol, not adoption.
        check(!originalRunning) { "ABBA fixture requires the outer original-owner controller's proven stopped boundary; never adopt/stop a running user's VPN here" }
        val emptyPending = host.readTargetIntentSnapshot()
        OwnedStoppedFixtureCustody(original, emptyPending).beforeStart(original, emptyPending)
        val shared = AndroidScopedPublicLearningInstrumentedTest()
        val grants = EnhancementGrantLifecycleConnectedTestClient(context)
        val originalDocuments = shared.documents(context).toString()
        val protectedBefore = shared.protectedProfiles(host, core, runtime, grants, catalog).toString()
        fun lifecycle(id: String) = core.execute(core.readEnvelope(ExecuteRequest.newBuilder()
            .setGetProfileLifecycle(GetProfileLifecycleRequest.newBuilder().setProfileId(id)).build())).getProfileLifecycle
        val originalLifecycles = originalSummaries.keys.associateWith(::lifecycle)
        fun desired(id: String): List<Any> {
            val config = runtime.runtimeConfig(id)
            return listOf(config.configurationRevision, config.routingPolicy, config.adaptiveRoutingPolicy,
                config.ruleOverlaysList, host.appVpnScope(id).scope)
        }
        val originalDesired = originalSummaries.keys.associateWith(::desired)
        val coreFence = OwnedRoutingComparisonCoreFence(catalog.stateVersion)
        val rows = JSONArray()
        var fixtureID: String? = null
        var fixtureDesired: List<Any>? = null
        var fixtureActive: String? = null
        var roundCustody: OwnedStoppedFixtureCustody? = null
        var roundHost: OwnedRoutingComparisonHostFence? = null
        val hostFences = mutableListOf<OwnedRoutingComparisonHostFence>()
        val frozenStatuses = linkedMapOf<OwnedRoutingComparisonHostFence, TunnelStatusResponse>()
        val frozenOwners = linkedMapOf<OwnedRoutingComparisonHostFence, AndroidTunnelArtifactOwner>()
        val runID = UUID.randomUUID().toString().replace("-", "")
        val fixtureSource = "adaptive-comparison-$runID.yaml"
        val custodyDirectory = File(context.noBackupFilesDir, "preserved-abba/$runID")
        check(!custodyDirectory.exists() && custodyDirectory.mkdirs()) { "fresh run-owned comparison evidence required" }
        check(custodyDirectory.canonicalPath.startsWith(context.noBackupFilesDir.canonicalPath + File.separator))
        android.system.Os.chmod(custodyDirectory.absolutePath, 448)
        var stoppedBaseline = original
        var underlay: Long? = null
        var dns: List<String>? = null
        var primaryFailure: Throwable? = null
        fun protobuf(value: com.google.protobuf.MessageLite?) = value?.let {
            Base64.encodeToString(it.toByteArray(), Base64.NO_WRAP)
        } ?: JSONObject.NULL
        fun publishCustody(stage: String) {
            val hostRecords = JSONArray()
            hostFences.forEach { fence ->
                val owner = frozenOwners[fence]
                val actualOwner: Any = owner?.let { JSONObject()
                    .put("cursor", protobuf(frozenStatuses[fence]?.lifecycle?.session?.session))
                    .put("artifact_sha256", it.artifact.sha256).put("artifact_bytes", it.artifact.sizeBytes)
                    .put("source_lineage", it.artifact.sourceStateVersion.lineage)
                    .put("source_generation", java.lang.Long.toUnsignedString(it.artifact.sourceStateVersion.generation))
                    .put("smart_routing", it.artifact.smartRouting) } ?: JSONObject.NULL
                hostRecords.put(JSONObject()
                    .put("original_start_ref", protobuf(fence.originalStartRef)).put("start_terminal", protobuf(fence.startTerminal))
                    .put("original_stop_ref", protobuf(fence.originalStopRef)).put("stop_terminal", protobuf(fence.stopTerminal))
                    .put("frozen_running_status", protobuf(frozenStatuses[fence])).put("actual_applied_equals_native_owner", actualOwner))
            }
            val profileRecords = JSONObject()
            originalSummaries.forEach { (id, summary) -> profileRecords.put(id, protobuf(summary)) }
            val record = JSONObject().put("schema", "netpilot.abba-owned-fixture-custody.v1").put("run", runID).put("stage", stage)
                .put("control_schema_fingerprint", SchemaMetadata.SCHEMA_FINGERPRINT)
                .put("reference_origin", "actual typed client mutation refs captured before their original dispatch; not reconstructed RequestEnvelopes")
                .put("original_profile_summaries", profileRecords).put("original_active", profile.id)
                .put("fixture", fixtureID ?: JSONObject.NULL).put("fixture_source", fixtureSource)
                .put("unresolved_core_ref", protobuf(coreFence.unresolvedMutation))
                .put("core_terminals", JSONArray(coreFence.terminalReceipts.map { protobuf(it) })).put("rounds", hostRecords)
                .put("full_running_controller_still_required", true).put("full_D5_accepted", false)
            val raw = record.toString().toByteArray(Charsets.UTF_8)
            check(raw.size <= 2 * 1024 * 1024)
            val temp = File(custodyDirectory, "custody.tmp")
            check(!temp.exists()) { "unsettled run-owned evidence write; do not dispatch another mutation" }
            FileOutputStream(temp).use { out -> out.write(raw); out.flush(); out.fd.sync() }
            android.system.Os.chmod(temp.absolutePath, 384)
            check(temp.renameTo(File(custodyDirectory, "custody.json")))
            instrumentation.sendStatus(2, Bundle().apply {
                putString("netpilot_adaptive_comparison_custody", JSONObject().put("run",runID).put("stage",stage)
                    .put("relative_path","no_backup/preserved-abba/$runID/custody.json")
                    .put("bytes",raw.size).put("sha256",sha256(raw)).toString())
            })
        }
        fun originalsUnchanged() {
            coreFence.requireKnown()
            check(originalSummaries.keys.associateWith(::lifecycle) == originalLifecycles)
            check(originalSummaries.keys.associateWith(::desired) == originalDesired)
            check(shared.documents(context).toString() == originalDocuments)
            check(host.readTargetIntentSnapshot() == emptyPending)
            check(host.uiPreferences().toBuilder().clearGeneration().build() == originalPreferences.toBuilder().clearGeneration().build())
        }
        fun stoppedStatus(): TunnelStatusResponse {
            originalsUnchanged()
            val current = host.tunnelStatus()
            OwnedStoppedFixtureCustody(stoppedBaseline, emptyPending).beforeStart(current, host.readTargetIntentSnapshot())
            val worker = AndroidNetpilotTunnelNativeWorker.state()
            check(AndroidVpnProcessController.activeService == null &&
                AndroidVpnProcessController.dataPlaneEvidenceBundle()?.resources == null &&
                AndroidVpnProcessController.nativeRuntimeResourceEvidence() == null &&
                !worker.operationActive && worker.acceptedOperationCount.toLong() == 0L && !worker.restartRequired)
            return current
        }
        fun knownCatalog(): ListProfilesResponse {
            originalsUnchanged()
            val current = shared.catalog(core)
            val id = fixtureID
            if (id == null) check(current.profilesList.associateBy { it.id } == originalSummaries)
            else {
                check(current.activeProfileId == fixtureActive) { "active selection changed outside this fixture's acknowledged mutation" }
                custody.beforeDelete(id, current.activeProfileId, current.profilesList)
                check(desired(id) == fixtureDesired) { "fixture desired configuration changed outside its exact acknowledged mutation" }
            }
            coreFence.acceptUnchangedRead(current.stateVersion)
            return current
        }
        fun acknowledgeFixture(created: Boolean) {
            coreFence.requireKnown()
            val id = checkNotNull(fixtureID)
            val first = shared.catalog(core)
            coreFence.requireAcknowledgedSnapshot(first.stateVersion)
            val configuration = desired(id)
            val after = shared.catalog(core)
            check(first == after) { "Core changed during acknowledged fixture readback" }
            coreFence.requireAcknowledgedSnapshot(after.stateVersion)
            check(after.profilesList.single { it.id == id }.sourceName == fixtureSource)
            if (created) custody.register(id, profile.contentSha256, after.activeProfileId, after.profilesList)
            else custody.changed(id, profile.contentSha256, after.activeProfileId, after.profilesList)
            fixtureDesired = configuration
            fixtureActive = after.activeProfileId
            originalsUnchanged()
            publishCustody("fixture_acknowledged")
        }
        fun mutate(command: ExecuteRequest, operation: Operation, lease: ProfileContentLease? = null): ExecuteResponse {
            stoppedStatus(); knownCatalog()
            val request = core.mutationEnvelope(command, operation, profileContentLease = lease)
            coreFence.begin(request.mutationRef)
            publishCustody("before_core_dispatch")
            val response = core.execute(request)
            val terminal = when (operation) {
                Operation.OPERATION_SAVE_PROFILE -> response.saveProfile.mutation
                Operation.OPERATION_DELETE_PROFILE -> response.deleteProfile.mutation
                else -> error("unreviewed ABBA Core mutation")
            }
            coreFence.committed(terminal)
            publishCustody("core_terminal")
            return response
        }
        fun quiesceOwnedRound() {
            coreFence.requireKnown(); knownCatalog()
            val owned = roundCustody
            if (owned != null && owned.startAttempted && !owned.stopAttempted) {
                stoppedBaseline = stopOwned(host, checkNotNull(fixtureID), owned, checkNotNull(roundHost), ::publishCustody)
            }
            if (owned != null && owned.startAttempted) checkNotNull(roundHost).requireClosed()
            // Unknown Start/Stop outcomes cannot turn a fresh status into custody.
            stoppedStatus()
        }
        try {
            stoppedStatus(); knownCatalog()
            val lease = core.stageProfileContent(source)
            var saveFailure: Throwable? = null
            try {
                val save = ExecuteRequest.newBuilder().setSaveProfile(SaveProfileRequest.newBuilder()
                    .setSourceName(fixtureSource).setContentDescriptor(lease.descriptor)
                    .setInitialRoutingPolicy(InitialRoutingPolicySelection.newBuilder().setBuiltIn(SelectBuiltInPolicyCommand.newBuilder()
                        .setRef(BuiltInPolicyRef.newBuilder().setId("smart-balanced-v1").setVersion(2))
                        .setExpectedProfileContentSha256(lease.descriptor.contentSha256)))).build()
                val saved = mutate(save, Operation.OPERATION_SAVE_PROFILE, lease).saveProfile
                check(saved.profileId.isNotBlank() && saved.profileId !in originalProfiles)
                fixtureID = saved.profileId
                acknowledgeFixture(created = true)
            } catch (failure: Throwable) { saveFailure = failure; throw failure }
            finally {
                val release = runCatching { coreFence.requireKnown(); core.releaseProfileContent(lease) }.exceptionOrNull()
                if (release != null) { if (saveFailure != null) saveFailure.addSuppressed(release) else throw release }
            }
            val comparisonProfile = checkNotNull(fixtureID)
            val baseline = runtime.runtimeConfig(comparisonProfile).routingPolicy
            assertEquals(RoutingPolicyMode.ROUTING_POLICY_MODE_BUILT_IN, baseline.mode)
            assertEquals("smart-balanced-v1", baseline.builtIn.id)
            assertEquals(2, baseline.builtIn.version)
            val baselineCommand = policyCommand(baseline.runtimePolicy)
            listOf(false, true, true, false).forEachIndexed { round, enabled ->
                quiesceOwnedRound()
                val beforeSelection = runtime.runtimeConfig(comparisonProfile)
                val command = baselineCommand.toBuilder().setEnabled(enabled).build()
                // After adoption Start.smartRouting is only a legacy Host preference. The actual
                // arm must be committed through Core's policy authority and bound to its hash.
                stoppedStatus(); knownCatalog()
                val policyMutation = host.upsertOwnedCustomRoutingPolicy(comparisonProfile, UpsertCustomRoutingPolicyCommand.newBuilder()
                    .setRuntimePolicy(command).setDynamicRulesEnabled(enabled)
                    .setExpectedProfileContentSha256(profile.contentSha256)
                    .setExpectedCurrentPolicySha256(beforeSelection.routingPolicy.policySha256).build()) {
                    coreFence.begin(it) // The exact original Host->Core request ref, before any dispatch.
                    publishCustody("before_policy_dispatch")
                }
                coreFence.committed(policyMutation.mutation)
                publishCustody("policy_terminal")
                acknowledgeFixture(created = false)
                val configurationBefore = runtime.runtimeConfig(comparisonProfile)
                val selectedPolicy = configurationBefore.routingPolicy
                assertEquals(RoutingPolicyMode.ROUTING_POLICY_MODE_CUSTOM, selectedPolicy.mode)
                assertEquals(command, policyCommand(selectedPolicy.runtimePolicy))
                assertTrue(selectedPolicy.hasDynamicRulesEnabled())
                assertEquals(enabled, selectedPolicy.dynamicRulesEnabled)
                assertTrue(configurationBefore.hasAdaptiveRoutingPolicy())
                assertTrue(configurationBefore.adaptiveRoutingPolicy.hasOptimizationEnabled())
                assertEquals(enabled, configurationBefore.adaptiveRoutingPolicy.optimizationEnabled)
                val projection = host.prepareTunnelArtifact(
                    profileID = comparisonProfile,
                    minimumStateVersion = runtime.stateVersion(configurationBefore),
                    // OP109 is pure; these placeholders never open an endpoint. The real Start
                    // supplies its own fresh controller/secret, the only normalized root fields.
                    clashPort = 9090,
                    controllerSecret = "a".repeat(64),
                )
                assertEquals(selectedPolicy.policySha256, projection.routingPolicyEvidence.policySha256)
                assertEquals(enabled, projection.routingPolicyEvidence.dynamicRulesEnabled)
                val expectedBusiness = businessConfigBinding(projection.configYaml)
                // Keep the user's Host preference constant in all arms; the canonical policy
                // above is the only authority for actual optimization and emitted dynamic rules.
                val reviewedStopped = stoppedStatus()
                val owned = OwnedStoppedFixtureCustody(reviewedStopped, emptyPending)
                val hostIntent = OwnedRoutingComparisonHostFence()
                roundCustody = owned
                roundHost = hostIntent
                hostFences += hostIntent
                val pendingBeforeStart = host.readTargetIntentSnapshot()
                val startMs = SystemClock.elapsedRealtime()
                val started = owned.start(comparisonProfile, reviewedStopped, pendingBeforeStart) {
                    host.startOwnedStoppedTunnel(comparisonProfile, originalSmartRouting, it, selectedPolicy.policySha256) { ref ->
                        hostIntent.beforeStart(ref); publishCustody("before_start_dispatch")
                    }
                }
                hostIntent.started(started)
                publishCustody("start_terminal")
                val running = waitRunning(host, comparisonProfile, started)
                val startupMs = SystemClock.elapsedRealtime() - startMs
                val artifact = running.lifecycle.artifactApply.appliedArtifact
                assertTrue(artifact.hasSmartRouting())
                assertEquals(enabled, artifact.smartRouting)
                val session = running.lifecycle.session.session
                val authority = checkNotNull(AndroidNetpilotPlatformStateProcessRuntime.acquiredOrNull())
                    .repository.snapshotAuthority()
                val appliedSession = checkNotNull(authority.tunnelSession)
                assertEquals(comparisonProfile, appliedSession.profileID)
                assertEquals(session.ref.opaqueId, appliedSession.ref.token)
                assertEquals(session.ref.generation, appliedSession.ref.generation)
                assertEquals(session.revision, appliedSession.revision)
                val appliedYaml = checkNotNull(appliedSession.config)
                val actualConfigHash = sha256(appliedYaml.toByteArray(Charsets.UTF_8))
                assertEquals(actualConfigHash, appliedSession.configHash)
                assertEquals(actualConfigHash, artifact.configSha256)
                assertEquals(artifact.sourceStateVersion, appliedSession.configCoreStateVersion?.toProto())
                assertTrue(AndroidCoreStateVersion.fromProto(artifact.sourceStateVersion, "comparison.applied_artifact")
                    .covers(AndroidCoreStateVersion.fromProto(projection.sourceStateVersion, "comparison.policy_projection")))
                // The durable Host descriptor does not persist routingPolicySha256. Bind its
                // exact applied YAML to the fenced OP109 projection instead of trusting an empty
                // optional status field or replacing it with the current mutable Core policy.
                assertEquals("applied YAML differs from the exact fenced policy projection", expectedBusiness, businessConfigBinding(appliedYaml))
                val durableOwner = checkNotNull(authority.host.artifactLifecycle.applied)
                val nativeOwner = checkNotNull(AndroidVpnProcessController.dataPlaneEvidenceBundle()?.resources?.declaredOwner)
                assertEquals(durableOwner, nativeOwner)
                assertEquals(appliedSession.ref, nativeOwner.sessionCursor.ref)
                assertEquals(appliedSession.revision, nativeOwner.sessionCursor.revision)
                assertEquals(actualConfigHash, nativeOwner.artifact.sha256)
                assertEquals(appliedYaml.toByteArray(Charsets.UTF_8).size.toLong(), nativeOwner.artifact.sizeBytes)
                assertEquals(enabled, nativeOwner.artifact.smartRouting)
                assertEquals(artifact.sourceStateVersion, nativeOwner.artifact.sourceStateVersion.toProto())
                owned.bindRunning(running, durableOwner, nativeOwner)
                frozenStatuses[hostIntent] = running; frozenOwners[hostIntent] = nativeOwner
                publishCustody("original_running_materialization")
                val initialRoute = route()
                val expectedUnderlay = underlay ?: checkNotNull(initialRoute.networkHandle).also { underlay = it }
                val expectedDns = dns ?: initialRoute.dnsServers.toList().also { dns = it }
                assertEquals("ABBA underlay changed", expectedUnderlay, initialRoute.networkHandle)
                assertEquals("ABBA DNS underlay changed", expectedDns, initialRoute.dnsServers)
                val initialMonitor = running.runtime.monitor
                val attempts = JSONArray()
                repeat(3) { repetition ->
                    targets.forEachIndexed { targetIndex, target ->
                        checkRoute(initialRoute, expectedUnderlay, expectedDns)
                        val attempt = request(target)
                        attempts.put(attempt.put("target_index", targetIndex).put("repetition", repetition))
                        checkRoute(initialRoute, expectedUnderlay, expectedDns)
                    }
                }
                // Fixed time for buffered connection evidence to settle in both arms.
                SystemClock.sleep(3_000)
                val after = owned.owned(host.tunnelStatus())
                originalsUnchanged(); knownCatalog()
                assertEquals(session, after.lifecycle.session.session)
                assertEquals(artifact, after.lifecycle.artifactApply.appliedArtifact)
                checkRoute(initialRoute, expectedUnderlay, expectedDns)
                val finalRoute = route()
                val configAfter = runtime.runtimeConfig(comparisonProfile)
                assertEquals("desired configuration changed during a round", configurationBefore.configurationRevision, configAfter.configurationRevision)
                assertEquals(selectedPolicy, configAfter.routingPolicy)
                val exactObservations = configAfter.observationsList.filter {
                    it.hasProvenance() && it.provenance.tunnelSession == session && it.provenance.tunnelArtifact == artifact
                }
                val exactMetrics = configAfter.metricSamplesList.filter {
                    it.hasProvenance() && it.provenance.tunnelSession == session && it.provenance.tunnelArtifact == artifact
                }
                val exactOwner = checkNotNull(AndroidVpnProcessController.dataPlaneEvidenceBundle()?.resources?.declaredOwner)
                assertEquals(session.ref.generation, exactOwner.sessionCursor.ref.generation)
                assertEquals(session.revision, exactOwner.sessionCursor.revision)
                assertEquals(artifact.configSha256, exactOwner.artifact.sha256)
                assertEquals(owned.appliedOwner, exactOwner)
                assertEquals(owned.appliedOwner, checkNotNull(AndroidNetpilotPlatformStateProcessRuntime.acquiredOrNull())
                    .repository.snapshotAuthority().host.artifactLifecycle.applied)
                val row = JSONObject().put("round", round + 1).put("smart_routing", enabled)
                    .put("canonical_optimization_enabled", configurationBefore.adaptiveRoutingPolicy.optimizationEnabled)
                    .put("canonical_policy_sha256", configurationBefore.adaptiveRoutingPolicy.canonicalPolicySha256)
                    .put("policy_mode", selectedPolicy.mode.name)
                    .put("fixture_sha256", fixtureHash).put("underlay_network_handle", expectedUnderlay)
                    .put("configuration_revision", configurationBefore.configurationRevision)
                    .put("artifact_sha256", artifact.configSha256)
                    .put("routing_policy_sha256", projection.routingPolicyEvidence.policySha256)
                    .put("routing_policy_proof", "Core OP109 fenced policy evidence; exact applied YAML bound below")
                    .put("business_config_sha256", expectedBusiness.sha256)
                    .put("business_config_bytes", expectedBusiness.sizeBytes)
                    .put("normalized_host_fields", JSONArray(listOf("external-controller", "secret")))
                    .put("session_generation", session.ref.generation).put("session_revision", session.revision)
                    .put("startup_ms", startupMs).put("requests", attempts)
                    .put("socket_route_attempts", finalRoute.socketRouteTelemetry.totalAttemptCount - initialRoute.socketRouteTelemetry.totalAttemptCount)
                    .put("probe_run", after.runtime.monitor.probeRun - initialMonitor.probeRun)
                    .put("probe_queued", after.runtime.monitor.probeQueued - initialMonitor.probeQueued)
                    .put("metric_samples_reported", after.runtime.monitor.metricSamplesReported - initialMonitor.metricSamplesReported)
                    .put("exact_observations_in_last_200", exactObservations.size)
                    .put("exact_metrics_in_last_200", exactMetrics.size)
                    .put("metric_attempt_sources", JSONObject(exactMetrics.groupingBy { it.attemptSource.name }.eachCount()))
                rows.put(row)
                instrumentation.sendStatus(2, Bundle().apply { putString("netpilot_adaptive_comparison_round", row.toString()) })
            }
        } catch (failure: Throwable) {
            primaryFailure = failure
            throw failure
        } finally {
            try {
                quiesceOwnedRound()
                fixtureID?.let { id ->
                    val current = knownCatalog()
                    val summary = custody.beforeDelete(id, current.activeProfileId, current.profilesList)
                    stoppedStatus()
                    val delete = ExecuteRequest.newBuilder().setDeleteProfile(DeleteProfileRequest.newBuilder()
                        .setProfileId(id).setOwner(ProfileCatalogMutationOwner.newBuilder()
                            .setCatalogStateVersion(current.stateVersion).setCatalogActiveProfileId(current.activeProfileId)
                            .setSummary(summary))).build()
                    val deleted = mutate(delete, Operation.OPERATION_DELETE_PROFILE).deleteProfile
                    check(deleted.profileId == id)
                    val afterDelete = shared.catalog(core)
                    coreFence.requireAcknowledgedSnapshot(afterDelete.stateVersion)
                    custody.deleted(id, afterDelete.activeProfileId, afterDelete.profilesList)
                    fixtureID = null; fixtureDesired = null; fixtureActive = null
                }
                val afterCatalog = shared.catalog(core)
                custody.complete(afterCatalog.activeProfileId, afterCatalog.profilesList)
                originalsUnchanged()
                assertEquals(protectedBefore, shared.protectedProfiles(host, core, runtime, grants, afterCatalog).toString())
                assertEquals(originalSummaries, afterCatalog.profilesList.associateBy { it.id })
                val restored = runtime.runtimeConfig(profile.id)
                assertEquals("user desired configuration must remain unchanged", originalConfiguration.configurationRevision, restored.configurationRevision)
                assertEquals("restore the complete user policy, including mode/template/hash", originalConfiguration.routingPolicy, restored.routingPolicy)
                assertEquals(originalPreferences.toBuilder().clearGeneration().build(), host.uiPreferences().toBuilder().clearGeneration().build())
                stoppedStatus()
                assertEquals(originalRunning, host.tunnelStatus().lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING)
                publishCustody("complete_owned_fixture_cleanup")
            } catch (cleanup: Throwable) {
                if (primaryFailure != null) primaryFailure.addSuppressed(cleanup)
                else { primaryFailure = cleanup; throw cleanup }
            } finally {
                try { publishCustody("final_original_outcomes") }
                catch (evidenceFailure: Throwable) { if (primaryFailure != null) primaryFailure.addSuppressed(evidenceFailure) else throw evidenceFailure }
            }
        }
        val report = JSONObject().put("order", "ABBA").put("rows", rows)
            .put("comparison_profile", "temporary exact YAML copy; standard smart-balanced-v1 version 2 paths/settings; canonical custom off/on toggles")
            .put("original_configuration_preserved", true).put("temporary_profile_deleted", true)
            .put("original_routing_policy_sha256", originalConfiguration.routingPolicy.policySha256)
            .put("original_host_smart_routing", originalSmartRouting).put("original_running_state_restored", JSONObject.NULL)
            .put("fixture_entry_stopped_state_preserved", true)
            .put("original_running_state_scope", "fixture-entry STOPPED only; outer original RUNNING restoration still required")
            .put("full_running_controller_required", true).put("full_D5_accepted", false).put("custody_run", runID)
            .put("request_attempts_per_target_per_round", 3)
            .put("latency_definition", "GET through response headers and first body byte; one attempt; no redirect; no retry")
            .put("energy", "not_measured")
            .put("limitations", "Short sequential sample of standard-policy fixture copy, excluding user overlays/scope/subscription; fixed order; natural learning/cache retained within the copy and reflected in artifact hashes; no assumed benefit. Exact observations/metrics are bounded windows, not exhaustive attempt counts.")
        instrumentation.sendStatus(2, Bundle().apply { putString("netpilot_adaptive_comparison", report.toString()) })
    }

    private fun policyCommand(policy: RuntimePolicy): RuntimePolicyCommand {
        check(policy.hasEnabled()) { "canonical runtime policy omitted enabled presence" }
        return RuntimePolicyCommand.newBuilder().setEnabled(policy.enabled)
            .addAllCandidatePaths(policy.candidatePathsList).setStrategy(policy.strategy).setLogLevel(policy.logLevel)
            .setCacheTtlSeconds(policy.cacheTtlSeconds).setSuspectThreshold(policy.suspectThreshold)
            .setProbeTimeoutMs(policy.probeTimeoutMs).setProbeExpected(policy.probeExpected)
            .setBandwidthBytes(policy.bandwidthBytes).build()
    }

    /** Same strict two-field binding used by the existing live-YAML production acceptance. */
    private fun businessConfigBinding(config: String): BusinessConfigBinding {
        val normalizedNewlines = config.replace("\r\n", "\n")
        val controllerLines = ROOT_CONTROLLER_LINE.findAll(normalizedNewlines).toList()
        val secretLines = ROOT_SECRET_LINE.findAll(normalizedNewlines).toList()
        check(controllerLines.size == 1 && secretLines.size == 1) {
            "comparison artifact must have exactly one root controller and secret"
        }
        val controller = unquoteRootScalar(controllerLines.single().groupValues[1])
        val port = LOOPBACK_CONTROLLER.matchEntire(controller)?.groupValues?.get(1)?.toIntOrNull()
        check(port != null && port in 1..65_535) { "comparison artifact controller is not a usable loopback endpoint" }
        check(HOST_SECRET.matches(unquoteRootScalar(secretLines.single().groupValues[1]))) {
            "comparison artifact secret is not a canonical Host secret"
        }
        val normalized = ROOT_SECRET_LINE.replace(
            ROOT_CONTROLLER_LINE.replace(normalizedNewlines, "external-controller: <netpilot-host-dynamic-controller>"),
            "secret: <netpilot-host-dynamic-secret>",
        ).toByteArray(Charsets.UTF_8)
        return BusinessConfigBinding(sha256(normalized), normalized.size)
    }

    private fun unquoteRootScalar(value: String): String {
        val trimmed = value.trim()
        return if (trimmed.length >= 2 &&
            ((trimmed.first() == '"' && trimmed.last() == '"') ||
                (trimmed.first() == '\'' && trimmed.last() == '\''))) {
            trimmed.substring(1, trimmed.lastIndex)
        } else trimmed
    }

    private data class BusinessConfigBinding(val sha256: String, val sizeBytes: Int)

    private companion object {
        val ROOT_CONTROLLER_LINE = Regex("(?m)^external-controller:\\s*([^\\r\\n#]+?)\\s*$")
        val ROOT_SECRET_LINE = Regex("(?m)^secret:\\s*([^\\r\\n#]+?)\\s*$")
        val LOOPBACK_CONTROLLER = Regex("127\\.0\\.0\\.1:([0-9]{1,5})")
        val HOST_SECRET = Regex("[0-9a-f]{64}")
    }

    private fun request(target: URI): JSONObject {
        val began = SystemClock.elapsedRealtimeNanos()
        var connection: HttpURLConnection? = null
        return try {
            connection = target.toURL().openConnection() as HttpURLConnection
            connection.connectTimeout = 15_000
            connection.readTimeout = 20_000
            connection.instanceFollowRedirects = false
            connection.useCaches = false
            connection.setRequestProperty("Connection", "close")
            connection.setRequestProperty("Cache-Control", "no-cache")
            val code = connection.responseCode
            if (code in 200..399) connection.inputStream.use { it.read() }
            JSONObject().put("success", code in 200..399).put("http_status", code)
                .put("elapsed_ms", (SystemClock.elapsedRealtimeNanos() - began) / 1_000_000.0)
        } catch (failure: Exception) {
            JSONObject().put("success", false).put("failure_type", failure.javaClass.simpleName)
                .put("elapsed_ms", (SystemClock.elapsedRealtimeNanos() - began) / 1_000_000.0)
        } finally { connection?.disconnect() }
    }

    private fun route(): AndroidVpnPhysicalUnderlayRuntimeSnapshot {
        val bundle = checkNotNull(AndroidVpnProcessController.dataPlaneEvidenceBundle())
        val resources = checkNotNull(bundle.resources)
        check(resources.tunOpen && !resources.selfExcludedFromVpn && resources.declaredOwner != null)
        val route = checkNotNull(bundle.physicalUnderlay)
        check(route.ready && route.running && !route.cleanupPending && route.networkHandle != null)
        return route
    }

    private fun checkRoute(initial: AndroidVpnPhysicalUnderlayRuntimeSnapshot, handle: Long, dns: List<String>) {
        val current = route()
        assertEquals(handle, current.networkHandle)
        assertEquals(dns, current.dnsServers)
        assertEquals("network changed within comparison round", initial.networkRevision, current.networkRevision)
        assertEquals("physical runtime changed within comparison round", initial.physicalEpoch, current.physicalEpoch)
    }

    private fun stopOwned(client: ProductionControlV1ConnectedTestClient, profile: String,
        custody: OwnedStoppedFixtureCustody, original: OwnedRoutingComparisonHostFence,
        publish: (String) -> Unit): TunnelStatusResponse {
        val expected = custody.owned(client.tunnelStatus())
        val applied = custody.appliedOwner
        val repository = checkNotNull(AndroidNetpilotPlatformStateProcessRuntime.acquiredOrNull()).repository
        check(repository.snapshotAuthority().host.artifactLifecycle.applied == applied &&
            AndroidVpnProcessController.dataPlaneEvidenceBundle()?.resources?.declaredOwner == applied) {
            "original audited Native/Host materialization changed; no Stop is authorized"
        }
        val terminal = custody.stopOnce(expected) { id, status ->
            check(id == profile)
            client.stopOwnedTunnel(id, status) { ref -> original.beforeStop(ref); publish("before_stop_dispatch") }
        }
        original.stopped(terminal); publish("stop_terminal")
        val successor = OwnedStopAuthorityProof.confirm(expected, applied, terminal, repository.snapshotAuthority())
        val deadline = SystemClock.elapsedRealtime() + 120_000
        do {
            val authority = repository.snapshotAuthority()
            check(OwnedStopAuthorityProof.confirm(expected, applied, terminal, authority) == successor)
            val status = client.tunnelStatus()
            check(status.lifecycle.session.hasSession() && status.lifecycle.session.session == successor)
            val worker = AndroidNetpilotTunnelNativeWorker.state()
            if (status.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED &&
                !status.runtime.hostRuntimeActive && !status.runtime.ingressActive && !status.runtime.controlEndpointActive &&
                AndroidVpnProcessController.activeService == null &&
                AndroidVpnProcessController.dataPlaneEvidenceBundle()?.resources == null &&
                AndroidVpnProcessController.nativeRuntimeResourceEvidence() == null &&
                !worker.operationActive && worker.acceptedOperationCount.toLong() == 0L && !worker.restartRequired) {
                return custody.stoppedFromProof(status, successor, terminal)
            }
            SystemClock.sleep(200)
        } while (SystemClock.elapsedRealtime() < deadline)
        error("comparison exact owned Stop did not converge; no cleanup replay")
    }

    private fun waitRunning(client: ProductionControlV1ConnectedTestClient, profile: String,
        terminal: HostCommandReceipt): TunnelStatusResponse {
        val deadline = SystemClock.elapsedRealtime() + 120_000
        do {
            val status = client.tunnelStatus()
            check(status.lifecycle.session.hasSession() && status.lifecycle.session.session == terminal.tunnelSession &&
                status.lifecycle.hostStateVersion.lineage == terminal.hostStateVersion.lineage &&
                java.lang.Long.compareUnsigned(status.lifecycle.hostStateVersion.generation, terminal.hostStateVersion.generation) >= 0) {
                "comparison Start materialized another cursor; never adopt the later owner"
            }
            if (status.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING &&
                status.lifecycle.profileId == profile && status.runtime.hostRuntimeActive && status.runtime.ingressActive &&
                status.runtime.controlEndpointActive && status.lifecycle.artifactApply.state == TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_APPLIED) return status
            SystemClock.sleep(200)
        } while (SystemClock.elapsedRealtime() < deadline)
        error("comparison original Start did not converge; no cleanup adoption")
    }

    private fun sha256(bytes: ByteArray): String = MessageDigest.getInstance("SHA-256").digest(bytes)
        .joinToString("") { "%02x".format(it.toInt() and 255) }
}
