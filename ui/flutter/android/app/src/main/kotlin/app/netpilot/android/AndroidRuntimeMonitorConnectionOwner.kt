package app.netpilot.android

/** Exact process-local identity for one runtime-monitor connection thread. */
internal data class AndroidRuntimeMonitorConnectionTicket(
    val generation: Long,
) {
    init {
        require(generation > 0) { "runtime monitor connection generation must be positive" }
    }
}

internal sealed interface AndroidRuntimeMonitorConnectionAdmission {
    data class Admitted(
        val ticket: AndroidRuntimeMonitorConnectionTicket,
    ) : AndroidRuntimeMonitorConnectionAdmission

    data class Rejected(
        val detail: String,
        val processPoisoned: Boolean,
    ) : AndroidRuntimeMonitorConnectionAdmission
}

internal enum class AndroidRuntimeMonitorConnectionStopKind {
    Stopped,
    AlreadyStopped,
    Stale,
    TimedOut,
}

internal data class AndroidRuntimeMonitorConnectionStopResult(
    val kind: AndroidRuntimeMonitorConnectionStopKind,
    val detail: String,
)

internal data class AndroidRuntimeMonitorConnectionOwnerSnapshot(
    val activeGeneration: Long?,
    val taskCompleted: Boolean,
    val processPoisoned: Boolean,
    val poisonDetail: String?,
)

internal interface AndroidRuntimeMonitorConnectionOwnerPort {
    /**
     * Publishes [ticket] before starting the thread. Returning false from [acceptTicket] proves the
     * task never ran. This closes the start/stop race without exposing an unowned connection task.
     */
    fun launch(
        acceptTicket: (AndroidRuntimeMonitorConnectionTicket) -> Boolean,
        task: () -> Unit,
    ): AndroidRuntimeMonitorConnectionAdmission

    /** Waits for the exact connection thread to exit; a stale ticket never affects a newer owner. */
    fun stop(
        ticket: AndroidRuntimeMonitorConnectionTicket,
        timeoutMs: Long,
    ): AndroidRuntimeMonitorConnectionStopResult

    fun snapshot(): AndroidRuntimeMonitorConnectionOwnerSnapshot
}

internal fun interface AndroidRuntimeMonitorConnectionThreadFactory {
    fun create(name: String, task: () -> Unit): Thread
}

/**
 * Exact, bounded owner for the process-wide runtime-monitor connection thread.
 *
 * The completed task remains owned until [Thread.join] proves that its thread exited. A timeout or
 * an overlapping admission permanently poisons this owner and the process runtime: late completion
 * may release the thread handle, but it can never make the process eligible for another owner or an
 * owner-free durable checkpoint.
 */
internal class AndroidRuntimeMonitorConnectionOwner(
    private val threadFactory: AndroidRuntimeMonitorConnectionThreadFactory =
        AndroidRuntimeMonitorConnectionThreadFactory { name, task ->
            Thread(task, name).apply { isDaemon = true }
        },
    private val poisonProcess: (String) -> Unit,
) : AndroidRuntimeMonitorConnectionOwnerPort {
    private data class ActiveTask(
        val ticket: AndroidRuntimeMonitorConnectionTicket,
        val thread: Thread,
        var taskCompleted: Boolean = false,
    )

    private val lock = Any()
    private var nextGeneration = 0L
    private var lastStoppedGeneration = 0L
    private var activeTask: ActiveTask? = null
    private var poisonDetail: String? = null

    override fun launch(
        acceptTicket: (AndroidRuntimeMonitorConnectionTicket) -> Boolean,
        task: () -> Unit,
    ): AndroidRuntimeMonitorConnectionAdmission {
        var poisonAfterUnlock: String? = null
        val admission = synchronized(lock) {
            poisonDetail?.let { detail ->
                return@synchronized AndroidRuntimeMonitorConnectionAdmission.Rejected(
                    detail = "runtime monitor connection owner is poisoned: $detail",
                    processPoisoned = true,
                )
            }
            activeTask?.let { active ->
                val detail =
                    "runtime monitor connection generation ${active.ticket.generation} is still owned"
                poisonAfterUnlock = poisonLocked(detail)
                return@synchronized AndroidRuntimeMonitorConnectionAdmission.Rejected(
                    detail = detail,
                    processPoisoned = true,
                )
            }
            if (nextGeneration == Long.MAX_VALUE) {
                val detail = "runtime monitor connection generation exhausted"
                poisonAfterUnlock = poisonLocked(detail)
                return@synchronized AndroidRuntimeMonitorConnectionAdmission.Rejected(
                    detail = detail,
                    processPoisoned = true,
                )
            }

            val ticket = AndroidRuntimeMonitorConnectionTicket(nextGeneration + 1L)
            val thread = try {
                threadFactory.create("netpilot-runtime-monitor-${ticket.generation}") {
                    try {
                        task()
                    } finally {
                        synchronized(lock) {
                            activeTask
                                ?.takeIf { it.ticket == ticket }
                                ?.taskCompleted = true
                        }
                    }
                }
            } catch (failure: Throwable) {
                return@synchronized AndroidRuntimeMonitorConnectionAdmission.Rejected(
                    detail = "runtime monitor connection thread creation failed: " +
                        (failure.message ?: failure.javaClass.simpleName),
                    processPoisoned = false,
                )
            }
            val active = ActiveTask(ticket = ticket, thread = thread)
            activeTask = active
            nextGeneration = ticket.generation
            val accepted = try {
                acceptTicket(ticket)
            } catch (failure: Throwable) {
                activeTask = null
                lastStoppedGeneration = ticket.generation
                return@synchronized AndroidRuntimeMonitorConnectionAdmission.Rejected(
                    detail = "runtime monitor connection ticket publication failed: " +
                        (failure.message ?: failure.javaClass.simpleName),
                    processPoisoned = false,
                )
            }
            if (!accepted) {
                activeTask = null
                lastStoppedGeneration = ticket.generation
                return@synchronized AndroidRuntimeMonitorConnectionAdmission.Rejected(
                    detail = "runtime monitor rejected its connection ticket before thread start",
                    processPoisoned = false,
                )
            }
            try {
                thread.start()
            } catch (failure: Throwable) {
                activeTask = null
                lastStoppedGeneration = ticket.generation
                return@synchronized AndroidRuntimeMonitorConnectionAdmission.Rejected(
                    detail = "runtime monitor connection thread start failed: " +
                        (failure.message ?: failure.javaClass.simpleName),
                    processPoisoned = false,
                )
            }
            AndroidRuntimeMonitorConnectionAdmission.Admitted(ticket)
        }
        poisonAfterUnlock?.let(poisonProcess)
        return admission
    }

    override fun stop(
        ticket: AndroidRuntimeMonitorConnectionTicket,
        timeoutMs: Long,
    ): AndroidRuntimeMonitorConnectionStopResult {
        require(timeoutMs > 0) { "runtime monitor connection stop timeout must be positive" }
        val owned = synchronized(lock) {
            val active = activeTask
            when {
                active?.ticket == ticket -> active
                ticket.generation <= lastStoppedGeneration -> null
                else -> return AndroidRuntimeMonitorConnectionStopResult(
                    kind = AndroidRuntimeMonitorConnectionStopKind.Stale,
                    detail = "runtime monitor connection ticket is not the active generation",
                )
            }
        }
        if (owned == null) {
            return AndroidRuntimeMonitorConnectionStopResult(
                kind = AndroidRuntimeMonitorConnectionStopKind.AlreadyStopped,
                detail = "runtime monitor connection thread was already joined",
            )
        }

        val exited = try {
            if (Thread.currentThread() === owned.thread) {
                false
            } else {
                owned.thread.join(timeoutMs)
                !owned.thread.isAlive
            }
        } catch (_: InterruptedException) {
            Thread.currentThread().interrupt()
            false
        }
        if (!exited) {
            val detail =
                "runtime monitor connection generation ${ticket.generation} did not exit " +
                    "within ${timeoutMs}ms"
            val poisonAfterUnlock = synchronized(lock) { poisonLocked(detail) }
            poisonAfterUnlock?.let(poisonProcess)
            return AndroidRuntimeMonitorConnectionStopResult(
                kind = AndroidRuntimeMonitorConnectionStopKind.TimedOut,
                detail = detail,
            )
        }

        return synchronized(lock) {
            val current = activeTask
            if (current?.ticket == ticket) {
                activeTask = null
                lastStoppedGeneration = maxOf(lastStoppedGeneration, ticket.generation)
                AndroidRuntimeMonitorConnectionStopResult(
                    kind = AndroidRuntimeMonitorConnectionStopKind.Stopped,
                    detail = "runtime monitor connection thread exited",
                )
            } else if (ticket.generation <= lastStoppedGeneration) {
                AndroidRuntimeMonitorConnectionStopResult(
                    kind = AndroidRuntimeMonitorConnectionStopKind.AlreadyStopped,
                    detail = "runtime monitor connection thread was already joined",
                )
            } else {
                AndroidRuntimeMonitorConnectionStopResult(
                    kind = AndroidRuntimeMonitorConnectionStopKind.Stale,
                    detail = "runtime monitor connection owner changed during exact join",
                )
            }
        }
    }

    override fun snapshot(): AndroidRuntimeMonitorConnectionOwnerSnapshot = synchronized(lock) {
        AndroidRuntimeMonitorConnectionOwnerSnapshot(
            activeGeneration = activeTask?.ticket?.generation,
            taskCompleted = activeTask?.taskCompleted == true,
            processPoisoned = poisonDetail != null,
            poisonDetail = poisonDetail,
        )
    }

    /** Returns the detail only for the transition that must publish process poison. */
    private fun poisonLocked(detail: String): String? {
        if (poisonDetail != null) return null
        poisonDetail = detail
        return detail
    }
}

/** One process owner; Service replacement and monitor replacement never rotate its generation. */
internal object AndroidNetpilotRuntimeMonitorConnectionProcessOwner :
    AndroidRuntimeMonitorConnectionOwnerPort {
    private val delegate by lazy(LazyThreadSafetyMode.SYNCHRONIZED) {
        AndroidRuntimeMonitorConnectionOwner(
            poisonProcess = { detail ->
                AndroidNetpilotTunnelNativeWorker.markRestartRequired(detail)
                NetpilotLog.e("NetpilotRuntime", detail)
            },
        )
    }

    override fun launch(
        acceptTicket: (AndroidRuntimeMonitorConnectionTicket) -> Boolean,
        task: () -> Unit,
    ): AndroidRuntimeMonitorConnectionAdmission = delegate.launch(acceptTicket, task)

    override fun stop(
        ticket: AndroidRuntimeMonitorConnectionTicket,
        timeoutMs: Long,
    ): AndroidRuntimeMonitorConnectionStopResult = delegate.stop(ticket, timeoutMs)

    override fun snapshot(): AndroidRuntimeMonitorConnectionOwnerSnapshot = delegate.snapshot()
}
