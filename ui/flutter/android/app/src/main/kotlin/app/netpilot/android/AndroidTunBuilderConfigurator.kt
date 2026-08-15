package app.netpilot.android

internal interface AndroidTunBuilderBaseTarget<NetworkRef> {
    fun setSession(name: String)
    fun setMtu(mtu: Int)
    fun setMetered(metered: Boolean)
    fun setUnderlyingNetworks(networks: List<NetworkRef>)
}

internal object AndroidTunBuilderConfigurator {
    const val SESSION_NAME = "NetPilot"
    const val UNDERLYING_NETWORK_WARNING = "unable to set VPN underlying network"

    fun <NetworkRef> configure(
        target: AndroidTunBuilderBaseTarget<NetworkRef>,
        mtu: Int,
        sdkInt: Int,
        androidM: Int,
        androidQ: Int,
        underlyingNetwork: NetworkRef?,
        logWarning: (String, Throwable) -> Unit = { _, _ -> },
    ) {
        target.setSession(SESSION_NAME)
        target.setMtu(mtu)
        if (sdkInt >= androidQ) {
            target.setMetered(false)
        }
        if (sdkInt >= androidM && underlyingNetwork != null) {
            try {
                target.setUnderlyingNetworks(listOf(underlyingNetwork))
            } catch (error: Throwable) {
                logWarning(UNDERLYING_NETWORK_WARNING, error)
                throw error
            }
        }
    }
}
