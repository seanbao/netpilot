package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertSame
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidVpnMihomoUnderlayEffectsTest {
    @Test
    fun appliesExactUnderlayBeforePublishingCommaSeparatedMihomoDns() {
        val events = mutableListOf<String>()
        val effects = AndroidVpnMihomoUnderlayEffects<String>(
            setUnderlyingNetworks = { networks ->
                events += "underlay:${networks?.joinToString(",") ?: "null"}"
                true
            },
            updateSystemDns = { servers ->
                events += "dns:$servers"
            },
        )

        assertTrue(effects.setVpnUnderlay(KEY, "wifi").isSuccess)
        assertTrue(
            effects.publishMihomoDns(KEY, listOf("192.0.2.53", "2001:db8::53")).isSuccess,
        )
        assertEquals(
            listOf(
                "underlay:wifi",
                "dns:192.0.2.53,2001:db8::53",
            ),
            events,
        )
    }

    @Test
    fun rejectedFrameworkResultAndThrownEffectsBecomeFailures() {
        val underlayThrown = IllegalArgumentException("underlay exploded")
        val dnsThrown = IllegalStateException("dns exploded")
        var mode = "reject"
        val effects = AndroidVpnMihomoUnderlayEffects<String>(
            setUnderlyingNetworks = {
                when (mode) {
                    "reject" -> false
                    else -> throw underlayThrown
                }
            },
            updateSystemDns = { throw dnsThrown },
        )

        val rejected = effects.setVpnUnderlay(KEY, "wifi")
        assertTrue(rejected.isFailure)
        assertTrue(rejected.exceptionOrNull() is IllegalStateException)
        assertTrue(
            rejected.exceptionOrNull()?.message?.contains("rejected underlay network") == true,
        )

        mode = "throw"
        assertSame(underlayThrown, effects.setVpnUnderlay(KEY, "wifi").exceptionOrNull())
        assertSame(
            dnsThrown,
            effects.publishMihomoDns(KEY, listOf("192.0.2.53")).exceptionOrNull(),
        )

        var dnsCalls = 0
        val emptyDns = AndroidVpnMihomoUnderlayEffects<String>(
            setUnderlyingNetworks = { true },
            updateSystemDns = { dnsCalls += 1 },
        ).publishMihomoDns(KEY, emptyList())
        assertTrue(emptyDns.isFailure)
        assertEquals(0, dnsCalls)
    }

    @Test
    fun clearUsesNullUnderlayThenEmptyDnsAndSucceeds() {
        val events = mutableListOf<String>()
        var resetArgument: List<String>? = listOf("sentinel")
        val effects = AndroidVpnMihomoUnderlayEffects<String>(
            setUnderlyingNetworks = { networks ->
                resetArgument = networks
                events += "underlay-reset"
                true
            },
            updateSystemDns = { servers ->
                events += "dns-clear:$servers"
            },
        )

        assertTrue(effects.clearAppliedRoute(KEY.physicalEpoch).isSuccess)
        assertNull(resetArgument)
        assertEquals(listOf("underlay-reset", "dns-clear:"), events)
    }

    @Test
    fun clearAttemptsDnsAfterFalseResetAndReturnsResetFailure() {
        val events = mutableListOf<String>()
        val effects = AndroidVpnMihomoUnderlayEffects<String>(
            setUnderlyingNetworks = { networks ->
                assertNull(networks)
                events += "underlay-reset"
                false
            },
            updateSystemDns = { servers ->
                events += "dns-clear:$servers"
            },
        )

        val result = effects.clearAppliedRoute(KEY.physicalEpoch)

        assertFalse(result.isSuccess)
        assertTrue(result.exceptionOrNull() is IllegalStateException)
        assertEquals(emptyList<Throwable>(), result.exceptionOrNull()?.suppressed?.toList())
        assertEquals(listOf("underlay-reset", "dns-clear:"), events)
    }

    @Test
    fun revokedPlatformOwnerSkipsIllegalResetButStillClearsDns() {
        val events = mutableListOf<String>()
        val effects = AndroidVpnMihomoUnderlayEffects<String>(
            setUnderlyingNetworks = {
                events += "unexpected-underlay-reset"
                false
            },
            updateSystemDns = { servers ->
                events += "dns-clear:$servers"
            },
            platformRouteReleased = { true },
        )

        assertTrue(effects.clearAppliedRoute(KEY.physicalEpoch).isSuccess)
        assertEquals(listOf("dns-clear:"), events)
    }

    @Test
    fun revokedPlatformOwnerDoesNotHideDnsCleanupFailure() {
        val dnsFailure = IllegalStateException("dns clear failed")
        var resetCalls = 0
        val effects = AndroidVpnMihomoUnderlayEffects<String>(
            setUnderlyingNetworks = {
                resetCalls += 1
                true
            },
            updateSystemDns = { throw dnsFailure },
            platformRouteReleased = { true },
        )

        assertSame(dnsFailure, effects.clearAppliedRoute(KEY.physicalEpoch).exceptionOrNull())
        assertEquals(0, resetCalls)
    }

    @Test
    fun failedOwnershipReadStillClearsDnsForTheRetiringRoute() {
        val failure = IllegalStateException("owner unavailable")
        val dns = mutableListOf<String>()
        val effects = AndroidVpnMihomoUnderlayEffects<String>(
            setUnderlyingNetworks = { error("cannot reset an unconfirmed route") },
            updateSystemDns = dns::add,
            platformRouteReleased = { epoch ->
                assertEquals(KEY.physicalEpoch, epoch)
                throw failure
            },
        )
        assertSame(failure, effects.clearAppliedRoute(KEY.physicalEpoch).exceptionOrNull())
        assertEquals(listOf(""), dns)
    }

    @Test
    fun clearPreservesSecondCleanupFailureAsSuppressedOnFirst() {
        val resetFailure = IllegalArgumentException("reset failed")
        val dnsFailure = IllegalStateException("dns clear failed")
        val events = mutableListOf<String>()
        val effects = AndroidVpnMihomoUnderlayEffects<String>(
            setUnderlyingNetworks = { networks ->
                assertNull(networks)
                events += "underlay-reset"
                throw resetFailure
            },
            updateSystemDns = { servers ->
                assertEquals("", servers)
                events += "dns-clear"
                throw dnsFailure
            },
        )

        val result = effects.clearAppliedRoute(KEY.physicalEpoch)

        assertSame(resetFailure, result.exceptionOrNull())
        assertEquals(listOf(dnsFailure), resetFailure.suppressed.toList())
        assertEquals(listOf("underlay-reset", "dns-clear"), events)
    }

    private companion object {
        val KEY = AndroidUnderlayKey(
            physicalEpoch = AndroidVpnPhysicalEpoch(
                serviceGeneration = 3,
                tunGeneration = 5,
            ),
            monitorGeneration = 7,
            networkRevision = 11,
            networkHandle = 101,
        )
    }
}
