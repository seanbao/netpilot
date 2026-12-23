package app.netpilot.android

import app.netpilot.contract.v1.ExecuteRequest
import app.netpilot.contract.v1.Operation
import app.netpilot.contract.v1.ReportRuntimeDNSEvidenceRequest
import app.netpilot.contract.v1.ReportRuntimeDNSEvidenceResponse
import app.netpilot.contract.v1.RuntimeDNSBufferSnapshot
import app.netpilot.contract.v1.RuntimeDNSBufferedEvent
import app.netpilot.contract.v1.RuntimeDNSEventReceipt
import app.netpilot.contract.v1.RuntimeDNSReportScope

// Pack one telemetry turn when the byte bound permits. OP144 keeps one
// receipt per native sequence. OP145's display page remains eight rows.
internal const val MAX_RUNTIME_DNS_REPORT_ENTRIES = 32

internal data class AndroidRuntimeDNSEvidenceReceipt(
    val batchID: String,
    val stateVersion: AndroidCoreStateVersion,
    val configurationRevision: String,
    val items: List<RuntimeDNSEventReceipt>,
)
internal interface AndroidRuntimeDNSEvidencePort {
    fun prepareDNSEvidence(
        provenance: AndroidRuntimeEvidenceProvenance,
        scope: RuntimeDNSReportScope,
        buffer: RuntimeDNSBufferSnapshot,
        entries: List<RuntimeDNSBufferedEvent>,
        batchID: String,
    ): AndroidPreparedHostInternalCoreCall<AndroidRuntimeDNSEvidenceReceipt>
}

internal fun AndroidHostInternalCoreClient.prepareRuntimeDNSEvidence(
    provenance: AndroidRuntimeEvidenceProvenance,
    scope: RuntimeDNSReportScope,
    buffer: RuntimeDNSBufferSnapshot,
    entries: List<RuntimeDNSBufferedEvent>,
    batchID: String,
): AndroidPreparedHostInternalCoreCall<AndroidRuntimeDNSEvidenceReceipt> {
    require(entries.size <= MAX_RUNTIME_DNS_REPORT_ENTRIES && Regex("[A-Za-z0-9._:-]{1,64}").matches(batchID))
    require(scope.profileId == provenance.profileID && scope.hasCurrentCaptureSource())
    val source = scope.currentCaptureSource.toAndroid()
    require(source.ownerEpoch == "${provenance.producer.opaqueID}:${provenance.producer.generation}")
    require(source.artifactSHA256 == "sha256:${provenance.owner.artifact.configSHA256}")
    require(Regex("sha256:[0-9a-f]{64}").matches(scope.configurationRevision))
    val request = ReportRuntimeDNSEvidenceRequest.newBuilder().setReportScope(scope)
        .setProvenance(provenance.toProto()).setEvidenceBatchId(batchID)
        .setBufferSnapshot(buffer).addAllEntries(entries).build()
    require(request.serializedSize <= TARGET_REPORT_MAX_PAYLOAD_BYTES)
    return prepare(Operation.OPERATION_REPORT_RUNTIME_DNS_EVIDENCE,
        ExecuteRequest.newBuilder().setReportRuntimeDnsEvidence(request).build()) { response ->
        validateDNSEvidenceReceipt(request, response.reportRuntimeDnsEvidence)
    }
}

internal fun validateDNSEvidenceReceipt(
    request: ReportRuntimeDNSEvidenceRequest,
    response: ReportRuntimeDNSEvidenceResponse,
): AndroidRuntimeDNSEvidenceReceipt {
    require(response.evidenceBatchId == request.evidenceBatchId)
    require(response.hasReportScope() && response.reportScope == request.reportScope)
    require(response.hasProvenance() && response.provenance == request.provenance)
    require(response.hasBufferSnapshot() && response.bufferSnapshot == request.bufferSnapshot)
    require(response.hasSourceStateVersion())
    val version = AndroidCoreStateVersion.fromProto(response.sourceStateVersion, "report_runtime_dns_evidence.source_state_version")
    require(Regex("sha256:[0-9a-f]{64}").matches(response.configurationRevision))
    require(response.receiptsCount == request.entriesCount)
    val counts = linkedMapOf("accepted" to 0, "duplicate" to 0, "ignored" to 0, "rejected" to 0)
    response.receiptsList.zip(request.entriesList).forEach { (receipt, entry) ->
        require(receipt.sequence == entry.sequence && receipt.operationId == entry.event.operationId && receipt.stage == entry.event.stage)
        require(receipt.disposition in counts && Regex("[a-z_]{1,64}").matches(receipt.reasonCode))
        if (receipt.disposition in setOf("accepted", "duplicate", "ignored")) {
            require(entry.event.hasSource() && entry.event.source == request.reportScope.currentCaptureSource)
            require(entry.event.stage == if (receipt.disposition == "ignored") "started" else "completed")
        }
        counts[receipt.disposition] = requireNotNull(counts[receipt.disposition]) + 1
    }
    require(response.acceptedCount == counts["accepted"] && response.duplicateCount == counts["duplicate"] &&
        response.ignoredCount == counts["ignored"] && response.rejectedCount == counts["rejected"])
    return AndroidRuntimeDNSEvidenceReceipt(response.evidenceBatchId, version, response.configurationRevision, response.receiptsList.toList())
}

internal fun AndroidNativeDNSBatch.toBufferSnapshot(): RuntimeDNSBufferSnapshot {
    val status = BoundedNativeJSON(raw).objectValue().getValue("status").nativeObject()
    return RuntimeDNSBufferSnapshot.newBuilder().setBufferEpoch(epoch).setBatchToken(token)
        .setFirstSequence(firstSequence).setLastSequence(lastSequence).setOffered(status.uint64("offered"))
        .setDroppedCapacity(requireNotNull(dropped["capacity"])).setDroppedContended(requireNotNull(dropped["contended"]))
        .setDroppedInvalid(requireNotNull(dropped["invalid"])).setDroppedSequenceExhausted(requireNotNull(dropped["sequence_exhausted"]))
        .setAcknowledgedThrough(status.uint64("acknowledged_through")).setBufferLastSequence(status.uint64("last_sequence"))
        .setRetained(status.uint32("retained")).setCapacity(status.uint32("capacity"))
        .setMaxBatchBytes(status.uint32("max_batch_bytes")).setPendingBatch(status.boolean("pending_batch"))
        .setEvidenceKind(status.string("evidence_kind")).build()
}
