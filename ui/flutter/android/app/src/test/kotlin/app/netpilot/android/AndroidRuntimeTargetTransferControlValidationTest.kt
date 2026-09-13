package app.netpilot.android

import app.netpilot.contract.v1.*
import java.io.File
import java.nio.channels.FileChannel
import java.nio.file.Files
import java.nio.file.StandardOpenOption
import org.junit.Assert.*
import org.junit.Test

private const val transferControlNow = 1_800_000_000_000L
private val transferControlConfiguration = "sha256:" + "a".repeat(64)
private fun transferControlTarget() = RuntimeTargetIdentity.newBuilder().setKind("domain").setValue("example.test")
    .setPort(443).setProtocol("tcp").setFamily("any").build()
private fun transferControlCommand(paused: Boolean = true, revision: Long = 0) = SetRuntimeTargetTransferPausedRequest.newBuilder()
    .setProfileId("profile-one").setTarget(transferControlTarget()).setExpectedConfigurationRevision(transferControlConfiguration)
    .setExpectedControlRevision(revision).setPaused(paused).build()
private fun transferControlExecute(paused: Boolean = true, revision: Long = 0) = ExecuteRequest.newBuilder()
    .setSetRuntimeTargetTransferPaused(transferControlCommand(paused, revision)).build()
private fun transferControlRef(command: ExecuteRequest) = MutationRef.newBuilder()
    .setOperation(Operation.OPERATION_SET_RUNTIME_TARGET_TRANSFER_PAUSED).setCreatedUnixMs(transferControlNow)
    .setExpiresUnixMs(transferControlNow + 60_000).setLogicalId("m1:$transferControlNow:${transferControlNow + 60_000}:${"b".repeat(32)}")
    .setPayloadFingerprint(AndroidControlV1MutationCanonicalizer.canonicalize(command).fingerprint).build()
private fun transferControlResult(paused: Boolean = true, revision: Long = 0) = RuntimeTargetTransferControlMutationResult.newBuilder()
    .setConfigurationRevision(transferControlConfiguration).setPreviousControlRevision(revision).setControlRevision(revision + 1)
    .setTarget(transferControlTarget()).setPaused(paused).setAppliesToNewConnections(true).build()

class AndroidRuntimeTargetTransferControlValidationTest {
    @Test fun `initial zero revision and explicit false remain present in canonical CAS payload`() {
        val command = transferControlExecute(false)
        assertEquals(Operation.OPERATION_SET_RUNTIME_TARGET_TRANSFER_PAUSED, command.operationCase.coreMutationOperation())
        assertEquals(Operation.OPERATION_SET_RUNTIME_TARGET_TRANSFER_PAUSED, command.operationCase.coreRuntimeOperation())
        assertEquals("""{"expected_configuration_revision":"$transferControlConfiguration","expected_control_revision":0,"paused":false,"profile_id":"profile-one","target":{"family":"any","kind":"domain","port":443,"protocol":"tcp","value":"example.test"}}""",
            AndroidControlV1MutationCanonicalizer.canonicalize(command).canonicalJSON)
        assertTrue(AndroidControlV1MutationCanonicalizer.canonicalize(transferControlExecute(true, -2L)).canonicalJSON
            .contains("\"expected_control_revision\":18446744073709551614"))
        for (invalid in listOf(command.setRuntimeTargetTransferPaused.toBuilder().clearPaused(),
            command.setRuntimeTargetTransferPaused.toBuilder().clearExpectedControlRevision(),
            command.setRuntimeTargetTransferPaused.toBuilder().setTarget(transferControlTarget().toBuilder().setProtocol("sctp")))) {
            assertThrows(AndroidControlV1ProviderDataException::class.java) {
                AndroidControlV1MutationCanonicalizer.canonicalize(command.toBuilder().setSetRuntimeTargetTransferPaused(invalid).build())
            }
        }
    }

    @Test fun `typed commit and exact durable query cross Core boundary without changing request or native owner`() {
        for ((paused, revision) in listOf(true to 0L, false to 1L, true to -2L)) {
            val command = transferControlExecute(paused, revision)
            val ref = transferControlRef(command)
            val result = transferControlResult(paused, revision)
            val receipt = MutationReceipt.newBuilder().setRef(ref).setState(MutationState.MUTATION_STATE_COMMITTED)
                .setStateVersion(testCoreStateVersionProto(8)).setTerminalUnixMs(transferControlNow + 10).build()
            val response = ExecuteResponse.newBuilder().setSetRuntimeTargetTransferPaused(RuntimeTargetTransferControlMutationResponse
                .newBuilder().setProfileId("profile-one").setMutation(receipt).setResult(result)).build()
            val query = ExecuteRequest.newBuilder().setQueryMutation(QueryMutationRequest.newBuilder().setRef(ref)).build()
            val queryResponse = ExecuteResponse.newBuilder().setQueryMutation(QueryMutationResponse.newBuilder().setReceipt(receipt)
                .setCommittedProfileId("profile-one").setTargetTransferControl(result)).build()
            val commits = mutableListOf<AndroidCommittedCoreMutation>()
            val adapter = AndroidCoreControlV1RuntimeOperations({}, { raw ->
                val forwarded = RequestEnvelope.parseFrom(raw)
                assertEquals(if (forwarded.execute.hasQueryMutation()) query else command, forwarded.execute)
                assertEquals(forwarded.execute == command, forwarded.hasMutationRef())
                ResponseEnvelope.newBuilder().setProtocolVersion(1).setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
                    .setRequestId(forwarded.requestId).setCompletedUnixMs(transferControlNow + 20)
                    .setExecute(if (forwarded.execute.hasQueryMutation()) queryResponse else response).build().toByteArray()
            }, commits::add)
            fun envelope(execute: ExecuteRequest) = RequestEnvelope.newBuilder().setProtocolVersion(1)
                .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT).setRequestId("transfer-control-test")
                .setExecute(execute).also { if (execute == command) it.setMutationRef(ref) }.build()
            assertEquals(response, adapter.execute(envelope(command)))
            assertEquals(queryResponse, adapter.execute(envelope(query)))
            assertEquals(listOf(ref, ref), commits.map { MutationRef.newBuilder().setOperation(it.ref.operation).setLogicalId(it.ref.logicalID)
                .setPayloadFingerprint(it.ref.payloadFingerprint).setCreatedUnixMs(it.ref.createdUnixMs).setExpiresUnixMs(it.ref.expiresUnixMs).build() })
            assertTrue(commits.all { it.profileID == "profile-one" })
            val malformed = listOf(response.setRuntimeTargetTransferPaused.toBuilder().setProfileId("other"),
                response.setRuntimeTargetTransferPaused.toBuilder().setResult(result.toBuilder().clearPaused()),
                response.setRuntimeTargetTransferPaused.toBuilder().setResult(result.toBuilder().setControlRevision(revision)),
                response.setRuntimeTargetTransferPaused.toBuilder().setResult(result.toBuilder().setTarget(transferControlTarget().toBuilder().setPort(80))),
                response.setRuntimeTargetTransferPaused.toBuilder().setResult(result.toBuilder().setPaused(!paused)),
                response.setRuntimeTargetTransferPaused.toBuilder().setResult(result.toBuilder().setAppliesToNewConnections(false)))
            malformed.forEach { value -> assertThrows(AndroidControlV1ProviderDataException::class.java) {
                AndroidRuntimeTargetTransferControlValidation.result(command, response.toBuilder().setSetRuntimeTargetTransferPaused(value).build())
            } }
            assertThrows(AndroidControlV1ProviderDataException::class.java) {
                AndroidRuntimeTargetTransferControlValidation.query(queryResponse.queryMutation.toBuilder().clearTargetTransferControl().build())
            }
            assertThrows(AndroidControlV1ProviderDataException::class.java) {
                AndroidRuntimeTargetTransferControlValidation.query(queryResponse.queryMutation.toBuilder()
                    .setReceipt(receipt.toBuilder().setRef(ref.toBuilder().setOperation(Operation.OPERATION_CLEAR_RUNTIME_TARGET_EVIDENCE))).build())
            }
        }
    }

    @Test fun `pending transfer command reopens unchanged after its deadline without a new mutation identity`() {
        val command = transferControlExecute(false)
        val ref = transferControlRef(command)
        val intent = TargetOperationIntent.newBuilder().setIntentId("toi1_" + "c".repeat(32)).setCreatedUnixMs(ref.createdUnixMs)
            .setProfileDisplayName("Test profile").setTargetTransferControl(PendingTargetTransferControlIntent.newBuilder()
                .setCommand(command.setRuntimeTargetTransferPaused).setMutationRef(ref)).build()
        val file = File(Files.createTempDirectory("transfer-control-intent").toFile(), "private/intent.pb")
        fun store(now: Long) = AndroidTargetOperationIntentStore(file, nowMs = { now }, syncDirectory = { directory ->
            FileChannel.open(directory.toPath(), StandardOpenOption.READ).use { it.force(true) }
        })
        val read = TargetOperationIntentRequest.newBuilder().setRead(true).build()
        val first = store(transferControlNow)
        val empty = first.execute(read).snapshot
        val saved = first.execute(TargetOperationIntentRequest.newBuilder().setCreate(CreateTargetOperationIntent.newBuilder()
            .setExpectedRevision(empty.revision).setIntent(intent)).build()).snapshot
        val recovered = store(ref.expiresUnixMs + 1).execute(read).snapshot
        assertEquals(saved, recovered)
        assertEquals(ref, recovered.intent.targetTransferControl.mutationRef)
        assertEquals(command.setRuntimeTargetTransferPaused, recovered.intent.targetTransferControl.command)
        assertThrows(IllegalArgumentException::class.java) { AndroidTargetOperationIntentValidation.intent(intent.toBuilder()
            .setTargetTransferControl(intent.targetTransferControl.toBuilder().setCommand(transferControlCommand(true))).build()) }
    }

    @Test fun `empty exact UDP and TCP controls carry explicit pause state and forbid protocol substitution`() {
        fun request(target: RuntimeTargetIdentity) = ExecuteRequest.newBuilder().setReadRuntimeTargetEvidence(ReadRuntimeTargetEvidenceRequest.newBuilder()
            .setFirstPage(RuntimeTargetEvidenceFirstPage.newBuilder().setProfileId("profile-one").setTarget(target))).build()
        val tcp = transferControlTarget()
        val page = ReadRuntimeTargetEvidenceResponse.newBuilder().setSelectedTarget(tcp).setTransferControl(RuntimeTargetTransferControl
            .newBuilder().setRevision(0).setPaused(false)).build()
        fun response(page: ReadRuntimeTargetEvidenceResponse) = ExecuteResponse.newBuilder().setReadRuntimeTargetEvidence(page).build()
        AndroidRuntimeTargetTransferControlValidation.result(request(tcp), response(page))
        for (invalid in listOf(page.toBuilder().clearTransferControl().build(),
            page.toBuilder().setTransferControl(page.transferControl.toBuilder().clearPaused()).build(),
            page.toBuilder().setSelectedTarget(tcp.toBuilder().setProtocol("udp")).build(), page.toBuilder().clearSelectedTarget().build())) {
            assertThrows(AndroidControlV1ProviderDataException::class.java) {
                AndroidRuntimeTargetTransferControlValidation.result(request(tcp), response(invalid))
            }
        }
        val udp = tcp.toBuilder().setProtocol("udp").build()
        val udpPage = page.toBuilder().setSelectedTarget(udp).build()
        AndroidRuntimeTargetTransferControlValidation.result(request(udp), response(udpPage))
        assertThrows(AndroidControlV1ProviderDataException::class.java) {
            AndroidRuntimeTargetTransferControlValidation.result(request(udp), response(udpPage.toBuilder().clearTransferControl().build()))
        }
        val udpCommand = transferControlExecute().toBuilder().setSetRuntimeTargetTransferPaused(transferControlCommand().toBuilder().setTarget(udp)).build()
        assertNotEquals(transferControlRef(transferControlExecute()).payloadFingerprint, transferControlRef(udpCommand).payloadFingerprint)
        AndroidRuntimeTargetTransferControlValidation.result(request(tcp), response(page.toBuilder().setObservationOnly(true).build()))
    }
}
