package app.netpilot.android

import android.os.SystemClock
import android.util.Base64
import androidx.test.platform.app.InstrumentationRegistry
import app.netpilot.contract.v1.*
import com.google.protobuf.MessageLite
import io.nekohasekai.mihomo.Mihomo
import java.io.File
import java.util.UUID
import org.json.JSONArray
import org.json.JSONObject

/** Opt-in real VPN follow-up to a calibrated public target run. No synthetic observations. */
internal object AndroidTemporaryTargetRouteAcceptance {
    fun run(
        host: ProductionControlV1ConnectedTestClient,
        core: CoreControlV1ConnectedTestClient,
        lab: AndroidTargetLabFixture,
        profile: String,
        configuration: String,
        report: JSONObject,
        verifiedComparison: Boolean = false,
        layeredComparison: Boolean = false,
        physicalUI: Boolean = false,
        persistentUI: Boolean = false,
        evidence: PreservedTargetRepairEvidence? = null,
        publish: () -> Unit,
        captureFlow: (Int) -> JSONObject,
        unchanged: () -> Unit,
    ) {
        val public = checkNotNull(lab.publicProbe)
        val uiDriverMode = lab.source.optString("physical_ui_driver", "external")
        check(uiDriverMode in setOf("external", "framework"))
        val frameworkUI = physicalUI && uiDriverMode == "framework"
        check(!persistentUI || frameworkUI && layeredComparison && verifiedComparison) { "durable UI requires its real framework actor and completed layered comparison" }
        check(uiDriverMode != "framework" || physicalUI && layeredComparison && verifiedComparison)
        val interruptedBody = lab.source.optString("public_fault_kind") == "partial_body_stall_then_close"
        check(lab.source.optString("public_fault_kind") in setOf("", "partial_body_stall_then_close") ||
            frameworkUI && lab.source.optString("public_fault_kind") == "tls_identity")
        check(!frameworkUI || !interruptedBody) { "framework positive is the explicit original TLS-failure journey" }
        check(!interruptedBody || layeredComparison)
        val target = RuntimeTargetIdentity.newBuilder().setKind("domain").setValue(public.host)
            .setPort(443).setProtocol("tcp").setFamily("any").build()
        val exchanges = JSONArray()
        val requests = JSONArray()
        val nativeStatuses = JSONArray()
        val result = JSONObject().put("scope", if (persistentUI) "ordinary_Flutter_persistent_repair_pending_actual_UI_result; not_API_only_or_full_P12"
            else "real_system_VPN_public_TLS_HTTP_temporary_route; not_Flutter_UI_or_full_download_matrix")
            .put("passed", false).put("exchanges", exchanges).put("requests", requests).put("native_statuses", nativeStatuses)
        report.put(if (persistentUI) "persistent_flutter_ui" else "temporary_target_route", result); publish()
        check(!layeredComparison || verifiedComparison)
        check(!physicalUI || layeredComparison)
        if (layeredComparison) result.put("scope", "real_system_VPN_original_TCP_then_TLS_failure_and_explicit_fixed_address_repair; not_download_or_expiry_matrix")
        if (interruptedBody) result.put("scope", "real_system_VPN_TLS_HTTP_partial_public_body_interruption_and_explicit_repair; no_origin_server_receipts_or_large_download_matrix")
        fun encoded(value: MessageLite) = Base64.encodeToString(value.toByteArray(), Base64.NO_WRAP)
        val uiIntents = JSONArray()
        val uiContext = InstrumentationRegistry.getInstrumentation().targetContext
        val uiIntentStore = if (physicalUI) AndroidTargetOperationIntentStore(File(uiContext.noBackupFilesDir, "netpilot-target-intent/intent.pb")) else null
        var lastUIIntent = ""
        var observedUIVerification: RuntimeTargetVerificationBegin? = null
        var observedUIReceipt: VerifyRuntimeTargetResponse? = null
        var ownedUIRecord: RuntimeTemporaryTargetRouteRecord? = null
        var observedPersistentApply: PendingPersistentRepairApplyIntent? = null
        var observedPersistentRevoke: PendingPersistentRepairRevokeIntent? = null
        var ownedPersistentRecord: RuntimePersistentRepairRecord? = null
        var persistentSetupCleanupAttempted = false
        var persistentSetupCleanupComplete = false
        var frameworkDriver: AndroidScopedRepairFlutterUiDriver? = null
        data class OwnedApply(val request: RequestEnvelope, val preview: PreviewRuntimeTemporaryTargetRouteResponse,
                              var committed: RuntimeTemporaryTargetRouteMutationResult? = null)
        data class OwnedRevoke(val request: RequestEnvelope, val before: RuntimeTemporaryTargetRouteRecord,
                               var committed: RuntimeTemporaryTargetRouteMutationResult? = null)
        val ownedApplies = mutableListOf<OwnedApply>()
        val ownedRevokes = mutableMapOf<String, OwnedRevoke>()
        fun captureUIIntent(): TargetOperationIntentResponse? {
            val snapshot = uiIntentStore?.execute(TargetOperationIntentRequest.newBuilder().setRead(true).build()) ?: return null
            val bytes = encoded(snapshot)
            if (bytes != lastUIIntent) {
                lastUIIntent = bytes
                uiIntents.put(JSONObject().put("observed_at_unix_ms", System.currentTimeMillis())
                    .put("ui_intent_response_protobuf_base64", bytes))
                result.put("ui_read_only_intent_snapshots", uiIntents); publish()
            }
            if (snapshot.snapshot.hasIntent()) evidence?.observeTypedIntent(snapshot.snapshot.intent)
            if (snapshot.snapshot.hasIntent() && snapshot.snapshot.intent.hasVerification()) {
                val command = snapshot.snapshot.intent.verification
                check(observedUIVerification == null || observedUIVerification == command)
                check(command.scopedCaptureReference.isNotEmpty() && command.scopedSelectedCandidateReference.isNotEmpty() &&
                    command.candidateTagsCount == 0 && !command.useRulePaths && command.fixedDestinationIp.isEmpty() &&
                    command.ticket.routeSnapshotSha256.isEmpty() && command.ticket.routeSnapshotGeneration == 0L)
                observedUIVerification = command
            }
            if (persistentUI && snapshot.snapshot.hasIntent()) {
                val actual = snapshot.snapshot.intent
                when {
                    actual.hasPersistentRepairApply() -> {
                        val apply = actual.persistentRepairApply
                        check(apply.command.profileId == profile && apply.hasScoped() && !apply.hasReviewed() &&
                            apply.mutationRef.operation == Operation.OPERATION_APPLY_RUNTIME_PERSISTENT_REPAIR &&
                            (observedPersistentApply == null || observedPersistentApply == apply)) { "retain the original Flutter persistent Apply; never substitute another command" }
                        observedPersistentApply = apply
                        result.put("ui_original_persistent_apply_protobuf_base64", encoded(apply))
                    }
                    actual.hasPersistentRepairRevoke() -> {
                        val revoke = actual.persistentRepairRevoke
                        val owned = checkNotNull(ownedPersistentRecord) { "Flutter revoke appeared before the original installed record was identified" }
                        check(revoke.command.profileId == profile && revoke.command.recordId == owned.recordId &&
                            revoke.command.expectedRecordSha256 == owned.recordSha256 && revoke.command.expectedRecordRevision == owned.recordRevision &&
                            revoke.hasScoped() && !revoke.hasReviewed() &&
                            revoke.scoped == owned.scoped.reviewed && revoke.mutationRef.operation == Operation.OPERATION_REVOKE_RUNTIME_PERSISTENT_REPAIR &&
                            (observedPersistentRevoke == null || observedPersistentRevoke == revoke)) { "retain the exact original Flutter persistent Revoke" }
                        observedPersistentRevoke = revoke
                        result.put("ui_original_persistent_revoke_protobuf_base64", encoded(revoke))
                    }
                    else -> check(actual.hasVerification()) { "unrelated UI intent blocks this independent persistent journey" }
                }
            }
            val command = observedUIVerification
            if (command != null && observedUIReceipt == null) {
                // Read only the exact job created by actual Flutter. This
                // cannot start verification, issue repair or refresh its lease.
                val query = VerifyRuntimeTargetRequest.newBuilder().setQuery(command.ticket).build()
                val raw = Mihomo.targetVerificationStatusJSON(AndroidTargetVerificationCodec.ticketJSON(command.ticket))
                val receipt = AndroidTargetVerificationCodec.decode(query, raw)
                if (receipt.disposition in setOf("completed", "cancelled", "rejected") && !receipt.nativeCallsPending) {
                    check(receipt.disposition == "completed" && receipt.ticket == command.ticket && receipt.target == target &&
                        receipt.fixedDestinationIp == public.address)
                    observedUIReceipt = receipt
                    result.put("ui_scoped_verification_request_protobuf_base64", encoded(query))
                        .put("ui_scoped_verification_response_protobuf_base64", encoded(receipt))
                        .put("ui_native_comparison_json_raw", raw)
                        .put("comparison_reference", command.ticket.verificationId)
                    publish()
                    frameworkDriver?.markComparisonObserved()
                }
                if (lab.source.optBoolean("rule_shadow_check", false) && receipt.hasRuleExplanation() && receipt.ruleExplanation.status == "available") {
                    val explanation = receipt.ruleExplanation
                    check(receipt.target == target && receipt.fixedDestinationIp == public.address &&
                        explanation.matchedIndex == 0 && explanation.originalPath == lab.proxyName &&
                        explanation.laterCount > 0 && explanation.laterList.first().index == 1 &&
                        explanation.laterList.first().path == "DIRECT" && explanation.laterList.first().predicateResult == "matches")
                    result.put("ui_rule_verification_request_protobuf_base64", encoded(query))
                        .put("ui_rule_verification_response_protobuf_base64", encoded(receipt))
                        .put("ui_rule_native_receipt_json_raw", raw)
                    publish()
                }
            }
            return snapshot
        }
        fun envelope(execute: ExecuteRequest): RequestEnvelope = RequestEnvelope.newBuilder().setProtocolVersion(1)
            .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT).setRequestId("temporary-acceptance:${UUID.randomUUID()}")
            .setDeadlineUnixMs(System.currentTimeMillis() + 10_000).setExecute(execute).build()
        fun exchange(label: String, request: RequestEnvelope, error: ErrorCode? = null, enforceCurrent: Boolean = true): ResponseEnvelope {
            if (enforceCurrent) unchanged()
            val row = JSONObject().put("label", label).put("request_base64", encoded(request))
            exchanges.put(row); publish() // retain the exact command before possible uncertain execution.
            val response = host.temporaryTargetRouteExchange(request)
            row.put("response_base64", encoded(response)); publish()
            if (error == null) check(!response.hasError()) { "$label rejected: ${response.error}" }
            else check(response.hasError() && response.error.code == error) { "$label expected $error: $response" }
            if (enforceCurrent) unchanged()
            return response
        }
        fun read(record: String? = null): ReadRuntimeTemporaryTargetRouteResponse {
            captureUIIntent()
            val selector = ReadRuntimeTemporaryTargetRouteRequest.newBuilder().apply {
                if (record == null) targetSlot = RuntimeTemporaryTargetSlotSelector.newBuilder().setProfileId(profile).setTarget(target).build()
                else setRecord(RuntimeTemporaryTargetRecordSelector.newBuilder().setProfileId(profile).setRecordId(record))
            }
            return exchange("read", envelope(ExecuteRequest.newBuilder().setReadRuntimeTemporaryTargetRoute(selector).build()))
                .execute.readRuntimeTemporaryTargetRoute.also { check(it.complete && it.profileId == profile && it.configurationRevision == configuration) }
        }
        val preparationExchanges = JSONArray()
        val retainedPreparationRequests = mutableMapOf<String, JSONObject>()
        result.put("scoped_preparation_exchanges", preparationExchanges)
        val scoped = AndroidScopedManualTargetAcceptance(profile, configuration, lab.proxyName, host,
            TypedRuntimeTestClient(uiContext), EnhancementGrantLifecycleConnectedTestClient(uiContext),
            AndroidManualTargetVerificationInstrumentedTest.ManualHostWire(uiContext),
            retain = { label, request, response ->
                val row = retainedPreparationRequests.getOrPut(request.requestId) {
                    JSONObject().put("label", label).put("request_base64", encoded(request)).also { preparationExchanges.put(it) }
                }
                check(row.getString("request_base64") == encoded(request))
                if (response != null) row.put("response_base64", encoded(response))
                publish()
            }, unchanged = unchanged)
        val httpContract = RuntimeTargetVerificationHTTPContract.newBuilder().setPath(public.path).setStatusCode(200)
            .setBodyLimit(lab.source.getJSONObject("public_probe").getInt("body_bytes"))
            .setBodySha256(lab.source.getJSONObject("public_probe").getString("body_sha256")).build()
        fun assertComparison(begin: RuntimeTargetVerificationBegin, receipt: VerifyRuntimeTargetResponse,
                             source: RuntimeTemporaryTargetScopedContext, samePreparationCapture: Boolean = true) {
            check(begin.target == target && begin.scopedCaptureReference.isNotEmpty() &&
                (!samePreparationCapture || begin.scopedCaptureReference == source.captureReference) &&
                begin.scopedSelectedCandidateReference.isNotEmpty() && begin.candidateTagsCount == 0 &&
                !begin.useRulePaths && begin.fixedDestinationIp.isEmpty() && begin.ticket.routeSnapshotSha256.isEmpty() &&
                begin.ticket.routeSnapshotGeneration == 0L && begin.httpContract == httpContract)
            check(receipt.disposition == "completed" && !receipt.nativeCallsPending && receipt.ticket == begin.ticket &&
                receipt.target == target && receipt.fixedDestinationIp == public.address)
            val original = receipt.resultsList.single { it.path == source.originalCandidateReference }
            val selected = receipt.resultsList.single { it.path == begin.scopedSelectedCandidateReference }
            check(selected.contextValid && selected.actualAdapter == "DIRECT" && selected.actualChainList.firstOrNull() == "DIRECT" &&
                selected.layersList.any { it.name == "tls" && it.outcome == "verified" } &&
                selected.certificateSha256.matches(Regex("[0-9a-f]{64}")) && selected.bodyComplete &&
                selected.layersList.any { it.name == "http" && it.outcome == "verified" } && selected.httpStatus == 200 &&
                selected.bodyBytes == httpContract.bodyLimit && selected.bodySha256 == httpContract.bodySha256 &&
                selected.httpContractId == AndroidTargetVerificationCodec.httpContractID(begin))
            val layers = original.layersList
            check(original.contextValid && layers.any { it.outcome == "failed" } && !original.bodyComplete)
            if (layeredComparison) {
                check(layers[0].name == "adapter" && layers[0].outcome == "returned_connection")
                if (interruptedBody) check(layers.size == 3 && layers[1].name == "tls" && layers[1].outcome == "verified" &&
                    layers[2].name == "http" && layers[2].outcome == "failed" && original.httpStatus == 200 &&
                    original.bodyBytes in 1 until httpContract.bodyLimit)
                else check(layers.size == 2 && layers[1].name == "tls" && layers[1].outcome == "failed")
            }
        }
        fun apply(candidateName: String, label: String): RuntimeTemporaryTargetRouteMutationResult {
            val deadline = SystemClock.elapsedRealtime() + 30_000
            val slot = read()
            val prepared = scoped.prepare(target, "$label-choices", deadline)
            val choices = prepared.preview
            check(choices.profileId == profile && choices.slotRevision == slot.slotRevision && choices.hasScoped() &&
                !choices.scoped.hasSelectedCandidate() && choices.previewId.isEmpty() && choices.candidatesCount == 0 &&
                !choices.hasSelectedPath() && !choices.hasAuthority() && !choices.hasMatchScope())
            val selected = prepared.context.candidatesList.single {
                if (candidateName == "DIRECT") it.direction == "direct" && it.rootName == "DIRECT"
                else it.candidateReference == prepared.context.originalCandidateReference && it.rootName == candidateName
            }
            val comparison = verifiedComparison && label == "direct"
            val comparisonReference = if (comparison) {
                val actual = scoped.compare(prepared, selected, httpContract, "$label-comparison",
                    minOf(deadline, SystemClock.elapsedRealtime() + 12_000))
                assertComparison(actual.begin, actual.receipt, prepared.context)
                result.put("comparison_joined_to_original_failure", prepared.context.observation.attemptReference)
                    .put("comparison_reference", actual.begin.ticket.verificationId)
                if (layeredComparison) result.put("comparison_joined_to_original_connection", prepared.context.observation.attemptReference)
                publish()
                actual.begin.ticket.verificationId
            } else ""
            val previewRequest = PreviewRuntimeTemporaryTargetRouteRequest.newBuilder().setProfileId(profile)
                .setExpectedConfigurationRevision(configuration).setScoped(prepared.reference).setExpectedSlotRevision(slot.slotRevision)
                .setSelectedCandidateReference(selected.candidateReference).setDurationSeconds(300)
                .setComparisonReference(comparisonReference).build()
            val preview = exchange("$label-preview", envelope(ExecuteRequest.newBuilder().setPreviewRuntimeTemporaryTargetRoute(previewRequest).build()))
                .execute.previewRuntimeTemporaryTargetRoute
            check(preview.durationSeconds == 300 && preview.appliesToNewConnections && preview.hasScoped() &&
                preview.scoped.selectedCandidate == selected && preview.scoped.observationReference == prepared.reference.observationReference &&
                preview.scoped.target == target && preview.scoped.grant.configurationRevision == configuration &&
                preview.previewValidUntilUnixMs > System.currentTimeMillis() && !preview.hasSelectedPath() &&
                !preview.hasAuthority() && !preview.hasMatchScope())
            if (comparison) {
                val address = preview.scoped.verifiedAddressesList.single()
                check(address.address == public.address && address.verificationIdentitySha256.matches(Regex("sha256:[0-9a-f]{64}")))
            } else check(preview.scoped.verifiedAddressesCount == 0)
            // The exact reviewed preview is confirmed once; a journal receipt is
            // only desired state until OP149 independently confirms its holder.
            val execute = ExecuteRequest.newBuilder().setApplyRuntimeTemporaryTargetRoute(ApplyRuntimeTemporaryTargetRouteRequest.newBuilder()
                .setProfileId(profile).setPreviewId(preview.previewId).setPreviewSha256(preview.previewSha256).setExpectedSlotRevision(preview.slotRevision)).build()
            val request = core.mutationEnvelope(execute, Operation.OPERATION_APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE)
            val owned = OwnedApply(request, preview)
            ownedApplies += owned // Retain ownership before the first potentially uncertain dispatch.
            val receipt = exchange("$label-apply", request).execute.applyRuntimeTemporaryTargetRoute
            check(receipt.mutation.state == MutationState.MUTATION_STATE_COMMITTED && receipt.mutation.ref == request.mutationRef)
            check(receipt.result.appliesToNewConnections && receipt.result.state == RuntimeTemporaryTargetRouteState.RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_ACTIVE)
            owned.committed = receipt.result
            // A deliberately retained identical intent checks journal idempotence;
            // this never replaces an uncertain execution with a new mutation.
            val duplicate = exchange("$label-explicit-duplicate", request.toBuilder().setRequestId("temporary-duplicate:${UUID.randomUUID()}")
                .setDeadlineUnixMs(System.currentTimeMillis() + 10_000).build()).execute.applyRuntimeTemporaryTargetRoute
            check(duplicate == receipt)
            return receipt.result
        }
        fun awaitRecord(id: String, description: String, predicate: (RuntimeTemporaryTargetRouteRecord) -> Boolean): RuntimeTemporaryTargetRouteRecord {
            val deadline = SystemClock.elapsedRealtime() + 30_000
            do {
                val record = read(id).recordsList.single { it.recordId == id }
                if (predicate(record)) return record
                SystemClock.sleep(300)
            } while (SystemClock.elapsedRealtime() < deadline)
            error("temporary record did not reach $description")
        }
        fun active(id: String): RuntimeTemporaryTargetRouteRecord {
            val record = awaitRecord(id, "independently confirmed installation") {
                it.state == RuntimeTemporaryTargetRouteState.RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_ACTIVE &&
                    it.executionStatus.state == RuntimeTemporaryTargetExecutionState.RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_ACTIVE
            }
            check(record.hasScoped() && !record.hasAuthority() && !record.hasSelectedPath() && !record.hasSourceObservation() &&
                record.scoped.recordId == id && record.scoped.profileId == profile && record.scoped.identitySha256 == record.recordSha256 &&
                record.scoped.revision == record.recordRevision && record.scoped.source.hasSelectedCandidate() &&
                record.expiresAtUnixMs - record.createdAtUnixMs == 300_000L)
            val execution = record.executionStatus
            check(execution.installationReference.isNotEmpty() && execution.recordId == id &&
                execution.recordRevision == record.scoped.revision && execution.recordIdentitySha256 == record.scoped.identitySha256 &&
                execution.ownerEpoch == record.scoped.source.publication.ownerEpoch && execution.snapshotSha256.isEmpty() &&
                execution.snapshotGeneration == 0L && execution.executionIdentitySha256.isEmpty())
            nativeStatuses.put(JSONObject().put("record_id", id).put("observed_at_unix_ms", System.currentTimeMillis())
                .put("scoped_execution_status_protobuf_base64", encoded(execution))); publish()
            return record
        }
        fun request(label: String, record: RuntimeTemporaryTargetRouteRecord? = null, success: Boolean = true, expectedAdapter: String = "DIRECT"): JSONObject {
            unchanged()
            val row = public.request(label, lab.timeoutMS, {}, onTransportConnected = { evidence ->
                val flow = captureFlow(evidence.getInt("application_local_port")); evidence.put("native_flow", flow)
                val metadata = flow.getJSONObject("metadata")
                check(metadata.getString("routeResolutionKind") == "concrete_rule" && metadata.getString("routeResolutionMode") == "rule" &&
                    metadata.getString("routeOriginalAdapter") == lab.proxyName && metadata.getString("routeRuleSpace") == "main" &&
                    metadata.getBoolean("routeRuleIndexKnown") && metadata.optInt("routeRuleIndex") == 0)
                if (record != null) {
                    val source = record.scoped.source
                    check(source.target == target && source.selectedCandidate.adapterChainList.firstOrNull() == expectedAdapter &&
                        metadata.getString("routeRuleFingerprint") == source.ruleFingerprint)
                    evidence.put("scoped_record_id", record.recordId).put("scoped_record_revision", record.scoped.revision)
                        .put("scoped_candidate_reference", source.selectedCandidate.candidateReference)
                }
                check(flow.getJSONArray("chains").getString(0) == expectedAdapter)
            })
            requests.put(row); publish()
            check(row.optString("failure_phase") != "native_flow_correlation" && row.has("native_flow")) {
                "$label native identity/candidate assertion failed; this is not an accepted business failure"
            }
            check(row.getBoolean("success") == success) { "$label unexpected business result: $row" }
            if (success) check(row.getBoolean("tls_identity_verified") && row.getInt("http_status") == 200 &&
                row.getInt("complete_response_bytes") == httpContract.bodyLimit && row.getString("response_body_sha256") == httpContract.bodySha256)
            unchanged()
            return row
        }
        fun use(id: String, row: JSONObject, adapter: String, outcome: String) = awaitRecord(id, "correlated real native use") { record ->
            check(record.hasScoped() && record.recentUsesCount == 0)
            record.scopedRecentUsesList.any { event -> event.schemaVersion == 1 && event.recordId == id &&
                event.recordRevision == record.scoped.revision && event.recordSha256 == record.scoped.identitySha256 &&
                event.candidateReference == record.scoped.source.selectedCandidate.candidateReference &&
                event.adapterChainList == record.scoped.source.selectedCandidate.adapterChainList && event.adapterChainList.firstOrNull() == adapter &&
                event.originalDestinationIp == public.address && event.destinationIp == public.address &&
                !event.destinationIsFakeIp && event.dialOutcome == outcome && event.uploadBytes > 0 &&
                (!row.getBoolean("success") || event.downloadBytes >= httpContract.bodyLimit.toLong()) &&
                event.startedAtUnixMs in row.getLong("started_unix_ms") - 250..row.getLong("ended_unix_ms") + 250 &&
                event.settledAtUnixMs in event.startedAtUnixMs..row.getLong("ended_unix_ms") + 1000 }
        }
        fun revoke(id: String) {
            val before = read(id).recordsList.single { it.recordId == id }
            val execute = ExecuteRequest.newBuilder().setRevokeRuntimeTemporaryTargetRoute(RevokeRuntimeTemporaryTargetRouteRequest.newBuilder()
                .setProfileId(profile).setRecordId(id).setExpectedRecordRevision(before.recordRevision)
                .setExpectedRecordSha256(before.recordSha256).setExpectedSlotRevision(before.slotRevision)).build()
            val request = core.mutationEnvelope(execute, Operation.OPERATION_REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE)
            check(id !in ownedRevokes) { "never replace an original owned revoke with another mutation" }
            val owned = OwnedRevoke(request, before)
            ownedRevokes[id] = owned
            val receipt = exchange("revoke", request).execute.revokeRuntimeTemporaryTargetRoute
            check(receipt.mutation.state == MutationState.MUTATION_STATE_COMMITTED && receipt.mutation.ref == request.mutationRef &&
                receipt.result.recordId == id && receipt.result.state == RuntimeTemporaryTargetRouteState.RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_REVOKED)
            owned.committed = receipt.result
            awaitRecord(id, "revoked and confirmed inactive") { it.state == RuntimeTemporaryTargetRouteState.RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_REVOKED &&
                it.executionStatus.state == RuntimeTemporaryTargetExecutionState.RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_INACTIVE }
        }
        fun assertOriginalFailure(row: JSONObject) {
            check(!row.getBoolean("success") && row.getBoolean("application_tcp_connected"))
            if (interruptedBody) {
                check(row.getString("failure_phase") == "complete_http_body" && row.getBoolean("tls_identity_verified") &&
                    row.getString("http_request_state") == "sent" && row.getInt("observed_http_status") == 200 &&
                    row.getInt("observed_body_bytes") in 1 until lab.source.getJSONObject("public_probe").getInt("body_bytes") &&
                    row.getDouble("elapsed_ms") - row.getDouble("last_body_progress_elapsed_ms") >= 2500)
            } else check(row.getString("failure_phase") == "tls_identity" && !row.optBoolean("tls_identity_verified") &&
                row.getString("http_request_state") == "not_started")
        }
        fun originalFailure(label: String = if (interruptedBody) "original-partial-body-interrupted" else "original-tls-failure"): JSONObject {
            val row = request(label, success = false, expectedAdapter = lab.proxyName)
            assertOriginalFailure(row)
            return row
        }
        fun automaticAfterRevoke(id: String) {
            val removed = awaitRecord(id, "revoked and confirmed inactive before automatic request") {
                it.state == RuntimeTemporaryTargetRouteState.RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_REVOKED &&
                    it.executionStatus.state == RuntimeTemporaryTargetExecutionState.RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_INACTIVE
            }
            unchanged()
            val row = public.request("automatic-after-revoke", lab.timeoutMS, {}, onTransportConnected = { evidence ->
                evidence.put("native_flow", captureFlow(evidence.getInt("application_local_port")))
            })
            requests.put(row); publish()
            check(removed.executionStatus.observedAtUnixMs <= row.getLong("started_unix_ms"))
            val flow = row.getJSONObject("native_flow")
            val metadata = flow.getJSONObject("metadata")
            val source = removed.scoped.source
            check(metadata.getString("routeRuleFingerprint") == source.ruleFingerprint &&
                metadata.getString("routeOriginalAdapter") == lab.proxyName && metadata.getString("routeMatchedAdapter") == lab.proxyName &&
                metadata.getString("routeAuthorityRuleRevision") == source.publication.ruleRevision &&
                metadata.getString("routeAuthorityProxyRevision") == source.publication.proxyRevision)
            check(metadata.getString("routeResolutionKind") == "concrete_rule" && metadata.getString("routeResolutionMode") == "rule" &&
                metadata.getString("routeRuleSpace") == "main" && metadata.getBoolean("routeRuleIndexKnown") && metadata.optInt("routeRuleIndex") == 0)
            val winner = flow.getJSONArray("chains").getString(0)
            // Removing a temporary choice resumes ordinary selection. Its
            // selected path depends on current evidence; revocation must not
            // force the original broken proxy or clear ordinary learning.
            when (winner) {
                "DIRECT" -> check(row.getBoolean("success") && row.getBoolean("tls_identity_verified") && row.getInt("http_status") == 200 &&
                    row.getInt("complete_response_bytes") == lab.source.getJSONObject("public_probe").getInt("body_bytes") &&
                    row.getString("response_body_sha256") == lab.source.getJSONObject("public_probe").getString("body_sha256"))
                lab.proxyName -> assertOriginalFailure(row)
                else -> error("automatic request used a path outside the controlled allowed candidates")
            }
            val after = read(id).recordsList.single { it.recordId == id }
            check(after.state == removed.state && after.recordRevision == removed.recordRevision &&
                after.executionStatus.state == RuntimeTemporaryTargetExecutionState.RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_INACTIVE &&
                after.scopedRecentUsesList.none { it.startedAtUnixMs >= row.getLong("started_unix_ms") - 250 })
            result.put("revoke_resumed_ordinary_routing", true).put("automatic_after_revoke_winner", winner); publish()
            unchanged()
        }
        fun exclusiveAdapterFailure(record: RuntimeTemporaryTargetRouteRecord) {
            unchanged()
            val source = record.scoped.source
            check(source.selectedCandidate.candidateReference == source.originalCandidateReference &&
                source.selectedCandidate.direction == "proxy" && source.selectedCandidate.rootName == lab.proxyName &&
                source.candidatesList == listOf(source.selectedCandidate))
            val rawBegin = Mihomo.beginRouteSelectionDiagnosticCaptureJSON(source.publication.ownerEpoch, source.publication.artifactSha256)
            check(rawBegin.toByteArray().size <= 64 * 1024)
            val begin = JSONObject(rawBegin)
            val token = begin.getString("capture_token")
            check(token.matches(Regex("rsdc1:[0-9a-f]{32}")))
            result.put("exclusive_failure_selection_begin_json_raw", rawBegin); publish()
            var primary: Throwable? = null
            var row: JSONObject? = null
            try {
                // No live connection is invented for a rejected adapter dial.
                // The existing observer independently captures the exact native
                // selection and dial return, including the lack of a fallback.
                val actual = public.request("exclusive-proxy-no-hidden-fallback", lab.timeoutMS, {})
                row = actual
                requests.put(actual); publish()
                check(!actual.getBoolean("success") && actual.getBoolean("application_tcp_connected") &&
                    !actual.optBoolean("tls_identity_verified") && actual.getString("http_request_state") == "not_started" &&
                    actual.getString("failure_phase") == "tls_identity")
                unchanged()
            } catch (caught: Throwable) { primary = caught; throw caught }
            finally {
                try {
                    val rawEnd = Mihomo.endRouteSelectionDiagnosticCaptureJSON(token)
                    check(rawEnd.toByteArray().size <= 64 * 1024)
                    result.put("exclusive_failure_selection_end_json_raw", rawEnd); publish()
                    val end = JSONObject(rawEnd)
                    check(end.getString("capture_token") == token && end.getBoolean("closed") &&
                        end.getString("owner_epoch") == source.publication.ownerEpoch &&
                        end.getString("artifact_sha256") == source.publication.artifactSha256 &&
                        end.getString("close_reason") == "ended" && end.getBoolean("observer_released") && end.getBoolean("timer_released") &&
                        end.getLong("callbacks_in_flight") == 0L && end.getLong("dropped_count") == 0L && end.getLong("filtered_count") == 0L)
                    // Raw lexical equality retains uint64 Native epochs above
                    // Long.MAX_VALUE; JSONObject's numeric coercion cannot prove it.
                    val epoch = Regex(""""native_epoch"\s*:\s*([0-9]+)""")
                    val expectedEpoch = java.lang.Long.toUnsignedString(source.publication.nativeEpoch)
                    for (raw in listOf(rawBegin, rawEnd)) {
                        val epochs = epoch.findAll(raw).map { it.groupValues[1] }.toList()
                        check(epochs.isNotEmpty() && epochs.all { it == expectedEpoch })
                    }
                    val actual = checkNotNull(row)
                    val sourceAtBegin = begin.getJSONObject("begin_source")
                    check(sourceAtBegin.getString("rule_revision") == source.publication.ruleRevision &&
                        sourceAtBegin.getString("proxy_revision") == source.publication.proxyRevision)
                    val events = end.getJSONArray("rows")
                    val correlated = (0 until events.length()).map(events::getJSONObject).filter { event ->
                        event.getInt("source_port") == actual.getInt("application_local_port") && event.getInt("destination_port") == 443 &&
                            event.getString("network") == "tcp" && event.getString("rule_fingerprint") == source.ruleFingerprint &&
                            event.getInt("rule_index") == source.actualRuleIndex && event.getBoolean("source_matches_begin") &&
                            event.getBoolean("owner_same_at_observation") &&
                            event.getJSONObject("source").getString("rule_revision") == sourceAtBegin.getString("rule_revision") &&
                            event.getJSONObject("source").getString("proxy_revision") == sourceAtBegin.getString("proxy_revision") &&
                            event.getLong("started_unix_ns") / 1_000_000 in actual.getLong("started_unix_ms") - 250..actual.getLong("ended_unix_ms") + 250 &&
                            event.getLong("finished_unix_ns") >= event.getLong("started_unix_ns")
                    }
                    val selection = correlated.single { it.getString("event_kind") == "selection_return" }
                    check(selection.getString("reason") == "scoped_single_primary_selected" && selection.getBoolean("selector_scoped") &&
                        selection.getString("plan_reason") == "confirmed_temporary_scoped_native_branch" &&
                        selection.getBoolean("metadata_scoped") && !selection.getBoolean("original_retained") &&
                        selection.getString("apply_stage") == "scoped_apply_applied")
                    val attempts = correlated.filter { it.getString("event_kind") == "scoped_attempt_return" }
                    val whole = correlated.single { it.getString("event_kind") == "scoped_whole_dial_return" }
                    check(attempts.size == 1 && whole.getInt("attempt_count") == 1 &&
                        attempts.all { it.getBoolean("candidate_direction_known") && !it.getBoolean("candidate_direct") &&
                            it.getBoolean("adapter_invoked_known") && it.getBoolean("adapter_invoked") &&
                            it.getBoolean("guard_current_known") && it.getBoolean("guard_current") && it.getBoolean("adapter_error_known") })
                    val attempt = attempts.single()
                    val candidateSHA = attempt.getString("candidate_sha256")
                    check(candidateSHA.matches(Regex("sha256:[0-9a-f]{64}")) &&
                        selection.getString("candidate_sha256") == candidateSHA && whole.getString("candidate_sha256") == candidateSHA &&
                        whole.getBoolean("candidate_direction_known") && !whole.getBoolean("candidate_direct"))
                    if (attempt.getBoolean("returned_connection")) {
                        use(record.recordId, actual, lab.proxyName, "returned_connection")
                        error("TLS failure has a genuine transport use but does not satisfy the separate adapter-dial failure control")
                    }
                    check(!whole.getBoolean("returned_connection") && attempt.getString("outcome_stage") == "actor_adapter_error" &&
                        attempt.getString("adapter_error_code") in setOf("proxy_connect_rejected", "connection_refused", "connection_reset", "end_of_stream", "network_unreachable", "other"))
                    val after = active(record.recordId)
                    check(after.scoped == record.scoped && after.executionStatus.installationReference == record.executionStatus.installationReference &&
                        after.scopedRecentUsesList.none { it.startedAtUnixMs >= actual.getLong("started_unix_ms") - 250 })
                    result.put("exclusive_failure_native_adapter_dial_proved", true)
                        .put("exclusive_failure_no_hidden_DIRECT", true).put("exclusive_failure_not_a_scoped_transport_use", true)
                    publish()
                } catch (cleanup: Throwable) {
                    val failed = primary
                    if (failed != null) failed.addSuppressed(cleanup) else throw cleanup
                }
            }
        }
        fun cleanupBudget(until: Long) {
            check(SystemClock.elapsedRealtime() < until && !Thread.currentThread().isInterrupted) { "original temporary cleanup budget exhausted" }
        }
        /** Existing ordinary rawOriginal predicate, applied to the one H1 request.
         * OP142 reads frozen pages; it never drains/ACKs Native or creates history.
         * Adapter return is not TLS success, a scoped use or an exact Native ACK.
         */
        fun awaitHistoryOrdinary(row: JSONObject, network: AndroidRoutingNetworkContext, until: Long) {
            val owner = report.getString("owner_epoch")
            val artifact = "sha256:" + report.getString("applied_artifact_sha256")
            val flow = row.getJSONObject("native_flow")
            val metadata = flow.getJSONObject("metadata")
            val chains = flow.getJSONArray("chains").let { values -> List(values.length()) { values.getString(it) } }
            val proof = JSONObject().put("outcome", "pending").put("request_id", row.getString("request_id"))
                .put("read_attempts", 0).put("snapshot_attempts", 0).put("maximum_wait_ms", 8_000)
                .put("absolute_deadline_elapsed_ms", until).put("read_only_OP142", true)
                .put("correlation", "single_serial_original_owner_rule_port_window_not_shared_application_or_scoped_attempt_ID")
                .put("new_business_requests", 0).put("ordinary_raw_persisted", false).put("ordinary_selected_summary_proven", false)
                .put("Native_ACK_proven", false).put("not_a_UI_pass", true)
            result.put("framework_history_ordinary_precondition", proof); publish()
            try {
                do {
                    cleanupBudget(until); unchanged()
                    check(AndroidRoutingNetworkContextAuthority.snapshot() == network) { "original H1 network changed; do not rebase history" }
                    val matches = mutableListOf<RuntimeTargetEvent>()
                    var token = ""; var first: ReadRuntimeTargetEvidenceResponse? = null
                    var offset = 0; var pages = 0; var ordinaryRows = 0; var returnedRows = 0
                    val tokens = mutableSetOf<String>()
                    val observationSubjects = mutableSetOf<String>()
                    proof.put("snapshot_attempts", proof.getInt("snapshot_attempts") + 1)
                    do {
                        cleanupBudget(until); unchanged()
                        check(AndroidRoutingNetworkContextAuthority.snapshot() == network) { "original H1 network changed during history read" }
                        val selector = ReadRuntimeTargetEvidenceRequest.newBuilder().apply {
                            if (token.isEmpty()) setFirstPage(RuntimeTargetEvidenceFirstPage.newBuilder()
                                .setProfileId(profile).setTarget(target).setPageSize(2).setNetworkContext(network.toProto()))
                            else setPageToken(token)
                        }.build()
                        val request = core.readEnvelope(ExecuteRequest.newBuilder().setReadRuntimeTargetEvidence(selector).build(),
                            "framework-history-ordinary").toBuilder().setDeadlineUnixMs(System.currentTimeMillis() +
                                minOf(5_000L, until - SystemClock.elapsedRealtime())).build()
                        cleanupBudget(until)
                        proof.put("read_attempts", proof.getInt("read_attempts") + 1)
                        val response = core.execute(request)
                        check(response.hasReadRuntimeTargetEvidence())
                        val page = response.readRuntimeTargetEvidence
                        check(page.profileId == profile && page.configurationRevision == configuration && page.hasSelectedTarget() &&
                            page.selectedTarget == target && page.offset == offset && page.itemsCount <= 2 && page.hasSourceStateVersion())
                        if (first == null) first = page else check(page.snapshotId == first.snapshotId &&
                            page.sourceStateVersion == first.sourceStateVersion && page.totalRetainedItems == first.totalRetainedItems)
                        for (item in page.itemsList) {
                            check(item.hasTarget() && item.target.target == target)
                            if (!item.observationOnly) continue
                            check(item.target.epoch == 0L && !item.target.hasRecentResult() && item.target.retainedEventCount > 0 &&
                                item.observationSourceSha256.matches(Regex("sha256:[0-9a-f]{64}"))) { "ordinary selected target summary is malformed" }
                            // This is the frozen target/events/clear-barrier CAS,
                            // not the identity of one event's original source.
                            observationSubjects += item.observationSourceSha256
                            if (!item.hasDetail() || !item.detail.hasRawEvent()) continue
                            val event = item.detail.rawEvent
                            if (!event.hasOrdinaryObservation()) continue
                            ordinaryRows++
                            if (event.dialOutcome == "returned_connection") returnedRows++
                            val source = event.ordinaryObservation.source
                            if (event.attemptId.isNotBlank() && event.ownerEpoch == owner && event.host == public.host &&
                                event.destinationPort == 443 && event.transport == "tcp" && event.originalAdapter == lab.proxyName &&
                                event.destinationIp == metadata.getString("destinationIP") && event.originalIp == metadata.getString("routeTargetOriginalIP") &&
                                event.ruleIndexKnown && event.ruleSpace == metadata.getString("routeRuleSpace") &&
                                event.ruleIndex == metadata.getInt("routeRuleIndex") && event.ruleFingerprint == metadata.getString("routeRuleFingerprint") &&
                                event.nativeEpoch == metadata.getLong("routeAuthorityEpoch") &&
                                event.ruleRevision == metadata.getString("routeAuthorityRuleRevision") &&
                                event.proxyRevision == metadata.getString("routeAuthorityProxyRevision") &&
                                event.actualAdapter == lab.proxyName && event.adapterChainList == chains &&
                                event.stage in setOf("completed", "settled") && event.dialOutcome == "returned_connection" &&
                                event.startedUnixNs / 1_000_000 in row.getLong("started_unix_ms") - 250..row.getLong("ended_unix_ms") + 250 &&
                                source.profileId == profile && source.profileContentSha256 == "sha256:" + report.getString("profile_yaml_sha256") &&
                                source.configurationRevision == configuration && source.identitySha256.matches(Regex("sha256:[0-9a-f]{64}")) &&
                                source.publication.ownerEpoch == owner && source.publication.artifactSha256 == artifact &&
                                source.publication.nativeEpoch == event.nativeEpoch && source.publication.ruleRevision == event.ruleRevision &&
                                source.publication.proxyRevision == event.proxyRevision && source.networkContext == network.toProto()) matches += event
                        }
                        offset += page.itemsCount; token = page.nextPageToken
                        check(++pages <= 32 && page.complete == token.isEmpty() && (token.isEmpty() || tokens.add(token))) {
                            "original H1 frozen history page budget invalid"
                        }
                        if (page.complete) check(offset == page.totalRetainedItems)
                    } while (token.isNotEmpty())
                    cleanupBudget(until); unchanged()
                    check(AndroidRoutingNetworkContextAuthority.snapshot() == network) { "original H1 network changed after history read" }
                    val baseline = checkNotNull(first)
                    val attempts = matches.map { it.attemptId }.distinct()
                    proof.put("selected_target_found", baseline.targetFound).put("last_complete_snapshot_items", offset)
                        .put("ordinary_rows_seen", ordinaryRows).put("returned_connection_rows_seen", returnedRows)
                        .put("matching_rows", matches.size).put("matching_attempts", attempts.size)
                        .put("last_complete_snapshot_generation", java.lang.Long.toUnsignedString(baseline.sourceStateVersion.generation))
                    check(attempts.size <= 1) { "original H1 ordinary history association is ambiguous" }
                    if (baseline.targetFound && attempts.size == 1) {
                        val sourceIdentities = matches.map { it.ordinaryObservation.source.identitySha256 }.distinct()
                        check(observationSubjects.size == 1 && sourceIdentities.size == 1) {
                            "original H1 ordinary target subject or original source association differs"
                        }
                        check(matches.all { it.serializedSize <= 6 * 1024 })
                        proof.put("outcome", "raw_ready").put("ordinary_raw_persisted", true).put("ordinary_selected_summary_proven", true)
                            .put("selected_target_observation_subject_sha256", observationSubjects.single())
                            .put("original_source_identity_sha256", sourceIdentities.single())
                            .put("matched_raw_events_protobuf_base64", JSONArray(matches.map { encoded(it) }))
                        publish(); return
                    }
                    publish()
                    val remaining = until - SystemClock.elapsedRealtime()
                    if (remaining > 0) SystemClock.sleep(minOf(100L, remaining))
                } while (SystemClock.elapsedRealtime() < until)
                proof.put("outcome", "not_ready_before_original_deadline")
                error("original H1 ordinary history was not persisted within its existing preparation budget; UI not started")
            } catch (historyFailure: Throwable) {
                if (Thread.currentThread().isInterrupted || historyFailure is VirtualMachineError || historyFailure is ThreadDeath) throw historyFailure
                if (proof.getString("outcome") == "pending") proof.put("outcome", "failed_before_UI")
                proof.put("failure_class", historyFailure.javaClass.simpleName).put("automatic_retry_on_unknown", false)
                publish(); throw IllegalStateException("original H1 ordinary precondition failed; UI not started", historyFailure)
            }
        }
        fun cleanupEnvelope(command: ExecuteRequest, until: Long): RequestEnvelope {
            cleanupBudget(until)
            return envelope(command).toBuilder().setDeadlineUnixMs(System.currentTimeMillis() +
                minOf(10_000L, until - SystemClock.elapsedRealtime())).build()
        }
        fun cleanupRead(until: Long, id: String? = null, emptyTarget: Boolean = false): ReadRuntimeTemporaryTargetRouteResponse {
            val selector = ReadRuntimeTemporaryTargetRouteRequest.newBuilder().apply {
                if (id != null) setRecord(RuntimeTemporaryTargetRecordSelector.newBuilder().setProfileId(profile).setRecordId(id))
                else if (emptyTarget) setTargetSlot(RuntimeTemporaryTargetSlotSelector.newBuilder().setProfileId(profile).setTarget(target))
                else profileId = profile
            }.build()
            val response = exchange("cleanup-original-routes-read", cleanupEnvelope(ExecuteRequest.newBuilder()
                .setReadRuntimeTemporaryTargetRoute(selector).build(), until), enforceCurrent = false).execute.readRuntimeTemporaryTargetRoute
            check(response.complete && response.profileId == profile && response.configurationRevision == configuration)
            cleanupBudget(until)
            return response
        }
        // Persistent observer has no Preview/Apply/Revoke/SetEnabled transport path.
        // It only reads OP150 and queries the exact mutation handle created by Flutter.
        fun persistentReadOnly(label: String, command: ExecuteRequest, until: Long, enforceCurrent: Boolean = true): ResponseEnvelope {
            check(command.hasReadRuntimePersistentRepairs() || command.hasQueryMutation() &&
                command.queryMutation.ref.operation in setOf(Operation.OPERATION_APPLY_RUNTIME_PERSISTENT_REPAIR,
                    Operation.OPERATION_REVOKE_RUNTIME_PERSISTENT_REPAIR))
            cleanupBudget(until)
            if (enforceCurrent) unchanged()
            val request = cleanupEnvelope(command, until)
            val row = JSONObject().put("label", label).put("request_base64", encoded(request))
            exchanges.put(row); publish()
            val response = host.persistentRepairExchange(request)
            row.put("response_base64", encoded(response)); publish()
            check(!response.hasError()) { "$label rejected: ${response.error}" }
            if (enforceCurrent) unchanged()
            cleanupBudget(until)
            return response
        }
        fun persistentRead(until: Long, pumpUI: Boolean = true, enforceCurrent: Boolean = true): ReadRuntimePersistentRepairsResponse {
            if (pumpUI) captureUIIntent()
            return persistentReadOnly("persistent-UI-read", ExecuteRequest.newBuilder().setReadRuntimePersistentRepairs(
                ReadRuntimePersistentRepairsRequest.newBuilder().setProfileId(profile)).build(), until, enforceCurrent)
                .execute.readRuntimePersistentRepairs.also { check(it.complete && it.profileId == profile && it.configurationRevision == configuration) }
        }
        val persistentTerminalQueries = mutableMapOf<MutationRef, QueryMutationResponse>()
        fun persistentOriginalQuery(ref: MutationRef, until: Long, enforceCurrent: Boolean = true): QueryMutationResponse {
            check(ref == observedPersistentApply?.mutationRef || ref == observedPersistentRevoke?.mutationRef)
            persistentTerminalQueries[ref]?.let { return it }
            val value = persistentReadOnly("persistent-UI-original-query-only", ExecuteRequest.newBuilder().setQueryMutation(
                QueryMutationRequest.newBuilder().setRef(ref)).build(), until, enforceCurrent).execute.queryMutation
            check(value.receipt.ref == ref)
            check(value.receipt.state in setOf(MutationState.MUTATION_STATE_NOT_FOUND, MutationState.MUTATION_STATE_RESERVED,
                MutationState.MUTATION_STATE_RUNNING, MutationState.MUTATION_STATE_UNKNOWN,
                MutationState.MUTATION_STATE_COMMITTED, MutationState.MUTATION_STATE_REJECTED_TERMINAL))
            if (value.receipt.state in setOf(MutationState.MUTATION_STATE_COMMITTED, MutationState.MUTATION_STATE_REJECTED_TERMINAL)) {
                persistentTerminalQueries[ref] = value
            }
            return value
        }
        fun persistentInactive(record: RuntimePersistentRepairRecord): Boolean =
            record.state == RuntimePersistentRepairState.RUNTIME_PERSISTENT_REPAIR_STATE_REVOKED &&
                record.hasScoped() && !record.hasReviewed() && record.executionStatus.state == "confirmed_inactive" &&
                record.executionStatus.recordId == record.recordId && record.executionStatus.recordRevision == record.recordRevision &&
                record.executionStatus.recordSha256 == record.recordSha256
        fun observePersistentInactive(until: Long) {
            val page = persistentRead(until, pumpUI = false, enforceCurrent = false)
            val originalApply = observedPersistentApply
            val owned = ownedPersistentRecord
            if (originalApply == null) {
                check(owned == null && observedPersistentRevoke == null && page.recordsCount == 0)
                return
            }
            val applied = persistentOriginalQuery(originalApply.mutationRef, until, enforceCurrent = false)
            if (applied.receipt.state == MutationState.MUTATION_STATE_REJECTED_TERMINAL) {
                check(owned == null && applied.hasTerminalError() && !applied.hasPersistentRepair() && page.recordsCount == 0)
                return
            }
            check(applied.receipt.state == MutationState.MUTATION_STATE_COMMITTED && applied.hasPersistentRepair() &&
                applied.committedProfileId == profile) { "original Flutter persistent Apply remains unresolved; retain the fixture" }
            val identity = applied.persistentRepair
            val record = page.recordsList.single()
            check(record.recordId == identity.recordId && record.recordSha256 == identity.recordSha256 &&
                record.hasScoped() && record.scoped.reviewed == originalApply.scoped &&
                (owned == null || record.scoped == owned.scoped))
            val revoke = checkNotNull(observedPersistentRevoke) { "persistent repair has not been revoked through Flutter; observer must not revoke it" }
            val revoked = persistentOriginalQuery(revoke.mutationRef, until, enforceCurrent = false)
            check(revoked.receipt.state == MutationState.MUTATION_STATE_COMMITTED && revoked.hasPersistentRepair() &&
                revoked.committedProfileId == profile && revoked.persistentRepair.recordId == record.recordId &&
                revoked.persistentRepair.recordSha256 == record.recordSha256 &&
                revoked.persistentRepair.recordRevision == record.recordRevision && persistentInactive(record)) {
                "original Flutter persistent Revoke is unknown or runtime inactivity is unconfirmed; retain the fixture"
            }
        }
        fun queryOriginal(request: RequestEnvelope, until: Long): QueryMutationResponse {
            check(request.hasMutationRef() && request.mutationRef.operation in setOf(
                Operation.OPERATION_APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE, Operation.OPERATION_REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE))
            do {
                val value = exchange("cleanup-original-route-mutation-query", cleanupEnvelope(ExecuteRequest.newBuilder().setQueryMutation(
                    QueryMutationRequest.newBuilder().setRef(request.mutationRef)).build(), until), enforceCurrent = false).execute.queryMutation
                check(value.hasReceipt() && value.receipt.ref == request.mutationRef)
                if (value.receipt.state in setOf(MutationState.MUTATION_STATE_COMMITTED, MutationState.MUTATION_STATE_REJECTED_TERMINAL)) return value
                check(value.receipt.state in setOf(MutationState.MUTATION_STATE_NOT_FOUND, MutationState.MUTATION_STATE_RESERVED,
                    MutationState.MUTATION_STATE_RUNNING, MutationState.MUTATION_STATE_UNKNOWN)) { "original route mutation cannot establish ownership" }
                cleanupBudget(until); SystemClock.sleep(minOf(150L, (until - SystemClock.elapsedRealtime()).coerceAtLeast(0L)))
            } while (SystemClock.elapsedRealtime() < until)
            error("original temporary route mutation remains unresolved; retain its source")
        }
        fun requireOwnedRecord(owned: OwnedApply, record: RuntimeTemporaryTargetRouteRecord) {
            val identity = checkNotNull(owned.committed)
            val original = owned.preview.scoped
            val savedSource = original.toBuilder().clearCandidates().addCandidates(original.selectedCandidate).build()
            check(identity.profileId == profile && record.recordId == identity.recordId && record.recordSha256 == identity.recordSha256 &&
                record.hasScoped() && record.scoped.profileId == profile && record.scoped.recordId == identity.recordId &&
                record.scoped.revision == identity.recordRevision && record.scoped.identitySha256 == identity.recordSha256 &&
                record.scoped.source == savedSource && record.expiresAtUnixMs == identity.expiresAtUnixMs &&
                record.scoped.expiresAtUnixMs == identity.expiresAtUnixMs && record.createdAtUnixMs + 300_000 == identity.expiresAtUnixMs)
        }
        fun independentlyInactive(record: RuntimeTemporaryTargetRouteRecord): Boolean {
            val status = record.executionStatus
            return record.hasScoped() && record.state in setOf(RuntimeTemporaryTargetRouteState.RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_REVOKED,
                RuntimeTemporaryTargetRouteState.RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_EXPIRED,
                RuntimeTemporaryTargetRouteState.RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_INVALIDATED) &&
                status.state == RuntimeTemporaryTargetExecutionState.RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_INACTIVE &&
                status.installationReference.isNotEmpty() && status.recordId == record.recordId && status.recordRevision == record.scoped.revision &&
                status.recordIdentitySha256 == record.scoped.identitySha256 && status.ownerEpoch == record.scoped.source.publication.ownerEpoch
        }
        fun cleanupOwnedRoutes(until: Long) {
            val committedIDs = mutableSetOf<String>()
            for (owned in ownedApplies) {
                val query = queryOriginal(owned.request, until)
                if (query.receipt.state == MutationState.MUTATION_STATE_REJECTED_TERMINAL) {
                    check(owned.committed == null && query.hasTerminalError() && !query.hasTemporaryTargetRoute())
                    continue // The exact journal proves no side effect; never retry Apply.
                }
                check(query.hasCommittedProfileId() && query.committedProfileId == profile && query.hasTemporaryTargetRoute())
                val identity = query.temporaryTargetRoute
                check(identity.profileId == profile && identity.recordId.isNotEmpty() && identity.recordRevision != 0L &&
                    identity.recordSha256.matches(Regex("sha256:[0-9a-f]{64}")) && identity.appliesToNewConnections &&
                    identity.state == RuntimeTemporaryTargetRouteState.RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_ACTIVE &&
                    (owned.committed == null || owned.committed == identity))
                owned.committed = identity
                check(committedIDs.add(identity.recordId))
                var record = cleanupRead(until, identity.recordId).recordsList.single { it.recordId == identity.recordId }
                requireOwnedRecord(owned, record)
                var revoke = ownedRevokes[identity.recordId]
                if (revoke == null && record.state == RuntimeTemporaryTargetRouteState.RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_ACTIVE) {
                    check(record.recordRevision == identity.recordRevision)
                    val command = ExecuteRequest.newBuilder().setRevokeRuntimeTemporaryTargetRoute(RevokeRuntimeTemporaryTargetRouteRequest.newBuilder()
                        .setProfileId(profile).setRecordId(record.recordId).setExpectedRecordRevision(record.recordRevision)
                        .setExpectedRecordSha256(record.recordSha256).setExpectedSlotRevision(record.slotRevision)).build()
                    cleanupBudget(until)
                    val request = core.mutationEnvelope(command, Operation.OPERATION_REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE).toBuilder()
                        .setDeadlineUnixMs(System.currentTimeMillis() + minOf(10_000L, until - SystemClock.elapsedRealtime())).build()
                    revoke = OwnedRevoke(request, record)
                    ownedRevokes[identity.recordId] = revoke // One new revoke for this exact owned ACTIVE record.
                    try { exchange("cleanup-owned-active-revoke", request, enforceCurrent = false) }
                    catch (uncertain: Throwable) {
                        result.put("owned_route_revoke_transport_uncertain_failure", uncertain.javaClass.simpleName); publish()
                    }
                }
                if (revoke != null) {
                    requireOwnedRecord(owned, revoke.before)
                    val queryRevoke = queryOriginal(revoke.request, until)
                    check(queryRevoke.receipt.state == MutationState.MUTATION_STATE_COMMITTED && queryRevoke.hasTemporaryTargetRoute() &&
                        queryRevoke.hasCommittedProfileId() && queryRevoke.committedProfileId == profile)
                    val removed = queryRevoke.temporaryTargetRoute
                    check(removed.profileId == profile && removed.recordId == identity.recordId && removed.recordSha256 == identity.recordSha256 &&
                        removed.state == RuntimeTemporaryTargetRouteState.RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_REVOKED &&
                        java.lang.Long.compareUnsigned(removed.recordRevision, revoke.before.recordRevision) > 0 &&
                        (revoke.committed == null || revoke.committed == removed))
                    revoke.committed = removed
                }
                while (true) {
                    record = cleanupRead(until, identity.recordId).recordsList.single { it.recordId == identity.recordId }
                    requireOwnedRecord(owned, record)
                    if (independentlyInactive(record)) break
                    cleanupBudget(until); SystemClock.sleep(minOf(150L, (until - SystemClock.elapsedRealtime()).coerceAtLeast(0L)))
                }
            }
            check(ownedRevokes.keys.all { it in committedIDs })
            val final = cleanupRead(until)
            final.recordsList.forEach { record ->
                val owned = ownedApplies.singleOrNull { it.committed?.recordId == record.recordId }
                check(owned != null) { "unowned temporary route blocks fixture cleanup" }
                requireOwnedRecord(owned, record)
                check(independentlyInactive(record))
            }
            check(final.recordsList.map { it.recordId }.toSet() == committedIDs)
        }
        fun observeUIRoutesInactive(until: Long) {
            val final = cleanupRead(until) // Public read only; never Query/Cancel/Apply/Revoke a Flutter operation.
            val owned = ownedUIRecord
            if (owned == null) {
                check(final.recordsCount == 0)
                val empty = cleanupRead(until, emptyTarget = true)
                check(empty.recordsCount == 0 && empty.hasEmptySlotExecutionStatus() &&
                    empty.emptySlotExecutionStatus.state == RuntimeTemporaryTargetExecutionState.RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_INACTIVE &&
                    empty.emptySlotExecutionStatus.installationReference.isNotEmpty()) { "UI route absence is not independently confirmed" }
            } else {
                check(final.recordsCount == 1)
                val record = final.recordsList.single()
                check(record.recordId == owned.recordId && record.recordSha256 == owned.recordSha256 && record.scoped == owned.scoped &&
                    independentlyInactive(record)) { "actual Flutter route remains ACTIVE, unknown or unconfirmed" }
            }
        }
        fun awaitNoSetupGrant(until: Long) {
            val end = minOf(until, SystemClock.elapsedRealtime() + 8_000)
            do {
                cleanupBudget(end); unchanged()
                val status = host.tunnelStatus()
                result.put("persistent_setup_grant_clear_last_status_protobuf_base64", encoded(status)); publish()
                if (status.runtime.monitor.hasScopedEnhancement()) {
                    val empty = status.runtime.monitor.scopedEnhancement
                    if (empty.hasInstalled() && !empty.installed && empty.hasCurrent() && !empty.current &&
                        empty.hasTcpOnly() && empty.tcpOnly && empty.scopeCount == 0 && empty.ownerEpoch.isEmpty() &&
                        empty.loadedArtifactSha256.isEmpty() && empty.validUntilUnixMs == 0L && empty.networkContextId.isEmpty() &&
                        empty.androidNetworkGeneration == 0L && empty.networkGeneration == 0L && empty.dnsEpoch == 0L &&
                        empty.routeEpoch == 0L && empty.nativeEpoch == 0L && empty.ruleRevision.isEmpty() && empty.proxyRevision.isEmpty()) {
                        cleanupBudget(end); unchanged(); return
                    }
                }
                SystemClock.sleep(minOf(100L, (end - SystemClock.elapsedRealtime()).coerceAtLeast(1)))
            } while (SystemClock.elapsedRealtime() < end)
            error("original setup grant revoke has not produced canonical empty Native scope; no future business is dispatched")
        }
        var failure: Throwable? = null
        try {
            val owner = scoped.confirmRuleGrant(target, "temporary-explicit-setup-grant", SystemClock.elapsedRealtime() + 30_000)
            result.put("setup_explicit_grant_not_UI_consent", true).put("setup_grant_record_id", owner.record.recordId)
                .put("setup_grant_record_sha256", owner.record.identitySha256)
            publish()
            if (layeredComparison && !frameworkUI) originalFailure()
            else if (!frameworkUI) {
                // A distinct new user intent needs one actual current ordinary
                // occurrence under this grant. Failure remains failure; it is not
                // relabelled as successful verification or reused after its TTL.
                val sourceRow = public.request("temporary-scoped-source", lab.timeoutMS, {})
                requests.put(sourceRow); publish()
                if (sourceRow.getBoolean("success")) check(sourceRow.getBoolean("tls_identity_verified") &&
                    sourceRow.getInt("complete_response_bytes") == httpContract.bodyLimit &&
                    sourceRow.getString("response_body_sha256") == httpContract.bodySha256)
            }
            if (physicalUI) {
                // Setup above is explicit test setup consent. This observer never
                // Begins, selects an applyable preview, applies, cancels or revokes
                // a UI operation, and never writes the UI intent store.
                check(captureUIIntent()?.snapshot?.hasIntent() == false)
                val uiDeadline = SystemClock.elapsedRealtime() + 420_000
                if (persistentUI) check(persistentRead(uiDeadline).recordsCount == 0) { "persistent UI requires its own empty profile collection" }
                var freshBusiness: JSONObject? = null
                val before = if (frameworkUI) {
                    // Two predetermined independent requests, not an automatic
                    // retry or a renewal of the old history/source deadline.
                    val historyNetwork = checkNotNull(AndroidRoutingNetworkContextAuthority.snapshot())
                    val history = originalFailure("history-first-tls-failure")
                    val historyDeadline = minOf(uiDeadline, SystemClock.elapsedRealtime() + 8_000)
                    fun historyBudget() {
                        check(!Thread.currentThread().isInterrupted && SystemClock.elapsedRealtime() < historyDeadline) {
                            "original H1 ordinary preparation budget exhausted; UI not started"
                        }
                    }
                    result.put("ui_phase", "history_ordinary_precondition").put("history_request_id", history.getString("request_id")); publish()
                    awaitHistoryOrdinary(history, historyNetwork, historyDeadline)
                    // One ordinary, unselected OP142 page distinguishes retained
                    // identities from their later Android semantics. This read
                    // neither substitutes for UI success nor retries on unknown;
                    // it shares the same original eight-second H1 preparation end.
                    historyBudget()
                    val listProjection = JSONObject().put("outcome", "pending").put("read_attempts", 1)
                        .put("unselected_first_page", true).put("page_size", 8)
                        .put("counts_cover_loaded_page_only", true).put("not_a_UI_pass", true)
                        .put("other_target_strings_exported", false)
                    result.put("framework_pre_ui_target_list_projection", listProjection); publish()
                    val listRead = ExecuteRequest.newBuilder().setReadRuntimeTargetEvidence(
                        ReadRuntimeTargetEvidenceRequest.newBuilder().setFirstPage(
                            RuntimeTargetEvidenceFirstPage.newBuilder().setProfileId(profile).setPageSize(8).apply {
                                setNetworkContext(historyNetwork.toProto())
                            })).build()
                    val listEnvelope = core.readEnvelope(listRead, "framework-history-list").toBuilder()
                        .setDeadlineUnixMs(System.currentTimeMillis() + minOf(5_000L,
                            historyDeadline - SystemClock.elapsedRealtime())).build()
                    historyBudget()
                    var listReadReturned = false
                    try {
                        val listResponse = core.execute(listEnvelope)
                        listReadReturned = true
                        check(listResponse.hasReadRuntimeTargetEvidence())
                        val page = listResponse.readRuntimeTargetEvidence
                        historyBudget(); unchanged()
                        check(AndroidRoutingNetworkContextAuthority.snapshot() == historyNetwork) { "original H1 network changed before list preparation" }
                        check(page.profileId == profile && page.configurationRevision == configuration &&
                            !page.hasSelectedTarget() && page.offset == 0 && page.itemsCount <= 8 && page.hasSourceStateVersion())
                        val identities = page.itemsList.map { it.target.target }
                        val kindCounts = JSONObject()
                        for (kind in listOf("domain", "ipv4", "ipv6")) kindCounts.put(kind, identities.count { it.kind == kind })
                        kindCounts.put("other", identities.count { it.kind !in setOf("domain", "ipv4", "ipv6") })
                        val protocolCounts = JSONObject()
                        for (protocol in listOf("tcp", "udp")) protocolCounts.put(protocol, identities.count { it.protocol == protocol })
                        protocolCounts.put("other", identities.count { it.protocol !in setOf("tcp", "udp") })
                        val portCounts = JSONObject()
                        for ((port, count) in identities.groupingBy { it.port }.eachCount().toSortedMap()) portCounts.put(port.toString(), count)
                        val publicFamilies = JSONObject()
                        val publicTCP = identities.filter { it.kind == "domain" && it.value == public.host && it.port == 443 && it.protocol == "tcp" }
                        for (family in listOf("any", "ipv4", "ipv6")) publicFamilies.put(family, publicTCP.count { it.family == family })
                        publicFamilies.put("other", publicTCP.count { it.family !in setOf("any", "ipv4", "ipv6") })
                        listProjection.put("outcome", "read_complete").put("total_retained_items", page.totalRetainedItems)
                            .put("items_count", page.itemsCount).put("complete", page.complete)
                            .put("has_more_pages", page.nextPageToken.isNotEmpty())
                            .put("exact_public_identity_matches", identities.count { it == target })
                            .put("public_tcp443_family_counts", publicFamilies)
                            .put("public_host_other_port_count", identities.count { it.kind == "domain" && it.value == public.host && it.port != 443 })
                            .put("known_ip_port443_count", identities.count { it.kind in setOf("ipv4", "ipv6") && it.value == public.address && it.port == 443 })
                            .put("kind_counts", kindCounts).put("protocol_counts", protocolCounts).put("port_counts", portCounts)
                            .put("capacity_saturated", page.retention.capacitySaturated)
                            .put("history_trimmed", page.retention.historyTrimmed)
                            .put("raw_retention_saturated", page.retention.rawRetentionSaturated)
                            .put("source_version_generation", java.lang.Long.toUnsignedString(page.sourceStateVersion.generation))
                            .put("source_version_sha256", java.security.MessageDigest.getInstance("SHA-256")
                                .digest(page.sourceStateVersion.toByteArray()).joinToString("") { "%02x".format(it.toInt() and 0xff) })
                        if (page.complete) check(identities.count { it == target } == 1) {
                            "original H1 raw exists but its exact target is absent or ambiguous in the complete ordinary list"
                        }
                    } catch (readFailure: Throwable) {
                        if (Thread.currentThread().isInterrupted || readFailure is VirtualMachineError || readFailure is ThreadDeath) throw readFailure
                        listProjection.put("outcome", if (listReadReturned) "read_complete_precondition_failed" else "unknown")
                            .put("failure_class", readFailure.javaClass.simpleName)
                            .put("automatic_retry", false)
                        result.getJSONObject("framework_history_ordinary_precondition").put("outcome", "failed_list_before_UI")
                            .put("failure_class", readFailure.javaClass.simpleName)
                        publish()
                        throw IllegalStateException("original H1 ordinary list precondition failed; UI not started", readFailure)
                    }
                    historyBudget()
                    result.getJSONObject("framework_history_ordinary_precondition").put("outcome", "ready")
                        .put("list_page_read_complete", true).put("list_all_pages_complete", listProjection.getBoolean("complete"))
                    publish()
                    cleanupBudget(uiDeadline)
                    result.put("ui_phase", "ready_for_framework_form").put("physical_ui_driver", "framework")
                        .put("history_request_id", history.getString("request_id"))
                        .put("framework_ui_events_file", "framework-ui-events.json")
                    publish()
                    historyBudget()
                    val actor = AndroidScopedRepairFlutterUiDriver(lab, uiDeadline, persistentRepair = persistentUI).also { frameworkDriver = it }
                    actor.start(); actor.awaitFormPrepared()
                    result.put("ui_phase", "framework_form_prepared_before_new_business"); publish()
                    val row = originalFailure()
                    check(row.getString("request_id") != history.getString("request_id"))
                    freshBusiness = row
                    result.put("fresh_source_request_id", row.getString("request_id"))
                        .put("fresh_source_is_independent_preplanned_user_business", true)
                        .put("history_source_renewed", false)
                    null
                } else {
                    scoped.prepare(target, "physical-ui-original-observation", SystemClock.elapsedRealtime() + 30_000).also {
                        check(it.context.observation.destinationIp == public.address && it.context.originalAdapter == lab.proxyName &&
                            it.context.observation.dialOutcome == "returned_connection")
                        result.put("ui_original_scoped_reference_protobuf_base64", encoded(it.reference))
                            .put("ui_original_scoped_context_protobuf_base64", encoded(it.context))
                    }
                }
                result
                    .put("scope", if (interruptedBody) "physical_Flutter_partial_public_body_interruption_HTTP_verification_review_apply_retry_revoke; no_origin_server_receipts_or_large_download_matrix"
                        else "physical_Flutter_original_TLS_failure_verification_review_apply_retry_revoke; not_download_matrix")
                    .put("ui_phase", "ready_for_verification")
                publish()
                frameworkDriver?.releaseFreshSource()
                if (persistentUI) {
                    result.put("scope", "ordinary_Flutter_comparison_independent_durable_permissions_refresh_save_Done_Rules_revoke_Done; not_API_only_or_full_P12")
                        .put("observer_persistent_mutation_dispatches", 0)
                    val fresh = checkNotNull(freshBusiness)
                    fun awaitPersistent(predicate: (RuntimePersistentRepairRecord) -> Boolean): RuntimePersistentRepairRecord {
                        do {
                            frameworkDriver?.checkHealthy(); cleanupBudget(uiDeadline)
                            val page = persistentRead(uiDeadline)
                            check(page.recordsCount <= 1) { "unowned persistent record blocks this isolated journey" }
                            val candidate = page.recordsList.singleOrNull()
                            if (candidate != null && predicate(candidate)) return candidate
                            SystemClock.sleep(minOf(150L, (uiDeadline - SystemClock.elapsedRealtime()).coerceAtLeast(1)))
                        } while (SystemClock.elapsedRealtime() < uiDeadline)
                        error("original persistent UI operation did not reach its required Native state")
                    }
                    val activeRecord = awaitPersistent { value ->
                        val original = observedPersistentApply ?: return@awaitPersistent false
                        val terminal = persistentOriginalQuery(original.mutationRef, uiDeadline)
                        check(terminal.receipt.state != MutationState.MUTATION_STATE_REJECTED_TERMINAL) { "actual Flutter persistent save was rejected" }
                        if (terminal.receipt.state != MutationState.MUTATION_STATE_COMMITTED) return@awaitPersistent false
                        check(terminal.hasPersistentRepair() && terminal.committedProfileId == profile && value.hasScoped() && !value.hasReviewed() &&
                            value.recordId == terminal.persistentRepair.recordId && value.recordSha256 == terminal.persistentRepair.recordSha256 &&
                            value.scoped.reviewed == original.scoped)
                        value.state == RuntimePersistentRepairState.RUNTIME_PERSISTENT_REPAIR_STATE_ENABLED &&
                            value.executionStatus.state == "confirmed_active" && value.executionStatus.recordId == value.recordId &&
                            value.executionStatus.recordRevision == value.recordRevision && value.executionStatus.recordSha256 == value.recordSha256 &&
                            value.executionStatus.ownerEpoch.isNotEmpty()
                    }
                    ownedPersistentRecord = activeRecord
                    val actualApply = checkNotNull(observedPersistentApply)
                    val reviewed = actualApply.scoped
                    val begin = checkNotNull(observedUIVerification)
                    val receipt = checkNotNull(observedUIReceipt)
                    val evidence = reviewed.evidence
                    val originalResult = receipt.resultsList.single { it.path == evidence.originalCandidateReference }
                    val selectedResult = receipt.resultsList.single { it.path == evidence.selectedCandidateReference }
                    // Durable evidence intentionally detaches actor handles. The
                    // original Native receipt retains those for independent proof.
                    fun detached(value: RuntimeTargetVerificationResult) = value.toBuilder().clearActualAdapter().clearActualChain().build()
                    val metadata = fresh.getJSONObject("native_flow").getJSONObject("metadata")
                    check(actualApply.command.hasAcknowledgeExpandedScope() && !actualApply.command.acknowledgeExpandedScope &&
                        actualApply.command.hasAcknowledgePriority() && !actualApply.command.acknowledgePriority &&
                        actualApply.command.hasAcknowledgePersistent() && actualApply.command.acknowledgePersistent &&
                        actualApply.potentialPriorityChangesCount == 0)
                    check(reviewed.profileId == profile && reviewed.configurationRevision == configuration && !reviewed.scopeExpanded &&
                        reviewed.newConnectionsOnly && reviewed.businessCompletion == "unconfirmed" &&
                        reviewed.scope.domainsList == listOf(public.host) && reviewed.scope.domainSuffixesCount == 0 &&
                        reviewed.scope.addressPrefixesList == listOf(public.address + "/32") && reviewed.scope.addressProvidersCount == 0 &&
                        !reviewed.permissions.withinOriginalGroup && reviewed.permissions.allowSelectedOtherRoot &&
                        !reviewed.permissions.directToProxy && reviewed.permissions.proxyToDirect &&
                        reviewed.recipe.originalDirection == "proxy" && reviewed.recipe.selectedDirection == "direct" &&
                        reviewed.recipe.originalRoot.name == lab.proxyName && reviewed.recipe.selectedRoot.name == "DIRECT")
                    check(begin.profileId == profile && begin.target == target && begin.httpContract == httpContract &&
                        begin.scopedCaptureReference.isNotEmpty() && begin.candidateTagsCount == 0 && !begin.useRulePaths && begin.fixedDestinationIp.isEmpty() &&
                        begin.ticket.routeSnapshotSha256.isEmpty() && begin.ticket.routeSnapshotGeneration == 0L &&
                        receipt.ticket == begin.ticket && receipt.disposition == "completed" && !receipt.nativeCallsPending &&
                        receipt.target == target && receipt.fixedDestinationIp == public.address &&
                        evidence.target == target && evidence.destinationIp == public.address && evidence.httpContract == httpContract &&
                        evidence.comparisonReference == begin.ticket.verificationId && evidence.selectedCandidateReference == begin.scopedSelectedCandidateReference &&
                        evidence.observationReference.isNotEmpty() && evidence.attemptReference.isNotEmpty() &&
                        evidence.original == detached(originalResult) && evidence.selected == detached(selectedResult) &&
                        evidence.verifiedAtUnixMs > 0 && evidence.validUntilUnixMs > evidence.verifiedAtUnixMs &&
                        evidence.validUntilUnixMs - evidence.verifiedAtUnixMs <= 120_000 &&
                        reviewed.createdAtUnixMs >= evidence.verifiedAtUnixMs && reviewed.reviewUntilUnixMs > reviewed.createdAtUnixMs &&
                        reviewed.reviewUntilUnixMs <= evidence.validUntilUnixMs && reviewed.reviewUntilUnixMs - reviewed.createdAtUnixMs <= 30_000)
                    check(evidence.original.contextValid && evidence.original.layersList.map { it.name } == listOf("adapter", "tls") &&
                        evidence.original.layersList.map { it.outcome } == listOf("returned_connection", "failed") &&
                        !evidence.original.bodyComplete && evidence.selected.contextValid && evidence.selected.bodyComplete &&
                        evidence.selected.layersList.map { it.name } == listOf("adapter", "tls", "http") &&
                        evidence.selected.layersList.map { it.outcome } == listOf("returned_connection", "verified", "verified") &&
                        selectedResult.actualAdapter == "DIRECT" && selectedResult.actualChainList.firstOrNull() == "DIRECT" &&
                        evidence.selected.httpStatus == 200 && evidence.selected.bodyBytes == httpContract.bodyLimit &&
                        evidence.selected.bodySha256 == httpContract.bodySha256 && evidence.selected.httpContractId == AndroidTargetVerificationCodec.httpContractID(begin))
                    check(reviewed.rule.originalAdapter == lab.proxyName && reviewed.rule.ruleSpace == "main" && reviewed.rule.ruleIndex == 0 &&
                        reviewed.rule.ruleFingerprint == receipt.ruleFingerprint && reviewed.rule.ruleFingerprint == metadata.getString("routeRuleFingerprint") &&
                        metadata.getString("routeOriginalAdapter") == lab.proxyName && metadata.getString("routeRuleSpace") == reviewed.rule.ruleSpace &&
                        metadata.getBoolean("routeRuleIndexKnown") && metadata.optInt("routeRuleIndex") == reviewed.rule.ruleIndex)
                    result.put("ui_persistent_installed_record_protobuf_base64", encoded(activeRecord))
                        .put("persistent_source_join", "actual_Flutter_ticket_retained_evidence_and_second_preplanned_business_native_rule_anchor; flow_ID_not_attempt_reference")
                        .put("persistent_setup_grant_id_distinct_from_UI_record", owner.record.recordId != activeRecord.recordId)
                    publish()
                    // Exact cleanup of only this helper's captured setup consent,
                    // not a UI operation or authority over the durable record.
                    check(!persistentSetupCleanupAttempted)
                    persistentSetupCleanupAttempted = true
                    result.put("persistent_setup_grant_cleanup_attempted_once", true); publish()
                    scoped.revokeOwnedGrants("persistent-UI-own-setup-grant-cleanup", uiDeadline)
                    awaitNoSetupGrant(uiDeadline)
                    persistentSetupCleanupComplete = true
                    result.put("persistent_setup_grant_cleared_before_future_HTTP", true); publish()
                    val future = request("persistent-UI-independent-future-complete-http")
                    // Existing public.request emits success only after exact
                    // Content-Length, matching body SHA256 and input.read()==-1.
                    val used = awaitPersistent { value ->
                        check(value.recordId == activeRecord.recordId && value.recordSha256 == activeRecord.recordSha256 && value.scoped == activeRecord.scoped)
                        value.scopedRecentUsesList.any { use ->
                            use.recordId == activeRecord.recordId && use.savedRecordRevision == activeRecord.savedRecordRevision && use.recordSha256 == activeRecord.recordSha256 &&
                                use.activationRevision == value.recordRevision && use.collectionEpoch == value.executionStatus.collectionEpoch && use.rule == reviewed.rule &&
                                use.target == target && use.destinationIp == public.address && !use.destinationIsFakeIp &&
                                use.adapterChainList.lastOrNull() == "DIRECT" && use.outcome == "stream_complete" && use.uploadBytes > 0 &&
                                use.downloadBytes >= httpContract.bodyLimit.toLong() &&
                                use.startedAtUnixMs in future.getLong("started_unix_ms")-250..future.getLong("ended_unix_ms")+250 &&
                                use.endedAtUnixMs in use.startedAtUnixMs..future.getLong("ended_unix_ms")+1000 }
                    }
                    result.put("ui_persistent_future_use_record_protobuf_base64", encoded(used))
                        .put("ui_phase", "persistent_repair_verified_ready_for_Done_and_Rules_revoke"); publish()
                    frameworkDriver?.markRepairVerified()
                    val inactive = awaitPersistent { value ->
                        check(value.recordId == activeRecord.recordId && value.recordSha256 == activeRecord.recordSha256 && value.scoped == activeRecord.scoped)
                        val original = observedPersistentRevoke ?: return@awaitPersistent false
                        val terminal = persistentOriginalQuery(original.mutationRef, uiDeadline)
                        check(terminal.receipt.state != MutationState.MUTATION_STATE_REJECTED_TERMINAL) { "actual Flutter persistent revoke was rejected" }
                        terminal.receipt.state == MutationState.MUTATION_STATE_COMMITTED && terminal.hasPersistentRepair() &&
                            terminal.committedProfileId == profile && terminal.persistentRepair.recordId == value.recordId &&
                            terminal.persistentRepair.recordSha256 == value.recordSha256 && terminal.persistentRepair.recordRevision == value.recordRevision && persistentInactive(value)
                    }
                    val restored = originalFailure("persistent-UI-after-Rules-revoke-original-path")
                    val restoredMetadata = restored.getJSONObject("native_flow").getJSONObject("metadata")
                    check(inactive.executionStatus.observedAtUnixMs <= restored.getLong("started_unix_ms") &&
                        restoredMetadata.getString("routeRuleFingerprint") == reviewed.rule.ruleFingerprint &&
                        restoredMetadata.getString("routeMatchedAdapter") == lab.proxyName)
                    val after = persistentRead(uiDeadline).recordsList.single()
                    check(after.scoped == activeRecord.scoped && persistentInactive(after) && after.scopedRecentUsesList.none {
                        it.startedAtUnixMs >= restored.getLong("started_unix_ms") })
                    result.put("ui_persistent_revoked_record_protobuf_base64", encoded(after))
                        .put("ui_phase", "persistent_revoke_verified_ready_for_terminal_Done"); publish()
                    frameworkDriver?.markRevokeVerified()
                    val finish = File(uiContext.filesDir, "targetlab/${lab.runID}/finish-ui")
                    while (!finish.exists()) {
                        frameworkDriver?.checkHealthy(); cleanupBudget(uiDeadline)
                        unchanged(); captureUIIntent(); SystemClock.sleep(150)
                    }
                    check(finish.isFile && finish.readText() == lab.runID && captureUIIntent()?.snapshot?.hasIntent() == false)
                    check(finish.delete())
                    result.put("passed", true).put("Flutter_persistent_permission_save_Done_Rules_revoke_Done_proved", true)
                        .put("API_persistent_acceptance_substituted", false)
                        .put("checkpoint", "physical_UI_persistent_independent_HTTP_and_Rules_revoke_passed")
                        .put("ui_phase", "complete").put("vpn_owner_artifact_network_and_configuration_unchanged", true)
                    publish()
                    return
                }
                fun awaitUIRecord(predicate: (RuntimeTemporaryTargetRouteRecord) -> Boolean): RuntimeTemporaryTargetRouteRecord {
                    do {
                        frameworkDriver?.checkHealthy()
                        check(SystemClock.elapsedRealtime() < uiDeadline) { "physical UI journey exceeded its bounded wait" }
                        val page = read()
                        val record = page.recordsList.singleOrNull { predicate(it) }
                        if (record != null) return record
                        SystemClock.sleep(750)
                    } while (true)
                }
                val submitted = awaitUIRecord {
                    it.state == RuntimeTemporaryTargetRouteState.RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_ACTIVE
                }
                check(submitted.hasScoped())
                val source = submitted.scoped.source
                check(source.target == target &&
                    source.grant.recordId == owner.record.recordId && source.selectedCandidate.direction == "direct" &&
                    source.selectedCandidate.rootName == "DIRECT")
                if (freshBusiness != null) {
                    val row = checkNotNull(freshBusiness)
                    val observed = source.observation
                    check(observed.dialOutcome == "returned_connection" && observed.attemptReference.isNotEmpty() &&
                        observed.startedAtUnixMs in row.getLong("started_unix_ms")-250..row.getLong("ended_unix_ms")+250 &&
                        observed.settledAtUnixMs in observed.startedAtUnixMs..row.getLong("ended_unix_ms")+1000 &&
                        source.originalObservedAtUnixMs in row.getLong("started_unix_ms")-250..row.getLong("ended_unix_ms")+1000)
                    val metadata = row.getJSONObject("native_flow").getJSONObject("metadata")
                    check(metadata.getLong("routeAuthorityEpoch") == source.publication.nativeEpoch &&
                        metadata.getString("routeAuthorityRuleRevision") == source.publication.ruleRevision &&
                        metadata.getString("routeAuthorityProxyRevision") == source.publication.proxyRevision &&
                        metadata.getString("routeRuleFingerprint") == source.ruleFingerprint)
                    result.put("fresh_source_original_attempt_reference", observed.attemptReference)
                        .put("fresh_source_native_flow_id", row.getJSONObject("native_flow").getString("id"))
                        .put("fresh_source_join", "second_request_window_target_actual_native_publication_rule; flow_ID_not_attempt_reference")
                } else check(source.observationReference == checkNotNull(before).reference.observationReference)
                val address = source.verifiedAddressesList.single()
                check(address.address == public.address && address.verificationIdentitySha256.matches(Regex("sha256:[0-9a-f]{64}")))
                val begin = checkNotNull(observedUIVerification) { "actual Flutter comparison intent was not observed" }
                val receipt = checkNotNull(observedUIReceipt) { "actual Flutter comparison did not have a completed exact-ticket receipt" }
                check(begin.scopedSelectedCandidateReference == source.selectedCandidate.candidateReference)
                check(address.verificationIdentitySha256 == receipt.comparisonIdentitySha256)
                // The stored proposal contains a NEW proof-backed preparation,
                // not the expired preparation used by the original Begin.
                assertComparison(begin, receipt, source, samePreparationCapture = false)
                ownedUIRecord = submitted
                check(lab.source.optBoolean("rule_shadow_check", false).not() || result.has("ui_rule_verification_response_protobuf_base64"))
                result.put("comparison_reference", begin.ticket.verificationId).put("ui_record_id", submitted.recordId)
                    .put("ui_scoped_record_protobuf_base64", encoded(submitted.scoped))
                publish()
                val installed = active(submitted.recordId)
                val row = request("temporary-direct", installed)
                use(submitted.recordId, row, "DIRECT", "returned_connection")
                result.put("ui_phase", "repair_verified_ready_for_revoke"); publish()
                frameworkDriver?.markRepairVerified()
                awaitUIRecord {
                    it.recordId == submitted.recordId && it.state == RuntimeTemporaryTargetRouteState.RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_REVOKED &&
                        it.executionStatus.state == RuntimeTemporaryTargetExecutionState.RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_INACTIVE
                }
                automaticAfterRevoke(submitted.recordId)
                result.put("ui_phase", "revoke_verified_ready_for_finish"); publish()
                frameworkDriver?.markRevokeVerified()
                // Permit capture and acknowledgement of the real terminal UI. This
                // run-owned file only ends the test; it never authorizes a mutation.
                val finish = File(InstrumentationRegistry.getInstrumentation().targetContext.filesDir, "targetlab/${lab.runID}/finish-ui")
                while (!finish.exists()) {
                    frameworkDriver?.checkHealthy()
                    check(SystemClock.elapsedRealtime() < uiDeadline) { "physical UI completion was not acknowledged" }
                    unchanged(); captureUIIntent(); SystemClock.sleep(750)
                }
                check(finish.isFile && finish.readText() == lab.runID)
                check(captureUIIntent()?.snapshot?.hasIntent() == false) { "actual UI must acknowledge its terminal operation before completion" }
                check(finish.delete())
                result.put("passed", true).put("checkpoint", "physical_UI_comparison_repair_and_revoke_passed")
                    .put("original_failure_stage", if (interruptedBody) "partial_http_body" else "tls_handshake")
                    .put("ui_phase", "complete").put("vpn_owner_artifact_network_and_configuration_unchanged", true)
                publish()
                return
            }
            val first = apply("DIRECT", "direct")
            val firstActive = active(first.recordId)
            val firstRow = request("temporary-direct", firstActive)
            use(first.recordId, firstRow, "DIRECT", "returned_connection")
            revoke(first.recordId)
            if (layeredComparison) {
                automaticAfterRevoke(first.recordId)
                result.put("passed", true).put("checkpoint", "original_TCP_then_TLS_failure_comparison_repair_and_revoke_passed")
                    .put("vpn_owner_artifact_network_and_configuration_unchanged", true)
                publish()
                return
            }
            request("automatic-after-revoke")

            val exclusive = apply(lab.proxyName, "exclusive-failing-proxy")
            val exclusiveActive = active(exclusive.recordId)
            exclusiveAdapterFailure(exclusiveActive)
            revoke(exclusive.recordId)
            request("automatic-after-failed-preference")

            fun expiryClockSample() = JSONObject().put("wall_unix_ms", System.currentTimeMillis())
                .put("elapsed_realtime_ns", SystemClock.elapsedRealtimeNanos())
            val expiryTiming = JSONObject().put("before_apply", expiryClockSample())
            result.put("expiry_timing", expiryTiming); publish()
            val expiring = apply("DIRECT", "expiry")
            expiryTiming.put("after_apply", expiryClockSample()).put("record_id", expiring.recordId)
                .put("record_sha256", expiring.recordSha256).put("profile_id", profile)
                .put("owner_epoch", report.getString("owner_epoch")).put("expires_at_unix_ms", expiring.expiresAtUnixMs)
            publish()
            val expiryActive = active(expiring.recordId)
            val beforeExpiry = request("temporary-before-expiry", expiryActive)
            use(expiring.recordId, beforeExpiry, "DIRECT", "returned_connection")
            result.put("checkpoint", "waiting_real_300_second_expiry").put("expires_at_unix_ms", expiring.expiresAtUnixMs); publish()
            expiryTiming.put("before_wait", expiryClockSample()); publish()
            val monotonicDeadline = SystemClock.elapsedRealtime() + 310_000
            while (System.currentTimeMillis() <= expiring.expiresAtUnixMs + 200) {
                check(SystemClock.elapsedRealtime() < monotonicDeadline)
                unchanged(); SystemClock.sleep(1000)
            }
            expiryTiming.put("after_wait", expiryClockSample()); publish()
            awaitRecord(expiring.recordId, "expired and independently inactive") {
                it.state == RuntimeTemporaryTargetRouteState.RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_EXPIRED &&
                    it.executionStatus.state == RuntimeTemporaryTargetExecutionState.RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_INACTIVE
            }
            expiryTiming.put("after_inactive", expiryClockSample()); publish()
            request("automatic-after-expiry")
            result.put("passed", true).put("checkpoint", "apply_use_revoke_exclusive_failure_and_wall_clock_expiry_passed")
                .put("vpn_owner_artifact_network_and_configuration_unchanged", true)
            publish()
        } catch (caught: Throwable) {
            failure = caught
            result.put("passed", false).put("failure_type", caught.javaClass.simpleName)
            frameworkDriver?.let { actor ->
                try { result.put("framework_actor_state", actor.stateEvidence()) }
                catch (snapshotFailure: Throwable) {
                    if (snapshotFailure !== caught) caught.addSuppressed(snapshotFailure)
                    result.put("framework_actor_state_failure", snapshotFailure.javaClass.simpleName)
                }
            }
            publish()
            throw caught
        } finally {
            // Revoke only grants actually confirmed by this helper. Existing
            // authorizations, UI intents and unknown mutations are preserved.
            var cleanupFailure: Throwable? = null
            fun retainCleanupFailure(error: Throwable) {
                val previous = cleanupFailure
                if (previous == null) cleanupFailure = error else if (previous !== error) previous.addSuppressed(error)
                result.put("passed", false)
            }
            val cleanupDeadline = SystemClock.elapsedRealtime() + 30_000
            var actorSettled = true
            val stopped = try { frameworkDriver?.stopAndJoin() }
            catch (stopFailure: Throwable) {
                // No typed join receipt is unknown, never proof of quiescence.
                actorSettled = false
                result.put("framework_actor_stop_call_failure", stopFailure.javaClass.simpleName)
                retainCleanupFailure(stopFailure)
                null
            }
            stopped?.let {
                actorSettled = it.threadTerminated
                result.put("framework_actor_stop", it.evidence)
                    .put("framework_actor_thread_terminated", it.threadTerminated)
                // A historical UI failure remains a failed acceptance, but
                // does not make an already joined actor an in-flight actor.
                it.actorFailure?.let { error -> retainCleanupFailure(error) }
                it.stopFailure?.let { error -> retainCleanupFailure(error) }
                if (!it.threadTerminated) retainCleanupFailure(IllegalStateException(
                    "original framework UI actor remains alive; retain its grant and source"))
            }
            var diagnosticsSettled = !scoped.hasUnsettledDiagnostics && actorSettled
            if (physicalUI) {
                try {
                    // Only read the existing local store. In particular, do
                    // not call captureUIIntent here: it can query Native.
                    val snapshot = checkNotNull(uiIntentStore).execute(TargetOperationIntentRequest.newBuilder().setRead(true).build())
                    val bytes = encoded(snapshot)
                    if (bytes != lastUIIntent) {
                        lastUIIntent = bytes
                        uiIntents.put(JSONObject().put("observed_at_unix_ms", System.currentTimeMillis())
                            .put("ui_intent_response_protobuf_base64", bytes))
                        result.put("ui_read_only_intent_snapshots", uiIntents)
                    }
                    if (snapshot.snapshot.hasIntent()) diagnosticsSettled = false
                    val command = observedUIVerification
                    val receipt = observedUIReceipt
                    if (command != null && (receipt == null || receipt.ticket != command.ticket ||
                            receipt.disposition !in setOf("completed", "cancelled", "rejected") || receipt.nativeCallsPending)) {
                        diagnosticsSettled = false
                    }
                } catch (readFailure: Throwable) {
                    diagnosticsSettled = false
                    retainCleanupFailure(readFailure)
                }
            }
            result.put("owned_diagnostics_settled", diagnosticsSettled)
            var routesCleaned = false
            if (diagnosticsSettled) {
                try {
                    if (physicalUI) observeUIRoutesInactive(cleanupDeadline) else cleanupOwnedRoutes(cleanupDeadline)
                    if (persistentUI) observePersistentInactive(cleanupDeadline)
                    routesCleaned = true
                } catch (routeFailure: Throwable) {
                    result.put("owned_route_mutations_cleanup_failure", routeFailure.javaClass.simpleName)
                    retainCleanupFailure(routeFailure)
                }
            }
            result.put("owned_route_mutations_cleanup_complete", routesCleaned)
            if (!diagnosticsSettled || !routesCleaned) {
                result.put("owned_setup_grants_cleanup_complete", false)
                if (!diagnosticsSettled) retainCleanupFailure(IllegalStateException("original diagnostic or Flutter intent remains unsettled; retain its grant and source"))
            } else {
                try {
                    if (!persistentUI || !persistentSetupCleanupAttempted) {
                        if (persistentUI) persistentSetupCleanupAttempted = true
                        scoped.revokeOwnedGrants("temporary-owned-grant-cleanup", cleanupDeadline)
                        if (persistentUI) persistentSetupCleanupComplete = true
                    } else check(persistentSetupCleanupComplete) { "original setup revoke is unresolved; never resend it or substitute another revoke" }
                    result.put("owned_setup_grants_cleanup_complete", true)
                } catch (cleanup: Throwable) {
                    result.put("owned_setup_grants_cleanup_complete", false)
                        .put("owned_setup_grants_cleanup_failure", cleanup.javaClass.simpleName)
                    retainCleanupFailure(cleanup)
                }
            }
            try { evidence?.retainedFlowEvidence(result) } catch (captureFailure: Throwable) { retainCleanupFailure(captureFailure) }
            try { publish() } catch (reportFailure: Throwable) { retainCleanupFailure(reportFailure) }
            cleanupFailure?.let { cleanup ->
                val primary = failure
                if (primary == null) throw cleanup else if (primary !== cleanup) primary.addSuppressed(cleanup)
            }
        }
    }
}
