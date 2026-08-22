package app.netpilot.android

import java.nio.charset.StandardCharsets
import java.security.MessageDigest

/** Durable lifecycle of the one native runtime owned by the current Linux app process. */
internal enum class AndroidPlatformNativeRuntimeDurableLifecycle(val wireValue: String) {
    Detached("detached"),
    Attached("attached"),
    ForegroundReady("foreground_ready"),
    Retired("retired"),
}

/**
 * Small durable checkpoint for the native process boundary.
 *
 * This row is deliberately not an applied-owner proof. It is a write-ahead serialization fence:
 * every physical resource mutation must first move the even [resourceRevision] to an odd value and
 * publish [activeReceiptKey]. A terminal receipt moves it back to a new even revision. Therefore a
 * Host CAS can validate an observation against the exact same row in its own SQLite transaction.
 */
internal data class AndroidPlatformNativeRuntimeDurableState(
    val processEpoch: AndroidPlatformNativeRuntimeProcessEpoch,
    val processStartedUnixMs: Long,
    val serviceGeneration: Long?,
    val lifecycle: AndroidPlatformNativeRuntimeDurableLifecycle,
    val resourceRevision: Long,
    val activeReceiptKey: AndroidPlatformNativeRuntimeReceiptKey?,
    val observedOwner: AndroidTunnelArtifactOwner?,
    val updatedUnixMs: Long,
    val externalWitnessID: String,
    val detail: String? = null,
) {
    init {
        require(processStartedUnixMs > 0) { "native runtime process start time must be positive" }
        require(resourceRevision >= 0) { "native runtime durable revision is negative" }
        require(updatedUnixMs >= processStartedUnixMs) {
            "native runtime checkpoint predates its process epoch"
        }
        requireNativeRuntimeWitness(externalWitnessID, "native runtime checkpoint witness")
        observedOwner?.let { owner ->
            require(updatedUnixMs >= owner.sessionCursor.updatedUnixMs) {
                "native runtime checkpoint predates its observed owner"
            }
        }
        serviceGeneration?.let { generation ->
            require(generation > 0) { "native runtime service generation must be positive" }
        }
        activeReceiptKey?.let { key ->
            require(key.processEpoch == processEpoch && key.serviceGeneration == serviceGeneration) {
                "native runtime active receipt differs from its service identity"
            }
        }
        when (lifecycle) {
            AndroidPlatformNativeRuntimeDurableLifecycle.Detached -> {
                require(serviceGeneration == null && activeReceiptKey == null && observedOwner == null) {
                    "detached native runtime retains service state"
                }
                require(detail == null) { "detached native runtime contains a tombstone detail" }
                require(resourceRevision % 2L == 0L) {
                    "detached native runtime revision is not stable"
                }
            }

            AndroidPlatformNativeRuntimeDurableLifecycle.Attached -> {
                require(serviceGeneration != null && activeReceiptKey == null && observedOwner == null) {
                    "attached native runtime contains foreground resource state"
                }
                require(detail == null) { "attached native runtime contains a tombstone detail" }
                require(resourceRevision % 2L == 0L) {
                    "attached native runtime revision is not stable"
                }
            }

            AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady -> {
                require(serviceGeneration != null) {
                    "foreground-ready native runtime omitted its service generation"
                }
                require(detail == null) {
                    "foreground-ready native runtime contains a tombstone detail"
                }
                require((activeReceiptKey == null) == (resourceRevision % 2L == 0L)) {
                    "native runtime mutation key and revision parity disagree"
                }
            }

            AndroidPlatformNativeRuntimeDurableLifecycle.Retired -> {
                require(serviceGeneration != null && activeReceiptKey == null && observedOwner == null) {
                    "retired native runtime retains mutable resource state"
                }
                requireNativeRuntimeDetail(detail, "native runtime tombstone detail")
                require(resourceRevision % 2L == 0L) {
                    "retired native runtime revision is not stable"
                }
            }
        }
    }

    val stable: Boolean
        get() = resourceRevision % 2L == 0L && activeReceiptKey == null

    val serviceIdentity: AndroidPlatformNativeRuntimeServiceIdentity?
        get() = serviceGeneration?.let { generation ->
            AndroidPlatformNativeRuntimeServiceIdentity(processEpoch, generation)
        }
}

/**
 * Exact owner-absent process checkpoint consumed by the Host idle-rebuild reservation CAS.
 * SQLite compares every field again in the Host transaction, so a concurrent Service attach or
 * resource mutation invalidates the reservation before any Ready effect becomes durable.
 */
internal data class AndroidPlatformNativeRuntimeDetachedFence(
    val processEpoch: AndroidPlatformNativeRuntimeProcessEpoch,
    val processStartedUnixMs: Long,
    val resourceRevision: Long,
    val updatedUnixMs: Long,
    val externalWitnessID: String,
) {
    init {
        require(processStartedUnixMs > 0) { "owner-absent runtime fence process time is invalid" }
        require(resourceRevision >= 0 && resourceRevision % 2L == 0L) {
            "owner-absent runtime fence revision is not stable"
        }
        require(updatedUnixMs >= processStartedUnixMs) {
            "owner-absent runtime fence predates its process"
        }
        requireNativeRuntimeWitness(externalWitnessID, "owner-absent runtime fence witness")
    }

    fun matches(state: AndroidPlatformNativeRuntimeDurableState): Boolean =
        state.processEpoch == processEpoch &&
            state.processStartedUnixMs == processStartedUnixMs &&
            state.lifecycle == AndroidPlatformNativeRuntimeDurableLifecycle.Detached &&
            state.resourceRevision == resourceRevision &&
            state.stable &&
            state.serviceGeneration == null &&
            state.activeReceiptKey == null &&
            state.observedOwner == null &&
            state.updatedUnixMs == updatedUnixMs &&
            state.externalWitnessID == externalWitnessID &&
            state.detail == null

    companion object {
        fun from(
            state: AndroidPlatformNativeRuntimeDurableState,
            currentProcessEpoch: AndroidPlatformNativeRuntimeProcessEpoch,
        ): AndroidPlatformNativeRuntimeDetachedFence? {
            if (
                state.processEpoch != currentProcessEpoch ||
                state.lifecycle != AndroidPlatformNativeRuntimeDurableLifecycle.Detached ||
                !state.stable ||
                state.serviceGeneration != null ||
                state.activeReceiptKey != null ||
                state.observedOwner != null ||
                state.detail != null
            ) {
                return null
            }
            return AndroidPlatformNativeRuntimeDetachedFence(
                processEpoch = state.processEpoch,
                processStartedUnixMs = state.processStartedUnixMs,
                resourceRevision = state.resourceRevision,
                updatedUnixMs = state.updatedUnixMs,
                externalWitnessID = state.externalWitnessID,
            )
        }
    }
}

/** Exact terminal native observation fence that must survive until the Host resolution CAS. */
internal data class AndroidPlatformNativeRuntimeCommitFence(
    val receiptKey: AndroidPlatformNativeRuntimeReceiptKey,
    val receiptPhase: AndroidPlatformNativeRuntimeReceiptPhase,
    val receiptRecordedUnixMs: Long,
    val processEpoch: AndroidPlatformNativeRuntimeProcessEpoch,
    val serviceGeneration: Long?,
    val runtimeLifecycle: AndroidPlatformNativeRuntimeDurableLifecycle,
    val resourceRevision: Long,
    val runtimeUpdatedUnixMs: Long,
    val externalWitnessID: String,
) {
    init {
        require(receiptPhase.terminal) { "native runtime commit fence receipt is not terminal" }
        require(receiptRecordedUnixMs > 0) { "native runtime fence receipt time is invalid" }
        require(resourceRevision > 0 && resourceRevision % 2L == 0L) {
            "native runtime commit fence revision is not stable"
        }
        require(runtimeUpdatedUnixMs >= receiptRecordedUnixMs) {
            "native runtime commit fence predates its receipt"
        }
        requireNativeRuntimeWitness(externalWitnessID, "native runtime commit fence witness")
        serviceGeneration?.let { generation ->
            require(generation > 0) { "native runtime fence service generation is invalid" }
        }
        when (runtimeLifecycle) {
            AndroidPlatformNativeRuntimeDurableLifecycle.Detached ->
                require(serviceGeneration == null) {
                    "detached native runtime fence retains a service generation"
                }
            AndroidPlatformNativeRuntimeDurableLifecycle.Attached,
            AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady,
            AndroidPlatformNativeRuntimeDurableLifecycle.Retired,
            -> require(serviceGeneration != null) {
                "native runtime fence lifecycle omitted its service generation"
            }
        }
    }

    private val supersedesNativeStart: Boolean
        get() = receiptKey.kind == AndroidHostCommandEffectKind.StartNativeTunnel &&
            receiptKey.processEpoch != processEpoch

    /** A retired Service can still owe cleanup. Observe and commit against the same owner rule. */
    fun acceptsObservedOwner(owner: AndroidTunnelArtifactOwner?): Boolean =
        !supersedesNativeStart ||
            (owner == null && runtimeLifecycle != AndroidPlatformNativeRuntimeDurableLifecycle.Retired)

    /** A replaced user Start ends at a checked process boundary. Internal restores can retry. */
    fun confirmsInterruptedStart(kind: AndroidHostCommandEffectKind, operation: AndroidHostCommandOperation): Boolean =
        supersedesNativeStart && receiptKey.kind == kind && operation == AndroidHostCommandOperation.StartTunnel &&
            acceptsObservedOwner(null)

    /** Domain-separated canonical identity retained by the Host proof audit row. */
    fun fingerprint(): String {
        val digest = MessageDigest.getInstance("SHA-256")
        listOf(
            "netpilot.android.native-runtime-commit-fence.v1",
            receiptKey.effectID,
            receiptKey.attempt.toString(),
            receiptKey.claimFingerprint,
            receiptKey.kind.wireValue,
            receiptKey.processEpoch.value,
            receiptKey.serviceGeneration.toString(),
            receiptPhase.wireValue,
            receiptRecordedUnixMs.toString(),
            processEpoch.value,
            serviceGeneration?.toString().orEmpty(),
            runtimeLifecycle.wireValue,
            resourceRevision.toString(),
            runtimeUpdatedUnixMs.toString(),
            externalWitnessID,
        ).forEach { field ->
            val bytes = field.toByteArray(StandardCharsets.UTF_8)
            digest.update(bytes.size.toString().toByteArray(StandardCharsets.US_ASCII))
            digest.update(':'.code.toByte())
            digest.update(bytes)
            digest.update(';'.code.toByte())
        }
        return "sha256:" + digest.digest().toLowercaseHex()
    }
}

internal val AndroidPlatformNativeRuntimeReceiptPhase.terminal: Boolean
    get() = this != AndroidPlatformNativeRuntimeReceiptPhase.Registered &&
        this != AndroidPlatformNativeRuntimeReceiptPhase.Dispatching

internal data class AndroidPlatformNativeRuntimeProofSnapshot(
    val state: AndroidPlatformNativeRuntimeDurableState,
    val receipt: AndroidPlatformNativeRuntimeReceipt,
    val commitFence: AndroidPlatformNativeRuntimeCommitFence,
) {
    init {
        require(state.stable) { "native runtime proof snapshot is not stable" }
        require(receipt.key == commitFence.receiptKey) {
            "native runtime proof snapshot receipt key differs from its fence"
        }
        require(receipt.phase == commitFence.receiptPhase) {
            "native runtime proof snapshot receipt phase differs from its fence"
        }
        require(receipt.recordedUnixMs == commitFence.receiptRecordedUnixMs) {
            "native runtime proof snapshot receipt time differs from its fence"
        }
        require(state.processEpoch == commitFence.processEpoch) {
            "native runtime proof snapshot process epoch differs from its fence"
        }
        require(state.serviceGeneration == commitFence.serviceGeneration) {
            "native runtime proof snapshot service generation differs from its fence"
        }
        require(state.lifecycle == commitFence.runtimeLifecycle) {
            "native runtime proof snapshot lifecycle differs from its fence"
        }
        require(state.resourceRevision == commitFence.resourceRevision) {
            "native runtime proof snapshot revision differs from its fence"
        }
        require(state.updatedUnixMs == commitFence.runtimeUpdatedUnixMs) {
            "native runtime proof snapshot update time differs from its fence"
        }
        require(receipt.externalWitnessID == commitFence.externalWitnessID) {
            "native runtime proof snapshot witness differs from its fence"
        }
    }

    /** Checked inside the same transaction that settles the Host command. */
    fun matches(expected: AndroidPlatformNativeRuntimeCommitFence): Boolean =
        commitFence == expected && expected.acceptsObservedOwner(state.observedOwner)
}

/** Host-retained authorization for rebuilding an owner lost with an older process epoch. */
internal data class AndroidPlatformNativeRuntimeRecoveryAuthorization(
    val effectID: String,
    val priorAttempt: Long,
    val priorClaimFingerprint: String,
    val priorFenceFingerprint: String,
    val externalWitnessID: String,
) {
    init {
        require(NATIVE_RUNTIME_EFFECT_ID_PATTERN.matches(effectID)) {
            "native recovery authorization effect ID is not canonical"
        }
        require(priorAttempt in 1 until Long.MAX_VALUE) {
            "native recovery authorization attempt must be positive and advanceable"
        }
        require(NATIVE_RUNTIME_SHA256_PATTERN.matches(priorClaimFingerprint)) {
            "native recovery authorization claim fingerprint is not canonical"
        }
        require(NATIVE_RUNTIME_SHA256_PATTERN.matches(priorFenceFingerprint)) {
            "native recovery authorization fence fingerprint is not canonical"
        }
        requireNativeRuntimeWitness(externalWitnessID, "native recovery authorization witness")
    }

    fun fingerprint(): String = nativeRuntimeFingerprint(
        domain = "netpilot.android.native-runtime-recovery-authorization.v1",
        fields = listOf(
            effectID,
            priorAttempt.toString(),
            priorClaimFingerprint,
            priorFenceFingerprint,
            externalWitnessID,
        ),
    )
}

internal data class AndroidPlatformNativeRuntimeActivation(
    val state: AndroidPlatformNativeRuntimeDurableState,
    val runtimeLostReceipts: Int,
    val changed: Boolean,
    // This is the exact row read by activateProcess in its write transaction. A legacy/fake
    // implementation may omit it; null alone never proves an earlier owner was absent. Rebuilding
    // the same process returns changed=false and previousState=state, rather than a fresh epoch.
    val previousState: AndroidPlatformNativeRuntimeDurableState? = null,
)

internal data class AndroidPlatformNativeRuntimeReceiptWrite(
    val state: AndroidPlatformNativeRuntimeDurableState,
    val receipt: AndroidPlatformNativeRuntimeReceipt,
    val commitFence: AndroidPlatformNativeRuntimeCommitFence?,
    val changed: Boolean,
) {
    init {
        require((commitFence != null) == receipt.phase.terminal) {
            "native runtime receipt write terminal fence is inconsistent"
        }
    }
}

internal sealed interface AndroidPlatformNativeRuntimeStoreWriteResult<out Value> {
    data class Applied<Value>(val value: Value) : AndroidPlatformNativeRuntimeStoreWriteResult<Value>
    data class Replay<Value>(val value: Value) : AndroidPlatformNativeRuntimeStoreWriteResult<Value>
    data class Conflict(val current: AndroidPlatformNativeRuntimeDurableState?) :
        AndroidPlatformNativeRuntimeStoreWriteResult<Nothing>
}

/**
 * Narrow persistence port used by the Service receipt boundary and the Host observer.
 *
 * No method accepts framework/native capabilities. All resource mutation happens after a durable
 * odd-revision transition and all terminalization happens before a stable observation is exposed.
 */
internal interface AndroidPlatformNativeRuntimeProofStore {
    fun activateProcess(
        processEpoch: AndroidPlatformNativeRuntimeProcessEpoch,
        nowUnixMs: Long,
        externalWitnessID: String,
    ): AndroidPlatformNativeRuntimeActivation

    fun attachService(
        identity: AndroidPlatformNativeRuntimeServiceIdentity,
        expectedRevision: Long,
        nowUnixMs: Long,
        externalWitnessID: String,
    ): AndroidPlatformNativeRuntimeStoreWriteResult<AndroidPlatformNativeRuntimeDurableState>

    fun publishForeground(
        identity: AndroidPlatformNativeRuntimeServiceIdentity,
        ready: Boolean,
        expectedRevision: Long,
        nowUnixMs: Long,
        externalWitnessID: String,
    ): AndroidPlatformNativeRuntimeStoreWriteResult<AndroidPlatformNativeRuntimeDurableState>

    fun register(
        claim: AndroidHostCommandEffectClaim,
        receipt: AndroidPlatformNativeRuntimeReceipt,
        expectedStableRevision: Long,
    ): AndroidPlatformNativeRuntimeStoreWriteResult<AndroidPlatformNativeRuntimeReceiptWrite>

    fun registerRecovery(
        claim: AndroidHostCommandEffectClaim,
        receipt: AndroidPlatformNativeRuntimeReceipt,
        expectedStableRevision: Long,
        recoveryAuthorization: AndroidPlatformNativeRuntimeRecoveryAuthorization,
    ): AndroidPlatformNativeRuntimeStoreWriteResult<AndroidPlatformNativeRuntimeReceiptWrite> =
        AndroidPlatformNativeRuntimeStoreWriteResult.Conflict(readRuntime())

    fun beginDispatch(
        key: AndroidPlatformNativeRuntimeReceiptKey,
        expectedEvenRevision: Long,
        nowUnixMs: Long,
        externalWitnessID: String,
    ): AndroidPlatformNativeRuntimeStoreWriteResult<AndroidPlatformNativeRuntimeReceiptWrite>

    /** Atomically proves that an expired/Unknown claim never acquired a Service dispatch slot. */
    fun sealNotObserved(
        claim: AndroidHostCommandEffectClaim,
        nowUnixMs: Long,
        externalWitnessID: String,
    ): AndroidPlatformNativeRuntimeStoreWriteResult<AndroidPlatformNativeRuntimeProofSnapshot> =
        AndroidPlatformNativeRuntimeStoreWriteResult.Conflict(readRuntime())

    /**
     * Seals an exact Stop claim before its lease expires only after Service retirement proved the
     * whole current process owner-free.
     *
     * Ordinary active claims remain protected by their lease. This narrower transition is safe
     * because [ownerFreeFence] is the post-abandonment Detached checkpoint. The Stop claim may
     * belong to that process or to a superseded process; its receipt retains the claim epoch while
     * the commit fence retains the current owner-free epoch.
     */
    fun sealOwnerFreeStopNotObserved(
        claim: AndroidHostCommandEffectClaim,
        ownerFreeFence: AndroidPlatformNativeRuntimeDetachedFence,
        nowUnixMs: Long,
        externalWitnessID: String,
    ): AndroidPlatformNativeRuntimeStoreWriteResult<AndroidPlatformNativeRuntimeProofSnapshot> =
        AndroidPlatformNativeRuntimeStoreWriteResult.Conflict(readRuntime())

    /**
     * Seals an active Stop claim whose process epoch was durably superseded before Service
     * dispatch could register a receipt.
     *
     * The current process must supply a bracketed owner-free topology fence. The Store revalidates
     * its complete runtime row in the same transaction that inserts the old claim's NotObserved
     * receipt. This is Stop-only because owner absence is Stop's desired terminal fact.
     */
    fun sealSupersededProcessStopNotObserved(
        claim: AndroidHostCommandEffectClaim,
        supersedingProcessEpoch: AndroidPlatformNativeRuntimeProcessEpoch,
        ownerFreeFence: AndroidPlatformNativeRuntimeStableStateFence,
        nowUnixMs: Long,
        externalWitnessID: String,
    ): AndroidPlatformNativeRuntimeStoreWriteResult<AndroidPlatformNativeRuntimeProofSnapshot> =
        AndroidPlatformNativeRuntimeStoreWriteResult.Conflict(readRuntime())

    fun completeDispatch(
        key: AndroidPlatformNativeRuntimeReceiptKey,
        expectedOddRevision: Long,
        terminalReceipt: AndroidPlatformNativeRuntimeReceipt,
    ): AndroidPlatformNativeRuntimeStoreWriteResult<AndroidPlatformNativeRuntimeReceiptWrite>

    fun retireService(
        identity: AndroidPlatformNativeRuntimeServiceIdentity,
        expectedRevision: Long,
        nowUnixMs: Long,
        externalWitnessID: String,
        detail: String,
    ): AndroidPlatformNativeRuntimeStoreWriteResult<AndroidPlatformNativeRuntimeDurableState>

    /**
     * Exact post-retirement receipt. The Service cleanup owner may invoke this only after physical
     * abandonment succeeded and every worker is quiescent; ordinary Retired is deliberately not
     * evidence of either fact. Success clears the retired Service identity into Detached.
     */
    fun confirmRetiredResourcesAbandoned(
        identity: AndroidPlatformNativeRuntimeServiceIdentity,
        expectedRevision: Long,
        nowUnixMs: Long,
        externalWitnessID: String,
    ): AndroidPlatformNativeRuntimeStoreWriteResult<AndroidPlatformNativeRuntimeDurableState> =
        AndroidPlatformNativeRuntimeStoreWriteResult.Conflict(readRuntime())

    fun readRuntime(): AndroidPlatformNativeRuntimeDurableState?

    fun readReceipt(key: AndroidPlatformNativeRuntimeReceiptKey): AndroidPlatformNativeRuntimeReceipt?

    fun readProof(key: AndroidPlatformNativeRuntimeReceiptKey): AndroidPlatformNativeRuntimeProofSnapshot?

    /** Finds the unique service-generation receipt for an exact retained Host claim. */
    fun readProof(claim: AndroidHostCommandEffectClaim): AndroidPlatformNativeRuntimeProofSnapshot?

    /**
     * Revalidates the Host-retained RuntimeLost proof before a later attempt may cold-rebuild.
     */
    fun readRecoveryProof(
        authorization: AndroidPlatformNativeRuntimeRecoveryAuthorization,
        currentProcessEpoch: AndroidPlatformNativeRuntimeProcessEpoch,
    ): AndroidPlatformNativeRuntimeProofSnapshot? = null

    fun pruneTerminalReceipts(updatedBeforeUnixMs: Long): Int
}

private fun requireNativeRuntimeWitness(value: String, field: String) {
    require(NATIVE_RUNTIME_WITNESS_PATTERN.matches(value)) { "$field is not canonical" }
}

private fun requireNativeRuntimeDetail(value: String?, field: String) {
    require(value != null && value == value.trim() && value.isNotBlank()) {
        "$field is blank or not trimmed"
    }
    require(value.toByteArray(StandardCharsets.UTF_8).size <= NATIVE_RUNTIME_MAX_DETAIL_BYTES) {
        "$field exceeds its byte capacity"
    }
    require(value.none(Char::isISOControl)) { "$field contains control characters" }
}

private val NATIVE_RUNTIME_WITNESS_PATTERN = Regex("[A-Za-z0-9._:/-]{1,256}")
private val NATIVE_RUNTIME_EFFECT_ID_PATTERN = Regex("e1:[0-9a-f]{32}")
private val NATIVE_RUNTIME_SHA256_PATTERN = Regex("sha256:[0-9a-f]{64}")
private const val NATIVE_RUNTIME_MAX_DETAIL_BYTES = 512

private fun nativeRuntimeFingerprint(domain: String, fields: List<String>): String {
    val digest = MessageDigest.getInstance("SHA-256")
    (listOf(domain) + fields).forEach { field ->
        val bytes = field.toByteArray(StandardCharsets.UTF_8)
        digest.update(bytes.size.toString().toByteArray(StandardCharsets.US_ASCII))
        digest.update(':'.code.toByte())
        digest.update(bytes)
        digest.update(';'.code.toByte())
    }
    return "sha256:" + digest.digest().toLowercaseHex()
}
