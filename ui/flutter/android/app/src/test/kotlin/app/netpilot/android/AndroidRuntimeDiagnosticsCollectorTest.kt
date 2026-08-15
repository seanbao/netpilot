package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidRuntimeDiagnosticsCollectorTest {
    @Test
    fun buildsTypedRuntimeDiagnosticsSnapshot() {
        val collector = AndroidRuntimeDiagnosticsCollector(
            appInfoProvider = {
                AndroidRuntimeAppInfo(
                    packageName = "app.netpilot.android",
                    versionName = "1.2.3",
                    versionCode = 42L,
                )
            },
            deviceInfoProvider = {
                AndroidRuntimeDeviceInfo(
                    sdkInt = 36,
                    release = "16",
                    manufacturer = "OPPO",
                    model = "PLP120",
                    brand = "OPPO",
                    abis = listOf("arm64-v8a"),
                )
            },
            batteryOptimizationIgnoredProvider = { true },
            processExitsProvider = {
                listOf(
                    AndroidRuntimeProcessExit(
                        reason = "other",
                        reasonCode = 13,
                        timestamp = 1783323376010L,
                        importance = 125,
                        status = 0,
                        pssKb = 2048L,
                        rssKb = 4096L,
                        description = "[UNKNOWN] o-kill(40)",
                    ),
                )
            },
        )

        val snapshot = collector.snapshot()
        assertEquals(11, AndroidRuntimeDiagnosticsCollector.DIAGNOSTIC_SCHEMA_VERSION)
        assertEquals("app.netpilot.android", snapshot.app?.packageName)
        assertEquals("1.2.3", snapshot.app?.versionName)
        assertEquals(42L, snapshot.app?.versionCode)
        assertEquals(36, snapshot.device?.sdkInt)
        assertEquals("16", snapshot.device?.release)
        assertEquals("OPPO", snapshot.device?.manufacturer)
        assertEquals("PLP120", snapshot.device?.model)
        assertEquals("OPPO", snapshot.device?.brand)
        assertEquals(listOf("arm64-v8a"), snapshot.device?.abis)
        assertEquals(true, snapshot.batteryOptimizationIgnored)
        val exit = requireNotNull(snapshot.processExits).single()
        assertEquals("other", exit.reason)
        assertEquals(13, exit.reasonCode)
        assertEquals(1783323376010L, exit.timestamp)
        assertEquals("[UNKNOWN] o-kill(40)", exit.description)
        assertTrue(snapshot.collectionFailures.isEmpty())
    }

    @Test
    fun keepsTypedPartialDiagnosticsWhenProvidersFail() {
        val errors = mutableListOf<String>()
        val collector = AndroidRuntimeDiagnosticsCollector(
            appInfoProvider = { throw IllegalStateException("package manager unavailable") },
            deviceInfoProvider = {
                AndroidRuntimeDeviceInfo(
                    sdkInt = 36,
                    release = "16",
                    manufacturer = "Google",
                    model = "Pixel",
                    brand = "google",
                    abis = listOf("x86_64", "arm64-v8a"),
                )
            },
            batteryOptimizationIgnoredProvider = { throw IllegalArgumentException("power manager unavailable") },
            processExitsProvider = { throw RuntimeException("exit query failed") },
            onError = { label, error -> errors.add("$label:${error.message}") },
        )

        val snapshot = collector.snapshot()
        assertEquals(null, snapshot.app)
        assertEquals(36, snapshot.device?.sdkInt)
        assertEquals(listOf("x86_64", "arm64-v8a"), snapshot.device?.abis)
        assertEquals(null, snapshot.batteryOptimizationIgnored)
        assertEquals(null, snapshot.processExits)
        assertEquals(
            listOf(
                AndroidDiagnosticsCollectionFailure("app_info", "package manager unavailable"),
                AndroidDiagnosticsCollectionFailure("battery_optimization", "power manager unavailable"),
                AndroidDiagnosticsCollectionFailure("process_exits", "exit query failed"),
            ),
            snapshot.collectionFailures,
        )
        assertEquals(
            listOf(
                "app_info:package manager unavailable",
                "battery_optimization:power manager unavailable",
                "process_exits:exit query failed",
            ),
            errors,
        )
    }
}
