package app.netpilot.android

import android.content.Context
import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidInstalledAppsProviderTest {
    @Test fun reopeningScopeReusesMetadataAndOnlyRequestedRowsLoadResourceLabels() {
        var scans = 0
        var labelReads = 0
        var iconReads = 0
        val provider = AndroidInstalledAppsProvider.forUser(8012345) {
            AndroidInstalledAppsProvider("fixture.self", nowMs = { 100L },
                queryLauncher = { name -> AndroidLauncherEntry(name, null) { labelReads++; "Localized" } }) {
                scans++
                listOf(
                    AndroidLauncherEntry("fixture.self", null) { error("excluded package") },
                    AndroidLauncherEntry("fixture.activity", "Activity", applicationLabel = "App") { error("literal") },
                    AndroidLauncherEntry("fixture.app", " ", applicationLabel = "App") { error("literal") },
                    AndroidLauncherEntry("fixture.other", null) { labelReads++; "Localized" },
                    AndroidLauncherEntry("fixture.other", null) { error("duplicate launcher activity") },
                )
            }
        }
        repeat(3) {
            assertEquals(listOf("Activity", "App", "fixture.other"), provider.listInstalledApps().appsList.map { it.label })
            assertEquals(3, provider.installedAppKinds().size)
            repeat(2) { provider.iconCache.get("fixture.app", 1) { iconReads++; 1 to byteArrayOf(1) } }
            AndroidInstalledAppsProvider.trimIconCaches()
        }
        assertEquals(1, scans)
        assertEquals(0, labelReads)
        assertEquals("Localized", provider.launcherLabel("fixture.other"))
        assertEquals(1, labelReads)
        assertEquals(3, iconReads)
    }

    @Test fun labelsAndKindsShareOneScanUntilInventoryChanges() {
        var scans = 0
        var now = 10L
        var language = "en"
        val provider = AndroidInstalledAppsProvider("app.netpilot.android", { language }, { now }) {
            scans++
            listOf(AndroidLauncherEntry("org.test.browser", "$language $scans", scans % 2 == 1))
        }
        val labels = AndroidInstalledAppsProvider.forUser(1012345) { provider }
        val kinds = AndroidInstalledAppsProvider.forUser(1012345) { error("second provider for the same user") }
        val otherUser = AndroidInstalledAppsProvider.forUser(2012345) {
            AndroidInstalledAppsProvider("app.netpilot.android") { emptyList() }
        }
        assertEquals("en 1", labels.listInstalledApps().appsList.single().label)
        assertEquals(true, kinds.installedAppKinds()["org.test.browser"])
        assertEquals(emptyMap<String, Boolean>(), otherUser.installedAppKinds())
        assertEquals(1, scans)
        language = "zh"
        assertEquals("zh 2", provider.listInstalledApps().appsList.single().label)
        now += 59_999
        assertEquals(false, provider.installedAppKinds()["org.test.browser"])
        assertEquals(2, scans)
        now++
        assertEquals(true, provider.installedAppKinds()["org.test.browser"])
        provider.clearCaches()
        assertEquals(false, provider.installedAppKinds()["org.test.browser"])
        provider.clearCaches()
        assertEquals("zh 5", provider.listInstalledApps().appsList.single().label)
        assertEquals(5, scans)
    }

    @Test fun slowInventoryDoesNotBlockLabelsOrPackageInvalidationAndCannotRepublishStaleApps() {
        val entered = CountDownLatch(1)
        val release = CountDownLatch(1)
        val reads = AtomicInteger()
        val provider = AndroidInstalledAppsProvider("fixture.self", readLabel = { 123 to "Fast" }) {
            if (reads.incrementAndGet() == 1) {
                entered.countDown()
                assertTrue(release.await(5, TimeUnit.SECONDS))
                listOf(AndroidLauncherEntry("fixture.old", "Old"))
            } else listOf(AndroidLauncherEntry("fixture.new", "New"))
        }
        val pool = Executors.newFixedThreadPool(2)
        try {
            val original = pool.submit<String> { provider.listInstalledApps().appsList.single().label }
            assertTrue(entered.await(3, TimeUnit.SECONDS))
            val replacement = pool.submit<String> {
                assertEquals("Fast", provider.appLabelForPackage("fixture.fast", 123))
                provider.clearCaches()
                provider.installedAppKinds().keys.single()
            }
            assertEquals("fixture.new", replacement.get(3, TimeUnit.SECONDS))
            release.countDown()
            assertEquals("New", original.get(3, TimeUnit.SECONDS))
            assertEquals(2, reads.get())
        } finally {
            release.countDown()
            pool.shutdownNow()
        }
    }

    @Test fun oneLoadPerPackageDoesNotBlockOtherIconsAndChecksEachCallersUid() {
        val cache = AndroidPackageCache<String>(192)
        val entered = CountDownLatch(1)
        val release = CountDownLatch(1)
        val loads = AtomicInteger()
        val pool = Executors.newFixedThreadPool(3)
        try {
            fun load(uid: Int) = cache.get("fixture.slow", uid) {
                loads.incrementAndGet()
                entered.countDown()
                assertTrue(release.await(5, TimeUnit.SECONDS))
                10 to "slow"
            }
            val first = pool.submit<String?> { load(10) }
            assertTrue(entered.await(3, TimeUnit.SECONDS))
            val second = pool.submit<String?> { load(11) }
            val other = pool.submit<String?> { cache.get("fixture.fast", 20) { 20 to "fast" } }
            assertEquals("fast", other.get(3, TimeUnit.SECONDS))
            release.countDown()
            assertEquals("slow", first.get(3, TimeUnit.SECONDS))
            assertNull(second.get(3, TimeUnit.SECONDS))
            assertEquals(1, loads.get())
        } finally {
            release.countDown()
            pool.shutdownNow()
        }
    }

    @Test fun invalidationDuringLoadCannotPublishOldPackageOrEraseItsReplacement() {
        val cache = AndroidPackageCache<String>(192)
        val entered = CountDownLatch(1)
        val release = CountDownLatch(1)
        val pool = Executors.newSingleThreadExecutor()
        try {
            val stale = pool.submit<String?> {
                cache.get("fixture.icon", null) {
                    entered.countDown()
                    assertTrue(release.await(5, TimeUnit.SECONDS))
                    10 to "old"
                }
            }
            assertTrue(entered.await(3, TimeUnit.SECONDS))
            cache.clear()
            assertEquals("new", cache.get("fixture.icon", 11) { 11 to "new" })
            release.countDown()
            assertNull(stale.get(3, TimeUnit.SECONDS))
            assertEquals("new", cache.get("fixture.icon", 11) { error("lost current entry") })
        } finally {
            release.countDown()
            pool.shutdownNow()
        }
    }

    @Test fun iconLruEvictsAt192AndTrimClearsUserCaches() {
        val cache = AndroidInstalledAppsProvider.forUser(9012345) {
            AndroidInstalledAppsProvider("fixture.self") { emptyList() }
        }.iconCache
        var reads = 0
        fun read(i: Int) = cache.get("fixture.app$i", null) { reads++; i to byteArrayOf(1) }
        for (i in 0 until 192) read(i)
        read(0)
        assertEquals(192, reads)
        read(192)
        read(0)
        read(1)
        assertEquals(194, reads)
        AndroidInstalledAppsProvider.trimIconCaches()
        read(0)
        assertEquals(195, reads)
    }

    @Test fun internalReceiversUseNonExportedRegistrationStartingAtApi33() {
        for (sdk in listOf(23, 32, 33, 35, 36)) {
            val calls = mutableListOf<Int?>()
            registerInternalReceiver(sdk, { calls.add(null) }, { calls.add(it) })
            assertEquals(listOf(if (sdk >= 33) Context.RECEIVER_NOT_EXPORTED else null), calls)
        }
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
            AndroidLauncherEntry("app.netpilot.android", "NetPilot"),
            AndroidLauncherEntry("org.browser.beta", "\nBeta\t"),
            AndroidLauncherEntry("org.browser.alpha", "Alpha"),
            AndroidLauncherEntry("org.browser.alpha", "duplicate activity"),
            AndroidLauncherEntry("not a package", "Bad"),
            AndroidLauncherEntry("org.browser.unknown", "\n"),
        ) }
        val apps = provider.listInstalledApps().appsList
        assertEquals(listOf("Alpha", "Beta", "org.browser.unknown"), apps.map { it.label })
        assertEquals(3, apps.size)
    }

    @Test fun largeInventoryReadsOnlyLightweightLabels() {
        var labels = 0
        val provider = AndroidInstalledAppsProvider("fixture.self") {
            (520 downTo 0).map {
                val name = "org.browser.app" + it.toString().padStart(3, '0')
                AndroidLauncherEntry(name, null) { labels++; name }
            }
        }
        val apps = provider.listInstalledApps().appsList
        assertEquals(0, labels)
        assertEquals(512, apps.size)
        assertEquals("org.browser.app000", apps.first().packageName)
        assertEquals("org.browser.app511", apps.last().packageName)
        assertEquals(apps.map { it.packageName }.toSet(), provider.installedAppKinds().keys)
    }

    @Test fun appKindsUseTheSameFilteredInventoryAsTheScopeEditor() {
        val provider = AndroidInstalledAppsProvider("app.netpilot.android") { listOf(
            AndroidLauncherEntry("app.netpilot.android", "NetPilot"),
            AndroidLauncherEntry("org.work.browser", "Browser"),
            AndroidLauncherEntry("com.android.settings", "Settings", isSystem = true),
            AndroidLauncherEntry("com.android.settings", "Second activity", isSystem = true),
            AndroidLauncherEntry("bad package", "Invalid", isSystem = true),
        ) }
        assertEquals(
            mapOf("org.work.browser" to false, "com.android.settings" to true),
            provider.installedAppKinds(),
        )
        assertEquals(provider.listInstalledApps().appsList.map { it.packageName }.toSet(),
            provider.installedAppKinds().keys)
    }
}
