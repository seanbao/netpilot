package app.netpilot.android

import java.math.BigInteger
import org.json.JSONObject

/** Detached native collection metadata, never consent, a lease, or per-flow success. */
internal data class AndroidScopedEnhancementExecutionStatus(
    val installed: Boolean,
    val current: Boolean,
    val scopeCount: Int,
    val ownerEpoch: String,
    val loadedArtifactSHA256: String,
    val validUntilUnixMS: Long,
    val networkContextID: String,
    val androidNetworkGeneration: Long,
    val networkGeneration: Long,
    val dnsEpoch: Long,
    val routeEpoch: Long,
    // Preserve the unsigned native epoch exactly; it is not a JVM signed clock.
    val nativeEpoch: String,
    val ruleRevision: String,
    val proxyRevision: String,
    val udpEnabled: Boolean,
    val udpSniffBlocked: Boolean,
) {
    val tcpOnly: Boolean get() = !udpEnabled

    /** Host observation may only narrow native Current, never create or renew it. */
    fun fencedToAndroidNetwork(network: AndroidRoutingNetworkContext): AndroidScopedEnhancementExecutionStatus {
        val stillCurrent = current && installed &&
            androidNetworkGeneration == network.androidNetworkGeneration &&
            networkGeneration == network.revision && dnsEpoch == network.dnsEpoch &&
            routeEpoch == network.routeEpoch
        return copy(current = stillCurrent, udpEnabled = stillCurrent && udpEnabled,
            udpSniffBlocked = stillCurrent && udpSniffBlocked)
    }

    companion object {
        fun decode(payload: String): AndroidScopedEnhancementExecutionStatus {
            require(payload.isNotEmpty() && payload.toByteArray(Charsets.UTF_8).size <= 4_096)
            val value = JSONObject(payload)
            val actualKeys = value.keys().asSequence().toSet()
            val hasUdpStatus = actualKeys == KEYS + UDP_KEYS
            require(hasUdpStatus || actualKeys == KEYS) { "scoped execution status keys differ" }
            // The native wire has scalar fields and literal canonical keys. Do not permit
            // duplicate-key collapse or escaped aliases to create a different status.
            val literalKeys = Regex("\"([a-z_0-9]+)\"\\s*:").findAll(payload).map { it.groupValues[1] }.toList()
            require(literalKeys.size == actualKeys.size && literalKeys.toSet() == actualKeys)
            require(value.uintText("schema_version") == "1")
            val status = AndroidScopedEnhancementExecutionStatus(
                installed = value.strictBoolean("installed"), current = value.strictBoolean("current"),
                scopeCount = value.nonnegativeLong("scope_count").also { require(it <= 64) }.toInt(),
                ownerEpoch = value.strictString("owner_epoch"),
                loadedArtifactSHA256 = value.strictString("loaded_artifact_sha256"),
                validUntilUnixMS = value.nonnegativeLong("valid_until_unix_ms"),
                networkContextID = value.strictString("network_context_id"),
                androidNetworkGeneration = value.nonnegativeLong("android_network_generation"),
                networkGeneration = value.nonnegativeLong("network_generation"),
                dnsEpoch = value.nonnegativeLong("dns_epoch"), routeEpoch = value.nonnegativeLong("route_epoch"),
                nativeEpoch = value.uintText("native_epoch", payload),
                ruleRevision = value.strictString("rule_revision"), proxyRevision = value.strictString("proxy_revision"),
                udpEnabled = hasUdpStatus && value.strictBoolean("udp_enabled"),
                udpSniffBlocked = hasUdpStatus && value.strictBoolean("udp_sniff_blocked"),
            )
            require(value.strictBoolean("tcp_only") == status.tcpOnly)
            require(status.current || !status.udpEnabled && !status.udpSniffBlocked)
            if (!status.installed) {
                require(!status.current && status.scopeCount == 0 && status.ownerEpoch.isEmpty() &&
                    status.loadedArtifactSHA256.isEmpty() && status.validUntilUnixMS == 0L &&
                    status.networkContextID.isEmpty() && status.androidNetworkGeneration == 0L &&
                    status.networkGeneration == 0L && status.dnsEpoch == 0L && status.routeEpoch == 0L &&
                    status.nativeEpoch == "0" && status.ruleRevision.isEmpty() && status.proxyRevision.isEmpty())
            } else {
                require(status.scopeCount in 1..64 && OWNER.matches(status.ownerEpoch) &&
                    SHA256.matches(status.loadedArtifactSHA256) && status.validUntilUnixMS > 0 &&
                    NETWORK_CONTEXT.matches(status.networkContextID) && status.androidNetworkGeneration > 0 &&
                    status.networkGeneration > 0 && status.dnsEpoch > 0 && status.routeEpoch > 0 &&
                    status.nativeEpoch != "0" && SHA256.matches(status.ruleRevision) && SHA256.matches(status.proxyRevision))
            }
            return status
        }

        private fun JSONObject.strictBoolean(key: String): Boolean =
            (get(key) as? Boolean) ?: error("scoped execution $key must be a boolean")
        private fun JSONObject.strictString(key: String): String =
            (get(key) as? String) ?: error("scoped execution $key must be a string")
        private fun JSONObject.uintText(key: String, rawPayload: String? = null): String {
            val number = get(key) as? Number ?: error("scoped execution $key must be an unsigned integer")
            // Android's org.json can round an overflowing Long to Double.
            // Read the already unique canonical numeric token directly for the
            // opaque uint64 native epoch, rather than round-tripping Number.
            val text = if (rawPayload == null) number.toString() else {
                val token = Regex("\"${Regex.escape(key)}\"\\s*:\\s*(0|[1-9][0-9]{0,19})\\s*(?=[,}])")
                    .find(rawPayload) ?: error("scoped execution $key is not an exact unsigned integer literal")
                token.groupValues[1]
            }
            require(UNSIGNED.matches(text) && BigInteger(text) <= MAX_UINT64) {
                "scoped execution $key must be an exact unsigned integer"
            }
            return text
        }
        private fun JSONObject.nonnegativeLong(key: String): Long =
            uintText(key).toLongOrNull() ?: error("scoped execution $key exceeds the Android scalar bound")

        private val OWNER = Regex("rm1:[0-9a-f]{32}:[1-9][0-9]{0,18}")
        private val SHA256 = Regex("sha256:[0-9a-f]{64}")
        private val NETWORK_CONTEXT = Regex("network:[0-9a-f]{32}")
        private val UNSIGNED = Regex("0|[1-9][0-9]{0,19}")
        private val MAX_UINT64 = BigInteger("18446744073709551615")
        private val KEYS = setOf("schema_version", "installed", "current", "scope_count", "owner_epoch",
            "loaded_artifact_sha256", "valid_until_unix_ms", "tcp_only", "network_context_id",
            "android_network_generation", "network_generation", "dns_epoch", "route_epoch", "native_epoch",
            "rule_revision", "proxy_revision")
        private val UDP_KEYS = setOf("udp_enabled", "udp_sniff_blocked")
    }
}

internal fun interface AndroidScopedEnhancementExecutionStatusPort {
    fun read(): String
}

internal object AndroidScopedEnhancementExecutionStatusNative : AndroidScopedEnhancementExecutionStatusPort {
    override fun read(): String = io.nekohasekai.mihomo.Mihomo.scopedEnhancementExecutionStatusJSON()
}

/** Direct current AAR binding; no reflected old-version or fake production fallback. */
internal class AndroidScopedEnhancementExecutionStatusReader(
    private val native: AndroidScopedEnhancementExecutionStatusPort = AndroidScopedEnhancementExecutionStatusNative,
) {
    fun read(): AndroidScopedEnhancementExecutionStatus = AndroidScopedEnhancementExecutionStatus.decode(native.read())
}
