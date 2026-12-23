package app.netpilot.android

import java.net.Inet4Address
import java.net.Inet6Address
import java.net.InetAddress
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertSame
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidPhysicalNetworkSourceTest {
    @Test
    fun reobservingAStuckHandleRequiresFreshMetadataAndExplicitUnblock() {
        val source = reducer()
        makeReady(source, "old", 101)
        val blocked = checkNotNull(source.onBlockedStatusChanged(101, true))
        assertNull(source.onAvailable("old", 101))
        assertNull(source.onCapabilitiesChanged(101, usable()))
        assertNull(source.onLinkPropertiesChanged(101, link(listOf("192.0.2.53"))))
        assertSame(blocked, source.snapshot())

        val waiting = checkNotNull(source.beginReobservation(requireUnblocked = true))
        assertTrue(waiting.revision > blocked.revision)
        assertNull(source.onBlockedStatusChanged(101, false)) // no fresh onAvailable
        source.onAvailable("fresh", 101)
        source.onCapabilitiesChanged(101, usable())
        source.onLinkPropertiesChanged(101, link(listOf("192.0.2.54")))
        assertInvalidated(source.snapshot(), AndroidPhysicalNetworkInvalidationReason.AWAITING_NETWORK)
        assertInvalidated(source.onBlockedStatusChanged(101, true), AndroidPhysicalNetworkInvalidationReason.BLOCKED)
        assertNull(source.onAvailable("repeated", 101))
        assertTrue(source.snapshot() is AndroidPhysicalNetworkInvalidated)
        val fresh = source.onBlockedStatusChanged(101, false) as AndroidPhysicalNetworkReady
        assertEquals("fresh", fresh.network)
        assertTrue(fresh.revision > waiting.revision)
        assertEquals(listOf("192.0.2.54"), fresh.dnsServers)
        source.stop()
        assertNull(source.beginReobservation(requireUnblocked = true))
    }

    @Test
    fun reobservationOnOlderReleasesStillRequiresBothPropertiesButNoUnsupportedCallback() {
        val source = reducer(AndroidPhysicalNetworkEvidence.ACTIVE_REQUEST_CALLBACK)
        val before = makeReady(source, "old", 101)
        source.beginReobservation(requireUnblocked = false)
        source.onAvailable("fresh", 101)
        val partial = source.onLinkPropertiesChanged(101, link(listOf("192.0.2.54")))
        assertInvalidated(partial, AndroidPhysicalNetworkInvalidationReason.AWAITING_CAPABILITIES)
        val ready = source.onCapabilitiesChanged(101, usable()) as AndroidPhysicalNetworkReady
        assertTrue(ready.revision > before.revision)
        assertEquals("fresh", ready.network)
    }

    @Test
    fun failedRegistrationRetainsTheOriginalAndRetiredCallbacksNeverRegainOwnership() {
        val first = Any()
        val rejected = Any()
        val current = Any()
        val released = mutableListOf<Any>()
        var cleanupBlocked = true
        val callbacks = AndroidPhysicalCallbackLease(first) {
            if (it === first && cleanupBlocked) error("binder failed")
            released += it
        }
        assertFalse(callbacks.replace(rejected) { error("cannot register") })
        assertSame(first, callbacks.current)
        assertEquals(listOf(rejected), released)
        assertTrue(callbacks.replace(current) { assertSame(first, callbacks.current) })
        assertSame(current, callbacks.current)
        assertFalse(callbacks.replace(Any()) { throw AssertionError("must not leak another callback") })
        assertSame(current, callbacks.current)
        cleanupBlocked = false
        callbacks.close()
        assertEquals(listOf(rejected, current, first), released)
    }

    @Test
    fun reducerPublishesActualRenumberingAndCoalescesIpv6PrivacyRotation() {
        val source = reducer()
        source.onAvailable("wifi", 101)
        source.onCapabilitiesChanged(101, usable())
        fun publish(v4: String, vararg v6: String): AndroidPhysicalNetworkUpdate<String>? {
            val ipv4 = requireNotNull(routingAddressIdentity(InetAddress.getByName(v4), 24))
            val prefixes = v6.map { requireNotNull(routingAddressIdentity(InetAddress.getByName(it), 64)) }
            return source.onLinkPropertiesChanged(101, link(listOf("192.0.2.53")).copy(
                ipv6Available = true, routingAddresses = prefixes.toSet() + ipv4,
            ))
        }
        val initial = publish("192.0.2.1", "2001:db8::1") as AndroidPhysicalNetworkReady
        assertNull(publish("192.0.2.1", "2001:db8::1", "2001:db8::a"))
        assertNull(publish("192.0.2.1", "2001:db8::b", "2001:db8::1"))
        val v4 = publish("192.0.2.2", "2001:db8::1") as AndroidPhysicalNetworkReady
        val v6 = publish("192.0.2.2", "2001:db8:1::1") as AndroidPhysicalNetworkReady
        assertTrue(v4.revision > initial.revision && v6.revision > v4.revision)
        assertEquals(initial.networkHandle, v6.networkHandle)
        assertFalse(v4.routingAddresses.containsAll(initial.routingAddresses))
        assertFalse(v6.routingAddresses.containsAll(v4.routingAddresses))
    }

    @Test
    fun onlyUsableUnicastAddressesMakeAPhysicalNetworkReady() {
        val reducer = reducer()
        reducer.onAvailable("wifi", 101L)
        reducer.onCapabilitiesChanged(101L, usable())
        fun publish(vararg literals: String): AndroidPhysicalNetworkUpdate<String>? {
            val addresses = literals.map(InetAddress::getByName)
            return reducer.onLinkPropertiesChanged(101L, link(dnsServers = listOf("fe80::53%wlan0")).copy(
                ipv4Available = addresses.hasUsableLinkAddress<Inet4Address>(),
                ipv6Available = addresses.hasUsableLinkAddress<Inet6Address>(),
            ))
        }
        assertInvalidated(publish("fe80::1"), AndroidPhysicalNetworkInvalidationReason.LINK_ADDRESSES_MISSING)
        val ipv4 = publish("192.0.2.1", "fe80::1") as AndroidPhysicalNetworkReady
        assertTrue(ipv4.ipv4Available)
        assertFalse(ipv4.ipv6Available)
        val ipv6 = publish("fe80::1", "2001:db8::1") as AndroidPhysicalNetworkReady
        assertFalse(ipv6.ipv4Available)
        assertTrue(ipv6.ipv6Available)
        assertEquals(listOf("fe80::53%wlan0"), ipv6.dnsServers)
        for (address in listOf("0.0.0.0", "::", "127.0.0.1", "::1", "169.254.1.2", "224.0.0.1", "ff02::1")) {
            assertFalse(address, isUsableUnicastLinkAddress(InetAddress.getByName(address)))
        }
    }

    @Test
    fun apiPlannerUsesBestMatchingOnlyOnApi31AndDedicatedHandlerFromApi26() {
        assertEquals(
            AndroidPhysicalNetworkRegistrationMode.API_24_25_ACTIVE_REQUEST,
            AndroidPhysicalNetworkRegistrationPlanner.mode(24),
        )
        assertEquals(
            AndroidPhysicalNetworkRegistrationMode.API_24_25_ACTIVE_REQUEST,
            AndroidPhysicalNetworkRegistrationPlanner.mode(25),
        )
        assertEquals(
            AndroidPhysicalNetworkRegistrationMode.API_26_30_ACTIVE_REQUEST_WITH_HANDLER,
            AndroidPhysicalNetworkRegistrationPlanner.mode(26),
        )
        assertEquals(
            AndroidPhysicalNetworkRegistrationMode.API_26_30_ACTIVE_REQUEST_WITH_HANDLER,
            AndroidPhysicalNetworkRegistrationPlanner.mode(30),
        )
        assertEquals(
            AndroidPhysicalNetworkRegistrationMode.API_31_PLUS_BEST_MATCHING_WITH_HANDLER,
            AndroidPhysicalNetworkRegistrationPlanner.mode(31),
        )
        assertEquals(
            AndroidPhysicalNetworkRegistrationMode.API_31_PLUS_BEST_MATCHING_WITH_HANDLER,
            AndroidPhysicalNetworkRegistrationPlanner.mode(35),
        )
        assertFalse(
            AndroidPhysicalNetworkRegistrationMode.API_24_25_ACTIVE_REQUEST
                .frameworkCallbackUsesDedicatedHandler,
        )
        assertTrue(
            AndroidPhysicalNetworkRegistrationMode.API_26_30_ACTIVE_REQUEST_WITH_HANDLER
                .frameworkCallbackUsesDedicatedHandler,
        )
        assertTrue(
            AndroidPhysicalNetworkRegistrationMode.API_31_PLUS_BEST_MATCHING_WITH_HANDLER
                .frameworkCallbackUsesDedicatedHandler,
        )

        val failure = runCatching {
            AndroidPhysicalNetworkRegistrationPlanner.mode(23)
        }.exceptionOrNull()
        assertTrue(failure is IllegalArgumentException)
    }

    @Test
    fun sameHandleCapabilitiesAndLinkPropertiesProduceNormalizedReadySnapshot() {
        val reducer = reducer()

        val available = reducer.onAvailable("wifi", 101L)
        assertInvalidated(
            available,
            AndroidPhysicalNetworkInvalidationReason.AWAITING_CAPABILITIES,
        )
        val capabilities = reducer.onCapabilitiesChanged(101L, usable())
        assertInvalidated(
            capabilities,
            AndroidPhysicalNetworkInvalidationReason.AWAITING_LINK_PROPERTIES,
        )
        val update = reducer.onLinkPropertiesChanged(
            101L,
            link(dnsServers = listOf(" 192.0.2.53 ", "", "192.0.2.53", "2001:db8::53")),
        )

        assertTrue(update is AndroidPhysicalNetworkReady)
        val ready = update as AndroidPhysicalNetworkReady
        assertEquals(7L, ready.ownerGeneration)
        assertEquals("wifi", ready.network)
        assertEquals(101L, ready.networkHandle)
        assertEquals("wlan0", ready.interfaceName)
        assertEquals(11, ready.interfaceIndex)
        assertFalse(ready.expensive)
        assertFalse(ready.constrained)
        assertEquals(listOf("192.0.2.53", "2001:db8::53"), ready.dnsServers)
        assertEquals(AndroidPhysicalNetworkEvidence.BEST_MATCHING_CALLBACK, ready.evidence)
        assertSame(ready, reducer.snapshot())
    }

    @Test
    fun metadataFromDifferentHandleCannotBeCombined() {
        val reducer = reducer()
        reducer.onAvailable("wifi", 101L)
        reducer.onCapabilitiesChanged(101L, usable())

        assertNull(
            reducer.onLinkPropertiesChanged(
                202L,
                link(dnsServers = listOf("2001:db8::53")),
            ),
        )
        assertInvalidated(
            reducer.snapshot(),
            AndroidPhysicalNetworkInvalidationReason.AWAITING_LINK_PROPERTIES,
        )

        val ready = reducer.onLinkPropertiesChanged(
            101L,
            link(dnsServers = listOf("192.0.2.53")),
        )
        assertTrue(ready is AndroidPhysicalNetworkReady)
        assertEquals(101L, (ready as AndroidPhysicalNetworkReady).networkHandle)
    }

    @Test
    fun newBestNetworkImmediatelyInvalidatesOldReadyNetwork() {
        val reducer = reducer()
        val wifiReady = makeReady(reducer, "wifi", 101L)

        val replacement = reducer.onAvailable("cellular", 202L)

        assertTrue(replacement is AndroidPhysicalNetworkInvalidated)
        replacement as AndroidPhysicalNetworkInvalidated
        assertEquals(
            AndroidPhysicalNetworkInvalidationReason.REPLACED_AWAITING_METADATA,
            replacement.reason,
        )
        assertEquals(101L, replacement.previousNetworkHandle)
        assertEquals(202L, replacement.candidateNetworkHandle)
        assertTrue(replacement.revision > wifiReady.revision)
        assertSame(replacement, reducer.snapshot())
    }

    @Test
    fun duplicateAvailableForSameHandlePreservesExistingReadyRouteAndRevision() {
        val reducer = reducer()
        val ready = makeReady(reducer, "wifi", 101L)

        assertNull(reducer.onAvailable("duplicate-network-object", 101L))

        assertSame(ready, reducer.snapshot())
        assertEquals("wifi", (reducer.snapshot() as AndroidPhysicalNetworkReady).network)
    }

    @Test
    fun byteIdenticalMetadataAndBlockedCallbacksDoNotMintRevisionOrRepublish() {
        val reducer = reducer()
        val ready = makeReady(reducer, "wifi", 101L)

        assertNull(reducer.onCapabilitiesChanged(101L, usable()))
        assertNull(
            reducer.onLinkPropertiesChanged(
                101L,
                link(listOf("192.0.2.53")),
            ),
        )
        assertNull(reducer.onBlockedStatusChanged(101L, false))

        assertSame(ready, reducer.snapshot())
        assertEquals(ready.revision, reducer.snapshot().revision)
    }

    @Test
    fun staleLostDoesNotInvalidateNewNetworkButCurrentLostDoes() {
        val reducer = reducer()
        makeReady(reducer, "wifi", 101L)
        val cellularReady = makeReady(reducer, "cellular", 202L)

        assertNull(reducer.onLost(101L))
        assertSame(cellularReady, reducer.snapshot())

        val lost = reducer.onLost(202L)
        assertTrue(lost is AndroidPhysicalNetworkInvalidated)
        lost as AndroidPhysicalNetworkInvalidated
        assertEquals(AndroidPhysicalNetworkInvalidationReason.LOST, lost.reason)
        assertEquals(202L, lost.previousNetworkHandle)
        assertNull(lost.candidateNetworkHandle)
        assertTrue(lost.revision > cellularReady.revision)
    }

    @Test
    fun unvalidatedAndSuspendedCapabilitiesInvalidateUntilCapabilitiesRecover() {
        val reducer = reducer()
        reducer.onAvailable("wifi", 101L)
        reducer.onLinkPropertiesChanged(101L, link(listOf("192.0.2.53")))

        val unvalidated = reducer.onCapabilitiesChanged(
            101L,
            usable(validated = false),
        )
        assertInvalidated(
            unvalidated,
            AndroidPhysicalNetworkInvalidationReason.UNVALIDATED,
        )

        val suspended = reducer.onCapabilitiesChanged(
            101L,
            usable(notSuspended = false),
        )
        assertInvalidated(
            suspended,
            AndroidPhysicalNetworkInvalidationReason.SUSPENDED,
        )

        val recovered = reducer.onCapabilitiesChanged(101L, usable())
        assertTrue(recovered is AndroidPhysicalNetworkReady)
        assertEquals(listOf("192.0.2.53"), (recovered as AndroidPhysicalNetworkReady).dnsServers)
        assertTrue(recovered.revision > (suspended as AndroidPhysicalNetworkInvalidated).revision)
    }

    @Test
    fun emptyDnsInvalidatesAndLaterLinkPropertiesRestoreReadinessAtNewRevision() {
        val reducer = reducer(
            evidence = AndroidPhysicalNetworkEvidence.ACTIVE_REQUEST_CALLBACK,
        )
        reducer.onAvailable("wifi", 101L)
        reducer.onCapabilitiesChanged(101L, usable())

        val missingDns = reducer.onLinkPropertiesChanged(101L, link(emptyList()))
        assertInvalidated(
            missingDns,
            AndroidPhysicalNetworkInvalidationReason.DNS_MISSING,
        )

        val recovered = reducer.onLinkPropertiesChanged(
            101L,
            link(listOf("192.0.2.53")),
        )
        assertTrue(recovered is AndroidPhysicalNetworkReady)
        recovered as AndroidPhysicalNetworkReady
        assertEquals(AndroidPhysicalNetworkEvidence.ACTIVE_REQUEST_CALLBACK, recovered.evidence)
        assertTrue(
            recovered.revision >
                (missingDns as AndroidPhysicalNetworkInvalidated).revision,
        )
    }

    @Test
    fun stopInvalidatesCurrentRouteAndRejectsEveryLateCallback() {
        val reducer = reducer()
        val ready = makeReady(reducer, "wifi", 101L)

        val stopped = reducer.stop()

        assertTrue(stopped is AndroidPhysicalNetworkInvalidated)
        stopped as AndroidPhysicalNetworkInvalidated
        assertEquals(AndroidPhysicalNetworkInvalidationReason.STOPPED, stopped.reason)
        assertTrue(stopped.revision > ready.revision)
        assertNull(reducer.onAvailable("cellular", 202L))
        assertNull(reducer.onCapabilitiesChanged(101L, usable()))
        assertNull(reducer.onLinkPropertiesChanged(101L, link(listOf("192.0.2.54"))))
        assertNull(reducer.onLost(101L))
        assertSame(stopped, reducer.snapshot())
    }

    @Test
    fun stableProofRequiresCompleteFreshCurrentUnderlayAndNeverAProcessCounter() {
        val reducer = reducer()
        reducer.onAvailable("wifi", 101)
        reducer.onCapabilitiesChanged(101, usable())
        val proof = "sha256:" + "a".repeat(64)
        val ready = reducer.onLinkPropertiesChanged(
            101, link(listOf("192.0.2.53")).copy(stableUnderlaySHA256 = proof),
        ) as AndroidPhysicalNetworkReady
        assertTrue(ready.stableUnderlaySHA256.startsWith("sha256:"))
        assertFalse(ready.stableUnderlaySHA256 == proof)

        val sameNetworkNewProcess = AndroidPhysicalNetworkReducer<String>(
            ownerGeneration = 1,
            callbackEvidence = AndroidPhysicalNetworkEvidence.BEST_MATCHING_CALLBACK,
        )
        sameNetworkNewProcess.onAvailable("wifi", 101)
        sameNetworkNewProcess.onCapabilitiesChanged(101, usable())
        val restarted = sameNetworkNewProcess.onLinkPropertiesChanged(
            101, link(listOf("192.0.2.53")).copy(stableUnderlaySHA256 = proof),
        ) as AndroidPhysicalNetworkReady
        assertEquals(ready.stableUnderlaySHA256, restarted.stableUnderlaySHA256)

        val changed = reducer.onCapabilitiesChanged(101, usable(notCongested = false)) as AndroidPhysicalNetworkReady
        assertFalse(ready.stableUnderlaySHA256 == changed.stableUnderlaySHA256)
        reducer.onAvailable("replacement", 102)
        assertNull(reducer.onLinkPropertiesChanged(101, link(listOf("192.0.2.53")).copy(stableUnderlaySHA256 = proof)))
        assertTrue(reducer.snapshot() is AndroidPhysicalNetworkInvalidated)
    }

    @Test
    fun normalConnectionWithUnknownStableProofRemainsReadyButCannotSupplyReuseProof() {
        val ready = makeReady(reducer(), "wifi", 101)
        assertEquals("", ready.stableUnderlaySHA256)
    }

    private fun reducer(
        evidence: AndroidPhysicalNetworkEvidence =
            AndroidPhysicalNetworkEvidence.BEST_MATCHING_CALLBACK,
    ) = AndroidPhysicalNetworkReducer<String>(
        ownerGeneration = 7L,
        callbackEvidence = evidence,
    )

    private fun makeReady(
        reducer: AndroidPhysicalNetworkReducer<String>,
        network: String,
        handle: Long,
    ): AndroidPhysicalNetworkReady<String> {
        reducer.onAvailable(network, handle)
        reducer.onCapabilitiesChanged(handle, usable())
        val update = reducer.onLinkPropertiesChanged(
            handle,
            link(listOf(if (handle == 101L) "192.0.2.53" else "2001:db8::53")),
        )
        assertTrue(update is AndroidPhysicalNetworkReady)
        @Suppress("UNCHECKED_CAST")
        return update as AndroidPhysicalNetworkReady<String>
    }

    private fun assertInvalidated(
        update: AndroidPhysicalNetworkUpdate<String>?,
        reason: AndroidPhysicalNetworkInvalidationReason,
    ) {
        assertTrue(update is AndroidPhysicalNetworkInvalidated)
        assertEquals(reason, (update as AndroidPhysicalNetworkInvalidated).reason)
    }

    private fun usable(
        hasInternet: Boolean = true,
        isVpn: Boolean = false,
        validated: Boolean = true,
        notSuspended: Boolean? = true,
        notMetered: Boolean = true,
        notCongested: Boolean? = true,
    ) = AndroidPhysicalNetworkCapabilities(
        hasInternet = hasInternet,
        isVpn = isVpn,
        validated = validated,
        notSuspended = notSuspended,
        notMetered = notMetered,
        notCongested = notCongested,
    )

    private fun link(
        dnsServers: List<String>,
    ) = AndroidPhysicalNetworkLinkProperties(
        interfaceName = "wlan0",
        interfaceIndex = 11,
        dnsServers = dnsServers,
    )
}
