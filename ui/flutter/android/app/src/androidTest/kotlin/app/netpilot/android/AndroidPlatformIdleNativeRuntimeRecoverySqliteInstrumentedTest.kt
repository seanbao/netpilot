package app.netpilot.android

import android.database.sqlite.SQLiteDatabase
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import java.util.UUID
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith

@RunWith(AndroidJUnit4::class)
class AndroidPlatformIdleNativeRuntimeRecoverySqliteInstrumentedTest {
    private val context = InstrumentationRegistry.getInstrumentation().targetContext

    @Test
    fun plainRetiredCannotAttachOrRestoreUntilExactPhysicalAbandonmentCheckpoint() =
        withDatabase { db, authorityAccess ->
            install(db, authorityAccess, activeAuthority())
            val detached = activateDetached(db)
            val native = AndroidPlatformNativeRuntimeProofSqliteDataAccess(db)
            val firstIdentity = AndroidPlatformNativeRuntimeServiceIdentity(EPOCH, 1)
            val attached = transaction(db) {
                native.attachService(
                    firstIdentity,
                    detached.resourceRevision,
                    PROCESS_STARTED + 1,
                    "runtime:service-attached",
                )
            } as AndroidPlatformNativeRuntimeStoreWriteResult.Applied
            val retired = transaction(db) {
                native.retireService(
                    firstIdentity,
                    attached.value.resourceRevision,
                    PROCESS_STARTED + 2,
                    "runtime:service-retired",
                    "physical abandonment pending",
                )
            } as AndroidPlatformNativeRuntimeStoreWriteResult.Applied
            assertEquals(AndroidPlatformNativeRuntimeDurableLifecycle.Retired, retired.value.lifecycle)
            assertEquals(null, AndroidPlatformNativeRuntimeDetachedFence.from(retired.value, EPOCH))

            val overlappingAttach = transaction(db) {
                native.attachService(
                    AndroidPlatformNativeRuntimeServiceIdentity(EPOCH, 2),
                    retired.value.resourceRevision,
                    PROCESS_STARTED + 3,
                    "runtime:overlapping-attach",
                )
            }
            assertTrue(overlappingAttach is AndroidPlatformNativeRuntimeStoreWriteResult.Conflict)

            val staleConfirm = transaction(db) {
                native.confirmRetiredResourcesAbandoned(
                    firstIdentity,
                    retired.value.resourceRevision - 2,
                    PROCESS_STARTED + 3,
                    "runtime:stale-abandonment",
                )
            }
            assertTrue(staleConfirm is AndroidPlatformNativeRuntimeStoreWriteResult.Conflict)
            val cleaned = transaction(db) {
                native.confirmRetiredResourcesAbandoned(
                    firstIdentity,
                    retired.value.resourceRevision,
                    PROCESS_STARTED + 3,
                    "runtime:resources-abandoned",
                )
            } as AndroidPlatformNativeRuntimeStoreWriteResult.Applied

            assertEquals(AndroidPlatformNativeRuntimeDurableLifecycle.Detached, cleaned.value.lifecycle)
            assertEquals(null, cleaned.value.serviceGeneration)
            assertEquals(null, cleaned.value.detail)
            assertTrue(AndroidPlatformNativeRuntimeDetachedFence.from(cleaned.value, EPOCH) != null)
        }

    @Test
    fun RestoreInsertionWithoutDetachedFenceIsRejected() = withDatabase { db, authorityAccess ->
        val current = activeAuthority()
        install(db, authorityAccess, current)
        val fence = activateDetached(db)
        val candidate = restoreCommit(current, fence)

        val committed = transaction(db) {
            authorityAccess.updateExpected(
                expectedVersion = candidate.expectedHostStateVersion,
                expectedArtifactFence = candidate.expectedArtifactFence,
                expectedNativeRuntimeDetachedFence = null,
                rows = AndroidPlatformStateAuthoritySqlRowCodec.encode(candidate.authority),
                artifactWrites = emptyList(),
            )
        }

        assertFalse(committed)
        assertEquals(0L, restoreCommandCount(db))
        assertEquals(current, decoded(authorityAccess))
    }

    @Test
    fun storeRoutesFenceOmittedRestoreThroughCompleteReverseGate() {
        val databaseName = "platform-restore-route-${UUID.randomUUID()}.db"
        val databaseFile = AndroidSqlitePlatformStateStore.databaseFile(context, databaseName)
        val opened = AndroidSqlitePlatformStateStore.open(context, databaseName)
        try {
            val current = activeAuthority()
            assertEquals(
                AndroidPlatformStateInstallResult.Installed(current),
                opened.installIfAbsent(
                    AndroidPlatformStateAuthorityInstall(
                        authority = current,
                        artifactWrites = listOf(
                            AndroidPlatformArtifactContentWrite(
                                DESCRIPTOR.content,
                                CONFIG.toByteArray(),
                            ),
                        ),
                    ),
                ),
            )
            val activation = opened.activateProcess(
                EPOCH,
                PROCESS_STARTED,
                "runtime:process-activated",
            )
            val fence = requireNotNull(
                AndroidPlatformNativeRuntimeDetachedFence.from(activation.state, EPOCH),
            )
            val fencedRestore = restoreCommit(current, fence)
            val unsafeFenceOmission = fencedRestore.copy(nativeRuntimeDetachedFence = null)
            assertEquals(
                null,
                AndroidPlatformStateAppendAdmissionPolicy.classify(current, fencedRestore),
            )
            assertEquals(
                null,
                AndroidPlatformStateAppendAdmissionPolicy.classify(current, unsafeFenceOmission),
            )

            assertEquals(
                AndroidPlatformStateCommitResult.Conflict(current.hostStateVersion),
                opened.commitFromExpectedAuthority(current, unsafeFenceOmission),
            )
            assertEquals(current, opened.load())
            assertTrue(requireNotNull(opened.load()).host.commands.isEmpty())
        } finally {
            opened.close()
            SQLiteDatabase.deleteDatabase(databaseFile)
        }
    }

    @Test
    fun openStartReceiptBlocksExpiryUntilNativeSettlement() {
        // Use the file-backed production store so reopening runs the full schema check
        // before a replacement process can retire the old receipt.
        for (dispatch in listOf(false, true)) {
            val name = "platform-open-start-${UUID.randomUUID()}.db"
            val file = AndroidSqlitePlatformStateStore.databaseFile(context, name)
            var store = AndroidSqlitePlatformStateStore.open(context, name)
            try {
                val initial = activeAuthority()
                store.installIfAbsent(AndroidPlatformStateAuthorityInstall(
                    initial, listOf(AndroidPlatformArtifactContentWrite(DESCRIPTOR.content, CONFIG.toByteArray())),
                ))
                val activation = store.activateProcess(EPOCH, PROCESS_STARTED, "runtime:activated")
                val detached = requireNotNull(AndroidPlatformNativeRuntimeDetachedFence.from(activation.state, EPOCH))
                val restore = restoreCommit(initial, detached)
                assertTrue(store.commit(restore) is AndroidPlatformStateCommitResult.Committed)
                val ready = restore.authority
                val claimTime = PROCESS_STARTED + 100
                val expiry = claimTime + AndroidPlatformOutboxClaimLeasePolicy.PRODUCTION_NATIVE_LEASE_DURATION_MS
                val change = AndroidHostDurableAggregatePolicy.claimEffect(
                    ready.host, ready.host.effectHistories.values.single().single().effectID,
                    EPOCH.leaseOwner(), expiry, claimTime,
                )
                val claim = requireNotNull(change.claim)
                val current = ready.copy(host = change.next)
                assertTrue(store.commit(AndroidPlatformStateAuthorityCommit(
                    change.expectedVersion, change.expectedArtifactFence, current,
                )) is AndroidPlatformStateCommitResult.Committed)
                val service = AndroidPlatformNativeRuntimeServiceIdentity(EPOCH, 1)
                val attached = store.attachService(service, detached.resourceRevision, claimTime + 1, "service:attach")
                    as AndroidPlatformNativeRuntimeStoreWriteResult.Applied
                val foreground = store.publishForeground(
                    service, true, attached.value.resourceRevision, claimTime + 2, "service:foreground",
                ) as AndroidPlatformNativeRuntimeStoreWriteResult.Applied
                val revision = foreground.value.resourceRevision
                val key = AndroidPlatformNativeRuntimeReceiptKey.forClaim(claim, EPOCH, service.serviceGeneration)
                val registered = AndroidPlatformNativeRuntimeReceipt(
                    key, AndroidPlatformNativeRuntimeReceiptPhase.Registered,
                    resourceRevision = revision, recordedUnixMs = claimTime + 3, externalWitnessID = "service:register",
                )
                assertTrue(store.register(claim, registered, revision) is AndroidPlatformNativeRuntimeStoreWriteResult.Applied)
                if (dispatch) {
                    assertTrue(store.beginDispatch(key, revision, claimTime + 4, "service:dispatch")
                        is AndroidPlatformNativeRuntimeStoreWriteResult.Applied)
                }
                val open = requireNotNull(store.readReceipt(key))
                val proof = AndroidHostCommandEffectProof(
                    proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(claim, AndroidHostCommandEffectProofOutcome.Unknown),
                    claim = claim, outcome = AndroidHostCommandEffectProofOutcome.Unknown,
                    observedUnixMs = expiry, externalWitnessID = "test:expired-start", detail = "Start lease expired",
                )
                val expired = AndroidPlatformStateAuthorityTransitionPolicy.expireNativeStartToUnknown(
                    current, proof, materialization(requireNotNull(current.tunnelSession), requireNotNull(claim.desiredSession)), expiry,
                ) as AndroidPlatformStateAuthorityTransition.Commit
                assertEquals(
                    AndroidPlatformStateCommitResult.Conflict(current.hostStateVersion),
                    store.commitFromExpectedAuthority(current, expired.transaction),
                )
                store.close()
                store = AndroidSqlitePlatformStateStore.open(context, name)
                assertEquals(current, store.load())
                assertEquals(open, store.readReceipt(key))
                assertEquals(null, store.readProof(key))
                if (dispatch) {
                    // A late native completion is still allowed to seal the original dispatch.
                    val terminal = open.copy(
                        phase = AndroidPlatformNativeRuntimeReceiptPhase.Unknown,
                        resourceRevision = open.resourceRevision + 1, recordedUnixMs = expiry + 1,
                        externalWitnessID = "service:cancelled", detail = "cancelled during startup",
                    )
                    assertTrue(store.completeDispatch(key, open.resourceRevision, terminal)
                        is AndroidPlatformNativeRuntimeStoreWriteResult.Applied)
                } else {
                    // Keeping the expired claim confers no right to begin native work.
                    assertTrue(store.beginDispatch(key, revision, expiry, "service:late")
                        is AndroidPlatformNativeRuntimeStoreWriteResult.Conflict)
                    val replacement = AndroidPlatformNativeRuntimeProcessEpoch("pe1:${"b".repeat(64)}")
                    assertEquals(1, store.activateProcess(replacement, expiry + 1, "runtime:replacement").runtimeLostReceipts)
                }
                assertTrue(store.commit(expired.transaction) is AndroidPlatformStateCommitResult.Committed)
                assertEquals(expired.transaction.authority, store.load())
            } finally {
                store.close()
                SQLiteDatabase.deleteDatabase(file)
            }
        }
    }

    @Test
    fun exactDetachedFenceAtomicallyCommitsOneReadyRestore() = withDatabase { db, authorityAccess ->
        val current = activeAuthority()
        install(db, authorityAccess, current)
        val fence = activateDetached(db)
        val candidate = restoreCommit(current, fence)

        val committed = transaction(db) {
            authorityAccess.updateExpected(
                expectedVersion = candidate.expectedHostStateVersion,
                expectedArtifactFence = candidate.expectedArtifactFence,
                expectedNativeRuntimeDetachedFence = fence,
                rows = AndroidPlatformStateAuthoritySqlRowCodec.encode(candidate.authority),
                artifactWrites = emptyList(),
            )
        }

        assertTrue(committed)
        assertEquals(1L, restoreCommandCount(db))
        val durable = decoded(authorityAccess)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Recovering, durable.host.artifactLifecycle.phase)
        assertEquals(
            AndroidHostCommandEffectState.Ready,
            durable.host.effectHistories.values.single().single().state,
        )
    }

    @Test
    fun wrongDetachedFenceCannotAliasDeterministicRestoreIdentity() =
        withDatabase { db, authorityAccess ->
            val current = activeAuthority()
            install(db, authorityAccess, current)
            val fence = activateDetached(db)
            val candidate = restoreCommit(current, fence)
            val wrongFence = fence.copy(externalWitnessID = "runtime:different-detached-proof")

            val committed = transaction(db) {
                authorityAccess.updateExpected(
                    expectedVersion = candidate.expectedHostStateVersion,
                    expectedArtifactFence = candidate.expectedArtifactFence,
                    expectedNativeRuntimeDetachedFence = wrongFence,
                    rows = AndroidPlatformStateAuthoritySqlRowCodec.encode(candidate.authority),
                    artifactWrites = emptyList(),
                )
            }

            assertFalse(committed)
            assertEquals(0L, restoreCommandCount(db))
            assertEquals(current, decoded(authorityAccess))
        }

    @Test
    fun concurrentServiceAttachInvalidatesFenceAndLeavesNoRestore() =
        withDatabase { db, authorityAccess ->
            val current = activeAuthority()
            install(db, authorityAccess, current)
            val fence = activateDetached(db)
            val candidate = restoreCommit(current, fence)
            val native = AndroidPlatformNativeRuntimeProofSqliteDataAccess(db)

            transaction(db) {
                val attached = native.attachService(
                    identity = AndroidPlatformNativeRuntimeServiceIdentity(EPOCH, 1),
                    expectedRevision = fence.resourceRevision,
                    nowUnixMs = PROCESS_STARTED + 1,
                    externalWitnessID = "runtime:service-attached",
                )
                assertTrue(attached is AndroidPlatformNativeRuntimeStoreWriteResult.Applied)
            }

            val committed = transaction(db) {
                authorityAccess.updateExpected(
                    expectedVersion = candidate.expectedHostStateVersion,
                    expectedArtifactFence = candidate.expectedArtifactFence,
                    expectedNativeRuntimeDetachedFence = fence,
                    rows = AndroidPlatformStateAuthoritySqlRowCodec.encode(candidate.authority),
                    artifactWrites = emptyList(),
                )
            }

            assertFalse(committed)
            assertEquals(0L, restoreCommandCount(db))
            assertEquals(current, decoded(authorityAccess))
        }

    @Test
    fun sameDetachedFenceCannotInsertSecondRestore() = withDatabase { db, authorityAccess ->
        val current = activeAuthority()
        install(db, authorityAccess, current)
        val fence = activateDetached(db)
        val candidate = restoreCommit(current, fence)
        val rows = AndroidPlatformStateAuthoritySqlRowCodec.encode(candidate.authority)

        assertTrue(transaction(db) {
            authorityAccess.updateExpected(
                expectedVersion = candidate.expectedHostStateVersion,
                expectedArtifactFence = candidate.expectedArtifactFence,
                expectedNativeRuntimeDetachedFence = fence,
                rows = rows,
                artifactWrites = emptyList(),
            )
        })
        assertFalse(transaction(db) {
            authorityAccess.updateExpected(
                expectedVersion = candidate.expectedHostStateVersion,
                expectedArtifactFence = candidate.expectedArtifactFence,
                expectedNativeRuntimeDetachedFence = fence,
                rows = rows,
                artifactWrites = emptyList(),
            )
        })

        assertEquals(1L, restoreCommandCount(db))
        assertEquals(candidate.authority, decoded(authorityAccess))
    }

    private fun activeAuthority(): AndroidPlatformStateAuthority = AndroidPlatformStateAuthority(
        host = AndroidHostDurableAggregate(
            version = HOST_VERSION,
            commands = emptyMap(),
            effectHistories = emptyMap(),
            lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(null, null),
            artifactLifecycle = AndroidTunnelArtifactLifecycle.restoreStable(OLD_OWNER),
            tunnelPhase = AndroidTunnelSessionPhase.Active,
            dedupeFloorUnixMs = 1,
        ),
        tunnelSession = AndroidTunnelSession(
            phase = AndroidTunnelSessionPhase.Active,
            ref = OLD_CURSOR.ref,
            revision = OLD_CURSOR.revision,
            config = CONFIG,
            configHash = HASH,
            profileID = "profile-1",
            smartRouting = true,
            clashPort = 39_100,
            updatedAt = OLD_CURSOR.updatedUnixMs,
            runtimeApply = AndroidRuntimeApplyOutcome.applied(CORE_VERSION),
            configCoreStateVersion = CORE_VERSION,
        ),
        corruptTunnelSnapshot = null,
        preferences = null,
        permissionRequests = emptyList(),
        dedupeFloorUnixMs = 1,
    )

    private fun restoreCommit(
        current: AndroidPlatformStateAuthority,
        fence: AndroidPlatformNativeRuntimeDetachedFence,
    ): AndroidPlatformStateAuthorityCommit {
        val identity = AndroidPlatformIdleNativeRuntimeRecoveryIdentityPolicy.create(
            fence,
            OLD_CURSOR,
            current.dedupeFloorUnixMs,
        )
        val ref = identity.ref
        val desiredCursor = AndroidPlatformHostCommandIdentityPolicy.runtimeRecoveryDesiredCursor(
            ref,
            OLD_CURSOR,
            PROCESS_STARTED,
        )
        val command = AndroidHostCommandRecord(
            ref = ref,
            canonicalPayload = identity.canonicalPayload,
            phase = AndroidHostCommandPhase.Dispatched,
            state = AndroidHostCommandState.Running,
            createdUnixMs = ref.createdUnixMs,
            updatedUnixMs = ref.createdUnixMs,
            terminalUnixMs = null,
            targetSession = OLD_CURSOR,
        )
        val candidate = AndroidHostDurableAggregatePolicy.reserveAndEnqueue(
            aggregate = current.host,
            command = command,
            firstEffect = AndroidHostDurableEffectSpec(
                effectID = AndroidPlatformHostCommandIdentityPolicy.effectID(ref, 1),
                kind = AndroidHostCommandEffectKind.StartNativeTunnel,
                targetSession = OLD_CURSOR,
                desiredSession = desiredCursor,
                desiredArtifact = DESCRIPTOR,
            ),
            nowUnixMs = PROCESS_STARTED,
        )
        val session = requireNotNull(current.tunnelSession)
        val applied = materialization(session, OLD_CURSOR)
        val desired = materialization(session, desiredCursor)
        val projection = AndroidPlatformTunnelSessionTransitionPolicy.runtimeRecoveryDesired(
            AndroidPlatformTunnelSessionProjection(current.host.version, session, null),
            candidate.next.version,
            applied,
            desired,
        )
        val next = AndroidPlatformStateAuthority(
            host = candidate.next,
            tunnelSession = projection.tunnelSession,
            corruptTunnelSnapshot = null,
            preferences = current.preferences,
            permissionRequests = emptyList(),
            dedupeFloorUnixMs = candidate.next.dedupeFloorUnixMs,
        )
        return AndroidPlatformStateAuthorityCommit(
            expectedHostStateVersion = current.host.version,
            expectedArtifactFence = AndroidTunnelArtifactLifecycle.ownerFence(
                current.host.artifactLifecycle,
            ),
            authority = next,
            nativeRuntimeDetachedFence = fence,
        )
    }

    private fun materialization(
        session: AndroidTunnelSession,
        cursor: AndroidTunnelSessionCursor,
    ) = AndroidPlatformTunnelSessionMaterialization(
        cursor = cursor,
        descriptor = DESCRIPTOR,
        config = requireNotNull(session.config),
        profileID = requireNotNull(session.profileID),
        clashPort = requireNotNull(session.clashPort),
    )

    private fun install(
        db: SQLiteDatabase,
        access: AndroidPlatformStateAuthoritySqliteDataAccess,
        authority: AndroidPlatformStateAuthority,
    ) = transaction(db) {
        access.insertInitial(
            AndroidPlatformStateAuthoritySqlRowCodec.encode(authority),
            listOf(AndroidPlatformArtifactContentWrite(DESCRIPTOR.content, CONFIG.toByteArray())),
        )
    }

    private fun activateDetached(db: SQLiteDatabase): AndroidPlatformNativeRuntimeDetachedFence =
        transaction(db) {
            val native = AndroidPlatformNativeRuntimeProofSqliteDataAccess(db)
            val activation = native.activateProcess(
                EPOCH,
                PROCESS_STARTED,
                "runtime:process-activated",
            )
            requireNotNull(AndroidPlatformNativeRuntimeDetachedFence.from(activation.state, EPOCH))
        }

    private fun decoded(access: AndroidPlatformStateAuthoritySqliteDataAccess) =
        AndroidPlatformStateAuthoritySqlRowCodec.decode(requireNotNull(access.readRows()))

    private fun restoreCommandCount(db: SQLiteDatabase): Long = db.rawQuery(
        "SELECT count(*) FROM host_commands WHERE operation = ?",
        arrayOf(AndroidHostCommandOperation.RestoreNativeRuntime.protoSymbol),
    ).use { cursor ->
        check(cursor.moveToFirst())
        cursor.getLong(0)
    }

    private inline fun <Result> transaction(
        db: SQLiteDatabase,
        block: () -> Result,
    ): Result {
        db.beginTransaction()
        return try {
            block().also { db.setTransactionSuccessful() }
        } finally {
            db.endTransaction()
        }
    }

    private inline fun withDatabase(
        block: (SQLiteDatabase, AndroidPlatformStateAuthoritySqliteDataAccess) -> Unit,
    ) {
        val db = SQLiteDatabase.create(null)
        try {
            db.execSQL("PRAGMA foreign_keys = ON")
            AndroidPlatformStateSqliteSchema.create(
                db,
                AndroidPlatformStateSqliteSchema.readCanonicalSQL(context),
            )
            db.version = AndroidPlatformStateSqliteSchema.DATABASE_VERSION
            block(db, AndroidPlatformStateAuthoritySqliteDataAccess(db))
        } finally {
            db.close()
        }
    }

    private companion object {
        const val CONFIG = "{}"
        const val HASH = "44136fa355b3678a1146ad16f7e8649e94fb4fc21fe77e8310c060f61caaff8a"
        const val PROCESS_STARTED = 10_000L
        val EPOCH = AndroidPlatformNativeRuntimeProcessEpoch("pe1:${"a".repeat(64)}")
        val HOST_VERSION = AndroidHostStateVersion("h1:${"1".repeat(32)}", 1)
        val CORE_VERSION = AndroidCoreStateVersion("s1:${"2".repeat(32)}", 7)
        val OLD_CURSOR = AndroidTunnelSessionCursor(
            AndroidTunnelSessionRef("3".repeat(64), 4),
            revision = 9,
            updatedUnixMs = 9_000,
        )
        val DESCRIPTOR = AndroidTunnelArtifactDescriptor(
            AndroidTunnelArtifactContentIdentity(HASH, CONFIG.toByteArray().size.toLong()),
            AndroidTunnelArtifactProvenance(CORE_VERSION, smartRouting = true),
        )
        val OLD_OWNER = AndroidTunnelArtifactOwner(OLD_CURSOR, DESCRIPTOR)
    }
}
