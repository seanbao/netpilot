package app.netpilot.android

import app.netpilot.contract.v1.*
import org.junit.Assert.*
import org.junit.Test

private const val temporaryNow = 1_800_000_000_000L
private fun th(c: Char = 'a') = "sha256:" + c.toString().repeat(64)
private fun temporaryTarget() = RuntimeTargetIdentity.newBuilder().setKind("domain").setValue("example.test")
    .setPort(443).setProtocol("tcp").setFamily("any").build()
private fun temporaryScope() = RuntimeTemporaryTargetMatchScope.newBuilder().setExactTarget(temporaryTarget()).build()
private fun temporaryPath() = PathRef.newBuilder().setType(PathType.PATH_TYPE_DIRECT).build()
private fun temporaryBound() = RuntimeTemporaryTargetBoundPath.newBuilder().setPath(temporaryPath()).setProfileId("p")
    .setProfileContentSha256(th()).setGraphGeneration(-1L).build()
private fun temporaryAuthority() = RuntimeTemporaryTargetRouteAuthority.newBuilder().setProfileId("p")
    .setProfileContentSha256(th()).setConfigurationRevision(th()).setOwnerEpoch("rm1:" + "a".repeat(32) + ":1")
    .setArtifactSha256(th()).setCatalogIdentitySha256(th()).setNativeEpoch(-1L).setRuleRevision(th()).setProxyRevision(th())
    .setPolicySha256(th()).setGraphSha256(th()).setGraphGeneration(-1L).setNetworkContextId(th())
    .setAndroidNetworkGeneration(1).setNetworkGeneration(-1L).setDnsEpoch(1).setRouteEpoch(1)
    .setTransport(RuntimeNetworkTransport.RUNTIME_NETWORK_TRANSPORT_WIFI).setIpv4Available(true)
    .setRule(RuntimeTemporaryTargetRuleBinding.newBuilder().setRuleSpace("main").setRuleIndex(0).setRuleFingerprint(th())
        .setResolutionKind("concrete_rule").setOriginalPath(temporaryBound()).setConstraintSha256(th())).build()
private fun temporaryObservation() = RuntimeTemporaryTargetObservationRef.newBuilder().setScopeIdentitySha256(th())
    .setScopeEpoch(-1L).setTargetEpoch(-1L).setTarget(temporaryTarget()).setAttemptId("attempt:one").setStage("settled").build()
private fun temporaryUnavailable() = RuntimeTemporaryTargetRouteExecutionStatus.newBuilder()
    .setState(RuntimeTemporaryTargetExecutionState.RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_UNAVAILABLE)
    .setReasonCode("native_execution_not_observed").setObservedAtUnixMs(temporaryNow).build()
private fun temporaryRecord() = RuntimeTemporaryTargetRouteRecord.newBuilder().setRecordId("ttr1:" + "a".repeat(32))
    .setRecordRevision(5).setRecordSha256(th()).setSlotRevision(th()).setState(RuntimeTemporaryTargetRouteState.RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_ACTIVE)
    .setReasonCode("temporary_active").setAuthority(temporaryAuthority()).setMatchScope(temporaryScope()).setSelectedPath(temporaryBound())
    .setMode("exclusive_path").setCreatedAtUnixMs(temporaryNow - 1000).setExpiresAtUnixMs(temporaryNow - 1000 + 900_000)
    .setSourceObservation(temporaryObservation()).setExecutionStatus(temporaryUnavailable()).build()
private fun temporaryRead() = ExecuteRequest.newBuilder().setReadRuntimeTemporaryTargetRoute(ReadRuntimeTemporaryTargetRouteRequest.newBuilder()
    .setTargetSlot(RuntimeTemporaryTargetSlotSelector.newBuilder().setProfileId("p").setTarget(temporaryTarget()))).build()
private fun temporaryPage(record: RuntimeTemporaryTargetRouteRecord? = temporaryRecord()) = ReadRuntimeTemporaryTargetRouteResponse.newBuilder()
    .setProfileId("p").setSourceStateVersion(testCoreStateVersionProto(6)).setConfigurationRevision(th()).setSlotRevision(th())
    .setTemporaryRoutesEpoch(6).setObservedAtUnixMs(temporaryNow).setComplete(true).also {
        if (record == null) it.setEmptySlotExecutionStatus(temporaryUnavailable()) else it.addRecords(record)
    }.build()
private fun temporaryResult(page: ReadRuntimeTemporaryTargetRouteResponse) = ExecuteResponse.newBuilder().setReadRuntimeTemporaryTargetRoute(page).build()
private fun temporaryApply() = ExecuteRequest.newBuilder().setApplyRuntimeTemporaryTargetRoute(ApplyRuntimeTemporaryTargetRouteRequest.newBuilder()
    .setProfileId("p").setPreviewId("ttrp1:" + "b".repeat(32)).setPreviewSha256(th('b')).setExpectedSlotRevision(th())).build()
private fun temporaryRevoke() = ExecuteRequest.newBuilder().setRevokeRuntimeTemporaryTargetRoute(RevokeRuntimeTemporaryTargetRouteRequest.newBuilder()
    .setProfileId("p").setRecordId("ttr1:" + "a".repeat(32)).setExpectedRecordRevision(-1L).setExpectedRecordSha256(th()).setExpectedSlotRevision(th())).build()
private fun temporaryMutationRef(command: ExecuteRequest) = MutationRef.newBuilder().setOperation(command.operationCase.coreMutationOperation())
    .setCreatedUnixMs(temporaryNow).setExpiresUnixMs(temporaryNow + 60000).setLogicalId("m1:$temporaryNow:${temporaryNow + 60000}:${"a".repeat(32)}")
    .setPayloadFingerprint(AndroidControlV1MutationCanonicalizer.canonicalize(command).fingerprint).build()

class AndroidRuntimeTemporaryTargetValidationTest {
    @Test fun `record and empty slot accept truthful unavailable projections and unsigned generations`() {
        for (page in listOf(temporaryPage(), temporaryPage(null))) {
            AndroidRuntimeTemporaryTargetValidation.request(temporaryRead())
            AndroidRuntimeTemporaryTargetValidation.result(temporaryRead(), temporaryResult(page))
        }
    }
    @Test fun `execution states distinguish saved active pending revoke and confirmed inactive`() {
        val record = temporaryRecord()
        val status = temporaryUnavailable().toBuilder().setSnapshotSha256(th()).setSnapshotGeneration(-1L)
            .setTemporaryRoutesEpoch(6).setCollectionIdentitySha256(th()).setRecordId(record.recordId).setRecordRevision(5)
            .setRecordIdentitySha256(record.recordSha256).setOwnerEpoch(record.authority.ownerEpoch)
        val pending = status.clone().setState(RuntimeTemporaryTargetExecutionState.RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_PENDING_INSTALL).build()
        val active = status.clone().setState(RuntimeTemporaryTargetExecutionState.RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_ACTIVE)
            .setExecutionIdentitySha256(th('b')).build()
        val revoked = record.toBuilder().setRecordRevision(6).setState(RuntimeTemporaryTargetRouteState.RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_REVOKED).build()
        val inactive = status.clone().setState(RuntimeTemporaryTargetExecutionState.RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_INACTIVE).build()
        for ((r, s) in listOf(record to pending, record to active, revoked to pending, revoked to inactive)) {
            AndroidRuntimeTemporaryTargetValidation.result(temporaryRead(), temporaryResult(temporaryPage(r.toBuilder().setExecutionStatus(s).build())))
        }
        for ((r, s) in listOf(record to inactive, revoked to active, record to active.toBuilder().clearExecutionIdentitySha256().build(),
            record to active.toBuilder().setObservedAtUnixMs(record.expiresAtUnixMs).build(),
            revoked to inactive.toBuilder().setTemporaryRoutesEpoch(5).build(),
            record to temporaryUnavailable().toBuilder().setSnapshotSha256(th()).build())) {
            assertThrows(AndroidControlV1ProviderDataException::class.java) {
                AndroidRuntimeTemporaryTargetValidation.result(temporaryRead(), temporaryResult(temporaryPage(r.toBuilder().setExecutionStatus(s).build())))
            }
        }
    }
    @Test fun `malformed correlation omitted rule index and mixed automatic use cannot cross Host`() {
        val record = temporaryRecord()
        val invalid = listOf(
            temporaryPage().toBuilder().setProfileId("other").build(),
            temporaryPage().toBuilder().setComplete(false).build(),
            temporaryPage().toBuilder().addRecords(record).build(),
            temporaryPage().toBuilder().setTemporaryRoutesEpoch(4).build(),
            temporaryPage(record.toBuilder().setAuthority(record.authority.toBuilder().setRule(record.authority.rule.toBuilder().clearRuleIndex())).build()),
            temporaryPage(record.toBuilder().setMatchScope(temporaryScope().toBuilder().setExactTarget(temporaryTarget().toBuilder().setPort(80))).build()),
            temporaryPage(record.toBuilder().addRecentUses(RuntimeTargetEvent.newBuilder().setRouteSelectionKind("automatic")).build()),
            temporaryPage(null).toBuilder().clearEmptySlotExecutionStatus().build(),
        )
        invalid.forEach { page -> assertThrows(AndroidControlV1ProviderDataException::class.java) {
            AndroidRuntimeTemporaryTargetValidation.result(temporaryRead(), temporaryResult(page))
        } }
    }
    @Test fun `canonical apply and maximum unsigned revoke preserve exact Core lexical payload`() {
        val apply = AndroidControlV1MutationCanonicalizer.canonicalize(temporaryApply())
        assertEquals("""{"expected_slot_revision":"${th()}","preview_id":"ttrp1:${"b".repeat(32)}","preview_sha256":"${th('b')}","profile_id":"p"}""", apply.canonicalJSON)
        val revoke = AndroidControlV1MutationCanonicalizer.canonicalize(temporaryRevoke())
        assertEquals("""{"expected_record_revision":18446744073709551615,"expected_record_sha256":"${th()}","expected_slot_revision":"${th()}","profile_id":"p","record_id":"ttr1:${"a".repeat(32)}"}""", revoke.canonicalJSON)
        assertThrows(AndroidControlV1ProviderDataException::class.java) { AndroidRuntimeTemporaryTargetValidation.request(
            temporaryRevoke().toBuilder().setRevokeRuntimeTemporaryTargetRoute(temporaryRevoke().revokeRuntimeTemporaryTargetRoute.toBuilder().setExpectedRecordRevision(0)).build()) }
    }
    @Test fun `apply revoke and exact recovery query cross binary boundary without active claim`() {
        for (command in listOf(temporaryApply(), temporaryRevoke())) {
            val ref = temporaryMutationRef(command)
            val result = RuntimeTemporaryTargetRouteMutationResult.newBuilder().setProfileId("p").setRecordId("ttr1:" + "a".repeat(32))
                .setRecordRevision(-1L).setRecordSha256(th()).setSlotRevision(th('b')).setExpiresAtUnixMs(temporaryNow + 900_000)
                .setTemporaryRoutesEpoch(-1L).setAppliesToNewConnections(true).setState(if (command.hasApplyRuntimeTemporaryTargetRoute())
                    RuntimeTemporaryTargetRouteState.RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_ACTIVE else RuntimeTemporaryTargetRouteState.RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_REVOKED).build()
            val receipt = MutationReceipt.newBuilder().setRef(ref).setState(MutationState.MUTATION_STATE_COMMITTED)
                .setStateVersion(testCoreStateVersionProto(8)).setTerminalUnixMs(temporaryNow + 10).build()
            val mutation = RuntimeTemporaryTargetRouteMutationResponse.newBuilder().setProfileId("p").setMutation(receipt).setResult(result)
            val response = ExecuteResponse.newBuilder().also {
                if (command.hasApplyRuntimeTemporaryTargetRoute()) it.setApplyRuntimeTemporaryTargetRoute(mutation) else it.setRevokeRuntimeTemporaryTargetRoute(mutation)
            }.build()
            val query = ExecuteRequest.newBuilder().setQueryMutation(QueryMutationRequest.newBuilder().setRef(ref)).build()
            val queryResult = ExecuteResponse.newBuilder().setQueryMutation(QueryMutationResponse.newBuilder().setReceipt(receipt)
                .setCommittedProfileId("p").setTemporaryTargetRoute(result)).build()
            val commits = mutableListOf<AndroidCommittedCoreMutation>()
            val adapter = AndroidCoreControlV1RuntimeOperations({}, { raw ->
                val request = RequestEnvelope.parseFrom(raw)
                ResponseEnvelope.newBuilder().setProtocolVersion(1).setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
                    .setRequestId(request.requestId).setCompletedUnixMs(temporaryNow + 20)
                    .setExecute(if (request.execute.hasQueryMutation()) queryResult else response).build().toByteArray()
            }, commits::add)
            fun envelope(execute: ExecuteRequest) = RequestEnvelope.newBuilder().setProtocolVersion(1).setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
                .setRequestId("temporary-test").setExecute(execute).also { if (execute == command) it.setMutationRef(ref) }.build()
            assertEquals(response, adapter.execute(envelope(command)))
            assertEquals(queryResult, adapter.execute(envelope(query)))
            assertEquals(listOf(ref.operation, ref.operation), commits.map { it.operation })
            assertTrue(commits.all { it.profileID == "p" })
            assertThrows(AndroidControlV1ProviderDataException::class.java) { AndroidRuntimeTemporaryTargetValidation.query(queryResult.queryMutation.toBuilder().clearTemporaryTargetRoute().build()) }
            assertThrows(AndroidControlV1ProviderDataException::class.java) { AndroidRuntimeTemporaryTargetValidation.query(queryResult.queryMutation.toBuilder()
                .setTemporaryTargetRoute(result.toBuilder().setProfileId("other")).build()) }
        }
    }
    @Test fun `preview candidates are not verification and only reviewed opaque branch gets lease`() {
        fun pair(family: String, label: String): Pair<ExecuteRequest, ExecuteResponse> {
            val capture = CapturedFixtureReplay.load(javaClass, family, label)
            val q = capture.request
            val r = capture.response
            assertEquals(q.schemaFingerprint, r.schemaFingerprint)
            assertEquals(q.requestId, r.requestId)
            assertFalse(r.hasError())
            return q.execute to r.execute
        }
        fun validate(q: ExecuteRequest, r: ExecuteResponse) {
            AndroidRuntimeTemporaryTargetValidation.request(q)
            AndroidRuntimeTemporaryTargetValidation.result(q, r)
        }
        // The Core family is a real public transaction with trusted ports;
        // Native11 independently provides actual original/selected actors.
        for ((family, choicesLabel, selectedLabel) in listOf(
            Triple("scoped_temporary_target_core_current", "candidates-only", "selected-preview"),
            Triple("scoped_temporary_native_core_current", "choices", "preview"))) {
            val (q, choices) = pair(family, choicesLabel)
            val (selected, lease) = pair(family, selectedLabel)
            validate(q, choices)
            validate(selected, lease)
            val candidates = choices.previewRuntimeTemporaryTargetRoute
            val preview = lease.previewRuntimeTemporaryTargetRoute
            assertTrue(q.previewRuntimeTemporaryTargetRoute.hasScoped())
            assertTrue(candidates.hasScoped())
            assertFalse(candidates.scoped.hasSelectedCandidate())
            assertTrue(candidates.previewId.isEmpty())
            assertTrue(candidates.previewSha256.isEmpty())
            assertEquals(0L, candidates.previewValidUntilUnixMs)
            assertFalse(candidates.hasAuthority())
            assertFalse(candidates.hasSelectedPath())
            assertEquals(0, candidates.candidatesCount)
            assertTrue(preview.scoped.hasSelectedCandidate())
            assertTrue(preview.previewId.isNotEmpty())
            assertEquals(selected.previewRuntimeTemporaryTargetRoute.selectedCandidateReference,
                preview.scoped.selectedCandidate.candidateReference)
            assertTrue(preview.scoped.candidatesList.any { it == preview.scoped.selectedCandidate })
            assertFalse(preview.hasSelectedPath())
            assertFalse(preview.hasAuthority())
            assertTrue(selected.previewRuntimeTemporaryTargetRoute.comparisonReference.isEmpty())

            for ((badQ, badR) in listOf(q to lease, selected to choices,
                selected.toBuilder().setPreviewRuntimeTemporaryTargetRoute(selected.previewRuntimeTemporaryTargetRoute.toBuilder()
                    .setSelectedCandidateReference("unrelated-opaque-branch")).build() to lease,
                selected.toBuilder().setPreviewRuntimeTemporaryTargetRoute(selected.previewRuntimeTemporaryTargetRoute.toBuilder()
                    .setSelectedPath(temporaryPath())).build() to lease,
                selected.toBuilder().setPreviewRuntimeTemporaryTargetRoute(selected.previewRuntimeTemporaryTargetRoute.toBuilder()
                    .setObservation(temporaryObservation())).build() to lease,
                selected to lease.toBuilder().setPreviewRuntimeTemporaryTargetRoute(preview.toBuilder()
                    .setAuthority(temporaryAuthority())).build(),
                q to choices.toBuilder().setPreviewRuntimeTemporaryTargetRoute(candidates.toBuilder()
                    .addCandidates(RuntimeTemporaryTargetRouteCandidate.newBuilder().setPath(temporaryBound())
                        .setAllowed(true).setVerifiedLayer("tls"))).build())) {
                assertThrows(AndroidControlV1ProviderDataException::class.java) { validate(badQ, badR) }
            }
        }
        val legacy = ExecuteRequest.newBuilder().setPreviewRuntimeTemporaryTargetRoute(
            PreviewRuntimeTemporaryTargetRouteRequest.newBuilder().setProfileId("p").setExpectedConfigurationRevision(th())
                .setExpectedSlotRevision(th()).setObservation(temporaryObservation()).setSelectedPath(temporaryPath())).build()
        assertThrows(AndroidControlV1ProviderDataException::class.java) { AndroidRuntimeTemporaryTargetValidation.request(legacy) }
    }
}
