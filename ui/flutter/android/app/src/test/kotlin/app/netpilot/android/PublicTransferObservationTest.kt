package app.netpilot.android

import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Test

class PublicTransferObservationTest {
    private fun read(name: String) = JSONObject(requireNotNull(javaClass.getResourceAsStream("/public_transfer_observation/$name.json"))
        .bufferedReader().use { it.readText() })
    private fun validate(name: String, mutation: (JSONObject) -> Unit = {}): PublicTransferObservation.Outcome {
        val client = read(name)
        val manifest = read(if (name == "partial") "partial-manifest" else "response-manifest")
        val requestId = client.getString("request_path").substringAfterLast('/')
        mutation(client)
        return PublicTransferObservation.validate(client, requestId, manifest.getInt("body_bytes"), manifest.getString("body_sha256"))
    }

    @Test fun `headerless failure does not stop subsequent observation or become a zero byte result`() {
        val values = listOf("complete", "no-response", "complete").map { validate(it) }
        assertEquals(listOf(true, false, true), values.map { it.complete })
        assertEquals("request_sent_no_valid_http_response", values[1].stage)
        assertNull(values[1].observedBytes)
        assertFalse(values.all { it.complete })
    }

    @Test fun `partial and complete bodies remain different outcomes`() {
        assertEquals(PublicTransferObservation.Outcome("partial_body", false, 579584), validate("partial"))
        assertEquals(PublicTransferObservation.Outcome("complete", true, 1048576), validate("complete"))
    }

    @Test fun `missing response cannot gain body evidence or success`() {
        for ((key, value) in listOf("passed" to true, "status" to JSONObject.NULL, "content_length" to 0,
            "receipt_header" to "", "observed_bytes" to 0, "observed_sha256" to "0".repeat(64),
            "body_complete_unix_ns" to 1, "error" to "", "error" to JSONObject.NULL)) {
            assertThrows(key, IllegalStateException::class.java) { validate("no-response") { it.put(key, value) } }
        }
    }

    @Test fun `unbound or duplicate requests cannot masquerade as transfer outcomes`() {
        for (name in listOf("complete", "partial", "no-response")) {
            for ((key, value) in listOf("verified_tls" to false, "verified_tls" to "true", "request_count" to 2,
                "request_count" to true, "http_request_state" to "not_started", "native_flow_ack" to "invalid", "passed" to "false")) {
                assertThrows("$name $key", IllegalStateException::class.java) { validate(name) { it.put(key, value) } }
            }
        }
    }

    @Test fun `completed response still requires exact body and receipt contract`() {
        for ((key, value) in listOf("observed_sha256" to "0".repeat(64), "receipt_header" to "other", "observed_bytes" to 2,
            "content_length" to 0, "status" to 302, "error" to "body failure")) {
            assertThrows(key, IllegalStateException::class.java) { validate("complete") { it.put(key, value) } }
        }
        assertThrows(IllegalStateException::class.java) { validate("partial") { it.put("passed", true) } }
    }
}
