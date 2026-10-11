package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertSame
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidShortcutToggleTest {
    private val stopped = AndroidQuickSettingsTileActionSnapshot(
        AndroidQuickSettingsTilePhase.Off,
        startBaseline = AndroidQuickSettingsTileStartBaseline(
            hostStateVersion = AndroidHostStateVersion("h1:" + "a".repeat(32), 1),
            expectedTunnel = null,
            smartRouting = true,
            dedupeFloorUnixMs = 1,
        ),
    )

    @Test
    fun `launcher reads its snapshot inside the shared toggle lane and delegates once`() {
        var reads = 0
        var toggles = 0
        val fallback = mutableListOf<Boolean>()
        lateinit var worker: () -> Unit
        assertTrue(submitAndroidShortcutToggle(
            submit = { action, complete ->
                worker = { complete(runCatching(action)) }
                true
            },
            snapshot = {
                reads++
                stopped
            },
            toggle = {
                assertSame(stopped, it)
                toggles++
                AndroidQuickSettingsTileToggleResult.Accepted(AndroidQuickSettingsTileDirection.Start, "fixture-command")
            },
            complete = { fallback.add(it) },
        ))
        assertEquals(0, reads)
        assertEquals(0, toggles)
        worker()
        assertEquals(1, reads)
        assertEquals(1, toggles)
        assertEquals(listOf(false), fallback)
    }

    @Test
    fun `setup and consent open the app through the shared durable toggle outcome`() {
        for (readiness in listOf(
            AndroidQuickSettingsTileStartReadiness.VpnPermissionRequired,
            AndroidQuickSettingsTileStartReadiness.NotificationPermissionRequired,
            AndroidQuickSettingsTileStartReadiness.Ready,
        )) {
            val coordinator = AndroidQuickSettingsTileToggleCoordinator(
                recoverAuthority = {},
                snapshots = AndroidQuickSettingsTileActionSnapshotSource { stopped },
                readiness = AndroidQuickSettingsTileStartReadinessSource { readiness },
                startAction = { AndroidQuickSettingsTileStartResult.NoActiveProfile },
                stopAction = AndroidQuickSettingsTileStopAction { error("unexpected Stop") },
            )
            val fallback = mutableListOf<Boolean>()
            assertTrue(submitAndroidShortcutToggle(
                submit = { action, complete ->
                    complete(runCatching(action))
                    true
                },
                snapshot = { stopped }, toggle = coordinator::toggle, complete = { fallback.add(it) },
            ))
            assertEquals(listOf(true), fallback)
        }
    }

    @Test
    fun `in-flight shared toggle rejects a second shortcut without another lifecycle action`() {
        assertFalse(submitAndroidShortcutToggle(
            submit = { _, _ -> false },
            snapshot = { error("no worker admitted") },
            toggle = { error("no action admitted") },
            complete = { error("no callback for rejected admission") },
        ))
    }
}
