package app.netpilot.android
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertSame
import org.junit.Test
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicReference

class RuntimeConfigCacheTest {
    @Test
    fun dataUsesCachedValueWithinTtlAndForceBypassesCache() {
        var now = 1_000L
        var calls = 0
        val requestedProfiles = mutableListOf<String>()
        val cache = RuntimeConfigCache(
            profileID = "profile-1",
            nowMs = { now },
            ttlMs = 5_000L,
            runtimeSnapshotProvider = AndroidRuntimeSnapshotProvider { profileID ->
                requestedProfiles += profileID
                calls += 1
                runtimeSnapshot(logLevel = "debug", marker = calls)
            },
            resolveLogLevel = ::testLogLevel,
        )

        val first = cache.data()!!
        val second = cache.data()!!
        val forced = cache.data(force = true)!!

        assertSame(first, second)
        assertEquals(2, calls)
        assertEquals(testCoreStateVersion(1), first.stateVersion)
        assertEquals(testCoreStateVersion(2), forced.stateVersion)
        assertEquals(listOf("profile-1", "profile-1"), requestedProfiles)
        assertEquals("debug", cache.currentLogLevel())

        now += 5_000L
        val refreshed = cache.data()!!
        assertEquals(3, calls)
        assertEquals(testCoreStateVersion(3), refreshed.stateVersion)
    }

    @Test
    fun failedProviderReadReturnsCachedDataAndKeepsLogLevel() {
        var throwError = false
        val cache = RuntimeConfigCache(
            profileID = "profile-1",
            ttlMs = 0L,
            runtimeSnapshotProvider = AndroidRuntimeSnapshotProvider {
                if (throwError) {
                    throw IllegalStateException("bridge closed")
                }
                runtimeSnapshot(logLevel = "info", marker = 1)
            },
            resolveLogLevel = ::testLogLevel,
        )
        val cached = cache.data()!!
        throwError = true

        val fallback = cache.data()!!

        assertSame(cached, fallback)
        assertEquals("info", cache.currentLogLevel())
    }

    @Test
    fun updateNormalizesLogLevelAndClearResetsState() {
        val cache = RuntimeConfigCache(
            profileID = "profile-1",
            runtimeSnapshotProvider = AndroidRuntimeSnapshotProvider {
                throw IllegalStateException("offline")
            },
            resolveLogLevel = ::testLogLevel,
        )

        cache.update(runtimeSnapshot(logLevel = "info"))
        assertEquals("info", cache.currentLogLevel())

        cache.update(runtimeSnapshot(logLevel = "trace"))
        assertEquals("error", cache.currentLogLevel())

        cache.clear()
        assertNull(cache.data(force = false))
        assertEquals("error", cache.currentLogLevel())
    }

    @Test
    fun clearWinsAgainstAnOlderBlockedProviderRead() {
        val providerStarted = CountDownLatch(1)
        val releaseProvider = CountDownLatch(1)
        val returned = AtomicReference<AndroidRuntimeSnapshot?>()
        val cache = RuntimeConfigCache(
            profileID = "profile-1",
            ttlMs = 0L,
            runtimeSnapshotProvider = AndroidRuntimeSnapshotProvider {
                providerStarted.countDown()
                assertEquals(true, releaseProvider.await(5, TimeUnit.SECONDS))
                runtimeSnapshot(logLevel = "debug", marker = 9)
            },
            resolveLogLevel = ::testLogLevel,
        )
        val reader = Thread({ returned.set(cache.data(force = true)) }, "runtime-cache-reader")
        reader.start()
        assertEquals(true, providerStarted.await(5, TimeUnit.SECONDS))

        cache.clear()
        releaseProvider.countDown()
        reader.join(5_000L)

        assertEquals(false, reader.isAlive)
        assertNull(returned.get())
        assertEquals("error", cache.currentLogLevel())
    }

    @Test
    fun newerExplicitUpdateWinsAgainstAnOlderBlockedProviderReadAsOneSnapshot() {
        val providerStarted = CountDownLatch(1)
        val releaseProvider = CountDownLatch(1)
        val returned = AtomicReference<AndroidRuntimeSnapshot?>()
        val cache = RuntimeConfigCache(
            profileID = "profile-1",
            ttlMs = 0L,
            runtimeSnapshotProvider = AndroidRuntimeSnapshotProvider {
                providerStarted.countDown()
                assertEquals(true, releaseProvider.await(5, TimeUnit.SECONDS))
                runtimeSnapshot(logLevel = "debug", marker = 1)
            },
            resolveLogLevel = ::testLogLevel,
        )
        val reader = Thread({ returned.set(cache.data(force = true)) }, "runtime-cache-reader")
        reader.start()
        assertEquals(true, providerStarted.await(5, TimeUnit.SECONDS))
        val newer = runtimeSnapshot(logLevel = "info", marker = 2)

        cache.update(newer)
        releaseProvider.countDown()
        reader.join(5_000L)

        assertEquals(false, reader.isAlive)
        assertSame(newer, returned.get())
        assertEquals("info", cache.currentLogLevel())
    }

    @Test
    fun availablePathLookupUsesStableTagsAndKeepsFirstDuplicate() {
        val snapshot = runtimeSnapshot(
            availablePaths = listOf(
                AndroidRuntimePath("direct"),
                AndroidRuntimePath("proxy_group", "Proxy"),
                AndroidRuntimePath("proxy_group", "Proxy"),
                AndroidRuntimePath("proxy_group", ""),
            ),
        )

        val lookup = runtimeAvailablePathLookup(snapshot)

        assertEquals(setOf("DIRECT", "Proxy"), lookup.keys)
        assertEquals(AndroidRuntimePath("direct"), lookup.getValue("DIRECT"))
        assertEquals(AndroidRuntimePath("proxy_group", "Proxy"), lookup.getValue("Proxy"))
        assertEquals(emptyMap<String, AndroidRuntimePath>(), runtimeAvailablePathLookup(null))
    }

    private fun runtimeSnapshot(
        logLevel: String = "error",
        marker: Int = 0,
        availablePaths: List<AndroidRuntimePath> = emptyList(),
    ): AndroidRuntimeSnapshot = AndroidRuntimeSnapshot(
        profileID = "profile-1",
        stateVersion = testCoreStateVersion(marker.toLong().coerceAtLeast(1)),
        policy = AndroidRuntimePolicySnapshot(
            enabled = true,
            candidatePaths = emptyList(),
            strategy = "balanced",
            logLevel = logLevel,
            cacheTTLSeconds = 0,
            suspectThreshold = 2,
            probeTimeoutMS = 5_000,
            probeExpected = "auto",
            bandwidthBytes = 0,
        ),
        availablePaths = availablePaths,
        rules = emptyList(),
        decisionCaches = emptyList(),
    )

    private fun testLogLevel(data: AndroidRuntimeSnapshot): String = when (
        data.policy.logLevel.trim().lowercase()
    ) {
        "debug" -> "debug"
        "info" -> "info"
        else -> "error"
    }
}
