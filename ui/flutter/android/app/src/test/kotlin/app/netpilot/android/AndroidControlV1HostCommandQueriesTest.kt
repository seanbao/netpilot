package app.netpilot.android

import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.ErrorOrigin
import app.netpilot.contract.v1.HostCommandPhase
import app.netpilot.contract.v1.ListHostCommandsRequest
import app.netpilot.contract.v1.MutationRef
import app.netpilot.contract.v1.MutationState
import app.netpilot.contract.v1.Operation
import app.netpilot.contract.v1.QueryHostCommandRequest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.IOException

class AndroidControlV1HostCommandQueriesTest {
    @Test
    fun `exact query maps the complete record against one current host witness without writing`() {
        val target = AndroidTunnelSessionCursor(
            ref = AndroidTunnelSessionRef("a".repeat(64), 3),
            revision = 7,
            updatedUnixMs = NOW - 30,
        )
        val rejected = record(
            nonce = 1,
            state = AndroidHostCommandState.RejectedTerminal,
            phase = AndroidHostCommandPhase.Settled,
            updated = NOW - 20,
            terminal = NOW - 20,
            target = target,
            error = AndroidHostCommandError(
                AndroidHostCommandErrorCode.PermissionDenied,
                "VPN permission was denied",
                retryable = false,
            ),
        )
        val fixture = fixture(listOf(rejected), generation = 17)

        val response = fixture.provider.query(query(rejected.ref))
        val command = response.command

        assertEquals(protoRef(rejected.ref), command.ref)
        assertEquals(MutationState.MUTATION_STATE_REJECTED_TERMINAL, command.state)
        assertEquals(HostCommandPhase.HOST_COMMAND_PHASE_SETTLED, command.phase)
        assertFalse(command.replayed)
        assertEquals(rejected.updatedUnixMs, command.updatedUnixMs)
        assertEquals(rejected.terminalUnixMs, command.terminalUnixMs)
        assertEquals(target.ref.token, command.tunnelSession.ref.opaqueId)
        assertEquals(target.ref.generation, command.tunnelSession.ref.generation)
        assertEquals(target.revision, command.tunnelSession.revision)
        assertEquals(ErrorCode.ERROR_CODE_PERMISSION_DENIED, command.terminalError.code)
        assertEquals(ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST, command.terminalError.origin)
        assertEquals("VPN permission was denied", command.terminalError.message)
        assertEquals(HOST_LINEAGE, command.hostStateVersion.lineage)
        assertEquals(17, command.hostStateVersion.generation)
        assertEquals(0, fixture.store.commitCount)
    }

    @Test
    fun `query separates exact evicted expired below-floor and not-found outcomes`() {
        val exactEvicted = record(
            nonce = 2,
            state = AndroidHostCommandState.OutcomeEvicted,
            phase = AndroidHostCommandPhase.Settled,
            updated = NOW - 30,
            terminal = NOW - 30,
        )
        val staleCommitted = record(
            nonce = 3,
            created = NOW - 2_000,
            expires = NOW - 1_000,
            state = AndroidHostCommandState.Committed,
            phase = AndroidHostCommandPhase.Settled,
            updated = NOW - 1_500,
            terminal = NOW - 1_500,
        )
        val fixture = fixture(listOf(exactEvicted, staleCommitted))

        assertEquals(
            MutationState.MUTATION_STATE_OUTCOME_EVICTED,
            fixture.provider.query(query(exactEvicted.ref)).command.state,
        )
        val committedExact = fixture.provider.query(query(staleCommitted.ref)).command
        assertEquals(MutationState.MUTATION_STATE_COMMITTED, committedExact.state)
        assertEquals(staleCommitted.terminalUnixMs, committedExact.terminalUnixMs)

        val expiredMissing = ref(4, created = NOW - 2_000, expires = NOW - 1_000)
        val expired = fixture.provider.query(query(expiredMissing)).command
        assertEquals(MutationState.MUTATION_STATE_EXPIRED, expired.state)
        assertEquals(expiredMissing.expiresUnixMs, expired.terminalUnixMs)

        val elevatedFloor = NOW - 10_000
        val floorFixture = fixture(emptyList(), floor = elevatedFloor)
        val evictedMissing = ref(
            nonce = 5,
            created = elevatedFloor - 1,
            expires = NOW + 1_000,
        )
        val evicted = floorFixture.provider.query(query(evictedMissing)).command
        assertEquals(MutationState.MUTATION_STATE_OUTCOME_EVICTED, evicted.state)
        assertEquals(NOW, evicted.terminalUnixMs)

        val missing = ref(6, created = NOW - 100, expires = NOW + 1_000)
        val notFound = assertThrows(AndroidControlV1OperationException::class.java) {
            fixture.provider.query(query(missing))
        }
        assertOperationError(notFound, ErrorCode.ERROR_CODE_NOT_FOUND, ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST)
        assertEquals("query_host_command.ref.logical_id", notFound.violations.single().field)
        assertEquals(0, fixture.store.commitCount)
        assertEquals(0, floorFixture.store.commitCount)
    }

    @Test
    fun `query rejects logical-id rebinding and malformed standalone refs before projection`() {
        val existing = record(nonce = 7)
        val fixture = fixture(listOf(existing))
        val rebound = existing.ref.copy(operation = AndroidHostCommandOperation.StopTunnel)

        val conflict = assertThrows(AndroidControlV1OperationException::class.java) {
            fixture.provider.query(query(rebound))
        }
        assertOperationError(conflict, ErrorCode.ERROR_CODE_CONFLICT, ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST)

        val missing = assertThrows(AndroidControlV1OperationException::class.java) {
            fixture.provider.query(QueryHostCommandRequest.getDefaultInstance())
        }
        assertOperationError(missing, ErrorCode.ERROR_CODE_INVALID_ARGUMENT, ErrorOrigin.ERROR_ORIGIN_TRANSPORT)

        val invalidOperation = protoRef(existing.ref).toBuilder()
            .setOperation(Operation.OPERATION_SAVE_PROFILE)
            .build()
        val unsupported = assertThrows(AndroidControlV1OperationException::class.java) {
            fixture.provider.query(QueryHostCommandRequest.newBuilder().setRef(invalidOperation).build())
        }
        assertOperationError(unsupported, ErrorCode.ERROR_CODE_INVALID_ARGUMENT, ErrorOrigin.ERROR_ORIGIN_TRANSPORT)
        assertEquals("query_host_command.ref.operation", unsupported.violations.single().field)

        val malformedFingerprint = protoRef(existing.ref).toBuilder()
            .setPayloadFingerprint("sha256:${"A".repeat(64)}")
            .build()
        val fingerprint = assertThrows(AndroidControlV1OperationException::class.java) {
            fixture.provider.query(QueryHostCommandRequest.newBuilder().setRef(malformedFingerprint).build())
        }
        assertEquals("query_host_command.ref.payload_fingerprint", fingerprint.violations.single().field)
        assertEquals(0, fixture.store.commitCount)
    }

    @Test
    fun `all field-zero internal consequences are absent from public Host query and list`() {
        val coreInternal = record(
            nonce = 8,
            operation = AndroidHostCommandOperation.ReconcileCoreRuntimeMutation,
        )
        val restoreInternal = record(
            nonce = 9,
            operation = AndroidHostCommandOperation.RestoreNativeRuntime,
        )
        val fixture = fixture(listOf(coreInternal, restoreInternal))

        val listed = fixture.provider.list(ListHostCommandsRequest.getDefaultInstance())
        listOf(coreInternal, restoreInternal).forEach { internal ->
            val hiddenQuery = assertThrows(AndroidControlV1OperationException::class.java) {
                fixture.provider.query(
                    query(internal.ref.copy(operation = AndroidHostCommandOperation.UpdateUiPreferences)),
                )
            }
            assertEquals(ErrorCode.ERROR_CODE_NOT_FOUND, hiddenQuery.code)
        }

        assertTrue(listed.commandsList.isEmpty())
        assertEquals(0, fixture.store.commitCount)
    }

    @Test
    fun `list projects expiry filters and pages a stable newest-first snapshot`() {
        val sameTime = NOW - 100
        val firstByID = record(nonce = 0x10, created = sameTime)
        val secondByID = record(
            nonce = 0x20,
            created = sameTime,
            // A non-lifecycle command may remain Running without owning the tunnel lifecycle.
            operation = AndroidHostCommandOperation.UpdateUiPreferences,
            state = AndroidHostCommandState.Running,
            phase = AndroidHostCommandPhase.Dispatched,
            updated = sameTime + 1,
        )
        val rejected = record(
            nonce = 0x30,
            created = NOW - 200,
            state = AndroidHostCommandState.RejectedTerminal,
            phase = AndroidHostCommandPhase.Settled,
            updated = NOW - 190,
            terminal = NOW - 190,
            error = AndroidHostCommandError(AndroidHostCommandErrorCode.Conflict, "session changed", false),
        )
        val expiredProjection = record(
            nonce = 0x40,
            created = NOW - 2_000,
            expires = NOW - 1_000,
            state = AndroidHostCommandState.RejectedTerminal,
            phase = AndroidHostCommandPhase.Settled,
            updated = NOW - 500,
            terminal = NOW - 500,
            error = AndroidHostCommandError(
                AndroidHostCommandErrorCode.Cancelled,
                "late internal settlement",
                false,
            ),
        )
        val fixture = fixture(listOf(secondByID, expiredProjection, rejected, firstByID), generation = 23)
        val firstRequest = ListHostCommandsRequest.newBuilder().setPageSize(2).build()

        val first = fixture.provider.list(firstRequest)
        assertEquals(listOf(firstByID.ref.logicalID, secondByID.ref.logicalID), first.commandsList.map { it.ref.logicalId })
        assertTrue(first.nextPageToken.isNotEmpty())
        assertEquals(23, first.snapshotVersion.generation)
        assertEquals(NOW, first.snapshotUnixMs)
        first.commandsList.forEach { command ->
            assertEquals(first.snapshotVersion, command.hostStateVersion)
            assertFalse(command.replayed)
        }

        val second = fixture.provider.list(
            firstRequest.toBuilder().setPageToken(first.nextPageToken).build(),
        )
        assertEquals(
            listOf(rejected.ref.logicalID, expiredProjection.ref.logicalID),
            second.commandsList.map { it.ref.logicalId },
        )
        assertEquals(MutationState.MUTATION_STATE_EXPIRED, second.commandsList.last().state)
        assertEquals(first.snapshotVersion, second.snapshotVersion)
        assertEquals(first.snapshotUnixMs, second.snapshotUnixMs)
        assertTrue(second.nextPageToken.isEmpty())

        val expiredOnly = fixture.provider.list(
            ListHostCommandsRequest.newBuilder()
                .addStates(MutationState.MUTATION_STATE_EXPIRED)
                .setPageSize(10)
                .build(),
        )
        assertEquals(listOf(expiredProjection.ref.logicalID), expiredOnly.commandsList.map { it.ref.logicalId })
        assertEquals(0, fixture.store.commitCount)
    }

    @Test
    fun `list samples its snapshot clock only after reading durable authority`() {
        lateinit var store: FakePlatformStateStore
        val fixture = fixture(
            records = listOf(record(0x45)),
            now = {
                assertEquals(1, store.loadCount)
                NOW
            },
        )
        store = fixture.store

        val response = fixture.provider.list(ListHostCommandsRequest.getDefaultInstance())

        assertEquals(NOW, response.snapshotUnixMs)
        assertEquals(1, response.commandsCount)
        assertEquals(1, store.loadCount)
        assertEquals(0, store.commitCount)
    }

    @Test
    fun `page token binds filter version floor and snapshot time and rejects tampering`() {
        var now = NOW
        val records = (1..4).map { index -> record(index, created = NOW - index * 10L) }
        val fixture = fixture(records, now = { now })
        val request = ListHostCommandsRequest.newBuilder().setPageSize(1).build()
        val first = fixture.provider.list(request)
        assertTrue(first.nextPageToken.isNotEmpty())

        val crossFilter = assertThrows(AndroidControlV1OperationException::class.java) {
            fixture.provider.list(
                request.toBuilder()
                    .addStates(MutationState.MUTATION_STATE_COMMITTED)
                    .setPageToken(first.nextPageToken)
                    .build(),
            )
        }
        assertStaleToken(crossFilter)

        val token = first.nextPageToken
        val replacement = if (token.last() == 'A') 'B' else 'A'
        val tampered = assertThrows(AndroidControlV1OperationException::class.java) {
            fixture.provider.list(request.toBuilder().setPageToken(token.dropLast(1) + replacement).build())
        }
        assertOperationError(tampered, ErrorCode.ERROR_CODE_INVALID_ARGUMENT, ErrorOrigin.ERROR_ORIGIN_TRANSPORT)

        val beforeMutation = requireNotNull(fixture.store.authority)
        val afterMutation = beforeMutation.copy(
            host = beforeMutation.host.copy(
                version = AndroidHostStateVersion(
                    beforeMutation.hostStateVersion.lineage,
                    beforeMutation.hostStateVersion.generation + 1,
                ),
            ),
        )
        fixture.repository.commit(
            AndroidPlatformStateAuthorityCommit(
                expectedHostStateVersion = beforeMutation.hostStateVersion,
                expectedArtifactFence = AndroidTunnelArtifactLifecycle.ownerFence(
                    beforeMutation.host.artifactLifecycle,
                ),
                authority = afterMutation,
            ),
        )
        val staleVersion = assertThrows(AndroidControlV1OperationException::class.java) {
            fixture.provider.list(request.toBuilder().setPageToken(first.nextPageToken).build())
        }
        assertStaleToken(staleVersion)

        val ttlFixture = fixture(records, now = { now })
        val ttlFirst = ttlFixture.provider.list(request)
        now = NOW + 5 * 60 * 1_000 + 1
        val expiredToken = assertThrows(AndroidControlV1OperationException::class.java) {
            ttlFixture.provider.list(request.toBuilder().setPageToken(ttlFirst.nextPageToken).build())
        }
        assertStaleToken(expiredToken)

        now = NOW
        val futureFixture = fixture(records, now = { now })
        val futureFirst = futureFixture.provider.list(request)
        now = NOW - 5 * 60 * 1_000 - 1
        val futureToken = assertThrows(AndroidControlV1OperationException::class.java) {
            futureFixture.provider.list(request.toBuilder().setPageToken(futureFirst.nextPageToken).build())
        }
        assertOperationError(futureToken, ErrorCode.ERROR_CODE_INVALID_ARGUMENT, ErrorOrigin.ERROR_ORIGIN_TRANSPORT)
    }

    @Test
    fun `list rejects unsigned overflow unsupported states duplicates and malformed tokens`() {
        val fixture = fixture(listOf(record(1)))
        val cases = listOf(
            ListHostCommandsRequest.newBuilder().setPageSize(-1).build(),
            ListHostCommandsRequest.newBuilder().setPageSize(257).build(),
            ListHostCommandsRequest.newBuilder()
                .addStates(MutationState.MUTATION_STATE_COMMITTED)
                .addStates(MutationState.MUTATION_STATE_COMMITTED)
                .build(),
            ListHostCommandsRequest.newBuilder().addStates(MutationState.MUTATION_STATE_UNSPECIFIED).build(),
            ListHostCommandsRequest.newBuilder().addStates(MutationState.MUTATION_STATE_NOT_FOUND).build(),
            ListHostCommandsRequest.newBuilder().setPageToken("not+a+base64url+token").build(),
            ListHostCommandsRequest.newBuilder().setPageToken("a".repeat(513)).build(),
        )
        cases.forEach { request ->
            val error = assertThrows(AndroidControlV1OperationException::class.java) {
                fixture.provider.list(request)
            }
            assertOperationError(error, ErrorCode.ERROR_CODE_INVALID_ARGUMENT, ErrorOrigin.ERROR_ORIGIN_TRANSPORT)
        }
        assertEquals(0, fixture.store.commitCount)
    }

    @Test
    fun `provider maps missing Store authority to bootstrap precondition`() {
        val missing = provider(FakePlatformStateStore(null))
        val notBootstrapped = assertThrows(AndroidControlV1OperationException::class.java) {
            missing.list(ListHostCommandsRequest.getDefaultInstance())
        }
        assertOperationError(
            notBootstrapped,
            ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
            ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
        )
        assertFalse(notBootstrapped.retryable)
    }

    @Test
    fun `provider maps Store corruption to non-retryable persistence failure`() {
        val corrupt = provider(
            FakePlatformStateStore(
                authority = null,
                loadFailure = AndroidPlatformStateStoreCorruptException("secret database path"),
            ),
        )
        val corruptError = assertThrows(AndroidControlV1OperationException::class.java) {
            corrupt.list(ListHostCommandsRequest.getDefaultInstance())
        }
        assertOperationError(
            corruptError,
            ErrorCode.ERROR_CODE_PERSISTENCE_FAILED,
            ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
        )
        assertFalse(corruptError.retryable)
        assertFalse(corruptError.message.contains("secret"))
    }

    @Test
    fun `provider maps unavailable Store reads to retryable persistence failure`() {
        val unreadable = provider(
            FakePlatformStateStore(
                authority = null,
                loadFailure = AndroidPlatformStateStoreException(
                    "secret path",
                    IOException("database unavailable"),
                ),
            ),
        )
        val readError = assertThrows(AndroidControlV1OperationException::class.java) {
            unreadable.list(ListHostCommandsRequest.getDefaultInstance())
        }
        assertOperationError(
            readError,
            ErrorCode.ERROR_CODE_PERSISTENCE_FAILED,
            ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
        )
        assertTrue(readError.retryable)
        assertFalse(readError.message.contains("secret"))
    }

    @Test
    fun `list rejects non-positive snapshot evidence from platform providers`() {
        val zeroFloor = fixture(emptyList(), floor = 0)
        val floorError = assertThrows(AndroidControlV1ProviderDataException::class.java) {
            zeroFloor.provider.list(ListHostCommandsRequest.getDefaultInstance())
        }
        assertEquals("list_host_commands.dedupe_floor_unix_ms", floorError.field)

        val zeroClock = fixture(emptyList(), now = { 0 })
        val clockError = assertThrows(AndroidControlV1ProviderDataException::class.java) {
            zeroClock.provider.list(ListHostCommandsRequest.getDefaultInstance())
        }
        assertEquals("list_host_commands.snapshot_unix_ms", clockError.field)
        assertEquals(0, zeroFloor.store.commitCount)
        assertEquals(0, zeroClock.store.commitCount)
    }

    @Test
    fun `mapper rejects a non-expired terminal record outside the protocol recovery horizon`() {
        val invalid = record(
            nonce = 0x55,
            expires = NOW + 1_000,
            state = AndroidHostCommandState.Committed,
            phase = AndroidHostCommandPhase.Settled,
            updated = NOW + 1_001,
            terminal = NOW + 1_001,
        )
        val fixture = fixture(listOf(invalid), now = { NOW })

        val error = assertThrows(AndroidControlV1ProviderDataException::class.java) {
            fixture.provider.query(query(invalid.ref))
        }
        assertEquals("host_command_receipt", error.field)
        assertEquals(0, fixture.store.commitCount)
    }

    @Test
    fun `nonterminal records project canonical expiry after the recovery window`() {
        val running = record(
            nonce = 0x54,
            created = NOW - 2_000,
            expires = NOW - 1_000,
            state = AndroidHostCommandState.Running,
            phase = AndroidHostCommandPhase.Dispatched,
            updated = NOW - 1_500,
            terminal = null,
        )

        val command = AndroidControlV1HostCommandProtoMapper.receipt(
            record = running,
            witness = AndroidHostStateVersion(HOST_LINEAGE, 12),
            observedUnixMs = NOW,
            replayed = false,
        )

        assertEquals(MutationState.MUTATION_STATE_EXPIRED, command.state)
        assertEquals(running.ref.expiresUnixMs, command.updatedUnixMs)
        assertEquals(running.ref.expiresUnixMs, command.terminalUnixMs)
        assertFalse(command.hasTerminalError())
    }

    @Test
    fun `late terminal records project canonical expiry after the recovery window`() {
        val late = record(
            nonce = 0x56,
            created = NOW - 2_000,
            expires = NOW - 1_000,
            state = AndroidHostCommandState.RejectedTerminal,
            phase = AndroidHostCommandPhase.Settled,
            updated = NOW - 500,
            terminal = NOW - 500,
            error = AndroidHostCommandError(
                AndroidHostCommandErrorCode.Cancelled,
                "late internal settlement",
                false,
            ),
        )
        val fixture = fixture(listOf(late))

        val command = fixture.provider.query(query(late.ref)).command

        assertEquals(MutationState.MUTATION_STATE_EXPIRED, command.state)
        assertEquals(late.ref.expiresUnixMs, command.updatedUnixMs)
        assertEquals(late.ref.expiresUnixMs, command.terminalUnixMs)
        assertFalse(command.hasTerminalError())
        assertEquals(0, fixture.store.commitCount)
    }

    private fun fixture(
        records: List<AndroidHostCommandRecord>,
        generation: Long = 11,
        floor: Long = DEFAULT_FLOOR,
        now: () -> Long = { NOW },
    ): Fixture {
        val commands = records.associateBy { it.ref.logicalID }
        val authority = AndroidPlatformStateAuthority(
            host = AndroidHostDurableAggregate(
                version = AndroidHostStateVersion(HOST_LINEAGE, generation),
                commands = commands,
                effectHistories = commands.mapValues { emptyList<AndroidHostCommandEffect>() },
                lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(null, null),
                artifactLifecycle = AndroidTunnelArtifactLifecycle.empty(),
                tunnelPhase = null,
                dedupeFloorUnixMs = floor,
            ),
            tunnelSession = null,
            corruptTunnelSnapshot = null,
            preferences = AndroidPlatformPreferences("en", smartRouting = true, generation = 1),
            permissionRequests = emptyList(),
            dedupeFloorUnixMs = floor,
        )
        val store = FakePlatformStateStore(authority)
        val repository = AndroidPlatformStateRepository(store)
        return Fixture(
            store = store,
            repository = repository,
            provider = AndroidRepositoryControlV1HostCommandQueries(repository, clock = now),
        )
    }

    private fun provider(store: FakePlatformStateStore): AndroidRepositoryControlV1HostCommandQueries =
        AndroidRepositoryControlV1HostCommandQueries(AndroidPlatformStateRepository(store)) { NOW }

    private fun record(
        nonce: Int,
        created: Long = NOW - 100,
        expires: Long = NOW + DAY,
        operation: AndroidHostCommandOperation = AndroidHostCommandOperation.StartTunnel,
        state: AndroidHostCommandState = AndroidHostCommandState.Committed,
        phase: AndroidHostCommandPhase = if (state.terminal) {
            AndroidHostCommandPhase.Settled
        } else {
            AndroidHostCommandPhase.Preparing
        },
        updated: Long = if (state.terminal) created + 1 else created,
        terminal: Long? = updated.takeIf { state.terminal },
        target: AndroidTunnelSessionCursor? = null,
        error: AndroidHostCommandError? = null,
    ): AndroidHostCommandRecord = AndroidHostCommandRecord(
        ref = ref(nonce, created, expires, operation),
        canonicalPayload = CANONICAL_PAYLOAD,
        phase = phase,
        state = state,
        createdUnixMs = created,
        updatedUnixMs = updated,
        terminalUnixMs = terminal,
        targetSession = target,
        resultJSON = if (state == AndroidHostCommandState.Committed) "{}" else null,
        error = error,
    )

    private fun ref(
        nonce: Int,
        created: Long = NOW - 100,
        expires: Long = NOW + DAY,
        operation: AndroidHostCommandOperation = AndroidHostCommandOperation.StartTunnel,
    ): AndroidHostCommandRef {
        val suffix = nonce.toString(16).padStart(32, '0')
        return AndroidHostCommandRef(
            logicalID = "m1:$created:$expires:$suffix",
            operation = operation,
            payloadFingerprint = PAYLOAD_FINGERPRINT,
            createdUnixMs = created,
            expiresUnixMs = expires,
        )
    }

    private fun query(ref: AndroidHostCommandRef): QueryHostCommandRequest =
        QueryHostCommandRequest.newBuilder().setRef(protoRef(ref)).build()

    private fun protoRef(ref: AndroidHostCommandRef): MutationRef = MutationRef.newBuilder()
        .setLogicalId(ref.logicalID)
        .setOperation(
            when (ref.operation) {
                AndroidHostCommandOperation.UpdateUiPreferences -> Operation.OPERATION_UPDATE_UI_PREFERENCES
                AndroidHostCommandOperation.ApplyTunnelPreferences -> Operation.OPERATION_APPLY_TUNNEL_PREFERENCES
                AndroidHostCommandOperation.StartTunnel -> Operation.OPERATION_START_TUNNEL
                AndroidHostCommandOperation.StopTunnel -> Operation.OPERATION_STOP_TUNNEL
                AndroidHostCommandOperation.RecoverTunnelSession -> Operation.OPERATION_RECOVER_TUNNEL_SESSION
                AndroidHostCommandOperation.ReconcileCoreRuntimeMutation,
                AndroidHostCommandOperation.ReconcileCoreRuntimeSnapshot,
                AndroidHostCommandOperation.RestoreNativeRuntime,
                -> error(
                    "internal command has no control.v1 Host ref",
                )
            },
        )
        .setPayloadFingerprint(ref.payloadFingerprint)
        .setCreatedUnixMs(ref.createdUnixMs)
        .setExpiresUnixMs(ref.expiresUnixMs)
        .build()

    private fun assertStaleToken(error: AndroidControlV1OperationException) {
        assertOperationError(error, ErrorCode.ERROR_CODE_CONFLICT, ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST)
        assertTrue(error.retryable)
        assertEquals("list_host_commands.page_token", error.violations.single().field)
    }

    private fun assertOperationError(
        error: AndroidControlV1OperationException,
        code: ErrorCode,
        origin: ErrorOrigin,
    ) {
        assertEquals(code, error.code)
        assertEquals(origin, error.origin)
    }

    private data class Fixture(
        val store: FakePlatformStateStore,
        val repository: AndroidPlatformStateRepository,
        val provider: AndroidRepositoryControlV1HostCommandQueries,
    )

    private class FakePlatformStateStore(
        var authority: AndroidPlatformStateAuthority?,
        private val loadFailure: AndroidPlatformStateStoreException? = null,
    ) : AndroidPlatformStateStore {
        var loadCount = 0
            private set
        var commitCount = 0
            private set

        override fun load(): AndroidPlatformStateAuthority? {
            loadCount += 1
            loadFailure?.let { throw it }
            return authority
        }

        override fun installIfAbsent(
            initial: AndroidPlatformStateAuthorityInstall,
        ): AndroidPlatformStateInstallResult {
            commitCount += 1
            throw AssertionError("read-only query provider attempted Store installation")
        }

        override fun commit(
            candidate: AndroidPlatformStateAuthorityCommit,
        ): AndroidPlatformStateCommitResult {
            commitCount += 1
            val current = authority
                ?: throw AndroidPlatformStateStoreValidationException("authority is absent")
            if (
                current.hostStateVersion != candidate.expectedHostStateVersion ||
                AndroidTunnelArtifactLifecycle.ownerFence(current.host.artifactLifecycle) !=
                candidate.expectedArtifactFence
            ) {
                return AndroidPlatformStateCommitResult.Conflict(current.hostStateVersion)
            }
            authority = candidate.authority
            return AndroidPlatformStateCommitResult.Committed(candidate.authority.hostStateVersion)
        }

        override fun readArtifact(identity: AndroidTunnelArtifactContentIdentity): ByteArray? = null

        override fun commitPermissionResult(
            expectedHostStateVersion: AndroidHostStateVersion,
            requestCode: Int,
            expectedSessionRef: AndroidTunnelSessionRef,
            expectedRequestedUnixMs: Long,
            granted: Boolean,
        ): AndroidPlatformPermissionResultCommitResult {
            commitCount += 1
            throw AssertionError("read-only query provider attempted permission commit")
        }

        override fun close() = Unit
    }

    private companion object {
        const val NOW = 1_735_689_600_000L
        const val DAY = 24L * 60 * 60 * 1_000
        const val DEFAULT_FLOOR = NOW - 30L * DAY
        const val HOST_LINEAGE = "h1:11111111111111111111111111111111"
        const val CANONICAL_PAYLOAD = "{}"
        const val PAYLOAD_FINGERPRINT =
            "sha256:44136fa355b3678a1146ad16f7e8649e94fb4fc21fe77e8310c060f61caaff8a"
    }
}
