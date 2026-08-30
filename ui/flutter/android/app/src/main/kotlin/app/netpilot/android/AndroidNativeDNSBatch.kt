package app.netpilot.android

import app.netpilot.contract.v1.RuntimeDNSEvent
import io.nekohasekai.mihomo.Mihomo

internal interface AndroidNativeDNSPort {
    fun hasPending(): Boolean = true
    fun read(limit: Int): String
    fun acknowledge(encoded: String): String
    fun status(): String
}

internal object AndroidNativeDNSObservations : AndroidNativeDNSPort {
    override fun hasPending(): Boolean = Mihomo.hasPendingDNSObservations()
    override fun read(limit: Int): String = Mihomo.readDNSObservationsJSON(limit)
    override fun acknowledge(encoded: String): String = Mihomo.ackDNSObservationsJSON(encoded)
    override fun status(): String = Mihomo.dnsObservationStatusJSON()
}

internal data class AndroidNativeDNSEntry(val sequence: Long, val event: RuntimeDNSEvent)
internal data class AndroidNativeDNSBatch(
    val epoch: String,
    val token: String,
    val firstSequence: Long,
    val lastSequence: Long,
    val entries: List<AndroidNativeDNSEntry>,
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
        fun decode(raw: String): AndroidNativeDNSBatch {
            require(raw.toByteArray(Charsets.UTF_8).size <= 256 * 1024)
            val value = BoundedNativeJSON(raw).objectValue()
            value.keysExactly(setOf("buffer_epoch", "batch_token", "first_sequence", "last_sequence", "entries", "status"), setOf("batch_token"))
            val epoch = value.string("buffer_epoch")
            require(Regex("[0-9a-f]{32}").matches(epoch))
            val entries = value.array("entries", 128).map { item ->
                val entry = item.nativeObject()
                entry.keysExactly(setOf("sequence", "observation"))
                AndroidNativeDNSEntry(entry.uint64("sequence"), decodeEvent(entry.getValue("observation").nativeObject()))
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
            require(status.string("evidence_kind") == "native_dns_and_pre_match_facts_only")
            require(status.uint32("capacity") in 1..512 && status.uint32("retained") in entries.size..512)
            val dropped = status.getValue("dropped").nativeObject()
            dropped.keysExactly(setOf("capacity", "contended", "invalid", "sequence_exhausted"))
            return AndroidNativeDNSBatch(epoch, token, first, last, entries, raw, dropped.keys.associateWith(dropped::uint64))
        }

        fun decodeLiveLoss(raw: String, epoch: String): Map<String, Long> {
            require(raw.toByteArray(Charsets.UTF_8).size <= 16 * 1024)
            val status = BoundedNativeJSON(raw).objectValue()
            status.keysExactly(setOf("buffer_epoch", "capacity", "max_batch_bytes", "retained", "acknowledged_through", "last_sequence", "offered", "dropped", "pending_batch", "evidence_kind"))
            require(status.string("buffer_epoch") == epoch && status.string("evidence_kind") == "native_dns_and_pre_match_facts_only")
            require(status.uint32("capacity") in 1..512 && status.uint32("max_batch_bytes") == 256 * 1024)
            require(status.uint32("retained") in 0..512)
            val dropped = status.getValue("dropped").nativeObject()
            dropped.keysExactly(setOf("capacity", "contended", "invalid", "sequence_exhausted"))
            return dropped.keys.associateWith(dropped::uint64)
        }

        private fun decodeEvent(value: Map<String, Any?>): RuntimeDNSEvent {
            value.keysExactly(EVENT_KEYS, EVENT_OPTIONAL_KEYS)
            require(value.uint32("schema_version") == 1)
            require(value.string("operation_id").length in 1..64)
            require(value.string("stage") in setOf("started", "completed"))
            require(value.values.filterIsInstance<String>().all { it.toByteArray(Charsets.UTF_8).size <= 512 && !it.contains("://") && it.none(Char::isISOControl) })
            val sourceFields = value.filterKeys { it in AndroidDNSCaptureSource.keys }
            val source = AndroidDNSCaptureSource.decode(sourceFields)
            val builder = RuntimeDNSEvent.newBuilder()
            if (source != null) builder.setSource(source.toProto())
            builder.setHost(value.string("host"))
            builder.setHostSource(value.string("host_source"))
            builder.setHostConfidence(value.string("host_confidence"))
            builder.setDnsValidUntilUnixMs(value.int64("dns_valid_until_unix_ms"))
            builder.setOriginalIp(value.string("original_ip"))
            builder.setDestinationIp(value.string("destination_ip"))
            builder.setDestinationIsFakeIp(value.boolean("destination_is_fake_ip"))
            require(value.uint32("destination_port") in 0..65535)
            builder.setDestinationPort(value.uint32("destination_port"))
            builder.setTransport(value.string("transport"))
            builder.setRecoveryId(value.string("recovery_id"))
            builder.setRecoveryTriggerOperationId(value.string("recovery_trigger_operation_id"))
            builder.setRecoveryCandidateId(value.string("recovery_candidate_id"))
            builder.setSchemaVersion(value.uint32("schema_version"))
            builder.setOperationId(value.string("operation_id"))
            builder.setParentOperationId(value.string("parent_operation_id"))
            builder.setCorrelationKind(value.string("correlation_kind"))
            builder.setCorrelationKey(value.string("correlation_key"))
            builder.setStage(value.string("stage"))
            builder.setPhase(value.string("phase"))
            require(value.uint32("query_type") in 0..65535)
            builder.setQueryType(value.uint32("query_type"))
            require(value.uint32("query_class") in 0..65535)
            builder.setQueryClass(value.uint32("query_class"))
            builder.setResolverKind(value.string("resolver_kind"))
            builder.setCacheState(value.string("cache_state"))
            builder.setCacheValidUntilUnixMs(value.int64("cache_valid_until_unix_ms"))
            builder.setStartedUnixNs(value.int64("started_unix_ns"))
            builder.setObservedUnixNs(value.int64("observed_unix_ns"))
            builder.setEndedUnixNs(value.int64("ended_unix_ns"))
            builder.setElapsedNs(value.int64("elapsed_ns"))
            builder.setOutcome(value.string("outcome"))
            builder.setFailureKind(value.string("failure_kind"))
            builder.setContextState(value.string("context_state"))
            require(value.int64("response_code") in -1..4095)
            builder.setResponseCode(value.int64("response_code").toInt())
            require(value.int64("answer_count") in 0..65535)
            builder.setAnswerCount(value.int64("answer_count").toInt())
            builder.addAllAddresses(value.strings("addresses", 16))
            builder.setAddressesOmitted(value.boolean("addresses_omitted"))
            builder.setResponseTtlKnown(value.boolean("response_ttl_known"))
            builder.setResponseMinTtlSeconds(value.uint32("response_min_ttl_seconds"))
            builder.setIdentityOmitted(value.boolean("identity_omitted"))
            return builder.build()
        }
        private val EVENT_KEYS = setOf("host", "host_source", "host_confidence", "dns_valid_until_unix_ms", "original_ip", "destination_ip", "destination_is_fake_ip", "destination_port", "transport", "recovery_id", "recovery_trigger_operation_id", "recovery_candidate_id", "schema_version", "operation_id", "parent_operation_id", "correlation_kind", "correlation_key", "stage", "phase", "query_type", "query_class", "resolver_kind", "cache_state", "cache_valid_until_unix_ms", "started_unix_ns", "observed_unix_ns", "ended_unix_ns", "elapsed_ns", "outcome", "failure_kind", "context_state", "response_code", "answer_count", "addresses", "addresses_omitted", "response_ttl_known", "response_min_ttl_seconds", "identity_omitted", "capture_id", "owner_epoch", "artifact_sha256", "android_network_generation", "network_generation", "dns_epoch", "network_context_id", "dns_context_id")
        private val EVENT_OPTIONAL_KEYS = setOf("host", "host_source", "host_confidence", "dns_valid_until_unix_ms", "original_ip", "destination_ip", "destination_is_fake_ip", "destination_port", "transport", "recovery_id", "recovery_trigger_operation_id", "recovery_candidate_id", "parent_operation_id", "correlation_kind", "correlation_key", "query_type", "query_class", "resolver_kind", "cache_state", "cache_valid_until_unix_ms", "ended_unix_ns", "elapsed_ns", "failure_kind", "context_state", "addresses", "addresses_omitted", "identity_omitted", "capture_id", "owner_epoch", "artifact_sha256", "android_network_generation", "network_generation", "dns_epoch", "network_context_id", "dns_context_id")
    }
}
