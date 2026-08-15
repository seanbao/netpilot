package app.netpilot.android

import java.util.ArrayDeque

/** Non-executable metadata for one fully validated, foreground-acknowledged Service callback. */
internal data class AndroidVpnServiceVerifiedFrameworkStart(
    val ordinal: Long,
    val processID: Int,
    val startID: Int,
    val frameworkFlags: Int,
    val kind: Kind,
    val recordedUnixMs: Long,
    val recordedElapsedRealtimeMs: Long,
) {
    init {
        require(ordinal > 0) { "verified Service start ordinal must be positive" }
        require(processID > 0) { "verified Service start process ID must be positive" }
        require(startID > 0) { "verified Service start ID must be positive" }
        require(frameworkFlags >= 0) { "verified Service start flags must be non-negative" }
        require(recordedUnixMs > 0) { "verified Service start wall clock must be positive" }
        require(recordedElapsedRealtimeMs >= 0) {
            "verified Service start monotonic clock must be non-negative"
        }
    }

    val redelivered: Boolean
        get() = frameworkFlags and FRAMEWORK_START_FLAG_REDELIVERY != 0

    val retry: Boolean
        get() = frameworkFlags and FRAMEWORK_START_FLAG_RETRY != 0

    enum class Kind(val wireValue: String) {
        DurableDispatch("durable_dispatch"),
        DurableRecovery("durable_recovery"),
        StickyRecovery("sticky_recovery"),
        NotificationStop("notification_stop"),
    }

    companion object {
        // android.app.Service public framework constants. Keeping the decoded booleans derived
        // from the exact flags prevents a caller from recording contradictory attribution.
        private const val FRAMEWORK_START_FLAG_REDELIVERY = 0x1
        private const val FRAMEWORK_START_FLAG_RETRY = 0x2
    }
}

/**
 * Process-owned, bounded, read-only-after-publication evidence.
 *
 * This Store never retains an Intent, dispatch ticket, recovery generation, notification target,
 * or executable command. Debug diagnostics can inspect immutable callback metadata only.
 */
internal class AndroidVpnServiceVerifiedFrameworkStartEvidenceStore(
    private val capacity: Int = DEFAULT_CAPACITY,
) {
    private val values = ArrayDeque<AndroidVpnServiceVerifiedFrameworkStart>()
    private var nextOrdinal = 1L

    init {
        require(capacity > 0) { "verified Service start evidence capacity must be positive" }
    }

    @Synchronized
    fun record(
        processID: Int,
        startID: Int,
        frameworkFlags: Int,
        kind: AndroidVpnServiceVerifiedFrameworkStart.Kind,
        recordedUnixMs: Long,
        recordedElapsedRealtimeMs: Long,
    ): AndroidVpnServiceVerifiedFrameworkStart {
        check(nextOrdinal > 0) { "verified Service start evidence ordinal is exhausted" }
        val value = AndroidVpnServiceVerifiedFrameworkStart(
            ordinal = nextOrdinal,
            processID = processID,
            startID = startID,
            frameworkFlags = frameworkFlags,
            kind = kind,
            recordedUnixMs = recordedUnixMs,
            recordedElapsedRealtimeMs = recordedElapsedRealtimeMs,
        )
        nextOrdinal = if (nextOrdinal == Long.MAX_VALUE) 0 else nextOrdinal + 1
        if (values.size == capacity) values.removeFirst()
        values.addLast(value)
        return value
    }

    @Synchronized
    fun snapshot(): List<AndroidVpnServiceVerifiedFrameworkStart> = values.toList()

    private companion object {
        const val DEFAULT_CAPACITY = 32
    }
}

/** Process singleton written only after the raw Android Intent has crossed validation. */
internal object AndroidVpnServiceVerifiedFrameworkStartEvidence {
    private val store = AndroidVpnServiceVerifiedFrameworkStartEvidenceStore()

    fun record(
        processID: Int,
        startID: Int,
        frameworkFlags: Int,
        kind: AndroidVpnServiceVerifiedFrameworkStart.Kind,
        recordedUnixMs: Long,
        recordedElapsedRealtimeMs: Long,
    ): AndroidVpnServiceVerifiedFrameworkStart = store.record(
        processID = processID,
        startID = startID,
        frameworkFlags = frameworkFlags,
        kind = kind,
        recordedUnixMs = recordedUnixMs,
        recordedElapsedRealtimeMs = recordedElapsedRealtimeMs,
    )

    fun snapshot(): List<AndroidVpnServiceVerifiedFrameworkStart> = store.snapshot()
}
