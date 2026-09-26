package app.netpilot.android

import app.netpilot.contract.v1.RuntimeNetworkTransport
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Assert.assertThrows
import org.junit.Before
import org.junit.Test

class AndroidRoutingNetworkContextTest {
    private val epoch = AndroidVpnPhysicalEpoch(serviceGeneration = 3, tunGeneration = 4)

    @Before
    fun reset() = AndroidRoutingNetworkContextAuthority.resetForTest()

    @After
    fun cleanup() = AndroidRoutingNetworkContextAuthority.resetForTest()

    @Test
    fun `retired context notifies once and late callbacks or stops cannot affect the successor`() {
        val authority = AndroidRoutingNetworkContextAuthority
        val generations = mutableListOf<Long?>()
        authority.subscribe { generations += authority.snapshot()?.androidNetworkGeneration }.use {
            authority.publish(ready(1))
            authority.retire(epoch, 7)
            authority.retire(epoch, 7)
            authority.publish(ready(99))
            authority.publish(ready(1, ownerGeneration = 8))
            authority.retire(epoch, 7)
            assertEquals(listOf(7L, null, 8L), generations)
        }
    }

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

    @Test
    fun `bounded subscription reads latest context outside lock and detaches on close`() {
        val revisions = mutableListOf<Long?>()
        val subscription = AndroidRoutingNetworkContextAuthority.subscribe {
            // A callback may safely re-enter the authority; it receives no stale owner DTO.
            revisions += AndroidRoutingNetworkContextAuthority.snapshot()?.revision
        }
        AndroidRoutingNetworkContextAuthority.publish(ready(revision = 5))
        AndroidRoutingNetworkContextAuthority.publish(invalidated(revision = 4))
        AndroidRoutingNetworkContextAuthority.publish(invalidated(revision = 6))
        assertEquals(listOf(5L, null), revisions)
        subscription.close()
        subscription.close()
        AndroidRoutingNetworkContextAuthority.publish(ready(revision = 7))
        assertEquals(listOf(5L, null), revisions)
    }

    @Test
    fun `subscription bound fails closed and a detached slot is reusable`() {
        val subscriptions = List(AndroidRoutingNetworkContextAuthority.MAX_SUBSCRIPTIONS) {
            AndroidRoutingNetworkContextAuthority.subscribe {}
        }
        assertThrows(IllegalStateException::class.java) {
            AndroidRoutingNetworkContextAuthority.subscribe { error("must not admit ninth listener") }
        }
        subscriptions.first().close()
        AndroidRoutingNetworkContextAuthority.subscribe {}.close()
        subscriptions.forEach(AutoCloseable::close)
    }

    @Test
    fun `fresh proof is projected and an older owner cannot restore a prior proof`() {
        val proof = "sha256:" + "a".repeat(64)
        AndroidRoutingNetworkContextAuthority.publish(ready(5, stableUnderlaySHA256 = proof))
        assertEquals(proof, AndroidRoutingNetworkContextAuthority.snapshot()?.toProto()?.stableUnderlaySha256)
        AndroidRoutingNetworkContextAuthority.publish(ready(1, ownerGeneration = 8))
        assertEquals("", AndroidRoutingNetworkContextAuthority.snapshot()?.stableUnderlaySHA256)
        AndroidRoutingNetworkContextAuthority.publish(ready(99, stableUnderlaySHA256 = proof))
        assertEquals("", AndroidRoutingNetworkContextAuthority.snapshot()?.stableUnderlaySHA256)
    }

    private fun ready(
        revision: Long,
        ownerGeneration: Long = 7,
        stableUnderlaySHA256: String = "",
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
            stableUnderlaySHA256 = stableUnderlaySHA256,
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
