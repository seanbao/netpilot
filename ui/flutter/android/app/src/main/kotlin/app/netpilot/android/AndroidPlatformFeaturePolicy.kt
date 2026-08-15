package app.netpilot.android

internal data class AndroidSystemProxyState(
    val available: Boolean,
    val enabled: Boolean,
)

internal object AndroidPlatformFeaturePolicy {
    const val NATIVE_CRASH_MESSAGE = "native crash requested"

    fun systemProxyState(): AndroidSystemProxyState {
        return AndroidSystemProxyState(available = false, enabled = false)
    }

    fun setSystemProxyEnabled(enabled: Boolean) {
        // Android runner currently does not manage the OS system proxy.
    }

    fun triggerNativeCrash(): Nothing {
        error(NATIVE_CRASH_MESSAGE)
    }

    fun writeDebugMessage(message: String, logger: (String) -> Unit) {
        logger(message)
    }

    fun useProcFS(sdkInt: Int, androidQ: Int): Boolean {
        return sdkInt < androidQ
    }

    fun underNetworkExtension(): Boolean = false

    fun includeAllNetworks(): Boolean = false

    fun readWifiState(): Nothing? = null

    fun clearDnsCache() {
    }

    fun startNeighborMonitor() {
    }

    fun closeNeighborMonitor() {
    }

    fun registerMyInterface(name: String) {
    }

    fun tailscaleHostname(model: String?): String {
        return model ?: "android"
    }
}
