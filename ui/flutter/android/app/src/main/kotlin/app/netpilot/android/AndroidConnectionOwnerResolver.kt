package app.netpilot.android

import android.content.Context
import android.net.ConnectivityManager
import android.net.InetAddresses
import android.os.Build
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

internal class AndroidSystemConnectionOwnerProvider(
    context: Context,
) : AndroidConnectionOwnerProvider {
    private val connectivity = context.getSystemService(Context.CONNECTIVITY_SERVICE) as ConnectivityManager
    private val packageManager = context.packageManager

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

    override fun packageNamesForUid(uid: Int): List<String> {
        val packageName = packageManager.getPackagesForUid(uid)?.singleOrNull() ?: return emptyList()
        // Package visibility can hide another member of a shared UID. A lone
        // visible name does not establish a unique application on its own.
        @Suppress("DEPRECATION")
        val application = packageManager.getPackageInfo(packageName, 0)
        @Suppress("DEPRECATION")
        val shared = !application.sharedUserId.isNullOrEmpty()
        if (shared || application.applicationInfo?.uid != uid || application.packageName != packageName) {
            return emptyList()
        }
        return listOf(packageName)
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
