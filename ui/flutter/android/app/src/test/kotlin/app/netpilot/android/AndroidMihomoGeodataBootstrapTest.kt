package app.netpilot.android

import java.io.ByteArrayInputStream
import java.io.File
import java.nio.file.Files
import java.security.MessageDigest
import java.util.concurrent.ConcurrentHashMap
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Test

class AndroidMihomoGeodataBootstrapTest {
    @Test
    fun `receipt requires verified inode, lock and APK identity`() = withFixture { fixture ->
        val receipt = File(fixture.home.parentFile, "private.receipt")
        var apk = "install-1"
        var inode = 1
        var statAvailable = true
        val hashed = mutableListOf<String>()
        fun prepare() {
            hashed.clear()
            AndroidMihomoGeodataBootstrap.prepare(fixture.home, fixture.source, receipt, apk,
                stat = { file -> if (statAvailable && file.isFile) "${file.name}/$inode/${file.length()}" else null },
                openInstalled = { file -> hashed.add(file.name); file.inputStream() },
            )
        }
        prepare()
        prepare()
        assertEquals(emptyList<String>(), hashed)
        val site = File(fixture.home, "GeoSite.dat")
        site.writeBytes(ByteArray(site.length().toInt()))
        inode++
        prepare()
        assertArrayEquals(fixture.payloads.getValue(site.name), site.readBytes())
        assertEquals(fixture.payloads.keys, hashed.toSet())

        fixture.manifestOverride = fixture.manifest + "revision=next\n"
        prepare()
        assertEquals(fixture.payloads.keys, hashed.toSet())
        prepare()
        assertEquals(emptyList<String>(), hashed)
        apk = "install-2"
        prepare()
        assertEquals(fixture.payloads.keys, hashed.toSet())
        receipt.writeText("malformed\\uZZZZ")
        prepare()
        assertEquals(fixture.payloads.keys, hashed.toSet())
        statAvailable = false
        prepare()
        assertEquals(fixture.payloads.keys, hashed.toSet())
    }

    @Test
    fun `installs all locked assets and does not reopen valid payloads`() = withFixture { fixture ->
        AndroidMihomoGeodataBootstrap.prepare(fixture.home, fixture.source)

        fixture.payloads.forEach { (name, payload) ->
            assertArrayEquals(payload, File(fixture.home, name).readBytes())
            assertEquals(1, fixture.opens["mihomo/$name"])
        }

        AndroidMihomoGeodataBootstrap.prepare(fixture.home, fixture.source)

        fixture.payloads.keys.forEach { name ->
            assertEquals(1, fixture.opens["mihomo/$name"])
        }
        assertEquals(2, fixture.opens["mihomo/geodata-lock.properties"])
    }

    @Test
    fun `repairs a truncated destination from the bundled asset`() = withFixture { fixture ->
        AndroidMihomoGeodataBootstrap.prepare(fixture.home, fixture.source)
        File(fixture.home, "GeoSite.dat").writeBytes(byteArrayOf(1, 2, 3))

        AndroidMihomoGeodataBootstrap.prepare(fixture.home, fixture.source)

        assertArrayEquals(
            fixture.payloads.getValue("GeoSite.dat"),
            File(fixture.home, "GeoSite.dat").readBytes(),
        )
        assertEquals(2, fixture.opens["mihomo/GeoSite.dat"])
    }

    @Test
    fun `retires the legacy country database after installing full metadb`() = withFixture { fixture ->
        val legacy = File(fixture.home, "Country.mmdb").apply { writeBytes(byteArrayOf(1, 2, 3)) }

        AndroidMihomoGeodataBootstrap.prepare(fixture.home, fixture.source)

        assertEquals(false, legacy.exists())
        assertArrayEquals(
            fixture.payloads.getValue("geoip.metadb"),
            File(fixture.home, "geoip.metadb").readBytes(),
        )
    }

    @Test
    fun `rejects a corrupt APK asset before replacing the existing file`() = withFixture { fixture ->
        val existing = byteArrayOf(9, 8, 7)
        val destination = File(fixture.home, "GeoSite.dat").apply { writeBytes(existing) }
        fixture.assetOverrides["mihomo/GeoSite.dat"] = byteArrayOf(4, 5, 6)

        assertThrows(IllegalStateException::class.java) {
            AndroidMihomoGeodataBootstrap.prepare(fixture.home, fixture.source)
        }

        assertArrayEquals(existing, destination.readBytes())
        assertEquals(emptyList<File>(), fixture.home.listFiles().orEmpty().filter { it.name.endsWith(".tmp") })
    }

    @Test
    fun `rejects a lock that omits a required database`() = withFixture { fixture ->
        fixture.manifestOverride = fixture.manifest.replace(
            "artifacts=GeoSite.dat,geoip.metadb,GeoIP.dat",
            "artifacts=GeoSite.dat,geoip.metadb",
        )

        assertThrows(IllegalArgumentException::class.java) {
            AndroidMihomoGeodataBootstrap.prepare(fixture.home, fixture.source)
        }
        assertEquals(false, File(fixture.home, "GeoSite.dat").exists())
    }

    private fun withFixture(block: (Fixture) -> Unit) {
        val root = Files.createTempDirectory("netpilot-mihomo-geodata-").toFile()
        try {
            block(Fixture(root))
        } finally {
            root.deleteRecursively()
        }
    }

    private class Fixture(root: File) {
        val home = File(root, "working").apply { mkdirs() }
        val payloads =
            linkedMapOf(
                "GeoSite.dat" to "site-fixture".toByteArray(),
                "geoip.metadb" to "metadb-fixture".toByteArray(),
                "GeoIP.dat" to "geoip-fixture".toByteArray(),
            )
        val opens = ConcurrentHashMap<String, Int>()
        val assetOverrides = ConcurrentHashMap<String, ByteArray>()
        val manifest = buildManifest(payloads)
        var manifestOverride: String? = null
        val source =
            AndroidMihomoGeodataAssetSource { path ->
                opens.merge(path, 1, Int::plus)
                when (path) {
                    "mihomo/geodata-lock.properties" ->
                        ByteArrayInputStream((manifestOverride ?: manifest).toByteArray())
                    else -> {
                        val payload =
                            assetOverrides[path]
                                ?: payloads[path.removePrefix("mihomo/")]
                                ?: error("unexpected asset: $path")
                        ByteArrayInputStream(payload)
                    }
                }
            }
    }

    companion object {
        private fun buildManifest(payloads: Map<String, ByteArray>): String = buildString {
            appendLine("format=1")
            appendLine("artifacts=GeoSite.dat,geoip.metadb,GeoIP.dat")
            payloads.forEach { (name, payload) ->
                appendLine("$name.size=${payload.size}")
                appendLine("$name.sha256=${sha256(payload)}")
            }
        }

        private fun sha256(payload: ByteArray): String =
            MessageDigest
                .getInstance("SHA-256")
                .digest(payload)
                .joinToString("") { byte ->
                    (byte.toInt() and 0xff).toString(16).padStart(2, '0')
                }
    }
}
