package app.netpilot.android

import android.app.ActivityManager
import android.content.Context
import android.os.Build
import android.os.PowerManager

internal data class AndroidRuntimeAppInfo(
    val packageName: String,
    val versionName: String = "",
    val versionCode: Long = 0L,
)

internal data class AndroidRuntimeDeviceInfo(
    val sdkInt: Int,
    val release: String,
    val manufacturer: String,
    val model: String,
    val brand: String,
    val abis: List<String>,
)

internal data class AndroidRuntimeProcessExit(
    val reason: String,
    val reasonCode: Int,
    val timestamp: Long,
    val importance: Int,
    val status: Int,
    val pssKb: Long,
    val rssKb: Long,
    val description: String,
)

internal data class AndroidDiagnosticsCollectionFailure(
    val label: String,
    val message: String,
)

internal data class AndroidRuntimeDiagnosticsSnapshot(
    val app: AndroidRuntimeAppInfo?,
    val device: AndroidRuntimeDeviceInfo?,
    val batteryOptimizationIgnored: Boolean?,
    val processExits: List<AndroidRuntimeProcessExit>?,
    val collectionFailures: List<AndroidDiagnosticsCollectionFailure>,
)

internal class AndroidRuntimeDiagnosticsCollector(
    private val appInfoProvider: () -> AndroidRuntimeAppInfo,
    private val deviceInfoProvider: () -> AndroidRuntimeDeviceInfo,
    private val batteryOptimizationIgnoredProvider: () -> Boolean,
    private val processExitsProvider: () -> List<AndroidRuntimeProcessExit>,
    private val onError: (String, Throwable) -> Unit = { _, _ -> },
) {
    /** Presence-aware production snapshot. A failed source is absent and carries an issue. */
    fun snapshot(): AndroidRuntimeDiagnosticsSnapshot {
        val failures = mutableListOf<AndroidDiagnosticsCollectionFailure>()
        return AndroidRuntimeDiagnosticsSnapshot(
            app = captureNullable("app_info", failures, appInfoProvider),
            device = captureNullable("device_info", failures, deviceInfoProvider),
            batteryOptimizationIgnored = captureNullable(
                "battery_optimization",
                failures,
                batteryOptimizationIgnoredProvider,
            ),
            processExits = captureNullable("process_exits", failures, processExitsProvider),
            collectionFailures = failures.toList(),
        )
    }

    private fun <T> captureNullable(
        label: String,
        failures: MutableList<AndroidDiagnosticsCollectionFailure>,
        provider: () -> T,
    ): T? = try {
        provider()
    } catch (error: Throwable) {
        onError(label, error)
        failures += AndroidDiagnosticsCollectionFailure(
            label = label,
            message = error.message ?: error.javaClass.simpleName,
        )
        null
    }

    companion object {
        const val DIAGNOSTIC_SCHEMA_VERSION = 11

        fun fromContext(
            context: Context,
            onError: (String, Throwable) -> Unit = { _, _ -> },
        ): AndroidRuntimeDiagnosticsCollector {
            val appContext = context.applicationContext
            return AndroidRuntimeDiagnosticsCollector(
                appInfoProvider = { appInfo(appContext) },
                deviceInfoProvider = { deviceInfo() },
                batteryOptimizationIgnoredProvider = { isIgnoringBatteryOptimizations(appContext) },
                processExitsProvider = { recentProcessExits(appContext) },
                onError = onError,
            )
        }

        private fun appInfo(context: Context): AndroidRuntimeAppInfo {
            val packageInfo = runCatching {
                context.packageManager.getPackageInfo(context.packageName, 0)
            }.getOrNull()
            val versionCode = if (packageInfo == null) {
                0L
            } else if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) {
                packageInfo.longVersionCode
            } else {
                @Suppress("DEPRECATION")
                packageInfo.versionCode.toLong()
            }
            return AndroidRuntimeAppInfo(
                packageName = context.packageName,
                versionName = packageInfo?.versionName.orEmpty(),
                versionCode = versionCode,
            )
        }

        private fun deviceInfo(): AndroidRuntimeDeviceInfo {
            return AndroidRuntimeDeviceInfo(
                sdkInt = Build.VERSION.SDK_INT,
                release = Build.VERSION.RELEASE.orEmpty(),
                manufacturer = Build.MANUFACTURER.orEmpty(),
                model = Build.MODEL.orEmpty(),
                brand = Build.BRAND.orEmpty(),
                abis = Build.SUPPORTED_ABIS.toList(),
            )
        }

        private fun isIgnoringBatteryOptimizations(context: Context): Boolean {
            val powerManager = context.getSystemService(Context.POWER_SERVICE) as? PowerManager
                ?: error("PowerManager is unavailable")
            return powerManager.isIgnoringBatteryOptimizations(context.packageName)
        }

        private fun recentProcessExits(context: Context): List<AndroidRuntimeProcessExit> {
            if (Build.VERSION.SDK_INT < Build.VERSION_CODES.R) {
                return emptyList()
            }
            return runCatching {
                val manager = context.getSystemService(Context.ACTIVITY_SERVICE) as? ActivityManager
                    ?: return emptyList()
                manager.getHistoricalProcessExitReasons(context.packageName, 0, 5).map { exit ->
                    AndroidRuntimeProcessExit(
                        reason = AndroidProcessExitReasonMapper.name(exit.reason),
                        reasonCode = exit.reason,
                        timestamp = exit.timestamp,
                        importance = exit.importance,
                        status = exit.status,
                        pssKb = exit.pss,
                        rssKb = exit.rss,
                        description = exit.description.orEmpty(),
                    )
                }
            }.getOrElse { emptyList() }
        }
    }
}
