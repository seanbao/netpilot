package app.netpilot.android

import android.os.Build

internal data class AndroidTunRoutePrefixSpec(
    val address: String,
    val prefix: Int,
)

internal data class AndroidTunPackagePlan(
    val includedPackages: List<String>,
    val excludedPackages: List<String>,
    val selfExcluded: Boolean,
)

internal data class AndroidTunPlan(
    val addresses: List<AndroidTunRoutePrefixSpec>,
    val dnsServers: List<String>,
    val routes: List<AndroidTunRoutePrefixSpec>,
    val packagePlan: AndroidTunPackagePlan,
)

internal object AndroidTunPlanner {
    fun plan(
        autoRoute: Boolean,
        sdkInt: Int,
        ownPackageName: String,
        inet4Addresses: List<AndroidTunRoutePrefixSpec>,
        inet6Addresses: List<AndroidTunRoutePrefixSpec>,
        dnsServers: List<String>,
        inet4RouteAddresses: List<AndroidTunRoutePrefixSpec>,
        inet6RouteAddresses: List<AndroidTunRoutePrefixSpec>,
        inet4RouteRanges: List<AndroidTunRoutePrefixSpec>,
        inet6RouteRanges: List<AndroidTunRoutePrefixSpec>,
        includedPackages: List<String>,
        excludedPackages: List<String>,
    ): AndroidTunPlan {
        if (!autoRoute) {
            return AndroidTunPlan(
                addresses = inet4Addresses + inet6Addresses,
                dnsServers = emptyList(),
                routes = emptyList(),
                packagePlan = AndroidTunPackagePlan(
                    includedPackages = emptyList(),
                    excludedPackages = emptyList(),
                    selfExcluded = false,
                ),
            )
        }
        val routes = mutableListOf<AndroidTunRoutePrefixSpec>()
        routes += routesOrFallback(inet4RouteAddresses, "0.0.0.0", inet4Addresses.isNotEmpty())
        routes += routesOrFallback(inet6RouteAddresses, "::", inet6Addresses.isNotEmpty())
        if (sdkInt < Build.VERSION_CODES.TIRAMISU) {
            routes += inet4RouteRanges
            routes += inet6RouteRanges
        }
        return AndroidTunPlan(
            addresses = inet4Addresses + inet6Addresses,
            dnsServers = dnsServers,
            routes = routes,
            packagePlan = packagePlan(
                ownPackageName = ownPackageName,
                includedPackages = includedPackages,
                excludedPackages = excludedPackages,
            ),
        )
    }

    private fun routesOrFallback(
        routes: List<AndroidTunRoutePrefixSpec>,
        fallbackAddress: String,
        useFallback: Boolean,
    ): List<AndroidTunRoutePrefixSpec> {
        if (routes.isNotEmpty()) {
            return routes
        }
        if (useFallback && fallbackAddress.isNotEmpty()) {
            return listOf(AndroidTunRoutePrefixSpec(fallbackAddress, 0))
        }
        return emptyList()
    }

    private fun packagePlan(
        ownPackageName: String,
        includedPackages: List<String>,
        excludedPackages: List<String>,
    ): AndroidTunPackagePlan {
        /*
         * Mihomo's system stack terminates captured TCP inside this process. Its translated reply
         * must therefore enter the VPN again before reverse NAT can restore the client flow.
         * Excluding our UID (or omitting it from an allow-list) bypasses that return path: Mihomo
         * observes outbound/downstream bytes, while the originating Android application times out.
         *
         * Real upstream sockets are the only traffic that must bypass the VPN. The Go runtime
         * protects those sockets individually through VpnService.protect().
         */
        val included = if (includedPackages.isEmpty() || ownPackageName in includedPackages) {
            includedPackages
        } else {
            includedPackages + ownPackageName
        }
        val excluded = excludedPackages.filterNot { it == ownPackageName }
        require(included.isEmpty() || excluded.isEmpty()) {
            "Android VPN package allow-list and deny-list cannot be combined"
        }
        return AndroidTunPackagePlan(
            includedPackages = included,
            excludedPackages = excluded,
            selfExcluded = false,
        )
    }
}
