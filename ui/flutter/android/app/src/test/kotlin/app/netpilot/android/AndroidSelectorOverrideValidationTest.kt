package app.netpilot.android

import app.netpilot.contract.v1.ExecuteRequest
import app.netpilot.contract.v1.ExecuteResponse
import app.netpilot.contract.v1.MutationReceipt
import app.netpilot.contract.v1.Operation
import app.netpilot.contract.v1.ResetAllGroupSelections
import app.netpilot.contract.v1.ResetGroupSelection
import app.netpilot.contract.v1.SelectGroupMember
import app.netpilot.contract.v1.SetSelectorGroupSelectionRequest
import app.netpilot.contract.v1.SetSelectorGroupSelectionResponse
import app.netpilot.contract.v1.LiveSelectorGroupState
import app.netpilot.contract.v1.ReadLiveSelectorGroupsResponse
import org.junit.Assert.assertNull
import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidSelectorOverrideValidationTest {
    @Test fun delayProbeUsesTwoNativeSnapshotsAndReturnsTheVerifiedGroupOnly() {
        val group = LiveSelectorGroupState.newBuilder()
            .setGroupName("Gateway").setNow("A").addAllEffectiveMembers(listOf("A", "B")).build()
        val before = ReadLiveSelectorGroupsResponse.newBuilder()
            .setTunnelRunning(true).setOwnerEpoch("owner").setProxyRevision(2)
            .addGroups(group).addGroups(group.toBuilder().setGroupName("Other")).build()
        val updated = group.toBuilder().putMemberLatencyMs("A", 16).build()
        var after = before.toBuilder().setGroups(0, updated).build()
        var current = true
        fun run(): Map<String, Any>? {
            var reads = 0
            var probes = 0
            val result = verifiedSelectorGroupProbe("profile", "Gateway", "owner", 2,
                read = { profile ->
                    assertEquals("profile", profile)
                    if (++reads == 1) before else after
                }, stillCurrent = { current }, probe = { probes++; mapOf("A" to 16) })
            assertEquals(if (current) 2 else 1, reads)
            assertEquals(if (current) 1 else 0, probes)
            return result
        }
        val result = checkNotNull(run())
        val verified = ReadLiveSelectorGroupsResponse.parseFrom(result["selectors"] as ByteArray)
        assertEquals(listOf(updated), verified.groupsList)
        assertEquals(mapOf("A" to 16, "B" to null), result["delays"])
        current = false
        assertNull(run())
        current = true
        assertNull(verifiedSelectorGroupProbe("profile", "Gateway", "owner", 2,
            read = { before }, stillCurrent = { current }, probe = { current = false; mapOf("A" to 16) }))
        current = true
        after = before.toBuilder().setGroups(0, updated.toBuilder().setNow("B")).build()
        assertNull(run())
        after = before.toBuilder().setOwnerEpoch("other").build()
        assertNull(run())
    }

    private fun base(revision: Long) = SetSelectorGroupSelectionRequest.newBuilder()
        .setProfileId("profile-home")
        .setExpectedConfigurationRevision("sha256:" + "a".repeat(64))
        .setExpectedControlRevision(revision)

    private fun execute(command: SetSelectorGroupSelectionRequest.Builder) =
        ExecuteRequest.newBuilder().setSetSelectorGroupSelection(command).build()

    @Test
    fun `OP166 binds all actions and explicit scalar presence to canonical fixtures`() {
        val select = execute(base(0).setCloseExistingConnections(false).setSelect(
            SelectGroupMember.newBuilder().setGroupName("自动 <&>").setMemberName("香港-A"),
        ))
        val resetGroup = execute(base(Long.MIN_VALUE).setCloseExistingConnections(true).setResetGroup(
            ResetGroupSelection.newBuilder().setGroupName("Auto"),
        ))
        val resetAll = execute(base(7).setResetAll(ResetAllGroupSelections.getDefaultInstance()))
        val fixtures = listOf(
            select to "0b083401dbda451c8007783661da1f72ba39bb8d05c989af80129b8d8d377456",
            resetGroup to "af9a436022974f1880db3e5a6901038a58d36eadae1f697f931885e6f441e2ee",
            resetAll to "fa571d5ba2364fb2c04b33681803b19528d97db75ce94da7306950d2fadafd81",
        )
        for ((request, expected) in fixtures) {
            assertEquals(Operation.OPERATION_SET_SELECTOR_GROUP_SELECTION, request.operationCase.coreMutationOperation())
            assertEquals(Operation.OPERATION_SET_SELECTOR_GROUP_SELECTION, request.operationCase.coreRuntimeOperation())
            assertEquals("sha256:$expected", AndroidControlV1MutationCanonicalizer.canonicalize(request).fingerprint)
        }
        assertTrue(AndroidControlV1MutationCanonicalizer.canonicalize(select).canonicalJSON.contains("\"close_existing_connections\":false"))
        assertTrue(AndroidControlV1MutationCanonicalizer.canonicalize(resetGroup).canonicalJSON.contains("\"expected_control_revision\":9223372036854775808"))
    }

    @Test
    fun `native selector bridge dispatches select reset group and reset all with the exact owner and close flag`() {
        val liveCalls = mutableListOf<List<Any>>()
        val control = AndroidMihomoSelectorControl(applyLive = { epoch, group, member, reset, all, close ->
            liveCalls += listOf(epoch, group, member, reset, all, close)
            "{}"
        })
        val owner = "rm1:${"a".repeat(32)}:1"
        control.apply(owner, base(0).setSelect(
            SelectGroupMember.newBuilder().setGroupName("Gateway").setMemberName("東京"),
        ).build())
        control.apply(owner, base(1).setCloseExistingConnections(true).setResetGroup(
            ResetGroupSelection.newBuilder().setGroupName("Gateway"),
        ).build())
        control.apply(owner, base(2).setResetAll(ResetAllGroupSelections.getDefaultInstance()).build())

        assertEquals(listOf(
            listOf(owner, "Gateway", "東京", false, false, false),
            listOf(owner, "Gateway", "", true, false, true),
            listOf(owner, "", "", false, true, false),
        ), liveCalls)
    }

    @Test
    fun `invalid selector commands fail before forwarding to Core`() {
        val all = ResetAllGroupSelections.getDefaultInstance()
        val invalid = listOf(
            base(0),
            base(0).setResetAll(all).clearExpectedControlRevision(),
            base(0).setResetAll(all).setExpectedConfigurationRevision("bad-config"),
            base(0).setResetGroup(ResetGroupSelection.newBuilder().setGroupName("  ")),
            base(0).setSelect(SelectGroupMember.newBuilder().setGroupName("Auto")),
        )
        for (command in invalid) {
            assertThrows(AndroidControlV1ProviderDataException::class.java) {
                AndroidControlV1MutationCanonicalizer.canonicalize(execute(command))
            }
        }
    }

    @Test
    fun `selector receipt must echo the requested intent and next unsigned revision`() {
        val command = execute(base(Long.MAX_VALUE).setCloseExistingConnections(true)
            .setResetAll(ResetAllGroupSelections.getDefaultInstance()))
        val result = SetSelectorGroupSelectionResponse.newBuilder()
            .setProfileId("profile-home")
            .setMutation(MutationReceipt.getDefaultInstance())
            .setControlRevision(Long.MIN_VALUE)
            .setAppliesToNewConnections(true)
            .setCloseExistingConnections(true)
            .build()
        fun response(value: SetSelectorGroupSelectionResponse.Builder) =
            ExecuteResponse.newBuilder().setSetSelectorGroupSelection(value).build()
        AndroidSelectorOverrideValidation.result(command, response(result.toBuilder()))
        val invalid = listOf(
            result.toBuilder().setControlRevision(Long.MAX_VALUE),
            result.toBuilder().setProfileId("other"),
            result.toBuilder().clearMutation(),
            result.toBuilder().setAppliesToNewConnections(false),
            result.toBuilder().setCloseExistingConnections(false),
        )
        for (value in invalid) {
            assertThrows(AndroidControlV1ProviderDataException::class.java) {
                AndroidSelectorOverrideValidation.result(command, response(value))
            }
        }
    }
}
