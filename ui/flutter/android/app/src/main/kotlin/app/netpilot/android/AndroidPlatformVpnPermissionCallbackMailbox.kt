package app.netpilot.android

/**
 * Process-owned handoff for Android's one-shot VPN permission callback.
 *
 * Android may deliver `onActivityResult` to an Activity that is destroyed before its background
 * lifecycle worker can reach SQLite. The mailbox keeps that result bound to the complete durable
 * launch request, so a replacement Activity may adopt only the same request/session identity.
 */
internal class AndroidPlatformVpnPermissionCallbackMailbox {
    internal enum class CaptureResult {
        Buffered,
        Duplicate,
        RejectedConflict,
        Unmatched,
    }

    internal data class Pending(
        val request: AndroidActivityVpnPermissionLaunchRequest,
        val granted: Boolean,
    )

    private val lock = Any()
    private var launchedRequest: AndroidActivityVpnPermissionLaunchRequest? = null
    private var pending: Pending? = null
    private var wakeOwner: Any? = null
    private var wakePending: (() -> Unit)? = null

    fun bind(request: AndroidActivityVpnPermissionLaunchRequest) = synchronized(lock) {
        val current = launchedRequest
        check(current == null || current == request) {
            "another exact VPN permission launch is still process-owned"
        }
        launchedRequest = request
    }

    fun capture(
        requestCode: Int,
        granted: Boolean,
    ): CaptureResult = capture(requestCode, granted, expectedRequest = null)

    /** Cross-Activity delivery must retain the request actually owned by its source Activity. */
    fun captureExact(
        request: AndroidActivityVpnPermissionLaunchRequest,
        granted: Boolean,
    ): CaptureResult = capture(request.requestCode, granted, expectedRequest = request)

    private fun capture(
        requestCode: Int,
        granted: Boolean,
        expectedRequest: AndroidActivityVpnPermissionLaunchRequest?,
    ): CaptureResult {
        var wake: (() -> Unit)? = null
        val result = synchronized(lock) {
            val request = launchedRequest
                ?.takeIf { it.requestCode == requestCode && (expectedRequest == null || it == expectedRequest) }
                ?: return@synchronized CaptureResult.Unmatched
            val candidate = Pending(request, granted)
            val retained = pending
            when {
                retained == null -> {
                    pending = candidate
                    wake = wakePending
                    CaptureResult.Buffered
                }
                retained == candidate -> {
                    wake = wakePending
                    CaptureResult.Duplicate
                }
                else -> CaptureResult.RejectedConflict
            }
        }
        // The callback is retained before its current capability is notified. Never run a
        // coordinator/Registry callback while holding the mailbox lock.
        wake?.invoke()
        return result
    }

    /** Only the Registry's current attachment installs/removes this in-memory wake edge. */
    internal fun setWakeOwner(owner: Any, wake: () -> Unit): Boolean = synchronized(lock) {
        wakeOwner = owner
        wakePending = wake
        pending != null
    }

    internal fun clearWakeOwner(owner: Any) = synchronized(lock) {
        if (wakeOwner === owner) {
            wakeOwner = null
            wakePending = null
        }
    }

    /** Returns a callback only for the complete request identity currently owned by the Registry. */
    fun pendingExact(
        request: AndroidActivityVpnPermissionLaunchRequest,
    ): Pending? = synchronized(lock) {
        pending?.takeIf { it.request == request && launchedRequest == request }
    }

    fun complete(candidate: Pending): Boolean = synchronized(lock) {
        if (pending != candidate || launchedRequest != candidate.request) {
            false
        } else {
            pending = null
            true
        }
    }

    fun retire(request: AndroidActivityVpnPermissionLaunchRequest) = synchronized(lock) {
        if (launchedRequest == request) {
            launchedRequest = null
            pending = null
        }
    }

    internal fun resetForTests() = synchronized(lock) {
        launchedRequest = null
        pending = null
        wakeOwner = null
        wakePending = null
    }
}

/** One mailbox for the one process-owned durable VPN permission Registry. */
internal object AndroidNetpilotVpnPermissionCallbackMailbox {
    val instance = AndroidPlatformVpnPermissionCallbackMailbox()

    fun resetForTests() {
        instance.resetForTests()
    }
}
