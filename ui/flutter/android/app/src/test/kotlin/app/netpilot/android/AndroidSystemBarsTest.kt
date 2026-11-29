package app.netpilot.android

import java.io.File
import javax.xml.parsers.DocumentBuilderFactory
import org.junit.Assert.assertEquals
import org.junit.Test
import org.w3c.dom.Element

class AndroidSystemBarsTest {
    @Test fun lightAppearanceMatchesEachNavigationBackgroundThroughApi37() {
        for (sdk in listOf(24, 26, 27, 28, 29, 30, 35, 36, 37)) {
            var disabled = false
            var status = false
            var navigation = false
            configureAndroidLightBars(sdk, { disabled = true }, { status = true }, { navigation = true })
            assertEquals(sdk >= 29, disabled)
            assertEquals(true, status)
            assertEquals(sdk >= 27, navigation)
        }
    }

    @Test fun mainActivityOptsIntoPredictiveBack() {
        val manifest = generateSequence(File(requireNotNull(System.getProperty("user.dir"))).absoluteFile) { it.parentFile }
            .map { File(it, "app/src/main/AndroidManifest.xml") }.first { it.isFile }
        val activities = DocumentBuilderFactory.newInstance().apply { isNamespaceAware = true }
            .newDocumentBuilder().parse(manifest).getElementsByTagName("activity")
        val namespace = "http://schemas.android.com/apk/res/android"
        val main = (0 until activities.length).map { activities.item(it) as Element }
            .single { it.getAttributeNS(namespace, "name") == ".MainActivity" }
        assertEquals("true", main.getAttributeNS(namespace, "enableOnBackInvokedCallback"))
    }
}
