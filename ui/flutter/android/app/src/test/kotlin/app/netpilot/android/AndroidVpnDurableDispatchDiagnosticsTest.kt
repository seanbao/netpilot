package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertSame
import org.junit.Assert.assertThrows
import org.junit.Test

class AndroidVpnDurableDispatchDiagnosticsTest {
    @Test
    fun `stage values are fixed and unique`() {
        val values = AndroidVpnDurableDispatchStage.values().map { it.wireValue }

        assertEquals(values.size, values.toSet().size)
        assertEquals(
            listOf(
                "actor_entered",
                "authority_runtime_acquired",
                "authority_snapshot_read",
                "ledger_attached",
                "foreground_published",
                "executor_submit",
                "executor_started",
                "native_dispatch_begin",
                "native_dispatch_terminal",
                "command_executor_terminal",
                "result_publish_requested",
                "result_publish_actor_entered",
                "result_publish_completed",
            ),
            values,
        )
    }

    @Test
    fun `native observation preserves result and records terminal`() {
        val events = mutableListOf<String>()
        val diagnostics = AndroidVpnDurableDispatchDiagnostics(events::add)
        val result = Any()

        val observed = diagnostics.observeNativeDispatch { result }

        assertSame(result, observed)
        assertEquals(
            listOf(
                "durable-dispatch stage=native_dispatch_begin",
                "durable-dispatch stage=native_dispatch_terminal",
            ),
            events,
        )
    }

    @Test
    fun `native observation preserves failure and still records terminal`() {
        val events = mutableListOf<String>()
        val diagnostics = AndroidVpnDurableDispatchDiagnostics(events::add)
        val failure = IllegalStateException("native failed")

        val thrown = assertThrows(IllegalStateException::class.java) {
            diagnostics.observeNativeDispatch<Nothing> { throw failure }
        }

        assertSame(failure, thrown)
        assertEquals(
            listOf(
                "durable-dispatch stage=native_dispatch_begin",
                "durable-dispatch stage=native_dispatch_terminal",
            ),
            events,
        )
    }
}
