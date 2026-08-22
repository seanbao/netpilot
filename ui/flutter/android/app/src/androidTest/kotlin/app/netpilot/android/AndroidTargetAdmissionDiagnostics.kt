package app.netpilot.android

import org.json.JSONArray
import org.json.JSONObject

/** Read a frozen pump snapshot; never read or acknowledge the native event queue. */
internal fun targetAdmissionDiagnostics(status: AndroidRuntimeTargetPumpStatus): JSONObject {
    fun unsigned(value: Long) = java.lang.Long.toUnsignedString(value)
    return JSONObject().put("capacity", AndroidRuntimeTargetEvidencePump.MAX_ADMISSION_DIAGNOSTICS)
        .put("retained", status.recentAdmissions.size)
        .put("dropped_by_capacity", status.admissionDroppedByCapacity)
        .put("omitted_by_capture_error", status.admissionOmittedByError)
        .put("complete_history", status.admissionDroppedByCapacity == 0L && status.admissionOmittedByError == 0L)
        .put("pending_items", status.pendingItems).put("acknowledged_items", status.acknowledgedItems)
        .put("accepted_items", status.acceptedItems).put("duplicate_items", status.duplicateItems)
        .put("ignored_items", status.ignoredItems).put("rejected_items", status.rejectedItems)
        .put("native_dropped", JSONObject(status.nativeDropped))
        .put("entries", JSONArray(status.recentAdmissions.map { item ->
            val e = item.event
            val r = item.receipt
            JSONObject().put("batch_id", item.batchID)
                .put("response_state_version", JSONObject().put("lineage", item.stateVersion.lineage).put("generation", item.stateVersion.generation))
                .put("response_configuration_revision", item.configurationRevision)
                .put("response_scope_identity", item.scopeIdentity).put("response_scope_epoch", unsigned(item.scopeEpoch))
                .put("receipt", JSONObject().put("attempt_id", r.attemptId).put("stage", r.stage)
                    .put("disposition", r.disposition).put("reason_code", r.reasonCode)
                    .put("producer_target_epoch", unsigned(r.producerTargetEpoch)).put("accepted_target_epoch", unsigned(r.acceptedTargetEpoch))
                    .put("target", if (!r.hasTarget()) JSONObject.NULL else JSONObject().put("kind", r.target.kind)
                        .put("value", r.target.value).put("port", r.target.port).put("protocol", r.target.protocol).put("family", r.target.family)))
                .put("event", JSONObject().put("attempt_id", e.attemptId).put("stage", e.stage).put("owner_epoch", e.ownerEpoch)
                    .put("host", e.host).put("host_source", e.hostSource).put("host_confidence", e.hostConfidence)
                    .put("dns_valid_until_unix_ms", e.dnsValidUntilUnixMs).put("original_ip", e.originalIp)
                    .put("destination_ip", e.destinationIp).put("destination_is_fake_ip", e.destinationIsFakeIp)
                    .put("destination_port", e.destinationPort).put("transport", e.transport).put("inbound_type", e.inboundType)
                    .put("resolution_kind", e.resolutionKind).put("resolution_mode", e.resolutionMode)
                    .put("rule_fingerprint", e.ruleFingerprint).put("original_adapter", e.originalAdapter)
                    .put("catalog_identity_sha256", e.catalogIdentitySha256).put("template_identity_sha256", e.templateIdentitySha256)
                    .put("rule_space", e.ruleSpace).put("rule_index", e.ruleIndex).put("rule_index_known", e.ruleIndexKnown)
                    .put("native_epoch", unsigned(e.nativeEpoch)).put("rule_revision", e.ruleRevision).put("proxy_revision", e.proxyRevision)
                    .put("plan_identity", e.planIdentity).put("plan_generation", unsigned(e.planGeneration))
                    .put("target_scope_identity", e.targetScopeIdentity).put("target_scope_epoch", unsigned(e.targetScopeEpoch))
                    .put("target_epoch", unsigned(e.targetEpoch)).put("candidate_adapter", e.candidateAdapter)
                    .put("actual_adapter", e.actualAdapter).put("adapter_chain", JSONArray(e.adapterChainList))
                    .put("started_unix_ns", e.startedUnixNs.toString()).put("observed_unix_ns", e.observedUnixNs.toString())
                    .put("ended_unix_ns", e.endedUnixNs.toString()).put("elapsed_ns", e.elapsedNs.toString())
                    .put("dial_outcome", e.dialOutcome).put("failure_kind", e.failureKind).put("disposition", e.disposition)
                    .put("context_state", e.contextState).put("cancellation_reason", e.cancellationReason)
                    .put("connection_close_requested", e.connectionCloseRequested).put("close_failure_kind", e.closeFailureKind)
                    .put("identity_omitted", e.identityOmitted))
        }))
}
