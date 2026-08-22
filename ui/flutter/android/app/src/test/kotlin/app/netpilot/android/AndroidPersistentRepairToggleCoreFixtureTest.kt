package app.netpilot.android

import app.netpilot.contract.v1.*
import java.io.File
import java.nio.channels.FileChannel
import java.nio.file.Files
import java.nio.file.StandardOpenOption
import org.junit.Assert.*
import org.junit.Test

/** Real Core/native pipeline bytes; host validation, not Android VPN evidence. */
class AndroidPersistentRepairToggleCoreFixtureTest {
    private fun captured(index: Int) = CapturedFixtureReplay.load(javaClass, "persistent_repair_toggle_core_current", index.toString().padStart(2, '0'))
    private fun pair(index: Int): Pair<RequestEnvelope, ByteArray> = captured(index).let { it.request to it.responseBytes }

    @Test fun `historical toggle envelopes cannot answer a current scoped command`() {
        val current = captured(11).currentTransport().request
        for (index in 1..27) {
            val path = "/persistent_repair_toggle_core/${index.toString().padStart(2, '0')}.response.pb"
            val raw = requireNotNull(javaClass.getResourceAsStream(path)).use { it.readBytes() }
            assertNotEquals(SchemaMetadata.SCHEMA_FINGERPRINT, ResponseEnvelope.parseFrom(raw).schemaFingerprint)
            val failure = assertThrows(AndroidControlV1ProviderDataException::class.java) {
                AndroidCoreControlV1RuntimeOperations({}, { raw }, {}).execute(current)
            }
            assertEquals("schema_fingerprint", failure.field)
        }
    }

    @Test fun `actual disable resume and reads cross the native command boundary`() {
        var toggles = 0
        val settings = mutableSetOf<RuntimePersistentRepairState>()
        for (index in 1..27) {
            val capture = captured(index)
            val request = capture.request
            val bytes = capture.responseBytes
            val response = ResponseEnvelope.parseFrom(bytes)
            assertFalse(response.hasError())
            if (request.execute.hasBuildRoutePlanSnapshot()) continue
            // Historical body, explicit current Host test-stub transport only.
            val transport = capture.currentTransport()
            val result = AndroidCoreControlV1RuntimeOperations({}, { wire ->
                assertEquals(transport.request, RequestEnvelope.parseFrom(wire)); transport.responseBytes
            }, {}).execute(transport.request)
            assertEquals(response.execute, result)
            if (request.execute.hasSetRuntimePersistentRepairEnabled()) {
                toggles++
                val command = request.execute.setRuntimePersistentRepairEnabled
                assertTrue(command.hasEnabled())
                assertEquals(request.mutationRef.payloadFingerprint, AndroidControlV1MutationCanonicalizer.canonicalize(request.execute).fingerprint)
                val wrong = result.toBuilder().setSetRuntimePersistentRepairEnabled(result.setRuntimePersistentRepairEnabled.toBuilder()
                    .setResult(result.setRuntimePersistentRepairEnabled.result.toBuilder().setState(if(command.enabled)
                        RuntimePersistentRepairState.RUNTIME_PERSISTENT_REPAIR_STATE_DISABLED else RuntimePersistentRepairState.RUNTIME_PERSISTENT_REPAIR_STATE_ENABLED))).build()
                assertThrows(AndroidControlV1ProviderDataException::class.java) { AndroidRuntimePersistentRepairValidation.result(request.execute, wrong) }
            }
            if (result.hasReadRuntimePersistentRepairs()) settings += result.readRuntimePersistentRepairs.recordsList.map { it.state }
        }
        assertEquals(4, toggles)
        assertTrue(settings.containsAll(setOf(RuntimePersistentRepairState.RUNTIME_PERSISTENT_REPAIR_STATE_ENABLED,
            RuntimePersistentRepairState.RUNTIME_PERSISTENT_REPAIR_STATE_DISABLED, RuntimePersistentRepairState.RUNTIME_PERSISTENT_REPAIR_STATE_REVOKED)))
    }

    @Test fun `actual toggle intent survives file restart and exact conditional acknowledgement`() {
        val reviewed = ResponseEnvelope.parseFrom(pair(2).second).execute.previewRuntimePersistentRepair.scoped
        for (index in listOf(11, 17)) {
            val (request, _) = pair(index)
            val intent = TargetOperationIntent.newBuilder().setIntentId("toi1_"+index.toString(16).padStart(32,'0'))
                .setCreatedUnixMs(request.mutationRef.createdUnixMs)
                .setPersistentRepairEnabled(PendingPersistentRepairEnabledIntent.newBuilder().setCommand(request.execute.setRuntimePersistentRepairEnabled)
                    .setMutationRef(request.mutationRef).setScoped(reviewed)).build()
            val directory = Files.createTempDirectory("repair-toggle-intent").toFile()
            try {
                val file = File(directory, "private/intent.pb")
                fun store() = AndroidTargetOperationIntentStore(file, nowMs={request.mutationRef.createdUnixMs+60_000},
                    syncDirectory={f -> FileChannel.open(f.toPath(),StandardOpenOption.READ).use {it.force(true)}})
                val read = TargetOperationIntentRequest.newBuilder().setRead(true).build()
                val before = store().execute(read).snapshot
                val create = TargetOperationIntentRequest.newBuilder().setCreate(CreateTargetOperationIntent.newBuilder().setExpectedRevision(before.revision).setIntent(intent)).build()
                val saved = store().execute(create).snapshot
                assertEquals(intent,store().execute(read).snapshot.intent)
                assertEquals(saved,store().execute(create).snapshot)
                val delete = TargetOperationIntentRequest.newBuilder().setDelete(DeleteTargetOperationIntent.newBuilder()
                    .setExpectedRevision(saved.revision).setExpectedIntentId(intent.intentId).setExpectedIntentSha256(AndroidTargetOperationIntentStore.intentSHA256(intent))).build()
                val tombstone = store().execute(delete).snapshot
                assertFalse(tombstone.hasIntent())
                assertEquals(tombstone,store().execute(read).snapshot)
                assertThrows(IllegalStateException::class.java) { store().execute(create) }
            } finally { directory.deleteRecursively() }
        }
    }
}
