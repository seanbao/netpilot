package app.netpilot.android

import app.netpilot.contract.v1.*

/** Restored editing data has no native installation or verification semantics. */
internal object AndroidProfileRepairInputValidation {
    private val hash = Regex("sha256:[0-9a-f]{64}")
    private fun text(v: String, max: Int) = v.isNotBlank() && v == v.trim() && v.toByteArray(Charsets.UTF_8).size <= max && v.none(Char::isISOControl)
    private fun check(ok: Boolean) { if (!ok) throw AndroidControlV1ProviderDataException("profile_repair_input", "restored repair input is invalid or miscorrelated") }
    fun input(v: ProfileRepairInput) {
        check(v.serializedSize <= 32*1024 && v.hasTarget() && v.hasScope() && hash.matches(v.identitySha256) &&
            (if(v.hasScopedRecipe()) v.selectedPath.isEmpty() else text(v.selectedPath,512) && v.selectedPath !in setOf("REJECT","REJECT-DROP","PASS")) && text(v.address,45) &&
            v.previousState in setOf("enabled","disabled","needs_review"))
        val t = v.target
        check(t.kind=="domain" && text(t.value,253) && t.port in 1..65535 && t.protocol in setOf("tcp","udp") && t.family in setOf("any","ipv4","ipv6"))
        AndroidRuntimePersistentRepairValidation.scope(v.scope)
        if(v.hasScopedRecipe()) {
            AndroidScopedPersistentRepairValidation.recipe(v.scopedRecipe)
            AndroidScopedPersistentRepairValidation.target(v.target)
            AndroidScopedPersistentRepairValidation.address(v.address)
            AndroidScopedPersistentRepairValidation.scope(v.scope)
        }
    }
    fun deletion(v: DeleteProfileRepairInputRequest) {
        check(text(v.profileId,128) && listOf(v.expectedConfigurationRevision,v.expectedInputsRevision,v.inputSha256).all(hash::matches))
    }
    fun pending(v: PendingProfileRepairInputDeleteIntent) {
        check(v.hasCommand() && v.hasMutationRef() && v.hasInput())
        deletion(v.command); input(v.input)
        check(v.command.inputSha256==v.input.identitySha256 && v.mutationRef.operation==Operation.OPERATION_DELETE_PROFILE_REPAIR_INPUT)
    }
    fun request(r: ExecuteRequest) {
        when(r.operationCase) {
            ExecuteRequest.OperationCase.READ_PROFILE_REPAIR_INPUTS -> {
                val v=r.readProfileRepairInputs
                check(text(v.profileId,128) && v.offset in 0..256 && v.limit in 1..8 &&
                    (v.expectedConfigurationRevision.isEmpty() || hash.matches(v.expectedConfigurationRevision)) &&
                    (v.expectedInputsRevision.isEmpty() || hash.matches(v.expectedInputsRevision)) &&
                    (v.offset==0 || (v.expectedConfigurationRevision.isNotEmpty() && v.expectedInputsRevision.isNotEmpty())))
            }
            ExecuteRequest.OperationCase.DELETE_PROFILE_REPAIR_INPUT -> deletion(r.deleteProfileRepairInput)
            else -> Unit
        }
    }
    fun result(r: ExecuteRequest, result: ExecuteResponse) {
        when(r.operationCase) {
            ExecuteRequest.OperationCase.READ_PROFILE_REPAIR_INPUTS -> {
                val v=result.readProfileRepairInputs; val p=r.readProfileRepairInputs
                check(v.serializedSize<=320*1024 && v.profileId==p.profileId && v.hasSourceStateVersion() && hash.matches(v.configurationRevision) && hash.matches(v.inputsRevision) &&
                    v.offset==p.offset && v.totalCount in 0..256 && v.offset<=v.totalCount && v.inputsCount<=p.limit &&
                    v.offset+v.inputsCount<=v.totalCount && v.complete==(v.offset+v.inputsCount==v.totalCount) && (v.complete || v.inputsCount>0) &&
                    (p.expectedInputsRevision.isEmpty() || p.expectedInputsRevision==v.inputsRevision) &&
                    (p.expectedConfigurationRevision.isEmpty() || p.expectedConfigurationRevision==v.configurationRevision) &&
                    v.inputsList.map { it.identitySha256 }.distinct().size==v.inputsCount)
                AndroidCoreStateVersion.fromProto(v.sourceStateVersion,"profile_repair_input.source_state_version")
                v.inputsList.forEach(::input)
            }
            ExecuteRequest.OperationCase.DELETE_PROFILE_REPAIR_INPUT -> {
                val v=result.deleteProfileRepairInput
                check(v.profileId==r.deleteProfileRepairInput.profileId && v.hasMutation())
            }
            else -> Unit
        }
    }
}
