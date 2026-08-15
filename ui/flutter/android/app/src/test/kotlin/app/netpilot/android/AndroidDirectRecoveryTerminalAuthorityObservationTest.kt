package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertSame
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidDirectRecoveryTerminalAuthorityObservationTest {
    @Test
    fun `all terminal native obligations resolve the direct recovery barrier`() {
        val failures = mutableListOf<Throwable>()

        val converged = directRecoveryNativeAuthorityConverged(
            readObligations = {
                listOf(
                    obligation(
                        kind = AndroidHostCommandEffectKind.StartNativeTunnel,
                        state = AndroidHostCommandEffectState.Succeeded,
                    ),
                    obligation(
                        kind = AndroidHostCommandEffectKind.StopNativeTunnel,
                        state = AndroidHostCommandEffectState.FailedTerminal,
                    ),
                )
            },
            reportReadFailure = failures::add,
        )

        assertTrue(converged)
        assertTrue(failures.isEmpty())
    }

    @Test
    fun `non terminal native obligation keeps the barrier closed`() {
        val converged = directRecoveryNativeAuthorityConverged(
            readObligations = {
                listOf(
                    obligation(
                        kind = AndroidHostCommandEffectKind.ReloadNativeTunnel,
                        state = AndroidHostCommandEffectState.Ready,
                    ),
                )
            },
            reportReadFailure = { throw AssertionError("unexpected diagnostic") },
        )

        assertFalse(converged)
    }

    @Test
    fun `Authority read failure is diagnosed and remains fail closed`() {
        val failure = IllegalStateException("sqlite snapshot unavailable")
        var reported: Throwable? = null

        val converged = directRecoveryNativeAuthorityConverged(
            readObligations = { throw failure },
            reportReadFailure = { reported = it },
        )

        assertFalse(converged)
        assertSame(failure, reported)
    }

    @Test
    fun `diagnostic sink failure cannot open the barrier`() {
        var reports = 0

        val converged = directRecoveryNativeAuthorityConverged(
            readObligations = { throw IllegalArgumentException("corrupt Authority") },
            reportReadFailure = {
                reports += 1
                throw IllegalStateException("logger unavailable")
            },
        )

        assertFalse(converged)
        assertEquals(1, reports)
    }

    private fun obligation(
        kind: AndroidHostCommandEffectKind,
        state: AndroidHostCommandEffectState,
    ) = AndroidPlatformDurableRecoveryObligation(
        effectID = "e1:${"1".repeat(32)}",
        kind = kind,
        state = state,
        attempt = 1,
    )
}
