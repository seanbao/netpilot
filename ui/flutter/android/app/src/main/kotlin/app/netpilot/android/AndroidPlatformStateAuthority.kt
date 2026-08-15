package app.netpilot.android

import java.nio.charset.StandardCharsets
import java.security.MessageDigest

/**
 * Complete storage-neutral Android platform authority.
 *
 * The legacy envelope remains a read-model for existing callers. It is not an independent durable
 * owner: Host version/commands, effect histories, lifecycle ownership, and artifact ownership all
 * live in [host] and must be committed by one Store CAS.
 */
@ConsistentCopyVisibility
internal data class AndroidPlatformStateAuthority internal constructor(
    val host: AndroidHostDurableAggregate,
    val tunnelSession: AndroidTunnelSession?,
    val corruptTunnelSnapshot: AndroidCorruptTunnelSnapshot?,
    val preferences: AndroidPlatformPreferences?,
    val permissionRequests: List<AndroidVpnPermissionRequestRegistration>,
    val dedupeFloorUnixMs: Long,
) {
    init {
        AndroidPlatformStateAuthorityPolicy.validate(this)
    }

    val hostStateVersion: AndroidHostStateVersion
        get() = host.version

    val hostCommands: Map<String, AndroidHostCommandRecord>
        get() = host.commands

    fun envelopeView(): AndroidPlatformStateEnvelope = AndroidPlatformStateEnvelope(
        hostStateVersion = host.version,
        tunnelSession = tunnelSession,
        corruptTunnelSnapshot = corruptTunnelSnapshot,
        preferences = preferences,
        permissionRequests = permissionRequests.toList(),
        hostCommands = host.commands.toMap(),
        dedupeFloorUnixMs = host.dedupeFloorUnixMs,
    )
}

internal class AndroidPlatformStateAuthorityException(message: String) : IllegalStateException(message)

/** Exact immutable content staged for insertion in the same SQLite transaction as its first pin. */
internal class AndroidPlatformArtifactContentWrite(
    val identity: AndroidTunnelArtifactContentIdentity,
    bytes: ByteArray,
) {
    private val ownedBytes = bytes.copyOf()

    init {
        if (
            ownedBytes.size.toLong() != identity.sizeBytes ||
            AndroidPlatformStateAuthorityPolicy.sha256(ownedBytes) != identity.sha256
        ) {
            throw AndroidPlatformStateAuthorityException(
                "artifact write bytes do not match their content identity",
            )
        }
    }

    fun bytes(): ByteArray = ownedBytes.copyOf()

    override fun equals(other: Any?): Boolean =
        other is AndroidPlatformArtifactContentWrite &&
            identity == other.identity &&
            ownedBytes.contentEquals(other.ownedBytes)

    override fun hashCode(): Int = 31 * identity.hashCode() + ownedBytes.contentHashCode()
}

/** Initial install unit. Every supplied content item must be pinned by the installed authority. */
internal data class AndroidPlatformStateAuthorityInstall(
    val authority: AndroidPlatformStateAuthority,
    val artifactWrites: List<AndroidPlatformArtifactContentWrite> = emptyList(),
) {
    init {
        AndroidPlatformStateAuthorityPolicy.validateArtifactWrites(authority, artifactWrites)
    }
}

/**
 * One complete HostVersion + artifact-fence CAS.
 *
 * [nativeRuntimeFence] is observation evidence, not a side-effect capability. When present, the
 * SQLite Store must compare it with the native proof ledger inside the same transaction as the
 * Host CAS. This closes the resource-observation-to-Host-commit race without granting the pure
 * Authority model access to a Service or native handle.
 */
internal data class AndroidPlatformStateAuthorityCommit(
    val expectedHostStateVersion: AndroidHostStateVersion,
    val expectedArtifactFence: AndroidTunnelArtifactOwnerFence,
    val authority: AndroidPlatformStateAuthority,
    val artifactWrites: List<AndroidPlatformArtifactContentWrite> = emptyList(),
    val nativeRuntimeFence: AndroidPlatformNativeRuntimeCommitFence? = null,
    val nativeRuntimeDetachedFence: AndroidPlatformNativeRuntimeDetachedFence? = null,
    val nativeRuntimeTopologyFence: AndroidPlatformNativeRuntimeStableStateFence? = null,
) {
    init {
        if (
            expectedHostStateVersion.generation == Long.MAX_VALUE ||
            authority.hostStateVersion.lineage != expectedHostStateVersion.lineage ||
            authority.hostStateVersion.generation != expectedHostStateVersion.generation + 1
        ) {
            throw AndroidPlatformStateAuthorityException(
                "platform authority commit must advance the exact HostStateVersion once",
            )
        }
        AndroidPlatformStateAuthorityPolicy.validateArtifactWrites(authority, artifactWrites)
        nativeRuntimeFence?.let { fence ->
            val key = fence.receiptKey
            val effect = authority.host.effectHistories.values.asSequence()
                .flatten()
                .filter { candidate -> candidate.effectID == key.effectID }
                .singleOrNull()
                ?: throw AndroidPlatformStateAuthorityException(
                    "native runtime fence does not name one retained Host effect",
                )
            val proof = effect.lastProof
                ?: throw AndroidPlatformStateAuthorityException(
                    "native runtime fence effect has no retained proof",
                )
            if (
                effect.kind != key.kind ||
                effect.attempt != key.attempt ||
                proof.claimFingerprint != key.claimFingerprint ||
                proof.externalWitnessID != fence.externalWitnessID ||
                proof.nativeRuntimeFenceFingerprint != fence.fingerprint()
            ) {
                throw AndroidPlatformStateAuthorityException(
                    "native runtime fence differs from its retained Host proof",
                )
            }
        }
        nativeRuntimeDetachedFence?.let { fence ->
            val restoreEffects = authority.host.effectHistories.values.asSequence()
                .flatten()
                .filter { effect ->
                    !effect.state.terminal &&
                        effect.commandRef.operation ==
                            AndroidHostCommandOperation.RestoreNativeRuntime &&
                        effect.kind == AndroidHostCommandEffectKind.StartNativeTunnel
                }
                .toList()
            val effect = restoreEffects.singleOrNull()
            val lifecycle = authority.host.artifactLifecycle
            val historical = lifecycle.applied
            val transitionBase = lifecycle.transitionBaseCursor
            val identity = transitionBase?.let { cursor ->
                AndroidPlatformIdleNativeRuntimeRecoveryIdentityPolicy.create(
                    fence,
                    cursor,
                    authority.dedupeFloorUnixMs,
                )
            }
            val command = effect?.let { authority.host.commands[it.commandRef.logicalID] }
            val expectedDesired = identity?.let { expected ->
                val cursor = requireNotNull(transitionBase)
                AndroidPlatformHostCommandIdentityPolicy.runtimeRecoveryDesiredCursor(
                    expected.ref,
                    cursor,
                    maxOf(fence.updatedUnixMs, cursor.updatedUnixMs + 1),
                )
            }
            if (
                restoreEffects.size != 1 ||
                effect?.state != AndroidHostCommandEffectState.Ready ||
                lifecycle.phase !=
                    AndroidTunnelArtifactLifecyclePhase.Recovering ||
                lifecycle.operation !=
                    AndroidTunnelArtifactLifecycleOperation.Start ||
                historical == null ||
                historical.sessionCursor != transitionBase ||
                identity == null ||
                command?.ref != identity.ref ||
                command.canonicalPayload != identity.canonicalPayload ||
                command.targetSession != transitionBase ||
                effect.effectID != AndroidPlatformHostCommandIdentityPolicy.effectID(identity.ref, 1) ||
                effect.targetSession != transitionBase ||
                effect.desiredSession != expectedDesired ||
                effect.desiredArtifact != historical.artifact ||
                lifecycle.desired != expectedDesired?.let { cursor ->
                    AndroidTunnelArtifactOwner(cursor, historical.artifact)
                }
            ) {
                throw AndroidPlatformStateAuthorityException(
                    "detached runtime fence does not bind one Ready restore obligation",
                )
            }
        }
    }
}

/** Proven single-command append that can use the normalized SQLite delta path. */
internal data class AndroidPlatformStateAppendAdmission(
    val commandLogicalID: String,
)

/**
 * Recognizes the narrow durable-admission shape without weakening the complete Authority model.
 *
 * Existing commands/effects and all non-Host correlation domains must remain byte-model equal.
 * Session, artifact lifecycle, and lifecycle ownership may advance because Start/Stop admission
 * owns those projections in the same HostVersion CAS. Compaction, proof settlement, artifact
 * materialization, and native-fenced commits deliberately fall back to the complete writer.
 */
internal object AndroidPlatformStateAppendAdmissionPolicy {
    fun classify(
        expected: AndroidPlatformStateAuthority,
        candidate: AndroidPlatformStateAuthorityCommit,
    ): AndroidPlatformStateAppendAdmission? {
        val next = candidate.authority
        if (
            candidate.expectedHostStateVersion != expected.hostStateVersion ||
            candidate.expectedArtifactFence !=
            AndroidTunnelArtifactLifecycle.ownerFence(expected.host.artifactLifecycle) ||
            candidate.artifactWrites.isNotEmpty() ||
            candidate.nativeRuntimeFence != null ||
            candidate.nativeRuntimeDetachedFence != null ||
            candidate.nativeRuntimeTopologyFence != null ||
            next.preferences != expected.preferences ||
            next.permissionRequests != expected.permissionRequests ||
            next.corruptTunnelSnapshot != expected.corruptTunnelSnapshot ||
            next.dedupeFloorUnixMs != expected.dedupeFloorUnixMs ||
            next.host.dedupeFloorUnixMs != expected.host.dedupeFloorUnixMs ||
            next.host.effectHistoryFloorUnixMs != expected.host.effectHistoryFloorUnixMs
        ) {
            return null
        }
        val addedCommands = next.host.commands.keys - expected.host.commands.keys
        if (
            addedCommands.size != 1 ||
            expected.host.commands.any { (logicalID, command) ->
                next.host.commands[logicalID] != command
            }
        ) {
            return null
        }
        val logicalID = addedCommands.single()
        val addedHistories = next.host.effectHistories.keys - expected.host.effectHistories.keys
        if (
            addedHistories != setOf(logicalID) ||
            expected.host.effectHistories.any { (existingID, history) ->
                next.host.effectHistories[existingID] != history
            }
        ) {
            return null
        }
        val command = next.host.commands[logicalID] ?: return null
        val history = next.host.effectHistories[logicalID] ?: return null
        if (
            command.ref.logicalID != logicalID ||
            command.ref.operation !in setOf(
                AndroidHostCommandOperation.StartTunnel,
                AndroidHostCommandOperation.StopTunnel,
            ) ||
            history.any { effect ->
                effect.commandRef != command.ref ||
                    effect.state != AndroidHostCommandEffectState.Ready ||
                    effect.attempt != 0L ||
                    effect.leaseOwner != null ||
                    effect.leaseUntilUnixMs != null ||
                    effect.lastProof != null
            }
        ) {
            return null
        }
        return AndroidPlatformStateAppendAdmission(logicalID)
    }
}

internal object AndroidPlatformStateAuthorityPolicy {
    /**
     * Constructs the first SQLite authority from a complete bootstrap envelope.
     *
     * A bootstrap cannot claim an active or pending native owner. Callers restoring an existing
     * SQLite generation must use the normal row decoder instead of fabricating bootstrap evidence.
     */
    fun fromBootstrapEnvelope(envelope: AndroidPlatformStateEnvelope): AndroidPlatformStateAuthority {
        if (envelope.hostCommands.isNotEmpty()) {
            fail("bootstrap envelope contains Host history without effect and ownership history")
        }
        if (envelope.permissionRequests.isNotEmpty()) {
            fail("bootstrap envelope contains a process-bound VPN permission continuation")
        }
        val session = envelope.tunnelSession
        val artifactLifecycle = when (session?.phase) {
            null -> AndroidTunnelArtifactLifecycle.empty()
            AndroidTunnelSessionPhase.Stopped -> AndroidTunnelArtifactLifecycle.restoreStopped(session.cursor())
            AndroidTunnelSessionPhase.PendingPermission,
            AndroidTunnelSessionPhase.Active,
            -> fail("bootstrap session must be fenced stopped before installing SQLite authority")
        }
        val host = AndroidHostDurableAggregate(
            version = envelope.hostStateVersion,
            commands = emptyMap(),
            effectHistories = emptyMap(),
            lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(null, null),
            artifactLifecycle = artifactLifecycle,
            tunnelPhase = session?.phase,
            dedupeFloorUnixMs = envelope.dedupeFloorUnixMs,
            effectHistoryFloorUnixMs = 0,
        )
        return AndroidPlatformStateAuthority(
            host = host,
            tunnelSession = session,
            corruptTunnelSnapshot = envelope.corruptTunnelSnapshot,
            preferences = envelope.preferences,
            permissionRequests = emptyList(),
            dedupeFloorUnixMs = envelope.dedupeFloorUnixMs,
        )
    }

    fun validate(authority: AndroidPlatformStateAuthority) {
        AndroidHostDurableAggregatePolicy.validate(authority.host)
        if (authority.dedupeFloorUnixMs < 0) fail("platform dedupe floor is negative")
        if (authority.dedupeFloorUnixMs != authority.host.dedupeFloorUnixMs) {
            fail("platform command history floor differs from its Host aggregate")
        }
        validatePreferences(authority.preferences)
        validateSessionProjection(authority)
        validatePermissions(authority)
        if (
            authority.corruptTunnelSnapshot != null &&
            authority.tunnelSession?.phase != null &&
            authority.tunnelSession.phase != AndroidTunnelSessionPhase.Stopped
        ) {
            fail("corrupt tunnel evidence coexists with a live tunnel projection")
        }
    }

    fun validateArtifactWrites(
        authority: AndroidPlatformStateAuthority,
        writes: List<AndroidPlatformArtifactContentWrite>,
    ) {
        val identities = writes.map(AndroidPlatformArtifactContentWrite::identity)
        if (
            identities.distinct().size != identities.size ||
            identities.groupBy(AndroidTunnelArtifactContentIdentity::sha256)
                .values.any { sameHash -> sameHash.distinct().size != 1 }
        ) {
            fail("platform authority contains duplicate or conflicting artifact writes")
        }
        val referenced = AndroidTunnelArtifactLifecycle.references(
            authority.host.artifactLifecycle,
        ).contents
        if (identities.any { it !in referenced }) {
            fail("artifact write is not pinned by the candidate lifecycle")
        }
    }

    private fun validatePreferences(preferences: AndroidPlatformPreferences?) {
        preferences ?: return
        if (
            preferences.languageTag.isBlank() ||
            preferences.languageTag != preferences.languageTag.trim() ||
            preferences.languageTag.length > 64 ||
            preferences.generation <= 0
        ) {
            fail("platform preferences are invalid")
        }
    }

    private fun validateSessionProjection(authority: AndroidPlatformStateAuthority) {
        val session = authority.tunnelSession
        val lifecycle = authority.host.artifactLifecycle
        val preparedNativeRetry = preparedNativeRetryEffect(authority)
        val nativeRuntimeOwnerAbsent = nativeRuntimeOwnerAbsent(authority)
        if (authority.host.tunnelPhase != session?.phase) {
            fail("Host tunnel phase differs from the platform session")
        }
        val pendingPreparedStart =
            session?.phase == AndroidTunnelSessionPhase.PendingPermission &&
                lifecycle.phase == AndroidTunnelArtifactLifecyclePhase.Prepared &&
                lifecycle.operation == AndroidTunnelArtifactLifecycleOperation.Start &&
                lifecycle.prepared?.operation == AndroidTunnelArtifactLifecycleOperation.Start
        if (
            !pendingPreparedStart &&
            preparedNativeRetry == null &&
            lifecycle.durableCursor != session?.cursor()
        ) {
            fail("artifact lifecycle cursor differs from the platform session")
        }
        if (
            preparedNativeRetry != null &&
            preparedNativeRetry.desiredSession != session?.cursor()
        ) {
            fail("prepared native retry session differs from its desired cursor")
        }
        if (session == null) {
            if (lifecycle.phase != AndroidTunnelArtifactLifecyclePhase.Empty) {
                fail("absent platform session has non-empty artifact lifecycle")
            }
            return
        }

        validateSessionIdentity(session)
        if (session.phase == AndroidTunnelSessionPhase.Stopped) {
            if (
                session.config != null ||
                session.configHash != null ||
                session.configCoreStateVersion != null ||
                session.profileID != null ||
                session.smartRouting != null ||
                session.clashPort != null ||
                lifecycle.phase !in setOf(
                    AndroidTunnelArtifactLifecyclePhase.Stopped,
                    AndroidTunnelArtifactLifecyclePhase.Stopping,
                    AndroidTunnelArtifactLifecyclePhase.Failed,
                    // Core preparation is durable before a new session cursor is dispatched.
                    AndroidTunnelArtifactLifecyclePhase.Prepared,
                )
            ) {
                fail("stopped platform session retains live configuration state")
            }
            if (
                lifecycle.phase == AndroidTunnelArtifactLifecyclePhase.Prepared &&
                lifecycle.prepared == null
            ) {
                fail("prepared artifact lifecycle omitted its exact descriptor")
            }
            if (
                lifecycle.phase == AndroidTunnelArtifactLifecyclePhase.Failed &&
                lifecycle.operation != AndroidTunnelArtifactLifecycleOperation.Stop
            ) {
                fail("stopped platform session has a non-cleanup failed lifecycle")
            }
            validateStoppedRuntime(session.runtimeApply)
            if (lifecycle.phase == AndroidTunnelArtifactLifecyclePhase.Failed) {
                validateFailedCleanupRuntime(authority, session.runtimeApply)
            }
            return
        }

        val config = session.config ?: fail("live platform session has no desired config bytes")
        val hash = session.configHash ?: fail("live platform session has no desired config identity")
        val source = session.configCoreStateVersion
            ?: fail("live platform session has no desired config provenance")
        val smartRouting = session.smartRouting
            ?: fail("live platform session has no desired smart-routing provenance")
        if (session.profileID.isNullOrBlank() || session.clashPort !in 0..65535) {
            fail("live platform session metadata is incomplete")
        }
        val bytes = config.toByteArray(StandardCharsets.UTF_8)
        val desired = (if (pendingPreparedStart || preparedNativeRetry != null) {
            requireNotNull(lifecycle.prepared).artifact
        } else {
            lifecycle.desired?.artifact ?: lifecycle.applied?.artifact
        }) ?: fail("live platform session has no artifact owner")
        if (
            bytes.isEmpty() ||
            bytes.size.toLong() != desired.sizeBytes ||
            sha256(bytes) != hash ||
            desired.sha256 != hash ||
            desired.sourceStateVersion != source ||
            desired.smartRouting != smartRouting
        ) {
            fail("platform session config does not match the exact artifact descriptor")
        }
        validateLiveRuntime(
            session,
            lifecycle,
            source,
            preparedNativeRetry = preparedNativeRetry != null,
            nativeRuntimeOwnerAbsent = nativeRuntimeOwnerAbsent,
        )
    }

    /**
     * Separates historical rollback metadata from a physically present native owner.
     *
     * A RuntimeLost retry keeps the old descriptor in the artifact lifecycle, but its process
     * resources are gone. A failed cold Reload passes that fact to its Rollback successor through
     * the terminal owner observation until rollback either restores an owner or records newer
     * terminal evidence.
     */
    private fun nativeRuntimeOwnerAbsent(authority: AndroidPlatformStateAuthority): Boolean {
        val effects = authority.host.lifecycleOwnership.executionOwner?.effects.orEmpty()
        val open = effects.singleOrNull { !it.state.terminal }
        if (
            open != null &&
            open.commandRef.operation in setOf(
                AndroidHostCommandOperation.RestoreNativeRuntime,
                AndroidHostCommandOperation.ReconcileCoreRuntimeSnapshot,
            ) &&
            open.kind == AndroidHostCommandEffectKind.StartNativeTunnel &&
            open.state in setOf(
                AndroidHostCommandEffectState.Ready,
                AndroidHostCommandEffectState.Claimed,
                AndroidHostCommandEffectState.Unknown,
            )
        ) {
            return true
        }
        if (open?.lastProof?.outcome == AndroidHostCommandEffectProofOutcome.RuntimeLost) {
            return true
        }
        return effects.asReversed().firstOrNull { effect ->
            effect.state == AndroidHostCommandEffectState.FailedTerminal &&
                effect.kind in setOf(
                    AndroidHostCommandEffectKind.ReloadNativeTunnel,
                    AndroidHostCommandEffectKind.RollbackNativeTunnel,
                )
        }?.lastProof?.nativeOwnerObservation ==
            AndroidHostCommandNativeOwnerObservation.RuntimeRecoveryOwnerAbsent
    }

    private fun preparedNativeRetryEffect(
        authority: AndroidPlatformStateAuthority,
    ): AndroidHostCommandEffect? {
        val lifecycle = authority.host.artifactLifecycle
        if (lifecycle.phase != AndroidTunnelArtifactLifecyclePhase.Prepared) return null
        val retries = authority.host.effectHistories.values.flatten().filter { effect ->
            effect.state == AndroidHostCommandEffectState.Ready &&
                effect.kind in setOf(
                    AndroidHostCommandEffectKind.StartNativeTunnel,
                    AndroidHostCommandEffectKind.ReloadNativeTunnel,
                ) &&
                effect.lastProof?.outcome == AndroidHostCommandEffectProofOutcome.NotApplied
        }
        if (retries.size > 1) fail("platform authority contains multiple prepared native retries")
        val retry = retries.singleOrNull() ?: return null
        if (
            retry.desiredArtifact != lifecycle.prepared?.artifact ||
            retry.desiredSession == null
        ) {
            fail("prepared native retry differs from its lifecycle artifact")
        }
        return retry
    }

    private fun validateStoppedRuntime(runtime: AndroidRuntimeApplyOutcome) {
        when (runtime.state) {
            AndroidRuntimeApplyState.NotRequired -> if (
                runtime != AndroidRuntimeApplyOutcome.notRequired(runtime.targetCoreStateVersion)
            ) {
                fail("stopped platform session has non-canonical runtime state")
            }
            AndroidRuntimeApplyState.Failed -> validateFailedRuntime(
                runtime = runtime,
                target = runtime.targetCoreStateVersion
                    ?: fail("stopped failed runtime omitted its target provenance"),
                applied = runtime.appliedCoreStateVersion,
                requireRecovery = null,
            )
            AndroidRuntimeApplyState.Pending,
            AndroidRuntimeApplyState.Applied,
            -> fail("stopped platform session retains a live runtime state")
        }
    }

    private fun validateFailedCleanupRuntime(
        authority: AndroidPlatformStateAuthority,
        runtime: AndroidRuntimeApplyOutcome,
    ) {
        val lifecycle = authority.host.artifactLifecycle
        val executionOwner = authority.host.lifecycleOwnership.executionOwner
            ?: fail("failed cleanup runtime has no durable Stop execution owner")
        if (executionOwner.command.ref.operation != AndroidHostCommandOperation.StopTunnel) {
            fail("failed cleanup runtime is owned by a non-Stop command")
        }
        val failedCleanup = executionOwner.effects.singleOrNull { effect ->
            effect.state == AndroidHostCommandEffectState.FailedTerminal &&
                effect.kind in setOf(
                    AndroidHostCommandEffectKind.StopNativeTunnel,
                    AndroidHostCommandEffectKind.CleanupSupersededTunnel,
                )
        } ?: fail("failed cleanup runtime has no single exact terminal cleanup effect")
        val cleanupCursor = failedCleanup.cleanupTarget
            ?: fail("failed cleanup effect omitted its exact owner cursor")
        val cleanupArtifact = failedCleanup.appliedArtifact
            ?: fail("failed cleanup effect omitted its exact owner artifact")
        val retainedOwner = AndroidTunnelArtifactOwner(cleanupCursor, cleanupArtifact)
        val proof = failedCleanup.lastProof
        if (
            proof?.nativeOwnerObservation !=
            AndroidHostCommandNativeOwnerObservation.CleanupOwnerRetained ||
            retainedOwner !in lifecycle.cleanupOwners ||
            lifecycle.failureReason != failedCleanup.detail ||
            runtime != AndroidRuntimeApplyOutcome.failed(
                targetCoreStateVersion = cleanupArtifact.sourceStateVersion,
                appliedCoreStateVersion = cleanupArtifact.sourceStateVersion,
                error = requireNotNull(failedCleanup.detail),
                recoveryRequired = true,
            )
        ) {
            fail("failed cleanup runtime differs from its exact retained owner proof")
        }
    }

    private fun validateLiveRuntime(
        session: AndroidTunnelSession,
        lifecycle: AndroidTunnelArtifactLifecycleState,
        source: AndroidCoreStateVersion,
        preparedNativeRetry: Boolean,
        nativeRuntimeOwnerAbsent: Boolean,
    ) {
        if (session.phase == AndroidTunnelSessionPhase.PendingPermission) {
            if (session.runtimeApply != AndroidRuntimeApplyOutcome.pending(source)) {
                fail("pending permission session has non-canonical runtime state")
            }
            return
        }
        val appliedSource = lifecycle.applied?.artifact?.sourceStateVersion
        when (lifecycle.phase) {
            AndroidTunnelArtifactLifecyclePhase.Stable -> if (
                session.runtimeApply != AndroidRuntimeApplyOutcome.applied(source)
            ) {
                fail("stable platform session lacks its exact native apply proof")
            }
            AndroidTunnelArtifactLifecyclePhase.Prepared -> {
                val expected = if (preparedNativeRetry) {
                    AndroidRuntimeApplyOutcome.pending(source, appliedSource)
                } else {
                    AndroidRuntimeApplyOutcome.applied(source)
                }
                if (session.runtimeApply != expected) {
                    fail("prepared platform session has a stale runtime target")
                }
            }
            AndroidTunnelArtifactLifecyclePhase.Recovering -> if (
                !nativeRuntimeOwnerAbsent ||
                session.runtimeApply != AndroidRuntimeApplyOutcome.pending(source)
            ) {
                fail("runtime-loss recovery retained a stale native applied owner")
            }
            AndroidTunnelArtifactLifecyclePhase.Applying -> if (
                session.runtimeApply != AndroidRuntimeApplyOutcome.pending(
                    source,
                    appliedSource.takeUnless { nativeRuntimeOwnerAbsent },
                )
            ) {
                fail("applying platform session has a stale runtime target")
            }
            AndroidTunnelArtifactLifecyclePhase.Unknown -> validateFailedRuntime(
                runtime = session.runtimeApply,
                target = source,
                applied = appliedSource.takeUnless { nativeRuntimeOwnerAbsent },
                requireRecovery = true,
            )
            AndroidTunnelArtifactLifecyclePhase.Failed -> validateFailedRuntime(
                runtime = session.runtimeApply,
                target = source,
                applied = appliedSource.takeUnless { nativeRuntimeOwnerAbsent },
                requireRecovery = null,
            )
            AndroidTunnelArtifactLifecyclePhase.Empty,
            AndroidTunnelArtifactLifecyclePhase.Stopped,
            AndroidTunnelArtifactLifecyclePhase.Stopping,
            -> fail("live platform session has a non-live artifact lifecycle")
        }
    }

    private fun validateFailedRuntime(
        runtime: AndroidRuntimeApplyOutcome,
        target: AndroidCoreStateVersion,
        applied: AndroidCoreStateVersion?,
        requireRecovery: Boolean?,
    ) {
        if (
            runtime.state != AndroidRuntimeApplyState.Failed ||
            runtime.targetCoreStateVersion != target ||
            runtime.appliedCoreStateVersion != applied ||
            runtime.error.isBlank() ||
            runtime.error != AndroidRuntimeApplyOutcome.sanitizeError(runtime.error) ||
            (requireRecovery != null && runtime.recoveryRequired != requireRecovery)
        ) {
            fail("failed platform runtime does not match its exact artifact evidence")
        }
    }

    private fun validateSessionIdentity(session: AndroidTunnelSession) {
        if (
            !SESSION_TOKEN_PATTERN.matches(session.ref.token) ||
            session.ref.token == ZERO_TOKEN ||
            session.ref.generation <= 0 ||
            session.revision <= 0 ||
            session.updatedAt <= 0
        ) {
            fail("platform session identity is invalid")
        }
    }

    private fun validatePermissions(authority: AndroidPlatformStateAuthority) {
        val requests = authority.permissionRequests
        val lifecycle = authority.host.artifactLifecycle
        if (
            requests.size > 1 ||
            requests.map { it.requestCode }.distinct().size != requests.size ||
            requests.map { it.ref }.distinct().size != requests.size
        ) {
            fail("platform permission correlations are duplicated")
        }
        val session = authority.tunnelSession
        if (session?.phase != AndroidTunnelSessionPhase.PendingPermission) {
            if (requests.isNotEmpty()) fail("permission correlation has no pending session")
            return
        }
        val request = requests.singleOrNull()
            ?: fail("pending session does not own one permission correlation")
        if (
            !AndroidHostVpnPermissionPolicy.manages(request.requestCode) ||
            request.ref != session.ref ||
            request.requestedAt <= 0
        ) {
            fail("pending permission correlation does not bind the exact session")
        }
        val cursor = session.cursor()
        val waiting = authority.host.commands.values.filter { command ->
            command.ref.operation == AndroidHostCommandOperation.StartTunnel &&
                command.phase == AndroidHostCommandPhase.WaitingExternal &&
                command.state == AndroidHostCommandState.Running &&
                command.targetSession == cursor
        }
        val command = waiting.singleOrNull()
            ?: fail("pending permission has no exact durable Start owner")
        val permissionEffect = authority.host.effectHistories[command.ref.logicalID]
            .orEmpty()
            .filter { effect ->
                effect.kind == AndroidHostCommandEffectKind.RequestVpnPermission &&
                    !effect.state.terminal
            }
            .singleOrNull()
            ?: fail("pending permission has no exact non-terminal framework effect")
        if (
            permissionEffect.commandRef != command.ref ||
            permissionEffect.desiredSession != cursor ||
            permissionEffect.desiredArtifact != when (lifecycle.phase) {
                AndroidTunnelArtifactLifecyclePhase.Prepared -> lifecycle.prepared?.artifact
                else -> lifecycle.desired?.artifact
            } ||
            request.requestedAt < permissionEffect.createdUnixMs ||
            request.requestedAt > command.ref.expiresUnixMs ||
            (request.resultGranted != null &&
                permissionEffect.state == AndroidHostCommandEffectState.Ready)
        ) {
            fail("pending permission correlation, Start owner, and framework effect disagree")
        }
    }

    private fun AndroidTunnelSession.cursor() = AndroidTunnelSessionCursor(
        ref = ref,
        revision = revision,
        updatedUnixMs = updatedAt,
    )

    internal fun sha256(bytes: ByteArray): String = MessageDigest.getInstance("SHA-256")
        .digest(bytes)
        .toLowercaseHex()

    private fun fail(message: String): Nothing = throw AndroidPlatformStateAuthorityException(message)

    private val SESSION_TOKEN_PATTERN = Regex("[0-9a-f]{64}")
    private const val ZERO_TOKEN =
        "0000000000000000000000000000000000000000000000000000000000000000"
}
