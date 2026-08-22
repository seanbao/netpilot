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
}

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
            val initial = differ.accept(connectionsJSON())
            if (stopped.get()) return
            handler.connected()
            handler.writeConnectionSnapshots(initial)
            while (!stopped.get()) {
                wakeSignal.tryAcquire(pollIntervalMs, TimeUnit.MILLISECONDS)
                if (stopped.get()) break
                val snapshots = differ.accept(connectionsJSON())
                // Empty polls are retry ticks for a preserved failed observation batch.
                handler.writeConnectionSnapshots(snapshots)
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

    override fun disconnect() {
        stopped.set(true)
        wakeSignal.release()
    }
}

internal class MihomoConnectionSnapshotDiffer(
    private val nowMs: () -> Long = System::currentTimeMillis,
    private val activeHeartbeatIntervalMs: Long = ACTIVE_HEARTBEAT_INTERVAL_MS,
) {
    private var active = emptyMap<String, RuntimeConnectionSnapshot>()
    private var retainedClosedIDs = emptySet<String>()
    private val lastEmittedAtByID = mutableMapOf<String, Long>()

    init {
        require(activeHeartbeatIntervalMs > 0L) {
            "Mihomo connection heartbeat interval must be positive"
        }
    }

    fun accept(json: String): List<RuntimeConnectionSnapshot> {
        val now = nowMs().coerceAtLeast(1L)
        val parsed = parseMihomoConnections(json, now)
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
            if (
                previous == null ||
                previous != snapshot.copy(state = previous.state) ||
                heartbeatDue
            ) {
                events += snapshot.copy(state = state, closed = false, closedAt = 0L)
                lastEmittedAtByID[id] = now
            }
        }
        retainedClosed.toSortedMap().forEach { (id, snapshot) ->
            if (id !in retainedClosedIDs) {
                events += snapshot.copy(state = "closed", closed = true)
            }
            lastEmittedAtByID.remove(id)
        }
        active.toSortedMap().forEach { (id, previous) ->
            if (id !in current && id !in retainedClosed) {
                events += previous.copy(state = "closed", closed = true, closedAt = now)
                lastEmittedAtByID.remove(id)
            }
        }
        active = current
        retainedClosedIDs = retainedClosed.keys
        return events
    }

    private companion object {
        const val ACTIVE_HEARTBEAT_INTERVAL_MS = 10_000L
    }
}

internal fun parseMihomoConnections(json: String, nowMs: Long): List<RuntimeConnectionSnapshot> {
    val root = JSONObject(json)
    val connections = root.optJSONArray("connections") ?: JSONArray()
    return buildList(connections.length()) {
        for (index in 0 until connections.length()) {
            val value = connections.optJSONObject(index) ?: continue
            val id = value.optString("id").trim()
            if (id.isEmpty()) continue
            val metadata = value.optJSONObject("metadata") ?: JSONObject()
            val chain = value.optJSONArray("chains").toStringList()
            val host = metadata.optString("host").trim().ifBlank {
                metadata.optString("destinationIP").trim()
            }
            // RuntimeObservation.destination is the destination requested by the
            // captured client, not the remote endpoint of the selected proxy.
            // Mihomo's remoteDestination describes the latter and can omit the
            // requested port, which makes both the realtime UI and probe matching
            // attribute traffic to the proxy server instead of the browser target.
            val destination = joinMihomoDestination(
                metadata.optString("destinationIP").trim().ifBlank { host },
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
                    createdAt = parseMihomoStart(value.optString("start"), nowMs),
                    closedAt = if (closed) parseMihomoTimestamp(closedAtText, nowMs) else 0L,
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
                    network = metadata.optString("network").trim().lowercase(),
                ),
            )
        }
    }
}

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

private fun parseMihomoStart(value: String, fallbackMs: Long): Long =
    parseMihomoTimestamp(value, fallbackMs)

private fun parseMihomoTimestamp(value: String, fallbackMs: Long): Long {
    val normalized = value.trim()
    if (normalized.isBlank()) return fallbackMs
    val compact = normalized.replace(Regex("(\\.\\d{3})\\d+(?=Z|[+-]\\d{2}:?\\d{2}$)"), "\$1")
    val patterns = listOf(
        "yyyy-MM-dd'T'HH:mm:ss.SSSXXX",
        "yyyy-MM-dd'T'HH:mm:ssXXX",
    )
    for (pattern in patterns) {
        val parsed = runCatching {
            SimpleDateFormat(pattern, Locale.ROOT).apply {
                isLenient = false
                timeZone = TimeZone.getTimeZone("UTC")
            }.parse(compact)?.time
        }.getOrNull()
        if (parsed != null && parsed > 0L) return parsed
    }
    return fallbackMs
}
