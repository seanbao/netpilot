package app.netpilot.android

import java.io.File
import java.io.IOException
import java.util.concurrent.Callable
import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import org.junit.Assert.*
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

class AndroidApplicationStorageBootstrapTest {
    @get:Rule val temporary = TemporaryFolder()

    @Test fun `storage failure keeps Application alive while both downstream gates reject`() {
        val root = temporary.newFolder("unavailable")
        var attempts = 0
        var publications = 0
        val bootstrap = AndroidApplicationStorageBootstrap {
            attempts++
            throw AndroidApplicationStorageUnavailableException("unavailable")
        }
        assertFalse(bootstrap.prepareForApplication(root))
        repeat(2) {
            assertThrows(AndroidApplicationStorageUnavailableException::class.java) {
                bootstrap.ensureReady(root)
                publications++
            }
        }
        assertEquals(3, attempts)
        assertEquals(0, publications)
        assertTrue(root.listFiles()!!.isEmpty())
    }

    @Test fun `same storage can recover and failed attempts are never cached as ready`() {
        val root = temporary.newFolder("recovery")
        var available = false
        var preparations = 0
        val bootstrap = AndroidApplicationStorageBootstrap {
            preparations++
            if (!available) throw IOException("temporarily unavailable")
        }
        assertFalse(bootstrap.prepareForApplication(root))
        assertFalse(bootstrap.prepareForApplication(root))
        available = true
        bootstrap.ensureReady(root)
        assertTrue(bootstrap.prepareForApplication(root))
        bootstrap.ensureReady(root)
        assertEquals(3, preparations)
    }

    @Test fun `secret setup failure cannot publish ready or replace a completed migration and existing key`() {
        val root = temporary.newFolder("secret-failure")
        val marker = File(root, "marker")
        val key = File(root, "existing-key").apply { writeBytes(byteArrayOf(1, 2, 3)) }
        val oldKey = key.readBytes()
        var secretAvailable = false
        val steps = mutableListOf<String>()
        val bootstrap = AndroidApplicationStorageBootstrap { directory ->
            steps += "migration"
            if (!marker.exists()) File(directory, marker.name).writeText("completed actual migration")
            steps += "secret"
            if (!secretAvailable) throw IOException("secret access unavailable")
            assertArrayEquals(oldKey, key.readBytes())
        }
        assertFalse(bootstrap.prepareForApplication(root))
        assertEquals("completed actual migration", marker.readText())
        assertArrayEquals(oldKey, key.readBytes())
        val oldMarker = marker.readBytes()
        secretAvailable = true
        bootstrap.ensureReady(root)
        bootstrap.ensureReady(root)
        assertEquals(listOf("migration", "secret", "migration", "secret"), steps)
        assertArrayEquals(oldMarker, marker.readBytes())
        assertArrayEquals(oldKey, key.readBytes())
    }

    @Test fun `I O and access failures are typed retryable storage failures with original cause`() {
        val root = temporary.newFolder("causes")
        for (cause in listOf(IOException("io"), SecurityException("denied"))) {
            val bootstrap = AndroidApplicationStorageBootstrap { throw cause }
            val failure = assertThrows(AndroidApplicationStorageUnavailableException::class.java) { bootstrap.ensureReady(root) }
            assertSame(cause, failure.cause)
            assertFalse(bootstrap.prepareForApplication(root))
        }
    }

    @Test fun `error reporting cannot turn a handled storage failure into a fatal Application exception`() {
        val root = temporary.newFolder("reporter")
        val bootstrap = AndroidApplicationStorageBootstrap { throw IOException("storage") }
        assertFalse(bootstrap.prepareForApplication(root) { throw IllegalStateException("logger failed") })
        assertThrows(AndroidApplicationStorageUnavailableException::class.java) { bootstrap.ensureReady(root) }
    }

    @Test fun `programming invariants are not swallowed as a storage recovery result`() {
        val root = temporary.newFolder("invariant")
        val expected = IllegalArgumentException("invalid capability identity")
        val bootstrap = AndroidApplicationStorageBootstrap { throw expected }
        assertSame(expected, assertThrows(IllegalArgumentException::class.java) { bootstrap.prepareForApplication(root) })
    }

    @Test fun `a different root cannot trigger fallback storage or second publication`() {
        val root = temporary.newFolder("original")
        val other = temporary.newFolder("other")
        var calls = 0
        val bootstrap = AndroidApplicationStorageBootstrap { calls++ }
        bootstrap.ensureReady(root)
        assertThrows(IllegalStateException::class.java) { bootstrap.prepareForApplication(other) }
        assertEquals(1, calls)
        assertTrue(other.listFiles()!!.isEmpty())
    }

    @Test fun `blocked directory can become available at the same exact location without fallback`() {
        val parent = temporary.newFolder("directory-retry")
        val root = File(parent, "no_backup").apply { writeText("blocked exact owned test path") }
        val bootstrap = AndroidApplicationStorageBootstrap { directory ->
            if (!directory.isDirectory && !directory.mkdirs()) {
                throw AndroidApplicationStorageUnavailableException("directory unavailable")
            }
        }
        assertFalse(bootstrap.prepareForApplication(root))
        assertEquals("blocked exact owned test path", root.readText())
        assertTrue(root.delete())
        bootstrap.ensureReady(root)
        assertTrue(root.isDirectory)
        assertEquals(listOf("no_backup"), parent.list()!!.toList())
    }

    @Test fun `concurrent Application Host and Core callers publish exactly one successful preparation`() {
        val root = temporary.newFolder("concurrent")
        val calls = AtomicInteger()
        val bootstrap = AndroidApplicationStorageBootstrap {
            calls.incrementAndGet()
            Thread.sleep(5)
        }
        val start = CountDownLatch(1)
        val workers = Executors.newFixedThreadPool(8)
        try {
            val futures = (0 until 16).map { index ->
                workers.submit(Callable {
                    assertTrue(start.await(2, TimeUnit.SECONDS))
                    if (index == 0) assertTrue(bootstrap.prepareForApplication(root)) else bootstrap.ensureReady(root)
                })
            }
            start.countDown()
            futures.forEach { it.get(3, TimeUnit.SECONDS) }
            assertEquals(1, calls.get())
        } finally {
            workers.shutdownNow()
            assertTrue(workers.awaitTermination(2, TimeUnit.SECONDS))
        }
    }
}
