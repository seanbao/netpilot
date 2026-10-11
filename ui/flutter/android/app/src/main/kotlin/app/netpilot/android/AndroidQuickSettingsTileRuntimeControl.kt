package app.netpilot.android

import android.Manifest
import android.app.NotificationManager
import android.content.Context
import android.content.pm.PackageManager
import android.net.VpnService
import android.os.Build
import io.nekohasekai.netpilot.Netpilot

/** The Quick Settings tile and widget share the same framework checks and durable command ports. */
internal class AndroidQuickSettingsTileRuntimeControl(private val context: Context) {
    private val composition by lazy { AndroidNetpilotPlatformStateProcessRuntime.acquire(context) }
    private val snapshots = AndroidQuickSettingsTileActionSnapshotSource {
        AndroidQuickSettingsTileActionSnapshot.from(composition.repository.snapshotAuthority())
    }
    private val activeProfile by lazy {
        AndroidQuickSettingsCoreActiveProfileSource(
            AndroidCoreControlV1RuntimeOperations(
                ensureCoreInitialized = { AndroidNetpilotCoreRuntime.ensureInitialized(context) },
                executeCoreControlV1 = Netpilot::executeCoreControlV1,
                // This client only reads OP105. The process Host graph owns artifact preparation.
                onCommittedRuntimeMutation = {},
            ),
        )
    }

    fun snapshot(): AndroidQuickSettingsTileActionSnapshot = snapshots.snapshot()

    fun activeProfileSummary() = activeProfile.activeProfileSummary()

    fun readiness(): AndroidQuickSettingsTileStartReadiness = when {
        VpnService.prepare(context) != null ->
            AndroidQuickSettingsTileStartReadiness.VpnPermissionRequired
        !context.getSystemService(NotificationManager::class.java).areNotificationsEnabled() ->
            AndroidQuickSettingsTileStartReadiness.NotificationPermissionRequired
        Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU &&
            context.checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) !=
            PackageManager.PERMISSION_GRANTED ->
            AndroidQuickSettingsTileStartReadiness.NotificationPermissionRequired
        else -> AndroidQuickSettingsTileStartReadiness.Ready
    }

    fun toggle(presented: AndroidQuickSettingsTileActionSnapshot): AndroidQuickSettingsTileToggleResult {
        val mutations = AndroidRepositoryControlV1PlatformHostMutationOperations(
            repository = composition.repository,
            outboxScheduler = composition.outboxScheduler,
        )
        val start = AndroidQuickSettingsTileStartCoordinator(
            snapshots = snapshots,
            activeProfile = { activeProfile.activeProfileID() },
            mutations = mutations,
        )
        val stop = AndroidVpnNotificationStopCoordinator(
            authority = AndroidVpnNotificationStopAuthoritySource {
                composition.repository.snapshotAuthority().notificationStopAuthority()
            },
            mutations = mutations,
        )
        return AndroidQuickSettingsTileToggleCoordinator(
            recoverAuthority = { composition.recoverDurableAuthorityNow() },
            snapshots = snapshots,
            readiness = AndroidQuickSettingsTileStartReadinessSource(::readiness),
            startAction = start::start,
            stopAction = AndroidQuickSettingsTileStopAction(stop::stopTarget),
        ).toggle(presented)
    }
}
