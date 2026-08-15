package app.netpilot.android

/**
 * Exact-instance ownership fence.
 *
 * Lifecycle calls normally arrive through AndroidNetpilotTunnelTransitions, while the private
 * lock additionally makes process-local diagnostic capture atomic with replacement and release.
 * Volatile reads remain a narrow fail-closed fast path for callers which do not need a bundle.
 */
internal data class AndroidVpnServiceOwnerLease(
    val generation: Long,
)

/** A replacement is committed before its retired predecessor is returned for cleanup. */
internal data class AndroidVpnServiceOwnerReplacement<Owner : Any>(
    val lease: AndroidVpnServiceOwnerLease,
    val retiredOwner: Owner?,
) {
    /** Runs post-commit cleanup exactly when this replacement retired a predecessor. */
    fun cleanupRetired(cleanup: (Owner) -> Unit): Boolean {
        val owner = retiredOwner ?: return false
        cleanup(owner)
        return true
    }
}

internal class AndroidVpnServiceOwnerFence<Owner : Any> {
    private val lock = Any()

    @Volatile
    private var currentEntry: Entry<Owner>? = null

    @Volatile
    private var latestGeneration: Long = 0

    val current: Owner?
        get() = currentEntry?.owner

    fun replace(
        owner: Owner,
        prepareOwner: (Owner, AndroidVpnServiceOwnerLease) -> Unit = { _, _ -> },
        revokePrevious: (Owner) -> Unit = {},
    ): AndroidVpnServiceOwnerReplacement<Owner> = synchronized(lock) {
        val previous = currentEntry
        if (previous?.owner === owner) {
            return@synchronized AndroidVpnServiceOwnerReplacement(
                lease = previous.lease,
                retiredOwner = null,
            )
        }

        check(latestGeneration < Long.MAX_VALUE) { "VPN Service owner generation exhausted" }
        val lease = AndroidVpnServiceOwnerLease(generation = latestGeneration + 1)
        // Preparing a brand-new instance is side-effect free with respect to the current owner.
        // Do it before advancing the process generation so failure leaves the old owner fully
        // current and cleanable instead of creating a leaked, unresolvable generation gap.
        prepareOwner(owner, lease)
        latestGeneration = lease.generation
        // Fence the previous generation before calling its narrow revocation barrier, then publish
        // the replacement. Heavy cleanup happens from the returned value after commit. Every
        // observer therefore sees either a fail-closed generation gap or the new exact owner.
        previous?.let { revokePrevious(it.owner) }
        currentEntry = Entry(owner = owner, lease = lease)
        AndroidVpnServiceOwnerReplacement(
            lease = lease,
            retiredOwner = previous?.owner,
        )
    }

    fun releaseIfOwner(owner: Owner, cleanup: (Owner) -> Unit): Boolean {
        return synchronized(lock) {
            val ownedEntry = currentEntry
            if (ownedEntry?.owner !== owner) {
                return@synchronized false
            }
            cleanup(owner)
            if (currentEntry === ownedEntry) {
                currentEntry = null
            }
            true
        }
    }

    /**
     * A cleanup may publish its final state while its exact owner is current, or after that
     * owner was released with no successor. A newer lease permanently fences older cleanup.
     *
     * This read deliberately stays lock-free so lifecycle operation/publication paths never gain
     * a reverse dependency on the owner monitor while replacement holds that monitor to revoke
     * lifecycle ingress. The generation is read on both sides of currentEntry so a concurrent
     * replacement either linearizes after the second read or makes this observation fail closed.
     */
    fun mayFinalize(
        owner: Owner,
        leaseGeneration: Long,
        afterCurrentEntryRead: () -> Unit = {},
    ): Boolean {
        if (leaseGeneration <= 0) {
            return false
        }
        val generationBefore = latestGeneration
        if (generationBefore != leaseGeneration) return false
        val ownedEntry = currentEntry
        // Optional scheduling seam used by deterministic concurrency tests.
        afterCurrentEntryRead()
        val generationAfter = latestGeneration
        if (generationAfter != generationBefore || generationAfter != leaseGeneration) {
            return false
        }
        return if (ownedEntry == null) {
            true
        } else {
            ownedEntry.owner === owner && ownedEntry.lease.generation == leaseGeneration
        }
    }

    /**
     * Captures evidence from exactly one owner while replacement and release are excluded.
     *
     * The callback must remain read-only and bounded. Holding this owner lock is intentional:
     * diagnostics must never combine resources from one Service with a route owned by another.
     */
    fun <Result> captureCurrent(
        capture: (Owner, AndroidVpnServiceOwnerLease) -> Result,
    ): Result? = synchronized(lock) {
        val entry = currentEntry ?: return@synchronized null
        check(entry.lease.generation == latestGeneration) {
            "VPN Service owner publication is fenced by a newer generation"
        }
        capture(entry.owner, entry.lease)
    }

    private data class Entry<Owner : Any>(
        val owner: Owner,
        val lease: AndroidVpnServiceOwnerLease,
    )
}

/**
 * A partially failed old-owner ingress revocation cannot be rolled back safely.
 *
 * The owner fence has already advanced its generation before invoking this callback, so poison the
 * process and preserve the original failure. Framework teardown can still retire the old physical
 * owner, but no later Service may treat the process as reusable.
 */
internal fun fenceVpnServiceOwnerReplacementWithRestartGuard(
    revokePrevious: () -> Unit,
    markRestartRequired: (String) -> Unit,
    reportFailure: (String, Throwable) -> Unit,
) {
    try {
        revokePrevious()
    } catch (failure: Throwable) {
        val reason = "VPN Service owner replacement could not revoke the previous generation"
        runCatching { markRestartRequired(reason) }
            .exceptionOrNull()
            ?.let(failure::addSuppressed)
        runCatching { reportFailure(reason, failure) }
            .exceptionOrNull()
            ?.let(failure::addSuppressed)
        throw failure
    }
}
