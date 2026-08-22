package app.netpilot.android

import app.netpilot.contract.v1.AppVpnScope
import app.netpilot.contract.v1.AppVpnScopeMode

/** Immutable package authority decoded from the exact content-addressed artifact. */
internal data class AndroidAppVpnScope(
    val includedPackages: List<String> = emptyList(),
    val excludedPackages: List<String> = emptyList(),
) {
    companion object {
        fun fromProto(scope: AppVpnScope): AndroidAppVpnScope {
            val packages = scope.packageNamesList.toList()
            require(packages.size <= 512 && packages.distinct().size == packages.size &&
                packages.all { it.length <= 255 && PACKAGE.matches(it) }) { "artifact application selection is invalid" }
            return when (scope.mode) {
                AppVpnScopeMode.APP_VPN_SCOPE_MODE_ALL -> {
                    require(packages.isEmpty()) { "all-app scope must have no package list" }
                    AndroidAppVpnScope()
                }
                AppVpnScopeMode.APP_VPN_SCOPE_MODE_INCLUDE -> {
                    require(packages.isNotEmpty()) { "include-app scope must not capture all applications implicitly" }
                    AndroidAppVpnScope(includedPackages = packages.sorted())
                }
                AppVpnScopeMode.APP_VPN_SCOPE_MODE_EXCLUDE -> AndroidAppVpnScope(excludedPackages = packages.sorted())
                else -> throw IllegalArgumentException("artifact application selection mode is unavailable")
            }
        }
        private val PACKAGE = Regex("[A-Za-z][A-Za-z0-9_]*(\\.[A-Za-z][A-Za-z0-9_]*)+")
    }
}
