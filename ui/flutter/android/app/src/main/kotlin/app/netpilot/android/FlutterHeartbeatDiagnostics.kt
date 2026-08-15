package app.netpilot.android

import android.annotation.SuppressLint
import android.content.SharedPreferences
import app.netpilot.contract.v1.TunnelLifecycleState
import app.netpilot.contract.v1.UiLifecycleState
import app.netpilot.contract.v1.UiPointerEventKind
import java.util.concurrent.atomic.AtomicLong

internal class FlutterHeartbeatDiagnostics(
    private val prefs: SharedPreferences,
    private val androidInputDiagnostics: AndroidInputDiagnostics,
    private val nowMs: () -> Long = { System.currentTimeMillis() },
) : UiTelemetrySink {
    private val telemetryLock = Any()
    private val endedSessionFences = LinkedHashMap<String, Long>()
    private val lastPersistedWatchdogStallAt = AtomicLong(0L)

    // Keep one explicit Editor transaction without introducing a KTX runtime dependency.
    @SuppressLint("UseKtx")
    override fun submitHeartbeat(request: UiHeartbeatRequest): UiTelemetryReceipt = synchronized(telemetryLock) {
        val sessionID = request.sessionID.trim()
        if (sessionID.isEmpty() || request.sequence <= 0L) {
            return@synchronized receipt(
                request,
                UiTelemetryDisposition.RejectedInvalid,
                "session and positive sequence are required",
            )
        }
        endedSessionFences[sessionID]?.let { endedSequence ->
            return@synchronized receipt(
                request,
                UiTelemetryDisposition.RejectedEnded,
                "session already ended",
                sequence = endedSequence,
            )
        }
        val now = request.clientTimeMS.takeIf { it > 0 } ?: nowMs()
        val lifecycle = request.lifecycle.ifBlank { "unknown" }
        val previousSessionID = prefs.getString(FLUTTER_HEARTBEAT_SESSION_ID, "") ?: ""
        val sessionChanged = sessionID.isNotBlank() && previousSessionID.isNotBlank() && previousSessionID != sessionID
        val previousAt = prefs.getLong(FLUTTER_HEARTBEAT_LAST_AT, 0L)
        val previousForegroundAt = prefs.getLong(FLUTTER_HEARTBEAT_LAST_FOREGROUND_AT, 0L)
        val previousLifecycle = prefs.getString(FLUTTER_HEARTBEAT_LIFECYCLE, "") ?: ""
        val previousBusyPhase = prefs.getString(FLUTTER_HEARTBEAT_BUSY_PHASE, "") ?: ""
        val previousSequence = prefs.getLong(FLUTTER_HEARTBEAT_SEQUENCE, 0L)
        if (!sessionChanged && previousSessionID == sessionID) {
            if (prefs.getBoolean(FLUTTER_HEARTBEAT_CLEAN_SHUTDOWN, false)) {
                return@synchronized receipt(
                    request,
                    UiTelemetryDisposition.RejectedEnded,
                    "session already ended",
                    sequence = prefs.getLong(FLUTTER_HEARTBEAT_ENDED_SEQUENCE, previousSequence),
                )
            }
            if (request.sequence <= previousSequence) {
                return@synchronized receipt(
                    request,
                    UiTelemetryDisposition.RejectedStaleSequence,
                    "heartbeat sequence must increase strictly",
                    sequence = previousSequence,
                )
            }
        } else if (sessionChanged) {
            val previousBoundary = maxOf(
                previousAt,
                prefs.getLong(FLUTTER_HEARTBEAT_ENDED_AT, 0L),
            )
            if (now <= previousBoundary) {
                return@synchronized receipt(
                    request,
                    UiTelemetryDisposition.RejectedStaleSession,
                    "new session heartbeat does not advance the previous session time fence",
                )
            }
        }
        val editor = prefs.edit()
        if (sessionChanged) {
            val restartGap = if (previousAt > 0 && now >= previousAt) now - previousAt else 0L
            val sinceLastForeground = if (previousForegroundAt > 0 && now >= previousForegroundAt) {
                now - previousForegroundAt
            } else {
                0L
            }
            editor
                .putString(FLUTTER_PREVIOUS_SESSION_ID, previousSessionID)
                .putLong(FLUTTER_PREVIOUS_SESSION_LAST_AT, previousAt)
                .putLong(FLUTTER_PREVIOUS_SESSION_LAST_FOREGROUND_AT, previousForegroundAt)
                .putLong(FLUTTER_PREVIOUS_SESSION_RESTART_GAP_MS, restartGap)
                .putLong(FLUTTER_PREVIOUS_SESSION_SINCE_LAST_FOREGROUND_MS, sinceLastForeground)
                .putLong(FLUTTER_PREVIOUS_SESSION_COUNT, prefs.getLong(FLUTTER_HEARTBEAT_COUNT, 0L))
                .putLong(FLUTTER_PREVIOUS_SESSION_MAX_GAP_MS, prefs.getLong(FLUTTER_HEARTBEAT_MAX_GAP_MS, 0L))
                .putLong(
                    FLUTTER_PREVIOUS_SESSION_MAX_FOREGROUND_GAP_MS,
                    prefs.getLong(FLUTTER_HEARTBEAT_MAX_FOREGROUND_GAP_MS, 0L),
                )
                .putLong(FLUTTER_PREVIOUS_SESSION_MAX_LAG_MS, prefs.getLong(FLUTTER_HEARTBEAT_MAX_LAG_MS, 0L))
                .putLong(FLUTTER_PREVIOUS_SESSION_FRAME_COUNT, prefs.getLong(FLUTTER_FRAME_COUNT, 0L))
                .putLong(FLUTTER_PREVIOUS_SESSION_FRAME_SLOW_COUNT, prefs.getLong(FLUTTER_FRAME_SLOW_COUNT, 0L))
                .putLong(FLUTTER_PREVIOUS_SESSION_FRAME_FROZEN_COUNT, prefs.getLong(FLUTTER_FRAME_FROZEN_COUNT, 0L))
                .putLong(FLUTTER_PREVIOUS_SESSION_FRAME_MAX_BUILD_MS, prefs.getLong(FLUTTER_FRAME_MAX_BUILD_MS, 0L))
                .putLong(FLUTTER_PREVIOUS_SESSION_FRAME_MAX_RASTER_MS, prefs.getLong(FLUTTER_FRAME_MAX_RASTER_MS, 0L))
                .putLong(FLUTTER_PREVIOUS_SESSION_FRAME_MAX_TOTAL_MS, prefs.getLong(FLUTTER_FRAME_MAX_TOTAL_MS, 0L))
                .putLong(FLUTTER_PREVIOUS_SESSION_FRAME_LAST_SLOW_AT, prefs.getLong(FLUTTER_FRAME_LAST_SLOW_AT, 0L))
                .putLong(
                    FLUTTER_PREVIOUS_SESSION_INPUT_POINTER_DOWN_COUNT,
                    prefs.getLong(FLUTTER_INPUT_POINTER_DOWN_COUNT, 0L),
                )
                .putLong(
                    FLUTTER_PREVIOUS_SESSION_INPUT_POINTER_UP_COUNT,
                    prefs.getLong(FLUTTER_INPUT_POINTER_UP_COUNT, 0L),
                )
                .putLong(
                    FLUTTER_PREVIOUS_SESSION_INPUT_POINTER_CANCEL_COUNT,
                    prefs.getLong(FLUTTER_INPUT_POINTER_CANCEL_COUNT, 0L),
                )
                .putLong(
                    FLUTTER_PREVIOUS_SESSION_INPUT_LAST_POINTER_AT,
                    prefs.getLong(FLUTTER_INPUT_LAST_POINTER_AT, 0L),
                )
                .putString(
                    FLUTTER_PREVIOUS_SESSION_INPUT_LAST_POINTER_KIND,
                    prefs.getString(FLUTTER_INPUT_LAST_POINTER_KIND, "") ?: "",
                )
                .putLong(
                    FLUTTER_PREVIOUS_SESSION_SINCE_LAST_INPUT_MS,
                    prefs.getLong(FLUTTER_INPUT_LAST_POINTER_AT, 0L).let { lastInputAt ->
                        if (lastInputAt > 0L && now >= lastInputAt) now - lastInputAt else 0L
                    },
                )
                .putBoolean(FLUTTER_PREVIOUS_SESSION_BUSY, prefs.getBoolean(FLUTTER_HEARTBEAT_BUSY, false))
                .putString(FLUTTER_PREVIOUS_SESSION_BUSY_PHASE, previousBusyPhase)
                .putBoolean(
                    FLUTTER_PREVIOUS_SESSION_RUNTIME_REFRESH,
                    prefs.getBoolean(FLUTTER_HEARTBEAT_RUNTIME_REFRESH, false),
                )
                .putBoolean(
                    FLUTTER_PREVIOUS_SESSION_STARTUP_SELF_TEST,
                    prefs.getBoolean(FLUTTER_HEARTBEAT_STARTUP_SELF_TEST, false),
                )
                .putBoolean(
                    FLUTTER_PREVIOUS_SESSION_EXPORT_DIAGNOSTICS,
                    prefs.getBoolean(FLUTTER_HEARTBEAT_EXPORT_DIAGNOSTICS, false),
                )
                .putString(FLUTTER_PREVIOUS_SESSION_LIFECYCLE, previousLifecycle)
                .putString(
                    FLUTTER_PREVIOUS_SESSION_TUNNEL_STATUS,
                    prefs.getString(FLUTTER_HEARTBEAT_TUNNEL_STATUS, "") ?: "",
                )
                .putBoolean(
                    FLUTTER_PREVIOUS_SESSION_CLEAN_SHUTDOWN,
                    prefs.getBoolean(FLUTTER_HEARTBEAT_CLEAN_SHUTDOWN, false),
                )
                .putLong(FLUTTER_PREVIOUS_SESSION_ENDED_AT, prefs.getLong(FLUTTER_HEARTBEAT_ENDED_AT, 0L))
                .putString(
                    FLUTTER_PREVIOUS_SESSION_END_REASON,
                    prefs.getString(FLUTTER_HEARTBEAT_END_REASON, "") ?: "",
                )
            androidInputDiagnostics.capturePreviousSession(editor, now)
        }
        val gapBaseAt = if (sessionChanged) 0L else previousAt
        val gapBaseLifecycle = if (sessionChanged) "" else previousLifecycle
        val gap = if (gapBaseAt > 0 && now >= gapBaseAt) now - gapBaseAt else 0L
        val previousMaxGap = if (sessionChanged) 0L else prefs.getLong(FLUTTER_HEARTBEAT_MAX_GAP_MS, 0L)
        val maxGap = maxOf(previousMaxGap, gap)
        val previousMaxForegroundGap =
            if (sessionChanged) 0L else prefs.getLong(FLUTTER_HEARTBEAT_MAX_FOREGROUND_GAP_MS, 0L)
        val maxForegroundGap = if (gapBaseLifecycle == "resumed" && gap > 0) {
            maxOf(previousMaxForegroundGap, gap)
        } else {
            previousMaxForegroundGap
        }
        val lastLag = request.eventLoopLagMS.coerceAtLeast(0L)
        val previousMaxLag = if (sessionChanged) 0L else prefs.getLong(FLUTTER_HEARTBEAT_MAX_LAG_MS, 0L)
        val maxLag = maxOf(
            previousMaxLag,
            request.maxEventLoopLagMS.coerceAtLeast(0L),
            lastLag,
        )
        val startedAt = if (sessionChanged || prefs.getLong(FLUTTER_HEARTBEAT_SESSION_STARTED_AT, 0L) == 0L) {
            now
        } else {
            prefs.getLong(FLUTTER_HEARTBEAT_SESSION_STARTED_AT, now)
        }
        val lastForegroundAt = if (lifecycle == "resumed") {
            now
        } else if (sessionChanged) {
            0L
        } else {
            previousForegroundAt
        }
        editor
            .putString(FLUTTER_HEARTBEAT_SESSION_ID, sessionID)
            .putLong(FLUTTER_HEARTBEAT_SEQUENCE, request.sequence)
            .putLong(FLUTTER_HEARTBEAT_SESSION_STARTED_AT, startedAt)
            .putLong(FLUTTER_HEARTBEAT_LAST_AT, now)
            .putLong(FLUTTER_HEARTBEAT_LAST_FOREGROUND_AT, lastForegroundAt)
            .putLong(
                FLUTTER_HEARTBEAT_COUNT,
                (if (sessionChanged) 0L else prefs.getLong(FLUTTER_HEARTBEAT_COUNT, 0L)) + 1L,
            )
            .putLong(FLUTTER_HEARTBEAT_LAST_GAP_MS, gap)
            .putLong(FLUTTER_HEARTBEAT_MAX_GAP_MS, maxGap)
            .putLong(FLUTTER_HEARTBEAT_LAST_LAG_MS, lastLag)
            .putLong(FLUTTER_HEARTBEAT_MAX_LAG_MS, maxLag)
            .putLong(FLUTTER_HEARTBEAT_MAX_FOREGROUND_GAP_MS, maxForegroundGap)
            .putLong(FLUTTER_FRAME_COUNT, request.frameCount.coerceAtLeast(0L))
            .putLong(FLUTTER_FRAME_SLOW_COUNT, request.frameSlowCount.coerceAtLeast(0L))
            .putLong(FLUTTER_FRAME_FROZEN_COUNT, request.frameFrozenCount.coerceAtLeast(0L))
            .putLong(FLUTTER_FRAME_MAX_BUILD_MS, request.frameMaxBuildMS.coerceAtLeast(0L))
            .putLong(FLUTTER_FRAME_MAX_RASTER_MS, request.frameMaxRasterMS.coerceAtLeast(0L))
            .putLong(FLUTTER_FRAME_MAX_TOTAL_MS, request.frameMaxTotalMS.coerceAtLeast(0L))
            .putLong(FLUTTER_FRAME_LAST_SLOW_AT, request.frameLastSlowAt.coerceAtLeast(0L))
            .putLong(FLUTTER_INPUT_POINTER_DOWN_COUNT, request.inputPointerDownCount.coerceAtLeast(0L))
            .putLong(FLUTTER_INPUT_POINTER_UP_COUNT, request.inputPointerUpCount.coerceAtLeast(0L))
            .putLong(
                FLUTTER_INPUT_POINTER_CANCEL_COUNT,
                request.inputPointerCancelCount.coerceAtLeast(0L),
            )
            .putLong(
                FLUTTER_INPUT_LAST_POINTER_DOWN_AT,
                request.inputLastPointerDownAt.coerceAtLeast(0L),
            )
            .putLong(
                FLUTTER_INPUT_LAST_POINTER_UP_AT,
                request.inputLastPointerUpAt.coerceAtLeast(0L),
            )
            .putLong(
                FLUTTER_INPUT_LAST_POINTER_CANCEL_AT,
                request.inputLastPointerCancelAt.coerceAtLeast(0L),
            )
            .putLong(FLUTTER_INPUT_LAST_POINTER_AT, request.inputLastPointerAt.coerceAtLeast(0L))
            .putString(FLUTTER_INPUT_LAST_POINTER_KIND, request.inputLastPointerKind)
            .putInt(FLUTTER_HEARTBEAT_TAB_INDEX, request.tabIndex)
            .putBoolean(FLUTTER_HEARTBEAT_BUSY, request.busy)
            .putString(FLUTTER_HEARTBEAT_BUSY_PHASE, request.busyPhase)
            .putBoolean(FLUTTER_HEARTBEAT_RUNTIME_REFRESH, request.runtimeRefreshInProgress)
            .putBoolean(FLUTTER_HEARTBEAT_STARTUP_SELF_TEST, request.startupSelfTestInProgress)
            .putBoolean(
                FLUTTER_HEARTBEAT_EXPORT_DIAGNOSTICS,
                request.exportDiagnosticsInProgress,
            )
            .putString(FLUTTER_HEARTBEAT_LIFECYCLE, lifecycle)
            .putString(FLUTTER_HEARTBEAT_TUNNEL_STATUS, request.tunnelStatus)
            .putBoolean(FLUTTER_HEARTBEAT_CLEAN_SHUTDOWN, false)
            .putLong(FLUTTER_HEARTBEAT_ENDED_AT, 0L)
            .putLong(FLUTTER_HEARTBEAT_ENDED_SEQUENCE, 0L)
            .putString(FLUTTER_HEARTBEAT_END_REASON, "")
            .apply()
        UiTelemetryReceipt(
            sessionID = sessionID,
            sequence = request.sequence,
            // SharedPreferences.apply() updates the process view immediately but does not provide
            // a synchronous durability guarantee. Reserve Persisted/Ended receipts for work that
            // has actually crossed a commit() boundary.
            disposition = UiTelemetryDisposition.Accepted,
        )
    }

    override fun submitSessionEnd(request: UiSessionEndRequest): UiTelemetryReceipt = synchronized(telemetryLock) {
        val sessionID = request.sessionID.trim()
        if (sessionID.isEmpty() || request.lastSequence < 0L) {
            return@synchronized UiTelemetryReceipt(
                sessionID = sessionID,
                sequence = request.lastSequence,
                disposition = UiTelemetryDisposition.RejectedInvalid,
                message = "session and non-negative final sequence are required",
            )
        }
        val now = request.clientTimeMS.takeIf { it > 0 } ?: nowMs()
        val currentSessionID = prefs.getString(FLUTTER_HEARTBEAT_SESSION_ID, "") ?: ""
        if (sessionID.isBlank() || currentSessionID.isBlank() || sessionID != currentSessionID) {
            return@synchronized UiTelemetryReceipt(
                sessionID = sessionID,
                sequence = request.lastSequence,
                disposition = UiTelemetryDisposition.RejectedStaleSession,
                message = "session end does not match the active session",
            )
        }
        val currentSequence = prefs.getLong(FLUTTER_HEARTBEAT_SEQUENCE, 0L)
        val effectiveSequence = maxOf(request.lastSequence, currentSequence)
        if (prefs.getBoolean(FLUTTER_HEARTBEAT_CLEAN_SHUTDOWN, false)) {
            return@synchronized UiTelemetryReceipt(
                sessionID = sessionID,
                sequence = prefs.getLong(FLUTTER_HEARTBEAT_ENDED_SEQUENCE, effectiveSequence),
                disposition = UiTelemetryDisposition.AlreadyEnded,
            )
        }
        endedSessionFences[sessionID] = effectiveSequence
        while (endedSessionFences.size > MAX_ENDED_SESSION_FENCES) {
            endedSessionFences.remove(endedSessionFences.keys.first())
        }
        val committed = prefs.edit()
            .putBoolean(FLUTTER_HEARTBEAT_CLEAN_SHUTDOWN, true)
            .putLong(FLUTTER_HEARTBEAT_ENDED_AT, now)
            .putLong(FLUTTER_HEARTBEAT_ENDED_SEQUENCE, effectiveSequence)
            .putString(FLUTTER_HEARTBEAT_END_REASON, request.reason.ifBlank { "ended" })
            .putString(FLUTTER_HEARTBEAT_LIFECYCLE, request.lifecycle.ifBlank { "detached" })
            .putString(FLUTTER_HEARTBEAT_TUNNEL_STATUS, request.tunnelStatus)
            .commit()
        if (!committed) {
            return@synchronized UiTelemetryReceipt(
                sessionID = sessionID,
                sequence = effectiveSequence,
                disposition = UiTelemetryDisposition.Failed,
                message = "session end persistence failed",
            )
        }
        UiTelemetryReceipt(
            sessionID = sessionID,
            sequence = effectiveSequence,
            disposition = UiTelemetryDisposition.Ended,
        )
    }

    private fun receipt(
        request: UiHeartbeatRequest,
        disposition: UiTelemetryDisposition,
        message: String,
        sequence: Long = request.sequence,
    ): UiTelemetryReceipt = UiTelemetryReceipt(
        sessionID = request.sessionID.trim(),
        sequence = sequence,
        disposition = disposition,
        message = message,
    )

    // Keep the platform Editor API here; watchdog persistence has no KTX dependency.
    @SuppressLint("UseKtx")
    fun recordWatchdogStallIfStale(sessionStartedAt: Long): Boolean {
        val lastAt = prefs.getLong(FLUTTER_HEARTBEAT_LAST_AT, 0L)
        if (lastAt <= 0L) {
            return false
        }
        if (sessionStartedAt > 0L && lastAt < sessionStartedAt) {
            return false
        }
        val lifecycle = prefs.getString(FLUTTER_HEARTBEAT_LIFECYCLE, "") ?: ""
        if (lifecycle != "resumed") {
            return false
        }
        if (prefs.getBoolean(FLUTTER_HEARTBEAT_CLEAN_SHUTDOWN, false)) {
            return false
        }
        val now = nowMs()
        val ageMs = (now - lastAt).coerceAtLeast(0L)
        if (ageMs < WATCHDOG_STALL_MS) {
            return false
        }
        val previousPersistedAt = lastPersistedWatchdogStallAt.get()
        if (previousPersistedAt > 0L && now - previousPersistedAt < WATCHDOG_PERSIST_INTERVAL_MS) {
            return false
        }
        if (!lastPersistedWatchdogStallAt.compareAndSet(previousPersistedAt, now)) {
            return false
        }
        val stallCount = prefs.getLong(FLUTTER_HEARTBEAT_WATCHDOG_STALL_COUNT, 0L) + 1L
        val maxAgeMs = maxOf(prefs.getLong(FLUTTER_HEARTBEAT_WATCHDOG_MAX_STALL_AGE_MS, 0L), ageMs)
        prefs.edit()
            .putLong(FLUTTER_HEARTBEAT_WATCHDOG_STALL_COUNT, stallCount)
            .putLong(FLUTTER_HEARTBEAT_WATCHDOG_LAST_STALL_AT, now)
            .putLong(FLUTTER_HEARTBEAT_WATCHDOG_LAST_STALL_AGE_MS, ageMs)
            .putLong(FLUTTER_HEARTBEAT_WATCHDOG_MAX_STALL_AGE_MS, maxAgeMs)
            .putString(
                FLUTTER_HEARTBEAT_WATCHDOG_LAST_STALL_SESSION_ID,
                prefs.getString(FLUTTER_HEARTBEAT_SESSION_ID, "") ?: "",
            )
            .putString(FLUTTER_HEARTBEAT_WATCHDOG_LAST_STALL_LIFECYCLE, lifecycle)
            .putString(
                FLUTTER_HEARTBEAT_WATCHDOG_LAST_STALL_TUNNEL_STATUS,
                prefs.getString(FLUTTER_HEARTBEAT_TUNNEL_STATUS, "") ?: "",
            )
            .putString(
                FLUTTER_HEARTBEAT_WATCHDOG_LAST_STALL_BUSY_PHASE,
                prefs.getString(FLUTTER_HEARTBEAT_BUSY_PHASE, "") ?: "",
            )
            .apply()
        return true
    }

    /** One coherent, typed observation for OP218. Persistence keys never escape this owner. */
    fun snapshot(): AndroidFlutterDiagnosticsSnapshot = synchronized(telemetryLock) {
        val now = nowMs()
        val currentSessionID = prefs.text(FLUTTER_HEARTBEAT_SESSION_ID)
        val previousSessionID = prefs.text(FLUTTER_PREVIOUS_SESSION_ID)
        val currentLastAt = prefs.positiveLong(FLUTTER_HEARTBEAT_LAST_AT)
        val previousLastAt = prefs.positiveLong(FLUTTER_PREVIOUS_SESSION_LAST_AT)
        val currentInputAt = prefs.positiveLong(FLUTTER_INPUT_LAST_POINTER_AT)
        val previousInputAt = prefs.positiveLong(FLUTTER_PREVIOUS_SESSION_INPUT_LAST_POINTER_AT)

        AndroidFlutterDiagnosticsSnapshot(
            currentSession = currentSessionID.takeIf(String::isNotBlank)?.let { sessionID ->
                AndroidUiSessionSnapshot(
                    sessionId = sessionID,
                    sequence = prefs.getLong(FLUTTER_HEARTBEAT_SEQUENCE, 0L)
                        .takeIf { it > 0 },
                    startedUnixMs = prefs.positiveLong(FLUTTER_HEARTBEAT_SESSION_STARTED_AT),
                    lastHeartbeatUnixMs = currentLastAt,
                    lastForegroundUnixMs =
                        prefs.positiveLong(FLUTTER_HEARTBEAT_LAST_FOREGROUND_AT),
                    heartbeatCount = prefs.nonNegativeLong(FLUTTER_HEARTBEAT_COUNT),
                    lastHeartbeatGapMs = currentLastAt?.let {
                        prefs.nonNegativeLong(FLUTTER_HEARTBEAT_LAST_GAP_MS)
                    },
                    maxHeartbeatGapMs = prefs.nonNegativeLong(FLUTTER_HEARTBEAT_MAX_GAP_MS),
                    lastEventLoopLagMs = currentLastAt?.let {
                        prefs.nonNegativeLong(FLUTTER_HEARTBEAT_LAST_LAG_MS)
                    },
                    maxEventLoopLagMs = prefs.nonNegativeLong(FLUTTER_HEARTBEAT_MAX_LAG_MS),
                    maxForegroundGapMs =
                        prefs.nonNegativeLong(FLUTTER_HEARTBEAT_MAX_FOREGROUND_GAP_MS),
                    tabIndex = prefs.getInt(FLUTTER_HEARTBEAT_TAB_INDEX, -1)
                        .takeIf { it >= 0 },
                    busy = prefs.getBoolean(FLUTTER_HEARTBEAT_BUSY, false),
                    busyPhase = prefs.text(FLUTTER_HEARTBEAT_BUSY_PHASE)
                        .takeIf(String::isNotBlank),
                    runtimeRefreshInProgress =
                        prefs.getBoolean(FLUTTER_HEARTBEAT_RUNTIME_REFRESH, false),
                    startupSelfTestInProgress =
                        prefs.getBoolean(FLUTTER_HEARTBEAT_STARTUP_SELF_TEST, false),
                    exportDiagnosticsInProgress =
                        prefs.getBoolean(FLUTTER_HEARTBEAT_EXPORT_DIAGNOSTICS, false),
                    lifecycle = prefs.text(FLUTTER_HEARTBEAT_LIFECYCLE).uiLifecycle(),
                    tunnelState = prefs.text(FLUTTER_HEARTBEAT_TUNNEL_STATUS).tunnelLifecycle(),
                    cleanShutdown = prefs.getBoolean(FLUTTER_HEARTBEAT_CLEAN_SHUTDOWN, false),
                    endedUnixMs = prefs.positiveLong(FLUTTER_HEARTBEAT_ENDED_AT),
                    endReason = prefs.text(FLUTTER_HEARTBEAT_END_REASON)
                        .takeIf(String::isNotBlank),
                    restartGapMs = null,
                    sinceLastForegroundMs = null,
                )
            },
            currentFrames = currentSessionID.takeIf(String::isNotBlank)?.let {
                AndroidUiFrameSnapshot(
                    frameCount = prefs.nonNegativeLong(FLUTTER_FRAME_COUNT),
                    slowFrameCount = prefs.nonNegativeLong(FLUTTER_FRAME_SLOW_COUNT),
                    frozenFrameCount = prefs.nonNegativeLong(FLUTTER_FRAME_FROZEN_COUNT),
                    maxBuildMs = prefs.nonNegativeLong(FLUTTER_FRAME_MAX_BUILD_MS),
                    maxRasterMs = prefs.nonNegativeLong(FLUTTER_FRAME_MAX_RASTER_MS),
                    maxTotalMs = prefs.nonNegativeLong(FLUTTER_FRAME_MAX_TOTAL_MS),
                    lastSlowFrameUnixMs = prefs.positiveLong(FLUTTER_FRAME_LAST_SLOW_AT),
                )
            },
            currentInput = currentSessionID.takeIf(String::isNotBlank)?.let {
                AndroidPointerInputSnapshot(
                    pointerDownCount = prefs.nonNegativeLong(FLUTTER_INPUT_POINTER_DOWN_COUNT),
                    pointerUpCount = prefs.nonNegativeLong(FLUTTER_INPUT_POINTER_UP_COUNT),
                    pointerCancelCount =
                        prefs.nonNegativeLong(FLUTTER_INPUT_POINTER_CANCEL_COUNT),
                    lastPointerDownUnixMs =
                        prefs.positiveLong(FLUTTER_INPUT_LAST_POINTER_DOWN_AT),
                    lastPointerUpUnixMs = prefs.positiveLong(FLUTTER_INPUT_LAST_POINTER_UP_AT),
                    lastPointerCancelUnixMs =
                        prefs.positiveLong(FLUTTER_INPUT_LAST_POINTER_CANCEL_AT),
                    lastPointerUnixMs = currentInputAt,
                    lastPointerKind = prefs.text(FLUTTER_INPUT_LAST_POINTER_KIND).pointerKind(),
                    lastPointerAgeMs = currentInputAt?.let { (now - it).coerceAtLeast(0) },
                )
            },
            previousSession = previousSessionID.takeIf(String::isNotBlank)?.let { sessionID ->
                AndroidUiSessionSnapshot(
                    sessionId = sessionID,
                    sequence = null,
                    startedUnixMs = null,
                    lastHeartbeatUnixMs = previousLastAt,
                    lastForegroundUnixMs =
                        prefs.positiveLong(FLUTTER_PREVIOUS_SESSION_LAST_FOREGROUND_AT),
                    heartbeatCount = prefs.nonNegativeLong(FLUTTER_PREVIOUS_SESSION_COUNT),
                    lastHeartbeatGapMs = null,
                    maxHeartbeatGapMs =
                        prefs.nonNegativeLong(FLUTTER_PREVIOUS_SESSION_MAX_GAP_MS),
                    lastEventLoopLagMs = null,
                    maxEventLoopLagMs =
                        prefs.nonNegativeLong(FLUTTER_PREVIOUS_SESSION_MAX_LAG_MS),
                    maxForegroundGapMs =
                        prefs.nonNegativeLong(FLUTTER_PREVIOUS_SESSION_MAX_FOREGROUND_GAP_MS),
                    tabIndex = null,
                    busy = prefs.getBoolean(FLUTTER_PREVIOUS_SESSION_BUSY, false),
                    busyPhase = prefs.text(FLUTTER_PREVIOUS_SESSION_BUSY_PHASE)
                        .takeIf(String::isNotBlank),
                    runtimeRefreshInProgress =
                        prefs.getBoolean(FLUTTER_PREVIOUS_SESSION_RUNTIME_REFRESH, false),
                    startupSelfTestInProgress =
                        prefs.getBoolean(FLUTTER_PREVIOUS_SESSION_STARTUP_SELF_TEST, false),
                    exportDiagnosticsInProgress =
                        prefs.getBoolean(FLUTTER_PREVIOUS_SESSION_EXPORT_DIAGNOSTICS, false),
                    lifecycle = prefs.text(FLUTTER_PREVIOUS_SESSION_LIFECYCLE).uiLifecycle(),
                    tunnelState =
                        prefs.text(FLUTTER_PREVIOUS_SESSION_TUNNEL_STATUS).tunnelLifecycle(),
                    cleanShutdown =
                        prefs.getBoolean(FLUTTER_PREVIOUS_SESSION_CLEAN_SHUTDOWN, false),
                    endedUnixMs = prefs.positiveLong(FLUTTER_PREVIOUS_SESSION_ENDED_AT),
                    endReason = prefs.text(FLUTTER_PREVIOUS_SESSION_END_REASON)
                        .takeIf(String::isNotBlank),
                    restartGapMs =
                        prefs.nonNegativeLong(FLUTTER_PREVIOUS_SESSION_RESTART_GAP_MS),
                    sinceLastForegroundMs =
                        prefs.nonNegativeLong(FLUTTER_PREVIOUS_SESSION_SINCE_LAST_FOREGROUND_MS),
                )
            },
            previousFrames = previousSessionID.takeIf(String::isNotBlank)?.let {
                AndroidUiFrameSnapshot(
                    frameCount = prefs.nonNegativeLong(FLUTTER_PREVIOUS_SESSION_FRAME_COUNT),
                    slowFrameCount =
                        prefs.nonNegativeLong(FLUTTER_PREVIOUS_SESSION_FRAME_SLOW_COUNT),
                    frozenFrameCount =
                        prefs.nonNegativeLong(FLUTTER_PREVIOUS_SESSION_FRAME_FROZEN_COUNT),
                    maxBuildMs =
                        prefs.nonNegativeLong(FLUTTER_PREVIOUS_SESSION_FRAME_MAX_BUILD_MS),
                    maxRasterMs =
                        prefs.nonNegativeLong(FLUTTER_PREVIOUS_SESSION_FRAME_MAX_RASTER_MS),
                    maxTotalMs =
                        prefs.nonNegativeLong(FLUTTER_PREVIOUS_SESSION_FRAME_MAX_TOTAL_MS),
                    lastSlowFrameUnixMs =
                        prefs.positiveLong(FLUTTER_PREVIOUS_SESSION_FRAME_LAST_SLOW_AT),
                )
            },
            previousInput = previousSessionID.takeIf(String::isNotBlank)?.let {
                AndroidPointerInputSnapshot(
                    pointerDownCount =
                        prefs.nonNegativeLong(FLUTTER_PREVIOUS_SESSION_INPUT_POINTER_DOWN_COUNT),
                    pointerUpCount =
                        prefs.nonNegativeLong(FLUTTER_PREVIOUS_SESSION_INPUT_POINTER_UP_COUNT),
                    pointerCancelCount =
                        prefs.nonNegativeLong(FLUTTER_PREVIOUS_SESSION_INPUT_POINTER_CANCEL_COUNT),
                    lastPointerDownUnixMs = null,
                    lastPointerUpUnixMs = null,
                    lastPointerCancelUnixMs = null,
                    lastPointerUnixMs = previousInputAt,
                    lastPointerKind =
                        prefs.text(FLUTTER_PREVIOUS_SESSION_INPUT_LAST_POINTER_KIND).pointerKind(),
                    lastPointerAgeMs = previousInputAt?.let {
                        prefs.nonNegativeLong(FLUTTER_PREVIOUS_SESSION_SINCE_LAST_INPUT_MS)
                    },
                )
            },
            watchdog = AndroidUiWatchdogSnapshot(
                stallCount =
                    prefs.nonNegativeLong(FLUTTER_HEARTBEAT_WATCHDOG_STALL_COUNT),
                lastStallUnixMs =
                    prefs.positiveLong(FLUTTER_HEARTBEAT_WATCHDOG_LAST_STALL_AT),
                lastStallAgeMs = prefs.positiveLong(
                    FLUTTER_HEARTBEAT_WATCHDOG_LAST_STALL_AT,
                )?.let {
                    prefs.nonNegativeLong(FLUTTER_HEARTBEAT_WATCHDOG_LAST_STALL_AGE_MS)
                },
                maxStallAgeMs =
                    prefs.nonNegativeLong(FLUTTER_HEARTBEAT_WATCHDOG_MAX_STALL_AGE_MS),
                lastStallSessionId =
                    prefs.text(FLUTTER_HEARTBEAT_WATCHDOG_LAST_STALL_SESSION_ID)
                        .takeIf(String::isNotBlank),
                lastStallLifecycle =
                    prefs.text(FLUTTER_HEARTBEAT_WATCHDOG_LAST_STALL_LIFECYCLE)
                        .uiLifecycle(),
                lastStallTunnelState =
                    prefs.text(FLUTTER_HEARTBEAT_WATCHDOG_LAST_STALL_TUNNEL_STATUS)
                        .tunnelLifecycle(),
                lastStallBusyPhase =
                    prefs.text(FLUTTER_HEARTBEAT_WATCHDOG_LAST_STALL_BUSY_PHASE)
                        .takeIf(String::isNotBlank),
            ),
        )
    }

    companion object {
        const val WATCHDOG_INTERVAL_MS = 2000L
        const val WATCHDOG_STALL_MS = 8000L
        private const val WATCHDOG_PERSIST_INTERVAL_MS = 8000L
        private const val MAX_ENDED_SESSION_FENCES = 64

        private const val FLUTTER_HEARTBEAT_SESSION_ID = "flutter_heartbeat_session_id"
        private const val FLUTTER_HEARTBEAT_SEQUENCE = "flutter_heartbeat_sequence"
        private const val FLUTTER_HEARTBEAT_SESSION_STARTED_AT = "flutter_heartbeat_session_started_at"
        private const val FLUTTER_HEARTBEAT_LAST_AT = "flutter_heartbeat_last_at"
        private const val FLUTTER_HEARTBEAT_LAST_FOREGROUND_AT = "flutter_heartbeat_last_foreground_at"
        private const val FLUTTER_HEARTBEAT_COUNT = "flutter_heartbeat_count"
        private const val FLUTTER_HEARTBEAT_LAST_GAP_MS = "flutter_heartbeat_last_gap_ms"
        private const val FLUTTER_HEARTBEAT_MAX_GAP_MS = "flutter_heartbeat_max_gap_ms"
        private const val FLUTTER_HEARTBEAT_LAST_LAG_MS = "flutter_heartbeat_last_lag_ms"
        private const val FLUTTER_HEARTBEAT_MAX_LAG_MS = "flutter_heartbeat_max_lag_ms"
        private const val FLUTTER_HEARTBEAT_MAX_FOREGROUND_GAP_MS = "flutter_heartbeat_max_foreground_gap_ms"
        private const val FLUTTER_FRAME_COUNT = "flutter_frame_count"
        private const val FLUTTER_FRAME_SLOW_COUNT = "flutter_frame_slow_count"
        private const val FLUTTER_FRAME_FROZEN_COUNT = "flutter_frame_frozen_count"
        private const val FLUTTER_FRAME_MAX_BUILD_MS = "flutter_frame_max_build_ms"
        private const val FLUTTER_FRAME_MAX_RASTER_MS = "flutter_frame_max_raster_ms"
        private const val FLUTTER_FRAME_MAX_TOTAL_MS = "flutter_frame_max_total_ms"
        private const val FLUTTER_FRAME_LAST_SLOW_AT = "flutter_frame_last_slow_at"
        private const val FLUTTER_INPUT_POINTER_DOWN_COUNT = "flutter_input_pointer_down_count"
        private const val FLUTTER_INPUT_POINTER_UP_COUNT = "flutter_input_pointer_up_count"
        private const val FLUTTER_INPUT_POINTER_CANCEL_COUNT = "flutter_input_pointer_cancel_count"
        private const val FLUTTER_INPUT_LAST_POINTER_DOWN_AT = "flutter_input_last_pointer_down_at"
        private const val FLUTTER_INPUT_LAST_POINTER_UP_AT = "flutter_input_last_pointer_up_at"
        private const val FLUTTER_INPUT_LAST_POINTER_CANCEL_AT = "flutter_input_last_pointer_cancel_at"
        private const val FLUTTER_INPUT_LAST_POINTER_AT = "flutter_input_last_pointer_at"
        private const val FLUTTER_INPUT_LAST_POINTER_KIND = "flutter_input_last_pointer_kind"
        private const val FLUTTER_HEARTBEAT_TAB_INDEX = "flutter_heartbeat_tab_index"
        private const val FLUTTER_HEARTBEAT_BUSY = "flutter_heartbeat_busy"
        private const val FLUTTER_HEARTBEAT_BUSY_PHASE = "flutter_heartbeat_busy_phase"
        private const val FLUTTER_HEARTBEAT_RUNTIME_REFRESH = "flutter_heartbeat_runtime_refresh"
        private const val FLUTTER_HEARTBEAT_STARTUP_SELF_TEST = "flutter_heartbeat_startup_self_test"
        private const val FLUTTER_HEARTBEAT_EXPORT_DIAGNOSTICS = "flutter_heartbeat_export_diagnostics"
        private const val FLUTTER_HEARTBEAT_LIFECYCLE = "flutter_heartbeat_lifecycle"
        private const val FLUTTER_HEARTBEAT_TUNNEL_STATUS = "flutter_heartbeat_tunnel_status"
        private const val FLUTTER_HEARTBEAT_CLEAN_SHUTDOWN = "flutter_heartbeat_clean_shutdown"
        private const val FLUTTER_HEARTBEAT_ENDED_AT = "flutter_heartbeat_ended_at"
        private const val FLUTTER_HEARTBEAT_ENDED_SEQUENCE = "flutter_heartbeat_ended_sequence"
        private const val FLUTTER_HEARTBEAT_END_REASON = "flutter_heartbeat_end_reason"
        private const val FLUTTER_PREVIOUS_SESSION_ID = "flutter_previous_session_id"
        private const val FLUTTER_PREVIOUS_SESSION_LAST_AT = "flutter_previous_session_last_at"
        private const val FLUTTER_PREVIOUS_SESSION_LAST_FOREGROUND_AT =
            "flutter_previous_session_last_foreground_at"
        private const val FLUTTER_PREVIOUS_SESSION_RESTART_GAP_MS = "flutter_previous_session_restart_gap_ms"
        private const val FLUTTER_PREVIOUS_SESSION_SINCE_LAST_FOREGROUND_MS =
            "flutter_previous_session_since_last_foreground_ms"
        private const val FLUTTER_PREVIOUS_SESSION_COUNT = "flutter_previous_session_count"
        private const val FLUTTER_PREVIOUS_SESSION_MAX_GAP_MS = "flutter_previous_session_max_gap_ms"
        private const val FLUTTER_PREVIOUS_SESSION_MAX_FOREGROUND_GAP_MS =
            "flutter_previous_session_max_foreground_gap_ms"
        private const val FLUTTER_PREVIOUS_SESSION_MAX_LAG_MS = "flutter_previous_session_max_lag_ms"
        private const val FLUTTER_PREVIOUS_SESSION_FRAME_COUNT = "flutter_previous_session_frame_count"
        private const val FLUTTER_PREVIOUS_SESSION_FRAME_SLOW_COUNT = "flutter_previous_session_frame_slow_count"
        private const val FLUTTER_PREVIOUS_SESSION_FRAME_FROZEN_COUNT = "flutter_previous_session_frame_frozen_count"
        private const val FLUTTER_PREVIOUS_SESSION_FRAME_MAX_BUILD_MS = "flutter_previous_session_frame_max_build_ms"
        private const val FLUTTER_PREVIOUS_SESSION_FRAME_MAX_RASTER_MS =
            "flutter_previous_session_frame_max_raster_ms"
        private const val FLUTTER_PREVIOUS_SESSION_FRAME_MAX_TOTAL_MS =
            "flutter_previous_session_frame_max_total_ms"
        private const val FLUTTER_PREVIOUS_SESSION_FRAME_LAST_SLOW_AT = "flutter_previous_session_frame_last_slow_at"
        private const val FLUTTER_PREVIOUS_SESSION_INPUT_POINTER_DOWN_COUNT =
            "flutter_previous_session_input_pointer_down_count"
        private const val FLUTTER_PREVIOUS_SESSION_INPUT_POINTER_UP_COUNT =
            "flutter_previous_session_input_pointer_up_count"
        private const val FLUTTER_PREVIOUS_SESSION_INPUT_POINTER_CANCEL_COUNT =
            "flutter_previous_session_input_pointer_cancel_count"
        private const val FLUTTER_PREVIOUS_SESSION_INPUT_LAST_POINTER_AT =
            "flutter_previous_session_input_last_pointer_at"
        private const val FLUTTER_PREVIOUS_SESSION_INPUT_LAST_POINTER_KIND =
            "flutter_previous_session_input_last_pointer_kind"
        private const val FLUTTER_PREVIOUS_SESSION_SINCE_LAST_INPUT_MS =
            "flutter_previous_session_since_last_input_ms"
        private const val FLUTTER_PREVIOUS_SESSION_BUSY = "flutter_previous_session_busy"
        private const val FLUTTER_PREVIOUS_SESSION_BUSY_PHASE = "flutter_previous_session_busy_phase"
        private const val FLUTTER_PREVIOUS_SESSION_RUNTIME_REFRESH = "flutter_previous_session_runtime_refresh"
        private const val FLUTTER_PREVIOUS_SESSION_STARTUP_SELF_TEST = "flutter_previous_session_startup_self_test"
        private const val FLUTTER_PREVIOUS_SESSION_EXPORT_DIAGNOSTICS = "flutter_previous_session_export_diagnostics"
        private const val FLUTTER_PREVIOUS_SESSION_LIFECYCLE = "flutter_previous_session_lifecycle"
        private const val FLUTTER_PREVIOUS_SESSION_TUNNEL_STATUS = "flutter_previous_session_tunnel_status"
        private const val FLUTTER_PREVIOUS_SESSION_CLEAN_SHUTDOWN = "flutter_previous_session_clean_shutdown"
        private const val FLUTTER_PREVIOUS_SESSION_ENDED_AT = "flutter_previous_session_ended_at"
        private const val FLUTTER_PREVIOUS_SESSION_END_REASON = "flutter_previous_session_end_reason"
        private const val FLUTTER_HEARTBEAT_WATCHDOG_STALL_COUNT = "flutter_heartbeat_watchdog_stall_count"
        private const val FLUTTER_HEARTBEAT_WATCHDOG_LAST_STALL_AT = "flutter_heartbeat_watchdog_last_stall_at"
        private const val FLUTTER_HEARTBEAT_WATCHDOG_LAST_STALL_AGE_MS =
            "flutter_heartbeat_watchdog_last_stall_age_ms"
        private const val FLUTTER_HEARTBEAT_WATCHDOG_MAX_STALL_AGE_MS =
            "flutter_heartbeat_watchdog_max_stall_age_ms"
        private const val FLUTTER_HEARTBEAT_WATCHDOG_LAST_STALL_SESSION_ID =
            "flutter_heartbeat_watchdog_last_stall_session_id"
        private const val FLUTTER_HEARTBEAT_WATCHDOG_LAST_STALL_LIFECYCLE =
            "flutter_heartbeat_watchdog_last_stall_lifecycle"
        private const val FLUTTER_HEARTBEAT_WATCHDOG_LAST_STALL_TUNNEL_STATUS =
            "flutter_heartbeat_watchdog_last_stall_tunnel_status"
        private const val FLUTTER_HEARTBEAT_WATCHDOG_LAST_STALL_BUSY_PHASE =
            "flutter_heartbeat_watchdog_last_stall_busy_phase"

        private fun SharedPreferences.text(key: String): String = getString(key, "").orEmpty()

        private fun SharedPreferences.positiveLong(key: String): Long? =
            getLong(key, 0L).takeIf { it > 0 }

        private fun SharedPreferences.nonNegativeLong(key: String): Long =
            getLong(key, 0L).coerceAtLeast(0)

        private fun String.uiLifecycle(): UiLifecycleState? = when (this) {
            "resumed" -> UiLifecycleState.UI_LIFECYCLE_STATE_RESUMED
            "inactive" -> UiLifecycleState.UI_LIFECYCLE_STATE_INACTIVE
            "paused" -> UiLifecycleState.UI_LIFECYCLE_STATE_PAUSED
            "detached" -> UiLifecycleState.UI_LIFECYCLE_STATE_DETACHED
            "hidden" -> UiLifecycleState.UI_LIFECYCLE_STATE_HIDDEN
            else -> null
        }

        private fun String.tunnelLifecycle(): TunnelLifecycleState? = when (this) {
            "stopped" -> TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED
            "waiting_permission", "awaiting_authorization" ->
                TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_AWAITING_AUTHORIZATION
            "starting" -> TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STARTING
            "running" -> TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING
            "stopping" -> TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPING
            "error", "failed" -> TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_FAILED
            else -> null
        }

        private fun String.pointerKind(): UiPointerEventKind? = when (this) {
            "down" -> UiPointerEventKind.UI_POINTER_EVENT_KIND_DOWN
            "up" -> UiPointerEventKind.UI_POINTER_EVENT_KIND_UP
            "cancel" -> UiPointerEventKind.UI_POINTER_EVENT_KIND_CANCEL
            else -> null
        }
    }
}
