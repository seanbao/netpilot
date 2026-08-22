package app.netpilot.android

import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import app.netpilot.contract.v1.ClearDecisionCacheRequest
import app.netpilot.contract.v1.ClearRuntimeDiagnosticsRequest
import app.netpilot.contract.v1.DecisionCacheMatch
import app.netpilot.contract.v1.DeleteRuleOverlayRequest
import app.netpilot.contract.v1.ExecuteRequest
import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.MetricSample
import app.netpilot.contract.v1.MutationRef
import app.netpilot.contract.v1.MutationState
import app.netpilot.contract.v1.Operation
import app.netpilot.contract.v1.PathRef
import app.netpilot.contract.v1.PathType
import app.netpilot.contract.v1.RequestEnvelope
import app.netpilot.contract.v1.RestoreDecisionCacheRequest
import app.netpilot.contract.v1.RuleOverlayCommand
import app.netpilot.contract.v1.ReadRuntimeTemporaryTargetRouteRequest
import app.netpilot.contract.v1.RuntimeTemporaryTargetSlotSelector
import app.netpilot.contract.v1.RuntimeTemporaryTargetExecutionState
import app.netpilot.contract.v1.RuntimeTargetIdentity
import app.netpilot.contract.v1.RuntimeConfigRequest
import app.netpilot.contract.v1.RuntimeConfigResponse
import app.netpilot.contract.v1.RuntimeLogLevel
import app.netpilot.contract.v1.RuntimeMatchKind
import app.netpilot.contract.v1.RuntimeMutationResponse
import app.netpilot.contract.v1.RuntimeObservation
import app.netpilot.contract.v1.RuntimeEvidenceProvenance
import app.netpilot.contract.v1.RuntimeEvidenceProducerKind
import app.netpilot.contract.v1.RuntimeEvidenceProducerRef
import app.netpilot.contract.v1.TunnelArtifactIdentity
import app.netpilot.contract.v1.TunnelSessionCursor
import app.netpilot.contract.v1.TunnelSessionRef
import app.netpilot.contract.v1.RuntimePolicyCommand
import app.netpilot.contract.v1.RuntimeStrategy
import app.netpilot.contract.v1.SchemaMetadata
import app.netpilot.contract.v1.UpsertRuleOverlayRequest
import app.netpilot.contract.v1.UpsertRuntimePolicyRequest
import app.netpilot.contract.v1.UpsertCustomRoutingPolicyCommand
import io.nekohasekai.netpilot.Netpilot
import java.security.MessageDigest
import java.util.UUID
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Assert.assertThrows
import org.junit.Test
import org.junit.runner.RunWith

/** Proves the generated Go Mobile byte[] ABI and production Android adapter together. */
@RunWith(AndroidJUnit4::class)
class ControlV1CoreRuntimeBinaryInstrumentedTest {
    @Test
    fun productionGoMobileBinaryBoundaryExecutesAllRuntimeOperationsExactlyOnce() {
        val context = InstrumentationRegistry.getInstrumentation().targetContext.applicationContext
        AndroidNetpilotCoreRuntime.ensureInitialized(context)
        val sourceName = "binary-runtime-${UUID.randomUUID()}.yaml"
        val binary = CoreControlV1ConnectedTestClient(context)
        val saved = binary.saveProfile(
            sourceName = sourceName,
            content = "proxies: []\nproxy-groups: []\nrules: []\n",
        )
        val profileID = saved.profileId
        val core = AndroidCoreControlV1RuntimeOperations(
            ensureCoreInitialized = { AndroidNetpilotCoreRuntime.ensureInitialized(context) },
            executeCoreControlV1 = Netpilot::executeCoreControlV1,
            onCommittedRuntimeMutation = {},
        )
        var primaryFailure: Throwable? = null
        try {
            val initial = runtimeConfig(core, profileID)
            assertEquals(profileID, initial.profileId)
            stateVersion(initial, "initial_runtime")

            val temporary = core.execute(readEnvelope(ExecuteRequest.newBuilder()
                .setReadRuntimeTemporaryTargetRoute(ReadRuntimeTemporaryTargetRouteRequest.newBuilder()
                    .setTargetSlot(RuntimeTemporaryTargetSlotSelector.newBuilder().setProfileId(profileID)
                        .setTarget(RuntimeTargetIdentity.newBuilder().setKind("domain").setValue("example.test")
                            .setPort(443).setProtocol("tcp").setFamily("any"))))
                .build())).readRuntimeTemporaryTargetRoute
            assertEquals(profileID, temporary.profileId)
            assertTrue(temporary.complete)
            assertEquals(0, temporary.recordsCount)
            assertTrue(temporary.hasEmptySlotExecutionStatus())
            assertEquals(RuntimeTemporaryTargetExecutionState.RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_UNAVAILABLE,
                temporary.emptySlotExecutionStatus.state)

            val direct = PathRef.newBuilder().setType(PathType.PATH_TYPE_DIRECT).build()
            val policy = UpsertRuntimePolicyRequest.newBuilder()
                .setProfileId(profileID)
                .setPolicy(
                    RuntimePolicyCommand.newBuilder()
                        .setEnabled(true)
                        .addCandidatePaths(direct)
                        .setStrategy(RuntimeStrategy.RUNTIME_STRATEGY_BALANCED)
                        .setLogLevel(RuntimeLogLevel.RUNTIME_LOG_LEVEL_INFO)
                        .setCacheTtlSeconds(604_800)
                        .setSuspectThreshold(2)
                        .setProbeTimeoutMs(5_000)
                        .setProbeExpected("auto")
                        .setBandwidthBytes(524_288),
                )
                .build()
            val legacyExecute = ExecuteRequest.newBuilder().setUpsertRuntimePolicy(policy).build()
            val legacyFailure = assertThrows(AndroidControlV1OperationException::class.java) {
                core.execute(mutationEnvelope(legacyExecute, Operation.OPERATION_UPSERT_RUNTIME_POLICY, canonicalPolicy(profileID)))
            }
            assertEquals(ErrorCode.ERROR_CODE_FAILED_PRECONDITION, legacyFailure.code)
            assertEquals(initial.routingPolicy.policySha256, runtimeConfig(core, profileID).routingPolicy.policySha256)
            val summary = binary.listProfiles().profilesList.single { it.id == profileID }
            val policyExecute = ExecuteRequest.newBuilder().setUpsertRuntimePolicy(
                UpsertRuntimePolicyRequest.newBuilder().setProfileId(profileID).setCustom(
                    UpsertCustomRoutingPolicyCommand.newBuilder().setRuntimePolicy(policy.policy)
                        .setDynamicRulesEnabled(true)
                        .setExpectedProfileContentSha256(summary.contentSha256)
                        .setExpectedCurrentPolicySha256(initial.routingPolicy.policySha256),
                ),
            ).build()
            val policyEnvelope = mutationEnvelope(
                policyExecute,
                Operation.OPERATION_UPSERT_RUNTIME_POLICY,
                AndroidControlV1MutationCanonicalizer.canonicalize(policyExecute).canonicalJSON,
            )
            val policyFirst = core.execute(policyEnvelope).upsertRuntimePolicy
            assertCommitted(policyEnvelope.mutationRef, profileID, policyFirst)
            val afterPolicy = runtimeConfig(core, profileID)
            assertTrue(afterPolicy.runtimePolicy.enabled)
            assertTrue(
                stateVersion(afterPolicy, "runtime_after_policy").covers(
                    stateVersion(policyFirst, "policy_receipt"),
                ),
            )

            val replay = core.execute(
                policyEnvelope.toBuilder()
                    .setRequestId(requestID("policy-replay"))
                    .setDeadlineUnixMs(System.currentTimeMillis() + 5_000)
                    .build(),
            ).upsertRuntimePolicy
            val afterReplay = runtimeConfig(core, profileID)
            assertEquals(policyFirst, replay)
            assertEquals(policyFirst.mutation.stateVersion, replay.mutation.stateVersion)
            assertEquals(afterPolicy.stateVersion, afterReplay.stateVersion)

            val matchValue = "restore.example"
            val rule = RuleOverlayCommand.newBuilder()
                .setName("binary restore rule")
                .setEnabled(true)
                .setKind(RuntimeMatchKind.RUNTIME_MATCH_KIND_DOMAIN)
                .setValue(matchValue)
                .addCandidatePaths(direct)
                .setStrategy(RuntimeStrategy.RUNTIME_STRATEGY_MANUAL_ORDER)
                .setCacheTtlSeconds(3_600)
                .setFixedPath(direct)
                .build()
            val create = UpsertRuleOverlayRequest.newBuilder()
                .setProfileId(profileID)
                .setCreate(rule)
                .build()
            val createEnvelope = mutationEnvelope(
                ExecuteRequest.newBuilder().setUpsertRuleOverlay(create).build(),
                Operation.OPERATION_UPSERT_RULE_OVERLAY,
                canonicalCreateRule(profileID, matchValue),
            )
            val created = core.execute(createEnvelope).upsertRuleOverlay
            assertCommitted(createEnvelope.mutationRef, profileID, created)
            var hydrated = runtimeConfig(core, profileID)
            val createdRule = hydrated.ruleOverlaysList.single { it.value == matchValue }
            assertTrue(createdRule.id.isNotBlank())
            assertTrue(
                stateVersion(hydrated, "runtime_after_rule_create").covers(
                    stateVersion(created, "rule_create_receipt"),
                ),
            )

            val beforeMetricReport = stateVersion(hydrated, "runtime_before_metric_report")
            val missingProvenance = assertThrows(AssertionError::class.java) {
                binary.reportMetricSamples(profileID, emptyList())
            }
            assertTrue(missingProvenance.message.orEmpty().contains("ERROR_CODE_INVALID_ARGUMENT"))
            assertTrue(missingProvenance.message.orEmpty().contains("provenance"))
            assertEquals(hydrated.stateVersion, runtimeConfig(core, profileID).stateVersion)
            // This is a controlled Core ingestion fixture, not a native tunnel or
            // evidence of real traffic. It lives only in this disposable profile.
            val fixtureProvenance = RuntimeEvidenceProvenance.newBuilder()
                .setProfileId(profileID)
                .setTunnelSession(TunnelSessionCursor.newBuilder()
                    .setRef(TunnelSessionRef.newBuilder().setOpaqueId("a".repeat(64)).setGeneration(1))
                    .setRevision(1).setUpdatedUnixMs(System.currentTimeMillis()))
                .setTunnelArtifact(TunnelArtifactIdentity.newBuilder()
                    .setConfigSha256("b".repeat(64)).setSourceStateVersion(hydrated.stateVersion)
                    .setSmartRouting(true).setRoutingPolicySha256(hydrated.routingPolicy.policySha256))
                .setProducer(RuntimeEvidenceProducerRef.newBuilder()
                    .setOpaqueId("rm1:${UUID.randomUUID().toString().replace("-", "")}")
                    .setGeneration(1)
                    .setKind(RuntimeEvidenceProducerKind.RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR))
                .build()
            val metricReceipt = binary.reportMetricSamples(
                profileID,
                listOf(
                    MetricSample.newBuilder()
                        .setId("metric-${UUID.randomUUID()}")
                        .setProfileId(profileID)
                        .setMatchKind("DOMAIN")
                        .setMatchValue(matchValue)
                        .setPath(direct)
                        .setSuccess(true)
                        .setLatencyMs(12)
                        .build(),
                ),
                provenance = fixtureProvenance,
            )
            assertEquals(1, metricReceipt.acceptedCount)
            assertEquals(0, metricReceipt.duplicateCount)
            hydrated = awaitRuntimeConfigAfter(
                core = core,
                profileID = profileID,
                previous = beforeMetricReport,
                description = "typed runtime cache seed",
            ) { snapshot ->
                snapshot.decisionCacheList.any { it.matchValue == matchValue }
            }

            val clear = ClearDecisionCacheRequest.newBuilder()
                .setProfileId(profileID)
                .setMatch(
                    DecisionCacheMatch.newBuilder()
                        .setMatchKind(RuntimeMatchKind.RUNTIME_MATCH_KIND_DOMAIN)
                        .setMatchValue(matchValue),
                )
                .build()
            val clearEnvelope = mutationEnvelope(
                ExecuteRequest.newBuilder().setClearDecisionCache(clear).build(),
                Operation.OPERATION_CLEAR_DECISION_CACHE,
                canonicalClearMatch(profileID, matchValue),
            )
            val cleared = core.execute(clearEnvelope).clearDecisionCache
            assertCommitted(clearEnvelope.mutationRef, profileID, cleared)
            hydrated = runtimeConfig(core, profileID)
            assertFalse(hydrated.decisionCacheList.any { it.matchValue == matchValue })
            val clearChange = hydrated.changeHistoryList.last {
                it.kind == "decision_cache" && it.action == "clear_match" && it.matchValue == matchValue
            }
            assertTrue(clearChange.id.isNotBlank())
            assertTrue(clearChange.hasPreviousDecisionCache())

            val restore = RestoreDecisionCacheRequest.newBuilder()
                .setProfileId(profileID)
                .setRuntimeChangeId(clearChange.id)
                .build()
            val restoreEnvelope = mutationEnvelope(
                ExecuteRequest.newBuilder().setRestoreDecisionCache(restore).build(),
                Operation.OPERATION_RESTORE_DECISION_CACHE,
                canonicalRestore(profileID, clearChange.id),
            )
            val restored = core.execute(restoreEnvelope).restoreDecisionCache
            assertCommitted(restoreEnvelope.mutationRef, profileID, restored)
            hydrated = runtimeConfig(core, profileID)
            assertTrue(
                hydrated.decisionCacheList.any {
                    it.matchValue == matchValue && it.source == "restored"
                },
            )

            val delete = DeleteRuleOverlayRequest.newBuilder()
                .setProfileId(profileID)
                .setRuleId(createdRule.id)
                .build()
            val deleteEnvelope = mutationEnvelope(
                ExecuteRequest.newBuilder().setDeleteRuleOverlay(delete).build(),
                Operation.OPERATION_DELETE_RULE_OVERLAY,
                canonicalDeleteRule(profileID, createdRule.id),
            )
            val deleted = core.execute(deleteEnvelope).deleteRuleOverlay
            assertCommitted(deleteEnvelope.mutationRef, profileID, deleted)
            hydrated = runtimeConfig(core, profileID)
            assertFalse(hydrated.ruleOverlaysList.any { it.id == createdRule.id })

            val beforeObservationReport = stateVersion(hydrated, "runtime_before_observation_report")
            val missingObservationProvenance = assertThrows(AssertionError::class.java) {
                binary.reportRuntimeObservations(profileID, emptyList())
            }
            assertTrue(missingObservationProvenance.message.orEmpty().contains("ERROR_CODE_INVALID_ARGUMENT"))
            assertTrue(missingObservationProvenance.message.orEmpty().contains("provenance"))
            assertEquals(hydrated.stateVersion, runtimeConfig(core, profileID).stateVersion)
            val observationReceipt = binary.reportRuntimeObservations(
                profileID,
                listOf(
                    RuntimeObservation.newBuilder()
                        .setId("observation-${UUID.randomUUID()}")
                        .setProfileId(profileID)
                        .setState("closed")
                        .setHost("diagnostic.example")
                        .setUploadBytes(128)
                        .setDownloadBytes(256)
                        .build(),
                ),
                provenance = fixtureProvenance,
            )
            assertEquals(1, observationReceipt.acceptedCount)
            assertEquals(0, observationReceipt.duplicateCount)
            hydrated = awaitRuntimeConfigAfter(
                core = core,
                profileID = profileID,
                previous = beforeObservationReport,
                description = "typed runtime observation",
            ) { snapshot ->
                snapshot.observationTotal > 0
            }
            val diagnostics = ClearRuntimeDiagnosticsRequest.newBuilder()
                .setProfileId(profileID)
                .build()
            val diagnosticsEnvelope = mutationEnvelope(
                ExecuteRequest.newBuilder().setClearRuntimeDiagnostics(diagnostics).build(),
                Operation.OPERATION_CLEAR_RUNTIME_DIAGNOSTICS,
                canonicalProfileOnly(profileID),
            )
            val diagnosticsCleared = core.execute(diagnosticsEnvelope).clearRuntimeDiagnostics
            assertCommitted(diagnosticsEnvelope.mutationRef, profileID, diagnosticsCleared)
            hydrated = runtimeConfig(core, profileID)
            assertEquals(0, hydrated.observationTotal)
            assertEquals(0, hydrated.metricSampleTotal)
            assertTrue(hydrated.decisionCacheList.isEmpty())
            assertTrue(
                stateVersion(hydrated, "runtime_after_diagnostics_clear").covers(
                    stateVersion(diagnosticsCleared, "diagnostics_clear_receipt"),
                ),
            )
        } catch (failure: Throwable) {
            primaryFailure = failure
            throw failure
        } finally {
            try {
                val deleted = binary.deleteProfile(profileID)
                assertEquals(profileID, deleted.profileId)
            } catch (cleanupFailure: Throwable) {
                primaryFailure?.addSuppressed(cleanupFailure) ?: throw cleanupFailure
            }
        }
    }

    private fun runtimeConfig(
        core: AndroidCoreControlV1RuntimeOperations,
        profileID: String,
    ): RuntimeConfigResponse {
        val execute = ExecuteRequest.newBuilder()
            .setGetRuntimeConfig(
                RuntimeConfigRequest.newBuilder()
                    .setProfileId(profileID)
                    .setObservationLimit(200)
                    .setMetricSampleLimit(200)
                    .setChangeHistoryLimit(50),
            )
            .build()
        return core.execute(readEnvelope(execute)).getRuntimeConfig
    }

    private fun awaitRuntimeConfigAfter(
        core: AndroidCoreControlV1RuntimeOperations,
        profileID: String,
        previous: AndroidCoreStateVersion,
        description: String,
        predicate: (RuntimeConfigResponse) -> Boolean,
    ): RuntimeConfigResponse {
        val deadlineNanos = System.nanoTime() + RUNTIME_PERSIST_TIMEOUT_MS * 1_000_000
        var last = runtimeConfig(core, profileID)
        while (System.nanoTime() < deadlineNanos) {
            val current = stateVersion(last, description)
            if (
                current.sameLineage(previous) &&
                current.generation > previous.generation &&
                predicate(last)
            ) {
                return last
            }
            Thread.sleep(RUNTIME_POLL_INTERVAL_MS)
            last = runtimeConfig(core, profileID)
        }
        throw AssertionError(
            "timed out waiting for $description after $previous; " +
                "last=${stateVersion(last, description)}, caches=${last.decisionCacheCount}, " +
                "observations=${last.observationTotal}",
        )
    }

    private fun readEnvelope(execute: ExecuteRequest): RequestEnvelope = RequestEnvelope.newBuilder()
        .setProtocolVersion(AndroidControlV1Dispatcher.PROTOCOL_VERSION)
        .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
        .setRequestId(requestID("read"))
        .setDeadlineUnixMs(System.currentTimeMillis() + 5_000)
        .setExecute(execute)
        .build()

    private fun mutationEnvelope(
        execute: ExecuteRequest,
        operation: Operation,
        canonicalPayload: String,
    ): RequestEnvelope {
        val created = System.currentTimeMillis()
        val expires = created + RECOVERY_HORIZON_MS
        val logicalID = "m1:$created:$expires:${UUID.randomUUID().toString().replace("-", "").lowercase()}"
        val ref = MutationRef.newBuilder()
            .setLogicalId(logicalID)
            .setOperation(operation)
            .setPayloadFingerprint("sha256:${sha256(canonicalPayload)}")
            .setCreatedUnixMs(created)
            .setExpiresUnixMs(expires)
            .build()
        return RequestEnvelope.newBuilder()
            .setProtocolVersion(AndroidControlV1Dispatcher.PROTOCOL_VERSION)
            .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
            .setRequestId(requestID(operation.name.lowercase()))
            .setDeadlineUnixMs(created + 5_000)
            .setMutationRef(ref)
            .setExecute(execute)
            .build()
    }

    private fun assertCommitted(
        expectedRef: MutationRef,
        profileID: String,
        response: RuntimeMutationResponse,
    ) {
        assertEquals(profileID, response.profileId)
        assertEquals(expectedRef, response.mutation.ref)
        assertEquals(MutationState.MUTATION_STATE_COMMITTED, response.mutation.state)
        stateVersion(response, "runtime_mutation_receipt")
        assertTrue(response.mutation.terminalUnixMs > 0)
    }

    private fun stateVersion(
        response: RuntimeConfigResponse,
        field: String,
    ): AndroidCoreStateVersion = canonicalCoreStateVersion(
        present = response.hasStateVersion(),
        version = response.stateVersion,
        field = "$field.state_version",
    )

    private fun stateVersion(
        response: RuntimeMutationResponse,
        field: String,
    ): AndroidCoreStateVersion = canonicalCoreStateVersion(
        present = response.hasMutation() && response.mutation.hasStateVersion(),
        version = response.mutation.stateVersion,
        field = "$field.mutation.state_version",
    )

    private fun canonicalPolicy(profileID: String): String =
        "{\"policy\":{" +
            "\"bandwidth_bytes\":524288," +
            "\"cache_ttl_seconds\":604800," +
            "\"candidate_paths\":[{\"type\":\"PATH_TYPE_DIRECT\"}]," +
            "\"enabled\":true," +
            "\"log_level\":\"RUNTIME_LOG_LEVEL_INFO\"," +
            "\"probe_expected\":\"auto\"," +
            "\"probe_timeout_ms\":5000," +
            "\"strategy\":\"RUNTIME_STRATEGY_BALANCED\"," +
            "\"suspect_threshold\":2}," +
            "\"profile_id\":${quote(profileID)}}"

    private fun canonicalCreateRule(profileID: String, matchValue: String): String =
        "{\"create\":{" +
            "\"cache_ttl_seconds\":3600," +
            "\"candidate_paths\":[{\"type\":\"PATH_TYPE_DIRECT\"}]," +
            "\"enabled\":true," +
            "\"fixed_path\":{\"type\":\"PATH_TYPE_DIRECT\"}," +
            "\"kind\":\"RUNTIME_MATCH_KIND_DOMAIN\"," +
            "\"name\":\"binary restore rule\"," +
            "\"strategy\":\"RUNTIME_STRATEGY_MANUAL_ORDER\"," +
            "\"value\":${quote(matchValue)}}," +
            "\"profile_id\":${quote(profileID)}}"

    private fun canonicalDeleteRule(profileID: String, ruleID: String): String =
        "{\"profile_id\":${quote(profileID)},\"rule_id\":${quote(ruleID)}}"

    private fun canonicalClearMatch(profileID: String, matchValue: String): String =
        "{\"match\":{\"match_kind\":\"RUNTIME_MATCH_KIND_DOMAIN\"," +
            "\"match_value\":${quote(matchValue)}},\"profile_id\":${quote(profileID)}}"

    private fun canonicalRestore(profileID: String, changeID: String): String =
        "{\"profile_id\":${quote(profileID)},\"runtime_change_id\":${quote(changeID)}}"

    private fun canonicalProfileOnly(profileID: String): String =
        "{\"profile_id\":${quote(profileID)}}"

    private fun quote(value: String): String = JSONObject.quote(value)

    private fun sha256(value: String): String = MessageDigest.getInstance("SHA-256")
        .digest(value.toByteArray(Charsets.UTF_8))
        .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) }

    private fun requestID(prefix: String): String =
        "$prefix-${UUID.randomUUID().toString().replace("-", "").lowercase()}".take(64)

    private companion object {
        const val RECOVERY_HORIZON_MS = 24L * 60 * 60 * 1_000
        const val RUNTIME_PERSIST_TIMEOUT_MS = 8_000L
        const val RUNTIME_POLL_INTERVAL_MS = 50L
    }
}
