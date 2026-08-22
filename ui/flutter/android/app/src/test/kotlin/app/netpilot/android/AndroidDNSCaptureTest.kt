package app.netpilot.android

import org.junit.Assert.*
import org.junit.Test

class AndroidDNSCaptureTest {
    @Test fun `versioned context is canonical independent of target plans`() {
        assertEquals("dns-network-v1:1:2" to "dns-network-v1:1:2:dns:3", AndroidDNSCaptureSource.contextIDs(1, 2, 3))
        assertEquals("dns-network-v1:${Long.MAX_VALUE}:${Long.MAX_VALUE}:dns:${Long.MAX_VALUE}",
            AndroidDNSCaptureSource.contextIDs(Long.MAX_VALUE, Long.MAX_VALUE, Long.MAX_VALUE).second)
        assertThrows(IllegalArgumentException::class.java) { AndroidDNSCaptureSource.contextIDs(0, 1, 1) }
        val source = source()
        source.validate()
        for (bad in listOf(source.copy(networkContextID = "network:legacy"), source.copy(dnsEpoch = 4),
            source.copy(ownerEpoch = "rm1:" + "a".repeat(32) + ":01"), source.copy(androidNetworkGeneration = -1))) {
            assertThrows(IllegalArgumentException::class.java) { bad.validate() }
        }
    }

    @Test fun `observed network alone cannot install or authorize a DNS capture`() {
        val native = Native()
        val applied = AndroidDNSAppliedContextStore(native)
        val capture = AndroidDNSMonitorCapture(native, applied)
        assertNull(capture.ensure(provenance(), NETWORK, { true }, { true }))
        assertEquals(0, native.installs)
        applied.publish(KEY.copy(networkRevision = 1), native.publication)
        assertNull(capture.ensure(provenance(), NETWORK, { true }, { true }))
        applied.publish(KEY, native.publication)
        val first = capture.ensure(provenance(), NETWORK, { true }, { true })
        assertNotNull(first)
        assertEquals(1, native.installs)
        assertEquals(first, capture.ensure(provenance(), NETWORK, { true }, { true }))
        assertEquals(1, native.installs)
        applied.invalidate()
        assertEquals(listOf("b".repeat(32)), native.invalidated)
        assertNull(capture.ensure(provenance(), NETWORK, { true }, { true }))
        capture.clear(requireNotNull(first).ownerEpoch)
    }

    @Test fun `publication token and owner are exact installation fences`() {
        val native = Native()
        val applied = AndroidDNSAppliedContextStore(native)
        val capture = AndroidDNSMonitorCapture(native, applied)
        applied.publish(KEY, "c".repeat(32))
        assertNull(capture.ensure(provenance(), NETWORK, { true }, { true }))
        assertEquals(0, native.installs)
        applied.publish(KEY, native.publication)
        assertNull(capture.ensure(provenance(), NETWORK, { false }, { false }))
        val first = capture.ensure(provenance(), NETWORK, { true }, { true })!!
        val next = provenance().copy(producer = provenance().producer.copy(opaqueID = "rm1:" + "d".repeat(32)))
        val second = capture.ensure(next, NETWORK, { true }, { true })!!
        assertNotEquals(first.ownerEpoch, second.ownerEpoch)
        capture.clear(first.ownerEpoch)
        assertEquals(second, native.source)
        capture.clear(second.ownerEpoch)
    }

    @Test fun `underlay side effects revoke old capture before changing physical route`() {
        val calls = mutableListOf<String>()
        val effects = AndroidVpnMihomoUnderlayEffects<String>(
            setUnderlyingNetworks = { calls += "underlay"; true }, updateSystemDns = { calls += "dns-clear" },
            beforeUnderlayChange = { calls += "revoke" }, publishSystemDNS = { key, _ -> assertEquals(KEY, key); calls += "dns-receipt" },
        )
        assertTrue(effects.setVpnUnderlay(KEY, "wifi").isSuccess)
        assertTrue(effects.publishMihomoDns(KEY, listOf("192.0.2.53")).isSuccess)
        assertTrue(effects.clearAppliedRoute(KEY.physicalEpoch).isSuccess)
        assertEquals(listOf("revoke", "underlay", "dns-receipt", "revoke", "underlay", "dns-clear"), calls)
    }

    private class Native : AndroidNativeDNSCapturePort {
        val publication = "b".repeat(32)
        var source: AndroidDNSCaptureSource? = null
        var installs = 0
        val invalidated = mutableListOf<String>()
        override fun status() = """{"runtime_token":"${"f".repeat(32)}","system_dns_publication_token":"$publication","loaded_artifact_sha256":"${source().artifactSHA256}","source":${source?.json() ?: "{}"},"configured_resolver_available":true,"supported_transport_scope":"configured_ip_direct_udp_tcp_only"}"""
        override fun install(encoded: String): String {
            val fields = BoundedNativeJSON(encoded).objectValue()
            assertEquals(publication, fields.string("expected_system_dns_publication_token"))
            source = AndroidDNSCaptureSource.fromFields(fields["source"].nativeObject()).copy(captureID = (++installs).toString(16).padStart(32, '0'))
            return status()
        }
        override fun clear(ownerEpoch: String) { if (source?.ownerEpoch == ownerEpoch) source = null }
        override fun invalidatePublication(publicationToken: String) { invalidated += publicationToken; source = null }
    }
    companion object {
        internal val NETWORK = AndroidRoutingNetworkContext(1, 2, AndroidRoutingNetworkTransport.WIFI, false, true, false, 3, 2)
        internal val KEY = AndroidUnderlayKey(AndroidVpnPhysicalEpoch(1, 1), 1, 2, 3)
        internal fun provenance() = AndroidRuntimeEvidenceProvenance("profile-dns", exactRuntimeTestOwner(AndroidTunnelSessionRef("9".repeat(64), 1)),
            AndroidRuntimeEvidenceProducerRef("rm1:" + "a".repeat(32), 1, AndroidRuntimeEvidenceProducerKind.ConnectionMonitor))
        internal fun source() = AndroidDNSCaptureSource.forOwner("rm1:" + "a".repeat(32) + ":1", "sha256:${provenance().owner.artifact.configSHA256}", NETWORK).copy(captureID = "e".repeat(32))
    }
}
