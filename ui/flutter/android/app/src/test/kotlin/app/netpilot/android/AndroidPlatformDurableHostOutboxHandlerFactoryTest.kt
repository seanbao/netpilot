package app.netpilot.android

import java.util.concurrent.atomic.AtomicInteger
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertSame
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidPlatformDurableHostOutboxHandlerFactoryTest {
    @Test
    fun `one construction supplies exact nine-kind graph over one Repository and scheduler`() {
        val store = NoReadStore()
        val repository = AndroidPlatformStateRepository(store)
        val scheduler = RecordingSuccessorScheduler()
        val permissionHandler = AndroidPlatformOutboxClaimHandler { _, _ -> }
        var suppliedRepository: AndroidPlatformStateRepository? = null
        var suppliedScheduler: AndroidPlatformDurableOutboxSuccessorScheduler? = null
        val externalCalls = AtomicInteger()
        val factory = factory(
            permissionFactory = AndroidPlatformVpnPermissionOutboxHandlerFactory { supplied, successor ->
                suppliedRepository = supplied
                suppliedScheduler = successor
                permissionHandler
            },
            externalCalls = externalCalls,
        )

        val handlers = factory.create(repository, scheduler)

        assertEquals(AndroidHostCommandEffectKind.entries.toSet(), handlers.keys)
        assertSame(repository, suppliedRepository)
        assertSame(scheduler, suppliedScheduler)
        assertSame(permissionHandler, handlers.getValue(AndroidHostCommandEffectKind.RequestVpnPermission))
        val native = handlers.getValue(AndroidHostCommandEffectKind.StartNativeTunnel)
        NATIVE_KINDS.forEach { kind -> assertSame(native, handlers.getValue(kind)) }
        assertFalse(native === handlers.getValue(AndroidHostCommandEffectKind.PrepareStartArtifact))
        assertFalse(native === handlers.getValue(AndroidHostCommandEffectKind.PrepareTunnelPreferencesArtifact))
        assertFalse(native === handlers.getValue(AndroidHostCommandEffectKind.PublishNotification))
        assertEquals(0, store.calls)
        assertEquals(0, externalCalls.get())
        assertTrue(scheduler.tickets.isEmpty())
    }

    @Test
    fun `native routes release only one opaque dispatch ticket and share readiness`() {
        val readyChecks = AtomicInteger()
        val tickets = mutableListOf<AndroidPlatformNativeServiceDispatchTicket>()
        val factory = factory(
            nativeDispatch = AndroidPlatformNativeServiceDispatchPort(tickets::add),
            nativeReady = {
                readyChecks.incrementAndGet()
                false
            },
        )
        val handlers = factory.create(
            AndroidPlatformStateRepository(NoReadStore()),
            RecordingSuccessorScheduler(),
        )
        val native = handlers.getValue(AndroidHostCommandEffectKind.StartNativeTunnel)

        assertFalse(native.isReady())
        assertEquals(1, readyChecks.get())
        val claim = nativeClaim(AndroidHostCommandEffectKind.StartNativeTunnel)
        native.handle(claim, NOW)

        assertEquals(1, tickets.size)
        assertTrue(AndroidPlatformNativeServiceDispatchTicketPolicy.matches(tickets.single(), claim))
        assertEquals(setOf(claim.effectID), tickets.single().let { setOf(it.effectID) })
    }

    @Test
    fun `factory is one-shot and a duplicate cannot create another Activity route`() {
        val permissionConstructions = AtomicInteger()
        val factory = factory(
            permissionFactory = AndroidPlatformVpnPermissionOutboxHandlerFactory { _, _ ->
                permissionConstructions.incrementAndGet()
                AndroidPlatformOutboxClaimHandler { _, _ -> }
            },
        )
        val repository = AndroidPlatformStateRepository(NoReadStore())
        val scheduler = RecordingSuccessorScheduler()

        factory.create(repository, scheduler)
        val failure = assertThrows(AndroidPlatformDurableOutboxCompositionException::class.java) {
            factory.create(repository, scheduler)
        }

        assertTrue(failure.message.orEmpty().contains("one-shot"))
        assertEquals(1, permissionConstructions.get())
    }

    private fun factory(
        permissionFactory: AndroidPlatformVpnPermissionOutboxHandlerFactory =
            AndroidPlatformVpnPermissionOutboxHandlerFactory { _, _ ->
                AndroidPlatformOutboxClaimHandler { _, _ -> }
            },
        nativeDispatch: AndroidPlatformNativeServiceDispatchPort =
            AndroidPlatformNativeServiceDispatchPort { },
        nativeReady: () -> Boolean = { true },
        externalCalls: AtomicInteger = AtomicInteger(),
    ) = AndroidPlatformDurableHostOutboxHandlerFactory(
        startCoreArtifact = AndroidPlatformStartCoreArtifactPort {
            externalCalls.incrementAndGet()
            error("Start Core port must not run during graph construction")
        },
        startPermissionDecision = AndroidPlatformStartPermissionDecisionPort {
            externalCalls.incrementAndGet()
            error("VPN permission decision must not run during graph construction")
        },
        startClashPort = AndroidPlatformStartClashPortPort {
            externalCalls.incrementAndGet()
            error("Clash port allocation must not run during graph construction")
        },
        controllerSecret = TEST_MIHOMO_CONTROLLER_SECRET_PORT,
        reloadCoreArtifact = AndroidPlatformReloadCoreArtifactPort {
            externalCalls.incrementAndGet()
            error("Reload Core port must not run during graph construction")
        },
        nativeTopology = AndroidPlatformNativeRuntimeTopologyObservationPort {
            externalCalls.incrementAndGet()
            error("native topology port must not run during graph construction")
        },
        permissionHandlerFactory = permissionFactory,
        nativeDispatchPort = nativeDispatch,
        nativeServiceReady = nativeReady,
        notification = AndroidPlatformPublishNotificationPort {
            externalCalls.incrementAndGet()
            error("notification port must not run during graph construction")
        },
        retryTimer = AndroidPlatformDelayedOutboxTimer { _, _ ->
            externalCalls.incrementAndGet()
            error("retry timer must not run during graph construction")
        },
        clock = {
            externalCalls.incrementAndGet()
            NOW
        },
    )

    private fun nativeClaim(kind: AndroidHostCommandEffectKind) = AndroidHostCommandEffectClaim(
        effectID = EFFECT_ID,
        ordinal = 1,
        commandRef = AndroidHostCommandRef(
            logicalID = LOGICAL_ID,
            operation = when (kind) {
                AndroidHostCommandEffectKind.StartNativeTunnel -> AndroidHostCommandOperation.StartTunnel
                AndroidHostCommandEffectKind.ReloadNativeTunnel,
                AndroidHostCommandEffectKind.RollbackNativeTunnel,
                -> AndroidHostCommandOperation.ApplyTunnelPreferences
                AndroidHostCommandEffectKind.StopNativeTunnel,
                AndroidHostCommandEffectKind.CleanupSupersededTunnel,
                -> AndroidHostCommandOperation.StopTunnel
                else -> error("test claim kind is not native")
            },
            payloadFingerprint = "sha256:${"2".repeat(64)}",
            createdUnixMs = NOW - 1_000,
            expiresUnixMs = NOW + 60_000,
        ),
        kind = kind,
        attempt = 1,
        leaseOwner = "native-service-dispatch",
        leaseUntilUnixMs = NOW + 30_000,
        targetSession = null,
        desiredSession = null,
        desiredArtifact = null,
        appliedArtifact = null,
        cleanupTarget = null,
    )

    private class RecordingSuccessorScheduler : AndroidPlatformDurableOutboxSuccessorScheduler {
        val tickets = mutableListOf<AndroidPlatformStatePostCommitWorkTicket>()

        override fun schedule(ticket: AndroidPlatformStatePostCommitWorkTicket) {
            tickets += ticket
        }
    }

    private class NoReadStore : AndroidPlatformStateStore {
        var calls = 0
            private set

        override fun load(): AndroidPlatformStateAuthority? {
            calls += 1
            error("handler graph construction must not read the Store")
        }

        override fun installIfAbsent(
            initial: AndroidPlatformStateAuthorityInstall,
        ): AndroidPlatformStateInstallResult {
            calls += 1
            error("handler graph construction must not install the Store")
        }

        override fun commit(
            candidate: AndroidPlatformStateAuthorityCommit,
        ): AndroidPlatformStateCommitResult {
            calls += 1
            error("handler graph construction must not commit the Store")
        }

        override fun readArtifact(identity: AndroidTunnelArtifactContentIdentity): ByteArray? {
            calls += 1
            error("handler graph construction must not read artifacts")
        }

        override fun commitPermissionResult(
            expectedHostStateVersion: AndroidHostStateVersion,
            requestCode: Int,
            expectedSessionRef: AndroidTunnelSessionRef,
            expectedRequestedUnixMs: Long,
            granted: Boolean,
        ): AndroidPlatformPermissionResultCommitResult {
            calls += 1
            error("handler graph construction must not write permission results")
        }

        override fun close() = Unit
    }

    private companion object {
        const val NOW = 10_000L
        const val LOGICAL_ID = "m1:11111111111111111111111111111111"
        const val EFFECT_ID = "e1:33333333333333333333333333333333"
        val NATIVE_KINDS = setOf(
            AndroidHostCommandEffectKind.StartNativeTunnel,
            AndroidHostCommandEffectKind.ReloadNativeTunnel,
            AndroidHostCommandEffectKind.RollbackNativeTunnel,
            AndroidHostCommandEffectKind.StopNativeTunnel,
            AndroidHostCommandEffectKind.CleanupSupersededTunnel,
        )
    }
}
