package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidPlatformVpnServiceAuthorityNotificationRefresherTest {
    @Test
    fun `each native commit re-reads current Authority language and publishes it explicitly`() {
        val languages = ArrayDeque(listOf("zh-CN", "en-US"))
        val published = mutableListOf<String>()
        val refresher = AndroidPlatformVpnServiceAuthorityNotificationRefresher(
            readCurrentLanguageTag = { languages.removeFirst() },
            refreshRunning = { language -> published += language; true },
            reporter = AndroidPlatformVpnServiceNotificationFailureReporter { _, _ ->
                error("success must not report a failure")
            },
        )

        val first = refresher.refreshRunning()
        val second = refresher.refreshRunning()

        assertEquals(
            AndroidPlatformVpnServiceNotificationRefreshResult.Published("zh-CN"),
            first,
        )
        assertEquals(
            AndroidPlatformVpnServiceNotificationRefreshResult.Published("en-US"),
            second,
        )
        assertEquals(listOf("zh-CN", "en-US"), published)
    }

    @Test
    fun `Authority read failure is contained and reported`() {
        val reports = mutableListOf<String>()
        val result = AndroidPlatformVpnServiceAuthorityNotificationRefresher(
            readCurrentLanguageTag = { error("sqlite unavailable") },
            refreshRunning = { error("must not publish") },
            reporter = AndroidPlatformVpnServiceNotificationFailureReporter { detail, _ ->
                reports += detail
            },
        ).refreshRunning()

        assertTrue(result is AndroidPlatformVpnServiceNotificationRefreshResult.Failed)
        assertEquals(1, reports.size)
        assertTrue(reports.single().contains("sqlite unavailable"))
    }

    @Test
    fun `notification rejection or throw never escapes the native commit follow-up`() {
        val reports = mutableListOf<String>()
        val rejected = AndroidPlatformVpnServiceAuthorityNotificationRefresher(
            readCurrentLanguageTag = { "en" },
            refreshRunning = { false },
            reporter = AndroidPlatformVpnServiceNotificationFailureReporter { detail, _ ->
                reports += detail
            },
        ).refreshRunning()
        val thrown = AndroidPlatformVpnServiceAuthorityNotificationRefresher(
            readCurrentLanguageTag = { "zh" },
            refreshRunning = { error("notification manager died") },
            reporter = AndroidPlatformVpnServiceNotificationFailureReporter { _, _ ->
                error("reporter failure must also be contained")
            },
        ).refreshRunning()

        assertTrue(rejected is AndroidPlatformVpnServiceNotificationRefreshResult.Failed)
        assertTrue(thrown is AndroidPlatformVpnServiceNotificationRefreshResult.Failed)
        assertEquals(1, reports.size)
    }

    @Test
    fun `invalid Authority language never reaches notification boundary`() {
        var publications = 0
        val result = AndroidPlatformVpnServiceAuthorityNotificationRefresher(
            readCurrentLanguageTag = { " en\n" },
            refreshRunning = { publications += 1; true },
            reporter = AndroidPlatformVpnServiceNotificationFailureReporter { _, _ -> },
        ).refreshRunning()

        assertTrue(result is AndroidPlatformVpnServiceNotificationRefreshResult.Failed)
        assertEquals(0, publications)
    }
}
