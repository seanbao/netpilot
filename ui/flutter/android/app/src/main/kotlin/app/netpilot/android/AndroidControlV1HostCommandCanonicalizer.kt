package app.netpilot.android

import app.netpilot.contract.v1.ApplyTunnelPreferencesRequest
import app.netpilot.contract.v1.CorruptTunnelSnapshot
import app.netpilot.contract.v1.ExecuteRequest
import app.netpilot.contract.v1.HostStateVersion
import app.netpilot.contract.v1.MutationRef
import app.netpilot.contract.v1.Operation
import app.netpilot.contract.v1.RecoverTunnelSessionRequest
import app.netpilot.contract.v1.RequestEnvelope
import app.netpilot.contract.v1.StartTunnelRequest
import app.netpilot.contract.v1.StopTunnelRequest
import app.netpilot.contract.v1.TunnelSessionCursor
import app.netpilot.contract.v1.TunnelSessionExpectation
import app.netpilot.contract.v1.TunnelStopReason
import app.netpilot.contract.v1.UpdateUiPreferencesRequest
import java.nio.charset.StandardCharsets
import java.security.MessageDigest

internal const val ANDROID_START_VPN_PERMISSION_MODE = "vpn_permission_mode"
internal const val ANDROID_START_VPN_PERMISSION_ESTABLISH_ONLY = "establish_only"

/** Canonical typed request body used as the durable host-command identity. */
internal data class AndroidCanonicalHostCommandPayload(
    val canonicalJSON: String,
    val sha256: String,
) {
    val fingerprint: String
        get() = "sha256:$sha256"
}

internal data class AndroidHostCommandValidationViolation(
    val field: String,
    val description: String,
)

/**
 * A fail-closed admission error. The violations are stable protobuf source
 * field paths so a provider can translate them into StructuredError without
 * parsing exception text.
 */
internal class AndroidHostCommandValidationException(
    val violations: List<AndroidHostCommandValidationViolation>,
) : IllegalArgumentException(
    violations.joinToString(separator = "; ") { violation ->
        "${violation.field}: ${violation.description}"
    },
) {
    init {
        require(violations.isNotEmpty()) { "host-command validation requires a violation" }
    }
}

internal data class AndroidValidatedHostCommand(
    val requestID: String,
    val operation: AndroidHostCommandOperation,
    val ref: AndroidHostCommandRef,
    val canonicalPayload: AndroidCanonicalHostCommandPayload,
    val execute: ExecuteRequest,
)

internal enum class AndroidHostCommandIdentityDecision {
    New,
    Replay,
    Conflict,
}

/** Pure logical-ID comparison used before any platform side effect starts. */
internal object AndroidHostCommandIdentityClassifier {
    fun classify(
        existing: AndroidHostCommandRef?,
        incoming: AndroidHostCommandRef,
    ): AndroidHostCommandIdentityDecision = when {
        existing == null || existing.logicalID != incoming.logicalID ->
            AndroidHostCommandIdentityDecision.New
        existing == incoming -> AndroidHostCommandIdentityDecision.Replay
        else -> AndroidHostCommandIdentityDecision.Conflict
    }
}

/**
 * Presence-aware Android mirror of Core's typed-mutation canonical JSON.
 *
 * GeneratedMessageLite deliberately has no descriptor API. Keeping the five
 * platform mutations explicit makes schema additions fail at compile/review
 * time instead of silently weakening their durable identity.
 */
internal object AndroidControlV1HostCommandCanonicalizer {
    fun canonicalize(request: ExecuteRequest): AndroidCanonicalHostCommandPayload {
        val tree = when (request.operationCase) {
            ExecuteRequest.OperationCase.UPDATE_UI_PREFERENCES ->
                updateUiPreferences(request.updateUiPreferences)
            ExecuteRequest.OperationCase.APPLY_TUNNEL_PREFERENCES ->
                applyTunnelPreferences(request.applyTunnelPreferences)
            ExecuteRequest.OperationCase.START_TUNNEL -> startTunnel(request.startTunnel)
            ExecuteRequest.OperationCase.STOP_TUNNEL -> stopTunnel(request.stopTunnel)
            ExecuteRequest.OperationCase.RECOVER_TUNNEL_SESSION ->
                recoverTunnelSession(request.recoverTunnelSession)
            else -> throw IllegalArgumentException(
                "operation has no canonical host-command payload: ${request.operationCase}",
            )
        }
        return canonicalPayload(tree)
    }

    /** Only the private Service admission path can add this persisted Android execution policy. */
    fun requireExistingVpnOwnership(command: AndroidValidatedHostCommand): AndroidValidatedHostCommand {
        require(command.operation == AndroidHostCommandOperation.StartTunnel && command.execute.hasStartTunnel())
        val payload = canonicalPayload(
            startTunnel(command.execute.startTunnel) +
                (ANDROID_START_VPN_PERMISSION_MODE to ANDROID_START_VPN_PERMISSION_ESTABLISH_ONLY),
        )
        return command.copy(
            ref = command.ref.copy(payloadFingerprint = payload.fingerprint),
            canonicalPayload = payload,
        )
    }

    private fun canonicalPayload(tree: Map<String, Any>): AndroidCanonicalHostCommandPayload {
        val canonical = canonicalJSON(tree)
        return AndroidCanonicalHostCommandPayload(canonical, sha256(canonical.toByteArray(StandardCharsets.UTF_8)))
    }

    /**
     * Validates the complete transport-owned identity before journal reserve.
     * Query/list operations intentionally have no path through this method.
     */
    fun validateMutationAdmission(envelope: RequestEnvelope): AndroidValidatedHostCommand {
        val violations = mutableListOf<AndroidHostCommandValidationViolation>()
        if (!envelope.hasRequestId() || !REQUEST_ID_PATTERN.matches(envelope.requestId)) {
            violations += violation(
                "request_id",
                "use 1..64 ASCII letters, digits, dot, underscore, colon, or hyphen",
            )
        }
        if (envelope.requestCase != RequestEnvelope.RequestCase.EXECUTE) {
            violations += violation("execute", "a typed host lifecycle mutation is required")
            throw AndroidHostCommandValidationException(violations)
        }

        val execute = envelope.execute
        val descriptor = execute.operationCase.hostMutationDescriptor()
        if (descriptor == null) {
            violations += violation(
                "execute.operation",
                "operation is not a host lifecycle mutation; query/list are read-only",
            )
            throw AndroidHostCommandValidationException(violations)
        }
        val canonical = canonicalize(execute)
        if (canonical.canonicalJSON.toByteArray(StandardCharsets.UTF_8).size > MAX_CANONICAL_PAYLOAD_BYTES) {
            violations += violation(
                "execute.${descriptor.sourceName}",
                "canonical command payload exceeds $MAX_CANONICAL_PAYLOAD_BYTES bytes",
            )
        }

        val mutationRef = if (!envelope.hasMutationRef()) {
            violations += violation("mutation_ref", "host lifecycle mutations require a durable reference")
            null
        } else {
            envelope.mutationRef.also { ref ->
                validateMutationRef(ref, descriptor.protoOperation, canonical.fingerprint, violations)
            }
        }
        validatePayload(execute, violations)
        if (violations.isNotEmpty() || mutationRef == null) {
            throw AndroidHostCommandValidationException(violations)
        }

        return AndroidValidatedHostCommand(
            requestID = envelope.requestId,
            operation = descriptor.hostOperation,
            ref = AndroidHostCommandRef(
                logicalID = mutationRef.logicalId,
                operation = descriptor.hostOperation,
                payloadFingerprint = mutationRef.payloadFingerprint,
                createdUnixMs = mutationRef.createdUnixMs,
                expiresUnixMs = mutationRef.expiresUnixMs,
            ),
            canonicalPayload = canonical,
            execute = execute,
        )
    }

    private fun updateUiPreferences(request: UpdateUiPreferencesRequest): Map<String, Any> =
        objectValue(
            "expected_generation" to presentUInt64(request.expectedGeneration),
            "expected_host_state_version" to request
                .takeIf(UpdateUiPreferencesRequest::hasExpectedHostStateVersion)
                ?.expectedHostStateVersion
                ?.let(::hostStateVersion),
            "language_tag" to request.takeIf(UpdateUiPreferencesRequest::hasLanguageTag)?.languageTag,
            "quick_settings_hint_acknowledged" to request
                .takeIf(UpdateUiPreferencesRequest::hasQuickSettingsHintAcknowledged)
                ?.quickSettingsHintAcknowledged,
            "startup_self_test_disabled" to request
                .takeIf(UpdateUiPreferencesRequest::hasStartupSelfTestDisabled)
                ?.startupSelfTestDisabled,
            "profile_introduction_sha256" to request
                .takeIf(UpdateUiPreferencesRequest::hasProfileIntroductionSha256)
                ?.profileIntroductionSha256,
        )

    private fun applyTunnelPreferences(request: ApplyTunnelPreferencesRequest): Map<String, Any> =
        objectValue(
            "expected_host_state_version" to request
                .takeIf(ApplyTunnelPreferencesRequest::hasExpectedHostStateVersion)
                ?.expectedHostStateVersion
                ?.let(::hostStateVersion),
            "expected_preferences_generation" to presentUInt64(request.expectedPreferencesGeneration),
            "expected_tunnel" to request
                .takeIf(ApplyTunnelPreferencesRequest::hasExpectedTunnel)
                ?.expectedTunnel
                ?.let(::tunnelExpectation),
            "smart_routing" to request.takeIf(ApplyTunnelPreferencesRequest::hasSmartRouting)?.smartRouting,
        )

    private fun startTunnel(request: StartTunnelRequest): Map<String, Any> = objectValue(
        "expected_host_state_version" to request
            .takeIf(StartTunnelRequest::hasExpectedHostStateVersion)
            ?.expectedHostStateVersion
            ?.let(::hostStateVersion),
        "expected_routing_policy_sha256" to request.expectedRoutingPolicySha256.takeIf(String::isNotEmpty),
        "expected_tunnel" to request
            .takeIf(StartTunnelRequest::hasExpectedTunnel)
            ?.expectedTunnel
            ?.let(::tunnelExpectation),
        "profile_id" to presentString(request.profileId),
        "smart_routing" to request.takeIf(StartTunnelRequest::hasSmartRouting)?.smartRouting,
    )

    private fun stopTunnel(request: StopTunnelRequest): Map<String, Any> = objectValue(
        "expected_host_state_version" to request
            .takeIf(StopTunnelRequest::hasExpectedHostStateVersion)
            ?.expectedHostStateVersion
            ?.let(::hostStateVersion),
        "expected_tunnel" to request
            .takeIf(StopTunnelRequest::hasExpectedTunnel)
            ?.expectedTunnel
            ?.let(::tunnelCursor),
        "reason" to presentEnum(
            request.reasonValue,
            TunnelStopReason.forNumber(request.reasonValue)?.name,
        ),
    )

    private fun recoverTunnelSession(request: RecoverTunnelSessionRequest): Map<String, Any> =
        objectValue(
            "expected_corrupt_snapshot" to request
                .takeIf(RecoverTunnelSessionRequest::hasExpectedCorruptSnapshot)
                ?.expectedCorruptSnapshot
                ?.let(::corruptSnapshot),
        )

    private fun hostStateVersion(version: HostStateVersion): Map<String, Any> = objectValue(
        "generation" to presentUInt64(version.generation),
        "lineage" to presentString(version.lineage),
    )

    private fun tunnelExpectation(expectation: TunnelSessionExpectation): Map<String, Any> =
        when (expectation.currentCase) {
            TunnelSessionExpectation.CurrentCase.ABSENT -> objectValue("absent" to expectation.absent)
            TunnelSessionExpectation.CurrentCase.SESSION ->
                objectValue("session" to tunnelCursor(expectation.session))
            TunnelSessionExpectation.CurrentCase.CORRUPT ->
                objectValue("corrupt" to corruptSnapshot(expectation.corrupt))
            TunnelSessionExpectation.CurrentCase.CURRENT_NOT_SET -> emptyMap()
            null -> emptyMap()
        }

    private fun tunnelCursor(cursor: TunnelSessionCursor): Map<String, Any> = objectValue(
        "ref" to cursor.takeIf(TunnelSessionCursor::hasRef)?.ref?.let { ref ->
            objectValue(
                "generation" to presentUInt64(ref.generation),
                "opaque_id" to presentString(ref.opaqueId),
            )
        },
        "revision" to presentUInt64(cursor.revision),
        "updated_unix_ms" to presentInt64(cursor.updatedUnixMs),
    )

    private fun corruptSnapshot(snapshot: CorruptTunnelSnapshot): Map<String, Any> = objectValue(
        "sha256" to presentString(snapshot.sha256),
        "size_bytes" to presentUInt64(snapshot.sizeBytes),
    )

    private fun validatePayload(
        execute: ExecuteRequest,
        violations: MutableList<AndroidHostCommandValidationViolation>,
    ) {
        when (execute.operationCase) {
            ExecuteRequest.OperationCase.UPDATE_UI_PREFERENCES -> {
                val request = execute.updateUiPreferences
                validateNonNegativeUInt64(
                    request.expectedGeneration,
                    "execute.update_ui_preferences.expected_generation",
                    violations,
                )
                if (!request.hasLanguageTag()) {
                    violations += violation(
                        "execute.update_ui_preferences.language_tag",
                        "at least one explicit preference patch is required",
                    )
                } else if (!LANGUAGE_TAG_PATTERN.matches(request.languageTag)) {
                    violations += violation(
                        "execute.update_ui_preferences.language_tag",
                        "use a canonical, non-empty BCP-47 style language tag",
                    )
                }
                if (!AndroidPlatformPreferences.validProfileIntroductionSha256(request.profileIntroductionSha256)) {
                    violations += violation(
                        "execute.update_ui_preferences.profile_introduction_sha256",
                        "use a lowercase 64-hex fingerprint or an empty string",
                    )
                }
                validateExpectedHostStateVersion(
                    request.hasExpectedHostStateVersion(),
                    request.expectedHostStateVersion,
                    "execute.update_ui_preferences.expected_host_state_version",
                    violations,
                )
            }
            ExecuteRequest.OperationCase.APPLY_TUNNEL_PREFERENCES -> {
                val request = execute.applyTunnelPreferences
                validateNonNegativeUInt64(
                    request.expectedPreferencesGeneration,
                    "execute.apply_tunnel_preferences.expected_preferences_generation",
                    violations,
                )
                if (!request.hasSmartRouting()) {
                    violations += violation(
                        "execute.apply_tunnel_preferences.smart_routing",
                        "an explicit smart-routing value is required",
                    )
                }
                validateExpectedTunnel(
                    request.hasExpectedTunnel(),
                    request.expectedTunnel,
                    "execute.apply_tunnel_preferences.expected_tunnel",
                    violations,
                )
                validateExpectedHostStateVersion(
                    request.hasExpectedHostStateVersion(),
                    request.expectedHostStateVersion,
                    "execute.apply_tunnel_preferences.expected_host_state_version",
                    violations,
                )
            }
            ExecuteRequest.OperationCase.START_TUNNEL -> {
                val request = execute.startTunnel
                if (request.expectedRoutingPolicySha256.isNotEmpty() &&
                    !Regex("sha256:[0-9a-f]{64}").matches(request.expectedRoutingPolicySha256)
                ) {
                    violations += violation(
                        "execute.start_tunnel.expected_routing_policy_sha256",
                        "routing-policy expectation must be an empty legacy value or canonical sha256 reference",
                    )
                }
                if (!validOpaqueText(request.profileId, MAX_PROFILE_ID_LENGTH)) {
                    violations += violation(
                        "execute.start_tunnel.profile_id",
                        "profile ID must be non-empty, trimmed, control-free, and at most $MAX_PROFILE_ID_LENGTH characters",
                    )
                }
                validateExpectedTunnel(
                    request.hasExpectedTunnel(),
                    request.expectedTunnel,
                    "execute.start_tunnel.expected_tunnel",
                    violations,
                )
                validateExpectedHostStateVersion(
                    request.hasExpectedHostStateVersion(),
                    request.expectedHostStateVersion,
                    "execute.start_tunnel.expected_host_state_version",
                    violations,
                )
            }
            ExecuteRequest.OperationCase.STOP_TUNNEL -> {
                val request = execute.stopTunnel
                if (!request.hasExpectedTunnel()) {
                    violations += violation(
                        "execute.stop_tunnel.expected_tunnel",
                        "the exact durable tunnel cursor is required",
                    )
                } else {
                    validateTunnelCursor(
                        request.expectedTunnel,
                        "execute.stop_tunnel.expected_tunnel",
                        violations,
                    )
                }
                if (request.reason !in SUPPORTED_STOP_REASONS) {
                    violations += violation(
                        "execute.stop_tunnel.reason",
                        "a recognized non-unspecified stop reason is required",
                    )
                }
                validateExpectedHostStateVersion(
                    request.hasExpectedHostStateVersion(),
                    request.expectedHostStateVersion,
                    "execute.stop_tunnel.expected_host_state_version",
                    violations,
                )
            }
            ExecuteRequest.OperationCase.RECOVER_TUNNEL_SESSION -> {
                val request = execute.recoverTunnelSession
                if (!request.hasExpectedCorruptSnapshot()) {
                    violations += violation(
                        "execute.recover_tunnel_session.expected_corrupt_snapshot",
                        "the exact corrupt snapshot identity is required",
                    )
                } else {
                    validateCorruptSnapshot(
                        request.expectedCorruptSnapshot,
                        "execute.recover_tunnel_session.expected_corrupt_snapshot",
                        violations,
                    )
                }
            }
            else -> Unit
        }
    }

    private fun validateMutationRef(
        ref: MutationRef,
        expectedOperation: Operation,
        expectedFingerprint: String,
        violations: MutableList<AndroidHostCommandValidationViolation>,
    ) {
        if (ref.operation != expectedOperation) {
            violations += violation(
                "mutation_ref.operation",
                "operation does not match the typed host lifecycle mutation",
            )
        }
        if (ref.operation !in HOST_MUTATION_OPERATIONS) {
            violations += violation(
                "mutation_ref.operation",
                "operation is not a supported host lifecycle mutation",
            )
        }
        if (!PAYLOAD_FINGERPRINT_PATTERN.matches(ref.payloadFingerprint)) {
            violations += violation(
                "mutation_ref.payload_fingerprint",
                "use sha256 followed by 64 lowercase hexadecimal digits",
            )
        } else if (ref.payloadFingerprint != expectedFingerprint) {
            violations += violation(
                "mutation_ref.payload_fingerprint",
                "fingerprint does not match the canonical typed request body",
            )
        }

        val match = MUTATION_LOGICAL_ID_PATTERN.matchEntire(ref.logicalId)
        val created = match?.groupValues?.getOrNull(1)?.toLongOrNull()
        val expires = match?.groupValues?.getOrNull(2)?.toLongOrNull()
        val nonce = match?.groupValues?.getOrNull(3)
        if (
            match == null ||
            created == null ||
            expires == null ||
            nonce == ZERO_NONCE ||
            created != ref.createdUnixMs ||
            expires != ref.expiresUnixMs
        ) {
            violations += violation(
                "mutation_ref.logical_id",
                "logical ID must canonically bind its timestamps and a non-zero nonce",
            )
        }
        if (
            ref.createdUnixMs <= 0 ||
            ref.expiresUnixMs <= ref.createdUnixMs ||
            ref.expiresUnixMs - ref.createdUnixMs > MUTATION_RECOVERY_HORIZON_MS
        ) {
            violations += violation(
                "mutation_ref.expires_unix_ms",
                "recovery horizon must be positive and at most 30 days",
            )
        }
    }

    private fun validateExpectedHostStateVersion(
        present: Boolean,
        version: HostStateVersion,
        field: String,
        violations: MutableList<AndroidHostCommandValidationViolation>,
    ) {
        if (!present) {
            violations += violation(field, "the exact host state version is required")
            return
        }
        if (!HOST_STATE_LINEAGE_PATTERN.matches(version.lineage)) {
            violations += violation("$field.lineage", "use h1 followed by 32 lowercase hexadecimal digits")
        }
        if (version.generation <= 0) {
            violations += violation("$field.generation", "generation must be positive and fit signed 64-bit storage")
        }
    }

    private fun validateExpectedTunnel(
        present: Boolean,
        expectation: TunnelSessionExpectation,
        field: String,
        violations: MutableList<AndroidHostCommandValidationViolation>,
    ) {
        if (!present) {
            violations += violation(field, "an exact absent, session, or corrupt expectation is required")
            return
        }
        when (expectation.currentCase) {
            TunnelSessionExpectation.CurrentCase.ABSENT -> if (!expectation.absent) {
                violations += violation("$field.absent", "the present absent selector must be true")
            }
            TunnelSessionExpectation.CurrentCase.SESSION ->
                validateTunnelCursor(expectation.session, "$field.session", violations)
            TunnelSessionExpectation.CurrentCase.CORRUPT ->
                validateCorruptSnapshot(expectation.corrupt, "$field.corrupt", violations)
            TunnelSessionExpectation.CurrentCase.CURRENT_NOT_SET,
            null,
            -> violations += violation(field, "an exact absent, session, or corrupt expectation is required")
        }
    }

    private fun validateTunnelCursor(
        cursor: TunnelSessionCursor,
        field: String,
        violations: MutableList<AndroidHostCommandValidationViolation>,
    ) {
        if (!cursor.hasRef()) {
            violations += violation("$field.ref", "the opaque tunnel reference is required")
        } else {
            if (!SESSION_OPAQUE_ID_PATTERN.matches(cursor.ref.opaqueId)) {
                violations += violation("$field.ref.opaque_id", "use exactly 64 lowercase hexadecimal digits")
            }
            if (cursor.ref.generation <= 0) {
                violations += violation("$field.ref.generation", "generation must be positive and fit signed 64-bit storage")
            }
        }
        if (cursor.revision <= 0) {
            violations += violation("$field.revision", "revision must be positive and fit signed 64-bit storage")
        }
        if (cursor.updatedUnixMs <= 0) {
            violations += violation("$field.updated_unix_ms", "durable update time must be positive")
        }
    }

    private fun validateCorruptSnapshot(
        snapshot: CorruptTunnelSnapshot,
        field: String,
        violations: MutableList<AndroidHostCommandValidationViolation>,
    ) {
        if (!SHA256_PATTERN.matches(snapshot.sha256)) {
            violations += violation("$field.sha256", "use exactly 64 lowercase hexadecimal digits")
        }
        if (snapshot.sizeBytes < 0) {
            violations += violation("$field.size_bytes", "snapshot size must fit non-negative signed 64-bit storage")
        }
    }

    private fun validateNonNegativeUInt64(
        value: Long,
        field: String,
        violations: MutableList<AndroidHostCommandValidationViolation>,
    ) {
        if (value < 0) {
            violations += violation(field, "value must fit non-negative signed 64-bit storage")
        }
    }

    private fun validOpaqueText(value: String, maximumLength: Int): Boolean =
        value.isNotEmpty() &&
            value.length <= maximumLength &&
            value == value.trim() &&
            value.none(Char::isISOControl)

    private fun objectValue(vararg fields: Pair<String, Any?>): Map<String, Any> = buildMap {
        fields.forEach { (name, value) -> if (value != null) put(name, value) }
    }

    private fun presentString(value: String): String? = value.takeIf(String::isNotEmpty)

    private fun presentUInt64(value: Long): CanonicalNumber? =
        value.takeIf { it != 0L }?.let { CanonicalNumber(java.lang.Long.toUnsignedString(it)) }

    private fun presentInt64(value: Long): CanonicalNumber? =
        value.takeIf { it != 0L }?.let { CanonicalNumber(it.toString()) }

    private fun presentEnum(raw: Int, symbol: String?): Any? = when {
        raw == 0 -> null
        symbol != null -> symbol
        else -> CanonicalNumber(raw.toString())
    }

    private fun canonicalJSON(value: Any): String = when (value) {
        is String -> goJSONString(value)
        is Boolean -> value.toString()
        is CanonicalNumber -> value.encoded
        is List<*> -> value.joinToString(prefix = "[", postfix = "]", separator = ",") { item ->
            canonicalJSON(requireNotNull(item))
        }
        is Map<*, *> -> value.entries
            .map { entry ->
                val key = entry.key as? String
                    ?: throw IllegalArgumentException("canonical object key must be a string")
                key to requireNotNull(entry.value)
            }
            .sortedBy(Pair<String, Any>::first)
            .joinToString(prefix = "{", postfix = "}", separator = ",") { (key, item) ->
                "${goJSONString(key)}:${canonicalJSON(item)}"
            }
        else -> throw IllegalArgumentException(
            "unsupported canonical host-command value: ${value.javaClass.name}",
        )
    }

    private fun sha256(value: ByteArray): String = MessageDigest.getInstance("SHA-256")
        .digest(value)
        .toLowercaseHex()

    private fun violation(field: String, description: String) =
        AndroidHostCommandValidationViolation(field, description)

    private data class HostMutationDescriptor(
        val sourceName: String,
        val hostOperation: AndroidHostCommandOperation,
        val protoOperation: Operation,
    )

    private fun ExecuteRequest.OperationCase.hostMutationDescriptor(): HostMutationDescriptor? =
        when (this) {
            ExecuteRequest.OperationCase.UPDATE_UI_PREFERENCES -> HostMutationDescriptor(
                "update_ui_preferences",
                AndroidHostCommandOperation.UpdateUiPreferences,
                Operation.OPERATION_UPDATE_UI_PREFERENCES,
            )
            ExecuteRequest.OperationCase.APPLY_TUNNEL_PREFERENCES -> HostMutationDescriptor(
                "apply_tunnel_preferences",
                AndroidHostCommandOperation.ApplyTunnelPreferences,
                Operation.OPERATION_APPLY_TUNNEL_PREFERENCES,
            )
            ExecuteRequest.OperationCase.START_TUNNEL -> HostMutationDescriptor(
                "start_tunnel",
                AndroidHostCommandOperation.StartTunnel,
                Operation.OPERATION_START_TUNNEL,
            )
            ExecuteRequest.OperationCase.STOP_TUNNEL -> HostMutationDescriptor(
                "stop_tunnel",
                AndroidHostCommandOperation.StopTunnel,
                Operation.OPERATION_STOP_TUNNEL,
            )
            ExecuteRequest.OperationCase.RECOVER_TUNNEL_SESSION -> HostMutationDescriptor(
                "recover_tunnel_session",
                AndroidHostCommandOperation.RecoverTunnelSession,
                Operation.OPERATION_RECOVER_TUNNEL_SESSION,
            )
            else -> null
        }

    private data class CanonicalNumber(val encoded: String)

    private const val MAX_CANONICAL_PAYLOAD_BYTES = 4 * 1024
    private const val MAX_PROFILE_ID_LENGTH = 256
    private const val MUTATION_RECOVERY_HORIZON_MS = 30L * 24 * 60 * 60 * 1_000
    private const val ZERO_NONCE = "00000000000000000000000000000000"
    private val REQUEST_ID_PATTERN = Regex("[A-Za-z0-9._:-]{1,64}")
    private val MUTATION_LOGICAL_ID_PATTERN =
        Regex("m1:([1-9][0-9]*):([1-9][0-9]*):([0-9a-f]{32})")
    private val PAYLOAD_FINGERPRINT_PATTERN = Regex("sha256:[0-9a-f]{64}")
    private val SHA256_PATTERN = Regex("[0-9a-f]{64}")
    private val HOST_STATE_LINEAGE_PATTERN = Regex("h1:[0-9a-f]{32}")
    private val SESSION_OPAQUE_ID_PATTERN = Regex("[0-9a-f]{64}")
    private val LANGUAGE_TAG_PATTERN =
        Regex("[A-Za-z]{2,8}(?:-[A-Za-z0-9]{1,8}){0,7}")
    private val SUPPORTED_STOP_REASONS = setOf(
        TunnelStopReason.TUNNEL_STOP_REASON_USER,
        TunnelStopReason.TUNNEL_STOP_REASON_START_TIMEOUT,
        TunnelStopReason.TUNNEL_STOP_REASON_RECOVERY,
    )
    private val HOST_MUTATION_OPERATIONS = setOf(
        Operation.OPERATION_UPDATE_UI_PREFERENCES,
        Operation.OPERATION_APPLY_TUNNEL_PREFERENCES,
        Operation.OPERATION_START_TUNNEL,
        Operation.OPERATION_STOP_TUNNEL,
        Operation.OPERATION_RECOVER_TUNNEL_SESSION,
    )
}
