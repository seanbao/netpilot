package app.netpilot.android

import io.nekohasekai.mihomo.Mihomo
import org.json.JSONArray
import org.json.JSONObject
import java.text.SimpleDateFormat
import java.util.Locale
import java.util.TimeZone
import java.util.concurrent.Semaphore
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean

internal interface RuntimeConnectionSnapshotHandler {
    fun connected()
    fun disconnected(message: String)
    fun writeConnectionSnapshots(snapshots: List<RuntimeConnectionSnapshot>)
    fun writeSessionNodeTraffic(traffic: Map<String, AndroidNodeTraffic>?) = Unit
}

internal data class AndroidNodeTraffic(val upload: Long, val download: Long)

internal interface RuntimeCommandClientConnection {
    fun connect()
    fun disconnect()
}

internal fun interface RuntimeCommandClientFactory {
    fun create(handler: RuntimeConnectionSnapshotHandler): RuntimeCommandClientConnection
}

internal object MihomoRuntimeCommandClientFactory : RuntimeCommandClientFactory {
    override fun create(handler: RuntimeConnectionSnapshotHandler): RuntimeCommandClientConnection =
        MihomoRuntimeCommandClientConnection(
            handler = handler,
            connectionsJSON = Mihomo::connectionsJSON,
        )
}

/** Blocking snapshot poller; its process-owned thread is bounded by RuntimeConnectionMonitor. */
internal class MihomoRuntimeCommandClientConnection(
    private val handler: RuntimeConnectionSnapshotHandler,
    private val connectionsJSON: () -> String,
    private val pollIntervalMs: Long = 1_000L,
    private val nowMs: () -> Long = System::currentTimeMillis,
) : RuntimeCommandClientConnection {
    private val stopped = AtomicBoolean(false)
    private val wakeSignal = Semaphore(0)
    private val differ = MihomoConnectionSnapshotDiffer(nowMs)

    init {
        require(pollIntervalMs > 0L) { "Mihomo connection poll interval must be positive" }
    }

    override fun connect() {
        try {
            readSnapshot(initial = true)
            while (!stopped.get()) {
                wakeSignal.tryAcquire(pollIntervalMs, TimeUnit.MILLISECONDS)
                if (stopped.get()) break
                readSnapshot(initial = false)
            }
        } catch (failure: InterruptedException) {
            Thread.currentThread().interrupt()
            if (!stopped.get()) handler.disconnected("Mihomo connection poll was interrupted")
        } catch (failure: Throwable) {
            if (!stopped.get()) {
                handler.disconnected(
                    failure.message?.takeIf(String::isNotBlank)
                        ?: failure.javaClass.simpleName,
                )
            }
        }
    }

    private fun readSnapshot(initial: Boolean) {
        val root = JSONObject(connectionsJSON())
        val snapshots = differ.accept(root)
        if (stopped.get()) return
        if (initial) handler.connected()
        handler.writeSessionNodeTraffic(parseMihomoNodeTraffic(root))
        // Empty polls are retry ticks for a preserved failed observation batch.
        handler.writeConnectionSnapshots(snapshots)
    }

    override fun disconnect() {
        stopped.set(true)
        wakeSignal.release()
    }
}

internal class MihomoConnectionSnapshotDiffer(
    private val nowMs: () -> Long = System::currentTimeMillis,
    private val activeHeartbeatIntervalMs: Long = ACTIVE_HEARTBEAT_INTERVAL_MS,
    private val parseTimestamp: (String, Long) -> Long = MihomoConnectionTimestampCache()::parse,
) {
    private var active = emptyMap<String, RuntimeConnectionSnapshot>()
    private var retainedClosedIDs = emptySet<String>()
    private val lastEmittedAtByID = mutableMapOf<String, Long>()
    private val lastEmittedTransferSequenceByID = mutableMapOf<String, Long>()

    init {
        require(activeHeartbeatIntervalMs > 0L) {
            "Mihomo connection heartbeat interval must be positive"
        }
    }

    fun accept(json: String): List<RuntimeConnectionSnapshot> = accept(JSONObject(json))

    fun accept(root: JSONObject): List<RuntimeConnectionSnapshot> {
        val now = nowMs().coerceAtLeast(1L)
        val parsed = parseMihomoConnections(root, now, parseTimestamp)
        val current = parsed
            .asSequence()
            .filterNot(RuntimeConnectionSnapshot::closed)
            .associateBy(RuntimeConnectionSnapshot::id)
        val retainedClosed = parsed
            .asSequence()
            .filter(RuntimeConnectionSnapshot::closed)
            .associateBy(RuntimeConnectionSnapshot::id)
        val events = ArrayList<RuntimeConnectionSnapshot>(
            current.size + retainedClosed.size + active.size,
        )
        current.toSortedMap().forEach { (id, snapshot) ->
            val previous = active[id]
            val state = if (previous == null) "new" else "active"
            val lastEmittedAt = lastEmittedAtByID[id]
            val heartbeatDue = lastEmittedAt != null && (
                now < lastEmittedAt || now - lastEmittedAt >= activeHeartbeatIntervalMs
                )
            val sequence = snapshot.transferWindows.lastOrNull()?.sequence
            val lastSequence = lastEmittedTransferSequenceByID[id] ?: 0L
            // The native ring retains eight one-second windows. Waiting for the
            // ordinary ten-second heartbeat can evict an idle trial's evidence.
            // Flush four new windows together during its bounded lifetime; do
            // not add polls, probes, or per-second full telemetry for idle flows.
            val trialProgressDue = snapshot.routeTransferTrialIdentitySHA256.isNotEmpty() &&
                snapshot.routeAttemptBinding != null && snapshot.routeAttemptBindingIssue.isEmpty() &&
                snapshot.transferWindowIssue.isEmpty() && now >= snapshot.createdAt &&
                now - snapshot.createdAt < MAX_TRIAL_PROGRESS_AGE_MS && sequence != null &&
                sequence >= lastSequence && sequence - lastSequence >= TRIAL_PROGRESS_WINDOW_BATCH
            if (
                previous == null ||
                // Idle sampling alone must not turn the existing heartbeat into
                // a per-second full Core/report refresh. Byte changes still emit.
                previous != snapshot.copy(state = previous.state, transferWindows = previous.transferWindows) ||
                heartbeatDue || trialProgressDue
            ) {
                events += snapshot.copy(state = state, closed = false, closedAt = 0L)
                lastEmittedAtByID[id] = now
                lastEmittedTransferSequenceByID[id] = sequence ?: 0L
            }
        }
        retainedClosed.toSortedMap().forEach { (id, snapshot) ->
            if (id !in retainedClosedIDs) {
                events += snapshot.copy(state = "closed", closed = true)
            }
            lastEmittedAtByID.remove(id)
            lastEmittedTransferSequenceByID.remove(id)
        }
        active.toSortedMap().forEach { (id, previous) ->
            if (id !in current && id !in retainedClosed) {
                events += previous.copy(state = "closed", closed = true, closedAt = now)
                lastEmittedAtByID.remove(id)
                lastEmittedTransferSequenceByID.remove(id)
            }
        }
        active = current
        retainedClosedIDs = retainedClosed.keys
        return events
    }

    private companion object {
        const val ACTIVE_HEARTBEAT_INTERVAL_MS = 10_000L
        const val TRIAL_PROGRESS_WINDOW_BATCH = 4L
        const val MAX_TRIAL_PROGRESS_AGE_MS = 60_000L
    }
}

/** Logical target evidence; the native dialing Host and destination stay separate. */
internal fun nativeObservedTargetHost(metadata: JSONObject): String {
    if (
        metadata.optString("network") == "tcp" &&
        metadata.optString("routeTargetHostSource") == "sniffed" &&
        metadata.optString("routeTargetHostConfidence") == "observed"
    ) {
        val sniffHost = (metadata.opt("sniffHost") as? String)?.trim().orEmpty()
        if (sniffHost.isNotEmpty()) return sniffHost
    }
    return metadata.optString("host")
}

internal fun parseMihomoConnections(
    json: String,
    nowMs: Long,
    parseTimestamp: (String, Long) -> Long = ::parseMihomoTimestamp,
): List<RuntimeConnectionSnapshot> = parseMihomoConnections(JSONObject(json), nowMs, parseTimestamp)

internal fun parseMihomoNodeTraffic(root: JSONObject): Map<String, AndroidNodeTraffic>? {
    val nodes = root.optJSONObject("nodeTraffic") ?: return null
    val result = mutableMapOf<String, AndroidNodeTraffic>()
    for (name in nodes.keys()) {
        val row = nodes.optJSONObject(name) ?: return null
        val up = row.optLong("upload", -1)
        val down = row.optLong("download", -1)
        if (name.isBlank() || up < 0 || down < 0) return null
        result[name] = AndroidNodeTraffic(up, down)
    }
    return result.toMap()
}

private fun parseMihomoConnections(
    root: JSONObject,
    nowMs: Long,
    parseTimestamp: (String, Long) -> Long,
): List<RuntimeConnectionSnapshot> {
    val connections = root.optJSONArray("connections") ?: JSONArray()
    return buildList(connections.length()) {
        for (index in 0 until connections.length()) {
            val value = connections.optJSONObject(index) ?: continue
            val id = value.optString("id").trim()
            if (id.isEmpty()) continue
            val metadata = value.optJSONObject("metadata") ?: JSONObject()
            val chain = value.optJSONArray("chains").toStringList()
            val nativeHost = metadata.optString("host").trim()
            val host = nativeObservedTargetHost(metadata).trim().ifBlank {
                metadata.optString("destinationIP").trim()
            }
            // RuntimeObservation.destination is the destination requested by the
            // captured client, not the remote endpoint of the selected proxy.
            // Mihomo's remoteDestination describes the latter and can omit the
            // requested port, which makes both the realtime UI and probe matching
            // attribute traffic to the proxy server instead of the browser target.
            val destination = joinMihomoDestination(
                metadata.optString("destinationIP").trim().ifBlank { nativeHost },
                metadata.optString("destinationPort").trim(),
            )
            val destinationPort = metadata.optString("destinationPort").trim()
                .toIntOrNull()
                ?.takeIf { it in 1..65535 }
                ?: 0
            val ruleType = value.optString("rule").trim()
            val rulePayload = value.optString("rulePayload").trim()
            // Mihomo orders chains from the concrete inner node to the outer logical group.
            // Runtime policy paths name that logical group, so attribute samples to the last hop.
            val outbound = chain.lastOrNull().orEmpty()
            val closedAtText = value.optString("closedAt").trim()
            val closed = closedAtText.isNotEmpty()
            val transfer = parseRuntimeTransferWindows(value, closed)
            val attempt = parseRuntimeRouteAttemptBinding(metadata)
            add(
                RuntimeConnectionSnapshot(
                    id = id,
                    state = if (closed) "closed" else "active",
                    closed = closed,
                    host = host,
                    destination = destination,
                    rule = if (rulePayload.isBlank()) ruleType else "$ruleType,$rulePayload",
                    outbound = outbound,
                    outboundType = if (outbound.equals("DIRECT", ignoreCase = true)) {
                        "direct"
                    } else {
                        "proxy"
                    },
                    chain = chain,
                    upload = value.optLong("upload", 0L).coerceAtLeast(0L),
                    download = value.optLong("download", 0L).coerceAtLeast(0L),
                    createdAt = parseTimestamp(value.optString("start"), nowMs),
                    closedAt = if (closed) parseTimestamp(closedAtText, nowMs) else 0L,
                    destinationPort = destinationPort,
                    routeResolutionKind = metadata.optString("routeResolutionKind").trim(),
                    routeResolutionMode = metadata.optString("routeResolutionMode").trim(),
                    routeOriginalAdapter = metadata.optString("routeOriginalAdapter").trim(),
                    routeRuleFingerprint = metadata.optString("routeRuleFingerprint").trim(),
                    routePlanRecommendedAdapter = metadata
                        .optString("routePlanRecommendedAdapter").trim(),
                    routePlanSecondaryAdapter = metadata
                        .optString("routePlanSecondaryAdapter").trim(),
                    routePlanWinnerAdapter = metadata.optString("routePlanWinnerAdapter").trim(),
                    routePlanFailedAdapters = metadata
                        .optJSONArray("routePlanFailedAdapters").toStringList(),
                    routePlanGeneration = metadata.optLong("routePlanGeneration", 0L)
                        .coerceAtLeast(0L),
                    routePlanApplied = metadata.optBoolean("routePlanApplied", false),
                    routePlanHedged = metadata.optBoolean("routePlanHedged", false),
                    routeSource = metadata.optString("routeSource"),
                    routeOriginalLeaf = metadata.optString("routeMatchedAdapter").trim(),
                    routeChangeReason = metadata.optString("routeChangeReason"),
                    routeGrantSHA256 = metadata.optString("routeGrantSha256"),
                    network = metadata.optString("network").trim().lowercase(),
                    transferWindows = transfer.windows,
                    transferWindowIssue = transfer.issueCode,
                    routeAttemptBinding = attempt.binding,
                    routeAttemptBindingIssue = attempt.issueCode,
                    nativePlanCustody = parseRuntimeNativePlanCustody(metadata, attempt.binding),
                    routeTransferTrialIdentitySHA256 =
                        (metadata.opt("routeTransferTrialIdentitySha256") as? String)
                            ?.takeIf { TRANSFER_TRIAL_IDENTITY_PATTERN.matches(it) }.orEmpty(),
                ),
            )
        }
    }
}

private val TRANSFER_TRIAL_IDENTITY_PATTERN = Regex("sha256:[0-9a-f]{64}")

private fun JSONArray?.toStringList(): List<String> {
    if (this == null) return emptyList()
    return buildList(length()) {
        for (index in 0 until length()) {
            optString(index).trim().takeIf(String::isNotBlank)?.let(::add)
        }
    }
}

private fun joinMihomoDestination(host: String, port: String): String {
    if (host.isBlank()) return ""
    if (port.isBlank() || port == "0") return host
    return if (host.contains(':') && !host.startsWith('[')) "[$host]:$port" else "$host:$port"
}

/**
 * One snapshot poller owns this cache until disconnect; it shares the differ's single-thread scope.
 * Two timestamps for each of the monitor's 512 tracked connections fit without eviction. Native
 * bursts can exceed that count, so the capacity is still a hard bound. Failed parses always keep
 * the current poll's fallback, including after wall-clock changes.
 */
internal class MihomoConnectionTimestampCache(
    private val maxEntries: Int = 1_024,
    private val parseValidTimestamp: (String) -> Long? = ::parseValidMihomoTimestamp,
) {
    private val parsedByTimestamp = LinkedHashMap<String, Long>(16, 0.75f, true)

    init {
        require(maxEntries > 0) { "Mihomo timestamp cache capacity must be positive" }
    }

    fun parse(value: String, fallbackMs: Long): Long {
        val normalized = value.trim()
        if (normalized.isEmpty()) return fallbackMs
        parsedByTimestamp[normalized]?.let { return it }
        val parsed = parseValidTimestamp(normalized)?.takeIf { it > 0L } ?: return fallbackMs
        if (parsedByTimestamp.size >= maxEntries) {
            val eldest = parsedByTimestamp.entries.iterator()
            eldest.next()
            eldest.remove()
        }
        parsedByTimestamp[normalized] = parsed
        return parsed
    }
}

private fun parseMihomoTimestamp(value: String, fallbackMs: Long): Long =
    parseValidMihomoTimestamp(value.trim()) ?: fallbackMs

private val MIHOMO_SUB_MILLISECOND_DIGITS = Regex("(\\.\\d{3})\\d+(?=Z|[+-]\\d{2}:?\\d{2}$)")
private val MIHOMO_TIMESTAMP_PATTERNS = listOf(
    "yyyy-MM-dd'T'HH:mm:ss.SSSXXX",
    "yyyy-MM-dd'T'HH:mm:ssXXX",
)

private fun parseValidMihomoTimestamp(normalized: String): Long? {
    if (normalized.isBlank()) return null
    val compact = normalized.replace(MIHOMO_SUB_MILLISECOND_DIGITS, "\$1")
    for (pattern in MIHOMO_TIMESTAMP_PATTERNS) {
        val parsed = runCatching {
            SimpleDateFormat(pattern, Locale.ROOT).apply {
                isLenient = false
                timeZone = TimeZone.getTimeZone("UTC")
            }.parse(compact)?.time
        }.getOrNull()
        if (parsed != null && parsed > 0L) return parsed
    }
    return null
}
