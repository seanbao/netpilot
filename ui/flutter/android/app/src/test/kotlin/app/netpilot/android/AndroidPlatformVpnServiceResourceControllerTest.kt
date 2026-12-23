package app.netpilot.android

import java.nio.charset.StandardCharsets
import java.security.MessageDigest
import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidPlatformVpnServiceResourceControllerTest {
    @Test
    fun losingTheRouteAfterStartRetainsOnlyTheExactServiceOwner() {
        val fixture = Fixture()
        val controller = fixture.controller
        controller.start(startCommand(), CONFIG_A)
        fixture.waitingForNetwork = true
        val offline = controller.snapshot()
        assertEquals(OWNER_A, offline.requireRetainedOwner())
        assertTrue(offline.networkRegistrationConfirmed)
        assertFalse(offline.networkReady)
        assertThrows(IllegalStateException::class.java, offline::requireCompleteOwner)
        fixture.waitingForNetwork = false
        assertEquals(OWNER_A, controller.snapshot().requireCompleteOwner())
        fixture.waitingForNetwork = true
        controller.release(OWNER_A)
        assertNull(controller.snapshot().requireCompleteOwner())
    }

    @Test
    fun `resource start allocates source context before engine and forwards same epoch to monitor`() {
        val command = startCommand()
        val material = AndroidPlatformTunnelSessionMaterialization(OWNER_A.sessionCursor, OWNER_A.artifact, CONFIG_A, command.profileID, command.clashPort)
        val scope = AndroidAppVpnScope(includedPackages = listOf("org.example.browser"))
        val source = requireNotNull(AndroidAppliedArtifactSourceReceipt.fromCompilation(AndroidCoreExecutableArtifactSnapshot(
            command.profileID, OWNER_A.artifact.sourceStateVersion, OWNER_A.artifact.sha256, OWNER_A.artifact.smartRouting,
            "sha256:" + "a".repeat(64), "sha256:" + "b".repeat(64), appScope = scope), material))
        val fixture = Fixture(sourceAwareStart = true)
        fixture.controller.start(command.copy(appliedSourceReceipt = source), CONFIG_A)
        assertTrue(fixture.decodedScopes.isEmpty())
        assertEquals(listOf(scope), fixture.preparedScopes)
        val context = requireNotNull(fixture.startedContext)
        val monitor = fixture.monitorRequests.single()
        assertTrue(AndroidPrestackObservationContext.validEpoch(context.ownerEpoch))
        assertTrue(context.source === source)
        assertEquals(context.ownerEpoch, monitor.observationOwnerEpoch)
        assertTrue(monitor.appliedSourceReceipt === source)
        assertTrue(monitor.valid)
        assertTrue(fixture.events.indexOf("source-aware-start") < fixture.events.indexOf("monitor:start:${REF.generation}"))
        assertEquals(OWNER_A, fixture.controller.snapshot().requireCompleteOwner())
    }
    @Test
    fun `application selection change establishes a new tunnel only after exact old release`() {
        val fixture = Fixture(restartForApplicationSelection = true)
        fixture.controller.start(startCommand(), CONFIG_A)
        fixture.events.clear()
        fixture.controller.reload(reloadCommand(), CONFIG_B)
        assertEquals(listOf(CONFIG_A, CONFIG_B), fixture.decodedScopes)
        assertEquals(OWNER_B, fixture.controller.snapshot().requireCompleteOwner())
        assertEquals(listOf(
            "monitor:stop", "command:stop", "tun:close", "command:start:$CONFIG_B",
            "tun:claim:${REF.generation}", "monitor:start:${REF.generation}",
        ), fixture.events)
        fixture.events.clear()
        fixture.controller.rollback(rollbackCommand(), CONFIG_A)
        assertEquals(OWNER_A, fixture.controller.snapshot().requireCompleteOwner())
        assertTrue(fixture.events.contains("command:start:$CONFIG_A"))
        assertFalse(fixture.events.any { it.startsWith("command:reload:") })
    }

    @Test
    fun `failed old tunnel release cannot start a wider application selection`() {
        val fixture = Fixture(restartForApplicationSelection = true, tunCloseSucceeds = false)
        fixture.controller.start(startCommand(), CONFIG_A)
        fixture.events.clear()
        assertThrows(IllegalStateException::class.java) {
            fixture.controller.reload(reloadCommand(), CONFIG_B)
        }
        assertFalse(fixture.events.contains("command:start:$CONFIG_B"))
        assertFalse(fixture.events.any { it.startsWith("command:reload:") })
    }

    @Test
    fun `owner proof rejects empty resources that retain a pending tun generation`() {
        val evidence = AndroidPlatformVpnServiceResourceEvidence(
            resourceRevision = 0L,
            declaredOwner = null,
            commandOwner = null,
            monitorOwner = null,
            tunOwner = null,
            commandServerActive = false,
            runtimeMonitorActive = false,
            tunOpen = false,
            networkMonitorRunning = false,
            networkReady = false,
            pendingTunGeneration = 1L,
        )

        val failure = assertThrows(IllegalStateException::class.java, evidence::requireCompleteOwner)

        assertTrue(failure.message.orEmpty().contains("retained a TUN generation"))
    }

    @Test
    fun `owner proof rejects active resources without one settled tun generation`() {
        val evidence = AndroidPlatformVpnServiceResourceEvidence(
            resourceRevision = 2L,
            declaredOwner = OWNER_A,
            commandOwner = REF,
            monitorOwner = REF,
            tunOwner = REF,
            commandServerActive = true,
            runtimeMonitorActive = true,
            tunOpen = true,
            networkMonitorRunning = true,
            networkReady = true,
            tunGeneration = null,
        )

        val failure = assertThrows(IllegalStateException::class.java, evidence::requireCompleteOwner)

        assertTrue(failure.message.orEmpty().contains("settled TUN generation"))
    }

    @Test
    fun `start reload rollback and release publish complete physical evidence in order`() {
        val fixture = Fixture()

        fixture.controller.start(startCommand(), CONFIG_A)
        val started = fixture.controller.snapshot()
        assertEquals(2L, started.resourceRevision)
        assertTrue(started.networkReady)
        assertEquals(1L, checkNotNull(started.tunGeneration))
        assertNull(started.pendingTunGeneration)
        assertNull(started.closingTunGeneration)
        assertEquals(OWNER_A, started.requireCompleteOwner())

        fixture.events.clear()
        fixture.controller.reload(reloadCommand(), CONFIG_B)
        val reloaded = fixture.controller.snapshot()
        assertEquals(4L, reloaded.resourceRevision)
        assertEquals(OWNER_B, reloaded.requireCompleteOwner())
        assertEquals(
            listOf(
                "monitor:stop",
                "command:reload:$CONFIG_B",
                "tun:claim:${REF.generation}",
                "monitor:start:${REF.generation}",
            ),
            fixture.events,
        )

        fixture.events.clear()
        fixture.controller.rollback(rollbackCommand(), CONFIG_A)
        val rolledBack = fixture.controller.snapshot()
        assertEquals(6L, rolledBack.resourceRevision)
        assertEquals(OWNER_A, rolledBack.requireCompleteOwner())
        assertEquals(
            listOf(
                "monitor:stop",
                "command:reload:$CONFIG_A",
                "tun:claim:${REF.generation}",
                "monitor:start:${REF.generation}",
            ),
            fixture.events,
        )

        fixture.events.clear()
        fixture.controller.release(OWNER_A)

        val released = fixture.controller.snapshot()
        assertEquals(8L, released.resourceRevision)
        assertNull(released.tunGeneration)
        assertNull(released.pendingTunGeneration)
        assertNull(released.closingTunGeneration)
        assertNull(released.requireCompleteOwner())
        assertEquals(
            listOf("monitor:stop", "command:stop", "tun:close"),
            fixture.events.filter { it.endsWith(":close") || it.endsWith(":stop") },
        )
    }

    @Test
    fun `diagnostic snapshot returns the exact route read inside one stable resource vector`() {
        val fixture = Fixture()
        fixture.controller.start(startCommand(), CONFIG_A)
        fixture.networkSnapshotCalls = 0

        val diagnostic = fixture.controller.diagnosticSnapshot()

        assertEquals(1, fixture.networkSnapshotCalls)
        assertEquals(diagnostic.physicalUnderlay.running, diagnostic.resources.networkMonitorRunning)
        assertEquals(
            diagnostic.physicalUnderlay.readyForTun(
                AndroidVpnTunResourceSnapshot(
                    open = true,
                    owner = REF,
                    selfExcluded = false,
                    tunGeneration = 1L,
                    lastTunGeneration = 1L,
                ),
            ),
            diagnostic.resources.networkReady,
        )
    }

    @Test
    fun `start monitor failure synchronously releases command server and TUN`() {
        val fixture = Fixture(monitorStartSucceeds = false)

        assertThrows(IllegalStateException::class.java) {
            fixture.controller.start(startCommand(), CONFIG_A)
        }

        val evidence = fixture.controller.snapshot()
        assertEquals(2L, evidence.resourceRevision)
        assertEquals(0L, evidence.resourceRevision % 2L)
        assertFalse(evidence.commandServerActive)
        assertFalse(evidence.tunOpen)
        assertFalse(evidence.runtimeMonitorActive)
        assertNull(evidence.requireCompleteOwner())
        assertEquals(
            listOf(
                "command:start:$CONFIG_A",
                "tun:claim:${REF.generation}",
                "monitor:start:${REF.generation}",
                "command:stop",
                "tun:close",
            ),
            fixture.events,
        )
    }

    @Test
    fun `failed engine close still closes TUN and cannot be projected as successful cleanup`() {
        val fixture = Fixture(commandStopSucceeds = false)
        fixture.controller.start(startCommand(), CONFIG_A)

        val failure = assertThrows(IllegalStateException::class.java) {
            fixture.controller.release(OWNER_A)
        }

        val evidence = fixture.controller.snapshot()
        assertEquals(4L, evidence.resourceRevision)
        assertEquals(0L, evidence.resourceRevision % 2L)
        assertTrue(evidence.commandServerActive)
        assertFalse(evidence.runtimeMonitorActive)
        assertFalse(evidence.tunOpen)
        assertThrows(IllegalStateException::class.java, evidence::requireCompleteOwner)
        assertEquals(
            listOf("monitor:stop", "command:stop", "tun:close"),
            fixture.events.takeLast(3),
        )
        assertTrue(
            failure.suppressed.any {
                it.message.orEmpty().contains("left physical runtime resources active")
            },
        )
    }

    @Test
    fun `failed start cleanup attempts every release and suppresses every cleanup failure`() {
        val fixture = Fixture(
            monitorStopSucceeds = false,
            commandStopSucceeds = false,
            tunCloseSucceeds = false,
            networkHandoffReady = false,
        )

        val failure = assertThrows(IllegalStateException::class.java) {
            fixture.controller.start(startCommand(), CONFIG_A)
        }

        assertTrue(failure.message.orEmpty().contains("route_ready=false"))
        assertEquals(
            listOf("monitor:stop", "command:stop", "tun:close"),
            fixture.events.takeLast(3),
        )
        assertEquals(
            listOf(
                "failed durable native start could not stop its runtime monitor",
                "failed durable native start could not close its Mihomo runtime",
                "failed durable native start could not close its established Android TUN",
                "failed durable native start left physical runtime resources active",
            ),
            failure.suppressed.map { it.message },
        )
        val evidence = fixture.controller.snapshot()
        assertTrue(evidence.commandServerActive)
        assertTrue(evidence.tunOpen)
        assertFalse(evidence.runtimeMonitorActive)
    }

    @Test
    fun `release attempts every resource and aggregates later cleanup failures as suppressed`() {
        val fixture = Fixture(
            monitorStopSucceeds = false,
            commandStopSucceeds = false,
            tunCloseSucceeds = false,
        )
        fixture.controller.start(startCommand(), CONFIG_A)
        fixture.events.clear()

        val failure = assertThrows(IllegalStateException::class.java) {
            fixture.controller.release(OWNER_A)
        }

        assertEquals(
            "durable native cleanup could not stop its exact runtime monitor",
            failure.message,
        )
        assertEquals(
            listOf("monitor:stop", "command:stop", "tun:close"),
            fixture.events,
        )
        assertEquals(
            listOf(
                "durable native cleanup could not close its Mihomo runtime",
                "durable native cleanup could not close its exact TUN owner",
                "durable native cleanup left physical runtime resources active",
            ),
            failure.suppressed.map { it.message },
        )
    }

    @Test
    fun `detached failed cleanup retains exact owner handle lease and TUN evidence`() {
        val fixture = Fixture(
            monitorStopSucceeds = false,
            commandStopSucceeds = false,
            commandStopDetachesOnFailure = true,
            tunCloseSucceeds = false,
            tunCloseDetachesOnFailure = true,
        )
        fixture.controller.start(startCommand(), CONFIG_A)
        fixture.events.clear()

        assertThrows(IllegalStateException::class.java) {
            fixture.controller.release(OWNER_A)
        }

        val retained = fixture.controller.snapshot()
        assertEquals(OWNER_A, retained.declaredOwner)
        assertFalse(retained.commandServerActive)
        assertFalse(retained.runtimeMonitorActive)
        assertFalse(retained.tunOpen)
        assertFalse(retained.networkMonitorRunning)
        assertThrows(IllegalStateException::class.java, retained::requireCompleteOwner)

        fixture.events.clear()
        val retryFailure = assertThrows(IllegalStateException::class.java) {
            fixture.controller.release(OWNER_A)
        }
        assertEquals(
            "durable native cleanup could not stop its exact runtime monitor",
            retryFailure.message,
        )
        assertEquals(
            listOf("monitor:stop", "command:stop", "tun:close"),
            fixture.events,
        )
        assertEquals(OWNER_A, fixture.controller.snapshot().declaredOwner)
    }

    @Test
    fun `partial cleanup retries only retained exact resources and then clears evidence`() {
        val fixture = Fixture(
            monitorStopFailuresBeforeSuccess = 1,
            monitorStopDetachesOnFailure = false,
        )
        fixture.controller.start(startCommand(), CONFIG_A)

        assertThrows(IllegalStateException::class.java) {
            fixture.controller.release(OWNER_A)
        }
        val partial = fixture.controller.snapshot()
        assertEquals(OWNER_A, partial.declaredOwner)
        assertFalse(partial.commandServerActive)
        assertTrue(partial.runtimeMonitorActive)
        assertFalse(partial.tunOpen)
        assertThrows(IllegalStateException::class.java, partial::requireCompleteOwner)

        fixture.events.clear()
        fixture.controller.release(OWNER_A)

        assertEquals(listOf("monitor:stop"), fixture.events)
        val released = fixture.controller.snapshot()
        assertNull(released.declaredOwner)
        assertNull(released.requireCompleteOwner())
    }

    @Test
    fun `closed TUN with pending generation cannot prove physical cleanup`() {
        val fixture = Fixture(tunCloseLeavesPendingGeneration = true)
        fixture.controller.start(startCommand(), CONFIG_A)

        val failure = assertThrows(IllegalStateException::class.java) {
            fixture.controller.release(OWNER_A)
        }

        assertEquals(
            "durable native cleanup could not close its exact TUN owner",
            failure.message,
        )
        assertTrue(
            failure.suppressed.any {
                it.message.orEmpty().contains("left physical runtime resources active")
            },
        )
        val evidence = fixture.controller.snapshot()
        assertEquals(OWNER_A, evidence.declaredOwner)
        assertFalse(evidence.commandServerActive)
        assertFalse(evidence.runtimeMonitorActive)
        assertFalse(evidence.tunOpen)
        assertFalse(evidence.networkMonitorRunning)
        assertThrows(IllegalStateException::class.java, evidence::requireCompleteOwner)
    }

    @Test
    fun `untracked TUN close receipt prevents a new durable start`() {
        val fixture = Fixture(initialTunClosingReceipt = true)

        val failure = assertThrows(IllegalStateException::class.java) {
            fixture.controller.start(startCommand(), CONFIG_A)
        }

        assertTrue(failure.message.orEmpty().contains("untracked physical runtime resources"))
        assertTrue(fixture.events.isEmpty())
    }

    @Test
    fun `failed TUN close receipt retains exact owner and repeated release retries it`() {
        val fixture = Fixture(tunCloseFailuresBeforeSuccess = 1)
        fixture.controller.start(startCommand(), CONFIG_A)

        assertThrows(IllegalStateException::class.java) {
            fixture.controller.release(OWNER_A)
        }
        val pending = fixture.controller.snapshot()
        assertEquals(OWNER_A, pending.declaredOwner)
        assertEquals(1L, checkNotNull(pending.tunGeneration))
        assertEquals(1L, checkNotNull(pending.closingTunGeneration))

        fixture.events.clear()
        fixture.controller.release(OWNER_A)

        assertEquals(listOf("tun:close"), fixture.events)
        assertNull(fixture.controller.snapshot().declaredOwner)
    }

    @Test
    fun `close acknowledgement cannot discard owner while its receipt remains`() {
        val fixture = Fixture(tunCloseLeavesClosingReceipt = true)
        fixture.controller.start(startCommand(), CONFIG_A)

        val failure = assertThrows(IllegalStateException::class.java) {
            fixture.controller.release(OWNER_A)
        }

        assertEquals(
            "durable native cleanup could not close its exact TUN owner",
            failure.message,
        )
        assertEquals(OWNER_A, fixture.controller.snapshot().declaredOwner)
        fixture.events.clear()
        assertThrows(IllegalStateException::class.java) {
            fixture.controller.release(OWNER_A)
        }
        assertEquals(listOf("tun:close"), fixture.events)
    }

    @Test
    fun `replacement revokes old monitor before reload EOF and current EOF still retires owner`() {
        val fixture = ReloadMonitorRaceFixture()
        fixture.controller.start(startCommand(), CONFIG_A)
        val oldLease = fixture.monitorCoordinatorLease()
        val oldMonitor = fixture.monitors.single()

        fixture.events.clear()
        fixture.controller.reload(reloadCommand(), CONFIG_B)

        assertEquals(OWNER_B, fixture.controller.snapshot().requireCompleteOwner())
        assertTrue(fixture.failures.isEmpty())
        assertNull(fixture.monitorCoordinator.claimFailureAndStop(oldLease))
        assertEquals(0, fixture.commandCloseCalls)
        assertEquals(
            listOf(
                "monitor-1:stop",
                "command:reload:$CONFIG_B",
                "tun:claim:${REF.generation}",
                "monitor-2:start",
            ),
            fixture.events,
        )

        val currentMonitor = fixture.monitors.last()
        currentMonitor.emitConnectionFailed("current connections stream recv: EOF")
        currentMonitor.emitConnectionFailed("duplicate current EOF")

        assertEquals(1, fixture.failures.size)
        assertEquals("current connections stream recv: EOF", fixture.failures.single().message)
        assertEquals(1, fixture.commandCloseCalls)
        assertFalse(fixture.monitorCoordinator.active)
        assertFalse(oldMonitor.active)
    }

    @Test
    fun `replacement exact monitor stop failure prevents native reload`() {
        val fixture = Fixture(monitorStopSucceeds = false)
        fixture.controller.start(startCommand(), CONFIG_A)
        fixture.events.clear()

        assertThrows(IllegalStateException::class.java) {
            fixture.controller.reload(reloadCommand(), CONFIG_B)
        }

        assertEquals(listOf("monitor:stop"), fixture.events)
        val evidence = fixture.controller.snapshot()
        assertTrue(evidence.commandServerActive)
        assertTrue(evidence.tunOpen)
        assertFalse(evidence.runtimeMonitorActive)
        assertThrows(IllegalStateException::class.java, evidence::requireCompleteOwner)
    }

    @Test
    fun `replacement reload failure retains expected owner as exact cleanup authority`() {
        val fixture = Fixture(reloadFails = true)
        fixture.controller.start(startCommand(), CONFIG_A)
        fixture.events.clear()

        assertThrows(IllegalStateException::class.java) {
            fixture.controller.reload(reloadCommand(), CONFIG_B)
        }

        val failed = fixture.controller.snapshot()
        assertEquals(OWNER_A, failed.declaredOwner)
        assertTrue(failed.commandServerActive)
        assertFalse(failed.runtimeMonitorActive)
        assertTrue(failed.tunOpen)
        assertThrows(IllegalStateException::class.java, failed::requireCompleteOwner)
        assertEquals(
            listOf("monitor:stop", "command:reload:$CONFIG_B"),
            fixture.events,
        )

        fixture.events.clear()
        fixture.controller.release(OWNER_A)
        assertEquals(listOf("command:stop", "tun:close"), fixture.events)
        assertNull(fixture.controller.snapshot().requireCompleteOwner())
    }

    @Test
    fun `replacement post reload failure retains desired owner as exact cleanup authority`() {
        val fixture = Fixture(replacementMonitorStartSucceeds = false)
        fixture.controller.start(startCommand(), CONFIG_A)
        fixture.events.clear()

        assertThrows(IllegalStateException::class.java) {
            fixture.controller.reload(reloadCommand(), CONFIG_B)
        }

        val failed = fixture.controller.snapshot()
        assertEquals(OWNER_B, failed.declaredOwner)
        assertTrue(failed.commandServerActive)
        assertFalse(failed.runtimeMonitorActive)
        assertTrue(failed.tunOpen)
        assertEquals(REF, failed.tunOwner)
        assertThrows(IllegalStateException::class.java, failed::requireCompleteOwner)
        assertEquals(
            listOf(
                "monitor:stop",
                "command:reload:$CONFIG_B",
                "tun:claim:${REF.generation}",
                "monitor:start:${REF.generation}",
            ),
            fixture.events,
        )

        fixture.events.clear()
        fixture.controller.release(OWNER_B)
        assertEquals(listOf("command:stop", "tun:close"), fixture.events)
        assertNull(fixture.controller.snapshot().requireCompleteOwner())
    }

    @Test
    fun `abandon invokes exact fail-closed boundary and clears controller metadata`() {
        val fixture = Fixture()
        fixture.controller.start(startCommand(), CONFIG_A)

        fixture.controller.abandon()

        assertEquals(1, fixture.abandons)
        val evidence = fixture.controller.snapshot()
        assertEquals(4L, evidence.resourceRevision)
        assertNull(evidence.requireCompleteOwner())
    }

    @Test
    fun `snapshot racing abandon never returns a mixed resource vector`() {
        val fixture = Fixture()
        fixture.controller.start(startCommand(), CONFIG_A)
        val snapshotEntered = CountDownLatch(1)
        val releaseSnapshot = CountDownLatch(1)
        val pauseOnce = AtomicBoolean()
        fixture.beforeTunSnapshot = {
            if (pauseOnce.compareAndSet(false, true)) {
                snapshotEntered.countDown()
                check(releaseSnapshot.await(1, TimeUnit.SECONDS)) {
                    "snapshot race was not released"
                }
            }
        }
        val executor = Executors.newSingleThreadExecutor()
        try {
            val raced = executor.submit<Result<AndroidPlatformVpnServiceResourceEvidence>> {
                runCatching { fixture.controller.snapshot() }
            }
            assertTrue(snapshotEntered.await(1, TimeUnit.SECONDS))

            fixture.controller.abandon()
            releaseSnapshot.countDown()

            val result = raced.get(1, TimeUnit.SECONDS)
            assertTrue(result.exceptionOrNull() is IllegalStateException)
            val stable = fixture.controller.snapshot()
            assertEquals(4L, stable.resourceRevision)
            assertNull(stable.requireCompleteOwner())
        } finally {
            releaseSnapshot.countDown()
            executor.shutdownNow()
        }
    }

    @Test
    fun `snapshot fails immediately while a resource mutation owns the odd revision`() {
        val fixture = Fixture()
        var observedFailure: Throwable? = null
        fixture.duringTunOperation = {
            observedFailure = runCatching { fixture.controller.snapshot() }.exceptionOrNull()
        }

        fixture.controller.start(startCommand(), CONFIG_A)

        assertTrue(observedFailure is IllegalStateException)
        assertEquals(2L, fixture.controller.snapshot().resourceRevision)
    }

    @Test
    fun `pending and failed network registration cannot prove a complete owner`() {
        val pending = Fixture(
            networkRegistrationPendingOrActive = true,
            networkRegistrationConfirmed = false,
        )
        val failed = Fixture(
            networkRegistrationPendingOrActive = false,
            networkRegistrationConfirmed = false,
        )

        listOf(pending, failed).forEach { fixture ->
            assertThrows(IllegalStateException::class.java) {
                fixture.controller.start(startCommand(), CONFIG_A)
            }
            val evidence = fixture.controller.snapshot()
            assertEquals(2L, evidence.resourceRevision)
            assertFalse(evidence.networkMonitorRunning)
            assertFalse(evidence.networkReady)
            assertFalse(evidence.tunOpen)
            assertNull(evidence.requireCompleteOwner())
        }
    }

    @Test
    fun `missing Mihomo DNS listener cannot prove a complete owner`() {
        val missingListener = Fixture(networkHasListener = false)

        assertThrows(IllegalStateException::class.java) {
            missingListener.controller.start(startCommand(), CONFIG_A)
        }
        assertFalse(missingListener.controller.snapshot().networkReady)
        assertFalse(missingListener.controller.snapshot().tunOpen)
        assertNull(missingListener.controller.snapshot().requireCompleteOwner())
    }

    @Test
    fun `historical handoff booleans without a current physical network cannot prove an owner`() {
        val missingNetwork = Fixture(networkHasNetwork = false)

        val failure = assertThrows(IllegalStateException::class.java) {
            missingNetwork.controller.start(startCommand(), CONFIG_A)
        }

        assertTrue(failure.message.orEmpty().contains("route_ready=false"))
        assertFalse(missingNetwork.controller.snapshot().networkReady)
        assertFalse(missingNetwork.controller.snapshot().tunOpen)
        assertNull(missingNetwork.controller.snapshot().requireCompleteOwner())
    }

    @Test
    fun `listener registration without successful Mihomo network handoff cannot prove a complete owner`() {
        val missingHandoff = Fixture(networkHandoffReady = false)

        val failure = assertThrows(IllegalStateException::class.java) {
            missingHandoff.controller.start(startCommand(), CONFIG_A)
        }
        assertTrue(failure.message.orEmpty().contains("route_ready=false"))
        val evidence = missingHandoff.controller.snapshot()
        assertFalse(evidence.networkMonitorRunning)
        assertFalse(evidence.networkReady)
        assertFalse(evidence.tunOpen)
        assertNull(evidence.requireCompleteOwner())
    }

    @Test
    fun `native start waits for a transient attached-network replacement before publishing owner`() {
        val fixture = Fixture(
            networkHandoffReady = false,
            networkHandoffReadyAfterWait = true,
            networkHandoffTransientAttached = true,
        )

        fixture.controller.start(startCommand(), CONFIG_A)

        assertEquals(1, fixture.networkWaitCalls)
        assertEquals(listOf(40_000L), fixture.networkWaitTimeouts)
        assertEquals(OWNER_A, fixture.controller.snapshot().requireCompleteOwner())
        fixture.controller.release(OWNER_A)
    }

    @Test
    fun `invalid network generation cannot prove a complete owner`() {
        val fixture = Fixture(networkGeneration = 0)

        assertThrows(IllegalStateException::class.java) {
            fixture.controller.start(startCommand(), CONFIG_A)
        }
        val evidence = fixture.controller.snapshot()
        assertFalse(evidence.networkReady)
        assertFalse(evidence.tunOpen)
        assertNull(evidence.requireCompleteOwner())
    }

    @Test
    fun `abandon failure still publishes a new stable even fail-closed revision`() {
        val fixture = Fixture(abandonFails = true)
        fixture.controller.start(startCommand(), CONFIG_A)

        assertThrows(IllegalStateException::class.java, fixture.controller::abandon)

        val evidence = fixture.controller.snapshot()
        assertEquals(4L, evidence.resourceRevision)
        assertEquals(0L, evidence.resourceRevision % 2L)
        assertTrue(evidence.commandServerActive)
        assertTrue(evidence.tunOpen)
        assertEquals(OWNER_A, evidence.declaredOwner)
        assertThrows(IllegalStateException::class.java, evidence::requireCompleteOwner)
    }

    @Test
    fun `abandon return without physical release retains exact owner and fails closed`() {
        val fixture = Fixture(abandonLeavesResources = true)
        fixture.controller.start(startCommand(), CONFIG_A)

        val failure = assertThrows(IllegalStateException::class.java, fixture.controller::abandon)

        assertTrue(failure.message.orEmpty().contains("physical runtime resources active"))
        val evidence = fixture.controller.snapshot()
        assertEquals(4L, evidence.resourceRevision)
        assertEquals(OWNER_A, evidence.declaredOwner)
        assertThrows(IllegalStateException::class.java, evidence::requireCompleteOwner)
    }

    private class Fixture(
        private val monitorStartSucceeds: Boolean = true,
        private val replacementMonitorStartSucceeds: Boolean = true,
        private val monitorStopSucceeds: Boolean = true,
        private val monitorStopFailuresBeforeSuccess: Int = 0,
        private val monitorStopDetachesOnFailure: Boolean = true,
        private val commandStopSucceeds: Boolean = true,
        private val commandStopDetachesOnFailure: Boolean = false,
        private val tunCloseSucceeds: Boolean = true,
        private val tunCloseDetachesOnFailure: Boolean = false,
        private val tunCloseLeavesPendingGeneration: Boolean = false,
        private val tunCloseFailuresBeforeSuccess: Int = 0,
        private val tunCloseLeavesClosingReceipt: Boolean = false,
        private val initialTunClosingReceipt: Boolean = false,
        private val networkGeneration: Long = 1,
        private val networkRegistrationPendingOrActive: Boolean = true,
        private val networkRegistrationConfirmed: Boolean = true,
        private val networkHasNetwork: Boolean = true,
        private val networkHasListener: Boolean = true,
        private val networkHandoffReady: Boolean = true,
        private val networkHandoffReadyAfterWait: Boolean? = null,
        private val networkHandoffTransientAttached: Boolean = false,
        private val abandonFails: Boolean = false,
        private val abandonLeavesResources: Boolean = false,
        private val reloadFails: Boolean = false,
        private val restartForApplicationSelection: Boolean = false,
        private val sourceAwareStart: Boolean = false,
    ) {
        val events = mutableListOf<String>()
        val decodedScopes = mutableListOf<String>()
        val preparedScopes = mutableListOf<AndroidAppVpnScope>()
        var startedContext: AndroidPrestackObservationContext? = null
        val monitorRequests = mutableListOf<AndroidRuntimeMonitorRequest>()
        var abandons = 0
        private val handle = object : AndroidEngineRuntimeHandle {
            override fun start(config: String) = Unit
            override fun reload(config: String, profileID: String?) = Unit
            override fun close() = Unit
        }
        private var currentHandle: AndroidEngineRuntimeHandle? = null
        private var currentMonitor: AndroidRuntimeMonitorLease? = null
        private var tun =
            if (initialTunClosingReceipt) {
                AndroidVpnTunResourceSnapshot(
                    open = false,
                    owner = null,
                    selfExcluded = false,
                    lastTunGeneration = 1L,
                    closingOwner = REF,
                    closingTunGeneration = 1L,
                )
            } else {
                AndroidVpnTunResourceSnapshot(false, null, false)
            }
        private var network = false
        private var nextMonitor = 0L
        private var monitorStartCalls = 0
        private var monitorStopCalls = 0
        private var tunCloseCalls = 0
        private var operationRef: AndroidTunnelSessionRef? = null
        private var networkRecoveredAfterWait = false
        var waitingForNetwork = false
        var networkSnapshotCalls = 0
        var networkWaitCalls = 0
        val networkWaitTimeouts = mutableListOf<Long>()

        @Volatile
        var beforeTunSnapshot: (() -> Unit)? = null

        @Volatile
        var duringTunOperation: (() -> Unit)? = null

        val controller = AndroidPlatformVpnServiceResourceController(
            readArtifactAppScope = { config -> decodedScopes += config; AndroidAppVpnScope() },
            prepareAppScope = preparedScopes::add,
            requiresTunRestart = { restartForApplicationSelection },
            startCommandServer = { config, _ ->
                events += "command:start:$config"
                currentHandle = handle
                network = true
                tun = AndroidVpnTunResourceSnapshot(
                    open = true,
                    owner = checkNotNull(operationRef),
                    selfExcluded = false,
                    tunGeneration = 1L,
                    lastTunGeneration = 1L,
                )
                handle
            },
            startCommandServerWithObservation = if (!sourceAwareStart) null else { config, context, _, _ ->
                events += "source-aware-start"
                startedContext = requireNotNull(context)
                events += "command:start:$config"
                currentHandle = handle
                network = true
                tun = AndroidVpnTunResourceSnapshot(open = true, owner = checkNotNull(operationRef), selfExcluded = false,
                    tunGeneration = 1L, lastTunGeneration = 1L)
                handle
            },
            reloadCommandServer = { config, _ ->
                events += "command:reload:$config"
                if (reloadFails) error("injected reload failure")
            },
            currentCommandServer = { currentHandle },
            stopCommandServer = { expected ->
                events += "command:stop"
                val owned = expected === currentHandle
                if (owned && (commandStopSucceeds || commandStopDetachesOnFailure)) {
                    currentHandle = null
                    network = false
                }
                owned && commandStopSucceeds
            },
            startRuntimeMonitor = { request ->
                monitorRequests += request
                events += "monitor:start:${request.sessionRef?.generation}"
                monitorStartCalls += 1
                if (
                    !monitorStartSucceeds ||
                    (monitorStartCalls > 1 && !replacementMonitorStartSucceeds)
                ) {
                    null
                } else {
                    nextMonitor += 1
                    AndroidRuntimeMonitorLease(nextMonitor, request.sessionRef).also {
                        currentMonitor = it
                    }
                }
            },
            isRuntimeMonitorCurrent = { it == currentMonitor },
            stopRuntimeMonitor = { expected ->
                events += "monitor:stop"
                monitorStopCalls += 1
                val owned = expected == currentMonitor
                val succeeded =
                    owned &&
                        monitorStopSucceeds &&
                        monitorStopCalls > monitorStopFailuresBeforeSuccess
                if (owned && (succeeded || monitorStopDetachesOnFailure)) {
                    currentMonitor = null
                }
                succeeded
            },
            claimTunOwner = { ref ->
                events += "tun:claim:${ref.generation}"
                if (tun.open) tun = tun.copy(owner = ref)
            },
            closeTunOwner = { ref ->
                events += "tun:close"
                tunCloseCalls += 1
                val owned = tun.open && tun.owner == ref
                val injectedFailure =
                    owned && tunCloseCalls <= tunCloseFailuresBeforeSuccess
                val closed = owned && tunCloseSucceeds && !injectedFailure
                when {
                    injectedFailure -> {
                        tun = tun.copy(
                            closingOwner = ref,
                            closingTunGeneration = tun.tunGeneration,
                            closeAttemptInProgress = false,
                        )
                    }
                    owned && closed && tunCloseLeavesClosingReceipt -> {
                        tun = AndroidVpnTunResourceSnapshot(
                            open = false,
                            owner = null,
                            selfExcluded = false,
                            lastTunGeneration = 1L,
                            closingOwner = ref,
                            closingTunGeneration = tun.tunGeneration,
                        )
                    }
                    owned && (closed || tunCloseDetachesOnFailure) -> {
                        tun = AndroidVpnTunResourceSnapshot(
                            open = false,
                            owner = null,
                            selfExcluded = false,
                            lastTunGeneration = 1L,
                            pendingTunGeneration =
                                if (closed && tunCloseLeavesPendingGeneration) 2L else null,
                        )
                    }
                }
                closed
            },
            tunSnapshot = {
                beforeTunSnapshot?.invoke()
                tun
            },
            networkMonitorState = {
                networkSnapshotCalls += 1
                physicalRouteSnapshot(
                    active = network,
                    monitorGeneration = networkGeneration,
                    registrationActive =
                        networkRegistrationPendingOrActive && networkRegistrationConfirmed,
                    routeReady =
                        networkHasNetwork &&
                            networkHasListener &&
                            (networkHandoffReady || networkRecoveredAfterWait),
                    transientAttached = networkHandoffTransientAttached || waitingForNetwork,
                ).let { snapshot ->
                    if (waitingForNetwork && network) {
                        snapshot.copy(ready = false, waitingForNetwork = true)
                    } else {
                        snapshot
                    }
                }
            },
            awaitNetworkMonitorReady = { timeoutMs ->
                networkWaitCalls += 1
                networkWaitTimeouts += timeoutMs
                networkRecoveredAfterWait = networkHandoffReadyAfterWait == true
                physicalRouteSnapshot(
                    active = network,
                    monitorGeneration = networkGeneration,
                    registrationActive =
                        networkRegistrationPendingOrActive && networkRegistrationConfirmed,
                    routeReady =
                        networkHasNetwork &&
                            networkHasListener &&
                            (networkHandoffReadyAfterWait ?: networkHandoffReady),
                )
            },
            abandonAll = {
                abandons += 1
                if (abandonFails) error("injected abandon failure")
                if (!abandonLeavesResources) {
                    currentHandle = null
                    currentMonitor = null
                    tun = AndroidVpnTunResourceSnapshot(false, null, false)
                    network = false
                }
            },
            beginTunOperation = { ref ->
                operationRef = ref
                duringTunOperation?.invoke()
            },
            endTunOperation = { ref -> if (operationRef == ref) operationRef = null },
        )
    }

    private class ReloadMonitorRaceFixture {
        val events = mutableListOf<String>()
        val failures = mutableListOf<AndroidRuntimeMonitorFailure>()
        val monitors = mutableListOf<RaceMonitor>()
        var commandCloseCalls = 0
            private set

        private var currentHandle: AndroidEngineRuntimeHandle? = null
        private var currentMonitorLease: AndroidRuntimeMonitorLease? = null
        private var tun = AndroidVpnTunResourceSnapshot(false, null, false)
        private var network = false
        private val handle = object : AndroidEngineRuntimeHandle {
            override fun start(config: String) = Unit
            override fun reload(config: String, profileID: String?) = Unit
            override fun close() {
                commandCloseCalls += 1
            }
        }

        val monitorCoordinator: AndroidRuntimeMonitorCoordinator
        val controller: AndroidPlatformVpnServiceResourceController

        init {
            monitorCoordinator = AndroidRuntimeMonitorCoordinator(
                createMonitor = { _, callbacks ->
                    RaceMonitor(monitors.size + 1, callbacks, events).also(monitors::add)
                },
                onConnectionFailed = { failure ->
                    failures += failure
                    if (monitorCoordinator.claimFailureAndStop(failure.lease) != null) {
                        currentHandle?.close()
                        currentHandle = null
                        network = false
                    }
                },
            )
            controller = AndroidPlatformVpnServiceResourceController(
                readArtifactAppScope = { AndroidAppVpnScope() },
                startCommandServer = { config, _ ->
                    events += "command:start:$config"
                    currentHandle = handle
                    network = true
                    handle
                },
                reloadCommandServer = { config, _ ->
                    events += "command:reload:$config"
                    monitors.first().emitConnectionFailed("old connections stream recv: EOF")
                },
                currentCommandServer = { currentHandle },
                stopCommandServer = { expected ->
                    if (expected !== currentHandle) {
                        false
                    } else {
                        currentHandle = null
                        network = false
                        true
                    }
                },
                startRuntimeMonitor = { request ->
                    monitorCoordinator.startOrReplace(request).also { lease ->
                        currentMonitorLease = lease
                    }
                },
                isRuntimeMonitorCurrent = monitorCoordinator::isCurrentActive,
                stopRuntimeMonitor = { lease ->
                    monitorCoordinator.stopExact(lease).also { stopped ->
                        if (stopped && currentMonitorLease == lease) {
                            currentMonitorLease = null
                        }
                    } && !monitorCoordinator.isCurrent(lease)
                },
                claimTunOwner = { ref ->
                    events += "tun:claim:${ref.generation}"
                    tun = AndroidVpnTunResourceSnapshot(
                        open = true,
                        owner = ref,
                        selfExcluded = false,
                        tunGeneration = 1L,
                        lastTunGeneration = 1L,
                    )
                },
                closeTunOwner = { ref ->
                    (tun.open && tun.owner == ref).also { closed ->
                        if (closed) tun = AndroidVpnTunResourceSnapshot(false, null, false)
                    }
                },
                tunSnapshot = { tun },
                networkMonitorState = {
                    physicalRouteSnapshot(active = network)
                },
                abandonAll = {
                    currentHandle = null
                    monitorCoordinator.stop()
                    tun = AndroidVpnTunResourceSnapshot(false, null, false)
                    network = false
                },
            )
        }

        fun monitorCoordinatorLease(): AndroidRuntimeMonitorLease =
            requireNotNull(currentMonitorLease)

        inner class RaceMonitor(
            private val id: Int,
            private val callbacks: AndroidRuntimeMonitorCallbacks,
            private val eventSink: MutableList<String>,
        ) : AndroidRuntimeMonitorHandle {
            override var active: Boolean = false
                private set

            override fun start() {
                active = true
                eventSink += "monitor-$id:start"
            }

            override fun stop() {
                active = false
                eventSink += "monitor-$id:stop"
                callbacks.onConnectionFailed("stopped monitor connections stream recv: EOF")
            }

            fun emitConnectionFailed(message: String) {
                callbacks.onConnectionFailed(message)
            }
        }
    }

    private fun startCommand() = AndroidPlatformVpnServiceNativeCommand.Start(
        OWNER_A,
        ARTIFACT_A,
        "profile-a",
        7890,
    )

    private fun reloadCommand() = AndroidPlatformVpnServiceNativeCommand.Reload(
        OWNER_A,
        ARTIFACT_A,
        OWNER_B,
        ARTIFACT_B,
        "profile-a",
        7890,
    )

    private fun rollbackCommand() = AndroidPlatformVpnServiceNativeCommand.Rollback(
        OWNER_B,
        ARTIFACT_B,
        OWNER_A,
        ARTIFACT_A,
        "profile-a",
        7890,
    )

    private companion object {
        const val NOW = 55_000_000L
        const val CONFIG_A = "{\"resource\":1}"
        const val CONFIG_B = "{\"resource\":2}"
        val REF = AndroidTunnelSessionRef("3".repeat(64), 7)
        val CURSOR_A = AndroidTunnelSessionCursor(REF, 1, NOW)
        val CURSOR_B = AndroidTunnelSessionCursor(REF, 2, NOW + 1)
        val DESCRIPTOR_A = descriptor(CONFIG_A, 1)
        val DESCRIPTOR_B = descriptor(CONFIG_B, 2)
        val OWNER_A = AndroidTunnelArtifactOwner(CURSOR_A, DESCRIPTOR_A)
        val OWNER_B = AndroidTunnelArtifactOwner(CURSOR_B, DESCRIPTOR_B)
        val ARTIFACT_A = AndroidPlatformNativeArtifact(
            DESCRIPTOR_A,
            CONFIG_A.toByteArray(StandardCharsets.UTF_8),
        )
        val ARTIFACT_B = AndroidPlatformNativeArtifact(
            DESCRIPTOR_B,
            CONFIG_B.toByteArray(StandardCharsets.UTF_8),
        )

        fun descriptor(config: String, generation: Long): AndroidTunnelArtifactDescriptor {
            val bytes = config.toByteArray(StandardCharsets.UTF_8)
            val hash = MessageDigest.getInstance("SHA-256")
                .digest(bytes)
                .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) }
            return AndroidTunnelArtifactDescriptor(
                AndroidTunnelArtifactContentIdentity(hash, bytes.size.toLong()),
                AndroidTunnelArtifactProvenance(
                    AndroidCoreStateVersion("s1:${"b".repeat(32)}", generation),
                    smartRouting = generation > 1,
                ),
            )
        }
    }
}

private fun physicalRouteSnapshot(
    active: Boolean,
    monitorGeneration: Long = 1L,
    registrationActive: Boolean = true,
    routeReady: Boolean = true,
    transientAttached: Boolean = false,
): AndroidVpnPhysicalUnderlayRuntimeSnapshot {
    val ready = active && registrationActive && routeReady && monitorGeneration > 0L
    return AndroidVpnPhysicalUnderlayRuntimeSnapshot(
        running = active && registrationActive,
        ready = ready,
        physicalEpoch = if (active) {
            AndroidVpnPhysicalEpoch(serviceGeneration = 1L, tunGeneration = 1L)
        } else {
            null
        },
        monitorGeneration = monitorGeneration,
        coordinatorPhase = when {
            ready -> AndroidPhysicalUnderlayCoordinatorPhase.ATTACHED
            active && transientAttached -> AndroidPhysicalUnderlayCoordinatorPhase.ATTACHED
            active -> AndroidPhysicalUnderlayCoordinatorPhase.FAILED
            else -> AndroidPhysicalUnderlayCoordinatorPhase.STOPPED
        },
        transactionStateRevision = if (ready) 2L else null,
        networkRevision = if (ready) 1L else null,
        commitRevision = if (ready) 1L else null,
        routeGateGeneration = if (ready) 1L else null,
        networkHandle = if (ready) 101L else null,
        dnsServers = if (ready) listOf("192.0.2.53") else emptyList(),
        failureStage = null,
        failureKind = null,
        failureDetail = null,
    )
}
