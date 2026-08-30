package app.netpilot.android

import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.ErrorOrigin
import app.netpilot.contract.v1.LiveSelectorGroupState
import app.netpilot.contract.v1.ReadLiveSelectorGroupsResponse
import app.netpilot.contract.v1.SetSelectorGroupSelectionRequest
import app.netpilot.contract.v1.SetSelectorGroupSelectionRequest.ActionCase
import io.nekohasekai.mihomo.Mihomo
import org.json.JSONObject

internal fun interface AndroidControlV1LiveSelectorGroups {
    fun readLiveSelectorGroups(profileID: String): ReadLiveSelectorGroupsResponse
}

internal data class AndroidSelectorControlState(
    val revision: Long = 0L,
    val overriddenGroups: Set<String> = emptySet(),
)

internal class AndroidMihomoSelectorControl(
    private val runtimeSnapshots: AndroidRuntimeSnapshotProvider = AndroidNetpilotRuntimeSnapshotProvider,
    private val applyInitial: (String) -> String = Mihomo::applyInitialSelectorOverridesJSON,
    private val applyLive: (String, String, String, Boolean, Boolean, Boolean) -> String =
        Mihomo::applySelectorGroupSelectionJSON,
    private val readLive: (String) -> String = Mihomo::readLiveSelectorGroupsJSON,
) {
    fun readLiveSelectorGroups(ownerEpoch: String): ReadLiveSelectorGroupsResponse {
        val encoded = try {
            readLive(ownerEpoch)
        } catch (_: Exception) {
            throw AndroidControlV1OperationException(
                ErrorCode.ERROR_CODE_UNAVAILABLE,
                ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
                "Live selector groups are temporarily unavailable",
                retryable = true,
            )
        }
        val snapshot = JSONObject(encoded)
        val groups = snapshot.getJSONArray("groups")
        if (!snapshot.getBoolean("tunnel_running")) {
            check(groups.length() == 0 && !snapshot.has("owner_epoch") && !snapshot.has("proxy_revision"))
            return ReadLiveSelectorGroupsResponse.getDefaultInstance()
        }
        val epoch = snapshot.getString("owner_epoch")
        val revision = java.lang.Long.parseUnsignedLong(snapshot.getString("proxy_revision"))
        check(epoch == ownerEpoch && AndroidPrestackObservationContext.validEpoch(epoch) && revision != 0L)
        return ReadLiveSelectorGroupsResponse.newBuilder()
            .setTunnelRunning(true)
            .setOwnerEpoch(epoch)
            .setProxyRevision(revision)
            .apply {
                val names = mutableSetOf<String>()
                for (i in 0 until groups.length()) {
                    val group = groups.getJSONObject(i)
                    val name = group.getString("group_name")
                    val now = group.getString("now")
                    val members = group.getJSONArray("effective_members")
                    val implicitGlobal = group.getBoolean("implicit_global")
                    check(name.isNotBlank() && names.add(name) && now.isNotBlank() &&
                        members.length() in 1..512 && (!implicitGlobal || name == "GLOBAL"))
                    val effective = (0 until members.length()).map(members::getString)
                    val uniqueMembers = effective.toSet()
                    check(effective.none(String::isBlank) && uniqueMembers.size == effective.size &&
                        (now in uniqueMembers || effective.size == 512))
                    val state = LiveSelectorGroupState.newBuilder()
                        .setGroupName(name)
                        .setNow(now)
                        .setDefaultSelected(group.getString("default_selected"))
                        .addAllEffectiveMembers(effective)
                        .setUsesProvider(group.getBoolean("uses_provider"))
                        .setImplicitGlobal(implicitGlobal)
                    group.optJSONObject("member_latency_ms")?.let { delays ->
                        for (member in delays.keys()) {
                            val delay = delays.getInt(member)
                            check(member in uniqueMembers && delay in 1..65535)
                            state.putMemberLatencyMs(member, delay)
                        }
                    }
                    addGroups(state)
                }
            }.build()
    }

    fun replay(profileID: String): AndroidSelectorControlState {
        val snapshot = runtimeSnapshots.read(profileID)
        check(snapshot.profileID == profileID) { "selector replay returned a different profile" }
        if (snapshot.selectorOverrides.isNotEmpty()) {
            applyInitial(JSONObject(snapshot.selectorOverrides).toString())
        }
        return AndroidSelectorControlState(snapshot.selectorControlRevision, snapshot.selectorOverrides.keys.toSet())
    }

    fun applyOverride(ownerEpoch: String, group: String, member: String?) {
        applyLive(ownerEpoch, group, member.orEmpty(), member == null, false, false)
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
