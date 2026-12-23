package app.netpilot.android

import app.netpilot.contract.v1.MetricSample
import app.netpilot.contract.v1.RuntimeObservation
import app.netpilot.contract.v1.RuntimeRouteChangeReason
import app.netpilot.contract.v1.RuntimeRouteDecision
import app.netpilot.contract.v1.RuntimeRouteSelectionBasis
import app.netpilot.contract.v1.RuntimeSelectionDetail
import app.netpilot.contract.v1.RuntimeTLSRaceSkip
import app.netpilot.contract.v1.RuntimeRouteSource
import java.nio.charset.StandardCharsets
import java.security.MessageDigest
import kotlin.math.max

internal data class RuntimeConnectionSnapshot(
    val id: String,
    val state: String,
    val closed: Boolean,
    val host: String,
    val destination: String,
    val rule: String,
    val outbound: String,
    val outboundType: String,
    val chain: List<String>,
    val upload: Long,
    val download: Long,
    val createdAt: Long,
    val closedAt: Long,
    val destinationPort: Int = 0,
    val routeResolutionKind: String = "",
    val routeResolutionMode: String = "",
    val routeOriginalAdapter: String = "",
    val routeRuleFingerprint: String = "",
    val routePlanRecommendedAdapter: String = "",
    val routePlanSecondaryAdapter: String = "",
    val routePlanWinnerAdapter: String = "",
    val routePlanFailedAdapters: List<String> = emptyList(),
    val routePlanGeneration: Long = 0L,
    val routePlanApplied: Boolean = false,
    val routePlanHedged: Boolean = false,
    val network: String = "",
    val transferWindows: List<RuntimeTransferWindow> = emptyList(),
    val transferWindowIssue: String = "",
    val routeAttemptBinding: RuntimeRouteAttemptBinding? = null,
    val routeAttemptBindingIssue: String = "",
    val nativePlanCustody: RuntimeNativePlanCustodyRef? = null,
    // Host-only join to an already installed native/Core scope, never current-network inference.
    val flowNetworkCustody: RuntimeFlowNetworkCustody? = null,
    // Native scheduling hint only; Core independently binds and authorizes the
    // trial through its existing admission record, never this presentation field.
    val routeTransferTrialIdentitySHA256: String = "",
    val routeSource: String = "",
    val routeOriginalLeaf: String = "",
    val routeChangeReason: String = "",
    val routeGrantSHA256: String = "",
    val routeSelectionBasis: String = "",
    val routeCandidateCount: Int = 0,
    val routeDirectCandidate: Boolean = false,
    val routeDirectRaced: Boolean = false,
    val routeServerHelloUs: Long = 0,
    val routeDirectMissingIpVersion: Int = 0,
    val routeTLSRaceSkip: String = "",
    val routeSelectionDetail: String = "",
    val routePriorDeliveryGapMs: Int = 0,
    val stallFallbackRecorded: Boolean = false,
    // Only for suppressing stale Android hints. Never sent to Core or used for learning.
    val stallPresentation: RuntimeRoutePresentation? = null,
    val appOwner: AndroidLiveConnectionOwner? = null,
    // Android inspection only. Never included in Core observation payloads.
    val ownerQuery: AndroidConnectionOwnerQuery? = null,
    // Lower bound from the monitor, carried unmodified through queue retries.
    // Never use it to produce a timing sample or extend a route lease.
    val sampledAt: Long = 0L,
)

internal data class RuntimeMetricSampleMapping(
    val samples: List<MetricSample>,
    val successfulSamplesSkipped: Int,
)

internal fun runtimeRoutePlanSecondaryTag(routePlan: RuntimeRoutePlanEvidence): String? =
    routePlan.secondary?.let(::runtimePathTag)

internal object RuntimeConnectionEventMapper {
    fun observationID(profileID: String, snapshot: RuntimeConnectionSnapshot): String =
        stableEvidenceID("connection", profileID, snapshot.id, snapshot.createdAt.toString())

    // A snapshot taken just before a fast close can reach Core afterwards.
    // Timestamping it on dequeue would make the real terminal look stale.
    // A flow opened during the scan and its last completed window provide
    // tighter bounds. None of these timestamps may be in the future.
    private fun RuntimeConnectionSnapshot.activeSampleTime(nowMs: Long): Long {
        val start = sampledAt.takeIf { it in 1..nowMs } ?: return nowMs
        val created = createdAt.takeIf { it in start..nowMs } ?: start
        val last = transferWindows.lastOrNull()?.observedUnixNS?.div(1_000_000L)
        return last?.takeIf { it in created..nowMs } ?: created
    }

    fun isSuspect(snapshot: RuntimeConnectionSnapshot, nowMs: Long = snapshot.closedAt): Boolean {
        val end = if (snapshot.closed) snapshot.closedAt else snapshot.activeSampleTime(nowMs)
        if (snapshot.createdAt <= 0 || end < snapshot.createdAt || end > nowMs ||
            snapshot.host.isBlank() || !snapshot.network.equals("tcp", ignoreCase = true) ||
            snapshot.upload <= 0 || snapshot.download != 0L ||
            rejected(snapshot.outbound) || rejected(snapshot.outboundType) || snapshot.chain.any(::rejected)
        ) return false
        // The native callback checks the exact attempt, scope and alternative path.
        // It can be present even when an optional transfer window was dropped.
        if (snapshot.stallFallbackRecorded) return snapshot.closed && end - snapshot.createdAt >= 5_000L
        if (snapshot.transferWindowIssue.isNotEmpty() || end - snapshot.createdAt < 6_000L) return false

        // A TCP stream can carry one-way reports. Record only a weak observation
        // after six measured seconds *after* the last write. Do not count idle
        // time before the first write, time spent uploading, or delivery lag.
        // The native sampler keeps a sliding tail; only a contiguous suffix counts.
        val windows = snapshot.transferWindows
        val last = windows.lastOrNull() ?: return false
        if (last.terminal != snapshot.closed || last.observedUnixNS / 1_000_000L > end) return false
        var remainingNS = 6_000_000_000L
        var cursor = last.observedUnixNS
        for (i in windows.indices.reversed()) {
            val w = windows[i]
            if (w.uploadStartBytes != snapshot.upload || w.uploadEndBytes != snapshot.upload ||
                w.downloadStartBytes != 0L || w.downloadEndBytes != 0L ||
                w.startedUnixNS / 1_000_000L < snapshot.createdAt || w.observedUnixNS != cursor ||
                w.elapsedNS <= 0L || w.startedUnixNS >= cursor
            ) return false
            remainingNS -= minOf(w.elapsedNS, cursor - w.startedUnixNS)
            if (remainingNS <= 0L) return true
            cursor = w.startedUnixNS
        }
        return false
    }

    private fun rejected(adapter: String) = adapter.equals("REJECT", true) || adapter.equals("REJECT-DROP", true)

    fun observation(
        profileID: String,
        snapshot: RuntimeConnectionSnapshot,
        suspect: Boolean,
        logLevel: String,
        nowMs: Long,
    ): RuntimeObservation? {
        if (!shouldRecordRuntimeObservation(logLevel, snapshot.closed, suspect)) return null

        return lifecycleObservation(profileID, snapshot, suspect, nowMs)
    }

    /**
     * Maps the complete connection lifecycle for the process-local realtime view.
     * Durable history and learning policy are applied separately by Core when the
     * lifecycle reaches `closed`.
     */
    fun lifecycleObservation(
        profileID: String,
        snapshot: RuntimeConnectionSnapshot,
        suspect: Boolean,
        nowMs: Long,
    ): RuntimeObservation {
        val eventTime = if (snapshot.closed) {
            snapshot.closedAt.takeIf { it in 1..nowMs } ?: nowMs
        } else {
            snapshot.activeSampleTime(nowMs)
        }
        val observedAt = eventTime.coerceAtLeast(1L) / 1_000L
        val routeSource = when (snapshot.routeSource) {
            "yaml" -> RuntimeRouteSource.RUNTIME_ROUTE_SOURCE_YAML
            "netpilot" -> RuntimeRouteSource.RUNTIME_ROUTE_SOURCE_NETPILOT
            else -> RuntimeRouteSource.RUNTIME_ROUTE_SOURCE_UNSPECIFIED
        }
        return RuntimeObservation.newBuilder()
            .setProfileId(profileID)
            .setId(observationID(profileID, snapshot))
            .setState(snapshot.state)
            .setNetwork(snapshot.network.lowercase())
            .setHost(snapshot.host)
            .setDestination(snapshot.destination)
            .setRule(snapshot.rule)
            .setOutbound(snapshot.outbound)
            .setOutboundType(snapshot.outboundType)
            .addAllChain(snapshot.chain)
            .setUploadBytes(snapshot.upload.coerceAtLeast(0L))
            .setDownloadBytes(snapshot.download.coerceAtLeast(0L))
            .setCreatedUnixSeconds(snapshot.createdAt.coerceAtLeast(0L) / 1_000L)
            .setObservedUnixSeconds(observedAt.coerceAtLeast(1L))
            .setSuspect(suspect)
            .setReason(when {
                !suspect -> ""
                snapshot.closed && snapshot.stallFallbackRecorded -> STALL_FALLBACK_RECORDED
                else -> SUSTAINED_WITHOUT_DOWNSTREAM_TRAFFIC
            })
            .setRouteSource(routeSource)
            .apply {
                if (routeSource != RuntimeRouteSource.RUNTIME_ROUTE_SOURCE_UNSPECIFIED && snapshot.routeOriginalAdapter.isNotBlank()) {
                    val routing = RuntimeRouteDecision.newBuilder()
                        .setOriginalAdapter(snapshot.routeOriginalAdapter)
                        .setOriginalLeaf(snapshot.routeOriginalLeaf)
                    val basis = routeBasisByName[snapshot.routeSelectionBasis]
                    if (basis != null && snapshot.routeCandidateCount in 1..8) {
                        routing.setSelectionBasis(basis)
                            .setCandidateCount(snapshot.routeCandidateCount)
                            .setDirectCandidate(snapshot.routeDirectCandidate)
                            .setDirectRaced(snapshot.routeDirectRaced)
                            .setServerHelloUs(snapshot.routeServerHelloUs)
                            .setDirectMissingIpVersion(snapshot.routeDirectMissingIpVersion)
                        // The core validates the full reason/transport matrix.
                        // Do not carry a primary's prediction across a real
                        // fallback or racing handshake even on this first hop.
                        if (snapshot.routeCandidateCount > 1 &&
                            basis != RuntimeRouteSelectionBasis.RUNTIME_ROUTE_SELECTION_BASIS_TLS_RACE &&
                            basis != RuntimeRouteSelectionBasis.RUNTIME_ROUTE_SELECTION_BASIS_FALLBACK
                        ) {
                            routeDetailByName[snapshot.routeSelectionDetail]?.let { detail ->
                                val historical = when (snapshot.routeSelectionDetail) {
                                    "recent", "history", "short_pair" -> true
                                    else -> false
                                }
                                if (!historical || (snapshot.network.equals("tcp", ignoreCase = true) &&
                                        basis == RuntimeRouteSelectionBasis.RUNTIME_ROUTE_SELECTION_BASIS_RANKED)) {
                                    routing.setSelectionDetail(detail)
                                    if (historical && snapshot.routePriorDeliveryGapMs in 1..30_000) {
                                        routing.setPriorDeliveryGapMs(snapshot.routePriorDeliveryGapMs)
                                    }
                                }
                            }
                        }
                        if (snapshot.network.equals("tcp", ignoreCase = true) &&
                            basis != RuntimeRouteSelectionBasis.RUNTIME_ROUTE_SELECTION_BASIS_TLS_RACE
                        ) {
                            tlsRaceSkipByName[snapshot.routeTLSRaceSkip]?.let { routing.setTlsRaceSkip(it) }
                        }
                    }
                    if (routeSource == RuntimeRouteSource.RUNTIME_ROUTE_SOURCE_NETPILOT) {
                        routing.setGrantSha256(snapshot.routeGrantSHA256).setReason(when (snapshot.routeChangeReason) {
                            "fallback" -> RuntimeRouteChangeReason.RUNTIME_ROUTE_CHANGE_REASON_FALLBACK
                            "transfer_comparison" -> RuntimeRouteChangeReason.RUNTIME_ROUTE_CHANGE_REASON_TRANSFER_COMPARISON
                            "trial" -> RuntimeRouteChangeReason.RUNTIME_ROUTE_CHANGE_REASON_TRIAL
                            else -> RuntimeRouteChangeReason.RUNTIME_ROUTE_CHANGE_REASON_UNSPECIFIED
                        })
                    }
                    setRouteDecision(routing)
                }
                snapshot.runtimeTransferObservation()?.let(::setTransfer)
                if (snapshot.closed) {
                    setClosedUnixSeconds(observedAt.coerceAtLeast(1L))
                }
                // A native clock anomaly or incomplete optional capture must
                // not prevent ordinary connection lifecycle reporting.
                if (hasTransfer() && !runtimeTransferObservationIsValid(build())) clearTransfer()
            }
            .build()
    }

    fun metricSamples(
        profileID: String,
        snapshot: RuntimeConnectionSnapshot,
        pathLookup: Map<String, AndroidRuntimePath>,
        matchKey: RuntimeMatchKey,
        confirmedSuspect: Boolean,
        logLevel: String,
    ): RuntimeMetricSampleMapping {
        if (snapshot.host.isBlank()) {
            return RuntimeMetricSampleMapping(emptyList(), successfulSamplesSkipped = 0)
        }
        val failedRoutePlanAdapters = snapshot.routePlanFailedAdapters
            .map(String::trim)
            .filter(String::isNotBlank)
            .distinct()
        if (
            !shouldRecordRuntimeMetricSample(
                logLevel,
                snapshot.upload,
                snapshot.download,
                confirmedSuspect,
            ) && failedRoutePlanAdapters.isEmpty()
        ) {
            val skipped = if (snapshot.download > 0 && !isVerboseRuntimeLogLevel(logLevel)) 1 else 0
            return RuntimeMetricSampleMapping(emptyList(), successfulSamplesSkipped = skipped)
        }
        val transferBytes = Math.addExact(
            snapshot.upload.coerceAtLeast(0L),
            snapshot.download.coerceAtLeast(0L),
        )
        val success = snapshot.download > 0
        val winnerTag = snapshot.routePlanWinnerAdapter.trim().ifBlank {
            snapshot.outbound.trim()
        }
        val winnerTags = linkedSetOf<String>()
        winnerTag.takeIf(String::isNotBlank)?.let(winnerTags::add)
        if (snapshot.routePlanGeneration <= 0L) {
            snapshot.chain.map(String::trim).filter(String::isNotBlank).forEach(winnerTags::add)
        }
        val failedTags = failedRoutePlanAdapters.filterNot { failed ->
            sameRuntimeAdapter(failed, winnerTag)
        }
        val recordedAt = max(snapshot.closedAt, snapshot.createdAt).coerceAtLeast(1_000L) / 1_000L
        val sampleSpecs = buildList {
            failedTags.forEach { tag ->
                add(RouteMetricSampleSpec(tag, success = false, PRECONNECT_CANDIDATE_FAILED))
            }
            // An actual pre-connect failure on a different candidate does not
            // turn an unconfirmed one-way winner into a second failure.
            if (success || confirmedSuspect) winnerTags.forEach { tag ->
                add(
                    RouteMetricSampleSpec(
                        tag,
                        success,
                        if (success) "" else CLOSED_WITHOUT_DOWNSTREAM_TRAFFIC,
                    ),
                )
            }
        }
        return RuntimeMetricSampleMapping(
            samples = sampleSpecs.map { spec ->
                val tag = spec.tag
                val path = runtimePathForTag(tag, snapshot.outboundType, pathLookup)
                MetricSample.newBuilder()
                    .setId(
                        stableEvidenceID(
                            "metric",
                            profileID,
                            snapshot.id,
                            snapshot.closedAt.toString(),
                            matchKey.kind,
                            matchKey.value,
                            path.type,
                            path.name,
                            spec.success.toString(),
                        ),
                    )
                    .setProfileId(profileID)
                    .setMatchKind(matchKey.kind)
                    .setMatchValue(matchKey.value)
                    .setPath(path.toProto())
                    .setSuccess(spec.success)
                    // Lifetime bytes include idle, pause and upload time. They
                    // cannot score download suitability for this target/path.
                    // Exact native transfer windows travel with observations.
                    .setThroughputBps(0L)
                    .setTransferBytes(if (spec.success) transferBytes else 0L)
                    .setFailureReason(spec.failureReason)
                    .setRecordedUnixSeconds(recordedAt.coerceAtLeast(1L))
                    .build()
            },
            successfulSamplesSkipped = 0,
        )
    }
}

private data class RouteMetricSampleSpec(
    val tag: String,
    val success: Boolean,
    val failureReason: String,
)

internal fun stableEvidenceID(prefix: String, vararg parts: String): String {
    require(prefix.matches(Regex("[a-z][a-z0-9-]{0,31}")))
    val digest = MessageDigest.getInstance("SHA-256")
    parts.forEach { part ->
        digest.update(part.toByteArray(StandardCharsets.UTF_8))
        digest.update(0.toByte())
    }
    return "$prefix-${digest.digest().toLowercaseHex()}"
}

internal const val CLOSED_WITHOUT_DOWNSTREAM_TRAFFIC = "closed without downstream traffic"
internal const val SUSTAINED_WITHOUT_DOWNSTREAM_TRAFFIC = "sustained_without_downstream_traffic"
internal const val PRECONNECT_CANDIDATE_FAILED = "pre-connect candidate failed before winner"

internal const val STALL_FALLBACK_RECORDED = "zero_download_stall_fallback_recorded"

private val routeDetailByName = RuntimeSelectionDetail.values()
    .filter { it != RuntimeSelectionDetail.UNRECOGNIZED && it != RuntimeSelectionDetail.RUNTIME_SELECTION_DETAIL_UNSPECIFIED }
    .associateBy { it.name.removePrefix("RUNTIME_SELECTION_DETAIL_").lowercase() }

private val tlsRaceSkipByName = RuntimeTLSRaceSkip.values()
    .filter { it != RuntimeTLSRaceSkip.UNRECOGNIZED }
    .associateBy { it.name.removePrefix("RUNTIME_TLS_RACE_SKIP_").lowercase() }

private val routeBasisByName = mapOf(
    "scoped" to RuntimeRouteSelectionBasis.RUNTIME_ROUTE_SELECTION_BASIS_SCOPED,
    "original" to RuntimeRouteSelectionBasis.RUNTIME_ROUTE_SELECTION_BASIS_ORIGINAL,
    "only_eligible" to RuntimeRouteSelectionBasis.RUNTIME_ROUTE_SELECTION_BASIS_ONLY_ELIGIBLE,
    "ranked" to RuntimeRouteSelectionBasis.RUNTIME_ROUTE_SELECTION_BASIS_RANKED,
    "stable" to RuntimeRouteSelectionBasis.RUNTIME_ROUTE_SELECTION_BASIS_STABLE,
    "collecting" to RuntimeRouteSelectionBasis.RUNTIME_ROUTE_SELECTION_BASIS_COLLECTING,
    "trial_ended" to RuntimeRouteSelectionBasis.RUNTIME_ROUTE_SELECTION_BASIS_TRIAL_ENDED,
    "transfer_retained" to RuntimeRouteSelectionBasis.RUNTIME_ROUTE_SELECTION_BASIS_TRANSFER_RETAINED,
    "tls_race" to RuntimeRouteSelectionBasis.RUNTIME_ROUTE_SELECTION_BASIS_TLS_RACE,
    "fallback" to RuntimeRouteSelectionBasis.RUNTIME_ROUTE_SELECTION_BASIS_FALLBACK,
    "exploration" to RuntimeRouteSelectionBasis.RUNTIME_ROUTE_SELECTION_BASIS_EXPLORATION,
    "transfer" to RuntimeRouteSelectionBasis.RUNTIME_ROUTE_SELECTION_BASIS_TRANSFER,
    "fixed" to RuntimeRouteSelectionBasis.RUNTIME_ROUTE_SELECTION_BASIS_FIXED,
)
