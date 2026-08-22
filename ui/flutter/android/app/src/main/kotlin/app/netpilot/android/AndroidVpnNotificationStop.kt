package app.netpilot.android

import android.annotation.SuppressLint
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.SystemClock
import android.widget.Toast
import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.ExecuteRequest
import app.netpilot.contract.v1.HostStateVersion
import app.netpilot.contract.v1.MutationRef
import app.netpilot.contract.v1.MutationState
import app.netpilot.contract.v1.Operation
import app.netpilot.contract.v1.RequestEnvelope
import app.netpilot.contract.v1.StopTunnelRequest
import app.netpilot.contract.v1.TunnelSessionCursor
import app.netpilot.contract.v1.TunnelSessionRef
import app.netpilot.contract.v1.TunnelStopReason
import java.security.SecureRandom

/** Platform-neutral projection of the immutable notification Stop broadcast. */
internal data class AndroidVpnNotificationStopIntentShape(
    val action: String?,
    val componentPackage: String?,
    val componentClass: String?,
    val data: String?,
    val extras: Set<String>,
)

/** The notification carries one opaque target locator and no execution authority. */
internal object AndroidVpnNotificationStopIntentContract {
    const val ACTION = "app.netpilot.android.action.STOP_DURABLE_TUNNEL_FROM_NOTIFICATION"
    const val RECEIVER_PACKAGE = "app.netpilot.android"
    const val RECEIVER_CLASS = "app.netpilot.android.AndroidVpnNotificationStopReceiver"
    const val PENDING_INTENT_REQUEST_CODE = 1

    fun encode(target: AndroidVpnNotificationStopTarget): AndroidVpnNotificationStopIntentShape =
        AndroidVpnNotificationStopIntentShape(
            action = ACTION,
            componentPackage = RECEIVER_PACKAGE,
            componentClass = RECEIVER_CLASS,
            data = data(target),
            extras = emptySet(),
        )

    fun decode(shape: AndroidVpnNotificationStopIntentShape): AndroidVpnNotificationStopTarget? {
        if (
            shape.action != ACTION ||
            shape.componentPackage != RECEIVER_PACKAGE ||
            shape.componentClass != RECEIVER_CLASS ||
            shape.extras.isNotEmpty()
        ) {
            return null
        }
        val match = DATA.matchEntire(shape.data ?: return null) ?: return null
        return runCatching { AndroidVpnNotificationStopTarget(match.groupValues[1]) }.getOrNull()
    }

    fun data(target: AndroidVpnNotificationStopTarget): String =
        "netpilot://notification-stop/v1/${target.value}"

    private val DATA = Regex("netpilot://notification-stop/v1/(nst1:[0-9a-f]{64})")
}

/** Android adapter for the explicit, immutable notification Stop locator contract. */
internal object AndroidVpnNotificationStopIntentCodec {
    // Keep the platform parser at this Android boundary; do not depend on a transitive KTX runtime.
    @SuppressLint("UseKtx")
    fun create(
        context: Context,
        target: AndroidVpnNotificationStopTarget,
    ): Intent {
        check(context.packageName == AndroidVpnNotificationStopIntentContract.RECEIVER_PACKAGE) {
            "notification Stop receiver package is stale"
        }
        check(
            AndroidVpnNotificationStopReceiver::class.java.name ==
                AndroidVpnNotificationStopIntentContract.RECEIVER_CLASS,
        ) { "notification Stop receiver class is stale" }
        return Intent(context, AndroidVpnNotificationStopReceiver::class.java)
            .setAction(AndroidVpnNotificationStopIntentContract.ACTION)
            .setData(Uri.parse(AndroidVpnNotificationStopIntentContract.data(target)))
    }

    fun decode(intent: Intent?): AndroidVpnNotificationStopTarget? {
        val value = intent ?: return null
        val extras = runCatching { value.extras?.keySet().orEmpty() }.getOrElse { return null }
        return AndroidVpnNotificationStopIntentContract.decode(
            AndroidVpnNotificationStopIntentShape(
                action = value.action,
                componentPackage = value.component?.packageName,
                componentClass = value.component?.className,
                data = value.dataString,
                extras = extras,
            ),
        )
    }

    fun accepts(intent: Intent?): Boolean = decode(intent) != null
}

/** Exact Authority evidence needed to admit a notification-originated Stop. */
internal data class AndroidVpnNotificationStopAuthority(
    val hostStateVersion: AndroidHostStateVersion,
    val tunnel: AndroidTunnelSessionCursor?,
    val tunnelPhase: AndroidTunnelSessionPhase?,
    val corruptTunnelSnapshotPresent: Boolean,
    val dedupeFloorUnixMs: Long,
    /**
     * Older notification locators whose exact tunnel refs have a complete retained
     * RestoreNativeRuntime-only provenance chain to [tunnel].
     *
     * This is evidence, not a fallback selector. The Stop request is always fenced to the current
     * cursor above; a missing, compacted, ambiguous, or non-Restore edge therefore fails closed.
     */
    val restoreRebindTargets: Set<AndroidVpnNotificationStopTarget> = emptySet(),
)

internal fun interface AndroidVpnNotificationStopAuthoritySource {
    fun snapshot(): AndroidVpnNotificationStopAuthority
}

/** Reconstructs exact Stop admission evidence from one current durable Authority snapshot. */
internal fun AndroidPlatformStateAuthority.notificationStopAuthority():
    AndroidVpnNotificationStopAuthority = AndroidVpnNotificationStopAuthority(
    hostStateVersion = host.version,
    tunnel = tunnelSession?.let { session ->
        AndroidTunnelSessionCursor(session.ref, session.revision, session.updatedAt)
    },
    tunnelPhase = tunnelSession?.phase,
    corruptTunnelSnapshotPresent = corruptTunnelSnapshot != null,
    dedupeFloorUnixMs = dedupeFloorUnixMs,
    restoreRebindTargets = AndroidPlatformStopAuthorityTransitionPolicy
        .notificationStopRestoreRebindTargets(this),
)

internal sealed interface AndroidVpnNotificationStopResult {
    data class Staged(val logicalID: String) : AndroidVpnNotificationStopResult

    data class Committed(val logicalID: String) : AndroidVpnNotificationStopResult

    data class DurableWakeDeferred(val logicalID: String) : AndroidVpnNotificationStopResult

    data object NoActiveTunnel : AndroidVpnNotificationStopResult

    data object Superseded : AndroidVpnNotificationStopResult

    data object Cancelled : AndroidVpnNotificationStopResult

    data class Failed(
        val detail: String,
        val failure: Throwable,
    ) : AndroidVpnNotificationStopResult
}

internal fun interface AndroidVpnNotificationStopExecutionPermit {
    fun canContinue(): Boolean
}

/**
 * Stages one typed Stop only while the active logical tunnel matches the notification target.
 *
 * Host-version and reload-revision races may refresh and retry while the Host lineage and tunnel
 * ref remain exact. A newer logical tunnel can never inherit the original notification action.
 */
internal class AndroidVpnNotificationStopCoordinator(
    private val authority: AndroidVpnNotificationStopAuthoritySource,
    private val mutations: AndroidControlV1PlatformHostMutationOperations,
    private val reason: TunnelStopReason = TunnelStopReason.TUNNEL_STOP_REASON_USER,
    private val clock: () -> Long = System::currentTimeMillis,
    private val nonceFactory: () -> String = AndroidVpnNotificationStopNonce::next,
    private val retryWait: () -> Unit = { Thread.sleep(RETRY_DELAY_MS) },
) {
    init {
        require(
            reason == TunnelStopReason.TUNNEL_STOP_REASON_USER ||
                reason == TunnelStopReason.TUNNEL_STOP_REASON_RECOVERY,
        ) { "durable Stop reason is invalid for this coordinator" }
    }

    fun stopTarget(
        expectedTarget: AndroidVpnNotificationStopTarget,
        permit: AndroidVpnNotificationStopExecutionPermit =
            AndroidVpnNotificationStopExecutionPermit { true },
    ): AndroidVpnNotificationStopResult {
        if (!permit.canContinue()) return AndroidVpnNotificationStopResult.Cancelled
        val initial = snapshotOrFailure()
        if (initial is SnapshotResult.Failed) return initial.result
        val first = (initial as SnapshotResult.Ready).authority
        var current = first

        repeat(MAX_ADMISSION_ATTEMPTS) { attempt ->
            if (!permit.canContinue()) return AndroidVpnNotificationStopResult.Cancelled
            val target = current.activeTarget()
                ?: return AndroidVpnNotificationStopResult.NoActiveTunnel
            if (
                current.stopTarget() != expectedTarget &&
                expectedTarget !in current.restoreRebindTargets
            ) {
                return AndroidVpnNotificationStopResult.Superseded
            }
            val envelope = try {
                request(current, target)
            } catch (failure: Throwable) {
                return failed("notification Stop request could not be constructed", failure)
            }
            if (!permit.canContinue()) return AndroidVpnNotificationStopResult.Cancelled
            try {
                return admittedResult(envelope, mutations.execute(envelope))
            } catch (failure: AndroidControlV1OperationException) {
                if (failure.isDurableWakeFailure()) {
                    return replayDurableWake(envelope, permit)
                }
                if (!failure.isRefreshableAdmissionRace() || attempt + 1 >= MAX_ADMISSION_ATTEMPTS) {
                    return failed("notification Stop admission failed", failure)
                }
            } catch (failure: Throwable) {
                return failed("notification Stop staging failed", failure)
            }

            if (!permit.canContinue()) return AndroidVpnNotificationStopResult.Cancelled
            try {
                retryWait()
            } catch (failure: Throwable) {
                return failed("notification Stop retry wait failed", failure)
            }
            if (!permit.canContinue()) return AndroidVpnNotificationStopResult.Cancelled
            when (val refreshed = snapshotOrFailure()) {
                is SnapshotResult.Failed -> return refreshed.result
                is SnapshotResult.Ready -> current = refreshed.authority
            }
        }
        error("notification Stop admission loop escaped its fixed bound")
    }

    private fun replayDurableWake(
        envelope: RequestEnvelope,
        permit: AndroidVpnNotificationStopExecutionPermit,
    ): AndroidVpnNotificationStopResult {
        if (!permit.canContinue()) return AndroidVpnNotificationStopResult.Cancelled
        return try {
            admittedResult(envelope, mutations.execute(envelope))
        } catch (failure: AndroidControlV1OperationException) {
            if (failure.isDurableWakeFailure()) {
                AndroidVpnNotificationStopResult.DurableWakeDeferred(envelope.mutationRef.logicalId)
            } else {
                failed("durable notification Stop replay failed", failure)
            }
        } catch (failure: Throwable) {
            failed("durable notification Stop replay failed", failure)
        }
    }

    private fun admittedResult(
        envelope: RequestEnvelope,
        response: app.netpilot.contract.v1.ExecuteResponse,
    ): AndroidVpnNotificationStopResult = when (response.stopTunnel.command.state) {
        MutationState.MUTATION_STATE_RESERVED,
        MutationState.MUTATION_STATE_RUNNING,
        -> AndroidVpnNotificationStopResult.Staged(envelope.mutationRef.logicalId)
        MutationState.MUTATION_STATE_COMMITTED ->
            AndroidVpnNotificationStopResult.Committed(envelope.mutationRef.logicalId)
        MutationState.MUTATION_STATE_UNSPECIFIED,
        MutationState.MUTATION_STATE_REJECTED_TERMINAL,
        MutationState.MUTATION_STATE_UNKNOWN,
        MutationState.MUTATION_STATE_OUTCOME_EVICTED,
        MutationState.MUTATION_STATE_EXPIRED,
        MutationState.MUTATION_STATE_NOT_FOUND,
        MutationState.UNRECOGNIZED,
        -> failed(
            "notification Stop returned an invalid durable command state",
            IllegalStateException(
                "notification Stop command state is ${response.stopTunnel.command.state.name}",
            ),
        )
    }

    private fun request(
        authority: AndroidVpnNotificationStopAuthority,
        target: AndroidTunnelSessionCursor,
    ): RequestEnvelope {
        val nowUnixMs = clock()
        require(nowUnixMs > 0) { "notification Stop clock is invalid" }
        require(nowUnixMs > authority.dedupeFloorUnixMs) {
            "notification Stop identity is not newer than the durable dedupe floor"
        }
        val expiresUnixMs = Math.addExact(nowUnixMs, COMMAND_TTL_MS)
        val nonce = nonceFactory()
        require(NONCE.matches(nonce)) { "notification Stop nonce is invalid" }
        val execute = ExecuteRequest.newBuilder()
            .setStopTunnel(
                StopTunnelRequest.newBuilder()
                    .setExpectedHostStateVersion(authority.hostStateVersion.protoVersion())
                    .setExpectedTunnel(target.protoCursor())
                    .setReason(reason),
            )
            .build()
        val canonical = AndroidControlV1HostCommandCanonicalizer.canonicalize(execute)
        val logicalID = "m1:$nowUnixMs:$expiresUnixMs:$nonce"
        return RequestEnvelope.newBuilder()
            .setRequestId("notification-stop-$nonce")
            .setExecute(execute)
            .setMutationRef(
                MutationRef.newBuilder()
                    .setLogicalId(logicalID)
                    .setOperation(Operation.OPERATION_STOP_TUNNEL)
                    .setPayloadFingerprint(canonical.fingerprint)
                    .setCreatedUnixMs(nowUnixMs)
                    .setExpiresUnixMs(expiresUnixMs),
            )
            .build()
    }

    private fun snapshotOrFailure(): SnapshotResult = try {
        SnapshotResult.Ready(authority.snapshot())
    } catch (failure: Throwable) {
        SnapshotResult.Failed(
            failed("durable Authority could not be read for notification Stop", failure),
        )
    }

    private fun AndroidVpnNotificationStopAuthority.activeTarget(): AndroidTunnelSessionCursor? =
        tunnel?.takeIf {
            tunnelPhase == AndroidTunnelSessionPhase.Active && !corruptTunnelSnapshotPresent
        }

    private fun AndroidVpnNotificationStopAuthority.stopTarget():
        AndroidVpnNotificationStopTarget? {
        val active = activeTarget() ?: return null
        return AndroidVpnNotificationStopTarget.derive(hostStateVersion.lineage, active.ref)
    }

    private fun AndroidControlV1OperationException.isRefreshableAdmissionRace(): Boolean =
        (code == ErrorCode.ERROR_CODE_CONFLICT && retryable) ||
            (
                code == ErrorCode.ERROR_CODE_FAILED_PRECONDITION &&
                    violations.any { violation ->
                        violation.field.endsWith("expected_host_state_version")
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
        AndroidVpnNotificationStopResult.Failed(detail, failure)

    private sealed interface SnapshotResult {
        data class Ready(
            val authority: AndroidVpnNotificationStopAuthority,
        ) : SnapshotResult

        data class Failed(
            val result: AndroidVpnNotificationStopResult.Failed,
        ) : SnapshotResult
    }

    private companion object {
        const val MAX_ADMISSION_ATTEMPTS = 8
        const val RETRY_DELAY_MS = 10L
        const val COMMAND_TTL_MS = 300_000L
        val NONCE = Regex("[0-9a-f]{32}")
    }
}

/**
 * Converts Android's revoked VPN permission into a durable logical Stop before detached-runtime
 * recovery can synthesize a Restore. This reuses the exact notification Stop admission protocol,
 * but records the system transition as recovery rather than as a user notification action.
 */
internal class AndroidRevokedVpnPermissionStopCoordinator(
    private val repository: AndroidPlatformStateRepository,
    private val outboxScheduler: AndroidPlatformOutboxScheduler,
    private val clock: () -> Long = System::currentTimeMillis,
    private val wakeMode: WakeMode = WakeMode.Immediate,
) {
    internal enum class WakeMode {
        Immediate,
        DeferUntilOwnerFreeCheckpoint,
    }

    private val stagingScheduler: AndroidPlatformOutboxScheduler =
        if (wakeMode == WakeMode.Immediate) {
            outboxScheduler
        } else {
            // onRevoke has already fenced the current Service and native lane. Claiming the new
            // Stop here would dispatch it back into that retiring Service and retain a lease with
            // no legal executor. Process death remains safe because the Ready row is durable and
            // process-start recovery rescans it; the live path settles it from the owner-free
            // retirement checkpoint before arming ordinary recovery.
            AndroidPlatformOutboxScheduler { _, wakeDrained -> wakeDrained() }
        }

    fun stageActiveTunnel(): AndroidVpnNotificationStopResult {
        repeat(MAX_TARGET_REFRESH_ATTEMPTS) {
            val authority = repository.snapshotAuthority()
            authority.existingLifecycleStop()?.let { existing ->
                return AndroidVpnNotificationStopResult.Staged(existing.ref.logicalID)
            }
            val target = AndroidVpnNotificationStopTarget.active(authority)
                ?: return AndroidVpnNotificationStopResult.NoActiveTunnel
            val result = AndroidVpnNotificationStopCoordinator(
                authority = AndroidVpnNotificationStopAuthoritySource {
                    repository.snapshotAuthority().notificationStopAuthority()
                },
                mutations = AndroidRepositoryControlV1PlatformHostMutationOperations(
                    repository = repository,
                    outboxScheduler = stagingScheduler,
                    clock = clock,
                ),
                reason = TunnelStopReason.TUNNEL_STOP_REASON_RECOVERY,
                clock = clock,
            ).stopTarget(target)
            when (result) {
                is AndroidVpnNotificationStopResult.Superseded -> Unit
                is AndroidVpnNotificationStopResult.Failed -> {
                    // Another revoke/recovery fence can win after the preflight snapshot but before
                    // this command's Authority CAS. The losing admission reports a lifecycle
                    // conflict; converge to the exact durable owner/waiter instead of minting or
                    // retrying a second Stop.
                    val converged = runCatching { repository.snapshotAuthority() }
                        .getOrNull()
                        ?.existingLifecycleStop()
                    return converged?.let {
                        AndroidVpnNotificationStopResult.Staged(it.ref.logicalID)
                    } ?: result
                }
                else -> return result
            }
        }
        return AndroidVpnNotificationStopResult.Failed(
            detail = "revoked VPN permission Stop target kept changing",
            failure = IllegalStateException("revoked VPN permission Stop did not stabilize"),
        )
    }

    private fun AndroidPlatformStateAuthority.existingLifecycleStop(): AndroidHostCommandRecord? {
        val ownership = host.lifecycleOwnership
        return sequenceOf(
            ownership.reservedStop?.command,
            ownership.executionOwner?.command,
        ).filterNotNull().firstOrNull { command ->
            command.ref.operation == AndroidHostCommandOperation.StopTunnel &&
                !command.state.terminal
        }
    }

    private companion object {
        const val MAX_TARGET_REFRESH_ATTEMPTS = 4
    }
}

private object AndroidVpnNotificationStopNonce {
    private val random = SecureRandom()

    fun next(): String = ByteArray(16)
        .also(random::nextBytes)
        .toLowercaseHex()
}

/** Non-exported manifest receiver for the target-bound notification Stop PendingIntent. */
class AndroidVpnNotificationStopReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent?) {
        val exactTarget = AndroidVpnNotificationStopIntentCodec.decode(intent)
        val handoff = handOffAndroidVpnNotificationStopToForegroundService(
            target = exactTarget,
            reportIngress = { target ->
                AndroidVpnNotificationStopDiagnostics.receiverIngress(
                    target = target,
                    elapsedMs = SystemClock.elapsedRealtime(),
                )
            },
            launch = { target ->
                val applicationContext = context.applicationContext
                val serviceIntent = AndroidPlatformNativeServiceIntentCodec
                    .createNotificationStop(applicationContext, target)
                if (android.os.Build.VERSION.SDK_INT >= android.os.Build.VERSION_CODES.O) {
                    applicationContext.startForegroundService(serviceIntent)
                } else {
                    applicationContext.startService(serviceIntent)
                }
            },
        )
        when (handoff) {
            AndroidVpnNotificationStopForegroundHandoff.RejectedMalformedTarget ->
                NetpilotLog.w(TAG, "notification Stop broadcast rejected")
            AndroidVpnNotificationStopForegroundHandoff.Launched ->
                NetpilotLog.i(TAG, "notification Stop handed to foreground Service")
            is AndroidVpnNotificationStopForegroundHandoff.Failed -> {
                NetpilotLog.e(
                    TAG,
                    "notification Stop foreground Service handoff failed",
                    handoff.failure,
                )
                // The ONE_SHOT broadcast has already been consumed. Only an existing,
                // still-current Service may restore that same target's action; never
                // create a Service or adopt a different tunnel to repair presentation.
                runCatching {
                    AndroidVpnProcessController.activeService
                        ?.rearmFailedNotificationStop(checkNotNull(exactTarget))
                }.onFailure { failure ->
                    NetpilotLog.w(TAG, "notification Stop rearm could not be scheduled", failure)
                }
                runCatching {
                    Toast.makeText(
                        context.applicationContext,
                        R.string.quick_settings_tile_attention_message,
                        Toast.LENGTH_LONG,
                    ).show()
                }
            }
        }
    }

    private companion object {
        const val TAG = "NetpilotNotificationStop"
    }
}
