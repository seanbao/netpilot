package app.netpilot.android

import app.netpilot.contract.v1.RequestEnvelope
import app.netpilot.contract.v1.SchemaMetadata
import java.nio.file.Files
import org.junit.Assert.*
import org.junit.Test

class CapturedFixtureReplayTest {
    private val family = "scoped_transfer_page_final_current"
    private val stem = "page-first"

    @Test fun `derived transport keeps all original bodies and raw bytes while raw old FP stays rejected`() {
        val capture = CapturedFixtureReplay.load(javaClass, family, stem)
        val rawRequest = requireNotNull(javaClass.getResourceAsStream("/$family/$stem.request.pb")).use { it.readBytes() }
        val rawResponse = requireNotNull(javaClass.getResourceAsStream("/$family/$stem.response.pb")).use { it.readBytes() }
        assertArrayEquals(rawRequest, capture.requestBytes)
        assertArrayEquals(rawResponse, capture.responseBytes)
        assertEquals(CapturedFixtureReplay.CAPTURE_FINGERPRINT, capture.request.schemaFingerprint)
        assertNotEquals(SchemaMetadata.SCHEMA_FINGERPRINT, capture.request.schemaFingerprint)
        val transport = capture.currentTransport()
        assertEquals(SchemaMetadata.SCHEMA_FINGERPRINT, transport.request.schemaFingerprint)
        assertEquals(SchemaMetadata.SCHEMA_FINGERPRINT, transport.response.schemaFingerprint)
        assertArrayEquals(capture.request.execute.toByteArray(), transport.request.execute.toByteArray())
        assertArrayEquals(capture.response.execute.toByteArray(), transport.response.execute.toByteArray())
        assertEquals(capture.request, transport.request.toBuilder().setSchemaFingerprint(CapturedFixtureReplay.CAPTURE_FINGERPRINT).build())
        assertEquals(capture.response, transport.response.toBuilder().setSchemaFingerprint(CapturedFixtureReplay.CAPTURE_FINGERPRINT).build())
        val detached = capture.responseBytes
        detached[0] = (detached[0].toInt() xor 1).toByte()
        assertArrayEquals(rawResponse, capture.responseBytes)
        var oldCalls = 0
        val oldError = assertThrows(AndroidControlV1ProviderDataException::class.java) {
            AndroidCoreControlV1RuntimeOperations({}, { sent ->
                oldCalls++
                assertEquals(capture.request, RequestEnvelope.parseFrom(sent))
                capture.responseBytes
            }, {}).execute(capture.request)
        }
        assertEquals(1, oldCalls)
        assertEquals("schema_fingerprint", oldError.field)
        var derivedCalls = 0
        val body = AndroidCoreControlV1RuntimeOperations({}, { sent ->
            derivedCalls++
            assertEquals(transport.request, RequestEnvelope.parseFrom(sent))
            transport.responseBytes
        }, {}).execute(transport.request)
        assertEquals(1, derivedCalls)
        assertEquals(capture.response.execute, body)
    }

    @Test fun `unknown family and traversal cannot opt into the reviewed transition`() {
        assertThrows(IllegalArgumentException::class.java) {
            CapturedFixtureReplay.load(javaClass, "unreviewed-family", stem)
        }
        assertThrows(IllegalArgumentException::class.java) {
            CapturedFixtureReplay.load(javaClass, family, "../$stem")
        }
    }

    @Test fun `external copy must match original provenance and cannot carry tampered or mixed headers`() {
        val capture = CapturedFixtureReplay.load(javaClass, family, stem)
        val directory = Files.createTempDirectory("captured-fixture-copy").toFile()
        try {
            val request = directory.resolve("$stem.request.pb")
            val response = directory.resolve("$stem.response.pb")
            request.writeBytes(capture.requestBytes)
            response.writeBytes(capture.responseBytes)
            assertArrayEquals(capture.responseBytes, CapturedFixtureReplay.load(javaClass, family, stem, directory.path).responseBytes)
            response.writeBytes(capture.responseBytes.copyOf().apply { this[lastIndex] = (this[lastIndex].toInt() xor 1).toByte() })
            assertThrows(IllegalStateException::class.java) { CapturedFixtureReplay.load(javaClass, family, stem, directory.path) }
            response.writeBytes(capture.responseBytes)
            request.writeBytes(capture.request.toBuilder().setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT).build().toByteArray())
            assertThrows(IllegalStateException::class.java) { CapturedFixtureReplay.load(javaClass, family, stem, directory.path) }
        } finally { directory.deleteRecursively() }
    }

    @Test fun `P11 diagnostics and recovery proof missing from original ordinary body remain unknown without backfill`() {
        val capture = CapturedFixtureReplay.load(javaClass, family, "ordinary-dial")
        val rawResponse = capture.responseBytes
        val original = capture.response.execute.readRuntimeTargetEvidence
        assertTrue(original.itemsCount > 0)
        val transport = capture.currentTransport()
        val derived = transport.response.execute.readRuntimeTargetEvidence
        assertEquals(original, derived)
        assertArrayEquals(capture.response.execute.toByteArray(), transport.response.execute.toByteArray())
        for (index in 0 until original.itemsCount) {
            val oldEvent = original.getItems(index).detail.rawEvent
            val event = derived.getItems(index).detail.rawEvent
            assertTrue(oldEvent.hasOrdinaryObservation())
            assertEquals("", event.ruleType)
            assertEquals("", event.ruleProviderName)
            assertEquals("", event.ruleProviderRevision)
            val oldMetadata = oldEvent.ordinaryObservation
            val metadata = event.ordinaryObservation
            assertEquals("", metadata.configurationSourceKind)
            assertEquals("", metadata.configurationSourceName)
            assertEquals("", metadata.subscriptionUrlSha256)
            assertTrue(oldMetadata.source.hasNetworkContext())
            assertEquals("", metadata.source.networkContext.stableUnderlaySha256)
            assertArrayEquals(oldMetadata.source.networkContext.toByteArray(), metadata.source.networkContext.toByteArray())
            assertEquals(oldMetadata.source.identitySha256, metadata.source.identitySha256)
            assertArrayEquals(oldMetadata.source.toByteArray(), metadata.source.toByteArray())
            assertArrayEquals(oldMetadata.toByteArray(), metadata.toByteArray())
            assertArrayEquals(oldEvent.toByteArray(), event.toByteArray())
        }
        assertArrayEquals(rawResponse, capture.responseBytes)
        assertEquals(CapturedFixtureReplay.CAPTURE_FINGERPRINT, capture.response.schemaFingerprint)
        assertNotEquals(capture.response.schemaFingerprint, transport.response.schemaFingerprint)
    }

    @Test fun `old profile preview cannot be upgraded into a current settings preview`() {
        val capture = CapturedFixtureReplay.load(javaClass, "profile_repair_input_core_current", "restore-preview")
        val preview = capture.response.execute.previewProfileUpdate
        assertFalse(preview.hasCurrentSettings())
        assertFalse(preview.hasCandidateSettings())
        assertFalse(preview.hasOverlayRulesChanged())
        assertFalse(preview.hasAppScopeSelectionChanged())
        assertThrows(IllegalStateException::class.java) { capture.currentTransport() }
    }
}
