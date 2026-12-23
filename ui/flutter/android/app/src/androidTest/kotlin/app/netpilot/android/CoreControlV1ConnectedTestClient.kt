package app.netpilot.android

import android.content.Context
import app.netpilot.contract.v1.DeleteProfileRequest
import app.netpilot.contract.v1.DeleteProfileResponse
import app.netpilot.contract.v1.ExecuteRequest
import app.netpilot.contract.v1.ExecuteResponse
import app.netpilot.contract.v1.CloseCoreRequest
import app.netpilot.contract.v1.CoreLifecycleResponse
import app.netpilot.contract.v1.AppendPutProfileContentRequest
import app.netpilot.contract.v1.BeginPutProfileContentRequest
import app.netpilot.contract.v1.FlushCoreRequest
import app.netpilot.contract.v1.FinalizePutProfileContentRequest
import app.netpilot.contract.v1.GetProfileContentRequest
import app.netpilot.contract.v1.GetProfileContentResponse
import app.netpilot.contract.v1.ImportProfileRequest
import app.netpilot.contract.v1.ImportProfileResponse
import app.netpilot.contract.v1.ListMutationsRequest
import app.netpilot.contract.v1.ListMutationsResponse
import app.netpilot.contract.v1.ListProfilesRequest
import app.netpilot.contract.v1.ListProfilesResponse
import app.netpilot.contract.v1.BuiltInPolicyRef
import app.netpilot.contract.v1.InitialRoutingPolicySelection
import app.netpilot.contract.v1.MutationRef
import app.netpilot.contract.v1.Operation
import app.netpilot.contract.v1.ProfileContentDescriptor
import app.netpilot.contract.v1.ProfileContentLease
import app.netpilot.contract.v1.ProfileCatalogMutationOwner
import app.netpilot.contract.v1.PutProfileContentRequest
import app.netpilot.contract.v1.PutProfileContentResponse
import app.netpilot.contract.v1.PutProfileContentState
import app.netpilot.contract.v1.QueryMutationRequest
import app.netpilot.contract.v1.QueryMutationResponse
import app.netpilot.contract.v1.ReportMetricSamplesRequest
import app.netpilot.contract.v1.ReportMetricSamplesResponse
import app.netpilot.contract.v1.ReportRuntimeObservationsRequest
import app.netpilot.contract.v1.ReportRuntimeObservationsResponse
import app.netpilot.contract.v1.RequestEnvelope
import app.netpilot.contract.v1.RuntimeEvidenceProducerKind
import app.netpilot.contract.v1.RuntimeEvidenceProducerRef
import app.netpilot.contract.v1.RuntimeConfigResponse
import app.netpilot.contract.v1.TunnelArtifactIdentity
import app.netpilot.contract.v1.TunnelSessionCursor
import app.netpilot.contract.v1.TunnelSessionRef
import app.netpilot.contract.v1.RuntimeObservation
import app.netpilot.contract.v1.RuntimeEvidenceProvenance
import app.netpilot.contract.v1.MetricSample
import app.netpilot.contract.v1.ResponseEnvelope
import app.netpilot.contract.v1.ReleasePutProfileContentRequest
import app.netpilot.contract.v1.SaveProfileRequest
import app.netpilot.contract.v1.SaveProfileResponse
import app.netpilot.contract.v1.SelectBuiltInPolicyCommand
import app.netpilot.contract.v1.SchemaMetadata
import app.netpilot.contract.v1.StructuredError
import com.google.protobuf.ByteString
import io.nekohasekai.netpilot.Netpilot
import java.security.MessageDigest
import java.util.UUID

/** Still an assertion failure; selected test reads may inspect its original typed evidence. */
internal class CoreControlV1StructuredAssertionError(
    val structuredError: StructuredError,
    message: String,
) : AssertionError(message)

/** Direct production Go Mobile control.v1 client for connected-test Core setup and assertions. */
internal class CoreControlV1ConnectedTestClient(
    private val context: Context,
    private val ensureCoreInitialized: () -> Unit = {
        AndroidNetpilotCoreRuntime.ensureInitialized(context.applicationContext)
    },
) {
    fun importProfile(sourceName: String, content: String): ImportProfileResponse {
        val lease = stageProfileContent(content)
        return try {
            val execute = ExecuteRequest.newBuilder()
                .setImportProfile(
                    ImportProfileRequest.newBuilder()
                        .setSourceName(sourceName)
                        .setContentDescriptor(lease.descriptor),
                )
                .build()
            this.execute(
                readEnvelope(execute, "import-profile").toBuilder()
                    .setProfileContentLease(lease)
                    .build(),
            ).importProfile
        } finally {
            releaseProfileContent(lease)
        }
    }

    fun initialRoutingPolicy(lease: ProfileContentLease): InitialRoutingPolicySelection =
        InitialRoutingPolicySelection.newBuilder().setBuiltIn(
            SelectBuiltInPolicyCommand.newBuilder()
                .setRef(BuiltInPolicyRef.newBuilder().setId(DEFAULT_BUILT_IN_POLICY_ID).setVersion(DEFAULT_BUILT_IN_POLICY_VERSION))
                .setExpectedProfileContentSha256(lease.descriptor.contentSha256),
        ).build()

    fun saveProfile(sourceName: String, content: String): SaveProfileResponse {
        // A fresh instrumentation process need not have launched MainActivity.
        // Use the same production handoff before the first policy-bearing save.
        AndroidNetpilotPlatformStateProcessRuntime.acquire(context.applicationContext)
        val lease = stageProfileContent(content)
        return try {
            val execute = ExecuteRequest.newBuilder()
                .setSaveProfile(
                    SaveProfileRequest.newBuilder()
                        .setSourceName(sourceName)
                        .setContentDescriptor(lease.descriptor)
                        .setInitialRoutingPolicy(initialRoutingPolicy(lease)),
                )
                .build()
            this.execute(
                mutationEnvelope(
                    execute,
                    Operation.OPERATION_SAVE_PROFILE,
                    profileContentLease = lease,
                ),
            ).saveProfile
        } finally {
            releaseProfileContent(lease)
        }
    }

    fun catalogOwner(profileID: String): ProfileCatalogMutationOwner {
        require(profileID.isNotBlank() && profileID == profileID.trim())
        val catalog = listProfiles(ListProfilesRequest.newBuilder().setPageSize(256).build())
        check(catalog.nextPageToken.isEmpty()) { "profile mutation requires a complete catalog" }
        val summary = catalog.profilesList.single { it.id == profileID }
        return ProfileCatalogMutationOwner.newBuilder()
            .setCatalogStateVersion(catalog.stateVersion)
            .setCatalogActiveProfileId(catalog.activeProfileId)
            .setSummary(summary).build()
    }

    fun deleteProfile(profileID: String): DeleteProfileResponse {
        val owner = catalogOwner(profileID)
        val execute = ExecuteRequest.newBuilder()
            .setDeleteProfile(DeleteProfileRequest.newBuilder().setProfileId(profileID).setOwner(owner))
            .build()
        return this.execute(mutationEnvelope(execute, Operation.OPERATION_DELETE_PROFILE)).deleteProfile
    }

    fun listProfiles(
        request: ListProfilesRequest = ListProfilesRequest.getDefaultInstance(),
    ): ListProfilesResponse {
        val execute = ExecuteRequest.newBuilder().setListProfiles(request).build()
        return this.execute(readEnvelope(execute, "list-profiles")).listProfiles
    }

    fun getProfileContent(
        profileID: String,
        expectedContentSHA256: String,
    ): GetProfileContentResponse {
        require(profileID.isNotBlank() && profileID == profileID.trim())
        require(Regex("sha256:[0-9a-f]{64}").matches(expectedContentSHA256))
        val execute = ExecuteRequest.newBuilder()
            .setGetProfileContent(
                GetProfileContentRequest.newBuilder()
                    .setProfileId(profileID)
                    .setExpectedContentSha256(expectedContentSHA256),
            )
            .build()
        return this.execute(readEnvelope(execute, "get-profile-content")).getProfileContent
    }

    fun queryMutation(request: QueryMutationRequest): QueryMutationResponse {
        val execute = ExecuteRequest.newBuilder().setQueryMutation(request).build()
        return this.execute(readEnvelope(execute, "query-mutation")).queryMutation
    }

    fun listMutations(request: ListMutationsRequest): ListMutationsResponse {
        val execute = ExecuteRequest.newBuilder().setListMutations(request).build()
        return this.execute(readEnvelope(execute, "list-mutations")).listMutations
    }

    fun flushCore(): CoreLifecycleResponse {
        val execute = ExecuteRequest.newBuilder()
            .setFlushCore(FlushCoreRequest.getDefaultInstance())
            .build()
        return this.execute(readEnvelope(execute, "flush-core")).flushCore
    }

    fun closeCore(): CoreLifecycleResponse {
        val execute = ExecuteRequest.newBuilder()
            .setCloseCore(CloseCoreRequest.getDefaultInstance())
            .build()
        return this.execute(readEnvelope(execute, "close-core")).closeCore
    }

    // Synthetic monitor evidence for a disposable profile, bound to its current policy.
    fun monitorProvenance(config: RuntimeConfigResponse): RuntimeEvidenceProvenance =
        RuntimeEvidenceProvenance.newBuilder()
            .setProfileId(config.profileId)
            .setTunnelSession(TunnelSessionCursor.newBuilder()
                .setRef(TunnelSessionRef.newBuilder().setOpaqueId("a".repeat(64)).setGeneration(1))
                .setRevision(1).setUpdatedUnixMs(System.currentTimeMillis()))
            .setTunnelArtifact(TunnelArtifactIdentity.newBuilder()
                .setConfigSha256("b".repeat(64)).setSourceStateVersion(config.stateVersion)
                .setSmartRouting(true).setRoutingPolicySha256(config.routingPolicy.policySha256))
            .setProducer(RuntimeEvidenceProducerRef.newBuilder()
                .setOpaqueId("rm1:${UUID.randomUUID().toString().replace("-", "")}")
                .setGeneration(1)
                .setKind(RuntimeEvidenceProducerKind.RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR))
            .build()

    fun reportPlannedMetrics(profileID: String, samples: List<MetricSample>): ReportMetricSamplesResponse {
        val snapshot = AndroidNetpilotRuntimeSnapshotProvider.read(profileID)
        val config = TypedRuntimeTestClient(context).runtimeConfig(profileID)
        val plans = samples.map { it.matchValue }.distinct().associateWith { host ->
            requireNotNull(RuntimePathSelector.plan(snapshot, host).routePlan)
        }
        return reportMetricSamples(profileID, samples.map { sample ->
            val plan = plans.getValue(sample.matchValue)
            sample.toBuilder().setNetworkContextId(plan.networkContextID).setRoutePlanGeneration(plan.generation).build()
        }, provenance = monitorProvenance(config))
    }

    fun reportMetricSamples(
        profileID: String,
        samples: List<MetricSample>,
        evidenceBatchID: String = "metric-batch-${UUID.randomUUID()}",
        provenance: RuntimeEvidenceProvenance? = null,
    ): ReportMetricSamplesResponse {
        val execute = ExecuteRequest.newBuilder()
            .setReportMetricSamples(
                ReportMetricSamplesRequest.newBuilder()
                    .setProfileId(profileID)
                    .setEvidenceBatchId(evidenceBatchID)
                    .apply { provenance?.let { setProvenance(it) } }
                    .addAllSamples(
                        samples.map { sample -> sample.toBuilder().setProfileId(profileID).build() },
                    )
                    .setObservationLimit(RUNTIME_RESPONSE_LIMIT)
                    .setMetricSampleLimit(RUNTIME_RESPONSE_LIMIT),
            )
            .build()
        return this.execute(readEnvelope(execute, "report-metric-samples")).reportMetricSamples
    }

    fun reportRuntimeObservations(
        profileID: String,
        observations: List<RuntimeObservation>,
        evidenceBatchID: String = "observation-batch-${UUID.randomUUID()}",
        provenance: RuntimeEvidenceProvenance? = null,
    ): ReportRuntimeObservationsResponse {
        val execute = ExecuteRequest.newBuilder()
            .setReportRuntimeObservations(
                ReportRuntimeObservationsRequest.newBuilder()
                    .setProfileId(profileID)
                    .setEvidenceBatchId(evidenceBatchID)
                    .apply { provenance?.let { setProvenance(it) } }
                    .addAllObservations(observations)
                    .setObservationLimit(RUNTIME_RESPONSE_LIMIT)
                    .setMetricSampleLimit(RUNTIME_RESPONSE_LIMIT),
            )
            .build()
        return this.execute(
            readEnvelope(execute, "report-runtime-observations"),
        ).reportRuntimeObservations
    }

    fun stageProfileContent(content: String): ProfileContentLease {
        val bytes = content.toByteArray(Charsets.UTF_8)
        require(bytes.isNotEmpty() && bytes.size <= MAX_PROFILE_CONTENT_BYTES)
        val created = System.currentTimeMillis()
        val expires = Math.addExact(created, PROFILE_CONTENT_LEASE_MS)
        val descriptor = ProfileContentDescriptor.newBuilder()
            .setContentSizeBytes(bytes.size.toLong())
            .setContentSha256(sha256(bytes))
            .build()
        val lease = ProfileContentLease.newBuilder()
            .setOpaqueToken(
                "pc1:$created:$expires:${UUID.randomUUID().toString().replace("-", "").lowercase()}",
            )
            .setDescriptor(descriptor)
            .setCreatedUnixMs(created)
            .setExpiresUnixMs(expires)
            .build()
        var begun = false
        try {
            assertProfileContentProgress(
                putProfileContent(
                    PutProfileContentRequest.newBuilder()
                        .setBegin(BeginPutProfileContentRequest.newBuilder().setLease(lease))
                        .build(),
                ),
                lease,
                PutProfileContentState.PUT_PROFILE_CONTENT_STATE_UPLOADING,
                0,
            )
            begun = true
            var offset = 0
            while (offset < bytes.size) {
                val length = minOf(MAX_PROFILE_CONTENT_CHUNK_BYTES, bytes.size - offset)
                val chunk = bytes.copyOfRange(offset, offset + length)
                try {
                    assertProfileContentProgress(
                        putProfileContent(
                            PutProfileContentRequest.newBuilder()
                                .setAppend(
                                    AppendPutProfileContentRequest.newBuilder()
                                        .setLease(lease)
                                        .setOffsetBytes(offset.toLong())
                                        .setChunk(ByteString.copyFrom(chunk))
                                        .setChunkSha256(sha256(chunk)),
                                )
                                .build(),
                        ),
                        lease,
                        PutProfileContentState.PUT_PROFILE_CONTENT_STATE_UPLOADING,
                        (offset + length).toLong(),
                    )
                } finally {
                    chunk.fill(0)
                }
                offset += length
            }
            assertProfileContentProgress(
                putProfileContent(
                    PutProfileContentRequest.newBuilder()
                        .setFinalize(
                            FinalizePutProfileContentRequest.newBuilder().setLease(lease),
                        )
                        .build(),
                ),
                lease,
                PutProfileContentState.PUT_PROFILE_CONTENT_STATE_COMPLETE,
                bytes.size.toLong(),
            )
            return lease
        } catch (failure: Throwable) {
            if (begun) releaseProfileContent(lease)
            throw failure
        } finally {
            bytes.fill(0)
        }
    }

    fun releaseProfileContent(lease: ProfileContentLease) {
        runCatching {
            val response = putProfileContent(
                PutProfileContentRequest.newBuilder()
                    .setRelease(
                        ReleasePutProfileContentRequest.newBuilder().setLease(lease),
                    )
                    .build(),
            )
            assertProfileContentProgress(
                response,
                lease,
                PutProfileContentState.PUT_PROFILE_CONTENT_STATE_RELEASED,
                0,
            )
        }
    }

    fun mutationEnvelope(
        execute: ExecuteRequest,
        operation: Operation,
        recoveryHorizonMs: Long = DEFAULT_RECOVERY_HORIZON_MS,
        profileContentLease: ProfileContentLease? = null,
    ): RequestEnvelope {
        check(execute.operationCase.coreRuntimeOperation() == operation) {
            "typed operation ${execute.operationCase} does not match $operation"
        }
        require(operation in MUTATION_OPERATIONS) { "$operation is not a Core mutation" }
        require(recoveryHorizonMs in 1..MAX_RECOVERY_HORIZON_MS)
        val created = System.currentTimeMillis()
        val expires = created + recoveryHorizonMs
        val nonce = UUID.randomUUID().toString().replace("-", "").lowercase()
        val canonical = AndroidControlV1MutationCanonicalizer.canonicalize(execute)
        val ref = MutationRef.newBuilder()
            .setLogicalId("m1:$created:$expires:$nonce")
            .setOperation(operation)
            .setPayloadFingerprint(canonical.fingerprint)
            .setCreatedUnixMs(created)
            .setExpiresUnixMs(expires)
            .build()
        val builder = envelope("mutation")
            .setMutationRef(ref)
            .setExecute(execute)
        if (profileContentLease != null) {
            require(
                execute.operationCase == ExecuteRequest.OperationCase.SAVE_PROFILE &&
                    execute.saveProfile.hasContentDescriptor() &&
                    execute.saveProfile.contentDescriptor == profileContentLease.descriptor,
            )
            builder.profileContentLease = profileContentLease
        }
        return builder.build()
    }

    fun readEnvelope(execute: ExecuteRequest, requestPrefix: String = "read"): RequestEnvelope {
        check(
            execute.operationCase.internalCoreRuntimeOperation() != null ||
                execute.operationCase in HOST_INTERNAL_OPERATION_CASES,
        ) {
            "${execute.operationCase} is not owned by the Core binary boundary"
        }
        return envelope(requestPrefix).setExecute(execute).build()
    }

    /** Reuses the logical command while refreshing transport correlation and deadline metadata. */
    fun replayEnvelope(request: RequestEnvelope): RequestEnvelope {
        check(request.hasExecute() && request.hasMutationRef()) {
            "only a mutation envelope has replay identity"
        }
        return envelope("mutation-replay")
            .setMutationRef(request.mutationRef)
            .setExecute(request.execute)
            .build()
    }

    private fun putProfileContent(
        request: PutProfileContentRequest,
    ): PutProfileContentResponse {
        val execute = ExecuteRequest.newBuilder()
            .setPutProfileContent(request)
            .build()
        return this.execute(readEnvelope(execute, "put-profile-content")).putProfileContent
    }

    private fun assertProfileContentProgress(
        response: PutProfileContentResponse,
        lease: ProfileContentLease,
        state: PutProfileContentState,
        bytesReceived: Long,
    ) {
        check(
            response.hasLease() &&
                response.lease == lease &&
                response.hasState() &&
                response.state == state &&
                response.hasBytesReceived() &&
                response.bytesReceived == bytesReceived &&
                response.hasReplayed(),
        ) {
            "Core returned inconsistent OP125 progress"
        }
    }

    fun execute(request: RequestEnvelope): ExecuteResponse {
        ensureCoreInitialized()
        val raw = Netpilot.executeCoreControlV1(request.toByteArray())
        check(raw.isNotEmpty()) { "Core control.v1 returned an empty response" }
        val response = ResponseEnvelope.parseFrom(raw)
        check(
            response.hasProtocolVersion() &&
                response.protocolVersion == AndroidControlV1Dispatcher.PROTOCOL_VERSION &&
                response.hasSchemaFingerprint() &&
                response.schemaFingerprint == SchemaMetadata.SCHEMA_FINGERPRINT &&
                response.hasRequestId() &&
                response.requestId == request.requestId &&
                response.hasCompletedUnixMs() &&
                response.completedUnixMs > 0,
        ) { "Core control.v1 response correlation or schema metadata is invalid" }
        if (response.hasError()) {
            val violations = response.error.fieldViolationsList.joinToString { violation ->
                "${violation.field}: ${violation.description}"
            }
            throw CoreControlV1StructuredAssertionError(
                response.error,
                "Core control.v1 ${response.error.code}/${response.error.origin}: " +
                    response.error.message +
                    violations.takeIf(String::isNotBlank)?.let { "; $it" }.orEmpty(),
            )
        }
        check(response.hasExecute()) {
            "Core control.v1 returned ${response.responseCase}, want EXECUTE"
        }
        check(response.execute.resultCase.number == request.execute.operationCase.number) {
            "Core control.v1 returned ${response.execute.resultCase} for ${request.execute.operationCase}"
        }
        return response.execute
    }

    private fun envelope(prefix: String): RequestEnvelope.Builder = RequestEnvelope.newBuilder()
        .setProtocolVersion(AndroidControlV1Dispatcher.PROTOCOL_VERSION)
        .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
        .setRequestId("$prefix:${UUID.randomUUID()}".take(MAX_REQUEST_ID_LENGTH))
        .setDeadlineUnixMs(System.currentTimeMillis() + REQUEST_TIMEOUT_MS)

    private fun sha256(value: ByteArray): String {
        val digest = MessageDigest.getInstance("SHA-256").digest(value)
        return try {
            "sha256:" + digest.toLowercaseHex()
        } finally {
            digest.fill(0)
        }
    }

    private companion object {
        const val REQUEST_TIMEOUT_MS = 5_000L
        const val DEFAULT_RECOVERY_HORIZON_MS = 24L * 60 * 60 * 1_000
        const val MAX_RECOVERY_HORIZON_MS = 30L * 24 * 60 * 60 * 1_000
        const val MAX_REQUEST_ID_LENGTH = 64
        const val RUNTIME_RESPONSE_LIMIT = 200
        const val MAX_PROFILE_CONTENT_BYTES = 1 * 1_024 * 1_024
        const val MAX_PROFILE_CONTENT_CHUNK_BYTES = 48 * 1_024
        const val PROFILE_CONTENT_LEASE_MS = 30L * 60L * 1_000L
        const val DEFAULT_BUILT_IN_POLICY_ID = "smart-balanced-v1"
        const val DEFAULT_BUILT_IN_POLICY_VERSION = 2
        val MUTATION_OPERATIONS = setOf(
            Operation.OPERATION_SAVE_PROFILE,
            Operation.OPERATION_ACTIVATE_PROFILE,
            Operation.OPERATION_RENAME_PROFILE,
            Operation.OPERATION_DELETE_PROFILE,
            Operation.OPERATION_UPSERT_RUNTIME_POLICY,
            Operation.OPERATION_UPSERT_RULE_OVERLAY,
            Operation.OPERATION_DELETE_RULE_OVERLAY,
            Operation.OPERATION_CLEAR_DECISION_CACHE,
            Operation.OPERATION_RESTORE_DECISION_CACHE,
            Operation.OPERATION_CLEAR_RUNTIME_DIAGNOSTICS,
            Operation.OPERATION_APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE,
            Operation.OPERATION_REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE,
        )
        val HOST_INTERNAL_OPERATION_CASES = setOf(
            ExecuteRequest.OperationCase.INITIALIZE_CORE,
            ExecuteRequest.OperationCase.FLUSH_CORE,
            ExecuteRequest.OperationCase.CLOSE_CORE,
            ExecuteRequest.OperationCase.REDACT_TEXT,
            ExecuteRequest.OperationCase.PUT_PROFILE_CONTENT,
            ExecuteRequest.OperationCase.REPORT_METRIC_SAMPLES,
            ExecuteRequest.OperationCase.REPORT_RUNTIME_OBSERVATIONS,
            ExecuteRequest.OperationCase.PLAN_RUNTIME_PATHS,
        )
    }
}
