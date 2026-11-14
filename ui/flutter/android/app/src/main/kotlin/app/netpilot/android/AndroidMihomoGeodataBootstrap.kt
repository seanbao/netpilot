package app.netpilot.android

import android.content.Context
import android.os.Build
import android.system.Os
import android.system.OsConstants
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
private const val BUFFER_SIZE = 64 * 1024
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
        val app = context.applicationContext
        @Suppress("DEPRECATION")
        val apkRevision = runCatching {
            val updated = app.packageManager.getPackageInfo(app.packageName, 0).lastUpdateTime
            "$updated/${app.applicationInfo.sourceDir}"
        }.getOrNull()
        prepare(homeDirectory, AndroidMihomoGeodataAssetSource { app.assets.open(it) },
            File(app.noBackupFilesDir, "mihomo-geodata.receipt"), apkRevision)
    }

    internal fun prepare(
        homeDirectory: File,
        assets: AndroidMihomoGeodataAssetSource,
        receipt: File? = null,
        apkRevision: String? = null,
        stat: (File) -> String? = ::fileIdentity,
        openInstalled: (File) -> InputStream = File::inputStream,
    ) = synchronized(this) {
        require(homeDirectory.isDirectory || homeDirectory.mkdirs()) {
            "Mihomo home directory is unavailable: ${homeDirectory.absolutePath}"
        }
        val canonicalHome = homeDirectory.canonicalFile
        val manifest = assets.open(MIHOMO_GEODATA_LOCK_ASSET).use { it.readBytes() }
        val artifacts = parseLock(manifest.inputStream())
        val revision = apkRevision?.let { it + "/" + MessageDigest.getInstance("SHA-256").digest(manifest).toHex() }
        val lockFile = File(canonicalHome, MIHOMO_GEODATA_BOOTSTRAP_LOCK)
        RandomAccessFile(lockFile, "rw").channel.use { channel ->
            channel.lock().use {
                val previous = readReceipt(receipt)
                val verified = Properties()
                for (artifact in artifacts) {
                    val file = File(canonicalHome, artifact.destinationName)
                    require(file.canonicalFile == file) { "unsafe Mihomo geodata destination" }
                    val key = artifact.destinationName
                    var identity = if (revision != null) stat(file) else null
                    if (identity != null && previous.getProperty("revision") == revision &&
                        previous.getProperty(key) == identity && file.length() == artifact.size
                    ) {
                        verified.setProperty(key, identity)
                        continue
                    }

                    if (!file.isFile || file.length() != artifact.size || sha256(openInstalled(file)) != artifact.sha256) {
                        installArtifact(canonicalHome, artifact, assets)
                        identity = if (revision != null) stat(file) else null
                        // Link the verified published bytes to the inode recorded in the receipt.
                        if (identity != null) check(sha256(openInstalled(file)) == artifact.sha256) {
                            "published geodata checksum mismatch"
                        }
                    }
                    if (identity != null) {
                        val after = stat(file)
                        if (after != null) {
                            check(after == identity) { "geodata changed during verification" }
                            verified.setProperty(key, identity)
                        }
                    }
                }
                retireLegacyCountryDatabase(canonicalHome)
                if (receipt != null && revision != null && verified.isNotEmpty()) {
                    verified.setProperty("revision", revision)
                    if (verified != previous) writeReceipt(receipt, verified)
                }
            }
        }
    }

    // Nanosecond ctime also catches an in-place rewrite that restores the original mtime.
    private fun fileIdentity(file: File): String? {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.O_MR1) return null
        return runCatching {
            val s = Os.stat(file.path)
            if (!OsConstants.S_ISREG(s.st_mode)) return null
            "${s.st_dev}/${s.st_ino}/${s.st_size}/${s.st_mtim.tv_sec}/${s.st_mtim.tv_nsec}/${s.st_ctim.tv_sec}/${s.st_ctim.tv_nsec}"
        }.getOrNull()
    }

    private fun readReceipt(file: File?): Properties = runCatching {
        Properties().apply {
            if (file != null && file.length() in 1..4096) file.inputStream().use { load(it) }
        }
    }.getOrElse { Properties() }

    private fun writeReceipt(file: File, values: Properties) {
        // A missing receipt only costs a future verification. Never publish a partial record.
        runCatching {
            val temporary = File.createTempFile(".geodata-receipt-", ".tmp", file.parentFile)
            try {
                temporary.outputStream().use { output ->
                    values.store(output, null)
                    output.fd.sync()
                }
                temporary.renameTo(file)
            } finally {
                temporary.delete()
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
        val temporary = File.createTempFile(".${artifact.destinationName}.", ".tmp", canonicalHome)
        try {
            val digest = MessageDigest.getInstance("SHA-256")
            var written = 0L
            assets.open("$MIHOMO_GEODATA_ASSET_ROOT/${artifact.destinationName}").use { input ->
                FileOutputStream(temporary).use { output ->
                    val buffer = ByteArray(BUFFER_SIZE)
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

    private fun sha256(source: InputStream): String {
        val digest = MessageDigest.getInstance("SHA-256")
        source.use { input ->
            val buffer = ByteArray(BUFFER_SIZE)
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
