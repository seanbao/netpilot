package app.netpilot.android

// Advance only after the real worker reports entering its delegate.
internal class AndroidActivityTestDeadlines : AndroidActivityAsyncDeadlinePort {
    private val lock = Any()
    private var nowMs = 0L
    private var closed = false
    private val tasks = mutableListOf<ScheduledDeadline>()

    override fun schedule(
        delayMs: Long,
        action: () -> Unit,
    ): AndroidBoundedDeadlineHandle? = synchronized(lock) {
        if (closed) return@synchronized null
        val deadline = ScheduledDeadline(nowMs + delayMs.coerceAtLeast(0L), action)
        tasks += deadline
        object : AndroidBoundedDeadlineHandle {
            override fun cancelAndAwait(timeoutMs: Long): Boolean = synchronized(lock) {
                deadline.cancelled = true
                true
            }
        }
    }

    fun now(): Long = synchronized(lock) { nowMs }

    fun advanceBy(deltaMs: Long) {
        require(deltaMs >= 0L)
        val ready = synchronized(lock) {
            nowMs += deltaMs
            tasks.filter { !it.cancelled && it.atMs <= nowMs }
                .also { due -> due.forEach { it.cancelled = true } }
        }
        ready.sortedBy(ScheduledDeadline::atMs).forEach { it.action() }
    }

    override fun shutdownNow() = synchronized(lock) {
        closed = true
        tasks.forEach { it.cancelled = true }
    }

    override fun awaitTermination(timeoutMs: Long): Boolean = true

    private data class ScheduledDeadline(
        val atMs: Long,
        val action: () -> Unit,
        var cancelled: Boolean = false,
    )
}
