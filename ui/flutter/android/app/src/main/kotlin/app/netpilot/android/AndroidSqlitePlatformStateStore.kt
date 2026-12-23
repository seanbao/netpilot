package app.netpilot.android

import android.content.Context
import android.content.ContextWrapper
import android.database.DatabaseErrorHandler
import android.database.sqlite.SQLiteDatabase
import android.database.sqlite.SQLiteDatabaseCorruptException
import android.database.sqlite.SQLiteException
import android.database.sqlite.SQLiteOpenHelper
import java.io.File
import java.util.concurrent.locks.ReentrantReadWriteLock
import kotlin.concurrent.read
import kotlin.concurrent.write

/**
 * Normalized Android platform authority in no-backup storage.
 *
 * WAL is an implementation journal of this one SQLite authority, not a second application-level
 * state source. All writes use FULL synchronous transactions and exact HostStateVersion CAS.
 */
internal class AndroidSqlitePlatformStateStore private constructor(
    private val helper: AndroidPlatformStateSQLiteOpenHelper,
) : AndroidPlatformStateStore,
    AndroidPlatformNativeRuntimeProofStore,
    AndroidRoutingPolicyAuthorityHandoffStore {
    private val lifecycleLock = ReentrantReadWriteLock()
    private var closed = false

    init {
        val configuration = AndroidPlatformStateSqliteSchema.configuration(database())
        if (!configuration.productionReady) {
            close()
            throw AndroidPlatformStateStoreCorruptException(
                "platform-state SQLite is not WAL/FULL/foreign-key configured: $configuration",
            )
        }
    }

    override fun load(): AndroidPlatformStateAuthority? = whileOpen {
        read("load") { access ->
            AndroidPlatformStateStableSnapshotReader.read(
                maxAttempts = MAX_SNAPSHOT_ATTEMPTS,
                readVersion = access::readHostStateVersion,
                readRows = access::readAuthority,
                rowsVersion = { authority -> authority.hostStateVersion },
                structuralFailure = AndroidPlatformStateSnapshotFailurePolicy::isStructural,
            )
        }
    }

    override fun installIfAbsent(
        initial: AndroidPlatformStateAuthorityInstall,
    ): AndroidPlatformStateInstallResult = whileOpen {
        val rows = AndroidPlatformStateAuthoritySqlRowCodec.encode(initial.authority)
        write("install") { access ->
            val existing = access.readHostStateVersion()
            if (existing != null) {
                val winner = access.readAuthority()
                    ?: throw AndroidPlatformStateStoreCorruptException(
                        "installed platform state has no normalized rows",
                    )
                WriteDecision(
                    AndroidPlatformStateInstallResult.AlreadyInstalled(
                        winner,
                    ),
                    commit = false,
                )
            } else {
                access.insertInitial(rows, initial.artifactWrites)
                WriteDecision(
                    AndroidPlatformStateInstallResult.Installed(owned(initial.authority)),
                    commit = true,
                )
            }
        }
    }

    override fun commit(
        candidate: AndroidPlatformStateAuthorityCommit,
    ): AndroidPlatformStateCommitResult = commitCandidate(
        expectedAuthority = null,
        candidate = candidate,
    )

    override fun commitFromExpectedAuthority(
        expectedAuthority: AndroidPlatformStateAuthority,
        candidate: AndroidPlatformStateAuthorityCommit,
    ): AndroidPlatformStateCommitResult = commitCandidate(
        expectedAuthority = expectedAuthority,
        candidate = candidate,
    )

    private fun commitCandidate(
        expectedAuthority: AndroidPlatformStateAuthority?,
        candidate: AndroidPlatformStateAuthorityCommit,
    ): AndroidPlatformStateCommitResult = whileOpen {
        val expectedHostStateVersion = candidate.expectedHostStateVersion
        val next = candidate.authority
        requireNextVersion(expectedHostStateVersion, next.hostStateVersion)
        val rows = AndroidPlatformStateAuthoritySqlRowCodec.encode(next)
        val appendAdmission = expectedAuthority?.let { expected ->
            AndroidPlatformStateAppendAdmissionPolicy.classify(expected, candidate)
        }
        val expectedRows = appendAdmission?.let {
            AndroidPlatformStateAuthoritySqlRowCodec.encode(requireNotNull(expectedAuthority))
        }
        write("commit") { access ->
            val current = access.readHostStateVersion()
                ?: throw AndroidPlatformStateStoreValidationException("platform state is not installed")
            if (current != expectedHostStateVersion) {
                WriteDecision(AndroidPlatformStateCommitResult.Conflict(current), commit = false)
            } else {
                val updated = if (appendAdmission != null && expectedRows != null) {
                    access.appendAdmissionExpected(
                        expectedVersion = expectedHostStateVersion,
                        expectedArtifactFence = candidate.expectedArtifactFence,
                        expectedRows = expectedRows,
                        rows = rows,
                        admission = appendAdmission,
                    )
                } else {
                    access.updateExpected(
                        expectedVersion = expectedHostStateVersion,
                        expectedArtifactFence = candidate.expectedArtifactFence,
                        expectedNativeRuntimeFence = candidate.nativeRuntimeFence,
                        expectedNativeRuntimeDetachedFence = candidate.nativeRuntimeDetachedFence,
                        expectedNativeRuntimeTopologyFence = candidate.nativeRuntimeTopologyFence,
                        rows = rows,
                        artifactWrites = candidate.artifactWrites,
                    )
                }
                if (!updated) {
                    val winner = access.readHostStateVersion() ?: current
                    WriteDecision(AndroidPlatformStateCommitResult.Conflict(winner), commit = false)
                } else {
                    WriteDecision(
                        AndroidPlatformStateCommitResult.Committed(next.hostStateVersion),
                        commit = true,
                    )
                }
            }
        }
    }

    override fun commitPermissionResult(
        expectedHostStateVersion: AndroidHostStateVersion,
        requestCode: Int,
        expectedSessionRef: AndroidTunnelSessionRef,
        expectedRequestedUnixMs: Long,
        granted: Boolean,
    ): AndroidPlatformPermissionResultCommitResult = whileOpen {
        require(AndroidHostVpnPermissionPolicy.manages(requestCode)) {
            "permission request code is unmanaged"
        }
        require(TOKEN_PATTERN.matches(expectedSessionRef.token) && expectedSessionRef.generation > 0) {
            "permission callback session ref is invalid"
        }
        require(expectedRequestedUnixMs > 0) { "permission callback epoch is invalid" }
        write("permission result") { access ->
            when (
                val result = access.updatePermissionResultExpected(
                    expectedHostStateVersion,
                    requestCode,
                    expectedSessionRef,
                    expectedRequestedUnixMs,
                    granted,
                )
            ) {
                is AndroidPlatformPermissionResultCommitResult.Committed ->
                    WriteDecision(result, commit = true)
                is AndroidPlatformPermissionResultCommitResult.Replay,
                is AndroidPlatformPermissionResultCommitResult.Conflict,
                -> WriteDecision(result, commit = false)
            }
        }
    }

    override fun readArtifact(identity: AndroidTunnelArtifactContentIdentity): ByteArray? = whileOpen {
        read("artifact read") { access -> access.readArtifact(identity) }
    }

    override fun activateProcess(
        processEpoch: AndroidPlatformNativeRuntimeProcessEpoch,
        nowUnixMs: Long,
        externalWitnessID: String,
    ): AndroidPlatformNativeRuntimeActivation = whileOpen {
        nativeWrite("process activation") { access ->
            val result = access.activateProcess(processEpoch, nowUnixMs, externalWitnessID)
            WriteDecision(result, commit = result.changed)
        }
    }

    override fun attachService(
        identity: AndroidPlatformNativeRuntimeServiceIdentity,
        expectedRevision: Long,
        nowUnixMs: Long,
        externalWitnessID: String,
    ): AndroidPlatformNativeRuntimeStoreWriteResult<AndroidPlatformNativeRuntimeDurableState> =
        nativeMutation("service attach") { access ->
            access.attachService(identity, expectedRevision, nowUnixMs, externalWitnessID)
        }

    override fun publishForeground(
        identity: AndroidPlatformNativeRuntimeServiceIdentity,
        ready: Boolean,
        expectedRevision: Long,
        nowUnixMs: Long,
        externalWitnessID: String,
    ): AndroidPlatformNativeRuntimeStoreWriteResult<AndroidPlatformNativeRuntimeDurableState> =
        nativeMutation("foreground publication") { access ->
            access.publishForeground(identity, ready, expectedRevision, nowUnixMs, externalWitnessID)
        }

    override fun confirmRetiredResourcesAbandoned(
        identity: AndroidPlatformNativeRuntimeServiceIdentity,
        expectedRevision: Long,
        nowUnixMs: Long,
        externalWitnessID: String,
    ): AndroidPlatformNativeRuntimeStoreWriteResult<AndroidPlatformNativeRuntimeDurableState> =
        nativeMutation("retired resource abandonment confirmation") { access ->
            access.confirmRetiredResourcesAbandoned(
                identity,
                expectedRevision,
                nowUnixMs,
                externalWitnessID,
            )
        }

    override fun register(
        claim: AndroidHostCommandEffectClaim,
        receipt: AndroidPlatformNativeRuntimeReceipt,
        expectedStableRevision: Long,
    ): AndroidPlatformNativeRuntimeStoreWriteResult<AndroidPlatformNativeRuntimeReceiptWrite> =
        nativeMutation("receipt registration") { access ->
            access.register(claim, receipt, expectedStableRevision)
        }

    override fun registerRecovery(
        claim: AndroidHostCommandEffectClaim,
        receipt: AndroidPlatformNativeRuntimeReceipt,
        expectedStableRevision: Long,
        recoveryAuthorization: AndroidPlatformNativeRuntimeRecoveryAuthorization,
    ): AndroidPlatformNativeRuntimeStoreWriteResult<AndroidPlatformNativeRuntimeReceiptWrite> =
        nativeMutation("recovery receipt registration") { access ->
            access.register(
                claim,
                receipt,
                expectedStableRevision,
                recoveryAuthorization,
            )
        }

    override fun beginDispatch(
        key: AndroidPlatformNativeRuntimeReceiptKey,
        expectedEvenRevision: Long,
        nowUnixMs: Long,
        externalWitnessID: String,
    ): AndroidPlatformNativeRuntimeStoreWriteResult<AndroidPlatformNativeRuntimeReceiptWrite> =
        nativeMutation("dispatch begin") { access ->
            access.beginDispatch(key, expectedEvenRevision, nowUnixMs, externalWitnessID)
        }

    override fun sealNotObserved(
        claim: AndroidHostCommandEffectClaim,
        nowUnixMs: Long,
        externalWitnessID: String,
    ): AndroidPlatformNativeRuntimeStoreWriteResult<AndroidPlatformNativeRuntimeProofSnapshot> =
        nativeMutation("not-observed seal") { access ->
            access.sealNotObserved(claim, nowUnixMs, externalWitnessID)
        }

    override fun sealOwnerFreeStopNotObserved(
        claim: AndroidHostCommandEffectClaim,
        ownerFreeFence: AndroidPlatformNativeRuntimeDetachedFence,
        nowUnixMs: Long,
        externalWitnessID: String,
    ): AndroidPlatformNativeRuntimeStoreWriteResult<AndroidPlatformNativeRuntimeProofSnapshot> =
        nativeMutation("owner-free Stop not-observed seal") { access ->
            access.sealOwnerFreeStopNotObserved(
                claim,
                ownerFreeFence,
                nowUnixMs,
                externalWitnessID,
            )
        }

    override fun sealSupersededProcessStopNotObserved(
        claim: AndroidHostCommandEffectClaim,
        supersedingProcessEpoch: AndroidPlatformNativeRuntimeProcessEpoch,
        ownerFreeFence: AndroidPlatformNativeRuntimeStableStateFence,
        nowUnixMs: Long,
        externalWitnessID: String,
    ): AndroidPlatformNativeRuntimeStoreWriteResult<AndroidPlatformNativeRuntimeProofSnapshot> =
        nativeMutation("superseded-process Stop not-observed seal") { access ->
            access.sealSupersededProcessStopNotObserved(
                claim = claim,
                supersedingProcessEpoch = supersedingProcessEpoch,
                ownerFreeFence = ownerFreeFence,
                nowUnixMs = nowUnixMs,
                externalWitnessID = externalWitnessID,
            )
        }

    override fun completeDispatch(
        key: AndroidPlatformNativeRuntimeReceiptKey,
        expectedOddRevision: Long,
        terminalReceipt: AndroidPlatformNativeRuntimeReceipt,
    ): AndroidPlatformNativeRuntimeStoreWriteResult<AndroidPlatformNativeRuntimeReceiptWrite> =
        nativeMutation("dispatch completion") { access ->
            access.completeDispatch(key, expectedOddRevision, terminalReceipt)
        }

    override fun retireService(
        identity: AndroidPlatformNativeRuntimeServiceIdentity,
        expectedRevision: Long,
        nowUnixMs: Long,
        externalWitnessID: String,
        detail: String,
    ): AndroidPlatformNativeRuntimeStoreWriteResult<AndroidPlatformNativeRuntimeDurableState> =
        nativeMutation("service retirement") { access ->
            access.retireService(identity, expectedRevision, nowUnixMs, externalWitnessID, detail)
        }

    override fun readRuntime(): AndroidPlatformNativeRuntimeDurableState? = whileOpen {
        nativeRead("runtime read", AndroidPlatformNativeRuntimeProofSqliteDataAccess::readRuntime)
    }

    override fun readReceipt(
        key: AndroidPlatformNativeRuntimeReceiptKey,
    ): AndroidPlatformNativeRuntimeReceipt? = whileOpen {
        nativeRead("receipt read") { access -> access.readReceipt(key)?.receipt }
    }

    override fun readProof(
        key: AndroidPlatformNativeRuntimeReceiptKey,
    ): AndroidPlatformNativeRuntimeProofSnapshot? = whileOpen {
        nativeRead("proof read") { access -> access.readProof(key) }
    }

    override fun readProof(
        claim: AndroidHostCommandEffectClaim,
    ): AndroidPlatformNativeRuntimeProofSnapshot? = whileOpen {
        nativeRead("claim proof read") { access -> access.readProof(claim) }
    }

    override fun readRecoveryProof(
        authorization: AndroidPlatformNativeRuntimeRecoveryAuthorization,
        currentProcessEpoch: AndroidPlatformNativeRuntimeProcessEpoch,
    ): AndroidPlatformNativeRuntimeProofSnapshot? = whileOpen {
        nativeRead("recovery proof read") { access ->
            access.readRecoveryProof(authorization, currentProcessEpoch)
        }
    }

    override fun pruneTerminalReceipts(updatedBeforeUnixMs: Long): Int = whileOpen {
        nativeWrite("receipt GC") { access ->
            val deleted = access.pruneTerminalReceipts(updatedBeforeUnixMs)
            WriteDecision(deleted, commit = deleted > 0)
        }
    }

    internal fun sqliteDiagnostics(): AndroidPlatformStateSqliteDiagnostics = whileOpen {
        read("diagnostics") { access ->
            AndroidPlatformStateSqliteDiagnostics(
                configuration = AndroidPlatformStateSqliteSchema.configuration(database()),
                artifacts = access.artifactStats(),
            )
        }
    }

    override fun loadRoutingPolicyHandoff(): AndroidRoutingPolicyAuthorityHandoff = whileOpen {
		read("routing-policy handoff read") { access ->
			access.readRoutingPolicyHandoff()
				?: throw AndroidPlatformStateStoreCorruptException(
					"installed platform state has no routing-policy handoff row",
				)
		}
	}

	override fun reserveRoutingPolicyAdoption(
		expected: AndroidRoutingPolicyAuthorityHandoff,
		logicalID: String,
		expectedCoreStateVersion: AndroidCoreStateVersion,
	): AndroidRoutingPolicyAuthorityHandoff = routingPolicyHandoffWrite(
		"routing-policy adoption reserve",
		expected,
	) { access ->
		access.reserveRoutingPolicyAdoption(expected, logicalID, expectedCoreStateVersion)
	}

	override fun recordRoutingPolicyCoreCommit(
		expected: AndroidRoutingPolicyAuthorityHandoff,
		committedCoreStateVersion: AndroidCoreStateVersion,
		adoptionWitnessSHA256: String,
	): AndroidRoutingPolicyAuthorityHandoff = routingPolicyHandoffWrite(
		"routing-policy Core commit",
		expected,
	) { access ->
		access.recordRoutingPolicyCoreCommit(
			expected,
			committedCoreStateVersion,
			adoptionWitnessSHA256,
		)
	}

	override fun completeRoutingPolicyHandoff(
		expected: AndroidRoutingPolicyAuthorityHandoff,
	): AndroidRoutingPolicyAuthorityHandoff = routingPolicyHandoffWrite(
		"routing-policy handoff complete",
		expected,
	) { access -> access.completeRoutingPolicyHandoff(expected) }

	private fun routingPolicyHandoffWrite(
		label: String,
		expected: AndroidRoutingPolicyAuthorityHandoff,
		transition: (AndroidPlatformStateAuthoritySqliteDataAccess) -> Boolean,
	): AndroidRoutingPolicyAuthorityHandoff = whileOpen {
		write(label) { access ->
			val changed = transition(access)
			val current = access.readRoutingPolicyHandoff()
				?: throw AndroidPlatformStateStoreCorruptException(
					"routing-policy handoff disappeared",
				)
			if (!changed && current == expected) {
				throw AndroidPlatformStateStoreValidationException(
					"routing-policy handoff CAS made no progress",
				)
			}
			WriteDecision(current, commit = changed)
		}
	}

    override fun close() = lifecycleLock.write {
        if (!closed) {
            closed = true
            helper.close()
        }
    }

    private inline fun <Value> whileOpen(block: () -> Value): Value = lifecycleLock.read {
        if (closed) throw AndroidPlatformStateStoreException("platform-state SQLite store is closed")
        block()
    }

    private fun <Value> read(
        label: String,
        block: (AndroidPlatformStateAuthoritySqliteDataAccess) -> Value,
    ): Value {
        return try {
            // Android's public beginTransactionNonExclusive API still acquires the one writer.
            // Reads therefore use HostStateVersion double-collection in load() instead of holding
            // a transaction that could delay the O(1) framework callback writer.
            block(AndroidPlatformStateAuthoritySqliteDataAccess(database()))
        } catch (error: AndroidPlatformStateStoreException) {
            throw error
        } catch (error: SQLiteDatabaseCorruptException) {
            throw AndroidPlatformStateStoreCorruptException("platform-state SQLite $label found corruption", error)
        } catch (error: SQLiteException) {
            throw AndroidPlatformStateStoreException("platform-state SQLite $label failed", error)
        }
    }

    private fun <Value> write(
        label: String,
        block: (AndroidPlatformStateAuthoritySqliteDataAccess) -> WriteDecision<Value>,
    ): Value {
        val db = database()
        var primaryFailure: Throwable? = null
        try {
            // WAL still serializes writers, while IMMEDIATE/non-exclusive mode lets lock-free
            // HostStateVersion readers continue during the short CAS transaction.
            db.beginTransactionNonExclusive()
            val decision = block(AndroidPlatformStateAuthoritySqliteDataAccess(db))
            if (decision.commit) db.setTransactionSuccessful()
            return decision.value
        } catch (error: AndroidPlatformStateStoreCorruptException) {
            primaryFailure = error
            throw error
        } catch (error: AndroidPlatformStateStoreValidationException) {
            primaryFailure = error
            throw error
        } catch (error: Throwable) {
            primaryFailure = error
            throw AndroidPlatformStateStoreWriteUncertainException(
                "platform-state SQLite $label outcome is uncertain; reload before retry",
                error,
            )
        } finally {
            if (db.inTransaction()) {
                try {
                    db.endTransaction()
                } catch (endError: Throwable) {
                    primaryFailure?.addSuppressed(endError)
                    if (primaryFailure == null) {
                        throw AndroidPlatformStateStoreWriteUncertainException(
                            "platform-state SQLite $label commit outcome is uncertain; reload before retry",
                            endError,
                        )
                    }
                }
            }
        }
    }

    private fun <Value> nativeRead(
        label: String,
        block: (AndroidPlatformNativeRuntimeProofSqliteDataAccess) -> Value,
    ): Value = try {
        block(AndroidPlatformNativeRuntimeProofSqliteDataAccess(database()))
    } catch (error: AndroidPlatformStateStoreException) {
        throw error
    } catch (error: SQLiteDatabaseCorruptException) {
        throw AndroidPlatformStateStoreCorruptException(
            "platform-state native runtime SQLite $label found corruption",
            error,
        )
    } catch (error: SQLiteException) {
        throw AndroidPlatformStateStoreException(
            "platform-state native runtime SQLite $label failed",
            error,
        )
    }

    private fun <Value> nativeWrite(
        label: String,
        block: (AndroidPlatformNativeRuntimeProofSqliteDataAccess) -> WriteDecision<Value>,
    ): Value {
        val db = database()
        var primaryFailure: Throwable? = null
        try {
            db.beginTransactionNonExclusive()
            val decision = block(AndroidPlatformNativeRuntimeProofSqliteDataAccess(db))
            if (decision.commit) db.setTransactionSuccessful()
            return decision.value
        } catch (error: AndroidPlatformStateStoreCorruptException) {
            primaryFailure = error
            throw error
        } catch (error: AndroidPlatformNativeRuntimeSqliteDataAccessException) {
            val mapped = AndroidPlatformStateStoreValidationException(
                "platform-state native runtime SQLite $label rejected invalid input",
                error,
            )
            primaryFailure = mapped
            throw mapped
        } catch (error: Throwable) {
            primaryFailure = error
            throw AndroidPlatformStateStoreWriteUncertainException(
                "platform-state native runtime SQLite $label outcome is uncertain; reload before retry",
                error,
            )
        } finally {
            if (db.inTransaction()) {
                try {
                    db.endTransaction()
                } catch (endError: Throwable) {
                    primaryFailure?.addSuppressed(endError)
                    if (primaryFailure == null) {
                        throw AndroidPlatformStateStoreWriteUncertainException(
                            "platform-state native runtime SQLite $label commit outcome is uncertain",
                            endError,
                        )
                    }
                }
            }
        }
    }

    private fun <Value> nativeMutation(
        label: String,
        block: (
            AndroidPlatformNativeRuntimeProofSqliteDataAccess,
        ) -> AndroidPlatformNativeRuntimeStoreWriteResult<Value>,
    ): AndroidPlatformNativeRuntimeStoreWriteResult<Value> = whileOpen {
        nativeWrite(label) { access ->
            val result = block(access)
            WriteDecision(
                value = result,
                commit = result is AndroidPlatformNativeRuntimeStoreWriteResult.Applied,
            )
        }
    }

    private fun database(): SQLiteDatabase = try {
        helper.writableDatabase
    } catch (error: AndroidPlatformStateStoreException) {
        throw error
    } catch (error: SQLiteDatabaseCorruptException) {
        throw AndroidPlatformStateStoreCorruptException("platform-state SQLite is corrupt", error)
    } catch (error: SQLiteException) {
        throw AndroidPlatformStateStoreException("platform-state SQLite cannot be opened", error)
    }

    private fun requireNextVersion(
        expected: AndroidHostStateVersion,
        next: AndroidHostStateVersion,
    ) {
        if (
            expected.generation == Long.MAX_VALUE ||
            next.lineage != expected.lineage ||
            next.generation != expected.generation + 1
        ) {
            throw AndroidPlatformStateStoreValidationException(
                "platform-state CAS candidate must advance the exact host lineage by one generation",
            )
        }
    }

    private fun owned(value: AndroidPlatformStateAuthority): AndroidPlatformStateAuthority = value.copy(
        host = value.host.copy(
            commands = value.host.commands.toMap(),
            effectHistories = value.host.effectHistories.mapValues { it.value.toList() },
        ),
        permissionRequests = value.permissionRequests.toList(),
    )

    private data class WriteDecision<Value>(
        val value: Value,
        val commit: Boolean,
    )

    companion object {
        const val DATABASE_NAME = "netpilot-platform-state-v1.db"

        private val TOKEN_PATTERN = Regex("[0-9a-f]{64}")
        private val DATABASE_NAME_PATTERN = Regex("[A-Za-z0-9._-]{1,96}")
        private const val MAX_SNAPSHOT_ATTEMPTS = 8

        fun open(
            context: Context,
            databaseName: String = DATABASE_NAME,
            corruptionReporter: AndroidPlatformStateCorruptionReporter =
                AndroidPlatformStateCorruptionReporter { _ -> },
        ): AndroidSqlitePlatformStateStore {
            require(DATABASE_NAME_PATTERN.matches(databaseName)) { "platform-state database name is invalid" }
            val appContext = context.applicationContext
            val databaseContext = AndroidNoBackupDatabaseContext(appContext)
            val schemaSQL = AndroidPlatformStateSqliteSchema.readCanonicalSQL(appContext)
            val helper = AndroidPlatformStateSQLiteOpenHelper(
                context = databaseContext,
                databaseName = databaseName,
                schemaSQL = schemaSQL,
                errorHandler = AndroidFailClosedPlatformStateErrorHandler(corruptionReporter),
            )
            helper.setWriteAheadLoggingEnabled(true)
            return try {
                AndroidSqlitePlatformStateStore(helper)
            } catch (error: Throwable) {
                runCatching { helper.close() }.onFailure(error::addSuppressed)
                throw error
            }
        }

        fun databaseFile(context: Context, databaseName: String = DATABASE_NAME): File {
            require(DATABASE_NAME_PATTERN.matches(databaseName)) { "platform-state database name is invalid" }
            return File(context.applicationContext.noBackupFilesDir, databaseName)
        }
    }
}

/**
 * Collects one lock-free normalized Authority snapshot across SQLite's individual SELECTs.
 *
 * WAL readers do not block the writer, so a complete row collector can observe two committed Host
 * generations before its trailing version read. Row codecs deliberately fail closed on that mixed
 * projection. Such a structural failure is retryable only when the trailing Host version proves
 * that a writer committed during collection. The same failure at one stable version is durable
 * corruption and must remain fail closed.
 */
internal object AndroidPlatformStateStableSnapshotReader {
    fun <Rows> read(
        maxAttempts: Int,
        readVersion: () -> AndroidHostStateVersion?,
        readRows: () -> Rows?,
        rowsVersion: (Rows) -> AndroidHostStateVersion,
        structuralFailure: (Throwable) -> Boolean,
    ): Rows? {
        require(maxAttempts > 0) { "snapshot attempt bound must be positive" }
        repeat(maxAttempts) {
            val before = readVersion()
            val rows = try {
                readRows()
            } catch (failure: Throwable) {
                if (!structuralFailure(failure)) throw failure
                val after = readVersionAfterFailure(readVersion, failure)
                if (before != after) return@repeat
                throw stableCorruption(failure)
            }
            val after = readVersion()
            if (before != after) return@repeat

            val collectedVersion = rows?.let(rowsVersion)
            if (collectedVersion == after) return rows
            throw AndroidPlatformStateStoreCorruptException(
                "platform-state SQLite stable rows do not match HostStateVersion",
            )
        }
        throw AndroidPlatformStateStoreException(
            "platform-state SQLite could not acquire a stable HostStateVersion snapshot",
        )
    }

    private fun readVersionAfterFailure(
        readVersion: () -> AndroidHostStateVersion?,
        structuralFailure: Throwable,
    ): AndroidHostStateVersion? = try {
        readVersion()
    } catch (versionFailure: Throwable) {
        if (versionFailure !== structuralFailure) versionFailure.addSuppressed(structuralFailure)
        throw versionFailure
    }

    private fun stableCorruption(failure: Throwable): AndroidPlatformStateStoreCorruptException =
        failure as? AndroidPlatformStateStoreCorruptException
            ?: AndroidPlatformStateStoreCorruptException(
                "platform-state SQLite stable rows failed structural validation",
                failure,
            )
}

/** Only row/snapshot validators are eligible for version-fenced retry; SQLite I/O is never hidden. */
internal object AndroidPlatformStateSnapshotFailurePolicy {
    fun isStructural(failure: Throwable): Boolean {
        if (failure.hasSQLiteCause()) return false
        return failure is AndroidPlatformStateSqliteSnapshotChangedException ||
            failure is AndroidPlatformStateStoreCorruptException ||
            failure is AndroidPlatformStateAuthoritySqlRowsException ||
            failure is AndroidHostDurableSqliteDataAccessException
    }

    private fun Throwable.hasSQLiteCause(): Boolean {
        var current: Throwable? = this
        val visited = java.util.Collections.newSetFromMap(
            java.util.IdentityHashMap<Throwable, Boolean>(),
        )
        while (current != null && visited.add(current)) {
            if (current is SQLiteException) return true
            current = current.cause
        }
        return false
    }
}

internal data class AndroidPlatformStateSqliteDiagnostics(
    val configuration: AndroidPlatformStateSqliteConfiguration,
    val artifacts: AndroidPlatformStateArtifactStats,
)

internal fun interface AndroidPlatformStateCorruptionReporter {
    fun report(databasePath: String)
}

/** Never invokes Android's default delete-and-recreate corruption policy. */
internal class AndroidFailClosedPlatformStateErrorHandler(
    private val reporter: AndroidPlatformStateCorruptionReporter,
) : DatabaseErrorHandler {
    override fun onCorruption(dbObj: SQLiteDatabase) {
        val path = dbObj.path.orEmpty()
        runCatching { reporter.report(path) }
        throw AndroidPlatformStateStoreCorruptException(
            "platform-state SQLite corruption reported at ${path.ifBlank { "unknown path" }}",
        )
    }
}

private class AndroidPlatformStateSQLiteOpenHelper(
    context: Context,
    databaseName: String,
    private val schemaSQL: String,
    errorHandler: DatabaseErrorHandler,
) : SQLiteOpenHelper(
    context,
    databaseName,
    null,
    AndroidPlatformStateSqliteSchema.DATABASE_VERSION,
    errorHandler,
) {
    override fun onConfigure(db: SQLiteDatabase) {
        db.setForeignKeyConstraintsEnabled(true)
        db.execSQL("PRAGMA synchronous=FULL")
        db.rawQuery("PRAGMA busy_timeout=5000", null).use { cursor ->
            if (!cursor.moveToFirst() || cursor.getLong(0) != 5_000L) {
                throw AndroidPlatformStateStoreException("platform-state SQLite busy timeout was not applied")
            }
        }
    }

    override fun onCreate(db: SQLiteDatabase) {
        AndroidPlatformStateSqliteSchema.create(db, schemaSQL)
    }

    override fun onUpgrade(db: SQLiteDatabase, oldVersion: Int, newVersion: Int) {
        if (newVersion != AndroidPlatformStateSqliteSchema.DATABASE_VERSION) {
            throw AndroidPlatformStateStoreCorruptException(
                "unsupported platform-state SQLite upgrade $oldVersion -> $newVersion",
            )
        }
        when (oldVersion) {
            1 -> {
                AndroidPlatformStateSqliteSchema.migrateV1ToV2(db, schemaSQL)
                AndroidPlatformStateSqliteSchema.migrateV2ToV3(db, schemaSQL)
                AndroidPlatformStateSqliteSchema.migrateV3ToV4(db, schemaSQL)
                AndroidPlatformStateSqliteSchema.migrateV4ToV5(db, schemaSQL)
                AndroidPlatformStateSqliteSchema.migrateV5ToV6(db, schemaSQL)
                AndroidPlatformStateSqliteSchema.migrateV6ToV7(db, schemaSQL)
            }
            2 -> {
                AndroidPlatformStateSqliteSchema.migrateV2ToV3(db, schemaSQL)
                AndroidPlatformStateSqliteSchema.migrateV3ToV4(db, schemaSQL)
                AndroidPlatformStateSqliteSchema.migrateV4ToV5(db, schemaSQL)
                AndroidPlatformStateSqliteSchema.migrateV5ToV6(db, schemaSQL)
                AndroidPlatformStateSqliteSchema.migrateV6ToV7(db, schemaSQL)
            }
            3 -> {
                AndroidPlatformStateSqliteSchema.migrateV3ToV4(db, schemaSQL)
                AndroidPlatformStateSqliteSchema.migrateV4ToV5(db, schemaSQL)
                AndroidPlatformStateSqliteSchema.migrateV5ToV6(db, schemaSQL)
                AndroidPlatformStateSqliteSchema.migrateV6ToV7(db, schemaSQL)
            }
            4 -> {
                AndroidPlatformStateSqliteSchema.migrateV4ToV5(db, schemaSQL)
                AndroidPlatformStateSqliteSchema.migrateV5ToV6(db, schemaSQL)
                AndroidPlatformStateSqliteSchema.migrateV6ToV7(db, schemaSQL)
            }
            5 -> {
                AndroidPlatformStateSqliteSchema.migrateV5ToV6(db, schemaSQL)
                AndroidPlatformStateSqliteSchema.migrateV6ToV7(db, schemaSQL)
            }
            6 -> AndroidPlatformStateSqliteSchema.migrateV6ToV7(db, schemaSQL)
            7, 8, 9, 10, 11, 12, 13 -> Unit
            else -> throw AndroidPlatformStateStoreCorruptException(
                "unsupported platform-state SQLite upgrade $oldVersion -> $newVersion",
            )
        }
        if (db.version == 7) {
            AndroidPlatformStateSqliteSchema.migrateV7ToV8(db, schemaSQL)
        }
        if (db.version == 8) {
            AndroidPlatformStateSqliteSchema.migrateV8ToV9(db, schemaSQL)
        }
        if (db.version == 9) {
            AndroidPlatformStateSqliteSchema.migrateV9ToV10(db, schemaSQL)
        }
        if (db.version == 10) {
            AndroidPlatformStateSqliteSchema.migrateV10ToV11(db, schemaSQL)
        }
        if (db.version == 11) {
            AndroidPlatformStateSqliteSchema.migrateV11ToV12(db, schemaSQL)
        }
        if (db.version == 12) {
            AndroidPlatformStateSqliteSchema.migrateV12ToV13(db, schemaSQL)
        }
        if (db.version == 13) {
            AndroidPlatformStateSqliteSchema.migrateV13ToV14(db, schemaSQL)
        }
    }

    override fun onDowngrade(db: SQLiteDatabase, oldVersion: Int, newVersion: Int) {
        throw AndroidPlatformStateStoreCorruptException(
            "unsupported platform-state SQLite downgrade $oldVersion -> $newVersion",
        )
    }

    override fun onOpen(db: SQLiteDatabase) {
        // Android applies its WAL sync-mode default after onConfigure; reassert FULL once WAL is
        // active so the primary writer connection has the durability contract this authority needs.
        db.execSQL("PRAGMA synchronous=FULL")
        AndroidPlatformStateSqliteSchema.validate(db, schemaSQL)
    }
}

/** Routes SQLiteOpenHelper's file operations into noBackupFilesDir. */
private class AndroidNoBackupDatabaseContext(base: Context) : ContextWrapper(base) {
    override fun getDatabasePath(name: String): File {
        val root = noBackupFilesDir
        check(root.mkdirs() || root.isDirectory) { "cannot create no-backup platform-state directory" }
        return File(root, name)
    }

    override fun openOrCreateDatabase(
        name: String,
        mode: Int,
        factory: SQLiteDatabase.CursorFactory?,
    ): SQLiteDatabase = SQLiteDatabase.openDatabase(
        getDatabasePath(name).absolutePath,
        factory,
        SQLiteDatabase.CREATE_IF_NECESSARY,
    )

    override fun openOrCreateDatabase(
        name: String,
        mode: Int,
        factory: SQLiteDatabase.CursorFactory?,
        errorHandler: DatabaseErrorHandler?,
    ): SQLiteDatabase = SQLiteDatabase.openDatabase(
        getDatabasePath(name).absolutePath,
        factory,
        SQLiteDatabase.CREATE_IF_NECESSARY,
        errorHandler,
    )

    override fun deleteDatabase(name: String): Boolean =
        SQLiteDatabase.deleteDatabase(getDatabasePath(name))
}
