package app.netpilot.android

internal data class AndroidRuntimeDestinationEndpoint(
    val host: String,
    val port: Int,
)

/**
 * Strict parser for the canonical `host:port` / `[IPv6]:port` destination emitted by the
 * Mihomo connection snapshot adapter. It deliberately rejects URLs, unbracketed IPv6 and
 * partially parsed ports so runtime evidence cannot inherit a port from an ambiguous string.
 */
internal object AndroidRuntimeDestinationEndpointParser {
    fun parse(destination: String): AndroidRuntimeDestinationEndpoint? {
        val normalized = destination.trim()
        if (
            normalized.isEmpty() ||
            normalized.any(Char::isWhitespace) ||
            normalized.any(Char::isISOControl)
        ) {
            return null
        }
        val host: String
        val portText: String
        if (normalized.startsWith('[')) {
            val bracket = normalized.indexOf("]:")
            if (
                bracket <= 1 ||
                bracket != normalized.lastIndexOf("]:") ||
                ']' in normalized.substring(bracket + 2)
            ) {
                return null
            }
            host = normalized.substring(1, bracket)
            portText = normalized.substring(bracket + 2)
            if (':' !in host || '[' in host || ']' in host) return null
        } else {
            val colon = normalized.indexOf(':')
            if (
                colon <= 0 ||
                colon != normalized.lastIndexOf(':') ||
                colon == normalized.lastIndex
            ) {
                return null
            }
            host = normalized.substring(0, colon)
            portText = normalized.substring(colon + 1)
        }
        if (
            host.isBlank() ||
            host.any { character -> character in "/?#[]" } ||
            portText.isEmpty() ||
            portText.any { character -> character !in '0'..'9' }
        ) {
            return null
        }
        val port = portText.toIntOrNull()?.takeIf { it in 1..65_535 } ?: return null
        return AndroidRuntimeDestinationEndpoint(host = host, port = port)
    }
}
