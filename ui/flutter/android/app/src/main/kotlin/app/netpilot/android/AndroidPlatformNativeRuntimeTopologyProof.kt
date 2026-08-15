package app.netpilot.android

import java.nio.charset.StandardCharsets

/**
 * Stable interpretation of one bracketed native resource-vector sample.
 *
 * This type deliberately contains no Host command or effect identity. Both the ordinary
 * receipt-bound proof policy and process-start topology observation consume the same classifier,
 * so partial or mixed resource vectors cannot be interpreted differently at the two boundaries.
 */
internal sealed interface AndroidPlatformNativeRuntimeStableLiveState {
    data object NoService : AndroidPlatformNativeRuntimeStableLiveState

    data class ServiceState(
        val identity: AndroidPlatformNativeRuntimeServiceIdentity,
        val resourceRevision: Long,
        val owner: AndroidTunnelArtifactOwner?,
    ) : AndroidPlatformNativeRuntimeStableLiveState

    data class Unusable(val detail: String) : AndroidPlatformNativeRuntimeStableLiveState
}

internal object AndroidPlatformNativeRuntimeStableLiveStatePolicy {
    fun classify(
        live: AndroidPlatformNativeRuntimeLiveSnapshot,
    ): AndroidPlatformNativeRuntimeStableLiveState {
        if (live.serviceIdentityBefore != live.serviceIdentityAfter) {
            return unusable("native Service identity changed during observation")
        }
        if (live.resourceRevisionBefore != live.resourceRevisionAfter) {
            return unusable("native resource revision changed during observation")
        }
        if (live.resourceRevisionBefore % 2L != 0L) {
            return unusable("native resource revision is mutation-odd")
        }
        val identity = live.serviceIdentityBefore
            ?: return AndroidPlatformNativeRuntimeStableLiveState.NoService
        if (identity.processEpoch != live.currentProcessEpoch) {
            return unusable("live native Service belongs to another process epoch")
        }
        val resources = live.resources
        if (resources.operationInFlight) {
            return unusable("native resource mutation is still in flight")
        }
        if (resources.poisoned) {
            return unusable(
                "native resource vector is poisoned: ${resources.poisonDetail.orEmpty()}",
            )
        }
        if (!resources.lifecycleActive) {
            return unusable("native Service lifecycle is not active")
        }
        val activeFlags = listOf(
            resources.commandServerActive,
            resources.runtimeMonitorActive,
            resources.tunOpen,
            resources.networkMonitorRunning,
        )
        val owners = listOf(
            resources.commandOwner,
            resources.monitorOwner,
            resources.tunOwner,
            resources.networkOwner,
        )
        if (activeFlags.none { it }) {
            return if (
                owners.all { it == null } &&
                !resources.networkRegistrationConfirmed
            ) {
                AndroidPlatformNativeRuntimeStableLiveState.ServiceState(
                    identity = identity,
                    resourceRevision = live.resourceRevisionBefore,
                    owner = null,
                )
            } else {
                unusable("empty native resource vector retains owner metadata")
            }
        }
        if (
            !resources.foregroundReady ||
            !activeFlags.all { it } ||
            !resources.networkRegistrationConfirmed ||
            owners.any { it == null } ||
            owners.distinct().size != 1
        ) {
            return unusable("native resource vector is partial or owner-mixed")
        }
        return AndroidPlatformNativeRuntimeStableLiveState.ServiceState(
            identity = identity,
            resourceRevision = live.resourceRevisionBefore,
            owner = owners.first(),
        )
    }

    private fun unusable(detail: String) =
        AndroidPlatformNativeRuntimeStableLiveState.Unusable(detail)
}

internal fun AndroidPlatformNativeRuntimeStableLiveState.ownerOrNull():
    AndroidTunnelArtifactOwner? =
    (this as? AndroidPlatformNativeRuntimeStableLiveState.ServiceState)?.owner

internal fun AndroidPlatformNativeRuntimeStableLiveState.hasNoOwner(): Boolean = when (this) {
    AndroidPlatformNativeRuntimeStableLiveState.NoService -> true
    is AndroidPlatformNativeRuntimeStableLiveState.ServiceState -> owner == null
    is AndroidPlatformNativeRuntimeStableLiveState.Unusable -> false
}

/**
 * Exact durable row sampled alongside one stable live resource vector.
 *
 * The live witness is audit evidence. [matches] intentionally compares the complete SQLite state;
 * a later Host transaction can therefore reject any intervening attach, foreground publication,
 * dispatch, retirement, or process-epoch rotation without retaining a native capability.
 */
internal data class AndroidPlatformNativeRuntimeStableStateFence(
    val state: AndroidPlatformNativeRuntimeDurableState,
    val observedUnixMs: Long,
    val externalWitnessID: String,
) {
    init {
        require(state.stable) { "native runtime topology fence state is not stable" }
        require(state.activeReceiptKey == null) {
            "native runtime topology fence retains an active receipt"
        }
        require(observedUnixMs >= state.updatedUnixMs) {
            "native runtime topology fence predates its durable state"
        }
        requireTopologyWitness(externalWitnessID, "native runtime topology fence witness")
    }

    fun matches(current: AndroidPlatformNativeRuntimeDurableState): Boolean = current == state
}

/** Current-process owner topology. Unknown never carries a commit-capable durable fence. */
internal sealed interface AndroidPlatformNativeRuntimeTopologyObservation {
    data class ExactNoOwner(
        val fence: AndroidPlatformNativeRuntimeStableStateFence,
    ) : AndroidPlatformNativeRuntimeTopologyObservation {
        init {
            require(fence.state.observedOwner == null) {
                "owner-absent native topology fence retains an observed owner"
            }
            require(
                fence.state.lifecycle in setOf(
                    AndroidPlatformNativeRuntimeDurableLifecycle.Detached,
                    AndroidPlatformNativeRuntimeDurableLifecycle.Attached,
                    AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady,
                ),
            ) { "owner-absent native topology fence has an ineligible lifecycle" }
        }
    }

    data class ExactOwner(
        val owner: AndroidTunnelArtifactOwner,
        val fence: AndroidPlatformNativeRuntimeStableStateFence,
    ) : AndroidPlatformNativeRuntimeTopologyObservation {
        init {
            require(fence.state.lifecycle == AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady) {
                "native topology owner is not foreground-ready"
            }
            require(fence.state.observedOwner == owner) {
                "native topology owner differs from its durable fence"
            }
        }
    }

    data class Unknown(
        val externalWitnessID: String,
        val detail: String,
    ) : AndroidPlatformNativeRuntimeTopologyObservation {
        init {
            requireTopologyWitness(externalWitnessID, "native runtime topology unknown witness")
            requireTopologyDetail(detail)
        }
    }
}

internal fun interface AndroidPlatformNativeRuntimeTopologyObservationPort {
    fun observe(): AndroidPlatformNativeRuntimeTopologyObservation
}

/**
 * Pairs the generic live classifier with an outer exact durable-state bracket.
 *
 * The inner live adapter already brackets physical evidence with two Store reads. The additional
 * outer reads make the returned fence self-contained and ensure the complete durable row remained
 * byte-model-equivalent across that live observation.
 */
internal class AndroidPlatformNativeRuntimeTopologyObserver(
    private val store: AndroidPlatformNativeRuntimeProofStore,
    private val liveSnapshot: AndroidPlatformNativeRuntimeLiveSnapshotAdapter,
) : AndroidPlatformNativeRuntimeTopologyObservationPort {
    override fun observe(): AndroidPlatformNativeRuntimeTopologyObservation {
        val before = when (val read = readRuntime("before")) {
            is RuntimeRead.Available -> read.state ?: return unknown(
                "native-topology:checkpoint-absent",
                "native durable checkpoint is absent",
            )
            is RuntimeRead.Failed -> return unknown(
                "native-topology:store-unavailable",
                read.detail,
            )
        }
        val live = try {
            liveSnapshot.snapshot()
        } catch (failure: Throwable) {
            return unknown(
                "native-topology:live-unavailable",
                "native live topology lookup failed: ${failure.message ?: failure.javaClass.simpleName}",
            )
        }
        if (live is AndroidPlatformNativeRuntimeLiveSnapshotResult.Unavailable) {
            return unknown(live.externalWitnessID, live.detail)
        }
        live as AndroidPlatformNativeRuntimeLiveSnapshotResult.Available
        val after = when (val read = readRuntime("after")) {
            is RuntimeRead.Available -> read.state ?: return unknown(
                live.externalWitnessID,
                "native durable checkpoint disappeared during topology observation",
            )
            is RuntimeRead.Failed -> return unknown(live.externalWitnessID, read.detail)
        }
        if (before != after) {
            return unknown(
                live.externalWitnessID,
                "native durable checkpoint changed during topology observation",
            )
        }
        val snapshot = live.snapshot
        if (before.lifecycle == AndroidPlatformNativeRuntimeDurableLifecycle.Retired) {
            return unknown(
                snapshot.externalWitnessID,
                "retired native Service has no resource-abandonment proof",
            )
        }
        if (
            !before.stable ||
            before.processEpoch != snapshot.currentProcessEpoch ||
            before.serviceIdentity != snapshot.serviceIdentityBefore ||
            before.serviceIdentity != snapshot.serviceIdentityAfter ||
            before.resourceRevision != snapshot.resourceRevisionBefore ||
            before.resourceRevision != snapshot.resourceRevisionAfter
        ) {
            return unknown(
                snapshot.externalWitnessID,
                "native durable checkpoint does not bind the stable live resource vector",
            )
        }
        val stable = AndroidPlatformNativeRuntimeStableLiveStatePolicy.classify(snapshot)
        if (stable is AndroidPlatformNativeRuntimeStableLiveState.Unusable) {
            return unknown(snapshot.externalWitnessID, stable.detail)
        }
        val fence = AndroidPlatformNativeRuntimeStableStateFence(
            state = before,
            observedUnixMs = snapshot.observedUnixMs,
            externalWitnessID = snapshot.externalWitnessID,
        )
        return when (stable) {
            AndroidPlatformNativeRuntimeStableLiveState.NoService -> if (
                before.lifecycle == AndroidPlatformNativeRuntimeDurableLifecycle.Detached &&
                before.serviceIdentity == null &&
                before.observedOwner == null &&
                before.detail == null
            ) {
                AndroidPlatformNativeRuntimeTopologyObservation.ExactNoOwner(fence)
            } else {
                unknown(
                    snapshot.externalWitnessID,
                    "owner-absent native resources do not have an exact Detached checkpoint",
                )
            }

            is AndroidPlatformNativeRuntimeStableLiveState.ServiceState -> {
                if (
                    stable.identity != before.serviceIdentity ||
                    stable.resourceRevision != before.resourceRevision
                ) {
                    return unknown(
                        snapshot.externalWitnessID,
                        "native Service topology differs from its durable checkpoint",
                    )
                }
                val owner = stable.owner
                if (owner == null) {
                    if (
                        before.lifecycle in setOf(
                            AndroidPlatformNativeRuntimeDurableLifecycle.Attached,
                            AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady,
                        ) &&
                        before.observedOwner == null &&
                        before.detail == null
                    ) {
                        AndroidPlatformNativeRuntimeTopologyObservation.ExactNoOwner(fence)
                    } else {
                        unknown(
                            snapshot.externalWitnessID,
                            "empty native Service differs from its durable checkpoint",
                        )
                    }
                } else if (
                    before.lifecycle == AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady &&
                    before.observedOwner == owner &&
                    before.detail == null
                ) {
                    AndroidPlatformNativeRuntimeTopologyObservation.ExactOwner(owner, fence)
                } else {
                    unknown(
                        snapshot.externalWitnessID,
                        "live native owner differs from its durable checkpoint",
                    )
                }
            }

            is AndroidPlatformNativeRuntimeStableLiveState.Unusable -> error("handled above")
        }
    }

    private fun readRuntime(stage: String): RuntimeRead = try {
        RuntimeRead.Available(store.readRuntime())
    } catch (failure: Throwable) {
        RuntimeRead.Failed(
            "$stage native checkpoint read failed: " +
                (failure.message ?: failure.javaClass.simpleName),
        )
    }

    private fun unknown(
        witness: String,
        rawDetail: String,
    ): AndroidPlatformNativeRuntimeTopologyObservation.Unknown =
        AndroidPlatformNativeRuntimeTopologyObservation.Unknown(
            externalWitnessID = witness,
            detail = canonicalTopologyDetail(rawDetail),
        )

    private sealed interface RuntimeRead {
        data class Available(
            val state: AndroidPlatformNativeRuntimeDurableState?,
        ) : RuntimeRead

        data class Failed(val detail: String) : RuntimeRead
    }
}

private fun requireTopologyWitness(value: String, field: String) {
    require(TOPOLOGY_WITNESS_PATTERN.matches(value)) { "$field is not canonical" }
}

private fun requireTopologyDetail(value: String) {
    require(value == value.trim() && value.isNotBlank()) {
        "native runtime topology detail is blank or not trimmed"
    }
    require(value.toByteArray(StandardCharsets.UTF_8).size <= TOPOLOGY_MAX_DETAIL_BYTES) {
        "native runtime topology detail exceeds its byte capacity"
    }
    require(value.none(Char::isISOControl)) {
        "native runtime topology detail contains control characters"
    }
}

private fun canonicalTopologyDetail(value: String): String {
    var sanitized = AndroidRuntimeApplyOutcome.sanitizeError(value).trim()
    while (sanitized.toByteArray(StandardCharsets.UTF_8).size > TOPOLOGY_MAX_DETAIL_BYTES) {
        sanitized = sanitized.dropLast(1)
    }
    return sanitized.ifBlank { "native runtime topology is unavailable" }
}

private val TOPOLOGY_WITNESS_PATTERN = Regex("[A-Za-z0-9._:/-]{1,256}")
private const val TOPOLOGY_MAX_DETAIL_BYTES = 512
