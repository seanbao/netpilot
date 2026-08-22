package app.netpilot.android

import android.content.Context
import io.nekohasekai.netpilot.Netpilot
import java.io.File

/**
 * Owns one retryable Go Core initialization for the lifetime of an app process.
 *
 * Activity recreation and durable system recovery must converge on the same owner. A new Android
 * process naturally creates a new owner and reloads persisted Core state before any background
 * runtime monitor starts.
 */
internal class AndroidProcessCoreRuntime<ContextRef>(
    private val prepareStorage: (ContextRef) -> Unit = {},
    private val createInitializer: (ContextRef) -> AndroidCoreInitialization,
) {
    private val lock = Any()

    @Volatile
    private var initializer: AndroidCoreInitialization? = null

    @Volatile
    private var initialized = false

    fun ensureInitialized(context: ContextRef) {
        if (initialized) {
            return
        }
        synchronized(lock) {
            if (initialized) {
                return
            }
            prepareStorage(context)
            val current = initializer ?: createInitializer(context).also { initializer = it }
            current.ensureInitialized()
            initialized = true
        }
    }
}

internal object AndroidNetpilotCoreRuntime {
    private val processRuntime = AndroidProcessCoreRuntime<Context>(
        prepareStorage = { context ->
            AndroidNetpilotApplicationStorageRuntime.ensureReady(context.noBackupFilesDir)
        },
    ) { context ->
        val appContext = context.applicationContext
        AndroidCoreInitializer(
            dataDirProvider = { File(appContext.noBackupFilesDir, "netpilot").absolutePath },
            setupRuntime = { NetpilotRuntime.setup(appContext) },
            lifecycle = AndroidBinaryCoreLifecycleClient(
                executeCoreControlV1 = Netpilot::executeCoreControlV1,
            ),
        )
    }

    fun ensureInitialized(context: Context) =
        processRuntime.ensureInitialized(context.applicationContext)
}
