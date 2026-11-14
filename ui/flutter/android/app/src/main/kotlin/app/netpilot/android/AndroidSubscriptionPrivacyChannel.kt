package app.netpilot.android

import android.app.Activity
import android.content.ClipData
import android.content.ClipDescription
import android.content.ClipboardManager
import android.os.Build
import android.os.PersistableBundle
import android.view.WindowManager.LayoutParams.FLAG_SECURE
import io.flutter.plugin.common.BasicMessageChannel
import io.flutter.plugin.common.BinaryMessenger
import io.flutter.plugin.common.StandardMessageCodec

/** Clipboard and window operations run on the platform channel's main looper. */
internal class AndroidSubscriptionPrivacyChannel(private val activity: Activity, messenger: BinaryMessenger) : AutoCloseable {
    private val channel = BasicMessageChannel(messenger, "netpilot/android-subscription-privacy", StandardMessageCodec.INSTANCE)
    private var dialogs = 0
    private var ownsFlag = false

    init {
        channel.setMessageHandler { message, reply ->
            val request = message as? List<*>
            val value = request?.getOrNull(1)
            reply.reply(when (request?.firstOrNull()) {
                "copySensitive" -> if (value is String && Build.VERSION.SDK_INT >= 33) {
                    runCatching {
                        val clip = ClipData.newPlainText("", value)
                        clip.description.extras = PersistableBundle().apply {
                            putBoolean(ClipDescription.EXTRA_IS_SENSITIVE, true)
                        }
                        activity.getSystemService(ClipboardManager::class.java).setPrimaryClip(clip)
                        true
                    }.getOrElse { "denied" }
                } else false
                "secureWindow" -> if (value is Boolean) {
                    if (value) {
                        if (dialogs++ == 0 && activity.window.attributes.flags and FLAG_SECURE == 0) {
                            activity.window.addFlags(FLAG_SECURE)
                            ownsFlag = true
                        }
                    } else if (dialogs > 0 && --dialogs == 0) {
                        restoreWindow()
                    }
                    true
                } else false
                else -> null
            })
        }
    }

    private fun restoreWindow() {
        if (ownsFlag) activity.window.clearFlags(FLAG_SECURE)
        ownsFlag = false
    }

    override fun close() {
        channel.setMessageHandler(null)
        dialogs = 0
        restoreWindow()
    }
}
