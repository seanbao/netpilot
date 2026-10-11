package app.netpilot.android

import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.ExecuteRequest
import app.netpilot.contract.v1.HostStateVersion
import app.netpilot.contract.v1.ListProfilesRequest
import app.netpilot.contract.v1.MutationRef
import app.netpilot.contract.v1.MutationState
import app.netpilot.contract.v1.Operation
import app.netpilot.contract.v1.ProfileSummary
import app.netpilot.contract.v1.RequestEnvelope
import app.netpilot.contract.v1.SchemaMetadata
import app.netpilot.contract.v1.StartTunnelRequest
import app.netpilot.contract.v1.TunnelLifecycleState
import app.netpilot.contract.v1.TunnelSessionCursor
import app.netpilot.contract.v1.TunnelSessionExpectation
import app.netpilot.contract.v1.TunnelSessionRef
import java.security.SecureRandom

/** User-visible state of the Android Quick Settings tile. */
internal enum class AndroidQuickSettingsTilePhase {
    Off,
    On,
    Starting,
    Stopping,
    NeedsAttention,
}

/**
 * Projects the tile from the same durable lifecycle model used by OP214/OP219.
 *
 * A newly reserved Start has not allocated a tunnel session yet, so its open Host command must be
 * considered before the lifecycle projection. A reserved Stop deliberately wins over its current
 * Start owner and is therefore shown as stopping.
 */
internal object AndroidQuickSettingsTileStateProjector {
    fun project(authority: AndroidPlatformStateAuthority): AndroidQuickSettingsTilePhase {
        val openLifecycleOperations = authority.host.commands.values.asSequence()
            .filterNot { command -> command.state.terminal }
            .map { command -> command.ref.operation }
            .filter { operation -> operation in LIFECYCLE_OPERATIONS }
            .toSet()
        val lifecycle = authority.controlStateSnapshot().tunnelLifecycleState()
        return project(lifecycle, openLifecycleOperations)
    }

    internal fun project(
        lifecycle: TunnelLifecycleState,
        openLifecycleOperations: Set<AndroidHostCommandOperation> = emptySet(),
    ): AndroidQuickSettingsTilePhase = when {
        AndroidHostCommandOperation.StopTunnel in openLifecycleOperations ->
            AndroidQuickSettingsTilePhase.Stopping
        AndroidHostCommandOperation.StartTunnel in openLifecycleOperations ->
            AndroidQuickSettingsTilePhase.Starting
        AndroidHostCommandOperation.RecoverTunnelSession in openLifecycleOperations ->
            AndroidQuickSettingsTilePhase.NeedsAttention
        lifecycle == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING ->
            AndroidQuickSettingsTilePhase.On
        lifecycle == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED ->
            AndroidQuickSettingsTilePhase.Off
        lifecycle == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STARTING ||
            lifecycle == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_AWAITING_AUTHORIZATION ->
            AndroidQuickSettingsTilePhase.Starting
        lifecycle == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPING ->
            AndroidQuickSettingsTilePhase.Stopping
        else -> AndroidQuickSettingsTilePhase.NeedsAttention
    }

    private val LIFECYCLE_OPERATIONS = setOf(
        AndroidHostCommandOperation.StartTunnel,
        AndroidHostCommandOperation.StopTunnel,
        AndroidHostCommandOperation.RecoverTunnelSession,
    )
}

/** Deduplicates non-authoritative refresh hints by user-visible phase. */
internal class AndroidQuickSettingsTilePhaseChangeNotifier(
    private val requestRefresh: () -> Boolean,
) {
    private var publishedPhase: AndroidQuickSettingsTilePhase? = null

    @Synchronized
    fun observe(phase: AndroidQuickSettingsTilePhase) {
        if (publishedPhase == phase) return
        if (requestRefresh()) publishedPhase = phase
    }
}

/** Minimal, immutable authority capability used by a Quick Settings action. */
internal data class AndroidQuickSettingsTileActionSnapshot(
    val phase: AndroidQuickSettingsTilePhase,
    val stopTarget: AndroidVpnNotificationStopTarget? = null,
    val startBaseline: AndroidQuickSettingsTileStartBaseline? = null,
) {
    init {
        require((phase == AndroidQuickSettingsTilePhase.On) == (stopTarget != null)) {
            "Quick Settings On state must carry exactly one current Stop target"
        }
        require((phase == AndroidQuickSettingsTilePhase.Off) == (startBaseline != null)) {
            "Quick Settings Off state must carry exactly one current Start baseline"
        }
    }

    companion object {
        fun from(
            authority: AndroidPlatformStateAuthority,
            confirmsOwner: (AndroidTunnelSessionRef) -> Boolean = AndroidVpnProcessController::confirmsNativeRuntimeOwner,
        ): AndroidQuickSettingsTileActionSnapshot {
            val phase = AndroidQuickSettingsTileStateProjector.project(authority)
            if (phase == AndroidQuickSettingsTilePhase.On &&
                authority.tunnelSession?.ref?.let(confirmsOwner) != true
            ) {
                return AndroidQuickSettingsTileActionSnapshot(AndroidQuickSettingsTilePhase.NeedsAttention)
            }
            return AndroidQuickSettingsTileActionSnapshot(
                phase = phase,
                stopTarget = if (phase == AndroidQuickSettingsTilePhase.On) {
                    checkNotNull(AndroidVpnNotificationStopTarget.active(authority)) {
                        "running Quick Settings state omitted its exact Stop target"
                    }
                } else {
                    null
                },
                startBaseline = if (phase == AndroidQuickSettingsTilePhase.Off) {
                    val session = authority.tunnelSession
                    check(session == null || session.phase == AndroidTunnelSessionPhase.Stopped) {
                        "stopped Quick Settings state has a non-stopped tunnel owner"
                    }
                    AndroidQuickSettingsTileStartBaseline(
                        hostStateVersion = authority.hostStateVersion,
                        expectedTunnel = session?.let { stopped ->
                            AndroidTunnelSessionCursor(
                                ref = stopped.ref,
                                revision = stopped.revision,
                                updatedUnixMs = stopped.updatedAt,
                            )
                        },
                        smartRouting = checkNotNull(authority.preferences).smartRouting,
                        dedupeFloorUnixMs = authority.dedupeFloorUnixMs,
                    )
                } else {
                    null
                },
            )
        }
    }
}

internal data class AndroidQuickSettingsTileStartBaseline(
    val hostStateVersion: AndroidHostStateVersion,
    /** Null means an exact absent-session expectation; non-null is the stopped successor cursor. */
    val expectedTunnel: AndroidTunnelSessionCursor?,
    val smartRouting: Boolean,
    val dedupeFloorUnixMs: Long,
) {
    init {
        require(dedupeFloorUnixMs > 0) { "Quick Settings dedupe floor must be positive" }
    }

    fun hasSameStoppedOwner(other: AndroidQuickSettingsTileStartBaseline): Boolean =
        hostStateVersion.lineage == other.hostStateVersion.lineage &&
            expectedTunnel == other.expectedTunnel
}

internal fun interface AndroidQuickSettingsTileActionSnapshotSource {
    fun snapshot(): AndroidQuickSettingsTileActionSnapshot
}

internal enum class AndroidQuickSettingsTileStartReadiness {
    Ready,
    VpnPermissionRequired,
    NotificationPermissionRequired,
}

internal fun interface AndroidQuickSettingsTileStartReadinessSource {
    fun readiness(): AndroidQuickSettingsTileStartReadiness
}

/** Core owns which saved Profile is active; the tile never persists a second start recipe. */
internal fun interface AndroidQuickSettingsActiveProfileSource {
    fun activeProfileID(): String?
}

internal data class AndroidSavedCoreProfile(
    val id: String,
    val contentSHA256: String,
    val stateVersion: AndroidCoreStateVersion,
)

internal class AndroidQuickSettingsCoreActiveProfileSource(
    private val core: AndroidControlV1CoreRuntimeOperations,
    private val clock: () -> Long = System::currentTimeMillis,
) : AndroidQuickSettingsActiveProfileSource {
    override fun activeProfileID(): String? = activeProfile()?.id

    fun activeProfile(): AndroidSavedCoreProfile? = readActiveProfile()?.let { (summary, version) ->
        AndroidSavedCoreProfile(summary.id, summary.contentSha256, version)
    }

    fun activeProfileSummary(): ProfileSummary? = readActiveProfile()?.first

    private fun readActiveProfile(): Pair<ProfileSummary, AndroidCoreStateVersion>? {
        val nowUnixMs = checkedNow()
        val execute = ExecuteRequest.newBuilder()
            .setListProfiles(ListProfilesRequest.newBuilder().setPageSize(MAX_PROFILES))
            .build()
        val request = RequestEnvelope.newBuilder()
            .setProtocolVersion(PROTOCOL_VERSION)
            .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
            .setRequestId("quick-tile-profiles-$nowUnixMs")
            .setDeadlineUnixMs(Math.addExact(nowUnixMs, REQUEST_TIMEOUT_MS))
            .setExecute(execute)
            .build()
        val response = core.execute(request).listProfiles
        if (!response.hasStateVersion() || response.nextPageToken.isNotEmpty()) {
            throw AndroidControlV1ProviderDataException(
                "list_profiles",
                "Quick Settings requires one exact bounded Core profile catalog",
            )
        }
        val version = AndroidCoreStateVersion.fromProto(
            response.stateVersion,
            "list_profiles.state_version",
        )
        val activeID = response.activeProfileId
        if (activeID.isEmpty()) {
            if (response.profilesList.any { profile -> profile.active }) {
                throw AndroidControlV1ProviderDataException(
                    "list_profiles.active_profile_id",
                    "Core profile catalog has an active summary without an active identity",
                )
            }
            return null
        }
        val matching = response.profilesList.filter { profile -> profile.id == activeID }
        if (
            matching.size != 1 ||
            !matching.single().active ||
            response.profilesList.count { profile -> profile.active } != 1
        ) {
            throw AndroidControlV1ProviderDataException(
                "list_profiles.active_profile_id",
                "Core profile catalog active identity is not exact",
            )
        }
        return matching.single() to version
    }

    private fun checkedNow(): Long = clock().also { now ->
        require(now > 0) { "Quick Settings profile clock must be positive" }
    }

    private companion object {
        const val PROTOCOL_VERSION = 1
        const val MAX_PROFILES = 256
        const val REQUEST_TIMEOUT_MS = 5_000L
    }
}

internal sealed interface AndroidQuickSettingsTileStartResult {
    data class Accepted(
        val logicalID: String,
        val committed: Boolean,
    ) : AndroidQuickSettingsTileStartResult

    data object NoActiveProfile : AndroidQuickSettingsTileStartResult

    data class NotStartable(
        val phase: AndroidQuickSettingsTilePhase,
    ) : AndroidQuickSettingsTileStartResult

    data class Failed(
        val detail: String,
        val failure: Throwable,
    ) : AndroidQuickSettingsTileStartResult
}

/**
 * Admits a tile-originated Start through the existing durable Host mutation boundary.
 *
 * The Core active Profile is resolved first, then every retry re-reads the exact Host version and
 * stopped-session cursor. A durable wake failure replays the same mutation identity; it never
 * mints a second Start after the first command may have committed.
 */
internal class AndroidQuickSettingsTileStartCoordinator(
    private val snapshots: AndroidQuickSettingsTileActionSnapshotSource,
    private val activeProfile: AndroidQuickSettingsActiveProfileSource,
    private val mutations: AndroidControlV1PlatformHostMutationOperations,
    private val clock: () -> Long = System::currentTimeMillis,
    private val nonceFactory: () -> String = AndroidQuickSettingsTileNonce::next,
    private val retryWait: () -> Unit = { Thread.sleep(RETRY_DELAY_MS) },
) {
    fun start(
        presented: AndroidQuickSettingsTileStartBaseline,
        profileIsCurrent: () -> Boolean = { true },
    ): AndroidQuickSettingsTileStartResult {
        val profileID = try {
            activeProfile.activeProfileID()
        } catch (failure: Throwable) {
            return failed("active Core Profile could not be resolved", failure)
        } ?: return AndroidQuickSettingsTileStartResult.NoActiveProfile

        repeat(MAX_ADMISSION_ATTEMPTS) { attempt ->
            val snapshot = try {
                snapshots.snapshot()
            } catch (failure: Throwable) {
                return failed("durable Host Authority could not be read", failure)
            }
            val baseline = snapshot.startBaseline
                ?: return AndroidQuickSettingsTileStartResult.NotStartable(snapshot.phase)
            if (!baseline.hasSameStoppedOwner(presented)) {
                return AndroidQuickSettingsTileStartResult.NotStartable(snapshot.phase)
            }
            val envelope = try {
                if (!profileIsCurrent()) return AndroidQuickSettingsTileStartResult.NotStartable(snapshot.phase)
                request(profileID, baseline)
            } catch (failure: Throwable) {
                return failed("Quick Settings Start request could not be constructed", failure)
            }
            try {
                return accepted(envelope, mutations.execute(envelope))
            } catch (failure: AndroidControlV1OperationException) {
                if (failure.isDurableWakeFailure()) {
                    return replayDurableWake(envelope)
                }
                if (!failure.isRefreshableAdmissionRace() || attempt + 1 >= MAX_ADMISSION_ATTEMPTS) {
                    return failed("Quick Settings Start admission failed", failure)
                }
            } catch (failure: Throwable) {
                return failed("Quick Settings Start staging failed", failure)
            }
            try {
                retryWait()
            } catch (failure: Throwable) {
                return failed("Quick Settings Start retry wait failed", failure)
            }
        }
        error("Quick Settings Start admission loop escaped its fixed bound")
    }

    /** Framework re-entry owns one exact reviewed stopped snapshot; it must not rebase a Start. */
    fun startFromFramework(
        baseline: AndroidQuickSettingsTileStartBaseline,
        profileID: String,
        smartRouting: Boolean,
        expectedRoutingPolicySHA256: String,
        isCurrent: () -> Boolean,
    ): AndroidQuickSettingsTileStartResult {
        val snapshot = snapshots.snapshot()
        if (snapshot.startBaseline != baseline || !isCurrent()) {
            return AndroidQuickSettingsTileStartResult.NotStartable(snapshot.phase)
        }
        val envelope = request(profileID, baseline, smartRouting, expectedRoutingPolicySHA256)
        return try {
            accepted(envelope, mutations.execute(envelope))
        } catch (failure: AndroidControlV1OperationException) {
            if (failure.isDurableWakeFailure()) {
                // The original command may be committed. A replay must not manufacture a new
                // identity, and a newer framework decision can still own subsequent recovery.
                if (isCurrent()) replayDurableWake(envelope)
                else AndroidQuickSettingsTileStartResult.Accepted(envelope.mutationRef.logicalId, false)
            } else {
                failed("system VPN Start admission failed", failure)
            }
        }
    }

    private fun replayDurableWake(
        envelope: RequestEnvelope,
    ): AndroidQuickSettingsTileStartResult = try {
        accepted(envelope, mutations.execute(envelope))
    } catch (failure: AndroidControlV1OperationException) {
        if (failure.isDurableWakeFailure()) {
            AndroidQuickSettingsTileStartResult.Accepted(
                logicalID = envelope.mutationRef.logicalId,
                committed = false,
            )
        } else {
            failed("durable Quick Settings Start replay failed", failure)
        }
    } catch (failure: Throwable) {
        failed("durable Quick Settings Start replay failed", failure)
    }

    private fun accepted(
        envelope: RequestEnvelope,
        response: app.netpilot.contract.v1.ExecuteResponse,
    ): AndroidQuickSettingsTileStartResult = when (response.startTunnel.command.state) {
        MutationState.MUTATION_STATE_RESERVED,
        MutationState.MUTATION_STATE_RUNNING,
        -> AndroidQuickSettingsTileStartResult.Accepted(
            logicalID = envelope.mutationRef.logicalId,
            committed = false,
        )
        MutationState.MUTATION_STATE_COMMITTED -> AndroidQuickSettingsTileStartResult.Accepted(
            logicalID = envelope.mutationRef.logicalId,
            committed = true,
        )
        MutationState.MUTATION_STATE_UNSPECIFIED,
        MutationState.MUTATION_STATE_REJECTED_TERMINAL,
        MutationState.MUTATION_STATE_UNKNOWN,
        MutationState.MUTATION_STATE_OUTCOME_EVICTED,
        MutationState.MUTATION_STATE_EXPIRED,
        MutationState.MUTATION_STATE_NOT_FOUND,
        MutationState.UNRECOGNIZED,
        -> failed(
            "Quick Settings Start returned an invalid durable command state",
            IllegalStateException(
                "Quick Settings Start command state is ${response.startTunnel.command.state.name}",
            ),
        )
    }

    private fun request(
        profileID: String,
        baseline: AndroidQuickSettingsTileStartBaseline,
        smartRouting: Boolean = baseline.smartRouting,
        expectedRoutingPolicySHA256: String? = null,
    ): RequestEnvelope {
        val nowUnixMs = clock()
        require(nowUnixMs > baseline.dedupeFloorUnixMs) {
            "Quick Settings Start identity is not newer than the durable dedupe floor"
        }
        val expiresUnixMs = Math.addExact(nowUnixMs, COMMAND_TTL_MS)
        val nonce = nonceFactory()
        require(NONCE.matches(nonce)) { "Quick Settings Start nonce is invalid" }
        val expectedTunnel = TunnelSessionExpectation.newBuilder().also { expectation ->
            val cursor = baseline.expectedTunnel
            if (cursor == null) {
                expectation.setAbsent(true)
            } else {
                expectation.setSession(cursor.protoCursor())
            }
        }
        val execute = ExecuteRequest.newBuilder()
            .setStartTunnel(
                StartTunnelRequest.newBuilder()
                    .setExpectedHostStateVersion(baseline.hostStateVersion.protoVersion())
                    .setExpectedTunnel(expectedTunnel)
                    .setProfileId(profileID)
                    .setSmartRouting(smartRouting)
                    .apply { expectedRoutingPolicySHA256?.let(::setExpectedRoutingPolicySha256) },
            )
            .build()
        val canonical = AndroidControlV1HostCommandCanonicalizer.canonicalize(execute)
        val logicalID = "m1:$nowUnixMs:$expiresUnixMs:$nonce"
        return RequestEnvelope.newBuilder()
            .setRequestId("quick-tile-start-$nonce")
            .setExecute(execute)
            .setMutationRef(
                MutationRef.newBuilder()
                    .setLogicalId(logicalID)
                    .setOperation(Operation.OPERATION_START_TUNNEL)
                    .setPayloadFingerprint(canonical.fingerprint)
                    .setCreatedUnixMs(nowUnixMs)
                    .setExpiresUnixMs(expiresUnixMs),
            )
            .build()
    }

    private fun AndroidControlV1OperationException.isRefreshableAdmissionRace(): Boolean =
        (code == ErrorCode.ERROR_CODE_CONFLICT && retryable) ||
            (
                code == ErrorCode.ERROR_CODE_FAILED_PRECONDITION &&
                    violations.any { violation ->
                        violation.field.endsWith("expected_host_state_version") ||
                            violation.field.endsWith("expected_tunnel")
                    }
                )

    private fun AndroidControlV1OperationException.isDurableWakeFailure(): Boolean =
        code == ErrorCode.ERROR_CODE_UNAVAILABLE && retryable

    private fun AndroidHostStateVersion.protoVersion(): HostStateVersion =
        HostStateVersion.newBuilder().setLineage(lineage).setGeneration(generation).build()

    private fun AndroidTunnelSessionCursor.protoCursor(): TunnelSessionCursor =
        TunnelSessionCursor.newBuilder()
            .setRef(
                TunnelSessionRef.newBuilder()
                    .setOpaqueId(ref.token)
                    .setGeneration(ref.generation),
            )
            .setRevision(revision)
            .setUpdatedUnixMs(updatedUnixMs)
            .build()

    private fun failed(detail: String, failure: Throwable) =
        AndroidQuickSettingsTileStartResult.Failed(detail, failure)

    private companion object {
        const val MAX_ADMISSION_ATTEMPTS = 8
        const val RETRY_DELAY_MS = 10L
        const val COMMAND_TTL_MS = 300_000L
        val NONCE = Regex("[0-9a-f]{32}")
    }
}

internal fun interface AndroidQuickSettingsTileStopAction {
    fun stop(target: AndroidVpnNotificationStopTarget): AndroidVpnNotificationStopResult
}

internal enum class AndroidQuickSettingsTileOpenAppReason {
    VpnPermissionRequired,
    NotificationPermissionRequired,
    NoActiveProfile,
    NeedsAttention,
    ActionFailed,
}

internal enum class AndroidQuickSettingsTileDirection {
    Start,
    Stop,
}

internal sealed interface AndroidQuickSettingsTileToggleResult {
    data class Accepted(
        val direction: AndroidQuickSettingsTileDirection,
        val logicalID: String,
    ) : AndroidQuickSettingsTileToggleResult

    data class NoChange(
        val phase: AndroidQuickSettingsTilePhase,
    ) : AndroidQuickSettingsTileToggleResult

    data class OpenApp(
        val reason: AndroidQuickSettingsTileOpenAppReason,
        val failure: Throwable? = null,
    ) : AndroidQuickSettingsTileToggleResult
}

/** Revalidates the state and owner shown by the tile when the user tapped. */
internal class AndroidQuickSettingsTileToggleCoordinator(
    private val recoverAuthority: () -> Unit,
    private val snapshots: AndroidQuickSettingsTileActionSnapshotSource,
    private val readiness: AndroidQuickSettingsTileStartReadinessSource,
    private val startAction: (AndroidQuickSettingsTileStartBaseline) -> AndroidQuickSettingsTileStartResult,
    private val stopAction: AndroidQuickSettingsTileStopAction,
) {
    fun toggle(presented: AndroidQuickSettingsTileActionSnapshot): AndroidQuickSettingsTileToggleResult {
        try {
            recoverAuthority()
        } catch (failure: Throwable) {
            return openFailure(failure)
        }
        val snapshot = try {
            snapshots.snapshot()
        } catch (failure: Throwable) {
            return openFailure(failure)
        }
        if (snapshot.phase != presented.phase) {
            return AndroidQuickSettingsTileToggleResult.NoChange(snapshot.phase)
        }
        return when (snapshot.phase) {
            AndroidQuickSettingsTilePhase.On -> {
                val target = checkNotNull(snapshot.stopTarget)
                if (target == presented.stopTarget) stopTunnel(target)
                else AndroidQuickSettingsTileToggleResult.NoChange(snapshot.phase)
            }
            AndroidQuickSettingsTilePhase.Off -> {
                val baseline = checkNotNull(snapshot.startBaseline)
                if (baseline.hasSameStoppedOwner(checkNotNull(presented.startBaseline))) {
                    startTunnel(baseline)
                } else {
                    AndroidQuickSettingsTileToggleResult.NoChange(snapshot.phase)
                }
            }
            AndroidQuickSettingsTilePhase.Starting,
            AndroidQuickSettingsTilePhase.Stopping,
            -> AndroidQuickSettingsTileToggleResult.NoChange(snapshot.phase)
            AndroidQuickSettingsTilePhase.NeedsAttention -> AndroidQuickSettingsTileToggleResult.OpenApp(
                AndroidQuickSettingsTileOpenAppReason.NeedsAttention,
            )
        }
    }

    private fun startTunnel(
        baseline: AndroidQuickSettingsTileStartBaseline,
    ): AndroidQuickSettingsTileToggleResult = when (readiness.readiness()) {
        AndroidQuickSettingsTileStartReadiness.VpnPermissionRequired ->
            AndroidQuickSettingsTileToggleResult.OpenApp(
                AndroidQuickSettingsTileOpenAppReason.VpnPermissionRequired,
            )
        AndroidQuickSettingsTileStartReadiness.NotificationPermissionRequired ->
            AndroidQuickSettingsTileToggleResult.OpenApp(
                AndroidQuickSettingsTileOpenAppReason.NotificationPermissionRequired,
            )
        AndroidQuickSettingsTileStartReadiness.Ready -> when (val result = startAction(baseline)) {
            is AndroidQuickSettingsTileStartResult.Accepted ->
                AndroidQuickSettingsTileToggleResult.Accepted(
                    AndroidQuickSettingsTileDirection.Start,
                    result.logicalID,
                )
            AndroidQuickSettingsTileStartResult.NoActiveProfile ->
                AndroidQuickSettingsTileToggleResult.OpenApp(
                    AndroidQuickSettingsTileOpenAppReason.NoActiveProfile,
                )
            is AndroidQuickSettingsTileStartResult.NotStartable ->
                AndroidQuickSettingsTileToggleResult.NoChange(result.phase)
            is AndroidQuickSettingsTileStartResult.Failed -> openFailure(result.failure)
        }
    }

    private fun stopTunnel(
        target: AndroidVpnNotificationStopTarget,
    ): AndroidQuickSettingsTileToggleResult = when (val result = stopAction.stop(target)) {
        is AndroidVpnNotificationStopResult.Staged -> AndroidQuickSettingsTileToggleResult.Accepted(
            AndroidQuickSettingsTileDirection.Stop,
            result.logicalID,
        )
        is AndroidVpnNotificationStopResult.Committed -> AndroidQuickSettingsTileToggleResult.Accepted(
            AndroidQuickSettingsTileDirection.Stop,
            result.logicalID,
        )
        is AndroidVpnNotificationStopResult.DurableWakeDeferred ->
            AndroidQuickSettingsTileToggleResult.Accepted(
                AndroidQuickSettingsTileDirection.Stop,
                result.logicalID,
            )
        AndroidVpnNotificationStopResult.NoActiveTunnel,
        AndroidVpnNotificationStopResult.Superseded,
        AndroidVpnNotificationStopResult.Cancelled,
        -> currentNoChange()
        is AndroidVpnNotificationStopResult.Failed -> openFailure(result.failure)
    }

    private fun currentNoChange(): AndroidQuickSettingsTileToggleResult = try {
        AndroidQuickSettingsTileToggleResult.NoChange(snapshots.snapshot().phase)
    } catch (failure: Throwable) {
        openFailure(failure)
    }

    private fun openFailure(failure: Throwable) = AndroidQuickSettingsTileToggleResult.OpenApp(
        reason = AndroidQuickSettingsTileOpenAppReason.ActionFailed,
        failure = failure,
    )
}

private object AndroidQuickSettingsTileNonce {
    private val random = SecureRandom()

    fun next(): String = ByteArray(16)
        .also(random::nextBytes)
        .toLowercaseHex()
}
