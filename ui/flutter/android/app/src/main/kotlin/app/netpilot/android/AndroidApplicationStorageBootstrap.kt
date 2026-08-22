package app.netpilot.android

import java.io.File
import java.io.IOException

/** A storage failure is retryable, never a successful migration or a new storage location. */
internal class AndroidApplicationStorageUnavailableException(
    message: String,
    cause: Throwable? = null,
) : IllegalStateException(message, cause)

/** One process owner for migration plus secret-store setup, before Host or Core publication. */
internal class AndroidApplicationStorageBootstrap(
    private val prepare: (File) -> Unit,
) {
    private val lock = Any()
    private var preparedRoot: File? = null

    fun ensureReady(noBackupRoot: File) {
        val canonical = storageOperation { noBackupRoot.canonicalFile }
        synchronized(lock) {
            check(preparedRoot == null || preparedRoot == canonical) {
                "App-private storage bootstrap cannot change its root"
            }
            if (preparedRoot == canonical) return
            storageOperation { prepare(canonical) }
            // Failed migration or secret-store setup never publishes this success.
            preparedRoot = canonical
        }
    }

    /** Application startup stays alive; Host/Core callers still require ensureReady themselves. */
    fun prepareForApplication(
        noBackupRoot: File,
        reportUnavailable: (AndroidApplicationStorageUnavailableException) -> Unit = {},
    ): Boolean = try {
        ensureReady(noBackupRoot)
        true
    } catch (failure: AndroidApplicationStorageUnavailableException) {
        runCatching { reportUnavailable(failure) }
        false
    }

    private inline fun <T> storageOperation(action: () -> T): T = try {
        action()
    } catch (failure: IOException) {
        throw AndroidApplicationStorageUnavailableException("App-private storage I/O is unavailable", failure)
    } catch (failure: SecurityException) {
        throw AndroidApplicationStorageUnavailableException("App-private storage access is unavailable", failure)
    }
}
