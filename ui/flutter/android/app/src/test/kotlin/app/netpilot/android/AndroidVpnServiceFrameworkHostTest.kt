package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertSame
import org.junit.Test

class AndroidVpnServiceFrameworkHostTest {
    @Test
    fun notificationConstructionFailureUsesTheSameForegroundFailureBoundary() {
        val failure = IllegalStateException("notification unavailable")
        var reported: Throwable? = null

        val started = startAndroidVpnForeground(
            specialUseType = 64,
            createController = { throw failure },
            onFailure = { reported = it },
        )

        assertFalse(started)
        assertSame(failure, reported)
    }

    @Test
    fun foregroundStopFailureIsReportedWithoutInterruptingFinalCleanup() {
        val failure = IllegalStateException("framework stop failed")
        val events = mutableListOf<String>()

        val stopped = runAndroidVpnFrameworkCleanup(
            cleanup = {
                events += "stop-foreground"
                throw failure
            },
            onFailure = { error ->
                assertSame(failure, error)
                events += "warning"
            },
        )
        events += "complete-runtime-stop"

        assertFalse(stopped)
        assertEquals(
            listOf("stop-foreground", "warning", "complete-runtime-stop"),
            events,
        )
    }

}
