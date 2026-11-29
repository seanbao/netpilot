package app.netpilot.android

import app.netpilot.contract.v1.ProfileSubscriptionCheckSettingsRequest
import app.netpilot.contract.v1.SubscriptionCheckStatus
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import java.util.concurrent.TimeUnit

class AndroidProfileSubscriptionChecksTest {
    @Test fun notificationReviewIsBoundToTheExactProfileAndSource() {
        assertEquals(R.drawable.ic_quick_settings_netpilot, AndroidSubscriptionUpdateNotifications.smallIcon)
        val review = AndroidLaunchHandoff.SubscriptionReview("profile", digest('a'), digest('b'))
        val key = review.intentKey
        assertEquals(review.eventPayload(), AndroidLaunchHandoffParser.subscriptionReview(
            "profile", digest('a'), digest('b'), key)?.eventPayload())
        for (other in listOf(AndroidLaunchHandoff.SubscriptionReview("other", digest('a'), digest('b')),
            AndroidLaunchHandoff.SubscriptionReview("profile", digest('c'), digest('b')))) {
            assertFalse(other.intentKey == key)
            assertEquals(null, AndroidLaunchHandoffParser.subscriptionReview(other.profileId, other.sourceId, other.urlSha256, key))
        }
        assertEquals(null, AndroidLaunchHandoffParser.subscriptionReview("profile", "bad", digest('b'), key))
    }

    @Test fun eightFailingLookupsDoNotStarveTheNinthSubscription() {
        val f = Fixture()
        f.records = (1..8).map { AndroidSubscriptionCheckRecord("failed$it", digest('a'), "auth$it") } +
            AndroidSubscriptionCheckRecord("profile", digest('a'), "healthy")
        f.lookupFailures = (1..8).map { "failed$it" }.toSet()
        f.run()
        assertEquals(0, f.downloads)
        // Simulate the next periodic run, when the failed attempts are due again.
        f.now += TimeUnit.HOURS.toMillis(6)
        f.run()
        assertEquals(1, f.downloads)
        assertTrue(f.records.filter { it.profileId in f.lookupFailures }.all { it.lastCheckedUnixMs == 0L })
    }

    @Test
    fun noDownloadUntilEnabledAndSameCandidateNotifiesOnce() {
        val fixture = Fixture()
        assertFalse(fixture.checks.settings(fixture.request()).enabled)
        fixture.run()
        assertEquals(0, fixture.downloads)
        assertEquals(0, fixture.schedules)

        assertTrue(fixture.checks.settings(fixture.request(true)).enabled)
        fixture.run()
        assertEquals(1, fixture.downloads)
        assertEquals(1, fixture.notifications)
        assertEquals(SubscriptionCheckStatus.SUBSCRIPTION_CHECK_STATUS_UPDATE_AVAILABLE,
            fixture.checks.settings(fixture.request()).status)

        fixture.run()
        assertEquals(1, fixture.downloads)
        fixture.now += TimeUnit.HOURS.toMillis(24)
        fixture.run()
        assertEquals(2, fixture.downloads)
        assertEquals(1, fixture.notifications)
    }

    @Test
    fun disablingAndReenablingWhileDownloadRunsDiscardsOldOutcome() {
        val fixture = Fixture()
        fixture.checks.settings(fixture.request(true))
        fixture.duringCheck = {
            val disabled = fixture.checks.settings(fixture.request(false))
            assertFalse(disabled.enabled)
            assertEquals(0L, disabled.lastCheckedUnixMs)
            fixture.checks.settings(fixture.request(true))
        }

        fixture.run()

        assertEquals(0, fixture.notifications)
        val status = fixture.checks.settings(fixture.request())
        assertTrue(status.enabled)
        assertEquals(SubscriptionCheckStatus.SUBSCRIPTION_CHECK_STATUS_UNSPECIFIED, status.status)
    }

    @Test
    fun sameUrlWithNewSourceIdentityDoesNotInheritPermission() {
        val fixture = Fixture()
        fixture.checks.settings(fixture.request(true))
        val previousRequest = fixture.request(true)
        fixture.currentOwner = Fixture.owner(sourceId = digest('e'))

        assertFalse(fixture.checks.settings(fixture.request()).enabled)
        assertTrue(runCatching { fixture.checks.settings(previousRequest) }.isFailure)
        fixture.run()
        assertEquals(0, fixture.downloads)
        assertTrue(fixture.records.isEmpty())
    }

    @Test
    fun lanSourceCannotScheduleOrReuseAPeriodicCheckRecord() {
        val fixture = Fixture()
        fixture.checks.settings(fixture.request(true))
        fixture.currentOwner = Fixture.owner(trustedLanHttps = true)
        assertFalse(fixture.checks.settings(fixture.request()).enabled)
        assertTrue(runCatching { fixture.checks.settings(fixture.request(true)) }.isFailure)
        fixture.run()
        assertEquals(0, fixture.downloads)
        assertEquals(1, fixture.schedules)
        assertTrue(fixture.records.isEmpty())
    }

    @Test
    fun deniedNotificationsStillLeaveAnInAppStatusAndNewRevisionHidesIt() {
        val fixture = Fixture()
        fixture.canNotify = false
        fixture.checks.settings(fixture.request(true))
        fixture.run()
        var status = fixture.checks.settings(fixture.request())
        assertEquals(fixture.now, status.lastCheckedUnixMs)
        assertEquals(SubscriptionCheckStatus.SUBSCRIPTION_CHECK_STATUS_UPDATE_AVAILABLE, status.status)
        assertEquals(0, fixture.notifications)

        fixture.currentOwner = Fixture.owner(configurationRevision = digest('e'))
        status = fixture.checks.settings(fixture.request())
        assertTrue(status.enabled)
        assertEquals(0L, status.lastCheckedUnixMs)
    }

    private class Fixture {
        var now = 1000L
        var records = emptyList<AndroidSubscriptionCheckRecord>()
        var currentOwner = owner()
        var lookupFailures = emptySet<String>()
        var downloads = 0
        var schedules = 0
        var notifications = 0
        var canNotify = true
        var duringCheck: () -> Unit = {}

        val checks = AndroidProfileSubscriptionChecks(
            object : AndroidSubscriptionCheckStore {
                override fun load() = records
                override fun save(records: List<AndroidSubscriptionCheckRecord>) {
                    this@Fixture.records = records
                }
            },
            object : AndroidSubscriptionCheckBackend {
                override fun owner(profileId: String): AndroidSubscriptionCheckOwner? {
                    if (profileId in lookupFailures) error("lookup failed")
                    return currentOwner.takeIf { it.profileId == profileId }
                }
                override fun check(owner: AndroidSubscriptionCheckOwner, isCurrent: () -> Boolean): String {
                    assertTrue(isCurrent())
                    downloads++
                    duringCheck()
                    return digest('c')
                }
            },
            schedule = { schedules++ },
            notifyUpdate = { if (canNotify) { notifications++; true } else false },
            cancelNotification = {},
            nowMs = { now },
        )

        fun request(enabled: Boolean? = null) = ProfileSubscriptionCheckSettingsRequest.newBuilder()
            .setProfileId(currentOwner.profileId).setExpectedUrlSha256(currentOwner.urlSha256)
            .setExpectedSourceId(currentOwner.sourceId).apply { if (enabled != null) setEnabled(enabled) }.build()

        fun run() = checks.runDueChecks { false }

        companion object {
            fun owner(sourceId: String = digest('a'), configurationRevision: String = digest('d'), trustedLanHttps: Boolean = false) =
                AndroidSubscriptionCheckOwner("profile", sourceId, digest('b'), configurationRevision,
                    "https://example.com/feed", trustedLanHttps)
        }
    }

    private companion object {
        fun digest(value: Char) = "sha256:" + value.toString().repeat(64)
    }
}
