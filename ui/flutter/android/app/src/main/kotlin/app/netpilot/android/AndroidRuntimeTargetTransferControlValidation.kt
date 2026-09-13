package app.netpilot.android

import app.netpilot.contract.v1.*

/** Exact TCP or UDP target control: no grant, cache, deadline or quota is created here. */
internal object AndroidRuntimeTargetTransferControlValidation {
    private val hash = Regex("sha256:[0-9a-f]{64}")

    private fun check(condition: Boolean, field: String) {
        if (!condition) throw AndroidControlV1ProviderDataException(
            "target_transfer_control.$field", "exact target transfer control projection is invalid",
        )
    }

    private fun text(value: String, maximum: Int = 256) = value.isNotBlank() &&
        value == value.trim() && value.toByteArray(Charsets.UTF_8).size <= maximum &&
        value.none(Char::isISOControl)

    private fun target(value: RuntimeTargetIdentity) {
        // Core additionally checks canonical IP/IDNA spelling. Do not normalize a CAS identity.
        check(value.kind in setOf("domain", "ipv4", "ipv6") && text(value.value, 253) &&
            value.port in 1..65535 && value.protocol in setOf("tcp", "udp") &&
            value.family in setOf("any", "ipv4", "ipv6"), "target")
    }

    fun request(request: ExecuteRequest) {
        if (!request.hasSetRuntimeTargetTransferPaused()) return
        val command = request.setRuntimeTargetTransferPaused
        check(text(command.profileId) && command.hasTarget() &&
            hash.matches(command.expectedConfigurationRevision) &&
            command.hasExpectedControlRevision() && command.hasPaused(), "request")
        target(command.target)
    }

    private fun mutationResult(value: RuntimeTargetTransferControlMutationResult) {
        check(hash.matches(value.configurationRevision) && value.hasTarget() && value.hasPaused() &&
            value.controlRevision != 0L && value.controlRevision == value.previousControlRevision + 1L &&
            value.appliesToNewConnections, "result")
        target(value.target)
    }

    fun result(request: ExecuteRequest, response: ExecuteResponse) {
        if (request.hasReadRuntimeTargetEvidence()) {
            val page = response.readRuntimeTargetEvidence
            // Independent target control remains readable even without a grant or learning scope.
            val selector = request.readRuntimeTargetEvidence
            if (selector.hasFirstPage()) {
                val first = selector.firstPage
                check(first.hasTarget() == page.hasSelectedTarget() && (!first.hasTarget() || first.target == page.selectedTarget), "read.target")
            }
            val expected = page.hasSelectedTarget()
            // Earlier UDP observation-only pages carry no user control. Their
            // absent field cannot authorize a mutation.
            val historicalObservation = page.observationOnly && page.scopeStatus == "native_observation" &&
                page.hasSelectedTarget() && page.selectedTarget.protocol == "udp"
            check(page.hasTransferControl() == expected || historicalObservation && !page.hasTransferControl(), "read.presence")
            if (page.hasTransferControl()) {
                target(page.selectedTarget)
                check(page.transferControl.hasPaused(), "read.paused")
            }
        }
        if (!request.hasSetRuntimeTargetTransferPaused()) return
        this.request(request)
        val command = request.setRuntimeTargetTransferPaused
        val value = response.setRuntimeTargetTransferPaused
        check(value.profileId == command.profileId && value.hasMutation() && value.hasResult(), "mutation.presence")
        mutationResult(value.result)
        check(value.result.configurationRevision == command.expectedConfigurationRevision &&
            value.result.previousControlRevision == command.expectedControlRevision &&
            value.result.target == command.target && value.result.paused == command.paused, "mutation.correlation")
    }

    fun query(response: QueryMutationResponse) {
        val expected = response.hasReceipt() && response.receipt.state == MutationState.MUTATION_STATE_COMMITTED &&
            response.receipt.ref.operation == Operation.OPERATION_SET_RUNTIME_TARGET_TRANSFER_PAUSED
        check(response.hasTargetTransferControl() == expected, "query.presence")
        if (expected) {
            check(response.hasCommittedProfileId() && text(response.committedProfileId), "query.profile")
            mutationResult(response.targetTransferControl)
        }
    }
}
