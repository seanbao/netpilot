package app.netpilot.android

import android.app.ActivityManager
import android.content.Context
import io.nekohasekai.mihomo.Mihomo
import java.io.File

object NetpilotRuntime {
    @Volatile
    internal var initialized = false
        private set

    internal fun clearConnectionOwnersIfLoaded() {
        if (initialized) Mihomo.clearConnectionOwnerCache()
    }

    fun setup(context: Context) {
        synchronized(this) {
            val appContext = context.applicationContext
            val baseDir = File(appContext.filesDir, "mihomo")
            val workingDir = File(baseDir, "working")
            val tempDir = File(appContext.cacheDir, "mihomo")
            workingDir.mkdirs()
            tempDir.mkdirs()
            AndroidMihomoGeodataBootstrap.prepare(appContext, workingDir)
            AndroidInstalledAppsProvider.production(appContext).ownerPackages.clear()
            Mihomo.init(
                workingDir.absolutePath,
                tempDir.absolutePath,
                AndroidMihomoPlatformBridge,
            )
            initialized = true
            runCatching {
                val memory = ActivityManager.MemoryInfo()
                appContext.getSystemService(ActivityManager::class.java).getMemoryInfo(memory)
                Mihomo.configureMemoryBudget(androidMemoryBudgetMiB(memory.totalMem))
            }
        }
    }
}
