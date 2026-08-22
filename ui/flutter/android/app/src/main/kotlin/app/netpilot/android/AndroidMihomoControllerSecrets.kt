package app.netpilot.android

import java.io.File
import java.io.FileOutputStream
import java.io.RandomAccessFile
import java.security.SecureRandom
import javax.crypto.Mac
import javax.crypto.spec.SecretKeySpec

internal fun interface AndroidMihomoControllerSecretPort {
    fun secretFor(sessionRef: AndroidTunnelSessionRef): String
}

/**
 * Derives a session-scoped controller credential without storing that credential in Host state.
 * The random master key remains in Android no-backup storage; diagnostics may expose a session
 * reference but cannot reconstruct its HMAC without this app-private key.
 */
internal class AndroidMihomoControllerSecretStore(
    private val noBackupRoot: File,
    private val randomKey: () -> ByteArray = {
        ByteArray(MASTER_KEY_BYTES).also(SecureRandom()::nextBytes)
    },
) : AndroidMihomoControllerSecretPort {
    @Volatile
    private var cachedMasterKey: ByteArray? = null

    override fun secretFor(sessionRef: AndroidTunnelSessionRef): String {
        require(sessionRef.token.isNotBlank()) { "Mihomo controller session token is required" }
        require(sessionRef.generation > 0) { "Mihomo controller session generation is invalid" }
        val mac = Mac.getInstance(HMAC_ALGORITHM)
        mac.init(SecretKeySpec(masterKey(), HMAC_ALGORITHM))
        val identity = "${sessionRef.token}\u0000${sessionRef.generation}"
            .toByteArray(Charsets.UTF_8)
        return mac.doFinal(identity).joinToString("") { byte ->
            "%02x".format(byte.toInt() and 0xff)
        }
    }

    /** Independent domain; never uses or exports a session-scoped controller credential. */
    fun stableUnderlayProof(identity: ByteArray): String {
        require(identity.isNotEmpty() && identity.size <= 65_536)
        val mac = Mac.getInstance(HMAC_ALGORITHM)
        mac.init(SecretKeySpec(masterKey(), HMAC_ALGORITHM))
        mac.update("netpilot-stable-underlay-proof-v1\u0000".toByteArray(Charsets.UTF_8))
        return "sha256:" + mac.doFinal(identity).joinToString("") { byte ->
            "%02x".format(byte.toInt() and 0xff)
        }
    }

    private fun masterKey(): ByteArray {
        cachedMasterKey?.let { return it.copyOf() }
        return synchronized(PROCESS_LOCK) {
            cachedMasterKey?.let { return@synchronized it.copyOf() }
            require(noBackupRoot.isDirectory || noBackupRoot.mkdirs()) {
                "Android no-backup directory is unavailable: ${noBackupRoot.absolutePath}"
            }
            val lockFile = File(noBackupRoot, MASTER_KEY_LOCK_FILE)
            val key = RandomAccessFile(lockFile, "rw").channel.use { channel ->
                channel.lock().use {
                    loadOrCreateMasterKey()
                }
            }
            cachedMasterKey = key.copyOf()
            key
        }
    }

    private fun loadOrCreateMasterKey(): ByteArray {
        val file = File(noBackupRoot, MASTER_KEY_FILE)
        if (file.exists()) {
            check(file.isFile) { "Mihomo controller master key is not a regular file" }
            return file.readBytes().also(::requireValidMasterKey)
        }
        val generated = randomKey().also(::requireValidMasterKey)
        val temporary = File(noBackupRoot, ".$MASTER_KEY_FILE.${System.nanoTime()}.tmp")
        try {
            FileOutputStream(temporary).use { output ->
                output.write(generated)
                output.fd.sync()
            }
            temporary.setReadable(false, false)
            temporary.setWritable(false, false)
            check(temporary.setReadable(true, true) && temporary.setWritable(true, true)) {
                "failed to restrict Mihomo controller master-key permissions"
            }
            check(temporary.renameTo(file)) {
                "failed to publish Mihomo controller master key"
            }
            return generated
        } finally {
            if (temporary.exists()) temporary.delete()
        }
    }

    private fun requireValidMasterKey(value: ByteArray) {
        check(value.size == MASTER_KEY_BYTES) { "Mihomo controller master key is invalid" }
    }

    private companion object {
        const val HMAC_ALGORITHM = "HmacSHA256"
        const val MASTER_KEY_BYTES = 32
        const val MASTER_KEY_FILE = ".netpilot-mihomo-controller-key-v1"
        const val MASTER_KEY_LOCK_FILE = ".netpilot-mihomo-controller-key.lock"
        val PROCESS_LOCK = Any()
    }
}

/** Process-local handle backed by the same cross-process no-backup master key. */
internal object AndroidMihomoControllerSecrets : AndroidMihomoControllerSecretPort {
    private val lock = Any()
    private var root: File? = null
    private var store: AndroidMihomoControllerSecretStore? = null

    fun initialize(noBackupRoot: File) = synchronized(lock) {
        val canonical = noBackupRoot.canonicalFile
        check(root == null || root == canonical) {
            "Mihomo controller secrets are already initialized with a different root"
        }
        if (store == null) {
            root = canonical
            store = AndroidMihomoControllerSecretStore(canonical)
        }
    }

    override fun secretFor(sessionRef: AndroidTunnelSessionRef): String = synchronized(lock) {
        checkNotNull(store) { "Mihomo controller secrets are not initialized" }
            .secretFor(sessionRef)
    }

    fun stableUnderlayProof(identity: ByteArray): String = synchronized(lock) {
        checkNotNull(store) { "Mihomo controller secrets are not initialized" }
            .stableUnderlayProof(identity)
    }
}
