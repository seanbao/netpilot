package app.netpilot.android

import app.netpilot.contract.v1.*
import org.junit.Assert.*
import org.junit.Test

class AndroidRuntimeTargetValidationTest {
    private fun identity() = RuntimeTargetIdentity.newBuilder().setKind("domain").setValue("example.test")
        .setPort(443).setProtocol("tcp").setFamily("any").build()
    private fun command() = ClearRuntimeTargetEvidenceRequest.newBuilder().setProfileId("profile-home")
        .setExpectedConfigurationRevision("sha256:" + "a".repeat(64)).setExpectedScopeIdentitySha256("sha256:" + "b".repeat(64))
        .setExpectedScopeEpoch(2).setExpectedTargetEpoch(3).setTarget(identity()).build()
    @Test fun `clear is a typed mutation with the same canonical hash as Go and Dart`() {
        val request = ExecuteRequest.newBuilder().setClearRuntimeTargetEvidence(command()).build()
        assertEquals(Operation.OPERATION_CLEAR_RUNTIME_TARGET_EVIDENCE, request.operationCase.coreRuntimeOperation())
        assertEquals("sha256:345271cb989436d236f1dfd5cac2d96958b5d3dc7a7b56c2324ce9be4f35bfda",
            AndroidControlV1MutationCanonicalizer.canonicalize(request).fingerprint)
        AndroidRuntimeTargetValidation.request(request)
    }
    @Test fun `clear rejects cross target epoch and configuration results`() {
        val command=command()
        val request=ExecuteRequest.newBuilder().setClearRuntimeTargetEvidence(command).build()
        val result=RuntimeTargetClearResult.newBuilder().setConfigurationRevision(command.expectedConfigurationRevision)
            .setScopeIdentitySha256(command.expectedScopeIdentitySha256).setScopeEpoch(command.expectedScopeEpoch)
            .setTarget(command.target).setPreviousTargetEpoch(command.expectedTargetEpoch).setTargetEpoch(4).setAppliesToNewConnections(true)
        fun response()=ExecuteResponse.newBuilder().setClearRuntimeTargetEvidence(ClearRuntimeTargetEvidenceResponse.newBuilder()
            .setProfileId(command.profileId).setMutation(MutationReceipt.getDefaultInstance()).setResult(result)).build()
        AndroidRuntimeTargetValidation.result(request,response())
        result.targetEpoch=3
        assertThrows(AndroidControlV1ProviderDataException::class.java){AndroidRuntimeTargetValidation.result(request,response())}
        result.targetEpoch=4;result.configurationRevision="sha256:"+"c".repeat(64)
        assertThrows(AndroidControlV1ProviderDataException::class.java){AndroidRuntimeTargetValidation.result(request,response())}
    }
    @Test fun `target detail pages remain bounded and retained network is not current`() {
        val request=ExecuteRequest.newBuilder().setReadRuntimeTargetEvidence(ReadRuntimeTargetEvidenceRequest.newBuilder()
            .setFirstPage(RuntimeTargetEvidenceFirstPage.newBuilder().setProfileId("profile-home").setTarget(identity()).setPageSize(2))).build()
        AndroidRuntimeTargetValidation.request(request)
        val page=ReadRuntimeTargetEvidenceResponse.newBuilder().setProfileId("profile-home").setConfigurationRevision("sha256:"+"a".repeat(64))
            .setSourceStateVersion(StateVersion.newBuilder().setLineage("s1:"+"1".repeat(32)).setGeneration(1))
            .setScopeStatus("retained").setSnapshotId("rts1_"+"1".repeat(32)).setSnapshotUnixMs(1000)
            .setRetention(RuntimeTargetRetention.newBuilder().setRetainedScopeOnly(true)).setSelectedTarget(identity()).setComplete(true)
        fun response()=ExecuteResponse.newBuilder().setReadRuntimeTargetEvidence(page).build()
        AndroidRuntimeTargetValidation.result(request,response())
        page.currentNetworkVerified=true
        assertThrows(AndroidControlV1ProviderDataException::class.java){AndroidRuntimeTargetValidation.result(request,response())}
        page.currentNetworkVerified=false
        repeat(3){page.addItems(RuntimeTargetEvidenceItem.newBuilder().setTarget(RuntimeTargetSummary.newBuilder().setTarget(identity()).setEpoch(1))
            .setDetail(RuntimeTargetEvidenceDetail.getDefaultInstance()))};page.totalRetainedItems=3
        assertThrows(AndroidControlV1ProviderDataException::class.java){AndroidRuntimeTargetValidation.result(request,response())}
    }
}
