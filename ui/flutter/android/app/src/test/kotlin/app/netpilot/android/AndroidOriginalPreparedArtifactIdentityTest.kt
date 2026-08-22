package app.netpilot.android

import app.netpilot.contract.v1.*
import org.junit.Assert.*
import org.junit.Test

/** OP109 typed provenance controls, not a native apply or execution capability. */
class AndroidOriginalPreparedArtifactIdentityTest {
    private val profileHash = "sha256:" + "a".repeat(64)
    private val revision = "sha256:" + "b".repeat(64)
    private val version = testCoreStateVersion(10)
    private val config = "mode: rule\nrules:\n  - MATCH,DIRECT\n"
    private fun reply() = PrepareTunnelArtifactResponse.newBuilder().setProfileId("profile").setSourceStateVersion(version.toProto())
        .setTarget(TunnelArtifactTarget.TUNNEL_ARTIFACT_TARGET_MIHOMO).setConfigYaml(config)
        .setConfigHash(AndroidTunnelSessionCanonicalPolicy.configHash(config))
        .setHostExecutionCapability(AndroidTunnelArtifactHostExecutionCapabilityProvider.capability)
        .setProfileContentSha256(profileHash).setConfigurationRevision(revision)
    private fun request() = AndroidTunnelArtifactRequest("profile", version, false, 0)
    private fun preparer(response: PrepareTunnelArtifactResponse.Builder, operations: MutableList<ExecuteRequest.OperationCase> = mutableListOf()) =
        AndroidTunnelArtifactPreparer(object : AndroidControlV1CoreRuntimeOperations {
            override fun execute(request: RequestEnvelope): ExecuteResponse {
                operations += request.execute.operationCase
                return ExecuteResponse.newBuilder().setPrepareTunnelArtifact(response).build()
            }
        }, nowMs = { 1_800_000_000_000L }, requestID = { "original-artifact-source" })

    @Test fun `original profile and config identities are exact and distinct from compiled bytes`() {
        val operations = mutableListOf<ExecuteRequest.OperationCase>()
        val result = preparer(reply(), operations).prepare(request())
        assertEquals(profileHash, result.profileContentSHA256)
        assertEquals(revision, result.configurationRevision)
        assertEquals(version, result.sourceStateVersion)
        assertEquals("profile", result.profileID)
        assertEquals(config, result.config)
        assertNotEquals(result.configHash, result.profileContentSHA256)
        assertNotEquals("sha256:${result.configHash}", result.profileContentSHA256)
        assertEquals(listOf(ExecuteRequest.OperationCase.PREPARE_TUNNEL_ARTIFACT), operations)
    }

    @Test fun `missing original profile hash is rejected rather than using compiled hash`() {
        assertThrows(AndroidTunnelArtifactProofException::class.java) { preparer(reply().clearProfileContentSha256()).prepare(request()) }
    }

    @Test fun `missing original configuration revision is rejected rather than a current read`() {
        val operations = mutableListOf<ExecuteRequest.OperationCase>()
        assertThrows(AndroidTunnelArtifactProofException::class.java) { preparer(reply().clearConfigurationRevision(), operations).prepare(request()) }
        assertEquals(listOf(ExecuteRequest.OperationCase.PREPARE_TUNNEL_ARTIFACT), operations)
    }

    @Test fun `malformed profile hash shapes do not become an original identity`() {
        for (bad in listOf("a".repeat(64), "sha256:" + "A".repeat(64), "sha256:abc", " $profileHash", "$profileHash\n"))
            assertThrows(AndroidTunnelArtifactProofException::class.java) { preparer(reply().setProfileContentSha256(bad)).prepare(request()) }
    }

    @Test fun `malformed revision shapes do not become an original identity`() {
        for (bad in listOf("b".repeat(64), "sha256:" + "B".repeat(64), "sha256:abc", " $revision", "$revision\n"))
            assertThrows(AndroidTunnelArtifactProofException::class.java) { preparer(reply().setConfigurationRevision(bad)).prepare(request()) }
    }

    @Test fun `new provenance projection preserves minimum version and capability guards`() {
        assertThrows(AndroidTunnelArtifactProofException::class.java) {
            preparer(reply().setSourceStateVersion(testCoreStateVersion(9).toProto())).prepare(request())
        }
        assertThrows(AndroidTunnelArtifactProofException::class.java) { preparer(reply().clearHostExecutionCapability()).prepare(request()) }
    }

    @Test fun `later current runtime read cannot overwrite an immutable earlier preparation`() {
        val core = object : AndroidControlV1CoreRuntimeOperations {
            override fun execute(request: RequestEnvelope): ExecuteResponse = when (request.execute.operationCase) {
                ExecuteRequest.OperationCase.PREPARE_TUNNEL_ARTIFACT -> ExecuteResponse.newBuilder().setPrepareTunnelArtifact(reply()).build()
                ExecuteRequest.OperationCase.GET_RUNTIME_CONFIG -> ExecuteResponse.newBuilder().setGetRuntimeConfig(RuntimeConfigResponse.newBuilder()
                    .setProfileId("profile").setStateVersion(testCoreStateVersion(11).toProto())
                    .setConfigurationRevision("sha256:" + "c".repeat(64)).setProfileContentSha256("sha256:" + "d".repeat(64))).build()
                else -> error("unexpected read")
            }
        }
        val producer = AndroidTunnelArtifactPreparer(core, nowMs = { 1_800_000_000_000L }, requestID = { "prepared-then-current" })
        val result = producer.prepare(request())
        assertEquals(testCoreStateVersion(11), producer.currentStateVersion("profile"))
        assertEquals(profileHash, result.profileContentSHA256)
        assertEquals(revision, result.configurationRevision)
        assertEquals(version, result.sourceStateVersion)
    }

    @Test fun `old controlled constructor stays source unknown without minting provenance`() {
        val old = AndroidPreparedTunnelArtifact("profile", version, config, AndroidTunnelSessionCanonicalPolicy.configHash(config))
        assertEquals("", old.profileContentSHA256)
        assertEquals("", old.configurationRevision)
    }
}
