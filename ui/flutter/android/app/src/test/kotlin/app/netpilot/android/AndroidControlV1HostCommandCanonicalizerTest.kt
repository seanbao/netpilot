package app.netpilot.android

import app.netpilot.contract.v1.ApplyTunnelPreferencesRequest
import app.netpilot.contract.v1.CorruptTunnelSnapshot
import app.netpilot.contract.v1.ExecuteRequest
import app.netpilot.contract.v1.HostStateVersion
import app.netpilot.contract.v1.ListHostCommandsRequest
import app.netpilot.contract.v1.MutationRef
import app.netpilot.contract.v1.Operation
import app.netpilot.contract.v1.QueryHostCommandRequest
import app.netpilot.contract.v1.RecoverTunnelSessionRequest
import app.netpilot.contract.v1.RequestEnvelope
import app.netpilot.contract.v1.StartTunnelRequest
import app.netpilot.contract.v1.StopTunnelRequest
import app.netpilot.contract.v1.TunnelSessionCursor
import app.netpilot.contract.v1.TunnelSessionExpectation
import app.netpilot.contract.v1.TunnelSessionRef
import app.netpilot.contract.v1.TunnelStopReason
import app.netpilot.contract.v1.UpdateUiPreferencesRequest
import java.io.File
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Assert.assertThrows
import org.junit.Test

class AndroidControlV1HostCommandCanonicalizerTest {
    @Test
    fun `Start policy empty is legacy and a supplied hash binds mutation identity`() {
        val legacy = startRequest(absentExpectation())
        val empty = legacy.toBuilder().setStartTunnel(legacy.startTunnel.toBuilder().setExpectedRoutingPolicySha256("")).build()
        val expected = "sha256:" + "7".repeat(64)
        val fenced = legacy.toBuilder().setStartTunnel(legacy.startTunnel.toBuilder().setExpectedRoutingPolicySha256(expected)).build()
        val first = AndroidControlV1HostCommandCanonicalizer.canonicalize(legacy)
        assertEquals(first, AndroidControlV1HostCommandCanonicalizer.canonicalize(empty))
        val bound = AndroidControlV1HostCommandCanonicalizer.canonicalize(fenced)
        assertTrue(bound.canonicalJSON.contains("\"expected_routing_policy_sha256\":\"$expected\""))
        assertTrue(first.fingerprint != bound.fingerprint)
        AndroidControlV1HostCommandCanonicalizer.validateMutationAdmission(validEnvelope(fenced, Operation.OPERATION_START_TUNNEL))
        for (bad in listOf("7".repeat(64), "sha256:" + "A".repeat(64), " ", "sha256:short")) {
            val invalid = legacy.toBuilder().setStartTunnel(legacy.startTunnel.toBuilder().setExpectedRoutingPolicySha256(bad)).build()
            assertViolation("execute.start_tunnel.expected_routing_policy_sha256", validEnvelope(invalid, Operation.OPERATION_START_TUNNEL))
        }
    }

    @Test
    fun `all five host command fingerprints match shared canonical fixtures`() {
        goldenCommands().forEach { golden ->
            val actual = AndroidControlV1HostCommandCanonicalizer.canonicalize(golden.execute)

            assertEquals("${golden.fixture} canonical JSON", golden.canonicalJSON, actual.canonicalJSON)
            assertEquals(
                "${golden.fixture} fixture fingerprint",
                fixtureFingerprint(golden.fixture),
                actual.fingerprint,
            )
        }
    }

    @Test
    fun `valid admission returns durable platform identity for every mutation`() {
        goldenCommands().forEachIndexed { index, golden ->
            val envelope = validEnvelope(
                execute = golden.execute,
                operation = golden.operation,
                nonce = (index + 1).toString(16).repeat(32),
            )

            val validated = AndroidControlV1HostCommandCanonicalizer
                .validateMutationAdmission(envelope)

            assertEquals("req-host-command", validated.requestID)
            assertEquals(golden.hostOperation, validated.operation)
            assertEquals(envelope.mutationRef.logicalId, validated.ref.logicalID)
            assertEquals(envelope.mutationRef.payloadFingerprint, validated.ref.payloadFingerprint)
            assertEquals(golden.canonicalJSON, validated.canonicalPayload.canonicalJSON)
            assertEquals(golden.execute, validated.execute)
        }
    }

    @Test
    fun `request and mutation identity validation fails closed`() {
        val golden = goldenCommands().first { it.fixture == "start_tunnel" }
        val valid = validEnvelope(golden.execute, golden.operation)

        assertViolation("request_id", valid.toBuilder().clearRequestId().build())
        assertViolation("request_id", valid.toBuilder().setRequestId("contains space").build())
        assertViolation("mutation_ref", valid.toBuilder().clearMutationRef().build())
        assertViolation(
            "mutation_ref.operation",
            valid.toBuilder().setMutationRef(
                valid.mutationRef.toBuilder().setOperation(Operation.OPERATION_STOP_TUNNEL),
            ).build(),
        )
        assertViolation(
            "mutation_ref.payload_fingerprint",
            valid.toBuilder().setMutationRef(
                valid.mutationRef.toBuilder().setPayloadFingerprint("sha256:${"f".repeat(64)}"),
            ).build(),
        )
        assertViolation(
            "mutation_ref.payload_fingerprint",
            valid.toBuilder().setMutationRef(
                valid.mutationRef.toBuilder().setPayloadFingerprint("SHA256:${"f".repeat(64)}"),
            ).build(),
        )
        assertViolation(
            "mutation_ref.logical_id",
            valid.toBuilder().setMutationRef(
                valid.mutationRef.toBuilder()
                    .setLogicalId("m1:$CREATED:$EXPIRES:${"0".repeat(32)}"),
            ).build(),
        )
        assertViolation(
            "mutation_ref.logical_id",
            valid.toBuilder().setMutationRef(
                valid.mutationRef.toBuilder().setCreatedUnixMs(CREATED + 1),
            ).build(),
        )
        assertViolation(
            "mutation_ref.expires_unix_ms",
            valid.toBuilder().setMutationRef(
                valid.mutationRef.toBuilder()
                    .setExpiresUnixMs(CREATED + 31L * 24 * 60 * 60 * 1_000)
                    .setLogicalId(
                        "m1:$CREATED:${CREATED + 31L * 24 * 60 * 60 * 1_000}:" +
                            "a".repeat(32),
                    ),
            ).build(),
        )
    }

    @Test
    fun `host state version and update preference patch are strict`() {
        val missingPatch = ExecuteRequest.newBuilder().setUpdateUiPreferences(
            UpdateUiPreferencesRequest.newBuilder()
                .setExpectedHostStateVersion(hostVersion(1)),
        ).build()
        assertViolation(
            "execute.update_ui_preferences.language_tag",
            validEnvelope(missingPatch, Operation.OPERATION_UPDATE_UI_PREFERENCES),
        )

        val invalidGeneration = ExecuteRequest.newBuilder().setUpdateUiPreferences(
            UpdateUiPreferencesRequest.newBuilder()
                .setExpectedGeneration(-1)
                .setLanguageTag("zh-CN")
                .setExpectedHostStateVersion(
                    HostStateVersion.newBuilder().setLineage("s1:${"1".repeat(32)}"),
                ),
        ).build()
        val failure = validationFailure(
            validEnvelope(invalidGeneration, Operation.OPERATION_UPDATE_UI_PREFERENCES),
        )
        assertFields(
            failure,
            "execute.update_ui_preferences.expected_generation",
            "execute.update_ui_preferences.expected_host_state_version.lineage",
            "execute.update_ui_preferences.expected_host_state_version.generation",
        )

        val absentHostVersion = ExecuteRequest.newBuilder().setUpdateUiPreferences(
            UpdateUiPreferencesRequest.newBuilder()
                .setLanguageTag("invalid tag"),
        ).build()
        val absentFailure = validationFailure(
            validEnvelope(absentHostVersion, Operation.OPERATION_UPDATE_UI_PREFERENCES),
        )
        assertFields(
            absentFailure,
            "execute.update_ui_preferences.language_tag",
            "execute.update_ui_preferences.expected_host_state_version",
        )
    }

    @Test
    fun `profile guide patch binds set and clear without changing legacy preference identity`() {
        val legacy = goldenCommands().first { it.fixture == "update_ui_preferences" }
        val kind = Operation.OPERATION_UPDATE_UI_PREFERENCES
        val unchanged = AndroidControlV1HostCommandCanonicalizer.canonicalize(legacy.execute)
        assertEquals(fixtureFingerprint(legacy.fixture), unchanged.fingerprint)

        fun request(value: String): ExecuteRequest = legacy.execute.toBuilder()
            .setUpdateUiPreferences(
                legacy.execute.updateUiPreferences.toBuilder()
                    .setProfileIntroductionSha256(value),
            ).build()

        val checkpoint = "abcd0123".repeat(8)
        val set = AndroidControlV1HostCommandCanonicalizer.validateMutationAdmission(
            validEnvelope(request(checkpoint), kind),
        ).canonicalPayload
        val clear = AndroidControlV1HostCommandCanonicalizer.validateMutationAdmission(
            validEnvelope(request(""), kind),
        ).canonicalPayload
        assertEquals(3, setOf(unchanged.fingerprint, set.fingerprint, clear.fingerprint).size)
        assertEquals(checkpoint, JSONObject(set.canonicalJSON).getString("profile_introduction_sha256"))
        assertEquals("", JSONObject(clear.canonicalJSON).getString("profile_introduction_sha256"))

        for (invalid in listOf("sha256:$checkpoint", "A".repeat(64), "f".repeat(63), "$checkpoint\u0000")) {
            assertViolation(
                "execute.update_ui_preferences.profile_introduction_sha256",
                validEnvelope(request(invalid), kind),
            )
        }
    }

    @Test
    fun `tunnel expectation validates absent session and corrupt identities`() {
        val absentFalse = startRequest(
            expectation = TunnelSessionExpectation.newBuilder().setAbsent(false).build(),
        )
        assertViolation(
            "execute.start_tunnel.expected_tunnel.absent",
            validEnvelope(absentFalse, Operation.OPERATION_START_TUNNEL),
        )

        val missingExpectation = ExecuteRequest.newBuilder().setApplyTunnelPreferences(
            ApplyTunnelPreferencesRequest.newBuilder()
                .setSmartRouting(false)
                .setExpectedHostStateVersion(hostVersion(1)),
        ).build()
        assertViolation(
            "execute.apply_tunnel_preferences.expected_tunnel",
            validEnvelope(missingExpectation, Operation.OPERATION_APPLY_TUNNEL_PREFERENCES),
        )

        val invalidSession = TunnelSessionExpectation.newBuilder().setSession(
            TunnelSessionCursor.newBuilder()
                .setRef(
                    TunnelSessionRef.newBuilder()
                        .setOpaqueId("ABC")
                        .setGeneration(0),
                )
                .setRevision(0)
                .setUpdatedUnixMs(0),
        ).build()
        val sessionFailure = validationFailure(
            validEnvelope(
                startRequest(invalidSession),
                Operation.OPERATION_START_TUNNEL,
            ),
        )
        assertFields(
            sessionFailure,
            "execute.start_tunnel.expected_tunnel.session.ref.opaque_id",
            "execute.start_tunnel.expected_tunnel.session.ref.generation",
            "execute.start_tunnel.expected_tunnel.session.revision",
            "execute.start_tunnel.expected_tunnel.session.updated_unix_ms",
        )

        val invalidCorrupt = TunnelSessionExpectation.newBuilder().setCorrupt(
            CorruptTunnelSnapshot.newBuilder().setSha256("D".repeat(64)).setSizeBytes(0),
        ).build()
        val corruptFailure = validationFailure(
            validEnvelope(
                startRequest(invalidCorrupt),
                Operation.OPERATION_START_TUNNEL,
            ),
        )
        assertFields(
            corruptFailure,
            "execute.start_tunnel.expected_tunnel.corrupt.sha256",
        )

        val emptyCorruptSnapshot = ExecuteRequest.newBuilder().setRecoverTunnelSession(
            RecoverTunnelSessionRequest.newBuilder().setExpectedCorruptSnapshot(
                CorruptTunnelSnapshot.newBuilder().setSha256("d".repeat(64)).setSizeBytes(0),
            ),
        ).build()
        AndroidControlV1HostCommandCanonicalizer.validateMutationAdmission(
            validEnvelope(
                emptyCorruptSnapshot,
                Operation.OPERATION_RECOVER_TUNNEL_SESSION,
            ),
        )
    }

    @Test
    fun `operation specific required fields and enums are rejected before admission`() {
        val noSmartRouting = ExecuteRequest.newBuilder().setApplyTunnelPreferences(
            ApplyTunnelPreferencesRequest.newBuilder()
                .setExpectedTunnel(absentExpectation())
                .setExpectedHostStateVersion(hostVersion(1)),
        ).build()
        assertViolation(
            "execute.apply_tunnel_preferences.smart_routing",
            validEnvelope(noSmartRouting, Operation.OPERATION_APPLY_TUNNEL_PREFERENCES),
        )

        val blankProfile = startRequest(absentExpectation(), profileID = " profile ")
        assertViolation(
            "execute.start_tunnel.profile_id",
            validEnvelope(blankProfile, Operation.OPERATION_START_TUNNEL),
        )

        val invalidStop = ExecuteRequest.newBuilder().setStopTunnel(
            StopTunnelRequest.newBuilder()
                .setReasonValue(999)
                .setExpectedHostStateVersion(hostVersion(1)),
        ).build()
        val stopFailure = validationFailure(validEnvelope(invalidStop, Operation.OPERATION_STOP_TUNNEL))
        assertFields(
            stopFailure,
            "execute.stop_tunnel.expected_tunnel",
            "execute.stop_tunnel.reason",
        )

        val missingRecoveryProof = ExecuteRequest.newBuilder().setRecoverTunnelSession(
            RecoverTunnelSessionRequest.getDefaultInstance(),
        ).build()
        assertViolation(
            "execute.recover_tunnel_session.expected_corrupt_snapshot",
            validEnvelope(missingRecoveryProof, Operation.OPERATION_RECOVER_TUNNEL_SESSION),
        )
    }

    @Test
    fun `query and list remain read only and cannot enter mutation admission`() {
        val query = ExecuteRequest.newBuilder().setQueryHostCommand(
            QueryHostCommandRequest.newBuilder().setRef(
                mutationRef(
                    Operation.OPERATION_START_TUNNEL,
                    "sha256:${"a".repeat(64)}",
                ),
            ),
        ).build()
        val list = ExecuteRequest.newBuilder()
            .setListHostCommands(ListHostCommandsRequest.getDefaultInstance())
            .build()

        listOf(query, list).forEach { execute ->
            val envelope = RequestEnvelope.newBuilder()
                .setRequestId("req-read-only")
                .setExecute(execute)
                .build()
            assertViolation("execute.operation", envelope)
            assertThrows(IllegalArgumentException::class.java) {
                AndroidControlV1HostCommandCanonicalizer.canonicalize(execute)
            }
        }
    }

    @Test
    fun `identity classifier distinguishes new replay and conflict without side effects`() {
        val incoming = AndroidHostCommandRef(
            logicalID = "m1:$CREATED:$EXPIRES:${"a".repeat(32)}",
            operation = AndroidHostCommandOperation.StartTunnel,
            payloadFingerprint = "sha256:${"b".repeat(64)}",
            createdUnixMs = CREATED,
            expiresUnixMs = EXPIRES,
        )

        assertEquals(
            AndroidHostCommandIdentityDecision.New,
            AndroidHostCommandIdentityClassifier.classify(null, incoming),
        )
        assertEquals(
            AndroidHostCommandIdentityDecision.New,
            AndroidHostCommandIdentityClassifier.classify(
                incoming.copy(logicalID = "m1:$CREATED:$EXPIRES:${"c".repeat(32)}"),
                incoming,
            ),
        )
        assertEquals(
            AndroidHostCommandIdentityDecision.Replay,
            AndroidHostCommandIdentityClassifier.classify(incoming.copy(), incoming),
        )
        assertEquals(
            AndroidHostCommandIdentityDecision.Conflict,
            AndroidHostCommandIdentityClassifier.classify(
                incoming.copy(payloadFingerprint = "sha256:${"d".repeat(64)}"),
                incoming,
            ),
        )
        assertEquals(
            AndroidHostCommandIdentityDecision.Conflict,
            AndroidHostCommandIdentityClassifier.classify(
                incoming.copy(operation = AndroidHostCommandOperation.StopTunnel),
                incoming,
            ),
        )
    }

    private fun goldenCommands(): List<Golden> {
        val hostLineage = "h1:${"1".repeat(32)}"
        val stopCursor = TunnelSessionCursor.newBuilder()
            .setRef(
                TunnelSessionRef.newBuilder()
                    .setOpaqueId("b".repeat(64))
                    .setGeneration(4),
            )
            .setRevision(9)
            .setUpdatedUnixMs(1_735_689_599_000)
            .build()
        return listOf(
            Golden(
                fixture = "update_ui_preferences",
                execute = ExecuteRequest.newBuilder().setUpdateUiPreferences(
                    UpdateUiPreferencesRequest.newBuilder()
                        .setExpectedGeneration(7)
                        .setLanguageTag("zh-CN")
                        .setExpectedHostStateVersion(
                            HostStateVersion.newBuilder()
                                .setLineage(hostLineage)
                                .setGeneration(10),
                        ),
                ).build(),
                canonicalJSON = "{" +
                    "\"expected_generation\":7," +
                    "\"expected_host_state_version\":{" +
                    "\"generation\":10,\"lineage\":\"$hostLineage\"}," +
                    "\"language_tag\":\"zh-CN\"}",
                operation = Operation.OPERATION_UPDATE_UI_PREFERENCES,
                hostOperation = AndroidHostCommandOperation.UpdateUiPreferences,
            ),
            Golden(
                fixture = "apply_tunnel_preferences",
                execute = ExecuteRequest.newBuilder().setApplyTunnelPreferences(
                    ApplyTunnelPreferencesRequest.newBuilder()
                        .setExpectedPreferencesGeneration(8)
                        .setSmartRouting(false)
                        .setExpectedTunnel(absentExpectation())
                        .setExpectedHostStateVersion(
                            HostStateVersion.newBuilder()
                                .setLineage(hostLineage)
                                .setGeneration(11),
                        ),
                ).build(),
                canonicalJSON = "{" +
                    "\"expected_host_state_version\":{" +
                    "\"generation\":11,\"lineage\":\"$hostLineage\"}," +
                    "\"expected_preferences_generation\":8," +
                    "\"expected_tunnel\":{\"absent\":true}," +
                    "\"smart_routing\":false}",
                operation = Operation.OPERATION_APPLY_TUNNEL_PREFERENCES,
                hostOperation = AndroidHostCommandOperation.ApplyTunnelPreferences,
            ),
            Golden(
                fixture = "start_tunnel",
                execute = ExecuteRequest.newBuilder().setStartTunnel(
                    StartTunnelRequest.newBuilder()
                        .setProfileId("profile-home")
                        .setSmartRouting(true)
                        .setExpectedTunnel(absentExpectation())
                        .setExpectedHostStateVersion(
                            HostStateVersion.newBuilder()
                                .setLineage(hostLineage)
                                .setGeneration(12),
                        ),
                ).build(),
                canonicalJSON = "{" +
                    "\"expected_host_state_version\":{" +
                    "\"generation\":12,\"lineage\":\"$hostLineage\"}," +
                    "\"expected_tunnel\":{\"absent\":true}," +
                    "\"profile_id\":\"profile-home\"," +
                    "\"smart_routing\":true}",
                operation = Operation.OPERATION_START_TUNNEL,
                hostOperation = AndroidHostCommandOperation.StartTunnel,
            ),
            Golden(
                fixture = "stop_tunnel",
                execute = ExecuteRequest.newBuilder().setStopTunnel(
                    StopTunnelRequest.newBuilder()
                        .setExpectedTunnel(stopCursor)
                        .setReason(TunnelStopReason.TUNNEL_STOP_REASON_USER)
                        .setExpectedHostStateVersion(
                            HostStateVersion.newBuilder()
                                .setLineage(hostLineage)
                                .setGeneration(13),
                        ),
                ).build(),
                canonicalJSON = "{" +
                    "\"expected_host_state_version\":{" +
                    "\"generation\":13,\"lineage\":\"$hostLineage\"}," +
                    "\"expected_tunnel\":{" +
                    "\"ref\":{\"generation\":4,\"opaque_id\":\"${"b".repeat(64)}\"}," +
                    "\"revision\":9,\"updated_unix_ms\":1735689599000}," +
                    "\"reason\":\"TUNNEL_STOP_REASON_USER\"}",
                operation = Operation.OPERATION_STOP_TUNNEL,
                hostOperation = AndroidHostCommandOperation.StopTunnel,
            ),
            Golden(
                fixture = "recover_tunnel_session",
                execute = ExecuteRequest.newBuilder().setRecoverTunnelSession(
                    RecoverTunnelSessionRequest.newBuilder().setExpectedCorruptSnapshot(
                        CorruptTunnelSnapshot.newBuilder()
                            .setSha256("d".repeat(64))
                            .setSizeBytes(4_096),
                    ),
                ).build(),
                canonicalJSON = "{" +
                    "\"expected_corrupt_snapshot\":{" +
                    "\"sha256\":\"${"d".repeat(64)}\",\"size_bytes\":4096}}",
                operation = Operation.OPERATION_RECOVER_TUNNEL_SESSION,
                hostOperation = AndroidHostCommandOperation.RecoverTunnelSession,
            ),
        )
    }

    private fun startRequest(
        expectation: TunnelSessionExpectation,
        profileID: String = "profile-home",
    ): ExecuteRequest = ExecuteRequest.newBuilder().setStartTunnel(
        StartTunnelRequest.newBuilder()
            .setProfileId(profileID)
            .setExpectedTunnel(expectation)
            .setExpectedHostStateVersion(hostVersion(1)),
    ).build()

    private fun validEnvelope(
        execute: ExecuteRequest,
        operation: Operation,
        nonce: String = "a".repeat(32),
    ): RequestEnvelope {
        val canonical = AndroidControlV1HostCommandCanonicalizer.canonicalize(execute)
        return RequestEnvelope.newBuilder()
            .setRequestId("req-host-command")
            .setMutationRef(mutationRef(operation, canonical.fingerprint, nonce))
            .setExecute(execute)
            .build()
    }

    private fun mutationRef(
        operation: Operation,
        fingerprint: String,
        nonce: String = "a".repeat(32),
    ): MutationRef = MutationRef.newBuilder()
        .setLogicalId("m1:$CREATED:$EXPIRES:$nonce")
        .setOperation(operation)
        .setPayloadFingerprint(fingerprint)
        .setCreatedUnixMs(CREATED)
        .setExpiresUnixMs(EXPIRES)
        .build()

    private fun absentExpectation(): TunnelSessionExpectation =
        TunnelSessionExpectation.newBuilder().setAbsent(true).build()

    private fun hostVersion(generation: Long): HostStateVersion = HostStateVersion.newBuilder()
        .setLineage("h1:${"1".repeat(32)}")
        .setGeneration(generation)
        .build()

    private fun validationFailure(envelope: RequestEnvelope): AndroidHostCommandValidationException =
        assertThrows(AndroidHostCommandValidationException::class.java) {
            AndroidControlV1HostCommandCanonicalizer.validateMutationAdmission(envelope)
        }

    private fun assertViolation(field: String, envelope: RequestEnvelope) {
        assertFields(validationFailure(envelope), field)
    }

    private fun assertFields(
        failure: AndroidHostCommandValidationException,
        vararg fields: String,
    ) {
        val actual = failure.violations.map(AndroidHostCommandValidationViolation::field).toSet()
        fields.forEach { field -> assertTrue("missing violation $field in $actual", field in actual) }
    }

    private fun fixtureFingerprint(operation: String): String {
        val relative = "contracts/netpilot/v1/testdata/$operation/minimal.request.json"
        val fixture = generateSequence(
            File(requireNotNull(System.getProperty("user.dir"))).absoluteFile,
        ) { current -> current.parentFile }
            .map { current -> File(current, relative) }
            .firstOrNull(File::isFile)
            ?: error("cannot locate shared contract fixture $relative")
        return JSONObject(fixture.readText())
            .getJSONObject("mutationRef")
            .getString("payloadFingerprint")
    }

    private data class Golden(
        val fixture: String,
        val execute: ExecuteRequest,
        val canonicalJSON: String,
        val operation: Operation,
        val hostOperation: AndroidHostCommandOperation,
    )

    companion object {
        private const val CREATED = 1_735_689_600_000L
        private const val EXPIRES = 1_738_281_600_000L
    }
}
