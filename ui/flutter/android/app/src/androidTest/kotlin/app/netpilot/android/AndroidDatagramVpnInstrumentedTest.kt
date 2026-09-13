package app.netpilot.android

import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import android.net.VpnService
import android.os.SystemClock
import android.util.Base64
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import app.netpilot.contract.v1.*
import io.nekohasekai.mihomo.Mihomo
import java.io.File
import java.net.Inet4Address
import java.net.Inet6Address
import java.net.InetAddress
import java.net.URI
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Assume.assumeTrue
import org.junit.Test
import org.junit.runner.RunWith

/** Drives only a temporary VPN profile; the external shell workload owns all UDP/QUIC sockets. */
@RunWith(AndroidJUnit4::class)
class AndroidDatagramVpnInstrumentedTest {
    /** Pure boundary test: no Core mutation, native call, VPN, traffic or fixture. */
    @Test fun choiceConflictRefreshRequiresOnlyAdvancedStateWithIdenticalSources() {
        val profile = "owned-predicate-profile"
        val hash = "a".repeat(64); val artifact = "sha256:$hash"; val owner = "rm1:${"b".repeat(32)}:1"
        val version = StateVersion.newBuilder().setLineage("s1:${"c".repeat(32)}").setGeneration(10).build()
        val config = RuntimeConfigResponse.newBuilder().setProfileId(profile).setStateVersion(version)
            .setConfigurationRevision("sha256:${"d".repeat(64)}").setProfileContentSha256("sha256:${"e".repeat(64)}").build()
        val source = RouteAuthoritySource.newBuilder().setProfileId(profile).setArtifactSha256(artifact).setOwnerEpoch(owner).build()
        val session = TunnelSessionExpectation.newBuilder().setSession(TunnelSessionCursor.newBuilder()
            .setRef(TunnelSessionRef.newBuilder().setOpaqueId("owned-session").setGeneration(1)).setRevision(1).setUpdatedUnixMs(1)).build()
        val status = TunnelStatusResponse.newBuilder().setLifecycle(TunnelLifecycleSnapshot.newBuilder()
            .setState(TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING).setProfileId(profile).setSession(session)
            .setArtifactApply(TunnelArtifactApplySnapshot.newBuilder().setState(TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_APPLIED)
                .setAppliedArtifact(TunnelArtifactIdentity.newBuilder().setConfigSha256(hash).setSourceStateVersion(version))))
            .setRuntime(TunnelRuntimeSnapshot.newBuilder().setMonitor(RuntimeMonitorStatus.newBuilder().setRouteAuthoritySource(source))).build()
        val network = RuntimeNetworkContextSnapshot.newBuilder().setAndroidNetworkGeneration(1).setRevision(3)
            .setTransport(RuntimeNetworkTransport.RUNTIME_NETWORK_TRANSPORT_WIFI).setIpv4Available(true).setDnsEpoch(3).setRouteEpoch(3).build()
        val dns = RuntimeDNSCaptureSource.newBuilder().setCaptureId("f".repeat(32)).setOwnerEpoch(owner).setArtifactSha256(artifact)
            .setAndroidNetworkGeneration(1).setNetworkGeneration(3).setDnsEpoch(3)
            .setNetworkContextId("dns-network-v1:1:3").setDnsContextId("dns-network-v1:1:3:dns:3").build()
        val native = AndroidScopedEnhancementExecutionStatus(installed = true, current = true, scopeCount = 1,
            ownerEpoch = owner, loadedArtifactSHA256 = artifact, validUntilUnixMS = 12_000, networkContextID = "network:${"0".repeat(32)}",
            androidNetworkGeneration = 1, networkGeneration = 3, dnsEpoch = 3, routeEpoch = 3, nativeEpoch = "9",
            ruleRevision = "sha256:${"1".repeat(64)}", proxyRevision = "sha256:${"2".repeat(64)}",
            udpEnabled = true, udpSniffBlocked = false)
        val before = DatagramChoiceRefreshSource(config, status, network, dns, AndroidRouteAuthoritySource(owner, artifact, "3".repeat(32)), native)
        val after = before.copy(config = config.toBuilder().setStateVersion(version.toBuilder().setGeneration(11)).build())
        val conflict = ResponseEnvelope.newBuilder().setError(StructuredError.newBuilder()
            .setCode(ErrorCode.ERROR_CODE_CONFLICT).setOrigin(ErrorOrigin.ERROR_ORIGIN_CORE)).build()
        assertTrue(canRefreshDatagramChoices(conflict, before, after, 1, 100))
        // Sampling counters may progress; they are not source identities.
        val sampled = after.copy(status = status.toBuilder().setRuntime(status.runtime.toBuilder()
            .setObservedUnixMs(2).setMonitor(status.runtime.monitor.toBuilder().setEventCount(7))).build())
        assertTrue(canRefreshDatagramChoices(conflict, before, sampled, 1, 100))
        fun rejected(label: String, changed: DatagramChoiceRefreshSource, original: DatagramChoiceRefreshSource = before) {
            assertFalse(label, canRefreshDatagramChoices(conflict, original, changed, 1, 100))
        }
        rejected("same version", before)
        rejected("rollback", after.copy(config = config.toBuilder().setStateVersion(version.toBuilder().setGeneration(9)).build()))
        rejected("zero original generation", after, before.copy(config = config.toBuilder().setStateVersion(version.toBuilder().setGeneration(0)).build()))
        rejected("zero new generation", after.copy(config = config.toBuilder().setStateVersion(version.toBuilder().setGeneration(0)).build()))
        rejected("negative new generation", after.copy(config = config.toBuilder().setStateVersion(version.toBuilder().setGeneration(-1)).build()))
        rejected("lineage", after.copy(config = after.config.toBuilder().setStateVersion(version.toBuilder().setLineage("s1:${"4".repeat(32)}").setGeneration(11)).build()))
        rejected("profile", after.copy(config = after.config.toBuilder().setProfileId("other-profile").build(),
            status = status.toBuilder().setLifecycle(status.lifecycle.toBuilder().setProfileId("other-profile"))
                .setRuntime(status.runtime.toBuilder().setMonitor(status.runtime.monitor.toBuilder()
                    .setRouteAuthoritySource(source.toBuilder().setProfileId("other-profile")))).build()))
        rejected("configuration", after.copy(config = after.config.toBuilder().setConfigurationRevision("sha256:${"5".repeat(64)}").build()))
        rejected("profile content", after.copy(config = after.config.toBuilder().setProfileContentSha256("sha256:${"5".repeat(64)}").build()))
        fun changedAuthority(newArtifact: String = artifact, newOwner: String = owner) = after.copy(
            status = status.toBuilder().setLifecycle(status.lifecycle.toBuilder().setArtifactApply(status.lifecycle.artifactApply.toBuilder()
                .setAppliedArtifact(status.lifecycle.artifactApply.appliedArtifact.toBuilder().setConfigSha256(newArtifact.removePrefix("sha256:")))))
                .setRuntime(status.runtime.toBuilder().setMonitor(status.runtime.monitor.toBuilder()
                    .setRouteAuthoritySource(source.toBuilder().setArtifactSha256(newArtifact).setOwnerEpoch(newOwner)))).build(),
            dns = dns.toBuilder().setArtifactSha256(newArtifact).setOwnerEpoch(newOwner).build(),
            nativeOwner = before.nativeOwner.copy(artifactSHA256 = newArtifact, ownerEpoch = newOwner),
            nativeScoped = native.copy(loadedArtifactSHA256 = newArtifact, ownerEpoch = newOwner))
        rejected("artifact", changedAuthority(newArtifact = "sha256:${"6".repeat(64)}"))
        rejected("owner", changedAuthority(newOwner = "rm1:${"7".repeat(32)}:1"))
        rejected("session", after.copy(status = status.toBuilder().setLifecycle(status.lifecycle.toBuilder().setSession(session.toBuilder()
            .setSession(session.session.toBuilder().setRevision(2)))).build()))
        rejected("network", after.copy(network = network.toBuilder().setRevision(4).build(),
            dns = dns.toBuilder().setNetworkGeneration(4).setNetworkContextId("dns-network-v1:1:4").setDnsContextId("dns-network-v1:1:4:dns:3").build(),
            nativeScoped = native.copy(networkGeneration = 4)))
        rejected("DNS", after.copy(dns = dns.toBuilder().setCaptureId("8".repeat(32)).build()))
        rejected("native runtime token", after.copy(nativeOwner = before.nativeOwner.copy(nativeRuntimeToken = "9".repeat(32))))
        rejected("native rule generation", after.copy(nativeScoped = native.copy(nativeEpoch = "10")))
        rejected("native rule revision", after.copy(nativeScoped = native.copy(ruleRevision = "sha256:${"8".repeat(64)}")))
        rejected("native proxy revision", after.copy(nativeScoped = native.copy(proxyRevision = "sha256:${"8".repeat(64)}")))
        rejected("native invalid", after.copy(nativeScoped = native.copy(current = false)))
        for (origin in listOf(ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST, ErrorOrigin.ERROR_ORIGIN_TRANSPORT, ErrorOrigin.ERROR_ORIGIN_UNSPECIFIED)) {
            assertFalse(canRefreshDatagramChoices(conflict.toBuilder().setError(conflict.error.toBuilder().setOrigin(origin)).build(), before, after, 1, 100))
        }
        for (code in listOf(ErrorCode.ERROR_CODE_UNAVAILABLE, ErrorCode.ERROR_CODE_FAILED_PRECONDITION, ErrorCode.ERROR_CODE_DEADLINE_EXCEEDED)) {
            assertFalse(canRefreshDatagramChoices(conflict.toBuilder().setError(conflict.error.toBuilder().setCode(code)).build(), before, after, 1, 100))
        }
        assertFalse(canRefreshDatagramChoices(ResponseEnvelope.getDefaultInstance(), before, after, 1, 100))
        assertFalse(canRefreshDatagramChoices(conflict, before, after, 100, 100))
        assertFalse(canRefreshDatagramChoices(conflict, before, after, 101, 100))
    }

    @Test fun externalDatagramsTraverseTheRealSystemVpn() {
        val args = InstrumentationRegistry.getArguments()
        assumeTrue("explicit controlled datagram experiment only", args.getString("netpilotDatagramVpn") == "true")
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val run = requireNotNull(args.getString("netpilotDatagramRun"))
        require(Regex("[0-9a-f]{16}").matches(run))
        val family = args.getString("netpilotDatagramFamily") ?: "ipv4"
        require(family in setOf("ipv4", "ipv6"))
        val ipv6 = family == "ipv6"
        val controlFamily = args.getString("netpilotDatagramControlFamily") ?: family
        val controlIPv6 = controlFamily == "ipv6"
        val addressScope = args.getString("netpilotDatagramAddressScope") ?: DatagramAddressScopePolicy.LAN_ULA
        val approvedIPv6 = args.getString("netpilotDatagramApprovedIPv6")
        val approvedIPv4 = args.getString("netpilotDatagramApprovedIPv4")
        val directory = File(context.filesDir, "datagramlab/$run")
        check(directory.isDirectory && directory.listFiles()?.map { it.name }?.toSet() == setOf("manifest.json")) {
            "fresh run only; retain old report, controls and failures without replay"
        }
        val input = File(directory, "manifest.json").readBytes()
        check(input.size in 1..256*1024 && targetLabSHA256(input) == args.getString("netpilotDatagramManifestSha256"))
        val manifest = JSONObject(input.toString(Charsets.UTF_8))
        check(manifest.getString("run_id") == run)
        val proxyAlias = manifest.optString("protocol_proxy_alias_ipv4")
        check(proxyAlias.isEmpty() || proxyAlias == "198.51.100.2")
        val learningExpected = !ipv6 && proxyAlias.isNotEmpty()
        val expectedAPK = requireNotNull(args.getString("netpilotDatagramApkSha256"))
        check(targetLabSHA256(File(context.applicationInfo.sourceDir).readBytes()) == expectedAPK)
        val mixed = DatagramAddressScopePolicy.validate(manifest, family, addressScope, approvedIPv6, controlFamily, approvedIPv4)
        if (mixed) check(proxyAlias.isEmpty())
        val workloadCase = if (mixed) "ipv6-proxy-over-ipv4" else "full-family"
        val selectedNames = if (mixed) setOf("beta") else setOf("alpha", "beta")
        val targets = manifest.getJSONArray("protocol_targets").let { list -> (0 until list.length()).map(list::getJSONObject) }
            .filter { it.getString("scope") == "business" && it.getString("address_family") == family &&
                it.getString("name") in selectedNames && it.getString("protocol") in setOf("udp_receipt", "http3_quic") }
        check(targets.size == selectedNames.size * 2)
        val expectedTargets = JSONArray(targets.map { JSONObject().put("name", it.getString("name"))
            .put("protocol", it.getString("protocol")).put("address_family", family) })
        val endpoints = targets.associate { target ->
            val uri = URI(target.getString("url"))
            check(uri.host.endsWith(".$run.targetlab.test") && uri.port in 1..65535 && uri.userInfo == null && uri.query == null)
            (target.getString("name") + ":" + target.getString("protocol")) to uri
        }
        check(endpoints.keys == selectedNames.flatMap { listOf("$it:udp_receipt", "$it:http3_quic") }.toSet())
        val socks = numericEndpoint(manifest.getJSONObject("socks5_addresses").getString(controlFamily), controlIPv6)
        val dns = manifest.getJSONObject("dns_addresses").getString(controlFamily)
        numericEndpoint(dns, controlIPv6)
        val destinationAddresses = targets.associate { URI(it.getString("url")).host to numericAddress(it.getString("advertise_ip"), ipv6) }
        assertNull("VPN permission must already be granted", VpnService.prepare(context))
        NetpilotRuntime.setup(context)
        AndroidNetpilotCoreRuntime.ensureInitialized(context)
        val host = ProductionControlV1ConnectedTestClient(context)
        val core = CoreControlV1ConnectedTestClient(context)
        val runtime = TypedRuntimeTestClient(context)
        val grants = EnhancementGrantLifecycleConnectedTestClient(context)
        val shared = AndroidScopedPublicLearningInstrumentedTest()
        val original = core.listProfiles(ListProfilesRequest.newBuilder().setPageSize(256).build())
        check(original.nextPageToken.isEmpty())
        val originalProfile = original.profilesList.single { it.id == original.activeProfileId }
        check(original.profilesList.sortedWith(compareByDescending<ProfileSummary> { it.updatedUnixSeconds }.thenBy { it.id }).first().id == originalProfile.id) {
            "owned profile deletion must naturally restore the exact original selection without rewriting its metadata"
        }
        val originalSummaries = original.profilesList.associateBy { it.id }
        val originalMetadata = originalSummaries.mapValues { it.value.toBuilder().clearActive().build() }
        val originalHashes = original.profilesList.associate { it.id to it.contentSha256 }
        val configBefore = runtime.runtimeConfig(originalProfile.id)
        val protectedBefore = shared.protectedProfiles(host, core, runtime, grants, original)
        val documentsBefore = shared.documents(context)
        val preferences = host.uiPreferences()
        check(preferences.smartRouting)
        val originalStopped = host.tunnelStatus()
        val originalPending = host.readTargetIntentSnapshot()
        val custody = OwnedStoppedFixtureCustody(originalStopped, originalPending)
        val pending = File(context.noBackupFilesDir, "netpilot-target-intent/intent.pb")
        val pendingBytes = pending.takeIf(File::exists)?.readBytes()
        val report = JSONObject().put("run_id", run).put("installed_apk_sha256", expectedAPK)
            .put("manifest_sha256", targetLabSHA256(input)).put("original_profile", originalProfile.id)
            .put("original_catalog", JSONObject(originalHashes)).put("passed", false)
            .put("address_family", family).put("address_scope", addressScope).put("learning_expected", learningExpected)
            .put("control_family", controlFamily).put("workload_case", workloadCase).put("expected_targets", expectedTargets)
            .put("original_protected_profiles", protectedBefore).put("original_documents", documentsBefore)
            .put("p17_full_acceptance", false)
            .put("scope", if (mixed) "real Android VPN IPv6 targets through IPv4 DNS/SOCKS; DIRECT IPv6 underlay unavailable, not attempted; not full E11"
                else "real Android VPN $family UDP and HTTP3, bounded ${if (addressScope == DatagramAddressScopePolicy.CONTROLLED_PUBLIC) "controlled public" else "LAN"} fixture; not full E11")
        fun checkpoint(stage: String) {
            report.put("checkpoint", stage)
            check(report.toString(2).toByteArray().size <= 4 * 1024 * 1024)
            val temp = File(directory, "android-report.json.next")
            temp.writeText(report.toString(2)); check(temp.renameTo(File(directory, "android-report.json")))
        }
        checkpoint("before_mutation")
        var temporary: String? = null
        var temporaryContentSha256: String? = null
        var primaryFailure: Throwable? = null
        var scoped: AndroidDatagramScopedAcceptance? = null
        val admissions = linkedMapOf<String, JSONObject>()
        fun captureAdmissions() {
            val status = AndroidVpnProcessController.runtimeSnapshot().monitor?.targetEvidence ?: return
            val captured = targetAdmissionDiagnostics(status.copy(recentAdmissions = status.recentAdmissions.filter {
                it.event.host.endsWith(".$run.targetlab.test") && it.event.transport == "udp"
            })).getJSONArray("entries")
            for (i in 0 until captured.length()) {
                val entry = captured.getJSONObject(i)
                val event = entry.getJSONObject("event")
                val key = event.getString("attempt_id") + ":" + event.getString("stage")
                check(key in admissions || admissions.size < 64)
                admissions[key] = entry
            }
            report.put("admissions", JSONArray(admissions.values.toList()))
        }
        fun stoppedBeforeStart(): TunnelStatusResponse {
            check(host.uiPreferences().toBuilder().clearGeneration().build() == preferences.toBuilder().clearGeneration().build())
            return custody.beforeStart(host.tunnelStatus(), host.readTargetIntentSnapshot())
        }
        fun fixtureCatalog(): ListProfilesResponse {
            val id = checkNotNull(temporary)
            val current = core.listProfiles(ListProfilesRequest.newBuilder().setPageSize(256).build())
            check(current.nextPageToken.isEmpty() && current.activeProfileId == id &&
                current.profilesList.map { it.id }.toSet() == originalSummaries.keys + id) {
                "datagram fixture catalog owner changed; retain the fixture"
            }
            check(current.profilesList.filter { it.id != id }.associate { it.id to it.toBuilder().clearActive().build() } == originalMetadata)
            val summary = current.profilesList.single { it.id == id }
            check(summary.sourceName == "datagramlab-$run.yaml" && summary.contentSha256 == temporaryContentSha256 && id !in originalSummaries)
            return current
        }
        try {
            stoppedBeforeStart()
            val yaml = buildString {
                append("mode: rule\nlog-level: debug\nipv6: $ipv6\nallow-lan: false\n")
                append("dns:\n  enable: true\n  ipv6: $ipv6\n  enhanced-mode: fake-ip\n  fake-ip-range: 198.18.0.1/16\n")
                if (ipv6) append("  fake-ip-range6: fc00::/64\n")
                append("  nameserver:\n    - udp://$dns\n  default-nameserver:\n    - udp://$dns\n")
                append("proxies:\n  - name: DatagramLabProxy\n    type: socks5\n    server: '${socks.host}'\n    port: ${socks.port}\n    udp: true\n")
                if (learningExpected) append("proxy-groups:\n  - name: DatagramLabGroup\n    type: select\n    proxies: [DatagramLabProxy]\n")
                append("rules:\n")
                for ((key, uri) in endpoints) append("  - DOMAIN,${uri.host},${if (key.startsWith("alpha:")) "DIRECT" else if (learningExpected) "DatagramLabGroup" else "DatagramLabProxy"}\n")
                append("  - MATCH,REJECT\n")
            }
            val saved = core.saveProfile("datagramlab-$run.yaml", yaml)
            temporary = saved.profileId
            temporaryContentSha256 = core.listProfiles(ListProfilesRequest.newBuilder().setPageSize(256).build()).profilesList.single { it.id == temporary }.contentSha256
            check(temporary !in originalHashes)
            report.put("temporary_profile", temporary).put("temporary_yaml_sha256", targetLabSHA256(yaml.toByteArray()))
            fixtureCatalog()
            val policy = runtime.runtimeConfig(checkNotNull(temporary)).routingPolicy
            check(policy.hasBuiltIn() && policy.builtIn.id == "smart-balanced-v1" && policy.builtIn.version == 2)
            checkpoint("temporary_saved")
            val startBaseline = stoppedBeforeStart()
            fixtureCatalog()
            val start = custody.start(checkNotNull(temporary), startBaseline, host.readTargetIntentSnapshot()) { reviewed ->
                host.startStoppedTunnel(checkNotNull(temporary), smartRouting = true, expectedStoppedStatus = reviewed)
            }
            report.put("owned_start_terminal_protobuf_base64", Base64.encodeToString(start.toByteArray(), Base64.NO_WRAP))
                .put("owned_start_baseline_protobuf_base64", Base64.encodeToString(startBaseline.toByteArray(), Base64.NO_WRAP))
            checkpoint("owned_start_terminal_confirmed")
            awaitState(host, checkNotNull(temporary), true, custody)
            val resources = checkNotNull(AndroidVpnProcessController.dataPlaneEvidenceBundle()?.resources)
            check(resources.tunOpen && !resources.selfExcludedFromVpn && resources.declaredOwner != null)
            val applied = checkNotNull(AndroidNetpilotPlatformStateProcessRuntime.acquiredOrNull()).repository.snapshotAuthority().host.artifactLifecycle.applied
            custody.bindRunning(custody.owned(host.tunnelStatus()), checkNotNull(applied), checkNotNull(resources.declaredOwner))
            // Legacy RoutePlan generations are diagnostics, never permission
            // for the current explicitly confirmed scoped UDP implementation.
            report.put("initial_plan_diagnostic", JSONObject(Mihomo.routePlanSnapshotStatusJSON())).put("started_unix_ms", System.currentTimeMillis())
            val acceptance = AndroidDatagramScopedAcceptance(directory, checkNotNull(temporary), host, runtime, grants, report, ::checkpoint)
            scoped = acceptance
            if (learningExpected) {
                acceptance.confirmBetaRules(endpoints.filterKeys { it.startsWith("beta:") }.values)
                acceptance.beginCapture("cold")
            }
            val connectivity = context.getSystemService(ConnectivityManager::class.java)
            val vpn = connectivity.allNetworks.single {
                connectivity.getNetworkCapabilities(it)?.hasTransport(NetworkCapabilities.TRANSPORT_VPN) == true
            }
            val link = checkNotNull(connectivity.getLinkProperties(vpn))
            val addresses = link.linkAddresses
            check(addresses.any { it.address == InetAddress.getByName("172.19.0.1") && it.prefixLength == 30 })
            check(addresses.any { it.address == InetAddress.getByName("fdfe:dcba:9876::1") && it.prefixLength == 126 })
            check(link.routes.any { it.isDefaultRoute && it.destination.address is Inet4Address })
            check(link.routes.any { it.isDefaultRoute && it.destination.address is Inet6Address })
            report.put("android_vpn_interface", link.interfaceName)
                .put("android_vpn_addresses", JSONArray(addresses.map { it.toString() }))
                .put("android_vpn_routes", JSONArray(link.routes.map { it.toString() }))
            checkpoint("ready_for_external_workload")
            File(directory, "ready.json").writeText(JSONObject().put("run_id", run)
                .put("dns", if (controlIPv6) "[fdfe:dcba:9876::2]:53" else "172.19.0.2:53")
                .put("address_family", family).put("control_family", controlFamily).put("workload_case", workloadCase)
                .put("expected_targets", expectedTargets).put("learning_expected", learningExpected).put("profile_id", temporary).toString())
            val completed = File(directory, "client-results.json")
            val limit = SystemClock.elapsedRealtime() + 180_000
            var coldValidated = false
            while (!completed.isFile && SystemClock.elapsedRealtime() < limit) {
                captureAdmissions()
                if (!learningExpected && File(directory, "cold-results.json").isFile && !File(directory, "warm-ready.json").isFile) {
                    File(directory, "warm-ready.json").writeText(JSONObject().put("run_id", run)
                        .put("learning_expected", false).toString())
                }
                if (learningExpected && File(directory, "cold-results.json").isFile && !File(directory, "warm-ready.json").isFile) {
                    val coldFile = File(directory, "cold-results.json")
                    check(coldFile.length() in 1..1024*1024)
                    val clients = JSONArray(coldFile.readText())
                    check(clients.length() == 4 && (0 until clients.length()).all { index -> clients.getJSONObject(index).let {
                        it.getBoolean("passed") && it.getString("run_id") == run && it.getString("manifest_sha256") == targetLabSHA256(input) &&
                            it.getString("address_family") == family && it.getInt("uid") == 2000
                    } })
                    acceptance.verifyPhase(clients, endpoints.values, "cold", proxyAlias, limit)
                    coldValidated = true
                    acceptance.beginCapture("warm", limit)
                    checkpoint("cold_explicit_scoped_datagram_learning_and_native_selection_verified")
                    File(directory, "warm-ready.json").writeText(JSONObject().put("run_id", run)
                        .put("learning_expected", true).put("new_association_required", true).toString())
                }
                SystemClock.sleep(100)
            }
            captureAdmissions()
            check(completed.isFile && completed.length() in 1..2*1024*1024) { "external workload did not finish within bound" }
            val clients = JSONArray(completed.readText())
            check(clients.length() == endpoints.size * 2) { "each selected target requires cold and new-association warm" }
            if (learningExpected) {
                check(coldValidated)
                acceptance.verifyPhase(JSONArray((endpoints.size until endpoints.size * 2).map { clients.getJSONObject(it) }), endpoints.values, "warm", proxyAlias, limit)
                report.put("explicit_scoped_cold_warm_datagram_learning_verified", true)
            }
            val sourcePorts = mutableSetOf<Int>()
            val targetCounts = mutableMapOf<String, Int>()
            val targetPhases = mutableSetOf<String>()
            val observations = JSONArray()
            for (i in 0 until clients.length()) {
                val client = clients.getJSONObject(i)
                check(client.getBoolean("passed") && client.getString("run_id") == run && client.getString("manifest_sha256") == targetLabSHA256(input))
                check(client.getInt("uid") == 2000 && sourcePorts.add(client.getInt("local_port")))
                check(client.getString("address_family") == family)
                check(client.getJSONArray("responses").length() == 2)
                val endpoint = endpoints.values.single { it.host == client.getString("hostname") }
                val targetKey = endpoint.host + ":" + client.getString("protocol")
                check(endpoints.any { (key, uri) -> uri == endpoint && key.endsWith(":" + client.getString("protocol")) })
                check(targetPhases.add("${i / endpoints.size}:$targetKey"))
                targetCounts[targetKey] = (targetCounts[targetKey] ?: 0) + 1
                numericEndpoint(client.getString("destination"), ipv6)
                val flow = captureFlow(endpoint, client.getInt("local_port"))
                val chain = flow.getJSONArray("chains")
                val expected = if (endpoint.host.startsWith("alpha.")) "DIRECT" else "DatagramLabProxy"
                check(chain.getString(0) == expected)
                val metadata = flow.getJSONObject("metadata")
                acceptance.assertNativeFlow(endpoint, flow)
                check(metadata.getString("network").equals("udp", true))
                check(metadata.getString("type").equals("TUN", true))
                numericAddress(metadata.getString("sourceIP"), ipv6)
                check(numericAddress(metadata.getString("destinationIP"), ipv6) == destinationAddresses[endpoint.host])
                check(flow.getString("rule").equals("Domain", true) && flow.getString("rulePayload") == endpoint.host)
                val identity = RuntimeTargetIdentity.newBuilder().setKind("domain").setValue(endpoint.host).setPort(endpoint.port).setProtocol("udp").setFamily("any").build()
                val read = ReadRuntimeTargetEvidenceRequest.newBuilder().setFirstPage(RuntimeTargetEvidenceFirstPage.newBuilder()
                    .setProfileId(checkNotNull(temporary)).setTarget(identity).setPageSize(2)
                    .setNetworkContext(checkNotNull(AndroidRoutingNetworkContextAuthority.snapshot()).toProto())).build()
                val envelope = core.readEnvelope(ExecuteRequest.newBuilder().setReadRuntimeTargetEvidence(read).build())
                val result = core.execute(envelope)
                AndroidRuntimeTargetValidation.result(envelope.execute, result)
                val page = result.readRuntimeTargetEvidence
                // Ordinary history can legitimately make targetFound=true.
                // Scope/epochs/layer facts, not that discovery bit, fence learning.
                if (!learningExpected || !endpoint.host.startsWith("beta.")) {
                    AndroidDatagramScopedAcceptance.assertOrdinary(page, metadata.optLong("routeTargetEpoch"))
                    acceptance.assertNoScopedLearning(endpoint)
                } else {
                    check(metadata.getString("destinationIP") == proxyAlias && metadata.optLong("routeTargetEpoch") == 0L)
                }
                File(directory, "target-$i.response.pb").writeBytes(result.toByteArray())
                observations.put(JSONObject().put("client", client).put("native_flow", flow).put("target_found", page.targetFound)
                    .put("recent_level", page.itemsList.firstOrNull()?.target?.recentResult?.level.orEmpty()))
            }
            check(targetCounts.size == endpoints.size && targetCounts.values.all { it == 2 })
            check(SystemClock.elapsedRealtime() <= limit)
            report.put("observations", observations).put("final_plan", JSONObject(Mihomo.routePlanSnapshotStatusJSON())).put("passed", true)
            checkpoint("complete_resources_and_native_flows_matched")
        } catch (failure: Throwable) {
            primaryFailure = failure
            runCatching { captureAdmissions() }
            report.put("failure", failure.toString())
            throw failure
        } finally {
            var cleanupFailure: Throwable? = null
            fun cleanup(action: () -> Unit) {
                try { action() } catch (error: Throwable) {
                    if (cleanupFailure == null) cleanupFailure = error else cleanupFailure!!.addSuppressed(error)
                }
            }
            // End only the original observer; it cannot authorize lifecycle or Core cleanup.
            cleanup { scoped?.endCapture() }
            var deleted = false
            cleanup {
                runKnownStoppedFixtureCleanup(quiesce = {
                    val stopped = if (temporary == null) stoppedBeforeStart() else {
                        fixtureCatalog()
                        val current = custody.owned(host.tunnelStatus())
                        val stop = custody.stopOnce(current) { profile, expected ->
                            report.put("owned_stop_expected_protobuf_base64", Base64.encodeToString(expected.toByteArray(), Base64.NO_WRAP))
                            checkpoint("owned_stop_single_send_pending")
                            host.stopOwnedTunnel(profile, expected)
                        }
                        report.put("owned_stop_terminal_protobuf_base64", Base64.encodeToString(stop.toByteArray(), Base64.NO_WRAP))
                        val after = checkNotNull(AndroidNetpilotPlatformStateProcessRuntime.acquiredOrNull()).repository.snapshotAuthority()
                        val successor = OwnedStopAuthorityProof.confirm(current, custody.appliedOwner, stop, after)
                        report.put("owned_stop_successor_protobuf_base64", Base64.encodeToString(successor.toByteArray(), Base64.NO_WRAP))
                        awaitStopped(host, custody, current, stop, successor)
                    }
                    shared.stopped(host, requireResources = true)
                    stopped
                }, revoke = { stopped ->
                    check(cleanupFailure == null) { "original observer cleanup failed; retain grants and source" }
                    custody.sameStopped(host.tunnelStatus(), stopped)
                    if (temporary != null) fixtureCatalog()
                    scoped?.revokeOwned()
                }, delete = { stopped ->
                    custody.sameStopped(host.tunnelStatus(), stopped)
                    check(!host.readTargetIntentSnapshot().hasIntent()) { "pending operation changed; retain the source" }
                    temporary?.let { id ->
                        val current = fixtureCatalog()
                        val summary = current.profilesList.single { it.id == id }
                        val request = core.mutationEnvelope(ExecuteRequest.newBuilder().setDeleteProfile(DeleteProfileRequest.newBuilder().setProfileId(id)
                            .setOwner(ProfileCatalogMutationOwner.newBuilder().setCatalogStateVersion(current.stateVersion)
                                .setCatalogActiveProfileId(current.activeProfileId).setSummary(summary))).build(), Operation.OPERATION_DELETE_PROFILE)
                        val response = core.execute(request).deleteProfile
                        check(response.profileId == id && response.hasMutation() && response.mutation.hasRef() &&
                            response.mutation.ref == request.mutationRef && response.mutation.state == MutationState.MUTATION_STATE_COMMITTED)
                    }
                    custody.sameStopped(host.tunnelStatus(), stopped)
                    deleted = true
                })
            }
            if (cleanupFailure == null && deleted) cleanup {
                val restored = core.listProfiles(ListProfilesRequest.newBuilder().setPageSize(256).build())
                check(restored.nextPageToken.isEmpty() && restored.activeProfileId == originalProfile.id && restored.profilesList.associateBy { it.id } == originalSummaries)
                check(runtime.runtimeConfig(originalProfile.id).routingPolicy == configBefore.routingPolicy)
                check(host.uiPreferences().toBuilder().clearGeneration().build() == preferences.toBuilder().clearGeneration().build())
                if (pendingBytes == null) check(!pending.exists()) else check(pendingBytes.contentEquals(pending.readBytes()))
                check(shared.protectedProfiles(host, core, runtime, grants, restored).toString() == protectedBefore.toString())
                check(shared.documents(context).toString() == documentsBefore.toString())
                report.put("original_profiles_policy_preferences_and_pending_preserved", true).put("temporary_deleted", true)
            }
            cleanupFailure?.let { error ->
                report.put("cleanup_failure", error.toString()).put("passed", false)
                checkpoint("cleanup_finished_with_failure")
                val originalFailure = primaryFailure
                if (originalFailure != null) originalFailure.addSuppressed(error) else throw error
            }
            checkpoint("cleanup_finished")
        }
    }

    private fun numericAddress(value: String, ipv6: Boolean): InetAddress {
        check(if (ipv6) ':' in value && Regex("[0-9a-fA-F:]+").matches(value) else Regex("[0-9.]+").matches(value))
        return InetAddress.getByName(value).also {
            check(if (ipv6) it is Inet6Address else it is Inet4Address)
        }
    }

    private fun numericEndpoint(value: String, ipv6: Boolean): AndroidRuntimeDestinationEndpoint {
        val endpoint = checkNotNull(AndroidRuntimeDestinationEndpointParser.parse(value))
        numericAddress(endpoint.host, ipv6)
        return endpoint
    }

    private fun awaitState(host: ProductionControlV1ConnectedTestClient, profile: String, running: Boolean, custody: OwnedStoppedFixtureCustody): TunnelStatusResponse {
        val limit = SystemClock.elapsedRealtime() + 120_000
        do {
            val s = custody.owned(host.tunnelStatus())
            if (running && s.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING && s.lifecycle.profileId == profile && s.runtime.hostRuntimeActive && s.runtime.ingressActive && s.runtime.controlEndpointActive) return s
            SystemClock.sleep(200)
        } while (SystemClock.elapsedRealtime() < limit)
        error("VPN state failed to converge")
    }
    private fun awaitStopped(host: ProductionControlV1ConnectedTestClient, custody: OwnedStoppedFixtureCustody,
        expected: TunnelStatusResponse, terminal: HostCommandReceipt, successor: TunnelSessionCursor): TunnelStatusResponse {
        val limit = SystemClock.elapsedRealtime() + 120_000
        do {
            val authority = checkNotNull(AndroidNetpilotPlatformStateProcessRuntime.acquiredOrNull()).repository.snapshotAuthority()
            check(OwnedStopAuthorityProof.confirm(expected, custody.appliedOwner, terminal, authority) == successor)
            val current = host.tunnelStatus()
            check(current.lifecycle.session.hasSession() && current.lifecycle.session.session == successor) { "Stop successor changed; no later cursor is adopted" }
            if (current.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED && !current.runtime.hostRuntimeActive &&
                !current.runtime.ingressActive && !current.runtime.controlEndpointActive) return custody.stoppedFromProof(current, successor, terminal)
            SystemClock.sleep(200)
        } while (SystemClock.elapsedRealtime() < limit)
        error("original owned Stop resources did not settle")
    }
    private fun captureFlow(endpoint: URI, port: Int): JSONObject {
        val snapshot = JSONObject(Mihomo.connectionsJSON())
        val values = snapshot.optJSONArray("connections") ?: JSONArray()
        val matches = (0 until values.length()).map(values::getJSONObject).filter {
            val m = it.getJSONObject("metadata")
            m.optString("host") == endpoint.host && m.optInt("destinationPort") == endpoint.port && m.optInt("sourcePort") == port
        }
        check(matches.size == 1) { "external socket did not match exactly one native TUN flow: ${endpoint.host}:$port" }
        val source = matches.single()
        return JSONObject().put("id", source.getString("id")).put("chains", source.getJSONArray("chains"))
            .put("metadata", source.getJSONObject("metadata")).put("rule", source.getString("rule")).put("rulePayload", source.optString("rulePayload"))
            .put("upload", source.getLong("upload")).put("download", source.getLong("download"))
    }
}
