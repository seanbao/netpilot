package app.netpilot.android
import app.netpilot.contract.v1.*
import org.junit.Assert.*
import org.junit.Test
class AndroidRuntimePersistentRepairValidationTest {
    private val hash="sha256:"+"a".repeat(64)
    private val profile="profile-fixture"
    private fun apply()=ApplyRuntimePersistentRepairRequest.newBuilder().setProfileId(profile).setPreviewId("prp1:"+"b".repeat(32)).setPreviewSha256(hash).setExpectedCollectionRevision(hash).setAcknowledgeExpandedScope(false).setAcknowledgePriority(false).setAcknowledgePersistent(true)
    @Test fun `explicit false remains in command fingerprint and missing presence is rejected`() {
        for(expanded in listOf(false,true)) for(priority in listOf(false,true)) {
            val c=apply().setAcknowledgeExpandedScope(expanded).setAcknowledgePriority(priority).build()
            val request=ExecuteRequest.newBuilder().setApplyRuntimePersistentRepair(c).build()
            val raw=AndroidControlV1MutationCanonicalizer.canonicalize(request).canonicalJSON
            assertEquals("{\"acknowledge_expanded_scope\":$expanded,\"acknowledge_persistent\":true,\"acknowledge_priority\":$priority,\"expected_collection_revision\":\"$hash\",\"preview_id\":\"${c.previewId}\",\"preview_sha256\":\"$hash\",\"profile_id\":\"$profile\"}",raw)
            assertEquals(Operation.OPERATION_APPLY_RUNTIME_PERSISTENT_REPAIR,request.operationCase.internalCoreRuntimeOperation())
        }
        for(c in listOf(apply().clearAcknowledgePriority(),apply().clearAcknowledgeExpandedScope(),apply().clearAcknowledgePersistent(),apply().setAcknowledgePersistent(false))) {
            assertThrows(AndroidControlV1ProviderDataException::class.java) { AndroidRuntimePersistentRepairValidation.request(ExecuteRequest.newBuilder().setApplyRuntimePersistentRepair(c).build()) }
        }
    }
    @Test fun `revoke retains unsigned revision and independent Core operation`() {
        val c=RevokeRuntimePersistentRepairRequest.newBuilder().setProfileId(profile).setRecordId("prr1:"+"b".repeat(32)).setExpectedRecordRevision(-2L).setExpectedRecordSha256(hash).setExpectedCollectionRevision(hash)
        val request=ExecuteRequest.newBuilder().setRevokeRuntimePersistentRepair(c).build()
        assertTrue(AndroidControlV1MutationCanonicalizer.canonicalize(request).canonicalJSON.contains("\"expected_record_revision\":18446744073709551614"))
        assertEquals(Operation.OPERATION_REVOKE_RUNTIME_PERSISTENT_REPAIR,request.operationCase.internalCoreRuntimeOperation())
    }
    @Test fun `empty read cannot borrow another profile`() {
        val request=ExecuteRequest.newBuilder().setReadRuntimePersistentRepairs(ReadRuntimePersistentRepairsRequest.newBuilder().setProfileId(profile)).build()
        val response=ReadRuntimePersistentRepairsResponse.newBuilder().setProfileId(profile).setSourceStateVersion(StateVersion.newBuilder().setLineage("s1:"+"c".repeat(32)).setGeneration(2)).setConfigurationRevision(hash).setCollectionRevision(hash).setCollectionEpoch(1).setObservedAtUnixMs(1000).setComplete(true)
        AndroidRuntimePersistentRepairValidation.request(request)
        AndroidRuntimePersistentRepairValidation.result(request,ExecuteResponse.newBuilder().setReadRuntimePersistentRepairs(response).build())
        assertThrows(AndroidControlV1ProviderDataException::class.java) {AndroidRuntimePersistentRepairValidation.result(request,ExecuteResponse.newBuilder().setReadRuntimePersistentRepairs(response.setProfileId("other")).build())}
    }
    @Test fun `committed query cannot borrow a temporary result`() {
        val query=QueryMutationResponse.newBuilder().setReceipt(MutationReceipt.newBuilder().setRef(MutationRef.newBuilder().setOperation(Operation.OPERATION_APPLY_RUNTIME_PERSISTENT_REPAIR)).setState(MutationState.MUTATION_STATE_COMMITTED)).setCommittedProfileId(profile)
        assertThrows(AndroidControlV1ProviderDataException::class.java) {AndroidRuntimePersistentRepairValidation.query(query.build())}
        query.setPersistentRepair(RuntimePersistentRepairMutationResult.newBuilder().setProfileId(profile).setRecordId("prr1:"+"b".repeat(32)).setRecordRevision(2).setRecordSha256(hash).setCollectionRevision(hash).setCollectionEpoch(2).setState(RuntimePersistentRepairState.RUNTIME_PERSISTENT_REPAIR_STATE_ENABLED))
        AndroidRuntimePersistentRepairValidation.query(query.build())
        query.setTemporaryTargetRoute(RuntimeTemporaryTargetRouteMutationResult.getDefaultInstance())
        assertThrows(AndroidControlV1ProviderDataException::class.java) {AndroidRuntimePersistentRepairValidation.query(query.build())}
    }
    @Test fun `scope requires both domain and address conditions`() {
        val valid=RuntimePersistentRepairScope.newBuilder().addDomains("download.example").addAddressProviders("actual-cidrs").build()
        AndroidRuntimePersistentRepairValidation.scope(valid)
        for(invalid in listOf(valid.toBuilder().clearDomains(),valid.toBuilder().clearAddressProviders(),valid.toBuilder().addDomains("download.example"))) {
            assertThrows(AndroidControlV1ProviderDataException::class.java){AndroidRuntimePersistentRepairValidation.scope(invalid.build())}
        }
    }
}
