package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Assert.assertThrows
import org.junit.Test
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit

class RuntimeEventCoalescingBufferTest {
    @Test
    fun `first keyed payload schedules one drain and later payload coalesces`() {
        val buffer = intBuffer(capacity = 3)

        assertEquals(RuntimeEventBufferOffer.ScheduleDrain, buffer.offer(listOf(1)))
        assertEquals(RuntimeEventBufferOffer.Coalesced, buffer.offer(listOf(2, 3)))
        assertEquals(3L, buffer.pendingItemCount())
        assertEquals(1L, buffer.coalescedCount())

        val drained = mutableListOf<Int>()
        buffer.drainCurrent { values ->
            drained += values
            true
        }

        assertEquals(listOf(1, 2, 3), drained)
        assertEquals(0L, buffer.pendingCount())
        assertEquals(RuntimeEventBufferOffer.ScheduleDrain, buffer.offer(listOf(4)))
    }

    @Test
    fun `capacity compacts individual old keys instead of dropping the incoming batch`() {
        val buffer = intBuffer(capacity = 2)
        assertEquals(RuntimeEventBufferOffer.ScheduleDrain, buffer.offer(listOf(1, 2)))

        assertEquals(RuntimeEventBufferOffer.CompactedCapacity, buffer.offer(listOf(3, 4)))

        val drained = mutableListOf<Int>()
        buffer.drainCurrent { values ->
            drained += values
            true
        }
        assertEquals(listOf(3, 4), drained)
        assertEquals(0L, buffer.droppedCount())
        assertEquals(2L, buffer.compactedCount())
    }

    @Test
    fun `terminal value displaces an active value before another terminal value`() {
        val buffer = RuntimeEventCoalescingBuffer<String, Event>(
            maxPendingItems = 2,
            keyOf = Event::id,
            isTerminal = Event::terminal,
        )
        buffer.offer(listOf(Event("active-1"), Event("active-2")))

        assertEquals(
            RuntimeEventBufferOffer.CompactedCapacity,
            buffer.offer(listOf(Event("closed-1", terminal = true))),
        )

        var drained = emptyList<Event>()
        buffer.drainCurrent { values ->
            drained = values
            true
        }
        assertEquals(listOf(Event("active-2"), Event("closed-1", terminal = true)), drained)
    }

    @Test
    fun `failed consume preserves exact payload for retry tick`() {
        val buffer = intBuffer(capacity = 2)
        buffer.offer(listOf(1, 2))
        var firstAttempt = emptyList<Int>()

        buffer.drainCurrent { values ->
            firstAttempt = values
            false
        }

        assertEquals(listOf(1, 2), firstAttempt)
        assertEquals(2L, buffer.pendingItemCount())
        assertEquals(RuntimeEventBufferOffer.ScheduleDrain, buffer.requestDrain())
        var retry = emptyList<Int>()
        buffer.drainCurrent { values ->
            retry = values
            true
        }
        assertEquals(firstAttempt, retry)
        assertEquals(0L, buffer.pendingCount())
        assertEquals(0L, buffer.droppedCount())
    }

    @Test
    fun `newer value arriving during consume survives acknowledgement of old version`() {
        val buffer = RuntimeEventCoalescingBuffer<String, Event>(
            maxPendingItems = 2,
            maxDrainItems = 1,
            keyOf = Event::id,
        )
        buffer.offer(listOf(Event("same", revision = 1)))
        val drained = mutableListOf<Event>()

        buffer.drainCurrent { values ->
            drained += values
            if (values.single().revision == 1) {
                assertEquals(
                    RuntimeEventBufferOffer.Coalesced,
                    buffer.offer(listOf(Event("same", revision = 2))),
                )
            }
            true
        }

        assertEquals(listOf(Event("same", 1)), drained)
        assertEquals(true, buffer.needsDrainClaim())
        buffer.drainCurrent { values ->
            drained += values
            true
        }
        assertEquals(listOf(Event("same", 1), Event("same", 2)), drained)
        assertEquals(0L, buffer.pendingCount())
    }

    @Test
    fun `busy connection updates cannot starve an already queued closure`() {
        val buffer = RuntimeEventCoalescingBuffer<String, Event>(
            maxPendingItems = 3,
            maxDrainItems = 1,
            keyOf = Event::id,
            isTerminal = Event::terminal,
        )
        val busy = Event("busy", revision = 1)
        val closed = Event("closed", terminal = true)
        buffer.offer(listOf(busy, closed))

        buffer.drainCurrent {
            assertEquals(listOf(busy), it)
            buffer.offer(listOf(busy.copy(revision = 2), closed))
            true
        }
        buffer.drainCurrent {
            assertEquals(listOf(closed), it)
            // An idle poll retries the same closure while Core is accepting it.
            buffer.offer(listOf(closed.copy(), busy.copy(revision = 3)))
            true
        }
        buffer.drainCurrent {
            assertEquals(listOf(busy.copy(revision = 3)), it)
            true
        }
        assertEquals(0L, buffer.pendingItemCount())
    }

    @Test
    fun `one claim consumes one bounded batch under sustained production`() {
        val buffer = RuntimeEventCoalescingBuffer<Int, Int>(
            maxPendingItems = 8,
            maxDrainItems = 2,
            keyOf = { it },
        )
        assertEquals(RuntimeEventBufferOffer.ScheduleDrain, buffer.offer(listOf(1, 2)))
        val firstClaim = mutableListOf<Int>()

        buffer.drainCurrent { values ->
            firstClaim += values
            assertEquals(RuntimeEventBufferOffer.Coalesced, buffer.offer(listOf(3, 4)))
            true
        }

        assertEquals(listOf(1, 2), firstClaim)
        assertEquals(2L, buffer.pendingItemCount())
        assertEquals(true, buffer.needsDrainClaim())
        val secondClaim = mutableListOf<Int>()
        buffer.drainCurrent { values ->
            secondClaim += values
            true
        }
        assertEquals(listOf(3, 4), secondClaim)
        assertEquals(false, buffer.needsDrainClaim())
    }

    @Test
    fun `late released drain cannot steal or acknowledge successor ownership`() {
        val buffer = RuntimeEventCoalescingBuffer<Int, Int>(
            maxPendingItems = 4,
            maxDrainItems = 2,
            keyOf = { it },
        )
        val oldDrainEntered = CountDownLatch(1)
        val releaseOldDrain = CountDownLatch(1)
        assertEquals(RuntimeEventBufferOffer.ScheduleDrain, buffer.offer(listOf(1)))
        val oldDrain = Thread {
            buffer.drainCurrent {
                oldDrainEntered.countDown()
                releaseOldDrain.await()
                false
            }
        }.apply { start() }
        assertTrue(oldDrainEntered.await(5, TimeUnit.SECONDS))

        val oldClaim = checkNotNull(buffer.currentDrainClaim())
        buffer.releaseDrain(oldClaim)
        assertEquals(RuntimeEventBufferOffer.ScheduleDrain, buffer.offer(listOf(2)))
        buffer.releaseDrain(oldClaim)
        releaseOldDrain.countDown()
        oldDrain.join(TimeUnit.SECONDS.toMillis(5))

        assertEquals(false, oldDrain.isAlive)
        assertEquals(true, buffer.needsDrainClaim())
        var successor = emptyList<Int>()
        buffer.drainCurrent { values ->
            successor = values
            true
        }
        assertEquals(listOf(1, 2), successor)
        assertEquals(0L, buffer.pendingCount())
    }

    @Test
    fun `released admission preserves payload and stop remains permanent`() {
        val buffer = intBuffer(capacity = 2)
        assertEquals(RuntimeEventBufferOffer.ScheduleDrain, buffer.offer(listOf(1)))

        buffer.releaseDrain(checkNotNull(buffer.currentDrainClaim()))

        assertEquals(1L, buffer.pendingCount())
        assertEquals(RuntimeEventBufferOffer.ScheduleDrain, buffer.requestDrain())
        buffer.stop()
        assertEquals(0L, buffer.pendingCount())
        assertEquals(1L, buffer.droppedCount())
        assertEquals(RuntimeEventBufferOffer.Stopped, buffer.offer(listOf(2)))
    }

    @Test
    fun `failure after receipt removes only accepted versions and does not strand new work`() {
        val buffer = RuntimeEventCoalescingBuffer<String, Event>(maxPendingItems = 4, keyOf = Event::id)
        buffer.offer(listOf(Event("old"), Event("active")))
        val claim = checkNotNull(buffer.currentDrainClaim())
        assertThrows(IllegalStateException::class.java) {
            buffer.drainWithReceipt(claim) { _, acknowledge ->
                acknowledge()
                buffer.offer(listOf(Event("active", 2), Event("fresh")))
                error("planning conflict after acknowledgement")
            }
        }
        assertEquals(2L, buffer.pendingItemCount())
        assertEquals(RuntimeEventBufferOffer.ScheduleDrain, buffer.requestDrain())
        buffer.drainCurrent {
            assertEquals(listOf(Event("fresh"), Event("active", 2)), it)
            true
        }
        assertEquals(0L, buffer.pendingItemCount())
    }

    @Test
    fun `late core acknowledgement cannot remove a replacement drain's payload`() {
        val buffer = intBuffer(capacity = 4)
        buffer.offer(listOf(1))
        val claim = checkNotNull(buffer.currentDrainClaim())
        buffer.drainWithReceipt(claim) { _, acknowledge ->
            buffer.releaseDrain(claim)
            assertEquals(RuntimeEventBufferOffer.ScheduleDrain, buffer.offer(listOf(2)))
            acknowledge()
        }
        buffer.drainCurrent { items ->
            assertEquals(listOf(1, 2), items)
            true
        }
        assertEquals(0L, buffer.pendingItemCount())
    }

    private fun intBuffer(capacity: Int) = RuntimeEventCoalescingBuffer<Int, Int>(
        maxPendingItems = capacity,
        keyOf = { it },
    )

    private fun <K, T> RuntimeEventCoalescingBuffer<K, T>.drainCurrent(
        consume: (List<T>) -> Boolean,
    ) {
        drain(checkNotNull(currentDrainClaim()), consume)
    }

    private data class Event(
        val id: String,
        val revision: Int = 0,
        val terminal: Boolean = false,
    )
}
