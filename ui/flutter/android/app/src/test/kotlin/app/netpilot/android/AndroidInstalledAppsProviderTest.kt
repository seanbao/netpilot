package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Test

class AndroidInstalledAppsProviderTest {
    @Test fun inventoryIsDeduplicatedBoundedAndExcludesNetpilot() {
        val provider = AndroidInstalledAppsProvider("app.netpilot.android") { listOf(
            AndroidInstalledApp("app.netpilot.android", "NetPilot"),
            AndroidInstalledApp("org.browser.beta", "\nBeta\t"),
            AndroidInstalledApp("org.browser.alpha", "Alpha"),
            AndroidInstalledApp("org.browser.alpha", "duplicate activity"),
            AndroidInstalledApp("not a package", "Bad"),
            AndroidInstalledApp("org.browser.unknown", "\n"),
        ) }
        val apps = provider.listInstalledApps().appsList
        assertEquals(listOf("Alpha", "Beta", "org.browser.unknown"), apps.map { it.label })
        assertEquals(3, apps.size)
    }

    @Test fun excessiveInventoryFailsWithoutSilentlyHidingInstalledApps() {
        val provider = AndroidInstalledAppsProvider("app.netpilot.android") {
            (0..512).map { AndroidInstalledApp("org.browser.app$it", "App $it") }
        }
        assertThrows(IllegalStateException::class.java) { provider.listInstalledApps() }
    }
}
