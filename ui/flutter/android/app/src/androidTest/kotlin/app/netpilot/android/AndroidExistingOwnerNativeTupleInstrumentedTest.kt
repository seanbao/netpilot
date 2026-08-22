package app.netpilot.android

import android.net.VpnService
import android.os.Bundle
import android.os.Process
import android.os.SystemClock
import android.system.Os
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import app.netpilot.contract.v1.*
import io.nekohasekai.mihomo.Mihomo
import io.nekohasekai.netpilot.Netpilot
import java.io.File
import java.nio.file.Files
import java.nio.file.StandardOpenOption
import java.security.MessageDigest
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assume.assumeTrue
import org.junit.Test
import org.junit.runner.RunWith

/** Opt-in Native tuple observer. Root independently owns and proves ordinary UI Start/Stop. */
@RunWith(AndroidJUnit4::class)
class AndroidExistingOwnerNativeTupleInstrumentedTest {
    @Test fun ordinaryUiOwnerHasExactCurrentNativeInstallationTuple() {
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val args = InstrumentationRegistry.getArguments()
        assumeTrue("explicit existing-owner observation only", args.getString("netpilotExistingOwnerTuple") == "true")
        val run = checkNotNull(args.getString("netpilotExistingOwnerTupleRun"))
        val profile = checkNotNull(args.getString("netpilotExistingOwnerTupleProfile"))
        check(run.matches(Regex("[0-9a-f]{16}")) && profile.matches(Regex("profile_[0-9a-f]{32}")))
        check(args.getString("netpilotExistingOwnerTupleAwaitUiStop") == "true" &&
            args.getString("netpilotExistingOwnerTupleDriveOrdinaryUi") != "true") {
            "explicit read-only observer required; Root independently drives and proves ordinary UI Start/Stop"
        }
        val sourceName = checkNotNull(args.getString("netpilotExistingOwnerTupleSourceName"))
        check(sourceName.isNotBlank() && sourceName.length <= 1_024 && '\u0000' !in sourceName)
        val context = instrumentation.targetContext
        val root = File(context.noBackupFilesDir, "existing-owner-native-tuple")
        check(root.canonicalFile.parentFile == context.noBackupFilesDir.canonicalFile)
        check(!Files.isSymbolicLink(root.toPath()) && (root.isDirectory || root.mkdir()))
        Os.chmod(root.absolutePath, 0b111000000)
        val directory = File(root, run)
        check(!directory.exists() && directory.mkdir()); Os.chmod(directory.absolutePath, 0b111000000)
        val files = JSONArray()
        fun retain(name: String, raw: ByteArray) {
            check(name.matches(Regex("[-a-z0-9.]+")) && raw.size in 1..4*1024*1024)
            val file = File(directory, name)
            Files.write(file.toPath(), raw, StandardOpenOption.CREATE_NEW, StandardOpenOption.WRITE)
            Os.chmod(file.absolutePath, 0b110000000)
            files.put(JSONObject().put("name", name).put("bytes", raw.size).put("sha256", sha(raw)))
        }
        fun retainJSON(name: String, value: JSONObject) = retain(name, (value.toString()+"\n").toByteArray())
        val report = JSONObject().put("schema_version", 1).put("run_id", run).put("expected_profile_id", profile)
            .put("pid", Process.myPid()).put("started_unix_ms", System.currentTimeMillis()).put("files", files)
            .put("capture_passed", false).put("runtime_stopped_observed", false).put("whole_P04", false)
            .put("expected_source_name", sourceName).put("ordinary_ui_driver", "external_Root_action_and_pixel_join_required")
            .put("observer_issued_ui_actions", false).put("ordinary_ui_proof_external", true)
            .put("scope", "read-only Native/Core-built/Host/Core tuple; Root must independently join ordinary UI actions, screenshots, system VPN UID and the same captured session; no direct Start/Stop/OP133/build/publication")
        var failure: Throwable? = null
        var capturedOwner: MonitorCapture? = null
        fun ownerStatus(label: String): TunnelStatusResponse {
            val composition = checkNotNull(AndroidNetpilotPlatformStateProcessRuntime.acquiredOrNull())
            val reads = AndroidRepositoryControlV1PlatformStateReadProviders(composition.repository,
                AndroidVpnProcessController::runtimeSnapshot, AndroidVpnProcessController::hasRuntimeSession)
            return AndroidTunnelStatusProjector.project(reads.tunnelStatus()).also { retain("$label-host-status.pb", it.toByteArray()) }
        }
        // Only the resource controller's explicit in-flight/raced-read states
        // are retryable observations. Identity, source and other failures escape.
        fun stableResources(): Pair<Boolean, AndroidVpnServiceDataPlaneEvidenceBundle?> = try {
            true to AndroidVpnProcessController.dataPlaneEvidenceBundle()
        } catch (error: IllegalStateException) {
            if (error.message == "VpnService resource mutation is still in flight" ||
                error.message == "VpnService resource snapshot raced a physical-resource mutation") false to null
            else throw error
        }
        fun awaitStableResources(until: Long): AndroidVpnServiceDataPlaneEvidenceBundle? {
            while (true) {
                check(SystemClock.elapsedRealtime() < until && !Thread.currentThread().isInterrupted) { "original resource observation deadline exhausted" }
                val (known, bundle) = stableResources()
                check(SystemClock.elapsedRealtime() < until && !Thread.currentThread().isInterrupted) { "original resource observation deadline exhausted" }
                if (known) return bundle
                SystemClock.sleep(minOf(100L, maxOf(0L, until-SystemClock.elapsedRealtime())))
            }
        }
        var admittedOwner: MonitorCapture? = null
        try {
            check(AndroidVpnProcessController.activeService == null) { "start observer before the ordinary UI Start" }
            val initial = AndroidVpnProcessController.runtimeSnapshot()
            check(initial.hostRuntimeActive != true && initial.ingressActive != true && initial.controlEndpointActive != true)
            check(VpnService.prepare(context) == null) { "existing VPN consent is required; observer cannot request it" }
            val mainSHA = sha(File(context.applicationInfo.sourceDir).readBytes())
            val testSHA = sha(File(instrumentation.context.applicationInfo.sourceDir).readBytes())
            check(mainSHA == args.getString("netpilotExistingOwnerTupleMainSha256"))
            check(testSHA == args.getString("netpilotExistingOwnerTupleTestSha256"))
            report.put("main_apk_sha256", mainSHA).put("test_apk_sha256", testSHA)
            retainJSON("ready.json", JSONObject().put("run_id", run).put("pid", Process.myPid()).put("state", "awaiting_external_ordinary_UI_Start"))
            instrumentation.sendStatus(2, Bundle().apply { putString("netpilot_existing_owner_tuple", "ready:$run") })
            val readyDeadline = SystemClock.elapsedRealtime()+90_000
            while (true) {
                check(SystemClock.elapsedRealtime() < readyDeadline && !Thread.currentThread().isInterrupted) { "ordinary UI running installation unavailable" }
                val runtime = AndroidVpnProcessController.runtimeSnapshot()
                check(SystemClock.elapsedRealtime() < readyDeadline && !Thread.currentThread().isInterrupted) { "ordinary UI running installation unavailable" }
                if (runtime.hostRuntimeActive == true && runtime.ingressActive == true && runtime.controlEndpointActive == true &&
                    runtime.monitor?.adaptiveRoutePlan?.installed == true) {
                    val composition = checkNotNull(AndroidNetpilotPlatformStateProcessRuntime.acquiredOrNull())
                    val reads = AndroidRepositoryControlV1PlatformStateReadProviders(composition.repository,
                        AndroidVpnProcessController::runtimeSnapshot, AndroidVpnProcessController::hasRuntimeSession)
                    val status = AndroidTunnelStatusProjector.project(reads.tunnelStatus())
                    val owner = captureMonitor()
                    val expected = checkNotNull(owner.request.artifactOwner)
                    val session = checkNotNull(owner.request.sessionRef)
                    check(status.lifecycle.profileId == profile && AndroidVpnProcessController.activeService === owner.service &&
                        status.lifecycle.session.session.ref.opaqueId == session.token && status.lifecycle.session.session.ref.generation == session.generation) {
                        "startup Profile/session owner mismatch"
                    }
                    val apply = status.lifecycle.artifactApply
                    check(apply.hasDesiredArtifact() && apply.desiredArtifact.configSha256 == expected.artifact.configSHA256 &&
                        apply.desiredArtifact.sourceStateVersion == expected.artifact.sourceStateVersion.toProto() &&
                        apply.desiredArtifact.smartRouting == expected.artifact.smartRouting) { "startup artifact owner mismatch" }
                    check(status.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STARTING ||
                        status.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING) { "startup lifecycle is no longer this Start" }
                    if (status.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING) {
                        check(apply.hasAppliedArtifact() && apply.appliedArtifact == apply.desiredArtifact) { "running artifact is not the exact committed desired owner" }
                        val (known, bundle) = stableResources()
                        if (known) {
                            val physical = checkNotNull(checkNotNull(bundle).resources)
                            check(physical.resourceRevision >= 0 && physical.resourceRevision % 2L == 0L &&
                                physical.requireCompleteOwner() == expected) { "startup physical owner mismatch" }
                            check(AndroidVpnProcessController.activeService === owner.service &&
                                captureMonitor().let { it.service === owner.service && it.entry === owner.entry && it.request == owner.request && it.lease == owner.lease }) {
                                "startup owner changed during coherent admission"
                            }
                            check(SystemClock.elapsedRealtime() < readyDeadline && !Thread.currentThread().isInterrupted) { "ordinary UI running installation unavailable" }
                            retain("ready-committed-host-status.pb", status.toByteArray())
                            retainJSON("ready-stable-resources.json", resources(checkNotNull(bundle)))
                            admittedOwner = owner
                            break
                        }
                    }
                }
                SystemClock.sleep(minOf(100L, maxOf(0L, readyDeadline-SystemClock.elapsedRealtime())))
            }
            val deadline = SystemClock.elapsedRealtime()+10_000
            val composition = checkNotNull(AndroidNetpilotPlatformStateProcessRuntime.acquiredOrNull())
            val hostReads = AndroidRepositoryControlV1PlatformStateReadProviders(composition.repository,
                AndroidVpnProcessController::runtimeSnapshot, AndroidVpnProcessController::hasRuntimeSession)
            fun host(label: String): TunnelStatusResponse = AndroidTunnelStatusProjector.project(hostReads.tunnelStatus()).also {
                retain("$label-host-status.pb", it.toByteArray())
                check(it.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING && it.lifecycle.profileId == profile)
                check(it.runtime.hostRuntimeActive && it.runtime.ingressActive && it.runtime.controlEndpointActive)
            }
            fun config(label: String): RuntimeConfigResponse {
                val remaining = deadline-SystemClock.elapsedRealtime(); check(remaining > 0)
                val request = RequestEnvelope.newBuilder().setProtocolVersion(AndroidControlV1Dispatcher.PROTOCOL_VERSION)
                    .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT).setRequestId("p04:$run:$label")
                    .setDeadlineUnixMs(System.currentTimeMillis()+minOf(5_000L, remaining))
                    .setExecute(ExecuteRequest.newBuilder().setGetRuntimeConfig(RuntimeConfigRequest.newBuilder()
                        .setProfileId(profile).setObservationLimit(1).setMetricSampleLimit(1).setChangeHistoryLimit(1))).build()
                retain("$label-core-request.pb", request.toByteArray())
                val raw = Netpilot.executeCoreControlV1(request.toByteArray()) // No ensureInitialized/acquire/Build.
                retain("$label-core-response.pb", raw)
                val response = ResponseEnvelope.parseFrom(raw)
                check(response.protocolVersion == request.protocolVersion && response.schemaFingerprint == request.schemaFingerprint &&
                    response.requestId == request.requestId && response.hasCompletedUnixMs() && response.completedUnixMs > 0 &&
                    !response.hasError() && response.hasExecute() && response.execute.hasGetRuntimeConfig()) { "unknown or failed current Core read" }
                check(SystemClock.elapsedRealtime() < deadline)
                return response.execute.getRuntimeConfig.also { check(it.profileId == profile && it.hasStateVersion()) }
            }
            val before = captureMonitor()
            val admitted = checkNotNull(admittedOwner)
            check(before.service === admitted.service && before.entry === admitted.entry && before.request == admitted.request && before.lease == admitted.lease) {
                "captured owner differs from coherent startup admission"
            }
            capturedOwner = before
            retainJSON("before-core-install-expectation.json", before.json())
            val hostBefore = host("before")
            val configBefore = config("before")
            val networkBefore = checkNotNull(AndroidRoutingNetworkContextAuthority.snapshot())
            retain("before-network.pb", networkBefore.toProto().toByteArray())
            val resourcesBefore = checkNotNull(AndroidVpnProcessController.dataPlaneEvidenceBundle())
            retainJSON("before-service-resources.json", resources(resourcesBefore))
            val ownerRaw = Mihomo.routeAuthorityOwnerJSON()
            retain("native-owner.json", ownerRaw.toByteArray())
            val nativeRaw = Mihomo.routePlanSnapshotStatusJSON()
            retain("native-plan-status.json", nativeRaw.toByteArray())
            val native = JSONObject(nativeRaw)
            val owner = JSONObject(ownerRaw)
            check(owner.keys().asSequence().toSet() == setOf("owner_epoch", "artifact_sha256", "native_runtime_token"))
            check(owner.getString("native_runtime_token").isNotBlank())
            val expected = before.expectation
            check(native.get("installed") == true && native.getLong("valid_until_unix_ms") > System.currentTimeMillis())
            val fields = expectedFields(expected)
            for (key in fields.keys().asSequence()) {
                val wanted = fields.get(key)
                check(if (wanted is Number) native.get(key) is Number && native.getLong(key) == wanted.toLong() else native.get(key) == wanted) { "Native installation mismatch at $key" }
            }
            check(native.getString("profile_content_sha256") == configBefore.profileContentSha256)
            check(native.getString("policy_sha256") == configBefore.adaptiveRoutingPolicy.canonicalPolicySha256)
            check(before.configurationRevision == configBefore.configurationRevision && before.sourceVersion.lineage == configBefore.stateVersion.lineage &&
                before.sourceVersion.generation <= configBefore.stateVersion.generation && expected.generation >= before.sourceVersion.generation)
            check(expected.profileID == profile && expected.androidNetworkGeneration == networkBefore.androidNetworkGeneration &&
                expected.networkGeneration == networkBefore.revision && before.keyNetwork == listOf(networkBefore.androidNetworkGeneration,
                    networkBefore.revision, networkBefore.dnsEpoch, networkBefore.routeEpoch))
            val apply = hostBefore.lifecycle.artifactApply
            check(apply.hasDesiredArtifact() && apply.hasAppliedArtifact() && apply.desiredArtifact == apply.appliedArtifact)
            val artifact = apply.appliedArtifact
            val source = hostBefore.runtime.monitor.routeAuthoritySource
            check(source.profileId == profile && source.ownerEpoch == owner.getString("owner_epoch") &&
                source.ownerEpoch == before.expectedOwnerEpoch &&
                source.artifactSha256 == owner.getString("artifact_sha256") && source.artifactSha256 == "sha256:"+artifact.configSha256 &&
                native.getString("owner_epoch") == source.ownerEpoch)
            val projected = hostBefore.runtime.monitor.adaptiveRoutePlan
            check(projected.hasInstalled() && projected.installed && projected.profileId == profile && projected.generation == expected.generation &&
                projected.planCount == expected.planCount && projected.droppedPlanCount == expected.droppedPlanCount &&
                projected.profileContentSha256 == configBefore.profileContentSha256 && projected.canonicalPolicySha256 == expected.policySHA256 &&
                projected.networkContextId == expected.networkContextID && projected.validUntilUnixMs > System.currentTimeMillis())
            val owned = checkNotNull(resourcesBefore.resources)
            val declared = checkNotNull(owned.declaredOwner)
            check(owned.tunOpen && owned.commandServerActive && owned.runtimeMonitorActive && !owned.selfExcludedFromVpn)
            check(declared == before.request.artifactOwner && before.request.sessionRef == declared.sessionCursor.ref &&
                before.request.profileID == profile && declared.artifact.configSHA256 == artifact.configSha256 &&
                artifact.hasSmartRouting() && declared.artifact.smartRouting == artifact.smartRouting &&
                declared.artifact.sourceStateVersion.toProto() == artifact.sourceStateVersion &&
                declared.sessionCursor.ref.token == hostBefore.lifecycle.session.session.ref.opaqueId &&
                declared.sessionCursor.ref.generation == hostBefore.lifecycle.session.session.ref.generation &&
                declared.sessionCursor.revision == hostBefore.lifecycle.session.session.revision &&
                declared.sessionCursor.updatedUnixMs == hostBefore.lifecycle.session.session.updatedUnixMs)
            check(owned.tunOwner == declared.sessionCursor.ref && owned.commandOwner == declared.sessionCursor.ref && owned.monitorOwner == declared.sessionCursor.ref)
            val ownerAfterRaw = Mihomo.routeAuthorityOwnerJSON(); retain("native-owner-after.json", ownerAfterRaw.toByteArray())
            val nativeAfterRaw = Mihomo.routePlanSnapshotStatusJSON(); retain("native-plan-status-after.json", nativeAfterRaw.toByteArray())
            val after = captureMonitor(); retainJSON("after-core-install-expectation.json", after.json())
            val hostAfter = host("after"); val configAfter = config("after")
            val networkAfter = checkNotNull(AndroidRoutingNetworkContextAuthority.snapshot()); retain("after-network.pb", networkAfter.toProto().toByteArray())
            val resourcesAfter = checkNotNull(AndroidVpnProcessController.dataPlaneEvidenceBundle()); retainJSON("after-service-resources.json", resources(resourcesAfter))
            check(before.service === after.service && before.entry === after.entry && before.monitor === after.monitor && before.request == after.request &&
                before.lease == after.lease && before.expectation == after.expectation && before.sourceVersion == after.sourceVersion &&
                before.configurationRevision == after.configurationRevision && before.keyNetwork == after.keyNetwork &&
                before.authorityEpoch == after.authorityEpoch && before.expectedOwnerEpoch == after.expectedOwnerEpoch &&
                ownerRaw == ownerAfterRaw && nativeRaw == nativeAfterRaw)
            check(hostBefore.lifecycle.session == hostAfter.lifecycle.session && apply == hostAfter.lifecycle.artifactApply &&
                source == hostAfter.runtime.monitor.routeAuthoritySource && networkBefore == networkAfter &&
                configBefore.configurationRevision == configAfter.configurationRevision && configBefore.profileContentSha256 == configAfter.profileContentSha256 &&
                configBefore.routingPolicy == configAfter.routingPolicy && configBefore.adaptiveRoutingPolicy == configAfter.adaptiveRoutingPolicy &&
                resourcesBefore.serviceGeneration == resourcesAfter.serviceGeneration && resourcesBefore.resources == resourcesAfter.resources)
            check(SystemClock.elapsedRealtime() < deadline && native.getLong("valid_until_unix_ms") > System.currentTimeMillis())
            report.put("capture_passed", true).put("native_owner_epoch", source.ownerEpoch).put("capture_finished_unix_ms", System.currentTimeMillis())
        } catch (error: Throwable) {
            failure = error; report.put("failure_class", error.javaClass.simpleName)
        } finally {
            // The original Root-controlled UI journey owns Stop. This observer
            // reports only its read-only owner fence and physical runtime state.
            val stopDeadline = SystemClock.elapsedRealtime()+120_000
            var stopOwnerFencePassed = false
            try {
                val status = ownerStatus("external-before-stop")
                if (status.lifecycle.state != TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED || AndroidVpnProcessController.activeService != null) {
                    val service = AndroidVpnProcessController.activeService
                    val session = status.lifecycle.session
                    check(status.lifecycle.profileId == profile && session.session.ref.opaqueId.isNotBlank() && session.session.ref.generation > 0) {
                        "external ordinary Stop Profile/session owner is unknown"
                    }
                    capturedOwner?.let { expected ->
                        check(service === expected.service && expected.request.sessionRef?.token == session.session.ref.opaqueId &&
                            expected.request.sessionRef?.generation == session.session.ref.generation &&
                            expected.request.artifactOwner?.artifact?.configSHA256 == status.lifecycle.artifactApply.appliedArtifact.configSha256) {
                            "ordinary Stop owner changed after capture"
                        }
                    }
                    val bundle = awaitStableResources(stopDeadline)
                    check(AndroidVpnProcessController.activeService === service) { "ordinary Stop service owner changed during resource observation" }
                    capturedOwner?.let { expected -> check(bundle?.resources?.declaredOwner == checkNotNull(expected.request.artifactOwner)) {
                        "captured ordinary Stop physical owner is unavailable"
                    } }
                    bundle?.resources?.declaredOwner?.let { declared ->
                        check(declared.sessionCursor.ref.token == session.session.ref.opaqueId &&
                            declared.sessionCursor.ref.generation == session.session.ref.generation) { "ordinary Stop physical owner differs" }
                        capturedOwner?.let { check(declared == it.request.artifactOwner) { "ordinary Stop physical artifact owner changed" } }
                        retainJSON("external-before-stop-resources.json", resources(checkNotNull(bundle)))
                    }
                }
                check(SystemClock.elapsedRealtime() < stopDeadline && !Thread.currentThread().isInterrupted)
                stopOwnerFencePassed = true
            } catch (error: Throwable) { if (failure == null) failure = error else failure!!.addSuppressed(error) }
            try {
                val checkpoint = JSONObject().put("run_id", run).put("pid", Process.myPid())
                    .put("capture_passed", report.getBoolean("capture_passed")).put("stop_owner_fence_passed", stopOwnerFencePassed)
                    .put("ordinary_ui_proof_external", true).put("observer_issued_ui_actions", false)
                capturedOwner?.let { expected ->
                    val session = checkNotNull(expected.request.sessionRef)
                    checkpoint.put("profile_id", expected.request.profileID).put("owner_epoch", expected.expectedOwnerEpoch)
                        .put("session_token", session.token).put("session_generation", session.generation)
                        .put("artifact_sha256", "sha256:"+checkNotNull(expected.request.artifactOwner).artifact.configSHA256)
                }
                retainJSON("capture-complete.json", checkpoint)
            } catch (error: Throwable) { if (failure == null) failure = error else failure!!.addSuppressed(error) }
            try {
                // Keep the original deadline even on capture or action failure.
                // No active owner is stopped or replaced by this observer.
                while (true) {
                    check(SystemClock.elapsedRealtime() < stopDeadline && !Thread.currentThread().isInterrupted) { "external runtime Stop was not observed" }
                    val stopped = AndroidVpnProcessController.runtimeSnapshot()
                    val service = AndroidVpnProcessController.activeService
                    capturedOwner?.let { expected ->
                        if (service != null) check(service === expected.service) { "ordinary Stop service owner changed" }
                    }
                    val (known, bundle) = stableResources()
                    if (!known) {
                        check(SystemClock.elapsedRealtime() < stopDeadline && !Thread.currentThread().isInterrupted) { "external runtime Stop was not observed" }
                        SystemClock.sleep(minOf(100L, maxOf(0L, stopDeadline-SystemClock.elapsedRealtime())))
                        continue // In-flight is unknown, never an empty resource vector.
                    }
                    capturedOwner?.let { expected ->
                        bundle?.resources?.declaredOwner?.let { declared ->
                            check(declared == expected.request.artifactOwner) { "ordinary Stop resource owner changed" }
                        }
                    }
                    val empty = service == null && stopped.hostRuntimeActive != true &&
                        stopped.ingressActive != true && stopped.controlEndpointActive != true && bundle == null
                    check(SystemClock.elapsedRealtime() < stopDeadline && !Thread.currentThread().isInterrupted) { "external runtime Stop was not observed" }
                    if (empty) break
                    SystemClock.sleep(minOf(100L, maxOf(0L, stopDeadline-SystemClock.elapsedRealtime())))
                }
                report.put("runtime_stopped_observed", true)
            } catch (error: Throwable) { if (failure == null) failure = error else failure!!.addSuppressed(error) }
            report.put("ended_unix_ms", System.currentTimeMillis())
            failure?.let { report.put("failure_class", it.javaClass.simpleName) }
            try { retainJSON("report.json", report) } catch (error: Throwable) { if (failure == null) failure = error else failure!!.addSuppressed(error) }
        }
        failure?.let { throw it }
    }

    private data class MonitorCapture(val service: NetpilotVpnService, val entry: Any, val monitor: RuntimeConnectionMonitor,
        val request: AndroidRuntimeMonitorRequest, val lease: AndroidRuntimeMonitorLease, val expectation: AndroidRoutePlanSnapshotExpectation,
        val configurationRevision: String, val sourceVersion: AndroidCoreStateVersion, val authorityEpoch: Long,
        val keyNetwork: List<Long>, val expectedOwnerEpoch: String) {
        fun json(): JSONObject = expectedFields(expectation).put("configuration_revision", configurationRevision)
            .put("source_state_version", JSONObject().put("lineage", sourceVersion.lineage).put("generation", sourceVersion.generation))
            .put("monitor_lease_id", lease.id).put("request_profile_id", request.profileID).put("request_observation_owner_epoch", request.observationOwnerEpoch)
            .put("expected_owner_epoch", expectedOwnerEpoch).put("authority_epoch", authorityEpoch)
            .put("installed_key_network_fields", JSONArray(keyNetwork)).put("installed_key_network_field_order", JSONArray(listOf("android_network_generation", "revision", "dns_epoch", "route_epoch")))
            .put("basis", "existing Host fields assigned from Core build at successful native publication; no new Core build")
    }

    private fun captureMonitor(): MonitorCapture {
        val service = checkNotNull(AndroidVpnProcessController.activeService)
        val coordinator = exactField(service, "app.netpilot.android.NetpilotVpnService", "runtimeMonitorCoordinator") as AndroidRuntimeMonitorCoordinator
        val stateLock = checkNotNull(exactField(coordinator, "app.netpilot.android.AndroidRuntimeMonitorCoordinator", "stateLock"))
        val captured = synchronized(stateLock) {
            val entry = checkNotNull(exactField(coordinator, "app.netpilot.android.AndroidRuntimeMonitorCoordinator", "current"))
            val type = "app.netpilot.android.AndroidRuntimeMonitorCoordinator\$Entry"
            check(exactField(entry, type, "failurePending") == false && exactField(entry, type, "stopAttemptInProgress") == false)
            Triple(entry, exactField(entry, type, "request") as AndroidRuntimeMonitorRequest,
                exactField(entry, type, "lease") as AndroidRuntimeMonitorLease)
        }
        val monitor = exactField(captured.first, "app.netpilot.android.AndroidRuntimeMonitorCoordinator\$Entry", "monitor") as RuntimeConnectionMonitor
        check(monitor.active && coordinator.isCurrentActive(captured.third) && AndroidVpnProcessController.activeService === service)
        val lock = checkNotNull(exactField(monitor, "app.netpilot.android.RuntimeConnectionMonitor", "routeSnapshotLock"))
        return synchronized(lock) {
            val expected = exactField(monitor, "app.netpilot.android.RuntimeConnectionMonitor", "installedRouteSnapshotExpectation") as AndroidRoutePlanSnapshotExpectation
            val key = checkNotNull(exactField(monitor, "app.netpilot.android.RuntimeConnectionMonitor", "installedRouteSnapshotKey"))
            val type = "app.netpilot.android.RuntimeConnectionMonitor\$RoutePlanSnapshotInstallKey"
            check(exactField(key, type, "profileID") == captured.second.profileID)
            MonitorCapture(service, captured.first, monitor, captured.second, captured.third, expected,
                exactField(key, type, "configurationRevision") as String, exactField(key, type, "stateVersion") as AndroidCoreStateVersion,
                exactField(key, type, "authorityEpoch") as Long,
                listOf("androidNetworkGeneration", "networkRevision", "dnsEpoch", "routeEpoch").map { exactField(key, type, it) as Long },
                (exactField(monitor, "app.netpilot.android.RuntimeConnectionMonitor", "connectionProducerID") as String)+":1")
        }
    }

    /** Fixed known field reads only. No field enumeration, writes, fallback or runtime creation. */
    private fun exactField(owner: Any, className: String, name: String): Any? {
        check(owner.javaClass.name == className)
        return owner.javaClass.getDeclaredField(name).apply { isAccessible = true }.get(owner)
    }

    private fun resources(bundle: AndroidVpnServiceDataPlaneEvidenceBundle): JSONObject {
        val r = checkNotNull(bundle.resources); val owner = checkNotNull(r.declaredOwner)
        return JSONObject().put("service_generation", bundle.serviceGeneration).put("resource_revision", r.resourceRevision)
            .put("tun_generation", r.tunGeneration).put("tun_open", r.tunOpen).put("command_active", r.commandServerActive)
            .put("monitor_active", r.runtimeMonitorActive).put("self_excluded", r.selfExcludedFromVpn)
            .put("owner_session", JSONObject().put("token", owner.sessionCursor.ref.token).put("generation", owner.sessionCursor.ref.generation)
                .put("revision", owner.sessionCursor.revision).put("updated_unix_ms", owner.sessionCursor.updatedUnixMs))
            .put("artifact_sha256", owner.artifact.configSHA256).put("artifact_smart_routing", owner.artifact.smartRouting)
            .put("artifact_source_state_version", JSONObject().put("lineage", owner.artifact.sourceStateVersion.lineage).put("generation", owner.artifact.sourceStateVersion.generation))
            .put("tun_owner", sessionRef(r.tunOwner)).put("command_owner", sessionRef(r.commandOwner)).put("monitor_owner", sessionRef(r.monitorOwner))
    }

    private companion object {
        fun sessionRef(ref: AndroidTunnelSessionRef?): Any = ref?.let { JSONObject().put("token", it.token).put("generation", it.generation) } ?: JSONObject.NULL
        fun sha(raw: ByteArray): String = MessageDigest.getInstance("SHA-256").digest(raw).joinToString("") { "%02x".format(it.toInt() and 255) }
        fun expectedFields(e: AndroidRoutePlanSnapshotExpectation): JSONObject = JSONObject()
            .put("android_network_generation", e.androidNetworkGeneration).put("network_generation", e.networkGeneration)
            .put("generation", e.generation).put("content_sha256", e.contentSHA256).put("profile_id", e.profileID)
            .put("graph_sha256", e.graphSHA256).put("policy_sha256", e.policySHA256).put("network_context_id", e.networkContextID)
            .put("plan_count", e.planCount).put("dropped_plan_count", e.droppedPlanCount)
    }
}
