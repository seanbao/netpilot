package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Test

class NativeNotificationTextTest {
    @Test
    fun nativeNotificationTextDefaultsToChinese() {
        assertEquals("启动中", nativeNotificationText(null, NativeNotificationText.STARTING_TITLE))
        assertEquals("断开连接", nativeNotificationText("zh", NativeNotificationText.STOP_ACTION))
        assertEquals("NetPilot 已更新路由", nativeNotificationText("ZH", NativeNotificationText.ROUTING_UPDATED_BODY))
    }

    @Test
    fun nativeNotificationTextUsesEnglishWhenRequested() {
        assertEquals("Starting", nativeNotificationText("en", NativeNotificationText.STARTING_TITLE))
        assertEquals("Disconnect", nativeNotificationText("en", NativeNotificationText.STOP_ACTION))
        assertEquals("NetPilot updated routing", nativeNotificationText("en", NativeNotificationText.ROUTING_UPDATED_BODY))
    }

    @Test
    fun nativeNotificationCopyFollowsStatusAndLanguage() {
        assertEquals(
            NativeNotificationCopy("启动中", "正在准备 NetPilot VPN"),
            nativeNotificationCopyForStatus("zh", "starting"),
        )
        assertEquals(
            NativeNotificationCopy("Running", "NetPilot VPN is active"),
            nativeNotificationCopyForStatus("en", "running"),
        )
        assertEquals(null, nativeNotificationCopyForStatus("zh", "stopped"))
    }
}
