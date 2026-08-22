package app.netpilot.android

/** Durable outbox effect kinds. No kind performs work inside the state transaction. */
internal enum class AndroidHostCommandEffectKind(val wireValue: String) {
    PrepareStartArtifact("prepare_start_artifact"),
    PrepareTunnelPreferencesArtifact("prepare_tunnel_preferences_artifact"),
    RequestVpnPermission("request_vpn_permission"),
    StartNativeTunnel("start_native_tunnel"),
    ReloadNativeTunnel("reload_native_tunnel"),
    RollbackNativeTunnel("rollback_native_tunnel"),
    StopNativeTunnel("stop_native_tunnel"),
    CleanupSupersededTunnel("cleanup_superseded_tunnel"),
    PublishNotification("publish_notification"),
}

internal enum class AndroidHostCommandEffectState(
    val wireValue: String,
    val terminal: Boolean,
) {
    Ready("ready", false),
    Claimed("claimed", false),
    Unknown("unknown", false),
    Succeeded("succeeded", true),
    FailedTerminal("failed_terminal", true),
    Cancelled("cancelled", true),
}

/** Host effects and lifecycle ownership bind the same exact immutable descriptor. */
internal typealias AndroidHostCommandEffectArtifact = AndroidTunnelArtifactDescriptor

/** Stable audit summary persisted with Unknown, terminal, and negatively reconciled Ready rows. */
internal data class AndroidHostCommandEffectProofRecord(
    val proofID: String,
    val outcome: AndroidHostCommandEffectProofOutcome,
    val observedUnixMs: Long,
    /** SHA-256 of the complete canonical claim; the full capability is never duplicated in the row. */
    val claimFingerprint: String,
    /** Canonical digest of the transient native Store fence used by the settling Host CAS. */
    val nativeRuntimeFenceFingerprint: String?,
    val externalWitnessID: String,
    val nativeOwnerObservation: AndroidHostCommandNativeOwnerObservation?,
    val permissionGranted: Boolean?,
    val desiredArtifact: AndroidHostCommandEffectArtifact?,
    val cleanupTarget: AndroidTunnelSessionCursor?,
    val detail: String?,
)

/**
 * Storage-neutral durable outbox row.
 *
 * Lease fields are retained after Unknown/terminal settlement as provenance for the proof that
 * settled the last claim. Ready rows have no lease; [attempt] still records prior resolved claims.
 */
internal data class AndroidHostCommandEffect(
    val effectID: String,
    val ordinal: Long,
    val commandRef: AndroidHostCommandRef,
    val kind: AndroidHostCommandEffectKind,
    val state: AndroidHostCommandEffectState,
    val attempt: Long,
    val leaseOwner: String?,
    val leaseUntilUnixMs: Long?,
    val targetSession: AndroidTunnelSessionCursor?,
    val desiredSession: AndroidTunnelSessionCursor?,
    /** Content the command intends to materialize or install. */
    val desiredArtifact: AndroidHostCommandEffectArtifact?,
    /** Content still owned by the currently applied native session while this effect is pending. */
    val appliedArtifact: AndroidHostCommandEffectArtifact?,
    val cleanupTarget: AndroidTunnelSessionCursor?,
    val createdUnixMs: Long,
    val updatedUnixMs: Long,
    val terminalUnixMs: Long?,
    val detail: String?,
    val lastProof: AndroidHostCommandEffectProofRecord?,
)

/** Immutable claim capability copied into every completion or reconciliation proof. */
internal data class AndroidHostCommandEffectClaim(
    val effectID: String,
    val ordinal: Long,
    val commandRef: AndroidHostCommandRef,
    val kind: AndroidHostCommandEffectKind,
    val attempt: Long,
    val leaseOwner: String,
    val leaseUntilUnixMs: Long,
    val targetSession: AndroidTunnelSessionCursor?,
    val desiredSession: AndroidTunnelSessionCursor?,
    val desiredArtifact: AndroidHostCommandEffectArtifact?,
    val appliedArtifact: AndroidHostCommandEffectArtifact?,
    val cleanupTarget: AndroidTunnelSessionCursor?,
)

internal data class AndroidHostCommandEffectClaimResult(
    val effect: AndroidHostCommandEffect,
    val claim: AndroidHostCommandEffectClaim,
)

internal data class AndroidHostCommandEffectSequencePlan(
    val ordinal: Long,
    val nextEffect: AndroidHostCommandEffect,
    val artifactReferences: AndroidHostCommandArtifactReferencePlan,
)

/** Durable references to retain before an effect is claimed. */
internal data class AndroidHostCommandArtifactReferencePlan(
    val retainDesired: AndroidHostCommandEffectArtifact?,
    val retainApplied: AndroidHostCommandEffectArtifact?,
)

internal enum class AndroidHostCommandArtifactSessionDirective {
    Unchanged,
    MaterializeDesired,
    PromoteDesired,
    RestoreApplied,
    RequireStoppedCleanup,
    ReleaseApplied,
}

/**
 * Content-addressed artifact ownership delta emitted with a proof settlement.
 *
 * A Store may garbage-collect a released candidate only after proving no other durable row retains
 * that hash. A native success promotes desired to applied; cleanup proof releases old applied.
 */
internal data class AndroidHostCommandArtifactSettlementPlan(
    val sessionDirective: AndroidHostCommandArtifactSessionDirective =
        AndroidHostCommandArtifactSessionDirective.Unchanged,
    val materializedDesired: AndroidHostCommandEffectArtifact? = null,
    val promotedApplied: AndroidHostCommandEffectArtifact? = null,
    /** Exact desired/applied references expected after the lifecycle ledger applies this delta. */
    val finalDesired: AndroidHostCommandEffectArtifact? = null,
    val finalApplied: AndroidHostCommandEffectArtifact? = null,
    val retainDesired: AndroidHostCommandEffectArtifact? = null,
    val retainApplied: AndroidHostCommandEffectArtifact? = null,
    val releaseDesiredCandidate: AndroidHostCommandEffectArtifact? = null,
    val releaseAppliedCandidate: AndroidHostCommandEffectArtifact? = null,
)

internal data class AndroidHostCommandEffectSettlement(
    val effect: AndroidHostCommandEffect,
    val artifacts: AndroidHostCommandArtifactSettlementPlan,
)

internal enum class AndroidHostCommandEffectProofOutcome(val wireValue: String) {
    Succeeded("succeeded"),
    FailedTerminal("failed_terminal"),
    Unknown("unknown"),
    NotApplied("not_applied"),
    RuntimeLost("runtime_lost"),
    Cancelled("cancelled"),
}

/** Minimal native ownership fact observed with terminal failure; never inferred from detail text. */
internal enum class AndroidHostCommandNativeOwnerObservation(val wireValue: String) {
    DesiredOwnerNotApplied("desired_owner_not_applied"),
    PreviousOwnerRetained("previous_owner_retained"),
    FailedDesiredOwnerRetained("failed_desired_owner_retained"),
    /** A proof-bound cold recovery failed while the stable native resource vector stayed empty. */
    RuntimeRecoveryOwnerAbsent("runtime_recovery_owner_absent"),
    CleanupOwnerRetained("cleanup_owner_retained"),
}

/**
 * Proof is an exact claim-bound witness, not a presentation result.
 *
 * Native start/reload success carries both artifact and native owner. Cleanup/stop success carries
 * the exact cleanup target. Prepare success carries the newly produced artifact. Permission success
 * carries the framework decision. Notification success carries an external witness ID.
 */
internal data class AndroidHostCommandEffectProof(
    val proofID: String,
    val claim: AndroidHostCommandEffectClaim,
    val outcome: AndroidHostCommandEffectProofOutcome,
    val observedUnixMs: Long,
    val nativeOwnerObservation: AndroidHostCommandNativeOwnerObservation? = null,
    val desiredArtifact: AndroidHostCommandEffectArtifact? = null,
    val cleanupTarget: AndroidTunnelSessionCursor? = null,
    val permissionGranted: Boolean? = null,
    val externalWitnessID: String? = null,
    val detail: String? = null,
    /**
     * Transient linearization fence. Only its fingerprint is retained in [AndroidHostCommandEffect].
     * The complete value is consumed by the SQLite transaction that settles this proof.
     */
    val nativeRuntimeFence: AndroidPlatformNativeRuntimeCommitFence? = null,
) {
    /** Current owner absence can settle an interrupted user Start with its original receipt. */
    fun confirmsInterruptedStart(): Boolean =
        outcome == AndroidHostCommandEffectProofOutcome.FailedTerminal &&
            nativeOwnerObservation == AndroidHostCommandNativeOwnerObservation.DesiredOwnerNotApplied &&
            nativeRuntimeFence?.confirmsInterruptedStart(claim.kind, claim.commandRef.operation) == true
}

internal class AndroidHostCommandEffectPolicyException(message: String) : IllegalStateException(message)
