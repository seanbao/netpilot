package app.netpilot.android

import android.app.Application
import android.content.ComponentCallbacks2
import androidx.work.Configuration
import io.nekohasekai.mihomo.Mihomo
import java.util.concurrent.Executors

/**
 * Process root with an explicit, lazy WorkManager configuration.
 *
 * Removing WorkManager's eager ContentProvider initializer keeps unrelated cold starts off the
 * durable-recovery database path. Calls through WorkManager.getInstance(), including
 * SystemJobService after process death, discover this provider and initialize the same default
 * configuration exactly when durable recovery first needs it.
 */
class NetpilotApplication : Application(), Configuration.Provider {
    override fun onCreate() {
        super.onCreate()
        val startup = Executors.newSingleThreadExecutor { task -> Thread(task, "NetPilot-StoragePrepare") }
        startup.execute { AndroidNetpilotApplicationStorageRuntime.prepareForApplication(noBackupFilesDir) }
        startup.shutdown()
    }

    override fun onTrimMemory(level: Int) {
        super.onTrimMemory(level)
        AndroidInstalledAppsProvider.trimIconCaches()
        trimLoadedMihomo(level, NetpilotRuntime.initialized) { Mihomo.trimMemory() }
    }

    @Deprecated("Legacy memory pressure callback")
    override fun onLowMemory() {
        super.onLowMemory()
        AndroidInstalledAppsProvider.trimIconCaches()
    }

    override val workManagerConfiguration: Configuration by lazy(LazyThreadSafetyMode.SYNCHRONIZED) {
        netpilotWorkManagerConfiguration()
    }
}

internal fun androidMemoryBudgetMiB(totalBytes: Long): Int = when {
    totalBytes <= (4L shl 30) -> 48
    totalBytes <= (8L shl 30) -> 64
    else -> 96
}

@Suppress("DEPRECATION")
internal fun trimLoadedMihomo(level: Int, initialized: Boolean, trim: () -> Unit) {
    if (initialized && level >= ComponentCallbacks2.TRIM_MEMORY_RUNNING_LOW) runCatching(trim)
}

/** Migration and secret-store publication must finish before either durable authority opens. */
internal object AndroidNetpilotApplicationStorageRuntime {
    private val bootstrap = AndroidApplicationStorageBootstrap { root ->
        AndroidEngineFamilyMigration.migrate(root)
        AndroidMihomoControllerSecrets.initialize(root)
    }

    fun prepareForApplication(noBackupRoot: java.io.File): Boolean =
        bootstrap.prepareForApplication(noBackupRoot) { failure ->
            NetpilotLog.w(
                "NetpilotApplication",
                "App-private storage is unavailable; initialization remains pending",
                failure,
            )
        }

    fun ensureReady(noBackupRoot: java.io.File) = bootstrap.ensureReady(noBackupRoot)
}

internal const val WORK_MANAGER_JOB_ID_MIN = 0
internal const val WORK_MANAGER_JOB_ID_MAX = 9_999

/** Reserves a bounded range that cannot collide with NetPilot's direct JobScheduler watchdog IDs. */
internal fun netpilotWorkManagerConfiguration(): Configuration = Configuration.Builder()
    .setJobSchedulerJobIdRange(WORK_MANAGER_JOB_ID_MIN, WORK_MANAGER_JOB_ID_MAX)
    .build()
