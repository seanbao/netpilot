package app.netpilot.android

import java.nio.charset.StandardCharsets
import java.security.MessageDigest
import org.json.JSONObject

/** Optional original Start intent. Empty is the exact legacy contract. */
internal object AndroidStartRoutingPolicyExpectation {
    const val FIELD = "expected_routing_policy_sha256"
    private val SHA256 = Regex("sha256:[0-9a-f]{64}")

    fun fromPayload(source: JSONObject): String? {
        if (!source.has(FIELD)) return null
        val value = source.opt(FIELD) as? String
            ?: throw IllegalArgumentException("Start routing-policy expectation must be a string")
        if (value.isEmpty()) return null
        require(SHA256.matches(value)) { "Start routing-policy expectation is malformed" }
        return value
    }

    fun fromCommand(command: AndroidHostCommandRecord): String? {
        if (command.ref.operation != AndroidHostCommandOperation.StartTunnel) return null
        val hash = MessageDigest.getInstance("SHA-256")
            .digest(command.canonicalPayload.toByteArray(StandardCharsets.UTF_8))
            .joinToString("") { "%02x".format(it.toInt() and 0xff) }
        require(command.ref.payloadFingerprint == "sha256:$hash") {
            "persisted Start routing-policy fingerprint is stale"
        }
        return fromPayload(JSONObject(command.canonicalPayload))
    }
}
