package app.netpilot.android

/** Exact provisional generation for one foreground-acknowledged notification Stop start. */
internal class AndroidVpnServiceNotificationStartToken(
    val startId: Int,
) {
    init {
        require(startId > 0) { "notification Service start ID must be positive" }
    }
}

/** Distinguishes a missing token from a consumed token that a newer start still protects. */
internal enum class AndroidVpnServiceOwnerFreeNotificationFinalization {
    NotPending,
    Consumed,
    Deferred,
    Finalized,
}

internal enum class AndroidVpnServiceNotificationStartResolution {
    NotPending,
    Resolved,
    ResolvedAndFinalizedDurableOwner,
}

/**
 * Joins Android's framework start-ID sequence to the independently validated durable-start sequence.
 *
 * Every callback is observed, but only a fully decoded and foreground-acknowledged callback is
 * admitted. Dispatch/recovery starts immediately become durable generations. Notification Stop
 * starts remain provisional until Authority returns: a durable outcome promotes them, a terminal
 * no-op resolves them transparently over an existing owner, and an owner-free terminal may stop
 * only after every newer provisional notification has also resolved.
 *
 * A malformed or transparent newer callback therefore cannot supersede durable authority, yet its
 * framework ID is consumed when the current durable generation eventually stops. Conversely, an
 * older durable result can never stop a newer durable generation or an unresolved notification.
 */
internal class AndroidVpnServiceStartIdFence(
    private val stopSelfResult: (Int) -> Boolean,
) {
    private var latestFrameworkStartId = 0
    private var latestDurableStartId = 0
    private val pendingNotificationStarts = linkedMapOf<Int, AndroidVpnServiceNotificationStartToken>()
    private var deferredDurableFinalization: DeferredDurableFinalization? = null

    private data class DeferredDurableFinalization(
        val startId: Int,
        val finalize: () -> Unit,
    )

    /** Establishes the global lock order before a transition also enters durable admission. */
    @Synchronized
    fun <Result> withState(action: () -> Result): Result = action()

    /** Serializes decode and foreground acknowledgement with asynchronous stop finalization. */
    @Synchronized
    fun <Result> withObservedFrameworkStart(startId: Int, ingress: () -> Result): Result {
        require(startId > 0) { "Service start ID must be positive" }
        require(startId > latestFrameworkStartId) {
            "Service start IDs must be strictly increasing"
        }
        // Every callback is process-local and strictly ordered. A START_STICKY null restart receives
        // a newly allocated framework ID; this fence retains neither an Intent nor a command.
        latestFrameworkStartId = startId
        return try {
            ingress()
        } finally {
            // stopSelfResult(false) can mean Android already knows about a callback which has not
            // entered this lock yet. Once it does, a malformed/transparent callback must hand the
            // newest framework ID back to the exact deferred finalizer.
            drainDeferredDurableFinalization()
        }
    }

    @Synchronized
    fun admitValidatedStart(startId: Int) {
        require(startId > 0) { "Service start ID must be positive" }
        require(startId == latestFrameworkStartId) {
            "validated Service start was not the latest observed framework callback"
        }
        latestDurableStartId = startId
        deferredDurableFinalization = null
    }

    /** Registers a notification start without granting it durable-generation authority. */
    @Synchronized
    fun admitNotificationStart(startId: Int): AndroidVpnServiceNotificationStartToken {
        require(startId > 0) { "Service start ID must be positive" }
        require(startId == latestFrameworkStartId) {
            "notification Service start was not the latest observed framework callback"
        }
        val token = AndroidVpnServiceNotificationStartToken(startId)
        check(pendingNotificationStarts.putIfAbsent(startId, token) == null) {
            "notification Service start ID was admitted twice"
        }
        return token
    }

    /** Promotes an exact notification start after it has created retained durable work. */
    @Synchronized
    fun promoteNotificationStart(token: AndroidVpnServiceNotificationStartToken): Boolean {
        if (!removeExactNotificationToken(token)) return false
        if (token.startId > latestDurableStartId) {
            latestDurableStartId = token.startId
            deferredDurableFinalization = null
        }
        return true
    }

    /**
     * Resolves a transparent notification and resumes an exact finalizer that had lost only to
     * this provisional start. The typed result prevents callers from restoring a retired owner.
     */
    @Synchronized
    fun resolveNotificationStart(
        token: AndroidVpnServiceNotificationStartToken,
    ): AndroidVpnServiceNotificationStartResolution {
        if (!removeExactNotificationToken(token)) {
            return AndroidVpnServiceNotificationStartResolution.NotPending
        }
        return if (drainDeferredDurableFinalization()) {
            AndroidVpnServiceNotificationStartResolution.ResolvedAndFinalizedDurableOwner
        } else {
            AndroidVpnServiceNotificationStartResolution.Resolved
        }
    }

    /**
     * Resolves an owner-free notification and lets only the last non-superseded provisional start
     * stop this Service. An older transient result is consumed without touching a newer start.
     */
    @Synchronized
    fun finalizeOwnerFreeNotification(
        token: AndroidVpnServiceNotificationStartToken,
        finalize: () -> Unit,
    ): AndroidVpnServiceOwnerFreeNotificationFinalization {
        if (!removeExactNotificationToken(token)) {
            return AndroidVpnServiceOwnerFreeNotificationFinalization.NotPending
        }
        if (
            pendingNotificationStarts.isNotEmpty() ||
            latestDurableStartId > token.startId
        ) {
            return AndroidVpnServiceOwnerFreeNotificationFinalization.Consumed
        }
        if (!stopSelfResult(latestFrameworkStartId)) {
            deferredDurableFinalization = DeferredDurableFinalization(
                startId = latestDurableStartId,
                finalize = finalize,
            )
            return AndroidVpnServiceOwnerFreeNotificationFinalization.Deferred
        }
        deferredDurableFinalization = null
        finalize()
        return AndroidVpnServiceOwnerFreeNotificationFinalization.Finalized
    }

    /** Stops an unvalidated callback only when no preserved foreground owner depends on it. */
    @Synchronized
    fun stopUnvalidatedIfLatest(startId: Int): Boolean {
        require(startId > 0) { "Service start ID must be positive" }
        if (
            startId != latestFrameworkStartId ||
            startId == latestDurableStartId ||
            pendingNotificationStarts.isNotEmpty()
        ) {
            return false
        }
        return stopSelfResult(startId)
    }

    /**
     * Accepts finalization only for the current durable generation, using the newest framework ID
     * as the stop token. A provisional notification defers this exact callback rather than losing
     * the owner's one terminal attempt; transparent resolution resumes it under the same fence.
     */
    @Synchronized
    fun finalizeIfLatest(startId: Int, finalize: () -> Unit): Boolean {
        require(startId > 0) { "Service start ID must be positive" }
        if (startId != latestDurableStartId) return false
        val pending = deferredDurableFinalization
        check(pending == null || pending.startId == startId) {
            "a stale durable finalizer survived a newer durable generation"
        }
        if (pending == null) {
            deferredDurableFinalization = DeferredDurableFinalization(startId, finalize)
        }
        drainDeferredDurableFinalization()
        return true
    }

    private fun drainDeferredDurableFinalization(): Boolean {
        val pending = deferredDurableFinalization ?: return false
        if (
            pendingNotificationStarts.isNotEmpty() ||
            pending.startId != latestDurableStartId
        ) {
            return false
        }
        if (!stopSelfResult(latestFrameworkStartId)) return false
        deferredDurableFinalization = null
        pending.finalize()
        return true
    }

    private fun removeExactNotificationToken(
        token: AndroidVpnServiceNotificationStartToken,
    ): Boolean {
        val current = pendingNotificationStarts[token.startId] ?: return false
        if (current !== token) return false
        pendingNotificationStarts.remove(token.startId)
        return true
    }
}
