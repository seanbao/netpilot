package app.netpilot.android

import android.content.ContentResolver
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.os.CancellationSignal
import android.os.Handler
import android.os.Looper
import android.provider.OpenableColumns
import io.flutter.plugin.common.BinaryMessenger
import io.flutter.plugin.common.EventChannel
import java.io.InputStream
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicReference

/** In-memory UI events. Every inbox and EventSink access is on the main looper. */
internal class AndroidLaunchHandoffChannel : EventChannel.StreamHandler, AutoCloseable {
    private val handler = Handler(Looper.getMainLooper())
    private val inbox = AndroidLaunchHandoffInbox()
    private var channel: EventChannel? = null
    private var sink: EventChannel.EventSink? = null

    fun register(messenger: BinaryMessenger) {
        detach()
        channel = EventChannel(messenger, "netpilot/android-launch-handoffs.v1").also {
            it.setStreamHandler(this)
        }
    }

    fun handles(intent: Intent): Boolean =
        intent.action == Intent.ACTION_VIEW || intent.action == Intent.ACTION_SEND ||
            AndroidLaunchHandoff.Shortcut.fromAction(intent.action) != null

    fun receive(intent: Intent, resolver: ContentResolver) {
        val request = inbox.begin()
        val shortcut = AndroidLaunchHandoff.Shortcut.fromAction(intent.action)
        if (shortcut != null) {
            complete(request, shortcut)
            return
        }
        val data = intent.data
        if (intent.action == Intent.ACTION_VIEW && AndroidLaunchHandoffParser.isInstallScheme(data?.scheme)) {
            complete(request, AndroidLaunchHandoffParser.subscription(data.toString()))
            return
        }
        val source = yamlSource(intent)
        if (source == null) {
            complete(request, AndroidLaunchHandoff.Error.INVALID_FILE)
            return
        }
        readFile(request, resolver, source)
    }

    private fun yamlSource(intent: Intent): Uri? {
        val mimeType = intent.type
        if (mimeType != null && !AndroidLaunchHandoffParser.isYamlMimeType(mimeType)) return null
        val source = when (intent.action) {
            Intent.ACTION_VIEW -> intent.data
            Intent.ACTION_SEND -> if (mimeType != null) sharedUri(intent) else null
            else -> null
        }
        return source?.takeIf {
            it.scheme == ContentResolver.SCHEME_CONTENT && !it.authority.isNullOrBlank() &&
                it.toString().length <= AndroidLaunchHandoffParser.MAX_CONTENT_URI_LENGTH
        }
    }

    @Suppress("DEPRECATION")
    private fun sharedUri(intent: Intent): Uri? = try {
        val stream = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            intent.getParcelableExtra(Intent.EXTRA_STREAM, Uri::class.java)
        } else {
            intent.getParcelableExtra<Uri>(Intent.EXTRA_STREAM)
        }
        val clip = intent.clipData
        val clipUri = clip?.takeIf { it.itemCount == 1 }?.getItemAt(0)?.uri
        if ((clip != null && clip.itemCount != 1) ||
            (stream != null && clipUri != null && stream != clipUri)
        ) null else stream ?: clipUri
    } catch (_: RuntimeException) {
        null
    }

    private fun readFile(request: Long, resolver: ContentResolver, source: Uri) {
        val cancellation = CancellationSignal()
        val activeInput = AtomicReference<InputStream?>()
        val settled = AtomicBoolean(false)
        val started = fileReads.execute(
            timeoutMs = AndroidActivityRequestLimits.PROFILE_FILE_READ_TIMEOUT_MS,
            action = {
                val result = try {
                    val name = resolver.query(
                        source, arrayOf(OpenableColumns.DISPLAY_NAME), null, null, null, cancellation,
                    )?.use { if (it.moveToFirst()) it.getString(0) else null }
                    val sourceName = AndroidLaunchHandoffParser.yamlName(name ?: source.lastPathSegment)
                        ?: throw AndroidProfileFileSourceInvalidException("profile file must have a YAML extension")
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
                    AndroidLaunchHandoff.YamlFile(sourceName, AndroidLaunchHandoffParser.readYaml(input))
                } catch (_: AndroidLaunchYamlTooLargeException) {
                    AndroidLaunchHandoff.Error.FILE_TOO_LARGE
                } catch (_: AndroidProfileFileSourceInvalidException) {
                    AndroidLaunchHandoff.Error.INVALID_FILE
                } catch (_: Exception) {
                    AndroidLaunchHandoff.Error.FILE_UNREADABLE
                } finally {
                    runCatching { activeInput.getAndSet(null)?.close() }
                }
                if (settled.compareAndSet(false, true)) handler.post { complete(request, result) }
            },
            commitTimeout = {
                if (settled.compareAndSet(false, true)) {
                    handler.post { complete(request, AndroidLaunchHandoff.Error.FILE_UNREADABLE) }
                }
            },
            onTimeout = {
                runCatching(cancellation::cancel)
                runCatching { activeInput.getAndSet(null)?.close() }
            },
        )
        if (!started) complete(request, AndroidLaunchHandoff.Error.FILE_UNREADABLE)
    }

    private fun complete(request: Long, handoff: AndroidLaunchHandoff) {
        inbox.complete(request, handoff)
        deliverPending()
    }

    private fun deliverPending() {
        val listener = sink ?: return
        val handoff = inbox.take() ?: return
        listener.success(handoff.eventPayload())
    }

    override fun onListen(arguments: Any?, events: EventChannel.EventSink?) {
        sink = events
        deliverPending()
    }

    override fun onCancel(arguments: Any?) {
        sink = null
    }

    fun detach() {
        channel?.setStreamHandler(null)
        channel = null
        sink = null
    }

    override fun close() {
        detach()
        inbox.clear()
    }

    private companion object {
        val fileReads by lazy { AndroidBoundedProfileFileReadExecutor() }
    }
}
