package app.netpilot.android

import java.util.ArrayDeque
import java.util.concurrent.Executor
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidMainActivityCompositionTest {
    @Test
    fun `owned resources preserve configure destroy and close ordering`() {
        val events = mutableListOf<String>()
        val executor = ManualExecutor()
        val diagnostics = lazy {
            events += "diagnostics:create"
            AndroidActivityDiagnostics.forTest(
                startWatchdogs = { events += "diagnostics:start" },
                stopWatchdogs = { events += "diagnostics:stop" },
                recordMotionAction = { action -> events += "motion:$action" },
            )
        }
        val resources = AndroidMainActivityOwnedResources(
            diagnosticsOwner = diagnostics,
            diagnosticsExecutor = executor,
            shutdownDiagnosticsExecutor = { events += "shutdown:diagnostics" },
            closeVpnPermissionLifecycle = { events += "shutdown:vpn" },
            registerControlV1 = { messenger: String ->
                events += "register:$messenger"
                AutoCloseable { events += "close:$messenger" }
            },
        )

        resources.recordMotionAction(1)
        assertFalse(diagnostics.isInitialized())
        resources.configureControlV1("first")
        executor.runAll()
        assertFalse(diagnostics.isInitialized())
        resources.onFlutterUiDisplayed()
        resources.onFlutterUiDisplayed()
        assertFalse(diagnostics.isInitialized())
        executor.runNext()
        resources.recordMotionAction(2)
        resources.configureControlV1("second")

        assertEquals(
            listOf(
                "register:first",
                "diagnostics:create",
                "diagnostics:start",
                "motion:2",
                "close:first",
                "register:second",
            ),
            events,
        )
        resources.beginDestroy()
        executor.runAll()
        resources.recordMotionAction(3)
        resources.close()
        resources.close()

        assertTrue(diagnostics.isInitialized())
        assertEquals(
            listOf(
                "register:first",
                "diagnostics:create",
                "diagnostics:start",
                "motion:2",
                "close:first",
                "register:second",
                "shutdown:vpn",
                "close:second",
                "diagnostics:stop",
                "shutdown:diagnostics",
            ),
            events,
        )
    }

    @Test
    fun `destroy before the first frame worker runs skips diagnostics bootstrap`() {
        val executor = ManualExecutor()
        val resources = AndroidMainActivityOwnedResources(
            diagnosticsOwner = lazy { error("destroyed Activity opened diagnostics") },
            diagnosticsExecutor = executor,
            shutdownDiagnosticsExecutor = {},
            closeVpnPermissionLifecycle = {},
            registerControlV1 = { _: Unit -> AutoCloseable {} },
        )
        resources.configureControlV1(Unit)
        resources.onFlutterUiDisplayed()
        resources.beginDestroy()
        executor.runAll()
        resources.close()
    }

    @Test
    fun `create failure only closes vpn lifecycle executor`() {
        val events = mutableListOf<String>()
        val diagnostics = lazy { AndroidActivityDiagnostics.forTest() }
        val resources = AndroidMainActivityOwnedResources(
            diagnosticsOwner = diagnostics,
            diagnosticsExecutor = Executor { error("diagnostics must remain untouched") },
            shutdownDiagnosticsExecutor = { events += "shutdown:diagnostics" },
            closeVpnPermissionLifecycle = { events += "shutdown:vpn" },
            registerControlV1 = { _: Unit -> error("registration must remain untouched") },
        )

        resources.abortCreate()

        assertEquals(listOf("shutdown:vpn"), events)
        assertFalse(diagnostics.isInitialized())
    }

    private class ManualExecutor : Executor {
        private val tasks = ArrayDeque<Runnable>()

        override fun execute(command: Runnable) {
            tasks.addLast(command)
        }

        fun runAll() {
            while (tasks.isNotEmpty()) {
                tasks.removeFirst().run()
            }
        }

        fun runNext() {
            tasks.removeFirst().run()
        }
    }
}
