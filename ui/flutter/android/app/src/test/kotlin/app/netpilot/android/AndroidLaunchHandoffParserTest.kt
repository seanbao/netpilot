package app.netpilot.android

import java.io.ByteArrayInputStream
import java.io.InputStream
import java.net.URLEncoder
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertSame
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidLaunchHandoffParserTest {
    @Test fun activeQrScanSurvivesRecreationAndConsumesOnlyItsOwnResultOnce() {
        val original = AndroidQrScanHandoff()
        val replies = mutableListOf<AndroidLaunchHandoff.Subscription?>()
        val token = requireNotNull(original.begin { replies.add(it) })
        val subscription = AndroidLaunchHandoff.Subscription("https://example.org/feed", "Test")
        original.detach()
        val replacement = AndroidQrScanHandoff(token)
        val inbox = AndroidLaunchHandoffInbox()
        val deliver: (AndroidLaunchHandoff.Subscription) -> Unit = { inbox.complete(inbox.begin(), it) }
        replacement.finish("unrelated", subscription, deliver)
        replacement.finish(token, subscription, deliver)
        replacement.finish(token, subscription, deliver)
        val events = mutableListOf<Map<String, Any?>>()
        inbox.listen { events.add(it) }
        assertEquals(1, events.size)
        assertEquals(subscription.url, events.single()["url"])
        assertEquals(true, inbox.acknowledge(events.single()["handoffId"] as Long))
        inbox.listen { events.add(it) }
        assertEquals(1, events.size)
        assertEquals(listOf(null), replies)
    }

    @Test
    fun `unsupported filename, malformed text, excess size and unreadable document have distinct feedback`() {
        val parser = AndroidLaunchHandoffParser
        assertSame(AndroidLaunchHandoff.Error.INVALID_FILE, parser.yamlFile("readable.txt") { error("unexpected read") })
        assertSame(AndroidLaunchHandoff.Error.INVALID_YAML, parser.yamlFile("profile.yaml") {
            parser.readYaml(byteArrayOf(0).inputStream())
        })
        assertSame(AndroidLaunchHandoff.Error.FILE_TOO_LARGE, parser.yamlFile("profile.yml") {
            throw AndroidLaunchYamlTooLargeException()
        })
        assertSame(AndroidLaunchHandoff.Error.FILE_UNREADABLE, parser.yamlFile("profile.yaml") {
            throw SecurityException()
        })
    }

    @Test
    fun `shared text preserves direct and wrapped subscription values`() {
        val url = "https://example.com/feed?token=a+b%2Bc&group=1"
        for (direct in listOf(url, "HTTPS://example.com/feed", "https://192.168.1.4:443/sub.yml", "https://[fd12::1]/sub.yml")) {
            val handoff = AndroidLaunchHandoffParser.sharedSubscriptionText("  $direct  ") as AndroidLaunchHandoff.Subscription
            assertEquals(direct, handoff.url)
            assertNull(handoff.name)
        }
        for (scheme in listOf("CLASH", "NetPilot")) {
            val wrapped = "$scheme://install-config?url=https%3A%2F%2Fexample.com%2Ffeed%3Ftoken%3Da+b%252Bc%26group%3D1"
            val handoff = AndroidLaunchHandoffParser.sharedSubscriptionText("$wrapped&name=Travel%20%E9%85%8D%E7%BD%AE") as AndroidLaunchHandoff.Subscription
            assertEquals(url, handoff.url)
            assertEquals("Travel 配置", handoff.name)
            assertNull((AndroidLaunchHandoffParser.sharedSubscriptionText("$wrapped&name=bad%00name") as AndroidLaunchHandoff.Subscription).name)
        }
    }

    @Test
    fun `shared text rejects non links controls raw oversize and bare LAN proxies`() {
        val url = "https://example.com/feed"
        val wrapped = installLink("netpilot", url)
        for (invalid in listOf(
            "", "some notes", "Share this: $url", "$url\n", "$url\u0000", "https://user@example.com/",
            "http://192.168.1.4:7890/", "http://10.0.0.1:80", "$wrapped&url=$url", "$wrapped&url", "$wrapped#fragment",
            "http://[fd12::1]:7890/", "http://[fe80::1]:7890",
            "http://example.com/profile.yaml", "https://example.com:8443/profile.yaml",
            "clash://install-config?url=%GG", " ".repeat(AndroidLaunchHandoffParser.MAX_INSTALL_LINK_LENGTH) + url,
        )) {
            assertSame(AndroidLaunchHandoff.Error.INVALID_SUBSCRIPTION, AndroidLaunchHandoffParser.sharedSubscriptionText(invalid))
        }
        val atLimit = url.padEnd(AndroidLaunchHandoffParser.MAX_INSTALL_LINK_LENGTH)
        assertEquals(url, (AndroidLaunchHandoffParser.sharedSubscriptionText(atLimit) as AndroidLaunchHandoff.Subscription).url)
        assertSame(AndroidLaunchHandoff.Error.INVALID_SUBSCRIPTION, AndroidLaunchHandoffParser.sharedSubscriptionText("$atLimit "))
    }

    @Test
    fun `scan trims padding and install schemes preserve literal and escaped plus`() {
        for (scheme in listOf("CLASH", "NetPilot")) {
            val link = "$scheme://install-config?url=https%3A%2F%2Fexample.com%2Fsub%3Fk%3Da+b%2Bc"
            val result = AndroidLaunchHandoffParser.scannedSubscription("  $link\n") as AndroidLaunchHandoff.Subscription
            assertEquals("https://example.com/sub?k=a+b+c", result.url)
            for (suffix in listOf("&name=50%", "&name=%G0", "&name=%0")) {
                assertEquals(AndroidLaunchHandoff.Error.INVALID_SUBSCRIPTION, AndroidLaunchHandoffParser.subscription(link + suffix))
                assertEquals(AndroidQrScanResult.Hint.InvalidLink, AndroidLaunchHandoffParser.scannedSubscription(link + suffix))
            }
        }
    }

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
    fun `netpilot accepts https prefill and omits a missing or unsafe optional name`() {
        val url = "https://example.com:443/config.yml"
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
            "http://example.com/profile.yaml",
            "https://example.com:8443/profile.yaml",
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
    fun `retained inbox replays YAML across recreation until receipt then never delivers it again`() {
        val inbox = AndroidLaunchHandoffInbox()
        val event = AndroidLaunchHandoff.YamlFile("shared.yml", "rules: []")
        val first = inbox.begin()
        val original = mutableListOf<Map<String, Any?>>()
        val recreated = mutableListOf<Map<String, Any?>>()
        inbox.listen(original::add)
        inbox.complete(first, event)
        inbox.listen(null)
        assertNull(AndroidLaunchHandoffInbox.restore(null))
        assertNull(AndroidLaunchHandoffInbox.restore("another-activity"))
        val restored = checkNotNull(AndroidLaunchHandoffInbox.restore(inbox.restorationKey))
        restored.listen(recreated::add)
        assertEquals(listOf(event.eventPayload() + ("handoffId" to first)), original)
        assertEquals(original, recreated)
        assertTrue(restored.acknowledge(first))
        assertNull(AndroidLaunchHandoffInbox.restore(inbox.restorationKey))
        inbox.listen(null)
        inbox.listen(recreated::add)
        inbox.complete(first, event)
        assertFalse(inbox.acknowledge(first))
        assertEquals(1, recreated.size)
        val next = inbox.begin()
        assertTrue(next > first)
        inbox.complete(next, event)
        assertFalse(inbox.acknowledge(first))
        assertTrue(inbox.acknowledge(next))
        assertEquals(listOf(first, next), recreated.map { it["handoffId"] })
    }

    @Test
    fun `restored Activity receives an in-flight file read and a newer launch retires its restoration key`() {
        val original = AndroidLaunchHandoffInbox()
        val first = original.begin()
        val restored = checkNotNull(AndroidLaunchHandoffInbox.restore(original.restorationKey))
        val events = mutableListOf<Map<String, Any?>>()
        restored.listen(events::add)
        val file = AndroidLaunchHandoff.YamlFile("restored.yml", "rules: []")
        original.complete(first, file)
        assertEquals(listOf(file.eventPayload() + ("handoffId" to first)), events)

        val nextInbox = AndroidLaunchHandoffInbox()
        val nextId = nextInbox.begin()
        assertTrue(nextId > first)
        assertNull(AndroidLaunchHandoffInbox.restore(original.restorationKey))
        assertFalse(original.acknowledge(first))
        assertSame(nextInbox, AndroidLaunchHandoffInbox.restore(nextInbox.restorationKey))
        nextInbox.clear()
    }

    @Test
    fun `new intent supersedes an old read and teardown invalidates late completion`() {
        val inbox = AndroidLaunchHandoffInbox()
        val pendingRead = inbox.begin()
        val shortcut = inbox.begin()
        inbox.complete(shortcut, AndroidLaunchHandoff.Shortcut.ACTIVITY)
        inbox.complete(pendingRead, AndroidLaunchHandoff.Error.FILE_UNREADABLE)
        val events = mutableListOf<Map<String, Any?>>()
        inbox.listen(events::add)
        assertEquals(listOf(AndroidLaunchHandoff.Shortcut.ACTIVITY.eventPayload() + ("handoffId" to shortcut)), events)
        val destroyed = inbox.begin()
        assertFalse(inbox.acknowledge(shortcut))
        inbox.clear()
        inbox.complete(destroyed, AndroidLaunchHandoff.Error.FILE_UNREADABLE)
        inbox.listen(events::add)
        assertEquals(1, events.size)
    }

    @Test
    fun `file names require a YAML suffix and safe provider metadata`() {
        assertEquals("配置.yaml", AndroidLaunchHandoffParser.yamlName("配置.yaml"))
        assertEquals("work.YML", AndroidLaunchHandoffParser.yamlName("work.YML"))
        for (name in listOf(null, "notes.txt", ".yaml", "profile.yaml.exe", "private/file.yml", "a\u0000.yaml",
            "配".repeat(84) + ".yaml")) {
            assertNull(AndroidLaunchHandoffParser.yamlName(name))
        }
        assertTrue(AndroidLaunchHandoffParser.isYamlMimeType("application/octet-stream"))
        assertTrue(AndroidLaunchHandoffParser.isYamlMimeType(" TEXT/YAML ; charset=utf-8"))
        assertFalse(AndroidLaunchHandoffParser.isYamlMimeType("application/pdf"))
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

    private fun encode(value: String): String = URLEncoder.encode(value, Charsets.UTF_8.name()).replace("+", "%20")
}
