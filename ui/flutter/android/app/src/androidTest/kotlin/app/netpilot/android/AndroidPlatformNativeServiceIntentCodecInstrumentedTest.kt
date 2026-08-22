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
class AndroidPlatformNativeServiceIntentCodecInstrumentedTest {
    @Test
    fun nullFrameworkRestartCreatesOnlyInternalStickyRecoveryEnvelope() {
        assertEquals(
            AndroidPlatformNativeServiceValidatedStartEnvelope.FrameworkStickyRecovery,
            androidVpnServiceFrameworkStartEnvelope(null),
        )
        assertThrows(AndroidPlatformNativeServiceDispatchException::class.java) {
            AndroidPlatformNativeServiceIntentCodec.decodeStart(null)
        }
    }

    @Test
    fun notificationStopIsExplicitAndRoundTripsOnlyOneOpaqueStringTarget() {
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val target = AndroidVpnNotificationStopTarget("nst1:${"a".repeat(64)}")

        val intent = AndroidPlatformNativeServiceIntentCodec.createNotificationStop(context, target)

        assertEquals(
            AndroidPlatformNativeServiceIntentContract.ACTION_NOTIFICATION_STOP,
            intent.action,
        )
        assertEquals(context.packageName, intent.component?.packageName)
        assertEquals(NetpilotVpnService::class.java.name, intent.component?.className)
        assertEquals(
            setOf(AndroidPlatformNativeServiceIntentContract.EXTRA_NOTIFICATION_STOP_TARGET),
            intent.extras?.keySet(),
        )
        assertEquals(
            target.value,
            intent.extras?.getString(
                AndroidPlatformNativeServiceIntentContract.EXTRA_NOTIFICATION_STOP_TARGET,
            ),
        )
        assertEquals(
            AndroidPlatformNativeServiceValidatedStartEnvelope.NotificationStop(target),
            AndroidPlatformNativeServiceIntentCodec.decodeStart(intent),
        )
    }

    @Test
    fun malformedNotificationStopAndroidIntentsFailClosed() {
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val target = AndroidVpnNotificationStopTarget("nst1:${"b".repeat(64)}")
        val valid = AndroidPlatformNativeServiceIntentCodec.createNotificationStop(context, target)
        val targetExtra = AndroidPlatformNativeServiceIntentContract.EXTRA_NOTIFICATION_STOP_TARGET
        val malformed = listOf(
            Intent(valid).setAction(null),
            Intent(valid).setAction(AndroidPlatformNativeServiceIntentContract.ACTION_RECOVER),
            Intent(valid).setComponent(null),
            Intent(valid).setComponent(ComponentName(context, String::class.java)),
            Intent(valid).apply { removeExtra(targetExtra) },
            Intent(valid).putExtra("unexpected", "payload"),
            Intent(valid).putExtra(targetExtra, 7L),
            Intent(valid).putExtra(targetExtra, StringBuilder(target.value) as CharSequence),
            Intent(valid).putExtra(targetExtra, "nst1:${"b".repeat(63)}"),
        )

        malformed.forEach { intent ->
            assertThrows(AndroidPlatformNativeServiceDispatchException::class.java) {
                AndroidPlatformNativeServiceIntentCodec.decodeStart(intent)
            }
        }
    }

    @Test
    fun recoveryWakeIsExplicitCorrelatedAndDecodesOnlyAsRecoveryEnvelope() {
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val intent = AndroidPlatformNativeServiceIntentCodec.createRecovery(context, 17)

        assertEquals(AndroidPlatformNativeServiceIntentContract.ACTION_RECOVER, intent.action)
        assertEquals(NetpilotVpnService::class.java.name, intent.component?.className)
        assertEquals(
            setOf(
                AndroidPlatformNativeServiceIntentContract
                    .EXTRA_RECOVERY_TAKEOVER_REQUEST_GENERATION,
            ),
            intent.extras?.keySet(),
        )
        assertEquals(
            17L,
            intent.extras?.getLong(
                AndroidPlatformNativeServiceIntentContract
                    .EXTRA_RECOVERY_TAKEOVER_REQUEST_GENERATION,
            ),
        )
        assertEquals(
            AndroidPlatformNativeServiceValidatedStartEnvelope.DurableRecovery(17),
            AndroidPlatformNativeServiceIntentCodec.decodeStart(intent),
        )
    }

    @Test
    fun explicitVpnServiceIntentRoundTripsOnlyOpaqueTicketFields() {
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val ticket = AndroidPlatformNativeServiceDispatchTicket(
            "e1:${"1".repeat(32)}",
            "sha256:${"2".repeat(64)}",
        )

        val intent = AndroidPlatformNativeServiceIntentCodec.create(context, ticket)

        assertEquals(AndroidPlatformNativeServiceIntentContract.ACTION_DISPATCH, intent.action)
        assertEquals(context.packageName, intent.component?.packageName)
        assertEquals(NetpilotVpnService::class.java.name, intent.component?.className)
        assertEquals(
            setOf(
                AndroidPlatformNativeServiceIntentContract.EXTRA_EFFECT_ID,
                AndroidPlatformNativeServiceIntentContract.EXTRA_CLAIM_DISPATCH_TOKEN,
            ),
            intent.extras?.keySet(),
        )
        assertEquals(
            AndroidPlatformNativeServiceValidatedStartEnvelope.DurableDispatch(ticket),
            AndroidPlatformNativeServiceIntentCodec.decodeStart(intent),
        )
    }

    @Test
    fun malformedAndroidIntentsFailClosed() {
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val ticket = AndroidPlatformNativeServiceDispatchTicket(
            "e1:${"3".repeat(32)}",
            "sha256:${"4".repeat(64)}",
        )
        val valid = AndroidPlatformNativeServiceIntentCodec.create(context, ticket)
        val validRecovery = AndroidPlatformNativeServiceIntentCodec.createRecovery(context, 19)
        val recoveryGeneration = AndroidPlatformNativeServiceIntentContract
            .EXTRA_RECOVERY_TAKEOVER_REQUEST_GENERATION
        val malformed = listOf(
            Intent(valid).setAction("app.netpilot.android.action.WRONG"),
            Intent(valid).setComponent(null),
            Intent(valid).setComponent(ComponentName(context, String::class.java)),
            Intent(valid).apply {
                removeExtra(AndroidPlatformNativeServiceIntentContract.EXTRA_EFFECT_ID)
            },
            Intent(valid).putExtra("unexpected", "payload"),
            Intent(valid).putExtra(
                AndroidPlatformNativeServiceIntentContract.EXTRA_EFFECT_ID,
                7L,
            ),
            Intent(validRecovery).apply { removeExtra(recoveryGeneration) },
            Intent(validRecovery).putExtra(recoveryGeneration, "19"),
            Intent(validRecovery).putExtra(recoveryGeneration, 19),
            Intent(validRecovery).putExtra(recoveryGeneration, 0L),
            Intent(validRecovery).putExtra(recoveryGeneration, -1L),
            Intent(validRecovery).putExtra("unexpected", "payload"),
        )

        malformed.forEach { intent ->
            assertThrows(AndroidPlatformNativeServiceDispatchException::class.java) {
                AndroidPlatformNativeServiceIntentCodec.decodeStart(intent)
            }
        }
        assertThrows(AndroidPlatformNativeServiceDispatchException::class.java) {
            AndroidPlatformNativeServiceIntentCodec.decodeStart(null)
        }
    }
}
