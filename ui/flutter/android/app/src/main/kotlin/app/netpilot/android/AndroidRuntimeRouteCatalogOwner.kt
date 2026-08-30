package app.netpilot.android

import io.nekohasekai.mihomo.Mihomo
import org.json.JSONObject

internal val AndroidTunnelArtifactDescriptor.routeAuthorityHash: String
    get() = "sha256:$configSHA256"

internal interface AndroidRuntimeRouteCatalogOwnerPort {
    fun bind(ownerEpoch: String, artifactSHA256: String)
    fun clear(ownerEpoch: String)
    /** Detached current source only; no owner acquisition or consent renewal. */
    fun read(): AndroidRouteAuthoritySource? = null
}

internal data class AndroidRouteAuthoritySource(val ownerEpoch: String, val artifactSHA256: String, internal val nativeRuntimeToken: String, val profileID: String = "")

/** Only the monitor's existing lifecycle lane establishes/revokes this owner. */
internal object AndroidRuntimeRouteCatalogOwner : AndroidRuntimeRouteCatalogOwnerPort {
    override fun read(): AndroidRouteAuthoritySource {
        val raw=Mihomo.routeAuthorityOwnerJSON()
        val value=JSONObject(raw)
        require(value.keys().asSequence().toSet()==setOf("owner_epoch","artifact_sha256","native_runtime_token"))
        val owner=value.getString("owner_epoch"); val artifact=value.getString("artifact_sha256"); val token=value.getString("native_runtime_token")
        require(Regex("rm1:[0-9a-f]{32}:[1-9][0-9]{0,18}").matches(owner) && Regex("sha256:[0-9a-f]{64}").matches(artifact) && Regex("[0-9a-f]{32}").matches(token))
        require(Mihomo.routeAuthorityOwnerJSON()==raw) { "native catalog owner changed during source read" }
        return AndroidRouteAuthoritySource(owner,artifact,token)
    }
    override fun bind(ownerEpoch: String, artifactSHA256: String) {
        val raw = Mihomo.bindRouteAuthorityOwnerJSON(ownerEpoch, artifactSHA256)
        val value = JSONObject(raw)
        require(value.getString("owner_epoch") == ownerEpoch)
        require(value.getString("artifact_sha256") == artifactSHA256)
        require(Regex("[0-9a-f]{32}").matches(value.getString("native_runtime_token")))
        require(Mihomo.routeAuthorityOwnerJSON() == raw) { "native catalog owner changed during bind" }
    }

    override fun clear(ownerEpoch: String) = Mihomo.clearRouteAuthorityOwner(ownerEpoch)
}
