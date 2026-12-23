package app.netpilot.android

internal enum class RuntimeEventBufferOffer {
    ScheduleDrain,
    Coalesced,
    CompactedCapacity,
    Idle,
    Stopped,
}

/** Exact ownership proof for one scheduled event-buffer drain. */
internal data class RuntimeEventDrainClaim(
    val generation: Long,
) {
    init {
        require(generation > 0L) { "runtime event drain generation must be positive" }
    }
}

private data class PendingRuntimeEvent<T>(
    val version: Long,
    val value: T,
)

/**
 * Bounded keyed/latest monitor-local payload buffer.
 *
 * Every key keeps only its newest value. Capacity pressure compacts individual keys instead of
 * discarding a complete incoming snapshot, and terminal values displace non-terminal values first.
 * One drain claim acknowledges at most one bounded batch. Remaining or concurrently updated values
 * stay owned for a successor claim, so sustained traffic cannot keep one telemetry action alive
 * until its running deadline. Failure or an exception preserves the attempted versions and releases
 * ownership so the poller's next retry tick can claim them again.
 */
internal class RuntimeEventCoalescingBuffer<K, T>(
    private val maxPendingItems: Int,
    private val maxDrainItems: Int = maxPendingItems,
    private val keyOf: (T) -> K,
    private val isTerminal: (T) -> Boolean = { false },
) {
    private val lock = Any()
    private val pending = linkedMapOf<K, PendingRuntimeEvent<T>>()
    private var nextVersion = 0L
    private var nextDrainGeneration = 0L
    private var drainOwned = false
    private var ownedDrainGeneration = 0L
    private var stopped = false
    private var droppedBatchCount = 0L
    private var compactedItemCount = 0L
    private var coalescedOfferCount = 0L

    init {
        require(maxPendingItems > 0) { "runtime event buffer capacity must be positive" }
        require(maxDrainItems > 0 && maxDrainItems <= maxPendingItems) {
            "runtime event drain size must be in 1..capacity"
        }
    }

    fun offer(values: Collection<T>, deferProgress: Boolean = false): RuntimeEventBufferOffer = synchronized(lock) {
        if (stopped) return@synchronized RuntimeEventBufferOffer.Stopped
        if (values.isEmpty()) return@synchronized requestDrainLocked()

        // Only a previously empty buffer can wait one tick. Existing work,
        // retries and closures never wait for another event to become eligible.
        val defer = deferProgress && pending.isEmpty() && values.size <= maxPendingItems &&
            values.none(isTerminal)
        var compacted = false
        values.forEach { value ->
            val key = keyOf(value)
            val previous = pending[key]
            // Idle polling can reoffer an identical closure while its acknowledgement is in flight.
            if (previous != null && previous.value == value) return@forEach
            if (previous == null && pending.size >= maxPendingItems) {
                val victim = capacityVictimLocked(value)
                if (victim == null) {
                    compactedItemCount += 1L
                    compacted = true
                    return@forEach
                }
                pending.remove(victim)
                compactedItemCount += 1L
                compacted = true
            }
            nextVersion = Math.addExact(nextVersion, 1L)
            pending[key] = PendingRuntimeEvent(nextVersion, value)
        }

        if (pending.isEmpty()) {
            RuntimeEventBufferOffer.Idle
        } else if (!drainOwned && defer) {
            RuntimeEventBufferOffer.Idle
        } else if (!drainOwned) {
            claimDrainLocked()
            RuntimeEventBufferOffer.ScheduleDrain
        } else {
            coalescedOfferCount += 1L
            if (compacted) {
                RuntimeEventBufferOffer.CompactedCapacity
            } else {
                RuntimeEventBufferOffer.Coalesced
            }
        }
    }

    /** Claims preserved payload after a failed consume even when the current poll has no new event. */
    fun requestDrain(): RuntimeEventBufferOffer = synchronized(lock) {
        if (stopped) return@synchronized RuntimeEventBufferOffer.Stopped
        requestDrainLocked()
    }

    /**
     * Drains one bounded batch. A false result or exception preserves the attempted versions for
     * retry. Values updated concurrently with a successful consume remain pending with their newer
     * version, and [needsDrainClaim] asks the owner to schedule the successor claim.
     */
    fun currentDrainClaim(): RuntimeEventDrainClaim? = synchronized(lock) {
        if (stopped || !drainOwned) {
            null
        } else {
            RuntimeEventDrainClaim(ownedDrainGeneration)
        }
    }

    fun drain(
        claim: RuntimeEventDrainClaim,
        consume: (List<T>) -> Boolean,
    ) = drainWithReceipt(claim) { items, acknowledge ->
        if (consume(items)) acknowledge()
    }

    /**
     * The synchronous consumer confirms Core's exact receipt before doing
     * optional follow-up work. A later failure still reaches the task owner,
     * but cannot cause these delivered versions to be reported a second time.
     */
    fun drainWithReceipt(
        claim: RuntimeEventDrainClaim,
        consume: (List<T>, acknowledge: () -> Unit) -> Unit,
    ) {
        val attempted = synchronized(lock) {
            if (
                stopped ||
                !drainOwned ||
                ownedDrainGeneration != claim.generation
            ) {
                return
            }
            if (pending.isEmpty()) {
                releaseDrainLocked(claim.generation)
                return
            }
            pending.entries
                .take(maxDrainItems)
                .map { it.key to it.value }
        }
        var acknowledged = false
        var completed = false
        try {
            consume(attempted.map { it.second.value }) { acknowledged = true }
            completed = true
        } finally {
            synchronized(lock) {
                if (!stopped && drainOwned && ownedDrainGeneration == claim.generation) {
                    if (acknowledged) {
                        attempted.forEach { (key, delivered) ->
                            if (pending[key]?.version == delivered.version) {
                                pending.remove(key)
                            } else {
                                // A busy connection changed during delivery. Let waiting keys run first.
                                pending.remove(key)?.let { updated -> pending[key] = updated }
                            }
                        }
                    }
                    // Leave a successful drain's existing claim for queued
                    // successors. Failed work is picked up by the next tick.
                    if (!acknowledged || !completed || pending.isEmpty()) {
                        releaseDrainLocked(claim.generation)
                    }
                }
            }
        }
    }

    /**
     * Releases the current claim while preserving payload for the next retry tick. A drain that
     * returns after this release carries its older generation and cannot acknowledge payload or
     * release a successor claim.
     */
    fun releaseDrain(claim: RuntimeEventDrainClaim) = synchronized(lock) {
        releaseDrainLocked(claim.generation)
    }

    /** True only when a coalesced producer left work behind an already-running drain claim. */
    fun needsDrainClaim(): Boolean = synchronized(lock) {
        !stopped && drainOwned && pending.isNotEmpty()
    }

    fun stop() = synchronized(lock) {
        if (stopped) return@synchronized
        stopped = true
        droppedBatchCount += pendingBatchCountLocked()
        pending.clear()
        drainOwned = false
        ownedDrainGeneration = 0L
    }

    fun pendingCount(): Long = synchronized(lock) { pendingBatchCountLocked() }
    fun pendingItemCount(): Long = synchronized(lock) { pending.size.toLong() }
    fun droppedCount(): Long = synchronized(lock) { droppedBatchCount }
    fun compactedCount(): Long = synchronized(lock) { compactedItemCount }
    fun coalescedCount(): Long = synchronized(lock) { coalescedOfferCount }

    private fun requestDrainLocked(): RuntimeEventBufferOffer {
        if (pending.isEmpty()) return RuntimeEventBufferOffer.Idle
        return if (drainOwned) {
            RuntimeEventBufferOffer.Coalesced
        } else {
            claimDrainLocked()
            RuntimeEventBufferOffer.ScheduleDrain
        }
    }

    private fun claimDrainLocked() {
        check(nextDrainGeneration < Long.MAX_VALUE) {
            "runtime event drain generation exhausted"
        }
        nextDrainGeneration += 1L
        ownedDrainGeneration = nextDrainGeneration
        drainOwned = true
    }

    private fun releaseDrainLocked(generation: Long) {
        if (drainOwned && ownedDrainGeneration == generation) {
            drainOwned = false
            ownedDrainGeneration = 0L
        }
    }

    private fun capacityVictimLocked(incoming: T): K? {
        val oldestNonTerminal = pending.entries.firstOrNull { !isTerminal(it.value.value) }?.key
        if (oldestNonTerminal != null) return oldestNonTerminal
        return if (isTerminal(incoming)) pending.keys.firstOrNull() else null
    }

    private fun pendingBatchCountLocked(): Long {
        if (pending.isEmpty()) return 0L
        return ((pending.size - 1) / maxDrainItems + 1).toLong()
    }
}
