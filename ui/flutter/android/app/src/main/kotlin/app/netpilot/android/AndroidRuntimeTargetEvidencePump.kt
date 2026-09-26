package app.netpilot.android

import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.ReportRuntimeTargetEvidenceRequest
import app.netpilot.contract.v1.RuntimeTargetEvent
import app.netpilot.contract.v1.RuntimeTargetEventReceipt
import java.util.Collections
import java.util.UUID

/** Immutable protobuf facts from the existing report call, never another native read. */
internal data class AndroidRuntimeTargetAdmission(
    val event: RuntimeTargetEvent,
    val receipt: RuntimeTargetEventReceipt,
    val batchID: String,
    val stateVersion: AndroidCoreStateVersion,
    val configurationRevision: String,
    val scopeIdentity: String,
    val scopeEpoch: Long,
)

private fun captureRuntimeTargetAdmission(
    event: RuntimeTargetEvent,
    item: RuntimeTargetEventReceipt,
    response: AndroidRuntimeTargetEvidenceReceipt,
): AndroidRuntimeTargetAdmission {
    // These schemas contain route identity and typed outcomes, never node configuration or
    // credential fields. Refuse a malformed URL-bearing identity rather than exposing it in
    // the optional diagnostic snapshot; the original report/ack contract remains untouched.
    require(!event.toString().contains("://") && !item.toString().contains("://"))
    return AndroidRuntimeTargetAdmission(event, item, response.batchID, response.stateVersion,
        response.configurationRevision, response.scopeIdentity, response.scopeEpoch)
}

internal data class AndroidRuntimeTargetPumpStatus(
    val pendingItems: Int = 0,
    val acknowledgedItems: Long = 0,
    val acceptedItems: Long = 0,
    val duplicateItems: Long = 0,
    val ignoredItems: Long = 0,
    val rejectedItems: Long = 0,
    val nativeDropped: Map<String, Long> = emptyMap(),
    val recentAdmissions: List<AndroidRuntimeTargetAdmission> = emptyList(),
    val admissionDroppedByCapacity: Long = 0,
    val admissionOmittedByError: Long = 0,
    val ordinaryAcceptedItems: Long = 0,
    val ordinaryDuplicateItems: Long = 0,
    val ordinaryRejectedItems: Long = 0,
)

/** One telemetry lane owns this pump. Reads never consume and uncertain writes retain exact bytes. */
internal class AndroidRuntimeTargetEvidencePump(
    private val core: AndroidRuntimeTargetEvidencePort,
    private val batchID: () -> String = { "rt1:${UUID.randomUUID().toString().replace("-", "")}" },
    private val captureAdmission: (RuntimeTargetEvent, RuntimeTargetEventReceipt, AndroidRuntimeTargetEvidenceReceipt) -> AndroidRuntimeTargetAdmission =
        ::captureRuntimeTargetAdmission,
) {
    private data class Chunk(
        val id: String,
        val events: List<RuntimeTargetEvent>,
        var call: AndroidPreparedHostInternalCoreCall<AndroidRuntimeTargetEvidenceReceipt>? = null,
        var receipt: AndroidRuntimeTargetEvidenceReceipt? = null,
    )
    private data class Pending(
        val batch: AndroidNativeRouteAttemptBatch,
        val provenance: AndroidRuntimeEvidenceProvenance,
        val network: AndroidRoutingNetworkContext,
        var chunks: List<Chunk>? = null,
    )
    private var pending: Pending? = null
    @Volatile private var currentStatus = AndroidRuntimeTargetPumpStatus()
    fun status(): AndroidRuntimeTargetPumpStatus = currentStatus

    /** Native calls must additionally hold the monitor lifecycle fence. Core calls must not. */
    fun drain(
        native: AndroidNativeRouteAttemptPort,
        provenance: AndroidRuntimeEvidenceProvenance,
        network: AndroidRoutingNetworkContext,
        isCurrent: () -> Boolean,
        onLearningReceipt: (AndroidRuntimeTargetEvidenceReceipt) -> Unit,
    ): Boolean {
        if (!isCurrent()) return false
        var work = pending
        if (work == null) {
            val batch = AndroidNativeRouteAttemptBatch.decode(native.read(128))
            currentStatus = currentStatus.copy(nativeDropped = batch.dropped)
            if (batch.entries.isEmpty()) return true
            work = Pending(batch, provenance, network)
            pending = work
            currentStatus = currentStatus.copy(pendingItems = batch.entries.size)
        }
        // This instance never adopts a replacement monitor's producer or artifact.
        check(work.provenance == provenance) { "target pump reporter owner changed" }
        if (!isCurrent()) return false
        currentStatus = currentStatus.copy(nativeDropped = AndroidNativeRouteAttemptBatch.decodeLiveLoss(native.status(), work.batch.epoch))
        if (work.chunks == null) {
            // The same immutable Native pending batch is persisted before any
            // legacy report or ACK. Failure keeps it intact; retries cannot
            // rebuild its source from today's Host context.
            val encoded = native.ordinaryPersist(work.batch.epoch, work.batch.token, work.batch.lastSequence)
            if (!isCurrent()) return false
            val classified = encoded?.let {
                AndroidOrdinaryRouteObservationReceipt.decode(it, work.batch) ?: return false
            }
            val remaining = if (classified == null) work.batch.entries else work.batch.entries.zip(classified.rows)
                .filter { (_, row) -> row.disposition == "other" }.map { (entry, _) -> entry }
            val chunks = split(work.batch, work.provenance, work.network, remaining)
            if (classified != null) currentStatus = currentStatus.copy(
                ordinaryAcceptedItems = currentStatus.ordinaryAcceptedItems + classified.rows.count { it.disposition == "accepted" },
                ordinaryDuplicateItems = currentStatus.ordinaryDuplicateItems + classified.rows.count { it.disposition == "duplicate" },
                ordinaryRejectedItems = currentStatus.ordinaryRejectedItems + classified.rows.count { it.disposition == "rejected" },
            )
            work.chunks = chunks
        }
        var calls = 0
        for (chunk in checkNotNull(work.chunks)) {
            if (chunk.receipt != null) continue
            if (!isCurrent() || calls++ >= MAX_REPORTS_PER_DRAIN) return false
            val call = chunk.call ?: core.prepareTargetEvidence(work.provenance, work.network, chunk.events, chunk.id)
                .also { chunk.call = it }
            val receipt = try {
                call.execute(isCurrent)
            } catch (failure: AndroidControlV1OperationException) {
                // A received deadline error proves this envelope was rejected. Only the envelope
                // can be renewed; batch ID, captured source fields and event protobufs stay fixed.
                if (failure is AndroidDefinitiveHostInternalCoreException &&
                    failure.code == ErrorCode.ERROR_CODE_DEADLINE_EXCEEDED
                ) chunk.call = null
                throw failure
            }
            if (!isCurrent()) return false
            check(receipt.batchID == chunk.id && receipt.items.size == chunk.events.size)
            chunk.receipt = receipt
            currentStatus = currentStatus.copy(
                acceptedItems = currentStatus.acceptedItems + receipt.items.count { it.disposition == "accepted" },
                duplicateItems = currentStatus.duplicateItems + receipt.items.count { it.disposition == "duplicate" },
                ignoredItems = currentStatus.ignoredItems + receipt.items.count { it.disposition == "ignored" },
                rejectedItems = currentStatus.rejectedItems + receipt.items.count { it.disposition == "rejected" },
            )
            recordAdmissionDiagnostics(chunk.events, receipt)
            // A duplicate can be the receipt of a learning commit whose earlier response was lost.
            if (chunk.events.zip(receipt.items).any { (event, item) ->
                    !event.hasTemporaryRouteFields() && (item.disposition == "accepted" || item.disposition == "duplicate")
                }) {
                onLearningReceipt(receipt)
            }
        }
        if (!isCurrent()) return false
        work.batch.validateAcknowledgement(native.acknowledge(work.batch.acknowledgement()))
        if (!isCurrent()) return false
        currentStatus = currentStatus.copy(
            pendingItems = 0,
            acknowledgedItems = currentStatus.acknowledgedItems + work.batch.entries.size,
        )
        pending = null
        return true
    }

    private fun recordAdmissionDiagnostics(events: List<RuntimeTargetEvent>, receipt: AndroidRuntimeTargetEvidenceReceipt) {
        // One telemetry lane writes; readers get one volatile publication of an unmodifiable
        // list whose records and protobuf messages are immutable. A failed diagnostic must
        // not invalidate a validated Core receipt, retry it, or prevent the normal native ack.
        try {
            val previous = currentStatus
            val records = ArrayList(previous.recentAdmissions)
            var dropped = previous.admissionDroppedByCapacity
            var omitted = previous.admissionOmittedByError
            events.zip(receipt.items).forEach { (event, item) ->
                try {
                    val captured = captureAdmission(event, item, receipt)
                    if (records.size == MAX_ADMISSION_DIAGNOSTICS) {
                        records.removeAt(0)
                        if (dropped < Long.MAX_VALUE) dropped++
                    }
                    records += captured
                } catch (_: Throwable) {
                    if (omitted < Long.MAX_VALUE) omitted++
                }
            }
            currentStatus = previous.copy(recentAdmissions = Collections.unmodifiableList(records),
                admissionDroppedByCapacity = dropped, admissionOmittedByError = omitted)
        } catch (_: Throwable) {
            // No diagnostic callback or allocation failure can change transport ownership.
            runCatching {
                val previous = currentStatus
                val omitted = previous.admissionOmittedByError
                currentStatus = previous.copy(admissionOmittedByError =
                    if (Long.MAX_VALUE - omitted < events.size) Long.MAX_VALUE else omitted + events.size)
            }
        }
    }

    private fun split(
        batch: AndroidNativeRouteAttemptBatch,
        provenance: AndroidRuntimeEvidenceProvenance,
        network: AndroidRoutingNetworkContext,
        entries: List<AndroidNativeRouteAttemptEntry> = batch.entries,
    ): List<Chunk> {
        val id = batchID()
        require(Regex("[A-Za-z0-9._:-]{1,58}").matches(id))
        val chunks = mutableListOf<Chunk>()
        var events = mutableListOf<RuntimeTargetEvent>()
        fun fits(items: List<RuntimeTargetEvent>): Boolean = ReportRuntimeTargetEvidenceRequest.newBuilder()
            .setProfileId(provenance.profileID).setProvenance(provenance.toProto())
            .setNetworkContext(network.toProto()).setEvidenceBatchId("$id:${chunks.size}")
            .addAllEvents(items).build().serializedSize <= TARGET_REPORT_MAX_PAYLOAD_BYTES
        for (entry in entries) {
            if (!fits(events + entry.event)) {
                require(events.isNotEmpty()) { "single native target event exceeds report bound" }
                chunks += Chunk("$id:${chunks.size}", events.toList())
                events = mutableListOf()
            }
            events += entry.event
            require(fits(events)) { "single native target event exceeds report bound" }
        }
        if (events.isNotEmpty()) chunks += Chunk("$id:${chunks.size}", events.toList())
        return chunks
    }

    companion object {
        private const val MAX_REPORTS_PER_DRAIN = 4
        const val MAX_ADMISSION_DIAGNOSTICS = 16
    }
}
