package app.netpilot.android

import android.annotation.SuppressLint
import android.app.job.JobScheduler
import android.content.Context
import android.os.Process
import android.os.SystemClock
import androidx.work.WorkInfo
import androidx.work.WorkManager
import androidx.work.impl.WorkManagerImpl
import androidx.work.impl.model.WorkGenerationalId
import app.netpilot.contract.v1.ExecuteRequest
import app.netpilot.contract.v1.HostStateVersion
import app.netpilot.contract.v1.MutationRef
import app.netpilot.contract.v1.Operation
import app.netpilot.contract.v1.RequestEnvelope
import app.netpilot.contract.v1.StartTunnelRequest
import app.netpilot.contract.v1.TunnelSessionCursor
import app.netpilot.contract.v1.TunnelSessionExpectation
import app.netpilot.contract.v1.TunnelSessionRef
import java.io.File
import java.io.FileOutputStream
import java.security.SecureRandom
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.locks.LockSupport
import java.util.UUID
import org.json.JSONArray
import org.json.JSONObject

internal enum class NativeRuntimeProcessDeathWakeEvidenceMode(val wireValue: String) {
    StickyAuthorityRecovery("sticky_authority_recovery"),
    WorkManagerPersistent("workmanager_persistent"),
    DirectDeadlineIsolated("direct_deadline_isolated"),
    ;

    companion object {
        fun fromWireValue(value: String): NativeRuntimeProcessDeathWakeEvidenceMode =
            entries.singleOrNull { it.wireValue == value }
                ?: error("native process-death wake evidence mode is invalid")
    }
}

internal object NativeRuntimeProcessDeathWakeEvidencePolicy {
    fun additionalChecks(
        mode: NativeRuntimeProcessDeathWakeEvidenceMode,
        replacementWorkerInvoked: Boolean,
        directDeadlineInvoked: Boolean,
        verifiedStickyRecovery: Boolean,
        stickyRecoveryPrecededTerminalReceipt: Boolean,
        terminalReceiptUnixMs: Long,
        newProcessWorkerInvocationUnixMs: List<Long>,
    ): Map<String, Boolean> = when (mode) {
        NativeRuntimeProcessDeathWakeEvidenceMode.StickyAuthorityRecovery -> linkedMapOf(
            "verified_sticky_recovery_in_new_pid" to verifiedStickyRecovery,
            "sticky_recovery_preceded_terminal_receipt" to
                stickyRecoveryPrecededTerminalReceipt,
        )
        NativeRuntimeProcessDeathWakeEvidenceMode.WorkManagerPersistent -> linkedMapOf(
            "replacement_worker_invoked_in_new_pid" to replacementWorkerInvoked,
        )
        NativeRuntimeProcessDeathWakeEvidenceMode.DirectDeadlineIsolated -> linkedMapOf(
            "direct_deadline_invoked_in_new_pid" to directDeadlineInvoked,
            "terminal_before_any_new_pid_worker_invocation" to
                newProcessWorkerInvocationUnixMs.all { terminalReceiptUnixMs < it },
        )
    }
}

internal enum class NativeRuntimeProcessDeathWorkManagerIsolation {
    CancelAll,
    PreserveRequiredPair,
}

internal data class NativeRuntimeProcessDeathIsolationPlan(
    val workManagerIsolation: NativeRuntimeProcessDeathWorkManagerIsolation,
    val quiesceDeadlineWatchdog: Boolean,
)

internal object NativeRuntimeProcessDeathIsolationPolicy {
    fun plan(
        mode: NativeRuntimeProcessDeathWakeEvidenceMode,
    ): NativeRuntimeProcessDeathIsolationPlan = when (mode) {
        NativeRuntimeProcessDeathWakeEvidenceMode.StickyAuthorityRecovery ->
            NativeRuntimeProcessDeathIsolationPlan(
                workManagerIsolation =
                    NativeRuntimeProcessDeathWorkManagerIsolation.CancelAll,
                quiesceDeadlineWatchdog = true,
            )
        NativeRuntimeProcessDeathWakeEvidenceMode.WorkManagerPersistent ->
            NativeRuntimeProcessDeathIsolationPlan(
                workManagerIsolation =
                    NativeRuntimeProcessDeathWorkManagerIsolation.PreserveRequiredPair,
                quiesceDeadlineWatchdog = true,
            )
        NativeRuntimeProcessDeathWakeEvidenceMode.DirectDeadlineIsolated ->
            NativeRuntimeProcessDeathIsolationPlan(
                workManagerIsolation =
                    NativeRuntimeProcessDeathWorkManagerIsolation.CancelAll,
                quiesceDeadlineWatchdog = false,
            )
    }
}

internal object NativeRuntimeProcessDeathTerminalFence {
    fun parkForever(park: () -> Unit): Nothing {
        while (true) park()
    }
}

internal object NativeRuntimeProcessDeathStickyRecoveryEvidencePolicy {
    fun selectVerifiedCallback(
        values: List<AndroidVpnServiceVerifiedFrameworkStart>,
        expectedProcessID: Int,
    ): AndroidVpnServiceVerifiedFrameworkStart? {
        require(expectedProcessID > 0) {
            "START_STICKY recovery evidence expected process ID must be positive"
        }
        return values
            .asSequence()
            .filter { start ->
                start.processID == expectedProcessID &&
                    start.frameworkFlags == 0 &&
                    start.kind == AndroidVpnServiceVerifiedFrameworkStart.Kind.StickyRecovery
            }
            .minByOrNull(AndroidVpnServiceVerifiedFrameworkStart::recordedUnixMs)
    }
}

internal data class NativeRuntimeProcessDeathWorkState(
    val uuid: String,
    val state: String,
    val finished: Boolean,
)

internal object NativeRuntimeProcessDeathWorkManagerQuiescePolicy {
    fun requireUnfinishedSetContainsRequiredPair(
        values: List<NativeRuntimeProcessDeathWorkState>,
        exactUUID: String,
        periodicUUID: String,
    ) {
        require(exactUUID.isNotBlank() && periodicUUID.isNotBlank() && exactUUID != periodicUUID) {
            "forced WorkManager quiesce identities are invalid"
        }
        val duplicates = values.groupingBy { it.uuid }.eachCount().filterValues { it != 1 }
        check(duplicates.isEmpty()) {
            "forced WorkManager quiesce has duplicate tagged WorkInfo identities: ${duplicates.keys}"
        }
        val unfinished = values.filterNot { it.finished }
        check(unfinished.map { it.uuid }.toSet().containsAll(setOf(exactUUID, periodicUUID))) {
            "forced WorkManager quiesce unfinished set omits the required recovery pair: " +
                unfinished.map { "${it.uuid}:${it.state}" }
        }
    }

    fun unfinishedExtrasToCancel(
        values: List<NativeRuntimeProcessDeathWorkState>,
        exactUUID: String,
        periodicUUID: String,
    ): Set<String> {
        requireUnfinishedSetContainsRequiredPair(values, exactUUID, periodicUUID)
        return values
            .asSequence()
            .filterNot { it.finished }
            .map(NativeRuntimeProcessDeathWorkState::uuid)
            .filterNot { it == exactUUID || it == periodicUUID }
            .toSet()
    }

    fun requireUnfinishedSetEqualsRequiredPair(
        values: List<NativeRuntimeProcessDeathWorkState>,
        exactUUID: String,
        periodicUUID: String,
    ) {
        requireUnfinishedSetContainsRequiredPair(values, exactUUID, periodicUUID)
        val unfinished = values.filterNot { it.finished }
        check(unfinished.mapTo(mutableSetOf(), NativeRuntimeProcessDeathWorkState::uuid) ==
            setOf(exactUUID, periodicUUID)) {
            "forced WorkManager quiesce left competing unfinished WorkInfo: " +
                unfinished.map { "${it.uuid}:${it.state}" }
        }
    }

    fun requireUUIDsCancelled(
        values: List<NativeRuntimeProcessDeathWorkState>,
        requiredUUIDs: Set<String>,
    ) {
        val byUUID = values.groupBy { it.uuid }
        for (uuid in requiredUUIDs) {
            val matches = byUUID[uuid].orEmpty()
            check(matches.size == 1 && matches.single().state == "cancelled") {
                "forced WorkManager quiesce did not cancel $uuid exactly once"
            }
        }
    }

    fun requireCancelledSet(
        values: List<NativeRuntimeProcessDeathWorkState>,
        requiredUUIDs: Set<String>,
    ) {
        requireUUIDsCancelled(values, requiredUUIDs)
        val unfinished = values.filterNot { it.finished }
        check(unfinished.isEmpty()) {
            "forced WorkManager quiesce left tagged WorkInfo unfinished: " +
                unfinished.map { "${it.uuid}:${it.state}" }
        }
    }
}

/**
 * One debug-only handoff between the fenced scenario thread and the explicit freeze receiver.
 *
 * The scenario thread owns the production repository monitor while this handoff is ready. The
 * receiver only publishes a one-shot request; its returned [Runnable] releases the scenario from
 * the main looper after the BroadcastReceiver has returned its result to ActivityManager.
 */
internal data class NativeRuntimeProcessDeathHandshakeRequest(
    val unixMs: Long,
    val elapsedRealtimeMs: Long,
)

internal class NativeRuntimeProcessDeathForcedFreezeHandshake {
    private val quiesceReleased = CountDownLatch(1)
    private val freezeReleased = CountDownLatch(1)
    private var state = State.Armed
    private var quiesceRequest: NativeRuntimeProcessDeathHandshakeRequest? = null
    private var freezeRequest: NativeRuntimeProcessDeathHandshakeRequest? = null

    @Synchronized
    fun markReady() {
        check(state == State.Armed) { "forced process-death freeze handoff is not armed" }
        state = State.ReadyForQuiesce
    }

    @Synchronized
    fun prepareQuiesceRequest(nowUnixMs: Long, nowElapsedRealtimeMs: Long): Runnable {
        require(nowUnixMs > 0) { "forced process-death freeze request clock is invalid" }
        require(nowElapsedRealtimeMs > 0) {
            "forced process-death quiesce monotonic clock is invalid"
        }
        check(state == State.ReadyForQuiesce) {
            "forced recovery quiesce was requested before the repository fence became ready"
        }
        quiesceRequest = NativeRuntimeProcessDeathHandshakeRequest(
            unixMs = nowUnixMs,
            elapsedRealtimeMs = nowElapsedRealtimeMs,
        )
        state = State.QuiesceRequested
        return Runnable(::releaseQuiesceAfterReceiverReturn)
    }

    fun awaitQuiesceRequest(timeoutMs: Long): NativeRuntimeProcessDeathHandshakeRequest {
        require(timeoutMs > 0) { "forced process-death freeze wait must be positive" }
        check(quiesceReleased.await(timeoutMs, TimeUnit.MILLISECONDS)) {
            "timed out waiting for forced recovery quiesce acknowledgement"
        }
        return synchronized(this) {
            check(state == State.QuiesceReleased) {
                "forced recovery quiesce handoff was cancelled"
            }
            checkNotNull(quiesceRequest)
        }
    }

    @Synchronized
    fun markQuiesced() {
        check(state == State.QuiesceReleased) {
            "forced recovery quiesce did not complete its receiver handoff"
        }
        state = State.Quiesced
    }

    @Synchronized
    fun prepareFreezeRequest(nowUnixMs: Long, nowElapsedRealtimeMs: Long): Runnable {
        require(nowUnixMs > 0) { "forced process-death freeze request clock is invalid" }
        require(nowElapsedRealtimeMs > 0) {
            "forced process-death freeze monotonic clock is invalid"
        }
        check(state == State.Quiesced) {
            "forced process-death freeze was requested before recovery isolation quiesced"
        }
        freezeRequest = NativeRuntimeProcessDeathHandshakeRequest(
            unixMs = nowUnixMs,
            elapsedRealtimeMs = nowElapsedRealtimeMs,
        )
        state = State.FreezeRequested
        return Runnable(::releaseFreezeAfterReceiverReturn)
    }

    fun awaitFreezeRequest(timeoutMs: Long): NativeRuntimeProcessDeathHandshakeRequest {
        require(timeoutMs > 0) { "forced process-death freeze wait must be positive" }
        check(freezeReleased.await(timeoutMs, TimeUnit.MILLISECONDS)) {
            "timed out waiting for forced process-death freeze acknowledgement"
        }
        return synchronized(this) {
            check(state == State.FreezeReleased) {
                "forced process-death freeze handoff was cancelled"
            }
            checkNotNull(freezeRequest)
        }
    }

    @Synchronized
    fun cancel() {
        if (state == State.FreezeReleased || state == State.Cancelled) return
        state = State.Cancelled
        quiesceReleased.countDown()
        freezeReleased.countDown()
    }

    private fun releaseQuiesceAfterReceiverReturn() {
        synchronized(this) {
            if (state == State.Cancelled) return
            check(state == State.QuiesceRequested) {
                "forced recovery quiesce handoff was not requested"
            }
            state = State.QuiesceReleased
        }
        quiesceReleased.countDown()
    }

    private fun releaseFreezeAfterReceiverReturn() {
        synchronized(this) {
            if (state == State.Cancelled) return
            check(state == State.FreezeRequested) {
                "forced process-death freeze handoff was not requested"
            }
            state = State.FreezeReleased
        }
        freezeReleased.countDown()
    }

    private enum class State {
        Armed,
        ReadyForQuiesce,
        QuiesceRequested,
        QuiesceReleased,
        Quiesced,
        FreezeRequested,
        FreezeReleased,
        Cancelled,
    }
}

/**
 * Debug-build process boundary used by the API 29+ native-ledger death gate.
 *
 * This is deliberately not an in-process fake. It submits the same durable Host mutations as the
 * binary control.v1 boundary and observes the production SQLite proof Store. After a real native
 * Reload publishes a terminal receipt, the observer keeps the Repository monitor required by the
 * Host completion CAS and parks its arm thread forever. The host then kills the otherwise-live PID;
 * avoiding SIGSTOP keeps the death path representative across OEM process managers.
 * A replacement process must reconcile the old receipt and cold-rebuild through the production
 * outbox, Service, and native adapter graph.
 */
internal object NativeRuntimeProcessDeathProbe {
    private const val SCHEMA_VERSION = 1
    private const val SCENARIO = "native_runtime_process_death"
    // These are end-to-end debug-gate budgets: admission, durable queueing, claim, native work,
    // proof publication, Authority commit, and CAS-loss retry all fit inside them. Keep the same
    // loaded-software-emulator allowance as the production connected-test client; individual
    // native execution and recovery deadlines retain their stricter production bounds.
    private const val START_TIMEOUT_MS = 120_000L
    private const val RELOAD_TIMEOUT_MS = 120_000L
    private const val FORCED_HANDSHAKE_TIMEOUT_MS = 90_000L
    private const val POLL_INTERVAL_MS = 5L
    private const val COMMAND_TTL_MS = 300_000L

    private val scenarioStarted = AtomicBoolean(false)
    private val random = SecureRandom()

    @Volatile
    private var forcedFreezeHandshake: NativeRuntimeProcessDeathForcedFreezeHandshake? = null

    fun requestScenario(
        context: Context,
        wakeEvidenceMode: NativeRuntimeProcessDeathWakeEvidenceMode,
    ): String {
        val appContext = context.applicationContext
        check(scenarioStarted.compareAndSet(false, true)) {
            "native runtime process-death scenario is already running"
        }
        try {
            val seed = requireSeed(appContext, requireWakeEvidenceMode = false)
                .put("wake_evidence_mode", wakeEvidenceMode.wireValue)
            NativeRuntimeProcessDeathPersistentRestartSuppressionStore.clear(
                appContext.filesDir,
            )
            writeAtomically(
                File(appContext.filesDir, NativeRuntimeProcessDeathProbeReceiver.SEED_FILE_NAME),
                seed.toString(),
            )
            val handshake = NativeRuntimeProcessDeathForcedFreezeHandshake()
            forcedFreezeHandshake = handshake
            AndroidPlatformDurableRecoveryWakeDebugStore.clear(appContext)
            freezeFile(appContext).delete()
            probeFile(appContext).delete()
            Thread(
                {
                    runCatching { runScenario(appContext, handshake) }
                        .onFailure { failure ->
                            runCatching {
                                writeAtomically(
                                    freezeFile(appContext),
                                    JSONObject()
                                        .put("schema_version", SCHEMA_VERSION)
                                        .put("ok", false)
                                        .put("scenario", SCENARIO)
                                        .put("wake_evidence_mode", wakeEvidenceMode.wireValue)
                                        .put("old_pid", Process.myPid())
                                        .put(
                                            "error",
                                            AndroidRuntimeApplyOutcome.sanitizeError(
                                                failure.message ?: failure.javaClass.simpleName,
                                            ),
                                        )
                                        .toString(),
                                )
                            }
                        }
                },
                "netpilot-native-death-arm",
            ).apply {
                isDaemon = true
                start()
            }
            return "native_runtime_process_death_requested"
        } catch (failure: Throwable) {
            forcedFreezeHandshake?.cancel()
            forcedFreezeHandshake = null
            scenarioStarted.set(false)
            throw failure
        }
    }

    fun prepareForcedRecoveryQuiesce(): Runnable = checkNotNull(forcedFreezeHandshake) {
        "forced recovery quiesce handoff is not armed"
    }.prepareQuiesceRequest(
        nowUnixMs = System.currentTimeMillis(),
        nowElapsedRealtimeMs = SystemClock.elapsedRealtime(),
    )

    fun prepareForcedFreezeAfterQuiesce(): Runnable = checkNotNull(forcedFreezeHandshake) {
        "forced process-death freeze handoff is not armed"
    }.prepareFreezeRequest(
        nowUnixMs = System.currentTimeMillis(),
        nowElapsedRealtimeMs = SystemClock.elapsedRealtime(),
    )

    fun collectRecoveryEvidence(context: Context): JSONObject {
        val appContext = context.applicationContext
        val seed = requireSeed(appContext)
        val wakeEvidenceMode = seed.wakeEvidenceMode()
        val frozen = JSONObject(freezeFile(appContext).readText(Charsets.UTF_8))
        check(frozen.optBoolean("ok")) { "old-process freeze evidence is not successful" }
        check(frozen.optString("freeze_phase") == FREEZE_PHASE_FROZEN) {
            "old-process freeze evidence is not terminal"
        }
        val composition = AndroidNetpilotPlatformStateProcessRuntime.acquiredOrNull()
            ?: return notReady("production composition did not predate the read-only probe")
        val proofStore = checkNotNull(composition.nativeRuntimeProofStore) {
            "production composition omitted native runtime proof Store"
        }
        val epoch = checkNotNull(composition.nativeRuntimeProcessEpoch) {
            "production composition omitted native runtime process epoch"
        }
        val authority = composition.repository.snapshotAuthority()
        val reloadLogicalID = frozen.getString("reload_logical_id")
        val reload = authority.host.commands[reloadLogicalID]
            ?: return notReady("reload Host command is absent")
        val effect = authority.host.effectHistories[reloadLogicalID]
            ?.singleOrNull { it.kind == AndroidHostCommandEffectKind.ReloadNativeTunnel }
            ?: return notReady("reload native effect is absent")
        if (
            reload.state != AndroidHostCommandState.Committed ||
            effect.state != AndroidHostCommandEffectState.Succeeded ||
            effect.attempt != frozen.getLong("old_attempt") + 1L
        ) {
            return notReady(
                "native recovery is not committed: command=${reload.state.wireValue}, " +
                    "effect=${effect.state.wireValue}, attempt=${effect.attempt}",
            )
        }
        val proof = proofStore.readProof(effect.retainedClaim())
            ?: return notReady("recovery terminal receipt is not readable")
        val runtime = proof.state
        val receipt = proof.receipt
        val lastProof = effect.lastProof ?: return notReady("recovery Host proof is absent")
        val expectedOwner = AndroidTunnelArtifactOwner(
            checkNotNull(effect.desiredSession),
            checkNotNull(effect.desiredArtifact),
        )
        val oldKey = frozen.oldReceiptKey()
        val oldReceipt = proofStore.readReceipt(oldKey)
            ?: return notReady("old-process terminal receipt was not retained")
        val status = AndroidVpnProcessController.runtimeSnapshot()
        val oldEpoch = frozen.getString("old_process_epoch")
        val exactFence = proof.commitFence.fingerprint()
        val workerInvocations = AndroidPlatformDurableRecoveryWakeDebugStore.snapshot(appContext)
        val deadlineInvocations =
            AndroidPlatformDurableRecoveryWakeDebugStore.deadlineSnapshot(appContext)
        val oldAttempt = frozen.getLong("old_attempt")
        val workmanager = frozen.getJSONObject("workmanager")
        val oldWorkUUID = workmanager
            .getJSONArray("exact_effect_work_infos")
            .getJSONObject(0)
            .getString("uuid")
        val replacementWorkerInvocation = matchingWorkerInvocation(
            invocations = workerInvocations,
            processID = Process.myPid(),
            effectID = effect.effectID,
            nextAttempt = oldAttempt + 1L,
            excludedWorkUUID = oldWorkUUID,
        )
        val newProcessWorkerInvocationUnixMs = (0 until workerInvocations.length())
            .mapNotNull(workerInvocations::optJSONObject)
            .filter { it.optInt("pid") == Process.myPid() }
            .map { it.optLong("recorded_unix_ms") }
            .filter { it > 0 }
        val directDeadlineInvocation = (0 until deadlineInvocations.length())
            .mapNotNull(deadlineInvocations::optJSONObject)
            .firstOrNull { invocation ->
                invocation.optInt("pid") == Process.myPid() &&
                    invocation.optBoolean("rearm_confirmed") &&
                    invocation.optLong("recorded_unix_ms") in 1..receipt.recordedUnixMs
        }
        val verifiedServiceStarts =
            AndroidVpnServiceVerifiedFrameworkStartEvidence.snapshot()
        val stickyRecovery =
            NativeRuntimeProcessDeathStickyRecoveryEvidencePolicy.selectVerifiedCallback(
                values = verifiedServiceStarts,
                expectedProcessID = Process.myPid(),
            )
        val stickyRecoveryPrecededTerminalReceipt =
            stickyRecovery?.recordedUnixMs?.let { it < receipt.recordedUnixMs } == true
        val persistentWakeKind = when (wakeEvidenceMode) {
            NativeRuntimeProcessDeathWakeEvidenceMode.StickyAuthorityRecovery ->
                "sticky_authority_recovery"
            NativeRuntimeProcessDeathWakeEvidenceMode.WorkManagerPersistent ->
                "workmanager_persistent"
            NativeRuntimeProcessDeathWakeEvidenceMode.DirectDeadlineIsolated -> "direct_deadline"
        }
        val persistentWakeWorkUUID = when (wakeEvidenceMode) {
            NativeRuntimeProcessDeathWakeEvidenceMode.StickyAuthorityRecovery -> null
            NativeRuntimeProcessDeathWakeEvidenceMode.WorkManagerPersistent ->
                replacementWorkerInvocation?.optString("work_uuid")?.takeIf(String::isNotBlank)
            NativeRuntimeProcessDeathWakeEvidenceMode.DirectDeadlineIsolated -> null
        }
        val checks = linkedMapOf(
            "new_pid" to (Process.myPid() != frozen.getInt("old_pid")),
            "new_process_epoch" to (epoch.value != oldEpoch),
            "runtime_epoch" to (runtime.processEpoch == epoch),
            "receipt_epoch" to (receipt.key.processEpoch == epoch),
            "receipt_key_rotated" to (receipt.key != oldKey),
            "attempt_advanced" to (receipt.key.attempt == oldKey.attempt + 1L),
            "lease_owner" to (effect.leaseOwner == epoch.leaseOwner()),
            "foreground_ready" to
                (runtime.lifecycle == AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady),
            "runtime_stable" to runtime.stable,
            "service_generation" to
                (runtime.serviceGeneration != null &&
                    runtime.serviceGeneration == receipt.key.serviceGeneration),
            "observed_owner" to (runtime.observedOwner == expectedOwner),
            "terminal_receipt" to
                (receipt.phase == AndroidPlatformNativeRuntimeReceiptPhase.Succeeded),
            "receipt_owner" to (receipt.outcomeOwner == expectedOwner),
            "verified_recovery" to (receipt.recoveryAuthorizationFingerprint != null),
            "host_proof" to
                (lastProof.outcome == AndroidHostCommandEffectProofOutcome.Succeeded &&
                    lastProof.claimFingerprint == receipt.key.claimFingerprint &&
                    lastProof.externalWitnessID == receipt.externalWitnessID),
            "commit_fence" to (lastProof.nativeRuntimeFenceFingerprint == exactFence),
            "revision_monotonic" to
                (runtime.resourceRevision > frozen.getLong("old_resource_revision")),
            "old_receipt_retained" to
                (oldReceipt.phase == AndroidPlatformNativeRuntimeReceiptPhase.Succeeded &&
                    oldReceipt.key.processEpoch.value == oldEpoch),
            "service_running" to
                (status.hostRuntimeActive == true && status.ingressActive == true),
        )
        checks.putAll(
            NativeRuntimeProcessDeathWakeEvidencePolicy.additionalChecks(
                mode = wakeEvidenceMode,
                replacementWorkerInvoked = replacementWorkerInvocation != null,
                directDeadlineInvoked = directDeadlineInvocation != null,
                verifiedStickyRecovery = stickyRecovery != null,
                stickyRecoveryPrecededTerminalReceipt =
                    stickyRecoveryPrecededTerminalReceipt,
                terminalReceiptUnixMs = receipt.recordedUnixMs,
                newProcessWorkerInvocationUnixMs = newProcessWorkerInvocationUnixMs,
            ),
        )
        val ok = checks.values.all { it }
        return JSONObject()
            .put("schema_version", SCHEMA_VERSION)
            .put("ok", ok)
            .put("scenario", SCENARIO)
            .put("wake_evidence_mode", wakeEvidenceMode.wireValue)
            .put("profile_id", seed.getString("profile_id"))
            .put("old_pid", frozen.getInt("old_pid"))
            .put("new_pid", Process.myPid())
            .put("old_process_epoch", oldEpoch)
            .put("new_process_epoch", epoch.value)
            .put("probe_used_preexisting_composition", true)
            .put("probe_published_unix_ms", System.currentTimeMillis())
            .put("old_receipt", receiptJSON(oldReceipt))
            .put("new_receipt", receiptJSON(receipt))
            .put("runtime", runtimeJSON(runtime))
            .put("host_effect", effectJSON(effect))
            .put("commit_fence_fingerprint", exactFence)
            .put("persistent_wake_kind", persistentWakeKind)
            .put(
                "persistent_wake_work_uuid",
                persistentWakeWorkUUID ?: JSONObject.NULL,
            )
            .put(
                "verified_service_start_callbacks",
                verifiedServiceStartArray(verifiedServiceStarts),
            )
            .put(
                "sticky_recovery",
                stickyRecovery?.let(::verifiedServiceStartJSON) ?: JSONObject.NULL,
            )
            .put("durable_recovery_worker_invocations", workerInvocations)
            .put("durable_recovery_deadline_invocations", deadlineInvocations)
            .put("checks", JSONObject(checks as Map<*, *>))
            .put("status", selectedStatus(status))
            .also { evidence ->
                if (!ok) evidence.put("error", "native runtime recovery invariants are incomplete")
            }
    }

    fun publishRecoveryEvidence(context: Context): JSONObject =
        runCatching { collectRecoveryEvidence(context.applicationContext) }
            .getOrElse { failure ->
                notReady(
                    AndroidRuntimeApplyOutcome.sanitizeError(
                        failure.message ?: failure.javaClass.simpleName,
                    ),
                )
            }
            .also { evidence ->
                writeAtomically(probeFile(context.applicationContext), evidence.toString())
            }

    fun cleanup(context: Context) {
        val appContext = context.applicationContext
        forcedFreezeHandshake?.cancel()
        forcedFreezeHandshake = null
        scenarioStarted.set(false)
        freezeFile(appContext).delete()
        probeFile(appContext).delete()
        File(
            appContext.filesDir,
            NativeRuntimeProcessDeathKillReceiver.EVIDENCE_FILE_NAME,
        ).delete()
        File(appContext.filesDir, NativeRuntimeProcessDeathProbeReceiver.SEED_FILE_NAME).delete()
        NativeRuntimeProcessDeathPersistentRestartSuppressionStore.clear(appContext.filesDir)
        AndroidPlatformDurableRecoveryWakeDebugStore.clear(appContext)
    }

    private fun runScenario(
        context: Context,
        forcedHandshake: NativeRuntimeProcessDeathForcedFreezeHandshake,
    ) {
        val seed = requireSeed(context)
        val wakeEvidenceMode = seed.wakeEvidenceMode()
        val composition = AndroidNetpilotPlatformStateProcessRuntime.acquire(context)
        val proofStore = checkNotNull(composition.nativeRuntimeProofStore)
        val epoch = checkNotNull(composition.nativeRuntimeProcessEpoch)
        val providers = composition.providerBoundary.controlV1PlatformStateBundle(
            runtimeTunnelStatus = { AndroidVpnProcessController.runtimeSnapshot() },
            nativeRuntimeConfirmed = AndroidVpnProcessController::hasRuntimeSession,
        )
        val initial = composition.repository.snapshotAuthority()
        val initialStopped = checkNotNull(initial.tunnelSession) {
            "native process-death seed omitted the production-established canonical stopped fence"
        }
        check(
            initialStopped.phase == AndroidTunnelSessionPhase.Stopped &&
                initialStopped.config == null && initialStopped.configHash == null &&
                initialStopped.profileID == null && initial.corruptTunnelSnapshot == null,
        ) {
            "native process-death gate requires the canonical stopped authority: " +
                "session=${initialStopped.phase.wireValue}, " +
                "corrupt=${initial.corruptTunnelSnapshot != null}"
        }
        val startLogicalID = submitStart(
            providers.mutations,
            initial,
            seed.getString("profile_id"),
        )
        waitForAuthority(composition, START_TIMEOUT_MS) { authority ->
            authority.host.commands[startLogicalID]?.state == AndroidHostCommandState.Committed &&
                authority.tunnelSession?.phase == AndroidTunnelSessionPhase.Active &&
                authority.host.effectHistories[startLogicalID]
                    ?.any { effect ->
                        effect.kind == AndroidHostCommandEffectKind.StartNativeTunnel &&
                            effect.state == AndroidHostCommandEffectState.Succeeded
                    } == true &&
                proofStore.readRuntime()?.let { runtime ->
                    runtime.processEpoch == epoch && runtime.stable &&
                        runtime.lifecycle ==
                        AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady &&
                        runtime.observedOwner != null
                } == true
        }
        val reloadLogicalID = NativeRuntimeProcessDeathRoutingMutation
            .stageStructuralReload(context, seed.getString("profile_id"))
            .logicalID
        freezeTerminalBeforeHostCommit(
            context = context,
            composition = composition,
            reloadLogicalID = reloadLogicalID,
            wakeEvidenceMode = wakeEvidenceMode,
            forcedHandshake = forcedHandshake,
        )
    }

    private fun submitStart(
        mutations: AndroidControlV1PlatformHostMutationOperations,
        authority: AndroidPlatformStateAuthority,
        profileID: String,
    ): String {
        val execute = ExecuteRequest.newBuilder()
            .setStartTunnel(
                StartTunnelRequest.newBuilder()
                    .setExpectedHostStateVersion(authority.hostStateVersion.protoVersion())
                    .setExpectedTunnel(
                        TunnelSessionExpectation.newBuilder().setSession(
                            checkNotNull(authority.tunnelSession).let { session ->
                                AndroidTunnelSessionCursor(
                                    session.ref,
                                    session.revision,
                                    session.updatedAt,
                                ).protoCursor()
                            },
                        ),
                    )
                    .setProfileId(profileID)
                    .setSmartRouting(true),
            )
            .build()
        return submitMutation(mutations, execute, Operation.OPERATION_START_TUNNEL)
    }

    private fun submitMutation(
        mutations: AndroidControlV1PlatformHostMutationOperations,
        execute: ExecuteRequest,
        operation: Operation,
    ): String {
        val now = System.currentTimeMillis()
        val expires = Math.addExact(now, COMMAND_TTL_MS)
        val canonical = AndroidControlV1HostCommandCanonicalizer.canonicalize(execute)
        val nonce = ByteArray(16).also(random::nextBytes).joinToString("") { byte ->
            (byte.toInt() and 0xff).toString(16).padStart(2, '0')
        }
        val logicalID = "m1:$now:$expires:$nonce"
        mutations.execute(
            RequestEnvelope.newBuilder()
                .setRequestId("native-death-$nonce")
                .setExecute(execute)
                .setMutationRef(
                    MutationRef.newBuilder()
                        .setLogicalId(logicalID)
                        .setOperation(operation)
                        .setPayloadFingerprint(canonical.fingerprint)
                        .setCreatedUnixMs(now)
                        .setExpiresUnixMs(expires),
                )
                .build(),
        )
        return logicalID
    }

    private fun freezeTerminalBeforeHostCommit(
        context: Context,
        composition: AndroidPlatformStateProcessComposition,
        reloadLogicalID: String,
        wakeEvidenceMode: NativeRuntimeProcessDeathWakeEvidenceMode,
        forcedHandshake: NativeRuntimeProcessDeathForcedFreezeHandshake,
    ): Nothing {
        val store = checkNotNull(composition.nativeRuntimeProofStore)
        val epoch = checkNotNull(composition.nativeRuntimeProcessEpoch)
        val deadlineElapsedMs = SystemClock.elapsedRealtime() + RELOAD_TIMEOUT_MS
        while (SystemClock.elapsedRealtime() < deadlineElapsedMs) {
            val runtime = store.readRuntime()
            val key = runtime?.activeReceiptKey
            if (
                key?.kind == AndroidHostCommandEffectKind.ReloadNativeTunnel &&
                store.readReceipt(key)?.phase ==
                AndroidPlatformNativeRuntimeReceiptPhase.Dispatching
            ) {
                synchronized(composition.repository) {
                    val claimed = composition.repository.snapshotAuthority()
                        .host.effectHistories[reloadLogicalID]
                        ?.singleOrNull { effect ->
                            effect.effectID == key.effectID &&
                                effect.kind == AndroidHostCommandEffectKind.ReloadNativeTunnel
                        }
                    check(claimed?.state == AndroidHostCommandEffectState.Claimed) {
                        "reload effect settled before the process-death fence was acquired"
                    }
                    check(claimed.leaseOwner == epoch.leaseOwner()) {
                        "reload claim is not owned by the old process epoch"
                    }
                    while (SystemClock.elapsedRealtime() < deadlineElapsedMs) {
                        val terminal = store.readProof(key)
                        if (terminal != null) {
                            check(
                                terminal.receipt.phase ==
                                    AndroidPlatformNativeRuntimeReceiptPhase.Succeeded,
                            ) {
                                "physical reload ended as ${terminal.receipt.phase.wireValue}"
                            }
                            val expectedOwner = AndroidTunnelArtifactOwner(
                                checkNotNull(claimed.desiredSession),
                                checkNotNull(claimed.desiredArtifact),
                            )
                            check(terminal.state.observedOwner == expectedOwner) {
                                "terminal reload receipt did not publish the exact desired owner"
                            }
                            check(
                                terminal.state.processEpoch == epoch &&
                                    terminal.state.lifecycle ==
                                    AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady &&
                                    terminal.state.stable,
                            ) { "old native runtime is not one stable foreground owner" }
                            val stillClaimed = composition.repository.snapshotAuthority()
                                .host.effectHistories[reloadLogicalID]
                                ?.singleOrNull { it.effectID == key.effectID }
                            check(stillClaimed?.state == AndroidHostCommandEffectState.Claimed) {
                                "Host completion crossed the debug process-death fence"
                            }
                            val armedWork = requireArmedRecoveryWorkEvidence(
                                context = context,
                                effectID = key.effectID,
                            )
                            val oldProcessIdentity = requireNotNull(
                                NativeRuntimeProcessIdentityReader.read(Process.myPid()),
                            ) { "cannot capture the fenced old process identity" }
                            check(oldProcessIdentity.processName == context.packageName) {
                                "fenced runtime is not the default application process"
                            }
                            val evidence = JSONObject()
                                .put("schema_version", SCHEMA_VERSION)
                                .put("ok", true)
                                .put("scenario", SCENARIO)
                                .put("wake_evidence_mode", wakeEvidenceMode.wireValue)
                                .put("old_pid", Process.myPid())
                                .put(
                                    "old_process_start_ticks",
                                    oldProcessIdentity.startTicks,
                                )
                                .put("old_process_epoch", epoch.value)
                                .put("reload_logical_id", reloadLogicalID)
                                .put("old_host_effect_state", stillClaimed.state.wireValue)
                                .put("old_attempt", key.attempt)
                                .put("old_lease_owner", stillClaimed.leaseOwner)
                                .put("old_lease_until_unix_ms", stillClaimed.leaseUntilUnixMs)
                                .put("old_resource_revision", terminal.state.resourceRevision)
                                .put("old_runtime_lifecycle", terminal.state.lifecycle.wireValue)
                                .put("old_runtime_stable", terminal.state.stable)
                                .put("old_observed_owner", ownerJSON(terminal.state.observedOwner))
                                .put("old_receipt", receiptJSON(terminal.receipt))
                                .put(
                                    "old_commit_fence_fingerprint",
                                    terminal.commitFence.fingerprint(),
                                )
                                .put("workmanager", armedWork.json)
                            val persistentRestartSuppressionMode = when (wakeEvidenceMode) {
                                NativeRuntimeProcessDeathWakeEvidenceMode.StickyAuthorityRecovery ->
                                    null
                                NativeRuntimeProcessDeathWakeEvidenceMode.WorkManagerPersistent,
                                NativeRuntimeProcessDeathWakeEvidenceMode.DirectDeadlineIsolated,
                                -> wakeEvidenceMode.wireValue
                            }
                            persistentRestartSuppressionMode?.let { expectedWakeEvidenceMode ->
                                evidence.put(
                                    "persistent_restart_suppression",
                                    NativeRuntimeProcessDeathPersistentRestartSuppressionStore
                                        .requireOldProcessSuppression(
                                            contextFilesDir = context.filesDir,
                                            expectedOldPID = Process.myPid(),
                                            expectedWakeEvidenceMode =
                                                expectedWakeEvidenceMode,
                                        ),
                                )
                            }
                            val isolationPlan =
                                NativeRuntimeProcessDeathIsolationPolicy.plan(wakeEvidenceMode)
                            val quiesceReadyUnixMs = System.currentTimeMillis()
                            val quiesceReadyElapsedRealtimeMs = SystemClock.elapsedRealtime()
                            forcedHandshake.markReady()
                            evidence
                                .put("freeze_phase", FREEZE_PHASE_READY_FOR_QUIESCE)
                                .put(
                                    "quiesce_ready_unix_ms",
                                    quiesceReadyUnixMs,
                                )
                                .put(
                                    "quiesce_ready_elapsed_realtime_ms",
                                    quiesceReadyElapsedRealtimeMs,
                                )
                            writeAtomically(freezeFile(context), evidence.toString())
                            val quiesceRequest = forcedHandshake.awaitQuiesceRequest(
                                FORCED_HANDSHAKE_TIMEOUT_MS,
                            )
                            val workManagerQuiesce =
                                if (
                                    isolationPlan.workManagerIsolation ==
                                    NativeRuntimeProcessDeathWorkManagerIsolation.CancelAll
                                ) {
                                    quiesceRecoveryWorkManager(
                                        context = context,
                                        armedWork = armedWork,
                                        quiesceRequest = quiesceRequest,
                                    )
                                } else {
                                    null
                                }
                            val workManagerCompetingQuiesce =
                                if (
                                    isolationPlan.workManagerIsolation ==
                                    NativeRuntimeProcessDeathWorkManagerIsolation
                                        .PreserveRequiredPair
                                ) {
                                    quiesceCompetingRecoveryWorkManager(
                                        context = context,
                                        armedWork = armedWork,
                                        quiesceRequest = quiesceRequest,
                                    )
                                } else {
                                    null
                                }
                            val deadlineWatchdogQuiesce =
                                if (isolationPlan.quiesceDeadlineWatchdog) {
                                    quiesceDeadlineWatchdog(
                                        context = context,
                                        quiesceRequest = quiesceRequest,
                                    )
                                } else {
                                    null
                                }
                            val quiescedUnixMs = System.currentTimeMillis()
                            val quiescedElapsedRealtimeMs = SystemClock.elapsedRealtime()
                            forcedHandshake.markQuiesced()
                            evidence
                                .put("freeze_phase", FREEZE_PHASE_QUIESCED)
                                .put(
                                    "quiesce_action_requested_unix_ms",
                                    quiesceRequest.unixMs,
                                )
                                .put(
                                    "quiesce_action_requested_elapsed_realtime_ms",
                                    quiesceRequest.elapsedRealtimeMs,
                                )
                                .put("quiesced_unix_ms", quiescedUnixMs)
                                .put(
                                    "quiesced_elapsed_realtime_ms",
                                    quiescedElapsedRealtimeMs,
                                )
                            workManagerQuiesce?.let { value ->
                                evidence.put("workmanager_quiesce", value)
                            }
                            workManagerCompetingQuiesce?.let { value ->
                                evidence.put("workmanager_competing_quiesce", value)
                            }
                            deadlineWatchdogQuiesce?.let { value ->
                                evidence.put("deadline_watchdog_quiesce", value)
                            }
                            writeAtomically(freezeFile(context), evidence.toString())
                            val freezeRequest = forcedHandshake.awaitFreezeRequest(
                                FORCED_HANDSHAKE_TIMEOUT_MS,
                            )
                            when (isolationPlan.workManagerIsolation) {
                                NativeRuntimeProcessDeathWorkManagerIsolation.CancelAll ->
                                    revalidateQuiescedRecoveryWorkManager(
                                        context = context,
                                        armedWork = armedWork,
                                    )
                                NativeRuntimeProcessDeathWorkManagerIsolation
                                    .PreserveRequiredPair ->
                                    revalidateIsolatedRecoveryWorkManagerPair(
                                        context = context,
                                        armedWork = armedWork,
                                    )
                            }
                            if (isolationPlan.quiesceDeadlineWatchdog) {
                                revalidateQuiescedDeadlineWatchdog(context)
                            } else {
                                revalidateArmedDeadlineWatchdog(context)
                            }
                            val frozenUnixMs = System.currentTimeMillis()
                            val frozenElapsedRealtimeMs = SystemClock.elapsedRealtime()
                            evidence
                                .put("freeze_phase", FREEZE_PHASE_FROZEN)
                                .put(
                                    "freeze_action_requested_unix_ms",
                                    freezeRequest.unixMs,
                                )
                                .put(
                                    "freeze_action_requested_elapsed_realtime_ms",
                                    freezeRequest.elapsedRealtimeMs,
                                )
                                .put("frozen_unix_ms", frozenUnixMs)
                                .put(
                                    "frozen_elapsed_realtime_ms",
                                    frozenElapsedRealtimeMs,
                                )
                            writeAtomically(freezeFile(context), evidence.toString())
                            NativeRuntimeProcessDeathTerminalFence.parkForever {
                                LockSupport.park()
                            }
                        }
                        Thread.sleep(1)
                    }
                    error("timed out waiting for the physical reload terminal receipt")
                }
            }
            Thread.sleep(POLL_INTERVAL_MS)
        }
        error("timed out waiting for a dispatching native Reload receipt")
    }

    private fun waitForAuthority(
        composition: AndroidPlatformStateProcessComposition,
        timeoutMs: Long,
        ready: (AndroidPlatformStateAuthority) -> Boolean,
    ): AndroidPlatformStateAuthority {
        val deadlineElapsedMs = SystemClock.elapsedRealtime() + timeoutMs
        var latest = composition.repository.snapshotAuthority()
        while (SystemClock.elapsedRealtime() < deadlineElapsedMs) {
            latest = composition.repository.snapshotAuthority()
            if (ready(latest)) return latest
            Thread.sleep(25)
        }
        error("timed out waiting for durable Start completion at ${latest.hostStateVersion}")
    }

    private fun requireSeed(
        context: Context,
        requireWakeEvidenceMode: Boolean = true,
    ): JSONObject {
        val file = File(context.filesDir, NativeRuntimeProcessDeathProbeReceiver.SEED_FILE_NAME)
        require(file.isFile) { "native runtime process-death seed is missing" }
        return JSONObject(file.readText(Charsets.UTF_8)).also { seed ->
            require(seed.optString("scenario") == SCENARIO) {
                "seed does not select the native runtime process-death scenario"
            }
            if (requireWakeEvidenceMode) seed.wakeEvidenceMode()
        }
    }

    private fun JSONObject.wakeEvidenceMode(): NativeRuntimeProcessDeathWakeEvidenceMode =
        NativeRuntimeProcessDeathWakeEvidenceMode.fromWireValue(getString("wake_evidence_mode"))

    private fun AndroidHostCommandEffect.retainedClaim(): AndroidHostCommandEffectClaim =
        AndroidHostCommandEffectClaim(
            effectID = effectID,
            ordinal = ordinal,
            commandRef = commandRef,
            kind = kind,
            attempt = attempt,
            leaseOwner = checkNotNull(leaseOwner),
            leaseUntilUnixMs = checkNotNull(leaseUntilUnixMs),
            targetSession = targetSession,
            desiredSession = desiredSession,
            desiredArtifact = desiredArtifact,
            appliedArtifact = appliedArtifact,
            cleanupTarget = cleanupTarget,
        )

    private fun JSONObject.oldReceiptKey(): AndroidPlatformNativeRuntimeReceiptKey {
        val value = getJSONObject("old_receipt").getJSONObject("key")
        return AndroidPlatformNativeRuntimeReceiptKey(
            effectID = value.getString("effect_id"),
            attempt = value.getLong("attempt"),
            claimFingerprint = value.getString("claim_fingerprint"),
            kind = AndroidHostCommandEffectKind.entries.single {
                it.wireValue == value.getString("kind")
            },
            processEpoch = AndroidPlatformNativeRuntimeProcessEpoch(
                value.getString("process_epoch"),
            ),
            serviceGeneration = value.getLong("service_generation"),
        )
    }

    private data class ArmedRecoveryWorkEvidence(
        val json: JSONObject,
        val exactUUID: String,
        val periodicUUID: String,
        var requiredSystemJobs: RequiredRecoverySystemJobs? = null,
    )

    private data class RequiredRecoverySystemJob(
        val workUUID: String,
        val generation: Int,
        val jobID: Int,
    )

    private data class RequiredRecoverySystemJobs(
        val namespace: String,
        val exact: RequiredRecoverySystemJob,
        val periodic: RequiredRecoverySystemJob,
    ) {
        fun json(): JSONObject = JSONObject()
            .put("namespace", namespace)
            .put("exact", exact.json())
            .put("periodic", periodic.json())

        private fun RequiredRecoverySystemJob.json(): JSONObject = JSONObject()
            .put("work_uuid", workUUID)
            .put("generation", generation)
            .put("job_id", jobID)
    }

    private fun requireArmedRecoveryWorkEvidence(
        context: Context,
        effectID: String,
    ): ArmedRecoveryWorkEvidence {
        val workManager = WorkManager.getInstance(context.applicationContext)
        val exactWork = workManager.getWorkInfosForUniqueWork(
            AndroidPlatformDurableRecoveryWakeWorkIdentity.effectWorkName(effectID),
        ).get(WORK_INFO_TIMEOUT_SECONDS, TimeUnit.SECONDS)
        val periodicWork = workManager.getWorkInfosForUniqueWork(
            AndroidPlatformDurableRecoveryWakeWorkIdentity.SAFETY_NET_WORK_NAME,
        ).get(WORK_INFO_TIMEOUT_SECONDS, TimeUnit.SECONDS)
        check(exactWork.size == 1) {
            "exact durable recovery WorkInfo is not unique: ${exactWork.size}"
        }
        val exact = exactWork.single()
        check(exact.state in ARMED_WORK_STATES) {
            "exact durable recovery WorkInfo is not armed: ${exact.state}"
        }
        check(exact.periodicityInfo == null) {
            "exact durable recovery WorkInfo unexpectedly is periodic"
        }
        check(
            exact.tags.contains(AndroidPlatformDurableRecoveryWakeWorkIdentity.RECOVERY_WORK_TAG) &&
                exact.tags.contains(AndroidPlatformDurableRecoveryWakeWorkIdentity.effectTag(effectID)),
        ) { "exact durable recovery WorkInfo tags do not bind the effect" }
        check(periodicWork.size == 1) {
            "periodic durable recovery safety-net WorkInfo is not unique: ${periodicWork.size}"
        }
        val periodic = periodicWork.single()
        check(periodic.state in ARMED_WORK_STATES) {
            "periodic durable recovery safety-net is not armed: ${periodic.state}"
        }
        check(periodic.periodicityInfo != null) {
            "durable recovery safety-net WorkInfo is not periodic"
        }
        check(
            periodic.tags.contains(AndroidPlatformDurableRecoveryWakeWorkIdentity.RECOVERY_WORK_TAG) &&
                periodic.tags.contains(AndroidPlatformDurableRecoveryWakeWorkIdentity.SAFETY_NET_TAG),
        ) { "periodic durable recovery safety-net tags are incomplete" }
        val json = JSONObject()
            .put("effect_id", effectID)
            .put(
                "exact_unique_work_name",
                AndroidPlatformDurableRecoveryWakeWorkIdentity.effectWorkName(effectID),
            )
            .put("exact_effect_work_infos", workInfoArray(exactWork))
            .put(
                "periodic_unique_work_name",
                AndroidPlatformDurableRecoveryWakeWorkIdentity.SAFETY_NET_WORK_NAME,
            )
            .put("periodic_safety_net_work_infos", workInfoArray(periodicWork))
        return ArmedRecoveryWorkEvidence(
            json = json,
            exactUUID = exact.id.toString(),
            periodicUUID = periodic.id.toString(),
        )
    }

    private fun quiesceRecoveryWorkManager(
        context: Context,
        armedWork: ArmedRecoveryWorkEvidence,
        quiesceRequest: NativeRuntimeProcessDeathHandshakeRequest,
    ): JSONObject {
        val workManager = WorkManager.getInstance(context.applicationContext)
        val before = recoveryTaggedWorkInfos(workManager)
        val unfinishedBeforeUUIDs = before
            .filterNot { it.state.isFinished }
            .mapTo(mutableSetOf()) { it.id.toString() }
        NativeRuntimeProcessDeathWorkManagerQuiescePolicy
            .requireUnfinishedSetContainsRequiredPair(
                values = before.workStates(),
                exactUUID = armedWork.exactUUID,
                periodicUUID = armedWork.periodicUUID,
            )
        val cancelStartedElapsedRealtimeMs = SystemClock.elapsedRealtime()
        check(cancelStartedElapsedRealtimeMs >= quiesceRequest.elapsedRealtimeMs) {
            "forced WorkManager cancellation predates its quiesce request"
        }
        workManager.cancelAllWorkByTag(
            AndroidPlatformDurableRecoveryWakeWorkIdentity.RECOVERY_WORK_TAG,
        ).result.get(WORK_INFO_TIMEOUT_SECONDS, TimeUnit.SECONDS)
        val cancelCompletedElapsedRealtimeMs = SystemClock.elapsedRealtime()
        val after = recoveryTaggedWorkInfos(workManager)
        NativeRuntimeProcessDeathWorkManagerQuiescePolicy.requireCancelledSet(
            values = after.workStates(),
            requiredUUIDs = unfinishedBeforeUUIDs,
        )
        return JSONObject()
            .put("exact_uuid", armedWork.exactUUID)
            .put("periodic_uuid", armedWork.periodicUUID)
            .put("cancel_started_elapsed_realtime_ms", cancelStartedElapsedRealtimeMs)
            .put("cancel_completed_elapsed_realtime_ms", cancelCompletedElapsedRealtimeMs)
            .put("before_tagged_work_infos", workInfoArray(before))
            .put("after_tagged_work_infos", workInfoArray(after))
    }

    private fun quiesceCompetingRecoveryWorkManager(
        context: Context,
        armedWork: ArmedRecoveryWorkEvidence,
        quiesceRequest: NativeRuntimeProcessDeathHandshakeRequest,
    ): JSONObject {
        val workManager = WorkManager.getInstance(context.applicationContext)
        val before = recoveryTaggedWorkInfos(workManager)
        val competingUUIDs = NativeRuntimeProcessDeathWorkManagerQuiescePolicy
            .unfinishedExtrasToCancel(
                values = before.workStates(),
                exactUUID = armedWork.exactUUID,
                periodicUUID = armedWork.periodicUUID,
            )
        val cancelStartedElapsedRealtimeMs = SystemClock.elapsedRealtime()
        check(cancelStartedElapsedRealtimeMs >= quiesceRequest.elapsedRealtimeMs) {
            "competing WorkManager cancellation predates its quiesce request"
        }
        competingUUIDs
            .map(UUID::fromString)
            .sortedBy(UUID::toString)
            .forEach { uuid ->
                workManager.cancelWorkById(uuid).result.get(
                    WORK_INFO_TIMEOUT_SECONDS,
                    TimeUnit.SECONDS,
                )
            }
        val cancelCompletedElapsedRealtimeMs = SystemClock.elapsedRealtime()
        val after = recoveryTaggedWorkInfos(workManager)
        val afterStates = after.workStates()
        NativeRuntimeProcessDeathWorkManagerQuiescePolicy.requireUUIDsCancelled(
            values = afterStates,
            requiredUUIDs = competingUUIDs,
        )
        NativeRuntimeProcessDeathWorkManagerQuiescePolicy
            .requireUnfinishedSetEqualsRequiredPair(
                values = afterStates,
                exactUUID = armedWork.exactUUID,
                periodicUUID = armedWork.periodicUUID,
            )
        val exact = after.single { it.id.toString() == armedWork.exactUUID }
        val periodic = after.single { it.id.toString() == armedWork.periodicUUID }
        val requiredSystemJobs = requireRecoverySystemJobs(
            context = context,
            exact = exact,
            periodic = periodic,
        )
        armedWork.requiredSystemJobs = requiredSystemJobs
        armedWork.json.put("required_system_jobs", requiredSystemJobs.json())
        return JSONObject()
            .put("exact_uuid", armedWork.exactUUID)
            .put("periodic_uuid", armedWork.periodicUUID)
            .put("cancel_started_elapsed_realtime_ms", cancelStartedElapsedRealtimeMs)
            .put("cancel_completed_elapsed_realtime_ms", cancelCompletedElapsedRealtimeMs)
            .put(
                "cancelled_competing_uuids",
                JSONArray().also { values -> competingUUIDs.sorted().forEach(values::put) },
            )
            .put("before_tagged_work_infos", workInfoArray(before))
            .put("after_tagged_work_infos", workInfoArray(after))
    }

    private fun revalidateQuiescedRecoveryWorkManager(
        context: Context,
        armedWork: ArmedRecoveryWorkEvidence,
    ) {
        val after = recoveryTaggedWorkInfos(
            WorkManager.getInstance(context.applicationContext),
        )
        val requiredUUIDs = setOf(
            armedWork.exactUUID,
            armedWork.periodicUUID,
        )
        NativeRuntimeProcessDeathWorkManagerQuiescePolicy.requireCancelledSet(
            values = after.workStates(),
            requiredUUIDs = requiredUUIDs,
        )
    }

    private fun revalidateIsolatedRecoveryWorkManagerPair(
        context: Context,
        armedWork: ArmedRecoveryWorkEvidence,
    ) {
        val current = recoveryTaggedWorkInfos(
            WorkManager.getInstance(context.applicationContext),
        )
        NativeRuntimeProcessDeathWorkManagerQuiescePolicy
            .requireUnfinishedSetEqualsRequiredPair(
                values = current.workStates(),
                exactUUID = armedWork.exactUUID,
                periodicUUID = armedWork.periodicUUID,
            )
        val currentSystemJobs = requireRecoverySystemJobs(
            context = context,
            exact = current.single { it.id.toString() == armedWork.exactUUID },
            periodic = current.single { it.id.toString() == armedWork.periodicUUID },
        )
        check(currentSystemJobs == armedWork.requiredSystemJobs) {
            "required WorkManager system job mapping changed after competing-work isolation"
        }
    }

    private fun quiesceDeadlineWatchdog(
        context: Context,
        quiesceRequest: NativeRuntimeProcessDeathHandshakeRequest,
    ): JSONObject {
        val scheduler = context.applicationContext.getSystemService(JobScheduler::class.java)
        val before = requireArmedDeadlineWatchdog(context)
        val cancelStartedElapsedRealtimeMs = SystemClock.elapsedRealtime()
        check(cancelStartedElapsedRealtimeMs >= quiesceRequest.elapsedRealtimeMs) {
            "deadline cancellation predates its quiesce request"
        }
        AndroidPlatformDurableRecoveryDeadlineSlot.entries.forEach { scheduler.cancel(it.jobID) }
        val cancelCompletedElapsedRealtimeMs = SystemClock.elapsedRealtime()
        val after = AndroidPlatformDurableRecoveryDeadlineSlot.entries.mapNotNull { slot ->
            scheduler.getPendingJob(slot.jobID)?.let { slot.jobID }
        }
        check(after.isEmpty()) {
            "durable recovery isolation left deadline jobs pending: $after"
        }
        return JSONObject()
            .put("before_pending_job_ids", intArray(before))
            .put(
                "cancelled_job_ids",
                intArray(AndroidPlatformDurableRecoveryDeadlineSlot.entries.map { it.jobID }),
            )
            .put("after_pending_job_ids", intArray(after))
            .put("cancel_started_elapsed_realtime_ms", cancelStartedElapsedRealtimeMs)
            .put("cancel_completed_elapsed_realtime_ms", cancelCompletedElapsedRealtimeMs)
    }

    private fun revalidateQuiescedDeadlineWatchdog(context: Context) {
        val scheduler = context.applicationContext.getSystemService(JobScheduler::class.java)
        val pending = AndroidPlatformDurableRecoveryDeadlineSlot.entries.mapNotNull { slot ->
            scheduler.getPendingJob(slot.jobID)?.let { slot.jobID }
        }
        check(pending.isEmpty()) {
            "durable recovery isolation rearmed deadline jobs before freeze: $pending"
        }
    }

    private fun revalidateArmedDeadlineWatchdog(context: Context) {
        requireArmedDeadlineWatchdog(context)
    }

    private fun requireArmedDeadlineWatchdog(context: Context): List<Int> {
        val scheduler = context.applicationContext.getSystemService(JobScheduler::class.java)
        val expected = linkedMapOf(
            AndroidPlatformDurableRecoveryDeadlineSlot.A to
                AndroidPlatformDurableRecoveryDeadlineJobServiceA::class.java.name,
            AndroidPlatformDurableRecoveryDeadlineSlot.B to
                AndroidPlatformDurableRecoveryDeadlineJobServiceB::class.java.name,
        )
        return expected.map { (slot, serviceClassName) ->
            val pending = checkNotNull(scheduler.getPendingJob(slot.jobID)) {
                "durable recovery deadline watchdog omitted slot ${slot.name}"
            }
            check(pending.isPersisted) {
                "deadline slot ${slot.name} is not persisted across reboot"
            }
            check(pending.service.packageName == context.packageName) {
                "deadline slot ${slot.name} package is invalid"
            }
            check(pending.service.className == serviceClassName) {
                "deadline slot ${slot.name} component is invalid"
            }
            slot.jobID
        }
    }

    private fun intArray(values: List<Int>): JSONArray = JSONArray().also { array ->
        values.forEach(array::put)
    }

    @SuppressLint("RestrictedApi")
    private fun requireRecoverySystemJobs(
        context: Context,
        exact: WorkInfo,
        periodic: WorkInfo,
    ): RequiredRecoverySystemJobs {
        val workManager = WorkManagerImpl.getInstance(context.applicationContext)
        val systemIDInfo = workManager.workDatabase.systemIdInfoDao()

        fun requireSystemJob(info: WorkInfo): RequiredRecoverySystemJob {
            val workID = WorkGenerationalId(info.id.toString(), info.generation)
            val mapping = checkNotNull(systemIDInfo.getSystemIdInfo(workID)) {
                "WorkManager system job mapping is missing for $workID"
            }
            check(
                mapping.workSpecId == workID.workSpecId &&
                    mapping.generation == workID.generation &&
                    mapping.systemId >= 0,
            ) { "WorkManager system job mapping is invalid for $workID" }
            return RequiredRecoverySystemJob(
                workUUID = workID.workSpecId,
                generation = workID.generation,
                jobID = mapping.systemId,
            )
        }

        val exactSystemJob = requireSystemJob(exact)
        val periodicSystemJob = requireSystemJob(periodic)
        check(exactSystemJob.jobID != periodicSystemJob.jobID) {
            "required WorkManager system jobs share one job ID"
        }
        return RequiredRecoverySystemJobs(
            namespace = WORKMANAGER_SYSTEM_JOB_NAMESPACE,
            exact = exactSystemJob,
            periodic = periodicSystemJob,
        )
    }

    private fun recoveryTaggedWorkInfos(workManager: WorkManager): List<WorkInfo> =
        workManager.getWorkInfosByTag(
            AndroidPlatformDurableRecoveryWakeWorkIdentity.RECOVERY_WORK_TAG,
        ).get(WORK_INFO_TIMEOUT_SECONDS, TimeUnit.SECONDS)

    private fun List<WorkInfo>.workStates(): List<NativeRuntimeProcessDeathWorkState> = map { info ->
        NativeRuntimeProcessDeathWorkState(
            uuid = info.id.toString(),
            state = info.state.name.lowercase(),
            finished = info.state.isFinished,
        )
    }

    private fun workInfoArray(values: List<WorkInfo>): JSONArray = JSONArray().also { array ->
        values.forEach { info -> array.put(workInfoJSON(info)) }
    }

    private fun workInfoJSON(info: WorkInfo): JSONObject = JSONObject()
        .put("uuid", info.id.toString())
        .put("state", info.state.name.lowercase())
        .put("run_attempt_count", info.runAttemptCount)
        .put("tags", JSONArray().also { values -> info.tags.sorted().forEach(values::put) })
        .put("periodic", info.periodicityInfo != null)
        .put("generation", info.generation)
        .put("next_schedule_time_millis", info.nextScheduleTimeMillis)
        .also { value ->
            info.periodicityInfo?.let { periodicity ->
                value.put("repeat_interval_millis", periodicity.repeatIntervalMillis)
                value.put("flex_interval_millis", periodicity.flexIntervalMillis)
            }
        }

    private fun matchingWorkerInvocation(
        invocations: JSONArray,
        processID: Int,
        effectID: String,
        nextAttempt: Long,
        workUUID: String? = null,
        excludedWorkUUID: String? = null,
    ): JSONObject? = (0 until invocations.length())
        .mapNotNull(invocations::optJSONObject)
        .firstOrNull { invocation ->
            val target = invocation.optJSONObject("target") ?: return@firstOrNull false
            invocation.optInt("pid") == processID &&
                (workUUID == null || invocation.optString("work_uuid") == workUUID) &&
                (excludedWorkUUID == null || invocation.optString("work_uuid") != excludedWorkUUID) &&
                target.optString("scope") == "exact_effect" &&
                target.optString("effect_id") == effectID &&
                target.optLong("next_attempt") == nextAttempt
        }

    private fun matchingAllEffectsWorkerInvocation(
        invocations: JSONArray,
        processID: Int,
        workUUID: String,
    ): JSONObject? = (0 until invocations.length())
        .mapNotNull(invocations::optJSONObject)
        .firstOrNull { invocation ->
            val target = invocation.optJSONObject("target") ?: return@firstOrNull false
            invocation.optInt("pid") == processID &&
                invocation.optString("work_uuid") == workUUID &&
                target.optString("scope") == "all_native_effects"
        }

    private fun AndroidHostStateVersion.protoVersion(): HostStateVersion =
        HostStateVersion.newBuilder().setLineage(lineage).setGeneration(generation).build()

    private fun AndroidTunnelSessionCursor.protoCursor(): TunnelSessionCursor =
        TunnelSessionCursor.newBuilder()
            .setRef(
                TunnelSessionRef.newBuilder()
                    .setOpaqueId(ref.token)
                    .setGeneration(ref.generation),
            )
            .setRevision(revision)
            .setUpdatedUnixMs(updatedUnixMs)
            .build()

    private fun receiptJSON(receipt: AndroidPlatformNativeRuntimeReceipt): JSONObject =
        JSONObject()
            .put(
                "key",
                JSONObject()
                    .put("effect_id", receipt.key.effectID)
                    .put("attempt", receipt.key.attempt)
                    .put("claim_fingerprint", receipt.key.claimFingerprint)
                    .put("kind", receipt.key.kind.wireValue)
                    .put("process_epoch", receipt.key.processEpoch.value)
                    .put("service_generation", receipt.key.serviceGeneration),
            )
            .put("origin", receipt.origin.wireValue)
            .put("phase", receipt.phase.wireValue)
            .put("resource_revision", receipt.resourceRevision)
            .put("recorded_unix_ms", receipt.recordedUnixMs)
            .put("external_witness_id", receipt.externalWitnessID)
            .put("outcome_owner", ownerJSON(receipt.outcomeOwner))
            .put(
                "recovery_authorization_fingerprint",
                receipt.recoveryAuthorizationFingerprint ?: JSONObject.NULL,
            )

    private fun verifiedServiceStartArray(
        values: List<AndroidVpnServiceVerifiedFrameworkStart>,
    ): JSONArray = JSONArray().also { array ->
        values.forEach { value -> array.put(verifiedServiceStartJSON(value)) }
    }

    private fun verifiedServiceStartJSON(
        value: AndroidVpnServiceVerifiedFrameworkStart,
    ): JSONObject = JSONObject()
        .put("ordinal", value.ordinal)
        .put("pid", value.processID)
        .put("start_id", value.startID)
        .put("framework_flags", value.frameworkFlags)
        .put("redelivered", value.redelivered)
        .put("retry", value.retry)
        .put("kind", value.kind.wireValue)
        .put("recorded_unix_ms", value.recordedUnixMs)
        .put("recorded_elapsed_realtime_ms", value.recordedElapsedRealtimeMs)

    private fun runtimeJSON(state: AndroidPlatformNativeRuntimeDurableState): JSONObject =
        JSONObject()
            .put("process_epoch", state.processEpoch.value)
            .put("process_started_unix_ms", state.processStartedUnixMs)
            .put("service_generation", state.serviceGeneration)
            .put("lifecycle", state.lifecycle.wireValue)
            .put("resource_revision", state.resourceRevision)
            .put("stable", state.stable)
            .put("observed_owner", ownerJSON(state.observedOwner))
            .put("updated_unix_ms", state.updatedUnixMs)

    private fun effectJSON(effect: AndroidHostCommandEffect): JSONObject = JSONObject()
        .put("effect_id", effect.effectID)
        .put("kind", effect.kind.wireValue)
        .put("state", effect.state.wireValue)
        .put("attempt", effect.attempt)
        .put("lease_owner", effect.leaseOwner)
        .put("lease_until_unix_ms", effect.leaseUntilUnixMs)
        .put("last_proof_outcome", effect.lastProof?.outcome?.wireValue)
        .put(
            "last_proof_native_runtime_fence_fingerprint",
            effect.lastProof?.nativeRuntimeFenceFingerprint,
        )

    private fun ownerJSON(owner: AndroidTunnelArtifactOwner?): Any = owner?.let { value ->
        JSONObject()
            .put("session_token", value.sessionCursor.ref.token)
            .put("session_generation", value.sessionCursor.ref.generation)
            .put("session_revision", value.sessionCursor.revision)
            .put("artifact_sha256", value.artifact.sha256)
            .put("artifact_size_bytes", value.artifact.sizeBytes)
            .put("smart_routing", value.artifact.smartRouting)
    } ?: JSONObject.NULL

    private fun selectedStatus(status: AndroidTunnelRuntimeSnapshot): JSONObject = JSONObject()
        .put(
            "status",
            if (status.hostRuntimeActive == true && status.ingressActive == true) {
                "running"
            } else {
                "not_running"
            },
        )
        .put("service_active", status.hostRuntimeActive)
        .put("tun_active", status.ingressActive)
        .put("command_server_active", status.controlEndpointActive)

    private fun notReady(detail: String): JSONObject = JSONObject()
        .put("schema_version", SCHEMA_VERSION)
        .put("ok", false)
        .put("scenario", SCENARIO)
        .put("probe_pid", Process.myPid())
        .put("error", detail)

    private fun writeAtomically(file: File, content: String) {
        val temporary = File(file.parentFile, ".${file.name}.tmp-${Process.myPid()}")
        FileOutputStream(temporary).use { output ->
            output.write(content.toByteArray(Charsets.UTF_8))
            output.fd.sync()
        }
        check(temporary.renameTo(file)) { "cannot publish ${file.name}" }
    }

    private fun freezeFile(context: Context): File = File(context.filesDir, FREEZE_FILE_NAME)
    private fun probeFile(context: Context): File = File(context.filesDir, PROBE_FILE_NAME)

    const val FREEZE_FILE_NAME = "netpilot-native-runtime-freeze.json"
    const val PROBE_FILE_NAME = "netpilot-native-runtime-recovery.json"

    private const val FREEZE_PHASE_READY_FOR_QUIESCE = "ready_for_quiesce"
    private const val FREEZE_PHASE_QUIESCED = "quiesced"
    private const val FREEZE_PHASE_FROZEN = "frozen"

    private val ARMED_WORK_STATES = setOf(
        WorkInfo.State.ENQUEUED,
        WorkInfo.State.RUNNING,
        WorkInfo.State.BLOCKED,
    )
    private const val WORKMANAGER_SYSTEM_JOB_NAMESPACE = "androidx.work.systemjobscheduler"
    private const val WORK_INFO_TIMEOUT_SECONDS = 10L
}
