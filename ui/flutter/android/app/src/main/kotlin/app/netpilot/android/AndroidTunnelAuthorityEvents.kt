package app.netpilot.android

import android.os.Handler
import android.os.Looper
import io.flutter.plugin.common.BinaryMessenger
import io.flutter.plugin.common.EventChannel
import java.util.concurrent.CopyOnWriteArraySet
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicLong
import java.util.concurrent.atomic.AtomicReference

/** Opaque presentation invalidation; consumers must perform a typed Host status read. */
internal fun interface AndroidTunnelAuthorityEventListener {
    fun published(sequence: Long)
}

/**
 * Process-wide fan-out for durable Host Authority publications.
 *
 * The monotonically increasing value is only a missed-event fence. It deliberately carries no
 * tunnel state, session identity, or command outcome, so Flutter cannot turn this hint into a
 * second lifecycle authority.
 */
internal class AndroidTunnelAuthorityEventHub {
    private val sequence = AtomicLong(0)
    private val listeners = CopyOnWriteArraySet<AndroidTunnelAuthorityEventListener>()

    fun publishHint() {
        val published = sequence.updateAndGet { current ->
            if (current == Long.MAX_VALUE) 0 else current + 1
        }
        listeners.forEach { listener ->
            runCatching { listener.published(published) }
        }
    }

    fun subscribe(listener: AndroidTunnelAuthorityEventListener): AutoCloseable {
        listeners.add(listener)
        try {
            listener.published(sequence.get())
        } catch (failure: Throwable) {
            listeners.remove(listener)
            throw failure
        }
        return AutoCloseable { listeners.remove(listener) }
    }
}

internal object AndroidTunnelAuthorityEvents {
    val hub = AndroidTunnelAuthorityEventHub()
}

/** Runs all non-authoritative presentation observers before reporting their combined failure. */
internal class AndroidCompositePlatformStateAuthorityPublicationObserver(
    private vararg val observers: AndroidPlatformStateAuthorityPublicationObserver,
) : AndroidPlatformStateAuthorityPublicationObserver {
    override fun published(authority: AndroidPlatformStateAuthority) {
        var firstFailure: Throwable? = null
        observers.forEach { observer ->
            try {
                observer.published(authority)
            } catch (failure: Throwable) {
                if (firstFailure == null) {
                    firstFailure = failure
                } else if (firstFailure !== failure) {
                    firstFailure.addSuppressed(failure)
                }
            }
        }
        firstFailure?.let { throw it }
    }
}

internal fun interface AndroidTunnelAuthorityEventMainThreadPoster {
    fun post(action: () -> Unit): Boolean
}

/** One Flutter-engine subscription with exact listen/cancel ownership. */
internal class AndroidTunnelAuthorityEventStream(
    private val hub: AndroidTunnelAuthorityEventHub,
    private val mainThreadPoster: AndroidTunnelAuthorityEventMainThreadPoster,
) : EventChannel.StreamHandler, AutoCloseable {
    private val ownerGeneration = AtomicLong(0)
    private val sink = AtomicReference<EventChannel.EventSink?>()
    private var subscription: AutoCloseable? = null

    @Synchronized
    override fun onListen(arguments: Any?, events: EventChannel.EventSink?) {
        detachCurrent()
        if (events == null) return
        val owner = ownerGeneration.incrementAndGet()
        sink.set(events)
        subscription = hub.subscribe(
            AndroidTunnelAuthorityEventListener { sequence ->
                mainThreadPoster.post {
                    if (ownerGeneration.get() == owner) {
                        runCatching { sink.get()?.success(sequence) }
                    }
                }
            },
        )
    }

    @Synchronized
    override fun onCancel(arguments: Any?) {
        detachCurrent()
    }

    @Synchronized
    override fun close() {
        detachCurrent()
    }

    private fun detachCurrent() {
        ownerGeneration.incrementAndGet()
        sink.set(null)
        subscription?.close()
        subscription = null
    }
}

internal class AndroidTunnelAuthorityEventRegistration(
    private val channel: EventChannel,
    private val stream: AndroidTunnelAuthorityEventStream,
) : AutoCloseable {
    private val closed = AtomicBoolean(false)

    override fun close() {
        if (!closed.compareAndSet(false, true)) return
        channel.setStreamHandler(null)
        stream.close()
    }
}

internal object AndroidTunnelAuthorityEventRegistrar {
    const val CHANNEL = "netpilot/tunnel-authority-events.v1"

    fun register(
        messenger: BinaryMessenger,
        hub: AndroidTunnelAuthorityEventHub = AndroidTunnelAuthorityEvents.hub,
        mainThreadPoster: AndroidTunnelAuthorityEventMainThreadPoster =
            AndroidTunnelAuthorityEventMainThreadPoster { action ->
                Handler(Looper.getMainLooper()).post(Runnable(action))
            },
    ): AndroidTunnelAuthorityEventRegistration {
        val channel = EventChannel(messenger, CHANNEL)
        val stream = AndroidTunnelAuthorityEventStream(hub, mainThreadPoster)
        channel.setStreamHandler(stream)
        return AndroidTunnelAuthorityEventRegistration(channel, stream)
    }
}

/** Closes every Flutter channel even when one registration reports a teardown failure. */
internal class AndroidCompositeFlutterChannelRegistration(
    private vararg val registrations: AutoCloseable,
) : AutoCloseable {
    private val closed = AtomicBoolean(false)

    override fun close() {
        if (!closed.compareAndSet(false, true)) return
        var firstFailure: Throwable? = null
        registrations.reversed().forEach { registration ->
            try {
                registration.close()
            } catch (failure: Throwable) {
                if (firstFailure == null) {
                    firstFailure = failure
                } else if (firstFailure !== failure) {
                    firstFailure.addSuppressed(failure)
                }
            }
        }
        firstFailure?.let { throw it }
    }
}
