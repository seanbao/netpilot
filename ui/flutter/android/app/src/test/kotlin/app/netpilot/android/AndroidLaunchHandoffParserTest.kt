package app.netpilot.android

import java.io.ByteArrayInputStream
import java.io.InputStream
import java.net.URLEncoder
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertSame
import org.junit.Assert.assertThrows
import org.junit.Test

class AndroidLaunchHandoffParserTest {
    @Test
    fun `clash install link preserves the decoded URL and Unicode name`() {
        val url = "https://example.com/sub?token=a%2Bb&mode=full"
        val result = AndroidLaunchHandoffParser.subscription(
            installLink("clash", url, "示例 配置"),
        ) as AndroidLaunchHandoff.Subscription
        assertEquals(url, result.url)
        assertEquals("示例 配置", result.name)
        assertEquals("subscription", result.eventPayload()["kind"])
        assertFalse(result.toString().contains(url))
    }

    @Test
    fun `netpilot accepts http prefill and omits a missing or unsafe optional name`() {
        val url = "http://example.com:8080/config.yml"
        for (link in listOf(
            installLink("netpilot", url),
            installLink("netpilot", url, "name\nsecond line"),
            installLink("netpilot", url, "配".repeat(86)),
            installLink("netpilot", url) + "&name=%FF",
            installLink("netpilot", url, "First") + "&name=Second",
        )) {
            val result = AndroidLaunchHandoffParser.subscription(link) as AndroidLaunchHandoff.Subscription
            assertEquals(url, result.url)
            assertNull(result.name)
        }
    }

    @Test
    fun `invalid or ambiguous links return a fixed error without input data`() {
        val secret = "test-private-token"
        val invalidUrls = listOf(
            "file:///$secret.yaml",
            "javascript:alert('$secret')",
            "",
            "https:",
            "https:///sub?token=$secret",
            "https://example.com/invalid%xx?token=$secret",
            "https://user:$secret@example.com/config",
            "https://example.com/sub#$secret",
            "https://example.com:99999/sub?token=$secret",
            "https://example.com/sub\n$secret",
            "https://example.com/" + "a".repeat(4096) + secret,
        )
        val invalidLinks = invalidUrls.map { installLink("clash", it, secret) } + listOf(
            "clash://install-config?name=$secret",
            "clash://install-config?url=%GG&name=$secret",
            "clash://install-config?url=%FF&name=$secret",
            "clash://install-config?url=https%3A%2F%2Fexample.com&url=$secret",
            "clash://other-host?url=https%3A%2F%2Fexample.com&name=$secret",
            "clash://install-config/unexpected?url=https%3A%2F%2Fexample.com&name=$secret",
            "clash://install-config?name=" + secret.repeat(1200),
        )
        for (link in invalidLinks) {
            val result = AndroidLaunchHandoffParser.subscription(link)
            assertSame(AndroidLaunchHandoff.Error.INVALID_SUBSCRIPTION, result)
            assertEquals(mapOf("kind" to "error", "code" to "invalidSubscription"), result.eventPayload())
            assertFalse(result.toString().contains(secret))
        }
    }

    @Test
    fun `inbox delivers once across listener reattachment and allows another explicit action`() {
        val inbox = AndroidLaunchHandoffInbox()
        val event = AndroidLaunchHandoffParser.subscription(installLink("netpilot", "https://example.com"))
        val first = inbox.begin()
        assertNull(inbox.take())
        inbox.complete(first, event)
        assertSame(event, inbox.take())
        assertNull(inbox.take())
        inbox.complete(first, event)
        assertNull(inbox.take())
        inbox.complete(inbox.begin(), event)
        assertSame(event, inbox.take())
    }

    @Test
    fun `new intent supersedes an old read and teardown invalidates late completion`() {
        val inbox = AndroidLaunchHandoffInbox()
        val pendingRead = inbox.begin()
        val shortcut = inbox.begin()
        inbox.complete(shortcut, AndroidLaunchHandoff.Shortcut.ACTIVITY)
        inbox.complete(pendingRead, AndroidLaunchHandoff.Error.FILE_UNREADABLE)
        assertSame(AndroidLaunchHandoff.Shortcut.ACTIVITY, inbox.take())
        val destroyed = inbox.begin()
        inbox.clear()
        inbox.complete(destroyed, AndroidLaunchHandoff.Error.FILE_UNREADABLE)
        assertNull(inbox.take())
    }

    @Test
    fun `file names require a YAML suffix and safe provider metadata`() {
        assertEquals("配置.yaml", AndroidLaunchHandoffParser.yamlName("配置.yaml"))
        assertEquals("work.YML", AndroidLaunchHandoffParser.yamlName("work.YML"))
        for (name in listOf(null, "notes.txt", ".yaml", "profile.yaml.exe", "private/file.yml", "a\u0000.yaml",
            "配".repeat(84) + ".yaml")) {
            assertNull(AndroidLaunchHandoffParser.yamlName(name))
        }
        assertFalse(AndroidLaunchHandoffParser.isYamlMimeType("application/octet-stream"))
    }

    @Test
    fun `UTF-8 reader preserves YAML with BOM and multibyte text`() {
        val content = "\uFEFFproxies: []\r\n# 本地配置\n"
        assertEquals(content, AndroidLaunchHandoffParser.readYaml(content.byteInputStream()))
    }

    @Test
    fun `reader accepts the byte cap and reads at most one extra byte for overflow`() {
        val limit = AndroidLaunchHandoffParser.MAX_YAML_BYTES
        val exact = ByteArray(limit) { 'x'.code.toByte() }
        assertEquals(limit, AndroidLaunchHandoffParser.readYaml(exact.inputStream()).length)

        var bytesRead = 0
        val oversized = object : InputStream() {
            override fun read(): Int {
                bytesRead++
                return 'x'.code
            }

            override fun read(buffer: ByteArray, offset: Int, length: Int): Int {
                buffer.fill('x'.code.toByte(), offset, offset + length)
                bytesRead += length
                return length
            }
        }
        assertThrows(AndroidLaunchYamlTooLargeException::class.java) {
            AndroidLaunchHandoffParser.readYaml(oversized)
        }
        assertEquals(limit + 1, bytesRead)
    }

    @Test
    fun `empty binary and malformed UTF-8 streams fail with secret-free messages`() {
        val secret = "test-private-yaml"
        for (bytes in listOf(
            byteArrayOf(),
            "\uFEFF \n".toByteArray(),
            "$secret\u0000".toByteArray(),
            "$secret\u001b".toByteArray(),
            secret.toByteArray() + byteArrayOf(0xC3.toByte(), 0x28),
        )) {
            val failure = assertThrows(AndroidProfileFileSourceInvalidException::class.java) {
                AndroidLaunchHandoffParser.readYaml(ByteArrayInputStream(bytes))
            }
            assertFalse(failure.message.orEmpty().contains(secret))
            assertNull(failure.cause)
        }
    }

    private fun installLink(scheme: String, url: String, name: String? = null): String =
        "$scheme://install-config?url=${encode(url)}" + (name?.let { "&name=${encode(it)}" } ?: "")

    private fun encode(value: String): String = URLEncoder.encode(value, Charsets.UTF_8.name())
}
