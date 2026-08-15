package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Test

class AndroidTunnelSessionCanonicalPolicyTest {
    @Test
    fun `active session requires exact artifact digest and canonical runtime proof`() {
        val valid = activeSession()

        AndroidTunnelSessionCanonicalPolicy.validate(valid)
        assertEquals(
            requireNotNull(valid.configHash),
            AndroidTunnelSessionCanonicalPolicy.configHash(requireNotNull(valid.config)),
        )

        listOf(
            valid.copy(configHash = "f".repeat(64)),
            valid.copy(configCoreStateVersion = null),
            valid.copy(profileID = ""),
            valid.copy(clashPort = 65_536),
            valid.copy(
                runtimeApply = AndroidRuntimeApplyOutcome(
                    state = AndroidRuntimeApplyState.Applied,
                    targetCoreStateVersion = CORE_VERSION,
                    appliedCoreStateVersion = CORE_VERSION.copy(generation = 2),
                    error = "",
                ),
            ),
        ).forEach { invalid ->
            assertThrows(AndroidTunnelSessionCorruptException::class.java) {
                AndroidTunnelSessionCanonicalPolicy.validate(invalid)
            }
        }
    }

    @Test
    fun `stopped session cannot retain active artifact fields`() {
        val stopped = AndroidTunnelSession(
            phase = AndroidTunnelSessionPhase.Stopped,
            ref = AndroidTunnelSessionRef("a".repeat(64), 2),
            revision = 3,
            config = null,
            configHash = null,
            configCoreStateVersion = null,
            profileID = null,
            smartRouting = null,
            clashPort = null,
            updatedAt = 900,
        )

        AndroidTunnelSessionCanonicalPolicy.validate(stopped)
        assertThrows(AndroidTunnelSessionCorruptException::class.java) {
            AndroidTunnelSessionCanonicalPolicy.validate(stopped.copy(config = "{}"))
        }
    }

    private fun activeSession(): AndroidTunnelSession {
        val config = "{}"
        return AndroidTunnelSession(
            phase = AndroidTunnelSessionPhase.Active,
            ref = AndroidTunnelSessionRef("a".repeat(64), 2),
            revision = 3,
            config = config,
            configHash = AndroidTunnelSessionCanonicalPolicy.configHash(config),
            configCoreStateVersion = CORE_VERSION,
            profileID = "profile-1",
            smartRouting = true,
            clashPort = 39_100,
            updatedAt = 900,
            runtimeApply = AndroidRuntimeApplyOutcome.pending(CORE_VERSION),
        )
    }

    private companion object {
        val CORE_VERSION = AndroidCoreStateVersion("s1:${"b".repeat(32)}", 1)
    }
}
