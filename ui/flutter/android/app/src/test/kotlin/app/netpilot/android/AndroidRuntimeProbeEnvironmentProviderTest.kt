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
