package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Test

class AndroidPlatformFeaturePolicyTest {
    @Test
    fun systemProxyIsUnavailableByDefault() {
        val state = AndroidPlatformFeaturePolicy.systemProxyState()

        assertFalse(state.available)
        assertFalse(state.enabled)
    }

    @Test
    fun systemProxyToggleIsANoOp() {
        AndroidPlatformFeaturePolicy.setSystemProxyEnabled(true)
        AndroidPlatformFeaturePolicy.setSystemProxyEnabled(false)
    }

    @Test
    fun nativeCrashReportsStableMessage() {
        try {
            AndroidPlatformFeaturePolicy.triggerNativeCrash()
            fail("expected native crash request to throw")
        } catch (error: IllegalStateException) {
            assertEquals(AndroidPlatformFeaturePolicy.NATIVE_CRASH_MESSAGE, error.message)
        }
    }

    @Test
    fun debugMessageIsForwardedToLogger() {
        val messages = mutableListOf<String>()

        AndroidPlatformFeaturePolicy.writeDebugMessage("hello") { message ->
            messages.add(message)
        }

        assertEquals(listOf("hello"), messages)
    }

    @Test
    fun procFsIsOnlyUsedBeforeAndroidQ() {
        assertTrue(AndroidPlatformFeaturePolicy.useProcFS(sdkInt = 28, androidQ = 29))
        assertFalse(AndroidPlatformFeaturePolicy.useProcFS(sdkInt = 29, androidQ = 29))
        assertFalse(AndroidPlatformFeaturePolicy.useProcFS(sdkInt = 36, androidQ = 29))
    }

    @Test
    fun fixedAndroidNetworkFlagsAreDisabled() {
        assertFalse(AndroidPlatformFeaturePolicy.underNetworkExtension())
        assertFalse(AndroidPlatformFeaturePolicy.includeAllNetworks())
    }

    @Test
    fun wifiStateAndCachesAreNoOps() {
        assertNull(AndroidPlatformFeaturePolicy.readWifiState())
        AndroidPlatformFeaturePolicy.clearDnsCache()
    }

    @Test
    fun neighborAndInterfaceHooksAreNoOps() {
        AndroidPlatformFeaturePolicy.startNeighborMonitor()
        AndroidPlatformFeaturePolicy.closeNeighborMonitor()
        AndroidPlatformFeaturePolicy.registerMyInterface("tun0")
    }

    @Test
    fun tailscaleHostnameUsesModelOrFallback() {
        assertEquals("OPPO PLP120", AndroidPlatformFeaturePolicy.tailscaleHostname("OPPO PLP120"))
        assertEquals("android", AndroidPlatformFeaturePolicy.tailscaleHostname(null))
    }
}
