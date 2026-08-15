package app.netpilot.android

import android.content.Context
import io.nekohasekai.mihomo.Mihomo
import java.io.File

object NetpilotRuntime {
    fun setup(context: Context) {
        synchronized(this) {
            val appContext = context.applicationContext
            val baseDir = File(appContext.filesDir, "mihomo")
            val workingDir = File(baseDir, "working")
            val tempDir = File(appContext.cacheDir, "mihomo")
            workingDir.mkdirs()
            tempDir.mkdirs()
            AndroidMihomoGeodataBootstrap.prepare(appContext, workingDir)
            Mihomo.init(
                workingDir.absolutePath,
                tempDir.absolutePath,
                AndroidMihomoPlatformBridge,
            )
        }
    }
}
