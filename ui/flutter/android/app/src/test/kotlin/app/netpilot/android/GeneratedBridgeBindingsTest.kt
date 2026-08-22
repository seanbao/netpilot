package app.netpilot.android

import java.io.File
import java.security.MessageDigest
import app.netpilot.contract.v1.CancelRequest
import app.netpilot.contract.v1.ExecuteRequest
import app.netpilot.contract.v1.ExecuteResponse
import app.netpilot.contract.v1.GetProfileContentRequest
import app.netpilot.contract.v1.GetProfileContentResponse
import app.netpilot.contract.v1.GetProfileDetailRequest
import app.netpilot.contract.v1.GetProfileDetailResponse
import app.netpilot.contract.v1.ListProfilesRequest
import app.netpilot.contract.v1.NegotiateRequest
import app.netpilot.contract.v1.MihomoExecutionSummary
import app.netpilot.contract.v1.Operation
import app.netpilot.contract.v1.Profile
import app.netpilot.contract.v1.ProfileContentDescriptor
import app.netpilot.contract.v1.RequestEnvelope
import app.netpilot.contract.v1.RuntimeMonitorConnectionState
import app.netpilot.contract.v1.SaveProfileRequest
import app.netpilot.contract.v1.SchemaMetadata
import app.netpilot.contract.v1.StateVersion
import app.netpilot.contract.v1.TunnelArtifactExecutionSummary
import app.netpilot.contract.v1.TunnelArtifactTunExecutionMode
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class GeneratedBridgeBindingsTest {
    @Test
    fun `Java lite bindings preserve fingerprint optional enum and oneof semantics`() {
        val descriptor = generateSequence(File(requireNotNull(System.getProperty("user.dir"))).absoluteFile) { it.parentFile }
            .map { File(it, "contracts/netpilot/v1/schema.pb") }.firstOrNull(File::isFile)
            ?: error("shared protobuf descriptor is unavailable")
        val expectedFingerprint = "sha256:" + MessageDigest.getInstance("SHA-256").digest(descriptor.readBytes())
            .joinToString("") { "%02x".format(it.toInt() and 0xff) }
        assertEquals(expectedFingerprint, SchemaMetadata.SCHEMA_FINGERPRINT)
        assertEquals(1, SchemaMetadata.PROTOCOL_VERSION)
        val absentSave = SaveProfileRequest.getDefaultInstance()
        assertFalse(absentSave.hasProfileId())
        val save =
            SaveProfileRequest
                .newBuilder()
                .setSourceName("saved.yaml")
                .setContentDescriptor(
                    ProfileContentDescriptor.newBuilder()
                        .setContentSizeBytes(9)
                        .setContentSha256(
                            "sha256:00eb8a0ecfecb77c25d7e28890b0a2d479966fd1b88274af09fd5c70b7fc0f71",
                        ),
                )
                .setProfileId("profile_000102030405060708090a0b0c0d0e0f")
                .setExpectedProfileContentSha256(
                    "sha256:00eb8a0ecfecb77c25d7e28890b0a2d479966fd1b88274af09fd5c70b7fc0f71",
                )
                .build()
        val decodedSave = SaveProfileRequest.parseFrom(save.toByteArray())
        assertTrue(decodedSave.hasProfileId())
        assertEquals("profile_000102030405060708090a0b0c0d0e0f", decodedSave.profileId)
        val list =
            ListProfilesRequest
                .newBuilder()
                .setPageSize(2)
                .setMinimumStateVersion(
                    StateVersion.newBuilder()
                        .setLineage("s1:11111111111111111111111111111111")
                        .setGeneration(8),
                ).build()
        val decodedList = ListProfilesRequest.parseFrom(list.toByteArray())
        assertTrue(decodedList.hasMinimumStateVersion())
        assertEquals(8, decodedList.minimumStateVersion.generation)
        assertEquals(215, Operation.OPERATION_RECOVER_TUNNEL_SESSION.number)
        assertEquals(Operation.OPERATION_RECOVER_TUNNEL_SESSION, Operation.forNumber(215))
        assertEquals(122, Operation.OPERATION_RECONCILE_EXPIRED_DECISION_CACHES.number)
		assertEquals(131, Operation.OPERATION_LIST_BUILT_IN_POLICIES.number)
		assertEquals(132, Operation.OPERATION_ADOPT_LEGACY_ROUTING_POLICY_AUTHORITY.number)
        assertEquals(124, Operation.OPERATION_GET_PROFILE_CONTENT.number)
        assertEquals(125, Operation.OPERATION_PUT_PROFILE_CONTENT.number)
        assertEquals(126, Operation.OPERATION_PREVIEW_PROFILE_ARTIFACT.number)
        assertEquals(127, Operation.OPERATION_LIST_RUNTIME_OBSERVATIONS.number)
        assertEquals(128, Operation.OPERATION_LIST_RUNTIME_METRIC_SAMPLES.number)
        assertEquals(129, Operation.OPERATION_LIST_RUNTIME_CHANGES.number)
        assertEquals(130, Operation.OPERATION_GET_PROFILE_DETAIL.number)
        assertEquals(3, RuntimeMonitorConnectionState.RUNTIME_MONITOR_CONNECTION_STATE_CONNECTED.number)
        assertEquals(
            1,
            TunnelArtifactTunExecutionMode
                .TUNNEL_ARTIFACT_TUN_EXECUTION_MODE_HOST_EXTERNAL_FD
                .number,
        )
        val executionSummary =
            TunnelArtifactExecutionSummary
                .newBuilder()
                .setMihomo(
                    MihomoExecutionSummary
                        .newBuilder()
                        .setTunExecutionMode(
                            TunnelArtifactTunExecutionMode
                                .TUNNEL_ARTIFACT_TUN_EXECUTION_MODE_HOST_EXTERNAL_FD,
                        ).setFirstMatchRuleTarget("DIRECT"),
                ).build()
        assertEquals(
            TunnelArtifactExecutionSummary.EngineCase.MIHOMO,
            executionSummary.engineCase,
        )
        assertTrue(executionSummary.mihomo.hasFirstMatchRuleTarget())
        assertEquals("DIRECT", executionSummary.mihomo.firstMatchRuleTarget)

        val absent = RequestEnvelope.getDefaultInstance()
        assertFalse(absent.hasProtocolVersion())
        val builder =
            RequestEnvelope
                .newBuilder()
                .setProtocolVersion(0)
                .setNegotiate(NegotiateRequest.newBuilder().setClientName("android-host"))
        assertTrue(builder.hasProtocolVersion())
        assertEquals(RequestEnvelope.RequestCase.NEGOTIATE, builder.requestCase)

        builder.setCancel(CancelRequest.newBuilder().setTargetRequestId("request-1"))
        assertEquals(RequestEnvelope.RequestCase.CANCEL, builder.requestCase)
        assertFalse(builder.hasNegotiate())
        val decoded = RequestEnvelope.parseFrom(builder.build().toByteArray())
        assertTrue(decoded.hasProtocolVersion())
        assertEquals(RequestEnvelope.RequestCase.CANCEL, decoded.requestCase)
        assertEquals("request-1", decoded.cancel.targetRequestId)

        val contentRequest =
            ExecuteRequest
                .newBuilder()
                .setGetProfileContent(
                    GetProfileContentRequest
                        .newBuilder()
                        .setProfileId("profile_000102030405060708090a0b0c0d0e0f")
                        .setExpectedContentSha256(
                            "sha256:1111111111111111111111111111111111111111111111111111111111111111",
                        ),
                ).build()
        assertEquals(ExecuteRequest.OperationCase.GET_PROFILE_CONTENT, contentRequest.operationCase)
        assertFalse(contentRequest.hasListProfiles())
        val contentResponse =
            ExecuteResponse
                .newBuilder()
                .setGetProfileContent(
                    GetProfileContentResponse
                        .newBuilder()
                        .setProfileId("profile_000102030405060708090a0b0c0d0e0f")
                        .setContent("raw\n"),
                ).build()
        assertEquals(ExecuteResponse.ResultCase.GET_PROFILE_CONTENT, contentResponse.resultCase)
        assertEquals("raw\n", contentResponse.getProfileContent.content)

        val detailRequest =
            ExecuteRequest
                .newBuilder()
                .setGetProfileDetail(
                    GetProfileDetailRequest
                        .newBuilder()
                        .setProfileId("profile_000102030405060708090a0b0c0d0e0f")
                        .setExpectedContentSha256(
                            "sha256:1111111111111111111111111111111111111111111111111111111111111111",
                        ).setMinimumStateVersion(
                            StateVersion.newBuilder()
                                .setLineage("s1:11111111111111111111111111111111")
                                .setGeneration(8),
                        ),
                ).build()
        assertEquals(ExecuteRequest.OperationCase.GET_PROFILE_DETAIL, detailRequest.operationCase)
        assertTrue(detailRequest.getProfileDetail.hasMinimumStateVersion())
        assertFalse(detailRequest.hasGetProfileContent())
        val detailResponse =
            ExecuteResponse
                .newBuilder()
                .setGetProfileDetail(
                    GetProfileDetailResponse
                        .newBuilder()
                        .setProfile(
                            Profile.newBuilder()
                                .setId("profile_000102030405060708090a0b0c0d0e0f"),
                        )
                        .setUpdatedUnixSeconds(1)
                        .setStateVersion(detailRequest.getProfileDetail.minimumStateVersion),
                ).build()
        assertEquals(ExecuteResponse.ResultCase.GET_PROFILE_DETAIL, detailResponse.resultCase)
        assertTrue(detailResponse.getProfileDetail.hasProfile())
        assertTrue(detailResponse.getProfileDetail.hasStateVersion())
    }
}
