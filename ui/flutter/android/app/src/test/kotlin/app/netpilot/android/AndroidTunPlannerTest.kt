package app.netpilot.android

import android.os.Build
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidTunPlannerTest {
    @Test
    fun autoRouteAddsFallbackDefaultRoutesWhenAddressFamilyExists() {
        val plan = AndroidTunPlanner.plan(
            autoRoute = true,
            sdkInt = Build.VERSION_CODES.S,
            ownPackageName = "app.netpilot.android",
            inet4Addresses = listOf(route("172.19.0.1", 30)),
            inet6Addresses = listOf(route("fdfe:dcba:9876::1", 126)),
            dnsServers = listOf("172.19.0.2"),
            inet4RouteAddresses = emptyList(),
            inet6RouteAddresses = emptyList(),
            inet4RouteRanges = emptyList(),
            inet6RouteRanges = emptyList(),
            includedPackages = emptyList(),
            excludedPackages = emptyList(),
        )

        assertEquals(
            listOf(route("172.19.0.1", 30), route("fdfe:dcba:9876::1", 126)),
            plan.addresses,
        )
        assertEquals(listOf("172.19.0.2"), plan.dnsServers)
        assertEquals(listOf(route("0.0.0.0", 0), route("::", 0)), plan.routes)
        assertEquals(emptyList<String>(), plan.packagePlan.excludedPackages)
        assertFalse(plan.packagePlan.selfExcluded)
    }

    @Test
    fun explicitRoutesSuppressFallbackAndPreTiramisuKeepsRouteRanges() {
        val plan = AndroidTunPlanner.plan(
            autoRoute = true,
            sdkInt = Build.VERSION_CODES.S,
            ownPackageName = "app.netpilot.android",
            inet4Addresses = listOf(route("172.19.0.1", 30)),
            inet6Addresses = emptyList(),
            dnsServers = emptyList(),
            inet4RouteAddresses = listOf(route("10.0.0.0", 8)),
            inet6RouteAddresses = emptyList(),
            inet4RouteRanges = listOf(route("192.168.0.0", 16)),
            inet6RouteRanges = listOf(route("fc00::", 7)),
            includedPackages = emptyList(),
            excludedPackages = listOf("other.app"),
        )

        assertEquals(
            listOf(
                route("10.0.0.0", 8),
                route("192.168.0.0", 16),
                route("fc00::", 7),
            ),
            plan.routes,
        )
        assertEquals(listOf("other.app"), plan.packagePlan.excludedPackages)
        assertFalse(plan.packagePlan.selfExcluded)
    }

    @Test
    fun tiramisuAndAboveSkipsRouteRanges() {
        val plan = AndroidTunPlanner.plan(
            autoRoute = true,
            sdkInt = Build.VERSION_CODES.TIRAMISU,
            ownPackageName = "app.netpilot.android",
            inet4Addresses = listOf(route("172.19.0.1", 30)),
            inet6Addresses = emptyList(),
            dnsServers = emptyList(),
            inet4RouteAddresses = listOf(route("10.0.0.0", 8)),
            inet6RouteAddresses = emptyList(),
            inet4RouteRanges = listOf(route("192.168.0.0", 16)),
            inet6RouteRanges = emptyList(),
            includedPackages = emptyList(),
            excludedPackages = emptyList(),
        )

        assertEquals(listOf(route("10.0.0.0", 8)), plan.routes)
    }

    @Test
    fun includePackagesAlwaysKeepSystemStackOwnerInsideVpn() {
        val includedOnly = AndroidTunPlanner.plan(
            autoRoute = true,
            sdkInt = Build.VERSION_CODES.S,
            ownPackageName = "app.netpilot.android",
            inet4Addresses = emptyList(),
            inet6Addresses = emptyList(),
            dnsServers = emptyList(),
            inet4RouteAddresses = emptyList(),
            inet6RouteAddresses = emptyList(),
            inet4RouteRanges = emptyList(),
            inet6RouteRanges = emptyList(),
            includedPackages = listOf("browser.app"),
            excludedPackages = emptyList(),
        )

        assertEquals(
            listOf("browser.app", "app.netpilot.android"),
            includedOnly.packagePlan.includedPackages,
        )
        assertEquals(emptyList<String>(), includedOnly.packagePlan.excludedPackages)
        assertFalse(includedOnly.packagePlan.selfExcluded)

        val explicitExcluded = AndroidTunPlanner.plan(
            autoRoute = true,
            sdkInt = Build.VERSION_CODES.S,
            ownPackageName = "app.netpilot.android",
            inet4Addresses = emptyList(),
            inet6Addresses = emptyList(),
            dnsServers = emptyList(),
            inet4RouteAddresses = emptyList(),
            inet6RouteAddresses = emptyList(),
            inet4RouteRanges = emptyList(),
            inet6RouteRanges = emptyList(),
            includedPackages = listOf("browser.app"),
            excludedPackages = listOf("app.netpilot.android"),
        )

        assertEquals(
            listOf("browser.app", "app.netpilot.android"),
            explicitExcluded.packagePlan.includedPackages,
        )
        assertEquals(emptyList<String>(), explicitExcluded.packagePlan.excludedPackages)
        assertFalse(explicitExcluded.packagePlan.selfExcluded)
    }

    @Test(expected = IllegalArgumentException::class)
    fun packageAllowListAndDenyListFailClosedInsteadOfReachingVpnBuilder() {
        AndroidTunPlanner.plan(
            autoRoute = true,
            sdkInt = Build.VERSION_CODES.S,
            ownPackageName = "app.netpilot.android",
            inet4Addresses = listOf(route("172.19.0.1", 30)),
            inet6Addresses = emptyList(),
            dnsServers = listOf("172.19.0.2"),
            inet4RouteAddresses = emptyList(),
            inet6RouteAddresses = emptyList(),
            inet4RouteRanges = emptyList(),
            inet6RouteRanges = emptyList(),
            includedPackages = listOf("browser.app"),
            excludedPackages = listOf("other.app"),
        )
    }

    @Test
    fun autoRouteDisabledOnlyKeepsTunnelAddresses() {
        val plan = AndroidTunPlanner.plan(
            autoRoute = false,
            sdkInt = Build.VERSION_CODES.S,
            ownPackageName = "app.netpilot.android",
            inet4Addresses = listOf(route("172.19.0.1", 30)),
            inet6Addresses = emptyList(),
            dnsServers = listOf("172.19.0.2"),
            inet4RouteAddresses = listOf(route("0.0.0.0", 0)),
            inet6RouteAddresses = emptyList(),
            inet4RouteRanges = emptyList(),
            inet6RouteRanges = emptyList(),
            includedPackages = emptyList(),
            excludedPackages = listOf("app.netpilot.android"),
        )

        assertEquals(listOf(route("172.19.0.1", 30)), plan.addresses)
        assertEquals(emptyList<String>(), plan.dnsServers)
        assertEquals(emptyList<AndroidTunRoutePrefixSpec>(), plan.routes)
        assertEquals(emptyList<String>(), plan.packagePlan.excludedPackages)
        assertFalse(plan.packagePlan.selfExcluded)
    }

    private fun route(address: String, prefix: Int): AndroidTunRoutePrefixSpec =
        AndroidTunRoutePrefixSpec(address, prefix)
}
