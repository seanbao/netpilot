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
import java.util.concurrent.ExecutionException
import java.util.concurrent.FutureTask
import java.util.concurrent.Semaphore

/** Resolving a resource-backed label can map the package's APK. Keep it lazy until selected. */
internal class AndroidLauncherEntry(
    val packageName: String,
    val activityLabel: CharSequence?,
    val isSystem: Boolean = false,
    val applicationLabel: CharSequence? = null,
    val loadLabel: () -> CharSequence = { packageName },
) {
    fun label(resolveResources: Boolean = false): String = (activityLabel?.takeUnless { it.isBlank() }
        ?: applicationLabel?.takeUnless { it.isBlank() }
        ?: if (resolveResources) loadLabel() else packageName).toString().filterNot(Char::isISOControl).trim()
        .take(AndroidInstalledAppsProvider.MAX_LABEL).ifBlank { packageName }
}

private data class AndroidInstalledApp(
    val packageName: String,
    val label: String,
    val isSystem: Boolean = false,
)

/** Entries are scoped to one Android user and retired together on package broadcasts. */
internal class AndroidPackageCache<T>(capacity: Int) {
    private val entries = object : LinkedHashMap<String, Pair<Int, T>?>(16, 0.75f, true) {
        override fun removeEldestEntry(eldest: Map.Entry<String, Pair<Int, T>?>) = size > capacity
    }

    private val inFlight = mutableMapOf<String, FutureTask<Pair<Int, T>?>>()
    private var generation = 0L

    fun get(packageName: String, expectedUid: Int?, read: (String) -> Pair<Int, T>?): T? {
        if (!AndroidInstalledAppsProvider.validPackageName(packageName)) return null
        fun checked(entry: Pair<Int, T>?) = entry?.takeIf { expectedUid == null || it.first == expectedUid }?.second
        val (epoch, task) = synchronized(this) {
            if (entries.containsKey(packageName)) return checked(entries[packageName])
            generation to inFlight.getOrPut(packageName) {
                FutureTask {
                    try { read(packageName) } catch (_: PackageManager.NameNotFoundException) { null }
                }
            }
        }
        // FutureTask grants one caller the loader; only callers for this package wait on get().
        task.run()
        val entry = try { task.get() } catch (e: ExecutionException) {
            synchronized(this) { if (inFlight[packageName] === task) inFlight.remove(packageName) }
            throw e.cause ?: e
        }
        return synchronized(this) {
            if (epoch != generation) return null
            if (inFlight[packageName] === task) {
                entries[packageName] = entry
                inFlight.remove(packageName)
            }
            checked(entry)
        }
    }

    @Synchronized
    fun clear() {
        generation++
        entries.clear()
        inFlight.clear()
    }
}

/** A bounded launcher inventory shared by the two local app-list readers. */
internal class AndroidInstalledAppsProvider(
    private val ownPackageName: String,
    private val locale: () -> String = { Locale.getDefault().toLanguageTag() },
    private val nowMs: () -> Long = { System.nanoTime() / 1_000_000 },
    private val readLabel: (String) -> Pair<Int, String>? = { null },
    private val queryLauncher: (String) -> AndroidLauncherEntry? = { null },
    private val query: () -> List<AndroidLauncherEntry>,
) {
    private data class Snapshot(val locale: String, val atMs: Long, val apps: List<AndroidInstalledApp>)
    private class InventoryRead(val locale: String, val task: FutureTask<Snapshot>)
    private var snapshot: Snapshot? = null
    private var inventoryRead: InventoryRead? = null
    val ownerPackages = AndroidUidPackageCache()
    val iconCache = AndroidPackageCache<ByteArray>(192)
    private var labels = AndroidPackageCache<String>(MAX_APPS)
    private var labelLocale: String? = null

    fun appLabelForPackage(packageName: String, expectedUid: Int? = null): String? {
        val language = locale()
        val cache = synchronized(this) {
            if (labelLocale != language) {
                labels.clear()
                labels = AndroidPackageCache(MAX_APPS)
                labelLocale = language
            }
            labels
        }
        return cache.get(packageName, expectedUid, readLabel)
    }

    fun launcherLabel(packageName: String): String? {
        if (packageName == ownPackageName || !validPackageName(packageName)) return null
        return queryLauncher(packageName)?.label(resolveResources = true)
    }

    fun listInstalledApps(): ListInstalledAppsResponse {
        return ListInstalledAppsResponse.newBuilder().addAllApps(installedApps().map { app ->
            InstalledApp.newBuilder().setPackageName(app.packageName).setLabel(app.label).build()
        }).build()
    }

    fun installedAppKinds(): Map<String, Boolean> =
        installedApps().associate { it.packageName to it.isSystem }

    @Synchronized
    fun clearCaches() {
        snapshot = null
        inventoryRead = null
        ownerPackages.clear()
        labels.clear()
        iconCache.clear()
    }

    private fun installedApps(): List<AndroidInstalledApp> {
        // Package broadcasts run on the main thread. Do not hold the provider's
        // cache lock across Binder, sorting, or another worker's inventory scan.
        repeat(2) {
            val language = locale()
            val now = nowMs()
            val read = synchronized(this) {
                val cached = snapshot
                if (cached != null && cached.locale == language && now - cached.atMs in 0 until SNAPSHOT_TTL_MS) {
                    return cached.apps
                }
                snapshot = null
                inventoryRead?.takeIf { it.locale == language } ?: InventoryRead(language, FutureTask {
                    val apps = scanApps()
                    Snapshot(language, nowMs(), apps)
                }).also { inventoryRead = it }
            }
            read.task.run()
            val fresh = try {
                read.task.get()
            } catch (failure: ExecutionException) {
                synchronized(this) { if (inventoryRead === read) inventoryRead = null }
                throw failure.cause ?: failure
            }
            synchronized(this) {
                if (inventoryRead === read) {
                    inventoryRead = null
                    snapshot = fresh
                }
                if (snapshot === fresh) return fresh.apps
            }
            // One bounded retry joins the replacement scan after an invalidation.
        }
        return emptyList()
    }

    private fun scanApps(): List<AndroidInstalledApp> =
        query().asSequence()
            .filter { it.packageName != ownPackageName && validPackageName(it.packageName) }
            .distinctBy { it.packageName }
            .sortedBy { it.packageName }
            .take(MAX_APPS)
            .map { app -> AndroidInstalledApp(app.packageName, app.label(), app.isSystem) }
            .sortedWith(compareBy<AndroidInstalledApp> { it.label.lowercase(Locale.ROOT) }.thenBy { it.packageName })
            .toList()

    companion object {
        const val MAX_APPS = 512
        const val MAX_LABEL = 200
        private const val SNAPSHOT_TTL_MS = 60_000L
        private val PACKAGE = Regex("[A-Za-z][A-Za-z0-9_]*(\\.[A-Za-z][A-Za-z0-9_]*)+")

        fun validPackageName(value: String): Boolean =
            value.length <= 255 && PACKAGE.matches(value)

        private val providers = mutableMapOf<Int, AndroidInstalledAppsProvider>()

        @Synchronized
        fun trimIconCaches() = providers.values.forEach { it.iconCache.clear() }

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
            fun entries(packageName: String?): List<AndroidLauncherEntry> {
                val intent = Intent(Intent.ACTION_MAIN).addCategory(Intent.CATEGORY_LAUNCHER).setPackage(packageName)
                @Suppress("DEPRECATION")
                return manager.queryIntentActivities(intent, 0).mapNotNull { result ->
                    val info = result.activityInfo ?: return@mapNotNull null
                    if (!info.enabled || !info.applicationInfo.enabled) return@mapNotNull null
                    val systemFlags = ApplicationInfo.FLAG_SYSTEM or ApplicationInfo.FLAG_UPDATED_SYSTEM_APP
                    AndroidLauncherEntry(
                        info.packageName,
                        result.nonLocalizedLabel ?: info.nonLocalizedLabel,
                        isSystem = info.applicationInfo.flags and systemFlags != 0,
                        applicationLabel = info.applicationInfo.nonLocalizedLabel,
                    ) { result.loadLabel(manager) }
                }
            }
            val provider = AndroidInstalledAppsProvider(application.packageName,
                locale = { application.resources.configuration.locales.toLanguageTags() },
                readLabel = { name ->
                    @Suppress("DEPRECATION")
                    val info = manager.getApplicationInfo(name, 0)
                    info.uid to manager.getApplicationLabel(info).toString().filterNot(Char::isISOControl).trim().take(MAX_LABEL)
                }, queryLauncher = { name -> entries(name).firstOrNull() }) { entries(null) }
            val filter = IntentFilter().apply {
                addAction(Intent.ACTION_PACKAGE_ADDED)
                addAction(Intent.ACTION_PACKAGE_REMOVED)
                addAction(Intent.ACTION_PACKAGE_REPLACED)
                addAction(Intent.ACTION_PACKAGE_CHANGED)
                addDataScheme("package")
            }
            application.registerInternalReceiver(object : BroadcastReceiver() {
                override fun onReceive(context: Context, intent: Intent) {
                    provider.clearCaches()
                    NetpilotRuntime.clearConnectionOwnersIfLoaded()
                }
            }, filter)
            return provider
        }
    }
}

/** Used only on the inspection worker. Retains encoded thumbnails, never Drawables or Bitmaps. */
internal class AndroidLauncherIcons(context: Context, private val cache: AndroidPackageCache<ByteArray>) {
    private val manager = context.applicationContext.packageManager

    fun load(packageName: String, expectedUid: Int?): ByteArray? = cache.get(packageName, expectedUid) {
        decoders.acquire()
        try { read(it) } finally { decoders.release() }
    }

    @Suppress("DEPRECATION")
    private fun read(packageName: String): Pair<Int, ByteArray>? {
        val info = manager.getApplicationInfo(packageName, 0)
        if (!info.enabled) return null
        val icon = manager.getApplicationIcon(info)
        val bitmap = Bitmap.createBitmap(48, 48, Bitmap.Config.ARGB_8888)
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

    private companion object {
        val decoders = Semaphore(2)
    }
}
