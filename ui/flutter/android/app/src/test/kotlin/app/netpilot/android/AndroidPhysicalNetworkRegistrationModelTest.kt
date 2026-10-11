package app.netpilot.android

import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import kotlin.concurrent.thread
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertSame
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidPhysicalNetworkRegistrationModelTest {
    @Test
    fun authoritativeRequestRequiresInternetAndNotVpnButNeverRequestsValidated() {
        val spec = AndroidPhysicalNetworkRequestContract.AUTHORITATIVE

        assertTrue(spec.requireInternet)
        assertTrue(spec.requireNotVpn)
        assertFalse(spec.requireValidated)
    }

    @Test
    fun everyApiModeReducesOnDedicatedThreadButOnlyApi26PlusRegistersHandler() {
        val api24 = AndroidPhysicalNetworkRegistrationPlanner.mode(24)
        val api26 = AndroidPhysicalNetworkRegistrationPlanner.mode(26)
        val api31 = AndroidPhysicalNetworkRegistrationPlanner.mode(31)

        assertTrue(api24.reducerUsesDedicatedHandler)
        assertTrue(api26.reducerUsesDedicatedHandler)
        assertTrue(api31.reducerUsesDedicatedHandler)
        assertFalse(api24.frameworkCallbackUsesDedicatedHandler)
        assertTrue(api26.frameworkCallbackUsesDedicatedHandler)
        assertTrue(api31.frameworkCallbackUsesDedicatedHandler)
        assertEquals(
            AndroidPhysicalNetworkEvidence.ACTIVE_REQUEST_CALLBACK,
            api24.callbackEvidence,
        )
        assertEquals(
            AndroidPhysicalNetworkEvidence.ACTIVE_REQUEST_CALLBACK,
            api26.callbackEvidence,
        )
        assertEquals(
            AndroidPhysicalNetworkEvidence.BEST_MATCHING_CALLBACK,
            api31.callbackEvidence,
        )
    }

    @Test
    fun dispatcherMapsBlockedUnavailableAndRegistrationFailureToTypedInvalidations() {
        val published = mutableListOf<AndroidPhysicalNetworkUpdate<String>>()
        val reducer = AndroidPhysicalNetworkReducer<String>(
            ownerGeneration = 9L,
            callbackEvidence = AndroidPhysicalNetworkEvidence.BEST_MATCHING_CALLBACK,
        )
        val dispatcher = AndroidPhysicalNetworkCallbackDispatcher(reducer, published::add)

        assertTrue(dispatcher.publishInitial())
        assertTrue(dispatcher.accept(AndroidPhysicalNetworkAvailable("wifi", 101L)))
        assertTrue(
            dispatcher.accept(
                AndroidPhysicalNetworkCapabilitiesChanged(101L, usable()),
            ),
        )
        assertTrue(
            dispatcher.accept(
                AndroidPhysicalNetworkLinkPropertiesChanged(
                    101L,
                    AndroidPhysicalNetworkLinkProperties(
                        interfaceName = "wlan0",
                        interfaceIndex = -1,
                        dnsServers = listOf("192.0.2.53"),
                    ),
                ),
            ),
        )
        assertTrue(published.last() is AndroidPhysicalNetworkReady)
        val countAtReady = published.size
        val readyRevision = published.last().revision
        assertFalse(dispatcher.accept(AndroidPhysicalNetworkAvailable("duplicate", 101L)))
        assertFalse(
            dispatcher.accept(
                AndroidPhysicalNetworkCapabilitiesChanged(101L, usable()),
            ),
        )
        assertFalse(
            dispatcher.accept(
                AndroidPhysicalNetworkLinkPropertiesChanged(
                    101L,
                    AndroidPhysicalNetworkLinkProperties(
                        interfaceName = "wlan0",
                        interfaceIndex = -1,
                        dnsServers = listOf("192.0.2.53"),
                    ),
                ),
            ),
        )
        assertFalse(
            dispatcher.accept(AndroidPhysicalNetworkBlockedStatusChanged(101L, false)),
        )
        assertEquals(countAtReady, published.size)
        assertEquals(readyRevision, published.last().revision)

        assertTrue(
            dispatcher.accept(AndroidPhysicalNetworkBlockedStatusChanged(101L, true)),
        )
        assertEquals(
            AndroidPhysicalNetworkInvalidationReason.BLOCKED,
            (published.last() as AndroidPhysicalNetworkInvalidated).reason,
        )
        assertTrue(
            dispatcher.accept(AndroidPhysicalNetworkBlockedStatusChanged(101L, false)),
        )
        assertTrue(published.last() is AndroidPhysicalNetworkReady)

        assertTrue(dispatcher.accept(AndroidPhysicalNetworkUnavailable))
        assertEquals(
            AndroidPhysicalNetworkInvalidationReason.CALLBACK_UNAVAILABLE,
            (published.last() as AndroidPhysicalNetworkInvalidated).reason,
        )

        assertTrue(dispatcher.registrationFailed())
        assertEquals(
            AndroidPhysicalNetworkInvalidationReason.REGISTRATION_FAILED,
            (published.last() as AndroidPhysicalNetworkInvalidated).reason,
        )
        val countAfterFailure = published.size
        assertFalse(dispatcher.accept(AndroidPhysicalNetworkAvailable("cellular", 202L)))
        assertEquals(countAfterFailure, published.size)
    }

    @Test
    fun stopPublishesOnceAndFencesLateLostAndUnavailableCallbacks() {
        val published = mutableListOf<AndroidPhysicalNetworkUpdate<String>>()
        val reducer = AndroidPhysicalNetworkReducer<String>(
            ownerGeneration = 11L,
            callbackEvidence = AndroidPhysicalNetworkEvidence.ACTIVE_REQUEST_CALLBACK,
        )
        val dispatcher = AndroidPhysicalNetworkCallbackDispatcher(reducer, published::add)
        dispatcher.accept(AndroidPhysicalNetworkAvailable("wifi", 101L))

        assertTrue(dispatcher.stop())
        assertEquals(
            AndroidPhysicalNetworkInvalidationReason.STOPPED,
            (published.last() as AndroidPhysicalNetworkInvalidated).reason,
        )
        val countAtStop = published.size
        assertFalse(dispatcher.stop())
        assertFalse(dispatcher.accept(AndroidPhysicalNetworkLost(101L)))
        assertFalse(dispatcher.accept(AndroidPhysicalNetworkUnavailable))
        assertEquals(countAtStop, published.size)
    }

    @Test
    fun lossOfAllLinkAddressesIsDistinctFromLosingOneAddressFamily() {
        val reducer = AndroidPhysicalNetworkReducer<String>(
            ownerGeneration = 12L,
            callbackEvidence = AndroidPhysicalNetworkEvidence.BEST_MATCHING_CALLBACK,
        )
        val dualStack = AndroidPhysicalNetworkLinkProperties(
            interfaceName = "wlan0",
            interfaceIndex = -1,
            dnsServers = listOf("192.0.2.53"),
            ipv6Available = true,
        )
        reducer.onAvailable("wifi", 101L)
        reducer.onCapabilitiesChanged(101L, usable())
        assertTrue(reducer.onLinkPropertiesChanged(101L, dualStack) is AndroidPhysicalNetworkReady)
        assertTrue(reducer.onLinkPropertiesChanged(101L, dualStack.copy(ipv4Available = false)) is AndroidPhysicalNetworkReady)

        val offline = reducer.onLinkPropertiesChanged(101L, dualStack.copy(ipv4Available = false, ipv6Available = false))
        assertEquals(AndroidPhysicalNetworkInvalidationReason.LINK_ADDRESSES_MISSING, (offline as AndroidPhysicalNetworkInvalidated).reason)
        assertTrue(reducer.onLinkPropertiesChanged(101L, dualStack) is AndroidPhysicalNetworkReady)
    }

    @Test
    fun listenerRunsOutsideReducerStateLock() {
        val reducer = AndroidPhysicalNetworkReducer<String>(
            ownerGeneration = 13L,
            callbackEvidence = AndroidPhysicalNetworkEvidence.BEST_MATCHING_CALLBACK,
        )
        val reducerMutationFinished = CountDownLatch(1)
        var observed: AndroidPhysicalNetworkUpdate<String>? = null
        val dispatcher = AndroidPhysicalNetworkCallbackDispatcher(reducer) { update ->
            observed = update
            thread(name = "physical-reducer-lock-probe") {
                reducer.onUnavailable()
                reducerMutationFinished.countDown()
            }
            assertTrue(
                "external listener retained the reducer state lock",
                reducerMutationFinished.await(1, TimeUnit.SECONDS),
            )
        }

        assertTrue(dispatcher.publishInitial())
        assertTrue(observed is AndroidPhysicalNetworkInvalidated)
    }

    @Test
    fun concurrentDispatcherCallsNeverOverlapExternalPublication() {
        val reducer = AndroidPhysicalNetworkReducer<String>(
            ownerGeneration = 15L,
            callbackEvidence = AndroidPhysicalNetworkEvidence.BEST_MATCHING_CALLBACK,
        )
        val activePublications = AtomicInteger()
        val maximumConcurrentPublications = AtomicInteger()
        val start = CountDownLatch(1)
        val completed = CountDownLatch(4)
        val dispatcher = AndroidPhysicalNetworkCallbackDispatcher(reducer) {
            val active = activePublications.incrementAndGet()
            maximumConcurrentPublications.updateAndGet { current -> maxOf(current, active) }
            try {
                Thread.sleep(10L)
            } finally {
                activePublications.decrementAndGet()
            }
        }
        val callers = List(4) { index ->
            thread(name = "physical-dispatch-$index") {
                start.await()
                dispatcher.publishInitial()
                completed.countDown()
            }
        }

        start.countDown()
        assertTrue(completed.await(2, TimeUnit.SECONDS))
        callers.forEach(Thread::join)
        assertEquals(1, maximumConcurrentPublications.get())
    }

    @Test
    fun registrationFailureCleanupPreservesOriginalAndSuppressesEveryCleanupFailure() {
        val original = IllegalStateException("register failed")
        val unregisterFailure = IllegalArgumentException("unregister failed")
        val threadFailure = IllegalStateException("thread failed")
        val actions = mutableListOf<String>()

        val thrown = runCatching {
            AndroidPhysicalNetworkRegistrationFailureCleanup.rethrow(
                original = original,
                cleanupActions = listOf(
                    {
                        actions += "typed-failure"
                    },
                    {
                        actions += "unregister"
                        throw unregisterFailure
                    },
                    {
                        actions += "stop-thread"
                        throw threadFailure
                    },
                    {
                        actions += "clear-state"
                    },
                ),
            )
        }.exceptionOrNull()

        assertSame(original, thrown)
        assertEquals(
            listOf("typed-failure", "unregister", "stop-thread", "clear-state"),
            actions,
        )
        assertEquals(listOf(unregisterFailure, threadFailure), original.suppressed.toList())
    }

    private fun usable() = AndroidPhysicalNetworkCapabilities(
        hasInternet = true,
        isVpn = false,
        validated = true,
        notSuspended = true,
        notMetered = true,
        notCongested = true,
    )
}
