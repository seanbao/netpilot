package app.netpilot.android

/** Platform-neutral projection of the small Intent surface, directly JVM-testable. */
internal data class AndroidPlatformNativeServiceIntentShape(
    val action: String?,
    val componentPackage: String?,
    val componentClass: String?,
    val extras: Map<String, Any?>,
    val targetPackage: String? = null,
)

/** A fully validated Service start. Raw Intent data must never cross this boundary. */
internal sealed interface AndroidPlatformNativeServiceValidatedStartEnvelope {
    data class DurableDispatch(
        val ticket: AndroidPlatformNativeServiceDispatchTicket,
    ) : AndroidPlatformNativeServiceValidatedStartEnvelope

    data class DurableRecovery(
        /** Correlates one Worker request; it grants no effect or claim execution authority. */
        val takeoverRequestGeneration: Long?,
        val alwaysOnStartSource: AndroidFrameworkAlwaysOnStartSource? = null,
    ) : AndroidPlatformNativeServiceValidatedStartEnvelope {
        init {
            require(takeoverRequestGeneration == null || alwaysOnStartSource == null)
        }
    }

    /**
     * Framework-owned START_STICKY restart.
     *
     * This envelope is created only from a null onStartCommand Intent inside the Service. It has no
     * wire encoding and grants no effect, claim, or takeover-request authority.
     */
    data object FrameworkStickyRecovery : AndroidPlatformNativeServiceValidatedStartEnvelope

    /** Notification locator only; SQLite Authority must still admit the actual Stop mutation. */
    data class NotificationStop(
        val target: AndroidVpnNotificationStopTarget,
    ) : AndroidPlatformNativeServiceValidatedStartEnvelope
}

/** Exact Intent wire contract; no compatibility aliases or optional payload fields exist. */
internal object AndroidPlatformNativeServiceIntentContract {
    const val ACTION_DISPATCH = "app.netpilot.android.action.DISPATCH_DURABLE_NATIVE_EFFECT"
    const val ACTION_RECOVER = "app.netpilot.android.action.RECOVER_DURABLE_NATIVE_AUTHORITY"
    const val ACTION_NOTIFICATION_STOP =
        "app.netpilot.android.action.STOP_DURABLE_TUNNEL_FROM_NOTIFICATION"
    const val SYSTEM_VPN_SERVICE_ACTION = "android.net.VpnService"
    const val ACTION_POST_UNLOCK_RECOVERY = "app.netpilot.android.action.RECOVER_ALWAYS_ON_AFTER_BOOT"
    const val EXTRA_EFFECT_ID = "app.netpilot.android.extra.NATIVE_EFFECT_ID"
    const val EXTRA_CLAIM_DISPATCH_TOKEN =
        "app.netpilot.android.extra.NATIVE_CLAIM_DISPATCH_TOKEN"
    const val EXTRA_RECOVERY_TAKEOVER_REQUEST_GENERATION =
        "app.netpilot.android.extra.RECOVERY_TAKEOVER_REQUEST_GENERATION"
    const val EXTRA_NOTIFICATION_STOP_TARGET =
        "app.netpilot.android.extra.NOTIFICATION_STOP_TARGET"
    const val SERVICE_PACKAGE = "app.netpilot.android"
    const val SERVICE_CLASS = "app.netpilot.android.NetpilotVpnService"

    fun encode(
        ticket: AndroidPlatformNativeServiceDispatchTicket,
    ): AndroidPlatformNativeServiceIntentShape = AndroidPlatformNativeServiceIntentShape(
        action = ACTION_DISPATCH,
        componentPackage = SERVICE_PACKAGE,
        componentClass = SERVICE_CLASS,
        extras = linkedMapOf(
            EXTRA_EFFECT_ID to ticket.effectID,
            EXTRA_CLAIM_DISPATCH_TOKEN to ticket.claimDispatchToken,
        ),
    )

    /** Wake-only application entry; its request correlation grants no execution authority. */
    fun encodeRecovery(
        takeoverRequestGeneration: Long,
    ): AndroidPlatformNativeServiceIntentShape {
        require(takeoverRequestGeneration > 0) {
            "recovery takeover request generation must be positive"
        }
        return AndroidPlatformNativeServiceIntentShape(
            action = ACTION_RECOVER,
            componentPackage = SERVICE_PACKAGE,
            componentClass = SERVICE_CLASS,
            extras = mapOf(
                EXTRA_RECOVERY_TAKEOVER_REQUEST_GENERATION to takeoverRequestGeneration,
            ),
        )
    }

    fun encodeNotificationStop(
        target: AndroidVpnNotificationStopTarget,
    ): AndroidPlatformNativeServiceIntentShape = AndroidPlatformNativeServiceIntentShape(
        action = ACTION_NOTIFICATION_STOP,
        componentPackage = SERVICE_PACKAGE,
        componentClass = SERVICE_CLASS,
        extras = mapOf(EXTRA_NOTIFICATION_STOP_TARGET to target.value),
    )

    fun decode(
        shape: AndroidPlatformNativeServiceIntentShape,
    ): AndroidPlatformNativeServiceDispatchTicket {
        if (
            shape.action != ACTION_DISPATCH ||
            shape.componentPackage != SERVICE_PACKAGE ||
            shape.componentClass != SERVICE_CLASS
        ) {
            fail("native Service Intent action or explicit component is invalid")
        }
        if (shape.extras.keys != REQUIRED_EXTRAS) {
            fail("native Service Intent must contain exactly two dispatch fields")
        }
        val effectID = shape.extras[EXTRA_EFFECT_ID] as? String
            ?: fail("native Service Intent effect ID is absent or not a String")
        val token = shape.extras[EXTRA_CLAIM_DISPATCH_TOKEN] as? String
            ?: fail("native Service Intent dispatch token is absent or not a String")
        return AndroidPlatformNativeServiceDispatchTicket(effectID, token)
    }

    /**
     * Performs the complete action, component, field-set, and field-type validation exactly once.
     * Only the returned sealed envelope may enter foreground acknowledgement or Service admission.
     */
    fun decodeStart(
        shape: AndroidPlatformNativeServiceIntentShape,
    ): AndroidPlatformNativeServiceValidatedStartEnvelope = when (shape.action) {
        ACTION_DISPATCH -> AndroidPlatformNativeServiceValidatedStartEnvelope.DurableDispatch(
            decode(shape),
        )
        ACTION_RECOVER -> {
            requireRecoveryWake(shape)
            AndroidPlatformNativeServiceValidatedStartEnvelope.DurableRecovery(
                takeoverRequestGeneration = shape.extras[
                    EXTRA_RECOVERY_TAKEOVER_REQUEST_GENERATION
                ] as Long,
            )
        }
        SYSTEM_VPN_SERVICE_ACTION -> {
            requireRecoveryWake(shape)
            AndroidPlatformNativeServiceValidatedStartEnvelope.DurableRecovery(
                takeoverRequestGeneration = null,
                alwaysOnStartSource = AndroidFrameworkAlwaysOnStartSource.SystemVpnService,
            )
        }
        ACTION_POST_UNLOCK_RECOVERY -> {
            if (shape.componentPackage != SERVICE_PACKAGE || shape.componentClass != SERVICE_CLASS ||
                (shape.targetPackage != null && shape.targetPackage != SERVICE_PACKAGE) ||
                shape.extras.isNotEmpty()
            ) {
                fail("post-unlock recovery wake has an invalid explicit component or payload")
            }
            AndroidPlatformNativeServiceValidatedStartEnvelope.DurableRecovery(
                takeoverRequestGeneration = null,
                alwaysOnStartSource = AndroidFrameworkAlwaysOnStartSource.PostUnlockFallback,
            )
        }
        ACTION_NOTIFICATION_STOP -> AndroidPlatformNativeServiceValidatedStartEnvelope
            .NotificationStop(requireNotificationStop(shape))
        else -> fail("native Service start action is invalid")
    }

    /** Accepts only one explicit Service start carrying one canonical opaque Stop locator. */
    private fun requireNotificationStop(
        shape: AndroidPlatformNativeServiceIntentShape,
    ): AndroidVpnNotificationStopTarget {
        if (
            shape.componentPackage != SERVICE_PACKAGE ||
            shape.componentClass != SERVICE_CLASS
        ) {
            fail("notification Stop Service Intent has an invalid explicit component")
        }
        if (shape.extras.keys != setOf(EXTRA_NOTIFICATION_STOP_TARGET)) {
            fail("notification Stop Service Intent must contain exactly one target field")
        }
        val rawTarget = shape.extras[EXTRA_NOTIFICATION_STOP_TARGET] as? String
            ?: fail("notification Stop Service Intent target is absent or not a String")
        return try {
            AndroidVpnNotificationStopTarget(rawTarget)
        } catch (_: IllegalArgumentException) {
            fail("notification Stop Service Intent target is invalid")
        }
    }

    /**
     * Accepts only NetPilot's explicit wake or Android's system VPN lifecycle entry.
     *
     * Neither shape may transport a durable ticket. The application wake carries exactly one
     * positive request-correlation generation. The system entry carries no extras and may omit its
     * explicit component when addressed to NetPilot's package by Android, but it may never name
     * another package or component.
     */
    fun requireRecoveryWake(shape: AndroidPlatformNativeServiceIntentShape) {
        when (shape.action) {
            ACTION_RECOVER -> {
                if (
                    shape.componentPackage != SERVICE_PACKAGE ||
                    shape.componentClass != SERVICE_CLASS
                ) {
                    fail("application recovery wake has an invalid explicit component")
                }
                if (shape.extras.keys != setOf(EXTRA_RECOVERY_TAKEOVER_REQUEST_GENERATION)) {
                    fail("application recovery wake must contain exactly one correlation field")
                }
                val requestGeneration = shape.extras[
                    EXTRA_RECOVERY_TAKEOVER_REQUEST_GENERATION
                ] as? Long ?: fail(
                    "application recovery wake request generation is absent or not a Long",
                )
                if (requestGeneration <= 0) {
                    fail("application recovery wake request generation must be positive")
                }
            }
            SYSTEM_VPN_SERVICE_ACTION -> {
                if (shape.extras.isNotEmpty()) {
                    fail("system VPN recovery wake must not contain extras")
                }
                val componentMatches = shape.componentPackage == SERVICE_PACKAGE &&
                    shape.componentClass == SERVICE_CLASS
                val packageMatches = shape.componentPackage == null && shape.componentClass == null &&
                    shape.targetPackage == SERVICE_PACKAGE
                if ((!componentMatches && !packageMatches) ||
                    (shape.targetPackage != null && shape.targetPackage != SERVICE_PACKAGE)
                ) {
                    fail("system VPN recovery wake does not address this service")
                }
            }
            else -> fail("native Service recovery wake action is invalid")
        }
    }

    private fun fail(message: String): Nothing =
        throw AndroidPlatformNativeServiceDispatchException(message)

    private val REQUIRED_EXTRAS = setOf(
        EXTRA_EFFECT_ID,
        EXTRA_CLAIM_DISPATCH_TOKEN,
    )
}
