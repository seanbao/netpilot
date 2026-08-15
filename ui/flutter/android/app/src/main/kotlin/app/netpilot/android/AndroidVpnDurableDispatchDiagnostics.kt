package app.netpilot.android

internal enum class AndroidVpnDurableDispatchStage(val wireValue: String) {
    ActorEntered("actor_entered"),
    AuthorityRuntimeAcquired("authority_runtime_acquired"),
    AuthoritySnapshotRead("authority_snapshot_read"),
    LedgerAttached("ledger_attached"),
    ForegroundPublished("foreground_published"),
    ExecutorSubmit("executor_submit"),
    ExecutorStarted("executor_started"),
    NativeDispatchBegin("native_dispatch_begin"),
    NativeDispatchTerminal("native_dispatch_terminal"),
    CommandExecutorTerminal("command_executor_terminal"),
    ResultPublishRequested("result_publish_requested"),
    ResultPublishActorEntered("result_publish_actor_entered"),
    ResultPublishCompleted("result_publish_completed"),
}

internal class AndroidVpnDurableDispatchDiagnostics(
    private val recordEvent: (String) -> Unit,
) {
    fun stage(stage: AndroidVpnDurableDispatchStage) {
        recordEvent("durable-dispatch stage=${stage.wireValue}")
    }

    fun <T> observeNativeDispatch(execute: () -> T): T {
        stage(AndroidVpnDurableDispatchStage.NativeDispatchBegin)
        return try {
            execute()
        } finally {
            stage(AndroidVpnDurableDispatchStage.NativeDispatchTerminal)
        }
    }
}
