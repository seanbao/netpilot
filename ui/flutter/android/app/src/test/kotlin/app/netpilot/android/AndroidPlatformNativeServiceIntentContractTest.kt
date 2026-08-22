package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Test

class AndroidPlatformNativeServiceIntentContractTest {
    @Test
    fun `notification Stop round trips one opaque target to the explicit VpnService`() {
        val target = stopTarget()
        val encoded = AndroidPlatformNativeServiceIntentContract.encodeNotificationStop(target)

        assertEquals(
            AndroidPlatformNativeServiceIntentContract.ACTION_NOTIFICATION_STOP,
            encoded.action,
        )
        assertEquals(
            AndroidPlatformNativeServiceIntentContract.SERVICE_PACKAGE,
            encoded.componentPackage,
        )
        assertEquals(
            AndroidPlatformNativeServiceIntentContract.SERVICE_CLASS,
            encoded.componentClass,
        )
        assertEquals(
            mapOf(
                AndroidPlatformNativeServiceIntentContract.EXTRA_NOTIFICATION_STOP_TARGET to
                    target.value,
            ),
            encoded.extras,
        )
        assertEquals(
            AndroidPlatformNativeServiceValidatedStartEnvelope.NotificationStop(target),
            AndroidPlatformNativeServiceIntentContract.decodeStart(encoded),
        )
    }

    @Test
    fun `notification Stop rejects malformed component field set type and target`() {
        val valid = AndroidPlatformNativeServiceIntentContract.encodeNotificationStop(stopTarget())
        val targetExtra = AndroidPlatformNativeServiceIntentContract.EXTRA_NOTIFICATION_STOP_TARGET
        val malformed = listOf(
            valid.copy(action = null),
            valid.copy(action = AndroidPlatformNativeServiceIntentContract.ACTION_DISPATCH),
            valid.copy(componentPackage = null),
            valid.copy(componentPackage = "attacker.package"),
            valid.copy(componentClass = null),
            valid.copy(componentClass = "app.netpilot.android.AnotherService"),
            valid.copy(extras = emptyMap()),
            valid.copy(extras = valid.extras + ("unexpected" to "payload")),
            valid.copy(extras = mapOf(targetExtra to 7L)),
            valid.copy(extras = mapOf(targetExtra to StringBuilder(stopTarget().value))),
            valid.copy(extras = mapOf(targetExtra to null)),
            valid.copy(extras = mapOf(targetExtra to "nst1:${"a".repeat(63)}")),
            valid.copy(extras = mapOf(targetExtra to "nst1:${"A".repeat(64)}")),
        )

        malformed.forEach { shape ->
            assertThrows(AndroidPlatformNativeServiceDispatchException::class.java) {
                AndroidPlatformNativeServiceIntentContract.decodeStart(shape)
            }
        }
    }

    @Test
    fun `application and system recovery wakes carry no execution authority`() {
        val application = AndroidPlatformNativeServiceIntentContract.encodeRecovery(7)
        val system = AndroidPlatformNativeServiceIntentShape(
            action = AndroidPlatformNativeServiceIntentContract.SYSTEM_VPN_SERVICE_ACTION,
            componentPackage = null,
            componentClass = null,
            extras = emptyMap(),
            targetPackage = AndroidPlatformNativeServiceIntentContract.SERVICE_PACKAGE,
        )
        assertEquals(
            AndroidPlatformNativeServiceValidatedStartEnvelope.DurableRecovery(7),
            AndroidPlatformNativeServiceIntentContract.decodeStart(application),
        )
        assertEquals(
            AndroidPlatformNativeServiceValidatedStartEnvelope.DurableRecovery(
                null,
                AndroidFrameworkAlwaysOnStartSource.SystemVpnService,
            ),
            AndroidPlatformNativeServiceIntentContract.decodeStart(system),
        )
        assertEquals(
            setOf(
                AndroidPlatformNativeServiceIntentContract
                    .EXTRA_RECOVERY_TAKEOVER_REQUEST_GENERATION,
            ),
            application.extras.keys,
        )

        listOf(
            application.copy(extras = emptyMap()),
            application.copy(
                extras = mapOf(
                    AndroidPlatformNativeServiceIntentContract
                        .EXTRA_RECOVERY_TAKEOVER_REQUEST_GENERATION to "7",
                ),
            ),
            application.copy(
                extras = mapOf(
                    AndroidPlatformNativeServiceIntentContract
                        .EXTRA_RECOVERY_TAKEOVER_REQUEST_GENERATION to 7,
                ),
            ),
            application.copy(
                extras = mapOf(
                    AndroidPlatformNativeServiceIntentContract
                        .EXTRA_RECOVERY_TAKEOVER_REQUEST_GENERATION to 0L,
                ),
            ),
            application.copy(
                extras = mapOf(
                    AndroidPlatformNativeServiceIntentContract
                        .EXTRA_RECOVERY_TAKEOVER_REQUEST_GENERATION to -1L,
                ),
            ),
            application.copy(extras = application.extras + ("ticket" to "forged")),
            application.copy(componentClass = "app.netpilot.android.AnotherService"),
            application.copy(action = null),
            system.copy(extras = application.extras),
            system.copy(targetPackage = null),
            system.copy(targetPackage = "other.package"),
            system.copy(
                componentPackage = AndroidPlatformNativeServiceIntentContract.SERVICE_PACKAGE,
            ),
            system.copy(
                componentClass = AndroidPlatformNativeServiceIntentContract.SERVICE_CLASS,
            ),
        ).forEach { invalid ->
            assertThrows(AndroidPlatformNativeServiceDispatchException::class.java) {
                AndroidPlatformNativeServiceIntentContract.decodeStart(invalid)
            }
        }
        listOf(0L, -1L).forEach { invalidGeneration ->
            assertThrows(IllegalArgumentException::class.java) {
                AndroidPlatformNativeServiceIntentContract.encodeRecovery(invalidGeneration)
            }
        }
    }

    @Test
    fun `post unlock fallback uses only its private explicit empty wake envelope`() {
        val fallback = AndroidPlatformNativeServiceIntentShape(
            action = AndroidPlatformNativeServiceIntentContract.ACTION_POST_UNLOCK_RECOVERY,
            componentPackage = AndroidPlatformNativeServiceIntentContract.SERVICE_PACKAGE,
            componentClass = AndroidPlatformNativeServiceIntentContract.SERVICE_CLASS,
            extras = emptyMap(),
        )
        assertEquals(
            AndroidPlatformNativeServiceValidatedStartEnvelope.DurableRecovery(
                null,
                AndroidFrameworkAlwaysOnStartSource.PostUnlockFallback,
            ),
            AndroidPlatformNativeServiceIntentContract.decodeStart(fallback),
        )
        listOf(
            fallback.copy(componentPackage = null, componentClass = null),
            fallback.copy(componentPackage = "other.package"),
            fallback.copy(extras = AndroidPlatformNativeServiceIntentContract.encodeRecovery(1).extras),
        ).forEach { invalid ->
            assertThrows(AndroidPlatformNativeServiceDispatchException::class.java) {
                AndroidPlatformNativeServiceIntentContract.decodeStart(invalid)
            }
        }
    }

    @Test
    fun `Intent contract round trips exactly two small fields to explicit VpnService`() {
        val ticket = ticket()
        val encoded = AndroidPlatformNativeServiceIntentContract.encode(ticket)

        assertEquals(AndroidPlatformNativeServiceIntentContract.ACTION_DISPATCH, encoded.action)
        assertEquals(AndroidPlatformNativeServiceIntentContract.SERVICE_PACKAGE, encoded.componentPackage)
        assertEquals(AndroidPlatformNativeServiceIntentContract.SERVICE_CLASS, encoded.componentClass)
        assertEquals(
            setOf(
                AndroidPlatformNativeServiceIntentContract.EXTRA_EFFECT_ID,
                AndroidPlatformNativeServiceIntentContract.EXTRA_CLAIM_DISPATCH_TOKEN,
            ),
            encoded.extras.keys,
        )
        assertEquals(
            AndroidPlatformNativeServiceValidatedStartEnvelope.DurableDispatch(ticket),
            AndroidPlatformNativeServiceIntentContract.decodeStart(encoded),
        )
    }

    @Test
    fun `Intent contract rejects implicit wrong action missing extra additional extra and wrong type`() {
        val valid = AndroidPlatformNativeServiceIntentContract.encode(ticket())
        val malformed = listOf(
            valid.copy(action = null),
            valid.copy(action = "app.netpilot.android.action.OTHER"),
            valid.copy(componentPackage = null),
            valid.copy(componentPackage = "attacker.package"),
            valid.copy(componentClass = "app.netpilot.android.OtherService"),
            valid.copy(extras = valid.extras - AndroidPlatformNativeServiceIntentContract.EXTRA_EFFECT_ID),
            valid.copy(extras = valid.extras + ("unexpected" to "payload")),
            valid.copy(
                extras = valid.extras +
                    (AndroidPlatformNativeServiceIntentContract.EXTRA_EFFECT_ID to 7L),
            ),
            valid.copy(
                extras = valid.extras +
                    (AndroidPlatformNativeServiceIntentContract.EXTRA_CLAIM_DISPATCH_TOKEN to null),
            ),
        )

        malformed.forEach { shape ->
            assertThrows(AndroidPlatformNativeServiceDispatchException::class.java) {
                AndroidPlatformNativeServiceIntentContract.decodeStart(shape)
            }
        }
    }

    private fun ticket() = AndroidPlatformNativeServiceDispatchTicket(
        "e1:${"1".repeat(32)}",
        "sha256:${"2".repeat(64)}",
    )

    private fun stopTarget() = AndroidVpnNotificationStopTarget("nst1:${"a".repeat(64)}")
}
