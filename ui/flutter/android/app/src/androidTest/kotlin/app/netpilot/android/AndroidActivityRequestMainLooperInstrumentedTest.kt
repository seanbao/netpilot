package app.netpilot.android

import android.os.Looper
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith

@RunWith(AndroidJUnit4::class)
class AndroidActivityRequestMainLooperInstrumentedTest {
    @Test
    fun backgroundHandoffRunsFrameworkBoundaryOnMainLooper() {
        val handoff = AndroidActivityRequestMainThreadHandoff(
            AndroidHandlerActivityRequestMainThreadPort(),
        )

        val thread = handoff.run { Thread.currentThread() }

        assertEquals(Looper.getMainLooper().thread, thread)
    }

    @Test
    fun mainLooperHandoffExecutesInline() {
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val handoff = AndroidActivityRequestMainThreadHandoff(
            AndroidHandlerActivityRequestMainThreadPort(),
        )
        var executedOnMain = false

        instrumentation.runOnMainSync {
            executedOnMain = handoff.run { Looper.myLooper() == Looper.getMainLooper() }
        }

        assertTrue(executedOnMain)
    }
}
