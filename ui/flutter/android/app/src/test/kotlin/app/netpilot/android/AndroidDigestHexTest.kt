package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Test

class AndroidDigestHexTest {
    @Test
    fun encodesEveryByteAsTwoLowercaseHexadecimalDigits() {
        val bytes = ByteArray(256) { index -> index.toByte() }
        val reference = (0..255).joinToString("") { value ->
            value.toString(16).padStart(2, '0')
        }

        assertEquals(reference, bytes.toLowercaseHex())
    }

    @Test
    fun emptyInputProducesTheCanonicalEmptyEncoding() {
        assertEquals("", byteArrayOf().toLowercaseHex())
    }
}
