package app.netpilot.android

import java.io.EOFException
import java.time.Instant
import java.util.concurrent.CountDownLatch
import javax.net.ssl.SSLHandshakeException
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Test

class AndroidTargetFailureEvidenceTest {
    private val scope = AndroidTargetFailureEvidence.Scope("alpha.business.run.targetlab.test", 443, 41504, "owner-one", "profile-one", "sha256:profile", 1000, 4000)
    private fun connection(host: String = scope.host, port: Int = scope.localPort, owner: String = scope.owner, start: Long = 2000): JSONObject =
        JSONObject().put("id", "connection-one").put("start", Instant.ofEpochMilli(start).toString()).put("closedAt", Instant.ofEpochMilli(3500).toString())
            .put("rule", "Match").put("rulePayload", "").put("chains", JSONArray(listOf("TargetLabProxy")))
            .put("metadata", JSONObject().put("host", host).put("sourcePort", port).put("destinationPort", 443)
                .put("routeOwnerEpoch", owner).put("routeOriginalAdapter", "TargetLabProxy").put("routePlanApplied", false)
                .put("processPath", "/private/another-app").put("secret", "do-not-copy"))

    @Test fun `confirmed TCP sniff matches its logical target and preserves original native metadata`() {
        val item = connection(host = "beta.example")
        val metadata = item.getJSONObject("metadata").put("network", "tcp")
            .put("sniffHost", " ${scope.host} ").put("routeTargetHostSource", "sniffed")
            .put("routeTargetHostConfidence", "observed").put("destinationIP", "8.8.8.8")
        val raw = JSONObject().put("connections", JSONArray().put(item)).toString()
        val result = AndroidTargetFailureEvidence.connections(raw, scope, true)
        assertEquals("captured", result.getString("status"))
        val retained = result.getJSONArray("matches").getJSONObject(0).getJSONObject("metadata")
        assertEquals("beta.example", retained.getString("host"))
        assertEquals(" ${scope.host} ", retained.getString("sniffHost"))
        assertEquals("8.8.8.8", retained.getString("destinationIP"))
        assertEquals("beta.example", metadata.getString("host"))
        assertEquals("no_retained_matching_connection", AndroidTargetFailureEvidence.connections(raw, scope.copy(host = "beta.example"), true).getString("status"))
    }

    @Test fun `unconfirmed UDP DNS conflicted blank and raw fake sniff labels cannot match another target`() {
        val metadataCases = listOf(
            JSONObject().put("network", "udp").put("routeTargetHostSource", "sniffed").put("routeTargetHostConfidence", "observed"),
            JSONObject().put("network", "tcp").put("routeTargetHostSource", "dns").put("routeTargetHostConfidence", "observed"),
            JSONObject().put("network", "tcp").put("routeTargetHostSource", "sniffed").put("routeTargetHostConfidence", "conflicted"),
            JSONObject().put("network", "tcp"),
        ).map { it.put("sniffHost", scope.host) } + listOf("", " ", 123, JSONObject(), JSONObject.NULL).map {
            JSONObject().put("network", "tcp").put("routeTargetHostSource", "sniffed")
                .put("routeTargetHostConfidence", "observed").put("sniffHost", it)
        }
        for (candidate in metadataCases) {
            val item = connection(host = "beta.example")
            val metadata = item.getJSONObject("metadata")
            for (key in candidate.keys()) metadata.put(key, candidate.get(key))
            val raw = JSONObject().put("connections", JSONArray().put(item)).toString()
            val result = AndroidTargetFailureEvidence.connections(raw, scope, true)
            assertEquals("no_retained_matching_connection", result.getString("status"))
            assertEquals(0, result.getJSONArray("matches").length())
            assertEquals("captured", AndroidTargetFailureEvidence.connections(raw, scope.copy(host = "beta.example"), true).getString("status"))
        }
    }

    @Test fun `failed socket evidence excludes other target port owner and time window`() {
        val input = JSONObject().put("connections", JSONArray(listOf(connection(), connection(host = "private.example"),
            connection(port = 41505), connection(owner = "old-owner"), connection(start = 8000))))
        val result = AndroidTargetFailureEvidence.connections(input.toString(), scope, true)
        assertEquals("captured", result.getString("status"))
        val rows = result.getJSONArray("matches")
        assertEquals(1, rows.length())
        assertEquals("recently_closed", rows.getJSONObject(0).getString("state"))
        assertEquals(false, rows.getJSONObject(0).getJSONObject("metadata").getBoolean("routePlanApplied"))
        assertFalse(result.toString().contains("private"))
        assertFalse(result.toString().contains("do-not-copy"))
        assertEquals("not_exposed_by_current_native_api", rows.getJSONObject(0).getString("plan_skip_reason"))
    }
    @Test fun `native nanosecond timestamps correlate at exact millisecond window boundaries`() {
        val timestamps = listOf("1970-01-01T00:00:02Z", "2026-09-10T03:04:05Z",
            "2026-09-10T11:04:05.123456789+08:00", "2026-09-09T23:34:05.123456789-03:30",
            "1969-12-31T23:59:59.999999999Z", "0000-02-29T00:00:00Z",
            "1500-03-01T00:00:00Z", "1582-10-10T00:00:00Z", "2000-02-29T00:00:00Z",
            "9999-12-31T23:59:59.999999999Z") + (1..9).map {
            "2026-09-10T03:04:05.${"123456789".take(it)}Z"
        }
        for (timestamp in timestamps) {
            assertTimestampCorrelation(timestamp, Instant.parse(timestamp).toEpochMilli())
        }
        // RFC3339 permits offsets beyond java.time.ZoneOffset's 18-hour limit.
        assertTimestampCorrelation("1970-01-01T23:59:02+23:59", 2000)
        assertTimestampCorrelation("1969-12-31T00:01:02-23:59", 2000)
        assertTimestampCorrelation("0000-01-01T00:00:00+23:59", Instant.parse("0000-01-01T00:00:00Z").toEpochMilli() - 86_340_000)
        assertTimestampCorrelation("9999-12-31T23:59:59-23:59", Instant.parse("9999-12-31T23:59:59Z").toEpochMilli() + 86_340_000)
    }

    @Test fun `malformed and impossible native dates never borrow the application flow time`() {
        val timestamp = "2026-09-10T03:04:05.123Z"
        val expected = Instant.parse(timestamp).toEpochMilli()
        val invalid = listOf("", " $timestamp", "$timestamp ", "$timestamp\n", "$timestamp trailing-data",
            timestamp.removeSuffix("Z"), "2026-09-10T03:04:05,123Z", "2026-09-10T03:04:05.Z",
            "2026-09-10T03:04:05.1234567890Z", "２０２６-09-10T03:04:05Z", "-001-09-10T03:04:05Z")
        for (value in invalid) assertNoTimestampCorrelation(value, expected)
        for ((value, normalized) in listOf(
            "2025-02-29T00:00:00Z" to "2025-03-01T00:00:00Z",
            "1500-02-29T00:00:00Z" to "1500-03-01T00:00:00Z",
            "2026-13-01T00:00:00Z" to "2027-01-01T00:00:00Z",
            "2026-01-32T00:00:00Z" to "2026-02-01T00:00:00Z",
            "2026-09-10T24:00:00Z" to "2026-09-11T00:00:00Z",
            "2026-09-10T03:60:00Z" to "2026-09-10T04:00:00Z",
            "2026-09-10T03:04:60Z" to "2026-09-10T03:05:00Z",
            "2026-09-10T03:04:05+24:00" to "2026-09-09T03:04:05Z",
            "2026-09-10T03:04:05+00:60" to "2026-09-10T02:04:05Z",
            "2026-09-10T03:04:05+0800" to "2026-09-09T19:04:05Z",
            "2026-09-10T03:04:05+08:00junk" to "2026-09-09T19:04:05Z",
            "2026-00-10T03:04:05Z" to "2025-12-10T03:04:05Z",
            "2026-09-00T03:04:05Z" to "2026-08-31T03:04:05Z",
            "10000-09-10T03:04:05Z" to "+10000-09-10T03:04:05Z",
        )) assertNoTimestampCorrelation(value, Instant.parse(normalized).toEpochMilli())
    }

    @Test fun `an invalid tracker timestamp does not discard another correctly correlated connection`() {
        val raw = JSONObject().put("connections", JSONArray(listOf(
            connection().put("id", "malformed").put("start", "1970-01-01T00:00:02Zjunk"),
            connection().put("id", "valid").put("start", "1970-01-01T08:00:02.000000001+08:00"),
        )))
        val result = AndroidTargetFailureEvidence.connections(raw.toString(), scope, true)
        assertEquals("captured", result.getString("status"))
        assertEquals(1, result.getJSONArray("matches").length())
        assertEquals("valid", result.getJSONArray("matches").getJSONObject(0).getString("id"))
    }

    private fun assertTimestampCorrelation(timestamp: String, expected: Long) {
        // The two real zero-duration observation windows meet at this exact
        // millisecond. Rounding/truncation or timezone errors fail one side.
        for (observed in listOf(expected - 250, expected + 250)) {
            val window = scope.copy(startedMS = observed, endedMS = observed)
            val raw = JSONObject().put("connections", JSONArray(listOf(connection().put("start", timestamp))))
            val result = AndroidTargetFailureEvidence.connections(raw.toString(), window, true)
            assertEquals(timestamp, "captured", result.getString("status"))
            assertEquals(timestamp, 1, result.getJSONArray("matches").length())
            assertEquals(timestamp, result.getJSONArray("matches").getJSONObject(0).getString("start"))
        }
        assertNoTimestampCorrelation(timestamp, expected + 251)
    }

    private fun assertNoTimestampCorrelation(timestamp: String, observed: Long) {
        val raw = JSONObject().put("connections", JSONArray(listOf(connection().put("start", timestamp))))
        val result = AndroidTargetFailureEvidence.connections(raw.toString(), scope.copy(startedMS = observed, endedMS = observed), true)
        assertEquals(timestamp, "no_retained_matching_connection", result.getString("status"))
        assertEquals(timestamp, 0, result.getJSONArray("matches").length())
        assertFalse(result.has("success"))
    }
    @Test fun `missing owner metadata uses explicit authority fence rather than inventing an owner`() {
        val input = JSONObject().put("connections", JSONArray(listOf(connection(owner = ""))))
        assertEquals("owner_changed", AndroidTargetFailureEvidence.connections(input.toString(), scope, false).getString("status"))
        val result = AndroidTargetFailureEvidence.connections(input.toString(), scope, true)
        assertEquals("not_exposed", result.getJSONArray("matches").getJSONObject(0).getString("flow_owner_field"))
        assertFalse(result.has("success"))
    }
    @Test fun `absent and oversized flow snapshots never become HTTP or negative path proof`() {
        val empty = AndroidTargetFailureEvidence.connections("{\"connections\":[]}", scope, true)
        assertEquals("no_retained_matching_connection", empty.getString("status"))
        assertFalse(empty.has("http_status"))
        assertFalse(empty.has("success"))
        assertEquals("native_snapshot_oversized", AndroidTargetFailureEvidence.connections("x".repeat(2 * 1024 * 1024 + 1), scope, true).getString("status"))
    }
    @Test fun `native nil tracker slice is empty evidence while malformed values are rejected`() {
        val empty = AndroidTargetFailureEvidence.connections("{\"connections\":null}", scope, true)
        assertEquals("no_retained_matching_connection", empty.getString("status"))
        assertEquals(0, empty.getJSONArray("matches").length())
        assertTrue(empty.getString("absent_reason").startsWith("absence_does_not_prove"))
        for (value in listOf("{}", "false", "\"null\"", "0")) {
            val result = AndroidTargetFailureEvidence.connections("{\"connections\":$value}", scope, true)
            assertEquals("native_snapshot_invalid_connections", result.getString("status"))
            assertFalse(result.has("matches"))
        }
    }
    @Test fun `snapshot rejects foreign source and labels installed plan as non-connection proof`() {
        val raw = JSONObject().put("installed", true).put("owner_epoch", scope.owner).put("profile_id", scope.profile)
            .put("profile_content_sha256", scope.profileContentSHA).put("generation", 173)
            .put("default_plan", JSONObject().put("reason_code", "preference_tie_break").put("primary", JSONObject().put("type", "direct").put("name", "")))
            .put("secret", "do-not-copy")
        val result = AndroidTargetFailureEvidence.snapshot(raw.toString(), scope, true)
        assertEquals("captured", result.getString("status"))
        assertTrue(result.getString("evidence_scope").contains("not_proof"))
        assertFalse(result.toString().contains("secret"))
        raw.put("owner_epoch", "replacement")
        assertEquals("source_changed", AndroidTargetFailureEvidence.snapshot(raw.toString(), scope, true).getString("status"))
    }
    @Test fun `TLS handshake failure preserves nested cause without calling it certificate rejection or copying peer text`() {
        val error = SSLHandshakeException("SSL handshake aborted for private.example/token-secret")
        error.initCause(EOFException("Connection closed by peer private.example"))
        val evidence = AndroidTargetFailureEvidence.causes(error)
        assertEquals(2, evidence.length())
        assertEquals("javax.net.ssl.SSLHandshakeException", evidence.getJSONObject(0).getString("type"))
        assertEquals("peer_closed_message", evidence.getJSONObject(1).getString("message_hint"))
        assertFalse(evidence.toString().contains("private.example"))
        assertFalse(evidence.toString().contains("token-secret"))
        assertFalse(evidence.toString().contains("certificate_rejected"))
    }
    @Test fun `diagnostic deadline returns partial read state and leaves no synthetic success`() {
        val never = CountDownLatch(1)
        val result = AndroidTargetFailureEvidence.boundedRead(250) { publish, _ ->
            publish("native_snapshot", AndroidTargetFailureEvidence.status("captured"))
            publish("core_target_read", AndroidTargetFailureEvidence.status("read_started"))
            never.await()
        }
        assertEquals("deadline_reached", result.getString("status"))
        assertEquals("captured", result.getJSONObject("sections").getJSONObject("native_snapshot").getString("status"))
        assertEquals("read_started", result.getJSONObject("sections").getJSONObject("core_target_read").getString("status"))
        assertFalse(result.getBoolean("native_queue_consumed"))
        assertFalse(result.has("success"))
    }
    @Test fun `oversized diagnostic section is explicit and never drops into a successful-looking record`() {
        val result = AndroidTargetFailureEvidence.boundedRead { publish, _ ->
            publish("core_target_read", JSONObject().put("oversized", "x".repeat(170 * 1024)))
        }
        assertEquals("section_byte_budget_exceeded", result.getJSONObject("sections").getJSONObject("core_target_read").getString("status"))
        assertTrue(result.toString().toByteArray().size < 1024)
        assertFalse(result.has("success"))
    }
    @Test fun `aggregate limit includes the size of an overflow marker`() {
        val result = AndroidTargetFailureEvidence.boundedRead { publish, _ ->
            publish("first", JSONObject().put("retained", "x".repeat(160 * 1024 - 50)))
            publish("second", JSONObject().put("oversized", "x".repeat(170 * 1024)))
        }
        assertEquals("aggregate_byte_budget_exceeded", result.getJSONObject("sections").getJSONObject("collector").getString("status"))
        assertTrue(result.getJSONObject("sections").toString().toByteArray().size <= 160 * 1024)
    }

}
