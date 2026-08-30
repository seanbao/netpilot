package app.netpilot.android

import app.netpilot.contract.v1.*
import io.nekohasekai.mihomo.Mihomo
import java.net.URI

internal interface AndroidNativeTargetVerificationPort {
    fun begin(encoded: String): String
    fun query(encoded: String): String
    fun cancel(encoded: String): String
}
internal object AndroidNativeTargetVerification : AndroidNativeTargetVerificationPort {
    override fun begin(encoded: String) = Mihomo.beginTargetVerificationJSON(encoded)
    override fun query(encoded: String) = Mihomo.targetVerificationStatusJSON(encoded)
    override fun cancel(encoded: String) = Mihomo.cancelTargetVerificationJSON(encoded)
}
internal data class AndroidTargetVerificationContextRead(
    val context: RuntimeTargetVerificationContext? = null,
    val reasonCode: String,
)
internal fun interface AndroidControlV1TargetVerificationOperations {
    fun execute(request: VerifyRuntimeTargetRequest): VerifyRuntimeTargetResponse
}

/** Native owns admission, immutable dedupe, cleanup and process-wide budgets.
 * Begin only admits a native asynchronous job; this Host never schedules a
 * second worker or retries an uncertain invocation. Exact-ticket query remains
 * read-only after configuration changes, and cancel can precede native Begin.
 */
internal class AndroidTargetVerificationBroker(
    private val native: AndroidNativeTargetVerificationPort,
    private val context: (String) -> AndroidTargetVerificationContextRead = { AndroidTargetVerificationContextRead(reasonCode = "context_unsupported") },
) : AndroidControlV1TargetVerificationOperations {
    override fun execute(request: VerifyRuntimeTargetRequest): VerifyRuntimeTargetResponse {
        if (request.hasContext()) {
            if (request.serializedSize > 8192 || !Regex("[A-Za-z0-9._:-]{1,64}").matches(request.context.profileId)) {
                throw AndroidControlV1OperationException(ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
                    ErrorOrigin.ERROR_ORIGIN_TRANSPORT, "Target verification profile is invalid")
            }
            val read = runCatching { context(request.context.profileId) }.getOrElse { AndroidTargetVerificationContextRead(reasonCode = "context_read_uncertain") }
            return VerifyRuntimeTargetResponse.newBuilder().setProfileId(request.context.profileId)
                .setManualScope(AndroidTargetVerificationCodec.manualScope)
                .setDisposition(if (read.context == null) "unavailable" else "ready")
                .setReasonCode(read.reasonCode)
                .apply { if (read.context != null) setContext(read.context) }.build().also { AndroidTargetVerificationCodec.validateResponse(request, it) }
        }
        val ticket = try {
            AndroidTargetVerificationCodec.validateRequest(request)
            when (request.actionCase) {
                VerifyRuntimeTargetRequest.ActionCase.BEGIN -> request.begin.ticket
                VerifyRuntimeTargetRequest.ActionCase.QUERY -> request.query
                VerifyRuntimeTargetRequest.ActionCase.CANCEL -> request.cancel
                else -> error("Missing action")
            }
        } catch (_: Exception) {
            throw AndroidControlV1OperationException(ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
                ErrorOrigin.ERROR_ORIGIN_TRANSPORT, "Target verification request is invalid")
        }
        return try {
            val encoded = when (request.actionCase) {
                VerifyRuntimeTargetRequest.ActionCase.BEGIN -> native.begin(AndroidTargetVerificationCodec.beginJSON(request.begin))
                VerifyRuntimeTargetRequest.ActionCase.QUERY -> native.query(AndroidTargetVerificationCodec.ticketJSON(ticket))
                VerifyRuntimeTargetRequest.ActionCase.CANCEL -> native.cancel(AndroidTargetVerificationCodec.ticketJSON(ticket))
                else -> error("Missing action")
            }
            AndroidTargetVerificationCodec.decode(request, encoded)
        } catch (_: Throwable) {
            // A native/transport exception does not prove that the job failed
            // or that cancellation cleaned up. Keep the exact query identity.
            VerifyRuntimeTargetResponse.newBuilder().setTicket(ticket)
                .setDisposition("unknown").setReasonCode("native_receipt_uncertain")
                .setManualScope(AndroidTargetVerificationCodec.manualScope).apply {
                    if (request.hasBegin()) { setProfileId(request.begin.profileId); setTarget(request.begin.target); setFixedDestinationIp(request.begin.fixedDestinationIp) }
                }.build()
        }
    }
}

internal object AndroidProductionTargetVerificationOperations : AndroidControlV1TargetVerificationOperations {
    private val broker = AndroidTargetVerificationBroker(AndroidNativeTargetVerification, ::currentContext)
    private fun currentContext(profileID: String): AndroidTargetVerificationContextRead {
        fun missing(reason: String) = AndroidTargetVerificationContextRead(reasonCode = reason)
        val owner = AndroidDNSMonitorCaptureAuthority.current() ?: return missing("runtime_owner_unavailable")
        val network = AndroidRoutingNetworkContextAuthority.snapshot() ?: return missing("network_context_unavailable")
        if (owner.provenance.profileID != profileID) return missing("profile_not_running")
        return AndroidDNSAppliedContextAuthority.withCurrent(network) { publication ->
            val before = AndroidDNSCaptureStatus.decode(AndroidNativeDNSCapture.status())
            val route = AndroidMihomoRoutePlanSnapshotInstaller().status()
            when {
                before.source == null -> missing("dns_capture_unavailable")
                before.source != owner.source || before.loadedArtifactSHA256 != owner.source.artifactSHA256 ||
                    before.systemDNSPublicationToken != publication || !owner.isCurrent() ||
                    AndroidDNSCaptureStatus.decode(AndroidNativeDNSCapture.status()) != before ||
                    AndroidMihomoRoutePlanSnapshotInstaller().status() != route -> missing("source_changed")
                !route.installed || route.validUntilUnixMS <= System.currentTimeMillis() -> AndroidTargetVerificationContextRead(
                    RuntimeTargetVerificationContext.newBuilder().setProfileId(profileID).setSource(owner.source.toProto())
                        .setValidUntilUnixMs(System.currentTimeMillis() + 30_000).build(), "native_source_observed")
                route.profileID != profileID || route.ownerEpoch != owner.source.ownerEpoch ||
                    route.androidNetworkGeneration != owner.source.androidNetworkGeneration || route.networkGeneration != owner.source.networkGeneration -> missing("source_changed")
                else -> AndroidTargetVerificationContextRead(RuntimeTargetVerificationContext.newBuilder()
                    .setProfileId(profileID).setSource(owner.source.toProto()).setRouteSnapshotSha256(route.contentSHA256)
                    .setRouteSnapshotGeneration(route.generation).setValidUntilUnixMs(route.validUntilUnixMS).build(), "context_observed")
            }
        } ?: missing("dns_publication_unavailable")
    }
    override fun execute(request: VerifyRuntimeTargetRequest) = broker.execute(request)
}

internal object AndroidTargetVerificationCodec {
    const val manualScope = "manual_target_no_app_identity"
    const val observedManualScope = "manual_target_observed_native_context"
    private val hash = Regex("sha256:[0-9a-f]{64}")
    private val rawHash = Regex("[0-9a-f]{64}")
    private val id = Regex("[A-Za-z0-9._:-]{1,64}")
    private val code = Regex("[a-z_]{1,64}")
    private val dispositions = setOf("running", "completed", "cancelled", "rejected", "not_found", "unknown")
    private val quicModes = setOf("quic_handshake", "http3")
    private fun text(value: String, max: Int) = value.isNotBlank() && value == value.trim() &&
        value.toByteArray(Charsets.UTF_8).size <= max && value.none { it == '\u0000' || it == '\r' || it == '\n' }
    private fun snapshotPair(hashValue: String, generation: Long) =
        hashValue.isEmpty() && generation == 0L || hash.matches(hashValue) && generation != 0L
    private fun scoped(begin: RuntimeTargetVerificationBegin) =
        begin.scopedCaptureReference.isNotEmpty() || begin.scopedSelectedCandidateReference.isNotEmpty()
    fun validateTicket(ticket: RuntimeTargetVerificationTicket) {
        require(id.matches(ticket.verificationId) && ticket.hasSource())
        ticket.source.toAndroid()
        require(snapshotPair(ticket.routeSnapshotSha256, ticket.routeSnapshotGeneration))
    }
    fun validateTarget(target: RuntimeTargetIdentity, protocol: String = "tcp") {
        require(target.kind in setOf("domain", "ipv4", "ipv6") && text(target.value, 253) && target.port in 1..65535 &&
            target.protocol == protocol && target.family in setOf("any", "ipv4", "ipv6"))
        // Pure syntax only. Native canonical TargetIdentity performs the final
        // IP/domain validation; Host does not resolve input during validation.
        require(!target.value.contains('/') && !target.value.contains('@') && !target.value.contains('?') && !target.value.contains('#'))
    }
    fun validateRequest(request: VerifyRuntimeTargetRequest) {
        require(request.serializedSize <= 8_192)
        when (request.actionCase) {
            VerifyRuntimeTargetRequest.ActionCase.BEGIN -> {
                val begin = request.begin
                require(begin.hasTicket() && begin.hasTarget() && id.matches(begin.profileId))
                val mode = if (begin.hasVerificationMode()) begin.verificationMode else null
                require(mode == null || mode in quicModes &&
                    begin.hasHttpContract() == (mode == "http3"))
                validateTicket(begin.ticket)
                validateTarget(begin.target, if (mode == null) "tcp" else "udp")
                validateFixedAddress(begin.fixedDestinationIp, begin.target)
                val isScoped = scoped(begin)
                if (isScoped) require(mode == null && text(begin.scopedCaptureReference, 256) && text(begin.scopedSelectedCandidateReference, 256) &&
                    begin.ticket.routeSnapshotSha256.isEmpty() && begin.ticket.routeSnapshotGeneration == 0L &&
                    begin.candidateTagsCount == 0 && !begin.useRulePaths && begin.fixedDestinationIp.isEmpty())
                else require(hash.matches(begin.ticket.routeSnapshotSha256) && begin.ticket.routeSnapshotGeneration != 0L)
                require((if (isScoped || begin.useRulePaths) begin.candidateTagsCount == 0 else begin.candidateTagsCount in 1..8) && begin.candidateTagsList.toSet().size == begin.candidateTagsCount &&
                    begin.candidateTagsList.all { text(it, 512) } && begin.timeoutMs in 100..15_000 && begin.deadlineUnixMs > 0)
                if (begin.hasHttpContract()) {
                    val http = begin.httpContract
                    val uri = URI(http.path)
                    require(http.path.startsWith('/') && !http.path.startsWith("//") && http.path.length <= 1024 &&
                        uri.path == http.path && uri.rawQuery == null && uri.rawFragment == null && uri.host == null &&
                        uri.userInfo == null && http.statusCode in 200..299 && http.bodyLimit in 0..65_536 && rawHash.matches(http.bodySha256))
                }
                require(beginJSON(begin).toByteArray(Charsets.UTF_8).size <= 8_192)
            }
            VerifyRuntimeTargetRequest.ActionCase.QUERY -> validateTicket(request.query)
            VerifyRuntimeTargetRequest.ActionCase.CANCEL -> validateTicket(request.cancel)
            else -> error("Missing action")
        }
    }
    private fun validateFixedAddress(address: String, target: RuntimeTargetIdentity) {
        if (address.isEmpty()) return
        // Numeric syntax only, with no resolver call. Native also enforces
        // canonical public space, address family and its current fake-IP pool.
        require(target.kind == "domain" && address.length <= 45 &&
            Regex("[0-9a-f:.]+").matches(address) && (':' in address || '.' in address))
    }
    fun ticketJSON(ticket: RuntimeTargetVerificationTicket): String =
        """{"verification_id":${goJSONString(ticket.verificationId)},"source":${ticket.source.toAndroid().json()},"route_snapshot_sha256":${goJSONString(ticket.routeSnapshotSha256)},"route_snapshot_generation":${java.lang.Long.toUnsignedString(ticket.routeSnapshotGeneration)}}"""
    fun targetJSON(target: RuntimeTargetIdentity): String =
        """{"kind":${goJSONString(target.kind)},"value":${goJSONString(target.value)},"port":${target.port},"protocol":${goJSONString(target.protocol)},"family":${goJSONString(target.family)}}"""
    fun beginJSON(begin: RuntimeTargetVerificationBegin): String {
        val selection = if (begin.useRulePaths) """, "use_rule_paths":true""" else ""
        val scopedRefs = if (!scoped(begin)) "" else """, "scoped_capture_reference":${goJSONString(begin.scopedCaptureReference)}, "scoped_selected_candidate_reference":${goJSONString(begin.scopedSelectedCandidateReference)}"""
        val fixed = if (begin.fixedDestinationIp.isEmpty()) "" else """, "fixed_destination_ip":${goJSONString(begin.fixedDestinationIp)}"""
        val http = if (!begin.hasHttpContract()) "" else begin.httpContract.let {
            """, "http_contract":{"id":"","path":${goJSONString(it.path)},"status_code":${it.statusCode},"body_sha256":${goJSONString(it.bodySha256)},"body_limit":${it.bodyLimit}}"""
        }
        val mode = if (begin.hasVerificationMode()) """, "verification_mode":${goJSONString(begin.verificationMode)}""" else ""
        return """{"ticket":${ticketJSON(begin.ticket)},"profile_id":${goJSONString(begin.profileId)},"target":${targetJSON(begin.target)},"candidate_tags":[${begin.candidateTagsList.joinToString(",") { goJSONString(it) }}],"timeout_ms":${begin.timeoutMs},"deadline_unix_ms":${begin.deadlineUnixMs}$http$fixed$selection$scopedRefs$mode}"""
    }
    fun httpContractID(begin: RuntimeTargetVerificationBegin): String {
        val h = begin.httpContract
        val json = """{"Target":${targetJSON(begin.target)},"Method":"GET","Contract":{"id":"","path":${goJSONString(h.path)},"status_code":${h.statusCode},"body_sha256":${goJSONString(h.bodySha256)},"body_limit":${h.bodyLimit}}}"""
        return java.security.MessageDigest.getInstance("SHA-256").digest(json.toByteArray(Charsets.UTF_8)).joinToString("") { "%02x".format(it) }
    }
    private fun target(fields: Map<String, Any?>): RuntimeTargetIdentity {
        fields.keysExactly(setOf("kind", "value", "port", "protocol", "family"))
        return RuntimeTargetIdentity.newBuilder().setKind(fields.string("kind")).setValue(fields.string("value"))
            .setPort(fields.uint32("port")).setProtocol(fields.string("protocol")).setFamily(fields.string("family")).build()
    }
    private fun ticket(fields: Map<String, Any?>): RuntimeTargetVerificationTicket {
        fields.keysExactly(setOf("verification_id", "source", "route_snapshot_sha256", "route_snapshot_generation"))
        val source = requireNotNull(AndroidDNSCaptureSource.decode(fields["source"].nativeObject()))
        return RuntimeTargetVerificationTicket.newBuilder().setVerificationId(fields.string("verification_id"))
            .setSource(source.toProto()).setRouteSnapshotSha256(fields.string("route_snapshot_sha256"))
            .setRouteSnapshotGeneration(fields.uint64("route_snapshot_generation")).build().also(::validateTicket)
    }
    fun decode(request: VerifyRuntimeTargetRequest, encoded: String): VerifyRuntimeTargetResponse {
        require(encoded.toByteArray(Charsets.UTF_8).size <= 60 * 1024)
        val f = BoundedNativeJSON(encoded).objectValue()
        val optional = setOf("fixed_destination_ip", "comparison_identity_sha256", "rule_explanation", "verification_mode")
        f.keysExactly(setOf("ticket", "profile_id", "target", "disposition", "reason_code", "started_unix_ns", "ended_unix_ns", "manual_scope", "rule_fingerprint", "original_adapter", "constraint_class", "plan_identity_sha256", "learning_scope_identity", "learning_scope_epoch", "target_epoch", "dns_exchanges", "native_calls_pending", "results") + optional, optional)
        val parsedTarget = target(f["target"].nativeObject())
        val out = VerifyRuntimeTargetResponse.newBuilder().setTicket(ticket(f["ticket"].nativeObject()))
            .setFixedDestinationIp(f.string("fixed_destination_ip"))
            .setComparisonIdentitySha256(f.string("comparison_identity_sha256"))
            .setProfileId(f.string("profile_id")).setDisposition(f.string("disposition")).setReasonCode(f.string("reason_code"))
            .setStartedUnixNs(f.int64("started_unix_ns")).setEndedUnixNs(f.int64("ended_unix_ns"))
            .setManualScope(f.string("manual_scope")).setRuleFingerprint(f.string("rule_fingerprint"))
            .setOriginalAdapter(f.string("original_adapter")).setConstraintClass(f.string("constraint_class"))
            .setPlanIdentitySha256(f.string("plan_identity_sha256")).setLearningScopeIdentity(f.string("learning_scope_identity"))
            .setLearningScopeEpoch(f.uint64("learning_scope_epoch")).setTargetEpoch(f.uint64("target_epoch"))
            .setDnsExchanges(f.uint32("dns_exchanges")).setNativeCallsPending(f.boolean("native_calls_pending"))
        if (parsedTarget != RuntimeTargetIdentity.getDefaultInstance()) out.target = parsedTarget
        if (f.containsKey("verification_mode")) out.verificationMode = f.string("verification_mode")
        if (f.containsKey("rule_explanation")) out.ruleExplanation = AndroidTargetRuleExplanationCodec.decode(f["rule_explanation"].nativeObject())
        f.array("results", 8).forEach { raw ->
            val r = raw.nativeObject()
            val rowOptional = setOf("certificate_sha256", "http_contract_id", "http_status", "body_bytes", "body_sha256", "negotiated_alpn", "quic_handshake_ms")
            r.keysExactly(setOf("path", "target", "layers", "context_valid", "elapsed_ms", "read_bytes", "written_bytes", "body_complete", "actual_adapter", "actual_chain") + rowOptional, rowOptional)
            val row = RuntimeTargetVerificationResult.newBuilder().setPath(r.string("path")).setTarget(target(r["target"].nativeObject()))
                .setContextValid(r.boolean("context_valid")).setElapsedMs(r.int64("elapsed_ms"))
                .setReadBytes(r.uint32("read_bytes")).setWrittenBytes(r.uint32("written_bytes"))
                .setCertificateSha256(r.string("certificate_sha256")).setHttpContractId(r.string("http_contract_id"))
                .setHttpStatus(r.uint32("http_status")).setBodyBytes(r.uint32("body_bytes")).setBodyComplete(r.boolean("body_complete"))
                .setBodySha256(r.string("body_sha256")).setActualAdapter(r.string("actual_adapter")).addAllActualChain(r.strings("actual_chain", 16))
            if (r.containsKey("negotiated_alpn")) row.negotiatedAlpn = r.string("negotiated_alpn")
            if (r.containsKey("quic_handshake_ms")) row.quicHandshakeMs = r.uint32("quic_handshake_ms")
            r.array("layers", 4).forEach { item ->
                val layer = item.nativeObject(); layer.keysExactly(setOf("name", "outcome", "failure"), setOf("failure"))
                row.addLayers(RuntimeTargetVerificationLayer.newBuilder().setName(layer.string("name")).setOutcome(layer.string("outcome")).setFailure(layer.string("failure")))
            }
            out.addResults(row)
        }
        return out.build().also { validateResponse(request, it) }
    }
    fun validateResponse(request: VerifyRuntimeTargetRequest, response: VerifyRuntimeTargetResponse) {
        require(response.serializedSize <= 60 * 1024)
        if (request.hasContext()) {
            require(response.profileId == request.context.profileId && response.manualScope == manualScope &&
                response.disposition in setOf("ready", "unavailable") && code.matches(response.reasonCode) && response.hasContext() == (response.disposition == "ready") &&
                !response.hasTicket() && !response.hasTarget() && response.resultsCount == 0 && !response.nativeCallsPending && response.fixedDestinationIp.isEmpty() && response.comparisonIdentitySha256.isEmpty() && !response.hasRuleExplanation() && !response.hasVerificationMode())
            if (response.hasContext()) {
                val read = response.context
                require(read.profileId == request.context.profileId && read.hasSource() &&
                    snapshotPair(read.routeSnapshotSha256, read.routeSnapshotGeneration) && read.validUntilUnixMs > 0)
                read.source.toAndroid()
            }
            return
        }
        val expected = if (request.hasBegin()) request.begin.ticket else if (request.hasQuery()) request.query else request.cancel
        val isScoped = expected.routeSnapshotSha256.isEmpty() && expected.routeSnapshotGeneration == 0L
        val beforeAdmission = response.disposition == "cancelled" && response.reasonCode == "cancelled_before_admission"
        val rejectedBeforeAdmission = response.disposition == "rejected" && response.startedUnixNs == 0L && response.endedUnixNs == 0L &&
            response.resultsCount == 0 && response.fixedDestinationIp.isEmpty() && response.comparisonIdentitySha256.isEmpty()
        val unadmitted = beforeAdmission || response.disposition in setOf("not_found", "unknown", "rejected") &&
            response.startedUnixNs == 0L && response.endedUnixNs == 0L && response.resultsCount == 0
        val mode = if (response.hasVerificationMode()) response.verificationMode else null
        val udp = response.hasTarget() && response.target.protocol == "udp"
        require(mode == null || mode in quicModes && udp && !isScoped && !unadmitted && response.startedUnixNs > 0 &&
            response.comparisonIdentitySha256.isEmpty() && !response.hasRuleExplanation())
        require(!udp || !isScoped && (mode != null || unadmitted))
        val expectedScope = if (isScoped && !beforeAdmission && !rejectedBeforeAdmission && response.disposition !in setOf("not_found", "unknown")) observedManualScope else manualScope
        require(response.ticket == expected && response.disposition in dispositions && code.matches(response.reasonCode) &&
            (response.manualScope == expectedScope || isScoped && response.disposition == "unknown" && response.manualScope == observedManualScope) &&
            response.dnsExchanges in 0..4 && response.resultsCount <= 8 &&
            response.startedUnixNs >= 0 && response.endedUnixNs >= 0)
        require(response.hasTarget() || response.disposition == "not_found" || beforeAdmission || response.disposition == "unknown")
        if (response.hasTarget()) validateTarget(response.target, if (udp) "udp" else "tcp")
        if (isScoped && response.hasTarget() && response.target.kind != "domain")
            require(response.fixedDestinationIp.isEmpty() || response.fixedDestinationIp == response.target.value)
        else validateFixedAddress(response.fixedDestinationIp, response.target)
        if (request.hasBegin() && !beforeAdmission && response.disposition != "not_found") {
            require(response.profileId == request.begin.profileId && response.target == request.begin.target &&
                (isScoped || response.fixedDestinationIp == request.begin.fixedDestinationIp))
        }
        if (request.hasBegin() && !unadmitted) require(mode == request.begin.verificationMode.takeIf { request.begin.hasVerificationMode() })
        require(!response.nativeCallsPending || response.disposition == "running" && response.reasonCode == "cleanup_pending")
        if (response.disposition == "running") require(response.endedUnixNs == 0L)
        if (response.disposition in setOf("completed", "cancelled")) require(response.startedUnixNs > 0 && response.endedUnixNs >= response.startedUnixNs)
        require(response.ruleFingerprint.length <= 256 && response.originalAdapter.length <= 512 && response.constraintClass.length <= 64)
        require(response.planIdentitySha256.isEmpty() || hash.matches(response.planIdentitySha256))
        require(response.comparisonIdentitySha256.isEmpty() || hash.matches(response.comparisonIdentitySha256) &&
            response.disposition == "completed" && response.reasonCode == "checks_finished" && !response.nativeCallsPending &&
            response.fixedDestinationIp.isNotEmpty() && response.dnsExchanges == 0 && response.resultsCount == 2)
        if (response.hasRuleExplanation()) AndroidTargetRuleExplanationCodec.validate(response)
        require(response.learningScopeIdentity.isEmpty() || hash.matches(response.learningScopeIdentity))
        require(response.resultsList.map { it.path }.toSet().size == response.resultsCount)
        if (request.hasBegin() && request.begin.useRulePaths) {
            require(response.resultsCount <= 2 && (response.resultsCount == 0 ||
                response.resultsList.first().path == response.originalAdapter && hash.matches(response.planIdentitySha256)))
        }
        if (isScoped) {
            require(response.resultsCount <= 2 && response.dnsExchanges == 0)
            if (request.hasBegin() && response.comparisonIdentitySha256.isNotEmpty())
                require(response.resultsList.any { it.path == request.begin.scopedSelectedCandidateReference })
        }
        response.resultsList.forEach { row ->
            require(response.hasTarget() && row.target == response.target && text(row.path, if (isScoped) 256 else 512) &&
                (if (isScoped) text(row.actualAdapter, 512) else row.actualAdapter == row.path) &&
                row.actualChainCount <= (if (isScoped) 8 else 16) && row.actualChainList.all { text(it, 512) } && row.elapsedMs >= 0 &&
                row.readBytes in 0..131_072 && row.writtenBytes in 0..32_768 && row.bodyBytes in 0..65_537 && row.layersCount in 1..4)
            if (request.hasBegin() && !isScoped && !request.begin.useRulePaths) require(row.path in request.begin.candidateTagsList)
            require(listOf(row.certificateSha256, row.httpContractId, row.bodySha256).all { it.isEmpty() || rawHash.matches(it) })
            if (mode != null) {
                validateQUICResult(request, row, mode)
                return@forEach
            }
            require(!row.hasNegotiatedAlpn() && !row.hasQuicHandshakeMs())
            val layers = row.layersList
            layers.forEach { layer ->
                require(layer.name in setOf("check", "adapter", "tls", "http") && layer.outcome in setOf("returned_connection", "verified", "unknown", "failed") &&
                    (layer.failure.isEmpty() || code.matches(layer.failure)))
                require(layer.outcome != "returned_connection" || layer.name == "adapter" && layer.failure.isEmpty())
                require(layer.outcome != "verified" || layer.name in setOf("tls", "http") && layer.failure.isEmpty())
            }
            val tls = layers.any { it.name == "tls" && it.outcome == "verified" }
            if (isScoped && layers.any { it.name == "adapter" && it.outcome == "returned_connection" })
                require(row.actualChainCount > 0 && row.actualChainList.last() == row.actualAdapter)
            if (tls) require(row.certificateSha256.isNotEmpty() && layers.any { it.name == "adapter" && it.outcome == "returned_connection" })
            val http = layers.any { it.name == "http" && it.outcome == "verified" }
            if (http) require(tls && row.bodyComplete && row.httpStatus in 200..299 && row.httpContractId.isNotEmpty() && row.bodySha256.isNotEmpty())
            if (request.hasBegin()) {
                require(request.begin.hasHttpContract() || row.httpContractId.isEmpty() && row.httpStatus == 0 && layers.none { it.name == "http" })
                if (row.httpContractId.isNotEmpty()) require(request.begin.hasHttpContract() && row.httpContractId == httpContractID(request.begin))
                if (http) require(row.httpStatus == request.begin.httpContract.statusCode && row.bodySha256 == request.begin.httpContract.bodySha256 && row.bodyBytes <= request.begin.httpContract.bodyLimit)
            }
        }
    }

    private fun validateQUICResult(request: VerifyRuntimeTargetRequest, row: RuntimeTargetVerificationResult, mode: String) {
        val order = if (mode == "http3") listOf("adapter", "quic_handshake", "http3") else listOf("adapter", "quic_handshake")
        val success = listOf("returned_packet_connection", "verified", "verified")
        val layers = row.layersList.takeWhile { it.name != "check" }
        require(layers.map { it.name } == order.take(layers.size))
        val trailing = row.layersList.drop(layers.size)
        require(trailing.size <= 1 && trailing.all { it.name == "check" && it.outcome == "unknown" && code.matches(it.failure) })
        layers.forEachIndexed { index, layer ->
            if (layer.outcome == success[index]) {
                require(layer.failure.isEmpty() && row.contextValid)
            } else {
                require(index == layers.lastIndex && layer.outcome in setOf("unknown", "failed") && code.matches(layer.failure))
                if (layer.failure == "udp_unsupported") require(index == 0 && layer.outcome == "failed")
            }
        }
        if (layers.firstOrNull()?.outcome != "returned_packet_connection") {
            require(row.actualChainCount == 0 && row.readBytes == 0 && row.writtenBytes == 0)
        }
        val verified = layers.getOrNull(1)?.outcome == "verified"
        require(row.hasNegotiatedAlpn() == verified && row.hasQuicHandshakeMs() == verified)
        if (verified) require(row.negotiatedAlpn == "h3" && row.quicHandshakeMs in 1..15_000 &&
            rawHash.matches(row.certificateSha256) && row.readBytes > 0 && row.writtenBytes > 0)
        else require(row.certificateSha256.isEmpty())
        val content = layers.getOrNull(2)
        if (content == null) {
            require(row.httpContractId.isEmpty() && row.httpStatus == 0 && row.bodyBytes == 0 && !row.bodyComplete && row.bodySha256.isEmpty())
            return
        }
        require(rawHash.matches(row.httpContractId) && row.httpStatus in 0..599)
        if (request.hasBegin()) require(row.httpContractId == httpContractID(request.begin))
        if (content.outcome == "verified") {
            require(row.bodyComplete && row.httpStatus in 200..299 && rawHash.matches(row.bodySha256) && row.bodyBytes <= 65_536)
            if (request.hasBegin()) require(row.httpStatus == request.begin.httpContract.statusCode &&
                row.bodySha256 == request.begin.httpContract.bodySha256 && row.bodyBytes <= request.begin.httpContract.bodyLimit)
        }
    }
}
