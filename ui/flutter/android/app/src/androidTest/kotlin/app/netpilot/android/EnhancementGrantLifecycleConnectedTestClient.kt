package app.netpilot.android

import android.content.Context
import android.os.SystemClock
import app.netpilot.contract.v1.*
import io.nekohasekai.netpilot.Netpilot
import java.util.Collections
import java.util.UUID
import java.util.concurrent.atomic.AtomicReference

/**
 * Exact OP157-162 lifecycle wire. Uses the production Android dispatcher, native Core reader,
 * durable journal and runtime effect router. It cannot insert grants, install native scopes,
 * publish plans, probe targets or drain observations. Mutation construction uses the production
 * canonicalizer; callers must persist the exact envelope before send. No automatic resend occurs.
 */
internal class EnhancementGrantLifecycleConnectedTestClient(context: Context) {
    private val failure = AtomicReference<Throwable?>()
    private val bindings: AndroidControlV1ProductionBindings

    init {
        val app = context.applicationContext
        AndroidNetpilotCoreRuntime.ensureInitialized(app)
        val state = AndroidNetpilotPlatformStateProcessRuntime.acquire(app)
        val stager = AndroidCoreRuntimeCommitStager(state.repository, state.outboxScheduler)
        val router = AndroidAdaptiveRoutingEffectRouter(
            state.repository, checkNotNull(state.coreExecutableArtifactSnapshot), stager,
            AndroidProductionRoutePlanSnapshotRefreshPort,
        )
        bindings = AndroidControlV1ProductionBindings(
            notificationPermissionStatus = { error("grant lifecycle must not change notification permission") },
            uiTelemetrySink = object : UiTelemetrySink {
                override fun submitHeartbeat(request: UiHeartbeatRequest): UiTelemetryReceipt =
                    error("grant lifecycle does not issue UI heartbeat")
                override fun submitSessionEnd(request: UiSessionEndRequest): UiTelemetryReceipt =
                    error("grant lifecycle does not issue UI session telemetry")
            },
            coreRuntimeOperations = AndroidCoreControlV1RuntimeOperations(
                ensureCoreInitialized = { AndroidNetpilotCoreRuntime.ensureInitialized(app) },
                executeCoreControlV1 = Netpilot::executeCoreControlV1,
                currentTargetEvidenceNetwork = { AndroidRoutingNetworkContextAuthority.snapshot()?.toProto() },
                onCommittedRuntimeMutation = { commit ->
                    try { router.route(commit) } catch (error: Throwable) { failure.set(error); throw error }
                },
            ),
            platformState = state.providerBoundary.controlV1PlatformStateBundle(
                runtimeTunnelStatus = AndroidVpnProcessController::runtimeSnapshot,
                nativeRuntimeConfirmed = AndroidVpnProcessController::hasRuntimeSession,
            ),
            hostInfo = AndroidControlV1HostInfo(
                "Android grant lifecycle acceptance", "production-gomobile",
                AndroidRuntimeDiagnosticsCollector.DIAGNOSTIC_SCHEMA_VERSION,
            ),
            unexpectedFailureReporter = failure::set,
        )
        val negotiation = exchange(envelope("grant-negotiate").setNegotiate(
            NegotiateRequest.newBuilder().addSupportedProtocolVersions(AndroidControlV1Dispatcher.PROTOCOL_VERSION)
                .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
                .setClientName("android-explicit-grant-lifecycle").setClientVersion("1")
                .setPlatform(Platform.PLATFORM_ANDROID).addAllRequestedOperations(OPERATIONS),
        ).build())
        check(negotiation.hasNegotiate() &&
            negotiation.negotiate.selectedProtocolVersion == AndroidControlV1Dispatcher.PROTOCOL_VERSION &&
            negotiation.negotiate.schemaFingerprint == SchemaMetadata.SCHEMA_FINGERPRINT)
        check(negotiation.negotiate.operationsCount == OPERATIONS.size &&
            negotiation.negotiate.operationsList.map { it.operation }.toSet() == OPERATIONS)
        check(negotiation.negotiate.operationsList.all { it.enabled }) { "production grant operations are unavailable" }
    }

    fun readGrants(profile: String): ReadEnhancementGrantsResponse = read(
        ExecuteRequest.newBuilder().setReadEnhancementGrants(
            ReadEnhancementGrantsRequest.newBuilder().setProfileId(profile),
        ).build(),
    ).readEnhancementGrants

    fun choices(request: ReadEnhancementGrantChoicesRequest): ReadEnhancementGrantChoicesResponse =
        read(ExecuteRequest.newBuilder().setReadEnhancementGrantChoices(request).build()).readEnhancementGrantChoices

    fun preview(request: PreviewEnhancementGrantRequest): EnhancementGrantReview =
        read(ExecuteRequest.newBuilder().setPreviewEnhancementGrant(request).build()).previewEnhancementGrant.review

    /** Original immutable protobuf exchange; this diagnostic read confers no execution custody. */
    data class TargetCachePageExchange(val request: RequestEnvelope, val response: ResponseEnvelope) {
        val page: ReadRuntimeEnhancementTargetCacheResponse
            get() = response.execute.readRuntimeEnhancementTargetCache
    }

    /** Exact already-returned OP162 error bytes, not a validated cache page. */
    class TargetCacheFailureExchange internal constructor(
        val request: RequestEnvelope,
        val response: ResponseEnvelope,
        rawResponse: ByteArray,
    ) {
        private val returnedBytes = rawResponse.copyOf()
        fun responseBytes(): ByteArray = returnedBytes.copyOf()
    }

    /** One complete frozen read, not independent first pages or newly refreshed Current facets. */
    class TargetCacheSnapshot internal constructor(exchanges: List<TargetCachePageExchange>) {
        val exchanges: List<TargetCachePageExchange> = Collections.unmodifiableList(ArrayList(exchanges))
        val pages: List<ReadRuntimeEnhancementTargetCacheResponse> =
            Collections.unmodifiableList(this.exchanges.map { it.page })
        val entries: List<RuntimeEnhancementTargetCacheEntry> =
            Collections.unmodifiableList(pages.flatMap { it.entriesList })
        val first: ReadRuntimeEnhancementTargetCacheResponse get() = pages.first()
    }

    /**
     * OP162 only. The production dispatcher validates every request and page, including source,
     * selection, adoption and Current facts. This consumer adds frozen cross-page continuity.
     * onPage can retain the actual protobuf exchange even if a later page/continuity check fails.
     * onFailureExchange observes only an already-returned OP162 error before the same original
     * assertion is thrown. It never enters success pagination, retries or changes the verdict.
     * The success onPage callback is called after single-page validation and before cross-page
     * checks; the failure callback receives no validated page. There is no resend,
     * automatic new first page, outcome drain or inferred native/legacy attempt-ID equivalence.
     */
    fun readTargetCache(
        first: RuntimeEnhancementTargetCachePageFirst,
        onFailureExchange: (TargetCacheFailureExchange) -> Unit,
        onPage: (TargetCachePageExchange) -> Unit = {},
    ): TargetCacheSnapshot {
        val size = if (first.pageSize == 0) (if (first.hasTarget()) 2 else 8) else first.pageSize
        require(size in 1..(if (first.hasTarget()) 2 else 8))
        val exchanges = mutableListOf<TargetCachePageExchange>()
        val seenEntryIDs = mutableSetOf<String>()
        val seenTokens = mutableSetOf<String>()
        var selector = ReadRuntimeEnhancementTargetCacheRequest.newBuilder().setFirst(first).build()
        var captured: ReadRuntimeEnhancementTargetCacheResponse? = null
        var nextOffset = 0
        var maximumPages = 1
        while (true) {
            val command = ExecuteRequest.newBuilder().setReadRuntimeEnhancementTargetCache(selector).build()
            val request = envelope("grant-cache-read").setExecute(command).build()
            val response = exchange(request, onTargetCacheFailure = onFailureExchange)
            val actual = TargetCachePageExchange(request, response)
            onPage(actual)
            val page = actual.page
            val baseline = captured ?: page.also {
                captured = it
                maximumPages = ((page.totalEntries + size - 1) / size).coerceAtLeast(1)
            }
            check(sameTargetCacheSnapshot(baseline, page)) { "scoped cache continuation changed the frozen snapshot" }
            check(page.offset == nextOffset && page.entriesCount == minOf(size, baseline.totalEntries - nextOffset)) {
                "scoped cache continuation changed the frozen page window"
            }
            page.entriesList.forEach { entry ->
                check(seenEntryIDs.add(entry.id)) { "scoped cache continuation repeated an entry" }
            }
            exchanges.add(actual)
            nextOffset = page.nextOffset
            check(exchanges.size <= maximumPages)
            if (page.complete) {
                check(nextOffset == baseline.totalEntries && seenEntryIDs.size == baseline.totalEntries)
                return TargetCacheSnapshot(exchanges)
            }
            check(exchanges.size < maximumPages && seenTokens.add(page.nextPageToken)) {
                "scoped cache continuation exceeded or repeated the frozen cursor sequence"
            }
            selector = ReadRuntimeEnhancementTargetCacheRequest.newBuilder().setPageToken(page.nextPageToken).build()
        }
    }

    // Preserve explicit positional success callbacks as well as all existing
    // trailing-lambda calls; the failure callback is an opt-in test-only facet.
    fun readTargetCache(
        first: RuntimeEnhancementTargetCachePageFirst,
        onPage: (TargetCachePageExchange) -> Unit = {},
    ): TargetCacheSnapshot = readTargetCache(first, onFailureExchange = {}, onPage = onPage)

    private fun sameTargetCacheSnapshot(
        first: ReadRuntimeEnhancementTargetCacheResponse,
        page: ReadRuntimeEnhancementTargetCacheResponse,
    ): Boolean = page.profileId == first.profileId && page.sourceStateVersion == first.sourceStateVersion &&
        page.cacheRevision == first.cacheRevision && page.readRevision == first.readRevision &&
        page.snapshotId == first.snapshotId && page.snapshotUnixMs == first.snapshotUnixMs &&
        page.hasSelectedTarget() == first.hasSelectedTarget() && page.selectedTarget == first.selectedTarget &&
        page.totalEntries == first.totalEntries && page.savedSnapshotId == first.savedSnapshotId &&
        page.restoreValidUntilUnixMs == first.restoreValidUntilUnixMs && page.savedTargetsList == first.savedTargetsList

    fun prepare(command: ExecuteRequest): RequestEnvelope {
        val operation = checkNotNull(command.operationCase.coreRuntimeOperation())
        require(operation in MUTATIONS)
        val now = System.currentTimeMillis()
        val until = now + 24L * 60 * 60 * 1000
        val canonical = AndroidControlV1MutationCanonicalizer.canonicalize(command)
        return envelope("grant-mutation").setExecute(command).setMutationRef(
            MutationRef.newBuilder().setLogicalId("m1:$now:$until:${UUID.randomUUID().toString().replace("-", "")}")
                .setOperation(operation).setPayloadFingerprint(canonical.fingerprint)
                .setCreatedUnixMs(now).setExpiresUnixMs(until),
        ).build()
    }

    /** Replays exactly the retained logical command; only transport correlation/deadline change. */
    fun replay(request: RequestEnvelope): RequestEnvelope = request.toBuilder()
        .setRequestId(requestID("grant-replay"))
        .setDeadlineUnixMs(System.currentTimeMillis() + REQUEST_TIMEOUT_MS).build()

    fun send(request: RequestEnvelope, expectedError: ErrorCode? = null,
        onResponse: ((ResponseEnvelope, ByteArray) -> Unit)? = null): ResponseEnvelope {
        require(request.hasExecute() && request.execute.operationCase.coreRuntimeOperation() in MUTATIONS)
        require(request.hasMutationRef() && request.mutationRef.operation == request.execute.operationCase.coreRuntimeOperation())
        val canonical = AndroidControlV1MutationCanonicalizer.canonicalize(request.execute)
        require(request.mutationRef.payloadFingerprint == canonical.fingerprint)
        return exchange(request, expectedError, onResponse = onResponse)
    }

    fun query(ref: MutationRef): QueryMutationResponse = read(
        ExecuteRequest.newBuilder().setQueryMutation(QueryMutationRequest.newBuilder().setRef(ref)).build(),
    ).queryMutation

    private fun read(command: ExecuteRequest): ExecuteResponse {
        require(command.operationCase.coreRuntimeOperation() in READS)
        return exchange(envelope("grant-read").setExecute(command).build()).execute
    }

    /** Test-only observer of the exact production read; it issues no mutation or retry. */
    fun readCaptured(command: ExecuteRequest, beforeSend: (RequestEnvelope) -> Unit,
        onResponse: (ResponseEnvelope, ByteArray) -> Unit): ResponseEnvelope {
        require(command.operationCase.coreRuntimeOperation() in READS)
        val request = envelope("grant-captured-read").setExecute(command).build()
        beforeSend(request)
        return exchange(request, onResponse = onResponse)
    }

    /** Same strict Wire rule: only one already-returned CORE/CONFLICT read is observable. */
    fun readChoicesWithStateConflict(command: ExecuteRequest, absoluteDeadline: Long,
        beforeSend: (RequestEnvelope) -> Unit, onResponse: (ResponseEnvelope, ByteArray) -> Unit): ResponseEnvelope {
        require(command.operationCase == ExecuteRequest.OperationCase.READ_ENHANCEMENT_GRANT_CHOICES)
        val remaining = minOf(REQUEST_TIMEOUT_MS, absoluteDeadline - SystemClock.elapsedRealtime())
        check(remaining > 0 && !Thread.currentThread().isInterrupted) { "original choices read budget exhausted" }
        val request = envelope("grant-captured-read").setDeadlineUnixMs(System.currentTimeMillis() + remaining)
            .setExecute(command).build()
        beforeSend(request)
        check(SystemClock.elapsedRealtime() < absoluteDeadline && !Thread.currentThread().isInterrupted)
        return exchange(request, onResponse = onResponse, allowChoiceStateConflict = true).also {
            check(SystemClock.elapsedRealtime() < absoluteDeadline) { "original choices read budget exhausted" }
        }
    }

    private fun exchange(
        request: RequestEnvelope,
        expectedError: ErrorCode? = null,
        onTargetCacheFailure: ((TargetCacheFailureExchange) -> Unit)? = null,
        onResponse: ((ResponseEnvelope, ByteArray) -> Unit)? = null,
        allowChoiceStateConflict: Boolean = false,
    ): ResponseEnvelope {
        failure.set(null)
        val rawResponse = bindings.dispatcher.exchange(request.toByteArray())
        val response = ResponseEnvelope.parseFrom(rawResponse)
        onResponse?.invoke(response, rawResponse.copyOf())
        check(response.hasProtocolVersion() && response.protocolVersion == request.protocolVersion &&
            response.hasSchemaFingerprint() && response.schemaFingerprint == request.schemaFingerprint &&
            response.hasRequestId() && response.requestId == request.requestId &&
            response.hasCompletedUnixMs() && response.completedUnixMs > 0)
        if (expectedError != null) {
            check(response.hasError() && response.error.code == expectedError) {
                "grant negative case did not return the expected typed error"
            }
        } else {
            val observedChoiceConflict = allowChoiceStateConflict && request.hasExecute() && !request.hasMutationRef() &&
                request.execute.operationCase == ExecuteRequest.OperationCase.READ_ENHANCEMENT_GRANT_CHOICES &&
                response.hasError() && response.error.code == ErrorCode.ERROR_CODE_CONFLICT && response.error.origin == ErrorOrigin.ERROR_ORIGIN_CORE
            if (response.hasError() && !observedChoiceConflict) {
                val error = AssertionError("production grant operation rejected: ${response.error.code}/${response.error.origin}")
                failure.getAndSet(null)?.let(error::addSuppressed)
                throw preserveOriginalTargetCacheFailure(request, response, rawResponse, error, onTargetCacheFailure)
            }
            if (request.hasExecute() && !observedChoiceConflict) check(response.hasExecute() &&
                response.execute.resultCase.number == request.execute.operationCase.number)
            if (allowChoiceStateConflict) failure.getAndSet(null)?.let { throw AssertionError("production effect failure", it) }
        }
        return response
    }

    private fun envelope(prefix: String): RequestEnvelope.Builder = RequestEnvelope.newBuilder()
        .setProtocolVersion(AndroidControlV1Dispatcher.PROTOCOL_VERSION)
        .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT).setRequestId(requestID(prefix))
        .setDeadlineUnixMs(System.currentTimeMillis() + REQUEST_TIMEOUT_MS)

    private fun requestID(prefix: String) = "$prefix:${UUID.randomUUID()}".take(64)

    private companion object {
        const val REQUEST_TIMEOUT_MS = 10_000L
        val MUTATIONS = setOf(Operation.OPERATION_CONFIRM_ENHANCEMENT_GRANT, Operation.OPERATION_REVOKE_ENHANCEMENT_GRANT)
        val READS = setOf(
            Operation.OPERATION_READ_ENHANCEMENT_GRANT_CHOICES, Operation.OPERATION_PREVIEW_ENHANCEMENT_GRANT,
            Operation.OPERATION_READ_ENHANCEMENT_GRANTS, Operation.OPERATION_QUERY_MUTATION,
            Operation.OPERATION_READ_RUNTIME_ENHANCEMENT_TARGET_CACHE,
        )
        val OPERATIONS = READS + MUTATIONS
    }
}

/** Pure test-only relay: the caller throws this SAME already-created failure. */
internal fun preserveOriginalTargetCacheFailure(
    request: RequestEnvelope,
    response: ResponseEnvelope,
    rawResponse: ByteArray,
    original: AssertionError,
    onFailure: ((EnhancementGrantLifecycleConnectedTestClient.TargetCacheFailureExchange) -> Unit)?,
): AssertionError {
    if (onFailure != null) {
        try {
            check(request.hasExecute() && request.execute.hasReadRuntimeEnhancementTargetCache() && response.hasError())
            check(request.serializedSize <= AndroidControlV1Dispatcher.MAX_REQUEST_BYTES &&
                rawResponse.size <= AndroidControlV1Dispatcher.MAX_RESPONSE_BYTES)
            onFailure(EnhancementGrantLifecycleConnectedTestClient.TargetCacheFailureExchange(request, response, rawResponse))
        } catch (retentionFailure: Throwable) {
            if (retentionFailure !== original) original.addSuppressed(retentionFailure)
        }
    }
    return original
}
