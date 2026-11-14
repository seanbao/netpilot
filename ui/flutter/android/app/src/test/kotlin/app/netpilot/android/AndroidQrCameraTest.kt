package app.netpilot.android

import android.content.ActivityNotFoundException
import android.content.Intent
import android.provider.MediaStore
import java.nio.ByteBuffer
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotSame
import org.junit.Assert.assertSame
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidQrCameraTest {
    @Test fun `focus maps rotated and mirrored preview points into the sensor crop`() {
        val preview = QrPreviewGeometry(1600, 900, 90) { 90 }
        assertEquals(0f to 0.875f, preview.sensorPoint(0f, 0f, 4000, 3000, false))
        val (x, y) = preview.sensorPoint(0f, 0f, 4000, 3000, true)
        assertEquals(0f, x, 0.0001f)
        assertEquals(0.125f, y, 0.0001f)
        assertEquals(0.5f to 0.5f, preview.sensorPoint(0.5f, 0.5f, 4000, 3000, true))
    }

    @Test fun `preview transform refreshes logical sensor axes and retains the last known orientation`() {
        var orientation: Int? = null
        val preview = QrPreviewGeometry(1200, 600, 90) { orientation }
        assertEquals(1f to 4f, preview.previewScale(1200f, 600f, 0))
        orientation = 0
        assertEquals(1f to 1f, preview.previewScale(1200f, 600f, 0))
        orientation = null
        assertEquals(1f to 1f, preview.previewScale(1200f, 600f, 0))
        orientation = 270
        assertEquals(0.5f to 2f, preview.previewScale(1200f, 600f, 90))
    }

    @Test fun `equal sized frames overwrite the same array including strided planes`() {
        val first = copyQrLuminance(ByteBuffer.wrap(byteArrayOf(1, 2, 0, 3, 4)), 2, 2, 3, 1, null)!!
        assertArrayEquals(byteArrayOf(1, 2, 3, 4), first)
        val second = copyQrLuminance(ByteBuffer.wrap(byteArrayOf(5, 0, 6, 0, 7, 0, 8)), 2, 2, 4, 2, first)
        assertSame(first, second)
        assertArrayEquals(byteArrayOf(5, 6, 7, 8), second)
        val resized = copyQrLuminance(ByteBuffer.wrap(byteArrayOf(9, 10)), 1, 2, 1, 1, first)
        assertNotSame(first, resized)
        assertArrayEquals(byteArrayOf(9, 10), resized)
    }

    @Test fun `torch follows accepted requests and resets even if the closing session fails`() {
        val modes = mutableListOf<Boolean>()
        var fail = false
        val torch = QrPreviewTorch { modes += it; check(!fail) }
        assertFalse(torch.enabled)
        assertTrue(torch.setEnabled(true))
        assertTrue(torch.enabled)
        assertTrue(torch.setEnabled(false))
        assertFalse(torch.enabled)
        assertTrue(torch.setEnabled(true))
        fail = true
        assertFalse(torch.setEnabled(false))
        assertTrue(torch.enabled)
        torch.close()
        assertFalse(torch.enabled)
        assertEquals(listOf(true, false, true, false, false), modes)
    }

    @Test fun `picker uses a document on 29 and prefers photos on 33 and later`() {
        fun actions(sdk: Int, missingPicker: Boolean = false) = buildList<String> {
            launchQrImagePicker(sdk) { action ->
                add(action)
                if (missingPicker && action == MediaStore.ACTION_PICK_IMAGES) throw ActivityNotFoundException()
            }
        }
        assertEquals(listOf(Intent.ACTION_OPEN_DOCUMENT), actions(29))
        for (sdk in listOf(33, 36)) {
            assertEquals(listOf(MediaStore.ACTION_PICK_IMAGES), actions(sdk))
            assertEquals(listOf(MediaStore.ACTION_PICK_IMAGES, Intent.ACTION_OPEN_DOCUMENT), actions(sdk, true))
        }
    }
}
