package app.netpilot.android

import io.nekohasekai.netpilot.Netpilot
import java.io.ByteArrayOutputStream
import java.io.DataOutputStream
import java.net.Inet4Address
import java.net.InetAddress
import java.security.MessageDigest

/**
 * A hint for offline comparison only. Different places can have identical prefixes,
 * gateways and DNS. It is never an identity for binding, authorization or health.
 * Keep only a keyed digest of the canonical callback-local inputs.
 */
internal class AndroidLearningLink private constructor(
    val strictSupported: Boolean,
    private val linkDigest: String,
) {
    fun environment(transport: AndroidRoutingNetworkTransport): String {
        if (linkDigest.isEmpty() || transport == AndroidRoutingNetworkTransport.OTHER) return ""
        val source = "netpilot-environment-transport-v1\u0000${transport.name}\u0000$linkDigest"
        return "sha256:" + MessageDigest.getInstance("SHA-256")
            .digest(source.toByteArray(Charsets.UTF_8))
            .joinToString("") { "%02x".format(it.toInt() and 255) }
    }

    companion object {
        private val valid = Regex("sha256:[0-9a-f]{64}")

        fun missing(sdk: Int) = AndroidLearningLink(sdk >= 33, "")

        fun capture(
            sdk: Int,
            addresses: List<Pair<InetAddress, Int>>,
            gateways: List<InetAddress>,
            resolvers: List<InetAddress>,
            privateDNS: String,
            sign: (ByteArray) -> String,
        ): AndroidLearningLink {
            if (addresses.size !in 1..64 || gateways.size > 64 || resolvers.size !in 1..64 ||
                privateDNS.isBlank() || privateDNS.length > 512
            ) return missing(sdk)
            val prefixes = addresses.mapNotNull { (address, length) ->
                if (!isUsableUnicastLinkAddress(address) || length !in 1..address.address.size * 8) return@mapNotNull null
                // Use the advertised subnet. Do not preserve temporary IPv6 interface IDs
                // or a host address on point-to-point IPv4 links.
                val width = if (address is Inet4Address) {
                    if (length == 32) 24 else length
                } else minOf(length, 64)
                val bytes = address.address
                for (i in bytes.indices) {
                    val keep = (width - i * 8).coerceIn(0, 8)
                    bytes[i] = (bytes[i].toInt() and (255 shl (8 - keep))).toByte()
                }
                "${InetAddress.getByAddress(bytes).hostAddress}/$width"
            }.distinct().sorted()
            if (prefixes.isEmpty()) return missing(sdk)
            val input = ByteArrayOutputStream()
            DataOutputStream(input).use { out ->
                out.writeUTF("netpilot-network-learning-v1")
                fun strings(values: List<String>) {
                    out.writeInt(values.size)
                    values.forEach(out::writeUTF)
                }
                strings(prefixes)
                // Do not include scope IDs that may change across a reconnect.
                fun numeric(ip: InetAddress): String = checkNotNull(InetAddress.getByAddress(ip.address).hostAddress)
                strings(gateways.map(::numeric).distinct().sorted())
                // A resolver priority change can change the target. Keep its order.
                strings(resolvers.map(::numeric).distinct())
                out.writeUTF(privateDNS)
            }
            val digest = runCatching { sign(input.toByteArray()) }.getOrNull()
            return AndroidLearningLink(sdk >= 33, digest?.takeIf(valid::matches).orEmpty())
        }
    }
}

/**
 * One sample per committed Ready publication, not per packet or application request.
 * A match with missing or differing strict proof is counted separately. Only numeric
 * totals may leave the host diagnostics. The Go observer receives an opaque shadow
 * key fenced to the exact committed generation and revision, outside all locks.
 */
internal class AndroidNetworkLearning(
    private val now: () -> Long = System::nanoTime,
    private val publish: (Long, Long, String, String) -> Unit,
) {
    private class Previous(
        val handle: Long,
        val transport: AndroidRoutingNetworkTransport,
        val expensive: Boolean,
        val constrained: Boolean,
        val proof: String,
    )
    private class Seen(val proof: String, val at: Long)

    // Each admitted Ready contributes to exactly one outcome in one transport group.
    private class EnvironmentCounts {
        var unavailable = 0L
        var cold = 0L
        var match = 0L
        var weak = 0L
        val ready: Long get() = unavailable + cold + match + weak
    }

    private var previous: Previous? = null
    private var generation = 0L
    private var revision = 0L
    private val recent = linkedMapOf<String, Seen>()
    private var lastSample = 0L
    private var present = 0L
    private var unsupported = 0L
    private var unavailable = 0L
    private var stable = 0L
    private var changed = 0L
    private var handleChanged = 0L
    private var capabilitiesChanged = 0L
    private var otherChanged = 0L
    private val wifi = EnvironmentCounts()
    private val cellular = EnvironmentCounts()
    private val other = EnvironmentCounts()
    private var bridgeFailures = 0L

    fun observe(update: AndroidPhysicalNetworkReady<*>) {
        val link = update.learningLink ?: return
        val environment = link.environment(update.transport)
        if (!record(update, link, environment)) return
        runCatching {
            publish(update.ownerGeneration, update.revision, update.stableUnderlaySHA256, environment)
        }.onFailure { synchronized(this) { bridgeFailures++ } }
    }

    @Synchronized
    private fun record(
        update: AndroidPhysicalNetworkReady<*>,
        link: AndroidLearningLink,
        environment: String,
    ): Boolean {
        if (update.ownerGeneration < generation ||
            update.ownerGeneration == generation && update.revision <= revision
        ) return false
        generation = update.ownerGeneration
        revision = update.revision
        val at = now()
        if (at < lastSample || at - lastSample >= retentionNanos) {
            recent.clear()
            previous = null
        }
        lastSample = at
        val proof = update.stableUnderlaySHA256
        when {
            proof.isNotEmpty() -> present++
            !link.strictSupported -> unsupported++
            else -> unavailable++
        }
        val prior = previous
        if (prior != null && prior.proof.isNotEmpty() && proof.isNotEmpty()) {
            if (prior.proof == proof) {
                stable++
            } else {
                changed++
                // Observable differences in priority order. Several may co-occur.
                when {
                    prior.handle != update.networkHandle -> handleChanged++
                    prior.transport != update.transport || prior.expensive != update.expensive ||
                        prior.constrained != update.constrained -> capabilitiesChanged++
                    else -> otherChanged++
                }
            }
        }
        previous = Previous(update.networkHandle, update.transport, update.expensive, update.constrained, proof)
        recent.entries.removeAll { at - it.value.at >= retentionNanos }
        val counts = when (update.transport) {
            AndroidRoutingNetworkTransport.WIFI -> wifi
            AndroidRoutingNetworkTransport.CELLULAR -> cellular
            AndroidRoutingNetworkTransport.ETHERNET, AndroidRoutingNetworkTransport.OTHER -> other
        }
        if (environment.isEmpty()) {
            counts.unavailable++
        } else {
            val priorEnvironment = recent.remove(environment)
            when {
                priorEnvironment == null -> counts.cold++
                proof.isNotEmpty() && priorEnvironment.proof == proof -> counts.match++
                else -> counts.weak++
            }
            recent[environment] = Seen(proof, at)
            if (recent.size > 32) recent.remove(recent.keys.first())
        }
        return true
    }

    @Synchronized
    fun snapshot(): Map<String, Long> = mapOf(
        "learningHostReady" to wifi.ready + cellular.ready + other.ready,
        "learningHostProofPresent" to present,
        "learningHostProofUnsupported" to unsupported,
        "learningHostProofUnavailable" to unavailable,
        "learningHostProofStable" to stable,
        "learningHostProofChanged" to changed,
        "learningHostHandleChanged" to handleChanged,
        "learningHostCapabilitiesChanged" to capabilitiesChanged,
        "learningHostOtherChanged" to otherChanged,
        "learningHostEnvironmentUnavailable" to wifi.unavailable + cellular.unavailable + other.unavailable,
        "learningHostEnvironmentCold" to wifi.cold + cellular.cold + other.cold,
        "learningHostEnvironmentMatch" to wifi.match + cellular.match + other.match,
        "learningHostEnvironmentWeak" to wifi.weak + cellular.weak + other.weak,
        "learningHostWifiReady" to wifi.ready,
        "learningHostWifiEnvironmentUnavailable" to wifi.unavailable,
        "learningHostWifiEnvironmentCold" to wifi.cold,
        "learningHostWifiEnvironmentMatch" to wifi.match,
        "learningHostWifiEnvironmentWeak" to wifi.weak,
        "learningHostCellularReady" to cellular.ready,
        "learningHostCellularEnvironmentUnavailable" to cellular.unavailable,
        "learningHostCellularEnvironmentCold" to cellular.cold,
        "learningHostCellularEnvironmentMatch" to cellular.match,
        "learningHostCellularEnvironmentWeak" to cellular.weak,
        "learningHostOtherReady" to other.ready,
        "learningHostOtherEnvironmentUnavailable" to other.unavailable,
        "learningHostOtherEnvironmentCold" to other.cold,
        "learningHostOtherEnvironmentMatch" to other.match,
        "learningHostOtherEnvironmentWeak" to other.weak,
        "learningHostBridgeFailures" to bridgeFailures,
    )

    companion object {
        private const val retentionNanos = 24L * 60 * 60 * 1_000_000_000
        val process = AndroidNetworkLearning({ android.os.SystemClock.elapsedRealtimeNanos() }) { generation, revision, strict, environment ->
            Netpilot.observeLearningEnvironment(generation, revision, strict, environment)
        }
    }
}
