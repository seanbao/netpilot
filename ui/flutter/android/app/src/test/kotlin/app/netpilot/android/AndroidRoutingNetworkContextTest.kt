package app.netpilot.android

import app.netpilot.contract.v1.RuntimeNetworkTransport
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test

class AndroidRoutingNetworkContextTest {
    private val epoch = AndroidVpnPhysicalEpoch(serviceGeneration = 3, tunGeneration = 4)

    @Before
    fun reset() = AndroidRoutingNetworkContextAuthority.resetForTest()

    @After
    fun cleanup() = AndroidRoutingNetworkContextAuthority.resetForTest()

    @Test
    fun `ready underlay publishes only minimal typed network context`() {
        AndroidRoutingNetworkContextAuthority.publish(ready(revision = 5))

        val context = checkNotNull(AndroidRoutingNetworkContextAuthority.snapshot())
        assertEquals(7L, context.androidNetworkGeneration)
        assertEquals(5L, context.revision)
        assertEquals(AndroidRoutingNetworkTransport.WIFI, context.transport)
        assertTrue(context.metered)
        assertTrue(context.ipv4Available)
        assertFalse(context.ipv6Available)
        val proto = context.toProto()
        assertEquals(RuntimeNetworkTransport.RUNTIME_NETWORK_TRANSPORT_WIFI, proto.transport)
        assertEquals(5L, proto.dnsEpoch)
        assertEquals(5L, proto.routeEpoch)
    }

    @Test
    fun `stale invalidation cannot clear newer context and current invalidation does`() {
        AndroidRoutingNetworkContextAuthority.publish(ready(revision = 5))
        AndroidRoutingNetworkContextAuthority.publish(invalidated(revision = 4))
        assertEquals(5L, AndroidRoutingNetworkContextAuthority.snapshot()?.revision)

        AndroidRoutingNetworkContextAuthority.publish(invalidated(revision = 6))
        assertNull(AndroidRoutingNetworkContextAuthority.snapshot())
    }

    @Test
    fun `replacement owner supersedes old callbacks`() {
        AndroidRoutingNetworkContextAuthority.publish(ready(revision = 5))
        val replacement = ready(revision = 1, ownerGeneration = 8)
        AndroidRoutingNetworkContextAuthority.publish(replacement)
        assertEquals(8L, AndroidRoutingNetworkContextAuthority.snapshot()?.androidNetworkGeneration)

        AndroidRoutingNetworkContextAuthority.publish(invalidated(revision = 99, ownerGeneration = 7))
        assertEquals(8L, AndroidRoutingNetworkContextAuthority.snapshot()?.androidNetworkGeneration)
    }

    private fun ready(
        revision: Long,
        ownerGeneration: Long = 7,
    ): AndroidPhysicalUnderlaySourceUpdate<String> = AndroidPhysicalUnderlaySourceUpdate(
        physicalEpoch = epoch,
        update = AndroidPhysicalNetworkReady(
            ownerGeneration = ownerGeneration,
            revision = revision,
            evidence = AndroidPhysicalNetworkEvidence.BEST_MATCHING_CALLBACK,
            network = "network",
            networkHandle = 42,
            interfaceName = "wlan0",
            interfaceIndex = 1,
            expensive = true,
            constrained = false,
            dnsServers = listOf("192.0.2.53"),
            transport = AndroidRoutingNetworkTransport.WIFI,
            ipv4Available = true,
            ipv6Available = false,
        ),
    )

    private fun invalidated(
        revision: Long,
        ownerGeneration: Long = 7,
    ): AndroidPhysicalUnderlaySourceUpdate<String> = AndroidPhysicalUnderlaySourceUpdate(
        physicalEpoch = epoch,
        update = AndroidPhysicalNetworkInvalidated(
            ownerGeneration = ownerGeneration,
            revision = revision,
            evidence = AndroidPhysicalNetworkEvidence.BEST_MATCHING_CALLBACK,
            previousNetworkHandle = 42,
            candidateNetworkHandle = null,
            reason = AndroidPhysicalNetworkInvalidationReason.LOST,
        ),
    )
}
