package app.netpilot.android

import java.util.concurrent.atomic.AtomicBoolean

/**
 * Construction seam for the Activity-owned permission route.
 *
 * The process root owns the attach/detach registry before the otherwise cyclic durable graph is
 * composed. The builder receives the exact Repository and unpublished successor gate selected by
 * that graph, so the permission route cannot accidentally bind a second authority or scheduler.
 */
internal fun interface AndroidPlatformVpnPermissionOutboxHandlerFactory {
    fun create(
        repository: AndroidPlatformStateRepository,
        successorScheduler: AndroidPlatformDurableOutboxSuccessorScheduler,
    ): AndroidPlatformOutboxClaimHandler
}

/**
 * Complete nine-kind durable Host handler graph.
 *
 * Construction is deliberately one-shot and side-effect free. Start/Reload preparation call Core,
 * notification publication calls its narrow platform port, permission delegates to an attachable
 * Activity boundary, and all five native effects carry only an opaque dispatch ticket to the VPN
 * Service. Delayed retry timers still carry wake hints only and converge on the same unpublished
 * successor gate supplied by [AndroidPlatformDurableOutboxProcessComposition].
 */
internal class AndroidPlatformDurableHostOutboxHandlerFactory(
    private val startCoreArtifact: AndroidPlatformStartCoreArtifactPort,
    private val startPermissionDecision: AndroidPlatformStartPermissionDecisionPort,
    private val startClashPort: AndroidPlatformStartClashPortPort,
    private val controllerSecret: AndroidMihomoControllerSecretPort,
    private val reloadCoreArtifact: AndroidPlatformReloadCoreArtifactPort,
    private val nativeTopology: AndroidPlatformNativeRuntimeTopologyObservationPort,
    private val permissionHandlerFactory: AndroidPlatformVpnPermissionOutboxHandlerFactory,
    private val nativeDispatchPort: AndroidPlatformNativeServiceDispatchPort,
    private val nativeServiceReady: () -> Boolean,
    private val notification: AndroidPlatformPublishNotificationPort,
    private val retryTimer: AndroidPlatformDelayedOutboxTimer,
    private val clock: () -> Long,
    private val expiryWakeScheduler: AndroidPlatformDurableRecoveryWakeScheduler =
        AndroidPlatformNoOpDurableRecoveryWakeScheduler,
    private val retryReporter: AndroidPlatformDelayedOutboxRetryReporter =
        AndroidPlatformDelayedOutboxRetryReporter { _, _, _ -> },
) : AndroidPlatformDurableOutboxHandlerFactory {
    private val created = AtomicBoolean(false)

    override fun create(
        repository: AndroidPlatformStateRepository,
        successorScheduler: AndroidPlatformDurableOutboxSuccessorScheduler,
    ): Map<AndroidHostCommandEffectKind, AndroidPlatformOutboxClaimHandler> {
        if (!created.compareAndSet(false, true)) {
            throw AndroidPlatformDurableOutboxCompositionException(
                "durable Host handler graph factory is one-shot",
            )
        }

        val delayedRetry = AndroidPlatformDelayedOutboxRetryScheduler(
            timer = retryTimer,
            immediateScheduler = successorScheduler,
            clock = clock,
            reporter = retryReporter,
        )
        val start = AndroidPlatformStartPrepareOutboxWorker(
            repository = repository,
            coreArtifact = startCoreArtifact,
            permissionDecision = startPermissionDecision,
            clashPort = startClashPort,
            controllerSecret = controllerSecret,
            scheduler = successorScheduler,
            expiryWakeScheduler = expiryWakeScheduler,
        ).asClaimHandler()
        val reload = AndroidPlatformReloadPrepareOutboxWorker(
            repository = repository,
            coreArtifact = reloadCoreArtifact,
            nativeTopology = nativeTopology,
            controllerSecret = controllerSecret,
            scheduler = successorScheduler,
            expiryWakeScheduler = expiryWakeScheduler,
        ).asClaimHandler()
        val permission = permissionHandlerFactory.create(repository, successorScheduler)
        val native = AndroidPlatformNativeServiceOutboxHandler(
            dispatchPort = nativeDispatchPort,
            ready = nativeServiceReady,
        )
        val publishNotification = AndroidPlatformPublishNotificationOutboxWorker(
            repository = repository,
            notification = notification,
            scheduler = successorScheduler,
            retryScheduler = delayedRetry,
            timeSource = AndroidPlatformPublishNotificationTimeSource(clock),
        ).asClaimHandler()

        return linkedMapOf(
            AndroidHostCommandEffectKind.PrepareStartArtifact to start,
            AndroidHostCommandEffectKind.PrepareTunnelPreferencesArtifact to reload,
            AndroidHostCommandEffectKind.RequestVpnPermission to permission,
            AndroidHostCommandEffectKind.StartNativeTunnel to native,
            AndroidHostCommandEffectKind.ReloadNativeTunnel to native,
            AndroidHostCommandEffectKind.RollbackNativeTunnel to native,
            AndroidHostCommandEffectKind.StopNativeTunnel to native,
            AndroidHostCommandEffectKind.CleanupSupersededTunnel to native,
            AndroidHostCommandEffectKind.PublishNotification to publishNotification,
        )
    }

    private fun AndroidPlatformStartPrepareOutboxWorker.asClaimHandler() =
        AndroidPlatformOutboxClaimHandler { claim, nowUnixMs -> execute(claim, nowUnixMs) }

    private fun AndroidPlatformReloadPrepareOutboxWorker.asClaimHandler() =
        AndroidPlatformOutboxClaimHandler { claim, nowUnixMs -> execute(claim, nowUnixMs) }

    private fun AndroidPlatformPublishNotificationOutboxWorker.asClaimHandler() =
        AndroidPlatformOutboxClaimHandler { claim, _ -> execute(claim) }
}
