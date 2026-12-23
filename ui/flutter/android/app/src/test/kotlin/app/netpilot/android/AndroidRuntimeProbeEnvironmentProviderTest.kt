package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidRuntimeProbeEnvironmentProviderTest {
    @Test
    fun `publishes only the exact context used by the Core plan`() {
        val planned = context(revision = 3L, transport = AndroidRoutingNetworkTransport.CELLULAR, metered = true)
        var current: AndroidRoutingNetworkContext? = planned
        val provider = AndroidRuntimeProbeEnvironmentProvider(
            currentContext = { current },
            isInteractive = { true },
            isDeviceIdle = { false },
        )

        val environment = provider.snapshot("network:opaque", planned)!!
        assertEquals("network:opaque", environment.contextID)
        assertEquals(RuntimeProbeTransport.Cellular, environment.transport)
        assertTrue(environment.metered)
        assertTrue(environment.allowsActiveProbe)

        current = context(revision = 4L, transport = AndroidRoutingNetworkTransport.WIFI, metered = false)
        assertNull(provider.snapshot("network:opaque", planned))
        assertNull(provider.snapshot("network:opaque", null))
    }

    @Test
    fun `power state is projected without changing network identity`() {
        val planned = context(revision = 5L, transport = AndroidRoutingNetworkTransport.WIFI, metered = false)
        val provider = AndroidRuntimeProbeEnvironmentProvider(
            currentContext = { planned },
            isInteractive = { false },
            isDeviceIdle = { true },
        )
        val environment = provider.snapshot("network:power", planned)!!
        assertFalse(environment.interactive)
        assertTrue(environment.deviceIdle)
        assertFalse(environment.allowsActiveProbe)
    }

    @Test
    fun `automatic comparison requires a live unmetered physical owner and foreground power state`() {
        val wifi = context(7L, AndroidRoutingNetworkTransport.WIFI, false)
        var current: AndroidRoutingNetworkContext? = wifi
        var interactive = true
        var idle = false
        var saving = false
        val gate = AndroidRuntimeProbeEnvironmentProvider({ current }, { interactive }, { idle }, { saving })
        fun allowed() = gate.backgroundHandshakeAllowed(2L, 7L)
        assertTrue(allowed())
        assertFalse(gate.backgroundHandshakeAllowed(1L, 7L))
        assertFalse(gate.backgroundHandshakeAllowed(2L, 6L))
        current = wifi.copy(transport = AndroidRoutingNetworkTransport.ETHERNET)
        assertTrue(allowed())
        current = wifi.copy(transport = AndroidRoutingNetworkTransport.CELLULAR)
        assertFalse(allowed())
        current = wifi.copy(transport = AndroidRoutingNetworkTransport.OTHER)
        assertFalse(allowed())
        current = wifi.copy(metered = true)
        assertFalse(allowed())
        current = null
        assertFalse(allowed())
        current = wifi
        idle = true
        assertFalse(allowed())
        idle = false
        saving = true
        assertFalse(allowed())
        saving = false
        interactive = false
        assertFalse(allowed())
        val switched = AndroidRuntimeProbeEnvironmentProvider({ current }, { true }, { false }, {
            current = wifi.copy(revision = 8L)
            false
        })
        assertFalse(switched.backgroundHandshakeAllowed(2L, 7L))
    }

    private fun context(
        revision: Long,
        transport: AndroidRoutingNetworkTransport,
        metered: Boolean,
    ) = AndroidRoutingNetworkContext(
        androidNetworkGeneration = 2L,
        revision = revision,
        transport = transport,
        metered = metered,
        ipv4Available = true,
        ipv6Available = false,
        dnsEpoch = revision,
        routeEpoch = revision,
    )
}
