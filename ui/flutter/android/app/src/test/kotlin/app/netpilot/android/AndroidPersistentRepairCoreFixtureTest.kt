package app.netpilot.android

import app.netpilot.contract.v1.*
import java.io.File
import java.nio.channels.FileChannel
import java.nio.file.Files
import java.nio.file.StandardOpenOption
import org.junit.Assert.*
import org.junit.Test

/** Actual binary exchanges from the joined Core/native CONNECT/TLS/HTTP test. */
class AndroidPersistentRepairCoreFixtureTest {
    private fun captured(index: Int) = CapturedFixtureReplay.load(javaClass, "persistent_repair_core_current", index.toString().padStart(2, '0'))
    private fun pair(index: Int): Pair<RequestEnvelope, ByteArray> = captured(index).let { it.request to it.responseBytes }

    @Test fun `historical persistent envelopes cannot answer a current scoped command`() {
        val current = captured(3).currentTransport().request
        for (index in 1..15) {
            val path = "/persistent_repair_core/${index.toString().padStart(2, '0')}.response.pb"
            val raw = requireNotNull(javaClass.getResourceAsStream(path)).use { it.readBytes() }
            assertNotEquals(SchemaMetadata.SCHEMA_FINGERPRINT, ResponseEnvelope.parseFrom(raw).schemaFingerprint)
            val failure = assertThrows(AndroidControlV1ProviderDataException::class.java) {
                AndroidCoreControlV1RuntimeOperations({}, { raw }, {}).execute(current)
            }
            assertEquals("schema_fingerprint", failure.field)
        }
    }

    @Test fun `real persistent Core commands and uses cross the Android boundary`() {
        val operations = mutableSetOf<ExecuteRequest.OperationCase>()
        val states = mutableSetOf<String>()
        var useCount = 0
        for (index in 1..15) {
            val capture = captured(index)
            val request = capture.request
            val bytes = capture.responseBytes
            val response = ResponseEnvelope.parseFrom(bytes)
            assertFalse(response.hasError())
            operations += request.execute.operationCase
            // Snapshot building is an internal Host path; its two real messages
            // are retained in the source fixture, not falsely sent via UI ops.
            if (request.execute.hasBuildRoutePlanSnapshot()) continue
            // Historical body, explicit current Host test-stub transport only.
            val transport = capture.currentTransport()
            val adapter = AndroidCoreControlV1RuntimeOperations({}, { forwarded ->
                assertEquals(transport.request, RequestEnvelope.parseFrom(forwarded))
                transport.responseBytes
            }, {})
            val result = adapter.execute(transport.request)
            assertEquals(response.execute, result)
            if (request.hasMutationRef()) {
                assertEquals(request.mutationRef.payloadFingerprint,
                    AndroidControlV1MutationCanonicalizer.canonicalize(request.execute).fingerprint)
            }
            if (result.hasReadRuntimePersistentRepairs()) {
                result.readRuntimePersistentRepairs.recordsList.forEach {
                    states += it.executionStatus.state
                    assertTrue(it.hasScoped())
                    assertFalse(it.hasReviewed())
                    assertEquals(0, it.recentUsesCount)
                    useCount += it.scopedRecentUsesCount
                    it.scopedRecentUsesList.forEach { e ->
                        assertEquals(it.recordId, e.recordId)
                        assertEquals("stream_complete", e.outcome)
                        assertTrue(e.uploadBytes > 0 && e.downloadBytes > 0)
                        assertEquals("unconfirmed", it.scoped.reviewed.businessCompletion)
                    }
                }
            }
        }
        assertEquals(setOf(ExecuteRequest.OperationCase.QUERY_MUTATION,
            ExecuteRequest.OperationCase.READ_RUNTIME_PERSISTENT_REPAIRS,
            ExecuteRequest.OperationCase.PREVIEW_RUNTIME_PERSISTENT_REPAIR,
            ExecuteRequest.OperationCase.APPLY_RUNTIME_PERSISTENT_REPAIR,
            ExecuteRequest.OperationCase.REVOKE_RUNTIME_PERSISTENT_REPAIR), operations)
        // The actual failed/deferred scoped publication has no current Native
        // witness: unknown is unavailable, not a fabricated pending snapshot.
        assertTrue(states.containsAll(setOf("confirmed_active", "unavailable", "confirmed_inactive")))
        assertEquals(3, useCount) // Same retained actual use in active, pending and revoked reads.
    }

    @Test fun `real reviewed apply and revoke survive private intent storage and exact tombstone deletion`() {
        val preview = ResponseEnvelope.parseFrom(pair(2).second).execute.previewRuntimePersistentRepair
        for (index in listOf(3, 11)) {
            val (request, _) = pair(index)
            val intent = TargetOperationIntent.newBuilder().setIntentId("toi1_" + index.toString(16).padStart(32, '0'))
                .setCreatedUnixMs(request.mutationRef.createdUnixMs).setProfileDisplayName("Controlled host fixture")
                .also {
                    if (request.execute.hasApplyRuntimePersistentRepair()) {
                        it.setPersistentRepairApply(PendingPersistentRepairApplyIntent.newBuilder()
                            .setCommand(request.execute.applyRuntimePersistentRepair).setMutationRef(request.mutationRef)
                            .setScoped(preview.scoped))
                    } else {
                        it.setPersistentRepairRevoke(PendingPersistentRepairRevokeIntent.newBuilder()
                            .setCommand(request.execute.revokeRuntimePersistentRepair).setMutationRef(request.mutationRef)
                            .setScoped(preview.scoped))
                    }
                }.build()
            val directory = Files.createTempDirectory("persistent-core-intent").toFile()
            try {
                val file = File(directory, "private/intent.pb")
                fun store() = AndroidTargetOperationIntentStore(file, nowMs = { request.mutationRef.createdUnixMs + 60_000 },
                    syncDirectory = { f -> FileChannel.open(f.toPath(), StandardOpenOption.READ).use { it.force(true) } })
                val read = TargetOperationIntentRequest.newBuilder().setRead(true).build()
                val before = store().execute(read).snapshot
                val create = TargetOperationIntentRequest.newBuilder().setCreate(CreateTargetOperationIntent.newBuilder()
                    .setExpectedRevision(before.revision).setIntent(intent)).build()
                val saved = store().execute(create).snapshot
                assertEquals(intent, saved.intent)
                assertEquals(saved, store().execute(read).snapshot)
                assertEquals(saved, store().execute(create).snapshot)
                val delete = TargetOperationIntentRequest.newBuilder().setDelete(DeleteTargetOperationIntent.newBuilder()
                    .setExpectedRevision(saved.revision).setExpectedIntentId(intent.intentId)
                    .setExpectedIntentSha256(AndroidTargetOperationIntentStore.intentSHA256(intent))).build()
                val removed = store().execute(delete).snapshot
                assertFalse(removed.hasIntent())
                assertEquals(removed, store().execute(read).snapshot)
                assertThrows(TargetIntentConflict::class.java) { store().execute(create) }
            } finally {
                directory.deleteRecursively()
            }
        }
    }

    @Test fun `any-family domain does not authorize a mismatched family-specific observation`() {
        val (request, bytes) = pair(2)
        val preview = request.execute.previewRuntimePersistentRepair
        val response = ResponseEnvelope.parseFrom(bytes).execute
        assertEquals("any", response.previewRuntimePersistentRepair.scoped.evidence.target.family)
        for (family in listOf("ipv4", "ipv6")) {
            val changed = request.execute.toBuilder().setPreviewRuntimePersistentRepair(preview.toBuilder()
                .setScoped(preview.scoped.toBuilder().setTarget(preview.scoped.target.toBuilder().setFamily(family)))).build()
            assertThrows(AndroidControlV1ProviderDataException::class.java) {
                AndroidRuntimePersistentRepairValidation.result(changed, response)
            }
        }
        val scoped = response.previewRuntimePersistentRepair.scoped
        val unknown = scoped.toBuilder().setEvidence(scoped.evidence.toBuilder().setTarget(
            scoped.evidence.target.toBuilder().setFamily("dual"))).build()
        assertThrows(AndroidControlV1ProviderDataException::class.java) {
            AndroidScopedPersistentRepairValidation.review(unknown, preview.profileId)
        }
    }
}
