package app.netpilot.android

import android.os.Build
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidProfileFilePickerIntentPolicyTest {
    @Test
    fun `API 29 omits the broken DocumentsUI multi-MIME filter`() {
        assertTrue(
            AndroidProfileFilePickerIntentCodec
                .mimeTypesForSdk(Build.VERSION_CODES.Q)
                .isEmpty(),
        )
    }

    @Test
    fun `other APIs allow JSON backups alongside YAML text and octet MIME`() {
        for (sdkInt in listOf(Build.VERSION_CODES.P, Build.VERSION_CODES.R, 35)) {
            val mimeTypes = AndroidProfileFilePickerIntentCodec.mimeTypesForSdk(sdkInt)
            assertEquals(11, mimeTypes.size)
            assertTrue("text/plain" in mimeTypes)
            assertTrue("application/x-yaml" in mimeTypes)
            assertTrue("application/json" in mimeTypes)
            assertTrue("application/octet-stream" in mimeTypes)
            assertTrue(mimeTypes.none { value -> value.contains('*') })
        }
    }

    @Test(expected = IllegalArgumentException::class)
    fun `invalid SDK cannot silently select a picker policy`() {
        AndroidProfileFilePickerIntentCodec.mimeTypesForSdk(0)
    }
}
