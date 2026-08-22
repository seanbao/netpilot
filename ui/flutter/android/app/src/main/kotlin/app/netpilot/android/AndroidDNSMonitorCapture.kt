package app.netpilot.android

import java.util.concurrent.atomic.AtomicReference

internal data class AndroidDNSMonitorCaptureOwner(
    val source: AndroidDNSCaptureSource,
    val provenance: AndroidRuntimeEvidenceProvenance,
    val isCurrent: () -> Boolean,
)

/** The registry is an ephemeral runtime capability, never restored from Core history or UI. */
internal object AndroidDNSMonitorCaptureAuthority {
    private val owner = AtomicReference<AndroidDNSMonitorCaptureOwner?>(null)
    fun publish(value: AndroidDNSMonitorCaptureOwner) { owner.set(value) }
    fun current(): AndroidDNSMonitorCaptureOwner? = owner.get()?.takeIf { it.isCurrent() }
    fun clear(ownerEpoch: String) {
        while (true) {
            val old = owner.get() ?: return
            if (old.source.ownerEpoch != ownerEpoch || owner.compareAndSet(old, null)) return
        }
    }
}

internal class AndroidDNSMonitorCapture(
    private val native: AndroidNativeDNSCapturePort,
    private val applied: AndroidDNSAppliedContextStore,
) {
    fun ensure(
        provenance: AndroidRuntimeEvidenceProvenance,
        network: AndroidRoutingNetworkContext,
        isCurrent: () -> Boolean,
        ownerIsCurrent: () -> Boolean,
    ): AndroidDNSCaptureSource? {
        if (!isCurrent()) return null
        val producer = provenance.toProto().producer
        val requested = AndroidDNSCaptureSource.forOwner("${producer.opaqueId}:${producer.generation}",
            "sha256:${provenance.owner.artifact.configSHA256}", network)
        return applied.withCurrent(network) { publication ->
            if (!isCurrent()) return@withCurrent null
            val before = AndroidDNSCaptureStatus.decode(native.status())
            if (before.systemDNSPublicationToken != publication || before.loadedArtifactSHA256 != requested.artifactSHA256) return@withCurrent null
            val existing = before.source
            val installed = if (existing != null && existing.copy(captureID = "") == requested) existing else {
                val payload = """{"expected_runtime_token":"${before.runtimeToken}","expected_system_dns_publication_token":"$publication","source":${requested.json()}}"""
                val after = AndroidDNSCaptureStatus.decode(native.install(payload))
                require(after.runtimeToken == before.runtimeToken && after.systemDNSPublicationToken == publication)
                require(after.loadedArtifactSHA256 == requested.artifactSHA256)
                requireNotNull(after.source).also { require(it.copy(captureID = "") == requested) }
            }
            if (!isCurrent()) return@withCurrent null
            AndroidDNSMonitorCaptureAuthority.publish(AndroidDNSMonitorCaptureOwner(installed, provenance, ownerIsCurrent))
            installed
        }
    }
    fun clear(ownerEpoch: String) {
        AndroidDNSMonitorCaptureAuthority.clear(ownerEpoch)
        native.clear(ownerEpoch)
    }
}
