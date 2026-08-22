package app.netpilot.android

import app.netpilot.contract.v1.*

/** Expected UI arguments are not reconstructed wire. Actual refs come only from Core's journal. */
internal class OwnedSafUiMutationProof {
    private data class Expected(val operation: Operation, val fingerprint: String, val old: Map<String, MutationReceipt>)
    private var pending: Expected? = null
    private var candidate: MutationReceipt? = null
    val outcomeUnknown: Boolean get() = pending != null

    fun begin(expectedUiArguments: ExecuteRequest, before: List<MutationReceipt>) {
        check(pending == null) { "earlier UI outcome is unknown; no new UI mutation or cleanup" }
        check(before.map { it.ref.logicalId }.distinct().size == before.size && before.all {
            it.hasRef() && it.ref.logicalId.isNotBlank() && terminal(it.state)
        }) {
            "complete terminal original journal required before a UI mutation"
        }
        val operation = expectedUiArguments.operationCase.coreMutationOperation()
        check(operation in setOf(Operation.OPERATION_SAVE_PROFILE, Operation.OPERATION_ACTIVATE_PROFILE,
            Operation.OPERATION_APPLY_PROFILE_UPDATE)) { "unreviewed SAF UI mutation" }
        pending = Expected(checkNotNull(operation), AndroidControlV1MutationCanonicalizer.canonicalize(expectedUiArguments).fingerprint,
            before.associateBy { it.ref.logicalId })
        candidate = null
    }

    fun committedCandidate(after: List<MutationReceipt>): MutationReceipt? {
        val expected = checkNotNull(pending)
        val rows = after.associateBy { it.ref.logicalId }
        check(rows.size == after.size && expected.old.all { (id, row) -> rows[id] == row }) {
            "original mutation history changed; retain all fixtures"
        }
        val added = after.filter { it.ref.logicalId !in expected.old }
        check(added.size <= 1) { "more than one new Core admission; no after-ID allowlist" }
        val actual = added.singleOrNull() ?: return null
        check(actual.hasRef() && actual.ref.logicalId.isNotBlank() && actual.ref.createdUnixMs > 0 &&
            actual.ref.expiresUnixMs > actual.ref.createdUnixMs && actual.ref.logicalId ==
                "m1:${actual.ref.createdUnixMs}:${actual.ref.expiresUnixMs}:${actual.ref.logicalId.substringAfterLast(':')}" &&
            Regex("[0-9a-f]{32}").matches(actual.ref.logicalId.substringAfterLast(':')) &&
            actual.ref.operation == expected.operation &&
            actual.ref.payloadFingerprint == expected.fingerprint) { "Core admission differs from exact pre-click UI inputs" }
        check(actual.state !in setOf(MutationState.MUTATION_STATE_REJECTED_TERMINAL,
            MutationState.MUTATION_STATE_EXPIRED, MutationState.MUTATION_STATE_OUTCOME_EVICTED)) {
            "UI mutation rejected or outcome unavailable; do not recreate or clean up"
        }
        if (actual.state != MutationState.MUTATION_STATE_COMMITTED) return null
        check(actual.terminalUnixMs > 0 && actual.hasStateVersion())
        candidate?.let { check(it == actual) { "original committed UI receipt changed" } }
        candidate = actual
        return actual
    }

    fun acknowledge(query: QueryMutationResponse): String {
        val expected = checkNotNull(pending)
        val actual = checkNotNull(candidate) { "one actual committed journal receipt is required first" }
        check(query.hasReceipt() && query.receipt == actual && query.receipt.ref.operation == expected.operation &&
            query.hasCommittedProfileId() && query.committedProfileId.isNotBlank() && !query.hasTerminalError()) {
            "query of the original Core ref did not confirm its committed profile"
        }
        pending = null
        candidate = null
        return query.committedProfileId
    }

    private fun terminal(state: MutationState) = state in setOf(MutationState.MUTATION_STATE_COMMITTED,
        MutationState.MUTATION_STATE_REJECTED_TERMINAL, MutationState.MUTATION_STATE_EXPIRED,
        MutationState.MUTATION_STATE_OUTCOME_EVICTED)
}
