package app.netpilot.android

import app.netpilot.contract.v1.AppVpnScope
import app.netpilot.contract.v1.AppVpnScopeMode
import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Test

class AndroidAppVpnScopeTest {
    @Test fun rejectsUnknownEmptyInclusionAndDuplicatePackages() {
        for (scope in listOf(
            AppVpnScope.getDefaultInstance(),
            AppVpnScope.newBuilder().setMode(AppVpnScopeMode.APP_VPN_SCOPE_MODE_INCLUDE).build(),
            AppVpnScope.newBuilder().setMode(AppVpnScopeMode.APP_VPN_SCOPE_MODE_INCLUDE)
                .addAllPackageNames(listOf("org.browser.app", "org.browser.app")).build(),
            AppVpnScope.newBuilder().setMode(AppVpnScopeMode.APP_VPN_SCOPE_MODE_ALL)
                .addPackageNames("org.browser.app").build(),
        )) assertThrows(IllegalArgumentException::class.java) { AndroidAppVpnScope.fromProto(scope) }
    }

    @Test fun selectedAppsFeedBuilderPlanWithoutExcludingSystemStackOwner() {
        val scope = AndroidAppVpnScope.fromProto(AppVpnScope.newBuilder()
            .setMode(AppVpnScopeMode.APP_VPN_SCOPE_MODE_INCLUDE).addPackageNames("org.browser.app").build())
        val plan = AndroidMihomoTunSpec.plan(29, "app.netpilot.android", scope)
        assertEquals(listOf("org.browser.app", "app.netpilot.android"), plan.packagePlan.includedPackages)
        val excluded = AndroidMihomoTunSpec.plan(29, "app.netpilot.android", AndroidAppVpnScope(
            excludedPackages = listOf("org.browser.app", "app.netpilot.android")))
        assertEquals(listOf("org.browser.app"), excluded.packagePlan.excludedPackages)
    }
}
