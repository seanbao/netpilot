package app.netpilot.android

import java.util.UUID
import org.json.JSONObject

/** One actual start's immutable source; no registry, restored capability or grant. */
internal class AndroidPrestackObservationContext private constructor(
    val ownerEpoch: String,
    val source: AndroidAppliedArtifactSourceReceipt,
) {
    fun encoded(network: AndroidRoutingNetworkContext, publicationToken: String): String {
        require(Regex("[0-9a-f]{32}").matches(publicationToken))
        val transport = when (network.transport) {
            AndroidRoutingNetworkTransport.WIFI -> "wifi"
            AndroidRoutingNetworkTransport.ETHERNET -> "ethernet"
            AndroidRoutingNetworkTransport.CELLULAR -> "cellular"
            AndroidRoutingNetworkTransport.OTHER -> "other"
        }
        val observation = JSONObject().put("profile", JSONObject().put("id", source.profileID).put("content_sha256", source.profileContentSHA256))
            .put("configuration_revision", source.configurationRevision).put("artifact_sha256", source.artifactSHA256)
            .put("owner_epoch", ownerEpoch).put("original_apply", true)
            .put("minimum_state_version", JSONObject().put("lineage", source.sourceStateVersion.lineage).put("generation", source.sourceStateVersion.generation))
            .put("network", JSONObject().put("android_network_generation", network.androidNetworkGeneration).put("revision", network.revision)
                .put("transport", transport).put("metered", network.metered).put("ipv4_available", network.ipv4Available)
                .put("ipv6_available", network.ipv6Available).put("dns_epoch", network.dnsEpoch).put("route_epoch", network.routeEpoch)
                .put("stable_underlay_sha256", network.stableUnderlaySHA256))
        return JSONObject().put("observation", observation).put("expected_system_dns_publication_token", publicationToken).toString()
    }

    companion object {
        fun create(profileID: String, owner: AndroidTunnelArtifactOwner, source: AndroidAppliedArtifactSourceReceipt?,
            nonce: () -> String = { UUID.randomUUID().toString().replace("-", "").lowercase() }): AndroidPrestackObservationContext? {
            if (source == null) return null
            require(source.matches(profileID, owner.artifact)) { "prestack source differs from actual executing owner" }
            val id = nonce()
            require(Regex("[0-9a-f]{32}").matches(id) && id != "0".repeat(32))
            return AndroidPrestackObservationContext("rm1:$id:1", source)
        }
        fun validEpoch(epoch: String): Boolean = Regex("rm1:[0-9a-f]{32}:1").matches(epoch) && !epoch.contains(":${"0".repeat(32)}:")
    }
}
