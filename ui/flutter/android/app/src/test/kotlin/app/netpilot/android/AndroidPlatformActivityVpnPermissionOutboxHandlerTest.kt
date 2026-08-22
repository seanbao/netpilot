package app.netpilot.android

import java.security.MessageDigest
import java.util.concurrent.CompletableFuture
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicReference
import kotlin.concurrent.thread
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidPlatformActivityVpnPermissionOutboxHandlerTest {
    @Test
    fun `Registry owner forbids Activity attach until complete composition publication`() {
        val scenario = scenario()
        val store = FakeStore(scenario.authority)
        val repository = AndroidPlatformStateRepository(store)
        val clock = MutableClock(NOW + 10)
        val broker = AndroidActivityVpnPermissionBroker(repository, clock::now)
        val registry = AndroidPlatformActivityVpnPermissionAttachmentRegistry(
            broker = broker,
            settlementWorker = AndroidPlatformVpnPermissionResultSettlementWorker(
                repository,
                RecordingScheduler(),
            ),
            clock = clock::now,
        )
        val owner = AndroidPlatformActivityVpnPermissionAttachmentRegistryOwner()
        val handler = AndroidPlatformActivityVpnPermissionOutboxHandler(registry)

        assertFalse(handler.isReady())
        assertThrows(AndroidPlatformActivityVpnPermissionHandlerException::class.java) {
            registry.attach(RecordingLauncher())
        }
        owner.stage(registry)
        assertThrows(AndroidPlatformActivityVpnPermissionHandlerException::class.java) {
            owner.requirePublished()
        }
        assertThrows(AndroidPlatformActivityVpnPermissionHandlerException::class.java) {
            registry.attach(RecordingLauncher())
        }

        assertTrue(owner.publish() === registry)
        assertTrue(owner.requirePublished() === registry)
        val attachment = owner.requirePublished().attach(RecordingLauncher())
        assertTrue(handler.isReady())
        assertTrue(attachment.detach())
    }

    @Test
    fun `Registry owner rejects duplicate publication and abort invalidates an attachment`() {
        val fixture = fixture()

        assertThrows(AndroidPlatformActivityVpnPermissionHandlerException::class.java) {
            fixture.owner.stage(fixture.registry)
        }
        assertThrows(AndroidPlatformActivityVpnPermissionHandlerException::class.java) {
            fixture.owner.publish()
        }
        val attachment = fixture.registry.attach(RecordingLauncher())
        fixture.owner.abort()

        assertFalse(fixture.handler.isReady())
        assertEquals(
            AndroidPlatformActivityVpnPermissionResumeResult.StaleAttachment,
            attachment.resume(),
        )
        assertThrows(AndroidPlatformActivityVpnPermissionHandlerException::class.java) {
            fixture.owner.requirePublished()
        }
        assertThrows(AndroidPlatformActivityVpnPermissionHandlerException::class.java) {
            fixture.owner.abort()
        }
    }

    @Test
    fun `handler readiness follows only the current Activity attachment generation`() {
        val fixture = fixture()
        val old = fixture.registry.attach(RecordingLauncher())

        assertTrue(fixture.handler.isReady())
        val current = fixture.registry.attach(RecordingLauncher())
        assertFalse(old.deactivate())
        assertFalse(old.detach())
        assertEquals(
            AndroidPlatformActivityVpnPermissionResumeResult.StaleAttachment,
            old.resume(),
        )
        assertEquals(
            AndroidPlatformActivityVpnPermissionCallbackResult.StaleAttachment,
            old.captureCallback(REQUEST_CODE, true),
        )
        assertTrue(current.detach())
        assertFalse(fixture.handler.isReady())
    }

    @Test
    fun `staged Activity can recover callbacks but cannot launch until activated`() {
        val fixture = fixture()
        val launcher = RecordingLauncher()
        val staged = fixture.registry.stageAttachment(launcher)

        assertFalse(fixture.handler.isReady())
        assertThrows(AndroidPlatformActivityVpnPermissionHandlerException::class.java) {
            fixture.handler.handle(fixture.claim, NOW + 10)
        }
        assertTrue(launcher.requests.isEmpty())

        assertEquals(
            AndroidPlatformActivityVpnPermissionActivationResult.Activated,
            staged.activate(),
        )
        assertEquals(
            AndroidPlatformActivityVpnPermissionActivationResult.AlreadyActive,
            staged.activate(),
        )
        assertTrue(fixture.handler.isReady())
        assertTrue(staged.deactivate())
        assertFalse(fixture.handler.isReady())
        assertEquals(
            AndroidPlatformActivityVpnPermissionActivationResult.Activated,
            staged.activate(),
        )
        assertTrue(fixture.handler.isReady())

        fixture.handler.handle(fixture.claim, NOW + 11)
        assertEquals(1, launcher.requests.size)
        assertTrue(staged.detach())
        assertEquals(
            AndroidPlatformActivityVpnPermissionActivationResult.StaleAttachment,
            staged.activate(),
        )
    }

    @Test
    fun `staged replacement captures an already launched callback before activation`() {
        val fixture = fixture()
        val firstLauncher = RecordingLauncher()
        val first = fixture.registry.attach(firstLauncher)
        fixture.handler.handle(fixture.claim, NOW + 10)
        assertTrue(first.detach())

        val replacementLauncher = RecordingLauncher()
        val replacement = fixture.registry.stageAttachment(replacementLauncher)
        val resumed = replacement.resume()

        assertTrue(
            resumed is AndroidPlatformActivityVpnPermissionResumeResult.AwaitingCallback,
        )
        assertFalse(fixture.handler.isReady())
        val callback = replacement.captureCallback(REQUEST_CODE, granted = true)
        assertTrue(callback is AndroidPlatformActivityVpnPermissionCallbackResult.Settled)
        assertTrue(replacementLauncher.requests.isEmpty())
        assertFalse(fixture.handler.isReady())
    }

    @Test
    fun `handle launches the exact Broker request through a correlation-only port once`() {
        val fixture = fixture()
        val launcher = RecordingLauncher()
        fixture.registry.attach(launcher)

        fixture.handler.handle(fixture.claim, NOW + 10)
        fixture.handler.handle(fixture.claim, NOW + 11)

        assertEquals(1, launcher.requests.size)
        val request = launcher.requests.single()
        assertEquals(REQUEST_CODE, request.requestCode)
        assertEquals(requireNotNull(fixture.claim.desiredSession).ref, request.sessionRef)
        assertEquals(REQUESTED_AT, request.requestedAt)
        val launchMethod = AndroidActivityVpnPermissionLauncher::class.java.declaredMethods
            .single { method -> method.name == "launch" }
        assertEquals(
            listOf(AndroidActivityVpnPermissionLaunchRequest::class.java),
            launchMethod.parameterTypes.toList(),
        )
        val requestFields = AndroidActivityVpnPermissionLaunchRequest::class.java
            .declaredFields
            .map { field -> field.name }
            .toSet()
        assertFalse("claim" in requestFields)
        assertFalse("authority" in requestFields)
        assertFalse("command" in requestFields)
        assertFalse("config" in requestFields)
        assertFalse("artifact" in requestFields)
    }

    @Test
    fun `new attachment owns launch admission and stale generations cannot launch or callback`() {
        val fixture = fixture()
        val staleLauncher = RecordingLauncher()
        val stale = fixture.registry.attach(staleLauncher)
        val currentLauncher = RecordingLauncher()
        val current = fixture.registry.attach(currentLauncher)

        fixture.handler.handle(fixture.claim, NOW + 10)

        assertTrue(staleLauncher.requests.isEmpty())
        assertEquals(1, currentLauncher.requests.size)
        assertEquals(
            AndroidPlatformActivityVpnPermissionCallbackResult.StaleAttachment,
            stale.captureCallback(REQUEST_CODE, true),
        )
        assertEquals(
            AndroidPlatformActivityVpnPermissionCallbackResult.StaleAttachment,
            stale.captureObservedPermission(
                request = currentLauncher.requests.single(),
                granted = true,
            ),
        )
        assertTrue(
            current.captureCallback(REQUEST_CODE, true) is
                AndroidPlatformActivityVpnPermissionCallbackResult.Settled,
        )
    }

    @Test
    fun `Activity recreation adopts an in-flight request without launching twice`() {
        val fixture = fixture()
        val firstLauncher = RecordingLauncher()
        val first = fixture.registry.attach(firstLauncher)
        fixture.handler.handle(fixture.claim, NOW + 10)
        assertTrue(first.detach())
        val replacementLauncher = RecordingLauncher()
        val replacement = fixture.registry.attach(replacementLauncher)

        val resumed = replacement.resume()

        assertTrue(resumed is AndroidPlatformActivityVpnPermissionResumeResult.AwaitingCallback)
        assertFalse(
            (resumed as AndroidPlatformActivityVpnPermissionResumeResult.AwaitingCallback)
                .adoptedFromDurableScan,
        )
        assertEquals(1, firstLauncher.requests.size)
        assertTrue(replacementLauncher.requests.isEmpty())
        assertTrue(
            replacement.captureCallback(REQUEST_CODE, true) is
                AndroidPlatformActivityVpnPermissionCallbackResult.Settled,
        )
    }

    @Test
    fun `Activity recreation recovers granted observation after callback loss`() {
        val fixture = fixture()
        val firstLauncher = RecordingLauncher()
        val first = fixture.registry.attach(firstLauncher)
        fixture.handler.handle(fixture.claim, NOW + 10)
        assertTrue(first.detach())
        val replacementLauncher = RecordingLauncher()
        val replacement = fixture.registry.attach(replacementLauncher)
        val awaiting = replacement.resume() as
            AndroidPlatformActivityVpnPermissionResumeResult.AwaitingCallback

        val recovered = replacement.captureObservedPermission(
            request = awaiting.request,
            granted = true,
        )

        val settled = recovered as AndroidPlatformActivityVpnPermissionCallbackResult.Settled
        assertEquals(AndroidPlatformVpnPermissionSettlementDecision.Granted, settled.decision())
        assertEquals(AndroidTunnelSessionPhase.Active, fixture.store.current.tunnelSession?.phase)
        assertTrue(fixture.store.current.permissionRequests.isEmpty())
        assertTrue(replacementLauncher.requests.isEmpty())
        assertEquals(1, fixture.scheduler.tickets.size)
    }

    @Test
    fun `confirmed denied observation settles exact rebuilt Activity request`() {
        val fixture = fixture()
        val first = fixture.registry.attach(RecordingLauncher())
        fixture.handler.handle(fixture.claim, NOW + 10)
        assertTrue(first.detach())
        val replacement = fixture.registry.attach(RecordingLauncher())
        val awaiting = replacement.resume() as
            AndroidPlatformActivityVpnPermissionResumeResult.AwaitingCallback

        val recovered = replacement.captureObservedPermission(
            request = awaiting.request,
            granted = false,
        )

        val settled = recovered as AndroidPlatformActivityVpnPermissionCallbackResult.Settled
        assertEquals(
            AndroidPlatformVpnPermissionSettlementDecision.DeniedOrCancelled,
            settled.decision(),
        )
        assertEquals(AndroidTunnelSessionPhase.Stopped, fixture.store.current.tunnelSession?.phase)
        assertTrue(fixture.store.current.permissionRequests.isEmpty())
        assertTrue(fixture.scheduler.tickets.isEmpty())
    }

    @Test
    fun `first rebuilt Activity foreground observation automatically settles lost granted callback`() {
        val fixture = fixture()
        val originalLauncher = RecordingLauncher()
        val original = fixture.registry.attach(originalLauncher)
        fixture.handler.handle(fixture.claim, NOW + 10)
        assertTrue(original.detach())
        val replacementLauncher = RecordingLauncher()
        val callback = AtomicReference<AndroidPlatformActivityVpnPermissionCallbackResult?>()
        val settled = CountDownLatch(1)
        val observationHandoffs = AtomicInteger(0)
        val coordinator = AndroidPlatformActivityVpnPermissionLifecycleCoordinator(
            permissionRegistryLoader = {
                RawLifecyclePermissionRegistry(fixture.registry)
            },
            permissionObservationHandoff =
                AndroidPlatformActivityVpnPermissionObservationHandoff { action ->
                    observationHandoffs.incrementAndGet()
                    action()
                },
            reporter = AndroidPlatformActivityVpnPermissionLifecycleReporter { event ->
                val result =
                    (event as? AndroidPlatformActivityVpnPermissionLifecycleEvent.Callback)?.result
                if (result is AndroidPlatformActivityVpnPermissionCallbackResult.Settled) {
                    callback.set(result)
                    settled.countDown()
                }
            },
        )

        val generation = coordinator.created(
            launcher = replacementLauncher,
            permissionObserver = AndroidActivityVpnPermissionGrantObserver {
                AndroidActivityVpnPermissionGrantObservation.Granted
            },
        )
        coordinator.frameworkCreated(generation)
        // Production first proves the exact pending request, then performs one main-thread
        // VpnService.prepare observation instead of probing on every Activity resume.
        coordinator.resumed(generation)

        assertTrue(settled.await(2, TimeUnit.SECONDS))
        val result = callback.get() as AndroidPlatformActivityVpnPermissionCallbackResult.Settled
        assertEquals(AndroidPlatformVpnPermissionSettlementDecision.Granted, result.decision())
        assertEquals(AndroidTunnelSessionPhase.Active, fixture.store.current.tunnelSession?.phase)
        assertTrue(fixture.store.current.permissionRequests.isEmpty())
        assertEquals(1, originalLauncher.requests.size)
        assertTrue(replacementLauncher.requests.isEmpty())
        assertEquals(1, observationHandoffs.get())
        coordinator.destroyed(generation)
        coordinator.close()
    }

    @Test
    fun `idle Activity resume never crosses the Android VPN permission observation boundary`() {
        val fixture = fixture()
        stopPendingPermission(
            repository = fixture.repository,
            current = fixture.store.current,
            claim = fixture.claim,
            nowUnixMs = NOW + 20,
        )
        val idle = CountDownLatch(1)
        val observationHandoffs = AtomicInteger(0)
        val observations = AtomicInteger(0)
        val coordinator = AndroidPlatformActivityVpnPermissionLifecycleCoordinator(
            permissionRegistryLoader = {
                RawLifecyclePermissionRegistry(fixture.registry)
            },
            permissionObservationHandoff =
                AndroidPlatformActivityVpnPermissionObservationHandoff { action ->
                    observationHandoffs.incrementAndGet()
                    action()
                },
            reporter = AndroidPlatformActivityVpnPermissionLifecycleReporter { event ->
                if (
                    event is AndroidPlatformActivityVpnPermissionLifecycleEvent.Resume &&
                    event.result == AndroidPlatformActivityVpnPermissionResumeResult.Idle
                ) {
                    idle.countDown()
                }
            },
        )

        val generation = coordinator.created(
            launcher = RecordingLauncher(),
            permissionObserver = AndroidActivityVpnPermissionGrantObserver {
                observations.incrementAndGet()
                AndroidActivityVpnPermissionGrantObservation.PermissionRequired
            },
        )
        coordinator.frameworkCreated(generation)
        coordinator.resumed(generation)

        assertTrue(idle.await(2, TimeUnit.SECONDS))
        assertEquals(0, observationHandoffs.get())
        assertEquals(0, observations.get())
        coordinator.destroyed(generation)
        coordinator.close()
    }

    @Test
    fun `rebuilt Activity permission still required waits for a real denied callback`() {
        val fixture = fixture()
        val originalLauncher = RecordingLauncher()
        val original = fixture.registry.attach(originalLauncher)
        fixture.handler.handle(fixture.claim, NOW + 10)
        assertTrue(original.detach())
        val replacementLauncher = RecordingLauncher()
        val pending = fixture.store.current
        val execution = QueuedPermissionExecution()
        val coordinator = AndroidPlatformActivityVpnPermissionLifecycleCoordinator(
            permissionRegistryLoader = {
                RawLifecyclePermissionRegistry(fixture.registry)
            },
            asyncOwner = AndroidActivityAsyncOwner("permission-rebuilt-denied-test", 10_000, 10_000,
                execution = execution),
        )

        val generation = coordinator.created(replacementLauncher)
        coordinator.frameworkCreated(generation)
        // Adopting the exact request is not evidence that the original dialog returned.
        coordinator.resumed(
            generation,
            AndroidActivityVpnPermissionGrantObservation.PermissionRequired,
        )
        execution.runAll()

        assertEquals(pending, fixture.store.current)
        assertEquals(0, fixture.store.permissionCalls)
        assertTrue(fixture.scheduler.tickets.isEmpty())
        assertEquals(
            AndroidPlatformActivityVpnPermissionCallbackAdmission.Buffered,
            coordinator.captureCallback(generation, REQUEST_CODE, granted = false),
        )
        execution.runAll()

        assertEquals(AndroidTunnelSessionPhase.Stopped, fixture.store.current.tunnelSession?.phase)
        assertTrue(fixture.store.current.permissionRequests.isEmpty())
        assertEquals(1, fixture.store.permissionCalls)
        assertEquals(1, originalLauncher.requests.size)
        assertTrue(replacementLauncher.requests.isEmpty())
        assertTrue(fixture.scheduler.tickets.isEmpty())
        coordinator.destroyed(generation)
        execution.runAll()
        coordinator.close()
    }

    @Test
    fun `durable scan adopts a process-recovered claim without an unsafe second launch`() {
        val fixture = fixture()
        val firstLauncher = RecordingLauncher()
        fixture.registry.attach(firstLauncher)
        fixture.handler.handle(fixture.claim, NOW + 10)
        val recoveredRegistry = fixture.newProcessRegistry()
        val recoveredLauncher = RecordingLauncher()
        val recovered = recoveredRegistry.attach(recoveredLauncher)

        val resumed = recovered.resume()

        assertTrue(resumed is AndroidPlatformActivityVpnPermissionResumeResult.AwaitingCallback)
        assertTrue(
            (resumed as AndroidPlatformActivityVpnPermissionResumeResult.AwaitingCallback)
                .adoptedFromDurableScan,
        )
        assertEquals(1, firstLauncher.requests.size)
        assertTrue(recoveredLauncher.requests.isEmpty())
        assertTrue(
            recovered.captureCallback(REQUEST_CODE, true) is
                AndroidPlatformActivityVpnPermissionCallbackResult.Settled,
        )
    }

    @Test
    fun `process-recovered request accepts an exact granted observation`() {
        val fixture = fixture()
        val firstLauncher = RecordingLauncher()
        fixture.registry.attach(firstLauncher)
        fixture.handler.handle(fixture.claim, NOW + 10)
        val recoveredRegistry = fixture.newProcessRegistry()
        val recoveredLauncher = RecordingLauncher()
        val recovered = recoveredRegistry.attach(recoveredLauncher)
        val awaiting = recovered.resume() as
            AndroidPlatformActivityVpnPermissionResumeResult.AwaitingCallback
        assertTrue(awaiting.adoptedFromDurableScan)

        val result = recovered.captureObservedPermission(
            request = awaiting.request,
            granted = true,
        )

        val settled = result as AndroidPlatformActivityVpnPermissionCallbackResult.Settled
        assertEquals(AndroidPlatformVpnPermissionSettlementDecision.Granted, settled.decision())
        assertEquals(AndroidTunnelSessionPhase.Active, fixture.store.current.tunnelSession?.phase)
        assertTrue(recoveredLauncher.requests.isEmpty())
    }

    @Test
    fun `process death with expired claim adopts pending framework callback without relaunch`() {
        val fixture = fixture()
        val firstLauncher = RecordingLauncher()
        fixture.registry.attach(firstLauncher)
        fixture.handler.handle(fixture.claim, NOW + 10)
        fixture.clock.value = LEASE_UNTIL + 1
        val recoveredRegistry = fixture.newProcessRegistry()
        val recoveredLauncher = RecordingLauncher()
        val recovered = recoveredRegistry.attach(recoveredLauncher)

        val resumed = recovered.resume()

        assertTrue(resumed is AndroidPlatformActivityVpnPermissionResumeResult.AwaitingCallback)
        assertTrue(
            (resumed as AndroidPlatformActivityVpnPermissionResumeResult.AwaitingCallback)
                .adoptedFromDurableScan,
        )
        assertEquals(1, firstLauncher.requests.size)
        assertTrue(recoveredLauncher.requests.isEmpty())

        val callback = recovered.captureCallback(REQUEST_CODE, granted = true)

        assertTrue(callback is AndroidPlatformActivityVpnPermissionCallbackResult.Settled)
        assertEquals(1, fixture.store.permissionCalls)
        assertEquals(2, fixture.store.authorityCommits)
        assertEquals(AndroidTunnelSessionPhase.Active, fixture.store.current.tunnelSession?.phase)
        assertEquals(1, fixture.scheduler.tickets.size)
    }

    @Test
    fun `process death with Unknown claim adopts pending framework callback without relaunch`() {
        val fixture = fixture()
        val firstLauncher = RecordingLauncher()
        fixture.registry.attach(firstLauncher)
        fixture.handler.handle(fixture.claim, NOW + 10)
        val unknownProof = AndroidHostCommandEffectProof(
            proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(
                fixture.claim,
                AndroidHostCommandEffectProofOutcome.Unknown,
            ),
            claim = fixture.claim,
            outcome = AndroidHostCommandEffectProofOutcome.Unknown,
            observedUnixMs = LEASE_UNTIL,
            externalWitnessID = "android:vpn-permission:lease-expired",
            detail = "permission Activity still owns the framework callback after process death",
        )
        val unknown = AndroidHostDurableAggregatePolicy.expireEffectToUnknown(
            aggregate = fixture.store.current.host,
            effectID = fixture.claim.effectID,
            proof = unknownProof,
            nowUnixMs = LEASE_UNTIL,
        )
        fixture.store.current = fixture.store.current.copy(
            host = unknown.next,
            dedupeFloorUnixMs = unknown.next.dedupeFloorUnixMs,
        )
        fixture.clock.value = LEASE_UNTIL + 1
        val recoveredRegistry = fixture.newProcessRegistry()
        val recoveredLauncher = RecordingLauncher()
        val recovered = recoveredRegistry.attach(recoveredLauncher)

        val resumed = recovered.resume()

        assertTrue(resumed is AndroidPlatformActivityVpnPermissionResumeResult.AwaitingCallback)
        assertTrue(
            (resumed as AndroidPlatformActivityVpnPermissionResumeResult.AwaitingCallback)
                .adoptedFromDurableScan,
        )
        assertEquals(1, firstLauncher.requests.size)
        assertTrue(recoveredLauncher.requests.isEmpty())

        val callback = recovered.captureCallback(REQUEST_CODE, granted = false)

        assertTrue(callback is AndroidPlatformActivityVpnPermissionCallbackResult.Settled)
        assertEquals(1, fixture.store.permissionCalls)
        assertEquals(1, fixture.store.authorityCommits)
        assertEquals(AndroidTunnelSessionPhase.Stopped, fixture.store.current.tunnelSession?.phase)
        assertTrue(fixture.scheduler.tickets.isEmpty())
    }

    @Test
    fun `durable scan settles an already captured callback without rewriting or relaunching it`() {
        val fixture = fixture()
        val firstLauncher = RecordingLauncher()
        fixture.registry.attach(firstLauncher)
        fixture.handler.handle(fixture.claim, NOW + 10)
        val request = firstLauncher.requests.single()
        assertTrue(
            fixture.broker.captureCallback(request, granted = true) is
                AndroidActivityVpnPermissionCaptureResult.Committed,
        )
        val recoveredRegistry = fixture.newRegistry()
        val recoveredLauncher = RecordingLauncher()
        val recovered = recoveredRegistry.attach(recoveredLauncher)

        val resumed = recovered.resume()

        assertTrue(resumed is AndroidPlatformActivityVpnPermissionResumeResult.Settled)
        assertEquals(1, fixture.store.permissionCalls)
        assertEquals(1, fixture.store.authorityCommits)
        assertTrue(recoveredLauncher.requests.isEmpty())
    }

    @Test
    fun `framework callback commits O1 result then settles the same exact claim`() {
        val fixture = fixture()
        val launcher = RecordingLauncher()
        val attachment = fixture.registry.attach(launcher)
        fixture.handler.handle(fixture.claim, NOW + 10)

        val result = attachment.captureCallback(REQUEST_CODE, granted = true)

        val settled = result as AndroidPlatformActivityVpnPermissionCallbackResult.Settled
        assertTrue(settled.capture is AndroidActivityVpnPermissionCaptureResult.Committed)
        assertEquals(AndroidPlatformVpnPermissionSettlementDecision.Granted, settled.decision())
        assertEquals(1, fixture.store.permissionCalls)
        assertEquals(1, fixture.store.authorityCommits)
        assertEquals(1, fixture.scheduler.tickets.size)
        assertEquals(
            AndroidHostCommandEffectKind.StartNativeTunnel,
            fixture.scheduler.tickets.single().kind,
        )
        assertTrue(fixture.store.current.permissionRequests.isEmpty())
    }

    @Test
    fun `already granted framework outcome is durably captured and settled without callback UI`() {
        val fixture = fixture()
        val launcher = RecordingLauncher(
            outcome = AndroidActivityVpnPermissionLaunchOutcome.PermissionAlreadyGranted,
        )
        fixture.registry.attach(launcher)

        fixture.handler.handle(fixture.claim, NOW + 10)

        assertEquals(1, launcher.requests.size)
        assertEquals(1, fixture.store.permissionCalls)
        assertEquals(1, fixture.store.authorityCommits)
        assertEquals(AndroidHostCommandEffectState.Succeeded, fixture.store.current.permissionEffect().state)
    }

    @Test
    fun `capture conflict performs no settlement and resume retries the retained one-shot result`() {
        val fixture = fixture()
        fixture.store.sameVersionPermissionConflicts = 1
        val attachment = fixture.registry.attach(RecordingLauncher())
        fixture.handler.handle(fixture.claim, NOW + 10)

        val conflict = attachment.captureCallback(REQUEST_CODE, granted = false)

        assertTrue(conflict is AndroidPlatformActivityVpnPermissionCallbackResult.CaptureConflict)
        assertEquals(1, fixture.store.permissionCalls)
        assertEquals(0, fixture.store.authorityCommits)

        val resumed = attachment.resume()

        assertTrue(resumed is AndroidPlatformActivityVpnPermissionResumeResult.Settled)
        assertEquals(2, fixture.store.permissionCalls)
        assertEquals(1, fixture.store.authorityCommits)
        assertEquals(AndroidHostCommandState.RejectedTerminal, fixture.store.current.command().state)
    }

    @Test
    fun `expired lease capture conflict retains the exact correlation and resume settles it`() {
        val fixture = fixture()
        fixture.store.sameVersionPermissionConflicts = 1
        val attachment = fixture.registry.attach(RecordingLauncher())
        fixture.handler.handle(fixture.claim, NOW + 10)
        fixture.clock.value = LEASE_UNTIL + 1

        val conflict = attachment.captureCallback(REQUEST_CODE, granted = true)

        assertTrue(conflict is AndroidPlatformActivityVpnPermissionCallbackResult.CaptureConflict)
        assertEquals(1, fixture.store.permissionCalls)
        assertEquals(0, fixture.store.authorityCommits)
        assertEquals(AndroidHostCommandEffectState.Claimed, fixture.store.current.permissionEffect().state)

        val resumed = attachment.resume()

        assertTrue(resumed is AndroidPlatformActivityVpnPermissionResumeResult.Settled)
        assertEquals(2, fixture.store.permissionCalls)
        assertEquals(2, fixture.store.authorityCommits)
        assertEquals(AndroidTunnelSessionPhase.Active, fixture.store.current.tunnelSession?.phase)
        assertEquals(1, fixture.scheduler.tickets.size)
    }

    @Test
    fun `callback capture rebases a concurrent Host advance and settles in the same invocation`() {
        val fixture = fixture()
        fixture.store.advancingPermissionConflicts = 1
        val attachment = fixture.registry.attach(RecordingLauncher())
        fixture.handler.handle(fixture.claim, NOW + 10)

        val result = attachment.captureCallback(REQUEST_CODE, granted = true)

        assertTrue(result is AndroidPlatformActivityVpnPermissionCallbackResult.Settled)
        assertEquals(2, fixture.store.permissionCalls)
        assertEquals(1, fixture.store.authorityCommits)
        assertEquals(AndroidTunnelSessionPhase.Active, fixture.store.current.tunnelSession?.phase)
    }

    @Test
    fun `callback Store exception is retained and resume safely replays capture then settlement`() {
        val fixture = fixture()
        fixture.store.permissionFailures = 1
        val attachment = fixture.registry.attach(RecordingLauncher())
        fixture.handler.handle(fixture.claim, NOW + 10)

        assertThrows(AndroidPlatformActivityVpnPermissionHandlerException::class.java) {
            attachment.captureCallback(REQUEST_CODE, granted = true)
        }
        assertEquals(1, fixture.store.permissionCalls)
        assertEquals(0, fixture.store.authorityCommits)

        assertTrue(attachment.resume() is AndroidPlatformActivityVpnPermissionResumeResult.Settled)
        assertEquals(2, fixture.store.permissionCalls)
        assertEquals(1, fixture.store.authorityCommits)
    }

    @Test
    fun `settlement CAS conflict converges in the callback invocation without rewriting callback row`() {
        val fixture = fixture()
        fixture.store.authorityConflicts = 1
        val attachment = fixture.registry.attach(RecordingLauncher())
        fixture.handler.handle(fixture.claim, NOW + 10)

        val result = attachment.captureCallback(REQUEST_CODE, granted = true)

        assertTrue(result is AndroidPlatformActivityVpnPermissionCallbackResult.Settled)
        assertEquals(1, fixture.store.permissionCalls)
        assertEquals(2, fixture.store.authorityCommitAttempts)
        assertEquals(1, fixture.store.authorityCommits)
        assertEquals(1, fixture.scheduler.tickets.size)
    }

    @Test
    fun `expired lease safely crosses Unknown and settles the durable callback`() {
        val fixture = fixture()
        val attachment = fixture.registry.attach(RecordingLauncher())
        fixture.handler.handle(fixture.claim, NOW + 10)
        fixture.clock.value = LEASE_UNTIL + 1

        val result = attachment.captureCallback(REQUEST_CODE, granted = true)

        assertTrue(result is AndroidPlatformActivityVpnPermissionCallbackResult.Settled)
        assertEquals(1, fixture.store.permissionCalls)
        assertEquals(2, fixture.store.authorityCommits)
        assertEquals(AndroidHostCommandEffectState.Succeeded, fixture.store.current.permissionEffect().state)
        assertEquals(AndroidTunnelSessionPhase.Active, fixture.store.current.tunnelSession?.phase)
        assertEquals(1, fixture.scheduler.tickets.size)
    }

    @Test
    fun `process recovery settles a durable callback retained on an Unknown claim`() {
        val fixture = fixture()
        val launcher = RecordingLauncher()
        fixture.registry.attach(launcher)
        fixture.handler.handle(fixture.claim, NOW + 10)
        val request = launcher.requests.single()
        assertTrue(
            fixture.broker.captureCallback(request, granted = true) is
                AndroidActivityVpnPermissionCaptureResult.Committed,
        )
        val unknownProof = AndroidHostCommandEffectProof(
            proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(
                fixture.claim,
                AndroidHostCommandEffectProofOutcome.Unknown,
            ),
            claim = fixture.claim,
            outcome = AndroidHostCommandEffectProofOutcome.Unknown,
            observedUnixMs = LEASE_UNTIL,
            externalWitnessID = "android:vpn-permission:lease-expired",
            detail = "VPN permission callback outlived its claim lease",
        )
        val unknown = AndroidHostDurableAggregatePolicy.expireEffectToUnknown(
            aggregate = fixture.store.current.host,
            effectID = fixture.claim.effectID,
            proof = unknownProof,
            nowUnixMs = LEASE_UNTIL,
        )
        fixture.store.current = fixture.store.current.copy(
            host = unknown.next,
            dedupeFloorUnixMs = unknown.next.dedupeFloorUnixMs,
        )
        fixture.clock.value = LEASE_UNTIL + 1
        val recoveredRegistry = fixture.newRegistry()
        val recoveredLauncher = RecordingLauncher()
        val recovered = recoveredRegistry.attach(recoveredLauncher)

        val result = recovered.resume()

        assertTrue(result is AndroidPlatformActivityVpnPermissionResumeResult.Settled)
        assertEquals(1, fixture.store.permissionCalls)
        assertEquals(1, fixture.store.authorityCommits)
        assertEquals(AndroidTunnelSessionPhase.Active, fixture.store.current.tunnelSession?.phase)
        assertTrue(recoveredLauncher.requests.isEmpty())
    }

    @Test
    fun `late callback after Stop retires stale binding and admits a new permission capability`() {
        val fixture = fixture()
        val launcher = RecordingLauncher()
        val attachment = fixture.registry.attach(launcher)
        fixture.handler.handle(fixture.claim, NOW + 10)
        stopPendingPermission(
            fixture.repository,
            fixture.store.current,
            fixture.claim,
            nowUnixMs = NOW + 20,
        )

        val late = attachment.captureCallback(REQUEST_CODE, granted = true)

        assertTrue(late is AndroidPlatformActivityVpnPermissionCallbackResult.CaptureConflict)
        assertEquals(AndroidTunnelSessionPhase.Stopped, fixture.store.current.tunnelSession?.phase)
        assertTrue(fixture.store.current.permissionRequests.isEmpty())
        assertTrue(fixture.scheduler.tickets.isEmpty())

        val replacement = startNextPendingPermission(
            repository = fixture.repository,
            current = fixture.store.current,
            commandNonce = 2,
            nowUnixMs = NOW + 30,
        )
        fixture.clock.value = NOW + 30
        fixture.handler.handle(replacement.claim, NOW + 30)

        assertEquals(2, launcher.requests.size)
        assertEquals(
            requireNotNull(replacement.claim.desiredSession).ref,
            launcher.requests.last().sessionRef,
        )
        assertEquals(AndroidTunnelSessionPhase.PendingPermission, fixture.store.current.tunnelSession?.phase)
        assertTrue(fixture.scheduler.tickets.isEmpty())
    }

    @Test
    fun `stale Activity callback after Stop cannot leave a binding that blocks the next Start`() {
        val fixture = fixture()
        val firstLauncher = RecordingLauncher()
        val firstAttachment = fixture.registry.attach(firstLauncher)
        fixture.handler.handle(fixture.claim, NOW + 10)
        stopPendingPermission(
            fixture.repository,
            fixture.store.current,
            fixture.claim,
            nowUnixMs = NOW + 20,
        )
        val replacementLauncher = RecordingLauncher()
        fixture.registry.attach(replacementLauncher)

        assertEquals(
            AndroidPlatformActivityVpnPermissionCallbackResult.StaleAttachment,
            firstAttachment.captureCallback(REQUEST_CODE, granted = false),
        )
        val replacement = startNextPendingPermission(
            repository = fixture.repository,
            current = fixture.store.current,
            commandNonce = 2,
            nowUnixMs = NOW + 30,
        )
        fixture.clock.value = NOW + 30

        fixture.handler.handle(replacement.claim, NOW + 30)

        assertEquals(1, firstLauncher.requests.size)
        assertEquals(1, replacementLauncher.requests.size)
        assertEquals(
            requireNotNull(replacement.claim.desiredSession).ref,
            replacementLauncher.requests.single().sessionRef,
        )
        assertEquals(
            AndroidTunnelSessionPhase.PendingPermission,
            fixture.store.current.tunnelSession?.phase,
        )
        assertTrue(fixture.scheduler.tickets.isEmpty())
    }

    @Test
    fun `observed grant racing Stop cannot revive the cancelled permission session`() {
        val fixture = fixture()
        val attachment = fixture.registry.attach(RecordingLauncher())
        fixture.handler.handle(fixture.claim, NOW + 10)
        val request = attachment.resume()
            .let { it as AndroidPlatformActivityVpnPermissionResumeResult.AwaitingCallback }
            .request
        stopPendingPermission(
            fixture.repository,
            fixture.store.current,
            fixture.claim,
            nowUnixMs = NOW + 20,
        )

        val observed = attachment.captureObservedPermission(request, granted = true)
        val staleCallback = attachment.captureCallback(REQUEST_CODE, granted = true)

        assertTrue(observed is AndroidPlatformActivityVpnPermissionCallbackResult.CaptureConflict)
        assertEquals(
            AndroidPlatformActivityVpnPermissionCallbackResult.IgnoredCompletedDuplicate,
            staleCallback,
        )
        assertEquals(AndroidTunnelSessionPhase.Stopped, fixture.store.current.tunnelSession?.phase)
        assertTrue(fixture.store.current.permissionRequests.isEmpty())
        assertTrue(fixture.scheduler.tickets.isEmpty())
    }

    @Test
    fun `completed duplicate callbacks never repeat capture settlement or successor wake`() {
        val fixture = fixture()
        val attachment = fixture.registry.attach(RecordingLauncher())
        fixture.handler.handle(fixture.claim, NOW + 10)
        assertTrue(
            attachment.captureCallback(REQUEST_CODE, granted = true) is
                AndroidPlatformActivityVpnPermissionCallbackResult.Settled,
        )

        assertEquals(
            AndroidPlatformActivityVpnPermissionCallbackResult.IgnoredCompletedDuplicate,
            attachment.captureCallback(REQUEST_CODE, granted = true),
        )
        assertEquals(
            AndroidPlatformActivityVpnPermissionCallbackResult.RejectedConflictingDuplicate,
            attachment.captureCallback(REQUEST_CODE, granted = false),
        )
        assertEquals(1, fixture.store.permissionCalls)
        assertEquals(1, fixture.store.authorityCommits)
        assertEquals(1, fixture.scheduler.tickets.size)
    }

    @Test
    fun `concurrent duplicate callback is deferred while the first owns durable capture`() {
        val fixture = fixture()
        val entered = CountDownLatch(1)
        val release = CountDownLatch(1)
        fixture.store.permissionEntered = entered
        fixture.store.permissionRelease = release
        val attachment = fixture.registry.attach(RecordingLauncher())
        fixture.handler.handle(fixture.claim, NOW + 10)
        val first = AtomicReference<AndroidPlatformActivityVpnPermissionCallbackResult>()
        val worker = thread(name = "permission-callback-test") {
            first.set(attachment.captureCallback(REQUEST_CODE, granted = true))
        }
        assertTrue(entered.await(5, TimeUnit.SECONDS))

        val duplicate = attachment.captureCallback(REQUEST_CODE, granted = true)

        assertEquals(AndroidPlatformActivityVpnPermissionCallbackResult.DeferredDuplicate, duplicate)
        release.countDown()
        worker.join(5_000)
        assertFalse(worker.isAlive)
        assertTrue(first.get() is AndroidPlatformActivityVpnPermissionCallbackResult.Settled)
        assertEquals(1, fixture.store.permissionCalls)
        assertEquals(1, fixture.store.authorityCommits)
    }

    @Test
    fun `launcher exception is outcome-uncertain and recreation waits instead of relaunching`() {
        val fixture = fixture()
        val failing = RecordingLauncher(failure = IllegalStateException("injected launch failure"))
        val first = fixture.registry.attach(failing)

        assertThrows(AndroidPlatformActivityVpnPermissionHandlerException::class.java) {
            fixture.handler.handle(fixture.claim, NOW + 10)
        }
        assertTrue(first.detach())
        val replacementLauncher = RecordingLauncher()
        val replacement = fixture.registry.attach(replacementLauncher)

        val resumed = replacement.resume()

        assertTrue(resumed is AndroidPlatformActivityVpnPermissionResumeResult.AwaitingCallback)
        assertEquals(1, failing.requests.size)
        assertTrue(replacementLauncher.requests.isEmpty())
        assertTrue(
            replacement.captureCallback(REQUEST_CODE, granted = false) is
                AndroidPlatformActivityVpnPermissionCallbackResult.Settled,
        )
    }

    @Test
    fun `process mailbox survives old Activity drain and replacement consumes exact callback once`() {
        val mailbox = AndroidPlatformVpnPermissionCallbackMailbox()
        val fixture = fixture(callbackMailbox = mailbox)
        val launcher = RecordingLauncher()
        val old = fixture.registry.attach(launcher)
        fixture.handler.handle(fixture.claim, NOW + 10)
        val request = launcher.requests.single()

        assertEquals(
            AndroidPlatformVpnPermissionCallbackMailbox.CaptureResult.Buffered,
            mailbox.capture(request.requestCode, granted = true),
        )
        assertNull(
            mailbox.pendingExact(
                request.copy(requestedAt = request.requestedAt + 1),
            ),
        )
        assertTrue(old.detach())
        assertEquals(
            AndroidPlatformActivityVpnPermissionCallbackResult.StaleAttachment,
            old.capturePendingCallback(),
        )

        val replacement = fixture.registry.attach(RecordingLauncher())
        assertTrue(
            replacement.capturePendingCallback() is
                AndroidPlatformActivityVpnPermissionCallbackResult.Settled,
        )
        assertNull(replacement.capturePendingCallback())
        assertEquals(1, fixture.store.permissionCalls)
    }

    @Test
    fun `unmatched callback never touches durable state`() {
        val fixture = fixture()
        val launcher = RecordingLauncher()
        val attachment = fixture.registry.attach(launcher)
        fixture.handler.handle(fixture.claim, NOW + 10)

        assertEquals(
            AndroidPlatformActivityVpnPermissionCallbackResult.Unmatched,
            attachment.captureCallback(REQUEST_CODE + 1, granted = true),
        )
        assertEquals(
            AndroidPlatformActivityVpnPermissionCallbackResult.Unmatched,
            attachment.captureObservedPermission(
                request = launcher.requests.single().copy(requestedAt = REQUESTED_AT + 1),
                granted = true,
            ),
        )
        assertEquals(0, fixture.store.permissionCalls)
        assertEquals(0, fixture.store.authorityCommitAttempts)
    }

    @Test
    fun `two Main timeout then permission required preserves pending until real callback or Cancel`() {
        for (cancelWins in listOf(false, true)) {
            val mailbox = AndroidPlatformVpnPermissionCallbackMailbox()
            val fixture = fixture(ready = true, callbackMailbox = mailbox)
            CoordinatorHarness(fixture, mailbox).use { original ->
                original.start()
                claimAndLaunch(fixture)
                val request = original.launcher.requests.single()
                original.pause()
                val pending = fixture.store.current
                val commits = fixture.store.authorityCommits
                val handoffs = AtomicInteger(0)
                val observations = AtomicInteger(0)
                CoordinatorHarness(
                    fixture,
                    mailbox,
                    permissionObserver = AndroidActivityVpnPermissionGrantObserver {
                        observations.incrementAndGet()
                        AndroidActivityVpnPermissionGrantObservation.PermissionRequired
                    },
                    observationHandoff = AndroidPlatformActivityVpnPermissionObservationHandoff { action ->
                        if (handoffs.incrementAndGet() == 1) {
                            throw AndroidActivityRequestMainThreadException(
                                "Activity request main-thread work timed out before execution",
                            )
                        }
                        action()
                    },
                ).use { current ->
                    current.start()
                    assertEquals(1, handoffs.get())
                    assertEquals(0, observations.get())
                    assertEquals(pending, fixture.store.current)

                    current.pause()
                    current.coordinator.resumed(current.generation)
                    current.execution.runAll()

                    assertEquals(2, handoffs.get())
                    assertEquals(1, observations.get())
                    assertEquals(pending, fixture.store.current)
                    assertEquals(commits, fixture.store.authorityCommits)
                    assertEquals(0, fixture.store.permissionCalls)
                    assertTrue(current.launcher.requests.isEmpty())
                    assertTrue(fixture.scheduler.tickets.isEmpty())
                    assertTrue(fixture.store.current.host.effectHistories.values.flatten().none {
                        it.kind == AndroidHostCommandEffectKind.StartNativeTunnel
                    })

                    // Cancel submits the exact owned Stop; a later grant must not revive it.
                    val cancelled = if (cancelWins) {
                        stopPendingPermission(fixture.repository, pending, fixture.claim, NOW + 20)
                    } else null
                    if (cancelWins) {
                        assertEquals(AndroidTunnelSessionPhase.Stopped, cancelled?.tunnelSession?.phase)
                        assertEquals(
                            requireNotNull(pending.tunnelSession).ref.generation + 1,
                            cancelled?.tunnelSession?.ref?.generation,
                        )
                        assertEquals(0, fixture.store.permissionCalls)
                    }
                    assertEquals(
                        AndroidPlatformActivityVpnPermissionCallbackAdmission.Buffered,
                        original.coordinator.captureCallback(
                            original.generation,
                            request.requestCode,
                            granted = cancelWins,
                        ),
                    )
                    current.execution.runAll()
                    original.execution.runAll()

                    if (cancelWins) assertEquals(cancelled, fixture.store.current)
                    else assertEquals(1, fixture.store.permissionCalls)
                    assertEquals(AndroidTunnelSessionPhase.Stopped, fixture.store.current.tunnelSession?.phase)
                    assertTrue(fixture.store.current.permissionRequests.isEmpty())
                    assertEquals(1, original.launcher.requests.size)
                    assertTrue(current.launcher.requests.isEmpty())
                    assertTrue(fixture.scheduler.tickets.isEmpty())
                    assertTrue(fixture.store.current.host.effectHistories.values.flatten().none {
                        it.kind == AndroidHostCommandEffectKind.StartNativeTunnel
                    })
                }
            }
        }
    }

    @Test
    fun `paused original callback wakes stopped current Activity and settles once after lease expiry`() {
        for (granted in listOf(false, true)) {
            val mailbox = AndroidPlatformVpnPermissionCallbackMailbox()
            val fixture = fixture(ready = true, callbackMailbox = mailbox)
            CoordinatorHarness(fixture, mailbox).use { original ->
                original.start()
                claimAndLaunch(fixture)
                val request = original.launcher.requests.single()
                original.pause()
                CoordinatorHarness(fixture, mailbox).use { current ->
                    current.start()
                    current.pause()
                    fixture.clock.value = LEASE_UNTIL + 1
                    val commits = fixture.store.authorityCommits
                    assertEquals(AndroidPlatformActivityVpnPermissionCallbackAdmission.Buffered,
                        original.coordinator.captureCallback(original.generation, request.requestCode, granted))
                    assertEquals(AndroidPlatformActivityVpnPermissionCallbackAdmission.Duplicate,
                        original.coordinator.captureCallback(original.generation, request.requestCode, granted))
                    current.execution.runAll()
                    original.execution.runAll()
                    assertEquals(1, fixture.store.permissionCalls)
                    val settlementCommits = fixture.store.committedAuthorities.drop(commits)
                    assertEquals(2, settlementCommits.size)
                    assertEquals(listOf(AndroidHostCommandEffectState.Unknown, AndroidHostCommandEffectState.Succeeded),
                        settlementCommits.map { it.permissionEffect().state })
                    assertEquals(granted, settlementCommits[0].permissionRequests.single().resultGranted)
                    assertTrue(settlementCommits[0].host.effectHistories.values.flatten().none {
                        it.kind == AndroidHostCommandEffectKind.StartNativeTunnel
                    })
                    assertEquals(commits + 2, fixture.store.authorityCommits)
                    assertEquals(if (granted) AndroidTunnelSessionPhase.Active else AndroidTunnelSessionPhase.Stopped,
                        fixture.store.current.tunnelSession?.phase)
                    assertEquals(1, original.launcher.requests.size)
                    assertTrue(current.launcher.requests.isEmpty())
                    assertNull(mailbox.pendingExact(request))
                }
            }
        }
    }

    @Test
    fun `resumed original receives fresh capability then its next Start launches only once`() {
        val mailbox = AndroidPlatformVpnPermissionCallbackMailbox()
        val fixture = fixture(ready = true, callbackMailbox = mailbox)
        CoordinatorHarness(fixture, mailbox).use { original ->
            original.start()
            claimAndLaunch(fixture)
            val old = original.launcher.requests.single()
            original.pause()
            CoordinatorHarness(fixture, mailbox).use { replacement ->
                replacement.start()
                replacement.pause()
                original.coordinator.captureCallback(original.generation, old.requestCode, false)
                original.coordinator.resumed(original.generation)
                original.execution.runAll()
                replacement.execution.runAll()
                assertEquals(AndroidTunnelSessionPhase.Stopped, fixture.store.current.tunnelSession?.phase)
                assertTrue(fixture.handler.isReady())
                val next = startNextPendingPermission(fixture.repository, fixture.store.current, 2, NOW + 30)
                fixture.clock.value = NOW + 30
                fixture.handler.handle(next.claim, NOW + 30)
                assertEquals(2, original.launcher.requests.size)
                assertTrue(replacement.launcher.requests.isEmpty())
                assertEquals(1, fixture.store.permissionCalls)
                val request = original.launcher.requests.last()
                original.coordinator.captureCallback(original.generation, request.requestCode, false)
                original.execution.runAll()
                assertEquals(2, fixture.store.permissionCalls)
                assertEquals(2, original.launcher.requests.size)
                assertEquals(AndroidTunnelSessionPhase.Stopped, fixture.store.current.tunnelSession?.phase)
            }
        }
    }

    @Test
    fun `granted original callback permits a fresh foreground capability without replaying prepare`() {
        val mailbox = AndroidPlatformVpnPermissionCallbackMailbox()
        val fixture = fixture(ready = true, callbackMailbox = mailbox)
        CoordinatorHarness(fixture, mailbox).use { original ->
            original.start()
            claimAndLaunch(fixture)
            val request = original.launcher.requests.single()
            original.pause()
            CoordinatorHarness(fixture, mailbox).use { replacement ->
                replacement.start()
                replacement.pause()
                original.coordinator.captureCallback(original.generation, request.requestCode, true)
                original.coordinator.resumed(original.generation)
                original.execution.runAll()
                replacement.execution.runAll()
                assertEquals(AndroidTunnelSessionPhase.Active, fixture.store.current.tunnelSession?.phase)
                assertEquals(1, fixture.store.permissionCalls)
                assertTrue(fixture.handler.isReady())
                original.pause()
                original.coordinator.resumed(original.generation)
                original.execution.runAll()
                assertTrue(fixture.handler.isReady())
                assertEquals(1, original.launcher.requests.size)
                assertTrue(replacement.launcher.requests.isEmpty())
                assertEquals(1, fixture.scheduler.tickets.size)
            }
        }
    }

    @Test
    fun `Stop winning two Activity callback handoff cannot revive native work`() {
        val mailbox = AndroidPlatformVpnPermissionCallbackMailbox()
        val fixture = fixture(ready = true, callbackMailbox = mailbox)
        CoordinatorHarness(fixture, mailbox).use { original ->
            original.start()
            claimAndLaunch(fixture)
            val request = original.launcher.requests.single()
            original.pause()
            CoordinatorHarness(fixture, mailbox).use { replacement ->
                replacement.start()
                replacement.pause()
                val stopped = stopPendingPermission(fixture.repository, fixture.store.current, fixture.claim, NOW + 20)
                original.coordinator.captureCallback(original.generation, request.requestCode, true)
                replacement.execution.runAll()
                original.execution.runAll()
                assertEquals(stopped, fixture.store.current)
                assertTrue(fixture.scheduler.tickets.isEmpty())
                assertEquals(1, original.launcher.requests.size)
                assertTrue(replacement.launcher.requests.isEmpty())
            }
        }
    }

    @Test
    fun `old full request cannot settle a later Start with the same framework request code`() {
        val mailbox = AndroidPlatformVpnPermissionCallbackMailbox()
        val fixture = fixture(ready = true, callbackMailbox = mailbox)
        CoordinatorHarness(fixture, mailbox).use { original ->
            original.start()
            claimAndLaunch(fixture)
            val old = original.launcher.requests.single()
            original.pause()
            CoordinatorHarness(fixture, mailbox).use { replacement ->
                replacement.start()
                val stopped = stopPendingPermission(fixture.repository, fixture.store.current, fixture.claim, NOW + 20)
                // This nonce collides under the real producer hash; no registration is overridden.
                val next = startNextPendingPermission(fixture.repository, stopped, 2, NOW + 30,
                    logicalNonce = "000000000000000000000000000005a5")
                fixture.clock.value = NOW + 30
                fixture.handler.handle(next.claim, NOW + 30)
                val active = replacement.launcher.requests.single()
                assertEquals(old.requestCode, active.requestCode)
                assertTrue(old != active)
                replacement.pause()
                val before = fixture.store.current
                original.coordinator.captureCallback(original.generation, old.requestCode, true)
                original.coordinator.resumed(original.generation)
                original.execution.runAll()
                replacement.execution.runAll()
                assertEquals(before, fixture.store.current)
                assertEquals(0, fixture.store.permissionCalls)
                assertNull(mailbox.pendingExact(active))
                assertEquals(1, original.launcher.requests.size)
                assertEquals(1, replacement.launcher.requests.size)
                original.coordinator.captureCallback(original.generation, active.requestCode, false)
                original.execution.runAll()
                // The old Activity has not launched or adopted this new request as its own callback.
                assertEquals(0, fixture.store.permissionCalls)
                replacement.coordinator.captureCallback(replacement.generation, active.requestCode, false)
                original.execution.runAll()
                replacement.execution.runAll()
                assertEquals(1, fixture.store.permissionCalls)
                assertEquals(AndroidTunnelSessionPhase.Stopped, fixture.store.current.tunnelSession?.phase)
                assertEquals(1, original.launcher.requests.size)
                assertEquals(1, replacement.launcher.requests.size)
            }
        }
    }

    @Test
    fun `another foreground owner cannot be replaced by an old callback or resume`() {
        val mailbox = AndroidPlatformVpnPermissionCallbackMailbox()
        val fixture = fixture(ready = true, callbackMailbox = mailbox)
        CoordinatorHarness(fixture, mailbox).use { original ->
            original.start()
            original.pause()
            CoordinatorHarness(fixture, mailbox).use { current ->
                current.start()
                claimAndLaunch(fixture)
                val request = current.launcher.requests.single()
                val before = fixture.store.current
                original.coordinator.captureCallback(original.generation, request.requestCode, false)
                original.coordinator.resumed(original.generation)
                original.execution.runAll()
                current.execution.runAll()
                assertEquals(before, fixture.store.current)
                assertEquals(0, fixture.store.permissionCalls)
                assertTrue(original.launcher.requests.isEmpty())
                assertEquals(1, current.launcher.requests.size)
                assertTrue(fixture.handler.isReady())
            }
        }
    }

    @Test
    fun `current attachment replays a buffered mailbox edge and stale detach cannot remove it`() {
        val mailbox = AndroidPlatformVpnPermissionCallbackMailbox()
        val fixture = fixture(callbackMailbox = mailbox)
        val launcher = RecordingLauncher()
        val old = fixture.registry.attach(launcher)
        fixture.handler.handle(fixture.claim, NOW + 10)
        val request = launcher.requests.single()
        val next = fixture.registry.stageAttachment(RecordingLauncher())
        assertEquals(AndroidPlatformVpnPermissionCallbackMailbox.CaptureResult.Buffered,
            mailbox.captureExact(request, false))
        var wakes = 0
        assertTrue(next.wakeOnPendingCallback { wakes += 1 })
        assertEquals(1, wakes)
        assertFalse(old.detach())
        assertEquals(AndroidPlatformVpnPermissionCallbackMailbox.CaptureResult.Duplicate,
            mailbox.captureExact(request, false))
        assertEquals(2, wakes)
        assertTrue(next.capturePendingCallback() is AndroidPlatformActivityVpnPermissionCallbackResult.Settled)
        assertEquals(1, fixture.store.permissionCalls)
        assertEquals(1, launcher.requests.size)
    }

    @Test
    fun `pause and destroy during foreground restage cannot publish or detach a later current owner`() {
        val fixture = fixture(ready = true)
        val execution = QueuedPermissionExecution()
        val eligibilityRead = CountDownLatch(1)
        val allowEligibilityReturn = CountDownLatch(1)
        val replacementStaged = CountDownLatch(1)
        val allowPublication = CountDownLatch(1)
        val firstCheck = AtomicBoolean(true)
        val activationAttempts = AtomicInteger(0)
        val replacement = AtomicReference<AndroidPlatformActivityVpnPermissionAttachment?>()
        val workerFailure = AtomicReference<Throwable?>()
        val normal = RawLifecyclePermissionRegistry(fixture.registry)
        val gatedRegistry = object : AndroidPlatformActivityVpnPermissionLifecycleRegistry by normal {
            override fun restageForeground(
                previous: AndroidPlatformActivityVpnPermissionAttachment,
                launchEligible: () -> Boolean,
                launcher: AndroidActivityVpnPermissionLauncher,
            ): AndroidPlatformActivityVpnPermissionLifecycleStagedAttachment? {
                val next = fixture.registry.restageForegroundAttachment(previous, launcher) {
                    val eligible = launchEligible()
                    if (firstCheck.compareAndSet(true, false)) {
                        eligibilityRead.countDown()
                        check(allowEligibilityReturn.await(2, TimeUnit.SECONDS))
                    }
                    eligible
                } ?: return null
                replacement.set(next)
                replacementStaged.countDown()
                check(allowPublication.await(2, TimeUnit.SECONDS))
                return object : AndroidPlatformActivityVpnPermissionLifecycleStagedAttachment {
                    override val attachment = next
                    override fun activate(): AndroidPlatformActivityVpnPermissionLifecycleActiveAttachment {
                        activationAttempts.incrementAndGet()
                        return RawLifecycleStagedAttachment(next).activate()
                    }
                }
            }
        }
        val coordinator = AndroidPlatformActivityVpnPermissionLifecycleCoordinator(
            permissionRegistryLoader = { gatedRegistry },
            asyncOwner = AndroidActivityAsyncOwner("permission-restage-race", 10_000, 10_000,
                execution = execution),
        )
        val generation = coordinator.created(RecordingLauncher())
        coordinator.frameworkCreated(generation)
        coordinator.resumed(generation)
        execution.runAll()
        coordinator.paused(generation)
        execution.runAll()
        fixture.registry.stageAttachment(RecordingLauncher(), launchEligible = { false })
        coordinator.resumed(generation)
        val worker = thread(name = "permission-restage-race-worker", isDaemon = true) {
            try { execution.runAll() } catch (failure: Throwable) { workerFailure.set(failure) }
        }
        var current: AndroidPlatformActivityVpnPermissionAttachment? = null
        try {
            assertTrue(eligibilityRead.await(2, TimeUnit.SECONDS))
            // These lifecycle edges must remain available while Registry eligibility is queried.
            coordinator.paused(generation)
            coordinator.destroyed(generation)
            allowEligibilityReturn.countDown()
            assertTrue(replacementStaged.await(2, TimeUnit.SECONDS))
            current = fixture.registry.stageAttachment(RecordingLauncher(), launchEligible = { true })
            assertEquals(AndroidPlatformActivityVpnPermissionActivationResult.Activated, current.activate())
            allowPublication.countDown()
            worker.join(2_000)
            assertFalse(worker.isAlive)
            workerFailure.get()?.let { throw AssertionError("restage worker failed", it) }
            assertEquals(0, activationAttempts.get())
            assertFalse(requireNotNull(replacement.get()).isCurrent())
            assertTrue(current.isCurrent())
            assertTrue(fixture.handler.isReady())
            assertEquals(0, fixture.store.permissionCalls)
            assertEquals(0, fixture.store.authorityCommits)
        } finally {
            allowEligibilityReturn.countDown()
            allowPublication.countDown()
            worker.join(2_000)
            current?.detach()
            coordinator.close()
        }
    }

    private fun claimAndLaunch(fixture: Fixture) {
        val current = fixture.repository.snapshotAuthority()
        val claimed = AndroidHostDurableAggregatePolicy.claimEffect(current.host, fixture.claim.effectID,
            fixture.claim.leaseOwner, fixture.claim.leaseUntilUnixMs, NOW + 4)
        fixture.repository.commit(claimed, current.copy(host = claimed.next,
            dedupeFloorUnixMs = claimed.next.dedupeFloorUnixMs))
        assertEquals(fixture.claim, claimed.claim)
        fixture.handler.handle(requireNotNull(claimed.claim), NOW + 10)
    }

    private class CoordinatorHarness(
        fixture: Fixture,
        mailbox: AndroidPlatformVpnPermissionCallbackMailbox,
        permissionObserver: AndroidActivityVpnPermissionGrantObserver =
            AndroidActivityVpnPermissionGrantObserver { AndroidActivityVpnPermissionGrantObservation.Unavailable },
        observationHandoff: AndroidPlatformActivityVpnPermissionObservationHandoff =
            AndroidPlatformActivityVpnPermissionObservationHandoff { it() },
    ) : java.io.Closeable {
        val execution = QueuedPermissionExecution()
        val launcher = RecordingLauncher()
        val coordinator = AndroidPlatformActivityVpnPermissionLifecycleCoordinator(
            permissionRegistryLoader = { RawLifecyclePermissionRegistry(fixture.registry) },
            callbackMailbox = mailbox,
            asyncOwner = AndroidActivityAsyncOwner("permission-two-Main-test", 10_000, 10_000,
                execution = execution),
            permissionObservationHandoff = observationHandoff,
        )
        val generation = coordinator.created(launcher, permissionObserver)
        fun start() {
            coordinator.frameworkCreated(generation)
            coordinator.resumed(generation)
            execution.runAll()
        }
        fun pause() { coordinator.paused(generation); execution.runAll() }
        override fun close() {
            coordinator.destroyed(generation)
            execution.runAll()
            coordinator.close()
        }
    }

    private class QueuedPermissionExecution : AndroidActivityAsyncExecutionPort {
        private val tasks = java.util.ArrayDeque<AndroidBoundedAsyncTask>()
        override fun execute(task: AndroidBoundedAsyncTask) { tasks.addLast(task) }
        fun runAll() { while (tasks.isNotEmpty()) tasks.removeFirst().run() }
        override fun remove(task: AndroidBoundedAsyncTask): Boolean = tasks.remove(task)
        override fun taskFinished(task: AndroidBoundedAsyncTask) = Unit
        override fun recoverAfterNeverStartedTask(task: AndroidBoundedAsyncTask) = AndroidBoundedAsyncRecoveryResult.Rotated
        override fun recoverAfterUnresponsiveTask(task: AndroidBoundedAsyncTask) = AndroidBoundedAsyncRecoveryResult.Rotated
        override fun shutdownNow(): List<Runnable> = buildList { while (tasks.isNotEmpty()) add(tasks.removeFirst()) }
        override fun awaitTermination(timeoutMs: Long): Boolean = true
    }

    private fun fixture(
        ready: Boolean = false,
        callbackMailbox: AndroidPlatformVpnPermissionCallbackMailbox =
            AndroidPlatformVpnPermissionCallbackMailbox(),
    ): Fixture {
        val scenario = scenario()
        val store = FakeStore(if (ready) scenario.readyAuthority else scenario.authority)
        val repository = AndroidPlatformStateRepository(store)
        val clock = MutableClock(NOW + 10)
        val broker = AndroidActivityVpnPermissionBroker(repository, clock::now)
        val scheduler = RecordingScheduler()
        val settlementWorker = AndroidPlatformVpnPermissionResultSettlementWorker(
            repository = repository,
            scheduler = scheduler,
        )
        val owner = AndroidPlatformActivityVpnPermissionAttachmentRegistryOwner()
        val registry = owner.stage(AndroidPlatformActivityVpnPermissionAttachmentRegistry(
            broker = broker,
            settlementWorker = settlementWorker,
            clock = clock::now,
            callbackMailbox = callbackMailbox,
        ))
        owner.publish()
        return Fixture(
            claim = scenario.claim,
            store = store,
            repository = repository,
            broker = broker,
            settlementWorker = settlementWorker,
            scheduler = scheduler,
            clock = clock,
            owner = owner,
            registry = registry,
            handler = AndroidPlatformActivityVpnPermissionOutboxHandler(registry),
        )
    }

    private fun scenario(commandNonce: Int = 1): Scenario {
        val command = command(commandNonce)
        val prepareID = AndroidPlatformHostCommandIdentityPolicy.effectID(command.ref, 1)
        val reserved = AndroidPlatformStateAuthorityTransitionPolicy.reserveStart(
            current = initialAuthority(),
            command = command,
            prepareEffectID = prepareID,
            nowUnixMs = NOW,
        ).committedAuthority()
        val preparationClaim = AndroidHostDurableAggregatePolicy.claimEffect(
            aggregate = reserved.host,
            effectID = prepareID,
            leaseOwner = "start-preparation-worker",
            leaseUntilUnixMs = NOW + 30_000,
            nowUnixMs = NOW + 1,
        )
        val preparationAuthority = reserved.copy(host = preparationClaim.next)
        val preparationCapability = requireNotNull(preparationClaim.claim)
        val desired = AndroidPlatformTunnelSessionMaterialization(
            cursor = AndroidPlatformHostCommandIdentityPolicy.startDesiredCursor(
                command.ref,
                current = null,
                nowUnixMs = NOW + 1,
            ),
            descriptor = DESCRIPTOR,
            config = CONFIG,
            profileID = PROFILE_ID,
            clashPort = CLASH_PORT,
        )
        val permissionID = AndroidPlatformHostCommandIdentityPolicy.effectID(command.ref, 2)
        val pending = AndroidPlatformStateAuthorityTransitionPolicy.continuePreparedStart(
            current = preparationAuthority,
            prepareProof = AndroidHostCommandEffectProof(
                proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(
                    preparationCapability,
                    AndroidHostCommandEffectProofOutcome.Succeeded,
                ),
                claim = preparationCapability,
                outcome = AndroidHostCommandEffectProofOutcome.Succeeded,
                observedUnixMs = NOW + 2,
                desiredArtifact = DESCRIPTOR,
                externalWitnessID = "core:start-artifact",
            ),
            desired = desired,
            permissionRoute = AndroidPlatformStartPermissionRoute.Request(
                successorEffectID = permissionID,
                registration = AndroidVpnPermissionRequestRegistration(
                    requestCode = AndroidPlatformHostCommandIdentityPolicy.permissionRequestCode(
                        command.ref,
                    ),
                    ref = desired.cursor.ref,
                    resultGranted = null,
                    requestedAt = REQUESTED_AT,
                ),
            ),
            nowUnixMs = REQUESTED_AT,
        ).committedAuthority()
        val permissionClaim = AndroidHostDurableAggregatePolicy.claimEffect(
            aggregate = pending.host,
            effectID = permissionID,
            leaseOwner = "activity-permission-worker",
            leaseUntilUnixMs = LEASE_UNTIL,
            nowUnixMs = NOW + 4,
        )
        return Scenario(
            authority = pending.copy(host = permissionClaim.next),
            claim = requireNotNull(permissionClaim.claim),
            readyAuthority = pending,
        )
    }

    private fun initialAuthority() = AndroidPlatformStateAuthorityPolicy.fromBootstrapEnvelope(
        AndroidPlatformStateEnvelope(
            hostStateVersion = VERSION,
            tunnelSession = null,
            corruptTunnelSnapshot = null,
            preferences = AndroidPlatformPreferences("zh-CN", false, 1),
            permissionRequests = emptyList(),
            hostCommands = emptyMap(),
            dedupeFloorUnixMs = 0,
        ),
    )

    private fun command(commandNonce: Int = 1): AndroidHostCommandRecord {
        val payload = "{}"
        val ref = AndroidHostCommandRef(
            logicalID = "m1:${NOW - 1_000}:${NOW + 120_000}:${commandNonce.toString(16).repeat(32)}",
            operation = AndroidHostCommandOperation.StartTunnel,
            payloadFingerprint = "sha256:${sha256(payload.toByteArray())}",
            createdUnixMs = NOW - 1_000,
            expiresUnixMs = NOW + 120_000,
        )
        return AndroidHostCommandRecord(
            ref = ref,
            canonicalPayload = payload,
            phase = AndroidHostCommandPhase.Preparing,
            state = AndroidHostCommandState.Running,
            createdUnixMs = ref.createdUnixMs,
            updatedUnixMs = ref.createdUnixMs,
            terminalUnixMs = null,
            targetSession = null,
        )
    }

    private fun startNextPendingPermission(
        repository: AndroidPlatformStateRepository,
        current: AndroidPlatformStateAuthority,
        commandNonce: Int,
        nowUnixMs: Long,
        logicalNonce: String = commandNonce.toString(16).repeat(32),
    ): Scenario {
        val stopped = requireNotNull(current.tunnelSession).cursor()
        val payload = "{}"
        val ref = AndroidHostCommandRef(
            logicalID = "m1:${nowUnixMs - 10}:${nowUnixMs + 120_000}:$logicalNonce",
            operation = AndroidHostCommandOperation.StartTunnel,
            payloadFingerprint = "sha256:${sha256(payload.toByteArray())}",
            createdUnixMs = nowUnixMs - 10,
            expiresUnixMs = nowUnixMs + 120_000,
        )
        val command = AndroidHostCommandRecord(
            ref = ref,
            canonicalPayload = payload,
            phase = AndroidHostCommandPhase.Preparing,
            state = AndroidHostCommandState.Running,
            createdUnixMs = ref.createdUnixMs,
            updatedUnixMs = ref.createdUnixMs,
            terminalUnixMs = null,
            targetSession = stopped,
        )
        val prepareID = AndroidPlatformHostCommandIdentityPolicy.effectID(ref, 1)
        val reservedTransition = AndroidPlatformStateAuthorityTransitionPolicy.reserveStart(
            current = current,
            command = command,
            prepareEffectID = prepareID,
            nowUnixMs = nowUnixMs - 9,
        ) as AndroidPlatformStateAuthorityTransition.Commit
        val reserved = repository.commit(reservedTransition.transaction)
        val preparation = AndroidHostDurableAggregatePolicy.claimEffect(
            aggregate = reserved.host,
            effectID = prepareID,
            leaseOwner = "replacement-start-preparation",
            leaseUntilUnixMs = nowUnixMs + 30_000,
            nowUnixMs = nowUnixMs - 8,
        )
        val prepared = repository.commit(
            preparation,
            reserved.copy(
                host = preparation.next,
                dedupeFloorUnixMs = preparation.next.dedupeFloorUnixMs,
            ),
        )
        val preparationClaim = requireNotNull(preparation.claim)
        val desired = AndroidPlatformTunnelSessionMaterialization(
            cursor = AndroidPlatformHostCommandIdentityPolicy.startDesiredCursor(
                ref,
                stopped,
                nowUnixMs - 8,
            ),
            descriptor = DESCRIPTOR,
            config = CONFIG,
            profileID = "$PROFILE_ID-replacement",
            clashPort = CLASH_PORT,
        )
        val permissionID = AndroidPlatformHostCommandIdentityPolicy.effectID(ref, 2)
        val pendingTransition = AndroidPlatformStateAuthorityTransitionPolicy.continuePreparedStart(
            current = prepared,
            prepareProof = AndroidHostCommandEffectProof(
                proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(
                    preparationClaim,
                    AndroidHostCommandEffectProofOutcome.Succeeded,
                ),
                claim = preparationClaim,
                outcome = AndroidHostCommandEffectProofOutcome.Succeeded,
                observedUnixMs = nowUnixMs - 7,
                desiredArtifact = DESCRIPTOR,
                externalWitnessID = "test:replacement-start-artifact",
            ),
            desired = desired,
            permissionRoute = AndroidPlatformStartPermissionRoute.Request(
                successorEffectID = permissionID,
                registration = AndroidVpnPermissionRequestRegistration(
                    requestCode = AndroidPlatformHostCommandIdentityPolicy.permissionRequestCode(ref),
                    ref = desired.cursor.ref,
                    requestedAt = nowUnixMs - 6,
                ),
            ),
            nowUnixMs = nowUnixMs - 6,
        ) as AndroidPlatformStateAuthorityTransition.Commit
        val pending = repository.commit(pendingTransition.transaction)
        val permission = AndroidHostDurableAggregatePolicy.claimEffect(
            aggregate = pending.host,
            effectID = permissionID,
            leaseOwner = "replacement-activity-permission",
            leaseUntilUnixMs = nowUnixMs + 60_000,
            nowUnixMs = nowUnixMs - 5,
        )
        val claimed = repository.commit(
            permission,
            pending.copy(
                host = permission.next,
                dedupeFloorUnixMs = permission.next.dedupeFloorUnixMs,
            ),
        )
        return Scenario(claimed, requireNotNull(permission.claim))
    }

    private fun stopPendingPermission(
        repository: AndroidPlatformStateRepository,
        current: AndroidPlatformStateAuthority,
        claim: AndroidHostCommandEffectClaim,
        nowUnixMs: Long,
    ): AndroidPlatformStateAuthority {
        val target = requireNotNull(claim.desiredSession)
        val payload = "{}"
        val ref = AndroidHostCommandRef(
            logicalID = "m1:${NOW - 500}:${NOW + 120_000}:${"f".repeat(32)}",
            operation = AndroidHostCommandOperation.StopTunnel,
            payloadFingerprint = "sha256:${sha256(payload.toByteArray())}",
            createdUnixMs = NOW - 500,
            expiresUnixMs = NOW + 120_000,
        )
        val command = AndroidHostCommandRecord(
            ref = ref,
            canonicalPayload = payload,
            phase = AndroidHostCommandPhase.Preparing,
            state = AndroidHostCommandState.Running,
            createdUnixMs = ref.createdUnixMs,
            updatedUnixMs = ref.createdUnixMs,
            terminalUnixMs = null,
            targetSession = target,
        )
        val transition = AndroidPlatformStopAuthorityTransitionPolicy.cancelPendingPermissionStart(
            current = current,
            command = command,
            stopEffectID = AndroidPlatformHostCommandIdentityPolicy.effectID(ref, 1),
            stoppedCursor = AndroidPlatformHostCommandIdentityPolicy.stoppedSuccessorCursor(
                ref,
                target,
                nowUnixMs,
            ),
            nowUnixMs = nowUnixMs,
        ) as AndroidPlatformStateAuthorityTransition.Commit
        return repository.commit(transition.transaction)
    }

    private fun AndroidPlatformStateAuthorityTransition.committedAuthority():
        AndroidPlatformStateAuthority =
        (this as AndroidPlatformStateAuthorityTransition.Commit).transaction.authority

    private fun AndroidPlatformActivityVpnPermissionCallbackResult.Settled.decision() =
        when (val value = settlement) {
            is AndroidPlatformVpnPermissionSettlementResult.Committed -> value.decision
            is AndroidPlatformVpnPermissionSettlementResult.Replayed -> value.decision
            is AndroidPlatformVpnPermissionSettlementResult.SupersededByStop ->
                error("Stop-superseded callback has no permission decision")
        }

    private fun sha256(bytes: ByteArray): String = MessageDigest.getInstance("SHA-256")
        .digest(bytes)
        .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) }

    private data class Scenario(
        val authority: AndroidPlatformStateAuthority,
        val claim: AndroidHostCommandEffectClaim,
        val readyAuthority: AndroidPlatformStateAuthority = authority,
    )

    private data class Fixture(
        val claim: AndroidHostCommandEffectClaim,
        val store: FakeStore,
        val repository: AndroidPlatformStateRepository,
        val broker: AndroidActivityVpnPermissionBroker,
        val settlementWorker: AndroidPlatformVpnPermissionResultSettlementWorker,
        val scheduler: RecordingScheduler,
        val clock: MutableClock,
        val owner: AndroidPlatformActivityVpnPermissionAttachmentRegistryOwner,
        val registry: AndroidPlatformActivityVpnPermissionAttachmentRegistry,
        val handler: AndroidPlatformActivityVpnPermissionOutboxHandler,
    ) {
        fun newRegistry(): AndroidPlatformActivityVpnPermissionAttachmentRegistry {
            val recoveredOwner = AndroidPlatformActivityVpnPermissionAttachmentRegistryOwner()
            return recoveredOwner.stage(
                AndroidPlatformActivityVpnPermissionAttachmentRegistry(
                    broker = broker,
                    settlementWorker = settlementWorker,
                    clock = clock::now,
                ),
            ).also { recoveredOwner.publish() }
        }

        fun newProcessRegistry(): AndroidPlatformActivityVpnPermissionAttachmentRegistry {
            val recoveredRepository = AndroidPlatformStateRepository(store)
            val recoveredBroker = AndroidActivityVpnPermissionBroker(
                repository = recoveredRepository,
                clock = clock::now,
            )
            val recoveredWorker = AndroidPlatformVpnPermissionResultSettlementWorker(
                repository = recoveredRepository,
                scheduler = scheduler,
            )
            val recoveredOwner = AndroidPlatformActivityVpnPermissionAttachmentRegistryOwner()
            return recoveredOwner.stage(
                AndroidPlatformActivityVpnPermissionAttachmentRegistry(
                    broker = recoveredBroker,
                    settlementWorker = recoveredWorker,
                    clock = clock::now,
                ),
            ).also { recoveredOwner.publish() }
        }
    }

    private class MutableClock(
        @Volatile var value: Long,
    ) {
        fun now(): Long = value
    }

    private class RecordingLauncher(
        private val outcome: AndroidActivityVpnPermissionLaunchOutcome =
            AndroidActivityVpnPermissionLaunchOutcome.Launched,
        private val failure: Throwable? = null,
    ) : AndroidActivityVpnPermissionLauncher {
        val requests = mutableListOf<AndroidActivityVpnPermissionLaunchRequest>()

        override fun launch(
            request: AndroidActivityVpnPermissionLaunchRequest,
        ): AndroidActivityVpnPermissionLaunchOutcome {
            requests += request
            failure?.let { throw it }
            return outcome
        }
    }

    /**
     * Test-only process facade over the real durable Registry. It deliberately contributes no
     * fake settlement behavior: resume/capture still execute the production attachment and Store.
     */
    private class RawLifecyclePermissionRegistry(
        private val registry: AndroidPlatformActivityVpnPermissionAttachmentRegistry,
    ) : AndroidPlatformActivityVpnPermissionLifecycleRegistry {
        override fun stage(
            launchEligible: () -> Boolean,
            launcher: AndroidActivityVpnPermissionLauncher,
        ): AndroidPlatformActivityVpnPermissionLifecycleStagedAttachment {
            val attachment = registry.stageAttachment(
                AndroidActivityVpnPermissionLauncher { request ->
                    check(launchEligible()) {
                        "test lifecycle launcher was invoked outside foreground eligibility"
                    }
                    launcher.launch(request)
                },
                launchEligible = launchEligible,
            )
            return RawLifecycleStagedAttachment(attachment)
        }

        override fun restageForeground(
            previous: AndroidPlatformActivityVpnPermissionAttachment,
            launchEligible: () -> Boolean,
            launcher: AndroidActivityVpnPermissionLauncher,
        ): AndroidPlatformActivityVpnPermissionLifecycleStagedAttachment? {
            val next = registry.restageForegroundAttachment(
                previous = previous,
                launcher = AndroidActivityVpnPermissionLauncher { request ->
                    check(launchEligible())
                    launcher.launch(request)
                },
                launchEligible = launchEligible,
            ) ?: return null
            return RawLifecycleStagedAttachment(next)
        }
    }

    private class RawLifecycleStagedAttachment(
        override val attachment: AndroidPlatformActivityVpnPermissionAttachment,
    ) : AndroidPlatformActivityVpnPermissionLifecycleStagedAttachment {
        override fun activate(): AndroidPlatformActivityVpnPermissionLifecycleActiveAttachment {
            check(
                attachment.activate() ==
                    AndroidPlatformActivityVpnPermissionActivationResult.Activated,
            ) {
                "test lifecycle attachment did not activate exactly once"
            }
            return RawLifecycleActiveAttachment(attachment)
        }
    }

    private class RawLifecycleActiveAttachment(
        override val attachment: AndroidPlatformActivityVpnPermissionAttachment,
    ) : AndroidPlatformActivityVpnPermissionLifecycleActiveAttachment {
        override fun deactivate(): Boolean = attachment.deactivate()

        override fun reactivate(): CompletableFuture<AndroidPlatformOutboxProcessStartScan>? {
            return when (attachment.activate()) {
                AndroidPlatformActivityVpnPermissionActivationResult.Activated,
                AndroidPlatformActivityVpnPermissionActivationResult.AlreadyActive,
                -> null
                AndroidPlatformActivityVpnPermissionActivationResult.StaleAttachment ->
                    error("test lifecycle attachment became stale before reactivation")
            }
        }
    }

    private class RecordingScheduler : AndroidPlatformVpnPermissionPostCommitScheduler {
        val tickets = mutableListOf<AndroidPlatformStatePostCommitWorkTicket>()

        override fun schedule(ticket: AndroidPlatformStatePostCommitWorkTicket) {
            tickets += ticket
        }
    }

    private class FakeStore(
        var current: AndroidPlatformStateAuthority,
    ) : AndroidPlatformStateStore {
        var permissionCalls = 0
        var sameVersionPermissionConflicts = 0
        var advancingPermissionConflicts = 0
        var permissionFailures = 0
        var authorityConflicts = 0
        var authorityCommitAttempts = 0
        var authorityCommits = 0
        val committedAuthorities = mutableListOf<AndroidPlatformStateAuthority>()
        var permissionEntered: CountDownLatch? = null
        var permissionRelease: CountDownLatch? = null

        override fun load(): AndroidPlatformStateAuthority = current

        override fun installIfAbsent(
            initial: AndroidPlatformStateAuthorityInstall,
        ): AndroidPlatformStateInstallResult = error("not used")

        @Synchronized
        override fun commit(
            candidate: AndroidPlatformStateAuthorityCommit,
        ): AndroidPlatformStateCommitResult {
            authorityCommitAttempts += 1
            val currentFence = AndroidTunnelArtifactLifecycle.ownerFence(
                current.host.artifactLifecycle,
            )
            if (
                candidate.expectedHostStateVersion != current.host.version ||
                candidate.expectedArtifactFence != currentFence
            ) {
                return AndroidPlatformStateCommitResult.Conflict(current.host.version)
            }
            if (authorityConflicts > 0) {
                authorityConflicts -= 1
                return AndroidPlatformStateCommitResult.Conflict(current.host.version)
            }
            current = candidate.authority
            authorityCommits += 1
            committedAuthorities += current
            return AndroidPlatformStateCommitResult.Committed(current.host.version)
        }

        override fun readArtifact(identity: AndroidTunnelArtifactContentIdentity): ByteArray? = null

        @Synchronized
        override fun commitPermissionResult(
            expectedHostStateVersion: AndroidHostStateVersion,
            requestCode: Int,
            expectedSessionRef: AndroidTunnelSessionRef,
            expectedRequestedUnixMs: Long,
            granted: Boolean,
        ): AndroidPlatformPermissionResultCommitResult {
            permissionCalls += 1
            permissionEntered?.countDown()
            permissionRelease?.await(5, TimeUnit.SECONDS)
            if (permissionFailures > 0) {
                permissionFailures -= 1
                throw AndroidPlatformStateStoreException("injected callback write failure")
            }
            if (advancingPermissionConflicts > 0) {
                advancingPermissionConflicts -= 1
                current = current.copy(
                    host = current.host.copy(version = nextVersion(current.host.version)),
                )
                return AndroidPlatformPermissionResultCommitResult.Conflict(current.host.version)
            }
            if (sameVersionPermissionConflicts > 0) {
                sameVersionPermissionConflicts -= 1
                return AndroidPlatformPermissionResultCommitResult.Conflict(current.host.version)
            }
            val registration = current.permissionRequests.singleOrNull()
                ?: return AndroidPlatformPermissionResultCommitResult.Conflict(current.host.version)
            if (
                registration.requestCode != requestCode ||
                registration.ref != expectedSessionRef ||
                registration.requestedAt != expectedRequestedUnixMs
            ) {
                return AndroidPlatformPermissionResultCommitResult.Conflict(current.host.version)
            }
            registration.resultGranted?.let { durable ->
                return if (
                    durable == granted &&
                    expectedHostStateVersion.lineage == current.host.version.lineage &&
                    expectedHostStateVersion.generation <= current.host.version.generation
                ) {
                    AndroidPlatformPermissionResultCommitResult.Replay(current.host.version)
                } else {
                    AndroidPlatformPermissionResultCommitResult.Conflict(current.host.version)
                }
            }
            if (expectedHostStateVersion != current.host.version) {
                return AndroidPlatformPermissionResultCommitResult.Conflict(current.host.version)
            }
            val next = nextVersion(current.host.version)
            current = current.copy(
                host = current.host.copy(version = next),
                permissionRequests = listOf(registration.copy(resultGranted = granted)),
            )
            return AndroidPlatformPermissionResultCommitResult.Committed(next)
        }

        override fun close() = Unit

        private fun nextVersion(version: AndroidHostStateVersion) = AndroidHostStateVersion(
            lineage = version.lineage,
            generation = version.generation + 1,
        )
    }

    private fun AndroidPlatformStateAuthority.command(): AndroidHostCommandRecord =
        host.commands.values.single()

    private fun AndroidPlatformStateAuthority.permissionEffect(): AndroidHostCommandEffect =
        host.effectHistories.values.flatten().single { effect ->
            effect.kind == AndroidHostCommandEffectKind.RequestVpnPermission
        }

    private fun AndroidTunnelSession.cursor() = AndroidTunnelSessionCursor(ref, revision, updatedAt)

    private companion object {
        const val NOW = 1_735_689_600_000L
        const val REQUESTED_AT = NOW + 3
        const val LEASE_UNTIL = NOW + 60_000
        const val CONFIG = "{\"mode\":\"rule\"}"
        const val PROFILE_ID = "profile-permission-handler"
        const val CLASH_PORT = 39_100
        val VERSION = AndroidHostStateVersion("h1:${"1".repeat(32)}", 1)
        val CORE_VERSION = AndroidCoreStateVersion("s1:${"3".repeat(32)}", 4)
        val CONFIG_BYTES = CONFIG.toByteArray()
        val DESCRIPTOR = AndroidTunnelArtifactDescriptor(
            content = AndroidTunnelArtifactContentIdentity(
                sha256 = MessageDigest.getInstance("SHA-256")
                    .digest(CONFIG_BYTES)
                    .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) },
                sizeBytes = CONFIG_BYTES.size.toLong(),
            ),
            provenance = AndroidTunnelArtifactProvenance(
                sourceStateVersion = CORE_VERSION,
                smartRouting = false,
            ),
        )
        val REQUEST_CODE = AndroidPlatformHostCommandIdentityPolicy.permissionRequestCode(command().ref)

        private fun command(): AndroidHostCommandRecord {
            val payload = "{}"
            val ref = AndroidHostCommandRef(
                logicalID = "m1:${NOW - 1_000}:${NOW + 120_000}:${"1".repeat(32)}",
                operation = AndroidHostCommandOperation.StartTunnel,
                payloadFingerprint = "sha256:${MessageDigest.getInstance("SHA-256")
                    .digest(payload.toByteArray())
                    .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) }}",
                createdUnixMs = NOW - 1_000,
                expiresUnixMs = NOW + 120_000,
            )
            return AndroidHostCommandRecord(
                ref = ref,
                canonicalPayload = payload,
                phase = AndroidHostCommandPhase.Preparing,
                state = AndroidHostCommandState.Running,
                createdUnixMs = ref.createdUnixMs,
                updatedUnixMs = ref.createdUnixMs,
                terminalUnixMs = null,
                targetSession = null,
            )
        }
    }
}
