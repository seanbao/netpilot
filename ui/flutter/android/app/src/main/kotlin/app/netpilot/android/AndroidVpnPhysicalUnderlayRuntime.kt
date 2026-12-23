package app.netpilot.android

/**
 * Stable, non-generic proof consumed by resource ownership and diagnostics.
 *
 * [ready] is true only when the coordinator transaction, applied-route gate, and exact physical
 * epoch were copied from one unchanged stable state. TUN ownership is checked separately by
 * [readyForTun] so a reload may replace the artifact owner without inventing a new physical epoch.
 */
internal data class AndroidVpnPhysicalUnderlayRuntimeSnapshot(
    val running: Boolean,
    val ready: Boolean,
    /** True while an exact detached owner still has a cleanup obligation. */
    val cleanupPending: Boolean = false,
    val physicalEpoch: AndroidVpnPhysicalEpoch?,
    val monitorGeneration: Long,
    val coordinatorPhase: AndroidPhysicalUnderlayCoordinatorPhase,
    val transactionStateRevision: Long?,
    val networkRevision: Long?,
    val commitRevision: Long?,
    val routeGateGeneration: Long?,
    val networkHandle: Long?,
    val dnsServers: List<String>,
    val failureStage: String?,
    val failureKind: String?,
    val failureDetail: String?,
    /**
     * Counters from the socket binder created for this exact physical runtime and route gate.
     *
     * They intentionally reset when a replacement runtime creates a new gate.
     */
    val socketRouteTelemetry: AndroidExactSocketRouteTelemetrySnapshot =
        AndroidExactSocketRouteTelemetrySnapshot.EMPTY,
    /** A committed TUN still owns its callback while the physical network is changing. */
    val waitingForNetwork: Boolean = false,
) {
    fun readyForTun(tun: AndroidVpnTunResourceSnapshot): Boolean =
        ready && !waitingForNetwork && ownsTun(tun)

    /** Lifecycle evidence only. This must never grant a socket or a route lease. */
    fun retainsTunDuringHandoff(tun: AndroidVpnTunResourceSnapshot): Boolean =
        waitingForNetwork &&
            !ready &&
            monitorGeneration > 0 &&
            coordinatorPhase == AndroidPhysicalUnderlayCoordinatorPhase.ATTACHED &&
            ownsTun(tun)

    private fun ownsTun(tun: AndroidVpnTunResourceSnapshot): Boolean =
        running &&
            !cleanupPending &&
            tun.open &&
            tun.owner != null &&
            tun.tunGeneration != null &&
            tun.pendingTunGeneration == null &&
            tun.closingOwner == null &&
            tun.closingTunGeneration == null &&
            !tun.closeAttemptInProgress &&
            physicalEpoch?.tunGeneration == tun.tunGeneration

    companion object {
        val EMPTY = AndroidVpnPhysicalUnderlayRuntimeSnapshot(
            running = false,
            ready = false,
            cleanupPending = false,
            physicalEpoch = null,
            monitorGeneration = 0L,
            coordinatorPhase = AndroidPhysicalUnderlayCoordinatorPhase.STOPPED,
            transactionStateRevision = null,
            networkRevision = null,
            commitRevision = null,
            routeGateGeneration = null,
            networkHandle = null,
            dnsServers = emptyList(),
            failureStage = null,
            failureKind = null,
            failureDetail = null,
            socketRouteTelemetry = AndroidExactSocketRouteTelemetrySnapshot.EMPTY,
        )
    }
}

/**
 * Owns one exact physical-network registration, one pre-establish TUN generation reservation, one
 * underlay/DNS transaction, and one exact socket-route binder.
 *
 * The class is generic only to keep the lifecycle host-testable. Android production supplies
 * `Network` and `AndroidVpnTunGenerationReservation`; no process-global network selector is used.
 */
internal class AndroidVpnPhysicalUnderlayRuntime<NetworkValue : Any>(
    private val serviceGeneration: () -> Long,
    private val reserveTunGeneration: () -> AndroidVpnTunGenerationReservation,
    private val cancelTunGeneration: (AndroidVpnTunGenerationReservation) -> Boolean,
    private val establishTun: (AndroidVpnTunGenerationReservation, NetworkValue) -> Int,
    private val tunSnapshot: () -> AndroidVpnTunResourceSnapshot,
    private val closeTunOwner: (AndroidTunnelSessionRef) -> Boolean,
    private val registrationFactory: AndroidPhysicalNetworkRegistrationFactory<NetworkValue>,
    private val effects: AndroidUnderlayEffects<NetworkValue>,
    private val retryScheduler: AndroidUnderlayRetryScheduler,
    private val routingContextSink: AndroidRoutingNetworkContextPublisher? = null,
    private val allocateMonitorGeneration: () -> Long = AndroidPhysicalNetworkGenerationAuthority::next,
    private val createSocketProtector: (
        AndroidAppliedRouteLeaseGate<Any, NetworkValue>,
        Any,
    ) -> (Int) -> Boolean,
    private val createSelfHeal: () -> AndroidUnderlaySelfHealCoordinator? = { null },
    private val monotonicNanos: () -> Long = System::nanoTime,
) {
    private data class Active<NetworkValue : Any>(
        val physicalEpoch: AndroidVpnPhysicalEpoch,
        val monitorGeneration: Long,
        val reservation: AndroidVpnTunGenerationReservation,
        val routeOwner: Any,
        val coordinator: AndroidPhysicalUnderlayCoordinator<Any, NetworkValue>,
        val protectSocket: (Int) -> Boolean,
        val socketRouteTelemetry: AndroidExactSocketRouteTelemetrySource?,
        val powerWake: AndroidPowerWakeSelfHealCoordinator?,
        var tunOpenPhase: TunOpenPhase = TunOpenPhase.RESERVED,
        var preparedBootstrap: PreparedBootstrap<NetworkValue>? = null,
    )

    private data class PreparedBootstrap<NetworkValue : Any>(
        val lease: AndroidPhysicalUnderlayBootstrapLease<NetworkValue>,
        val deadlineNanos: Long,
    )

    private enum class TunOpenPhase {
        RESERVED,
        PREPARING,
        OPENING,
        COMMITTED,
        RETIRED,
    }

    /**
     * Proof that the descriptor observed after establish is the descriptor created by this exact
     * attempt. The session owner alone is insufficient because one durable operation owner can
     * outlive a descriptor; cleanup must also match the consumed TUN generation.
     */
    private data class EstablishedTunProof(
        val owner: AndroidTunnelSessionRef,
        val tunGeneration: Long,
    )

    private enum class ReservationCleanup {
        NONE,
        /** No establish call could have consumed this reservation. */
        MUST_CANCEL,
        /** Establish started; an absent pending ticket proves it consumed or rejected the ticket. */
        CANCEL_OR_PROVE_CONSUMED,
    }

    /**
     * A detached owner remains here until every cleanup obligation is proven complete.
     *
     * In particular, a coordinator clear failure must not turn into an owner-free runtime: a
     * repeated [stop] has to address this exact coordinator before [start] can mint a replacement.
     */
    private data class Retirement<NetworkValue : Any>(
        val lease: Active<NetworkValue>,
        val cleanupLock: Any = Any(),
        var coordinatorCleanupPending: Boolean = true,
        var reservationCleanup: ReservationCleanup = ReservationCleanup.NONE,
        var reservationCleanupResolved: Boolean =
            reservationCleanup == ReservationCleanup.NONE,
        var exactTunCleanup: EstablishedTunProof? = null,
        var unprovenTunGeneration: Long? = null,
        var openAttemptPending: Boolean = false,
    )

    private val lifecycleLock = Any()
    private var monitorGeneration = 0L
    @Volatile private var active: Active<NetworkValue>? = null
    private var retiring: Retirement<NetworkValue>? = null
    private var lastSnapshot = AndroidVpnPhysicalUnderlayRuntimeSnapshot.EMPTY

    fun start() {
        synchronized(lifecycleLock) {
            check(active == null) { "physical underlay runtime is already active" }
            check(retiring == null) {
                "physical underlay runtime cleanup is still pending"
            }
        }
        val existingTun = tunSnapshot()
        check(existingTun.isDescriptorReleased()) {
            "physical underlay runtime cannot start before the previous TUN is closed " +
                "and its exact close receipt is cleared"
        }
        check(existingTun.pendingTunGeneration == null) {
            "physical underlay runtime cannot start with a foreign TUN reservation"
        }
        val created = synchronized(lifecycleLock) {
            check(active == null) { "physical underlay runtime is already active" }
            check(retiring == null) {
                "physical underlay runtime cleanup is still pending"
            }
            val generation = serviceGeneration()
            check(generation > 0L) { "VpnService generation is unavailable" }
            val nextMonitorGeneration = allocateMonitorGeneration()
            check(nextMonitorGeneration > monitorGeneration) {
                "physical underlay monitor generation must advance"
            }
            // Consume the identity before any adapter or TUN reservation. Failed starts may leave
            // gaps, but neither this runtime nor a replacement Service can reuse a published ID.
            monitorGeneration = nextMonitorGeneration
            val routeOwner = Any()
            val routeGate = AndroidAppliedRouteLeaseGate<Any, NetworkValue>()
            // Construct every potentially user-supplied adapter before consuming a TUN generation.
            // Once reserved, the Active owner below is published in the same critical section.
            val protectSocket = createSocketProtector(routeGate, routeOwner)
            val selfHeal = createSelfHeal()
            val reservation = reserveTunGeneration()
            val epoch = AndroidVpnPhysicalEpoch(
                serviceGeneration = generation,
                tunGeneration = reservation.tunGeneration,
            )
            val coordinator = AndroidPhysicalUnderlayCoordinator(
                physicalEpoch = epoch,
                monitorGeneration = nextMonitorGeneration,
                registrationFactory = registrationFactory,
                effects = effects,
                routeLeaseGate = routeGate,
                retryScheduler = retryScheduler,
                routingContextSink = routingContextSink,
                selfHeal = selfHeal,
                monotonicNanos = monotonicNanos,
            )
            Active(
                physicalEpoch = epoch,
                monitorGeneration = nextMonitorGeneration,
                reservation = reservation,
                routeOwner = routeOwner,
                coordinator = coordinator,
                protectSocket = protectSocket,
                powerWake = selfHeal?.powerWake,
                socketRouteTelemetry =
                    protectSocket as? AndroidExactSocketRouteTelemetrySource,
            ).also {
                active = it
            }
        }

        try {
            check(created.coordinator.start()) {
                "physical-network coordinator did not start"
            }
        } catch (failure: Throwable) {
            retireFailedStart(created, failure)
            throw failure
        }
    }

    /** Only socket binding holds the bootstrap gate. Downloads must allow callbacks and Stop through. */
    fun withBootstrapRoute(
        checkActive: () -> Unit,
        bindSocket: (NetworkValue, Int) -> Boolean,
        prepare: (List<String>, (Int) -> Boolean) -> Unit,
    ) {
        val lease = synchronized(lifecycleLock) {
            checkNotNull(active).also {
                check(it.tunOpenPhase == TunOpenPhase.RESERVED && it.preparedBootstrap == null) {
                    "physical underlay bootstrap was already claimed"
                }
                it.tunOpenPhase = TunOpenPhase.PREPARING
            }
        }
        val coordinator = lease.coordinator
        val deadline = coordinator.bootstrapDeadlineNanos()
        try {
            while (true) {
                val bootstrap = coordinator.awaitBootstrapUntil(deadline, checkActive)
                try {
                    prepare(bootstrap.candidate.dnsServers) { fd ->
                        val bound = coordinator.useBootstrapLease(bootstrap) { candidate ->
                            fd >= 0 && runCatching { bindSocket(candidate.network, fd) }.getOrDefault(false)
                        }
                        bound is AndroidPhysicalUnderlayBootstrapUse.Accepted && bound.value
                    }
                } catch (failure: Exception) {
                    checkActive()
                    // Only a superseded physical path can retry a failed download.
                    if (coordinator.useBootstrapLease(bootstrap) {} != AndroidPhysicalUnderlayBootstrapUse.Rejected) {
                        throw failure
                    }
                    continue
                }
                synchronized(lifecycleLock) {
                    check(active === lease && lease.tunOpenPhase == TunOpenPhase.PREPARING) {
                        "physical underlay retired during bootstrap"
                    }
                    lease.preparedBootstrap = PreparedBootstrap(bootstrap, deadline)
                }
                return
            }
        } finally {
            synchronized(lifecycleLock) {
                if (lease.tunOpenPhase == TunOpenPhase.PREPARING) lease.tunOpenPhase = TunOpenPhase.RESERVED
            }
        }
    }

    /**
     * Waits for one exact bootstrap candidate, establishes the reserved TUN against that candidate,
     * and synchronously commits the same tuple before returning its descriptor.
     */
    fun openTunAndCommit(): Int = openTunAndCommit {}

    fun openTunAndCommit(checkActive: () -> Unit): Int {
        /*
         * Claim the only open attempt before entering the failure-owning region. A duplicate is a
         * caller protocol error, not a failure of the already committed (or currently opening)
         * runtime, so it must not retire that runtime or close its descriptor.
        */
        val lease = claimOpenAttempt()
        var establishInvoked = false
        var establishReturned = false
        var establishedTun: EstablishedTunProof? = null
        try {
            val coordinator = lease.coordinator
            val prepared = lease.preparedBootstrap
            lease.preparedBootstrap = null
            val deadline = prepared?.deadlineNanos ?: coordinator.bootstrapDeadlineNanos()
            var bootstrap = prepared?.lease ?: coordinator.awaitBootstrapUntil(deadline, checkActive)
            var fd: Int
            while (true) {
                val opened = coordinator.useBootstrapLease(bootstrap) { candidate ->
                    checkActive()
                    establishInvoked = true
                    AndroidDnsHandoffTimings.process.measure(AndroidDnsHandoffTimings.Stage.Establish) {
                        establishTun(lease.reservation, candidate.network).also { establishReturned = true }
                    }
                }
                if (opened is AndroidPhysicalUnderlayBootstrapUse.Accepted) {
                    fd = opened.value
                    break
                }
                bootstrap = coordinator.awaitBootstrapUntil(deadline, checkActive)
            }
            val tun = tunSnapshot()
            check(
                tun.open &&
                    tun.owner != null &&
                    tun.tunGeneration == lease.physicalEpoch.tunGeneration &&
                    tun.pendingTunGeneration == null &&
                    tun.closingOwner == null &&
                    tun.closingTunGeneration == null &&
                    !tun.closeAttemptInProgress,
            ) {
                "established TUN does not match its reserved physical epoch"
            }
            establishedTun = EstablishedTunProof(
                owner = checkNotNull(tun.owner),
                tunGeneration = checkNotNull(tun.tunGeneration),
            )
            check(isCurrentOpening(lease)) {
                "physical underlay runtime was replaced during TUN establish"
            }
            AndroidDnsHandoffTimings.process.measure(AndroidDnsHandoffTimings.Stage.Commit) {
                lease.coordinator.attachEstablishedVpn(lease.routeOwner, bootstrap)
            }
            val committed = snapshotActive(lease, admitOpeningReady = true)
            check(committed.readyForTun(tunSnapshot())) {
                "physical underlay route was not atomically ready after TUN establish"
            }
            synchronized(lifecycleLock) {
                check(active === lease && lease.tunOpenPhase == TunOpenPhase.OPENING) {
                    "physical underlay runtime was replaced before TUN commit publication"
                }
                lease.tunOpenPhase = TunOpenPhase.COMMITTED
                lastSnapshot = committed
            }
            return fd
        } catch (failure: Throwable) {
            failOpen(
                lease = lease,
                establishInvoked = establishInvoked,
                establishReturned = establishReturned,
                establishedTun = establishedTun,
                primary = failure,
            )
            throw failure
        }
    }

    /** Called by the process-stable Mihomo bridge; no lifecycle lock is held across route use. */
    fun protectSocket(fd: Int): Boolean {
        // Only read the immutable protector. Its owner-scoped route gate
        // admits the fd and excludes invalidation for the complete bind.
        val lease = active ?: return false
        return lease.protectSocket(fd)
    }

    /**
     * Waits for a transient post-attach network replacement without minting a new TUN epoch.
     *
     * The returned snapshot and the current descriptor are revalidated after the coordinator
     * wakes. A concurrent replacement, cleanup, or second network loss therefore fails closed.
     */
    fun awaitReadyForTun(timeoutMs: Long): AndroidVpnPhysicalUnderlayRuntimeSnapshot {
        val lease = synchronized(lifecycleLock) {
            checkNotNull(active) { "physical underlay runtime is inactive" }.also {
                check(it.tunOpenPhase == TunOpenPhase.COMMITTED) {
                    "physical underlay route wait requires a committed TUN"
                }
            }
        }
        lease.coordinator.awaitAttachedRoute(lease.routeOwner, timeoutMs)
        val snapshot = snapshotActive(lease)
        check(snapshot.readyForTun(tunSnapshot())) {
            "physical underlay changed before the recovered route could be consumed"
        }
        return synchronized(lifecycleLock) {
            check(active === lease && lease.tunOpenPhase == TunOpenPhase.COMMITTED) {
                "physical underlay runtime changed after route recovery"
            }
            lastSnapshot = snapshot
            snapshot
        }
    }

    /**
     * Revokes new socket admission before synchronously clearing route effects and registration.
     *
     * The detached owner remains in [retiring] until every cleanup obligation succeeds. A failed
     * clear or reservation cancellation therefore blocks [start] and is retried by a later call.
     * A successfully committed TUN remains the durable resource controller's separate exact-owner
     * cleanup step.
     */
    fun stop() {
        val retirement = retirementForStop() ?: return
        val failure = attemptRetirementCleanup(retirement)
        publishRetiredSnapshot(retirement.lease)
        failure?.let { throw it }
    }

    fun retireSelfHeal() {
        val coordinator = synchronized(lifecycleLock) { active?.coordinator ?: retiring?.lease?.coordinator }
        coordinator?.retireSelfHeal()
    }

    fun powerWakeCoordinator() = synchronized(lifecycleLock) { active?.powerWake }

    fun requestWakeRecovery(wake: AndroidPowerWakeSelfHealCoordinator) {
        val coordinator = synchronized(lifecycleLock) {
            active?.takeIf { it.tunOpenPhase == TunOpenPhase.COMMITTED && it.powerWake === wake }?.coordinator
        }
        coordinator?.requestWakeRecovery()
    }

    fun snapshot(): AndroidVpnPhysicalUnderlayRuntimeSnapshot {
        val (lease, cleanup) = synchronized(lifecycleLock) {
            active to retiring
        }
        if (lease == null && cleanup != null) {
            val snapshot = snapshotActive(cleanup.lease).copy(ready = false)
            return synchronized(lifecycleLock) {
                if (retiring === cleanup) {
                    lastSnapshot = snapshot
                    snapshot
                } else {
                    // Conservatively retain the last cleanup evidence until its owner publishes
                    // the completed retirement snapshot.
                    lastSnapshot.copy(ready = false)
                }
            }
        }
        if (lease == null) return synchronized(lifecycleLock) { lastSnapshot }
        val snapshot = snapshotActive(lease)
        return synchronized(lifecycleLock) {
            if (active === lease) {
                lastSnapshot = snapshot
                snapshot
            } else if (retiring?.lease === lease) {
                snapshot.copy(
                    running = true,
                    ready = false,
                    cleanupPending = true,
                ).also { lastSnapshot = it }
            } else {
                lastSnapshot.copy(running = false, ready = false)
            }
        }
    }

    private fun retireFailedStart(
        lease: Active<NetworkValue>,
        primary: Throwable,
    ) {
        val retirement = beginFailureRetirement(
            lease = lease,
            reservationCleanup = ReservationCleanup.MUST_CANCEL,
            exactTunCleanup = null,
            unprovenTunGeneration = null,
        )
        attemptRetirementCleanup(retirement)?.let { cleanupFailure ->
            if (cleanupFailure !== primary) primary.addSuppressed(cleanupFailure)
        }
        publishRetiredSnapshot(lease)
    }

    private fun failOpen(
        lease: Active<NetworkValue>,
        establishInvoked: Boolean,
        establishReturned: Boolean,
        establishedTun: EstablishedTunProof?,
        primary: Throwable,
    ) {
        val reservationCleanup = when {
            establishReturned -> ReservationCleanup.NONE
            establishInvoked -> ReservationCleanup.CANCEL_OR_PROVE_CONSUMED
            else -> ReservationCleanup.MUST_CANCEL
        }
        val unprovenGeneration =
            lease.physicalEpoch.tunGeneration.takeIf {
                establishReturned && establishedTun == null
            }
        if (unprovenGeneration != null) {
            primary.addSuppressed(
                IllegalStateException(
                    "failed TUN establish has no exact owner-and-generation cleanup proof",
                ),
            )
        }
        val retirement = beginFailureRetirement(
            lease = lease,
            reservationCleanup = reservationCleanup,
            exactTunCleanup = establishedTun,
            unprovenTunGeneration = unprovenGeneration,
        )
        attemptRetirementCleanup(retirement)?.let { cleanupFailure ->
            if (cleanupFailure !== primary) primary.addSuppressed(cleanupFailure)
        }
        publishRetiredSnapshot(lease)
    }

    private fun retirementForStop(): Retirement<NetworkValue>? =
        synchronized(lifecycleLock) {
            retiring ?: active?.let { lease ->
                active = null
                val previousPhase = lease.tunOpenPhase
                lease.tunOpenPhase = TunOpenPhase.RETIRED
                Retirement(
                    lease = lease,
                    reservationCleanup = when (previousPhase) {
                        TunOpenPhase.RESERVED, TunOpenPhase.PREPARING -> ReservationCleanup.MUST_CANCEL
                        TunOpenPhase.OPENING ->
                            ReservationCleanup.CANCEL_OR_PROVE_CONSUMED
                        TunOpenPhase.COMMITTED,
                        TunOpenPhase.RETIRED,
                        -> ReservationCleanup.NONE
                    },
                    openAttemptPending = previousPhase == TunOpenPhase.OPENING,
                ).also { retiring = it }
            }
        }

    private fun beginFailureRetirement(
        lease: Active<NetworkValue>,
        reservationCleanup: ReservationCleanup,
        exactTunCleanup: EstablishedTunProof?,
        unprovenTunGeneration: Long?,
    ): Retirement<NetworkValue> {
        val retirement = synchronized(lifecycleLock) {
            if (active === lease) active = null
            lease.tunOpenPhase = TunOpenPhase.RETIRED
            val existing = retiring
            check(existing == null || existing.lease === lease) {
                "physical underlay cleanup owner was replaced before retirement"
            }
            existing ?: Retirement(
                lease = lease,
                reservationCleanup = reservationCleanup,
            ).also { retiring = it }
        }
        synchronized(retirement.cleanupLock) {
            retirement.openAttemptPending = false
            if (!retirement.reservationCleanupResolved) {
                retirement.reservationCleanup = mergeReservationCleanup(
                    retirement.reservationCleanup,
                    reservationCleanup,
                )
            }
            if (exactTunCleanup != null) {
                retirement.exactTunCleanup = exactTunCleanup
                retirement.unprovenTunGeneration = null
            } else if (
                unprovenTunGeneration != null &&
                retirement.exactTunCleanup == null
            ) {
                retirement.unprovenTunGeneration = unprovenTunGeneration
            }
        }
        return retirement
    }

    private fun attemptRetirementCleanup(
        retirement: Retirement<NetworkValue>,
    ): Throwable? = synchronized(retirement.cleanupLock) {
        var failure: Throwable? = null
        if (retirement.coordinatorCleanupPending) {
            try {
                retirement.lease.coordinator.stopAndAwait()
                retirement.coordinatorCleanupPending = false
            } catch (cleanupFailure: Throwable) {
                failure = appendFailure(failure, cleanupFailure)
            }
        }

        if (retirement.reservationCleanup != ReservationCleanup.NONE) {
            try {
                val canceled = cancelTunGeneration(retirement.lease.reservation)
                val consumed = if (
                    !canceled &&
                    retirement.reservationCleanup ==
                    ReservationCleanup.CANCEL_OR_PROVE_CONSUMED
                ) {
                    tunSnapshot().pendingTunGeneration !=
                        retirement.lease.reservation.tunGeneration
                } else {
                    false
                }
                if (canceled || consumed) {
                    retirement.reservationCleanup = ReservationCleanup.NONE
                    retirement.reservationCleanupResolved = true
                } else {
                    error(
                        "physical underlay cleanup could not cancel its unconsumed " +
                            "TUN generation reservation",
                    )
                }
            } catch (cleanupFailure: Throwable) {
                failure = appendFailure(failure, cleanupFailure)
            }
        }

        retirement.exactTunCleanup?.let { proof ->
            try {
                val current = tunSnapshot()
                val exactDescriptor =
                    current.open &&
                        current.owner == proof.owner &&
                        current.tunGeneration == proof.tunGeneration
                if (exactDescriptor) {
                    closeEstablishedTun(proof)
                    retirement.exactTunCleanup = null
                } else if (current.hasClosingReceipt()) {
                    error(
                        "failed TUN cleanup retained a close receipt without an exact " +
                            "open owner-and-generation proof",
                    )
                } else {
                    retirement.exactTunCleanup = null
                    failure = appendFailure(
                        failure,
                        IllegalStateException(
                            "failed TUN cleanup refused to close a replacement " +
                                "owner or generation",
                        ),
                    )
                }
            } catch (cleanupFailure: Throwable) {
                failure = appendFailure(failure, cleanupFailure)
            }
        }

        retirement.unprovenTunGeneration?.let { expectedGeneration ->
            try {
                val current = tunSnapshot()
                when {
                    current.isFullyReleased() ->
                        retirement.unprovenTunGeneration = null
                    !current.open ->
                        error(
                            "failed TUN cleanup observed a closed descriptor with retained " +
                                "owner, generation, reservation, or close receipt",
                        )
                    current.tunGeneration != expectedGeneration ->
                        error(
                            "failed TUN cleanup cannot prove whether open generation " +
                                "${current.tunGeneration} replaced expected generation " +
                                expectedGeneration,
                        )
                    current.owner == null ->
                        error(
                            "failed TUN cleanup still has no exact owner for generation " +
                                expectedGeneration,
                        )
                    else -> {
                        val proof = EstablishedTunProof(
                            owner = current.owner,
                            tunGeneration = expectedGeneration,
                        )
                        closeEstablishedTun(proof)
                        retirement.unprovenTunGeneration = null
                    }
                }
            } catch (cleanupFailure: Throwable) {
                failure = appendFailure(failure, cleanupFailure)
            }
        }

        if (retirement.openAttemptPending) {
            failure = appendFailure(
                failure,
                IllegalStateException(
                    "physical underlay TUN open attempt has not finished cleanup",
                ),
            )
        }

        val complete =
            !retirement.coordinatorCleanupPending &&
                retirement.reservationCleanupResolved &&
                retirement.exactTunCleanup == null &&
                retirement.unprovenTunGeneration == null &&
                !retirement.openAttemptPending
        if (complete) {
            /*
             * Publish owner-free evidence before removing the last cleanup owner. Otherwise a
             * concurrent snapshot can observe active == null && retiring == null and resurrect the
             * previously committed ready snapshot until stop() reaches publishRetiredSnapshot().
             */
            val stopped = snapshotActive(retirement.lease).copy(
                running = false,
                ready = false,
                cleanupPending = false,
            )
            synchronized(lifecycleLock) {
                if (retiring === retirement) {
                    lastSnapshot = stopped
                    retiring = null
                }
            }
        }
        failure
    }

    private fun closeEstablishedTun(proof: EstablishedTunProof) {
        val beforeClose = tunSnapshot()
        check(
            beforeClose.open &&
                beforeClose.owner == proof.owner &&
                beforeClose.tunGeneration == proof.tunGeneration &&
                beforeClose.pendingTunGeneration == null &&
                (
                    !beforeClose.hasClosingReceipt() ||
                        (
                            beforeClose.closingOwner == proof.owner &&
                                beforeClose.closingTunGeneration == proof.tunGeneration &&
                                !beforeClose.closeAttemptInProgress
                        )
                ),
        ) {
            "failed TUN cleanup refused an inconsistent owner, generation, or close receipt"
        }
        check(closeTunOwner(proof.owner)) {
            "failed exact TUN establish could not close its descriptor"
        }
        val afterClose = tunSnapshot()
        check(
            (
                !afterClose.open ||
                    afterClose.owner != proof.owner ||
                    afterClose.tunGeneration != proof.tunGeneration
            ) &&
                afterClose.closingOwner == null &&
                afterClose.closingTunGeneration == null &&
                !afterClose.closeAttemptInProgress,
        ) {
            "failed exact TUN establish retained its descriptor or close receipt after cleanup"
        }
    }

    private fun publishRetiredSnapshot(lease: Active<NetworkValue>) {
        val stopped = snapshotActive(lease).copy(ready = false)
        synchronized(lifecycleLock) {
            if (active == null) lastSnapshot = stopped
        }
    }

    private fun mergeReservationCleanup(
        current: ReservationCleanup,
        incoming: ReservationCleanup,
    ): ReservationCleanup = when {
        current == ReservationCleanup.MUST_CANCEL ||
            incoming == ReservationCleanup.MUST_CANCEL ->
            ReservationCleanup.MUST_CANCEL
        current == ReservationCleanup.CANCEL_OR_PROVE_CONSUMED ||
            incoming == ReservationCleanup.CANCEL_OR_PROVE_CONSUMED ->
            ReservationCleanup.CANCEL_OR_PROVE_CONSUMED
        else -> ReservationCleanup.NONE
    }

    private fun appendFailure(
        current: Throwable?,
        added: Throwable,
    ): Throwable {
        if (current == null) return added
        if (current !== added) current.addSuppressed(added)
        return current
    }

    /**
     * A callback can withdraw the last route before a replacement network arrives. Android can
     * wake the recovery worker at precisely this point. Only the same registered attachment may
     * bridge that gap, never a failed clear, a stale binding, or an incomplete bootstrap.
     */
    private fun keepsAttachment(
        lease: Active<NetworkValue>,
        sample: AndroidPhysicalUnderlayCoordinatorEvidence<NetworkValue>,
    ): Boolean {
        if (sample.physicalEpoch != lease.physicalEpoch ||
            sample.monitorGeneration != lease.monitorGeneration ||
            sample.phase != AndroidPhysicalUnderlayCoordinatorPhase.ATTACHED ||
            !sample.registrationStartCompleted || !sample.registrationActive ||
            sample.registrationClosed || !sample.ownerAttached ||
            sample.failure != null || sample.registrationCleanupFailure != null
        ) return false
        val transaction = sample.transaction ?: return false
        return when (val phase = transaction.phase) {
            is AndroidUnderlayPhase.Ready -> transaction.ready
            is AndroidUnderlayPhase.Suspending,
            is AndroidUnderlayPhase.Applying,
            is AndroidUnderlayPhase.RollingBack,
            -> true
            is AndroidUnderlayPhase.Clearing ->
                phase.reason == AndroidUnderlayClearReason.NETWORK_LOST ||
                    phase.reason == AndroidUnderlayClearReason.NETWORK_INVALID
            is AndroidUnderlayPhase.Degraded ->
                transaction.stable && transaction.committedNetworkRevision == null &&
                    when (phase.failure.kind) {
                        AndroidUnderlayFailureKind.NETWORK_LOST,
                        AndroidUnderlayFailureKind.NETWORK_INVALID,
                        -> true
                        AndroidUnderlayFailureKind.EMPTY_DNS -> transaction.retry != null
                        else -> false
                    }
            AndroidUnderlayPhase.Idle,
            AndroidUnderlayPhase.Stopped,
            is AndroidUnderlayPhase.CleanupPending,
            -> false
        }
    }

    private fun snapshotActive(
        lease: Active<NetworkValue>,
        admitOpeningReady: Boolean = false,
    ): AndroidVpnPhysicalUnderlayRuntimeSnapshot {
        val first = lease.coordinator.snapshot()
        val routeLease = lease.coordinator.currentRouteLease(lease.routeOwner)
        val copiedRoute = routeLease?.let { route ->
            when (
                val use = lease.coordinator.useRouteLease(route) { committed ->
                    RouteCopy(
                        key = committed.key,
                        commitRevision = committed.commitRevision,
                        gateGeneration = route.gateGeneration,
                        dnsServers = committed.dnsServers.toList(),
                    )
                }
            ) {
                AndroidAppliedRouteLeaseUse.Rejected -> null
                is AndroidAppliedRouteLeaseUse.Accepted -> use.value
            }
        }
        val second = lease.coordinator.snapshot()
        val transaction = second.transaction
        @Suppress("UNCHECKED_CAST")
        val readyPhase =
            transaction?.phase as? AndroidUnderlayPhase.Ready<NetworkValue>
        val unchanged =
            first.phase == second.phase &&
                first.lastSourceRevision == second.lastSourceRevision &&
                first.transaction?.stateRevision == transaction?.stateRevision
        val exactReady =
            unchanged &&
                second.phase == AndroidPhysicalUnderlayCoordinatorPhase.ATTACHED &&
                second.registrationActive &&
                second.ownerAttached &&
                transaction != null &&
                transaction.stable &&
                transaction.ready &&
                readyPhase != null &&
                copiedRoute != null &&
                copiedRoute.key == readyPhase.committed.key &&
                copiedRoute.commitRevision == readyPhase.committed.commitRevision
        val openPhase: TunOpenPhase?
        val lifecycleCleanupPending: Boolean
        synchronized(lifecycleLock) {
            openPhase = lease.tunOpenPhase.takeIf { active === lease }
            lifecycleCleanupPending = retiring?.lease === lease
        }
        val lifecycleReady = openPhase == TunOpenPhase.COMMITTED ||
            (admitOpeningReady && openPhase == TunOpenPhase.OPENING)
        // An unchanged Ready state without a matching lease is a fault, not a handoff.
        val waitingForNetwork = openPhase == TunOpenPhase.COMMITTED && !exactReady &&
            (!unchanged || (readyPhase == null && copiedRoute == null)) &&
            keepsAttachment(lease, first) && keepsAttachment(lease, second)
        val coordinatorCleanupPending =
            second.phase == AndroidPhysicalUnderlayCoordinatorPhase.CLEANUP_PENDING ||
                second.registrationCleanupFailure != null ||
                transaction?.cleanupPending == true
        val transactionFailure = transaction?.lastFailure
        val registrationFailure = second.registrationCleanupFailure
        return AndroidVpnPhysicalUnderlayRuntimeSnapshot(
            running =
                lifecycleCleanupPending ||
                    coordinatorCleanupPending ||
                    (
                        second.registrationActive &&
                            (
                                second.phase ==
                                    AndroidPhysicalUnderlayCoordinatorPhase.BOOTSTRAP ||
                                    second.phase ==
                                    AndroidPhysicalUnderlayCoordinatorPhase.ATTACHED
                            )
                    ),
            ready = exactReady && lifecycleReady,
            waitingForNetwork = waitingForNetwork,
            cleanupPending = lifecycleCleanupPending || coordinatorCleanupPending,
            physicalEpoch = second.physicalEpoch,
            monitorGeneration = second.monitorGeneration,
            coordinatorPhase = second.phase,
            transactionStateRevision = transaction?.stateRevision,
            networkRevision = copiedRoute?.key?.networkRevision,
            commitRevision = copiedRoute?.commitRevision,
            routeGateGeneration = copiedRoute?.gateGeneration,
            networkHandle = copiedRoute?.key?.networkHandle,
            dnsServers = copiedRoute?.dnsServers.orEmpty(),
            failureStage = second.failure?.stage ?: registrationFailure?.stage,
            failureKind =
                second.failure?.type
                    ?: registrationFailure?.type
                    ?: transactionFailure?.kind?.name,
            failureDetail =
                second.failure?.detail
                    ?: registrationFailure?.detail
                    ?: transactionFailure?.detail,
            socketRouteTelemetry =
                lease.socketRouteTelemetry?.exactSocketRouteTelemetrySnapshot()
                    ?: AndroidExactSocketRouteTelemetrySnapshot.EMPTY,
        )
    }

    private fun claimOpenAttempt(): Active<NetworkValue> = synchronized(lifecycleLock) {
        val lease = checkNotNull(active) { "physical underlay runtime is inactive" }
        when (lease.tunOpenPhase) {
            TunOpenPhase.RESERVED -> lease.tunOpenPhase = TunOpenPhase.OPENING
            TunOpenPhase.PREPARING ->
                error("physical underlay bootstrap is still preparing")
            TunOpenPhase.OPENING ->
                error("physical underlay TUN open is already in progress")
            TunOpenPhase.COMMITTED ->
                error("physical underlay TUN is already committed")
            TunOpenPhase.RETIRED ->
                error("physical underlay runtime is inactive")
        }
        lease
    }

    private fun isCurrentOpening(expected: Active<NetworkValue>): Boolean =
        synchronized(lifecycleLock) {
            active === expected && expected.tunOpenPhase == TunOpenPhase.OPENING
        }

    private data class RouteCopy(
        val key: AndroidUnderlayKey,
        val commitRevision: Long,
        val gateGeneration: Long,
        val dnsServers: List<String>,
    )
}
