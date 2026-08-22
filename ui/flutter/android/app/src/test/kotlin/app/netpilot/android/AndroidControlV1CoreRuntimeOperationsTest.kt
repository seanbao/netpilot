package app.netpilot.android

import app.netpilot.contract.v1.ClearDecisionCacheRequest
import app.netpilot.contract.v1.ClearRuntimeDiagnosticsRequest
import app.netpilot.contract.v1.CompiledRuntimeRule
import app.netpilot.contract.v1.BeginPutProfileContentRequest
import app.netpilot.contract.v1.DeleteRuleOverlayRequest
import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.ErrorOrigin
import app.netpilot.contract.v1.ExecuteRequest
import app.netpilot.contract.v1.ExecuteResponse
import app.netpilot.contract.v1.ImportProfileRequest
import app.netpilot.contract.v1.ImportProfileResponse
import app.netpilot.contract.v1.GetProfileContentRequest
import app.netpilot.contract.v1.GetProfileContentResponse
import app.netpilot.contract.v1.GetProfileDetailRequest
import app.netpilot.contract.v1.GetProfileDetailResponse
import app.netpilot.contract.v1.ListMutationsRequest
import app.netpilot.contract.v1.ListMutationsResponse
import app.netpilot.contract.v1.ListBuiltInPoliciesRequest
import app.netpilot.contract.v1.ListBuiltInPoliciesResponse
import app.netpilot.contract.v1.BuiltInPolicyRef
import app.netpilot.contract.v1.BuiltInPolicyResolution
import app.netpilot.contract.v1.RoutingPolicyCompatibility
import app.netpilot.contract.v1.RoutingPolicyIssue
import app.netpilot.contract.v1.ListProfilesRequest
import app.netpilot.contract.v1.ListProfilesResponse
import app.netpilot.contract.v1.ListRuntimeObservationsRequest
import app.netpilot.contract.v1.ListRuntimeObservationsResponse
import app.netpilot.contract.v1.ListRuntimeObservationsStart
import app.netpilot.contract.v1.ListRuntimeMetricSamplesRequest
import app.netpilot.contract.v1.ListRuntimeMetricSamplesResponse
import app.netpilot.contract.v1.ListRuntimeMetricSamplesStart
import app.netpilot.contract.v1.ListRuntimeChangesRequest
import app.netpilot.contract.v1.ListRuntimeChangesResponse
import app.netpilot.contract.v1.ListRuntimeChangesStart
import app.netpilot.contract.v1.MetricSample
import app.netpilot.contract.v1.MutationReceipt
import app.netpilot.contract.v1.MutationRef
import app.netpilot.contract.v1.MutationState
import app.netpilot.contract.v1.NegotiateRequest
import app.netpilot.contract.v1.Operation
import app.netpilot.contract.v1.PathRef
import app.netpilot.contract.v1.PathType
import app.netpilot.contract.v1.Platform
import app.netpilot.contract.v1.Profile
import app.netpilot.contract.v1.ProfileContentDescriptor
import app.netpilot.contract.v1.ProfileContentLease
import app.netpilot.contract.v1.ProfileSummary
import app.netpilot.contract.v1.PreviewProfileArtifactRequest
import app.netpilot.contract.v1.PreviewProfileArtifactResponse
import app.netpilot.contract.v1.PutProfileContentRequest
import app.netpilot.contract.v1.PutProfileContentResponse
import app.netpilot.contract.v1.PutProfileContentState
import app.netpilot.contract.v1.PrepareTunnelArtifactRequest
import app.netpilot.contract.v1.PrepareTunnelArtifactResponse
import app.netpilot.contract.v1.RequestEnvelope
import app.netpilot.contract.v1.QueryMutationRequest
import app.netpilot.contract.v1.QueryMutationResponse
import app.netpilot.contract.v1.SaveProfileRequest
import app.netpilot.contract.v1.SaveProfileResponse
import app.netpilot.contract.v1.ActivateProfileRequest
import app.netpilot.contract.v1.ActivateProfileResponse
import app.netpilot.contract.v1.RenameProfileRequest
import app.netpilot.contract.v1.RenameProfileResponse
import app.netpilot.contract.v1.DeleteProfileRequest
import app.netpilot.contract.v1.DeleteProfileResponse
import app.netpilot.contract.v1.ResponseEnvelope
import app.netpilot.contract.v1.RestoreDecisionCacheRequest
import app.netpilot.contract.v1.RuntimeConfigRequest
import app.netpilot.contract.v1.RuntimeConfigResponse
import app.netpilot.contract.v1.RuntimeEvidenceOwner
import app.netpilot.contract.v1.RuntimeEvidenceProducerKind
import app.netpilot.contract.v1.RuntimeEvidenceProducerRef
import app.netpilot.contract.v1.RuntimeEvidenceProvenance
import app.netpilot.contract.v1.RuntimeMutationResponse
import app.netpilot.contract.v1.RuntimeObservation
import app.netpilot.contract.v1.RuntimeChange
import app.netpilot.contract.v1.RuntimePolicy
import app.netpilot.contract.v1.RuntimeStrategy
import app.netpilot.contract.v1.SchemaMetadata
import app.netpilot.contract.v1.StructuredError
import app.netpilot.contract.v1.TraceContext
import app.netpilot.contract.v1.TunnelArtifactClashAPI
import app.netpilot.contract.v1.TunnelArtifactExecutionSummary
import app.netpilot.contract.v1.TunnelArtifactIdentity
import app.netpilot.contract.v1.TunnelArtifactTarget
import app.netpilot.contract.v1.TunnelSessionCursor
import app.netpilot.contract.v1.TunnelSessionRef
import app.netpilot.contract.v1.MihomoExecutionSummary
import app.netpilot.contract.v1.UpsertRuleOverlayRequest
import app.netpilot.contract.v1.UpsertRuntimePolicyRequest
import java.util.concurrent.atomic.AtomicInteger
import org.junit.Assert.assertEquals
import org.junit.Assert.assertSame
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidControlV1CoreRuntimeOperationsTest {
    @Test
    fun `all twenty four public typed Core operations cross the binary boundary`() {
        val initialized = AtomicInteger()
        val commits = mutableListOf<AndroidCommittedCoreMutation>()
        val forwarded = mutableListOf<RequestEnvelope>()
        val requests = mutableListOf<RequestEnvelope>()
        val adapter = AndroidCoreControlV1RuntimeOperations(
            ensureCoreInitialized = { initialized.incrementAndGet() },
            currentTargetEvidenceNetwork = { error("non-target operations must not read or bind network context") },
            executeCoreControlV1 = { raw ->
                val request = RequestEnvelope.parseFrom(raw)
                forwarded += request
                coreSuccess(request).toByteArray()
            },
            onCommittedRuntimeMutation = commits::add,
        )

        coreRequests().forEachIndexed { index, execute ->
            val request = requestEnvelope("runtime-$index", execute)
            requests += request
            val result = adapter.execute(request)
            assertEquals(execute.operationCase.number, result.resultCase.number)
        }

        assertEquals(24, initialized.get())
        assertEquals(coreRequests().map { it.operationCase }, forwarded.map { it.execute.operationCase })
        assertEquals(8, commits.size)
        assertEquals(runtimeMutationOperations(), commits.map { it.operation }.toSet())
        assertEquals(
            requests.filter {
                it.execute.operationCase.coreRuntimeOperation() in runtimeMutationOperations() ||
                    it.execute.operationCase == ExecuteRequest.OperationCase.QUERY_MUTATION ||
                    it.execute.operationCase == ExecuteRequest.OperationCase.LIST_MUTATIONS
            }.map { request ->
                if (request.execute.operationCase == ExecuteRequest.OperationCase.QUERY_MUTATION) {
                    request.execute.queryMutation.ref.committedCoreMutationRef()
                } else if (request.execute.operationCase == ExecuteRequest.OperationCase.LIST_MUTATIONS) {
                    journalRuntimeRef().committedCoreMutationRef()
                } else {
                    request.mutationRef.committedCoreMutationRef()
                }
            },
            commits.map(AndroidCommittedCoreMutation::ref),
        )
        assertTrue(
            commits.all {
                it.stateVersion == testCoreStateVersion(GENERATION)
            },
        )
        assertEquals(7, commits.count { it.profileID == PROFILE_ID })
        assertEquals(1, commits.count { it.profileID == null })
    }

    @Test
    fun `profile catalogue boundary accepts stable pages whose active record is on another page`() {
        val minimum = testCoreStateVersionProto(GENERATION)
        val firstRequest = requestEnvelope(
            "profile-page-1",
            ExecuteRequest.newBuilder().setListProfiles(
                ListProfilesRequest.newBuilder()
                    .setPageSize(1)
                    .setMinimumStateVersion(minimum),
            ).build(),
        )
        val firstAdapter = adapterReturning { raw ->
            val request = RequestEnvelope.parseFrom(raw)
            ResponseEnvelope.newBuilder()
                .setProtocolVersion(1)
                .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
                .setRequestId(request.requestId)
                .setCompletedUnixMs(NOW)
                .setTraceContext(request.traceContext)
                .setExecute(
                    ExecuteResponse.newBuilder().setListProfiles(
                        ListProfilesResponse.newBuilder()
                            .setActiveProfileId(PROFILE_ID)
                            .addProfiles(
                                profileSummary().toBuilder()
                                    .setId("profile-2")
                                    .setActive(false),
                            )
                            .setNextPageToken("opaque-page-2")
                            .setStateVersion(minimum),
                    ),
                )
                .build()
        }

        val first = firstAdapter.execute(firstRequest).listProfiles

        assertEquals(PROFILE_ID, first.activeProfileId)
        assertEquals(1, first.profilesCount)
        assertTrue(first.profilesList.none { it.active })
        assertEquals("opaque-page-2", first.nextPageToken)

        val secondRequest = requestEnvelope(
            "profile-page-2",
            ExecuteRequest.newBuilder().setListProfiles(
                ListProfilesRequest.newBuilder()
                    .setPageSize(1)
                    .setPageToken(first.nextPageToken)
                    .setMinimumStateVersion(minimum),
            ).build(),
        )
        val second = adapterReturning { raw ->
            val request = RequestEnvelope.parseFrom(raw)
            ResponseEnvelope.newBuilder()
                .setProtocolVersion(1)
                .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
                .setRequestId(request.requestId)
                .setCompletedUnixMs(NOW)
                .setTraceContext(request.traceContext)
                .setExecute(
                    ExecuteResponse.newBuilder().setListProfiles(
                        ListProfilesResponse.newBuilder()
                            .setActiveProfileId(PROFILE_ID)
                            .addProfiles(
                                profileSummary().toBuilder()
                                    .setActive(true),
                            )
                            .setStateVersion(minimum),
                    ),
                )
                .build()
        }.execute(secondRequest).listProfiles

        assertEquals(PROFILE_ID, second.activeProfileId)
        assertTrue(second.profilesList.single().active)
        assertTrue(second.nextPageToken.isEmpty())
        assertEquals(first.stateVersion, second.stateVersion)
    }

    @Test
    fun `profile catalogue request and response validation fail closed`() {
        val oversized = requestEnvelope(
            "profile-page-size-invalid",
            ExecuteRequest.newBuilder().setListProfiles(
                ListProfilesRequest.newBuilder().setPageSize(257),
            ).build(),
        )
        val oversizedFailure = operationFailure {
            adapterReturning { error("Core must not run") }.execute(oversized)
        }
        assertEquals(ErrorCode.ERROR_CODE_INVALID_ARGUMENT, oversizedFailure.code)
        assertEquals("list_profiles.page_size", oversizedFailure.violations.single().field)

        val malformedToken = requestEnvelope(
            "profile-page-token-invalid",
            ExecuteRequest.newBuilder().setListProfiles(
                ListProfilesRequest.newBuilder().setPageSize(1).setPageToken(" bad-token "),
            ).build(),
        )
        val tokenFailure = operationFailure {
            adapterReturning { error("Core must not run") }.execute(malformedToken)
        }
        assertEquals(ErrorCode.ERROR_CODE_CONFLICT, tokenFailure.code)
        assertTrue(tokenFailure.retryable)
        assertEquals("list_profiles.page_token", tokenFailure.violations.single().field)

        val minimum = testCoreStateVersionProto(GENERATION)
        val request = requestEnvelope(
            "profile-page-response-invalid",
            ExecuteRequest.newBuilder().setListProfiles(
                ListProfilesRequest.newBuilder()
                    .setPageSize(1)
                    .setMinimumStateVersion(minimum),
            ).build(),
        )
        fun response(
            body: ListProfilesResponse,
        ): ResponseEnvelope = ResponseEnvelope.newBuilder()
            .setProtocolVersion(1)
            .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
            .setRequestId(request.requestId)
            .setCompletedUnixMs(NOW)
            .setTraceContext(request.traceContext)
            .setExecute(ExecuteResponse.newBuilder().setListProfiles(body))
            .build()

        val tooMany = ListProfilesResponse.newBuilder()
            .addProfiles(profileSummary())
            .addProfiles(
                profileSummary().toBuilder().setId("profile-2"),
            )
            .setStateVersion(minimum)
            .build()
        assertEquals(
            "list_profiles.profiles",
            providerFailure { adapterReturning { response(tooMany) }.execute(request) }.field,
        )

        val inactiveActiveIdentity = ListProfilesResponse.newBuilder()
            .setActiveProfileId(PROFILE_ID)
            .addProfiles(
                profileSummary().toBuilder()
                    .setActive(false),
            )
            .setStateVersion(minimum)
            .build()
        assertEquals(
            "list_profiles.active_profile_id",
            providerFailure {
                adapterReturning { response(inactiveActiveIdentity) }.execute(request)
            }.field,
        )

        val malformedSummary = ListProfilesResponse.newBuilder()
            .addProfiles(profileSummary().toBuilder().setNodeCount(4_097))
            .setStateVersion(minimum)
            .build()
        assertEquals(
            "list_profiles.profiles[0]",
            providerFailure {
                adapterReturning { response(malformedSummary) }.execute(request)
            }.field,
        )

        val wrappedUnsignedCount = ListProfilesResponse.newBuilder()
            .addProfiles(profileSummary().toBuilder().setNodeCount(-1))
            .setStateVersion(minimum)
            .build()
        assertEquals(
            "list_profiles.profiles[0]",
            providerFailure {
                adapterReturning { response(wrappedUnsignedCount) }.execute(request)
            }.field,
        )

        val stale = ListProfilesResponse.newBuilder()
            .setStateVersion(testCoreStateVersionProto(GENERATION - 1))
            .build()
        assertEquals(
            "list_profiles.state_version",
            providerFailure { adapterReturning { response(stale) }.execute(request) }.field,
        )
    }

    @Test
    fun `runtime observation page accepts exact-owner first and continuation responses`() {
        val owner = runtimeObservationOwner()
        val firstRequest = runtimeObservationPageEnvelope(
            "runtime-observations-first",
            ListRuntimeObservationsRequest.newBuilder()
                .setStart(
                    ListRuntimeObservationsStart.newBuilder()
                        .setOwner(owner)
                        .setPageSize(2)
                        .setMinimumStateVersion(testCoreStateVersionProto(GENERATION)),
                )
                .build(),
        )
        val firstBody = runtimeObservationPageResponse(
            owner = owner,
            observations = listOf(
                runtimeObservation(
                    owner = owner,
                    id = "shared-observation",
                    observedUnixSeconds = 20,
                    producerKind =
                    RuntimeEvidenceProducerKind.RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR,
                    producerIdentity = 1,
                ),
                runtimeObservation(
                    owner = owner,
                    id = "shared-observation",
                    observedUnixSeconds = 19,
                    producerKind =
                    RuntimeEvidenceProducerKind.RUNTIME_EVIDENCE_PRODUCER_KIND_AUTOMATIC_PROBE,
                    producerIdentity = 2,
                ),
            ),
            sourceTotal = 3,
            matchedTotal = 3,
            nextPageToken = runtimeObservationPageToken("b"),
        )
        val first = adapterReturning {
            runtimeObservationPageEnvelope(firstRequest, firstBody)
        }.execute(firstRequest).listRuntimeObservations

        assertEquals(owner, first.owner)
        assertEquals(2, first.observationsCount)
        assertEquals(3, first.matchedTotal)
        assertEquals(runtimeObservationPageToken("b"), first.nextPageToken)

        val continuationRequest = runtimeObservationPageEnvelope(
            "runtime-observations-continuation",
            ListRuntimeObservationsRequest.newBuilder()
                .setPageToken(first.nextPageToken)
                .build(),
        )
        val continuationBody = runtimeObservationPageResponse(
            owner = owner,
            observations = listOf(
                runtimeObservation(
                    owner = owner,
                    id = "terminal-observation",
                    observedUnixSeconds = 18,
                    producerKind =
                    RuntimeEvidenceProducerKind.RUNTIME_EVIDENCE_PRODUCER_KIND_MANUAL_PROBE,
                    producerIdentity = 3,
                ),
            ),
            sourceTotal = 3,
            matchedTotal = 3,
        )
        val continuation = adapterReturning {
            runtimeObservationPageEnvelope(continuationRequest, continuationBody)
        }.execute(continuationRequest).listRuntimeObservations

        assertEquals(owner, continuation.owner)
        assertEquals(1, continuation.observationsCount)
        assertTrue(continuation.nextPageToken.isEmpty())
    }

    @Test
    fun `runtime observation page request validation fails closed before Core`() {
        val owner = runtimeObservationOwner()
        val invalidMinimum = testCoreStateVersionProto(GENERATION)
            .toBuilder()
            .clearGeneration()
            .build()
        val invalidRequests = listOf(
            "list_runtime_observations.page" to
                ListRuntimeObservationsRequest.getDefaultInstance(),
            "list_runtime_observations.start.owner" to
                ListRuntimeObservationsRequest.newBuilder()
                    .setStart(ListRuntimeObservationsStart.getDefaultInstance())
                    .build(),
            "list_runtime_observations.start.page_size" to
                ListRuntimeObservationsRequest.newBuilder()
                    .setStart(
                        ListRuntimeObservationsStart.newBuilder()
                            .setOwner(owner)
                            .setPageSize(-1),
                    )
                    .build(),
            "list_runtime_observations.start.page_size" to
                ListRuntimeObservationsRequest.newBuilder()
                    .setStart(
                        ListRuntimeObservationsStart.newBuilder()
                            .setOwner(owner)
                            .setPageSize(33),
                    )
                    .build(),
            "list_runtime_observations.start.minimum_state_version" to
                ListRuntimeObservationsRequest.newBuilder()
                    .setStart(
                        ListRuntimeObservationsStart.newBuilder()
                            .setOwner(owner)
                            .setMinimumStateVersion(invalidMinimum),
                    )
                    .build(),
        )
        invalidRequests.forEachIndexed { index, (expectedField, body) ->
            val request = runtimeObservationPageEnvelope(
                "runtime-page-invalid-$index",
                body,
            )
            val wireRequest = RequestEnvelope.parseFrom(request.toByteArray())
            val failure = operationFailure {
                adapterReturning { error("invalid request crossed the Android boundary") }
                    .execute(wireRequest)
            }
            assertEquals(ErrorCode.ERROR_CODE_INVALID_ARGUMENT, failure.code)
            assertEquals(ErrorOrigin.ERROR_ORIGIN_TRANSPORT, failure.origin)
            assertEquals(expectedField, failure.violations.single().field)
        }

        val tokenFailure = operationFailure {
            adapterReturning { error("invalid token crossed the Android boundary") }.execute(
                runtimeObservationPageEnvelope(
                    "runtime-page-token-invalid",
                    ListRuntimeObservationsRequest.newBuilder()
                        .setPageToken(" forged-token ")
                        .build(),
                ),
            )
        }
        assertEquals(ErrorCode.ERROR_CODE_CONFLICT, tokenFailure.code)
        assertEquals(ErrorOrigin.ERROR_ORIGIN_TRANSPORT, tokenFailure.origin)
        assertTrue(tokenFailure.retryable)
        assertEquals(
            "list_runtime_observations.page_token",
            tokenFailure.violations.single().field,
        )
    }

    @Test
    fun `runtime observation page response validation rejects owner metadata and record drift`() {
        val owner = runtimeObservationOwner()
        val request = runtimeObservationPageEnvelope(
            "runtime-observations-response-invalid",
            ListRuntimeObservationsRequest.newBuilder()
                .setStart(
                    ListRuntimeObservationsStart.newBuilder()
                        .setOwner(owner)
                        .setPageSize(2)
                        .setMinimumStateVersion(testCoreStateVersionProto(GENERATION)),
                )
                .build(),
        )
        val newer = runtimeObservation(
            owner = owner,
            id = "newer",
            observedUnixSeconds = 20,
            producerKind =
            RuntimeEvidenceProducerKind.RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR,
            producerIdentity = 1,
        )
        val older = runtimeObservation(
            owner = owner,
            id = "older",
            observedUnixSeconds = 19,
            producerKind =
            RuntimeEvidenceProducerKind.RUNTIME_EVIDENCE_PRODUCER_KIND_AUTOMATIC_PROBE,
            producerIdentity = 2,
        )
        val valid = runtimeObservationPageResponse(
            owner = owner,
            observations = listOf(newer, older),
            sourceTotal = 2,
            matchedTotal = 2,
        )

        val wrongOwner = valid.toBuilder()
            .setOwner(
                owner.toBuilder().setTunnelSession(
                    owner.tunnelSession.toBuilder()
                        .setRevision(owner.tunnelSession.revision + 1),
                ),
            )
            .build()
        val staleVersion = valid.toBuilder()
            .setStateVersion(testCoreStateVersionProto(GENERATION - 1))
            .build()
        val badMetadata = valid.toBuilder()
            .setSnapshotId("not-a-snapshot")
            .build()
        val badToken = valid.toBuilder()
            .setSourceTotal(3)
            .setMatchedTotal(3)
            .setNextPageToken("not-a-token")
            .build()
        val terminalToken = valid.toBuilder()
            .setNextPageToken(runtimeObservationPageToken("c"))
            .build()
        val wrongRecordOwner = valid.toBuilder()
            .setObservations(
                0,
                newer.toBuilder()
                    .setProvenance(
                        newer.provenance.toBuilder().setTunnelSession(
                            owner.tunnelSession.toBuilder()
                                .setRevision(owner.tunnelSession.revision + 1),
                        ),
                    ),
            )
            .build()
        val duplicate = valid.toBuilder()
            .setObservations(1, newer)
            .build()
        val wrongOrder = valid.toBuilder()
            .setObservations(0, older)
            .setObservations(1, newer)
            .build()
        val negativeCounter = valid.toBuilder()
            .setObservations(0, newer.toBuilder().setUploadBytes(-1))
            .build()
        val tooMany = valid.toBuilder()
            .addObservations(
                runtimeObservation(
                    owner = owner,
                    id = "third",
                    observedUnixSeconds = 18,
                    producerKind =
                    RuntimeEvidenceProducerKind.RUNTIME_EVIDENCE_PRODUCER_KIND_MANUAL_PROBE,
                    producerIdentity = 3,
                ),
            )
            .setSourceTotal(3)
            .setMatchedTotal(3)
            .build()

        val cases = listOf(
            "list_runtime_observations.owner" to wrongOwner,
            "list_runtime_observations.state_version" to
                valid.toBuilder().clearStateVersion().build(),
            "list_runtime_observations.state_version" to staleVersion,
            "list_runtime_observations" to badMetadata,
            "list_runtime_observations" to
                valid.toBuilder().setMatchedTotal(3).build(),
            "list_runtime_observations" to
                valid.toBuilder()
                    .setSourceTotal(-1)
                    .setMatchedTotal(-1)
                    .build(),
            "list_runtime_observations" to tooMany,
            "list_runtime_observations.next_page_token" to badToken,
            "list_runtime_observations.next_page_token" to terminalToken,
            "list_runtime_observations.observations[0]" to wrongRecordOwner,
            "list_runtime_observations.observations[1]" to duplicate,
            "list_runtime_observations.observations" to wrongOrder,
            "list_runtime_observations.observations[0]" to negativeCounter,
        )
        cases.forEachIndexed { index, (expectedField, body) ->
            val caseRequest = request.toBuilder()
                .setRequestId("runtime-observations-response-invalid-$index")
                .build()
            val failure = providerFailure {
                adapterReturning {
                    runtimeObservationPageEnvelope(caseRequest, body)
                }.execute(caseRequest)
            }
            assertEquals(expectedField, failure.field)
        }
    }

    @Test
    fun `runtime metric and change pages accept canonical numeric ordering`() {
        val owner = runtimeObservationOwner()
        val metricRequest = runtimeMetricSamplePageEnvelope(
            "runtime-metric-samples-valid",
            ListRuntimeMetricSamplesRequest.newBuilder()
                .setStart(
                    ListRuntimeMetricSamplesStart.newBuilder()
                        .setOwner(owner)
                        .setPageSize(2)
                        .setMinimumStateVersion(testCoreStateVersionProto(GENERATION)),
                )
                .build(),
        )
        val metricBody = runtimeMetricSamplePageResponse(
            owner = owner,
            samples = listOf(
                runtimeMetricSample(
                    owner = owner,
                    id = "metric-stable",
                    recordedUnixSeconds = 20,
                    producerGeneration = 2,
                ),
                runtimeMetricSample(
                    owner = owner,
                    id = "metric-stable",
                    recordedUnixSeconds = 20,
                    producerGeneration = 10,
                ),
            ),
            sourceTotal = 2,
            matchedTotal = 2,
        )

        val metrics = adapterReturning {
            runtimeMetricSamplePageEnvelope(metricRequest, metricBody)
        }.execute(metricRequest).listRuntimeMetricSamples

        assertEquals(listOf(2L, 10L), metrics.samplesList.map { it.provenance.producer.generation })

        val changeRequest = runtimeChangePageEnvelope(
            "runtime-changes-valid",
            ListRuntimeChangesRequest.newBuilder()
                .setStart(
                    ListRuntimeChangesStart.newBuilder()
                        .setProfileId(PROFILE_ID)
                        .setPageSize(2)
                        .setMinimumStateVersion(testCoreStateVersionProto(GENERATION)),
                )
                .build(),
        )
        val changeBody = runtimeChangePageResponse(
            profileID = PROFILE_ID,
            changes = listOf(
                runtimeChange(PROFILE_ID, "change-a", 20),
                runtimeChange(PROFILE_ID, "change-b", 20),
            ),
            sourceTotal = 2,
        )

        val changes = adapterReturning {
            runtimeChangePageEnvelope(changeRequest, changeBody)
        }.execute(changeRequest).listRuntimeChanges

        assertEquals(listOf("change-a", "change-b"), changes.changesList.map { it.id })
    }

    @Test
    fun `runtime metric and change page requests reject malformed unsigned bounds`() {
        val owner = runtimeObservationOwner()
        val cases = listOf(
            Triple(
                "list_runtime_metric_samples.page",
                runtimeMetricSamplePageEnvelope(
                    "metric-page-missing",
                    ListRuntimeMetricSamplesRequest.getDefaultInstance(),
                ),
                ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
            ),
            Triple(
                "list_runtime_metric_samples.start.page_size",
                runtimeMetricSamplePageEnvelope(
                    "metric-page-negative",
                    ListRuntimeMetricSamplesRequest.newBuilder()
                        .setStart(
                            ListRuntimeMetricSamplesStart.newBuilder()
                                .setOwner(owner)
                                .setPageSize(-1),
                        )
                        .build(),
                ),
                ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
            ),
            Triple(
                "list_runtime_metric_samples.start.page_size",
                runtimeMetricSamplePageEnvelope(
                    "metric-page-large",
                    ListRuntimeMetricSamplesRequest.newBuilder()
                        .setStart(
                            ListRuntimeMetricSamplesStart.newBuilder()
                                .setOwner(owner)
                                .setPageSize(33),
                        )
                        .build(),
                ),
                ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
            ),
            Triple(
                "list_runtime_metric_samples.page_token",
                runtimeMetricSamplePageEnvelope(
                    "metric-page-token",
                    ListRuntimeMetricSamplesRequest.newBuilder()
                        .setPageToken("forged")
                        .build(),
                ),
                ErrorCode.ERROR_CODE_CONFLICT,
            ),
            Triple(
                "list_runtime_changes.page",
                runtimeChangePageEnvelope(
                    "change-page-missing",
                    ListRuntimeChangesRequest.getDefaultInstance(),
                ),
                ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
            ),
            Triple(
                "list_runtime_changes.start.profile_id",
                runtimeChangePageEnvelope(
                    "change-page-profile",
                    ListRuntimeChangesRequest.newBuilder()
                        .setStart(
                            ListRuntimeChangesStart.newBuilder()
                                .setProfileId(" "),
                        )
                        .build(),
                ),
                ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
            ),
            Triple(
                "list_runtime_changes.start.page_size",
                runtimeChangePageEnvelope(
                    "change-page-negative",
                    ListRuntimeChangesRequest.newBuilder()
                        .setStart(
                            ListRuntimeChangesStart.newBuilder()
                                .setProfileId(PROFILE_ID)
                                .setPageSize(-1),
                        )
                        .build(),
                ),
                ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
            ),
            Triple(
                "list_runtime_changes.start.page_size",
                runtimeChangePageEnvelope(
                    "change-page-large",
                    ListRuntimeChangesRequest.newBuilder()
                        .setStart(
                            ListRuntimeChangesStart.newBuilder()
                                .setProfileId(PROFILE_ID)
                                .setPageSize(33),
                        )
                        .build(),
                ),
                ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
            ),
            Triple(
                "list_runtime_changes.page_token",
                runtimeChangePageEnvelope(
                    "change-page-token",
                    ListRuntimeChangesRequest.newBuilder()
                        .setPageToken("forged")
                        .build(),
                ),
                ErrorCode.ERROR_CODE_CONFLICT,
            ),
        )

        cases.forEach { (expectedField, request, expectedCode) ->
            val wireRequest = RequestEnvelope.parseFrom(request.toByteArray())
            val failure = operationFailure {
                adapterReturning { error("invalid request crossed Android boundary") }
                    .execute(wireRequest)
            }
            assertEquals(expectedCode, failure.code)
            assertEquals(ErrorOrigin.ERROR_ORIGIN_TRANSPORT, failure.origin)
            assertEquals(expectedField, failure.violations.single().field)
        }
    }

    @Test
    fun `runtime metric and change page responses reject drift duplicates and signed totals`() {
        val owner = runtimeObservationOwner()
        val metricRequest = runtimeMetricSamplePageEnvelope(
            "runtime-metric-response-invalid",
            ListRuntimeMetricSamplesRequest.newBuilder()
                .setStart(
                    ListRuntimeMetricSamplesStart.newBuilder()
                        .setOwner(owner)
                        .setPageSize(2)
                        .setMinimumStateVersion(testCoreStateVersionProto(GENERATION)),
                )
                .build(),
        )
        val metricGeneration2 = runtimeMetricSample(
            owner = owner,
            id = "metric-stable",
            recordedUnixSeconds = 20,
            producerGeneration = 2,
        )
        val metricGeneration10 = runtimeMetricSample(
            owner = owner,
            id = "metric-stable",
            recordedUnixSeconds = 20,
            producerGeneration = 10,
        )
        val validMetric = runtimeMetricSamplePageResponse(
            owner = owner,
            samples = listOf(metricGeneration2, metricGeneration10),
            sourceTotal = 2,
            matchedTotal = 2,
        )
        val metricCases = listOf(
            "list_runtime_metric_samples.owner" to
                validMetric.toBuilder()
                    .setOwner(owner.toBuilder().setProfileId("profile-other"))
                    .build(),
            "list_runtime_metric_samples" to
                validMetric.toBuilder()
                    .setSourceTotal(-1)
                    .setMatchedTotal(-1)
                    .build(),
            "list_runtime_metric_samples.samples[1]" to
                validMetric.toBuilder()
                    .setSamples(1, metricGeneration2)
                    .build(),
            "list_runtime_metric_samples.samples" to
                validMetric.toBuilder()
                    .setSamples(0, metricGeneration10)
                    .setSamples(1, metricGeneration2)
                    .build(),
            "list_runtime_metric_samples.samples[0]" to
                validMetric.toBuilder()
                    .setSamples(
                        0,
                        runtimeMetricSample(
                            owner = owner,
                            id = "startup-sample",
                            recordedUnixSeconds = 20,
                            producerGeneration = 1,
                            producerKind =
                            RuntimeEvidenceProducerKind
                                .RUNTIME_EVIDENCE_PRODUCER_KIND_STARTUP_SELF_TEST,
                        ),
                    )
                    .build(),
        )
        metricCases.forEachIndexed { index, (expectedField, body) ->
            val request = metricRequest.toBuilder()
                .setRequestId("runtime-metric-response-invalid-$index")
                .build()
            val failure = providerFailure {
                adapterReturning {
                    runtimeMetricSamplePageEnvelope(request, body)
                }.execute(request)
            }
            assertEquals(expectedField, failure.field)
        }

        val changeRequest = runtimeChangePageEnvelope(
            "runtime-change-response-invalid",
            ListRuntimeChangesRequest.newBuilder()
                .setStart(
                    ListRuntimeChangesStart.newBuilder()
                        .setProfileId(PROFILE_ID)
                        .setPageSize(2)
                        .setMinimumStateVersion(testCoreStateVersionProto(GENERATION)),
                )
                .build(),
        )
        val changeA = runtimeChange(PROFILE_ID, "change-a", 20)
        val changeB = runtimeChange(PROFILE_ID, "change-b", 20)
        val validChange = runtimeChangePageResponse(
            profileID = PROFILE_ID,
            changes = listOf(changeA, changeB),
            sourceTotal = 2,
        )
        val changeCases = listOf(
            "list_runtime_changes.profile_id" to
                validChange.toBuilder().setProfileId("profile-other").build(),
            "list_runtime_changes" to
                validChange.toBuilder().setSourceTotal(-1).build(),
            "list_runtime_changes.changes[0]" to
                validChange.toBuilder()
                    .setChanges(0, changeA.toBuilder().setId("bad change id"))
                    .build(),
            "list_runtime_changes.changes[0]" to
                validChange.toBuilder()
                    .setChanges(
                        0,
                        changeA.toBuilder().setPreviousRuntimePolicy(
                            RuntimePolicy.newBuilder()
                                .setProfileId("profile-other")
                                .setEnabled(true)
                                .addCandidatePaths(
                                    PathRef.newBuilder().setType(PathType.PATH_TYPE_DIRECT),
                                )
                                .setStrategy(RuntimeStrategy.RUNTIME_STRATEGY_BALANCED),
                        ),
                    )
                    .build(),
            "list_runtime_changes.changes[0].previous_metric_samples[0]" to
                validChange.toBuilder()
                    .setChanges(
                        0,
                        changeA.toBuilder().addPreviousMetricSamples(
                            runtimeMetricSample(
                                owner = owner,
                                id = "rollback-startup",
                                recordedUnixSeconds = 19,
                                producerGeneration = 1,
                                producerKind =
                                RuntimeEvidenceProducerKind
                                    .RUNTIME_EVIDENCE_PRODUCER_KIND_STARTUP_SELF_TEST,
                            ),
                        ),
                    )
                    .build(),
            "list_runtime_changes.changes[1]" to
                validChange.toBuilder().setChanges(1, changeA).build(),
            "list_runtime_changes.changes" to
                validChange.toBuilder()
                    .setChanges(0, changeB)
                    .setChanges(1, changeA)
                    .build(),
        )
        changeCases.forEachIndexed { index, (expectedField, body) ->
            val request = changeRequest.toBuilder()
                .setRequestId("runtime-change-response-invalid-$index")
                .build()
            val failure = providerFailure {
                adapterReturning {
                    runtimeChangePageEnvelope(request, body)
                }.execute(request)
            }
            assertEquals(expectedField, failure.field)
        }
    }

    @Test
    fun `dispatcher routes all twenty two public typed Core operations to the binary provider`() {
        val routed = mutableListOf<ExecuteRequest.OperationCase>()
        val runtime = object : AndroidControlV1CoreRuntimeOperations {
            override fun execute(request: RequestEnvelope): ExecuteResponse {
                routed += request.execute.operationCase
                return coreSuccess(request).execute
            }
        }
        val dispatcher = AndroidControlV1Dispatcher(
            providers = AndroidControlV1ReadProviders(
                uiPreferences = AndroidUiPreferencesProvider { error("unused") },
                notificationPermission = AndroidNotificationPermissionStatusProvider { error("unused") },
                tunnelStatus = AndroidTunnelStatusProvider { error("unused") },
                coreRuntimeOperations = runtime,
            ),
            hostInfo = AndroidControlV1HostInfo("android-test", "core-test", 11),
            nowMs = { NOW },
        )
        val negotiated = RequestEnvelope.newBuilder()
            .setProtocolVersion(1)
            .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
            .setRequestId("runtime-negotiate")
            .setNegotiate(
                NegotiateRequest.newBuilder()
                    .addSupportedProtocolVersions(1)
                    .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
                    .setClientName("runtime-test")
                    .setClientVersion("1")
                    .setPlatform(Platform.PLATFORM_ANDROID),
            )
            .build()
        assertEquals(
            ResponseEnvelope.ResponseCase.NEGOTIATE,
            ResponseEnvelope.parseFrom(dispatcher.exchange(negotiated.toByteArray())).responseCase,
        )

        coreRequests().forEachIndexed { index, execute ->
            val response = ResponseEnvelope.parseFrom(
                dispatcher.exchange(requestEnvelope("route-$index", execute).toByteArray()),
            )
            assertEquals(ResponseEnvelope.ResponseCase.EXECUTE, response.responseCase)
            assertEquals(execute.operationCase.number, response.execute.resultCase.number)
        }

        assertEquals(coreRequests().map { it.operationCase }, routed)
    }

    @Test
    fun `Core response correlation and committed identity fail closed`() {
        val read = requestEnvelope("correlation-read", runtimeRequests().first())
        val mutation = requestEnvelope(
            "correlation-write",
            runtimeRequests().first {
                it.operationCase == ExecuteRequest.OperationCase.UPSERT_RUNTIME_POLICY
            },
        )
        val cases = listOf<Pair<String, (RequestEnvelope) -> ResponseEnvelope>>(
            "request_id" to { request -> coreSuccess(request).toBuilder().setRequestId("wrong").build() },
            "protocol_version" to { request -> coreSuccess(request).toBuilder().setProtocolVersion(2).build() },
            "schema_fingerprint" to { request ->
                coreSuccess(request).toBuilder().setSchemaFingerprint("sha256:${"0".repeat(64)}").build()
            },
            "trace_context" to { request -> coreSuccess(request).toBuilder().clearTraceContext().build() },
            "execute.result" to { request -> coreSuccess(mutation).toBuilder().setRequestId(request.requestId).build() },
            "get_runtime_config.profile_id" to { request ->
                coreSuccess(request).toBuilder().setExecute(
                    coreSuccess(request).execute.toBuilder().setGetRuntimeConfig(
                        coreSuccess(request).execute.getRuntimeConfig.toBuilder().setProfileId("wrong"),
                    ),
                ).build()
            },
            "get_runtime_config.state_version" to { request ->
                coreSuccess(request).toBuilder().setExecute(
                    coreSuccess(request).execute.toBuilder().setGetRuntimeConfig(
                        coreSuccess(request).execute.getRuntimeConfig.toBuilder().clearStateVersion(),
                    ),
                ).build()
            },
        )
        cases.forEach { (expectedField, response) ->
            val adapter = adapterReturning { response(read) }
            val failure = providerFailure { adapter.execute(read) }
            assertEquals(expectedField, failure.field)
        }

        val wrongRef = coreSuccess(mutation).toBuilder().setExecute(
            coreSuccess(mutation).execute.toBuilder().setUpsertRuntimePolicy(
                coreSuccess(mutation).execute.upsertRuntimePolicy.toBuilder().setMutation(
                    coreSuccess(mutation).execute.upsertRuntimePolicy.mutation.toBuilder()
                        .setRef(mutation.mutationRef.toBuilder().setLogicalId("m1:1:2:${"2".repeat(32)}")),
                ),
            ),
        ).build()
        assertEquals(
            "upsert_runtime_policy.mutation.ref",
            providerFailure { adapterReturning { wrongRef }.execute(mutation) }.field,
        )
        val wrongProfile = coreSuccess(mutation).toBuilder().setExecute(
            coreSuccess(mutation).execute.toBuilder().setUpsertRuntimePolicy(
                coreSuccess(mutation).execute.upsertRuntimePolicy.toBuilder().setProfileId("wrong"),
            ),
        ).build()
        assertEquals(
            "upsert_runtime_policy.profile_id",
            providerFailure { adapterReturning { wrongProfile }.execute(mutation) }.field,
        )
        val zeroGeneration = coreSuccess(mutation).toBuilder().setExecute(
            coreSuccess(mutation).execute.toBuilder().setUpsertRuntimePolicy(
                coreSuccess(mutation).execute.upsertRuntimePolicy.toBuilder().setMutation(
                    coreSuccess(mutation).execute.upsertRuntimePolicy.mutation.toBuilder()
                        .setStateVersion(
                            testCoreStateVersionProto(GENERATION).toBuilder().clearGeneration(),
                        ),
                ),
            ),
        ).build()
        assertEquals(
            "upsert_runtime_policy.mutation.state_version",
            providerFailure { adapterReturning { zeroGeneration }.execute(mutation) }.field,
        )
    }

    @Test
    fun `profile content read preserves the exact hash size and StateVersion fence`() {
        val execute = coreRequests().single {
            it.operationCase == ExecuteRequest.OperationCase.GET_PROFILE_CONTENT
        }
        val request = requestEnvelope("profile-content", execute)
        val valid = adapterReturning { raw ->
            coreSuccess(RequestEnvelope.parseFrom(raw))
        }.execute(request).getProfileContent

        assertEquals(PROFILE_ID, valid.profileId)
        assertEquals(PROFILE_CONTENT, valid.content)
        assertEquals(PROFILE_CONTENT_SHA256, valid.contentSha256)
        assertEquals(PROFILE_CONTENT.toByteArray().size.toLong(), valid.contentSizeBytes)
        assertTrue(valid.hasStateVersion())

        val wrongSize = coreSuccess(request).toBuilder().setExecute(
            coreSuccess(request).execute.toBuilder().setGetProfileContent(
                valid.toBuilder().setContentSizeBytes(1L),
            ),
        ).build()
        assertEquals(
            "get_profile_content",
            providerFailure { adapterReturning { wrongSize }.execute(request) }.field,
        )

        val missingVersion = coreSuccess(request).toBuilder().setExecute(
            coreSuccess(request).execute.toBuilder().setGetProfileContent(
                valid.toBuilder().clearStateVersion(),
            ),
        ).build()
        assertEquals(
            "get_profile_content.state_version",
            providerFailure { adapterReturning { missingVersion }.execute(request) }.field,
        )
    }

    @Test
    fun `profile detail read validates request and response identity hash and StateVersion fences`() {
        val execute = coreRequests().single {
            it.operationCase == ExecuteRequest.OperationCase.GET_PROFILE_DETAIL
        }
        val request = requestEnvelope("profile-detail", execute)
        val valid = adapterReturning { raw ->
            coreSuccess(RequestEnvelope.parseFrom(raw))
        }.execute(request).getProfileDetail

        assertEquals(PROFILE_ID, valid.profile.id)
        assertEquals(PROFILE_CONTENT_SHA256, valid.profile.contentSha256)
        assertEquals(1L, valid.updatedUnixSeconds)
        assertEquals(GENERATION, valid.stateVersion.generation)

        val invalidRequests = mapOf(
            "get_profile_detail.profile_id" to
                execute.getProfileDetail.toBuilder().setProfileId(" $PROFILE_ID"),
            "get_profile_detail.expected_content_sha256" to
                execute.getProfileDetail.toBuilder().setExpectedContentSha256("invalid"),
            "get_profile_detail.minimum_state_version" to
                execute.getProfileDetail.toBuilder().setMinimumStateVersion(
                    testCoreStateVersionProto(GENERATION).toBuilder().setLineage("invalid"),
                ),
        )
        invalidRequests.forEach { (field, detailRequest) ->
            val invalid = requestEnvelope(
                "profile-detail-invalid-${field.substringAfterLast('.')}",
                execute.toBuilder().setGetProfileDetail(detailRequest).build(),
            )
            assertEquals(
                field,
                operationFailure {
                    adapterReturning { raw ->
                        coreSuccess(RequestEnvelope.parseFrom(raw))
                    }.execute(invalid)
                }.violations.single().field,
            )
        }

        val wrongProfile = coreSuccess(request).toBuilder().setExecute(
            coreSuccess(request).execute.toBuilder().setGetProfileDetail(
                valid.toBuilder().setProfile(
                    valid.profile.toBuilder().setId("profile-other"),
                ),
            ),
        ).build()
        assertEquals(
            "get_profile_detail.profile.id",
            providerFailure { adapterReturning { wrongProfile }.execute(request) }.field,
        )

        val missingProfile = coreSuccess(request).toBuilder().setExecute(
            coreSuccess(request).execute.toBuilder().setGetProfileDetail(
                valid.toBuilder().clearProfile(),
            ),
        ).build()
        assertEquals(
            "get_profile_detail.profile",
            providerFailure { adapterReturning { missingProfile }.execute(request) }.field,
        )

        val wrongHash = coreSuccess(request).toBuilder().setExecute(
            coreSuccess(request).execute.toBuilder().setGetProfileDetail(
                valid.toBuilder().setProfile(
                    valid.profile.toBuilder().setContentSha256("sha256:${"a".repeat(64)}"),
                ),
            ),
        ).build()
        assertEquals(
            "get_profile_detail.profile.content_sha256",
            providerFailure { adapterReturning { wrongHash }.execute(request) }.field,
        )

        val tooOld = coreSuccess(request).toBuilder().setExecute(
            coreSuccess(request).execute.toBuilder().setGetProfileDetail(
                valid.toBuilder().setStateVersion(
                    testCoreStateVersionProto(GENERATION - 1),
                ),
            ),
        ).build()
        assertEquals(
            "get_profile_detail.state_version",
            providerFailure { adapterReturning { tooOld }.execute(request) }.field,
        )

        val negativeUpdate = coreSuccess(request).toBuilder().setExecute(
            coreSuccess(request).execute.toBuilder().setGetProfileDetail(
                valid.toBuilder().setUpdatedUnixSeconds(-1),
            ),
        ).build()
        assertEquals(
            "get_profile_detail.updated_unix_seconds",
            providerFailure { adapterReturning { negativeUpdate }.execute(request) }.field,
        )

        val missingVersion = coreSuccess(request).toBuilder().setExecute(
            coreSuccess(request).execute.toBuilder().setGetProfileDetail(
                valid.toBuilder().clearStateVersion(),
            ),
        ).build()
        assertEquals(
            "get_profile_detail.state_version",
            providerFailure { adapterReturning { missingVersion }.execute(request) }.field,
        )
    }

    @Test
    fun `tunnel artifact compile metadata is retained and validated`() {
        val execute = runtimeRequests().first {
            it.operationCase == ExecuteRequest.OperationCase.PREPARE_TUNNEL_ARTIFACT
        }
        val request = requestEnvelope("artifact-metadata", execute)
        val valid = adapterReturning { raw ->
            coreSuccess(RequestEnvelope.parseFrom(raw))
        }.execute(request).prepareTunnelArtifact

        assertEquals(listOf("runtime fallback applied"), valid.warningsList)
        assertEquals("overlay", valid.runtimeRulesAppliedList.single().source)
        assertEquals(PathType.PATH_TYPE_DIRECT, valid.runtimeRulesAppliedList.single().path.type)

        val blankWarning = coreSuccess(request).toBuilder().setExecute(
            coreSuccess(request).execute.toBuilder().setPrepareTunnelArtifact(
                coreSuccess(request).execute.prepareTunnelArtifact.toBuilder().addWarnings(""),
            ),
        ).build()
        assertEquals(
            "prepare_tunnel_artifact.warnings",
            providerFailure { adapterReturning { blankWarning }.execute(request) }.field,
        )

        val missingPath = coreSuccess(request).toBuilder().setExecute(
            coreSuccess(request).execute.toBuilder().setPrepareTunnelArtifact(
                coreSuccess(request).execute.prepareTunnelArtifact.toBuilder().setRuntimeRulesApplied(
                    0,
                    coreSuccess(request).execute.prepareTunnelArtifact.runtimeRulesAppliedList
                        .single()
                        .toBuilder()
                        .clearPath(),
                ),
            ),
        ).build()
        assertEquals(
            "prepare_tunnel_artifact.runtime_rules_applied[0]",
            providerFailure { adapterReturning { missingPath }.execute(request) }.field,
        )
    }

    @Test
    fun `tunnel artifact request requires the exact Android execution capability before forwarding`() {
        val valid = runtimeRequests().first {
            it.operationCase == ExecuteRequest.OperationCase.PREPARE_TUNNEL_ARTIFACT
        }.prepareTunnelArtifact
        val invalidRequests = listOf(
            valid.toBuilder().clearHostExecutionCapability().build(),
            valid.toBuilder()
                .setHostExecutionCapability(
                    AndroidTunnelArtifactHostExecutionCapabilityProvider.capability
                        .toBuilder()
                        .setRevision(
                            AndroidTunnelArtifactHostExecutionCapabilityProvider.capability.revision +
                                1,
                        ),
                )
                .build(),
        )
        var forwarded = 0
        val adapter = AndroidCoreControlV1RuntimeOperations(
            ensureCoreInitialized = {},
            executeCoreControlV1 = {
                forwarded += 1
                error("invalid artifact request crossed the Core boundary")
            },
            onCommittedRuntimeMutation = {},
        )

        invalidRequests.forEachIndexed { index, artifact ->
            val failure = operationFailure {
                adapter.execute(
                    requestEnvelope(
                        "artifact-capability-invalid-$index",
                        ExecuteRequest.newBuilder().setPrepareTunnelArtifact(artifact).build(),
                    ),
                )
            }
            assertEquals(ErrorCode.ERROR_CODE_INVALID_ARGUMENT, failure.code)
            assertEquals(ErrorOrigin.ERROR_ORIGIN_TRANSPORT, failure.origin)
            assertEquals(
                "prepare_tunnel_artifact.host_execution_capability",
                failure.violations.single().field,
            )
        }
        assertEquals(0, forwarded)
    }

    @Test
    fun `profile artifact preview forwards exactly one canonical policy fence`() {
        val legacy = runtimeRequests().first {
            it.operationCase == ExecuteRequest.OperationCase.PREVIEW_PROFILE_ARTIFACT
        }.previewProfileArtifact
        val authoritative = legacy.toBuilder()
            .clearSmartRouting()
            .setExpectedPolicySha256("sha256:${"a".repeat(64)}")
            .build()
        var forwarded = 0
        val adapter = AndroidCoreControlV1RuntimeOperations(
            ensureCoreInitialized = {},
            executeCoreControlV1 = {
                forwarded += 1
                error("accepted preview reached Core")
            },
            onCommittedRuntimeMutation = {},
        )

        runCatching {
            adapter.execute(
                requestEnvelope(
                    "preview-policy-authoritative",
                    ExecuteRequest.newBuilder()
                        .setPreviewProfileArtifact(authoritative)
                        .build(),
                ),
            )
        }
        assertEquals(1, forwarded)

        val invalid = listOf(
            legacy.toBuilder().clearSmartRouting().build(),
            legacy.toBuilder()
                .setExpectedPolicySha256("sha256:${"b".repeat(64)}")
                .build(),
            legacy.toBuilder()
                .clearSmartRouting()
                .setExpectedPolicySha256("invalid")
                .build(),
        )
        invalid.forEachIndexed { index, preview ->
            val failure = operationFailure {
                adapter.execute(
                    requestEnvelope(
                        "preview-policy-invalid-$index",
                        ExecuteRequest.newBuilder()
                            .setPreviewProfileArtifact(preview)
                            .build(),
                    ),
                )
            }
            assertEquals(ErrorCode.ERROR_CODE_INVALID_ARGUMENT, failure.code)
            assertEquals(ErrorOrigin.ERROR_ORIGIN_TRANSPORT, failure.origin)
            assertEquals(
                "preview_profile_artifact.expected_policy_sha256",
                failure.violations.single().field,
            )
        }
        assertEquals(1, forwarded)
    }

    @Test
    fun `tunnel artifact response must exactly echo the requested execution capability`() {
        val execute = runtimeRequests().first {
            it.operationCase == ExecuteRequest.OperationCase.PREPARE_TUNNEL_ARTIFACT
        }
        val request = requestEnvelope("artifact-capability-echo", execute)
        val responses = listOf(
            coreSuccess(request).toBuilder().setExecute(
                coreSuccess(request).execute.toBuilder().setPrepareTunnelArtifact(
                    coreSuccess(request).execute.prepareTunnelArtifact.toBuilder()
                        .clearHostExecutionCapability(),
                ),
            ).build(),
            coreSuccess(request).toBuilder().setExecute(
                coreSuccess(request).execute.toBuilder().setPrepareTunnelArtifact(
                    coreSuccess(request).execute.prepareTunnelArtifact.toBuilder()
                        .setHostExecutionCapability(
                            AndroidTunnelArtifactHostExecutionCapabilityProvider.capability
                                .toBuilder()
                                .setRevision(
                                    AndroidTunnelArtifactHostExecutionCapabilityProvider.capability
                                        .revision + 1,
                                ),
                        ),
                ),
            ).build(),
        )

        responses.forEach { response ->
            assertEquals(
                "prepare_tunnel_artifact.host_execution_capability",
                providerFailure { adapterReturning { response }.execute(request) }.field,
            )
        }
    }

    @Test
    fun `tunnel artifact decision-cache deadline accepts zero and positive but rejects negative`() {
        val execute = runtimeRequests().first {
            it.operationCase == ExecuteRequest.OperationCase.PREPARE_TUNNEL_ARTIFACT
        }
        val request = requestEnvelope("artifact-deadline", execute)
        val zero = adapterReturning { raw ->
            coreSuccess(RequestEnvelope.parseFrom(raw))
        }.execute(request).prepareTunnelArtifact
        assertEquals(0L, zero.validUntilUnixSeconds)

        val positiveDeadline = 1_735_689_600L
        val positive = coreSuccess(request).toBuilder().setExecute(
            coreSuccess(request).execute.toBuilder().setPrepareTunnelArtifact(
                coreSuccess(request).execute.prepareTunnelArtifact.toBuilder()
                    .setValidUntilUnixSeconds(positiveDeadline),
            ),
        ).build()
        assertEquals(
            positiveDeadline,
            adapterReturning { positive }
                .execute(request)
                .prepareTunnelArtifact
                .validUntilUnixSeconds,
        )

        val negative = coreSuccess(request).toBuilder().setExecute(
            coreSuccess(request).execute.toBuilder().setPrepareTunnelArtifact(
                coreSuccess(request).execute.prepareTunnelArtifact.toBuilder()
                    .setValidUntilUnixSeconds(-1),
            ),
        ).build()
        assertEquals(
            "prepare_tunnel_artifact.valid_until_unix_seconds",
            providerFailure { adapterReturning { negative }.execute(request) }.field,
        )
    }

    @Test
    fun `typed Core errors survive the Android host without becoming platform failures`() {
        val request = requestEnvelope("core-error", runtimeRequests().first())
        val error = coreEnvelope(request).setError(
            StructuredError.newBuilder()
                .setCode(ErrorCode.ERROR_CODE_NOT_FOUND)
                .setOrigin(ErrorOrigin.ERROR_ORIGIN_CORE)
                .setMessage("runtime profile was not found")
                .setRetryable(false),
        ).build()
        val failure = operationFailure { adapterReturning { error }.execute(request) }

        assertEquals(ErrorCode.ERROR_CODE_NOT_FOUND, failure.code)
        assertEquals(ErrorOrigin.ERROR_ORIGIN_CORE, failure.origin)
        assertEquals("runtime profile was not found", failure.message)
    }

    @Test
    fun `committed runtime receipt is not released when durable apply staging fails`() {
        val request = requestEnvelope(
            "stage-failure",
            runtimeRequests().first {
                it.operationCase == ExecuteRequest.OperationCase.UPSERT_RUNTIME_POLICY
            },
        )
        val observed = mutableListOf<Throwable>()
        val adapter = AndroidCoreControlV1RuntimeOperations(
            ensureCoreInitialized = {},
            executeCoreControlV1 = { raw -> coreSuccess(RequestEnvelope.parseFrom(raw)).toByteArray() },
            onCommittedRuntimeMutation = { error("disk full") },
            onReconcileFailure = observed::add,
        )

        val failure = operationFailure { adapter.execute(request) }

        assertEquals(ErrorCode.ERROR_CODE_PERSISTENCE_FAILED, failure.code)
        assertEquals(ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST, failure.origin)
        assertTrue(failure.retryable)
        assertEquals("disk full", observed.single().message)
    }

    @Test
    fun `committed Core receipt preserves precise Host busy classification`() {
        val request = requestEnvelope(
            "stage-busy",
            runtimeRequests().first {
                it.operationCase == ExecuteRequest.OperationCase.UPSERT_RUNTIME_POLICY
            },
        )
        val expected = AndroidControlV1OperationException(
            code = ErrorCode.ERROR_CODE_UNAVAILABLE,
            origin = ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
            message = "Core committed, but another durable lifecycle owner is converging",
            retryable = true,
        )
        val adapter = AndroidCoreControlV1RuntimeOperations(
            ensureCoreInitialized = {},
            executeCoreControlV1 = { raw -> coreSuccess(RequestEnvelope.parseFrom(raw)).toByteArray() },
            onCommittedRuntimeMutation = { throw expected },
        )

        val failure = operationFailure { adapter.execute(request) }

        assertSame(expected, failure)
        assertEquals(ErrorCode.ERROR_CODE_UNAVAILABLE, failure.code)
        assertTrue(failure.message.contains("Core committed"))
    }

    private fun adapterReturning(
        response: (ByteArray) -> ResponseEnvelope,
    ): AndroidCoreControlV1RuntimeOperations = AndroidCoreControlV1RuntimeOperations(
        ensureCoreInitialized = {},
        executeCoreControlV1 = { raw -> response(raw).toByteArray() },
        onCommittedRuntimeMutation = {},
    )

    private fun coreSuccess(request: RequestEnvelope): ResponseEnvelope {
        val result = ExecuteResponse.newBuilder()
        when (request.execute.operationCase) {
            ExecuteRequest.OperationCase.IMPORT_PROFILE -> result.importProfile =
                ImportProfileResponse.newBuilder().setProfile(profile()).build()
            ExecuteRequest.OperationCase.LIST_PROFILES -> result.listProfiles =
                ListProfilesResponse.newBuilder()
                    .setActiveProfileId(PROFILE_ID)
                    .addProfiles(
                        profileSummary().toBuilder()
                            .setActive(true),
                    )
                    .setStateVersion(testCoreStateVersionProto(GENERATION))
                    .build()
            ExecuteRequest.OperationCase.GET_PROFILE_CONTENT -> result.getProfileContent =
                GetProfileContentResponse.newBuilder()
                    .setProfileId(PROFILE_ID)
                    .setContentSha256(PROFILE_CONTENT_SHA256)
                    .setContentSizeBytes(PROFILE_CONTENT.toByteArray().size.toLong())
                    .setContent(PROFILE_CONTENT)
                    .setStateVersion(testCoreStateVersionProto(GENERATION))
                    .build()
            ExecuteRequest.OperationCase.GET_PROFILE_DETAIL -> result.getProfileDetail =
                GetProfileDetailResponse.newBuilder()
                    .setProfile(profile())
                    .setUpdatedUnixSeconds(1)
                    .setStateVersion(testCoreStateVersionProto(GENERATION))
                    .build()
            ExecuteRequest.OperationCase.LIST_BUILT_IN_POLICIES -> result.listBuiltInPolicies =
                ListBuiltInPoliciesResponse.newBuilder()
                    .setProfileId(PROFILE_ID)
                    .setProfileContentSha256(PROFILE_CONTENT_SHA256)
                    .setStateVersion(testCoreStateVersionProto(GENERATION))
                    .setCatalogSha256("sha256:${"b".repeat(64)}")
                    .addPolicies(
                        BuiltInPolicyResolution.newBuilder()
                            .setRef(
                                BuiltInPolicyRef.newBuilder()
                                    .setId("direct-first-v1")
                                    .setVersion(1),
                            )
                            .setDisplayNameKey("policy.direct_first.name")
                            .setDescriptionKey("policy.direct_first.description")
                            .setIconKey("direct_first")
                            .setDisplayOrder(1)
                            .setCompatibility(
                                RoutingPolicyCompatibility
                                    .ROUTING_POLICY_COMPATIBILITY_NEEDS_PATH_SELECTION,
                            )
                            .addIssues(
                                RoutingPolicyIssue.newBuilder()
                                    .setCode("routing_policy.proxy_path_required")
                                    .setMessageKey("policy.issue.proxy_path_required")
                                    .setField("selected_proxy_path"),
                            )
                            .setRequiresProxyPathSelection(true),
                    )
                    .build()
            ExecuteRequest.OperationCase.PUT_PROFILE_CONTENT -> result.putProfileContent =
                PutProfileContentResponse.newBuilder()
                    .setLease(request.execute.putProfileContent.begin.lease)
                    .setState(PutProfileContentState.PUT_PROFILE_CONTENT_STATE_UPLOADING)
                    .setBytesReceived(0)
                    .setReplayed(false)
                    .build()
            ExecuteRequest.OperationCase.SAVE_PROFILE -> result.saveProfile =
                SaveProfileResponse.newBuilder()
                    .setProfileId(PROFILE_ID)
                    .setMutation(receipt(request.mutationRef))
                    .build()
            ExecuteRequest.OperationCase.ACTIVATE_PROFILE -> result.activateProfile =
                ActivateProfileResponse.newBuilder()
                    .setProfileId(PROFILE_ID)
                    .setMutation(receipt(request.mutationRef))
                    .build()
            ExecuteRequest.OperationCase.RENAME_PROFILE -> result.renameProfile =
                RenameProfileResponse.newBuilder()
                    .setProfileId(PROFILE_ID)
                    .setMutation(receipt(request.mutationRef))
                    .build()
            ExecuteRequest.OperationCase.DELETE_PROFILE -> result.deleteProfile =
                DeleteProfileResponse.newBuilder()
                    .setProfileId(PROFILE_ID)
                    .setMutation(receipt(request.mutationRef))
                    .build()
            ExecuteRequest.OperationCase.QUERY_MUTATION -> result.queryMutation =
                QueryMutationResponse.newBuilder()
                    .setReceipt(receipt(request.execute.queryMutation.ref))
                    .setCommittedProfileId(PROFILE_ID)
                    .build()
            ExecuteRequest.OperationCase.LIST_MUTATIONS -> result.listMutations =
                ListMutationsResponse.newBuilder()
                    .addMutations(receipt(journalRuntimeRef()))
                    .setDedupeFloorUnixMs(1)
                    .setSnapshotVersion(testCoreStateVersionProto(GENERATION))
                    .setSnapshotUnixMs(NOW)
                    .build()
            ExecuteRequest.OperationCase.GET_RUNTIME_CONFIG -> result.getRuntimeConfig =
                RuntimeConfigResponse.newBuilder()
                    .setProfileId(PROFILE_ID)
                    .setProfileContentSha256(PROFILE_CONTENT_SHA256)
                    .setConfigurationRevision(CONFIGURATION_REVISION)
                    .setStateVersion(testCoreStateVersionProto(GENERATION))
                    .build()
            ExecuteRequest.OperationCase.LIST_RUNTIME_OBSERVATIONS ->
                result.listRuntimeObservations = runtimeObservationPageResponse(
                    owner = request.execute.listRuntimeObservations.start.owner,
                    observations = listOf(
                        runtimeObservation(
                            owner = request.execute.listRuntimeObservations.start.owner,
                            id = "runtime-observation",
                            observedUnixSeconds = 20,
                            producerKind =
                            RuntimeEvidenceProducerKind
                                .RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR,
                            producerIdentity = 1,
                        ),
                    ),
                    sourceTotal = 1,
                    matchedTotal = 1,
                )
            ExecuteRequest.OperationCase.LIST_RUNTIME_METRIC_SAMPLES ->
                result.listRuntimeMetricSamples = runtimeMetricSamplePageResponse(
                    owner = request.execute.listRuntimeMetricSamples.start.owner,
                    samples = listOf(
                        runtimeMetricSample(
                            owner = request.execute.listRuntimeMetricSamples.start.owner,
                            id = "runtime-metric-sample",
                            recordedUnixSeconds = 20,
                            producerGeneration = 1,
                        ),
                    ),
                    sourceTotal = 1,
                    matchedTotal = 1,
                )
            ExecuteRequest.OperationCase.LIST_RUNTIME_CHANGES ->
                result.listRuntimeChanges = runtimeChangePageResponse(
                    profileID = request.execute.listRuntimeChanges.start.profileId,
                    changes = listOf(
                        runtimeChange(
                            profileID = request.execute.listRuntimeChanges.start.profileId,
                            id = "runtime-change",
                            createdUnixSeconds = 20,
                        ),
                    ),
                    sourceTotal = 1,
                )
            ExecuteRequest.OperationCase.PREPARE_TUNNEL_ARTIFACT -> {
                val config = "route:\n  auto_detect_interface: true\n"
                result.prepareTunnelArtifact = PrepareTunnelArtifactResponse.newBuilder()
                    .setProfileId(PROFILE_ID)
                    .setProfileContentSha256(PROFILE_CONTENT_SHA256)
                    .setConfigurationRevision(CONFIGURATION_REVISION)
                    .setSourceStateVersion(testCoreStateVersionProto(GENERATION))
                    .setTarget(TunnelArtifactTarget.TUNNEL_ARTIFACT_TARGET_MIHOMO)
                    .setConfigYaml(config)
                    .setConfigHash(AndroidTunnelSessionCanonicalPolicy.configHash(config))
                    .setHostExecutionCapability(
                        request.execute.prepareTunnelArtifact.hostExecutionCapability,
                    )
                    .addWarnings("runtime fallback applied")
                    .addRuntimeRulesApplied(
                        CompiledRuntimeRule.newBuilder()
                            .setSource("overlay")
                            .setSourceId("rule-1")
                            .setMatchKind("DOMAIN")
                            .setMatchValue("example.com")
                            .setPath(
                                PathRef.newBuilder()
                                    .setType(PathType.PATH_TYPE_DIRECT),
                            )
                            .setReason("fixed overlay"),
                    )
                    .build()
            }
            ExecuteRequest.OperationCase.PREVIEW_PROFILE_ARTIFACT -> {
                val preview = request.execute.previewProfileArtifact
                val config = "route:\n  auto_detect_interface: true\n"
                result.previewProfileArtifact = PreviewProfileArtifactResponse.newBuilder()
                    .setContentDescriptor(preview.contentDescriptor)
                    .setSourceStateVersion(testCoreStateVersionProto(GENERATION))
                    .setTarget(TunnelArtifactTarget.TUNNEL_ARTIFACT_TARGET_MIHOMO)
                    .setConfigYaml(config)
                    .setConfigHash(AndroidTunnelSessionCanonicalPolicy.configHash(config))
                    .setHostExecutionCapability(preview.hostExecutionCapability)
                    .setExecutionSummary(
                        TunnelArtifactExecutionSummary.newBuilder()
                            .setMihomo(MihomoExecutionSummary.getDefaultInstance()),
                    )
                    .build()
            }
            ExecuteRequest.OperationCase.UPSERT_RUNTIME_POLICY -> result.upsertRuntimePolicy = mutation(request)
            ExecuteRequest.OperationCase.UPSERT_RULE_OVERLAY -> result.upsertRuleOverlay = mutation(request)
            ExecuteRequest.OperationCase.DELETE_RULE_OVERLAY -> result.deleteRuleOverlay = mutation(request)
            ExecuteRequest.OperationCase.CLEAR_DECISION_CACHE -> result.clearDecisionCache = mutation(request)
            ExecuteRequest.OperationCase.RESTORE_DECISION_CACHE -> result.restoreDecisionCache = mutation(request)
            ExecuteRequest.OperationCase.CLEAR_RUNTIME_DIAGNOSTICS -> result.clearRuntimeDiagnostics = mutation(request)
            else -> error("unsupported test operation ${request.execute.operationCase}")
        }
        return coreEnvelope(request).setExecute(result).build()
    }

    private fun coreEnvelope(request: RequestEnvelope): ResponseEnvelope.Builder =
        ResponseEnvelope.newBuilder()
            .setProtocolVersion(1)
            .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
            .setRequestId(request.requestId)
            .setCompletedUnixMs(NOW)
            .setTraceContext(request.traceContext)

    private fun mutation(request: RequestEnvelope): RuntimeMutationResponse =
        RuntimeMutationResponse.newBuilder()
            .setProfileId(PROFILE_ID)
            .setMutation(receipt(request.mutationRef))
            .build()

    private fun receipt(ref: MutationRef): MutationReceipt = MutationReceipt.newBuilder()
        .setRef(ref)
        .setState(MutationState.MUTATION_STATE_COMMITTED)
        .setStateVersion(testCoreStateVersionProto(GENERATION))
        .setTerminalUnixMs(NOW)
        .build()

    private fun profile(): Profile = Profile.newBuilder()
        .setId(PROFILE_ID)
        .setSourceName("profile.yaml")
        .setEngine("mihomo")
        .setContentSizeBytes(PROFILE_CONTENT.toByteArray().size.toLong())
        .setContentSha256(PROFILE_CONTENT_SHA256)
        .build()

    private fun profileSummary(): ProfileSummary = ProfileSummary.newBuilder()
        .setId(PROFILE_ID)
        .setSourceName("profile.yaml")
        .setEngine("mihomo")
        .setImportedUnixSeconds(1)
        .setUpdatedUnixSeconds(1)
        .setContentSizeBytes(PROFILE_CONTENT.toByteArray().size.toLong())
        .setContentSha256(PROFILE_CONTENT_SHA256)
        .build()

    private fun coreRequests(): List<ExecuteRequest> = listOf(
        ExecuteRequest.newBuilder().setImportProfile(
            ImportProfileRequest.newBuilder()
                .setSourceName("profile.yaml")
                .setContentDescriptor(profileContentDescriptor()),
        ).build(),
        ExecuteRequest.newBuilder().setSaveProfile(
            SaveProfileRequest.newBuilder()
                .setSourceName("profile.yaml")
                .setContentDescriptor(profileContentDescriptor()),
        ).build(),
        ExecuteRequest.newBuilder().setListProfiles(ListProfilesRequest.getDefaultInstance()).build(),
        ExecuteRequest.newBuilder().setGetProfileContent(
            GetProfileContentRequest.newBuilder()
                .setProfileId(PROFILE_ID)
                .setExpectedContentSha256(PROFILE_CONTENT_SHA256),
        ).build(),
        ExecuteRequest.newBuilder().setGetProfileDetail(
            GetProfileDetailRequest.newBuilder()
                .setProfileId(PROFILE_ID)
                .setExpectedContentSha256(PROFILE_CONTENT_SHA256)
                .setMinimumStateVersion(testCoreStateVersionProto(GENERATION)),
        ).build(),
        ExecuteRequest.newBuilder().setListBuiltInPolicies(
            ListBuiltInPoliciesRequest.newBuilder()
                .setProfileId(PROFILE_ID)
                .setExpectedProfileContentSha256(PROFILE_CONTENT_SHA256)
                .setMinimumStateVersion(testCoreStateVersionProto(GENERATION)),
        ).build(),
        ExecuteRequest.newBuilder().setPutProfileContent(
            PutProfileContentRequest.newBuilder()
                .setBegin(
                    BeginPutProfileContentRequest.newBuilder()
                        .setLease(profileContentLease()),
                ),
        ).build(),
        ExecuteRequest.newBuilder().setActivateProfile(
            ActivateProfileRequest.newBuilder().setProfileId(PROFILE_ID),
        ).build(),
        ExecuteRequest.newBuilder().setRenameProfile(
            RenameProfileRequest.newBuilder().setProfileId(PROFILE_ID).setSourceName("renamed.yaml"),
        ).build(),
        ExecuteRequest.newBuilder().setDeleteProfile(
            DeleteProfileRequest.newBuilder().setProfileId(PROFILE_ID),
        ).build(),
    ) + runtimeRequests() + listOf(
        ExecuteRequest.newBuilder().setQueryMutation(
            QueryMutationRequest.newBuilder().setRef(journalRuntimeRef()),
        ).build(),
        ExecuteRequest.newBuilder().setListMutations(
            ListMutationsRequest.newBuilder().setPageSize(16),
        ).build(),
    )

    private fun profileContentDescriptor(): ProfileContentDescriptor =
        ProfileContentDescriptor.newBuilder()
            .setContentSizeBytes(PROFILE_CONTENT.toByteArray().size.toLong())
            .setContentSha256(PROFILE_CONTENT_SHA256)
            .build()

    private fun profileContentLease(): ProfileContentLease =
        ProfileContentLease.newBuilder()
            .setOpaqueToken(
                "pc1:$NOW:${NOW + 30L * 60L * 1_000L}:${"6".repeat(32)}",
            )
            .setDescriptor(profileContentDescriptor())
            .setCreatedUnixMs(NOW)
            .setExpiresUnixMs(NOW + 30L * 60L * 1_000L)
            .build()

    private fun journalRuntimeRef(): MutationRef = MutationRef.newBuilder()
        .setLogicalId("m1:1:2:${"2".repeat(32)}")
        .setOperation(Operation.OPERATION_UPSERT_RUNTIME_POLICY)
        .setPayloadFingerprint("sha256:${"a".repeat(64)}")
        .setCreatedUnixMs(1)
        .setExpiresUnixMs(2)
        .build()

    private fun runtimeRequests(): List<ExecuteRequest> = listOf(
        ExecuteRequest.newBuilder().setGetRuntimeConfig(
            RuntimeConfigRequest.newBuilder().setProfileId(PROFILE_ID),
        ).build(),
        ExecuteRequest.newBuilder().setListRuntimeObservations(
            ListRuntimeObservationsRequest.newBuilder()
                .setStart(
                    ListRuntimeObservationsStart.newBuilder()
                        .setOwner(runtimeObservationOwner())
                        .setPageSize(2)
                        .setMinimumStateVersion(
                            testCoreStateVersionProto(GENERATION),
                        ),
                ),
        ).build(),
        ExecuteRequest.newBuilder().setListRuntimeMetricSamples(
            ListRuntimeMetricSamplesRequest.newBuilder()
                .setStart(
                    ListRuntimeMetricSamplesStart.newBuilder()
                        .setOwner(runtimeObservationOwner())
                        .setPageSize(2)
                        .setMinimumStateVersion(
                            testCoreStateVersionProto(GENERATION),
                        ),
                ),
        ).build(),
        ExecuteRequest.newBuilder().setListRuntimeChanges(
            ListRuntimeChangesRequest.newBuilder()
                .setStart(
                    ListRuntimeChangesStart.newBuilder()
                        .setProfileId(PROFILE_ID)
                        .setPageSize(2)
                        .setMinimumStateVersion(
                            testCoreStateVersionProto(GENERATION),
                        ),
                ),
        ).build(),
        ExecuteRequest.newBuilder().setPrepareTunnelArtifact(
            PrepareTunnelArtifactRequest.newBuilder()
                .setProfileId(PROFILE_ID)
                .setMinimumStateVersion(testCoreStateVersionProto(GENERATION))
                .setTarget(TunnelArtifactTarget.TUNNEL_ARTIFACT_TARGET_MIHOMO)
                .setSmartRouting(true)
                .setHostExecutionCapability(
                    AndroidTunnelArtifactHostExecutionCapabilityProvider.capability,
                )
                .setClashApi(
                    TunnelArtifactClashAPI.newBuilder()
                        .setEnabled(true)
                        .setExternalController("127.0.0.1:39100"),
                ),
        ).build(),
        ExecuteRequest.newBuilder().setPreviewProfileArtifact(
            PreviewProfileArtifactRequest.newBuilder()
                .setSourceName("draft.yaml")
                .setContentDescriptor(profileContentDescriptor())
                .setMinimumStateVersion(testCoreStateVersionProto(GENERATION))
                .setTarget(TunnelArtifactTarget.TUNNEL_ARTIFACT_TARGET_MIHOMO)
                .setSmartRouting(false)
                .setHostExecutionCapability(
                    AndroidTunnelArtifactHostExecutionCapabilityProvider.capability,
                ),
        ).build(),
        ExecuteRequest.newBuilder().setUpsertRuntimePolicy(
            UpsertRuntimePolicyRequest.newBuilder().setProfileId(PROFILE_ID),
        ).build(),
        ExecuteRequest.newBuilder().setUpsertRuleOverlay(
            UpsertRuleOverlayRequest.newBuilder().setProfileId(PROFILE_ID),
        ).build(),
        ExecuteRequest.newBuilder().setDeleteRuleOverlay(
            DeleteRuleOverlayRequest.newBuilder().setProfileId(PROFILE_ID).setRuleId("rule-1"),
        ).build(),
        ExecuteRequest.newBuilder().setClearDecisionCache(
            ClearDecisionCacheRequest.newBuilder().setProfileId(PROFILE_ID),
        ).build(),
        ExecuteRequest.newBuilder().setRestoreDecisionCache(
            RestoreDecisionCacheRequest.newBuilder()
                .setProfileId(PROFILE_ID)
                .setRuntimeChangeId("change-1"),
        ).build(),
        ExecuteRequest.newBuilder().setClearRuntimeDiagnostics(
            ClearRuntimeDiagnosticsRequest.newBuilder().setProfileId(PROFILE_ID),
        ).build(),
    )

    private fun requestEnvelope(requestID: String, execute: ExecuteRequest): RequestEnvelope {
        val builder = RequestEnvelope.newBuilder()
            .setProtocolVersion(1)
            .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
            .setRequestId(requestID)
            .setDeadlineUnixMs(NOW + 5_000)
            .setTraceContext(TRACE)
            .setExecute(execute)
        when (execute.operationCase) {
            ExecuteRequest.OperationCase.IMPORT_PROFILE ->
                builder.profileContentLease = profileContentLease()
            ExecuteRequest.OperationCase.SAVE_PROFILE ->
                builder.profileContentLease = profileContentLease()
            ExecuteRequest.OperationCase.PREVIEW_PROFILE_ARTIFACT ->
                builder.profileContentLease = profileContentLease()
            else -> Unit
        }
        execute.operationCase.coreRuntimeOperation()?.let { operation ->
            if (operation in coreMutationOperations()) {
                builder.mutationRef = MutationRef.newBuilder()
                    .setLogicalId("m1:1:2:${"1".repeat(32)}")
                    .setOperation(operation)
                    .setPayloadFingerprint(
                        AndroidControlV1MutationCanonicalizer.canonicalize(execute).fingerprint,
                    )
                    .setCreatedUnixMs(1)
                    .setExpiresUnixMs(2)
                    .build()
            }
        }
        return builder.build()
    }

    private fun runtimeObservationPageEnvelope(
        requestID: String,
        request: ListRuntimeObservationsRequest,
    ): RequestEnvelope = requestEnvelope(
        requestID,
        ExecuteRequest.newBuilder()
            .setListRuntimeObservations(request)
            .build(),
    )

    private fun runtimeObservationPageEnvelope(
        request: RequestEnvelope,
        response: ListRuntimeObservationsResponse,
    ): ResponseEnvelope = coreEnvelope(request)
        .setExecute(
            ExecuteResponse.newBuilder()
                .setListRuntimeObservations(response),
        )
        .build()

    private fun runtimeObservationPageResponse(
        owner: RuntimeEvidenceOwner,
        observations: List<RuntimeObservation>,
        sourceTotal: Int,
        matchedTotal: Int,
        nextPageToken: String = "",
    ): ListRuntimeObservationsResponse =
        ListRuntimeObservationsResponse.newBuilder()
            .setOwner(owner)
            .addAllObservations(observations)
            .setSourceTotal(sourceTotal)
            .setMatchedTotal(matchedTotal)
            .setNextPageToken(nextPageToken)
            .setStateVersion(testCoreStateVersionProto(GENERATION))
            .setSnapshotId(runtimeObservationSnapshotID("a"))
            .setSnapshotUnixMs(NOW)
            .build()

    private fun runtimeMetricSamplePageEnvelope(
        requestID: String,
        request: ListRuntimeMetricSamplesRequest,
    ): RequestEnvelope = requestEnvelope(
        requestID,
        ExecuteRequest.newBuilder()
            .setListRuntimeMetricSamples(request)
            .build(),
    )

    private fun runtimeMetricSamplePageEnvelope(
        request: RequestEnvelope,
        response: ListRuntimeMetricSamplesResponse,
    ): ResponseEnvelope = coreEnvelope(request)
        .setExecute(
            ExecuteResponse.newBuilder()
                .setListRuntimeMetricSamples(response),
        )
        .build()

    private fun runtimeMetricSamplePageResponse(
        owner: RuntimeEvidenceOwner,
        samples: List<MetricSample>,
        sourceTotal: Int,
        matchedTotal: Int,
        nextPageToken: String = "",
    ): ListRuntimeMetricSamplesResponse =
        ListRuntimeMetricSamplesResponse.newBuilder()
            .setOwner(owner)
            .addAllSamples(samples)
            .setSourceTotal(sourceTotal)
            .setMatchedTotal(matchedTotal)
            .setNextPageToken(nextPageToken)
            .setStateVersion(testCoreStateVersionProto(GENERATION))
            .setSnapshotId("rms1_${"a".repeat(32)}")
            .setSnapshotUnixMs(NOW)
            .build()

    private fun runtimeChangePageEnvelope(
        requestID: String,
        request: ListRuntimeChangesRequest,
    ): RequestEnvelope = requestEnvelope(
        requestID,
        ExecuteRequest.newBuilder()
            .setListRuntimeChanges(request)
            .build(),
    )

    private fun runtimeChangePageEnvelope(
        request: RequestEnvelope,
        response: ListRuntimeChangesResponse,
    ): ResponseEnvelope = coreEnvelope(request)
        .setExecute(
            ExecuteResponse.newBuilder()
                .setListRuntimeChanges(response),
        )
        .build()

    private fun runtimeChangePageResponse(
        profileID: String,
        changes: List<RuntimeChange>,
        sourceTotal: Int,
        nextPageToken: String = "",
    ): ListRuntimeChangesResponse =
        ListRuntimeChangesResponse.newBuilder()
            .setProfileId(profileID)
            .addAllChanges(changes)
            .setSourceTotal(sourceTotal)
            .setNextPageToken(nextPageToken)
            .setStateVersion(testCoreStateVersionProto(GENERATION))
            .setSnapshotId("rcs1_${"a".repeat(32)}")
            .setSnapshotUnixMs(NOW)
            .build()

    private fun runtimeObservationOwner(): RuntimeEvidenceOwner =
        RuntimeEvidenceOwner.newBuilder()
            .setProfileId(PROFILE_ID)
            .setTunnelSession(
                TunnelSessionCursor.newBuilder()
                    .setRef(
                        TunnelSessionRef.newBuilder()
                            .setOpaqueId("1".repeat(64))
                            .setGeneration(7),
                    )
                    .setRevision(11)
                    .setUpdatedUnixMs(NOW - 1),
            )
            .setTunnelArtifact(
                TunnelArtifactIdentity.newBuilder()
                    .setConfigSha256("2".repeat(64))
                    .setSourceStateVersion(
                        testCoreStateVersionProto(GENERATION),
                    )
                    .setSmartRouting(true),
            )
            .build()

    private fun runtimeObservation(
        owner: RuntimeEvidenceOwner,
        id: String,
        observedUnixSeconds: Long,
        producerKind: RuntimeEvidenceProducerKind,
        producerIdentity: Int,
    ): RuntimeObservation {
        val prefix = when (producerKind) {
            RuntimeEvidenceProducerKind.RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR -> "rm1"
            RuntimeEvidenceProducerKind.RUNTIME_EVIDENCE_PRODUCER_KIND_AUTOMATIC_PROBE -> "ap1"
            RuntimeEvidenceProducerKind.RUNTIME_EVIDENCE_PRODUCER_KIND_MANUAL_PROBE -> "mp1"
            RuntimeEvidenceProducerKind.RUNTIME_EVIDENCE_PRODUCER_KIND_STARTUP_SELF_TEST -> "sp1"
            else -> error("unsupported runtime observation producer $producerKind")
        }
        return RuntimeObservation.newBuilder()
            .setId(id)
            .setProfileId(owner.profileId)
            .setState("closed")
            .setHost("$id.example")
            .setDestination("203.0.113.1:443")
            .setRule("MATCH")
            .setOutbound("DIRECT")
            .setOutboundType("direct")
            .addChain("DIRECT")
            .setCreatedUnixSeconds(observedUnixSeconds)
            .setObservedUnixSeconds(observedUnixSeconds)
            .setClosedUnixSeconds(observedUnixSeconds)
            .setSuspect(true)
            .setReason("runtime observation validator fixture")
            .setProvenance(
                RuntimeEvidenceProvenance.newBuilder()
                    .setProfileId(owner.profileId)
                    .setTunnelSession(owner.tunnelSession)
                    .setTunnelArtifact(owner.tunnelArtifact)
                    .setProducer(
                        RuntimeEvidenceProducerRef.newBuilder()
                            .setOpaqueId(
                                "$prefix:${producerIdentity.toString(16).padStart(32, '0')}",
                            )
                            .setGeneration(1)
                            .setKind(producerKind),
                    ),
            )
            .build()
    }

    private fun runtimeMetricSample(
        owner: RuntimeEvidenceOwner,
        id: String,
        recordedUnixSeconds: Long,
        producerGeneration: Long,
        producerKind: RuntimeEvidenceProducerKind =
            RuntimeEvidenceProducerKind.RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR,
    ): MetricSample {
        val prefix = when (producerKind) {
            RuntimeEvidenceProducerKind.RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR -> "rm1"
            RuntimeEvidenceProducerKind.RUNTIME_EVIDENCE_PRODUCER_KIND_AUTOMATIC_PROBE -> "ap1"
            RuntimeEvidenceProducerKind.RUNTIME_EVIDENCE_PRODUCER_KIND_MANUAL_PROBE -> "mp1"
            RuntimeEvidenceProducerKind.RUNTIME_EVIDENCE_PRODUCER_KIND_STARTUP_SELF_TEST -> "sp1"
            else -> error("unsupported runtime metric producer $producerKind")
        }
        return MetricSample.newBuilder()
            .setId(id)
            .setProfileId(owner.profileId)
            .setMatchKind("DOMAIN")
            .setMatchValue("$id.example")
            .setPath(PathRef.newBuilder().setType(PathType.PATH_TYPE_DIRECT))
            .setSuccess(true)
            .setRecordedUnixSeconds(recordedUnixSeconds)
            .setProvenance(
                RuntimeEvidenceProvenance.newBuilder()
                    .setProfileId(owner.profileId)
                    .setTunnelSession(owner.tunnelSession)
                    .setTunnelArtifact(owner.tunnelArtifact)
                    .setProducer(
                        RuntimeEvidenceProducerRef.newBuilder()
                            .setOpaqueId("$prefix:${"4".repeat(32)}")
                            .setGeneration(producerGeneration)
                            .setKind(producerKind),
                    ),
            )
            .build()
    }

    private fun runtimeChange(
        profileID: String,
        id: String,
        createdUnixSeconds: Long,
    ): RuntimeChange = RuntimeChange.newBuilder()
        .setId(id)
        .setProfileId(profileID)
        .setKind("runtime_policy")
        .setAction("update")
        .setCreatedUnixSeconds(createdUnixSeconds)
        .build()

    private fun runtimeObservationSnapshotID(fill: String): String =
        "ros1_${fill.repeat(32)}"

    private fun runtimeObservationPageToken(fill: String): String =
        "roc1_${fill.repeat(32)}"

    private fun providerFailure(block: () -> Unit): AndroidControlV1ProviderDataException = try {
        block()
        throw AssertionError("expected provider data failure")
    } catch (failure: AndroidControlV1ProviderDataException) {
        failure
    }

    private fun operationFailure(block: () -> Unit): AndroidControlV1OperationException = try {
        block()
        throw AssertionError("expected operation failure")
    } catch (failure: AndroidControlV1OperationException) {
        failure
    }

    private companion object {
        const val PROFILE_ID = "profile-1"
        const val PROFILE_CONTENT = "rules: []"
        const val PROFILE_CONTENT_SHA256 =
            "sha256:00eb8a0ecfecb77c25d7e28890b0a2d479966fd1b88274af09fd5c70b7fc0f71"
        const val CONFIGURATION_REVISION =
            "sha256:3333333333333333333333333333333333333333333333333333333333333333"
        const val GENERATION = 19L
        const val NOW = 1_735_689_600_000L
        val TRACE: TraceContext = TraceContext.newBuilder()
            .setTraceparent("00-${"1".repeat(32)}-${"2".repeat(16)}-01")
            .setTracestate("netpilot=test")
            .build()

        fun runtimeMutationOperations(): Set<Operation> = setOf(
            Operation.OPERATION_UPSERT_RUNTIME_POLICY,
            Operation.OPERATION_UPSERT_RULE_OVERLAY,
            Operation.OPERATION_DELETE_RULE_OVERLAY,
            Operation.OPERATION_CLEAR_DECISION_CACHE,
            Operation.OPERATION_RESTORE_DECISION_CACHE,
            Operation.OPERATION_CLEAR_RUNTIME_DIAGNOSTICS,
        )
        fun coreMutationOperations(): Set<Operation> = runtimeMutationOperations() + setOf(
            Operation.OPERATION_SAVE_PROFILE,
            Operation.OPERATION_ACTIVATE_PROFILE,
            Operation.OPERATION_RENAME_PROFILE,
            Operation.OPERATION_DELETE_PROFILE,
        )
    }
}

private fun ExecuteRequest.OperationCase.runtimeOperation(): Operation? = when (this) {
    ExecuteRequest.OperationCase.GET_RUNTIME_CONFIG -> Operation.OPERATION_GET_RUNTIME_CONFIG
    ExecuteRequest.OperationCase.LIST_RUNTIME_OBSERVATIONS ->
        Operation.OPERATION_LIST_RUNTIME_OBSERVATIONS
    ExecuteRequest.OperationCase.LIST_RUNTIME_METRIC_SAMPLES ->
        Operation.OPERATION_LIST_RUNTIME_METRIC_SAMPLES
    ExecuteRequest.OperationCase.LIST_RUNTIME_CHANGES ->
        Operation.OPERATION_LIST_RUNTIME_CHANGES
    ExecuteRequest.OperationCase.UPSERT_RUNTIME_POLICY -> Operation.OPERATION_UPSERT_RUNTIME_POLICY
    ExecuteRequest.OperationCase.UPSERT_RULE_OVERLAY -> Operation.OPERATION_UPSERT_RULE_OVERLAY
    ExecuteRequest.OperationCase.DELETE_RULE_OVERLAY -> Operation.OPERATION_DELETE_RULE_OVERLAY
    ExecuteRequest.OperationCase.CLEAR_DECISION_CACHE -> Operation.OPERATION_CLEAR_DECISION_CACHE
    ExecuteRequest.OperationCase.RESTORE_DECISION_CACHE -> Operation.OPERATION_RESTORE_DECISION_CACHE
    ExecuteRequest.OperationCase.CLEAR_RUNTIME_DIAGNOSTICS -> Operation.OPERATION_CLEAR_RUNTIME_DIAGNOSTICS
    else -> null
}
