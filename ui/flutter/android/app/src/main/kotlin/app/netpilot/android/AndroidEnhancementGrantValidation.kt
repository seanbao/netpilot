package app.netpilot.android

import app.netpilot.contract.v1.*

/** Typed desired consent metadata only: no field here attests a native flow. */
internal object AndroidEnhancementGrantValidation {
    private val hash = Regex("sha256:[0-9a-f]{64}")
    private fun check(ok: Boolean, field: String) {
        if (!ok) throw AndroidControlV1ProviderDataException("enhancement_grant.$field", "enhancement grant projection is invalid or miscorrelated")
    }
    private fun text(v: String) = v.isNotBlank() && v == v.trim() && v.toByteArray().size <= 256 && v.none(Char::isISOControl)
    private fun target(t: RuntimeTargetIdentity) = t.kind in setOf("domain", "ipv4", "ipv6") && text(t.value) && t.value.length <= 253 &&
        t.port in 1..65535 && t.protocol in setOf("tcp", "udp") && t.family in setOf("any", "ipv4", "ipv6")
    private fun group(g: EnhancementGrantGroupBinding) = text(g.name) && hash.matches(g.semanticSha256) && hash.matches(g.memberSetSha256)
    private fun rule(r: EnhancementGrantRuleBinding) = text(r.ruleSpace) && hash.matches(r.ruleFingerprint) && text(r.kind) &&
        r.originalAdapterType in setOf("direct", "node", "group") && text(r.originalAdapter) && hash.matches(r.originalAdapterSha256) &&
        (!r.hasOriginalGroup() || group(r.originalGroup))
    private fun scope(s: EnhancementGrantScope): Boolean = when (s.scopeCase) {
        EnhancementGrantScope.ScopeCase.GROUP -> group(s.group)
        EnhancementGrantScope.ScopeCase.RULE -> rule(s.rule)
        EnhancementGrantScope.ScopeCase.TARGET -> {
            val t=s.target
            target(RuntimeTargetIdentity.newBuilder().setKind(t.kind).setValue(t.value).setPort(t.port).setProtocol(t.protocol).setFamily(t.family).build()) && t.hasRule() && rule(t.rule)
        }
        else -> false
    }
    private fun permissions(p: EnhancementGrantPermissions) = p.hasWithinOriginalGroup() && p.hasDirectToProxy() && p.hasProxyToDirect() && p.hasActiveProbe() && p.hasHedge() &&
        (!p.backgroundHandshake || p.activeProbe && (p.proxyToDirect || p.directToProxy && p.otherGroupsCount == 1)) &&
        p.otherGroupsCount<=16 && p.otherGroupsList.all(::group) && p.otherGroupsList.map{it.name}.distinct().size==p.otherGroupsCount
    fun frozenReview(p: EnhancementGrantReview) {
        check(text(p.profileId) && text(p.reviewId) && listOf(p.reviewSha256,p.configurationRevision,p.collectionRevision,p.slotRevision,p.scopeSha256).all(hash::matches) &&
            p.validUntilUnixMs>0 && p.hasScope() && scope(p.scope) && p.hasPermissions() && permissions(p.permissions), "pending.review")
    }
    fun frozenRecord(p: EnhancementGrantRecord) {
        check(p.schemaVersion==1 && text(p.recordId) && p.revision!=0L && hash.matches(p.identitySha256) && p.hasSource() && text(p.source.profileId) &&
            hash.matches(p.source.contentSha256) && hash.matches(p.source.configurationRevision) && p.hasScope() && scope(p.scope) && p.hasPermissions() && permissions(p.permissions), "pending.record")
    }
    private fun intent(p: EnhancementGrantPermissionIntent) = p.hasWithinOriginalGroup() && p.hasDirectToProxy() && p.hasProxyToDirect() && p.hasActiveProbe() && p.hasHedge() &&
        (!p.backgroundHandshake || p.activeProbe && (p.proxyToDirect || p.directToProxy && p.otherGroupNamesCount == 1)) &&
        p.otherGroupNamesCount <= 64 && p.otherGroupNamesList.distinct().size == p.otherGroupNamesCount && p.otherGroupNamesList.all(::text)
    fun request(r: ExecuteRequest) {
        when (r.operationCase) {
            ExecuteRequest.OperationCase.READ_ENHANCEMENT_GRANTS -> check(text(r.readEnhancementGrants.profileId), "read.profile")
            ExecuteRequest.OperationCase.READ_ENHANCEMENT_GRANT_CHOICES -> {
                val c=r.readEnhancementGrantChoices
                val isTarget=c.kind==EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_TARGET
                check(text(c.profileId) && c.hasExpectedStateVersion() && hash.matches(c.expectedConfigurationRevision) && hash.matches(c.expectedArtifactSha256) && Regex("rm1:[0-9a-f]{32}:[1-9][0-9]{0,18}").matches(c.expectedOwnerEpoch) && c.limit in 1..128 && c.offset >= 0 && c.kind in setOf(EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_GROUP,EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_RULE,EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_TARGET), "choices")
                check(if(isTarget) c.offset<=256 && (!c.hasTarget() || target(c.target)) && (!c.hasExpectedChoicesRevision() || hash.matches(c.expectedChoicesRevision)) && (c.offset==0 || c.hasExpectedChoicesRevision())
                    else !c.hasTarget() && !c.hasExpectedChoicesRevision(), "choices.target")
                AndroidCoreStateVersion.fromProto(c.expectedStateVersion,"enhancement_grant.expected_state_version")
            }
            ExecuteRequest.OperationCase.PREVIEW_ENHANCEMENT_GRANT -> {
                val c=r.previewEnhancementGrant
                check(text(c.profileId) && c.hasExpectedStateVersion() && hash.matches(c.expectedConfigurationRevision) && hash.matches(c.catalogIdentitySha256) && c.hasPermissions() && intent(c.permissions) &&
                    when(c.scopeCase) {
                        PreviewEnhancementGrantRequest.ScopeCase.GROUP -> text(c.group.groupName)
                        PreviewEnhancementGrantRequest.ScopeCase.RULE -> c.rule.hasBindingOrdinal()
                        PreviewEnhancementGrantRequest.ScopeCase.TARGET -> text(c.target.observationRef) && c.target.hasTarget() && target(c.target.target)
                        else -> false
                    }, "preview")
            }
            ExecuteRequest.OperationCase.CONFIRM_ENHANCEMENT_GRANT -> {
                val c=r.confirmEnhancementGrant
                check(text(c.profileId) && text(c.reviewId) && listOf(c.reviewSha256,c.expectedCollectionRevision,c.expectedSlotRevision).all(hash::matches), "confirm")
            }
            ExecuteRequest.OperationCase.REVOKE_ENHANCEMENT_GRANT -> {
                val c=r.revokeEnhancementGrant
                check(text(c.profileId) && text(c.recordId) && c.expectedRecordRevision != 0L && listOf(c.expectedRecordSha256,c.expectedCollectionRevision,c.expectedSlotRevision).all(hash::matches), "revoke")
            }
            else -> Unit
        }
    }
    fun result(r: ExecuteRequest, v: ExecuteResponse) {
        when(r.operationCase) {
            ExecuteRequest.OperationCase.READ_ENHANCEMENT_GRANT_CHOICES -> {
                val c=r.readEnhancementGrantChoices; val p=v.readEnhancementGrantChoices
                check(p.profileId == c.profileId && p.hasSourceStateVersion() && p.configurationRevision == c.expectedConfigurationRevision && hash.matches(p.catalogIdentitySha256) && p.kind == c.kind && p.groupsCount+p.rulesCount+p.targetsCount <= c.limit && p.nextOffset >= 0 && p.nextOffset <= p.totalChoices, "choices.result")
                // Catalog admission may retire retained learning before returning this read's source.
                check(AndroidCoreStateVersion.fromProto(p.sourceStateVersion,"enhancement_grant.source_state_version").covers(
                    AndroidCoreStateVersion.fromProto(c.expectedStateVersion,"enhancement_grant.expected_state_version")), "choices.result.source_state_version")
                when(c.kind) {
                    EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_TARGET -> {
                        check(p.groupsCount==0 && p.rulesCount==0 && p.targetReviewSupported && hash.matches(p.choicesRevision) &&
                            (!c.hasExpectedChoicesRevision() || p.choicesRevision==c.expectedChoicesRevision) && p.nextOffset.toLong()==c.offset.toLong()+p.targetsCount &&
                            p.targetsList.map{it.observationRef}.distinct().size==p.targetsCount && (p.nextOffset==p.totalChoices || p.targetsCount>0), "choices.target.result")
                        p.targetsList.forEach { t -> check(text(t.observationRef) && t.hasTarget() && target(t.target) && (!c.hasTarget() || t.target==c.target) &&
                            t.hasRule() && text(t.rule.ruleSpace) && hash.matches(t.rule.ruleFingerprint) && text(t.rule.originalAdapter) &&
                            t.issuedAtUnixMs>0 && t.validUntilUnixMs>t.issuedAtUnixMs, "choices.target.row") }
                    }
                    EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_GROUP -> check(p.rulesCount==0 && p.targetsCount==0 && p.choicesRevision.isEmpty(), "choices.group")
                    EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_RULE -> check(p.groupsCount==0 && p.targetsCount==0 && p.choicesRevision.isEmpty(), "choices.rule")
                    else -> check(false,"choices.kind")
                }
            }
            ExecuteRequest.OperationCase.PREVIEW_ENHANCEMENT_GRANT -> {
                val c=r.previewEnhancementGrant; val p=v.previewEnhancementGrant.review; val a=p.permissions; val b=c.permissions
                frozenReview(p)
                val sameScope=when(c.scopeCase) {
                    PreviewEnhancementGrantRequest.ScopeCase.GROUP -> p.scope.hasGroup() && p.scope.group.name==c.group.groupName
                    PreviewEnhancementGrantRequest.ScopeCase.RULE -> p.scope.hasRule() && p.scope.rule.bindingOrdinal==c.rule.bindingOrdinal
                    PreviewEnhancementGrantRequest.ScopeCase.TARGET -> p.scope.hasTarget() && p.scope.target.let { t ->
                        RuntimeTargetIdentity.newBuilder().setKind(t.kind).setValue(t.value).setPort(t.port).setProtocol(t.protocol).setFamily(t.family).build()==c.target.target }
                    else -> false
                }
                check(p.profileId==c.profileId && p.configurationRevision==c.expectedConfigurationRevision && a.withinOriginalGroup==b.withinOriginalGroup && a.directToProxy==b.directToProxy && a.proxyToDirect==b.proxyToDirect && a.activeProbe==b.activeProbe && a.backgroundHandshake==b.backgroundHandshake && a.hedge==b.hedge && a.otherGroupsList.map{it.name}==b.otherGroupNamesList && sameScope, "preview.result")
            }
            ExecuteRequest.OperationCase.READ_ENHANCEMENT_GRANTS -> {
                val p=v.readEnhancementGrants
                check(p.profileId==r.readEnhancementGrants.profileId && p.hasSourceStateVersion() && hash.matches(p.configurationRevision) && hash.matches(p.collectionRevision) && p.slotsCount<=192, "read.result")
                AndroidCoreStateVersion.fromProto(p.sourceStateVersion,"enhancement_grant.source_state_version")
                p.slotsList.forEach { s ->
                    check(s.profileId==p.profileId && hash.matches(s.scopeSha256) && hash.matches(s.slotRevision) && s.hasRecord() &&
                        s.desiredState in setOf("active", "needs_review", "imported_pending_review", "revoked", "expired"), "slot")
                    frozenRecord(s.record)
                    // Inactive portable provenance keeps its original source. It is not current consent.
                    check(s.desiredState!="active" || s.record.source.profileId==p.profileId, "slot.source")
                }
            }
            ExecuteRequest.OperationCase.CONFIRM_ENHANCEMENT_GRANT, ExecuteRequest.OperationCase.REVOKE_ENHANCEMENT_GRANT -> {
                val confirm=r.hasConfirmEnhancementGrant(); val p=if(confirm) v.confirmEnhancementGrant else v.revokeEnhancementGrant
                val profile=if(confirm) r.confirmEnhancementGrant.profileId else r.revokeEnhancementGrant.profileId
                check(p.hasMutation() && p.hasResult() && p.result.profileId==profile && text(p.result.recordId) && p.result.revision!=0L && hash.matches(p.result.recordSha256) && hash.matches(p.result.slotRevision) && p.result.desiredState==(if(confirm) "active" else "revoked"),"mutation.result")
                if(!confirm) check(p.result.recordId==r.revokeEnhancementGrant.recordId,"revoke.correlation")
            }
            else -> Unit
        }
    }
    fun query(v: QueryMutationResponse) {
        val expected=v.hasReceipt() && v.receipt.state==MutationState.MUTATION_STATE_COMMITTED && v.receipt.ref.operation in setOf(Operation.OPERATION_CONFIRM_ENHANCEMENT_GRANT,Operation.OPERATION_REVOKE_ENHANCEMENT_GRANT)
        check(v.hasEnhancementGrant()==expected,"query.presence")
        if(expected) check(v.hasCommittedProfileId() && v.enhancementGrant.profileId==v.committedProfileId && text(v.enhancementGrant.recordId) && v.enhancementGrant.revision!=0L && hash.matches(v.enhancementGrant.recordSha256) && hash.matches(v.enhancementGrant.slotRevision),"query.result")
    }
}
