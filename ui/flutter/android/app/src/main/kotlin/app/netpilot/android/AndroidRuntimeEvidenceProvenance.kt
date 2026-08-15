package app.netpilot.android

import app.netpilot.contract.v1.RuntimeEvidenceProducerKind
import app.netpilot.contract.v1.RuntimeEvidenceProducerRef
import app.netpilot.contract.v1.RuntimeEvidenceProvenance
import app.netpilot.contract.v1.TunnelArtifactIdentity
import app.netpilot.contract.v1.TunnelSessionCursor
import app.netpilot.contract.v1.TunnelSessionRef

internal enum class AndroidRuntimeEvidenceProducerKind(
    val opaquePrefix: String,
    val contractValue: RuntimeEvidenceProducerKind,
) {
    ConnectionMonitor(
        "rm1",
        RuntimeEvidenceProducerKind.RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR,
    ),
    AutomaticProbe(
        "ap1",
        RuntimeEvidenceProducerKind.RUNTIME_EVIDENCE_PRODUCER_KIND_AUTOMATIC_PROBE,
    ),
    ManualProbe(
        "mp1",
        RuntimeEvidenceProducerKind.RUNTIME_EVIDENCE_PRODUCER_KIND_MANUAL_PROBE,
    ),
    StartupSelfTest(
        "sp1",
        RuntimeEvidenceProducerKind.RUNTIME_EVIDENCE_PRODUCER_KIND_STARTUP_SELF_TEST,
    ),
}

internal data class AndroidRuntimeEvidenceProducerRef(
    val opaqueID: String,
    val generation: Long,
    val kind: AndroidRuntimeEvidenceProducerKind,
) {
    init {
        val match = PRODUCER_ID.matchEntire(opaqueID)
        require(
            match != null &&
                match.groupValues[1] == kind.opaquePrefix &&
                match.groupValues[2] != ZERO_PRODUCER_SUFFIX,
        ) { "runtime evidence producer ID is invalid" }
        require(generation > 0L) { "runtime evidence producer generation must be positive" }
    }

    private companion object {
        val PRODUCER_ID = Regex("(rm1|ap1|mp1|sp1):([0-9a-f]{32})")
        const val ZERO_PRODUCER_SUFFIX = "00000000000000000000000000000000"
    }
}

/**
 * Exact Host proof attached once per Core evidence batch and every path-probe response.
 *
 * The immutable owner comes from the durable/native owner join; neither a profile nor a timestamp
 * can substitute for this session cursor and artifact descriptor.
 */
internal data class AndroidRuntimeEvidenceProvenance(
    val profileID: String,
    val owner: AndroidTunnelArtifactOwner,
    val producer: AndroidRuntimeEvidenceProducerRef,
) {
    init {
        require(
            profileID.isNotBlank() &&
                profileID == profileID.trim() &&
                profileID.length <= 256 &&
                profileID.none(Char::isISOControl),
        ) { "runtime evidence profile ID is invalid" }
        require(SESSION_ID.matches(owner.sessionCursor.ref.token)) {
            "runtime evidence tunnel session ID is invalid"
        }
        require(owner.sessionCursor.ref.token != ZERO_SESSION_ID) {
            "runtime evidence tunnel session ID must be non-zero"
        }
        require(owner.sessionCursor.ref.generation > 0L)
        require(owner.sessionCursor.revision > 0L)
        require(owner.sessionCursor.updatedUnixMs > 0L)
    }

    fun toProto(): RuntimeEvidenceProvenance {
        val cursor = owner.sessionCursor
        val artifact = owner.artifact
        return RuntimeEvidenceProvenance.newBuilder()
            .setProfileId(profileID)
            .setTunnelSession(
                TunnelSessionCursor.newBuilder()
                    .setRef(
                        TunnelSessionRef.newBuilder()
                            .setOpaqueId(cursor.ref.token)
                            .setGeneration(cursor.ref.generation),
                    )
                    .setRevision(cursor.revision)
                    .setUpdatedUnixMs(cursor.updatedUnixMs),
            )
            .setTunnelArtifact(
                TunnelArtifactIdentity.newBuilder()
                    .setConfigSha256(artifact.configSHA256)
                    .setSourceStateVersion(artifact.sourceStateVersion.toProto())
                    .setSmartRouting(artifact.smartRouting),
            )
            .setProducer(
                RuntimeEvidenceProducerRef.newBuilder()
                    .setOpaqueId(producer.opaqueID)
                    .setGeneration(producer.generation)
                    .setKind(producer.kind.contractValue),
            )
            .build()
    }

    private companion object {
        val SESSION_ID = Regex("[0-9a-f]{64}")
        const val ZERO_SESSION_ID =
            "0000000000000000000000000000000000000000000000000000000000000000"
    }
}
