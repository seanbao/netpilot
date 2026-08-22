package app.netpilot.android

import java.security.MessageDigest
import java.util.Calendar
import java.util.Collections
import java.util.Date
import java.util.GregorianCalendar
import java.util.IdentityHashMap
import java.util.Locale
import java.util.TimeZone
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import java.util.concurrent.TimeoutException
import java.util.concurrent.atomic.AtomicReference
import org.json.JSONArray
import org.json.JSONObject

/** Pure, bounded formatting for controlled androidTest evidence. No native reads or mutations. */
internal object AndroidTargetFailureEvidence {
    data class Scope(val host: String, val port: Int, val localPort: Int, val owner: String,
        val profile: String, val profileContentSHA: String, val startedMS: Long, val endedMS: Long)

    fun causes(error: Throwable): JSONArray {
        val result = JSONArray()
        val visited = Collections.newSetFromMap(IdentityHashMap<Throwable, Boolean>())
        var current: Throwable? = error
        while (current != null && result.length() < 4 && visited.add(current)) {
            val originalMessage = current.message.orEmpty()
            val message = originalMessage.take(4096)
            val lower = message.lowercase()
            // Only fixed hints leave the process; arbitrary certificate subjects, endpoints,
            // credentials and server-controlled text are never copied into the report.
            val hint = when {
                "trust anchor" in lower -> "trust_anchor_not_found"
                "certificate expired" in lower -> "certificate_expired_message"
                "not yet valid" in lower -> "certificate_not_yet_valid_message"
                "connection closed" in lower || "closed by peer" in lower -> "peer_closed_message"
                "connection reset" in lower -> "connection_reset_message"
                "timed out" in lower || "timeout" in lower -> "timeout_message"
                "hostname" in lower -> "hostname_message"
                "handshake aborted" in lower -> "handshake_aborted_message"
                "unexpected end" in lower || "eof" in lower -> "end_of_stream_message"
                else -> "unclassified"
            }
            result.put(JSONObject().put("type", current.javaClass.name.take(180)).put("message_hint", hint)
                .put("message_sha256", sha(message.toByteArray())).put("message_omitted", true)
                .put("message_digest_truncated", originalMessage.length > message.length))
            current = current.cause
        }
        return result
    }

    fun connections(raw: String, scope: Scope, ownerCurrent: Boolean): JSONObject {
        if (!ownerCurrent) return status("owner_changed")
        if (scope.localPort !in 1..65535) return status("application_local_port_unavailable")
        if (raw.length > 2 * 1024 * 1024) return status("native_snapshot_oversized")
        val snapshot = JSONObject(raw)
        // Mihomo marshals its nil tracker slice as JSON null when there are no
        // active or retained connections. Missing or malformed fields still fail.
        val source = when (val value = snapshot.get("connections")) {
            JSONObject.NULL -> JSONArray()
            is JSONArray -> value
            else -> return status("native_snapshot_invalid_connections")
        }
        if (source.length() > 1024) return status("native_snapshot_count_exceeded")
        val matches = JSONArray()
        var omitted = 0
        for (i in 0 until source.length()) {
            val item = source.getJSONObject(i)
            val m = item.optJSONObject("metadata") ?: continue
            if (nativeObservedTargetHost(m) != scope.host || m.optInt("destinationPort") != scope.port ||
                m.optInt("sourcePort") != scope.localPort) continue
            val start = parseNativeTimestamp(item.optString("start")) ?: continue
            if (start !in scope.startedMS - 250..scope.endedMS + 250) continue
            val owner = m.optString("routeOwnerEpoch")
            if (owner.isNotEmpty() && owner != scope.owner) continue
            if (matches.length() >= 4) { omitted++; continue }
            val metadata = JSONObject()
            metadataKeys.forEach { key -> if (m.has(key)) boundedValue(m.get(key))?.let { metadata.put(key, it) } }
            val entry = JSONObject().put("id", item.optString("id").take(80)).put("start", item.getString("start"))
                .put("state", if (item.has("closedAt")) "recently_closed" else "active")
                .put("correlation", "exact_target_local_port_time_window_under_frozen_owner_fence")
                .put("flow_owner_field", if (owner.isEmpty()) "not_exposed" else "matches")
                .put("rule", item.optString("rule").take(80)).put("metadata", metadata)
                .put("plan_skip_reason", "not_exposed_by_current_native_api")
            if (item.has("closedAt")) entry.put("closed_at", item.optString("closedAt").take(80))
            val payload = item.optString("rulePayload")
            if (payload.isEmpty() || payload == scope.host) entry.put("rule_payload", payload)
            else entry.put("rule_payload_sha256", sha(payload.toByteArray()))
            boundedValue(item.opt("chains"))?.let { entry.put("chains", it) }
            matches.put(entry)
        }
        return status(if (matches.length() == 0) "no_retained_matching_connection" else "captured")
            .put("matches", matches).put("additional_matches_omitted", omitted)
            .put("absent_reason", "absence_does_not_prove_no_attempt_or_a_specific_plan_skip")
    }

    fun snapshot(raw: String, scope: Scope, ownerCurrent: Boolean): JSONObject {
        if (!ownerCurrent) return status("owner_changed")
        if (raw.length > 16 * 1024) return status("native_snapshot_oversized")
        val source = JSONObject(raw)
        if (!source.optBoolean("installed")) return status("not_installed")
        if (source.optString("owner_epoch") != scope.owner || source.optString("profile_id") != scope.profile ||
            source.optString("profile_content_sha256") != scope.profileContentSHA) return status("source_changed")
        val retained = JSONObject()
        snapshotKeys.forEach { key -> if (source.has(key)) boundedValue(source.get(key))?.let { retained.put(key, it) } }
        val plan = source.optJSONObject("default_plan")
        if (plan != null) {
            val filtered = JSONObject()
            planKeys.forEach { key -> if (plan.has(key)) boundedValue(plan.get(key))?.let { filtered.put(key, it) } }
            for (name in listOf("primary", "secondary")) plan.optJSONObject(name)?.let { path ->
                filtered.put(name, JSONObject().put("type", path.optString("type").take(40)).put("name", path.optString("name").take(128)))
            }
            retained.put("default_plan", filtered)
        }
        return status("captured").put("facts", retained)
            .put("evidence_scope", "installed_plan_only_not_proof_of_this_connection_selection")
    }

    fun boundedRead(budgetMS: Long = 5_000, read: ((String, JSONObject) -> Unit, () -> Boolean) -> Unit): JSONObject {
        require(budgetMS in 1..5_000)
        val start = System.nanoTime()
        val partial = AtomicReference("{}")
        val worker = Executors.newSingleThreadExecutor { runnable -> Thread(runnable, "targetlab-failure-evidence").apply { isDaemon = true } }
        val task = worker.submit {
            val sections = JSONObject()
            read({ name, value ->
                sections.put(name, value)
                val encoded = sections.toString()
                if (encoded.toByteArray().size <= 160 * 1024) partial.set(encoded)
                else {
                    sections.put(name, status("section_byte_budget_exceeded").put("budget_bytes", 160 * 1024))
                    val reduced = sections.toString()
                    partial.set(if (reduced.toByteArray().size <= 160 * 1024) reduced else
                        JSONObject().put("collector", status("aggregate_byte_budget_exceeded")
                            .put("earlier_sections_omitted", true)).toString())
                }
            }, { !Thread.currentThread().isInterrupted && (System.nanoTime() - start) / 1_000_000 < budgetMS })
        }
        val result = try {
            task.get(budgetMS, TimeUnit.MILLISECONDS)
            status("complete")
        } catch (_: TimeoutException) {
            status("deadline_reached")
        } catch (error: Exception) {
            status("read_failed").put("causes", causes(error))
        } finally {
            task.cancel(true)
            worker.shutdownNow()
        }
        return result.put("budget_ms", budgetMS).put("sections", JSONObject(partial.get()))
            .put("native_queue_consumed", false).put("native_queue_acknowledged", false)
    }

    fun status(value: String): JSONObject = JSONObject().put("status", value)

    // Native time.Time JSON uses RFC3339Nano. Keep the entire value strict:
    // invalid dates must not acquire a fallback time and match another flow.
    // java.time is unavailable on the supported API 24/25 devices.
    private fun parseNativeTimestamp(value: String): Long? {
        if (value.length !in 20..35) return null
        val fields = nativeTimestamp.matchEntire(value)?.groupValues ?: return null
        val offset = fields[8]
        val offsetMS = if (offset == "Z") 0L else {
            val hours = offset.substring(1, 3).toInt()
            val minutes = offset.substring(4, 6).toInt()
            if (hours > 23 || minutes > 59) return null
            (hours * 60L + minutes) * 60_000L * if (offset[0] == '+') 1 else -1
        }
        val year = fields[1].toInt()
        val calendar = GregorianCalendar(TimeZone.getTimeZone("UTC"), Locale.ROOT).apply {
            // RFC3339 follows the proleptic Gregorian calendar, including dates
            // before the default 1582 cutover. ISO year 0000 is 1 BC.
            gregorianChange = Date(Long.MIN_VALUE)
            isLenient = false
            clear()
            set(Calendar.ERA, if (year == 0) GregorianCalendar.BC else GregorianCalendar.AD)
            set(Calendar.YEAR, if (year == 0) 1 else year)
            set(Calendar.MONTH, fields[2].toInt() - 1)
            set(Calendar.DAY_OF_MONTH, fields[3].toInt())
            set(Calendar.HOUR_OF_DAY, fields[4].toInt())
            set(Calendar.MINUTE, fields[5].toInt())
            set(Calendar.SECOND, fields[6].toInt())
            set(Calendar.MILLISECOND, fields[7].take(3).padEnd(3, '0').toInt())
        }
        return try { calendar.timeInMillis - offsetMS } catch (_: IllegalArgumentException) { null }
    }

    private val nativeTimestamp = Regex("([0-9]{4})-([0-9]{2})-([0-9]{2})T([0-9]{2}):([0-9]{2}):([0-9]{2})(?:\\.([0-9]{1,9}))?(Z|[+-][0-9]{2}:[0-9]{2})")
    private fun sha(bytes: ByteArray): String = MessageDigest.getInstance("SHA-256").digest(bytes).joinToString("") { "%02x".format(it.toInt() and 255) }
    private fun boundedValue(value: Any?): Any? = when (value) {
        is Boolean, is Number -> value
        is String -> value.take(512)
        is JSONArray -> if (value.length() <= 8) JSONArray((0 until value.length()).map { value.optString(it).take(128) }) else null
        else -> null
    }
    private val metadataKeys = setOf("host", "sniffHost", "network", "type", "sourceIP", "sourcePort", "destinationIP", "destinationPort",
        "routeResolutionKind", "routeResolutionMode", "routeOriginalAdapter", "routeRuleFingerprint", "routePlanRecommendedAdapter",
        "routePlanSecondaryAdapter", "routePlanFallbackAdapters", "routePlanWinnerAdapter", "routePlanFailedAdapters", "routePlanIdentity", "routeTransferTrialIdentitySha256",
        "routePlanGeneration", "routeOwnerEpoch", "routeTargetScopeIdentity", "routeTargetScopeEpoch", "routeTargetEpoch", "routeTargetHostSource",
        "routeTargetHostConfidence", "routeTargetDnsValidUntilUnixMs", "routeTargetOriginalIP", "routeTargetDestinationIsFakeIP", "routePlanHedgeDelayMs", "routePlanApplied", "routePlanHedged")
    private val snapshotKeys = setOf("installed", "owner_epoch", "android_network_generation", "content_sha256", "dropped_plan_count", "generation", "graph_sha256",
        "network_context_id", "network_generation", "plan_count", "policy_sha256", "profile_id", "profile_content_sha256", "source_plan_count", "valid_until_unix_ms")
    private val planKeys = setOf("confidence_bps", "constraint_class", "constraint_source", "eligible_candidate_count", "enforcement_mode", "hedge_delay_ms", "reason_code", "valid_until_unix_ms")
}
