package app.netpilot.android

import app.netpilot.contract.v1.*
import java.io.File
import java.nio.channels.FileChannel
import java.nio.file.Files
import java.nio.file.StandardOpenOption
import java.security.MessageDigest
import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Test

/** Pinned historical Core/Native bodies; explicit current Host stubs are not new VPN proof. */
class AndroidScopedPersistentRepairCoreFixtureTest {
    private val resourceDirectory = "/scoped_persistent_core_current"
    private val provenance by lazy {
        JSONObject(requireNotNull(javaClass.getResourceAsStream("$resourceDirectory/provenance.json")).use { it.readBytes().toString(Charsets.UTF_8) })
    }
    private fun pair(label: String): Pair<RequestEnvelope, ByteArray> {
        val directory = System.getenv("NETPILOT_SCOPED_PERSISTENT_PB_DIR")
        fun bytes(suffix: String): ByteArray = if (!directory.isNullOrBlank()) File(directory,"$label.$suffix.pb").readBytes()
            else requireNotNull(javaClass.getResourceAsStream("$resourceDirectory/$label.$suffix.pb")).use { it.readBytes() }.also { raw ->
                val files=provenance.getJSONArray("files")
                val entry=(0 until files.length()).map(files::getJSONObject).single { it.getString("name")=="$label.$suffix.pb" }
                assertEquals(entry.getLong("bytes"),raw.size.toLong())
                assertEquals(entry.getString("sha256"),MessageDigest.getInstance("SHA-256").digest(raw).joinToString("") { "%02x".format(it) })
            }
        val request = RequestEnvelope.parseFrom(bytes("request"))
        if (directory.isNullOrBlank()) {
            val capture = CapturedFixtureReplay.load(javaClass, "scoped_persistent_core_current", label)
            assertEquals(capture.request, request)
            assertArrayEquals(capture.responseBytes, bytes("response"))
            assertEquals(provenance.getString("schema"), request.schemaFingerprint)
        } else assertEquals(SchemaMetadata.SCHEMA_FINGERPRINT, request.schemaFingerprint)
        return request to bytes("response")
    }
    private fun response(label: String) = ResponseEnvelope.parseFrom(pair(label).second).execute
    private fun reviewed() = response("preview").previewRuntimePersistentRepair.scoped
    @Test fun `historical scoped producer envelopes remain rejected without header repair`() {
        for (label in listOf("empty", "preview", "apply", "apply-replay", "active", "used", "revoke", "inactive")) {
            val stem = "/scoped_persistent_current_core/$label"
            val request = requireNotNull(javaClass.getResourceAsStream("$stem.request.pb")).use { RequestEnvelope.parseFrom(it) }
            val bytes = requireNotNull(javaClass.getResourceAsStream("$stem.response.pb")).use { it.readBytes() }
            val response = ResponseEnvelope.parseFrom(bytes)
            assertNotEquals(SchemaMetadata.SCHEMA_FINGERPRINT, request.schemaFingerprint)
            assertNotEquals(SchemaMetadata.SCHEMA_FINGERPRINT, response.schemaFingerprint)
            assertEquals(request.schemaFingerprint, response.schemaFingerprint)
            assertEquals(request.requestId, response.requestId)
            assertThrows(AndroidControlV1ProviderDataException::class.java) {
                AndroidCoreControlV1RuntimeOperations({}, { bytes }, {}).execute(request)
            }
        }
    }
    @Test fun `actual opaque recipe commit use revoke and empty holder cross strict Host`() {
        var uses = 0; val states=mutableSetOf<String>()
        for(label in listOf("empty","preview","apply","apply-replay","active","used","revoke","inactive")) {
            val (request,bytes)=pair(label); val expected=ResponseEnvelope.parseFrom(bytes)
            assertFalse(expected.hasError())
            val external = System.getenv("NETPILOT_SCOPED_PERSISTENT_PB_DIR")
            val captured = if (external.isNullOrBlank()) CapturedFixtureReplay.load(javaClass, "scoped_persistent_core_current", label) else null
            val transport = captured?.currentTransport()
            val currentRequest = transport?.request ?: request
            val currentResponseBytes = transport?.responseBytes ?: bytes
            val actual=AndroidCoreControlV1RuntimeOperations({}, { forwarded -> assertEquals(currentRequest,RequestEnvelope.parseFrom(forwarded));currentResponseBytes },{}).execute(currentRequest)
            assertEquals(expected.execute,actual)
            if(request.hasMutationRef()) assertEquals(request.mutationRef.payloadFingerprint,AndroidControlV1MutationCanonicalizer.canonicalize(request.execute).fingerprint)
            if(actual.hasPreviewRuntimePersistentRepair()) {
                assertFalse(actual.previewRuntimePersistentRepair.hasReviewed())
                assertEquals("original_group_member",actual.previewRuntimePersistentRepair.scoped.recipe.kind)
                assertEquals("native",actual.previewRuntimePersistentRepair.scoped.recipe.nestedBehavior)
            }
            if(actual.hasReadRuntimePersistentRepairs()) actual.readRuntimePersistentRepairs.recordsList.forEach {
                assertTrue(it.hasScoped());assertFalse(it.hasReviewed());assertEquals(0,it.recentUsesCount)
                assertEquals("unconfirmed",it.scoped.reviewed.businessCompletion)
                states += it.executionStatus.state;uses += it.scopedRecentUsesCount
                assertTrue(it.executionStatus.snapshotSha256.isEmpty());assertEquals(0L,it.executionStatus.snapshotGeneration)
                assertTrue(it.executionStatus.collectionSha256.isEmpty());assertTrue(it.executionStatus.executionSha256.isEmpty())
            }
        }
        assertTrue(states.containsAll(setOf("confirmed_active","confirmed_inactive")))
        assertEquals(2,uses) // Original actual terminal in used and revoked history.
    }
    @Test fun `request presence correlation and native semantics cannot be replaced by legacy DTOs`() {
        val request=pair("preview").first.execute;val result=response("preview")
        val q=request.previewRuntimePersistentRepair
        for(bad in listOf(q.toBuilder().clearScoped().clearComparisonReference(),q.toBuilder().setObservation(RuntimeTemporaryTargetObservationRef.getDefaultInstance()),
            q.toBuilder().setSelectedPath(PathRef.newBuilder().setType(PathType.PATH_TYPE_DIRECT)),
            q.toBuilder().setPersistentPermissions(q.persistentPermissions.toBuilder().clearProxyToDirect()),
            q.toBuilder().setPersistentPermissions(q.persistentPermissions.toBuilder().setAllowSelectedOtherRoot(true)))) {
            assertThrows(AndroidControlV1ProviderDataException::class.java) {AndroidRuntimePersistentRepairValidation.request(request.toBuilder().setPreviewRuntimePersistentRepair(bad).build())}
        }
        for(bad in listOf(q.toBuilder().setComparisonReference("foreign:comparison"),q.toBuilder().setSelectedCandidateReference("foreign:candidate"),
            q.toBuilder().setScoped(q.scoped.toBuilder().setObservationReference("foreign:original")),
            q.toBuilder().setScoped(q.scoped.toBuilder().setTarget(q.scoped.target.toBuilder().setPort(8443))))) {
            assertThrows(AndroidControlV1ProviderDataException::class.java) {AndroidRuntimePersistentRepairValidation.result(request.toBuilder().setPreviewRuntimePersistentRepair(bad).build(),result)}
        }
        val s=reviewed()
        for(bad in listOf(s.toBuilder().setBusinessCompletion("completed"),s.toBuilder().setNewConnectionsOnly(false),
            s.toBuilder().setRecipe(s.recipe.toBuilder().setNestedBehavior("flattened_leaf")),
            s.toBuilder().setRecipe(s.recipe.toBuilder().clearFirstMember()),
            s.toBuilder().setPermissions(s.permissions.toBuilder().setProxyToDirect(true)),
            s.toBuilder().setEvidence(s.evidence.toBuilder().setOriginal(s.evidence.original.toBuilder().setLayers(0,RuntimeTargetVerificationLayer.newBuilder().setName("adapter").setOutcome("verified")))),
            s.toBuilder().setEvidence(s.evidence.toBuilder().setSelected(s.evidence.selected.toBuilder().setBodyComplete(false))))) {
            assertThrows(AndroidControlV1ProviderDataException::class.java) {AndroidScopedPersistentRepairValidation.review(bad.build(),s.profileId)}
        }
    }
    @Test fun `comparison only request still requires exact proof selected branch and fresh committed lineage`() {
        // Derived validator cases over the unchanged captured body, not new Native execution.
        val original = pair("preview").first.execute
        val q = original.previewRuntimePersistentRepair.toBuilder().clearScoped().build()
        val request = original.toBuilder().setPreviewRuntimePersistentRepair(q).build()
        val result = response("preview")
        AndroidRuntimePersistentRepairValidation.request(request)
        AndroidRuntimePersistentRepairValidation.result(request, result)
        val source = result.previewRuntimePersistentRepair.sourceStateVersion
        val refreshed = result.toBuilder().setPreviewRuntimePersistentRepair(result.previewRuntimePersistentRepair.toBuilder()
            .setSourceStateVersion(source.toBuilder().setGeneration(source.generation + 1))).build()
        AndroidRuntimePersistentRepairValidation.result(original, refreshed)
        for (bad in listOf(q.toBuilder().clearComparisonReference(), q.toBuilder().clearSelectedCandidateReference(),
            q.toBuilder().setComparisonReference("unrelated-comparison"), q.toBuilder().setSelectedCandidateReference("unrelated-branch"))) {
            assertThrows(AndroidControlV1ProviderDataException::class.java) {
                val wrong = original.toBuilder().setPreviewRuntimePersistentRepair(bad).build()
                AndroidRuntimePersistentRepairValidation.request(wrong)
                AndroidRuntimePersistentRepairValidation.result(wrong, result)
            }
        }
        val foreign = refreshed.toBuilder().setPreviewRuntimePersistentRepair(refreshed.previewRuntimePersistentRepair.toBuilder()
            .setSourceStateVersion(source.toBuilder().setLineage("s1:" + "f".repeat(32)))).build()
        assertThrows(AndroidControlV1ProviderDataException::class.java) { AndroidRuntimePersistentRepairValidation.result(original, foreign) }
        val future = original.toBuilder().setPreviewRuntimePersistentRepair(original.previewRuntimePersistentRepair.toBuilder()
            .setScoped(original.previewRuntimePersistentRepair.scoped.toBuilder().setExpectedStateVersion(source.toBuilder()
                .setGeneration(source.generation + 2)))).build()
        assertThrows(AndroidControlV1ProviderDataException::class.java) { AndroidRuntimePersistentRepairValidation.result(future, refreshed) }
    }
    @Test fun `scoped status and original terminal cannot borrow snapshot leaf or another record`() {
        val request=pair("used").first.execute;val result=response("used");val page=result.readRuntimePersistentRepairs;val record=page.recordsList.single()
        val use=record.scopedRecentUsesList.single()
        for(bad in listOf(record.toBuilder().setReviewed(RuntimePersistentRepairReview.getDefaultInstance()),
            record.toBuilder().setExecutionStatus(record.executionStatus.toBuilder().setSnapshotSha256("sha256:"+"a".repeat(64)).setSnapshotGeneration(1)),
            record.toBuilder().setExecutionStatus(record.executionStatus.toBuilder().setRecordRevision(record.recordRevision+1)),
            record.toBuilder().setScopedRecentUses(0,use.toBuilder().setRecordId("prr1:"+"b".repeat(32))),
            record.toBuilder().setScopedRecentUses(0,use.toBuilder().setDestinationIsFakeIp(true)),
            record.toBuilder().setScopedRecentUses(0,use.toBuilder().setRule(use.rule.toBuilder().setBindingOrdinal(use.rule.bindingOrdinal+1))),
            record.toBuilder().setScopedRecentUses(0,use.toBuilder().setAdapterChain(use.adapterChainCount-1,"foreign-root")))) {
            val wrong=result.toBuilder().setReadRuntimePersistentRepairs(page.toBuilder().setRecords(0,bad)).build()
            assertThrows(AndroidControlV1ProviderDataException::class.java) {AndroidRuntimePersistentRepairValidation.result(request,wrong)}
        }
    }
    @Test fun `frozen scoped apply and revoke survive disk restart without actor or authority refresh`() {
        val s=reviewed()
        for(label in listOf("apply","revoke")) {
            val request=pair(label).first;val base=TargetOperationIntent.newBuilder().setIntentId("toi1_"+(if(label=="apply") "a" else "b").repeat(32))
                .setCreatedUnixMs(request.mutationRef.createdUnixMs).setProfileDisplayName("Actual scoped source")
            if(label=="apply") base.setPersistentRepairApply(PendingPersistentRepairApplyIntent.newBuilder().setCommand(request.execute.applyRuntimePersistentRepair).setMutationRef(request.mutationRef).setScoped(s))
            else base.setPersistentRepairRevoke(PendingPersistentRepairRevokeIntent.newBuilder().setCommand(request.execute.revokeRuntimePersistentRepair).setMutationRef(request.mutationRef).setScoped(s))
            val intent=base.build();val dir=Files.createTempDirectory("scoped-persistent-intent").toFile()
            try {
                val file=File(dir,"private/intent.pb")
                fun store()=AndroidTargetOperationIntentStore(file,nowMs={s.reviewUntilUnixMs+60_000},syncDirectory={f -> FileChannel.open(f.toPath(),StandardOpenOption.READ).use {it.force(true)}})
                val read=TargetOperationIntentRequest.newBuilder().setRead(true).build();val before=store().execute(read).snapshot
                val create=TargetOperationIntentRequest.newBuilder().setCreate(CreateTargetOperationIntent.newBuilder().setExpectedRevision(before.revision).setIntent(intent)).build()
                val saved=store().execute(create).snapshot;assertEquals(intent,saved.intent);assertEquals(saved,store().execute(read).snapshot);assertEquals(saved,store().execute(create).snapshot)
                val wrong=base.clone().also {if(label=="apply")it.setPersistentRepairApply(intent.persistentRepairApply.toBuilder().setReviewed(RuntimePersistentRepairReview.getDefaultInstance())) else it.setPersistentRepairRevoke(intent.persistentRepairRevoke.toBuilder().setReviewed(RuntimePersistentRepairReview.getDefaultInstance()))}.build()
                assertThrows(IllegalArgumentException::class.java) {AndroidTargetOperationIntentValidation.intent(wrong)}
                val delete=TargetOperationIntentRequest.newBuilder().setDelete(DeleteTargetOperationIntent.newBuilder().setExpectedRevision(saved.revision).setExpectedIntentId(intent.intentId).setExpectedIntentSha256(AndroidTargetOperationIntentStore.intentSHA256(intent))).build()
                val removed=store().execute(delete).snapshot;assertFalse(removed.hasIntent());assertEquals(removed,store().execute(read).snapshot)
                assertThrows(TargetIntentConflict::class.java) {store().execute(create)}
            } finally {dir.deleteRecursively()}
        }
    }
}
