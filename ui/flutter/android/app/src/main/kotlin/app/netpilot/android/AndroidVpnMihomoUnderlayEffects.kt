package app.netpilot.android

import android.net.Network
import android.net.VpnService
import io.nekohasekai.mihomo.Mihomo

/**
 * Production adapter from the underlay transaction boundary to Android and Mihomo side effects.
 *
 * [VpnService.setUnderlyingNetworks] accepts a nullable `Network[]` in the local Android SDK
 * stubs. A non-null singleton selects the exact committed physical route; `null` restores Android's
 * default underlay selection. Mihomo's local gomobile API uses a comma-separated non-empty value
 * for publication and an empty string for explicit clearing.
 *
 * The injectable functions keep the adapter's ordering and failure semantics host-testable without
 * constructing Android framework objects. Production callers should use [forVpnService].
 */
internal class AndroidVpnMihomoUnderlayEffects<NetworkValue : Any>(
    private val setUnderlyingNetworks: (List<NetworkValue>?) -> Boolean,
    private val updateSystemDns: (String) -> Unit,
    private val platformRouteReleased: (AndroidVpnPhysicalEpoch) -> Boolean = { false },
    private val beforeUnderlayChange: () -> Unit = {},
    private val publishSystemDNS: (AndroidUnderlayKey, String) -> Unit = { _, value -> updateSystemDns(value) },
) : AndroidUnderlayEffects<NetworkValue> {
    override fun setVpnUnderlay(
        key: AndroidUnderlayKey,
        network: NetworkValue,
    ): Result<Unit> = capture {
        beforeUnderlayChange()
        check(setUnderlyingNetworks(listOf(network))) {
            "VpnService rejected underlay network ${key.networkHandle}"
        }
    }

    override fun publishMihomoDns(
        key: AndroidUnderlayKey,
        dnsServers: List<String>,
    ): Result<Unit> = capture {
        require(dnsServers.isNotEmpty()) {
            "Mihomo DNS publication for network ${key.networkHandle} must not be empty"
        }
        publishSystemDNS(key, dnsServers.joinToString(","))
    }

    override fun clearAppliedRoute(physicalEpoch: AndroidVpnPhysicalEpoch): Result<Unit> {
        var firstFailure: Throwable? = null

        fun attempt(action: () -> Unit) {
            try {
                action()
            } catch (failure: Throwable) {
                val primary = firstFailure
                if (primary == null) {
                    firstFailure = failure
                } else if (failure !== primary) {
                    primary.addSuppressed(failure)
                } else {
                    primary.addSuppressed(
                        IllegalStateException(
                            "underlay reset and Mihomo DNS clear returned the same failure",
                            failure,
                        ),
                    )
                }
            }
        }

        /*
         * null restores framework-selected default underlays; an empty array means no underlay.
         * Android may reject resets after the exact interface closes or onRevoke detaches its
         * owner. In either case only the framework reset is unnecessary; Mihomo DNS still belongs
         * to this cleanup.
         */
        attempt(beforeUnderlayChange)
        attempt {
            if (!platformRouteReleased(physicalEpoch)) {
                check(setUnderlyingNetworks(null)) {
                    "VpnService rejected underlay reset"
                }
            }
        }
        // Always clear Mihomo even when the framework reset failed.
        attempt {
            updateSystemDns("")
        }

        return firstFailure?.let(Result.Companion::failure) ?: Result.success(Unit)
    }

    private fun capture(action: () -> Unit): Result<Unit> =
        try {
            action()
            Result.success(Unit)
        } catch (failure: Throwable) {
            Result.failure(failure)
        }

    companion object {
        fun forVpnService(
            vpnService: VpnService,
            platformRouteReleased: (AndroidVpnPhysicalEpoch) -> Boolean = { false },
        ): AndroidVpnMihomoUnderlayEffects<Network> =
            AndroidVpnMihomoUnderlayEffects(
                setUnderlyingNetworks = { networks ->
                    vpnService.setUnderlyingNetworks(networks?.toTypedArray())
                },
                updateSystemDns = Mihomo::updateSystemDNS,
                platformRouteReleased = platformRouteReleased,
                beforeUnderlayChange = AndroidDNSAppliedContextAuthority::invalidate,
                publishSystemDNS = { key, servers ->
                    val token = Mihomo.updateSystemDNSForObservation(servers)
                    AndroidDNSAppliedContextAuthority.publish(key, token)
                },
            )
    }
}
