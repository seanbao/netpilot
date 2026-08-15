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
    ): CaptureResult = synchronized(lock) {
        val request = launchedRequest
            ?.takeIf { it.requestCode == requestCode }
            ?: return@synchronized CaptureResult.Unmatched
        val candidate = Pending(request, granted)
        val retained = pending
        when {
            retained == null -> {
                pending = candidate
                CaptureResult.Buffered
            }
            retained == candidate -> CaptureResult.Duplicate
            else -> CaptureResult.RejectedConflict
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
    }
}

/** One mailbox for the one process-owned durable VPN permission Registry. */
internal object AndroidNetpilotVpnPermissionCallbackMailbox {
    val instance = AndroidPlatformVpnPermissionCallbackMailbox()

    fun resetForTests() {
        instance.resetForTests()
    }
}
