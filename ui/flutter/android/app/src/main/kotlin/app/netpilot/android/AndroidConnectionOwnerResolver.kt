package app.netpilot.android

import android.content.Context
import android.net.ConnectivityManager
import android.net.InetAddresses
import android.os.Build
import android.os.SystemClock
import java.net.InetSocketAddress

internal data class AndroidConnectionOwnerQuery(
    val ipProtocol: Int,
    val sourceAddress: String,
    val sourcePort: Int,
    val destinationAddress: String,
    val destinationPort: Int,
)

internal data class AndroidConnectionOwnerResolution(
    val uid: Int,
    val packageNames: List<String>,
) {
    val userName: String
        get() = packageNames.singleOrNull().orEmpty()
}

internal interface AndroidConnectionOwnerProvider {
    fun lookupUid(query: AndroidConnectionOwnerQuery): Int
    fun packageNamesForUid(uid: Int): List<String>
}

internal class AndroidUidPackageCache(private val clockMs: () -> Long = SystemClock::elapsedRealtime) {
    private class CachedPackages(var names: List<String>? = null, var expiresAt: Long = 0)
    private val entries = object : LinkedHashMap<Int, CachedPackages>(16, 0.75f, true) {
        override fun removeEldestEntry(eldest: Map.Entry<Int, CachedPackages>) = size > 128
    }

    fun clear() = synchronized(entries) { entries.clear() }

    fun get(uid: Int, list: (Int) -> Array<String>?, verified: (String, Int) -> Boolean): List<String> {
        val entry = synchronized(entries) { entries.getOrPut(uid) { CachedPackages() } }
        // Serialize Binder reads for the same UID only. Invalidation never waits for Binder.
        val names = synchronized(entry) {
            entry.names?.takeIf { clockMs() < entry.expiresAt } ?: run {
                val name = list(uid)?.singleOrNull()?.takeIf { verified(it, uid) }
                listOfNotNull(name).also {
                    entry.names = it
                    entry.expiresAt = clockMs() + 30_000L
                }
            }
        }
        return synchronized(entries) { if (entries[uid] === entry) names else emptyList() }
    }
}

internal class AndroidSystemConnectionOwnerProvider(
    context: Context,
) : AndroidConnectionOwnerProvider {
    private val connectivity = context.getSystemService(Context.CONNECTIVITY_SERVICE) as ConnectivityManager
    private val packageManager = context.packageManager
    private val packageCache = AndroidInstalledAppsProvider.production(context).ownerPackages

    override fun lookupUid(query: AndroidConnectionOwnerQuery): Int {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.Q) {
            error("connection owner lookup requires Android 10+")
        }
        return connectivity.getConnectionOwnerUid(
            query.ipProtocol,
            InetSocketAddress(InetAddresses.parseNumericAddress(query.sourceAddress), query.sourcePort),
            InetSocketAddress(InetAddresses.parseNumericAddress(query.destinationAddress), query.destinationPort),
        )
    }

    fun clearPackageCache() = packageCache.clear()

    override fun packageNamesForUid(uid: Int): List<String> =
        packageCache.get(uid, packageManager::getPackagesForUid, ::isUniquePackage)

    private fun isUniquePackage(packageName: String, uid: Int): Boolean {
        // Package visibility can hide another member of a shared UID. A lone
        // visible name does not establish a unique application on its own.
        @Suppress("DEPRECATION")
        val application = packageManager.getPackageInfo(packageName, 0)
        @Suppress("DEPRECATION")
        val shared = !application.sharedUserId.isNullOrEmpty()
        if (shared || application.applicationInfo?.uid != uid || application.packageName != packageName) {
            return false
        }
        return true
    }
}

internal object AndroidConnectionOwnerResolver {
    private const val INVALID_UID = -1

    fun resolve(
        query: AndroidConnectionOwnerQuery,
        sdkInt: Int,
        invalidUid: Int = INVALID_UID,
        provider: AndroidConnectionOwnerProvider,
    ): AndroidConnectionOwnerResolution {
        if (sdkInt < Build.VERSION_CODES.Q) {
            error("connection owner lookup requires Android 10+")
        }
        require(query.ipProtocol == 6 || query.ipProtocol == 17)
        require(query.sourcePort in 1..65535 && query.destinationPort in 1..65535)
        val uid = provider.lookupUid(query)
        if (uid == invalidUid || uid <= 0) {
            error("connection owner not found")
        }
        return AndroidConnectionOwnerResolution(
            uid = uid,
            packageNames = runCatching { provider.packageNamesForUid(uid) }.getOrDefault(emptyList()),
        )
    }
}
