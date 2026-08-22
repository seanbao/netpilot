package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidTunPlanApplierTest {
    @Test
    fun productionCapabilityInstallsBothDefaultRoutesWithoutBypassingTheApp() {
        val target = RecordingTunPlanTarget()
        val result = AndroidTunPlanApplier.apply(
            AndroidMihomoTunSpec.plan(sdkInt = 29, ownPackageName = "app.netpilot.android"),
            target,
        )
        assertEquals(
            listOf(
                "address:172.19.0.1/30",
                "address:fdfe:dcba:9876::1/126",
                "dns:172.19.0.2",
                "dns:fdfe:dcba:9876::2",
                "route:0.0.0.0/0",
                "route:::/0",
            ),
            target.calls,
        )
        assertFalse(result.selfExcluded)
    }

    @Test
    fun appliesAddressesDnsRoutesAndPackagesInOrder() {
        val target = RecordingTunPlanTarget()
        val result = AndroidTunPlanApplier.apply(
            plan = AndroidTunPlan(
                addresses = listOf(route("172.19.0.1", 30), route("fdfe::1", 126)),
                dnsServers = listOf("172.19.0.2"),
                routes = listOf(route("0.0.0.0", 0), route("::", 0)),
                packagePlan = AndroidTunPackagePlan(
                    includedPackages = listOf("browser.app"),
                    excludedPackages = listOf("app.netpilot.android"),
                    selfExcluded = true,
                ),
            ),
            target = target,
        )

        assertEquals(
            listOf(
                "address:172.19.0.1/30",
                "address:fdfe::1/126",
                "dns:172.19.0.2",
                "route:0.0.0.0/0",
                "route:::/0",
                "allow:browser.app",
                "disallow:app.netpilot.android",
            ),
            target.calls,
        )
        assertTrue(result.selfExcluded)
    }

    @Test
    fun ignoresPackageFailuresClassifiedAsMissing() {
        val missing = IllegalArgumentException("missing package")
        val target = RecordingTunPlanTarget(
            failures = mapOf(
                "allow:missing.allowed" to missing,
                "disallow:missing.disallowed" to missing,
            ),
        )

        AndroidTunPlanApplier.apply(
            plan = AndroidTunPlan(
                addresses = emptyList(),
                dnsServers = emptyList(),
                routes = emptyList(),
                packagePlan = AndroidTunPackagePlan(
                    includedPackages = listOf("missing.allowed", "browser.app"),
                    excludedPackages = listOf("missing.disallowed", "app.netpilot.android"),
                    selfExcluded = true,
                ),
            ),
            target = target,
            isMissingPackage = { it === missing },
        )

        assertEquals(
            listOf(
                "allow:missing.allowed",
                "allow:browser.app",
                "disallow:missing.disallowed",
                "disallow:app.netpilot.android",
            ),
            target.calls,
        )
    }

    @Test
    fun systemStackPackagePlanNeverDisallowsOwningApplication() {
        val target = RecordingTunPlanTarget()
        val plan = AndroidTunPlanner.plan(
            autoRoute = true,
            sdkInt = 35,
            ownPackageName = "app.netpilot.android",
            inet4Addresses = listOf(route("172.19.0.1", 30)),
            inet6Addresses = emptyList(),
            dnsServers = listOf("172.19.0.2"),
            inet4RouteAddresses = emptyList(),
            inet6RouteAddresses = emptyList(),
            inet4RouteRanges = emptyList(),
            inet6RouteRanges = emptyList(),
            includedPackages = emptyList(),
            excludedPackages = listOf("other.app", "app.netpilot.android"),
        )

        val result = AndroidTunPlanApplier.apply(plan, target)

        assertEquals(
            listOf(
                "address:172.19.0.1/30",
                "dns:172.19.0.2",
                "route:0.0.0.0/0",
                "disallow:other.app",
            ),
            target.calls,
        )
        assertFalse(result.selfExcluded)
    }

    @Test(expected = IllegalStateException::class)
    fun rethrowsUnexpectedPackageFailures() {
        AndroidTunPlanApplier.apply(
            plan = AndroidTunPlan(
                addresses = emptyList(),
                dnsServers = emptyList(),
                routes = emptyList(),
                packagePlan = AndroidTunPackagePlan(
                    includedPackages = listOf("browser.app"),
                    excludedPackages = emptyList(),
                    selfExcluded = false,
                ),
            ),
            target = RecordingTunPlanTarget(
                failures = mapOf("allow:browser.app" to IllegalStateException("boom")),
            ),
            isMissingPackage = { false },
        )
    }

    private fun route(address: String, prefix: Int): AndroidTunRoutePrefixSpec =
        AndroidTunRoutePrefixSpec(address, prefix)
}

private class RecordingTunPlanTarget(
    private val failures: Map<String, Throwable> = emptyMap(),
) : AndroidTunPlanTarget {
    val calls = mutableListOf<String>()

    override fun addAddress(address: String, prefix: Int) {
        calls += "address:$address/$prefix"
    }

    override fun addDnsServer(address: String) {
        calls += "dns:$address"
    }

    override fun addRoute(address: String, prefix: Int) {
        calls += "route:$address/$prefix"
    }

    override fun addAllowedApplication(packageName: String) {
        callPackage("allow", packageName)
    }

    override fun addDisallowedApplication(packageName: String) {
        callPackage("disallow", packageName)
    }

    private fun callPackage(operation: String, packageName: String) {
        val key = "$operation:$packageName"
        calls += key
        failures[key]?.let { throw it }
    }
}
