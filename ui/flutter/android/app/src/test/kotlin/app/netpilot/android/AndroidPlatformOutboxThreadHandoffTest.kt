package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertSame
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidPlatformOutboxThreadHandoffTest {
    @Test
    fun `handoff transfers only the framework launcher and rechecks lifecycle eligibility`() {
        val calls = mutableListOf<String>()
        var eligible = true
        val launcher = AndroidPlatformThreadHandoffVpnPermissionLauncher(
            delegate = AndroidActivityVpnPermissionLauncher { request ->
                calls += "framework:${request.requestCode}"
                AndroidActivityVpnPermissionLaunchOutcome.Launched
            },
            handoff = AndroidPlatformOutboxThreadHandoff { action ->
                calls += "handoff-enter"
                action()
                calls += "handoff-exit"
            },
            launchEligible = {
                calls += "eligibility"
                eligible
            },
        )

        assertEquals(
            AndroidActivityVpnPermissionLaunchOutcome.Launched,
            launcher.launch(request()),
        )

        assertEquals(
            listOf(
                "handoff-enter",
                "eligibility",
                "framework:$REQUEST_CODE",
                "handoff-exit",
            ),
            calls,
        )

        eligible = false
        assertThrows(AndroidPlatformActivityVpnPermissionHandlerException::class.java) {
            launcher.launch(request())
        }
        assertEquals(1, calls.count { it.startsWith("framework:") })
    }

    @Test
    fun `handoff rejection and delegate failure preserve exact exceptions`() {
        var delegateCalled = false
        val rejection = IllegalStateException("platform thread unavailable")
        val rejected = AndroidPlatformThreadHandoffVpnPermissionLauncher(
            delegate = AndroidActivityVpnPermissionLauncher {
                delegateCalled = true
                AndroidActivityVpnPermissionLaunchOutcome.Launched
            },
            handoff = AndroidPlatformOutboxThreadHandoff { throw rejection },
        )

        assertSame(
            rejection,
            assertThrows(IllegalStateException::class.java) { rejected.launch(request()) },
        )
        assertFalse(delegateCalled)

        val failure = IllegalArgumentException("framework launch rejected")
        val failed = AndroidPlatformThreadHandoffVpnPermissionLauncher(
            delegate = AndroidActivityVpnPermissionLauncher { throw failure },
            handoff = AndroidPlatformOutboxThreadHandoff { it() },
        )
        assertSame(
            failure,
            assertThrows(IllegalArgumentException::class.java) { failed.launch(request()) },
        )
    }

    private fun request() = AndroidActivityVpnPermissionLaunchRequest(
        requestCode = REQUEST_CODE,
        sessionRef = AndroidTunnelSessionRef("1".repeat(64), 1),
        requestedAt = NOW,
        hostStateVersion = AndroidHostStateVersion("h1:${"2".repeat(32)}", 1),
    )

    private companion object {
        const val NOW = 50_000L
        const val REQUEST_CODE = 0x5001
    }
}
