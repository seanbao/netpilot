package app.netpilot.android

import android.content.Context
import android.net.Network
import android.os.Bundle
import android.os.SystemClock
import android.util.Base64
import java.util.concurrent.ConcurrentHashMap
import org.json.JSONObject

/** Test-only input adapter. The existing host resource owner still proves the real lease/SDK lock.
 * This consumes its exact reviewed binding; it creates no permission, route authority or service.
 */
internal class AndroidScopedControlledOrigin private constructor(
    val run: String,
    val fixtureSHA256: String,
    val leaseSHA256: String,
    private val beginUnixMS: Long,
    private val endUnixMS: Long,
    val peer: AndroidScopedAuthorityFair20Fixture.Peer,
) {
    private class ProxyCalibration(val probe: AndroidScopedAuthorityFair20Probe) {
        var originalResult: JSONObject? = null
        var failureClass: String? = null
        var receiptVerified = false
        var cleanupDeadline: Long? = null
        var firstCleanup: JSONObject? = null
        var lastClosed = false
    }

    fun requireCurrent() {
        check(System.currentTimeMillis() in beginUnixMS until endUnixMS) { "controlled origin lease is not current; no new request" }
    }
    fun endpoint(name: String, egress: String = if (name == "beta") "CONTROLLED_PROXY" else "DIRECT"): Endpoint {
        check(name in setOf("alpha", "beta", "gamma", "delta", "health"))
        check(egress in setOf("DIRECT", "CONTROLLED_PROXY"))
        check(name != "alpha" || egress == "DIRECT")
        check(name != "beta" || egress == "CONTROLLED_PROXY")
        return Endpoint(this, peer.target("business", name), egress)
    }
    fun probe(name: String, egress: String = if (name == "beta") "CONTROLLED_PROXY" else "DIRECT") =
        AndroidScopedPublicResponseProbe(controlled = endpoint(name, egress))
    fun verifyRetainedFacts(value: JSONObject) { check(sameJSON(value, facts())) }
    fun facts() = JSONObject().put("kind", "test_only_controlled_origin").put("run_id", run)
        .put("fixture_sha256", fixtureSHA256).put("manifest_sha256", peer.manifestSHA256).put("lease_sha256", leaseSHA256)
        .put("lease_begin_unix_ms", beginUnixMS).put("lease_end_unix_ms", endUnixMS)
        .put("direct_ipv4", peer.directIPv4).put("origin_ipv4", peer.originIPv4)
        .put("ca_sha256", peer.caSHA256).put("tls_leaf_sha256", peer.leafSHA256)
        .put("formal_goal_acceptance", false).put("actual_host_lease_proved_by_android", false)

    // Reuses the existing bounded underlay-only calibration path. Business requests below never bind a Network.
    fun calibrateProxy(context: Context, network: Network, name: String): JSONObject {
        requireCurrent()
        val owned = ProxyCalibration(AndroidScopedAuthorityFair20Probe(context, peer))
        check(proxyCalibrations.putIfAbsent(run, owned) == null) { "original calibration already owns this exact run" }
        var failure: Throwable? = null
        try {
            val result = owned.probe.request(peer.target("calibration", name),
                "cal-" + AndroidScopedPublicLearningInstrumentedTest.nonce(), calibrationNetwork = network, calibrationProxy = true)
            owned.originalResult = JSONObject(result.toString()) // Retain partial facts before any assertion.
            check(result.getBoolean("complete") && result.getBoolean("worker_terminated") && result.getBoolean("plain_socket_closed"))
            val response = result.getJSONObject("server_response")
            val headerID = result.getString("proxy_connection_id")
            check(headerID.matches(Regex("[0-9a-f]{32}")) && response.getString("egress") == "CONTROLLED_PROXY" &&
                response.getString("connection_id") == headerID)
            owned.receiptVerified = true
            return result
        } catch (error: Throwable) {
            failure = error; owned.failureClass = error.javaClass.simpleName; throw error
        } finally {
            val cleanup = runCatching { check(closeProxyCalibration(run, owned).getBoolean("worker_and_transport_closed")) }
            cleanup.exceptionOrNull()?.let { if (failure != null) failure.addSuppressed(it) else throw it }
        }
    }

    class Endpoint internal constructor(val origin: AndroidScopedControlledOrigin,
        val target: AndroidScopedAuthorityFair20Fixture.Target, val expectedEgress: String) {
        val host: String get() = target.uri.host
        val port: Int get() = target.uri.port
        val authority: String get() = target.uri.rawAuthority
        fun verify(raw: ByteArray, requestID: String): JSONObject {
            check(raw.size in 1..128 * 1024)
            val text = raw.toString(Charsets.UTF_8)
            check(text.toByteArray(Charsets.UTF_8).contentEquals(raw))
            val value = JSONObject(text)
            check(value.getString("run_id") == origin.run && value.getString("request_id") == requestID &&
                value.getString("target") == target.name && value.getString("scope") == "business")
            val payload = ("netpilot-targetlab-v1:${origin.run}:${target.name}:$requestID\n").repeat(64)
            check(value.getString("payload") == payload &&
                value.getString("payload_sha256") == targetLabSHA256(payload.toByteArray(Charsets.UTF_8)))
            check(value.getString("egress") == expectedEgress)
            if (expectedEgress == "CONTROLLED_PROXY") check(value.getString("connection_id").matches(Regex("[0-9a-f]{32}")))
            else check(!value.has("connection_id")) // The real Go producer omits an empty DIRECT ID.
            // Independent original server/proxy receipt joining remains a host acceptance requirement.
            check(value.getString("observed_peer").isNotBlank() && value.getString("observed_local").isNotBlank())
            return value
        }
    }

    companion object {
        private val proxyCalibrations = ConcurrentHashMap<String, ProxyCalibration>()
        private fun closeProxyCalibration(run: String, owned: ProxyCalibration): JSONObject {
            // One original cleanup budget. Re-observing this exact actor never renews it.
            val deadline = owned.cleanupDeadline ?: (SystemClock.elapsedRealtime() + AndroidScopedAuthorityFair20Schedule.CLEANUP_MS).also { owned.cleanupDeadline = it }
            val closed = runCatching { owned.probe.closeAndAwait(deadline) }
            owned.lastClosed = closed.getOrDefault(false)
            val observed = SystemClock.elapsedRealtime()
            if (owned.firstCleanup == null) owned.firstCleanup = JSONObject()
                .put("worker_and_transport_closed", owned.lastClosed).put("observed_elapsed_ms", observed)
                .put("failure_class", closed.exceptionOrNull()?.javaClass?.simpleName ?: JSONObject.NULL)
            return JSONObject().put("run_id", run).put("known", true)
                .put("worker_and_transport_closed", owned.lastClosed).put("cleanup_deadline_elapsed_ms", deadline)
                .put("observed_elapsed_ms", observed).put("first_cleanup_observation", owned.firstCleanup)
                .put("receipt_connection_id_verified", owned.receiptVerified)
                .put("original_result", owned.originalResult ?: JSONObject.NULL)
                .put("original_failure_class", owned.failureClass ?: JSONObject.NULL)
                .put("cleanup_failure_class", closed.exceptionOrNull()?.javaClass?.simpleName ?: JSONObject.NULL)
                .put("original_registry_retained", true)
        }
        fun closeExactProxyCalibration(run: String): JSONObject = proxyCalibrations[run]?.let { closeProxyCalibration(run, it) }
            ?: JSONObject().put("run_id", run).put("known", false).put("worker_and_transport_closed", false)
                .put("reason", "no_retained_original_calibration_actor")
        fun releaseClosedProxyCalibration(run: String) {
            val owned = checkNotNull(proxyCalibrations[run]) { "original calibration registry is absent" }
            check(owned.lastClosed && proxyCalibrations.remove(run, owned)) { "original calibration is not proved closed" }
        }

        fun load(context: Context, args: Bundle, run: String,
            expectedPurpose: String = "P07_P08_TEST_ONLY"): AndroidScopedControlledOrigin? {
            check(expectedPurpose in setOf("P07_P08_TEST_ONLY", "P11_TEST_ONLY", "P09_DNS_RECOVERY_TEST_ONLY"))
            val mode = args.getString("netpilotScopedControlledOrigin")
            if (mode != "true") {
                check(mode == null || mode == "false")
                check(args.keySet().none { it.startsWith("netpilotScopedControlledOrigin") && it != "netpilotScopedControlledOrigin" })
                return null
            }
            check(args.getString("netpilotExpectedAppSHA256") == AndroidScopedPublicLearningInstrumentedTest.fileSHA256(java.io.File(context.applicationInfo.sourceDir)))
            val fixture = AndroidTargetLabFixture.load(context, args)
            val value = fixture.source.getJSONObject("scoped_controlled_origin")
            check(value.getInt("schema_version") == 1 && value.getString("purpose") == expectedPurpose &&
                value.getString("run_id") == run && fixture.runID == run)
            val leaseSHA = value.getString("lease_sha256")
            check(leaseSHA.matches(Regex("[0-9a-f]{64}")) && leaseSHA == args.getString("netpilotScopedControlledOriginLeaseSHA256"))
            val begin = value.getLong("lease_begin_unix_ms"); val end = value.getLong("lease_end_unix_ms")
            check(begin > 0 && end > begin && begin.toString() == args.getString("netpilotScopedControlledOriginBeginUnixMS") &&
                end.toString() == args.getString("netpilotScopedControlledOriginEndUnixMS"))
            val manifestRaw = Base64.decode(value.getString("manifest_base64"), Base64.NO_WRAP)
            check(manifestRaw.size in 1..256 * 1024 && targetLabSHA256(manifestRaw) == value.getString("manifest_sha256"))
            val manifest = JSONObject(manifestRaw.toString(Charsets.UTF_8))
            // Bind the manifest already accepted by the old fixture reader to the original raw producer bytes.
            check(sameJSON(manifest, fixture.source.getJSONObject("manifest")))
            val peer = AndroidScopedAuthorityFair20Fixture.Peer(run, manifest, value.getString("manifest_sha256"),
                value.getString("direct_ipv4"), value.getString("tls_leaf_sha256"), value.getString("ca_sha256"), value.getString("origin_ipv4"))
            val approvedHost = requireNotNull(args.getString("netpilotScopedControlledOriginHost"))
            check(peer.directIPv4 == approvedHost && peer.proxy.first == approvedHost && peer.dns.first == approvedHost)
            val ports = args.getString("netpilotScopedControlledOriginPorts").orEmpty().split(',').map {
                check(it.matches(Regex("[1-9][0-9]{0,4}"))); it.toInt().also { p -> check(p in 1..65535 && p !in setOf(22, 443)) }
            }
            check(ports.size == ports.toSet().size)
            val actualPorts = (peer.targets.map { it.uri.port } + peer.proxy.second + peer.dns.second).toSet()
            val approved = value.getJSONArray("allowed_ports").let { items -> (0 until items.length()).map { items.getInt(it) } }
            check(approved.size == approved.toSet().size && ports.toSet() == actualPorts && approved.toSet() == actualPorts)
            check(peer.target("business", "gamma").uri.port == peer.target("business", "delta").uri.port &&
                peer.target("business", "alpha").uri.port == peer.target("business", "gamma").uri.port)
            return AndroidScopedControlledOrigin(run, fixture.sourceSHA256, leaseSHA, begin, end, peer).also { it.requireCurrent() }
        }
        private fun sameJSON(a: Any?, b: Any?): Boolean = when {
            a is JSONObject && b is JSONObject -> a.keys().asSequence().toSet().let { keys ->
                keys == b.keys().asSequence().toSet() && keys.all { sameJSON(a.get(it), b.get(it)) }
            }
            a is org.json.JSONArray && b is org.json.JSONArray -> a.length() == b.length() && (0 until a.length()).all { sameJSON(a.get(it), b.get(it)) }
            a is Number && b is Number -> a.toString() == b.toString()
            else -> a == b
        }
    }
}
