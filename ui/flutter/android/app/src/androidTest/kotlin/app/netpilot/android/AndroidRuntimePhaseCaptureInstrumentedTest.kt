package app.netpilot.android

import android.os.Bundle
import android.os.Process
import android.os.SystemClock
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import java.io.File
import org.json.JSONObject
import org.junit.Assume.assumeTrue
import org.junit.Test
import org.junit.runner.RunWith

/**
 * Opt-in observer of an externally driven real-UI connection journey. It never initializes Core,
 * opens a business store, changes VPN state, or clears the process event buffer. The caller must
 * stop its VPN before creating the stop file or allowing the instrumentation timeout to expire.
 *
 * The source is a 12-event ring, not an event subscription: even 20 ms polling can miss a burst.
 * Event wall-clock timestamps are original observations; elapsed-realtime timestamps below belong
 * to the sampler, so they must not be presented as the event's exact monotonic execution time.
 */
@RunWith(AndroidJUnit4::class)
class AndroidRuntimePhaseCaptureInstrumentedTest {
    @Test
    fun captureRuntimePhasesUntilStopped() {
        val args = InstrumentationRegistry.getArguments()
        assumeTrue("phase capture is opt-in", args.getString("netpilotPhaseCapture") == "true")
        val captureID = requireNotNull(args.getString("netpilotPhaseCaptureId")) {
            "netpilotPhaseCaptureId is required"
        }
        require(Regex("[A-Za-z0-9]{12,64}").matches(captureID)) {
            "capture ID must be a 12-64 character alphanumeric nonce"
        }
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val cache = instrumentation.targetContext.cacheDir.canonicalFile
        val root = File(cache, "netpilot-phase-capture")
        check(root.canonicalFile.parentFile == cache) { "capture root must remain in cache" }
        check(root.isDirectory || root.mkdir()) { "capture root is unavailable" }
        val directory = File(root, captureID)
        check(!directory.exists() && directory.mkdir()) { "capture ID already exists or cannot be created" }
        val stopFile = File(directory, "stop")
        val startedUnixMS = System.currentTimeMillis()
        val startedElapsedMS = SystemClock.elapsedRealtime()
        val deadline = startedElapsedMS + MAX_DURATION_MS
        val pid = Process.myPid()
        val seen = mutableSetOf<EventKey>()
        var samples = 0L
        var readFailures = 0L
        var readTotalNS = 0L
        var readMaxNS = 0L
        var readsOverPeriod = 0L
        var maxSampleGapMS = 0L
        var previousSampleElapsedMS: Long? = null
        var lastState: RuntimeState? = null
        var lastFlushElapsedMS = startedElapsedMS
        var endReason = "failed"

        File(directory, "events.jsonl").bufferedWriter(Charsets.UTF_8).use { writer ->
            fun writeRow(row: JSONObject) {
                writer.write(row.toString())
                writer.newLine()
            }
            File(directory, "ready").writeText(
                JSONObject()
                    .put("capture_id", captureID)
                    .put("pid", pid)
                    .put("started_unix_ms", startedUnixMS)
                    .put("started_elapsed_realtime_ms", startedElapsedMS)
                    .put("poll_interval_ms", POLL_INTERVAL_MS)
                    .put("max_duration_ms", MAX_DURATION_MS)
                    .toString() + "\n",
                Charsets.UTF_8,
            )
            instrumentation.sendStatus(0, Bundle().apply {
                putString("netpilot_phase_capture_directory", "cache/netpilot-phase-capture/$captureID")
                putString("netpilot_phase_capture_state", "ready")
            })
            try {
                while (true) {
                    val sampleElapsedMS = SystemClock.elapsedRealtime()
                    if (stopFile.isFile) {
                        endReason = "stop_file"
                        break
                    }
                    if (sampleElapsedMS >= deadline) {
                        endReason = "time_limit"
                        break
                    }
                    previousSampleElapsedMS?.let {
                        maxSampleGapMS = maxOf(maxSampleGapMS, sampleElapsedMS - it)
                    }
                    previousSampleElapsedMS = sampleElapsedMS
                    val sampleUnixMS = System.currentTimeMillis()
                    val readStartedNS = SystemClock.elapsedRealtimeNanos()
                    val snapshot = try {
                        AndroidVpnProcessController.runtimeSnapshot()
                    } catch (_: Exception) {
                        // An observation failure is a sampling gap, never a lifecycle intervention.
                        readFailures++
                        null
                    }
                    val readDurationNS = SystemClock.elapsedRealtimeNanos() - readStartedNS
                    val readCompletedElapsedMS = SystemClock.elapsedRealtime()
                    readTotalNS += readDurationNS
                    readMaxNS = maxOf(readMaxNS, readDurationNS)
                    if (readDurationNS >= POLL_INTERVAL_MS * 1_000_000) readsOverPeriod++
                    samples++
                    fun timedRow(type: String) = JSONObject()
                        .put("type", type)
                        .put("sample", samples)
                        .put("sample_unix_ms", sampleUnixMS)
                        .put("sample_elapsed_realtime_ms", sampleElapsedMS)
                        .put("read_completed_elapsed_realtime_ms", readCompletedElapsedMS)
                        .put("read_duration_ns", readDurationNS)

                    var changed = false
                    if (snapshot == null) {
                        writeRow(timedRow("read_unavailable"))
                        changed = true
                    } else {
                        val state = RuntimeState(
                            snapshot.hostRuntimeActive,
                            snapshot.ingressActive,
                            snapshot.controlEndpointActive,
                            snapshot.transition?.name,
                        )
                        if (state != lastState) {
                            writeRow(timedRow("runtime_state")
                                .put("runtime_observed_unix_ms", snapshot.observedUnixMs ?: JSONObject.NULL)
                                .put("service_active", state.service ?: JSONObject.NULL)
                                .put("tun_active", state.tun ?: JSONObject.NULL)
                                .put("control_active", state.control ?: JSONObject.NULL)
                                .put("transition", state.transition ?: JSONObject.NULL))
                            lastState = state
                            changed = true
                        }
                        for (event in snapshot.events) {
                            val phase = ALLOWED_PHASES[event.detail] ?: continue
                            val key = EventKey(event.observedUnixMs, phase, event.kind, event.lifecycle)
                            if (!seen.add(key)) continue
                            writeRow(timedRow("phase")
                                .put("event_observed_unix_ms", event.observedUnixMs)
                                .put("event_kind", event.kind.name)
                                .put("lifecycle", event.lifecycle?.wireValue ?: JSONObject.NULL)
                                .put("phase_group", phase.group)
                                .put("stage", phase.stage))
                            changed = true
                        }
                    }
                    val completedElapsedMS = SystemClock.elapsedRealtime()
                    if (changed || completedElapsedMS - lastFlushElapsedMS >= 1_000L) {
                        writer.flush()
                        lastFlushElapsedMS = completedElapsedMS
                    }
                    // Avoid catch-up bursts when a read or write itself exceeds the target cadence.
                    val sleepMS = minOf(
                        (sampleElapsedMS + POLL_INTERVAL_MS - SystemClock.elapsedRealtime()).coerceAtLeast(0L),
                        (deadline - SystemClock.elapsedRealtime()).coerceAtLeast(0L),
                    )
                    if (sleepMS > 0) SystemClock.sleep(sleepMS)
                }
            } finally {
                writer.flush()
                val endedElapsedMS = SystemClock.elapsedRealtime()
                File(directory, "summary").writeText(
                    JSONObject()
                        .put("schema_version", 1)
                        .put("capture_id", captureID)
                        .put("pid", pid)
                        .put("end_reason", endReason)
                        .put("started_unix_ms", startedUnixMS)
                        .put("started_elapsed_realtime_ms", startedElapsedMS)
                        .put("ended_unix_ms", System.currentTimeMillis())
                        .put("ended_elapsed_realtime_ms", endedElapsedMS)
                        .put("elapsed_ms", endedElapsedMS - startedElapsedMS)
                        .put("poll_interval_ms", POLL_INTERVAL_MS)
                        .put("max_duration_ms", MAX_DURATION_MS)
                        .put("sample_count", samples)
                        .put("read_failure_count", readFailures)
                        .put("read_total_ns", readTotalNS)
                        .put("read_max_ns", readMaxNS)
                        .put("read_mean_ns", if (samples == 0L) 0L else readTotalNS / samples)
                        .put("reads_at_least_poll_interval", readsOverPeriod)
                        .put("max_sample_gap_ms", maxSampleGapMS)
                        .put("unique_phase_events", seen.size)
                        .put("source_event_capacity", 12)
                        .put("complete_event_coverage_guaranteed", false)
                        .put("sampling_limit", "12-event ring can overwrite short bursts between reads")
                        .put("deduplication", "event wall time, phase, kind and lifecycle; identical same-ms events collapse")
                        .put("event_monotonic_time", "not exposed; elapsed realtime belongs to sampler reads")
                        .put("business_store_access_requested", false)
                        .put("vpn_control_requested", false)
                        .put("event_buffer_cleared", false)
                        .toString(2) + "\n",
                    Charsets.UTF_8,
                )
            }
        }
    }

    private data class RuntimeState(
        val service: Boolean?,
        val tun: Boolean?,
        val control: Boolean?,
        val transition: String?,
    )
    private data class Phase(val group: String, val stage: String)
    private data class EventKey(
        val observedUnixMS: Long,
        val phase: Phase,
        val kind: AndroidVpnRuntimeEventKind,
        val lifecycle: AndroidVpnLifecycleStatus?,
    )

    private companion object {
        const val POLL_INTERVAL_MS = 20L
        const val MAX_DURATION_MS = 240_000L
        val ALLOWED_PHASES: Map<String, Phase> = buildMap {
            for (stage in AndroidVpnDurableDispatchStage.entries) {
                put("durable-dispatch stage=${stage.wireValue}", Phase("durable_dispatch", stage.wireValue))
            }
            for (stage in AndroidMihomoNativeStartStage.entries) {
                put("Mihomo native Start stage=${stage.wireValue}", Phase("mihomo_native_start", stage.wireValue))
            }
        }
    }
}
