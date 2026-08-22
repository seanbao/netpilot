package app.netpilot.android

import android.content.Intent
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import java.io.ByteArrayInputStream
import java.io.File
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith

@RunWith(AndroidJUnit4::class)
class AndroidProfileFilePickerIntentCodecInstrumentedTest {
    @Test
    fun openDocumentUsesWildcardPrimaryTypeAndExplicitYamlProviderTypes() {
        val intent = AndroidProfileFilePickerIntentCodec.create()

        assertEquals(Intent.ACTION_OPEN_DOCUMENT, intent.action)
        assertEquals("*/*", intent.type)
        assertEquals(setOf(Intent.CATEGORY_OPENABLE), intent.categories)
        assertEquals(
            Intent.FLAG_GRANT_READ_URI_PERMISSION,
            intent.flags and Intent.FLAG_GRANT_READ_URI_PERMISSION,
        )
        assertEquals(setOf(Intent.EXTRA_MIME_TYPES), intent.extras?.keySet())
        assertEquals(
            listOf(
                "text/plain",
                "text/yaml",
                "text/x-yaml",
                "text/yml",
                "text/x-yml",
                "application/yaml",
                "application/x-yaml",
                "application/yml",
                "application/x-yml",
                "application/octet-stream",
            ),
            intent.getStringArrayExtra(Intent.EXTRA_MIME_TYPES)?.toList(),
        )
    }

    @Test
    fun privateCacheStagingPublishesOneCanonicalRegularFileOnAndroid() {
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val suppliedDirectory = File(
            context.cacheDir,
            "profile-file-connected-staging",
        ).absoluteFile
        val decoded = AndroidProfileFileDocumentDecoder(
            stagingDirectory = suppliedDirectory,
            nonce = { "a".repeat(32) },
        ).decode(
            sourceName = "profile.yaml",
            input = ByteArrayInputStream("rules: []".toByteArray()),
        )
        try {
            assertTrue(decoded.stagedFile.isFile)
            assertEquals(decoded.stagedFile.canonicalFile, decoded.stagedFile.absoluteFile)
            assertEquals(suppliedDirectory.canonicalFile, decoded.stagedFile.parentFile)
        } finally {
            decoded.close()
            suppliedDirectory.canonicalFile.delete()
        }
    }
}
