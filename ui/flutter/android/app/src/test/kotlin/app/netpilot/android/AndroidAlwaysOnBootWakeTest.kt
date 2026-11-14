package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidAlwaysOnBootWakeTest {
    @Test
    fun lockdownInspectionOnlyReadsSupportedFrameworkState() {
        var reads = 0
        assertNull(readAndroidVpnLockdown(28) { reads++; true })
        assertEquals(0, reads)
        assertEquals(true, readAndroidVpnLockdown(29) { true })
        assertEquals(false, readAndroidVpnLockdown(36) { false })
        assertNull(readAndroidVpnLockdown(31) { throw SecurityException() })
    }

    @Test
    fun `an undelivered or duplicated application intent cannot admit a boot start`() {
        val wake = AndroidAlwaysOnBootWake()
        assertFalse(wake.consume())
        assertTrue(wake.request { true })
        assertFalse(wake.request { error("a second requested wake must not launch") })
        assertTrue(wake.consume())
        assertFalse(wake.consume())
        assertFalse(AndroidAlwaysOnBootWake().consume())
    }

    @Test
    fun `Android denial of the background service clears the provisional boot wake`() {
        val wake = AndroidAlwaysOnBootWake()
        assertFalse(wake.request { false })
        assertFalse(wake.consume())
        assertFalse(wake.request { throw IllegalStateException("Android denied foreground start") })
        assertFalse(wake.consume())
    }

    @Test
    fun `cold grant miss does not start the service and a fresh grant may be retried`() {
        var hasGrant = false
        var launched = 0
        fun attempt() = requestAndroidAlwaysOnBootRecovery(
            eligible = true,
            currentAndroidGrant = { hasGrant },
            alreadyRunning = { false },
            requestForeground = { launched++; true },
        )
        assertEquals(AndroidAlwaysOnBootRequestResult.WaitingForAndroidGrant, attempt())
        assertEquals(0, launched)
        hasGrant = true
        assertEquals(AndroidAlwaysOnBootRequestResult.Requested, attempt())
        assertEquals(1, launched)
    }

    @Test
    fun `only fresh Android system action stages establish-only work without a live mode report`() {
        val system = AndroidFrameworkAlwaysOnRequest(AndroidFrameworkAlwaysOnStartSource.SystemVpnService, 1_000L)
        val fallback = AndroidFrameworkAlwaysOnRequest(AndroidFrameworkAlwaysOnStartSource.PostUnlockFallback, 1_000L)
        assertTrue(system.canStage(2_000L) { false })
        assertFalse(system.canStage(11_001L) { error("Expired callbacks must not read mode") })
        assertFalse(system.canStage(999L) { error("Reversed time must not read mode") })
        assertFalse(fallback.canStage(2_000L) { false })
        assertTrue(fallback.canStage(2_000L) { true })
    }
}
