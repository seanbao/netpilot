package app.netpilot.android

import android.content.Context
import java.io.File
import java.io.FileOutputStream
import java.io.InputStream
import java.io.RandomAccessFile
import java.security.MessageDigest
import java.util.Properties

private const val MIHOMO_GEODATA_ASSET_ROOT = "mihomo"
private const val MIHOMO_GEODATA_LOCK_ASSET =
    "$MIHOMO_GEODATA_ASSET_ROOT/geodata-lock.properties"
private const val MIHOMO_GEODATA_BOOTSTRAP_LOCK = ".netpilot-mihomo-geodata.lock"
private val REQUIRED_MIHOMO_GEODATA = setOf("GeoSite.dat", "geoip.metadb", "GeoIP.dat")
private val SHA256_PATTERN = Regex("[0-9a-f]{64}")
private val SAFE_ASSET_NAME_PATTERN = Regex("[A-Za-z0-9._-]+")

internal data class AndroidMihomoGeodataArtifact(
    val destinationName: String,
    val size: Long,
    val sha256: String,
)

internal fun interface AndroidMihomoGeodataAssetSource {
    fun open(path: String): InputStream
}

/**
 * Installs the checksum-pinned GEO databases before Mihomo parses any imported configuration.
 *
 * Config parsing is allowed to use only the files bundled into the APK. A missing, truncated, or
 * stale file is repaired from the APK under a cross-process lock, so `GEOSITE`/`GEOIP` rules never
 * turn the first VPN start into a hidden GitHub download.
 */
internal object AndroidMihomoGeodataBootstrap {
    fun prepare(context: Context, homeDirectory: File) {
        val assets = context.applicationContext.assets
        prepare(homeDirectory) { path -> assets.open(path) }
    }

    internal fun prepare(
        homeDirectory: File,
        assets: AndroidMihomoGeodataAssetSource,
    ) = synchronized(this) {
        require(homeDirectory.isDirectory || homeDirectory.mkdirs()) {
            "Mihomo home directory is unavailable: ${homeDirectory.absolutePath}"
        }
        val canonicalHome = homeDirectory.canonicalFile
        val artifacts = assets.open(MIHOMO_GEODATA_LOCK_ASSET).use(::parseLock)
        val lockFile = File(canonicalHome, MIHOMO_GEODATA_BOOTSTRAP_LOCK)
        RandomAccessFile(lockFile, "rw").channel.use { channel ->
            channel.lock().use {
                artifacts.forEach { artifact ->
                    installArtifact(canonicalHome, artifact, assets)
                }
                retireLegacyCountryDatabase(canonicalHome)
            }
        }
    }

    private fun parseLock(input: InputStream): List<AndroidMihomoGeodataArtifact> {
        val properties = Properties().apply { load(input) }
        require(properties.getProperty("format") == "1") {
            "unsupported Mihomo geodata lock format"
        }
        val names =
            properties
                .getProperty("artifacts")
                ?.split(',')
                ?.map(String::trim)
                ?.filter(String::isNotEmpty)
                ?.toSet()
                ?: emptySet()
        require(names == REQUIRED_MIHOMO_GEODATA) {
            "Mihomo geodata lock must contain exactly ${REQUIRED_MIHOMO_GEODATA.sorted()}"
        }
        return names.sorted().map { name ->
            require(SAFE_ASSET_NAME_PATTERN.matches(name)) {
                "unsafe Mihomo geodata destination: $name"
            }
            val size = properties.getProperty("$name.size")?.toLongOrNull()
            require(size != null && size > 0L) { "invalid Mihomo geodata size for $name" }
            val sha256 = properties.getProperty("$name.sha256")?.lowercase().orEmpty()
            require(SHA256_PATTERN.matches(sha256)) {
                "invalid Mihomo geodata SHA-256 for $name"
            }
            AndroidMihomoGeodataArtifact(name, size, sha256)
        }
    }

    private fun installArtifact(
        canonicalHome: File,
        artifact: AndroidMihomoGeodataArtifact,
        assets: AndroidMihomoGeodataAssetSource,
    ) {
        val destination = File(canonicalHome, artifact.destinationName)
        require(destination.canonicalFile.parentFile == canonicalHome) {
            "unsafe Mihomo geodata destination: ${artifact.destinationName}"
        }
        if (matches(destination, artifact)) return

        val temporary = File.createTempFile(".${artifact.destinationName}.", ".tmp", canonicalHome)
        try {
            val digest = MessageDigest.getInstance("SHA-256")
            var written = 0L
            assets.open("$MIHOMO_GEODATA_ASSET_ROOT/${artifact.destinationName}").use { input ->
                FileOutputStream(temporary).use { output ->
                    val buffer = ByteArray(DEFAULT_BUFFER_SIZE)
                    while (true) {
                        val count = input.read(buffer)
                        if (count < 0) break
                        output.write(buffer, 0, count)
                        digest.update(buffer, 0, count)
                        written += count
                    }
                    output.fd.sync()
                }
            }
            val copiedSha256 = digest.digest().toHex()
            check(written == artifact.size && copiedSha256 == artifact.sha256) {
                "bundled Mihomo geodata is inconsistent: ${artifact.destinationName}"
            }
            check(!destination.exists() || destination.delete()) {
                "cannot replace Mihomo geodata: ${destination.absolutePath}"
            }
            check(temporary.renameTo(destination)) {
                "cannot publish Mihomo geodata: ${destination.absolutePath}"
            }
        } finally {
            if (temporary.exists()) temporary.delete()
        }
    }

    private fun retireLegacyCountryDatabase(canonicalHome: File) {
        canonicalHome.listFiles().orEmpty()
            .filter { file -> file.name.equals("Country.mmdb", ignoreCase = true) }
            .forEach { file ->
                require(file.canonicalFile.parentFile == canonicalHome) {
                    "unsafe legacy Mihomo geodata path: ${file.absolutePath}"
                }
                check(file.delete()) {
                    "cannot retire legacy Mihomo geodata: ${file.absolutePath}"
                }
            }
    }

    private fun matches(file: File, artifact: AndroidMihomoGeodataArtifact): Boolean =
        file.isFile && file.length() == artifact.size && sha256(file) == artifact.sha256

    private fun sha256(file: File): String {
        val digest = MessageDigest.getInstance("SHA-256")
        file.inputStream().buffered().use { input ->
            val buffer = ByteArray(DEFAULT_BUFFER_SIZE)
            while (true) {
                val count = input.read(buffer)
                if (count < 0) break
                digest.update(buffer, 0, count)
            }
        }
        return digest.digest().toHex()
    }

    private fun ByteArray.toHex(): String =
        joinToString("") { byte ->
            (byte.toInt() and 0xff).toString(16).padStart(2, '0')
        }
}
