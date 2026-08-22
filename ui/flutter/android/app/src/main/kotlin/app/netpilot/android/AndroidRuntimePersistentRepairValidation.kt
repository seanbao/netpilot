package app.netpilot.android

import app.netpilot.contract.v1.*

/** Core-owned reviews and historical facts; none of these hashes grants execution authority. */
internal object AndroidRuntimePersistentRepairValidation {
    private val hash = Regex("sha256:[0-9a-f]{64}")
    private fun id(v: String, prefix: String) = Regex("$prefix[0-9a-f]{32}").matches(v) && !v.endsWith("0".repeat(32))
    private fun text(v: String, max: Int) = v.isNotBlank() && v == v.trim() && v.toByteArray().size <= max && v.none(Char::isISOControl)
    private fun covers(a: Long, b: Long) = java.lang.Long.compareUnsigned(a, b) >= 0
    private val enabled = RuntimePersistentRepairState.RUNTIME_PERSISTENT_REPAIR_STATE_ENABLED
    private val revoked = RuntimePersistentRepairState.RUNTIME_PERSISTENT_REPAIR_STATE_REVOKED
    private val mutations = setOf(Operation.OPERATION_APPLY_RUNTIME_PERSISTENT_REPAIR, Operation.OPERATION_REVOKE_RUNTIME_PERSISTENT_REPAIR, Operation.OPERATION_SET_RUNTIME_PERSISTENT_REPAIR_ENABLED)
    private fun check(ok: Boolean, field: String) { if (!ok) throw AndroidControlV1ProviderDataException("persistent_repair.$field", "persistent repair projection is invalid or miscorrelated") }
    fun scope(s: RuntimePersistentRepairScope) {
        check(s.domainsCount + s.domainSuffixesCount in 1..16 && s.addressPrefixesCount + s.addressProvidersCount > 0 && s.addressPrefixesCount <= 32 && s.addressProvidersCount <= 8, "scope.bounds")
        listOf(s.domainsList, s.domainSuffixesList, s.addressPrefixesList, s.addressProvidersList).forEach { values ->
            check(values == values.distinct().sorted() && values.all { text(it, 512) }, "scope.values")
        }
    }
    fun review(r: RuntimePersistentRepairReview, profile: String) {
        check(r.hasScope() && r.hasVerifiedTarget() && r.profileId == profile && text(profile, 128) && r.hasOriginalRuleIndex() &&
            listOf(r.configurationRevision,r.originalRuleFingerprint,r.sourceBindingSha256,r.sourceProposalIdentity,r.failureIdentity,r.comparisonIdentity,r.identitySha256).all(hash::matches) &&
            text(r.selectedPath, 512) && text(r.verifiedAddress, 45) && r.newConnectionsOnly && r.businessCompletion == "unconfirmed" &&
            r.evidenceKind in setOf("native_fixed_address_comparison", "observed_failure_comparison") && r.verifiedLayer in setOf("tls","http") &&
            r.verifiedAtUnixMs > 0 && r.createdAtUnixMs >= r.verifiedAtUnixMs && r.reviewUntilUnixMs > r.createdAtUnixMs, "review")
        val t = r.verifiedTarget
        // Domain family is independent of the reviewed concrete address scope.
        check(t.kind == "domain" && text(t.value,253) && t.port in 1..65535 && t.protocol in setOf("tcp","udp") && t.family in setOf("any","ipv4","ipv6"), "review.target")
        scope(r.scope)
    }
    fun priority(values: List<RuntimePersistentRepairPriorityChange>) {
        check(values.size <= 64 && values.map { it.recordId }.distinct().size == values.size, "priority.bounds")
        values.forEach { check(id(it.recordId,"prr1:") && it.recordRevision != 0L && hash.matches(it.recordSha256) && text(it.selectedPath,512) && it.hasScope(), "priority.identity"); scope(it.scope) }
    }
    fun pendingPriority(values: List<RuntimePersistentRepairPriorityChange>) {
        check(values.size <= 64 && values.map { it.recordId }.distinct().size == values.size, "pending_priority.bounds")
        values.forEach { check(id(it.recordId,"prr1:") && it.recordRevision != 0L && hash.matches(it.recordSha256) && !it.hasScope() && !it.hasScoped() && it.selectedPath.isEmpty(), "pending_priority.identity") }
    }
    fun request(r: ExecuteRequest) {
        when (r.operationCase) {
            ExecuteRequest.OperationCase.READ_RUNTIME_PERSISTENT_REPAIRS -> check(text(r.readRuntimePersistentRepairs.profileId,128), "read.profile")
            ExecuteRequest.OperationCase.PREVIEW_RUNTIME_PERSISTENT_REPAIR -> {
                val p=r.previewRuntimePersistentRepair
                AndroidScopedPersistentRepairValidation.request(p)
            }
            ExecuteRequest.OperationCase.APPLY_RUNTIME_PERSISTENT_REPAIR -> { val p=r.applyRuntimePersistentRepair; check(p.hasAcknowledgeExpandedScope() && p.hasAcknowledgePriority() && p.hasAcknowledgePersistent() && p.acknowledgePersistent && text(p.profileId,128) && id(p.previewId,"prp1:") && hash.matches(p.previewSha256) && hash.matches(p.expectedCollectionRevision),"apply") }
            ExecuteRequest.OperationCase.SET_RUNTIME_PERSISTENT_REPAIR_ENABLED -> { val p=r.setRuntimePersistentRepairEnabled; check(p.hasEnabled() && text(p.profileId,128) && id(p.recordId,"prr1:") && p.expectedRecordRevision!=0L && hash.matches(p.expectedRecordSha256) && hash.matches(p.expectedCollectionRevision) && hash.matches(p.expectedConfigurationRevision),"toggle") }
            ExecuteRequest.OperationCase.REVOKE_RUNTIME_PERSISTENT_REPAIR -> { val p=r.revokeRuntimePersistentRepair; check(text(p.profileId,128) && id(p.recordId,"prr1:") && p.expectedRecordRevision!=0L && hash.matches(p.expectedRecordSha256) && hash.matches(p.expectedCollectionRevision),"revoke") }
            else -> Unit
        }
    }
    fun result(r: ExecuteRequest, result: ExecuteResponse) {
        when(r.operationCase) {
            ExecuteRequest.OperationCase.READ_RUNTIME_PERSISTENT_REPAIRS -> {
                val v=result.readRuntimePersistentRepairs
                check(v.profileId==r.readRuntimePersistentRepairs.profileId && v.hasSourceStateVersion() && hash.matches(v.configurationRevision) && hash.matches(v.collectionRevision) && v.collectionEpoch!=0L && v.observedAtUnixMs>0 && v.complete && v.recordsCount<=192 && v.recordsList.map{it.recordId}.distinct().size==v.recordsCount, "read")
                AndroidCoreStateVersion.fromProto(v.sourceStateVersion,"persistent_repair.source_state_version")
                check(v.recordsList.count{it.state!=revoked}<=64 && v.recordsList.count{it.state==revoked}<=128 && v.recordsList.sumOf{it.recentUsesCount+it.scopedRecentUsesCount}<=64, "read.bounds")
                val attempts=mutableSetOf<String>()
                v.recordsList.forEach { rec ->
                    check(id(rec.recordId,"prr1:") && rec.recordRevision!=0L && rec.savedRecordRevision!=0L && covers(rec.recordRevision,rec.savedRecordRevision) && covers(v.collectionEpoch,rec.recordRevision) && hash.matches(rec.recordSha256) && rec.savedAtUnixMs>0 && rec.changedAtUnixMs>=rec.savedAtUnixMs && rec.changedAtUnixMs<=v.observedAtUnixMs && rec.hasReviewed()!=rec.hasScoped() && rec.hasExecutionStatus() && rec.recentUsesCount+rec.scopedRecentUsesCount<=8 && rec.state in setOf(enabled,revoked,RuntimePersistentRepairState.RUNTIME_PERSISTENT_REPAIR_STATE_DISABLED,RuntimePersistentRepairState.RUNTIME_PERSISTENT_REPAIR_STATE_NEEDS_REVIEW), "record")
                    check(if(rec.recordRevision==rec.savedRecordRevision) rec.state==enabled && rec.savedAtUnixMs==rec.changedAtUnixMs else true,"record.revision")
                    if(rec.hasScoped()) {
                        AndroidScopedPersistentRepairValidation.record(rec,v.profileId,v.collectionEpoch,v.observedAtUnixMs)
                        rec.scopedRecentUsesList.forEach { check(attempts.add(it.attemptReference),"use.global_unique") }
                        return@forEach
                    }
                    check(rec.scopedRecentUsesCount==0,"legacy.scoped_uses")
                    review(rec.reviewed,v.profileId)
                    execution(rec.executionStatus,rec,v.observedAtUnixMs,v.collectionEpoch)
                    rec.recentUsesList.forEach { e ->
                        check(attempts.add(e.attemptId) && text(e.attemptId,128) && e.routeSelectionKind=="persistent" && e.persistentRecordId==rec.recordId && e.persistentRecordRevision==rec.savedRecordRevision && covers(e.persistentRoutesEpoch,e.persistentRecordRevision) && covers(v.collectionEpoch,e.persistentRoutesEpoch) && hash.matches(e.persistentExecutionIdentitySha256) && e.planIdentity==e.persistentExecutionIdentitySha256 && e.planGeneration!=0L && e.temporaryRecordId.isEmpty() && e.temporaryRecordRevision==0L && e.temporaryRoutesEpoch==0L && e.temporaryExecutionIdentitySha256.isEmpty() && e.targetEpoch==0L && e.targetScopeEpoch==0L && e.targetScopeIdentity.isEmpty() && e.templateIdentitySha256.isEmpty() && !e.identityOmitted && e.stage=="settled" && e.startedUnixNs>0 && e.endedUnixNs>=e.startedUnixNs && e.observedUnixNs>=e.endedUnixNs && e.observedUnixNs/1_000_000<=v.observedAtUnixMs && e.ruleIndexKnown && e.ruleIndex==rec.reviewed.originalRuleIndex && e.ruleFingerprint==rec.reviewed.originalRuleFingerprint && e.candidateAdapter==rec.reviewed.selectedPath && e.destinationPort==rec.reviewed.verifiedTarget.port && e.transport==rec.reviewed.verifiedTarget.protocol, "use")
                    }
                }
            }
            ExecuteRequest.OperationCase.PREVIEW_RUNTIME_PERSISTENT_REPAIR -> {
                val p=r.previewRuntimePersistentRepair; val v=result.previewRuntimePersistentRepair
                AndroidScopedPersistentRepairValidation.preview(p,v)
            }
            ExecuteRequest.OperationCase.SET_RUNTIME_PERSISTENT_REPAIR_ENABLED -> {
                val c=r.setRuntimePersistentRepairEnabled; val v=result.setRuntimePersistentRepairEnabled
                check(v.profileId==c.profileId && v.hasMutation() && v.hasResult(),"toggle.response")
                mutation(v.result,c.profileId,Operation.OPERATION_SET_RUNTIME_PERSISTENT_REPAIR_ENABLED)
                check(v.result.recordId==c.recordId && v.result.recordSha256==c.expectedRecordSha256 && covers(v.result.recordRevision,c.expectedRecordRevision) && v.result.recordRevision!=c.expectedRecordRevision && v.result.state==(if(c.enabled) enabled else RuntimePersistentRepairState.RUNTIME_PERSISTENT_REPAIR_STATE_DISABLED),"toggle.correlation")
            }
            ExecuteRequest.OperationCase.APPLY_RUNTIME_PERSISTENT_REPAIR, ExecuteRequest.OperationCase.REVOKE_RUNTIME_PERSISTENT_REPAIR -> {
                val apply=r.hasApplyRuntimePersistentRepair(); val v=if(apply) result.applyRuntimePersistentRepair else result.revokeRuntimePersistentRepair
                val profile=if(apply) r.applyRuntimePersistentRepair.profileId else r.revokeRuntimePersistentRepair.profileId
                check(v.profileId==profile && v.hasMutation() && v.hasResult(),"mutation")
                mutation(v.result,profile,if(apply) Operation.OPERATION_APPLY_RUNTIME_PERSISTENT_REPAIR else Operation.OPERATION_REVOKE_RUNTIME_PERSISTENT_REPAIR)
                if(!apply) { val c=r.revokeRuntimePersistentRepair; check(v.result.recordId==c.recordId && v.result.recordSha256==c.expectedRecordSha256 && covers(v.result.recordRevision,c.expectedRecordRevision) && v.result.recordRevision!=c.expectedRecordRevision,"revoke.result") }
            }
            else -> Unit
        }
    }
    /** Legacy disk metadata only. This does not pass live creation validation. */
    fun historicalPendingRequest(r: ExecuteRequest) {
        if(r.hasApplyRuntimePersistentRepair()) {
            val p=r.applyRuntimePersistentRepair
            check(!p.hasAcknowledgePersistent() && p.hasAcknowledgeExpandedScope() && p.hasAcknowledgePriority() &&
                text(p.profileId,128) && id(p.previewId,"prp1:") && hash.matches(p.previewSha256) && hash.matches(p.expectedCollectionRevision),"historical.apply")
        } else request(r)
    }
    private fun execution(s:RuntimePersistentRepairExecutionStatus,r:RuntimePersistentRepairRecord,at:Long,epoch:Long) {
        check(s.state in setOf("unavailable","pending_install","confirmed_active","confirmed_inactive") && text(s.reasonCode,128) && s.observedAtUnixMs>=at && s.observedAtUnixMs-at<=5_000,"execution")
        if(s.state=="unavailable") { check(s.snapshotSha256.isEmpty() && s.snapshotGeneration==0L && s.collectionEpoch==0L && s.collectionSha256.isEmpty() && s.ownerEpoch.isEmpty() && s.recordId.isEmpty() && s.recordRevision==0L && s.recordSha256.isEmpty() && s.executionSha256.isEmpty(),"execution.unavailable"); return }
        check(hash.matches(s.snapshotSha256) && hash.matches(s.collectionSha256) && s.snapshotGeneration!=0L && s.collectionEpoch!=0L && covers(epoch,s.collectionEpoch) && text(s.ownerEpoch,128) && s.recordId==r.recordId && s.recordRevision==r.savedRecordRevision && s.recordSha256==r.recordSha256 && (s.executionSha256.isEmpty() || hash.matches(s.executionSha256)),"execution.identity")
        if(s.state=="confirmed_active") check(r.state==enabled && covers(s.collectionEpoch,r.recordRevision) && hash.matches(s.executionSha256),"execution.active")
        if(s.state=="confirmed_inactive") check(r.state!=enabled && s.executionSha256.isEmpty() && covers(s.collectionEpoch,r.recordRevision),"execution.inactive")
    }
    fun query(v:QueryMutationResponse) {
        val expected=v.receipt.ref.operation in mutations && v.receipt.state==MutationState.MUTATION_STATE_COMMITTED
        check(v.hasPersistentRepair()==expected,"query.presence")
        if(expected) { check(!v.hasTargetClear() && !v.hasTemporaryTargetRoute(),"query.unrelated"); mutation(v.persistentRepair,v.committedProfileId,v.receipt.ref.operation) }
    }
    private fun mutation(v:RuntimePersistentRepairMutationResult,profile:String,operation:Operation) {
        check(v.profileId==profile && text(profile,128) && id(v.recordId,"prr1:") && v.recordRevision!=0L && hash.matches(v.recordSha256) && hash.matches(v.collectionRevision) && v.collectionEpoch!=0L && covers(v.collectionEpoch,v.recordRevision) && (if(operation==Operation.OPERATION_SET_RUNTIME_PERSISTENT_REPAIR_ENABLED) v.state in setOf(enabled,RuntimePersistentRepairState.RUNTIME_PERSISTENT_REPAIR_STATE_DISABLED) else v.state==(if(operation==Operation.OPERATION_APPLY_RUNTIME_PERSISTENT_REPAIR) enabled else revoked)),"mutation.result")
    }
}
