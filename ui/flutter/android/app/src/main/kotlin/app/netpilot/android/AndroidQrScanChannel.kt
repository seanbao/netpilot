package app.netpilot.android

import android.app.Activity
import android.content.Intent
import java.util.UUID
import io.flutter.plugin.common.BasicMessageChannel
import io.flutter.plugin.common.BinaryMessenger
import io.flutter.plugin.common.StandardMessageCodec

/** Main-thread state. Only the opaque request token enters Activity saved state. */
internal class AndroidQrScanHandoff(var token: String? = null) {
    private var reply: ((AndroidLaunchHandoff.Subscription?) -> Unit)? = null

    fun begin(complete: (AndroidLaunchHandoff.Subscription?) -> Unit): String? {
        if (token != null) return null
        reply = complete
        return UUID.randomUUID().toString().also { token = it }
    }

    fun detach() {
        val old = reply
        reply = null
        old?.invoke(null)
    }

    fun finish(
        request: String?,
        result: AndroidLaunchHandoff.Subscription?,
        recovered: (AndroidLaunchHandoff.Subscription) -> Unit,
    ) {
        if (request == null || request != token) return
        token = null
        val waiting = reply
        reply = null
        if (waiting != null) waiting(result) else if (result != null) recovered(result)
    }

    fun receive(resultCode: Int, data: Intent?, recovered: (AndroidLaunchHandoff.Subscription) -> Unit) {
        if (resultCode != Activity.RESULT_OK) {
            finish(token, null, recovered)
            return
        }
        val url = data?.getStringExtra(AndroidQrScanActivity.URL)
        val subscription = url?.let(AndroidLaunchHandoffParser::scannedSubscription) as? AndroidLaunchHandoff.Subscription
        finish(data?.getStringExtra(REQUEST), subscription?.let {
            AndroidLaunchHandoff.Subscription(it.url, data.getStringExtra(AndroidQrScanActivity.NAME))
        }, recovered)
    }

    companion object { const val REQUEST = "netpilot.qrScanRequest" }
}

internal class AndroidQrScanChannel(private val activity: Activity, messenger: BinaryMessenger,
    private val handoff: AndroidQrScanHandoff) : AutoCloseable {
    private val channel = BasicMessageChannel(messenger, "netpilot/android-subscription-qr.v1", StandardMessageCodec.INSTANCE)

    init {
        channel.setMessageHandler { message, reply ->
            if ((message != "zh" && message != "en") || activity.isFinishing || !activity.hasWindowFocus()) {
                reply.reply(null)
            } else {
                val token = handoff.begin { reply.reply(it?.eventPayload()) }
                if (token == null) {
                    reply.reply(null)
                    return@setMessageHandler
                }
                @Suppress("DEPRECATION")
                val started = runCatching {
                    activity.startActivityForResult(
                        Intent(activity, AndroidQrScanActivity::class.java)
                            .putExtra(AndroidQrScanHandoff.REQUEST, token)
                            .putExtra(AndroidQrScanActivity.LANGUAGE, message == "zh"),
                        REQUEST_CODE,
                    )
                }.isSuccess
                if (!started) handoff.finish(token, null) {}
            }
        }
    }

    override fun close() {
        channel.setMessageHandler(null)
        handoff.detach()
    }

    companion object { const val REQUEST_CODE = 4206 }
}
