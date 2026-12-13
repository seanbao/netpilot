package app.netpilot.android

import android.content.Context
import android.os.Build
import androidx.work.BackoffPolicy
import androidx.work.Data
import androidx.work.ExistingPeriodicWorkPolicy
import androidx.work.ExistingWorkPolicy
import androidx.work.OneTimeWorkRequest
import androidx.work.Operation
import androidx.work.OutOfQuotaPolicy
import androidx.work.PeriodicWorkRequest
import androidx.work.WorkManager
import androidx.work.WorkRequest
import androidx.work.Worker
import androidx.work.WorkerParameters
import java.nio.charset.StandardCharsets
import java.security.MessageDigest
import java.util.concurrent.TimeUnit

/**
 * Persistent wake obligation installed before a durable native effect is claimed.
 *
 * The request contains lookup/provenance fields only. It is deliberately incapable of authorizing
 * native execution: no claim, dispatch token, artifact, or command payload crosses this boundary;
 * the attempt and lease deadline remain wake diagnostics rather than execution authority.
 */
internal data class AndroidPlatformDurableRecoveryWakeArmRequest(
    val effectID: String,
    val kind: AndroidHostCommandEffectKind,
    val nextAttempt: Long,
    val leaseUntilUnixMs: Long,
) {
    init {
        require(EFFECT_ID_PATTERN.matches(effectID)) {
            "durable recovery wake effect ID is not canonical"
        }
        require(AndroidPlatformNativeServiceDispatchTicketPolicy.isNativeKind(kind)) {
            "durable recovery wake kind is not native"
        }
        require(nextAttempt > 0) { "durable recovery wake attempt is invalid" }
        require(leaseUntilUnixMs > 0) { "durable recovery wake lease deadline is invalid" }
    }

    private companion object {
        val EFFECT_ID_PATTERN = Regex("e1:[0-9a-f]{32}")
    }
}

/**
 * Persistent timer provenance for one exact decision-cache expiry observation.
 *
 * This value is deliberately not a Core mutation or native capability. The eventual Worker must
 * re-read Core and Host authority before it can do anything beyond waking the process.
 */
internal sealed interface AndroidPlatformDecisionCacheExpiryWakeProvenance {
    data object CoreOnly : AndroidPlatformDecisionCacheExpiryWakeProvenance

    data class Session(
        val cursor: AndroidTunnelSessionCursor,
    ) : AndroidPlatformDecisionCacheExpiryWakeProvenance {
        init {
            requireValidDecisionCacheExpiryCursor(cursor)
        }
    }
}

private const val DECISION_CACHE_EXPIRY_PROVENANCE_CORE_ONLY = "core_only"
private const val DECISION_CACHE_EXPIRY_PROVENANCE_SESSION = "session"

internal data class AndroidPlatformDecisionCacheExpiryWakeArmRequest(
    val profileID: String,
    val sourceStateVersion: AndroidCoreStateVersion,
    val provenance: AndroidPlatformDecisionCacheExpiryWakeProvenance,
    val deadlineUnixMs: Long,
) {
    init {
        requireValidDecisionCacheExpiryProfile(profileID)
        require(deadlineUnixMs > 0) { "decision-cache expiry deadline is invalid" }
    }
}

internal data class AndroidPlatformDecisionCacheExpiryWakeTarget(
    val profileID: String,
    val sourceStateVersion: AndroidCoreStateVersion,
    val provenance: AndroidPlatformDecisionCacheExpiryWakeProvenance,
    val deadlineUnixMs: Long,
) {
    init {
        requireValidDecisionCacheExpiryProfile(profileID)
        require(deadlineUnixMs > 0) { "decision-cache expiry deadline is invalid" }
    }
}

/** Synchronously confirms that the operating system accepted the persistent wake obligation. */
internal fun interface AndroidPlatformDurableRecoveryWakeScheduler {
    fun arm(request: AndroidPlatformDurableRecoveryWakeArmRequest)

    /** Lightweight test compositions may omit the OS-backed expiry timer. */
    fun armDecisionCacheExpiry(request: AndroidPlatformDecisionCacheExpiryWakeArmRequest) = Unit

    /**
     * Persists one immediate authority-wide wake after native cleanup proves this process is
     * owner-free. The wake carries no effect locator or execution capability; production
     * adapters override this while lightweight test seams may keep the no-op default.
     */
    fun armAllNativeEffects() = Unit

    /**
     * Repairs a retained process-start obligation without replacing an already-running owner-free
     * Worker. Production uses unique-work KEEP; lightweight seams may delegate to the ordinary wake.
     */
    fun armRetainedNativeEffects() = armAllNativeEffects()
}

/** Test/default composition seam for platforms that do not install an OS-backed wake scheduler. */
internal data object AndroidPlatformNoOpDurableRecoveryWakeScheduler :
    AndroidPlatformDurableRecoveryWakeScheduler {
    override fun arm(request: AndroidPlatformDurableRecoveryWakeArmRequest) = Unit
}

internal sealed interface AndroidPlatformDurableRecoveryWakeTarget {
    data object AllNativeEffects : AndroidPlatformDurableRecoveryWakeTarget

    data class ExactEffect(
        val effectID: String,
        val nextAttempt: Long,
        val leaseUntilUnixMs: Long,
    ) : AndroidPlatformDurableRecoveryWakeTarget
}

internal sealed interface AndroidPlatformDurableRecoveryWakeTargetDecodeResult {
    data class Valid(val target: AndroidPlatformDurableRecoveryWakeTarget) :
        AndroidPlatformDurableRecoveryWakeTargetDecodeResult

    data class DecisionCacheExpiry(val target: AndroidPlatformDecisionCacheExpiryWakeTarget) :
        AndroidPlatformDurableRecoveryWakeTargetDecodeResult

    data class Invalid(val detail: String) : AndroidPlatformDurableRecoveryWakeTargetDecodeResult
}

/** Stable WorkManager identities shared with debug evidence readers. */
internal object AndroidPlatformDurableRecoveryWakeWorkIdentity {
    const val RECOVERY_WORK_TAG = "netpilot-durable-recovery"
    const val SAFETY_NET_TAG = "netpilot-durable-recovery-safety-net"
    const val SAFETY_NET_WORK_NAME = "netpilot-durable-recovery-safety-net-v1"
    const val OWNER_FREE_WAKE_TAG = "netpilot-durable-recovery-owner-free"
    const val OWNER_FREE_WORK_NAME = "netpilot-durable-recovery-owner-free-v1"
    private const val EFFECT_WORK_PREFIX = "netpilot-durable-recovery-effect-v1:"
    private const val EFFECT_TAG_PREFIX = "netpilot-durable-recovery-effect:"
    private const val DECISION_CACHE_EXPIRY_WORK_PREFIX =
        "netpilot-durable-recovery-decision-cache-expiry-v2:"
    private const val DECISION_CACHE_EXPIRY_TAG_PREFIX =
        "netpilot-durable-recovery-decision-cache-expiry:"

    fun effectWorkName(effectID: String): String = "$EFFECT_WORK_PREFIX$effectID"

    fun effectTag(effectID: String): String = "$EFFECT_TAG_PREFIX$effectID"

    fun decisionCacheExpiryWorkName(
        request: AndroidPlatformDecisionCacheExpiryWakeArmRequest,
    ): String = "$DECISION_CACHE_EXPIRY_WORK_PREFIX${decisionCacheExpiryDigest(request)}"

    fun decisionCacheExpiryTag(
        request: AndroidPlatformDecisionCacheExpiryWakeArmRequest,
    ): String = "$DECISION_CACHE_EXPIRY_TAG_PREFIX${decisionCacheExpiryDigest(request)}"

    private fun decisionCacheExpiryDigest(
        request: AndroidPlatformDecisionCacheExpiryWakeArmRequest,
    ): String {
        val source = request.sourceStateVersion
        val canonical = buildString {
            append(request.profileID).append('\u0000')
            append(source.lineage).append('\u0000')
            append(source.generation).append('\u0000')
            when (val provenance = request.provenance) {
                AndroidPlatformDecisionCacheExpiryWakeProvenance.CoreOnly ->
                    append(DECISION_CACHE_EXPIRY_PROVENANCE_CORE_ONLY).append('\u0000')
                is AndroidPlatformDecisionCacheExpiryWakeProvenance.Session -> {
                    val cursor = provenance.cursor
                    append(DECISION_CACHE_EXPIRY_PROVENANCE_SESSION).append('\u0000')
                    append(cursor.ref.token).append('\u0000')
                    append(cursor.ref.generation).append('\u0000')
                    append(cursor.revision).append('\u0000')
                    append(cursor.updatedUnixMs).append('\u0000')
                }
            }
            append(request.deadlineUnixMs)
        }
        return MessageDigest.getInstance("SHA-256")
            .digest(canonical.toByteArray(StandardCharsets.UTF_8))
            .toLowercaseHex()
    }
}

/** Exact, payload-minimal WorkManager input contract shared by the adapter and Worker. */
internal object AndroidPlatformDurableRecoveryWakeDataContract {
    fun effect(request: AndroidPlatformDurableRecoveryWakeArmRequest): Data = Data.Builder()
        .putString(KEY_SCOPE, SCOPE_EFFECT)
        .putString(KEY_EFFECT_ID, request.effectID)
        .putLong(KEY_NEXT_ATTEMPT, request.nextAttempt)
        .putLong(KEY_LEASE_UNTIL_UNIX_MS, request.leaseUntilUnixMs)
        .build()

    fun decisionCacheExpiry(
        request: AndroidPlatformDecisionCacheExpiryWakeArmRequest,
    ): Data {
        val builder = Data.Builder()
            .putString(KEY_SCOPE, SCOPE_DECISION_CACHE_EXPIRY)
            .putString(KEY_PROFILE_ID, request.profileID)
            .putString(KEY_SOURCE_STATE_LINEAGE, request.sourceStateVersion.lineage)
            .putLong(KEY_SOURCE_STATE_GENERATION, request.sourceStateVersion.generation)
            .putLong(KEY_DEADLINE_UNIX_MS, request.deadlineUnixMs)
        when (val provenance = request.provenance) {
            AndroidPlatformDecisionCacheExpiryWakeProvenance.CoreOnly ->
                builder.putString(
                    KEY_EXPIRY_PROVENANCE,
                    DECISION_CACHE_EXPIRY_PROVENANCE_CORE_ONLY,
                )
            is AndroidPlatformDecisionCacheExpiryWakeProvenance.Session -> {
                val cursor = provenance.cursor
                builder
                    .putString(
                        KEY_EXPIRY_PROVENANCE,
                        DECISION_CACHE_EXPIRY_PROVENANCE_SESSION,
                    )
                    .putString(KEY_SESSION_TOKEN, cursor.ref.token)
                    .putLong(KEY_SESSION_GENERATION, cursor.ref.generation)
                    .putLong(KEY_SESSION_REVISION, cursor.revision)
                    .putLong(KEY_SESSION_UPDATED_UNIX_MS, cursor.updatedUnixMs)
            }
        }
        return builder.build()
    }

    fun all(): Data = Data.Builder()
        .putString(KEY_SCOPE, SCOPE_ALL)
        .build()

    fun decode(values: Map<String, Any?>): AndroidPlatformDurableRecoveryWakeTargetDecodeResult {
        val scope = values[KEY_SCOPE] as? String ?: return invalid("wake scope is absent")
        return when (scope) {
            SCOPE_ALL -> {
                if (values.keys != ALL_KEYS) return invalid("all-effects wake has extra fields")
                AndroidPlatformDurableRecoveryWakeTargetDecodeResult.Valid(
                    AndroidPlatformDurableRecoveryWakeTarget.AllNativeEffects,
                )
            }
            SCOPE_EFFECT -> decodeEffect(values)
            SCOPE_DECISION_CACHE_EXPIRY -> decodeDecisionCacheExpiry(values)
            else -> invalid("wake scope is invalid")
        }
    }

    private fun decodeEffect(
        values: Map<String, Any?>,
    ): AndroidPlatformDurableRecoveryWakeTargetDecodeResult {
        if (values.keys != EFFECT_KEYS) return invalid("effect wake fields are not exact")
        val effectID = values[KEY_EFFECT_ID] as? String
            ?: return invalid("wake effect ID is absent")
        val nextAttempt = values[KEY_NEXT_ATTEMPT] as? Long
            ?: return invalid("wake attempt is absent")
        val leaseUntilUnixMs = values[KEY_LEASE_UNTIL_UNIX_MS] as? Long
            ?: return invalid("wake lease deadline is absent")
        if (!EFFECT_ID_PATTERN.matches(effectID)) return invalid("wake effect ID is invalid")
        if (nextAttempt <= 0) return invalid("wake attempt is invalid")
        if (leaseUntilUnixMs <= 0) return invalid("wake lease deadline is invalid")
        return AndroidPlatformDurableRecoveryWakeTargetDecodeResult.Valid(
            AndroidPlatformDurableRecoveryWakeTarget.ExactEffect(
                effectID = effectID,
                nextAttempt = nextAttempt,
                leaseUntilUnixMs = leaseUntilUnixMs,
            ),
        )
    }

    private fun decodeDecisionCacheExpiry(
        values: Map<String, Any?>,
    ): AndroidPlatformDurableRecoveryWakeTargetDecodeResult {
        val provenanceKind = values[KEY_EXPIRY_PROVENANCE] as? String
            ?: return invalid("decision-cache expiry provenance is absent")
        val exactKeys = when (provenanceKind) {
            DECISION_CACHE_EXPIRY_PROVENANCE_CORE_ONLY ->
                DECISION_CACHE_EXPIRY_CORE_ONLY_KEYS
            DECISION_CACHE_EXPIRY_PROVENANCE_SESSION ->
                DECISION_CACHE_EXPIRY_SESSION_KEYS
            else -> return invalid("decision-cache expiry provenance is invalid")
        }
        if (values.keys != exactKeys) {
            return invalid("decision-cache expiry wake fields are not exact")
        }
        val profileID = values[KEY_PROFILE_ID] as? String
            ?: return invalid("decision-cache expiry profile ID is absent")
        val sourceLineage = values[KEY_SOURCE_STATE_LINEAGE] as? String
            ?: return invalid("decision-cache expiry source lineage is absent")
        val sourceGeneration = values[KEY_SOURCE_STATE_GENERATION] as? Long
            ?: return invalid("decision-cache expiry source generation is absent")
        val deadlineUnixMs = values[KEY_DEADLINE_UNIX_MS] as? Long
            ?: return invalid("decision-cache expiry deadline is absent")
        val provenance = if (
            provenanceKind == DECISION_CACHE_EXPIRY_PROVENANCE_CORE_ONLY
        ) {
            AndroidPlatformDecisionCacheExpiryWakeProvenance.CoreOnly
        } else {
            val sessionToken = values[KEY_SESSION_TOKEN] as? String
                ?: return invalid("decision-cache expiry session token is absent")
            val sessionGeneration = values[KEY_SESSION_GENERATION] as? Long
                ?: return invalid("decision-cache expiry session generation is absent")
            val sessionRevision = values[KEY_SESSION_REVISION] as? Long
                ?: return invalid("decision-cache expiry session revision is absent")
            val sessionUpdatedUnixMs = values[KEY_SESSION_UPDATED_UNIX_MS] as? Long
                ?: return invalid("decision-cache expiry session update time is absent")
            runCatching {
                AndroidPlatformDecisionCacheExpiryWakeProvenance.Session(
                    AndroidTunnelSessionCursor(
                        ref = AndroidTunnelSessionRef(sessionToken, sessionGeneration),
                        revision = sessionRevision,
                        updatedUnixMs = sessionUpdatedUnixMs,
                    ),
                )
            }.getOrElse {
                return invalid("decision-cache expiry session provenance is invalid")
            }
        }
        val target = runCatching {
            AndroidPlatformDecisionCacheExpiryWakeTarget(
                profileID = profileID,
                sourceStateVersion = AndroidCoreStateVersion(
                    sourceLineage,
                    sourceGeneration,
                ),
                provenance = provenance,
                deadlineUnixMs = deadlineUnixMs,
            )
        }.getOrElse {
            return invalid("decision-cache expiry wake identity is invalid")
        }
        return AndroidPlatformDurableRecoveryWakeTargetDecodeResult.DecisionCacheExpiry(target)
    }

    private fun invalid(detail: String) =
        AndroidPlatformDurableRecoveryWakeTargetDecodeResult.Invalid(detail)

    private const val KEY_SCOPE = "netpilot_recovery_scope"
    private const val KEY_EFFECT_ID = "netpilot_recovery_effect_id"
    private const val KEY_NEXT_ATTEMPT = "netpilot_recovery_next_attempt"
    private const val KEY_LEASE_UNTIL_UNIX_MS = "netpilot_recovery_lease_until_unix_ms"
    private const val KEY_PROFILE_ID = "netpilot_recovery_profile_id"
    private const val KEY_SOURCE_STATE_LINEAGE = "netpilot_recovery_source_state_lineage"
    private const val KEY_SOURCE_STATE_GENERATION = "netpilot_recovery_source_state_generation"
    private const val KEY_EXPIRY_PROVENANCE = "netpilot_recovery_expiry_provenance"
    private const val KEY_SESSION_TOKEN = "netpilot_recovery_session_token"
    private const val KEY_SESSION_GENERATION = "netpilot_recovery_session_generation"
    private const val KEY_SESSION_REVISION = "netpilot_recovery_session_revision"
    private const val KEY_SESSION_UPDATED_UNIX_MS = "netpilot_recovery_session_updated_unix_ms"
    private const val KEY_DEADLINE_UNIX_MS = "netpilot_recovery_deadline_unix_ms"
    private const val SCOPE_ALL = "all_native_effects"
    private const val SCOPE_EFFECT = "exact_native_effect"
    private const val SCOPE_DECISION_CACHE_EXPIRY = "decision_cache_expiry"
    private val ALL_KEYS = setOf(KEY_SCOPE)
    private val EFFECT_KEYS = setOf(
        KEY_SCOPE,
        KEY_EFFECT_ID,
        KEY_NEXT_ATTEMPT,
        KEY_LEASE_UNTIL_UNIX_MS,
    )
    private val DECISION_CACHE_EXPIRY_CORE_ONLY_KEYS = setOf(
        KEY_SCOPE,
        KEY_PROFILE_ID,
        KEY_SOURCE_STATE_LINEAGE,
        KEY_SOURCE_STATE_GENERATION,
        KEY_EXPIRY_PROVENANCE,
        KEY_DEADLINE_UNIX_MS,
    )
    private val DECISION_CACHE_EXPIRY_SESSION_KEYS =
        DECISION_CACHE_EXPIRY_CORE_ONLY_KEYS + setOf(
        KEY_SESSION_TOKEN,
        KEY_SESSION_GENERATION,
        KEY_SESSION_REVISION,
        KEY_SESSION_UPDATED_UNIX_MS,
    )
    private val EFFECT_ID_PATTERN = Regex("e1:[0-9a-f]{32}")
}

internal data class AndroidPlatformDurableRecoveryObligation(
    val effectID: String,
    val kind: AndroidHostCommandEffectKind,
    val state: AndroidHostCommandEffectState,
    val attempt: Long,
    val leaseOwner: String? = null,
    val leaseUntilUnixMs: Long? = null,
    val retryNotBeforeUnixMs: Long? = null,
)

internal sealed interface AndroidPlatformDurableRecoveryWakeDecision {
    data object Converged : AndroidPlatformDurableRecoveryWakeDecision
    data object Retry : AndroidPlatformDurableRecoveryWakeDecision
    data class InvalidTarget(val detail: String) : AndroidPlatformDurableRecoveryWakeDecision
}

internal enum class AndroidPlatformDurableRecoveryWakePostPassDecision {
    Converged,
    Retry,
    InvalidTarget,
}

/** A foreground takeover is successful only after its pass and a fresh Authority observation. */
internal object AndroidPlatformDurableRecoveryWakePostPassPolicy {
    fun decide(
        target: AndroidPlatformDurableRecoveryWakeTarget,
        obligations: List<AndroidPlatformDurableRecoveryObligation>,
    ): AndroidPlatformDurableRecoveryWakePostPassDecision =
        when (AndroidPlatformDurableRecoveryWakePolicy.decide(target, obligations)) {
            AndroidPlatformDurableRecoveryWakeDecision.Converged ->
                AndroidPlatformDurableRecoveryWakePostPassDecision.Converged
            AndroidPlatformDurableRecoveryWakeDecision.Retry ->
                AndroidPlatformDurableRecoveryWakePostPassDecision.Retry
            is AndroidPlatformDurableRecoveryWakeDecision.InvalidTarget ->
                AndroidPlatformDurableRecoveryWakePostPassDecision.InvalidTarget
        }
}

/**
 * Observer-only fact emitted when WorkManager invokes the recovery Worker.
 *
 * It contains no claim, dispatch token, command, artifact, or mutation port. Debug builds can
 * durably record it to attribute a process-death recovery; release composition leaves the reporter
 * as the no-op default.
 */
internal data class AndroidPlatformDurableRecoveryWakeInvocation(
    val recordedUnixMs: Long,
    val processID: Int,
    val workUUID: String,
    val runAttemptCount: Int,
    val tags: Set<String>,
    val target: AndroidPlatformDurableRecoveryWakeTarget,
)

internal fun interface AndroidPlatformDurableRecoveryWakeInvocationReporter {
    fun report(invocation: AndroidPlatformDurableRecoveryWakeInvocation)
}

/** Diagnostic failures are contained so evidence I/O can never change Worker or Authority state. */
internal object AndroidPlatformDurableRecoveryWakeDiagnostics {
    private val noOpReporter = AndroidPlatformDurableRecoveryWakeInvocationReporter {}

    @Volatile
    private var reporter: AndroidPlatformDurableRecoveryWakeInvocationReporter = noOpReporter

    @Synchronized
    fun install(
        replacement: AndroidPlatformDurableRecoveryWakeInvocationReporter,
    ): AndroidPlatformDurableRecoveryWakeInvocationReporter = reporter.also {
        reporter = replacement
    }

    fun reportSafely(invocation: AndroidPlatformDurableRecoveryWakeInvocation) {
        runCatching { reporter.report(invocation) }
    }
}

/** Pure Authority projection: a wake can observe obligations but cannot execute or settle one. */
internal object AndroidPlatformDurableRecoveryWakePolicy {
    fun allNativeRetriesDeferred(obligations: List<AndroidPlatformDurableRecoveryObligation>, nowUnixMs: Long): Boolean {
        val open = obligations.filterNot { it.state.terminal }
        return open.isNotEmpty() && open.all { it.state == AndroidHostCommandEffectState.Ready &&
            AndroidPlatformNativeServiceDispatchTicketPolicy.isNativeKind(it.kind) && (it.retryNotBeforeUnixMs ?: 0L) > nowUnixMs }
    }

    fun decide(
        target: AndroidPlatformDurableRecoveryWakeTarget,
        obligations: List<AndroidPlatformDurableRecoveryObligation>,
    ): AndroidPlatformDurableRecoveryWakeDecision {
        val duplicate = obligations.groupingBy { it.effectID }.eachCount().entries
            .firstOrNull { it.value != 1 }
        if (duplicate != null) {
            return AndroidPlatformDurableRecoveryWakeDecision.InvalidTarget(
                "durable recovery Authority contains a duplicate effect ID",
            )
        }
        return when (target) {
            AndroidPlatformDurableRecoveryWakeTarget.AllNativeEffects -> {
                if (obligations.any { obligation ->
                        AndroidPlatformNativeServiceDispatchTicketPolicy.isNativeKind(obligation.kind) &&
                            !obligation.state.terminal
                    }
                ) {
                    AndroidPlatformDurableRecoveryWakeDecision.Retry
                } else {
                    AndroidPlatformDurableRecoveryWakeDecision.Converged
                }
            }
            is AndroidPlatformDurableRecoveryWakeTarget.ExactEffect -> {
                val obligation = obligations.singleOrNull { it.effectID == target.effectID }
                    ?: return AndroidPlatformDurableRecoveryWakeDecision.Converged
                if (!AndroidPlatformNativeServiceDispatchTicketPolicy.isNativeKind(obligation.kind)) {
                    return AndroidPlatformDurableRecoveryWakeDecision.InvalidTarget(
                        "durable recovery target is not a native effect",
                    )
                }
                if (obligation.attempt < target.nextAttempt - 1) {
                    return AndroidPlatformDurableRecoveryWakeDecision.InvalidTarget(
                        "durable recovery target attempt is ahead of Authority",
                    )
                }
                if (obligation.state.terminal) {
                    AndroidPlatformDurableRecoveryWakeDecision.Converged
                } else {
                    AndroidPlatformDurableRecoveryWakeDecision.Retry
                }
            }
        }
    }
}

/** Read-only same-process preflight for cleanup which already finished before its wake ran. */
internal object AndroidPlatformCompletedOwnerFreeWakePreflight {
    fun converged(
        currentProcessEpoch: AndroidPlatformNativeRuntimeProcessEpoch?,
        readAuthority: () -> AndroidPlatformStateAuthority,
        readRuntime: () -> AndroidPlatformNativeRuntimeDurableState?,
    ): Boolean {
        if (currentProcessEpoch == null) return false
        return try {
            val before = readAuthority()
            if (!fullyStopped(before)) return false
            val runtime = readRuntime() ?: return false
            val detached = AndroidPlatformNativeRuntimeDetachedFence.from(
                runtime,
                currentProcessEpoch,
            ) ?: return false
            val after = readAuthority()
            val finalRuntime = readRuntime() ?: return false
            before.hostStateVersion == after.hostStateVersion && before == after &&
                fullyStopped(after) && detached.matches(finalRuntime)
        } catch (_: Exception) {
            false // Unknown/read-failed evidence must retain the existing recovery path.
        }
    }

    private fun fullyStopped(authority: AndroidPlatformStateAuthority): Boolean {
        val host = authority.host
        val lifecycle = host.artifactLifecycle
        if (authority.corruptTunnelSnapshot != null || authority.permissionRequests.isNotEmpty() ||
            authority.tunnelSession?.phase?.let { it != AndroidTunnelSessionPhase.Stopped } == true ||
            host.tunnelPhase?.let { it != AndroidTunnelSessionPhase.Stopped } == true ||
            host.lifecycleOwnership.executionOwner != null || host.lifecycleOwnership.reservedStop != null ||
            host.commands.values.any { !it.state.terminal } ||
            lifecycle.phase !in setOf(AndroidTunnelArtifactLifecyclePhase.Empty, AndroidTunnelArtifactLifecyclePhase.Stopped) ||
            lifecycle.operation != null || lifecycle.transitionBaseCursor != null ||
            lifecycle.applied != null || lifecycle.desired != null || lifecycle.prepared != null ||
            lifecycle.rollback != null || lifecycle.cleanupOwners.isNotEmpty()
        ) return false
        return AndroidPlatformDurableRecoveryWakePolicy.decide(
            AndroidPlatformDurableRecoveryWakeTarget.AllNativeEffects,
            authority.durableRecoveryObligations(),
        ) == AndroidPlatformDurableRecoveryWakeDecision.Converged
    }
}

/**
 * Same-process fast path for an exact wake that raced its healthy outbox process.
 *
 * WorkManager must remain immediately runnable so a newly created process can supersede a dead
 * process epoch without waiting for lease expiry. When the already-acquired process composition
 * proves either the exact pre-claim Ready row or this process's unexpired claim, however, full
 * Authority recovery cannot make progress and would only compete with the direct outbox/Service
 * path for SQLite's one writer.
 */
internal enum class AndroidPlatformLiveRecoveryWakeDecision {
    Converged,
    YieldToLiveProcess,
    Recover,
    InvalidTarget,
}

internal object AndroidPlatformLiveRecoveryWakePolicy {
    fun decide(
        target: AndroidPlatformDurableRecoveryWakeTarget.ExactEffect,
        obligations: List<AndroidPlatformDurableRecoveryObligation>,
        currentLeaseOwner: String,
        nowUnixMs: Long,
        runAttemptCount: Int,
    ): AndroidPlatformLiveRecoveryWakeDecision {
        val durable = AndroidPlatformDurableRecoveryWakePolicy.decide(target, obligations)
        when (durable) {
            AndroidPlatformDurableRecoveryWakeDecision.Converged ->
                return AndroidPlatformLiveRecoveryWakeDecision.Converged
            is AndroidPlatformDurableRecoveryWakeDecision.InvalidTarget ->
                return AndroidPlatformLiveRecoveryWakeDecision.InvalidTarget
            AndroidPlatformDurableRecoveryWakeDecision.Retry -> Unit
        }
        if (currentLeaseOwner.isBlank() || nowUnixMs <= 0 || runAttemptCount < 0) {
            return AndroidPlatformLiveRecoveryWakeDecision.Recover
        }
        val exact = obligations.single { it.effectID == target.effectID }
        val livePreClaim =
            exact.state == AndroidHostCommandEffectState.Ready &&
                runAttemptCount == 0 &&
                target.nextAttempt > 0 &&
                exact.attempt == target.nextAttempt - 1L &&
                target.leaseUntilUnixMs > nowUnixMs
        val liveClaim =
            exact.state == AndroidHostCommandEffectState.Claimed &&
                exact.attempt >= target.nextAttempt &&
                exact.leaseOwner == currentLeaseOwner &&
                (exact.leaseUntilUnixMs ?: 0L) > nowUnixMs
        val deferred = exact.state == AndroidHostCommandEffectState.Ready && (exact.retryNotBeforeUnixMs ?: 0L) > nowUnixMs
        return if (livePreClaim || liveClaim || deferred) {
            AndroidPlatformLiveRecoveryWakeDecision.YieldToLiveProcess
        } else {
            AndroidPlatformLiveRecoveryWakeDecision.Recover
        }
    }
}

/**
 * Read-only barrier that keeps the exact persistent Work active while this process owns the claim.
 *
 * Returning `Result.retry()` for every healthy observation creates an exponential-backoff gap in
 * which process death has no active JobScheduler execution to restart. This barrier instead follows
 * the live claim until it converges, becomes recoverable, or reaches the exact persisted lease
 * deadline. It never mutates Authority and it cannot wait beyond that durable fence.
 */
internal class AndroidPlatformLiveRecoveryWakeCoordinator(
    private val observeDecision: () -> AndroidPlatformLiveRecoveryWakeDecision,
    private val clock: () -> Long,
    private val pause: (Long) -> Unit,
    private val observationIntervalMs: Long = DEFAULT_OBSERVATION_INTERVAL_MS,
) {
    init {
        require(observationIntervalMs > 0) {
            "live durable recovery observation interval is invalid"
        }
    }

    fun await(
        target: AndroidPlatformDurableRecoveryWakeTarget.ExactEffect,
    ): AndroidPlatformLiveRecoveryWakeDecision {
        while (true) {
            val decision = observeDecision()
            if (decision != AndroidPlatformLiveRecoveryWakeDecision.YieldToLiveProcess) {
                return decision
            }
            val nowUnixMs = clock()
            if (nowUnixMs <= 0 || nowUnixMs >= target.leaseUntilUnixMs) {
                return AndroidPlatformLiveRecoveryWakeDecision.Recover
            }
            pause(minOf(observationIntervalMs, target.leaseUntilUnixMs - nowUnixMs))
        }
    }

    private companion object {
        const val DEFAULT_OBSERVATION_INTERVAL_MS = 100L
    }
}

/** Pure request description at the WorkManager boundary. */
internal sealed interface AndroidPlatformDurableRecoveryWakeWorkSpec {
    val uniqueWorkName: String
    val inputData: Data
    val tags: Set<String>
    val backoffDelayMs: Long

    enum class OneTimePurpose {
        ExactEffect,
        DecisionCacheExpiry,
        OwnerFree,
    }

    data class OneTime(
        override val uniqueWorkName: String,
        override val inputData: Data,
        override val tags: Set<String>,
        override val backoffDelayMs: Long,
        val purpose: OneTimePurpose,
        val initialDelayMs: Long,
        val existingWorkPolicy: ExistingWorkPolicy,
    ) : AndroidPlatformDurableRecoveryWakeWorkSpec {
        init {
            require(initialDelayMs >= 0) { "one-time durable wake delay is invalid" }
        }
    }

    data class Periodic(
        override val uniqueWorkName: String,
        override val inputData: Data,
        override val tags: Set<String>,
        override val backoffDelayMs: Long,
        val initialDelayMs: Long,
        val existingWorkPolicy: ExistingPeriodicWorkPolicy,
        val repeatIntervalMs: Long,
    ) : AndroidPlatformDurableRecoveryWakeWorkSpec {
        init {
            require(initialDelayMs >= 0) { "periodic durable wake delay is invalid" }
        }
    }
}

/** Pure SDK-aware admission policy for WorkManager expedited execution. */
internal object AndroidPlatformDurableRecoveryWakeExpeditedPolicy {
    fun shouldSetExpedited(
        request: AndroidPlatformDurableRecoveryWakeWorkSpec,
        sdkInt: Int,
    ): Boolean =
        sdkInt >= Build.VERSION_CODES.S &&
            request is AndroidPlatformDurableRecoveryWakeWorkSpec.OneTime &&
            request.purpose ==
            AndroidPlatformDurableRecoveryWakeWorkSpec.OneTimePurpose.ExactEffect &&
            request.initialDelayMs == 0L
}

/** Builds the complete, inspectable WorkManager contract without enqueuing platform work. */
internal object AndroidPlatformDurableRecoveryWakeWorkRequestFactory {
    fun exactEffect(
        request: AndroidPlatformDurableRecoveryWakeArmRequest,
    ): AndroidPlatformDurableRecoveryWakeWorkSpec.OneTime =
        AndroidPlatformDurableRecoveryWakeWorkSpec.OneTime(
            uniqueWorkName =
                AndroidPlatformDurableRecoveryWakeWorkIdentity.effectWorkName(request.effectID),
            inputData = AndroidPlatformDurableRecoveryWakeDataContract.effect(request),
            tags = setOf(
                AndroidPlatformDurableRecoveryWakeWorkIdentity.RECOVERY_WORK_TAG,
                AndroidPlatformDurableRecoveryWakeWorkIdentity.effectTag(request.effectID),
            ),
            backoffDelayMs = WorkRequest.MIN_BACKOFF_MILLIS,
            purpose = AndroidPlatformDurableRecoveryWakeWorkSpec.OneTimePurpose.ExactEffect,
            // A new process must be able to observe and supersede a dead process epoch immediately.
            // The Worker itself yields before recovery when this same process still proves a
            // healthy unexpired owner.
            initialDelayMs = 0,
            existingWorkPolicy = ExistingWorkPolicy.REPLACE,
        )

    fun decisionCacheExpiry(
        request: AndroidPlatformDecisionCacheExpiryWakeArmRequest,
        nowUnixMs: Long,
    ): AndroidPlatformDurableRecoveryWakeWorkSpec.OneTime {
        require(nowUnixMs > 0) { "decision-cache expiry scheduling clock is invalid" }
        return AndroidPlatformDurableRecoveryWakeWorkSpec.OneTime(
            uniqueWorkName =
                AndroidPlatformDurableRecoveryWakeWorkIdentity
                    .decisionCacheExpiryWorkName(request),
            inputData = AndroidPlatformDurableRecoveryWakeDataContract
                .decisionCacheExpiry(request),
            tags = setOf(
                AndroidPlatformDurableRecoveryWakeWorkIdentity.RECOVERY_WORK_TAG,
                AndroidPlatformDurableRecoveryWakeWorkIdentity.decisionCacheExpiryTag(request),
            ),
            backoffDelayMs = WorkRequest.MIN_BACKOFF_MILLIS,
            purpose = AndroidPlatformDurableRecoveryWakeWorkSpec.OneTimePurpose.DecisionCacheExpiry,
            initialDelayMs = maxOf(0L, request.deadlineUnixMs - nowUnixMs),
            existingWorkPolicy = ExistingWorkPolicy.KEEP,
        )
    }

    fun ownerFree(): AndroidPlatformDurableRecoveryWakeWorkSpec.OneTime =
        AndroidPlatformDurableRecoveryWakeWorkSpec.OneTime(
            uniqueWorkName = AndroidPlatformDurableRecoveryWakeWorkIdentity.OWNER_FREE_WORK_NAME,
            inputData = AndroidPlatformDurableRecoveryWakeDataContract.all(),
            tags = setOf(
                AndroidPlatformDurableRecoveryWakeWorkIdentity.RECOVERY_WORK_TAG,
                AndroidPlatformDurableRecoveryWakeWorkIdentity.OWNER_FREE_WAKE_TAG,
            ),
            backoffDelayMs = WorkRequest.MIN_BACKOFF_MILLIS,
            purpose = AndroidPlatformDurableRecoveryWakeWorkSpec.OneTimePurpose.OwnerFree,
            initialDelayMs = 0,
            existingWorkPolicy = ExistingWorkPolicy.REPLACE,
        )

    fun retainedNativeEffects(): AndroidPlatformDurableRecoveryWakeWorkSpec.OneTime =
        ownerFree().copy(existingWorkPolicy = ExistingWorkPolicy.KEEP)

    fun safetyNet(): AndroidPlatformDurableRecoveryWakeWorkSpec.Periodic =
        AndroidPlatformDurableRecoveryWakeWorkSpec.Periodic(
            uniqueWorkName = AndroidPlatformDurableRecoveryWakeWorkIdentity.SAFETY_NET_WORK_NAME,
            inputData = AndroidPlatformDurableRecoveryWakeDataContract.all(),
            tags = setOf(
                AndroidPlatformDurableRecoveryWakeWorkIdentity.RECOVERY_WORK_TAG,
                AndroidPlatformDurableRecoveryWakeWorkIdentity.SAFETY_NET_TAG,
            ),
            backoffDelayMs = WorkRequest.MIN_BACKOFF_MILLIS,
            // The exact-effect wake owns lease-expiry recovery. The periodic request is only the
            // long-horizon fallback and must not race a healthy in-process claim on first install.
            initialDelayMs = PeriodicWorkRequest.MIN_PERIODIC_INTERVAL_MILLIS,
            existingWorkPolicy = ExistingPeriodicWorkPolicy.KEEP,
            repeatIntervalMs = PeriodicWorkRequest.MIN_PERIODIC_INTERVAL_MILLIS,
        )
}

/** One enqueued operation whose platform acceptance has not yet been confirmed. */
internal fun interface AndroidPlatformDurableRecoveryWakeWorkConfirmation {
    fun await()
}

/** Minimal platform port: enqueue first, then explicitly await OS persistence confirmation. */
internal fun interface AndroidPlatformDurableRecoveryWakeWorkPort {
    fun enqueue(
        request: AndroidPlatformDurableRecoveryWakeWorkSpec,
    ): AndroidPlatformDurableRecoveryWakeWorkConfirmation
}

/** WorkManager-backed persistent wake adapter. */
internal class AndroidWorkManagerDurableRecoveryWakeScheduler(
    workPortFactory: () -> AndroidPlatformDurableRecoveryWakeWorkPort,
    private val clock: () -> Long = System::currentTimeMillis,
    private val deadlineArmPort: AndroidPlatformDurableRecoveryDeadlineArmPort =
        AndroidPlatformNoOpDurableRecoveryDeadlineArmPort,
    private val localDeadlineArmPort: AndroidPlatformDurableRecoveryLocalDeadlineArmPort =
        AndroidPlatformNoOpDurableRecoveryLocalDeadlineArmPort,
    private val directRecoveryDeferral: AndroidPlatformDirectRecoveryWorkManagerDeferral =
        AndroidPlatformNoOpDirectRecoveryWorkManagerDeferral,
) : AndroidPlatformDurableRecoveryWakeScheduler {
    /**
     * WorkManager initialization is intentionally lazy. A direct JobScheduler callback can create
     * the process and establish its recovery fence before the WorkManager database is opened; an
     * eager [WorkManager.getInstance] here would let unfinished WorkSpecs race that direct recovery.
     */
    private val workPort by lazy(LazyThreadSafetyMode.SYNCHRONIZED, workPortFactory)
    private val safetyNetLock = Any()
    private val ownerFreeWakeLock = Any()

    @Volatile
    private var safetyNetConfirmed = false

    @Volatile
    private var ownerFreeWakeConfirmed = false

    internal constructor(
        workPort: AndroidPlatformDurableRecoveryWakeWorkPort,
        clock: () -> Long = System::currentTimeMillis,
        deadlineArmPort: AndroidPlatformDurableRecoveryDeadlineArmPort =
            AndroidPlatformNoOpDurableRecoveryDeadlineArmPort,
        localDeadlineArmPort: AndroidPlatformDurableRecoveryLocalDeadlineArmPort =
            AndroidPlatformNoOpDurableRecoveryLocalDeadlineArmPort,
        directRecoveryDeferral: AndroidPlatformDirectRecoveryWorkManagerDeferral =
            AndroidPlatformNoOpDirectRecoveryWorkManagerDeferral,
    ) : this(
        workPortFactory = { workPort },
        clock = clock,
        deadlineArmPort = deadlineArmPort,
        localDeadlineArmPort = localDeadlineArmPort,
        directRecoveryDeferral = directRecoveryDeferral,
    )

    constructor(context: Context) : this(
        workPortFactory = {
            AndroidWorkManagerDurableRecoveryWakeWorkPort(context.applicationContext)
        },
        deadlineArmPort = AndroidPlatformDurableRecoveryDeadlineArmPort {
            AndroidNetpilotDurableRecoveryDeadlineWatchdog.arm(context.applicationContext)
        },
        localDeadlineArmPort = AndroidPlatformDurableRecoveryLocalDeadlineArmPort { request ->
            AndroidNetpilotDurableRecoveryLocalDeadlineWatchdog.armSafely(request)
        },
        directRecoveryDeferral = AndroidNetpilotDirectRecoveryWorkManagerBarrier,
    )

    internal companion object {
        /** Bypasses the active direct barrier only after that barrier chose fallback. */
        fun directRecoveryFallback(context: Context) =
            AndroidWorkManagerDurableRecoveryWakeScheduler(
                workPortFactory = {
                    AndroidWorkManagerDurableRecoveryWakeWorkPort(
                        context.applicationContext,
                    )
                },
                directRecoveryDeferral =
                    AndroidPlatformNoOpDirectRecoveryWorkManagerDeferral,
            )
    }

    override fun arm(request: AndroidPlatformDurableRecoveryWakeArmRequest) {
        /*
         * All three writes precede the Host claim CAS. The two-component deadline watchdog is a
         * separate JobScheduler binding from WorkManager's SystemJobService, so an unexpected
         * disconnect cannot strand every wake in the same ready-but-not-queued state.
         */
        directRecoveryDeferral.runOrDefer(
            prepareForDeferral = {
                // A confirmed direct successor must exist before this exact wake joins the barrier.
                deadlineArmPort.arm()
            },
            immediate = { preparedForDeferral ->
                // Opening is fenced against a new direct activation. Preserve normal
                // periodic-direct-exact order unless the direct wake was already confirmed.
                armSafetyNet()
                if (!preparedForDeferral) deadlineArmPort.arm()
                enqueueExactEffect(request)
            },
            deferred = { armWorkManagerForExactEffect(request) },
            coalescingKey = AndroidPlatformDirectRecoveryWorkManagerDeferralKey(
                AndroidPlatformDurableRecoveryWakeWorkIdentity.effectWorkName(request.effectID),
            ),
            onCapacityOverflow = ::armWorkManagerForAllNativeEffects,
        )
        // This is a best-effort same-process observer. The persisted A/B and WorkManager writes
        // above are already confirmed and remain the recovery authority if local scheduling fails.
        runCatching { localDeadlineArmPort.arm(request) }
    }

    override fun armAllNativeEffects() {
        directRecoveryDeferral.runOrDefer(
            immediate = { armWorkManagerForAllNativeEffects() },
            deferred = ::armWorkManagerForAllNativeEffects,
            coalescingKey = AndroidPlatformDirectRecoveryWorkManagerDeferralKey(
                AndroidPlatformDurableRecoveryWakeWorkIdentity.OWNER_FREE_WORK_NAME,
            ),
            onCapacityOverflow = ::armWorkManagerForAllNativeEffects,
        )
    }

    override fun armRetainedNativeEffects() {
        directRecoveryDeferral.runOrDefer(
            immediate = { armWorkManagerForRetainedNativeEffects() },
            deferred = ::armWorkManagerForRetainedNativeEffects,
            coalescingKey = AndroidPlatformDirectRecoveryWorkManagerDeferralKey(
                AndroidPlatformDurableRecoveryWakeWorkIdentity.OWNER_FREE_WORK_NAME,
            ),
            onCapacityOverflow = ::armWorkManagerForRetainedNativeEffects,
        )
    }

    override fun armDecisionCacheExpiry(
        request: AndroidPlatformDecisionCacheExpiryWakeArmRequest,
    ) {
        directRecoveryDeferral.runOrDefer(
            immediate = { armWorkManagerForDecisionCacheExpiry(request) },
            deferred = { armWorkManagerForDecisionCacheExpiry(request) },
            coalescingKey = AndroidPlatformDirectRecoveryWorkManagerDeferralKey(
                AndroidPlatformDurableRecoveryWakeWorkIdentity
                    .decisionCacheExpiryWorkName(request),
            ),
            onCapacityOverflow = ::armWorkManagerForAllNativeEffects,
        )
    }

    private fun armWorkManagerForExactEffect(
        request: AndroidPlatformDurableRecoveryWakeArmRequest,
    ) {
        armSafetyNet()
        enqueueExactEffect(request)
    }

    private fun enqueueExactEffect(request: AndroidPlatformDurableRecoveryWakeArmRequest) {
        enqueueAndConfirm(
            AndroidPlatformDurableRecoveryWakeWorkRequestFactory.exactEffect(request),
        )
    }

    private fun armWorkManagerForAllNativeEffects() {
        // If the immediate enqueue fails, the owner-free checkpoint retains a confirmed future wake.
        armSafetyNet()
        if (ownerFreeWakeConfirmed) return
        synchronized(ownerFreeWakeLock) {
            if (ownerFreeWakeConfirmed) return
            enqueueAndConfirm(AndroidPlatformDurableRecoveryWakeWorkRequestFactory.ownerFree())
            // One process graph needs at most one owner-free wake. Re-arming after that Work starts
            // a recovery-only Service would create a self-sustaining Service-retire/Work loop.
            // Exact-effect Work remains per-attempt and the periodic safety net stays persistent.
            ownerFreeWakeConfirmed = true
        }
    }

    private fun armWorkManagerForRetainedNativeEffects() {
        armSafetyNet()
        // KEEP preserves the Worker that may have created this process. A completed old Work is
        // replaced by WorkManager, so retained Authority still receives a fresh retry budget.
        enqueueAndConfirm(AndroidPlatformDurableRecoveryWakeWorkRequestFactory.retainedNativeEffects())
    }

    private fun armWorkManagerForDecisionCacheExpiry(
        request: AndroidPlatformDecisionCacheExpiryWakeArmRequest,
    ) {
        armSafetyNet()
        val nowUnixMs = clock()
        enqueueAndConfirm(
            AndroidPlatformDurableRecoveryWakeWorkRequestFactory.decisionCacheExpiry(
                request,
                nowUnixMs,
            ),
        )
    }

    private fun armSafetyNet() {
        if (safetyNetConfirmed) return
        synchronized(safetyNetLock) {
            if (safetyNetConfirmed) return
            enqueueAndConfirm(AndroidPlatformDurableRecoveryWakeWorkRequestFactory.safetyNet())
            // The periodic request uses KEEP and survives this process. Once WorkManager confirms
            // it, repeating the same database enqueue before every exact wake adds latency but no
            // additional recovery authority. A failed confirmation never reaches this assignment.
            safetyNetConfirmed = true
        }
    }

    private fun enqueueAndConfirm(request: AndroidPlatformDurableRecoveryWakeWorkSpec) {
        workPort.enqueue(request).await()
    }
}

private class AndroidWorkManagerDurableRecoveryWakeWorkPort(
    context: Context,
    private val workManager: WorkManager = WorkManager.getInstance(context.applicationContext),
    private val awaitOperation: (Operation) -> Unit = ::awaitWorkManagerOperation,
) : AndroidPlatformDurableRecoveryWakeWorkPort {
    override fun enqueue(
        request: AndroidPlatformDurableRecoveryWakeWorkSpec,
    ): AndroidPlatformDurableRecoveryWakeWorkConfirmation {
        val operation = when (request) {
            is AndroidPlatformDurableRecoveryWakeWorkSpec.OneTime ->
                workManager.enqueueUniqueWork(
                    request.uniqueWorkName,
                    request.existingWorkPolicy,
                    request.toWorkRequest(),
                )
            is AndroidPlatformDurableRecoveryWakeWorkSpec.Periodic ->
                workManager.enqueueUniquePeriodicWork(
                    request.uniqueWorkName,
                    request.existingWorkPolicy,
                    request.toWorkRequest(),
                )
        }
        return AndroidPlatformDurableRecoveryWakeWorkConfirmation {
            awaitOperation(operation)
        }
    }

    private fun AndroidPlatformDurableRecoveryWakeWorkSpec.OneTime.toWorkRequest():
        OneTimeWorkRequest {
        val builder = OneTimeWorkRequest.Builder(
            AndroidPlatformDurableRecoveryWakeWorker::class.java,
        )
            .setInputData(inputData)
            .setBackoffCriteria(
                BackoffPolicy.EXPONENTIAL,
                backoffDelayMs,
                TimeUnit.MILLISECONDS,
            )
            .setInitialDelay(initialDelayMs, TimeUnit.MILLISECONDS)
        if (
            AndroidPlatformDurableRecoveryWakeExpeditedPolicy.shouldSetExpedited(
                this,
                Build.VERSION.SDK_INT,
            )
        ) {
            builder.setExpedited(OutOfQuotaPolicy.RUN_AS_NON_EXPEDITED_WORK_REQUEST)
        }
        tags.forEach(builder::addTag)
        return builder.build()
    }

    private fun AndroidPlatformDurableRecoveryWakeWorkSpec.Periodic.toWorkRequest():
        PeriodicWorkRequest {
        val builder = PeriodicWorkRequest.Builder(
            AndroidPlatformDurableRecoveryWakeWorker::class.java,
            repeatIntervalMs,
            TimeUnit.MILLISECONDS,
        )
            .setInputData(inputData)
            .setBackoffCriteria(
                BackoffPolicy.EXPONENTIAL,
                backoffDelayMs,
                TimeUnit.MILLISECONDS,
            )
            .setInitialDelay(initialDelayMs, TimeUnit.MILLISECONDS)
        tags.forEach(builder::addTag)
        return builder.build()
    }
}

private fun awaitWorkManagerOperation(operation: Operation) {
    // WorkManager completes this Future exceptionally for an unsuccessful enqueue. A normal return
    // is the public confirmation contract; comparing its restricted internal sentinel is unnecessary.
    operation.result.get(WORK_MANAGER_OPERATION_TIMEOUT_SECONDS, TimeUnit.SECONDS)
}

private const val WORK_MANAGER_OPERATION_TIMEOUT_SECONDS = 10L

internal enum class AndroidPlatformDurableRecoveryWakeFailureDisposition {
    Retry,
    PermanentFailure,
    Rethrow,
}

/** Bounded classification for Worker failures; durable Authority remains available to later scans. */
internal object AndroidPlatformDurableRecoveryWakeFailurePolicy {
    private const val MAX_RUNS = 5

    fun decide(
        failure: Throwable,
        runAttemptCount: Int,
    ): AndroidPlatformDurableRecoveryWakeFailureDisposition {
        require(runAttemptCount >= 0) { "durable recovery run attempt must be non-negative" }
        return when (failure) {
            is Error -> AndroidPlatformDurableRecoveryWakeFailureDisposition.Rethrow
            is SecurityException,
            is IllegalArgumentException,
            -> AndroidPlatformDurableRecoveryWakeFailureDisposition.PermanentFailure
            else -> decideRetryable(runAttemptCount)
        }
    }

    fun decideRetryable(
        runAttemptCount: Int,
    ): AndroidPlatformDurableRecoveryWakeFailureDisposition {
        require(runAttemptCount >= 0) { "durable recovery run attempt must be non-negative" }
        return if (runAttemptCount < MAX_RUNS - 1) {
            AndroidPlatformDurableRecoveryWakeFailureDisposition.Retry
        } else {
            AndroidPlatformDurableRecoveryWakeFailureDisposition.PermanentFailure
        }
    }
}

/**
 * Bounded Worker that transfers native recovery to the foreground Service boundary.
 *
 * An exact wake remains active while this process owns its unexpired claim so JobScheduler has an
 * executing persistent obligation to restart after process death. A recoverable target launches
 * the authority-free recovery Service and retires only after framework foreground, exact Service-
 * generation admission, composition acquisition, and the first actor recovery step are
 * acknowledged. It then waits for one request-fenced recovery pass and retires only after a fresh
 * Authority read proves the target terminal or absent. The Worker never cold-builds the native
 * process graph, receives a dispatch token, invokes native, or commits Host state directly.
 */
class AndroidPlatformDurableRecoveryWakeWorker(
    appContext: Context,
    parameters: WorkerParameters,
) : Worker(appContext, parameters) {
    override fun doWork(): Result {
        val decoded = try {
            AndroidPlatformDurableRecoveryWakeDataContract.decode(inputData.keyValueMap)
        } catch (failure: Throwable) {
            return resultForFailure("input decode", failure)
        }
        val target = when (decoded) {
            is AndroidPlatformDurableRecoveryWakeTargetDecodeResult.Valid -> decoded.target
            is AndroidPlatformDurableRecoveryWakeTargetDecodeResult.DecisionCacheExpiry -> {
                return reconcileDecisionCacheExpiry(decoded.target)
            }
            is AndroidPlatformDurableRecoveryWakeTargetDecodeResult.Invalid -> return Result.failure()
        }
        AndroidPlatformDurableRecoveryWakeDiagnostics.reportSafely(
            AndroidPlatformDurableRecoveryWakeInvocation(
                recordedUnixMs = System.currentTimeMillis(),
                processID = android.os.Process.myPid(),
                workUUID = id.toString(),
                runAttemptCount = runAttemptCount,
                tags = tags.toSet(),
                target = target,
            ),
        )
        return try {
            if (target is AndroidPlatformDurableRecoveryWakeTarget.ExactEffect) {
                AndroidNetpilotPlatformStateProcessRuntime.acquiredOrNull()?.let { composition ->
                    when (awaitLiveProcessExactWakeDecision(target, composition)) {
                        AndroidPlatformLiveRecoveryWakeDecision.Converged -> return Result.success()
                        AndroidPlatformLiveRecoveryWakeDecision.InvalidTarget -> return Result.failure()
                        AndroidPlatformLiveRecoveryWakeDecision.Recover -> Unit
                        AndroidPlatformLiveRecoveryWakeDecision.YieldToLiveProcess ->
                            error("live durable recovery wait returned an intermediate decision")
                    }
                }
            }
            if (target == AndroidPlatformDurableRecoveryWakeTarget.AllNativeEffects) {
                AndroidNetpilotPlatformStateProcessRuntime.acquiredOrNull()?.let { composition ->
                    if (AndroidPlatformDurableRecoveryWakePolicy.allNativeRetriesDeferred(
                            composition.repository.snapshotAuthority().durableRecoveryObligations(), System.currentTimeMillis()
                        )) return retryOrFail("retained native retry is cooling down")
                    val proofStore = composition.nativeRuntimeProofStore
                    if (proofStore != null && AndroidPlatformCompletedOwnerFreeWakePreflight.converged(
                            currentProcessEpoch = composition.nativeRuntimeProcessEpoch,
                            readAuthority = composition.repository::snapshotAuthority,
                            readRuntime = proofStore::readRuntime,
                        )
                    ) return Result.success()
                }
            }
            transferRecoveryToForegroundService(target)
        } catch (failure: Throwable) {
            resultForFailure("foreground transfer", failure)
        }
    }

    private fun transferRecoveryToForegroundService(
        target: AndroidPlatformDurableRecoveryWakeTarget,
    ): Result {
        val client = AndroidDurableRecoveryForegroundTakeoverClient(
            launcher = AndroidDurableRecoveryForegroundTakeoverLauncher { request ->
                val intent = AndroidPlatformNativeServiceIntentCodec.createRecovery(
                    applicationContext,
                    request.generation,
                )
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                    applicationContext.startForegroundService(intent)
                } else {
                    applicationContext.startService(intent)
                }
            },
            timeoutNanos = TimeUnit.SECONDS.toNanos(
                DURABLE_RECOVERY_FOREGROUND_TAKEOVER_TIMEOUT_SECONDS,
            ),
        )
        val session = client.launchAndAwaitAcknowledgementSession()
        return when (session.outcome) {
            is AndroidDurableRecoveryForegroundTakeoverOutcome.Acknowledged -> {
                when (
                    client.awaitRecoveryPass(
                        session,
                        TimeUnit.SECONDS.toNanos(
                            DURABLE_RECOVERY_FOREGROUND_PASS_TIMEOUT_SECONDS,
                        ),
                    )
                ) {
                    is AndroidDurableRecoveryForegroundPassOutcome.Completed ->
                        resultAfterRecoveryPass(target)
                    is AndroidDurableRecoveryForegroundPassOutcome.FailedOutcomeUnknown ->
                        retryOrFail("foreground recovery pass failed outcome-unknown")
                    is AndroidDurableRecoveryForegroundPassOutcome.TimedOut ->
                        retryOrFail("foreground recovery pass timed out")
                    is AndroidDurableRecoveryForegroundPassOutcome.Interrupted ->
                        retryOrFail("foreground recovery pass was interrupted")
                }
            }
            is AndroidDurableRecoveryForegroundTakeoverOutcome.TimedOut ->
                retryOrFail("foreground takeover timed out")
            is AndroidDurableRecoveryForegroundTakeoverOutcome.Interrupted ->
                retryOrFail("foreground takeover was interrupted")
        }
    }

    private fun resultAfterRecoveryPass(
        target: AndroidPlatformDurableRecoveryWakeTarget,
    ): Result {
        val composition = AndroidNetpilotPlatformStateProcessRuntime.acquiredOrNull()
            ?: return retryOrFail("foreground recovery pass lost its live process composition")
        val obligations = composition.repository
            .snapshotAuthority()
            .durableRecoveryObligations()
        return when (AndroidPlatformDurableRecoveryWakePostPassPolicy.decide(target, obligations)) {
            AndroidPlatformDurableRecoveryWakePostPassDecision.Converged -> Result.success()
            AndroidPlatformDurableRecoveryWakePostPassDecision.Retry ->
                retryOrFail("foreground recovery pass retained a native obligation")
            AndroidPlatformDurableRecoveryWakePostPassDecision.InvalidTarget -> Result.failure()
        }
    }

    private fun reconcileDecisionCacheExpiry(
        target: AndroidPlatformDecisionCacheExpiryWakeTarget,
    ): Result = try {
        val composition = AndroidNetpilotPlatformStateProcessRuntime.acquire(applicationContext)
        when (composition.reconcileDecisionCacheExpiry(target).disposition) {
            AndroidDecisionCacheExpiryReconcileDisposition.Converged -> Result.success()
            AndroidDecisionCacheExpiryReconcileDisposition.Retry ->
                retryOrFail("decision-cache reconciliation requested retry")
        }
    } catch (failure: Throwable) {
        resultForFailure("decision-cache reconciliation", failure)
    }

    private fun resultForFailure(
        scope: String,
        failure: Throwable,
    ): Result {
        if (failure is InterruptedException) {
            Thread.currentThread().interrupt()
        }
        val disposition = AndroidPlatformDurableRecoveryWakeFailurePolicy.decide(
            failure,
            runAttemptCount,
        )
        val failureType = failure.javaClass.name
        return when (disposition) {
            AndroidPlatformDurableRecoveryWakeFailureDisposition.Retry -> {
                NetpilotLog.w(
                    DURABLE_RECOVERY_WAKE_WORKER_TAG,
                    "$scope failed; retrying attempt=$runAttemptCount type=$failureType",
                )
                Result.retry()
            }
            AndroidPlatformDurableRecoveryWakeFailureDisposition.PermanentFailure -> {
                NetpilotLog.e(
                    DURABLE_RECOVERY_WAKE_WORKER_TAG,
                    "$scope failed permanently attempt=$runAttemptCount type=$failureType",
                )
                Result.failure()
            }
            AndroidPlatformDurableRecoveryWakeFailureDisposition.Rethrow -> throw failure
        }
    }

    private fun retryOrFail(scope: String): Result =
        when (
            AndroidPlatformDurableRecoveryWakeFailurePolicy.decideRetryable(runAttemptCount)
        ) {
            AndroidPlatformDurableRecoveryWakeFailureDisposition.Retry -> {
                NetpilotLog.w(
                    DURABLE_RECOVERY_WAKE_WORKER_TAG,
                    "$scope; retrying attempt=$runAttemptCount",
                )
                Result.retry()
            }
            AndroidPlatformDurableRecoveryWakeFailureDisposition.PermanentFailure -> {
                NetpilotLog.e(
                    DURABLE_RECOVERY_WAKE_WORKER_TAG,
                    "$scope; retry budget exhausted attempt=$runAttemptCount",
                )
                Result.failure()
            }
            AndroidPlatformDurableRecoveryWakeFailureDisposition.Rethrow ->
                error("retry-only durable recovery policy returned Rethrow")
        }

    private fun awaitLiveProcessExactWakeDecision(
        target: AndroidPlatformDurableRecoveryWakeTarget.ExactEffect,
        composition: AndroidPlatformStateProcessComposition,
    ): AndroidPlatformLiveRecoveryWakeDecision = AndroidPlatformLiveRecoveryWakeCoordinator(
        observeDecision = { liveProcessExactWakeDecision(target, composition) },
        clock = System::currentTimeMillis,
        pause = Thread::sleep,
    ).await(target)

    private fun liveProcessExactWakeDecision(
        target: AndroidPlatformDurableRecoveryWakeTarget.ExactEffect,
        composition: AndroidPlatformStateProcessComposition,
    ): AndroidPlatformLiveRecoveryWakeDecision {
        val leaseOwner = composition.nativeRuntimeProcessEpoch?.leaseOwner()
            ?: return AndroidPlatformLiveRecoveryWakeDecision.Recover
        val obligations = try {
            composition.repository.snapshotAuthority().durableRecoveryObligations()
        } catch (failure: Exception) {
            NetpilotLog.w(
                DURABLE_RECOVERY_WAKE_WORKER_TAG,
                "live Authority observation failed; transferring recovery type=${failure.javaClass.name}",
            )
            return AndroidPlatformLiveRecoveryWakeDecision.Recover
        }
        return AndroidPlatformLiveRecoveryWakePolicy.decide(
            target = target,
            obligations = obligations,
            currentLeaseOwner = leaseOwner,
            nowUnixMs = System.currentTimeMillis(),
            runAttemptCount = runAttemptCount,
        )
    }

}

internal fun AndroidPlatformStateAuthority.durableRecoveryObligations():
    List<AndroidPlatformDurableRecoveryObligation> = host.effectHistories.values
    .flatten()
    .map { effect ->
        AndroidPlatformDurableRecoveryObligation(
            effectID = effect.effectID,
            kind = effect.kind,
            state = effect.state,
            attempt = effect.attempt,
            retryNotBeforeUnixMs = effect.nativeRetryNotBefore(),
            leaseOwner = effect.leaseOwner,
            leaseUntilUnixMs = effect.leaseUntilUnixMs,
        )
    }

private const val DURABLE_RECOVERY_FOREGROUND_TAKEOVER_TIMEOUT_SECONDS = 30L
private const val DURABLE_RECOVERY_FOREGROUND_PASS_TIMEOUT_SECONDS = 60L
private const val DURABLE_RECOVERY_WAKE_WORKER_TAG = "DurableRecoveryWake"

private fun requireValidDecisionCacheExpiryProfile(profileID: String) {
    require(
        profileID.isNotBlank() &&
            profileID == profileID.trim() &&
            profileID.length <= 256 &&
            profileID.none(Char::isISOControl),
    ) { "decision-cache expiry profile ID is invalid" }
}

private fun requireValidDecisionCacheExpiryCursor(cursor: AndroidTunnelSessionCursor) {
    require(DECISION_CACHE_EXPIRY_SESSION_TOKEN.matches(cursor.ref.token)) {
        "decision-cache expiry session token is invalid"
    }
    require(cursor.ref.token != ZERO_DECISION_CACHE_EXPIRY_SESSION_TOKEN) {
        "decision-cache expiry session token is zero"
    }
    require(cursor.ref.generation > 0) { "decision-cache expiry session generation is invalid" }
    require(cursor.revision > 0) { "decision-cache expiry session revision is invalid" }
    require(cursor.updatedUnixMs > 0) { "decision-cache expiry session timestamp is invalid" }
}

private val DECISION_CACHE_EXPIRY_SESSION_TOKEN = Regex("[0-9a-f]{64}")
private val ZERO_DECISION_CACHE_EXPIRY_SESSION_TOKEN = "0".repeat(64)
