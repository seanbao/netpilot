package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Test

class AndroidInstalledAppsProviderTest {
    @Test fun labelsAndKindsShareOneScanUntilInventoryChanges() {
        var scans = 0
        var now = 10L
        var language = "en"
        val provider = AndroidInstalledAppsProvider("app.netpilot.android", { language }, { now }) {
            scans++
            listOf(AndroidInstalledApp("org.test.browser", "$language $scans", scans % 2 == 1))
        }
        val labels = AndroidInstalledAppsProvider.forUser(1012345) { provider }
        val kinds = AndroidInstalledAppsProvider.forUser(1012345) { error("second provider for the same user") }
        val otherUser = AndroidInstalledAppsProvider.forUser(2012345) {
            AndroidInstalledAppsProvider("app.netpilot.android") { emptyList() }
        }
        assertEquals("en 1", labels.listInstalledApps(refresh = true).appsList.single().label)
        assertEquals(true, kinds.installedAppKinds()["org.test.browser"])
        assertEquals(emptyMap<String, Boolean>(), otherUser.installedAppKinds())
        assertEquals(1, scans)
        language = "zh"
        assertEquals("zh 2", provider.listInstalledApps().appsList.single().label)
        now += 5_000
        assertEquals(true, provider.installedAppKinds()["org.test.browser"])
        provider.clearCaches()
        assertEquals(false, provider.installedAppKinds()["org.test.browser"])
        assertEquals("zh 5", provider.listInstalledApps(refresh = true).appsList.single().label)
        assertEquals(5, scans)
    }

    @Test fun packageChangesInvalidateBothLabelsAndIconsIncludingUidMetadata() {
        val name = "example.package"
        var uid = 12
        var labelReads = 0
        var iconReads = 0
        var locale = "en"
        val provider = AndroidInstalledAppsProvider("app.netpilot.android", locale = { locale },
            readLabel = { labelReads++; uid to locale }) { emptyList() }
        fun icon(expected: Int?) = provider.iconCache.get(name, expected) {
            iconReads++
            uid to byteArrayOf(1)
        }
        assertEquals("en", provider.appLabelForPackage(name))
        assertEquals("en", provider.appLabelForPackage(name, uid))
        assertEquals(null, provider.appLabelForPackage(name, 99))
        assertEquals(1, icon(null)?.size)
        assertEquals(1, icon(uid)?.size)
        assertEquals(null, icon(99))
        assertEquals(1, iconReads)
        assertEquals(1, labelReads)

        uid = 99
        provider.clearCaches()
        assertEquals(null, provider.appLabelForPackage(name, 12))
        assertEquals(null, icon(12))
        assertEquals("en", provider.appLabelForPackage(name, uid))
        assertEquals(1, icon(uid)?.size)
        assertEquals(2, labelReads)
        assertEquals(2, iconReads)
        locale = "zh"
        assertEquals("zh", provider.appLabelForPackage(name, uid))
        assertEquals(3, labelReads)
    }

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

    @Test fun appKindsUseTheSameFilteredInventoryAsTheScopeEditor() {
        val provider = AndroidInstalledAppsProvider("app.netpilot.android") { listOf(
            AndroidInstalledApp("app.netpilot.android", "NetPilot"),
            AndroidInstalledApp("org.work.browser", "Browser"),
            AndroidInstalledApp("com.android.settings", "Settings", isSystem = true),
            AndroidInstalledApp("com.android.settings", "Second activity", isSystem = true),
            AndroidInstalledApp("bad package", "Invalid", isSystem = true),
        ) }
        assertEquals(
            mapOf("org.work.browser" to false, "com.android.settings" to true),
            provider.installedAppKinds(),
        )
        assertEquals(provider.listInstalledApps().appsList.map { it.packageName }.toSet(),
            provider.installedAppKinds().keys)
    }
}
