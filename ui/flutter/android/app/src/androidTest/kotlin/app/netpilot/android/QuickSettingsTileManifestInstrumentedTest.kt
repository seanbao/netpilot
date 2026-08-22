package app.netpilot.android

import android.Manifest
import android.content.ComponentName
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Build
import android.service.quicksettings.TileService
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith

@RunWith(AndroidJUnit4::class)
class QuickSettingsTileManifestInstrumentedTest {
    @Test
    fun tileLongPressResolvesToTheApp() {
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val intent = Intent(TileService.ACTION_QS_TILE_PREFERENCES)
            .setPackage(context.packageName)
        val resolved = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            context.packageManager.resolveActivity(
                intent,
                PackageManager.ResolveInfoFlags.of(PackageManager.MATCH_DEFAULT_ONLY.toLong()),
            )
        } else {
            @Suppress("DEPRECATION")
            context.packageManager.resolveActivity(intent, PackageManager.MATCH_DEFAULT_ONLY)
        }
        assertEquals(context.packageName, resolved?.activityInfo?.packageName)
        assertEquals(MainActivity::class.java.name, resolved?.activityInfo?.name)
        assertTrue(resolved?.activityInfo?.exported == true)
    }

    @Test
    fun tileIsAnExportedSystemBoundVisibleToggle() {
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val component = ComponentName(context, NetpilotQuickSettingsTileService::class.java)
        val service = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            context.packageManager.getServiceInfo(
                component,
                PackageManager.ComponentInfoFlags.of(PackageManager.GET_META_DATA.toLong()),
            )
        } else {
            @Suppress("DEPRECATION")
            context.packageManager.getServiceInfo(component, PackageManager.GET_META_DATA)
        }

        assertTrue(service.exported)
        assertEquals(Manifest.permission.BIND_QUICK_SETTINGS_TILE, service.permission)
        assertTrue(service.icon != 0)
        assertFalse(service.metaData.getBoolean(TileService.META_DATA_ACTIVE_TILE))
        assertTrue(
            service.metaData.getBoolean("android.service.quicksettings.TOGGLEABLE_TILE"),
        )

        val resolved = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            context.packageManager.queryIntentServices(
                Intent(TileService.ACTION_QS_TILE).setPackage(context.packageName),
                PackageManager.ResolveInfoFlags.of(0),
            )
        } else {
            @Suppress("DEPRECATION")
            context.packageManager.queryIntentServices(
                Intent(TileService.ACTION_QS_TILE).setPackage(context.packageName),
                0,
            )
        }
        assertTrue(
            resolved.any { candidate ->
                candidate.serviceInfo.packageName == component.packageName &&
                    candidate.serviceInfo.name == component.className
            },
        )
    }
}
