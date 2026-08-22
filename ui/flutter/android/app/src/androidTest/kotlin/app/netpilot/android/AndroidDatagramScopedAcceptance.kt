package app.netpilot.android

import android.os.SystemClock
import android.system.Os
import app.netpilot.contract.v1.*
import io.nekohasekai.mihomo.Mihomo
import java.io.File
import java.net.URI
import org.json.JSONArray
import org.json.JSONObject

/** Detached test observations; none is permission or a replacement catalog capture. */
internal data class DatagramChoiceRefreshSource(
    val config: RuntimeConfigResponse,
    val status: TunnelStatusResponse,
    val network: RuntimeNetworkContextSnapshot,
    val dns: RuntimeDNSCaptureSource,
    val nativeOwner: AndroidRouteAuthoritySource,
    val nativeScoped: AndroidScopedEnhancementExecutionStatus,
)

/** Only a proven generation-only read conflict may use the one fresh-source read. */
internal fun canRefreshDatagramChoices(response: ResponseEnvelope, before: DatagramChoiceRefreshSource,
    after: DatagramChoiceRefreshSource, nowElapsed: Long, absoluteDeadline: Long): Boolean {
    if (nowElapsed < 0 || nowElapsed >= absoluteDeadline || !response.hasError() ||
        response.error.code != ErrorCode.ERROR_CODE_CONFLICT || response.error.origin != ErrorOrigin.ERROR_ORIGIN_CORE) return false
    fun valid(value: DatagramChoiceRefreshSource): Boolean {
        val c = value.config; val lifecycle = value.status.lifecycle
        val authority = value.status.runtime.monitor.routeAuthoritySource
        val n = value.network; val d = value.dns; val owner = value.nativeOwner; val scoped = value.nativeScoped
        return c.hasStateVersion() && Regex("s1:[0-9a-f]{32}").matches(c.stateVersion.lineage) && c.stateVersion.generation > 0 &&
            c.profileId.isNotEmpty() && c.configurationRevision.isNotEmpty() && c.profileContentSha256.isNotEmpty() &&
            lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING && lifecycle.profileId == c.profileId &&
            lifecycle.hasSession() && lifecycle.session.hasSession() && lifecycle.session.session.ref.opaqueId.isNotEmpty() &&
            lifecycle.session.session.ref.generation > 0 && lifecycle.session.session.revision > 0 && lifecycle.session.session.updatedUnixMs > 0 &&
            lifecycle.artifactApply.state == TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_APPLIED &&
            lifecycle.artifactApply.hasAppliedArtifact() && lifecycle.artifactApply.appliedArtifact.configSha256.isNotEmpty() &&
            value.status.runtime.monitor.hasRouteAuthoritySource() && authority.profileId == c.profileId && authority.ownerEpoch.isNotEmpty() &&
            authority.artifactSha256 == "sha256:${lifecycle.artifactApply.appliedArtifact.configSha256}" &&
            owner.ownerEpoch == authority.ownerEpoch && owner.artifactSHA256 == authority.artifactSha256 &&
            Regex("[0-9a-f]{32}").matches(owner.nativeRuntimeToken) &&
            n.androidNetworkGeneration > 0 && n.revision > 0 && n.dnsEpoch > 0 && n.routeEpoch > 0 &&
            d.captureId.isNotEmpty() && d.ownerEpoch == authority.ownerEpoch && d.artifactSha256 == authority.artifactSha256 &&
            d.androidNetworkGeneration == n.androidNetworkGeneration && d.networkGeneration == n.revision && d.dnsEpoch == n.dnsEpoch &&
            (if (!scoped.installed) !scoped.current && scoped.scopeCount == 0 else scoped.current && scoped.scopeCount > 0 &&
                scoped.validUntilUnixMS > 0 && scoped.nativeEpoch != "0" && scoped.ownerEpoch == authority.ownerEpoch &&
                scoped.loadedArtifactSHA256 == authority.artifactSha256 && scoped.androidNetworkGeneration == n.androidNetworkGeneration &&
                scoped.networkGeneration == n.revision && scoped.dnsEpoch == n.dnsEpoch && scoped.routeEpoch == n.routeEpoch)
    }
    return valid(before) && valid(after) && before.config.stateVersion.lineage == after.config.stateVersion.lineage &&
        after.config.stateVersion.generation > before.config.stateVersion.generation &&
        before.config.profileId == after.config.profileId && before.config.configurationRevision == after.config.configurationRevision &&
        before.config.profileContentSha256 == after.config.profileContentSha256 &&
        before.status.lifecycle.session == after.status.lifecycle.session &&
        before.status.lifecycle.artifactApply.appliedArtifact == after.status.lifecycle.artifactApply.appliedArtifact &&
        before.status.runtime.monitor.routeAuthoritySource == after.status.runtime.monitor.routeAuthoritySource &&
        before.network == after.network && before.dns == after.dns && before.nativeOwner == after.nativeOwner &&
        // Current/expiry are validity observations, not source publication or
        // plan counters. Compare only the installed collection's source here.
        before.nativeScoped.let { a -> after.nativeScoped.let { b ->
            a.installed == b.installed && a.scopeCount == b.scopeCount && a.ownerEpoch == b.ownerEpoch &&
                a.loadedArtifactSHA256 == b.loadedArtifactSHA256 && a.networkContextID == b.networkContextID &&
                a.androidNetworkGeneration == b.androidNetworkGeneration && a.networkGeneration == b.networkGeneration &&
                a.dnsEpoch == b.dnsEpoch && a.routeEpoch == b.routeEpoch && a.nativeEpoch == b.nativeEpoch &&
                a.ruleRevision == b.ruleRevision && a.proxyRevision == b.proxyRevision
        } }
}

/** P17-only observer around existing production grant/cache clients; never installs native scopes. */
internal class AndroidDatagramScopedAcceptance(
    private val directory: File,
    private val profile: String,
    private val host: ProductionControlV1ConnectedTestClient,
    private val runtime: TypedRuntimeTestClient,
    private val grants: EnhancementGrantLifecycleConnectedTestClient,
    private val report: JSONObject,
    private val checkpoint: (String) -> Unit,
) {
    private val shared = AndroidScopedPublicLearningInstrumentedTest()
    private val running = shared.running(host, profile)
    private val artifact = running.lifecycle.artifactApply.appliedArtifact.configSha256
    private val source = shared.awaitSource(host, profile, artifact)
    private val network = checkNotNull(AndroidRoutingNetworkContextAuthority.snapshot())
    private val dns = checkNotNull(AndroidDNSCaptureStatus.decode(AndroidNativeDNSCapture.status()).source)
    private val configuration = runtime.runtimeConfig(profile)
    private val confirmed = linkedMapOf<String, Confirmed>()
    private val cold = linkedMapOf<String, RuntimeEnhancementTargetCacheEntry>()
    private var installed: ScopedEnhancementExecutionStatus? = null
    private var captureToken: String? = null
    private var capturePhase: String? = null

    private data class Confirmed(val choices: ReadEnhancementGrantChoicesResponse, val rule: EnhancementGrantRuleChoice,
        val review: EnhancementGrantReview, val slot: EnhancementGrantSlot)

    init {
        check(dns.ownerEpoch == source.ownerEpoch && dns.artifactSHA256 == source.artifactSha256 &&
            dns.androidNetworkGeneration == network.androidNetworkGeneration && dns.networkGeneration == network.revision && dns.dnsEpoch == network.dnsEpoch)
        check(grants.readGrants(profile).slotsCount == 0)
        report.put("grant_exchanges", JSONArray()).put("cache_page_exchanges", JSONArray()).put("choice_source_checks", JSONArray())
            .put("p17_source_base64", encoded(source.toByteArray())).put("p17_network_base64", encoded(network.toProto().toByteArray()))
            .put("p17_dns_source_base64", encoded(dns.toProto().toByteArray())).put("explicit_grants", JSONArray())
            .put("legacy_plan_not_used_as_permission", true).put("warm_UDP_health_read_stage_exported", false)
    }

    private fun unchanged(absoluteDeadline: Long = Long.MAX_VALUE) {
        check(SystemClock.elapsedRealtime() < absoluteDeadline)
        val status = host.tunnelStatus()
        check(status.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING && status.lifecycle.profileId == profile &&
            status.lifecycle.session.session == running.lifecycle.session.session && status.lifecycle.artifactApply.appliedArtifact == running.lifecycle.artifactApply.appliedArtifact)
        check(runtime.runtimeConfig(profile).configurationRevision == configuration.configurationRevision &&
            AndroidRoutingNetworkContextAuthority.snapshot() == network && shared.awaitSource(host, profile, artifact, absoluteDeadline) == source &&
            AndroidDNSCaptureStatus.decode(AndroidNativeDNSCapture.status()).source == dns)
        check(SystemClock.elapsedRealtime() < absoluteDeadline)
    }

    private fun read(label: String, command: ExecuteRequest): ExecuteResponse {
        val row = JSONObject().put("label", label)
        return grants.readCaptured(command, beforeSend = { request ->
            row.put("request_base64", encoded(request.toByteArray())); report.getJSONArray("grant_exchanges").put(row)
            checkpoint("${label}_send_pending")
        }, onResponse = { _, raw -> row.put("response_base64", encoded(raw)); checkpoint("${label}_response_retained") }).execute
    }

    private fun mutate(label: String, command: ExecuteRequest): ExecuteResponse {
        val request = grants.prepare(command)
        val row = JSONObject().put("label", label).put("request_base64", encoded(request.toByteArray()))
        report.getJSONArray("grant_exchanges").put(row); checkpoint("${label}_single_send_pending")
        val response = grants.send(request, onResponse = { _, raw ->
            row.put("response_base64", encoded(raw)); checkpoint("${label}_response_retained")
        }).execute
        val receipt = when (command.operationCase) {
            ExecuteRequest.OperationCase.CONFIRM_ENHANCEMENT_GRANT -> response.confirmEnhancementGrant.mutation
            ExecuteRequest.OperationCase.REVOKE_ENHANCEMENT_GRANT -> response.revokeEnhancementGrant.mutation
            else -> error("P17 owns only explicit grant confirm/revoke")
        }
        check(receipt.ref == request.mutationRef && receipt.state == MutationState.MUTATION_STATE_COMMITTED)
        return response
    }

    private data class ChoiceSourceCapture(val row: JSONObject, val originals: LinkedHashMap<String, ByteArray>)

    private fun choiceSource(label: String, absoluteDeadline: Long, full: Boolean,
        captures: MutableList<ChoiceSourceCapture>): DatagramChoiceRefreshSource {
        check(label.matches(Regex("[-a-zA-Z0-9.]{1,160}")))
        val row = JSONObject().put("label", label).put("absolute_deadline_elapsed_ms", absoluteDeadline)
            .put("started_elapsed_ms", SystemClock.elapsedRealtime())
        val retained = linkedMapOf<String, ByteArray>()
        captures.add(ChoiceSourceCapture(row, retained))
        fun remember(suffix: String, bytes: ByteArray) {
            check(bytes.size in 1..64 * 1024)
            val name = "$label-$suffix"; check(retained.put(name, bytes) == null); row.put(suffix, name)
            check(SystemClock.elapsedRealtime() < absoluteDeadline) { "original choices source budget exhausted" }
        }
        // Host/Native source reads precede the final Core version read. Keep
        // the RuntimeConfig -> OP157 interval free of filesystem/report writes.
        check(absoluteDeadline - SystemClock.elapsedRealtime() >= 5_000 && !Thread.currentThread().isInterrupted)
        val status = host.tunnelStatus(); remember("host-status.pb", status.toByteArray())
        val currentNetwork = checkNotNull(AndroidRoutingNetworkContextAuthority.snapshot())
        remember("network.pb", currentNetwork.toProto().toByteArray())
        val rawDNS = AndroidNativeDNSCapture.status(); remember("dns-status.json", rawDNS.toByteArray())
        val currentDNS = checkNotNull(AndroidDNSCaptureStatus.decode(rawDNS).source)
        remember("dns-source.pb", currentDNS.toProto().toByteArray())
        val rawOwner = Mihomo.routeAuthorityOwnerJSON(); remember("native-owner.json", rawOwner.toByteArray())
        val owner = JSONObject(rawOwner)
        check(owner.keys().asSequence().toSet() == setOf("owner_epoch", "artifact_sha256", "native_runtime_token"))
        val nativeOwner = AndroidRouteAuthoritySource(owner.getString("owner_epoch"), owner.getString("artifact_sha256"), owner.getString("native_runtime_token"))
        val rawScoped = Mihomo.scopedEnhancementExecutionStatusJSON(); remember("native-scoped.json", rawScoped.toByteArray())
        val nativeScoped = AndroidScopedEnhancementExecutionStatus.decode(rawScoped)
        check(nativeScoped.scopeCount == confirmed.size && nativeScoped.installed == confirmed.isNotEmpty() &&
            (!nativeScoped.installed || nativeScoped.current))
        if (full) {
            val finalOwner = Mihomo.routeAuthorityOwnerJSON(); remember("native-owner-final.json", finalOwner.toByteArray())
            val finalNetwork = checkNotNull(AndroidRoutingNetworkContextAuthority.snapshot())
            remember("network-final.pb", finalNetwork.toProto().toByteArray())
            val finalDNS = AndroidNativeDNSCapture.status(); remember("dns-status-final.json", finalDNS.toByteArray())
            check(finalOwner == rawOwner && finalNetwork == currentNetwork && AndroidDNSCaptureStatus.decode(finalDNS).source == currentDNS)
        }
        check(status.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING && status.lifecycle.profileId == profile &&
            status.lifecycle.session.session == running.lifecycle.session.session &&
            status.lifecycle.artifactApply.appliedArtifact == running.lifecycle.artifactApply.appliedArtifact &&
            status.runtime.monitor.routeAuthoritySource == source && currentNetwork == network && currentDNS == dns)
        val config = runtime.runtimeConfig(profile, absoluteDeadline = absoluteDeadline)
        remember("config.pb", config.toByteArray())
        check(config.profileId == profile && config.configurationRevision == configuration.configurationRevision &&
            config.profileContentSha256 == configuration.profileContentSha256 && SystemClock.elapsedRealtime() < absoluteDeadline)
        row.put("finished_elapsed_ms", SystemClock.elapsedRealtime())
        return DatagramChoiceRefreshSource(config, status, currentNetwork.toProto(), currentDNS.toProto(), nativeOwner, nativeScoped)
    }

    private fun choices(endpoint: URI): ReadEnhancementGrantChoicesResponse {
        // Original OP157 allowance, shared by both reads and all source checks.
        val until = SystemClock.elapsedRealtime() + 10_000
        val captures = mutableListOf<ChoiceSourceCapture>()
        val exchanges = linkedMapOf<String, ByteArray>()
        var sawConflict = false
        var primaryFailure: Throwable? = null
        fun exchange(label: String, snapshot: DatagramChoiceRefreshSource): ResponseEnvelope {
            val command = ExecuteRequest.newBuilder().setReadEnhancementGrantChoices(ReadEnhancementGrantChoicesRequest.newBuilder()
                .setProfileId(profile).setExpectedStateVersion(snapshot.config.stateVersion)
                .setExpectedConfigurationRevision(snapshot.config.configurationRevision).setExpectedArtifactSha256(source.artifactSha256)
                .setExpectedOwnerEpoch(source.ownerEpoch).setKind(EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_RULE).setLimit(32)).build()
            val row = JSONObject().put("label", label)
            val fileLabel = label.replace('_', '-') // Existing archive/cleanup filename contract.
            return grants.readChoicesWithStateConflict(command, until, beforeSend = { request ->
                val raw = request.toByteArray(); check(exchanges.put("$fileLabel-request.pb", raw) == null)
                row.put("request_base64", encoded(raw)); report.getJSONArray("grant_exchanges").put(row)
            }, onResponse = { _, raw ->
                check(exchanges.put("$fileLabel-response.pb", raw) == null); row.put("response_base64", encoded(raw))
            })
        }
        try {
            val initial = choiceSource("${endpoint.host}-initial", until, false, captures)
            val first = exchange("${endpoint.host}_actual157", initial)
            if (!first.hasError()) return first.execute.readEnhancementGrantChoices
            sawConflict = true
            val fresh = choiceSource("${endpoint.host}-conflict-fresh", until, true, captures)
            check(canRefreshDatagramChoices(first, initial, fresh, SystemClock.elapsedRealtime(), until)) {
                "choices conflict was not a proven generation-only source refresh"
            }
            report.put("choice_generation_conflicts", report.optInt("choice_generation_conflicts") + 1)
            val second = exchange("${endpoint.host}_actual157_fresh1", fresh)
            check(!second.hasError()) { "fresh choices remained in conflict; no further read or mutation" }
            return second.execute.readEnhancementGrantChoices
        } catch (error: Throwable) {
            primaryFailure = error
            throw error
        } finally {
            try {
                // Archive only after the original response/failure, always
                // before Preview/Confirm. A normal first read needs no new
                // full source archive; a conflict retains BOTH observations.
                for ((name, raw) in exchanges) original(name, raw)
                if (sawConflict || primaryFailure != null) for (capture in captures) {
                    for ((name, raw) in capture.originals) original(name, raw)
                    report.getJSONArray("choice_source_checks").put(capture.row)
                }
                checkpoint("${endpoint.host}_choices_exchanges_retained")
                check(SystemClock.elapsedRealtime() < until) { "original choices budget exhausted during archive" }
            } catch (archiveFailure: Throwable) {
                if (primaryFailure != null) primaryFailure.addSuppressed(archiveFailure) else throw archiveFailure
            } finally {
                exchanges.values.forEach { it.fill(0) }
                captures.forEach { capture -> capture.originals.values.forEach { it.fill(0) } }
            }
        }
    }

    fun confirmBetaRules(endpoints: Collection<URI>) {
        check(confirmed.isEmpty() && endpoints.size == 2 && endpoints.all { it.host.startsWith("beta.") })
        for (endpoint in endpoints.sortedBy { it.host }) {
            unchanged()
            val choices = choices(endpoint)
            check(choices.profileId == profile && choices.configurationRevision == configuration.configurationRevision && choices.nextOffset == choices.totalChoices)
            val rule = choices.rulesList.single { it.kind.equals("DOMAIN", true) && it.value == endpoint.host }
            check(rule.descriptorKnown && !rule.disabled && rule.adapterIsGroup && rule.originalAdapter == GROUP)
            val review = read("${endpoint.host}_actual158", ExecuteRequest.newBuilder().setPreviewEnhancementGrant(
                PreviewEnhancementGrantRequest.newBuilder().setProfileId(profile).setExpectedStateVersion(choices.sourceStateVersion)
                    .setExpectedConfigurationRevision(configuration.configurationRevision).setCatalogIdentitySha256(choices.catalogIdentitySha256)
                    .setRule(EnhancementGrantRuleReference.newBuilder().setBindingOrdinal(rule.bindingOrdinal))
                    .setPermissions(EnhancementGrantPermissionIntent.newBuilder().setWithinOriginalGroup(true).setProxyToDirect(true)
                        .setDirectToProxy(false).setActiveProbe(false).setHedge(false))).build()).previewEnhancementGrant.review
            check(review.scope.hasRule() && review.scope.rule.ruleFingerprint == rule.ruleFingerprint && review.scope.rule.originalGroup.name == GROUP &&
                review.permissions.withinOriginalGroup && review.permissions.proxyToDirect && !review.permissions.directToProxy &&
                !review.permissions.activeProbe && !review.permissions.hedge && review.permissions.otherGroupsCount == 0)
            val response = mutate("${endpoint.host}_actual159", ExecuteRequest.newBuilder().setConfirmEnhancementGrant(
                ConfirmEnhancementGrantRequest.newBuilder().setProfileId(profile).setReviewId(review.reviewId).setReviewSha256(review.reviewSha256)
                    .setExpectedCollectionRevision(review.collectionRevision).setExpectedSlotRevision(review.slotRevision)).build()).confirmEnhancementGrant
            val slot = grants.readGrants(profile).slotsList.single { it.record.recordId == response.result.recordId }
            check(slot.desiredState == "active" && slot.record.origin == "explicit_review_confirm" && slot.record.scope == review.scope &&
                slot.record.identitySha256 == response.result.recordSha256)
            confirmed[endpoint.host] = Confirmed(choices, rule, review, slot)
            installed = shared.awaitGrantInstalled(host, network, source, expectedScopeCount = confirmed.size.toLong())
            report.getJSONArray("explicit_grants").put(JSONObject().put("hostname", endpoint.host).put("choices_base64", encoded(choices.toByteArray()))
                .put("review_base64", encoded(review.toByteArray())).put("slot_base64", encoded(slot.toByteArray()))
                .put("installed_status_base64", encoded(checkNotNull(installed).toByteArray())))
        }
        check(confirmed.size == 2)
        report.put("installed_scoped_base64", encoded(checkNotNull(installed).toByteArray()))
        for (endpoint in endpoints) check(cache("before_business", endpoint).isEmpty())
    }

    fun beginCapture(phase: String, absoluteDeadline: Long = Long.MAX_VALUE) {
        unchanged(absoluteDeadline); check(captureToken == null && phase in setOf("cold", "warm"))
        val raw = Mihomo.beginRouteSelectionDiagnosticCaptureJSON(source.ownerEpoch, source.artifactSha256)
        check(raw.toByteArray().size <= 64 * 1024)
        val begin = JSONObject(raw); captureToken = begin.getString("capture_token"); capturePhase = phase
        check(captureToken!!.matches(Regex("rsdc1:[0-9a-f]{32}")))
        original("$phase-selection-begin.json", raw.toByteArray())
    }

    private fun cache(label: String, endpoint: URI): List<RuntimeEnhancementTargetCacheEntry> {
        val identity = target(endpoint)
        return grants.readTargetCache(RuntimeEnhancementTargetCachePageFirst.newBuilder().setProfileId(profile).setTarget(identity).setPageSize(2).build()) { exchange ->
            report.getJSONArray("cache_page_exchanges").put(JSONObject().put("label", "$label:${endpoint.host}")
                .put("request_base64", encoded(exchange.request.toByteArray())).put("response_base64", encoded(exchange.response.toByteArray())))
        }.entries.also { check(it.size <= 1) }
    }

    fun assertNoScopedLearning(endpoint: URI) { check(cache("protected_native_target", endpoint).isEmpty()) }

    fun assertNativeFlow(endpoint: URI, flow: JSONObject) {
        val grant = confirmed[endpoint.host] ?: return
        val metadata = flow.getJSONObject("metadata")
        check(metadata.getString("routeRuleFingerprint") == grant.rule.ruleFingerprint && metadata.getString("routeOriginalAdapter") == GROUP &&
            metadata.getBoolean("routeRuleIndexKnown") && metadata.optInt("routeRuleIndex") == grant.rule.ruleIndex)
        val chain = flow.getJSONArray("chains")
        check(chain.getString(0) == NODE && (0 until chain.length()).any { chain.getString(it) == GROUP })
    }

    /** Original client times and native selection times share this physical Android clock. */
    fun verifyPhase(clients: JSONArray, endpoints: Collection<URI>, phase: String, alias: String, wholeDeadline: Long) {
        check(clients.length() == 4 && capturePhase == phase)
        unchanged(wholeDeadline)
        val until = minOf(wholeDeadline, SystemClock.elapsedRealtime() + 10_000)
        val beta = endpoints.filter { it.host.startsWith("beta.") }
        val expectedAttempts = if (phase == "cold") 1 else 2
        var matched: Map<String, RuntimeEnhancementTargetCacheEntry>
        do {
            unchanged(until)
            matched = beta.mapNotNull { endpoint -> cache("${phase}_matched_wait", endpoint).singleOrNull()?.let { endpoint.host to it } }.toMap()
            check(SystemClock.elapsedRealtime() <= until)
            if (matched.size == 2 && matched.values.all { it.datagramAttemptsCount == expectedAttempts }) break
            check(SystemClock.elapsedRealtime() < until) { "real scoped UDP receipts did not arrive within original phase budget" }
            SystemClock.sleep(200)
        } while (true)
        val raw = Mihomo.readRouteSelectionDiagnosticCaptureJSON(checkNotNull(captureToken))
        check(raw.toByteArray().size <= 64 * 1024); original("$phase-selection-read.json", raw.toByteArray())
        val capture = JSONObject(raw)
        check(capture.getString("capture_token") == captureToken && capture.getString("owner_epoch") == source.ownerEpoch &&
            capture.getString("artifact_sha256") == source.artifactSha256 && capture.getLong("dropped_count") == 0L)
        val rows = capture.getJSONArray("rows")
        val readStages = JSONObject()
        for (index in 0 until clients.length()) {
            val client = clients.getJSONObject(index); val endpoint = endpoints.single { it.host == client.getString("hostname") }
            if (!endpoint.host.startsWith("beta.")) { assertNoScopedLearning(endpoint); continue }
            val grant = checkNotNull(confirmed[endpoint.host]); val entry = checkNotNull(matched[endpoint.host]); val status = checkNotNull(installed)
            val s = entry.source
            check(entry.target == target(endpoint) && entry.recordId == grant.slot.record.recordId && s.recordSha256 == grant.slot.record.identitySha256 &&
                s.scopeSha256 == grant.review.scopeSha256 && s.configurationRevision == configuration.configurationRevision &&
                s.catalogIdentitySha256 == grant.choices.catalogIdentitySha256 && s.ruleFingerprint == grant.rule.ruleFingerprint &&
                s.ruleSpace == grant.rule.ruleSpace && s.bindingOrdinal == grant.rule.bindingOrdinal && s.originalAdapter == GROUP &&
                s.publication.ownerEpoch == source.ownerEpoch && s.publication.artifactSha256 == source.artifactSha256 &&
                s.publication.nativeEpoch == status.nativeEpoch && s.publication.ruleRevision == status.ruleRevision &&
                s.publication.proxyRevision == status.proxyRevision && s.networkContextId == status.networkContextId && s.dnsContextId == dns.dnsContextID)
            check(!entry.hasTransfer() && entry.setupPriorsCount == 0 && entry.responseStartPriorsCount == 0 && !entry.datagramAttemptsTruncated)
            check(entry.pathsCount > 0 && entry.pathsList.all { it.level == "bidirectional" && it.summary.latencyP50Ms == 0 &&
                it.summary.failureCount == 0 && it.summary.successCount == expectedAttempts })
            val attempts = entry.datagramAttemptsList.filter { it.startedAtUnixMs in client.getLong("started_unix_ms")-250..client.getLong("ended_unix_ms")+2_000 }
            check(attempts.size == 1)
            val attempt = attempts.single()
            check(attempt.stage == "matched_bidirectional" && attempt.peerIp == alias && attempt.peerPort == endpoint.port &&
                attempt.sentBytes != 0L && attempt.receivedBytes != 0L && attempt.adapterChainList.first() == NODE && GROUP in attempt.adapterChainList &&
                entry.pathsList.any { it.candidateIdentity == attempt.candidateIdentity && it.summary.successCount > 0 })
            if (phase == "cold") cold[endpoint.host] = entry else {
                val prior = checkNotNull(cold[endpoint.host])
                check(prior.datagramAttemptsList.all { it in entry.datagramAttemptsList } &&
                    entry.datagramAttemptsList.map { it.attemptId }.distinct().size == 2 && attempt !in prior.datagramAttemptsList)
            }
            val selections = (0 until rows.length()).map(rows::getJSONObject).filter { row ->
                row.getInt("source_port") == client.getInt("local_port") && row.getInt("destination_port") == endpoint.port && row.getString("network") == "udp" &&
                    row.getString("rule_fingerprint") == grant.rule.ruleFingerprint && row.getBoolean("source_matches_begin") && row.getBoolean("owner_same_at_observation") &&
                    row.getLong("started_unix_ns") / 1_000_000 in client.getLong("started_unix_ms")-250..client.getLong("ended_unix_ms")+2_000
            }
            val qualified = selections.filter { it.getString("event_kind") == "scoped_select_return" && it.getString("outcome_stage") == "select_qualified" &&
                it.getBoolean("stage_accepted_known") && it.getBoolean("stage_accepted") }
            check(qualified.size == 2 && qualified.map { it.getString("candidate_sha256") }.distinct().size == 2 &&
                qualified.all { it.getBoolean("candidate_direction_known") } && qualified.count { it.getBoolean("candidate_direct") } == 1)
            val chosen = selections.single { it.getString("event_kind") == "selection_return" }
            val actualStage = chosen.getString("plan_stage")
            val validStage = if (phase == "cold") actualStage in setOf("scoped_learning_read_view_missing", "scoped_learning_read_entry_missing")
                else actualStage == "scoped_learning_read_accepted"
            check(chosen.getBoolean("selector_scoped") && chosen.getBoolean("metadata_scoped") &&
                chosen.getString("plan_reason") == "confirmed_scoped_native_udp_rank" && chosen.getString("apply_stage") == "scoped_apply_applied" && validStage)
            readStages.put(endpoint.host, actualStage)
            check(
                chosen.getString("candidate_sha256") == qualified.single { !it.getBoolean("candidate_direct") }.getString("candidate_sha256"))
        }
        report.put("${phase}_scoped_matched_targets", JSONArray(matched.keys.toList()))
            .put("${phase}_actual_UDP_health_read_stages", readStages)
        if (phase == "warm") report.put("warm_UDP_health_read_stage_exported", true)
        check(SystemClock.elapsedRealtime() <= wholeDeadline)
        endCapture()
    }

    fun endCapture() {
        captureToken?.let { token ->
            val raw = Mihomo.endRouteSelectionDiagnosticCaptureJSON(token)
            val value = JSONObject(raw)
            check(value.getString("capture_token") == token && value.getBoolean("closed") && value.getBoolean("observer_released") &&
                value.getBoolean("timer_released") && value.getLong("dropped_count") == 0L)
            original("${capturePhase}-selection-end.json", raw.toByteArray()); captureToken = null; capturePhase = null
        }
    }

    fun revokeOwned() {
        endCapture()
        for (record in confirmed.values.map { it.slot.record }) {
            val current = grants.readGrants(profile); val slot = current.slotsList.single { it.record.recordId == record.recordId }
            check(slot.record == record)
            if (slot.desiredState != "active") continue
            mutate("${record.recordId}_actual160", ExecuteRequest.newBuilder().setRevokeEnhancementGrant(RevokeEnhancementGrantRequest.newBuilder()
                .setProfileId(profile).setRecordId(record.recordId).setExpectedRecordRevision(record.revision).setExpectedRecordSha256(record.identitySha256)
                .setExpectedCollectionRevision(current.collectionRevision).setExpectedSlotRevision(slot.slotRevision)).build())
        }
        check(grants.readGrants(profile).slotsList.none { it.desiredState == "active" })
    }

    private fun original(name: String, bytes: ByteArray) {
        check(bytes.size in 1..64 * 1024); val file = File(directory, name)
        check(file.createNewFile()) { "preserve original P17 capture; never overwrite" }; file.writeBytes(bytes); Os.chmod(file.path, 0b110000000)
    }

    companion object {
        const val NODE = "DatagramLabProxy"
        const val GROUP = "DatagramLabGroup"
        private fun encoded(bytes: ByteArray) = AndroidScopedPublicLearningInstrumentedTest.encoded(bytes)
        private fun target(endpoint: URI) = RuntimeTargetIdentity.newBuilder().setKind("domain").setValue(endpoint.host).setPort(endpoint.port).setProtocol("udp").setFamily("any").build()

        fun assertOrdinary(page: ReadRuntimeTargetEvidenceResponse, routeTargetEpoch: Long) {
            check(routeTargetEpoch == 0L && !page.hasScope() && !page.currentNetworkVerified)
            if (page.totalRetainedItems > 0) check(page.observationOnly)
            for (row in page.itemsList) {
                check(row.observationOnly && row.target.epoch == 0L && !row.target.hasRecentResult() && !row.hasTransfer())
                if (row.hasDetail()) check(row.detail.level.isEmpty() && row.detail.verificationId.isEmpty() &&
                    !row.detail.hasSummary() && !row.detail.hasObservation() && row.detail.rawEvent.targetEpoch == 0L && row.detail.rawEvent.hasOrdinaryObservation())
            }
        }
    }
}
