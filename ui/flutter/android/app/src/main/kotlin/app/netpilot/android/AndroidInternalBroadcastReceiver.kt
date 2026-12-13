package app.netpilot.android

import android.content.BroadcastReceiver
import android.content.Context
import android.content.IntentFilter
import android.os.Build
import androidx.annotation.ChecksSdkIntAtLeast

@ChecksSdkIntAtLeast(api = Build.VERSION_CODES.TIRAMISU, lambda = 2)
internal inline fun registerInternalReceiver(
    sdk: Int, legacy: () -> Unit, flagged: (Int) -> Unit,
) {
    if (sdk >= Build.VERSION_CODES.TIRAMISU) flagged(Context.RECEIVER_NOT_EXPORTED) else legacy()
}

internal fun Context.registerInternalReceiver(receiver: BroadcastReceiver, filter: IntentFilter) {
    registerInternalReceiver(Build.VERSION.SDK_INT, { registerReceiver(receiver, filter) },
        { flags -> registerReceiver(receiver, filter, flags) })
}
