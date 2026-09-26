package app.netpilot.android

import io.nekohasekai.mihomo.Mihomo
import org.json.JSONObject

/** Primitive control only: private Native bindings and witnesses never cross JNI. */
internal interface AndroidOrdinaryRouteObservationPort {
    fun bind(provenance: AndroidRuntimeEvidenceProvenance, snapshot: AndroidRuntimeSnapshot, network: AndroidRoutingNetworkContext): Boolean
    fun bindAppliedSource(provenance: AndroidRuntimeEvidenceProvenance, source: AndroidAppliedArtifactSourceReceipt?, network: AndroidRoutingNetworkContext): Boolean = false
    fun clear(ownerEpoch: String)
}

internal class AndroidOrdinaryRouteObservationBridge(
    private val nativeBind: (String) -> String,
    private val nativeClear: (String) -> Unit,
) : AndroidOrdinaryRouteObservationPort {
    override fun bindAppliedSource(provenance: AndroidRuntimeEvidenceProvenance, source: AndroidAppliedArtifactSourceReceipt?, network: AndroidRoutingNetworkContext): Boolean {
        if (source == null || !source.matches(provenance.profileID, provenance.owner.artifact)) return false
        return bindOriginal(provenance, source.profileID, source.profileContentSHA256, source.configurationRevision,
            source.sourceStateVersion, source.artifactSHA256, network, true)
    }

    override fun bind(provenance: AndroidRuntimeEvidenceProvenance, snapshot: AndroidRuntimeSnapshot, network: AndroidRoutingNetworkContext): Boolean {
        val hash = Regex("sha256:[0-9a-f]{64}")
        if (snapshot.profileID != provenance.profileID || !snapshot.stateVersion.covers(provenance.owner.artifact.sourceStateVersion) ||
            !hash.matches(snapshot.profileContentSHA256) || !hash.matches(snapshot.configurationRevision)) return false
        return bindOriginal(provenance, snapshot.profileID, snapshot.profileContentSHA256, snapshot.configurationRevision,
            snapshot.stateVersion, "sha256:${provenance.owner.artifact.configSHA256}", network, false)
    }

    private fun bindOriginal(provenance: AndroidRuntimeEvidenceProvenance, profileID: String, profileContentSHA256: String,
        configurationRevision: String, sourceStateVersion: AndroidCoreStateVersion, artifact: String,
        network: AndroidRoutingNetworkContext, originalApply: Boolean): Boolean {
        val epoch = "${provenance.producer.opaqueID}:${provenance.producer.generation}"
        val transport = when (network.transport) {
            AndroidRoutingNetworkTransport.WIFI -> "wifi"
            AndroidRoutingNetworkTransport.ETHERNET -> "ethernet"
            AndroidRoutingNetworkTransport.CELLULAR -> "cellular"
            AndroidRoutingNetworkTransport.OTHER -> "other"
        }
        val input = JSONObject().put("profile", JSONObject().put("id", profileID).put("content_sha256", profileContentSHA256))
            .put("configuration_revision", configurationRevision).put("artifact_sha256", artifact).put("owner_epoch", epoch)
            .put("minimum_state_version", JSONObject().put("lineage", sourceStateVersion.lineage).put("generation", sourceStateVersion.generation))
            .put("network", JSONObject().put("android_network_generation", network.androidNetworkGeneration).put("revision", network.revision)
                .put("transport", transport).put("metered", network.metered).put("ipv4_available", network.ipv4Available)
                .put("ipv6_available", network.ipv6Available).put("dns_epoch", network.dnsEpoch).put("route_epoch", network.routeEpoch)
                .put("stable_underlay_sha256", network.stableUnderlaySHA256))
        if (originalApply) input.put("original_apply", true)
        val result = BoundedNativeJSON(nativeBind(input.toString())).objectValue()
        result.keysExactly(setOf("owner_epoch", "artifact_sha256", "configuration_revision"))
        require(result.string("owner_epoch") == epoch && result.string("artifact_sha256") == artifact &&
            result.string("configuration_revision") == configurationRevision) { "ordinary binding receipt differs from captured source" }
        return true
    }
    override fun clear(ownerEpoch: String) = nativeClear(ownerEpoch)
}

internal object AndroidOrdinaryRouteObservation : AndroidOrdinaryRouteObservationPort by AndroidOrdinaryRouteObservationBridge(
    Mihomo::bindOrdinaryRouteObservationJSON, Mihomo::clearOrdinaryRouteObservation,
)

internal data class AndroidOrdinaryRouteObservationRow(val sequence: Long, val disposition: String, val reason: String)
internal data class AndroidOrdinaryRouteObservationReceipt(val rows: List<AndroidOrdinaryRouteObservationRow>) {
    companion object {
        /** Null means Native deferred this exact batch and issued no receipts. */
        fun decode(encoded: String, batch: AndroidNativeRouteAttemptBatch): AndroidOrdinaryRouteObservationReceipt? {
            require(encoded.toByteArray(Charsets.UTF_8).size <= 64 * 1024)
            val root = BoundedNativeJSON(encoded).objectValue()
            require(root.string("buffer_epoch") == batch.epoch && root.string("batch_token") == batch.token &&
                root.uint64("last_sequence") == batch.lastSequence) { "ordinary persistence receipt belongs to another pending batch" }
            if ("retry" in root) {
                root.keysExactly(setOf("buffer_epoch", "batch_token", "last_sequence", "retry"))
                require(root.boolean("retry"))
                return null
            }
            root.keysExactly(setOf("buffer_epoch", "batch_token", "last_sequence", "rows"))
            val rows = root.array("rows", 128).map { value ->
                val row = value.nativeObject()
                row.keysExactly(setOf("sequence", "disposition", "reason_code"))
                val disposition = row.string("disposition")
                val reason = row.string("reason_code")
                require(disposition in setOf("accepted", "duplicate", "rejected", "other") &&
                    reason.isNotBlank() && reason.length <= 128 && reason.none(Char::isISOControl))
                AndroidOrdinaryRouteObservationRow(row.uint64("sequence"), disposition, reason)
            }
            require(rows.size == batch.entries.size && rows.zip(batch.entries).all { (row, entry) -> row.sequence == entry.sequence }) {
                "ordinary persistence receipt is not one-to-one in original order"
            }
            rows.zip(batch.entries).forEach { (row, entry) ->
                val event = entry.event
                val ordinary = event.planIdentity.isEmpty() && event.planGeneration == 0L && event.targetScopeIdentity.isEmpty() &&
                    event.targetScopeEpoch == 0L && event.targetEpoch == 0L && event.routeSelectionKind.isEmpty() &&
                    event.temporaryRecordId.isEmpty() && event.temporaryRecordRevision == 0L && event.temporaryExecutionIdentitySha256.isEmpty() &&
                    event.temporaryRoutesEpoch == 0L && event.persistentRecordId.isEmpty() && event.persistentRecordRevision == 0L &&
                    event.persistentExecutionIdentitySha256.isEmpty() && event.persistentRoutesEpoch == 0L && event.transferTrialIdentitySha256.isEmpty()
                require(if (!ordinary) row.disposition == "other" && row.reason == "separate_reporter" else when (row.disposition) {
                    "accepted" -> row.reason == "ordinary_native_history_only"
                    "duplicate" -> row.reason == "ordinary_already_recorded"
                    "rejected" -> row.reason in setOf("ordinary_source_unavailable", "ordinary_history_cleared", "conflicting_duplicate")
                    else -> false
                }) { "ordinary receipt changed the original row's evidence class" }
            }
            return AndroidOrdinaryRouteObservationReceipt(rows)
        }
    }
}
