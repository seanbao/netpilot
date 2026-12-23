package app.netpilot.android

import app.netpilot.contract.v1.*

/** Detached record-bound facts; no status or byte counter is execution permission. */
internal object AndroidScopedTransferValidation {
    private val hash = Regex("sha256:[0-9a-f]{64}")
    private val states = setOf("no_qualified_samples", "collecting", "trial_issued", "trial_expired",
        "trial_stopped", "incomparable", "comparison_ready", "preference_retired", "expired")
    private val bases = setOf("fixed_path", "only_eligible_path", "highest_weighted_score",
        "preference_tie_break", "previous_plan_hysteresis", "original_rule_preferred",
        "short_connection_exploration", "post_hello_reply_preferred", "interaction_history_preferred", "target_transfer_preferred", "transfer_consistency_preferred", "transfer_baseline_retained", "transfer_trial_collecting", "transfer_baseline_collecting", "transfer_trial_ended")
    private val lanes = setOf("rank_selected", "ordered_prebusiness_fallback", "trial_candidate", "trial_restore_baseline", "tls_hello_race")
    private fun check(value: Boolean, field: String) {
        if (!value) throw AndroidControlV1ProviderDataException("enhancement_target_cache.transfer.$field",
            "scoped source, transport facts or current observation is malformed")
    }
    private fun text(value: String, limit: Int = 256): Boolean = value.isNotEmpty() && value == value.trim() &&
        value.toByteArray(Charsets.UTF_8).size <= limit && value.none(Char::isISOControl)
    private fun time(value: Long): Boolean = value in 0..8_640_000_000_000_000L
    private fun optionalHash(value: String): Boolean = value.isEmpty() || hash.matches(value)
    private fun chain(value: List<String>): Boolean = value.size <= 8 && value.all { text(it) }

    fun source(v: RuntimeEnhancementTargetCacheSource) {
        check(text(v.configurationRevision) && hash.matches(v.catalogIdentitySha256) &&
            hash.matches(v.recordSha256) && hash.matches(v.scopeSha256) && text(v.ruleSpace) &&
            text(v.ruleFingerprint) && text(v.originalAdapter) && text(v.networkContextId) &&
            text(v.dnsContextId) && v.hasPublication(), "source")
        val p = v.publication
        check(text(p.ownerEpoch) && hash.matches(p.artifactSha256) && p.nativeEpoch != 0L &&
            text(p.ruleRevision) && text(p.proxyRevision), "publication")
    }

    // Core can seal a TCP transfer below three seconds only after a clean
    // close and at least 8 MiB. The duration summary truncates milliseconds.
    private fun validDuration(v: RuntimeEnhancementTargetTransferPathSummary): Boolean {
        val ms = v.minSampleDurationMs
        return ms >= 3000L || ms >= 2000L && v.upperBytesPerSecond >= (8L shl 20) * 1000 / (ms + 1)
    }

    private fun path(v: RuntimeEnhancementTargetTransferPathSummary, capturedAt: Long?) {
        check(v.identityKind == "scoped_branch" && text(v.candidateIdentity) &&
            v.direction in setOf("direct", "proxy") && v.sampleCount in 1..24 &&
            v.trialSampleCount in 0..v.sampleCount && v.lowerBytesPerSecond > 0 &&
            v.upperBytesPerSecond >= v.lowerBytesPerSecond && v.upperBytesPerSecond <= (1L shl 50) && time(v.firstObservedUnixMs) &&
            v.firstObservedUnixMs > 0 && v.lastObservedUnixMs >= v.firstObservedUnixMs &&
            time(v.lastObservedUnixMs) && (capturedAt == null || v.lastObservedUnixMs <= capturedAt) && validDuration(v) &&
            v.maxSampleDurationMs >= v.minSampleDurationMs && chain(v.adapterChainList) &&
            (v.requestedAddress.isEmpty() || text(v.requestedAddress, 64)) && (!v.consistentIdentity || v.adapterChainCount > 0), "path")
    }

    private fun current(v: RuntimeEnhancementTargetTransferCurrent, trial: RuntimeEnhancementTargetTransferTrialSummary?, capturedAt: Long?) {
        check(time(v.observedAtUnixMs) && v.observedAtUnixMs > 0 &&
            (capturedAt == null || v.observedAtUnixMs == capturedAt), "current.observed")
        if (!v.hasTrial()) return
        val b = v.trial
        check(trial != null && b.identitySha256 == trial.identitySha256 &&
            hash.matches(b.identitySha256) && time(b.observedAtUnixMs) && b.observedAtUnixMs > 0 &&
            (capturedAt == null || b.observedAtUnixMs in (capturedAt - 1000)..(capturedAt + 1000)), "current.trial")
        val known = listOf(b.hasUsedConnections(), b.hasActiveConnections(), b.hasRemainingConnections())
        check(known.all { it } || known.none { it }, "current.budget.presence")
        if (known.all { it }) {
            check(b.hasRetired() && b.usedConnections in 0..trial!!.maxNewConnections &&
                b.activeConnections in 0..trial.maxConcurrentConnections &&
                b.activeConnections <= b.usedConnections && b.remainingConnections in 0..trial.maxNewConnections &&
                b.usedConnections.toLong() + b.remainingConnections <= trial.maxNewConnections.toLong() &&
                (!b.retired || b.remainingConnections == 0), "current.budget")
        }
    }

    private fun sameIdentity(a: RuntimeEnhancementTargetTransferPathSummary, b: RuntimeEnhancementTargetTransferPathSummary): Boolean =
        a.candidateIdentity == b.candidateIdentity && a.consistentIdentity && b.consistentIdentity &&
        a.direction == b.direction && a.adapterChainList == b.adapterChainList &&
        a.requestedAddress == b.requestedAddress && a.destinationIsFakeIp == b.destinationIsFakeIp

    private fun requestedRelation(paths: List<RuntimeEnhancementTargetTransferPathSummary>): String =
        if (paths.any { it.requestedAddress.isEmpty() || it.destinationIsFakeIp }) "unobserved"
        else if (paths[0].requestedAddress == paths[1].requestedAddress) "same" else "changed"

    private fun reviews(v: RuntimeEnhancementTargetTransferEvidence) {
        if (v.state == "comparison_ready") check(v.comparisonIdentitySha256.isNotEmpty() &&
            v.reviewPathsList.all { it.sampleCount < 3 } && !v.hasReviewContinuation(), "review.partial")
        if (v.state == "preference_retired") {
            check(v.hasTrial() && v.hasWithdrawal() && v.reviewPathsCount > 0, "review.retired")
            for (r in v.reviewPathsList) {
                val original = v.pathsList.singleOrNull { it.candidateIdentity == r.candidateIdentity }
                check(r.sampleCount == 3 && r.trialSampleCount == 0 && original != null &&
                    sameIdentity(r, original) && r.firstObservedUnixMs > original.lastObservedUnixMs &&
                    r.lastObservedUnixMs <= v.withdrawal.observedAtUnixMs, "review.identity")
                if (v.withdrawal.reasonCode == "rate_advantage_lost") {
                    val otherId = when (r.candidateIdentity) {
                        v.trial.baselineIdentity -> v.trial.candidateIdentity
                        v.trial.candidateIdentity -> v.trial.baselineIdentity
                        else -> null
                    }
                    val other = v.pathsList.singleOrNull { it.candidateIdentity == otherId }
                    check(original != null && original.sampleCount >= 3 && other != null && other.sampleCount >= 3 &&
                        other.consistentIdentity &&
                        (original.lowerBytesPerSecond > other.upperBytesPerSecond && r.upperBytesPerSecond <= other.upperBytesPerSecond ||
                            original.upperBytesPerSecond < other.lowerBytesPerSecond && r.lowerBytesPerSecond >= other.lowerBytesPerSecond),
                        "review.adverse")
                }
            }
        }
        if (!v.hasReviewContinuation()) return
        val c = v.reviewContinuation
        check(v.state == "preference_retired" && v.hasTrial() && c.validUntilUnixMs == v.validUntilUnixMs &&
            c.firstRetiredAtUnixMs > v.createdAtUnixMs && c.firstRetiredAtUnixMs < c.validUntilUnixMs &&
            c.latestCount == 2 && c.latestList.map { it.path.candidateIdentity }.distinct().size == 2 &&
            c.latestList.any { it.sealedGeneration == c.generation }, "review.continuation")
        for (g in c.latestList) {
            check(g.path.sampleCount == 3 && g.sealedGeneration <= c.generation && when (g.source) {
                "initial_baseline", "initial_trial" -> g.sealedGeneration == 0
                "first_review" -> g.sealedGeneration == 1
                "ordinary_review" -> g.sealedGeneration >= 2
                else -> false
            }, "review.cohort_generation")
            val original = v.pathsList.singleOrNull { it.candidateIdentity == g.path.candidateIdentity }
            check(original != null && sameIdentity(g.path, original), "review.cohort_identity")
            when (g.source) {
                "ordinary_review" -> check(g.path.trialSampleCount == 0 && g.path.firstObservedUnixMs > c.firstRetiredAtUnixMs, "review.ordinary")
                "first_review" -> check(g.path == v.reviewPathsList.singleOrNull { it.candidateIdentity == g.path.candidateIdentity }, "review.first")
                else -> check(g.path == original && g.path.candidateIdentity ==
                    if (g.source == "initial_baseline") v.trial.baselineIdentity else v.trial.candidateIdentity, "review.initial")
            }
        }
        for (p in c.pendingList) {
            val previous = c.latestList.singleOrNull { it.path.candidateIdentity == p.candidateIdentity }
            check(p.sampleCount in 1..2 && p.trialSampleCount == 0 && previous != null &&
                sameIdentity(p, previous.path) && p.firstObservedUnixMs > previous.path.lastObservedUnixMs, "review.pending")
        }
        if (c.phase == "comparison_ready") check(hash.matches(c.currentComparisonIdentitySha256) &&
            c.comparisonValidUntilUnixMs > c.firstRetiredAtUnixMs && c.comparisonValidUntilUnixMs <= c.validUntilUnixMs &&
            c.requestedDestinationRelation == requestedRelation(c.latestList.map { it.path }), "review.comparison")
        if (c.lastWithdrawalIdentitySha256.isNotEmpty() || c.lastWithdrawalGeneration != 0 || c.lastWithdrawalAtUnixMs != 0L)
            check(hash.matches(c.lastWithdrawalIdentitySha256) && c.lastWithdrawalIdentitySha256 != c.currentComparisonIdentitySha256 &&
                c.lastWithdrawalGeneration in 1 until c.generation && c.lastWithdrawalAtUnixMs >= c.firstRetiredAtUnixMs &&
                c.lastWithdrawalAtUnixMs < c.validUntilUnixMs, "review.withdrawal")
    }

    fun transfer(v: RuntimeEnhancementTargetTransferEvidence, capturedAt: Long? = null, protocol: String = "tcp") {
        check(protocol in setOf("tcp", "udp"), "protocol")
        val udpReasons = setOf("udp_upload_dominant", "quic_initial_timeout")
        if (protocol == "udp") {
            check(v.state in setOf("collecting", "comparison_ready", "preference_retired") &&
                !v.hasTrial() && !v.hasReviewContinuation() && v.reviewPathsCount == 0 && v.adoptionsCount == 0 &&
                !v.current.hasTrial() && v.pathsList.all { it.sampleCount in 1..3 && it.trialSampleCount == 0 &&
                    it.minSampleDurationMs >= 3000 && it.minSampleDurationMs % 1000 == 0L &&
                    it.maxSampleDurationMs % 1000 == 0L && it.maxSampleDurationMs <= 8000 } &&
                (v.state == "preference_retired") == v.hasWithdrawal() &&
                (v.state == "comparison_ready") == v.comparisonIdentitySha256.isNotEmpty() &&
                (v.state != "collecting" || v.pathsCount > 0) &&
                (!v.hasWithdrawal() || v.withdrawal.reasonCode in udpReasons && text(v.withdrawal.attemptId) &&
                    v.withdrawal.observedAtUnixMs in v.createdAtUnixMs until v.validUntilUnixMs), "udp")
        } else check(v.withdrawal.reasonCode !in udpReasons, "tcp.withdrawal")
        check(capturedAt == null || time(capturedAt) && capturedAt > 0, "captured_time")
        check(v.historicalOnly && v.state in states && v.createdAtUnixMs > 0 &&
            time(v.createdAtUnixMs) && (capturedAt == null || v.createdAtUnixMs <= capturedAt) &&
            v.validUntilUnixMs > v.createdAtUnixMs && time(v.validUntilUnixMs) &&
            optionalHash(v.comparisonIdentitySha256) && v.pathsCount <= 8 && v.reviewPathsCount <= 2 &&
            v.adoptionsCount <= 16 && v.requestedDestinationRelation in setOf("", "same", "changed", "unobserved"), "history")
        check(v.pathsList.map { it.candidateIdentity }.distinct().size == v.pathsCount &&
            v.reviewPathsList.map { it.candidateIdentity }.distinct().size == v.reviewPathsCount, "path.unique")
        (v.pathsList + v.reviewPathsList).forEach { path(it, capturedAt) }
        if (v.state == "collecting") check(!v.hasTrial(), "collecting.trial")
        if (v.state in setOf("trial_issued", "trial_expired") && v.pathsCount == 1) check(v.hasTrial() &&
            v.getPaths(0).candidateIdentity == v.trial.baselineIdentity && v.getPaths(0).trialSampleCount == 0, "trial.baseline")
        if (v.state == "no_qualified_samples") check(v.pathsCount == 0 && !v.hasTrial() &&
            v.comparisonIdentitySha256.isEmpty() && v.adoptionsCount > 0, "no_samples")
        if (v.state == "comparison_ready") check(hash.matches(v.comparisonIdentitySha256) &&
            v.requestedDestinationRelation.isNotEmpty(), "comparison")
        if (v.hasTrial()) {
            val t = v.trial
            check(hash.matches(t.identitySha256) && hash.matches(t.decisionTrialIdentitySha256) &&
                text(t.baselineIdentity) && text(t.candidateIdentity) && t.baselineIdentity != t.candidateIdentity &&
                time(t.issuedAtUnixMs) && t.issuedAtUnixMs > 0 && (capturedAt == null || t.issuedAtUnixMs <= capturedAt) &&
                t.validUntilUnixMs > t.issuedAtUnixMs &&
                time(t.validUntilUnixMs) && t.maxNewConnections in 1..3 && t.maxConcurrentConnections == 1 &&
                t.dialTimeoutMs in 1..2000, "trial")
        }
        if (v.state == "trial_stopped") {
            check(v.hasTrial() && v.pathsList.any { it.candidateIdentity == v.trial.baselineIdentity && it.sampleCount >= 3 } &&
                v.reviewPathsCount == 0 && !v.hasReviewContinuation() && v.hasWithdrawal(), "stopped.completeness")
        }
        // A stopped exploration can retain an earlier completed comparison,
        // but a lone baseline cannot invent one merely by supplying a hash.
        if (v.comparisonIdentitySha256.isNotEmpty()) check(v.requestedDestinationRelation.isNotEmpty() &&
            v.pathsList.count { it.sampleCount >= 3 } >= 2, "comparison.cohorts")
        if (v.hasWithdrawal()) {
            val w = v.withdrawal
            check(text(w.reasonCode) && time(w.observedAtUnixMs) && w.observedAtUnixMs > 0 &&
                (capturedAt == null || w.observedAtUnixMs <= capturedAt) &&
                (w.attemptId.isEmpty() || text(w.attemptId)) && optionalHash(w.comparisonIdentitySha256), "withdrawal")
        }
        if (v.hasReviewContinuation()) {
            val c = v.reviewContinuation
            check(c.generation > 0 && c.phase in setOf("collecting", "comparison_ready", "incomparable", "expired") &&
                optionalHash(c.currentComparisonIdentitySha256) && c.requestedDestinationRelation in setOf("", "same", "changed", "unobserved") &&
                listOf(c.firstRetiredAtUnixMs, c.validUntilUnixMs, c.comparisonValidUntilUnixMs, c.lastWithdrawalAtUnixMs).all(::time) &&
                c.latestCount <= 2 && c.pendingCount <= 8 && optionalHash(c.lastWithdrawalIdentitySha256), "continuation")
            c.latestList.forEach { row ->
                check(row.source in setOf("initial_baseline", "initial_trial", "first_review", "ordinary_review") && row.hasPath(), "cohort")
                path(row.path, capturedAt)
            }
            c.pendingList.forEach { path(it, capturedAt) }
        }
        if (protocol == "tcp") reviews(v)
        check(v.adoptionsList.map { it.attemptId }.distinct().size == v.adoptionsCount, "adoption.unique")
        v.adoptionsList.forEach { a ->
            check(text(a.attemptId) && text(a.candidateIdentity) && time(a.observedAtUnixMs) && a.observedAtUnixMs > 0 &&
                (capturedAt == null || a.observedAtUnixMs <= capturedAt) &&
                a.stage in setOf("adapter_error", "adapter_return", "transport_opened", "transport_progress", "transport_closed") &&
                a.hasSelection() && chain(a.adapterChainList), "adoption")
            val s = a.selection
            check(s.rankBasis in bases && s.actualAttemptLane in lanes && text(s.selectedCandidateIdentity) &&
                optionalHash(s.comparisonIdentitySha256) && optionalHash(s.trialIdentitySha256), "selection")
            if (s.actualAttemptLane == "tls_hello_race") check(s.comparisonIdentitySha256.isEmpty() && s.trialIdentitySha256.isEmpty() && s.selectedCandidateIdentity == a.candidateIdentity, "race_actor")
            if (s.actualAttemptLane == "rank_selected") check(s.selectedCandidateIdentity == a.candidateIdentity, "actual_rank_actor")
            if (s.comparisonIdentitySha256.isNotEmpty()) check(s.rankBasis in setOf("target_transfer_preferred", "transfer_consistency_preferred", "transfer_baseline_retained") &&
                s.actualAttemptLane == "rank_selected" && s.selectedCandidateIdentity == a.candidateIdentity, "comparison_actor")
            if (s.actualAttemptLane in setOf("trial_candidate", "trial_restore_baseline"))
                check(hash.matches(s.trialIdentitySha256), "trial_actor")
            if (a.stage in setOf("adapter_error", "adapter_return", "transport_opened"))
                check(a.uploadBytes == 0L && a.downloadBytes == 0L, "no_prebyte_progress")
        }
        if (v.hasCurrent()) current(v.current, if (v.hasTrial()) v.trial else null, capturedAt)
    }
}
