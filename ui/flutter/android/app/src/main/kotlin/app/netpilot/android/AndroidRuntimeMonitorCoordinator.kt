package app.netpilot.android

import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.ErrorOrigin
import app.netpilot.contract.v1.ReadLiveSelectorGroupsResponse
import app.netpilot.contract.v1.SetSelectorGroupSelectionRequest
import io.nekohasekai.mihomo.Mihomo

internal data class AndroidRuntimeMonitorRequest(
    val profileID: String,
    val clashPort: Int,
    val sessionRef: AndroidTunnelSessionRef? = null,
    val artifactOwner: AndroidTunnelArtifactOwner? = null,
    val appliedSourceReceipt: AndroidAppliedArtifactSourceReceipt? = null,
    val observationOwnerEpoch: String = "",
    val selectorControlState: AndroidSelectorControlState = AndroidSelectorControlState(),
) {
    val valid: Boolean
        get() = profileID.isNotBlank() &&
            clashPort > 0 &&
            artifactOwner != null &&
            sessionRef == artifactOwner.sessionCursor.ref &&
            (appliedSourceReceipt == null || appliedSourceReceipt.matches(profileID, artifactOwner.artifact)) &&
            (observationOwnerEpoch.isEmpty() || appliedSourceReceipt != null && AndroidPrestackObservationContext.validEpoch(observationOwnerEpoch))
}

/** Unique ownership proof for one monitor instance, even when a session ref is reused. */
internal data class AndroidRuntimeMonitorLease(
    val id: Long,
    val sessionRef: AndroidTunnelSessionRef?,
) {
    init {
        require(id > 0) { "runtime monitor lease id must be positive" }
    }
}

/** Failure notification that must be claimed on the tunnel transition actor before teardown. */
internal data class AndroidRuntimeMonitorFailure(
    val lease: AndroidRuntimeMonitorLease,
    val message: String,
)

internal data class AndroidRuntimeMonitorCallbacks(
    val onConnectionFailed: (String) -> Unit,
)

internal data class AndroidRuntimeMonitorDetach(
    val lease: AndroidRuntimeMonitorLease,
    val request: AndroidRuntimeMonitorRequest,
    val monitor: AndroidRuntimeMonitorHandle,
)

/** Exact failed-owner claim plus the bounded physical-stop outcome observed under operation lock. */
internal data class AndroidRuntimeMonitorFailureClaim(
    val detached: AndroidRuntimeMonitorDetach,
    val stopFailure: Throwable?,
)

internal interface AndroidRuntimeMonitorHandle {
    /** True only while the monitor can still observe runtime connections. */
    val active: Boolean
        get() = true

    fun start()
    /** Waits for an exact command-subscription acknowledgement, not merely thread admission. */
    fun awaitConnected(timeoutMs: Long): Boolean {
        require(timeoutMs > 0L) { "runtime monitor connection start timeout must be positive" }
        return active
    }
    fun stop()
    /** Requests one exact-version RoutePlan rebuild; false means no current monitor accepted it. */
    fun requestRoutePlanSnapshotRefresh(
        expectedStateVersion: AndroidCoreStateVersion,
    ): Boolean = false
    fun applySelectorGroupSelection(command: SetSelectorGroupSelectionRequest): Boolean = false
    fun readLiveSelectorGroups(): ReadLiveSelectorGroupsResponse =
        ReadLiveSelectorGroupsResponse.getDefaultInstance()
    val connectionOwnerEpoch: String? get() = null
    fun readLiveConnectionTelemetry(): AndroidLiveConnectionTelemetry? = null
    fun resolveLiveConnectionId(producerEpoch: String, observationId: String): String? = null
    fun statusSnapshot(): AndroidRuntimeMonitorSnapshot? = null
}

internal class AndroidRuntimeMonitorCoordinator(
    private val createMonitor: (
        AndroidRuntimeMonitorRequest,
        AndroidRuntimeMonitorCallbacks,
    ) -> AndroidRuntimeMonitorHandle,
    private val onConnectionFailed: (AndroidRuntimeMonitorFailure) -> Unit = {},
    private val logError: (String, Throwable) -> Unit = { _, _ -> },
    private val connectionStartTimeoutMs: Long = DEFAULT_CONNECTION_START_TIMEOUT_MS,
    private val monotonicMs: () -> Long = { java.util.concurrent.TimeUnit.NANOSECONDS.toMillis(System.nanoTime()) },
) {
    init {
        require(connectionStartTimeoutMs > 0L) {
            "runtime monitor connection start timeout must be positive"
        }
    }

    private data class Entry(
        val lease: AndroidRuntimeMonitorLease,
        val request: AndroidRuntimeMonitorRequest,
        val monitor: AndroidRuntimeMonitorHandle,
        var failurePending: Boolean = false,
        var stopAttemptInProgress: Boolean = false,
    ) {
        val telemetry = AndroidTelemetryPolls()

        fun detach(): AndroidRuntimeMonitorDetach = AndroidRuntimeMonitorDetach(
            lease = lease,
            request = request,
            monitor = monitor,
        )
    }

    private val operationLock = Any()
    private val stateLock = Any()
    private var nextLeaseID = 0L
    private var current: Entry? = null
    /**
     * A revoked owner whose physical stop has not yet succeeded.
     *
     * This is deliberately separate from [current]: callbacks and resource admission must stop
     * immediately, while cleanup keeps the exact handle until `monitor.stop()` returns normally.
     */
    private var retiring: Entry? = null
    /**
     * Most recent exact lease whose physical stop returned normally.
     *
     * The failure actor may stop a monitor before the durable resource controller reaches its
     * release path. That later exact release must be able to observe the already-completed stop
     * instead of retaining cleanup forever. A single receipt is sufficient: no newer monitor can
     * be admitted until the previous exact owner has crossed this stop barrier.
     */
    private var lastStoppedLease: AndroidRuntimeMonitorLease? = null

    val active: Boolean
        get() {
            val entry = synchronized(stateLock) {
                current?.takeUnless { it.failurePending }
            } ?: return false
            if (!entry.monitor.active) return false
            return synchronized(stateLock) {
                current === entry && !entry.failurePending
            }
        }

    /** True while an exact revoked handle still needs a successful physical-stop receipt. */
    val cleanupPending: Boolean
        get() = synchronized(stateLock) { retiring != null }

    fun requestRoutePlanSnapshotRefresh(
        profileID: String,
        expectedStateVersion: AndroidCoreStateVersion,
    ): Boolean = synchronized(operationLock) {
        val entry = synchronized(stateLock) {
            current?.takeIf {
                !it.failurePending && it.request.profileID == profileID
            }
        } ?: return@synchronized false
        if (!entry.monitor.active) return@synchronized false
        entry.monitor.requestRoutePlanSnapshotRefresh(expectedStateVersion)
    }

    fun applySelectorGroupSelection(
        expectedSession: AndroidTunnelSessionRef,
        command: SetSelectorGroupSelectionRequest,
    ): Boolean {
        val entry = synchronized(stateLock) {
            current?.takeIf {
                !it.failurePending && it.request.sessionRef == expectedSession &&
                    it.request.profileID == command.profileId
            }
        } ?: return false
        if (!entry.monitor.active || !entry.monitor.applySelectorGroupSelection(command)) return false
        return synchronized(stateLock) { current === entry && !entry.failurePending }
    }

    fun readLiveSelectorGroups(profileID: String): ReadLiveSelectorGroupsResponse = synchronized(operationLock) {
        val stopped = ReadLiveSelectorGroupsResponse.getDefaultInstance()
        val entry = synchronized(stateLock) {
            current?.takeUnless { it.failurePending }
        } ?: return@synchronized stopped
        if (!entry.monitor.active) return@synchronized stopped
        if (profileID.isNotEmpty() && entry.request.profileID != profileID) {
            throw AndroidControlV1OperationException(
                ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
                ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
                "The requested profile does not own the running tunnel",
            )
        }
        val result = entry.monitor.readLiveSelectorGroups()
        synchronized(stateLock) {
            if (current === entry && !entry.failurePending) result else stopped
        }
    }

    private fun <T> inspectLiveConnectionMonitor(
        request: AndroidLiveConnectionRequest,
        inspect: (Entry) -> T?,
    ): T? {
        val entry = synchronized(stateLock) { current?.takeUnless { it.failurePending } } ?: return null
        val owner = entry.request.artifactOwner ?: return null
        val cursor = owner.sessionCursor
        if (entry.request.profileID != request.profileID || cursor.ref != request.session ||
            cursor.revision != request.revision || owner.artifact.configSHA256 != request.artifactSHA256 ||
            !entry.monitor.active
        ) return null
        val result = inspect(entry)
        if (!entry.monitor.active) return null
        return synchronized(stateLock) {
            result.takeIf { current === entry && !entry.failurePending }
        }
    }

    fun readLiveConnectionTelemetry(
        request: AndroidLiveConnectionRequest, expectedEpoch: String, present: (AndroidLiveConnectionTelemetry) -> Map<String, Any>,
    ): Map<String, Any>? = inspectLiveConnectionMonitor(request) { entry ->
        val epoch = entry.monitor.connectionOwnerEpoch ?: return@inspectLiveConnectionMonitor null
        if (expectedEpoch.isNotEmpty() && epoch != expectedEpoch) return@inspectLiveConnectionMonitor null
        entry.telemetry.read(epoch) { entry.monitor.readLiveConnectionTelemetry()?.let(present) }
    }

    fun closeAllConnections(
        request: AndroidLiveConnectionRequest,
        ownerEpoch: String,
        close: (String) -> AndroidCloseAllConnectionsResult = {
            AndroidCloseAllConnectionsResult.decode(Mihomo.closeActiveConnectionsJSON(it))
        },
    ): AndroidCloseAllConnectionsResult =
        inspectLiveConnectionMonitor(request) { entry ->
            if (entry.monitor.connectionOwnerEpoch == ownerEpoch) close(ownerEpoch) else null
        } ?: AndroidCloseAllConnectionsResult.Error

    fun resolveLiveConnectionId(
        request: AndroidLiveConnectionRequest,
        producerEpoch: String,
        observationId: String,
    ): String? = inspectLiveConnectionMonitor(request) { it.monitor.resolveLiveConnectionId(producerEpoch, observationId) }

    /** Strong resource ownership proof used by owner-free/physical-abandon barriers. */
    val resourceOwned: Boolean
        get() = synchronized(stateLock) { current != null || retiring != null }

    /**
     * Replaces the previous owner and returns the exact lease for the newly started monitor.
     * Publishing the entry before start lets an immediate asynchronous connection failure carry a
     * claimable owner proof instead of racing an unowned callback.
     */
    fun startOrReplace(request: AndroidRuntimeMonitorRequest): AndroidRuntimeMonitorLease? =
        synchronized(operationLock) {
            checkNoRetiringMonitor()
            revokeCurrent()?.let { previous ->
                // A replacement may not overtake an old native connect call. The exact monitor
                // receipt bounds this stop. Keep it on failure and propagate so callers cannot
                // interpret revoked admission as physical release.
                stopRetiring(previous)?.let { throw it }
            }
            if (!request.valid) {
                return@synchronized null
            }

            val admissionStart = monotonicMs()
            val lease = nextLease(request.sessionRef)
            val callbacks = AndroidRuntimeMonitorCallbacks(
                onConnectionFailed = { message -> publishFailureIfCurrent(lease, message) },
            )
            val monitor = createMonitor(request, callbacks)
            val entry = Entry(lease, request, monitor)
            synchronized(stateLock) {
                current = entry
            }

            val startFailure = runCatching {
                monitor.start()
                val remaining = connectionStartTimeoutMs - (monotonicMs() - admissionStart)
                val connected = remaining > 0 && monitor.awaitConnected(remaining) &&
                    monotonicMs() - admissionStart <= connectionStartTimeoutMs
                val failureAlreadyPublished = synchronized(stateLock) {
                    current === entry && entry.failurePending
                }
                check(connected || failureAlreadyPublished) {
                    "runtime monitor did not acknowledge command subscription within " +
                        "${connectionStartTimeoutMs}ms"
                }
            }.exceptionOrNull()
            if (startFailure != null) {
                val revoked = revokeCurrent(entry)
                val stopFailure =
                    revoked?.let(::stopRetiring)
                stopFailure?.let(startFailure::addSuppressed)
                logError(
                    "runtime monitor start failed: " +
                        (startFailure.message ?: startFailure.javaClass.simpleName),
                    startFailure,
                )
                if (stopFailure != null || exactCleanupPending(entry)) {
                    throw startFailure
                }
                return@synchronized null
            }
            val retained = synchronized(stateLock) { current === entry }
            if (!retained) {
                // The only operation allowed to revoke this entry also owns its stop attempt.
                // An immediate failure callback may re-enter this operation lane and clear the
                // physical-stop receipt before start() returns.
                check(!exactCleanupPending(entry)) {
                    "runtime monitor start was revoked before its exact physical stop completed"
                }
                null
            } else {
                lease
            }
        }

    /** Idempotent all-owner sweep; false means the exact retiring receipt was retained. */
    fun stop(): Boolean = stopForSessions(null)

    fun stopForSessions(refs: Set<AndroidTunnelSessionRef>?): Boolean =
        synchronized(operationLock) {
            val entry = selectOrRevokeForStop(refs) ?: return@synchronized true
            val failure = stopRetiring(entry)
            if (failure != null) {
                logError(
                    "runtime monitor stop failed: " +
                        (failure.message ?: failure.javaClass.simpleName),
                    failure,
                )
            }
            failure == null
        }

    /**
     * Serializes failure claiming and bounded physical stop with replacement/start operations.
     * A failed stop keeps the exact receipt, so either the same actor or an abandon sweep can retry
     * the same handle. A replacement cannot start while that receipt remains.
     */
    fun claimFailureAndStop(
        lease: AndroidRuntimeMonitorLease,
    ): AndroidRuntimeMonitorFailureClaim? = synchronized(operationLock) {
        val entry = selectOrRevokeFailedExact(lease) ?: return@synchronized null
        AndroidRuntimeMonitorFailureClaim(
            detached = entry.detach(),
            stopFailure = stopRetiring(entry),
        )
    }

    /** Rechecks a non-fatal callback after it reaches the tunnel transition actor. */
    fun isCurrent(lease: AndroidRuntimeMonitorLease): Boolean = synchronized(stateLock) {
        current?.lease == lease && current?.failurePending == false
    }

    /** Stronger resource proof: the exact lease is current and its monitor is still active. */
    fun isCurrentActive(lease: AndroidRuntimeMonitorLease): Boolean {
        val entry = synchronized(stateLock) {
            current?.takeIf { it.lease == lease && !it.failurePending }
        } ?: return false
        if (!entry.monitor.active) return false
        return synchronized(stateLock) {
            current === entry && !entry.failurePending
        }
    }

    fun isCurrentActiveRequest(request: AndroidRuntimeMonitorRequest): Boolean {
        val lease = synchronized(stateLock) { current?.takeIf { it.request === request }?.lease } ?: return false
        return isCurrentActive(lease)
    }

    /**
     * Revokes one exact owner before attempting physical stop. On failure the same exact lease can
     * retry; a stale or foreign lease can neither consume nor clear the retained receipt.
     */
    fun stopExact(lease: AndroidRuntimeMonitorLease): Boolean =
        synchronized(operationLock) {
            val entry = selectOrRevokeExact(lease)
                ?: return@synchronized exactStopAlreadyCompleted(lease)
            val failure = stopRetiring(entry)
            if (failure != null) {
                logError(
                    "runtime monitor exact stop failed: " +
                        (failure.message ?: failure.javaClass.simpleName),
                    failure,
                )
            }
            failure == null
        }

    internal fun hasRetiringReceipt(lease: AndroidRuntimeMonitorLease): Boolean =
        synchronized(stateLock) { retiring?.lease == lease }

    internal fun hasCompletedStopReceipt(lease: AndroidRuntimeMonitorLease): Boolean =
        exactStopAlreadyCompleted(lease)

    fun statusSnapshot(): AndroidRuntimeMonitorSnapshot? =
        synchronized(stateLock) { current ?: retiring }?.monitor?.statusSnapshot()

    private fun nextLease(sessionRef: AndroidTunnelSessionRef?): AndroidRuntimeMonitorLease =
        synchronized(stateLock) {
            check(nextLeaseID < Long.MAX_VALUE) { "runtime monitor lease id exhausted" }
            nextLeaseID += 1
            AndroidRuntimeMonitorLease(nextLeaseID, sessionRef)
        }

    private fun publishFailureIfCurrent(lease: AndroidRuntimeMonitorLease, message: String) {
        val mayPublish = synchronized(stateLock) {
            val entry = current
            if (entry == null || entry.lease != lease || entry.failurePending) {
                false
            } else {
                entry.failurePending = true
                true
            }
        }
        if (mayPublish) {
            onConnectionFailed(
                AndroidRuntimeMonitorFailure(
                    lease = lease,
                    message = message.ifBlank { "runtime monitor connection failed" },
                ),
            )
        }
    }

    private fun checkNoRetiringMonitor() {
        val pending = synchronized(stateLock) { retiring?.lease }
        check(pending == null) {
            "runtime monitor cleanup is pending for exact lease ${pending?.id}"
        }
    }

    private fun exactStopAlreadyCompleted(lease: AndroidRuntimeMonitorLease): Boolean =
        synchronized(stateLock) { lastStoppedLease == lease }

    private fun exactCleanupPending(entry: Entry): Boolean =
        synchronized(stateLock) { retiring === entry }

    /** Moves the current entry to the retained cleanup slot. Must run on [operationLock]. */
    private fun revokeCurrent(expected: Entry? = null): Entry? = synchronized(stateLock) {
        val pending = retiring
        if (pending != null) {
            check(expected != null && pending === expected) {
                "runtime monitor cleanup receipt already exists"
            }
            return@synchronized null
        }
        val entry = current
        if (entry == null || (expected != null && entry !== expected)) {
            null
        } else {
            current = null
            retiring = entry
            entry
        }
    }

    private fun selectOrRevokeForStop(
        refs: Set<AndroidTunnelSessionRef>?,
    ): Entry? = synchronized(stateLock) {
        val pending = retiring
        if (pending != null) {
            pending.takeIf { refs == null || it.lease.sessionRef in refs }
        } else {
            val entry = current
            if (entry == null || (refs != null && entry.lease.sessionRef !in refs)) {
                null
            } else {
                current = null
                retiring = entry
                entry
            }
        }
    }

    private fun selectOrRevokeExact(lease: AndroidRuntimeMonitorLease): Entry? =
        synchronized(stateLock) {
            val pending = retiring
            if (pending != null) {
                pending.takeIf { it.lease == lease }
            } else {
                val entry = current
                if (entry == null || entry.lease != lease) {
                    null
                } else {
                    current = null
                    retiring = entry
                    entry
                }
            }
        }

    private fun selectOrRevokeFailedExact(lease: AndroidRuntimeMonitorLease): Entry? =
        synchronized(stateLock) {
            val pending = retiring
            if (pending != null) {
                pending.takeIf { it.lease == lease && it.failurePending }
            } else {
                val entry = current
                if (entry == null || entry.lease != lease || !entry.failurePending) {
                    null
                } else {
                    current = null
                    retiring = entry
                    entry
                }
            }
        }

    /**
     * Returns the failure and retains [entry], or clears only this exact receipt after success.
     * Must run on [operationLock].
     */
    private fun stopRetiring(entry: Entry): Throwable? {
        if (entry.stopAttemptInProgress) {
            return IllegalStateException(
                "runtime monitor stop is already in progress for exact lease ${entry.lease.id}",
            )
        }
        entry.stopAttemptInProgress = true
        val failure = try {
            runCatching { entry.monitor.stop() }.exceptionOrNull()
        } finally {
            entry.stopAttemptInProgress = false
        }
        if (failure == null) {
            synchronized(stateLock) {
                if (retiring === entry) {
                    retiring = null
                    lastStoppedLease = entry.lease
                }
            }
        }
        return failure
    }

    private companion object {
        const val DEFAULT_CONNECTION_START_TIMEOUT_MS = 10_000L
    }
}
