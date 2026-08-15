package app.netpilot.android

import io.flutter.plugin.common.BasicMessageChannel
import io.flutter.plugin.common.BinaryCodec
import io.flutter.plugin.common.BinaryMessenger
import java.nio.ByteBuffer
import java.util.concurrent.atomic.AtomicBoolean

internal class AndroidControlV1Registration(
    internal val channel: BasicMessageChannel<ByteBuffer>,
    private val coordinator: AndroidControlV1HostCoordinator,
) : AutoCloseable {
    private val closed = AtomicBoolean(false)

    override fun close() {
        if (!closed.compareAndSet(false, true)) {
            return
        }
        channel.setMessageHandler(null)
        coordinator.close()
    }
}

internal object AndroidControlV1Registrar {
    const val CHANNEL = "netpilot/control.v1"

    /** The eventual MainActivity integration is one call to this method. */
    fun register(
        messenger: BinaryMessenger,
        dispatcher: AndroidControlV1Dispatcher,
        coordinator: AndroidControlV1HostCoordinator = AndroidControlV1HostCoordinator(dispatcher),
    ): AndroidControlV1Registration = registerCoordinator(messenger, coordinator)

    /** Registers without evaluating the platform-state/provider graph on the Activity thread. */
    fun registerDeferred(
        messenger: BinaryMessenger,
        dispatcherLoader: () -> AndroidControlV1Dispatcher,
        bootstrapFailureReporter: (Throwable) -> Unit = {},
    ): AndroidControlV1Registration = registerCoordinator(
        messenger,
        AndroidControlV1HostCoordinator(
            deferredDispatcherLoader = dispatcherLoader,
            bootstrapFailureReporter = bootstrapFailureReporter,
        ),
    )

    private fun registerCoordinator(
        messenger: BinaryMessenger,
        coordinator: AndroidControlV1HostCoordinator,
    ): AndroidControlV1Registration {
        val taskQueue = messenger.makeBackgroundTaskQueue(
            BinaryMessenger.TaskQueueOptions().setIsSerial(true),
        )
        val channel = BasicMessageChannel(messenger, CHANNEL, BinaryCodec.INSTANCE, taskQueue)
        channel.setMessageHandler { message, reply ->
            val request = message?.toByteArray()
            try {
                coordinator.submit(request) { response ->
                    // HostCoordinator owns and scrubs response after this synchronous copy. The
                    // direct buffer is then owned by Flutter's BinaryMessenger.
                    reply.reply(response.toReplyBuffer())
                }
            } finally {
                // submit takes its own process-owned copy before returning.
                request?.fill(0)
            }
        }
        return AndroidControlV1Registration(channel, coordinator)
    }

    private fun ByteBuffer.toByteArray(): ByteArray {
        val source = duplicate()
        val bytes = ByteArray(source.remaining())
        source.get(bytes)
        return bytes
    }

    private fun ByteArray.toReplyBuffer(): ByteBuffer =
        ByteBuffer.allocateDirect(size).apply {
            put(this@toReplyBuffer)
        }
}
