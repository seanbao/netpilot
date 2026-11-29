package app.netpilot.android

import android.content.ContentResolver
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.os.CancellationSignal
import android.os.Handler
import android.os.Looper
import android.provider.OpenableColumns
import io.flutter.plugin.common.BasicMessageChannel
import io.flutter.plugin.common.BinaryMessenger
import io.flutter.plugin.common.EventChannel
import io.flutter.plugin.common.StandardMessageCodec
import java.io.InputStream
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicReference

/** In-memory UI events. Every inbox and EventSink access is on the main looper. */
internal class AndroidLaunchHandoffChannel(
    val inbox: AndroidLaunchHandoffInbox,
) : EventChannel.StreamHandler, AutoCloseable {
    private val handler = Handler(Looper.getMainLooper())
    private var channel: EventChannel? = null
    private var receipts: BasicMessageChannel<Any>? = null

    fun register(messenger: BinaryMessenger) {
        detach()
        val acknowledgement = BasicMessageChannel(
            messenger, "netpilot/android-launch-handoff-ack.v1", StandardMessageCodec.INSTANCE,
        )
        receipts = acknowledgement
        acknowledgement.setMessageHandler { message, reply ->
            val id = when (message) {
                is Long -> message
                is Int -> message.toLong()
                else -> null
            }
            reply.reply(receipts === acknowledgement && id != null && inbox.acknowledge(id))
        }
        channel = EventChannel(messenger, "netpilot/android-launch-handoffs.v1").also {
            it.setStreamHandler(this)
        }
    }

    fun handles(intent: Intent): Boolean =
        intent.action == Intent.ACTION_VIEW || intent.action == Intent.ACTION_SEND ||
            intent.action == AndroidLaunchHandoffParser.SUBSCRIPTION_REVIEW || AndroidLaunchHandoff.Shortcut.fromAction(intent.action) != null

    fun receive(intent: Intent, resolver: ContentResolver) {
        if (intent.action == AndroidLaunchHandoffParser.SUBSCRIPTION_REVIEW) {
            val review = runCatching { AndroidLaunchHandoffParser.subscriptionReview(
                intent.getStringExtra("profileId"), intent.getStringExtra("sourceId"),
                intent.getStringExtra("urlSha256"), intent.dataString) }.getOrNull() ?: return
            inbox.complete(inbox.begin(), review)
            return
        }
        val request = inbox.begin()
        val shortcut = AndroidLaunchHandoff.Shortcut.fromAction(intent.action)
        if (shortcut != null) {
            inbox.complete(request, shortcut)
            return
        }
        val data = intent.data
        if (intent.action == Intent.ACTION_VIEW && AndroidLaunchHandoffParser.isInstallScheme(data?.scheme)) {
            inbox.complete(request, AndroidLaunchHandoffParser.subscription(data.toString()))
            return
        }
        val file = try {
            if (intent.action == Intent.ACTION_SEND) sharedFile(intent) else data?.let { HandoffFile(it, false) }
        } catch (_: RuntimeException) {
            inbox.complete(request, AndroidLaunchHandoff.Error.INVALID_FILE)
            return
        }
        val source = file?.uri
        if (source != null && (
                source.scheme != ContentResolver.SCHEME_CONTENT || source.authority.isNullOrBlank() ||
                    source.toString().length > AndroidLaunchHandoffParser.MAX_CONTENT_URI_LENGTH
                )
        ) {
            inbox.complete(request, AndroidLaunchHandoff.Error.INVALID_FILE)
            return
        }
        receiveContent(
            intent.action, intent.type,
            readFile = file?.let { candidate ->
                { readFile(request, resolver, candidate) { sharedText(intent::getCharSequenceExtra) } }
            },
            textExtra = intent::getCharSequenceExtra,
            deliver = { inbox.complete(request, it) },
        )
    }

    @Suppress("DEPRECATION")
    private fun sharedFile(intent: Intent): HandoffFile<Uri>? {
        val stream = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            intent.getParcelableExtra(Intent.EXTRA_STREAM, Uri::class.java)
        } else {
            intent.getParcelableExtra<Uri>(Intent.EXTRA_STREAM)
        }
        val clip = intent.clipData
        return selectSharedFile(intent.type, intent.hasExtra(Intent.EXTRA_STREAM), stream,
            clip?.itemCount, clip?.takeIf { it.itemCount == 1 }?.getItemAt(0)?.uri)
    }

    private fun readFile(
        request: Long, resolver: ContentResolver, file: HandoffFile<Uri>, text: () -> AndroidLaunchHandoff,
    ) {
        val source = file.uri
        val cancellation = CancellationSignal()
        val activeInput = AtomicReference<InputStream?>()
        val settled = AtomicBoolean(false)
        val started = fileReads.execute(
            timeoutMs = AndroidActivityRequestLimits.PROFILE_FILE_READ_TIMEOUT_MS,
            action = {
                val result = try {
                    val name = try {
                        resolver.query(source, arrayOf(OpenableColumns.DISPLAY_NAME), null, null, null, cancellation)
                            ?.use { if (it.moveToFirst()) it.getString(0) else null }
                    } catch (error: RuntimeException) {
                        if (!file.mayBeTextPreview) throw error
                        cancellation.throwIfCanceled()
                        null // A preview provider may omit access to its display name.
                    }
                    file.read(name ?: source.lastPathSegment, text) {
                        cancellation.throwIfCanceled()
                        val descriptor = resolver.openAssetFileDescriptor(source, "r", cancellation)
                            ?: throw AndroidProfileFilePermissionDeniedException()
                        val input = try {
                            descriptor.createInputStream()
                        } catch (error: Exception) {
                            runCatching(descriptor::close)
                            throw error
                        }
                        activeInput.set(input)
                        cancellation.throwIfCanceled()
                        AndroidLaunchHandoffParser.readYaml(input)
                    }
                } catch (_: Exception) {
                    AndroidLaunchHandoff.Error.FILE_UNREADABLE
                } finally {
                    runCatching { activeInput.getAndSet(null)?.close() }
                }
                if (settled.compareAndSet(false, true)) handler.post { inbox.complete(request, result) }
            },
            commitTimeout = {
                if (settled.compareAndSet(false, true)) {
                    handler.post { inbox.complete(request, AndroidLaunchHandoff.Error.FILE_UNREADABLE) }
                }
            },
            onTimeout = {
                runCatching(cancellation::cancel)
                runCatching { activeInput.getAndSet(null)?.close() }
            },
        )
        if (!started) inbox.complete(request, AndroidLaunchHandoff.Error.FILE_UNREADABLE)
    }

    override fun onListen(arguments: Any?, events: EventChannel.EventSink?) {
        inbox.listen(events?.let { it::success })
    }

    override fun onCancel(arguments: Any?) {
        inbox.listen(null)
    }

    fun detach() {
        receipts?.setMessageHandler(null)
        receipts = null
        channel?.setStreamHandler(null)
        channel = null
        inbox.listen(null)
    }

    override fun close() {
        detach()
        inbox.clear()
    }

    companion object {
        private val fileReads by lazy { AndroidBoundedProfileFileReadExecutor() }

        internal fun <T> selectSharedFile(
            mime: String?, explicit: Boolean, stream: T?, clipCount: Int?, clipUri: T?,
        ): HandoffFile<T>? {
            val preview = !explicit && mime?.let(AndroidLaunchHandoffParser::baseMimeType) == "text/plain"
            if (preview && clipCount != 1) return null
            require(clipCount == null || clipCount == 1)
            if (explicit) {
                require(stream != null && (clipUri == null || stream == clipUri))
                return HandoffFile(stream, false)
            }
            return clipUri?.let { HandoffFile(it, preview) }
        }

        internal fun sharedText(textExtra: (String) -> CharSequence?): AndroidLaunchHandoff {
            val text = try {
                textExtra(Intent.EXTRA_TEXT)
                    ?.takeIf { it.length <= AndroidLaunchHandoffParser.MAX_INSTALL_LINK_LENGTH }
                    ?.toString()
            } catch (_: RuntimeException) {
                null
            }
            return text?.let(AndroidLaunchHandoffParser::sharedSubscriptionText)
                ?: AndroidLaunchHandoff.Error.INVALID_SUBSCRIPTION
        }

        internal fun receiveContent(
            action: String?, mimeType: String?, readFile: (() -> Unit)?,
            textExtra: (String) -> CharSequence?, deliver: (AndroidLaunchHandoff) -> Unit,
        ) {
            val viewing = action == Intent.ACTION_VIEW
            val supportedType = mimeType?.let(AndroidLaunchHandoffParser::isYamlMimeType) ?: viewing
            when {
                (!viewing && action != Intent.ACTION_SEND) || !supportedType ->
                    deliver(AndroidLaunchHandoff.Error.INVALID_FILE)
                readFile != null -> readFile()
                !viewing && mimeType != null && AndroidLaunchHandoffParser.baseMimeType(mimeType) == "text/plain" ->
                    deliver(sharedText(textExtra))
                else -> deliver(AndroidLaunchHandoff.Error.INVALID_FILE)
            }
        }
    }
}

internal data class HandoffFile<T>(val uri: T, val mayBeTextPreview: Boolean) {
    fun read(name: String?, text: () -> AndroidLaunchHandoff, content: () -> String): AndroidLaunchHandoff {
        val file = AndroidLaunchHandoffParser.yamlFile(name, content)
        return if (mayBeTextPreview && file == AndroidLaunchHandoff.Error.INVALID_FILE) text() else file
    }
}
