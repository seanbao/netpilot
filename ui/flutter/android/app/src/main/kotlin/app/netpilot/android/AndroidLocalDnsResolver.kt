package app.netpilot.android

import java.net.InetAddress

internal data class AndroidLocalDnsLookupResult(
    val addresses: String,
    val errorCode: Int?,
) {
    val found: Boolean
        get() = errorCode == null
}

internal object AndroidLocalDnsResolver {
    const val NOT_FOUND_ERROR_CODE = 3

    fun lookup(
        network: String,
        domain: String,
        resolve: (String) -> List<InetAddress>,
    ): AndroidLocalDnsLookupResult {
        val addressLength = when {
            network.endsWith("4") -> 4
            network.endsWith("6") -> 16
            else -> null
        }
        val addresses = resolve(domain)
            .asSequence()
            .filter { addressLength == null || it.address.size == addressLength }
            .mapNotNull { it.hostAddress?.takeIf(String::isNotBlank) }
            .toList()
        if (addresses.isEmpty()) {
            return AndroidLocalDnsLookupResult(
                addresses = "",
                errorCode = NOT_FOUND_ERROR_CODE,
            )
        }
        return AndroidLocalDnsLookupResult(
            addresses = addresses.joinToString("\n"),
            errorCode = null,
        )
    }
}
