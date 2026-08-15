package app.netpilot.android

internal fun exactNativeRuntimeTopology(
    owner: AndroidTunnelArtifactOwner,
): AndroidPlatformNativeRuntimeTopologyObservation.ExactOwner {
    val observedUnixMs = maxOf(owner.sessionCursor.updatedUnixMs + 10, 100L)
    val state = AndroidPlatformNativeRuntimeDurableState(
        processEpoch = AndroidPlatformNativeRuntimeProcessEpoch("pe1:${"a".repeat(64)}"),
        processStartedUnixMs = 1,
        serviceGeneration = 1,
        lifecycle = AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady,
        resourceRevision = 2,
        activeReceiptKey = null,
        observedOwner = owner,
        updatedUnixMs = observedUnixMs,
        externalWitnessID = "test:exact-native-topology",
    )
    return AndroidPlatformNativeRuntimeTopologyObservation.ExactOwner(
        owner = owner,
        fence = AndroidPlatformNativeRuntimeStableStateFence(
            state = state,
            observedUnixMs = observedUnixMs,
            externalWitnessID = "test:exact-native-topology",
        ),
    )
}

internal fun exactNativeRuntimeTopologyPort(
    owner: () -> AndroidTunnelArtifactOwner,
): AndroidPlatformNativeRuntimeTopologyObservationPort =
    AndroidPlatformNativeRuntimeTopologyObservationPort {
        exactNativeRuntimeTopology(owner())
    }

internal fun exactNoOwnerNativeRuntimeTopology():
    AndroidPlatformNativeRuntimeTopologyObservation.ExactNoOwner {
    val state = AndroidPlatformNativeRuntimeDurableState(
        processEpoch = AndroidPlatformNativeRuntimeProcessEpoch("pe1:${"b".repeat(64)}"),
        processStartedUnixMs = 1,
        serviceGeneration = null,
        lifecycle = AndroidPlatformNativeRuntimeDurableLifecycle.Detached,
        resourceRevision = 2,
        activeReceiptKey = null,
        observedOwner = null,
        updatedUnixMs = 100,
        externalWitnessID = "test:exact-no-native-owner",
    )
    return AndroidPlatformNativeRuntimeTopologyObservation.ExactNoOwner(
        AndroidPlatformNativeRuntimeStableStateFence(
            state = state,
            observedUnixMs = 100,
            externalWitnessID = "test:exact-no-native-owner",
        ),
    )
}
