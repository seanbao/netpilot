package app.netpilot.android
import app.netpilot.contract.v1.RuntimeRouteSource
import app.netpilot.contract.v1.RuntimeRouteSelectionBasis
import app.netpilot.contract.v1.RuntimeTLSRaceSkip
import app.netpilot.contract.v1.RuntimeSelectionDetail
import app.netpilot.contract.v1.RuntimeRouteChangeReason
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class RuntimeConnectionEventMapperTest {
    @Test
    fun `historical delay belongs only to the actual eligible primary`() {
        val row = snapshot().copy(
            routeSource = "yaml", routeOriginalAdapter = "group", network = "tcp", routeSelectionBasis = "ranked",
            routeCandidateCount = 3, routeSelectionDetail = "recent", routePriorDeliveryGapMs = 529,
        )
        fun read(s: RuntimeConnectionSnapshot) =
            RuntimeConnectionEventMapper.lifecycleObservation("profile-1", s, false, 3_000).routeDecision
        assertEquals(RuntimeSelectionDetail.RUNTIME_SELECTION_DETAIL_RECENT, read(row).selectionDetail)
        assertEquals(529, read(row).priorDeliveryGapMs)
        assertEquals(0, read(row.copy(routePriorDeliveryGapMs = 30_001)).priorDeliveryGapMs)
        assertEquals(0, read(row.copy(routeSelectionDetail = "waiting")).priorDeliveryGapMs)
        for (invalid in listOf(
            row.copy(routeCandidateCount = 1), row.copy(routeSelectionBasis = "fallback"),
            row.copy(routeSelectionBasis = "tls_race"), row.copy(network = "udp"),
            row.copy(routeSelectionDetail = "arbitrary diagnostic"), row.copy(routeSelectionDetail = ""),
        )) {
            assertEquals(RuntimeSelectionDetail.RUNTIME_SELECTION_DETAIL_UNSPECIFIED, read(invalid).selectionDetail)
            assertEquals(0, read(invalid).priorDeliveryGapMs)
        }
    }

    @Test
    fun `TCP skip facts survive only on a valid serial selection`() {
        val flow = snapshot().copy(
            network = "tcp", routeSource = "yaml", routeOriginalAdapter = "Gateway",
            routeSelectionBasis = "original", routeDirectCandidate = true, routeCandidateCount = 3,
            routeTLSRaceSkip = "non_tls",
        )
        fun skip(s: RuntimeConnectionSnapshot) = RuntimeConnectionEventMapper
            .lifecycleObservation("profile-1", s, false, 3_000).routeDecision.tlsRaceSkip
        assertEquals(RuntimeTLSRaceSkip.RUNTIME_TLS_RACE_SKIP_NON_TLS, skip(flow))
        for (unknown in listOf(
            flow.copy(routeTLSRaceSkip = "arbitrary payload"),
            flow.copy(routeSelectionBasis = "tls_race"), flow.copy(network = "udp"),
            flow.copy(routeCandidateCount = 0), flow.copy(routeTLSRaceSkip = ""),
        )) {
            assertEquals(RuntimeTLSRaceSkip.RUNTIME_TLS_RACE_SKIP_UNSPECIFIED, skip(unknown))
        }
    }

    @Test
    fun `retain filtered direct family separately from a proxy race`() {
        val flow = snapshot().copy(
            routeSource = "yaml",
            routeOriginalAdapter = "Gateway",
            routeSelectionBasis = "tls_race",
            routeCandidateCount = 5,
            routeDirectMissingIpVersion = 6,
        )
        val decision = RuntimeConnectionEventMapper.lifecycleObservation(
            "profile-1", flow, false, 3_000,
        ).routeDecision
        assertEquals(5, decision.candidateCount)
        assertFalse(decision.directCandidate)
        assertFalse(decision.directRaced)
        assertEquals(6, decision.directMissingIpVersion)
    }

    @Test
    fun `download decisions remain distinct from a race and a stable prior`() {
        val base = snapshot().copy(
            routeSource = "yaml",
            routeOriginalAdapter = "Gateway",
            routeCandidateCount = 6,
            routeDirectCandidate = true,
        )
        for ((name, expected) in mapOf(
            "collecting" to RuntimeRouteSelectionBasis.RUNTIME_ROUTE_SELECTION_BASIS_COLLECTING,
            "trial_ended" to RuntimeRouteSelectionBasis.RUNTIME_ROUTE_SELECTION_BASIS_TRIAL_ENDED,
            "transfer_retained" to RuntimeRouteSelectionBasis.RUNTIME_ROUTE_SELECTION_BASIS_TRANSFER_RETAINED,
        )) {
            val message = RuntimeConnectionEventMapper.lifecycleObservation(
                "profile-1", base.copy(routeSelectionBasis = name), false, 3_000,
            )
            assertEquals(expected, message.routeDecision.selectionBasis)
            assertEquals(6, message.routeDecision.candidateCount)
            assertTrue(message.routeDecision.directCandidate)
            assertFalse(message.routeDecision.directRaced)
            assertEquals(0L, message.routeDecision.serverHelloUs)
        }
    }

    @Test
    fun `a retained original can win a real handshake without becoming a changed path`() {
        val flow = snapshot().copy(
            routeSource = "yaml",
            routeOriginalAdapter = "Gateway",
            routeOriginalLeaf = "node-a",
            routeSelectionBasis = "tls_race",
            routeCandidateCount = 5,
            routeDirectCandidate = true,
            routeDirectRaced = true,
            routeServerHelloUs = 8_456L,
        )
        val message = RuntimeConnectionEventMapper.lifecycleObservation("profile-1", flow, false, 3_000)
        assertEquals(RuntimeRouteSource.RUNTIME_ROUTE_SOURCE_YAML, message.routeSource)
        val decision = message.routeDecision
        assertEquals(RuntimeRouteSelectionBasis.RUNTIME_ROUTE_SELECTION_BASIS_TLS_RACE, decision.selectionBasis)
        assertEquals(5, decision.candidateCount)
        assertTrue(decision.directCandidate)
        assertTrue(decision.directRaced)
        assertEquals(8_456L, decision.serverHelloUs)
        assertEquals("", decision.grantSha256)
        val unknown = RuntimeConnectionEventMapper.lifecycleObservation(
            "profile-1", flow.copy(routeSelectionBasis = "future"), false, 3_000,
        )
        assertEquals(0, unknown.routeDecision.candidateCount)
        assertFalse(unknown.routeDecision.directRaced)
    }

    @Test
    fun `the original route and actual fallback permission travel together`() {
        val digest = "sha256:" + "a".repeat(64)
        val connection = snapshot().copy(
            routeSource = "netpilot",
            routeOriginalAdapter = "Gateway",
            routeOriginalLeaf = "node-a",
            routeChangeReason = "fallback",
            routeGrantSHA256 = digest,
        )
        val decision = RuntimeConnectionEventMapper.lifecycleObservation("profile-1", connection, false, 3_000).routeDecision
        assertEquals("Gateway", decision.originalAdapter)
        assertEquals("node-a", decision.originalLeaf)
        assertEquals(RuntimeRouteChangeReason.RUNTIME_ROUTE_CHANGE_REASON_FALLBACK, decision.reason)
        assertEquals(digest, decision.grantSha256)
        val original = RuntimeConnectionEventMapper.lifecycleObservation("profile-1", connection.copy(routeSource = "yaml"), false, 3_000).routeDecision
        assertEquals("", original.grantSha256)
        assertEquals(RuntimeRouteChangeReason.RUNTIME_ROUTE_CHANGE_REASON_UNSPECIFIED, original.reason)
    }

    @Test
    fun `maps native route source and keeps absent or unknown values unspecified`() {
        val yaml = RuntimeRouteSource.RUNTIME_ROUTE_SOURCE_YAML
        val netpilot = RuntimeRouteSource.RUNTIME_ROUTE_SOURCE_NETPILOT
        val unknown = RuntimeRouteSource.RUNTIME_ROUTE_SOURCE_UNSPECIFIED
        val cases = listOf(
            "" to unknown,
            "yaml" to yaml,
            "netpilot" to netpilot,
            "recommended" to unknown,
        )
        for ((source, expected) in cases) {
            val observation = RuntimeConnectionEventMapper.lifecycleObservation(
                profileID = "profile-1", snapshot = snapshot().copy(routeSource = source), suspect = false, nowMs = 3_000,
            )
            assertEquals(source, expected, observation.routeSource)
        }
    }

    @Test
    fun `application pause cannot become a download path score`() {
        val bytes = 8_000_000L
        val samples = listOf(2_000L, 602_000L).map { closedAt ->
            RuntimeConnectionEventMapper.metricSamples(
                profileID = "profile-1",
                snapshot = snapshot(
                    chain = emptyList(), upload = 1_000, download = bytes,
                    createdAt = 1_000, closedAt = closedAt,
                ),
                pathLookup = emptyMap(),
                matchKey = RuntimeMatchKey("DOMAIN", "download.example"),
                confirmedSuspect = false,
                logLevel = "info",
            ).samples.single()
        }
        samples.forEach { sample ->
            assertTrue(sample.success)
            assertEquals(bytes + 1_000L, sample.transferBytes)
            assertEquals(0L, sample.throughputBps)
        }
    }

    @Test
    fun suspectClosedConnectionAlwaysRecordsObservation() {
        val snapshot = snapshot(
            upload = 517,
            download = 0,
            closedAt = 7_000,
        ).withMeasuredWait()

        val observation = RuntimeConnectionEventMapper.observation(
            profileID = "profile-1",
            snapshot = snapshot,
            suspect = RuntimeConnectionEventMapper.isSuspect(snapshot),
            logLevel = "error",
            nowMs = 7_000,
        )!!

        assertTrue(observation.suspect)
        assertEquals(SUSTAINED_WITHOUT_DOWNSTREAM_TRAFFIC, observation.reason)
        assertEquals(7L, observation.closedUnixSeconds)
        assertEquals("tcp", observation.network)
        assertEquals("example.com", observation.host)
        assertEquals("Proxy", observation.outbound)
    }

    @Test
    fun `closed UDP upload without download is not sufficient failure evidence`() {
        val snapshot = snapshot(
            network = "udp",
            upload = 517,
            download = 0,
            closedAt = 4_000,
        )

        assertFalse(RuntimeConnectionEventMapper.isSuspect(snapshot))
        val observation = RuntimeConnectionEventMapper.lifecycleObservation(
            profileID = "profile-1",
            snapshot = snapshot,
            suspect = RuntimeConnectionEventMapper.isSuspect(snapshot),
            nowMs = 5_000,
        )
        assertFalse(observation.suspect)
        assertEquals("udp", observation.network)
        assertEquals("", observation.reason)
    }

    @Test
    fun unconfirmedSuspectDoesNotWriteMetricSampleAtDefaultLogLevel() {
        val mapping = RuntimeConnectionEventMapper.metricSamples(
            profileID = "profile-1",
            snapshot = snapshot(upload = 100, download = 0),
            pathLookup = emptyMap(),
            matchKey = RuntimeMatchKey("DOMAIN-SUFFIX", "example.com"),
            confirmedSuspect = false,
            logLevel = "error",
        )

        assertEquals(0, mapping.samples.size)
        assertEquals(0, mapping.successfulSamplesSkipped)
    }

    @Test
    fun confirmedSuspectWritesFailureSamplesForOutboundAndChainWithoutDuplicates() {
        val mapping = RuntimeConnectionEventMapper.metricSamples(
            profileID = "profile-1",
            snapshot = snapshot(
                outbound = "Proxy",
                outboundType = "selector",
                chain = listOf("Proxy", "node-a"),
                upload = 100,
                download = 0,
                createdAt = 1_000,
                closedAt = 2_000,
            ),
            pathLookup = mapOf(
                "Proxy" to AndroidRuntimePath("proxy_group", "Proxy"),
                "node-a" to AndroidRuntimePath("node", "node-a"),
            ),
            matchKey = RuntimeMatchKey("DOMAIN-SUFFIX", "example.com"),
            confirmedSuspect = true,
            logLevel = "error",
        )

        assertEquals(2, mapping.samples.size)
        assertEquals("Proxy", mapping.samples[0].path.name)
        assertEquals("node-a", mapping.samples[1].path.name)
        assertFalse(mapping.samples[0].success)
        assertEquals(0L, mapping.samples[0].throughputBps)
        assertEquals(CLOSED_WITHOUT_DOWNSTREAM_TRAFFIC, mapping.samples[0].failureReason)
        assertTrue(mapping.samples.all { it.id.startsWith("metric-") })
    }

    @Test
    fun successfulConnectionIsSkippedAtDefaultLogLevelAndCounted() {
        val mapping = RuntimeConnectionEventMapper.metricSamples(
            profileID = "profile-1",
            snapshot = snapshot(upload = 1_000, download = 9_000),
            pathLookup = emptyMap(),
            matchKey = RuntimeMatchKey("DOMAIN-SUFFIX", "example.com"),
            confirmedSuspect = false,
            logLevel = "error",
        )

        assertEquals(0, mapping.samples.size)
        assertEquals(1, mapping.successfulSamplesSkipped)
        assertNull(
            RuntimeConnectionEventMapper.observation(
                profileID = "profile-1",
                snapshot = snapshot(upload = 1_000, download = 9_000),
                suspect = false,
                logLevel = "error",
                nowMs = 5_000,
            ),
        )

        val live = RuntimeConnectionEventMapper.lifecycleObservation(
            profileID = "profile-1",
            snapshot = snapshot(
                state = "active",
                closed = false,
                closedAt = 0,
                upload = 1_000,
                download = 9_000,
            ),
            suspect = false,
            nowMs = 5_000,
        )
        assertEquals("active", live.state)
        assertEquals(0L, live.closedUnixSeconds)
        assertEquals("example.com", live.host)
    }

    @Test
    fun `pre-connect failure and secondary winner produce disjoint scoped samples`() {
        val mapping = RuntimeConnectionEventMapper.metricSamples(
            profileID = "profile-1",
            snapshot = snapshot(
                outbound = "DIRECT",
                outboundType = "direct",
                chain = listOf("DIRECT"),
                upload = 1_000,
                download = 9_000,
                routePlanWinnerAdapter = "DIRECT",
                routePlanFailedAdapters = listOf("Proxy"),
                routePlanGeneration = 7L,
                routePlanHedged = true,
            ),
            pathLookup = mapOf(
                "DIRECT" to AndroidRuntimePath("direct"),
                "Proxy" to AndroidRuntimePath("proxy_group", "Proxy"),
            ),
            matchKey = RuntimeMatchKey("DOMAIN-SUFFIX", "example.com"),
            confirmedSuspect = false,
            logLevel = "error",
        )

        assertEquals(2, mapping.samples.size)
        val failed = mapping.samples[0]
        val winner = mapping.samples[1]
        assertEquals("Proxy", failed.path.name)
        assertFalse(failed.success)
        assertEquals(0L, failed.transferBytes)
        assertEquals(PRECONNECT_CANDIDATE_FAILED, failed.failureReason)
        assertEquals(app.netpilot.contract.v1.PathType.PATH_TYPE_DIRECT, winner.path.type)
        assertTrue(winner.success)
        assertEquals(10_000L, winner.transferBytes)
    }

    @Test
    fun infoLogLevelRecordsSuccessfulMetricAndClosedObservation() {
        val snapshot = snapshot(
            chain = emptyList(),
            upload = 1_000,
            download = 9_000,
            createdAt = 1_000,
            closedAt = 2_000,
        )

        val observation = RuntimeConnectionEventMapper.observation(
            profileID = "profile-1",
            snapshot = snapshot,
            suspect = false,
            logLevel = "info",
            nowMs = 5_000,
        )
        val mapping = RuntimeConnectionEventMapper.metricSamples(
            profileID = "profile-1",
            snapshot = snapshot,
            pathLookup = emptyMap(),
            matchKey = RuntimeMatchKey("DOMAIN-SUFFIX", "example.com"),
            confirmedSuspect = false,
            logLevel = "info",
        )

        assertEquals("closed", observation!!.state)
        assertEquals(1, mapping.samples.size)
        assertTrue(mapping.samples.single().success)
        assertEquals(0L, mapping.samples.single().throughputBps)
        assertEquals("", mapping.samples.single().failureReason)
        assertEquals(0, mapping.successfulSamplesSkipped)
    }

    @Test
    fun blankHostDoesNotWriteMetricSamples() {
        val mapping = RuntimeConnectionEventMapper.metricSamples(
            profileID = "profile-1",
            snapshot = snapshot(host = "", upload = 1, download = 0),
            pathLookup = emptyMap(),
            matchKey = RuntimeMatchKey("DOMAIN", ""),
            confirmedSuspect = true,
            logLevel = "debug",
        )

        assertEquals(0, mapping.samples.size)
        assertEquals(0, mapping.successfulSamplesSkipped)
    }

    @Test
    fun `only measured idle windows after sending can suggest a stalled connection`() {
        val raw = snapshot(state = "active", closed = false, createdAt = 1000, closedAt = 0, upload = 392)
        assertFalse(RuntimeConnectionEventMapper.isSuspect(raw, 60_000))
        val flow = raw.withMeasuredWait()
        assertFalse(RuntimeConnectionEventMapper.isSuspect(flow, 6999))
        assertTrue(RuntimeConnectionEventMapper.isSuspect(flow, 7000))
        val window = flow.transferWindows.single()
        for (invalid in listOf(
            window.copy(uploadStartBytes = 0), window.copy(uploadEndBytes = 393),
            window.copy(elapsedNS = 5_999_999_999L), window.copy(terminal = true),
        )) assertFalse(RuntimeConnectionEventMapper.isSuspect(flow.copy(transferWindows = listOf(invalid)), 90_000))
        for (quiet in listOf(flow.copy(upload = 0), flow.copy(download = 1), flow.copy(host = ""),
            flow.copy(network = "udp"), flow.copy(chain = listOf("REJECT-DROP", "Group")),
            flow.copy(outbound = "reject"))) {
            assertFalse(RuntimeConnectionEventMapper.isSuspect(quiet, 9000))
        }
        assertFalse(RuntimeConnectionEventMapper.isSuspect(snapshot(upload = 392, closedAt = 3_100)))
        val closed = snapshot(upload = 392, closedAt = 7_000).withMeasuredWait()
        assertTrue(RuntimeConnectionEventMapper.isSuspect(closed))
        assertFalse(RuntimeConnectionEventMapper.isSuspect(closed.copy(download = 3686)))
        assertFalse(RuntimeConnectionEventMapper.isSuspect(closed.copy(transferWindowIssue = "invalid")))
    }

    @Test
    fun `sliding windows count only the full contiguous tail after the last write`() {
        val flow = snapshot(upload = 392, closedAt = 21_000)
        val windows = (13L..20L).map { second ->
            RuntimeTransferWindow(second, second * 1_000_000_000L, (second + 1) * 1_000_000_000L,
                1_000_000_000L, 392, 392, 0, 0, second == 20L)
        }
        fun suspect(rows: List<RuntimeTransferWindow>) =
            RuntimeConnectionEventMapper.isSuspect(flow.copy(transferWindows = rows))
        assertTrue(suspect(windows))
        assertTrue(suspect(windows.takeLast(6)))
        assertFalse(suspect(windows.takeLast(5)))
        assertFalse(suspect(windows.filterNot { it.sequence == 17L }))
        assertFalse(suspect(windows.takeLast(6).map { if (it.sequence == 15L) it.copy(uploadStartBytes = 0) else it }))
    }

    @Test
    fun `native fallback survives missing optional windows but requires a terminal unanswered TCP`() {
        val fallback = snapshot(upload = 392, closedAt = 6_000).copy(stallFallbackRecorded = true)
        assertTrue(RuntimeConnectionEventMapper.isSuspect(fallback))
        val row = RuntimeConnectionEventMapper.lifecycleObservation("profile-1", fallback, true, 6000)
        assertEquals(STALL_FALLBACK_RECORDED, row.reason)
        assertFalse(RuntimeConnectionEventMapper.isSuspect(fallback.copy(closed = false), 9000))
        assertFalse(RuntimeConnectionEventMapper.isSuspect(fallback.copy(closedAt = 5_999)))
        assertFalse(RuntimeConnectionEventMapper.isSuspect(fallback.copy(download = 1)))
    }

    @Test
    fun `pre-connect failure does not count the winning one-way connection as failed`() {
        val row = snapshot(upload = 392, closedAt = 7_000, routePlanWinnerAdapter = "Winner",
            routePlanFailedAdapters = listOf("Failed"), routePlanGeneration = 7).withMeasuredWait()
        val sample = RuntimeConnectionEventMapper.metricSamples("profile-1", row, emptyMap(),
            RuntimeMatchKey("DOMAIN", "example.com"), confirmedSuspect = false, logLevel = "debug").samples.single()
        assertEquals("Failed", sample.path.name)
        assertEquals(PRECONNECT_CANDIDATE_FAILED, sample.failureReason)
    }

    @Test
    fun `a fresh reply on a different path suppresses a timeout hint without changing evidence`() {
        val stall = snapshot(upload = 392, closedAt = 6_000).copy(
            host = "site.test", destinationPort = 443, network = "tcp", stallFallbackRecorded = true,
        )
        val success = stall.copy(
            host = "Site.Test.", outbound = "DIRECT", id = "other",
            closedAt = 6_001, download = 100, closed = true, stallFallbackRecorded = false,
        )
        assertTrue(success.hasReplyAfter(stall))
        assertTrue(success.copy(closedAt = 6_000).hasReplyAfter(stall))
        assertTrue(success.copy(closed = false, sampledAt = 7_000).hasReplyAfter(stall))
        assertFalse(success.copy(closedAt = 5_999).hasReplyAfter(stall))
        assertFalse(success.copy(destinationPort = 8443).hasReplyAfter(stall))
        assertFalse(success.copy(host = "other.test").hasReplyAfter(stall))
        assertFalse(success.copy(network = "udp").hasReplyAfter(stall))
        assertFalse(success.copy(download = 0).hasReplyAfter(stall))
        assertTrue(stall.stallFallbackRecorded)
    }

    @Test
    fun `stall hints throttle targets globally and distinguish a recorded fallback`() {
        val throttle = StallHintThrottle()
        assertTrue(throttle.admit("one.test", 443, 100))
        assertFalse(throttle.admit("two.test", 443, 10099))
        assertTrue(throttle.admit("two.test", 443, 10100))
        assertFalse(throttle.admit("One.Test.", 443, 60099))
        assertTrue(throttle.admit("one.test", 443, 60100))
        assertTrue(stallHintText(true).contains("按授权"))
        assertTrue(stallHintText(false).contains("if your rules allow it"))
        assertEquals(4000L, AndroidStallHints.DURATION_MS)
    }

    private fun snapshot(
        id: String = "conn-1",
        state: String = "closed",
        closed: Boolean = true,
        host: String = "example.com",
        destination: String = "93.184.216.34:443",
        rule: String = "domain_suffix=.example.com",
        outbound: String = "Proxy",
        outboundType: String = "selector",
        chain: List<String> = listOf("node-a"),
        upload: Long = 100,
        download: Long = 0,
        createdAt: Long = 1_000,
        closedAt: Long = 2_000,
        routePlanWinnerAdapter: String = "",
        routePlanFailedAdapters: List<String> = emptyList(),
        routePlanGeneration: Long = 0L,
        routePlanHedged: Boolean = false,
        network: String = "tcp",
    ): RuntimeConnectionSnapshot {
        return RuntimeConnectionSnapshot(
            id = id,
            state = state,
            closed = closed,
            host = host,
            destination = destination,
            rule = rule,
            outbound = outbound,
            outboundType = outboundType,
            chain = chain,
            upload = upload,
            download = download,
            createdAt = createdAt,
            closedAt = closedAt,
            routePlanWinnerAdapter = routePlanWinnerAdapter,
            routePlanFailedAdapters = routePlanFailedAdapters,
            routePlanGeneration = routePlanGeneration,
            routePlanHedged = routePlanHedged,
            network = network,
        )
    }
}

/** A single native sample with a stable upload count throughout the last six seconds. */
internal fun RuntimeConnectionSnapshot.withMeasuredWait(): RuntimeConnectionSnapshot {
    val end = if (closed) closedAt else createdAt + 6_000L
    return copy(transferWindows = listOf(RuntimeTransferWindow(
        1L, (end - 6_000L) * 1_000_000L, end * 1_000_000L, 6_000_000_000L,
        upload, upload, 0L, 0L, closed,
    )))
}
