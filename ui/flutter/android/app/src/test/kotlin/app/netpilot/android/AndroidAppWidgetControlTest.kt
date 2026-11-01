package app.netpilot.android

import app.netpilot.contract.v1.ProfileSummary
import app.netpilot.contract.v1.TunnelLifecycleState
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.util.concurrent.Executor

class AndroidAppWidgetControlTest {
    @Test fun `OP105 summaries are reused only for a matching transitional profile`() {
        val cache = AndroidWidgetProfileCache()
        var reads = 0
        fun read(phase: AndroidQuickSettingsTilePhase, id: String) = cache.read(phase, id) {
            reads++
            ProfileSummary.newBuilder().setId(id).setSourceName("Revision $reads").build()
        }.getOrThrow()!!.sourceName
        assertEquals("Revision 1", read(AndroidQuickSettingsTilePhase.Off, "a"))
        assertEquals("Revision 1", read(AndroidQuickSettingsTilePhase.Starting, "a"))
        assertEquals("Revision 2", read(AndroidQuickSettingsTilePhase.On, "a"))
        assertEquals("Revision 2", read(AndroidQuickSettingsTilePhase.Stopping, "a"))
        assertEquals("Revision 3", read(AndroidQuickSettingsTilePhase.Starting, "b"))
        assertEquals("Revision 4", read(AndroidQuickSettingsTilePhase.NeedsAttention, "b"))
    }

    @Test
    fun `wide profile label routes through the launcher profiles shortcut and hints open Home`() {
        for (view in listOf(present(on()), present(off()), AndroidAppWidgetPresentation())) {
            val bound = mutableMapOf<Int, String>()
            AndroidAppWidgetUpdater.bindProfileLabel(view, "home", { activity, action ->
                assertEquals(AndroidShortcutActivity::class.java, activity)
                AndroidLaunchHandoff.Shortcut.fromAction(action)!!.event().getValue("destination")
            }) { viewId, destination -> bound[viewId] = destination }
            assertEquals(mapOf(R.id.netpilot_widget_detail to if (view.profileName == null) "home" else "profiles"), bound)
        }
    }

    @Test
    fun `running and disconnected ready show the active label and opposite actions`() {
        val connected = present(on())
        assertEquals(R.string.quick_settings_tile_state_on, connected.status)
        assertEquals(AndroidAppWidgetAction.Disconnect, connected.action)
        assertTrue(connected.actionEnabled)
        assertEquals("Office 配置.yaml", connected.profileName)
        assertNotNull(connected.toggleKey)

        val disconnected = present(off())
        assertEquals(R.string.widget_state_off, disconnected.status)
        assertEquals(AndroidAppWidgetAction.Connect, disconnected.action)
        assertTrue(disconnected.actionEnabled)
        assertEquals(connected.profileName, disconnected.profileName)
        assertNotNull(disconnected.toggleKey)
    }

    @Test
    fun `connecting and stopping disable their pills and discard stale taps`() {
        val cases = listOf(
            Triple(
                AndroidQuickSettingsTilePhase.Starting,
                AndroidAppWidgetAction.Connect,
                R.string.quick_settings_tile_state_starting,
            ),
            Triple(
                AndroidQuickSettingsTilePhase.Stopping,
                AndroidAppWidgetAction.Disconnect,
                R.string.quick_settings_tile_state_stopping,
            ),
        )
        for ((phase, action, status) in cases) {
            val snapshot = AndroidQuickSettingsTileActionSnapshot(phase)
            val presentation = present(snapshot)
            assertEquals(status, presentation.status)
            assertEquals(action, presentation.action)
            assertFalse(presentation.actionEnabled)
            assertNull(presentation.toggleKey)
            assertEquals(
                AndroidQuickSettingsTileToggleResult.NoChange(phase),
                click(key(off()), snapshot) { error("transition admitted a tap") },
            )
        }
    }

    @Test
    fun `missing profile and permission requirements use the direct Open action`() {
        assertSetup(present(off(), profile = Result.success(null)), R.string.widget_hint_profile)
        assertSetup(
            present(off(), readiness = AndroidQuickSettingsTileStartReadiness.VpnPermissionRequired),
            R.string.widget_hint_vpn_permission,
        )
        assertSetup(
            present(off(), readiness = AndroidQuickSettingsTileStartReadiness.NotificationPermissionRequired),
            R.string.widget_hint_notification_permission,
        )
    }

    @Test
    fun `revocation and recovery surface generic setup without authorizing a stale Stop`() {
        val recoveredOrRevoked = AndroidQuickSettingsTileActionSnapshot(
            AndroidQuickSettingsTileStateProjector.project(
                TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING,
                setOf(AndroidHostCommandOperation.RecoverTunnelSession),
            ),
        )
        assertSetup(present(recoveredOrRevoked), R.string.widget_hint_open)
        assertEquals(
            AndroidQuickSettingsTileToggleResult.OpenApp(AndroidQuickSettingsTileOpenAppReason.NeedsAttention),
            click(key(on()), recoveredOrRevoked) { error("old owner accepted") },
        )
        assertSetup(
            present(off(), readiness = AndroidQuickSettingsTileStartReadiness.VpnPermissionRequired),
            R.string.widget_hint_vpn_permission,
        )
    }

    @Test
    fun `durable failure or unavailable catalog does not disclose diagnostics`() {
        val failed = AndroidQuickSettingsTileActionSnapshot(
            AndroidQuickSettingsTileStateProjector.project(TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_FAILED),
        )
        val badCatalog = Result.failure<ProfileSummary?>(IllegalStateException("private runtime exception"))
        assertSetup(present(failed, profile = badCatalog), R.string.widget_hint_open)
        assertSetup(present(off(), profile = badCatalog), R.string.widget_hint_open)

        val running = present(on(), profile = badCatalog)
        assertEquals(AndroidAppWidgetAction.Disconnect, running.action)
        assertNull(running.profileName)
        assertNotNull(running.toggleKey)
    }

    @Test
    fun `matching pills delegate to the shared Start and exact-owner Stop routes`() {
        val stopped = off()
        val actions = mutableListOf<AndroidQuickSettingsTileDirection>()
        val start = coordinator(stopped, start = {
            actions += AndroidQuickSettingsTileDirection.Start
            AndroidQuickSettingsTileStartResult.Accepted("start", false)
        })
        assertEquals(
            AndroidQuickSettingsTileToggleResult.Accepted(AndroidQuickSettingsTileDirection.Start, "start"),
            click(key(stopped), stopped, start::toggle),
        )

        val running = on()
        val stop = coordinator(running, stop = { target ->
            assertEquals(running.stopTarget, target)
            actions += AndroidQuickSettingsTileDirection.Stop
            AndroidVpnNotificationStopResult.Staged("stop")
        })
        assertEquals(
            AndroidQuickSettingsTileToggleResult.Accepted(AndroidQuickSettingsTileDirection.Stop, "stop"),
            click(key(running), running, stop::toggle),
        )
        assertEquals(listOf(AndroidQuickSettingsTileDirection.Start, AndroidQuickSettingsTileDirection.Stop), actions)
    }

    @Test
    fun `shared coordinator opens the app if permission or profile vanished after rendering`() {
        val snapshot = off()
        val key = key(snapshot)
        val noConsent = coordinator(snapshot, readiness = AndroidQuickSettingsTileStartReadiness.VpnPermissionRequired)
        assertEquals(
            AndroidQuickSettingsTileToggleResult.OpenApp(AndroidQuickSettingsTileOpenAppReason.VpnPermissionRequired),
            click(key, snapshot, noConsent::toggle),
        )

        val noProfile = coordinator(snapshot, start = { AndroidQuickSettingsTileStartResult.NoActiveProfile })
        assertEquals(
            AndroidQuickSettingsTileToggleResult.OpenApp(AndroidQuickSettingsTileOpenAppReason.NoActiveProfile),
            click(key, snapshot, noProfile::toggle),
        )
    }

    @Test
    fun `a launcher retaining an old pill cannot flip direction or affect a successor owner`() {
        fun checkStale(displayed: AndroidQuickSettingsTileActionSnapshot, current: AndroidQuickSettingsTileActionSnapshot) {
            assertEquals(
                AndroidQuickSettingsTileToggleResult.NoChange(current.phase),
                click(key(displayed), current) { error("stale action accepted") },
            )
        }
        checkStale(off(), on())
        checkStale(on(), off())
        checkStale(on(), on(generation = 2))
        checkStale(off(cursor(1)), off(cursor(2)))

        val displayed = off(cursor(1))
        val latest = displayed.copy(startBaseline = displayed.startBaseline!!.copy(
            hostStateVersion = AndroidHostStateVersion(LINEAGE, 2),
        ))
        assertEquals(key(displayed), key(latest))
    }

    @Test
    fun `shared coordinator revalidates a widget tap after another surface changes authority`() {
        val displayed = off()
        val current = AndroidQuickSettingsTileActionSnapshot(AndroidQuickSettingsTilePhase.Starting)
        val shared = coordinator(current)
        assertEquals(
            AndroidQuickSettingsTileToggleResult.NoChange(AndroidQuickSettingsTilePhase.Starting),
            click(key(displayed), displayed, shared::toggle),
        )
    }

    @Test
    fun `widget and tile taps are single flight on the same command lane`() {
        val pending = mutableListOf<Runnable>()
        val lane = AndroidQuickSettingsTileTaskLane(Executor { pending += it }, Executor { it.run() })
        val snapshot = off()
        var starts = 0
        val shared = coordinator(snapshot, start = {
            starts++
            AndroidQuickSettingsTileStartResult.Accepted("start", false)
        })
        val toggleFromWidget = { click(key(snapshot), snapshot, shared::toggle) }
        assertTrue(lane.submitToggle(toggleFromWidget) { it.getOrThrow() })
        assertFalse(lane.submitToggle({ shared.toggle(snapshot) }) { error("parallel tile tap completed") })
        assertFalse(lane.submitToggle(toggleFromWidget) { error("repeated widget tap completed") })
        pending.single().run()
        assertEquals(1, starts)
    }

    @Test
    fun `without widget IDs there are no reads or views to build`() {
        AndroidAppWidgetUpdates().refresh(
            intArrayOf(),
            force = false,
            read = { error("read VPN and Core state before checking widget IDs") },
            push = { _, _ -> error("built RemoteViews without a widget") },
        )
    }

    @Test
    fun `unchanged pushes are skipped and profile changes and framework callbacks update the view`() {
        val updater = AndroidAppWidgetUpdates()
        val pushes = mutableListOf<Pair<Int, AndroidAppWidgetPresentation>>()
        fun refresh(presentation: AndroidAppWidgetPresentation, force: Boolean = false) {
            updater.refresh(intArrayOf(5), force, { presentation }) { id, value -> pushes.add(id to value) }
        }
        val first = present(on())
        val second = present(on(), profile = Result.success(profile("Travel")))
        refresh(first)
        refresh(first)
        refresh(second)
        refresh(second, force = true)
        assertEquals(listOf(5 to first, 5 to second, 5 to second), pushes)
    }

    @Test
    fun `only safe names reach the presentation and sensitive names fall back to a hint`() {
        val rejected = listOf(
            "https://private.example/sub?token=secret-value",
            "Work https://private.example/sub?key=secret-value",
            "private.example",
            "ss://encoded-credential@example",
            "user:password@private.example",
            "api_key=abcdef",
            "Password hunter2",
            "secret-key-829132",
            "Office sk-proj-abcdefghijklmnopqrstuvwxyz",
            "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9",
            "Host failed\nprivate runtime diagnostic",
            "Office\u202Eyaml",
            "https：／／private.example",
            "Safe name ".repeat(10) + "secret-value",
        )
        for (value in rejected) {
            val presentation = present(off(), profile = Result.success(profile(value)))
            assertNull("unsafe catalogue label was shown", presentation.profileName)
            assertEquals(R.string.widget_hint_ready, presentation.hint)
            assertEquals(AndroidAppWidgetAction.Connect, presentation.action)
        }
    }

    @Test
    fun `long profile names are bounded without splitting supplementary characters`() {
        val letter = "\uD801\uDC00"
        assertEquals(letter.repeat(39) + "…", safeWidgetProfileName(letter.repeat(100)))
        assertEquals("Travel ".repeat(5).trimEnd() + " Trav…", safeWidgetProfileName("Travel ".repeat(100)))
        assertEquals("Office 配置.yaml", safeWidgetProfileName("Office 配置.yaml"))
    }

    @Test
    fun `stale stopped widget refreshes all instances and only the displayed profile may start`() {
        val stopped = off()
        val office = profile("Office").toBuilder().setContentSha256("sha256:" + "a".repeat(64)).build()
        val travel = office.toBuilder().setId("travel").setSourceName("Travel").build()
        val edited = office.toBuilder().setContentSha256("sha256:" + "b".repeat(64)).build()
        val displayed = present(stopped, profile = Result.success(office)).toggleKey!!
        val updates = AndroidAppWidgetUpdates()
        for (current in listOf(travel, edited)) {
            val result = AndroidAppWidgetControl.click(displayed, stopped, { current }) { _, _ ->
                error("stale Start reached admission")
            }
            assertEquals(AndroidQuickSettingsTileToggleResult.NoChange(stopped.phase), result)
            val published = mutableListOf<Int>()
            var finished = false
            AndroidAppWidgetControl.finishClick(result, refreshAll = { finish ->
                updates.refresh(intArrayOf(3, 7), true, { present(stopped, profile = Result.success(current)) }) { id, view ->
                    assertEquals(current.sourceName, view.profileName)
                    assertFalse(view.toggleKey == displayed)
                    published.add(id)
                }
                assertFalse(finished)
                finish()
            }, openApp = { error("stale tap opened the app") }, finish = { finished = true })
            assertTrue(finished)
            assertEquals(listOf(3, 7), published)
        }
        val accepted = AndroidQuickSettingsTileToggleResult.Accepted(AndroidQuickSettingsTileDirection.Start, "start")
        assertEquals(accepted, AndroidAppWidgetControl.click(displayed, stopped, { office }) { _, profile ->
            assertEquals(office, profile)
            accepted
        })
    }

    private fun click(
        key: String,
        snapshot: AndroidQuickSettingsTileActionSnapshot,
        toggle: (AndroidQuickSettingsTileActionSnapshot) -> AndroidQuickSettingsTileToggleResult,
    ) = AndroidAppWidgetControl.click(key, snapshot, { profile("Office 配置.yaml") }) { current, _ -> toggle(current) }

    private fun assertSetup(presentation: AndroidAppWidgetPresentation, hint: Int) {
        assertEquals(R.string.widget_state_needs_setup, presentation.status)
        assertEquals(AndroidAppWidgetAction.Open, presentation.action)
        assertTrue(presentation.actionEnabled)
        assertEquals(hint, presentation.hint)
        assertNull(presentation.profileName)
        assertNull(presentation.toggleKey)
    }

    private fun present(
        snapshot: AndroidQuickSettingsTileActionSnapshot,
        readiness: AndroidQuickSettingsTileStartReadiness = AndroidQuickSettingsTileStartReadiness.Ready,
        profile: Result<ProfileSummary?> = Result.success(profile("Office 配置.yaml")),
    ) = AndroidAppWidgetControl.present(snapshot, readiness, profile)

    private fun key(snapshot: AndroidQuickSettingsTileActionSnapshot): String = checkNotNull(present(snapshot).toggleKey)

    private fun profile(name: String): ProfileSummary = ProfileSummary.newBuilder()
        .setId("private-profile-id")
        .setContentSha256("sha256:" + "a".repeat(64))
        .setSourceName(name)
        .setActive(true)
        .build()

    private fun coordinator(
        snapshot: AndroidQuickSettingsTileActionSnapshot,
        readiness: AndroidQuickSettingsTileStartReadiness = AndroidQuickSettingsTileStartReadiness.Ready,
        start: () -> AndroidQuickSettingsTileStartResult = { error("unexpected Start") },
        stop: (AndroidVpnNotificationStopTarget) -> AndroidVpnNotificationStopResult = { error("unexpected Stop") },
    ) = AndroidQuickSettingsTileToggleCoordinator(
        recoverAuthority = {},
        snapshots = { snapshot },
        readiness = { readiness },
        startAction = { start() },
        stopAction = AndroidQuickSettingsTileStopAction(stop),
    )

    private fun off(stopped: AndroidTunnelSessionCursor? = null) = AndroidQuickSettingsTileActionSnapshot(
        phase = AndroidQuickSettingsTilePhase.Off,
        startBaseline = AndroidQuickSettingsTileStartBaseline(AndroidHostStateVersion(LINEAGE, 1), stopped, false, 1),
    )

    private fun on(generation: Long = 1) = AndroidQuickSettingsTileActionSnapshot(
        phase = AndroidQuickSettingsTilePhase.On,
        stopTarget = AndroidVpnNotificationStopTarget.derive(LINEAGE, cursor(generation).ref),
    )

    private fun cursor(generation: Long) = AndroidTunnelSessionCursor(
        ref = AndroidTunnelSessionRef("1".repeat(64), generation),
        revision = 2,
        updatedUnixMs = 10,
    )

    private companion object {
        const val LINEAGE = "h1:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
    }
}
