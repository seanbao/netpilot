package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidVpnLiveSpeedThrottleTest {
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
    fun `disabling clears a presentation or queued update only once`() {
        val throttle = AndroidVpnLiveSpeedThrottle()
        assertFalse(throttle.disable())
        val previous = checkNotNull(throttle.sample("owner", AndroidVpnNotificationSpeed(12, 40), 0))
        assertTrue(throttle.disable())
        throttle.settle(previous, true, 1)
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
}
