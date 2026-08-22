package app.netpilot.android

import app.netpilot.contract.v1.*
import java.io.File
import org.junit.Assert.*
import org.junit.Test

/** Real binary Core+journal producer bytes with a trusted-port fixture.
 * This is not proof of native socket/VPN installation or Android routing. */
class ScopedTemporaryCoreFixtureTest {
    private fun bytes(label: String, side: String): ByteArray {
        val dir = System.getenv("NETPILOT_SCOPED_TEMPORARY_EXPORT_DIR")
        return if (!dir.isNullOrEmpty()) File(dir, "$label.$side.pb").readBytes()
        else requireNotNull(javaClass.getResourceAsStream("/scoped_temporary_target_core_current/$label.$side.pb")) {
            "Actual passed scoped temporary Core fixture missing: $label.$side.pb"
        }.use { it.readBytes() }
    }
    private fun pair(label: String): Pair<RequestEnvelope, ResponseEnvelope> {
        val external = System.getenv("NETPILOT_SCOPED_TEMPORARY_EXPORT_DIR")
        val capture = if (external.isNullOrEmpty()) CapturedFixtureReplay.load(javaClass, "scoped_temporary_target_core_current", label) else null
        val q = capture?.request ?: RequestEnvelope.parseFrom(bytes(label, "request"))
        val r = capture?.response ?: ResponseEnvelope.parseFrom(bytes(label, "response"))
        assertEquals(1, q.protocolVersion)
        assertEquals(q.protocolVersion, r.protocolVersion)
        if (capture == null) assertEquals(SchemaMetadata.SCHEMA_FINGERPRINT, q.schemaFingerprint)
        assertEquals(q.schemaFingerprint, r.schemaFingerprint)
        assertEquals(q.requestId, r.requestId)
        assertFalse(r.hasError())
        AndroidRuntimeTemporaryTargetValidation.request(q.execute)
        if (q.execute.hasQueryMutation()) AndroidRuntimeTemporaryTargetValidation.query(r.execute.queryMutation)
        else AndroidRuntimeTemporaryTargetValidation.result(q.execute, r.execute)
        return q to r
    }
    private fun record(label: String) = pair(label).second.execute.readRuntimeTemporaryTargetRoute.recordsList.single()

    @Test fun `actual public preview apply replay and query retain one receipt with no installation claim`() {
        val choices = pair("candidates-only").second.execute.previewRuntimeTemporaryTargetRoute
        val selected = pair("selected-preview").second.execute.previewRuntimeTemporaryTargetRoute
        assertTrue(choices.hasScoped())
        assertFalse(choices.scoped.hasSelectedCandidate())
        assertTrue(choices.previewId.isEmpty())
        assertFalse(selected.hasAuthority())
        assertFalse(selected.hasSelectedPath())
        assertEquals(2, selected.scoped.candidatesCount)
        val applied = pair("apply").second.execute.applyRuntimeTemporaryTargetRoute
        assertEquals(applied, pair("apply-replay").second.execute.applyRuntimeTemporaryTargetRoute)
        assertEquals(applied.result, pair("query").second.execute.queryMutation.temporaryTargetRoute)
        val saved = record("saved-native-unavailable")
        assertEquals(applied.result.recordId, saved.recordId)
        assertEquals(RuntimeTemporaryTargetExecutionState.RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_UNAVAILABLE, saved.executionStatus.state)
        assertEquals(900_000, saved.expiresAtUnixMs - saved.createdAtUnixMs)
        pair("offline-revoke")
        val revoked = record("revoked-native-unavailable")
        assertEquals(saved.scoped.revision, revoked.scoped.revision)
        assertTrue(java.lang.Long.compareUnsigned(revoked.recordRevision, saved.recordRevision) > 0)
        assertEquals(saved.recordSha256, revoked.recordSha256)
        assertEquals(saved.expiresAtUnixMs, revoked.expiresAtUnixMs)
    }
    @Test fun `actual opaque Core installation use and retirement project independent facts not passive success`() {
        pair("installed-selected-preview")
        pair("installed-apply")
        val installed = record("actual-opaque-holder-installed")
        assertEquals(RuntimeTemporaryTargetExecutionState.RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_ACTIVE, installed.executionStatus.state)
        assertTrue(installed.executionStatus.installationReference.isNotEmpty())
        assertTrue(installed.executionStatus.snapshotSha256.isEmpty())
        val used = record("actual-opaque-use-history")
        assertEquals(0, used.recentUsesCount)
        assertEquals(1, used.scopedRecentUsesCount)
        val use = used.scopedRecentUsesList.single()
        assertEquals(-1L, use.uploadBytes)
        assertEquals(-1L, use.downloadBytes)
        assertEquals(used.scoped.revision, use.recordRevision)
        assertEquals(used.scoped.source.selectedCandidate.candidateReference, use.candidateReference)
        assertEquals("returned_connection", use.dialOutcome)
        pair("installed-revoke")
        val pending = record("actual-holder-retirement-pending")
        assertEquals(RuntimeTemporaryTargetExecutionState.RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_PENDING_INSTALL, pending.executionStatus.state)
        val inactive = record("actual-holder-confirmed-inactive")
        assertEquals(RuntimeTemporaryTargetExecutionState.RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_INACTIVE, inactive.executionStatus.state)
        assertEquals(used.scopedRecentUsesList, inactive.scopedRecentUsesList)
        assertEquals(used.scoped.revision, inactive.scoped.revision)
    }
    @Test fun `actual binary scoped provenance rejects a fake legacy snapshot or unrelated selected reference`() {
        val (q, r) = pair("selected-preview")
        val forged = r.execute.toBuilder().setPreviewRuntimeTemporaryTargetRoute(r.execute.previewRuntimeTemporaryTargetRoute.toBuilder()
            .setAuthority(RuntimeTemporaryTargetRouteAuthority.newBuilder().setGraphGeneration(1))).build()
        assertThrows(AndroidControlV1ProviderDataException::class.java) { AndroidRuntimeTemporaryTargetValidation.result(q.execute, forged) }
        val unrelated = q.execute.toBuilder().setPreviewRuntimeTemporaryTargetRoute(q.execute.previewRuntimeTemporaryTargetRoute.toBuilder()
            .setSelectedCandidateReference("demo")).build()
        assertThrows(AndroidControlV1ProviderDataException::class.java) { AndroidRuntimeTemporaryTargetValidation.result(unrelated, r.execute) }
    }
}
