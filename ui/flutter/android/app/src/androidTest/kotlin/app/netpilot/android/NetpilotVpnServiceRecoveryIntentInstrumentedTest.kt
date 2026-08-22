package app.netpilot.android

import android.content.ComponentName
import android.content.Intent
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Test
import org.junit.runner.RunWith

@RunWith(AndroidJUnit4::class)
class NetpilotVpnServiceRecoveryIntentInstrumentedTest {
    @Test
    fun applicationAndSystemRecoveryEntriesValidateWithoutDispatchAuthority() {
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val applicationWake = AndroidPlatformNativeServiceIntentCodec.createRecovery(context, 23)
        val implicitSystemWake = Intent(
            AndroidPlatformNativeServiceIntentContract.SYSTEM_VPN_SERVICE_ACTION,
        ).setPackage(context.packageName)
        val explicitSystemWake = Intent(implicitSystemWake).setComponent(
            ComponentName(context, NetpilotVpnService::class.java),
        )

        listOf(
            applicationWake to AndroidPlatformNativeServiceValidatedStartEnvelope.DurableRecovery(23),
            implicitSystemWake to AndroidPlatformNativeServiceValidatedStartEnvelope.DurableRecovery(
                null,
                AndroidFrameworkAlwaysOnStartSource.SystemVpnService,
            ),
            explicitSystemWake to AndroidPlatformNativeServiceValidatedStartEnvelope.DurableRecovery(
                null,
                AndroidFrameworkAlwaysOnStartSource.SystemVpnService,
            ),
        ).forEach { (intent, expected) ->
            assertEquals(expected, AndroidPlatformNativeServiceIntentCodec.decodeStart(intent))
        }
    }

    @Test
    fun recoveryActionsWithExtrasOrAnotherComponentFailBeforeServiceAdmission() {
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val applicationWake = AndroidPlatformNativeServiceIntentCodec.createRecovery(context, 29)
        val recoveryGeneration = AndroidPlatformNativeServiceIntentContract
            .EXTRA_RECOVERY_TAKEOVER_REQUEST_GENERATION
        val malformed = listOf(
            Intent(applicationWake).putExtra("forged", "ticket"),
            Intent(applicationWake).apply { removeExtra(recoveryGeneration) },
            Intent(applicationWake).putExtra(recoveryGeneration, "29"),
            Intent(applicationWake).putExtra(recoveryGeneration, 0L),
            Intent(applicationWake).setComponent(ComponentName(context, String::class.java)),
            Intent(AndroidPlatformNativeServiceIntentContract.SYSTEM_VPN_SERVICE_ACTION),
            Intent(AndroidPlatformNativeServiceIntentContract.SYSTEM_VPN_SERVICE_ACTION)
                .setPackage("another.package"),
            Intent(AndroidPlatformNativeServiceIntentContract.SYSTEM_VPN_SERVICE_ACTION)
                .putExtra(
                    AndroidPlatformNativeServiceIntentContract.EXTRA_EFFECT_ID,
                    "e1:${"1".repeat(32)}",
                ),
            Intent(AndroidPlatformNativeServiceIntentContract.SYSTEM_VPN_SERVICE_ACTION)
                .setComponent(ComponentName(context, String::class.java)),
        )

        malformed.forEach { intent ->
            assertThrows(AndroidPlatformNativeServiceDispatchException::class.java) {
                AndroidPlatformNativeServiceIntentCodec.decodeStart(intent)
            }
        }
    }
}
