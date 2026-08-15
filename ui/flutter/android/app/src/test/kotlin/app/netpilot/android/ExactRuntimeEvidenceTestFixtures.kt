package app.netpilot.android

internal fun exactRuntimeTestOwner(
    sessionRef: AndroidTunnelSessionRef =
        AndroidTunnelSessionRef("1".repeat(64), 1),
    revision: Long = 1,
    updatedUnixMs: Long = 1_800_000_000_000L,
    configSHA256: String = "2".repeat(64),
    sourceStateVersion: AndroidCoreStateVersion =
        AndroidCoreStateVersion("s1:${"3".repeat(32)}", 1),
    smartRouting: Boolean = false,
): AndroidTunnelArtifactOwner = AndroidTunnelArtifactOwner(
    sessionCursor = AndroidTunnelSessionCursor(
        ref = sessionRef,
        revision = revision,
        updatedUnixMs = updatedUnixMs,
    ),
    artifact = AndroidTunnelArtifactDescriptor(
        content = AndroidTunnelArtifactContentIdentity(
            sha256 = configSHA256,
            sizeBytes = 2,
        ),
        provenance = AndroidTunnelArtifactProvenance(
            sourceStateVersion = sourceStateVersion,
            smartRouting = smartRouting,
        ),
    ),
)

internal fun exactRuntimeTestProvenance(
    profileID: String,
    owner: AndroidTunnelArtifactOwner = exactRuntimeTestOwner(),
    kind: AndroidRuntimeEvidenceProducerKind =
        AndroidRuntimeEvidenceProducerKind.ConnectionMonitor,
    producerGeneration: Long = 1,
): AndroidRuntimeEvidenceProvenance = AndroidRuntimeEvidenceProvenance(
    profileID = profileID,
    owner = owner,
    producer = AndroidRuntimeEvidenceProducerRef(
        opaqueID = "${kind.opaquePrefix}:${"4".repeat(32)}",
        generation = producerGeneration,
        kind = kind,
    ),
)
