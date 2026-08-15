package app.netpilot.android

import android.app.Activity
import android.app.job.JobInfo
import android.app.job.JobParameters
import android.app.job.JobScheduler
import android.app.job.JobService
import android.content.BroadcastReceiver
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.os.PersistableBundle
import android.os.SystemClock
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.RejectedExecutionException
import java.util.concurrent.atomic.AtomicReference
import org.json.JSONObject

/** Framework scheduler admission is the short-lived broadcast operation. */
internal object NotificationStopProcessDeathDebugJobScheduler {
    fun schedule(
        context: Context,
        key: NotificationStopProcessDeathDebugWorkKey,
    ): Boolean {
        val appContext = context.applicationContext
        val component = ComponentName(appContext, serviceClass(key.operation))
        val extras = PersistableBundle().apply {
            putString(OPERATION_KEY, key.operation.wireName)
            putString(SCENARIO_TOKEN_KEY, key.scenarioToken)
        }
        val job = JobInfo.Builder(jobID(key.operation), component)
            .setMinimumLatency(0L)
            .setOverrideDeadline(0L)
            .setExtras(extras)
            .build()
        val scheduler = appContext.getSystemService(JobScheduler::class.java)
        return scheduler.schedule(job) == JobScheduler.RESULT_SUCCESS
    }

    fun cancel(context: Context, operation: NotificationStopProcessDeathDebugOperation) {
        context.applicationContext
            .getSystemService(JobScheduler::class.java)
            .cancel(jobID(operation))
    }

    fun decode(params: JobParameters): NotificationStopProcessDeathDebugWorkKey? = runCatching {
        val operation = requireNotNull(
            NotificationStopProcessDeathDebugOperation.fromWireName(
                params.extras.getString(OPERATION_KEY),
            ),
        ) { "notification Stop debug Job operation is invalid" }
        check(params.jobId == jobID(operation)) {
            "notification Stop debug Job ID crossed operations"
        }
        NotificationStopProcessDeathDebugWorkKey(
            operation = operation,
            scenarioToken = requireNotNull(params.extras.getString(SCENARIO_TOKEN_KEY)) {
                "notification Stop debug Job scenario token is missing"
            },
        )
    }.getOrNull()

    private fun jobID(operation: NotificationStopProcessDeathDebugOperation): Int =
        when (operation) {
            NotificationStopProcessDeathDebugOperation.Arm -> 0x4e50_0201
            NotificationStopProcessDeathDebugOperation.Cleanup -> 0x4e50_0202
            NotificationStopProcessDeathDebugOperation.Dispatch -> 0x4e50_0203
            NotificationStopProcessDeathDebugOperation.Probe -> 0x4e50_0204
        }

    private fun serviceClass(operation: NotificationStopProcessDeathDebugOperation): Class<*> =
        when (operation) {
            NotificationStopProcessDeathDebugOperation.Arm,
            NotificationStopProcessDeathDebugOperation.Cleanup,
            -> NotificationStopProcessDeathControlJobService::class.java
            NotificationStopProcessDeathDebugOperation.Dispatch ->
                NotificationStopProcessDeathDispatchJobService::class.java
            NotificationStopProcessDeathDebugOperation.Probe ->
                NotificationStopProcessDeathProbeJobService::class.java
        }

    private const val OPERATION_KEY = "netpilot_notification_stop_operation"
    private const val SCENARIO_TOKEN_KEY = "netpilot_notification_stop_scenario_token"
}

/** Shared receiver ingress: freeze, validate, durably schedule, apply result once, and return. */
internal object NotificationStopProcessDeathDebugReceiverIngress {
    fun receive(
        receiver: BroadcastReceiver,
        context: Context,
        intent: Intent,
        allowed: Set<NotificationStopProcessDeathDebugOperation>,
    ) {
        val pending = receiver.goAsync()
        val appContext = context.applicationContext
        var scheduledKey: NotificationStopProcessDeathDebugWorkKey? = null
        val completion = NotificationStopProcessDeathPendingCompletion(
            applyResult = { success, data ->
                pending.resultCode = if (success) Activity.RESULT_OK else Activity.RESULT_CANCELED
                pending.resultData = data
            },
            finishPending = pending::finish,
            cancelAdmission = {
                scheduledKey?.let { key ->
                    NotificationStopProcessDeathDebugJobScheduler.cancel(
                        appContext,
                        key.operation,
                    )
                }
            },
            reportFailure = { stage, failure ->
                recordFailure(
                    context = appContext,
                    key = scheduledKey,
                    stage = "receiver-$stage",
                    failure = failure,
                )
            },
            reportReporterFailure = { stage, failure ->
                NetpilotLog.e(
                    "NotificationStopDeath",
                    "notification Stop debug receiver reporter failed at $stage",
                    failure,
                )
            },
        )
        try {
            val frozenIntent = Intent(intent)
            val operation = requireNotNull(operation(frozenIntent.action)) {
                "unsupported notification Stop process-death action"
            }
            require(operation in allowed) {
                "notification Stop process-death action crossed receiver roles"
            }
            val key = NotificationStopProcessDeathDebugWorkKey(
                operation = operation,
                scenarioToken = NotificationStopProcessDeathDebugStore.requireScenarioToken(
                    frozenIntent,
                ),
            )
            scheduledKey = key
            if (operation == NotificationStopProcessDeathDebugOperation.Arm) {
                NotificationStopProcessDeathDebugStore.prepareScenario(appContext)
            }
            if (!NotificationStopProcessDeathDebugJobScheduler.schedule(appContext, key)) {
                throw RejectedExecutionException(
                    "notification Stop debug JobScheduler rejected ${operation.wireName}",
                )
            }
            completion.applyAndFinish(
                true,
                "notification_stop_process_death_${operation.wireName}_accepted",
            )
        } catch (failure: Throwable) {
            recordFailure(
                context = appContext,
                key = scheduledKey,
                stage = "receiver-admission",
                failure = failure,
            )
            completion.applyAndFinish(
                false,
                "notification_stop_process_death_admission_failed:" +
                    (failure.message ?: failure.javaClass.simpleName),
            )
        }
    }

    private fun operation(action: String?): NotificationStopProcessDeathDebugOperation? =
        when (action) {
            NotificationStopProcessDeathDebugStore.ACTION_ARM ->
                NotificationStopProcessDeathDebugOperation.Arm
            NotificationStopProcessDeathDebugStore.ACTION_CLEANUP ->
                NotificationStopProcessDeathDebugOperation.Cleanup
            NotificationStopProcessDeathDebugStore.ACTION_DISPATCH ->
                NotificationStopProcessDeathDebugOperation.Dispatch
            NotificationStopProcessDeathDebugStore.ACTION_PROBE ->
                NotificationStopProcessDeathDebugOperation.Probe
            else -> null
        }
}

/** Completion owned by one JobService callback; framework stop consumes it without jobFinished. */
internal class NotificationStopProcessDeathDebugJobLease(
    private val finishJob: () -> Unit,
) : NotificationStopProcessDeathDebugTaskCompletion {
    private val state = AtomicReference(State.Pending)

    override fun finish() {
        while (true) {
            when (state.get()) {
                State.Pending -> if (state.compareAndSet(State.Pending, State.Completed)) return
                State.Active -> if (state.compareAndSet(State.Active, State.Finished)) {
                    finishJob()
                    return
                }
                State.Completed,
                State.Finished,
                State.Stopped,
                -> return
            }
        }
    }

    fun activate(): Boolean {
        while (true) {
            when (state.get()) {
                State.Pending -> if (state.compareAndSet(State.Pending, State.Active)) return true
                State.Active -> return true
                State.Completed,
                State.Finished,
                State.Stopped,
                -> return false
            }
        }
    }

    fun stop() {
        while (true) {
            when (val current = state.get()) {
                State.Completed,
                State.Finished,
                State.Stopped,
                -> return
                State.Pending,
                State.Active,
                -> if (state.compareAndSet(current, State.Stopped)) return
            }
        }
    }

    private enum class State {
        Pending,
        Active,
        Completed,
        Finished,
        Stopped,
    }
}

/** One debug-only owner instance per Linux process. */
internal object NotificationStopProcessDeathDebugProcessRuntime {
    private val lock = Any()

    @Volatile
    private var owner: NotificationStopProcessDeathDebugAsyncOwner? = null

    fun admit(
        context: Context,
        request: NotificationStopProcessDeathDebugWorkRequest,
        completion: NotificationStopProcessDeathDebugTaskCompletion,
    ): NotificationStopProcessDeathDebugAdmission = owner(context).admit(request, completion)

    fun stop(key: NotificationStopProcessDeathDebugWorkKey): Boolean = owner?.stop(key) ?: false

    private fun owner(context: Context): NotificationStopProcessDeathDebugAsyncOwner =
        owner ?: synchronized(lock) {
            owner ?: createOwner(context.applicationContext).also { owner = it }
        }

    private fun createOwner(context: Context) = NotificationStopProcessDeathDebugAsyncOwner(
        execution = NotificationStopProcessDeathDebugBoundedExecutionPort(),
        deadlines = NotificationStopProcessDeathDebugBoundedDeadlinePort(),
        elapsedMs = SystemClock::elapsedRealtime,
        publishOutcome = { _, ticket, outcome ->
            val name = outcome.evidenceFile ?: return@NotificationStopProcessDeathDebugAsyncOwner
            val document = JSONObject(checkNotNull(outcome.evidence))
                .put("task_id", ticket.taskID)
                .put("owner_generation", ticket.ownerGeneration)
            require(document.getString("scenario_token") == ticket.key.scenarioToken) {
                "notification Stop debug outcome token crossed task tickets"
            }
            NotificationStopProcessDeathDebugStore.write(context, name, document)
        },
        publishSuccessTerminal = { terminal ->
            NotificationStopProcessDeathDebugStore.write(
                context,
                NotificationStopProcessDeathDebugStore.TASK_FILE,
                terminalDocument(terminal),
            )
        },
        publishFailureTerminal = { terminal ->
            recordFailure(
                context = context,
                key = terminal.ticket.key,
                stage = "owner-${terminal.kind.name}",
                failure = terminal.failure ?: IllegalStateException(terminal.detail),
                ticket = terminal.ticket,
                terminal = terminal,
            )
        },
        reportReporterFailure = { stage, failure ->
            NetpilotLog.e(
                "NotificationStopDeath",
                "notification Stop debug evidence reporter failed at $stage",
                failure,
            )
        },
    )

    private fun terminalDocument(terminal: NotificationStopProcessDeathDebugTerminal) =
        JSONObject()
            .put("schema_version", NotificationStopProcessDeathDebugStore.SCHEMA_VERSION)
            .put("scenario", "notification_stop_process_death")
            .put("scenario_token", terminal.ticket.key.scenarioToken)
            .put("operation", terminal.ticket.key.operation.wireName)
            .put("kind", terminal.kind.name)
            .put("task_id", terminal.ticket.taskID)
            .put("owner_generation", terminal.ticket.ownerGeneration)
            .put("admitted_elapsed_ms", terminal.admittedElapsedMs)
            .put("terminal_elapsed_ms", terminal.terminalElapsedMs)
            .put("recorded_unix_ms", System.currentTimeMillis())
            .put("timeout_ms", terminal.timeoutMs)
            .put("outcome_known", terminal.outcomeKnown)
            .put("process", currentProcessIdentity().json())
}

/** Shared JobService implementation; concrete components remain process-pinned in the manifest. */
abstract class NotificationStopProcessDeathDebugJobService(
    private vararg val allowedOperations: String,
) : JobService() {
    private val leases = ConcurrentHashMap<NotificationStopProcessDeathDebugWorkKey, NotificationStopProcessDeathDebugJobLease>()

    final override fun onStartJob(params: JobParameters): Boolean {
        val key = NotificationStopProcessDeathDebugJobScheduler.decode(params)
        if (key == null || key.operation.wireName !in allowedOperations) {
            recordFailure(
                context = applicationContext,
                key = key,
                stage = "job-start-decode",
                failure = IllegalArgumentException("notification Stop debug Job request is invalid"),
            )
            return false
        }
        lateinit var lease: NotificationStopProcessDeathDebugJobLease
        lease = NotificationStopProcessDeathDebugJobLease {
            leases.remove(key, lease)
            jobFinished(params, false)
        }
        val previous = leases.putIfAbsent(key, lease)
        if (previous != null) {
            recordFailure(
                context = applicationContext,
                key = key,
                stage = "job-start-duplicate",
                failure = IllegalStateException("notification Stop debug Job lease is duplicated"),
            )
            return false
        }
        return try {
            val admission = NotificationStopProcessDeathDebugProcessRuntime.admit(
                applicationContext,
                NotificationStopProcessDeathDebugWorkRequest(key) { permit ->
                    executeNotificationStopProcessDeathDebugWork(
                        applicationContext,
                        key,
                        permit,
                    )
                },
                lease,
            )
            val active = admission is NotificationStopProcessDeathDebugAdmission.Accepted &&
                lease.activate()
            if (!active) {
                leases.remove(key, lease)
                lease.stop()
            }
            active
        } catch (failure: Throwable) {
            recordFailure(
                context = applicationContext,
                key = key,
                stage = "job-start-admission",
                failure = failure,
            )
            leases.remove(key, lease)
            lease.stop()
            NotificationStopProcessDeathDebugProcessRuntime.stop(key)
            false
        }
    }

    final override fun onStopJob(params: JobParameters): Boolean {
        val key = NotificationStopProcessDeathDebugJobScheduler.decode(params) ?: return false
        // JobScheduler already reclaimed this lease. Stop it before owner terminalization so the
        // owner's exact completion path cannot call jobFinished for stopped JobParameters.
        leases.remove(key)?.stop()
        NotificationStopProcessDeathDebugProcessRuntime.stop(key)
        return false
    }
}

class NotificationStopProcessDeathControlJobService :
    NotificationStopProcessDeathDebugJobService("arm", "cleanup")

class NotificationStopProcessDeathDispatchJobService :
    NotificationStopProcessDeathDebugJobService("dispatch")

class NotificationStopProcessDeathProbeJobService :
    NotificationStopProcessDeathDebugJobService("probe")
