package app.netpilot.android

/** One stable resource vector and the exact underlay snapshot used to derive that vector. */
internal data class AndroidPlatformVpnServiceDiagnosticResourceSnapshot(
    val resources: AndroidPlatformVpnServiceResourceEvidence,
    val physicalUnderlay: AndroidVpnPhysicalUnderlayRuntimeSnapshot,
)

/**
 * Concrete resource graph behind the durable Service runtime.
 *
 * The controller remembers a full artifact owner only after Mihomo, the runtime monitor, the TUN,
 * and the default-network monitor have all completed. Individual handles are published earlier so
 * an exception or timeout remains visible as partial evidence instead of being mistaken for an
 * empty runtime.
 */
internal class AndroidPlatformVpnServiceResourceController(
    private val startCommandServer: (String, String) -> AndroidEngineRuntimeHandle,
    private val reloadCommandServer: (String, String) -> Unit,
    private val currentCommandServer: () -> AndroidEngineRuntimeHandle?,
    private val stopCommandServer: (AndroidEngineRuntimeHandle) -> Boolean,
    private val startRuntimeMonitor: (AndroidRuntimeMonitorRequest) -> AndroidRuntimeMonitorLease?,
    private val isRuntimeMonitorCurrent: (AndroidRuntimeMonitorLease) -> Boolean,
    private val stopRuntimeMonitor: (AndroidRuntimeMonitorLease) -> Boolean,
    private val claimTunOwner: (AndroidTunnelSessionRef) -> Unit,
    private val closeTunOwner: (AndroidTunnelSessionRef) -> Boolean,
    private val tunSnapshot: () -> AndroidVpnTunResourceSnapshot,
    private val networkMonitorState: () -> AndroidVpnPhysicalUnderlayRuntimeSnapshot,
    private val awaitNetworkMonitorReady: (Long) -> AndroidVpnPhysicalUnderlayRuntimeSnapshot = {
        networkMonitorState()
    },
    private val abandonAll: () -> Unit,
    private val beginTunOperation: (AndroidTunnelSessionRef) -> Unit = {},
    private val endTunOperation: (AndroidTunnelSessionRef) -> Unit = {},
    private val readArtifactAppScope: (String) -> AndroidAppVpnScope,
    private val prepareAppScope: (AndroidAppVpnScope) -> Unit = {},
    private val requiresTunRestart: (AndroidAppVpnScope) -> Boolean = { false },
    private val startCommandServerWithObservation: ((String, AndroidPrestackObservationContext?, String, AndroidTunnelSessionCursor) -> AndroidEngineRuntimeHandle)? = null,
) : AndroidPlatformVpnServiceExactOwnerResources {
    private val mutationStateLock = Any()

    /**
     * Seqlock for the complete physical-resource vector.
     *
     * Even values describe a quiescent vector. An odd value means at least one resource mutation is
     * active. [snapshot] never waits for native/framework work: it accepts only one unchanged even
     * value before and after every component read, and otherwise fails closed.
     */
    @Volatile
    private var resourceRevision = 0L

    /** More than one writer is possible only when fail-closed abandon overlaps native work. */
    private var activeResourceMutations = 0

    @Volatile
    private var declaredOwner: AndroidTunnelArtifactOwner? = null

    @Volatile
    private var operationOwner: AndroidTunnelArtifactOwner? = null

    @Volatile
    private var commandHandle: AndroidEngineRuntimeHandle? = null

    @Volatile
    private var admittingMonitorFor: AndroidEngineRuntimeHandle? = null

    fun awaitingMonitor(handle: AndroidEngineRuntimeHandle): Boolean = admittingMonitorFor === handle

    @Volatile
    private var monitorLease: AndroidRuntimeMonitorLease? = null

    /**
     * Exact owner whose release has begun but has not been proved complete.
     *
     * A cleanup callback may detach its coordinator entry before returning false or throwing. The
     * resulting `current == false` observation is not proof that the callback completed, so this
     * owner and its exact handles must survive until a later release or abandon proves every
     * cleanup step.
     */
    @Volatile
    private var cleanupPendingOwner: AndroidTunnelArtifactOwner? = null

    /** Exact TUN owner still requiring a successful close acknowledgement. */
    @Volatile
    private var tunCleanupOwner: AndroidTunnelSessionRef? = null

    override fun snapshot(): AndroidPlatformVpnServiceResourceEvidence =
        diagnosticSnapshot().resources

    /**
     * Returns the route object captured inside the same stable resource-revision bracket.
     *
     * Consumers must use this method instead of calling the process-wide route provider again.
     */
    internal fun diagnosticSnapshot(): AndroidPlatformVpnServiceDiagnosticResourceSnapshot {
        val revisionBefore = resourceRevision
        requireStableEvenRevision(revisionBefore)
        check(operationOwner == null) { "VpnService resource mutation is still in flight" }
        val declared = declaredOwner
        val cleanupPending = cleanupPendingOwner
        val trackedCommand = commandHandle
        val currentCommand = currentCommandServer()
        val trackedMonitor = monitorLease
        val monitorCurrent = trackedMonitor != null && isRuntimeMonitorCurrent(trackedMonitor)
        val tun = tunSnapshot()
        val network = networkMonitorState()
        val revisionAfter = resourceRevision
        check(
            revisionBefore == revisionAfter &&
                revisionAfter.isStableResourceRevision() &&
                operationOwner == null,
        ) { "VpnService resource snapshot raced a physical-resource mutation" }
        return AndroidPlatformVpnServiceDiagnosticResourceSnapshot(
            resources = AndroidPlatformVpnServiceResourceEvidence(
                resourceRevision = revisionAfter,
                declaredOwner = declared,
                commandOwner = declared?.sessionCursor?.ref.takeIf {
                    cleanupPending == null &&
                        trackedCommand != null &&
                        currentCommand === trackedCommand
                },
                monitorOwner = declared?.sessionCursor?.ref.takeIf {
                    cleanupPending == null && monitorCurrent
                },
                tunOwner = tun.owner,
                commandServerActive = currentCommand != null,
                runtimeMonitorActive = monitorCurrent,
                tunOpen = tun.open,
                networkMonitorRunning = network.running,
                networkReady = network.readyForTun(tun),
                networkHandoffPending = network.retainsTunDuringHandoff(tun),
                selfExcludedFromVpn = tun.selfExcluded,
                tunGeneration = tun.tunGeneration,
                pendingTunGeneration = tun.pendingTunGeneration,
                closingTunGeneration = tun.closingTunGeneration,
            ),
            physicalUnderlay = network,
        )
    }

    override fun start(
        command: AndroidPlatformVpnServiceNativeCommand.Start,
        config: String,
    ) {
        withOperation(
            owner = command.desiredOwner,
            validate = {
                check(
                    declaredOwner == null &&
                        commandHandle == null &&
                        monitorLease == null &&
                        cleanupPendingOwner == null &&
                        tunCleanupOwner == null,
                ) {
                    "durable native start found tracked runtime resources"
                }
                check(externalPhysicalResourcesAreEmpty()) {
                    "durable native start found untracked physical runtime resources"
                }
            },
        ) {
            val context = if (startCommandServerWithObservation != null) AndroidPrestackObservationContext.create(
                command.profileID, command.desiredOwner, command.appliedSourceReceipt) else null
            prepareAppScope(appScope(command.profileID, command.desiredOwner, command.appliedSourceReceipt, config))
            val handle = startCommandServerWithObservation?.invoke(config, context, command.profileID, command.desiredOwner.sessionCursor)
                ?: startCommandServer(config, command.profileID)
            commandHandle = handle
            try {
                check(currentCommandServer() === handle) {
                    "native start lost its command-server handle"
                }
                claimTunOwner(command.desiredOwner.sessionCursor.ref)
                val monitor = admitMonitor(
                    handle,
                    AndroidRuntimeMonitorRequest(
                        profileID = command.profileID,
                        clashPort = command.clashPort,
                        sessionRef = command.desiredOwner.sessionCursor.ref,
                        artifactOwner = command.desiredOwner,
                        appliedSourceReceipt = command.appliedSourceReceipt,
                        observationOwnerEpoch = context?.ownerEpoch.orEmpty(),
                        selectorControlState = handle.selectorControlState,
                    ),
                ) ?: error("native start did not create a runtime monitor")
                monitorLease = monitor
                requireComplete(command.desiredOwner)
                declaredOwner = command.desiredOwner
            } catch (failure: Throwable) {
                cleanupFailedStart(command.desiredOwner, handle, failure)
                throw failure
            }
        }
    }

    override fun reload(
        command: AndroidPlatformVpnServiceNativeCommand.Reload,
        config: String,
    ) = replace(
        expected = command.appliedOwner,
        desired = command.desiredOwner,
        profileID = command.profileID,
        clashPort = command.clashPort,
        config = config,
        appliedSourceReceipt = command.appliedSourceReceipt,
    )

    override fun rollback(
        command: AndroidPlatformVpnServiceNativeCommand.Rollback,
        config: String,
    ) = replace(
        expected = command.failedOwner,
        desired = command.restoredOwner,
        profileID = command.profileID,
        clashPort = command.clashPort,
        config = config,
        appliedSourceReceipt = command.appliedSourceReceipt,
    )

    override fun release(owner: AndroidTunnelArtifactOwner) {
        var retryingCleanup = false
        withOperation(
            owner = owner,
            validate = {
                check(declaredOwner == owner) { "durable native cleanup owner is stale" }
                val pending = cleanupPendingOwner
                check(pending == null || pending == owner) {
                    "durable native cleanup pending owner is stale"
                }
                retryingCleanup = pending == owner
            },
        ) {
            retainCleanupEvidence(owner)
            val cleanup = PhysicalCleanupFailures()
            val monitor = monitorLease
            if (monitor == null) {
                if (!retryingCleanup) {
                    cleanup.record("durable native cleanup omitted its monitor lease")
                }
            } else if (
                cleanup.attempt(
                    "durable native cleanup could not stop its exact runtime monitor",
                ) {
                    stopRuntimeMonitor(monitor)
                }
            ) {
                monitorLease = null
            }

            val handle = commandHandle
            if (handle == null) {
                if (!retryingCleanup) {
                    cleanup.record("durable native cleanup omitted its command-server handle")
                }
            } else if (
                cleanup.attempt(
                    "durable native cleanup could not close its Mihomo runtime",
                ) {
                    stopCommandServer(handle)
                }
            ) {
                commandHandle = null
            }

            val pendingTun = tunCleanupOwner
            if (pendingTun == null) {
                if (!retryingCleanup) {
                    cleanup.record("durable native cleanup omitted its exact TUN owner")
                }
            } else if (
                cleanup.attempt(
                    "durable native cleanup could not close its exact TUN owner",
                ) {
                    closeTunOwnerAndProveReleased(pendingTun)
                }
            ) {
                tunCleanupOwner = null
            }

            val physicalResourcesReleased = cleanup.attempt(
                "durable native cleanup left physical runtime resources active",
            ) {
                externalPhysicalResourcesAreEmpty()
            }
            if (
                physicalResourcesReleased &&
                cleanup.isEmpty() &&
                commandHandle == null &&
                monitorLease == null &&
                tunCleanupOwner == null
            ) {
                clearTrackedCleanupEvidence()
            }
            cleanup.throwIfAny()
        }
    }

    override fun abandon() {
        beginResourceMutation(allowAbandonOverlap = true)
        var physicalReleaseProved = false
        try {
            (declaredOwner ?: operationOwner)?.let(::retainCleanupEvidence)
            abandonAll()
            check(externalPhysicalResourcesAreEmpty()) {
                "durable native abandon returned with physical runtime resources active"
            }
            physicalReleaseProved = true
        } finally {
            if (physicalReleaseProved) {
                clearTrackedCleanupEvidence()
                operationOwner = null
            }
            endResourceMutation()
        }
    }

    private fun appScope(
        profileID: String,
        owner: AndroidTunnelArtifactOwner,
        receipt: AndroidAppliedArtifactSourceReceipt?,
        config: String,
    ): AndroidAppVpnScope {
        require(receipt == null || receipt.matches(profileID, owner.artifact)) { "application scope artifact owner changed" }
        return receipt?.appScope ?: readArtifactAppScope(config)
    }

    private fun replace(
        expected: AndroidTunnelArtifactOwner,
        desired: AndroidTunnelArtifactOwner,
        profileID: String,
        clashPort: Int,
        config: String,
        appliedSourceReceipt: AndroidAppliedArtifactSourceReceipt?,
    ) {
        withOperation(
            owner = desired,
            validate = {
                check(declaredOwner == expected) { "durable native replacement owner is stale" }
                check(cleanupPendingOwner == null && tunCleanupOwner == null) {
                    "durable native replacement found pending cleanup evidence"
                }
            },
        ) {
            try {
                val handle = checkNotNull(commandHandle) {
                    "durable native replacement omitted its command-server handle"
                }
                check(currentCommandServer() === handle) {
                    "durable native replacement command-server owner is stale"
                }
                val oldMonitor = checkNotNull(monitorLease) {
                    "durable native replacement omitted its runtime monitor lease"
                }
                check(stopRuntimeMonitor(oldMonitor)) {
                    "durable native replacement could not stop its exact runtime monitor"
                }
                check(!isRuntimeMonitorCurrent(oldMonitor)) {
                    "durable native replacement retained its old runtime monitor owner"
                }
                monitorLease = null
                var context: AndroidPrestackObservationContext? = null
                val scope = appScope(profileID, desired, appliedSourceReceipt, config)
                val replacementHandle = if (requiresTunRestart(scope)) {
                    // Android applies application lists only at establish(). Release the exact
                    // old runtime before admitting a new TUN under the desired artifact owner.
                    check(stopCommandServer(handle)) { "application selection could not stop its old runtime" }
                    commandHandle = null
                    check(closeTunOwnerAndProveReleased(expected.sessionCursor.ref)) {
                        "application selection could not release its old TUN"
                    }
                    check(externalPhysicalResourcesAreEmpty()) {
                        "application selection retained old physical resources"
                    }
                    declaredOwner = desired
                    prepareAppScope(scope)
                    context = if (startCommandServerWithObservation != null) AndroidPrestackObservationContext.create(
                        profileID, desired, appliedSourceReceipt) else null
                    (startCommandServerWithObservation?.invoke(config, context, profileID, desired.sessionCursor)
                        ?: startCommandServer(config, profileID)).also { commandHandle = it }
                } else {
                    reloadCommandServer(config, profileID)
                    handle
                }
                // A returned reload acknowledgement is the first point at which the command
                // runtime can be attributed to the desired artifact. Every later failure must
                // therefore retain the desired owner as cleanup authority.
                declaredOwner = desired
                check(currentCommandServer() === replacementHandle) {
                    "native replacement lost its command-server handle"
                }
                claimTunOwner(desired.sessionCursor.ref)
                val monitor = admitMonitor(
                    replacementHandle,
                    AndroidRuntimeMonitorRequest(
                        profileID = profileID,
                        clashPort = clashPort,
                        sessionRef = desired.sessionCursor.ref,
                        artifactOwner = desired,
                        appliedSourceReceipt = appliedSourceReceipt,
                        observationOwnerEpoch = context?.ownerEpoch.orEmpty(),
                        selectorControlState = replacementHandle.selectorControlState,
                    ),
                ) ?: error("native replacement did not create a runtime monitor")
                monitorLease = monitor
                requireComplete(desired)
            } catch (failure: Throwable) {
                retainCleanupEvidenceSafely(declaredOwner ?: expected, failure)
                throw failure
            }
        }
    }

    private inline fun withOperation(
        owner: AndroidTunnelArtifactOwner,
        validate: () -> Unit = {},
        action: () -> Unit,
    ) {
        beginOperation(owner)
        val ref = owner.sessionCursor.ref
        var tunOperationBegan = false
        try {
            validate()
            beginTunOperation(ref)
            tunOperationBegan = true
            action()
        } finally {
            try {
                if (tunOperationBegan) endTunOperation(ref)
            } finally {
                endOperation()
            }
        }
    }

    private fun admitMonitor(
        handle: AndroidEngineRuntimeHandle,
        request: AndroidRuntimeMonitorRequest,
    ): AndroidRuntimeMonitorLease? {
        admittingMonitorFor = handle
        return try {
            startRuntimeMonitor(request)
        } finally {
            admittingMonitorFor = null
        }
    }

    private fun requireComplete(owner: AndroidTunnelArtifactOwner) {
        val handle = checkNotNull(commandHandle)
        val monitor = checkNotNull(monitorLease)
        var tun = tunSnapshot()
        var network = networkMonitorState()
        if (
            !network.readyForTun(tun) &&
            network.running &&
            !network.cleanupPending &&
            network.coordinatorPhase == AndroidPhysicalUnderlayCoordinatorPhase.ATTACHED
        ) {
            network = awaitNetworkMonitorReady(NETWORK_HANDOFF_WAIT_MS)
            tun = tunSnapshot()
        }
        check(currentCommandServer() === handle) {
            "native operation completed without its exact Mihomo runtime"
        }
        check(isRuntimeMonitorCurrent(monitor)) {
            "native operation completed without its exact runtime monitor"
        }
        check(
            tun.open &&
                tun.owner == owner.sessionCursor.ref &&
                tun.tunGeneration != null &&
                tun.pendingTunGeneration == null &&
                tun.closingOwner == null &&
                tun.closingTunGeneration == null &&
                !tun.closeAttemptInProgress,
        ) {
            "native operation completed without its exact Android TUN owner"
        }
        check(network.readyForTun(tun)) {
            "native operation completed before Android network handoff was ready: " +
                "service_generation=${network.physicalEpoch?.serviceGeneration}, " +
                "tun_generation=${network.physicalEpoch?.tunGeneration}, " +
                "monitor_generation=${network.monitorGeneration}, " +
                "phase=${network.coordinatorPhase}, running=${network.running}, " +
                "route_ready=${network.ready}, network_revision=${network.networkRevision}, " +
                "commit_revision=${network.commitRevision}, " +
                "gate_generation=${network.routeGateGeneration}, " +
                "network_handle=${network.networkHandle}, failure=${network.failureKind}"
        }
    }

    private companion object {
        const val NETWORK_HANDOFF_WAIT_MS =
            AndroidPhysicalUnderlayCoordinator.DEFAULT_MAX_BOOTSTRAP_WAIT_MS
    }

    /**
     * A command-server start has already established Android's default-route TUN before this
     * controller receives its handle. Every later failure must therefore synchronously attempt all
     * independent releases. Logical failure remains observable through the original exception, but
     * it must never rely on a later asynchronous abandon to restore the device network.
     */
    private fun cleanupFailedStart(
        owner: AndroidTunnelArtifactOwner,
        handle: AndroidEngineRuntimeHandle,
        failure: Throwable,
    ) {
        retainCleanupEvidenceSafely(owner, failure)
        val cleanup = PhysicalCleanupFailures()
        val monitor = monitorLease
        if (
            monitor != null &&
            cleanup.attempt(
                "failed durable native start could not stop its runtime monitor",
            ) {
                stopRuntimeMonitor(monitor)
            }
        ) {
            monitorLease = null
        }
        if (
            cleanup.attempt(
                "failed durable native start could not close its Mihomo runtime",
            ) {
                stopCommandServer(handle)
            }
        ) {
            commandHandle = null
        }
        cleanup.attempt(
            "failed durable native start could not close its established Android TUN",
        ) {
            val pendingTun =
                tunCleanupOwner.takeIf { cleanupPendingOwner == owner }
                    ?: owner.sessionCursor.ref
            closeTunOwnerAndProveReleased(pendingTun).also { closed ->
                if (closed && cleanupPendingOwner == owner) tunCleanupOwner = null
            }
        }
        val physicalResourcesReleased = cleanup.attempt(
            "failed durable native start left physical runtime resources active",
        ) {
            externalPhysicalResourcesAreEmpty()
        }
        if (
            physicalResourcesReleased &&
            cleanup.isEmpty() &&
            commandHandle == null &&
            monitorLease == null &&
            tunCleanupOwner == null
        ) {
            clearTrackedCleanupEvidence()
        }
        cleanup.suppressInto(failure)
    }

    /**
     * External observation only. This must never erase a failed cleanup acknowledgement: detached
     * coordinator state can make an exact handle non-current while its stop callback still failed.
     */
    private fun externalPhysicalResourcesAreEmpty(): Boolean {
        val trackedMonitor = monitorLease
        val tun = tunSnapshot()
        return currentCommandServer() == null &&
            (trackedMonitor == null || !isRuntimeMonitorCurrent(trackedMonitor)) &&
            tun.isFullyReleased() &&
            !networkMonitorState().running
    }

    /**
     * The close callback is only an acknowledgement attempt. A post-ack snapshot must also prove
     * that no descriptor ownership or retry receipt remains before cleanup authority is discarded.
     */
    private fun closeTunOwnerAndProveReleased(owner: AndroidTunnelSessionRef): Boolean =
        closeTunOwner(owner) && tunSnapshot().isFullyReleased()

    /**
     * Starts or preserves one exact cleanup plan. Existing pending evidence is never widened,
     * replaced, or resurrected after an individual resource has acknowledged release.
     */
    private fun retainCleanupEvidence(owner: AndroidTunnelArtifactOwner) {
        val pending = cleanupPendingOwner
        check(pending == null || pending == owner) {
            "durable native cleanup evidence belongs to another owner"
        }
        declaredOwner = owner
        if (pending != null) return
        cleanupPendingOwner = owner
        val tun = runCatching(tunSnapshot).getOrNull()
        tunCleanupOwner = when {
            tun == null -> owner.sessionCursor.ref
            tun.closingOwner != null -> tun.closingOwner
            tun.open -> tun.owner ?: owner.sessionCursor.ref
            !tun.isFullyReleased() -> owner.sessionCursor.ref
            else -> null
        }
    }

    private fun retainCleanupEvidenceSafely(
        owner: AndroidTunnelArtifactOwner,
        primaryFailure: Throwable,
    ) {
        runCatching { retainCleanupEvidence(owner) }
            .exceptionOrNull()
            ?.let(primaryFailure::addSuppressed)
    }

    private fun clearTrackedCleanupEvidence() {
        declaredOwner = null
        cleanupPendingOwner = null
        tunCleanupOwner = null
        commandHandle = null
        monitorLease = null
    }

    private fun beginOperation(owner: AndroidTunnelArtifactOwner) {
        synchronized(mutationStateLock) {
            check(activeResourceMutations == 0 && operationOwner == null) {
                "durable native resource operation is already active"
            }
            beginResourceMutationLocked()
            operationOwner = owner
        }
    }

    private fun endOperation() {
        synchronized(mutationStateLock) {
            operationOwner = null
            endResourceMutationLocked()
        }
    }

    private fun beginResourceMutation(allowAbandonOverlap: Boolean) {
        synchronized(mutationStateLock) {
            check(allowAbandonOverlap || activeResourceMutations == 0) {
                "durable native resource mutation is already active"
            }
            beginResourceMutationLocked()
        }
    }

    private fun beginResourceMutationLocked() {
        val delta = if (activeResourceMutations == 0) 1L else 2L
        resourceRevision = nextResourceRevision(resourceRevision, delta)
        check(!resourceRevision.isStableResourceRevision()) {
            "VpnService resource revision did not enter its mutation epoch"
        }
        activeResourceMutations += 1
    }

    private fun endResourceMutation() {
        synchronized(mutationStateLock) {
            endResourceMutationLocked()
        }
    }

    private fun endResourceMutationLocked() {
        check(activeResourceMutations > 0) { "VpnService resource mutation epoch is absent" }
        activeResourceMutations -= 1
        val delta = if (activeResourceMutations == 0) 1L else 2L
        resourceRevision = nextResourceRevision(resourceRevision, delta)
        check(
            (activeResourceMutations == 0) == resourceRevision.isStableResourceRevision(),
        ) { "VpnService resource revision parity differs from its active writers" }
    }

    private fun requireStableEvenRevision(revision: Long) {
        check(revision.isStableResourceRevision()) {
            "VpnService resource mutation is still in flight"
        }
    }

    private class PhysicalCleanupFailures {
        private val failures = mutableListOf<Throwable>()

        fun record(message: String) {
            failures += IllegalStateException(message)
        }

        fun attempt(message: String, action: () -> Boolean): Boolean {
            val failure = try {
                if (action()) {
                    null
                } else {
                    IllegalStateException(message)
                }
            } catch (cause: Throwable) {
                IllegalStateException(message, cause)
            }
            if (failure != null) failures += failure
            return failure == null
        }

        fun suppressInto(primary: Throwable) {
            failures.forEach(primary::addSuppressed)
        }

        fun isEmpty(): Boolean = failures.isEmpty()

        fun throwIfAny() {
            val primary = failures.firstOrNull() ?: return
            failures.drop(1).forEach(primary::addSuppressed)
            throw primary
        }
    }

    private fun nextResourceRevision(current: Long, delta: Long): Long {
        check(current >= 0 && current <= Long.MAX_VALUE - delta) {
            "VpnService resource revision exhausted"
        }
        return current + delta
    }

    private fun Long.isStableResourceRevision(): Boolean = this >= 0 && this % 2L == 0L

}
