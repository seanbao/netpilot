package app.netpilot.android

import io.nekohasekai.mihomo.Mihomo
import app.netpilot.contract.v1.RuntimeDNSCaptureSource

private val dnsCaptureTokenPattern = Regex("[0-9a-f]{32}")
private val dnsCaptureOwnerPattern = Regex("rm1:([0-9a-f]{32}):([1-9][0-9]{0,18})")
private val dnsCaptureArtifactPattern = Regex("sha256:[0-9a-f]{64}")

internal data class AndroidDNSCaptureSource(
    val captureID: String,
    val ownerEpoch: String,
    val artifactSHA256: String,
    val androidNetworkGeneration: Long,
    val networkGeneration: Long,
    val dnsEpoch: Long,
    val networkContextID: String,
    val dnsContextID: String,
) {
    fun validate(allowMissingCaptureID: Boolean = false) {
        require((allowMissingCaptureID && captureID.isEmpty()) ||
            dnsCaptureTokenPattern.matches(captureID) && captureID != "0".repeat(32))
        val owner = dnsCaptureOwnerPattern.matchEntire(ownerEpoch)
        require(owner != null && owner.groupValues[1] != "0".repeat(32) && owner.groupValues[2].toLong() > 0)
        require(dnsCaptureArtifactPattern.matches(artifactSHA256))
        val (network, dns) = contextIDs(androidNetworkGeneration, networkGeneration, dnsEpoch)
        require(networkContextID == network && dnsContextID == dns)
    }

    fun json(): String {
        validate(allowMissingCaptureID = true)
        return """{"capture_id":"$captureID","owner_epoch":"$ownerEpoch","artifact_sha256":"$artifactSHA256","android_network_generation":$androidNetworkGeneration,"network_generation":$networkGeneration,"dns_epoch":$dnsEpoch,"network_context_id":"$networkContextID","dns_context_id":"$dnsContextID"}"""
    }

    companion object {
        val keys = setOf("capture_id", "owner_epoch", "artifact_sha256", "android_network_generation", "network_generation", "dns_epoch", "network_context_id", "dns_context_id")
        fun contextIDs(androidGeneration: Long, networkGeneration: Long, dnsEpoch: Long): Pair<String, String> {
            require(androidGeneration > 0 && networkGeneration > 0 && dnsEpoch > 0)
            val network = "dns-network-v1:$androidGeneration:$networkGeneration"
            return network to "$network:dns:$dnsEpoch"
        }
        fun decode(value: Map<String, Any?>): AndroidDNSCaptureSource? {
            value.keysExactly(keys, keys)
            if (value.isEmpty()) return null
            return fromFields(value).also { it.validate() }
        }
        fun fromFields(value: Map<String, Any?>): AndroidDNSCaptureSource = AndroidDNSCaptureSource(
            value.string("capture_id"), value.string("owner_epoch"), value.string("artifact_sha256"),
            value.uint64("android_network_generation"), value.uint64("network_generation"), value.uint64("dns_epoch"),
            value.string("network_context_id"), value.string("dns_context_id"),
        )
        fun forOwner(ownerEpoch: String, artifactSHA256: String, network: AndroidRoutingNetworkContext): AndroidDNSCaptureSource {
            val (networkID, dnsID) = contextIDs(network.androidNetworkGeneration, network.revision, network.dnsEpoch)
            return AndroidDNSCaptureSource("", ownerEpoch, artifactSHA256, network.androidNetworkGeneration,
                network.revision, network.dnsEpoch, networkID, dnsID).also { it.validate(true) }
        }
    }
}

internal data class AndroidDNSCaptureStatus(
    val runtimeToken: String,
    val systemDNSPublicationToken: String,
    val loadedArtifactSHA256: String,
    val source: AndroidDNSCaptureSource?,
    val configuredResolverAvailable: Boolean,
    val supportedTransportScope: String,
) {
    companion object {
        fun decode(encoded: String): AndroidDNSCaptureStatus {
            require(encoded.toByteArray(Charsets.UTF_8).size <= 8_192)
            val fields = BoundedNativeJSON(encoded).objectValue()
            fields.keysExactly(setOf("runtime_token", "system_dns_publication_token", "loaded_artifact_sha256", "source", "configured_resolver_available", "supported_transport_scope"))
            val runtime = fields.string("runtime_token")
            val publication = fields.string("system_dns_publication_token")
            require(dnsCaptureTokenPattern.matches(runtime))
            require(publication.isEmpty() || dnsCaptureTokenPattern.matches(publication))
            val artifact = fields.string("loaded_artifact_sha256")
            require(artifact.isEmpty() || dnsCaptureArtifactPattern.matches(artifact))
            require(fields.string("supported_transport_scope") == "configured_ip_direct_udp_tcp_only")
            return AndroidDNSCaptureStatus(runtime, publication, artifact,
                AndroidDNSCaptureSource.decode(fields["source"].nativeObject()),
                fields.boolean("configured_resolver_available"), fields.string("supported_transport_scope"))
        }
    }
}

internal interface AndroidNativeDNSCapturePort {
    fun status(): String
    fun install(encoded: String): String
    fun clear(ownerEpoch: String)
    fun invalidatePublication(publicationToken: String)
}
internal object AndroidNativeDNSCapture : AndroidNativeDNSCapturePort {
    override fun status() = Mihomo.dnsCaptureStatusJSON()
    override fun install(encoded: String) = Mihomo.installDNSCaptureContextJSON(encoded)
    override fun clear(ownerEpoch: String) = Mihomo.clearDNSCaptureContext(ownerEpoch)
    override fun invalidatePublication(publicationToken: String) = Mihomo.invalidateDNSCaptureForPublication(publicationToken)
}

/** Only successful DNS publication creates this applied-underlay receipt. */
internal class AndroidDNSAppliedContextStore(
    private val native: AndroidNativeDNSCapturePort,
) {
    private data class Receipt(val key: AndroidUnderlayKey, val token: String)
    private val lock = Any()
    private var receipt: Receipt? = null

    fun publish(key: AndroidUnderlayKey, token: String) = synchronized(lock) {
        require(dnsCaptureTokenPattern.matches(token))
        receipt = Receipt(key, token)
    }

    /** Must precede any physical-underlay side effect, including rollback. */
    fun invalidate() = synchronized(lock) {
        val old = receipt
        receipt = null
        if (old != null) native.invalidatePublication(old.token)
    }

    fun <T> withCurrent(network: AndroidRoutingNetworkContext, action: (String) -> T): T? = synchronized(lock) {
        val applied = receipt ?: return@synchronized null
        if (applied.key.monitorGeneration != network.androidNetworkGeneration ||
            applied.key.networkRevision != network.revision) return@synchronized null
        action(applied.token)
    }
}
internal val AndroidDNSAppliedContextAuthority = AndroidDNSAppliedContextStore(AndroidNativeDNSCapture)

internal fun AndroidDNSCaptureSource.toProto(): RuntimeDNSCaptureSource = RuntimeDNSCaptureSource.newBuilder()
    .setCaptureId(captureID).setOwnerEpoch(ownerEpoch).setArtifactSha256(artifactSHA256)
    .setAndroidNetworkGeneration(androidNetworkGeneration).setNetworkGeneration(networkGeneration)
    .setDnsEpoch(dnsEpoch).setNetworkContextId(networkContextID).setDnsContextId(dnsContextID).build()

internal fun RuntimeDNSCaptureSource.toAndroid(): AndroidDNSCaptureSource = AndroidDNSCaptureSource(
    captureId, ownerEpoch, artifactSha256, androidNetworkGeneration, networkGeneration, dnsEpoch,
    networkContextId, dnsContextId,
).also { it.validate() }
