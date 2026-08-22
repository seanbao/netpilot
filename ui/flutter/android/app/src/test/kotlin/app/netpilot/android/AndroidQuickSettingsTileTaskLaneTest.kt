package app.netpilot.android

import java.util.ArrayDeque
import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executor
import java.util.concurrent.Executors
import java.util.concurrent.RejectedExecutionException
import java.util.concurrent.TimeUnit
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidQuickSettingsTileTaskLaneTest {
    @Test
    fun `blocked state read cannot prevent a toggle from reaching its worker`() {
        val reads = Executors.newSingleThreadExecutor()
        val toggles = Executors.newSingleThreadExecutor()
        val readEntered = CountDownLatch(1)
        val releaseRead = CountDownLatch(1)
        val toggled = CountDownLatch(1)
        val lane = AndroidQuickSettingsTileTaskLane(toggles, reads)
        try {
            lane.submitRead(
                action = {
                    readEntered.countDown()
                    check(releaseRead.await(5, TimeUnit.SECONDS))
                    starting
                },
                completion = {},
            )
            assertTrue(readEntered.await(2, TimeUnit.SECONDS))
            repeat(100) {
                lane.submitRead({ starting }, {})
            }

            assertTrue(lane.submitToggle(::noChange) { result ->
                assertTrue(result.isSuccess)
                toggled.countDown()
            })
            assertTrue(toggled.await(2, TimeUnit.SECONDS))
            assertEquals(1L, releaseRead.count)
        } finally {
            releaseRead.countDown()
            reads.shutdownNow()
            toggles.shutdownNow()
            reads.awaitTermination(2, TimeUnit.SECONDS)
            toggles.awaitTermination(2, TimeUnit.SECONDS)
        }
    }

    @Test
    fun `refresh storm executes only the running and latest waiting reads`() {
        val reads = QueuedExecutor()
        val lane = AndroidQuickSettingsTileTaskLane(QueuedExecutor(), reads)
        val executed = mutableListOf<Int>()
        val completed = mutableListOf<Int>()
        repeat(100) { index ->
            lane.submitRead(
                action = { executed += index; starting },
                completion = { completed += index },
            )
        }

        assertEquals(1, reads.size)
        reads.runNext()
        assertEquals(listOf(0, 99), executed)
        assertEquals(listOf(0, 99), completed)
        assertEquals(0, reads.size)

        lane.submitRead({ stopping }, { completed += 100 })
        reads.runNext()
        assertEquals(listOf(0, 99, 100), completed)
    }

    @Test
    fun `failed read and detached callback do not strand the latest refresh`() {
        val reads = QueuedExecutor()
        val lane = AndroidQuickSettingsTileTaskLane(QueuedExecutor(), reads)
        var failed = false
        var latestCompleted = false
        lane.submitRead(
            action = { error("state read unavailable") },
            completion = { result ->
                failed = result.isFailure
                error("detached UI callback")
            },
        )
        lane.submitRead(
            { stopping },
            { result -> latestCompleted = result.getOrThrow() == stopping },
        )

        reads.runNext()
        assertTrue(failed)
        assertTrue(latestCompleted)
    }

    @Test
    fun `read admission recovers after executor rejection`() {
        val reads = QueuedExecutor()
        val lane = AndroidQuickSettingsTileTaskLane(QueuedExecutor(), reads)
        reads.reject = true
        var rejected = false
        lane.submitRead({ starting }, { rejected = it.isFailure })
        assertTrue(rejected)

        reads.reject = false
        var completed = false
        lane.submitRead({ stopping }, { completed = it.isSuccess })
        reads.runNext()
        assertTrue(completed)
    }

    @Test
    fun `toggle remains single flight and action failure releases its admission`() {
        val toggles = QueuedExecutor()
        val lane = AndroidQuickSettingsTileTaskLane(toggles, QueuedExecutor())
        var failed = false
        assertTrue(lane.submitToggle({ error("toggle unavailable") }) { failed = it.isFailure })
        assertFalse(lane.submitToggle(::noChange) {})
        assertEquals(1, toggles.size)
        toggles.runNext()
        assertTrue(failed)
        assertTrue(lane.submitToggle(::noChange) {})
        toggles.runNext()
    }

    @Test
    fun `toggle executor rejection does not keep the action slot busy`() {
        val toggles = QueuedExecutor()
        val lane = AndroidQuickSettingsTileTaskLane(toggles, QueuedExecutor())
        toggles.reject = true
        var rejected = false
        assertTrue(lane.submitToggle(::noChange) { rejected = it.isFailure })
        assertTrue(rejected)
        toggles.reject = false
        assertTrue(lane.submitToggle(::noChange) {})
        toggles.runNext()
    }

    private fun noChange() = AndroidQuickSettingsTileToggleResult.NoChange(
        AndroidQuickSettingsTilePhase.Off,
    )

    private val starting = AndroidQuickSettingsTileActionSnapshot(AndroidQuickSettingsTilePhase.Starting)
    private val stopping = AndroidQuickSettingsTileActionSnapshot(AndroidQuickSettingsTilePhase.Stopping)

    private class QueuedExecutor : Executor {
        private val queue = ArrayDeque<Runnable>()
        var reject = false
        val size: Int get() = queue.size

        override fun execute(command: Runnable) {
            if (reject) throw RejectedExecutionException("test executor rejected work")
            queue.add(command)
        }

        fun runNext() = queue.removeFirst().run()
    }
}
