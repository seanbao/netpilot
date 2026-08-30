package app.netpilot.android

import app.netpilot.contract.v1.ExecuteRequest
import app.netpilot.contract.v1.ExecuteResponse
import app.netpilot.contract.v1.SetSelectorGroupSelectionRequest

internal object AndroidSelectorOverrideValidation {
    private val configurationRevision = Regex("sha256:[0-9a-f]{64}")

    private fun check(condition: Boolean, field: String) {
        if (!condition) throw AndroidControlV1ProviderDataException(
            "selector_override.$field", "selector override command or projection is invalid",
        )
    }

    fun request(request: ExecuteRequest) {
        if (!request.hasSetSelectorGroupSelection()) return
        val command = request.setSelectorGroupSelection
        val profileID = command.profileId
        check(profileID.isNotBlank() && profileID == profileID.trim() &&
            profileID.toByteArray(Charsets.UTF_8).size <= 256 && profileID.none(Char::isISOControl), "profile_id")
        check(configurationRevision.matches(command.expectedConfigurationRevision) &&
            command.hasExpectedControlRevision(), "revision")
        val validAction = when (command.actionCase) {
            SetSelectorGroupSelectionRequest.ActionCase.SELECT ->
                command.select.groupName.isNotBlank() && command.select.memberName.isNotBlank()
            SetSelectorGroupSelectionRequest.ActionCase.RESET_GROUP -> command.resetGroup.groupName.isNotBlank()
            SetSelectorGroupSelectionRequest.ActionCase.RESET_ALL -> true
            else -> false
        }
        check(validAction, "action")
    }

    fun result(request: ExecuteRequest, response: ExecuteResponse) {
        if (request.hasGetRuntimeConfig() && response.getRuntimeConfig.hasSelectorOverrides()) {
            val snapshot = response.getRuntimeConfig.selectorOverrides
            val names = mutableSetOf<String>()
            check(snapshot.controlRevision != 0L || snapshot.selectionsCount == 0, "snapshot.revision")
            check(snapshot.selectionsList.all {
                it.groupName.isNotBlank() && it.selectedMember.isNotBlank() && names.add(it.groupName)
            }, "snapshot.selections")
        }
        if (!request.hasSetSelectorGroupSelection()) return
        this.request(request)
        val command = request.setSelectorGroupSelection
        val result = response.setSelectorGroupSelection
        check(result.profileId == command.profileId && result.hasMutation(), "mutation.presence")
        check(result.controlRevision != 0L && result.controlRevision == command.expectedControlRevision + 1L &&
            result.appliesToNewConnections && result.closeExistingConnections == command.closeExistingConnections,
            "mutation.correlation")
    }
}
