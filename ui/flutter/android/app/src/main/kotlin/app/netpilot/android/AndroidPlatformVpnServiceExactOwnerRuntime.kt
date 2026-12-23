package app.netpilot.android

import java.nio.ByteBuffer
import java.nio.charset.CodingErrorAction
import java.nio.charset.StandardCharsets
import java.util.concurrent.CompletableFuture

/** Complete physical-resource observation for the durable VpnService runtime. */
internal data class AndroidPlatformVpnServiceResourceEvidence(
    /** One unchanged even seqlock value covering every field in this evidence vector. */
    val resourceRevision: Long,
    val declaredOwner: AndroidTunnelArtifactOwner?,
    val commandOwner: AndroidTunnelSessionRef?,
    val monitorOwner: AndroidTunnelSessionRef?,
    val tunOwner: AndroidTunnelSessionRef?,
    val commandServerActive: Boolean,
    val runtimeMonitorActive: Boolean,
    val tunOpen: Boolean,
    val networkMonitorRunning: Boolean,
    /** True only with a current route and DNS publication for this settled TUN. */
    val networkReady: Boolean,
    /** Mihomo system-stack owner must remain routed through the TUN; upstream FDs use protect(). */
    val selfExcludedFromVpn: Boolean = false,
    /** Exact generation of the currently open TUN descriptor. */
    val tunGeneration: Long? = null,
    /** Reserved generation not yet attached to a TUN descriptor. */
    val pendingTunGeneration: Long? = null,
    /** Exact generation retained by an unfinished descriptor-close receipt. */
    val closingTunGeneration: Long? = null,
    /** The exact registered attachment survived loss of its route after TUN commit. */
    val networkHandoffPending: Boolean = false,
) {
    val networkRegistrationConfirmed: Boolean
        get() = networkReady xor networkHandoffPending

    /**
     * Returns the one complete owner, or null only for a completely empty runtime.
     *
     * Any mixture of present and absent resources is deliberately not projected as an owner. A
     * descriptor remembered by Kotlin while its TUN or embedded-engine service is absent is no stronger
     * than an open TUN whose applied artifact cannot be proved; both are outcome uncertainty.
     */
    fun requireCompleteOwner(): AndroidTunnelArtifactOwner? = requireOwner(allowHandoff = false)

    /** For observing and releasing an established owner, never for authorizing traffic. */
    fun requireRetainedOwner(): AndroidTunnelArtifactOwner? = requireOwner(allowHandoff = true)

    private fun requireOwner(allowHandoff: Boolean): AndroidTunnelArtifactOwner? {
        check(resourceRevision >= 0 && resourceRevision % 2L == 0L) {
            "VpnService resource evidence does not have a stable even revision"
        }
        check(!networkReady || networkMonitorRunning) {
            "VpnService network readiness exists without a running monitor"
        }
        check(!networkHandoffPending || (networkMonitorRunning && !networkReady)) {
            "VpnService network handoff requires an attached monitor without a ready route"
        }
        check(!tunOpen || !selfExcludedFromVpn) {
            "Mihomo system-stack owner UID is excluded from its active VPN"
        }
        val activeFlags = listOf(
            commandServerActive,
            runtimeMonitorActive,
            tunOpen,
            networkMonitorRunning,
        )
        if (activeFlags.none { it }) {
            check(declaredOwner == null && commandOwner == null && monitorOwner == null && tunOwner == null) {
                "empty VpnService runtime retained native owner metadata"
            }
            check(
                tunGeneration == null &&
                    pendingTunGeneration == null &&
                    closingTunGeneration == null,
            ) {
                "empty VpnService runtime retained a TUN generation"
            }
            return null
        }
        check(activeFlags.all { it }) { "VpnService runtime resources are only partially active" }
        check(networkReady || (allowHandoff && networkHandoffPending)) {
            "VpnService default-network monitor is not ready for its owner"
        }
        check(
            tunGeneration != null &&
                tunGeneration > 0L &&
                pendingTunGeneration == null &&
                closingTunGeneration == null,
        ) {
            "active VpnService runtime does not own one settled TUN generation"
        }
        val owner = checkNotNull(declaredOwner) {
            "active VpnService runtime omitted its artifact owner"
        }
        val expectedRef = owner.sessionCursor.ref
        check(
            commandOwner == expectedRef &&
                monitorOwner == expectedRef &&
                tunOwner == expectedRef,
        ) { "VpnService runtime resources disagree on their exact session owner" }
        return owner
    }
}

/** Physical side effects owned by one Service instance; this boundary never receives a Store. */
internal interface AndroidPlatformVpnServiceExactOwnerResources {
    fun snapshot(): AndroidPlatformVpnServiceResourceEvidence

    fun start(command: AndroidPlatformVpnServiceNativeCommand.Start, config: String)

    fun reload(command: AndroidPlatformVpnServiceNativeCommand.Reload, config: String)

    fun rollback(command: AndroidPlatformVpnServiceNativeCommand.Rollback, config: String)

    fun release(owner: AndroidTunnelArtifactOwner)

    /**
     * Releases every process resource after Android revokes or destroys this exact Service.
     *
     * Implementations must throw when complete physical release cannot be proved. Retirement uses
     * that failure to remain retryable instead of publishing a false successful terminal state.
     */
    fun abandon()
}

internal sealed interface AndroidPlatformVpnServiceNativeOperationResult {
    data object Completed : AndroidPlatformVpnServiceNativeOperationResult

    data class RejectedBeforeDispatch(val detail: String) :
        AndroidPlatformVpnServiceNativeOperationResult

    /**
     * The accepted call has stopped executing by the time this result is returned.
     *
     * This is not terminal proof by itself. The exact-owner runtime must still prove that the
     * complete physical resource vector equals the pre-dispatch owner before publishing failure.
     */
    data class FailedAfterDispatch(val detail: String) :
        AndroidPlatformVpnServiceNativeOperationResult

    data class OutcomeUncertain(val detail: String) :
        AndroidPlatformVpnServiceNativeOperationResult
}

internal fun interface AndroidPlatformVpnServiceNativeOperationRunner {
    fun run(name: String, operation: () -> Unit): AndroidPlatformVpnServiceNativeOperationResult
}

/** A precise transient observation: accepted native work is still inside its exact runtime lane. */
internal class AndroidPlatformVpnServiceNativeOperationInFlightException :
    IllegalStateException("durable native operation is in flight")

/**
 * Settling bridge onto the process-wide single native-operation lane.
 *
 * A dispatcher rejection proves [operation] never ran. Once accepted, this bridge waits until the
 * native call has actually settled, even if the waiting Host thread is interrupted. Publishing an
 * arbitrary wall-clock timeout while an uninterruptible gomobile call can still mutate Mihomo/TUN
 * creates two concurrent truths; settling first keeps the durable Host boundary exact.
 *
 * A completed native exception is returned as a distinct settled failure. It is not terminal proof
 * by itself because the call may have partially changed physical resources; the exact-owner layer
 * may publish terminal failure only after a stable full-resource snapshot proves the original
 * owner is unchanged. No accepted call can mutate resources after this method returns.
 */
internal class AndroidPlatformVpnServiceSettlingNativeOperationRunner(
    private val dispatcher: AndroidTunnelNativeDispatcher,
) : AndroidPlatformVpnServiceNativeOperationRunner {
    override fun run(
        name: String,
        operation: () -> Unit,
    ): AndroidPlatformVpnServiceNativeOperationResult {
        val completion = CompletableFuture<NativeOperationCompletion>()
        val accepted = try {
            dispatcher.dispatchOperation(
                name = name,
                onDiscardedBeforeStart = { detail ->
                    completion.complete(NativeOperationCompletion.Discarded(detail))
                },
                action = {
                    try {
                        operation()
                        completion.complete(NativeOperationCompletion.Completed)
                    } catch (failure: Throwable) {
                        completion.complete(NativeOperationCompletion.Failed(failure))
                    }
                },
            )
        } catch (failure: Throwable) {
            return AndroidPlatformVpnServiceNativeOperationResult.OutcomeUncertain(
                detail("native operation dispatcher failed", failure),
            )
        }
        if (!accepted) {
            return AndroidPlatformVpnServiceNativeOperationResult.RejectedBeforeDispatch(
                "native operation lane rejected the request before dispatch",
            )
        }
        var interrupted = false
        try {
            while (true) {
                try {
                    return when (val terminal = completion.get()) {
                        NativeOperationCompletion.Completed ->
                            AndroidPlatformVpnServiceNativeOperationResult.Completed
                        is NativeOperationCompletion.Discarded ->
                            AndroidPlatformVpnServiceNativeOperationResult.RejectedBeforeDispatch(
                                AndroidRuntimeApplyOutcome.sanitizeError(
                                    "accepted native operation was cancelled before start: " +
                                        terminal.detail,
                                ),
                            )
                        is NativeOperationCompletion.Failed ->
                            AndroidPlatformVpnServiceNativeOperationResult.FailedAfterDispatch(
                                detail("native operation failed after dispatch", terminal.failure),
                            )
                    }
                } catch (_: InterruptedException) {
                    interrupted = true
                }
            }
        } finally {
            if (interrupted) {
                Thread.currentThread().interrupt()
            }
        }
    }

    private fun detail(prefix: String, failure: Throwable): String =
        AndroidRuntimeApplyOutcome.sanitizeError(
            "$prefix: ${failure.message ?: failure.javaClass.simpleName}",
        )

    private sealed interface NativeOperationCompletion {
        data object Completed : NativeOperationCompletion

        data class Discarded(val detail: String) : NativeOperationCompletion

        data class Failed(val failure: Throwable) : NativeOperationCompletion
    }
}

/**
 * Compatibility-free, Repository-free runtime for the five durable native effect kinds.
 *
 * [expectedOwner] is published only after every physical resource proves the same complete
 * [AndroidTunnelArtifactOwner]. Once an accepted native call becomes uncertain, neither a later
 * completion nor a superficially healthy subset of resources can recreate authority: this
 * Service instance stays poisoned until Android replaces it.
 */
internal class AndroidPlatformVpnServiceExactOwnerRuntime(
    private val resources: AndroidPlatformVpnServiceExactOwnerResources,
    private val operationRunner: AndroidPlatformVpnServiceNativeOperationRunner,
    private val witnessFactory: () -> String,
    /** Required only for claim-bound cold recovery; ordinary same-process operations need none. */
    private val serviceIdentity: AndroidPlatformNativeRuntimeServiceIdentity? = null,
) : AndroidPlatformVpnServiceNativeRuntimePort {
    private val lock = Any()
    private var expectedOwner: AndroidTunnelArtifactOwner? = null
    private var nextOperationToken = 0L
    private var activeOperationToken: Long? = null
    private var poisonReason: String? = null

    fun snapshotOwner(): AndroidTunnelArtifactOwner? = synchronized(lock) {
        requireObservableEvidenceLocked().declaredOwner
    }

    fun confirmsOwner(ref: AndroidTunnelSessionRef): Boolean = runCatching {
        snapshotOwner()?.sessionCursor?.ref == ref
    }.getOrDefault(false)

    fun markExternalUncertainty(detail: String) = synchronized(lock) {
        poisonLocked(detail)
    }

    fun abandon() {
        synchronized(lock) {
            poisonLocked("VpnService instance abandoned its durable native runtime")
        }
        resources.abandon()
    }

    override fun start(
        command: AndroidPlatformVpnServiceNativeCommand.Start,
    ): AndroidPlatformVpnServiceNativeRuntimeOutcome = executeReplacement(
        name = operationName("start", command.desiredOwner),
        expectedBefore = null,
        expectedAfter = command.desiredOwner,
        artifact = command.desiredArtifact,
        profileID = command.profileID,
        clashPort = command.clashPort,
        operation = { config -> resources.start(command, config) },
        recovery = null,
        recoveryOperation = null,
    )

    override fun reload(
        command: AndroidPlatformVpnServiceNativeCommand.Reload,
    ): AndroidPlatformVpnServiceNativeRuntimeOutcome = executeReplacement(
        name = operationName("reload", command.desiredOwner),
        expectedBefore = command.appliedOwner,
        expectedAfter = command.desiredOwner,
        artifact = command.desiredArtifact,
        profileID = command.profileID,
        clashPort = command.clashPort,
        operation = { config -> resources.reload(command, config) },
        recovery = command.verifiedRecovery,
        recoveryOperation = { config ->
            resources.start(
                AndroidPlatformVpnServiceNativeCommand.Start(
                    desiredOwner = command.desiredOwner,
                    desiredArtifact = command.desiredArtifact,
                    profileID = command.profileID,
                    clashPort = command.clashPort,
                ),
                config,
            )
        },
    )

    override fun rollback(
        command: AndroidPlatformVpnServiceNativeCommand.Rollback,
    ): AndroidPlatformVpnServiceNativeRuntimeOutcome = executeReplacement(
        name = operationName("rollback", command.restoredOwner),
        expectedBefore = command.failedOwner,
        expectedAfter = command.restoredOwner,
        artifact = command.restoredArtifact,
        profileID = command.profileID,
        clashPort = command.clashPort,
        operation = { config -> resources.rollback(command, config) },
        recovery = command.verifiedRecovery,
        recoveryOperation = { config ->
            resources.start(
                AndroidPlatformVpnServiceNativeCommand.Start(
                    desiredOwner = command.restoredOwner,
                    desiredArtifact = command.restoredArtifact,
                    profileID = command.profileID,
                    clashPort = command.clashPort,
                ),
                config,
            )
        },
    )

    override fun stop(
        command: AndroidPlatformVpnServiceNativeCommand.Stop,
    ): AndroidPlatformVpnServiceNativeRuntimeOutcome = executeRelease(
        "stop",
        command.releasedOwner,
    )

    override fun cleanup(
        command: AndroidPlatformVpnServiceNativeCommand.Cleanup,
    ): AndroidPlatformVpnServiceNativeRuntimeOutcome = executeRelease(
        "cleanup",
        command.releasedOwner,
    )

    private fun executeReplacement(
        name: String,
        expectedBefore: AndroidTunnelArtifactOwner?,
        expectedAfter: AndroidTunnelArtifactOwner,
        artifact: AndroidPlatformNativeArtifact,
        profileID: String,
        clashPort: Int,
        operation: (String) -> Unit,
        recovery: AndroidPlatformNativeRuntimeVerifiedRecovery?,
        recoveryOperation: ((String) -> Unit)?,
    ): AndroidPlatformVpnServiceNativeRuntimeOutcome {
        val admission = synchronized(lock) {
            val evidence = try {
                requireObservableEvidenceLocked()
            } catch (failure: Throwable) {
                return@synchronized Begin.Finished(
                    uncertainLocked(
                        failure.message ?: "durable native runtime evidence is unavailable",
                    ),
                )
            }
            val current = evidence.declaredOwner
            val recoverFromEmpty =
                current == null &&
                    expectedBefore != null &&
                    recovery != null &&
                    recoveryOperation != null &&
                    recovery.currentServiceIdentity == serviceIdentity &&
                    recovery.expectedOwnerBeforeLoss == expectedBefore &&
                    recovery.desiredOwner == expectedAfter
            if (current != expectedBefore && !recoverFromEmpty) {
                return@synchronized Begin.Finished(
                    uncertainLocked(
                        "durable native owner changed before the requested replacement",
                    ),
                )
            }
            if (evidence.networkHandoffPending) {
                return@synchronized Begin.Finished(
                    rejectedLocked("waiting for the current VPN network handoff"),
                )
            }
            val config = try {
                validateMaterialization(artifact, expectedAfter, profileID, clashPort)
            } catch (failure: Throwable) {
                return@synchronized Begin.Finished(
                    terminalFailureLocked(
                        current,
                        "native materialization is invalid: " +
                            (failure.message ?: failure.javaClass.simpleName),
                    ),
                )
            }
            Begin.Ready(
                token = beginOperationLocked(),
                config = config,
                recoverFromEmpty = recoverFromEmpty,
                ownerBeforeDispatch = current,
            )
        }
        if (admission is Begin.Finished) return admission.outcome
        admission as Begin.Ready
        val execution = runAcceptedOperation(name) {
            val config = requireNotNull(admission.config)
            if (admission.recoverFromEmpty) {
                checkNotNull(recoveryOperation)(config)
            } else {
                operation(config)
            }
        }
        return synchronized(lock) {
            settleOperationLocked(admission.token, execution)?.let { return@synchronized it }
            when (execution) {
                is AndroidPlatformVpnServiceNativeOperationResult.RejectedBeforeDispatch ->
                    rejectedLocked(execution.detail)
                is AndroidPlatformVpnServiceNativeOperationResult.OutcomeUncertain ->
                    uncertainLocked(execution.detail)
                is AndroidPlatformVpnServiceNativeOperationResult.FailedAfterDispatch ->
                    settleFailedOperationLocked(
                        ownerBeforeDispatch = admission.ownerBeforeDispatch,
                        detail = execution.detail,
                        stage = "replacement failure",
                    )
                AndroidPlatformVpnServiceNativeOperationResult.Completed -> {
                    val observed = try {
                        resources.snapshot().requireCompleteOwner()
                    } catch (failure: Throwable) {
                        return@synchronized uncertainLocked(
                            "replacement completion: " +
                                (failure.message ?: failure.javaClass.simpleName),
                        )
                    }
                    if (observed != expectedAfter) {
                        uncertainLocked(
                            "native replacement completed without its exact artifact owner",
                        )
                    } else {
                        expectedOwner = expectedAfter
                        AndroidPlatformVpnServiceNativeRuntimeOutcome.Succeeded(
                            externalWitnessID = nextWitnessLocked(),
                            observedOwner = expectedAfter,
                        )
                    }
                }
            }
        }
    }

    private fun executeRelease(
        operationName: String,
        releasedOwner: AndroidTunnelArtifactOwner,
    ): AndroidPlatformVpnServiceNativeRuntimeOutcome {
        val admission = synchronized(lock) {
            val current = try {
                requireObservableEvidenceLocked().declaredOwner
            } catch (failure: Throwable) {
                return@synchronized Begin.Finished(
                    uncertainLocked(
                        failure.message ?: "durable native runtime evidence is unavailable",
                    ),
                )
            }
            if (current != releasedOwner) {
                return@synchronized Begin.Finished(
                    uncertainLocked("durable native cleanup owner changed before release"),
                )
            }
            Begin.Ready(
                token = beginOperationLocked(),
                ownerBeforeDispatch = current,
            )
        }
        if (admission is Begin.Finished) return admission.outcome
        admission as Begin.Ready
        val execution = runAcceptedOperation(
            name = operationName(operationName, releasedOwner),
            operation = { resources.release(releasedOwner) },
        )
        return synchronized(lock) {
            settleOperationLocked(admission.token, execution)?.let { return@synchronized it }
            when (execution) {
                is AndroidPlatformVpnServiceNativeOperationResult.RejectedBeforeDispatch ->
                    rejectedLocked(execution.detail)
                is AndroidPlatformVpnServiceNativeOperationResult.OutcomeUncertain ->
                    uncertainLocked(execution.detail)
                is AndroidPlatformVpnServiceNativeOperationResult.FailedAfterDispatch ->
                    settleFailedOperationLocked(
                        ownerBeforeDispatch = admission.ownerBeforeDispatch,
                        detail = execution.detail,
                        stage = "cleanup failure",
                    )
                AndroidPlatformVpnServiceNativeOperationResult.Completed -> {
                    val observed = try {
                        resources.snapshot().requireCompleteOwner()
                    } catch (failure: Throwable) {
                        return@synchronized uncertainLocked(
                            "cleanup completion: ${failure.message ?: failure.javaClass.simpleName}",
                        )
                    }
                    if (observed != null) {
                        uncertainLocked("native cleanup completed while its exact owner remained")
                    } else {
                        expectedOwner = null
                        AndroidPlatformVpnServiceNativeRuntimeOutcome.Succeeded(
                            externalWitnessID = nextWitnessLocked(),
                            observedOwner = null,
                            releasedOwner = releasedOwner,
                        )
                    }
                }
            }
        }
    }

    private fun runAcceptedOperation(
        name: String,
        operation: () -> Unit,
    ): AndroidPlatformVpnServiceNativeOperationResult = try {
        operationRunner.run(name, operation)
    } catch (failure: Throwable) {
        AndroidPlatformVpnServiceNativeOperationResult.OutcomeUncertain(
            AndroidRuntimeApplyOutcome.sanitizeError(
                "native operation runner failed: ${failure.message ?: failure.javaClass.simpleName}",
            ),
        )
    }

    private fun beginOperationLocked(): Long {
        check(activeOperationToken == null) { "another durable native operation is already in flight" }
        check(nextOperationToken < Long.MAX_VALUE) { "durable native operation token exhausted" }
        nextOperationToken += 1
        return nextOperationToken.also { activeOperationToken = it }
    }

    /** Returns an early uncertain result when lifecycle/callback state changed during native work. */
    private fun settleOperationLocked(
        token: Long,
        execution: AndroidPlatformVpnServiceNativeOperationResult,
    ): AndroidPlatformVpnServiceNativeRuntimeOutcome.Uncertain? {
        if (activeOperationToken != token) {
            return uncertainLocked("durable native operation token changed before settlement")
        }
        activeOperationToken = null
        poisonReason?.let { reason ->
            return AndroidPlatformVpnServiceNativeRuntimeOutcome.Uncertain(reason)
        }
        if (execution is AndroidPlatformVpnServiceNativeOperationResult.OutcomeUncertain) {
            return uncertainLocked(execution.detail)
        }
        return null
    }

    private fun requireObservableEvidenceLocked(): AndroidPlatformVpnServiceResourceEvidence {
        check(poisonReason == null) { poisonReason ?: "durable native runtime is poisoned" }
        if (activeOperationToken != null) {
            throw AndroidPlatformVpnServiceNativeOperationInFlightException()
        }
        val evidence = resources.snapshot()
        val physical = evidence.requireRetainedOwner()
        check(physical == expectedOwner) {
            "durable native runtime metadata differs from physical resources"
        }
        return evidence
    }

    /**
     * Converts a settled native exception into terminal failure only when the same complete
     * resource vector observed before dispatch is still present. Empty-before/empty-after is the
     * important Start case: [AndroidPlatformVpnServiceResourceController] has synchronously
     * released Mihomo, monitor, TUN, and network-monitor resources before rethrowing.
     */
    private fun settleFailedOperationLocked(
        ownerBeforeDispatch: AndroidTunnelArtifactOwner?,
        detail: String,
        stage: String,
    ): AndroidPlatformVpnServiceNativeRuntimeOutcome {
        val observed = try {
            resources.snapshot().requireCompleteOwner()
        } catch (failure: Throwable) {
            return uncertainLocked(
                "$stage resource evidence is incomplete: " +
                    (failure.message ?: failure.javaClass.simpleName),
            )
        }
        if (observed != ownerBeforeDispatch) {
            return uncertainLocked("$stage changed the exact physical resource owner")
        }
        check(expectedOwner == ownerBeforeDispatch) {
            "$stage metadata differs from its pre-dispatch owner"
        }
        return terminalFailureLocked(observed, detail)
    }

    private sealed interface Begin {
        data class Ready(
            val token: Long,
            val config: String? = null,
            val recoverFromEmpty: Boolean = false,
            val ownerBeforeDispatch: AndroidTunnelArtifactOwner?,
        ) : Begin

        data class Finished(
            val outcome: AndroidPlatformVpnServiceNativeRuntimeOutcome,
        ) : Begin
    }

    private fun validateMaterialization(
        artifact: AndroidPlatformNativeArtifact,
        owner: AndroidTunnelArtifactOwner,
        profileID: String,
        clashPort: Int,
    ): String {
        require(owner.artifact == artifact.descriptor) {
            "native artifact descriptor differs from its owner"
        }
        require(profileID.isNotBlank()) { "native profile ID is required" }
        require(clashPort in 1..65535) { "native Clash API port is invalid" }
        return strictUtf8(artifact.bytes())
    }

    private fun strictUtf8(bytes: ByteArray): String =
        StandardCharsets.UTF_8.newDecoder()
            .onMalformedInput(CodingErrorAction.REPORT)
            .onUnmappableCharacter(CodingErrorAction.REPORT)
            .decode(ByteBuffer.wrap(bytes))
            .toString()
            .also { require(it.isNotBlank()) { "native artifact config is blank" } }

    private fun rejectedLocked(detail: String) =
        AndroidPlatformVpnServiceNativeRuntimeOutcome.RejectedBeforeDispatch(
            externalWitnessID = nextWitnessLocked(),
            detail = canonicalDetail(detail, "native operation was rejected before dispatch"),
        )

    private fun terminalFailureLocked(
        observedOwner: AndroidTunnelArtifactOwner?,
        detail: String,
    ) = AndroidPlatformVpnServiceNativeRuntimeOutcome.FailedTerminal(
        externalWitnessID = nextWitnessLocked(),
        detail = canonicalDetail(detail, "native operation was rejected"),
        observedOwner = observedOwner,
    )

    private fun uncertainLocked(detail: String): AndroidPlatformVpnServiceNativeRuntimeOutcome.Uncertain {
        poisonLocked(detail)
        return AndroidPlatformVpnServiceNativeRuntimeOutcome.Uncertain(
            canonicalDetail(detail, "durable native runtime outcome is uncertain"),
        )
    }

    private fun poisonLocked(detail: String) {
        if (poisonReason == null) {
            poisonReason = canonicalDetail(detail, "durable native runtime outcome is uncertain")
        }
    }

    private fun nextWitnessLocked(): String {
        val witness = witnessFactory()
        require(WITNESS_PATTERN.matches(witness)) { "durable native witness is invalid" }
        return witness
    }

    private fun operationName(prefix: String, owner: AndroidTunnelArtifactOwner): String =
        "durable-$prefix-${owner.sessionCursor.ref.generation}-${owner.sessionCursor.revision}"

    private fun canonicalDetail(value: String, fallback: String): String =
        AndroidRuntimeApplyOutcome.sanitizeError(value).ifBlank { fallback }

    private companion object {
        val WITNESS_PATTERN = Regex("[A-Za-z0-9._:/-]{1,256}")
    }
}
