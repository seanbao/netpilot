package app.netpilot.android

import android.content.Context
import android.content.Intent
import android.content.pm.ApplicationInfo
import android.graphics.Bitmap
import android.graphics.Canvas
import android.util.LruCache
import app.netpilot.contract.v1.InstalledApp
import app.netpilot.contract.v1.ListInstalledAppsResponse
import java.io.ByteArrayOutputStream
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
            .filter { it.packageName != ownPackageName && validPackageName(it.packageName) }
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

        fun validPackageName(value: String): Boolean =
            value.length <= 255 && PACKAGE.matches(value)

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

/** Used only on the inspection worker. Retains encoded thumbnails, never Drawables or Bitmaps. */
internal class AndroidLauncherIcons(context: Context) {
    private val manager = context.applicationContext.packageManager
    private val cache = LruCache<IconKey, ByteArray>(64)

    @Synchronized
    @Suppress("DEPRECATION")
    fun load(packageName: String, expectedUid: Int?): ByteArray? {
        if (!AndroidInstalledAppsProvider.validPackageName(packageName)) return null
        val info = manager.getApplicationInfo(packageName, 0)
        if (!info.enabled || expectedUid != null && info.uid != expectedUid) return null
        val updated = manager.getPackageInfo(packageName, 0).lastUpdateTime
        val key = IconKey(packageName, info.uid, updated)
        cache.get(key)?.let { return it }
        val component = manager.getLaunchIntentForPackage(packageName)?.component
        val icon = component?.let { runCatching { manager.getActivityIcon(it) }.getOrNull() }
            ?: manager.getApplicationIcon(info)
        val bitmap = Bitmap.createBitmap(64, 64, Bitmap.Config.ARGB_8888)
        return try {
            icon.setBounds(0, 0, bitmap.width, bitmap.height)
            icon.draw(Canvas(bitmap))
            val output = ByteArrayOutputStream()
            if (!bitmap.compress(Bitmap.CompressFormat.PNG, 100, output)) return null
            output.toByteArray().also { cache.put(key, it) }
        } finally {
            bitmap.recycle()
        }
    }

    private data class IconKey(val packageName: String, val uid: Int, val updated: Long)
}
