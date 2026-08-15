package app.netpilot.android

import io.flutter.plugin.common.EventChannel
import java.util.ArrayDeque
import org.junit.Assert.assertEquals
import org.junit.Test

class AndroidTunnelAuthorityEventsTest {
    @Test
    fun `hub replays its sequence and detaches the exact listener`() {
        val hub = AndroidTunnelAuthorityEventHub()
        val first = mutableListOf<Long>()
        val subscription = hub.subscribe { first += it }

        hub.publishHint()
        subscription.close()
        hub.publishHint()

        assertEquals(listOf(0L, 1L), first)
        val second = mutableListOf<Long>()
        hub.subscribe { second += it }.close()
        assertEquals(listOf(2L), second)
    }

    @Test
    fun `queued invalidation cannot cross a cancelled Flutter stream owner`() {
        val hub = AndroidTunnelAuthorityEventHub()
        val posted = ArrayDeque<() -> Unit>()
        val stream = AndroidTunnelAuthorityEventStream(
            hub = hub,
            mainThreadPoster = AndroidTunnelAuthorityEventMainThreadPoster { action ->
                posted.addLast(action)
                true
            },
        )
        val first = RecordingEventSink()
        val second = RecordingEventSink()

        stream.onListen(null, first)
        hub.publishHint()
        stream.onCancel(null)
        stream.onListen(null, second)
        while (posted.isNotEmpty()) posted.removeFirst().invoke()

        assertEquals(emptyList<Long>(), first.values)
        assertEquals(listOf(1L), second.values)
        hub.publishHint()
        while (posted.isNotEmpty()) posted.removeFirst().invoke()
        assertEquals(listOf(1L, 2L), second.values)

        stream.close()
        hub.publishHint()
        while (posted.isNotEmpty()) posted.removeFirst().invoke()
        assertEquals(listOf(1L, 2L), second.values)
    }

    private class RecordingEventSink : EventChannel.EventSink {
        val values = mutableListOf<Long>()

        override fun success(event: Any?) {
            values += event as Long
        }

        override fun error(errorCode: String, errorMessage: String?, errorDetails: Any?) = Unit

        override fun endOfStream() = Unit
    }
}
