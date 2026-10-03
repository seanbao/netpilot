package app.netpilot.android

import android.content.Context
import android.content.Intent
import android.content.pm.ApplicationInfo
import app.netpilot.contract.v1.InstalledApp
import app.netpilot.contract.v1.ListInstalledAppsResponse
import java.util.Locale

internal data class AndroidInstalledApp(
    val packageName: String,
    val label: String,
    val isSystem: Boolean = false,
)

/** A bounded, on-demand launcher inventory. No installed-app telemetry is retained or exported. */
internal class AndroidInstalledAppsProvider(
    private val ownPackageName: String,
    private val query: () -> List<AndroidInstalledApp>,
) {
    fun listInstalledApps(): ListInstalledAppsResponse {
        return ListInstalledAppsResponse.newBuilder().addAllApps(installedApps().map { app ->
            InstalledApp.newBuilder().setPackageName(app.packageName).setLabel(app.label).build()
        }).build()
    }

    fun installedAppKinds(): Map<String, Boolean> =
        installedApps().associate { it.packageName to it.isSystem }

    private fun installedApps(): List<AndroidInstalledApp> {
        val apps = query().asSequence()
            .filter { it.packageName != ownPackageName && PACKAGE.matches(it.packageName) && it.packageName.length <= 255 }
            .distinctBy { it.packageName }
            .map { app ->
                val label = app.label.filterNot(Char::isISOControl).trim().take(MAX_LABEL)
                app.copy(label = label.ifBlank { app.packageName })
            }
            .sortedWith(compareBy<AndroidInstalledApp> { it.label.lowercase(Locale.ROOT) }.thenBy { it.packageName })
            .toList()
        check(apps.size <= MAX_APPS) { "installed application inventory exceeds the supported limit" }
        return apps
    }

    companion object {
        const val MAX_APPS = 512
        const val MAX_LABEL = 200
        private val PACKAGE = Regex("[A-Za-z][A-Za-z0-9_]*(\\.[A-Za-z][A-Za-z0-9_]*)+")

        fun production(context: Context): AndroidInstalledAppsProvider {
            val application = context.applicationContext
            return AndroidInstalledAppsProvider(application.packageName) {
                val manager = application.packageManager
                val intent = Intent(Intent.ACTION_MAIN).addCategory(Intent.CATEGORY_LAUNCHER)
                @Suppress("DEPRECATION")
                manager.queryIntentActivities(intent, 0).mapNotNull { result ->
                    val info = result.activityInfo ?: return@mapNotNull null
                    if (!info.enabled || !info.applicationInfo.enabled) return@mapNotNull null
                    val systemFlags = ApplicationInfo.FLAG_SYSTEM or ApplicationInfo.FLAG_UPDATED_SYSTEM_APP
                    AndroidInstalledApp(
                        info.packageName,
                        result.loadLabel(manager).toString(),
                        isSystem = info.applicationInfo.flags and systemFlags != 0,
                    )
                }
            }
        }
    }
}
