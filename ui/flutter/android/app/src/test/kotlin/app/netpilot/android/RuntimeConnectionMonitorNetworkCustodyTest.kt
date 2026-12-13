package app.netpilot.android

import app.netpilot.contract.v1.FlowAttemptSource
import app.netpilot.contract.v1.MetricSample
import app.netpilot.contract.v1.RoutePlanReasonCode
import app.netpilot.contract.v1.RuntimeObservation
import app.netpilot.contract.v1.RuntimePathPlanSource
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.After

/** Actual monitor/mapper/client path, fake JVM Core/native ports; not current JNI or device proof. */
class RuntimeConnectionMonitorNetworkCustodyTest {
    @After
    fun resetHostLogLevel() = NetpilotLog.setLevel("error")

    @Test
    fun `current captured native plan keeps establishment generation despite fresh unrelated OP123 generation`() {
        val fixture = CustodyMonitorFixture()
        try {
            fixture.open("current")
            fixture.close("current", success = true)
            val sample = fixture.samples.single()
            assertEquals("network:wifi", sample.networkContextId)
            assertEquals(1L, sample.routePlanGeneration)
            assertEquals(FlowAttemptSource.FLOW_ATTEMPT_SOURCE_PASSIVE, sample.attemptSource)
            assertTrue(sample.success)
            assertEquals(listOf("new", "closed"), fixture.observations.map { it.state })
        } finally { fixture.monitor.stop() }
    }

    @Test
    fun `old flow success failure and close preserve original network without current suspect increments or clears`() {
        val fixture = CustodyMonitorFixture()
        try {
            fixture.open("old-fail")
            fixture.open("old-success")
            fixture.switchToCellular()
            fixture.close("old-fail", success = false)
            fixture.open("cell-1")
            fixture.close("cell-1", success = false)
            assertEquals(0L, fixture.monitor.statusSnapshot().probeQueued)
            fixture.close("old-success", success = true)
            fixture.open("cell-2")
            fixture.close("cell-2", success = false)
            // Old failure did not count; old success did not clear the current first failure.
            assertEquals(1L, fixture.monitor.statusSnapshot().probeQueued)
            assertEquals(1L, fixture.monitor.statusSnapshot().probeRun)
            val oldSamples = fixture.samples.filter { it.success }
            assertEquals(listOf("network:wifi"), oldSamples.map { it.networkContextId })
            assertTrue(oldSamples.all { it.routePlanGeneration == 1L })
            // Threshold permits the diagnostic probe, not a failure score or notification.
            assertTrue(fixture.samples.all { it.success })
            assertTrue(fixture.notified.isEmpty())
            assertEquals(8, fixture.observations.size)
        } finally { fixture.monitor.stop() }
    }

    @Test
    fun `a recorded native fallback can notify but a measured one-way report cannot`() {
        val fixture = CustodyMonitorFixture()
        try {
            fixture.open("one-way")
            fixture.close("one-way", success = false)
            assertTrue(fixture.notified.isEmpty())
            assertTrue(fixture.samples.isEmpty())
            fixture.open("fallback")
            fixture.close("fallback", success = false, recorded = true)
            assertEquals(listOf("fallback"), fixture.notified)
            assertEquals("network:wifi", fixture.samples.single().networkContextId)
        } finally { fixture.monitor.stop() }
    }

    @Test
    fun `scoped fallback without legacy custody requires the same publication across native poll and reporting`() {
        val fixture = CustodyMonitorFixture()
        try {
            fixture.open("poll", known = false)
            val wifi = checkNotNull(fixture.monitor.currentPresentation())
            fixture.switchToCellular()
            fixture.refresh()
            fixture.close("poll", success = false, recorded = true, presentation = wifi)

            fixture.open("current", known = false)
            fixture.close("current", success = false, recorded = true)
            fixture.open("revoked", known = false)
            fixture.onReport = {
                fixture.configurationRevision = custodyHash('d')
                fixture.refresh()
            }
            fixture.close("revoked", success = false, recorded = true)
            fixture.onReport = {}

            assertEquals(listOf("current"), fixture.notified)
            assertEquals(6, fixture.observations.size)
            assertTrue(fixture.samples.isEmpty())
        } finally { fixture.monitor.stop() }
    }

    @Test
    fun `network changes during OP117 suppress queued scoped notifications before reinstall`() {
        val fixture = CustodyMonitorFixture()
        try {
            fixture.open("queued", known = false)
            fixture.onReport = { fixture.switchToCellular() }
            fixture.close("queued", success = false, recorded = true)
            assertTrue(fixture.notified.isEmpty())
            assertEquals(2, fixture.observations.size)
        } finally { fixture.monitor.stop() }
    }

    @Test
    fun `late old flow cannot replace the current outcome when new network reuses the generation`() {
        val fixture = CustodyMonitorFixture()
        try {
            fixture.open("old", winner = "Wifi")
            fixture.open("manual", known = false, winner = "Manual")
            assertEquals("Manual", fixture.monitor.statusSnapshot().adaptiveRoutePlanOutcome?.winnerAdapter)
            fixture.switchToCellular()
            assertEquals(null, fixture.monitor.statusSnapshot().adaptiveRoutePlanOutcome)
            fixture.refresh()
            fixture.open("new", winner = "Cell")
            fixture.close("old", success = true)
            fixture.close("manual", success = true)
            assertEquals(1L, fixture.monitor.statusSnapshot().adaptiveRoutePlan?.generation)
            assertEquals("Cell", fixture.monitor.statusSnapshot().adaptiveRoutePlanOutcome?.winnerAdapter)
        } finally { fixture.monitor.stop() }
    }

    @Test
    fun `unknown gen zero flows retain diagnostic metrics and lifecycle but cannot bootstrap current probes`() {
        val fixture = CustodyMonitorFixture()
        try {
            fixture.open("unknown-1", known = false)
            fixture.close("unknown-1", success = false)
            fixture.open("unknown-2", known = false)
            fixture.close("unknown-2", success = false)
            fixture.open("unknown-success", known = false)
            fixture.close("unknown-success", success = true)
            assertEquals(0L, fixture.monitor.statusSnapshot().probeQueued)
            // Existing policy retains unconfirmed zero-downstream closures as lifecycle
            // diagnostics, not negative metrics. The verbose positive metric is unclaimed.
            assertEquals(1, fixture.samples.size)
            assertTrue(fixture.samples.all { it.networkContextId.isEmpty() && it.routePlanGeneration == 0L })
            assertEquals(6, fixture.observations.size)
        } finally { fixture.monitor.stop() }
    }

    @Test
    fun `physical underlay race during close time planning keeps old labels and denies current probe controls`() {
        val fixture = CustodyMonitorFixture()
        try {
            fixture.open("race-1")
            fixture.open("race-2")
            fixture.onPlan = { fixture.network = CUSTODY_CELL }
            fixture.close("race-1", success = true)
            fixture.close("race-2", success = false)
            assertEquals(0L, fixture.monitor.statusSnapshot().probeQueued)
            assertEquals(listOf("network:wifi"), fixture.samples.map { it.networkContextId })
        } finally { fixture.monitor.stop() }
    }
}

private class CustodyMonitorFixture {
    // Production debug logging calls framework Log.d, unavailable in plain host JVM tests.
    // Keep the policy under test verbose, but isolate its global logger from the next fixture.
    init { NetpilotLog.setLevel("error") }
    var network = CUSTODY_WIFI
    var onPlan: () -> Unit = {}
    var onReport: () -> Unit = {}
    var configurationRevision = custodyHash('c')
    private var boundOwner = ""
    private var installed: AndroidCoreRoutePlanSnapshot? = null
    private val opened = mutableMapOf<String, RuntimeConnectionSnapshot>()
    private var clock = 1_000L
    private val validUntil = 100_000L
    val notified = mutableListOf<String>()
    val samples = mutableListOf<MetricSample>()
    val observations = mutableListOf<RuntimeObservation>()
    private val version = testCoreStateVersion(1)
    private val paths = listOf(AndroidRuntimePath("proxy_group", "Proxy"), AndroidRuntimePath("proxy_group", "Backup"))
    private fun contextID() = if (network == CUSTODY_WIFI) "network:wifi" else "network:cell"
    private fun planID() = if (network == CUSTODY_WIFI) custodyHash('3') else custodyHash('5')
    private fun snapshot() = AndroidRuntimeSnapshot(CUSTODY_PROFILE, version,
        AndroidRuntimePolicySnapshot(true, paths, "balanced", "debug", 60, 2, 5_000, "auto", 0),
        paths, emptyList(), emptyList(), configurationRevision)

    private val native = object : AndroidMihomoRoutePlanSnapshotNativePort {
        override fun install(payload: String): String = error("exact owner API required")
        override fun installForOwner(payload: String, ownerEpoch: String): String {
            assertEquals(boundOwner, ownerEpoch)
            val built = checkNotNull(installed)
            assertEquals(built.canonicalPayload, payload)
            return JSONObject().put("content_sha256", CUSTODY_ROOT_HASH).put("disposition", "installed")
                .put("generation", 1).put("plan_count", 1).put("owner_epoch", ownerEpoch).toString()
        }
        override fun status(): String {
            val built = installed ?: return """{"installed":false}"""
            val expected = built.expectation
            return JSONObject().put("installed", true).put("valid_until_unix_ms", validUntil)
                .put("android_network_generation", expected.androidNetworkGeneration).put("network_generation", expected.networkGeneration)
                .put("generation", 1).put("content_sha256", CUSTODY_ROOT_HASH).put("default_entry_absent", true)
                .put("default_plan", JSONObject.NULL).put("catalog_identity_sha256", custodyHash('f'))
                .put("template_count", 1).put("target_plan_count", 0).put("overlay_plan_count", 0).put("enforcement_mode", "observe")
                .put("profile_id", CUSTODY_PROFILE).put("profile_content_sha256", custodyHash('e'))
                .put("graph_sha256", custodyHash('b')).put("policy_sha256", custodyHash('c'))
                .put("network_context_id", expected.networkContextID).put("plan_count", 1).put("dropped_plan_count", 0)
                .put("source_plan_count", 1).put("owner_epoch", boundOwner).toString()
        }
        override fun clear() { installed = null }
    }

    private val evidence = object : AndroidRuntimeEvidencePort {
        override fun reportMetricSamples(profileID: String, samples: List<MetricSample>): AndroidMetricSampleReportReceipt {
            this@CustodyMonitorFixture.samples += samples
            return AndroidMetricSampleReportReceipt("metrics", AndroidRuntimeEvidenceCounts(samples.size, 0, 0),
                AndroidMetricSampleCommitEvidence(profileID, version, false, null, null))
        }
        override fun reportRuntimeObservations(profileID: String, observations: List<RuntimeObservation>): AndroidRuntimeObservationReportReceipt {
            this@CustodyMonitorFixture.observations += observations
            onReport()
            return AndroidRuntimeObservationReportReceipt("observations", AndroidRuntimeEvidenceCounts(observations.size, 0, 0), version)
        }
    }
    private val core = AndroidRuntimeRoutePlanSnapshotPort {
        custodyBuilt(owner = boundOwner, network = network, contextID = contextID(), planID = planID(),
            deadline = validUntil).copy(configurationRevision = configurationRevision).also { installed = it }
    }
    private val owner = exactRuntimeTestOwner(smartRouting = true)
    val monitor = RuntimeConnectionMonitor(
        profileID = CUSTODY_PROFILE, sessionRef = owner.sessionCursor.ref, artifactOwner = owner,
        runtimeEvidencePort = evidence,
        runtimeSnapshotProvider = AndroidRuntimeSnapshotProvider { snapshot() },
        runtimePathPlanner = AndroidRuntimePathPlanningPort { _, _ ->
            val plannedNetwork = network
            val id = contextID()
            onPlan()
            RuntimePathPlanDecision(RuntimePathSelection(paths, RuntimePathPlanSource.RUNTIME_PATH_PLAN_SOURCE_RUNTIME_POLICY),
                RuntimeMatchKey("MATCH", ""), RuntimeProbePolicy(true, "debug", 2, 5_000, "auto"),
                RuntimeRoutePlanEvidence(paths.first(), paths.last(), 250, 0,
                    RoutePlanReasonCode.ROUTE_PLAN_REASON_CODE_HIGHEST_WEIGHTED_SCORE, validUntil, 8, 1,
                    custodyHash('b'), custodyHash('c'), 2, id), plannedNetwork)
        },
        commandClientFactory = RuntimeCommandClientFactory { error("manual connected fixture") },
        connectionOwner = CustodyConnectionOwner,
        telemetryOwner = CustodyImmediateTelemetryOwner,
        connectProbe = { emptyList() },
        routePlanSnapshotCore = core, routePlanSnapshotInstaller = AndroidMihomoRoutePlanSnapshotInstaller(native),
        routeCatalogOwner = object : AndroidRuntimeRouteCatalogOwnerPort {
            override fun bind(ownerEpoch: String, artifactSHA256: String) { boundOwner = ownerEpoch }
            override fun clear(ownerEpoch: String) = Unit
        },
        routePlanNetworkContextProvider = { network },
        routePlanDeadlines = TestRoutePlanSnapshotDeadlines(),
        nowMs = { clock }, logWarning = {}, logError = { _, _ -> },
        onStallObserved = { notified += it.id },
    )

    init {
        monitor.start()
        monitor.connected()
        check(boundOwner.isNotEmpty() && installed != null) { monitor.statusSnapshot().lastError }
    }

    fun refresh() = check(monitor.requestRoutePlanSnapshotRefresh(version))

    fun open(id: String, known: Boolean = true, winner: String? = null) {
        val base = custodyFlow(id, if (known) custodyRef(owner = boundOwner, planID = planID(),
            deadline = validUntil) else null).copy(createdAt = ++clock)
        val flow = if (winner == null) base else base.copy(
            routePlanApplied = true, routePlanGeneration = 1L, routePlanWinnerAdapter = winner,
        )
        opened[id] = flow
        monitor.writeConnectionSnapshots(listOf(flow))
    }

    fun close(
        id: String,
        success: Boolean,
        recorded: Boolean = false,
        presentation: RuntimeRoutePresentation? = monitor.currentPresentation(),
    ) {
        val flow = checkNotNull(opened.remove(id))
        clock += 6_000L
        val closed = flow.copy(state = "closed", closed = true, closedAt = clock,
            download = if (success) 2_048L else 0L, stallFallbackRecorded = recorded)
        monitor.writeConnectionSnapshots(listOf(if (success) closed else closed.withMeasuredWait()), presentation)
    }

    fun switchToCellular() { network = CUSTODY_CELL }
}

private object CustodyConnectionOwner : AndroidRuntimeMonitorConnectionOwnerPort {
    override fun launch(acceptTicket: (AndroidRuntimeMonitorConnectionTicket) -> Boolean, task: () -> Unit): AndroidRuntimeMonitorConnectionAdmission {
        val ticket = AndroidRuntimeMonitorConnectionTicket(1)
        check(acceptTicket(ticket))
        return AndroidRuntimeMonitorConnectionAdmission.Admitted(ticket)
    }
    override fun stop(ticket: AndroidRuntimeMonitorConnectionTicket, timeoutMs: Long) =
        AndroidRuntimeMonitorConnectionStopResult(AndroidRuntimeMonitorConnectionStopKind.Stopped, "JVM fixture")
    override fun snapshot() = AndroidRuntimeMonitorConnectionOwnerSnapshot(null, true, false, null)
}

private object CustodyImmediateTelemetryOwner : AndroidRuntimeMonitorTelemetryOwnerPort {
    private var lease: AndroidRuntimeMonitorTelemetryLease? = null
    private var nextID = 0L
    override fun attach(subject: AndroidRuntimeMonitorTelemetrySubject, acceptLease: (AndroidRuntimeMonitorTelemetryLease) -> Boolean): AndroidRuntimeMonitorTelemetryAttachResult {
        val next = AndroidRuntimeMonitorTelemetryLease(++nextID, subject)
        check(acceptLease(next)); lease = next
        return AndroidRuntimeMonitorTelemetryAttachResult.Attached(next)
    }
    override fun admit(lease: AndroidRuntimeMonitorTelemetryLease, kind: AndroidRuntimeMonitorTelemetryKind, coalesceKey: String,
        onTerminal: (AndroidRuntimeMonitorTelemetryTerminal) -> Unit, action: (AndroidRuntimeMonitorTelemetryClaim) -> Unit): AndroidRuntimeMonitorTelemetryAdmission {
        val claim = AndroidRuntimeMonitorTelemetryClaim(lease, ++nextID, kind, coalesceKey)
        action(claim)
        return AndroidRuntimeMonitorTelemetryAdmission.Accepted(claim)
    }
    override fun isCurrent(claim: AndroidRuntimeMonitorTelemetryClaim) = lease == claim.lease
    override fun stop(lease: AndroidRuntimeMonitorTelemetryLease, timeoutMs: Long): AndroidRuntimeMonitorTelemetryStopResult {
        this.lease = null
        return AndroidRuntimeMonitorTelemetryStopResult(AndroidRuntimeMonitorTelemetryStopKind.Settled, "JVM fixture")
    }
    override fun snapshot() = AndroidRuntimeMonitorTelemetryOwnerSnapshot(lease, emptyList(), false, null,
        nextID, 0, 0, 0, 0, 0, 0, 0)
}
