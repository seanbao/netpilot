package app.netpilot.android

import app.netpilot.contract.v1.RuntimeTargetRuleExplanation
import app.netpilot.contract.v1.RuntimeTargetRuleShadowRow
import app.netpilot.contract.v1.VerifyRuntimeTargetResponse

/** Read-only rule order. This projection is never consulted by repair admission. */
internal object AndroidTargetRuleExplanationCodec {
    private val hash = Regex("sha256:[a-f0-9]{64}")
    private fun path(value: String) = value.isNotBlank() && value.length <= 512 && value.none { it.code < 32 || it.code == 127 }

    fun decode(f: Map<String, Any?>): RuntimeTargetRuleExplanation {
        val optional = setOf("snapshot_sha256", "configuration_revision", "native_revision", "matched_fingerprint", "original_path")
        f.keysExactly(setOf("status", "reason_code", "matched_index", "later", "total_rules", "complete", "rows_truncated", "captured_at_unix_ms", "valid_until_unix_ms") + optional, optional)
        val out = RuntimeTargetRuleExplanation.newBuilder().setStatus(f.string("status")).setReasonCode(f.string("reason_code"))
            .setSnapshotSha256(f.string("snapshot_sha256")).setConfigurationRevision(f.string("configuration_revision"))
            .setNativeRevision(f.string("native_revision")).setMatchedIndex(f.uint32("matched_index"))
            .setMatchedFingerprint(f.string("matched_fingerprint")).setOriginalPath(f.string("original_path"))
            .setTotalRules(f.uint32("total_rules")).setComplete(f.boolean("complete")).setRowsTruncated(f.boolean("rows_truncated"))
            .setCapturedAtUnixMs(f.int64("captured_at_unix_ms")).setValidUntilUnixMs(f.int64("valid_until_unix_ms"))
        f.array("later", 16).forEach { raw ->
            val row = raw.nativeObject(); row.keysExactly(setOf("index", "fingerprint", "path", "predicate_result"))
            out.addLater(RuntimeTargetRuleShadowRow.newBuilder().setIndex(row.uint32("index")).setFingerprint(row.string("fingerprint"))
                .setPath(row.string("path")).setPredicateResult(row.string("predicate_result")))
        }
        return out.build()
    }

    fun validate(response: VerifyRuntimeTargetResponse) {
        val value = response.ruleExplanation
        require(response.comparisonIdentitySha256.isNotEmpty() && response.disposition == "completed")
        if (value.status == "unavailable") {
            require(value.reasonCode in setOf("rule_context_unavailable", "source_changed_or_expired"))
            require(value.toBuilder().clearStatus().clearReasonCode().build() == RuntimeTargetRuleExplanation.getDefaultInstance())
            return
        }
        require(value.status == "available" && value.reasonCode == "same_match_snapshot" &&
            listOf(value.snapshotSha256, value.configurationRevision, value.nativeRevision, value.matchedFingerprint).all { hash.matches(it) } &&
            value.matchedFingerprint == response.ruleFingerprint && path(value.originalPath) && value.originalPath == response.originalAdapter &&
            value.totalRules in 1..4096 && value.matchedIndex in 0 until value.totalRules && value.laterCount <= 16 &&
            value.capturedAtUnixMs >= response.endedUnixNs / 1_000_000 && value.validUntilUnixMs > value.capturedAtUnixMs &&
            value.validUntilUnixMs - response.endedUnixNs / 1_000_000 <= 120_000)
        value.laterList.forEachIndexed { offset, row ->
            require(row.index == value.matchedIndex + offset + 1 && row.index < value.totalRules && hash.matches(row.fingerprint) && path(row.path) &&
                row.predicateResult in setOf("matches", "does_not_match", "unknown"))
            if (row.predicateResult == "unknown") require(offset == value.laterCount - 1 && !value.complete && !value.rowsTruncated)
        }
        val remaining = value.totalRules - value.matchedIndex - 1
        if (value.rowsTruncated) require(value.laterCount == 16 && remaining > value.laterCount)
        else if (value.complete) require(value.laterCount == remaining)
        else require(value.laterCount > 0 && value.laterList.last().predicateResult == "unknown")
    }
}
