package app.netpilot.android

import android.content.Intent
import android.os.Build
import android.webkit.MimeTypeMap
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
    fun createYamlDocumentKeepsCompleteEditableTitleWithoutAnImpliedSuffix() {
        for (name in listOf("profile.yaml", "fold.work.yml")) {
            val intent = AndroidDiagnosticsExportIntentCodec.create(
                name, AndroidActivityDiagnosticsExportManifest.MEDIA_TYPE_UTF8_TEXT,
            )
            assertEquals(Intent.ACTION_CREATE_DOCUMENT, intent.action)
            assertEquals(setOf(Intent.CATEGORY_OPENABLE), intent.categories)
            assertEquals("*/*", intent.type)
            assertTrue(MimeTypeMap.getSingleton().getExtensionFromMimeType(intent.type).isNullOrEmpty())
            assertEquals(name, intent.getStringExtra(Intent.EXTRA_TITLE))
        }
    }

    @Test
    fun openDocumentUsesSdkAppropriateYamlProviderFilter() {
        val intent = AndroidProfileFilePickerIntentCodec.create()
        val expectedMimeTypes =
            AndroidProfileFilePickerIntentCodec.mimeTypesForSdk(Build.VERSION.SDK_INT)

        assertEquals(Intent.ACTION_OPEN_DOCUMENT, intent.action)
        assertEquals("*/*", intent.type)
        assertEquals(setOf(Intent.CATEGORY_OPENABLE), intent.categories)
        assertEquals(
            Intent.FLAG_GRANT_READ_URI_PERMISSION,
            intent.flags and Intent.FLAG_GRANT_READ_URI_PERMISSION,
        )
        assertEquals(
            if (expectedMimeTypes.isEmpty()) emptySet() else setOf(Intent.EXTRA_MIME_TYPES),
            intent.extras?.keySet().orEmpty(),
        )
        assertEquals(
            expectedMimeTypes,
            intent.getStringArrayExtra(Intent.EXTRA_MIME_TYPES)?.toList().orEmpty(),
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
