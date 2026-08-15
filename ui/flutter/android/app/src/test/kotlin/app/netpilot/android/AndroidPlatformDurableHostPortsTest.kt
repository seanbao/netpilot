package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertSame
import org.junit.Assert.assertThrows
import org.junit.Test

class AndroidPlatformDurableHostPortsTest {
    @Test
    fun `one artifact port delegates Start and Reload to the same narrow Core function`() {
        val requests = mutableListOf<AndroidTunnelArtifactRequest>()
        val prepared = AndroidPreparedTunnelArtifact(
            profileID = "profile-1",
            sourceStateVersion = AndroidCoreStateVersion("s1:${"1".repeat(32)}", 2),
            config = "route: {}",
            configHash = "sha256:${"2".repeat(64)}",
        )
        val port = AndroidPlatformTunnelArtifactWorkerPort { request ->
            requests += request
            prepared
        }
        val start: AndroidPlatformStartCoreArtifactPort = port
        val reload: AndroidPlatformReloadCoreArtifactPort = port
        val request = AndroidTunnelArtifactRequest(
            profileID = "profile-1",
            smartRouting = true,
            clashPort = 39_100,
        )

        assertSame(prepared, start.prepare(request))
        assertSame(prepared, reload.prepare(request))
        assertEquals(listOf(request, request), requests)
    }

    @Test
    fun `permission probe maps only required and already-granted decisions`() {
        assertEquals(
            AndroidPlatformStartPermissionDecision.Required,
            AndroidPlatformStartVpnPermissionDecisionPort { true }.decide(),
        )
        assertEquals(
            AndroidPlatformStartPermissionDecision.Granted,
            AndroidPlatformStartVpnPermissionDecisionPort { false }.decide(),
        )
    }

    @Test
    fun `Clash allocator receives the exact preferred port and validates configuration`() {
        var requested = 0
        val allocator = AndroidPlatformStartClashPortAllocator(
            allocate = { preferred ->
                requested = preferred
                preferred + 1
            },
            preferredPort = 39_100,
        )

        assertEquals(39_101, allocator.clashPort())
        assertEquals(39_100, requested)
        assertThrows(IllegalArgumentException::class.java) {
            AndroidPlatformStartClashPortAllocator({ it }, preferredPort = 0)
        }
    }

    @Test
    fun `notification publisher distinguishes refreshed and absent active notifications`() {
        val request = notificationRequest()
        val receipt = AndroidPlatformNotificationReceiptPolicy.receiptHash(
            AndroidPlatformNotificationReceiptPolicy.stamp(request),
        )

        assertEquals(
            AndroidPlatformPublishNotificationOutcome.Succeeded(
                AndroidPlatformNotificationReceiptPolicy.exactWitness(receipt),
            ),
            AndroidPlatformActiveNotificationPublisher { observed ->
                assertSame(request, observed)
                AndroidPlatformNotificationPublicationResult.Refreshed(
                    AndroidPlatformNotificationReceiptPolicy.exactWitness(receipt),
                )
            }.publish(request),
        )
        assertEquals(
            AndroidPlatformPublishNotificationOutcome.Succeeded(
                AndroidPlatformNotificationReceiptPolicy.noActiveWitness(receipt),
            ),
            AndroidPlatformActiveNotificationPublisher { observed ->
                assertSame(request, observed)
                AndroidPlatformNotificationPublicationResult.NoActive(
                    AndroidPlatformNotificationReceiptPolicy.noActiveWitness(receipt),
                )
            }.publish(request),
        )
    }

    @Test
    fun `notification publisher rejects another operation and preserves uncertain exceptions`() {
        var refreshCalls = 0
        val publisher = AndroidPlatformActiveNotificationPublisher { _ ->
            refreshCalls += 1
            AndroidPlatformNotificationPublicationResult.NoActive(
                "android:notification:no-active:${"9".repeat(64)}",
            )
        }
        val wrong = notificationRequest().copy(
            operation = AndroidHostCommandOperation.StartTunnel,
        )

        assertThrows(IllegalArgumentException::class.java) { publisher.publish(wrong) }
        assertEquals(0, refreshCalls)
        val uncertain = IllegalStateException("notification manager unavailable")
        val failure = assertThrows(IllegalStateException::class.java) {
            AndroidPlatformActiveNotificationPublisher { _ -> throw uncertain }
                .publish(notificationRequest())
        }
        assertSame(uncertain, failure)
    }

    private fun notificationRequest() = AndroidPlatformPublishNotificationRequest(
        operation = AndroidHostCommandOperation.UpdateUiPreferences,
        effectID = "e1:${"1".repeat(32)}",
        claimFingerprint = "sha256:${"2".repeat(64)}",
        preferencesGeneration = 5,
        hostStateVersion = AndroidHostStateVersion("h1:${"3".repeat(32)}", 4),
        content = AndroidPlatformNotificationContent.NoActive,
        contentHash = AndroidPlatformNotificationReceiptPolicy.contentHash(
            AndroidPlatformNotificationContent.NoActive,
        ),
        stopTarget = null,
        languageTag = "zh-CN",
        tunnelPhase = AndroidTunnelSessionPhase.Stopped,
        profileID = null,
        recoveryRequired = false,
        corrupt = false,
    )
}
