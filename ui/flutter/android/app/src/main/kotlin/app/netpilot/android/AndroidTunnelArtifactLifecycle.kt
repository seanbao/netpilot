package app.netpilot.android

import java.nio.charset.StandardCharsets

/**
 * Platform-neutral identity of immutable tunnel configuration bytes. Storage deduplicates by
 * [sha256]; [sizeBytes] protects that content-addressed key from conflicting metadata.
 */
internal data class AndroidTunnelArtifactContentIdentity(
    val sha256: String,
    val sizeBytes: Long,
) {
    init {
        require(ARTIFACT_SHA256_PATTERN.matches(sha256)) { "tunnel artifact hash is not canonical" }
        require(sizeBytes in 1..MAX_TUNNEL_ARTIFACT_BYTES) { "tunnel artifact size is invalid" }
    }
}

/** Compilation context. Equal bytes may legitimately have different provenance. */
internal data class AndroidTunnelArtifactProvenance(
    val sourceStateVersion: AndroidCoreStateVersion,
    val smartRouting: Boolean,
)

/** Exact content plus the context whose native application is being proved. */
internal data class AndroidTunnelArtifactDescriptor(
    val content: AndroidTunnelArtifactContentIdentity,
    val provenance: AndroidTunnelArtifactProvenance,
) {
    /** Compatibility-free canonical name used by Host effect and native proof policies. */
    val configSHA256: String
        get() = content.sha256

    val sha256: String
        get() = content.sha256

    val sizeBytes: Long
        get() = content.sizeBytes

    val sourceStateVersion: AndroidCoreStateVersion
        get() = provenance.sourceStateVersion

    val smartRouting: Boolean
        get() = provenance.smartRouting
}

/** Exact native-owner candidate. A hash alone is never sufficient ownership proof. */
internal data class AndroidTunnelArtifactOwner(
    val sessionCursor: AndroidTunnelSessionCursor,
    val artifact: AndroidTunnelArtifactDescriptor,
) {
    init {
        validateArtifactCursor(sessionCursor)
    }
}

internal data class AndroidTunnelArtifactApplyProof(
    val observedOwner: AndroidTunnelArtifactOwner,
    val observedUnixMs: Long,
) {
    init {
        require(observedUnixMs >= observedOwner.sessionCursor.updatedUnixMs) {
            "artifact apply proof predates its owner cursor"
        }
    }
}

internal data class AndroidTunnelArtifactCleanupProof(
    val releasedOwner: AndroidTunnelArtifactOwner,
    val observedUnixMs: Long,
) {
    init {
        require(observedUnixMs >= releasedOwner.sessionCursor.updatedUnixMs) {
            "artifact cleanup proof predates its owner cursor"
        }
    }
}

internal enum class AndroidTunnelArtifactLifecycleOperation {
    Start,
    Reload,
    Stop,
}

internal enum class AndroidTunnelArtifactLifecyclePhase {
    Empty,
    Stopped,
    Stable,
    Prepared,
    /** A durable claim must rebuild its desired owner because the native process owner was lost. */
    Recovering,
    Applying,
    Unknown,
    Failed,
    Stopping,
}

internal data class AndroidPreparedTunnelArtifactOwnership(
    val operation: AndroidTunnelArtifactLifecycleOperation,
    val expectedCursor: AndroidTunnelSessionCursor?,
    val artifact: AndroidTunnelArtifactDescriptor,
) {
    init {
        require(operation != AndroidTunnelArtifactLifecycleOperation.Stop) {
            "stop does not prepare a tunnel artifact"
        }
        expectedCursor?.let(::validateArtifactCursor)
    }
}

/**
 * Immutable ownership ledger for content-addressed tunnel artifacts.
 *
 * [desired] is what durable state requests. [applied] is the last proof-bearing native owner.
 * Both intentionally coexist during reload. [cleanupOwners] are native owners that may not be
 * garbage-collected until an exact cleanup proof is recorded. [retainedArtifacts] preserve
 * failure/unknown evidence after native cleanup; releasing those is an explicit operation.
 */
internal data class AndroidTunnelArtifactLifecycleState(
    val epoch: Long,
    val phase: AndroidTunnelArtifactLifecyclePhase,
    val durableCursor: AndroidTunnelSessionCursor?,
    val operation: AndroidTunnelArtifactLifecycleOperation? = null,
    val transitionBaseCursor: AndroidTunnelSessionCursor? = null,
    val prepared: AndroidPreparedTunnelArtifactOwnership? = null,
    val desired: AndroidTunnelArtifactOwner? = null,
    val applied: AndroidTunnelArtifactOwner? = null,
    val rollback: AndroidTunnelArtifactOwner? = null,
    val cleanupOwners: Set<AndroidTunnelArtifactOwner> = emptySet(),
    val retainedArtifacts: Set<AndroidTunnelArtifactDescriptor> = emptySet(),
    val failureReason: String? = null,
) {
    init {
        AndroidTunnelArtifactLifecycleInvariants.validate(this)
    }
}

/** Exact CAS fence for an outbox settlement or Store transaction. */
internal data class AndroidTunnelArtifactOwnerFence(
    val epoch: Long,
    val phase: AndroidTunnelArtifactLifecyclePhase,
    val operation: AndroidTunnelArtifactLifecycleOperation?,
    val durableCursor: AndroidTunnelSessionCursor?,
    val transitionBaseCursor: AndroidTunnelSessionCursor?,
    val desired: AndroidTunnelArtifactOwner?,
    val applied: AndroidTunnelArtifactOwner?,
    val rollback: AndroidTunnelArtifactOwner?,
    val cleanupOwners: Set<AndroidTunnelArtifactOwner>,
) {
    init {
        require(epoch > 0) { "artifact owner fence epoch must be positive" }
        durableCursor?.let(::validateArtifactCursor)
        transitionBaseCursor?.let(::validateArtifactCursor)
        cleanupOwners.forEach { validateArtifactCursor(it.sessionCursor) }
    }
}

/** Complete immutable reference projection committed alongside an owner-fenced transition. */
internal data class AndroidTunnelArtifactReferenceSet(
    val epoch: Long,
    val descriptors: Set<AndroidTunnelArtifactDescriptor>,
    val contents: Set<AndroidTunnelArtifactContentIdentity>,
    val hashes: Set<String>,
) {
    init {
        require(epoch > 0) { "artifact reference epoch must be positive" }
        require(contents == descriptors.mapTo(mutableSetOf()) { it.content }) {
            "artifact reference contents do not match descriptors"
        }
        require(hashes == contents.mapTo(mutableSetOf()) { it.sha256 }) {
            "artifact reference hashes do not match contents"
        }
        contents.groupBy(AndroidTunnelArtifactContentIdentity::sha256).forEach { (hash, values) ->
            require(values.distinct().size == 1) {
                "artifact reference hash $hash has conflicting content size"
            }
        }
    }
}

internal data class AndroidTunnelArtifactGcPlan(
    val keepHashes: Set<String>,
    val deleteHashes: Set<String>,
    val missingRequiredHashes: Set<String>,
) {
    val executable: Boolean
        get() = missingRequiredHashes.isEmpty()

    init {
        (keepHashes + deleteHashes + missingRequiredHashes).forEach(::requireCanonicalArtifactHash)
        require(keepHashes.intersect(deleteHashes).isEmpty()) { "GC keep/delete sets overlap" }
        require(deleteHashes.intersect(missingRequiredHashes).isEmpty()) {
            "GC delete/missing sets overlap"
        }
        require(executable || deleteHashes.isEmpty()) {
            "GC deletion must fail closed while a required artifact is missing"
        }
    }
}

/** Pure transition policy. It performs no storage, service, native, or clock work. */
internal object AndroidTunnelArtifactLifecycle {
    fun empty(): AndroidTunnelArtifactLifecycleState = AndroidTunnelArtifactLifecycleState(
        epoch = 1,
        phase = AndroidTunnelArtifactLifecyclePhase.Empty,
        durableCursor = null,
    )

    fun restoreStopped(
        cursor: AndroidTunnelSessionCursor,
        retainedArtifacts: Set<AndroidTunnelArtifactDescriptor> = emptySet(),
        epoch: Long = 1,
    ): AndroidTunnelArtifactLifecycleState = AndroidTunnelArtifactLifecycleState(
        epoch = epoch,
        phase = AndroidTunnelArtifactLifecyclePhase.Stopped,
        durableCursor = cursor,
        retainedArtifacts = retainedArtifacts.toSet(),
    )

    fun restoreStable(
        applied: AndroidTunnelArtifactOwner,
        epoch: Long = 1,
    ): AndroidTunnelArtifactLifecycleState = AndroidTunnelArtifactLifecycleState(
        epoch = epoch,
        phase = AndroidTunnelArtifactLifecyclePhase.Stable,
        durableCursor = applied.sessionCursor,
        applied = applied,
    )

    fun prepareStart(
        state: AndroidTunnelArtifactLifecycleState,
        artifact: AndroidTunnelArtifactDescriptor,
    ): AndroidTunnelArtifactLifecycleState {
        requirePhase(state, "prepare start", AndroidTunnelArtifactLifecyclePhase.Empty,
            AndroidTunnelArtifactLifecyclePhase.Stopped, AndroidTunnelArtifactLifecyclePhase.Stable)
        check(state.cleanupOwners.isEmpty()) { "start cannot overtake pending artifact cleanup" }
        return AndroidTunnelArtifactLifecycleState(
            epoch = nextEpoch(state),
            phase = AndroidTunnelArtifactLifecyclePhase.Prepared,
            durableCursor = state.durableCursor,
            operation = AndroidTunnelArtifactLifecycleOperation.Start,
            prepared = AndroidPreparedTunnelArtifactOwnership(
                AndroidTunnelArtifactLifecycleOperation.Start,
                state.durableCursor,
                artifact,
            ),
            applied = state.applied,
            retainedArtifacts = state.retainedArtifacts,
        )
    }

    fun prepareReload(
        state: AndroidTunnelArtifactLifecycleState,
        artifact: AndroidTunnelArtifactDescriptor,
    ): AndroidTunnelArtifactLifecycleState {
        requirePhase(state, "prepare reload", AndroidTunnelArtifactLifecyclePhase.Stable)
        check(state.cleanupOwners.isEmpty()) { "reload cannot overtake pending artifact cleanup" }
        val applied = checkNotNull(state.applied)
        check(artifact != applied.artifact) { "reload artifact is already applied" }
        check(artifact.sourceStateVersion.sameLineage(applied.artifact.sourceStateVersion)) {
            "reload artifact changes Core StateVersion lineage"
        }
        check(artifact.sourceStateVersion.generation >= applied.artifact.sourceStateVersion.generation) {
            "reload artifact regresses Core StateVersion"
        }
        return AndroidTunnelArtifactLifecycleState(
            epoch = nextEpoch(state),
            phase = AndroidTunnelArtifactLifecyclePhase.Prepared,
            durableCursor = state.durableCursor,
            operation = AndroidTunnelArtifactLifecycleOperation.Reload,
            prepared = AndroidPreparedTunnelArtifactOwnership(
                AndroidTunnelArtifactLifecycleOperation.Reload,
                state.durableCursor,
                artifact,
            ),
            applied = applied,
            retainedArtifacts = state.retainedArtifacts,
        )
    }

    fun dispatchPrepared(
        state: AndroidTunnelArtifactLifecycleState,
        desiredCursor: AndroidTunnelSessionCursor,
    ): AndroidTunnelArtifactLifecycleState {
        requirePhase(state, "dispatch prepared artifact", AndroidTunnelArtifactLifecyclePhase.Prepared)
        val prepared = checkNotNull(state.prepared)
        when (prepared.operation) {
            AndroidTunnelArtifactLifecycleOperation.Start ->
                validateReplacementCursor(prepared.expectedCursor, desiredCursor, "start")
            AndroidTunnelArtifactLifecycleOperation.Reload -> {
                val previous = checkNotNull(prepared.expectedCursor)
                validateRevisionCursor(previous, desiredCursor, "reload")
            }
            AndroidTunnelArtifactLifecycleOperation.Stop -> error("unreachable stop preparation")
        }
        val desired = AndroidTunnelArtifactOwner(desiredCursor, prepared.artifact)
        val oldApplied = state.applied
        val cleanup = if (
            prepared.operation == AndroidTunnelArtifactLifecycleOperation.Start && oldApplied != null
        ) {
            state.cleanupOwners + oldApplied
        } else {
            state.cleanupOwners
        }
        return AndroidTunnelArtifactLifecycleState(
            epoch = nextEpoch(state),
            phase = AndroidTunnelArtifactLifecyclePhase.Applying,
            durableCursor = desiredCursor,
            operation = prepared.operation,
            transitionBaseCursor = prepared.expectedCursor,
            desired = desired,
            applied = oldApplied,
            rollback = oldApplied,
            cleanupOwners = cleanup,
            retainedArtifacts = state.retainedArtifacts,
        )
    }

    /** Exact desired-owner proof promotes the artifact; merely newer StateVersion is rejected. */
    fun proveDesired(
        state: AndroidTunnelArtifactLifecycleState,
        proof: AndroidTunnelArtifactApplyProof,
    ): AndroidTunnelArtifactLifecycleState {
        requirePhase(
            state,
            "prove desired artifact",
            AndroidTunnelArtifactLifecyclePhase.Applying,
            AndroidTunnelArtifactLifecyclePhase.Unknown,
            AndroidTunnelArtifactLifecyclePhase.Failed,
        )
        check(proof.observedOwner == state.desired) { "apply proof does not bind the exact desired owner" }
        return AndroidTunnelArtifactLifecycleState(
            epoch = nextEpoch(state),
            phase = AndroidTunnelArtifactLifecyclePhase.Stable,
            durableCursor = state.durableCursor,
            applied = proof.observedOwner,
            cleanupOwners = state.cleanupOwners,
            retainedArtifacts = state.retainedArtifacts,
        )
    }

    fun markUnknown(state: AndroidTunnelArtifactLifecycleState): AndroidTunnelArtifactLifecycleState {
        requirePhase(state, "mark artifact apply unknown", AndroidTunnelArtifactLifecyclePhase.Applying)
        return state.copy(
            epoch = nextEpoch(state),
            phase = AndroidTunnelArtifactLifecyclePhase.Unknown,
        )
    }

    /**
     * Reverses only the durable release of a prepared Start/Reload capability.
     *
     * The caller must hold a claim-bound proof that the native adapter rejected the request before
     * dispatch, or a later authoritative observation that the exact desired owner was not applied.
     * No native-owner conclusion is inferred from lease/process state: this function merely restores
     * the exact Prepared ledger that existed immediately before [dispatchPrepared].
     */
    fun restorePreparedAfterNotDispatched(
        state: AndroidTunnelArtifactLifecycleState,
        desiredOwner: AndroidTunnelArtifactOwner,
        appliedOwner: AndroidTunnelArtifactOwner?,
    ): AndroidTunnelArtifactLifecycleState {
        requirePhase(
            state,
            "restore undispatched artifact preparation",
            AndroidTunnelArtifactLifecyclePhase.Applying,
            AndroidTunnelArtifactLifecyclePhase.Unknown,
        )
        val operation = checkNotNull(state.operation) {
            "undispatched preparation omitted its operation"
        }
        check(operation in setOf(
            AndroidTunnelArtifactLifecycleOperation.Start,
            AndroidTunnelArtifactLifecycleOperation.Reload,
        )) {
            "only Start or Reload can restore an undispatched preparation"
        }
        check(state.desired == desiredOwner) {
            "undispatched preparation proof changed the desired owner"
        }
        check(state.applied == appliedOwner && state.rollback == appliedOwner) {
            "undispatched preparation proof changed the applied owner fence"
        }
        val expectedCleanup = if (
            operation == AndroidTunnelArtifactLifecycleOperation.Start && appliedOwner != null
        ) {
            setOf(appliedOwner)
        } else {
            emptySet()
        }
        check(state.cleanupOwners == expectedCleanup) {
            "undispatched preparation has unexpected cleanup ownership"
        }
        if (operation == AndroidTunnelArtifactLifecycleOperation.Reload) {
            check(appliedOwner != null && state.transitionBaseCursor == appliedOwner.sessionCursor) {
                "undispatched Reload lost its exact applied baseline"
            }
        }
        return AndroidTunnelArtifactLifecycleState(
            epoch = nextEpoch(state),
            phase = AndroidTunnelArtifactLifecyclePhase.Prepared,
            durableCursor = state.transitionBaseCursor,
            operation = operation,
            prepared = AndroidPreparedTunnelArtifactOwnership(
                operation = operation,
                expectedCursor = state.transitionBaseCursor,
                artifact = desiredOwner.artifact,
            ),
            applied = appliedOwner,
            retainedArtifacts = state.retainedArtifacts,
        )
    }

    /**
     * Records that the process which owned an uncertain native apply no longer exists.
     *
     * Unlike [restorePreparedAfterNotDispatched], this transition does not claim that the former
     * applied owner is still physically alive. Reload keeps that descriptor only as its rollback
     * and artifact-retention baseline; Start drops every cleanup owner because process death has
     * already released those resources. The next claim must pass through [dispatchRuntimeRecovery]
     * before any native work is released.
     */
    fun restoreForRuntimeLoss(
        state: AndroidTunnelArtifactLifecycleState,
        desiredOwner: AndroidTunnelArtifactOwner,
        historicalAppliedOwner: AndroidTunnelArtifactOwner?,
    ): AndroidTunnelArtifactLifecycleState {
        requirePhase(
            state,
            "restore lost native runtime",
            AndroidTunnelArtifactLifecyclePhase.Unknown,
        )
        return runtimeLossRecoveryState(state, desiredOwner, historicalAppliedOwner)
    }

    /**
     * Exact process-epoch takeover for an apply claim whose lease is still active.
     *
     * The caller must separately consume the old receipt/current-process native commit fence in
     * the same Authority CAS. This lifecycle boundary only distinguishes the pre-CAS Applying
     * shape from ordinary Unknown reconciliation; both produce the same Recovering projection.
     */
    fun restoreActiveClaimForProcessLoss(
        state: AndroidTunnelArtifactLifecycleState,
        desiredOwner: AndroidTunnelArtifactOwner,
        historicalAppliedOwner: AndroidTunnelArtifactOwner?,
    ): AndroidTunnelArtifactLifecycleState {
        requirePhase(
            state,
            "restore superseded-process native runtime",
            AndroidTunnelArtifactLifecyclePhase.Applying,
        )
        return runtimeLossRecoveryState(state, desiredOwner, historicalAppliedOwner)
    }

    /**
     * Creates the write-before-dispatch obligation for an idle Active session whose process-local
     * native owner is proved absent. This is intentionally not Reload: the immutable descriptor is
     * unchanged while the process-owned session identity is replaced exactly once.
     */
    fun beginStableRuntimeRecovery(
        state: AndroidTunnelArtifactLifecycleState,
        desiredOwner: AndroidTunnelArtifactOwner,
    ): AndroidTunnelArtifactLifecycleState {
        requirePhase(
            state,
            "begin stable native runtime recovery",
            AndroidTunnelArtifactLifecyclePhase.Stable,
        )
        check(state.cleanupOwners.isEmpty()) {
            "stable native runtime recovery cannot overtake artifact cleanup"
        }
        val historical = checkNotNull(state.applied) {
            "stable native runtime recovery lacks its historical applied owner"
        }
        check(desiredOwner.artifact == historical.artifact) {
            "stable native runtime recovery changed the applied artifact"
        }
        validateReplacementCursor(
            historical.sessionCursor,
            desiredOwner.sessionCursor,
            "stable native runtime recovery",
        )
        return AndroidTunnelArtifactLifecycleState(
            epoch = nextEpoch(state),
            phase = AndroidTunnelArtifactLifecyclePhase.Recovering,
            durableCursor = desiredOwner.sessionCursor,
            operation = AndroidTunnelArtifactLifecycleOperation.Start,
            transitionBaseCursor = historical.sessionCursor,
            desired = desiredOwner,
            applied = historical,
            rollback = historical,
            cleanupOwners = emptySet(),
            retainedArtifacts = state.retainedArtifacts,
        )
    }

    /**
     * Creates an owner-absent cold Start for a newer same-lineage Core snapshot.
     *
     * The historical applied owner is retained only as the durable audit/rollback baseline until
     * the Ready Start is claimed. It is deliberately not added to cleanup owners: the caller must
     * have proved that no process resource currently owns it.
     */
    fun beginStableSnapshotRecovery(
        state: AndroidTunnelArtifactLifecycleState,
        desiredOwner: AndroidTunnelArtifactOwner,
    ): AndroidTunnelArtifactLifecycleState {
        requirePhase(
            state,
            "begin stable Core snapshot recovery",
            AndroidTunnelArtifactLifecyclePhase.Stable,
        )
        check(state.cleanupOwners.isEmpty()) {
            "Core snapshot recovery cannot overtake artifact cleanup"
        }
        val historical = checkNotNull(state.applied) {
            "Core snapshot recovery lacks its historical applied owner"
        }
        val previousSource = historical.artifact.sourceStateVersion
        val desiredSource = desiredOwner.artifact.sourceStateVersion
        check(
            desiredSource.sameLineage(previousSource) &&
                desiredSource.generation > previousSource.generation
        ) { "Core snapshot recovery StateVersion does not strictly advance its lineage" }
        check(desiredOwner.artifact.smartRouting == historical.artifact.smartRouting) {
            "Core snapshot recovery changed smart-routing preference"
        }
        validateReplacementCursor(
            historical.sessionCursor,
            desiredOwner.sessionCursor,
            "stable Core snapshot recovery",
        )
        return AndroidTunnelArtifactLifecycleState(
            epoch = nextEpoch(state),
            phase = AndroidTunnelArtifactLifecyclePhase.Recovering,
            durableCursor = desiredOwner.sessionCursor,
            operation = AndroidTunnelArtifactLifecycleOperation.Start,
            transitionBaseCursor = historical.sessionCursor,
            desired = desiredOwner,
            applied = historical,
            rollback = historical,
            cleanupOwners = emptySet(),
            retainedArtifacts = state.retainedArtifacts,
        )
    }

    private fun runtimeLossRecoveryState(
        state: AndroidTunnelArtifactLifecycleState,
        desiredOwner: AndroidTunnelArtifactOwner,
        historicalAppliedOwner: AndroidTunnelArtifactOwner?,
    ): AndroidTunnelArtifactLifecycleState {
        val operation = checkNotNull(state.operation) {
            "runtime-loss recovery omitted its apply operation"
        }
        check(operation in setOf(
            AndroidTunnelArtifactLifecycleOperation.Start,
            AndroidTunnelArtifactLifecycleOperation.Reload,
        )) {
            "runtime-loss recovery supports only Start or Reload"
        }
        check(state.desired == desiredOwner) {
            "runtime-loss recovery changed the desired owner"
        }
        check(state.applied == historicalAppliedOwner && state.rollback == historicalAppliedOwner) {
            "runtime-loss recovery changed the historical applied baseline"
        }
        if (operation == AndroidTunnelArtifactLifecycleOperation.Reload) {
            check(
                historicalAppliedOwner != null &&
                    state.transitionBaseCursor == historicalAppliedOwner.sessionCursor,
            ) { "runtime-loss Reload lost its historical applied baseline" }
        }
        return AndroidTunnelArtifactLifecycleState(
            epoch = nextEpoch(state),
            phase = AndroidTunnelArtifactLifecyclePhase.Recovering,
            durableCursor = desiredOwner.sessionCursor,
            operation = operation,
            transitionBaseCursor = state.transitionBaseCursor,
            desired = desiredOwner,
            applied = historicalAppliedOwner,
            rollback = historicalAppliedOwner,
            cleanupOwners = emptySet(),
            retainedArtifacts = state.retainedArtifacts,
        )
    }

    /** Converts a durable runtime-loss marker back into one active native apply attempt. */
    fun dispatchRuntimeRecovery(
        state: AndroidTunnelArtifactLifecycleState,
        desiredOwner: AndroidTunnelArtifactOwner,
    ): AndroidTunnelArtifactLifecycleState {
        requirePhase(
            state,
            "dispatch lost native runtime recovery",
            AndroidTunnelArtifactLifecyclePhase.Recovering,
        )
        check(state.desired == desiredOwner) {
            "runtime recovery claim changed the desired owner"
        }
        return if (state.operation == AndroidTunnelArtifactLifecycleOperation.Start) {
            state.copy(
                epoch = nextEpoch(state),
                phase = AndroidTunnelArtifactLifecyclePhase.Applying,
                applied = null,
                rollback = null,
                cleanupOwners = emptySet(),
            )
        } else {
            check(state.operation == AndroidTunnelArtifactLifecycleOperation.Reload) {
                "runtime recovery has an invalid operation"
            }
            state.copy(
                epoch = nextEpoch(state),
                phase = AndroidTunnelArtifactLifecyclePhase.Applying,
            )
        }
    }

    fun markFailed(
        state: AndroidTunnelArtifactLifecycleState,
        reason: String,
    ): AndroidTunnelArtifactLifecycleState {
        requirePhase(
            state,
            "mark artifact apply failed",
            AndroidTunnelArtifactLifecyclePhase.Applying,
            AndroidTunnelArtifactLifecyclePhase.Unknown,
        )
        validateFailureReason(reason)
        return state.copy(
            epoch = nextEpoch(state),
            phase = AndroidTunnelArtifactLifecyclePhase.Failed,
            failureReason = reason,
        )
    }

    /** Records a proved-retained cleanup owner without weakening the stopped recovery fence. */
    fun recordCleanupFailure(
        state: AndroidTunnelArtifactLifecycleState,
        reason: String,
    ): AndroidTunnelArtifactLifecycleState {
        requirePhase(state, "record artifact cleanup failure", AndroidTunnelArtifactLifecyclePhase.Stopping)
        check(state.operation == AndroidTunnelArtifactLifecycleOperation.Stop) {
            "cleanup failure requires a stopping artifact owner set"
        }
        validateFailureReason(reason)
        return state.copy(
            epoch = nextEpoch(state),
            phase = AndroidTunnelArtifactLifecyclePhase.Failed,
            failureReason = reason,
        )
    }

    /** A native witness proved the first Start desired owner was never installed. */
    fun proveStartNotAppliedAndStop(
        state: AndroidTunnelArtifactLifecycleState,
        desiredOwner: AndroidTunnelArtifactOwner,
        stoppedCursor: AndroidTunnelSessionCursor,
    ): AndroidTunnelArtifactLifecycleState {
        requirePhase(
            state,
            "prove Start not applied",
            AndroidTunnelArtifactLifecyclePhase.Applying,
            AndroidTunnelArtifactLifecyclePhase.Unknown,
        )
        check(state.operation == AndroidTunnelArtifactLifecycleOperation.Start) {
            "Start not-applied proof does not follow Start"
        }
        check(state.desired == desiredOwner) { "Start not-applied proof changed the desired owner" }
        check(state.applied == null && state.rollback == null && state.cleanupOwners.isEmpty()) {
            "Start not-applied proof coexists with another possible native owner"
        }
        validateReplacementCursor(desiredOwner.sessionCursor, stoppedCursor, "failed start")
        return AndroidTunnelArtifactLifecycleState(
            epoch = nextEpoch(state),
            phase = AndroidTunnelArtifactLifecyclePhase.Stopped,
            durableCursor = stoppedCursor,
            retainedArtifacts = state.retainedArtifacts,
        )
    }

    /** Records a failed rollback attempt without weakening either possible-owner fence. */
    fun recordRollbackFailure(
        state: AndroidTunnelArtifactLifecycleState,
        reason: String,
    ): AndroidTunnelArtifactLifecycleState {
        requirePhase(state, "record artifact rollback failure", AndroidTunnelArtifactLifecyclePhase.Failed)
        check(state.operation == AndroidTunnelArtifactLifecycleOperation.Reload) {
            "only a failed reload can record rollback failure"
        }
        check(state.rollback != null) { "failed reload has no rollback owner" }
        validateFailureReason(reason)
        return state.copy(
            epoch = nextEpoch(state),
            failureReason = reason,
        )
    }

    /**
     * Exact rollback proof restores the old native owner to Stable. The failed desired descriptor
     * becomes explicit evidence and cannot be collected until [releaseRetained].
     */
    fun proveRollback(
        state: AndroidTunnelArtifactLifecycleState,
        proof: AndroidTunnelArtifactApplyProof,
    ): AndroidTunnelArtifactLifecycleState {
        requirePhase(state, "prove artifact rollback", AndroidTunnelArtifactLifecyclePhase.Failed)
        val rollback = checkNotNull(state.rollback) { "failed start has no rollback owner" }
        check(proof.observedOwner == rollback) { "rollback proof does not bind the exact rollback owner" }
        val failedDesired = checkNotNull(state.desired)
        return AndroidTunnelArtifactLifecycleState(
            epoch = nextEpoch(state),
            phase = AndroidTunnelArtifactLifecyclePhase.Stable,
            durableCursor = rollback.sessionCursor,
            applied = rollback,
            cleanupOwners = state.cleanupOwners - rollback,
            retainedArtifacts = state.retainedArtifacts + failedDesired.artifact,
        )
    }

    /** Advances a stopped fence only after cancellation of a Start that has prepared no artifact. */
    fun cancelStoppedPreparation(
        state: AndroidTunnelArtifactLifecycleState,
        expectedCursor: AndroidTunnelSessionCursor,
        stoppedCursor: AndroidTunnelSessionCursor,
    ): AndroidTunnelArtifactLifecycleState {
        requirePhase(state, "cancel stopped Start preparation", AndroidTunnelArtifactLifecyclePhase.Stopped)
        check(state.durableCursor == expectedCursor && state.operation == null && state.transitionBaseCursor == null &&
            state.prepared == null && state.desired == null && state.applied == null && state.rollback == null &&
            state.cleanupOwners.isEmpty()) { "stopped preparation owns an artifact or a different cursor" }
        validateReplacementCursor(expectedCursor, stoppedCursor, "cancel stopped Start preparation")
        return restoreStopped(stoppedCursor, state.retainedArtifacts, nextEpoch(state))
    }

    /**
     * Moves every possibly native owner into cleanup. Unknown/failed/in-flight evidence is retained
     * even after cleanup and requires [releaseRetained] before it becomes GC eligible.
     */
    fun beginStop(
        state: AndroidTunnelArtifactLifecycleState,
        stoppedCursor: AndroidTunnelSessionCursor,
    ): AndroidTunnelArtifactLifecycleState {
        requirePhase(
            state,
            "begin artifact stop",
            AndroidTunnelArtifactLifecyclePhase.Stable,
            AndroidTunnelArtifactLifecyclePhase.Prepared,
            AndroidTunnelArtifactLifecyclePhase.Recovering,
            AndroidTunnelArtifactLifecyclePhase.Applying,
            AndroidTunnelArtifactLifecyclePhase.Unknown,
            AndroidTunnelArtifactLifecyclePhase.Failed,
        )
        validateReplacementCursor(state.durableCursor, stoppedCursor, "stop")
        if (state.phase == AndroidTunnelArtifactLifecyclePhase.Recovering) {
            check(state.cleanupOwners.isEmpty()) {
                "unclaimed runtime recovery unexpectedly owns native cleanup"
            }
            return AndroidTunnelArtifactLifecycleState(
                epoch = nextEpoch(state),
                phase = AndroidTunnelArtifactLifecyclePhase.Stopped,
                durableCursor = stoppedCursor,
                retainedArtifacts = state.retainedArtifacts,
            )
        }
        val possibleOwners = buildSet {
            addAll(state.cleanupOwners)
            state.desired?.let(::add)
            state.applied?.let(::add)
            state.rollback?.let(::add)
        }
        val preserveEvidence = state.phase in setOf(
            AndroidTunnelArtifactLifecyclePhase.Applying,
            AndroidTunnelArtifactLifecyclePhase.Unknown,
            AndroidTunnelArtifactLifecyclePhase.Failed,
        )
        val retained = if (preserveEvidence) {
            state.retainedArtifacts + possibleOwners.map(AndroidTunnelArtifactOwner::artifact)
        } else {
            state.retainedArtifacts
        }
        return if (possibleOwners.isEmpty()) {
            AndroidTunnelArtifactLifecycleState(
                epoch = nextEpoch(state),
                phase = AndroidTunnelArtifactLifecyclePhase.Stopped,
                durableCursor = stoppedCursor,
                retainedArtifacts = retained,
            )
        } else {
            AndroidTunnelArtifactLifecycleState(
                epoch = nextEpoch(state),
                phase = AndroidTunnelArtifactLifecyclePhase.Stopping,
                durableCursor = stoppedCursor,
                operation = AndroidTunnelArtifactLifecycleOperation.Stop,
                cleanupOwners = possibleOwners,
                retainedArtifacts = retained,
            )
        }
    }

    fun proveCleanup(
        state: AndroidTunnelArtifactLifecycleState,
        proof: AndroidTunnelArtifactCleanupProof,
    ): AndroidTunnelArtifactLifecycleState {
        requirePhase(
            state,
            "prove artifact cleanup",
            AndroidTunnelArtifactLifecyclePhase.Stable,
            AndroidTunnelArtifactLifecyclePhase.Stopping,
        )
        check(proof.releasedOwner in state.cleanupOwners) {
            "cleanup proof does not bind an outstanding owner"
        }
        val remaining = state.cleanupOwners - proof.releasedOwner
        return if (state.phase == AndroidTunnelArtifactLifecyclePhase.Stopping && remaining.isEmpty()) {
            AndroidTunnelArtifactLifecycleState(
                epoch = nextEpoch(state),
                phase = AndroidTunnelArtifactLifecyclePhase.Stopped,
                durableCursor = state.durableCursor,
                retainedArtifacts = state.retainedArtifacts,
            )
        } else {
            state.copy(
                epoch = nextEpoch(state),
                cleanupOwners = remaining,
            )
        }
    }

    fun releaseRetained(
        state: AndroidTunnelArtifactLifecycleState,
        hashes: Set<String>,
    ): AndroidTunnelArtifactLifecycleState {
        requirePhase(
            state,
            "release retained artifacts",
            AndroidTunnelArtifactLifecyclePhase.Stable,
            AndroidTunnelArtifactLifecyclePhase.Stopped,
        )
        check(state.cleanupOwners.isEmpty()) { "retained evidence cannot release before cleanup" }
        check(hashes.isNotEmpty()) { "retained artifact release is empty" }
        hashes.forEach(::requireCanonicalArtifactHash)
        val retainedHashes = state.retainedArtifacts.mapTo(mutableSetOf()) { it.sha256 }
        check(hashes.all(retainedHashes::contains)) { "retained artifact release names an unknown hash" }
        return state.copy(
            epoch = nextEpoch(state),
            retainedArtifacts = state.retainedArtifacts.filterNot { it.sha256 in hashes }.toSet(),
        )
    }

    fun referencedHashes(state: AndroidTunnelArtifactLifecycleState): Set<String> =
        referencedArtifacts(state).mapTo(sortedSetOf()) { it.sha256 }

    fun ownerFence(state: AndroidTunnelArtifactLifecycleState): AndroidTunnelArtifactOwnerFence =
        AndroidTunnelArtifactOwnerFence(
            epoch = state.epoch,
            phase = state.phase,
            operation = state.operation,
            durableCursor = state.durableCursor,
            transitionBaseCursor = state.transitionBaseCursor,
            desired = state.desired,
            applied = state.applied,
            rollback = state.rollback,
            cleanupOwners = state.cleanupOwners.toSet(),
        )

    fun requireOwnerFence(
        state: AndroidTunnelArtifactLifecycleState,
        expected: AndroidTunnelArtifactOwnerFence,
    ) {
        check(ownerFence(state) == expected) { "artifact lifecycle owner fence is stale" }
    }

    fun references(state: AndroidTunnelArtifactLifecycleState): AndroidTunnelArtifactReferenceSet {
        val descriptors = referencedArtifacts(state)
        val contents = descriptors.mapTo(mutableSetOf()) { it.content }
        return AndroidTunnelArtifactReferenceSet(
            epoch = state.epoch,
            descriptors = descriptors,
            contents = contents,
            hashes = contents.mapTo(sortedSetOf()) { it.sha256 },
        )
    }

    /**
     * Plans deletion from a supplied content-addressed store snapshot. If any required hash is
     * absent, deletion is empty so a corrupt/incomplete inventory cannot cascade into data loss.
     */
    fun planGc(
        state: AndroidTunnelArtifactLifecycleState,
        storedHashes: Set<String>,
    ): AndroidTunnelArtifactGcPlan {
        check(storedHashes.size <= MAX_GC_INVENTORY_ENTRIES) { "artifact GC inventory is too large" }
        storedHashes.forEach(::requireCanonicalArtifactHash)
        val required = referencedHashes(state)
        val missing = (required - storedHashes).toSortedSet()
        val keep = (required intersect storedHashes).toSortedSet()
        val delete = if (missing.isEmpty()) (storedHashes - required).toSortedSet() else sortedSetOf()
        return AndroidTunnelArtifactGcPlan(keep, delete, missing)
    }

    private fun referencedArtifacts(
        state: AndroidTunnelArtifactLifecycleState,
    ): Set<AndroidTunnelArtifactDescriptor> = buildSet {
        state.prepared?.artifact?.let(::add)
        state.desired?.artifact?.let(::add)
        state.applied?.artifact?.let(::add)
        state.rollback?.artifact?.let(::add)
        state.cleanupOwners.mapTo(this) { it.artifact }
        addAll(state.retainedArtifacts)
    }

    private fun nextEpoch(state: AndroidTunnelArtifactLifecycleState): Long {
        check(state.epoch < Long.MAX_VALUE) { "artifact lifecycle epoch overflow" }
        return state.epoch + 1
    }

    private fun requirePhase(
        state: AndroidTunnelArtifactLifecycleState,
        transition: String,
        vararg allowed: AndroidTunnelArtifactLifecyclePhase,
    ) {
        check(state.phase in allowed) { "$transition is illegal from ${state.phase}" }
    }
}

private object AndroidTunnelArtifactLifecycleInvariants {
    fun validate(state: AndroidTunnelArtifactLifecycleState) {
        require(state.epoch > 0) { "artifact lifecycle epoch must be positive" }
        state.durableCursor?.let(::validateArtifactCursor)
        state.cleanupOwners.forEach { validateArtifactCursor(it.sessionCursor) }
        validateArtifactIdentityAgreement(state)
        state.failureReason?.let(::validateFailureReason)

        when (state.phase) {
            AndroidTunnelArtifactLifecyclePhase.Empty -> {
                require(state.durableCursor == null) { "empty artifact state has a cursor" }
                requireNoTransitionState(state)
                require(state.retainedArtifacts.isEmpty()) { "empty artifact state retains artifacts" }
            }
            AndroidTunnelArtifactLifecyclePhase.Stopped -> {
                require(state.durableCursor != null) { "stopped artifact state lacks a cursor" }
                requireNoTransitionState(state)
            }
            AndroidTunnelArtifactLifecyclePhase.Stable -> {
                require(state.operation == null && state.prepared == null && state.desired == null) {
                    "stable artifact state contains pending work"
                }
                require(
                    state.transitionBaseCursor == null && state.rollback == null &&
                        state.failureReason == null,
                ) {
                    "stable artifact state contains recovery work"
                }
                val applied = requireNotNull(state.applied) { "stable artifact state lacks applied owner" }
                require(state.durableCursor == applied.sessionCursor) {
                    "stable artifact owner does not bind the durable cursor"
                }
                require(applied !in state.cleanupOwners) { "applied owner is also pending cleanup" }
            }
            AndroidTunnelArtifactLifecyclePhase.Prepared -> validatePrepared(state)
            AndroidTunnelArtifactLifecyclePhase.Recovering -> validateRecovering(state)
            AndroidTunnelArtifactLifecyclePhase.Applying,
            AndroidTunnelArtifactLifecyclePhase.Unknown,
            -> validateApplyState(state)
            AndroidTunnelArtifactLifecyclePhase.Failed -> if (
                state.operation == AndroidTunnelArtifactLifecycleOperation.Stop
            ) {
                validateCleanupFailureState(state)
            } else {
                validateApplyState(state)
            }
            AndroidTunnelArtifactLifecyclePhase.Stopping -> {
                require(state.durableCursor != null) { "stopping artifact state lacks a cursor" }
                require(state.operation == AndroidTunnelArtifactLifecycleOperation.Stop) {
                    "stopping artifact state lacks stop operation"
                }
                require(
                    state.transitionBaseCursor == null && state.prepared == null &&
                        state.desired == null && state.applied == null && state.rollback == null,
                ) { "stopping artifact state still exposes an active owner" }
                require(state.cleanupOwners.isNotEmpty()) { "stopping artifact state lacks cleanup owners" }
                require(state.failureReason == null) { "stopping artifact state carries apply failure" }
            }
        }
    }

    private fun validatePrepared(state: AndroidTunnelArtifactLifecycleState) {
        val prepared = requireNotNull(state.prepared) { "prepared artifact state lacks an artifact" }
        require(state.operation == prepared.operation) { "prepared artifact operation is inconsistent" }
        require(state.transitionBaseCursor == null) { "prepared artifact state has a transition base" }
        require(state.durableCursor == prepared.expectedCursor) {
            "prepared artifact expected cursor is stale"
        }
        require(state.desired == null && state.rollback == null) {
            "prepared artifact state contains dispatched ownership"
        }
        require(state.failureReason == null && state.cleanupOwners.isEmpty()) {
            "prepared artifact state contains terminal work"
        }
        when (prepared.operation) {
            AndroidTunnelArtifactLifecycleOperation.Start -> {
                require(state.applied == null || state.applied.sessionCursor == state.durableCursor) {
                    "prepared start applied owner is stale"
                }
            }
            AndroidTunnelArtifactLifecycleOperation.Reload -> {
                val applied = requireNotNull(state.applied) { "prepared reload lacks applied owner" }
                require(applied.sessionCursor == state.durableCursor) {
                    "prepared reload applied owner is stale"
                }
                require(prepared.artifact != applied.artifact) {
                    "prepared reload artifact is already applied"
                }
                require(
                    prepared.artifact.sourceStateVersion.sameLineage(
                        applied.artifact.sourceStateVersion,
                    ) && prepared.artifact.sourceStateVersion.generation >=
                        applied.artifact.sourceStateVersion.generation,
                ) { "prepared reload Core StateVersion is invalid" }
            }
            AndroidTunnelArtifactLifecycleOperation.Stop -> error("stop cannot be prepared")
        }
    }

    private fun validateRecovering(state: AndroidTunnelArtifactLifecycleState) {
        require(state.prepared == null) { "runtime recovery retains prepared state" }
        val desired = requireNotNull(state.desired) { "runtime recovery lacks desired owner" }
        require(state.durableCursor == desired.sessionCursor) {
            "runtime recovery desired owner does not bind the durable cursor"
        }
        require(state.rollback == state.applied) {
            "runtime recovery rollback baseline differs from its historical applied owner"
        }
        require(state.cleanupOwners.isEmpty()) {
            "runtime recovery retained a process-owned cleanup resource"
        }
        require(state.failureReason == null) { "runtime recovery contains a terminal failure" }
        when (state.operation) {
            AndroidTunnelArtifactLifecycleOperation.Reload -> {
                val applied = requireNotNull(state.applied) {
                    "runtime recovery Reload lacks its historical applied baseline"
                }
                require(state.transitionBaseCursor == applied.sessionCursor) {
                    "runtime recovery Reload changed its transition baseline"
                }
                validateRevisionCursor(applied.sessionCursor, desired.sessionCursor, "runtime recovery Reload")
                require(desired.sessionCursor.ref == applied.sessionCursor.ref) {
                    "runtime recovery Reload changes session identity"
                }
            }
            AndroidTunnelArtifactLifecycleOperation.Start -> {
                validateReplacementCursor(
                    state.transitionBaseCursor,
                    desired.sessionCursor,
                    "runtime recovery Start",
                )
                state.applied?.let { applied ->
                    require(applied.sessionCursor == state.transitionBaseCursor) {
                        "runtime recovery Start changed its historical baseline"
                    }
                }
            }
            else -> error("runtime recovery has an invalid operation")
        }
    }

    private fun validateCleanupFailureState(state: AndroidTunnelArtifactLifecycleState) {
        require(state.durableCursor != null) { "failed cleanup state lacks its stopped cursor" }
        require(
            state.transitionBaseCursor == null && state.prepared == null &&
                state.desired == null && state.applied == null && state.rollback == null,
        ) { "failed cleanup state exposes a live apply owner" }
        require(state.cleanupOwners.isNotEmpty()) { "failed cleanup state lacks recovery owners" }
        require(state.failureReason != null) { "failed cleanup state lacks a reason" }
    }

    private fun validateApplyState(state: AndroidTunnelArtifactLifecycleState) {
        require(state.prepared == null) { "dispatched artifact state remains prepared" }
        val desired = requireNotNull(state.desired) { "dispatched artifact state lacks desired owner" }
        require(state.durableCursor == desired.sessionCursor) {
            "desired artifact owner does not bind the durable cursor"
        }
        require(state.operation in setOf(
            AndroidTunnelArtifactLifecycleOperation.Start,
            AndroidTunnelArtifactLifecycleOperation.Reload,
        )) { "dispatched artifact state has an invalid operation" }
        require(state.rollback == state.applied) { "rollback owner differs from applied baseline" }
        when (state.phase) {
            AndroidTunnelArtifactLifecyclePhase.Failed ->
                require(state.failureReason != null) { "failed artifact state lacks a reason" }
            else -> {
                require(state.failureReason == null) { "non-failed artifact state has a failure reason" }
            }
        }
        when (state.operation) {
            AndroidTunnelArtifactLifecycleOperation.Reload -> {
                val applied = requireNotNull(state.applied) { "reload lacks applied baseline" }
                require(state.transitionBaseCursor == applied.sessionCursor) {
                    "reload transition base differs from applied baseline"
                }
                validateRevisionCursor(applied.sessionCursor, desired.sessionCursor, "reload state")
                require(state.cleanupOwners.isEmpty()) { "reload baseline cannot be cleanup-owned" }
                require(desired.sessionCursor.ref == applied.sessionCursor.ref) {
                    "reload changes session identity"
                }
            }
            AndroidTunnelArtifactLifecycleOperation.Start -> {
                val applied = state.applied
                validateReplacementCursor(
                    state.transitionBaseCursor,
                    desired.sessionCursor,
                    "start state",
                )
                if (applied == null) {
                    require(state.cleanupOwners.isEmpty()) { "first start has a cleanup owner" }
                } else {
                    require(applied.sessionCursor == state.transitionBaseCursor) {
                        "replaced start baseline differs from applied owner"
                    }
                    require(applied in state.cleanupOwners) { "replaced start owner lacks cleanup ownership" }
                }
            }
            else -> error("invalid apply operation")
        }
    }

    private fun requireNoTransitionState(state: AndroidTunnelArtifactLifecycleState) {
        require(
            state.operation == null && state.transitionBaseCursor == null &&
                state.prepared == null && state.desired == null &&
                state.applied == null && state.rollback == null &&
                state.cleanupOwners.isEmpty() && state.failureReason == null,
        ) { "terminal artifact state contains transition work" }
    }

    private fun validateArtifactIdentityAgreement(state: AndroidTunnelArtifactLifecycleState) {
        val artifacts = buildList {
            state.prepared?.artifact?.let(::add)
            state.desired?.artifact?.let(::add)
            state.applied?.artifact?.let(::add)
            state.rollback?.artifact?.let(::add)
            state.cleanupOwners.mapTo(this) { it.artifact }
            addAll(state.retainedArtifacts)
        }
        artifacts.groupBy(AndroidTunnelArtifactDescriptor::sha256).forEach { (hash, values) ->
            require(values.map(AndroidTunnelArtifactDescriptor::content).distinct().size == 1) {
                "artifact hash $hash has conflicting content size"
            }
        }
    }
}

private fun validateReplacementCursor(
    previous: AndroidTunnelSessionCursor?,
    next: AndroidTunnelSessionCursor,
    operation: String,
) {
    validateArtifactCursor(next)
    if (previous == null) {
        check(next.ref.generation == 1L && next.revision == 1L) {
            "$operation first cursor must start at generation/revision one"
        }
        return
    }
    validateArtifactCursor(previous)
    check(previous.ref.generation < Long.MAX_VALUE) { "$operation session generation overflow" }
    check(next.ref.token != previous.ref.token) { "$operation replacement reuses session token" }
    check(next.ref.generation == previous.ref.generation + 1) {
        "$operation replacement generation is not exact"
    }
    check(next.revision == 1L) { "$operation replacement revision must be one" }
    check(next.updatedUnixMs > previous.updatedUnixMs) { "$operation replacement time is not monotonic" }
}

private fun validateRevisionCursor(
    previous: AndroidTunnelSessionCursor,
    next: AndroidTunnelSessionCursor,
    operation: String,
) {
    validateArtifactCursor(previous)
    validateArtifactCursor(next)
    check(previous.revision < Long.MAX_VALUE) { "$operation session revision overflow" }
    check(next.ref == previous.ref) { "$operation cursor changes session identity" }
    check(next.revision == previous.revision + 1) { "$operation revision is not exact" }
    check(next.updatedUnixMs > previous.updatedUnixMs) { "$operation time is not monotonic" }
}

private fun validateArtifactCursor(cursor: AndroidTunnelSessionCursor) {
    require(ARTIFACT_SHA256_PATTERN.matches(cursor.ref.token)) { "artifact owner session token is invalid" }
    require(cursor.ref.token != ZERO_ARTIFACT_TOKEN) { "artifact owner session token is zero" }
    require(cursor.ref.generation > 0) { "artifact owner session generation is invalid" }
    require(cursor.revision > 0) { "artifact owner session revision is invalid" }
    require(cursor.updatedUnixMs > 0) { "artifact owner session timestamp is invalid" }
}

private fun validateFailureReason(reason: String) {
    require(reason.isNotBlank()) { "artifact failure reason is blank" }
    require(reason == reason.trim()) { "artifact failure reason is not canonical" }
    require(reason.none(Char::isISOControl)) { "artifact failure reason contains control characters" }
    require(reason.toByteArray(StandardCharsets.UTF_8).size <= MAX_ARTIFACT_FAILURE_BYTES) {
        "artifact failure reason is too large"
    }
}

private fun requireCanonicalArtifactHash(hash: String) {
    require(ARTIFACT_SHA256_PATTERN.matches(hash)) { "tunnel artifact hash is not canonical" }
}

private val ARTIFACT_SHA256_PATTERN = Regex("[0-9a-f]{64}")
internal const val MAX_TUNNEL_ARTIFACT_BYTES = 4L * 1024 * 1024
private const val MAX_ARTIFACT_FAILURE_BYTES = 512
private const val MAX_GC_INVENTORY_ENTRIES = 4096
private val ZERO_ARTIFACT_TOKEN = "0".repeat(64)
