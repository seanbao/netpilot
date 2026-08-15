package app.netpilot.android

import android.content.Context
import java.io.File

/**
 * Process-owned SQLite composition to be shared by Activity and Service wiring.
 *
 * [store] is owned by [AndroidSqlitePlatformStateProductionOwner]; consumers must not close it
 * directly. There is intentionally no AtomicFile store, factory, or fallback in this boundary.
 */
internal class AndroidSqlitePlatformStateComposition internal constructor(
    val applicationContext: Context,
    val databaseFile: File,
    val store: AndroidSqlitePlatformStateStore,
    val bootstrapOutcome: AndroidPlatformStateBootstrapOutcome,
)

/**
 * Owns one SQLite store for one Android process.
 *
 * Construction is lazy and serialized, so independently started Activity and Service callers
 * converge on the same composition. Failed opens/bootstraps close the unpublished store and remain
 * retryable. [close] is terminal; [resetForTests] explicitly closes and re-enables the owner
 * without deleting durable files.
 */
internal class AndroidSqlitePlatformStateProductionOwner(
    private val databaseName: String = AndroidSqlitePlatformStateStore.DATABASE_NAME,
    private val corruptionReporter: AndroidPlatformStateCorruptionReporter =
        AndroidPlatformStateCorruptionReporter { _ -> },
    private val bootstrapFactory: AndroidPlatformStateBootstrapFactory =
        AndroidPlatformStateFreshBootstrapFactory(),
) : AutoCloseable {
    private val lock = Any()

    @Volatile
    private var composition: AndroidSqlitePlatformStateComposition? = null

    @Volatile
    private var closed = false

    fun acquire(context: Context): AndroidSqlitePlatformStateComposition {
        synchronized(lock) {
            check(!closed) { "SQLite platform-state production owner is closed" }
            composition?.let { return it }

            val appContext = context.applicationContext
            val databaseFile = AndroidSqlitePlatformStateStore.databaseFile(appContext, databaseName)
            requireNoBackupOwnership(appContext, databaseFile)
            val opened = AndroidSqlitePlatformStateStore.open(
                context = appContext,
                databaseName = databaseName,
                corruptionReporter = corruptionReporter,
            )
            return try {
                val outcome = AndroidPlatformStateBootstrapStateMachine.installIfRequired(
                    store = opened,
                    factory = bootstrapFactory,
                )
                AndroidSqlitePlatformStateComposition(
                    applicationContext = appContext,
                    databaseFile = databaseFile,
                    store = opened,
                    bootstrapOutcome = outcome,
                ).also { composition = it }
            } catch (failure: Throwable) {
                runCatching { opened.close() }.onFailure(failure::addSuppressed)
                throw failure
            }
        }
    }

    /** Closes the shared store exactly once and permanently rejects later production acquisition. */
    override fun close() {
        synchronized(lock) {
            if (closed) return
            val owned = composition
            closed = true
            composition = null
            owned?.store?.close()
        }
    }

    /** Test-only lifecycle reset. Durable SQLite files are deliberately left untouched. */
    internal fun resetForTests() {
        synchronized(lock) {
            val owned = composition
            composition = null
            closed = true
            try {
                owned?.store?.close()
            } finally {
                closed = false
            }
        }
    }

    private fun requireNoBackupOwnership(appContext: Context, databaseFile: File) {
        val noBackupRoot = appContext.noBackupFilesDir.absoluteFile
        check(databaseFile.absoluteFile.parentFile == noBackupRoot) {
            "SQLite platform-state database escaped application no-backup storage"
        }
    }
}
