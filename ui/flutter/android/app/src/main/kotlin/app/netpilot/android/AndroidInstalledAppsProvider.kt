package app.netpilot.android

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.content.pm.ApplicationInfo
import android.content.pm.PackageManager
import android.graphics.Bitmap
import android.graphics.Canvas
import app.netpilot.contract.v1.InstalledApp
import app.netpilot.contract.v1.ListInstalledAppsResponse
import java.io.ByteArrayOutputStream
import java.util.Locale

internal data class AndroidInstalledApp(
    val packageName: String,
    val label: String,
    val isSystem: Boolean = false,
)

/** Entries are scoped to one Android user and retired together on package broadcasts. */
internal class AndroidPackageCache<T>(capacity: Int) {
    private val entries = object : LinkedHashMap<String, Pair<Int, T>?>(16, 0.75f, true) {
        override fun removeEldestEntry(eldest: Map.Entry<String, Pair<Int, T>?>) = size > capacity
    }

    @Synchronized
    fun get(packageName: String, expectedUid: Int?, read: (String) -> Pair<Int, T>?): T? {
        if (!AndroidInstalledAppsProvider.validPackageName(packageName)) return null
        if (packageName !in entries) {
            entries[packageName] = try {
                read(packageName)
            } catch (_: PackageManager.NameNotFoundException) {
                null
            }
        }
        val (uid, value) = entries[packageName] ?: return null
        return value.takeIf { expectedUid == null || expectedUid == uid }
    }

    @Synchronized
    fun clear() = entries.clear()
}

/** A bounded launcher inventory shared by the two local app-list readers. */
internal class AndroidInstalledAppsProvider(
    private val ownPackageName: String,
    private val locale: () -> String = { Locale.getDefault().toLanguageTag() },
    private val nowMs: () -> Long = { System.nanoTime() / 1_000_000 },
    private val readLabel: (String) -> Pair<Int, String>? = { null },
    private val query: () -> List<AndroidInstalledApp>,
) {
    private data class Snapshot(val locale: String, val atMs: Long, val apps: List<AndroidInstalledApp>)
    private var snapshot: Snapshot? = null
    val ownerPackages = AndroidUidPackageCache()
    val iconCache = AndroidPackageCache<ByteArray>(64)
    private val labels = AndroidPackageCache<String>(MAX_APPS)
    private var labelLocale: String? = null

    @Synchronized
    fun appLabelForPackage(packageName: String, expectedUid: Int? = null): String? {
        val language = locale()
        if (labelLocale != language) {
            labels.clear()
            labelLocale = language
        }
        return labels.get(packageName, expectedUid, readLabel)
    }

    fun listInstalledApps(refresh: Boolean = false): ListInstalledAppsResponse {
        return ListInstalledAppsResponse.newBuilder().addAllApps(installedApps(refresh).map { app ->
            InstalledApp.newBuilder().setPackageName(app.packageName).setLabel(app.label).build()
        }).build()
    }

    fun installedAppKinds(): Map<String, Boolean> =
        installedApps().associate { it.packageName to it.isSystem }

    @Synchronized
    fun clearCaches() {
        snapshot = null
        labels.clear()
        iconCache.clear()
    }

    @Synchronized
    private fun installedApps(refresh: Boolean = false): List<AndroidInstalledApp> {
        val language = locale()
        val now = nowMs()
        val cached = snapshot
        if (!refresh && cached != null && cached.locale == language && now - cached.atMs in 0 until SNAPSHOT_TTL_MS) {
            return cached.apps
        }
        snapshot = null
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
        snapshot = Snapshot(language, nowMs(), apps)
        return apps
    }

    companion object {
        const val MAX_APPS = 512
        const val MAX_LABEL = 200
        private const val SNAPSHOT_TTL_MS = 5_000L
        private val PACKAGE = Regex("[A-Za-z][A-Za-z0-9_]*(\\.[A-Za-z][A-Za-z0-9_]*)+")

        fun validPackageName(value: String): Boolean =
            value.length <= 255 && PACKAGE.matches(value)

        private val providers = mutableMapOf<Int, AndroidInstalledAppsProvider>()

        fun production(context: Context): AndroidInstalledAppsProvider {
            val application = context.applicationContext
            // An application's Android UID includes its user. Both bridge channels use this provider.
            return forUser(application.applicationInfo.uid) { create(application) }
        }

        @Synchronized
        fun forUser(applicationUid: Int, create: () -> AndroidInstalledAppsProvider): AndroidInstalledAppsProvider =
            providers.getOrPut(applicationUid, create)

        private fun create(application: Context): AndroidInstalledAppsProvider {
            val manager = application.packageManager
            val provider = AndroidInstalledAppsProvider(application.packageName,
                locale = { application.resources.configuration.locales.toLanguageTags() },
                readLabel = { name ->
                    @Suppress("DEPRECATION")
                    val info = manager.getApplicationInfo(name, 0)
                    info.uid to manager.getApplicationLabel(info).toString().filterNot(Char::isISOControl).trim().take(MAX_LABEL)
                }) {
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
            val filter = IntentFilter().apply {
                addAction(Intent.ACTION_PACKAGE_ADDED)
                addAction(Intent.ACTION_PACKAGE_REMOVED)
                addAction(Intent.ACTION_PACKAGE_REPLACED)
                addAction(Intent.ACTION_PACKAGE_CHANGED)
                addDataScheme("package")
            }
            application.registerReceiver(object : BroadcastReceiver() {
                override fun onReceive(context: Context, intent: Intent) {
                    provider.ownerPackages.clear()
                    NetpilotRuntime.clearConnectionOwnersIfLoaded()
                    provider.clearCaches()
                }
            }, filter)
            return provider
        }
    }
}

/** Used only on the inspection worker. Retains encoded thumbnails, never Drawables or Bitmaps. */
internal class AndroidLauncherIcons(context: Context, private val cache: AndroidPackageCache<ByteArray>) {
    private val manager = context.applicationContext.packageManager

    fun load(packageName: String, expectedUid: Int?): ByteArray? = cache.get(packageName, expectedUid, ::read)

    @Suppress("DEPRECATION")
    private fun read(packageName: String): Pair<Int, ByteArray>? {
        val info = manager.getApplicationInfo(packageName, 0)
        if (!info.enabled) return null
        val component = manager.getLaunchIntentForPackage(packageName)?.component
        val icon = component?.let { runCatching { manager.getActivityIcon(it) }.getOrNull() }
            ?: manager.getApplicationIcon(info)
        val bitmap = Bitmap.createBitmap(64, 64, Bitmap.Config.ARGB_8888)
        return try {
            icon.setBounds(0, 0, bitmap.width, bitmap.height)
            icon.draw(Canvas(bitmap))
            val output = ByteArrayOutputStream()
            if (!bitmap.compress(Bitmap.CompressFormat.PNG, 100, output)) return null
            info.uid to output.toByteArray()
        } finally {
            bitmap.recycle()
        }
    }
}
