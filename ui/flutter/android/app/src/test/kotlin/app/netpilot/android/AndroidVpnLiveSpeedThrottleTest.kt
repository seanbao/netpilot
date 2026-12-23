package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidVpnLiveSpeedThrottleTest {
    @Test
    fun `a screen-off hour has no notification reads or updates and wake samples immediately`() {
        val throttle = AndroidVpnLiveSpeedThrottle()
        val rate = AndroidVpnNotificationSpeed(41, 300)
        val previous = checkNotNull(throttle.sample("old", rate, 0L))
        assertTrue(throttle.setDisplayActive(false))
        assertFalse(throttle.setDisplayActive(false))
        assertFalse(throttle.isPending(previous))
        assertFalse(throttle.settle(previous, true, 1L))
        var reads = 0
        repeat(3600) {
            val now = 1_000L * it
            assertNull(throttle.readTrafficIfDue(now) { reads++; rate })
            assertNull(throttle.sample("old", rate, now))
            assertNull(throttle.idleDelayMs(now))
        }
        assertEquals(0, reads)
        assertTrue(throttle.setDisplayActive(true))
        assertTrue(throttle.unpublished())
        val wake = 3_600_000L
        assertEquals(rate, throttle.readTrafficIfDue(wake) { rate })
        val update = checkNotNull(throttle.sample("new", rate, wake))
        assertTrue(throttle.isPending(update))
        assertFalse(throttle.isPending(previous))
        assertTrue(throttle.disable())
        assertFalse(throttle.isPending(update))
    }

    @Test
    fun `sixty active ticks read JNI thirty times including constant rates then flush idle once`() {
        val throttle = AndroidVpnLiveSpeedThrottle()
        var reads = 0
        for (second in 0 until 60) {
            val now = second * 1000L
            val speed = throttle.readTrafficIfDue(now) {
                reads++
                AndroidVpnNotificationSpeed(if (second < 58) 512 else 2048, 0)
            } ?: continue
            throttle.sample("owner", speed, now)?.let { throttle.settle(it, true, now) }
        }
        assertEquals(30, reads)
        assertEquals(1000L, throttle.idleDelayMs(59_000))
        val idle = checkNotNull(throttle.sample("owner", AndroidVpnNotificationSpeed.Idle, 60_000))
        assertTrue(idle.idle)
        throttle.settle(idle, true, 60_000)
        assertNull(throttle.idleDelayMs(62_000))
        assertNull(throttle.sample("owner", AndroidVpnNotificationSpeed.Idle, 62_000))
    }

    @Test
    fun `publishes changed speed at most every two seconds and one idle transition`() {
        val throttle = AndroidVpnLiveSpeedThrottle()
        val idle = AndroidVpnNotificationSpeed.Idle
        assertNull(throttle.sample("owner", idle, 0))
        val first = checkNotNull(throttle.sample("owner", AndroidVpnNotificationSpeed(2048, 0), 100))
        assertEquals("↑ 2.0 KiB/s · ↓ 0 B/s", first.subtext)
        assertNull(throttle.sample("owner", idle, 2_100)) // The first dispatch remains in flight.
        throttle.settle(first, true, 300)
        assertNull(throttle.sample("owner", AndroidVpnNotificationSpeed(4096, 0), 2_299))
        val next = checkNotNull(throttle.sample("owner", AndroidVpnNotificationSpeed(4096, 0), 2_300))
        throttle.settle(next, true, 2_350)
        assertNull(throttle.sample("owner", idle, 4_300))
        assertEquals(50L, throttle.idleDelayMs(4_300))
        assertNull(throttle.sample("owner", AndroidVpnNotificationSpeed(4096, 0), 4_350))
        val idleUpdate = checkNotNull(throttle.sample("owner", idle, 4_350))
        assertEquals("↑ 0 B/s · ↓ 0 B/s", idleUpdate.subtext)
        throttle.settle(idleUpdate, true, 4_350)
        assertNull(throttle.sample("owner", idle, 6_350))
        assertNull(throttle.idleDelayMs(6_350))
    }

    @Test
    fun `a failed queued rate after idle still flushes the last visible speed with one bounded retry`() {
        val throttle = AndroidVpnLiveSpeedThrottle()
        val active = checkNotNull(throttle.sample("old", AndroidVpnNotificationSpeed(12, 34), 0))
        throttle.settle(active, true, 5)
        val late = checkNotNull(throttle.sample("old", AndroidVpnNotificationSpeed(56, 78), 2_005))
        assertNull(throttle.sample("new", AndroidVpnNotificationSpeed.Idle, 2_050))
        assertNull(throttle.idleDelayMs(2_050))
        assertTrue(throttle.settle(late, false, 2_100))
        val idle = checkNotNull(throttle.sample("new", AndroidVpnNotificationSpeed.Idle, 4_005))
        assertTrue(throttle.settle(idle, false, 4_100))
        assertEquals(2_000L, throttle.idleDelayMs(4_100))
        val retry = checkNotNull(throttle.sample("new", AndroidVpnNotificationSpeed.Idle, 6_100))
        assertFalse(throttle.settle(retry, false, 6_200))
        assertNull(throttle.idleDelayMs(9_000))
    }

    @Test
    fun `disabling clears a presentation or queued update only once`() {
        val throttle = AndroidVpnLiveSpeedThrottle()
        assertFalse(throttle.disable())
        val previous = checkNotNull(throttle.sample("owner", AndroidVpnNotificationSpeed(12, 40), 0))
        assertTrue(throttle.isPending(previous))
        assertTrue(throttle.disable())
        assertFalse(throttle.isPending(previous))
        assertFalse(throttle.settle(previous, true, 1))
        assertFalse(throttle.disable())
        assertNull(throttle.sample("owner", AndroidVpnNotificationSpeed.Idle, 5_000))
    }

    @Test
    fun `failed delivery leaves the next rate eligible and a replaced monitor can return to idle`() {
        val throttle = AndroidVpnLiveSpeedThrottle()
        val speed = AndroidVpnNotificationSpeed(8, 15)
        val failed = checkNotNull(throttle.sample("old", speed, 0))
        throttle.settle(failed, false, 100)
        assertNull(throttle.sample("old", speed, 1_999))
        val retry = checkNotNull(throttle.sample("old", speed, 2_000))
        throttle.settle(retry, true, 2_000)
        val idle = checkNotNull(throttle.sample("new", AndroidVpnNotificationSpeed.Idle, 4_000))
        assertEquals("new", idle.owner)
    }

    @Test
    fun `speed is readable in collapsed body while original receipt and changed content stay distinct`() {
        for (language in listOf("zh", "en")) {
            val body = nativeNotificationText(language, NativeNotificationText.RUNNING_BODY)
            val idle = AndroidVpnNotificationSpeed.Idle.subtext()
            val active = AndroidVpnNotificationSpeed(512, 3L * 1024 * 1024).subtext()
            val initial = AndroidVpnSpeedLine.display(body, idle)
            assertTrue(initial.startsWith("↑ 0 B/s · ↓ 0 B/s"))
            val rendered = AndroidVpnSpeedLine.display(AndroidVpnSpeedLine.status(initial, idle), active)
            assertEquals("↑ 512 B/s · ↓ 3.0 MiB/s  ·  $body", rendered)
            assertEquals(body, AndroidVpnSpeedLine.status(rendered, active))
            assertEquals(rendered, AndroidVpnSpeedLine.status(rendered, idle))
            assertEquals(rendered, AndroidVpnSpeedLine.status(rendered, null))
            assertEquals(body + "!", AndroidVpnSpeedLine.status(rendered + "!", active))
            assertEquals(body, AndroidVpnSpeedLine.display(body, null))
            assertEquals(body, AndroidVpnSpeedLine.display(body, "unknown"))
            assertEquals("unknown  ·  $body", AndroidVpnSpeedLine.status("unknown  ·  $body", "unknown"))
        }
    }

    @Test
    fun `finished bursts survive an idle instant and never cross reset or network boundaries`() {
        val sampler = AndroidVpnSpeedSampler()
        val idle = AndroidVpnNotificationSpeed.Idle
        val initial = AndroidVpnNotificationSpeed(4, 9)
        val before = AndroidVpnNotificationSpeed(1000, 5000)
        val after = AndroidVpnNotificationSpeed(2500, 9500)
        assertEquals(initial, sampler.sample("a", 5, before, initial))
        assertEquals(AndroidVpnNotificationSpeed(500, 1500), sampler.sample("a", 3005, after, idle))
        assertEquals(idle, sampler.sample("a", 5005, after, idle))
        assertEquals(initial, sampler.sample("a", 7005, before, initial))
        assertEquals(initial, sampler.sample("b", 9005, after, initial))
        assertEquals(initial, sampler.sample("b", 17005, after, initial))
        sampler.reset()
        assertEquals(initial, sampler.sample("b", 19005, after, initial))
    }

    @Test
    fun `toggle initialization cannot overwrite a pending or published speed`() {
        val gate = AndroidVpnLiveSpeedThrottle()
        assertTrue(gate.unpublished())
        val update = checkNotNull(gate.sample("owner", AndroidVpnNotificationSpeed(50, 5), 100))
        assertFalse(gate.unpublished())
        gate.settle(update, true, 200)
        assertFalse(gate.unpublished())
        gate.disable()
        assertTrue(gate.unpublished())
    }
}
