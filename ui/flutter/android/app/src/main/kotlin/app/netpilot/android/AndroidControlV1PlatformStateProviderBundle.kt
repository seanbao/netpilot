package app.netpilot.android

/**
 * All-or-nothing control.v1 view of the durable Android platform authority.
 *
 * The bundle deliberately has no nullable/default provider members. Production composition either
 * supplies Repository reads, all five Host mutations, both Host command queries, and the atomic
 * Host snapshot together, or supplies no bundle and advertises none of those eight capabilities.
 */
internal data class AndroidControlV1PlatformStateProviderBundle(
    val reads: AndroidRepositoryControlV1PlatformStateReadProviders,
    val mutations: AndroidControlV1PlatformHostMutationOperations,
    val queries: AndroidControlV1HostCommandQueries,
    val snapshot: AndroidControlV1HostSnapshotProvider,
) {
    init {
        require(mutations !== UnsupportedAndroidControlV1PlatformHostMutationOperations) {
            "platform-state bundle cannot contain unsupported mutation operations"
        }
        require(queries !== UnsupportedAndroidControlV1HostCommandQueries) {
            "platform-state bundle cannot contain unsupported Host command queries"
        }
        require(snapshot !== UnsupportedAndroidControlV1HostSnapshotProvider) {
            "platform-state bundle cannot contain an unsupported Host snapshot provider"
        }
    }

    companion object {
        /** Builds every provider over the same Repository authority and clock. */
        fun repositoryBacked(
            repository: AndroidPlatformStateRepository,
            outboxScheduler: AndroidPlatformOutboxScheduler,
            runtimeTunnelStatus: () -> AndroidTunnelRuntimeSnapshot,
            nativeRuntimeConfirmed: (AndroidTunnelSessionRef) -> Boolean,
            clock: () -> Long = System::currentTimeMillis,
            initialSmartRouting: Boolean = true,
            nativeRuntimeTopology: AndroidPlatformNativeRuntimeTopologyObservationPort? = null,
            exactAdmissionGuard: AndroidExactHostAdmissionGuard? = null,
        ): AndroidControlV1PlatformStateProviderBundle =
            AndroidControlV1PlatformStateProviderBundle(
                reads = AndroidRepositoryControlV1PlatformStateReadProviders(
                    repository = repository,
                    runtimeTunnelStatus = runtimeTunnelStatus,
                    nativeRuntimeConfirmed = nativeRuntimeConfirmed,
                ),
                mutations = AndroidRepositoryControlV1PlatformHostMutationOperations(
                    repository = repository,
                    outboxScheduler = outboxScheduler,
                    runtimeTunnelStatus = runtimeTunnelStatus,
                    nativeRuntimeConfirmed = nativeRuntimeConfirmed,
                    clock = clock,
                    initialSmartRouting = initialSmartRouting,
                    nativeRuntimeTopology = nativeRuntimeTopology,
                    exactAdmissionGuard = exactAdmissionGuard,
                ),
                queries = AndroidRepositoryControlV1HostCommandQueries(
                    repository = repository,
                    clock = clock,
                ),
                snapshot = AndroidRepositoryControlV1HostSnapshotProvider(
                    repository = repository,
                    runtimeTunnelStatus = runtimeTunnelStatus,
                    nativeRuntimeConfirmed = nativeRuntimeConfirmed,
                    clock = clock,
                ),
            )
    }
}
