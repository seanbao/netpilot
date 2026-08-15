package app.netpilot.android

import java.math.BigInteger
import java.nio.charset.StandardCharsets
import java.security.MessageDigest
import org.json.JSONArray
import org.json.JSONObject
import org.json.JSONTokener

/**
 * Canonical limits and invariants shared by the typed Host admission path and the normalized
 * SQLite row codec. This policy validates durable values without recreating a whole-envelope
 * JSON persistence format.
 */
internal object AndroidPlatformStateCanonicalPolicy {
    const val MAX_HOST_COMMAND_RECORDS = 256
    const val MAX_PERMISSION_REQUESTS = 128
    const val MAX_CANONICAL_PAYLOAD_BYTES = 4 * 1024
    const val MAX_RESULT_BYTES = 2 * 1024
    const val MAX_ERROR_BYTES = 2 * 1024
    const val HOST_COMMAND_RETENTION_MS = 30L * 24 * 60 * 60 * 1_000

    fun validateHostCommand(
        record: AndroidHostCommandRecord,
        dedupeFloorUnixMs: Long,
    ) {
        validateCommandRef(record.ref)
        invalidIf(
            record.createdUnixMs != record.ref.createdUnixMs,
            "host command created time does not match its logical ref",
        )
        invalidIf(
            record.updatedUnixMs < record.createdUnixMs,
            "host command updated time precedes its creation",
        )
        invalidIf(
            record.ref.createdUnixMs <= dedupeFloorUnixMs,
            "host command is older than the dedupe floor",
        )

        val canonicalPayload = canonicalObject(
            record.canonicalPayload,
            "host command canonical payload",
            MAX_CANONICAL_PAYLOAD_BYTES,
        )
        invalidIf(
            canonicalPayload != record.canonicalPayload,
            "host command payload is not canonical JSON",
        )
        val fingerprint = "sha256:${sha256(canonicalPayload.toByteArray(StandardCharsets.UTF_8))}"
        invalidIf(
            fingerprint != record.ref.payloadFingerprint,
            "host command payload fingerprint does not match canonical payload",
        )
        record.targetSession?.let(::validateSessionCursor)

        val terminal = record.state.terminal
        invalidIf(
            terminal != (record.phase == AndroidHostCommandPhase.Settled),
            "host command phase and state disagree about terminality",
        )
        if (terminal) {
            val terminalAt = record.terminalUnixMs
                ?: invalid("terminal host command has no terminal time")
            invalidIf(
                terminalAt < record.createdUnixMs || terminalAt != record.updatedUnixMs,
                "terminal host command time is invalid",
            )
        } else {
            invalidIf(
                record.terminalUnixMs != null,
                "non-terminal host command contains a terminal time",
            )
        }

        when (record.state) {
            AndroidHostCommandState.Reserved -> {
                val validPhase = when (record.ref.operation) {
                    AndroidHostCommandOperation.ReconcileCoreRuntimeSnapshot ->
                        record.phase == AndroidHostCommandPhase.Preparing
                    AndroidHostCommandOperation.StopTunnel ->
                        record.phase == AndroidHostCommandPhase.WaitingExternal
                    else -> false
                }
                invalidIf(!validPhase, "reserved host command has an invalid operation or phase")
            }
            AndroidHostCommandState.Running -> invalidIf(
                record.phase == AndroidHostCommandPhase.Settled,
                "running host command cannot be settled",
            )
            AndroidHostCommandState.Unknown -> invalidIf(
                record.phase != AndroidHostCommandPhase.Dispatched,
                "unknown host command must be dispatched",
            )
            else -> Unit
        }

        when (record.state) {
            AndroidHostCommandState.Committed -> {
                invalidIf(record.error != null, "committed host command contains an error")
                record.resultJSON?.let { result ->
                    invalidIf(
                        canonicalObject(result, "host command result", MAX_RESULT_BYTES) != result,
                        "host command result is not canonical JSON",
                    )
                }
            }
            AndroidHostCommandState.RejectedTerminal -> {
                invalidIf(
                    record.resultJSON != null || record.error == null,
                    "rejected host command must contain only a terminal error",
                )
                validateError(requireNotNull(record.error))
            }
            else -> invalidIf(
                record.resultJSON != null || record.error != null,
                "host command state cannot contain result or error",
            )
        }
    }

    private fun validateCommandRef(ref: AndroidHostCommandRef) {
        invalidIf(
            !FINGERPRINT_PATTERN.matches(ref.payloadFingerprint),
            "host command payload fingerprint is invalid",
        )
        val match = LOGICAL_ID_PATTERN.matchEntire(ref.logicalID)
            ?: invalid("host command logical ID is invalid")
        val created = match.groupValues[1].toLongOrNull()
            ?: invalid("host command logical ID creation time is invalid")
        val expires = match.groupValues[2].toLongOrNull()
            ?: invalid("host command logical ID expiry time is invalid")
        invalidIf(
            created.toString() != match.groupValues[1] ||
                expires.toString() != match.groupValues[2] ||
                created != ref.createdUnixMs ||
                expires != ref.expiresUnixMs ||
                created <= 0 ||
                expires <= created ||
                expires - created > HOST_COMMAND_RETENTION_MS ||
                match.groupValues[3] == ZERO_NONCE,
            "host command logical ID does not canonically bind its timestamps",
        )
    }

    private fun validateSessionCursor(cursor: AndroidTunnelSessionCursor) {
        invalidIf(
            !TOKEN_PATTERN.matches(cursor.ref.token) ||
                cursor.ref.generation <= 0 ||
                cursor.revision <= 0 ||
                cursor.updatedUnixMs <= 0,
            "host command tunnel session cursor is invalid",
        )
    }

    private fun validateError(error: AndroidHostCommandError) {
        val bytes = error.message.toByteArray(StandardCharsets.UTF_8)
        invalidIf(
            error.message.isBlank() ||
                error.message != error.message.trim() ||
                error.message.any(Char::isISOControl) ||
                bytes.size > MAX_ERROR_BYTES,
            "host command terminal error is invalid",
        )
    }

    private fun canonicalObject(value: String, field: String, maxBytes: Int): String {
        val bytes = value.toByteArray(StandardCharsets.UTF_8)
        invalidIf(bytes.size > maxBytes, "$field exceeds $maxBytes bytes")
        val root = try {
            val tokener = JSONTokener(value)
            val parsed = tokener.nextValue()
            if (parsed !is JSONObject || tokener.nextClean() != 0.toChar()) {
                invalid("$field must contain one JSON object")
            }
            parsed
        } catch (error: IllegalArgumentException) {
            throw error
        } catch (error: Exception) {
            throw IllegalArgumentException("$field is invalid JSON", error)
        }
        return canonicalJSON(root)
    }

    private fun canonicalJSON(value: Any?): String = when (value) {
        null, JSONObject.NULL -> "null"
        is JSONObject -> value.keys().asSequence().toList().sorted().joinToString(
            prefix = "{",
            postfix = "}",
            separator = ",",
        ) { key -> "${goJSONString(key)}:${canonicalJSON(value.get(key))}" }
        is JSONArray -> (0 until value.length()).joinToString(
            prefix = "[",
            postfix = "]",
            separator = ",",
        ) { index -> canonicalJSON(value.get(index)) }
        is String -> goJSONString(value)
        is Boolean -> value.toString()
        is Byte, is Short, is Int, is Long -> value.toString()
        is BigInteger -> {
            invalidIf(value < MIN_LONG || value > MAX_LONG, "canonical JSON integer is outside long range")
            value.toString()
        }
        else -> invalid("canonical JSON only accepts exact integers")
    }

    private fun sha256(value: ByteArray): String = MessageDigest.getInstance("SHA-256")
        .digest(value)
        .toLowercaseHex()

    private fun invalidIf(condition: Boolean, message: String) {
        if (condition) invalid(message)
    }

    private fun invalid(message: String): Nothing = throw IllegalArgumentException(message)

    private val TOKEN_PATTERN = Regex("[0-9a-f]{64}")
    private val FINGERPRINT_PATTERN = Regex("sha256:[0-9a-f]{64}")
    private val LOGICAL_ID_PATTERN = Regex("m1:([1-9][0-9]*):([1-9][0-9]*):([0-9a-f]{32})")
    private const val ZERO_NONCE = "00000000000000000000000000000000"
    private val MIN_LONG = BigInteger.valueOf(Long.MIN_VALUE)
    private val MAX_LONG = BigInteger.valueOf(Long.MAX_VALUE)
}
