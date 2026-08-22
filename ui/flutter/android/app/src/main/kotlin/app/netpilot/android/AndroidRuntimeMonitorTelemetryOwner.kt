package app.netpilot.android

import java.util.concurrent.CountDownLatch
import java.util.concurrent.RejectedExecutionException
import java.util.concurrent.ThreadPoolExecutor
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean

internal enum class AndroidRuntimeMonitorTelemetryKind(val wireValue: String) {
    Event("event"),
    Probe("probe"),
}

internal data class AndroidRuntimeMonitorTelemetrySubject(
    val profileID: String,
    val sessionRef: AndroidTunnelSessionRef?,
) {
    init {
        require(profileID.isNotBlank() && profileID == profileID.trim()) {
            "runtime monitor telemetry profile ID is invalid"
        }
    }
}

/** Exact process-local identity for one monitor's telemetry lifetime. */
internal data class AndroidRuntimeMonitorTelemetryLease(
    val generation: Long,
    val subject: AndroidRuntimeMonitorTelemetrySubject,
) {
    init {
        require(generation > 0L) { "runtime monitor telemetry generation must be positive" }
    }
}

/** Exact identity for one admitted event drain or host probe. */
internal data class AndroidRuntimeMonitorTelemetryClaim(
    val lease: AndroidRuntimeMonitorTelemetryLease,
    val claimID: Long,
    val kind: AndroidRuntimeMonitorTelemetryKind,
    val coalesceKey: String,
) {
    init {
        require(claimID > 0L) { "runtime monitor telemetry claim ID must be positive" }
        require(coalesceKey.isNotBlank()) { "runtime monitor telemetry coalesce key is required" }
    }
}

internal enum class AndroidRuntimeMonitorTelemetryTaskPhase {
    Pending,
    Running,
}

internal enum class AndroidRuntimeMonitorTelemetryTerminalKind {
    Succeeded,
    ActionFailed,
    StartDeadlineExceeded,
    RunningDeadlineExceededOutcomeUnknown,
    RunningDeadlineUnavailableBeforeAction,
    LeaseStoppedBeforeStart,
    LeaseStoppedOutcomeUnknown,
    LeaseRevokedBeforeStart,
    LeaseRevokedOutcomeUnknown,
    RejectedCapacity,
    RejectedDeadlineLane,
    RejectedExecutionLane,
    RejectedSynchronousExecution,
    RejectedStaleLease,
    RejectedOwnerPoisoned,
}

internal data class AndroidRuntimeMonitorTelemetryTerminal(
    val claim: AndroidRuntimeMonitorTelemetryClaim,
    val phase: AndroidRuntimeMonitorTelemetryTaskPhase,
    val kind: AndroidRuntimeMonitorTelemetryTerminalKind,
    val admittedElapsedMs: Long,
    val terminalElapsedMs: Long,
    val detail: String,
    val cause: Throwable? = null,
)

internal sealed interface AndroidRuntimeMonitorTelemetryAttachResult {
    data class Attached(
        val lease: AndroidRuntimeMonitorTelemetryLease,
    ) : AndroidRuntimeMonitorTelemetryAttachResult

    data class Rejected(
        val detail: String,
        val processPoisoned: Boolean,
    ) : AndroidRuntimeMonitorTelemetryAttachResult
}

internal sealed interface AndroidRuntimeMonitorTelemetryAdmission {
    data class Accepted(
        val claim: AndroidRuntimeMonitorTelemetryClaim,
    ) : AndroidRuntimeMonitorTelemetryAdmission

    data class Coalesced(
        val existingClaim: AndroidRuntimeMonitorTelemetryClaim,
    ) : AndroidRuntimeMonitorTelemetryAdmission

    data class Rejected(
        val kind: AndroidRuntimeMonitorTelemetryTerminalKind,
        val detail: String,
        val processPoisoned: Boolean,
    ) : AndroidRuntimeMonitorTelemetryAdmission
}

internal enum class AndroidRuntimeMonitorTelemetryStopKind {
    Settled,
    SettledAfterLaneRotation,
    AlreadySettled,
    Stale,
    Poisoned,
}

internal data class AndroidRuntimeMonitorTelemetryStopResult(
    val kind: AndroidRuntimeMonitorTelemetryStopKind,
    val detail: String,
)

internal data class AndroidRuntimeMonitorTelemetryTaskSnapshot(
    val claim: AndroidRuntimeMonitorTelemetryClaim,
    val phase: AndroidRuntimeMonitorTelemetryTaskPhase,
    val admittedElapsedMs: Long,
)

internal data class AndroidRuntimeMonitorTelemetryOwnerSnapshot(
    val currentLease: AndroidRuntimeMonitorTelemetryLease?,
    val activeTasks: List<AndroidRuntimeMonitorTelemetryTaskSnapshot>,
    val processPoisoned: Boolean,
    val poisonDetail: String?,
    val acceptedCount: Long,
    val coalescedCount: Long,
    val rejectedCount: Long,
    val startTimeoutCount: Long,
    val runningTimeoutCount: Long,
    val lateCompletionCount: Long,
    val laneRotationCount: Long,
    val laneExhaustionCount: Long,
)

internal interface AndroidRuntimeMonitorTelemetryOwnerPort {
    /** Publishes the exact lease to the monitor before making it current. */
    fun attach(
        subject: AndroidRuntimeMonitorTelemetrySubject,
        acceptLease: (AndroidRuntimeMonitorTelemetryLease) -> Boolean,
    ): AndroidRuntimeMonitorTelemetryAttachResult

    fun admit(
        lease: AndroidRuntimeMonitorTelemetryLease,
        kind: AndroidRuntimeMonitorTelemetryKind,
        coalesceKey: String,
        onTerminal: (AndroidRuntimeMonitorTelemetryTerminal) -> Unit,
        action: (AndroidRuntimeMonitorTelemetryClaim) -> Unit,
    ): AndroidRuntimeMonitorTelemetryAdmission

    /** True only for the exact running claim of the current monitor lease. */
    fun isCurrent(claim: AndroidRuntimeMonitorTelemetryClaim): Boolean

    /** Revokes the lease first, then settles queued/running work within one shared bound. */
    fun stop(
        lease: AndroidRuntimeMonitorTelemetryLease,
        timeoutMs: Long,
    ): AndroidRuntimeMonitorTelemetryStopResult

    fun snapshot(): AndroidRuntimeMonitorTelemetryOwnerSnapshot
}

internal interface AndroidRuntimeMonitorTelemetryExecutionPort {
    fun execute(task: AndroidBoundedAsyncTask)
    fun remove(task: AndroidBoundedAsyncTask): Boolean
    fun recoverAfterNeverStartedTask(task: AndroidBoundedAsyncTask): AndroidBoundedAsyncRecoveryResult
    fun recoverAfterUnresponsiveTask(task: AndroidBoundedAsyncTask): AndroidBoundedAsyncRecoveryResult
    fun taskFinished(task: AndroidBoundedAsyncTask)
}

internal class AndroidRuntimeMonitorTelemetryBoundedExecutionPort(
    threadName: String,
    queueCapacity: Int,
    maxLiveRetiredLanes: Int,
    private val lane: AndroidBoundedReplaceableExecutionLane =
        AndroidBoundedReplaceableExecutionLane(
            threadName = threadName,
            queueCapacity = queueCapacity,
            maxLiveRetiredLanes = maxLiveRetiredLanes,
        ),
) : AndroidRuntimeMonitorTelemetryExecutionPort {
    override fun execute(task: AndroidBoundedAsyncTask) = lane.execute(task)
    override fun remove(task: AndroidBoundedAsyncTask): Boolean = lane.remove(task)
    override fun recoverAfterNeverStartedTask(
        task: AndroidBoundedAsyncTask,
    ): AndroidBoundedAsyncRecoveryResult = lane.recoverAfterNeverStartedTask(task)
    override fun recoverAfterUnresponsiveTask(
        task: AndroidBoundedAsyncTask,
    ): AndroidBoundedAsyncRecoveryResult = lane.recoverAfterUnresponsiveTask(task)
    override fun taskFinished(task: AndroidBoundedAsyncTask) = lane.taskFinished(task)
}

internal interface AndroidRuntimeMonitorTelemetryDeadlinePort {
    fun schedule(delayMs: Long, action: () -> Unit): AndroidBoundedDeadlineHandle?
}

internal class AndroidRuntimeMonitorTelemetryBoundedDeadlinePort(
    threadName: String,
    capacity: Int,
    private val lane: AndroidBoundedDeadlineLane = AndroidBoundedDeadlineLane(
        name = threadName,
        capacity = capacity,
    ),
) : AndroidRuntimeMonitorTelemetryDeadlinePort {
    override fun schedule(
        delayMs: Long,
        action: () -> Unit,
    ): AndroidBoundedDeadlineHandle? = lane.schedule(delayMs, action)
}

/**
 * Process-scoped owner for runtime event and probe telemetry.
 *
 * Each monitor receives one exact lease. Event drains and host probes use independent bounded
 * replaceable lanes, exact keyed claims, queue-position-aware start deadlines, and fresh running
 * deadlines installed before their blocking delegate is entered. A task deadline fences only that
 * exact claim; unrelated telemetry and the monitor lease remain current. Stop/replacement revokes
 * the complete lease before waiting, so a late JNI/Core/probe return cannot regain permission to
 * publish. One live retired lane per kind is tolerated; exhausting that cap permanently poisons
 * telemetry without poisoning the VPN native worker.
 */
internal class AndroidRuntimeMonitorTelemetryOwner(
    private val eventStartTimeoutMs: Long = DEFAULT_START_TIMEOUT_MS,
    private val eventRunningTimeoutMs: Long = DEFAULT_EVENT_RUNNING_TIMEOUT_MS,
    private val probeStartTimeoutMs: Long = DEFAULT_START_TIMEOUT_MS,
    private val probeRunningTimeoutMs: Long = DEFAULT_PROBE_RUNNING_TIMEOUT_MS,
    private val maxEventClaims: Int = DEFAULT_MAX_EVENT_CLAIMS,
    private val maxProbeClaims: Int = DEFAULT_MAX_PROBE_CLAIMS,
    private val elapsedMs: () -> Long = {
        TimeUnit.NANOSECONDS.toMillis(System.nanoTime())
    },
    private val eventExecution: AndroidRuntimeMonitorTelemetryExecutionPort =
        AndroidRuntimeMonitorTelemetryBoundedExecutionPort(
            threadName = "netpilot-runtime-events",
            queueCapacity = DEFAULT_MAX_EVENT_CLAIMS,
            maxLiveRetiredLanes = DEFAULT_MAX_LIVE_RETIRED_LANES,
        ),
    private val probeExecution: AndroidRuntimeMonitorTelemetryExecutionPort =
        AndroidRuntimeMonitorTelemetryBoundedExecutionPort(
            threadName = "netpilot-runtime-probes",
            queueCapacity = DEFAULT_MAX_PROBE_CLAIMS,
            maxLiveRetiredLanes = DEFAULT_MAX_LIVE_RETIRED_LANES,
        ),
    private val deadlines: AndroidRuntimeMonitorTelemetryDeadlinePort =
        AndroidRuntimeMonitorTelemetryBoundedDeadlinePort(
            threadName = "netpilot-runtime-telemetry-deadlines",
            capacity = DEFAULT_DEADLINE_CAPACITY,
        ),
    private val poisonProcess: (String) -> Unit,
) : AndroidRuntimeMonitorTelemetryOwnerPort {
    private data class WorkKey(
        val kind: AndroidRuntimeMonitorTelemetryKind,
        val value: String,
    )

    private val operationLock = Any()
    private val lock = Any()
    private var nextLeaseGeneration = 0L
    private var nextClaimID = 0L
    private var lastSettledGeneration = 0L
    private var currentLease: AndroidRuntimeMonitorTelemetryLease? = null
    private val tasksByID = linkedMapOf<Long, Task>()
    private val tasksByKey = mutableMapOf<WorkKey, Task>()
    private var poisonDetail: String? = null
    private var acceptedCount = 0L
    private var coalescedCount = 0L
    private var rejectedCount = 0L
    private var startTimeoutCount = 0L
    private var runningTimeoutCount = 0L
    private var lateCompletionCount = 0L
    private var laneRotationCount = 0L
    private var laneExhaustionCount = 0L

    init {
        require(eventStartTimeoutMs > 0L && probeStartTimeoutMs > 0L) {
            "runtime monitor telemetry start deadlines must be positive"
        }
        require(eventRunningTimeoutMs > 0L && probeRunningTimeoutMs > 0L) {
            "runtime monitor telemetry running deadlines must be positive"
        }
        require(maxEventClaims > 0 && maxProbeClaims > 0) {
            "runtime monitor telemetry capacities must be positive"
        }
    }

    override fun attach(
        subject: AndroidRuntimeMonitorTelemetrySubject,
        acceptLease: (AndroidRuntimeMonitorTelemetryLease) -> Boolean,
    ): AndroidRuntimeMonitorTelemetryAttachResult = synchronized(operationLock) {
        var poisonAfterUnlock: String? = null
        val result = synchronized(lock) {
            poisonDetail?.let { detail ->
                return@synchronized AndroidRuntimeMonitorTelemetryAttachResult.Rejected(
                    detail = "runtime monitor telemetry owner is poisoned: $detail",
                    processPoisoned = true,
                )
            }
            currentLease?.let { current ->
                val detail =
                    "runtime monitor telemetry generation ${current.generation} is still current"
                poisonAfterUnlock = poisonLocked(detail)
                return@synchronized AndroidRuntimeMonitorTelemetryAttachResult.Rejected(
                    detail = detail,
                    processPoisoned = true,
                )
            }
            if (nextLeaseGeneration == Long.MAX_VALUE) {
                val detail = "runtime monitor telemetry lease generation exhausted"
                poisonAfterUnlock = poisonLocked(detail)
                return@synchronized AndroidRuntimeMonitorTelemetryAttachResult.Rejected(
                    detail = detail,
                    processPoisoned = true,
                )
            }
            val lease = AndroidRuntimeMonitorTelemetryLease(nextLeaseGeneration + 1L, subject)
            val accepted = try {
                acceptLease(lease)
            } catch (failure: Throwable) {
                return@synchronized AndroidRuntimeMonitorTelemetryAttachResult.Rejected(
                    detail = "runtime monitor telemetry lease publication failed: " +
                        (failure.message ?: failure.javaClass.simpleName),
                    processPoisoned = false,
                )
            }
            if (!accepted) {
                return@synchronized AndroidRuntimeMonitorTelemetryAttachResult.Rejected(
                    detail = "runtime monitor rejected its telemetry lease before attachment",
                    processPoisoned = false,
                )
            }
            nextLeaseGeneration = lease.generation
            currentLease = lease
            AndroidRuntimeMonitorTelemetryAttachResult.Attached(lease)
        }
        poisonAfterUnlock?.let(poisonProcess)
        result
    }

    override fun admit(
        lease: AndroidRuntimeMonitorTelemetryLease,
        kind: AndroidRuntimeMonitorTelemetryKind,
        coalesceKey: String,
        onTerminal: (AndroidRuntimeMonitorTelemetryTerminal) -> Unit,
        action: (AndroidRuntimeMonitorTelemetryClaim) -> Unit,
    ): AndroidRuntimeMonitorTelemetryAdmission = synchronized(operationLock) {
        require(coalesceKey.isNotBlank()) { "runtime monitor telemetry coalesce key is required" }
        val workKey = WorkKey(kind, coalesceKey)
        val taskOrAdmission = synchronized(lock) {
            poisonDetail?.let { detail ->
                rejectedCount += 1L
                return@synchronized AndroidRuntimeMonitorTelemetryAdmission.Rejected(
                    kind = AndroidRuntimeMonitorTelemetryTerminalKind.RejectedOwnerPoisoned,
                    detail = "runtime monitor telemetry owner is poisoned: $detail",
                    processPoisoned = true,
                )
            }
            if (currentLease != lease) {
                rejectedCount += 1L
                return@synchronized AndroidRuntimeMonitorTelemetryAdmission.Rejected(
                    kind = AndroidRuntimeMonitorTelemetryTerminalKind.RejectedStaleLease,
                    detail = "runtime monitor telemetry lease is stale",
                    processPoisoned = false,
                )
            }
            tasksByKey[workKey]?.takeIf { it.terminal == null }?.let { existing ->
                coalescedCount += 1L
                return@synchronized AndroidRuntimeMonitorTelemetryAdmission.Coalesced(existing.claim)
            }
            val kindCount = tasksByID.values.count { it.claim.kind == kind && it.terminal == null }
            if (kindCount >= capacity(kind)) {
                rejectedCount += 1L
                return@synchronized AndroidRuntimeMonitorTelemetryAdmission.Rejected(
                    kind = AndroidRuntimeMonitorTelemetryTerminalKind.RejectedCapacity,
                    detail = "runtime monitor telemetry ${kind.wireValue} capacity is exhausted",
                    processPoisoned = false,
                )
            }
            check(nextClaimID < Long.MAX_VALUE) { "runtime monitor telemetry claim ID exhausted" }
            nextClaimID += 1L
            val claim = AndroidRuntimeMonitorTelemetryClaim(
                lease = lease,
                claimID = nextClaimID,
                kind = kind,
                coalesceKey = coalesceKey,
            )
            Task(
                owner = this,
                claim = claim,
                admittedElapsedMs = elapsedMs().coerceAtLeast(0L),
                startBudgetMs = queuePositionStartBudget(kind, kindCount),
                onTerminal = onTerminal,
                action = action,
                submissionThread = Thread.currentThread(),
            ).also { task ->
                tasksByID[claim.claimID] = task
                tasksByKey[workKey] = task
            }
        }
        if (taskOrAdmission is AndroidRuntimeMonitorTelemetryAdmission) {
            return@synchronized taskOrAdmission
        }
        val task = taskOrAdmission as Task

        val startDeadline = scheduleDeadline(task.startBudgetMs) { expireBeforeStart(task) }
        if (startDeadline == null || !installStartDeadline(task, startDeadline)) {
            startDeadline?.let(::safeCancel)
            return@synchronized rejectDuringBootstrap(
                task,
                AndroidRuntimeMonitorTelemetryTerminalKind.RejectedDeadlineLane,
                "runtime monitor telemetry start deadline was rejected",
            )
        }
        val submitted = try {
            execution(task.claim.kind).execute(task)
            true
        } catch (_: RejectedExecutionException) {
            false
        } catch (_: Throwable) {
            false
        } finally {
            task.submissionReturned.set(true)
        }
        if (!submitted) {
            task.bootstrap.countDown()
            return@synchronized rejectDuringBootstrap(
                task,
                AndroidRuntimeMonitorTelemetryTerminalKind.RejectedExecutionLane,
                "runtime monitor telemetry execution lane rejected the exact claim",
            )
        }
        val terminal = synchronized(lock) {
            task.admissionPublished = true
            acceptedCount += 1L
            task.terminal
        }
        task.bootstrap.countDown()
        terminal?.let { deliverTerminal(task, it) }
        AndroidRuntimeMonitorTelemetryAdmission.Accepted(task.claim)
    }

    override fun isCurrent(claim: AndroidRuntimeMonitorTelemetryClaim): Boolean = synchronized(lock) {
        currentLease == claim.lease &&
            tasksByID[claim.claimID]?.let { task ->
                task.claim == claim &&
                    task.phase == AndroidRuntimeMonitorTelemetryTaskPhase.Running &&
                    task.terminal == null
            } == true
    }

    override fun stop(
        lease: AndroidRuntimeMonitorTelemetryLease,
        timeoutMs: Long,
    ): AndroidRuntimeMonitorTelemetryStopResult {
        require(timeoutMs > 0L) { "runtime monitor telemetry stop timeout must be positive" }
        synchronized(operationLock) {
            val effects: List<TerminalEffect> = synchronized(lock) {
                when {
                    currentLease == lease -> {
                        currentLease = null
                        lastSettledGeneration = maxOf(lastSettledGeneration, lease.generation)
                        terminalizeLeaseLocked(
                            lease = lease,
                            pendingKind =
                                AndroidRuntimeMonitorTelemetryTerminalKind.LeaseStoppedBeforeStart,
                            runningKind =
                                AndroidRuntimeMonitorTelemetryTerminalKind.LeaseStoppedOutcomeUnknown,
                            detail = "runtime monitor telemetry lease stopped",
                        )
                    }
                    lease.generation <= lastSettledGeneration -> return(
                        AndroidRuntimeMonitorTelemetryStopResult(
                            AndroidRuntimeMonitorTelemetryStopKind.AlreadySettled,
                            "runtime monitor telemetry lease was already settled",
                        )
                    )
                    else -> return(
                        AndroidRuntimeMonitorTelemetryStopResult(
                            AndroidRuntimeMonitorTelemetryStopKind.Stale,
                            "runtime monitor telemetry lease is not current",
                        )
                    )
                }
            }
            prepareTerminalEffects(effects)
            val unfinished = awaitRunningEffects(effects, timeoutMs)
            var rotated = false
            var poisonAfterUnlock: String? = null
            unfinished.forEach { effect ->
                val recovery = runCatching {
                    execution(effect.task.claim.kind).recoverAfterUnresponsiveTask(effect.task)
                }.getOrNull()
                val recoveryRecord = recordRecovery(effect.task, recovery)
                rotated = rotated || recovery == AndroidBoundedAsyncRecoveryResult.Rotated
                if (poisonAfterUnlock == null) poisonAfterUnlock = recoveryRecord
            }
            applyTerminalEffects(effects)
            poisonAfterUnlock?.let(poisonProcess)
            val poisoned = synchronized(lock) { poisonDetail != null }
            return AndroidRuntimeMonitorTelemetryStopResult(
                kind = when {
                    poisoned -> AndroidRuntimeMonitorTelemetryStopKind.Poisoned
                    rotated -> AndroidRuntimeMonitorTelemetryStopKind.SettledAfterLaneRotation
                    else -> AndroidRuntimeMonitorTelemetryStopKind.Settled
                },
                detail = when {
                    poisoned -> "runtime monitor telemetry stop exhausted bounded lane retirement"
                    rotated -> "runtime monitor telemetry stop retired an unresponsive lane"
                    else -> "runtime monitor telemetry lease settled"
                },
            )
        }
    }

    override fun snapshot(): AndroidRuntimeMonitorTelemetryOwnerSnapshot = synchronized(lock) {
        AndroidRuntimeMonitorTelemetryOwnerSnapshot(
            currentLease = currentLease,
            activeTasks = tasksByID.values
                .filter { it.terminal == null }
                .map(Task::snapshot),
            processPoisoned = poisonDetail != null,
            poisonDetail = poisonDetail,
            acceptedCount = acceptedCount,
            coalescedCount = coalescedCount,
            rejectedCount = rejectedCount,
            startTimeoutCount = startTimeoutCount,
            runningTimeoutCount = runningTimeoutCount,
            lateCompletionCount = lateCompletionCount,
            laneRotationCount = laneRotationCount,
            laneExhaustionCount = laneExhaustionCount,
        )
    }

    private fun start(task: Task): Boolean {
        val startDeadline = synchronized(lock) {
            if (
                currentLease != task.claim.lease ||
                tasksByID[task.claim.claimID] !== task ||
                task.terminal != null ||
                task.phase != AndroidRuntimeMonitorTelemetryTaskPhase.Pending
            ) {
                return false
            }
            task.phase = AndroidRuntimeMonitorTelemetryTaskPhase.Running
            task.runActive = true
            task.runThread = Thread.currentThread()
            task.startDeadline.also { task.startDeadline = null }
        }
        startDeadline?.let(::safeCancel)
        val runningDeadline = scheduleDeadline(runningTimeout(task.claim.kind)) {
            expireRunning(task)
        }
        if (runningDeadline == null) {
            failLeaseBeforeAction(
                task,
                AndroidRuntimeMonitorTelemetryTerminalKind.RunningDeadlineUnavailableBeforeAction,
                "runtime monitor telemetry running deadline was unavailable before action",
            )
            return false
        }
        val installed = synchronized(lock) {
            if (
                currentLease == task.claim.lease &&
                tasksByID[task.claim.claimID] === task &&
                task.terminal == null
            ) {
                task.runningDeadline = runningDeadline
                true
            } else {
                false
            }
        }
        if (!installed) safeCancel(runningDeadline)
        return installed
    }

    private fun taskRun(task: Task) {
        if (Thread.currentThread() === task.submissionThread && !task.submissionReturned.get()) {
            rejectSynchronousExecution(task)
            return
        }
        var interrupted = false
        while (true) {
            try {
                task.bootstrap.await()
                break
            } catch (_: InterruptedException) {
                interrupted = true
                if (task.terminal != null) {
                    if (interrupted) Thread.currentThread().interrupt()
                    task.finished.countDown()
                    execution(task.claim.kind).taskFinished(task)
                    return
                }
            }
        }
        if (interrupted) Thread.currentThread().interrupt()
        if (!start(task)) {
            synchronized(lock) {
                task.runActive = false
                task.runThread = null
            }
            task.finished.countDown()
            execution(task.claim.kind).taskFinished(task)
            return
        }
        try {
            task.action(task.claim)
            complete(task, null)
        } catch (failure: Throwable) {
            complete(task, failure)
        } finally {
            synchronized(lock) {
                task.runActive = false
                task.runThread = null
            }
            task.finished.countDown()
            execution(task.claim.kind).taskFinished(task)
        }
    }

    private fun complete(task: Task, failure: Throwable?) {
        val effect = synchronized(lock) {
            if (tasksByID[task.claim.claimID] !== task || task.terminal != null) {
                lateCompletionCount += 1L
                null
            } else {
                terminalizeLocked(
                    task,
                    if (failure == null) {
                        AndroidRuntimeMonitorTelemetryTerminalKind.Succeeded
                    } else {
                        AndroidRuntimeMonitorTelemetryTerminalKind.ActionFailed
                    },
                    if (failure == null) {
                        "runtime monitor telemetry action completed"
                    } else {
                        "runtime monitor telemetry action failed"
                    },
                    failure,
                )
            }
        }
        effect?.let(::applyTerminalEffect)
    }

    private fun expireBeforeStart(task: Task) = failClaimForDeadline(
        task = task,
        expectedPhase = AndroidRuntimeMonitorTelemetryTaskPhase.Pending,
        kind = AndroidRuntimeMonitorTelemetryTerminalKind.StartDeadlineExceeded,
        detail = "accepted runtime monitor telemetry claim never started",
    )

    private fun expireRunning(task: Task) = failClaimForDeadline(
        task = task,
        expectedPhase = AndroidRuntimeMonitorTelemetryTaskPhase.Running,
        kind = AndroidRuntimeMonitorTelemetryTerminalKind.RunningDeadlineExceededOutcomeUnknown,
        detail = "runtime monitor telemetry action exceeded its running deadline; outcome is unknown",
    )

    private fun failClaimForDeadline(
        task: Task,
        expectedPhase: AndroidRuntimeMonitorTelemetryTaskPhase,
        kind: AndroidRuntimeMonitorTelemetryTerminalKind,
        detail: String,
    ) {
        synchronized(operationLock) {
            val effect = synchronized(lock) {
                if (
                    currentLease != task.claim.lease ||
                    tasksByID[task.claim.claimID] !== task ||
                    task.terminal != null ||
                    task.phase != expectedPhase
                ) {
                    return
                }
                if (expectedPhase == AndroidRuntimeMonitorTelemetryTaskPhase.Pending) {
                    startTimeoutCount += 1L
                } else {
                    runningTimeoutCount += 1L
                }
                checkNotNull(
                    terminalizeLocked(
                        task = task,
                        kind = kind,
                        detail = detail,
                    ),
                ) {
                    "runtime monitor telemetry deadline lost its exact claim"
                }
            }
            prepareTerminalEffects(listOf(effect))
            val recovery = when (effect.phase) {
                AndroidRuntimeMonitorTelemetryTaskPhase.Pending -> runCatching {
                    execution(effect.task.claim.kind).recoverAfterNeverStartedTask(effect.task)
                }.getOrNull()
                AndroidRuntimeMonitorTelemetryTaskPhase.Running -> runCatching {
                    execution(effect.task.claim.kind).recoverAfterUnresponsiveTask(effect.task)
                }.getOrNull()
            }
            val poisonAfterUnlock = recordRecovery(effect.task, recovery)
            applyTerminalEffect(effect)
            poisonAfterUnlock?.let(poisonProcess)
        }
    }

    private fun failLeaseBeforeAction(
        task: Task,
        kind: AndroidRuntimeMonitorTelemetryTerminalKind,
        detail: String,
    ) {
        synchronized(operationLock) {
            val effect = synchronized(lock) {
                if (
                    currentLease != task.claim.lease ||
                    tasksByID[task.claim.claimID] !== task ||
                    task.terminal != null
                ) {
                    return
                }
                terminalizeLocked(
                    task = task,
                    kind = kind,
                    detail = detail,
                )
            }
            if (effect != null) {
                prepareTerminalEffects(listOf(effect))
                applyTerminalEffect(effect)
            }
        }
    }

    private fun rejectSynchronousExecution(task: Task) {
        val effect = synchronized(lock) {
            rejectedCount += 1L
            terminalizeLocked(
                task,
                AndroidRuntimeMonitorTelemetryTerminalKind.RejectedSynchronousExecution,
                "runtime monitor telemetry execution lane ran on the admission caller",
            )
        }
        task.finished.countDown()
        effect?.let(::applyTerminalEffect)
    }

    private fun rejectDuringBootstrap(
        task: Task,
        kind: AndroidRuntimeMonitorTelemetryTerminalKind,
        detail: String,
    ): AndroidRuntimeMonitorTelemetryAdmission.Rejected {
        val effect = synchronized(lock) {
            rejectedCount += 1L
            terminalizeLocked(task, kind, detail)
        }
        task.bootstrap.countDown()
        task.finished.countDown()
        effect?.deadlines?.forEach(::safeCancel)
        return AndroidRuntimeMonitorTelemetryAdmission.Rejected(
            kind = kind,
            detail = detail,
            processPoisoned = synchronized(lock) { poisonDetail != null },
        )
    }

    private fun installStartDeadline(
        task: Task,
        handle: AndroidBoundedDeadlineHandle,
    ): Boolean = synchronized(lock) {
        if (tasksByID[task.claim.claimID] !== task || task.terminal != null) {
            false
        } else {
            task.startDeadline = handle
            true
        }
    }

    private fun terminalizeLeaseLocked(
        lease: AndroidRuntimeMonitorTelemetryLease,
        pendingKind: AndroidRuntimeMonitorTelemetryTerminalKind,
        runningKind: AndroidRuntimeMonitorTelemetryTerminalKind,
        detail: String,
        primaryTask: Task? = null,
        primaryKind: AndroidRuntimeMonitorTelemetryTerminalKind? = null,
    ): List<TerminalEffect> = tasksByID.values
        .filter { it.claim.lease == lease && it.terminal == null }
        .mapNotNull { task ->
            terminalizeLocked(
                task = task,
                kind = if (task === primaryTask && primaryKind != null) {
                    primaryKind
                } else if (task.phase == AndroidRuntimeMonitorTelemetryTaskPhase.Pending) {
                    pendingKind
                } else {
                    runningKind
                },
                detail = detail,
            )
        }

    private fun terminalizeLocked(
        task: Task,
        kind: AndroidRuntimeMonitorTelemetryTerminalKind,
        detail: String,
        cause: Throwable? = null,
    ): TerminalEffect? {
        if (tasksByID[task.claim.claimID] !== task || task.terminal != null) return null
        tasksByID.remove(task.claim.claimID)
        tasksByKey.remove(WorkKey(task.claim.kind, task.claim.coalesceKey), task)
        val terminal = AndroidRuntimeMonitorTelemetryTerminal(
            claim = task.claim,
            phase = task.phase,
            kind = kind,
            admittedElapsedMs = task.admittedElapsedMs,
            terminalElapsedMs = elapsedMs().coerceAtLeast(0L),
            detail = detail,
            cause = cause,
        )
        task.terminal = terminal
        return TerminalEffect(
            task = task,
            terminal = terminal,
            phase = task.phase,
            deadlines = listOfNotNull(task.startDeadline, task.runningDeadline),
        ).also {
            task.startDeadline = null
            task.runningDeadline = null
        }
    }

    private fun prepareTerminalEffects(effects: List<TerminalEffect>) {
        effects.forEach { effect ->
            effect.deadlines.forEach(::safeCancel)
            when (effect.phase) {
                AndroidRuntimeMonitorTelemetryTaskPhase.Pending -> {
                    runCatching { execution(effect.task.claim.kind).remove(effect.task) }
                    effect.task.cancelBeforeRun()
                }
                AndroidRuntimeMonitorTelemetryTaskPhase.Running -> effect.task.interruptIfRunning()
            }
        }
    }

    private fun awaitRunningEffects(
        effects: List<TerminalEffect>,
        timeoutMs: Long,
    ): List<TerminalEffect> {
        val deadlineNanos = System.nanoTime() + TimeUnit.MILLISECONDS.toNanos(timeoutMs)
        return effects.filter { effect ->
            if (effect.phase != AndroidRuntimeMonitorTelemetryTaskPhase.Running) return@filter false
            val remaining = (deadlineNanos - System.nanoTime()).coerceAtLeast(0L)
            val finished = try {
                effect.task.finished.await(remaining, TimeUnit.NANOSECONDS)
            } catch (_: InterruptedException) {
                Thread.currentThread().interrupt()
                false
            }
            !finished
        }
    }

    private fun applyTerminalEffects(effects: List<TerminalEffect>) {
        effects.forEach(::applyTerminalEffect)
    }

    private fun applyTerminalEffect(effect: TerminalEffect) {
        effect.deadlines.forEach(::safeCancel)
        deliverTerminal(effect.task, effect.terminal)
    }

    private fun deliverTerminal(
        task: Task,
        terminal: AndroidRuntimeMonitorTelemetryTerminal,
    ) {
        val callback = synchronized(lock) {
            if (!task.admissionPublished || task.terminalDelivered) {
                null
            } else {
                task.terminalDelivered = true
                task.onTerminal
            }
        } ?: return
        runCatching { callback(terminal) }
    }

    private fun recordRecovery(
        task: Task,
        result: AndroidBoundedAsyncRecoveryResult?,
    ): String? = synchronized(lock) {
        when (result) {
            AndroidBoundedAsyncRecoveryResult.Rotated -> {
                laneRotationCount += 1L
                null
            }
            AndroidBoundedAsyncRecoveryResult.Exhausted, null -> {
                laneExhaustionCount += 1L
                poisonLocked(
                    "runtime monitor telemetry ${task.claim.kind.wireValue} lane retirement " +
                        "is exhausted at claim ${task.claim.claimID}",
                )
            }
            AndroidBoundedAsyncRecoveryResult.NotRunning -> null
        }
    }

    private fun onDroppedBeforeRun(task: Task) {
        val effect = synchronized(lock) {
            terminalizeLocked(
                task,
                AndroidRuntimeMonitorTelemetryTerminalKind.LeaseRevokedBeforeStart,
                "runtime monitor telemetry pending claim was discarded",
            )
        }
        task.bootstrap.countDown()
        task.finished.countDown()
        effect?.let(::applyTerminalEffect)
    }

    private fun queuePositionStartBudget(
        kind: AndroidRuntimeMonitorTelemetryKind,
        tasksAhead: Int,
    ): Long {
        val base = startTimeout(kind)
        val predecessorBudget = runningTimeout(kind)
        if (tasksAhead <= 0) return base
        val extra = predecessorBudget.saturatedMultiply(tasksAhead.toLong())
        return base.saturatedAdd(extra)
    }

    private fun capacity(kind: AndroidRuntimeMonitorTelemetryKind): Int = when (kind) {
        AndroidRuntimeMonitorTelemetryKind.Event -> maxEventClaims
        AndroidRuntimeMonitorTelemetryKind.Probe -> maxProbeClaims
    }

    private fun startTimeout(kind: AndroidRuntimeMonitorTelemetryKind): Long = when (kind) {
        AndroidRuntimeMonitorTelemetryKind.Event -> eventStartTimeoutMs
        AndroidRuntimeMonitorTelemetryKind.Probe -> probeStartTimeoutMs
    }

    private fun runningTimeout(kind: AndroidRuntimeMonitorTelemetryKind): Long = when (kind) {
        AndroidRuntimeMonitorTelemetryKind.Event -> eventRunningTimeoutMs
        AndroidRuntimeMonitorTelemetryKind.Probe -> probeRunningTimeoutMs
    }

    private fun execution(
        kind: AndroidRuntimeMonitorTelemetryKind,
    ): AndroidRuntimeMonitorTelemetryExecutionPort = when (kind) {
        AndroidRuntimeMonitorTelemetryKind.Event -> eventExecution
        AndroidRuntimeMonitorTelemetryKind.Probe -> probeExecution
    }

    private fun scheduleDeadline(
        delayMs: Long,
        action: () -> Unit,
    ): AndroidBoundedDeadlineHandle? = try {
        deadlines.schedule(delayMs, action)
    } catch (_: Throwable) {
        null
    }

    private fun safeCancel(handle: AndroidBoundedDeadlineHandle) {
        runCatching { handle.cancelAndAwait(DEADLINE_CANCELLATION_TIMEOUT_MS) }
    }

    private fun poisonLocked(detail: String): String? {
        if (poisonDetail != null) return null
        poisonDetail = detail
        return detail
    }

    private class Task(
        private val owner: AndroidRuntimeMonitorTelemetryOwner,
        val claim: AndroidRuntimeMonitorTelemetryClaim,
        val admittedElapsedMs: Long,
        val startBudgetMs: Long,
        val onTerminal: (AndroidRuntimeMonitorTelemetryTerminal) -> Unit,
        val action: (AndroidRuntimeMonitorTelemetryClaim) -> Unit,
        val submissionThread: Thread,
    ) : AndroidBoundedAsyncTask {
        val bootstrap = CountDownLatch(1)
        val finished = CountDownLatch(1)
        val submissionReturned = AtomicBoolean(false)
        var phase = AndroidRuntimeMonitorTelemetryTaskPhase.Pending
        var terminal: AndroidRuntimeMonitorTelemetryTerminal? = null
        var admissionPublished = false
        var terminalDelivered = false
        var startDeadline: AndroidBoundedDeadlineHandle? = null
        var runningDeadline: AndroidBoundedDeadlineHandle? = null
        @Volatile
        var lane: ThreadPoolExecutor? = null
        var runActive = false
        var runThread: Thread? = null

        override fun bindExecutionLane(lane: ThreadPoolExecutor) {
            this.lane = lane
        }

        override fun executionLane(): ThreadPoolExecutor? = lane
        override fun isPendingBeforeRun(): Boolean = synchronized(owner.lock) {
            phase == AndroidRuntimeMonitorTelemetryTaskPhase.Pending && terminal == null
        }
        override fun isRunning(): Boolean = synchronized(owner.lock) { runActive }
        override fun cancelBeforeRun() = owner.onDroppedBeforeRun(this)
        override fun interruptIfRunning() {
            synchronized(owner.lock) { runThread }?.interrupt()
        }
        override fun run() = owner.taskRun(this)
        fun snapshot() = AndroidRuntimeMonitorTelemetryTaskSnapshot(
            claim = claim,
            phase = phase,
            admittedElapsedMs = admittedElapsedMs,
        )
    }

    private data class TerminalEffect(
        val task: Task,
        val terminal: AndroidRuntimeMonitorTelemetryTerminal,
        val phase: AndroidRuntimeMonitorTelemetryTaskPhase,
        val deadlines: List<AndroidBoundedDeadlineHandle>,
    )

    private companion object {
        const val DEFAULT_START_TIMEOUT_MS = 2_000L
        const val DEFAULT_EVENT_RUNNING_TIMEOUT_MS = 20_000L
        const val DEFAULT_PROBE_RUNNING_TIMEOUT_MS = 35_000L
        // Connection events, DNS, target evidence and route snapshots each own
        // one coalesced claim. They share one serial worker, not four workers.
        const val DEFAULT_MAX_EVENT_CLAIMS = 4
        const val DEFAULT_MAX_PROBE_CLAIMS = 16
        const val DEFAULT_MAX_LIVE_RETIRED_LANES = 1
        const val DEFAULT_DEADLINE_CAPACITY = 40
        const val DEADLINE_CANCELLATION_TIMEOUT_MS = 100L
    }
}

/** One process owner; monitor and Service replacement only rotate exact leases. */
internal object AndroidNetpilotRuntimeMonitorTelemetryProcessOwner :
    AndroidRuntimeMonitorTelemetryOwnerPort {
    private val delegate by lazy(LazyThreadSafetyMode.SYNCHRONIZED) {
        AndroidRuntimeMonitorTelemetryOwner(
            poisonProcess = { detail ->
                NetpilotLog.e("NetpilotRuntime", detail)
            },
        )
    }

    override fun attach(
        subject: AndroidRuntimeMonitorTelemetrySubject,
        acceptLease: (AndroidRuntimeMonitorTelemetryLease) -> Boolean,
    ): AndroidRuntimeMonitorTelemetryAttachResult = delegate.attach(subject, acceptLease)

    override fun admit(
        lease: AndroidRuntimeMonitorTelemetryLease,
        kind: AndroidRuntimeMonitorTelemetryKind,
        coalesceKey: String,
        onTerminal: (AndroidRuntimeMonitorTelemetryTerminal) -> Unit,
        action: (AndroidRuntimeMonitorTelemetryClaim) -> Unit,
    ): AndroidRuntimeMonitorTelemetryAdmission = delegate.admit(
        lease,
        kind,
        coalesceKey,
        onTerminal,
        action,
    )

    override fun isCurrent(claim: AndroidRuntimeMonitorTelemetryClaim): Boolean =
        delegate.isCurrent(claim)

    override fun stop(
        lease: AndroidRuntimeMonitorTelemetryLease,
        timeoutMs: Long,
    ): AndroidRuntimeMonitorTelemetryStopResult = delegate.stop(lease, timeoutMs)

    override fun snapshot(): AndroidRuntimeMonitorTelemetryOwnerSnapshot = delegate.snapshot()
}

private fun Long.saturatedAdd(other: Long): Long =
    if (this > Long.MAX_VALUE - other) Long.MAX_VALUE else this + other

private fun Long.saturatedMultiply(other: Long): Long = when {
    this == 0L || other == 0L -> 0L
    this > Long.MAX_VALUE / other -> Long.MAX_VALUE
    else -> this * other
}
