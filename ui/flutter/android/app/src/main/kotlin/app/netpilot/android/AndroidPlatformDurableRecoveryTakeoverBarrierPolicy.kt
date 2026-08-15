package app.netpilot.android

/** Scheduler action derived from one direct foreground-Service takeover terminal. */
internal enum class AndroidPlatformDurableRecoveryTakeoverBarrierAction {
    /** The Service accepted the takeover; durable Authority convergence owns release. */
    AwaitAuthorityTerminal,

    /** The bounded acknowledgement wait ended outcome-unknown; only the fixed barrier may expire. */
    CheckFixedExpiry,
}

/**
 * Separates a soft acknowledgement timeout from proof that the direct recovery path failed.
 *
 * A timeout or interrupt only bounds the requesting thread. The already launched Service may still
 * acknowledge and converge Authority later, so it must not open WorkManager ahead of the fixed
 * native-lease barrier. No single ticket terminal proves that the barrier generation has no other
 * running or late Service: capacity rejection proves another active ticket, while poisoned and
 * pre-action terminals may follow an earlier outcome-unknown launch. The only safe release proofs
 * are durable Authority convergence and the fixed monotonic expiry itself.
 */
internal object AndroidPlatformDurableRecoveryTakeoverBarrierPolicy {
    fun decide(
        terminalKind: AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind,
    ): AndroidPlatformDurableRecoveryTakeoverBarrierAction = when (terminalKind) {
        AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind.Acknowledged ->
            AndroidPlatformDurableRecoveryTakeoverBarrierAction.AwaitAuthorityTerminal
        AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind.NotAcknowledged,
        AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind.ActionFailedOutcomeUnknown,
        AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind.StartTimedOut,
        AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind
            .RunningDeadlineRejectedBeforeAction,
        AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind
            .RunningTimedOutOutcomeUnknown,
        AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind.OwnerPoisonedBeforeStart,
        AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind.RejectedCapacity,
        AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind.RejectedDeadlineLane,
        AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind.RejectedExecutionLane,
        AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind.RejectedOwnerPoisoned,
        AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind.RejectedOwnerClosed,
        AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind.ClosedBeforeStart,
        AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind.ClosedOutcomeUnknown,
        -> AndroidPlatformDurableRecoveryTakeoverBarrierAction.CheckFixedExpiry
    }
}
