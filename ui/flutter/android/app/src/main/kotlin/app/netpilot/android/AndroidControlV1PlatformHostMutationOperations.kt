package app.netpilot.android

import android.os.Build
import app.netpilot.contract.v1.CorruptTunnelSnapshot
import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.ErrorOrigin
import app.netpilot.contract.v1.ExecuteRequest
import app.netpilot.contract.v1.ExecuteResponse
import app.netpilot.contract.v1.FieldViolation
import app.netpilot.contract.v1.HostStateVersion
import app.netpilot.contract.v1.RequestEnvelope
import app.netpilot.contract.v1.TunnelSessionCursor
import app.netpilot.contract.v1.TunnelSessionExpectation
import app.netpilot.contract.v1.TunnelStopReason

/** Typed Android-owned control.v1 mutations over the complete platform Authority. */
internal fun interface AndroidControlV1PlatformHostMutationOperations {
    fun execute(request: RequestEnvelope): ExecuteResponse
}

internal object UnsupportedAndroidControlV1PlatformHostMutationOperations :
    AndroidControlV1PlatformHostMutationOperations {
    override fun execute(request: RequestEnvelope): ExecuteResponse =
        throw AndroidControlV1OperationException(
            code = ErrorCode.ERROR_CODE_UNSUPPORTED_OPERATION,
            origin = ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
            message = "durable platform-state mutation bundle is not enabled",
        )
}

/**
 * Admission facade for the five Android-owned durable mutations.
 *
 * New identities bind the request's exact Host/preferences/tunnel expectations before a pure
 * Authority transition is planned. An exact durable identity is instead a read-only late replay:
 * current versions may have advanced, but a retained Ready effect is re-woken so a scheduler
 * failure after the original commit cannot strand durable work.
 */
internal class AndroidRepositoryControlV1PlatformHostMutationOperations(
    private val repository: AndroidPlatformStateRepository,
    private val outboxScheduler: AndroidPlatformOutboxScheduler,
    private val runtimeTunnelStatus: () -> AndroidTunnelRuntimeSnapshot =
        AndroidTunnelRuntimeSnapshot::unobserved,
    private val nativeRuntimeConfirmed: (AndroidTunnelSessionRef) -> Boolean = { false },
    private val clock: () -> Long = System::currentTimeMillis,
    private val initialSmartRouting: Boolean = true,
    private val nativeRuntimeTopology: AndroidPlatformNativeRuntimeTopologyObservationPort? = null,
    private val exactAdmissionGuard: AndroidExactHostAdmissionGuard? = null,
    private val frameworkAlwaysOn: () -> Boolean = {
        Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q &&
            AndroidVpnProcessController.activeService?.isAlwaysOn == true
    },
    private val cancelStartPreparation: (AndroidTunnelSessionCursor) -> Unit = { cursor ->
        AndroidVpnProcessController.activeService?.cancelStartPreparation(cursor)
    },
) : AndroidControlV1PlatformHostMutationOperations {
    override fun execute(request: RequestEnvelope): ExecuteResponse = executeValidated(validate(request))

    fun executeFrameworkStart(request: RequestEnvelope): ExecuteResponse = executeValidated(
        AndroidControlV1HostCommandCanonicalizer.requireExistingVpnOwnership(validate(request)),
    )

    private fun executeValidated(validated: AndroidValidatedHostCommand): ExecuteResponse {
        val stopManagedByAndroid = validated.execute.operationCase == ExecuteRequest.OperationCase.STOP_TUNNEL &&
            validated.execute.stopTunnel.reason == TunnelStopReason.TUNNEL_STOP_REASON_USER && frameworkAlwaysOn()
        val exactAdmission = try {
            exactAdmissionGuard?.observeOnce(validated)
        } catch (failure: AndroidExactHostAdmissionGuardException) {
            throw failedPrecondition("execute.exact_native_admission", failure.message.orEmpty())
        }
        val preparingCancellation = if (validated.execute.operationCase == ExecuteRequest.OperationCase.STOP_TUNNEL) {
            val beforeObservation = snapshot()
            val reviewed = exactAdmission?.preparingStartReview ?: if (
                beforeObservation.host.commands[validated.ref.logicalID] == null
            ) AndroidPreparingStartCancellation.capture(beforeObservation) else null
            reviewed?.let { original ->
                val noOwner = exactAdmission?.preparingStartOwnerFree ?: runCatching { nativeRuntimeTopology?.observe() }.getOrNull()
                    as? AndroidPlatformNativeRuntimeTopologyObservation.ExactNoOwner
                if (noOwner == null) throw failedPrecondition("execute.stop_tunnel.expected_tunnel",
                    "preparing Start cancellation requires exact native owner absence")
                original to noOwner
            }
        } else null
        // Native observation stays outside the Repository's pure transition planner. A stable
        // Store fence is rechecked by the final Host CAS; an OS/VPN boolean is never sufficient.
        val ownerFreeRecovery = if (
            exactAdmission == null &&
            validated.execute.operationCase == ExecuteRequest.OperationCase.STOP_TUNNEL &&
            snapshot().tunnelSession?.let { session ->
                session.phase == AndroidTunnelSessionPhase.Stopped &&
                    session.runtimeApply.state == AndroidRuntimeApplyState.Failed &&
                    session.runtimeApply.recoveryRequired
            } == true
        ) {
            (runCatching { nativeRuntimeTopology?.observe() }.getOrNull()
                as? AndroidPlatformNativeRuntimeTopologyObservation.ExactNoOwner)?.takeIf {
                    snapshot().host.lifecycleOwnership.executionOwner == null ||
                        AndroidDetachedFailedStopRecovery.runtimeIdle(runtimeTunnelStatus())
                }
        } else {
            null
        }
        val observedAt = positiveClock()
        val applied = applyNewOrReplay(validated, observedAt, ownerFreeRecovery, exactAdmission,
            preparingCancellation, stopManagedByAndroid)
        // A Stop reserved behind a claimed native Start has no runnable outbox effect yet.
        // Interrupt only that Start's preparation; its normal receipt still releases the waiter.
        val ownership = applied.authority.host.lifecycleOwnership
        if (ownership.reservedStop?.command?.ref == validated.ref) {
            ownership.blockedNativeStartCursor()?.let(cancelStartPreparation)
        }
        if (validated.execute.operationCase == ExecuteRequest.OperationCase.STOP_TUNNEL &&
            AndroidDetachedFailedStopRecovery.eligible(applied.authority)) {
            val recovered = AndroidDetachedFailedStopRecovery.reconcile(repository, nativeRuntimeTopology, runtimeTunnelStatus, validated.ref)
            if (recovered?.committed == true) return response(validated, recovered.authority, positiveClock(), replayed = !applied.committed)
        }
        if (!applied.committed) {
            return replay(validated, applied.authority, observedAt)
        }
        applied.postCommitWork?.let(::schedule)
        return response(validated, applied.authority, observedAt, replayed = false)
    }

    private fun validate(request: RequestEnvelope): AndroidValidatedHostCommand = try {
        AndroidControlV1HostCommandCanonicalizer.validateMutationAdmission(request)
    } catch (failure: AndroidHostCommandValidationException) {
        throw AndroidControlV1OperationException(
            code = ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
            origin = ErrorOrigin.ERROR_ORIGIN_TRANSPORT,
            message = "typed platform Host mutation request is invalid",
            violations = failure.violations.map { violation ->
                fieldViolation(violation.field, violation.description)
            },
        )
    } catch (_: IllegalArgumentException) {
        throw invalid("execute.operation", "operation is not a supported platform Host mutation")
    }

    private fun identity(
        existing: AndroidHostCommandRecord?,
        incoming: AndroidValidatedHostCommand,
    ): AndroidHostCommandIdentityDecision {
        val classified = AndroidHostCommandIdentityClassifier.classify(existing?.ref, incoming.ref)
        return if (
            classified == AndroidHostCommandIdentityDecision.Replay &&
            existing?.canonicalPayload != incoming.canonicalPayload.canonicalJSON
        ) {
            AndroidHostCommandIdentityDecision.Conflict
        } else {
            classified
        }
    }

    private fun validateNewAdmission(
        current: AndroidPlatformStateAuthority,
        validated: AndroidValidatedHostCommand,
    ) {
        val execute = validated.execute
        when (execute.operationCase) {
            ExecuteRequest.OperationCase.UPDATE_UI_PREFERENCES -> {
                val request = execute.updateUiPreferences
                requireHostVersion(
                    current,
                    request.expectedHostStateVersion,
                    "execute.update_ui_preferences.expected_host_state_version",
                )
                requirePreferencesGeneration(
                    current,
                    request.expectedGeneration,
                    "execute.update_ui_preferences.expected_generation",
                )
            }
            ExecuteRequest.OperationCase.APPLY_TUNNEL_PREFERENCES -> {
                val request = execute.applyTunnelPreferences
                requireHostVersion(
                    current,
                    request.expectedHostStateVersion,
                    "execute.apply_tunnel_preferences.expected_host_state_version",
                )
                requirePreferencesGeneration(
                    current,
                    request.expectedPreferencesGeneration,
                    "execute.apply_tunnel_preferences.expected_preferences_generation",
                )
                requireTunnelExpectation(
                    current,
                    request.expectedTunnel,
                    "execute.apply_tunnel_preferences.expected_tunnel",
                )
            }
            ExecuteRequest.OperationCase.START_TUNNEL -> {
                val request = execute.startTunnel
                requireHostVersion(
                    current,
                    request.expectedHostStateVersion,
                    "execute.start_tunnel.expected_host_state_version",
                )
                requireTunnelExpectation(
                    current,
                    request.expectedTunnel,
                    "execute.start_tunnel.expected_tunnel",
                )
            }
            ExecuteRequest.OperationCase.STOP_TUNNEL -> {
                val request = execute.stopTunnel
                requireHostVersion(
                    current,
                    request.expectedHostStateVersion,
                    "execute.stop_tunnel.expected_host_state_version",
                )
                val expected = request.expectedTunnel.domainCursor()
                if (current.tunnelSession?.cursor() != expected || current.corruptTunnelSnapshot != null) {
                    throw failedPrecondition(
                        "execute.stop_tunnel.expected_tunnel",
                        "the durable tunnel cursor no longer matches this Stop request",
                    )
                }
            }
            ExecuteRequest.OperationCase.RECOVER_TUNNEL_SESSION -> {
                val expected = execute.recoverTunnelSession.expectedCorruptSnapshot.domainSnapshot()
                if (current.corruptTunnelSnapshot != expected) {
                    throw failedPrecondition(
                        "execute.recover_tunnel_session.expected_corrupt_snapshot",
                        "the durable corrupt snapshot no longer matches this recovery request",
                    )
                }
            }
            else -> throw invalid(
                "execute.operation",
                "operation is not a supported platform Host mutation",
            )
        }
    }

    private fun planNew(
        current: AndroidPlatformStateAuthority,
        validated: AndroidValidatedHostCommand,
        nowUnixMs: Long,
        ownerFreeRecovery: AndroidPlatformNativeRuntimeTopologyObservation.ExactNoOwner?,
        preparingCancellation: Pair<AndroidPreparingStartCancellationReview, AndroidPlatformNativeRuntimeTopologyObservation.ExactNoOwner>?,
    ): AndroidPlatformStateAuthorityTransition = try {
        when (validated.execute.operationCase) {
            ExecuteRequest.OperationCase.UPDATE_UI_PREFERENCES -> {
                val request = validated.execute.updateUiPreferences
                AndroidPlatformPreferencesAuthorityTransitionPolicy.updateUiPreferences(
                    current = current,
                    command = command(validated, target = null),
                    expectedHostStateVersion = request.expectedHostStateVersion.domainVersion(),
                    expectedPreferencesGeneration = request.expectedGeneration,
                    newLanguageTag = request.languageTag,
                    smartRouting = current.preferences?.smartRouting ?: initialSmartRouting,
                    quickSettingsHintAcknowledged =
                        if (request.hasQuickSettingsHintAcknowledged()) {
                            request.quickSettingsHintAcknowledged
                        } else {
                            current.preferences?.quickSettingsHintAcknowledged ?: false
                        },
                    startupSelfTestDisabled = request
                        .takeIf { it.hasStartupSelfTestDisabled() }
                        ?.startupSelfTestDisabled,
                    profileIntroductionSha256 = request
                        .takeIf { it.hasProfileIntroductionSha256() }
                        ?.profileIntroductionSha256,
                    publishEffectID = effectID(validated),
                    nowUnixMs = nowUnixMs,
                )
            }
            ExecuteRequest.OperationCase.APPLY_TUNNEL_PREFERENCES -> {
                val request = validated.execute.applyTunnelPreferences
                val target = current.tunnelSession?.cursor()
                if (
                    current.tunnelSession?.phase == AndroidTunnelSessionPhase.Active &&
                    current.corruptTunnelSnapshot == null
                ) {
                    AndroidPlatformReloadAuthorityTransitionPolicy.reserveReload(
                        current = current,
                        command = command(validated, target),
                        expectedHostStateVersion = request.expectedHostStateVersion.domainVersion(),
                        expectedPreferencesGeneration = request.expectedPreferencesGeneration,
                        newSmartRouting = request.smartRouting,
                        applied = current.appliedMaterialization(),
                        prepareEffectID = effectID(validated),
                        nowUnixMs = nowUnixMs,
                    )
                } else {
                    AndroidPlatformPreferencesAuthorityTransitionPolicy.applyTunnelPreferencesWithoutReload(
                        current = current,
                        command = command(validated, target),
                        expectedHostStateVersion = request.expectedHostStateVersion.domainVersion(),
                        expectedPreferencesGeneration = request.expectedPreferencesGeneration,
                        newSmartRouting = request.smartRouting,
                        resultJSON = EMPTY_RESULT,
                        nowUnixMs = nowUnixMs,
                    )
                }
            }
            ExecuteRequest.OperationCase.START_TUNNEL ->
                AndroidPlatformStateAuthorityTransitionPolicy.reserveStart(
                    current = current,
                    command = command(validated, current.tunnelSession?.cursor()),
                    prepareEffectID = effectID(validated),
                    nowUnixMs = nowUnixMs,
                )
            ExecuteRequest.OperationCase.STOP_TUNNEL -> {
                val target = validated.execute.stopTunnel.expectedTunnel.domainCursor()
                val stopCommand = command(validated, target)
                when (current.tunnelSession?.phase) {
                    AndroidTunnelSessionPhase.Active ->
                        AndroidPlatformStopAuthorityTransitionPolicy.reserveActiveStop(
                            current = current,
                            command = stopCommand,
                            stopEffectID = effectID(validated),
                            stoppedCursor = AndroidPlatformHostCommandIdentityPolicy
                                .stoppedSuccessorCursor(validated.ref, target, nowUnixMs),
                            nowUnixMs = nowUnixMs,
                        )
                    AndroidTunnelSessionPhase.Stopped -> if (current.host.lifecycleOwnership.executionOwner != null) {
                        val recovered = ownerFreeRecovery?.let { absence ->
                            AndroidDetachedFailedStopRecovery.admitFailedCleanupStop(current, stopCommand, absence.fence, nowUnixMs)
                        }
                        recovered ?: run {
                            val (reviewed, noOwner) = preparingCancellation ?: throw failedPrecondition(
                                "execute.stop_tunnel.expected_tunnel", "stopped lifecycle owner requires an exact preparation or detached failed cleanup")
                            AndroidPlatformStopAuthorityTransitionPolicy.cancelPreparingStart(current, stopCommand, effectID(validated),
                                AndroidPlatformHostCommandIdentityPolicy.stoppedSuccessorCursor(validated.ref, target, nowUnixMs),
                                reviewed, noOwner, nowUnixMs)
                        }
                    } else AndroidPlatformStopAuthorityTransitionPolicy.completeAlreadyStoppedStopWithRecovery(
                            current = current,
                            command = stopCommand,
                            resultJSON = EMPTY_RESULT,
                            nowUnixMs = nowUnixMs,
                            ownerFreeRecovery = ownerFreeRecovery,
                        )
                    AndroidTunnelSessionPhase.PendingPermission ->
                        AndroidPlatformStopAuthorityTransitionPolicy.cancelPendingPermissionStart(
                            current = current,
                            command = stopCommand,
                            stopEffectID = effectID(validated),
                            stoppedCursor = AndroidPlatformHostCommandIdentityPolicy
                                .stoppedSuccessorCursor(validated.ref, target, nowUnixMs),
                            nowUnixMs = nowUnixMs,
                        )
                    null,
                    -> throw failedPrecondition(
                        "execute.stop_tunnel.expected_tunnel",
                        "Stop requires an active, pending-permission, or already-stopped durable tunnel session",
                    )
                }
            }
            ExecuteRequest.OperationCase.RECOVER_TUNNEL_SESSION -> {
                val expected = validated.execute.recoverTunnelSession
                    .expectedCorruptSnapshot
                    .domainSnapshot()
                AndroidPlatformRecoverAuthorityTransitionPolicy.recoverCorruptTunnelSession(
                    current = current,
                    command = command(validated, current.tunnelSession?.cursor()),
                    expectedCorruptSnapshot = expected,
                    resultJSON = EMPTY_RESULT,
                    nowUnixMs = nowUnixMs,
                )
            }
            else -> throw invalid(
                "execute.operation",
                "operation is not a supported platform Host mutation",
            )
        }
    } catch (failure: AndroidControlV1OperationException) {
        throw failure
    } catch (failure: IllegalStateException) {
        throw failedPrecondition(
            "execute.${validated.execute.operationCase.name.lowercase()}",
            failure.message.sanitized("platform Host mutation precondition failed"),
        )
    }

    private fun applyNewOrReplay(
        validated: AndroidValidatedHostCommand,
        observedAt: Long,
        ownerFreeRecovery: AndroidPlatformNativeRuntimeTopologyObservation.ExactNoOwner?,
        exactAdmission: AndroidExactHostAdmissionObservation?,
        preparingCancellation: Pair<AndroidPreparingStartCancellationReview, AndroidPlatformNativeRuntimeTopologyObservation.ExactNoOwner>?,
        stopManagedByAndroid: Boolean,
    ): AndroidPlatformStateAppliedAuthorityTransition {
        return try {
            val planner: (AndroidPlatformStateAuthority) -> AndroidPlatformStateAuthorityTransition = { current ->
                val existing = current.host.commands[validated.ref.logicalID]
                when (identity(existing, validated)) {
                    AndroidHostCommandIdentityDecision.Conflict -> logicalIdentityConflict()
                    AndroidHostCommandIdentityDecision.Replay -> {
                        exactAdmission?.rejectReplay()
                        AndroidPlatformStateAuthorityTransition.Replay(current)
                    }
                    AndroidHostCommandIdentityDecision.New -> {
                        if (stopManagedByAndroid) {
                            throw failedPrecondition(ANDROID_ALWAYS_ON_STOP_FIELD,
                                "turn off Always-on VPN in Android VPN settings before disconnecting")
                        }
                        requireRecoverableNewIdentity(current, validated, observedAt)
                        validateNewAdmission(current, validated)
                        val planned = planNew(current, validated, observedAt, ownerFreeRecovery, preparingCancellation)
                        exactAdmission?.bind(current, validated, planned) ?: planned
                    }
                }
            }
            if (exactAdmission == null) repository.applyAuthorityTransition(planner)
            else repository.applyExactAdmissionTransition(planner)
        } catch (failure: AndroidExactHostAdmissionGuardException) {
            throw failedPrecondition("execute.exact_native_admission", failure.message.orEmpty())
        } catch (conflict: AndroidPlatformStateConflictException) {
            if (exactAdmission != null) {
                // No winner adoption/re-wake for this single reviewed attempt.
                throw failedPrecondition("execute.exact_native_admission",
                    "guarded Host or native authority changed; query the original command instead of dispatching again")
            }
            val winner = snapshot()
            val existing = winner.host.commands[validated.ref.logicalID]
            if (identity(existing, validated) == AndroidHostCommandIdentityDecision.Replay) {
                return AndroidPlatformStateAppliedAuthorityTransition(
                    authority = winner,
                    postCommitWork = null,
                    committed = false,
                )
            }
            throw AndroidControlV1OperationException(
                code = ErrorCode.ERROR_CODE_CONFLICT,
                origin = ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
                message = "platform Host mutation lost its durable compare-and-set",
                retryable = true,
                violations = listOf(
                    fieldViolation(
                        expectedVersionField(validated.execute),
                        "the durable Host authority advanced before this command committed",
                    ),
                ),
            )
        } catch (failure: AndroidPlatformStateBootstrapRequiredException) {
            throw notBootstrapped()
        } catch (failure: AndroidPlatformStateStoreCorruptException) {
            throw persistence("durable Android platform authority is corrupt", retryable = false)
        } catch (failure: AndroidPlatformStateStoreValidationException) {
            throw persistence("durable Android platform mutation was rejected", retryable = false)
        } catch (failure: AndroidPlatformStateStoreWriteUncertainException) {
            if (exactAdmission != null) {
                throw persistence("guarded Host write outcome is uncertain; query the original command without dispatching again", retryable = false)
            }
            throw persistence("durable Android platform mutation could not be committed", retryable = true)
        } catch (failure: AndroidPlatformStateStoreException) {
            throw persistence("durable Android platform mutation could not be committed", retryable = exactAdmission == null)
        } catch (failure: AndroidPlatformStateTransactionException) {
            throw persistence("Android platform mutation transaction was rejected", retryable = false)
        }
    }

    private fun replay(
        validated: AndroidValidatedHostCommand,
        authority: AndroidPlatformStateAuthority,
        observedAt: Long,
    ): ExecuteResponse {
        val existing = authority.host.commands[validated.ref.logicalID]
            ?: logicalIdentityConflict()
        if (identity(existing, validated) != AndroidHostCommandIdentityDecision.Replay) {
            logicalIdentityConflict()
        }
        authority.host.effectHistories[validated.ref.logicalID]
            .orEmpty()
            .singleOrNull { effect -> effect.state == AndroidHostCommandEffectState.Ready }
            ?.let { effect ->
                schedule(
                    AndroidPlatformStatePostCommitWorkTicket(
                        committedHostStateVersion = authority.host.version,
                        commandRef = effect.commandRef,
                        effectID = effect.effectID,
                        kind = effect.kind,
                    ),
                )
            }
        return response(validated, authority, observedAt, replayed = true)
    }

    private fun response(
        validated: AndroidValidatedHostCommand,
        authority: AndroidPlatformStateAuthority,
        observedAt: Long,
        replayed: Boolean,
    ): ExecuteResponse {
        val record = authority.host.commands[validated.ref.logicalID]
            ?: throw AndroidControlV1ProviderDataException(
                "host_mutation.command",
                "committed Host command is absent from the Authority",
            )
        val receipt = AndroidControlV1HostCommandProtoMapper.receipt(
            record = record,
            witness = authority.host.version,
            observedUnixMs = observedAt,
            replayed = replayed,
        )
        return AndroidControlV1HostMutationResponseMapper.response(
            execute = validated.execute,
            status = authority.tunnelStatusSnapshot(),
            command = receipt,
            evidenceID = null,
        )
    }

    private fun AndroidPlatformStateAuthority.tunnelStatusSnapshot(): AndroidTunnelStatusSnapshot {
        val durable = controlStateSnapshot()
        val confirmed = durable.tunnelSession?.let { session ->
            runCatching { nativeRuntimeConfirmed(session.ref) }.getOrNull()
        }
        return AndroidTunnelStatusSnapshot(
            durable = durable,
            runtime = runtimeTunnelStatus().copy(nativeOwnerConfirmed = confirmed),
        )
    }

    private fun snapshot(): AndroidPlatformStateAuthority = try {
        repository.snapshotAuthority()
    } catch (_: AndroidPlatformStateBootstrapRequiredException) {
        throw notBootstrapped()
    } catch (_: AndroidPlatformStateStoreCorruptException) {
        throw persistence("durable Android platform authority is corrupt", retryable = false)
    } catch (_: AndroidPlatformStateStoreValidationException) {
        throw persistence("durable Android platform authority failed validation", retryable = false)
    } catch (_: AndroidPlatformStateStoreException) {
        throw persistence("durable Android platform authority could not be read", retryable = true)
    } catch (_: AndroidPlatformStateTransactionException) {
        throw persistence("durable Android platform authority is internally inconsistent", retryable = false)
    }

    private fun schedule(ticket: AndroidPlatformStatePostCommitWorkTicket) {
        try {
            outboxScheduler.schedule(ticket)
        } catch (_: Throwable) {
            throw AndroidControlV1OperationException(
                code = ErrorCode.ERROR_CODE_UNAVAILABLE,
                origin = ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
                message = "Host command is durable but its outbox wake could not be scheduled",
                retryable = true,
            )
        }
    }

    private fun requireRecoverableNewIdentity(
        current: AndroidPlatformStateAuthority,
        validated: AndroidValidatedHostCommand,
        nowUnixMs: Long,
    ) {
        if (validated.ref.createdUnixMs <= current.dedupeFloorUnixMs) {
            throw AndroidControlV1OperationException(
                code = ErrorCode.ERROR_CODE_CONFLICT,
                origin = ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
                message = "Host command identity is older than the durable dedupe floor",
                violations = listOf(
                    fieldViolation(
                        "mutation_ref.logical_id",
                        "choose a new identity inside the recoverable command window",
                    ),
                ),
            )
        }
        if (nowUnixMs < validated.ref.createdUnixMs) {
            throw failedPrecondition(
                "mutation_ref.created_unix_ms",
                "Host command creation time is still in the future",
            )
        }
        if (nowUnixMs >= validated.ref.expiresUnixMs) {
            throw AndroidControlV1OperationException(
                code = ErrorCode.ERROR_CODE_DEADLINE_EXCEEDED,
                origin = ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
                message = "Host command recovery window has expired",
                retryable = false,
                violations = listOf(
                    fieldViolation("mutation_ref.expires_unix_ms", "use a fresh durable command identity"),
                ),
            )
        }
    }

    private fun requireHostVersion(
        current: AndroidPlatformStateAuthority,
        expected: HostStateVersion,
        field: String,
    ) {
        if (current.host.version != expected.domainVersion()) {
            throw failedPrecondition(field, "the durable HostStateVersion has advanced")
        }
    }

    private fun requirePreferencesGeneration(
        current: AndroidPlatformStateAuthority,
        expected: Long,
        field: String,
    ) {
        if ((current.preferences?.generation ?: 0L) != expected) {
            throw failedPrecondition(field, "the durable preference generation has advanced")
        }
    }

    private fun requireTunnelExpectation(
        current: AndroidPlatformStateAuthority,
        expected: TunnelSessionExpectation,
        field: String,
    ) {
        val matches = when (expected.currentCase) {
            TunnelSessionExpectation.CurrentCase.ABSENT ->
                expected.absent && current.tunnelSession == null && current.corruptTunnelSnapshot == null
            TunnelSessionExpectation.CurrentCase.SESSION ->
                current.corruptTunnelSnapshot == null &&
                    current.tunnelSession?.cursor() == expected.session.domainCursor()
            TunnelSessionExpectation.CurrentCase.CORRUPT ->
                current.corruptTunnelSnapshot == expected.corrupt.domainSnapshot()
            TunnelSessionExpectation.CurrentCase.CURRENT_NOT_SET,
            null,
            -> false
        }
        if (!matches) throw failedPrecondition(field, "the durable tunnel expectation has advanced")
    }

    private fun AndroidPlatformStateAuthority.appliedMaterialization():
        AndroidPlatformTunnelSessionMaterialization {
        val session = tunnelSession
            ?.takeIf { it.phase == AndroidTunnelSessionPhase.Active }
            ?: error("active reload has no active tunnel session")
        val owner = host.artifactLifecycle.applied
            ?: error("active reload has no exact applied artifact owner")
        return AndroidPlatformTunnelSessionMaterialization(
            cursor = session.cursor(),
            descriptor = owner.artifact,
            config = requireNotNull(session.config),
            profileID = requireNotNull(session.profileID),
            clashPort = requireNotNull(session.clashPort),
        )
    }

    private fun command(
        validated: AndroidValidatedHostCommand,
        target: AndroidTunnelSessionCursor?,
    ) = AndroidHostCommandRecord(
        ref = validated.ref,
        canonicalPayload = validated.canonicalPayload.canonicalJSON,
        phase = AndroidHostCommandPhase.Preparing,
        state = AndroidHostCommandState.Running,
        createdUnixMs = validated.ref.createdUnixMs,
        updatedUnixMs = validated.ref.createdUnixMs,
        terminalUnixMs = null,
        targetSession = target,
    )

    private fun effectID(validated: AndroidValidatedHostCommand): String =
        AndroidPlatformHostCommandIdentityPolicy.effectID(validated.ref, 1)

    private fun positiveClock(): Long {
        val value = try {
            clock()
        } catch (_: Throwable) {
            throw AndroidControlV1OperationException(
                code = ErrorCode.ERROR_CODE_INTERNAL,
                origin = ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
                message = "platform Host mutation clock failed",
            )
        }
        return value.takeIf { it > 0 }
            ?: throw AndroidControlV1OperationException(
                code = ErrorCode.ERROR_CODE_INTERNAL,
                origin = ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
                message = "platform Host mutation clock is invalid",
            )
    }

    private fun expectedVersionField(execute: ExecuteRequest): String = when (execute.operationCase) {
        ExecuteRequest.OperationCase.UPDATE_UI_PREFERENCES ->
            "execute.update_ui_preferences.expected_host_state_version"
        ExecuteRequest.OperationCase.APPLY_TUNNEL_PREFERENCES ->
            "execute.apply_tunnel_preferences.expected_host_state_version"
        ExecuteRequest.OperationCase.START_TUNNEL -> "execute.start_tunnel.expected_host_state_version"
        ExecuteRequest.OperationCase.STOP_TUNNEL -> "execute.stop_tunnel.expected_host_state_version"
        ExecuteRequest.OperationCase.RECOVER_TUNNEL_SESSION ->
            "execute.recover_tunnel_session.expected_corrupt_snapshot"
        else -> "execute.operation"
    }

    private fun HostStateVersion.domainVersion() = AndroidHostStateVersion(lineage, generation)

    private fun TunnelSessionCursor.domainCursor() = AndroidTunnelSessionCursor(
        ref = AndroidTunnelSessionRef(ref.opaqueId, ref.generation),
        revision = revision,
        updatedUnixMs = updatedUnixMs,
    )

    private fun CorruptTunnelSnapshot.domainSnapshot() = AndroidCorruptTunnelSnapshot(
        sha256 = sha256,
        sizeBytes = sizeBytes,
    )

    private fun AndroidTunnelSession.cursor() = AndroidTunnelSessionCursor(ref, revision, updatedAt)

    private fun logicalIdentityConflict(): Nothing = throw AndroidControlV1OperationException(
        code = ErrorCode.ERROR_CODE_CONFLICT,
        origin = ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
        message = "logical Host command ID is bound to different durable content",
        retryable = false,
        violations = listOf(
            fieldViolation(
                "mutation_ref.logical_id",
                "the logical ID already identifies a different Host command",
            ),
        ),
    )

    private fun invalid(field: String, description: String) = AndroidControlV1OperationException(
        code = ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
        origin = ErrorOrigin.ERROR_ORIGIN_TRANSPORT,
        message = "typed platform Host mutation request is invalid",
        violations = listOf(fieldViolation(field, description)),
    )

    private fun failedPrecondition(field: String, description: String) =
        AndroidControlV1OperationException(
            code = ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
            origin = ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
            message = "platform Host mutation precondition failed",
            retryable = false,
            violations = listOf(fieldViolation(field, description)),
        )

    private fun notBootstrapped() = AndroidControlV1OperationException(
        code = ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
        origin = ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
        message = "Android platform state has not been bootstrapped",
        retryable = false,
    )

    private fun persistence(message: String, retryable: Boolean) = AndroidControlV1OperationException(
        code = ErrorCode.ERROR_CODE_PERSISTENCE_FAILED,
        origin = ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
        message = message,
        retryable = retryable,
    )

    private fun fieldViolation(field: String, description: String): FieldViolation =
        FieldViolation.newBuilder().setField(field).setDescription(description).build()

    private fun String?.sanitized(fallback: String): String = this
        ?.replace(Regex("[\\r\\n\\t\\u0000-\\u001f\\u007f]+"), " ")
        ?.trim()
        ?.take(MAX_ERROR_MESSAGE_LENGTH)
        ?.ifBlank { null }
        ?: fallback

    private companion object {
        const val EMPTY_RESULT = "{}"
        const val MAX_ERROR_MESSAGE_LENGTH = 512
    }
}
