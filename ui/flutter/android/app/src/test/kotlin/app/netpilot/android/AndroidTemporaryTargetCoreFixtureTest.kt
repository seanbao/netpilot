package app.netpilot.android

import app.netpilot.contract.v1.*
import org.junit.Assert.*
import org.junit.Test

/** Pinned historical public workflows; only explicit test-stub envelopes use current transport.
 * Core15 uses trusted test ports; only the separate Native11 producer supplies
 * actual original socket/actor/install/use custody. This Host consumer is not
 * Android VPN/socket execution and cannot recreate any captured permission. */
class AndroidTemporaryTargetCoreFixtureTest {
    private data class PairBytes(val request: RequestEnvelope, val response: ResponseEnvelope, val bytes: ByteArray, val family: String, val label: String)

    private fun pair(family: String, label: String): PairBytes {
        val capture = CapturedFixtureReplay.load(javaClass, family, label)
        val q = capture.request
        val bytes = capture.responseBytes
        val r = capture.response
        assertEquals(1, q.protocolVersion)
        assertEquals(q.protocolVersion, r.protocolVersion)
        assertEquals(q.schemaFingerprint, r.schemaFingerprint)
        assertEquals(q.requestId, r.requestId)
        assertTrue(q.requestId.isNotEmpty())
        assertFalse(r.hasError())
        return PairBytes(q, r, bytes, family, label)
    }

    private fun forward(pair: PairBytes): ExecuteResponse {
        var calls = 0
        val transport = CapturedFixtureReplay.load(javaClass, pair.family, pair.label).currentTransport()
        val adapter = AndroidCoreControlV1RuntimeOperations({}, { forwarded ->
            calls++
            assertEquals(transport.request, RequestEnvelope.parseFrom(forwarded))
            transport.responseBytes
        }, {})
        val result = adapter.execute(transport.request)
        assertEquals(pair.response.execute, result)
        assertEquals(1, calls)
        if (pair.request.hasMutationRef()) {
            assertEquals(pair.request.mutationRef.payloadFingerprint,
                AndroidControlV1MutationCanonicalizer.canonicalize(pair.request.execute).fingerprint)
        }
        return result
    }

    private fun workflow(family: String, labels: List<String>) = labels.associateWith { label ->
        val pair = pair(family, label)
        forward(pair)
        pair
    }

    private fun record(pair: PairBytes) = pair.response.execute.readRuntimeTemporaryTargetRoute.recordsList.single()

    @Test fun `whole current scoped Core and actual Native workflows preserve all original stages`() {
        val core = workflow("scoped_temporary_target_core_current", listOf(
            "candidates-only", "selected-preview", "apply", "apply-replay", "query",
            "saved-native-unavailable", "offline-revoke", "revoked-native-unavailable",
            "installed-selected-preview", "installed-apply", "actual-opaque-holder-installed",
            "actual-opaque-use-history", "installed-revoke", "actual-holder-retirement-pending",
            "actual-holder-confirmed-inactive"))
        val native = workflow("scoped_temporary_native_core_current", listOf(
            "grant-review", "grant-confirm", "empty", "choices", "preview", "apply",
            "apply-replay", "active", "used", "revoke", "inactive"))
        assertEquals(15, core.size)
        assertEquals(11, native.size)
        val operations = core.values.map { it.request.execute.operationCase.number }.toSet()
        assertEquals(setOf(120, 146, 147, 148, 149), operations)
        assertTrue(native.values.map { it.request.execute.operationCase.number }.toSet()
            .containsAll(setOf(146, 147, 148, 149)))
        val executionStates = (core.values + native.values).flatMap { pair ->
            val result = pair.response.execute
            if (!result.hasReadRuntimeTemporaryTargetRoute()) emptyList()
            else result.readRuntimeTemporaryTargetRoute.let { read ->
                read.recordsList.map { it.executionStatus.state } +
                    if (read.hasEmptySlotExecutionStatus()) listOf(read.emptySlotExecutionStatus.state) else emptyList()
            }
        }.toSet()
        assertTrue(executionStates.containsAll(setOf(
            RuntimeTemporaryTargetExecutionState.RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_UNAVAILABLE,
            RuntimeTemporaryTargetExecutionState.RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_PENDING_INSTALL,
            RuntimeTemporaryTargetExecutionState.RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_ACTIVE,
            RuntimeTemporaryTargetExecutionState.RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_INACTIVE)))

        for ((values, previewLabel, choicesLabel) in listOf(Triple(core, "selected-preview", "candidates-only"), Triple(native, "preview", "choices"))) {
            val choices = values.getValue(choicesLabel).response.execute.previewRuntimeTemporaryTargetRoute
            assertTrue(choices.hasScoped())
            assertFalse(choices.scoped.hasSelectedCandidate())
            assertTrue(choices.previewId.isEmpty())
            val preview = values.getValue(previewLabel).response.execute.previewRuntimeTemporaryTargetRoute
            assertTrue(preview.hasScoped())
            assertTrue(preview.scoped.hasSelectedCandidate())
            assertFalse(preview.hasSelectedPath())
            assertFalse(preview.hasAuthority())
            assertEquals(values.getValue(previewLabel).request.execute.previewRuntimeTemporaryTargetRoute.selectedCandidateReference,
                preview.scoped.selectedCandidate.candidateReference)
            val apply = values.getValue("apply")
            val replay = values.getValue("apply-replay")
            assertEquals(apply.request.execute, replay.request.execute)
            assertEquals(apply.request.mutationRef, replay.request.mutationRef)
            assertEquals(apply.response.execute.applyRuntimeTemporaryTargetRoute, replay.response.execute.applyRuntimeTemporaryTargetRoute)
        }
        val apply = core.getValue("apply")
        val query = core.getValue("query")
        assertEquals(apply.request.mutationRef, query.request.execute.queryMutation.ref)
        assertEquals(apply.response.execute.applyRuntimeTemporaryTargetRoute.result, query.response.execute.queryMutation.temporaryTargetRoute)
        assertEquals(apply.response.execute.applyRuntimeTemporaryTargetRoute.mutation, query.response.execute.queryMutation.receipt)
        val saved = record(core.getValue("saved-native-unavailable"))
        assertEquals(apply.response.execute.applyRuntimeTemporaryTargetRoute.result.recordId, saved.recordId)
        assertEquals(RuntimeTemporaryTargetExecutionState.RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_UNAVAILABLE, saved.executionStatus.state)
        assertEquals(RuntimeTemporaryTargetRouteState.RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_REVOKED,
            record(core.getValue("revoked-native-unavailable")).state)
        assertEquals(RuntimeTemporaryTargetExecutionState.RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_PENDING_INSTALL,
            record(core.getValue("actual-holder-retirement-pending")).executionStatus.state)

        val active = record(native.getValue("active"))
        val used = record(native.getValue("used"))
        val inactive = record(native.getValue("inactive"))
        assertTrue(active.hasScoped())
        assertEquals(RuntimeTemporaryTargetExecutionState.RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_ACTIVE, active.executionStatus.state)
        assertTrue(active.executionStatus.installationReference.isNotEmpty())
        assertTrue(active.executionStatus.snapshotSha256.isEmpty())
        assertEquals(0, used.recentUsesCount)
        assertEquals(1, used.scopedRecentUsesCount)
        val use = used.scopedRecentUsesList.single()
        assertEquals(used.recordId, use.recordId)
        assertEquals(used.scoped.revision, use.recordRevision)
        assertEquals(used.scoped.source.selectedCandidate.candidateReference, use.candidateReference)
        assertTrue(use.adapterChainCount > 0)
        assertEquals(RuntimeTemporaryTargetRouteState.RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_REVOKED, inactive.state)
        assertEquals(RuntimeTemporaryTargetExecutionState.RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_INACTIVE, inactive.executionStatus.state)
        assertEquals(used.scopedRecentUsesList, inactive.scopedRecentUsesList)
        assertEquals(native.getValue("active").response.execute.readRuntimeTemporaryTargetRoute.configurationRevision,
            native.getValue("inactive").response.execute.readRuntimeTemporaryTargetRoute.configurationRevision)
        assertEquals(active.expiresAtUnixMs, inactive.expiresAtUnixMs)
    }

    @Test fun `historical thirteen exact pairs cannot cross current Host or grant named creation`() {
        for (index in 1..13) {
            val stem = "/temporary_target_core/${index.toString().padStart(2, '0')}"
            val q = RequestEnvelope.parseFrom(requireNotNull(javaClass.getResourceAsStream("$stem.request.pb")).use { it.readBytes() })
            val bytes = requireNotNull(javaClass.getResourceAsStream("$stem.response.pb")).use { it.readBytes() }
            val r = ResponseEnvelope.parseFrom(bytes)
            assertEquals(q.schemaFingerprint, r.schemaFingerprint)
            assertNotEquals(SchemaMetadata.SCHEMA_FINGERPRINT, q.schemaFingerprint)
            assertEquals(q.requestId, r.requestId)
            var forwardedCalls = 0
            val adapter = AndroidCoreControlV1RuntimeOperations({}, { forwarded ->
                forwardedCalls++
                assertEquals(q, RequestEnvelope.parseFrom(forwarded))
                bytes
            }, {})
            if (q.execute.hasPreviewRuntimeTemporaryTargetRoute()) {
                assertFalse(q.execute.previewRuntimeTemporaryTargetRoute.hasScoped())
                assertTrue(q.execute.previewRuntimeTemporaryTargetRoute.hasSelectedPath())
                val error = assertThrows(AndroidControlV1OperationException::class.java) { adapter.execute(q) }
                assertEquals(ErrorCode.ERROR_CODE_INVALID_ARGUMENT, error.code)
                assertEquals(ErrorOrigin.ERROR_ORIGIN_TRANSPORT, error.origin)
                assertEquals(0, forwardedCalls)
                assertThrows(AndroidControlV1ProviderDataException::class.java) {
                    AndroidRuntimeTemporaryTargetValidation.request(q.execute)
                }
            } else {
                assertThrows(AndroidControlV1ProviderDataException::class.java) { adapter.execute(q) }
                assertEquals(1, forwardedCalls)
            }
        }
    }
}
