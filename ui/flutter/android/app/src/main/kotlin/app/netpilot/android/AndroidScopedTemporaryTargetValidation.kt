package app.netpilot.android

import app.netpilot.contract.v1.*

/** Detached scoped provenance, never permission to reconstruct a native actor. */
internal object AndroidScopedTemporaryTargetValidation {
    // Manual review may include the original group's members, named backup groups and DIRECT.
    private const val MAX_REVIEW_CANDIDATES = 64 + 16 + 1
    private val hash = Regex("sha256:[0-9a-f]{64}")
    private val grantID = Regex("egr1:[0-9a-f]{32}")
    private val recordID = Regex("ttr1:[0-9a-f]{32}")
    private val previewID = Regex("ttrp1:[0-9a-f]{32}")
    private val nativeID = Regex("rn1:[0-9a-f]{32}")
    private val active = RuntimeTemporaryTargetRouteState.RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_ACTIVE
    private val unavailable = RuntimeTemporaryTargetExecutionState.RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_UNAVAILABLE
    private val confirmedActive = RuntimeTemporaryTargetExecutionState.RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_ACTIVE
    private val confirmedInactive = RuntimeTemporaryTargetExecutionState.RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_INACTIVE
    private val pending = RuntimeTemporaryTargetExecutionState.RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_PENDING_INSTALL
    private fun check(v: Boolean, field: String) {
        if (!v) throw AndroidControlV1ProviderDataException("scoped_temporary_target.$field", "scoped provenance is invalid or miscorrelated")
    }
    private fun text(v: String, limit: Int = 256) = v.isNotBlank() && v == v.trim() &&
        v.toByteArray(Charsets.UTF_8).size <= limit && v.none(Char::isISOControl) && !v.contains("://")
    private fun covers(a: Long, b: Long) = java.lang.Long.compareUnsigned(a, b) >= 0
    private fun target(v: RuntimeTargetIdentity) {
        check(v.kind in setOf("domain", "ipv4", "ipv6") && text(v.value, 253) && v.value.none { it in "/@?#" } &&
            v.port in 1..65535 && v.protocol in setOf("tcp", "udp") && v.family in setOf("any", "ipv4", "ipv6"), "target")
    }
    private fun publication(v: RuntimeEnhancementTargetCachePublication) {
        check(text(v.ownerEpoch, 128) && hash.matches(v.artifactSha256) && v.nativeEpoch != 0L &&
            text(v.ruleRevision) && text(v.proxyRevision), "publication")
    }
    private fun candidate(v: RuntimeTemporaryTargetScopedCandidate) {
        check(text(v.candidateReference) && v.direction in setOf("direct", "proxy") && text(v.rootName) &&
            nativeID.matches(v.rootRuntimeIdentity) && text(v.leafName) && v.adapterChainCount in 1..8 &&
            v.adapterChainList.all { text(it) } && v.generationsCount in 0..8 &&
            v.generationsList.map { it.objectIdentity }.distinct().size == v.generationsCount, "candidate")
        v.generationsList.forEach { check(text(it.objectIdentity) && text(it.childIdentity) && it.generation != 0L, "chain_generation") }
    }
    private fun addressFacts(original: String, destination: String, fake: Boolean) {
        fun ip(v: String) = text(v, 45) && v.all { it in "0123456789abcdef:." } && (v.contains('.') || v.contains(':'))
        check(ip(original) && ip(destination) && (if (fake) original != destination else original == destination), "address_relation")
    }
    private fun observation(v: RuntimeTemporaryTargetScopedObservation, source: RuntimeTemporaryTargetScopedContext) {
        check(text(v.attemptReference) && v.startedAtUnixMs > 0 && v.settledAtUnixMs >= v.startedAtUnixMs &&
            v.settledAtUnixMs >= source.originalObservedAtUnixMs && v.settledAtUnixMs < source.validUntilUnixMs &&
            v.dialOutcome in setOf("failed", "cancelled", "deadline", "returned_connection", "returned_packet_connection"), "observation")
        addressFacts(v.originalDestinationIp, v.destinationIp, v.destinationIsFakeIp)
        check((source.target.protocol != "tcp" || v.dialOutcome != "returned_packet_connection") &&
            (source.target.protocol != "udp" || v.dialOutcome != "returned_connection") &&
            (source.target.kind == "domain" || source.target.value == v.destinationIp), "observation.target")
    }
    private fun context(v: RuntimeTemporaryTargetScopedContext, profile: String, prepared: Boolean, comparisonProof: Boolean = false) {
        check(!comparisonProof || v.verifiedAddressesCount == 1 && v.hasSelectedCandidate() &&
            v.selectedCandidate.candidateReference != v.originalCandidateReference && v.target.kind == "domain" &&
            v.target.protocol == "tcp", "comparison_proof")
        check(v.schemaVersion == 1 && v.hasGrant() && v.hasTarget() && v.hasPublication() && v.hasObservation() &&
            text(v.captureReference) && text(v.observationReference) && text(v.ruleSpace) && v.hasActualRuleIndex() &&
            text(v.ruleFingerprint) && text(v.originalAdapter) && text(v.networkContextId) && text(v.dnsContextId) &&
            text(v.catalogCaptureId) && text(v.enhancementCaptureId) &&
            v.issuedAtUnixMs > 0 && v.validUntilUnixMs > v.issuedAtUnixMs && v.validUntilUnixMs - v.issuedAtUnixMs <= 30_000 &&
            v.originalObservedAtUnixMs > 0 && v.originalObservedAtUnixMs <= v.issuedAtUnixMs &&
            v.observationValidUntilUnixMs > v.originalObservedAtUnixMs &&
            v.observationValidUntilUnixMs - v.originalObservedAtUnixMs <= 30_000 &&
            (comparisonProof || v.validUntilUnixMs <= v.observationValidUntilUnixMs) &&
            v.candidatesCount in 1..MAX_REVIEW_CANDIDATES && v.candidatesList.map { it.candidateReference }.distinct().size == v.candidatesCount &&
            text(v.originalCandidateReference) && v.originalDirection in setOf("direct", "proxy"), "context")
        target(v.target)
        publication(v.publication)
        val g = v.grant
        check(g.profileId == profile && text(profile, 128) && grantID.matches(g.recordId) && g.recordRevision != 0L &&
            listOf(g.profileContentSha256, g.configurationRevision, g.recordSha256, g.collectionRevision, g.slotRevision,
                g.scopeSha256, g.catalogIdentitySha256).all(hash::matches) && g.hasPublication() && g.publication == v.publication &&
            g.issuedAtUnixMs > 0 && g.validUntilUnixMs > g.issuedAtUnixMs && g.validUntilUnixMs - g.issuedAtUnixMs <= 30_000 &&
            g.issuedAtUnixMs <= v.issuedAtUnixMs && g.validUntilUnixMs >= v.validUntilUnixMs, "grant")
        publication(g.publication)
        check(v.hostSource in setOf("explicit", "dns", "fake_ip", "sniffed", "destination_ip", "hosts") &&
            v.hostConfidence in setOf("observed", "corroborated", "current_mapping") && v.dnsValidUntilUnixMs >= 0, "host_source")
        if (v.target.kind != "domain") check(v.hostSource == "destination_ip" && v.hostConfidence == "observed" && v.dnsValidUntilUnixMs == 0L, "literal_source")
        else {
            check(v.hostSource != "destination_ip", "domain_source")
            if (v.hostSource == "fake_ip") check(v.hostConfidence == "current_mapping" && v.dnsValidUntilUnixMs == 0L, "fake_ip_source")
            if (v.hostSource == "dns" || v.dnsValidUntilUnixMs > 0L) check((comparisonProof || v.dnsValidUntilUnixMs >= v.validUntilUnixMs) &&
                v.hostConfidence != "current_mapping", "dns_deadline")
        }
        v.candidatesList.forEach(::candidate)
        if (prepared) check(v.candidatesList.any { it.candidateReference == v.originalCandidateReference &&
            it.direction == v.originalDirection && it.rootName == v.originalAdapter }, "original_candidate")
        if (v.hasSelectedCandidate()) {
            candidate(v.selectedCandidate)
            check(v.candidatesList.any { it == v.selectedCandidate }, "selected_candidate")
        }
        observation(v.observation, v)
        check(v.verifiedAddressesCount <= 8 && (v.verifiedAddressesCount == 0 || v.target.kind == "domain" && v.hasSelectedCandidate()), "verified_scope")
        val addresses = v.verifiedAddressesList.map { it.address }
        check(addresses == addresses.distinct().sorted(), "verified_order")
        v.verifiedAddressesList.forEach {
            check(text(it.address, 45) && it.address == v.observation.destinationIp && hash.matches(it.verificationIdentitySha256) &&
                it.verifiedAtUnixMs >= v.observation.settledAtUnixMs && it.validUntilUnixMs > it.verifiedAtUnixMs &&
                it.validUntilUnixMs - it.verifiedAtUnixMs <= 120_000, "verified_address")
            if (comparisonProof) check(it.verifiedAtUnixMs < v.observationValidUntilUnixMs &&
                (v.dnsValidUntilUnixMs == 0L || it.verifiedAtUnixMs < v.dnsValidUntilUnixMs) &&
                v.validUntilUnixMs <= it.validUntilUnixMs &&
                (v.validUntilUnixMs <= v.observationValidUntilUnixMs &&
                    (v.dnsValidUntilUnixMs == 0L || v.validUntilUnixMs <= v.dnsValidUntilUnixMs) ||
                    v.issuedAtUnixMs >= it.verifiedAtUnixMs), "verified_source_lifetime")
        }
    }
    fun request(v: PreviewRuntimeTemporaryTargetRouteRequest) {
        check((v.hasScoped() || v.comparisonReference.isNotEmpty()) && !v.hasObservation() && !v.hasSelectedPath() && v.verifiedComparisonIdentitySha256.isEmpty() &&
            text(v.profileId, 128) && hash.matches(v.expectedConfigurationRevision) && hash.matches(v.expectedSlotRevision) &&
            v.durationSeconds in setOf(0, 300, 900, 1800) &&
            (v.selectedCandidateReference.isEmpty() || text(v.selectedCandidateReference)) &&
            (v.comparisonReference.isEmpty() || text(v.comparisonReference) && v.selectedCandidateReference.isNotEmpty()), "request")
        if (!v.hasScoped()) return // Only the exact completed comparison can supply its private source.
        val r = v.scoped
        check(r.hasExpectedStateVersion() && r.hasTarget() && hash.matches(r.catalogIdentitySha256) && text(r.observationReference) &&
            grantID.matches(r.grantRecordId) && r.grantRecordRevision != 0L && hash.matches(r.grantRecordSha256) && hash.matches(r.grantSlotRevision), "request.reference")
        AndroidCoreStateVersion.fromProto(r.expectedStateVersion, "scoped_temporary_target.expected_state_version")
        target(r.target)
    }
    // A restored intent may be older than every source deadline. Validate its
    // immutable display provenance only, never refresh or reissue authority.
    fun reviewedContext(v: RuntimeTemporaryTargetScopedContext, profile: String) {
        check(v.hasSelectedCandidate(), "intent.selected_candidate")
        context(v, profile, false, comparisonProof = v.verifiedAddressesCount > 0)
    }
    fun preview(q: PreviewRuntimeTemporaryTargetRouteRequest, v: PreviewRuntimeTemporaryTargetRouteResponse) {
        request(q)
        check(v.hasScoped() && !v.hasAuthority() && !v.hasMatchScope() && !v.hasSelectedPath() && v.candidatesCount == 0 &&
            v.profileId == q.profileId && v.hasSourceStateVersion() &&
            v.slotRevision == q.expectedSlotRevision && v.appliesToNewConnections &&
            v.durationSeconds == (if (q.durationSeconds == 0) 900 else q.durationSeconds), "preview")
        AndroidCoreStateVersion.fromProto(v.sourceStateVersion, "scoped_temporary_target.source_state_version")
        val proof = q.comparisonReference.isNotEmpty()
        context(v.scoped, q.profileId, true, comparisonProof = proof)
        val s = v.scoped
        if (proof && !q.hasScoped()) check(s.issuedAtUnixMs >= s.verifiedAddressesList.single().verifiedAtUnixMs,
            "preview.comparison_prepared_at")
        check(s.grant.configurationRevision == q.expectedConfigurationRevision &&
            s.hasSelectedCandidate() == q.selectedCandidateReference.isNotEmpty() &&
            (s.verifiedAddressesCount > 0) == q.comparisonReference.isNotEmpty(), "preview.correlation")
        if (q.hasScoped()) check(s.target == q.scoped.target && s.observationReference == q.scoped.observationReference &&
            s.grant.catalogIdentitySha256 == q.scoped.catalogIdentitySha256 && s.grant.recordId == q.scoped.grantRecordId &&
            s.grant.recordRevision == q.scoped.grantRecordRevision && s.grant.recordSha256 == q.scoped.grantRecordSha256 &&
            s.grant.slotRevision == q.scoped.grantSlotRevision &&
            (if (proof) v.sourceStateVersion.lineage == q.scoped.expectedStateVersion.lineage &&
                    v.sourceStateVersion.generation >= q.scoped.expectedStateVersion.generation
                else v.sourceStateVersion == q.scoped.expectedStateVersion), "preview.reference")
        if (s.hasSelectedCandidate()) check(s.selectedCandidate.candidateReference == q.selectedCandidateReference &&
            previewID.matches(v.previewId) && hash.matches(v.previewSha256) && v.previewValidUntilUnixMs > s.issuedAtUnixMs &&
            v.previewValidUntilUnixMs <= s.validUntilUnixMs, "preview.lease")
        else check(v.previewId.isEmpty() && v.previewSha256.isEmpty() && v.previewValidUntilUnixMs == 0L, "preview.no_lease")
        check(if (v.replacesRecordId.isEmpty()) v.replacesRecordRevision == 0L
            else recordID.matches(v.replacesRecordId) && v.replacesRecordRevision != 0L, "preview.replacement")
    }
    fun record(v: RuntimeTemporaryTargetRouteRecord, profile: String, epoch: Long, at: Long) {
        check(v.hasScoped() && !v.hasAuthority() && !v.hasMatchScope() && !v.hasSelectedPath() && !v.hasSourceObservation() &&
            v.recentUsesCount == 0 && v.scopedRecentUsesCount <= 8 && recordID.matches(v.recordId) && v.recordRevision != 0L &&
            covers(epoch, v.recordRevision) && hash.matches(v.recordSha256) && hash.matches(v.slotRevision) && v.hasExecutionStatus() &&
            v.state in setOf(active, RuntimeTemporaryTargetRouteState.RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_REVOKED,
                RuntimeTemporaryTargetRouteState.RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_EXPIRED,
                RuntimeTemporaryTargetRouteState.RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_INVALIDATED) && text(v.reasonCode, 128) &&
            v.mode == "exclusive_path" && v.createdAtUnixMs > 0 &&
            v.expiresAtUnixMs - v.createdAtUnixMs in setOf(300_000L, 900_000L, 1_800_000L) &&
            (v.state != active || v.expiresAtUnixMs > at), "record")
        val r = v.scoped
        check(r.schemaVersion == 1 && r.recordId == v.recordId && r.profileId == profile && r.identitySha256 == v.recordSha256 &&
            r.revision != 0L && covers(v.recordRevision, r.revision) && r.createdAtUnixMs == v.createdAtUnixMs && r.expiresAtUnixMs == v.expiresAtUnixMs &&
            r.hasSource() && r.source.hasSelectedCandidate() && r.source.candidatesCount == 1 &&
            (if (v.state == active) r.revision == v.recordRevision else r.revision != v.recordRevision), "record.provenance")
        context(r.source, profile, false, comparisonProof = r.source.verifiedAddressesCount > 0)
        check(r.createdAtUnixMs >= r.source.issuedAtUnixMs && r.createdAtUnixMs < r.source.validUntilUnixMs, "record.created")
        execution(v.executionStatus, v, at)
        check(v.scopedRecentUsesList.map { it.attemptReference }.distinct().size == v.scopedRecentUsesCount, "uses.unique")
        v.scopedRecentUsesList.forEach { u ->
            check(u.schemaVersion == 1 && text(u.attemptReference) && u.recordId == r.recordId && u.recordRevision == r.revision &&
                u.recordSha256 == r.identitySha256 && u.startedAtUnixMs >= r.createdAtUnixMs && u.startedAtUnixMs < r.expiresAtUnixMs &&
                u.settledAtUnixMs >= u.startedAtUnixMs && u.settledAtUnixMs <= at &&
                u.candidateReference == r.source.selectedCandidate.candidateReference && u.adapterChainList == r.source.selectedCandidate.adapterChainList &&
                u.dialOutcome in setOf("failed", "cancelled", "deadline", "returned_connection", "returned_packet_connection"), "use")
            addressFacts(u.originalDestinationIp, u.destinationIp, u.destinationIsFakeIp)
            check((r.source.target.protocol != "tcp" || u.dialOutcome != "returned_packet_connection") &&
                (r.source.target.protocol != "udp" || u.dialOutcome != "returned_connection") &&
                (r.source.target.kind == "domain" || r.source.target.value == u.destinationIp), "use.target")
        }
    }
    fun execution(v: RuntimeTemporaryTargetRouteExecutionStatus, record: RuntimeTemporaryTargetRouteRecord?, at: Long) {
        check(v.state in setOf(unavailable, pending, confirmedActive, confirmedInactive) && text(v.reasonCode, 128) &&
            v.observedAtUnixMs >= at && v.observedAtUnixMs - at <= 5_000 && v.snapshotSha256.isEmpty() && v.snapshotGeneration == 0L &&
            v.collectionIdentitySha256.isEmpty() && v.executionIdentitySha256.isEmpty(), "execution")
        if (v.state == unavailable) {
            check(v.installationReference.isEmpty() && v.temporaryRoutesEpoch == 0L && v.recordId.isEmpty() && v.recordRevision == 0L &&
                v.recordIdentitySha256.isEmpty() && v.ownerEpoch.isEmpty(), "execution.unavailable")
            return
        }
        check(text(v.installationReference) && v.temporaryRoutesEpoch != 0L && text(v.ownerEpoch, 128), "execution.holder")
        if (record == null) {
            check(v.state != confirmedActive && v.recordId.isEmpty() && v.recordRevision == 0L && v.recordIdentitySha256.isEmpty(), "execution.empty")
        } else {
            val r = record.scoped
            check(v.recordId == r.recordId && v.recordRevision == r.revision && v.recordIdentitySha256 == r.identitySha256 &&
                v.ownerEpoch == r.source.publication.ownerEpoch, "execution.record")
            if (v.state == confirmedActive) check(record.state == active && covers(v.temporaryRoutesEpoch, record.recordRevision) &&
                v.observedAtUnixMs < r.expiresAtUnixMs, "execution.active")
            if (v.state == confirmedInactive) check(record.state != active && covers(v.temporaryRoutesEpoch, record.recordRevision), "execution.inactive")
        }
    }
}
