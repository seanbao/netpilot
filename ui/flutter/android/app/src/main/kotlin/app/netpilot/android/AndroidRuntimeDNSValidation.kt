package app.netpilot.android

import app.netpilot.contract.v1.*

internal object AndroidRuntimeDNSValidation {
    private val hash = Regex("sha256:[0-9a-f]{64}")
    private fun data(ok: Boolean, field: String) {
        if (!ok) throw AndroidControlV1ProviderDataException(field, "DNS evidence identity or pagination is invalid")
    }
    private fun source(value: RuntimeDNSCaptureSource) {
        try { value.toAndroid() } catch (_: RuntimeException) { data(false, "dns.source") }
    }
    fun request(request: ExecuteRequest) {
        if (request.operationCase != ExecuteRequest.OperationCase.READ_RUNTIME_DNS_EVIDENCE) return
        val read = request.readRuntimeDnsEvidence
        when (read.selectorCase) {
            ReadRuntimeDNSEvidenceRequest.SelectorCase.FIRST_PAGE -> {
                data(read.firstPage.profileId.isNotBlank() && read.firstPage.profileId.length <= 128 && read.firstPage.pageSize in 0..8, "dns.first_page")
                if (read.firstPage.hasMinimumStateVersion()) AndroidCoreStateVersion.fromProto(read.firstPage.minimumStateVersion, "dns.minimum")
            }
            ReadRuntimeDNSEvidenceRequest.SelectorCase.PAGE_TOKEN -> data(read.pageToken.isNotBlank() && read.pageToken.length <= 256, "dns.page_token")
            else -> data(false, "dns.selector")
        }
    }
    fun result(request: ExecuteRequest, response: ExecuteResponse) {
        if (request.operationCase != ExecuteRequest.OperationCase.READ_RUNTIME_DNS_EVIDENCE) return
        val page = response.readRuntimeDnsEvidence
        data(page.hasSourceStateVersion() && page.profileId.isNotBlank() && hash.matches(page.configurationRevision), "dns.page")
        val version = AndroidCoreStateVersion.fromProto(page.sourceStateVersion, "dns.source_state_version")
        data(page.snapshotId.isNotBlank() && page.snapshotId.length <= 256 && page.snapshotUnixMs > 0 && page.offset >= 0 &&
            page.totalRetainedRecords in 0..256 && page.recordsCount <= 8 && page.offset.toLong() + page.recordsCount <= page.totalRetainedRecords &&
            page.complete == page.nextPageToken.isEmpty() && page.complete == (page.offset.toLong() + page.recordsCount == page.totalRetainedRecords.toLong()) &&
            page.nextPageToken.length <= 256, "dns.pagination")
        data(page.recordLimit == 256 && page.retentionMs == 300_000L && page.historicalScopeOnly && page.bufferSnapshotsCount <= 4, "dns.retention")
        val first = request.readRuntimeDnsEvidence.takeIf { it.hasFirstPage() }?.firstPage
        if (first != null) {
            data(page.profileId == first.profileId && page.offset == 0 && page.recordsCount <= (if (first.pageSize == 0) 8 else first.pageSize), "dns.first_page")
            if (first.hasMinimumStateVersion()) data(version.covers(AndroidCoreStateVersion.fromProto(first.minimumStateVersion, "dns.minimum")), "dns.minimum")
        }
        page.recordsList.forEach { record ->
            data(record.hasReportScope() && record.reportScope.profileId == page.profileId && hash.matches(record.reportScope.configurationRevision) &&
                record.reportScope.hasCurrentCaptureSource() && record.hasEvent() && record.event.hasSource(), "dns.record")
            source(record.event.source)
            data(record.event.source == record.reportScope.currentCaptureSource && record.event.schemaVersion == 1 &&
                record.event.stage == "completed" && record.event.operationId.length in 1..64 && record.event.startedUnixNs > 0 &&
                record.event.endedUnixNs >= record.event.startedUnixNs && record.event.observedUnixNs >= record.event.endedUnixNs &&
                record.retainedAtUnixMs > 0 && record.sequence != 0L && Regex("[0-9a-f]{32}").matches(record.bufferEpoch) &&
                hash.matches(record.contentSha256) && record.event.addressesCount <= 16,
                "dns.raw_fact")
        }
        page.bufferSnapshotsList.forEach { buffer ->
            data(buffer.hasReportScope() && buffer.reportScope.profileId == page.profileId && buffer.reportScope.hasCurrentCaptureSource() &&
                hash.matches(buffer.reportScope.configurationRevision) && buffer.hasSnapshot() && buffer.retainedAtUnixMs > 0, "dns.buffer_scope")
            source(buffer.reportScope.currentCaptureSource)
            data(buffer.snapshot.capacity in 1..512 && buffer.snapshot.maxBatchBytes == 256 * 1024 &&
                buffer.snapshot.retained in 0..512 && buffer.snapshot.evidenceKind == "native_dns_and_pre_match_facts_only", "dns.buffer")
        }
    }
    fun recovery(request: RecoverRuntimeDNSRequest, response: RecoverRuntimeDNSResponse) {
        val ticket = when (request.actionCase) {
            RecoverRuntimeDNSRequest.ActionCase.BEGIN -> request.begin.ticket
            RecoverRuntimeDNSRequest.ActionCase.QUERY -> request.query
            RecoverRuntimeDNSRequest.ActionCase.CANCEL -> request.cancel
            else -> { data(false, "dns.recovery_action"); return }
        }
        data(response.hasTicket() && response.ticket == ticket && response.disposition in setOf("running", "applied", "not_applied", "rejected", "cancelled", "not_found", "unknown") &&
            Regex("[a-z_]{1,64}").matches(response.reasonCode) && response.exchangeAttempts in 0..4 &&
            response.cacheApplied == (response.disposition == "applied"), "dns.recovery_receipt")
        if (request.hasBegin()) data(response.profileId == request.begin.profileId &&
            response.triggerOperationId == request.begin.triggerOperationId && response.candidateId == request.begin.candidateId, "dns.recovery_origin")
    }
}
