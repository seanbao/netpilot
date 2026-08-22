package app.netpilot.android

import app.netpilot.contract.v1.ExecuteRequest
import app.netpilot.contract.v1.RequestEnvelope

/** Inert original request bytes and full native SQL row from the external read transaction. */
internal data class AndroidExactHostControlDebugRequest(
    val request: RequestEnvelope,
    val profileID: String,
    val nativeState: AndroidPlatformNativeRuntimeDurableState,
    val expectedBootID: String,
    val expectedPID: Long,
    val expectedStartTicks: Long,
    val absentToFresh: Boolean = false,
)

internal object AndroidExactHostControlDebugCodec {
    fun decode(requestBytes: ByteArray, profileID: String, nativeJSON: String,
               bootID: String, pid: String, startTicks: String, absentToFresh: Boolean = false): AndroidExactHostControlDebugRequest {
        require(requestBytes.isNotEmpty() && requestBytes.size <= 16_384)
        require(profileID.isNotBlank() && profileID == profileID.trim() && profileID.length <= 1_024)
        require(Regex("[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}").matches(bootID))
        fun positive(value: String): Long {
            require(Regex("[1-9][0-9]{0,18}").matches(value))
            return value.toLong().also { require(it > 0L) }
        }
        val expectedPID = if (absentToFresh) {
            require(pid == "absent" && startTicks == "absent")
            0L
        } else positive(pid)
        val expectedTicks = if (absentToFresh) 0L else positive(startTicks)
        require(nativeJSON.toByteArray(Charsets.UTF_8).size in 1..16_384)
        val n = BoundedNativeJSON(nativeJSON).objectValue()
        require(n.keys == KEYS) { "complete original native SQL row is required" }
        fun text(key: String): String? = n.getValue(key)?.let { it as? String ?: error("native text required") }
        fun number(key: String): Long? = n.getValue(key)?.let {
            val value = it as? NativeJSONInteger ?: error("native integer required")
            require(Regex("0|[1-9][0-9]{0,18}|-[1-9][0-9]{0,18}").matches(value.token))
            value.token.toLong()
        }
        require(number("singleton") == 1L)
        val smart = number("observed_smart_routing")?.let {
            require(it == 0L || it == 1L)
            it == 1L
        }
        val row = AndroidPlatformNativeRuntimeSqlStateRow(
            processEpoch = requireNotNull(text("process_epoch")),
            processStartedUnixMs = requireNotNull(number("process_started_unix_ms")),
            serviceGeneration = number("service_generation"),
            lifecycle = requireNotNull(text("lifecycle")),
            resourceRevision = requireNotNull(number("resource_revision")),
            activeEffectID = text("active_effect_id"), activeAttempt = number("active_attempt"),
            activeClaimFingerprint = text("active_claim_fingerprint"), activeKind = text("active_kind"),
            activeProcessEpoch = text("active_process_epoch"), activeServiceGeneration = number("active_service_generation"),
            observedOwner = AndroidPlatformNativeRuntimeSqlOwnerColumns(
                token = text("observed_token"), generation = number("observed_generation"),
                revision = number("observed_revision"), updatedUnixMs = number("observed_updated_unix_ms"),
                artifactSHA256 = text("observed_artifact_sha256"), artifactSizeBytes = number("observed_artifact_size_bytes"),
                sourceLineage = text("observed_source_lineage"), sourceGeneration = number("observed_source_generation"),
                smartRouting = smart,
            ),
            updatedUnixMs = requireNotNull(number("updated_unix_ms")),
            externalWitnessID = requireNotNull(text("external_witness_id")), detail = text("detail"),
        )
        val request = RequestEnvelope.parseFrom(requestBytes)
        require(request.toByteArray().contentEquals(requestBytes)) { "original envelope must retain its canonical bytes" }
        val validated = AndroidControlV1HostCommandCanonicalizer.validateMutationAdmission(request)
        require(validated.execute.operationCase in setOf(
            ExecuteRequest.OperationCase.START_TUNNEL, ExecuteRequest.OperationCase.STOP_TUNNEL,
        )) { "only the original explicit Start or Stop is allowed" }
        require(!absentToFresh || validated.execute.operationCase == ExecuteRequest.OperationCase.START_TUNNEL) {
            "an absent process may only be created by one explicit original restore Start"
        }
        return AndroidExactHostControlDebugRequest(request, profileID,
            AndroidPlatformNativeRuntimeSqlRowCodec.decodeState(row), bootID, expectedPID, expectedTicks, absentToFresh)
    }

    private val KEYS = setOf("singleton", "process_epoch", "process_started_unix_ms", "service_generation",
        "lifecycle", "resource_revision", "active_effect_id", "active_attempt", "active_claim_fingerprint",
        "active_kind", "active_process_epoch", "active_service_generation", "observed_token", "observed_generation",
        "observed_revision", "observed_updated_unix_ms", "observed_artifact_sha256", "observed_artifact_size_bytes",
        "observed_source_lineage", "observed_source_generation", "observed_smart_routing", "updated_unix_ms",
        "external_witness_id", "detail")
}
