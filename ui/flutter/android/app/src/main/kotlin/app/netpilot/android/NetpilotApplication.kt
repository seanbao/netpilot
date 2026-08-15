package app.netpilot.android

import android.app.Application
import androidx.work.Configuration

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
        AndroidEngineFamilyMigration.migrate(noBackupFilesDir)
        AndroidMihomoControllerSecrets.initialize(noBackupFilesDir)
    }

    override val workManagerConfiguration: Configuration by lazy(LazyThreadSafetyMode.SYNCHRONIZED) {
        netpilotWorkManagerConfiguration()
    }
}

internal const val WORK_MANAGER_JOB_ID_MIN = 0
internal const val WORK_MANAGER_JOB_ID_MAX = 9_999

/** Reserves a bounded range that cannot collide with NetPilot's direct JobScheduler watchdog IDs. */
internal fun netpilotWorkManagerConfiguration(): Configuration = Configuration.Builder()
    .setJobSchedulerJobIdRange(WORK_MANAGER_JOB_ID_MIN, WORK_MANAGER_JOB_ID_MAX)
    .build()
