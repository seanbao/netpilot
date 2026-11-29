package app.netpilot.android

import android.content.Intent
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertSame
import org.junit.Test

class AndroidLaunchHandoffChannelTest {
    @Test
    fun `plain share distinguishes a preview from an explicit file before reading content`() {
        val url = "https://feed.example/config"
        val preview = "content://share/preview.jpg"
        val yaml = "content://share/profile.yaml"
        fun send(stream: String?, count: Int, clip: String?): AndroidLaunchHandoff {
            val source = AndroidLaunchHandoffChannel.selectSharedFile(
                "TEXT/PLAIN; charset=utf-8", stream != null, stream, count, clip)
            return receive(Intent.ACTION_SEND, "text/plain", url, file = source?.let { file -> {
                file.read(file.uri.substringAfterLast('/'),
                    { AndroidLaunchHandoffChannel.sharedText { url } },
                    { check(file.uri == yaml); "proxies: []" })
            } })
        }
        assertEquals(url, (send(null, 1, preview) as AndroidLaunchHandoff.Subscription).url)
        val imported = send(null, 1, yaml) as AndroidLaunchHandoff.YamlFile
        assertEquals("profile.yaml", imported.name)
        assertEquals("proxies: []", imported.content)
        assertSame(AndroidLaunchHandoff.Error.INVALID_FILE, send(preview, 1, preview))
        assertEquals(url, (send(null, 2, null) as AndroidLaunchHandoff.Subscription).url)
    }

    @Test
    fun `plain text shares read EXTRA_TEXT and deliver only editable subscription fields`() {
        val url = "https://example.com/sub?key=a+b"
        for ((text, name) in listOf(
            url to null,
            "clash://install-config?url=https%3A%2F%2Fexample.com%2Fsub%3Fkey%3Da+b&name=Work" to "Work",
            "netpilot://install-config?url=$url" to null,
        )) {
            for (mime in listOf("text/plain", "TEXT/PLAIN; charset=utf-8")) {
                val handoff = receive(Intent.ACTION_SEND, mime, text = StringBuilder(text)) as AndroidLaunchHandoff.Subscription
                assertEquals(url, handoff.url)
                assertEquals(name, handoff.name)
            }
        }
        for (text in listOf("notes", "http://172.16.1.2:7890/", null)) {
            assertSame(AndroidLaunchHandoff.Error.INVALID_SUBSCRIPTION, receive(Intent.ACTION_SEND, "text/plain", text))
        }
    }

    @Test
    fun `oversized EXTRA_TEXT is rejected before copying it to a String`() {
        val oversized = object : CharSequence {
            override val length = AndroidLaunchHandoffParser.MAX_INSTALL_LINK_LENGTH + 1
            override fun get(index: Int): Char = error("must not inspect oversized text")
            override fun subSequence(startIndex: Int, endIndex: Int): CharSequence = error("must not truncate text")
            override fun toString(): String = error("must not copy oversized text")
        }
        assertSame(AndroidLaunchHandoff.Error.INVALID_SUBSCRIPTION, receive(Intent.ACTION_SEND, "text/plain", oversized))
    }

    @Test
    fun `open and share prefer the attached YAML to text and validate its name before opening`() {
        val content = "\uFEFFproxies: []\n# 配置\n"
        for (action in listOf(Intent.ACTION_SEND, Intent.ACTION_VIEW)) {
            for (mime in listOf("application/octet-stream", "text/yaml; charset=utf-8", "text/plain; charset=utf-8")) {
                for (name in listOf("my-config.yaml", "work.YML", "readable.txt", "archive.bin", "document.pdf", "other.apk")) {
                    var opens = 0
                    val handoff = receive(action, mime, text = "https://example.com/ignored", file = {
                        AndroidLaunchHandoffParser.yamlFile(name) {
                            opens++
                            content.byteInputStream().use(AndroidLaunchHandoffParser::readYaml)
                        }
                    })
                    if (name.endsWith(".yaml") || name.endsWith(".YML")) {
                        assertEquals(1, opens)
                        assertEquals(name, (handoff as AndroidLaunchHandoff.YamlFile).name)
                        assertEquals(content, handoff.content)
                    } else {
                        assertEquals(0, opens)
                        assertSame(AndroidLaunchHandoff.Error.INVALID_FILE, handoff)
                    }
                }
            }
        }
    }

    @Test
    fun `only plain text SEND can fall back to EXTRA_TEXT`() {
        for ((action, mime) in listOf(
            Intent.ACTION_VIEW to "text/plain", Intent.ACTION_SEND to "text/plainish",
            Intent.ACTION_SEND to "application/octet-stream", Intent.ACTION_SEND to null,
        )) {
            val delivered = mutableListOf<AndroidLaunchHandoff>()
            AndroidLaunchHandoffChannel.receiveContent(action, mime, null, { error("unexpected text read") }, delivered::add)
            assertSame(AndroidLaunchHandoff.Error.INVALID_FILE, delivered.single())
        }
    }

    private fun receive(
        action: String, mime: String, text: CharSequence? = null,
        file: (() -> AndroidLaunchHandoff)? = null,
    ): AndroidLaunchHandoff {
        val delivered = mutableListOf<AndroidLaunchHandoff>()
        AndroidLaunchHandoffChannel.receiveContent(action, mime,
            readFile = file?.let { read -> { delivered.add(read()) } },
            textExtra = { key ->
                assertNull("a stream must win over EXTRA_TEXT", file)
                assertEquals(Intent.EXTRA_TEXT, key)
                text
            },
            deliver = delivered::add,
        )
        return delivered.single()
    }
}
