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
import android.os.Process
import android.system.ErrnoException
import android.system.Os
import android.system.OsConstants
import android.util.Base64
import app.netpilot.contract.v1.RequestEnvelope
import java.io.File
import java.io.ByteArrayOutputStream
import java.io.FileInputStream
import java.io.FileOutputStream
import java.security.MessageDigest
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.atomic.AtomicInteger
import org.json.JSONObject

/** Explicit mutation ingress only. Merely querying this component is never a passive observation. */
class AndroidExactHostControlDebugReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        try {
            require(intent.action == AndroidExactHostControlDebugStore.ACTION)
            require(intent.component == ComponentName(context, javaClass))
            val token = AndroidExactHostControlDebugStore.token(intent.getStringExtra("token"))
            val payload = requireNotNull(intent.getStringExtra("payload"))
            val digest = requireNotNull(intent.getStringExtra("payload_sha256"))
            require(payload.length in 1..65_536 && Regex("[0-9a-f]{64}").matches(digest))
            val raw = Base64.decode(payload, Base64.NO_WRAP)
            require(Base64.encodeToString(raw, Base64.NO_WRAP) == payload)
            require(AndroidExactHostControlDebugStore.sha(raw) == digest)
            val decoded = AndroidExactHostControlDebugStore.decode(raw)
            val admittedProcess = AndroidExactHostControlDebugStore.requireOriginalProcess(decoded)
            // Exclusive original bytes prohibit a second submission under this token, including
            // after schedule refusal or process death. A new token cannot replace the Host ref.
            AndroidExactHostControlDebugStore.writeNew(context, token, "request", raw)
            val scheduler = context.getSystemService(JobScheduler::class.java)
            val jobID = AndroidExactHostControlDebugStore.jobID(token)
            require(scheduler.getPendingJob(jobID) == null) { "debug job slot is already occupied" }
            val extras = PersistableBundle().apply {
                putString("token", token); putString("payload_sha256", digest)
                putString("admitted_pid", admittedProcess.getString("pid"))
                putString("admitted_start_ticks", admittedProcess.getString("start_ticks"))
            }
            val job = JobInfo.Builder(jobID, ComponentName(context, AndroidExactHostControlDebugJobService::class.java))
                .setMinimumLatency(0L).setOverrideDeadline(0L).setExtras(extras).build()
            check(scheduler.schedule(job) == JobScheduler.RESULT_SUCCESS)
            resultCode = Activity.RESULT_OK
            resultData = "exact_host_control_scheduled:$token"
        } catch (failure: Exception) {
            resultCode = Activity.RESULT_CANCELED
            resultData = "exact_host_control_not_scheduled_query_original_only:${failure.javaClass.simpleName}"
        }
    }
}

/** Scheduler owns the worker; no framework restart/stop callback authorizes another mutation. */
class AndroidExactHostControlDebugJobService : JobService() {
    private val active = ConcurrentHashMap<Int, AndroidExactHostControlDebugLease>()

    override fun onStartJob(params: JobParameters): Boolean {
        val canceled = AndroidExactHostControlDebugLease()
        if (active.putIfAbsent(params.jobId, canceled) != null) return false
        val worker = Thread({
            var token: String? = null
            var dispatchAttempted = false
            try {
                val originalToken = AndroidExactHostControlDebugStore.token(params.extras.getString("token"))
                token = originalToken
                require(params.jobId == AndroidExactHostControlDebugStore.jobID(originalToken))
                val raw = AndroidExactHostControlDebugStore.read(context = this, token = originalToken, suffix = "request")
                require(AndroidExactHostControlDebugStore.sha(raw) == params.extras.getString("payload_sha256"))
                val original = AndroidExactHostControlDebugStore.decode(raw)
                val admittedProcess = AndroidExactHostControlDebugStore.requireOriginalProcess(original)
                AndroidExactHostControlDebugStore.requireSameAdmittedProcess(params, admittedProcess)
                check(!canceled.stopped)
                // Write before acquiring the graph or dispatching. A restarted framework Job
                // sees the tombstone and refuses, even if no result survived the first attempt.
                AndroidExactHostControlDebugStore.claimOriginalMutation(this, original.request)
                AndroidExactHostControlDebugStore.writeNew(this, originalToken, "attempt", byteArrayOf(1))
                val composition = AndroidNetpilotPlatformStateProcessRuntime.acquire(applicationContext)
                val activation = if (original.absentToFresh) checkNotNull(composition.nativeRuntimeActivation) {
                    "fresh native activation provenance is unavailable"
                } else null
                val guard = AndroidExactHostAdmissionGuard(original.request, original.profileID,
                    original.nativeState, composition.nativeRuntimeTopology, freshProcessActivation = activation)
                val provider = composition.providerBoundary.controlV1PlatformStateBundleWithExactAdmission(
                    runtimeTunnelStatus = AndroidVpnProcessController::runtimeSnapshot,
                    nativeRuntimeConfirmed = AndroidVpnProcessController::hasRuntimeSession,
                    exactAdmissionGuard = guard,
                )
                AndroidExactHostControlDebugStore.requireSameAdmittedProcess(params,
                    AndroidExactHostControlDebugStore.requireOriginalProcess(original))
                check(!canceled.stopped)
                dispatchAttempted = true
                val response = provider.mutations.execute(original.request)
                val result = JSONObject().put("schema", "netpilot.exact-host-control-debug-result.v1")
                    .put("status", if (canceled.stopped) "unknown_query_original_only" else "admission_returned")
                    .put("token", originalToken).put("dispatch_attempted", true)
                    .put("process_mode", if (original.absentToFresh) "absent_to_fresh" else "existing")
                    .put("admitted_process", admittedProcess)
                    .put("activation_previous", activation?.previousState?.let(AndroidExactHostControlDebugStore::nativeStateJSON) ?: JSONObject.NULL)
                    .put("activation_next", activation?.state?.let(AndroidExactHostControlDebugStore::nativeStateJSON) ?: JSONObject.NULL)
                    .put("payload_sha256", AndroidExactHostControlDebugStore.sha(raw))
                    .put("response_base64", Base64.encodeToString(response.toByteArray(), Base64.NO_WRAP))
                    .put("runtime_terminal_or_restoration_proved", false)
                AndroidExactHostControlDebugStore.writeNew(this, originalToken, "result", result.toString().toByteArray(Charsets.UTF_8))
            } catch (failure: Exception) {
                token?.let { originalToken ->
                    runCatching {
                        val result = JSONObject().put("schema", "netpilot.exact-host-control-debug-result.v1")
                            .put("status", "refused_or_unknown_query_original_only").put("token", originalToken)
                            .put("dispatch_attempted", dispatchAttempted).put("error_type", failure.javaClass.simpleName)
                            .put("runtime_terminal_or_restoration_proved", false)
                        AndroidExactHostControlDebugStore.writeNew(this, originalToken, "result", result.toString().toByteArray(Charsets.UTF_8))
                    }
                }
            } finally {
                active.remove(params.jobId, canceled)
                canceled.finish { jobFinished(params, false) }
            }
        }, "NetPilotExactHostControlDebug")
        worker.isDaemon = true
        try { worker.start() } catch (failure: Exception) { active.remove(params.jobId, canceled); return false }
        return true
    }

    override fun onStopJob(params: JobParameters): Boolean {
        active[params.jobId]?.stop()
        return false
    }
}

internal object AndroidExactHostControlDebugStore {
    const val ACTION = "app.netpilot.android.DEBUG_EXACT_HOST_CONTROL"
    private const val MAX_BYTES = 49_152
    fun token(value: String?): String = requireNotNull(value).also { require(Regex("[0-9a-f]{32}").matches(it)) }
    fun jobID(token: String): Int = 0x4e60_0000 or (token.take(5).toInt(16) and 0x000f_ffff)
    fun sha(raw: ByteArray): String = MessageDigest.getInstance("SHA-256").digest(raw)
        .joinToString("") { "%02x".format(it.toInt() and 0xff) }

    fun decode(raw: ByteArray): AndroidExactHostControlDebugRequest {
        require(raw.size in 1..MAX_BYTES)
        val text = raw.toString(Charsets.UTF_8)
        require(text.toByteArray(Charsets.UTF_8).contentEquals(raw))
        val value = BoundedNativeJSON(text).objectValue()
        fun string(key: String): String = value.getValue(key) as? String ?: error("debug field must be text")
        val baseKeys = setOf("schema", "request_base64", "profile_id", "native_sql_json", "boot_id", "pid", "start_ticks")
        val absentToFresh = when (string("schema")) {
            "netpilot.exact-host-control-debug-request.v1" -> { require(value.keys == baseKeys); false }
            "netpilot.exact-host-control-debug-request.v2" -> {
                require(value.keys == baseKeys + "process_mode")
                when (string("process_mode")) {
                    "existing" -> false
                    "absent_to_fresh" -> true
                    else -> error("unknown original process admission mode")
                }
            }
            else -> error("unknown original debug request schema")
        }
        val encoded = string("request_base64")
        val request = Base64.decode(encoded, Base64.NO_WRAP)
        require(Base64.encodeToString(request, Base64.NO_WRAP) == encoded)
        return AndroidExactHostControlDebugCodec.decode(request, string("profile_id"), string("native_sql_json"),
            string("boot_id"), string("pid"), string("start_ticks"), absentToFresh)
    }

    fun requireOriginalProcess(request: AndroidExactHostControlDebugRequest): JSONObject {
        val boot = File("/proc/sys/kernel/random/boot_id").readText().trim()
        require(boot == request.expectedBootID) { "original boot changed" }
        val stat = File("/proc/self/stat").readText()
        val end = stat.lastIndexOf(") ")
        require(end > 0)
        val fields = stat.substring(end + 2).trim().split(Regex("\\s+"))
        require(fields.size >= 20)
        val ticks = fields[19].toLong()
        require(ticks > 0L)
        if (request.absentToFresh) {
            require(request.expectedPID == 0L && request.expectedStartTicks == 0L && request.request.execute.hasStartTunnel())
        } else {
            require(Process.myPid().toLong() == request.expectedPID && ticks == request.expectedStartTicks) {
                "original process identity changed"
            }
        }
        return JSONObject().put("boot_id", boot).put("pid", Process.myPid().toString()).put("start_ticks", ticks.toString())
    }

    fun requireSameAdmittedProcess(params: JobParameters, current: JSONObject) {
        require(current.getString("pid") == params.extras.getString("admitted_pid") &&
            current.getString("start_ticks") == params.extras.getString("admitted_start_ticks")) {
            "receiver process changed before original one-shot Job admission"
        }
    }

    fun nativeStateJSON(state: AndroidPlatformNativeRuntimeDurableState): JSONObject {
        val row = AndroidPlatformNativeRuntimeSqlRowCodec.encodeState(state)
        val values: Map<String, Any?> = linkedMapOf(
            "singleton" to 1L, "process_epoch" to row.processEpoch, "process_started_unix_ms" to row.processStartedUnixMs,
            "service_generation" to row.serviceGeneration, "lifecycle" to row.lifecycle, "resource_revision" to row.resourceRevision,
            "active_effect_id" to row.activeEffectID, "active_attempt" to row.activeAttempt,
            "active_claim_fingerprint" to row.activeClaimFingerprint, "active_kind" to row.activeKind,
            "active_process_epoch" to row.activeProcessEpoch, "active_service_generation" to row.activeServiceGeneration,
            "observed_token" to row.observedOwner.token, "observed_generation" to row.observedOwner.generation,
            "observed_revision" to row.observedOwner.revision, "observed_updated_unix_ms" to row.observedOwner.updatedUnixMs,
            "observed_artifact_sha256" to row.observedOwner.artifactSHA256, "observed_artifact_size_bytes" to row.observedOwner.artifactSizeBytes,
            "observed_source_lineage" to row.observedOwner.sourceLineage, "observed_source_generation" to row.observedOwner.sourceGeneration,
            "observed_smart_routing" to row.observedOwner.smartRouting?.let { if (it) 1L else 0L },
            "updated_unix_ms" to row.updatedUnixMs, "external_witness_id" to row.externalWitnessID, "detail" to row.detail,
        )
        return JSONObject().also { out -> values.forEach { (key, value) -> out.put(key, value ?: JSONObject.NULL) } }
    }

    private fun root(context: Context): File {
        // Android may expose no_backup through /data/user/0 or /data/data. Freeze
        // the framework-provided canonical parent, then reject child indirection.
        val parentRoot = context.noBackupFilesDir.canonicalFile
        require(parentRoot.isDirectory)
        val root = File(parentRoot, "netpilot-exact-host-control-debug-v1")
        if (!root.exists()) {
            check(root.mkdir())
            val parent = Os.open(parentRoot.absolutePath, OsConstants.O_RDONLY or OsConstants.O_NOFOLLOW, 0)
            try { check(OsConstants.S_ISDIR(Os.fstat(parent).st_mode)); Os.fsync(parent) } finally { Os.close(parent) }
        }
        require(root.isDirectory && root.canonicalFile == root.absoluteFile && root.canonicalFile.parentFile == parentRoot)
        return root
    }

    private fun file(context: Context, token: String, suffix: String): File {
        AndroidExactHostControlDebugStore.token(token)
        require(suffix in setOf("request", "attempt", "result"))
        return File(root(context), "$token.$suffix")
    }

    fun mutationKey(request: RequestEnvelope): String {
        require(request.hasMutationRef() && request.mutationRef.logicalId.isNotEmpty())
        return sha(("netpilot-exact-host-debug-mutation-v1\u0000" + request.mutationRef.logicalId).toByteArray(Charsets.UTF_8))
    }

    fun claimOriginalMutation(context: Context, request: RequestEnvelope) {
        val target = File(root(context), "mutation-${mutationKey(request)}.attempt")
        val original = request.toByteArray()
        try {
            writeExclusive(target, original)
        } catch (failure: ErrnoException) {
            if (failure.errno != OsConstants.EEXIST) throw failure
            require(readFile(target).contentEquals(original)) { "original mutation tombstone bytes differ" }
            error("original mutation was already attempted; query its outcome without dispatch")
        }
    }

    fun writeNew(context: Context, token: String, suffix: String, raw: ByteArray) {
        require(raw.size in 1..MAX_BYTES)
        writeExclusive(file(context, token, suffix), raw)
    }

    private fun writeExclusive(f: File, raw: ByteArray) {
        require(raw.size in 1..MAX_BYTES)
        val descriptor = Os.open(f.absolutePath, OsConstants.O_WRONLY or OsConstants.O_CREAT or OsConstants.O_EXCL or OsConstants.O_NOFOLLOW, 0x180)
        FileOutputStream(descriptor).use { it.write(raw); it.flush(); it.fd.sync() }
        val parent = Os.open(requireNotNull(f.parent), OsConstants.O_RDONLY or OsConstants.O_NOFOLLOW, 0)
        try { check(OsConstants.S_ISDIR(Os.fstat(parent).st_mode)); Os.fsync(parent) } finally { Os.close(parent) }
    }

    fun read(context: Context, token: String, suffix: String): ByteArray {
        return readFile(file(context, token, suffix))
    }

    private fun readFile(f: File): ByteArray {
        val descriptor = Os.open(f.absolutePath, OsConstants.O_RDONLY or OsConstants.O_NOFOLLOW, 0)
        return FileInputStream(descriptor).use { input ->
            val stat = Os.fstat(input.fd)
            require(OsConstants.S_ISREG(stat.st_mode) && stat.st_uid == Process.myUid() && stat.st_nlink == 1L)
            require(stat.st_size in 1L..MAX_BYTES.toLong())
            val out = ByteArrayOutputStream()
            val buffer = ByteArray(4_096)
            while (true) {
                val count = input.read(buffer)
                if (count < 0) break
                require(out.size() + count <= MAX_BYTES)
                out.write(buffer, 0, count)
            }
            out.toByteArray().also { require(it.isNotEmpty()) }
        }
    }
}

/** One completion winner; a framework stop never causes a new scheduling attempt. */
internal class AndroidExactHostControlDebugLease {
    private val state = AtomicInteger(0)
    val stopped: Boolean get() = state.get() == 1
    fun stop() { state.compareAndSet(0, 1) }
    fun finish(callback: () -> Unit) { if (state.compareAndSet(0, 2)) callback() }
}
