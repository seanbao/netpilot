package app.netpilot.android

/** Result of the narrow framework launch boundary. */
internal sealed interface AndroidActivityVpnPermissionLaunchOutcome {
    data object Launched : AndroidActivityVpnPermissionLaunchOutcome

    /** `VpnService.prepare(...) == null`; the framework has already granted permission. */
    data object PermissionAlreadyGranted : AndroidActivityVpnPermissionLaunchOutcome
}

/**
 * Activity-owned framework port. The only released value is callback correlation; complete
 * Authority, commands, claims, artifacts, and tunnel configuration never cross this boundary.
 */
internal fun interface AndroidActivityVpnPermissionLauncher {
    /** The framework call must cross or reject its launch boundary synchronously before returning. */
    fun launch(
        request: AndroidActivityVpnPermissionLaunchRequest,
    ): AndroidActivityVpnPermissionLaunchOutcome
}

internal sealed interface AndroidPlatformActivityVpnPermissionCallbackResult {
    data object Unmatched : AndroidPlatformActivityVpnPermissionCallbackResult

    data object StaleAttachment : AndroidPlatformActivityVpnPermissionCallbackResult

    /** The same callback is already being captured or settled by another caller. */
    data object DeferredDuplicate : AndroidPlatformActivityVpnPermissionCallbackResult

    /** A completed callback was delivered again; no Store or transition call was repeated. */
    data object IgnoredCompletedDuplicate : AndroidPlatformActivityVpnPermissionCallbackResult

    /** The same request code was replayed with a different result and was rejected. */
    data object RejectedConflictingDuplicate : AndroidPlatformActivityVpnPermissionCallbackResult

    data class CaptureConflict(
        val currentHostStateVersion: AndroidHostStateVersion,
    ) : AndroidPlatformActivityVpnPermissionCallbackResult

    data class Settled(
        /** Null only when this invocation resumed a callback that was already durable. */
        val capture: AndroidActivityVpnPermissionCaptureResult?,
        val settlement: AndroidPlatformVpnPermissionSettlementResult,
    ) : AndroidPlatformActivityVpnPermissionCallbackResult
}

internal sealed interface AndroidPlatformActivityVpnPermissionResumeResult {
    data object StaleAttachment : AndroidPlatformActivityVpnPermissionResumeResult

    data object Idle : AndroidPlatformActivityVpnPermissionResumeResult

    data class AwaitingCallback(
        val request: AndroidActivityVpnPermissionLaunchRequest,
        val adoptedFromDurableScan: Boolean,
    ) : AndroidPlatformActivityVpnPermissionResumeResult

    data class CallbackRetryPending(
        val request: AndroidActivityVpnPermissionLaunchRequest,
        val currentHostStateVersion: AndroidHostStateVersion?,
    ) : AndroidPlatformActivityVpnPermissionResumeResult

    data class Settled(
        val settlement: AndroidPlatformVpnPermissionSettlementResult,
    ) : AndroidPlatformActivityVpnPermissionResumeResult
}

internal open class AndroidPlatformActivityVpnPermissionHandlerException(
    message: String,
    cause: Throwable? = null,
) : IllegalStateException(message, cause)

/**
 * Two-phase one-shot publication holder for process composition.
 *
 * The handler factory stages the exact Registry it constructed from Repository-backed workers.
 * Only after the complete process composition succeeds may the process root publish it. Activity
 * code can obtain the Registry solely through [requirePublished]; failed/aborted construction never
 * exposes an attachable launcher boundary.
 */
internal class AndroidPlatformActivityVpnPermissionAttachmentRegistryOwner {
    private val lock = Any()
    private val publicationToken = Any()
    private var state: OwnerState = OwnerState.Empty

    fun stage(
        registry: AndroidPlatformActivityVpnPermissionAttachmentRegistry,
    ): AndroidPlatformActivityVpnPermissionAttachmentRegistry = synchronized(lock) {
        if (state != OwnerState.Empty) {
            fail("VPN permission attachment Registry owner was already staged or closed")
        }
        registry.stagePublication(publicationToken)
        state = OwnerState.Staged(registry)
        registry
    }

    fun publish(): AndroidPlatformActivityVpnPermissionAttachmentRegistry = synchronized(lock) {
        val staged = state as? OwnerState.Staged
            ?: fail("VPN permission attachment Registry is not staged exactly once")
        staged.registry.publish(publicationToken)
        state = OwnerState.Published(staged.registry)
        staged.registry
    }

    fun requirePublished(): AndroidPlatformActivityVpnPermissionAttachmentRegistry =
        synchronized(lock) {
            val published = state as? OwnerState.Published
                ?: fail("VPN permission attachment Registry is not published")
            published.registry.requirePublished(publicationToken)
        }

    fun abort() = synchronized(lock) {
        when (val current = state) {
            OwnerState.Empty -> state = OwnerState.Aborted
            is OwnerState.Staged -> {
                current.registry.abortPublication(publicationToken)
                state = OwnerState.Aborted
            }
            is OwnerState.Published -> {
                current.registry.abortPublication(publicationToken)
                state = OwnerState.Aborted
            }
            OwnerState.Aborted -> fail("VPN permission attachment Registry owner is already aborted")
        }
    }

    private fun fail(message: String): Nothing =
        throw AndroidPlatformActivityVpnPermissionHandlerException(message)

    private sealed interface OwnerState {
        data object Empty : OwnerState

        data class Staged(
            val registry: AndroidPlatformActivityVpnPermissionAttachmentRegistry,
        ) : OwnerState

        data class Published(
            val registry: AndroidPlatformActivityVpnPermissionAttachmentRegistry,
        ) : OwnerState

        data object Aborted : OwnerState
    }
}

/** Generation-scoped Activity capability. Old Activity instances can only fail closed. */
internal class AndroidPlatformActivityVpnPermissionAttachment internal constructor(
    private val owner: AndroidPlatformActivityVpnPermissionAttachmentRegistry,
    val generation: Long,
) {
    /**
     * Publishes this Activity as a framework-launch target.
     *
     * A newly created Activity may deliberately keep the attachment staged while
     * `super.onCreate` restores an already-delivered result. Callback correlation is usable in
     * that window, but the outbox must not launch a new permission Activity until activation.
     */
    fun activate(): AndroidPlatformActivityVpnPermissionActivationResult =
        owner.activate(generation)

    /** Retains callback correlation while revoking permission-launch eligibility. */
    fun deactivate(): Boolean = owner.deactivate(generation)

    fun resume(): AndroidPlatformActivityVpnPermissionResumeResult = owner.resume(generation)

    fun captureCallback(
        requestCode: Int,
        granted: Boolean,
    ): AndroidPlatformActivityVpnPermissionCallbackResult =
        owner.captureCallback(generation, requestCode, granted)

    internal fun captureExactCallback(
        request: AndroidActivityVpnPermissionLaunchRequest,
        granted: Boolean,
    ): AndroidPlatformActivityVpnPermissionCallbackResult =
        owner.captureExactCallback(generation, request, granted)

    /**
     * Captures an observed grant only for this attachment's exact active durable request.
     *
     * The caller never supplies a request code, so a recovered observation cannot be attached to a
     * later Start or to a request already superseded by Stop.
     */
    fun captureObservedPermission(
        request: AndroidActivityVpnPermissionLaunchRequest,
        granted: Boolean,
    ): AndroidPlatformActivityVpnPermissionCallbackResult =
        owner.captureObservedPermission(generation, request, granted)

    /**
     * Adopts only the process-mailbox callback whose complete launch identity matches this Registry.
     */
    fun capturePendingCallback(): AndroidPlatformActivityVpnPermissionCallbackResult? =
        owner.capturePendingCallback(generation)

    internal fun isCurrent(): Boolean = owner.isCurrent(generation)

    internal fun belongsTo(registry: AndroidPlatformActivityVpnPermissionAttachmentRegistry): Boolean =
        owner === registry

    internal fun wakeOnPendingCallback(wake: () -> Unit): Boolean =
        owner.wakeOnPendingCallback(generation, wake)

    fun detach(): Boolean = owner.detach(generation)
}

internal sealed interface AndroidPlatformActivityVpnPermissionActivationResult {
    data object Activated : AndroidPlatformActivityVpnPermissionActivationResult

    data object AlreadyActive : AndroidPlatformActivityVpnPermissionActivationResult

    data object StaleAttachment : AndroidPlatformActivityVpnPermissionActivationResult
}

/**
 * Process-owned, Activity-attached handler for one durable `RequestVpnPermission` capability.
 *
 * The outbox pump can claim this effect only while a launcher is attached. Launch admission is
 * generation fenced and the exact claim is retained process-locally for the one-shot callback.
 * Activity recreation adopts that binding without launching twice. Process recreation adopts an
 * already Claimed row from the Broker's durable scan; because Authority cannot prove whether the
 * prior framework call crossed its boundary, recovery also never launches it a second time. The
 * Activity lifecycle may instead settle the exact adopted request from a read-only framework grant
 * observation after the Activity is foreground.
 *
 * A callback first runs the Broker's O(1) exact-correlation CAS. Only `Committed` or `Replay` may
 * reach the settlement worker, always with the same claim. Conflict/exception retains the callback
 * value for a bounded retry on the next callback or Activity resume. A durable callback whose full
 * Authority settlement failed is likewise resumed without rewriting the callback row.
 */
internal class AndroidPlatformActivityVpnPermissionAttachmentRegistry(
    private val broker: AndroidActivityVpnPermissionBroker,
    private val settlementWorker: AndroidPlatformVpnPermissionResultSettlementWorker,
    private val clock: () -> Long = System::currentTimeMillis,
    private val callbackMailbox: AndroidPlatformVpnPermissionCallbackMailbox =
        AndroidPlatformVpnPermissionCallbackMailbox(),
) {
    private val lock = Any()
    private var publicationState: RegistryPublicationState = RegistryPublicationState.Unstaged
    private var publicationToken: Any? = null
    private var nextAttachmentGeneration = 0L
    private var attachment: AttachedLauncher? = null
    private var active: ActiveBinding? = null
    private var completed: CompletedBinding? = null

    fun attach(
        launcher: AndroidActivityVpnPermissionLauncher,
    ): AndroidPlatformActivityVpnPermissionAttachment =
        stageAttachment(launcher).also { attachment ->
            check(attachment.activate() == AndroidPlatformActivityVpnPermissionActivationResult.Activated) {
                "new VPN permission Activity attachment did not activate exactly once"
            }
        }

    /**
     * Installs callback correlation without making the Activity eligible for a new framework
     * launch. This is the only safe boundary before `Activity.super.onCreate`.
     */
    fun stageAttachment(
        launcher: AndroidActivityVpnPermissionLauncher,
        launchEligible: () -> Boolean = { true },
    ): AndroidPlatformActivityVpnPermissionAttachment = synchronized(lock) {
        requirePublishedLocked()
        newAttachment(launcher, launchEligible)
    }

    /** An existing foreground Activity may obtain a new capability, never revive its old one. */
    internal fun restageForegroundAttachment(
        previous: AndroidPlatformActivityVpnPermissionAttachment,
        launcher: AndroidActivityVpnPermissionLauncher,
        launchEligible: () -> Boolean,
    ): AndroidPlatformActivityVpnPermissionAttachment? = synchronized(lock) {
        requirePublishedLocked()
        if (!previous.belongsTo(this) || !launchEligible()) return@synchronized null
        val current = attachment
        if (current?.generation == previous.generation || current?.launchEligible?.invoke() == true) {
            return@synchronized null
        }
        newAttachment(launcher, launchEligible)
    }

    private fun newAttachment(
        launcher: AndroidActivityVpnPermissionLauncher,
        launchEligible: () -> Boolean,
    ): AndroidPlatformActivityVpnPermissionAttachment {
        if (nextAttachmentGeneration == Long.MAX_VALUE) {
            fail("VPN permission Activity attachment generation is exhausted")
        }
        val generation = nextAttachmentGeneration + 1
        nextAttachmentGeneration = generation
        attachment?.let(callbackMailbox::clearWakeOwner)
        attachment = AttachedLauncher(generation, launcher, active = false, launchEligible = launchEligible)
        return AndroidPlatformActivityVpnPermissionAttachment(this, generation)
    }

    internal fun isCurrent(generation: Long): Boolean = synchronized(lock) {
        publicationState == RegistryPublicationState.Published && attachment?.generation == generation
    }

    internal fun wakeOnPendingCallback(generation: Long, wake: () -> Unit): Boolean {
        val pending = synchronized(lock) {
            val current = attachment?.takeIf { it.generation == generation } ?: return false
            callbackMailbox.setWakeOwner(current, wake)
        }
        if (pending) wake()
        return true
    }

    internal fun isReady(): Boolean = synchronized(lock) {
        publicationState == RegistryPublicationState.Published && attachment?.active == true
    }

    internal fun activate(
        generation: Long,
    ): AndroidPlatformActivityVpnPermissionActivationResult = synchronized(lock) {
        val current = attachment
        when {
            current?.generation != generation ->
                AndroidPlatformActivityVpnPermissionActivationResult.StaleAttachment
            current.active -> AndroidPlatformActivityVpnPermissionActivationResult.AlreadyActive
            else -> {
                current.active = true
                AndroidPlatformActivityVpnPermissionActivationResult.Activated
            }
        }
    }

    internal fun deactivate(generation: Long): Boolean = synchronized(lock) {
        val current = attachment
        if (current?.generation != generation || !current.active) {
            false
        } else {
            current.active = false
            true
        }
    }

    internal fun handle(
        claim: AndroidHostCommandEffectClaim,
        nowUnixMs: Long,
    ) {
        synchronized(lock) { requirePublishedLocked() }
        requireClaimInput(claim, nowUnixMs)
        val request = try {
            broker.launchRequest(claim)
        } catch (failure: Throwable) {
            throw AndroidPlatformActivityVpnPermissionHandlerException(
                "VPN permission launch request did not bind durable Authority",
                failure,
            )
        }
        val retainedBeforeLaunch = synchronized(lock) { active }
        if (
            retainedBeforeLaunch != null &&
            (
                retainedBeforeLaunch.claim != claim ||
                    retainedBeforeLaunch.request != request
                ) &&
            !bindingStillDurableBeforeReplacement(
                retained = retainedBeforeLaunch,
                replacementClaim = claim,
                replacementRequest = request,
            )
        ) {
            retireSupersededBindingWithoutCallback(retainedBeforeLaunch)
        }
        val invocation = synchronized(lock) {
            val currentAttachment = attachment
                ?.takeIf { it.active }
                ?: fail("VPN permission Activity launcher is not active")
            val retained = active
            if (retained != null) {
                if (retained.claim == claim && retained.request == request) {
                    return
                }
                fail("another VPN permission capability is already active")
            }
            val binding = ActiveBinding(
                claim = claim,
                request = request,
                phase = BindingPhase.ReservedForLaunch,
            )
            active = binding
            LaunchInvocation(currentAttachment, binding)
        }
        try {
            callbackMailbox.bind(invocation.binding.request)
        } catch (failure: Throwable) {
            throw AndroidPlatformActivityVpnPermissionHandlerException(
                "VPN permission callback mailbox rejected the exact launch identity",
                failure,
            )
        }

        val outcome = try {
            // Serialize the synchronous framework boundary with attach/detach. A generation that
            // loses before this point cannot call its launcher later; a replacement arriving after
            // this point observes that the old launch already crossed its boundary.
            synchronized(lock) {
                if (
                    attachment?.generation != invocation.attachment.generation ||
                    active !== invocation.binding ||
                    invocation.binding.phase != BindingPhase.ReservedForLaunch
                ) {
                    invocation.binding.phase = BindingPhase.RecoveredAwaitingCallback
                    fail("VPN permission Activity attachment changed before launch")
                }
                invocation.binding.phase = BindingPhase.Launching
                invocation.attachment.launcher.launch(request)
            }
        } catch (failure: Throwable) {
            synchronized(lock) {
                if (active === invocation.binding) {
                    invocation.binding.phase = BindingPhase.LaunchOutcomeUncertain
                }
            }
            throw AndroidPlatformActivityVpnPermissionHandlerException(
                "VPN permission framework launch outcome is uncertain",
                failure,
            )
        }

        when (outcome) {
            AndroidActivityVpnPermissionLaunchOutcome.Launched -> synchronized(lock) {
                if (active === invocation.binding) {
                    invocation.binding.phase = BindingPhase.AwaitingCallback
                }
            }
            AndroidActivityVpnPermissionLaunchOutcome.PermissionAlreadyGranted -> {
                val task = synchronized(lock) {
                    val binding = active
                    if (binding !== invocation.binding) {
                        fail("VPN permission launch binding changed before granted result capture")
                    }
                    binding.pendingGranted = true
                    binding.processing = true
                    binding.phase = BindingPhase.CapturingCallback
                    CallbackTask(binding, captureRequired = true)
                }
                when (val result = runCallbackTask(task)) {
                    is CallbackPipelineResult.Conflict -> throw
                        AndroidPlatformActivityVpnPermissionHandlerException(
                            "already-granted VPN permission result lost its durable capture race",
                        )
                    is CallbackPipelineResult.Settled -> Unit
                }
            }
        }
    }

    internal fun resume(
        generation: Long,
    ): AndroidPlatformActivityVpnPermissionResumeResult {
        val prepared = synchronized(lock) {
            if (attachment?.generation != generation) {
                return AndroidPlatformActivityVpnPermissionResumeResult.StaleAttachment
            }
            val retained = active
            if (retained != null) {
                prepareResume(retained)
            } else {
                val recoveries = try {
                    broker.scanRecoveries()
                } catch (failure: Throwable) {
                    throw AndroidPlatformActivityVpnPermissionHandlerException(
                        "VPN permission durable recovery scan failed",
                        failure,
                    )
                }
                val recovery = recoveries.singleOrNull()
                    ?: return AndroidPlatformActivityVpnPermissionResumeResult.Idle
                val binding = ActiveBinding(
                    claim = recovery.claim,
                    request = recovery.request,
                    phase = BindingPhase.RecoveredAwaitingCallback,
                    pendingGranted = recovery.durableResultGranted,
                    callbackDurable = recovery.durableResultGranted != null,
                )
                active = binding
                prepareResume(binding, adoptedFromDurableScan = true)
            }
        }
        return when (prepared) {
            is ResumePreparation.Result -> prepared.result
            is ResumePreparation.Task -> when (val pipeline = runCallbackTask(prepared.task)) {
                is CallbackPipelineResult.Conflict ->
                    AndroidPlatformActivityVpnPermissionResumeResult.CallbackRetryPending(
                        request = prepared.task.binding.request,
                        currentHostStateVersion = pipeline.currentHostStateVersion,
                    )
                is CallbackPipelineResult.Settled ->
                    AndroidPlatformActivityVpnPermissionResumeResult.Settled(pipeline.settlement)
            }
        }
    }

    internal fun captureCallback(
        generation: Long,
        requestCode: Int,
        granted: Boolean,
    ): AndroidPlatformActivityVpnPermissionCallbackResult =
        captureCallback(
            generation = generation,
            requestCode = requestCode,
            granted = granted,
            expectedRequest = null,
        )

    internal fun captureExactCallback(
        generation: Long,
        request: AndroidActivityVpnPermissionLaunchRequest,
        granted: Boolean,
    ): AndroidPlatformActivityVpnPermissionCallbackResult =
        captureCallback(generation, request.requestCode, granted, expectedRequest = request)

    internal fun captureObservedPermission(
        generation: Long,
        request: AndroidActivityVpnPermissionLaunchRequest,
        granted: Boolean,
    ): AndroidPlatformActivityVpnPermissionCallbackResult {
        synchronized(lock) {
            if (attachment?.generation != generation) {
                return AndroidPlatformActivityVpnPermissionCallbackResult.StaleAttachment
            }
        }
        return captureCallback(
            generation = generation,
            requestCode = request.requestCode,
            granted = granted,
            expectedRequest = request,
        )
    }

    internal fun capturePendingCallback(
        generation: Long,
    ): AndroidPlatformActivityVpnPermissionCallbackResult? {
        val request = synchronized(lock) { active?.request } ?: return null
        val pending = callbackMailbox.pendingExact(request) ?: return null
        val result = captureCallback(
            generation = generation,
            requestCode = pending.request.requestCode,
            granted = pending.granted,
            expectedRequest = pending.request,
        )
        when (result) {
            is AndroidPlatformActivityVpnPermissionCallbackResult.CaptureConflict,
            is AndroidPlatformActivityVpnPermissionCallbackResult.IgnoredCompletedDuplicate,
            is AndroidPlatformActivityVpnPermissionCallbackResult.Settled,
            -> callbackMailbox.complete(pending)
            is AndroidPlatformActivityVpnPermissionCallbackResult.Unmatched,
            is AndroidPlatformActivityVpnPermissionCallbackResult.StaleAttachment,
            is AndroidPlatformActivityVpnPermissionCallbackResult.DeferredDuplicate,
            is AndroidPlatformActivityVpnPermissionCallbackResult.RejectedConflictingDuplicate,
            -> Unit
        }
        return result
    }

    private fun captureCallback(
        generation: Long,
        requestCode: Int,
        granted: Boolean,
        expectedRequest: AndroidActivityVpnPermissionLaunchRequest?,
    ): AndroidPlatformActivityVpnPermissionCallbackResult {
        val prepared = synchronized(lock) {
            if (attachment?.generation != generation) {
                return AndroidPlatformActivityVpnPermissionCallbackResult.StaleAttachment
            }
            val binding = active
            if (
                expectedRequest != null &&
                binding?.request != expectedRequest &&
                completed?.request != expectedRequest
            ) {
                return AndroidPlatformActivityVpnPermissionCallbackResult.Unmatched
            }
            if (binding == null) {
                val previous = completed
                return if (previous?.request?.requestCode != requestCode) {
                    AndroidPlatformActivityVpnPermissionCallbackResult.Unmatched
                } else if (previous.granted == granted) {
                    AndroidPlatformActivityVpnPermissionCallbackResult.IgnoredCompletedDuplicate
                } else {
                    AndroidPlatformActivityVpnPermissionCallbackResult.RejectedConflictingDuplicate
                }
            }
            if (binding.request.requestCode != requestCode) {
                return AndroidPlatformActivityVpnPermissionCallbackResult.Unmatched
            }
            val retainedResult = binding.pendingGranted
            if (retainedResult != null && retainedResult != granted) {
                return AndroidPlatformActivityVpnPermissionCallbackResult.RejectedConflictingDuplicate
            }
            if (binding.processing) {
                return AndroidPlatformActivityVpnPermissionCallbackResult.DeferredDuplicate
            }
            binding.pendingGranted = granted
            binding.processing = true
            if (binding.callbackDurable) {
                binding.phase = BindingPhase.SettlingDurableCallback
                CallbackTask(binding, captureRequired = false)
            } else {
                binding.phase = BindingPhase.CapturingCallback
                CallbackTask(binding, captureRequired = true)
            }
        }

        return when (val pipeline = runCallbackTask(prepared)) {
            is CallbackPipelineResult.Conflict ->
                AndroidPlatformActivityVpnPermissionCallbackResult.CaptureConflict(
                    pipeline.currentHostStateVersion,
                )
            is CallbackPipelineResult.Settled -> {
                AndroidPlatformActivityVpnPermissionCallbackResult.Settled(
                    capture = pipeline.capture,
                    settlement = pipeline.settlement,
                )
            }
        }
    }

    internal fun detach(generation: Long): Boolean = synchronized(lock) {
        if (attachment?.generation != generation) {
            false
        } else {
            attachment?.let(callbackMailbox::clearWakeOwner)
            attachment = null
            true
        }
    }

    internal fun stagePublication(token: Any) = synchronized(lock) {
        if (publicationState != RegistryPublicationState.Unstaged || publicationToken != null) {
            fail("VPN permission attachment Registry publication was already staged")
        }
        publicationToken = token
        publicationState = RegistryPublicationState.Staged
    }

    internal fun publish(token: Any) = synchronized(lock) {
        requirePublicationToken(token)
        if (publicationState != RegistryPublicationState.Staged) {
            fail("VPN permission attachment Registry cannot be published from its current state")
        }
        publicationState = RegistryPublicationState.Published
    }

    internal fun requirePublished(
        token: Any,
    ): AndroidPlatformActivityVpnPermissionAttachmentRegistry = synchronized(lock) {
        requirePublicationToken(token)
        requirePublishedLocked()
        this
    }

    internal fun abortPublication(token: Any) {
        val request = synchronized(lock) {
            requirePublicationToken(token)
            if (
                publicationState != RegistryPublicationState.Staged &&
                publicationState != RegistryPublicationState.Published
            ) {
                fail("VPN permission attachment Registry cannot be aborted from its current state")
            }
            val retainedRequest = active?.request
            publicationState = RegistryPublicationState.Aborted
            attachment?.let(callbackMailbox::clearWakeOwner)
            attachment = null
            active = null
            completed = null
            retainedRequest
        }
        request?.let(callbackMailbox::retire)
    }

    private fun prepareResume(
        binding: ActiveBinding,
        adoptedFromDurableScan: Boolean = false,
    ): ResumePreparation {
        if (binding.processing) {
            return ResumePreparation.Result(
                AndroidPlatformActivityVpnPermissionResumeResult.CallbackRetryPending(
                    request = binding.request,
                    currentHostStateVersion = null,
                ),
            )
        }
        val granted = binding.pendingGranted
        if (granted == null) {
            return ResumePreparation.Result(
                AndroidPlatformActivityVpnPermissionResumeResult.AwaitingCallback(
                    request = binding.request,
                    adoptedFromDurableScan = adoptedFromDurableScan,
                ),
            )
        }
        binding.processing = true
        binding.phase = if (binding.callbackDurable) {
            BindingPhase.SettlingDurableCallback
        } else {
            BindingPhase.CapturingCallback
        }
        return ResumePreparation.Task(
            CallbackTask(binding, captureRequired = !binding.callbackDurable),
        )
    }

    private fun runCallbackTask(
        task: CallbackTask,
    ): CallbackPipelineResult {
        val binding = task.binding
        val granted = binding.pendingGranted
            ?: return pipelineFailure(binding, "VPN permission callback value is absent")
        var capture: AndroidActivityVpnPermissionCaptureResult? = null
        if (task.captureRequired) {
            capture = try {
                broker.captureCallback(binding.request, granted)
            } catch (failure: Throwable) {
                retainCallbackFailure(binding, callbackDurable = false)
                throw AndroidPlatformActivityVpnPermissionHandlerException(
                    "VPN permission callback durable capture failed",
                    failure,
                )
            }
            if (capture is AndroidActivityVpnPermissionCaptureResult.Conflict) {
                if (bindingStillDurable(binding)) {
                    retainCallbackFailure(binding, callbackDurable = false)
                } else {
                    retireSupersededBinding(binding, granted)
                }
                return CallbackPipelineResult.Conflict(capture.currentHostStateVersion)
            }
            synchronized(lock) {
                if (active !== binding) {
                    fail("VPN permission callback binding changed after durable capture")
                }
                binding.callbackDurable = true
                binding.phase = BindingPhase.SettlingDurableCallback
            }
        }

        val settlement = try {
            settlementWorker.settle(binding.claim, positiveClock())
        } catch (failure: Throwable) {
            retainCallbackFailure(binding, callbackDurable = true)
            throw AndroidPlatformActivityVpnPermissionHandlerException(
                "VPN permission durable callback settlement failed",
                failure,
            )
        }
        synchronized(lock) {
            if (active !== binding) {
                fail("VPN permission callback binding changed after settlement")
            }
            completed = CompletedBinding(binding.request, granted)
            active = null
        }
        callbackMailbox.retire(binding.request)
        return CallbackPipelineResult.Settled(capture, settlement)
    }

    private fun retainCallbackFailure(
        binding: ActiveBinding,
        callbackDurable: Boolean,
    ) = synchronized(lock) {
        if (active === binding) {
            binding.processing = false
            binding.callbackDurable = callbackDurable
            binding.phase = if (callbackDurable) {
                BindingPhase.DurableCallbackPendingSettlement
            } else {
                BindingPhase.CallbackCapturePending
            }
        }
    }

    /**
     * A callback conflict or a later launch can observe that Stop atomically removed the old effect
     * and registration. Retain genuine transient conflicts, but retire a binding that no longer has
     * exact durable correlation after a terminal Stop so it cannot block the next Start in this
     * process. Lease expiry and recovery eligibility are intentionally not retirement evidence.
     */
    private fun bindingStillDurable(binding: ActiveBinding): Boolean = runCatching {
        when (broker.correlationStatus(binding.claim, binding.request)) {
            AndroidActivityVpnPermissionCorrelationStatus.Live -> true
            AndroidActivityVpnPermissionCorrelationStatus.SupersededByStop -> false
            AndroidActivityVpnPermissionCorrelationStatus.Corrupt -> true
        }
    }.getOrDefault(true)

    private fun bindingStillDurableBeforeReplacement(
        retained: ActiveBinding,
        replacementClaim: AndroidHostCommandEffectClaim,
        replacementRequest: AndroidActivityVpnPermissionLaunchRequest,
    ): Boolean = runCatching {
        when (
            broker.correlationStatusBeforeReplacement(
                retainedClaim = retained.claim,
                retainedRequest = retained.request,
                replacementClaim = replacementClaim,
                replacementRequest = replacementRequest,
            )
        ) {
            AndroidActivityVpnPermissionCorrelationStatus.Live -> true
            AndroidActivityVpnPermissionCorrelationStatus.SupersededByStop -> false
            AndroidActivityVpnPermissionCorrelationStatus.Corrupt -> true
        }
    }.getOrDefault(true)

    private fun retireSupersededBinding(
        binding: ActiveBinding,
        granted: Boolean,
    ) {
        val retired = synchronized(lock) {
            if (active === binding) {
                completed = CompletedBinding(binding.request, granted)
                active = null
                true
            } else {
                false
            }
        }
        if (retired) callbackMailbox.retire(binding.request)
    }

    private fun retireSupersededBindingWithoutCallback(binding: ActiveBinding) {
        val retired = synchronized(lock) {
            if (active === binding && !binding.processing) {
                active = null
                true
            } else {
                false
            }
        }
        if (retired) callbackMailbox.retire(binding.request)
    }

    private fun pipelineFailure(
        binding: ActiveBinding,
        message: String,
    ): Nothing {
        retainCallbackFailure(binding, callbackDurable = binding.callbackDurable)
        fail(message)
    }

    private fun requireClaimInput(
        claim: AndroidHostCommandEffectClaim,
        nowUnixMs: Long,
    ) {
        if (
            nowUnixMs <= 0 ||
            claim.kind != AndroidHostCommandEffectKind.RequestVpnPermission ||
            nowUnixMs >= claim.leaseUntilUnixMs
        ) {
            fail("VPN permission outbox input is not one active permission claim")
        }
    }

    private fun requirePublicationToken(token: Any) {
        if (publicationToken !== token) {
            fail("VPN permission attachment Registry publication owner is stale")
        }
    }

    private fun requirePublishedLocked() {
        if (publicationState != RegistryPublicationState.Published) {
            fail("VPN permission attachment Registry is not published")
        }
    }

    private fun positiveClock(): Long {
        val value = try {
            clock()
        } catch (failure: Throwable) {
            throw AndroidPlatformActivityVpnPermissionHandlerException(
                "VPN permission settlement clock failed",
                failure,
            )
        }
        if (value <= 0) fail("VPN permission settlement clock is not positive")
        return value
    }

    private fun fail(message: String): Nothing =
        throw AndroidPlatformActivityVpnPermissionHandlerException(message)

    private data class AttachedLauncher(
        val generation: Long,
        val launcher: AndroidActivityVpnPermissionLauncher,
        var active: Boolean,
        val launchEligible: () -> Boolean,
    )

    private data class LaunchInvocation(
        val attachment: AttachedLauncher,
        val binding: ActiveBinding,
    )

    private data class ActiveBinding(
        val claim: AndroidHostCommandEffectClaim,
        val request: AndroidActivityVpnPermissionLaunchRequest,
        var phase: BindingPhase,
        var pendingGranted: Boolean? = null,
        var callbackDurable: Boolean = false,
        var processing: Boolean = false,
    )

    private data class CompletedBinding(
        val request: AndroidActivityVpnPermissionLaunchRequest,
        val granted: Boolean,
    )

    private data class CallbackTask(
        val binding: ActiveBinding,
        val captureRequired: Boolean,
    )

    private sealed interface ResumePreparation {
        data class Result(
            val result: AndroidPlatformActivityVpnPermissionResumeResult,
        ) : ResumePreparation

        data class Task(
            val task: CallbackTask,
        ) : ResumePreparation
    }

    private sealed interface CallbackPipelineResult {
        data class Conflict(
            val currentHostStateVersion: AndroidHostStateVersion,
        ) : CallbackPipelineResult

        data class Settled(
            val capture: AndroidActivityVpnPermissionCaptureResult?,
            val settlement: AndroidPlatformVpnPermissionSettlementResult,
        ) : CallbackPipelineResult
    }

    private enum class BindingPhase {
        ReservedForLaunch,
        Launching,
        AwaitingCallback,
        LaunchOutcomeUncertain,
        RecoveredAwaitingCallback,
        CapturingCallback,
        CallbackCapturePending,
        SettlingDurableCallback,
        DurableCallbackPendingSettlement,
    }

    private enum class RegistryPublicationState {
        Unstaged,
        Staged,
        Published,
        Aborted,
    }
}

/** Factory-safe handler view; Activity code keeps only the pre-created attachment registry. */
internal class AndroidPlatformActivityVpnPermissionOutboxHandler(
    private val registry: AndroidPlatformActivityVpnPermissionAttachmentRegistry,
) : AndroidPlatformOutboxClaimHandler {
    override fun isReady(): Boolean = registry.isReady()

    override fun handle(
        claim: AndroidHostCommandEffectClaim,
        nowUnixMs: Long,
    ) = registry.handle(claim, nowUnixMs)
}
