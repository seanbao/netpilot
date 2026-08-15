package app.netpilot.android

import android.content.Intent

/**
 * Converts Android's Service callback into the admitted start boundary.
 *
 * A null Intent is owned exclusively by START_STICKY restart semantics. It carries no wire payload
 * and therefore grants only an Authority recovery scan. Every non-null Intent still crosses the
 * exact codec without compatibility aliases.
 */
internal fun androidVpnServiceFrameworkStartEnvelope(
    intent: Intent?,
): AndroidPlatformNativeServiceValidatedStartEnvelope {
    if (intent == null) {
        return AndroidPlatformNativeServiceValidatedStartEnvelope.FrameworkStickyRecovery
    }
    return AndroidPlatformNativeServiceIntentCodec.decodeStart(intent)
}
