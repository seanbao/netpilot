package app.netpilot.android

/**
 * Removes secret-bearing HTTP URL components from text crossing durable or logging boundaries.
 *
 * Scheme, host, port, and path remain available for dependency diagnosis. User information,
 * query parameters, and fragments are never retained.
 */
internal fun redactHttpUrlSecrets(value: String): String = HTTP_URL_PATTERN.replace(value) { match ->
    sanitizeHttpUrl(match.value)
}

private fun sanitizeHttpUrl(value: String): String {
    val schemeEnd = value.indexOf("://")
    if (schemeEnd <= 0) return "<redacted-http-url>"
    val scheme = value.substring(0, schemeEnd)
    val remainder = value.substring(schemeEnd + 3)
    val authorityEnd = remainder.indexOfFirst { it == '/' || it == '?' || it == '#' }
        .let { if (it < 0) remainder.length else it }
    val rawAuthority = remainder.substring(0, authorityEnd)
    val authority = rawAuthority.substringAfterLast('@')
    if (authority.isBlank()) return "$scheme://<redacted-host>"
    val pathAndSecrets = remainder.substring(authorityEnd)
    val secretStart = listOf(
        pathAndSecrets.indexOf('?'),
        pathAndSecrets.indexOf('#'),
    ).filter { it >= 0 }.minOrNull() ?: pathAndSecrets.length
    return "$scheme://$authority${pathAndSecrets.substring(0, secretStart)}"
}

private val HTTP_URL_PATTERN = Regex(
    pattern = """https?://[^\s"'<>)}\]]+""",
    option = RegexOption.IGNORE_CASE,
)
