package app.netpilot.android

import android.content.Context
import android.os.PowerManager

/** Binds one probe admission to the exact physical context used by OP123. */
internal class AndroidRuntimeProbeEnvironmentProvider(
    private val currentContext: () -> AndroidRoutingNetworkContext?,
    private val isInteractive: () -> Boolean,
    private val isDeviceIdle: () -> Boolean,
) {
    fun snapshot(
        contextID: String,
        plannedContext: AndroidRoutingNetworkContext?,
    ): RuntimeProbeEnvironment? {
        val planned = plannedContext ?: return null
        if (currentContext() != planned) return null
        return RuntimeProbeEnvironment(
            contextID = contextID,
            transport = planned.transport.toProbeTransport(),
            metered = planned.metered,
            interactive = isInteractive(),
            deviceIdle = isDeviceIdle(),
        )
    }

    companion object {
        fun create(context: Context): AndroidRuntimeProbeEnvironmentProvider {
            val powerManager = context.applicationContext
                .getSystemService(Context.POWER_SERVICE) as PowerManager
            return AndroidRuntimeProbeEnvironmentProvider(
                currentContext = AndroidRoutingNetworkContextAuthority::snapshot,
                isInteractive = powerManager::isInteractive,
                isDeviceIdle = powerManager::isDeviceIdleMode,
            )
        }
    }
}

internal fun AndroidRoutingNetworkTransport.toProbeTransport(): RuntimeProbeTransport = when (this) {
    AndroidRoutingNetworkTransport.WIFI -> RuntimeProbeTransport.Wifi
    AndroidRoutingNetworkTransport.ETHERNET -> RuntimeProbeTransport.Ethernet
    AndroidRoutingNetworkTransport.CELLULAR -> RuntimeProbeTransport.Cellular
    AndroidRoutingNetworkTransport.OTHER -> RuntimeProbeTransport.Other
}
