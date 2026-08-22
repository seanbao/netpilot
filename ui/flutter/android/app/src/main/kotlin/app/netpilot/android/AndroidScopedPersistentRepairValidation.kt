package app.netpilot.android

import app.netpilot.contract.v1.*
import java.net.URI

/** Detached current review/record facts. No recipe, name or hash is native authority. */
internal object AndroidScopedPersistentRepairValidation {
    private val hash = Regex("sha256:[0-9a-f]{64}")
    private val rawHash = Regex("[0-9a-f]{64}")
    private fun text(v: String, max: Int = 256) = v.isNotBlank() && v == v.trim() &&
        v.toByteArray(Charsets.UTF_8).size <= max && v.none(Char::isISOControl) && !v.contains("://")
    private fun check(ok: Boolean, field: String) {
        if (!ok) throw AndroidControlV1ProviderDataException("scoped_persistent_repair.$field", "scoped persistent metadata is invalid or miscorrelated")
    }
    private fun covers(a: Long, b: Long) = java.lang.Long.compareUnsigned(a, b) >= 0
    private fun id(v: String, prefix: String) = Regex("$prefix[0-9a-f]{32}").matches(v) && !v.endsWith("0".repeat(32))
    private fun domain(v: String): Boolean = v.length in 1..253 && v == v.lowercase() && !v.endsWith('.') &&
        v.split('.').all { it.length in 1..63 && Regex("[a-z0-9](?:[a-z0-9-]*[a-z0-9])?").matches(it) } &&
        v != "localhost" && v != "local" && !v.endsWith(".localhost") && !v.endsWith(".local")
    fun target(v: RuntimeTargetIdentity) {
        check(v.kind == "domain" && domain(v.value) && v.port in 1..65535 && v.protocol == "tcp" &&
            v.family in setOf("any", "ipv4", "ipv6"), "target")
    }
    // Numeric preflight prevents any name resolution. Core/Native additionally
    // enforce the actual address provenance and current fake-IP pool.
    private fun numeric(v: String): ByteArray? = try {
        if (v.length !in 1..45 || !Regex("[0-9a-f:.]+").matches(v)) null
        else if (':' !in v) {
            val parts = v.split('.')
            if (parts.size != 4 || parts.any { it.isEmpty() || it.length > 3 || it.length > 1 && it.startsWith('0') || it.toIntOrNull()?.let { n -> n in 0..255 } != true }) null
            else parts.map { it.toInt().toByte() }.toByteArray()
        } else {
            if ('.' in v || v.indexOf("::") != v.lastIndexOf("::")) null else {
                val halves = v.split("::")
                fun words(part: String): List<Int>? {
                    if (part.isEmpty()) return emptyList()
                    val pieces = part.split(':')
                    if (pieces.any { it.length !in 1..4 }) return null
                    return pieces.map { it.toInt(16) }
                }
                val left = words(halves[0]); val right = if (halves.size == 2) words(halves[1]) else emptyList()
                if (left == null || right == null || halves.size > 2 ||
                    (halves.size == 1 && left.size != 8) || (halves.size == 2 && left.size + right.size >= 8)) null
                else (left + List(8 - left.size - right.size) { 0 } + right).flatMap { listOf((it ushr 8).toByte(),it.toByte()) }.toByteArray()
            }
        }
    } catch (_: Exception) { null }
    fun address(v: String) {
        val bytes = numeric(v)
        check(bytes != null && when (bytes.size) {
            4 -> {
                val a = bytes[0].toInt() and 255; val b = bytes[1].toInt() and 255
                a != 0 && a != 10 && a != 127 && a < 224 && !(a == 169 && b == 254) &&
                    !(a == 172 && b in 16..31) && !(a == 192 && b == 168)
            }
            16 -> bytes.any { it != 0.toByte() } && !(bytes.dropLast(1).all { it == 0.toByte() } && bytes.last() == 1.toByte()) &&
                (bytes[0].toInt() and 255) != 255 && (bytes[0].toInt() and 254) != 252 &&
                !((bytes[0].toInt() and 255) == 254 && (bytes[1].toInt() and 192) == 128)
            else -> false
        }, "address")
    }
    fun scope(v: RuntimePersistentRepairScope) {
        AndroidRuntimePersistentRepairValidation.scope(v)
        check(v.domainsList.all(::domain) && v.domainSuffixesList.all { domain(it) && '.' in it }, "scope.domains")
        v.addressPrefixesList.forEach { prefix ->
            val parts = prefix.split('/'); val bytes = if (parts.size == 2) numeric(parts[0]) else null
            val bits = parts.getOrNull(1)?.toIntOrNull()
            check(bytes != null && bits != null && bits in 0..bytes.size * 8 && bits.toString() == parts[1], "scope.prefix")
            if (bytes != null && bits != null) check(bytes.indices.all { i ->
                val keep = (bits - i * 8).coerceIn(0, 8)
                (bytes[i].toInt() and 255) and (255 ushr keep) == 0
            }, "scope.network")
        }
    }
    private fun role(v: RuntimeScopedPersistentRouteRole) {
        check(text(v.name, 512) && v.name !in setOf("REJECT", "REJECT-DROP", "PASS") && text(v.kind, 64) &&
            hash.matches(v.semanticSha256) && (v.configurationSha256.isEmpty() || hash.matches(v.configurationSha256)) &&
            (v.memberSetSha256.isEmpty() || hash.matches(v.memberSetSha256)), "role")
        check(when (v.sourceKind) {
            "builtin" -> v.name == "DIRECT" && v.kind == "Direct" && v.providerName.isEmpty()
            "configured" -> v.providerName.isEmpty()
            "provider" -> text(v.providerName) && hash.matches(v.configurationSha256)
            else -> false
        }, "role.source")
    }
    fun recipe(v: RuntimeScopedPersistentPathRecipe) {
        check(v.schemaVersion == 1 && v.hasOriginalRoot() && v.hasSelectedRoot() && v.nestedBehavior == "native" &&
            v.originalDirection in setOf("direct", "proxy") && v.selectedDirection in setOf("direct", "proxy") && hash.matches(v.identitySha256), "recipe")
        role(v.originalRoot); role(v.selectedRoot)
        check(v.originalRoot.sourceKind != "builtin" || v.originalDirection == "direct", "recipe.original_direction")
        check(v.selectedRoot.sourceKind != "builtin" || v.selectedDirection == "direct", "recipe.selected_direction")
        when (v.kind) {
            "original_group_member" -> {
                check(v.originalRoot == v.selectedRoot && hash.matches(v.originalRoot.memberSetSha256) && v.hasFirstMember(), "recipe.first_edge")
                role(v.firstMember)
            }
            "native_root" -> check(v.originalRoot != v.selectedRoot && !v.hasFirstMember(), "recipe.other_root")
            else -> check(false, "recipe.kind")
        }
    }
    private fun permissions(v: RuntimeScopedPersistentPermissions, r: RuntimeScopedPersistentPathRecipe) {
        check(v.withinOriginalGroup == (r.kind == "original_group_member") && v.allowSelectedOtherRoot == (r.kind == "native_root") &&
            v.directToProxy == (r.originalDirection == "direct" && r.selectedDirection == "proxy") &&
            v.proxyToDirect == (r.originalDirection == "proxy" && r.selectedDirection == "direct"), "permissions")
    }
    private fun rule(v: RuntimeScopedPersistentRuleAnchor) {
        check(text(v.ruleSpace, 128) && hash.matches(v.ruleFingerprint) && text(v.originalAdapter, 512) &&
            v.resolutionKind in setOf("concrete_rule", "profile_fallback") && v.disposition == "route", "rule")
    }
    private fun success(v: RuntimeTargetVerificationLayer, index: Int): Boolean = v.failure.isEmpty() &&
        v.name == listOf("adapter", "tls", "http")[index] && v.outcome == (if (index == 0) "returned_connection" else "verified")
    private fun verification(v: RuntimeTargetVerificationResult, t: RuntimeTargetIdentity, ref: String) {
        check(v.hasTarget() && v.target == t && v.path == ref && v.contextValid && v.elapsedMs in 0..15_000 &&
            v.readBytes in 0..131_072 && v.writtenBytes in 0..32_768 && v.bodyBytes in 0..65_537 &&
            v.actualAdapter.isEmpty() && v.actualChainCount == 0 &&
            listOf(v.certificateSha256, v.httpContractId, v.bodySha256).all { it.isEmpty() || rawHash.matches(it) }, "verification")
    }
    private fun evidence(v: RuntimeScopedPersistentEvidence) {
        check(hash.matches(v.identitySha256) && listOf(v.comparisonReference, v.manualAuthorizationReference, v.observationReference,
            v.attemptReference, v.originalCandidateReference, v.selectedCandidateReference).all { text(it) } &&
            v.originalCandidateReference != v.selectedCandidateReference && v.hasTarget() && v.hasOriginal() && v.hasSelected() &&
            v.verifiedAtUnixMs > 0 && v.validUntilUnixMs > v.verifiedAtUnixMs && v.validUntilUnixMs - v.verifiedAtUnixMs <= 120_000, "evidence")
        target(v.target); address(v.destinationIp)
        val bytes = numeric(v.destinationIp)
        check(v.target.family == "any" || v.target.family == "ipv4" && bytes?.size == 4 || v.target.family == "ipv6" && bytes?.size == 16, "evidence.family")
        verification(v.original, v.target, v.originalCandidateReference); verification(v.selected, v.target, v.selectedCandidateReference)
        val failed = v.original.layersList
        check(failed.size in 1..3 && failed.dropLast(1).withIndex().all { success(it.value, it.index) } &&
            failed.last().name == listOf("adapter", "tls", "http")[failed.size - 1] && failed.last().outcome == "failed" &&
            (failed.last().failure == "transport_failed" || failed.last().name == "tls" && failed.last().failure == "certificate_invalid" ||
                failed.last().name == "http" && failed.last().failure == "contract_mismatch"), "evidence.original_failure")
        val expected = if (v.hasHttpContract()) 3 else 2
        check(v.selected.layersCount == expected && v.selected.layersList.withIndex().all { success(it.value, it.index) } && rawHash.matches(v.selected.certificateSha256), "evidence.selected")
        if (v.hasHttpContract()) {
            val h = v.httpContract; val uri = try { URI(h.path) } catch (_: Exception) { null }
            check(h.path.startsWith('/') && !h.path.startsWith("//") && h.path.length <= 1024 && uri != null && uri.path == h.path &&
                uri.rawQuery == null && uri.rawFragment == null && uri.host == null && uri.userInfo == null &&
                h.statusCode in 200..299 && h.bodyLimit in 0..65_536 && rawHash.matches(h.bodySha256), "evidence.http")
            val begin = RuntimeTargetVerificationBegin.newBuilder().setTarget(v.target).setHttpContract(h).build()
            check(v.selected.httpContractId == AndroidTargetVerificationCodec.httpContractID(begin) && v.selected.bodyComplete &&
                v.selected.httpStatus == h.statusCode && v.selected.bodySha256 == h.bodySha256 && v.selected.bodyBytes <= h.bodyLimit, "evidence.http_result")
        } else check(v.selected.httpContractId.isEmpty() && v.selected.httpStatus == 0 && !v.selected.bodyComplete &&
            v.selected.bodyBytes == 0 && v.selected.bodySha256.isEmpty(), "evidence.tls_only")
    }
    fun review(v: RuntimeScopedPersistentRepairReview, profile: String) {
        check(v.serializedSize <= 24 * 1024 && v.schemaVersion == 1 && v.profileId == profile && text(profile, 128) &&
            listOf(v.profileContentSha256, v.configurationRevision, v.sourceBindingSha256, v.identitySha256).all(hash::matches) &&
            v.hasRule() && v.hasRecipe() && v.hasScope() && v.hasPermissions() && v.hasEvidence() && v.newConnectionsOnly &&
            v.businessCompletion == "unconfirmed" && v.createdAtUnixMs >= v.evidence.verifiedAtUnixMs &&
            v.reviewUntilUnixMs > v.createdAtUnixMs && v.reviewUntilUnixMs <= v.evidence.validUntilUnixMs &&
            v.reviewUntilUnixMs - v.createdAtUnixMs <= 30_000, "review")
        rule(v.rule); recipe(v.recipe); scope(v.scope); permissions(v.permissions, v.recipe); evidence(v.evidence)
        check(v.rule.originalAdapter == v.recipe.originalRoot.name && v.providerBindingsCount == v.scope.addressProvidersCount &&
            v.providerBindingsList.map { it.name } == v.scope.addressProvidersList &&
            v.providerBindingsList.all { text(it.name) && hash.matches(it.contentRevision) }, "review.source")
        val bytes = numeric(v.evidence.destinationIp)
        val exact = v.scope.domainsList == listOf(v.evidence.target.value) && v.scope.domainSuffixesCount == 0 && v.scope.addressProvidersCount == 0 &&
            v.scope.addressPrefixesList == listOf("${v.evidence.destinationIp}/${if (bytes?.size == 4) 32 else 128}")
        check(v.scopeExpanded == !exact, "review.scope_expansion")
    }
    fun request(v: PreviewRuntimePersistentRepairRequest) {
        check(!v.hasObservation() && !v.hasSelectedPath() && v.comparisonIdentitySha256.isEmpty() &&
            text(v.profileId, 128) && hash.matches(v.expectedConfigurationRevision) && hash.matches(v.expectedCollectionRevision) &&
            text(v.comparisonReference) && text(v.selectedCandidateReference) && v.hasPersistentPermissions(), "request")
        val r = v.scoped; val p = v.persistentPermissions
        check(p.hasWithinOriginalGroup() && p.hasAllowSelectedOtherRoot() && p.hasDirectToProxy() && p.hasProxyToDirect() &&
            p.withinOriginalGroup != p.allowSelectedOtherRoot && !(p.directToProxy && p.proxyToDirect), "request.reference")
        if (v.hasScoped()) {
            check(r.hasExpectedStateVersion() && r.hasTarget() && hash.matches(r.catalogIdentitySha256) && text(r.observationReference) &&
                id(r.grantRecordId, "egr1:") && r.grantRecordRevision != 0L && hash.matches(r.grantRecordSha256) && hash.matches(r.grantSlotRevision), "request.reference")
            AndroidCoreStateVersion.fromProto(r.expectedStateVersion, "scoped_persistent_repair.expected_state_version"); target(r.target)
        }
        if (v.hasScope()) scope(v.scope)
    }
    fun priority(values: List<RuntimePersistentRepairPriorityChange>, profile: String) {
        check(values.size <= 64 && values.map { it.recordId }.distinct().size == values.size, "priority.bounds")
        values.forEach { check(id(it.recordId, "prr1:") && it.recordRevision != 0L && hash.matches(it.recordSha256) && it.hasScope(), "priority")
            if(it.hasScoped()) { check(it.selectedPath.isEmpty(),"priority.no_path");review(it.scoped, profile); check(it.scope == it.scoped.scope, "priority.scope") }
            else {check(text(it.selectedPath,512),"priority.history_path");AndroidRuntimePersistentRepairValidation.scope(it.scope)} }
    }
    fun preview(q: PreviewRuntimePersistentRepairRequest, v: PreviewRuntimePersistentRepairResponse) {
        request(q)
        check(v.hasScoped() && !v.hasReviewed() && v.profileId == q.profileId && v.hasSourceStateVersion() &&
            (!q.hasScoped() || v.sourceStateVersion.lineage == q.scoped.expectedStateVersion.lineage &&
                v.sourceStateVersion.generation >= q.scoped.expectedStateVersion.generation) && v.collectionRevision == q.expectedCollectionRevision &&
            id(v.previewId, "prp1:") && hash.matches(v.previewSha256), "preview")
        AndroidCoreStateVersion.fromProto(v.sourceStateVersion, "scoped_persistent_repair.source_state_version")
        review(v.scoped, q.profileId); priority(v.potentialPriorityChangesList, q.profileId)
        val s = v.scoped; val e = s.evidence; val p = q.persistentPermissions
        check(s.configurationRevision == q.expectedConfigurationRevision &&
            (!q.hasScoped() || e.target == q.scoped.target && e.observationReference == q.scoped.observationReference) &&
            e.comparisonReference == q.comparisonReference &&
            e.selectedCandidateReference == q.selectedCandidateReference && s.permissions.withinOriginalGroup == p.withinOriginalGroup &&
            s.permissions.allowSelectedOtherRoot == p.allowSelectedOtherRoot && s.permissions.directToProxy == p.directToProxy &&
            s.permissions.proxyToDirect == p.proxyToDirect && (!q.hasScope() || q.scope == s.scope) &&
            v.validUntilUnixMs > s.createdAtUnixMs && v.validUntilUnixMs <= s.reviewUntilUnixMs, "preview.correlation")
    }
    fun record(v: RuntimePersistentRepairRecord, profile: String, epoch: Long, at: Long) {
        check(v.hasScoped() && !v.hasReviewed() && v.recentUsesCount == 0 && v.scopedRecentUsesCount <= 8, "record.tag")
        val r = v.scoped
        check(r.schemaVersion == 1 && r.recordId == v.recordId && r.savedRevision == v.savedRecordRevision && r.savedAtUnixMs == v.savedAtUnixMs &&
            r.identitySha256 == v.recordSha256 && r.origin == "explicit_persistent_review_confirm" && r.hasReviewed(), "record.provenance")
        review(r.reviewed, profile)
        check(r.savedAtUnixMs >= r.reviewed.createdAtUnixMs && r.savedAtUnixMs < r.reviewed.reviewUntilUnixMs, "record.saved")
        execution(v.executionStatus, v, at, epoch)
        check(v.scopedRecentUsesList.map { it.attemptReference }.distinct().size == v.scopedRecentUsesCount, "use.unique")
        v.scopedRecentUsesList.forEach { u ->
            check(text(u.attemptReference) && u.recordId == r.recordId && u.savedRecordRevision == r.savedRevision && u.recordSha256 == r.identitySha256 &&
                covers(u.activationRevision, r.savedRevision) && covers(v.recordRevision, u.activationRevision) && covers(u.collectionEpoch, u.activationRevision) &&
                covers(epoch, u.collectionEpoch) && u.hasRule() && u.rule == r.reviewed.rule && u.hasTarget() &&
                u.target.port == r.reviewed.evidence.target.port && u.target.protocol == r.reviewed.evidence.target.protocol &&
                !u.destinationIsFakeIp && u.startedAtUnixMs >= r.savedAtUnixMs && u.endedAtUnixMs >= u.startedAtUnixMs && u.endedAtUnixMs <= at &&
                u.adapterChainCount in 1..16 && u.adapterChainList.all { text(it, 512) } &&
                u.adapterChainList.last() == r.reviewed.recipe.selectedRoot.name &&
                u.outcome in setOf("adapter_return", "stream_complete", "stream_error", "adapter_error", "adapter_return_error"), "use")
            target(u.target); address(u.destinationIp)
        }
    }
    private fun execution(v: RuntimePersistentRepairExecutionStatus, record: RuntimePersistentRepairRecord, at: Long, epoch: Long) {
        check(v.state in setOf("unavailable", "pending_install", "confirmed_active", "confirmed_inactive") && text(v.reasonCode, 128) &&
            v.observedAtUnixMs >= at && v.observedAtUnixMs - at <= 5000 && v.snapshotSha256.isEmpty() && v.snapshotGeneration == 0L &&
            v.collectionSha256.isEmpty() && v.executionSha256.isEmpty(), "execution")
        if (v.state == "unavailable") check(v.collectionEpoch == 0L && v.ownerEpoch.isEmpty() && v.recordId.isEmpty() &&
            v.recordRevision == 0L && v.recordSha256.isEmpty(), "execution.unavailable")
        else {
            check(v.collectionEpoch != 0L && covers(epoch, v.collectionEpoch) && text(v.ownerEpoch, 128) && v.recordId == record.recordId &&
                v.recordRevision == record.recordRevision && v.recordSha256 == record.recordSha256, "execution.record")
            if (v.state == "confirmed_active") check(record.state == RuntimePersistentRepairState.RUNTIME_PERSISTENT_REPAIR_STATE_ENABLED &&
                covers(v.collectionEpoch, record.recordRevision), "execution.active")
            if (v.state == "confirmed_inactive") check(record.state != RuntimePersistentRepairState.RUNTIME_PERSISTENT_REPAIR_STATE_ENABLED &&
                covers(v.collectionEpoch, record.recordRevision), "execution.inactive")
        }
    }
}
