package app.netpilot.android

/**
 * Captured transport facts. This is not a Core-admitted RouteCatalog and has no
 * graph path IDs or execution permission. Profile content and graph binding
 * must be joined by Core against its committed state and a trusted reader.
 */
internal data class AndroidRuntimeRouteAuthorityCatalogRead(
    val provenance: AndroidRuntimeEvidenceProvenance,
    val sourceStateVersion: AndroidCoreStateVersion,
    val configurationRevision: String,
    val header: AndroidNativeRouteAuthorityHeader,
    val rows: List<AndroidNativeRouteAuthorityRule>,
    val rawHeader: String,
    val rawPages: List<String>,
)

/** A control-plane reader. The caller supplies the real monitor/native owner fence. */
internal class AndroidRuntimeRouteAuthorityCatalogReader(
    private val native: AndroidNativeRouteAuthorityCatalogPort = AndroidMihomoRouteAuthorityCatalogNative,
) {
    /**
     * [snapshot] must come from a fresh Core read. [isCurrent] must describe the
     * same monitor/owner, never a current-profile ID rebuilt midway through a
     * read. [withNativeOwner] runs each JNI call under its existing lifecycle
     * fence; no Core work is run under that fence. A source/owner change rejects
     * the whole result. The caller/Core must recheck before later admission.
     */
    fun read(
        snapshot: AndroidRuntimeSnapshot,
        provenance: AndroidRuntimeEvidenceProvenance,
        isCurrent: () -> Boolean,
        withNativeOwner: (() -> String) -> String,
    ): AndroidRuntimeRouteAuthorityCatalogRead {
        require(provenance.producer.kind == AndroidRuntimeEvidenceProducerKind.ConnectionMonitor)
        require(snapshot.profileID == provenance.profileID)
        require(snapshot.stateVersion.covers(provenance.owner.artifact.sourceStateVersion))
        AndroidNativeRouteAuthorityCodec.sha(snapshot.configurationRevision)
        val expectedArtifact = "sha256:${provenance.owner.artifact.configSHA256}"
        AndroidNativeRouteAuthorityCodec.sha(expectedArtifact)
        fun call(action: () -> String): String {
            check(isCurrent()) { "native catalog owner changed" }
            val raw = withNativeOwner {
                check(isCurrent()) { "native catalog owner changed" }
                action().also { check(isCurrent()) { "native catalog owner changed" } }
            }
            check(isCurrent()) { "native catalog owner changed" }
            return raw
        }
        val rawHeader = call(native::begin)
        val header = AndroidNativeRouteAuthorityCodec.header(rawHeader)
        require(header.loadedArtifactSHA256 == expectedArtifact) { "catalog was captured from another loaded artifact" }
        val rows = ArrayList<AndroidNativeRouteAuthorityRule>(header.bindingCount)
        val rawPages = ArrayList<String>(header.pages.size)
        for (descriptor in header.pages) {
            val raw = call { native.page(header.captureID, descriptor.offset) }
            rows += AndroidNativeRouteAuthorityCodec.page(raw, header, descriptor)
            rawPages += raw
        }
        require(rows.size == header.bindingCount)
        val identities = rows.map { listOf(it.ruleSpace, it.ruleIndex, it.ruleFingerprint, it.originalAdapter) }
        require(identities.toSet().size == identities.size) { "native catalog repeats an exact binding row" }
        val objectCount = rows.map { it.ruleSpace to it.ruleIndex }.toSet().size
        // Empty SUB-RULE tables can have actual objects with no output binding.
        require(objectCount <= header.ruleObjectCount)
        val finalHeader = call { native.validate(header.captureID) }
        require(finalHeader == rawHeader) { "native catalog source changed while assembling pages" }
        check(isCurrent()) { "native catalog owner changed before publication" }
        return AndroidRuntimeRouteAuthorityCatalogRead(provenance, snapshot.stateVersion, snapshot.configurationRevision,
            header, frozenCatalogList(rows), rawHeader, frozenCatalogList(rawPages))
    }
}
