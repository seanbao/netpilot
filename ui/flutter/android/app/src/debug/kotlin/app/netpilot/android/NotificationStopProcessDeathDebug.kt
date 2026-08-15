package app.netpilot.android

import android.app.Activity
import android.app.ActivityManager
import android.app.ApplicationExitInfo
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.ContentProvider
import android.content.ContentValues
import android.content.Context
import android.content.Intent
import android.database.Cursor
import android.net.Uri
import android.os.Build
import android.os.Process
import android.os.SystemClock
import android.system.OsConstants
import android.util.AtomicFile
import java.io.ByteArrayOutputStream
import java.io.File
import java.io.InputStream
import org.json.JSONArray
import org.json.JSONObject

/** Debug-only files and wire contract for the host-driven notification Stop process-death gate. */
internal object NotificationStopProcessDeathDebugStore {
    const val SCHEMA_VERSION = 4
    const val BOOTSTRAP_FILE = "notification-stop-process-death-bootstrap.json"
    const val SEED_FILE = "notification-stop-process-death-seed.json"
    const val DISPATCH_FILE = "notification-stop-process-death-dispatch.json"
    const val RECEIVER_FILE = "notification-stop-process-death-receiver.json"
    const val REOPEN_FILE = "notification-stop-process-death-reopen.json"
    const val FAILURE_FILE = "notification-stop-process-death-failure.json"
    const val TASK_FILE = "notification-stop-process-death-task.json"

    const val ACTION_ARM =
        "app.netpilot.android.DEBUG_NOTIFICATION_STOP_PROCESS_DEATH_ARM"
    const val ACTION_DISPATCH =
        "app.netpilot.android.DEBUG_NOTIFICATION_STOP_PROCESS_DEATH_DISPATCH"
    const val ACTION_PROBE =
        "app.netpilot.android.DEBUG_NOTIFICATION_STOP_PROCESS_DEATH_PROBE"
    const val ACTION_CLEANUP =
        "app.netpilot.android.DEBUG_NOTIFICATION_STOP_PROCESS_DEATH_CLEANUP"
    const val EXTRA_SCENARIO_TOKEN = "netpilot_notification_stop_scenario_token"

    const val NOTIFICATION_ID = 42_044
    const val NOTIFICATION_CHANNEL = "netpilot-notification-stop-process-death"

    private val scenarioTokenPattern = Regex("[0-9a-f]{32}")

    fun requireScenarioToken(intent: Intent): String =
        requireNotNull(intent.getStringExtra(EXTRA_SCENARIO_TOKEN)) {
            "notification Stop process-death scenario token is missing"
        }.also { value ->
            require(scenarioTokenPattern.matches(value)) {
                "notification Stop process-death scenario token is invalid"
            }
        }

    fun writeBootstrap(
        context: Context,
        profileID: String,
        authority: AndroidPlatformStateAuthority,
    ) {
        val session = requireNotNull(authority.tunnelSession) {
            "notification Stop bootstrap has no tunnel session"
        }
        require(session.phase == AndroidTunnelSessionPhase.Stopped) {
            "notification Stop bootstrap tunnel is not Stopped"
        }
        write(
            context,
            BOOTSTRAP_FILE,
            JSONObject()
                .put("schema_version", SCHEMA_VERSION)
                .put("scenario", "notification_stop_process_death")
                .put("recorded_unix_ms", System.currentTimeMillis())
                .put("recorded_elapsed_ms", SystemClock.elapsedRealtime())
                .put("process", currentProcessIdentity().json())
                .put("profile_id", profileID)
                .put("host", hostJSON(authority))
                .put("tunnel", tunnelJSON(session)),
        )
    }

    @Synchronized
    fun write(context: Context, name: String, document: JSONObject) {
        require(name in fileNames) { "unknown notification Stop debug file" }
        val atomic = AtomicFile(File(context.filesDir, name))
        val output = atomic.startWrite()
        try {
            output.write(document.toString().toByteArray(Charsets.UTF_8))
            atomic.finishWrite(output)
        } catch (failure: Throwable) {
            try {
                atomic.failWrite(output)
            } catch (rollbackFailure: Throwable) {
                failure.addSuppressed(rollbackFailure)
            }
            throw failure
        }
    }

    @Synchronized
    fun read(context: Context, name: String): JSONObject {
        require(name in fileNames) { "unknown notification Stop debug file" }
        val atomic = AtomicFile(File(context.filesDir, name))
        val bytes = atomic.openRead().use { input ->
            readBounded(input, "notification Stop process-death $name")
        }
        return JSONObject(bytes.toString(Charsets.UTF_8)).also { document ->
            require(document.getInt("schema_version") == SCHEMA_VERSION) {
                "notification Stop debug schema is invalid"
            }
        }
    }

    fun exists(context: Context, name: String): Boolean {
        val file = File(context.filesDir, name)
        return file.exists() || File("${file.path}.bak").exists()
    }

    fun cleanup(context: Context) {
        fileNames.forEach { name -> AtomicFile(File(context.filesDir, name)).delete() }
        val manager = context.getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager
        manager.cancel(NOTIFICATION_ID)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            manager.deleteNotificationChannel(NOTIFICATION_CHANNEL)
        }
    }

    fun prepareScenario(context: Context) {
        setOf(SEED_FILE, DISPATCH_FILE, RECEIVER_FILE, REOPEN_FILE, FAILURE_FILE, TASK_FILE)
            .forEach { name -> AtomicFile(File(context.filesDir, name)).delete() }
    }

    fun hostJSON(authority: AndroidPlatformStateAuthority): JSONObject = JSONObject()
        .put("lineage", authority.host.version.lineage)
        .put("generation", authority.host.version.generation)
        .put("command_count", authority.host.commands.size)
        .put("dedupe_floor_unix_ms", authority.host.dedupeFloorUnixMs)

    fun tunnelJSON(session: AndroidTunnelSession): JSONObject = JSONObject()
        .put("ref_token", session.ref.token)
        .put("ref_generation", session.ref.generation)
        .put("revision", session.revision)
        .put("updated_unix_ms", session.updatedAt)
        .put("phase", session.phase.name)
        .put("profile_id", session.profileID)

    fun commandJSON(command: AndroidHostCommandRecord): JSONObject = JSONObject()
        .put("logical_id", command.ref.logicalID)
        .put("operation", command.ref.operation.name)
        .put("payload_fingerprint", command.ref.payloadFingerprint)
        .put("canonical_payload", command.canonicalPayload)
        .put("created_unix_ms", command.createdUnixMs)
        .put("expires_unix_ms", command.ref.expiresUnixMs)
        .put("updated_unix_ms", command.updatedUnixMs)
        .put("terminal_unix_ms", command.terminalUnixMs ?: JSONObject.NULL)
        .put("phase", command.phase.name)
        .put("state", command.state.name)
        .put(
            "target_tunnel",
            command.targetSession?.let { target ->
                JSONObject()
                    .put("ref_token", target.ref.token)
                    .put("ref_generation", target.ref.generation)
                    .put("revision", target.revision)
                    .put("updated_unix_ms", target.updatedUnixMs)
            } ?: JSONObject.NULL,
        )

    private fun readBounded(input: InputStream, name: String): ByteArray {
        val output = ByteArrayOutputStream()
        val buffer = ByteArray(16 * 1024)
        var total = 0
        while (true) {
            val count = input.read(buffer)
            if (count < 0) break
            if (count == 0) continue
            check(count <= MAX_BYTES - total) { "$name exceeds $MAX_BYTES bytes" }
            output.write(buffer, 0, count)
            total += count
        }
        return output.toByteArray()
    }

    private val fileNames = setOf(
        BOOTSTRAP_FILE,
        SEED_FILE,
        DISPATCH_FILE,
        RECEIVER_FILE,
        REOPEN_FILE,
        FAILURE_FILE,
        TASK_FILE,
    )
    private const val MAX_BYTES = 512 * 1024
}

internal data class NotificationStopDebugProcessIdentity(
    val pid: Int,
    val startTicks: Long,
    val processName: String,
    val bootID: String,
) {
    fun json(): JSONObject = JSONObject()
        .put("pid", pid)
        .put("start_ticks", startTicks)
        .put("process_name", processName)
        .put("boot_id", bootID)
}

internal fun currentProcessIdentity(): NotificationStopDebugProcessIdentity {
    val pid = Process.myPid()
    return NotificationStopDebugProcessIdentity(
        pid = pid,
        startTicks = requireNotNull(processStartTicks(pid)) {
            "cannot read current notification Stop process start ticks"
        },
        processName = File("/proc/self/cmdline").readText(Charsets.UTF_8).trimEnd('\u0000'),
        bootID = File("/proc/sys/kernel/random/boot_id").readText(Charsets.UTF_8).trim(),
    )
}

private fun processStartTicks(pid: Int): Long? = runCatching {
    val stat = File("/proc/$pid/stat").readText(Charsets.UTF_8)
    val close = stat.lastIndexOf(')')
    require(close > 0) { "process stat comm field is malformed" }
    val tail = stat.substring(close + 1).trim().split(Regex("\\s+"))
    // tail[0] is field 3 (state); field 22 (starttime) is therefore tail[19].
    tail[19].toLong()
}.getOrNull()

private fun sameProcessInstance(pid: Int, startTicks: Long): Boolean =
    processStartTicks(pid) == startTicks

private data class NotificationStopDebugActivityManagerExit(
    val observedUnixMs: Long,
    val observedElapsedMs: Long,
    val source: String,
    val recordedUnixMs: Long?,
    val reason: Int?,
    val status: Int?,
)

private fun waitForActivityManagerExit(
    context: Context,
    pid: Int,
    killRequestedUnixMs: Long,
    timeoutMs: Long,
): NotificationStopDebugActivityManagerExit? {
    val manager = context.getSystemService(ActivityManager::class.java)
    val deadline = SystemClock.elapsedRealtime() + timeoutMs
    var runningProcessAbsenceSamples = 0
    while (SystemClock.elapsedRealtime() <= deadline) {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            val exit = manager.getHistoricalProcessExitReasons(
                context.packageName,
                pid,
                1,
            ).singleOrNull { candidate ->
                candidate.pid == pid &&
                    candidate.processName == context.packageName &&
                    candidate.timestamp >= killRequestedUnixMs &&
                    candidate.reason == ApplicationExitInfo.REASON_SIGNALED &&
                    candidate.status == OsConstants.SIGKILL
            }
            if (exit != null) {
                return NotificationStopDebugActivityManagerExit(
                    observedUnixMs = System.currentTimeMillis(),
                    observedElapsedMs = SystemClock.elapsedRealtime(),
                    source = "historical_exit_info",
                    recordedUnixMs = exit.timestamp,
                    reason = exit.reason,
                    status = exit.status,
                )
            }
        } else {
            val running = manager.runningAppProcesses
            runningProcessAbsenceSamples = if (
                running != null && running.none { process -> process.pid == pid }
            ) {
                runningProcessAbsenceSamples + 1
            } else {
                0
            }
            if (runningProcessAbsenceSamples >= RUNNING_PROCESS_ABSENCE_SAMPLES) {
                return NotificationStopDebugActivityManagerExit(
                    observedUnixMs = System.currentTimeMillis(),
                    observedElapsedMs = SystemClock.elapsedRealtime(),
                    source = "running_app_processes",
                    recordedUnixMs = null,
                    reason = null,
                    status = null,
                )
            }
        }
        Thread.sleep(20)
    }
    return null
}

/** Default-process debug control: starts from Stopped Authority and publishes the real Stop action. */
class NotificationStopProcessDeathControlReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        NotificationStopProcessDeathDebugReceiverIngress.receive(
            receiver = this,
            context = context,
            intent = intent,
            allowed = setOf(
                NotificationStopProcessDeathDebugOperation.Arm,
                NotificationStopProcessDeathDebugOperation.Cleanup,
            ),
        )
    }

    internal companion object {
        fun execute(
            context: Context,
            key: NotificationStopProcessDeathDebugWorkKey,
            permit: NotificationStopProcessDeathDebugExecutionPermit,
        ): NotificationStopProcessDeathDebugOutcome = when (key.operation) {
            NotificationStopProcessDeathDebugOperation.Arm ->
                arm(context, key.scenarioToken, permit)
            NotificationStopProcessDeathDebugOperation.Cleanup -> {
                NotificationStopProcessDeathDebugStore.cleanup(context)
                context.stopService(Intent(context, NetpilotVpnService::class.java))
                NotificationStopProcessDeathDebugOutcome(
                    "notification_stop_process_death_cleanup_complete",
                )
            }
            else -> error("notification Stop debug operation crossed control role")
        }

        private fun arm(
            context: Context,
            scenarioToken: String,
            permit: NotificationStopProcessDeathDebugExecutionPermit,
        ): NotificationStopProcessDeathDebugOutcome {
        val bootstrap = NotificationStopProcessDeathDebugStore.read(
            context,
            NotificationStopProcessDeathDebugStore.BOOTSTRAP_FILE,
        )
        val composition = AndroidNetpilotPlatformStateProcessRuntime.acquire(context)
        val armStart = NotificationStopProcessDeathArmStartProvenancePolicy.awaitStable(
            composition = composition,
            bootstrap = bootstrap,
            permit = permit,
        )
        val authority = armStart.authority
        val session = armStart.session
        val target = requireNotNull(AndroidVpnNotificationStopTarget.active(authority)) {
            "reopened Authority cannot derive an active notification Stop target"
        }
        val content = AndroidPlatformNotificationContent.Active(
            title = "NetPilot process-death Stop gate",
            body = "Exact durable notification action",
        )
        val request = AndroidPlatformPublishNotificationRequest(
            operation = AndroidHostCommandOperation.UpdateUiPreferences,
            effectID = "e1:${scenarioToken}",
            claimFingerprint = "sha256:${scenarioToken.repeat(2)}",
            preferencesGeneration = authority.preferences?.generation ?: 1,
            hostStateVersion = authority.host.version,
            content = content,
            contentHash = AndroidPlatformNotificationReceiptPolicy.contentHash(content),
            stopTarget = target,
            languageTag = authority.preferences?.languageTag ?: "en",
            tunnelPhase = session.phase,
            profileID = session.profileID,
            recoveryRequired = false,
            corrupt = false,
        )
        val controller = AndroidVpnNotificationController(
            context = context,
            notificationID = NotificationStopProcessDeathDebugStore.NOTIFICATION_ID,
            channelID = NotificationStopProcessDeathDebugStore.NOTIFICATION_CHANNEL,
            activityClass = MainActivity::class.java,
            createStopIntent = { stopTarget ->
                AndroidVpnNotificationStopIntentCodec.create(context, stopTarget)
            },
            languageProvider = { "en" },
            onFailure = { throw it },
        )
        check(permit.canContinue()) {
            "notification Stop arm lost execution authority before publication"
        }
        val publication = controller.publishDurable(request)
        require(publication is AndroidPlatformNotificationPublicationResult.Refreshed) {
            "framework did not publish the exact notification Stop receipt: $publication"
        }
        val receiptHash = AndroidPlatformNotificationReceiptPolicy.receiptHash(
            AndroidPlatformNotificationReceiptPolicy.stamp(request),
        )
        val action = activeNotificationAction(context)
        val existing = existingStopAction(context, target)
        require(existing != null && existing == action) {
            "framework notification action is not the existing exact Stop token"
        }
        require(action.creatorPackage == context.packageName) {
            "framework notification Stop creator package is stale"
        }
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
            require(action.isBroadcast && action.isImmutable) {
                "framework notification Stop token is not immutable broadcast authority"
            }
        }
        val process = currentProcessIdentity()
        require(process.processName == context.packageName) {
            "notification Stop arm did not run in the default process"
        }
        check(permit.canContinue()) {
            "notification Stop arm lost execution authority before evidence"
        }
        val evidence = JSONObject()
                .put("schema_version", NotificationStopProcessDeathDebugStore.SCHEMA_VERSION)
                .put("scenario", "notification_stop_process_death")
                .put("scenario_token", scenarioToken)
                .put("armed_unix_ms", System.currentTimeMillis())
                .put("armed_elapsed_ms", SystemClock.elapsedRealtime())
                .put("process", process.json())
                .put("host", NotificationStopProcessDeathDebugStore.hostJSON(authority))
                .put("tunnel", NotificationStopProcessDeathDebugStore.tunnelJSON(session))
                .put("arm_start", armStart.json())
                .put("target", target.value)
                .put("notification_id", NotificationStopProcessDeathDebugStore.NOTIFICATION_ID)
                .put("receipt_hash", receiptHash)
                .put("action_creator_package", action.creatorPackage)
                .put("action_is_broadcast", Build.VERSION.SDK_INT < Build.VERSION_CODES.S || action.isBroadcast)
                .put("action_is_immutable", Build.VERSION.SDK_INT < Build.VERSION_CODES.S || action.isImmutable)
                .put("action_found_with_no_create", true)
        return NotificationStopProcessDeathDebugOutcome(
            value = "notification_stop_process_death_armed",
            evidenceFile = NotificationStopProcessDeathDebugStore.SEED_FILE,
            evidence = evidence.toString(),
        )
        }
    }
}

/**
 * Separate process in the same app UID used by the debug dispatcher.
 *
 * It resolves the already-published one-shot token with FLAG_NO_CREATE, kills only the exact old
 * default-process instance (never force-stops the package), observes that instance disappear, and
 * only then sends the framework token. The target receiver therefore has to be system cold-started.
 */
class NotificationStopProcessDeathDispatchReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        NotificationStopProcessDeathDebugReceiverIngress.receive(
            receiver = this,
            context = context,
            intent = intent,
            allowed = setOf(NotificationStopProcessDeathDebugOperation.Dispatch),
        )
    }

    internal companion object {
        fun execute(
            context: Context,
            key: NotificationStopProcessDeathDebugWorkKey,
            permit: NotificationStopProcessDeathDebugExecutionPermit,
        ): NotificationStopProcessDeathDebugOutcome {
        require(key.operation == NotificationStopProcessDeathDebugOperation.Dispatch)
        val scenarioToken = key.scenarioToken
        val seed = NotificationStopProcessDeathDebugStore.read(
            context,
            NotificationStopProcessDeathDebugStore.SEED_FILE,
        )
        require(seed.getString("scenario_token") == scenarioToken) {
            "notification Stop dispatch token does not match the armed scenario"
        }
        val target = AndroidVpnNotificationStopTarget(seed.getString("target"))
        val oldProcess = seed.getJSONObject("process")
        val oldPID = oldProcess.getInt("pid")
        val oldStartTicks = oldProcess.getLong("start_ticks")
        val fixtureProcess = currentProcessIdentity()
        require(fixtureProcess.pid != oldPID) {
            "notification Stop dispatcher shares the process under test"
        }
        require(fixtureProcess.processName.endsWith(":notification_stop_dispatch")) {
            "notification Stop dispatcher did not run in its independent app process"
        }
        require(sameProcessInstance(oldPID, oldStartTicks)) {
            "armed default process is not the exact live process instance"
        }

        val frameworkAction = activeNotificationAction(context)
        val existing = existingStopAction(context, target)
        require(existing != null && existing == frameworkAction) {
            "dispatcher did not resolve the already-published Stop token with NO_CREATE"
        }
        require(frameworkAction.creatorPackage == context.packageName) {
            "notification Stop creator package changed before process death"
        }
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
            require(frameworkAction.isBroadcast && frameworkAction.isImmutable) {
                "notification Stop token lost its immutable broadcast shape"
            }
        }

        val killRequestedUnixMs = System.currentTimeMillis()
        val killRequestedElapsedMs = SystemClock.elapsedRealtime()
        check(permit.canContinue()) {
            "notification Stop dispatch lost execution authority before exact kill"
        }
        Process.killProcess(oldPID)
        val killObservedElapsedMs = waitUntil(PROCESS_EXIT_TIMEOUT_MS) {
            !sameProcessInstance(oldPID, oldStartTicks)
        }
        require(killObservedElapsedMs != null) {
            "old notification Stop process did not exit after exact SIGKILL"
        }
        val killObservedUnixMs = System.currentTimeMillis()
        val activityManagerExit = waitForActivityManagerExit(
            context = context,
            pid = oldPID,
            killRequestedUnixMs = killRequestedUnixMs,
            timeoutMs = PROCESS_EXIT_TIMEOUT_MS,
        )
        require(activityManagerExit != null) {
            "ActivityManager did not converge the killed notification Stop process"
        }
        check(permit.canContinue()) {
            "notification Stop dispatch lost execution authority before PendingIntent send"
        }
        val sendRequestedUnixMs = System.currentTimeMillis()
        val sendRequestedElapsedMs = SystemClock.elapsedRealtime()
        frameworkAction.send()
        val sendReturnedUnixMs = System.currentTimeMillis()
        val sendReturnedElapsedMs = SystemClock.elapsedRealtime()
        val oneShotConsumedElapsedMs = waitUntil(PENDING_INTENT_CONSUME_TIMEOUT_MS) {
            existingStopAction(context, target) == null
        }
        require(oneShotConsumedElapsedMs != null) {
            "notification Stop one-shot token still exists after dispatch"
        }
        check(permit.canContinue()) {
            "notification Stop dispatch lost execution authority before evidence"
        }
        val evidence = JSONObject()
                .put("schema_version", NotificationStopProcessDeathDebugStore.SCHEMA_VERSION)
                .put("scenario", "notification_stop_process_death")
                .put("scenario_token", scenarioToken)
                .put("target", target.value)
                .put("fixture_process", fixtureProcess.json())
                .put("old_process", oldProcess)
                .put("resolved_existing_framework_action", true)
                .put("kill_signal", "SIGKILL")
                .put("package_force_stopped", false)
                .put("kill_requested_unix_ms", killRequestedUnixMs)
                .put("kill_requested_elapsed_ms", killRequestedElapsedMs)
                .put("kill_observed_unix_ms", killObservedUnixMs)
                .put("kill_observed_elapsed_ms", killObservedElapsedMs)
                .put(
                    "activity_manager_exit_observed_unix_ms",
                    activityManagerExit.observedUnixMs,
                )
                .put(
                    "activity_manager_exit_observed_elapsed_ms",
                    activityManagerExit.observedElapsedMs,
                )
                .put("activity_manager_exit_source", activityManagerExit.source)
                .put(
                    "activity_manager_exit_recorded_unix_ms",
                    activityManagerExit.recordedUnixMs ?: JSONObject.NULL,
                )
                .put(
                    "activity_manager_exit_reason",
                    activityManagerExit.reason ?: JSONObject.NULL,
                )
                .put(
                    "activity_manager_exit_status",
                    activityManagerExit.status ?: JSONObject.NULL,
                )
                .put("send_requested_unix_ms", sendRequestedUnixMs)
                .put("send_requested_elapsed_ms", sendRequestedElapsedMs)
                .put("send_returned_unix_ms", sendReturnedUnixMs)
                .put("send_returned_elapsed_ms", sendReturnedElapsedMs)
                .put("one_shot_consumed", true)
                .put("one_shot_consumed_elapsed_ms", oneShotConsumedElapsedMs)
        return NotificationStopProcessDeathDebugOutcome(
            value = "notification_stop_process_death_dispatched",
            evidenceFile = NotificationStopProcessDeathDebugStore.DISPATCH_FILE,
            evidence = evidence.toString(),
        )
        }
    }
}

/** Fresh independent-process SQLite reopen proof after the cold receiver process is killed again. */
class NotificationStopProcessDeathProbeReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        NotificationStopProcessDeathDebugReceiverIngress.receive(
            receiver = this,
            context = context,
            intent = intent,
            allowed = setOf(NotificationStopProcessDeathDebugOperation.Probe),
        )
    }

    internal companion object {
        fun execute(
            context: Context,
            key: NotificationStopProcessDeathDebugWorkKey,
            permit: NotificationStopProcessDeathDebugExecutionPermit,
        ): NotificationStopProcessDeathDebugOutcome {
        require(key.operation == NotificationStopProcessDeathDebugOperation.Probe)
        val scenarioToken = key.scenarioToken
        val seed = NotificationStopProcessDeathDebugStore.read(
            context,
            NotificationStopProcessDeathDebugStore.SEED_FILE,
        )
        val receiver = NotificationStopProcessDeathDebugStore.read(
            context,
            NotificationStopProcessDeathDebugStore.RECEIVER_FILE,
        )
        require(seed.getString("scenario_token") == scenarioToken)
        require(receiver.getString("scenario_token") == scenarioToken)
        val receiverProcess = receiver.getJSONObject("process")
        val receiverPID = receiverProcess.getInt("pid")
        val receiverStartTicks = receiverProcess.getLong("start_ticks")
        val process = currentProcessIdentity()
        require(process.processName.endsWith(":notification_stop_probe")) {
            "notification Stop reopen did not run in its independent app process"
        }
        require(process.pid != receiverPID) {
            "notification Stop reopen shares the cold receiver process"
        }
        require(
            sameProcessInstance(receiverPID, receiverStartTicks),
        ) { "cold receiver process changed before the exact second SIGKILL" }
        check(permit.canContinue()) {
            "notification Stop probe lost execution authority before exact receiver kill"
        }
        val receiverKillRequestedUnixMs = System.currentTimeMillis()
        val receiverKillRequestedElapsedMs = SystemClock.elapsedRealtime()
        Process.killProcess(receiverPID)
        val receiverKillObservedElapsedMs = waitUntil(PROCESS_EXIT_TIMEOUT_MS) {
            !sameProcessInstance(receiverPID, receiverStartTicks)
        }
        require(receiverKillObservedElapsedMs != null) {
            "cold receiver process did not exit after exact second SIGKILL"
        }
        val receiverKillObservedUnixMs = System.currentTimeMillis()
        val logicalID = receiver.getJSONObject("terminal").getString("logical_id")
        val composition = AndroidNetpilotPlatformStateProcessRuntime.acquire(context)
        val authority = awaitCommittedNotificationStop(
            composition = composition,
            logicalID = logicalID,
            permit = permit,
        )
        val command = requireNotNull(authority.host.commands[logicalID]) {
            "fresh SQLite Authority lost the notification Stop command"
        }
        require(command.ref.operation == AndroidHostCommandOperation.StopTunnel) {
            "fresh SQLite Authority command is not StopTunnel"
        }
        val rebindChain = requireTargetMatches(seed, authority, command.targetSession)
        require(process.pid != receiverPID) {
            "notification Stop reopen reused the killed receiver PID"
        }
        check(permit.canContinue()) {
            "notification Stop probe lost execution authority before evidence"
        }
        val evidence = JSONObject()
                .put("schema_version", NotificationStopProcessDeathDebugStore.SCHEMA_VERSION)
                .put("scenario", "notification_stop_process_death")
                .put("scenario_token", scenarioToken)
                .put("recorded_unix_ms", System.currentTimeMillis())
                .put("recorded_elapsed_ms", SystemClock.elapsedRealtime())
                .put("process", process.json())
                .put("receiver_process_confirmed_dead", true)
                .put("receiver_process", receiverProcess)
                .put("receiver_kill_signal", "SIGKILL")
                .put("receiver_kill_requested_unix_ms", receiverKillRequestedUnixMs)
                .put("receiver_kill_requested_elapsed_ms", receiverKillRequestedElapsedMs)
                .put("receiver_kill_observed_unix_ms", receiverKillObservedUnixMs)
                .put("receiver_kill_observed_elapsed_ms", receiverKillObservedElapsedMs)
                .put("logical_id", logicalID)
                .put("host", NotificationStopProcessDeathDebugStore.hostJSON(authority))
                .put("command", NotificationStopProcessDeathDebugStore.commandJSON(command))
                .put("rebind_chain", rebindChain)
                .put("corrupt_tunnel_snapshot_present", authority.corruptTunnelSnapshot != null)
                .put("tunnel_phase", authority.tunnelSession?.phase?.name ?: JSONObject.NULL)
        return NotificationStopProcessDeathDebugOutcome(
            value = "notification_stop_process_death_reopen_verified",
            evidenceFile = NotificationStopProcessDeathDebugStore.REOPEN_FILE,
            evidence = evidence.toString(),
        )
        }
    }
}

internal fun executeNotificationStopProcessDeathDebugWork(
    context: Context,
    key: NotificationStopProcessDeathDebugWorkKey,
    permit: NotificationStopProcessDeathDebugExecutionPermit,
): NotificationStopProcessDeathDebugOutcome = when (key.operation) {
    NotificationStopProcessDeathDebugOperation.Arm,
    NotificationStopProcessDeathDebugOperation.Cleanup,
    -> NotificationStopProcessDeathControlReceiver.execute(context, key, permit)
    NotificationStopProcessDeathDebugOperation.Dispatch ->
        NotificationStopProcessDeathDispatchReceiver.execute(context, key, permit)
    NotificationStopProcessDeathDebugOperation.Probe ->
        NotificationStopProcessDeathProbeReceiver.execute(context, key, permit)
}

/** Captures cold-process initialization before the production Stop receiver can be instantiated. */
class NotificationStopProcessDeathDebugProvider : ContentProvider() {
    override fun onCreate(): Boolean {
        val appContext = checkNotNull(context).applicationContext
        val process = currentProcessIdentity()
        val initializedUnixMs = System.currentTimeMillis()
        val initializedElapsedMs = SystemClock.elapsedRealtime()
        AndroidVpnNotificationStopDiagnostics.install(
            AndroidVpnNotificationStopDiagnosticReporter { event ->
                when (event) {
                    is AndroidVpnNotificationStopDiagnosticEvent.ReceiverIngress -> {
                        if (
                            !NotificationStopProcessDeathDebugStore.exists(
                                appContext,
                                NotificationStopProcessDeathDebugStore.SEED_FILE,
                            )
                        ) {
                            return@AndroidVpnNotificationStopDiagnosticReporter
                        }
                        val seed = NotificationStopProcessDeathDebugStore.read(
                            appContext,
                            NotificationStopProcessDeathDebugStore.SEED_FILE,
                        )
                        NotificationStopProcessDeathDebugStore.write(
                            appContext,
                            NotificationStopProcessDeathDebugStore.RECEIVER_FILE,
                            JSONObject()
                                .put(
                                    "schema_version",
                                    NotificationStopProcessDeathDebugStore.SCHEMA_VERSION,
                                )
                                .put("scenario", "notification_stop_process_death")
                                .put("scenario_token", seed.getString("scenario_token"))
                                .put("target", event.target.value)
                                .put("process", process.json())
                                .put("process_initialized_unix_ms", initializedUnixMs)
                                .put("process_initialized_elapsed_ms", initializedElapsedMs)
                                .put("receiver_ingress_unix_ms", event.receivedUnixMs)
                                .put("receiver_ingress_elapsed_ms", event.receivedElapsedMs),
                        )
                    }
                    is AndroidVpnNotificationStopDiagnosticEvent.Outcome ->
                        recordNotificationStopServiceOutcome(appContext, event)
                }
            },
        )
        return true
    }

    override fun query(
        uri: Uri,
        projection: Array<out String>?,
        selection: String?,
        selectionArgs: Array<out String>?,
        sortOrder: String?,
    ): Cursor? = null

    override fun getType(uri: Uri): String? = null

    override fun insert(uri: Uri, values: ContentValues?): Uri? = null

    override fun delete(uri: Uri, selection: String?, selectionArgs: Array<out String>?): Int = 0

    override fun update(
        uri: Uri,
        values: ContentValues?,
        selection: String?,
        selectionArgs: Array<out String>?,
    ): Int = 0
}

private fun recordNotificationStopServiceOutcome(
    context: Context,
    event: AndroidVpnNotificationStopDiagnosticEvent.Outcome,
) {
    if (!NotificationStopProcessDeathDebugStore.exists(
            context,
            NotificationStopProcessDeathDebugStore.RECEIVER_FILE,
        )
    ) {
        return
    }
    val document = NotificationStopProcessDeathDebugStore.read(
        context,
        NotificationStopProcessDeathDebugStore.RECEIVER_FILE,
    )
    require(document.getString("target") == event.target.value)
    val recorded = event.result.recordedNotificationStopOutcome()
    val directDurable = event.result is AndroidVpnNotificationStopResult.Staged ||
        event.result is AndroidVpnNotificationStopResult.Committed
    val ownershipLossRace = event.result == AndroidVpnNotificationStopResult.NoActiveTunnel
    val evidencePending = directDurable || ownershipLossRace
    document
        .put("terminal_unix_ms", event.recordedUnixMs)
        .put("terminal_elapsed_ms", event.recordedElapsedMs)
        .put(
            "terminal",
            JSONObject()
                .put("kind", if (evidencePending) "EvidencePending" else recorded.kind)
                .put("observed_kind", recorded.kind)
                .put("logical_id", recorded.logicalID ?: JSONObject.NULL)
                .put("service_start_id", event.serviceStartID)
                .put("service_owner_generation", event.serviceOwnerGeneration),
        )
    (event.result as? AndroidVpnNotificationStopResult.Failed)?.failure?.let { failure ->
        val failureJSON = JSONObject()
            .put("type", failure.javaClass.name)
            .put("message", failure.message ?: JSONObject.NULL)
        if (failure is AndroidControlV1OperationException) {
            failureJSON
                .put("code", failure.code.name)
                .put("origin", failure.origin.name)
                .put("retryable", failure.retryable)
                .put(
                    "violations",
                    JSONArray().apply {
                        failure.violations.forEach { violation ->
                            put(
                                JSONObject()
                                    .put("field", violation.field)
                                    .put("description", violation.description),
                            )
                        }
                    },
                )
        }
        document.getJSONObject("terminal").put("failure", failureJSON)
    }
    NotificationStopProcessDeathDebugStore.write(
        context,
        NotificationStopProcessDeathDebugStore.RECEIVER_FILE,
        document,
    )
    if (ownershipLossRace) {
        enrichOwnershipLossStopTerminal(
            context = context,
            document = document,
            terminalUnixMs = event.recordedUnixMs,
        )
        return
    }
    if (!directDurable) {
        recordNotificationStopDiagnosticFailure(
            context,
            document.getString("scenario_token"),
            "cold-receiver-service-terminal",
            recorded.detail,
        )
        return
    }
    enrichNotificationStopTerminal(
        context = context,
        document = document,
        logicalID = requireNotNull(recorded.logicalID),
        terminalKind = recorded.kind,
        failureStage = "cold-receiver-service-evidence",
    )
}

/**
 * A cold process can observe that Android already detached NetPilot's VPN before the notification
 * Service reaches admission. Process-start recovery then owns the same active cursor with a
 * recovery Stop, and the notification action is correctly idempotent. Accept that race only when
 * one exact, post-arm recovery Stop targets the armed capability; a generic NoActiveTunnel result
 * remains a gate failure.
 */
private fun enrichOwnershipLossStopTerminal(
    context: Context,
    document: JSONObject,
    terminalUnixMs: Long,
) {
    runCatching {
        val composition = requireNotNull(AndroidNetpilotPlatformStateProcessRuntime.acquiredOrNull()) {
            "ownership-loss Stop observer cannot load an unpublished process composition"
        }
        val authority = composition.repository.snapshotAuthority()
        val seed = NotificationStopProcessDeathDebugStore.read(
            context,
            NotificationStopProcessDeathDebugStore.SEED_FILE,
        )
        val armedUnixMs = seed.getLong("armed_unix_ms")
        val candidates = authority.host.commands.values.mapNotNull { command ->
            if (
                command.ref.operation != AndroidHostCommandOperation.StopTunnel ||
                command.createdUnixMs < armedUnixMs ||
                command.createdUnixMs > terminalUnixMs ||
                !command.isCanonicalRecoveryStop(authority.dedupeFloorUnixMs)
            ) {
                return@mapNotNull null
            }
            runCatching {
                NotificationStopProcessDeathDurableStopEvidence(
                    command = command,
                    rebindChain = requireTargetMatches(seed, authority, command.targetSession),
                )
            }.getOrNull()
        }
        require(candidates.size == 1) {
            "NoActiveTunnel is not backed by one exact post-arm ownership-loss Stop"
        }
        val evidence = candidates.single()
        document.getJSONObject("terminal")
            .put("kind", "OwnershipLossStopWonRace")
            .put("logical_id", evidence.command.ref.logicalID)
        document
            .put("host", NotificationStopProcessDeathDebugStore.hostJSON(authority))
            .put("command", NotificationStopProcessDeathDebugStore.commandJSON(evidence.command))
            .put("rebind_chain", evidence.rebindChain)
        NotificationStopProcessDeathDebugStore.write(
            context,
            NotificationStopProcessDeathDebugStore.RECEIVER_FILE,
            document,
        )
    }.onFailure { failure ->
        recordNotificationStopDiagnosticFailure(
            context,
            document.getString("scenario_token"),
            "cold-receiver-ownership-loss-evidence",
            failure.message ?: failure.javaClass.simpleName,
        )
    }
}

private data class NotificationStopProcessDeathDurableStopEvidence(
    val command: AndroidHostCommandRecord,
    val rebindChain: JSONArray,
)

private fun AndroidHostCommandRecord.isCanonicalRecoveryStop(dedupeFloorUnixMs: Long): Boolean =
    runCatching {
        AndroidPlatformStateCanonicalPolicy.validateHostCommand(this, dedupeFloorUnixMs)
        JSONObject(canonicalPayload).getString("reason") ==
            "TUNNEL_STOP_REASON_RECOVERY"
    }.getOrDefault(false)

private fun enrichNotificationStopTerminal(
    context: Context,
    document: JSONObject,
    logicalID: String,
    terminalKind: String,
    failureStage: String,
) {
    runCatching {
        val composition = requireNotNull(AndroidNetpilotPlatformStateProcessRuntime.acquiredOrNull()) {
            "notification Stop terminal observer cannot load an unpublished process composition"
        }
        val authority = composition.repository.snapshotAuthority()
        val command = requireNotNull(authority.host.commands[logicalID]) {
            "terminal notification Stop has no durable command"
        }
        require(command.ref.operation == AndroidHostCommandOperation.StopTunnel) {
            "terminal notification command is not StopTunnel"
        }
        val seed = NotificationStopProcessDeathDebugStore.read(
            context,
            NotificationStopProcessDeathDebugStore.SEED_FILE,
        )
        val rebindChain = requireTargetMatches(seed, authority, command.targetSession)
        document.getJSONObject("terminal").put("kind", terminalKind)
        document
            .put("host", NotificationStopProcessDeathDebugStore.hostJSON(authority))
            .put("command", NotificationStopProcessDeathDebugStore.commandJSON(command))
            .put("rebind_chain", rebindChain)
        NotificationStopProcessDeathDebugStore.write(
            context,
            NotificationStopProcessDeathDebugStore.RECEIVER_FILE,
            document,
        )
    }.onFailure { failure ->
        recordNotificationStopDiagnosticFailure(
            context,
            document.getString("scenario_token"),
            failureStage,
            failure.message ?: failure.javaClass.simpleName,
        )
    }
}

private fun awaitCommittedNotificationStop(
    composition: AndroidPlatformStateProcessComposition,
    logicalID: String,
    permit: NotificationStopProcessDeathDebugExecutionPermit,
): AndroidPlatformStateAuthority {
    val deadline = SystemClock.elapsedRealtime() + REOPEN_SETTLEMENT_TIMEOUT_MS
    var lastState = "missing"
    var lastAuthority: AndroidPlatformStateAuthority? = null
    while (SystemClock.elapsedRealtime() <= deadline) {
        check(permit.canContinue()) {
            "notification Stop probe lost execution authority while awaiting settlement"
        }
        val authority = composition.repository.snapshotAuthority()
        lastAuthority = authority
        val command = authority.host.commands[logicalID]
        if (command != null) {
            lastState = "${command.phase.name}/${command.state.name}"
            if (
                command.phase == AndroidHostCommandPhase.Settled &&
                command.state == AndroidHostCommandState.Committed &&
                authority.tunnelSession?.phase == AndroidTunnelSessionPhase.Stopped &&
                authority.corruptTunnelSnapshot == null
            ) {
                return authority
            }
            require(!command.state.terminal) {
                "notification Stop settled without committing: $lastState"
            }
        }
        Thread.sleep(REOPEN_SETTLEMENT_POLL_MS)
    }
    error(
        "notification Stop did not settle before fresh SQLite reopen timeout: $lastState; " +
            notificationStopSettlementDiagnostics(composition, lastAuthority, logicalID),
    )
}

private fun notificationStopSettlementDiagnostics(
    composition: AndroidPlatformStateProcessComposition,
    authority: AndroidPlatformStateAuthority?,
    logicalID: String,
): String {
    val effects = authority?.host?.effectHistories?.get(logicalID).orEmpty().joinToString(
        prefix = "[",
        postfix = "]",
        separator = ",",
    ) { effect ->
        "kind=${effect.kind.name}/state=${effect.state.name}/attempt=${effect.attempt}" +
            "/owner=${effect.leaseOwner ?: "null"}" +
            "/until=${effect.leaseUntilUnixMs ?: 0}" +
            "/updated=${effect.updatedUnixMs}" +
            "/proof=${effect.lastProof?.outcome?.name ?: "null"}"
    }
    val runtime = runCatching {
        composition.nativeRuntimeProofStore?.readRuntime()
    }.getOrNull()
    val runtimeDetail = if (runtime == null) {
        "null"
    } else {
        "epoch=${runtime.processEpoch.value}/lifecycle=${runtime.lifecycle.name}" +
            "/generation=${runtime.serviceGeneration ?: 0}" +
            "/revision=${runtime.resourceRevision}" +
            "/stable=${runtime.stable}" +
            "/owner=${runtime.observedOwner != null}" +
            "/active=${runtime.activeReceiptKey?.effectID ?: "null"}" +
            "/updated=${runtime.updatedUnixMs}"
    }
    return "process_epoch=${composition.nativeRuntimeProcessEpoch?.value ?: "null"}; " +
        "effects=$effects; runtime=$runtimeDetail"
}

private fun recordNotificationStopDiagnosticFailure(
    context: Context,
    scenarioToken: String,
    stage: String,
    detail: String,
) {
    NotificationStopProcessDeathDebugStore.write(
        context,
        NotificationStopProcessDeathDebugStore.FAILURE_FILE,
        JSONObject()
            .put("schema_version", NotificationStopProcessDeathDebugStore.SCHEMA_VERSION)
            .put("scenario", "notification_stop_process_death")
            .put("scenario_token", scenarioToken)
            .put("stage", stage)
            .put("recorded_unix_ms", System.currentTimeMillis())
            .put("recorded_elapsed_ms", SystemClock.elapsedRealtime())
            .put("process", currentProcessIdentity().json())
            .put("error_type", "notification_stop_service_outcome")
            .put("error", detail),
    )
}

private data class RecordedNotificationStopOutcome(
    val kind: String,
    val logicalID: String?,
    val detail: String,
)

private fun AndroidVpnNotificationStopResult.recordedNotificationStopOutcome():
    RecordedNotificationStopOutcome = when (this) {
    is AndroidVpnNotificationStopResult.Staged ->
        RecordedNotificationStopOutcome("Staged", logicalID, logicalID)
    is AndroidVpnNotificationStopResult.Committed ->
        RecordedNotificationStopOutcome("Committed", logicalID, logicalID)
    is AndroidVpnNotificationStopResult.DurableWakeDeferred ->
        RecordedNotificationStopOutcome("DurableWakeDeferred", logicalID, logicalID)
    AndroidVpnNotificationStopResult.NoActiveTunnel ->
        RecordedNotificationStopOutcome("NoActiveTunnel", null, "no active tunnel")
    AndroidVpnNotificationStopResult.Superseded ->
        RecordedNotificationStopOutcome("Superseded", null, "notification target superseded")
    AndroidVpnNotificationStopResult.Cancelled ->
        RecordedNotificationStopOutcome("Cancelled", null, "notification Stop cancelled")
    is AndroidVpnNotificationStopResult.Failed ->
        RecordedNotificationStopOutcome("Failed", null, detail)
}

private fun activeNotificationAction(context: Context): PendingIntent {
    val manager = context.getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager
    val notification = manager.activeNotifications.singleOrNull {
        it.id == NotificationStopProcessDeathDebugStore.NOTIFICATION_ID
    }?.notification ?: error("exact notification Stop framework record is absent")
    require(notification.actions.size == 1) {
        "notification Stop framework record does not have exactly one action"
    }
    return requireNotNull(notification.actions.single().actionIntent) {
        "notification Stop framework action has no PendingIntent"
    }
}

private fun existingStopAction(
    context: Context,
    target: AndroidVpnNotificationStopTarget,
): PendingIntent? = PendingIntent.getBroadcast(
    context,
    AndroidVpnNotificationStopIntentContract.PENDING_INTENT_REQUEST_CODE,
    AndroidVpnNotificationStopIntentCodec.create(context, target),
    PendingIntent.FLAG_NO_CREATE or PendingIntent.FLAG_ONE_SHOT or PendingIntent.FLAG_IMMUTABLE,
)

private fun requireTargetMatches(
    seed: JSONObject,
    authority: AndroidPlatformStateAuthority,
    actual: AndroidTunnelSessionCursor?,
): JSONArray {
    val target = requireNotNull(actual) { "notification Stop command lost its target tunnel" }
    val expected = seed.getJSONObject("tunnel")
    val expectedCursor = AndroidTunnelSessionCursor(
        ref = AndroidTunnelSessionRef(
            token = expected.getString("ref_token"),
            generation = expected.getLong("ref_generation"),
        ),
        revision = expected.getLong("revision"),
        updatedUnixMs = expected.getLong("updated_unix_ms"),
    )
    require(seed.getJSONObject("host").getString("lineage") == authority.host.version.lineage) {
        "notification Stop Host lineage changed across cold Service handoff"
    }
    val derived = AndroidVpnNotificationStopTarget.derive(
        authority.host.version.lineage,
        expectedCursor.ref,
    )
    require(seed.getString("target") == derived.value) {
        "notification Stop seed does not derive the armed action locator"
    }

    val reverseEdges = mutableListOf<JSONObject>()
    val visited = mutableSetOf<AndroidTunnelSessionRef>()
    var successor = target
    while (successor.ref != expectedCursor.ref) {
        require(visited.add(successor.ref)) {
            "notification Stop Restore rebind chain contains a cycle"
        }
        val producers = authority.host.commands.values.flatMap { command ->
            authority.host.effectHistories[command.ref.logicalID].orEmpty().mapNotNull { effect ->
                effect.desiredSession
                    ?.takeIf {
                        effect.kind == AndroidHostCommandEffectKind.StartNativeTunnel &&
                            it.ref == successor.ref
                    }
                    ?.let { Triple(command, effect, it) }
            }
        }
        require(producers.size == 1) {
            "notification Stop Restore rebind chain is missing or ambiguous"
        }
        val (command, effect, desired) = producers.single()
        val history = authority.host.effectHistories[command.ref.logicalID].orEmpty()
        val predecessor = requireNotNull(command.targetSession) {
            "notification Stop Restore rebind command lost its predecessor"
        }
        val deterministic = runCatching {
            AndroidPlatformHostCommandIdentityPolicy.runtimeRecoveryDesiredCursor(
                command = command.ref,
                current = predecessor,
                nowUnixMs = desired.updatedUnixMs,
            )
        }.getOrNull()
        require(
            command.ref.operation == AndroidHostCommandOperation.RestoreNativeRuntime &&
                history.size == 1 &&
                effect == history.single() &&
                effect.effectID ==
                AndroidPlatformHostCommandIdentityPolicy.effectID(command.ref, 1) &&
                effect.ordinal == 1L &&
                effect.commandRef == command.ref &&
                effect.targetSession == predecessor &&
                effect.desiredSession == successor &&
                effect.desiredArtifact != null &&
                effect.appliedArtifact == null &&
                effect.cleanupTarget == null &&
                deterministic == successor,
        ) { "notification Stop Restore rebind edge is not exact" }
        reverseEdges += JSONObject()
            .put("command", NotificationStopProcessDeathDebugStore.commandJSON(command))
            .put(
                "effect",
                JSONObject()
                    .put("effect_id", effect.effectID)
                    .put("ordinal", effect.ordinal)
                    .put("command_logical_id", effect.commandRef.logicalID)
                    .put("kind", effect.kind.name)
                    .put("state", effect.state.name)
                    .put("target_tunnel", notificationStopCursorJSON(predecessor))
                    .put("desired_tunnel", notificationStopCursorJSON(successor)),
            )
        successor = predecessor
    }
    require(
        successor.revision >= expectedCursor.revision &&
            successor.updatedUnixMs >= expectedCursor.updatedUnixMs,
    ) { "notification Stop Restore rebind predecessor moved backwards" }
    return JSONArray().also { chain -> reverseEdges.asReversed().forEach(chain::put) }
}

private fun notificationStopCursorJSON(cursor: AndroidTunnelSessionCursor): JSONObject = JSONObject()
    .put("ref_token", cursor.ref.token)
    .put("ref_generation", cursor.ref.generation)
    .put("revision", cursor.revision)
    .put("updated_unix_ms", cursor.updatedUnixMs)

private fun waitUntil(timeoutMs: Long, condition: () -> Boolean): Long? {
    val deadline = SystemClock.elapsedRealtime() + timeoutMs
    while (SystemClock.elapsedRealtime() <= deadline) {
        if (condition()) return SystemClock.elapsedRealtime()
        Thread.sleep(20)
    }
    return null
}

internal fun recordFailure(
    context: Context,
    key: NotificationStopProcessDeathDebugWorkKey?,
    stage: String,
    failure: Throwable,
    ticket: NotificationStopProcessDeathDebugTaskTicket? = null,
    terminal: NotificationStopProcessDeathDebugTerminal? = null,
) {
    NetpilotLog.e(
        "NotificationStopDeath",
        "notification Stop debug failure at $stage",
        failure,
    )
    runCatching {
        NotificationStopProcessDeathDebugStore.write(
            context,
            NotificationStopProcessDeathDebugStore.FAILURE_FILE,
            JSONObject()
                .put("schema_version", NotificationStopProcessDeathDebugStore.SCHEMA_VERSION)
                .put("scenario", "notification_stop_process_death")
                .put("scenario_token", key?.scenarioToken ?: JSONObject.NULL)
                .put("operation", key?.operation?.wireName ?: JSONObject.NULL)
                .put("stage", stage)
                .put("recorded_unix_ms", System.currentTimeMillis())
                .put("recorded_elapsed_ms", SystemClock.elapsedRealtime())
                .put("process", currentProcessIdentity().json())
                .put("task_id", ticket?.taskID ?: JSONObject.NULL)
                .put("owner_generation", ticket?.ownerGeneration ?: JSONObject.NULL)
                .put("terminal_kind", terminal?.kind?.name ?: JSONObject.NULL)
                .put("timeout_ms", terminal?.timeoutMs ?: JSONObject.NULL)
                .put("outcome_known", terminal?.outcomeKnown ?: JSONObject.NULL)
                .put("error_type", failure.javaClass.name)
                .put("error", failure.message ?: failure.javaClass.simpleName),
        )
    }.onFailure { reporterFailure ->
        NetpilotLog.e(
            "NotificationStopDeath",
            "notification Stop debug failure evidence write failed at $stage",
            reporterFailure,
        )
    }
}

private const val PROCESS_EXIT_TIMEOUT_MS = 5_000L
private const val PENDING_INTENT_CONSUME_TIMEOUT_MS = 5_000L
private const val REOPEN_SETTLEMENT_TIMEOUT_MS = 60_000L
private const val REOPEN_SETTLEMENT_POLL_MS = 25L
private const val RUNNING_PROCESS_ABSENCE_SAMPLES = 3
