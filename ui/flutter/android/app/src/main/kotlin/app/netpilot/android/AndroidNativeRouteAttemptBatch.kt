package app.netpilot.android

import app.netpilot.contract.v1.RuntimeTargetEvent
import io.nekohasekai.mihomo.Mihomo

private val nativeUnsignedIntegerPattern = Regex("0|[1-9][0-9]*")
private val routeAttemptEpochPattern = Regex("[0-9a-f]{32}")

internal interface AndroidNativeRouteAttemptPort {
    fun hasPending(): Boolean = true
    fun read(limit: Int): String
    fun acknowledge(encoded: String): String
    fun status(): String
    /** Null preserves older test/legacy ports; production resolves private Go custody. */
    fun ordinaryPersist(bufferEpoch: String, batchToken: String, lastSequence: Long): String? = null
}

internal object AndroidNativeRouteAttempts : AndroidNativeRouteAttemptPort {
    override fun hasPending(): Boolean = Mihomo.hasPendingRouteAttemptObservations()
    override fun read(limit: Int): String = Mihomo.readRouteAttemptObservationsJSON(limit)
    override fun acknowledge(encoded: String): String = Mihomo.ackRouteAttemptObservationsJSON(encoded)
    override fun status(): String = Mihomo.routeAttemptObservationStatusJSON()
    override fun ordinaryPersist(bufferEpoch: String, batchToken: String, lastSequence: Long): String =
        Mihomo.persistOrdinaryRouteObservationsJSON(bufferEpoch, batchToken, lastSequence)
}

internal data class AndroidNativeRouteAttemptEntry(val sequence: Long, val event: RuntimeTargetEvent)
internal data class AndroidNativeRouteAttemptBatch(
    val epoch: String,
    val token: String,
    val firstSequence: Long,
    val lastSequence: Long,
    val entries: List<AndroidNativeRouteAttemptEntry>,
    val raw: String,
    val dropped: Map<String, Long>,
) {
    fun acknowledgement(): String =
        "{\"buffer_epoch\":\"$epoch\",\"batch_token\":\"$token\",\"last_sequence\":${java.lang.Long.toUnsignedString(lastSequence)}}"

    fun validateAcknowledgement(raw: String) {
        require(raw.length <= 1_024)
        val receipt = BoundedNativeJSON(raw).objectValue()
        receipt.keysExactly(setOf("buffer_epoch", "acknowledged_through", "replayed"))
        require(receipt.string("buffer_epoch") == epoch && receipt.uint64("acknowledged_through") == lastSequence)
        receipt.boolean("replayed")
    }

    companion object {
        fun decode(raw: String): AndroidNativeRouteAttemptBatch {
            require(raw.toByteArray(Charsets.UTF_8).size <= 256 * 1024)
            val value = BoundedNativeJSON(raw).objectValue()
            value.keysExactly(setOf("buffer_epoch", "batch_token", "first_sequence", "last_sequence", "entries", "status"), setOf("batch_token"))
            val epoch = value.string("buffer_epoch")
            require(routeAttemptEpochPattern.matches(epoch))
            val entries = value.array("entries", 128).map { item ->
                val entry = item.nativeObject()
                entry.keysExactly(setOf("sequence", "observation"))
                AndroidNativeRouteAttemptEntry(entry.uint64("sequence"), decodeEvent(entry.getValue("observation").nativeObject()))
            }
            val first = value.uint64("first_sequence")
            val last = value.uint64("last_sequence")
            val token = value.string("batch_token")
            if (entries.isEmpty()) {
                require(first == 0L && last == 0L && token.isEmpty())
            } else {
                require(first != 0L && entries.first().sequence == first && entries.last().sequence == last)
                require(entries.zipWithNext().all { (left, right) -> right.sequence == left.sequence + 1 && right.sequence != 0L })
                require(token == "$epoch:${java.lang.Long.toUnsignedString(first)}:${java.lang.Long.toUnsignedString(last)}")
            }
            val status = value.getValue("status").nativeObject()
            status.keysExactly(setOf("buffer_epoch", "capacity", "max_batch_bytes", "retained", "acknowledged_through", "last_sequence", "offered", "dropped", "pending_batch", "evidence_kind"))
            require(status.uint32("max_batch_bytes") == 256 * 1024)
            require(status.boolean("pending_batch") == entries.isNotEmpty())
            require(status.string("buffer_epoch") == epoch)
            require(status.string("evidence_kind") == "adapter_transport_facts_only")
            require(status.uint32("capacity") in 1..512 && status.uint32("retained") in entries.size..512)
            val dropped = status.getValue("dropped").nativeObject()
            dropped.keysExactly(setOf("capacity", "contended", "invalid", "sequence_exhausted"))
            return AndroidNativeRouteAttemptBatch(epoch, token, first, last, entries, raw, dropped.keys.associateWith(dropped::uint64))
        }

        fun decodeLiveLoss(raw: String, epoch: String): Map<String, Long> {
            require(raw.toByteArray(Charsets.UTF_8).size <= 16 * 1024)
            val status = BoundedNativeJSON(raw).objectValue()
            status.keysExactly(setOf("buffer_epoch", "capacity", "max_batch_bytes", "retained", "acknowledged_through", "last_sequence", "offered", "dropped", "pending_batch", "evidence_kind"))
            require(status.string("buffer_epoch") == epoch && status.string("evidence_kind") == "adapter_transport_facts_only")
            require(status.uint32("capacity") in 1..512 && status.uint32("max_batch_bytes") == 256 * 1024)
            require(status.uint32("retained") in 0..512)
            val dropped = status.getValue("dropped").nativeObject()
            dropped.keysExactly(setOf("capacity", "contended", "invalid", "sequence_exhausted"))
            return dropped.keys.associateWith(dropped::uint64)
        }

        private fun decodeEvent(value: Map<String, Any?>): RuntimeTargetEvent {
            value.keysExactly(EVENT_KEYS + CATALOG_EVENT_KEYS + TEMPORARY_EVENT_KEYS + PERSISTENT_EVENT_KEYS, EVENT_OPTIONAL_KEYS)
            require(value.uint32("schema_version") == 1)
            require(value.string("attempt_id").toByteArray(Charsets.UTF_8).size in 1..64)
            require(value.string("stage") in setOf("started", "completed", "settled", "cancel_requested"))
            for (key in listOf("owner_epoch", "host_source", "host_confidence", "original_ip")) {
                require(value.string(key).toByteArray(Charsets.UTF_8).size <= 64)
            }
            val strings = value.values.filterIsInstance<String>() + value.strings("adapter_chain", 8)
            require(strings.all { it.toByteArray(Charsets.UTF_8).size <= 512 })
            require(strings.sumOf { it.toByteArray(Charsets.UTF_8).size } <= 8 * 1024 + 64)
            val builder = RuntimeTargetEvent.newBuilder()
            builder.setSchemaVersion(value.uint32("schema_version"))
            builder.setAttemptId(value.string("attempt_id"))
            builder.setStage(value.string("stage"))
            builder.setHost(value.string("host"))
            builder.setHostSource(value.string("host_source"))
            builder.setHostConfidence(value.string("host_confidence"))
            builder.setDnsValidUntilUnixMs(value.int64("dns_valid_until_unix_ms"))
            builder.setOriginalIp(value.string("original_ip"))
            builder.setDestinationIsFakeIp(value.boolean("destination_is_fake_ip"))
            builder.setDestinationIp(value.string("destination_ip"))
            builder.setDestinationPort(value.uint32("destination_port"))
            builder.setTransport(value.string("transport"))
            builder.setInboundType(value.string("inbound_type"))
            builder.setResolutionKind(value.string("resolution_kind"))
            builder.setResolutionMode(value.string("resolution_mode"))
            builder.setRuleFingerprint(value.string("rule_fingerprint"))
            builder.setOriginalAdapter(value.string("original_adapter"))
            builder.setPlanIdentity(value.string("plan_identity"))
            builder.setTransferTrialIdentitySha256(value.string("transfer_trial_identity_sha256"))
            builder.setPlanGeneration(value.uint64("plan_generation"))
            builder.setTargetScopeIdentity(value.string("target_scope_identity"))
            builder.setTargetScopeEpoch(value.uint64("target_scope_epoch"))
            builder.setTargetEpoch(value.uint64("target_epoch"))
            builder.setCandidateAdapter(value.string("candidate_adapter"))
            builder.setActualAdapter(value.string("actual_adapter"))
            value.strings("adapter_chain", 8).forEach(builder::addAdapterChain)
            builder.setStartedUnixNs(value.int64("started_unix_ns"))
            builder.setObservedUnixNs(value.int64("observed_unix_ns"))
            builder.setEndedUnixNs(value.int64("ended_unix_ns"))
            builder.setElapsedNs(value.int64("elapsed_ns"))
            builder.setDialOutcome(value.string("dial_outcome"))
            builder.setFailureKind(value.string("failure_kind"))
            builder.setContextState(value.string("context_state"))
            builder.setDisposition(value.string("disposition"))
            builder.setCancellationReason(value.string("cancellation_reason"))
            builder.setConnectionCloseRequested(value.boolean("connection_close_requested"))
            builder.setCloseFailureKind(value.string("close_failure_kind"))
            builder.setIdentityOmitted(value.boolean("identity_omitted"))
            builder.setOwnerEpoch(value.string("owner_epoch"))
            builder.setCatalogIdentitySha256(value.string("catalog_identity_sha256"))
            builder.setTemplateIdentitySha256(value.string("template_identity_sha256"))
            builder.setRuleSpace(value.string("rule_space"))
            builder.setRuleIndex(value.uint32("rule_index"))
            builder.setRuleIndexKnown(value.boolean("rule_index_known"))
            builder.setNativeEpoch(value.uint64("native_epoch"))
            builder.setRuleRevision(value.string("rule_revision"))
            builder.setProxyRevision(value.string("proxy_revision"))
            builder.setRouteSelectionKind(value.string("route_selection_kind"))
            builder.setTemporaryRecordId(value.string("temporary_record_id"))
            builder.setTemporaryRecordRevision(value.uint64("temporary_record_revision"))
            builder.setTemporaryExecutionIdentitySha256(value.string("temporary_execution_identity_sha256"))
            builder.setTemporaryRoutesEpoch(value.uint64("temporary_routes_epoch"))
            builder.setPersistentRecordId(value.string("persistent_record_id"))
            builder.setPersistentRecordRevision(value.uint64("persistent_record_revision"))
            builder.setPersistentExecutionIdentitySha256(value.string("persistent_execution_identity_sha256"))
            builder.setPersistentRoutesEpoch(value.uint64("persistent_routes_epoch"))
            return builder.build()
        }
        private val EVENT_KEYS = setOf("transfer_trial_identity_sha256", "schema_version", "attempt_id", "stage", "host", "host_source", "host_confidence", "dns_valid_until_unix_ms", "original_ip", "destination_is_fake_ip", "destination_ip", "destination_port", "transport", "inbound_type", "resolution_kind", "resolution_mode", "rule_fingerprint", "original_adapter", "plan_identity", "plan_generation", "target_scope_identity", "target_scope_epoch", "target_epoch", "candidate_adapter", "actual_adapter", "adapter_chain", "started_unix_ns", "observed_unix_ns", "ended_unix_ns", "elapsed_ns", "dial_outcome", "failure_kind", "context_state", "disposition", "cancellation_reason", "connection_close_requested", "close_failure_kind", "identity_omitted", "owner_epoch")
        private val CATALOG_EVENT_KEYS = setOf("catalog_identity_sha256", "template_identity_sha256", "rule_space", "rule_index", "rule_index_known", "native_epoch", "rule_revision", "proxy_revision")
        private val PERSISTENT_EVENT_KEYS = setOf("persistent_record_id", "persistent_record_revision", "persistent_execution_identity_sha256", "persistent_routes_epoch")
        private val TEMPORARY_EVENT_KEYS = setOf("route_selection_kind", "temporary_record_id", "temporary_record_revision", "temporary_execution_identity_sha256", "temporary_routes_epoch")
        private val EVENT_OPTIONAL_KEYS = EVENT_KEYS + CATALOG_EVENT_KEYS + TEMPORARY_EVENT_KEYS + PERSISTENT_EVENT_KEYS - setOf("schema_version", "attempt_id", "stage", "destination_port", "transport", "inbound_type", "plan_generation", "target_scope_epoch", "target_epoch", "candidate_adapter", "started_unix_ns", "observed_unix_ns", "dial_outcome")
    }
}

/** Small strict reader retains integer tokens, including all uint64 bits. No Double coercion. */
internal class BoundedNativeJSON(private val text: String, private val maxStringLength: Int = 8_192) {
    private var cursor = 0
    private var values = 0
    fun objectValue(): Map<String, Any?> {
        val value = read(0).nativeObject()
        whitespace()
        require(cursor == text.length)
        return value
    }
    private fun read(depth: Int): Any? {
        require(depth <= 10 && ++values <= 16_384)
        whitespace()
        require(cursor < text.length)
        return when (text[cursor]) {
            '{' -> {
                cursor++
                val result = linkedMapOf<String, Any?>()
                whitespace()
                if (take('}')) result else {
                    do {
                        whitespace()
                        val key = stringToken()
                        require(!result.containsKey(key)) { "duplicate native JSON field" }
                        whitespace(); require(take(':'))
                        result[key] = read(depth + 1)
                        whitespace()
                    } while (take(','))
                    require(take('}')); result
                }
            }
            '[' -> {
                cursor++
                val result = mutableListOf<Any?>()
                whitespace()
                if (take(']')) result else {
                    do { require(result.size < 512); result += read(depth + 1); whitespace() } while (take(','))
                    require(take(']')); result
                }
            }
            '"' -> stringToken()
            't' -> { literal("true"); true }
            'f' -> { literal("false"); false }
            'n' -> { literal("null"); null }
            else -> {
                val start = cursor
                take('-')
                require(cursor < text.length && text[cursor] in '0'..'9')
                if (take('0')) Unit else while (cursor < text.length && text[cursor] in '0'..'9') cursor++
                require(cursor - start <= 21)
                NativeJSONInteger(text.substring(start, cursor))
            }
        }
    }
    private fun stringToken(): String {
        require(take('"'))
        val value = StringBuilder()
        while (cursor < text.length) {
            val char = text[cursor++]
            if (char == '"') return value.toString()
            require(char >= ' ')
            if (char != '\\') value.append(char) else {
                require(cursor < text.length)
                when (val escape = text[cursor++]) {
                    '"', '\\', '/' -> value.append(escape)
                    'b' -> value.append('\b')
                    'f' -> value.append('\u000C')
                    'n' -> value.append('\n')
                    'r' -> value.append('\r')
                    't' -> value.append('\t')
                    'u' -> { require(cursor + 4 <= text.length); value.append(text.substring(cursor, cursor + 4).toInt(16).toChar()); cursor += 4 }
                    else -> error("invalid native JSON escape")
                }
            }
            require(value.length <= maxStringLength)
        }
        error("unterminated native JSON string")
    }
    private fun whitespace() { while (cursor < text.length && text[cursor] in " \n\r\t") cursor++ }
    private fun take(char: Char): Boolean = (cursor < text.length && text[cursor] == char).also { if (it) cursor++ }
    private fun literal(value: String) { require(text.startsWith(value, cursor)); cursor += value.length }
}
internal data class NativeJSONInteger(val token: String)
@Suppress("UNCHECKED_CAST")
internal fun Any?.nativeObject(): Map<String, Any?> = this as? Map<String, Any?> ?: error("native JSON object required")
internal fun Map<String, Any?>.keysExactly(expected: Set<String>, optional: Set<String> = emptySet()) {
    require(keys.containsAll(expected - optional) && expected.containsAll(keys)) { "native JSON shape differs" }
}
internal fun Map<String, Any?>.string(key: String): String = if (!containsKey(key)) "" else getValue(key) as? String ?: error("native string required")
internal fun Map<String, Any?>.boolean(key: String): Boolean = if (!containsKey(key)) false else getValue(key) as? Boolean ?: error("native bool required")
internal fun Map<String, Any?>.int64(key: String): Long = if (!containsKey(key)) 0L else (getValue(key) as? NativeJSONInteger ?: error("native integer required")).token.toLong()
internal fun Map<String, Any?>.uint64(key: String): Long {
    if (!containsKey(key)) return 0L
    val token = (getValue(key) as? NativeJSONInteger ?: error("native integer required")).token
    require(nativeUnsignedIntegerPattern.matches(token))
    return java.lang.Long.parseUnsignedLong(token)
}
internal fun Map<String, Any?>.uint32(key: String): Int {
    val value = uint64(key)
    require(java.lang.Long.compareUnsigned(value, 0xffff_ffffL) <= 0)
    return value.toInt()
}
internal fun Map<String, Any?>.array(key: String, max: Int): List<*> = (getValue(key) as? List<*> ?: error("native array required")).also { require(it.size <= max) }
internal fun Map<String, Any?>.strings(key: String, max: Int): List<String> =
    if (!containsKey(key)) emptyList() else array(key, max).map { it as? String ?: error("native string array required") }
