package app.netpilot.android

import android.content.Context
import android.content.Intent
import android.os.Bundle

/** Android adapter for the platform-neutral exact native Service Intent contract. */
internal object AndroidPlatformNativeServiceIntentCodec {
    fun create(
        context: Context,
        ticket: AndroidPlatformNativeServiceDispatchTicket,
    ): Intent {
        val shape = AndroidPlatformNativeServiceIntentContract.encode(ticket)
        requireExactServiceClass(context)
        return Intent(context, NetpilotVpnService::class.java)
            .setAction(requireNotNull(shape.action))
            .putExtra(
                AndroidPlatformNativeServiceIntentContract.EXTRA_EFFECT_ID,
                ticket.effectID,
            )
            .putExtra(
                AndroidPlatformNativeServiceIntentContract.EXTRA_CLAIM_DISPATCH_TOKEN,
                ticket.claimDispatchToken,
            )
    }

    fun createRecovery(
        context: Context,
        takeoverRequestGeneration: Long,
    ): Intent {
        val shape = AndroidPlatformNativeServiceIntentContract.encodeRecovery(
            takeoverRequestGeneration,
        )
        requireExactServiceClass(context)
        return Intent(context, NetpilotVpnService::class.java)
            .setAction(requireNotNull(shape.action))
            .putExtra(
                AndroidPlatformNativeServiceIntentContract
                    .EXTRA_RECOVERY_TAKEOVER_REQUEST_GENERATION,
                takeoverRequestGeneration,
            )
    }

    fun createNotificationStop(
        context: Context,
        target: AndroidVpnNotificationStopTarget,
    ): Intent {
        val shape = AndroidPlatformNativeServiceIntentContract.encodeNotificationStop(target)
        requireExactServiceClass(context)
        return Intent(context, NetpilotVpnService::class.java)
            .setAction(requireNotNull(shape.action))
            .putExtra(
                AndroidPlatformNativeServiceIntentContract.EXTRA_NOTIFICATION_STOP_TARGET,
                target.value,
            )
    }

    fun decodeStart(intent: Intent?): AndroidPlatformNativeServiceValidatedStartEnvelope {
        val value = intent ?: fail("native Service Intent is absent")
        val decodedShape = try {
            shape(value)
        } catch (_: Throwable) {
            fail("native Service Intent payload is malformed")
        }
        return AndroidPlatformNativeServiceIntentContract.decodeStart(decodedShape)
    }

    private fun shape(value: Intent): AndroidPlatformNativeServiceIntentShape {
        val component = value.component
        val bundle = value.extras
        val extras = bundle?.keySet().orEmpty().associateWith { key ->
            if (key in STRING_EXTRAS) {
                try {
                    bundle?.getString(key)
                } catch (_: Throwable) {
                    null
                }
            } else if (key in LONG_EXTRAS) {
                readExactLongExtra(bundle, key)
            } else {
                UnexpectedExtraValue
            }
        }
        return AndroidPlatformNativeServiceIntentShape(
            action = value.action,
            componentPackage = component?.packageName,
            componentClass = component?.className,
            extras = extras,
            targetPackage = value.`package`,
        )
    }

    private fun requireExactServiceClass(context: Context) {
        if (
            context.packageName != AndroidPlatformNativeServiceIntentContract.SERVICE_PACKAGE ||
            NetpilotVpnService::class.java.name !=
            AndroidPlatformNativeServiceIntentContract.SERVICE_CLASS
        ) {
            fail("native Service Intent contract component is stale")
        }
    }

    private fun fail(message: String): Nothing =
        throw AndroidPlatformNativeServiceDispatchException(message)

    @Suppress("DEPRECATION")
    private fun readExactLongExtra(bundle: Bundle?, key: String): Long? =
        try {
            bundle?.get(key) as? Long
        } catch (_: Throwable) {
            null
        }

    private data object UnexpectedExtraValue

    private val STRING_EXTRAS = setOf(
        AndroidPlatformNativeServiceIntentContract.EXTRA_EFFECT_ID,
        AndroidPlatformNativeServiceIntentContract.EXTRA_CLAIM_DISPATCH_TOKEN,
        AndroidPlatformNativeServiceIntentContract.EXTRA_NOTIFICATION_STOP_TARGET,
    )
    private val LONG_EXTRAS = setOf(
        AndroidPlatformNativeServiceIntentContract.EXTRA_RECOVERY_TAKEOVER_REQUEST_GENERATION,
    )
}

/** Injected launcher keeps Intent creation testable without wiring a production Context call. */
internal fun interface AndroidPlatformNativeServiceIntentLauncher {
    fun launch(intent: Intent)
}

internal class AndroidPlatformNativeServiceIntentDispatcher(
    private val context: Context,
    private val launcher: AndroidPlatformNativeServiceIntentLauncher,
) : AndroidPlatformNativeServiceDispatchPort {
    override fun dispatch(ticket: AndroidPlatformNativeServiceDispatchTicket) {
        launcher.launch(AndroidPlatformNativeServiceIntentCodec.create(context, ticket))
    }
}
