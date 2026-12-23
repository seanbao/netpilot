package app.netpilot.android

import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.ReportRuntimeDNSEvidenceRequest
import app.netpilot.contract.v1.RuntimeDNSBufferSnapshot
import app.netpilot.contract.v1.RuntimeDNSBufferedEvent
import app.netpilot.contract.v1.RuntimeDNSReportScope
import com.google.protobuf.CodedOutputStream
import java.util.UUID

private const val MAX_DNS_EVENTS_PER_TURN = 32

internal data class AndroidRuntimeDNSPumpStatus(
    val pendingItems: Int = 0,
    val acknowledgedItems: Long = 0,
    val acceptedItems: Long = 0,
    val duplicateItems: Long = 0,
    val ignoredItems: Long = 0,
    val rejectedItems: Long = 0,
    val nativeDropped: Map<String, Long> = emptyMap(),
)

/** A single telemetry lane owns immutable prepared reports until every receipt is durable. */
internal class AndroidRuntimeDNSEvidencePump(
    private val core: AndroidRuntimeDNSEvidencePort,
    private val batchID: () -> String = { "dns1:${UUID.randomUUID().toString().replace("-", "")}" },
) {
    private data class Chunk(
        val id: String,
        val entries: List<RuntimeDNSBufferedEvent>,
        var call: AndroidPreparedHostInternalCoreCall<AndroidRuntimeDNSEvidenceReceipt>? = null,
        var receipt: AndroidRuntimeDNSEvidenceReceipt? = null,
    )
    private data class Pending(
        val batch: AndroidNativeDNSBatch,
        val buffer: RuntimeDNSBufferSnapshot,
        val provenance: AndroidRuntimeEvidenceProvenance,
        val scope: RuntimeDNSReportScope,
        val chunks: List<Chunk>,
    )
    private var pending: Pending? = null
    private var lastEmptySnapshot: RuntimeDNSBufferSnapshot? = null
    @Volatile private var status = AndroidRuntimeDNSPumpStatus()
    fun status(): AndroidRuntimeDNSPumpStatus = status

    fun drain(
        native: AndroidNativeDNSPort,
        provenance: AndroidRuntimeEvidenceProvenance,
        prepareScope: () -> RuntimeDNSReportScope?,
        isCurrent: () -> Boolean,
        prepareCapture: () -> Boolean = { true },
    ): Boolean {
        if (!isCurrent()) return false
        var work = pending
        if (work == null) {
            // Keep the capture current even while idle: a changed network must not leave the
            // previous capture installed. Full Core report preparation is only needed when
            // there are new facts or a changed loss snapshot to report.
            if (!prepareCapture()) return false
            if (!isCurrent()) return false
            val batch = AndroidNativeDNSBatch.decode(native.read(128))
            if (!isCurrent()) return false
            status = status.copy(nativeDropped = batch.dropped)
            val buffer = batch.toBufferSnapshot()
            if (batch.entries.isEmpty() && buffer == lastEmptySnapshot) return true
            // A new scope may reject mixed old/unbound rows; it never rewrites queued facts.
            val scope = prepareScope() ?: return false
            if (!isCurrent()) return false
            val id = batchID().also { require(Regex("[A-Za-z0-9._:-]{1,58}").matches(it)) }
            val chunks = mutableListOf<Chunk>()
            var entries = mutableListOf<RuntimeDNSBufferedEvent>()
            val header = ReportRuntimeDNSEvidenceRequest.newBuilder().setReportScope(scope)
                .setProvenance(provenance.toProto()).setBufferSnapshot(buffer)
            fun chunkID() = "$id:${chunks.size}"
            fun headerBytes() = header.setEvidenceBatchId(chunkID()).build().serializedSize
            var bytes = headerBytes()
            for (entry in batch.entries) {
                val row = RuntimeDNSBufferedEvent.newBuilder().setSequence(entry.sequence).setEvent(entry.event).build()
                val rowBytes = CodedOutputStream.computeMessageSize(ReportRuntimeDNSEvidenceRequest.ENTRIES_FIELD_NUMBER, row)
                if (entries.size == minOf(MAX_DNS_EVENTS_PER_TURN, MAX_RUNTIME_DNS_REPORT_ENTRIES) ||
                    bytes + rowBytes > TARGET_REPORT_MAX_PAYLOAD_BYTES
                ) {
                    require(entries.isNotEmpty()) { "single DNS event exceeds the control envelope budget" }
                    chunks += Chunk(chunkID(), entries)
                    entries = mutableListOf()
                    bytes = headerBytes()
                }
                bytes += rowBytes
                require(bytes <= TARGET_REPORT_MAX_PAYLOAD_BYTES) { "single DNS event exceeds the control envelope budget" }
                entries += row
            }
            if (entries.isNotEmpty() || chunks.isEmpty()) chunks += Chunk(chunkID(), entries)
            work = Pending(batch, buffer, provenance, scope, chunks)
            pending = work
            status = status.copy(pendingItems = batch.entries.size)
        }
        check(work.provenance == provenance) { "DNS reporter owner changed" }
        if (!isCurrent()) return false
        status = status.copy(nativeDropped = AndroidNativeDNSBatch.decodeLiveLoss(native.status(), work.batch.epoch))
        // Preserve the previous 32-event work limit per turn even when
        // many small rows fit into one transaction. Large rows may still
        // need several envelopes. A retry starts at its exact frozen chunk.
        var attempts = 0
        var remaining = MAX_DNS_EVENTS_PER_TURN
        for (chunk in work.chunks) {
            if (chunk.receipt != null) continue
            if (!isCurrent() || attempts++ >= 4 || chunk.entries.size > remaining) return false
            remaining -= chunk.entries.size
            val call = chunk.call ?: core.prepareDNSEvidence(work.provenance, work.scope, work.buffer, chunk.entries, chunk.id).also { chunk.call = it }
            val receipt = try { call.execute(isCurrent) } catch (error: AndroidControlV1OperationException) {
                if (error is AndroidDefinitiveHostInternalCoreException && error.code == ErrorCode.ERROR_CODE_DEADLINE_EXCEEDED) chunk.call = null
                throw error
            }
            if (!isCurrent()) return false
            require(receipt.batchID == chunk.id && receipt.items.size == chunk.entries.size)
            chunk.receipt = receipt
            status = status.copy(
                acceptedItems = status.acceptedItems + receipt.items.count { it.disposition == "accepted" },
                duplicateItems = status.duplicateItems + receipt.items.count { it.disposition == "duplicate" },
                ignoredItems = status.ignoredItems + receipt.items.count { it.disposition == "ignored" },
                rejectedItems = status.rejectedItems + receipt.items.count { it.disposition == "rejected" },
            )
        }
        if (!isCurrent()) return false
        if (work.batch.entries.isEmpty()) {
            lastEmptySnapshot = work.buffer
        } else {
            work.batch.validateAcknowledgement(native.acknowledge(work.batch.acknowledgement()))
        }
        if (!isCurrent()) return false
        status = status.copy(pendingItems = 0, acknowledgedItems = status.acknowledgedItems + work.batch.entries.size)
        pending = null
        return true
    }
}
