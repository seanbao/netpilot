package app.netpilot.android

import app.netpilot.android.AndroidDnsHandoffTimings.Stage
import org.junit.Assert.assertEquals
import org.junit.Assert.assertSame
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidDnsHandoffTimingsTest {
    @Test
    fun `host timings sum only elapsed time including failed work and do not leak errors`() {
        var now = 800_000_000L
        val measure = AndroidDnsHandoffTimings { now }
        val failure = IllegalStateException("sensitive")
        val result = assertThrows(IllegalStateException::class.java) {
            measure.measure(Stage.Commit) {
                now += 2_999L
                throw failure
            }
        }
        assertSame(failure, result)
        assertEquals(45, measure.measure(Stage.Commit) { now += 10_000L; 45 })
        measure.measure(Stage.Establish) { now -= 65_000L }
        val totals = measure.snapshot()
        assertEquals(12L, totals["dnsHostCommitMicros"])
        assertEquals(0L, totals["dnsHostEstablishMicros"])
        assertEquals(8, totals.size)
        assertTrue(totals.keys.all { it.matches(Regex("dnsHost[A-Z][a-z]+Micros")) })
    }

    @Test
    fun `switch completion belongs to one pause even if reordered or duplicated`() {
        var now = 0L
        val timings = AndroidDnsHandoffTimings { now }
        val effects = mutableListOf<String>()
        val first = timings.trackSwitch { effects += "first=$it" }
        now += 1_000L
        val second = timings.trackSwitch { effects += "second=$it" }
        now += 8_000L
        second(true)
        now += 7_000L
        first(false)
        now += 50_000L
        first(true)
        second(false)
        assertEquals(listOf("second=true", "first=false"), effects)
        assertEquals(24L, timings.snapshot()["dnsHostSwitchMicros"])
    }

    @Test
    fun `cancelled adoption cannot start a listener after platform attach or config apply`() {
        for (point in listOf("attach", "load", "listen")) {
            val events = mutableListOf<String>()
            lateinit var handle: AndroidMihomoEngineRuntimeHandle
            handle = AndroidMihomoEngineRuntimeHandle(
                platformOwner = Any(),
                withBootstrapPlatform = { _, _, prepare -> prepare() },
                beginPreparation = {
                    AndroidMihomoConfigPreparation({}, {
                        events += "load"
                        if (point == "load") handle.cancelStart()
                    }, {})
                },
                attachPlatform = { if (point == "attach") handle.cancelStart() },
                detachPlatform = { events += "detach" },
                reportStartStage = {
                    if (point == "listen" && it == AndroidMihomoNativeStartStage.StartingTun) handle.cancelStart()
                },
                openTun = { 45 },
                startTun = { events += "listener" },
                releaseTunAfterFailedStart = { events += "release" },
                stopTun = { events += "stop" },
                shutdown = { events += "shutdown" },
            )
            assertThrows(IllegalStateException::class.java) { handle.start("yaml") }
            assertEquals(AndroidMihomoNativeStartStage.Failed, handle.startStage)
            val native = if (point == "attach") emptyList() else listOf("load", "stop", "shutdown")
            assertEquals(native + listOf("release", "detach"), events)
        }
    }
}
