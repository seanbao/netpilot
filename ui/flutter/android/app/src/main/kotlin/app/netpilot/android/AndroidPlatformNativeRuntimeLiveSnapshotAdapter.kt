package app.netpilot.android

/** Stable read result; an unavailable sample is explicit and can only preserve Unknown. */
internal sealed interface AndroidPlatformNativeRuntimeLiveSnapshotResult {
    val externalWitnessID: String

    data class Available(
        val snapshot: AndroidPlatformNativeRuntimeLiveSnapshot,
    ) : AndroidPlatformNativeRuntimeLiveSnapshotResult {
        override val externalWitnessID: String
            get() = snapshot.externalWitnessID
    }

    data class Unavailable(
        override val externalWitnessID: String,
        val detail: String,
    ) : AndroidPlatformNativeRuntimeLiveSnapshotResult
}

/** Nullable because a detached process has no Service-owned resource controller. */
internal fun interface AndroidPlatformNativeRuntimeResourceEvidenceProvider {
    fun snapshot(): AndroidPlatformVpnServiceResourceEvidence?
}

internal fun interface AndroidPlatformNativeRuntimeLiveWitnessFactory {
    fun create(stage: String): String
}

/**
 * Brackets one physical resource-vector read with the durable cross-process seqlock.
 *
 * The controller's own seqlock rejects mixed command/monitor/TUN/network state. The process worker
 * must also be quiescent on both sides of the read. Finally, the durable checkpoint is read twice;
 * the resulting revision remains a claim-bound commit fence that the later Host CAS revalidates.
 */
internal class AndroidPlatformNativeRuntimeLiveSnapshotAdapter(
    private val currentProcessEpoch: AndroidPlatformNativeRuntimeProcessEpoch,
    private val store: AndroidPlatformNativeRuntimeProofStore,
    private val resourceEvidence: AndroidPlatformNativeRuntimeResourceEvidenceProvider,
    private val nativeWorker: AndroidTunnelNativeDispatcher,
    private val timeSource: AndroidPlatformNativeRuntimeReceiptTimeSource,
    private val witnessFactory: AndroidPlatformNativeRuntimeLiveWitnessFactory,
) {
    fun snapshot(): AndroidPlatformNativeRuntimeLiveSnapshotResult {
        val witness = runCatching { witnessFactory.create("live-snapshot") }
            .getOrElse { return unavailable("native live witness generation failed", it) }
        return try {
            val before = store.readRuntime()
                ?: return noCheckpointSnapshot(witness)
            val workerBefore = nativeWorker.state()
            val physicalBefore = resourceEvidence.snapshot()
            val quiescent = nativeWorker.awaitOperationQuiescence(0)
            val physicalAfter = resourceEvidence.snapshot()
            val workerAfter = nativeWorker.state()
            val after = store.readRuntime()
                ?: return AndroidPlatformNativeRuntimeLiveSnapshotResult.Unavailable(
                    witness,
                    "native durable checkpoint disappeared during observation",
                )

            if ((physicalBefore == null) != (physicalAfter == null)) {
                return AndroidPlatformNativeRuntimeLiveSnapshotResult.Unavailable(
                    witness,
                    "native Service resource controller changed during observation",
                )
            }
            if (
                physicalBefore != null &&
                (physicalBefore.resourceRevision != physicalAfter?.resourceRevision ||
                    physicalBefore != physicalAfter)
            ) {
                return AndroidPlatformNativeRuntimeLiveSnapshotResult.Unavailable(
                    witness,
                    "native physical resource vector changed during observation",
                )
            }
            if (physicalBefore == null && physicalAfter == null) {
                val noServiceLifecycles = setOf(
                    AndroidPlatformNativeRuntimeDurableLifecycle.Detached,
                    AndroidPlatformNativeRuntimeDurableLifecycle.Retired,
                )
                if (
                    before.lifecycle in noServiceLifecycles &&
                    after.lifecycle in noServiceLifecycles &&
                    before.stable &&
                    after.stable &&
                    quiescent &&
                    workerBefore.acceptedOperationCount == 0 &&
                    workerAfter.acceptedOperationCount == 0 &&
                    !workerBefore.operationActive &&
                    !workerAfter.operationActive
                ) {
                    return noServiceSnapshot(
                        witness = witness,
                        before = before,
                        after = after,
                        observedUnixMs = observedTime(before, after, null),
                    )
                }
            }
            val resources = resourceVector(
                state = after,
                evidence = physicalAfter,
                workerBefore = workerBefore,
                workerAfter = workerAfter,
                workerQuiescent = quiescent,
            )
            AndroidPlatformNativeRuntimeLiveSnapshotResult.Available(
                AndroidPlatformNativeRuntimeLiveSnapshot(
                    currentProcessEpoch = currentProcessEpoch,
                    serviceIdentityBefore = before.serviceIdentity,
                    serviceIdentityAfter = after.serviceIdentity,
                    resourceRevisionBefore = before.resourceRevision,
                    resourceRevisionAfter = after.resourceRevision,
                    resources = resources,
                    observedUnixMs = observedTime(before, after, physicalAfter),
                    externalWitnessID = witness,
                ),
            )
        } catch (failure: Throwable) {
            AndroidPlatformNativeRuntimeLiveSnapshotResult.Unavailable(
                externalWitnessID = witness,
                detail = canonicalDetail(
                    "native live resource snapshot is unavailable: " +
                        (failure.message ?: failure.javaClass.simpleName),
                ),
            )
        }
    }

    private fun noCheckpointSnapshot(
        witness: String,
    ): AndroidPlatformNativeRuntimeLiveSnapshotResult {
        val worker = nativeWorker.state()
        val physical = resourceEvidence.snapshot()
        if (
            physical != null ||
            worker.operationActive ||
            worker.acceptedOperationCount != 0 ||
            worker.cancelling ||
            worker.restartRequired ||
            worker.shutdown
        ) {
            return AndroidPlatformNativeRuntimeLiveSnapshotResult.Unavailable(
                witness,
                "native resources exist without a durable runtime checkpoint",
            )
        }
        val now = timeSource.nowUnixMs()
        check(now > 0) { "native live snapshot clock is invalid" }
        return AndroidPlatformNativeRuntimeLiveSnapshotResult.Available(
            noServiceLiveSnapshot(
                witness = witness,
                observedUnixMs = now,
                revisionBefore = 0,
                revisionAfter = 0,
            ),
        )
    }

    private fun noServiceSnapshot(
        witness: String,
        before: AndroidPlatformNativeRuntimeDurableState,
        after: AndroidPlatformNativeRuntimeDurableState,
        observedUnixMs: Long,
    ) = AndroidPlatformNativeRuntimeLiveSnapshotResult.Available(
        noServiceLiveSnapshot(
            witness = witness,
            observedUnixMs = observedUnixMs,
            revisionBefore = before.resourceRevision,
            revisionAfter = after.resourceRevision,
        ),
    )

    private fun noServiceLiveSnapshot(
        witness: String,
        observedUnixMs: Long,
        revisionBefore: Long,
        revisionAfter: Long,
    ) = AndroidPlatformNativeRuntimeLiveSnapshot(
        currentProcessEpoch = currentProcessEpoch,
        serviceIdentityBefore = null,
        serviceIdentityAfter = null,
        resourceRevisionBefore = revisionBefore,
        resourceRevisionAfter = revisionAfter,
        resources = AndroidPlatformNativeRuntimeResourceVector.noService(),
        observedUnixMs = observedUnixMs,
        externalWitnessID = witness,
    )

    private fun resourceVector(
        state: AndroidPlatformNativeRuntimeDurableState,
        evidence: AndroidPlatformVpnServiceResourceEvidence?,
        workerBefore: AndroidTunnelNativeWorkerState,
        workerAfter: AndroidTunnelNativeWorkerState,
        workerQuiescent: Boolean,
    ): AndroidPlatformNativeRuntimeResourceVector {
        val lifecycleActive = state.lifecycle in setOf(
            AndroidPlatformNativeRuntimeDurableLifecycle.Attached,
            AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady,
        )
        val foregroundReady =
            state.lifecycle == AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady
        if (evidence == null) {
            check(state.serviceIdentity == null) {
                "durable native Service identity has no physical resource controller"
            }
            return AndroidPlatformNativeRuntimeResourceVector.noService()
        }
        val declared = evidence.declaredOwner
        val commandOwner = declared.takeIf {
            evidence.commandServerActive && evidence.commandOwner == declared?.sessionCursor?.ref
        }
        val monitorOwner = declared.takeIf {
            evidence.runtimeMonitorActive && evidence.monitorOwner == declared?.sessionCursor?.ref
        }
        val tunOwner = declared.takeIf {
            evidence.tunOpen && evidence.tunOwner == declared?.sessionCursor?.ref
        }
        val networkOwner = declared.takeIf {
            evidence.networkMonitorRunning && evidence.networkRegistrationConfirmed
        }
        val operationInFlight =
            !workerQuiescent ||
                workerBefore != workerAfter ||
                workerBefore.operationActive ||
                workerAfter.operationActive ||
                workerBefore.acceptedOperationCount != 0 ||
                workerAfter.acceptedOperationCount != 0 ||
                workerBefore.cancelling ||
                workerAfter.cancelling ||
                state.activeReceiptKey != null ||
                state.resourceRevision % 2L != 0L
        val poisoned =
            workerBefore.restartRequired ||
                workerAfter.restartRequired ||
                workerBefore.shutdown ||
                workerAfter.shutdown
        val poisonDetail = if (poisoned) {
            listOf(workerAfter.reason, workerBefore.reason)
                .firstOrNull(String::isNotBlank)
                ?: "native operation worker is unavailable"
        } else {
            null
        }
        return AndroidPlatformNativeRuntimeResourceVector(
            lifecycleActive = lifecycleActive,
            foregroundReady = foregroundReady,
            commandServerActive = evidence.commandServerActive,
            commandOwner = commandOwner,
            runtimeMonitorActive = evidence.runtimeMonitorActive,
            monitorOwner = monitorOwner,
            tunOpen = evidence.tunOpen,
            tunOwner = tunOwner,
            networkMonitorRunning = evidence.networkMonitorRunning,
            networkRegistrationConfirmed = evidence.networkRegistrationConfirmed,
            networkOwner = networkOwner,
            operationInFlight = operationInFlight,
            poisoned = poisoned,
            poisonDetail = poisonDetail,
        )
    }

    private fun observedTime(
        before: AndroidPlatformNativeRuntimeDurableState,
        after: AndroidPlatformNativeRuntimeDurableState,
        evidence: AndroidPlatformVpnServiceResourceEvidence?,
    ): Long {
        val now = timeSource.nowUnixMs()
        val ownerTime = evidence?.declaredOwner?.sessionCursor?.updatedUnixMs ?: 0L
        check(now > 0 && now >= before.updatedUnixMs && now >= after.updatedUnixMs && now >= ownerTime) {
            "native live snapshot clock is absent or moved backwards"
        }
        return now
    }

    private fun unavailable(
        prefix: String,
        failure: Throwable,
    ) = AndroidPlatformNativeRuntimeLiveSnapshotResult.Unavailable(
        externalWitnessID = "native-live:unavailable",
        detail = canonicalDetail(
            "$prefix: ${failure.message ?: failure.javaClass.simpleName}",
        ),
    )

    private fun canonicalDetail(value: String): String =
        AndroidRuntimeApplyOutcome.sanitizeError(value)
            .ifBlank { "native live resource snapshot is unavailable" }
}
