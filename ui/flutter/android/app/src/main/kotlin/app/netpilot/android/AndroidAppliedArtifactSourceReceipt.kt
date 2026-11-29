package app.netpilot.android

/**
 * Process-local receipt from the single actual Core compilation immediately
 * preceding this native dispatch. It is not persisted, reconstructed from a
 * descriptor, or a routing permission. Native independently joins its private
 * compiler ticket and the actual owner/DNS objects.
 */
internal class AndroidAppliedArtifactSourceReceipt private constructor(
    val profileID: String,
    val profileContentSHA256: String,
    val configurationRevision: String,
    val sourceStateVersion: AndroidCoreStateVersion,
    val artifactSHA256: String,
    val effectiveSmartRouting: Boolean,
    val appScope: AndroidAppVpnScope?,
) {
    private val self: AndroidAppliedArtifactSourceReceipt = this

    fun matches(profileID: String, artifact: AndroidTunnelArtifactDescriptor): Boolean =
        self === this && this.profileID == profileID &&
            artifactSHA256 == "sha256:${artifact.sha256}" &&
            sourceStateVersion.covers(artifact.sourceStateVersion) &&
            effectiveSmartRouting == artifact.smartRouting

    override fun toString(): String = "AndroidAppliedArtifactSourceReceipt([original apply source])"

    companion object {
        private val SOURCE_SHA256 = Regex("sha256:[0-9a-f]{64}")

        /** Only the trusted reissuer calls this after its actual prepare result. */
        fun fromCompilation(
            candidate: AndroidCoreExecutableArtifactSnapshot,
            materialization: AndroidPlatformTunnelSessionMaterialization,
        ): AndroidAppliedArtifactSourceReceipt? {
            require(candidate.profileID == materialization.profileID &&
                candidate.configHash == materialization.descriptor.sha256 &&
                candidate.sourceStateVersion.covers(materialization.descriptor.sourceStateVersion) &&
                candidate.effectiveSmartRouting == materialization.descriptor.smartRouting) {
                "original apply source differs from the exact executing artifact"
            }
            // Old trusted test ports have no source receipt. Actual production
            // OP109 consumers require both original fields; never fill either
            // from a later runtime snapshot or a claimed compiled-byte hash.
            if (candidate.profileContentSHA256.isEmpty() && candidate.configurationRevision.isEmpty()) return null
            require(SOURCE_SHA256.matches(candidate.profileContentSHA256) &&
                SOURCE_SHA256.matches(candidate.configurationRevision)) {
                "original apply compilation omitted or malformed its source identity"
            }
            return AndroidAppliedArtifactSourceReceipt(candidate.profileID, candidate.profileContentSHA256,
                candidate.configurationRevision, candidate.sourceStateVersion,
                "sha256:${candidate.configHash}", candidate.effectiveSmartRouting, candidate.appScope)
        }
    }
}
