package app.netpilot.android

import android.content.Context
import android.net.VpnService
import android.os.Build
import io.nekohasekai.netpilot.Netpilot
import java.util.concurrent.CompletableFuture
import java.util.concurrent.Executors
import java.util.concurrent.ScheduledExecutorService
import java.util.concurrent.ThreadFactory
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicInteger
import java.util.concurrent.atomic.AtomicLong

/**
 * The complete process-owned durable Host graph shared by Activity and VPN Service entry points.
 *
 * The raw attachment Registry is deliberately not a public value. Callers can attach only through
 * [permissionRegistry], which re-validates publication and performs the Ready rescan. The
 * Repository and outbox scheduler exposed here are the exact instances held by [providerBoundary],
 * native Service admission, delayed native retry, and process-start recovery.
 */
internal class AndroidPlatformStateProcessComposition internal constructor(
    val repository: AndroidPlatformStateRepository,
    val nativeRuntimeProcessEpoch: AndroidPlatformNativeRuntimeProcessEpoch?,
    val nativeRuntimeProofStore: AndroidPlatformNativeRuntimeProofStore?,
    val durableRecoveryWakeScheduler: AndroidPlatformDurableRecoveryWakeScheduler,
    val coreExecutableArtifactSnapshot: AndroidCoreExecutableArtifactSnapshotPort?,
    private val outbox: AndroidPlatformDurableOutboxProcessComposition,
    permissionRegistryOwner: AndroidPlatformActivityVpnPermissionAttachmentRegistryOwner,
    private val permissionReadyRescanScheduler:
        AndroidPlatformStateProcessPermissionReadyRescanScheduler,
    permissionFrameworkHandoff: AndroidPlatformOutboxThreadHandoff,
    private val nativeServiceAdmission: AndroidPlatformNativeServiceAdmission,
    val nativeDelayedRetryScheduler: AndroidPlatformNativeRetryScheduler,
    val processStartRecovery: AndroidPlatformOutboxProcessRecoveryStart,
    private val processReconciliation: AndroidPlatformOutboxProcessReconciliation,
    private val idleNativeRuntimeRecovery: AndroidPlatformIdleNativeRuntimeRecoveryPort? = null,
    private val ownerFreeStopProcessStartConvergence:
        AndroidOwnerFreeStopProcessStartConvergencePort? = null,
    private val decisionCacheExpiry: AndroidDecisionCacheExpiryCoordinator? = null,
    val nativeRuntimeTopology: AndroidPlatformNativeRuntimeTopologyObservationPort? = null,
    val nativeRuntimeActivation: AndroidPlatformNativeRuntimeActivation? = null,
) {
    private val durableAuthorityRecovery = lazy(LazyThreadSafetyMode.SYNCHRONIZED) {
        AndroidPlatformDurableAuthorityRecoverySingleFlight()
    }
    private val recoveryReadyScanner = AndroidPlatformIdleRuntimeRecoveryReadyScanner(
        recovery = idleNativeRuntimeRecovery,
        readyScan = outbox::scanAndScheduleAtProcessStart,
        ownerFreeStopConvergence = ownerFreeStopProcessStartConvergence,
    )
    val processStartScan: AndroidPlatformOutboxProcessStartScan
        get() = processStartRecovery.readyScan

    val outboxScheduler: AndroidPlatformOutboxScheduler
        get() = outbox.scheduler

    val coreRuntimeSnapshotStager: AndroidCoreRuntimeSnapshotStager
        get() = outbox.coreRuntimeSnapshotStager

    val providerBoundary: AndroidPlatformDurableOutboxProviderBoundary
        get() = outbox.providerBoundary

    /**
     * Worker-safe synchronous recovery against this composition's exact Repository and outbox.
     * Ready rows are scanned and scheduled first; one exact Claimed/Unknown reconciliation pass
     * then completes on the caller before this method returns.
     */
    fun recoverDurableAuthorityNow(): AndroidPlatformOutboxProcessRecoveryNow {
        val recovered = durableAuthorityRecovery.value.recover {
            decisionCacheExpiry?.reconcile()
            processReconciliation.recoverNow(::synthesizeIdleRecoveryThenScanReady)
        }
        resolveDirectRecoveryWorkManagerBarrierIfNativeConverged(repository)
        return recovered
    }

    fun reconcileDecisionCacheExpiry(
        target: AndroidPlatformDecisionCacheExpiryWakeTarget,
    ): AndroidDecisionCacheExpiryReconcileResult =
        decisionCacheExpiry?.reconcile(target)
            ?: throw IllegalStateException("decision-cache expiry maintenance is unavailable")

    /**
     * Service two-phase recovery seam. It performs only the synchronous detached-owner Host CAS;
     * the caller must complete Service attach/foreground before invoking full Ready recovery.
     */
    fun ensureIdleNativeRuntimeRecoveryObligation():
        AndroidPlatformIdleNativeRuntimeRecoveryResult =
        convergeOwnerFreeStopAroundIdleRecovery(
            recovery = idleNativeRuntimeRecovery,
            ownerFreeStopConvergence = ownerFreeStopProcessStartConvergence,
        )

    private fun synthesizeIdleRecoveryThenScanReady(): AndroidPlatformOutboxProcessStartScan {
        return recoveryReadyScanner.scan()
    }

    internal fun closeDurableAuthorityRecoveryForTests() {
        if (
            durableAuthorityRecovery.isInitialized() &&
            !durableAuthorityRecovery.value.closeForTests()
        ) {
            error("durable Authority recovery owner did not terminate during test close")
        }
    }

    internal fun closePermissionReadyRescanForTests() {
        if (!permissionReadyRescanScheduler.closeForTests()) {
            error("permission Ready rescan owner did not terminate during test close")
        }
    }

    val permissionRegistry = AndroidPlatformStateProcessPermissionRegistry(
        owner = permissionRegistryOwner,
        outbox = outbox,
        rescanScheduler = permissionReadyRescanScheduler,
        frameworkHandoff = permissionFrameworkHandoff,
    )

    init {
        check((nativeRuntimeProcessEpoch == null) == (nativeRuntimeProofStore == null)) {
            "native runtime process identity and proof Store must be published together"
        }
        check(providerBoundary.repository === repository) {
            "durable Host provider boundary does not share the process Repository"
        }
        check(providerBoundary.outboxScheduler === outboxScheduler) {
            "durable Host provider boundary does not share the process outbox scheduler"
        }
        check(processStartRecovery.reconciliationScheduled) {
            "durable Host process composition omitted process-start reconciliation"
        }
    }

    /**
     * The only supported Service-side native executor construction path.
     *
     * Every current Service lease may bind its own native adapter, but admission, the worker's
     * authoritative re-read, post-commit wakes, and delayed retries are permanently closed over
     * this composition's single Repository and outbox scheduler.
     */
    fun nativeServiceCommandExecutor(
        nativeEffectPort: AndroidPlatformNativeEffectPort,
        timeSource: AndroidPlatformNativeTimeSource,
    ): AndroidPlatformNativeServiceCommandExecutor = AndroidPlatformNativeServiceCommandExecutor(
        admission = nativeServiceAdmission,
        nativeWorker = AndroidPlatformNativeOutboxWorker(
            repository = repository,
            native = nativeEffectPort,
            scheduler = AndroidPlatformNativePostCommitScheduler(outboxScheduler::schedule),
            retryScheduler = nativeDelayedRetryScheduler,
            timeSource = timeSource,
            artifactReissuer = coreExecutableArtifactSnapshot?.let(::AndroidPreparedNativeArtifactReissuer),
            postCommitLifecycleScan = {
                outbox.scanPostHandlerLifecycle()
                resolveDirectRecoveryWorkManagerBarrierIfNativeConverged(repository)
            },
        ),
    )
}

/**
 * Narrow lifecycle-facing Registry surface.
 *
 * Keeping this seam independent from the complete process composition lets the Activity lifecycle
 * prove callback-loss recovery against an exact attachment without gaining access to Repository,
 * outbox, or native-runtime internals.
 */
internal interface AndroidPlatformActivityVpnPermissionLifecycleRegistry {
    fun stage(
        launchEligible: () -> Boolean = { true },
        launcher: AndroidActivityVpnPermissionLauncher,
    ): AndroidPlatformActivityVpnPermissionLifecycleStagedAttachment

    fun restageForeground(
        previous: AndroidPlatformActivityVpnPermissionAttachment,
        launchEligible: () -> Boolean,
        launcher: AndroidActivityVpnPermissionLauncher,
    ): AndroidPlatformActivityVpnPermissionLifecycleStagedAttachment? = null
}

internal interface AndroidPlatformActivityVpnPermissionLifecycleStagedAttachment {
    val attachment: AndroidPlatformActivityVpnPermissionAttachment

    fun activate(): AndroidPlatformActivityVpnPermissionLifecycleActiveAttachment
}

internal interface AndroidPlatformActivityVpnPermissionLifecycleActiveAttachment {
    val attachment: AndroidPlatformActivityVpnPermissionAttachment

    fun deactivate(): Boolean

    fun reactivate(): CompletableFuture<AndroidPlatformOutboxProcessStartScan>?
}

/** One Activity attachment plus Ready-row rescans for each foreground launch-eligibility epoch. */
internal class AndroidPlatformStateProcessPermissionAttachment internal constructor(
    override val attachment: AndroidPlatformActivityVpnPermissionAttachment,
    val readyRescan: CompletableFuture<AndroidPlatformOutboxProcessStartScan>,
    private val rescanAction: () -> CompletableFuture<AndroidPlatformOutboxProcessStartScan>,
) : AndroidPlatformActivityVpnPermissionLifecycleActiveAttachment {
    /** Revokes launch eligibility while preserving callback correlation across Activity pause. */
    override fun deactivate(): Boolean = attachment.deactivate()

    /**
     * Restores launch eligibility after a later `onResume`. Null means it was already active and
     * no duplicate Store scan was submitted.
     */
    override fun reactivate(): CompletableFuture<AndroidPlatformOutboxProcessStartScan>? =
        when (attachment.activate()) {
            AndroidPlatformActivityVpnPermissionActivationResult.Activated -> rescanAction()
            AndroidPlatformActivityVpnPermissionActivationResult.AlreadyActive -> null
            AndroidPlatformActivityVpnPermissionActivationResult.StaleAttachment ->
                error("VPN permission Activity attachment became stale before reactivation")
        }
}

/**
 * Callback-capable, launch-ineligible Activity attachment created before `super.onCreate`.
 *
 * The Activity may call [AndroidPlatformActivityVpnPermissionAttachment.resume] on [attachment]
 * to adopt an already Claimed durable request before Android restores a callback. [activate] is
 * a one-shot first-`onResume` boundary; only it publishes launch readiness and schedules the
 * Ready-row rescan. Later pause/resume epochs use
 * [AndroidPlatformStateProcessPermissionAttachment.reactivate].
 */
internal class AndroidPlatformStateProcessStagedPermissionAttachment internal constructor(
    override val attachment: AndroidPlatformActivityVpnPermissionAttachment,
    private val activateAction: () -> AndroidPlatformStateProcessPermissionAttachment,
) : AndroidPlatformActivityVpnPermissionLifecycleStagedAttachment {
    private val activated = AtomicBoolean(false)

    override fun activate(): AndroidPlatformStateProcessPermissionAttachment {
        check(activated.compareAndSet(false, true)) {
            "VPN permission Activity attachment was already activated"
        }
        return activateAction()
    }
}

/**
 * Published-only process Registry facade.
 *
 * The initial process scan can observe a Ready permission effect before any Activity exists. Its
 * asynchronous readiness failure correctly releases the in-memory wake token, but the durable row
 * remains Ready. Attaching therefore submits one bounded complete-Authority rescan to its dedicated
 * process-owned exact rescan owner after the raw Registry is ready. The Activity call stack performs
 * no Store read. The rescan never claims an effect itself; the ordinary scheduler and pump keep
 * sole claim authority. A failed wake-hint rescan is observable but retains the valid attachment.
 */
internal class AndroidPlatformStateProcessPermissionRegistry internal constructor(
    private val owner: AndroidPlatformActivityVpnPermissionAttachmentRegistryOwner,
    private val outbox: AndroidPlatformDurableOutboxProcessComposition,
    private val rescanScheduler: AndroidPlatformStateProcessPermissionReadyRescanScheduler,
    private val frameworkHandoff: AndroidPlatformOutboxThreadHandoff,
) : AndroidPlatformActivityVpnPermissionLifecycleRegistry {
    /**
     * Stages callback correlation without allowing a new framework permission launch or touching
     * the Store. The caller activates only after the Activity framework creation boundary.
     */
    override fun stage(
        launchEligible: () -> Boolean,
        launcher: AndroidActivityVpnPermissionLauncher,
    ): AndroidPlatformStateProcessStagedPermissionAttachment {
        val attachment = owner.requirePublished().stageAttachment(
            AndroidPlatformThreadHandoffVpnPermissionLauncher(
                delegate = launcher,
                handoff = frameworkHandoff,
                launchEligible = launchEligible,
            ),
            launchEligible = launchEligible,
        )
        return stagedAttachment(attachment)
    }

    override fun restageForeground(
        previous: AndroidPlatformActivityVpnPermissionAttachment,
        launchEligible: () -> Boolean,
        launcher: AndroidActivityVpnPermissionLauncher,
    ): AndroidPlatformStateProcessStagedPermissionAttachment? {
        val attachment = owner.requirePublished().restageForegroundAttachment(
            previous = previous,
            launcher = AndroidPlatformThreadHandoffVpnPermissionLauncher(
                delegate = launcher,
                handoff = frameworkHandoff,
                launchEligible = launchEligible,
            ),
            launchEligible = launchEligible,
        ) ?: return null
        return stagedAttachment(attachment)
    }

    private fun stagedAttachment(
        attachment: AndroidPlatformActivityVpnPermissionAttachment,
    ): AndroidPlatformStateProcessStagedPermissionAttachment =
        AndroidPlatformStateProcessStagedPermissionAttachment(attachment) {
            check(
                attachment.activate() ==
                    AndroidPlatformActivityVpnPermissionActivationResult.Activated,
            ) {
                "staged VPN permission Activity attachment is stale or already active"
            }
            AndroidPlatformStateProcessPermissionAttachment(
                attachment = attachment,
                readyRescan = rescanScheduler.submit(outbox::scanAndScheduleAtProcessStart),
                rescanAction = {
                    rescanScheduler.submit(outbox::scanAndScheduleAtProcessStart)
                },
            )
        }

    fun attach(
        launchEligible: () -> Boolean = { true },
        launcher: AndroidActivityVpnPermissionLauncher,
    ): AndroidPlatformStateProcessPermissionAttachment =
        stage(launchEligible, launcher).activate()
}

/** One owned Store returned by a process-runtime factory. */
internal class AndroidPlatformStateProcessStoreHandle(
    val store: AndroidPlatformStateStore,
    val nativeRuntimeProofStore: AndroidPlatformNativeRuntimeProofStore? =
        store as? AndroidPlatformNativeRuntimeProofStore,
	val routingPolicyHandoffStore: AndroidRoutingPolicyAuthorityHandoffStore? =
		store as? AndroidRoutingPolicyAuthorityHandoffStore,
    internal val close: () -> Unit = store::close,
)

internal fun interface AndroidPlatformStateProcessStoreFactory<ContextRef> {
    fun open(context: ContextRef): AndroidPlatformStateProcessStoreHandle
}

/**
 * Process-owned background execution resources.
 *
 * The delayed timer transports wake hints only. The bounded, replaceable claim/reconciliation
 * owner and timer remain private to this handle and close together on construction failure/reset.
 */
internal class AndroidPlatformStateProcessAsyncHandle(
    val outboxExecutionOwner: AndroidPlatformStateProcessOutboxExecutionOwner,
    val delayedRetryTimer: AndroidPlatformDelayedOutboxTimer,
    private val closeAction: () -> Unit,
) {
    private val closed = AtomicBoolean(false)

    fun close() {
        if (closed.compareAndSet(false, true)) closeAction()
    }
}

internal fun interface AndroidPlatformStateProcessAsyncFactory {
    fun open(): AndroidPlatformStateProcessAsyncHandle
}

/**
 * Creates the one process-wide persistent native-recovery wake scheduler during graph bootstrap.
 * A factory keeps Android WorkManager construction outside the pure builder's default JVM path.
 */
internal fun interface AndroidPlatformStateProcessRecoveryWakeSchedulerFactory<ContextRef> {
    fun create(context: ContextRef): AndroidPlatformDurableRecoveryWakeScheduler
}

/**
 * Creates a fresh one-shot nine-kind handler factory for every composition attempt.
 * [nativeTopology] is always non-null; compositions without native evidence receive Unknown-only
 * fail-closed observation.
 */
internal fun interface AndroidPlatformDurableHostOutboxHandlerFactoryProvider {
    fun create(
        permissionHandlerFactory: AndroidPlatformVpnPermissionOutboxHandlerFactory,
        delayedRetryTimer: AndroidPlatformDelayedOutboxTimer,
        nativeTopology: AndroidPlatformNativeRuntimeTopologyObservationPort,
    ): AndroidPlatformDurableOutboxHandlerFactory
}

/** Pure-JVM compositions have no native evidence and must never infer an owner topology. */
private val FAIL_CLOSED_NATIVE_RUNTIME_TOPOLOGY =
    AndroidPlatformNativeRuntimeTopologyObservationPort {
        AndroidPlatformNativeRuntimeTopologyObservation.Unknown(
            externalWitnessID = "native-topology:jvm-runtime-unavailable",
            detail = "native runtime topology is unavailable in this composition",
        )
    }

/**
 * Injectable composition seam that proves reconciliation receives the already-published process
 * Repository, ordinary outbox scheduler, execution owner, and timer instead of constructing a
 * second authority graph or background pool.
 */
internal fun interface AndroidPlatformStateProcessReconciliationFactory {
    fun create(
        repository: AndroidPlatformStateRepository,
        outboxScheduler: AndroidPlatformOutboxScheduler,
        executionOwner: AndroidPlatformStateProcessOutboxExecutionOwner,
        timer: AndroidPlatformDelayedOutboxTimer,
        claimSupersessionPolicy: AndroidPlatformOutboxClaimSupersessionPolicy,
    ): AndroidPlatformOutboxProcessReconciliation
}

internal fun interface AndroidPlatformIdleNativeRuntimePermissionFenceFactory {
    fun create(
        repository: AndroidPlatformStateRepository,
        outboxScheduler: AndroidPlatformOutboxScheduler,
    ): AndroidPlatformIdleNativeRuntimePermissionFence
}

/**
 * Production-only native runtime dependencies owned by the same Linux process as this graph.
 *
 * The configuration carries no Store instance. The builder must obtain the narrow proof port from
 * the already-opened [AndroidPlatformStateProcessStoreHandle], which prevents reconciliation and
 * Service dispatch from silently opening a second SQLite authority.
 */
internal data class AndroidPlatformStateProcessNativeRuntimeConfiguration(
    val processEpoch: AndroidPlatformNativeRuntimeProcessEpoch,
    val resourceEvidence: AndroidPlatformNativeRuntimeResourceEvidenceProvider,
    val nativeWorker: AndroidTunnelNativeDispatcher,
    val activationWitness: () -> String,
    val liveWitness: AndroidPlatformNativeRuntimeLiveWitnessFactory,
)

/** Converts the narrow native proof fact into the generic nine-kind observation contract. */
internal class AndroidPlatformNativeRuntimeStoreAuthoritativeObservationPort(
    private val observeNative: (
        AndroidPlatformOutboxObservationRequest,
    ) -> AndroidPlatformNativeRuntimeProofObservation,
) : AndroidPlatformNativeRuntimeAuthoritativeObservationPort {
    constructor(observer: AndroidPlatformNativeRuntimeStoreObserver) : this(observer::observe)

    override fun observe(
        request: AndroidPlatformOutboxObservationRequest,
    ): AndroidPlatformOutboxAuthoritativeObservation = when (val result = observeNative(request)) {
        is AndroidPlatformNativeRuntimeProofObservation.Applied -> {
            when (request.effect.kind) {
                AndroidHostCommandEffectKind.StartNativeTunnel,
                AndroidHostCommandEffectKind.ReloadNativeTunnel,
                AndroidHostCommandEffectKind.RollbackNativeTunnel,
                -> AndroidPlatformOutboxAuthoritativeObservation.Applied(
                    externalWitnessID = result.externalWitnessID,
                    desiredArtifact = request.effect.desiredArtifact,
                    nativeRuntimeFence = result.commitFence,
                )
                AndroidHostCommandEffectKind.StopNativeTunnel,
                AndroidHostCommandEffectKind.CleanupSupersededTunnel,
                -> AndroidPlatformOutboxAuthoritativeObservation.Applied(
                    externalWitnessID = result.externalWitnessID,
                    cleanupTarget = request.effect.cleanupTarget,
                    nativeRuntimeFence = result.commitFence,
                )
                else -> error("native proof observer received a non-native effect")
            }
        }
        is AndroidPlatformNativeRuntimeProofObservation.Failed ->
            AndroidPlatformOutboxAuthoritativeObservation.FailedTerminal(
                externalWitnessID = result.externalWitnessID,
                detail = result.detail,
                nativeOwnerObservation = result.nativeOwnerObservation,
                nativeRuntimeFence = result.commitFence,
            )
        is AndroidPlatformNativeRuntimeProofObservation.NotObserved ->
            AndroidPlatformOutboxAuthoritativeObservation.NotApplied(
                externalWitnessID = result.externalWitnessID,
                nativeRuntimeFence = result.commitFence,
            )
        is AndroidPlatformNativeRuntimeProofObservation.RuntimeLost -> {
            if (
                result.commitFence?.confirmsInterruptedStart(request.effect.kind, request.effect.commandRef.operation) == true
            ) {
                // A user Start which consumed its entire process boundary is not
                // safe or useful to replay automatically. The new process and
                // exact empty-runtime fence prove that its desired owner is no
                // longer applied; terminate it so the UI can retry explicitly.
                AndroidPlatformOutboxAuthoritativeObservation.FailedTerminal(
                    externalWitnessID = result.externalWitnessID,
                    detail = result.detail,
                    nativeOwnerObservation =
                        AndroidHostCommandNativeOwnerObservation.DesiredOwnerNotApplied,
                    nativeRuntimeFence = result.commitFence,
                )
            } else {
                AndroidPlatformOutboxAuthoritativeObservation.RuntimeLost(
                    externalWitnessID = result.externalWitnessID,
                    detail = result.detail,
                    nativeRuntimeFence = result.commitFence,
                )
            }
        }
        is AndroidPlatformNativeRuntimeProofObservation.Unknown ->
            AndroidPlatformOutboxAuthoritativeObservation.StillUnknown(
                externalWitnessID = result.externalWitnessID,
                detail = result.detail,
                nativeRuntimeFence = result.commitFence,
            )
    }
}

internal data class AndroidPlatformStateProcessNativeRuntimeBoundary(
    val processEpoch: AndroidPlatformNativeRuntimeProcessEpoch,
    val proofStore: AndroidPlatformNativeRuntimeProofStore,
    val observationPort: AndroidPlatformNativeRuntimeAuthoritativeObservationPort,
    val topologyObservationPort: AndroidPlatformNativeRuntimeTopologyObservationPort,
    val activation: AndroidPlatformNativeRuntimeActivation? = null,
)

/** Activates and wires the narrow native boundary before any Host recovery scan is allowed. */
internal class AndroidPlatformStateProcessNativeRuntimeBootstrap(
    private val configuration: AndroidPlatformStateProcessNativeRuntimeConfiguration,
    private val clock: () -> Long,
) {
    fun activate(
        storeHandle: AndroidPlatformStateProcessStoreHandle,
    ): AndroidPlatformStateProcessNativeRuntimeBoundary {
        val proofStore = checkNotNull(storeHandle.nativeRuntimeProofStore) {
            "production platform-state Store omitted its native runtime proof port"
        }
        val now = clock()
        check(now > 0) { "native runtime process activation clock is invalid" }
        val activation = proofStore.activateProcess(
            processEpoch = configuration.processEpoch,
            nowUnixMs = now,
            externalWitnessID = configuration.activationWitness(),
        )
        val live = AndroidPlatformNativeRuntimeLiveSnapshotAdapter(
            currentProcessEpoch = configuration.processEpoch,
            store = proofStore,
            resourceEvidence = configuration.resourceEvidence,
            nativeWorker = configuration.nativeWorker,
            timeSource = AndroidPlatformNativeRuntimeReceiptTimeSource(clock),
            witnessFactory = configuration.liveWitness,
        )
        val observer = AndroidPlatformNativeRuntimeStoreAuthoritativeObservationPort(
            AndroidPlatformNativeRuntimeStoreObserver(proofStore, live),
        )
        val topologyObserver = AndroidPlatformNativeRuntimeTopologyObserver(proofStore, live)
        return AndroidPlatformStateProcessNativeRuntimeBoundary(
            processEpoch = configuration.processEpoch,
            proofStore = proofStore,
            observationPort = observer,
            topologyObservationPort = topologyObserver,
            activation = activation,
        )
    }
}

/**
 * Pure Kotlin/Java builder for one complete durable Host process composition.
 *
 * Its dependencies are all injectable so JVM tests can prove the construction protocol without an
 * Android Context or framework mock. The VPN permission Registry is staged while the nine-kind
 * graph is built, published only after outbox publication succeeds, and aborted on every later
 * failure. The explicit Ready scan and first asynchronous reconciliation submission are part of
 * construction: either failure prevents caching and closes reconciliation, background resources,
 * and Store in ownership order.
 */
internal class AndroidPlatformStateProcessCompositionBuilder<ContextRef>(
    private val storeFactory: AndroidPlatformStateProcessStoreFactory<ContextRef>,
    private val asyncFactory: AndroidPlatformStateProcessAsyncFactory,
    private val handlerFactoryProvider: AndroidPlatformDurableHostOutboxHandlerFactoryProvider,
    private val recoveryWakeSchedulerFactory:
        AndroidPlatformStateProcessRecoveryWakeSchedulerFactory<ContextRef> =
        AndroidPlatformStateProcessRecoveryWakeSchedulerFactory {
            AndroidPlatformNoOpDurableRecoveryWakeScheduler
        },
    private val permissionThreadHandoffFactory: () -> AndroidPlatformOutboxThreadHandoff,
    private val clock: () -> Long,
    private val authorityPublicationObserver:
        AndroidPlatformStateAuthorityPublicationObserver =
        AndroidNoOpPlatformStateAuthorityPublicationObserver,
    private val authorityPublicationFailureReporter:
        AndroidPlatformStateAuthorityPublicationFailureReporter =
        AndroidPlatformStateAuthorityPublicationFailureReporter {},
    private val leaseOwner: String,
    private val claimLeasePolicy: AndroidPlatformOutboxClaimLeasePolicy,
    private val pumpReporter: AndroidPlatformOutboxPumpReporter = AndroidPlatformOutboxPumpReporter {},
    private val asyncFailureReporter: AndroidPlatformAsyncOutboxFailureReporter =
        AndroidPlatformAsyncOutboxFailureReporter { _, _ -> },
    private val retryReporter: AndroidPlatformDelayedOutboxRetryReporter =
        AndroidPlatformDelayedOutboxRetryReporter { _, _, _ -> },
    private val permissionReadyRescanReporter:
        AndroidPlatformStateProcessPermissionReadyRescanReporter =
        AndroidPlatformStateProcessPermissionReadyRescanReporter {},
    private val permissionReadyRescanSchedulerFactory:
        AndroidPlatformPermissionReadyRescanSchedulerFactory =
        AndroidPlatformPermissionReadyRescanSchedulerFactory { reporter ->
            AndroidPlatformStateProcessPermissionReadyRescanScheduler(reporter = reporter)
        },
    private val reconciliationObservationPorts:
        AndroidPlatformOutboxAuthoritativeObservationPorts =
        AndroidPlatformOutboxAuthoritativeObservationPorts.failClosed(),
    private val reconciliationReporter: AndroidPlatformOutboxReconciliationScheduleReporter =
        AndroidPlatformOutboxReconciliationScheduleReporter { _, _ -> },
    private val reconciliationFailureReporter:
        AndroidPlatformOutboxReconciliationScheduleFailureReporter =
        AndroidPlatformOutboxReconciliationScheduleFailureReporter { _, _ -> },
    private val reconciliationBudgetReporter: AndroidPlatformOutboxReconciliationBudgetReporter =
        AndroidPlatformOutboxReconciliationBudgetReporter { _, _ -> },
    private val reconciliationFactory: AndroidPlatformStateProcessReconciliationFactory? = null,
    private val nativeRuntimeConfiguration:
        AndroidPlatformStateProcessNativeRuntimeConfiguration? = null,
    private val processStartCoreArtifactSnapshot: AndroidCoreExecutableArtifactSnapshotPort? = null,
    private val decisionCacheExpiryCore: AndroidDecisionCacheExpiryCorePort? = null,
	private val routingPolicyMigrationCore: AndroidControlV1CoreRuntimeOperations? = null,
    private val vpnPermissionCallbackMailbox: AndroidPlatformVpnPermissionCallbackMailbox =
        AndroidPlatformVpnPermissionCallbackMailbox(),
    private val idleNativeRuntimePermissionFenceFactory:
        AndroidPlatformIdleNativeRuntimePermissionFenceFactory =
        AndroidPlatformIdleNativeRuntimePermissionFenceFactory { _, _ ->
            AndroidPlatformIdleNativeRuntimePermissionFence { true }
        },
) {
    fun build(context: ContextRef): AndroidPlatformStateProcessCompositionHandle {
        val storeHandle = storeFactory.open(context)
        var asyncHandle: AndroidPlatformStateProcessAsyncHandle? = null
        var reconciliationHandle: AndroidPlatformOutboxProcessReconciliation? = null
        var permissionReadyRescanSchedulerHandle:
            AndroidPlatformStateProcessPermissionReadyRescanScheduler? = null
        val permissionOwner = AndroidPlatformActivityVpnPermissionAttachmentRegistryOwner()
        try {
			if (routingPolicyMigrationCore != null) {
				AndroidRoutingPolicyAuthorityMigrationCoordinator(
					handoffStore = checkNotNull(storeHandle.routingPolicyHandoffStore) {
						"production platform-state Store omitted its routing-policy handoff port"
					},
					core = routingPolicyMigrationCore,
					clock = clock,
				).converge()
			}
            val nativeRuntime = activateNativeRuntime(storeHandle)
            val repository = AndroidPlatformStateRepository(
                store = storeHandle.store,
                publicationObserver = authorityPublicationObserver,
                publicationFailureReporter = authorityPublicationFailureReporter,
            )
            val recoveryWakeScheduler = recoveryWakeSchedulerFactory.create(context)
            val ownedAsync = asyncFactory.open()
            asyncHandle = ownedAsync
            val handoff = permissionThreadHandoffFactory()
            val permissionFactory = AndroidPlatformVpnPermissionOutboxHandlerFactory {
                    suppliedRepository,
                    successorScheduler,
                ->
                if (suppliedRepository !== repository) {
                    throw AndroidPlatformDurableOutboxCompositionException(
                        "VPN permission handler received a second process Repository",
                    )
                }
                val registry = permissionOwner.stage(
                    AndroidPlatformActivityVpnPermissionAttachmentRegistry(
                        broker = AndroidActivityVpnPermissionBroker(repository, clock),
                        settlementWorker = AndroidPlatformVpnPermissionResultSettlementWorker(
                            repository,
                            successorScheduler,
                        ),
                        clock = clock,
                        callbackMailbox = vpnPermissionCallbackMailbox,
                    ),
                )
                AndroidPlatformActivityVpnPermissionOutboxHandler(registry)
            }
            val handlerFactory = handlerFactoryProvider.create(
                permissionFactory,
                ownedAsync.delayedRetryTimer,
                nativeRuntime?.topologyObservationPort ?: FAIL_CLOSED_NATIVE_RUNTIME_TOPOLOGY,
            )
            val outbox = AndroidPlatformDurableOutboxProcessComposition.compose(
                repository = repository,
                executionOwner = ownedAsync.outboxExecutionOwner,
                handlerFactory = handlerFactory,
                clock = clock,
                leaseOwner = nativeRuntime?.processEpoch?.leaseOwner() ?: leaseOwner,
                claimLeasePolicy = claimLeasePolicy,
                recoveryWakeScheduler = recoveryWakeScheduler,
                pumpReporter = pumpReporter,
                asyncFailureReporter = asyncFailureReporter,
            )
            outbox.promoteReservedStopAtProcessStart()
            // Upgrade-only metadata convergence. It accepts an exact retained completed Stop,
            // never process-local resource absence, and cannot enqueue or reissue business work.
            repository.applyAuthorityTransition(AndroidPlatformStoppedRuntimeRecoveryPolicy::reconcileLegacy)
            val coreLineageFailClosedStopper = AndroidCoreRuntimeLineageFailClosedStopper(
                repository,
                outbox.scheduler,
                clock,
            )
            val decisionCacheExpiry = decisionCacheExpiryCore?.let { core ->
                AndroidDecisionCacheExpiryCoordinator(
                    repository = repository,
                    core = core,
                    snapshotStager = outbox.coreRuntimeSnapshotStager,
                    wakeScheduler = recoveryWakeScheduler,
                    failClosedStop = AndroidDecisionCacheExpiryFailClosedStopPort { version, snapshotRef ->
                        coreLineageFailClosedStopper.stage(version, snapshotRef)
                    },
                    clock = clock,
                )
            }
            // Expiry is route-learning state. Same-lineage changes never stage artifact Reload;
            // the following exact artifact comparison guards idle restore. A lineage fork retains
            // the existing fail-closed Stop path.
            decisionCacheExpiry?.reconcile()
            val coreSnapshotScanner = processStartCoreArtifactSnapshot?.let { coreArtifactSnapshot ->
                AndroidCoreRuntimeProcessStartSnapshotScanner(
                    repository = repository,
                    stager = outbox.coreRuntimeSnapshotStager,
                    coreArtifactSnapshot = coreArtifactSnapshot,
                    failClosedStopper = coreLineageFailClosedStopper,
                    clock = clock,
                )
            }
            val coreSnapshotObservation = coreSnapshotScanner?.observe()
            if (coreSnapshotObservation != null) {
                // Persist only a proven executable-artifact difference (or fail-closed lineage
                // fork) before idle native recovery. Pure learning generations are rebuildable
                // RoutePlan state and must not manufacture Reload commands.
                requireNotNull(coreSnapshotScanner).reconcile(
                    coreSnapshotObservation,
                    releaseWake = false,
                )
            }
            // The internal outbox publication is complete. Only now may Activity attachment exist.
            permissionOwner.publish()
            val nativeRetry = AndroidPlatformDelayedOutboxRetryScheduler(
                timer = ownedAsync.delayedRetryTimer,
                immediateScheduler = AndroidPlatformDelayedOutboxImmediateScheduler(
                    outbox.scheduler::schedule,
                ),
                clock = clock,
                reporter = retryReporter,
            )
            val reconciliation = createReconciliation(
                repository = repository,
                outboxScheduler = outbox.scheduler,
                recoveryWakeScheduler = recoveryWakeScheduler,
                executionOwner = ownedAsync.outboxExecutionOwner,
                timer = ownedAsync.delayedRetryTimer,
                observationPorts = nativeRuntime?.let { boundary ->
                    reconciliationObservationPorts.withNativeRuntime(boundary.observationPort)
                } ?: reconciliationObservationPorts,
                claimSupersessionPolicy = nativeRuntime?.let { boundary ->
                    AndroidPlatformNativeRuntimeProcessClaimSupersessionPolicy(
                        boundary.processEpoch,
                    )
                } ?: AndroidPlatformNoOutboxClaimSupersessionPolicy,
                postCommitLifecycleScan = {
                    val promoted = outbox.promoteReservedStopAfterReconciliation()
                    resolveDirectRecoveryWorkManagerBarrierIfNativeConverged(repository)
                    promoted
                },
            )
            reconciliationHandle = reconciliation
            val idleNativeRuntimeRecovery = nativeRuntime?.let { boundary ->
                AndroidPlatformIdleNativeRuntimeRecovery(
                    repository = repository,
                    proofStore = boundary.proofStore,
                    currentProcessEpoch = boundary.processEpoch,
                    permissionFence = idleNativeRuntimePermissionFenceFactory.create(
                        repository,
                        outbox.scheduler,
                    ),
                )
            }
            val ownerFreeStopProcessStartConvergence = nativeRuntime?.let { boundary ->
                AndroidOwnerFreeStopProcessStartConvergence(
                    topology = boundary.topologyObservationPort,
                    repository = repository,
                    proofStore = boundary.proofStore,
                    processEpoch = boundary.processEpoch,
                    recoveryWakeScheduler = recoveryWakeScheduler,
                    clock = clock,
                )
            }
            val recoveryReadyScanner = AndroidPlatformIdleRuntimeRecoveryReadyScanner(
                recovery = idleNativeRuntimeRecovery,
                readyScan = outbox::scanAndScheduleAtProcessStart,
                ownerFreeStopConvergence = ownerFreeStopProcessStartConvergence,
            )
            // Ready replay is a separate synchronous Store scan. Only after it succeeds may the
            // uncertain-effect reconciler submit its first asynchronous observation pass.
            val processStartRecovery = reconciliation.startAtProcessStart(
                readyScan = recoveryReadyScanner::scan,
            )
            val permissionReadyRescanScheduler = permissionReadyRescanSchedulerFactory.create(
                permissionReadyRescanReporter,
            )
            permissionReadyRescanSchedulerHandle = permissionReadyRescanScheduler
            val composition = AndroidPlatformStateProcessComposition(
                repository = repository,
                nativeRuntimeProcessEpoch = nativeRuntime?.processEpoch,
                nativeRuntimeProofStore = nativeRuntime?.proofStore,
                durableRecoveryWakeScheduler = recoveryWakeScheduler,
                coreExecutableArtifactSnapshot = processStartCoreArtifactSnapshot,
                outbox = outbox,
                permissionRegistryOwner = permissionOwner,
                permissionReadyRescanScheduler = permissionReadyRescanScheduler,
                permissionFrameworkHandoff = handoff,
                nativeServiceAdmission = AndroidPlatformNativeServiceAdmission(repository, clock),
                nativeDelayedRetryScheduler = nativeRetry,
                processStartRecovery = processStartRecovery,
                processReconciliation = reconciliation,
                idleNativeRuntimeRecovery = idleNativeRuntimeRecovery,
                ownerFreeStopProcessStartConvergence =
                    ownerFreeStopProcessStartConvergence,
                decisionCacheExpiry = decisionCacheExpiry,
                nativeRuntimeTopology = nativeRuntime?.topologyObservationPort,
                nativeRuntimeActivation = nativeRuntime?.activation,
            )
            return AndroidPlatformStateProcessCompositionHandle(composition) {
                closePublishedComposition(
                    composition,
                    reconciliation,
                    permissionOwner,
                    ownedAsync,
                    storeHandle,
                )
            }
        } catch (failure: Throwable) {
            permissionReadyRescanSchedulerHandle?.let { scheduler ->
                closeSafely(
                    {
                        check(scheduler.closeForTests()) {
                            "permission Ready rescan owner did not terminate after build failure"
                        }
                    },
                    failure,
                )
            }
            reconciliationHandle?.let { closeSafely(it::close, failure) }
            abortPermissionOwner(permissionOwner, failure)
            asyncHandle?.let { closeSafely(it::close, failure) }
            closeSafely(storeHandle.close, failure)
            throw failure
        }
    }

    private fun createReconciliation(
        repository: AndroidPlatformStateRepository,
        outboxScheduler: AndroidPlatformOutboxScheduler,
        recoveryWakeScheduler: AndroidPlatformDurableRecoveryWakeScheduler,
        executionOwner: AndroidPlatformStateProcessOutboxExecutionOwner,
        timer: AndroidPlatformDelayedOutboxTimer,
        observationPorts: AndroidPlatformOutboxAuthoritativeObservationPorts,
        claimSupersessionPolicy: AndroidPlatformOutboxClaimSupersessionPolicy,
        postCommitLifecycleScan: () -> Boolean,
    ): AndroidPlatformOutboxProcessReconciliation =
        reconciliationFactory?.create(
            repository,
            outboxScheduler,
            executionOwner,
            timer,
            claimSupersessionPolicy,
        )
            ?: AndroidPlatformDurableOutboxProductionReconciliation(
                repository = repository,
                observationPorts = observationPorts,
                claimSupersessionPolicy = claimSupersessionPolicy,
                outboxScheduler = outboxScheduler,
                executionOwner = executionOwner,
                timer = timer,
                clock = clock,
                postCommitLifecycleScan = postCommitLifecycleScan,
                reporter = reconciliationReporter,
                failureReporter = reconciliationFailureReporter,
                budgetReporter = AndroidPlatformOutboxReconciliationBudgetReporter {
                        passes,
                        report,
                    ->
                    var failure: Throwable? = null
                    try {
                        recoveryWakeScheduler.armRetainedNativeEffects()
                    } catch (wakeFailure: Throwable) {
                        failure = wakeFailure
                    }
                    try {
                        reconciliationBudgetReporter.exhausted(passes, report)
                    } catch (reportFailure: Throwable) {
                        failure = combine(failure, reportFailure)
                    }
                    failure?.let { throw it }
                },
            )

    private fun activateNativeRuntime(
        storeHandle: AndroidPlatformStateProcessStoreHandle,
    ): AndroidPlatformStateProcessNativeRuntimeBoundary? {
        val configuration = nativeRuntimeConfiguration ?: return null
        return AndroidPlatformStateProcessNativeRuntimeBootstrap(configuration, clock)
            .activate(storeHandle)
    }

    private fun closePublishedComposition(
        composition: AndroidPlatformStateProcessComposition,
        reconciliation: AndroidPlatformOutboxProcessReconciliation,
        permissionOwner: AndroidPlatformActivityVpnPermissionAttachmentRegistryOwner,
        asyncHandle: AndroidPlatformStateProcessAsyncHandle,
        storeHandle: AndroidPlatformStateProcessStoreHandle,
    ) {
        var failure: Throwable? = null
        try {
            composition.closePermissionReadyRescanForTests()
        } catch (error: Throwable) {
            failure = error
        }
        try {
            composition.closeDurableAuthorityRecoveryForTests()
        } catch (error: Throwable) {
            failure = combine(failure, error)
        }
        try {
            reconciliation.close()
        } catch (error: Throwable) {
            failure = combine(failure, error)
        }
        try {
            permissionOwner.abort()
        } catch (error: Throwable) {
            failure = combine(failure, error)
        }
        try {
            asyncHandle.close()
        } catch (error: Throwable) {
            failure = combine(failure, error)
        }
        try {
            storeHandle.close()
        } catch (error: Throwable) {
            failure = combine(failure, error)
        }
        failure?.let { throw it }
    }

    private fun abortPermissionOwner(
        owner: AndroidPlatformActivityVpnPermissionAttachmentRegistryOwner,
        constructionFailure: Throwable,
    ) {
        closeSafely(owner::abort, constructionFailure)
    }

    private fun closeSafely(action: () -> Unit, constructionFailure: Throwable) {
        try {
            action()
        } catch (closeFailure: Throwable) {
            if (closeFailure !== constructionFailure) constructionFailure.addSuppressed(closeFailure)
        }
    }

    private fun combine(current: Throwable?, next: Throwable): Throwable {
        if (current == null) return next
        if (next !== current) current.addSuppressed(next)
        return current
    }
}

/** Owned composition boundary used by the lazy runtime. */
internal class AndroidPlatformStateProcessCompositionHandle(
    val composition: AndroidPlatformStateProcessComposition,
    private val closeAction: () -> Unit,
) {
    private val closed = AtomicBoolean(false)

    fun close() {
        if (closed.compareAndSet(false, true)) closeAction()
    }
}

internal fun interface AndroidPlatformStateProcessCompositionFactory<ContextRef> {
    fun build(context: ContextRef): AndroidPlatformStateProcessCompositionHandle
}

/**
 * Lazy, serialized process owner. Loading it has no I/O and a failed build/scan is never cached.
 */
internal class AndroidPlatformStateProcessRuntime<ContextRef>(
    private val prepareStorage: (ContextRef) -> Unit = {},
    private val compositionFactory: AndroidPlatformStateProcessCompositionFactory<ContextRef>,
) {
    constructor(
        compositionFactory: AndroidPlatformStateProcessCompositionFactory<ContextRef>,
    ) : this(prepareStorage = {}, compositionFactory = compositionFactory)

    private val lock = Any()

    @Volatile
    private var current: AndroidPlatformStateProcessCompositionHandle? = null

    @Volatile
    private var closedForTests = false

    fun acquire(context: ContextRef): AndroidPlatformStateProcessComposition = synchronized(lock) {
        check(!closedForTests) { "platform-state process runtime is closed" }
        current?.composition ?: run {
            prepareStorage(context)
            compositionFactory.build(context).also { current = it }.composition
        }
    }

    /** Non-loading diagnostics/lifecycle probe; never opens Store or constructs the graph. */
    fun acquiredOrNull(): AndroidPlatformStateProcessComposition? = current?.composition

    /** Test-only terminal close; production owns the graph until process death. */
    internal fun closeForTests() {
        synchronized(lock) {
            if (closedForTests) return
            closedForTests = true
            val owned = current
            current = null
            owned?.close()
        }
    }

    /** Test-only reset; closes the complete graph and allows a fresh construction attempt. */
    internal fun resetForTests() {
        synchronized(lock) {
            val owned = current
            current = null
            closedForTests = true
            try {
                owned?.close()
            } finally {
                closedForTests = false
            }
        }
    }
}

/** Named daemon threads make process-owned outbox work identifiable in dumps and diagnostics. */
internal class AndroidPlatformStateProcessNamedThreadFactory(
    private val prefix: String,
) : ThreadFactory {
    private val sequence = AtomicInteger()

    init {
        require(THREAD_PREFIX.matches(prefix)) { "process executor thread prefix is invalid" }
    }

    override fun newThread(task: Runnable): Thread = Thread(
        task,
        "$prefix-${sequence.incrementAndGet()}",
    ).apply { isDaemon = true }

    private companion object {
        val THREAD_PREFIX = Regex("[a-z][a-z0-9-]{0,63}")
    }
}

/** Production owner for bounded outbox lanes and one retry timer executor. */
internal class AndroidPlatformStateProcessAsyncResourcesFactory(
    private val outboxExecutionOwnerFactory:
        () -> AndroidPlatformStateProcessOutboxExecutionOwner = {
        AndroidPlatformStateProcessOutboxExecutionOwner()
    },
    private val retryExecutorFactory: () -> ScheduledExecutorService = {
        Executors.newSingleThreadScheduledExecutor(
            AndroidPlatformStateProcessNamedThreadFactory("netpilot-durable-retry"),
        )
    },
) : AndroidPlatformStateProcessAsyncFactory {
    override fun open(): AndroidPlatformStateProcessAsyncHandle {
        val outbox = outboxExecutionOwnerFactory()
        return try {
            val retry = retryExecutorFactory()
            AndroidPlatformStateProcessAsyncHandle(
                outboxExecutionOwner = outbox,
                delayedRetryTimer = AndroidPlatformScheduledExecutorOutboxTimer(retry),
                closeAction = {
                    retry.shutdownNow()
                    check(outbox.closeForTests()) {
                        "process outbox execution owner did not terminate during reset"
                    }
                },
            )
        } catch (failure: Throwable) {
            runCatching { outbox.closeForTests() }.onFailure(failure::addSuppressed)
            throw failure
        }
    }

}

/**
 * Production process root for the complete durable Host authority.
 *
 * Object initialization creates no files, reads no preferences, starts no thread, and touches
 * neither Core nor Mihomo. The first Activity or durable Service [acquire] performs the one-time
 * SQLite legacy import, graph publication, process-start Ready scan, and asynchronous uncertain-
 * effect reconciliation.
 */
internal object AndroidNetpilotPlatformStateProcessRuntime {
    private val sqliteOwner = AndroidSqlitePlatformStateProductionOwner()
    private val nativeWitnessSequence = AtomicLong()
    private val processRuntime = AndroidPlatformStateProcessRuntime<Context>(
        prepareStorage = { context ->
            AndroidNetpilotApplicationStorageRuntime.ensureReady(context.noBackupFilesDir)
        },
    ) { context ->
        productionBuilder(context.applicationContext).build(context.applicationContext)
    }

    fun acquire(context: Context): AndroidPlatformStateProcessComposition =
        processRuntime.acquire(context.applicationContext)

    /** Returns only an already-published graph and never performs bootstrap I/O. */
    fun acquiredOrNull(): AndroidPlatformStateProcessComposition? = processRuntime.acquiredOrNull()

    internal fun closeForTests() {
        processRuntime.closeForTests()
        AndroidNetpilotVpnPermissionCallbackMailbox.resetForTests()
        AndroidNetpilotDirectRecoveryWorkManagerBarrier.resetForTests()
    }

    internal fun resetForTests() {
        processRuntime.resetForTests()
        AndroidNetpilotVpnPermissionCallbackMailbox.resetForTests()
        AndroidNetpilotDirectRecoveryWorkManagerBarrier.resetForTests()
    }

    private fun productionBuilder(
        applicationContext: Context,
    ): AndroidPlatformStateProcessCompositionBuilder<Context> {
        val clock = System::currentTimeMillis
        val processEpoch = AndroidNetpilotNativeRuntimeProcessIdentity.epoch()
        val coreOperations = AndroidCoreControlV1RuntimeOperations(
            ensureCoreInitialized = {
                AndroidNetpilotCoreRuntime.ensureInitialized(applicationContext)
            },
            executeCoreControlV1 = Netpilot::executeCoreControlV1,
            // User operations remain read-only here; expiry repair is the internal typed OP122
            // maintenance transaction owned by the same process graph.
            onCommittedRuntimeMutation = {},
        )
        val decisionCacheExpiryCore = AndroidControlV1DecisionCacheExpiryCorePort(coreOperations)
        val recoveryWakeScheduler =
            AndroidWorkManagerDurableRecoveryWakeScheduler(applicationContext)
        val activeVpnOwnership = AndroidFrameworkActiveVpnOwnershipProbe(applicationContext)
        val artifactPreparer = AndroidTunnelArtifactPreparer(
            core = coreOperations,
            expiryCore = decisionCacheExpiryCore,
            routingPolicyAuthorityAdopted = {
                sqliteOwner.acquire(applicationContext).store
                    .loadRoutingPolicyHandoff().state ==
                    AndroidRoutingPolicyHandoffState.Complete
            },
        )
        val artifact = AndroidPlatformTunnelArtifactWorkerPort(artifactPreparer)
        val retryReporter = AndroidPlatformDelayedOutboxRetryReporter { ticket, attempt, failure ->
            NetpilotLog.w(
                TAG,
                "durable retry wake failed: ${ticket.effectID} attempt=$attempt",
                failure,
            )
        }
        val presentationAuthorityObserver =
            AndroidCompositePlatformStateAuthorityPublicationObserver(
                AndroidQuickSettingsTileAuthorityObserver(applicationContext),
                AndroidPlatformStateAuthorityPublicationObserver {
                    AndroidTunnelAuthorityEvents.hub.publishHint()
                },
            )
        return AndroidPlatformStateProcessCompositionBuilder(
            storeFactory = AndroidPlatformStateProcessStoreFactory { context ->
                val sqlite = sqliteOwner.acquire(context.applicationContext)
                AndroidPlatformStateProcessStoreHandle(
                    store = sqlite.store,
                    close = sqliteOwner::resetForTests,
                )
            },
            asyncFactory = AndroidPlatformStateProcessAsyncResourcesFactory(),
            recoveryWakeSchedulerFactory =
                AndroidPlatformStateProcessRecoveryWakeSchedulerFactory {
                    recoveryWakeScheduler
                },
            handlerFactoryProvider = AndroidPlatformDurableHostOutboxHandlerFactoryProvider {
                    permissionFactory,
                    retryTimer,
                    nativeTopology,
                ->
                AndroidPlatformDurableHostOutboxHandlerFactory(
                    startCoreArtifact = artifact,
                    startPermissionDecision = AndroidPlatformStartVpnPermissionDecisionPort {
                        VpnService.prepare(applicationContext) != null
                    },
                    startClashPort = AndroidPlatformStartClashPortAllocator(
                        ::allocateLoopbackClashPort,
                    ),
                    controllerSecret = AndroidMihomoControllerSecrets,
                    reloadCoreArtifact = artifact,
                    nativeTopology = nativeTopology,
                    permissionHandlerFactory = permissionFactory,
                    nativeDispatchPort = AndroidPlatformNativeServiceIntentDispatcher(
                        context = applicationContext,
                        launcher = AndroidPlatformNativeServiceIntentLauncher { intent ->
                            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                                applicationContext.startForegroundService(intent)
                            } else {
                                applicationContext.startService(intent)
                            }
                        },
                    ),
                    nativeServiceReady = { true },
                    notification = AndroidPlatformActiveNotificationPublisher { request ->
                        AndroidVpnProcessController.publishActiveNotification(
                            context = applicationContext,
                            request = request,
                        )
                    },
                    retryTimer = retryTimer,
                    clock = clock,
                    expiryWakeScheduler = recoveryWakeScheduler,
                    retryReporter = retryReporter,
                )
            },
            permissionThreadHandoffFactory = { AndroidMainThreadOutboxHandoff() },
            clock = clock,
            authorityPublicationObserver = presentationAuthorityObserver,
            authorityPublicationFailureReporter =
                AndroidPlatformStateAuthorityPublicationFailureReporter { failure ->
                    NetpilotLog.w(TAG, "presentation Authority refresh hint failed", failure)
                },
            leaseOwner = processEpoch.leaseOwner(),
            claimLeasePolicy = AndroidPlatformOutboxClaimLeasePolicy.production(),
            pumpReporter = AndroidPlatformOutboxPumpReporter { event ->
                NetpilotLog.w(TAG, "durable outbox event: $event")
            },
            asyncFailureReporter = AndroidPlatformAsyncOutboxFailureReporter { ticket, failure ->
                NetpilotLog.e(TAG, "durable outbox wake failed: ${ticket.effectID}", failure)
            },
            retryReporter = retryReporter,
            permissionReadyRescanReporter =
                AndroidPlatformStateProcessPermissionReadyRescanReporter { failure ->
                    NetpilotLog.e(TAG, "VPN permission Ready rescan failed", failure)
                },
            reconciliationObservationPorts =
                AndroidPlatformOutboxAuthoritativeObservationPorts.failClosed()
                    .withAuthorityOnlyPreparationAndPermissionObservers()
                    .copy(
                        publishNotification =
                            AndroidPlatformPublishNotificationAuthoritativeObservationPort(
                                notificationID = NetpilotVpnService.NOTIFICATION_ID,
                                activeNotifications = AndroidPlatformActiveNotificationSnapshotPort {
                                    AndroidVpnNotificationController.activeNotificationSnapshots(
                                        applicationContext,
                                    )
                                },
                            ),
                    ),
            reconciliationReporter =
                AndroidPlatformOutboxReconciliationScheduleReporter { pass, report ->
                    NetpilotLog.w(
                        TAG,
                        "durable reconciliation pass=$pass completed with kind-specific " +
                            "authoritative observers and fail-closed unavailable fallbacks; " +
                            "events=${report.events.size} " +
                            "truncated=${report.truncatedEffectCount}",
                    )
                },
            reconciliationFailureReporter =
                AndroidPlatformOutboxReconciliationScheduleFailureReporter { pass, failure ->
                    NetpilotLog.e(
                        TAG,
                        "durable reconciliation pass=$pass failed without replaying the effect",
                        failure,
                    )
                },
            reconciliationBudgetReporter =
                AndroidPlatformOutboxReconciliationBudgetReporter { passes, report ->
                    NetpilotLog.w(
                        TAG,
                        "durable reconciliation rescan budget exhausted after " +
                            "$passes passes; unresolved events=${report.events.size}",
                    )
                },
            nativeRuntimeConfiguration = AndroidPlatformStateProcessNativeRuntimeConfiguration(
                processEpoch = processEpoch,
                resourceEvidence = AndroidPlatformNativeRuntimeResourceEvidenceProvider(
                    AndroidVpnProcessController::nativeRuntimeResourceEvidence,
                ),
                nativeWorker = AndroidNetpilotTunnelNativeWorker,
                activationWitness = {
                    nextNativeRuntimeWitness(processEpoch, "process-activation")
                },
                liveWitness = AndroidPlatformNativeRuntimeLiveWitnessFactory { stage ->
                    nextNativeRuntimeWitness(processEpoch, stage)
                },
            ),
            processStartCoreArtifactSnapshot = AndroidPreparedCoreExecutableArtifactSnapshotPort(
                artifactPreparer = artifactPreparer,
                controllerSecret = AndroidMihomoControllerSecrets,
            ),
            decisionCacheExpiryCore = decisionCacheExpiryCore,
			routingPolicyMigrationCore = coreOperations,
            vpnPermissionCallbackMailbox = AndroidNetpilotVpnPermissionCallbackMailbox.instance,
            idleNativeRuntimePermissionFenceFactory =
                AndroidPlatformIdleNativeRuntimePermissionFenceFactory {
                        repository,
                        outboxScheduler,
                    ->
                    AndroidRevokedVpnPermissionIdleRestoreFence(
                        repository = repository,
                        outboxScheduler = outboxScheduler,
                        ownsActiveVpn = activeVpnOwnership::ownsActiveVpn,
                        clock = clock,
                    )
                },
        )
    }

    private fun nextNativeRuntimeWitness(
        processEpoch: AndroidPlatformNativeRuntimeProcessEpoch,
        stage: String,
    ): String {
        val sequence = nativeWitnessSequence.updateAndGet { current ->
            check(current < Long.MAX_VALUE) { "native runtime process witness sequence exhausted" }
            current + 1
        }
        return "native-process:${processEpoch.value}:$stage:$sequence"
    }

    private const val TAG = "NetpilotDurableHost"
}

/** Opens WorkManager only after the complete native Authority has no non-terminal obligation. */
private fun resolveDirectRecoveryWorkManagerBarrierIfNativeConverged(
    repository: AndroidPlatformStateRepository,
) {
    if (!AndroidNetpilotDirectRecoveryWorkManagerBarrier.isActive()) return
    val converged = directRecoveryNativeAuthorityConverged(
        readObligations = {
            repository.snapshotAuthority().durableRecoveryObligations()
        },
        reportReadFailure = { failure ->
            NetpilotLog.e(
                "NetpilotDurableHost",
                "direct recovery terminal Authority snapshot failed; barrier remains closed",
                failure,
            )
        },
    )
    if (converged) {
        AndroidNetpilotDirectRecoveryWorkManagerBarrier.resolveTerminalSafely()
    }
}

/** Fail-closed terminal observation with an explicit diagnostic for an unreadable Authority. */
internal fun directRecoveryNativeAuthorityConverged(
    readObligations: () -> List<AndroidPlatformDurableRecoveryObligation>,
    reportReadFailure: (Throwable) -> Unit,
): Boolean = try {
    readObligations().none { obligation ->
        AndroidPlatformNativeServiceDispatchTicketPolicy.isNativeKind(obligation.kind) &&
            !obligation.state.terminal
    }
} catch (failure: Throwable) {
    runCatching { reportReadFailure(failure) }
    false
}
