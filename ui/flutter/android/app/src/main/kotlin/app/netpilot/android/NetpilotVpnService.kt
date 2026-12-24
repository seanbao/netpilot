package app.netpilot.android

import android.annotation.SuppressLint
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.content.pm.ServiceInfo
import android.net.ConnectivityManager
import android.net.VpnService
import android.os.Build
import android.os.Handler
import android.os.IBinder
import android.os.Looper
import android.os.PowerManager
import android.os.SystemClock
import android.widget.Toast
import androidx.annotation.ChecksSdkIntAtLeast
import app.netpilot.contract.v1.ReadLiveSelectorGroupsResponse
import io.nekohasekai.mihomo.Mihomo
import io.nekohasekai.netpilot.Netpilot
import org.json.JSONObject
import java.util.concurrent.ArrayBlockingQueue
import java.util.concurrent.RejectedExecutionException
import java.util.concurrent.ThreadPoolExecutor
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicLong
import java.util.concurrent.atomic.AtomicReference
import java.util.concurrent.locks.ReentrantLock
import kotlin.concurrent.withLock

/**
 * Exact Service-generation lifecycle over the process-owned native proof Store.
 *
 * Physical foreground/native work is inadmissible until [attach] has committed, and receipt
 * dispatch is inadmissible until [publishForegroundReady] has committed. Retirement accepts both
 * stable and mutation-odd revisions so Android destruction, revocation, or replacement always
 * terminalizes an in-flight receipt before asynchronous physical cleanup begins.
 */
internal class AndroidPlatformVpnServiceNativeRuntimeLedgerCoordinator(
    val identity: AndroidPlatformNativeRuntimeServiceIdentity,
    private val store: AndroidPlatformNativeRuntimeProofStore,
    private val clock: () -> Long,
    private val witnessFactory: (String) -> String,
) {
    private var pendingAbandonmentConfirmation: AbandonmentConfirmation? = null
    private var confirmedAbandonmentState: AndroidPlatformNativeRuntimeDurableState? = null

    @Synchronized
    fun attach(): AndroidPlatformNativeRuntimeDurableState {
        val current = requireRuntime("attach")
        if (current.serviceIdentity == identity) {
            check(
                current.lifecycle in setOf(
                    AndroidPlatformNativeRuntimeDurableLifecycle.Attached,
                    AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady,
                ),
            ) { "native Service identity is already retired" }
            return current
        }
        check(current.processEpoch == identity.processEpoch) {
            "native Service process epoch differs from its proof Store"
        }
        return try {
            requireApplied(
                "attach",
                store.attachService(
                    identity = identity,
                    expectedRevision = current.resourceRevision,
                    nowUnixMs = nowAtLeast(current.updatedUnixMs),
                    externalWitnessID = witnessFactory("service-attach"),
                ),
            )
        } catch (failure: Throwable) {
            val replay = runCatching(store::readRuntime).getOrNull()
            if (
                replay?.serviceIdentity == identity &&
                replay.lifecycle in setOf(
                    AndroidPlatformNativeRuntimeDurableLifecycle.Attached,
                    AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady,
                )
            ) {
                replay
            } else {
                throw failure
            }
        }
    }

    @Synchronized
    fun publishForegroundReady(): AndroidPlatformNativeRuntimeDurableState {
        val current = requireRuntime("foreground publication")
        check(current.serviceIdentity == identity) {
            "native foreground publication lost its exact Service generation"
        }
        if (current.lifecycle == AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady) {
            return current
        }
        check(current.lifecycle == AndroidPlatformNativeRuntimeDurableLifecycle.Attached) {
            "native foreground publication requires an attached Service"
        }
        return try {
            requireApplied(
                "foreground publication",
                store.publishForeground(
                    identity = identity,
                    ready = true,
                    expectedRevision = current.resourceRevision,
                    nowUnixMs = nowAtLeast(current.updatedUnixMs),
                    externalWitnessID = witnessFactory("foreground-ready"),
                ),
            )
        } catch (failure: Throwable) {
            val replay = runCatching(store::readRuntime).getOrNull()
            if (
                replay?.serviceIdentity == identity &&
                replay.lifecycle == AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady
            ) {
                replay
            } else {
                throw failure
            }
        }
    }

    /** False means a newer exact Service generation already owns the durable checkpoint. */
    @Synchronized
    fun retire(reason: String): Boolean {
        val detail = canonicalDetail(reason)
        val current = requireRuntime("retirement")
        check(current.processEpoch == identity.processEpoch) {
            "native Service retirement crossed its process epoch"
        }
        if (current.serviceIdentity != identity) return false
        if (current.lifecycle == AndroidPlatformNativeRuntimeDurableLifecycle.Retired) return true
        check(
            current.lifecycle in setOf(
                AndroidPlatformNativeRuntimeDurableLifecycle.Attached,
                AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady,
            ),
        ) { "native Service retirement found an incompatible lifecycle" }
        requireApplied(
            "retirement",
            store.retireService(
                identity = identity,
                expectedRevision = current.resourceRevision,
                nowUnixMs = nowAtLeast(current.updatedUnixMs),
                externalWitnessID = witnessFactory("service-retired"),
                detail = detail,
            ),
        )
        return true
    }

    /** Publishes the owner-free fence only after this exact retired generation released resources. */
    @Synchronized
    fun confirmResourcesAbandoned(): AndroidPlatformNativeRuntimeDurableState {
        confirmedAbandonmentState?.let { return it }
        val current = requireRuntime("resource abandonment confirmation")
        pendingAbandonmentConfirmation?.takeIf {
            it.provesConfirmedOrSuperseded(current, identity)
        }?.let {
            confirmedAbandonmentState = current
            return current
        }
        check(current.processEpoch == identity.processEpoch) {
            "native resource abandonment confirmation crossed its process epoch"
        }
        check(current.serviceIdentity == identity) {
            "native resource abandonment confirmation lost its exact Service generation"
        }
        check(
            current.lifecycle == AndroidPlatformNativeRuntimeDurableLifecycle.Retired &&
                current.stable &&
                current.activeReceiptKey == null &&
                current.observedOwner == null,
        ) { "native resource abandonment confirmation requires an exact stable retirement" }
        val confirmation = pendingAbandonmentConfirmation ?: AbandonmentConfirmation(
            processEpoch = identity.processEpoch,
            processStartedUnixMs = current.processStartedUnixMs,
            retiredRevision = current.resourceRevision,
            detachedRevision = nextStableRevision(current.resourceRevision),
            confirmationUnixMs = nowAtLeast(current.updatedUnixMs),
            externalWitnessID = witnessFactory("resources-abandoned"),
        ).also { pendingAbandonmentConfirmation = it }
        check(current.resourceRevision == confirmation.retiredRevision) {
            "native resource abandonment confirmation changed its retired revision"
        }
        return requireApplied(
            "resource abandonment confirmation",
            store.confirmRetiredResourcesAbandoned(
                identity = identity,
                expectedRevision = current.resourceRevision,
                nowUnixMs = confirmation.confirmationUnixMs,
                externalWitnessID = confirmation.externalWitnessID,
            ),
        ).also { confirmed ->
            check(confirmation.matches(confirmed)) {
                "native resource abandonment confirmation returned an inexact Detached successor"
            }
            confirmedAbandonmentState = confirmed
        }
    }

    private fun requireRuntime(operation: String): AndroidPlatformNativeRuntimeDurableState =
        checkNotNull(store.readRuntime()) {
            "native runtime checkpoint is absent during Service $operation"
        }

    private fun requireApplied(
        operation: String,
        result: AndroidPlatformNativeRuntimeStoreWriteResult<AndroidPlatformNativeRuntimeDurableState>,
    ): AndroidPlatformNativeRuntimeDurableState = when (result) {
        is AndroidPlatformNativeRuntimeStoreWriteResult.Applied -> result.value
        is AndroidPlatformNativeRuntimeStoreWriteResult.Replay -> result.value
        is AndroidPlatformNativeRuntimeStoreWriteResult.Conflict ->
            error("native Service $operation lost its durable revision fence")
    }

    private fun nowAtLeast(lowerBound: Long): Long {
        val now = clock()
        check(now > 0) { "native Service ledger clock is invalid" }
        return maxOf(now, lowerBound)
    }

    private fun nextStableRevision(revision: Long): Long {
        check(revision >= 0 && revision % 2L == 0L && revision <= Long.MAX_VALUE - 2L) {
            "native resource abandonment confirmation revision is exhausted"
        }
        return revision + 2L
    }

    private fun canonicalDetail(value: String): String {
        var detail = AndroidRuntimeApplyOutcome.sanitizeError(value).ifBlank {
            "durable native Service retired"
        }
        while (detail.toByteArray(Charsets.UTF_8).size > MAX_DETAIL_BYTES) {
            detail = detail.dropLast(1)
            if (detail.lastOrNull()?.isHighSurrogate() == true) detail = detail.dropLast(1)
        }
        return detail.ifBlank { "durable native Service retired" }
    }

    private companion object {
        const val MAX_DETAIL_BYTES = 512
    }

    private data class AbandonmentConfirmation(
        val processEpoch: AndroidPlatformNativeRuntimeProcessEpoch,
        val processStartedUnixMs: Long,
        val retiredRevision: Long,
        val detachedRevision: Long,
        val confirmationUnixMs: Long,
        val externalWitnessID: String,
    ) {
        fun matches(state: AndroidPlatformNativeRuntimeDurableState): Boolean =
            state.processEpoch == processEpoch &&
                state.processStartedUnixMs == processStartedUnixMs &&
                state.serviceGeneration == null &&
                state.lifecycle == AndroidPlatformNativeRuntimeDurableLifecycle.Detached &&
                state.resourceRevision == detachedRevision &&
                state.updatedUnixMs == confirmationUnixMs &&
                state.stable &&
                state.activeReceiptKey == null &&
                state.observedOwner == null &&
                state.externalWitnessID == externalWitnessID &&
                state.detail == null

        fun provesConfirmedOrSuperseded(
            state: AndroidPlatformNativeRuntimeDurableState,
            retiredIdentity: AndroidPlatformNativeRuntimeServiceIdentity,
        ): Boolean {
            if (matches(state)) return true
            if (
                state.processEpoch != processEpoch ||
                state.processStartedUnixMs != processStartedUnixMs ||
                state.resourceRevision <= detachedRevision ||
                state.updatedUnixMs < confirmationUnixMs
            ) {
                return false
            }
            return when (state.lifecycle) {
                AndroidPlatformNativeRuntimeDurableLifecycle.Detached -> state.stable
                AndroidPlatformNativeRuntimeDurableLifecycle.Attached,
                AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady,
                AndroidPlatformNativeRuntimeDurableLifecycle.Retired,
                -> (state.serviceGeneration ?: 0L) > retiredIdentity.serviceGeneration
            }
        }
    }
}

/** Invalidates every asynchronous recovery continuation when a newer Service start is admitted. */
internal class AndroidVpnServiceDurableStartGenerationFence {
    private val generation = AtomicLong()

    fun admit(): Long = generation.updateAndGet { current ->
        check(current < Long.MAX_VALUE) { "durable Service start generation exhausted" }
        current + 1
    }

    fun invalidate() {
        generation.updateAndGet { current ->
            if (current == Long.MAX_VALUE) current else current + 1
        }
    }

    fun isCurrent(candidate: Long): Boolean = candidate > 0 && generation.get() == candidate
}

/** Minimal Authority fact needed to bound a recovery-only foreground Service. */
internal data class AndroidVpnServiceDurableRecoveryNativeObligation(
    val state: AndroidHostCommandEffectState,
    val leaseUntilUnixMs: Long?,
) {
    init {
        require(!state.terminal) { "durable recovery obligation is already terminal" }
        if (state == AndroidHostCommandEffectState.Claimed) {
            require(leaseUntilUnixMs != null && leaseUntilUnixMs > 0) {
                "claimed durable recovery obligation omitted its lease deadline"
            }
        }
    }
}

/** Inspecting an empty recovery Service must never force initialization of its native runtime. */
internal fun observeDurableRecoveryOwnerWithoutActivation(
    nativeRuntimeInitialized: Boolean,
    snapshot: () -> AndroidTunnelArtifactOwner?,
): AndroidVpnServiceDurableOwnerObservation = if (nativeRuntimeInitialized) {
    observeDurableVpnServiceOwner(snapshot)
} else {
    AndroidVpnServiceDurableOwnerObservation.Empty
}

/** Finalization is safe only after both the physical owner and every native obligation are gone. */
internal enum class AndroidVpnServicePostNativeResultDisposition {
    KeepActiveOwner,
    KeepNativeOperationInFlight,
    KeepNonterminalNativeObligation,
    FinalizeOwnerFree,
    FailInFlightWithoutClaimedObligation,
    FailUnobservable,
}

internal fun durableServicePostNativeResultDisposition(
    ownerObservation: AndroidVpnServiceDurableOwnerObservation,
    nativeObligations: List<AndroidVpnServiceDurableRecoveryNativeObligation>,
): AndroidVpnServicePostNativeResultDisposition = when (ownerObservation) {
    is AndroidVpnServiceDurableOwnerObservation.Active ->
        AndroidVpnServicePostNativeResultDisposition.KeepActiveOwner
    AndroidVpnServiceDurableOwnerObservation.OperationInFlight -> if (
        nativeObligations.any { it.state == AndroidHostCommandEffectState.Claimed }
    ) {
        AndroidVpnServicePostNativeResultDisposition.KeepNativeOperationInFlight
    } else {
        AndroidVpnServicePostNativeResultDisposition.FailInFlightWithoutClaimedObligation
    }
    AndroidVpnServiceDurableOwnerObservation.Empty -> if (nativeObligations.isNotEmpty()) {
        AndroidVpnServicePostNativeResultDisposition.KeepNonterminalNativeObligation
    } else {
        AndroidVpnServicePostNativeResultDisposition.FinalizeOwnerFree
    }
    is AndroidVpnServiceDurableOwnerObservation.Unobservable ->
        AndroidVpnServicePostNativeResultDisposition.FailUnobservable
}

/** Presentation derived from one exact, durably settled native effect. */
internal sealed interface AndroidVpnServiceCommittedNativePresentation {
    data object Running : AndroidVpnServiceCommittedNativePresentation

    data object Stopped : AndroidVpnServiceCommittedNativePresentation

    data class Failed(val detail: String) : AndroidVpnServiceCommittedNativePresentation
}

internal fun durableNativeEffectPresentation(
    ticket: AndroidPlatformNativeServiceDispatchTicket,
    effect: AndroidHostCommandEffect,
): AndroidVpnServiceCommittedNativePresentation {
    AndroidHostCommandEffectPolicy.validateRecord(effect)
    val claim = AndroidHostCommandEffectClaim(
        effectID = effect.effectID,
        ordinal = effect.ordinal,
        commandRef = effect.commandRef,
        kind = effect.kind,
        attempt = effect.attempt,
        leaseOwner = checkNotNull(effect.leaseOwner) {
            "settled native effect omitted its retained lease owner"
        },
        leaseUntilUnixMs = checkNotNull(effect.leaseUntilUnixMs) {
            "settled native effect omitted its retained lease deadline"
        },
        targetSession = effect.targetSession,
        desiredSession = effect.desiredSession,
        desiredArtifact = effect.desiredArtifact,
        appliedArtifact = effect.appliedArtifact,
        cleanupTarget = effect.cleanupTarget,
    )
    check(AndroidPlatformNativeServiceDispatchTicketPolicy.matches(ticket, claim)) {
        "native Service result does not bind its exact dispatch ticket"
    }
    val proof = checkNotNull(effect.lastProof) {
        "settled native effect omitted its exact proof"
    }
    return when (effect.state) {
        AndroidHostCommandEffectState.Succeeded -> {
            check(proof.outcome == AndroidHostCommandEffectProofOutcome.Succeeded) {
                "native success presentation has a non-success proof"
            }
            when (effect.kind) {
                AndroidHostCommandEffectKind.StartNativeTunnel,
                AndroidHostCommandEffectKind.ReloadNativeTunnel,
                AndroidHostCommandEffectKind.RollbackNativeTunnel,
                -> AndroidVpnServiceCommittedNativePresentation.Running
                AndroidHostCommandEffectKind.StopNativeTunnel,
                AndroidHostCommandEffectKind.CleanupSupersededTunnel,
                -> AndroidVpnServiceCommittedNativePresentation.Stopped
                else -> error("non-native effect reached native Service presentation")
            }
        }
        AndroidHostCommandEffectState.FailedTerminal -> {
            check(proof.outcome == AndroidHostCommandEffectProofOutcome.FailedTerminal) {
                "native failure presentation has a non-failure proof"
            }
            AndroidVpnServiceCommittedNativePresentation.Failed(
                AndroidRuntimeApplyOutcome.sanitizeError(
                    effect.detail ?: proof.detail ?: "native VPN operation failed",
                ).ifBlank { "native VPN operation failed" },
            )
        }
        AndroidHostCommandEffectState.Ready,
        AndroidHostCommandEffectState.Claimed,
        AndroidHostCommandEffectState.Unknown,
        AndroidHostCommandEffectState.Cancelled,
        -> error("native Service committed result is not an executable terminal presentation")
    }
}

internal data class AndroidVpnServiceStablePostNativeObservation<T>(
    val authority: T,
    val owner: AndroidVpnServiceDurableOwnerObservation,
)

/** Brackets owner evidence with one stable Authority version so claim settlement cannot race it. */
internal fun <T, V> observeStableDurableServicePostNativeState(
    snapshotAuthority: () -> T,
    authorityVersion: (T) -> V,
    snapshotOwner: () -> AndroidVpnServiceDurableOwnerObservation,
    maxRebases: Int = DURABLE_POST_NATIVE_OBSERVATION_REBASES,
): AndroidVpnServiceStablePostNativeObservation<T> {
    require(maxRebases >= 0) { "post-native observation rebase count is invalid" }
    repeat(maxRebases + 1) {
        val before = snapshotAuthority()
        val owner = snapshotOwner()
        val after = snapshotAuthority()
        if (authorityVersion(before) == authorityVersion(after)) {
            return AndroidVpnServiceStablePostNativeObservation(after, owner)
        }
    }
    error("post-native owner observation did not stabilize with Authority")
}

internal const val DURABLE_POST_NATIVE_OBSERVATION_REBASES = 4

/** Contains an evaluation fault before it can consume the only scheduled recovery callback. */
internal fun runDurableRecoveryEvaluationFailClosed(
    evaluation: () -> Unit,
    failClosed: (Throwable) -> Unit,
): Boolean = try {
    evaluation()
    true
} catch (failure: Throwable) {
    failClosed(failure)
    false
}

/** A joined request needs another pass only after the original recovery entered standby. */
internal fun shouldRunJoinedDurableRecoveryPass(
    acknowledgement: AndroidVpnServiceDurableRecoveryTakeoverAcknowledgement,
    snapshot: AndroidVpnServiceDurableRecoverySessionSnapshot,
    expectedServiceStartGeneration: Long,
): Boolean =
    acknowledgement is AndroidVpnServiceDurableRecoveryTakeoverAcknowledgement.Covered &&
        acknowledgement.acknowledgedCount > 0 &&
        snapshot.serviceStartGeneration == expectedServiceStartGeneration &&
        snapshot.progressEstablished &&
        snapshot.continuationPhase == AndroidVpnServiceDurableRecoveryContinuationPhase.Standby

/**
 * Contains one actor continuation after it acquired an exact Running lease.
 *
 * The final exact settlement is intentional even after a normal return: successful continuations
 * must already have settled or transferred [runningLease], in which case the callback is a no-op.
 * A throwable after a transfer is diagnostic only and must never retire the same-session successor.
 */
internal fun guardDurableRecoveryRunningLease(
    runningLease: AndroidVpnServiceDurableRecoveryRunningLease,
    stage: String,
    failIfStillRunning: (
        AndroidVpnServiceDurableRecoveryRunningLease,
        Throwable,
    ) -> Boolean,
    reportContainedFailure: (Throwable) -> Unit = {},
    action: () -> Unit,
): Boolean {
    var escapedFailure: Throwable? = null
    try {
        require(stage.isNotBlank()) { "durable recovery running-lease stage must not be blank" }
        action()
    } catch (failure: Throwable) {
        escapedFailure = failure
    }

    val terminalFailure = escapedFailure ?: IllegalStateException(
        "$stage returned without settling or transferring its exact running lease",
    )
    val settled = try {
        failIfStillRunning(runningLease, terminalFailure)
    } catch (settlementFailure: Throwable) {
        if (settlementFailure !== terminalFailure) {
            terminalFailure.addSuppressed(settlementFailure)
        }
        runCatching { reportContainedFailure(terminalFailure) }
        return false
    }
    if (escapedFailure != null && !settled) {
        runCatching { reportContainedFailure(escapedFailure) }
    }
    return escapedFailure == null && !settled
}

internal data class AndroidVpnServiceDurableRecoveryPhaseResult<Synthesis, Recovery>(
    val synthesis: Synthesis,
    val recovery: Recovery,
)

/** Strict Service ordering: no ledger or execution-ready foreground exists before synthesis. */
internal class AndroidVpnServiceDurableRecoveryPhaseCoordinator<Synthesis, Attachment, Recovery>(
    private val synthesizeIdleRestore: () -> Synthesis,
    private val attachLedger: () -> Attachment,
    private val publishForeground: (Attachment) -> Unit,
    private val scanReadyAndReconcile: () -> Recovery,
    private val requireCurrentAttempt: () -> Unit = {},
) {
    fun recover(): AndroidVpnServiceDurableRecoveryPhaseResult<Synthesis, Recovery> {
        val synthesis = synthesizeIdleRestore()
        requireCurrentAttempt()
        val attachment = attachLedger()
        requireCurrentAttempt()
        publishForeground(attachment)
        // This is the final fence immediately before the Ready scan can dispatch work.
        requireCurrentAttempt()
        val recovery = scanReadyAndReconcile()
        requireCurrentAttempt()
        return AndroidVpnServiceDurableRecoveryPhaseResult(synthesis, recovery)
    }
}

internal enum class AndroidVpnServiceDurablePreAttachRuntimeObservation {
    Detached,
    RetiredCleanupPending,
    OwnedByCurrentService,
    ConcurrentOwner,
    ProcessEpochChanged,
    Missing,
}

internal sealed interface AndroidVpnServiceDurablePreAttachDecision {
    data class Complete(
        val synthesis: AndroidPlatformIdleNativeRuntimeRecoveryResult,
    ) : AndroidVpnServiceDurablePreAttachDecision

    data class Retry(val delayMs: Long) : AndroidVpnServiceDurablePreAttachDecision

    data class FailInconsistentOwner(
        val observation: AndroidVpnServiceDurablePreAttachRuntimeObservation,
    ) : AndroidVpnServiceDurablePreAttachDecision

    data class Fail(val detail: String) : AndroidVpnServiceDurablePreAttachDecision
}

/** Pure decision seam used by every Handler/transition-actor pre-attach tick. */
internal fun durableRecoveryPreAttachDecision(
    synthesis: AndroidPlatformIdleNativeRuntimeRecoveryResult,
    observation: AndroidVpnServiceDurablePreAttachRuntimeObservation,
    nowElapsedMs: Long,
    deadlineElapsedMs: Long,
    pollIntervalMs: Long,
): AndroidVpnServiceDurablePreAttachDecision {
    require(nowElapsedMs >= 0) { "durable recovery elapsed clock is negative" }
    require(deadlineElapsedMs >= 0) { "durable recovery deadline is negative" }
    require(pollIntervalMs > 0) { "durable recovery poll interval must be positive" }
    if (
        synthesis !is AndroidPlatformIdleNativeRuntimeRecoveryResult.NoOp ||
        synthesis.reason != AndroidPlatformIdleNativeRuntimeRecoveryNoOpReason.RuntimeNotDetached
    ) {
        return AndroidVpnServiceDurablePreAttachDecision.Complete(synthesis)
    }
    return when (observation) {
        AndroidVpnServiceDurablePreAttachRuntimeObservation.Detached ->
            AndroidVpnServiceDurablePreAttachDecision.Retry(0L)
        AndroidVpnServiceDurablePreAttachRuntimeObservation.RetiredCleanupPending ->
            if (nowElapsedMs >= deadlineElapsedMs) {
                AndroidVpnServiceDurablePreAttachDecision.Fail(
                    "durable recovery timed out waiting for retired native cleanup",
                )
            } else {
                AndroidVpnServiceDurablePreAttachDecision.Retry(
                    minOf(pollIntervalMs, deadlineElapsedMs - nowElapsedMs),
                )
            }
        AndroidVpnServiceDurablePreAttachRuntimeObservation.OwnedByCurrentService ->
            AndroidVpnServiceDurablePreAttachDecision.Complete(synthesis)
        AndroidVpnServiceDurablePreAttachRuntimeObservation.ConcurrentOwner,
        AndroidVpnServiceDurablePreAttachRuntimeObservation.ProcessEpochChanged,
        -> AndroidVpnServiceDurablePreAttachDecision.FailInconsistentOwner(observation)
        AndroidVpnServiceDurablePreAttachRuntimeObservation.Missing ->
            AndroidVpnServiceDurablePreAttachDecision.Fail(
                "durable recovery native proof disappeared before Service attach",
            )
    }
}

internal fun observeDurablePreAttachRuntime(
    runtime: AndroidPlatformNativeRuntimeDurableState?,
    expectedProcessEpoch: AndroidPlatformNativeRuntimeProcessEpoch,
    currentServiceIdentity: AndroidPlatformNativeRuntimeServiceIdentity? = null,
): AndroidVpnServiceDurablePreAttachRuntimeObservation {
    if (runtime == null) return AndroidVpnServiceDurablePreAttachRuntimeObservation.Missing
    if (runtime.processEpoch != expectedProcessEpoch) {
        return AndroidVpnServiceDurablePreAttachRuntimeObservation.ProcessEpochChanged
    }
    return when (runtime.lifecycle) {
        AndroidPlatformNativeRuntimeDurableLifecycle.Detached ->
            AndroidVpnServiceDurablePreAttachRuntimeObservation.Detached
        AndroidPlatformNativeRuntimeDurableLifecycle.Retired ->
            AndroidVpnServiceDurablePreAttachRuntimeObservation.RetiredCleanupPending
        AndroidPlatformNativeRuntimeDurableLifecycle.Attached,
        AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady,
        -> if (runtime.serviceIdentity == currentServiceIdentity) {
            AndroidVpnServiceDurablePreAttachRuntimeObservation.OwnedByCurrentService
        } else {
            AndroidVpnServiceDurablePreAttachRuntimeObservation.ConcurrentOwner
        }
    }
}

internal fun observeDurablePreAttachRuntimeFailClosed(
    readRuntime: () -> AndroidPlatformNativeRuntimeDurableState?,
    expectedProcessEpoch: AndroidPlatformNativeRuntimeProcessEpoch,
    currentServiceIdentity: AndroidPlatformNativeRuntimeServiceIdentity,
    failClosed: (Throwable) -> Unit,
): AndroidVpnServiceDurablePreAttachRuntimeObservation? = try {
    observeDurablePreAttachRuntime(
        runtime = readRuntime(),
        expectedProcessEpoch = expectedProcessEpoch,
        currentServiceIdentity = currentServiceIdentity,
    )
} catch (failure: Throwable) {
    failClosed(failure)
    null
}

internal data class AndroidVpnServiceDurableRetirementCompletionSnapshot(
    val ledgerRetired: Boolean,
    val ledgerSuperseded: Boolean,
    val physicalAbandonProven: Boolean,
    val checkpointStarted: Boolean,
    val checkpointConfirmed: Boolean,
    val wakeAttempted: Boolean,
    val wakeArmed: Boolean,
    val checkpointAttempts: Int,
)

/**
 * Joins the durable retirement and physical cleanup facts before publishing owner-free state.
 * The checkpoint is one-way: a later wake failure is recorded but cannot roll it back.
 */
internal class AndroidVpnServiceDurableRetirementCompletionCoordinator(
    private val confirmOwnerFreeCheckpoint: () -> Unit,
    private val armImmediateRecovery: () -> Unit,
    private val reportCheckpointFailure: (Throwable) -> Unit = {},
    private val reportWakeFailure: (Throwable) -> Unit = {},
    private val maxCheckpointAttempts: Int = 3,
) {
    init {
        require(maxCheckpointAttempts > 0) {
            "durable owner-free checkpoint attempt count must be positive"
        }
    }

    private val lock = Any()
    private var ledgerRetired = false
    private var ledgerSuperseded = false
    private var physicalAbandonProven = false
    private var checkpointStarted = false
    private var checkpointConfirmed = false
    private var wakeAttempted = false
    private var wakeArmed = false
    private var checkpointAttempts = 0
    private var lastCheckpointFailure: Throwable? = null

    fun recordLedgerRetired() = record(ledger = true)

    fun recordLedgerSuperseded() {
        synchronized(lock) {
            check(!ledgerRetired) {
                "exact durable ledger retirement cannot become superseded"
            }
            ledgerSuperseded = true
        }
    }

    fun recordPhysicalAbandonProven() = record(ledger = false)

    /** One process-owner attempt; retry timing remains owned by AndroidVpnServiceCleanupAsyncOwner. */
    fun attemptCheckpointIfReady(): AndroidVpnServiceDurableCheckpointAttempt {
        val reservation = synchronized(lock) {
            when {
                ledgerSuperseded && physicalAbandonProven ->
                    CheckpointReservation.Superseded
                checkpointConfirmed -> CheckpointReservation.AlreadyConfirmed
                (!ledgerRetired && !ledgerSuperseded) || !physicalAbandonProven ->
                    CheckpointReservation.NotReady
                checkpointStarted -> CheckpointReservation.InFlight
                checkpointAttempts >= maxCheckpointAttempts ->
                    CheckpointReservation.Exhausted(
                        checkNotNull(lastCheckpointFailure) {
                            "durable owner-free checkpoint exhausted without failure evidence"
                        },
                    )
                else -> {
                    checkpointStarted = true
                    checkpointAttempts += 1
                    CheckpointReservation.Reserved
                }
            }
        }
        when (reservation) {
            CheckpointReservation.Superseded ->
                return AndroidVpnServiceDurableCheckpointAttempt.Completed
            CheckpointReservation.AlreadyConfirmed ->
                return AndroidVpnServiceDurableCheckpointAttempt.Completed
            CheckpointReservation.NotReady ->
                return AndroidVpnServiceDurableCheckpointAttempt.RetryableFailure(
                    IllegalStateException(
                        "durable owner-free checkpoint is waiting for retirement proof",
                    ),
                )
            CheckpointReservation.InFlight ->
                return AndroidVpnServiceDurableCheckpointAttempt.RetryableFailure(
                    IllegalStateException("durable owner-free checkpoint is already in flight"),
                )
            is CheckpointReservation.Exhausted ->
                return AndroidVpnServiceDurableCheckpointAttempt.FailedPermanent(
                    reservation.failure,
                )
            CheckpointReservation.Reserved -> Unit
        }

        try {
            confirmOwnerFreeCheckpoint()
            synchronized(lock) {
                checkpointConfirmed = true
                checkpointStarted = false
                lastCheckpointFailure = null
            }
        } catch (failure: Throwable) {
            val mayRetry = synchronized(lock) {
                checkpointStarted = false
                lastCheckpointFailure = failure
                checkpointAttempts < maxCheckpointAttempts
            }
            if (mayRetry) {
                return AndroidVpnServiceDurableCheckpointAttempt.RetryableFailure(failure)
            }
            reportCheckpointFailure(failure)
            return AndroidVpnServiceDurableCheckpointAttempt.FailedPermanent(failure)
        }

        val shouldWake = synchronized(lock) {
            if (wakeAttempted) {
                false
            } else {
                wakeAttempted = true
                true
            }
        }
        if (shouldWake) {
            try {
                armImmediateRecovery()
                synchronized(lock) { wakeArmed = true }
            } catch (failure: Throwable) {
                reportWakeFailure(failure)
            }
        }
        return AndroidVpnServiceDurableCheckpointAttempt.Completed
    }

    fun retryCheckpointIfReady(): AndroidVpnServiceDurableCheckpointAttempt =
        attemptCheckpointIfReady()

    fun snapshot(): AndroidVpnServiceDurableRetirementCompletionSnapshot = synchronized(lock) {
        AndroidVpnServiceDurableRetirementCompletionSnapshot(
            ledgerRetired = ledgerRetired,
            ledgerSuperseded = ledgerSuperseded,
            physicalAbandonProven = physicalAbandonProven,
            checkpointStarted = checkpointStarted,
            checkpointConfirmed = checkpointConfirmed,
            wakeAttempted = wakeAttempted,
            wakeArmed = wakeArmed,
            checkpointAttempts = checkpointAttempts,
        )
    }

    private fun record(ledger: Boolean) {
        synchronized(lock) {
            if (ledger) {
                check(!ledgerSuperseded) {
                    "superseded durable ledger cannot publish exact retirement"
                }
                ledgerRetired = true
            } else {
                physicalAbandonProven = true
            }
        }
    }

    private sealed interface CheckpointReservation {
        data object Superseded : CheckpointReservation
        data object AlreadyConfirmed : CheckpointReservation
        data object NotReady : CheckpointReservation
        data object InFlight : CheckpointReservation
        data object Reserved : CheckpointReservation
        data class Exhausted(val failure: Throwable) : CheckpointReservation
    }
}

/** Even a resource-empty retirement must cross the native cancellation completion barrier. */
internal fun routeDurablePhysicalAbandon(
    nativeRuntimeInitialized: Boolean,
    resourceControllerInitialized: Boolean,
    abandonNativeRuntime: () -> Unit,
    abandonResourceController: () -> Unit,
    abandonWithoutInitializedOwner: () -> Unit,
) {
    when {
        nativeRuntimeInitialized -> abandonNativeRuntime()
        resourceControllerInitialized -> abandonResourceController()
        else -> abandonWithoutInitializedOwner()
    }
}

/**
 * A failed physical-abandon proof cannot return this process to reusable state.
 *
 * Resource adapters deliberately retain exact cleanup receipts on failure. Poisoning the native
 * worker here prevents a later Service generation from treating those retained receipts as an
 * owner-free process merely because framework coordinators already detached their public handles.
 */
internal fun abandonDurablePhysicalOwnerWithRestartFence(
    abandon: () -> Unit,
    markRestartRequired: (String) -> Unit,
    reportFailure: (String, Throwable) -> Unit,
) {
    try {
        abandon()
    } catch (failure: Throwable) {
        val reason = "durable physical abandon did not prove every exact resource owner released"
        runCatching { markRestartRequired(reason) }.onFailure(failure::addSuppressed)
        runCatching { reportFailure(reason, failure) }.onFailure(failure::addSuppressed)
        throw failure
    }
}

/**
 * Owns the one exact native-worker cancellation barrier established by a Service generation.
 *
 * Lifecycle cleanup is retryable, but advancing the worker cancellation generation is not: a
 * later generation would supersede the proof retained by the first attempt. Establishment is
 * therefore serialized with publication so concurrent or repeated cleanup attempts all receive
 * the same generation and only the first successful attempt invokes the worker.
 */
internal class AndroidVpnServiceExactCancellationGenerationOwner(
    private val nativeWorker: AndroidTunnelNativeDispatcher,
    private val cancelPreparingStart: () -> Unit = {},
) {
    private val lock = Any()
    @Volatile private var generation: Long? = null

    val established: Boolean get() = generation != null

    fun establish(reason: String): Long = synchronized(lock) {
        generation ?: nativeWorker.cancelOutstandingOperations(reason).also { established ->
            check(established > 0) {
                "durable Service cancellation generation was not established"
            }
            generation = established
            cancelPreparingStart()
        }
    }
}

/** Returns true only when the exact cancellation barrier and every resource are observably clear. */
internal fun completeDurablePhysicalAbandonBarrier(
    nativeWorker: AndroidTunnelNativeDispatcher,
    cancellationGeneration: Long,
    resourcesReleased: () -> Boolean,
    publishPhysicalAbandonProof: () -> Unit,
): Boolean {
    // Keep the cancellation fence closed when the first resource observation is already unsafe.
    // The post-completion observation below detects a release race after the exact fence opens.
    if (!runCatching(resourcesReleased).getOrDefault(false)) return false
    nativeWorker.completeCancellation(cancellationGeneration)
    fun safeWorkerState(): Boolean = nativeWorker.state().let { state ->
        state.acceptedOperationCount == 0 &&
            !state.operationActive &&
            !state.cancelling &&
            !state.restartRequired &&
            !state.shutdown
    }
    if (!safeWorkerState() || !runCatching(resourcesReleased).getOrDefault(false)) return false
    if (!safeWorkerState()) return false
    publishPhysicalAbandonProof()
    return true
}

/**
 * A quiescent worker with an active cancellation fence can retry cleanup in this process. Once an
 * exact barrier has opened, a failed resource recheck is an unobservable race and must poison the
 * process. A newer cancellation generation also remains fenced and must not be poisoned by the
 * superseded Service attempt.
 */
internal fun durablePhysicalAbandonFailureRequiresProcessRestart(
    workerState: AndroidTunnelNativeWorkerState,
): Boolean = workerState.restartRequired || workerState.shutdown || !workerState.cancelling

internal data class AndroidVpnServiceDurableLogicalCleanupAttempt(
    val ledgerRetirementPending: Boolean,
    val foregroundStopPending: Boolean,
    val failures: List<Throwable>,
)

internal sealed interface AndroidVpnServiceExactForegroundCleanupAttempt {
    data object Completed : AndroidVpnServiceExactForegroundCleanupAttempt

    data object AlreadyCompleted : AndroidVpnServiceExactForegroundCleanupAttempt

    data object Superseded : AndroidVpnServiceExactForegroundCleanupAttempt

    data object ClaimReleased : AndroidVpnServiceExactForegroundCleanupAttempt

    data class Failed(
        val failure: Throwable,
    ) : AndroidVpnServiceExactForegroundCleanupAttempt
}

internal sealed interface AndroidVpnServiceForegroundCleanupClaimAdmission {
    data class Claimed(
        val claim: AndroidVpnServiceForegroundCleanupClaim,
    ) : AndroidVpnServiceForegroundCleanupClaimAdmission

    data object AlreadyCompleted : AndroidVpnServiceForegroundCleanupClaimAdmission

    data object Superseded : AndroidVpnServiceForegroundCleanupClaimAdmission

    data object ClaimedByAnotherAttempt : AndroidVpnServiceForegroundCleanupClaimAdmission
}

internal data class AndroidVpnServiceForegroundCleanupClaimToken(
    val generation: Long,
    val claimID: Long,
)

/** Retained exact generation claim; only its terminal owner may release this token. */
internal class AndroidVpnServiceForegroundCleanupClaim internal constructor(
    private val tracker: AndroidVpnServiceDurableLogicalCleanupTracker,
    internal val token: AndroidVpnServiceForegroundCleanupClaimToken,
) {
    private val released = AtomicBoolean()

    val generation: Long
        get() = token.generation

    fun attempt(stopForeground: () -> Boolean): AndroidVpnServiceExactForegroundCleanupAttempt =
        tracker.attemptClaimedForegroundStop(token, stopForeground)

    fun release(): Boolean {
        if (!released.compareAndSet(false, true)) return false
        return tracker.releaseForegroundClaim(token)
    }
}

/** Tracks only durable logical cleanup which must be compensatable from `onDestroy`. */
internal class AndroidVpnServiceDurableLogicalCleanupTracker {
    private val foregroundEffectLock = ReentrantLock()
    private var ledgerGeneration = 0L
    private var ledgerCompletedGeneration = 0L
    private var ledgerClaimedGeneration: Long? = null
    private var foregroundGeneration = 0L
    private var foregroundCompletedGeneration = 0L
    private var foregroundClaimSequence = 0L
    private var foregroundClaim: AndroidVpnServiceForegroundCleanupClaimToken? = null

    @Synchronized
    fun markLedgerAttached() {
        ledgerGeneration = incrementGeneration(ledgerGeneration, "ledger cleanup")
    }

    @Synchronized
    fun hasLedgerAttachmentHistory(): Boolean = ledgerGeneration > 0

    fun markForegroundStarted(): Long = foregroundEffectLock.withLock {
        synchronized(this) { markForegroundStartedLocked() }
    }

    /** Linearizes framework foreground publication and its logical generation against exact stop. */
    fun startForegroundAndMark(startForeground: () -> Boolean): Long? =
        foregroundEffectLock.withLock {
            if (!startForeground()) null else synchronized(this) { markForegroundStartedLocked() }
        }

    @Synchronized
    fun hasForegroundStart(): Boolean = foregroundGeneration > foregroundCompletedGeneration

    /** Exact pending foreground generation frozen by asynchronous cleanup admission. */
    @Synchronized
    fun pendingForegroundGeneration(): Long? = foregroundGeneration
        .takeIf { generation -> generation > foregroundCompletedGeneration }

    /** Freezes one exact pending generation for a bounded asynchronous owner. */
    @Synchronized
    fun claimForegroundCleanup(
        expectedGeneration: Long,
    ): AndroidVpnServiceForegroundCleanupClaimAdmission {
        require(expectedGeneration > 0) { "foreground cleanup generation must be positive" }
        return when {
            expectedGeneration != foregroundGeneration ->
                AndroidVpnServiceForegroundCleanupClaimAdmission.Superseded
            expectedGeneration <= foregroundCompletedGeneration ->
                AndroidVpnServiceForegroundCleanupClaimAdmission.AlreadyCompleted
            foregroundClaim != null ->
                AndroidVpnServiceForegroundCleanupClaimAdmission.ClaimedByAnotherAttempt
            else -> {
                foregroundClaimSequence = incrementGeneration(
                    foregroundClaimSequence,
                    "foreground cleanup claim",
                )
                val token = AndroidVpnServiceForegroundCleanupClaimToken(
                    generation = expectedGeneration,
                    claimID = foregroundClaimSequence,
                )
                foregroundClaim = token
                AndroidVpnServiceForegroundCleanupClaimAdmission.Claimed(
                    AndroidVpnServiceForegroundCleanupClaim(this, token),
                )
            }
        }
    }

    /** Allows a rejected, not-yet-admitted start to consume only its provisional foreground. */
    fun attemptForegroundStop(stopForeground: () -> Boolean): Throwable? {
        val generation = pendingForegroundGeneration() ?: return null
        return when (val admission = claimForegroundCleanup(generation)) {
            is AndroidVpnServiceForegroundCleanupClaimAdmission.Claimed -> {
                try {
                    when (val attempt = admission.claim.attempt(stopForeground)) {
                        is AndroidVpnServiceExactForegroundCleanupAttempt.Failed -> attempt.failure
                        AndroidVpnServiceExactForegroundCleanupAttempt.Completed,
                        AndroidVpnServiceExactForegroundCleanupAttempt.AlreadyCompleted,
                        AndroidVpnServiceExactForegroundCleanupAttempt.Superseded,
                        AndroidVpnServiceExactForegroundCleanupAttempt.ClaimReleased,
                        -> null
                    }
                } finally {
                    admission.claim.release()
                }
            }
            AndroidVpnServiceForegroundCleanupClaimAdmission.AlreadyCompleted,
            AndroidVpnServiceForegroundCleanupClaimAdmission.Superseded,
            AndroidVpnServiceForegroundCleanupClaimAdmission.ClaimedByAnotherAttempt,
            -> null
        }
    }

    fun attempt(
        retireLedger: () -> Unit,
        stopForeground: () -> Boolean,
    ): AndroidVpnServiceDurableLogicalCleanupAttempt {
        val failures = mutableListOf<Throwable>()
        claimLedger()?.let { claim ->
            var succeeded = false
            try {
                retireLedger()
                succeeded = true
            } catch (failure: Throwable) {
                failures += failure
            } finally {
                completeLedger(claim, succeeded)
            }
        }
        pendingForegroundGeneration()?.let { generation ->
            val admission = claimForegroundCleanup(generation)
            if (admission is AndroidVpnServiceForegroundCleanupClaimAdmission.Claimed) {
                try {
                    when (val result = admission.claim.attempt(stopForeground)) {
                        is AndroidVpnServiceExactForegroundCleanupAttempt.Failed ->
                            failures += result.failure
                        AndroidVpnServiceExactForegroundCleanupAttempt.Completed,
                        AndroidVpnServiceExactForegroundCleanupAttempt.AlreadyCompleted,
                        AndroidVpnServiceExactForegroundCleanupAttempt.Superseded,
                        AndroidVpnServiceExactForegroundCleanupAttempt.ClaimReleased,
                        -> Unit
                    }
                } finally {
                    admission.claim.release()
                }
            }
        }
        val pending = pendingSnapshot()
        return AndroidVpnServiceDurableLogicalCleanupAttempt(
            ledgerRetirementPending = pending.first,
            foregroundStopPending = pending.second,
            failures = failures.toList(),
        )
    }

    @Synchronized
    private fun claimLedger(): Long? {
        if (ledgerGeneration == ledgerCompletedGeneration || ledgerClaimedGeneration != null) {
            return null
        }
        return ledgerGeneration.also { ledgerClaimedGeneration = it }
    }

    @Synchronized
    private fun completeLedger(claim: Long, succeeded: Boolean) {
        check(ledgerClaimedGeneration == claim) { "ledger cleanup claim was superseded" }
        ledgerClaimedGeneration = null
        if (succeeded && ledgerGeneration == claim) ledgerCompletedGeneration = claim
    }

    internal fun attemptClaimedForegroundStop(
        token: AndroidVpnServiceForegroundCleanupClaimToken,
        stopForeground: () -> Boolean,
    ): AndroidVpnServiceExactForegroundCleanupAttempt = foregroundEffectLock.withLock {
        val precondition = synchronized(this) {
            when {
                foregroundClaim != token -> AndroidVpnServiceExactForegroundCleanupAttempt.ClaimReleased
                foregroundGeneration != token.generation ->
                    AndroidVpnServiceExactForegroundCleanupAttempt.Superseded
                token.generation <= foregroundCompletedGeneration ->
                    AndroidVpnServiceExactForegroundCleanupAttempt.AlreadyCompleted
                else -> null
            }
        }
        if (precondition != null) return@withLock precondition

        val failure = try {
            if (stopForeground()) null else foregroundRejection()
        } catch (failure: Throwable) {
            failure
        }
        synchronized(this) {
            if (foregroundClaim != token) {
                AndroidVpnServiceExactForegroundCleanupAttempt.ClaimReleased
            } else if (failure == null) {
                foregroundClaim = null
                if (foregroundGeneration == token.generation) {
                    foregroundCompletedGeneration = token.generation
                }
                AndroidVpnServiceExactForegroundCleanupAttempt.Completed
            } else {
                AndroidVpnServiceExactForegroundCleanupAttempt.Failed(failure)
            }
        }
    }

    @Synchronized
    internal fun releaseForegroundClaim(
        token: AndroidVpnServiceForegroundCleanupClaimToken,
    ): Boolean {
        if (foregroundClaim != token) return false
        foregroundClaim = null
        return true
    }

    @Synchronized
    private fun pendingSnapshot(): Pair<Boolean, Boolean> =
        (ledgerGeneration > ledgerCompletedGeneration) to
            (foregroundGeneration > foregroundCompletedGeneration)

    private fun incrementGeneration(current: Long, name: String): Long {
        check(current < Long.MAX_VALUE) { "$name generation exhausted" }
        return current + 1
    }

    private fun foregroundRejection(): IllegalStateException =
        IllegalStateException("durable Service foreground cleanup was rejected")

    @Synchronized
    private fun markForegroundStartedLocked(): Long {
        foregroundGeneration = incrementGeneration(foregroundGeneration, "foreground cleanup")
        return foregroundGeneration
    }
}

internal fun retryDurableLogicalCleanup(
    maxAttempts: Int,
    beforeRetry: () -> Unit,
    attempt: () -> AndroidVpnServiceDurableLogicalCleanupAttempt,
): AndroidVpnServiceDurableLogicalCleanupAttempt {
    require(maxAttempts > 0) { "durable logical cleanup requires at least one attempt" }
    var latest = attempt()
    repeat(maxAttempts - 1) {
        if (!latest.ledgerRetirementPending && !latest.foregroundStopPending) return latest
        beforeRetry()
        latest = attempt()
    }
    return latest
}

internal enum class AndroidVpnServiceDurableRecoveryDecision {
    KeepActiveOwner,
    StandbyNativeObligation,
    StandbyRuntimeRebuild,
    StopOwnerFreeAuthority,
    FailClosedStandbyExpired,
}

internal data class AndroidVpnServiceDurableRecoveryPlan(
    val decision: AndroidVpnServiceDurableRecoveryDecision,
    val nextCheckDelayMs: Long? = null,
    val stopDeadlineElapsedMs: Long? = null,
) {
    init {
        val standby = decision in setOf(
            AndroidVpnServiceDurableRecoveryDecision.StandbyNativeObligation,
            AndroidVpnServiceDurableRecoveryDecision.StandbyRuntimeRebuild,
        )
        require(standby == (nextCheckDelayMs != null)) {
            "durable recovery next-check deadline differs from its standby decision"
        }
        require((standby || decision == AndroidVpnServiceDurableRecoveryDecision.FailClosedStandbyExpired) ==
            (stopDeadlineElapsedMs != null)) {
            "durable recovery stop deadline differs from its bounded decision"
        }
        nextCheckDelayMs?.let { require(it > 0) { "durable recovery check delay is invalid" } }
    }
}

/** One immutable wall/monotonic clock pair captured only when recovery enters standby. */
internal data class AndroidVpnServiceDurableRecoveryStandbyAnchor(
    val enteredUnixMs: Long,
    val enteredElapsedMs: Long,
) {
    init {
        require(enteredUnixMs > 0) { "durable recovery standby wall clock is invalid" }
        require(enteredElapsedMs >= 0) { "durable recovery standby monotonic clock is invalid" }
    }
}

/** Freezes the standby clock pair exactly once, including under competing continuations. */
internal class AndroidVpnServiceDurableRecoveryStandbyAnchorOwner(
    private val unixClock: () -> Long = System::currentTimeMillis,
    private val elapsedClock: () -> Long = SystemClock::elapsedRealtime,
) {
    private val lock = Any()

    @Volatile
    private var anchor: AndroidVpnServiceDurableRecoveryStandbyAnchor? = null

    fun freezeAtStandbyEntry(): AndroidVpnServiceDurableRecoveryStandbyAnchor {
        anchor?.let { return it }
        return synchronized(lock) {
            anchor ?: AndroidVpnServiceDurableRecoveryStandbyAnchor(
                enteredElapsedMs = elapsedClock(),
                // Sample monotonic time first. A pause between the two reads can only shorten the
                // wall-to-monotonic lease projection; it can never extend an absolute deadline.
                enteredUnixMs = unixClock(),
            ).also { anchor = it }
        }
    }

    fun requireFrozen(): AndroidVpnServiceDurableRecoveryStandbyAnchor =
        anchor ?: throw IllegalStateException("durable recovery standby clock is not frozen")
}

/**
 * Pure recovery-only Service lifetime policy.
 *
 * A stable Active Host projection is not proof that this process still owns native resources.
 * Without an observed owner it receives only a short window for the Host recovery transition to
 * durably enqueue a rebuild effect. Native work remains executable only through that outbox row.
 */
internal object AndroidVpnServiceDurableRecoveryPolicy {
    const val CHECK_INTERVAL_MS = 250L
    const val RUNTIME_REBUILD_STANDBY_MS = 2_000L
    const val READY_OBLIGATION_STANDBY_MS = 5_000L
    const val CLAIM_LEASE_GRACE_MS =
        AndroidPlatformOutboxClaimLeasePolicy.PRODUCTION_NATIVE_STANDBY_GRACE_MS
    const val MAX_NATIVE_OBLIGATION_STANDBY_MS =
        READY_OBLIGATION_STANDBY_MS +
            AndroidHostCommandEffectPolicy.MAX_LEASE_MS +
            CLAIM_LEASE_GRACE_MS

    fun plan(
        standbyStartedUnixMs: Long,
        standbyStartedElapsedMs: Long,
        nowElapsedMs: Long,
        activeOwner: Boolean,
        nativeOperationInFlight: Boolean = false,
        tunnelPhase: AndroidTunnelSessionPhase?,
        nativeObligations: List<AndroidVpnServiceDurableRecoveryNativeObligation>,
    ): AndroidVpnServiceDurableRecoveryPlan {
        require(standbyStartedUnixMs > 0) { "durable recovery standby start time is invalid" }
        require(standbyStartedElapsedMs >= 0) {
            "durable recovery standby monotonic start is invalid"
        }
        require(nowElapsedMs >= 0) { "durable recovery monotonic clock is invalid" }
        require(!(activeOwner && nativeOperationInFlight)) {
            "durable recovery cannot observe an owner and an in-flight operation together"
        }
        require(
            !nativeOperationInFlight || nativeObligations.any {
                it.state == AndroidHostCommandEffectState.Claimed
            },
        ) {
            "in-flight native operation has no claimed durable obligation"
        }
        if (activeOwner) {
            return AndroidVpnServiceDurableRecoveryPlan(
                AndroidVpnServiceDurableRecoveryDecision.KeepActiveOwner,
            )
        }

        val effectiveNow = maxOf(standbyStartedElapsedMs, nowElapsedMs)
        if (nativeObligations.isNotEmpty()) {
            val claimedDeadline = nativeObligations.asSequence()
                .filter { it.state == AndroidHostCommandEffectState.Claimed }
                .map { obligation ->
                    val leaseUntilUnixMs = requireNotNull(obligation.leaseUntilUnixMs)
                    // Preserve the absolute persisted lease horizon. A late standby entry receives
                    // only the remainder of leaseUntil + grace; neither lease nor grace restarts.
                    val stopUnixMs = saturatedAdd(leaseUntilUnixMs, CLAIM_LEASE_GRACE_MS)
                    val remainingMs = if (stopUnixMs <= standbyStartedUnixMs) {
                        0L
                    } else {
                        (stopUnixMs - standbyStartedUnixMs)
                            .coerceAtMost(MAX_NATIVE_OBLIGATION_STANDBY_MS)
                    }
                    saturatedAdd(standbyStartedElapsedMs, remainingMs)
                }
                .maxOrNull()
            val unclaimedDeadline = if (
                nativeObligations.any { it.state != AndroidHostCommandEffectState.Claimed }
            ) {
                saturatedAdd(standbyStartedElapsedMs, READY_OBLIGATION_STANDBY_MS)
            } else {
                null
            }
            val deadline = listOfNotNull(claimedDeadline, unclaimedDeadline).max()
            return boundedPlan(
                decision = AndroidVpnServiceDurableRecoveryDecision.StandbyNativeObligation,
                nowElapsedMs = effectiveNow,
                stopDeadlineElapsedMs = deadline,
            )
        }

        if (tunnelPhase == AndroidTunnelSessionPhase.Active) {
            return boundedPlan(
                decision = AndroidVpnServiceDurableRecoveryDecision.StandbyRuntimeRebuild,
                nowElapsedMs = effectiveNow,
                stopDeadlineElapsedMs = saturatedAdd(
                    standbyStartedElapsedMs,
                    RUNTIME_REBUILD_STANDBY_MS,
                ),
            )
        }

        return AndroidVpnServiceDurableRecoveryPlan(
            AndroidVpnServiceDurableRecoveryDecision.StopOwnerFreeAuthority,
        )
    }

    private fun boundedPlan(
        decision: AndroidVpnServiceDurableRecoveryDecision,
        nowElapsedMs: Long,
        stopDeadlineElapsedMs: Long,
    ): AndroidVpnServiceDurableRecoveryPlan {
        if (nowElapsedMs >= stopDeadlineElapsedMs) {
            return AndroidVpnServiceDurableRecoveryPlan(
                decision = AndroidVpnServiceDurableRecoveryDecision.FailClosedStandbyExpired,
                stopDeadlineElapsedMs = stopDeadlineElapsedMs,
            )
        }
        return AndroidVpnServiceDurableRecoveryPlan(
            decision = decision,
            nextCheckDelayMs = minOf(
                CHECK_INTERVAL_MS,
                stopDeadlineElapsedMs - nowElapsedMs,
            ),
            stopDeadlineElapsedMs = stopDeadlineElapsedMs,
        )
    }

    private fun saturatedAdd(value: Long, delta: Long): Long =
        if (value > Long.MAX_VALUE - delta) Long.MAX_VALUE else value + delta
}

internal const val DURABLE_STANDBY_EXPIRATION_REBASES = 4

/** Limits stale-version retries inside one already-expired absolute standby deadline. */
internal fun shouldRetryDurableStandbyExpirationRebase(completedRebases: Int): Boolean {
    require(completedRebases > 0) { "durable standby expiration rebase count is invalid" }
    return completedRebases <= DURABLE_STANDBY_EXPIRATION_REBASES
}

@ChecksSdkIntAtLeast(api = Build.VERSION_CODES.Q, lambda = 1)
internal fun readAndroidVpnLockdown(sdkInt: Int, readEnabled: () -> Boolean): Boolean? =
    if (sdkInt >= Build.VERSION_CODES.Q) runCatching(readEnabled).getOrNull() else null

class NetpilotVpnService : VpnService() {
    // Explicit system diagnostic only. Emit a closed list of process-level
    // counts, never the traffic JSON, profiles, targets or route names.
    override fun dump(fd: java.io.FileDescriptor, writer: java.io.PrintWriter, args: Array<out String>) {
        if (args.singleOrNull() != "routing-stats") {
            super.dump(fd, writer, args)
            return
        }
        AndroidDnsHandoffTimings.process.snapshot().forEach { (name, count) ->
            writer.println("$name=$count")
        }
        AndroidNetworkLearning.process.snapshot().forEach { (name, count) ->
            writer.println("$name=$count")
        }
        val stats = runCatching { JSONObject(Mihomo.trafficJSON()) }.getOrNull() ?: return
        for (name in listOf(
            "learningTransportTerminal", "learningTransportClosed", "learningTransportIOError",
            "learningTransportOtherError", "learningTransportPeerReset", "learningTransportPeerStopIO", "learningTransportStopAfterDown",
            "learningTransportPeerStopUnconfirmed", "learningTransportPeerStopEOF", "learningTransportPeerStopLate", "learningTransportRecovered",
            "learningTransportRacePeerStop", "learningTransportSerialPeerStop", "learningTransportNoSensor",
            "learningTransportSuppressed", "learningTransportCorrection", "learningTransportTCP",
            "learningTransportTCPSent", "learningTransportTCPRetrans", "learningTransportTCPWindow",
            "learningTransportTCPCongested", "learningTransportTCPRTTMicros", "learningTransportTCPDeviationMicros",
            "learningTransportTCPMinMicros", "learningTransportQUIC", "learningTransportQUICSent",
            "learningTransportQUICLost", "learningTransportQUICRTTMicros", "learningTransportQUICDeviationMicros",
            "learningTransportQUICMinMicros", "learningTransportIPFour", "learningTransportIPSix",
            "learningTransportInnerUDP", "learningTransportDirect", "learningTransportProxy",
            "learningTransportWifi", "learningTransportCellular", "learningTransportOther",
            "learningTransportCold", "learningTransportReused", "learningTransportConcurrent",
            "learningTransportShared", "learningTransportColdRTTMicros", "learningTransportReusedRTTMicros",
            "learningTransportConcurrentRTTMicros", "learningTransportPressure", "learningTransportEligible",
            "learningTransportAbstain", "learningTransportCommon", "learningTransportFast",
            "learningTransportSlow", "learningTransportConfirmed", "learningTransportHit",
            "learningTransportMiss", "learningTransportUnresolved", "learningTransportRaceHit",
            "learningTransportOverturned", "learningTransportReordered", "tcpTransportDeferred",
            "tcpTransportControlIdle", "tcpTransportControlPrimary", "tcpTransportControlStandby",
            "tcpTransportControlOther", "tcpTransportControlDirect", "tcpTransportControlOverlapWrites",
            "tcpTransportControlOverlapBytes", "tcpTransportControlHandoffMicros", "tcpTransportPilotIdle",
            "tcpTransportPilotPrimary", "tcpTransportPilotStandby", "tcpTransportPilotOther",
            "tcpTransportPilotDirect", "tcpTransportPilotOverlapWrites", "tcpTransportPilotOverlapBytes",
            "tcpTransportPilotHandoffMicros",
            "tcpTLSHtwoObserved", "tcpTLSHtwoFirst", "tcpTLSHtwoFirstMicros",
            "tcpTLSHtwoBlock", "tcpTLSHtwoBlockMicros", "tcpTLSHtwoPayload",
            "tcpTLSHtwoPayloadMicros", "tcpTLSHtwoLongWait", "tcpTLSHtwoLongWaitMicros",
            "tcpTLSPSKObserved", "tcpTLSPSKFirst", "tcpTLSPSKFirstMicros",
            "tcpTLSPSKBlock", "tcpTLSPSKBlockMicros", "tcpTLSPSKPayload",
            "tcpTLSPSKPayloadMicros", "tcpTLSPSKLongWait", "tcpTLSPSKLongWaitMicros",
            "tcpTLSStreamObserved", "tcpTLSStreamFirst", "tcpTLSStreamFirstMicros",
            "tcpTLSStreamBlock", "tcpTLSStreamBlockMicros", "tcpTLSStreamPayload",
            "tcpTLSStreamPayloadMicros", "tcpTLSStreamLongWait", "tcpTLSStreamLongWaitMicros",
            "tcpTLSPeerBound", "tcpTLSPeerBoundMicros", "learningTCPVisits",
            "learningColdVisits", "learningNoProofVisits", "learningRestoredVisits",
            "learningExactLookups", "learningExactHit", "learningSessionHit",
            "learningShortHit", "learningExactRanked", "learningShortRanked",
            "learningExactAdopted", "learningSessionAdopted", "learningShortAdopted",
            "learningHistoryExpired", "learningHistoryPaused", "learningTargetsAdded",
            "learningTargetsEvicted", "learningTargetsExpired", "learningTLSRaces",
            "learningTLSRepeated", "learningTCPClosed", "learningCloseFailed",
            "learningShortClosed", "learningShortEligible", "learningHistorySaved",
            "learningHistoryWithdrawn", "learningShortOneSided", "learningShortInsufficient",
            "learningShortNoProof", "learningShortPaired", "learningShortTargets",
            "learningPairedTargets", "learningFirstWithinFifty", "learningFirstWithinHundred",
            "learningFirstWithinQuarter", "learningFirstWithinHalf", "learningFirstWithinSecond",
            "learningFirstWithinThree", "learningFirstLonger", "learningExchangeWithinFifty",
            "learningExchangeWithinHundred", "learningExchangeWithinQuarter", "learningExchangeWithinHalf",
            "learningExchangeWithinSecond", "learningExchangeWithinThree", "learningExchangeLonger",
            "learningBlockWithinFifty", "learningBlockWithinHundred", "learningBlockWithinQuarter",
            "learningBlockWithinHalf", "learningBlockWithinSecond", "learningBlockWithinThree",
            "learningBlockLonger", "learningPayloadWithinFifty", "learningPayloadWithinHundred",
            "learningPayloadWithinQuarter", "learningPayloadWithinHalf", "learningPayloadWithinSecond",
            "learningPayloadWithinThree", "learningPayloadLonger", "learningShadowEligible",
            "learningShadowExact", "learningShadowSimilar", "learningShadowPaired",
            "learningShadowSibling", "learningShadowAbstain", "learningShadowAgree",
            "learningShadowDisagree", "learningShadowObserved", "learningShadowMatched",
            "learningShadowFast", "learningShadowSlow", "learningShadowFailed",
            "learningShadowStored", "learningShadowWithdrawn", "learningShadowStrengthened",
            "learningShadowWeak", "learningShadowMedium", "learningShadowStrong",
            "learningShadowBelowFloor", "learningShadowWriteBusy", "learningShadowWriteStale",
            "learningShadowWriteFailed", "learningShadowDisagreeClosed", "learningShadowDisagreeMatched",
            "learningShadowReviewQueued", "learningShadowReviewShadow", "learningShadowReviewRank",
            "learningShadowReviewOther",
            "learningShadowWriteAttempts", "learningShadowWriteCommitted", "learningShadowWriteNoop",
            "learningShadowWriteWorkerBusy", "learningShadowWriteConnectionBusy", "learningShadowWriteStateBusy",
            "learningShadowWriteBudget", "learningShadowWriteViewChanged", "learningShadowWriteBaseChanged",
            "learningShadowWriteIneligible", "learningShadowWriteMicros", "learningShadowWriteWithinOne",
            "learningShadowWriteWithinFive", "learningShadowWriteWithinTwenty", "learningShadowWriteOverTwenty",
            "learningShadowWriteRows", "learningShadowWriteDroppedRows", "learningShadowWriteVetoDropped",
            "learningShadowRecoveryQueued", "learningShadowRecoveryCommitted",
            "quietComparisons", "quietReplies", "udpReplies", "udpDirectReplies",
            "underlayChanges", "underlayHeld", "underlayResumed",
            "underlayExpired", "underlayFull", "underlayCancelled",
            "underlayRefresh", "underlayPublished", "underlayFallback",
            "dnsUdpEntries", "dnsUdpStartupRejected", "dnsUdpStartupMicros", "dnsUdpQueuedMicros",
            "dnsUdpHandoffMicros", "dnsUdpAnswerMicros", "dnsUdpWriteMicros",
            "dnsUdpStale", "dnsUdpPhysicalReady", "dnsUdpDeadlines",
            "dnsUdpReceived", "dnsUdpWritten", "dnsUdpWriteError", "dnsUdpCancelled",
            "dnsUdpInvalid", "dnsUdpHandoffFailed", "dnsUdpServerFailure",
            "dnsUdpSlowHandoff", "dnsUdpSlowAnswer", "dnsUdpSlowWrite",
            "udpFallbackReplies", "udpFallbackDirectReplies",
            "learningPrepareRejected", "learningBeforeWrite", "learningAfterWrite", "learningCompactedHealth",
            "learningWriteError", "learningDeadline", "learningCommitted", "learningBusy", "learningInvalid",
            "learningDnsOffered", "learningDnsJoined", "learningDnsSeparate",
            "learningDnsJoinFailed", "learningBlockedDNS", "learningBlockedTelemetry",
            "learningBlockedOrdinary", "learningBlockedLearning", "learningBlockedCatalog",
            "learningBlockedOther", "tcpPlainDialDirectWon", "tcpPlainDialProxyWon",
            "tcpPlainDialRaced",
            "learningCacheBusy", "learningWriterDeferred", "learningWriterQueued",
            "learningWriterAcquired", "learningWriterExpired", "learningWriterFenced",
            "scopedSelectionSlotDeclined", "learningFlowSlotMisses",
            "scopedApplied", "scopedPlanExpired", "scopedApplyExpired", "scopedDeclined", "scopedSetupWindowDeferred",
            "scopedSetupLease", "scopedSetupDNS", "scopedSetupPlan", "scopedAdmissionRefreshed",
            "scopedRenewalNotified", "scopedRenewalTimeout", "scopedRenewalCanceled",
            "learningTerminalClaimed", "learningTerminalSettled", "learningTerminalDeferred",
            "learningTerminalRecovered", "learningTerminalExpired",
            "learningTerminalCleared", "learningTerminalEvicted",
            "learningTerminalRevoked", "learningTerminalWindowElapsed",
            "learningAcceptedRows", "learningIgnoredRows", "quietIneligible",
            "quietPeerFinished", "quietCloseRejected",
            "tcpHelloIncomplete", "tcpHelloNonTLS", "tcpHelloUnsupported",
            "tcpHelloTrailing", "tcpHelloReady", "udpQUICTrial", "udpQUICOpenReplies", "udpQUICFollowups",
            "tcpHelloPrimaryIdle", "tcpHelloPrimaryCancelled", "tcpHelloPrimaryValid",
            "tcpHelloPrimaryFailed", "tcpHelloPrimaryOther",
            "tcpHelloOpening", "tcpHelloFollowup", "tcpHelloStandbyIdle", "tcpHelloStandbyCancelled",
            "tcpHelloStandbyValid", "tcpHelloStandbyFailed", "tcpHelloStandbyOther",
            "tcpHelloOverlapWrites", "tcpHelloOverlapBytes", "tcpInteractionHistory",
            "tcpSiblingDeferred",
            "tcpBackgroundObserved",
            "tcpBackgroundCoverage",
            "tcpTrialAdmitted",
            "tcpTrialDeferred",
            "tcpTrialShadow",
            "tcpTrialIndependent",
            "tcpTrialResumed",
            "udpRescueTimers",
            "udpRescueWaitMicros",
            "udpRescueEarly",
            "udpRescueSetups",
            "udpRescueSetupMicros",
            "udpRescueSetupErrors",
            "udpRescueCancelled",
            "udpRescueDeadline",
            "udpRescueGuarded",
            "udpRescueSetupFailed",
            "udpRescueReplies",
            "udpRescueReplyMicros",
            "tcpEngineConnections",
            "udpEngineConnections",
            "learningRecentQueuedBatches",
            "learningRecentQueuedMaxWaitMicros",
            "learningRecentQueuedUnconfirmed",
            "learningBatchOpened",
            "learningBatchClosed",
            "learningBatchCombined",
            "learningBatchQueued",
            "learningBatchRecovered",
            "learningBatchSplit",
            "learningBatchRotated",
            "learningBatchWaits",
            "learningBatchWaitMicros",
            "learningBatchTimeouts",
            "learningRowsOriginal",
            "learningRowsSubmitted",
            "learningRowsResubmitted",
            "learningRowsPending",
            "learningRowsConfirmed",
            "learningRowsReturned",
            "learningRowsExpired",
            "learningRowsWithdrawn",
            "learningRowsRejected",
            "learningRowsUnconfirmed",
            "learningLastQueuedId",
            "learningLastQueuedRows",
            "learningLastQueuedRetries",
            "learningLastQueuedWaits",
            "learningLastQueuedTimeouts",
            "learningLastQueuedConfirmed",
            "learningLastQueuedReturned",
            "learningLastQueuedExpired",
            "learningLastQueuedWithdrawn",
            "learningLastQueuedRejected",
            "learningLastQueuedUnconfirmed",
            "tcpBackgroundBusy",
            "tcpBackgroundEligible",
            "tcpBackgroundPaused",
            "tcpBackgroundLimited",
            "tcpBackgroundStarted",
            "tcpBackgroundDNSChecks", "tcpBackgroundDNSReady",
            "tcpBackgroundAttempts",
            "tcpBackgroundVerified",
            "tcpBackgroundBytes",
            "tcpBackgroundCanceled",
            "tcpBackgroundUnconfirmed",
            "tcpBackgroundPaired",
            "tcpBackgroundDirect",
            "tcpBackgroundProxy",
            "tcpBackgroundDeferred",
            "tcpBackgroundSupported",
            "tcpSiblingControlIdle", "tcpSiblingControlPrimary", "tcpSiblingControlStandby",
            "tcpSiblingControlOther", "tcpSiblingControlDirect", "tcpSiblingControlOverlapWrites",
            "tcpSiblingControlOverlapBytes", "tcpSiblingControlHandoffMicros", "tcpSiblingPilotIdle",
            "tcpSiblingPilotPrimary", "tcpSiblingPilotStandby", "tcpSiblingPilotOther",
            "tcpSiblingPilotDirect", "tcpSiblingPilotOverlapWrites", "tcpSiblingPilotOverlapBytes",
            "tcpSiblingPilotHandoffMicros",
            "tcpHelloRecord", "tcpHelloVersion", "tcpHelloFragment",
            "tcpHelloStructure", "tcpHelloExtension", "tcpHelloExtensionFormat",
            "tcpHelloConflict", "tcpHelloKeyShare", "tcpHelloSuite",
            "tcpHelloReadyExtended",
            "tcpHelloRecordVersion", "tcpHelloLegacyVersion", "tcpHelloOfferedVersion",
            "tcpHelloExtensionLow", "tcpHelloExtensionHigh",
            "tcpHelloReadyMultiRecord", "tcpHelloReadyFragmentLimit", "tcpHelloReadyStatusList",
            "tcpHelloPrivate", "tcpHelloEarlyData", "tcpHelloOversize",
            "tcpRelayFatalAlert", "tcpPostHelloPending", "tcpPostHelloWait", "learningPostHelloClaimed", "tcpPostHelloPreferred",
            "learningQUICRotatingClaimed", "learningQUICRecoveryClaimed", "learningPacedReplyClaimed",
            "learningCoverageClaimed", "learningReusedSlotClaimed", "learningTimeoutReviewClaimed",
            "learningRevisitQualified", "learningRevisitRanked",
            "learningQUICSamples", "learningQUICPeerChanges", "learningQUICPeerResumed", "learningQUICBindingChanges", "learningQUICCompared", "learningQUICPaired",
            "tcpDirectWonRace", "tcpProxyBeatDirect", "tcpProxyOnlyRace", "tcpKeptWithDirect", "tcpChangedWithDirect",
            "tcpNoDirectOption", "tcpDirectSelected", "tcpDirectLoopbackBlocked", "tcpDirectOtherAddressBlocked",
            "udpDirectOption", "udpNoDirectOption",
            "udpDirectSelected", "closeNoPeerEOF", "closeTransportIO", "closeUnfinishedWrite",
            "closeNonQUIC", "closeUnconfirmedStream", "closePeerReset", "closePeerNoWait", "closeProxyRefusal",
            "learningTerminalOutsideWindow",
            "quietActive", "quietDenied", "quietNoProof",
            "quietBudgetHeld", "quietTransferHeld", "quietResponseSeen", "quietShortFetch", "quietFetchOffered",
            "quietDuration", "quietOverlap", "quietFirst",
            "quietReset", "quietNoCandidate", "quietOffered",
            "quietClaimed",
            "ordinaryDeadline", "ordinaryUnconfirmed", "ordinaryWriterQueued", "ordinaryBusy", "ordinaryCommitted",
        )) {
            val count = stats.optLong(name, -1L)
            if (count >= 0L) writer.println("$name=$count")
        }
    }

    internal fun cancelStartPreparation(cursor: AndroidTunnelSessionCursor) =
        commandServerCoordinator.cancelStartPreparation(cursor)

    internal fun lockdownEnabled(): Boolean? =
        readAndroidVpnLockdown(Build.VERSION.SDK_INT) { isLockdownEnabled }

    private val processController: AndroidVpnProcessController
        get() = AndroidVpnProcessController
    private val activeService: NetpilotVpnService?
        get() = processController.activeService
    private val lanProxyController by lazy { AndroidLanProxySharing.controller(applicationContext) }
    private fun setStatus(status: AndroidVpnLifecycleStatus, message: String) {
        if (status == AndroidVpnLifecycleStatus.Failed || status == AndroidVpnLifecycleStatus.Stopped) {
            lanProxyController.onVpnStopped(this, commandServerCoordinator.currentHandle()?.lanProxySessionID)
        }
        processController.setStatus(status, message)
    }

    private fun recordEvent(message: String) {
        processController.recordEvent(message)
    }
    private val durableDispatchDiagnostics =
        AndroidVpnDurableDispatchDiagnostics(::recordEvent)

    private val durableAdmission = AndroidVpnServiceDurableAdmissionGate()
    private val instanceComposition =
        AndroidVpnServiceInstanceCompositionHandle<
            AndroidPlatformStateProcessComposition,
            AndroidVpnServiceOwnerLease,
            AndroidPlatformVpnServiceBoundCapability
            >(
            isExactBinding = AndroidPlatformVpnServiceBoundCapability::isExactBinding,
            disposeRejectedCapability =
                AndroidPlatformVpnServiceBoundCapability::shutdownCommandTaskExecutor,
        )
    private val durableWitnessSequence = AtomicLong()
    private val durableCancellationOwner =
        AndroidVpnServiceExactCancellationGenerationOwner(AndroidNetpilotTunnelNativeWorker) {
            commandServerCoordinator.currentHandle()?.cancelStart()
        }
    private val durableReplacementRetirementRequired = AtomicBoolean()
    private val durableTunOperationOwner = AtomicReference<AndroidTunnelSessionRef?>(null)
    private val revokedStopConvergenceTarget = AtomicReference<String?>(null)
    private val platformOwnershipFence = AndroidVpnServicePlatformOwnershipFence()
    private val lanProxyLifecycleLock = Any()
    private var lanProxyRetired = false
    private val alwaysOnBootWake = AndroidAlwaysOnBootWake()
    private val alwaysOnBootEnrollment = lazy {
        AndroidAlwaysOnBootEnrollmentObserver(this) {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q && activeService === this &&
                durableLifecycle.canPublishSuccess() && !platformOwnershipFence.isRevoked() &&
                durableNativeRuntimeOwner.isInitialized() && durableNativeRuntime.snapshotOwner() != null
            ) {
                isAlwaysOn
            } else {
                null
            }
        }
    }
    private val tunDevice by lazy {
        AndroidVpnTunDevice(
            service = this,
            ownerProvider = durableTunOperationOwner::get,
            logWarning = { message, error -> NetpilotLog.w(TAG, message, error) },
            logError = { message, error -> NetpilotLog.e(TAG, message, error) },
        )
    }
    private val physicalUnderlayRuntimeOwner:
        Lazy<AndroidVpnPhysicalUnderlayRuntime<android.net.Network>> = lazy {
        val connectivityManager = checkNotNull(
            getSystemService(ConnectivityManager::class.java),
        ) {
            "Android ConnectivityManager is unavailable"
        }
        AndroidVpnPhysicalUnderlayRuntime(
            serviceGeneration = {
                instanceComposition.requireOwnerLease(
                    "physical underlay requires an exact VpnService owner generation",
                ).generation
            },
            reserveTunGeneration = tunDevice::reserveTunGeneration,
            cancelTunGeneration = tunDevice::cancelTunGenerationReservation,
            establishTun = tunDevice::openWithExactUnderlay,
            tunSnapshot = tunDevice::resourceSnapshot,
            closeTunOwner = { ref -> tunDevice.closeOwnedBy(setOf(ref)) },
            registrationFactory = AndroidFrameworkPhysicalNetworkRegistrationFactory(
                manager = connectivityManager,
                logFailure = { message, error -> NetpilotLog.w(TAG, message, error) },
                readBootIdentity = { readAndroidUnderlayBootIdentity(contentResolver) },
            ),
            effects = AndroidVpnMihomoUnderlayEffects.forVpnService(
                vpnService = this,
                platformRouteReleased = { epoch ->
                    platformOwnershipFence.isRevoked() || tunDevice.resourceSnapshot().confirmsClosed(epoch.tunGeneration)
                },
            ),
            // Retrying can block on DNS publication or a callback-thread teardown barrier.
            // Share the bounded recovery worker rather than stalling the service main looper.
            retryScheduler = AndroidUnderlaySelfHealWorker,
            routingContextSink = AndroidRoutingNetworkContextAuthority,
            createSocketProtector = { routeGate, routeOwner ->
                val binder = AndroidExactSocketRouteBinder.forVpnService(routeGate, this)
                binder.protectorForOwner(routeOwner)
            },
            createSelfHeal = {
                val power = getSystemService(Context.POWER_SERVICE) as PowerManager
                AndroidUnderlaySelfHealCoordinator(
                    scheduler = AndroidUnderlaySelfHealWorker,
                    nowMs = SystemClock::elapsedRealtime,
                    captureConnectionClose = {
                        Mihomo.captureUnderlayConnectionCutoff()?.let { it::flushPoolsAndCloseStale }
                    },
                    pauseNewStarts = {
                        Mihomo.pauseUnderlayStarts()?.let { AndroidDnsHandoffTimings.process.trackSwitch(it::finish) }
                    },
                    isSessionLive = ::isUnderlaySessionLive,
                    recordEvent = ::recordEvent,
                    powerWake = AndroidPowerWakeSelfHealCoordinator(
                        elapsedRealtimeMs = SystemClock::elapsedRealtime,
                        uptimeMs = SystemClock::uptimeMillis,
                        isDeviceIdle = { Build.VERSION.SDK_INT >= Build.VERSION_CODES.M && power.isDeviceIdleMode },
                        scheduler = AndroidUnderlaySelfHealWorker,
                        captureIdleRefresh = {
                            Mihomo.captureUnderlayRecoverySession()?.let { it::refreshIdlePools }
                        },
                        isSessionLive = ::isUnderlaySessionLive,
                        recordEvent = ::recordEvent,
                    ).also { if (!power.isInteractive) it.onScreenOff() },
                )
            },
        )
    }
    private val physicalUnderlayRuntime: AndroidVpnPhysicalUnderlayRuntime<android.net.Network>
        get() = physicalUnderlayRuntimeOwner.value
    private val durableResourceControllerOwner: Lazy<AndroidPlatformVpnServiceResourceController> = lazy {
        AndroidPlatformVpnServiceResourceController(
            readArtifactAppScope = { config ->
                AndroidAppVpnScope.fromProto(
                    app.netpilot.contract.v1.AppVpnScope.parseFrom(Netpilot.extractArtifactAppVpnScope(config)),
                )
            },
            prepareAppScope = tunDevice::prepareAppScope,
            startCommandServer = { config, profileID -> commandServerCoordinator.start(config, profileID = profileID) },
            startCommandServerWithObservation = commandServerCoordinator::start,
            reloadCommandServer = commandServerCoordinator::reload,
            currentCommandServer = commandServerCoordinator::currentHandle,
            stopCommandServer = ::stopDurableCommandServer,
            startRuntimeMonitor = runtimeMonitorCoordinator::startOrReplace,
            isRuntimeMonitorCurrent = runtimeMonitorCoordinator::isCurrentActive,
            stopRuntimeMonitor = ::stopDurableRuntimeMonitor,
            claimTunOwner = tunDevice::claimOwner,
            closeTunOwner = { ref -> tunDevice.closeOwnedBy(setOf(ref)) },
            tunSnapshot = tunDevice::resourceSnapshot,
            networkMonitorState = { physicalUnderlayRuntime.snapshot() },
            awaitNetworkMonitorReady = { timeoutMs ->
                physicalUnderlayRuntime.awaitReadyForTun(timeoutMs)
            },
            abandonAll = ::abandonDurablePhysicalResources,
            beginTunOperation = durableTunOperationOwner::set,
            endTunOperation = { ref -> durableTunOperationOwner.compareAndSet(ref, null) },
            requiresTunRestart = { scope -> tunDevice.appScope != scope },
        )
    }
    private val durableResourceController: AndroidPlatformVpnServiceResourceController
        get() = durableResourceControllerOwner.value
    private val durableNativeRuntimeOwner = lazy {
        AndroidPlatformVpnServiceExactOwnerRuntime(
            resources = durableResourceController,
            operationRunner = AndroidPlatformVpnServiceSettlingNativeOperationRunner(
                dispatcher = AndroidNetpilotTunnelNativeWorker,
            ),
            witnessFactory = { nextDurableWitness("native") },
            // Lazy initialization first occurs inside durable execution, after attach/foreground
            // publication minted this exact Service-generation capability.
            serviceIdentity = requireDurableCapability().serviceIdentity,
        )
    }
    private val durableNativeRuntime: AndroidPlatformVpnServiceExactOwnerRuntime
        get() = durableNativeRuntimeOwner.value
    private val durableRecoveryHandlerOwner = lazy { Handler(Looper.getMainLooper()) }
    private val durableRetirementReplacementHandlerOwner =
        lazy { Handler(Looper.getMainLooper()) }
    private val durableRetirementProcessReplacement =
        AndroidVpnServiceRetirementProcessReplacementOwner(
            armSuccessorBaton = {
                AndroidNetpilotDurableRecoveryDeadlineWatchdog.arm(applicationContext)
            },
            schedule = { delayMs, action ->
                durableRetirementReplacementHandlerOwner.value.postDelayed(action, delayMs)
            },
            replaceCurrentProcess =
                AndroidPlatformDurableRecoveryCurrentProcessReplacement::replace,
            reportFailure = { message, failure ->
                failure?.let { NetpilotLog.e(TAG, message, it) } ?: NetpilotLog.e(TAG, message)
                recordEvent(message)
            },
        )
    private val durableServiceStartFence = AndroidVpnServiceDurableStartGenerationFence()
    private val durableRecoveryStartOwner =
        AndroidVpnServiceDurableRecoveryStartOwner(durableServiceStartFence)
    private val activeDurableRecoveryAttempt = AtomicReference<DurableRecoveryAttempt?>()
    private val durableStartIdFence = AndroidVpnServiceStartIdFence { startId ->
        stopSelfResult(startId)
    }
    private val notificationStartCoordinator = AndroidVpnServiceNotificationStartCoordinator(
        admission = durableAdmission,
        startIds = durableStartIdFence,
    )
    private val processCleanupInstance =
        AndroidNetpilotVpnServiceCleanupProcessOwner.nextServiceInstance()
    private val durableLogicalCleanup = AndroidVpnServiceDurableLogicalCleanupTracker()
    private val unadmittedForegroundCleanup =
        AndroidVpnServiceUnadmittedForegroundCleanupScheduler(
            cleanupOwner = AndroidNetpilotVpnServiceCleanupProcessOwner,
            serviceInstance = processCleanupInstance,
            logicalCleanup = durableLogicalCleanup,
            stopForeground = { frameworkHost.stopForeground() },
            terminalObserver = ::reportUnadmittedForegroundCleanupTerminal,
        )
    private val durableRetirementCompletion =
        AndroidVpnServiceDurableRetirementCompletionCoordinator(
            confirmOwnerFreeCheckpoint = {
                if (durableLogicalCleanup.hasLedgerAttachmentHistory()) {
                    val capability = requireDurableCapability()
                    val detached = capability.nativeRuntimeLedger.confirmResourcesAbandoned()
                    revokedStopConvergenceTarget.get()?.let { logicalID ->
                        AndroidRevokedVpnPermissionStopConvergenceCoordinator(
                            repository = capability.processComposition.repository,
                            proofStore = capability.nativeRuntimeProofStore,
                            processEpoch = capability.processEpoch,
                            recoveryWakeScheduler = capability.recoveryWakeScheduler,
                        ).converge(logicalID, detached)
                        revokedStopConvergenceTarget.compareAndSet(logicalID, null)
                    }
                }
            },
            armImmediateRecovery = {
                instanceComposition.capabilityOrNull()
                    ?.recoveryWakeScheduler
                    ?.armAllNativeEffects()
            },
            reportCheckpointFailure = { failure ->
                val message = "durable owner-free cleanup checkpoint failed"
                NetpilotLog.e(TAG, message, failure)
                recordEvent(message)
                AndroidNetpilotTunnelNativeWorker.markRestartRequired(message)
            },
            reportWakeFailure = { failure ->
                val message = "durable owner-free cleanup wake could not be persisted"
                NetpilotLog.e(TAG, message, failure)
                recordEvent(message)
            },
            maxCheckpointAttempts = DURABLE_OWNER_FREE_CHECKPOINT_ATTEMPTS,
        )
    private val durableLifecycle = AndroidVpnServiceDurableLifecycleCoordinator(
        cleanupOwner = AndroidNetpilotVpnServiceCleanupProcessOwner,
        cleanupKey = {
            val ownerGeneration = instanceComposition.requireOwnerLease(
                "durable Service owner lease is unavailable during retirement",
            ).generation
            val processEpoch = processCleanupInstance.processEpoch
            AndroidVpnServiceCleanupKey.DurableRetirement(
                processEpoch = processEpoch,
                serviceOwnerGeneration = ownerGeneration,
                nativeServiceIdentity = AndroidPlatformNativeRuntimeServiceIdentity(
                    processEpoch = processEpoch,
                    serviceGeneration = ownerGeneration,
                ),
            )
        },
        revokeLogicalAuthority = { reason ->
            try {
                val ledgerWasAttached = durableLogicalCleanup.hasLedgerAttachmentHistory()
                val cleanup = durableLogicalCleanup.attempt(
                    retireLedger = {
                        retireDurableLedgerAndRecordCleanup(
                            reason,
                            "durable ledger cleanup lost its attached coordinator",
                        )
                    },
                    stopForeground = { frameworkHost.stopForeground() },
                )
                if (!ledgerWasAttached) {
                    // An early admitted failure can precede Host acquisition/ledger attach. Its
                    // absent durable row is already logically owner-free.
                    durableRetirementCompletion.recordLedgerRetired()
                }
                if (cleanup.ledgerRetirementPending || cleanup.foregroundStopPending) {
                    throw durableLogicalCleanupFailure(
                        "durable Service logical cleanup remains pending",
                        cleanup.failures.ifEmpty {
                            listOf(IllegalStateException("logical cleanup made no observable progress"))
                        },
                    )
                }
            } finally {
                instanceComposition.clearPresentation()
                recordEvent(reason)
            }
        },
        poisonRuntime = { reason ->
            durableCancellationOwner.establish(reason)
            if (durableNativeRuntimeOwner.isInitialized()) {
                durableNativeRuntime.markExternalUncertainty(reason)
            }
        },
        shutdownCommandExecutor = {
            instanceComposition.capabilityOrNull()?.shutdownCommandTaskExecutor()
        },
        physicalAbandon = {
            abandonDurablePhysicalOwnerWithRestartFence(
                abandon = {
                    routeDurablePhysicalAbandon(
                        nativeRuntimeInitialized = durableNativeRuntimeOwner.isInitialized(),
                        resourceControllerInitialized = durableResourceControllerOwner.isInitialized(),
                        abandonNativeRuntime = { durableNativeRuntime.abandon() },
                        abandonResourceController = { durableResourceController.abandon() },
                        abandonWithoutInitializedOwner = ::abandonDurablePhysicalResources,
                    )
                },
                markRestartRequired = AndroidNetpilotTunnelNativeWorker::markRestartRequired,
                reportFailure = { message, failure ->
                    NetpilotLog.e(TAG, message, failure)
                    recordEvent(message)
                },
            )
        },
        confirmOwnerFreeCheckpoint = durableRetirementCompletion::attemptCheckpointIfReady,
        phaseFailureRequiresProcessRestart = { phase, _ ->
            phase == AndroidVpnServiceDurableRetirementPhase.PhysicalAbandon &&
                durablePhysicalAbandonFailureRequiresProcessRestart(
                    AndroidNetpilotTunnelNativeWorker.state(),
                )
        },
        reportFailure = { message, failure ->
            failure?.let { NetpilotLog.e(TAG, message, it) } ?: NetpilotLog.e(TAG, message)
            recordEvent(message)
        },
        terminalObserver = ::reportDurableRetirementTerminal,
    )
    private val frameworkHostOwner = lazy {
        AndroidVpnServiceFrameworkHost(
            service = this,
            notificationID = NOTIFICATION_ID,
            channelID = CHANNEL_ID,
            activityClass = MainActivity::class.java,
            createNotificationStopIntent = AndroidVpnNotificationStopIntentCodec::create,
            languageProvider = { instanceComposition.languageTagOr(DEFAULT_LANGUAGE_TAG) },
            logWarning = { message, error -> NetpilotLog.w(TAG, message, error) },
            currentStopTarget = ::currentNotificationStopTarget,
        )
    }
    private val frameworkHost: AndroidVpnServiceFrameworkHost
        get() = frameworkHostOwner.value
    private val stallHints by lazy { AndroidStallHints(this) }
    private val notificationLiveSpeed = AndroidVpnLiveSpeedThrottle()
    private val notificationTraffic = AndroidVpnSpeedSampler()
    private val notificationIdleHandler = lazy { Handler(Looper.getMainLooper()) }
    private val notificationIdleLock = Any()
    private var notificationIdleRequest: AndroidRuntimeMonitorRequest? = null
    private var notificationIdleQueued = false
    private var notificationIdleRetired = false
    private val notificationIdleRefresh = Runnable {
        val request = synchronized(notificationIdleLock) {
            notificationIdleQueued = false
            notificationIdleRequest
        } ?: return@Runnable
        offerNotificationLiveSpeed(request, AndroidVpnNotificationSpeed.Idle)
    }
    private val ownerProvider by lazy { AndroidSystemConnectionOwnerProvider(applicationContext) }
    private val probeEnvironmentProvider by lazy { AndroidRuntimeProbeEnvironmentProvider.create(applicationContext) }

    private fun resolveConnectionOwner(query: AndroidConnectionOwnerQuery): AndroidConnectionOwnerResolution =
        AndroidConnectionOwnerResolver.resolve(query, Build.VERSION.SDK_INT, provider = ownerProvider)

    private val commandServerCoordinator: AndroidCommandServerCoordinator = AndroidCommandServerCoordinator(
        setupRuntime = { NetpilotRuntime.setup(applicationContext) },
        stopReservedForStart = { cursor ->
            instanceComposition.capabilityOrNull()?.processComposition?.repository?.snapshotAuthority()
                ?.host?.lifecycleOwnership?.blockedNativeStartCursor() == cursor
        },
        // Keep the lazy receiver behind invocation. A bound member reference would evaluate
        // physicalUnderlayRuntime while Android is still constructing this unattached Service.
        startNetworkMonitor = { physicalUnderlayRuntime.start() },
        stopNetworkMonitor = { physicalUnderlayRuntime.stop() },
        createServer = {
            AndroidMihomoEngineRuntimeHandle(
                platformOwner = Any(),
                withBootstrapPlatform = { token, checkActive, prepare ->
                    // A cancellation can win before the coordinator publishes its handle.
                    check(!durableCancellationOwner.established) { "VpnService startup has been cancelled" }
                    physicalUnderlayRuntime.withBootstrapRoute(checkActive, { network, fd ->
                        android.os.ParcelFileDescriptor.fromFd(fd).use { network.bindSocket(it.fileDescriptor) }
                        true
                    }) { dns, protect ->
                        AndroidMihomoPlatformBridge.withBootstrap(token, protect, dns, Mihomo::updateSystemDNS, prepare)
                    }
                },
                attachPlatform = { token ->
                    ownerProvider.clearPackageCache()
                    AndroidMihomoPlatformBridge.attach(
                        token,
                        { fd -> physicalUnderlayRuntime.protectSocket(fd) },
                        ::resolveConnectionOwner,
                        probeEnvironmentProvider::backgroundHandshakeAllowed,
                    )
                },
                detachPlatform = AndroidMihomoPlatformBridge::detach,
                stopTun = {
                    ownerProvider.clearPackageCache()
                    Mihomo.stopTun()
                },
                openTun = { checkActive -> physicalUnderlayRuntime.openTunAndCommit(checkActive) },
                startTun = { fd ->
                    val tun = AndroidMihomoTunSpec.parameters()
                    Mihomo.startTun(
                        fd,
                        tun.stack,
                        tun.gateway,
                        tun.dnsHijack,
                        tun.mtu,
                    )
                },
                startTunWithObservation = { fd, context ->
                    // Read the applied publication under its short lock, but
                    // never hold that lock across JNI/socket protect callbacks.
                    val network = checkNotNull(AndroidRoutingNetworkContextAuthority.snapshot()) {
                        "prestack physical underlay unavailable"
                    }
                    val publication = checkNotNull(AndroidDNSAppliedContextAuthority.withCurrent(network) { it }) {
                        "prestack applied DNS publication unavailable"
                    }
                    val before = AndroidDNSCaptureStatus.decode(AndroidNativeDNSCapture.status())
                    check(before.systemDNSPublicationToken == publication && before.loadedArtifactSHA256 == context.source.artifactSHA256)
                    check(AndroidRoutingNetworkContextAuthority.snapshot() == network &&
                        AndroidDNSAppliedContextAuthority.withCurrent(network) { it } == publication)
                    val tun = AndroidMihomoTunSpec.parameters()
                    Mihomo.startTunWithObservationJSON(fd, tun.stack, tun.gateway, tun.dnsHijack, tun.mtu,
                        context.encoded(network, publication))
                    val after = AndroidDNSCaptureStatus.decode(AndroidNativeDNSCapture.status())
                    val capturedSource = checkNotNull(after.source) { "prestack original DNS source was cleared" }
                    val expectedSource = AndroidDNSCaptureSource.forOwner(context.ownerEpoch, context.source.artifactSHA256, network)
                        .copy(captureID = capturedSource.captureID)
                    check(AndroidRoutingNetworkContextAuthority.snapshot() == network &&
                        AndroidDNSAppliedContextAuthority.withCurrent(network) { it } == publication &&
                        after.systemDNSPublicationToken == publication && after.runtimeToken == before.runtimeToken &&
                        after.loadedArtifactSHA256 == context.source.artifactSHA256 && capturedSource == expectedSource) {
                        "prestack source changed during native start"
                    }
                },
                releaseTunAfterFailedStart = {
                    val owner = checkNotNull(tunDevice.resourceSnapshot().owner) {
                        "failed Mihomo start lost its established Android TUN owner"
                    }
                    check(tunDevice.closeOwnedBy(setOf(owner))) {
                        "failed Mihomo start could not close its established Android TUN"
                    }
                },
                readLanProxySessionID = Mihomo::lanProxySessionID,
                reportStartStage = { stage ->
                    val message = "Mihomo native Start stage=${stage.wireValue}"
                    NetpilotLog.i(TAG, message)
                    recordEvent(message)
                },
            )
        },
        logError = { message, error -> NetpilotLog.e(TAG, message, error) },
    )
    private val runtimeMonitorCoordinator = AndroidRuntimeMonitorCoordinator(
        monotonicMs = SystemClock::elapsedRealtime,
        createMonitor = { request, callbacks ->
            RuntimeConnectionMonitor(
                profileID = request.profileID,
                sessionRef = request.sessionRef,
                artifactOwner = request.artifactOwner,
                appliedSourceReceipt = request.appliedSourceReceipt,
                observationOwnerEpoch = request.observationOwnerEpoch,
                onConnectionFailed = callbacks.onConnectionFailed,
                probeEnvironment = probeEnvironmentProvider::snapshot,
                routePlanSnapshotCore = AndroidProductionRuntimeCorePorts,
                dnsEvidenceCore = AndroidProductionRuntimeCorePorts,
                routePlanSnapshotInstaller = AndroidMihomoRoutePlanSnapshotInstaller(),
                routeCatalogOwner = AndroidRuntimeRouteCatalogOwner,
                ordinaryObservations = AndroidOrdinaryRouteObservation,
                initialSelectorControlRevision = request.selectorControlState.revision,
                initialOverriddenSelectorGroups = request.selectorControlState.overriddenGroups,
                onStallObserved = { snapshot -> showStallHint(request, snapshot) },
                onNotificationSpeedTick = { hasActive -> sampleNotificationLiveSpeed(request, hasActive) },
                liveViewVisible = { notificationLiveSpeed.interactive && AndroidStallHints.visibleActivities.get() > 0 },
                resolveConnectionOwner = ::resolveConnectionOwner,
            )
        },
        onConnectionFailed = ::handleRuntimeMonitorDisconnected,
        logError = { message, error -> NetpilotLog.e(TAG, message, error) },
    )
    private fun isUnderlaySessionLive(): Boolean =
        activeService === this && durableAdmission.ownerActive && !platformOwnershipFence.isRevoked() &&
            durableLifecycle.canPublishSuccess() && commandServerCoordinator.active

    private var powerReceiverRegistered = false
    private val powerReceiver = object : BroadcastReceiver() {
        override fun onReceive(context: Context, intent: Intent) {
            when (intent.action) {
                Intent.ACTION_SCREEN_OFF -> setNotificationDisplayActive(false)
                Intent.ACTION_SCREEN_ON -> setNotificationDisplayActive(true)
            }
            if (!physicalUnderlayRuntimeOwner.isInitialized()) return
            val wake = physicalUnderlayRuntime.powerWakeCoordinator() ?: return
            when (intent.action) {
                PowerManager.ACTION_DEVICE_IDLE_MODE_CHANGED -> if (!wake.onDeviceIdleModeChanged()) return
                Intent.ACTION_SCREEN_OFF -> return wake.onScreenOff()
                Intent.ACTION_SCREEN_ON -> wake.onScreenOn()
                Intent.ACTION_USER_PRESENT -> wake.onUserPresent()
                else -> return
            }
            physicalUnderlayRuntime.requestWakeRecovery(wake)
        }
    }

    override fun onCreate() {
        super.onCreate()
        registerInternalReceiver(powerReceiver, IntentFilter().apply {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.M) addAction(PowerManager.ACTION_DEVICE_IDLE_MODE_CHANGED)
            addAction(Intent.ACTION_SCREEN_OFF)
            addAction(Intent.ACTION_SCREEN_ON)
            addAction(Intent.ACTION_USER_PRESENT)
        })
        powerReceiverRegistered = true
        if (getSystemService(PowerManager::class.java)?.isInteractive == false) {
            setNotificationDisplayActive(false)
        }
        val dispatched = AndroidNetpilotTunnelTransitions.dispatch(
            name = "service-created",
            onAcceptedFailure = { terminal ->
                val detail = "tunnel transition failed service creation: ${terminal.kind.name}"
                setStatus(AndroidVpnLifecycleStatus.Failed, detail)
                recordEvent(detail)
                stopSelf()
            },
        ) {
            val replacement = processController.replaceService(
                service = this,
                revokePrevious = { previous ->
                    fenceVpnServiceOwnerReplacementWithRestartGuard(
                        revokePrevious = previous::fenceDurableOwnershipForReplacement,
                        markRestartRequired = AndroidNetpilotTunnelNativeWorker::markRestartRequired,
                        reportFailure = { reason, failure ->
                            previous.recordEvent(reason)
                            NetpilotLog.e(TAG, reason, failure)
                        },
                    )
                },
                prepareOwnerLease = instanceComposition::installOwnerLease,
            )
            replacement.cleanupRetired { previous ->
                previous.cleanupReplacedServiceOnActor()
            }
            recordEvent("service created")
            NetpilotLog.d(TAG, "service created")
        }
        if (!dispatched) {
            setStatus(
                AndroidVpnLifecycleStatus.Failed,
                "tunnel transition actor rejected service creation",
            )
            stopSelf()
        }
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int =
        durableStartIdFence.withObservedFrameworkStart(startId) ingress@{
        val validatedStart = try {
            validatePostUnlockWake(androidVpnServiceFrameworkStartEnvelope(intent))
        } catch (failure: Throwable) {
            val preservedDurableOwner =
                rejectMalformedServiceStartBeforeForeground(startId, failure)
            // The rejected wire payload never crosses this boundary. Only the independently
            // observed fact that an earlier durable foreground owner survived selects restart
            // semantics for the Service as a whole.
            return@ingress AndroidVpnServiceStartReturnModeInterception.select(
                androidVpnServiceStartReturnMode(
                    AndroidVpnServiceStartReturnEvidence.RejectedBeforeValidation(
                        preservedDurableOwner,
                    ),
                ),
            ).frameworkStartResult()
        }
        withAndroidVpnFrameworkForegroundAcknowledged(
            validatedStart = validatedStart,
            acknowledge = { acknowledgeFrameworkForegroundStart(startId) },
            onAcknowledgementFailure = { acknowledgement ->
                AndroidVpnServiceStartReturnModeInterception.select(
                    androidVpnServiceStartReturnMode(
                        AndroidVpnServiceStartReturnEvidence.ForegroundAcknowledgementFailed(
                            acknowledgement.preservedDurableOwner,
                        ),
                    ),
                ).frameworkStartResult()
            },
            afterAcknowledgement = { envelope ->
                val verifiedStartKind = when (envelope) {
                    is AndroidPlatformNativeServiceValidatedStartEnvelope.DurableDispatch ->
                        AndroidVpnServiceVerifiedFrameworkStart.Kind.DurableDispatch
                    is AndroidPlatformNativeServiceValidatedStartEnvelope.DurableRecovery ->
                        AndroidVpnServiceVerifiedFrameworkStart.Kind.DurableRecovery
                    AndroidPlatformNativeServiceValidatedStartEnvelope.FrameworkStickyRecovery ->
                        AndroidVpnServiceVerifiedFrameworkStart.Kind.StickyRecovery
                    is AndroidPlatformNativeServiceValidatedStartEnvelope.NotificationStop ->
                        AndroidVpnServiceVerifiedFrameworkStart.Kind.NotificationStop
                }
                val verifiedFrameworkStart =
                    AndroidVpnServiceVerifiedFrameworkStartEvidence.record(
                        processID = android.os.Process.myPid(),
                        startID = startId,
                        frameworkFlags = flags,
                        kind = verifiedStartKind,
                        recordedUnixMs = System.currentTimeMillis(),
                        recordedElapsedRealtimeMs = SystemClock.elapsedRealtime(),
                    )
                NetpilotLog.audit(
                    TAG,
                    "netpilot_verified_service_start schema=1 " +
                        "pid=${verifiedFrameworkStart.processID} " +
                        "start_id=${verifiedFrameworkStart.startID} " +
                        "flags=${verifiedFrameworkStart.frameworkFlags} " +
                        "redelivered=${verifiedFrameworkStart.redelivered} " +
                        "retry=${verifiedFrameworkStart.retry} " +
                        "kind=${verifiedFrameworkStart.kind.wireValue} " +
                        "ordinal=${verifiedFrameworkStart.ordinal} " +
                        "recorded_unix_ms=${verifiedFrameworkStart.recordedUnixMs}",
                )
                val notificationStart = when (envelope) {
                    is AndroidPlatformNativeServiceValidatedStartEnvelope.NotificationStop ->
                        durableStartIdFence.admitNotificationStart(startId)
                    is AndroidPlatformNativeServiceValidatedStartEnvelope.DurableDispatch,
                    is AndroidPlatformNativeServiceValidatedStartEnvelope.DurableRecovery,
                    AndroidPlatformNativeServiceValidatedStartEnvelope.FrameworkStickyRecovery,
                    -> {
                        durableStartIdFence.admitValidatedStart(startId)
                        null
                    }
                }
                val kind = when (envelope) {
                    is AndroidPlatformNativeServiceValidatedStartEnvelope.DurableDispatch ->
                        "durable-dispatch"
                    is AndroidPlatformNativeServiceValidatedStartEnvelope.DurableRecovery ->
                        "durable-recovery"
                    AndroidPlatformNativeServiceValidatedStartEnvelope.FrameworkStickyRecovery ->
                        "sticky-recovery"
                    is AndroidPlatformNativeServiceValidatedStartEnvelope.NotificationStop ->
                        "notification-stop"
                }
                NetpilotLog.d(TAG, "onStartCommand kind=$kind startId=$startId")
                recordEvent("onStartCommand kind=$kind startId=$startId")
                val command = DurableServiceStartCommand(startId, envelope, notificationStart, verifiedFrameworkStart)
                if (!enqueueDurableServiceStart(command)) {
                    recordEvent("transition actor rejected durable Service startId=$startId")
                    rejectDurableServiceStartBeforeActor(command)
                }
                AndroidVpnServiceStartReturnModeInterception.select(
                    androidVpnServiceStartReturnMode(
                        AndroidVpnServiceStartReturnEvidence.ForegroundAcknowledged(envelope),
                    ),
                ).frameworkStartResult()
            },
        )
    }

    private fun validatePostUnlockWake(
        envelope: AndroidPlatformNativeServiceValidatedStartEnvelope,
    ): AndroidPlatformNativeServiceValidatedStartEnvelope {
        if (envelope is AndroidPlatformNativeServiceValidatedStartEnvelope.DurableRecovery) {
            when (envelope.alwaysOnStartSource) {
                AndroidFrameworkAlwaysOnStartSource.PostUnlockFallback -> {
                    if (!alwaysOnBootWake.consume() || !hasCurrentAndroidAlwaysOnMode()) {
                        auditAndroidAlwaysOnBoot("service_rejected")
                        throw AndroidPlatformNativeServiceDispatchException("post-unlock recovery lost Android VPN authority")
                    }
                    auditAndroidAlwaysOnBoot("service_admitted")
                }
                AndroidFrameworkAlwaysOnStartSource.SystemVpnService -> auditAndroidAlwaysOnBoot("framework_action_received")
                null -> Unit
            }
        }
        return envelope
    }

    private fun AndroidVpnServiceStartReturnMode.frameworkStartResult(): Int = when (this) {
        AndroidVpnServiceStartReturnMode.NotSticky -> START_NOT_STICKY
        AndroidVpnServiceStartReturnMode.Sticky -> START_STICKY
    }

    private data class DurableServiceStartCommand(
        val startId: Int,
        val envelope: AndroidPlatformNativeServiceValidatedStartEnvelope,
        val notificationStart: AndroidVpnServiceNotificationStartToken?,
        val verifiedFrameworkStart: AndroidVpnServiceVerifiedFrameworkStart,
    ) {
        init {
            require(startId > 0) { "Service start ID must be positive" }
            require(
                (envelope is AndroidPlatformNativeServiceValidatedStartEnvelope.NotificationStop) ==
                    (notificationStart != null),
            ) { "notification Service start token does not match its validated envelope" }
            notificationStart?.let { token ->
                require(token.startId == startId) {
                    "notification Service start token changed its framework start ID"
                }
            }
        }
    }

    /** Complete validation failed before this start acquired foreground or durable authority. */
    private fun rejectMalformedServiceStartBeforeForeground(
        startId: Int,
        failure: Throwable,
    ): Boolean {
        val detail = AndroidRuntimeApplyOutcome.sanitizeError(
            failure.message ?: failure.javaClass.simpleName,
        ).ifBlank { "durable Service Intent is invalid" }
        NetpilotLog.e(TAG, "durable Service Intent rejected before foreground", failure)
        val preservedDurableOwner = durableAdmission.withOpen {
            durableLogicalCleanup.hasForegroundStart()
        } == true
        if (preservedDurableOwner) {
            // This malformed callback acquired neither foreground nor Authority. It must not use a
            // newer start ID to dismantle an earlier valid start owned by the same Service instance.
            recordEvent("malformed durable Service start ignored without disturbing valid owner: $detail")
            return true
        }
        if (durableStartIdFence.stopUnvalidatedIfLatest(startId)) {
            recordEvent("durable Service Intent rejected before foreground: $detail")
        } else {
            recordEvent("stale malformed durable Service start ignored for startId=$startId")
        }
        return false
    }

    /** FGS-acknowledged starts cross to the serialized owner lane without waiting on it. */
    private fun enqueueDurableServiceStart(command: DurableServiceStartCommand): Boolean =
        AndroidNetpilotTunnelTransitions.dispatch(
            name = "durable-service-start-${command.startId}",
            onAcceptedFailure = { terminal ->
                failAcceptedDurableServiceStart(command, terminal.asFailure())
            },
        ) {
            try {
                handleDurableServiceStartOnActor(command)
            } catch (failure: Throwable) {
                failAcceptedDurableServiceStart(command, failure)
            }
        }

    private fun rejectDurableServiceStartBeforeActor(command: DurableServiceStartCommand) {
        val notificationStart = command.notificationStart
        if (notificationStart == null) {
            stopRejectedServiceStart(command.startId)
            return
        }
        val settlement = notificationStartCoordinator.rejectBeforeAdmission(notificationStart) {
            finalizeTransientNotificationStop(command.startId)
        }
        check(settlement != AndroidVpnServiceNotificationStartSettlement.NotProvisional) {
            "rejected notification Stop lost its provisional start"
        }
        applyNotificationStartSettlement(command.startId, settlement)
    }

    private fun failAcceptedDurableServiceStart(
        command: DurableServiceStartCommand,
        failure: Throwable,
    ) {
        if (command.notificationStart != null) {
            failAcceptedNotificationStopStart(command, failure)
            return
        }
        if (durableAdmission.admitted) {
            failDurableIntent(
                command.startId,
                "durable Service actor start failed",
                failure,
            )
        } else {
            NetpilotLog.e(TAG, "unadmitted durable Service actor start failed", failure)
            recordEvent("unadmitted durable Service actor start failed")
            stopRejectedServiceStart(command.startId)
        }
    }

    private fun failAcceptedNotificationStopStart(
        command: DurableServiceStartCommand,
        failure: Throwable,
    ) {
        val notificationStart = requireNotNull(command.notificationStart)
        val settlement = notificationStartCoordinator.fail(
            startID = command.startId,
            token = notificationStart,
            finalizeOwnerFree = { finalizeTransientNotificationStop(command.startId) },
        )
        if (settlement == AndroidVpnServiceNotificationStartSettlement.NotProvisional) {
            failDurableIntent(
                command.startId,
                "promoted notification Stop Service actor start failed",
                failure,
            )
            return
        }
        NetpilotLog.e(TAG, "notification Stop Service actor start failed", failure)
        recordEvent("notification Stop Service actor start failed startId=${command.startId}")
        applyNotificationStartSettlement(command.startId, settlement)
    }

    private fun rejectAdmittedServiceStart(
        command: DurableServiceStartCommand,
        admission: AndroidVpnServiceDurableAdmissionLease? = null,
    ) {
        val notificationStart = command.notificationStart
        if (notificationStart == null) {
            stopRejectedServiceStart(command.startId)
            return
        }
        val settlement = if (admission == null) {
            notificationStartCoordinator.rejectBeforeAdmission(notificationStart) {
                finalizeTransientNotificationStop(command.startId)
            }
        } else {
            notificationStartCoordinator.complete(
                lease = admission,
                token = notificationStart,
                finalizeOwnerFree = { finalizeTransientNotificationStop(command.startId) },
            )
        }
        check(
            settlement != null &&
                settlement != AndroidVpnServiceNotificationStartSettlement.NotProvisional,
        ) { "rejected notification Stop lost its exact provisional state" }
        applyNotificationStartSettlement(command.startId, settlement)
    }

    private fun finishTerminalNotificationStop(
        command: DurableServiceStartCommand,
        admission: AndroidVpnServiceDurableAdmissionLease,
        result: AndroidVpnNotificationStopResult,
    ) {
        check(
            result !is AndroidVpnNotificationStopResult.Staged &&
                result !is AndroidVpnNotificationStopResult.DurableWakeDeferred &&
                result !is AndroidVpnNotificationStopResult.Committed,
        ) { "nonterminal notification Stop result escaped terminal cleanup" }
        val notificationStart = requireNotNull(command.notificationStart)
        val settlement = notificationStartCoordinator.complete(
            lease = admission,
            token = notificationStart,
            finalizeOwnerFree = { finalizeTransientNotificationStop(command.startId) },
        )
        check(
            settlement != null &&
                settlement != AndroidVpnServiceNotificationStartSettlement.NotProvisional,
        ) { "terminal notification Stop lost its exact provisional state" }
        applyNotificationStartSettlement(command.startId, settlement)
    }

    private fun AndroidPlatformNativeServiceValidatedStartEnvelope.durableStartSource():
        AndroidVpnServiceDurableStartSource = when (this) {
        is AndroidPlatformNativeServiceValidatedStartEnvelope.DurableDispatch ->
            AndroidVpnServiceDurableStartSource.DurableDispatch
        is AndroidPlatformNativeServiceValidatedStartEnvelope.DurableRecovery ->
            AndroidVpnServiceDurableStartSource.DurableRecovery
        AndroidPlatformNativeServiceValidatedStartEnvelope.FrameworkStickyRecovery ->
            AndroidVpnServiceDurableStartSource.DurableRecovery
        is AndroidPlatformNativeServiceValidatedStartEnvelope.NotificationStop ->
            AndroidVpnServiceDurableStartSource.NotificationStop
    }

    private fun handleDurableServiceStartOnActor(command: DurableServiceStartCommand) {
        val ownerLease = instanceComposition.ownerLeaseOrNull() ?: run {
            recordEvent("durable Service owner lease is unavailable before Authority admission")
            rejectAdmittedServiceStart(command)
            return
        }
        val admission = notificationStartCoordinator.admitServiceStart(
            isCurrentService = activeService === this,
            startID = command.startId,
            source = command.envelope.durableStartSource(),
        )
        if (admission == null) {
            recordEvent("stale durable VPN service command rejected")
            (command.envelope as? AndroidPlatformNativeServiceValidatedStartEnvelope.NotificationStop)
                ?.let { notification ->
                    reportNotificationStopOutcome(
                        request = notificationStopServiceRequest(
                            command = command,
                            target = notification.target,
                            ownerLease = ownerLease,
                        ),
                        result = AndroidVpnNotificationStopResult.Cancelled,
                    )
                }
            rejectAdmittedServiceStart(command)
            return
        }
        if (!durableLifecycle.canPublishSuccess()) {
            (command.envelope as? AndroidPlatformNativeServiceValidatedStartEnvelope.NotificationStop)
                ?.let { notification ->
                    reportNotificationStopOutcome(
                        request = notificationStopServiceRequest(
                            command = command,
                            target = notification.target,
                            ownerLease = ownerLease,
                        ),
                        result = AndroidVpnNotificationStopResult.Cancelled,
                    )
                }
            rejectAdmittedServiceStart(command, admission)
            return
        }
        when (val envelope = command.envelope) {
            is AndroidPlatformNativeServiceValidatedStartEnvelope.DurableDispatch -> {
                supersedeDurableRecoveryForDispatch()
                handleDurableDispatchOnActor(
                    envelope.ticket,
                    ownerLease,
                    command.startId,
                )
            }
            is AndroidPlatformNativeServiceValidatedStartEnvelope.DurableRecovery -> {
                val start = command.verifiedFrameworkStart
                val alwaysOnRequest = envelope.alwaysOnStartSource
                    ?.takeUnless { start.redelivered || start.retry }
                    ?.let { AndroidFrameworkAlwaysOnRequest(it, start.recordedElapsedRealtimeMs) }
                when (val admission = durableRecoveryStartOwner.admitOrJoin(
                    command.startId,
                    envelope.takeoverRequestGeneration,
                )) {
                    is AndroidVpnServiceDurableRecoveryStartAdmission.Started ->
                        handleDurableRecoveryOnActor(admission.session, ownerLease, alwaysOnRequest)
                    is AndroidVpnServiceDurableRecoveryStartAdmission.Joined ->
                        joinDurableRecoveryOnActor(admission.session, alwaysOnRequest)
                }
            }
            AndroidPlatformNativeServiceValidatedStartEnvelope.FrameworkStickyRecovery -> {
                when (val admission = durableRecoveryStartOwner.admitOrJoin(command.startId)) {
                    is AndroidVpnServiceDurableRecoveryStartAdmission.Started ->
                        handleDurableRecoveryOnActor(admission.session, ownerLease)
                    is AndroidVpnServiceDurableRecoveryStartAdmission.Joined ->
                        joinDurableRecoveryOnActor(admission.session)
                }
            }
            is AndroidPlatformNativeServiceValidatedStartEnvelope.NotificationStop ->
                handleNotificationStopOnActor(
                    command = command,
                    target = envelope.target,
                    ownerLease = ownerLease,
                    admission = admission,
                )
        }
    }

    /**
     * FGS-owned notification Stop entry. The immutable locator grants no execution authority: the
     * coordinator re-reads SQLite Authority and stages only an exact/current-or-pure-Restore Stop.
     */
    private fun handleNotificationStopOnActor(
        command: DurableServiceStartCommand,
        target: AndroidVpnNotificationStopTarget,
        ownerLease: AndroidVpnServiceOwnerLease,
        admission: AndroidVpnServiceDurableAdmissionLease,
    ) {
        check(admission.source == AndroidVpnServiceDurableStartSource.NotificationStop) {
            "notification Stop Service flow received a non-notification admission"
        }
        val notificationStart = requireNotNull(command.notificationStart)
        val request = notificationStopServiceRequest(command, target, ownerLease)
        var execution:
            AndroidVpnNotificationStopServiceExecution<AndroidPlatformStateProcessComposition>? =
            null
        val lifecycleActive = durableLifecycle.runIfActive {
            execution = AndroidVpnNotificationStopServiceActorFlow(
                acquireComposition = {
                    AndroidNetpilotPlatformStateProcessRuntime.acquire(this)
                },
                stageStop = { composition, exactTarget, permit ->
                    AndroidVpnNotificationStopCoordinator(
                        authority = AndroidVpnNotificationStopAuthoritySource {
                            composition.repository.snapshotAuthority()
                                .notificationStopAuthority()
                        },
                        mutations = AndroidRepositoryControlV1PlatformHostMutationOperations(
                            repository = composition.repository,
                            outboxScheduler = composition.outboxScheduler,
                        ),
                    ).stopTarget(exactTarget, permit)
                },
                elapsedMs = SystemClock::elapsedRealtime,
                reportOutcome = { exactRequest, result, recordedElapsedMs ->
                    reportNotificationStopOutcome(
                        request = exactRequest,
                        result = result,
                        elapsedMs = recordedElapsedMs,
                    )
                },
            ).execute(request)
        }
        if (!lifecycleActive) {
            reportNotificationStopOutcome(
                request = request,
                result = AndroidVpnNotificationStopResult.Cancelled,
            )
            finishTerminalNotificationStop(
                command = command,
                admission = admission,
                result = AndroidVpnNotificationStopResult.Cancelled,
            )
            return
        }

        val result = checkNotNull(execution) {
            "active notification Stop Service flow omitted its result"
        }.result
        recordNotificationStopResult(result, request)
        when (result) {
            is AndroidVpnNotificationStopResult.Staged,
            is AndroidVpnNotificationStopResult.DurableWakeDeferred,
            -> {
                check(notificationStartCoordinator.promote(admission, notificationStart)) {
                    "notification Stop durable promotion was rejected"
                }
                recordEvent(
                    "notification Stop retained foreground Service for durable execution " +
                        "startId=${command.startId}",
                )
            }
            is AndroidVpnNotificationStopResult.Committed -> {
                val settlement = notificationStartCoordinator.commit(
                    lease = admission,
                    token = notificationStart,
                    finalizeOwnerFree = {
                        finalizeCommittedNotificationStop(command.startId)
                    },
                )
                check(
                    settlement != null &&
                        settlement !=
                        AndroidVpnServiceNotificationStartSettlement.NotProvisional &&
                        settlement !=
                        AndroidVpnServiceNotificationStartSettlement.PreservedDurableOwner,
                ) { "committed notification Stop lost owner-free finalization authority" }
                if (
                    settlement ==
                    AndroidVpnServiceNotificationStartSettlement.ConsumedByNewerStart
                ) {
                    recordEvent(
                        "committed notification Stop yielded to newer startId=${command.startId}",
                    )
                } else if (
                    settlement ==
                    AndroidVpnServiceNotificationStartSettlement.DeferredUntilNextFrameworkStart
                ) {
                    recordEvent(
                        "committed notification Stop deferred cleanup until the next " +
                            "framework startId=${command.startId}",
                    )
                }
            }
            AndroidVpnNotificationStopResult.NoActiveTunnel,
            AndroidVpnNotificationStopResult.Superseded,
            AndroidVpnNotificationStopResult.Cancelled,
            is AndroidVpnNotificationStopResult.Failed,
            -> finishTerminalNotificationStop(
                command = command,
                admission = admission,
                result = result,
            )
        }
    }

    private fun applyNotificationStartSettlement(
        startId: Int,
        settlement: AndroidVpnServiceNotificationStartSettlement,
    ) {
        when (settlement) {
            AndroidVpnServiceNotificationStartSettlement.PreservedDurableOwner ->
                restoreNotificationStopExistingOwnerPresentation(startId)
            AndroidVpnServiceNotificationStartSettlement.ConsumedByNewerStart ->
                recordEvent(
                    "notification Stop yielded transient cleanup to a newer start " +
                        "startId=$startId",
                )
            AndroidVpnServiceNotificationStartSettlement.DeferredUntilNextFrameworkStart ->
                recordEvent(
                    "notification Stop deferred transient cleanup until the next framework " +
                        "startId=$startId",
                )
            AndroidVpnServiceNotificationStartSettlement.StoppedTransientOwner ->
                recordEvent("notification Stop stopped transient Service startId=$startId")
            AndroidVpnServiceNotificationStartSettlement.FinalizedDeferredDurableOwner ->
                recordEvent(
                    "notification Stop resumed deferred durable owner finalization " +
                        "startId=$startId",
                )
            AndroidVpnServiceNotificationStartSettlement.NotProvisional ->
                error("notification Stop settlement lost its exact provisional token")
        }
    }

    private fun notificationStopServiceRequest(
        command: DurableServiceStartCommand,
        target: AndroidVpnNotificationStopTarget,
        ownerLease: AndroidVpnServiceOwnerLease,
    ): AndroidVpnNotificationStopServiceRequest =
        AndroidVpnNotificationStopServiceRequest(
            target = target,
            serviceStartID = command.startId,
            serviceOwnerGeneration = ownerLease.generation,
        )

    private fun reportNotificationStopOutcome(
        request: AndroidVpnNotificationStopServiceRequest,
        result: AndroidVpnNotificationStopResult,
        elapsedMs: Long = SystemClock.elapsedRealtime(),
    ) {
        AndroidVpnNotificationStopDiagnostics.outcome(
            target = request.target,
            result = result,
            serviceStartID = request.serviceStartID,
            serviceOwnerGeneration = request.serviceOwnerGeneration,
            elapsedMs = elapsedMs,
        )
    }

    private fun recordNotificationStopResult(
        result: AndroidVpnNotificationStopResult,
        request: AndroidVpnNotificationStopServiceRequest,
    ) {
        val detail = when (result) {
            is AndroidVpnNotificationStopResult.Staged ->
                "staged logicalID=${result.logicalID}"
            is AndroidVpnNotificationStopResult.Committed ->
                "committed logicalID=${result.logicalID}"
            is AndroidVpnNotificationStopResult.DurableWakeDeferred ->
                "durable-wake-deferred logicalID=${result.logicalID}"
            AndroidVpnNotificationStopResult.NoActiveTunnel -> "no-active-tunnel"
            AndroidVpnNotificationStopResult.Superseded -> "superseded"
            AndroidVpnNotificationStopResult.Cancelled -> "cancelled"
            is AndroidVpnNotificationStopResult.Failed -> "failed detail=${result.detail}"
        }
        val message = "notification Stop Service outcome=$detail " +
            "startId=${request.serviceStartID} owner=${request.serviceOwnerGeneration}"
        when (result) {
            is AndroidVpnNotificationStopResult.Failed -> {
                NetpilotLog.e(TAG, message, result.failure)
                recordEvent(message)
                if (result.failure.isAndroidManagedStopRejection()) {
                    Handler(Looper.getMainLooper()).post {
                        Toast.makeText(applicationContext, R.string.vpn_android_always_on_stop, Toast.LENGTH_LONG)
                            .show()
                    }
                }
            }
            is AndroidVpnNotificationStopResult.DurableWakeDeferred -> {
                NetpilotLog.w(TAG, message)
                recordEvent(message)
            }
            else -> {
                NetpilotLog.i(TAG, message)
                recordEvent(message)
            }
        }
    }

    private fun finalizeCommittedNotificationStop(
        startId: Int,
    ) {
        val detail = "notification Stop committed without remaining durable native work"
        recordEvent("$detail startId=$startId")
        retireDurableRuntime(detail)
    }

    /** Replace a provisional acknowledgement only when an exact durable presentation exists. */
    private fun restoreNotificationStopExistingOwnerPresentation(
        startId: Int,
    ) {
        runCatching {
            val capability = instanceComposition.capabilityOrNull()
            if (
                capability != null &&
                instanceComposition.presentationFor(capability).foregroundReady
            ) {
                refreshDurableRunningNotification(capability)
                recordEvent(
                    "notification Stop restored existing durable presentation startId=$startId",
                )
            } else {
                recordEvent(
                    "notification Stop preserved existing durable owner startId=$startId",
                )
            }
        }.onFailure { failure ->
            NetpilotLog.e(
                TAG,
                "notification Stop could not restore the existing presentation",
                failure,
            )
            recordEvent(
                "notification Stop preserved owner but presentation refresh failed startId=$startId",
            )
        }
    }

    private fun finalizeTransientNotificationStop(
        startId: Int,
    ) {
        instanceComposition.clearPresentation()
        scheduleUnadmittedForegroundCleanup(
            "terminal notification Stop startId=$startId foreground cleanup",
        )
    }

    /**
     * Strict actor-owned durable entry point. The prevalidated ticket is only an Authority lookup
     * capability; this method never reads or writes the legacy tunnel-session repository.
     */
    private fun handleDurableDispatchOnActor(
        ticket: AndroidPlatformNativeServiceDispatchTicket,
        ownerLease: AndroidVpnServiceOwnerLease,
        startId: Int,
    ) {
        durableDispatchDiagnostics.stage(AndroidVpnDurableDispatchStage.ActorEntered)
        val capability = requireDurableServiceAuthority(startId) ?: return
        val operationLease = durableLifecycle.acquireOperationLease()
        if (operationLease == null) {
            recordEvent("retired durable Service rejected executor dispatch")
            stopRejectedServiceStart(startId)
            return
        }
        val submissionFailure = try {
            durableDispatchDiagnostics.stage(AndroidVpnDurableDispatchStage.ExecutorSubmit)
            capability.commandTaskExecutor.execute task@{
                try {
                    if (!operationLease.tryStart()) {
                        recordEvent("retired durable Service cancelled queued executor dispatch")
                        return@task
                    }
                    durableDispatchDiagnostics.stage(
                        AndroidVpnDurableDispatchStage.ExecutorStarted,
                    )
                    executeDurableNativeTicket(ticket, capability, startId)
                } finally {
                    operationLease.close()
                }
            }
            null
        } catch (failure: Throwable) {
            operationLease.cancelBeforeStart()
            failure
        }
        if (submissionFailure != null) {
            val failure = if (submissionFailure is RejectedExecutionException) {
                submissionFailure
            } else {
                RejectedExecutionException(
                    "durable native Service executor failed during submission",
                    submissionFailure,
                )
            }
            failDurableIntent(startId, "durable native Service executor rejected dispatch", failure)
        }
    }

    /**
     * Authority-free wake entry. Exact validation has already completed before provisional
     * foreground publication. Synth-only idle restore (including a bounded Retired cleanup wait)
     * precedes ledger attach/foreground and Ready recovery. No dispatch ticket is obtained here.
     */
    private fun handleDurableRecoveryOnActor(
        startSession: AndroidVpnServiceDurableRecoveryStartSession,
        ownerLease: AndroidVpnServiceOwnerLease,
        alwaysOnRequest: AndroidFrameworkAlwaysOnRequest? = null,
    ) {
        val preAttachStartedElapsedMs = SystemClock.elapsedRealtime()
        if (preAttachStartedElapsedMs < 0) {
            val startId = durableRecoveryStartOwner.completeUnscheduled(startSession)
                ?: startSession.initialStartId
            failDurableIntent(
                startId,
                "durable recovery pre-attach clock is invalid",
                null,
            )
            return
        }
        val startId = durableRecoveryStartOwner.snapshot(startSession)?.latestStartId ?: return
        val composition = acquireDurableServiceComposition(startId) ?: run {
            durableRecoveryStartOwner.completeUnscheduled(startSession)
            return
        }
        val waitBudget = DURABLE_NATIVE_CLEANUP_TIMEOUT_MS +
            DURABLE_RECOVERY_PRE_ATTACH_GRACE_MS
        val attempt = DurableRecoveryAttempt(
            composition = composition,
            startSession = startSession,
            ownerLease = ownerLease,
            alwaysOnRequest = alwaysOnRequest,
            preAttachDeadlineElapsedMs = if (
                preAttachStartedElapsedMs > Long.MAX_VALUE - waitBudget
            ) {
                Long.MAX_VALUE
            } else {
                preAttachStartedElapsedMs + waitBudget
            },
        )
        check(activeDurableRecoveryAttempt.compareAndSet(null, attempt)) {
            "new durable recovery session collided with an active attempt"
        }
        val actorToken = durableRecoveryStartOwner.reserveInitialActor(startSession)
        if (actorToken == null) {
            activeDurableRecoveryAttempt.compareAndSet(attempt, null)
            failDurableIntent(
                attempt.startId,
                "durable recovery could not reserve its initial continuation",
                null,
            )
            return
        }
        val dispatched = runCatching {
            dispatchDurableRecoveryPreAttachTick(attempt, actorToken)
        }.getOrDefault(false)
        if (!dispatched) {
            failDurableRecoveryPending(
                attempt,
                actorToken,
                "transition actor rejected durable recovery pre-attach check",
                null,
            )
        }
    }

    private fun joinDurableRecoveryOnActor(
        startSession: AndroidVpnServiceDurableRecoveryStartSession,
        alwaysOnRequest: AndroidFrameworkAlwaysOnRequest? = null,
    ) {
        val startId = durableRecoveryStartOwner.snapshot(startSession)?.latestStartId
            ?: startSession.initialStartId
        val attempt = activeDurableRecoveryAttempt.get()
        if (
            attempt == null ||
            attempt.startSession !== startSession ||
            !isCurrentDurableRecoveryAttempt(attempt)
        ) {
            recordEvent(
                "durable recovery join lost its current session for startId=$startId",
            )
            stopRejectedServiceStart(startId)
            return
        }
        if (alwaysOnRequest != null &&
            (attempt.alwaysOnRequest == null || alwaysOnRequest.source == AndroidFrameworkAlwaysOnStartSource.SystemVpnService)
        ) {
            attempt.alwaysOnRequest = alwaysOnRequest
        }
        val acknowledgement = durableAdmission.withOwnerActive {
            durableRecoveryStartOwner.acknowledgeJoined(startSession) { requestGeneration ->
                attempt.acknowledgeRecoveryTakeoverEstablished(requestGeneration)
            }
        } ?: AndroidVpnServiceDurableRecoveryTakeoverAcknowledgement.Stale
        when (acknowledgement) {
            is AndroidVpnServiceDurableRecoveryTakeoverAcknowledgement.Covered -> {
                recordEvent(
                    "joined established durable recovery Service generation=" +
                        "${startSession.serviceStartGeneration} startId=$startId",
                )
                if (
                    shouldRunJoinedDurableRecoveryPass(
                        acknowledgement = acknowledgement,
                        snapshot = durableRecoveryStartOwner.snapshot(),
                        expectedServiceStartGeneration = startSession.serviceStartGeneration,
                    )
                ) {
                    runJoinedDurableRecoveryPass(attempt, startId)
                }
            }
            is AndroidVpnServiceDurableRecoveryTakeoverAcknowledgement.Pending -> recordEvent(
                "joined durable recovery takeover remains pending count=" +
                    "${acknowledgement.pendingCount} startId=$startId",
            )
            AndroidVpnServiceDurableRecoveryTakeoverAcknowledgement.AwaitingFirstActorBegin ->
                recordEvent(
                    "joined pending durable recovery Service generation=" +
                        "${startSession.serviceStartGeneration} " +
                        "startId=$startId",
                )
            AndroidVpnServiceDurableRecoveryTakeoverAcknowledgement.Stale -> recordEvent(
                "stale durable recovery join was not acknowledged for " +
                    "startId=$startId",
            )
        }
    }

    /** The transition actor serializes this follow-up against every normal recovery continuation. */
    private fun runJoinedDurableRecoveryPass(
        attempt: DurableRecoveryAttempt,
        startId: Int,
    ) {
        try {
            check(
                durableLifecycle.runIfActive {
                    check(isCurrentDurableRecoveryAttempt(attempt)) {
                        "joined durable recovery attempt was retired or superseded"
                    }
                    AndroidNetpilotDurableRecoveryForegroundTakeover.runRecoveryPass(
                        attempt.composition::recoverDurableAuthorityNow,
                    )
                },
            ) { "joined durable recovery lifecycle was already retired" }
            recordEvent("joined durable Authority recovery pass completed for startId=$startId")
        } catch (failure: Throwable) {
            attempt.failEstablishedRecoveryOutcomeUnknown()
            NetpilotLog.e(TAG, "joined durable Authority recovery pass failed", failure)
            recordEvent("joined durable Authority recovery pass failed for startId=$startId")
        }
    }

    private inner class DurableRecoveryAttempt(
        val composition: AndroidPlatformStateProcessComposition,
        val startSession: AndroidVpnServiceDurableRecoveryStartSession,
        val ownerLease: AndroidVpnServiceOwnerLease,
        var alwaysOnRequest: AndroidFrameworkAlwaysOnRequest?,
        val preAttachDeadlineElapsedMs: Long,
    ) {
        var frameworkStartLogicalID: String? = null
        private val standbyAnchorOwner = AndroidVpnServiceDurableRecoveryStandbyAnchorOwner()
        private val acknowledgedTakeoverThroughGeneration = AtomicLong()

        val startId: Int
            get() = durableRecoveryStartOwner.snapshot(startSession)?.latestStartId
                ?: startSession.initialStartId

        val serviceStartGeneration: Long
            get() = startSession.serviceStartGeneration

        fun enterStandby(): AndroidVpnServiceDurableRecoveryStandbyAnchor =
            standbyAnchorOwner.freezeAtStandbyEntry()

        fun requireStandbyAnchor(): AndroidVpnServiceDurableRecoveryStandbyAnchor =
            standbyAnchorOwner.requireFrozen()

        fun acknowledgeRecoveryTakeoverEstablished(
            requestGeneration: Long,
        ): AndroidDurableRecoveryForegroundTakeoverAcknowledgement =
            AndroidNetpilotDurableRecoveryForegroundTakeover
                .acknowledgeRecoveryTakeoverEstablished(requestGeneration)
                .also { acknowledgement ->
                    if (
                        acknowledgement is
                            AndroidDurableRecoveryForegroundTakeoverAcknowledgement.Covered
                    ) {
                        acknowledgedTakeoverThroughGeneration.updateAndGet { current ->
                            maxOf(current, acknowledgement.acknowledgedThroughGeneration)
                        }
                    }
                }

        fun failEstablishedRecoveryOutcomeUnknown(): Boolean {
            val acknowledgedThroughGeneration = acknowledgedTakeoverThroughGeneration.get()
            return acknowledgedThroughGeneration > 0 &&
                AndroidNetpilotDurableRecoveryForegroundTakeover
                    .failEstablishedRecoveryOutcomeUnknown(acknowledgedThroughGeneration)
        }

        fun <T> runForegroundRecoveryPass(operation: () -> T): T =
            if (acknowledgedTakeoverThroughGeneration.get() > 0) {
                AndroidNetpilotDurableRecoveryForegroundTakeover.runRecoveryPass(operation)
            } else {
                AndroidNetpilotDurableRecoveryForegroundTakeover
                    .runFrameworkRecoveryPass(operation)
            }
    }

    private fun dispatchDurableRecoveryPreAttachTick(
        attempt: DurableRecoveryAttempt,
        actorToken: AndroidVpnServiceDurableRecoveryActorToken,
    ): Boolean =
        AndroidNetpilotTunnelTransitions.dispatch(
            name = "durable-recovery-pre-attach-${attempt.serviceStartGeneration}-" +
                actorToken.continuationSequence,
            onAcceptedFailure = { terminal ->
                if (isCurrentDurableRecoveryAttempt(attempt)) {
                    failDurableRecoveryPending(
                        attempt,
                        actorToken,
                        "accepted transition failed durable recovery pre-attach check",
                        terminal.asFailure(),
                    )
                }
            },
        ) {
            runDurableRecoveryPreAttachTickOnActor(attempt, actorToken)
        }

    private fun runDurableRecoveryPreAttachTickOnActor(
        attempt: DurableRecoveryAttempt,
        actorToken: AndroidVpnServiceDurableRecoveryActorToken,
    ) {
        if (!isCurrentDurableRecoveryAttempt(attempt)) {
            recordEvent(
                "stale durable recovery pre-attach check ignored for startId=${attempt.startId}",
            )
            return
        }
        val runningLease = durableRecoveryStartOwner.beginActor(actorToken)
        if (runningLease == null) {
            recordEvent(
                "duplicate durable recovery pre-attach continuation ignored for " +
                "startId=${attempt.startId}",
            )
            return
        }
        guardDurableRecoveryActorContinuation(
            attempt = attempt,
            runningLease = runningLease,
            stage = "durable recovery pre-attach continuation",
        ) action@{
            val acknowledgement = durableAdmission.withOwnerActive {
                durableRecoveryStartOwner.acknowledgeRunning(runningLease) { requestGeneration ->
                    attempt.acknowledgeRecoveryTakeoverEstablished(requestGeneration)
                }
            } ?: AndroidVpnServiceDurableRecoveryTakeoverAcknowledgement.Stale
            if (
                acknowledgement !is
                    AndroidVpnServiceDurableRecoveryTakeoverAcknowledgement.Covered ||
                !isCurrentDurableRecoveryRunning(attempt, runningLease)
            ) {
                recordEvent(
                    "stale durable recovery takeover was not acknowledged for " +
                        "startId=${attempt.startId}",
                )
                return@action
            }
            val synthesis = try {
                attempt.composition.ensureIdleNativeRuntimeRecoveryObligation()
            } catch (failure: Throwable) {
                failDurableRecoveryAttempt(
                    attempt,
                    runningLease,
                    "durable idle recovery synthesis failed",
                    failure,
                )
                return@action
            }
            val requiresRuntimeObservation =
                synthesis is AndroidPlatformIdleNativeRuntimeRecoveryResult.NoOp &&
                synthesis.reason ==
                AndroidPlatformIdleNativeRuntimeRecoveryNoOpReason.RuntimeNotDetached
            val observation = if (requiresRuntimeObservation) {
                val proofStore = attempt.composition.nativeRuntimeProofStore
                val processEpoch = attempt.composition.nativeRuntimeProcessEpoch
                if (proofStore == null || processEpoch == null) {
                    AndroidVpnServiceDurablePreAttachRuntimeObservation.Missing
                } else {
                    observeDurablePreAttachRuntimeFailClosed(
                        readRuntime = proofStore::readRuntime,
                        expectedProcessEpoch = processEpoch,
                        currentServiceIdentity = AndroidPlatformNativeRuntimeServiceIdentity(
                            processEpoch,
                            attempt.ownerLease.generation,
                        ),
                        failClosed = { failure ->
                            failDurableRecoveryAttempt(
                                attempt,
                                runningLease,
                                "durable recovery pre-attach proof read failed",
                                failure,
                            )
                        },
                    ) ?: return@action
                }
            } else {
                AndroidVpnServiceDurablePreAttachRuntimeObservation.Detached
            }
            when (val decision = durableRecoveryPreAttachDecision(
                synthesis = synthesis,
                observation = observation,
                nowElapsedMs = SystemClock.elapsedRealtime(),
                deadlineElapsedMs = attempt.preAttachDeadlineElapsedMs,
                pollIntervalMs = DURABLE_RECOVERY_PRE_ATTACH_POLL_MS,
            )) {
                is AndroidVpnServiceDurablePreAttachDecision.Complete ->
                    completeDurableRecoveryOnActor(attempt, runningLease, decision.synthesis)
                is AndroidVpnServiceDurablePreAttachDecision.Retry ->
                    scheduleDurableRecoveryPreAttachTick(attempt, runningLease, decision.delayMs)
                is AndroidVpnServiceDurablePreAttachDecision.FailInconsistentOwner ->
                    failDurableRecoveryAttempt(
                        attempt,
                        runningLease,
                        "current durable Service observed inconsistent native ownership: " +
                            decision.observation,
                        null,
                    )
                is AndroidVpnServiceDurablePreAttachDecision.Fail ->
                    failDurableRecoveryAttempt(attempt, runningLease, decision.detail, null)
            }
        }
    }

    private fun scheduleDurableRecoveryPreAttachTick(
        attempt: DurableRecoveryAttempt,
        runningLease: AndroidVpnServiceDurableRecoveryRunningLease,
        delayMs: Long,
    ) {
        val handlerToken = durableRecoveryStartOwner.deferToHandler(
            runningLease,
            AndroidVpnServiceDurableRecoveryContinuationPhase.PreAttach,
        ) ?: return
        val accepted = try {
            durableRecoveryHandlerOwner.value.postDelayed(
                {
                    if (!isCurrentDurableRecoveryAttempt(attempt)) return@postDelayed
                    val actorToken = durableRecoveryStartOwner.promoteHandler(handlerToken)
                        ?: return@postDelayed
                    val dispatched = runCatching {
                        dispatchDurableRecoveryPreAttachTick(attempt, actorToken)
                    }.getOrDefault(false)
                    if (!dispatched && isCurrentDurableRecoveryAttempt(attempt)) {
                        failDurableRecoveryPending(
                            attempt,
                            actorToken,
                            "transition actor rejected durable recovery pre-attach retry",
                            null,
                        )
                    }
                },
                delayMs,
            )
        } catch (failure: Throwable) {
            failDurableRecoveryPending(
                attempt,
                handlerToken,
                "main thread scheduling failed for durable recovery pre-attach retry",
                failure,
            )
            return
        }
        if (!accepted && isCurrentDurableRecoveryAttempt(attempt)) {
            failDurableRecoveryPending(
                attempt,
                handlerToken,
                "main thread rejected durable recovery pre-attach retry",
                null,
            )
        }
    }

    private fun isCurrentDurableRecoveryAttempt(attempt: DurableRecoveryAttempt): Boolean =
        activeDurableRecoveryAttempt.get() === attempt &&
            durableRecoveryStartOwner.isCurrent(attempt.startSession) &&
            activeService === this &&
            instanceComposition.isExactOwnerLease(attempt.ownerLease) &&
            durableLifecycle.canPublishSuccess()

    private fun isCurrentDurableRecoveryRunning(
        attempt: DurableRecoveryAttempt,
        runningLease: AndroidVpnServiceDurableRecoveryRunningLease,
    ): Boolean = isCurrentDurableRecoveryAttempt(attempt) &&
        durableRecoveryStartOwner.isRunning(runningLease)

    private fun failDurableRecoveryAttempt(
        attempt: DurableRecoveryAttempt,
        runningLease: AndroidVpnServiceDurableRecoveryRunningLease,
        message: String,
        failure: Throwable?,
    ): Boolean {
        val startId = durableRecoveryStartOwner.settleRunning(runningLease) ?: return false
        if (activeDurableRecoveryAttempt.compareAndSet(attempt, null)) {
            attempt.failEstablishedRecoveryOutcomeUnknown()
            failDurableIntent(startId, message, failure)
        }
        return true
    }

    private fun guardDurableRecoveryActorContinuation(
        attempt: DurableRecoveryAttempt,
        runningLease: AndroidVpnServiceDurableRecoveryRunningLease,
        stage: String,
        action: () -> Unit,
    ): Boolean = guardDurableRecoveryRunningLease(
        runningLease = runningLease,
        stage = stage,
        failIfStillRunning = { exactLease, failure ->
            failDurableRecoveryAttempt(
                attempt = attempt,
                runningLease = exactLease,
                message = "$stage failed",
                failure = failure,
            )
        },
        reportContainedFailure = { failure ->
            NetpilotLog.e(
                TAG,
                "$stage escaped after transferring its exact running lease",
                failure,
            )
        },
        action = action,
    )

    private fun failDurableRecoveryPending(
        attempt: DurableRecoveryAttempt,
        actorToken: AndroidVpnServiceDurableRecoveryActorToken,
        message: String,
        failure: Throwable?,
    ) {
        val startId = durableRecoveryStartOwner.abortPending(actorToken) ?: return
        if (!activeDurableRecoveryAttempt.compareAndSet(attempt, null)) return
        attempt.failEstablishedRecoveryOutcomeUnknown()
        failDurableIntent(startId, message, failure)
    }

    private fun failDurableRecoveryPending(
        attempt: DurableRecoveryAttempt,
        handlerToken: AndroidVpnServiceDurableRecoveryHandlerToken,
        message: String,
        failure: Throwable?,
    ) {
        val startId = durableRecoveryStartOwner.abortPending(handlerToken) ?: return
        if (!activeDurableRecoveryAttempt.compareAndSet(attempt, null)) return
        attempt.failEstablishedRecoveryOutcomeUnknown()
        failDurableIntent(startId, message, failure)
    }

    private fun completeDurableRecoveryOnActor(
        attempt: DurableRecoveryAttempt,
        runningLease: AndroidVpnServiceDurableRecoveryRunningLease,
        synthesis: AndroidPlatformIdleNativeRuntimeRecoveryResult,
    ) {
        val phases = try {
            var completed: AndroidVpnServiceDurableRecoveryPhaseResult<
                AndroidPlatformIdleNativeRuntimeRecoveryResult,
                AndroidPlatformOutboxProcessRecoveryNow,
                >? = null
            val lifecycleActive = durableLifecycle.runIfActive {
                completed = AndroidVpnServiceDurableRecoveryPhaseCoordinator(
                    synthesizeIdleRestore = { synthesis },
                    attachLedger = {
                        val presentation = readDurableServiceAuthorityPresentation(
                            composition = attempt.composition,
                            startId = attempt.startId,
                        ) ?: error("durable recovery presentation preparation failed")
                        val capability = checkNotNull(
                            attachDurableServiceCapabilityWhileActive(
                                attempt.composition,
                                attempt.startId,
                            ),
                        ) { "durable recovery capability attach was rejected" }
                        DurableServiceRecoveryPresentation(capability, presentation)
                    },
                    publishForeground = { binding ->
                        check(
                            publishDurableServiceForegroundWhileActive(
                                binding.capability,
                                binding.presentation,
                                attempt.startId,
                            ),
                        ) {
                            "durable recovery foreground publication was rejected"
                        }
                    },
                    scanReadyAndReconcile = {
                        attempt.runForegroundRecoveryPass(
                            attempt.composition::recoverDurableAuthorityNow,
                        )
                    },
                    requireCurrentAttempt = {
                        check(isCurrentDurableRecoveryRunning(attempt, runningLease)) {
                            "durable recovery attempt was retired or superseded"
                        }
                    },
                ).recover()
            }
            check(lifecycleActive) { "durable recovery lifecycle was already retired" }
            checkNotNull(completed) { "active durable recovery omitted its phase result" }
        } catch (failure: Throwable) {
            if (isCurrentDurableRecoveryRunning(attempt, runningLease)) {
                failDurableRecoveryAttempt(
                    attempt,
                    runningLease,
                    "two-phase durable Authority recovery failed",
                    failure,
                )
            }
            return
        }
        val standbyLease = durableRecoveryStartOwner.continueRunning(
            runningLease,
            AndroidVpnServiceDurableRecoveryContinuationPhase.Standby,
        ) ?: return
        guardDurableRecoveryActorContinuation(
            attempt = attempt,
            runningLease = standbyLease,
            stage = "durable recovery standby handoff",
        ) {
            attempt.enterStandby()
            val recovery = phases.recovery
            recordEvent(
                "two-phase durable Authority recovery completed: " +
                    "synthesis=${phases.synthesis.javaClass.simpleName} " +
                    "ready=${recovery.readyScan.readyTickets.size} " +
                    "scheduled=${recovery.readyScan.scheduledTickets.size} " +
                    "reconciled=${recovery.reconciliationReport.events.size}",
            )
            evaluateDurableRecoveryStandbyFailClosed(
                attempt = attempt,
                runningLease = standbyLease,
                onTransitionActor = true,
            )
        }
    }

    private data class DurableServiceAuthorityPresentation(
        val authority: AndroidPlatformStateAuthority,
        val languageTag: String,
    )

    private data class DurableServiceRecoveryPresentation(
        val capability: AndroidPlatformVpnServiceBoundCapability,
        val presentation: DurableServiceAuthorityPresentation,
    )

    /** Attaches the exact Service ledger and then replaces the provisional notification. */
    private fun requireDurableServiceAuthority(
        startId: Int,
    ): AndroidPlatformVpnServiceBoundCapability? {
        val composition = acquireDurableServiceComposition(startId) ?: return null
        durableDispatchDiagnostics.stage(
            AndroidVpnDurableDispatchStage.AuthorityRuntimeAcquired,
        )
        val presentation = readDurableServiceAuthorityPresentation(composition, startId) ?: return null
        durableDispatchDiagnostics.stage(
            AndroidVpnDurableDispatchStage.AuthoritySnapshotRead,
        )
        val capability = attachDurableServiceCapabilityWhileActive(composition, startId) ?: return null
        durableDispatchDiagnostics.stage(AndroidVpnDurableDispatchStage.LedgerAttached)
        if (!publishDurableServiceForegroundWhileActive(capability, presentation, startId)) return null
        durableDispatchDiagnostics.stage(AndroidVpnDurableDispatchStage.ForegroundPublished)
        return capability
    }

    private fun acquireDurableServiceComposition(
        startId: Int,
    ): AndroidPlatformStateProcessComposition? {
        val composition = try {
            AndroidNetpilotPlatformStateProcessRuntime.acquire(this)
        } catch (failure: Throwable) {
            failDurableIntent(startId, "durable Host Authority acquisition failed", failure)
            return null
        }
        return composition
    }

    private fun readDurableServiceAuthorityPresentation(
        composition: AndroidPlatformStateProcessComposition,
        startId: Int,
    ): DurableServiceAuthorityPresentation? {
        val authority = try {
            composition.repository.snapshotAuthority()
        } catch (failure: Throwable) {
            failDurableIntent(startId, "durable notification language read failed", failure)
            return null
        }
        val languageTag = authority.preferences?.languageTag ?: run {
            failDurableIntent(
                startId,
                "durable notification language read failed",
                IllegalStateException("durable Host Authority omitted its language preference"),
            )
            return null
        }
        return DurableServiceAuthorityPresentation(authority, languageTag)
    }

    private fun evaluateDurableRecoveryStandby(
        attempt: DurableRecoveryAttempt,
        runningLease: AndroidVpnServiceDurableRecoveryRunningLease,
        onTransitionActor: Boolean,
    ) {
        val standbyAnchor = attempt.requireStandbyAnchor()
        var expirationRebases = 0
        while (true) {
            if (!isCurrentDurableRecoveryRunning(attempt, runningLease)) {
                return
            }
            val authority = try {
                attempt.composition.repository.snapshotAuthority()
            } catch (failure: Throwable) {
                finalizeDurableRecoveryService(
                    attempt = attempt,
                    runningLease = runningLease,
                    detail = "durable recovery Authority re-read failed: " +
                        (failure.message ?: failure.javaClass.simpleName),
                    failed = true,
                )
                return
            }
            val ownerObservation = observeDurableRecoveryOwnerWithoutActivation(
                nativeRuntimeInitialized = durableNativeRuntimeOwner.isInitialized(),
                snapshot = { durableNativeRuntime.snapshotOwner() },
            )
            val nativeOperationInFlight =
                ownerObservation == AndroidVpnServiceDurableOwnerObservation.OperationInFlight
            val activeOwner = when (ownerObservation) {
                is AndroidVpnServiceDurableOwnerObservation.Active -> true
                AndroidVpnServiceDurableOwnerObservation.Empty -> false
                AndroidVpnServiceDurableOwnerObservation.OperationInFlight -> false
                is AndroidVpnServiceDurableOwnerObservation.Unobservable -> {
                    finalizeDurableRecoveryService(
                        attempt = attempt,
                        runningLease = runningLease,
                        detail = "durable recovery owner snapshot failed: " +
                            (
                                ownerObservation.failure.message
                                    ?: ownerObservation.failure.javaClass.simpleName
                            ),
                        failed = true,
                    )
                    return
                }
            }
            val plan = AndroidVpnServiceDurableRecoveryPolicy.plan(
                standbyStartedUnixMs = standbyAnchor.enteredUnixMs,
                standbyStartedElapsedMs = standbyAnchor.enteredElapsedMs,
                nowElapsedMs = SystemClock.elapsedRealtime(),
                activeOwner = activeOwner,
                nativeOperationInFlight = nativeOperationInFlight,
                tunnelPhase = authority.host.tunnelPhase,
                nativeObligations = authority.durableNativeRecoveryObligations(attempt.frameworkStartLogicalID),
            )
            when (plan.decision) {
                AndroidVpnServiceDurableRecoveryDecision.KeepActiveOwner -> {
                    recordEvent("durable recovery observed an active native owner")
                    refreshDurableRunningNotification(requireDurableCapability())
                    completeActiveDurableRecoveryAttempt(attempt, runningLease)
                    return
                }
                AndroidVpnServiceDurableRecoveryDecision.StandbyNativeObligation,
                AndroidVpnServiceDurableRecoveryDecision.StandbyRuntimeRebuild,
                -> {
                    if (!onTransitionActor) {
                        recordEvent(
                            "durable recovery entered bounded standby: ${plan.decision}",
                        )
                    }
                    scheduleDurableRecoveryStandbyCheck(
                        attempt = attempt,
                        runningLease = runningLease,
                        delayMs = checkNotNull(plan.nextCheckDelayMs) {
                            "durable recovery standby omitted its next check"
                        },
                    )
                    return
                }
                AndroidVpnServiceDurableRecoveryDecision.StopOwnerFreeAuthority -> {
                    val alwaysOnRequest = attempt.alwaysOnRequest
                    if (onTransitionActor && alwaysOnRequest != null) {
                        // One attempt per validated framework wake. Failed/uncertain preparation
                        // must never restart a cancelled or newer authority owner.
                        attempt.alwaysOnRequest = null
                        val logicalID = stageFrameworkAlwaysOn(attempt, authority, alwaysOnRequest)
                        auditAndroidAlwaysOnBoot(if (logicalID != null) "start_staged" else "start_skipped")
                        if (logicalID != null) {
                            attempt.frameworkStartLogicalID = logicalID
                            continue
                        }
                    }
                    finalizeDurableRecoveryService(
                        attempt = attempt,
                        runningLease = runningLease,
                        detail = "durable recovery found no Service-owned native obligation",
                        failed = false,
                    )
                    return
                }
                AndroidVpnServiceDurableRecoveryDecision.FailClosedStandbyExpired -> {
                    val refreshedVersion = try {
                        attempt.composition.repository.snapshotAuthority().host.version
                    } catch (failure: Throwable) {
                        finalizeDurableRecoveryService(
                            attempt = attempt,
                            runningLease = runningLease,
                            detail = "durable recovery expiration fence re-read failed: " +
                                (failure.message ?: failure.javaClass.simpleName),
                            failed = true,
                        )
                        return
                    }
                    if (refreshedVersion != authority.host.version) {
                        expirationRebases += 1
                        recordEvent(
                            "durable recovery expiration fence rebased after Host advanced",
                        )
                        if (shouldRetryDurableStandbyExpirationRebase(expirationRebases)) continue
                        recordEvent(
                            "durable recovery expiration fence exhausted bounded rebases",
                        )
                    }
                    finalizeDurableRecoveryService(
                        attempt = attempt,
                        runningLease = runningLease,
                        detail =
                            "durable recovery standby expired before Host/native convergence",
                        failed = true,
                    )
                    return
                }
            }
        }
    }

    private fun evaluateDurableRecoveryStandbyFailClosed(
        attempt: DurableRecoveryAttempt,
        runningLease: AndroidVpnServiceDurableRecoveryRunningLease,
        onTransitionActor: Boolean,
    ) {
        runDurableRecoveryEvaluationFailClosed(
            evaluation = {
                evaluateDurableRecoveryStandby(
                    attempt = attempt,
                    runningLease = runningLease,
                    onTransitionActor = onTransitionActor,
                )
            },
            failClosed = { failure ->
                finalizeDurableRecoveryService(
                    attempt = attempt,
                    runningLease = runningLease,
                    detail = "durable recovery evaluation failed: " +
                        (failure.message ?: failure.javaClass.simpleName),
                    failed = true,
                )
            },
        )
    }

    private fun scheduleDurableRecoveryStandbyCheck(
        attempt: DurableRecoveryAttempt,
        runningLease: AndroidVpnServiceDurableRecoveryRunningLease,
        delayMs: Long,
    ) {
        check(delayMs > 0) { "durable recovery standby delay must be positive" }
        val handlerToken = durableRecoveryStartOwner.deferToHandler(
            runningLease,
            AndroidVpnServiceDurableRecoveryContinuationPhase.Standby,
        ) ?: return
        val accepted = try {
            durableRecoveryHandlerOwner.value.postDelayed(
                {
                    if (!isCurrentDurableRecoveryAttempt(attempt)) {
                        return@postDelayed
                    }
                    val actorToken = durableRecoveryStartOwner.promoteHandler(handlerToken)
                        ?: return@postDelayed
                    val dispatched = runCatching {
                        AndroidNetpilotTunnelTransitions.dispatch(
                            name = "durable-recovery-standby-" +
                                "${actorToken.serviceStartGeneration}-" +
                                actorToken.continuationSequence,
                            onAcceptedFailure = { terminal ->
                                failDurableRecoveryPending(
                                    attempt,
                                    actorToken,
                                    "accepted transition failed durable recovery standby check",
                                    terminal.asFailure(),
                                )
                            },
                        ) {
                            runDurableRecoveryStandbyOnActor(
                                attempt = attempt,
                                actorToken = actorToken,
                            )
                        }
                    }.getOrDefault(false)
                    if (!dispatched) {
                        failDurableRecoveryPending(
                            attempt,
                            actorToken,
                            "transition actor rejected durable recovery standby check",
                            null,
                        )
                    }
                },
                delayMs,
            )
        } catch (failure: Throwable) {
            failDurableRecoveryPending(
                attempt,
                handlerToken,
                "main thread scheduling failed for durable recovery standby check",
                failure,
            )
            return
        }
        if (!accepted) {
            failDurableRecoveryPending(
                attempt,
                handlerToken,
                "main thread rejected durable recovery standby check",
                null,
            )
        }
    }

    private fun runDurableRecoveryStandbyOnActor(
        attempt: DurableRecoveryAttempt,
        actorToken: AndroidVpnServiceDurableRecoveryActorToken,
    ) {
        if (!isCurrentDurableRecoveryAttempt(attempt)) return
        val runningLease = durableRecoveryStartOwner.beginActor(actorToken) ?: return
        guardDurableRecoveryActorContinuation(
            attempt = attempt,
            runningLease = runningLease,
            stage = "durable recovery standby continuation",
        ) {
            evaluateDurableRecoveryStandbyFailClosed(
                attempt = attempt,
                runningLease = runningLease,
                onTransitionActor = true,
            )
        }
    }

    private fun stageFrameworkAlwaysOn(
        attempt: DurableRecoveryAttempt,
        authority: AndroidPlatformStateAuthority,
        request: AndroidFrameworkAlwaysOnRequest,
    ): String? {
        if (attempt.frameworkStartLogicalID != null || !authority.ownerFreeForFrameworkAlwaysOn()) {
            auditAndroidAlwaysOnBoot("start_host_owner_unconfirmed")
            return null
        }
        return runCatching {
            val baseline = AndroidQuickSettingsTileActionSnapshot.from(authority).startBaseline ?: run {
                auditAndroidAlwaysOnBoot("start_host_baseline_unavailable")
                return null
            }
            val composition = attempt.composition
            val core = AndroidCoreControlV1RuntimeOperations(
                ensureCoreInitialized = { AndroidNetpilotCoreRuntime.ensureInitialized(applicationContext) },
                executeCoreControlV1 = Netpilot::executeCoreControlV1,
                onCommittedRuntimeMutation = {},
            )
            val selected = AndroidQuickSettingsCoreActiveProfileSource(core)
            val hostMutations = AndroidRepositoryControlV1PlatformHostMutationOperations(
                repository = composition.repository,
                outboxScheduler = composition.outboxScheduler,
            )
            val starter = AndroidQuickSettingsTileStartCoordinator(
                snapshots = AndroidQuickSettingsTileActionSnapshotSource {
                    AndroidQuickSettingsTileActionSnapshot.from(composition.repository.snapshotAuthority())
                },
                activeProfile = selected,
                mutations = AndroidControlV1PlatformHostMutationOperations(hostMutations::executeFrameworkStart),
            )
            AndroidFrameworkAlwaysOnStart(
                ownerFree = {
                    composition.repository.snapshotAuthority().ownerFreeForFrameworkAlwaysOn() &&
                        composition.nativeRuntimeTopology?.observe() is AndroidPlatformNativeRuntimeTopologyObservation.ExactNoOwner
                },
                activeProfile = selected::activeProfile,
                // Require adopted Core policy evidence for an unattended connection. The normal
                // Start worker independently checks the current Host/Core admission and compiles anew.
                prepare = AndroidTunnelArtifactPreparer(core, routingPolicyAuthorityAdopted = { true })::prepare,
                starter = starter,
                onSkipped = { auditAndroidAlwaysOnBoot(it.phase) },
            ).stage(baseline) {
                isCurrentDurableRecoveryAttempt(attempt) && durableLifecycle.canPublishSuccess() &&
                    canUseAndroidAlwaysOnBoot(this) && !platformOwnershipFence.isRevoked() &&
                    request.canStage(SystemClock.elapsedRealtime(), ::hasCurrentAndroidAlwaysOnMode).also { current ->
                        if (!current) auditAndroidAlwaysOnBoot("start_android_wake_unconfirmed")
                    }
            }
        }.onFailure { auditAndroidAlwaysOnBoot("start_stage_unavailable") }.getOrNull()
    }

    private fun hasCurrentAndroidAlwaysOnMode(): Boolean =
        canUseAndroidAlwaysOnBoot(this) && !platformOwnershipFence.isRevoked() &&
            isAlwaysOn

    /** A boot binding only checks OS ownership. The validated Start still runs on the owner lane. */
    private fun requestPostUnlockAlwaysOnRecovery(): AndroidAlwaysOnBootRequestResult {
        if (!canUseAndroidAlwaysOnBoot(this)) return AndroidAlwaysOnBootRequestResult.Skipped
        return requestAndroidAlwaysOnBootRecovery(
            eligible = !platformOwnershipFence.isRevoked(),
            currentAndroidGrant = ::hasCurrentAndroidAlwaysOnMode,
            alreadyRunning = { activeService === this && volatileProcessRuntimeStatus().service.tunActive },
            requestForeground = {
                alwaysOnBootWake.request {
                    startForegroundService(
                        Intent(this, NetpilotVpnService::class.java)
                            .setAction(AndroidPlatformNativeServiceIntentContract.ACTION_POST_UNLOCK_RECOVERY),
                    ) != null
                }
            },
        )
    }

    private fun AndroidPlatformStateAuthority.durableNativeRecoveryObligations(
        frameworkStartLogicalID: String? = null,
    ):
        List<AndroidVpnServiceDurableRecoveryNativeObligation> = host.effectHistories.values
        .flatten()
        .filter { effect ->
            !effect.state.terminal && (
                effect.kind in DURABLE_NATIVE_EFFECT_KINDS ||
                    frameworkStartLogicalID != null && effect.commandRef.logicalID == frameworkStartLogicalID &&
                    effect.kind == AndroidHostCommandEffectKind.PrepareStartArtifact
            )
        }
        .map { effect ->
            AndroidVpnServiceDurableRecoveryNativeObligation(
                state = effect.state,
                leaseUntilUnixMs = effect.leaseUntilUnixMs,
            )
        }

    private fun completeActiveDurableRecoveryAttempt(
        attempt: DurableRecoveryAttempt,
        runningLease: AndroidVpnServiceDurableRecoveryRunningLease,
    ): Int? {
        val startId = durableRecoveryStartOwner.settleRunning(runningLease) ?: return null
        return if (activeDurableRecoveryAttempt.compareAndSet(attempt, null)) startId else null
    }

    /** Safe on the Service main thread before dispatch, or on the serialized transition actor. */
    private fun finalizeDurableRecoveryService(
        attempt: DurableRecoveryAttempt,
        runningLease: AndroidVpnServiceDurableRecoveryRunningLease,
        detail: String,
        failed: Boolean,
    ) {
        val canonical = AndroidRuntimeApplyOutcome.sanitizeError(detail).ifBlank {
            "durable recovery Service finalized"
        }
        val startId = completeActiveDurableRecoveryAttempt(attempt, runningLease)
        if (startId == null) {
            recordEvent("stale durable recovery finalization ignored for startId=${attempt.startId}")
            return
        }
        if (failed) attempt.failEstablishedRecoveryOutcomeUnknown()
        val finalized = durableStartIdFence.finalizeIfLatest(startId) {
            if (failed) {
                setStatus(AndroidVpnLifecycleStatus.Failed, canonical)
                NetpilotLog.e(TAG, canonical)
            }
            retireDurableRuntime(canonical)
        }
        if (!finalized) {
            recordEvent("stale durable recovery finalization ignored for startId=$startId")
        }
    }

    private fun executeDurableNativeTicket(
        ticket: AndroidPlatformNativeServiceDispatchTicket,
        capability: AndroidPlatformVpnServiceBoundCapability,
        startId: Int,
    ) {
        if (!durableLifecycle.canPublishSuccess()) {
            recordEvent("retired durable Service rejected queued native ticket")
            requestStopForRetiredDurableService(startId)
            return
        }
        val result = try {
            val nativePort = AndroidPlatformVpnServiceNativeEffectPort(
                expectedServiceOwnerLease = capability.ownerLease,
                evidenceProvider = AndroidPlatformVpnServiceNativeRuntimeEvidenceProvider {
                    durableNativeRuntimeEvidence(capability)
                },
                runtime = durableNativeRuntime,
            )
            val observedNativePort = AndroidPlatformNativeEffectPort { request ->
                durableDispatchDiagnostics.observeNativeDispatch {
                    nativePort.execute(request)
                }
            }
            val receiptPort = AndroidPlatformNativeRuntimeServiceReceiptEffectPort(
                identity = capability.serviceIdentity,
                store = capability.nativeRuntimeProofStore,
                delegate = observedNativePort,
                timeSource = AndroidPlatformNativeRuntimeReceiptTimeSource(System::currentTimeMillis),
                witnessFactory = AndroidPlatformNativeRuntimeReceiptWitnessFactory { stage, _ ->
                    nextDurableWitness("receipt-$stage")
                },
            )
            try {
                capability.nativeServiceCommandExecutor(
                    nativeEffectPort = receiptPort,
                    timeSource = AndroidPlatformNativeTimeSource(System::currentTimeMillis),
                ).execute(ticket)
            } finally {
                durableDispatchDiagnostics.stage(
                    AndroidVpnDurableDispatchStage.CommandExecutorTerminal,
                )
            }
        } catch (failure: Throwable) {
            val message = AndroidRuntimeApplyOutcome.sanitizeError(
                failure.message ?: failure.javaClass.simpleName,
            ).ifBlank { "durable native Service execution failed" }
            recordEvent("durable native Service outcome unavailable: $message")
            NetpilotLog.e(TAG, "durable native Service execution failed", failure)
            null
        }
        durableDispatchDiagnostics.stage(
            AndroidVpnDurableDispatchStage.ResultPublishRequested,
        )
        val resultDispatched = AndroidNetpilotTunnelTransitions.dispatch(
            name = "publish-durable-native-result-${ticket.effectID}",
            onAcceptedFailure = { terminal ->
                failClosedUnobservableDurableRuntime(
                    startId,
                    "accepted transition failed durable native result publication",
                    terminal.asFailure(),
                )
            },
        ) {
            durableDispatchDiagnostics.stage(
                AndroidVpnDurableDispatchStage.ResultPublishActorEntered,
            )
            if (activeService !== this) {
                recordEvent("stale durable Service ignored a native result")
                durableStartIdFence.finalizeIfLatest(startId) {}
                return@dispatch
            }
            var refreshRunning = false
            val resultPublished = durableLifecycle.runIfActive {
                when (result) {
                    is AndroidPlatformNativeServiceCommandResult.Committed -> {
                        check(result.effect.kind == result.kind) {
                            "durable native result kind differs from its exact settled effect"
                        }
                        val presentation = durableNativeEffectPresentation(ticket, result.effect)
                        recordEvent(
                            "durable native effect committed: ${result.kind.wireValue}; " +
                                "state=${result.effect.state.wireValue}",
                        )
                        when (presentation) {
                            AndroidVpnServiceCommittedNativePresentation.Running -> {
                                setStatus(AndroidVpnLifecycleStatus.Running, "VPN running")
                                refreshRunning = true
                            }
                            AndroidVpnServiceCommittedNativePresentation.Stopped ->
                                setStatus(AndroidVpnLifecycleStatus.Stopped, "stopped")
                            is AndroidVpnServiceCommittedNativePresentation.Failed -> {
                                setStatus(AndroidVpnLifecycleStatus.Failed, presentation.detail)
                                recordEvent(
                                    "durable native effect failed terminally: " +
                                        presentation.detail,
                                )
                            }
                        }
                    }
                    is AndroidPlatformNativeServiceCommandResult.Replayed ->
                        recordEvent("durable native effect replayed without native execution")
                    is AndroidPlatformNativeServiceCommandResult.RetryableRejected ->
                        recordEvent("durable native effect rejected before dispatch: ${result.detail}")
                    null -> Unit
                }
            }
            if (!resultPublished) {
                recordEvent("retired durable Service ignored a late native result")
                durableStartIdFence.finalizeIfLatest(startId) {}
                return@dispatch
            }
            durableDispatchDiagnostics.stage(
                AndroidVpnDurableDispatchStage.ResultPublishCompleted,
            )
            if (refreshRunning) {
                publishLanProxySession()
                refreshDurableRunningNotification(capability)
            }
            stopDurableServiceIfEmpty(startId, capability)
        }
        if (!resultDispatched) {
            failClosedUnobservableDurableRuntime(
                startId,
                "transition actor rejected durable native result publication",
                null,
            )
        }
    }

    /** Presentation failure is observable but cannot rewrite the committed native outcome. */
    private fun refreshDurableRunningNotification(
        capability: AndroidPlatformVpnServiceBoundCapability,
    ) {
        // A recovered native owner can become observable without a durable phase change.
        AndroidQuickSettingsTileRefresh.request(applicationContext)
        AndroidAppWidgetUpdater.request(applicationContext)
        alwaysOnBootEnrollment.value.running()
        AndroidPlatformVpnServiceAuthorityNotificationRefresher(
            readCurrentLanguageTag = {
                capability.processComposition.repository
                    .snapshotAuthority().preferences?.languageTag
                    ?: error("durable Host Authority omitted its language preference")
            },
            refreshRunning = { languageTag ->
                var refreshed = false
                val active = durableLifecycle.runIfActive {
                    instanceComposition.updateLanguageTag(capability, languageTag)
                    refreshed = frameworkHost.refresh("running", languageTag)
                }
                active && refreshed
            },
            reporter = AndroidPlatformVpnServiceNotificationFailureReporter { detail, failure ->
                recordEvent(detail)
                if (failure == null) {
                    NetpilotLog.w(TAG, detail)
                } else {
                    NetpilotLog.w(TAG, detail, failure)
                }
            },
        ).refreshRunning()
    }

    private fun durableNativeRuntimeEvidence(
        capability: AndroidPlatformVpnServiceBoundCapability,
    ): AndroidPlatformVpnServiceNativeRuntimeEvidence {
        val lifecycleActive = durableLifecycle.canPublishSuccess()
        val presentation = instanceComposition.presentationFor(capability)
        val exactOwner = presentation.exactCapability &&
            processController.mayFinalize(this, capability.ownerLease.generation)
        return AndroidPlatformVpnServiceNativeRuntimeEvidence(
            isCurrentServiceInstance = lifecycleActive && exactOwner && activeService === this,
            serviceOwnerGeneration = capability.ownerLease.generation,
            foregroundReady = lifecycleActive && exactOwner && presentation.foregroundReady,
            activeOwner = if (lifecycleActive && exactOwner) {
                durableNativeRuntime.snapshotOwner()
            } else {
                null
            },
            observationWitnessID = nextDurableWitness("service"),
        )
    }

    /** Process observer seam; a Service which never entered durable mode exposes no evidence. */
    internal fun durableNativeRuntimeResourceEvidenceOrNull():
        AndroidPlatformVpnServiceResourceEvidence? {
        // A bound recovery Service must expose a stable empty physical vector before its first
        // native operation. Returning null here would make a process-boundary succeeded receipt
        // unresolvable, because the durable Service identity could not be paired with no-owner
        // evidence. Controller construction is side-effect free; snapshot performs the proof.
        if (!instanceComposition.hasCapability()) return null
        return durableResourceController.snapshot()
    }

    @SuppressLint("InlinedApi")
    private fun acknowledgeFrameworkForegroundStart(
        startId: Int,
    ): AndroidVpnFrameworkForegroundAcknowledgement {
        var startFailure: Throwable? = null
        val started = durableAdmission.withOpen {
            durableLogicalCleanup.startForegroundAndMark {
                frameworkHost.acknowledgeForegroundServiceStart(
                    ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE,
                    PROVISIONAL_NOTIFICATION_LANGUAGE_TAG,
                ) { failure -> startFailure = failure }
            } != null
        }
        if (started == true) {
            return AndroidVpnFrameworkForegroundAcknowledgement.Acknowledged
        }
        if (started == null) {
            recordEvent("closed durable Service rejected foreground startId=$startId before acknowledgement")
            return AndroidVpnFrameworkForegroundAcknowledgement.Rejected(
                preservedDurableOwner = false,
            )
        }

        val failure = startFailure ?: IllegalStateException("framework foreground acknowledgement was rejected")
        val message = failure.message ?: failure.javaClass.simpleName
        NetpilotLog.e(TAG, START_FOREGROUND_FAILED_LOG_MESSAGE, failure)
        if (durableLogicalCleanup.hasForegroundStart()) {
            recordEvent("framework foreground failure preserved an earlier valid startId=$startId")
            return AndroidVpnFrameworkForegroundAcknowledgement.Rejected(
                preservedDurableOwner = true,
            )
        }
        if (durableStartIdFence.stopUnvalidatedIfLatest(startId)) {
            recordEvent(START_FOREGROUND_FAILED_STATUS_PREFIX + message)
            setStatus(
                AndroidVpnLifecycleStatus.Failed,
                START_FOREGROUND_FAILED_STATUS_PREFIX + message,
            )
        } else {
            recordEvent("stale framework foreground failure ignored for startId=$startId")
        }
        return AndroidVpnFrameworkForegroundAcknowledgement.Rejected(
            preservedDurableOwner = false,
        )
    }

    private fun attachDurableServiceCapabilityWhileActive(
        composition: AndroidPlatformStateProcessComposition,
        startId: Int,
    ): AndroidPlatformVpnServiceBoundCapability? {
        var attached: AndroidPlatformVpnServiceBoundCapability? = null
        var attachFailure: Throwable? = null
        val lifecycleActive = durableLifecycle.runIfActive {
            try {
                val capability = bindDurableServiceCapability(composition)
                // Mark compensation before the Store call: an endTransaction failure may be
                // write-uncertain even though the exact attach already committed.
                durableLogicalCleanup.markLedgerAttached()
                capability.nativeRuntimeLedger.attach()
                attached = capability
            } catch (failure: Throwable) {
                attachFailure = failure
            }
        }
        attachFailure?.let { failure ->
            failDurableIntent(
                startId,
                "durable native Service ledger attach failed",
                failure,
            )
            return null
        }
        if (!lifecycleActive) {
            recordEvent("retired durable Service rejected capability attach")
            stopRejectedServiceStart(startId)
            return null
        }
        return checkNotNull(attached) {
            "active durable Service capability attach omitted its exact binding"
        }
    }

    private fun publishDurableServiceForegroundWhileActive(
        capability: AndroidPlatformVpnServiceBoundCapability,
        presentation: DurableServiceAuthorityPresentation,
        startId: Int,
    ): Boolean {
        var started = false
        var publicationFailure: Throwable? = null
        val lifecycleActive = durableLifecycle.runIfActive {
            instanceComposition.updateLanguageTag(capability, presentation.languageTag)
            try {
                val startingContent = AndroidPlatformNotificationContent.Active(
                    nativeNotificationText(
                        presentation.languageTag,
                        NativeNotificationText.STARTING_TITLE,
                    ),
                    nativeNotificationText(
                        presentation.languageTag,
                        NativeNotificationText.STARTING_BODY,
                    ),
                )
                frameworkHost.adoptDurableNotificationStamp(
                    AndroidPlatformNotificationReceiptPolicy.adoptableRetainedStamp(
                        authority = presentation.authority,
                        content = startingContent,
                    ),
                )
                started = startDurableForegroundSafely(presentation.languageTag, startId)
                if (started) {
                    capability.nativeRuntimeLedger.publishForegroundReady()
                    instanceComposition.markForegroundReady(capability)
                }
            } catch (failure: Throwable) {
                publicationFailure = failure
                started = false
            }
        }
        publicationFailure?.let { failure ->
            failDurableIntent(
                startId,
                "durable native Service foreground publication failed",
                failure,
            )
            return false
        }
        if (!lifecycleActive) {
            recordEvent("retired durable Service rejected foreground publication")
            stopRejectedServiceStart(startId)
        }
        return lifecycleActive && started
    }

    private fun bindDurableServiceCapability(
        composition: AndroidPlatformStateProcessComposition,
    ): AndroidPlatformVpnServiceBoundCapability = instanceComposition.bindCapability(composition) {
        lease ->
        AndroidPlatformVpnServiceBoundCapability.bind(
            processComposition = composition,
            ownerLease = lease,
            commandTaskExecutorFactory = {
                ThreadPoolExecutor(
                    1,
                    1,
                    0L,
                    TimeUnit.MILLISECONDS,
                    ArrayBlockingQueue(DURABLE_COMMAND_TASK_QUEUE_CAPACITY),
                    { runnable ->
                        Thread(runnable, "netpilot-durable-native-service").apply {
                            isDaemon = true
                        }
                    },
                    ThreadPoolExecutor.AbortPolicy(),
                )
            },
            clock = System::currentTimeMillis,
            witnessFactory = { stage -> nextDurableWitness("ledger-$stage") },
        )
    }

    private fun requireDurableCapability(): AndroidPlatformVpnServiceBoundCapability =
        instanceComposition.requireCapability()

    @SuppressLint("InlinedApi")
    private fun startDurableForegroundSafely(languageTag: String, startId: Int): Boolean {
        var startFailure: Throwable? = null
        val started = durableLogicalCleanup.startForegroundAndMark {
            frameworkHost.startForeground(
                ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE,
                languageTag,
            ) { failure -> startFailure = failure }
        } != null
        if (started) return true

        val failure = startFailure ?: IllegalStateException("foreground start was rejected")
        val message = failure.message ?: failure.javaClass.simpleName
        val finalized = durableStartIdFence.finalizeIfLatest(startId) {
            NetpilotLog.e(
                TAG,
                START_FOREGROUND_FAILED_LOG_MESSAGE,
                failure,
            )
            recordEvent(
                START_FOREGROUND_FAILED_STATUS_PREFIX + message,
            )
            setStatus(
                AndroidVpnLifecycleStatus.Failed,
                START_FOREGROUND_FAILED_STATUS_PREFIX + message,
            )
            retireDurableRuntime(
                START_FOREGROUND_FAILED_STATUS_PREFIX + message,
            )
        }
        if (!finalized) {
            recordEvent("stale durable foreground failure ignored for startId=$startId")
        }
        return false
    }

    private fun stopDurableServiceIfEmpty(
        startId: Int,
        capability: AndroidPlatformVpnServiceBoundCapability,
    ) {
        if (!durableNativeRuntimeOwner.isInitialized()) return
        val firstObservation = try {
            observeStableDurableServicePostNativeState(
                snapshotAuthority = capability.processComposition.repository::snapshotAuthority,
                authorityVersion = { it.host.version },
                snapshotOwner = {
                    observeDurableVpnServiceOwner(durableNativeRuntime::snapshotOwner)
                },
            )
        } catch (failure: Throwable) {
            failClosedUnobservableDurableRuntime(
                startId,
                "durable post-native owner and Authority snapshot failed",
                failure,
            )
            return
        }
        val firstOwner = firstObservation.owner
        val firstObligations = firstObservation.authority.durableNativeRecoveryObligations()
        when (durableServicePostNativeResultDisposition(firstOwner, firstObligations)) {
            AndroidVpnServicePostNativeResultDisposition.KeepActiveOwner -> return
            AndroidVpnServicePostNativeResultDisposition.KeepNativeOperationInFlight -> {
                recordEvent("durable Service retained for an in-flight native operation")
                return
            }
            AndroidVpnServicePostNativeResultDisposition.KeepNonterminalNativeObligation -> {
                recordEvent("durable Service retained for a nonterminal native obligation")
                return
            }
            AndroidVpnServicePostNativeResultDisposition.FinalizeOwnerFree -> Unit
            AndroidVpnServicePostNativeResultDisposition.FailInFlightWithoutClaimedObligation -> {
                failClosedUnobservableDurableRuntime(
                    startId,
                    "durable native operation has no claimed obligation",
                    null,
                )
                return
            }
            AndroidVpnServicePostNativeResultDisposition.FailUnobservable -> {
                val failure = (firstOwner as AndroidVpnServiceDurableOwnerObservation.Unobservable).failure
                failClosedUnobservableDurableRuntime(
                    startId,
                    "durable owner snapshot failed",
                    failure,
                )
                return
            }
        }
        val dispatched = AndroidNetpilotTunnelTransitions.dispatch(
            name = "stop-empty-durable-service-$startId",
            onAcceptedFailure = { terminal ->
                failClosedUnobservableDurableRuntime(
                    startId,
                    "accepted transition failed empty durable Service cleanup",
                    terminal.asFailure(),
                )
            },
        ) {
            if (activeService !== this) return@dispatch
            if (!instanceComposition.isExactCapability(capability)) return@dispatch
            val stableObservation = try {
                observeStableDurableServicePostNativeState(
                    snapshotAuthority = capability.processComposition.repository::snapshotAuthority,
                    authorityVersion = { it.host.version },
                    snapshotOwner = {
                        observeDurableVpnServiceOwner(durableNativeRuntime::snapshotOwner)
                    },
                )
            } catch (failure: Throwable) {
                failClosedUnobservableDurableRuntimeOnActor(
                    startId,
                    "durable post-native owner and Authority recheck failed",
                    failure,
                )
                return@dispatch
            }
            val owner = stableObservation.owner
            val obligations = stableObservation.authority.durableNativeRecoveryObligations()
            when (durableServicePostNativeResultDisposition(owner, obligations)) {
                AndroidVpnServicePostNativeResultDisposition.KeepActiveOwner -> Unit
                AndroidVpnServicePostNativeResultDisposition.KeepNativeOperationInFlight ->
                    recordEvent("durable Service remained active for an in-flight native operation")
                AndroidVpnServicePostNativeResultDisposition.KeepNonterminalNativeObligation ->
                    recordEvent("durable Service remained active for a native obligation")
                AndroidVpnServicePostNativeResultDisposition.FinalizeOwnerFree -> {
                    // Publish owner-free before start-ID finalization. A pending notification then
                    // becomes the exact latest generation responsible for transient cleanup.
                    notificationStartCoordinator.releaseOwnerAndFinalize(startId) {
                        instanceComposition.clearPresentation()
                        frameworkHost.stopForeground()
                    }
                }
                AndroidVpnServicePostNativeResultDisposition.FailInFlightWithoutClaimedObligation ->
                    failClosedUnobservableDurableRuntimeOnActor(
                        startId,
                        "durable native operation recheck has no claimed obligation",
                        null,
                    )
                AndroidVpnServicePostNativeResultDisposition.FailUnobservable -> {
                    val failure = (owner as AndroidVpnServiceDurableOwnerObservation.Unobservable).failure
                    failClosedUnobservableDurableRuntimeOnActor(
                        startId,
                        "durable owner recheck failed",
                        failure,
                    )
                }
            }
        }
        if (!dispatched) {
            failClosedUnobservableDurableRuntime(
                startId,
                "transition actor rejected empty durable Service cleanup",
                null,
            )
        }
    }

    private fun failClosedUnobservableDurableRuntime(
        startId: Int,
        prefix: String,
        failure: Throwable?,
    ) {
        val detail = AndroidRuntimeApplyOutcome.sanitizeError(
            listOf(prefix, failure?.message ?: failure?.javaClass?.simpleName.orEmpty())
                .filter(String::isNotBlank)
                .joinToString(": "),
        ).ifBlank { "durable runtime became unobservable" }
        val finalized = durableStartIdFence.finalizeIfLatest(startId) {
            retireDurableRuntime(detail)
        }
        if (!finalized) {
            recordEvent("stale unobservable durable runtime ignored for startId=$startId")
        }
    }

    private fun requestStopForRetiredDurableService(startId: Int) {
        val dispatched = AndroidNetpilotTunnelTransitions.dispatch(
            name = "stop-retired-durable-service-$startId",
            onAcceptedFailure = { terminal ->
                durableStartIdFence.finalizeIfLatest(startId) {}
                recordEvent(
                    "accepted transition failed retired durable Service stop: " +
                        terminal.kind.name,
                )
            },
        ) {
            durableStartIdFence.finalizeIfLatest(startId) {}
        }
        if (!dispatched) {
            // Retirement already fenced every publication, so this local stop cannot dismantle a
            // newer runtime; a newer start ID will observe the retired lifecycle and stop itself.
            durableStartIdFence.finalizeIfLatest(startId) {}
            recordEvent("transition actor rejected retired durable Service stop")
        }
    }

    private fun failClosedUnobservableDurableRuntimeOnActor(
        startId: Int,
        prefix: String,
        failure: Throwable?,
    ) {
        val detail = AndroidRuntimeApplyOutcome.sanitizeError(
            listOf(prefix, failure?.message ?: failure?.javaClass?.simpleName.orEmpty())
                .filter(String::isNotBlank)
                .joinToString(": "),
        ).ifBlank { "durable runtime became unobservable" }
        val finalized = durableStartIdFence.finalizeIfLatest(startId) {
            retireDurableRuntime(detail)
        }
        if (!finalized) {
            recordEvent("stale actor runtime failure ignored for startId=$startId")
        }
    }

    private fun failDurableIntent(startId: Int, message: String, failure: Throwable?) {
        val detail = failure?.let { it.message ?: it.javaClass.simpleName }.orEmpty()
        val complete = AndroidRuntimeApplyOutcome.sanitizeError(
            listOf(message, detail).filter(String::isNotBlank).joinToString(": "),
        )
        val finalized = durableStartIdFence.finalizeIfLatest(startId) {
            recordEvent(complete)
            setStatus(AndroidVpnLifecycleStatus.Failed, complete)
            failure?.let { NetpilotLog.e(TAG, message, it) } ?: NetpilotLog.e(TAG, message)
            retireDurableRuntime(complete)
        }
        if (!finalized) {
            recordEvent("stale durable Service failure ignored for startId=$startId")
        }
    }

    private fun stopRejectedServiceStart(startId: Int) {
        durableStartIdFence.finalizeIfLatest(startId) {
            instanceComposition.clearPresentation()
            scheduleUnadmittedForegroundCleanup(
                "rejected durable Service startId=$startId foreground cleanup",
            )
        }
    }

    private fun nextDurableWitness(scope: String): String {
        val sequence = durableWitnessSequence.updateAndGet { current ->
            check(current < Long.MAX_VALUE) { "durable native witness sequence exhausted" }
            current + 1
        }
        val generation = instanceComposition.ownerLeaseOrNull()?.generation ?: 0
        check(generation > 0) { "durable Service owner generation is unavailable" }
        return "vpn-service:$generation:$scope:$sequence"
    }

    override fun onBind(intent: Intent): IBinder? {
        if (intent.action == ANDROID_ALWAYS_ON_BOOT_BIND_ACTION) {
            return AndroidAlwaysOnBootBinder(::requestPostUnlockAlwaysOnRecovery)
        }
        return super.onBind(intent)
    }

    override fun onDestroy() {
        if (powerReceiverRegistered) {
            powerReceiverRegistered = false
            unregisterReceiver(powerReceiver)
        }
        retireLanProxySharing()
        val durableControl = durableAdmission.close()
        if (alwaysOnBootEnrollment.isInitialized()) alwaysOnBootEnrollment.value.close()
        invalidateDurableRecoverySession()
        retireFrameworkNotificationReplay()
        val reason = "durable VPN service instance destroyed"
        if (durableControl) {
            retireDurableRuntime(reason)
        } else {
            scheduleUnadmittedForegroundCleanup(reason)
        }
        val destruction = AndroidVpnServiceDestroyCoordinator(
            releaseExactOwner = {
                processController.releaseService(this) { owner -> owner.cleanupDestroyedServiceOnActor() }
            },
            reportReleaseFailure = { failure ->
                NetpilotLog.e(TAG, "destroyed Service process-owner release failed", failure)
                recordEvent("destroyed Service process-owner release failed")
            },
        )
        val dispatched = destruction.dispatch(
            dispatcher = AndroidNetpilotTunnelTransitions,
            reportAcceptedFailure = { terminal ->
                recordEvent(
                    "accepted transition failed service destruction: ${terminal.kind.name}",
                )
            },
        )
        if (!dispatched) {
            NetpilotLog.e(TAG, "transition actor rejected service destruction")
            if (durableControl) {
                // Logical retirement and asynchronous physical abandon already happened locally.
                recordEvent("durable destruction used local fail-closed cleanup")
            }
        }
        super.onDestroy()
    }

    override fun onRevoke() {
        // VPN permission is application-wide. Even a retired framework Service instance may receive
        // this callback after process ownership moved to a replacement, so fence the current durable
        // Active session rather than conditioning the logical Stop on this physical instance.
        val reason = "Android revoked the durable VPN runtime"
        val revoke = executeAndroidVpnServiceRevoke(
            durableControl = durableAdmission.close(),
            reason = reason,
            publishPlatformOwnershipRevoked = {
                platformOwnershipFence.revoke()
                activeService?.retireLanProxySharing()
                lanProxyController.onVpnRevoked()
                retireUnderlaySelfHeal()
            },
            fenceIngress = { durableLifecycle.fenceIngress(it) },
            fenceNativeLane = { durableCancellationOwner.establish(it) },
            invalidateRecovery = { invalidateDurableRecoverySession() },
            retireNotificationReplay = { retireFrameworkNotificationReplay() },
            stageDurableStop = {
                val context = applicationContext
                Handler(Looper.getMainLooper()).post {
                    AndroidQuickSettingsTileRefresh.request(context)
                    AndroidAppWidgetUpdater.request(context)
                }
                val composition = AndroidNetpilotPlatformStateProcessRuntime.acquire(this)
                AndroidRevokedVpnPermissionStopCoordinator(
                    repository = composition.repository,
                    outboxScheduler = composition.outboxScheduler,
                    wakeMode =
                        AndroidRevokedVpnPermissionStopCoordinator.WakeMode
                            .DeferUntilOwnerFreeCheckpoint,
                ).stageActiveTunnel()
            },
        )
        runCatching { AndroidAlwaysOnBootEnrollment.update(this, false) }
            .onFailure { auditAndroidAlwaysOnBoot("disarm_unavailable") }
        revoke.finish(
            recordStop = { result ->
                val target = when (result) {
                    is AndroidVpnNotificationStopResult.Staged -> result.logicalID
                    is AndroidVpnNotificationStopResult.DurableWakeDeferred -> result.logicalID
                    is AndroidVpnNotificationStopResult.Committed,
                    AndroidVpnNotificationStopResult.NoActiveTunnel -> null
                    else -> error("Android VPN revoke returned a non-durable Stop result: $result")
                }
                if (target != null) {
                    check(revokedStopConvergenceTarget.updateAndGet { it ?: target } == target) {
                        "Android VPN revoke changed its durable Stop convergence target"
                    }
                }
                recordEvent("Android VPN revoke durable Stop result=${result.javaClass.simpleName}")
            },
            reportFailure = { failure ->
                NetpilotLog.e(TAG, "Android VPN revoke could not stage durable Stop", failure)
                recordEvent("Android VPN revoke durable Stop staging failed")
            },
            retire = {
                if (revoke.fence.durableControl) {
                    retireDurableRuntime(revoke.fence.reason)
                } else {
                    scheduleUnadmittedForegroundCleanup(revoke.fence.reason)
                }
            },
            stopService = { super.onRevoke() },
        )
        NetpilotLog.w(TAG, "stop source: Android VpnService.onRevoke")
        recordEvent("stop source: Android VpnService.onRevoke")
    }

    private fun hasRuntimeResources(): Boolean =
        commandServerCoordinator.active ||
            commandServerCoordinator.cleanupPending ||
            runtimeMonitorCoordinator.resourceOwned ||
            tunDevice.isOpen ||
            physicalUnderlayRunning()

    private fun stopDurableRuntimeMonitor(lease: AndroidRuntimeMonitorLease): Boolean {
        return runtimeMonitorCoordinator.stopExact(lease) &&
            !runtimeMonitorCoordinator.isCurrent(lease)
    }

    private fun stopDurableCommandServer(handle: AndroidEngineRuntimeHandle): Boolean {
        lanProxyController.onVpnStopped(this, handle.lanProxySessionID)
        val handleStopped = commandServerCoordinator.stopIfCurrent(handle)
        return handleStopped && !physicalUnderlayRunning()
    }

    private fun publishLanProxySession() = synchronized(lanProxyLifecycleLock) {
        if (lanProxyRetired || activeService !== this || !durableAdmission.ownerActive ||
            platformOwnershipFence.isRevoked()
        ) return@synchronized
        val handle = commandServerCoordinator.currentHandle() ?: return@synchronized
        lanProxyController.onVpnRunning(this, handle.lanProxySessionID)
    }

    private fun retireLanProxySharing() = synchronized(lanProxyLifecycleLock) {
        lanProxyRetired = true
        lanProxyController.onVpnStopped(this)
    }

    /** No Store access is permitted while Android tears down a durable-only Service instance. */
    private fun abandonDurablePhysicalResources() {
        val cancellation = durableCancellationOwner.establish(
            "durable VPN service instance abandoned",
        )
        var succeeded = releaseDurablePhysicalResourcesOnce()
        val quiescent = AndroidNetpilotTunnelNativeWorker.awaitOperationQuiescence(
            DURABLE_NATIVE_CLEANUP_TIMEOUT_MS,
        )
        if (quiescent) {
            // An accepted native call may have published handles after the first sweep. Once its
            // lane is quiescent, sweep again before making any release claim.
            succeeded = releaseDurablePhysicalResourcesOnce() && succeeded
        }
        durableTunOperationOwner.set(null)
        if (
            succeeded &&
            quiescent &&
            !hasRuntimeResources() &&
            !physicalUnderlayRunning()
        ) {
            val barrierCompleted = completeDurablePhysicalAbandonBarrier(
                nativeWorker = AndroidNetpilotTunnelNativeWorker,
                cancellationGeneration = cancellation,
                resourcesReleased = {
                    !hasRuntimeResources() &&
                        !physicalUnderlayRunning()
                },
                publishPhysicalAbandonProof =
                    durableRetirementCompletion::recordPhysicalAbandonProven,
            )
            if (!barrierCompleted) {
                val reason =
                    "durable native cleanup could not prove its cancellation completion barrier"
                failDurablePhysicalAbandon(
                    reason,
                    requiresProcessRestart =
                        durablePhysicalAbandonFailureRequiresProcessRestart(
                            AndroidNetpilotTunnelNativeWorker.state(),
                        ),
                )
            }
        } else {
            val reason = "durable native cleanup could not prove complete resource release"
            failDurablePhysicalAbandon(
                reason,
                requiresProcessRestart = !quiescent,
            )
        }
    }

    private fun failDurablePhysicalAbandon(
        reason: String,
        requiresProcessRestart: Boolean,
    ): Nothing {
        if (requiresProcessRestart) {
            AndroidNetpilotTunnelNativeWorker.markRestartRequired(reason)
        }
        recordEvent(reason)
        throw IllegalStateException(reason)
    }

    private fun releaseDurablePhysicalResourcesOnce(): Boolean {
        var succeeded = true
        succeeded = runtimeMonitorCoordinator.stop() && succeeded
        val commandStop = commandServerCoordinator.invalidate()
        // Attempt Mihomo shutdown before route revocation. The unified boundary still runs later
        // fail-closed cleanup after an error and leaves an incomplete receipt to block successors.
        succeeded = commandServerCoordinator.executeStop(commandStop) && succeeded
        val tunOwner = tunDevice.resourceSnapshot().owner ?: durableTunOperationOwner.get()
        if (tunOwner != null) {
            succeeded = tunDevice.closeOwnedBy(setOf(tunOwner)) && succeeded
        }
        return succeeded
    }

    private fun physicalUnderlayRunning(): Boolean =
        physicalUnderlayRuntimeOwner.isInitialized() &&
            physicalUnderlayRuntime.snapshot().running

    private fun supersedeDurableRecoveryForDispatch() {
        durableRecoveryStartOwner.supersedeForDispatch()
        activeDurableRecoveryAttempt.getAndSet(null)
            ?.failEstablishedRecoveryOutcomeUnknown()
        if (durableRecoveryHandlerOwner.isInitialized()) {
            durableRecoveryHandlerOwner.value.removeCallbacksAndMessages(null)
        }
    }

    private fun invalidateDurableRecoverySession() {
        durableRecoveryStartOwner.invalidate()
        activeDurableRecoveryAttempt.getAndSet(null)
            ?.failEstablishedRecoveryOutcomeUnknown()
        if (durableRecoveryHandlerOwner.isInitialized()) {
            durableRecoveryHandlerOwner.value.removeCallbacksAndMessages(null)
        }
    }

    private fun retireDurableRuntime(reason: String): Boolean {
        retireLanProxySharing()
        invalidateDurableRecoverySession()
        durableAdmission.releaseDurableOwner()
        retireUnderlaySelfHeal()
        // Fence the process-wide native lane before asynchronous cleanup can be rejected or delayed.
        durableCancellationOwner.establish(reason)
        return durableLifecycle.retire(reason)
    }

    private fun retireUnderlaySelfHeal() {
        if (physicalUnderlayRuntimeOwner.isInitialized()) physicalUnderlayRuntime.retireSelfHeal()
    }

    private fun retireDurableLedgerAndRecordCleanup(
        reason: String,
        missingCoordinatorMessage: String,
    ) {
        val retired = instanceComposition.requireCapability(missingCoordinatorMessage)
            .nativeRuntimeLedger
            .retire(reason)
        if (retired) {
            durableRetirementCompletion.recordLedgerRetired()
        } else {
            // Replacement committed a newer exact Service generation. The predecessor must still
            // release its physical resources, but must never checkpoint through its stale ledger.
            durableRetirementCompletion.recordLedgerSuperseded()
        }
    }

    /** An unadmitted instance owns at most its provisional foreground; cleanup never blocks teardown. */
    private fun scheduleUnadmittedForegroundCleanup(reason: String) {
        when (val admission = unadmittedForegroundCleanup.schedule(reason)) {
            null -> recordEvent("unadmitted foreground cleanup had no pending generation: $reason")
            is AndroidVpnServiceCleanupAdmission.Accepted ->
                recordEvent(
                    "unadmitted foreground cleanup accepted task=${admission.ticket.taskID}: $reason",
                )
            is AndroidVpnServiceCleanupAdmission.Coalesced ->
                recordEvent(
                    "unadmitted foreground cleanup coalesced task=${admission.owner.taskID}: $reason",
                )
            is AndroidVpnServiceCleanupAdmission.Rejected -> Unit
        }
    }

    private fun reportUnadmittedForegroundCleanupTerminal(
        reason: String,
        terminal: AndroidVpnServiceCleanupTerminal,
    ) {
        val message = AndroidRuntimeApplyOutcome.sanitizeError(
            "unadmitted foreground cleanup ${terminal.kind}: $reason; ${terminal.detail}",
        )
        if (terminal.kind == AndroidVpnServiceCleanupTerminalKind.Succeeded) {
            NetpilotLog.d(TAG, message)
        } else {
            NetpilotLog.e(TAG, message)
        }
        recordEvent(message)
    }

    private fun durableLogicalCleanupFailure(
        message: String,
        failures: List<Throwable>,
    ): IllegalStateException {
        require(failures.isNotEmpty()) { "durable logical cleanup failure evidence is absent" }
        return IllegalStateException(message, failures.first()).also { aggregate ->
            failures.drop(1).forEach(aggregate::addSuppressed)
        }
    }

    private fun reportDurableRetirementTerminal(
        terminal: AndroidVpnServiceCleanupTerminal,
    ) {
        val message = AndroidRuntimeApplyOutcome.sanitizeError(
            "durable retirement cleanup ${terminal.kind}: ${terminal.detail}",
        )
        if (terminal.kind == AndroidVpnServiceCleanupTerminalKind.Succeeded) {
            NetpilotLog.d(TAG, message)
            recordEvent(message)
            return
        }
        NetpilotLog.e(TAG, message)
        recordEvent(message)
        if (terminal.requiresProcessRestart) {
            AndroidNetpilotTunnelNativeWorker.markRestartRequired(message)
            durableRetirementProcessReplacement.request(message)
        }
    }

    private fun cleanupReplacedServiceOnActor() {
        retireFrameworkNotificationReplay()
        val precommitted = durableReplacementRetirementRequired.getAndSet(false)
        if (durableAdmission.close() || precommitted) {
            retireDurableRuntime(DURABLE_REPLACEMENT_RETIREMENT_REASON)
        }
    }

    /**
     * Synchronously closes every old-generation ingress before the process owner commits its
     * replacement. This barrier never schedules Store, framework-stop, or physical cleanup work;
     * [cleanupReplacedServiceOnActor] starts that work only after the new owner is visible.
     */
    private fun fenceDurableOwnershipForReplacement() {
        retireLanProxySharing()
        val admitted = durableAdmission.close()
        invalidateDurableRecoverySession()
        retireUnderlaySelfHeal()
        durableReplacementRetirementRequired.set(admitted)
        if (admitted) {
            durableLifecycle.fenceIngress(DURABLE_REPLACEMENT_RETIREMENT_REASON)
            durableCancellationOwner.establish(DURABLE_REPLACEMENT_RETIREMENT_REASON)
        }
        retireFrameworkNotificationReplay()
    }

    private fun cleanupDestroyedServiceOnActor() {
        retireFrameworkNotificationReplay()
        if (durableAdmission.close()) {
            retireDurableRuntime("durable VPN service instance destroyed")
        }
    }

    private fun retireFrameworkNotificationReplay() {
        synchronized(notificationIdleLock) {
            notificationIdleRetired = true
            setNotificationIdleRequest(null)
        }
        if (frameworkHostOwner.isInitialized()) {
            frameworkHostOwner.value.retireNotificationReplay()
        }
    }

    private fun handleCommandServerStop() {
        val reason = "Mihomo stopped outside the durable Host command"
        val dispatched = AndroidNetpilotTunnelTransitions.dispatch(
            name = "command-server-stop",
            onAcceptedFailure = { terminal ->
                retireAfterExternalStop(
                    "accepted transition failed command-server stop: ${terminal.kind.name}",
                )
            },
        ) {
            retireAfterExternalStop(reason)
        }
        if (!dispatched) {
            retireAfterExternalStop("transition owner rejected command-server stop")
        }
    }

    private fun retireAfterExternalStop(reason: String) {
        if (activeService === this && durableAdmission.admitted) {
            NetpilotLog.w(TAG, "stop source: $reason")
            recordEvent("stop source: $reason")
            retireDurableRuntime(reason)
            stopSelf()
        }
    }

    private fun handleRuntimeMonitorDisconnected(failure: AndroidRuntimeMonitorFailure) {
        val handle = commandServerCoordinator.currentHandle()
        if (handle != null && runtimeMonitorCoordinator.isCurrent(failure.lease)) {
            lanProxyController.onVpnStopped(this, handle.lanProxySessionID)
        }
        val dispatched = AndroidNetpilotTunnelTransitions.dispatch(
            name = "runtime-monitor-disconnected",
            onAcceptedFailure = { terminal ->
                claimAndRetireDisconnectedRuntimeMonitor(
                    failure,
                    "accepted transition failed runtime-monitor disconnect: " +
                        terminal.kind.name,
                )
            },
        ) {
            claimAndRetireDisconnectedRuntimeMonitor(
                failure,
                "durable runtime monitor disconnected: ${failure.message}",
            )
        }
        if (!dispatched) {
            claimAndRetireDisconnectedRuntimeMonitor(
                failure,
                "transition owner rejected runtime-monitor disconnect",
            )
        }
    }

    /** Exact claim keeps actor failure delivery and the normal actor path mutually exclusive. */
    private fun claimAndRetireDisconnectedRuntimeMonitor(
        failure: AndroidRuntimeMonitorFailure,
        reason: String,
    ) {
        val claim = runtimeMonitorCoordinator.claimFailureAndStop(failure.lease) ?: return
        val claimed = claim.detached
        claim.stopFailure?.let { stopFailure ->
            val detail =
                "claimed runtime monitor connection could not prove thread exit: " +
                    (stopFailure.message ?: stopFailure.javaClass.simpleName)
            AndroidNetpilotTunnelNativeWorker.markRestartRequired(detail)
            NetpilotLog.e(TAG, detail, stopFailure)
            recordEvent(detail)
        }
        if (claimed.lease.sessionRef == null) return
        if (activeService === this && durableAdmission.admitted) {
            recordEvent(reason)
            retireDurableRuntime(reason)
            stopSelf()
        }
    }

    internal fun confirmsNativeRuntimeOwner(ref: AndroidTunnelSessionRef): Boolean =
        platformOwnershipFence.confirmsCurrentOwner {
            durableNativeRuntimeOwner.isInitialized() && durableNativeRuntime.confirmsOwner(ref)
        }

    internal fun volatilePhysicalUnderlaySnapshot(): AndroidVpnPhysicalUnderlayRuntimeSnapshot =
        if (physicalUnderlayRuntimeOwner.isInitialized()) {
            physicalUnderlayRuntime.snapshot()
        } else {
            AndroidVpnPhysicalUnderlayRuntimeSnapshot.EMPTY
        }

    internal fun requestRoutePlanSnapshotRefreshFromProcess(
        expectedLease: AndroidVpnServiceOwnerLease,
        profileID: String,
        expectedStateVersion: AndroidCoreStateVersion,
    ): Boolean {
        val before = instanceComposition.snapshot()
        if (before.ownerLease != expectedLease || activeService !== this) return false
        val accepted = runtimeMonitorCoordinator.requestRoutePlanSnapshotRefresh(
            profileID,
            expectedStateVersion,
        )
        val after = instanceComposition.snapshot()
        return accepted && after.ownerLease == expectedLease && activeService === this
    }

    internal fun applySelectorGroupSelectionFromProcess(
        expectedLease: AndroidVpnServiceOwnerLease,
        expectedSession: AndroidTunnelSessionRef,
        command: app.netpilot.contract.v1.SetSelectorGroupSelectionRequest,
    ): Boolean {
        if (instanceComposition.snapshot().ownerLease != expectedLease || activeService !== this) return false
        val applied = runtimeMonitorCoordinator.applySelectorGroupSelection(expectedSession, command)
        return applied && instanceComposition.snapshot().ownerLease == expectedLease && activeService === this
    }

    internal fun readLiveSelectorGroupsFromProcess(
        expectedLease: AndroidVpnServiceOwnerLease,
        profileID: String,
    ): ReadLiveSelectorGroupsResponse {
        if (instanceComposition.snapshot().ownerLease != expectedLease || activeService !== this) {
            return ReadLiveSelectorGroupsResponse.getDefaultInstance()
        }
        return runtimeMonitorCoordinator.readLiveSelectorGroups(profileID)
    }

    internal fun readLiveConnectionTelemetryFromProcess(
        expectedLease: AndroidVpnServiceOwnerLease, request: AndroidLiveConnectionRequest,
        expectedEpoch: String, present: (AndroidLiveConnectionTelemetry) -> Map<String, Any>,
    ): Map<String, Any>? {
        if (instanceComposition.snapshot().ownerLease != expectedLease || activeService !== this) return null
        val snapshot = runtimeMonitorCoordinator.readLiveConnectionTelemetry(request, expectedEpoch, present)
        return snapshot.takeIf { instanceComposition.snapshot().ownerLease == expectedLease && activeService === this }
    }

    internal fun resolveLiveConnectionIdFromProcess(
        expectedLease: AndroidVpnServiceOwnerLease,
        request: AndroidLiveConnectionRequest,
        producerEpoch: String,
        observationId: String,
    ): String? {
        if (instanceComposition.snapshot().ownerLease != expectedLease || activeService !== this) return null
        val id = runtimeMonitorCoordinator.resolveLiveConnectionId(request, producerEpoch, observationId)
        return id.takeIf { instanceComposition.snapshot().ownerLease == expectedLease && activeService === this }
    }

    internal fun closeAllConnectionsFromProcess(
        expectedLease: AndroidVpnServiceOwnerLease, request: AndroidLiveConnectionRequest,
        ownerEpoch: String,
    ): AndroidCloseAllConnectionsResult {
        fun current() = processController.mayFinalize(this, expectedLease.generation) && activeService === this
        if (!current()) return AndroidCloseAllConnectionsResult.Error
        val result = runtimeMonitorCoordinator.closeAllConnections(request, ownerEpoch)
        return if (current()) result else AndroidCloseAllConnectionsResult.Error
    }

    private fun showStallHint(request: AndroidRuntimeMonitorRequest, snapshot: RuntimeConnectionSnapshot) {
        if (runtimeMonitorCoordinator.isCurrentActiveRequest(request) && isUnderlaySessionLive()) {
            stallHints.show(snapshot, instanceComposition.languageTagOr(DEFAULT_LANGUAGE_TAG))
        }
    }

    private fun setNotificationDisplayActive(active: Boolean) {
        if (!notificationLiveSpeed.setDisplayActive(active)) return
        setNotificationIdleRequest(null)
        notificationTraffic.reset()
        // A parked monitor may not produce another tick. Replace its previous
        // rate with idle on wake, unless a live tick has already taken over.
        if (active) enableNotificationLiveSpeed()
    }

    private fun sampleNotificationLiveSpeed(request: AndroidRuntimeMonitorRequest, hasActive: Boolean) {
        if (!notificationLiveSpeed.interactive || !AndroidVpnNotificationSpeedPreference.enabled(this) || !runtimeMonitorCoordinator.isCurrentActiveRequest(request)) return
        setNotificationIdleRequest(request.takeUnless { hasActive })
        // Probe on the final monitor tick too. A whole transfer can open
        // and close between snapshots, leaving no active connection.
        val now = SystemClock.elapsedRealtime()
        val speed = notificationLiveSpeed.readTrafficIfDue(now) {
            val rates = JSONObject(Mihomo.trafficRatesJSON())
            notificationTraffic.sample(
                request.observationOwnerEpoch,
                now,
                AndroidVpnNotificationSpeed(
                    rates.getLong("sessionUpload").coerceAtLeast(0),
                    rates.getLong("sessionDownload").coerceAtLeast(0),
                ),
                AndroidVpnNotificationSpeed(
                    rates.getLong("upload").coerceAtLeast(0),
                    rates.getLong("download").coerceAtLeast(0),
                ),
            )
        } ?: if (hasActive) return else AndroidVpnNotificationSpeed.Idle
        if (!offerNotificationLiveSpeed(request, speed) && !hasActive) scheduleNotificationIdleRefresh()
    }

    private fun offerNotificationLiveSpeed(
        request: AndroidRuntimeMonitorRequest,
        speed: AndroidVpnNotificationSpeed,
    ): Boolean {
        val update = notificationLiveSpeed.sample(request.observationOwnerEpoch, speed, SystemClock.elapsedRealtime())
            ?: return false
        fun settle(applied: Boolean) {
            if (notificationLiveSpeed.settle(update, applied, SystemClock.elapsedRealtime())) {
                scheduleNotificationIdleRefresh()
            }
        }
        val accepted = AndroidNetpilotTunnelTransitions.dispatch(
            name = "vpn-notification-live-speed",
            onAcceptedFailure = { settle(false) },
        ) {
            var published = false
            try {
                published = runCatching {
                    AndroidVpnNotificationSpeedPreference.enabled(this) &&
                        runtimeMonitorCoordinator.isCurrentActiveRequest(request) &&
                        notificationLiveSpeed.isPending(update) &&
                        updateNotificationSpeedSubtext(update.subtext)
                }.getOrDefault(false)
            } finally {
                settle(published)
            }
        }
        if (!accepted) settle(false)
        return accepted
    }

    private fun setNotificationIdleRequest(request: AndroidRuntimeMonitorRequest?) {
        synchronized(notificationIdleLock) {
            notificationIdleRequest = request.takeUnless { notificationIdleRetired }
            if (notificationIdleRequest == null && notificationIdleQueued) {
                notificationIdleHandler.value.removeCallbacks(notificationIdleRefresh)
                notificationIdleQueued = false
            }
        }
    }

    private fun scheduleNotificationIdleRefresh() {
        synchronized(notificationIdleLock) {
            if (notificationIdleRequest == null || notificationIdleQueued) return
            val waitMs = notificationLiveSpeed.idleDelayMs(SystemClock.elapsedRealtime()) ?: return
            notificationIdleQueued = notificationIdleHandler.value.postDelayed(notificationIdleRefresh, waitMs)
        }
    }

    // The monitor can be parked indefinitely when the preference is
    // changed. Publish the initial idle line without waking the poller.
    internal fun enableNotificationLiveSpeed() {
        AndroidNetpilotTunnelTransitions.dispatch(
            name = "enable-vpn-notification-live-speed",
            onAcceptedFailure = {},
        ) {
            runCatching {
                if (AndroidVpnNotificationSpeedPreference.enabled(this) && notificationLiveSpeed.unpublished()) {
                    updateNotificationSpeedSubtext(AndroidVpnNotificationSpeed.Idle.subtext())
                }
            }
            Unit
        }
    }

    internal fun clearNotificationLiveSpeed() {
        setNotificationIdleRequest(null)
        notificationTraffic.reset()
        // The initial line can have been rendered by a normal foreground
        // publication even when no traffic update was ever submitted.
        notificationLiveSpeed.disable()
        AndroidNetpilotTunnelTransitions.dispatch(
            name = "clear-vpn-notification-live-speed",
            onAcceptedFailure = {},
        ) {
            runCatching {
                if (!AndroidVpnNotificationSpeedPreference.enabled(this)) updateNotificationSpeedSubtext(null)
            }
            Unit
        }
    }

    private fun updateNotificationSpeedSubtext(subtext: String?): Boolean {
        var applied = false
        durableLifecycle.runIfActive {
            val target = currentNotificationStopTarget() ?: return@runIfActive
            applied = frameworkHost.updateLiveSpeed(target, subtext)
        }
        return applied
    }

    /**
     * Captures resources and their exact route while the process owner fence excludes replacement.
     */
    internal fun volatileDataPlaneEvidenceBundle(
        expectedLease: AndroidVpnServiceOwnerLease,
    ): AndroidVpnServiceDataPlaneEvidenceBundle {
        val compositionBefore = instanceComposition.snapshot()
        check(compositionBefore.ownerLease == expectedLease) {
            "diagnostic capture lost its exact VpnService owner lease"
        }
        val diagnosticResources = if (compositionBefore.capability != null) {
            // A bound recovery Service must expose revision-zero empty evidence before its first
            // native operation. Constructing this controller is side-effect free; the snapshot is
            // the proof and must not depend on whether another caller happened to initialize it.
            durableResourceController.diagnosticSnapshot()
        } else {
            null
        }
        val compositionAfter = instanceComposition.snapshot()
        check(
            compositionAfter.ownerLease == expectedLease &&
                compositionAfter.capability === compositionBefore.capability,
        ) {
            "diagnostic capture changed its exact VpnService composition"
        }
        return AndroidVpnServiceDataPlaneEvidenceBundle(
            serviceGeneration = expectedLease.generation,
            resources = diagnosticResources?.resources,
            physicalUnderlay = diagnosticResources?.physicalUnderlay,
            capturedUnixMs = System.currentTimeMillis(),
        )
    }

    internal fun volatileProcessRuntimeStatus(): AndroidVpnProcessRuntimeStatus {
        val durableOwnerConfirmed = durableNativeRuntimeOwner.isInitialized() &&
            runCatching { durableNativeRuntime.snapshotOwner() != null }.getOrDefault(false)
        val monitorActive = runtimeMonitorCoordinator.active
        val handle = commandServerCoordinator.currentHandle()
        val stage = when (val native = handle?.startStage) {
            AndroidMihomoNativeStartStage.Completed -> AndroidMihomoNativeStartStage.AwaitingMonitor.takeIf {
                !monitorActive && durableResourceControllerOwner.isInitialized() && durableResourceController.awaitingMonitor(handle)
            }
            AndroidMihomoNativeStartStage.Failed -> null
            else -> native
        }
        return AndroidVpnProcessRuntimeStatus(
            service = AndroidVpnServiceRuntimeSnapshot(
                serviceActive = true,
                tunActive = tunDevice.isOpen,
                commandServerActive = commandServerCoordinator.active,
                runtimeMonitorActive = monitorActive,
                startStage = stage,
                selfExcludedFromVpn = tunDevice.selfExcluded,
                activeTunnelSnapshotSaved = durableOwnerConfirmed,
            ),
            runtimeMonitor = if (stage == null) runtimeMonitorCoordinator.statusSnapshot() else null,
        )
    }

    /**
     * Publishes an exact durable receipt only while this same Service generation remains owner.
     * Replacement before or after the framework call is outcome-uncertain, never a retry proof.
     */
    internal fun publishDurableNotificationFromProcess(
        request: AndroidPlatformPublishNotificationRequest,
    ): AndroidPlatformNotificationPublicationResult {
        val capability = instanceComposition.capabilityOrNull() ?: return notificationOwnerUncertain(
            "VPN Service capability is unavailable for notification publication",
        )
        val lease = capability.ownerLease
        var publication: AndroidPlatformNotificationPublicationResult? = null
        val active = durableLifecycle.runIfActive {
            if (
                !durableAdmission.ownerActive ||
                activeService !== this ||
                !processController.mayFinalize(this, lease.generation)
            ) {
                publication = notificationOwnerUncertain(
                    "VPN Service owner changed before notification publication",
                )
                return@runIfActive
            }
            val result = frameworkHost.publishDurableNotification(request)
            publication = if (
                !durableAdmission.ownerActive ||
                !durableLifecycle.canPublishSuccess() ||
                activeService !== this ||
                !processController.mayFinalize(this, lease.generation)
            ) {
                notificationOwnerUncertain(
                    "VPN Service owner changed during notification publication",
                )
            } else {
                result
            }
        }
        if (!active) {
            return notificationOwnerUncertain(
                "VPN Service retired before notification publication",
            )
        }
        return checkNotNull(publication) {
            "active durable notification publication omitted its result"
        }
    }

    private fun notificationOwnerUncertain(
        detail: String,
    ) = AndroidPlatformNotificationPublicationResult.OutcomeUncertain(detail)

    /** A locator for this live foreground owner, never a Stop command capability. */
    private fun currentNotificationStopTarget(): AndroidVpnNotificationStopTarget? {
        val capability = instanceComposition.capabilityOrNull() ?: return null
        val presentation = instanceComposition.presentationFor(capability)
        if (!presentation.foregroundReady || !durableAdmission.ownerActive ||
            activeService !== this ||
            !processController.mayFinalize(this, capability.ownerLease.generation)
        ) return null
        return AndroidVpnNotificationStopTarget.active(
            capability.processComposition.repository.snapshotAuthority(),
        )
    }

    /** No new Service, Core work, command or recovery is admitted after a failed Receiver handoff. */
    internal fun rearmFailedNotificationStop(
        expectedTarget: AndroidVpnNotificationStopTarget,
    ): Boolean = AndroidNetpilotTunnelTransitions.dispatch(
        name = "rearm-failed-notification-stop",
        onAcceptedFailure = { terminal ->
            NetpilotLog.w(TAG, "notification Stop rearm did not complete", terminal.asFailure())
        },
    ) {
        if (instanceComposition.capabilityOrNull() == null) return@dispatch
        durableLifecycle.runIfActive {
            val result = frameworkHost.rearmFailedNotificationStop(expectedTarget, ::currentNotificationStopTarget)
            if (result is AndroidVpnNotificationStopRearmResult.Failed) {
                NetpilotLog.w(TAG, "notification Stop action could not be rearmed", result.failure)
            }
        }
    }

    companion object {
        private const val TAG = "NetpilotVpnService"
        private const val CHANNEL_ID = "netpilot-vpn"
        internal const val NOTIFICATION_ID = 9001
        private const val DEFAULT_LANGUAGE_TAG = "zh"
        private const val DURABLE_NATIVE_CLEANUP_TIMEOUT_MS = 5_000L
        private const val DURABLE_COMMAND_TASK_QUEUE_CAPACITY = 8
        private const val DURABLE_REPLACEMENT_RETIREMENT_REASON =
            "durable VPN service instance replaced"
        private const val DURABLE_RECOVERY_PRE_ATTACH_GRACE_MS = 1_000L
        private const val DURABLE_RECOVERY_PRE_ATTACH_POLL_MS = 100L
        private const val DURABLE_OWNER_FREE_CHECKPOINT_ATTEMPTS = 3
        private const val PROVISIONAL_NOTIFICATION_LANGUAGE_TAG = "en"
        private const val START_FOREGROUND_FAILED_LOG_MESSAGE = "startForeground failed"
        private const val START_FOREGROUND_FAILED_STATUS_PREFIX = "start foreground failed: "
        private val DURABLE_NATIVE_EFFECT_KINDS = setOf(
            AndroidHostCommandEffectKind.StartNativeTunnel,
            AndroidHostCommandEffectKind.ReloadNativeTunnel,
            AndroidHostCommandEffectKind.RollbackNativeTunnel,
            AndroidHostCommandEffectKind.StopNativeTunnel,
            AndroidHostCommandEffectKind.CleanupSupersededTunnel,
        )

    }
}
