package app.netpilot.android

import org.json.JSONObject

/** An exact native event link, not a verified target, current owner or path-quality claim. */
internal data class RuntimeRouteAttemptBinding(val attemptID: String, val nativeOwnerEpoch: String)

internal data class RuntimeRouteAttemptCapture(
    val binding: RuntimeRouteAttemptBinding? = null,
    val issueCode: String = "",
)

internal fun parseRuntimeRouteAttemptBinding(metadata: JSONObject): RuntimeRouteAttemptCapture {
    if (!metadata.has("routeAttemptId") && !metadata.has("routeAttemptOwnerEpoch")) return RuntimeRouteAttemptCapture()
    return try {
        // Do not coerce, trim or use routeOwnerEpoch as a substitute: an attempt
        // can finish after the current owner changes, and its link stays old.
        val attempt = metadata.get("routeAttemptId") as? String ?: error("not a string")
        val owner = metadata.get("routeAttemptOwnerEpoch") as? String ?: error("not a string")
        requireValidRuntimeRouteAttemptBinding(attempt, owner)
        RuntimeRouteAttemptCapture(RuntimeRouteAttemptBinding(attempt, owner))
    } catch (_: Exception) {
        RuntimeRouteAttemptCapture(issueCode = "invalid_route_attempt_binding")
    }
}

internal fun requireValidRuntimeRouteAttemptBinding(attempt: String, owner: String) {
    require(attempt.length <= 53 && owner.length <= 56)
    val attemptParts = ATTEMPT_PATTERN.matchEntire(attempt) ?: error("invalid attempt")
    require(attemptParts.groupValues[1].toULongOrNull()?.let { it > 0uL } == true)
    val ownerParts = OWNER_PATTERN.matchEntire(owner) ?: error("invalid owner")
    require(ownerParts.groupValues[1] != "0".repeat(32))
    require(ownerParts.groupValues[2].toLongOrNull()?.let { it > 0L } == true)
}

private val ATTEMPT_PATTERN = Regex("[0-9a-f]{32}:([1-9][0-9]{0,19})")
private val OWNER_PATTERN = Regex("rm1:([0-9a-f]{32}):([1-9][0-9]{0,18})")
