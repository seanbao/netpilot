package app.netpilot.android

import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Test

/** Host ordered-call/source transport controls, not a real TUN or early business proof. */
class AndroidPrestackObservationContextTest {
    private val config = "mode: rule\nrules:\n  - MATCH,DIRECT\n"
    private val owner = AndroidTunnelArtifactOwner(AndroidTunnelSessionCursor(AndroidTunnelSessionRef("3".repeat(64), 1), 1, 1800000000000),
        AndroidTunnelArtifactDescriptor(AndroidTunnelArtifactContentIdentity(AndroidTunnelSessionCanonicalPolicy.configHash(config), config.toByteArray().size.toLong()),
            AndroidTunnelArtifactProvenance(testCoreStateVersion(10), false)))
    private val material = AndroidPlatformTunnelSessionMaterialization(owner.sessionCursor, owner.artifact, config, "profile", 39100)
    private fun receipt() = requireNotNull(AndroidAppliedArtifactSourceReceipt.fromCompilation(
        AndroidCoreExecutableArtifactSnapshot("profile", testCoreStateVersion(10), owner.artifact.sha256, false,
            "sha256:" + "a".repeat(64), "sha256:" + "b".repeat(64)), material))
    private fun context() = requireNotNull(AndroidPrestackObservationContext.create("profile", owner, receipt()) { "c".repeat(32) })

    @Test fun `one original receipt epoch and full network encode without current config or grants`() {
        val context = context()
        val network = AndroidRoutingNetworkContext(7, 3, AndroidRoutingNetworkTransport.WIFI, true, true, false, 2, 1,
            stableUnderlaySHA256 = "sha256:" + "e".repeat(64))
        val input = JSONObject(context.encoded(network, "d".repeat(32)))
        val source = input.getJSONObject("observation")
        assertEquals("rm1:${"c".repeat(32)}:1", source.getString("owner_epoch"))
        assertEquals("sha256:" + "a".repeat(64), source.getJSONObject("profile").getString("content_sha256"))
        assertEquals("sha256:" + "b".repeat(64), source.getString("configuration_revision"))
        assertEquals(10L, source.getJSONObject("minimum_state_version").getLong("generation"))
        assertTrue(source.getBoolean("original_apply"))
        assertTrue(source.getJSONObject("network").getBoolean("metered"))
        assertEquals(network.stableUnderlaySHA256, source.getJSONObject("network").getString("stable_underlay_sha256"))
        assertEquals("d".repeat(32), input.getString("expected_system_dns_publication_token"))
        assertFalse(source.has("grant") || source.has("permissions"))
    }

    @Test fun `prestack and later original apply preserve the same complete current network including unknown proof`() {
        val context = context()
        val initial = AndroidRoutingNetworkContext(7, 3, AndroidRoutingNetworkTransport.WIFI, true, true, false, 2, 1,
            stableUnderlaySHA256 = "sha256:" + "e".repeat(64))
        val provenance = AndroidRuntimeEvidenceProvenance("profile", owner,
            AndroidRuntimeEvidenceProducerRef(context.ownerEpoch.removeSuffix(":1"), 1,
                AndroidRuntimeEvidenceProducerKind.ConnectionMonitor))
        for (network in listOf(initial, initial.copy(stableUnderlaySHA256 = ""), initial.copy(revision = 4,
            transport = AndroidRoutingNetworkTransport.CELLULAR, metered = false, ipv6Available = true,
            dnsEpoch = 4, routeEpoch = 4, stableUnderlaySHA256 = "sha256:" + "f".repeat(64)))) {
            val prestack = JSONObject(context.encoded(network, "d".repeat(32))).getJSONObject("observation").getJSONObject("network")
            var later: JSONObject? = null
            val bridge = AndroidOrdinaryRouteObservationBridge({ encoded ->
                val input = JSONObject(encoded)
                later = input.getJSONObject("network")
                JSONObject().put("owner_epoch", input.getString("owner_epoch")).put("artifact_sha256", input.getString("artifact_sha256"))
                    .put("configuration_revision", input.getString("configuration_revision")).toString()
            }, {})
            assertTrue(bridge.bindAppliedSource(provenance, context.source, network))
            val keys = prestack.keys().asSequence().toSet()
            assertEquals(9, keys.size)
            assertEquals(network.stableUnderlaySHA256, prestack.getString("stable_underlay_sha256"))
            assertEquals(keys, requireNotNull(later).keys().asSequence().toSet())
            for (key in keys) assertEquals(prestack.get(key), requireNotNull(later).get(key))
        }
    }

    @Test fun `missing source stays unknown and mismatched source or invalid nonce fail closed`() {
        assertNull(AndroidPrestackObservationContext.create("profile", owner, null))
        assertThrows(IllegalArgumentException::class.java) { AndroidPrestackObservationContext.create("foreign", owner, receipt()) }
        assertThrows(IllegalArgumentException::class.java) { AndroidPrestackObservationContext.create("profile", owner, receipt()) { "0".repeat(32) } }
        assertThrows(IllegalArgumentException::class.java) { context().encoded(AndroidRoutingNetworkContext(7, 3,
            AndroidRoutingNetworkTransport.WIFI, false, true, false, 2, 1), "bad") }
    }

    @Test fun `same context survives coordinator and source aware engine before completed`() {
        val calls = mutableListOf<String>()
        val context = context()
        var actual: AndroidPrestackObservationContext? = null
        val handle = engine(calls) { _, source -> actual = source; calls += "source-start" }
        val coordinator = AndroidCommandServerCoordinator({}, {}, {}, { handle })
        assertSame(handle, coordinator.start(config, context))
        assertSame(context, actual)
        assertEquals(listOf("bootstrap", "prepare", "open", "attach", "load", "source-start"), calls)
        assertTrue(AndroidRuntimeMonitorRequest("profile", 39100, owner.sessionCursor.ref, owner, context.source, context.ownerEpoch).valid)
        assertFalse(AndroidRuntimeMonitorRequest("profile", 39100, owner.sessionCursor.ref, owner, context.source, "rm1:bad:1").valid)
        coordinator.stopIfCurrent(handle)
    }

    @Test fun `valid source aware failure is terminal with cleanup and never old start fallback`() {
        val calls = mutableListOf<String>()
        val failure = IllegalStateException("source/token/native failed")
        val handle = engine(calls) { _, _ -> calls += "source-failed"; throw failure }
        val coordinator = AndroidCommandServerCoordinator({}, {}, {}, { handle })
        assertSame(failure, assertThrows(IllegalStateException::class.java) { coordinator.start(config, context()) })
        assertFalse(calls.contains("old-start"))
        assertTrue(calls.contains("stop") && calls.contains("shutdown") && calls.contains("release"))
        assertFalse(coordinator.active)
    }

    @Test fun `old unknown start and retained TUN reload keep their original ports`() {
        val calls = mutableListOf<String>()
        val handle = engine(calls) { _, _ -> error("unknown source used new JNI") }
        handle.start(config)
        assertEquals(listOf("bootstrap", "prepare", "open", "attach", "load", "old-start"), calls)
        handle.reload(config)
        assertEquals(1, calls.count { it == "open" })
        assertEquals(1, calls.count { it == "old-start" })
        assertTrue(calls.contains("reload"))
        handle.close()
    }

    private fun engine(calls: MutableList<String>, sourceStart: (Int, AndroidPrestackObservationContext) -> Unit) = AndroidMihomoEngineRuntimeHandle(
        platformOwner = Any(), attachPlatform = { calls += "attach" }, detachPlatform = { calls += "detach" },
        withBootstrapPlatform = { _, _, prepare -> calls += "bootstrap"; prepare() },
        beginPreparation = { AndroidMihomoConfigPreparation({ calls += "prepare" }, { calls += "load" }, {}) },
        reloadConfig = { calls += "reload" },
        openTun = { calls += "open"; 42 }, startTun = { calls += "old-start" }, startTunWithObservation = sourceStart,
        releaseTunAfterFailedStart = { calls += "release" }, stopTun = { calls += "stop" }, shutdown = { calls += "shutdown" },
    )
}
