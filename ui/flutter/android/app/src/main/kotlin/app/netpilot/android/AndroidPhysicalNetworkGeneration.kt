package app.netpilot.android

/** Monotonic identity shared by physical-network owners, not a per-Service callback revision. */
internal class AndroidPhysicalNetworkGenerationAllocator(initialGeneration: Long = 0L) {
    private val lock = Any()
    private var lastGeneration = initialGeneration

    init {
        require(initialGeneration >= 0L) { "physical network generation must not be negative" }
    }

    fun next(): Long = synchronized(lock) {
        check(lastGeneration < Long.MAX_VALUE) { "physical underlay monitor generation exhausted" }
        ++lastGeneration
    }
}

/**
 * One allocator for the lifetime of this process. Stop and Service replacement never reset it:
 * late callbacks must remain older than a successor even when its local revision starts at one.
 * A new process has a new native/catalog owner. These counters never prove cross-process network
 * continuity; persisted passive health also requires a fresh opaque stable-underlay proof.
 */
internal object AndroidPhysicalNetworkGenerationAuthority {
    private val allocator = AndroidPhysicalNetworkGenerationAllocator()

    fun next(): Long = allocator.next()
}
