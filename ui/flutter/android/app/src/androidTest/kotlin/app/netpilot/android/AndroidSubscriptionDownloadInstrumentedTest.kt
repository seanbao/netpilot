package app.netpilot.android

import android.content.Context
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import android.os.Bundle
import android.os.SystemClock
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import app.netpilot.contract.v1.*
import java.security.MessageDigest
import org.json.JSONObject
import org.json.JSONArray
import org.junit.Assert.*
import org.junit.Assume.assumeTrue
import org.junit.Test
import org.junit.runner.RunWith

/**
 * Dedicated positive HTTPS acceptance. Supply netpilotSubscriptionDownload=true and a public,
 * credential-free static YAML URL in netpilotSubscriptionTestUrl. This test never saves a profile,
 * changes subscription settings or starts/stops the VPN. Android instrumentation may restart
 * its target before this method runs: an external passive STOPPED/empty-pending/native-absent
 * checkpoint is mandatory. Never use this test to observe an existing running user VPN.
 * Also pass netpilotSubscriptionControlledStoppedWindow=true only after that external checkpoint.
 */
@RunWith(AndroidJUnit4::class)
class AndroidSubscriptionDownloadInstrumentedTest {
    @Test
    fun productionPhysicalHttpsDownloadStagesPreviewsAndReleasesWithoutApplying() {
        val arguments = InstrumentationRegistry.getArguments()
        assumeTrue("dedicated subscription download acceptance only", arguments.getString("netpilotSubscriptionDownload") == "true")
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val context = instrumentation.targetContext.applicationContext
        var phase = "arguments"
        var failedPhase: String? = null
        var failureClass: String? = null
        var lease: ProfileContentLease? = null
        var core: CoreControlV1ConnectedTestClient? = null
        var completed = false
        var released = false
        var unchanged = false
        var initialCatalog: Catalog? = null
        var originalConfigurationRevision: String? = null
        var host: ProductionControlV1ConnectedTestClient? = null
        var originalTunnel: TunnelStatusResponse? = null
        var physicalHandle: Long? = null
        var downloadElapsedMs: Long? = null
        val evidence = JSONObject().put("schema_version", 1)
            .put("network_owner_evidence", "unique_physical_candidate_before_after")
            .put("profile_application", "not_requested")
        try {
            require(arguments.getString("netpilotSubscriptionControlledStoppedWindow") == "true") {
                "subscription acceptance requires an externally verified controlled stopped window"
            }
            val rawURL = arguments.getString("netpilotSubscriptionTestUrl").orEmpty()
            val uri = publicSubscriptionUri(rawURL)
            // Credentials are forbidden even in test inputs; production additionally supports
            // private query-token subscriptions without logging their URLs.
            require(uri.rawQuery == null && uri.rawUserInfo == null && uri.rawFragment == null) {
                "acceptance URL must not contain credentials or a query"
            }
            val expectedSHA = arguments.getString("netpilotSubscriptionExpectedSha256")
            require(expectedSHA == null || expectedSHA.matches(Regex("(?:sha256:)?[0-9a-f]{64}")))
            val expectedBytesText = arguments.getString("netpilotSubscriptionExpectedBytes")
            val expectedBytes = expectedBytesText?.toLongOrNull()
            require(expectedBytesText == null || expectedBytes != null && expectedBytes in 1..(1024L * 1024))
            phase = "production_owners"
            AndroidNetpilotCoreRuntime.ensureInitialized(context)
            val binary = CoreControlV1ConnectedTestClient(context).also { core = it }
            val productionHost = ProductionControlV1ConnectedTestClient(context).also { host = it }
            val before = catalog(binary).also { initialCatalog = it }
            if (before.activeProfileID.isNotBlank()) {
                originalConfigurationRevision = configurationRevision(binary, before.activeProfileID)
            }
            val tunnel = productionHost.tunnelStatus().also { originalTunnel = it }
            require(tunnel.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED) {
                "subscription acceptance must not adopt a running Host after instrumentation startup"
            }
            val stopped = OwnedStoppedFixtureCustody(tunnel, productionHost.readTargetIntentSnapshot())
            phase = "physical_network_before"
            physicalHandle = uniquePhysicalNetworkHandle(context)
            phase = "host_fetch"
            val urlSHA = sha256(rawURL.toByteArray(Charsets.UTF_8))
            val started = SystemClock.elapsedRealtime()
            val fetched = AndroidDailyUseProcessRuntime.acquire(context).execute(
                ExecuteRequest.newBuilder().setFetchProfileSubscription(
                    FetchProfileSubscriptionRequest.newBuilder().setUrl(rawURL).setExpectedUrlSha256(urlSHA),
                ).build(),
            ).fetchProfileSubscription
            downloadElapsedMs = SystemClock.elapsedRealtime() - started
            assertTrue("production Host must return a staged content lease", fetched.hasLease())
            val downloadedLease = fetched.lease.also { lease = it }
            assertEquals(urlSHA, fetched.sourceUrlSha256)
            assertTrue(downloadedLease.hasDescriptor())
            val descriptor = downloadedLease.descriptor
            assertTrue(descriptor.contentSizeBytes in 1..(1024L * 1024))
            assertTrue(descriptor.contentSha256.matches(Regex("sha256:[0-9a-f]{64}")))
            expectedSHA?.let { assertEquals("sha256:" + it.removePrefix("sha256:"), descriptor.contentSha256) }
            expectedBytes?.let { assertEquals(it, descriptor.contentSizeBytes) }
            evidence.put("content_sha256", descriptor.contentSha256).put("content_size_bytes", descriptor.contentSizeBytes)
            phase = "physical_network_after"
            assertEquals("physical network changed during download", physicalHandle, uniquePhysicalNetworkHandle(context))
            phase = "lease_query"
            val staged = put(binary, PutProfileContentRequest.newBuilder().setQuery(
                QueryPutProfileContentRequest.newBuilder().setLease(downloadedLease),
            ).build())
            assertEquals(downloadedLease, staged.lease)
            assertEquals(PutProfileContentState.PUT_PROFILE_CONTENT_STATE_COMPLETE, staged.state)
            assertEquals(descriptor.contentSizeBytes, staged.bytesReceived)
            phase = "core_import_preview"
            val previewRequest = binary.readEnvelope(ExecuteRequest.newBuilder().setImportProfile(
                ImportProfileRequest.newBuilder().setSourceName("subscription-acceptance.yaml")
                    .setContentDescriptor(descriptor),
            ).build()).toBuilder().setProfileContentLease(downloadedLease).build()
            val preview = binary.execute(previewRequest).importProfile
            assertTrue("Core must parse the downloaded YAML through the exact lease", preview.hasProfile())
            assertEquals(descriptor.contentSha256, preview.profile.contentSha256)
            assertEquals(descriptor.contentSizeBytes, preview.profile.contentSizeBytes)
            evidence.put("preview_node_count", preview.profile.nodesCount)
                .put("preview_rule_count", preview.profile.rulesCount)
            phase = "read_only_configuration_check"
            assertUnchanged(binary, before, originalConfigurationRevision, productionHost, tunnel)
            stopped.beforeStart(productionHost.tunnelStatus(), productionHost.readTargetIntentSnapshot())
            unchanged = true
            completed = true
        } catch (failure: Throwable) {
            failedPhase = phase
            failureClass = failure.javaClass.simpleName
            if (failure is AndroidSubscriptionDownloadException) {
                evidence.put("download_failed_phase", failure.phase.name)
                    .put("download_failure_types", JSONArray(failure.failureTypes.map { it.name }))
                    .put("download_core_error_code", failure.coreErrorCode?.name ?: JSONObject.NULL)
            }
            // Assertion and parser messages may contain an input URL/body. The phase and type
            // identify the failed boundary without copying that input or an exception cause.
            throw AssertionError("subscription acceptance failed at $phase (${failure.javaClass.simpleName})")
        } finally {
            val cleanup = runCatching {
                val binary = core
                val downloadedLease = lease
                if (binary != null && downloadedLease != null) {
                    val release = put(binary, PutProfileContentRequest.newBuilder().setRelease(
                        ReleasePutProfileContentRequest.newBuilder().setLease(downloadedLease),
                    ).build())
                    assertEquals(downloadedLease, release.lease)
                    assertEquals(PutProfileContentState.PUT_PROFILE_CONTENT_STATE_RELEASED, release.state)
                    val readback = put(binary, PutProfileContentRequest.newBuilder().setQuery(
                        QueryPutProfileContentRequest.newBuilder().setLease(downloadedLease),
                    ).build())
                    assertEquals(downloadedLease, readback.lease)
                    assertEquals(PutProfileContentState.PUT_PROFILE_CONTENT_STATE_RELEASED, readback.state)
                    assertEquals(0L, readback.bytesReceived)
                    released = true
                }
                if (binary != null && initialCatalog != null && host != null && originalTunnel != null) {
                    assertUnchanged(binary, initialCatalog, originalConfigurationRevision, host, originalTunnel)
                    unchanged = true
                }
            }
            evidence.put("status", if (completed && cleanup.isSuccess && released && unchanged) "passed" else "failed")
                .put("lease_release", when { released -> "passed"; lease == null -> "no_lease_returned"; else -> "failed" })
                .put("configuration_unchanged", unchanged)
                .put("physical_network_handle", physicalHandle ?: JSONObject.NULL)
                .put("physical_not_vpn", physicalHandle != null)
                .put("download_elapsed_ms", downloadElapsedMs ?: JSONObject.NULL)
                .put("vpn_state_before", originalTunnel?.lifecycle?.state?.name ?: "unobserved")
                .put("failed_phase", failedPhase ?: if (cleanup.isFailure) "release_or_state_readback" else JSONObject.NULL)
                .put("failure_class", failureClass ?: cleanup.exceptionOrNull()?.javaClass?.simpleName ?: JSONObject.NULL)
            instrumentation.sendStatus(2, Bundle().apply { putString("netpilotSubscriptionDownloadEvidence", evidence.toString()) })
            if (cleanup.isFailure && failedPhase == null) {
                throw AssertionError("subscription acceptance cleanup failed; see safe evidence marker")
            }
        }
    }

    private fun put(core: CoreControlV1ConnectedTestClient, request: PutProfileContentRequest): PutProfileContentResponse =
        core.execute(core.readEnvelope(ExecuteRequest.newBuilder().setPutProfileContent(request).build())).putProfileContent

    private fun uniquePhysicalNetworkHandle(context: Context): Long {
        val manager = context.getSystemService(Context.CONNECTIVITY_SERVICE) as ConnectivityManager
        val physical = manager.allNetworks.filter { network ->
            val capabilities = manager.getNetworkCapabilities(network)
            capabilities != null && capabilities.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET) &&
                capabilities.hasCapability(NetworkCapabilities.NET_CAPABILITY_NOT_VPN) &&
                !capabilities.hasTransport(NetworkCapabilities.TRANSPORT_VPN)
        }
        // Production uses active physical network, otherwise its first physical candidate. A
        // unique candidate makes that owner unambiguous without replacing the production port.
        check(physical.size == 1) { "acceptance requires one unambiguous physical network" }
        return physical.single().networkHandle
    }

    private fun assertUnchanged(
        core: CoreControlV1ConnectedTestClient,
        before: Catalog,
        revision: String?,
        host: ProductionControlV1ConnectedTestClient,
        tunnel: TunnelStatusResponse,
    ) {
        assertEquals("download preview changed the profile catalogue", before, catalog(core))
        if (before.activeProfileID.isNotBlank()) assertEquals(revision, configurationRevision(core, before.activeProfileID))
        val after = host.tunnelStatus()
        assertEquals(tunnel.lifecycle.state, after.lifecycle.state)
        assertEquals(tunnel.lifecycle.session, after.lifecycle.session)
        assertEquals(tunnel.lifecycle.artifactApply, after.lifecycle.artifactApply)
    }

    private fun configurationRevision(core: CoreControlV1ConnectedTestClient, profileID: String): String =
        core.execute(core.readEnvelope(ExecuteRequest.newBuilder().setGetProfileLifecycle(
            GetProfileLifecycleRequest.newBuilder().setProfileId(profileID),
        ).build())).getProfileLifecycle.configurationRevision

    private data class Catalog(val activeProfileID: String, val profileHashes: Map<String, String>)

    private fun catalog(core: CoreControlV1ConnectedTestClient): Catalog {
        val hashes = linkedMapOf<String, String>()
        var active: String? = null
        var token = ""
        val visited = HashSet<String>()
        repeat(32) {
            val page = core.listProfiles(ListProfilesRequest.newBuilder().setPageSize(256).setPageToken(token).build())
            if (active == null) active = page.activeProfileId else assertEquals(active, page.activeProfileId)
            page.profilesList.forEach { check(hashes.put(it.id, it.contentSha256) == null) }
            token = page.nextPageToken
            if (token.isEmpty()) return Catalog(requireNotNull(active), hashes)
            check(visited.add(token)) { "catalogue continuation repeated" }
        }
        error("catalogue exceeds bounded acceptance inventory")
    }

    private fun sha256(bytes: ByteArray): String = "sha256:" + MessageDigest.getInstance("SHA-256").digest(bytes).toLowercaseHex()
}
