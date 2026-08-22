package app.netpilot.android

import android.content.Context
import android.net.ConnectivityManager
import android.net.DnsResolver
import android.net.NetworkCapabilities
import android.os.Build
import android.os.CancellationSignal
import android.os.SystemClock
import java.net.InetAddress
import java.net.SocketTimeoutException
import java.net.URI
import java.util.UUID
import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicReference
import java.util.concurrent.atomic.AtomicInteger
import javax.net.ssl.SSLSocketFactory
import org.json.JSONArray
import org.json.JSONObject

internal data class AndroidTargetLabDownloadTarget(
    val target: AndroidTargetLabTarget,
    val bodyBytes: Int,
    val bodySHA256: String,
    val stallAfterBytes: Int,
)

/** One complete resource over the caller's system VPN. DNS and transfer share one wall-clock budget. */
internal object AndroidTargetLabDownload {
    fun request(
        context: Context, fixture: AndroidTargetLabDownloadTarget, label: String, timeoutMS: Int,
        tls: SSLSocketFactory, trustFacts: JSONObject, onConnected: (JSONObject) -> Unit,
    ): JSONObject = request(context, fixture, label, timeoutMS, tls, trustFacts, Long.MAX_VALUE, onConnected)

    fun request(
        context: Context, fixture: AndroidTargetLabDownloadTarget, label: String, timeoutMS: Int,
        tls: SSLSocketFactory, trustFacts: JSONObject, absoluteDeadline: Long, onConnected: (JSONObject) -> Unit,
    ): JSONObject {
        check(Build.VERSION.SDK_INT >= 29) { "bounded platform DNS fixture requires API29" }
        val target = fixture.target
        val id = "req-${UUID.randomUUID().toString().replace("-", "")}"
        val began = SystemClock.elapsedRealtime()
        check(timeoutMS in 1..30_000)
        val deadline = ScopedAuthorityReadFence.childDeadline(began, timeoutMS, absoluteDeadline)
        val started = System.currentTimeMillis()
        val row = JSONObject().put("request_id", id).put("target", target.name).put("label", label)
            .put("hostname", target.url.host).put("port", target.url.port).put("protocol", "tcp")
            .put("expected_egress", target.expectedEgress).put("baseline_control", true)
            .put("expected_body_bytes", fixture.bodyBytes).put("expected_body_sha256", fixture.bodySHA256)
            .put("tls_trust", JSONObject(trustFacts.toString())).put("success", false)
            .put("http_request_state", "not_started").put("observed_body_bytes", 0)
            .put("evidence_scope", "controlled complete-body client; requires independent source/socket receipt join")
        val cancellation = CancellationSignal()
        val executor = Executors.newSingleThreadExecutor { runnable ->
            Thread(runnable, "netpilot-test-download-dns").apply { isDaemon = true }
        }
        var phase = "system_dns"
        try {
            val connectivity = checkNotNull(context.getSystemService(ConnectivityManager::class.java))
            val network = checkNotNull(connectivity.activeNetwork)
            val capabilities = checkNotNull(connectivity.getNetworkCapabilities(network))
            val isVpn = capabilities.hasTransport(NetworkCapabilities.TRANSPORT_VPN)
            row.put("dns_network_handle", network.networkHandle).put("dns_network_is_vpn", isVpn)
                .put("dns_network_selection", "current_application_vpn")
                .put("process_network_bound", connectivity.boundNetworkForProcess != null)
            check(isVpn && connectivity.boundNetworkForProcess == null) { "download requires the current unbound application VPN" }
            val done = CountDownLatch(1)
            val addresses = AtomicReference<List<InetAddress>>()
            val error = AtomicReference<Throwable>()
            val responseCode = AtomicInteger(-1)
            // Select the observed application VPN for DNS, never its physical underlay.
            // The business socket remains unbound and must separately match the actual TUN flow.
            check(SystemClock.elapsedRealtime() < deadline) { "download deadline before DNS query" }
            DnsResolver.getInstance().query(network, target.url.host, DnsResolver.TYPE_A, DnsResolver.FLAG_EMPTY,
                executor, cancellation, object : DnsResolver.Callback<List<InetAddress>> {
                    override fun onAnswer(answer: List<InetAddress>, rcode: Int) {
                        responseCode.set(rcode)
                        if (rcode == 0) addresses.set(answer) else error.set(IllegalStateException("DNS rcode $rcode"))
                        done.countDown()
                    }
                    override fun onError(failure: DnsResolver.DnsException) { error.set(failure); done.countDown() }
                })
            val dnsLeft = deadline - SystemClock.elapsedRealtime()
            if (dnsLeft <= 0 || !done.await(dnsLeft, TimeUnit.MILLISECONDS)) throw SocketTimeoutException("DNS deadline")
            row.put("dns_response_code", responseCode.get())
            error.get()?.let { throw it }
            val resolved = checkNotNull(addresses.get())
            check(resolved.size in 1..16 && resolved.all { it.address.size == 4 })
            val dnsMS = SystemClock.elapsedRealtime() - began
            row.put("dns_elapsed_ms", dnsMS).put("dns_addresses", JSONArray(resolved.map { it.hostAddress }))
            check(connectivity.activeNetwork == network && connectivity.boundNetworkForProcess == null) { "application VPN changed during DNS" }
            val resource = URI("${target.url}/v1/download/$id")
            phase = "complete_download_client"
            val remaining = deadline - SystemClock.elapsedRealtime()
            if (remaining <= 0) throw SocketTimeoutException("DNS/setup consumed transfer deadline")
            val result = CompleteDownloadClient.download(resource, resolved.first(), remaining.toInt(),
                fixture.bodyBytes, fixture.bodySHA256, tls) { evidence ->
                check(SystemClock.elapsedRealtime() < deadline && !Thread.currentThread().isInterrupted) { "download deadline before native correlation" }
                val details = JSONObject(evidence).put("request_id", id)
                onConnected(details)
                check(SystemClock.elapsedRealtime() < deadline && !Thread.currentThread().isInterrupted) { "download deadline after native correlation" }
                details.keys().forEach { key -> evidence[key] = details.get(key) }
            }
            CompleteDownloadClient.appendResult(row, result)
            if (SystemClock.elapsedRealtime() >= deadline) row.put("deadline_exceeded", true).put("success", false)
            row.put("transfer_started_unix_ms", result["started_unix_ms"])
                .put("transfer_elapsed_ms", result["elapsed_ms"])
        } catch (failure: Throwable) {
            row.put("success", false).put("failure_type", failure.javaClass.simpleName)
                .put("failure_phase", phase).put("failure_causes", AndroidTargetFailureEvidence.causes(failure))
        } finally {
            cancellation.cancel()
            executor.shutdownNow()
            row.put("started_unix_ms", started).put("ended_unix_ms", System.currentTimeMillis())
                .put("elapsed_ms", SystemClock.elapsedRealtime() - began)
        }
        return row
    }
}
