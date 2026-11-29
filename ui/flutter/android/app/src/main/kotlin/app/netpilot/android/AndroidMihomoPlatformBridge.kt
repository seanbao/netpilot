package app.netpilot.android

import io.nekohasekai.mihomo.Platform
import io.nekohasekai.mihomo.ConnectionOwner
import java.util.concurrent.atomic.AtomicLong

internal data class AndroidMihomoSocketProtectionSnapshot(
    val attached: Boolean,
    val generation: Long,
    val attemptCount: Long,
    val successCount: Long,
    val failureCount: Long,
    val withoutOwnerCount: Long,
)

/**
 * Process-stable platform callback installed into Mihomo exactly once.
 *
 * A VpnService instance owns the callback only while its exact native runtime is active. Keeping
 * this object stable avoids retaining a retired Service generation inside the Go runtime.
 */
internal object AndroidMihomoPlatformBridge : Platform {
    private data class Owner(
        val token: Any,
        val protect: (Int) -> Boolean,
        val resolveOwner: ((AndroidConnectionOwnerQuery) -> AndroidConnectionOwnerResolution)?,
        val generation: Long,
    )

    private data class State(
        val active: Owner?,
        val lastGeneration: Long,
    )

    /*
     * Attach, detach, and a complete route callback share this lock. Consequently detach cannot
     * return while an old Service callback is still protecting/binding a socket, and a successor
     * Service cannot attach until that callback has settled.
     */
    private val stateLock = Any()
    private var state = State(active = null, lastGeneration = 0)
    private val generation = AtomicLong()
    /*
     * Protection counters are process-cumulative instead of Owner-local. A callback may retain an
     * old Owner across detach and a later attach; its terminal result must remain observable
     * without being able to replace or invoke the new active Owner.
     */
    private val attemptCount = AtomicLong()
    private val successCount = AtomicLong()
    private val failureCount = AtomicLong()
    private val withoutOwnerCount = AtomicLong()

    /** Publish only the physical route and DNS while the candidate owns bootstrap sockets. */
    fun withBootstrap(
        token: Any,
        protect: (Int) -> Boolean,
        dnsServers: List<String>,
        publishDNS: (String) -> Unit,
        prepare: () -> Unit,
    ) {
        attach(token, protect)
        try {
            publishDNS(dnsServers.joinToString(","))
            prepare()
        } finally {
            try {
                publishDNS("")
            } finally {
                detach(token)
            }
        }
    }

    fun attach(token: Any, protect: (Int) -> Boolean) = attach(token, protect, null)

    fun attach(
        token: Any,
        protect: (Int) -> Boolean,
        resolveOwner: ((AndroidConnectionOwnerQuery) -> AndroidConnectionOwnerResolution)?,
    ) {
        synchronized(stateLock) {
            val current = state
            check(current.active == null || current.active.token === token) {
                "Mihomo socket protector is already owned by another VpnService generation"
            }
            state = current.copy(
                active = Owner(
                    token = token,
                    protect = protect,
                    resolveOwner = resolveOwner,
                    generation = generation.incrementAndGet(),
                ),
            )
        }
    }

    fun detach(token: Any) {
        synchronized(stateLock) {
            val current = state
            val active = current.active ?: return
            if (active.token !== token) return
            state = State(active = null, lastGeneration = active.generation)
        }
    }

    override fun protectSocket(fd: Int): Boolean {
        return synchronized(stateLock) {
            val current = state.active
            if (current == null) {
                withoutOwnerCount.incrementAndGet()
                return@synchronized false
            }
            attemptCount.incrementAndGet()
            try {
                current.protect(fd).also { protected ->
                    if (protected) {
                        successCount.incrementAndGet()
                    } else {
                        failureCount.incrementAndGet()
                    }
                }
            } catch (failure: Throwable) {
                failureCount.incrementAndGet()
                throw failure
            }
        }
    }

    override fun resolveConnectionOwner(
        protocol: Int,
        sourceAddress: String,
        sourcePort: Int,
        destinationAddress: String,
        destinationPort: Int,
    ): ConnectionOwner? {
        val owner = synchronized(stateLock) { state.active } ?: return null
        val resolve = owner.resolveOwner ?: return null
        // Binder lookup must not hold the socket-protection lock. An old
        // Service may finish after detach, but its answer cannot cross owners.
        val result = runCatching {
            resolve(AndroidConnectionOwnerQuery(protocol, sourceAddress, sourcePort, destinationAddress, destinationPort))
        }.getOrNull() ?: return null
        val candidate = ConnectionOwner().apply {
            setUID(result.uid)
            setPackageName(result.userName)
        }
        return synchronized(stateLock) {
            candidate.takeIf { state.active === owner }
        }
    }

    internal fun hasOwnerForTests(): Boolean = synchronized(stateLock) {
        state.active != null
    }

    internal fun telemetrySnapshot(): AndroidMihomoSocketProtectionSnapshot {
        return synchronized(stateLock) {
            // Read terminal counts before attempts so a concurrent settlement cannot make the
            // resulting snapshot report more terminal outcomes than admitted attempts.
            val successes = successCount.get()
            val failures = failureCount.get()
            val attempts = attemptCount.get()
            AndroidMihomoSocketProtectionSnapshot(
                attached = state.active != null,
                generation = state.active?.generation ?: state.lastGeneration,
                attemptCount = attempts,
                successCount = successes,
                failureCount = failures,
                withoutOwnerCount = withoutOwnerCount.get(),
            )
        }
    }
}
