package app.netpilot.android

import app.netpilot.contract.v1.*

/** Checks bounded, correlated projections. It never infers reachability or grants route permission. */
internal object AndroidRuntimeTemporaryTargetValidation {
    private val hash = Regex("sha256:[0-9a-f]{64}")
    private val recordID = Regex("ttr1:[0-9a-f]{32}")
    private val previewID = Regex("ttrp1:[0-9a-f]{32}")
    private val active = RuntimeTemporaryTargetRouteState.RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_ACTIVE
    private val revoked = RuntimeTemporaryTargetRouteState.RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_REVOKED
    private val unavailable = RuntimeTemporaryTargetExecutionState.RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_UNAVAILABLE
    private val confirmedActive = RuntimeTemporaryTargetExecutionState.RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_ACTIVE
    private val confirmedInactive = RuntimeTemporaryTargetExecutionState.RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_INACTIVE
    private val pending = RuntimeTemporaryTargetExecutionState.RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_PENDING_INSTALL
    private val mutations = setOf(Operation.OPERATION_APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE, Operation.OPERATION_REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE)
    private fun check(value: Boolean, field: String) {
        if (!value) throw AndroidControlV1ProviderDataException("temporary_target.$field", "temporary route projection is invalid or miscorrelated")
    }
    private fun text(value: String, max: Int) = value.isNotBlank() && value == value.trim() &&
        value.toByteArray(Charsets.UTF_8).size <= max && value.none(Char::isISOControl)
    private fun covers(newer: Long, older: Long) = java.lang.Long.compareUnsigned(newer, older) >= 0
    private fun identity(target: RuntimeTargetIdentity) {
        check(target.kind in setOf("domain", "ipv4", "ipv6") && text(target.value, 253) && target.port in 1..65535 &&
            target.protocol in setOf("tcp", "udp") && target.family in setOf("any", "ipv4", "ipv6") &&
            target.value.none { it in "/@?#" }, "target")
    }
    fun path(path: PathRef) {
        check(when (path.type) {
            PathType.PATH_TYPE_DIRECT -> path.name.isEmpty()
            PathType.PATH_TYPE_NODE, PathType.PATH_TYPE_PROXY_GROUP -> text(path.name, 512)
            else -> false
        }, "path")
    }
    fun scope(scope: RuntimeTemporaryTargetMatchScope): RuntimeTargetIdentity {
        val target = when (scope.scopeCase) {
            RuntimeTemporaryTargetMatchScope.ScopeCase.EXACT_TARGET -> scope.exactTarget
            RuntimeTemporaryTargetMatchScope.ScopeCase.DOMAIN_AND_VERIFIED_ADDRESSES -> {
                val value = scope.domainAndVerifiedAddresses
                check(value.hasTarget() && value.target.kind == "domain" && value.addressesCount in 1..8, "scope.addresses")
                val addresses = value.addressesList.map { it.address }
                check(addresses == addresses.distinct().sorted(), "scope.address_order")
                value.addressesList.forEach {
                    check(text(it.address, 45) && it.address.all { c -> c in "0123456789abcdef:." } &&
                        hash.matches(it.verificationIdentitySha256) && it.verifiedAtUnixMs > 0 &&
                        it.validUntilUnixMs > it.verifiedAtUnixMs, "scope.address_evidence")
                }
                value.target
            }
            else -> { check(false, "scope"); RuntimeTargetIdentity.getDefaultInstance() }
        }
        identity(target)
        return target
    }
    private fun observation(ref: RuntimeTemporaryTargetObservationRef) {
        check(hash.matches(ref.scopeIdentitySha256) && ref.scopeEpoch != 0L && ref.targetEpoch != 0L &&
            ref.hasTarget() && text(ref.attemptId, 128) && ref.stage == "settled", "observation")
        identity(ref.target)
    }
    private fun boundPath(path: RuntimeTemporaryTargetBoundPath, authority: RuntimeTemporaryTargetRouteAuthority) {
        check(path.hasPath() && path.profileId == authority.profileId && path.profileContentSha256 == authority.profileContentSha256 &&
            path.graphGeneration == authority.graphGeneration, "bound_path")
        path(path.path)
    }
    private fun authority(value: RuntimeTemporaryTargetRouteAuthority, profile: String) {
        check(value.profileId == profile && text(profile, 128) &&
            listOf(value.profileContentSha256, value.configurationRevision, value.artifactSha256, value.catalogIdentitySha256,
                value.ruleRevision, value.proxyRevision, value.policySha256, value.graphSha256).all(hash::matches) &&
            text(value.ownerEpoch, 128) && text(value.networkContextId, 256) &&
            listOf(value.nativeEpoch, value.graphGeneration, value.androidNetworkGeneration, value.networkGeneration,
                value.dnsEpoch, value.routeEpoch).all { it != 0L } &&
            value.transport in setOf(RuntimeNetworkTransport.RUNTIME_NETWORK_TRANSPORT_WIFI,
                RuntimeNetworkTransport.RUNTIME_NETWORK_TRANSPORT_ETHERNET, RuntimeNetworkTransport.RUNTIME_NETWORK_TRANSPORT_CELLULAR,
                RuntimeNetworkTransport.RUNTIME_NETWORK_TRANSPORT_OTHER) && value.hasRule(), "authority")
        val rule = value.rule
        check(text(rule.ruleSpace, 512) && rule.hasRuleIndex() && hash.matches(rule.ruleFingerprint) &&
            hash.matches(rule.constraintSha256) && rule.resolutionKind in setOf("concrete_rule", "profile_fallback") && rule.hasOriginalPath(), "rule")
        boundPath(rule.originalPath, value)
    }
    fun request(request: ExecuteRequest) {
        when (request.operationCase) {
            ExecuteRequest.OperationCase.READ_RUNTIME_TEMPORARY_TARGET_ROUTE -> {
                val read = request.readRuntimeTemporaryTargetRoute
                when (read.selectorCase) {
                    ReadRuntimeTemporaryTargetRouteRequest.SelectorCase.TARGET_SLOT -> {
                        check(text(read.targetSlot.profileId, 128) && read.targetSlot.hasTarget(), "selector")
                        identity(read.targetSlot.target)
                    }
                    ReadRuntimeTemporaryTargetRouteRequest.SelectorCase.RECORD -> check(text(read.record.profileId, 128) && recordID.matches(read.record.recordId), "selector")
                    ReadRuntimeTemporaryTargetRouteRequest.SelectorCase.PROFILE_ID -> check(text(read.profileId, 128), "selector")
                    else -> check(false, "selector")
                }
            }
            ExecuteRequest.OperationCase.PREVIEW_RUNTIME_TEMPORARY_TARGET_ROUTE -> {
                val value = request.previewRuntimeTemporaryTargetRoute
                // Historical projections remain readable, but new creation
                // must join the separately reviewed current opaque scope.
                check(value.hasScoped() || value.comparisonReference.isNotEmpty(), "preview.scoped_required")
                AndroidScopedTemporaryTargetValidation.request(value)
            }
            ExecuteRequest.OperationCase.APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE -> {
                val value = request.applyRuntimeTemporaryTargetRoute
                check(text(value.profileId, 128) && previewID.matches(value.previewId) && hash.matches(value.previewSha256) &&
                    hash.matches(value.expectedSlotRevision), "apply")
            }
            ExecuteRequest.OperationCase.REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE -> {
                val value = request.revokeRuntimeTemporaryTargetRoute
                check(text(value.profileId, 128) && recordID.matches(value.recordId) && value.expectedRecordRevision != 0L &&
                    hash.matches(value.expectedRecordSha256) && hash.matches(value.expectedSlotRevision), "revoke")
            }
            else -> Unit
        }
    }
    fun result(request: ExecuteRequest, result: ExecuteResponse) {
        when (request.operationCase) {
            ExecuteRequest.OperationCase.READ_RUNTIME_TEMPORARY_TARGET_ROUTE -> read(request.readRuntimeTemporaryTargetRoute, result.readRuntimeTemporaryTargetRoute)
            ExecuteRequest.OperationCase.PREVIEW_RUNTIME_TEMPORARY_TARGET_ROUTE -> preview(request.previewRuntimeTemporaryTargetRoute, result.previewRuntimeTemporaryTargetRoute)
            ExecuteRequest.OperationCase.APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE,
            ExecuteRequest.OperationCase.REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE -> {
                val apply = request.hasApplyRuntimeTemporaryTargetRoute()
                val response = if (apply) result.applyRuntimeTemporaryTargetRoute else result.revokeRuntimeTemporaryTargetRoute
                val profile = if (apply) request.applyRuntimeTemporaryTargetRoute.profileId else request.revokeRuntimeTemporaryTargetRoute.profileId
                check(response.profileId == profile && response.hasMutation() && response.hasResult(), "mutation")
                mutation(response.result, profile, if (apply) Operation.OPERATION_APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE else Operation.OPERATION_REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE)
                if (!apply) {
                    val command = request.revokeRuntimeTemporaryTargetRoute
                    check(response.result.recordId == command.recordId && response.result.recordSha256 == command.expectedRecordSha256 &&
                        covers(response.result.recordRevision, command.expectedRecordRevision), "revoke.result")
                }
            }
            else -> Unit
        }
    }
    fun query(response: QueryMutationResponse) {
        val expected = response.receipt.ref.operation in mutations && response.receipt.state == MutationState.MUTATION_STATE_COMMITTED
        check(response.hasTemporaryTargetRoute() == expected, "query.result_presence")
        if (expected) {
            check(!response.hasTargetClear(), "query.unrelated_result")
            mutation(response.temporaryTargetRoute, response.committedProfileId, response.receipt.ref.operation)
        }
    }
    private fun mutation(value: RuntimeTemporaryTargetRouteMutationResult, profile: String, operation: Operation) {
        check(value.profileId == profile && text(profile, 128) && recordID.matches(value.recordId) && value.recordRevision != 0L &&
            hash.matches(value.recordSha256) && hash.matches(value.slotRevision) && value.expiresAtUnixMs > 0 &&
            value.temporaryRoutesEpoch != 0L && covers(value.temporaryRoutesEpoch, value.recordRevision) && value.appliesToNewConnections &&
            value.state == (if (operation == Operation.OPERATION_APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE) active else revoked), "mutation.result")
    }
    private fun read(request: ReadRuntimeTemporaryTargetRouteRequest, value: ReadRuntimeTemporaryTargetRouteResponse) {
        val profile = when (request.selectorCase) {
            ReadRuntimeTemporaryTargetRouteRequest.SelectorCase.TARGET_SLOT -> request.targetSlot.profileId
            ReadRuntimeTemporaryTargetRouteRequest.SelectorCase.RECORD -> request.record.profileId
            else -> request.profileId
        }
        check(value.profileId == profile && value.hasSourceStateVersion() && hash.matches(value.configurationRevision) &&
            value.temporaryRoutesEpoch != 0L && value.observedAtUnixMs > 0 && value.complete && value.recordsCount <= 80 &&
            value.recordsList.map { it.recordId }.toSet().size == value.recordsCount, "read")
        AndroidCoreStateVersion.fromProto(value.sourceStateVersion, "temporary_target.source_state_version")
        check(if (request.hasTargetSlot()) hash.matches(value.slotRevision) else value.slotRevision.isEmpty(), "read.slot")
        check(value.hasEmptySlotExecutionStatus() == (request.hasTargetSlot() && value.recordsCount == 0), "read.empty_status")
        if (value.hasEmptySlotExecutionStatus()) execution(value.emptySlotExecutionStatus, null, value.observedAtUnixMs)
        if (request.hasRecord()) check(value.recordsCount <= 1 && value.recordsList.all { it.recordId == request.record.recordId }, "read.record")
        value.recordsList.forEach { record ->
            record(record, profile, value.temporaryRoutesEpoch, value.observedAtUnixMs)
            if (request.hasTargetSlot()) check((if (record.hasScoped()) record.scoped.source.target else scope(record.matchScope)) == request.targetSlot.target && record.slotRevision == value.slotRevision, "read.target")
        }
        check(value.recordsList.count { it.state == active } <= 16, "read.active_limit")
        check(value.recordsList.sumOf { it.recentUsesCount + it.scopedRecentUsesCount } <= 64, "read.use_limit")
    }
    private fun record(value: RuntimeTemporaryTargetRouteRecord, profile: String, epoch: Long, at: Long) {
        if (value.hasScoped()) {
            AndroidScopedTemporaryTargetValidation.record(value, profile, epoch, at)
            return
        }
        check(value.scopedRecentUsesCount == 0, "record.scoped_uses")
        check(recordID.matches(value.recordId) && value.recordRevision != 0L && covers(epoch, value.recordRevision) &&
            hash.matches(value.recordSha256) && hash.matches(value.slotRevision) && value.state in setOf(active, revoked,
                RuntimeTemporaryTargetRouteState.RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_EXPIRED,
                RuntimeTemporaryTargetRouteState.RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_INVALIDATED) && text(value.reasonCode, 128) &&
            value.hasAuthority() && value.hasMatchScope() && value.hasSelectedPath() && value.hasSourceObservation() && value.hasExecutionStatus() &&
            value.mode == "exclusive_path" && value.createdAtUnixMs > 0 && value.expiresAtUnixMs > value.createdAtUnixMs &&
            value.expiresAtUnixMs - value.createdAtUnixMs in setOf(300_000L, 900_000L, 1_800_000L) && value.recentUsesCount <= 8, "record")
        authority(value.authority, profile)
        boundPath(value.selectedPath, value.authority)
        observation(value.sourceObservation)
        check(scope(value.matchScope) == value.sourceObservation.target, "record.observation")
        execution(value.executionStatus, value, at)
        val uses = value.recentUsesList
        check(uses.map { it.attemptId }.toSet().size == uses.size, "uses.duplicate")
        uses.forEach { event ->
            check(event.routeSelectionKind == "temporary" && !event.hasPersistentRouteFields() && event.temporaryRecordId == value.recordId && event.temporaryRecordRevision != 0L &&
                covers(value.recordRevision, event.temporaryRecordRevision) && covers(event.temporaryRoutesEpoch, event.temporaryRecordRevision) &&
                hash.matches(event.temporaryExecutionIdentitySha256) && event.planIdentity == event.temporaryExecutionIdentitySha256 && event.planGeneration != 0L &&
                event.targetScopeIdentity.isEmpty() && event.targetScopeEpoch == 0L && event.targetEpoch == 0L && event.templateIdentitySha256.isEmpty() &&
                event.stage == "settled" && !event.identityOmitted && event.endedUnixNs > 0 && event.ownerEpoch == value.authority.ownerEpoch &&
                event.ruleIndexKnown && event.ruleIndex == value.authority.rule.ruleIndex && event.ruleFingerprint == value.authority.rule.ruleFingerprint &&
                event.destinationPort == value.sourceObservation.target.port && event.transport == value.sourceObservation.target.protocol, "uses.identity")
        }
    }
    private fun execution(value: RuntimeTemporaryTargetRouteExecutionStatus, record: RuntimeTemporaryTargetRouteRecord?, at: Long) {
        if (value.installationReference.isNotEmpty()) {
            AndroidScopedTemporaryTargetValidation.execution(value, record, at)
            return
        }
        check(value.state in setOf(unavailable, pending, confirmedActive, confirmedInactive) && text(value.reasonCode, 128) &&
            value.observedAtUnixMs >= at && value.observedAtUnixMs - at <= 5_000, "execution.observation")
        if (value.state == unavailable) {
            check(value.snapshotSha256.isEmpty() && value.snapshotGeneration == 0L && value.temporaryRoutesEpoch == 0L &&
                value.collectionIdentitySha256.isEmpty() && value.recordId.isEmpty() && value.recordRevision == 0L &&
                value.recordIdentitySha256.isEmpty() && value.executionIdentitySha256.isEmpty() && value.ownerEpoch.isEmpty(), "execution.unavailable")
            return
        }
        check(hash.matches(value.snapshotSha256) && value.snapshotGeneration != 0L && value.temporaryRoutesEpoch != 0L &&
            hash.matches(value.collectionIdentitySha256) && text(value.ownerEpoch, 128) &&
            (value.executionIdentitySha256.isEmpty() || hash.matches(value.executionIdentitySha256)), "execution.publication")
        if (record == null) {
            check(value.state != confirmedActive && value.recordId.isEmpty() && value.recordRevision == 0L &&
                value.recordIdentitySha256.isEmpty() && value.executionIdentitySha256.isEmpty(), "execution.empty")
        } else {
            check(value.recordId == record.recordId && value.recordRevision != 0L && covers(record.recordRevision, value.recordRevision) &&
                value.recordIdentitySha256 == record.recordSha256, "execution.record")
            if (value.state == confirmedActive) check(record.state == active && value.recordRevision == record.recordRevision &&
                value.ownerEpoch == record.authority.ownerEpoch && hash.matches(value.executionIdentitySha256) &&
                value.observedAtUnixMs < record.expiresAtUnixMs && covers(value.temporaryRoutesEpoch, record.recordRevision), "execution.active")
            if (value.state == confirmedInactive) check(record.state != active && value.executionIdentitySha256.isEmpty() &&
                covers(value.temporaryRoutesEpoch, record.recordRevision), "execution.inactive")
        }
    }
    private fun preview(request: PreviewRuntimeTemporaryTargetRouteRequest, value: PreviewRuntimeTemporaryTargetRouteResponse) {
        if (request.hasScoped() || request.comparisonReference.isNotEmpty()) {
            AndroidScopedTemporaryTargetValidation.preview(request, value)
            return
        }
        check(!value.hasScoped(), "preview.scoped_response")
        check(value.profileId == request.profileId && value.hasSourceStateVersion() && value.slotRevision == request.expectedSlotRevision &&
            value.hasAuthority() && value.hasMatchScope() && value.candidatesCount in 1..256 && value.appliesToNewConnections &&
            value.durationSeconds == (if (request.durationSeconds == 0) 900 else request.durationSeconds), "preview.result")
        AndroidCoreStateVersion.fromProto(value.sourceStateVersion, "temporary_target.source_state_version")
        authority(value.authority, request.profileId)
        check(value.authority.configurationRevision == request.expectedConfigurationRevision && scope(value.matchScope) == request.observation.target &&
            value.hasSelectedPath() == request.hasSelectedPath(), "preview.context")
        check(value.candidatesList.map { it.path }.toSet().size == value.candidatesCount, "preview.candidate_duplicates")
        value.candidatesList.forEach {
            check(it.hasPath() && text(it.reasonCode, 128), "preview.candidate")
            boundPath(it.path, value.authority)
            // Candidate permission is not verification; this protocol version publishes no comparison claim.
            check(it.verifiedLayer.isEmpty() && it.verifiedAtUnixMs == 0L && it.verificationValidUntilUnixMs == 0L, "preview.verification")
        }
        if (value.hasSelectedPath()) {
            boundPath(value.selectedPath, value.authority)
            check(value.selectedPath.path == request.selectedPath && value.candidatesList.any { it.allowed && it.path == value.selectedPath } &&
                previewID.matches(value.previewId) && hash.matches(value.previewSha256) && value.previewValidUntilUnixMs > 0, "preview.lease")
        } else check(value.previewId.isEmpty() && value.previewSha256.isEmpty() && value.previewValidUntilUnixMs == 0L, "preview.candidates_only")
        check(if (value.replacesRecordId.isEmpty()) value.replacesRecordRevision == 0L
            else recordID.matches(value.replacesRecordId) && value.replacesRecordRevision != 0L, "preview.replacement")
    }
}
