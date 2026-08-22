package app.netpilot.android

import android.content.Context
import android.os.SystemClock
import android.util.Base64
import app.netpilot.contract.v1.*
import app.netpilot.android.AndroidScopedPublicLearningInstrumentedTest.Companion as Shared
import java.io.File
import org.json.JSONArray
import org.json.JSONObject

/** Download-only custody. It never searches a catalogue by name/content to acquire ownership. */
internal class ScopedDownloadOwnedFixtureCustody private constructor(
    private val context: Context,
    private val file: File,
    private val report: JSONObject,
    private val originals: ListProfilesResponse,
    private val baseline: TunnelStatusResponse,
    private val emptyPending: TargetOperationIntentSnapshot,
    private val originalPreferences: UiPreferences,
    private val recovered: JSONObject? = null,
) : ScopedDownloadCoreMutationRetention {
    private val coreFence = OwnedScopedDownloadCoreFence(recovered?.let { version(it.getString("known_core_version")) } ?: originals.stateVersion)
    private val profiles = OwnedDailyUseProfiles(originals.activeProfileId, originals.profilesList)
    private val session = OwnedStoppedFixtureCustody(baseline, emptyPending)
    private val hostFence = OwnedRoutingComparisonHostFence()
    private lateinit var wire: AndroidScopedPublicLearningInstrumentedTest.Wire
    private var fixture: String? = recovered?.optString("fixture_id")?.takeIf(String::isNotEmpty)
    private var summary: ProfileSummary? = recovered?.optString("fixture_summary")?.takeIf(String::isNotEmpty)?.let { ProfileSummary.parseFrom(bytes(it)) }
    private var desired: String? = recovered?.optString("fixture_desired_sha256")?.takeIf(String::isNotEmpty)
    private var active: String? = recovered?.optString("fixture_active")?.takeIf(String::isNotEmpty)
    private var policy: String? = recovered?.optString("fixture_policy_sha256")?.takeIf(String::isNotEmpty)
    private var frozenRunning: TunnelStatusResponse? = recovered?.optString("running_status")?.takeIf(String::isNotEmpty)?.let { TunnelStatusResponse.parseFrom(bytes(it)) }
    private var frozenNative: AndroidPlatformNativeRuntimeDurableState? = recovered?.optJSONObject("native_state")?.let(::nativeState)
    private var stopped: TunnelStatusResponse = baseline
    private var recoveredProfilesChecked = recovered == null
    private var ordinaryPause: PreservedDownloadPauseEvidence? = null
    private var ordinaryPauseProof: OwnedDownloadPauseIntentChain.Proof? = null

    fun beginOrdinaryPause(target: RuntimeTargetIdentity, configuration: String, controlRevision: Long) {
        check(ordinaryPause == null && fixture != null && pending() == emptyPending)
        knownCatalog()
        ordinaryPause = PreservedDownloadPauseEvidence(context, report.getString("run_id"), emptyPending,
            checkNotNull(fixture), target, configuration, controlRevision, originals.stateVersion.lineage)
        report.put("owned_pause_intent_evidence", ordinaryPause!!.reference())
            .put("ui_expected_configuration_revision", configuration).put("ui_expected_control_revision_unsigned", java.lang.Long.toUnsignedString(controlRevision))
        persist("ordinary_UI_pause_original_baseline_and_observer_retained")
    }
    fun observeOrdinaryPause(): Boolean = checkNotNull(ordinaryPause).observe(pending()).also { observed ->
        if (observed) { report.put("owned_pause_intent_evidence", ordinaryPause!!.reference())
            .put("ordinary_pause_original_ref", Shared.encoded(ordinaryPause!!.originalRef().toByteArray())); persist("ordinary_UI_pause_original_typed_pending_retained") }
    }
    fun finishOrdinaryPause() {
        val evidence = checkNotNull(ordinaryPause); check(ordinaryPauseProof == null)
        val ref = evidence.originalRef() // Frozen actual typed UI intent, never a fresh ref or a reconstructed request.
        val response = read("ordinary_UI_pause_query_original_ref", ExecuteRequest.newBuilder()
            .setQueryMutation(QueryMutationRequest.newBuilder().setRef(ref)).build()).queryMutation
        try {
            ordinaryPauseProof = evidence.finish(pending(), response)
        } finally { report.put("owned_pause_intent_evidence", evidence.reference()); persist("ordinary_UI_pause_original_chain_retained_before_cleanup") }
    }
    private fun expectedPending(): TargetOperationIntentSnapshot = ordinaryPauseProof?.after ?: if (ordinaryPause == null) emptyPending
        else error("ordinary UI outcome/intent chain unknown; no Stop/Delete")
    private fun expectedDocuments(): JSONObject = JSONObject(report.getJSONObject("original_documents").toString()).also { expected ->
        ordinaryPauseProof?.let { expected.put("netpilot-target-intent/intent.pb", it.finalDiskSHA256) }
    }
    private fun requireClosedOrdinaryPause() {
        if (ordinaryPause == null && ordinaryPauseProof == null) return
        if (ordinaryPauseProof == null) {
            val evidence = checkNotNull(ordinaryPause)
            val error = IllegalStateException("original ordinary UI pause intent chain not closed; no Stop/Delete")
            if (!evidence.isClosed()) runCatching { evidence.finish(runCatching { pending() }.getOrNull(), null) }.exceptionOrNull()?.let(error::addSuppressed)
            report.put("owned_pause_intent_evidence", evidence.reference()); persist("ordinary_UI_pause_unknown_original_evidence_preserved")
            throw error
        }
        check(pending() == expectedPending() && shared.documents(context).toString() == expectedDocuments().toString())
    }
    private val shared = AndroidScopedPublicLearningInstrumentedTest()

    init {
        check(originals.activeProfileId == report.getString("original_active_profile_id") && originals.nextPageToken.isEmpty())
        check(!emptyPending.hasIntent() && emptyPending.revision.isNotBlank())
        originals.profilesList.forEach { original ->
            check(report.getJSONObject("original_profiles").getJSONObject(original.id).getString("catalog_summary_sha256") == Shared.sha256(original.toByteArray()))
        }
        if (recovered != null) {
            if (report.has("owned_pause_intent_evidence")) {
                ordinaryPauseProof = PreservedDownloadPauseEvidence.restoreValidated(context, report, emptyPending,
                    checkNotNull(fixture), originals.stateVersion.lineage)
            }
            val retained = recovered.getJSONArray("core_terminals")
            coreFence.restoreAcknowledgedHistory((0 until retained.length()).map { MutationReceipt.parseFrom(bytes(retained.getString(it))) })
            check(recovered.isNull("pending_core_ref") && !recovered.getBoolean("core_ack_pending"))
            val start = recovered.optString("start_ref").takeIf(String::isNotEmpty)
            if (start != null) {
                hostFence.beforeStart(MutationRef.parseFrom(bytes(start)))
                hostFence.started(HostCommandReceipt.parseFrom(bytes(recovered.getString("start_terminal"))))
                hostFence.beforeStop(MutationRef.parseFrom(bytes(recovered.getString("stop_ref"))))
                hostFence.stopped(HostCommandReceipt.parseFrom(bytes(recovered.getString("stop_terminal"))))
                hostFence.requireClosed()
                check(frozenRunning != null && frozenNative?.observedOwner != null)
            }
        }
    }
    fun bind(value: AndroidScopedPublicLearningInstrumentedTest.Wire) { check(!::wire.isInitialized); wire = value; persist("custody_bound") }
    override fun beforeDispatch(ref: MutationRef) { coreFence.begin(ref); persist("original_Core_ref_before_dispatch") }
    override fun committed(receipt: MutationReceipt) { coreFence.committed(receipt); persist("original_Core_terminal_retained") }
    override fun beforeLeaseRelease() { coreFence.requireNoPending() }
    private fun checkDeadline() { check(SystemClock.elapsedRealtime() < wire.absoluteDeadline && !Thread.currentThread().isInterrupted) { "original download/cleanup deadline exhausted; do not renew" } }
    private fun read(label: String, command: ExecuteRequest): ExecuteResponse { checkDeadline(); return wire.read(label, command).also { checkDeadline() } }
    private fun catalog() = read("custody_catalog", ExecuteRequest.newBuilder().setListProfiles(ListProfilesRequest.newBuilder().setPageSize(256)).build()).listProfiles.also { check(it.nextPageToken.isEmpty()) }
    private fun config(id: String) = read("custody_desired", ExecuteRequest.newBuilder().setGetRuntimeConfig(RuntimeConfigRequest.newBuilder().setProfileId(id).setObservationLimit(1).setMetricSampleLimit(1).setChangeHistoryLimit(1)).build()).getRuntimeConfig
    private fun grants(id: String) = read("custody_grants", ExecuteRequest.newBuilder().setReadEnhancementGrants(ReadEnhancementGrantsRequest.newBuilder().setProfileId(id)).build()).readEnhancementGrants
    private fun scope(id: String) = read("custody_scope", ExecuteRequest.newBuilder().setGetAppVpnScope(GetAppVpnScopeRequest.newBuilder().setProfileId(id)).build()).getAppVpnScope
    private fun lifecycle(id: String) = read("custody_profile_lifecycle", ExecuteRequest.newBuilder().setGetProfileLifecycle(GetProfileLifecycleRequest.newBuilder().setProfileId(id)).build()).getProfileLifecycle
    private fun preferences() = read("custody_preferences", ExecuteRequest.newBuilder().setLoadUiPreferences(LoadUiPreferencesRequest.getDefaultInstance()).build()).loadUiPreferences.preferences
    private fun status() = read("custody_status", ExecuteRequest.newBuilder().setGetTunnelStatus(TunnelStatusRequest.getDefaultInstance()).build()).getTunnelStatus
    private fun pending() = read("custody_pending", ExecuteRequest.newBuilder().setTargetOperationIntent(
        TargetOperationIntentRequest.newBuilder().setRead(true)).build()).targetOperationIntent.snapshot
    private fun desiredSHA(id: String): String {
        val c = config(id); val g = grants(id)
        val value = JSONObject().put("configuration_revision", c.configurationRevision)
            .put("policy", Shared.encoded(c.routingPolicy.toByteArray()))
            .put("rules", Shared.encoded(RuntimeConfigResponse.newBuilder().addAllRuleOverlays(c.ruleOverlaysList).build().toByteArray()))
            .put("scope", Shared.encoded(scope(id).scope.toByteArray()))
        value.put("grants", JSONArray(g.slotsList.sortedBy { it.record.recordId }.map { slot -> JSONObject()
            .put("record", Shared.encoded(slot.record.toByteArray())).put("desired", slot.desiredState) }))
        return Shared.sha256(value.toString().toByteArray(Charsets.UTF_8))
    }
    private fun originalsUnchanged(current: ListProfilesResponse) {
        check(preferences() == originalPreferences && shared.documents(context).toString() == expectedDocuments().toString())
        val old = report.getJSONObject("original_profiles")
        for (original in originals.profilesList) {
            val actual = current.profilesList.single { it.id == original.id }
            check(actual.toBuilder().clearActive().build() == original.toBuilder().clearActive().build())
            val c = config(original.id); val l = lifecycle(original.id); val expected = old.getJSONObject(original.id)
            check(c.configurationRevision == expected.getString("configuration_revision") && Shared.sha256(c.routingPolicy.toByteArray()) == expected.getString("policy_sha256") &&
                Shared.sha256(RuntimeConfigResponse.newBuilder().addAllRuleOverlays(c.ruleOverlaysList).build().toByteArray()) == expected.getString("rules_sha256") &&
                Shared.sha256(l.toBuilder().clearConfigurationRevision().clearRepairStateRevision().build().toByteArray()) == expected.getString("lifecycle_sha256") &&
                Shared.sha256(scope(original.id).scope.toByteArray()) == expected.getString("app_scope_sha256"))
            val oldGrants = expected.getJSONObject("grants"); val now = grants(original.id)
            check(now.slotsCount == oldGrants.length())
            now.slotsList.forEach { slot -> val saved = oldGrants.getJSONObject(slot.record.recordId)
                check(Shared.sha256(slot.record.toByteArray()) == saved.getString("record_sha256") &&
                    Shared.sha256(slot.toBuilder().clearSlotRevision().build().toByteArray()) == saved.getString("slot_sha256")) }
        }
    }
    private fun knownCatalog(): ListProfilesResponse {
        coreFence.requireKnown()
        val current = catalog(); originalsUnchanged(current)
        val id = fixture
        if (id == null) check(current.activeProfileId == originals.activeProfileId && current.profilesList.associateBy { it.id } == originals.profilesList.associateBy { it.id })
        else {
            check(current.activeProfileId == active && current.profilesList.single { it.id == id } == summary && desiredSHA(id) == desired) { "full acknowledged fixture changed; no fresh-summary adoption" }
            if (!recoveredProfilesChecked) {
                profiles.register(id, checkNotNull(summary).contentSha256, current.activeProfileId, current.profilesList)
                recoveredProfilesChecked = true
            }
            profiles.beforeDelete(id, current.activeProfileId, current.profilesList)
        }
        val stable = catalog(); check(stable == current) { "Core changed during original/acknowledged desired validation" }
        coreFence.acceptUnchangedRead(stable.stateVersion)
        return stable
    }
    fun acknowledgedFixture(id: String, created: Boolean) {
        coreFence.requireNoPending(); val first = catalog(); coreFence.requireExactSnapshot(first.stateVersion)
        originalsUnchanged(first)
        check(first.profilesList.single { it.id == id }.sourceName == report.getString("fixture_source_name") &&
            first.profilesList.single { it.id == id }.contentSha256 == report.getString("fixture_content_sha256"))
        val d = desiredSHA(id); val expectedPolicy = config(id).routingPolicy.policySha256
        check(Regex("sha256:[0-9a-f]{64}").matches(expectedPolicy))
        val after = catalog(); check(first == after); coreFence.requireExactSnapshot(after.stateVersion)
        if (created) profiles.register(id, report.getString("fixture_content_sha256"), after.activeProfileId, after.profilesList)
        else profiles.changed(id, report.getString("fixture_content_sha256"), after.activeProfileId, after.profilesList)
        fixture = id; summary = after.profilesList.single { it.id == id }; active = after.activeProfileId; desired = d; policy = expectedPolicy
        coreFence.acknowledged(after.stateVersion); persist("exact_Core_fixture_snapshot_acknowledged")
    }
    fun start(id: String, smart: Boolean): HostCommandReceipt {
        knownCatalog(); val current = status()
        return session.start(id, current, pending()) { reviewed -> wire.startOwnedAtStatus(id, smart, reviewed, expectedRoutingPolicySHA256 = checkNotNull(policy)) { ref -> hostFence.beforeStart(ref); persist("original_Start_ref_before_dispatch") } }
            .also { hostFence.started(it); persist("original_Start_terminal") }
    }
    fun bindRunning(current: TunnelStatusResponse) {
        coreFence.requireKnown(); val repository = repository(); val applied = checkNotNull(repository.snapshotAuthority().host.artifactLifecycle.applied)
        val live = checkNotNull(AndroidVpnProcessController.dataPlaneEvidenceBundle()?.resources?.declaredOwner)
        session.bindRunning(current, applied, live)
        val observed = topology() as? AndroidPlatformNativeRuntimeTopologyObservation.ExactOwner ?: error("actual full Native owner is unknown")
        check(observed.owner == applied && observed.fence.state.observedOwner == applied)
        frozenRunning = current; frozenNative = observed.fence.state; persist("original_complete_running_Native_owner_frozen")
    }
    private fun repository() = checkNotNull(AndroidNetpilotPlatformStateProcessRuntime.acquiredOrNull()).repository
    private fun topology() = checkNotNull(AndroidNetpilotPlatformStateProcessRuntime.acquiredOrNull()?.nativeRuntimeTopology).observe()
    private fun requireStopped(current: TunnelStatusResponse, expected: TunnelSessionExpectation) {
        check(current.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED && current.lifecycle.session == expected &&
            current.runtime.hasHostRuntimeActive() && !current.runtime.hostRuntimeActive && current.runtime.hasIngressActive() && !current.runtime.ingressActive &&
            current.runtime.hasControlEndpointActive() && !current.runtime.controlEndpointActive && pending() == expectedPending())
        val observed = topology() as? AndroidPlatformNativeRuntimeTopologyObservation.ExactNoOwner ?: error("Native absence unknown; no Delete")
        check(observed.fence.state.stable && observed.fence.state.activeReceiptKey == null && observed.fence.state.observedOwner == null)
        check(AndroidVpnProcessController.activeService == null && AndroidVpnProcessController.dataPlaneEvidenceBundle()?.resources == null &&
            AndroidVpnProcessController.nativeRuntimeResourceEvidence() == null)
        val worker = AndroidNetpilotTunnelNativeWorker.state(); val publicWorker = AndroidScopedPublicResponseProbe().workerStatus()
        check(!worker.operationActive && worker.acceptedOperationCount.toLong() == 0L && !worker.restartRequired && !publicWorker.busy && (!publicWorker.started || publicWorker.terminated == true))
    }
    private fun quiesce() {
        coreFence.requireKnown(); knownCatalog()
        if (recovered != null) {
            if (hostFence.originalStartRef == null) { requireStopped(status(), baseline.lifecycle.session); stopped = status(); return }
            hostFence.requireClosed()
            val successor = OwnedStopAuthorityProof.confirm(checkNotNull(frozenRunning), checkNotNull(frozenNative?.observedOwner), checkNotNull(hostFence.stopTerminal), repository().snapshotAuthority())
            val current = status(); requireStopped(current, TunnelSessionExpectation.newBuilder().setSession(successor).build()); stopped = current; return
        }
        if (!session.startAttempted) { val current = status(); requireStopped(current, baseline.lifecycle.session); stopped = current; return }
        val expected = session.owned(status()); val applied = session.appliedOwner
        val live = topology() as? AndroidPlatformNativeRuntimeTopologyObservation.ExactOwner ?: error("original Native owner no longer known")
        check(live.fence.state == frozenNative && live.owner == applied && repository().snapshotAuthority().host.artifactLifecycle.applied == applied &&
            AndroidVpnProcessController.dataPlaneEvidenceBundle()?.resources?.declaredOwner == applied) { "later cursor/artifact/Native generation is never adopted" }
        requireClosedOrdinaryPause() // Fresh exact post-UI slot/disk proof, never a later empty revision.
        val terminal = session.stopOnce(expected) { _, reviewed -> wire.stopOwnedAtStatus(reviewed) { ref -> hostFence.beforeStop(ref); persist("original_Stop_ref_before_dispatch") } }
        hostFence.stopped(terminal); persist("original_Stop_terminal")
        val successor = OwnedStopAuthorityProof.confirm(expected, applied, terminal, repository().snapshotAuthority())
        val until = minOf(wire.absoluteDeadline, SystemClock.elapsedRealtime() + 120_000L)
        do {
            checkDeadline(); check(OwnedStopAuthorityProof.confirm(expected, applied, terminal, repository().snapshotAuthority()) == successor)
            val current = status(); check(current.lifecycle.session.hasSession() && current.lifecycle.session.session == successor)
            val settled = runCatching { requireStopped(current, TunnelSessionExpectation.newBuilder().setSession(successor).build()) }.isSuccess
            if (settled) { stopped = session.stoppedFromProof(current, successor, terminal); persist("original_Stop_successor_and_resources_proven"); return }
            SystemClock.sleep(100)
        } while (SystemClock.elapsedRealtime() < until)
        error("original Stop resources not settled within original cleanup budget")
    }
    fun cleanup() {
        requireClosedOrdinaryPause() // Before even the original owned Stop; never fresh-adopt an incomplete UI chain.
        coreFence.requireKnown(); quiesce()
        val id = fixture
        if (id != null) {
            knownCatalog()
            val originalSlots = grants(id).slotsList.filter { it.desiredState != "revoked" }
            for (old in originalSlots) {
                knownCatalog(); requireStopped(status(), stopped.lifecycle.session)
                val read = grants(id); val current = read.slotsList.single { it.record.recordId == old.record.recordId }
                check(current.record == old.record && current.desiredState == old.desiredState)
                wire.mutate("cleanup_own_revoke", ExecuteRequest.newBuilder().setRevokeEnhancementGrant(RevokeEnhancementGrantRequest.newBuilder()
                    .setProfileId(id).setRecordId(current.record.recordId).setExpectedRecordRevision(current.record.revision)
                    .setExpectedRecordSha256(current.record.identitySha256).setExpectedSlotRevision(current.slotRevision).setExpectedCollectionRevision(read.collectionRevision)).build(), Operation.OPERATION_REVOKE_ENHANCEMENT_GRANT)
                acknowledgedFixture(id, created = false)
            }
            val current = knownCatalog(); requireStopped(status(), stopped.lifecycle.session)
            val owner = profiles.beforeDelete(id, current.activeProfileId, current.profilesList)
            wire.mutate("cleanup_own_delete", ExecuteRequest.newBuilder().setDeleteProfile(DeleteProfileRequest.newBuilder().setProfileId(id)
                .setOwner(ProfileCatalogMutationOwner.newBuilder().setCatalogStateVersion(current.stateVersion).setCatalogActiveProfileId(current.activeProfileId).setSummary(owner))).build(), Operation.OPERATION_DELETE_PROFILE)
            val after = catalog(); coreFence.requireExactSnapshot(after.stateVersion); profiles.deleted(id, after.activeProfileId, after.profilesList)
            fixture = null; summary = null; desired = null; active = null; policy = null; coreFence.acknowledged(after.stateVersion); persist("exact_owned_Delete_acknowledged")
        }
        val after = knownCatalog(); profiles.complete(after.activeProfileId, after.profilesList)
        requireStopped(status(), stopped.lifecycle.session); originalsUnchanged(after)
        report.put("cleanup", "passed"); persist("original_data_and_natural_active_fallback_preserved")
    }
    private fun persist(stage: String) {
        val value = JSONObject().put("schema", "netpilot.scoped-download-owned-custody.v1")
            .put("original_catalog", Shared.encoded(originals.toByteArray())).put("baseline_status", Shared.encoded(baseline.toByteArray()))
            .put("empty_pending", Shared.encoded(emptyPending.toByteArray())).put("original_preferences", Shared.encoded(originalPreferences.toByteArray()))
            .put("known_core_version", Shared.encoded(coreFence.acknowledgedVersion.toByteArray()))
            .put("pending_core_ref", coreFence.unresolvedMutation?.let { Shared.encoded(it.toByteArray()) } ?: JSONObject.NULL)
            .put("core_ack_pending", coreFence.awaitingExactAcknowledgement)
            .put("core_terminals", JSONArray(coreFence.terminalReceipts.map { Shared.encoded(it.toByteArray()) }))
            .put("fixture_id", fixture ?: "").put("fixture_summary", summary?.let { Shared.encoded(it.toByteArray()) } ?: "")
            .put("fixture_active", active ?: "").put("fixture_desired_sha256", desired ?: "").put("fixture_policy_sha256", policy ?: "")
            .put("start_ref", hostFence.originalStartRef?.let { Shared.encoded(it.toByteArray()) } ?: "")
            .put("start_terminal", hostFence.startTerminal?.let { Shared.encoded(it.toByteArray()) } ?: "")
            .put("stop_ref", hostFence.originalStopRef?.let { Shared.encoded(it.toByteArray()) } ?: "")
            .put("stop_terminal", hostFence.stopTerminal?.let { Shared.encoded(it.toByteArray()) } ?: "")
            .put("running_status", frozenRunning?.let { Shared.encoded(it.toByteArray()) } ?: "")
            .put("native_state", frozenNative?.let(::nativeJSON) ?: JSONObject.NULL).put("stage", stage)
        report.put("owned_download_custody", value); Shared.checkpoint(file, report, stage)
    }
    companion object {
        fun fresh(context: Context, file: File, report: JSONObject, originals: ListProfilesResponse,
            host: ProductionControlV1ConnectedTestClient, preferences: UiPreferences): ScopedDownloadOwnedFixtureCustody =
            ScopedDownloadOwnedFixtureCustody(context, file, report, originals, host.tunnelStatus(), host.readTargetIntentSnapshot(), preferences)
        fun recover(context: Context, file: File, report: JSONObject): ScopedDownloadOwnedFixtureCustody {
            val saved = report.getJSONObject("owned_download_custody")
            check(saved.getString("schema") == "netpilot.scoped-download-owned-custody.v1" && saved.isNull("pending_core_ref") && !saved.getBoolean("core_ack_pending"))
            check(saved.getString("start_ref").isEmpty() || listOf("start_terminal", "stop_ref", "stop_terminal", "running_status").all { saved.getString(it).isNotEmpty() }) { "unknown original Start/Stop; query only, no later owner adoption" }
            return ScopedDownloadOwnedFixtureCustody(context, file, report, ListProfilesResponse.parseFrom(bytes(saved.getString("original_catalog"))),
                TunnelStatusResponse.parseFrom(bytes(saved.getString("baseline_status"))), TargetOperationIntentSnapshot.parseFrom(bytes(saved.getString("empty_pending"))),
                UiPreferences.parseFrom(bytes(saved.getString("original_preferences"))), saved)
        }
        fun queryOriginalOnly(core: CoreControlV1ConnectedTestClient, wire: AndroidScopedPublicLearningInstrumentedTest.Wire, report: JSONObject) {
            val seen = linkedMapOf<String, MutationRef>(); val rows = report.getJSONArray("exchanges")
            for (i in 0 until rows.length()) { val request = RequestEnvelope.parseFrom(bytes(rows.getJSONObject(i).getString("request_base64")))
                if (!request.hasMutationRef()) continue
                seen[request.mutationRef.logicalId]?.let { check(it == request.mutationRef) }; seen[request.mutationRef.logicalId] = request.mutationRef }
            if (report.has("ordinary_pause_original_ref")) {
                val ref = MutationRef.parseFrom(bytes(report.getString("ordinary_pause_original_ref")))
                check(ref.operation == Operation.OPERATION_SET_RUNTIME_TARGET_TRANSFER_PAUSED)
                seen[ref.logicalId]?.let { check(it == ref) }; seen[ref.logicalId] = ref
            }
            val results = JSONArray()
            for (ref in seen.values) {
                val left = minOf(10_000L, wire.absoluteDeadline - SystemClock.elapsedRealtime()); if (left <= 0 || Thread.currentThread().isInterrupted) break
                if (ref.operation in setOf(Operation.OPERATION_START_TUNNEL, Operation.OPERATION_STOP_TUNNEL)) {
                    val response = wire.read("unknown_original_Host_ref_only", ExecuteRequest.newBuilder().setQueryHostCommand(QueryHostCommandRequest.newBuilder().setRef(ref)).build())
                    results.put(JSONObject().put("ref", Shared.encoded(ref.toByteArray())).put("query", Shared.encoded(response.toByteArray())))
                } else {
                    val command = ExecuteRequest.newBuilder().setQueryMutation(QueryMutationRequest.newBuilder().setRef(ref)).build()
                    val request = core.readEnvelope(command).toBuilder().setDeadlineUnixMs(System.currentTimeMillis() + left).build()
                    results.put(JSONObject().put("ref", Shared.encoded(ref.toByteArray())).put("query", Shared.encoded(core.execute(request).toByteArray())))
                }
            }
            report.put("unknown_original_reference_queries", results).put("unknown_query_does_not_authorize_cleanup", true)
        }
        private fun bytes(value: String) = Base64.decode(value, Base64.NO_WRAP)
        private fun version(value: String) = StateVersion.parseFrom(bytes(value))
        private fun nativeJSON(state: AndroidPlatformNativeRuntimeDurableState): JSONObject {
            val row = AndroidPlatformNativeRuntimeSqlRowCodec.encodeState(state)
            return JSONObject().put("process_epoch", row.processEpoch).put("started", row.processStartedUnixMs)
                .put("service", row.serviceGeneration ?: JSONObject.NULL).put("lifecycle", row.lifecycle).put("revision", row.resourceRevision)
                .put("updated", row.updatedUnixMs).put("witness", row.externalWitnessID).put("detail", row.detail ?: JSONObject.NULL)
                .put("active", state.activeReceiptKey?.toString() ?: JSONObject.NULL)
                .put("owner_cursor", state.observedOwner?.let { owner -> JSONObject().put("token", owner.sessionCursor.ref.token)
                    .put("generation", owner.sessionCursor.ref.generation).put("revision", owner.sessionCursor.revision).put("updated", owner.sessionCursor.updatedUnixMs) } ?: JSONObject.NULL)
                .put("owner_artifact", state.observedOwner?.let { owner -> JSONObject().put("sha256", owner.artifact.sha256).put("size", owner.artifact.sizeBytes)
                    .put("lineage", owner.artifact.sourceStateVersion.lineage).put("generation", owner.artifact.sourceStateVersion.generation).put("smart", owner.artifact.smartRouting) } ?: JSONObject.NULL)
        }
        private fun nativeState(value: JSONObject): AndroidPlatformNativeRuntimeDurableState {
            check(value.isNull("active")); val cursor = value.getJSONObject("owner_cursor"); val artifact = value.getJSONObject("owner_artifact")
            val owner = AndroidTunnelArtifactOwner(AndroidTunnelSessionCursor(AndroidTunnelSessionRef(cursor.getString("token"), cursor.getLong("generation")), cursor.getLong("revision"), cursor.getLong("updated")),
                AndroidTunnelArtifactDescriptor(AndroidTunnelArtifactContentIdentity(artifact.getString("sha256"), artifact.getLong("size")),
                    AndroidTunnelArtifactProvenance(AndroidCoreStateVersion(artifact.getString("lineage"), artifact.getLong("generation")), artifact.getBoolean("smart"))))
            return AndroidPlatformNativeRuntimeDurableState(AndroidPlatformNativeRuntimeProcessEpoch(value.getString("process_epoch")), value.getLong("started"),
                if (value.isNull("service")) null else value.getLong("service"), AndroidPlatformNativeRuntimeDurableLifecycle.entries.single { it.wireValue == value.getString("lifecycle") },
                value.getLong("revision"), null, owner, value.getLong("updated"), value.getString("witness"), if (value.isNull("detail")) null else value.getString("detail"))
        }
    }
}
