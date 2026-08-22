package app.netpilot.android

import org.json.JSONObject

/** Client observations only. This never declares source/socket joins or routing recovery. */
internal object PublicTransferObservation {
    data class Outcome(val stage: String, val complete: Boolean, val observedBytes: Int?)

    fun validate(client: JSONObject, requestId: String, bodyBytes: Int, bodySHA256: String): Outcome {
        check(client.get("verified_tls") == true && client.get("request_count") == 1)
        check(client.getString("native_flow_ack") == "accepted" && client.getString("http_request_state") == "sent")
        val passed = client.get("passed")
        check(passed is Boolean)
        if (!client.has("status")) {
            check(!passed && client.opt("error") is String && client.getString("error").isNotEmpty())
            check(listOf("content_length", "receipt_header", "observed_bytes", "observed_sha256", "body_complete_unix_ns")
                .none(client::has)) { "Absent HTTP response cannot carry invented body evidence" }
            return Outcome("request_sent_no_valid_http_response", false, null)
        }
        check(client.get("status") == 200 && client.get("content_length") == bodyBytes)
        check(client.getString("receipt_header") == requestId)
        val observed = client.get("observed_bytes")
        check(observed is Int && observed in 0..bodyBytes)
        check(Regex("[0-9a-f]{64}").matches(client.getString("observed_sha256")))
        if (passed) {
            check(observed == bodyBytes && client.getString("observed_sha256") == bodySHA256 && !client.has("error"))
        } else {
            check(observed < bodyBytes && client.opt("error") is String && client.getString("error").isNotEmpty())
        }
        // The Host independently verifies partial hashes against the exact body.
        return Outcome(if (passed) "complete" else "partial_body", passed, observed)
    }
}
