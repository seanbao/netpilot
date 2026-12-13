package app.netpilot.android

/** Derived from the persisted negative proof, so every wake (including a new process) uses the same deadline. */
internal fun AndroidHostCommandEffect.nativeRetryNotBefore(): Long? {
    if (state != AndroidHostCommandEffectState.Ready || attempt <= 0 ||
        lastProof?.outcome != AndroidHostCommandEffectProofOutcome.NotApplied ||
        !AndroidPlatformNativeServiceDispatchTicketPolicy.isNativeKind(kind)) return null
    val delayMs = (250L shl (attempt - 1).coerceAtMost(7).toInt()).coerceAtMost(30_000L)
    return updatedUnixMs.coerceAtMost(Long.MAX_VALUE - delayMs) + delayMs
}

/** Exact claimed capability handler selected by durable effect kind after the wake is drained. */
internal fun interface AndroidPlatformOutboxClaimHandler {
    fun handle(claim: AndroidHostCommandEffectClaim, nowUnixMs: Long)

    /** Framework-bound routes can remain unavailable without consuming a durable claim. */
    fun isReady(): Boolean = true
}

/** Process-start scheduling boundary; the ticket remains a wake hint, never execution authority. */
internal fun interface AndroidPlatformOutboxPumpScheduler {
    fun schedule(ticket: AndroidPlatformStatePostCommitWorkTicket): AndroidPlatformOutboxWakeDisposition
}

internal sealed interface AndroidPlatformOutboxPumpReport {
    data class ClaimRaceRebased(
        val ticket: AndroidPlatformStatePostCommitWorkTicket,
        val conflictingHostStateVersion: AndroidHostStateVersion,
    ) : AndroidPlatformOutboxPumpReport

    data class ActiveClaimSkipped(
        val ticket: AndroidPlatformStatePostCommitWorkTicket,
        val leaseUntilUnixMs: Long,
    ) : AndroidPlatformOutboxPumpReport

    data class ReconciliationRequired(
        val ticket: AndroidPlatformStatePostCommitWorkTicket,
        val state: AndroidHostCommandEffectState,
        val leaseUntilUnixMs: Long?,
    ) : AndroidPlatformOutboxPumpReport

    data class HandlerFailed(
        val ticket: AndroidPlatformStatePostCommitWorkTicket,
        val claim: AndroidHostCommandEffectClaim,
        val durableClaimRetained: Boolean,
        val failure: Throwable,
    ) : AndroidPlatformOutboxPumpReport

    data class ScheduleFailed(
        val ticket: AndroidPlatformStatePostCommitWorkTicket,
        val failure: Throwable,
    ) : AndroidPlatformOutboxPumpReport

    data class PostHandlerLifecycleScanFailed(
        val completedTicket: AndroidPlatformStatePostCommitWorkTicket,
        val failure: Throwable,
    ) : AndroidPlatformOutboxPumpReport
}

internal fun interface AndroidPlatformOutboxPumpReporter {
    fun report(event: AndroidPlatformOutboxPumpReport)
}

/**
 * Kind-aware durable claim budget.
 *
 * Native effects must cover both a potentially slow framework/Mihomo transition and a cold
 * process recovery. The remaining effect kinds keep the shorter generic lease so an unavailable
 * non-native boundary is reconciled promptly after process death.
 */
internal data class AndroidPlatformOutboxClaimLeasePolicy(
    val defaultLeaseDurationMs: Long,
    val nativeLeaseDurationMs: Long,
) {
    init {
        requireValid(defaultLeaseDurationMs, "default")
        requireValid(nativeLeaseDurationMs, "native")
        require(nativeLeaseDurationMs >= defaultLeaseDurationMs) {
            "native outbox claim lease cannot be shorter than the default lease"
        }
    }

    fun durationMs(kind: AndroidHostCommandEffectKind): Long =
        if (AndroidPlatformNativeServiceDispatchTicketPolicy.isNativeKind(kind)) {
            nativeLeaseDurationMs
        } else {
            defaultLeaseDurationMs
        }

    private fun requireValid(durationMs: Long, label: String) {
        require(durationMs in 1..AndroidHostCommandEffectPolicy.MAX_LEASE_MS) {
            "$label outbox claim lease duration is invalid"
        }
    }

    companion object {
        const val PRODUCTION_DEFAULT_LEASE_DURATION_MS = 60_000L
        const val PRODUCTION_NATIVE_LEASE_DURATION_MS = 120_000L
        const val PRODUCTION_NATIVE_STANDBY_GRACE_MS = 1_000L

        fun fixed(durationMs: Long) = AndroidPlatformOutboxClaimLeasePolicy(
            defaultLeaseDurationMs = durationMs,
            nativeLeaseDurationMs = durationMs,
        )

        fun production() = AndroidPlatformOutboxClaimLeasePolicy(
            defaultLeaseDurationMs = PRODUCTION_DEFAULT_LEASE_DURATION_MS,
            nativeLeaseDurationMs = PRODUCTION_NATIVE_LEASE_DURATION_MS,
        )
    }
}

internal data class AndroidPlatformOutboxProcessStartScan(
    val scannedHostStateVersion: AndroidHostStateVersion,
    val readyTickets: List<AndroidPlatformStatePostCommitWorkTicket>,
    val scheduledTickets: List<AndroidPlatformStatePostCommitWorkTicket>,
    val duplicatePendingTickets: List<AndroidPlatformStatePostCommitWorkTicket>,
    val activeClaims: List<AndroidPlatformOutboxPumpReport.ActiveClaimSkipped>,
    val reconciliationRequired: List<AndroidPlatformOutboxPumpReport.ReconciliationRequired>,
    val scheduleFailures: List<AndroidPlatformOutboxPumpReport.ScheduleFailed>,
)

internal open class AndroidPlatformOutboxPumpException(
    message: String,
    cause: Throwable? = null,
) : IllegalStateException(message, cause)

internal class AndroidPlatformOutboxPumpHandlerException(
    message: String,
    cause: Throwable,
) : AndroidPlatformOutboxPumpException(message, cause)

internal class AndroidPlatformOutboxPumpOutcomeUncertainException(
    message: String,
    cause: Throwable,
) : AndroidPlatformOutboxPumpException(message, cause)

/**
 * Process-wide durable outbox pump.
 *
 * A wake ticket is re-read and claimed through [AndroidPlatformOutboxClaimCoordinator]. Only after
 * that durable decision does the pump drain the scheduler token, and only a newly acquired claim is
 * routed to its injected handler. Duplicate/active claims are never executed again. Handler errors
 * never requeue or release a claim; the pump verifies and reports whether the exact claim remains
 * durable so expiry/reconciliation can own recovery.
 *
 * Process-start recovery is deliberately asymmetric: Ready rows are rebuilt into current-lineage
 * tickets and scheduled in stable command/ordinal order. Active Claimed rows are left alone, while
 * expired Claimed and Unknown rows are reported for reconciliation and never replayed directly.
 */
internal class AndroidPlatformOutboxPump(
    private val repository: AndroidPlatformStateRepository,
    private val claimCoordinator: AndroidPlatformOutboxClaimCoordinator,
    handlers: Map<AndroidHostCommandEffectKind, AndroidPlatformOutboxClaimHandler>,
    private val clock: () -> Long,
    private val leaseOwner: String,
    private val claimLeasePolicy: AndroidPlatformOutboxClaimLeasePolicy,
    private val recoveryWakeScheduler: AndroidPlatformDurableRecoveryWakeScheduler =
        AndroidPlatformNoOpDurableRecoveryWakeScheduler,
    private val reporter: AndroidPlatformOutboxPumpReporter = AndroidPlatformOutboxPumpReporter {},
    private val postHandlerLifecycleScan: () -> Unit = {},
) : AndroidPlatformOutboxClaimWorker {
    private val handlers = handlers.toMap()

    init {
        if (!LEASE_OWNER_PATTERN.matches(leaseOwner)) {
            fail("outbox pump lease owner is invalid")
        }
    }

    override fun wakeForDurableClaim(
        ticket: AndroidPlatformStatePostCommitWorkTicket,
        wakeDrained: () -> Unit,
    ) {
        // Handler coverage is process configuration, not durable state. Reject a missing route
        // before reading/claiming so a deployment mistake can never strand a Ready row as Claimed.
        val handler = handlers[ticket.kind] ?: throw AndroidPlatformOutboxPumpHandlerException(
            "outbox wake has no injected handler",
            IllegalStateException("missing handler for ${ticket.kind.wireValue}"),
        )
        val handlerReady = try {
            handler.isReady()
        } catch (failure: Throwable) {
            throw AndroidPlatformOutboxPumpHandlerException(
                "outbox handler readiness check failed",
                failure,
            )
        }
        if (!handlerReady) {
            throw AndroidPlatformOutboxPumpHandlerException(
                "outbox handler is not attached",
                IllegalStateException("unavailable handler for ${ticket.kind.wireValue}"),
            )
        }
        val nowUnixMs = positiveClock()
        val leaseUntilUnixMs = leaseDeadline(
            nowUnixMs = nowUnixMs,
            leaseDurationMs = claimLeasePolicy.durationMs(ticket.kind),
        )
        val result = claimWithRaceRebase(
            ticket = ticket,
            leaseUntilUnixMs = leaseUntilUnixMs,
            nowUnixMs = nowUnixMs,
        )

        // The scheduler token protects wake delivery only. It must not be held while an external
        // handler runs, otherwise a handler crash could permanently suppress process recovery.
        wakeDrained()

        if (result is AndroidPlatformOutboxClaimResult.NotClaimable) {
            reportNotClaimable(ticket, result, nowUnixMs)
            return
        }
        val claimed = result as AndroidPlatformOutboxClaimResult.Claimed
        try {
            handler.handle(claimed.claim, nowUnixMs)
        } catch (failure: Throwable) {
            val retained = exactClaimRetained(claimed.claim)
            reportSafely(
                AndroidPlatformOutboxPumpReport.HandlerFailed(
                    ticket = ticket,
                    claim = claimed.claim,
                    durableClaimRetained = retained,
                    failure = failure,
                ),
                failure,
            )
            if (!retained) {
                throw AndroidPlatformOutboxPumpOutcomeUncertainException(
                    "outbox handler failed after its durable claim changed",
                    failure,
                )
            }
            throw AndroidPlatformOutboxPumpHandlerException(
                "outbox handler failed; exact durable claim is retained",
                failure,
            )
        }
        try {
            postHandlerLifecycleScan()
        } catch (failure: Throwable) {
            reportSafely(AndroidPlatformOutboxPumpReport.PostHandlerLifecycleScanFailed(ticket, failure))
        }
    }

    private var lastConfirmedNativeRows = emptyList<Pair<String, Long>>()
    private var lastRetainedWakeUnixMs = 0L

    /** Rebuilds persistent native recovery and Ready wakes from one Authority snapshot. */
    fun scanAndScheduleAtProcessStart(
        scheduler: AndroidPlatformOutboxPumpScheduler,
    ): AndroidPlatformOutboxProcessStartScan {
        val nowUnixMs = positiveClock()
        val authority = repository.snapshotAuthority()
        val effects = authority.host.effectHistories.values
            .flatten()
            .filterNot { it.state.terminal }
            .sortedWith(
                compareBy<AndroidHostCommandEffect>(
                    { it.commandRef.logicalID },
                    { it.ordinal },
                    { it.effectID },
                ),
            )

        // Confirm one authority-wide persistent wake from the same snapshot before any Ready row can
        // be submitted or uncertain-effect reconciliation can be scheduled. KEEP preserves a Work
        // that may have created this process while rebuilding a missing or terminal old obligation.
        val nativeRows = effects.filter { AndroidPlatformNativeServiceDispatchTicketPolicy.isNativeKind(it.kind) }
            .map { it.effectID to it.updatedUnixMs }
        synchronized(this) {
            // A fresh process or changed row must confirm KEEP immediately. Repeated scans of
            // identical rows share that confirmation for WorkManager's minimum backoff window.
            val elapsed = nowUnixMs - lastRetainedWakeUnixMs
            if (nativeRows.isNotEmpty() && (nativeRows != lastConfirmedNativeRows ||
                    elapsed !in 0L until androidx.work.WorkRequest.MIN_BACKOFF_MILLIS)) {
                recoveryWakeScheduler.armRetainedNativeEffects()
                lastRetainedWakeUnixMs = nowUnixMs
            }
            lastConfirmedNativeRows = nativeRows
        }
        val ready = mutableListOf<AndroidPlatformStatePostCommitWorkTicket>()
        val scheduled = mutableListOf<AndroidPlatformStatePostCommitWorkTicket>()
        val duplicates = mutableListOf<AndroidPlatformStatePostCommitWorkTicket>()
        val active = mutableListOf<AndroidPlatformOutboxPumpReport.ActiveClaimSkipped>()
        val reconciliation = mutableListOf<AndroidPlatformOutboxPumpReport.ReconciliationRequired>()
        val scheduleFailures = mutableListOf<AndroidPlatformOutboxPumpReport.ScheduleFailed>()

        effects.forEach { effect ->
            val ticket = effect.ticket(authority.host.version)
            if (effect.state == AndroidHostCommandEffectState.Ready) {
                ready += ticket
                if ((effect.nativeRetryNotBefore() ?: 0L) > nowUnixMs) return@forEach
                try {
                    when (scheduler.schedule(ticket)) {
                        AndroidPlatformOutboxWakeDisposition.Scheduled -> scheduled += ticket
                        AndroidPlatformOutboxWakeDisposition.DuplicatePending -> duplicates += ticket
                    }
                } catch (failure: Throwable) {
                    val event = AndroidPlatformOutboxPumpReport.ScheduleFailed(ticket, failure)
                    scheduleFailures += event
                    reportSafely(event, failure)
                }
            } else if (effect.state == AndroidHostCommandEffectState.Claimed) {
                val leaseUntil = requireNotNull(effect.leaseUntilUnixMs)
                if (leaseUntil > nowUnixMs) {
                    val event = AndroidPlatformOutboxPumpReport.ActiveClaimSkipped(
                        ticket,
                        leaseUntil,
                    )
                    active += event
                } else {
                    val event = AndroidPlatformOutboxPumpReport.ReconciliationRequired(
                        ticket,
                        effect.state,
                        leaseUntil,
                    )
                    reconciliation += event
                    reportSafely(event)
                }
            } else if (effect.state == AndroidHostCommandEffectState.Unknown) {
                val event = AndroidPlatformOutboxPumpReport.ReconciliationRequired(
                    ticket,
                    effect.state,
                    effect.leaseUntilUnixMs,
                )
                reconciliation += event
                reportSafely(event)
            } else {
                fail("process-start scan found an unsupported non-terminal outbox state")
            }
        }
        return AndroidPlatformOutboxProcessStartScan(
            scannedHostStateVersion = authority.host.version,
            readyTickets = ready.toList(),
            scheduledTickets = scheduled.toList(),
            duplicatePendingTickets = duplicates.toList(),
            activeClaims = active.toList(),
            reconciliationRequired = reconciliation.toList(),
            scheduleFailures = scheduleFailures.toList(),
        )
    }

    private fun claimWithRaceRebase(
        ticket: AndroidPlatformStatePostCommitWorkTicket,
        leaseUntilUnixMs: Long,
        nowUnixMs: Long,
    ): AndroidPlatformOutboxClaimResult {
        return try {
            claimOnce(
                ticket = ticket,
                leaseUntilUnixMs = leaseUntilUnixMs,
                nowUnixMs = nowUnixMs,
            )
        } catch (conflict: AndroidPlatformStateConflictException) {
            reportSafely(
                AndroidPlatformOutboxPumpReport.ClaimRaceRebased(
                    ticket,
                    conflict.currentHostStateVersion,
                ),
            )
            // A single authoritative re-read distinguishes an unrelated CAS winner from the
            // duplicate claimant. Native recovery is armed again before a rebased Ready candidate
            // can attempt its second CAS; a second conflict propagates fail-closed to a later wake.
            claimOnce(
                ticket = ticket,
                leaseUntilUnixMs = leaseUntilUnixMs,
                nowUnixMs = nowUnixMs,
            )
        }
    }

    private fun claimOnce(
        ticket: AndroidPlatformStatePostCommitWorkTicket,
        leaseUntilUnixMs: Long,
        nowUnixMs: Long,
    ): AndroidPlatformOutboxClaimResult =
        if (AndroidPlatformNativeServiceDispatchTicketPolicy.isNativeKind(ticket.kind)) {
            claimNativeAfterRecoveryWake(
                ticket = ticket,
                leaseUntilUnixMs = leaseUntilUnixMs,
                nowUnixMs = nowUnixMs,
            )
        } else {
            claimCoordinator.claim(
                ticket = ticket,
                leaseOwner = leaseOwner,
                leaseUntilUnixMs = leaseUntilUnixMs,
                nowUnixMs = nowUnixMs,
            )
        }

    /**
     * Prepares the exact native claim, durably arms its recovery wake, then attempts the Host CAS.
     *
     * Preparing [candidate] is pure. The recovery scheduler is therefore the final external
     * boundary before the Ready row can become Claimed. If arming throws, no Repository transition
     * has been attempted and the row remains Ready. The actor then requires the exact armed attempt;
     * a concurrent Ready retry or CAS conflict rebases through a newly armed candidate.
     */
    private fun claimNativeAfterRecoveryWake(
        ticket: AndroidPlatformStatePostCommitWorkTicket,
        leaseUntilUnixMs: Long,
        nowUnixMs: Long,
    ): AndroidPlatformOutboxClaimResult {
        val current = repository.snapshotAuthority()
        requireTicketAuthority(current, ticket)
        val effect = exactEffect(current, ticket)
        if (effect.state != AndroidHostCommandEffectState.Ready ||
            (effect.nativeRetryNotBefore() ?: 0L) > nowUnixMs) {
            return AndroidPlatformOutboxClaimResult.NotClaimable(current, effect.state)
        }
        val candidate = AndroidHostDurableAggregatePolicy.claimEffect(
            aggregate = current.host,
            effectID = effect.effectID,
            leaseOwner = leaseOwner,
            leaseUntilUnixMs = leaseUntilUnixMs,
            nowUnixMs = nowUnixMs,
        )
        val claim = candidate.claim
            ?: throw AndroidPlatformOutboxClaimException(
                "Ready native outbox claim did not release a capability",
            )
        if (effect.attempt == Long.MAX_VALUE || claim.attempt != effect.attempt + 1L) {
            throw AndroidPlatformOutboxClaimException(
                "native outbox recovery wake does not bind the exact next attempt",
            )
        }
        recoveryWakeScheduler.arm(
            AndroidPlatformDurableRecoveryWakeArmRequest(
                effectID = effect.effectID,
                kind = effect.kind,
                nextAttempt = claim.attempt,
                leaseUntilUnixMs = leaseUntilUnixMs,
            ),
        )
        return claimCoordinator.claimAfterRecoveryWake(
            ticket = ticket,
            leaseOwner = leaseOwner,
            leaseUntilUnixMs = leaseUntilUnixMs,
            nowUnixMs = nowUnixMs,
            recoveryWakeAttempt = claim.attempt,
        )
    }

    private fun requireTicketAuthority(
        current: AndroidPlatformStateAuthority,
        ticket: AndroidPlatformStatePostCommitWorkTicket,
    ) {
        if (
            current.host.version.lineage != ticket.committedHostStateVersion.lineage ||
            current.host.version.generation < ticket.committedHostStateVersion.generation
        ) {
            throw AndroidPlatformOutboxClaimException(
                "outbox wake ticket is from another or future Host authority",
            )
        }
    }

    private fun reportNotClaimable(
        ticket: AndroidPlatformStatePostCommitWorkTicket,
        result: AndroidPlatformOutboxClaimResult.NotClaimable,
        nowUnixMs: Long,
    ) {
        val effect = exactEffect(result.authority, ticket)
        if (effect.state != result.state) {
            fail("outbox not-claimable result does not match its Authority")
        }
        if (effect.state == AndroidHostCommandEffectState.Claimed) {
            val leaseUntil = requireNotNull(effect.leaseUntilUnixMs)
            val event = if (leaseUntil > nowUnixMs) {
                AndroidPlatformOutboxPumpReport.ActiveClaimSkipped(ticket, leaseUntil)
            } else {
                AndroidPlatformOutboxPumpReport.ReconciliationRequired(
                    ticket,
                    effect.state,
                    leaseUntil,
                )
            }
            reportSafely(event)
        } else if (effect.state == AndroidHostCommandEffectState.Unknown) {
            reportSafely(
                AndroidPlatformOutboxPumpReport.ReconciliationRequired(
                    ticket,
                    effect.state,
                    effect.leaseUntilUnixMs,
                ),
            )
        } else if (!effect.state.terminal && (effect.nativeRetryNotBefore() ?: 0L) <= nowUnixMs) {
            fail("Ready outbox effect was returned without a durable claim")
        }
    }

    private fun exactClaimRetained(claim: AndroidHostCommandEffectClaim): Boolean = try {
        val authority = repository.snapshotAuthority()
        authority.host.effectHistories[claim.commandRef.logicalID]
            .orEmpty()
            .singleOrNull { it.effectID == claim.effectID }
            ?.matches(claim) == true
    } catch (_: Throwable) {
        false
    }

    private fun exactEffect(
        authority: AndroidPlatformStateAuthority,
        ticket: AndroidPlatformStatePostCommitWorkTicket,
    ): AndroidHostCommandEffect = authority.host.effectHistories[ticket.commandRef.logicalID]
        .orEmpty()
        .singleOrNull { effect ->
            effect.effectID == ticket.effectID &&
                effect.commandRef == ticket.commandRef &&
                effect.kind == ticket.kind
        }
        ?: fail("outbox ticket no longer names one exact durable effect")

    private fun AndroidHostCommandEffect.matches(
        claim: AndroidHostCommandEffectClaim,
    ): Boolean =
        state == AndroidHostCommandEffectState.Claimed &&
            effectID == claim.effectID &&
            ordinal == claim.ordinal &&
            commandRef == claim.commandRef &&
            kind == claim.kind &&
            attempt == claim.attempt &&
            leaseOwner == claim.leaseOwner &&
            leaseUntilUnixMs == claim.leaseUntilUnixMs &&
            targetSession == claim.targetSession &&
            desiredSession == claim.desiredSession &&
            desiredArtifact == claim.desiredArtifact &&
            appliedArtifact == claim.appliedArtifact &&
            cleanupTarget == claim.cleanupTarget

    private fun AndroidHostCommandEffect.ticket(
        version: AndroidHostStateVersion,
    ) = AndroidPlatformStatePostCommitWorkTicket(
        committedHostStateVersion = version,
        commandRef = commandRef,
        effectID = effectID,
        kind = kind,
    )

    private fun positiveClock(): Long {
        val value = try {
            clock()
        } catch (failure: Throwable) {
            throw AndroidPlatformOutboxPumpException("outbox pump clock failed", failure)
        }
        if (value <= 0) fail("outbox pump clock is not positive")
        return value
    }

    private fun leaseDeadline(nowUnixMs: Long, leaseDurationMs: Long): Long {
        if (nowUnixMs > Long.MAX_VALUE - leaseDurationMs) {
            fail("outbox pump lease deadline overflows")
        }
        return nowUnixMs + leaseDurationMs
    }

    private fun reportSafely(event: AndroidPlatformOutboxPumpReport) {
        try {
            reporter.report(event)
        } catch (_: Throwable) {
            // Observability is not authority. With no primary business failure, a broken reporter
            // must not block claim-race rebasing or prevent later process-start tickets from scan.
        }
    }

    private fun reportSafely(
        event: AndroidPlatformOutboxPumpReport,
        primary: Throwable,
    ) {
        try {
            reporter.report(event)
        } catch (reportFailure: Throwable) {
            if (reportFailure !== primary) primary.addSuppressed(reportFailure)
        }
    }

    private fun fail(message: String): Nothing = throw AndroidPlatformOutboxPumpException(message)

    private companion object {
        val LEASE_OWNER_PATTERN = Regex("[A-Za-z0-9._:-]{1,128}")
    }
}
