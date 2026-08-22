package app.netpilot.android

/** Main-thread admission result; no durable state is read or written while producing it. */
internal enum class AndroidPlatformActivityVpnPermissionCallbackAdmission {
    Buffered,
    Duplicate,
    RejectedConflict,
    RejectedStaleLifecycle,
}

internal sealed interface AndroidPlatformActivityVpnPermissionLifecycleEvent {
    data class Resume(
        val stage: String,
        val result: AndroidPlatformActivityVpnPermissionResumeResult,
    ) : AndroidPlatformActivityVpnPermissionLifecycleEvent

    data class Callback(
        val result: AndroidPlatformActivityVpnPermissionCallbackResult,
    ) : AndroidPlatformActivityVpnPermissionLifecycleEvent

    data class Failure(
        val stage: String,
        val failure: Throwable,
    ) : AndroidPlatformActivityVpnPermissionLifecycleEvent
}

internal fun interface AndroidPlatformActivityVpnPermissionLifecycleReporter {
    fun report(event: AndroidPlatformActivityVpnPermissionLifecycleEvent)
}

internal class AndroidPlatformActivityVpnPermissionAsyncTerminalException(
    val terminal: AndroidActivityAsyncTerminal,
) : IllegalStateException(
    "VPN permission lifecycle claim '${terminal.name}' terminated as ${terminal.kind}: " +
        terminal.detail,
    terminal.cause,
)

internal fun interface AndroidPlatformActivityVpnPermissionRetryScheduler {
    /** Returns false when the delayed task was rejected. */
    fun schedule(delayMs: Long, action: () -> Unit): Boolean
}

/** Main-thread-only Android VPN grant observation retained behind the Activity generation fence. */
internal fun interface AndroidActivityVpnPermissionGrantObserver {
    fun observe(): AndroidActivityVpnPermissionGrantObservation
}

/**
 * Moves only the already-authorized framework observation onto Android's main thread.
 *
 * The durable Registry scan remains on the lifecycle worker. Production must supply a real
 * main-looper handoff; the fail-closed default keeps JVM fixtures that inject observations from
 * accidentally exercising an unfenced framework boundary.
 */
internal fun interface AndroidPlatformActivityVpnPermissionObservationHandoff {
    fun observe(
        action: () -> AndroidActivityVpnPermissionGrantObservation,
    ): AndroidActivityVpnPermissionGrantObservation
}

/**
 * One Activity generation may launch more than one sequential permission request.
 *
 * Deduplication therefore belongs only to the callback currently waiting for background delivery.
 * Once that callback crosses the process-owned Registry boundary, a later request must be admitted
 * independently; the Registry remains the authority for completed and conflicting duplicates.
 *
 * Callers serialize every method with the lifecycle coordinator lock.
 */
internal class AndroidPlatformActivityVpnPermissionCallbackBuffer {
    private var pending: AndroidPlatformActivityVpnPermissionPendingCallback? = null

    fun capture(
        requestCode: Int,
        granted: Boolean,
        expectedRequest: AndroidActivityVpnPermissionLaunchRequest? = null,
        attachmentGeneration: Long? = null,
    ): AndroidPlatformActivityVpnPermissionCallbackAdmission {
        val candidate = AndroidPlatformActivityVpnPermissionPendingCallback(
            requestCode, granted, expectedRequest, attachmentGeneration,
        )
        val retained = pending
        return when {
            retained == null -> {
                pending = candidate
                AndroidPlatformActivityVpnPermissionCallbackAdmission.Buffered
            }
            retained == candidate ->
                AndroidPlatformActivityVpnPermissionCallbackAdmission.Duplicate
            else ->
                AndroidPlatformActivityVpnPermissionCallbackAdmission.RejectedConflict
        }
    }

    fun pending(): AndroidPlatformActivityVpnPermissionPendingCallback? = pending

    fun complete(candidate: AndroidPlatformActivityVpnPermissionPendingCallback): Boolean {
        if (pending != candidate) return false
        pending = null
        return true
    }
}

internal data class AndroidPlatformActivityVpnPermissionPendingCallback(
    val requestCode: Int,
    val granted: Boolean,
    val expectedRequest: AndroidActivityVpnPermissionLaunchRequest? = null,
    val attachmentGeneration: Long? = null,
)

/**
 * Cold process composition can legitimately include SQLite recovery, gomobile initialization,
 * and Flutter's first control.v1 negotiation. Keep that work bounded, but do not poison the only
 * Activity permission capability at the former ten-second threshold while startup is progressing.
 */
internal object AndroidPlatformActivityVpnPermissionLifecycleBudgets {
    const val START_TIMEOUT_MS = 1_000L
    const val RUNNING_TIMEOUT_MS = 120_000L
}

/**
 * Activity lifecycle fence for the process-owned durable VPN permission capability.
 *
 * `created`, `frameworkCreated`, `resumed`, `paused`, `destroyed`, and [captureCallback] only
 * mutate generation-scoped in-memory state and enqueue work. Process composition acquisition,
 * durable recovery scans, callback capture, and settlement all run on [executor]. A callback
 * restored by `super.onCreate` is retained exactly once until the background attachment exists.
 * Missing callbacks are reconciled only from the exact adopted request plus a main-thread
 * `VpnService.prepare` observation; negative observations require exact return evidence.
 */
internal class AndroidPlatformActivityVpnPermissionLifecycleCoordinator(
    private val permissionRegistryLoader:
        () -> AndroidPlatformActivityVpnPermissionLifecycleRegistry,
    private val callbackMailbox: AndroidPlatformVpnPermissionCallbackMailbox =
        AndroidPlatformVpnPermissionCallbackMailbox(),
    private val asyncOwner: AndroidActivityAsyncOwner = AndroidActivityAsyncOwner(
        ownerName = "netpilot-vpn-permission-lifecycle",
        startTimeoutMs = AndroidPlatformActivityVpnPermissionLifecycleBudgets.START_TIMEOUT_MS,
        runningTimeoutMs = AndroidPlatformActivityVpnPermissionLifecycleBudgets.RUNNING_TIMEOUT_MS,
    ),
    private val retryScheduler: AndroidPlatformActivityVpnPermissionRetryScheduler =
        AndroidPlatformActivityVpnPermissionRetryScheduler { delayMs, action ->
            asyncOwner.scheduleWake(delayMs, action)
        },
    private val permissionObservationHandoff:
        AndroidPlatformActivityVpnPermissionObservationHandoff =
        AndroidPlatformActivityVpnPermissionObservationHandoff {
            throw AndroidPlatformActivityVpnPermissionHandlerException(
                "VPN permission observation main-thread handoff is not configured",
            )
        },
    private val reporter: AndroidPlatformActivityVpnPermissionLifecycleReporter =
        AndroidPlatformActivityVpnPermissionLifecycleReporter {},
) : AutoCloseable {
    private val lock = Any()
    private var nextGeneration = 0L
    private var current: Session? = null

    /** Establishes correlation before `super.onCreate`; deliberately submits no background work. */
    fun created(
        launcher: AndroidActivityVpnPermissionLauncher,
        permissionObserver: AndroidActivityVpnPermissionGrantObserver? = null,
    ): Long = synchronized(lock) {
        check(current == null || current?.destroyed == true) {
            "VPN permission Activity lifecycle was created twice without destroy"
        }
        check(nextGeneration != Long.MAX_VALUE) {
            "VPN permission Activity lifecycle generation is exhausted"
        }
        val generation = ++nextGeneration
        val trackedLauncher = AndroidActivityVpnPermissionLauncher { request ->
            launcher.launch(request).also { outcome ->
                if (outcome == AndroidActivityVpnPermissionLaunchOutcome.Launched) {
                    synchronized(lock) {
                        current?.takeIf {
                            it.generation == generation && !it.destroyed && !it.poisoned
                        }?.also {
                            it.launchedRequest = request
                            it.consentReturnArmed = false
                            it.recoveryRequiredReported = false
                        }
                    }
                }
            }
        }
        val session = Session(generation, trackedLauncher, permissionObserver)
        current = session
        session.generation
    }

    /** Called only after `super.onCreate` returns; this is the first bootstrap submission point. */
    fun frameworkCreated(generation: Long) {
        val submit = synchronized(lock) {
            current?.takeIf { it.generation == generation && !it.destroyed }?.also {
                it.frameworkCreated = true
            } != null
        }
        if (submit) requestWork(generation, "framework-created")
    }

    /** Opens the synchronous launch gate before scheduling any durable work. */
    fun resumed(
        generation: Long,
        observation: AndroidActivityVpnPermissionGrantObservation? = null,
    ) {
        val submit = synchronized(lock) {
            current?.takeIf {
                it.generation == generation && it.frameworkCreated && !it.destroyed
            }?.also { session ->
                check(session.foregroundEpoch < Long.MAX_VALUE) {
                    "VPN permission foreground epoch is exhausted"
                }
                session.resumed = true
                session.foregroundEpoch += 1L
                if (observation != null) {
                    session.recordPermissionObservation(observation)
                }
                if (session.consentReturnArmed) {
                    session.confirmedReturnRequest = session.launchedRequest
                    session.consentReturnArmed = false
                }
                session.preexistingRequest?.let {
                    session.confirmedRecoveredRequest = it
                }
            } != null
        }
        if (submit) requestWork(generation, "activity-resumed")
    }

    /** Closes the launch gate synchronously; queued deactivate work is defense in depth. */
    fun paused(generation: Long) {
        val submit = synchronized(lock) {
            current?.takeIf { it.generation == generation && !it.destroyed }?.also {
                it.resumed = false
                if (it.launchedRequest != null) {
                    it.consentReturnArmed = true
                }
            }?.attachment != null
        }
        if (submit) requestWork(generation, "activity-paused")
    }

    /** Invalidates the generation synchronously, then detaches any background attachment. */
    fun destroyed(generation: Long) {
        val submit = synchronized(lock) {
            current?.takeIf { it.generation == generation && !it.destroyed }?.also {
                it.resumed = false
                it.destroyed = true
            } != null
        }
        if (submit) requestWork(generation, "activity-destroyed")
    }

    /** Buffers one exact, not-yet-drained callback without loading the process graph. */
    fun captureCallback(
        generation: Long,
        requestCode: Int,
        granted: Boolean,
    ): AndroidPlatformActivityVpnPermissionCallbackAdmission {
        val session: Session
        val localAdmission: AndroidPlatformActivityVpnPermissionCallbackAdmission
        val expectedRequest: AndroidActivityVpnPermissionLaunchRequest?
        synchronized(lock) {
            val active = current
            if (
                active == null ||
                active.generation != generation ||
                active.destroyed ||
                active.poisoned
            ) {
                return AndroidPlatformActivityVpnPermissionCallbackAdmission.RejectedStaleLifecycle
            }
            session = active
            expectedRequest = sequenceOf(session.launchedRequest, session.preexistingRequest)
                .filterNotNull().firstOrNull { it.requestCode == requestCode }
            localAdmission = session.callbacks.capture(
                requestCode, granted, expectedRequest, session.attachment?.let(::rawAttachment)?.generation,
            )
        }
        // Mailbox wake delivery can enter another Activity's coordinator. Never do that while
        // holding this Activity's lock; the exact source request also prevents a stale Activity
        // from handing a coincidentally equal request code to a later Start.
        val processAdmission = expectedRequest?.let {
            callbackMailbox.captureExact(it, granted)
        } ?: AndroidPlatformVpnPermissionCallbackMailbox.CaptureResult.Unmatched
        val admission = processAdmission.callbackAdmissionOr(localAdmission)
        val submit = synchronized(lock) {
            current === session && !session.destroyed && !session.poisoned &&
                admission == AndroidPlatformActivityVpnPermissionCallbackAdmission.Buffered &&
                session.frameworkCreated
        }
        if (submit) requestWork(generation, "permission-callback")
        return admission
    }

    internal fun launchEligible(generation: Long): Boolean = synchronized(lock) {
        current?.let { session ->
            session.generation == generation &&
                session.frameworkCreated &&
                session.resumed &&
                !session.destroyed &&
                !session.poisoned
        } == true
    }

    private fun requestWork(generation: Long, stage: String) {
        val claim = synchronized(lock) {
            val session = current?.takeIf { it.generation == generation } ?: return
            session.workDirty = true
            session.workStage = stage
            val dispatch = if (session.poisoned) {
                false
            } else if (!session.workScheduled) {
                session.workScheduled = true
                true
            } else if (session.retryWaiting) {
                // A real lifecycle edge must not wait behind bootstrap backoff. Invalidate the
                // delayed token and enqueue the already-owned worker immediately.
                session.retryWaiting = false
                session.retryToken += 1
                true
            } else {
                false
            }
            if (dispatch) session.nextClaim() else null
        }
        if (claim != null) dispatchOwner(generation, stage, claim)
    }

    private fun dispatchOwner(
        generation: Long,
        stage: String,
        claim: WorkClaim,
    ) {
        val admission = asyncOwner.admit(
            subjectGeneration = generation,
            name = "vpn-permission-$stage",
            onTerminal = { terminal -> onOwnerTerminal(generation, claim, terminal) },
            action = { drainWork(generation, claim) },
        )
        if (admission is AndroidActivityAsyncAdmission.Rejected) {
            onOwnerRejected(generation, claim, admission.terminal)
        }
    }

    private fun drainWork(generation: Long, claim: WorkClaim) {
        while (true) {
            val stage = synchronized(lock) {
                val session = sessionForClaimLocked(generation, claim) ?: return
                session.workDirty = false
                session.workStage
            }
            val failure = synchronize(generation, claim, stage)
            val decision = synchronized(lock) {
                val session = sessionForClaimLocked(generation, claim) ?: return
                if (failure == null) {
                    session.consecutiveFailures = 0
                } else {
                    session.consecutiveFailures += 1
                }
                when {
                    session.workDirty &&
                        (failure == null || session.consecutiveFailures <= MAX_AUTO_RETRIES) ->
                        DrainDecision.Again
                    failure != null &&
                        !session.destroyed &&
                        session.consecutiveFailures <= MAX_AUTO_RETRIES -> {
                        session.retryWaiting = true
                        session.retryToken += 1
                        DrainDecision.RetryAfter(
                            RETRY_DELAYS_MS[session.consecutiveFailures - 1],
                            session.retryToken,
                        )
                    }
                    else -> {
                        session.workScheduled = false
                        session.retryWaiting = false
                        session.activeClaim = null
                        DrainDecision.Done
                    }
                }
            }
            when (decision) {
                DrainDecision.Again -> continue
                DrainDecision.Done -> return
                is DrainDecision.RetryAfter -> {
                    val accepted = try {
                        retryScheduler.schedule(decision.delayMs) {
                            dispatchRetry(generation, decision.token)
                        }
                    } catch (scheduleFailure: Throwable) {
                        clearScheduled(generation, claim)
                        report(
                            AndroidPlatformActivityVpnPermissionLifecycleEvent.Failure(
                                "bootstrap-retry-schedule",
                                scheduleFailure,
                            ),
                        )
                        return
                    }
                    if (!accepted) {
                        clearScheduled(generation, claim)
                        report(
                            AndroidPlatformActivityVpnPermissionLifecycleEvent.Failure(
                                "bootstrap-retry-schedule",
                                IllegalStateException(
                                    "VPN permission lifecycle retry scheduler rejected work",
                                ),
                            ),
                        )
                    } else {
                        synchronized(lock) {
                            sessionForClaimLocked(generation, claim)?.activeClaim = null
                        }
                    }
                    return
                }
            }
        }
    }

    private fun dispatchRetry(generation: Long, token: Long) {
        val claim = synchronized(lock) {
            val session = current?.takeIf { it.generation == generation }
            if (
                session == null ||
                !session.workScheduled ||
                !session.retryWaiting ||
                session.retryToken != token ||
                session.poisoned ||
                session.activeClaim != null
            ) {
                null
            } else {
                session.retryWaiting = false
                session.nextClaim()
            }
        }
        if (claim != null) dispatchOwner(generation, "bootstrap-retry", claim)
    }

    private fun synchronize(
        generation: Long,
        claim: WorkClaim,
        stage: String,
    ): Throwable? =
        try {
            var session = synchronized(lock) {
                sessionForClaimLocked(generation, claim)
            } ?: return null
            if (session.destroyed) {
                detach(session, claim)
                return null
            }
            if (!session.frameworkCreated) return null

            if (session.attachment == null) {
                val registry = permissionRegistryLoader()
                if (!claimActive(generation, claim)) return null
                val staged = registry.stage(
                    launcher = session.launcher,
                    launchEligible = { launchEligible(generation) },
                )
                val accepted = synchronized(lock) {
                    val latest = current
                    if (
                        latest === session &&
                        latest.generation == generation &&
                        latest.activeClaim == claim &&
                        latest.frameworkCreated &&
                        !latest.destroyed &&
                        !latest.poisoned
                    ) {
                        latest.attachment = Attachment.Staged(staged)
                        true
                    } else {
                        false
                    }
                }
                if (!accepted) {
                    staged.attachment.detach()
                    return null
                }
                staged.attachment.wakeOnPendingCallback {
                    requestWork(generation, "process-permission-callback")
                }
                val result = staged.attachment.resume()
                rememberPreexistingRequest(session, claim, result)
                if (claimActive(generation, claim)) {
                    reportResume("$stage-bootstrap", result)
                }
            }

            session = synchronized(lock) {
                sessionForClaimLocked(generation, claim)
            } ?: return null
            if (session.destroyed) {
                detach(session, claim)
                return null
            }

            synchronizeActivation(session, claim)
            drainCallback(session, claim)
            reconcilePermissionObservation(session, claim)
            null
        } catch (failure: Throwable) {
            if (claimActive(generation, claim)) {
                report(AndroidPlatformActivityVpnPermissionLifecycleEvent.Failure(stage, failure))
                failure
            } else {
                null
            }
        }

    private fun clearScheduled(generation: Long, claim: WorkClaim?) = synchronized(lock) {
        current?.takeIf {
            it.generation == generation && (claim == null || it.activeClaim == claim)
        }?.let { session ->
            session.workScheduled = false
            session.retryWaiting = false
            session.retryToken += 1
            session.activeClaim = null
        }
    }

    private fun synchronizeActivation(session: Session, claim: WorkClaim) {
        var attachment = synchronized(lock) {
            session.takeIf { sessionForClaimLocked(it.generation, claim) === it }?.attachment
        } ?: return
        val shouldBeActive = launchEligible(session.generation)
        if (shouldBeActive && !rawAttachment(attachment).isCurrent()) {
            val replacement = permissionRegistryLoader().restageForeground(
                previous = rawAttachment(attachment),
                launchEligible = { launchEligible(session.generation) },
                launcher = session.launcher,
            )
            if (replacement == null) {
                reportResume("foreground-capability-unavailable", AndroidPlatformActivityVpnPermissionResumeResult.StaleAttachment)
                return
            }
            val accepted = synchronized(lock) {
                if (sessionForClaimLocked(session.generation, claim) === session && session.resumed) {
                    session.attachment = Attachment.Staged(replacement)
                    true
                } else false
            }
            if (!accepted) {
                replacement.attachment.detach()
                return
            }
            replacement.attachment.wakeOnPendingCallback {
                requestWork(session.generation, "process-permission-callback")
            }
            attachment = Attachment.Staged(replacement)
        }
        when (attachment) {
            is Attachment.Staged -> if (shouldBeActive) {
                val active = attachment.value.activate()
                val published = synchronized(lock) {
                    if (
                        current === session &&
                        session.activeClaim == claim &&
                        !session.destroyed &&
                        !session.poisoned
                    ) {
                        session.attachment = Attachment.Active(active)
                        true
                    } else false
                }
                if (!published) {
                    active.attachment.detach()
                    return
                }
                val result = active.attachment.resume()
                if (claimActive(session.generation, claim)) {
                    reportResume("activity-activated", result)
                }
            }
            is Attachment.Active -> if (shouldBeActive) {
                attachment.value.reactivate()
                if (!claimActive(session.generation, claim)) return
                val result = attachment.value.attachment.resume()
                if (claimActive(session.generation, claim)) {
                    reportResume("activity-reactivated", result)
                }
            } else {
                attachment.value.deactivate()
            }
        }
    }

    private fun drainCallback(session: Session, claim: WorkClaim) {
        val callback = synchronized(lock) {
            if (
                current !== session ||
                session.activeClaim != claim ||
                session.destroyed ||
                session.poisoned
            ) {
                null
            } else {
                session.callbacks.pending()
            }
        }
        val attachment = synchronized(lock) { session.attachment } ?: return
        val raw = when (attachment) {
            is Attachment.Staged -> attachment.value.attachment
            is Attachment.Active -> attachment.value.attachment
        }
        val transferred = raw.capturePendingCallback()
        if (transferred != null) {
            if (callback != null) {
                synchronized(lock) {
                    if (current === session && session.activeClaim == claim) {
                        session.callbacks.complete(callback)
                    }
                }
            }
            if (claimActive(session.generation, claim)) {
                report(AndroidPlatformActivityVpnPermissionLifecycleEvent.Callback(transferred))
            }
            return
        }
        if (callback == null) return
        val result = when {
            callback.expectedRequest != null ->
                raw.captureExactCallback(callback.expectedRequest, callback.granted)
            callback.attachmentGeneration != null && callback.attachmentGeneration != raw.generation ->
                AndroidPlatformActivityVpnPermissionCallbackResult.Unmatched
            else -> raw.captureCallback(callback.requestCode, callback.granted)
        }
        val publish = synchronized(lock) {
            if (
                current === session &&
                session.activeClaim == claim &&
                session.callbacks.complete(callback)
            ) {
                true
            } else {
                false
            }
        }
        if (publish) {
            report(AndroidPlatformActivityVpnPermissionLifecycleEvent.Callback(result))
        }
    }

    private fun rememberPreexistingRequest(
        session: Session,
        claim: WorkClaim,
        result: AndroidPlatformActivityVpnPermissionResumeResult,
    ) {
        val awaiting = result as? AndroidPlatformActivityVpnPermissionResumeResult.AwaitingCallback
            ?: return
        synchronized(lock) {
            if (sessionForClaimLocked(session.generation, claim) !== session) return
            session.preexistingRequest = awaiting.request
            if (
                session.resumed &&
                session.permissionObservationForegroundEpoch == session.foregroundEpoch
            ) {
                session.confirmedRecoveredRequest = awaiting.request
            }
        }
    }

    private fun reconcilePermissionObservation(session: Session, claim: WorkClaim) {
        val attachment = synchronized(lock) {
            if (
                sessionForClaimLocked(session.generation, claim) !== session ||
                !session.resumed
            ) {
                null
            } else {
                session.attachment?.let(::rawAttachment)
            }
        } ?: return

        val resumed = attachment.resume()
        val awaiting =
            resumed as? AndroidPlatformActivityVpnPermissionResumeResult.AwaitingCallback
        if (awaiting == null) {
            synchronized(lock) {
                if (sessionForClaimLocked(session.generation, claim) === session) {
                    session.lastReconciledObservationEpoch =
                        session.permissionObservationEpoch
                    if (
                        resumed == AndroidPlatformActivityVpnPermissionResumeResult.Idle ||
                        resumed is AndroidPlatformActivityVpnPermissionResumeResult.Settled
                    ) {
                        session.clearPermissionRecovery()
                    }
                }
            }
            if (claimActive(session.generation, claim)) {
                reportResume("permission-observation", resumed)
            }
            return
        }

        val input = permissionObservationInput(
            session = session,
            claim = claim,
            attachment = attachment,
            request = awaiting.request,
        ) ?: return
        val recovery = synchronized(lock) {
            if (sessionForClaimLocked(session.generation, claim) !== session) {
                return@synchronized null
            }
            val evidence = when (awaiting.request) {
                session.confirmedReturnRequest ->
                    AndroidPlatformActivityVpnPermissionReturnEvidence.ExactConsentReturn
                session.confirmedRecoveredRequest ->
                    AndroidPlatformActivityVpnPermissionReturnEvidence.RecoveredPendingConsent
                else -> AndroidPlatformActivityVpnPermissionReturnEvidence.None
            }
            val observations =
                if (session.unresolvedForegroundObservations == Int.MAX_VALUE) {
                    Int.MAX_VALUE
                } else {
                    session.unresolvedForegroundObservations + 1
                }
            PermissionRecoveryInput(
                evidence = evidence,
                observations = observations,
            )
        } ?: return
        when (
            AndroidPlatformActivityVpnPermissionRecoveryPolicy.decide(
                observation = input.observation,
                returnEvidence = recovery.evidence,
                unresolvedForegroundObservations = recovery.observations,
            )
        ) {
            AndroidPlatformActivityVpnPermissionRecoveryDecision.SynthesizeGranted ->
                settleObservedPermission(
                    session = session,
                    claim = claim,
                    input = input,
                    request = awaiting.request,
                    granted = true,
                )
            AndroidPlatformActivityVpnPermissionRecoveryDecision.SynthesizeDenied ->
                settleObservedPermission(
                    session = session,
                    claim = claim,
                    input = input,
                    request = awaiting.request,
                    granted = false,
                )
            AndroidPlatformActivityVpnPermissionRecoveryDecision.AwaitExactReturn ->
                recordUnresolvedObservation(
                    session = session,
                    claim = claim,
                    observationEpoch = input.observationEpoch,
                    observations = recovery.observations,
                )
            AndroidPlatformActivityVpnPermissionRecoveryDecision.RecoveryRequired ->
                recordRecoveryRequired(
                    session = session,
                    claim = claim,
                    observationEpoch = input.observationEpoch,
                    observations = recovery.observations,
                    request = awaiting.request,
                )
        }
    }

    private fun permissionObservationInput(
        session: Session,
        claim: WorkClaim,
        attachment: AndroidPlatformActivityVpnPermissionAttachment,
        request: AndroidActivityVpnPermissionLaunchRequest,
    ): PermissionObservationInput? {
        synchronized(lock) {
            if (
                sessionForClaimLocked(session.generation, claim) !== session ||
                !session.resumed
            ) {
                return null
            }
            if (session.permissionObservationEpoch > session.lastReconciledObservationEpoch) {
                return PermissionObservationInput(
                    attachment = attachment,
                    observation = session.permissionObservation,
                    observationEpoch = session.permissionObservationEpoch,
                )
            }
            if (session.permissionObservationForegroundEpoch == session.foregroundEpoch) {
                return null
            }
        }

        val observed = try {
            permissionObservationHandoff.observe {
                val observer = synchronized(lock) {
                    current?.takeIf {
                        it === session &&
                            it.generation == session.generation &&
                            it.activeClaim == claim &&
                            it.frameworkCreated &&
                            it.resumed &&
                            !it.destroyed &&
                            !it.poisoned &&
                            it.permissionObservationForegroundEpoch < it.foregroundEpoch
                    }?.permissionObserver
                } ?: return@observe AndroidActivityVpnPermissionGrantObservation.Unavailable
                observer.observe()
            }
        } catch (failure: Throwable) {
            report(
                AndroidPlatformActivityVpnPermissionLifecycleEvent.Failure(
                    stage = "pending-permission-framework-observation",
                    failure = failure,
                ),
            )
            AndroidActivityVpnPermissionGrantObservation.Unavailable
        }

        return synchronized(lock) {
            if (
                sessionForClaimLocked(session.generation, claim) !== session ||
                !session.resumed ||
                session.permissionObservationForegroundEpoch == session.foregroundEpoch
            ) {
                null
            } else {
                session.recordPermissionObservation(observed)
                if (session.preexistingRequest == request) {
                    session.confirmedRecoveredRequest = request
                }
                PermissionObservationInput(
                    attachment = attachment,
                    observation = observed,
                    observationEpoch = session.permissionObservationEpoch,
                )
            }
        }
    }

    private fun settleObservedPermission(
        session: Session,
        claim: WorkClaim,
        input: PermissionObservationInput,
        request: AndroidActivityVpnPermissionLaunchRequest,
        granted: Boolean,
    ) {
        val result = input.attachment.captureObservedPermission(request, granted)
        synchronized(lock) {
            if (sessionForClaimLocked(session.generation, claim) === session) {
                session.lastReconciledObservationEpoch = input.observationEpoch
                when (result) {
                    is AndroidPlatformActivityVpnPermissionCallbackResult.CaptureConflict,
                    AndroidPlatformActivityVpnPermissionCallbackResult.IgnoredCompletedDuplicate,
                    is AndroidPlatformActivityVpnPermissionCallbackResult.Settled,
                    AndroidPlatformActivityVpnPermissionCallbackResult.Unmatched,
                    -> session.clearPermissionRecovery()
                    AndroidPlatformActivityVpnPermissionCallbackResult.DeferredDuplicate,
                    AndroidPlatformActivityVpnPermissionCallbackResult.RejectedConflictingDuplicate,
                    AndroidPlatformActivityVpnPermissionCallbackResult.StaleAttachment,
                    -> Unit
                }
            }
        }
        if (claimActive(session.generation, claim)) {
            report(AndroidPlatformActivityVpnPermissionLifecycleEvent.Callback(result))
        }
    }

    private fun recordUnresolvedObservation(
        session: Session,
        claim: WorkClaim,
        observationEpoch: Long,
        observations: Int,
    ) = synchronized(lock) {
        if (sessionForClaimLocked(session.generation, claim) === session) {
            session.lastReconciledObservationEpoch = observationEpoch
            session.unresolvedForegroundObservations = observations
        }
    }

    private fun recordRecoveryRequired(
        session: Session,
        claim: WorkClaim,
        observationEpoch: Long,
        observations: Int,
        request: AndroidActivityVpnPermissionLaunchRequest,
    ) {
        val publish = synchronized(lock) {
            if (sessionForClaimLocked(session.generation, claim) !== session) {
                false
            } else {
                session.lastReconciledObservationEpoch = observationEpoch
                session.unresolvedForegroundObservations = observations
                if (session.recoveryRequiredReported) {
                    false
                } else {
                    session.recoveryRequiredReported = true
                    true
                }
            }
        }
        if (publish) {
            report(
                AndroidPlatformActivityVpnPermissionLifecycleEvent.Failure(
                    stage = "permission-callback-recovery-required",
                    failure = AndroidPlatformActivityVpnPermissionRecoveryRequiredException(
                        request,
                        observations,
                    ),
                ),
            )
        }
    }

    private fun rawAttachment(
        attachment: Attachment,
    ): AndroidPlatformActivityVpnPermissionAttachment = when (attachment) {
        is Attachment.Staged -> attachment.value.attachment
        is Attachment.Active -> attachment.value.attachment
    }

    private fun detach(session: Session, claim: WorkClaim) {
        val attachment = synchronized(lock) {
            if (sessionForClaimLocked(session.generation, claim) !== session) {
                null
            } else {
                session.attachment.also { session.attachment = null }
            }
        } ?: return
        when (attachment) {
            is Attachment.Staged -> attachment.value.attachment.detach()
            is Attachment.Active -> attachment.value.attachment.detach()
        }
    }

    private fun onOwnerTerminal(
        generation: Long,
        claim: WorkClaim,
        terminal: AndroidActivityAsyncTerminal,
    ) {
        if (terminal.kind == AndroidActivityAsyncTerminalKind.Succeeded) {
            val closeNow = synchronized(lock) {
                current?.takeIf {
                    it.generation == generation && it.closeRequested && it.activeClaim == null
                } != null
            }
            if (closeNow) asyncOwner.close()
            return
        }
        val poison = terminal.kind in setOf(
            AndroidActivityAsyncTerminalKind.RunningDeadlineExceededOutcomeUnknown,
            AndroidActivityAsyncTerminalKind.ClosedOutcomeUnknown,
        )
        val closeNow = synchronized(lock) {
            val session = sessionForClaimLocked(generation, claim) ?: return@synchronized false
            session.workScheduled = false
            session.retryWaiting = false
            session.retryToken += 1L
            session.activeClaim = null
            if (poison) {
                session.poisoned = true
                session.resumed = false
            }
            session.closeRequested
        }
        report(
            AndroidPlatformActivityVpnPermissionLifecycleEvent.Failure(
                "async-${terminal.name}",
                AndroidPlatformActivityVpnPermissionAsyncTerminalException(terminal),
            ),
        )
        if (closeNow) asyncOwner.close()
    }

    private fun onOwnerRejected(
        generation: Long,
        claim: WorkClaim,
        terminal: AndroidActivityAsyncTerminal,
    ) {
        val closeNow = synchronized(lock) {
            val session = sessionForClaimLocked(generation, claim) ?: return@synchronized false
            session.workScheduled = false
            session.retryWaiting = false
            session.retryToken += 1L
            session.activeClaim = null
            session.closeRequested
        }
        report(
            AndroidPlatformActivityVpnPermissionLifecycleEvent.Failure(
                "async-admission-${terminal.name}",
                AndroidPlatformActivityVpnPermissionAsyncTerminalException(terminal),
            ),
        )
        if (closeNow) asyncOwner.close()
    }

    private fun sessionForClaimLocked(generation: Long, claim: WorkClaim): Session? =
        current?.takeIf {
            it.generation == generation && it.activeClaim == claim && !it.poisoned
        }

    private fun claimActive(generation: Long, claim: WorkClaim): Boolean = synchronized(lock) {
        sessionForClaimLocked(generation, claim) != null
    }

    override fun close() {
        val closeNow = synchronized(lock) {
            val session = current
            if (session == null) {
                true
            } else {
                session.closeRequested = true
                session.activeClaim == null && !session.workScheduled
            }
        }
        if (closeNow) asyncOwner.close()
    }

    private fun reportResume(
        stage: String,
        result: AndroidPlatformActivityVpnPermissionResumeResult,
    ) = report(AndroidPlatformActivityVpnPermissionLifecycleEvent.Resume(stage, result))

    private fun report(event: AndroidPlatformActivityVpnPermissionLifecycleEvent) {
        try {
            reporter.report(event)
        } catch (_: Throwable) {
            // Observability must not change permission Authority or lifecycle fencing.
        }
    }

    private fun AndroidPlatformVpnPermissionCallbackMailbox.CaptureResult.callbackAdmissionOr(
        fallback: AndroidPlatformActivityVpnPermissionCallbackAdmission,
    ): AndroidPlatformActivityVpnPermissionCallbackAdmission = when (this) {
        AndroidPlatformVpnPermissionCallbackMailbox.CaptureResult.Buffered ->
            AndroidPlatformActivityVpnPermissionCallbackAdmission.Buffered
        AndroidPlatformVpnPermissionCallbackMailbox.CaptureResult.Duplicate ->
            AndroidPlatformActivityVpnPermissionCallbackAdmission.Duplicate
        AndroidPlatformVpnPermissionCallbackMailbox.CaptureResult.RejectedConflict ->
            AndroidPlatformActivityVpnPermissionCallbackAdmission.RejectedConflict
        AndroidPlatformVpnPermissionCallbackMailbox.CaptureResult.Unmatched -> fallback
    }

    private data class WorkClaim(
        val activityGeneration: Long,
        val claimID: Long,
    )

    private class Session(
        val generation: Long,
        val launcher: AndroidActivityVpnPermissionLauncher,
        val permissionObserver: AndroidActivityVpnPermissionGrantObserver?,
        var frameworkCreated: Boolean = false,
        var resumed: Boolean = false,
        var destroyed: Boolean = false,
        val callbacks: AndroidPlatformActivityVpnPermissionCallbackBuffer =
            AndroidPlatformActivityVpnPermissionCallbackBuffer(),
        var attachment: Attachment? = null,
        var workScheduled: Boolean = false,
        var workDirty: Boolean = false,
        var workStage: String = "created",
        var consecutiveFailures: Int = 0,
        var retryWaiting: Boolean = false,
        var retryToken: Long = 0,
        var nextClaimID: Long = 0,
        var activeClaim: WorkClaim? = null,
        var poisoned: Boolean = false,
        var closeRequested: Boolean = false,
        var launchedRequest: AndroidActivityVpnPermissionLaunchRequest? = null,
        var consentReturnArmed: Boolean = false,
        var preexistingRequest: AndroidActivityVpnPermissionLaunchRequest? = null,
        var confirmedReturnRequest: AndroidActivityVpnPermissionLaunchRequest? = null,
        var confirmedRecoveredRequest: AndroidActivityVpnPermissionLaunchRequest? = null,
        var permissionObservation: AndroidActivityVpnPermissionGrantObservation =
            AndroidActivityVpnPermissionGrantObservation.Unavailable,
        var permissionObservationEpoch: Long = 0L,
        var permissionObservationForegroundEpoch: Long = 0L,
        var lastReconciledObservationEpoch: Long = 0L,
        var foregroundEpoch: Long = 0L,
        var unresolvedForegroundObservations: Int = 0,
        var recoveryRequiredReported: Boolean = false,
    ) {
        fun nextClaim(): WorkClaim {
            check(nextClaimID < Long.MAX_VALUE) {
                "VPN permission lifecycle claim ID is exhausted"
            }
            nextClaimID += 1L
            return WorkClaim(generation, nextClaimID).also { activeClaim = it }
        }

        fun recordPermissionObservation(
            observation: AndroidActivityVpnPermissionGrantObservation,
        ) {
            check(permissionObservationEpoch < Long.MAX_VALUE) {
                "VPN permission observation epoch is exhausted"
            }
            permissionObservation = observation
            permissionObservationEpoch += 1L
            permissionObservationForegroundEpoch = foregroundEpoch
        }

        fun clearPermissionRecovery() {
            launchedRequest = null
            consentReturnArmed = false
            preexistingRequest = null
            confirmedReturnRequest = null
            confirmedRecoveredRequest = null
            unresolvedForegroundObservations = 0
            recoveryRequiredReported = false
        }
    }

    private data class PermissionObservationInput(
        val attachment: AndroidPlatformActivityVpnPermissionAttachment,
        val observation: AndroidActivityVpnPermissionGrantObservation,
        val observationEpoch: Long,
    )

    private data class PermissionRecoveryInput(
        val evidence: AndroidPlatformActivityVpnPermissionReturnEvidence,
        val observations: Int,
    )

    private sealed interface DrainDecision {
        data object Again : DrainDecision

        data object Done : DrainDecision

        data class RetryAfter(val delayMs: Long, val token: Long) : DrainDecision
    }

    private sealed interface Attachment {
        data class Staged(
            val value: AndroidPlatformActivityVpnPermissionLifecycleStagedAttachment,
        ) : Attachment

        data class Active(
            val value: AndroidPlatformActivityVpnPermissionLifecycleActiveAttachment,
        ) : Attachment
    }

    private companion object {
        const val MAX_AUTO_RETRIES = 3
        val RETRY_DELAYS_MS = longArrayOf(25L, 100L, 250L)
    }
}
