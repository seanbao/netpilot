package app.netpilot.android

import android.view.MotionEvent
import app.netpilot.contract.v1.UiPointerEventKind
import org.junit.Assert.assertEquals
import org.junit.Test

class AndroidInputDiagnosticsTest {
    @Test
    fun recordsBoundaryMotionEventsOnly() {
        val prefs = FakeSharedPreferences()
        var now = 1000L
        val diagnostics = AndroidInputDiagnostics(prefs) { now }

        diagnostics.recordMotionAction(MotionEvent.ACTION_DOWN)
        now = 1200L
        diagnostics.recordMotionAction(MotionEvent.ACTION_MOVE)
        now = 1300L
        diagnostics.recordMotionAction(MotionEvent.ACTION_UP)

        val current = diagnostics.snapshot().current
        assertEquals(1L, current.pointerDownCount)
        assertEquals(1L, current.pointerUpCount)
        assertEquals(0L, current.pointerCancelCount)
        assertEquals(1000L, current.lastPointerDownUnixMs)
        assertEquals(1300L, current.lastPointerUpUnixMs)
        assertEquals(1300L, current.lastPointerUnixMs)
        assertEquals(UiPointerEventKind.UI_POINTER_EVENT_KIND_UP, current.lastPointerKind)
        assertEquals(0L, current.lastPointerAgeMs)
    }

    @Test
    fun capturesPreviousSessionAndClearsCurrentCounters() {
        val prefs = FakeSharedPreferences()
        var now = 2000L
        val diagnostics = AndroidInputDiagnostics(prefs) { now }

        diagnostics.recordMotionAction(MotionEvent.ACTION_DOWN)
        now = 2600L
        diagnostics.recordMotionAction(MotionEvent.ACTION_CANCEL)

        val editor = prefs.edit()
        diagnostics.capturePreviousSession(editor, now = 4000L)
        editor.apply()

        val snapshot = diagnostics.snapshot()
        assertEquals(0L, snapshot.current.pointerDownCount)
        assertEquals(0L, snapshot.current.pointerCancelCount)
        assertEquals(null, snapshot.current.lastPointerUnixMs)
        assertEquals(null, snapshot.current.lastPointerKind)
        assertEquals(1L, snapshot.previous.pointerDownCount)
        assertEquals(0L, snapshot.previous.pointerUpCount)
        assertEquals(1L, snapshot.previous.pointerCancelCount)
        assertEquals(2600L, snapshot.previous.lastPointerUnixMs)
        assertEquals(
            UiPointerEventKind.UI_POINTER_EVENT_KIND_CANCEL,
            snapshot.previous.lastPointerKind,
        )
        assertEquals(1400L, snapshot.previous.lastPointerAgeMs)
    }
}
