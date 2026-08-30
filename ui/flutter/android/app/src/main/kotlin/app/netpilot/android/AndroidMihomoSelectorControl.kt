package app.netpilot.android

import app.netpilot.contract.v1.SetSelectorGroupSelectionRequest
import app.netpilot.contract.v1.SetSelectorGroupSelectionRequest.ActionCase
import io.nekohasekai.mihomo.Mihomo
import org.json.JSONObject

internal class AndroidMihomoSelectorControl(
    private val runtimeSnapshots: AndroidRuntimeSnapshotProvider = AndroidNetpilotRuntimeSnapshotProvider,
    private val applyInitial: (String) -> String = Mihomo::applyInitialSelectorOverridesJSON,
    private val applyLive: (String, String, String, Boolean, Boolean, Boolean) -> String =
        Mihomo::applySelectorGroupSelectionJSON,
) {
    fun replay(profileID: String): Long {
        val snapshot = runtimeSnapshots.read(profileID)
        check(snapshot.profileID == profileID) { "selector replay returned a different profile" }
        applyInitial(JSONObject(snapshot.selectorOverrides).toString())
        return snapshot.selectorControlRevision
    }

    fun apply(ownerEpoch: String, command: SetSelectorGroupSelectionRequest) {
        val action = command.actionCase
        val (group, member) = when (action) {
            ActionCase.SELECT -> command.select.groupName to command.select.memberName
            ActionCase.RESET_GROUP -> command.resetGroup.groupName to ""
            ActionCase.RESET_ALL -> "" to ""
            else -> error("committed selector command omitted its action")
        }
        applyLive(
            ownerEpoch, group, member, action == ActionCase.RESET_GROUP, action == ActionCase.RESET_ALL,
            command.closeExistingConnections,
        )
    }
}
