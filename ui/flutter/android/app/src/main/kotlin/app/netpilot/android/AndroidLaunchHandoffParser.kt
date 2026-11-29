package app.netpilot.android

import java.io.ByteArrayOutputStream
import java.io.InputStream
import java.net.URI
import java.net.URISyntaxException
import java.nio.ByteBuffer
import java.nio.charset.CharacterCodingException
import java.util.Locale
import java.util.UUID
import java.util.concurrent.atomic.AtomicLong

internal sealed interface AndroidQrScanResult {
    enum class Hint(val message: Int) : AndroidQrScanResult {
        InvalidLink(R.string.qr_scan_invalid_link),
        LanProxy(R.string.qr_scan_lan_proxy),
        NoCode(R.string.qr_scan_no_code),
        ImageFailed(R.string.qr_scan_image_failed),
    }
}

/** Presentation inputs only. Sensitive payloads deliberately have no generated toString. */
internal sealed interface AndroidLaunchHandoff {
    enum class Shortcut(val action: String, private val destination: String) : AndroidLaunchHandoff {
        PROFILES("app.netpilot.android.shortcut.PROFILES", "profiles"),
        ACTIVITY("app.netpilot.android.shortcut.ACTIVITY", "activity"),
        ACCESS("app.netpilot.android.shortcut.ACCESS", "access"),
        ;

        fun event() = mapOf("kind" to "shortcut", "destination" to destination)

        companion object {
            fun fromAction(action: String?): Shortcut? = entries.firstOrNull { it.action == action }
        }
    }

    class Subscription(val url: String, val name: String?) : AndroidLaunchHandoff, AndroidQrScanResult

    class SubscriptionReview(val profileId: String, val sourceId: String, val urlSha256: String) : AndroidLaunchHandoff {
        // Intent extras alone do not contribute to Android PendingIntent identity.
        val intentKey get() = "netpilot-review:" + subscriptionSHA256(
            "$profileId\u0000$sourceId\u0000$urlSha256".toByteArray(Charsets.UTF_8))
    }

    class YamlFile(val name: String, val content: String) : AndroidLaunchHandoff

    enum class Error(val code: String) : AndroidLaunchHandoff {
        INVALID_SUBSCRIPTION("invalidSubscription"),
        INVALID_FILE("invalidFile"),
        INVALID_YAML("invalidYaml"),
        FILE_TOO_LARGE("fileTooLarge"),
        FILE_UNREADABLE("fileUnreadable"),
    }

    fun eventPayload(): Map<String, String?> = when (this) {
        is Shortcut -> event()
        is SubscriptionReview -> mapOf("kind" to "subscriptionReview", "profileId" to profileId,
            "sourceId" to sourceId, "urlSha256" to urlSha256)
        is Subscription -> mapOf("kind" to "subscription", "url" to url, "name" to name)
        is YamlFile -> mapOf("kind" to "yaml", "name" to name, "content" to content)
        is Error -> mapOf("kind" to "error", "code" to code)
    }
}

internal object AndroidLaunchHandoffParser {
    const val SUBSCRIPTION_REVIEW = "app.netpilot.android.REVIEW_SUBSCRIPTION"
    private val digest = Regex("sha256:[0-9a-f]{64}")

    fun subscriptionReview(profile: String?, source: String?, urlHash: String?, key: String?): AndroidLaunchHandoff.SubscriptionReview? {
        if (profile == null || !validProfileId(profile) || source == null || !digest.matches(source) ||
            urlHash == null || !digest.matches(urlHash)) return null
        return AndroidLaunchHandoff.SubscriptionReview(profile, source, urlHash).takeIf { it.intentKey == key }
    }

    const val MAX_CONTENT_URI_LENGTH = 4096
    // The system picker also supports larger backups; these handoffs are YAML only.
    const val MAX_YAML_BYTES = 1024 * 1024
    const val MAX_INSTALL_LINK_LENGTH = 16 * 1024
    private const val MAX_SUGGESTED_NAME_BYTES = 256
    private val yamlMimeTypes = setOf(
        "application/octet-stream",
        "application/x-yaml",
        "text/yaml",
        "text/x-yaml",
        "application/yaml",
        "text/plain",
    )

    fun isInstallScheme(scheme: String?): Boolean = scheme.equals("clash", ignoreCase = true) || scheme.equals("netpilot", ignoreCase = true)

    fun baseMimeType(mimeType: String): String = mimeType.substringBefore(';').trim().lowercase(Locale.ROOT)

    fun isYamlMimeType(mimeType: String): Boolean = baseMimeType(mimeType) in yamlMimeTypes

    fun sharedSubscriptionText(rawText: String): AndroidLaunchHandoff {
        if (rawText.length > MAX_INSTALL_LINK_LENGTH || rawText.any { it.isISOControl() }) {
            return AndroidLaunchHandoff.Error.INVALID_SUBSCRIPTION
        }
        // The QR parser already distinguishes bare LAN proxy endpoints from subscriptions.
        return scannedSubscription(rawText) as? AndroidLaunchHandoff.Subscription
            ?: AndroidLaunchHandoff.Error.INVALID_SUBSCRIPTION
    }

    fun scannedSubscription(scanned: String): AndroidQrScanResult {
        val invalid = AndroidQrScanResult.Hint.InvalidLink
        if (scanned.length > MAX_INSTALL_LINK_LENGTH) return invalid
        val text = scanned.trim()
        val uri = parseUri(text) ?: return invalid
        if (isInstallScheme(uri.scheme)) return subscription(text) as? AndroidLaunchHandoff.Subscription ?: invalid
        if (isBareLanProxy(uri)) return AndroidQrScanResult.Hint.LanProxy
        if (!isSubscriptionPrefillUrl(text)) return invalid
        return AndroidLaunchHandoff.Subscription(text, null)
    }

    private fun isBareLanProxy(uri: URI): Boolean {
        if (!uri.scheme.equals("http", ignoreCase = true) || uri.port !in 1..65535 ||
            uri.rawPath !in listOf("", "/") || uri.rawQuery != null ||
            uri.rawUserInfo != null || uri.rawFragment != null
        ) return false
        val host = uri.host ?: return false
        if (!host.startsWith('[')) return AndroidLanAddressResolver.isLanIPv4(host)
        // URI has validated this IPv6 literal. Check unique-local and link-local
        // prefixes directly so classifying a share never needs DNS.
        val prefix = host.substring(1).substringBefore(':').toIntOrNull(16) ?: return false
        return prefix in 0xfc00..0xfdff || prefix in 0xfe80..0xfebf
    }

    fun subscription(rawLink: String): AndroidLaunchHandoff {
        val invalid = AndroidLaunchHandoff.Error.INVALID_SUBSCRIPTION
        if (rawLink.length > MAX_INSTALL_LINK_LENGTH) return invalid
        val link = parseUri(rawLink) ?: return invalid
        if (
            !isInstallScheme(link.scheme) || link.rawAuthority != "install-config" ||
            (link.rawPath != "" && link.rawPath != "/") || link.rawFragment != null
        ) return invalid

        val parameters = link.rawQuery.orEmpty().split('&')
        val url = queryValue(parameters, "url") ?: return invalid
        if (!isSubscriptionPrefillUrl(url)) return invalid
        val name = queryValue(parameters, "name")?.trim()?.takeIf {
            it.isNotEmpty() && it.toByteArray(Charsets.UTF_8).size <= MAX_SUGGESTED_NAME_BYTES &&
                it.none { ch -> ch.isISOControl() || ch == '\u2028' || ch == '\u2029' }
        }
        return AndroidLaunchHandoff.Subscription(url, name)
    }

    private fun queryValue(parameters: List<String>, key: String): String? {
        val prefix = "$key="
        val value = parameters.singleOrNull { it == key || it.startsWith(prefix) } ?: return null
        if (value == key) return null
        // Decode this component once, after splitting the raw query. URI preserves literal '+'.
        return parseUri("?" + value.removePrefix(prefix))?.query
            ?.takeUnless { '\uFFFD' in it }
    }

    private fun isSubscriptionPrefillUrl(url: String): Boolean {
        if (
            url.toByteArray(Charsets.UTF_8).size > AndroidProfileSubscriptionFetcher.MAX_URL_BYTES ||
            url.any { it.isWhitespace() || it.isISOControl() }
        ) return false
        val uri = parseUri(url) ?: return false
        return uri.scheme.equals("https", ignoreCase = true) && !uri.host.isNullOrEmpty() &&
            uri.rawUserInfo == null && uri.rawFragment == null && !uri.rawAuthority.endsWith(':') &&
            (uri.port == -1 || uri.port == 443)
    }

    private fun parseUri(raw: String): URI? = try {
        URI(raw)
    } catch (_: URISyntaxException) {
        null
    }

    fun yamlName(displayName: String?): String? {
        val name = displayName?.trim() ?: return null
        if (name.length > AndroidStagedProfileFileActivityResult.MAX_SOURCE_NAME_BYTES) return null
        val extension = name.substringAfterLast('.', "").lowercase(Locale.ROOT)
        if (extension != "yaml" && extension != "yml") return null
        if (name.substringBeforeLast('.').isBlank()) return null
        return name.takeIf { AndroidProfileFileSourceMetadataPolicy.safeDisplayName(it) == it }
    }

    fun yamlFile(displayName: String?, readContent: () -> String): AndroidLaunchHandoff {
        val name = yamlName(displayName) ?: return AndroidLaunchHandoff.Error.INVALID_FILE
        return try {
            AndroidLaunchHandoff.YamlFile(name, readContent())
        } catch (_: AndroidLaunchYamlTooLargeException) {
            AndroidLaunchHandoff.Error.FILE_TOO_LARGE
        } catch (_: AndroidProfileFileSourceInvalidException) {
            AndroidLaunchHandoff.Error.INVALID_YAML
        } catch (_: Exception) {
            AndroidLaunchHandoff.Error.FILE_UNREADABLE
        }
    }

    fun readYaml(input: InputStream): String {
        val limit = MAX_YAML_BYTES
        val buffer = ByteArray(16 * 1024)
        val output = ByteArrayOutputStream()
        while (true) {
            val read = input.read(buffer, 0, minOf(buffer.size, limit - output.size() + 1))
            if (read < 0) break
            if (read == 0) {
                val byte = input.read()
                if (byte < 0) break
                output.write(byte)
            } else {
                output.write(buffer, 0, read)
            }
            if (output.size() > limit) throw AndroidLaunchYamlTooLargeException()
        }
        val text = try {
            Charsets.UTF_8.newDecoder().decode(ByteBuffer.wrap(output.toByteArray())).toString()
        } catch (_: CharacterCodingException) {
            throw AndroidProfileFileSourceInvalidException("profile file must be UTF-8 text")
        }
        if (text.removePrefix("\uFEFF").isBlank() || text.any(::isInvalidYamlCharacter)) {
            throw AndroidProfileFileSourceInvalidException("profile file must contain YAML text")
        }
        return text
    }

    private fun isInvalidYamlCharacter(character: Char): Boolean =
        (character.isISOControl() && character !in "\t\n\r\u0085") ||
            character == '\uFFFE' || character == '\uFFFF'
}

internal class AndroidLaunchYamlTooLargeException :
    IllegalArgumentException("YAML profile exceeds the 1 MiB limit")

/** Retained across configuration changes. Only the matching receipt may release a delivery. */
internal class AndroidLaunchHandoffInbox {
    val restorationKey: String by lazy(LazyThreadSafetyMode.NONE) { UUID.randomUUID().toString() }
    private var generation = 0L
    private var awaiting = false
    private var pending: Map<String, Any?>? = null
    private var listener: ((Map<String, Any?>) -> Unit)? = null

    fun listen(listener: ((Map<String, Any?>) -> Unit)?) {
        this.listener = listener
        if (listener != null) pending?.let(listener)
    }

    fun begin(): Long {
        current?.clear()
        current = this
        awaiting = true
        generation = nextId.incrementAndGet()
        return generation
    }

    fun complete(request: Long, handoff: AndroidLaunchHandoff) {
        if (request != generation || !awaiting) return
        awaiting = false
        val event = handoff.eventPayload() + ("handoffId" to request)
        pending = event
        listener?.invoke(event)
    }

    fun acknowledge(handoffId: Long): Boolean {
        if (handoffId != generation || pending == null) return false
        clear()
        return true
    }

    fun clear() {
        awaiting = false
        pending = null
        if (current === this) current = null
    }

    companion object {
        private val nextId = AtomicLong()
        // Android can destroy a stopped Activity without retaining its non-configuration
        // instance. Keep at most the latest pending read or delivery in this process.
        private var current: AndroidLaunchHandoffInbox? = null

        fun restore(key: String?): AndroidLaunchHandoffInbox? = current?.takeIf { it.restorationKey == key }
    }
}
