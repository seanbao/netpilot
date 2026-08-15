package app.netpilot.android

import android.content.Context
import android.net.ConnectivityManager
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
        get() = packageNames.firstOrNull().orEmpty()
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
            InetSocketAddress(query.sourceAddress, query.sourcePort),
            InetSocketAddress(query.destinationAddress, query.destinationPort),
        )
    }

    override fun packageNamesForUid(uid: Int): List<String> {
        return packageManager.getPackagesForUid(uid).orEmpty().toList()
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
        val uid = provider.lookupUid(query)
        if (uid == invalidUid) {
            error("connection owner not found")
        }
        return AndroidConnectionOwnerResolution(
            uid = uid,
            packageNames = provider.packageNamesForUid(uid),
        )
    }
}
