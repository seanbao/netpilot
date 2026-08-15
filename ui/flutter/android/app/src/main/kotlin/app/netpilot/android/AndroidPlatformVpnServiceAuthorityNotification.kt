package app.netpilot.android

internal sealed interface AndroidPlatformVpnServiceNotificationRefreshResult {
    data class Published(val languageTag: String) :
        AndroidPlatformVpnServiceNotificationRefreshResult

    data class Failed(val detail: String) : AndroidPlatformVpnServiceNotificationRefreshResult
}

internal fun interface AndroidPlatformVpnServiceNotificationFailureReporter {
    fun failed(detail: String, failure: Throwable?)
}

/**
 * Re-reads notification language from the unified Authority after native commit.
 *
 * Notification publication is presentation follow-up, not part of the already-committed native
 * business result. Every failure is contained and reported; it cannot rewrite or throw across the
 * durable effect settlement boundary.
 */
internal class AndroidPlatformVpnServiceAuthorityNotificationRefresher(
    private val readCurrentLanguageTag: () -> String,
    private val refreshRunning: (String) -> Boolean,
    private val reporter: AndroidPlatformVpnServiceNotificationFailureReporter,
) {
    fun refreshRunning(): AndroidPlatformVpnServiceNotificationRefreshResult {
        val languageTag = try {
            readCurrentLanguageTag().also { value ->
                require(
                    value.isNotBlank() &&
                        value == value.trim() &&
                        value.length <= AndroidPlatformPreferences.MAX_LANGUAGE_TAG_LENGTH &&
                        value.none(Char::isISOControl),
                ) { "durable notification language is invalid" }
            }
        } catch (failure: Throwable) {
            return failed("read durable notification language failed", failure)
        }
        val published = try {
            refreshRunning(languageTag)
        } catch (failure: Throwable) {
            return failed("publish durable running notification failed", failure)
        }
        if (!published) {
            return failed("publish durable running notification was rejected", null)
        }
        return AndroidPlatformVpnServiceNotificationRefreshResult.Published(languageTag)
    }

    private fun failed(
        detail: String,
        failure: Throwable?,
    ): AndroidPlatformVpnServiceNotificationRefreshResult.Failed {
        val complete = AndroidRuntimeApplyOutcome.sanitizeError(
            listOf(detail, failure?.message ?: failure?.javaClass?.simpleName.orEmpty())
                .filter(String::isNotBlank)
                .joinToString(": "),
        ).ifBlank { "durable running notification refresh failed" }
        runCatching { reporter.failed(complete, failure) }
        return AndroidPlatformVpnServiceNotificationRefreshResult.Failed(complete)
    }
}
