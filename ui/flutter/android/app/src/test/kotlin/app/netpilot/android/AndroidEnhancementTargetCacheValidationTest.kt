package app.netpilot.android

import app.netpilot.contract.v1.*
import org.junit.Assert.*
import org.junit.Test

/** Typed diagnostic/journal boundary fixtures, not native execution evidence. */
class AndroidEnhancementTargetCacheValidationTest {
    private val hash = "sha256:" + "a".repeat(64)
    private val profile = "profile-home"
    private val now = 1_800_000_000_000L
    private val snapshot = "recps1_" + "A".repeat(32)
    private val cursor = "recpc1_" + "B".repeat(32)
    private val target = RuntimeTargetIdentity.newBuilder().setKind("domain")
        .setValue("example.com").setPort(443).setProtocol("tcp").setFamily("any").build()

    private fun version() = StateVersion.newBuilder().setLineage("s1:" + "a".repeat(32))
        .setGeneration(2).build()

    private fun first(selected: RuntimeTargetIdentity? = null, size: Int = if (selected == null) 8 else 2,
        minimum: StateVersion? = null): ExecuteRequest {
        val value = RuntimeEnhancementTargetCachePageFirst.newBuilder().setProfileId(profile).setPageSize(size)
        if (selected != null) value.setTarget(selected)
        if (minimum != null) value.setMinimumStateVersion(minimum)
        return ExecuteRequest.newBuilder().setReadRuntimeEnhancementTargetCache(
            ReadRuntimeEnhancementTargetCacheRequest.newBuilder().setFirst(value)).build()
    }

    private fun page() = ReadRuntimeEnhancementTargetCacheResponse.newBuilder().setProfileId(profile)
        .setSourceStateVersion(version()).setCacheRevision(hash).setReadRevision(hash)
        .setSnapshotId(snapshot).setSnapshotUnixMs(now).setComplete(true)

    private fun entry() = RuntimeEnhancementTargetCacheEntry.newBuilder().setId(hash)
        .setRecordId("egr1:" + "a".repeat(32)).setTarget(target).setObservedAtUnixMs(now)
        .setSource(source()).setValidUntilUnixMs(now + 300000)
        .addPaths(RuntimeEnhancementTargetCachePathSummary.newBuilder()
            .setPath(RuntimeTargetPath.newBuilder().setType("node").setName("native-opaque-key").setGraphGeneration(1))
            .setIdentityKind("scoped_branch").setCandidateIdentity("actual-captured-branch")
            .setLevel("dial").setRetainedEventCount(1)
            .setSummary(RuntimeTargetLayerSummary.newBuilder().setState("unconfirmed")))

    private fun source() = RuntimeEnhancementTargetCacheSource.newBuilder()
        .setConfigurationRevision(hash).setCatalogIdentitySha256(hash).setRecordSha256(hash).setScopeSha256(hash)
        .setRuleSpace("actual-main").setRuleFingerprint("actual-fingerprint").setOriginalAdapter("Original")
        .setNetworkContextId("actual-network").setDnsContextId("actual-dns")
        .setPublication(RuntimeEnhancementTargetCachePublication.newBuilder().setOwnerEpoch("actual-owner")
            .setArtifactSha256(hash).setNativeEpoch(1).setRuleRevision("actual-rules").setProxyRevision("actual-proxies"))

    private fun retainedComparison(): RuntimeEnhancementTargetTransferEvidence {
        fun path(identity: String, direction: String, trialSamples: Int) =
            RuntimeEnhancementTargetTransferPathSummary.newBuilder().setIdentityKind("scoped_branch")
                .setCandidateIdentity(identity).setDirection(direction).setSampleCount(3).setTrialSampleCount(trialSamples)
                .setLowerBytesPerSecond(80000).setUpperBytesPerSecond(90000)
                .setFirstObservedUnixMs(now - 4000).setLastObservedUnixMs(now - 1000)
                .setMinSampleDurationMs(3000).setMaxSampleDurationMs(3100).setConsistentIdentity(true)
                .addAdapterChain(if (direction == "proxy") "controlled-proxy" else "DIRECT").addAdapterChain("Review")
        val trial = RuntimeEnhancementTargetTransferTrialSummary.newBuilder().setIdentitySha256(hash)
            .setDecisionTrialIdentitySha256("sha256:" + "b".repeat(64)).setBaselineIdentity("baseline")
            .setCandidateIdentity("candidate").setIssuedAtUnixMs(now - 10000).setValidUntilUnixMs(now + 50000)
            .setMaxNewConnections(3).setMaxConcurrentConnections(1).setDialTimeoutMs(1000)
        return RuntimeEnhancementTargetTransferEvidence.newBuilder().setState("comparison_ready")
            .setHistoricalOnly(true).setCreatedAtUnixMs(now - 20000).setValidUntilUnixMs(now + 280000)
            .setComparisonIdentitySha256(hash).setRequestedDestinationRelation("same").setTrial(trial)
            .addPaths(path("baseline", "proxy", 0)).addPaths(path("candidate", "direct", 3))
            .addAdoptions(RuntimeEnhancementTargetTransferAdoption.newBuilder().setAttemptId("ordinary-warm-baseline")
                .setStage("transport_closed").setCandidateIdentity("baseline").setObservedAtUnixMs(now)
                .setUploadBytes(827).setDownloadBytes(1083751).addAdapterChain("controlled-proxy").addAdapterChain("Review")
                .setSelection(RuntimeEnhancementTargetSelectionFacts.newBuilder().setRankBasis("transfer_baseline_retained")
                    .setActualAttemptLane("rank_selected").setSelectedCandidateIdentity("baseline").setComparisonIdentitySha256(hash)))
            .setCurrent(RuntimeEnhancementTargetTransferCurrent.newBuilder().setObservedAtUnixMs(now)
                .setSourceCurrent(true).setPermissionCurrent(true).setReceiptCustodyCurrent(true)
                .setTrial(RuntimeEnhancementTrialBudgetObservation.newBuilder().setIdentitySha256(hash)
                    .setObservedAtUnixMs(now).setUsedConnections(3).setActiveConnections(0).setRemainingConnections(0).setRetired(false)))
            .build()
    }

    private fun executeCapturedTransfer(history: RuntimeEnhancementTargetTransferEvidence): ExecuteResponse {
        val command = first(target)
        val captured = page().setSelectedTarget(target).setTotalEntries(1).setNextOffset(1)
            .addEntries(entry().setTransfer(history))
        val expected = ExecuteResponse.newBuilder().setReadRuntimeEnhancementTargetCache(captured).build()
        val envelope = RequestEnvelope.newBuilder().setProtocolVersion(1).setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
            .setRequestId("retained-comparison-read").setDeadlineUnixMs(now + 30000).setExecute(command).build()
        var sent = 0
        val core = AndroidCoreControlV1RuntimeOperations({}, { raw ->
            sent++
            assertEquals(envelope, RequestEnvelope.parseFrom(raw))
            ResponseEnvelope.newBuilder().setProtocolVersion(1).setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
                .setRequestId(envelope.requestId).setCompletedUnixMs(now).setExecute(expected).build().toByteArray()
        }, { fail("read-only transfer page must not stage a mutation") })
        val actual = core.execute(envelope)
        assertEquals(1, sent)
        assertEquals(expected, actual)
        return actual
    }

    @Test fun `complete OP162 preserves no-advantage comparison and actual retained baseline`() {
        // Modeled current Core response, not a rewritten Native capture or a download-gain claim.
        val history = retainedComparison()
        val actual = executeCapturedTransfer(history).readRuntimeEnhancementTargetCache.entriesList.single().transfer
        assertEquals(history, actual)
        assertEquals("comparison_ready", actual.state)
        assertEquals(hash, actual.comparisonIdentitySha256)
        assertEquals(listOf(3, 3), actual.pathsList.map { it.sampleCount })
        assertEquals("baseline", actual.adoptionsList.single().candidateIdentity)
        assertEquals("transfer_baseline_retained", actual.adoptionsList.single().selection.rankBasis)
        assertTrue(actual.current.sourceCurrent && actual.current.permissionCurrent)
        assertEquals(0, actual.current.trial.remainingConnections)
    }

    @Test fun `complete OP162 rejects unknown or contradictory comparison adoption`() {
        val history = retainedComparison()
        val adoption = history.adoptionsList.single()
        val selection = adoption.selection
        for (invalid in listOf(
            selection.toBuilder().setRankBasis("transfer_baseline_retained_unknown").build(),
            selection.toBuilder().setSelectedCandidateIdentity("foreign-actor").build(),
            selection.toBuilder().setActualAttemptLane("ordered_prebusiness_fallback").build(),
            selection.toBuilder().setActualAttemptLane("trial_candidate").setTrialIdentitySha256(hash).build(),
            selection.toBuilder().setRankBasis("original_rule_preferred").build(),
            selection.toBuilder().setRankBasis("transfer_trial_collecting").build(),
            selection.toBuilder().setComparisonIdentitySha256("malformed").build(),
        )) assertThrows(AndroidControlV1ProviderDataException::class.java) {
            executeCapturedTransfer(history.toBuilder().setAdoptions(0, adoption.toBuilder().setSelection(invalid)).build())
        }
    }

    private fun clear() = ExecuteRequest.newBuilder().setClearRuntimeEnhancementTargetCache(
        ClearRuntimeEnhancementTargetCacheRequest.newBuilder().setProfileId(profile)
            .setExpectedCacheRevision(hash).setAll(ClearAllEnhancementTargetCache.getDefaultInstance()),
    ).build()

    private fun restore() = ExecuteRequest.newBuilder().setRestoreRuntimeEnhancementTargetCache(
        RestoreRuntimeEnhancementTargetCacheRequest.newBuilder().setProfileId(profile)
            .setExpectedCacheRevision(hash).setSnapshotId(hash),
    ).build()

    private fun request(command: ExecuteRequest): RequestEnvelope {
        val operation = command.operationCase.coreMutationOperation()!!
        return RequestEnvelope.newBuilder().setProtocolVersion(1)
            .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT).setRequestId("cache-1")
            .setDeadlineUnixMs(now + 5000).setExecute(command)
            .setMutationRef(MutationRef.newBuilder()
                .setLogicalId("m1:$now:${now + 600000}:" + "a".repeat(32)).setOperation(operation)
                .setPayloadFingerprint(AndroidControlV1MutationCanonicalizer.canonicalize(command).fingerprint)
                .setCreatedUnixMs(now).setExpiresUnixMs(now + 600000)).build()
    }

    private fun reply(request: RequestEnvelope, profileID: String = profile): ByteArray {
        val value = RuntimeEnhancementTargetCacheMutationResponse.newBuilder()
            .setMutation(MutationReceipt.newBuilder().setRef(request.mutationRef)
                .setState(MutationState.MUTATION_STATE_COMMITTED).setStateVersion(version())
                .setTerminalUnixMs(now))
            .setResult(RuntimeEnhancementTargetCacheMutationResult.newBuilder()
                .setProfileId(profileID).setSnapshotId(hash).setAffectedTargets(1))
        val response = ExecuteResponse.newBuilder()
        if (request.execute.hasRestoreRuntimeEnhancementTargetCache())
            response.setRestoreRuntimeEnhancementTargetCache(value)
        else response.setClearRuntimeEnhancementTargetCache(value)
        return ResponseEnvelope.newBuilder().setProtocolVersion(1)
            .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT).setRequestId(request.requestId)
            .setCompletedUnixMs(now).setExecute(response).build().toByteArray()
    }

    @Test fun `all three cache operations are mapped to the actual Core lane`() {
        assertEquals(Operation.OPERATION_READ_RUNTIME_ENHANCEMENT_TARGET_CACHE,
            ExecuteRequest.OperationCase.READ_RUNTIME_ENHANCEMENT_TARGET_CACHE.coreRuntimeOperation())
        assertEquals(Operation.OPERATION_CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE,
            ExecuteRequest.OperationCase.CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE.coreRuntimeOperation())
        assertEquals(Operation.OPERATION_RESTORE_RUNTIME_ENHANCEMENT_TARGET_CACHE,
            ExecuteRequest.OperationCase.RESTORE_RUNTIME_ENHANCEMENT_TARGET_CACHE.coreRuntimeOperation())
    }

    @Test fun `clear-all empty scope is present in the exact Go canonical bytes`() {
        val revision = "sha256:74234e98afe7498fb5daf1f36ac2d78acc339464f950703b8c019892f982b90b"
        val command = clear().toBuilder().setClearRuntimeEnhancementTargetCache(
            clear().clearRuntimeEnhancementTargetCache.toBuilder().setExpectedCacheRevision(revision),
        ).build()
        val result = AndroidControlV1MutationCanonicalizer.canonicalize(command)
        assertEquals("{\"all\":{},\"expected_cache_revision\":\"$revision\",\"profile_id\":\"$profile\"}",
            result.canonicalJSON)
        assertEquals("sha256:cd239875b606b3480abac9320a7757080052574342a04cbdb6368bb9ad07ad60", result.fingerprint)
        assertFalse(result.canonicalJSON.contains("permissions"))
    }

    @Test fun `clear target preserves exact full identity without expanding to all`() {
        val command = clear().toBuilder().setClearRuntimeEnhancementTargetCache(
            clear().clearRuntimeEnhancementTargetCache.toBuilder().setTarget(target),
        ).build()
        val result = AndroidControlV1MutationCanonicalizer.canonicalize(command)
        assertEquals("{\"expected_cache_revision\":\"$hash\",\"profile_id\":\"$profile\",\"target\":{\"family\":\"any\",\"kind\":\"domain\",\"port\":443,\"protocol\":\"tcp\",\"value\":\"example.com\"}}", result.canonicalJSON)
        assertFalse(result.canonicalJSON.contains("\"all\""))
    }

    @Test fun `restore canonical payload has only recorded references not new consent`() {
        val result = AndroidControlV1MutationCanonicalizer.canonicalize(restore())
        assertEquals("{\"expected_cache_revision\":\"$hash\",\"profile_id\":\"$profile\",\"snapshot_id\":\"$hash\"}", result.canonicalJSON)
        assertFalse(result.canonicalJSON.contains("owner"))
        assertFalse(result.canonicalJSON.contains("record"))
    }

    @Test fun `read selector is First or Core cursor and retired wire fields cannot reach JNI`() {
        var calls = 0
        val core = AndroidCoreControlV1RuntimeOperations({}, { calls++; byteArrayOf() }, {})
        val command = ExecuteRequest.newBuilder().setReadRuntimeEnhancementTargetCache(
            ReadRuntimeEnhancementTargetCacheRequest.getDefaultInstance(),
        ).build()
        assertThrows(AndroidControlV1OperationException::class.java) {
            core.execute(RequestEnvelope.newBuilder().setExecute(command).build())
        }
        assertEquals(0, calls)
        for (invalid in listOf(first(size = 9), first(target, 3), first(target, 8), first(minimum = version().toBuilder().setGeneration(0).build()))) {
            assertThrows(AndroidControlV1ProviderDataException::class.java) { AndroidEnhancementTargetCacheValidation.request(invalid) }
        }
        AndroidEnhancementTargetCacheValidation.request(first())
        AndroidEnhancementTargetCacheValidation.request(first(target, 2))
        AndroidEnhancementTargetCacheValidation.request(first(target, 0)) // Core's detail default is two.
        AndroidEnhancementTargetCacheValidation.request(command.toBuilder().setReadRuntimeEnhancementTargetCache(
            ReadRuntimeEnhancementTargetCacheRequest.newBuilder().setPageToken(cursor)).build())
        for (token in listOf("", snapshot, cursor + "=", cursor.dropLast(1), " $cursor", "recpc1_" + "+".repeat(32))) {
            assertThrows(AndroidControlV1ProviderDataException::class.java) {
                AndroidEnhancementTargetCacheValidation.request(command.toBuilder().setReadRuntimeEnhancementTargetCache(
                    ReadRuntimeEnhancementTargetCacheRequest.newBuilder().setPageToken(token)).build())
            }
        }
        // Lite preserves unknown reserved fields. Append retired offset=1 to
        // an otherwise valid new First rather than refreshing an old fixture.
        val retired = ReadRuntimeEnhancementTargetCacheRequest.parseFrom(
            first().readRuntimeEnhancementTargetCache.toByteArray() + byteArrayOf(0x18, 0x01))
        assertThrows(AndroidControlV1ProviderDataException::class.java) {
            AndroidEnhancementTargetCacheValidation.request(command.toBuilder().setReadRuntimeEnhancementTargetCache(retired).build())
        }
    }

    @Test fun `missing explicit clear scope or invalid restore snapshot cannot reach JNI`() {
        var calls = 0
        val core = AndroidCoreControlV1RuntimeOperations({}, { calls++; byteArrayOf() }, {})
        val invalid = listOf(
            clear().toBuilder().setClearRuntimeEnhancementTargetCache(
                clear().clearRuntimeEnhancementTargetCache.toBuilder().clearScope()).build(),
            restore().toBuilder().setRestoreRuntimeEnhancementTargetCache(
                restore().restoreRuntimeEnhancementTargetCache.toBuilder().setSnapshotId("unknown")).build(),
        )
        invalid.forEach { command -> assertThrows(AndroidControlV1OperationException::class.java) {
            core.execute(RequestEnvelope.newBuilder().setExecute(command).build())
        } }
        assertEquals(0, calls)
    }

    @Test fun `First response joins exact target minimum version and bounded frozen pagination`() {
        val command = first(target, minimum = version())
        val page = page().setSelectedTarget(target).setTotalEntries(1).setNextOffset(1).addEntries(entry()).build()
        AndroidEnhancementTargetCacheValidation.result(command,
            ExecuteResponse.newBuilder().setReadRuntimeEnhancementTargetCache(page).build())
        listOf(page.toBuilder().setCacheRevision("bad").build(),
            page.toBuilder().setReadRevision("bad").build(),
            page.toBuilder().setNextOffset(0).build(),
            page.toBuilder().setProfileId("foreign").build(),
            page.toBuilder().clearSelectedTarget().build(),
            page.toBuilder().setSelectedTarget(target.toBuilder().setPort(8443)).build(),
            page.toBuilder().setOffset(1).build(),
            page.toBuilder().setSnapshotId(cursor).build(),
            page.toBuilder().setSnapshotUnixMs(0).build(),
            page.toBuilder().setSourceStateVersion(version().toBuilder().setGeneration(1)).build(),
            page.toBuilder().setSourceStateVersion(version().toBuilder().setLineage("s1:" + "b".repeat(32))).build(),
            page.toBuilder().setComplete(false).build(),
            page.toBuilder().setNextPageToken(cursor).build(),
            page.toBuilder().setEntries(0, entry().setObservedAtUnixMs(now + 1)).build(),
            page.toBuilder().setEntries(0, entry().setValidUntilUnixMs(now)).build()).forEach { invalid ->
            assertThrows(AndroidControlV1ProviderDataException::class.java) {
                AndroidEnhancementTargetCacheValidation.result(command,
                    ExecuteResponse.newBuilder().setReadRuntimeEnhancementTargetCache(invalid).build())
            }
        }
    }

    @Test fun `saved restore scope is actual unique history scope not the current page filter`() {
        val command = first(target)
        val another = target.toBuilder().setPort(8443).build()
        val page = page().setSelectedTarget(target)
            .setSavedSnapshotId(hash).setRestoreValidUntilUnixMs(now + 300000)
            .addSavedTargets(target).addSavedTargets(another).build()
        fun validate(value: ReadRuntimeEnhancementTargetCacheResponse) =
            AndroidEnhancementTargetCacheValidation.result(command,
                ExecuteResponse.newBuilder().setReadRuntimeEnhancementTargetCache(value).build())
        validate(page)
        for (invalid in listOf(page.toBuilder().clearSavedTargets().build(),
            page.toBuilder().addSavedTargets(target).build(),
            page.toBuilder().clearSavedSnapshotId().build(),
            page.toBuilder().setSavedTargets(0, target.toBuilder().setPort(0)).build())) {
            assertThrows(AndroidControlV1ProviderDataException::class.java) { validate(invalid) }
        }
    }

    @Test fun `unknown Host cursor uses Core structure not another Host snapshot registry`() {
        val command = ExecuteRequest.newBuilder().setReadRuntimeEnhancementTargetCache(
            ReadRuntimeEnhancementTargetCacheRequest.newBuilder().setPageToken(cursor)).build()
        val continuation = page().setProfileId("another-valid-profile").setOffset(1).setTotalEntries(2)
            .setNextOffset(2).addEntries(entry()).build()
        AndroidEnhancementTargetCacheValidation.request(command)
        AndroidEnhancementTargetCacheValidation.result(command,
            ExecuteResponse.newBuilder().setReadRuntimeEnhancementTargetCache(continuation).build())
        for (bad in listOf(continuation.toBuilder().setOffset(0).build(),
            continuation.toBuilder().setTotalEntries(3).setComplete(false).setNextPageToken(cursor).build(),
            continuation.toBuilder().setTotalEntries(3).setComplete(false).setNextPageToken("recpc1_" + "_".repeat(31)).build(),
            continuation.toBuilder().setNextOffset(3).build())) {
            assertThrows(AndroidControlV1ProviderDataException::class.java) {
                AndroidEnhancementTargetCacheValidation.result(command,
                    ExecuteResponse.newBuilder().setReadRuntimeEnhancementTargetCache(bad).build())
            }
        }
    }

    @Test fun `frozen Current facets remain captured data without staging mutation or refreshing`() {
        val adoption = RuntimeEnhancementTargetTransferAdoption.newBuilder().setAttemptId("actual-old-return")
            .setStage("adapter_return").setObservedAtUnixMs(now).setCandidateIdentity("actual-captured-branch")
            .setSelection(RuntimeEnhancementTargetSelectionFacts.newBuilder().setRankBasis("original_rule_preferred")
                .setActualAttemptLane("rank_selected").setSelectedCandidateIdentity("actual-captured-branch"))
        val history = RuntimeEnhancementTargetTransferEvidence.newBuilder().setState("no_qualified_samples")
            .setHistoricalOnly(true).setCreatedAtUnixMs(now).setValidUntilUnixMs(now + 300000).addAdoptions(adoption)
            .setCurrent(RuntimeEnhancementTargetTransferCurrent.newBuilder().setObservedAtUnixMs(now)
                .setSourceCurrent(true).setPermissionCurrent(true))
        val command = ExecuteRequest.newBuilder().setReadRuntimeEnhancementTargetCache(
            ReadRuntimeEnhancementTargetCacheRequest.newBuilder().setPageToken(cursor)).build()
        val captured = page().setOffset(1).setTotalEntries(2).setNextOffset(2).addEntries(entry().setTransfer(history))
        AndroidEnhancementTargetCacheValidation.result(command,
            ExecuteResponse.newBuilder().setReadRuntimeEnhancementTargetCache(captured).build())
        val changed = captured.clone().setEntries(0, captured.getEntries(0).toBuilder().setTransfer(history.clone()
            .setCurrent(history.current.toBuilder().setObservedAtUnixMs(now + 30000))))
        assertThrows(AndroidControlV1ProviderDataException::class.java) {
            AndroidEnhancementTargetCacheValidation.result(command,
                ExecuteResponse.newBuilder().setReadRuntimeEnhancementTargetCache(changed).build())
        }
        var staged = 0
        val envelope = RequestEnvelope.newBuilder().setProtocolVersion(1).setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
            .setRequestId("frozen-cursor").setDeadlineUnixMs(now + 30000).setExecute(command).build()
        val core = AndroidCoreControlV1RuntimeOperations({}, { ResponseEnvelope.newBuilder().setProtocolVersion(1)
            .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT).setRequestId(envelope.requestId).setCompletedUnixMs(now + 20000)
            .setExecute(ExecuteResponse.newBuilder().setReadRuntimeEnhancementTargetCache(captured)).build().toByteArray() }, { staged++ })
        core.execute(envelope)
        assertEquals(0, staged)
    }

    @Test fun `each committed cache mutation stages the exact collection refresh consequence`() {
        for (command in listOf(clear(), restore())) {
            val staged = mutableListOf<AndroidCommittedCoreMutation>()
            val core = AndroidCoreControlV1RuntimeOperations({}, { raw -> reply(RequestEnvelope.parseFrom(raw)) }, staged::add)
            val envelope = request(command)
            core.execute(envelope)
            assertEquals(1, staged.size)
            assertEquals(envelope.mutationRef.operation, staged.single().operation)
            assertEquals(envelope.mutationRef.logicalId, staged.single().ref.logicalID)
            assertEquals(profile, staged.single().profileID)
        }
    }

    @Test fun `foreign profile result never stages any route collection refresh`() {
        var staged = 0
        val core = AndroidCoreControlV1RuntimeOperations({}, { raw -> reply(RequestEnvelope.parseFrom(raw), "foreign") }, { staged++ })
        assertThrows(AndroidControlV1ProviderDataException::class.java) { core.execute(request(clear())) }
        assertEquals(0, staged)
    }

    @Test fun `query exposes diagnostic command result only for exact committed cache operation`() {
        val envelope = request(clear())
        val receipt = MutationReceipt.newBuilder().setRef(envelope.mutationRef)
            .setState(MutationState.MUTATION_STATE_COMMITTED).setStateVersion(version()).setTerminalUnixMs(now)
        val value = RuntimeEnhancementTargetCacheMutationResult.newBuilder().setProfileId(profile)
            .setSnapshotId(hash).setAffectedTargets(1)
        val committed = QueryMutationResponse.newBuilder().setReceipt(receipt).setCommittedProfileId(profile)
            .setEnhancementTargetCache(value).build()
        AndroidEnhancementTargetCacheValidation.query(committed)
        assertThrows(AndroidControlV1ProviderDataException::class.java) {
            AndroidEnhancementTargetCacheValidation.query(committed.toBuilder().clearEnhancementTargetCache().build())
        }
        val missing = QueryMutationResponse.newBuilder().setReceipt(receipt.setState(MutationState.MUTATION_STATE_NOT_FOUND)).build()
        AndroidEnhancementTargetCacheValidation.query(missing)
        assertThrows(AndroidControlV1ProviderDataException::class.java) {
            AndroidEnhancementTargetCacheValidation.query(missing.toBuilder().setEnhancementTargetCache(value).build())
        }
    }
}
