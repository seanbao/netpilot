package app.netpilot.android

/**
 * Observer-only seam for destructive Android notification-Stop process-death evidence.
 *
 * Release builds retain the no-op reporter. A debug-only ContentProvider installs a reporter in
 * each cold default process before Android dispatches the notification receiver. Reporter failures
 * are deliberately swallowed: diagnostics can neither authorize nor prevent a durable Stop.
 */
internal fun interface AndroidVpnNotificationStopDiagnosticReporter {
    fun report(event: AndroidVpnNotificationStopDiagnosticEvent)
}

internal sealed interface AndroidVpnNotificationStopDiagnosticEvent {
    data class ReceiverIngress(
        val target: AndroidVpnNotificationStopTarget,
        val receivedUnixMs: Long,
        val receivedElapsedMs: Long,
    ) : AndroidVpnNotificationStopDiagnosticEvent

    /** Final Authority result produced after the exact target crosses the foreground Service. */
    data class Outcome(
        val target: AndroidVpnNotificationStopTarget,
        val result: AndroidVpnNotificationStopResult,
        val serviceStartID: Int,
        val serviceOwnerGeneration: Long,
        val recordedUnixMs: Long,
        val recordedElapsedMs: Long,
    ) : AndroidVpnNotificationStopDiagnosticEvent {
        init {
            require(serviceStartID > 0) { "notification Stop Service start ID is invalid" }
            require(serviceOwnerGeneration > 0) {
                "notification Stop Service owner generation is invalid"
            }
        }
    }
}

internal object AndroidVpnNotificationStopDiagnostics {
    @Volatile
    private var reporter = AndroidVpnNotificationStopDiagnosticReporter { }

    fun install(value: AndroidVpnNotificationStopDiagnosticReporter) {
        reporter = value
    }

    fun receiverIngress(
        target: AndroidVpnNotificationStopTarget,
        unixMs: Long = System.currentTimeMillis(),
        elapsedMs: Long,
    ) {
        report(
            AndroidVpnNotificationStopDiagnosticEvent.ReceiverIngress(
                target = target,
                receivedUnixMs = unixMs,
                receivedElapsedMs = elapsedMs,
            ),
        )
    }

    fun outcome(
        target: AndroidVpnNotificationStopTarget,
        result: AndroidVpnNotificationStopResult,
        serviceStartID: Int,
        serviceOwnerGeneration: Long,
        unixMs: Long = System.currentTimeMillis(),
        elapsedMs: Long,
    ) {
        report(
            AndroidVpnNotificationStopDiagnosticEvent.Outcome(
                target = target,
                result = result,
                serviceStartID = serviceStartID,
                serviceOwnerGeneration = serviceOwnerGeneration,
                recordedUnixMs = unixMs,
                recordedElapsedMs = elapsedMs,
            ),
        )
    }

    private fun report(event: AndroidVpnNotificationStopDiagnosticEvent) {
        runCatching { reporter.report(event) }
    }
}
