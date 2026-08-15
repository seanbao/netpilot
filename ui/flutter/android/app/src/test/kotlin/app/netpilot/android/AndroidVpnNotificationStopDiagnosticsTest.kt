package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Test

class AndroidVpnNotificationStopDiagnosticsTest {
    @Test
    fun observerReceivesExactIngressAndServiceOutcomeWithoutOwningExecution() {
        val events = mutableListOf<AndroidVpnNotificationStopDiagnosticEvent>()
        AndroidVpnNotificationStopDiagnostics.install(
            AndroidVpnNotificationStopDiagnosticReporter { event -> events += event },
        )
        val target = AndroidVpnNotificationStopTarget("nst1:${"1".repeat(64)}")
        AndroidVpnNotificationStopDiagnostics.receiverIngress(
            target = target,
            unixMs = 10,
            elapsedMs = 11,
        )
        val outcome = AndroidVpnNotificationStopResult.Staged(
            "m1:100:300100:${"2".repeat(32)}",
        )
        AndroidVpnNotificationStopDiagnostics.outcome(
            target = target,
            result = outcome,
            serviceStartID = 17,
            serviceOwnerGeneration = 5,
            unixMs = 12,
            elapsedMs = 13,
        )

        assertEquals(
            listOf(
                AndroidVpnNotificationStopDiagnosticEvent.ReceiverIngress(target, 10, 11),
                AndroidVpnNotificationStopDiagnosticEvent.Outcome(
                    target,
                    outcome,
                    17,
                    5,
                    12,
                    13,
                ),
            ),
            events,
        )
        AndroidVpnNotificationStopDiagnostics.install(
            AndroidVpnNotificationStopDiagnosticReporter { },
        )
    }

    @Test
    fun observerFailureCannotRejectIngressOrServiceOutcome() {
        AndroidVpnNotificationStopDiagnostics.install(
            AndroidVpnNotificationStopDiagnosticReporter { error("observer failed") },
        )
        val target = AndroidVpnNotificationStopTarget("nst1:${"3".repeat(64)}")
        AndroidVpnNotificationStopDiagnostics.receiverIngress(target, unixMs = 1, elapsedMs = 1)
        AndroidVpnNotificationStopDiagnostics.outcome(
            target,
            AndroidVpnNotificationStopResult.NoActiveTunnel,
            serviceStartID = 1,
            serviceOwnerGeneration = 1,
            unixMs = 2,
            elapsedMs = 2,
        )

        AndroidVpnNotificationStopDiagnostics.install(
            AndroidVpnNotificationStopDiagnosticReporter { },
        )
    }
}
