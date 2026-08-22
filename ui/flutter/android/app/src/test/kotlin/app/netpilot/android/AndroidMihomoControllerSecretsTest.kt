package app.netpilot.android

import java.io.File
import java.util.concurrent.Callable
import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import java.util.concurrent.atomic.AtomicInteger
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertThrows
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

internal val TEST_MIHOMO_CONTROLLER_SECRET: String = "c".repeat(64)
internal val TEST_MIHOMO_CONTROLLER_SECRET_PORT = AndroidMihomoControllerSecretPort {
    TEST_MIHOMO_CONTROLLER_SECRET
}

class AndroidMihomoControllerSecretsTest {
    @get:Rule
    val temporaryFolder = TemporaryFolder()

    @Test
    fun `same session is stable while a new generation receives another unpredictable secret`() {
        val root = temporaryFolder.newFolder("stable")
        val randomCalls = AtomicInteger()
        val store = AndroidMihomoControllerSecretStore(root) {
            randomCalls.incrementAndGet()
            ByteArray(32) { index -> (index + 1).toByte() }
        }
        val first = AndroidTunnelSessionRef("a".repeat(64), 1)
        val next = first.copy(generation = 2)

        val firstSecret = store.secretFor(first)

        assertEquals(firstSecret, store.secretFor(first))
        assertNotEquals(firstSecret, store.secretFor(next))
        assertEquals(64, firstSecret.length)
        assertFalse(firstSecret.contains(first.token))
        assertEquals(1, randomCalls.get())
    }

    @Test
    fun `concurrent process stores converge on the same published master key`() {
        val root = temporaryFolder.newFolder("concurrent")
        val ref = AndroidTunnelSessionRef("b".repeat(64), 7)
        val stores = (1..8).map { seed ->
            AndroidMihomoControllerSecretStore(root) { ByteArray(32) { seed.toByte() } }
        }
        val gate = CountDownLatch(1)
        val executor = Executors.newFixedThreadPool(4)
        try {
            val results = stores.map { store ->
                executor.submit(Callable {
                    gate.await()
                    store.secretFor(ref)
                })
            }
            gate.countDown()

            assertEquals(1, results.map { it.get() }.toSet().size)
        } finally {
            executor.shutdownNow()
        }
    }

    @Test
    fun `corrupt persisted master key fails closed instead of rotating live session credentials`() {
        val root = temporaryFolder.newFolder("corrupt")
        val ref = AndroidTunnelSessionRef("d".repeat(64), 1)
        AndroidMihomoControllerSecretStore(root) { ByteArray(32) { 1 } }.secretFor(ref)
        val keyFile = requireNotNull(root.listFiles()?.singleOrNull {
            it.name.startsWith(".netpilot-mihomo-controller-key-v1") && !it.name.endsWith(".lock")
        })
        keyFile.writeBytes(byteArrayOf(1, 2, 3))

        assertThrows(IllegalStateException::class.java) {
            AndroidMihomoControllerSecretStore(root).secretFor(ref)
        }
    }

    @Test
    fun `stable underlay uses persistent private key independently of controller sessions`() {
        val root = temporaryFolder.newFolder("underlay")
        val first = AndroidMihomoControllerSecretStore(root) { ByteArray(32) { 7 } }
        val identity = "same-boot-os-underlay".toByteArray()
        val proof = first.stableUnderlayProof(identity)
        first.secretFor(AndroidTunnelSessionRef("a".repeat(64), 1))
        first.secretFor(AndroidTunnelSessionRef("b".repeat(64), 2))

        assertEquals(proof, AndroidMihomoControllerSecretStore(root).stableUnderlayProof(identity))
        assertEquals(71, proof.length)
        assertNotEquals(proof, first.stableUnderlayProof("changed-underlay".toByteArray()))
        val otherDevice = AndroidMihomoControllerSecretStore(temporaryFolder.newFolder("other-device")) {
            ByteArray(32) { 8 }
        }
        assertNotEquals(proof, otherDevice.stableUnderlayProof(identity))
    }
}
