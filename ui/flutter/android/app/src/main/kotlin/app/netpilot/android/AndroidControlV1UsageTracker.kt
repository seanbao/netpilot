package app.netpilot.android

import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.ErrorOrigin
import app.netpilot.contract.v1.Operation
import app.netpilot.contract.v1.StructuredError
import java.util.concurrent.atomic.AtomicReference

internal data class AndroidControlV1UsageSnapshot(
    val negotiationCount: Long,
    val schemaFingerprint: String,
    val clientName: String,
    val attemptCounts: Map<Operation, Long>,
    val operationCounts: Map<Operation, Long>,
    val failureCounts: Map<Operation, Long>,
    val lastFailureOperation: Operation?,
    val lastFailureCode: ErrorCode?,
    val lastFailureOrigin: ErrorOrigin?,
    val lastFailureMessage: String,
    val lastFailureViolations: Map<String, String>,
    val verificationActionAttempts: Map<String, Long> = emptyMap(),
    val mutationRefAttempts: Map<Operation, Long> = emptyMap(),
    val targetIntentActionAttempts: Map<String, Long> = emptyMap(),
)

private data class AndroidControlV1FailureObservation(
    val operation: Operation,
    val code: ErrorCode,
    val origin: ErrorOrigin,
    val message: String,
    val violations: Map<String, String>,
)

private data class AndroidControlV1UsageState(
    val negotiationCount: Long = 0,
    val schemaFingerprint: String = "",
    val clientName: String = "",
    val attemptCounts: Map<Operation, Long> = emptyMap(),
    val operationCounts: Map<Operation, Long> = emptyMap(),
    val failureCounts: Map<Operation, Long> = emptyMap(),
    val lastFailure: AndroidControlV1FailureObservation? = null,
    val verificationActions: Map<String, Long> = emptyMap(),
    val mutationRefs: Map<Operation, Long> = emptyMap(),
    val intentActions: Map<String, Long> = emptyMap(),
)

/** Process observability and a connected-test seam for the real Dart -> Android channel. */
internal object AndroidControlV1UsageTracker : AndroidControlV1Observer {
    private val state = AtomicReference(AndroidControlV1UsageState())

    override fun negotiated(schemaFingerprint: String, clientName: String) {
        state.updateAndGet { current ->
            current.copy(
                negotiationCount = current.negotiationCount + 1,
                schemaFingerprint = schemaFingerprint,
                clientName = clientName,
            )
        }
    }

    override fun attempted(operation: Operation) {
        state.updateAndGet { current ->
            current.copy(attemptCounts = current.attemptCounts.incremented(operation))
        }
    }

    override fun observedAction(verificationAction: String?, hasMutationRef: Boolean, operation: Operation?) {
        if (verificationAction == null && !hasMutationRef) return
        require(verificationAction == null || verificationAction in setOf("BEGIN", "QUERY", "CANCEL", "CONTEXT", "ACTION_NOT_SET"))
        state.updateAndGet { old -> old.copy(
            verificationActions = if (verificationAction == null) old.verificationActions else old.verificationActions +
                (verificationAction to ((old.verificationActions[verificationAction] ?: 0L) + 1L)),
            mutationRefs = if (!hasMutationRef || operation == null) old.mutationRefs else old.mutationRefs.incremented(operation),
        ) }
    }

    /** Fixed action enum names only; never retains the slot ID, value or request. */
    fun targetIntentAction(action: String) {
        require(action in setOf("READ", "CREATE", "DELETE", "ACTION_NOT_SET"))
        if (action == "READ") return // Reads do not need a counter for the no-write proof.
        state.updateAndGet { old -> old.copy(intentActions = old.intentActions +
            (action to ((old.intentActions[action] ?: 0L) + 1L))) }
    }

    override fun executed(operation: Operation) {
        state.updateAndGet { current ->
            current.copy(operationCounts = current.operationCounts.incremented(operation))
        }
    }

    override fun failed(operation: Operation, error: StructuredError) {
        val observation = AndroidControlV1FailureObservation(
            operation = operation,
            code = error.code,
            origin = error.origin,
            message = error.message,
            violations = error.fieldViolationsList.associate { it.field to it.description },
        )
        state.updateAndGet { current ->
            current.copy(
                failureCounts = current.failureCounts.incremented(operation),
                lastFailure = observation,
            )
        }
    }

    fun snapshot(): AndroidControlV1UsageSnapshot {
        val current = state.get()
        val failure = current.lastFailure
        return AndroidControlV1UsageSnapshot(
            negotiationCount = current.negotiationCount,
            schemaFingerprint = current.schemaFingerprint,
            clientName = current.clientName,
            attemptCounts = current.attemptCounts,
            operationCounts = current.operationCounts,
            failureCounts = current.failureCounts,
            lastFailureOperation = failure?.operation,
            lastFailureCode = failure?.code,
            lastFailureOrigin = failure?.origin,
            lastFailureMessage = failure?.message.orEmpty(),
            lastFailureViolations = failure?.violations.orEmpty(),
            verificationActionAttempts = current.verificationActions,
            mutationRefAttempts = current.mutationRefs,
            targetIntentActionAttempts = current.intentActions,
        )
    }

    fun resetForConnectedTest() {
        state.set(AndroidControlV1UsageState())
    }

    private fun Map<Operation, Long>.incremented(operation: Operation): Map<Operation, Long> =
        this + (operation to ((this[operation] ?: 0) + 1))
}
