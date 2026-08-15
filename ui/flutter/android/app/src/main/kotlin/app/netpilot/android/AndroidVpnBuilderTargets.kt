package app.netpilot.android

import android.net.Network
import android.net.VpnService
import android.os.Build

internal class AndroidVpnBuilderTunPlanTarget(
    private val builder: VpnService.Builder,
) : AndroidTunPlanTarget {
    override fun addAddress(address: String, prefix: Int) = builder.addAddress(address, prefix).let { }
    override fun addDnsServer(address: String) = builder.addDnsServer(address).let { }
    override fun addRoute(address: String, prefix: Int) = builder.addRoute(address, prefix).let { }
    override fun addAllowedApplication(packageName: String) = builder.addAllowedApplication(packageName).let { }
    override fun addDisallowedApplication(packageName: String) = builder.addDisallowedApplication(packageName).let { }
}

internal class AndroidVpnBuilderBaseTarget(
    private val builder: VpnService.Builder,
) : AndroidTunBuilderBaseTarget<Network> {
    override fun setSession(name: String) = builder.setSession(name).let { }
    override fun setMtu(mtu: Int) = builder.setMtu(mtu).let { }
    override fun setMetered(metered: Boolean) {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.Q) {
            error("VPN metered policy requires Android 10+")
        }
        builder.setMetered(metered)
    }
    override fun setUnderlyingNetworks(networks: List<Network>) =
        builder.setUnderlyingNetworks(networks.toTypedArray()).let { }
}
