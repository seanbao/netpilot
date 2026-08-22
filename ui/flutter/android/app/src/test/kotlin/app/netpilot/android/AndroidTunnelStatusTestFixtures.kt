package app.netpilot.android

internal fun tunnelRuntimeFixture(
    hostRuntimeActive: Boolean? = false,
    ingressActive: Boolean? = false,
    controlEndpointActive: Boolean? = false,
    nativeOwnerConfirmed: Boolean? = null,
    controlHost: String? = null,
    controlPort: Int? = null,
    monitor: AndroidRuntimeMonitorSnapshot? = null,
    events: List<AndroidVpnRuntimeEvent> = emptyList(),
    observedUnixMs: Long? = 1_000L,
    activeSinceUnixMs: Long? = null,
    activeElapsedMs: Long? = null,
    transition: AndroidVpnTransitionPhase? = AndroidVpnTransitionPhase.Idle,
    transitionStartedUnixMs: Long? = null,
    transitionElapsedMs: Long? = null,
    transitionTimeoutMs: Long? = null,
): AndroidTunnelRuntimeSnapshot = AndroidTunnelRuntimeSnapshot(
    hostRuntimeActive = hostRuntimeActive,
    ingressActive = ingressActive,
    controlEndpointActive = controlEndpointActive,
    nativeOwnerConfirmed = nativeOwnerConfirmed,
    controlHost = controlHost,
    controlPort = controlPort,
    monitor = monitor,
    events = events,
    observedUnixMs = observedUnixMs,
    activeSinceUnixMs = activeSinceUnixMs,
    activeElapsedMs = activeElapsedMs,
    transition = transition,
    transitionStartedUnixMs = transitionStartedUnixMs,
    transitionElapsedMs = transitionElapsedMs,
    transitionTimeoutMs = transitionTimeoutMs,
)

internal fun tunnelControlStateFixture(
    hostLineage: String = TEST_HOST_LINEAGE,
    hostGeneration: Long = 1L,
    preferences: AndroidPlatformPreferences? = null,
    phase: AndroidTunnelSessionPhase? = null,
    profileID: String? = null,
    clashPort: Int? = null,
    runtimeApply: AndroidRuntimeApplyOutcome = AndroidRuntimeApplyOutcome.notRequired(),
    sessionRef: AndroidTunnelSessionRef = AndroidTunnelSessionRef(TEST_SESSION_TOKEN, 1L),
    sessionRevision: Long = 1L,
    sessionUpdatedUnixMs: Long = 900L,
    corrupt: AndroidCorruptTunnelSnapshot? = null,
    artifactPhase: AndroidTunnelArtifactLifecyclePhase = AndroidTunnelArtifactLifecyclePhase.Empty,
    preparedArtifact: AndroidTunnelArtifactDescriptor? = null,
    desired: AndroidTunnelArtifactOwner? = null,
    applied: AndroidTunnelArtifactOwner? = null,
    reservedStopPending: Boolean = false,
): AndroidPlatformControlStateSnapshot = AndroidPlatformControlStateSnapshot(
    hostStateVersion = AndroidHostStateVersion(hostLineage, hostGeneration),
    preferences = preferences,
    tunnelSession = phase?.let { value ->
        AndroidTunnelSession(
            phase = value,
            ref = sessionRef,
            revision = sessionRevision,
            config = null,
            configHash = null,
            profileID = profileID,
            smartRouting = null,
            clashPort = clashPort,
            updatedAt = sessionUpdatedUnixMs,
            runtimeApply = runtimeApply,
        )
    },
    corruptTunnelSnapshot = corrupt,
    artifactLifecycle = AndroidPlatformControlArtifactLifecycleSnapshot(
        phase = artifactPhase,
        preparedArtifact = preparedArtifact,
        desired = desired,
        applied = applied,
    ),
    reservedStopPending = reservedStopPending,
)

internal fun tunnelStatusFixture(
    durable: AndroidPlatformControlStateSnapshot = tunnelControlStateFixture(),
    runtime: AndroidTunnelRuntimeSnapshot = tunnelRuntimeFixture(),
): AndroidTunnelStatusSnapshot = AndroidTunnelStatusSnapshot(durable, runtime)

private const val TEST_HOST_LINEAGE = "h1:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
private const val TEST_SESSION_TOKEN = "11111111111111111111111111111111"
