package app.netpilot.android

import java.util.concurrent.ConcurrentLinkedQueue
import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertSame
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidVpnServiceInstanceCompositionHandleTest {
    @Test
    fun `owner lease must publish before capability and cannot rotate`() {
        val handle = handle()
        val binding = Binding("one")

        assertThrows(IllegalStateException::class.java) {
            handle.bindCapability(binding) { lease -> Capability(binding, lease) }
        }
        handle.installOwnerLease(Lease(1))
        handle.installOwnerLease(Lease(1))

        assertThrows(IllegalStateException::class.java) {
            handle.installOwnerLease(Lease(2))
        }
        assertEquals(Lease(1), handle.requireOwnerLease())
        assertNull(handle.capabilityOrNull())
    }

    @Test
    fun `factory failure publishes nothing and remains retryable`() {
        val handle = handle()
        val binding = Binding("one")
        val expected = IllegalStateException("injected binding failure")
        handle.installOwnerLease(Lease(1))

        val thrown = assertThrows(IllegalStateException::class.java) {
            handle.bindCapability(binding) { throw expected }
        }

        assertSame(expected, thrown)
        assertFalse(handle.hasCapability())
        val capability = handle.bindCapability(binding) { lease -> Capability(binding, lease) }
        assertSame(capability, handle.requireCapability())
    }

    @Test
    fun `mismatched candidate is disposed before it can become observable`() {
        val disposed = mutableListOf<Capability>()
        val handle = handle(disposed::add)
        val expectedBinding = Binding("expected")
        val wrongBinding = Binding("wrong")
        handle.installOwnerLease(Lease(3))

        assertThrows(IllegalStateException::class.java) {
            handle.bindCapability(expectedBinding) { lease ->
                Capability(wrongBinding, lease)
            }
        }

        assertEquals(1, disposed.size)
        assertSame(wrongBinding, disposed.single().binding)
        assertNull(handle.capabilityOrNull())
    }

    @Test
    fun `validator failure disposes candidate and suppresses disposal failure`() {
        val validationFailure = IllegalArgumentException("validator failed")
        val disposalFailure = IllegalStateException("disposal failed")
        lateinit var candidate: Capability
        val handle = AndroidVpnServiceInstanceCompositionHandle<Binding, Lease, Capability>(
            isExactBinding = { _, _, _ -> throw validationFailure },
            disposeRejectedCapability = { disposed ->
                assertSame(candidate, disposed)
                throw disposalFailure
            },
        )
        val binding = Binding("one")
        handle.installOwnerLease(Lease(8))

        val thrown = assertThrows(IllegalArgumentException::class.java) {
            handle.bindCapability(binding) { lease ->
                Capability(binding, lease).also { candidate = it }
            }
        }

        assertSame(validationFailure, thrown)
        assertEquals(listOf(disposalFailure), thrown.suppressed.toList())
        assertNull(handle.capabilityOrNull())
    }

    @Test
    fun `same exact binding reuses capability while another binding is rejected`() {
        val handle = handle()
        val firstBinding = Binding("first")
        val otherBinding = Binding("other")
        val factoryCalls = AtomicInteger()
        handle.installOwnerLease(Lease(4))
        val first = handle.bindCapability(firstBinding) { lease ->
            factoryCalls.incrementAndGet()
            Capability(firstBinding, lease)
        }

        val reused = handle.bindCapability(firstBinding) { lease ->
            factoryCalls.incrementAndGet()
            Capability(firstBinding, lease)
        }

        assertSame(first, reused)
        assertEquals(1, factoryCalls.get())
        assertThrows(IllegalStateException::class.java) {
            handle.bindCapability(otherBinding) { lease -> Capability(otherBinding, lease) }
        }
        assertSame(first, handle.requireCapability())
    }

    @Test
    fun `presentation ordering is exact and stale capability cannot mutate or observe it`() {
        val handle = handle()
        val binding = Binding("one")
        val lease = Lease(5)
        handle.installOwnerLease(lease)
        val capability = handle.bindCapability(binding) { Capability(binding, it) }
        val stale = Capability(binding, lease)

        assertThrows(IllegalStateException::class.java) {
            handle.markForegroundReady(capability)
        }
        handle.updateLanguageTag(capability, "zh-CN")
        handle.markForegroundReady(capability)

        assertEquals(
            AndroidVpnServiceInstancePresentationSnapshot(
                exactCapability = true,
                languageTag = "zh-CN",
                foregroundReady = true,
            ),
            handle.presentationFor(capability),
        )
        assertEquals(
            AndroidVpnServiceInstancePresentationSnapshot(
                exactCapability = false,
                languageTag = null,
                foregroundReady = false,
            ),
            handle.presentationFor(stale),
        )
        assertThrows(IllegalStateException::class.java) {
            handle.updateLanguageTag(stale, "en")
        }
        assertThrows(IllegalStateException::class.java) {
            handle.markForegroundReady(stale)
        }
    }

    @Test
    fun `presentation retirement retains immutable cleanup capability and lease`() {
        val handle = handle()
        val binding = Binding("one")
        val lease = Lease(6)
        handle.installOwnerLease(lease)
        val capability = handle.bindCapability(binding) { Capability(binding, it) }
        handle.updateLanguageTag(capability, "en")
        handle.markForegroundReady(capability)

        handle.clearPresentation()

        val snapshot = handle.snapshot()
        assertEquals(lease, snapshot.ownerLease)
        assertSame(capability, snapshot.capability)
        assertNull(snapshot.languageTag)
        assertFalse(snapshot.foregroundReady)
        assertSame(capability, handle.requireCapability())
    }

    @Test
    fun `concurrent readers never observe mixed foreground presentation`() {
        val handle = handle()
        val binding = Binding("one")
        handle.installOwnerLease(Lease(7))
        val capability = handle.bindCapability(binding) { Capability(binding, it) }
        val start = CountDownLatch(1)
        val failures = ConcurrentLinkedQueue<Throwable>()
        val executor = Executors.newFixedThreadPool(4)

        try {
            executor.execute {
                start.await()
                repeat(5_000) {
                    handle.updateLanguageTag(capability, "en")
                    handle.markForegroundReady(capability)
                    handle.clearPresentation()
                }
            }
            repeat(3) {
                executor.execute {
                    start.await()
                    repeat(10_000) {
                        try {
                            val snapshot = handle.snapshot()
                            if (snapshot.foregroundReady) {
                                check(snapshot.capability === capability)
                                check(snapshot.languageTag == "en")
                            }
                        } catch (failure: Throwable) {
                            failures += failure
                        }
                    }
                }
            }
            start.countDown()
            executor.shutdown()
            assertTrue(executor.awaitTermination(10, TimeUnit.SECONDS))
        } finally {
            start.countDown()
            executor.shutdownNow()
        }
        assertTrue(failures.toList().toString(), failures.isEmpty())
    }

    private fun handle(
        dispose: (Capability) -> Unit = {},
    ) = AndroidVpnServiceInstanceCompositionHandle<Binding, Lease, Capability>(
        isExactBinding = { capability, binding, lease ->
            capability.binding === binding && capability.lease == lease
        },
        disposeRejectedCapability = dispose,
    )

    private class Binding(val name: String)

    private data class Lease(val generation: Long)

    private class Capability(
        val binding: Binding,
        val lease: Lease,
    )
}
