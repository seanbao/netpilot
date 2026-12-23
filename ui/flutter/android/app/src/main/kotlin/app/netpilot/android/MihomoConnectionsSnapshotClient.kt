package app.netpilot.android

import io.nekohasekai.mihomo.Mihomo
import org.json.JSONArray
import org.json.JSONObject
import java.io.IOException
import java.net.HttpURLConnection
import java.net.Proxy
import java.net.URL
import java.net.URLEncoder
import java.text.ParsePosition
import java.text.SimpleDateFormat
import java.util.Locale
import java.util.TimeZone
import java.util.concurrent.Semaphore
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean

internal enum class AndroidConnectionCloseResult(val wireValue: String) {
    Closed("closed"), AlreadyClosed("already_closed"), Failed("failed"),
}

internal data class AndroidCloseAllConnectionsResult(
    val status: String, val closedCount: Int, val failedCount: Int, val pendingCount: Int = 0,
) {
    fun toWire() = mapOf("status" to status, "closedCount" to closedCount, "failedCount" to failedCount, "pendingCount" to pendingCount)

    companion object {
        val Error = AndroidCloseAllConnectionsResult("error", 0, 0)

        fun decode(encoded: String): AndroidCloseAllConnectionsResult {
            val result = JSONObject(encoded)
            val closed = result.opt("closedCount") as? Int ?: return Error
            val failed = result.opt("failedCount") as? Int ?: return Error
            val pending = if (result.has("pendingCount")) result.opt("pendingCount") as? Int ?: return Error else 0
            if (closed < 0 || failed < 0 || pending < 0) return Error
            val status = result.optString("status")
            val valid = when (status) {
                "closed" -> failed == 0 && pending == 0
                "partial" -> pending > 0 || (closed > 0 && failed > 0)
                "error" -> closed == 0 && pending == 0
                else -> false
            }
            return if (valid) AndroidCloseAllConnectionsResult(status, closed, failed, pending) else Error
        }
    }
}

/** Connection mutations use only the authenticated, session-local controller. */
internal class MihomoConnectionsSnapshotClient(
    private val clashPort: Int,
    private val controllerSecret: String,
    private val openConnection: (URL) -> HttpURLConnection = {
        it.openConnection(Proxy.NO_PROXY) as HttpURLConnection
    },
) {
    fun closeConnection(connectionId: String): AndroidConnectionCloseResult {
        if (!trackerId.matches(connectionId)) return AndroidConnectionCloseResult.Failed
        val segment = URLEncoder.encode(connectionId, Charsets.UTF_8.name())
        return when (delete("/connections/$segment")) {
            HttpURLConnection.HTTP_NO_CONTENT -> AndroidConnectionCloseResult.Closed
            HttpURLConnection.HTTP_NOT_FOUND -> AndroidConnectionCloseResult.AlreadyClosed
            else -> AndroidConnectionCloseResult.Failed
        }
    }

    private fun delete(path: String): Int? {
        if (clashPort !in 1..65535 || !secret.matches(controllerSecret)) return null
        var connection: HttpURLConnection? = null
        return try {
            connection = openConnection(URL("http://127.0.0.1:$clashPort$path"))
            connection.requestMethod = "DELETE"
            connection.instanceFollowRedirects = false
            connection.connectTimeout = 1_000
            connection.readTimeout = 1_000
            connection.setRequestProperty("Authorization", "Bearer $controllerSecret")
            connection.responseCode
        } catch (_: IOException) {
            null
        } finally {
            connection?.disconnect()
        }
    }

    private companion object {
        val trackerId = Regex("[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}")
        val secret = Regex("[0-9a-f]{64}")
    }
}

internal interface RuntimeConnectionSnapshotHandler {
    fun connected()
    fun disconnected(message: String)
    fun currentPresentation(): RuntimeRoutePresentation? = null
    fun writeConnectionSnapshots(
        snapshots: List<RuntimeConnectionSnapshot>,
        presentation: RuntimeRoutePresentation? = currentPresentation(),
    )
    fun writeSessionNodeTraffic(traffic: Map<String, AndroidNodeTraffic>?) = Unit
    fun sampleNotificationSpeed(hasActiveConnections: Boolean) = Unit
    fun hasPendingConnectionRetry(): Boolean = false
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
    override fun create(handler: RuntimeConnectionSnapshotHandler): RuntimeCommandClientConnection {
        val waiter = Mihomo.newConnectionMonitorWaiter()
        return MihomoRuntimeCommandClientConnection(
            handler = handler,
            connectionsDeltaJSON = Mihomo::connectionsMonitorDeltaJSON,
            idle = object : MihomoConnectionIdleWait {
                override fun arm() = waiter.arm()
                override fun awaitActivity() = waiter.waitForActivity()
                override fun disarm() = waiter.disarm()
                override fun close() = waiter.close()
            },
        )
    }
}

internal interface MihomoConnectionIdleWait : AutoCloseable {
    fun arm(): Boolean
    fun awaitActivity()
    fun disarm()
}

/** Blocking snapshot poller; its process-owned thread is bounded by RuntimeConnectionMonitor. */
internal class MihomoRuntimeCommandClientConnection(
    private val handler: RuntimeConnectionSnapshotHandler,
    private val connectionsDeltaJSON: (String) -> String,
    private val pollIntervalMs: Long = 1_000L,
    private val nowMs: () -> Long = System::currentTimeMillis,
    private val idle: MihomoConnectionIdleWait? = null,
) : RuntimeCommandClientConnection {
    private val stopped = AtomicBoolean(false)
    private val wakeSignal = Semaphore(0)
    private val cursor = MihomoConnectionDeltaCursor(nowMs)

    init {
        require(pollIntervalMs > 0L) { "Mihomo connection poll interval must be positive" }
    }

    override fun connect() {
        try {
            while (!stopped.get()) {
                val armed = !cursor.hasActiveConnections && idle?.arm() == true
                readSnapshot(initial = cursor.token.isEmpty())
                if (stopped.get()) break
                val nextPoll = System.nanoTime() + TimeUnit.MILLISECONDS.toNanos(pollIntervalMs)
                if (armed) {
                    if (!cursor.hasActiveConnections && !handler.hasPendingConnectionRetry()) {
                        idle.awaitActivity()
                    }
                    idle.disarm()
                }
                // Keep the normal sampling cadence during bursts. After a long idle,
                // the first flow is observable immediately.
                wakeSignal.tryAcquire(nextPoll - System.nanoTime(), TimeUnit.NANOSECONDS)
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
        } finally {
            idle?.close()
        }
    }

    private fun readSnapshot(initial: Boolean) {
        // A native fallback is valid at read time. Never relabel a delayed
        // result with a publication installed while this call was in flight.
        val presentation = handler.currentPresentation()
        // Take the poll clock before JNI. A short flow may close while
        // native is serializing an active row or the Host waits to drain it.
        val readStartedAt = nowMs()
        val delta = cursor.accept(connectionsDeltaJSON(cursor.token), readStartedAt)
        check(!initial || cursor.token.isNotEmpty()) { "Mihomo connection monitor did not return an initial snapshot" }
        if (stopped.get()) return
        if (initial) handler.connected()
        delta.nodeTraffic?.let(handler::writeSessionNodeTraffic)
        // Empty polls are retry ticks for a preserved failed observation batch.
        handler.writeConnectionSnapshots(delta.snapshots, presentation)
        handler.sampleNotificationSpeed(cursor.hasActiveConnections)
    }

    override fun disconnect() {
        stopped.set(true)
        wakeSignal.release()
        idle?.close()
    }
}

internal data class MihomoConnectionDelta(
    val snapshots: List<RuntimeConnectionSnapshot> = emptyList(),
    val nodeTraffic: Map<String, AndroidNodeTraffic>? = null,
)

/** Consumes native events. Only a full catchup needs to reconcile the active set. */
internal class MihomoConnectionDeltaCursor(
    private val nowMs: () -> Long = System::currentTimeMillis,
    private val elapsedMs: () -> Long = { System.nanoTime() / 1_000_000L },
    private val parseTimestamp: (String, Long) -> Long = MihomoConnectionTimestampCache()::parse,
) {
    var token = ""
        private set
    private var epoch: String? = null
    private val active = mutableMapOf<String, RuntimeConnectionSnapshot>()
    val hasActiveConnections: Boolean get() = active.isNotEmpty()
    private val recentlyClosed = linkedMapOf<String, Long>()

    fun accept(json: String, readStartedAt: Long = 0L): MihomoConnectionDelta {
        if (json.isEmpty()) return EMPTY_DELTA
        val root = JSONObject(json)
        val nextEpoch = root.getString("epoch")
        val nextToken = root.getString("cursor")
        val full = root.getBoolean("full")
        check(nextEpoch.isNotEmpty() && nextToken.isNotEmpty() && (epoch != null || full))
        // The Host replaces the poller when the TUN owner changes. A retired
        // poller must never attribute a successor's full catchup to its owner.
        check(epoch == null || nextEpoch == epoch) { "Mihomo connection monitor session changed" }
        val nodes = parseMihomoNodeTraffic(root)
        check(!(full || root.has("nodeTraffic")) || nodes != null) { "Mihomo node totals are invalid" }
        val now = nowMs().coerceAtLeast(1L)
        val elapsed = elapsedMs()
        val expired = recentlyClosed.entries.iterator()
        while (expired.hasNext()) {
            if (elapsed - expired.next().value <= TERMINAL_RETENTION_MS) break
            expired.remove()
        }
        val parsed = parseMihomoConnections(root, now, parseTimestamp, readStartedAt.takeIf { it in 1..now } ?: now)
        val missing = if (full) active.keys.toMutableSet() else null
        val events = buildList {
            for (snapshot in parsed) {
                missing?.remove(snapshot.id)
                if (snapshot.closed) {
                    active.remove(snapshot.id)
                    if (snapshot.id !in recentlyClosed) {
                        recentlyClosed[snapshot.id] = elapsed
                        add(snapshot)
                    }
                    continue
                }
                val event = if (snapshot.state == "new" && snapshot.id in active) {
                    snapshot.copy(state = "active")
                } else snapshot
                active[event.id] = event
                add(event)
            }
            // A reset can outlast native retention. Settle flows the Host
            // already saw using its last counters, as the full poller did.
            missing?.sorted()?.forEach { id ->
                val previous = checkNotNull(active.remove(id))
                recentlyClosed[id] = elapsed
                add(previous.copy(state = "closed", closed = true, closedAt = now))
            }
        }
        token = nextToken
        epoch = nextEpoch
        return MihomoConnectionDelta(events, nodes)
    }

    private companion object {
        val EMPTY_DELTA = MihomoConnectionDelta()
        const val TERMINAL_RETENTION_MS = 10_000L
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
    parseTimestamp: (String, Long) -> Long = MihomoTimestampParser()::parseWithFallback,
): List<RuntimeConnectionSnapshot> = parseMihomoConnections(JSONObject(json), nowMs, parseTimestamp)

internal fun parseMihomoNodeTraffic(root: JSONObject): Map<String, AndroidNodeTraffic>? {
    val nodes = root.optJSONObject("nodeTraffic") ?: return null
    return buildMap(nodes.length()) {
        for (name in nodes.keys()) {
            val row = nodes.optJSONObject(name) ?: return null
            val up = row.optLong("upload", -1)
            val down = row.optLong("download", -1)
            if (name.isBlank() || up < 0 || down < 0) return null
            put(name, AndroidNodeTraffic(up, down))
        }
    }
}

private fun parseMihomoConnections(
    root: JSONObject,
    nowMs: Long,
    parseTimestamp: (String, Long) -> Long,
    readStartedAt: Long = nowMs,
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
            val uid = metadata.opt("uid") as? Int
            val appOwner = if (
                value.opt("androidOwnerVerified") == true && metadata.optString("type") == "Tun" &&
                uid != null && uid > 0
            ) {
                val packageName = (metadata.opt("process") as? String)
                    ?.takeIf { it.length <= 255 && androidPackageName.matches(it) }
                AndroidLiveConnectionOwner(uid, packageName)
            } else null
            add(
                RuntimeConnectionSnapshot(
                    id = id,
                    state = when {
                        closed -> "closed"
                        value.optString("state") == "new" -> "new"
                        else -> "active"
                    },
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
                    sampledAt = if (closed) 0L else readStartedAt,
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
                    stallFallbackRecorded = value.opt("stallFallbackRecorded") == true,
                    routeSource = metadata.optString("routeSource"),
                    routeOriginalLeaf = metadata.optString("routeMatchedAdapter").trim(),
                    routeChangeReason = metadata.optString("routeChangeReason"),
                    routeGrantSHA256 = metadata.optString("routeGrantSha256"),
                    routeSelectionBasis = metadata.optString("routeSelectionBasis"),
                    routeCandidateCount = metadata.optInt("routeCandidateCount"),
                    routeDirectCandidate = metadata.optBoolean("routeDirectCandidate"),
                    routeDirectRaced = metadata.optBoolean("routeDirectRaced"),
                    routeServerHelloUs = metadata.optLong("routeServerHelloUs"),
                    routeDirectMissingIpVersion = metadata.optInt("routeDirectMissingIpVersion"),
                    routeTLSRaceSkip = metadata.optString("routeTLSRaceSkip"),
                    routeSelectionDetail = metadata.optString("routeSelectionDetail"),
                    routePriorDeliveryGapMs = metadata.optInt("routePriorDeliveryGapMs"),
                    appOwner = appOwner,
                    ownerQuery = if (!closed && appOwner == null && metadata.optString("type") == "Tun") {
                        tunOwnerQuery(metadata, destinationPort)
                    } else null,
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
private val androidPackageName = Regex("[A-Za-z][A-Za-z0-9_]*(\\.[A-Za-z][A-Za-z0-9_]*)+")

private fun tunOwnerQuery(metadata: JSONObject, destinationPort: Int): AndroidConnectionOwnerQuery? {
    val protocol = when (metadata.optString("network")) {
        "tcp" -> 6
        "udp" -> 17
        else -> return null
    }
    val sourcePort = metadata.optString("sourcePort").toIntOrNull() ?: return null
    if (sourcePort !in 1..65535 || destinationPort !in 1..65535) return null
    val source = metadata.optString("sourceIP")
    // Captured at TUN ingress. destinationIP can be rewritten or cleared by Fake-IP/DNS.
    val destination = metadata.optString("routeTargetOriginalIP")
    fun usable(ip: String) = ip.isNotEmpty() && ip != "::" && ip != "0.0.0.0" && '%' !in ip
    if (!usable(source) || !usable(destination)) return null
    return AndroidConnectionOwnerQuery(protocol, source, sourcePort, destination, destinationPort)
}

/** One session's foreground reads. Keep only tracker IDs between inspections. */
internal class MihomoLiveConnectionInspection(private val profileID: String, trackerLimit: Int) {
    private val inspectedIds = object : LinkedHashMap<String, String>(32, 0.75f, true) {
        override fun removeEldestEntry(eldest: Map.Entry<String, String>) = size > trackerLimit
    }

    fun trackerId(observationId: String): String? = synchronized(inspectedIds) { inspectedIds[observationId] }

    fun readOwners(
        snapshots: List<RuntimeConnectionSnapshot>,
        resolve: ((AndroidConnectionOwnerQuery) -> AndroidConnectionOwnerResolution)?,
    ): Map<String, AndroidLiveConnectionOwner> {
        val active = snapshots.filterNot { it.closed }
            .associateBy { RuntimeConnectionEventMapper.observationID(profileID, it) }
        // A displayed tracker can end before the tap. Keep its scoped ID so the controller
        // can confirm 404 even after the monitor has settled its terminal observation.
        synchronized(inspectedIds) {
            for ((observationId, snapshot) in active) inspectedIds[observationId] = snapshot.id
        }

        val lookedUp = mutableMapOf<AndroidConnectionOwnerQuery, AndroidLiveConnectionOwner?>()
        fun lookup(query: AndroidConnectionOwnerQuery): AndroidLiveConnectionOwner? {
            if (query in lookedUp) return lookedUp[query]
            if (resolve == null || lookedUp.size >= MAX_OWNER_LOOKUPS) return null
            val owner = try {
                val result = resolve(query)
                val name = result.packageNames.singleOrNull()
                    ?.takeIf { it.length <= 255 && androidPackageName.matches(it) }
                AndroidLiveConnectionOwner(result.uid, name)
            } catch (_: Exception) {
                null
            }
            lookedUp[query] = owner
            return owner
        }
        return buildMap {
            // The monitor moves each updated tracker to the end. Prioritize recent activity.
            for ((id, snapshot) in active.entries.toList().asReversed()) {
                val owner = snapshot.appOwner ?: snapshot.ownerQuery?.let(::lookup) ?: continue
                put(id, owner)
            }
        }
    }

    private companion object {
        const val MAX_OWNER_LOOKUPS = 32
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

/**
 * One snapshot poller owns this cache until disconnect; it shares the cursor's single-thread scope.
 * Two timestamps for each of the monitor's 512 tracked connections fit without eviction. Native
 * bursts can exceed that count, so the capacity is still a hard bound. Failed parses always keep
 * the current poll's fallback, including after wall-clock changes.
 */
internal class MihomoConnectionTimestampCache(
    private val maxEntries: Int = 1_024,
    private val parseValidTimestamp: (String) -> Long? = MihomoTimestampParser()::parse,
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

private val MIHOMO_TIMESTAMP = Regex("""\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.(\d{1,9}))?(?:Z|[+-]\d\d:\d\d)""")
private val MIHOMO_TIMESTAMP_PATTERNS = listOf(
    "yyyy-MM-dd'T'HH:mm:ss.SSSXXX",
    "yyyy-MM-dd'T'HH:mm:ssXXX",
)

// SimpleDateFormat is mutable. A cursor (or a standalone snapshot read) exclusively owns this parser.
internal class MihomoTimestampParser(
    createFormat: (String) -> SimpleDateFormat = { SimpleDateFormat(it, Locale.ROOT) },
) {
    private val formats by lazy(LazyThreadSafetyMode.NONE) {
        MIHOMO_TIMESTAMP_PATTERNS.map { pattern ->
            createFormat(pattern).apply {
                isLenient = false
                timeZone = TimeZone.getTimeZone("UTC")
            }
        }
    }
    private val position = ParsePosition(0)

    fun parseWithFallback(value: String, fallbackMs: Long): Long = parse(value.trim()) ?: fallbackMs

    fun parse(normalized: String): Long? {
        val timestamp = MIHOMO_TIMESTAMP.matchEntire(normalized) ?: return null
        // Native RFC3339 fractions are decimal seconds. SimpleDateFormat treats
        // ".9" as nine raw milliseconds, so pad short fractions as well as truncating long ones.
        val fraction = timestamp.groups[1]
        val compact = if (fraction == null || fraction.value.length == 3) normalized
            else normalized.replaceRange(fraction.range, fraction.value.take(3).padEnd(3, '0'))
        val format = formats[if (fraction == null) 1 else 0]
        position.index = 0
        position.errorIndex = -1
        val parsed = runCatching { format.parse(compact, position)?.time }.getOrNull()
        return parsed?.takeIf { it > 0L && position.index == compact.length }
    }
}
