package app.netpilot.android

import app.netpilot.contract.v1.RecoverRuntimeDNSRequest
import app.netpilot.contract.v1.RecoverRuntimeDNSResponse
import app.netpilot.contract.v1.RuntimeDNSRecoveryBegin
import app.netpilot.contract.v1.RuntimeDNSRecoveryTicket
import io.nekohasekai.mihomo.Mihomo
import java.util.concurrent.Executor
import java.util.concurrent.Executors

internal interface AndroidNativeDNSRecoveryPort {
    fun run(encoded: String): String
    fun query(ownerEpoch: String, captureID: String, recoveryID: String): String
    fun cancel(ownerEpoch: String, captureID: String, recoveryID: String)
}
internal object AndroidNativeDNSRecovery : AndroidNativeDNSRecoveryPort {
    override fun run(encoded: String) = Mihomo.runDNSRecoveryJSON(encoded)
    override fun query(ownerEpoch: String, captureID: String, recoveryID: String) =
        Mihomo.dnsRecoveryStatusJSON(ownerEpoch, captureID, recoveryID)
    override fun cancel(ownerEpoch: String, captureID: String, recoveryID: String) =
        Mihomo.cancelDNSRecovery(ownerEpoch, captureID, recoveryID)
}

internal interface AndroidControlV1DNSRecoveryOperations {
    fun execute(request: RecoverRuntimeDNSRequest): RecoverRuntimeDNSResponse
}

/** One explicit user action grants one bounded native ticket. Query never schedules DNS work. */
internal class AndroidDNSRecoveryBroker(
    private val native: AndroidNativeDNSRecoveryPort,
    private val authorize: (RuntimeDNSRecoveryBegin) -> Boolean,
    private val worker: Executor,
    private val nowMs: () -> Long = System::currentTimeMillis,
) : AndroidControlV1DNSRecoveryOperations {
    private data class Job(
        val begin: RuntimeDNSRecoveryBegin,
        val requestBytes: ByteArray,
        val nativeRequest: String,
        val retainUntil: Long,
        var response: RecoverRuntimeDNSResponse,
        var workerActive: Boolean = true,
    )
    private val lock = Any()
    private val jobs = linkedMapOf<String, Job>()

    override fun execute(request: RecoverRuntimeDNSRequest): RecoverRuntimeDNSResponse = try {
        executeAction(request)
    } catch (_: IllegalArgumentException) {
        throw AndroidControlV1OperationException(app.netpilot.contract.v1.ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
            app.netpilot.contract.v1.ErrorOrigin.ERROR_ORIGIN_TRANSPORT, "DNS recovery request is invalid")
    }
    private fun executeAction(request: RecoverRuntimeDNSRequest): RecoverRuntimeDNSResponse = when (request.actionCase) {
        RecoverRuntimeDNSRequest.ActionCase.BEGIN -> begin(request.begin)
        RecoverRuntimeDNSRequest.ActionCase.QUERY -> query(request.query, false)
        RecoverRuntimeDNSRequest.ActionCase.CANCEL -> query(request.cancel, true)
        else -> throw IllegalArgumentException("DNS recovery action missing")
    }

    private fun begin(begin: RuntimeDNSRecoveryBegin): RecoverRuntimeDNSResponse {
        validateBegin(begin)
        val id = begin.ticket.recoveryId
        val job: Job
        synchronized(lock) {
            prune()
            jobs[id]?.let { existing ->
                require(existing.requestBytes.contentEquals(begin.toByteArray())) { "DNS recovery ticket conflicts" }
                return existing.response
            }
            val now = nowMs()
            require(begin.deadlineUnixMs > now && begin.deadlineUnixMs <= now + 5_000)
            if (jobs.size >= 32 || jobs.values.any { it.workerActive }) {
                return response(begin, "rejected", "capacity_exhausted")
            }
            if (!runCatching { authorize(begin) }.getOrDefault(false)) return response(begin, "rejected", "source_revoked")
            job = Job(begin, begin.toByteArray(), nativeRequest(begin), begin.deadlineUnixMs + 120_000,
                response(begin, "running", "admitted"))
            jobs[id] = job
            try {
                worker.execute { run(job) }
            } catch (_: Throwable) {
                job.workerActive = false
                job.response = response(begin, "rejected", "worker_unavailable")
            }
            return job.response
        }
    }

    private fun run(job: Job) {
        val result = try {
            // Native exact-source admission handles cancellation which wins
            // before this queued worker reaches its invocation.
            decodeNative(job.begin, native.run(job.nativeRequest))
        } catch (_: Throwable) {
            response(job.begin, "unknown", "native_receipt_uncertain")
        }
        synchronized(lock) {
            job.response = result
            job.workerActive = false
        }
    }

    private fun query(ticket: RuntimeDNSRecoveryTicket, cancel: Boolean): RecoverRuntimeDNSResponse {
        val source = validateTicket(ticket)
        synchronized(lock) {
            prune()
            val job = jobs[ticket.recoveryId]
            if (job == null) {
                // No process-local user ticket remains. Do not use raw UI
                // capture data to cancel or adopt a different native action.
                return RecoverRuntimeDNSResponse.newBuilder().setTicket(ticket).setDisposition("not_found")
                    .setReasonCode("host_receipt_unavailable").build()
            }
            require(job.begin.ticket == ticket) { "DNS recovery ticket source differs" }
            try {
                if (cancel) native.cancel(source.ownerEpoch, source.captureID, ticket.recoveryId)
                val read = decodeNative(job.begin, native.query(source.ownerEpoch, source.captureID, ticket.recoveryId))
                if (read.disposition != "not_found") job.response = read
            } catch (_: Throwable) {
                // Cancellation is only requested until native terminal cleanup
                // is observed. A transport exception cannot establish failure.
                if (!job.workerActive) job.response = response(job.begin, "unknown", "native_receipt_uncertain")
            }
            return job.response
        }
    }

    private fun prune() {
        val now = nowMs()
        jobs.entries.removeAll { !it.value.workerActive && it.value.retainUntil < now }
    }

    private fun validateBegin(begin: RuntimeDNSRecoveryBegin) {
        require(begin.hasTicket())
        validateTicket(begin.ticket)
        require(Regex("[A-Za-z0-9._:-]{1,128}").matches(begin.profileId))
        require(Regex("[A-Za-z0-9._:-]{1,64}").matches(begin.triggerOperationId))
        require(begin.candidateId == "configured_default")
        require(begin.queryType == 1 || begin.queryType == 28)
        require(begin.maxExchanges in 1..4)
        require(begin.host.length in 1..253 && begin.host == begin.host.lowercase() && !begin.host.endsWith('.'))
        require(begin.host.split('.').all { it.length in 1..63 && Regex("[a-z0-9](?:[a-z0-9-]*[a-z0-9])?").matches(it) })
        require(begin.serializedSize <= 8_192)
    }

    private fun validateTicket(ticket: RuntimeDNSRecoveryTicket): AndroidDNSCaptureSource {
        require(ticket.hasSource() && Regex("[A-Za-z0-9._:-]{1,64}").matches(ticket.recoveryId))
        return ticket.source.toAndroid()
    }

    private fun nativeRequest(begin: RuntimeDNSRecoveryBegin): String {
        val source = begin.ticket.source.toAndroid()
        return """{"source":${source.json()},"recovery_id":"${begin.ticket.recoveryId}","trigger_operation_id":"${begin.triggerOperationId}","candidate_id":"configured_default","host":"${begin.host}","query_type":${begin.queryType},"deadline_unix_ms":${begin.deadlineUnixMs},"max_exchanges":${begin.maxExchanges}}"""
    }

    private fun response(begin: RuntimeDNSRecoveryBegin, disposition: String, reason: String): RecoverRuntimeDNSResponse =
        RecoverRuntimeDNSResponse.newBuilder().setTicket(begin.ticket).setProfileId(begin.profileId)
            .setTriggerOperationId(begin.triggerOperationId).setCandidateId(begin.candidateId)
            .setDisposition(disposition).setReasonCode(reason).build()

    private fun decodeNative(begin: RuntimeDNSRecoveryBegin, encoded: String): RecoverRuntimeDNSResponse {
        require(encoded.toByteArray(Charsets.UTF_8).size <= 8_192)
        val fields = BoundedNativeJSON(encoded).objectValue()
        fields.keysExactly(setOf("recovery_id", "trigger_operation_id", "capture_id", "candidate_id", "disposition", "reason", "started_unix_ns", "ended_unix_ns", "exchange_attempts", "cache_applied"), setOf("ended_unix_ns"))
        require(fields.string("recovery_id") == begin.ticket.recoveryId && fields.string("capture_id") == begin.ticket.source.captureId)
        val disposition = fields.string("disposition")
        require(disposition in setOf("running", "applied", "not_applied", "rejected", "cancelled", "not_found"))
        val beforeAdmission = disposition == "cancelled" && fields.string("reason") == "cancelled_before_admission"
        if (disposition != "not_found") {
            require(fields.string("candidate_id") == begin.candidateId)
            require(fields.string("trigger_operation_id") == begin.triggerOperationId || beforeAdmission && fields.string("trigger_operation_id").isEmpty())
        }
        require(fields.string("reason").let { Regex("[a-z_]{1,64}").matches(it) })
        val started = fields.int64("started_unix_ns")
        val ended = fields.int64("ended_unix_ns")
        require(started >= 0 && ended >= 0)
        require(disposition in setOf("running", "not_found") || started > 0 && ended >= started)
        require(fields.uint32("exchange_attempts") in 0..begin.maxExchanges)
        require(fields.boolean("cache_applied") == (disposition == "applied"))
        return response(begin, disposition, fields.string("reason")).toBuilder()
            .setStartedUnixNs(started).setEndedUnixNs(ended).setExchangeAttempts(fields.uint32("exchange_attempts"))
            .setCacheApplied(fields.boolean("cache_applied")).build()
    }
}

internal object AndroidProductionDNSRecoveryOperations : AndroidControlV1DNSRecoveryOperations {
    private val broker = AndroidDNSRecoveryBroker(AndroidNativeDNSRecovery, authorize = { request ->
        val owner = AndroidDNSMonitorCaptureAuthority.current()
        val network = AndroidRoutingNetworkContextAuthority.snapshot()
        if (owner == null || network == null || owner.provenance.profileID != request.profileId ||
            owner.source != request.ticket.source.toAndroid()) false else {
            AndroidDNSAppliedContextAuthority.withCurrent(network) { publication ->
                val native = AndroidDNSCaptureStatus.decode(AndroidNativeDNSCapture.status())
                owner.isCurrent() && native.source == owner.source && native.systemDNSPublicationToken == publication &&
                    native.loadedArtifactSHA256 == owner.source.artifactSHA256
            } == true
        }
    }, worker = Executors.newSingleThreadExecutor { task -> Thread(task, "NetPilot-DNSRecovery").apply { isDaemon = true } })
    override fun execute(request: RecoverRuntimeDNSRequest) = broker.execute(request)
}
