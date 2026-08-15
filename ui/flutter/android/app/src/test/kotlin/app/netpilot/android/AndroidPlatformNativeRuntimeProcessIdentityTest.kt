package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotSame
import org.junit.Assert.assertSame
import org.junit.Assert.assertThrows
import org.junit.Test

class AndroidPlatformNativeRuntimeProcessIdentityTest {
    @Test
    fun `epoch is lazy canonical and stable for the identity lifetime`() {
        var calls = 0
        val identity = AndroidPlatformNativeRuntimeProcessIdentity { size ->
            calls += 1
            ByteArray(size) { index -> index.toByte() }
        }

        assertEquals(0, calls)
        val first = identity.epoch()
        val second = identity.epoch()

        assertSame(first, second)
        assertEquals(1, calls)
        assertEquals(
            "pe1:000102030405060708090a0b0c0d0e0f" +
                "101112131415161718191a1b1c1d1e1f",
            first.value,
        )
        assertEquals("android-durable-host:${first.value}", first.leaseOwner())
        assertEquals(first, AndroidPlatformNativeRuntimeProcessEpoch.fromLeaseOwner(first.leaseOwner()))
    }

    @Test
    fun `distinct identity owners never share cached epoch objects`() {
        val first = AndroidPlatformNativeRuntimeProcessIdentity { ByteArray(it) { 0x11 } }.epoch()
        val second = AndroidPlatformNativeRuntimeProcessIdentity { ByteArray(it) { 0x22 } }.epoch()

        assertNotSame(first, second)
        assertEquals("pe1:${"11".repeat(32)}", first.value)
        assertEquals("pe1:${"22".repeat(32)}", second.value)
    }

    @Test
    fun `wrong entropy size fails closed and is not cached`() {
        var calls = 0
        val identity = AndroidPlatformNativeRuntimeProcessIdentity {
            calls += 1
            ByteArray(31)
        }

        assertThrows(IllegalArgumentException::class.java, identity::epoch)
        assertThrows(IllegalArgumentException::class.java, identity::epoch)
        assertEquals(2, calls)
    }
}
