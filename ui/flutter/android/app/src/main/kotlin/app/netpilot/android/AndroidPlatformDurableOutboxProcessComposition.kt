package app.netpilot.android

import java.util.concurrent.Executor
import java.util.concurrent.RejectedExecutionException
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicReference

/**
 * One successor-wake capability shared by every durable Host worker.
 *
 * The nominal worker ports intentionally converge here so a handler factory cannot accidentally
 * construct Start, native, and permission workers with different in-memory schedulers.
 */
internal interface AndroidPlatformDurableOutboxSuccessorScheduler :
    AndroidPlatformStartPostCommitScheduler,
    AndroidPlatformReloadPostCommitScheduler,
    AndroidPlatformNativePostCommitScheduler,
    AndroidPlatformVpnPermissionPostCommitScheduler,
    AndroidPlatformPublishNotificationPostCommitScheduler,
    AndroidPlatformDelayedOutboxImmediateScheduler {
    override fun schedule(ticket: AndroidPlatformStatePostCommitWorkTicket)
}

/**
 * Builds every effect-kind handler around one Repository and one successor scheduler.
 *
 * Implementations are construction-only: they must not start threads or invoke external ports.
 * Any attempt to submit a successor during this callback fails because publication is still shut.
 */
internal fun interface AndroidPlatformDurableOutboxHandlerFactory {
    fun create(
        repository: AndroidPlatformStateRepository,
        successorScheduler: AndroidPlatformDurableOutboxSuccessorScheduler,
    ): Map<AndroidHostCommandEffectKind, AndroidPlatformOutboxClaimHandler>
}

/** Exact dependencies needed to create the control.v1 platform-state provider bundle. */
internal class AndroidPlatformDurableOutboxProviderBoundary internal constructor(
    val repository: AndroidPlatformStateRepository,
    val outboxScheduler: AndroidPlatformOutboxScheduler,
) {
    fun controlV1PlatformStateBundle(
        runtimeTunnelStatus: () -> AndroidTunnelRuntimeSnapshot,
        nativeRuntimeConfirmed: (AndroidTunnelSessionRef) -> Boolean,
        clock: () -> Long = System::currentTimeMillis,
        initialSmartRouting: Boolean = true,
    ): AndroidControlV1PlatformStateProviderBundle = controlV1PlatformStateBundleWithNativeTopology(
        runtimeTunnelStatus, nativeRuntimeConfirmed, clock, initialSmartRouting,
        nativeRuntimeTopology = null,
    )

    /** Optional one-attempt admission; existing provider entry points retain their exact defaults. */
    fun controlV1PlatformStateBundleWithExactAdmission(
        runtimeTunnelStatus: () -> AndroidTunnelRuntimeSnapshot,
        nativeRuntimeConfirmed: (AndroidTunnelSessionRef) -> Boolean,
        exactAdmissionGuard: AndroidExactHostAdmissionGuard,
        clock: () -> Long = System::currentTimeMillis,
        initialSmartRouting: Boolean = true,
    ): AndroidControlV1PlatformStateProviderBundle =
        AndroidControlV1PlatformStateProviderBundle.repositoryBacked(
            repository = repository,
            outboxScheduler = outboxScheduler,
            runtimeTunnelStatus = runtimeTunnelStatus,
            nativeRuntimeConfirmed = nativeRuntimeConfirmed,
            clock = clock,
            initialSmartRouting = initialSmartRouting,
            exactAdmissionGuard = exactAdmissionGuard,
        )

    /** Preserves the original connected-test ABI while production adds the typed recovery port. */
    fun controlV1PlatformStateBundleWithNativeTopology(
        runtimeTunnelStatus: () -> AndroidTunnelRuntimeSnapshot,
        nativeRuntimeConfirmed: (AndroidTunnelSessionRef) -> Boolean,
        clock: () -> Long = System::currentTimeMillis,
        initialSmartRouting: Boolean = true,
        nativeRuntimeTopology: AndroidPlatformNativeRuntimeTopologyObservationPort?,
    ): AndroidControlV1PlatformStateProviderBundle =
        AndroidControlV1PlatformStateProviderBundle.repositoryBacked(
            repository = repository,
            outboxScheduler = outboxScheduler,
            runtimeTunnelStatus = runtimeTunnelStatus,
            nativeRuntimeConfirmed = nativeRuntimeConfirmed,
            clock = clock,
            initialSmartRouting = initialSmartRouting,
            nativeRuntimeTopology = nativeRuntimeTopology,
        )
}

internal open class AndroidPlatformDurableOutboxCompositionException(
    message: String,
    cause: Throwable? = null,
) : IllegalStateException(message, cause)

/** A leaked construction-time successor port remains permanently fail-closed. */
internal class AndroidPlatformDurableOutboxNotPublishedException(
    message: String,
    cause: Throwable? = null,
) : AndroidPlatformDurableOutboxCompositionException(message, cause)

/** An injected executor attempted to execute durable claim/external work on the scheduling caller. */
internal class AndroidPlatformDurableOutboxSynchronousExecutionException : RejectedExecutionException(
    "durable outbox executor must not run claim or external work on the scheduling caller",
)

/**
 * Fully published process-level durable outbox graph.
 *
 * Construction closes the Repository -> pump -> async worker -> scheduler -> successor-handler
 * cycle without a mutable public setter. Handler creation sees only an unpublished successor gate.
 * The gate used by both directions is atomically published after exact effect-kind coverage, pump,
 * and asynchronous worker construction all succeed. The composer itself performs no process-start
 * scan or Store read as a construction side effect. The injected execution owner remains
 * caller-owned.
 */
internal class AndroidPlatformDurableOutboxProcessComposition private constructor(
    val scheduler: AndroidPlatformOutboxScheduler,
    val providerBoundary: AndroidPlatformDurableOutboxProviderBoundary,
    private val pump: AndroidPlatformOutboxPump,
    val coreRuntimeSnapshotStager: AndroidCoreRuntimeSnapshotStager,
    private val reservedStopPromoter: AndroidReservedStopPromoter,
) {
    /** Explicit process-start recovery boundary; Ready rows are only submitted asynchronously. */
    fun scanAndScheduleAtProcessStart(): AndroidPlatformOutboxProcessStartScan {
        reservedStopPromoter.promote(scheduleWake = false)
        return pump.scanAndScheduleAtProcessStart(
            AndroidPlatformOutboxPumpScheduler { ticket -> scheduler.schedule(ticket) },
        )
    }

    /** Closes the blocker-proof crash window before Core or idle-runtime process observation. */
    fun promoteReservedStopAtProcessStart(): AndroidReservedStopPromotionResult =
        reservedStopPromoter.promote(scheduleWake = false)

    /** Shared completion boundary for pump handlers and Service-owned native proof commits. */
    fun scanPostHandlerLifecycle() {
        reservedStopPromoter.promote()
        coreRuntimeSnapshotStager.promotePending()
    }

    /** Reconciliation committed a blocker proof outside an ordinary outbox handler. */
    fun promoteReservedStopAfterReconciliation(): Boolean =
        reservedStopPromoter.promote() is AndroidReservedStopPromotionResult.Promoted

    companion object {
        fun compose(
            repository: AndroidPlatformStateRepository,
            executor: Executor? = null,
            executionOwner: AndroidPlatformStateProcessOutboxExecutionOwner? = null,
            handlerFactory: AndroidPlatformDurableOutboxHandlerFactory,
            clock: () -> Long,
            leaseOwner: String,
            claimLeasePolicy: AndroidPlatformOutboxClaimLeasePolicy,
            recoveryWakeScheduler: AndroidPlatformDurableRecoveryWakeScheduler =
                AndroidPlatformNoOpDurableRecoveryWakeScheduler,
            pumpReporter: AndroidPlatformOutboxPumpReporter = AndroidPlatformOutboxPumpReporter {},
            asyncFailureReporter: AndroidPlatformAsyncOutboxFailureReporter =
                AndroidPlatformAsyncOutboxFailureReporter { _, _ -> },
        ): AndroidPlatformDurableOutboxProcessComposition {
            val publication = AtomicPublication()
            return try {
                val scheduler = AndroidPlatformOutboxScheduler(publication.claimWorker)
                val snapshotStager = AndroidCoreRuntimeSnapshotStager(
                    repository = repository,
                    outboxScheduler = scheduler,
                    clock = clock,
                )
                val reservedStopPromoter = AndroidReservedStopPromoter(
                    repository = repository,
                    outboxScheduler = scheduler,
                    clock = clock,
                )
                val handlers = completeHandlers(
                    handlerFactory.create(repository, publication.successorScheduler),
                )
                val pump = AndroidPlatformOutboxPump(
                    repository = repository,
                    claimCoordinator = AndroidPlatformOutboxClaimCoordinator(repository),
                    handlers = handlers,
                    clock = clock,
                    leaseOwner = leaseOwner,
                    claimLeasePolicy = claimLeasePolicy,
                    recoveryWakeScheduler = recoveryWakeScheduler,
                    reporter = pumpReporter,
                    postHandlerLifecycleScan = {
                        reservedStopPromoter.promote()
                        snapshotStager.promotePending()
                    },
                )
                require((executor == null) != (executionOwner == null)) {
                    "durable outbox composition requires exactly one execution owner"
                }
                val asyncWorker = executionOwner?.let { owner ->
                    AndroidPlatformAsyncOutboxClaimWorker(
                        executionOwner = owner,
                        delegate = pump,
                        failureReporter = asyncFailureReporter,
                    )
                } ?: AndroidPlatformAsyncOutboxClaimWorker(
                    executor = RejectCallerThreadExecutor(checkNotNull(executor)),
                    delegate = pump,
                    failureReporter = asyncFailureReporter,
                )
                val composition = AndroidPlatformDurableOutboxProcessComposition(
                    scheduler = scheduler,
                    providerBoundary = AndroidPlatformDurableOutboxProviderBoundary(
                        repository = repository,
                        outboxScheduler = scheduler,
                    ),
                    pump = pump,
                    coreRuntimeSnapshotStager = snapshotStager,
                    reservedStopPromoter = reservedStopPromoter,
                )
                // Publication is deliberately the final potentially stateful construction step.
                // Before this single CAS, both cyclic directions remain fail-closed.
                publication.publish(
                    PublishedWiring(
                        scheduler = scheduler,
                        claimWorker = asyncWorker,
                    ),
                )
                composition
            } catch (failure: Throwable) {
                publication.abort(failure)
                if (failure is AndroidPlatformDurableOutboxCompositionException) {
                    throw failure
                }
                throw AndroidPlatformDurableOutboxCompositionException(
                    "durable outbox process composition failed before publication",
                    failure,
                )
            }
        }

        private fun completeHandlers(
            supplied: Map<AndroidHostCommandEffectKind, AndroidPlatformOutboxClaimHandler>,
        ): Map<AndroidHostCommandEffectKind, AndroidPlatformOutboxClaimHandler> {
            val snapshot = supplied.toMap()
            val required = AndroidHostCommandEffectKind.entries.toSet()
            if (snapshot.keys != required) {
                val missing = (required - snapshot.keys)
                    .sortedBy(AndroidHostCommandEffectKind::wireValue)
                    .joinToString(",") { it.wireValue }
                val unexpected = (snapshot.keys - required)
                    .sortedBy(AndroidHostCommandEffectKind::wireValue)
                    .joinToString(",") { it.wireValue }
                throw AndroidPlatformDurableOutboxCompositionException(
                    "durable outbox handlers require exact all-or-nothing coverage" +
                        "; missing=[$missing]; unexpected=[$unexpected]",
                )
            }
            return snapshot
        }
    }
}

/** One atomic state is consulted by both sides of the otherwise cyclic graph. */
private class AtomicPublication {
    private val state = AtomicReference<PublicationState>(PublicationState.Building)

    val claimWorker = AndroidPlatformOutboxClaimWorker { ticket, wakeDrained ->
        wiring().claimWorker.wakeForDurableClaim(ticket, wakeDrained)
    }

    val successorScheduler = object : AndroidPlatformDurableOutboxSuccessorScheduler {
        override fun schedule(ticket: AndroidPlatformStatePostCommitWorkTicket) {
            wiring().scheduler.schedule(ticket)
        }
    }

    fun publish(wiring: PublishedWiring) {
        if (!state.compareAndSet(PublicationState.Building, PublicationState.Published(wiring))) {
            throw AndroidPlatformDurableOutboxCompositionException(
                "durable outbox composition publication raced or was already terminated",
            )
        }
    }

    fun abort(failure: Throwable) {
        state.compareAndSet(PublicationState.Building, PublicationState.Failed(failure))
    }

    private fun wiring(): PublishedWiring = when (val current = state.get()) {
        PublicationState.Building -> throw AndroidPlatformDurableOutboxNotPublishedException(
            "durable outbox composition is not published",
        )
        is PublicationState.Failed -> throw AndroidPlatformDurableOutboxNotPublishedException(
            "durable outbox composition failed and was never published",
            current.failure,
        )
        is PublicationState.Published -> current.wiring
    }
}

private sealed interface PublicationState {
    data object Building : PublicationState
    data class Published(val wiring: PublishedWiring) : PublicationState
    data class Failed(val failure: Throwable) : PublicationState
}

private data class PublishedWiring(
    val scheduler: AndroidPlatformOutboxScheduler,
    val claimWorker: AndroidPlatformOutboxClaimWorker,
)

/** Rejects direct executors before the pump can read, claim, or release an external capability. */
private class RejectCallerThreadExecutor(
    private val delegate: Executor,
) : Executor {
    override fun execute(command: Runnable) {
        val schedulingThread = Thread.currentThread()
        val submissionReturned = AtomicBoolean(false)
        try {
            delegate.execute {
                if (
                    Thread.currentThread() === schedulingThread &&
                    !submissionReturned.get()
                ) {
                    throw AndroidPlatformDurableOutboxSynchronousExecutionException()
                }
                command.run()
            }
        } finally {
            // A single-thread executor may legitimately queue a successor from its own worker and
            // run it later on that same thread. Only caller-thread execution before submit returns
            // is synchronous and therefore forbidden.
            submissionReturned.set(true)
        }
    }
}
