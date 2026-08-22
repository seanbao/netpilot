package app.netpilot.android

import app.netpilot.contract.v1.ExecuteRequest
import app.netpilot.contract.v1.Operation
import app.netpilot.contract.v1.ReportRuntimeTargetEvidenceRequest
import app.netpilot.contract.v1.ReportRuntimeTargetEvidenceResponse
import app.netpilot.contract.v1.RuntimeTargetEvent
import app.netpilot.contract.v1.RuntimeTargetEventReceipt

internal data class AndroidRuntimeTargetEvidenceReceipt(
    val batchID: String,
    val stateVersion: AndroidCoreStateVersion,
    val configurationRevision: String,
    val scopeIdentity: String,
    val scopeEpoch: Long,
    val items: List<RuntimeTargetEventReceipt>,
) {
    val learningChanged: Boolean get() = items.any {
        it.disposition == "accepted" && !it.reasonCode.startsWith("temporary_") && !it.reasonCode.startsWith("persistent_")
    }
}

internal fun RuntimeTargetEvent.hasTemporaryRouteFields(): Boolean =
    routeSelectionKind.isNotEmpty() || temporaryRecordId.isNotEmpty() || temporaryRecordRevision != 0L ||
        temporaryExecutionIdentitySha256.isNotEmpty() || temporaryRoutesEpoch != 0L

internal fun RuntimeTargetEvent.hasPersistentRouteFields(): Boolean =
    routeSelectionKind == "persistent" || persistentRecordId.isNotEmpty() || persistentRecordRevision != 0L ||
        persistentExecutionIdentitySha256.isNotEmpty() || persistentRoutesEpoch != 0L

private fun validatePersistentRouteReceipt(event: RuntimeTargetEvent, receipt: RuntimeTargetEventReceipt) {
    require(receipt.acceptedTargetEpoch == 0L)
    if (receipt.disposition != "accepted" && receipt.disposition != "duplicate") return
    require(event.routeSelectionKind == "persistent")
    require(Regex("prr1:[0-9a-f]{32}").matches(event.persistentRecordId) && event.persistentRecordId != "prr1:" + "0".repeat(32))
    require(event.persistentRecordRevision != 0L && java.lang.Long.compareUnsigned(event.persistentRoutesEpoch, event.persistentRecordRevision) >= 0)
    require(Regex("sha256:[0-9a-f]{64}").matches(event.persistentExecutionIdentitySha256) && event.planIdentity == event.persistentExecutionIdentitySha256 && event.planGeneration != 0L)
    require(event.templateIdentitySha256.isEmpty() && event.targetScopeIdentity.isEmpty() && event.targetScopeEpoch == 0L && event.targetEpoch == 0L && !event.identityOmitted)
    require(event.temporaryRecordId.isEmpty() && event.temporaryRecordRevision == 0L && event.temporaryExecutionIdentitySha256.isEmpty() && event.temporaryRoutesEpoch == 0L)
    require(receipt.reasonCode == if (receipt.disposition == "accepted") "persistent_dial_fact_only" else "persistent_already_recorded")
}

private fun validateTemporaryRouteReceipt(event: RuntimeTargetEvent, receipt: RuntimeTargetEventReceipt) {
    require(receipt.acceptedTargetEpoch == 0L)
    if (receipt.disposition != "accepted" && receipt.disposition != "duplicate") return
    require(event.routeSelectionKind == "temporary")
    require(!event.hasPersistentRouteFields())
    require(Regex("ttr1:[0-9a-f]{32}").matches(event.temporaryRecordId) &&
        event.temporaryRecordId != "ttr1:" + "0".repeat(32))
    require(event.temporaryRecordRevision != 0L &&
        java.lang.Long.compareUnsigned(event.temporaryRoutesEpoch, event.temporaryRecordRevision) >= 0)
    require(Regex("sha256:[0-9a-f]{64}").matches(event.temporaryExecutionIdentitySha256) &&
        event.planIdentity == event.temporaryExecutionIdentitySha256 && event.planGeneration != 0L)
    require(event.templateIdentitySha256.isEmpty() && event.targetScopeIdentity.isEmpty() &&
        event.targetScopeEpoch == 0L && event.targetEpoch == 0L && !event.identityOmitted)
    require(receipt.reasonCode == if (receipt.disposition == "accepted") "temporary_dial_fact_only" else "temporary_already_recorded")
}

internal interface AndroidRuntimeTargetEvidencePort {
    fun prepareTargetEvidence(
        provenance: AndroidRuntimeEvidenceProvenance,
        network: AndroidRoutingNetworkContext,
        events: List<RuntimeTargetEvent>,
        batchID: String,
    ): AndroidPreparedHostInternalCoreCall<AndroidRuntimeTargetEvidenceReceipt>
}

internal fun AndroidHostInternalCoreClient.prepareRuntimeTargetEvidence(
    provenance: AndroidRuntimeEvidenceProvenance,
    network: AndroidRoutingNetworkContext,
    events: List<RuntimeTargetEvent>,
    batchID: String,
): AndroidPreparedHostInternalCoreCall<AndroidRuntimeTargetEvidenceReceipt> {
    require(events.isNotEmpty() && events.size <= 128)
    require(Regex("[A-Za-z0-9._:-]{1,64}").matches(batchID))
    require(events.map { it.attemptId to it.stage }.toSet().size == events.size)
    val request = ReportRuntimeTargetEvidenceRequest.newBuilder()
        .setProfileId(provenance.profileID)
        .setEvidenceBatchId(batchID)
        .setProvenance(provenance.toProto())
        .setNetworkContext(network.toProto())
        .addAllEvents(events)
        .build()
    require(request.serializedSize <= TARGET_REPORT_MAX_PAYLOAD_BYTES) {
        "target evidence sub-batch exceeds the control envelope budget"
    }
    return prepare(
        Operation.OPERATION_REPORT_RUNTIME_TARGET_EVIDENCE,
        ExecuteRequest.newBuilder().setReportRuntimeTargetEvidence(request).build(),
    ) { response -> validateTargetEvidenceReceipt(request, response.reportRuntimeTargetEvidence) }
}

internal const val TARGET_REPORT_MAX_PAYLOAD_BYTES = 60 * 1024

private fun validateTargetEvidenceReceipt(
    request: ReportRuntimeTargetEvidenceRequest,
    response: ReportRuntimeTargetEvidenceResponse,
): AndroidRuntimeTargetEvidenceReceipt {
    require(response.evidenceBatchId == request.evidenceBatchId)
    require(response.hasProvenance() && response.provenance == request.provenance)
    require(response.hasSourceStateVersion())
    val version = AndroidCoreStateVersion.fromProto(
        response.sourceStateVersion,
        "report_runtime_target_evidence.source_state_version",
    )
    require(Regex("sha256:[0-9a-f]{64}").matches(response.configurationRevision))
    val activeScope = Regex("sha256:[0-9a-f]{64}").matches(response.scopeIdentitySha256) && response.scopeEpoch != 0L
    val emptyScope = response.scopeIdentitySha256.isEmpty() && response.scopeEpoch == 0L
    require(activeScope || emptyScope)
    require(response.receiptsCount == request.eventsCount)
    val counts = linkedMapOf("accepted" to 0, "duplicate" to 0, "ignored" to 0, "rejected" to 0)
    response.receiptsList.zip(request.eventsList).forEach { (receipt, event) ->
        require(receipt.attemptId == event.attemptId && receipt.stage == event.stage)
        require(receipt.producerTargetEpoch == event.targetEpoch)
        require(receipt.disposition in counts)
        if (event.hasPersistentRouteFields()) {
            validatePersistentRouteReceipt(event, receipt)
        } else if (event.hasTemporaryRouteFields()) {
            validateTemporaryRouteReceipt(event, receipt)
        } else {
            // A mixed batch may contain accepted temporary facts and rejected retired learning.
            // Only those explicit rejections may release automatic events without a live scope.
            require(activeScope || receipt.disposition == "rejected" &&
                receipt.reasonCode in setOf("stale_learning_scope", "learning_disabled", "source_owner_mismatch"))
            require(!receipt.reasonCode.startsWith("temporary_"))
            require(!receipt.reasonCode.startsWith("persistent_"))
        }
        if (receipt.disposition == "accepted" || receipt.disposition == "duplicate") {
            val producer = request.provenance.producer
            require(event.ownerEpoch == "${producer.opaqueId}:${producer.generation}")
            require(event.stage == "settled")
        }
        require(receipt.reasonCode.isNotBlank() && receipt.reasonCode.length <= 128)
        counts[receipt.disposition] = requireNotNull(counts[receipt.disposition]) + 1
    }
    require(response.acceptedCount == counts["accepted"])
    require(response.duplicateCount == counts["duplicate"])
    require(response.ignoredCount == counts["ignored"])
    require(response.rejectedCount == counts["rejected"])
    return AndroidRuntimeTargetEvidenceReceipt(
        batchID = response.evidenceBatchId,
        stateVersion = version,
        configurationRevision = response.configurationRevision,
        scopeIdentity = response.scopeIdentitySha256,
        scopeEpoch = response.scopeEpoch,
        items = response.receiptsList.toList(),
    )
}
