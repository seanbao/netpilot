package app.netpilot.android

import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.RuntimeDNSBufferedEvent
import app.netpilot.contract.v1.RuntimeDNSReportScope
import java.util.UUID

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
        val provenance: AndroidRuntimeEvidenceProvenance,
        val scope: RuntimeDNSReportScope,
        val chunks: List<Chunk>,
    )
    private var pending: Pending? = null
    private var lastEmptySnapshot: app.netpilot.contract.v1.RuntimeDNSBufferSnapshot? = null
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
            if (batch.entries.isEmpty() && batch.toBufferSnapshot() == lastEmptySnapshot) return true
            // A new scope may reject mixed old/unbound rows; it never rewrites queued facts.
            val scope = prepareScope() ?: return false
            if (!isCurrent()) return false
            val id = batchID().also { require(Regex("[A-Za-z0-9._:-]{1,58}").matches(it)) }
            val buffer = batch.toBufferSnapshot()
            val chunks = mutableListOf<Chunk>()
            var entries = mutableListOf<RuntimeDNSBufferedEvent>()
            fun fits(rows: List<RuntimeDNSBufferedEvent>): Boolean = rows.size <= 8 &&
                app.netpilot.contract.v1.ReportRuntimeDNSEvidenceRequest.newBuilder().setReportScope(scope)
                    .setProvenance(provenance.toProto()).setEvidenceBatchId("$id:${chunks.size}")
                    .setBufferSnapshot(buffer).addAllEntries(rows).build().serializedSize <= TARGET_REPORT_MAX_PAYLOAD_BYTES
            for (entry in batch.entries) {
                val row = RuntimeDNSBufferedEvent.newBuilder().setSequence(entry.sequence).setEvent(entry.event).build()
                if (!fits(entries + row)) {
                    require(entries.isNotEmpty()) { "single DNS event exceeds the control envelope budget" }
                    chunks += Chunk("$id:${chunks.size}", entries.toList())
                    entries = mutableListOf()
                }
                entries += row
                require(fits(entries)) { "single DNS event exceeds the control envelope budget" }
            }
            if (entries.isNotEmpty() || chunks.isEmpty()) chunks += Chunk("$id:${chunks.size}", entries.toList())
            work = Pending(batch, provenance, scope, chunks)
            pending = work
            status = status.copy(pendingItems = batch.entries.size)
        }
        check(work.provenance == provenance) { "DNS reporter owner changed" }
        if (!isCurrent()) return false
        status = status.copy(nativeDropped = AndroidNativeDNSBatch.decodeLiveLoss(native.status(), work.batch.epoch))
        var attempts = 0
        for (chunk in work.chunks) {
            if (chunk.receipt != null) continue
            if (!isCurrent() || attempts++ >= 4) return false
            val call = chunk.call ?: core.prepareDNSEvidence(work.provenance, work.scope, work.batch.toBufferSnapshot(), chunk.entries, chunk.id).also { chunk.call = it }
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
            lastEmptySnapshot = work.batch.toBufferSnapshot()
        } else {
            work.batch.validateAcknowledgement(native.acknowledge(work.batch.acknowledgement()))
        }
        if (!isCurrent()) return false
        status = status.copy(pendingItems = 0, acknowledgedItems = status.acknowledgedItems + work.batch.entries.size)
        pending = null
        return true
    }
}
