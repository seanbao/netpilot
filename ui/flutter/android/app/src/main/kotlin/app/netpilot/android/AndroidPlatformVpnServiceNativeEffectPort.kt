package app.netpilot.android

/** Repository-free commands accepted by the VpnService native runtime boundary. */
internal sealed interface AndroidPlatformVpnServiceNativeCommand {
    data class Start(
        val desiredOwner: AndroidTunnelArtifactOwner,
        val desiredArtifact: AndroidPlatformNativeArtifact,
        val profileID: String,
        val clashPort: Int,
        val appliedSourceReceipt: AndroidAppliedArtifactSourceReceipt? = null,
    ) : AndroidPlatformVpnServiceNativeCommand

    data class Reload(
        val appliedOwner: AndroidTunnelArtifactOwner,
        val appliedArtifact: AndroidPlatformNativeArtifact,
        val desiredOwner: AndroidTunnelArtifactOwner,
        val desiredArtifact: AndroidPlatformNativeArtifact,
        val profileID: String,
        val clashPort: Int,
        val verifiedRecovery: AndroidPlatformNativeRuntimeVerifiedRecovery? = null,
        val appliedSourceReceipt: AndroidAppliedArtifactSourceReceipt? = null,
    ) : AndroidPlatformVpnServiceNativeCommand

    data class Rollback(
        val failedOwner: AndroidTunnelArtifactOwner,
        val failedArtifact: AndroidPlatformNativeArtifact,
        val restoredOwner: AndroidTunnelArtifactOwner,
        val restoredArtifact: AndroidPlatformNativeArtifact,
        val profileID: String,
        val clashPort: Int,
        val verifiedRecovery: AndroidPlatformNativeRuntimeVerifiedRecovery? = null,
        val appliedSourceReceipt: AndroidAppliedArtifactSourceReceipt? = null,
    ) : AndroidPlatformVpnServiceNativeCommand

    data class Stop(
        val releasedOwner: AndroidTunnelArtifactOwner,
        val stoppedSession: AndroidTunnelSessionCursor,
    ) : AndroidPlatformVpnServiceNativeCommand

    data class Cleanup(
        val releasedOwner: AndroidTunnelArtifactOwner,
        val stoppedSession: AndroidTunnelSessionCursor,
    ) : AndroidPlatformVpnServiceNativeCommand
}

/** Runtime observations are evidence only; this layer has no Repository capability. */
internal sealed interface AndroidPlatformVpnServiceNativeRuntimeOutcome {
    data class Succeeded(
        val externalWitnessID: String,
        val observedOwner: AndroidTunnelArtifactOwner?,
        val releasedOwner: AndroidTunnelArtifactOwner? = null,
    ) : AndroidPlatformVpnServiceNativeRuntimeOutcome

    data class RejectedBeforeDispatch(
        val externalWitnessID: String,
        val detail: String,
    ) : AndroidPlatformVpnServiceNativeRuntimeOutcome

    data class FailedTerminal(
        val externalWitnessID: String,
        val detail: String,
        val observedOwner: AndroidTunnelArtifactOwner?,
    ) : AndroidPlatformVpnServiceNativeRuntimeOutcome

    data class Uncertain(
        val detail: String,
    ) : AndroidPlatformVpnServiceNativeRuntimeOutcome
}

/** Narrow runtime interface intended to be implemented by one VpnService instance. */
internal interface AndroidPlatformVpnServiceNativeRuntimePort {
    fun start(command: AndroidPlatformVpnServiceNativeCommand.Start):
        AndroidPlatformVpnServiceNativeRuntimeOutcome

    fun reload(command: AndroidPlatformVpnServiceNativeCommand.Reload):
        AndroidPlatformVpnServiceNativeRuntimeOutcome

    fun rollback(command: AndroidPlatformVpnServiceNativeCommand.Rollback):
        AndroidPlatformVpnServiceNativeRuntimeOutcome

    fun stop(command: AndroidPlatformVpnServiceNativeCommand.Stop):
        AndroidPlatformVpnServiceNativeRuntimeOutcome

    fun cleanup(command: AndroidPlatformVpnServiceNativeCommand.Cleanup):
        AndroidPlatformVpnServiceNativeRuntimeOutcome
}

/** Exact instance/generation and native owner evidence sampled around one runtime invocation. */
internal data class AndroidPlatformVpnServiceNativeRuntimeEvidence(
    val isCurrentServiceInstance: Boolean,
    val serviceOwnerGeneration: Long,
    val foregroundReady: Boolean,
    val activeOwner: AndroidTunnelArtifactOwner?,
    val observationWitnessID: String,
)

internal fun interface AndroidPlatformVpnServiceNativeRuntimeEvidenceProvider {
    fun snapshot(): AndroidPlatformVpnServiceNativeRuntimeEvidence
}

/**
 * Maps durable native requests onto a single VpnService runtime without granting it persistence.
 *
 * Pre-dispatch instance/foreground gates can prove a retryable rejection. Runtime exceptions and
 * any post-dispatch instance, generation, or owner mismatch are uncertain by construction.
 */
internal class AndroidPlatformVpnServiceNativeEffectPort(
    private val expectedServiceOwnerLease: AndroidVpnServiceOwnerLease,
    private val evidenceProvider: AndroidPlatformVpnServiceNativeRuntimeEvidenceProvider,
    private val runtime: AndroidPlatformVpnServiceNativeRuntimePort,
) : AndroidPlatformNativeEffectPort {
    @Synchronized
    override fun execute(
        request: AndroidPlatformNativeEffectRequest,
    ): AndroidPlatformNativeEffectOutcome {
        val pre = when (val observation = observeEvidence(EvidenceStage.PreDispatch)) {
            is EvidenceObservation.Available -> observation.evidence
            is EvidenceObservation.Unavailable -> return uncertain(observation.detail)
        }
        if (!pre.isCurrentServiceInstance ||
            pre.serviceOwnerGeneration != expectedServiceOwnerLease.generation
        ) {
            return rejectedByGate(pre, "stale VpnService instance rejected native dispatch")
        }
        if (!pre.foregroundReady) {
            return rejectedByGate(pre, "VpnService foreground is not ready for native dispatch")
        }

        val mapping = try {
            mapRequest(request)
        } catch (failure: Throwable) {
            return uncertain("native request mapping failed", failure)
        }
        if (
            request is AndroidPlatformNativeEffectRequest.Cleanup &&
            pre.activeOwner == null &&
            mapping.expectedOwnerBefore == request.releasedOwner
        ) {
            return confirmAlreadyReleasedCleanup(pre)
        }
        if (pre.activeOwner != mapping.expectedOwnerBefore) {
            return rejectedByGate(
                pre,
                "VpnService native owner differs before dispatch; waiting for exact cleanup",
            )
        }

        val runtimeOutcome = try {
            mapping.invoke(runtime)
        } catch (failure: Throwable) {
            return uncertain("VpnService native runtime threw during dispatch", failure)
        }
        return when (runtimeOutcome) {
            is AndroidPlatformVpnServiceNativeRuntimeOutcome.RejectedBeforeDispatch ->
                runtimeOutcome.toRejectedOrUncertain()
            is AndroidPlatformVpnServiceNativeRuntimeOutcome.Uncertain ->
                uncertain(runtimeOutcome.detail)
            is AndroidPlatformVpnServiceNativeRuntimeOutcome.Succeeded ->
                completeSuccess(mapping, runtimeOutcome)
            is AndroidPlatformVpnServiceNativeRuntimeOutcome.FailedTerminal ->
                completeTerminalFailure(mapping, runtimeOutcome)
        }
    }

    /**
     * A superseded-owner cleanup is idempotently complete when this exact foreground Service
     * proves an empty physical resource vector both before and after the no-dispatch decision.
     * Stop deliberately does not use this shortcut: only Cleanup can describe an owner which a
     * preceding takeover cleanup already proved absent.
     */
    private fun confirmAlreadyReleasedCleanup(
        pre: AndroidPlatformVpnServiceNativeRuntimeEvidence,
    ): AndroidPlatformNativeEffectOutcome {
        val post = when (val observation = observeEvidence(EvidenceStage.AlreadyReleasedCleanup)) {
            is EvidenceObservation.Available -> observation.evidence
            is EvidenceObservation.Unavailable -> return uncertain(observation.detail)
        }
        if (
            !sameService(pre) ||
            !pre.foregroundReady ||
            pre.activeOwner != null ||
            !sameService(post) ||
            !post.foregroundReady ||
            post.activeOwner != null
        ) {
            return uncertain("VpnService already-released cleanup evidence changed")
        }
        return AndroidPlatformNativeEffectOutcome.Succeeded(post.observationWitnessID)
    }

    private fun completeSuccess(
        mapping: MappedRequest,
        outcome: AndroidPlatformVpnServiceNativeRuntimeOutcome.Succeeded,
    ): AndroidPlatformNativeEffectOutcome {
        val witness = canonicalWitness(outcome.externalWitnessID)
            ?: return uncertain("VpnService success witness is invalid")
        val post = when (val observation = observeEvidence(EvidenceStage.PostSuccess)) {
            is EvidenceObservation.Available -> observation.evidence
            is EvidenceObservation.Unavailable -> return uncertain(observation.detail)
        }
        if (!sameService(post) ||
            !post.foregroundReady ||
            post.activeOwner != mapping.expectedOwnerAfterSuccess ||
            outcome.observedOwner != mapping.expectedOwnerAfterSuccess ||
            outcome.releasedOwner != mapping.expectedReleasedOwnerOnSuccess
        ) {
            return uncertain("VpnService success owner evidence does not match the exact request")
        }
        return AndroidPlatformNativeEffectOutcome.Succeeded(witness)
    }

    private fun completeTerminalFailure(
        mapping: MappedRequest,
        outcome: AndroidPlatformVpnServiceNativeRuntimeOutcome.FailedTerminal,
    ): AndroidPlatformNativeEffectOutcome {
        val witness = canonicalWitness(outcome.externalWitnessID)
            ?: return uncertain("VpnService terminal witness is invalid")
        val detail = canonicalDetail(outcome.detail, "VpnService native runtime failed")
        val post = when (val observation = observeEvidence(EvidenceStage.PostFailure)) {
            is EvidenceObservation.Available -> observation.evidence
            is EvidenceObservation.Unavailable -> return uncertain(observation.detail)
        }
        if (!sameService(post) ||
            post.activeOwner != mapping.expectedOwnerAfterFailure ||
            outcome.observedOwner != mapping.expectedOwnerAfterFailure
        ) {
            return uncertain("VpnService terminal owner evidence does not match the exact request")
        }
        return AndroidPlatformNativeEffectOutcome.FailedTerminal(
            externalWitnessID = witness,
            detail = detail,
            nativeOwnerObservation = mapping.failureObservation,
        )
    }

    private fun mapRequest(request: AndroidPlatformNativeEffectRequest): MappedRequest =
        when (request) {
            is AndroidPlatformNativeEffectRequest.Start -> {
                val desired = AndroidTunnelArtifactOwner(
                    request.desiredSession,
                    request.desiredArtifact.descriptor,
                )
                val command = AndroidPlatformVpnServiceNativeCommand.Start(
                    desired,
                    request.desiredArtifact,
                    request.profileID,
                    request.clashPort,
                    request.appliedSourceReceipt,
                )
                MappedRequest(
                    expectedOwnerBefore = null,
                    expectedOwnerAfterSuccess = desired,
                    expectedOwnerAfterFailure = null,
                    expectedReleasedOwnerOnSuccess = null,
                    failureObservation =
                        AndroidHostCommandNativeOwnerObservation.DesiredOwnerNotApplied,
                    invoke = { it.start(command) },
                )
            }
            is AndroidPlatformNativeEffectRequest.Reload -> {
                val applied = AndroidTunnelArtifactOwner(
                    request.appliedSession,
                    request.appliedArtifact.descriptor,
                )
                val desired = AndroidTunnelArtifactOwner(
                    request.desiredSession,
                    request.desiredArtifact.descriptor,
                )
                val command = AndroidPlatformVpnServiceNativeCommand.Reload(
                    applied,
                    request.appliedArtifact,
                    desired,
                    request.desiredArtifact,
                    request.profileID,
                    request.clashPort,
                    request.verifiedRecovery.also { verified ->
                        requireRecoveryBinding(request, verified, applied, desired)
                    },
                    request.appliedSourceReceipt,
                )
                val recovering = request.recoveryAuthorization != null
                MappedRequest(
                    expectedOwnerBefore = applied.takeUnless { recovering },
                    expectedOwnerAfterSuccess = desired,
                    expectedOwnerAfterFailure = applied.takeUnless { recovering },
                    expectedReleasedOwnerOnSuccess = null,
                    failureObservation = if (recovering) {
                        AndroidHostCommandNativeOwnerObservation.RuntimeRecoveryOwnerAbsent
                    } else {
                        AndroidHostCommandNativeOwnerObservation.PreviousOwnerRetained
                    },
                    invoke = { it.reload(command) },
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
                val command = AndroidPlatformVpnServiceNativeCommand.Rollback(
                    failed,
                    request.failedArtifact,
                    restored,
                    request.restoredArtifact,
                    request.profileID,
                    request.clashPort,
                    request.verifiedRecovery.also { verified ->
                        requireRecoveryBinding(request, verified, failed, restored)
                    },
                    request.appliedSourceReceipt,
                )
                val recovering = request.recoveryAuthorization != null
                MappedRequest(
                    expectedOwnerBefore = failed.takeUnless { recovering },
                    expectedOwnerAfterSuccess = restored,
                    expectedOwnerAfterFailure = failed.takeUnless { recovering },
                    expectedReleasedOwnerOnSuccess = null,
                    failureObservation = if (recovering) {
                        AndroidHostCommandNativeOwnerObservation.RuntimeRecoveryOwnerAbsent
                    } else {
                        AndroidHostCommandNativeOwnerObservation.FailedDesiredOwnerRetained
                    },
                    invoke = { it.rollback(command) },
                )
            }
            is AndroidPlatformNativeEffectRequest.Stop -> {
                val command = AndroidPlatformVpnServiceNativeCommand.Stop(
                    request.releasedOwner,
                    request.stoppedSession,
                )
                cleanupMapping(
                    releasedOwner = request.releasedOwner,
                    stoppedSession = request.stoppedSession,
                    invoke = { it.stop(command) },
                )
            }
            is AndroidPlatformNativeEffectRequest.Cleanup -> {
                val command = AndroidPlatformVpnServiceNativeCommand.Cleanup(
                    request.releasedOwner,
                    request.stoppedSession,
                )
                cleanupMapping(
                    releasedOwner = request.releasedOwner,
                    stoppedSession = request.stoppedSession,
                    invoke = { it.cleanup(command) },
                )
            }
        }

    private fun cleanupMapping(
        releasedOwner: AndroidTunnelArtifactOwner,
        stoppedSession: AndroidTunnelSessionCursor,
        invoke: (AndroidPlatformVpnServiceNativeRuntimePort) ->
            AndroidPlatformVpnServiceNativeRuntimeOutcome,
    ): MappedRequest {
        if (stoppedSession == releasedOwner.sessionCursor) {
            fail("native cleanup stopped fence reused its released owner cursor")
        }
        return MappedRequest(
            expectedOwnerBefore = releasedOwner,
            expectedOwnerAfterSuccess = null,
            expectedOwnerAfterFailure = releasedOwner,
            expectedReleasedOwnerOnSuccess = releasedOwner,
            failureObservation = AndroidHostCommandNativeOwnerObservation.CleanupOwnerRetained,
            invoke = invoke,
        )
    }

    private fun requireRecoveryBinding(
        request: AndroidPlatformNativeEffectRequest,
        verified: AndroidPlatformNativeRuntimeVerifiedRecovery?,
        expectedBefore: AndroidTunnelArtifactOwner,
        expectedAfter: AndroidTunnelArtifactOwner,
    ) {
        val authorization = when (request) {
            is AndroidPlatformNativeEffectRequest.Reload -> request.recoveryAuthorization
            is AndroidPlatformNativeEffectRequest.Rollback -> request.recoveryAuthorization
            else -> null
        }
        check((authorization == null) == (verified == null)) {
            "native runtime recovery authorization and verified capability disagree"
        }
        if (verified != null) {
            check(
                verified.authorization == authorization &&
                    verified.binds(
                        request,
                        AndroidPlatformNativeRuntimeServiceIdentity(
                            verified.currentServiceIdentity.processEpoch,
                            expectedServiceOwnerLease.generation,
                        ),
                        expectedBefore,
                        expectedAfter,
                    ),
            ) { "native runtime recovery capability does not bind this Service request" }
        }
    }

    private fun AndroidPlatformVpnServiceNativeRuntimeOutcome.RejectedBeforeDispatch
        .toRejectedOrUncertain(): AndroidPlatformNativeEffectOutcome {
        val witness = canonicalWitness(externalWitnessID)
            ?: return uncertain("VpnService rejection witness is invalid")
        return AndroidPlatformNativeEffectOutcome.RetryableRejectedBeforeDispatch(
            externalWitnessID = witness,
            detail = canonicalDetail(detail, "VpnService rejected native dispatch"),
        )
    }

    private fun rejectedByGate(
        evidence: AndroidPlatformVpnServiceNativeRuntimeEvidence,
        detail: String,
    ): AndroidPlatformNativeEffectOutcome {
        val witness = canonicalWitness(evidence.observationWitnessID)
            ?: return uncertain("VpnService gate witness is invalid")
        return AndroidPlatformNativeEffectOutcome.RetryableRejectedBeforeDispatch(witness, detail)
    }

    private fun observeEvidence(stage: EvidenceStage): EvidenceObservation {
        val evidence = try {
            evidenceProvider.snapshot()
        } catch (failure: Throwable) {
            return evidenceUnavailable(stage, EvidenceFailureKind.ProviderThrow, failure)
        }
        if (evidence.serviceOwnerGeneration <= 0) {
            return evidenceUnavailable(stage, EvidenceFailureKind.InvalidServiceGeneration)
        }
        if (canonicalWitness(evidence.observationWitnessID) == null) {
            return evidenceUnavailable(stage, EvidenceFailureKind.InvalidWitness)
        }
        return EvidenceObservation.Available(evidence)
    }

    /** Fixed metadata only: never include a provider message, cause, owner or resource value. */
    private fun evidenceUnavailable(
        stage: EvidenceStage,
        kind: EvidenceFailureKind,
        failure: Throwable? = null,
    ): EvidenceObservation.Unavailable {
        val exceptionClass = if (failure == null) {
            "none"
        } else {
            runCatching { failure.javaClass.simpleName }.getOrDefault("")
                .takeIf(SAFE_EXCEPTION_CLASS::matches)
                ?: "Throwable"
        }
        return EvidenceObservation.Unavailable(
            "VpnService evidence unavailable: stage=${stage.code}; " +
                "failure_kind=${kind.code}; exception_class=$exceptionClass",
        )
    }

    private sealed interface EvidenceObservation {
        data class Available(val evidence: AndroidPlatformVpnServiceNativeRuntimeEvidence) :
            EvidenceObservation

        data class Unavailable(val detail: String) : EvidenceObservation
    }

    private enum class EvidenceStage(val code: String) {
        PreDispatch("pre_dispatch"),
        AlreadyReleasedCleanup("already_released_cleanup"),
        PostSuccess("post_success"),
        PostFailure("post_failure"),
    }

    private enum class EvidenceFailureKind(val code: String) {
        ProviderThrow("provider_throw"),
        InvalidServiceGeneration("invalid_service_generation"),
        InvalidWitness("invalid_witness"),
    }

    private fun sameService(evidence: AndroidPlatformVpnServiceNativeRuntimeEvidence): Boolean =
        evidence.isCurrentServiceInstance &&
            evidence.serviceOwnerGeneration == expectedServiceOwnerLease.generation

    private fun canonicalWitness(value: String): String? = value.takeIf(WITNESS_PATTERN::matches)

    private fun canonicalDetail(value: String, fallback: String): String =
        AndroidRuntimeApplyOutcome.sanitizeError(value).ifBlank { fallback }

    private fun uncertain(
        detail: String,
        failure: Throwable? = null,
    ): AndroidPlatformNativeEffectOutcome.OutcomeUncertain {
        val suffix = failure?.let { it.message ?: it.javaClass.simpleName }.orEmpty()
        return AndroidPlatformNativeEffectOutcome.OutcomeUncertain(
            canonicalDetail(listOf(detail, suffix).filter(String::isNotBlank).joinToString(": "), detail),
        )
    }

    private fun fail(message: String): Nothing =
        throw AndroidPlatformNativeOutboxException(message)

    private data class MappedRequest(
        val expectedOwnerBefore: AndroidTunnelArtifactOwner?,
        val expectedOwnerAfterSuccess: AndroidTunnelArtifactOwner?,
        val expectedOwnerAfterFailure: AndroidTunnelArtifactOwner?,
        val expectedReleasedOwnerOnSuccess: AndroidTunnelArtifactOwner?,
        val failureObservation: AndroidHostCommandNativeOwnerObservation,
        val invoke: (
            AndroidPlatformVpnServiceNativeRuntimePort,
        ) -> AndroidPlatformVpnServiceNativeRuntimeOutcome,
    )

    private companion object {
        val WITNESS_PATTERN = Regex("[A-Za-z0-9._:/-]{1,256}")
        val SAFE_EXCEPTION_CLASS = Regex("[A-Za-z][A-Za-z0-9_$]{0,95}")
    }
}
