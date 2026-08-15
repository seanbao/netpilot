package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertSame
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidForegroundServiceControllerTest {
    @Test
    fun minimumSupportedAndroidUsesBasicForegroundStart() {
        val fixture = Fixture(sdkInt = 24)

        val started = fixture.controller.start(specialUseType = 64, onFailure = fixture.failures::add)

        assertTrue(started)
        assertEquals(listOf("start:basic"), fixture.events)
        assertEquals(emptyList<Throwable>(), fixture.failures)
    }

    @Test
    fun startUsesTypedForegroundOnAndroidUpsideDownCakeAndLater() {
        val fixture = Fixture(sdkInt = 34)

        val started = fixture.controller.start(specialUseType = 64, onFailure = fixture.failures::add)

        assertTrue(started)
        assertEquals(listOf("start:typed:64"), fixture.events)
        assertEquals(emptyList<Throwable>(), fixture.failures)
    }

    @Test
    fun startFailureIsReportedAndReturnsFalse() {
        val failure = IllegalStateException("foreground denied")
        val fixture = Fixture(sdkInt = 34, startFailure = failure)

        val started = fixture.controller.start(specialUseType = 64, onFailure = fixture.failures::add)

        assertFalse(started)
        assertEquals(listOf("start:typed:64"), fixture.events)
        assertEquals(1, fixture.failures.size)
        assertSame(failure, fixture.failures.single())
    }

    @Test
    fun stopUsesLegacyBooleanBeforeAndroidN() {
        val fixture = Fixture(sdkInt = 23)

        fixture.controller.stop()

        assertEquals(listOf("stop:legacy:true"), fixture.events)
    }

    @Test
    fun stopUsesRemoveFlagOnAndroidNAndLater() {
        val fixture = Fixture(sdkInt = 24)

        fixture.controller.stop()

        assertEquals(listOf("stop:flag:1"), fixture.events)
    }

    private class Fixture(
        sdkInt: Int,
        private val startFailure: Throwable? = null,
    ) {
        val events = mutableListOf<String>()
        val failures = mutableListOf<Throwable>()

        val controller = AndroidForegroundServiceController(
            sdkInt = sdkInt,
            androidN = 24,
            androidUpsideDownCake = 34,
            stopForegroundRemoveFlag = 1,
            startBasic = {
                events += "start:basic"
                startFailure?.let { throw it }
            },
            startTyped = { type ->
                events += "start:typed:$type"
                startFailure?.let { throw it }
            },
            stopLegacy = { removeNotification ->
                events += "stop:legacy:$removeNotification"
            },
            stopWithFlag = { flag ->
                events += "stop:flag:$flag"
            },
        )
    }
}
