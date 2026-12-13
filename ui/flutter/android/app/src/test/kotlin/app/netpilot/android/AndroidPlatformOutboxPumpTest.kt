package app.netpilot.android

import java.security.MessageDigest
import java.util.concurrent.CopyOnWriteArrayList
import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import java.util.concurrent.atomic.AtomicLong
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidPlatformOutboxPumpTest {
    @Test
    fun `production lease policy gives only native effects the cold recovery budget`() {
        val policy = AndroidPlatformOutboxClaimLeasePolicy.production()
        val nativeKinds = AndroidHostCommandEffectKind.entries.filter(
            AndroidPlatformNativeServiceDispatchTicketPolicy::isNativeKind,
        )
        val nonNativeKinds = AndroidHostCommandEffectKind.entries - nativeKinds.toSet()

        assertEquals(5, nativeKinds.size)
        assertEquals(4, nonNativeKinds.size)
        nativeKinds.forEach { kind ->
            assertEquals(
                AndroidPlatformOutboxClaimLeasePolicy.PRODUCTION_NATIVE_LEASE_DURATION_MS,
                policy.durationMs(kind),
            )
        }
        nonNativeKinds.forEach { kind ->
            assertEquals(
                AndroidPlatformOutboxClaimLeasePolicy.PRODUCTION_DEFAULT_LEASE_DURATION_MS,
                policy.durationMs(kind),
            )
        }

        val nativeAuthority = nativeReadyAuthority()
        val nativeStore = FakeStore(nativeAuthority)
        var nativeClaim: AndroidHostCommandEffectClaim? = null
        pump(
            store = nativeStore,
            handlers = mapOf(
                AndroidHostCommandEffectKind.StartNativeTunnel to
                    AndroidPlatformOutboxClaimHandler { claim, _ -> nativeClaim = claim },
            ),
            claimLeasePolicy = policy,
        ).wakeForDurableClaim(nativeAuthority.singleTicket()) {}
        assertEquals(
            NOW + AndroidPlatformOutboxClaimLeasePolicy.PRODUCTION_NATIVE_LEASE_DURATION_MS,
            nativeClaim?.leaseUntilUnixMs,
        )

        val nonNativeAuthority = authority(mapOf("a" to FixtureState.Ready))
        val nonNativeStore = FakeStore(nonNativeAuthority)
        var nonNativeClaim: AndroidHostCommandEffectClaim? = null
        pump(
            store = nonNativeStore,
            handlers = mapOf(
                AndroidHostCommandEffectKind.PublishNotification to
                    AndroidPlatformOutboxClaimHandler { claim, _ -> nonNativeClaim = claim },
            ),
            claimLeasePolicy = policy,
        ).wakeForDurableClaim(nonNativeAuthority.ticket("a")) {}
        assertEquals(
            NOW + AndroidPlatformOutboxClaimLeasePolicy.PRODUCTION_DEFAULT_LEASE_DURATION_MS,
            nonNativeClaim?.leaseUntilUnixMs,
        )
    }

    @Test
    fun `native recovery arm failure leaves Ready and async drain releases the wake token`() {
        val authority = nativeReadyAuthority()
        val store = FakeStore(authority)
        val handlerCalls = AtomicInteger()
        val failureSeen = CountDownLatch(1)
        val executor = Executors.newSingleThreadExecutor()
        try {
            val pump = pump(
                store = store,
                handlers = mapOf(
                    AndroidHostCommandEffectKind.StartNativeTunnel to
                        AndroidPlatformOutboxClaimHandler { _, _ -> handlerCalls.incrementAndGet() },
                ),
                recoveryWakeScheduler = AndroidPlatformDurableRecoveryWakeScheduler {
                    error("injected durable recovery arm failure")
                },
            )
            val async = AndroidPlatformAsyncOutboxClaimWorker(
                executor = executor,
                delegate = pump,
                failureReporter = AndroidPlatformAsyncOutboxFailureReporter { _, _ ->
                    failureSeen.countDown()
                },
            )
            val scheduler = AndroidPlatformOutboxScheduler(async)

            scheduler.schedule(authority.singleTicket())

            assertTrue(failureSeen.await(5, TimeUnit.SECONDS))
            waitUntil { scheduler.pendingWakeCountForTests() == 0 }
            assertEquals(0, store.commitAttempts)
            assertEquals(0, handlerCalls.get())
            assertEquals(authority.host.version, store.current.host.version)
            assertEquals(AndroidHostCommandEffectState.Ready, store.current.singleEffect().state)
        } finally {
            executor.shutdownNow()
        }
    }

    @Test
    fun `native recovery arm strictly precedes claim CAS and handler`() {
        val authority = nativeReadyAuthority()
        val events = mutableListOf<String>()
        val store = FakeStore(authority, onCommitAttempt = { events += "claim" })
        var armed: AndroidPlatformDurableRecoveryWakeArmRequest? = null
        val pump = pump(
            store = store,
            handlers = mapOf(
                AndroidHostCommandEffectKind.StartNativeTunnel to
                    AndroidPlatformOutboxClaimHandler { _, _ -> events += "handler" },
            ),
            recoveryWakeScheduler = AndroidPlatformDurableRecoveryWakeScheduler { request ->
                events += "arm"
                armed = request
            },
        )

        pump.wakeForDurableClaim(authority.singleTicket()) {}

        assertEquals(listOf("arm", "claim", "handler"), events)
        assertEquals(
            AndroidPlatformDurableRecoveryWakeArmRequest(
                effectID = authority.singleEffect().effectID,
                kind = AndroidHostCommandEffectKind.StartNativeTunnel,
                nextAttempt = 1,
                leaseUntilUnixMs = NOW + LEASE_DURATION,
            ),
            armed,
        )
        assertEquals(AndroidHostCommandEffectState.Claimed, store.current.singleEffect().state)
    }

    @Test
    fun `Ready standby expiry during slow wake arm cannot cancel the later exact claim`() {
        val authority = nativeReadyAuthority()
        val store = FakeStore(authority)
        val clock = AtomicLong(NOW)
        var expiredRecoveryDecision: AndroidVpnServiceDurableRecoveryDecision? = null
        val armCalls = AtomicInteger()
        val handlerCalls = AtomicInteger()
        val pump = pump(
            store = store,
            clock = clock::get,
            handlers = mapOf(
                AndroidHostCommandEffectKind.StartNativeTunnel to
                    AndroidPlatformOutboxClaimHandler { _, _ -> handlerCalls.incrementAndGet() },
            ),
            recoveryWakeScheduler = AndroidPlatformDurableRecoveryWakeScheduler {
                armCalls.incrementAndGet()
                assertEquals(AndroidHostCommandEffectState.Ready, store.current.singleEffect().state)
                assertEquals(0, store.commitAttempts)
                assertEquals(0, handlerCalls.get())
                val delayedMs =
                    AndroidVpnServiceDurableRecoveryPolicy.READY_OBLIGATION_STANDBY_MS + 1
                clock.addAndGet(delayedMs)
                expiredRecoveryDecision = AndroidVpnServiceDurableRecoveryPolicy.plan(
                    standbyStartedUnixMs = NOW,
                    standbyStartedElapsedMs = 10_000,
                    nowElapsedMs = 10_000 + delayedMs,
                    activeOwner = false,
                    tunnelPhase = AndroidTunnelSessionPhase.Active,
                    nativeObligations = listOf(
                        AndroidVpnServiceDurableRecoveryNativeObligation(
                            AndroidHostCommandEffectState.Ready,
                            null,
                        ),
                    ),
                ).decision
            },
        )

        pump.wakeForDurableClaim(authority.singleTicket()) {}
        pump.wakeForDurableClaim(authority.singleTicket()) {}

        assertEquals(
            AndroidVpnServiceDurableRecoveryDecision.FailClosedStandbyExpired,
            expiredRecoveryDecision,
        )
        assertEquals(1, armCalls.get())
        assertEquals(1, store.commitAttempts)
        assertEquals(1, store.successfulCommits)
        assertEquals(1, handlerCalls.get())
        assertEquals(AndroidHostCommandEffectState.Claimed, store.current.singleEffect().state)
    }

    @Test
    fun `native claim CAS rebase keeps every attempt behind a recovery arm`() {
        val authority = nativeReadyAuthority()
        val events = mutableListOf<String>()
        val arms = mutableListOf<AndroidPlatformDurableRecoveryWakeArmRequest>()
        val store = FakeStore(
            initial = authority,
            conflictsRemaining = 1,
            onCommitAttempt = { events += "claim" },
        )
        val handlerCalls = AtomicInteger()
        val pump = pump(
            store = store,
            handlers = mapOf(
                AndroidHostCommandEffectKind.StartNativeTunnel to
                    AndroidPlatformOutboxClaimHandler { _, _ ->
                        events += "handler"
                        handlerCalls.incrementAndGet()
                    },
            ),
            recoveryWakeScheduler = AndroidPlatformDurableRecoveryWakeScheduler { request ->
                events += "arm"
                arms += request
            },
        )

        pump.wakeForDurableClaim(authority.singleTicket()) {}

        assertEquals(listOf("arm", "claim", "arm", "claim", "handler"), events)
        assertEquals(2, arms.size)
        assertEquals(arms.first(), arms.last())
        assertEquals(2, store.commitAttempts)
        assertEquals(1, store.successfulCommits)
        assertEquals(1, handlerCalls.get())
    }

    @Test
    fun `native claim rearms when a direct writer advances Ready attempt before actor entry`() {
        val authority = nativeReadyAuthority()
        val store = FakeStore(authority)
        val repository = AndroidPlatformStateRepository(store)
        val arms = mutableListOf<AndroidPlatformDurableRecoveryWakeArmRequest>()
        val reports = RecordingReporter()
        val handlerCalls = AtomicInteger()
        var now = NOW
        var retainedArms = 0
        var advanceReadyAttempt = true
        val pump = pump(
            store = store,
            handlers = mapOf(
                AndroidHostCommandEffectKind.StartNativeTunnel to
                    AndroidPlatformOutboxClaimHandler { _, _ -> handlerCalls.incrementAndGet() },
            ),
            clock = { now },
            recoveryWakeScheduler = object : AndroidPlatformDurableRecoveryWakeScheduler {
                override fun armRetainedNativeEffects() { retainedArms++ }
                override fun arm(request: AndroidPlatformDurableRecoveryWakeArmRequest) {
                arms += request
                if (advanceReadyAttempt) {
                    advanceReadyAttempt = false
                    advanceNativeReadyAttempt(repository)
                }
                }
            },
            reporter = reports,
            repository = repository,
        )

        pump.wakeForDurableClaim(authority.singleTicket()) {}

        val deadline = requireNotNull(store.current.singleEffect().nativeRetryNotBefore())
        val sleeper = AndroidPlatformLiveRecoveryWakePolicy.decide(
            AndroidPlatformDurableRecoveryWakeTarget.ExactEffect(arms.single().effectID, 1, NOW + 10_000),
            store.current.durableRecoveryObligations(), LEASE_OWNER, now, 0)
        assertEquals(AndroidPlatformLiveRecoveryWakeDecision.YieldToLiveProcess, sleeper)
        repeat(301) {
            pump.scanAndScheduleAtProcessStart { error("cooling Ready must not dispatch") }
            pump.wakeForDurableClaim(authority.singleTicket()) {}
        }
        assertEquals(listOf(1L), arms.map { it.nextAttempt })
        assertEquals(1, retainedArms)
        assertEquals(0, handlerCalls.get())
        assertTrue(AndroidPlatformDurableRecoveryWakePolicy.allNativeRetriesDeferred(store.current.durableRecoveryObligations(), now))
        now = deadline
        pump.wakeForDurableClaim(authority.singleTicket()) {}
        assertEquals(listOf(1L, 2L), arms.map { it.nextAttempt })
        assertEquals(3, store.commitAttempts)
        assertEquals(3, store.successfulCommits)
        assertEquals(2L, store.current.singleEffect().attempt)
        assertEquals(AndroidHostCommandEffectState.Claimed, store.current.singleEffect().state)
        repeat(301) {
            pump.scanAndScheduleAtProcessStart { error("a live native claim must not dispatch again") }
        }
        assertEquals(2, retainedArms)
        assertEquals(1, handlerCalls.get())
        assertEquals(1, reports.events.count {
            it is AndroidPlatformOutboxPumpReport.ClaimRaceRebased
        })
    }

    @Test
    fun `non-native claims never arm durable native recovery`() {
        val authority = authority(mapOf("a" to FixtureState.Ready))
        val store = FakeStore(authority)
        val handlerCalls = AtomicInteger()
        val pump = pump(
            store = store,
            handlers = mapOf(
                AndroidHostCommandEffectKind.PublishNotification to
                    AndroidPlatformOutboxClaimHandler { _, _ -> handlerCalls.incrementAndGet() },
            ),
            recoveryWakeScheduler = AndroidPlatformDurableRecoveryWakeScheduler {
                error("non-native effect attempted to arm native recovery")
            },
        )

        pump.wakeForDurableClaim(authority.ticket("a")) {}

        assertEquals(1, handlerCalls.get())
        assertEquals(1, store.successfulCommits)
    }

    @Test
    fun `duplicate native wake neither rearms nor reruns an active claim`() {
        val authority = nativeReadyAuthority()
        val store = FakeStore(authority)
        val armCalls = AtomicInteger()
        val handlerCalls = AtomicInteger()
        val drains = AtomicInteger()
        val pump = pump(
            store = store,
            handlers = mapOf(
                AndroidHostCommandEffectKind.StartNativeTunnel to
                    AndroidPlatformOutboxClaimHandler { _, _ -> handlerCalls.incrementAndGet() },
            ),
            recoveryWakeScheduler = AndroidPlatformDurableRecoveryWakeScheduler {
                armCalls.incrementAndGet()
            },
        )

        repeat(2) {
            pump.wakeForDurableClaim(authority.singleTicket()) { drains.incrementAndGet() }
        }

        assertEquals(1, armCalls.get())
        assertEquals(1, handlerCalls.get())
        assertEquals(1, store.successfulCommits)
        assertEquals(2, drains.get())
    }

    @Test
    fun `wake durably claims then drains before routing exact kind handler`() {
        val authority = authority(mapOf("a" to FixtureState.Ready))
        val store = FakeStore(authority)
        val events = CopyOnWriteArrayList<String>()
        var handled: AndroidHostCommandEffectClaim? = null
        val pump = pump(store, handlers = mapOf(
            AndroidHostCommandEffectKind.PublishNotification to AndroidPlatformOutboxClaimHandler {
                    claim, now ->
                events += "handler"
                handled = claim
                assertEquals(NOW, now)
            },
        ))

        pump.wakeForDurableClaim(authority.ticket("a")) { events += "drained" }

        assertEquals(listOf("drained", "handler"), events)
        assertEquals(1, store.successfulCommits)
        assertEquals(AndroidHostCommandEffectState.Claimed, store.current.effect("a").state)
        assertEquals(LEASE_OWNER, handled?.leaseOwner)
        assertEquals(NOW + LEASE_DURATION, handled?.leaseUntilUnixMs)
        assertEquals(authority.effect("a").effectID, handled?.effectID)
    }

    @Test
    fun `concurrent duplicate wakes release one handler and drain every consumed wake`() {
        val authority = authority(mapOf("a" to FixtureState.Ready))
        val store = FakeStore(authority)
        val handlerCalls = AtomicInteger()
        val drainCalls = AtomicInteger()
        val handlerEntered = CountDownLatch(1)
        val releaseHandler = CountDownLatch(1)
        val pump = pump(store, handlers = mapOf(
            AndroidHostCommandEffectKind.PublishNotification to AndroidPlatformOutboxClaimHandler {
                    _, _ ->
                handlerCalls.incrementAndGet()
                handlerEntered.countDown()
                assertTrue(releaseHandler.await(5, TimeUnit.SECONDS))
            },
        ))
        val callers = 16
        val ready = CountDownLatch(callers)
        val start = CountDownLatch(1)
        val done = CountDownLatch(callers)
        val failures = CopyOnWriteArrayList<Throwable>()
        val executor = Executors.newFixedThreadPool(callers)

        repeat(callers) {
            executor.execute {
                try {
                    ready.countDown()
                    start.await()
                    pump.wakeForDurableClaim(authority.ticket("a")) {
                        drainCalls.incrementAndGet()
                    }
                } catch (failure: Throwable) {
                    failures += failure
                } finally {
                    done.countDown()
                }
            }
        }
        assertTrue(ready.await(5, TimeUnit.SECONDS))
        start.countDown()
        assertTrue(handlerEntered.await(5, TimeUnit.SECONDS))
        releaseHandler.countDown()
        assertTrue(done.await(5, TimeUnit.SECONDS))
        executor.shutdownNow()

        assertTrue(failures.toString(), failures.isEmpty())
        assertEquals(1, handlerCalls.get())
        assertEquals(callers, drainCalls.get())
        assertEquals(1, store.successfulCommits)
        assertEquals(AndroidHostCommandEffectState.Claimed, store.current.effect("a").state)
    }

    @Test
    fun `claim CAS race rebases once and still routes only the durable winner`() {
        val authority = authority(mapOf("a" to FixtureState.Ready))
        val store = FakeStore(authority, conflictsRemaining = 1)
        val reports = RecordingReporter()
        val handlerCalls = AtomicInteger()
        val pump = pump(
            store,
            handlers = mapOf(
                AndroidHostCommandEffectKind.PublishNotification to
                    AndroidPlatformOutboxClaimHandler { _, _ -> handlerCalls.incrementAndGet() },
            ),
            reporter = reports,
        )

        pump.wakeForDurableClaim(authority.ticket("a")) {}

        assertEquals(2, store.commitAttempts)
        assertEquals(1, store.successfulCommits)
        assertEquals(1, handlerCalls.get())
        assertEquals(1, reports.events.count {
            it is AndroidPlatformOutboxPumpReport.ClaimRaceRebased
        })
    }

    @Test
    fun `handler failure retains exact durable claim reports it and duplicate does not rerun`() {
        val authority = authority(mapOf("a" to FixtureState.Ready))
        val store = FakeStore(authority)
        val reports = RecordingReporter()
        val handlerCalls = AtomicInteger()
        val drains = AtomicInteger()
        val pump = pump(
            store,
            handlers = mapOf(
                AndroidHostCommandEffectKind.PublishNotification to
                    AndroidPlatformOutboxClaimHandler { _, _ ->
                        handlerCalls.incrementAndGet()
                        error("injected handler failure")
                    },
            ),
            reporter = reports,
        )

        assertThrows(AndroidPlatformOutboxPumpHandlerException::class.java) {
            pump.wakeForDurableClaim(authority.ticket("a")) { drains.incrementAndGet() }
        }
        pump.wakeForDurableClaim(authority.ticket("a")) { drains.incrementAndGet() }

        assertEquals(1, handlerCalls.get())
        assertEquals(2, drains.get())
        assertEquals(1, store.successfulCommits)
        assertEquals(AndroidHostCommandEffectState.Claimed, store.current.effect("a").state)
        val failure = reports.events.filterIsInstance<AndroidPlatformOutboxPumpReport.HandlerFailed>()
            .single()
        assertTrue(failure.durableClaimRetained)
        assertTrue(reports.events.any { it is AndroidPlatformOutboxPumpReport.ActiveClaimSkipped })
    }

    @Test
    fun `wrong lineage and future generation tickets fail before drain or handler`() {
        val authority = authority(mapOf("a" to FixtureState.Ready))
        val store = FakeStore(authority)
        val handlerCalls = AtomicInteger()
        val drains = AtomicInteger()
        val pump = pump(store, handlers = mapOf(
            AndroidHostCommandEffectKind.PublishNotification to
                AndroidPlatformOutboxClaimHandler { _, _ -> handlerCalls.incrementAndGet() },
        ))
        val ticket = authority.ticket("a")
        val wrongLineage = ticket.copy(
            committedHostStateVersion = AndroidHostStateVersion("h1:${"f".repeat(32)}", 1),
        )
        val future = ticket.copy(
            committedHostStateVersion = AndroidHostStateVersion(
                authority.host.version.lineage,
                authority.host.version.generation + 1,
            ),
        )

        listOf(wrongLineage, future).forEach { invalid ->
            assertThrows(AndroidPlatformOutboxClaimException::class.java) {
                pump.wakeForDurableClaim(invalid) { drains.incrementAndGet() }
            }
        }

        assertEquals(0, drains.get())
        assertEquals(0, handlerCalls.get())
        assertEquals(0, store.commitAttempts)
    }

    @Test
    fun `process start scan schedules Ready in stable order and only reports unsafe states`() {
        val authority = authority(
            linkedMapOf(
                "f" to FixtureState.Unknown,
                "e" to FixtureState.ActiveClaim,
                "d" to FixtureState.ExpiredClaim,
                "c" to FixtureState.Ready,
                "a" to FixtureState.Ready,
            ),
        )
        val store = FakeStore(authority)
        val reports = RecordingReporter()
        val pump = pump(store, handlers = emptyMap(), reporter = reports)
        val scheduled = mutableListOf<AndroidPlatformStatePostCommitWorkTicket>()

        val scan = pump.scanAndScheduleAtProcessStart { ticket ->
            scheduled += ticket
            if (scheduled.size == 1) {
                AndroidPlatformOutboxWakeDisposition.Scheduled
            } else {
                AndroidPlatformOutboxWakeDisposition.DuplicatePending
            }
        }

        assertEquals(
            listOf(authority.commandRef("a").logicalID, authority.commandRef("c").logicalID)
                .sorted(),
            scan.readyTickets.map { it.commandRef.logicalID },
        )
        assertEquals(scan.readyTickets, scheduled)
        assertEquals(listOf(scan.readyTickets.first()), scan.scheduledTickets)
        assertEquals(listOf(scan.readyTickets.last()), scan.duplicatePendingTickets)
        assertEquals(listOf(authority.effect("e").effectID), scan.activeClaims.map { it.ticket.effectID })
        assertEquals(
            setOf(authority.effect("d").effectID, authority.effect("f").effectID),
            scan.reconciliationRequired.mapTo(mutableSetOf()) { it.ticket.effectID },
        )
        assertEquals(
            setOf(AndroidHostCommandEffectState.Claimed, AndroidHostCommandEffectState.Unknown),
            scan.reconciliationRequired.mapTo(mutableSetOf()) { it.state },
        )
        assertEquals(2, reports.events.count {
            it is AndroidPlatformOutboxPumpReport.ReconciliationRequired
        })
        assertTrue(scan.scheduleFailures.isEmpty())
        assertEquals(0, store.commitAttempts)
    }

    @Test
    fun `process start confirms retained native recovery before submitting Ready`() {
        val authority = nativeReadyAuthority()
        val store = FakeStore(authority)
        val events = mutableListOf<String>()
        val recoveryWakeScheduler = object : AndroidPlatformDurableRecoveryWakeScheduler {
            override fun arm(request: AndroidPlatformDurableRecoveryWakeArmRequest) = Unit

            override fun armRetainedNativeEffects() {
                events += "retained-native-confirmed"
            }
        }
        val pump = pump(
            store = store,
            handlers = emptyMap(),
            recoveryWakeScheduler = recoveryWakeScheduler,
        )

        val scan = pump.scanAndScheduleAtProcessStart { ticket ->
            events += "ready-submitted:${ticket.effectID}"
            AndroidPlatformOutboxWakeDisposition.Scheduled
        }

        assertEquals(
            listOf(
                "retained-native-confirmed",
                "ready-submitted:${authority.singleEffect().effectID}",
            ),
            events,
        )
        assertEquals(listOf(authority.singleTicket()), scan.readyTickets)
        assertEquals(listOf(authority.singleTicket()), scan.scheduledTickets)
        assertEquals(0, store.commitAttempts)
    }

    @Test
    fun `process restart rebuilds lost Ready wake then fences active and expired claims`() {
        val authority = authority(mapOf("a" to FixtureState.Ready))
        val store = FakeStore(authority)
        val now = AtomicLong(NOW)
        val firstProcessTickets = mutableListOf<AndroidPlatformStatePostCommitWorkTicket>()
        pump(store, handlers = emptyMap(), clock = now::get).scanAndScheduleAtProcessStart { ticket ->
            firstProcessTickets += ticket
            AndroidPlatformOutboxWakeDisposition.Scheduled
        }
        assertEquals(1, firstProcessTickets.size)
        assertEquals(AndroidHostCommandEffectState.Ready, store.current.effect("a").state)

        val handlerCalls = AtomicInteger()
        val restartedPump = pump(
            store,
            handlers = mapOf(
                AndroidHostCommandEffectKind.PublishNotification to
                    AndroidPlatformOutboxClaimHandler { _, _ -> handlerCalls.incrementAndGet() },
            ),
            clock = now::get,
        )
        val scheduler = AndroidPlatformOutboxScheduler(restartedPump)
        restartedPump.scanAndScheduleAtProcessStart { scheduler.schedule(it) }

        assertEquals(1, handlerCalls.get())
        assertEquals(AndroidHostCommandEffectState.Claimed, store.current.effect("a").state)

        val thirdProcess = pump(store, handlers = emptyMap(), clock = now::get)
            .scanAndScheduleAtProcessStart { error("active claim must not be scheduled") }
        assertEquals(1, thirdProcess.activeClaims.size)
        assertTrue(thirdProcess.readyTickets.isEmpty())

        now.set(NOW + LEASE_DURATION)
        val expired = pump(store, handlers = emptyMap(), clock = now::get)
            .scanAndScheduleAtProcessStart { error("expired claim must not be replayed") }
        assertTrue(expired.activeClaims.isEmpty())
        assertEquals(1, expired.reconciliationRequired.size)
        assertEquals(AndroidHostCommandEffectState.Claimed, store.current.effect("a").state)
        assertEquals(1, handlerCalls.get())
    }

    @Test
    fun `direct expired and Unknown wakes only report reconciliation and always drain`() {
        listOf(FixtureState.ExpiredClaim, FixtureState.Unknown).forEach { state ->
            val authority = authority(mapOf("a" to state))
            val store = FakeStore(authority)
            val reports = RecordingReporter()
            val handlerCalls = AtomicInteger()
            val drains = AtomicInteger()
            val pump = pump(
                store,
                handlers = mapOf(
                    AndroidHostCommandEffectKind.PublishNotification to
                        AndroidPlatformOutboxClaimHandler { _, _ -> handlerCalls.incrementAndGet() },
                ),
                reporter = reports,
            )

            pump.wakeForDurableClaim(authority.ticket("a")) { drains.incrementAndGet() }

            assertEquals(1, drains.get())
            assertEquals(0, handlerCalls.get())
            assertEquals(0, store.commitAttempts)
            assertEquals(1, reports.events.count {
                it is AndroidPlatformOutboxPumpReport.ReconciliationRequired
            })
        }
    }

    @Test
    fun `missing route fails before read claim or wake drain and leaves Ready row unchanged`() {
        val authority = authority(mapOf("a" to FixtureState.Ready))
        val store = FakeStore(authority)
        var drained = false
        val pump = pump(store, handlers = emptyMap())

        assertThrows(AndroidPlatformOutboxPumpHandlerException::class.java) {
            pump.wakeForDurableClaim(authority.ticket("a")) { drained = true }
        }

        assertFalse(drained)
        assertEquals(0, store.commitAttempts)
        assertEquals(authority.host.version, store.current.host.version)
        assertEquals(AndroidHostCommandEffectState.Ready, store.current.effect("a").state)
    }

    @Test
    fun `detached framework handler fails before claim and remains retryable after attach`() {
        val authority = authority(mapOf("a" to FixtureState.Ready))
        val store = FakeStore(authority)
        val readiness = java.util.concurrent.atomic.AtomicBoolean(false)
        val handled = AtomicInteger()
        val handler = object : AndroidPlatformOutboxClaimHandler {
            override fun isReady(): Boolean = readiness.get()

            override fun handle(claim: AndroidHostCommandEffectClaim, nowUnixMs: Long) {
                handled.incrementAndGet()
            }
        }
        val pump = pump(
            store,
            handlers = mapOf(AndroidHostCommandEffectKind.PublishNotification to handler),
        )

        assertThrows(AndroidPlatformOutboxPumpHandlerException::class.java) {
            pump.wakeForDurableClaim(authority.ticket("a")) {}
        }
        assertEquals(0, store.commitAttempts)
        assertEquals(AndroidHostCommandEffectState.Ready, store.current.effect("a").state)

        readiness.set(true)
        pump.wakeForDurableClaim(authority.ticket("a")) {}

        assertEquals(1, handled.get())
        assertEquals(1, store.successfulCommits)
        assertEquals(AndroidHostCommandEffectState.Claimed, store.current.effect("a").state)
    }

    @Test
    fun `reporter failures never block claim race recovery or remaining process scan tickets`() {
        val throwingReporter = AndroidPlatformOutboxPumpReporter {
            error("injected reporter failure")
        }
        val raceAuthority = authority(mapOf("a" to FixtureState.Ready))
        val raceStore = FakeStore(raceAuthority, conflictsRemaining = 1)
        val handlerCalls = AtomicInteger()
        pump(
            raceStore,
            handlers = mapOf(
                AndroidHostCommandEffectKind.PublishNotification to
                    AndroidPlatformOutboxClaimHandler { _, _ -> handlerCalls.incrementAndGet() },
            ),
            reporter = throwingReporter,
        ).wakeForDurableClaim(raceAuthority.ticket("a")) {}

        assertEquals(1, handlerCalls.get())
        assertEquals(1, raceStore.successfulCommits)

        val scanAuthority = authority(
            mapOf(
                "a" to FixtureState.Ready,
                "b" to FixtureState.ExpiredClaim,
                "c" to FixtureState.Unknown,
                "d" to FixtureState.Ready,
            ),
        )
        val scheduled = mutableListOf<AndroidPlatformStatePostCommitWorkTicket>()
        val scan = pump(
            FakeStore(scanAuthority),
            handlers = emptyMap(),
            reporter = throwingReporter,
        ).scanAndScheduleAtProcessStart { ticket ->
            scheduled += ticket
            AndroidPlatformOutboxWakeDisposition.Scheduled
        }

        assertEquals(2, scheduled.size)
        assertEquals(2, scan.scheduledTickets.size)
        assertEquals(2, scan.reconciliationRequired.size)
        assertTrue(scan.scheduleFailures.isEmpty())
    }

    private fun authority(states: Map<String, FixtureState>): AndroidPlatformStateAuthority {
        var authority = AndroidPlatformStateAuthorityPolicy.fromBootstrapEnvelope(
            AndroidPlatformStateEnvelope(
                hostStateVersion = VERSION,
                tunnelSession = null,
                corruptTunnelSnapshot = null,
                preferences = null,
                permissionRequests = emptyList(),
                hostCommands = emptyMap(),
                dedupeFloorUnixMs = 0,
            ),
        )
        states.keys.sorted().forEach { key ->
            val command = command(key)
            val candidate = AndroidHostDurableAggregatePolicy.reserveAndEnqueue(
                aggregate = authority.host,
                command = command,
                firstEffect = AndroidHostDurableEffectSpec(
                    effectID = effectID(key),
                    kind = AndroidHostCommandEffectKind.PublishNotification,
                ),
                nowUnixMs = NOW - 500,
            )
            authority = authority.copy(host = candidate.next)
        }
        states.keys.sorted().forEach { key ->
            when (states.getValue(key)) {
                FixtureState.Ready -> Unit
                FixtureState.ActiveClaim -> {
                    val candidate = AndroidHostDurableAggregatePolicy.claimEffect(
                        authority.host,
                        effectID(key),
                        "existing-active-worker",
                        NOW + 1_000,
                        NOW - 100,
                    )
                    authority = authority.copy(host = candidate.next)
                }
                FixtureState.ExpiredClaim -> {
                    val candidate = AndroidHostDurableAggregatePolicy.claimEffect(
                        authority.host,
                        effectID(key),
                        "expired-worker",
                        NOW - 1,
                        NOW - 100,
                    )
                    authority = authority.copy(host = candidate.next)
                }
                FixtureState.Unknown -> {
                    val claimed = AndroidHostDurableAggregatePolicy.claimEffect(
                        authority.host,
                        effectID(key),
                        "unknown-worker",
                        NOW - 50,
                        NOW - 100,
                    )
                    authority = authority.copy(host = claimed.next)
                    val capability = requireNotNull(claimed.claim)
                    val expired = AndroidHostDurableAggregatePolicy.expireEffectToUnknown(
                        aggregate = authority.host,
                        effectID = effectID(key),
                        proof = AndroidHostCommandEffectProof(
                            proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(
                                capability,
                                AndroidHostCommandEffectProofOutcome.Unknown,
                            ),
                            claim = capability,
                            outcome = AndroidHostCommandEffectProofOutcome.Unknown,
                            observedUnixMs = NOW - 50,
                            externalWitnessID = "process:lease-expired",
                            detail = "effect outcome needs reconciliation",
                        ),
                        nowUnixMs = NOW - 50,
                    )
                    authority = authority.copy(host = expired.next)
                }
            }
        }
        return authority
    }

    private fun command(key: String): AndroidHostCommandRecord {
        val ref = fixtureCommandRef(key)
        return AndroidHostCommandRecord(
            ref = ref,
            canonicalPayload = "{}",
            phase = AndroidHostCommandPhase.Preparing,
            state = AndroidHostCommandState.Running,
            createdUnixMs = ref.createdUnixMs,
            updatedUnixMs = ref.createdUnixMs,
            terminalUnixMs = null,
        )
    }

    private fun fixtureCommandRef(key: String): AndroidHostCommandRef {
        val nonce = sha256(key.toByteArray()).take(32)
        return AndroidHostCommandRef(
            logicalID = "m1:${NOW - 2_000}:${NOW + 60_000}:$nonce",
            operation = AndroidHostCommandOperation.UpdateUiPreferences,
            payloadFingerprint = EMPTY_PAYLOAD_FINGERPRINT,
            createdUnixMs = NOW - 2_000,
            expiresUnixMs = NOW + 60_000,
        )
    }

    private fun effectID(key: String): String = "e1:${sha256("effect:$key".toByteArray()).take(32)}"

    private fun AndroidPlatformStateAuthority.commandRef(key: String): AndroidHostCommandRef =
        host.commands.values.single { it.ref == fixtureCommandRef(key) }.ref

    private fun AndroidPlatformStateAuthority.effect(key: String): AndroidHostCommandEffect =
        host.effectHistories.getValue(commandRef(key).logicalID).single { it.effectID == effectID(key) }

    private fun AndroidPlatformStateAuthority.ticket(
        key: String,
    ): AndroidPlatformStatePostCommitWorkTicket {
        val effect = effect(key)
        return AndroidPlatformStatePostCommitWorkTicket(
            committedHostStateVersion = host.version,
            commandRef = effect.commandRef,
            effectID = effect.effectID,
            kind = effect.kind,
        )
    }

    private fun pump(
        store: FakeStore,
        handlers: Map<AndroidHostCommandEffectKind, AndroidPlatformOutboxClaimHandler>,
        clock: () -> Long = { NOW },
        reporter: AndroidPlatformOutboxPumpReporter = AndroidPlatformOutboxPumpReporter {},
        recoveryWakeScheduler: AndroidPlatformDurableRecoveryWakeScheduler =
            AndroidPlatformNoOpDurableRecoveryWakeScheduler,
        claimLeasePolicy: AndroidPlatformOutboxClaimLeasePolicy =
            AndroidPlatformOutboxClaimLeasePolicy.fixed(LEASE_DURATION),
        repository: AndroidPlatformStateRepository = AndroidPlatformStateRepository(store),
    ): AndroidPlatformOutboxPump {
        return AndroidPlatformOutboxPump(
            repository = repository,
            claimCoordinator = AndroidPlatformOutboxClaimCoordinator(repository),
            handlers = handlers,
            clock = clock,
            leaseOwner = LEASE_OWNER,
            claimLeasePolicy = claimLeasePolicy,
            recoveryWakeScheduler = recoveryWakeScheduler,
            reporter = reporter,
        )
    }

    private fun advanceNativeReadyAttempt(repository: AndroidPlatformStateRepository) {
        val ready = repository.snapshotAuthority()
        val claimed = AndroidHostDurableAggregatePolicy.claimEffect(
            aggregate = ready.host,
            effectID = ready.singleEffect().effectID,
            leaseOwner = "direct-native-writer",
            leaseUntilUnixMs = NOW + 10_000,
            nowUnixMs = NOW + 1,
        )
        val claimedAuthority = repository.commit(claimed.commitFrom(ready))
        val claim = requireNotNull(claimed.claim)
        val proof = AndroidHostCommandEffectProof(
            proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(
                claim,
                AndroidHostCommandEffectProofOutcome.NotApplied,
            ),
            claim = claim,
            outcome = AndroidHostCommandEffectProofOutcome.NotApplied,
            observedUnixMs = NOW + 2,
            externalWitnessID = "native:test:not-applied",
        )
        val released = AndroidHostDurableAggregatePolicy.releaseClaimNotApplied(
            aggregate = claimedAuthority.host,
            effectID = claim.effectID,
            proof = proof,
            nowUnixMs = NOW + 3,
        )
        repository.commit(released.commitFrom(claimedAuthority))
    }

    private fun AndroidHostDurableCasCandidate.commitFrom(
        current: AndroidPlatformStateAuthority,
    ) = AndroidPlatformStateAuthorityCommit(
        expectedHostStateVersion = expectedVersion,
        expectedArtifactFence = expectedArtifactFence,
        authority = current.copy(
            host = next,
            dedupeFloorUnixMs = next.dedupeFloorUnixMs,
        ),
    )

    private fun nativeReadyAuthority(): AndroidPlatformStateAuthority {
        val coreVersion = AndroidCoreStateVersion("s1:${"9".repeat(32)}", 1)
        val config = "{}"
        val cursor = AndroidTunnelSessionCursor(
            ref = AndroidTunnelSessionRef("a".repeat(64), 1),
            revision = 1,
            updatedUnixMs = NOW - 10,
        )
        val descriptor = AndroidTunnelArtifactDescriptor(
            content = AndroidTunnelArtifactContentIdentity(sha256(config.toByteArray()), 2),
            provenance = AndroidTunnelArtifactProvenance(coreVersion, smartRouting = true),
        )
        val commandRef = AndroidHostCommandRef(
            logicalID = "m1:${NOW - 2_000}:${NOW + 60_000}:${"b".repeat(32)}",
            operation = AndroidHostCommandOperation.StartTunnel,
            payloadFingerprint = EMPTY_PAYLOAD_FINGERPRINT,
            createdUnixMs = NOW - 2_000,
            expiresUnixMs = NOW + 60_000,
        )
        val command = AndroidHostCommandRecord(
            ref = commandRef,
            canonicalPayload = config,
            phase = AndroidHostCommandPhase.Dispatched,
            state = AndroidHostCommandState.Running,
            createdUnixMs = commandRef.createdUnixMs,
            updatedUnixMs = NOW - 2,
            terminalUnixMs = null,
            targetSession = cursor,
        )
        val effect = AndroidHostCommandEffectPolicy.ready(
            effectID = NATIVE_EFFECT_ID,
            commandRef = commandRef,
            kind = AndroidHostCommandEffectKind.StartNativeTunnel,
            desiredSession = cursor,
            desiredArtifact = descriptor,
            nowUnixMs = NOW - 2,
        )
        val history = listOf(effect)
        return AndroidPlatformStateAuthority(
            host = AndroidHostDurableAggregate(
                version = VERSION,
                commands = mapOf(commandRef.logicalID to command),
                effectHistories = mapOf(commandRef.logicalID to history),
                lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(
                    AndroidHostLifecycleOwner(command, history),
                    null,
                ),
                artifactLifecycle = AndroidTunnelArtifactLifecycle.dispatchPrepared(
                    AndroidTunnelArtifactLifecycle.prepareStart(
                        AndroidTunnelArtifactLifecycle.empty(),
                        descriptor,
                    ),
                    cursor,
                ),
                tunnelPhase = AndroidTunnelSessionPhase.Active,
                dedupeFloorUnixMs = 1,
            ),
            tunnelSession = AndroidTunnelSession(
                phase = AndroidTunnelSessionPhase.Active,
                ref = cursor.ref,
                revision = cursor.revision,
                config = config,
                configHash = descriptor.sha256,
                configCoreStateVersion = coreVersion,
                profileID = "native-profile",
                smartRouting = true,
                clashPort = 39_100,
                updatedAt = cursor.updatedUnixMs,
                runtimeApply = AndroidRuntimeApplyOutcome.pending(coreVersion),
            ),
            corruptTunnelSnapshot = null,
            preferences = AndroidPlatformPreferences("zh-CN", true, 1),
            permissionRequests = emptyList(),
            dedupeFloorUnixMs = 1,
        )
    }

    private fun AndroidPlatformStateAuthority.singleEffect(): AndroidHostCommandEffect =
        host.effectHistories.values.flatten().single()

    private fun AndroidPlatformStateAuthority.singleTicket(): AndroidPlatformStatePostCommitWorkTicket {
        val effect = singleEffect()
        return AndroidPlatformStatePostCommitWorkTicket(
            committedHostStateVersion = host.version,
            commandRef = effect.commandRef,
            effectID = effect.effectID,
            kind = effect.kind,
        )
    }

    private fun waitUntil(condition: () -> Boolean) {
        val deadline = System.nanoTime() + TimeUnit.SECONDS.toNanos(5)
        while (!condition()) {
            if (System.nanoTime() >= deadline) error("condition did not become true")
            Thread.yield()
        }
    }

    private fun sha256(bytes: ByteArray): String = MessageDigest.getInstance("SHA-256")
        .digest(bytes)
        .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) }

    private enum class FixtureState {
        Ready,
        ActiveClaim,
        ExpiredClaim,
        Unknown,
    }

    private class RecordingReporter : AndroidPlatformOutboxPumpReporter {
        val events = CopyOnWriteArrayList<AndroidPlatformOutboxPumpReport>()
        override fun report(event: AndroidPlatformOutboxPumpReport) {
            events += event
        }
    }

    private class FakeStore(
        initial: AndroidPlatformStateAuthority,
        conflictsRemaining: Int = 0,
        private val onCommitAttempt: () -> Unit = {},
    ) : AndroidPlatformStateStore {
        @Volatile
        var current = initial
            private set
        private var conflictsRemaining = conflictsRemaining
        var commitAttempts = 0
            private set
        var successfulCommits = 0
            private set

        @Synchronized
        override fun load(): AndroidPlatformStateAuthority = current

        override fun installIfAbsent(
            initial: AndroidPlatformStateAuthorityInstall,
        ): AndroidPlatformStateInstallResult = AndroidPlatformStateInstallResult.AlreadyInstalled(current)

        @Synchronized
        override fun commit(
            candidate: AndroidPlatformStateAuthorityCommit,
        ): AndroidPlatformStateCommitResult {
            commitAttempts += 1
            onCommitAttempt()
            if (conflictsRemaining > 0) {
                conflictsRemaining -= 1
                current = current.copy(
                    host = current.host.copy(
                        version = AndroidHostStateVersion(
                            current.host.version.lineage,
                            current.host.version.generation + 1,
                        ),
                    ),
                )
                return AndroidPlatformStateCommitResult.Conflict(current.host.version)
            }
            if (
                candidate.expectedHostStateVersion != current.host.version ||
                candidate.expectedArtifactFence != AndroidTunnelArtifactLifecycle.ownerFence(
                    current.host.artifactLifecycle,
                )
            ) {
                return AndroidPlatformStateCommitResult.Conflict(current.host.version)
            }
            current = candidate.authority
            successfulCommits += 1
            return AndroidPlatformStateCommitResult.Committed(current.host.version)
        }

        override fun readArtifact(identity: AndroidTunnelArtifactContentIdentity): ByteArray? = null

        override fun commitPermissionResult(
            expectedHostStateVersion: AndroidHostStateVersion,
            requestCode: Int,
            expectedSessionRef: AndroidTunnelSessionRef,
            expectedRequestedUnixMs: Long,
            granted: Boolean,
        ): AndroidPlatformPermissionResultCommitResult =
            AndroidPlatformPermissionResultCommitResult.Conflict(current.host.version)

        override fun close() = Unit
    }

    private companion object {
        const val NOW = 1_735_689_600_000L
        const val LEASE_DURATION = 30_000L
        const val LEASE_OWNER = "android-outbox-pump"
        const val NATIVE_EFFECT_ID = "e1:dddddddddddddddddddddddddddddddd"
        const val EMPTY_PAYLOAD_FINGERPRINT =
            "sha256:44136fa355b3678a1146ad16f7e8649e94fb4fc21fe77e8310c060f61caaff8a"
        val VERSION = AndroidHostStateVersion("h1:${"1".repeat(32)}", 1)
    }
}
