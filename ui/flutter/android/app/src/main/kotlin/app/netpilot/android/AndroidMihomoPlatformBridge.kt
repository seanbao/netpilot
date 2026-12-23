package app.netpilot.android

import io.nekohasekai.mihomo.Platform
import io.nekohasekai.mihomo.ConnectionOwner
import java.util.concurrent.atomic.AtomicLong
import java.util.concurrent.locks.ReentrantReadWriteLock
import kotlin.concurrent.read
import kotlin.concurrent.write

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
        val backgroundAllowed: ((Long, Long) -> Boolean)?,
        val generation: Long,
    )

    private data class State(
        val active: Owner?,
        val lastGeneration: Long,
    )

    // Service changes drain admitted socket callbacks. Independent descriptors
    // may protect and bind in parallel, and a queued detach cannot starve.
    private val stateLock = ReentrantReadWriteLock(true)
    @Volatile private var state = State(active = null, lastGeneration = 0)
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
        backgroundAllowed: ((Long, Long) -> Boolean)? = null,
    ) {
        stateLock.write {
            val current = state
            check(current.active == null || current.active.token === token) {
                "Mihomo socket protector is already owned by another VpnService generation"
            }
            state = current.copy(
                active = Owner(
                    token = token,
                    protect = protect,
                    resolveOwner = resolveOwner,
                    backgroundAllowed = backgroundAllowed,
                    generation = Math.addExact(current.active?.generation ?: current.lastGeneration, 1L),
                ),
            )
        }
    }

    fun detach(token: Any) {
        stateLock.write {
            val current = state
            val active = current.active ?: return
            if (active.token !== token) return
            state = State(active = null, lastGeneration = active.generation)
        }
    }

    override fun backgroundHandshakeAllowed(networkGeneration: Long, revision: Long): Boolean {
        val current = state.active ?: return false
        // Do not hold the socket protection or lifecycle lock across Binder.
        return try {
            current.backgroundAllowed?.invoke(networkGeneration, revision) == true && state.active === current
        } catch (_: RuntimeException) {
            false
        }
    }

    override fun protectSocket(fd: Int): Boolean {
        // A caller queued behind detach must not invoke a replacement owner.
        val current = state.active
        return stateLock.read {
            if (current == null || current !== state.active) {
                withoutOwnerCount.incrementAndGet()
                return@read false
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
        val owner = state.active ?: return null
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
        return candidate.takeIf { state.active === owner }
    }

    internal fun hasOwnerForTests(): Boolean = state.active != null

    internal fun telemetrySnapshot(): AndroidMihomoSocketProtectionSnapshot {
        return stateLock.read {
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
