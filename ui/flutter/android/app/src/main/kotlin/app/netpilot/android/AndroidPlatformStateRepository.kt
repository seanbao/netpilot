package app.netpilot.android

import java.util.concurrent.atomic.AtomicReference

internal class AndroidPlatformStateConflictException(
    message: String,
    val currentHostStateVersion: AndroidHostStateVersion,
    cause: Throwable? = null,
) : IllegalStateException(message, cause)

internal class AndroidPlatformStateTransactionException(
    message: String,
    cause: Throwable? = null,
) : IllegalStateException(message, cause)

internal class AndroidPlatformStateBootstrapRequiredException : IllegalStateException(
    "Android platform state is not installed; bootstrap or migration must complete first",
)

/** Best-effort presentation hint emitted only after one complete Authority is published. */
internal fun interface AndroidPlatformStateAuthorityPublicationObserver {
    fun published(authority: AndroidPlatformStateAuthority)
}

internal object AndroidNoOpPlatformStateAuthorityPublicationObserver :
    AndroidPlatformStateAuthorityPublicationObserver {
    override fun published(authority: AndroidPlatformStateAuthority) = Unit
}

internal fun interface AndroidPlatformStateAuthorityPublicationFailureReporter {
    fun failed(failure: Throwable)
}

/**
 * Small immutable projection used by latency-bounded control.v1 reads.
 *
 * It intentionally excludes Host command/effect history, lifecycle owner identities, permission
 * rows, and artifact collection fences. The one-bit Reserved Stop projection is retained because
 * it is user-visible lifecycle intent, not an execution capability. Complete ownership remains
 * available only through
 * [AndroidPlatformStateRepository.snapshotAuthority].
 */
internal data class AndroidPlatformControlStateSnapshot(
    val hostStateVersion: AndroidHostStateVersion,
    val preferences: AndroidPlatformPreferences?,
    val tunnelSession: AndroidTunnelSession?,
    val corruptTunnelSnapshot: AndroidCorruptTunnelSnapshot?,
    val artifactLifecycle: AndroidPlatformControlArtifactLifecycleSnapshot,
    val reservedStopPending: Boolean,
)

/** Exact artifact fields consumed by control.v1 status projection, with no mutable collections. */
internal data class AndroidPlatformControlArtifactLifecycleSnapshot(
    val phase: AndroidTunnelArtifactLifecyclePhase,
    val preparedArtifact: AndroidTunnelArtifactDescriptor?,
    val desired: AndroidTunnelArtifactOwner?,
    val applied: AndroidTunnelArtifactOwner?,
) {
    init {
        require(
            (phase == AndroidTunnelArtifactLifecyclePhase.Prepared) ==
                (preparedArtifact != null),
        ) { "control artifact snapshot has inconsistent prepared identity" }
        require(preparedArtifact == null || desired == null) {
            "control artifact snapshot mixes prepared and dispatched identities"
        }
    }
}

/** O(1) artifact projection shared by direct reads and the published Authority cache. */
internal fun AndroidTunnelArtifactLifecycleState.toControlArtifactLifecycleSnapshot() =
    AndroidPlatformControlArtifactLifecycleSnapshot(
        phase = phase,
        preparedArtifact = prepared?.artifact,
        desired = desired,
        applied = applied,
    )

/** Exact O(1) projection used by OP216 polling without cloning the Host journal. */
internal data class AndroidPlatformHostCommandQuerySnapshot(
    val hostStateVersion: AndroidHostStateVersion,
    val dedupeFloorUnixMs: Long,
    val command: AndroidHostCommandRecord?,
)

/**
 * Exact immutable durable projection consumed by OP219.
 *
 * [control] and [commands] are captured from one published Authority-cache generation. The
 * projection deliberately excludes Host effects, lifecycle ownership, permission correlations,
 * and artifact bytes; OP219 must not clone or expose those private durability domains.
 */
internal data class AndroidPlatformHostSnapshotProjection(
    val control: AndroidPlatformControlStateSnapshot,
    val commands: List<AndroidHostCommandRecord>,
    val dedupeFloorUnixMs: Long,
)

/** Result of one process-serialized pure Authority transition. */
internal data class AndroidPlatformStateAppliedAuthorityTransition(
    val authority: AndroidPlatformStateAuthority,
    val postCommitWork: AndroidPlatformStatePostCommitWorkTicket?,
    val committed: Boolean,
) {
    init {
        require(committed || postCommitWork == null) {
            "an Authority replay cannot publish post-commit work"
        }
    }
}

/**
 * Store-backed owner of the complete Android platform authority.
 *
 * This repository deliberately has no envelope mutation API. Host commands, their retained effect
 * histories, lifecycle ownership, tunnel artifact ownership, and the platform projection must be
 * supplied as one validated [AndroidPlatformStateAuthority] and committed by one Store CAS.
 */
internal class AndroidPlatformStateRepository(
    private val store: AndroidPlatformStateStore,
    private val publicationObserver: AndroidPlatformStateAuthorityPublicationObserver =
        AndroidNoOpPlatformStateAuthorityPublicationObserver,
    private val publicationFailureReporter: AndroidPlatformStateAuthorityPublicationFailureReporter =
        AndroidPlatformStateAuthorityPublicationFailureReporter {},
) {
    /**
     * Each invalidation installs a distinct state object. A cache-miss reader may therefore publish
     * its Store snapshot only when no writer has committed, conflicted, or invalidated while that
     * read was in flight; this avoids a nullable-reference ABA race without taking the writer lock.
     */
    private val authorityCache = AtomicReference(AuthorityCacheState.invalidated())

    /**
     * Loads the exact installed authority and returns an ownership-detached snapshot.
     *
     * Reads deliberately do not acquire the Repository writer monitor. A cache hit is process-local
     * and lock-free. A miss relies on the SQLite Store's stable snapshot and may observe either
     * complete side of an in-flight CAS; its compare-and-set publication cannot overwrite a newer
     * commit or invalidation. Every return is detached again so callers never own cached collections.
     */
    fun snapshotAuthority(): AndroidPlatformStateAuthority {
        return owned(requireNotNull(resolveAuthorityCache().authority))
    }

    /** Compatibility-free read model for consumers that do not need Host effects or ownership. */
    fun envelopeView(): AndroidPlatformStateEnvelope = snapshotAuthority().envelopeView()

    /** Lock-free cache-hit path that never copies or validates the complete Host aggregate. */
    fun controlStateSnapshot(): AndroidPlatformControlStateSnapshot =
        requireNotNull(resolveAuthorityCache().control)

    /**
     * Reads one immutable command record from the process snapshot.
     *
     * Host-command polling is a latency-bounded control path. It must not copy effect histories,
     * lifecycle ownership, permission rows, or every other command on each poll.
     */
    fun hostCommandQuerySnapshot(logicalID: String): AndroidPlatformHostCommandQuerySnapshot {
        val authority = requireNotNull(resolveAuthorityCache().authority)
        return AndroidPlatformHostCommandQuerySnapshot(
            hostStateVersion = authority.hostStateVersion,
            dedupeFloorUnixMs = authority.dedupeFloorUnixMs,
            command = authority.host.commands[logicalID],
        )
    }

    /**
     * Captures the complete OP219 durable input from one immutable cache publication.
     *
     * Keeping the resolved cache state in one local is important: a concurrent commit may publish
     * vN+1 immediately after this read, but it cannot mix vN+1 control state with vN commands.
     */
    fun hostSnapshotProjection(): AndroidPlatformHostSnapshotProjection {
        val resolved = resolveAuthorityCache()
        val authority = requireNotNull(resolved.authority)
        return AndroidPlatformHostSnapshotProjection(
            control = requireNotNull(resolved.control),
            commands = authority.host.commands.values.toList(),
            dedupeFloorUnixMs = authority.dedupeFloorUnixMs,
        )
    }

    /**
     * Runs one pure Authority policy and its optional Store CAS under the Repository writer owner.
     *
     * This is the process-local Host transition actor boundary: every ordinary [commit] and
     * permission-result write uses the same monitor, so no process writer can install a different
     * Authority between [planner]'s snapshot and this transition's commit. The planner must remain
     * storage-neutral and side-effect free; scheduler, framework, Core, and native work belongs
     * after the returned durable result.
     *
     * A replay is accepted only when it returns the exact current Authority supplied to the
     * planner. That prevents a stale or independently loaded snapshot from bypassing the writer
     * owner without a Store CAS.
     */
    @Synchronized
    fun applyAuthorityTransition(
        planner: (AndroidPlatformStateAuthority) -> AndroidPlatformStateAuthorityTransition,
    ): AndroidPlatformStateAppliedAuthorityTransition {
        val current = owned(requireNotNull(resolveAuthorityCache().authority))
        return when (val transition = planner(current)) {
            is AndroidPlatformStateAuthorityTransition.Commit ->
                AndroidPlatformStateAppliedAuthorityTransition(
                    authority = commit(transition.transaction),
                    postCommitWork = transition.postCommitWork,
                    committed = true,
                )
            is AndroidPlatformStateAuthorityTransition.Replay -> {
                if (transition.authority !== current) {
                    throw AndroidPlatformStateTransactionException(
                        "Authority transition replay does not match the process writer snapshot",
                    )
                }
                AndroidPlatformStateAppliedAuthorityTransition(
                    authority = current,
                    postCommitWork = null,
                    committed = false,
                )
            }
        }
    }

    /**
     * Single reviewed admission: only a new, native-fenced commit can return post-commit work.
     *
     * An uncertain Store result remains the exact original uncertainty, even when a later read
     * could find a byte-model-equal candidate. This path never reloads/adopts a winner or returns
     * a wake ticket after uncertainty. The caller may separately query its original command.
     * Legacy transitions retain their existing exact-candidate reconciliation contract.
     */
    @Synchronized
    fun applyExactAdmissionTransition(
        planner: (AndroidPlatformStateAuthority) -> AndroidPlatformStateAuthorityTransition,
    ): AndroidPlatformStateAppliedAuthorityTransition {
        val current = owned(requireNotNull(resolveAuthorityCache().authority))
        val transition = planner(current) as? AndroidPlatformStateAuthorityTransition.Commit
            ?: throw AndroidPlatformStateTransactionException(
                "exact admission requires one new commit, never a replay",
            )
        if (transition.transaction.nativeRuntimeTopologyFence == null) {
            throw AndroidPlatformStateTransactionException(
                "exact admission omitted its original native topology fence",
            )
        }
        return AndroidPlatformStateAppliedAuthorityTransition(
            authority = commitAuthority(transition.transaction, reconcileUncertainty = false),
            postCommitWork = transition.postCommitWork,
            committed = true,
        )
    }

    /**
     * Commits one complete HostVersion + artifact-owner-fence CAS.
     *
     * A reported write uncertainty is reconciled by loading the durable authority. The operation
     * succeeds only when that authority is byte-model-equivalent to the complete candidate. A
     * different winner is a conflict; a failed reconciliation preserves and rethrows the original
     * uncertainty.
     */
    @Synchronized
    fun commit(
        candidate: AndroidPlatformStateAuthorityCommit,
    ): AndroidPlatformStateAuthority = commitAuthority(candidate, reconcileUncertainty = true)

    private fun commitAuthority(
        candidate: AndroidPlatformStateAuthorityCommit,
        reconcileUncertainty: Boolean,
    ): AndroidPlatformStateAuthority {
        val detached = detachedCommit(candidate)
        // Differential SQLite commits are an optimization of an already-published predecessor,
        // never a reason to introduce a pre-commit Store read. Callers that planned from this
        // Repository have a cache witness; direct commit/recovery tests retain the complete CAS.
        val expectedAuthority = authorityCache.get().authority?.let(::owned)
        return try {
            val storeResult = expectedAuthority?.let { expected ->
                store.commitFromExpectedAuthority(
                    expectedAuthority = expected,
                    candidate = detached,
                )
            } ?: store.commit(detached)
            when (val result = storeResult) {
                is AndroidPlatformStateCommitResult.Committed -> {
                    if (result.hostStateVersion != detached.authority.hostStateVersion) {
                        invalidateAuthorityCache()
                        throw AndroidPlatformStateTransactionException(
                            "platform-state Store returned a committed version that differs from the candidate",
                        )
                    }
                    publishAuthority(detached.authority)
                }
                is AndroidPlatformStateCommitResult.Conflict -> {
                    invalidateAuthorityCacheUnlessVersion(result.currentHostStateVersion)
                    throw conflict(
                        "platform-state CAS lost its HostStateVersion or artifact-owner fence",
                        result.currentHostStateVersion,
                    )
                }
            }
        } catch (uncertain: AndroidPlatformStateStoreWriteUncertainException) {
            if (reconcileUncertainty) {
                reconcileAuthorityWrite(detached.authority, uncertain)
            } else {
                invalidateAuthorityCache()
                throw uncertain
            }
        } catch (failure: AndroidPlatformStateStoreException) {
            invalidateAuthorityCache()
            throw failure
        }
    }

    /**
     * Adapts a pure Host aggregate candidate to the complete platform authority transaction.
     *
     * [projection] is mandatory because a Host-only candidate cannot safely infer session,
     * preferences, permission correlations, or corrupt-session evidence. An unchanged Host
     * candidate is an exact replay: it performs no Store write and accepts no artifact bytes.
     */
    @Synchronized
    fun commit(
        candidate: AndroidHostDurableCasCandidate,
        projection: AndroidPlatformStateAuthority,
        artifactWrites: List<AndroidPlatformArtifactContentWrite> = emptyList(),
    ): AndroidPlatformStateAuthority {
        val detachedProjection = owned(projection)
        if (detachedProjection.host != candidate.next) {
            throw AndroidPlatformStateTransactionException(
                "complete platform projection does not contain the Host CAS candidate",
            )
        }
        if (
            AndroidTunnelArtifactLifecycle.references(detachedProjection.host.artifactLifecycle) !=
            candidate.nextArtifactReferences
        ) {
            throw AndroidPlatformStateTransactionException(
                "complete platform projection has stale artifact references",
            )
        }

        // Every production Authority writer is closed over this process-owned Repository. A
        // changed candidate can therefore validate its unowned projection against the published
        // process winner and let the Store CAS arbitrate any unexpected drift. Re-reading and
        // decoding the complete normalized Authority before every changed CAS only duplicates the
        // Store's version/fence check and materially extends native-service admission on slow
        // devices. Exact no-write replays still reload durable state because no Store CAS follows
        // them to expose an out-of-process or test-injected winner.
        val current = if (candidate.changed) {
            owned(requireNotNull(resolveAuthorityCache().authority))
        } else {
            owned(loadRequired())
        }
        val currentFence = AndroidTunnelArtifactLifecycle.ownerFence(
            current.host.artifactLifecycle,
        )
        if (
            current.hostStateVersion != candidate.expectedVersion ||
            currentFence != candidate.expectedArtifactFence
        ) {
            invalidateAuthorityCache()
            throw conflict(
                "Host aggregate candidate no longer matches the durable platform authority",
                current.hostStateVersion,
            )
        }
        requireHostOnlyProjection(current, detachedProjection)

        if (!candidate.changed) {
            if (artifactWrites.isNotEmpty()) {
                throw AndroidPlatformStateTransactionException(
                    "Host aggregate replay cannot stage artifact writes",
                )
            }
            if (
                current != detachedProjection ||
                current.host != candidate.next
            ) {
                invalidateAuthorityCache()
                throw conflict(
                    "Host aggregate replay no longer matches the durable platform authority",
                    current.hostStateVersion,
                )
            }
            return publishAuthority(current)
        }

        return commit(
            AndroidPlatformStateAuthorityCommit(
                expectedHostStateVersion = candidate.expectedVersion,
                expectedArtifactFence = candidate.expectedArtifactFence,
                authority = detachedProjection,
                artifactWrites = artifactWrites.toList(),
            ),
        )
    }

    private fun requireHostOnlyProjection(
        current: AndroidPlatformStateAuthority,
        projection: AndroidPlatformStateAuthority,
    ) {
        if (
            projection.tunnelSession != current.tunnelSession ||
            projection.corruptTunnelSnapshot != current.corruptTunnelSnapshot ||
            projection.preferences != current.preferences ||
            projection.permissionRequests != current.permissionRequests
        ) {
            throw AndroidPlatformStateTransactionException(
                "Host aggregate candidate cannot mutate an unowned platform projection domain",
            )
        }
    }

    /**
     * Returns immutable worker bytes only when the Store proves the exact hash-and-size identity.
     *
     * Artifact content is immutable and SQLite WAL supports readers alongside the one writer. This
     * read must not queue behind the Repository writer monitor: native Service admission consumes
     * it while unrelated Authority reconciliation may be committing.
     */
    fun readArtifact(identity: AndroidTunnelArtifactContentIdentity): ByteArray? =
        store.readArtifact(identity)?.copyOf()

    /**
     * Captures the framework permission callback through the Store's O(1) exact-correlation CAS.
     * Write uncertainty is reconciled from the complete durable authority before returning.
     */
    @Synchronized
    fun commitPermissionResult(
        expectedHostStateVersion: AndroidHostStateVersion,
        requestCode: Int,
        expectedSessionRef: AndroidTunnelSessionRef,
        expectedRequestedUnixMs: Long,
        granted: Boolean,
    ): AndroidPlatformPermissionResultCommitResult {
        return try {
            store.commitPermissionResult(
                expectedHostStateVersion = expectedHostStateVersion,
                requestCode = requestCode,
                expectedSessionRef = expectedSessionRef,
                expectedRequestedUnixMs = expectedRequestedUnixMs,
                granted = granted,
            ).also {
                // This O(1) Store API returns only a version, never the complete updated authority.
                // Committed, replay, and conflict outcomes are therefore all inexact cache evidence.
                invalidateAuthorityCache()
            }
        } catch (uncertain: AndroidPlatformStateStoreWriteUncertainException) {
            reconcilePermissionWrite(
                expectedHostStateVersion = expectedHostStateVersion,
                requestCode = requestCode,
                expectedSessionRef = expectedSessionRef,
                expectedRequestedUnixMs = expectedRequestedUnixMs,
                granted = granted,
                uncertain = uncertain,
            )
        } catch (failure: AndroidPlatformStateStoreException) {
            invalidateAuthorityCache()
            throw failure
        }
    }

    private fun reconcileAuthorityWrite(
        candidate: AndroidPlatformStateAuthority,
        uncertain: AndroidPlatformStateStoreWriteUncertainException,
    ): AndroidPlatformStateAuthority {
        val durable = reloadAfterUncertainty(uncertain)
        if (durable == candidate) return owned(durable)
        throw conflict(
            "platform-state write was uncertain and a different durable authority won",
            durable.hostStateVersion,
            uncertain,
        )
    }

    private fun reconcilePermissionWrite(
        expectedHostStateVersion: AndroidHostStateVersion,
        requestCode: Int,
        expectedSessionRef: AndroidTunnelSessionRef,
        expectedRequestedUnixMs: Long,
        granted: Boolean,
        uncertain: AndroidPlatformStateStoreWriteUncertainException,
    ): AndroidPlatformPermissionResultCommitResult {
        val durable = reloadAfterUncertainty(uncertain)
        val exact = durable.permissionRequests.singleOrNull { registration ->
            registration.requestCode == requestCode &&
                registration.ref == expectedSessionRef &&
                registration.requestedAt == expectedRequestedUnixMs
        }
        val version = durable.hostStateVersion
        if (
            exact?.resultGranted == granted &&
            version.lineage == expectedHostStateVersion.lineage &&
            version.generation >= expectedHostStateVersion.generation
        ) {
            return if (
                expectedHostStateVersion.generation < Long.MAX_VALUE &&
                version.generation == expectedHostStateVersion.generation + 1
            ) {
                AndroidPlatformPermissionResultCommitResult.Committed(version)
            } else {
                AndroidPlatformPermissionResultCommitResult.Replay(version)
            }
        }
        return AndroidPlatformPermissionResultCommitResult.Conflict(version)
    }

    private fun reloadAfterUncertainty(
        uncertain: AndroidPlatformStateStoreWriteUncertainException,
    ): AndroidPlatformStateAuthority {
        invalidateAuthorityCache()
        val durable = try {
            store.load()
        } catch (reloadFailure: Throwable) {
            if (reloadFailure !== uncertain) uncertain.addSuppressed(reloadFailure)
            throw uncertain
        }
        if (durable == null) {
            uncertain.addSuppressed(AndroidPlatformStateBootstrapRequiredException())
            throw uncertain
        }
        return publishAuthority(durable)
    }

    private fun loadRequired(): AndroidPlatformStateAuthority = try {
        store.load() ?: throw AndroidPlatformStateBootstrapRequiredException()
    } catch (failure: Throwable) {
        // A corrupt/failed load makes every older cached value inadmissible. Installing a distinct
        // empty generation also prevents another read that began earlier from publishing over it.
        invalidateAuthorityCache()
        throw failure
    }

    private fun publishAuthority(value: AndroidPlatformStateAuthority): AndroidPlatformStateAuthority {
        val published = AuthorityCacheState.published(owned(value))
        authorityCache.set(published)
        notifyPublished(requireNotNull(published.authority))
        return owned(requireNotNull(published.authority))
    }

    private fun notifyPublished(authority: AndroidPlatformStateAuthority) {
        try {
            publicationObserver.published(authority)
        } catch (failure: Throwable) {
            // UI refresh is a non-authoritative hint. A committed SQLite Authority must never be
            // reported as failed because SystemUI or another presentation observer is unavailable.
            runCatching { publicationFailureReporter.failed(failure) }
        }
    }

    private fun invalidateAuthorityCache() {
        authorityCache.set(AuthorityCacheState.invalidated())
    }

    /** Preserve a winner already published by another process-local writer. */
    private fun invalidateAuthorityCacheUnlessVersion(current: AndroidHostStateVersion) {
        while (true) {
            val observed = authorityCache.get()
            if (observed.authority?.hostStateVersion == current) return
            if (authorityCache.compareAndSet(observed, AuthorityCacheState.invalidated())) return
        }
    }

    private fun resolveAuthorityCache(): AuthorityCacheState {
        while (true) {
            val observed = authorityCache.get()
            if (observed.authority != null) return observed

            val loaded = AuthorityCacheState.published(owned(loadRequired()))
            if (authorityCache.compareAndSet(observed, loaded)) {
                notifyPublished(requireNotNull(loaded.authority))
                return loaded
            }
        }
    }

    private fun detachedCommit(
        candidate: AndroidPlatformStateAuthorityCommit,
    ): AndroidPlatformStateAuthorityCommit = AndroidPlatformStateAuthorityCommit(
        expectedHostStateVersion = candidate.expectedHostStateVersion,
        expectedArtifactFence = candidate.expectedArtifactFence,
        authority = owned(candidate.authority),
        artifactWrites = candidate.artifactWrites.toList(),
        nativeRuntimeFence = candidate.nativeRuntimeFence,
        nativeRuntimeDetachedFence = candidate.nativeRuntimeDetachedFence,
        nativeRuntimeTopologyFence = candidate.nativeRuntimeTopologyFence,
    )

    private fun owned(value: AndroidPlatformStateAuthority): AndroidPlatformStateAuthority {
        val commands = value.host.commands.toMap()
        val effects = value.host.effectHistories.mapValuesTo(
            linkedMapOf<String, List<AndroidHostCommandEffect>>(),
        ) { (_, history) -> history.toList() }
        val ownership = value.host.lifecycleOwnership
        val detachedOwnership = AndroidHostLifecycleOwnershipSnapshot(
            executionOwner = ownership.executionOwner?.let { owner ->
                val logicalID = owner.command.ref.logicalID
                AndroidHostLifecycleOwner(
                    command = commands[logicalID]
                        ?: throw AndroidPlatformStateTransactionException(
                            "lifecycle execution owner command is absent from authority",
                        ),
                    effects = effects[logicalID]
                        ?: throw AndroidPlatformStateTransactionException(
                            "lifecycle execution owner effects are absent from authority",
                        ),
                )
            },
            reservedStop = ownership.reservedStop?.let { waiter ->
                val logicalID = waiter.command.ref.logicalID
                waiter.copy(
                    command = commands[logicalID]
                        ?: throw AndroidPlatformStateTransactionException(
                            "Reserved Stop command is absent from authority",
                        ),
                )
            },
        )
        val artifact = value.host.artifactLifecycle.copy(
            cleanupOwners = value.host.artifactLifecycle.cleanupOwners.toSet(),
            retainedArtifacts = value.host.artifactLifecycle.retainedArtifacts.toSet(),
        )
        return value.copy(
            host = value.host.copy(
                commands = commands,
                effectHistories = effects,
                lifecycleOwnership = detachedOwnership,
                artifactLifecycle = artifact,
            ),
            permissionRequests = value.permissionRequests.toList(),
        )
    }

    private fun conflict(
        message: String,
        current: AndroidHostStateVersion,
        cause: Throwable? = null,
    ) = AndroidPlatformStateConflictException(message, current, cause)

    /** Identity, not structural equality, is the publication generation token. */
    private class AuthorityCacheState private constructor(
        val authority: AndroidPlatformStateAuthority?,
        val control: AndroidPlatformControlStateSnapshot?,
    ) {
        companion object {
            fun invalidated() = AuthorityCacheState(null, null)

            fun published(authority: AndroidPlatformStateAuthority) = AuthorityCacheState(
                authority = authority,
                control = AndroidPlatformControlStateSnapshot(
                    hostStateVersion = authority.hostStateVersion,
                    preferences = authority.preferences,
                    tunnelSession = authority.tunnelSession,
                    corruptTunnelSnapshot = authority.corruptTunnelSnapshot,
                    artifactLifecycle =
                        authority.host.artifactLifecycle.toControlArtifactLifecycleSnapshot(),
                    reservedStopPending = authority.host.lifecycleOwnership.reservedStop != null,
                ),
            )
        }
    }
}
