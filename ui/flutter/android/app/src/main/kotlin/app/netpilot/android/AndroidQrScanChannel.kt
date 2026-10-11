package app.netpilot.android

import android.app.Activity
import android.content.Intent
import io.flutter.plugin.common.BasicMessageChannel
import io.flutter.plugin.common.BinaryMessenger
import io.flutter.plugin.common.StandardMessageCodec

/** An explicit Flutter request owns one private Activity result and one in-memory reply. */
internal class AndroidQrScanChannel(private val activity: Activity, messenger: BinaryMessenger) : AutoCloseable {
    private val channel = BasicMessageChannel(messenger, "netpilot/android-subscription-qr.v1", StandardMessageCodec.INSTANCE)
    private var pending: BasicMessageChannel.Reply<Any>? = null

    init {
        channel.setMessageHandler { message, reply ->
            if ((message != "zh" && message != "en") || pending != null ||
                activity.isFinishing || !activity.hasWindowFocus()
            ) {
                reply.reply(null)
            } else {
                pending = reply
                @Suppress("DEPRECATION")
                val started = runCatching {
                    activity.startActivityForResult(
                        Intent(activity, AndroidQrScanActivity::class.java)
                            .putExtra(AndroidQrScanActivity.LANGUAGE, message == "zh"),
                        REQUEST_CODE,
                    )
                }.isSuccess
                if (!started) complete(null)
            }
        }
    }

    fun receive(resultCode: Int, data: Intent?) {
        val url = if (resultCode == Activity.RESULT_OK) data?.getStringExtra(AndroidQrScanActivity.URL) else null
        complete(url?.let {
            AndroidLaunchHandoff.Subscription(it, data?.getStringExtra(AndroidQrScanActivity.NAME)).eventPayload()
        })
    }

    private fun complete(result: Map<String, String?>?) {
        val reply = pending
        pending = null
        reply?.reply(result)
    }

    override fun close() {
        channel.setMessageHandler(null)
        complete(null)
    }

    companion object {
        const val REQUEST_CODE = 4206
    }
}
