package app.netpilot.android

import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.InputStream
import java.util.concurrent.CancellationException

class AndroidQrGalleryInputTest {
    @get:Rule val folder = TemporaryFolder()

    @Test fun `both image passes see the same private snapshot`() {
        val bytes = "gallery image".toByteArray()
        val length = withQrImageSnapshot(bytes.inputStream(), folder.root, {}) { snapshot ->
            assertEquals(0, folder.root.listFiles()!!.size)
            val actual = ByteArray(bytes.size)
            snapshot.readFully(actual)
            assertArrayEquals(bytes, actual)
            snapshot.seek(0)
            snapshot.readFully(actual)
            assertArrayEquals(bytes, actual)
            snapshot.length()
        }
        assertEquals(bytes.size.toLong(), length)
    }

    @Test fun `oversize or cancelled image never reaches the decoder`() {
        val source = object : InputStream() {
            var remaining = MAX_QR_IMAGE_BYTES + 1
            override fun read(): Int = error("expected buffered reads")
            override fun read(buffer: ByteArray, offset: Int, length: Int): Int {
                if (remaining == 0) return -1
                val count = minOf(remaining, length)
                remaining -= count
                return count
            }
        }
        assertNull(withQrImageSnapshot<Unit>(source, folder.root, {}) { error("decoded oversized image") })
        assertThrows(CancellationException::class.java) {
            withQrImageSnapshot<Unit>(byteArrayOf(1).inputStream(), folder.root, { throw CancellationException() }) {
                error("decoded cancelled image")
            }
        }
        assertEquals(0, folder.root.listFiles()!!.size)
    }

    @Test fun `source dimensions and sampled output are bounded without integer overflow`() {
        assertNull(qrImageSampleSize(Int.MAX_VALUE, Int.MAX_VALUE))
        assertNull(qrImageSampleSize(10_001, 10_000))
        assertNull(qrImageSampleSize(20, 100))
        assertEquals(1, qrImageSampleSize(AndroidQrDecoder.MAX_SIDE, 30))
        assertEquals(2, qrImageSampleSize(AndroidQrDecoder.MAX_SIDE + 1, 100))
        assertEquals(8, qrImageSampleSize(10_000, 10_000))
    }
}
