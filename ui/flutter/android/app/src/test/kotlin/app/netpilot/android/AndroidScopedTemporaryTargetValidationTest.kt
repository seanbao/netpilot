package app.netpilot.android

import app.netpilot.contract.v1.*
import org.junit.Assert.*
import org.junit.Test

private const val stNow = 1_800_000_000_000L
private fun stHash(c: Char = 'a') = "sha256:" + c.toString().repeat(64)
private fun stTarget() = RuntimeTargetIdentity.newBuilder().setKind("domain").setValue("temporary.example")
    .setPort(443).setProtocol("tcp").setFamily("any").build()
private fun stPublication() = RuntimeEnhancementTargetCachePublication.newBuilder().setOwnerEpoch("owner:original")
    .setArtifactSha256(stHash()).setNativeEpoch(-1L).setRuleRevision("rule:original").setProxyRevision("proxy:original").build()
private fun stCandidate(ref: String, leaf: String, generation: Long = -1L) = RuntimeTemporaryTargetScopedCandidate.newBuilder()
    .setCandidateReference(ref).setDirection(if (leaf == "DIRECT") "direct" else "proxy").setRootName("AUTO")
    .setRootRuntimeIdentity("rn1:" + "a".repeat(32)).setLeafName(leaf).addAdapterChain("AUTO").addAdapterChain(leaf)
    .addGenerations(RuntimeTemporaryTargetScopedChainGeneration.newBuilder().setObjectIdentity("native-object:original")
        .setChildIdentity("native-child:$leaf").setGeneration(generation)).build()
private fun stSource(selected: Boolean = true) = RuntimeTemporaryTargetScopedContext.newBuilder()
    .setSchemaVersion(1).setGrant(RuntimeTemporaryTargetScopedGrant.newBuilder().setProfileId("p")
        .setProfileContentSha256(stHash()).setConfigurationRevision(stHash()).setRecordId("egr1:" + "a".repeat(32))
        .setRecordRevision(-1L).setRecordSha256(stHash()).setCollectionRevision(stHash()).setSlotRevision(stHash())
        .setScopeSha256(stHash()).setCatalogIdentitySha256(stHash()).setPublication(stPublication())
        .setIssuedAtUnixMs(stNow - 4000).setValidUntilUnixMs(stNow + 26_000))
    .setCaptureReference("actual-prepared:one").setObservationReference("actual-observed:one").setTarget(stTarget())
    .setRuleSpace("main").setBindingOrdinal(7).setActualRuleIndex(0).setRuleFingerprint("rule-fingerprint:actual")
    .setOriginalAdapter("AUTO").setNetworkContextId("actual-network:one").setDnsContextId("actual-dns:one")
    .setPublication(stPublication()).setIssuedAtUnixMs(stNow - 1000).setValidUntilUnixMs(stNow + 25_000)
    .setOriginalObservedAtUnixMs(stNow - 3000).setObservationValidUntilUnixMs(stNow + 27_000)
    .setCatalogCaptureId("actual-catalog:one").setEnhancementCaptureId("actual-enhancement:one")
    .setHostSource("explicit").setHostConfidence("observed").setOriginalCandidateReference("actual-branch:original").setOriginalDirection("direct")
    .addCandidates(stCandidate("actual-branch:original", "DIRECT")).addCandidates(stCandidate("actual-branch:selected", "demo"))
    .setObservation(RuntimeTemporaryTargetScopedObservation.newBuilder().setAttemptReference("actual-settled:one")
        .setStartedAtUnixMs(stNow - 3000).setSettledAtUnixMs(stNow - 2000).setDialOutcome("failed")
        .setOriginalDestinationIp("93.184.216.34").setDestinationIp("93.184.216.34"))
    .also { if (selected) it.setSelectedCandidate(stCandidate("actual-branch:selected", "demo")) }.build()
private fun stRequest(selected: Boolean = true) = PreviewRuntimeTemporaryTargetRouteRequest.newBuilder().setProfileId("p")
    .setExpectedConfigurationRevision(stHash()).setExpectedSlotRevision(stHash()).setScoped(RuntimeTemporaryTargetScopedReference.newBuilder()
        .setExpectedStateVersion(testCoreStateVersionProto(8)).setCatalogIdentitySha256(stHash()).setObservationReference("actual-observed:one")
        .setTarget(stTarget()).setGrantRecordId("egr1:" + "a".repeat(32)).setGrantRecordRevision(-1L).setGrantRecordSha256(stHash()).setGrantSlotRevision(stHash()))
    .also { if (selected) it.setSelectedCandidateReference("actual-branch:selected") }.build()
private fun stPreview(selected: Boolean = true) = PreviewRuntimeTemporaryTargetRouteResponse.newBuilder().setProfileId("p")
    .setSourceStateVersion(testCoreStateVersionProto(8)).setSlotRevision(stHash()).setDurationSeconds(900).setAppliesToNewConnections(true)
    .setScoped(stSource(selected)).also { if (selected) it.setPreviewId("ttrp1:" + "b".repeat(32)).setPreviewSha256(stHash()).setPreviewValidUntilUnixMs(stNow + 25_000) }.build()
private fun stUnknown() = RuntimeTemporaryTargetRouteExecutionStatus.newBuilder()
    .setState(RuntimeTemporaryTargetExecutionState.RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_UNAVAILABLE)
    .setReasonCode("native_execution_not_observed").setObservedAtUnixMs(stNow).build()
private fun stRecord() = RuntimeTemporaryTargetRouteRecord.newBuilder().setRecordId("ttr1:" + "c".repeat(32)).setRecordRevision(5)
    .setRecordSha256(stHash()).setSlotRevision(stHash()).setState(RuntimeTemporaryTargetRouteState.RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_ACTIVE)
    .setReasonCode("temporary_active").setMode("exclusive_path").setCreatedAtUnixMs(stNow).setExpiresAtUnixMs(stNow + 900_000)
    .setExecutionStatus(stUnknown()).setScoped(RuntimeTemporaryTargetScopedRecord.newBuilder().setSchemaVersion(1)
        .setRecordId("ttr1:" + "c".repeat(32)).setRevision(5).setIdentitySha256(stHash()).setProfileId("p")
        .setCreatedAtUnixMs(stNow).setExpiresAtUnixMs(stNow + 900_000).setSource(stSource().toBuilder().clearCandidates()
            .addCandidates(stSource().selectedCandidate))).build()
private fun stReadRequest() = ExecuteRequest.newBuilder().setReadRuntimeTemporaryTargetRoute(ReadRuntimeTemporaryTargetRouteRequest.newBuilder()
    .setTargetSlot(RuntimeTemporaryTargetSlotSelector.newBuilder().setProfileId("p").setTarget(stTarget()))).build()
private fun stReadResult(r: RuntimeTemporaryTargetRouteRecord) = ExecuteResponse.newBuilder().setReadRuntimeTemporaryTargetRoute(
    ReadRuntimeTemporaryTargetRouteResponse.newBuilder().setProfileId("p").setSourceStateVersion(testCoreStateVersionProto(9))
        .setConfigurationRevision(stHash()).setSlotRevision(stHash()).setTemporaryRoutesEpoch(6).setObservedAtUnixMs(stNow).setComplete(true).addRecords(r)).build()
private fun stProofSource() = stSource().toBuilder().setIssuedAtUnixMs(stNow).setValidUntilUnixMs(stNow + 29_000)
    .setGrant(stSource().grant.toBuilder().setIssuedAtUnixMs(stNow - 100).setValidUntilUnixMs(stNow + 29_900))
    .setOriginalObservedAtUnixMs(stNow - 9000).setObservationValidUntilUnixMs(stNow - 1000)
    .setHostSource("hosts").setHostConfidence("corroborated").setDnsValidUntilUnixMs(stNow - 1000)
    .setObservation(stSource().observation.toBuilder().setStartedAtUnixMs(stNow - 8990).setSettledAtUnixMs(stNow - 8500)
        .setDialOutcome("returned_connection"))
    .addVerifiedAddresses(RuntimeTemporaryTargetVerifiedAddress.newBuilder().setAddress("93.184.216.34")
        .setVerificationIdentitySha256(stHash('b')).setVerifiedAtUnixMs(stNow - 2000).setValidUntilUnixMs(stNow + 118_000)).build()
private fun stProofRequest() = stRequest().toBuilder().clearScoped().setComparisonReference("actual-completed-job:one").build()
private fun stProofPreview() = stPreview().toBuilder().setSourceStateVersion(testCoreStateVersionProto(9))
    .setScoped(stProofSource()).setPreviewValidUntilUnixMs(stNow + 29_000).build()

class AndroidScopedTemporaryTargetValidationTest {
    private fun preview(q: PreviewRuntimeTemporaryTargetRouteRequest, r: PreviewRuntimeTemporaryTargetRouteResponse) {
        val command = ExecuteRequest.newBuilder().setPreviewRuntimeTemporaryTargetRoute(q).build()
        AndroidRuntimeTemporaryTargetValidation.request(command)
        AndroidRuntimeTemporaryTargetValidation.result(command, ExecuteResponse.newBuilder().setPreviewRuntimeTemporaryTargetRoute(r).build())
    }
    @Test fun `completed comparison proof alone permits fresh short review without renewing historical observation or DNS`() {
        preview(stProofRequest(), stProofPreview())
        val withOriginalReference = stRequest().toBuilder().setComparisonReference(stProofRequest().comparisonReference).build()
        preview(withOriginalReference, stProofPreview()) // Same lineage; fresh Core generation.
        AndroidScopedTemporaryTargetValidation.reviewedContext(stProofSource(), "p")
        val record = stRecord().toBuilder().setScoped(stRecord().scoped.toBuilder().setSource(stProofSource().toBuilder()
            .clearCandidates().addCandidates(stProofSource().selectedCandidate))).build()
        AndroidRuntimeTemporaryTargetValidation.result(stReadRequest(), stReadResult(record))
        assertTrue(stProofSource().observationValidUntilUnixMs < stProofSource().issuedAtUnixMs)
        assertTrue(stProofSource().dnsValidUntilUnixMs < stProofSource().issuedAtUnixMs)
        assertEquals(stNow - 9000, stProofPreview().scoped.originalObservedAtUnixMs)
    }
    @Test fun `missing proof old source late verification and widened fresh review remain invalid`() {
        for (q in listOf(stProofRequest().toBuilder().clearComparisonReference().build(),
            stProofRequest().toBuilder().clearSelectedCandidateReference().build(),
            stProofRequest().toBuilder().setObservation(RuntimeTemporaryTargetObservationRef.getDefaultInstance()).build())) {
            assertThrows(AndroidControlV1ProviderDataException::class.java) { preview(q, stProofPreview()) }
        }
        val source = stProofSource()
        for (bad in listOf(source.toBuilder().clearVerifiedAddresses().build(),
            source.toBuilder().setVerifiedAddresses(0, source.verifiedAddressesList.single().toBuilder()
                .setVerifiedAtUnixMs(source.observationValidUntilUnixMs)).build(),
            source.toBuilder().setDnsValidUntilUnixMs(stNow - 3000).build(),
            source.toBuilder().setIssuedAtUnixMs(stNow - 3000).setValidUntilUnixMs(stNow + 25_000)
                .setGrant(source.grant.toBuilder().setIssuedAtUnixMs(stNow - 3100).setValidUntilUnixMs(stNow + 26_000)).build(),
            source.toBuilder().setVerifiedAddresses(0, source.verifiedAddressesList.single().toBuilder()
                .setValidUntilUnixMs(stNow + 118_001)).build(),
            source.toBuilder().setVerifiedAddresses(0, source.verifiedAddressesList.single().toBuilder()
                .setValidUntilUnixMs(stNow + 28_000)).build(),
            source.toBuilder().setValidUntilUnixMs(stNow + 30_001).build(),
            source.toBuilder().setGrant(source.grant.toBuilder().setPublication(stPublication().toBuilder().setNativeEpoch(1))).build())) {
            assertThrows(AndroidControlV1ProviderDataException::class.java) {
                preview(stProofRequest(), stProofPreview().toBuilder().setScoped(bad).build())
            }
        }
        assertThrows(AndroidControlV1ProviderDataException::class.java) {
            preview(stRequest(), stProofPreview().toBuilder().setScoped(source.toBuilder().clearVerifiedAddresses()).build())
        }
        assertThrows(AndroidControlV1ProviderDataException::class.java) {
            preview(stRequest().toBuilder().setComparisonReference("actual-completed-job:one").setScoped(stRequest().scoped.toBuilder()
                .setGrantRecordSha256(stHash('f'))).build(), stProofPreview())
        }
        assertThrows(AndroidControlV1ProviderDataException::class.java) {
            preview(stRequest().toBuilder().setComparisonReference("actual-completed-job:one").setScoped(stRequest().scoped.toBuilder()
                .setExpectedStateVersion(testCoreStateVersionProto(10))).build(), stProofPreview())
        }
    }
    @Test fun `selected and candidate-only preview retain original reference lifetime and index zero`() {
        preview(stRequest(), stPreview())
        preview(stRequest(false), stPreview(false))
        assertTrue(stPreview().scoped.hasActualRuleIndex())
        assertEquals(0, stPreview().scoped.actualRuleIndex)
        assertEquals(7, stPreview().scoped.bindingOrdinal)
        assertTrue(stPreview().scoped.observation.settledAtUnixMs < stPreview().scoped.issuedAtUnixMs)
        assertEquals(-1L, stPreview().scoped.candidatesList.first().generationsList.first().generation)
        // A leaf has no native selection edge; no fake generation is required.
        val s = stSource(false).toBuilder().clearCandidates()
            .addCandidates(stSource(false).candidatesList.first().toBuilder().clearGenerations())
            .addCandidates(stSource(false).candidatesList.last().toBuilder().clearGenerations()).build()
        preview(stRequest(false), stPreview(false).toBuilder().setScoped(s).build())
    }
    @Test fun `manual review accepts all authorized candidates and allows selecting the last`() {
        val source = stSource(false).toBuilder()
        for (index in source.candidatesCount until 81) {
            source.addCandidates(stCandidate("backup:$index", "node-$index"))
        }
        preview(stRequest(false), stPreview(false).toBuilder().setScoped(source).build())

        val last = source.candidatesList.last()
        source.setSelectedCandidate(last)
        val request = stRequest().toBuilder().setSelectedCandidateReference(last.candidateReference).build()
        preview(request, stPreview().toBuilder().setScoped(source).build())
        source.addCandidates(stCandidate("overflow", "overflow"))
        assertThrows(AndroidControlV1ProviderDataException::class.java) {
            preview(request, stPreview().toBuilder().setScoped(source).build())
        }
    }
    @Test fun `mixed legacy fields omitted actual index unrelated actor and renewed original deadline reject`() {
        for (q in listOf(stRequest().toBuilder().setObservation(RuntimeTemporaryTargetObservationRef.getDefaultInstance()).build(),
            stRequest().toBuilder().setSelectedPath(PathRef.newBuilder().setType(PathType.PATH_TYPE_DIRECT)).build(),
            stRequest().toBuilder().setVerifiedComparisonIdentitySha256(stHash()).build())) {
            assertThrows(AndroidControlV1ProviderDataException::class.java) { preview(q, stPreview()) }
        }
        for (r in listOf(stPreview().toBuilder().setAuthority(RuntimeTemporaryTargetRouteAuthority.getDefaultInstance()).build(),
            stPreview().toBuilder().setScoped(stSource().toBuilder().clearActualRuleIndex()).build(),
            stPreview().toBuilder().setScoped(stSource().toBuilder().setSelectedCandidate(stSource().selectedCandidate.toBuilder().setCandidateReference("demo"))).build(),
            stPreview().toBuilder().setScoped(stSource().toBuilder().setObservationValidUntilUnixMs(stNow + 30_000)).build(),
            stPreview().toBuilder().setPreviewValidUntilUnixMs(stNow + 30_000).build(),
            stPreview().toBuilder().setScoped(stSource().toBuilder().setGrant(stSource().grant.toBuilder().setRecordRevision(0))).build())) {
            assertThrows(AndroidControlV1ProviderDataException::class.java) { preview(stRequest(), r) }
        }
        assertThrows(AndroidControlV1ProviderDataException::class.java) { preview(stRequest(false), stPreview()) }
    }
    @Test fun `desired record and actual holder active pending inactive are distinct from old snapshots`() {
        val record = stRecord()
        AndroidRuntimeTemporaryTargetValidation.result(stReadRequest(), stReadResult(record))
        val status = RuntimeTemporaryTargetRouteExecutionStatus.newBuilder().setReasonCode("native_current_record_installed")
            .setObservedAtUnixMs(stNow).setInstallationReference("actual-native-holder:one").setTemporaryRoutesEpoch(6)
            .setRecordId(record.recordId).setRecordRevision(5).setRecordIdentitySha256(record.recordSha256).setOwnerEpoch(stPublication().ownerEpoch)
        val revoked = record.toBuilder().setRecordRevision(6).setState(RuntimeTemporaryTargetRouteState.RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_REVOKED).build()
        for ((r, s) in listOf(record to status.clone().setState(RuntimeTemporaryTargetExecutionState.RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_PENDING_INSTALL).build(),
            record to status.clone().setState(RuntimeTemporaryTargetExecutionState.RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_ACTIVE).build(),
            revoked to status.clone().setState(RuntimeTemporaryTargetExecutionState.RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_INACTIVE).build())) {
            AndroidRuntimeTemporaryTargetValidation.result(stReadRequest(), stReadResult(r.toBuilder().setExecutionStatus(s).build()))
        }
        for (bad in listOf(status.clone().setState(RuntimeTemporaryTargetExecutionState.RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_ACTIVE).setSnapshotSha256(stHash()).build(),
            status.clone().setState(RuntimeTemporaryTargetExecutionState.RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_ACTIVE).clearInstallationReference().build(),
            status.clone().setState(RuntimeTemporaryTargetExecutionState.RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_INACTIVE).build())) {
            assertThrows(AndroidControlV1ProviderDataException::class.java) {
                AndroidRuntimeTemporaryTargetValidation.result(stReadRequest(), stReadResult(record.toBuilder().setExecutionStatus(bad).build()))
            }
        }
    }
    @Test fun `settled long flow use retains immutable source identity maximum bytes and no learned health`() {
        val record = stRecord()
        val use = RuntimeTemporaryTargetScopedUse.newBuilder().setSchemaVersion(1).setAttemptReference("actual-native-use:one")
            .setRecordId(record.recordId).setRecordRevision(record.scoped.revision).setRecordSha256(record.recordSha256)
            .setStartedAtUnixMs(stNow - 900_000).setSettledAtUnixMs(stNow).setDialOutcome("returned_connection")
            .setCandidateReference(record.scoped.source.selectedCandidate.candidateReference).addAllAdapterChain(record.scoped.source.selectedCandidate.adapterChainList)
            .setOriginalDestinationIp("93.184.216.34").setDestinationIp("93.184.216.34").setUploadBytes(-1L).setDownloadBytes(-1L)
        val source = record.scoped.source.toBuilder().setIssuedAtUnixMs(stNow - 905_000).setValidUntilUnixMs(stNow - 880_000)
            .setOriginalObservedAtUnixMs(stNow - 907_000).setObservationValidUntilUnixMs(stNow - 877_000)
            .setGrant(record.scoped.source.grant.toBuilder().setIssuedAtUnixMs(stNow - 909_000).setValidUntilUnixMs(stNow - 879_000))
            .setObservation(record.scoped.source.observation.toBuilder().setStartedAtUnixMs(stNow - 907_000).setSettledAtUnixMs(stNow - 906_000))
        val historic = record.toBuilder().setCreatedAtUnixMs(stNow - 900_000).setExpiresAtUnixMs(stNow)
            .setRecordRevision(6).setState(RuntimeTemporaryTargetRouteState.RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_EXPIRED)
            .setScoped(record.scoped.toBuilder().setCreatedAtUnixMs(stNow - 900_000).setExpiresAtUnixMs(stNow).setSource(source))
            .addScopedRecentUses(use).build()
        val parsed = RuntimeTemporaryTargetRouteRecord.parseFrom(historic.toByteArray())
        AndroidRuntimeTemporaryTargetValidation.result(stReadRequest(), stReadResult(parsed))
        assertEquals(-1L, parsed.scopedRecentUsesList.single().downloadBytes)
        assertEquals(0, parsed.recentUsesCount)
        for (bad in listOf(parsed.toBuilder().addScopedRecentUses(use).build(),
            parsed.toBuilder().setScopedRecentUses(0, use.clone().setCandidateReference("other")) .build(),
            parsed.toBuilder().setScopedRecentUses(0, use.clone().setRecordRevision(6)).build())) {
            assertThrows(AndroidControlV1ProviderDataException::class.java) {
                AndroidRuntimeTemporaryTargetValidation.result(stReadRequest(), stReadResult(bad))
            }
        }
    }
}
