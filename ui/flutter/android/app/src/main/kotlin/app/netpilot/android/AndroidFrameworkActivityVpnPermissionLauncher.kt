package app.netpilot.android

import android.app.Activity
import android.net.VpnService
import android.os.Looper

/** Android-framework adapter for the narrow Activity permission launch port. */
internal class AndroidFrameworkActivityVpnPermissionLauncher(
    private val activity: Activity,
) : AndroidActivityVpnPermissionLauncher {
    fun observeGrant(): AndroidActivityVpnPermissionGrantObservation {
        requireUsableMainThread()
        return if (VpnService.prepare(activity) == null) {
            AndroidActivityVpnPermissionGrantObservation.Granted
        } else {
            AndroidActivityVpnPermissionGrantObservation.PermissionRequired
        }
    }

    override fun launch(
        request: AndroidActivityVpnPermissionLaunchRequest,
    ): AndroidActivityVpnPermissionLaunchOutcome {
        requireUsableMainThread()
        val intent = VpnService.prepare(activity)
            ?: return AndroidActivityVpnPermissionLaunchOutcome.PermissionAlreadyGranted
        activity.startActivityForResult(intent, request.requestCode)
        return AndroidActivityVpnPermissionLaunchOutcome.Launched
    }

    private fun requireUsableMainThread() {
        if (Looper.myLooper() != Looper.getMainLooper()) {
            throw AndroidPlatformActivityVpnPermissionHandlerException(
                "VPN permission framework access must run on the main thread",
            )
        }
        if (activity.isFinishing || activity.isDestroyed) {
            throw AndroidPlatformActivityVpnPermissionHandlerException(
                "VPN permission framework Activity is no longer active",
            )
        }
    }
}
