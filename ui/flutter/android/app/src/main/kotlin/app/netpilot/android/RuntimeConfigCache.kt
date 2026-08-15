package app.netpilot.android

import java.util.concurrent.atomic.AtomicReference

internal class RuntimeConfigCache(
    private val profileID: String,
    private val runtimeSnapshotProvider: AndroidRuntimeSnapshotProvider,
    private val nowMs: () -> Long = { System.currentTimeMillis() },
    private val ttlMs: Long = RUNTIME_CONFIG_CACHE_MS,
    private val resolveLogLevel: (AndroidRuntimeSnapshot) -> String = { it.policy.logLevel },
) {
    private data class State(
        val data: AndroidRuntimeSnapshot?,
        val cachedAtMs: Long,
        val logLevel: String,
    )

    private val state = AtomicReference(emptyState())

    init {
        require(ttlMs >= 0L) { "runtime config cache TTL must not be negative" }
    }

    fun data(force: Boolean = false): AndroidRuntimeSnapshot? {
        val now = nowMs()
        val before = state.get()
        if (!force && before.data != null && now - before.cachedAtMs < ttlMs) {
            return before.data
        }
        val refreshed = runCatching { runtimeSnapshotProvider.read(profileID) }.getOrNull()
            ?: return state.get().data
        val next = State(
            data = refreshed,
            cachedAtMs = nowMs(),
            logLevel = resolveLogLevel(refreshed),
        )
        // A concurrent clear or newer update owns the next epoch. Never republish a stale provider
        // result after stop/replacement, and return the winner as one coherent snapshot.
        return if (state.compareAndSet(before, next)) refreshed else state.get().data
    }

    fun update(data: AndroidRuntimeSnapshot) {
        state.set(
            State(
                data = data,
                cachedAtMs = nowMs(),
                logLevel = resolveLogLevel(data),
            ),
        )
    }

    fun currentLogLevel(): String = state.get().logLevel

    fun clear() {
        state.set(emptyState())
    }

    private companion object {
        const val RUNTIME_CONFIG_CACHE_MS = 5_000L
        fun emptyState() = State(data = null, cachedAtMs = 0L, logLevel = "error")
    }
}

internal fun runtimeAvailablePathLookup(data: AndroidRuntimeSnapshot?): Map<String, AndroidRuntimePath> {
    if (data == null) {
        return emptyMap()
    }
    val byTag = linkedMapOf<String, AndroidRuntimePath>()
    for (path in data.availablePaths) {
        val tag = path.tag
        if (tag.isNotBlank() && !byTag.containsKey(tag)) {
            byTag[tag] = path
        }
    }
    return byTag
}
