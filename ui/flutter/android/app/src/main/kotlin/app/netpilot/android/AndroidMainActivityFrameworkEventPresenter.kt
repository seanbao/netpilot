package app.netpilot.android

/** Framework-event side effects owned by the Activity presentation boundary. */
internal interface AndroidMainActivityFrameworkEventSink {
    fun recordEvent(message: String)

    fun recordFailure(message: String, failure: Throwable? = null)
}

/**
 * Presents VPN-permission framework outcomes without acquiring process state or touching Android UI.
 *
 * The lifecycle coordinator remains the authority for generation and durable settlement. This
 * presenter owns only the observable event/status/log projection of those decisions.
 */
internal class AndroidMainActivityFrameworkEventPresenter(
    private val sink: AndroidMainActivityFrameworkEventSink,
) {
    fun present(admission: AndroidPlatformActivityVpnPermissionCallbackAdmission) {
        when (admission) {
            AndroidPlatformActivityVpnPermissionCallbackAdmission.Buffered ->
                sink.recordEvent("durable VPN permission callback buffered for background capture")
            AndroidPlatformActivityVpnPermissionCallbackAdmission.Duplicate ->
                sink.recordEvent("duplicate VPN permission callback already buffered")
            AndroidPlatformActivityVpnPermissionCallbackAdmission.RejectedConflict ->
                sink.recordFailure("conflicting VPN permission callback duplicate rejected")
            AndroidPlatformActivityVpnPermissionCallbackAdmission.RejectedStaleLifecycle ->
                sink.recordEvent("VPN permission callback targeted a stale Activity and was ignored")
        }
    }

    fun present(event: AndroidPlatformActivityVpnPermissionLifecycleEvent) {
        when (event) {
            is AndroidPlatformActivityVpnPermissionLifecycleEvent.Resume ->
                presentResume(event.stage, event.result)
            is AndroidPlatformActivityVpnPermissionLifecycleEvent.Callback ->
                presentCallback(event.result)
            is AndroidPlatformActivityVpnPermissionLifecycleEvent.Failure -> {
                val message = "durable VPN permission ${event.stage} failed: " +
                    (event.failure.message ?: event.failure.javaClass.simpleName)
                sink.recordFailure(message, event.failure)
            }
        }
    }

    private fun presentCallback(result: AndroidPlatformActivityVpnPermissionCallbackResult) {
        when (result) {
            AndroidPlatformActivityVpnPermissionCallbackResult.Unmatched ->
                sink.recordEvent("unmatched managed VPN permission callback ignored")
            AndroidPlatformActivityVpnPermissionCallbackResult.StaleAttachment ->
                sink.recordEvent("VPN permission callback targeted a stale Activity and was ignored")
            AndroidPlatformActivityVpnPermissionCallbackResult.DeferredDuplicate ->
                sink.recordEvent("duplicate VPN permission callback deferred while capture is active")
            AndroidPlatformActivityVpnPermissionCallbackResult.IgnoredCompletedDuplicate ->
                sink.recordEvent("completed VPN permission callback duplicate ignored")
            AndroidPlatformActivityVpnPermissionCallbackResult.RejectedConflictingDuplicate ->
                sink.recordFailure("conflicting VPN permission callback duplicate rejected")
            is AndroidPlatformActivityVpnPermissionCallbackResult.CaptureConflict ->
                sink.recordFailure("VPN permission callback lost its durable Authority fence")
            is AndroidPlatformActivityVpnPermissionCallbackResult.Settled ->
                sink.recordEvent("durable VPN permission callback settled")
        }
    }

    private fun presentResume(
        stage: String,
        result: AndroidPlatformActivityVpnPermissionResumeResult,
    ) {
        when (result) {
            AndroidPlatformActivityVpnPermissionResumeResult.StaleAttachment ->
                sink.recordEvent("stale VPN permission Activity resume ignored at $stage")
            AndroidPlatformActivityVpnPermissionResumeResult.Idle -> Unit
            is AndroidPlatformActivityVpnPermissionResumeResult.AwaitingCallback ->
                sink.recordEvent("durable VPN permission callback awaiting at $stage")
            is AndroidPlatformActivityVpnPermissionResumeResult.CallbackRetryPending ->
                sink.recordFailure("durable VPN permission callback retry remains pending at $stage")
            is AndroidPlatformActivityVpnPermissionResumeResult.Settled ->
                sink.recordEvent("durable VPN permission callback recovery settled at $stage")
        }
    }

    companion object {
        fun production(): AndroidMainActivityFrameworkEventPresenter =
            AndroidMainActivityFrameworkEventPresenter(
                object : AndroidMainActivityFrameworkEventSink {
                    override fun recordEvent(message: String) {
                        AndroidVpnProcessController.recordEvent(message)
                    }

                    override fun recordFailure(message: String, failure: Throwable?) {
                        AndroidVpnProcessController.recordEvent(message)
                        AndroidVpnProcessController.setStatus(AndroidVpnLifecycleStatus.Failed, message)
                        if (failure == null) {
                            NetpilotLog.e("NetpilotMain", message)
                        } else {
                            NetpilotLog.e("NetpilotMain", message, failure)
                        }
                    }
                },
            )
    }
}
