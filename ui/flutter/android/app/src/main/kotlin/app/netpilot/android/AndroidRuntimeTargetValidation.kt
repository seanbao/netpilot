package app.netpilot.android

import app.netpilot.contract.v1.*

internal fun RuntimeTargetAddressFilter.validSelector(): Boolean =
    kind in setOf("domain", "ipv4", "ipv6") && value.isNotBlank() &&
        value == value.trim() && value.length <= 253 && value.none(Char::isISOControl) &&
        port in 0..65535

internal fun RuntimeTargetAddressFilter.matches(target: RuntimeTargetIdentity): Boolean =
    kind == target.kind && value == target.value && (port == 0 || port == target.port)

/** Bounded target facts are Core projections; Android never derives success. */
internal object AndroidRuntimeTargetValidation {
    private val hash = Regex("sha256:[0-9a-f]{64}")
    private val statuses = setOf("uninitialized", "disabled", "stale_configuration", "retained", "current", "network_changed", "native_observation")
    private const val maximumTime = 8_640_000_000_000_000L
    private val attemptID = Regex("[A-Za-z0-9:_.-]{1,128}")
    private val nativeRuleTypes = setOf("Domain", "DomainSuffix", "DomainKeyword", "DomainRegex", "DomainWildcard",
        "GeoSite", "GeoIP", "SrcGeoIP", "IPASN", "SrcIPASN", "IPCIDR", "SrcIPCIDR", "IPSuffix", "SrcIPSuffix",
        "SrcPort", "DstPort", "InPort", "DSCP", "InUser", "InName", "InType", "ProcessName", "ProcessPath",
        "ProcessNameRegex", "ProcessPathRegex", "ProcessNameWildcard", "ProcessPathWildcard", "RematchName", "RuleSet",
        "Network", "Uid", "SubRules", "Match", "AND", "OR", "NOT", "Unknown")
    // Match Go's fixed White_Space and C0/C1 control sets rather than Android's
    // version-dependent Character classification or platform trim behavior.
    private fun historyWhitespace(ch: Char): Boolean = ch.code in 9..13 || ch.code == 32 || ch.code == 0x85 ||
        ch.code == 0xa0 || ch.code == 0x1680 || ch.code in 0x2000..0x200a || ch.code in 0x2028..0x2029 ||
        ch.code == 0x202f || ch.code == 0x205f || ch.code == 0x3000
    private fun historicalName(value: String, limit: Int): Boolean = value.isNotEmpty() &&
        !historyWhitespace(value.first()) && !historyWhitespace(value.last()) &&
        value.toByteArray(Charsets.UTF_8).size <= limit && value !in setOf(".", "..") &&
        value.none { it.code in 0..31 || it.code in 127..159 || it in ":/\\@?#%&=" }
    private fun fileLabel(value: String): Boolean = historicalName(value, 128) &&
        value.all { it in 'A'..'Z' || it in 'a'..'z' || it in '0'..'9' || it in " ._-" ||
            it.code in 0x3400..0x4dbf || it.code in 0x4e00..0x9fff } &&
        listOf("token", "secret", "password", "apikey").none { value.contains(it, ignoreCase = true) }
    private fun requireData(condition: Boolean, field: String) {
        if (!condition) throw AndroidControlV1ProviderDataException(field, "target evidence identity or pagination is invalid")
    }
    private fun text(value: String, limit: Int = 256): Boolean = value.isNotBlank() && value == value.trim() &&
        value.toByteArray(Charsets.UTF_8).size <= limit && value.none(Char::isISOControl) && !value.contains("://")
    private fun time(value: Long): Boolean = value in 0..maximumTime

    // Numeric-only parsing and canonical formatting, never DNS or a socket.
    // Keep mapped IPv6 spelling/family exactly as Core's netip.String does.
    private fun numericAddress(value: String): List<Int>? {
        if (value.length !in 1..64) return null
        fun ipv4(raw: String): List<Int>? {
            val parts = raw.split('.')
            if (parts.size != 4) return null
            return parts.map {
                if (it.isEmpty() || it.length > 3 || it.any { c -> c !in '0'..'9' } || it.length > 1 && it.startsWith('0')) return null
                it.toIntOrNull()?.takeIf { byte -> byte in 0..255 } ?: return null
            }
        }
        if (':' !in value) return ipv4(value)
        if (value.any { it !in "0123456789abcdefABCDEF:." }) return null
        var raw = value
        if ('.' in raw) {
            val tail = ipv4(raw.substringAfterLast(':')) ?: return null
            raw = raw.substringBeforeLast(':') + ":" + ((tail[0] shl 8) + tail[1]).toString(16) +
                ":" + ((tail[2] shl 8) + tail[3]).toString(16)
        }
        val compression = raw.indexOf("::")
        if (compression != raw.lastIndexOf("::")) return null
        fun words(part: String): List<Int>? {
            if (part.isEmpty()) return emptyList()
            return part.split(':').map {
                if (it.isEmpty() || it.length > 4) return null
                it.toIntOrNull(16)?.takeIf { word -> word in 0..65535 } ?: return null
            }
        }
        val left = words(if (compression < 0) raw else raw.substring(0, compression)) ?: return null
        val right = if (compression < 0) emptyList() else words(raw.substring(compression + 2)) ?: return null
        val count = left.size + right.size
        if (if (compression < 0) count != 8 else count >= 8) return null
        val bytes = (left + List(8 - count) { 0 } + right).flatMap { listOf(it shr 8, it and 255) }
        return if (bytes.take(10).all { it == 0 } && bytes[10] == 255 && bytes[11] == 255) bytes.takeLast(4) else bytes
    }
    private fun canonicalAddress(value: String, bytes: List<Int>): String {
        if (bytes.size == 4) return (if (':' in value) "::ffff:" else "") + bytes.joinToString(".")
        val words = bytes.chunked(2).map { (it[0] shl 8) + it[1] }
        var start = -1
        var count = 0
        var index = 0
        while (index < words.size) {
            if (words[index] != 0) { index++; continue }
            val first = index
            while (index < words.size && words[index] == 0) index++
            if (index - first >= 2 && index - first > count) { start = first; count = index - first }
        }
        if (start < 0) return words.joinToString(":") { it.toString(16) }
        return words.take(start).joinToString(":") { it.toString(16) } + "::" +
            words.drop(start + count).joinToString(":") { it.toString(16) }
    }

    private fun ordinaryEvent(event: RuntimeTargetEvent, target: RuntimeTargetIdentity, profileID: String, capturedAt: Long) {
        requireData(event.hasOrdinaryObservation() && event.schemaVersion == 1 && attemptID.matches(event.attemptId) &&
            event.stage in setOf("started", "completed", "settled", "cancel_requested") && !event.identityOmitted &&
            event.startedUnixNs > 0 && event.observedUnixNs >= event.startedUnixNs && event.elapsedNs in 0..120_000_000_000L &&
            (event.endedUnixNs == 0L || event.endedUnixNs in event.startedUnixNs..event.observedUnixNs) &&
            event.dnsValidUntilUnixMs >= 0 && event.transport == target.protocol && event.destinationPort == target.port &&
            event.resolutionMode == "rule" && text(event.inboundType, 128) && text(event.originalAdapter) && text(event.candidateAdapter) &&
            event.adapterChainCount <= 8 && event.adapterChainList.all { text(it, 512) } &&
            event.planIdentity.isEmpty() && event.planGeneration == 0L && event.targetScopeIdentity.isEmpty() &&
            event.targetScopeEpoch == 0L && event.targetEpoch == 0L && event.routeSelectionKind.isEmpty() &&
            event.temporaryRecordId.isEmpty() && event.temporaryRecordRevision == 0L && event.temporaryExecutionIdentitySha256.isEmpty() &&
            event.temporaryRoutesEpoch == 0L && event.persistentRecordId.isEmpty() && event.persistentRecordRevision == 0L &&
            event.persistentExecutionIdentitySha256.isEmpty() && event.persistentRoutesEpoch == 0L && event.transferTrialIdentitySha256.isEmpty(),
            "target.ordinary.event")
        requireData(if (event.ruleIndexKnown) text(event.ruleSpace, 128) && hash.matches(event.ruleFingerprint)
            else event.ruleFingerprint.isEmpty() && event.resolutionKind == "unmatched" &&
                (event.ruleSpace.isEmpty() || text(event.ruleSpace, 128)), "target.ordinary.rule")
        val strings = listOf(event.host, event.hostSource, event.hostConfidence, event.originalIp, event.destinationIp,
            event.actualAdapter, event.resolutionKind, event.dialOutcome, event.failureKind, event.contextState,
            event.disposition, event.cancellationReason, event.closeFailureKind, event.catalogIdentitySha256, event.templateIdentitySha256)
        requireData(strings.all { it.toByteArray(Charsets.UTF_8).size <= 512 && it.none(Char::isISOControl) && !it.contains("://") } &&
            event.host.none { it in "/@?#" }, "target.ordinary.text")
        if (target.kind == "domain") requireData(event.host.removeSuffix(".").equals(target.value, ignoreCase = true), "target.ordinary.target")
        else requireData((if (event.destinationIsFakeIp) event.originalIp else event.destinationIp) == target.value, "target.ordinary.target")
        val metadata = event.ordinaryObservation
        requireData(metadata.hasSource() && text(metadata.inboundId), "target.ordinary.metadata")
        requireData((event.ruleType.isEmpty() || event.ruleType.toByteArray(Charsets.UTF_8).size <= 128 && event.ruleType in nativeRuleTypes) &&
            (event.ruleProviderName.isEmpty() || event.ruleType == "RuleSet" && historicalName(event.ruleProviderName, 256)) &&
            (event.ruleProviderRevision.isEmpty() || event.ruleProviderName.isNotEmpty() && hash.matches(event.ruleProviderRevision)),
            "target.ordinary.rule_metadata")
        requireData(when (metadata.configurationSourceKind) {
            "", "unknown" -> metadata.configurationSourceName.isEmpty() && metadata.subscriptionUrlSha256.isEmpty()
            "file" -> metadata.subscriptionUrlSha256.isEmpty() &&
                (metadata.configurationSourceName.isEmpty() || fileLabel(metadata.configurationSourceName))
            "subscription" -> metadata.configurationSourceName.isEmpty() && hash.matches(metadata.subscriptionUrlSha256)
            else -> false
        }, "target.ordinary.configuration_source")
        val source = metadata.source
        requireData(source.profileId == profileID && hash.matches(source.profileContentSha256) && hash.matches(source.configurationRevision) &&
            source.hasPublication() && source.hasNetworkContext() && text(source.dnsContextId) && hash.matches(source.identitySha256) &&
            time(source.issuedAtUnixMs) && source.issuedAtUnixMs > 0 && time(source.validUntilUnixMs) && source.validUntilUnixMs > source.issuedAtUnixMs,
            "target.ordinary.source")
        val publication = source.publication
        requireData(text(publication.ownerEpoch, 128) && hash.matches(publication.artifactSha256) && publication.nativeEpoch != 0L &&
            hash.matches(publication.ruleRevision) && hash.matches(publication.proxyRevision) &&
            event.ownerEpoch == publication.ownerEpoch && event.nativeEpoch == publication.nativeEpoch &&
            event.ruleRevision == publication.ruleRevision && event.proxyRevision == publication.proxyRevision,
            "target.ordinary.publication")
        val network = source.networkContext
        requireData(network.androidNetworkGeneration != 0L && network.revision != 0L && network.dnsEpoch != 0L && network.routeEpoch != 0L &&
            (network.ipv4Available || network.ipv6Available) && network.transport in setOf(
                RuntimeNetworkTransport.RUNTIME_NETWORK_TRANSPORT_WIFI, RuntimeNetworkTransport.RUNTIME_NETWORK_TRANSPORT_ETHERNET,
                RuntimeNetworkTransport.RUNTIME_NETWORK_TRANSPORT_CELLULAR, RuntimeNetworkTransport.RUNTIME_NETWORK_TRANSPORT_OTHER),
            "target.ordinary.network")
        val observed = event.observedUnixNs / 1_000_000
        requireData(observed in source.issuedAtUnixMs until source.validUntilUnixMs && observed <= capturedAt &&
            time(metadata.diagnosticUntilUnixMs) && metadata.diagnosticUntilUnixMs == observed + 300_000 &&
            metadata.diagnosticUntilUnixMs > capturedAt, "target.ordinary.time")
        // Presence, including UID0/maxuint32, remains exactly as received. It
        // never identifies an application when the optional UID is absent.
        if (event.transport == "tcp") requireData(!metadata.matchedDatagram && metadata.peerIp.isEmpty() && metadata.peerPort == 0,
            "target.ordinary.tcp")
        else if (!metadata.matchedDatagram) requireData(metadata.peerIp.isEmpty() && metadata.peerPort == 0 &&
            metadata.sentBytes == 0L && metadata.receivedBytes == 0L && event.disposition != "bidirectional_datagram" &&
            event.dialOutcome != "returned_connection", "target.ordinary.udp_unknown")
        else {
            val peer = numericAddress(metadata.peerIp)
            requireData(peer != null && peer.any { it != 0 } &&
                (if (peer.size == 4) peer[0] !in 224..239 else peer[0] != 255) &&
                canonicalAddress(metadata.peerIp, peer) == metadata.peerIp && metadata.peerPort == target.port &&
                metadata.peerPort in 1..65535 && metadata.sentBytes != 0L && metadata.receivedBytes != 0L &&
                event.disposition == "bidirectional_datagram" && event.dialOutcome != "returned_connection" &&
                (target.kind == "domain" || target.value == metadata.peerIp) &&
                (target.family == "any" || (target.family == "ipv6") == (':' in metadata.peerIp)), "target.ordinary.peer")
        }
    }
    private fun identity(value: RuntimeTargetIdentity) {
        requireData(value.kind in setOf("domain", "ipv4", "ipv6") && value.value.isNotBlank() &&
            value.value.length <= 253 && value.port in 1..65535 && value.protocol in setOf("tcp", "udp") &&
            value.family in setOf("any", "ipv4", "ipv6"), "target.identity")
    }
    fun request(request: ExecuteRequest) {
        when (request.operationCase) {
            ExecuteRequest.OperationCase.READ_RUNTIME_TARGET_EVIDENCE -> {
                val read = request.readRuntimeTargetEvidence
                when (read.selectorCase) {
                    ReadRuntimeTargetEvidenceRequest.SelectorCase.FIRST_PAGE -> {
                        val first = read.firstPage
                        requireData(first.profileId.isNotBlank(), "target.profile_id")
                        if (first.hasTarget()) identity(first.target)
                        if (first.hasAddress()) requireData(
                            !first.hasTarget() && first.address.validSelector(), "target.address",
                        )
                        requireData(first.pageSize in 0..(if (first.hasTarget()) 2 else 8), "target.page_size")
                        if (first.hasMinimumStateVersion()) AndroidCoreStateVersion.fromProto(first.minimumStateVersion, "target.minimum_state_version")
                    }
                    ReadRuntimeTargetEvidenceRequest.SelectorCase.PAGE_TOKEN ->
                        requireData(read.pageToken.isNotBlank() && read.pageToken.length <= 256, "target.page_token")
                    else -> requireData(false, "target.selector")
                }
            }
            ExecuteRequest.OperationCase.CLEAR_RUNTIME_TARGET_EVIDENCE -> {
                val clear = request.clearRuntimeTargetEvidence
                requireData(text(clear.profileId) && hash.matches(clear.expectedConfigurationRevision) && clear.hasTarget(), "target.clear_cas")
                if (clear.observationOnly) {
                    requireData(hash.matches(clear.expectedObservationSourceSha256) && clear.hasExpectedStateVersion() &&
                        clear.expectedScopeIdentitySha256.isEmpty() && clear.expectedScopeEpoch == 0L && clear.expectedTargetEpoch == 0L,
                        "target.clear_ordinary_cas")
                    AndroidCoreStateVersion.fromProto(clear.expectedStateVersion, "target.clear_state")
                } else requireData(hash.matches(clear.expectedScopeIdentitySha256) && clear.expectedScopeEpoch > 0 && clear.expectedTargetEpoch > 0 &&
                    clear.expectedObservationSourceSha256.isEmpty() && !clear.hasExpectedStateVersion(), "target.clear_learning_cas")
                identity(clear.target)
            }
            else -> Unit
        }
    }
    fun result(request: ExecuteRequest, response: ExecuteResponse) {
        when (request.operationCase) {
            ExecuteRequest.OperationCase.READ_RUNTIME_TARGET_EVIDENCE -> {
                val page = response.readRuntimeTargetEvidence
                requireData(page.hasSourceStateVersion() && page.profileId.isNotBlank() && hash.matches(page.configurationRevision), "target.source")
                AndroidCoreStateVersion.fromProto(page.sourceStateVersion, "target.source_state_version")
                requireData(page.scopeStatus in statuses && page.currentNetworkVerified == (page.scopeStatus == "current"), "target.scope_status")
                requireData(if (page.observationOnly) page.scopeStatus == "native_observation" && !page.hasScope() && !page.currentNetworkVerified &&
                    page.itemsList.all { it.observationOnly } else page.scopeStatus != "native_observation", "target.ordinary_page")
                if (page.observationOnly || page.itemsList.any { it.observationOnly })
                    requireData(response.serializedSize <= 60 * 1024 && time(page.snapshotUnixMs), "target.ordinary_bound")
                requireData(page.snapshotId.startsWith("rts1_") && page.snapshotUnixMs > 0 && page.offset >= 0 &&
                    page.totalRetainedItems in 0..4096 && page.itemsCount <= (if (page.hasSelectedTarget()) 2 else 8) &&
                    page.offset.toLong() + page.itemsCount <= page.totalRetainedItems &&
                    page.complete == page.nextPageToken.isEmpty() &&
                    page.complete == (page.offset.toLong() + page.itemsCount == page.totalRetainedItems.toLong()), "target.pagination")
                requireData(page.hasRetention() && page.retention.retainedScopeOnly, "target.retention")
                if (page.hasScope()) requireData(page.scope.profileId == page.profileId && hash.matches(page.scope.identitySha256) &&
                    page.scope.epoch > 0 && hash.matches(page.scope.configurationRevision), "target.scope")
                if (page.hasSelectedTarget()) identity(page.selectedTarget)
                if (page.hasSelectedAddress()) requireData(
                    !page.hasSelectedTarget() && page.selectedAddress.validSelector(), "target.selected_address",
                )
                val read = request.readRuntimeTargetEvidence
                if (read.hasFirstPage()) {
                    val first = read.firstPage
                    requireData(page.profileId == first.profileId && page.offset == 0 &&
                        page.hasSelectedTarget() == first.hasTarget() && (!first.hasTarget() || page.selectedTarget == first.target) &&
                        page.hasSelectedAddress() == first.hasAddress() &&
                        (!first.hasAddress() || page.selectedAddress == first.address), "target.first_page")
                    if (first.hasMinimumStateVersion()) requireData(
                        AndroidCoreStateVersion.fromProto(page.sourceStateVersion, "target.source").covers(
                            AndroidCoreStateVersion.fromProto(first.minimumStateVersion, "target.minimum")), "target.minimum")
                }
                page.itemsList.forEach { item ->
                    requireData(item.hasTarget() && (if (item.observationOnly) item.target.epoch == 0L else item.target.epoch > 0), "target.item")
                    identity(item.target.target)
                    if (page.hasSelectedAddress()) requireData(
                        page.selectedAddress.matches(item.target.target), "target.address_item",
                    )
                    if (item.observationOnly) {
                        requireData(hash.matches(item.observationSourceSha256) && !item.hasTransfer() &&
                            item.target.issuedAtUnixMs == 0L && item.target.lastUsedUnixMs == 0L && item.target.retainedRecordCount == 0 &&
                            !item.target.hasRecentResult() && item.target.retainedEventCount in 1..256 &&
                            (if (page.hasSelectedTarget()) item.hasDetail() else !item.hasDetail()) &&
                            (!page.hasSelectedTarget() || item.target.target == page.selectedTarget), "target.ordinary_item")
                        if (item.hasDetail()) {
                            val detail = item.detail
                            requireData(detail.hasRawEvent() && !detail.hasPath() && detail.level.isEmpty() && detail.verificationId.isEmpty() &&
                                !detail.hasSummary() && !detail.hasObservation() && detail.discardedThroughUnixMs == 0L,
                                "target.ordinary_detail")
                            ordinaryEvent(detail.rawEvent, item.target.target, page.profileId, page.snapshotUnixMs)
                        }
                        return@forEach
                    }
                    requireData(item.observationSourceSha256.isEmpty() &&
                        (!item.hasDetail() || !item.detail.hasRawEvent() || !item.detail.rawEvent.hasOrdinaryObservation()), "target.learning_item")
                    requireData((if (page.hasSelectedTarget()) item.hasDetail() xor item.hasTransfer()
                        else !item.hasDetail() && !item.hasTransfer()) &&
                        (!page.hasSelectedTarget() || item.target.target == page.selectedTarget), "target.detail")
                    if (item.hasDetail() && item.detail.hasObservation() && item.detail.hasRawEvent()) {
                        requireData(item.detail.observation.attemptId == item.detail.rawEvent.attemptId, "target.raw_event")
                    }
                }
            }
            ExecuteRequest.OperationCase.CLEAR_RUNTIME_TARGET_EVIDENCE -> {
                val command = request.clearRuntimeTargetEvidence
                val clear = response.clearRuntimeTargetEvidence
                val result = clear.result
                requireData(clear.profileId == command.profileId && clear.hasMutation() && clear.hasResult() &&
                    result.configurationRevision == command.expectedConfigurationRevision && result.target == command.target, "target.clear_result")
                if (command.observationOnly) {
                    this.request(request)
                    requireData(result.observationOnly && hash.matches(result.observationSourceSha256) &&
                        result.scopeIdentitySha256.isEmpty() && result.scopeEpoch == 0L && result.previousTargetEpoch == 0L && result.targetEpoch == 0L &&
                        !result.appliesToNewConnections && clear.mutation.state == MutationState.MUTATION_STATE_COMMITTED && clear.mutation.hasStateVersion(),
                        "target.clear_ordinary_result")
                    requireData(AndroidCoreStateVersion.fromProto(clear.mutation.stateVersion, "target.clear_committed_state").covers(
                        AndroidCoreStateVersion.fromProto(command.expectedStateVersion, "target.clear_expected_state")), "target.clear_ordinary_state")
                } else requireData(!result.observationOnly && result.observationSourceSha256.isEmpty() &&
                    result.scopeIdentitySha256 == command.expectedScopeIdentitySha256 && result.scopeEpoch == command.expectedScopeEpoch &&
                    result.previousTargetEpoch == command.expectedTargetEpoch &&
                    result.targetEpoch > result.previousTargetEpoch && result.appliesToNewConnections, "target.clear_result")
            }
            else -> Unit
        }
    }
}
