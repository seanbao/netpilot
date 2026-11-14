package app.netpilot.android

import android.view.WindowInsetsController
import java.io.File
import javax.xml.parsers.DocumentBuilderFactory
import org.junit.Assert.assertEquals
import org.junit.Test
import org.w3c.dom.Element

class AndroidSystemBarsTest {
    @Test fun onlySupportedWindowFlagsAreSetAndBothLightBarsAreMasked() {
        val bars = WindowInsetsController.APPEARANCE_LIGHT_STATUS_BARS or
            WindowInsetsController.APPEARANCE_LIGHT_NAVIGATION_BARS
        for (sdk in listOf(24, 28, 29, 30, 35, 36)) {
            var disabled = false
            var appearance: Pair<Int, Int>? = null
            configureAndroidLightBars(sdk, { disabled = true }, { flags, mask -> appearance = flags to mask })
            assertEquals(sdk >= 29, disabled)
            assertEquals(if (sdk >= 30) bars to bars else null, appearance)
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
