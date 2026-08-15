package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertSame
import org.junit.Test

class AndroidVpnServiceStartReturnModeTest {
    @Test
    fun `production return-mode interceptor defaults to identity`() {
        AndroidVpnServiceStartReturnMode.entries.forEach { productionMode ->
            assertEquals(
                productionMode,
                AndroidVpnServiceStartReturnModeInterception.select(productionMode),
            )
        }
    }

    @Test
    fun `interceptor failure falls back to the exact production mode`() {
        val previous = AndroidVpnServiceStartReturnModeInterception.install(
            AndroidVpnServiceStartReturnModeInterceptor {
                error("debug interceptor failed")
            },
        )
        try {
            AndroidVpnServiceStartReturnMode.entries.forEach { productionMode ->
                assertEquals(
                    productionMode,
                    AndroidVpnServiceStartReturnModeInterception.select(productionMode),
                )
            }
        } finally {
            AndroidVpnServiceStartReturnModeInterception.install(previous)
        }
    }

    @Test
    fun `installer returns and can restore the exact previous interceptor`() {
        val first = AndroidVpnServiceStartReturnModeInterceptor {
            AndroidVpnServiceStartReturnMode.NotSticky
        }
        val original = AndroidVpnServiceStartReturnModeInterception.install(first)
        try {
            val second = AndroidVpnServiceStartReturnModeInterceptor {
                AndroidVpnServiceStartReturnMode.Sticky
            }
            val previous = AndroidVpnServiceStartReturnModeInterception.install(second)
            assertSame(first, previous)
            assertEquals(
                AndroidVpnServiceStartReturnMode.Sticky,
                AndroidVpnServiceStartReturnModeInterception.select(
                    AndroidVpnServiceStartReturnMode.NotSticky,
                ),
            )

            val displaced = AndroidVpnServiceStartReturnModeInterception.install(previous)
            assertSame(second, displaced)
            assertEquals(
                AndroidVpnServiceStartReturnMode.NotSticky,
                AndroidVpnServiceStartReturnModeInterception.select(
                    AndroidVpnServiceStartReturnMode.Sticky,
                ),
            )
        } finally {
            AndroidVpnServiceStartReturnModeInterception.install(original)
        }
    }

    @Test
    fun `acknowledged durable dispatch keeps only sticky Service ownership`() {
        val validatedStart = AndroidPlatformNativeServiceValidatedStartEnvelope.DurableDispatch(
            AndroidPlatformNativeServiceDispatchTicket(
                effectID = "e1:${"1".repeat(32)}",
                claimDispatchToken = "sha256:${"2".repeat(64)}",
            ),
        )

        assertEquals(
            AndroidVpnServiceStartReturnMode.Sticky,
            androidVpnServiceStartReturnMode(
                AndroidVpnServiceStartReturnEvidence.ForegroundAcknowledged(validatedStart),
            ),
        )
    }

    @Test
    fun `every acknowledged recovery source keeps sticky Service ownership`() {
        listOf(
            AndroidPlatformNativeServiceValidatedStartEnvelope.DurableRecovery(
                takeoverRequestGeneration = 7,
            ),
            AndroidPlatformNativeServiceValidatedStartEnvelope.DurableRecovery(
                takeoverRequestGeneration = null,
            ),
            AndroidPlatformNativeServiceValidatedStartEnvelope.FrameworkStickyRecovery,
        ).forEach { validatedStart ->
            assertEquals(
                AndroidVpnServiceStartReturnMode.Sticky,
                androidVpnServiceStartReturnMode(
                    AndroidVpnServiceStartReturnEvidence.ForegroundAcknowledged(validatedStart),
                ),
            )
        }
    }

    @Test
    fun `notification Stop preserves sticky ownership until its durable outcome stops Service`() {
        val validatedStart = AndroidPlatformNativeServiceValidatedStartEnvelope.NotificationStop(
            AndroidVpnNotificationStopTarget("nst1:${"a".repeat(64)}"),
        )

        assertEquals(
            AndroidVpnServiceStartReturnMode.Sticky,
            androidVpnServiceStartReturnMode(
                AndroidVpnServiceStartReturnEvidence.ForegroundAcknowledged(validatedStart),
            ),
        )
    }

    @Test
    fun `foreground acknowledgement failure preserves an earlier durable owner`() {
        assertEquals(
            AndroidVpnServiceStartReturnMode.Sticky,
            androidVpnServiceStartReturnMode(
                AndroidVpnServiceStartReturnEvidence.ForegroundAcknowledgementFailed(
                    preservedDurableOwner = true,
                ),
            ),
        )
    }

    @Test
    fun `foreground acknowledgement failure without an owner remains non-sticky`() {
        assertEquals(
            AndroidVpnServiceStartReturnMode.NotSticky,
            androidVpnServiceStartReturnMode(
                AndroidVpnServiceStartReturnEvidence.ForegroundAcknowledgementFailed(
                    preservedDurableOwner = false,
                ),
            ),
        )
    }

    @Test
    fun `malformed start preserves an earlier durable owner without admitting its payload`() {
        assertEquals(
            AndroidVpnServiceStartReturnMode.Sticky,
            androidVpnServiceStartReturnMode(
                AndroidVpnServiceStartReturnEvidence.RejectedBeforeValidation(
                    preservedDurableOwner = true,
                ),
            ),
        )
    }

    @Test
    fun `malformed first start remains non-sticky without a durable owner`() {
        assertEquals(
            AndroidVpnServiceStartReturnMode.NotSticky,
            androidVpnServiceStartReturnMode(
                AndroidVpnServiceStartReturnEvidence.RejectedBeforeValidation(
                    preservedDurableOwner = false,
                ),
            ),
        )
    }
}
