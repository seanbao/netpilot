package app.netpilot.android

import androidx.work.ExistingPeriodicWorkPolicy
import androidx.work.ExistingWorkPolicy
import androidx.work.PeriodicWorkRequest
import androidx.work.WorkRequest
import java.io.IOException
import java.security.MessageDigest
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import java.util.concurrent.atomic.AtomicLong
import java.util.concurrent.atomic.AtomicReference
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidPlatformDurableRecoveryWakeTest {
    @Test
    fun `arm request and Work input carry provenance but no execution authority`() {
        val request = armRequest()
        val values = AndroidPlatformDurableRecoveryWakeDataContract.effect(request).keyValueMap

        assertEquals(
            AndroidPlatformDurableRecoveryWakeTargetDecodeResult.Valid(
                AndroidPlatformDurableRecoveryWakeTarget.ExactEffect(
                    effectID = request.effectID,
                    nextAttempt = request.nextAttempt,
                    leaseUntilUnixMs = request.leaseUntilUnixMs,
                ),
            ),
            AndroidPlatformDurableRecoveryWakeDataContract.decode(values),
        )
        assertEquals(4, values.size)
        assertTrue(values.keys.none { key ->
            key.contains("token", ignoreCase = true) ||
                key.contains("artifact", ignoreCase = true) ||
                key.contains("command", ignoreCase = true)
        })
    }

    @Test
    fun `arm request rejects malformed identity non-native kind attempt and lease`() {
        assertThrows(IllegalArgumentException::class.java) {
            armRequest().copy(effectID = "wrong")
        }
        assertThrows(IllegalArgumentException::class.java) {
            armRequest().copy(kind = AndroidHostCommandEffectKind.PublishNotification)
        }
        assertThrows(IllegalArgumentException::class.java) {
            armRequest().copy(nextAttempt = 0)
        }
        assertThrows(IllegalArgumentException::class.java) {
            armRequest().copy(leaseUntilUnixMs = 0)
        }
    }

    @Test
    fun `decision-cache expiry input round trips one exact durable timer target`() {
        val request = expiryRequest()
        val values = AndroidPlatformDurableRecoveryWakeDataContract
            .decisionCacheExpiry(request)
            .keyValueMap

        assertEquals(
            AndroidPlatformDurableRecoveryWakeTargetDecodeResult.DecisionCacheExpiry(
                AndroidPlatformDecisionCacheExpiryWakeTarget(
                    profileID = request.profileID,
                    sourceStateVersion = request.sourceStateVersion,
                    provenance = request.provenance,
                    deadlineUnixMs = request.deadlineUnixMs,
                ),
            ),
            AndroidPlatformDurableRecoveryWakeDataContract.decode(values),
        )
        assertEquals(10, values.size)
        assertTrue(values.keys.none { key ->
            key.contains("artifact", ignoreCase = true) ||
                key.contains("command", ignoreCase = true) ||
                key.contains("claim", ignoreCase = true)
        })

        assertTrue(
            AndroidPlatformDurableRecoveryWakeDataContract.decode(
                values + ("unexpected" to "field"),
            ) is AndroidPlatformDurableRecoveryWakeTargetDecodeResult.Invalid,
        )
        assertTrue(
            AndroidPlatformDurableRecoveryWakeDataContract.decode(
                values + ("netpilot_recovery_deadline_unix_ms" to 0L),
            ) is AndroidPlatformDurableRecoveryWakeTargetDecodeResult.Invalid,
        )
    }

    @Test
    fun `decision-cache expiry input keeps Core-only provenance exact`() {
        val request = expiryRequest().copy(
            provenance = AndroidPlatformDecisionCacheExpiryWakeProvenance.CoreOnly,
        )
        val values = AndroidPlatformDurableRecoveryWakeDataContract
            .decisionCacheExpiry(request)
            .keyValueMap

        assertEquals(6, values.size)
        assertEquals(
            AndroidPlatformDurableRecoveryWakeTargetDecodeResult.DecisionCacheExpiry(
                AndroidPlatformDecisionCacheExpiryWakeTarget(
                    profileID = request.profileID,
                    sourceStateVersion = request.sourceStateVersion,
                    provenance = AndroidPlatformDecisionCacheExpiryWakeProvenance.CoreOnly,
                    deadlineUnixMs = request.deadlineUnixMs,
                ),
            ),
            AndroidPlatformDurableRecoveryWakeDataContract.decode(values),
        )
        assertTrue(
            AndroidPlatformDurableRecoveryWakeDataContract.decode(
                values + ("netpilot_recovery_session_token" to "3".repeat(64)),
            ) is AndroidPlatformDurableRecoveryWakeTargetDecodeResult.Invalid,
        )
    }

    @Test
    fun `decision-cache expiry request rejects malformed profile cursor and deadline`() {
        assertThrows(IllegalArgumentException::class.java) {
            expiryRequest().copy(profileID = " profile-a")
        }
        assertThrows(IllegalArgumentException::class.java) {
            expiryRequest().copy(
                provenance = AndroidPlatformDecisionCacheExpiryWakeProvenance.Session(
                    expiryCursor().copy(
                        ref = AndroidTunnelSessionRef("0".repeat(64), 7),
                    ),
                ),
            )
        }
        assertThrows(IllegalArgumentException::class.java) {
            expiryRequest().copy(deadlineUnixMs = 0)
        }
    }

    @Test
    fun `stable Work identities bind exact effect and periodic safety net`() {
        assertEquals(
            "netpilot-durable-recovery-effect-v1:$EFFECT_ID",
            AndroidPlatformDurableRecoveryWakeWorkIdentity.effectWorkName(EFFECT_ID),
        )
        assertEquals(
            "netpilot-durable-recovery-effect:$EFFECT_ID",
            AndroidPlatformDurableRecoveryWakeWorkIdentity.effectTag(EFFECT_ID),
        )
        assertEquals(
            "netpilot-durable-recovery-safety-net-v1",
            AndroidPlatformDurableRecoveryWakeWorkIdentity.SAFETY_NET_WORK_NAME,
        )
        assertEquals(
            "netpilot-durable-recovery-owner-free-v1",
            AndroidPlatformDurableRecoveryWakeWorkIdentity.OWNER_FREE_WORK_NAME,
        )
        assertEquals(
            "netpilot-durable-recovery-owner-free",
            AndroidPlatformDurableRecoveryWakeWorkIdentity.OWNER_FREE_WAKE_TAG,
        )

        val expiry = expiryRequest()
        val exactName = AndroidPlatformDurableRecoveryWakeWorkIdentity
            .decisionCacheExpiryWorkName(expiry)
        val exactTag = AndroidPlatformDurableRecoveryWakeWorkIdentity
            .decisionCacheExpiryTag(expiry)
        assertTrue(exactName.startsWith("netpilot-durable-recovery-decision-cache-expiry-v2:"))
        assertTrue(exactTag.startsWith("netpilot-durable-recovery-decision-cache-expiry:"))
        assertEquals(exactName, AndroidPlatformDurableRecoveryWakeWorkIdentity
            .decisionCacheExpiryWorkName(expiry.copy()))
        assertTrue(
            exactName != AndroidPlatformDurableRecoveryWakeWorkIdentity
                .decisionCacheExpiryWorkName(
                    expiry.copy(
                        provenance = AndroidPlatformDecisionCacheExpiryWakeProvenance.CoreOnly,
                    ),
                ),
        )
        assertTrue(
            exactName != AndroidPlatformDurableRecoveryWakeWorkIdentity
                .decisionCacheExpiryWorkName(expiry.copy(deadlineUnixMs = expiry.deadlineUnixMs + 1)),
        )
        assertTrue(
            exactName != AndroidPlatformDurableRecoveryWakeWorkIdentity
                .decisionCacheExpiryWorkName(
                    expiry.copy(
                        sourceStateVersion = expiry.sourceStateVersion.copy(
                            generation = expiry.sourceStateVersion.generation + 1,
                        ),
                    ),
                ),
        )
        assertTrue(
            exactName != AndroidPlatformDurableRecoveryWakeWorkIdentity
                .decisionCacheExpiryWorkName(
                    expiry.copy(
                        provenance = AndroidPlatformDecisionCacheExpiryWakeProvenance.Session(
                            expiryCursor().copy(
                                revision = expiryCursor().revision + 1,
                            ),
                        ),
                    ),
                ),
        )
    }

    @Test
    fun `request factory binds exact periodic and owner-free Work contracts`() {
        val arm = armRequest()
        val exact = AndroidPlatformDurableRecoveryWakeWorkRequestFactory.exactEffect(arm)
        val periodic = AndroidPlatformDurableRecoveryWakeWorkRequestFactory.safetyNet()
        val ownerFree = AndroidPlatformDurableRecoveryWakeWorkRequestFactory.ownerFree()
        val retained = AndroidPlatformDurableRecoveryWakeWorkRequestFactory.retainedNativeEffects()

        assertEquals(
            AndroidPlatformDurableRecoveryWakeWorkIdentity.effectWorkName(EFFECT_ID),
            exact.uniqueWorkName,
        )
        assertEquals(ExistingWorkPolicy.REPLACE, exact.existingWorkPolicy)
        assertEquals(
            setOf(
                AndroidPlatformDurableRecoveryWakeWorkIdentity.RECOVERY_WORK_TAG,
                AndroidPlatformDurableRecoveryWakeWorkIdentity.effectTag(EFFECT_ID),
            ),
            exact.tags,
        )
        assertEquals(
            AndroidPlatformDurableRecoveryWakeDataContract.effect(arm).keyValueMap,
            exact.inputData.keyValueMap,
        )
        assertEquals(WorkRequest.MIN_BACKOFF_MILLIS, exact.backoffDelayMs)
        assertEquals(0L, exact.initialDelayMs)

        assertEquals(
            AndroidPlatformDurableRecoveryWakeWorkIdentity.SAFETY_NET_WORK_NAME,
            periodic.uniqueWorkName,
        )
        assertEquals(ExistingPeriodicWorkPolicy.KEEP, periodic.existingWorkPolicy)
        assertEquals(
            setOf(
                AndroidPlatformDurableRecoveryWakeWorkIdentity.RECOVERY_WORK_TAG,
                AndroidPlatformDurableRecoveryWakeWorkIdentity.SAFETY_NET_TAG,
            ),
            periodic.tags,
        )
        assertEquals(
            AndroidPlatformDurableRecoveryWakeDataContract.all().keyValueMap,
            periodic.inputData.keyValueMap,
        )
        assertEquals(WorkRequest.MIN_BACKOFF_MILLIS, periodic.backoffDelayMs)
        assertEquals(
            PeriodicWorkRequest.MIN_PERIODIC_INTERVAL_MILLIS,
            periodic.repeatIntervalMs,
        )
        assertEquals(periodic.repeatIntervalMs, periodic.initialDelayMs)

        assertEquals(
            AndroidPlatformDurableRecoveryWakeWorkIdentity.OWNER_FREE_WORK_NAME,
            ownerFree.uniqueWorkName,
        )
        assertEquals(ExistingWorkPolicy.REPLACE, ownerFree.existingWorkPolicy)
        assertEquals(
            setOf(
                AndroidPlatformDurableRecoveryWakeWorkIdentity.RECOVERY_WORK_TAG,
                AndroidPlatformDurableRecoveryWakeWorkIdentity.OWNER_FREE_WAKE_TAG,
            ),
            ownerFree.tags,
        )
        assertEquals(
            AndroidPlatformDurableRecoveryWakeDataContract.all().keyValueMap,
            ownerFree.inputData.keyValueMap,
        )
        assertEquals(WorkRequest.MIN_BACKOFF_MILLIS, ownerFree.backoffDelayMs)
        assertEquals(0L, ownerFree.initialDelayMs)
        assertEquals(ownerFree.uniqueWorkName, retained.uniqueWorkName)
        assertEquals(ownerFree.inputData, retained.inputData)
        assertEquals(ownerFree.tags, retained.tags)
        assertEquals(ownerFree.purpose, retained.purpose)
        assertEquals(ExistingWorkPolicy.KEEP, retained.existingWorkPolicy)

    }

    @Test
    fun `only an immediate exact effect is expedited on API 31 and newer`() {
        val exact = AndroidPlatformDurableRecoveryWakeWorkRequestFactory.exactEffect(armRequest())
        val delayedExact = exact.copy(initialDelayMs = 1)
        val delayedDecisionCache = AndroidPlatformDurableRecoveryWakeWorkRequestFactory
            .decisionCacheExpiry(expiryRequest(), nowUnixMs = 70_000)
        val overdueDecisionCache = AndroidPlatformDurableRecoveryWakeWorkRequestFactory
            .decisionCacheExpiry(
                expiryRequest(),
                nowUnixMs = expiryRequest().deadlineUnixMs + 1,
            )
        val ownerFree = AndroidPlatformDurableRecoveryWakeWorkRequestFactory.ownerFree()
        val periodic = AndroidPlatformDurableRecoveryWakeWorkRequestFactory.safetyNet()

        assertEquals(
            AndroidPlatformDurableRecoveryWakeWorkSpec.OneTimePurpose.ExactEffect,
            exact.purpose,
        )
        assertTrue(AndroidPlatformDurableRecoveryWakeExpeditedPolicy.shouldSetExpedited(exact, 31))
        assertTrue(AndroidPlatformDurableRecoveryWakeExpeditedPolicy.shouldSetExpedited(exact, 35))
        assertFalse(AndroidPlatformDurableRecoveryWakeExpeditedPolicy.shouldSetExpedited(exact, 30))
        assertFalse(
            AndroidPlatformDurableRecoveryWakeExpeditedPolicy.shouldSetExpedited(delayedExact, 35),
        )
        assertFalse(
            AndroidPlatformDurableRecoveryWakeExpeditedPolicy.shouldSetExpedited(
                delayedDecisionCache,
                35,
            ),
        )
        assertEquals(0L, overdueDecisionCache.initialDelayMs)
        assertFalse(
            AndroidPlatformDurableRecoveryWakeExpeditedPolicy.shouldSetExpedited(
                overdueDecisionCache,
                35,
            ),
        )
        assertEquals(0L, ownerFree.initialDelayMs)
        assertFalse(
            AndroidPlatformDurableRecoveryWakeExpeditedPolicy.shouldSetExpedited(ownerFree, 35),
        )
        assertFalse(
            AndroidPlatformDurableRecoveryWakeExpeditedPolicy.shouldSetExpedited(periodic, 35),
        )
    }

    @Test
    fun `decision-cache expiry request factory preserves every exact target without profile replacement`() {
        val request = expiryRequest()
        val exact = AndroidPlatformDurableRecoveryWakeWorkRequestFactory
            .decisionCacheExpiry(request, nowUnixMs = 70_000)
        val later = AndroidPlatformDurableRecoveryWakeWorkRequestFactory
            .decisionCacheExpiry(
                request.copy(deadlineUnixMs = request.deadlineUnixMs + 10_000),
                nowUnixMs = 70_000,
            )
        val overdue = AndroidPlatformDurableRecoveryWakeWorkRequestFactory
            .decisionCacheExpiry(request, nowUnixMs = request.deadlineUnixMs + 1)

        assertEquals(
            AndroidPlatformDurableRecoveryWakeWorkIdentity.decisionCacheExpiryWorkName(request),
            exact.uniqueWorkName,
        )
        assertTrue(exact.uniqueWorkName != later.uniqueWorkName)
        assertEquals(ExistingWorkPolicy.KEEP, exact.existingWorkPolicy)
        assertEquals(request.deadlineUnixMs - 70_000, exact.initialDelayMs)
        assertEquals(0L, overdue.initialDelayMs)
        assertEquals(
            AndroidPlatformDurableRecoveryWakeDataContract.decisionCacheExpiry(request).keyValueMap,
            exact.inputData.keyValueMap,
        )
        assertEquals(
            setOf(
                AndroidPlatformDurableRecoveryWakeWorkIdentity.RECOVERY_WORK_TAG,
                AndroidPlatformDurableRecoveryWakeWorkIdentity.decisionCacheExpiryTag(request),
            ),
            exact.tags,
        )
        assertThrows(IllegalArgumentException::class.java) {
            AndroidPlatformDurableRecoveryWakeWorkRequestFactory
                .decisionCacheExpiry(request, nowUnixMs = 0)
        }
    }

    @Test
    fun `exact arm confirms periodic KEEP before exact REPLACE`() {
        val port = FakeRecoveryWakeWorkPort()
        val scheduler = AndroidWorkManagerDurableRecoveryWakeScheduler(port)

        scheduler.arm(armRequest())

        assertEquals(
            listOf(
                "enqueue:${AndroidPlatformDurableRecoveryWakeWorkIdentity.SAFETY_NET_WORK_NAME}",
                "await:${AndroidPlatformDurableRecoveryWakeWorkIdentity.SAFETY_NET_WORK_NAME}",
                "enqueue:${AndroidPlatformDurableRecoveryWakeWorkIdentity.effectWorkName(EFFECT_ID)}",
                "await:${AndroidPlatformDurableRecoveryWakeWorkIdentity.effectWorkName(EFFECT_ID)}",
            ),
            port.events,
        )
        assertEquals(ExistingPeriodicWorkPolicy.KEEP, port.periodic().existingWorkPolicy)
        assertEquals(ExistingWorkPolicy.REPLACE, port.oneTime().existingWorkPolicy)
    }

    @Test
    fun `local deadline is armed only after every persistent exact wake is confirmed`() {
        val port = FakeRecoveryWakeWorkPort()
        val scheduler = AndroidWorkManagerDurableRecoveryWakeScheduler(
            workPort = port,
            localDeadlineArmPort = AndroidPlatformDurableRecoveryLocalDeadlineArmPort { request ->
                port.events += "local:${request.effectID}:${request.nextAttempt}"
            },
        )

        scheduler.arm(armRequest())

        assertEquals(
            "local:$EFFECT_ID:2",
            port.events.last(),
        )

        val failedPort = FakeRecoveryWakeWorkPort(
            RecoveryWakeFailure(1, RecoveryWakeFailurePhase.Await),
        )
        var localArms = 0
        val failed = AndroidWorkManagerDurableRecoveryWakeScheduler(
            workPort = failedPort,
            localDeadlineArmPort = AndroidPlatformDurableRecoveryLocalDeadlineArmPort {
                localArms += 1
            },
        )
        assertThrows(IllegalStateException::class.java) { failed.arm(armRequest()) }
        assertEquals(0, localArms)
    }

    @Test
    fun `deadline rejection leaves the confirmed periodic wake and blocks exact claim wake`() {
        val port = FakeRecoveryWakeWorkPort()
        var deadlineArmCount = 0
        val scheduler = AndroidWorkManagerDurableRecoveryWakeScheduler(
            workPort = port,
            deadlineArmPort = AndroidPlatformDurableRecoveryDeadlineArmPort {
                deadlineArmCount += 1
                throw IllegalStateException("deadline arm failed")
            },
        )

        assertThrows(IllegalStateException::class.java) { scheduler.arm(armRequest()) }

        assertEquals(1, deadlineArmCount)
        assertEquals(
            listOf(
                "enqueue:${AndroidPlatformDurableRecoveryWakeWorkIdentity.SAFETY_NET_WORK_NAME}",
                "await:${AndroidPlatformDurableRecoveryWakeWorkIdentity.SAFETY_NET_WORK_NAME}",
            ),
            port.events,
        )
        assertEquals(ExistingPeriodicWorkPolicy.KEEP, port.periodic().existingWorkPolicy)
    }

    @Test
    fun `direct recovery keeps WorkManager factory closed until terminal then flushes every wake`() {
        val port = FakeRecoveryWakeWorkPort()
        val barrier = AndroidPlatformDirectRecoveryWorkManagerBarrier(timeoutMs = 1_000)
        val deferral = BarrierDeferral(barrier)
        var workPortConstructions = 0
        var deadlineArms = 0
        assertEquals(1_100L, barrier.activate(DIRECT_SESSION, nowMonotonicMs = 100))
        val scheduler = AndroidWorkManagerDurableRecoveryWakeScheduler(
            workPortFactory = {
                workPortConstructions += 1
                port
            },
            clock = { 70_000 },
            deadlineArmPort = AndroidPlatformDurableRecoveryDeadlineArmPort {
                deadlineArms += 1
            },
            directRecoveryDeferral = deferral,
        )

        scheduler.arm(armRequest())
        scheduler.armAllNativeEffects()
        scheduler.armDecisionCacheExpiry(expiryRequest())

        assertEquals(1, deadlineArms)
        assertEquals(0, workPortConstructions)
        assertTrue(port.events.isEmpty())

        assertTrue(barrier.resolveTerminal(DIRECT_SESSION))
        assertEquals(1, workPortConstructions)
        assertEquals(
            listOf(
                AndroidPlatformDurableRecoveryWakeWorkIdentity.SAFETY_NET_WORK_NAME,
                AndroidPlatformDurableRecoveryWakeWorkIdentity.effectWorkName(EFFECT_ID),
                AndroidPlatformDurableRecoveryWakeWorkIdentity.OWNER_FREE_WORK_NAME,
                AndroidPlatformDurableRecoveryWakeWorkIdentity
                    .decisionCacheExpiryWorkName(expiryRequest()),
            ),
            port.enqueued.map { request -> request.uniqueWorkName },
        )
    }

    @Test
    fun `direct recovery distinct effect churn collapses to one authority wide wake`() {
        val port = FakeRecoveryWakeWorkPort()
        val barrier = AndroidPlatformDirectRecoveryWorkManagerBarrier(
            timeoutMs = 1_000,
            maxDeferredCallbacks = 4,
        )
        var deadlineArms = 0
        barrier.activate(DIRECT_SESSION, nowMonotonicMs = 100)
        val scheduler = AndroidWorkManagerDurableRecoveryWakeScheduler(
            workPortFactory = { port },
            clock = { 70_000 },
            deadlineArmPort = AndroidPlatformDurableRecoveryDeadlineArmPort {
                deadlineArms += 1
            },
            directRecoveryDeferral = BarrierDeferral(barrier),
        )

        repeat(10_000) { index ->
            scheduler.arm(
                armRequest().copy(
                    effectID = "e1:${index.toString(16).padStart(32, '0')}",
                ),
            )
        }

        assertEquals(10_000, deadlineArms)
        assertEquals(0, port.enqueued.size)
        assertTrue(barrier.overflowedForTests())
        assertTrue(barrier.deferredCountForTests() <= 4)

        assertTrue(barrier.resolveTerminal(DIRECT_SESSION))
        assertEquals(
            listOf(
                AndroidPlatformDurableRecoveryWakeWorkIdentity.SAFETY_NET_WORK_NAME,
                AndroidPlatformDurableRecoveryWakeWorkIdentity.OWNER_FREE_WORK_NAME,
            ),
            port.enqueued.map { request -> request.uniqueWorkName },
        )
    }

    @Test
    fun `WorkManager opening lease rejects a direct activation from the lazy factory gap`() {
        val port = FakeRecoveryWakeWorkPort()
        val barrier = AndroidPlatformDirectRecoveryWorkManagerBarrier(timeoutMs = 1_000)
        var admissionDuringFactory: AndroidPlatformDirectRecoveryColdLaunchAdmission? = null
        var workManagerInitialized = false
        val coordinator = AndroidPlatformDirectRecoveryWorkManagerBarrierReleaseCoordinator(
            barrier = barrier,
            sessionPrefix = "opening-race",
            canActivate = { _: String -> !workManagerInitialized },
            initializeWorkManager = { _: String -> Unit },
            requestWorkManagerRearm = { _, _, _ -> true },
            reportFailure = { _, failure -> throw failure },
        )
        val scheduler = AndroidWorkManagerDurableRecoveryWakeScheduler(
            workPortFactory = {
                workManagerInitialized = true
                admissionDuringFactory = coordinator.activateForColdLaunch(
                    context = "context-one",
                    nowMonotonicMs = 100,
                )
                port
            },
            deadlineArmPort = AndroidPlatformNoOpDurableRecoveryDeadlineArmPort,
            directRecoveryDeferral = coordinator,
        )

        scheduler.arm(armRequest())

        assertNull(admissionDuringFactory)
        assertFalse(coordinator.isActive())
        assertEquals(
            listOf(
                AndroidPlatformDurableRecoveryWakeWorkIdentity.SAFETY_NET_WORK_NAME,
                AndroidPlatformDurableRecoveryWakeWorkIdentity.effectWorkName(EFFECT_ID),
            ),
            port.confirmed.map { request -> request.uniqueWorkName },
        )
        assertNull(coordinator.activateForColdLaunch("initialized", nowMonotonicMs = 101))
        workManagerInitialized = false
        assertTrue(
            requireNotNull(
                coordinator.activateForColdLaunch("context-two", nowMonotonicMs = 102),
            ).ownsServiceLaunch,
        )
    }

    @Test
    fun `direct deadline failure never leaves an unconfirmed deferred WorkManager wake`() {
        val port = FakeRecoveryWakeWorkPort()
        val barrier = AndroidPlatformDirectRecoveryWorkManagerBarrier(timeoutMs = 1_000)
        var workPortConstructions = 0
        barrier.activate(DIRECT_SESSION, nowMonotonicMs = 100)
        val scheduler = AndroidWorkManagerDurableRecoveryWakeScheduler(
            workPortFactory = {
                workPortConstructions += 1
                port
            },
            deadlineArmPort = AndroidPlatformDurableRecoveryDeadlineArmPort {
                throw IllegalStateException("deadline arm failed")
            },
            directRecoveryDeferral = BarrierDeferral(barrier),
        )

        assertThrows(IllegalStateException::class.java) { scheduler.arm(armRequest()) }
        assertTrue(barrier.resolveFallback(DIRECT_SESSION))

        assertEquals(0, workPortConstructions)
        assertTrue(port.events.isEmpty())
    }

    @Test
    fun `confirmed periodic safety net is reused across process-local exact arms`() {
        val port = FakeRecoveryWakeWorkPort()
        val scheduler = AndroidWorkManagerDurableRecoveryWakeScheduler(port)

        scheduler.arm(armRequest())
        scheduler.armAllNativeEffects()

        assertEquals(
            1,
            port.enqueued.count {
                it.uniqueWorkName ==
                    AndroidPlatformDurableRecoveryWakeWorkIdentity.SAFETY_NET_WORK_NAME
            },
        )
        assertEquals(
            listOf(
                "enqueue:${AndroidPlatformDurableRecoveryWakeWorkIdentity.SAFETY_NET_WORK_NAME}",
                "await:${AndroidPlatformDurableRecoveryWakeWorkIdentity.SAFETY_NET_WORK_NAME}",
                "enqueue:${AndroidPlatformDurableRecoveryWakeWorkIdentity.effectWorkName(EFFECT_ID)}",
                "await:${AndroidPlatformDurableRecoveryWakeWorkIdentity.effectWorkName(EFFECT_ID)}",
                "enqueue:${AndroidPlatformDurableRecoveryWakeWorkIdentity.OWNER_FREE_WORK_NAME}",
                "await:${AndroidPlatformDurableRecoveryWakeWorkIdentity.OWNER_FREE_WORK_NAME}",
            ),
            port.events,
        )
    }

    @Test
    fun `confirmed owner-free wake is coalesced for the lifetime of one process graph`() {
        val port = FakeRecoveryWakeWorkPort()
        val scheduler = AndroidWorkManagerDurableRecoveryWakeScheduler(port)

        repeat(32) { scheduler.armAllNativeEffects() }

        assertEquals(
            1,
            port.enqueued.count {
                it.uniqueWorkName ==
                    AndroidPlatformDurableRecoveryWakeWorkIdentity.OWNER_FREE_WORK_NAME
            },
        )
        assertEquals(2, port.enqueued.size)
        assertEquals(2, port.confirmed.size)
    }

    @Test
    fun `retained process-start repair is repeatable and keeps a running owner-free Worker`() {
        val port = FakeRecoveryWakeWorkPort()
        val scheduler = AndroidWorkManagerDurableRecoveryWakeScheduler(port)

        scheduler.armRetainedNativeEffects()
        scheduler.armRetainedNativeEffects()

        assertEquals(
            listOf(
                AndroidPlatformDurableRecoveryWakeWorkIdentity.SAFETY_NET_WORK_NAME,
                AndroidPlatformDurableRecoveryWakeWorkIdentity.OWNER_FREE_WORK_NAME,
                AndroidPlatformDurableRecoveryWakeWorkIdentity.OWNER_FREE_WORK_NAME,
            ),
            port.enqueued.map { request -> request.uniqueWorkName },
        )
        val repairs = port.enqueued
            .filterIsInstance<AndroidPlatformDurableRecoveryWakeWorkSpec.OneTime>()
        assertEquals(2, repairs.size)
        assertTrue(repairs.all { it.existingWorkPolicy == ExistingWorkPolicy.KEEP })
        assertEquals(3, port.confirmed.size)
    }

    @Test
    fun `failed owner-free confirmation remains retryable instead of poisoning coalescing`() {
        RecoveryWakeFailurePhase.entries.forEach { phase ->
            val port = FakeRecoveryWakeWorkPort(
                failure = RecoveryWakeFailure(requestIndex = 1, phase = phase),
            )
            val scheduler = AndroidWorkManagerDurableRecoveryWakeScheduler(port)

            assertThrows(IllegalStateException::class.java) {
                scheduler.armAllNativeEffects()
            }
            scheduler.armAllNativeEffects()
            scheduler.armAllNativeEffects()

            assertEquals(3, port.enqueued.size)
            assertEquals(
                2,
                port.enqueued.count {
                    it.uniqueWorkName ==
                        AndroidPlatformDurableRecoveryWakeWorkIdentity.OWNER_FREE_WORK_NAME
                },
            )
            assertEquals(2, port.confirmed.size)
        }
    }

    @Test
    fun `owner-free arm confirms periodic KEEP before owner-free REPLACE`() {
        val port = FakeRecoveryWakeWorkPort()
        val scheduler = AndroidWorkManagerDurableRecoveryWakeScheduler(port)

        scheduler.armAllNativeEffects()

        assertEquals(
            listOf(
                "enqueue:${AndroidPlatformDurableRecoveryWakeWorkIdentity.SAFETY_NET_WORK_NAME}",
                "await:${AndroidPlatformDurableRecoveryWakeWorkIdentity.SAFETY_NET_WORK_NAME}",
                "enqueue:${AndroidPlatformDurableRecoveryWakeWorkIdentity.OWNER_FREE_WORK_NAME}",
                "await:${AndroidPlatformDurableRecoveryWakeWorkIdentity.OWNER_FREE_WORK_NAME}",
            ),
            port.events,
        )
        assertEquals(ExistingPeriodicWorkPolicy.KEEP, port.periodic().existingWorkPolicy)
        assertEquals(ExistingWorkPolicy.REPLACE, port.oneTime().existingWorkPolicy)
    }

    @Test
    fun `decision-cache expiry arm confirms periodic before its delayed exact obligation`() {
        val port = FakeRecoveryWakeWorkPort()
        val request = expiryRequest()
        val scheduler = AndroidWorkManagerDurableRecoveryWakeScheduler(
            workPort = port,
            clock = { 70_000 },
        )

        scheduler.armDecisionCacheExpiry(request)

        assertEquals(
            listOf(
                "enqueue:${AndroidPlatformDurableRecoveryWakeWorkIdentity.SAFETY_NET_WORK_NAME}",
                "await:${AndroidPlatformDurableRecoveryWakeWorkIdentity.SAFETY_NET_WORK_NAME}",
                "enqueue:${AndroidPlatformDurableRecoveryWakeWorkIdentity.decisionCacheExpiryWorkName(request)}",
                "await:${AndroidPlatformDurableRecoveryWakeWorkIdentity.decisionCacheExpiryWorkName(request)}",
            ),
            port.events,
        )
        assertEquals(ExistingPeriodicWorkPolicy.KEEP, port.periodic().existingWorkPolicy)
        assertEquals(ExistingWorkPolicy.KEEP, port.oneTime().existingWorkPolicy)
        assertEquals(request.deadlineUnixMs - 70_000, port.oneTime().initialDelayMs)
    }

    @Test
    fun `decision-cache expiry exact failure retains its confirmed periodic safety net`() {
        RecoveryWakeFailurePhase.entries.forEach { phase ->
            val port = FakeRecoveryWakeWorkPort(
                failure = RecoveryWakeFailure(requestIndex = 1, phase = phase),
            )
            val scheduler = AndroidWorkManagerDurableRecoveryWakeScheduler(
                workPort = port,
                clock = { 70_000 },
            )

            assertThrows(IllegalStateException::class.java) {
                scheduler.armDecisionCacheExpiry(expiryRequest())
            }

            assertEquals(2, port.enqueued.size)
            assertEquals(
                listOf(AndroidPlatformDurableRecoveryWakeWorkIdentity.SAFETY_NET_WORK_NAME),
                port.confirmed.map { it.uniqueWorkName },
            )
        }
    }

    @Test
    fun `decision-cache periodic failure prevents exact expiry submission`() {
        RecoveryWakeFailurePhase.entries.forEach { phase ->
            val port = FakeRecoveryWakeWorkPort(
                failure = RecoveryWakeFailure(requestIndex = 0, phase = phase),
            )
            val scheduler = AndroidWorkManagerDurableRecoveryWakeScheduler(
                workPort = port,
                clock = { 70_000 },
            )

            assertThrows(IllegalStateException::class.java) {
                scheduler.armDecisionCacheExpiry(expiryRequest())
            }

            assertEquals(1, port.enqueued.size)
            assertTrue(port.enqueued.single() is AndroidPlatformDurableRecoveryWakeWorkSpec.Periodic)
        }
    }

    @Test
    fun `periodic enqueue or await failure prevents exact one-time submission`() {
        RecoveryWakeFailurePhase.entries.forEach { phase ->
            val port = FakeRecoveryWakeWorkPort(
                failure = RecoveryWakeFailure(requestIndex = 0, phase = phase),
            )
            val scheduler = AndroidWorkManagerDurableRecoveryWakeScheduler(port)

            assertThrows(IllegalStateException::class.java) {
                scheduler.arm(armRequest())
            }

            assertEquals(1, port.enqueued.size)
            assertTrue(port.enqueued.single() is AndroidPlatformDurableRecoveryWakeWorkSpec.Periodic)
            assertTrue(port.enqueued.none {
                it is AndroidPlatformDurableRecoveryWakeWorkSpec.OneTime
            })
        }
    }

    @Test
    fun `periodic enqueue or await failure prevents owner-free one-time submission`() {
        RecoveryWakeFailurePhase.entries.forEach { phase ->
            val port = FakeRecoveryWakeWorkPort(
                failure = RecoveryWakeFailure(requestIndex = 0, phase = phase),
            )
            val scheduler = AndroidWorkManagerDurableRecoveryWakeScheduler(port)

            assertThrows(IllegalStateException::class.java) {
                scheduler.armAllNativeEffects()
            }

            assertEquals(1, port.enqueued.size)
            assertTrue(port.enqueued.single() is AndroidPlatformDurableRecoveryWakeWorkSpec.Periodic)
            assertTrue(port.enqueued.none {
                it is AndroidPlatformDurableRecoveryWakeWorkSpec.OneTime
            })
        }
    }

    @Test
    fun `exact one-time enqueue or await failure retains confirmed periodic wake`() {
        RecoveryWakeFailurePhase.entries.forEach { phase ->
            val port = FakeRecoveryWakeWorkPort(
                failure = RecoveryWakeFailure(requestIndex = 1, phase = phase),
            )
            val scheduler = AndroidWorkManagerDurableRecoveryWakeScheduler(port)

            assertThrows(IllegalStateException::class.java) {
                scheduler.arm(armRequest())
            }

            assertEquals(2, port.enqueued.size)
            assertEquals(
                listOf(AndroidPlatformDurableRecoveryWakeWorkIdentity.SAFETY_NET_WORK_NAME),
                port.confirmed.map { it.uniqueWorkName },
            )
        }
    }

    @Test
    fun `owner-free one-time enqueue or await failure retains confirmed periodic wake`() {
        RecoveryWakeFailurePhase.entries.forEach { phase ->
            val port = FakeRecoveryWakeWorkPort(
                failure = RecoveryWakeFailure(requestIndex = 1, phase = phase),
            )
            val scheduler = AndroidWorkManagerDurableRecoveryWakeScheduler(port)

            assertThrows(IllegalStateException::class.java) {
                scheduler.armAllNativeEffects()
            }

            assertEquals(2, port.enqueued.size)
            assertEquals(
                listOf(AndroidPlatformDurableRecoveryWakeWorkIdentity.SAFETY_NET_WORK_NAME),
                port.confirmed.map { it.uniqueWorkName },
            )
        }
    }

    @Test
    fun `Worker diagnostics observe provenance and contain reporter failure`() {
        val invocation = AndroidPlatformDurableRecoveryWakeInvocation(
            recordedUnixMs = 70_001,
            processID = 123,
            workUUID = "11111111-2222-3333-4444-555555555555",
            runAttemptCount = 2,
            tags = setOf(AndroidPlatformDurableRecoveryWakeWorkIdentity.RECOVERY_WORK_TAG),
            target = exactTarget(),
        )
        val observed = AtomicReference<AndroidPlatformDurableRecoveryWakeInvocation>()
        val previous = AndroidPlatformDurableRecoveryWakeDiagnostics.install { value ->
            observed.set(value)
        }
        try {
            AndroidPlatformDurableRecoveryWakeDiagnostics.reportSafely(invocation)
            assertEquals(invocation, observed.get())
        } finally {
            AndroidPlatformDurableRecoveryWakeDiagnostics.install(previous)
        }

        val beforeFailure = AndroidPlatformDurableRecoveryWakeDiagnostics.install {
            error("debug evidence write failed")
        }
        try {
            AndroidPlatformDurableRecoveryWakeDiagnostics.reportSafely(invocation)
        } finally {
            AndroidPlatformDurableRecoveryWakeDiagnostics.install(beforeFailure)
        }
    }

    @Test
    fun `live process exact wake yields across pre-claim and owned-claim windows`() {
        val owner = "android-durable-host:pe1:${"a".repeat(64)}"
        val claimed = obligation(
            state = AndroidHostCommandEffectState.Claimed,
            attempt = 2,
            leaseOwner = owner,
            leaseUntilUnixMs = 80_000,
        )

        assertEquals(
            AndroidPlatformLiveRecoveryWakeDecision.YieldToLiveProcess,
            AndroidPlatformLiveRecoveryWakePolicy.decide(
                target = exactTarget(),
                obligations = listOf(claimed),
                currentLeaseOwner = owner,
                nowUnixMs = 70_001,
                runAttemptCount = 3,
            ),
        )
        assertEquals(
            AndroidPlatformLiveRecoveryWakeDecision.YieldToLiveProcess,
            AndroidPlatformLiveRecoveryWakePolicy.decide(
                target = exactTarget(),
                obligations = listOf(
                    claimed.copy(
                        state = AndroidHostCommandEffectState.Ready,
                        attempt = 1,
                        leaseOwner = null,
                        leaseUntilUnixMs = null,
                    ),
                ),
                currentLeaseOwner = owner,
                nowUnixMs = 69_999,
                runAttemptCount = 0,
            ),
        )
        assertEquals(
            AndroidPlatformLiveRecoveryWakeDecision.Recover,
            AndroidPlatformLiveRecoveryWakePolicy.decide(
                target = exactTarget(),
                obligations = listOf(
                    claimed.copy(
                        state = AndroidHostCommandEffectState.Ready,
                        attempt = 1,
                        leaseOwner = null,
                        leaseUntilUnixMs = null,
                    ),
                ),
                currentLeaseOwner = owner,
                nowUnixMs = 69_999,
                runAttemptCount = 1,
            ),
        )
        listOf(
            claimed.copy(leaseOwner = "another-owner") to 70_001L,
            claimed.copy(leaseUntilUnixMs = 70_001) to 70_001L,
            claimed.copy(
                state = AndroidHostCommandEffectState.Ready,
                attempt = 1,
                leaseOwner = null,
                leaseUntilUnixMs = null,
            ) to 70_000L,
            claimed.copy(
                state = AndroidHostCommandEffectState.Ready,
                leaseOwner = null,
                leaseUntilUnixMs = null,
            ) to 69_999L,
            claimed.copy(state = AndroidHostCommandEffectState.Unknown) to 70_001L,
        ).forEach { (obligation, nowUnixMs) ->
            assertEquals(
                AndroidPlatformLiveRecoveryWakeDecision.Recover,
                AndroidPlatformLiveRecoveryWakePolicy.decide(
                    target = exactTarget(),
                    obligations = listOf(obligation),
                    currentLeaseOwner = owner,
                    nowUnixMs = nowUnixMs,
                    runAttemptCount = 0,
                ),
            )
        }
        assertEquals(
            AndroidPlatformLiveRecoveryWakeDecision.Converged,
            AndroidPlatformLiveRecoveryWakePolicy.decide(
                target = exactTarget(),
                obligations = listOf(
                    claimed.copy(state = AndroidHostCommandEffectState.Succeeded),
                ),
                currentLeaseOwner = owner,
                nowUnixMs = 70_001,
                runAttemptCount = 0,
            ),
        )
    }

    @Test
    fun `live exact wake stays active through owned claim and returns terminal convergence`() {
        val target = exactTarget().copy(leaseUntilUnixMs = 80_000)
        val clock = AtomicLong(70_000)
        val observations = AtomicInteger()
        val pauses = mutableListOf<Long>()
        val coordinator = AndroidPlatformLiveRecoveryWakeCoordinator(
            observeDecision = {
                if (observations.incrementAndGet() < 4) {
                    AndroidPlatformLiveRecoveryWakeDecision.YieldToLiveProcess
                } else {
                    AndroidPlatformLiveRecoveryWakeDecision.Converged
                }
            },
            clock = clock::get,
            pause = { delay ->
                pauses += delay
                clock.addAndGet(delay)
            },
            observationIntervalMs = 100,
        )

        assertEquals(
            AndroidPlatformLiveRecoveryWakeDecision.Converged,
            coordinator.await(target),
        )
        assertEquals(4, observations.get())
        assertEquals(listOf(100L, 100L, 100L), pauses)
    }

    @Test
    fun `live exact wake cannot wait past its persisted lease fence`() {
        val target = exactTarget().copy(leaseUntilUnixMs = 80_000)
        val clock = AtomicLong(79_950)
        val pauses = mutableListOf<Long>()
        val coordinator = AndroidPlatformLiveRecoveryWakeCoordinator(
            observeDecision = {
                AndroidPlatformLiveRecoveryWakeDecision.YieldToLiveProcess
            },
            clock = clock::get,
            pause = { delay ->
                pauses += delay
                clock.addAndGet(delay)
            },
            observationIntervalMs = 100,
        )

        assertEquals(
            AndroidPlatformLiveRecoveryWakeDecision.Recover,
            coordinator.await(target),
        )
        assertEquals(listOf(50L), pauses)
        assertEquals(target.leaseUntilUnixMs, clock.get())
    }

    @Test
    fun `live exact wake propagates non-yield decision without sleeping`() {
        AndroidPlatformLiveRecoveryWakeDecision.entries
            .filter { it != AndroidPlatformLiveRecoveryWakeDecision.YieldToLiveProcess }
            .forEach { decision ->
                val pauses = AtomicInteger()
                val coordinator = AndroidPlatformLiveRecoveryWakeCoordinator(
                    observeDecision = { decision },
                    clock = { 70_000 },
                    pause = { pauses.incrementAndGet() },
                )

                assertEquals(decision, coordinator.await(exactTarget()))
                assertEquals(0, pauses.get())
            }
    }

    @Test
    fun `missing target is no obligation while malformed or non-native target is invalid`() {
        assertEquals(
            AndroidPlatformDurableRecoveryWakeDecision.Converged,
            AndroidPlatformDurableRecoveryWakePolicy.decide(exactTarget(), emptyList()),
        )
        assertTrue(
            AndroidPlatformDurableRecoveryWakePolicy.decide(
                exactTarget(),
                listOf(
                    obligation(
                        kind = AndroidHostCommandEffectKind.PublishNotification,
                        state = AndroidHostCommandEffectState.Ready,
                        attempt = 1,
                    ),
                ),
            ) is AndroidPlatformDurableRecoveryWakeDecision.InvalidTarget,
        )
        assertTrue(
            AndroidPlatformDurableRecoveryWakeDataContract.decode(
                mapOf("unexpected" to "payload"),
            ) is AndroidPlatformDurableRecoveryWakeTargetDecodeResult.Invalid,
        )
        assertTrue(
            AndroidPlatformDurableRecoveryWakePolicy.decide(
                exactTarget().copy(nextAttempt = 4),
                listOf(obligation(state = AndroidHostCommandEffectState.Ready, attempt = 1)),
            ) is AndroidPlatformDurableRecoveryWakeDecision.InvalidTarget,
        )
    }

    @Test
    fun `post-pass exact wake retries every nonterminal Authority state`() {
        listOf(
            AndroidHostCommandEffectState.Ready,
            AndroidHostCommandEffectState.Claimed,
            AndroidHostCommandEffectState.Unknown,
        ).forEach { state ->
            assertEquals(
                AndroidPlatformDurableRecoveryWakePostPassDecision.Retry,
                AndroidPlatformDurableRecoveryWakePostPassPolicy.decide(
                    exactTarget(),
                    listOf(
                        obligation(
                            state = state,
                            attempt = if (state == AndroidHostCommandEffectState.Ready) 1 else 2,
                            leaseOwner = if (state == AndroidHostCommandEffectState.Claimed) {
                                "android-durable-host:pe1:${"a".repeat(64)}"
                            } else {
                                null
                            },
                            leaseUntilUnixMs = if (state == AndroidHostCommandEffectState.Claimed) {
                                80_000
                            } else {
                                null
                            },
                        ),
                    ),
                ),
            )
        }
    }

    @Test
    fun `post-pass exact wake succeeds only for missing or terminal Authority target`() {
        assertEquals(
            AndroidPlatformDurableRecoveryWakePostPassDecision.Converged,
            AndroidPlatformDurableRecoveryWakePostPassPolicy.decide(exactTarget(), emptyList()),
        )
        listOf(
            AndroidHostCommandEffectState.Succeeded,
            AndroidHostCommandEffectState.FailedTerminal,
            AndroidHostCommandEffectState.Cancelled,
        ).forEach { state ->
            assertEquals(
                AndroidPlatformDurableRecoveryWakePostPassDecision.Converged,
                AndroidPlatformDurableRecoveryWakePostPassPolicy.decide(
                    exactTarget(),
                    listOf(obligation(state = state, attempt = 2)),
                ),
            )
        }
        assertEquals(
            AndroidPlatformDurableRecoveryWakePostPassDecision.InvalidTarget,
            AndroidPlatformDurableRecoveryWakePostPassPolicy.decide(
                exactTarget(),
                listOf(
                    obligation(
                        kind = AndroidHostCommandEffectKind.PublishNotification,
                        state = AndroidHostCommandEffectState.Ready,
                        attempt = 1,
                    ),
                ),
            ),
        )
    }

    @Test
    fun `post-pass owner-free wake retries until every native obligation is terminal`() {
        val target = AndroidPlatformDurableRecoveryWakeTarget.AllNativeEffects
        listOf(AndroidHostCommandEffectState.Ready, AndroidHostCommandEffectState.Claimed,
            AndroidHostCommandEffectState.Unknown).forEach { state ->
            assertEquals(
                AndroidPlatformDurableRecoveryWakePostPassDecision.Retry,
                AndroidPlatformDurableRecoveryWakePostPassPolicy.decide(
                    target,
                    listOf(obligation(state = state, attempt = 2)),
                ),
            )
        }
        assertEquals(
            AndroidPlatformDurableRecoveryWakePostPassDecision.Converged,
            AndroidPlatformDurableRecoveryWakePostPassPolicy.decide(
                target,
                listOf(obligation(state = AndroidHostCommandEffectState.Succeeded, attempt = 2)),
            ),
        )
    }

    @Test
    fun `completed owner-free wake requires two stable stopped and detached observations`() {
        val authority = stoppedWakeAuthority()
        val runtime = detachedWakeRuntime()
        val authorityReads = AtomicInteger()
        val runtimeReads = AtomicInteger()
        assertTrue(AndroidPlatformCompletedOwnerFreeWakePreflight.converged(
            currentProcessEpoch = runtime.processEpoch,
            readAuthority = { authorityReads.incrementAndGet(); authority },
            readRuntime = { runtimeReads.incrementAndGet(); runtime },
        ))
        assertEquals(2, authorityReads.get())
        assertEquals(2, runtimeReads.get())
        assertTrue(authority.host.commands.isEmpty())
        assertTrue(authority.host.effectHistories.isEmpty())
        assertEquals(AndroidPlatformNativeRuntimeDurableLifecycle.Detached, runtime.lifecycle)
        assertEquals(6L, runtime.resourceRevision)
    }

    @Test
    fun `owner-free preflight retains recovery for Active authority with detached native owner`() {
        val runtime = detachedWakeRuntime()
        val authority = activeWakeAuthority()
        assertFalse(AndroidPlatformCompletedOwnerFreeWakePreflight.converged(
            runtime.processEpoch, { authority }, { runtime },
        ))
        assertEquals(AndroidTunnelSessionPhase.Active, authority.tunnelSession?.phase)
        assertTrue(authority.host.artifactLifecycle.applied != null)
    }

    @Test
    fun `owner-free preflight refuses missing foreign attached and Retired native proof`() {
        val runtime = detachedWakeRuntime()
        val candidates = listOf(null,
            runtime.copy(processEpoch = AndroidPlatformNativeRuntimeProcessEpoch("pe1:" + "b".repeat(64))),
            runtime.copy(serviceGeneration = 1, lifecycle = AndroidPlatformNativeRuntimeDurableLifecycle.Attached),
            runtime.copy(serviceGeneration = 1, lifecycle = AndroidPlatformNativeRuntimeDurableLifecycle.Retired,
                detail = "physical abandonment is not yet confirmed"),
        )
        candidates.forEach { candidate ->
            assertFalse(AndroidPlatformCompletedOwnerFreeWakePreflight.converged(
                runtime.processEpoch, ::stoppedWakeAuthority, { candidate },
            ))
        }
    }

    @Test
    fun `owner-free preflight rejects changed Host version content or detached fence`() {
        val authority = stoppedWakeAuthority()
        val runtime = detachedWakeRuntime()
        val changedVersion = authority.copy(host = authority.host.copy(
            version = authority.hostStateVersion.copy(generation = 2),
        ))
        val changedContent = authority.copy(preferences = AndroidPlatformPreferences("zh-CN", false, 2))
        listOf(changedVersion, changedContent).forEach { changed ->
            var reads = 0
            assertFalse(AndroidPlatformCompletedOwnerFreeWakePreflight.converged(
                runtime.processEpoch, { if (reads++ == 0) authority else changed }, { runtime },
            ))
        }
        listOf(runtime.copy(resourceRevision = 8),
            runtime.copy(externalWitnessID = "runtime:later-detached-checkpoint"), null).forEach { changed ->
            var reads = 0
            assertFalse(AndroidPlatformCompletedOwnerFreeWakePreflight.converged(
                runtime.processEpoch, { authority }, { if (reads++ == 0) runtime else changed },
            ))
        }
    }

    @Test
    fun `owner-free preflight keeps cold and read-failed evidence on recovery path`() {
        assertFalse(AndroidPlatformCompletedOwnerFreeWakePreflight.converged(
            null, { error("cold preflight read Authority") }, { error("cold preflight read native proof") },
        ))
        val runtime = detachedWakeRuntime()
        for (failedRead in 1..4) {
            var reads = 0
            fun read() { if (++reads == failedRead) throw IOException("unavailable observation") }
            assertFalse(AndroidPlatformCompletedOwnerFreeWakePreflight.converged(
                runtime.processEpoch,
                { read(); stoppedWakeAuthority() },
                { read(); runtime },
            ))
        }
        assertThrows(LinkageError::class.java) {
            AndroidPlatformCompletedOwnerFreeWakePreflight.converged(
                runtime.processEpoch, { throw LinkageError("fatal observation failure") }, { runtime },
            )
        }
    }

    @Test
    fun `Worker failure policy bounds retries and never swallows fatal errors`() {
        repeat(4) { runAttemptCount ->
            assertEquals(
                AndroidPlatformDurableRecoveryWakeFailureDisposition.Retry,
                AndroidPlatformDurableRecoveryWakeFailurePolicy.decide(
                    IOException("transient"),
                    runAttemptCount,
                ),
            )
        }
        assertEquals(
            AndroidPlatformDurableRecoveryWakeFailureDisposition.PermanentFailure,
            AndroidPlatformDurableRecoveryWakeFailurePolicy.decide(IOException("stuck"), 4),
        )
        assertEquals(
            AndroidPlatformDurableRecoveryWakeFailureDisposition.PermanentFailure,
            AndroidPlatformDurableRecoveryWakeFailurePolicy.decide(SecurityException("denied"), 0),
        )
        assertEquals(
            AndroidPlatformDurableRecoveryWakeFailureDisposition.PermanentFailure,
            AndroidPlatformDurableRecoveryWakeFailurePolicy.decide(
                IllegalArgumentException("invalid"),
                0,
            ),
        )
        assertEquals(
            AndroidPlatformDurableRecoveryWakeFailureDisposition.Rethrow,
            AndroidPlatformDurableRecoveryWakeFailurePolicy.decide(AssertionError("fatal"), 0),
        )
        assertThrows(IllegalArgumentException::class.java) {
            AndroidPlatformDurableRecoveryWakeFailurePolicy.decide(IOException(), -1)
        }
    }

    private fun stoppedWakeAuthority(): AndroidPlatformStateAuthority =
        AndroidPlatformStateAuthorityPolicy.fromBootstrapEnvelope(AndroidPlatformStateEnvelope(
            hostStateVersion = AndroidHostStateVersion("h1:" + "1".repeat(32), 1),
            tunnelSession = AndroidTunnelSession(
                phase = AndroidTunnelSessionPhase.Stopped,
                ref = AndroidTunnelSessionRef("3".repeat(64), 1), revision = 1,
                config = null, configHash = null, profileID = null, smartRouting = null,
                clashPort = null, updatedAt = 10_000,
            ),
            corruptTunnelSnapshot = null,
            preferences = AndroidPlatformPreferences("en", false, 1),
            permissionRequests = emptyList(), hostCommands = emptyMap(), dedupeFloorUnixMs = 1,
        ))

    private fun activeWakeAuthority(): AndroidPlatformStateAuthority {
        val stopped = stoppedWakeAuthority()
        val session = requireNotNull(stopped.tunnelSession)
        val cursor = AndroidTunnelSessionCursor(session.ref, session.revision, session.updatedAt)
        val config = "mode: rule\n"
        val hash = MessageDigest.getInstance("SHA-256").digest(config.toByteArray())
            .joinToString("") { "%02x".format(it.toInt() and 0xff) }
        val version = AndroidCoreStateVersion("s1:" + "2".repeat(32), 1)
        val descriptor = AndroidTunnelArtifactDescriptor(
            AndroidTunnelArtifactContentIdentity(hash, config.toByteArray().size.toLong()),
            AndroidTunnelArtifactProvenance(version, false),
        )
        return stopped.copy(
            host = stopped.host.copy(tunnelPhase = AndroidTunnelSessionPhase.Active,
                artifactLifecycle = AndroidTunnelArtifactLifecycle.restoreStable(AndroidTunnelArtifactOwner(cursor, descriptor))),
            tunnelSession = session.copy(phase = AndroidTunnelSessionPhase.Active, config = config,
                configHash = hash, profileID = "profile-a", smartRouting = false, clashPort = 17_890,
                runtimeApply = AndroidRuntimeApplyOutcome.applied(version), configCoreStateVersion = version),
        )
    }

    private fun detachedWakeRuntime() = AndroidPlatformNativeRuntimeDurableState(
        processEpoch = AndroidPlatformNativeRuntimeProcessEpoch("pe1:" + "a".repeat(64)),
        processStartedUnixMs = 9_000, serviceGeneration = null,
        lifecycle = AndroidPlatformNativeRuntimeDurableLifecycle.Detached, resourceRevision = 6,
        activeReceiptKey = null, observedOwner = null, updatedUnixMs = 10_001,
        externalWitnessID = "runtime:physical-resources-abandoned",
    )

    private fun armRequest() = AndroidPlatformDurableRecoveryWakeArmRequest(
        effectID = EFFECT_ID,
        kind = AndroidHostCommandEffectKind.ReloadNativeTunnel,
        nextAttempt = 2,
        leaseUntilUnixMs = 70_000,
    )

    private fun exactTarget() = AndroidPlatformDurableRecoveryWakeTarget.ExactEffect(
        effectID = EFFECT_ID,
        nextAttempt = 2,
        leaseUntilUnixMs = 70_000,
    )

    private fun expiryRequest() = AndroidPlatformDecisionCacheExpiryWakeArmRequest(
        profileID = "profile-a",
        sourceStateVersion = AndroidCoreStateVersion(
            lineage = "s1:22222222222222222222222222222222",
            generation = 9,
        ),
        provenance = AndroidPlatformDecisionCacheExpiryWakeProvenance.Session(
            AndroidTunnelSessionCursor(
            ref = AndroidTunnelSessionRef(
                token = "3".repeat(64),
                generation = 7,
            ),
            revision = 4,
            updatedUnixMs = 65_000,
            ),
        ),
        deadlineUnixMs = 90_000,
    )

    private fun expiryCursor() =
        (expiryRequest().provenance as AndroidPlatformDecisionCacheExpiryWakeProvenance.Session)
            .cursor

    private fun obligation(
        kind: AndroidHostCommandEffectKind = AndroidHostCommandEffectKind.ReloadNativeTunnel,
        state: AndroidHostCommandEffectState,
        attempt: Long,
        leaseOwner: String? = null,
        leaseUntilUnixMs: Long? = null,
    ) = AndroidPlatformDurableRecoveryObligation(
        effectID = EFFECT_ID,
        kind = kind,
        state = state,
        attempt = attempt,
        leaseOwner = leaseOwner,
        leaseUntilUnixMs = leaseUntilUnixMs,
    )

    private data class RecoveryWakeFailure(
        val requestIndex: Int,
        val phase: RecoveryWakeFailurePhase,
    )

    private enum class RecoveryWakeFailurePhase {
        Enqueue,
        Await,
    }

    private class FakeRecoveryWakeWorkPort(
        private val failure: RecoveryWakeFailure? = null,
    ) : AndroidPlatformDurableRecoveryWakeWorkPort {
        val enqueued = mutableListOf<AndroidPlatformDurableRecoveryWakeWorkSpec>()
        val confirmed = mutableListOf<AndroidPlatformDurableRecoveryWakeWorkSpec>()
        val events = mutableListOf<String>()

        override fun enqueue(
            request: AndroidPlatformDurableRecoveryWakeWorkSpec,
        ): AndroidPlatformDurableRecoveryWakeWorkConfirmation {
            val requestIndex = enqueued.size
            enqueued += request
            events += "enqueue:${request.uniqueWorkName}"
            if (failure == RecoveryWakeFailure(requestIndex, RecoveryWakeFailurePhase.Enqueue)) {
                throw IllegalStateException("enqueue failed")
            }
            return AndroidPlatformDurableRecoveryWakeWorkConfirmation {
                events += "await:${request.uniqueWorkName}"
                if (failure == RecoveryWakeFailure(requestIndex, RecoveryWakeFailurePhase.Await)) {
                    throw IllegalStateException("await failed")
                }
                confirmed += request
            }
        }

        fun periodic(): AndroidPlatformDurableRecoveryWakeWorkSpec.Periodic =
            enqueued.single { it is AndroidPlatformDurableRecoveryWakeWorkSpec.Periodic } as
                AndroidPlatformDurableRecoveryWakeWorkSpec.Periodic

        fun oneTime(): AndroidPlatformDurableRecoveryWakeWorkSpec.OneTime =
            enqueued.single { it is AndroidPlatformDurableRecoveryWakeWorkSpec.OneTime } as
                AndroidPlatformDurableRecoveryWakeWorkSpec.OneTime
    }

    private class BarrierDeferral(
        private val barrier: AndroidPlatformDirectRecoveryWorkManagerBarrier,
    ) : AndroidPlatformDirectRecoveryWorkManagerDeferral {
        override fun isActive(): Boolean = barrier.isActive()

        override fun runOrDefer(
            prepareForDeferral: () -> Unit,
            immediate: (preparedForDeferral: Boolean) -> Unit,
            deferred: () -> Unit,
            coalescingKey: AndroidPlatformDirectRecoveryWorkManagerDeferralKey?,
            onCapacityOverflow: () -> Unit,
        ): Boolean {
            if (!barrier.isActive()) {
                immediate(false)
                return false
            }
            prepareForDeferral()
            val accepted =
                if (coalescingKey == null) {
                    barrier.deferIfActive(deferred)
                } else {
                    barrier.deferCoalescingIfActive(
                        coalescingKey,
                        onCapacityOverflow,
                        deferred,
                    )
                }
            if (accepted) return true
            immediate(true)
            return false
        }
    }

    private companion object {
        const val EFFECT_ID = "e1:11111111111111111111111111111111"
        const val DIRECT_SESSION = "direct-recovery-test"
    }
}
