package app.netpilot.android

internal data class AndroidTunPlanApplication(
    val selfExcluded: Boolean,
)

internal interface AndroidTunPlanTarget {
    fun addAddress(address: String, prefix: Int)
    fun addDnsServer(address: String)
    fun addRoute(address: String, prefix: Int)
    fun addAllowedApplication(packageName: String)
    fun addDisallowedApplication(packageName: String)
}

internal object AndroidTunPlanApplier {
    fun apply(
        plan: AndroidTunPlan,
        target: AndroidTunPlanTarget,
        isMissingPackage: (Throwable) -> Boolean = { false },
    ): AndroidTunPlanApplication {
        plan.addresses.forEach { target.addAddress(it.address, it.prefix) }
        plan.dnsServers.forEach { target.addDnsServer(it) }
        plan.routes.forEach { target.addRoute(it.address, it.prefix) }
        plan.packagePlan.includedPackages.forEach { packageName ->
            applyPackage(packageName, target::addAllowedApplication, isMissingPackage)
        }
        plan.packagePlan.excludedPackages.forEach { packageName ->
            applyPackage(packageName, target::addDisallowedApplication, isMissingPackage)
        }
        return AndroidTunPlanApplication(selfExcluded = plan.packagePlan.selfExcluded)
    }

    private fun applyPackage(
        packageName: String,
        apply: (String) -> Unit,
        isMissingPackage: (Throwable) -> Boolean,
    ) {
        runCatching { apply(packageName) }
            .onFailure { error ->
                if (!isMissingPackage(error)) {
                    throw error
                }
            }
    }
}
