package app.netpilot.android

import app.netpilot.contract.v1.RuntimeTargetRuleExplanation
import app.netpilot.contract.v1.VerifyRuntimeTargetResponse
import org.junit.Assert.*
import org.junit.Test

class AndroidTargetRuleExplanationCodecTest {
    @Test fun `native order is typed and unknown barrier cannot be skipped`() {
        val value = AndroidTargetRuleExplanationCodec.decode(BoundedNativeJSON(json()).objectValue())
        val response = response(value)
        AndroidTargetRuleExplanationCodec.validate(response)
        assertEquals(1, value.laterList.first().index)
        assertEquals("unknown", value.laterList.last().predicateResult)
        val invalid = listOf(
            value.toBuilder().setComplete(true), value.toBuilder().setRowsTruncated(true),
            value.toBuilder().setMatchedIndex(1), value.toBuilder().setOriginalPath("DIRECT"),
            value.toBuilder().setValidUntilUnixMs(121001),
            value.toBuilder().setLater(0, value.laterList.first().toBuilder().setPredicateResult("unknown")),
            value.toBuilder().setLater(0, value.laterList.first().toBuilder().setIndex(2)),
        )
        invalid.forEach { candidate ->
            assertThrows(IllegalArgumentException::class.java) { AndroidTargetRuleExplanationCodec.validate(response(candidate.build())) }
        }
        assertThrows(IllegalArgumentException::class.java) { AndroidTargetRuleExplanationCodec.validate(response.toBuilder().clearComparisonIdentitySha256().build()) }
        assertThrows(IllegalArgumentException::class.java) { AndroidTargetRuleExplanationCodec.decode(BoundedNativeJSON(json().replace("\"predicate_result\":\"matches\"", "\"predicate_result\":\"matches\",\"executed\":true")).objectValue()) }
    }

    @Test fun `unavailable explanation cannot retain apparently current rows`() {
        val unavailable = RuntimeTargetRuleExplanation.newBuilder().setStatus("unavailable").setReasonCode("source_changed_or_expired").build()
        AndroidTargetRuleExplanationCodec.validate(response(unavailable))
        val row = AndroidTargetRuleExplanationCodec.decode(BoundedNativeJSON(json()).objectValue()).laterList.first()
        assertThrows(IllegalArgumentException::class.java) { AndroidTargetRuleExplanationCodec.validate(response(unavailable.toBuilder().addLater(row).build())) }
    }

    private fun response(value: RuntimeTargetRuleExplanation) = VerifyRuntimeTargetResponse.newBuilder().setDisposition("completed")
        .setComparisonIdentitySha256("sha256:${"a".repeat(64)}").setRuleFingerprint("sha256:${"c".repeat(64)}")
        .setOriginalAdapter("AUTO").setEndedUnixNs(1_000_000_000).setRuleExplanation(value).build()

    private fun json() = """{"status":"available","reason_code":"same_match_snapshot","snapshot_sha256":"sha256:${"a".repeat(64)}","configuration_revision":"sha256:${"b".repeat(64)}","native_revision":"sha256:${"d".repeat(64)}","matched_index":0,"matched_fingerprint":"sha256:${"c".repeat(64)}","original_path":"AUTO","total_rules":5,"complete":false,"rows_truncated":false,"captured_at_unix_ms":1001,"valid_until_unix_ms":60000,"later":[{"index":1,"fingerprint":"sha256:${"e".repeat(64)}","path":"DIRECT","predicate_result":"matches"},{"index":2,"fingerprint":"sha256:${"f".repeat(64)}","path":"DIRECT","predicate_result":"unknown"}]}"""
}
