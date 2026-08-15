package app.netpilot.android

/** Monotonic wall-clock boundary used for durable native receipt transitions. */
internal fun interface AndroidPlatformNativeRuntimeReceiptTimeSource {
    fun nowUnixMs(): Long
}

/** Generates externally auditable, canonical witnesses for one receipt transition. */
internal fun interface AndroidPlatformNativeRuntimeReceiptWitnessFactory {
    fun create(stage: String, key: AndroidPlatformNativeRuntimeReceiptKey): String
}

/**
 * Process-local capability minted only after the durable RuntimeLost authorization is re-read.
 *
 * The Host-retained authorization remains plain data; this value additionally binds the current
 * claim, empty current Service generation, stable revision, old receipt, and replacement owners.
 * Native reload/rollback code accepts an empty-runtime cold start only with this exact capability.
 */
internal class AndroidPlatformNativeRuntimeVerifiedRecovery internal constructor(
    val authorization: AndroidPlatformNativeRuntimeRecoveryAuthorization,
    val currentClaimFingerprint: String,
    val kind: AndroidHostCommandEffectKind,
    val expectedOwnerBeforeLoss: AndroidTunnelArtifactOwner,
    val desiredOwner: AndroidTunnelArtifactOwner,
    val currentServiceIdentity: AndroidPlatformNativeRuntimeServiceIdentity,
    val currentStableRevision: Long,
    val lostReceiptKey: AndroidPlatformNativeRuntimeReceiptKey,
) {
    init {
        require(kind in RECOVERABLE_NATIVE_KINDS) {
            "verified native recovery kind is not recoverable"
        }
        require(currentClaimFingerprint.matches(SHA256_PATTERN)) {
            "verified native recovery claim fingerprint is invalid"
        }
        require(currentStableRevision > 0 && currentStableRevision % 2L == 0L) {
            "verified native recovery revision is not stable"
        }
        require(lostReceiptKey.effectID == authorization.effectID) {
            "verified native recovery changed its effect ID"
        }
        require(lostReceiptKey.attempt == authorization.priorAttempt) {
            "verified native recovery changed its prior attempt"
        }
        require(lostReceiptKey.claimFingerprint == authorization.priorClaimFingerprint) {
            "verified native recovery changed its prior claim fingerprint"
        }
        require(lostReceiptKey.kind == kind) {
            "verified native recovery changed its effect kind"
        }
        require(lostReceiptKey.processEpoch != currentServiceIdentity.processEpoch) {
            "verified native recovery receipt belongs to the current process"
        }
        require(expectedOwnerBeforeLoss != desiredOwner) {
            "verified native recovery did not change its exact owner"
        }
    }

    fun binds(
        request: AndroidPlatformNativeEffectRequest,
        serviceIdentity: AndroidPlatformNativeRuntimeServiceIdentity,
        expectedBefore: AndroidTunnelArtifactOwner,
        expectedAfter: AndroidTunnelArtifactOwner,
    ): Boolean =
        request.claim.effectID == authorization.effectID &&
            request.claim.attempt == authorization.priorAttempt + 1L &&
            request.claim.kind == kind &&
            AndroidHostCommandEffectPolicy.claimFingerprint(request.claim) ==
                currentClaimFingerprint &&
            currentServiceIdentity == serviceIdentity &&
            expectedOwnerBeforeLoss == expectedBefore &&
            desiredOwner == expectedAfter

    private companion object {
        val SHA256_PATTERN = Regex("sha256:[0-9a-f]{64}")
        val RECOVERABLE_NATIVE_KINDS = setOf(
            AndroidHostCommandEffectKind.ReloadNativeTunnel,
            AndroidHostCommandEffectKind.RollbackNativeTunnel,
        )
    }
}

/**
 * Claim-bound write-ahead wrapper around one Service-native effect port.
 *
 * The physical adapter is never invoked until [AndroidPlatformNativeRuntimeProofStore.beginDispatch]
 * has atomically moved the durable resource revision from stable-even to mutation-odd. Every
 * returned result is then terminalized back to a new stable-even revision. If retirement,
 * replacement, process rollover, or another mutation wins that terminal CAS, the physical result
 * is discarded as uncertain and can never overwrite the newer tombstone.
 */
internal class AndroidPlatformNativeRuntimeServiceReceiptEffectPort(
    private val identity: AndroidPlatformNativeRuntimeServiceIdentity,
    private val store: AndroidPlatformNativeRuntimeProofStore,
    private val delegate: AndroidPlatformNativeEffectPort,
    private val timeSource: AndroidPlatformNativeRuntimeReceiptTimeSource,
    private val witnessFactory: AndroidPlatformNativeRuntimeReceiptWitnessFactory,
) : AndroidPlatformNativeEffectPort {
    @Synchronized
    override fun execute(
        request: AndroidPlatformNativeEffectRequest,
    ): AndroidPlatformNativeEffectOutcome {
        val expectation = runCatching { expectation(request) }.getOrElse { failure ->
            return uncertain("native receipt request shape is invalid", failure)
        }
        val initial = store.readRuntime()
            ?: return uncertain("native receipt runtime checkpoint is absent")
        if (!initial.acceptsDispatch(identity)) {
            return uncertain("native receipt runtime is not one stable foreground Service")
        }
        val recoveryAuthorization = request.recoveryAuthorization()
        var verifiedRecovery: AndroidPlatformNativeRuntimeVerifiedRecovery? = null
        if (recoveryAuthorization != null) {
            val recoveryProof = runCatching {
                store.readRecoveryProof(recoveryAuthorization, identity.processEpoch)
            }.getOrElse { failure ->
                return uncertain("native runtime recovery proof lookup failed", failure)
            } ?: return uncertain("native runtime recovery is not durably authorized")
            if (
                request.claim.effectID != recoveryAuthorization.effectID ||
                request.claim.attempt != recoveryAuthorization.priorAttempt + 1L ||
                request.claim.kind !in RECOVERABLE_KINDS ||
                initial.observedOwner != null ||
                recoveryProof.receipt.key.processEpoch == identity.processEpoch ||
                recoveryProof.receipt.key.effectID != request.claim.effectID ||
                recoveryProof.receipt.key.attempt != recoveryAuthorization.priorAttempt ||
                recoveryProof.receipt.key.claimFingerprint !=
                    recoveryAuthorization.priorClaimFingerprint ||
                recoveryProof.receipt.externalWitnessID !=
                    recoveryAuthorization.externalWitnessID ||
                recoveryProof.state.processEpoch != identity.processEpoch ||
                recoveryProof.state.resourceRevision != initial.resourceRevision ||
                recoveryProof.state.observedOwner != null
            ) {
                return uncertain("native runtime recovery proof does not bind this empty Service")
            }
            val recoveryOwners = request.recoveryOwners()
                ?: return uncertain("native runtime recovery request omitted its exact owners")
            verifiedRecovery = runCatching {
                AndroidPlatformNativeRuntimeVerifiedRecovery(
                    authorization = recoveryAuthorization,
                    currentClaimFingerprint =
                        AndroidHostCommandEffectPolicy.claimFingerprint(request.claim),
                    kind = request.claim.kind,
                    expectedOwnerBeforeLoss = recoveryOwners.first,
                    desiredOwner = recoveryOwners.second,
                    currentServiceIdentity = identity,
                    currentStableRevision = initial.resourceRevision,
                    lostReceiptKey = recoveryProof.receipt.key,
                )
            }.getOrElse { failure ->
                return uncertain("native runtime recovery capability is invalid", failure)
            }
        }
        val key = runCatching {
            AndroidPlatformNativeRuntimeReceiptKey.forClaim(
                request.claim,
                identity.processEpoch,
                identity.serviceGeneration,
            )
        }.getOrElse { failure ->
            return uncertain("native receipt claim does not bind this process Service", failure)
        }
        val registeredReceipt = runCatching {
            AndroidPlatformNativeRuntimeReceipt(
                key = key,
                phase = AndroidPlatformNativeRuntimeReceiptPhase.Registered,
                resourceRevision = initial.resourceRevision,
                recordedUnixMs = nowAtLeast(initial.updatedUnixMs),
                externalWitnessID = witness("registered", key),
                recoveryAuthorizationFingerprint = recoveryAuthorization?.fingerprint(),
            )
        }.getOrElse { failure ->
            return uncertain("native receipt registration could not be constructed", failure)
        }
        val registered = when (
            val result = runCatching {
                if (recoveryAuthorization == null) {
                    store.register(
                        request.claim,
                        registeredReceipt,
                        initial.resourceRevision,
                    )
                } else {
                    store.registerRecovery(
                        request.claim,
                        registeredReceipt,
                        initial.resourceRevision,
                        recoveryAuthorization,
                    )
                }
            }.getOrElse { failure ->
                return uncertain("native receipt registration failed", failure)
            }
        ) {
            is AndroidPlatformNativeRuntimeStoreWriteResult.Applied -> result.value
            is AndroidPlatformNativeRuntimeStoreWriteResult.Replay -> result.value
            is AndroidPlatformNativeRuntimeStoreWriteResult.Conflict ->
                return resolveConflictOrUncertain(
                    key,
                    expectation,
                    "native receipt registration lost its runtime fence",
                )
        }
        terminalOutcomeOrNull(registered, expectation)?.let { return it }
        if (
            registered.receipt.key != key ||
            registered.receipt.phase != AndroidPlatformNativeRuntimeReceiptPhase.Registered ||
            !registered.state.acceptsDispatch(identity)
        ) {
            return uncertain("native receipt registration replay is not dispatchable")
        }

        val dispatching = when (
            val result = runCatching {
                store.beginDispatch(
                    key = key,
                    expectedEvenRevision = registered.state.resourceRevision,
                    nowUnixMs = nowAtLeast(registered.state.updatedUnixMs),
                    externalWitnessID = witness("dispatching", key),
                )
            }.getOrElse { failure ->
                return uncertain("native receipt dispatch fence failed", failure)
            }
        ) {
            is AndroidPlatformNativeRuntimeStoreWriteResult.Applied -> result.value
            // A replayed Dispatching row may represent a call which was already accepted before a
            // crash or timeout. It is evidence to reconcile, never permission to invoke again.
            is AndroidPlatformNativeRuntimeStoreWriteResult.Replay ->
                return terminalOutcomeOrNull(result.value, expectation)
                    ?: uncertain("native receipt dispatch is already in flight")
            is AndroidPlatformNativeRuntimeStoreWriteResult.Conflict ->
                return resolveConflictOrUncertain(
                    key,
                    expectation,
                    "native receipt dispatch lost its runtime fence",
                )
        }
        if (
            dispatching.receipt.key != key ||
            dispatching.receipt.phase != AndroidPlatformNativeRuntimeReceiptPhase.Dispatching ||
            dispatching.state.processEpoch != identity.processEpoch ||
            dispatching.state.serviceGeneration != identity.serviceGeneration ||
            dispatching.state.lifecycle !=
                AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady ||
            dispatching.state.resourceRevision <= 0 ||
            dispatching.state.resourceRevision % 2L == 0L ||
            dispatching.state.activeReceiptKey != key
        ) {
            return uncertain("native receipt store returned an invalid dispatch mutation")
        }

        val physicalOutcome = try {
            delegate.execute(request.withVerifiedRecovery(verifiedRecovery)).also { outcome ->
                check(outcome.commitFence == null) {
                    "native receipt wrapper cannot wrap an already fenced outcome"
                }
            }
        } catch (failure: Throwable) {
            uncertain("native Service adapter threw after durable dispatch", failure)
        }
        val terminalReceipt = runCatching {
            terminalReceipt(
                key = key,
                dispatching = dispatching,
                expectation = expectation,
                outcome = physicalOutcome,
            )
        }.getOrElse { failure ->
            // The odd durable mutation is intentionally left for retire/process recovery. It is
            // safer than inventing a terminal result that does not bind the physical outcome.
            return uncertain("native terminal receipt could not be constructed", failure)
        }
        val terminal = when (
            val result = runCatching {
                store.completeDispatch(
                    key = key,
                    expectedOddRevision = dispatching.state.resourceRevision,
                    terminalReceipt = terminalReceipt,
                )
            }.getOrElse { failure ->
                return uncertain("native terminal receipt persistence failed", failure)
            }
        ) {
            is AndroidPlatformNativeRuntimeStoreWriteResult.Applied -> result.value
            is AndroidPlatformNativeRuntimeStoreWriteResult.Replay -> result.value
            is AndroidPlatformNativeRuntimeStoreWriteResult.Conflict ->
                return resolveConflictOrUncertain(
                    key,
                    expectation,
                    "native terminal receipt lost to Service retirement or replacement",
                )
        }
        return terminalOutcomeOrNull(terminal, expectation)
            ?: uncertain("native receipt completion did not return a terminal fence")
    }

    private fun terminalReceipt(
        key: AndroidPlatformNativeRuntimeReceiptKey,
        dispatching: AndroidPlatformNativeRuntimeReceiptWrite,
        expectation: NativeReceiptExpectation,
        outcome: AndroidPlatformNativeEffectOutcome,
    ): AndroidPlatformNativeRuntimeReceipt {
        val revision = dispatching.state.resourceRevision
        check(revision < Long.MAX_VALUE) { "native durable resource revision exhausted" }
        val terminalRevision = revision + 1
        check(terminalRevision % 2L == 0L) {
            "native terminal resource revision is not stable"
        }
        val phase: AndroidPlatformNativeRuntimeReceiptPhase
        val owner: AndroidTunnelArtifactOwner?
        val detail: String?
        val witness: String
        when (outcome) {
            is AndroidPlatformNativeEffectOutcome.Succeeded -> {
                phase = AndroidPlatformNativeRuntimeReceiptPhase.Succeeded
                owner = expectation.successOwner
                detail = null
                witness = outcome.externalWitnessID
            }
            is AndroidPlatformNativeEffectOutcome.FailedTerminal -> {
                check(outcome.nativeOwnerObservation == expectation.failureObservation) {
                    "native terminal owner observation differs from the exact request"
                }
                phase = AndroidPlatformNativeRuntimeReceiptPhase.Failed
                owner = expectation.failureOwner
                detail = canonicalDetail(outcome.detail, "native Service operation failed")
                witness = outcome.externalWitnessID
            }
            is AndroidPlatformNativeEffectOutcome.RetryableRejectedBeforeDispatch -> {
                phase = AndroidPlatformNativeRuntimeReceiptPhase.NotObserved
                owner = expectation.beforeOwner
                detail = null
                witness = outcome.externalWitnessID
            }
            is AndroidPlatformNativeEffectOutcome.OutcomeUncertain -> {
                phase = AndroidPlatformNativeRuntimeReceiptPhase.Unknown
                owner = null
                detail = canonicalDetail(
                    outcome.detail,
                    "native Service operation outcome is uncertain",
                )
                witness = witness("unknown", key)
            }
        }
        return AndroidPlatformNativeRuntimeReceipt(
            key = key,
            phase = phase,
            resourceRevision = terminalRevision,
            recordedUnixMs = nowAtLeast(dispatching.state.updatedUnixMs),
            externalWitnessID = witness,
            outcomeOwner = owner,
            detail = detail,
            recoveryAuthorizationFingerprint =
                dispatching.receipt.recoveryAuthorizationFingerprint,
        )
    }

    private fun terminalOutcomeOrNull(
        write: AndroidPlatformNativeRuntimeReceiptWrite,
        expectation: NativeReceiptExpectation,
    ): AndroidPlatformNativeEffectOutcome? {
        val receipt = write.receipt
        if (!receipt.phase.terminal) return null
        val fence = write.commitFence ?: return null
        if (
            fence.receiptKey != receipt.key ||
            fence.receiptPhase != receipt.phase ||
            fence.receiptRecordedUnixMs != receipt.recordedUnixMs ||
            fence.externalWitnessID != receipt.externalWitnessID ||
            write.state.resourceRevision != fence.resourceRevision ||
            write.state.processEpoch != fence.processEpoch ||
            write.state.serviceGeneration != fence.serviceGeneration ||
            write.state.lifecycle != fence.runtimeLifecycle ||
            write.state.updatedUnixMs != fence.runtimeUpdatedUnixMs ||
            !write.state.stable
        ) {
            return uncertain("native terminal receipt fence is internally inconsistent")
        }
        return when (receipt.phase) {
            AndroidPlatformNativeRuntimeReceiptPhase.Succeeded -> {
                if (receipt.outcomeOwner != expectation.successOwner) {
                    uncertain("native success receipt contains the wrong exact owner", fence)
                } else {
                    AndroidPlatformNativeEffectOutcome.Succeeded(
                        receipt.externalWitnessID,
                        fence,
                    )
                }
            }
            AndroidPlatformNativeRuntimeReceiptPhase.Failed -> {
                if (receipt.outcomeOwner != expectation.failureOwner) {
                    uncertain("native failure receipt contains the wrong exact owner", fence)
                } else {
                    AndroidPlatformNativeEffectOutcome.FailedTerminal(
                        externalWitnessID = receipt.externalWitnessID,
                        detail = requireNotNull(receipt.detail),
                        nativeOwnerObservation = expectation.failureObservation,
                        commitFence = fence,
                    )
                }
            }
            AndroidPlatformNativeRuntimeReceiptPhase.NotObserved -> {
                if (receipt.outcomeOwner != expectation.beforeOwner) {
                    uncertain("native not-observed receipt contains the wrong baseline owner", fence)
                } else {
                    AndroidPlatformNativeEffectOutcome.RetryableRejectedBeforeDispatch(
                        externalWitnessID = receipt.externalWitnessID,
                        detail = NOT_OBSERVED_DETAIL,
                        commitFence = fence,
                    )
                }
            }
            AndroidPlatformNativeRuntimeReceiptPhase.Unknown ->
                uncertain(requireNotNull(receipt.detail), fence)
            AndroidPlatformNativeRuntimeReceiptPhase.RuntimeLost ->
                uncertain(requireNotNull(receipt.detail), fence)
            AndroidPlatformNativeRuntimeReceiptPhase.Registered,
            AndroidPlatformNativeRuntimeReceiptPhase.Dispatching,
            -> null
        }
    }

    private fun resolveConflictOrUncertain(
        key: AndroidPlatformNativeRuntimeReceiptKey,
        expectation: NativeReceiptExpectation,
        fallback: String,
    ): AndroidPlatformNativeEffectOutcome = try {
        store.readProof(key)
            ?.let { proof ->
                terminalOutcomeOrNull(
                    AndroidPlatformNativeRuntimeReceiptWrite(
                        state = proof.state,
                        receipt = proof.receipt,
                        commitFence = proof.commitFence,
                        changed = false,
                    ),
                    expectation,
                )
            }
            ?: uncertain(fallback)
    } catch (failure: Throwable) {
        uncertain(fallback, failure)
    }

    private fun expectation(request: AndroidPlatformNativeEffectRequest): NativeReceiptExpectation =
        when (request) {
            is AndroidPlatformNativeEffectRequest.Start -> {
                val desired = AndroidTunnelArtifactOwner(
                    request.desiredSession,
                    request.desiredArtifact.descriptor,
                )
                NativeReceiptExpectation(
                    beforeOwner = null,
                    successOwner = desired,
                    failureOwner = null,
                    failureObservation =
                        AndroidHostCommandNativeOwnerObservation.DesiredOwnerNotApplied,
                )
            }
            is AndroidPlatformNativeEffectRequest.Reload -> {
                val before = AndroidTunnelArtifactOwner(
                    request.appliedSession,
                    request.appliedArtifact.descriptor,
                )
                val desired = AndroidTunnelArtifactOwner(
                    request.desiredSession,
                    request.desiredArtifact.descriptor,
                )
                check(before != desired) { "native Reload did not change its exact owner" }
                NativeReceiptExpectation(
                    beforeOwner = before.takeUnless { request.recoveryAuthorization != null },
                    successOwner = desired,
                    failureOwner = if (request.recoveryAuthorization == null) before else null,
                    failureObservation = if (request.recoveryAuthorization == null) {
                        AndroidHostCommandNativeOwnerObservation.PreviousOwnerRetained
                    } else {
                        AndroidHostCommandNativeOwnerObservation.RuntimeRecoveryOwnerAbsent
                    },
                )
            }
            is AndroidPlatformNativeEffectRequest.Rollback -> {
                val failed = AndroidTunnelArtifactOwner(
                    request.failedSession,
                    request.failedArtifact.descriptor,
                )
                val restored = AndroidTunnelArtifactOwner(
                    request.restoredSession,
                    request.restoredArtifact.descriptor,
                )
                check(failed != restored) { "native Rollback did not change its exact owner" }
                NativeReceiptExpectation(
                    beforeOwner = failed.takeUnless { request.recoveryAuthorization != null },
                    successOwner = restored,
                    failureOwner = if (request.recoveryAuthorization == null) failed else null,
                    failureObservation = if (request.recoveryAuthorization == null) {
                        AndroidHostCommandNativeOwnerObservation.FailedDesiredOwnerRetained
                    } else {
                        AndroidHostCommandNativeOwnerObservation.RuntimeRecoveryOwnerAbsent
                    },
                )
            }
            is AndroidPlatformNativeEffectRequest.Stop -> cleanupExpectation(request.releasedOwner)
            is AndroidPlatformNativeEffectRequest.Cleanup ->
                cleanupExpectation(request.releasedOwner)
        }

    private fun cleanupExpectation(
        releasedOwner: AndroidTunnelArtifactOwner,
    ) = NativeReceiptExpectation(
        beforeOwner = releasedOwner,
        successOwner = null,
        failureOwner = releasedOwner,
        failureObservation = AndroidHostCommandNativeOwnerObservation.CleanupOwnerRetained,
    )

    private fun AndroidPlatformNativeEffectRequest.recoveryAuthorization():
        AndroidPlatformNativeRuntimeRecoveryAuthorization? = when (this) {
        is AndroidPlatformNativeEffectRequest.Reload -> recoveryAuthorization
        is AndroidPlatformNativeEffectRequest.Rollback -> recoveryAuthorization
        is AndroidPlatformNativeEffectRequest.Start,
        is AndroidPlatformNativeEffectRequest.Stop,
        is AndroidPlatformNativeEffectRequest.Cleanup,
        -> null
    }

    private fun AndroidPlatformNativeEffectRequest.recoveryOwners():
        Pair<AndroidTunnelArtifactOwner, AndroidTunnelArtifactOwner>? = when (this) {
        is AndroidPlatformNativeEffectRequest.Reload -> AndroidTunnelArtifactOwner(
            appliedSession,
            appliedArtifact.descriptor,
        ) to AndroidTunnelArtifactOwner(desiredSession, desiredArtifact.descriptor)
        is AndroidPlatformNativeEffectRequest.Rollback -> AndroidTunnelArtifactOwner(
            failedSession,
            failedArtifact.descriptor,
        ) to AndroidTunnelArtifactOwner(restoredSession, restoredArtifact.descriptor)
        is AndroidPlatformNativeEffectRequest.Start,
        is AndroidPlatformNativeEffectRequest.Stop,
        is AndroidPlatformNativeEffectRequest.Cleanup,
        -> null
    }

    private fun AndroidPlatformNativeEffectRequest.withVerifiedRecovery(
        verified: AndroidPlatformNativeRuntimeVerifiedRecovery?,
    ): AndroidPlatformNativeEffectRequest = when (this) {
        is AndroidPlatformNativeEffectRequest.Reload -> copy(verifiedRecovery = verified)
        is AndroidPlatformNativeEffectRequest.Rollback -> copy(verifiedRecovery = verified)
        is AndroidPlatformNativeEffectRequest.Start,
        is AndroidPlatformNativeEffectRequest.Stop,
        is AndroidPlatformNativeEffectRequest.Cleanup,
        -> {
            check(verified == null) { "non-recovery native request received a recovery capability" }
            this
        }
    }

    private fun AndroidPlatformNativeRuntimeDurableState.acceptsDispatch(
        expectedIdentity: AndroidPlatformNativeRuntimeServiceIdentity,
    ): Boolean =
        processEpoch == expectedIdentity.processEpoch &&
            serviceGeneration == expectedIdentity.serviceGeneration &&
            lifecycle == AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady &&
            stable &&
            resourceRevision > 0

    private fun nowAtLeast(lowerBound: Long): Long {
        val now = timeSource.nowUnixMs()
        check(now > 0 && now >= lowerBound) {
            "native receipt clock is absent or moved backwards"
        }
        return now
    }

    private fun witness(stage: String, key: AndroidPlatformNativeRuntimeReceiptKey): String =
        witnessFactory.create(stage, key)

    private fun uncertain(
        detail: String,
        failure: Throwable? = null,
    ): AndroidPlatformNativeEffectOutcome.OutcomeUncertain {
        val suffix = failure?.let { it.message ?: it.javaClass.simpleName }.orEmpty()
        return uncertain(
            canonicalDetail(
                listOf(detail, suffix).filter(String::isNotBlank).joinToString(": "),
                detail,
            ),
            fence = null,
        )
    }

    private fun uncertain(
        detail: String,
        fence: AndroidPlatformNativeRuntimeCommitFence?,
    ) = AndroidPlatformNativeEffectOutcome.OutcomeUncertain(
        detail = canonicalDetail(detail, "native Service outcome is uncertain"),
        commitFence = fence,
    )

    private fun canonicalDetail(value: String, fallback: String): String =
        AndroidRuntimeApplyOutcome.sanitizeError(value).ifBlank { fallback }

    private data class NativeReceiptExpectation(
        val beforeOwner: AndroidTunnelArtifactOwner?,
        val successOwner: AndroidTunnelArtifactOwner?,
        val failureOwner: AndroidTunnelArtifactOwner?,
        val failureObservation: AndroidHostCommandNativeOwnerObservation,
    )

    private companion object {
        const val NOT_OBSERVED_DETAIL = "native Service rejected the operation before dispatch"
        val RECOVERABLE_KINDS = setOf(
            AndroidHostCommandEffectKind.ReloadNativeTunnel,
            AndroidHostCommandEffectKind.RollbackNativeTunnel,
        )
    }
}
