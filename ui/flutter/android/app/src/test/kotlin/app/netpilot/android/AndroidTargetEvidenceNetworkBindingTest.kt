package app.netpilot.android

import app.netpilot.contract.v1.*
import org.junit.Assert.*
import org.junit.Test

class AndroidTargetEvidenceNetworkBindingTest {
    private val current = AndroidRoutingNetworkContext(
        androidNetworkGeneration = 4, revision = 7,
        transport = AndroidRoutingNetworkTransport.WIFI, metered = false,
        ipv4Available = true, ipv6Available = false, dnsEpoch = 7, routeEpoch = 7,
    ).toProto()

    private fun first(network: RuntimeNetworkContextSnapshot? = null): RequestEnvelope {
        val page = RuntimeTargetEvidenceFirstPage.newBuilder().setProfileId("profile-home").setPageSize(8)
        network?.let { page.networkContext = it }
        return envelope(ReadRuntimeTargetEvidenceRequest.newBuilder().setFirstPage(page).build())
    }

    private fun envelope(read: ReadRuntimeTargetEvidenceRequest) = RequestEnvelope.newBuilder()
        .setProtocolVersion(1).setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
        .setRequestId("target-network-read").setDeadlineUnixMs(10_000)
        .setExecute(ExecuteRequest.newBuilder().setReadRuntimeTargetEvidence(read)).build()

    private fun response(request: RequestEnvelope, currentNetwork: Boolean = false): ByteArray {
        val page = ReadRuntimeTargetEvidenceResponse.newBuilder()
            .setProfileId("profile-home").setConfigurationRevision("sha256:" + "a".repeat(64))
            .setSourceStateVersion(StateVersion.newBuilder().setLineage("s1:" + "1".repeat(32)).setGeneration(1))
            .setScopeStatus(if (currentNetwork) "current" else "retained").setCurrentNetworkVerified(currentNetwork)
            .setSnapshotId("rts1_" + "1".repeat(32)).setSnapshotUnixMs(1_000).setComplete(true)
            .setRetention(RuntimeTargetRetention.newBuilder().setRetainedScopeOnly(true))
        return ResponseEnvelope.newBuilder().setProtocolVersion(1)
            .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT).setRequestId(request.requestId)
            .setCompletedUnixMs(1_000)
            .setExecute(ExecuteResponse.newBuilder().setReadRuntimeTargetEvidence(page)).build().toByteArray()
    }

    @Test fun `UI first page without a network is bound to the current host network`() {
        val request = first()
        var initialized = false
        val adapter = AndroidCoreControlV1RuntimeOperations(
            ensureCoreInitialized = { initialized = true },
            executeCoreControlV1 = { raw ->
                val forwarded = RequestEnvelope.parseFrom(raw)
                assertEquals(current, forwarded.execute.readRuntimeTargetEvidence.firstPage.networkContext)
                assertEquals(request, forwarded.toBuilder().setExecute(forwarded.execute.toBuilder()
                    .setReadRuntimeTargetEvidence(forwarded.execute.readRuntimeTargetEvidence.toBuilder()
                        .setFirstPage(forwarded.execute.readRuntimeTargetEvidence.firstPage.toBuilder().clearNetworkContext()))).build())
                response(forwarded, currentNetwork = true)
            },
            onCommittedRuntimeMutation = { fail("a read cannot commit a mutation") },
            currentTargetEvidenceNetwork = { assertTrue(initialized); current },
        )
        assertTrue(adapter.execute(request).readRuntimeTargetEvidence.currentNetworkVerified)
        assertFalse(request.execute.readRuntimeTargetEvidence.firstPage.hasNetworkContext())
    }

    @Test fun `caller network cannot replace the host observation or invent an unavailable network`() {
        val forged = current.toBuilder().setRevision(999).setDnsEpoch(999).build()
        for (host in listOf(current, null)) {
            val adapter = AndroidCoreControlV1RuntimeOperations(
                ensureCoreInitialized = {},
                executeCoreControlV1 = { raw ->
                    val forwarded = RequestEnvelope.parseFrom(raw)
                    val page = forwarded.execute.readRuntimeTargetEvidence.firstPage
                    assertEquals(host != null, page.hasNetworkContext())
                    if (host != null) assertEquals(host, page.networkContext)
                    response(forwarded, currentNetwork = host != null)
                },
                onCommittedRuntimeMutation = { fail("a read cannot commit a mutation") },
                currentTargetEvidenceNetwork = { host },
            )
            val page = adapter.execute(first(forged)).readRuntimeTargetEvidence
            assertEquals(host != null, page.currentNetworkVerified)
            assertEquals(if (host == null) "retained" else "current", page.scopeStatus)
        }
    }

    @Test fun `network changed or lost while Core reads cannot publish current evidence`() {
        for (after in listOf(current.toBuilder().setRevision(8).build(), null)) {
            var host: RuntimeNetworkContextSnapshot? = current
            val adapter = AndroidCoreControlV1RuntimeOperations(
                ensureCoreInitialized = {},
                executeCoreControlV1 = { raw -> host = after; response(RequestEnvelope.parseFrom(raw), true) },
                onCommittedRuntimeMutation = {}, currentTargetEvidenceNetwork = { host },
            )
            val error = assertThrows(AndroidControlV1ProviderDataException::class.java) { adapter.execute(first()) }
            assertEquals("target.network_context", error.field)
        }
    }

    @Test fun `continuation reads preserve their frozen token without consulting a newer network`() {
        val request = envelope(ReadRuntimeTargetEvidenceRequest.newBuilder().setPageToken("rtc1_frozen_token").build())
        val adapter = AndroidCoreControlV1RuntimeOperations(
            ensureCoreInitialized = {},
            executeCoreControlV1 = { raw -> assertArrayEquals(request.toByteArray(), raw); response(request) },
            onCommittedRuntimeMutation = {},
            currentTargetEvidenceNetwork = { error("continuation cannot be rebound") },
        )
        adapter.execute(request)
    }
}
