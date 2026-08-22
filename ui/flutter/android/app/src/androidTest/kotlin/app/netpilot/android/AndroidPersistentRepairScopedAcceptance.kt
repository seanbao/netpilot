package app.netpilot.android

import android.os.SystemClock
import android.util.Base64
import androidx.test.platform.app.InstrumentationRegistry
import app.netpilot.contract.v1.*
import com.google.protobuf.MessageLite
import java.util.UUID
import org.json.JSONArray
import org.json.JSONObject

/** Explicit owned-fixture API acceptance. This is not Flutter draft/confirmation UX evidence. */
internal object AndroidPersistentRepairScopedAcceptance {
    fun run(
        host: ProductionControlV1ConnectedTestClient,
        core: CoreControlV1ConnectedTestClient,
        lab: AndroidTargetLabFixture,
        profile: String,
        configuration: String,
        report: JSONObject,
        persistentPermissions: RuntimeScopedPersistentPermissionIntent,
        absoluteDeadline: Long,
        publish: () -> Unit,
        captureFlow: (Int) -> JSONObject,
        unchanged: () -> Unit,
    ) {
        check(lab.source.optString("public_fault_kind") == "tls_identity") {
            "persistent minimal positive requires the explicit returned-connection TLS-failure fixture; TCP/body failures are separate"
        }
        val public = checkNotNull(lab.publicProbe)
        check(persistentPermissions.hasWithinOriginalGroup() && !persistentPermissions.withinOriginalGroup &&
            persistentPermissions.hasAllowSelectedOtherRoot() && persistentPermissions.allowSelectedOtherRoot &&
            persistentPermissions.hasDirectToProxy() && !persistentPermissions.directToProxy &&
            persistentPermissions.hasProxyToDirect() && persistentPermissions.proxyToDirect)
        val target = RuntimeTargetIdentity.newBuilder().setKind("domain").setValue(public.host)
            .setPort(443).setProtocol("tcp").setFamily("any").build()
        val contract = RuntimeTargetVerificationHTTPContract.newBuilder().setPath(public.path).setStatusCode(200)
            .setBodyLimit(lab.source.getJSONObject("public_probe").getInt("body_bytes"))
            .setBodySha256(lab.source.getJSONObject("public_probe").getString("body_sha256")).build()
        check(contract.bodyLimit in 1..65_536)
        val rows = JSONArray(); val requests = JSONArray()
        val result = JSONObject().put("scope", "real_scoped_persistent_TLS_failure_API_intent_install_future_HTTP_revoke; not_TCP_failure_body_fault_matrix_Flutter_draft_UX_or_full_P15")
            .put("passed", false).put("cleanup_complete", false).put("cleanup_passed", false).put("exchanges", rows).put("requests", requests)
        report.put("persistent_scoped_acceptance", result); publish()
        fun encoded(v: MessageLite) = Base64.encodeToString(v.toByteArray(), Base64.NO_WRAP)
        val retained = mutableMapOf<String, JSONObject>()
        fun retain(label: String, request: RequestEnvelope, response: ResponseEnvelope?) {
            val row = retained.getOrPut(request.requestId) {
                JSONObject().put("label", label).put("request_base64", encoded(request)).also { rows.put(it) }
            }
            check(row.getString("request_base64") == encoded(request))
            if (response != null) row.put("response_base64", encoded(response))
            publish()
        }
        fun budget(until: Long = absoluteDeadline) {
            check(SystemClock.elapsedRealtime() < until && !Thread.currentThread().isInterrupted) { "original persistent acceptance budget exhausted" }
        }
        fun envelope(execute: ExecuteRequest, until: Long = absoluteDeadline): RequestEnvelope {
            budget(until)
            return RequestEnvelope.newBuilder().setProtocolVersion(AndroidControlV1Dispatcher.PROTOCOL_VERSION)
                .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT).setRequestId("persistent-owned:${UUID.randomUUID()}")
                .setDeadlineUnixMs(System.currentTimeMillis() + minOf(10_000L, until - SystemClock.elapsedRealtime()).coerceAtLeast(1))
                .setExecute(execute).build()
        }
        fun exchange(label: String, request: RequestEnvelope, expectedError: ErrorCode? = null): ResponseEnvelope {
            retain(label, request, null)
            val response = if (request.execute.hasTargetOperationIntent()) host.targetIntentExchange(request)
                else host.persistentRepairExchange(request)
            retain(label, request, response)
            if (expectedError == null) check(!response.hasError()) { "$label rejected: ${response.error.code}" }
            else check(response.hasError() && response.error.code == expectedError) { "$label did not reject with $expectedError" }
            return response
        }
        fun read(until: Long = absoluteDeadline): ReadRuntimePersistentRepairsResponse {
            budget(until); unchanged()
            return exchange("persistent-read", envelope(ExecuteRequest.newBuilder().setReadRuntimePersistentRepairs(
                ReadRuntimePersistentRepairsRequest.newBuilder().setProfileId(profile)).build(), until))
                .execute.readRuntimePersistentRepairs.also {
                    check(it.complete && it.profileId == profile && it.configurationRevision == configuration)
                }
        }
        fun intent(action: TargetOperationIntentRequest, label: String, until: Long = absoluteDeadline): TargetOperationIntentSnapshot =
            exchange(label, envelope(ExecuteRequest.newBuilder().setTargetOperationIntent(action).build(), until))
                .execute.targetOperationIntent.snapshot
        fun intentRead(label: String, until: Long = absoluteDeadline) = intent(
            TargetOperationIntentRequest.newBuilder().setRead(true).build(), label, until)
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val grants = EnhancementGrantLifecycleConnectedTestClient(context)
        val scoped = AndroidScopedManualTargetAcceptance(profile, configuration, lab.proxyName, host,
            TypedRuntimeTestClient(context), grants, AndroidManualTargetVerificationInstrumentedTest.ManualHostWire(context),
            ::retain, unchanged)
        fun queryOriginal(original: RequestEnvelope, label: String, until: Long): QueryMutationResponse {
            do {
                budget(until)
                val value = exchange(label, envelope(ExecuteRequest.newBuilder().setQueryMutation(
                    QueryMutationRequest.newBuilder().setRef(original.mutationRef)).build(), until)).execute.queryMutation
                check(value.receipt.ref == original.mutationRef)
                if (value.receipt.state == MutationState.MUTATION_STATE_COMMITTED ||
                    value.receipt.state == MutationState.MUTATION_STATE_REJECTED_TERMINAL) return value
                check(value.receipt.state in setOf(MutationState.MUTATION_STATE_NOT_FOUND, MutationState.MUTATION_STATE_RESERVED,
                    MutationState.MUTATION_STATE_RUNNING, MutationState.MUTATION_STATE_UNKNOWN)) { "original mutation outcome cannot establish ownership" }
                SystemClock.sleep(100)
            } while (SystemClock.elapsedRealtime() < until)
            error("original persistent mutation unresolved; retain its intent and do not replay")
        }
        fun closeOwnedIntent(saved: TargetOperationIntentSnapshot, original: RequestEnvelope, until: Long) {
            val terminal = queryOriginal(original, "intent-original-query", until)
            check(terminal.receipt.state in setOf(MutationState.MUTATION_STATE_COMMITTED, MutationState.MUTATION_STATE_REJECTED_TERMINAL))
            val current = intentRead("intent-before-close", until)
            check(current == saved) { "pending intent owner changed; do not touch it" }
            val deleted = intent(TargetOperationIntentRequest.newBuilder().setDelete(DeleteTargetOperationIntent.newBuilder()
                .setExpectedRevision(saved.revision).setExpectedIntentId(saved.intent.intentId)
                .setExpectedIntentSha256(AndroidTargetOperationIntentStore.intentSHA256(saved.intent))).build(), "intent-exact-close", until)
            check(!deleted.hasIntent() && deleted.revision != saved.revision)
            check(intentRead("intent-empty-header-retained", until) == deleted)
            result.put("intent_terminal_exact_close", true).put("intent_empty_revision", deleted.revision); publish()
        }
        fun record(id: String, until: Long, predicate: (RuntimePersistentRepairRecord) -> Boolean): RuntimePersistentRepairRecord {
            do {
                val value = read(until).recordsList.single { it.recordId == id }
                check(value.hasScoped() && !value.hasReviewed() && value.recentUsesCount == 0)
                if (predicate(value)) return value
                budget(until); SystemClock.sleep(150)
            } while (SystemClock.elapsedRealtime() < until)
            error("owned persistent record did not reach its expected Native state")
        }
        fun business(label: String, expectedSuccess: Boolean, expectedAdapter: String): JSONObject {
            budget(); unchanged()
            val row = public.request(label, lab.timeoutMS, {}, onTransportConnected = { evidence ->
                val flow = captureFlow(evidence.getInt("application_local_port")); evidence.put("native_flow", flow)
                val metadata = flow.getJSONObject("metadata")
                check(metadata.getString("routeOriginalAdapter") == lab.proxyName &&
                    flow.getJSONArray("chains").getString(0) == expectedAdapter)
            })
            requests.put(row); publish()
            check(row.has("native_flow") && row.optString("failure_phase") != "native_flow_correlation")
            check(row.getBoolean("success") == expectedSuccess)
            if (expectedSuccess) check(row.getBoolean("tls_identity_verified") && row.getInt("http_status") == 200 &&
                row.getInt("complete_response_bytes") == contract.bodyLimit && row.getString("response_body_sha256") == contract.bodySha256)
            else check(row.getBoolean("application_tcp_connected") && row.optString("failure_phase") == "tls_identity" &&
                !row.optBoolean("tls_identity_verified") && row.getString("http_request_state") == "not_started")
            unchanged(); budget(); return row
        }
        fun sourceFlow(row: JSONObject, source: RuntimeTemporaryTargetScopedContext) {
            val metadata = row.getJSONObject("native_flow").getJSONObject("metadata")
            check(metadata.getLong("routeAuthorityEpoch") == source.publication.nativeEpoch &&
                metadata.getString("routeAuthorityRuleRevision") == source.publication.ruleRevision &&
                metadata.getString("routeAuthorityProxyRevision") == source.publication.proxyRevision &&
                metadata.getString("routeRuleSpace") == source.ruleSpace && source.hasActualRuleIndex() &&
                metadata.getBoolean("routeRuleIndexKnown") && metadata.optInt("routeRuleIndex", 0) == source.actualRuleIndex &&
                metadata.getString("routeRuleFingerprint") == source.ruleFingerprint)
        }
        var originalApply: RequestEnvelope? = null
        var originalRevoke: RequestEnvelope? = null
        var savedIntent: TargetOperationIntentSnapshot? = null
        var intendedIntent: TargetOperationIntent? = null
        var intentCreateAttempted = false
        var createEmptyRevision: String? = null
        var intentClosed = false
        var ownReview: RuntimeScopedPersistentRepairReview? = null
        var dispatched = false
        var failure: Throwable? = null
        var successfulFlow = false
        fun awaitNoGrants(until: Long) {
            budget(until); unchanged()
            val network = checkNotNull(AndroidRoutingNetworkContextAuthority.snapshot())
            val baseline = host.tunnelStatus()
            check(baseline.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING &&
                baseline.lifecycle.profileId == profile && baseline.runtime.monitor.hasRouteAuthoritySource())
            val source = baseline.runtime.monitor.routeAuthoritySource
            check(source.profileId == profile && source.ownerEpoch.matches(Regex("rm1:[0-9a-f]{32}:[1-9][0-9]*")) &&
                source.artifactSha256 == "sha256:${baseline.lifecycle.artifactApply.appliedArtifact.configSha256}" &&
                AndroidRoutingNetworkContextAuthority.snapshot() == network)
            result.put("grant_clear_network_base64", encoded(network.toProto()))
            val clearDeadline = minOf(until, SystemClock.elapsedRealtime() + 8_000)
            do {
                budget(clearDeadline); unchanged()
                val status = host.tunnelStatus()
                result.put("grant_clear_last_host_status_base64", encoded(status)); publish()
                val monitor = status.runtime.monitor
                check(status.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING && status.lifecycle.profileId == profile &&
                    status.lifecycle.session.session == baseline.lifecycle.session.session &&
                    status.lifecycle.artifactApply.appliedArtifact == baseline.lifecycle.artifactApply.appliedArtifact &&
                    status.runtime.hostRuntimeActive && status.runtime.ingressActive && status.runtime.controlEndpointActive &&
                    monitor.hasRouteAuthoritySource() && monitor.routeAuthoritySource == source &&
                    AndroidRoutingNetworkContextAuthority.snapshot() == network)
                if (monitor.hasScopedEnhancement()) {
                    val empty = monitor.scopedEnhancement
                    // A cleared collection has no installed source. Its still-live VPN
                    // owner and network are checked independently above, never invented.
                    if (empty.hasInstalled() && !empty.installed && empty.hasCurrent() && !empty.current &&
                        empty.hasTcpOnly() && empty.tcpOnly && empty.scopeCount == 0 && empty.ownerEpoch.isEmpty() &&
                        empty.loadedArtifactSha256.isEmpty() && empty.validUntilUnixMs == 0L && empty.networkContextId.isEmpty() &&
                        empty.androidNetworkGeneration == 0L && empty.networkGeneration == 0L && empty.dnsEpoch == 0L &&
                        empty.routeEpoch == 0L && empty.nativeEpoch == 0L && empty.ruleRevision.isEmpty() && empty.proxyRevision.isEmpty()) {
                        budget(clearDeadline); unchanged()
                        check(AndroidRoutingNetworkContextAuthority.snapshot() == network)
                        return
                    }
                }
                SystemClock.sleep(minOf(100L, (clearDeadline - SystemClock.elapsedRealtime()).coerceAtLeast(0L)))
            } while (SystemClock.elapsedRealtime() < clearDeadline)
            error("owned grants revoked but a complete canonical empty scoped collection was not observed")
        }
        fun revokeOwned(identity: RuntimePersistentRepairMutationResult, until: Long) {
            val current = read(until)
            val before = current.recordsList.single { it.recordId == identity.recordId }
            check(before.recordSha256 == identity.recordSha256 && before.hasScoped() && before.scoped.reviewed == ownReview)
            if (before.state != RuntimePersistentRepairState.RUNTIME_PERSISTENT_REPAIR_STATE_REVOKED && originalRevoke == null) {
                val command = ExecuteRequest.newBuilder().setRevokeRuntimePersistentRepair(RevokeRuntimePersistentRepairRequest.newBuilder()
                    .setProfileId(profile).setRecordId(before.recordId).setExpectedRecordRevision(before.recordRevision)
                    .setExpectedRecordSha256(before.recordSha256).setExpectedCollectionRevision(current.collectionRevision)).build()
                val request = core.mutationEnvelope(command, Operation.OPERATION_REVOKE_RUNTIME_PERSISTENT_REPAIR)
                originalRevoke = request
                retain("persistent-owned-revoke", request, null)
                runCatching { val response = host.persistentRepairExchange(request); retain("persistent-owned-revoke", request, response) }
            }
            originalRevoke?.let { request ->
                val outcome = queryOriginal(request, "persistent-revoke-original-query", until)
                check(outcome.receipt.state == MutationState.MUTATION_STATE_COMMITTED && outcome.hasPersistentRepair() &&
                    outcome.persistentRepair.recordId == before.recordId && outcome.persistentRepair.recordSha256 == before.recordSha256)
            }
            record(identity.recordId, until) { it.state == RuntimePersistentRepairState.RUNTIME_PERSISTENT_REPAIR_STATE_REVOKED &&
                it.executionStatus.state == "confirmed_inactive" && it.executionStatus.recordId == it.recordId &&
                it.executionStatus.recordRevision == it.recordRevision && it.executionStatus.recordSha256 == it.recordSha256 }
        }
        try {
            check(!intentRead("intent-preflight-empty").hasIntent()) { "unknown/user pending intent blocks this acceptance" }
            check(read().recordsCount == 0) { "persistent acceptance requires an owned empty profile collection" }
            var grantRead: RequestEnvelope? = null
            check(grants.readCaptured(ExecuteRequest.newBuilder().setReadEnhancementGrants(
                ReadEnhancementGrantsRequest.newBuilder().setProfileId(profile)).build(),
                { q -> grantRead = q; retain("grant-empty-preflight", q, null) },
                { a, _ -> retain("grant-empty-preflight", checkNotNull(grantRead), a) }).execute.readEnhancementGrants.slotsCount == 0) {
                "do not reuse or revoke another grant owner" }
            val initialGrant = scoped.confirmRuleGrant(target, "persistent-explicit-initial-grant", absoluteDeadline)
            result.put("initial_grant_record_id", initialGrant.record.recordId); publish()
            val sourceBusiness = business("persistent-original-source-TLS-failure", false, lab.proxyName)
            val prepared = scoped.prepare(target, "persistent-current-source", absoluteDeadline,
                minimumObservedAtUnixMs = sourceBusiness.getLong("started_unix_ms") - 250)
            val observed = prepared.context.observation
            check(observed.dialOutcome == "returned_connection" && observed.attemptReference.isNotBlank() &&
                observed.startedAtUnixMs in sourceBusiness.getLong("started_unix_ms")-250..sourceBusiness.getLong("ended_unix_ms")+250 &&
                observed.settledAtUnixMs in observed.startedAtUnixMs..sourceBusiness.getLong("ended_unix_ms")+1000 &&
                // The rule-match observation can precede the adapter dial. Both
                // must independently join this one necessary business request.
                prepared.context.originalObservedAtUnixMs in sourceBusiness.getLong("started_unix_ms")-250..sourceBusiness.getLong("ended_unix_ms")+1000 &&
                prepared.context.originalObservedAtUnixMs <= observed.settledAtUnixMs)
            sourceFlow(sourceBusiness, prepared.context)
            result.put("source_original_attempt_reference", observed.attemptReference)
                .put("source_native_flow_id", sourceBusiness.getJSONObject("native_flow").getString("id"))
                .put("source_join", "one_required_request_window_target_publication_rule; flow_ID_is_not_attempt_reference"); publish()
            val selected = prepared.context.candidatesList.single { it.direction == "direct" && it.rootName == "DIRECT" }
            val comparison = scoped.compare(prepared, selected, contract, "persistent-explicit-comparison", absoluteDeadline)
            val originalResult = comparison.receipt.resultsList.single { it.path == prepared.context.originalCandidateReference }
            val selectedResult = comparison.receipt.resultsList.single { it.path == selected.candidateReference }
            check(originalResult.contextValid && originalResult.layersCount == 2 && originalResult.layersList[0].name == "adapter" &&
                originalResult.layersList[0].outcome == "returned_connection" && originalResult.layersList[1].name == "tls" &&
                originalResult.layersList[1].outcome == "failed" && !originalResult.bodyComplete &&
                selectedResult.contextValid && selectedResult.bodyComplete && selectedResult.httpStatus == 200 &&
                selectedResult.bodyBytes == contract.bodyLimit && selectedResult.bodySha256 == contract.bodySha256 &&
                selectedResult.layersCount == 3 && selectedResult.layersList.map { it.outcome } == listOf("returned_connection", "verified", "verified"))
            val before = read(); check(before.recordsCount == 0)
            val preview = exchange("persistent-independent-preview", envelope(ExecuteRequest.newBuilder().setPreviewRuntimePersistentRepair(
                PreviewRuntimePersistentRepairRequest.newBuilder().setProfileId(profile).setExpectedConfigurationRevision(configuration)
                    .setExpectedCollectionRevision(before.collectionRevision).setScoped(prepared.reference)
                    .setComparisonReference(comparison.begin.ticket.verificationId).setSelectedCandidateReference(selected.candidateReference)
                    .setPersistentPermissions(persistentPermissions)).build())).execute.previewRuntimePersistentRepair
            check(preview.hasScoped() && !preview.hasReviewed() && preview.potentialPriorityChangesCount == 0 && !preview.scoped.scopeExpanded &&
                preview.scoped.evidence.comparisonReference == comparison.begin.ticket.verificationId &&
                preview.scoped.evidence.selectedCandidateReference == selected.candidateReference && preview.scoped.newConnectionsOnly &&
                preview.scoped.businessCompletion == "unconfirmed" && preview.scoped.permissions.allowSelectedOtherRoot && preview.scoped.permissions.proxyToDirect)
            ownReview = preview.scoped
            val command = ExecuteRequest.newBuilder().setApplyRuntimePersistentRepair(ApplyRuntimePersistentRepairRequest.newBuilder()
                .setProfileId(profile).setPreviewId(preview.previewId).setPreviewSha256(preview.previewSha256)
                .setExpectedCollectionRevision(preview.collectionRevision).setAcknowledgeExpandedScope(false)
                .setAcknowledgePriority(false).setAcknowledgePersistent(true)).build()
            val apply = core.mutationEnvelope(command, Operation.OPERATION_APPLY_RUNTIME_PERSISTENT_REPAIR); originalApply = apply
            val pending = TargetOperationIntent.newBuilder().setIntentId("toi1_${UUID.randomUUID().toString().replace("-", "")}")
                .setCreatedUnixMs(System.currentTimeMillis()).setProfileDisplayName("Owned scoped persistent API acceptance")
                .setPersistentRepairApply(PendingPersistentRepairApplyIntent.newBuilder().setCommand(command.applyRuntimePersistentRepair)
                    .setMutationRef(apply.mutationRef).setScoped(preview.scoped)).build()
            intendedIntent = pending
            val empty = intentRead("intent-before-owned-create"); check(!empty.hasIntent()); createEmptyRevision = empty.revision
            intentCreateAttempted = true
            val saved = intent(TargetOperationIntentRequest.newBuilder().setCreate(CreateTargetOperationIntent.newBuilder()
                .setExpectedRevision(empty.revision).setIntent(pending)).build(), "intent-owned-create")
            check(saved.hasIntent() && saved.intent == pending && saved.revision != empty.revision); savedIntent = saved
            retain("persistent-original-apply", apply, null); dispatched = true
            runCatching { val response = host.persistentRepairExchange(apply); retain("persistent-original-apply", apply, response) }
                .exceptionOrNull()?.let { result.put("apply_transport_uncertain_exception_class", it.javaClass.simpleName); publish() }
            val recoveredHost = ProductionControlV1ConnectedTestClient(context)
            val recoverRead = envelope(ExecuteRequest.newBuilder().setTargetOperationIntent(TargetOperationIntentRequest.newBuilder().setRead(true)).build())
            retain("intent-new-client-recovery", recoverRead, null)
            val reloaded = recoveredHost.targetIntentExchange(recoverRead); retain("intent-new-client-recovery", recoverRead, reloaded)
            check(!reloaded.hasError() && reloaded.execute.targetOperationIntent.snapshot == saved)
            check(reloaded.execute.targetOperationIntent.snapshot.intent.persistentRepairApply.mutationRef == apply.mutationRef)
            val outcome = queryOriginal(apply, "persistent-original-apply-query-only", absoluteDeadline)
            check(outcome.receipt.state == MutationState.MUTATION_STATE_COMMITTED && outcome.hasPersistentRepair() && outcome.committedProfileId == profile)
            val owned = outcome.persistentRepair
            val active = record(owned.recordId, absoluteDeadline) { it.state == RuntimePersistentRepairState.RUNTIME_PERSISTENT_REPAIR_STATE_ENABLED &&
                it.scoped.reviewed == preview.scoped && it.recordSha256 == owned.recordSha256 && it.executionStatus.state == "confirmed_active" &&
                it.executionStatus.recordId == it.recordId && it.executionStatus.recordRevision == it.recordRevision &&
                it.executionStatus.recordSha256 == it.recordSha256 && it.executionStatus.ownerEpoch.isNotEmpty() }
            result.put("installed_record_protobuf_base64", encoded(active)); publish()
            closeOwnedIntent(saved, apply, absoluteDeadline); savedIntent = null; intentClosed = true
            scoped.revokeOwnedGrants("persistent-initial-grant-withdrawal", absoluteDeadline)
            awaitNoGrants(absoluteDeadline)
            result.put("initial_grant_revoked_before_future_request", true); publish()
            val future = business("persistent-independent-future-complete-http", true, "DIRECT")
            val used = record(active.recordId, absoluteDeadline) { value -> value.scopedRecentUsesList.any { use ->
                use.recordId == active.recordId && use.savedRecordRevision == active.savedRecordRevision && use.recordSha256 == active.recordSha256 &&
                    use.activationRevision == value.recordRevision && use.collectionEpoch == value.executionStatus.collectionEpoch &&
                    use.rule == preview.scoped.rule && use.target == target && use.destinationIp == public.address && !use.destinationIsFakeIp &&
                    use.adapterChainList.lastOrNull() == "DIRECT" && use.outcome == "stream_complete" && use.uploadBytes > 0 &&
                    use.downloadBytes >= contract.bodyLimit.toLong() && use.startedAtUnixMs in future.getLong("started_unix_ms")-250..future.getLong("ended_unix_ms")+250 &&
                    use.endedAtUnixMs in use.startedAtUnixMs..future.getLong("ended_unix_ms")+1000 } }
            result.put("future_use_record_protobuf_base64", encoded(used)); publish()
            val current = read()
            for ((label, revision, collection) in listOf(Triple("stale-collection", used.recordRevision, before.collectionRevision),
                Triple("wrong-record-revision", used.recordRevision + 1, current.collectionRevision))) {
                val rejected = core.mutationEnvelope(ExecuteRequest.newBuilder().setRevokeRuntimePersistentRepair(RevokeRuntimePersistentRepairRequest.newBuilder()
                    .setProfileId(profile).setRecordId(used.recordId).setExpectedRecordRevision(revision)
                    .setExpectedRecordSha256(used.recordSha256).setExpectedCollectionRevision(collection)).build(), Operation.OPERATION_REVOKE_RUNTIME_PERSISTENT_REPAIR)
                exchange(label, rejected, ErrorCode.ERROR_CODE_CONFLICT)
                check(read().recordsList.single { it.recordId == used.recordId }.let { it.recordRevision == used.recordRevision && it.state == used.state })
            }
            revokeOwned(owned, absoluteDeadline)
            val inactive = read().recordsList.single { it.recordId == used.recordId }
            val originalAfter = business("persistent-after-revoke-original-path", false, lab.proxyName)
            sourceFlow(originalAfter, prepared.context)
            check(inactive.executionStatus.observedAtUnixMs <= originalAfter.getLong("started_unix_ms"))
            check(read().recordsList.single { it.recordId == used.recordId }.scopedRecentUsesList.none {
                it.startedAtUnixMs >= originalAfter.getLong("started_unix_ms") })
            successfulFlow = true
            result.put("passed", true).put("API_persistent_intent_recovery_only", true).put("Flutter_draft_UX_proved", false)
                .put("checkpoint", "independent_persistent_install_HTTP_CAS_conflicts_and_revoke_passed"); publish()
        } catch (caught: Throwable) { failure = caught; throw caught }
        finally {
            val cleanupDeadline = SystemClock.elapsedRealtime() + 30_000
            try {
                if (intentCreateAttempted && savedIntent == null && !intentClosed) {
                    val observed = intentRead("cleanup-intent-creation-outcome", cleanupDeadline)
                    if (observed.hasIntent()) {
                        check(observed.intent == intendedIntent) { "user/unknown intent now owns the slot; do not touch it" }
                        savedIntent = observed
                    } else check(observed.revision == createEmptyRevision) { "intent CAS outcome changed; preserve its header" }
                }
                originalApply?.let { original ->
                    if (dispatched) {
                        val terminal = queryOriginal(original, "cleanup-original-apply-query-only", cleanupDeadline)
                        if (terminal.receipt.state == MutationState.MUTATION_STATE_COMMITTED) {
                            check(terminal.hasPersistentRepair() && terminal.committedProfileId == profile)
                            revokeOwned(terminal.persistentRepair, cleanupDeadline)
                        }
                        savedIntent?.let { closeOwnedIntent(it, original, cleanupDeadline); savedIntent = null; intentClosed = true }
                    } else check(savedIntent == null) { "owned intent has no terminal journal outcome; preserve it" }
                }
                scoped.revokeOwnedGrants("persistent-owned-grant-finally", cleanupDeadline)
                awaitNoGrants(cleanupDeadline)
                check(!scoped.hasUnsettledDiagnostics) { "original diagnostic ticket is unresolved; preserve the owned fixture" }
                result.put("cleanup_complete", true).put("cleanup_passed", true).put("business_flow_complete", successfulFlow); publish()
            } catch (cleanup: Throwable) {
                result.put("cleanup_complete", false).put("cleanup_passed", false).put("cleanup_exception_class", cleanup.javaClass.simpleName); publish()
                if (failure == null) throw cleanup else failure.addSuppressed(cleanup)
            }
        }
    }
}
