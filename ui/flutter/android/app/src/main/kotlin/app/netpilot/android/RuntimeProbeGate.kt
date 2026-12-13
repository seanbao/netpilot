package app.netpilot.android

internal enum class RuntimeProbeTransport {
    Wifi,
    Ethernet,
    Cellular,
    Other,
}

internal data class RuntimeProbeEnvironment(
    val contextID: String,
    val transport: RuntimeProbeTransport,
    val metered: Boolean,
    val interactive: Boolean,
    val deviceIdle: Boolean,
) {
    init {
        require(
            contextID.isNotBlank() &&
                contextID == contextID.trim() &&
                contextID.length <= 256 &&
                contextID.none(Char::isISOControl),
        ) { "runtime probe context identity is invalid" }
    }

    val activeProbeLimit: Int
        get() = if (metered || transport == RuntimeProbeTransport.Cellular) 2 else 4

    val allowsActiveProbe: Boolean
        get() = interactive && !deviceIdle
}

internal data class RuntimeProbeStart(
    val token: Long,
    val key: String,
    val contextID: String,
    val scopedKey: String,
    val markedAtMs: Long,
    internal val previousProbeAtMs: Long?,
    internal val previousFailures: Int,
)

/**
 * One bounded scheduler authority for reactive probes.
 *
 * Suspicion, cooldown, backoff and pending work are all isolated by the opaque network context.
 * Policy presets may change thresholds upstream, but cannot select another scheduler.
 */
internal class RuntimeProbeGate(
    private val nowMs: () -> Long = { System.currentTimeMillis() },
    private val cooldownMs: Long = PROBE_COOLDOWN_MS,
    private val maxCooldownMs: Long = MAX_PROBE_COOLDOWN_MS,
    private val maxPendingProbes: Int = MAX_PENDING_PROBES,
    private val maxCooldownEntries: Int = MAX_COOLDOWN_ENTRIES,
    private val maxSuspectEntries: Int = MAX_SUSPECT_ENTRIES,
    private val suspectRetentionMs: Long = SUSPECT_RETENTION_MS,
) {
    private data class SuspectCounter(
        val count: Int,
        val firstSeenMs: Long,
        val connectionID: String,
        val closedAt: Long,
    )

    private data class ProbeState(
        val lastProbeAtMs: Long,
        val consecutiveFailures: Int,
    )

    private val lock = Any()
    private val probeStates = LinkedHashMap<String, ProbeState>(16, 0.75f, true)
    private val pending = HashMap<String, RuntimeProbeStart>()
    private val suspectCounts = LinkedHashMap<String, SuspectCounter>(16, 0.75f, true)
    private var nextToken = 0L

    init {
        require(cooldownMs >= 0L) { "cooldownMs must be non-negative" }
        require(maxCooldownMs >= cooldownMs) { "maxCooldownMs must cover the base cooldown" }
        require(maxPendingProbes in 1..4) { "maxPendingProbes must be within 1..4" }
        require(maxCooldownEntries >= maxPendingProbes) {
            "maxCooldownEntries must cover every pending probe"
        }
        require(maxSuspectEntries > 0) { "maxSuspectEntries must be positive" }
        require(suspectRetentionMs > 0L) { "suspectRetentionMs must be positive" }
    }

    private data class SuspectMatchKey(
        val policy: RuntimeMatchKey, val host: String, val port: Int, val network: String, val route: String,
    ) {
        fun cacheKey(): String = "${policy.cacheKey()}\u0000$host\u0000$port\u0000$network\u0000$route"
    }

    private fun suspectMatchKey(
        snapshot: RuntimeConnectionSnapshot,
        policyMatch: RuntimeMatchKey,
    ): SuspectMatchKey? {
        val host = snapshot.host.trim().trimEnd('.').lowercase()
        val network = snapshot.network.lowercase()
        if (
            host.isBlank() || host.length > MAX_PROBE_HOST_LENGTH || host.any(Char::isISOControl) ||
            snapshot.destinationPort !in 1..65535 || (network != "tcp" && network != "udp")
        ) return null
        val route = stableEvidenceID("route", snapshot.rule, snapshot.outbound, snapshot.routePlanWinnerAdapter,
            *snapshot.chain.toTypedArray())
        return SuspectMatchKey(policyMatch, host, snapshot.destinationPort, network, route)
    }

    fun shouldProbeSuspiciousHost(
        snapshot: RuntimeConnectionSnapshot,
        policy: RuntimeProbePolicy,
        policyMatch: RuntimeMatchKey,
        contextID: String,
    ): Boolean {
        if (!policy.enabled || contextID.isBlank() || !snapshot.closed || snapshot.id.isBlank() ||
            !RuntimeConnectionEventMapper.isSuspect(snapshot)
        ) return false
        val matchKey = suspectMatchKey(snapshot, policyMatch) ?: return false
        val key = scopedKey(contextID, matchKey.cacheKey())
        return synchronized(lock) {
            val now = nowMs()
            if (!isFresh(snapshot.closedAt, now, suspectRetentionMs)) return@synchronized false
            pruneExpiredSuspects(now)
            val previous = suspectCounts[key]
            // Parallel attempts (including a race loser) and redelivered terminal
            // snapshots do not count as a second independent attempt.
            if (previous != null &&
                (snapshot.id == previous.connectionID || snapshot.createdAt < previous.closedAt)
            ) return@synchronized false
            val threshold = maxOf(2, policy.suspectThreshold)
            val count = if (previous == null) 1 else minOf(previous.count, threshold - 1) + 1
            suspectCounts[key] = SuspectCounter(count, previous?.firstSeenMs ?: snapshot.closedAt, snapshot.id, snapshot.closedAt)
            trimSuspectsToCapacity()
            count >= threshold
        }
    }

    fun clearSuspect(snapshot: RuntimeConnectionSnapshot, policyMatch: RuntimeMatchKey, contextID: String) {
        if (snapshot.download <= 0 || contextID.isBlank()) return
        if (synchronized(lock) { suspectCounts.isEmpty() }) return
        val matchKey = suspectMatchKey(snapshot, policyMatch) ?: return
        synchronized(lock) {
            suspectCounts.remove(scopedKey(contextID, matchKey.cacheKey()))
        }
    }

    fun tryStartProbe(key: String, environment: RuntimeProbeEnvironment): RuntimeProbeStart? {
        if (key.isBlank() || key.length > MAX_PROBE_KEY_LENGTH || !environment.allowsActiveProbe) {
            return null
        }
        return synchronized(lock) {
            val now = nowMs()
            pruneExpiredCooldowns(now)
            val scopedKey = scopedKey(environment.contextID, key)
            if (pending.containsKey(scopedKey)) return@synchronized null
            val activeLimit = minOf(maxPendingProbes, environment.activeProbeLimit)
            if (pending.size >= activeLimit) return@synchronized null
            val previous = probeStates[scopedKey]
            if (previous != null && isFresh(
                    previous.lastProbeAtMs,
                    now,
                    cooldownFor(previous.consecutiveFailures),
                )
            ) {
                return@synchronized null
            }
            if (nextToken == Long.MAX_VALUE) return@synchronized null
            nextToken += 1L
            val start = RuntimeProbeStart(
                token = nextToken,
                key = key,
                contextID = environment.contextID,
                scopedKey = scopedKey,
                markedAtMs = now,
                previousProbeAtMs = previous?.lastProbeAtMs,
                previousFailures = previous?.consecutiveFailures ?: 0,
            )
            pending[scopedKey] = start
            probeStates[scopedKey] = ProbeState(now, start.previousFailures)
            trimCooldownsToCapacity()
            start
        }
    }

    fun finishProbe(start: RuntimeProbeStart, success: Boolean) {
        synchronized(lock) {
            if (pending[start.scopedKey] != start) return
            pending.remove(start.scopedKey)
            val failures = if (success) {
                0
            } else {
                minOf(start.previousFailures + 1, MAX_BACKOFF_EXPONENT)
            }
            probeStates[start.scopedKey] = ProbeState(nowMs(), failures)
            trimCooldownsToCapacity()
        }
    }

    fun rejectProbe(start: RuntimeProbeStart) {
        synchronized(lock) {
            if (pending[start.scopedKey] != start) return
            pending.remove(start.scopedKey)
            if (start.previousProbeAtMs == null) {
                probeStates.remove(start.scopedKey)
            } else {
                probeStates[start.scopedKey] = ProbeState(
                    lastProbeAtMs = start.previousProbeAtMs,
                    consecutiveFailures = start.previousFailures,
                )
            }
        }
    }

    fun pendingCount(): Int = synchronized(lock) { pending.size }

    internal fun trackedCooldownCount(): Int = synchronized(lock) {
        pruneExpiredCooldowns(nowMs())
        probeStates.size
    }

    internal fun trackedSuspectCount(): Int = synchronized(lock) {
        pruneExpiredSuspects(nowMs())
        suspectCounts.size
    }

    private fun pruneExpiredCooldowns(now: Long) {
        val iterator = probeStates.entries.iterator()
        while (iterator.hasNext()) {
            val entry = iterator.next()
            if (
                !pending.containsKey(entry.key) &&
                !isFresh(
                    entry.value.lastProbeAtMs,
                    now,
                    cooldownFor(entry.value.consecutiveFailures),
                )
            ) {
                iterator.remove()
            }
        }
    }

    private fun trimCooldownsToCapacity() {
        while (probeStates.size > maxCooldownEntries) {
            val iterator = probeStates.entries.iterator()
            var removed = false
            while (iterator.hasNext()) {
                val entry = iterator.next()
                if (!pending.containsKey(entry.key)) {
                    iterator.remove()
                    removed = true
                    break
                }
            }
            check(removed) { "cooldown capacity is smaller than the pending probe set" }
        }
    }

    private fun pruneExpiredSuspects(now: Long) {
        val iterator = suspectCounts.entries.iterator()
        while (iterator.hasNext()) {
            if (!isFresh(iterator.next().value.firstSeenMs, now, suspectRetentionMs)) {
                iterator.remove()
            }
        }
    }

    private fun trimSuspectsToCapacity() {
        while (suspectCounts.size > maxSuspectEntries) {
            val iterator = suspectCounts.entries.iterator()
            check(iterator.hasNext()) { "suspect counter capacity trim lost its source entry" }
            iterator.next()
            iterator.remove()
        }
    }

    private fun cooldownFor(consecutiveFailures: Int): Long {
        if (cooldownMs == 0L) return 0L
        var value = cooldownMs
        repeat(consecutiveFailures.coerceIn(0, MAX_BACKOFF_EXPONENT)) {
            value = if (value > maxCooldownMs / 2L) maxCooldownMs else value * 2L
        }
        return minOf(value, maxCooldownMs)
    }

    private fun isFresh(timestampMs: Long, now: Long, retentionMs: Long): Boolean {
        if (retentionMs == 0L || now < timestampMs) return false
        val expiresAt = if (timestampMs > Long.MAX_VALUE - retentionMs) {
            Long.MAX_VALUE
        } else {
            timestampMs + retentionMs
        }
        return now < expiresAt
    }

    private fun scopedKey(contextID: String, key: String): String = "$contextID\u0000$key"

    private companion object {
        const val PROBE_COOLDOWN_MS = 60_000L
        const val MAX_PROBE_COOLDOWN_MS = 10 * 60_000L
        const val MAX_PENDING_PROBES = 4
        const val MAX_COOLDOWN_ENTRIES = 4_096
        const val MAX_SUSPECT_ENTRIES = 4_096
        const val SUSPECT_RETENTION_MS = 60_000L
        const val MAX_BACKOFF_EXPONENT = 8
        const val MAX_PROBE_HOST_LENGTH = 2_048
        const val MAX_PROBE_KEY_LENGTH = 4_096
    }
}
