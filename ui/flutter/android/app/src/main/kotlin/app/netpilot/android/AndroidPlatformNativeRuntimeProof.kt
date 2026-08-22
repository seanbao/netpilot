package app.netpilot.android

import java.nio.charset.StandardCharsets

/** Process-lifetime identity; a service generation is meaningful only inside this exact epoch. */
internal data class AndroidPlatformNativeRuntimeProcessEpoch(
    val value: String,
) {
    init {
        require(PROCESS_EPOCH_PATTERN.matches(value)) {
            "native runtime process epoch is not canonical"
        }
    }

    fun leaseOwner(): String = "$PROCESS_LEASE_OWNER_PREFIX$value"

    companion object {
        fun fromLeaseOwner(value: String): AndroidPlatformNativeRuntimeProcessEpoch {
            require(value.startsWith(PROCESS_LEASE_OWNER_PREFIX)) {
                "native runtime lease owner has the wrong domain"
            }
            return AndroidPlatformNativeRuntimeProcessEpoch(
                value.removePrefix(PROCESS_LEASE_OWNER_PREFIX),
            ).also { epoch ->
                require(epoch.leaseOwner() == value) {
                    "native runtime lease owner is not canonical"
                }
            }
        }
    }
}

/** Exact live Service identity sampled on both sides of one resource-vector read. */
internal data class AndroidPlatformNativeRuntimeServiceIdentity(
    val processEpoch: AndroidPlatformNativeRuntimeProcessEpoch,
    val serviceGeneration: Long,
) {
    init {
        require(serviceGeneration > 0) { "native runtime service generation must be positive" }
    }
}

/**
 * Immutable key for one native runtime receipt.
 *
 * The complete claim fingerprint binds every cursor and artifact dimension. Neither an effect ID
 * nor a Service generation alone is sufficient to look up outcome evidence.
 */
internal data class AndroidPlatformNativeRuntimeReceiptKey(
    val effectID: String,
    val attempt: Long,
    val claimFingerprint: String,
    val kind: AndroidHostCommandEffectKind,
    val processEpoch: AndroidPlatformNativeRuntimeProcessEpoch,
    val serviceGeneration: Long,
) {
    init {
        require(EFFECT_ID_PATTERN.matches(effectID)) {
            "native runtime receipt effect ID is not canonical"
        }
        require(attempt > 0) { "native runtime receipt attempt must be positive" }
        require(SHA256_PATTERN.matches(claimFingerprint)) {
            "native runtime receipt claim fingerprint is not canonical"
        }
        require(kind in NATIVE_EFFECT_KINDS) {
            "native runtime receipt kind is not native"
        }
        require(serviceGeneration >= 0) {
            "native runtime receipt service generation is negative"
        }
    }

    companion object {
        fun forClaim(
            claim: AndroidHostCommandEffectClaim,
            processEpoch: AndroidPlatformNativeRuntimeProcessEpoch,
            serviceGeneration: Long,
        ): AndroidPlatformNativeRuntimeReceiptKey {
            require(serviceGeneration > 0) {
                "service-dispatch receipt generation must be positive"
            }
            require(claim.leaseOwner == processEpoch.leaseOwner()) {
                "native runtime receipt epoch differs from its claim lease owner"
            }
            return AndroidPlatformNativeRuntimeReceiptKey(
                effectID = claim.effectID,
                attempt = claim.attempt,
                claimFingerprint = AndroidHostCommandEffectPolicy.claimFingerprint(claim),
                kind = claim.kind,
                processEpoch = processEpoch,
                serviceGeneration = serviceGeneration,
            )
        }
    }
}

/** Write-ahead and terminal phases owned by the native runtime boundary. */
internal enum class AndroidPlatformNativeRuntimeReceiptPhase(val wireValue: String) {
    Registered("registered"),
    Dispatching("dispatching"),
    Succeeded("succeeded"),
    Failed("failed"),
    NotObserved("not_observed"),
    Unknown("unknown"),
    RuntimeLost("runtime_lost"),
}

internal enum class AndroidPlatformNativeRuntimeReceiptOrigin(val wireValue: String) {
    ServiceDispatch("service_dispatch"),
    SealedBeforeDispatch("sealed_before_dispatch"),
}

/**
 * Claim-bound native receipt. This is historical execution evidence, not proof that its owner is
 * still live; the mapping policy always checks a separate stable resource snapshot.
 */
internal data class AndroidPlatformNativeRuntimeReceipt(
    val key: AndroidPlatformNativeRuntimeReceiptKey,
    val phase: AndroidPlatformNativeRuntimeReceiptPhase,
    val origin: AndroidPlatformNativeRuntimeReceiptOrigin =
        AndroidPlatformNativeRuntimeReceiptOrigin.ServiceDispatch,
    val resourceRevision: Long,
    val recordedUnixMs: Long,
    val externalWitnessID: String,
    val outcomeOwner: AndroidTunnelArtifactOwner? = null,
    val detail: String? = null,
    /** Immutable marker proving this attempt was authorized from one prior RuntimeLost claim. */
    val recoveryAuthorizationFingerprint: String? = null,
) {
    init {
        require(resourceRevision > 0) {
            "native runtime receipt resource revision must be positive"
        }
        require(recordedUnixMs > 0) { "native runtime receipt time must be positive" }
        requireWitness(externalWitnessID, "native runtime receipt witness")
        outcomeOwner?.let { owner ->
            require(recordedUnixMs >= owner.sessionCursor.updatedUnixMs) {
                "native runtime receipt predates its observed owner"
            }
        }
        recoveryAuthorizationFingerprint?.let { fingerprint ->
            require(SHA256_PATTERN.matches(fingerprint)) {
                "native runtime recovery authorization fingerprint is not canonical"
            }
            require(
                key.kind == AndroidHostCommandEffectKind.ReloadNativeTunnel ||
                    key.kind == AndroidHostCommandEffectKind.RollbackNativeTunnel,
            ) { "only native Reload or Rollback may carry recovery authorization" }
        }
        when (origin) {
            AndroidPlatformNativeRuntimeReceiptOrigin.ServiceDispatch ->
                require(key.serviceGeneration > 0) {
                    "service-dispatch receipt has no exact Service generation"
                }
            AndroidPlatformNativeRuntimeReceiptOrigin.SealedBeforeDispatch -> require(
                key.serviceGeneration == 0L &&
                    phase == AndroidPlatformNativeRuntimeReceiptPhase.NotObserved &&
                    outcomeOwner == null && detail == null &&
                    recoveryAuthorizationFingerprint == null,
            ) { "sealed-before-dispatch receipt contains Service execution evidence" }
        }
        when (phase) {
            AndroidPlatformNativeRuntimeReceiptPhase.Registered,
            AndroidPlatformNativeRuntimeReceiptPhase.Dispatching,
            -> {
                require(outcomeOwner == null) {
                    "pre-outcome native runtime receipt contains owner evidence"
                }
                require(detail == null) {
                    "pre-outcome native runtime receipt contains outcome detail"
                }
            }

            AndroidPlatformNativeRuntimeReceiptPhase.Succeeded,
            AndroidPlatformNativeRuntimeReceiptPhase.NotObserved,
            -> require(detail == null) {
                "successful or not-observed native runtime receipt contains failure detail"
            }

            AndroidPlatformNativeRuntimeReceiptPhase.Failed,
            AndroidPlatformNativeRuntimeReceiptPhase.Unknown,
            -> requireDetail(detail, "native runtime receipt detail")

            AndroidPlatformNativeRuntimeReceiptPhase.RuntimeLost -> {
                require(outcomeOwner == null) {
                    "runtime-lost receipt cannot claim a live owner"
                }
                requireDetail(detail, "native runtime receipt detail")
            }
        }
    }
}

/**
 * One fixed-size physical resource vector.
 *
 * Every resource carries its own complete owner. The vector deliberately has no Host session or
 * artifact-lifecycle fields, so a desired projection cannot be mistaken for live native proof.
 */
internal data class AndroidPlatformNativeRuntimeResourceVector(
    val lifecycleActive: Boolean,
    val foregroundReady: Boolean,
    val commandServerActive: Boolean,
    val commandOwner: AndroidTunnelArtifactOwner?,
    val runtimeMonitorActive: Boolean,
    val monitorOwner: AndroidTunnelArtifactOwner?,
    val tunOpen: Boolean,
    val tunOwner: AndroidTunnelArtifactOwner?,
    val networkMonitorRunning: Boolean,
    val networkRegistrationConfirmed: Boolean,
    val networkOwner: AndroidTunnelArtifactOwner?,
    val operationInFlight: Boolean,
    val poisoned: Boolean,
    val poisonDetail: String? = null,
) {
    init {
        require(!foregroundReady || lifecycleActive) {
            "foreground-ready native runtime has no active lifecycle"
        }
        require(commandOwner == null || commandServerActive) {
            "inactive command server contains owner evidence"
        }
        require(monitorOwner == null || runtimeMonitorActive) {
            "inactive runtime monitor contains owner evidence"
        }
        require(tunOwner == null || tunOpen) { "closed TUN contains owner evidence" }
        require(networkOwner == null || networkMonitorRunning) {
            "stopped network monitor contains owner evidence"
        }
        require(!networkRegistrationConfirmed || networkMonitorRunning) {
            "stopped network monitor claims a confirmed registration"
        }
        if (poisoned) {
            requireDetail(poisonDetail, "native runtime poison detail")
        } else {
            require(poisonDetail == null) {
                "observable native runtime contains a poison detail"
            }
        }
    }

    fun isCompletelyInactive(): Boolean =
        !lifecycleActive &&
            !foregroundReady &&
            !commandServerActive &&
            commandOwner == null &&
            !runtimeMonitorActive &&
            monitorOwner == null &&
            !tunOpen &&
            tunOwner == null &&
            !networkMonitorRunning &&
            !networkRegistrationConfirmed &&
            networkOwner == null &&
            !operationInFlight &&
            !poisoned &&
            poisonDetail == null

    companion object {
        fun noService(): AndroidPlatformNativeRuntimeResourceVector =
            AndroidPlatformNativeRuntimeResourceVector(
                lifecycleActive = false,
                foregroundReady = false,
                commandServerActive = false,
                commandOwner = null,
                runtimeMonitorActive = false,
                monitorOwner = null,
                tunOpen = false,
                tunOwner = null,
                networkMonitorRunning = false,
                networkRegistrationConfirmed = false,
                networkOwner = null,
                operationInFlight = false,
                poisoned = false,
            )
    }
}

/**
 * Double-read Service identity and resource revision around one resource-vector sample.
 *
 * Different identities or revisions are representable because they are observations of a real
 * race. They are never accepted as stable evidence by [AndroidPlatformNativeRuntimeProofPolicy].
 */
internal data class AndroidPlatformNativeRuntimeLiveSnapshot(
    val currentProcessEpoch: AndroidPlatformNativeRuntimeProcessEpoch,
    val serviceIdentityBefore: AndroidPlatformNativeRuntimeServiceIdentity?,
    val serviceIdentityAfter: AndroidPlatformNativeRuntimeServiceIdentity?,
    val resourceRevisionBefore: Long,
    val resourceRevisionAfter: Long,
    val resources: AndroidPlatformNativeRuntimeResourceVector,
    val observedUnixMs: Long,
    val externalWitnessID: String,
) {
    init {
        require(observedUnixMs > 0) { "native runtime snapshot time must be positive" }
        requireWitness(externalWitnessID, "native runtime snapshot witness")
        require(resourceRevisionBefore >= 0 && resourceRevisionAfter >= 0) {
            "native runtime snapshot revision is negative"
        }
        // The durable revision is global across Service generations and process epochs. A
        // detached runtime therefore legitimately has no Service identity while retaining a
        // positive tombstone revision; zero is reserved only for the first detached checkpoint.
        require(serviceIdentityBefore != null || resourceRevisionBefore % 2L == 0L) {
            "first detached native runtime revision is not stable"
        }
        require(serviceIdentityAfter != null || resourceRevisionAfter % 2L == 0L) {
            "second detached native runtime revision is not stable"
        }
        if (serviceIdentityBefore == null && serviceIdentityAfter == null) {
            require(resources.isCompletelyInactive()) {
                "absent native Service contains process-local resource evidence"
            }
        }
        listOfNotNull(
            resources.commandOwner,
            resources.monitorOwner,
            resources.tunOwner,
            resources.networkOwner,
        ).forEach { owner ->
            require(observedUnixMs >= owner.sessionCursor.updatedUnixMs) {
                "native runtime snapshot predates a resource owner"
            }
        }
    }
}

/** Narrow result consumed later by the generic outbox authoritative-observation adapter. */
internal sealed interface AndroidPlatformNativeRuntimeProofObservation {
    val externalWitnessID: String
    /** Exact SQLite validation fence; absent only for legacy pure-policy callers. */
    val commitFence: AndroidPlatformNativeRuntimeCommitFence?

    data class Applied(
        override val externalWitnessID: String,
        val observedOwner: AndroidTunnelArtifactOwner?,
        val releasedOwner: AndroidTunnelArtifactOwner? = null,
        override val commitFence: AndroidPlatformNativeRuntimeCommitFence? = null,
    ) : AndroidPlatformNativeRuntimeProofObservation {
        init {
            requireWitness(externalWitnessID, "native runtime applied witness")
        }
    }

    data class Failed(
        override val externalWitnessID: String,
        val detail: String,
        val observedOwner: AndroidTunnelArtifactOwner?,
        val nativeOwnerObservation: AndroidHostCommandNativeOwnerObservation,
        override val commitFence: AndroidPlatformNativeRuntimeCommitFence? = null,
    ) : AndroidPlatformNativeRuntimeProofObservation {
        init {
            requireWitness(externalWitnessID, "native runtime failure witness")
            requireDetail(detail, "native runtime failure detail")
        }
    }

    data class NotObserved(
        override val externalWitnessID: String,
        val observedOwner: AndroidTunnelArtifactOwner?,
        override val commitFence: AndroidPlatformNativeRuntimeCommitFence? = null,
    ) : AndroidPlatformNativeRuntimeProofObservation {
        init {
            requireWitness(externalWitnessID, "native runtime not-observed witness")
        }
    }

    data class RuntimeLost(
        override val externalWitnessID: String,
        val detail: String,
        val expectedOwnerBefore: AndroidTunnelArtifactOwner?,
        val desiredOwner: AndroidTunnelArtifactOwner?,
        override val commitFence: AndroidPlatformNativeRuntimeCommitFence? = null,
    ) : AndroidPlatformNativeRuntimeProofObservation {
        init {
            requireWitness(externalWitnessID, "native runtime lost witness")
            requireDetail(detail, "native runtime lost detail")
            require(expectedOwnerBefore != null || desiredOwner != null) {
                "runtime-lost observation omitted every expected owner"
            }
        }
    }

    data class Unknown(
        override val externalWitnessID: String,
        val detail: String,
        override val commitFence: AndroidPlatformNativeRuntimeCommitFence? = null,
    ) : AndroidPlatformNativeRuntimeProofObservation {
        init {
            requireWitness(externalWitnessID, "native runtime unknown witness")
            requireDetail(detail, "native runtime unknown detail")
        }
    }
}

/** Pure five-kind mapping from exact claim, receipt, and stable live resources to one narrow fact. */
internal object AndroidPlatformNativeRuntimeProofPolicy {
    fun observe(
        claim: AndroidHostCommandEffectClaim,
        rollbackPredecessorArtifact: AndroidTunnelArtifactDescriptor?,
        receipt: AndroidPlatformNativeRuntimeReceipt,
        live: AndroidPlatformNativeRuntimeLiveSnapshot,
        commitFence: AndroidPlatformNativeRuntimeCommitFence? = null,
        runtimeRecoveryAuthorized: Boolean = false,
    ): AndroidPlatformNativeRuntimeProofObservation {
        val expectation = runCatching {
            expectation(claim, rollbackPredecessorArtifact, runtimeRecoveryAuthorized)
        }.getOrElse { failure ->
            return unknown(
                live.externalWitnessID,
                "native claim shape is invalid: ${failure.message.orEmpty()}",
            )
        }
        if (!receipt.key.matches(claim)) {
            return unknown(live.externalWitnessID, "native receipt does not bind the exact claim")
        }
        if (
            runtimeRecoveryAuthorized !=
            (receipt.recoveryAuthorizationFingerprint != null)
        ) {
            return unknown(
                live.externalWitnessID,
                "native recovery marker and observation mode disagree",
            )
        }
        if (receipt.recordedUnixMs > live.observedUnixMs) {
            return unknown(live.externalWitnessID, "native receipt is newer than the live snapshot")
        }
        if (commitFence != null && !commitFence.matches(receipt)) {
            return unknown(
                live.externalWitnessID,
                "native commit fence does not bind the exact terminal receipt",
            )
        }

        val liveState = AndroidPlatformNativeRuntimeStableLiveStatePolicy.classify(live)
        if (liveState is AndroidPlatformNativeRuntimeStableLiveState.Unusable) {
            return unknown(live.externalWitnessID, liveState.detail)
        }
        if (commitFence != null && !commitFence.acceptsObservedOwner(liveState.ownerOrNull())) {
            return unknown(live.externalWitnessID, "the previous Start has no current owner-free checkpoint")
                .withCommitFence(commitFence)
        }
        if (
            liveState is AndroidPlatformNativeRuntimeStableLiveState.ServiceState &&
            receipt.origin == AndroidPlatformNativeRuntimeReceiptOrigin.ServiceDispatch
        ) {
            if (
                receipt.key.processEpoch != liveState.identity.processEpoch ||
                receipt.key.serviceGeneration != liveState.identity.serviceGeneration
            ) {
                if (liveState.owner != null) {
                    return unknown(
                        live.externalWitnessID,
                        "native receipt and live Service identity disagree",
                    )
                }
            } else if (receipt.resourceRevision > liveState.resourceRevision) {
                return unknown(
                    live.externalWitnessID,
                    "native receipt is newer than the stable resource vector",
                )
            }
        }
        if (
            liveState.hasNoOwner() &&
            receipt.key.processEpoch != live.currentProcessEpoch
        ) {
            return mapProcessBoundaryLost(expectation, receipt.externalWitnessID, liveState)
                .withCommitFence(commitFence)
        }

        return when (receipt.phase) {
            AndroidPlatformNativeRuntimeReceiptPhase.Registered -> unknown(
                receipt.externalWitnessID,
                "native receipt is registered but not dispatch-settled",
            )

            AndroidPlatformNativeRuntimeReceiptPhase.Dispatching -> unknown(
                receipt.externalWitnessID,
                "native receipt is still dispatching",
            )

            AndroidPlatformNativeRuntimeReceiptPhase.Unknown -> unknown(
                receipt.externalWitnessID,
                requireNotNull(receipt.detail),
            )

            AndroidPlatformNativeRuntimeReceiptPhase.Succeeded ->
                mapSucceeded(expectation, receipt, liveState)

            AndroidPlatformNativeRuntimeReceiptPhase.Failed ->
                mapFailed(expectation, receipt, liveState)

            AndroidPlatformNativeRuntimeReceiptPhase.NotObserved ->
                mapNotObserved(expectation, receipt, liveState)

            AndroidPlatformNativeRuntimeReceiptPhase.RuntimeLost ->
                mapRuntimeLost(expectation, receipt, liveState)
        }.withCommitFence(commitFence)
    }

    private fun AndroidPlatformNativeRuntimeCommitFence.matches(
        receipt: AndroidPlatformNativeRuntimeReceipt,
    ): Boolean =
        receipt.phase.terminal &&
            receiptKey == receipt.key &&
            receiptPhase == receipt.phase &&
            receiptRecordedUnixMs == receipt.recordedUnixMs &&
            externalWitnessID == receipt.externalWitnessID

    private fun AndroidPlatformNativeRuntimeProofObservation.withCommitFence(
        fence: AndroidPlatformNativeRuntimeCommitFence?,
    ): AndroidPlatformNativeRuntimeProofObservation = when (this) {
        is AndroidPlatformNativeRuntimeProofObservation.Applied -> copy(commitFence = fence)
        is AndroidPlatformNativeRuntimeProofObservation.Failed -> copy(commitFence = fence)
        is AndroidPlatformNativeRuntimeProofObservation.NotObserved -> copy(commitFence = fence)
        is AndroidPlatformNativeRuntimeProofObservation.RuntimeLost -> copy(commitFence = fence)
        is AndroidPlatformNativeRuntimeProofObservation.Unknown -> copy(commitFence = fence)
    }

    private fun mapSucceeded(
        expectation: NativeExpectation,
        receipt: AndroidPlatformNativeRuntimeReceipt,
        live: AndroidPlatformNativeRuntimeStableLiveState,
    ): AndroidPlatformNativeRuntimeProofObservation {
        if (receipt.outcomeOwner != expectation.successOwner) {
            return unknown(
                receipt.externalWitnessID,
                "native success receipt contains the wrong owner",
            )
        }
        return when (expectation.kind) {
            AndroidHostCommandEffectKind.StartNativeTunnel,
            AndroidHostCommandEffectKind.ReloadNativeTunnel,
            AndroidHostCommandEffectKind.RollbackNativeTunnel,
            -> when {
                live.ownerOrNull() == expectation.successOwner -> applied(
                    receipt.externalWitnessID,
                    requireNotNull(expectation.successOwner),
                )

                live.hasNoOwner() -> runtimeLost(receipt.externalWitnessID, expectation)
                else -> unknown(
                    receipt.externalWitnessID,
                    "native success is not present in the stable resource vector",
                )
            }

            AndroidHostCommandEffectKind.StopNativeTunnel -> if (live.hasNoOwner()) {
                applied(receipt.externalWitnessID, null, expectation.releasedOwner)
            } else {
                unknown(
                    receipt.externalWitnessID,
                    "native Stop success retained a live owner",
                )
            }

            AndroidHostCommandEffectKind.CleanupSupersededTunnel ->
                if (live.ownerOrNull() != expectation.releasedOwner) {
                    applied(
                        receipt.externalWitnessID,
                        live.ownerOrNull(),
                        expectation.releasedOwner,
                    )
                } else {
                    unknown(
                        receipt.externalWitnessID,
                        "native Cleanup success retained its released owner",
                    )
                }

            else -> error("non-native expectation escaped native proof policy")
        }
    }

    private fun mapFailed(
        expectation: NativeExpectation,
        receipt: AndroidPlatformNativeRuntimeReceipt,
        live: AndroidPlatformNativeRuntimeStableLiveState,
    ): AndroidPlatformNativeRuntimeProofObservation {
        if (receipt.outcomeOwner != expectation.failureOwner) {
            return unknown(
                receipt.externalWitnessID,
                "native failure receipt contains the wrong owner",
            )
        }
        return when (expectation.kind) {
            AndroidHostCommandEffectKind.StartNativeTunnel -> if (live.hasNoOwner()) {
                failed(expectation, receipt)
            } else {
                unknown(
                    receipt.externalWitnessID,
                    "failed native Start published an unexpected owner",
                )
            }

            AndroidHostCommandEffectKind.ReloadNativeTunnel,
            AndroidHostCommandEffectKind.RollbackNativeTunnel,
            -> when {
                live.ownerOrNull() == expectation.failureOwner -> failed(expectation, receipt)
                live.hasNoOwner() -> runtimeLost(receipt.externalWitnessID, expectation)
                else -> unknown(
                    receipt.externalWitnessID,
                    "native failure owner differs from the stable resource vector",
                )
            }

            AndroidHostCommandEffectKind.StopNativeTunnel -> when {
                live.ownerOrNull() == expectation.failureOwner -> failed(expectation, receipt)
                live.hasNoOwner() -> applied(
                    receipt.externalWitnessID,
                    null,
                    expectation.releasedOwner,
                )

                else -> unknown(
                    receipt.externalWitnessID,
                    "failed native Stop is followed by another live owner",
                )
            }

            AndroidHostCommandEffectKind.CleanupSupersededTunnel ->
                if (live.ownerOrNull() == expectation.failureOwner) {
                    failed(expectation, receipt)
                } else {
                    applied(
                        receipt.externalWitnessID,
                        live.ownerOrNull(),
                        expectation.releasedOwner,
                    )
                }

            else -> error("non-native expectation escaped native proof policy")
        }
    }

    private fun mapNotObserved(
        expectation: NativeExpectation,
        receipt: AndroidPlatformNativeRuntimeReceipt,
        live: AndroidPlatformNativeRuntimeStableLiveState,
    ): AndroidPlatformNativeRuntimeProofObservation {
        if (
            receipt.origin == AndroidPlatformNativeRuntimeReceiptOrigin.ServiceDispatch &&
            receipt.outcomeOwner != expectation.beforeOwner
        ) {
            return unknown(
                receipt.externalWitnessID,
                "not-observed native receipt contains the wrong baseline owner",
            )
        }
        return when (expectation.kind) {
            AndroidHostCommandEffectKind.StartNativeTunnel -> if (live.hasNoOwner()) {
                notObserved(receipt.externalWitnessID, null)
            } else {
                unknown(
                    receipt.externalWitnessID,
                    "not-observed native Start has a live owner",
                )
            }

            AndroidHostCommandEffectKind.ReloadNativeTunnel,
            AndroidHostCommandEffectKind.RollbackNativeTunnel,
            -> when {
                live.ownerOrNull() == expectation.beforeOwner -> notObserved(
                    receipt.externalWitnessID,
                    expectation.beforeOwner,
                )

                live.hasNoOwner() -> runtimeLost(receipt.externalWitnessID, expectation)
                else -> unknown(
                    receipt.externalWitnessID,
                    "not-observed native baseline owner has changed",
                )
            }

            AndroidHostCommandEffectKind.StopNativeTunnel -> when {
                live.ownerOrNull() == expectation.beforeOwner -> notObserved(
                    receipt.externalWitnessID,
                    expectation.beforeOwner,
                )

                live.hasNoOwner() -> applied(
                    receipt.externalWitnessID,
                    null,
                    expectation.releasedOwner,
                )

                else -> unknown(
                    receipt.externalWitnessID,
                    "not-observed native Stop baseline owner has changed",
                )
            }

            AndroidHostCommandEffectKind.CleanupSupersededTunnel ->
                if (live.ownerOrNull() == expectation.beforeOwner) {
                    notObserved(receipt.externalWitnessID, expectation.beforeOwner)
                } else {
                    applied(
                        receipt.externalWitnessID,
                        live.ownerOrNull(),
                        expectation.releasedOwner,
                    )
                }

            else -> error("non-native expectation escaped native proof policy")
        }
    }

    private fun mapRuntimeLost(
        expectation: NativeExpectation,
        receipt: AndroidPlatformNativeRuntimeReceipt,
        live: AndroidPlatformNativeRuntimeStableLiveState,
    ): AndroidPlatformNativeRuntimeProofObservation = when (expectation.kind) {
        AndroidHostCommandEffectKind.StartNativeTunnel,
        AndroidHostCommandEffectKind.ReloadNativeTunnel,
        AndroidHostCommandEffectKind.RollbackNativeTunnel,
        -> if (live.hasNoOwner()) {
            runtimeLost(receipt.externalWitnessID, expectation, requireNotNull(receipt.detail))
        } else {
            unknown(
                receipt.externalWitnessID,
                "runtime-lost receipt conflicts with a live native owner",
            )
        }

        AndroidHostCommandEffectKind.StopNativeTunnel -> if (live.hasNoOwner()) {
            applied(receipt.externalWitnessID, null, expectation.releasedOwner)
        } else {
            unknown(
                receipt.externalWitnessID,
                "runtime-lost Stop receipt conflicts with a live native owner",
            )
        }

        AndroidHostCommandEffectKind.CleanupSupersededTunnel ->
            if (live.ownerOrNull() != expectation.releasedOwner) {
                applied(
                    receipt.externalWitnessID,
                    live.ownerOrNull(),
                    expectation.releasedOwner,
                )
            } else {
                unknown(
                    receipt.externalWitnessID,
                    "runtime-lost Cleanup receipt retained its released owner",
                )
            }

        else -> error("non-native expectation escaped native proof policy")
    }

    private fun mapProcessBoundaryLost(
        expectation: NativeExpectation,
        witness: String,
        live: AndroidPlatformNativeRuntimeStableLiveState,
    ): AndroidPlatformNativeRuntimeProofObservation = when (expectation.kind) {
        AndroidHostCommandEffectKind.StartNativeTunnel,
        AndroidHostCommandEffectKind.ReloadNativeTunnel,
        AndroidHostCommandEffectKind.RollbackNativeTunnel,
        -> runtimeLost(
            witness,
            expectation,
            "native runtime owner was lost with its process epoch",
        )

        AndroidHostCommandEffectKind.StopNativeTunnel,
        AndroidHostCommandEffectKind.CleanupSupersededTunnel,
        -> applied(witness, live.ownerOrNull(), expectation.releasedOwner)

        else -> error("non-native expectation escaped native proof policy")
    }

    private fun expectation(
        claim: AndroidHostCommandEffectClaim,
        rollbackPredecessorArtifact: AndroidTunnelArtifactDescriptor?,
        runtimeRecoveryAuthorized: Boolean,
    ): NativeExpectation {
        require(claim.kind in NATIVE_EFFECT_KINDS) { "claim kind is not native" }
        require(
            !runtimeRecoveryAuthorized ||
                claim.kind in setOf(
                    AndroidHostCommandEffectKind.ReloadNativeTunnel,
                    AndroidHostCommandEffectKind.RollbackNativeTunnel,
                ),
        ) { "native runtime recovery authorization has the wrong effect kind" }
        return when (claim.kind) {
            AndroidHostCommandEffectKind.StartNativeTunnel -> {
                require(rollbackPredecessorArtifact == null)
                require(
                    claim.desiredSession != null &&
                        claim.desiredArtifact != null &&
                        claim.appliedArtifact == null &&
                        claim.cleanupTarget == null,
                ) { "native Start claim shape is invalid" }
                requireStartPredecessorShape(claim)
                val desired = AndroidTunnelArtifactOwner(
                    claim.desiredSession,
                    claim.desiredArtifact,
                )
                NativeExpectation(
                    kind = claim.kind,
                    beforeOwner = null,
                    successOwner = desired,
                    failureOwner = null,
                    releasedOwner = null,
                    failureObservation =
                        AndroidHostCommandNativeOwnerObservation.DesiredOwnerNotApplied,
                )
            }

            AndroidHostCommandEffectKind.ReloadNativeTunnel -> {
                require(rollbackPredecessorArtifact == null)
                val before = AndroidTunnelArtifactOwner(
                    requireNotNull(claim.targetSession),
                    requireNotNull(claim.appliedArtifact),
                )
                val desired = AndroidTunnelArtifactOwner(
                    requireNotNull(claim.desiredSession),
                    requireNotNull(claim.desiredArtifact),
                )
                require(claim.cleanupTarget == null && before != desired) {
                    "native Reload claim shape is invalid"
                }
                NativeExpectation(
                    kind = claim.kind,
                    beforeOwner = before.takeUnless { runtimeRecoveryAuthorized },
                    successOwner = desired,
                    failureOwner = before.takeUnless { runtimeRecoveryAuthorized },
                    releasedOwner = null,
                    failureObservation = if (runtimeRecoveryAuthorized) {
                        AndroidHostCommandNativeOwnerObservation.RuntimeRecoveryOwnerAbsent
                    } else {
                        AndroidHostCommandNativeOwnerObservation.PreviousOwnerRetained
                    },
                )
            }

            AndroidHostCommandEffectKind.RollbackNativeTunnel -> {
                val failed = AndroidTunnelArtifactOwner(
                    requireNotNull(claim.targetSession),
                    requireNotNull(rollbackPredecessorArtifact),
                )
                val restored = AndroidTunnelArtifactOwner(
                    requireNotNull(claim.desiredSession),
                    requireNotNull(claim.desiredArtifact),
                )
                require(
                    claim.appliedArtifact == claim.desiredArtifact &&
                        claim.cleanupTarget == null &&
                        failed != restored,
                ) { "native Rollback claim shape is invalid" }
                NativeExpectation(
                    kind = claim.kind,
                    beforeOwner = failed.takeUnless { runtimeRecoveryAuthorized },
                    successOwner = restored,
                    failureOwner = failed.takeUnless { runtimeRecoveryAuthorized },
                    releasedOwner = null,
                    failureObservation = if (runtimeRecoveryAuthorized) {
                        AndroidHostCommandNativeOwnerObservation.RuntimeRecoveryOwnerAbsent
                    } else {
                        AndroidHostCommandNativeOwnerObservation.FailedDesiredOwnerRetained
                    },
                )
            }

            AndroidHostCommandEffectKind.StopNativeTunnel -> {
                require(rollbackPredecessorArtifact == null)
                val released = cleanupOwner(claim)
                require(claim.desiredSession != null) { "native Stop omitted its stopped cursor" }
                NativeExpectation(
                    kind = claim.kind,
                    beforeOwner = released,
                    successOwner = null,
                    failureOwner = released,
                    releasedOwner = released,
                    failureObservation =
                        AndroidHostCommandNativeOwnerObservation.CleanupOwnerRetained,
                )
            }

            AndroidHostCommandEffectKind.CleanupSupersededTunnel -> {
                require(rollbackPredecessorArtifact == null)
                val released = cleanupOwner(claim)
                require(claim.desiredSession == null) {
                    "native Cleanup unexpectedly contains a desired cursor"
                }
                NativeExpectation(
                    kind = claim.kind,
                    beforeOwner = released,
                    successOwner = null,
                    failureOwner = released,
                    releasedOwner = released,
                    failureObservation =
                        AndroidHostCommandNativeOwnerObservation.CleanupOwnerRetained,
                )
            }

            else -> error("non-native claim escaped native proof policy")
        }
    }

    /**
     * A user Start retains its stopped predecessor cursor in the claim fingerprint. That cursor is
     * lifecycle provenance, not a live native owner. Internal cold-Start recovery has no claim
     * target because its predecessor remains on the command/artifact fence instead.
     */
    private fun requireStartPredecessorShape(claim: AndroidHostCommandEffectClaim) {
        val desired = requireNotNull(claim.desiredSession)
        when (claim.commandRef.operation) {
            AndroidHostCommandOperation.StartTunnel -> {
                val predecessor = claim.targetSession
                if (predecessor == null) {
                    require(desired.ref.generation == 1L && desired.revision == 1L) {
                        "initial native Start cursor is not the first generation"
                    }
                } else {
                    require(
                        predecessor.ref.generation < Long.MAX_VALUE &&
                            desired.ref.token != predecessor.ref.token &&
                            desired.ref.generation == predecessor.ref.generation + 1L &&
                            desired.revision == 1L &&
                            desired.updatedUnixMs > predecessor.updatedUnixMs,
                    ) { "replacement native Start predecessor is not exact" }
                }
            }
            AndroidHostCommandOperation.RestoreNativeRuntime,
            AndroidHostCommandOperation.ReconcileCoreRuntimeSnapshot,
            -> require(claim.targetSession == null && desired.revision == 1L) {
                "internal native Start claim carries an invalid predecessor"
            }
            else -> error("non-Start command escaped native Start expectation")
        }
    }

    private fun cleanupOwner(claim: AndroidHostCommandEffectClaim): AndroidTunnelArtifactOwner {
        require(
            claim.targetSession != null &&
                claim.cleanupTarget == claim.targetSession &&
                claim.appliedArtifact != null &&
                claim.desiredArtifact == null,
        ) { "native cleanup claim shape is invalid" }
        return AndroidTunnelArtifactOwner(claim.cleanupTarget, claim.appliedArtifact)
    }

    private fun AndroidPlatformNativeRuntimeReceiptKey.matches(
        claim: AndroidHostCommandEffectClaim,
    ): Boolean = runCatching {
        val claimEpoch = AndroidPlatformNativeRuntimeProcessEpoch.fromLeaseOwner(claim.leaseOwner)
        effectID == claim.effectID &&
            attempt == claim.attempt &&
            kind == claim.kind &&
            processEpoch == claimEpoch &&
            claimFingerprint == AndroidHostCommandEffectPolicy.claimFingerprint(claim)
    }.getOrDefault(false)

    private fun failed(
        expectation: NativeExpectation,
        receipt: AndroidPlatformNativeRuntimeReceipt,
    ) = AndroidPlatformNativeRuntimeProofObservation.Failed(
        externalWitnessID = receipt.externalWitnessID,
        detail = requireNotNull(receipt.detail),
        observedOwner = expectation.failureOwner,
        nativeOwnerObservation = expectation.failureObservation,
    )

    private fun applied(
        witness: String,
        observedOwner: AndroidTunnelArtifactOwner?,
        releasedOwner: AndroidTunnelArtifactOwner? = null,
    ) = AndroidPlatformNativeRuntimeProofObservation.Applied(
        externalWitnessID = witness,
        observedOwner = observedOwner,
        releasedOwner = releasedOwner,
    )

    private fun notObserved(
        witness: String,
        observedOwner: AndroidTunnelArtifactOwner?,
    ) = AndroidPlatformNativeRuntimeProofObservation.NotObserved(witness, observedOwner)

    private fun runtimeLost(
        witness: String,
        expectation: NativeExpectation,
        detail: String = "native runtime owner disappeared across its process boundary",
    ) = AndroidPlatformNativeRuntimeProofObservation.RuntimeLost(
        externalWitnessID = witness,
        detail = detail,
        expectedOwnerBefore = expectation.beforeOwner,
        desiredOwner = expectation.successOwner,
    )

    private fun unknown(
        witness: String,
        detail: String,
    ) = AndroidPlatformNativeRuntimeProofObservation.Unknown(
        externalWitnessID = witness,
        detail = canonicalDetail(detail),
    )

    private data class NativeExpectation(
        val kind: AndroidHostCommandEffectKind,
        val beforeOwner: AndroidTunnelArtifactOwner?,
        val successOwner: AndroidTunnelArtifactOwner?,
        val failureOwner: AndroidTunnelArtifactOwner?,
        val releasedOwner: AndroidTunnelArtifactOwner?,
        val failureObservation: AndroidHostCommandNativeOwnerObservation,
    )

}

private fun requireWitness(value: String, field: String) {
    require(WITNESS_PATTERN.matches(value)) { "$field is not canonical" }
}

private fun requireDetail(value: String?, field: String) {
    require(value != null && value == value.trim() && value.isNotBlank()) {
        "$field is blank or not trimmed"
    }
    require(value.toByteArray(StandardCharsets.UTF_8).size <= MAX_DETAIL_BYTES) {
        "$field exceeds its byte capacity"
    }
    require(value.none(Char::isISOControl)) { "$field contains control characters" }
}

private fun canonicalDetail(value: String): String {
    var sanitized = AndroidRuntimeApplyOutcome.sanitizeError(value).trim()
    while (sanitized.toByteArray(StandardCharsets.UTF_8).size > MAX_DETAIL_BYTES) {
        sanitized = sanitized.dropLast(1)
    }
    return sanitized.ifBlank { "native runtime proof is unavailable" }
}

private val PROCESS_EPOCH_PATTERN = Regex("pe1:[0-9a-f]{64}")
private const val PROCESS_LEASE_OWNER_PREFIX = "android-durable-host:"
private val EFFECT_ID_PATTERN = Regex("e1:[0-9a-f]{32}")
private val SHA256_PATTERN = Regex("sha256:[0-9a-f]{64}")
private val WITNESS_PATTERN = Regex("[A-Za-z0-9._:/-]{1,256}")
private const val MAX_DETAIL_BYTES = 512
private val NATIVE_EFFECT_KINDS = setOf(
    AndroidHostCommandEffectKind.StartNativeTunnel,
    AndroidHostCommandEffectKind.ReloadNativeTunnel,
    AndroidHostCommandEffectKind.RollbackNativeTunnel,
    AndroidHostCommandEffectKind.StopNativeTunnel,
    AndroidHostCommandEffectKind.CleanupSupersededTunnel,
)
