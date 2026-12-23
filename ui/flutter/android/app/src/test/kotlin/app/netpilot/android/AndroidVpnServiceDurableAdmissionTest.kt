package app.netpilot.android

import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidVpnServiceDurableAdmissionTest {
    @Test
    fun `notification inside foreground publication never reenters admission held by a start`() {
        val gate = AndroidVpnServiceDurableAdmissionGate()
        val cleanup = AndroidVpnServiceDurableLogicalCleanupTracker()
        checkNotNull(gate.admitServiceStart(true, 1, AndroidVpnServiceDurableStartSource.DurableDispatch))
        val publishing = CountDownLatch(1)
        val acknowledging = CountDownLatch(1)
        val read = CountDownLatch(1)
        val pool = Executors.newSingleThreadExecutor()
        try {
            val durable = pool.submit<Long?> {
                cleanup.startForegroundAndMark {
                    publishing.countDown()
                    check(acknowledging.await(5, TimeUnit.SECONDS))
                    // Same order as the stop target provider of a starting notification.
                    val owner = gate.ownerActive
                    read.countDown()
                    owner
                }
            }
            assertTrue(publishing.await(5, TimeUnit.SECONDS))
            val generation = gate.withOpen {
                acknowledging.countDown()
                // A deadline keeps the old lock inversion reproducible without
                // wedging the JVM. No timeout is used in production.
                check(read.await(2, TimeUnit.SECONDS)) { "notification blocked on the foreground admission monitor" }
                checkNotNull(cleanup.startForegroundAndMark { true })
            }
            assertEquals(1L, durable.get(5, TimeUnit.SECONDS))
            assertEquals(2L, generation)
            assertEquals(generation, cleanup.pendingForegroundGeneration())
            assertTrue(gate.close())
            assertFalse(gate.ownerActive)
            assertFalse(gate.releaseDurableOwner())
            assertFalse(gate.ownerActive)
            assertEquals(null, gate.withOpen { true })
            assertEquals(null, gate.admitServiceStart(true, 3, AndroidVpnServiceDurableStartSource.DurableRecovery))
        } finally {
            acknowledging.countDown()
            pool.shutdownNow()
        }
    }

    @Test
    fun `conflicting revoke receipt still retires the instance and stops it even if retirement throws`() {
        val execution = AndroidVpnServiceRevokeExecution(
            AndroidVpnServiceRevokeFencePermit(true, "revoked"),
            Result.success(AndroidVpnNotificationStopResult.Staged("replacement")),
        )
        val calls = mutableListOf<String>()
        val failure = runCatching {
            execution.finish(
                recordStop = { error("different outstanding Stop") },
                reportFailure = { calls += checkNotNull(it.message) },
                retire = { calls += "retire"; error("cleanup unavailable") },
                stopService = { calls += "stop" },
            )
        }.exceptionOrNull()
        assertEquals("cleanup unavailable", failure?.message)
        assertEquals(listOf("different outstanding Stop", "retire", "stop"), calls)
    }

    @Test
    fun `application wide revoke fences lanes even when callback Service was unadmitted`() {
        val events = mutableListOf<String>()

        val execution = executeAndroidVpnServiceRevoke(
            durableControl = false,
            reason = "Android revoked the durable VPN runtime",
            publishPlatformOwnershipRevoked = { events += "platform-owner-revoked" },
            fenceIngress = { events += "lifecycle" },
            fenceNativeLane = { events += "native" },
            invalidateRecovery = { events += "recovery" },
            retireNotificationReplay = { events += "notification" },
            stageDurableStop = {
                events += "store"
                AndroidVpnNotificationStopResult.NoActiveTunnel
            },
        )

        assertFalse(execution.fence.durableControl)
        assertEquals(
            listOf(
                "platform-owner-revoked",
                "lifecycle",
                "native",
                "recovery",
                "notification",
                "store",
            ),
            events,
        )
        assertEquals(
            AndroidVpnNotificationStopResult.NoActiveTunnel,
            execution.durableStop.getOrThrow(),
        )
    }

    @Test
    fun `platform ownership revoke fence is monotonic and instance scoped`() {
        val first = AndroidVpnServicePlatformOwnershipFence()
        val replacement = AndroidVpnServicePlatformOwnershipFence()

        assertFalse(first.isRevoked())
        assertTrue(first.revoke())
        assertTrue(first.isRevoked())
        assertFalse(first.revoke())
        assertTrue(first.isRevoked())
        assertFalse(replacement.isRevoked())
    }

    @Test
    fun `tile and Activity cannot confirm a native owner retained across platform revoke`() {
        val fence = AndroidVpnServicePlatformOwnershipFence()
        assertTrue(fence.confirmsCurrentOwner { true })
        assertFalse(fence.confirmsCurrentOwner {
            fence.revoke()
            true // SQLite Stop has not retired the native ledger yet.
        })
        assertFalse(fence.confirmsCurrentOwner { error("already revoked") })
    }

    @Test
    fun `current Service admits durable commands and stale Service never gains authority`() {
        val gate = AndroidVpnServiceDurableAdmissionGate()

        assertEquals(
            null,
            gate.admitServiceStart(
                isCurrentService = false,
                startID = 1,
                source = AndroidVpnServiceDurableStartSource.DurableDispatch,
            ),
        )
        assertFalse(gate.admitted)
        assertFalse(gate.ownerActive)
        assertTrue(
            gate.admitServiceStart(
                isCurrentService = true,
                startID = 2,
                source = AndroidVpnServiceDurableStartSource.DurableDispatch,
            ) != null,
        )
        assertTrue(
            gate.admitServiceStart(
                isCurrentService = true,
                startID = 3,
                source = AndroidVpnServiceDurableStartSource.DurableRecovery,
            ) != null,
        )
        assertTrue(gate.admitted)
        assertTrue(gate.ownerActive)
    }

    @Test
    fun `closed Service never admits a queued durable command`() {
        val gate = AndroidVpnServiceDurableAdmissionGate()

        assertFalse(gate.close())
        assertEquals(
            null,
            gate.admitServiceStart(
                isCurrentService = true,
                startID = 1,
                source = AndroidVpnServiceDurableStartSource.DurableRecovery,
            ),
        )
        assertFalse(gate.admitted)
        assertFalse(gate.ownerActive)
    }

    @Test
    fun `concurrent stale and current admission can only publish durable authority`() {
        val pool = Executors.newFixedThreadPool(2)
        try {
            repeat(100) {
                val gate = AndroidVpnServiceDurableAdmissionGate()
                val ready = CountDownLatch(2)
                val start = CountDownLatch(1)
                val stale = pool.submit<Boolean> {
                    ready.countDown()
                    start.await()
                    gate.admitServiceStart(
                        isCurrentService = false,
                        startID = 1,
                        source = AndroidVpnServiceDurableStartSource.DurableDispatch,
                    ) != null
                }
                val current = pool.submit<Boolean> {
                    ready.countDown()
                    start.await()
                    gate.admitServiceStart(
                        isCurrentService = true,
                        startID = 2,
                        source = AndroidVpnServiceDurableStartSource.DurableDispatch,
                    ) != null
                }
                ready.await()
                start.countDown()

                assertFalse(stale.get())
                assertTrue(current.get())
                assertTrue(gate.admitted)
            }
        } finally {
            pool.shutdownNow()
        }
    }

    @Test
    fun `close and admission are linearizable`() {
        val pool = Executors.newFixedThreadPool(2)
        try {
            repeat(100) {
                val gate = AndroidVpnServiceDurableAdmissionGate()
                val ready = CountDownLatch(2)
                val start = CountDownLatch(1)
                val admitted = pool.submit<Boolean> {
                    ready.countDown()
                    start.await()
                    gate.admitServiceStart(
                        isCurrentService = true,
                        startID = 1,
                        source = AndroidVpnServiceDurableStartSource.DurableRecovery,
                    ) != null
                }
                val closeObservedAdmission = pool.submit<Boolean> {
                    ready.countDown()
                    start.await()
                    gate.close()
                }
                ready.await()
                start.countDown()

                val admissionWon = admitted.get()
                val closeSawAdmission = closeObservedAdmission.get()
                assertEquals(admissionWon, closeSawAdmission)
                assertEquals(admissionWon, gate.admitted)
                assertFalse(gate.ownerActive)
                assertEquals(
                    null,
                    gate.admitServiceStart(
                        isCurrentService = true,
                        startID = 2,
                        source = AndroidVpnServiceDurableStartSource.DurableRecovery,
                    ),
                )
            }
        } finally {
            pool.shutdownNow()
        }
    }

    @Test
    fun `owner action and close are serialized by one admission fence`() {
        val gate = AndroidVpnServiceDurableAdmissionGate()
        assertTrue(
            gate.admitServiceStart(
                isCurrentService = true,
                startID = 1,
                source = AndroidVpnServiceDurableStartSource.DurableRecovery,
            ) != null,
        )
        val actionEntered = CountDownLatch(1)
        val releaseAction = CountDownLatch(1)
        val pool = Executors.newFixedThreadPool(2)
        try {
            val action = pool.submit<String?> {
                gate.withOwnerActive {
                    actionEntered.countDown()
                    releaseAction.await(1, TimeUnit.SECONDS)
                    "acknowledged"
                }
            }
            assertTrue(actionEntered.await(1, TimeUnit.SECONDS))
            val close = pool.submit<Boolean> { gate.close() }

            assertFalse(close.isDone)
            releaseAction.countDown()
            assertEquals("acknowledged", action.get(1, TimeUnit.SECONDS))
            assertTrue(close.get(1, TimeUnit.SECONDS))
            assertEquals(null, gate.withOwnerActive { "stale" })
        } finally {
            releaseAction.countDown()
            pool.shutdownNow()
        }
    }

    @Test
    fun `foreground acknowledgement and close are serialized while closed gate rejects later start`() {
        val gate = AndroidVpnServiceDurableAdmissionGate()
        val acknowledgementEntered = CountDownLatch(1)
        val releaseAcknowledgement = CountDownLatch(1)
        val pool = Executors.newFixedThreadPool(2)
        try {
            val acknowledgement = pool.submit<String?> {
                gate.withOpen {
                    acknowledgementEntered.countDown()
                    releaseAcknowledgement.await(1, TimeUnit.SECONDS)
                    "foreground-started-and-marked"
                }
            }
            assertTrue(acknowledgementEntered.await(1, TimeUnit.SECONDS))
            val close = pool.submit<Boolean> { gate.close() }

            assertFalse(close.isDone)
            releaseAcknowledgement.countDown()
            assertEquals(
                "foreground-started-and-marked",
                acknowledgement.get(1, TimeUnit.SECONDS),
            )
            assertFalse(close.get(1, TimeUnit.SECONDS))
            assertEquals(null, gate.withOpen { "late-foreground" })
        } finally {
            releaseAcknowledgement.countDown()
            pool.shutdownNow()
        }
    }

    @Test
    fun `notification-only admissions never invent a retained durable owner`() {
        val gate = AndroidVpnServiceDurableAdmissionGate()
        val first = requireNotNull(
            gate.admitServiceStart(
                isCurrentService = true,
                startID = 10,
                source = AndroidVpnServiceDurableStartSource.NotificationStop,
            ),
        )
        val second = requireNotNull(
            gate.admitServiceStart(
                isCurrentService = true,
                startID = 11,
                source = AndroidVpnServiceDurableStartSource.NotificationStop,
            ),
        )

        assertFalse(first.preExistingDurableOwner)
        assertFalse(second.preExistingDurableOwner)
        assertFalse(gate.ownerActive)
        assertTrue(gate.completeNotification(first))
        assertTrue(gate.completeNotification(second))
        assertFalse(gate.ownerActive)
    }

    @Test
    fun `durable starts and promoted notification expose retained owner to successor`() {
        val gate = AndroidVpnServiceDurableAdmissionGate()
        requireNotNull(
            gate.admitServiceStart(
                isCurrentService = true,
                startID = 20,
                source = AndroidVpnServiceDurableStartSource.DurableDispatch,
            ),
        )
        val afterDispatch = requireNotNull(
            gate.admitServiceStart(
                isCurrentService = true,
                startID = 21,
                source = AndroidVpnServiceDurableStartSource.NotificationStop,
            ),
        )
        assertTrue(afterDispatch.preExistingDurableOwner)
        assertTrue(gate.completeNotification(afterDispatch))

        assertTrue(gate.releaseDurableOwner())
        val staged = requireNotNull(
            gate.admitServiceStart(
                isCurrentService = true,
                startID = 22,
                source = AndroidVpnServiceDurableStartSource.NotificationStop,
            ),
        )
        assertFalse(staged.preExistingDurableOwner)
        assertTrue(gate.promoteNotification(staged))
        assertTrue(gate.ownerActive)
        val successor = requireNotNull(
            gate.admitServiceStart(
                isCurrentService = true,
                startID = 23,
                source = AndroidVpnServiceDurableStartSource.NotificationStop,
            ),
        )
        assertTrue(successor.preExistingDurableOwner)
    }

    @Test
    fun `stale forged and closed notification promotion cannot revive owner`() {
        val gate = AndroidVpnServiceDurableAdmissionGate()
        val exact = requireNotNull(
            gate.admitServiceStart(
                isCurrentService = true,
                startID = 30,
                source = AndroidVpnServiceDurableStartSource.NotificationStop,
            ),
        )
        val forged = AndroidVpnServiceDurableAdmissionLease(
            startID = 30,
            source = AndroidVpnServiceDurableStartSource.NotificationStop,
            preExistingDurableOwner = false,
        )

        assertFalse(gate.promoteNotification(forged))
        assertTrue(gate.completeNotification(exact))
        assertFalse(gate.promoteNotification(exact))
        assertTrue(gate.close())
        assertFalse(gate.ownerActive)
    }

    @Test
    fun `owner-free publication precedes later notification admission`() {
        val gate = AndroidVpnServiceDurableAdmissionGate()
        requireNotNull(
            gate.admitServiceStart(
                isCurrentService = true,
                startID = 40,
                source = AndroidVpnServiceDurableStartSource.DurableRecovery,
            ),
        )
        assertTrue(gate.releaseDurableOwner())

        val notification = requireNotNull(
            gate.admitServiceStart(
                isCurrentService = true,
                startID = 41,
                source = AndroidVpnServiceDurableStartSource.NotificationStop,
            ),
        )
        assertFalse(notification.preExistingDurableOwner)
        assertFalse(gate.ownerActive)
    }

    @Test
    fun `complete validation precedes framework acknowledgement and asynchronous handling`() {
        val events = mutableListOf<String>()
        events += "complete-validation"
        val validatedStart = AndroidPlatformNativeServiceValidatedStartEnvelope.DurableRecovery(1)

        val result = withAndroidVpnFrameworkForegroundAcknowledged(
            validatedStart = validatedStart,
            acknowledge = {
                events += "framework-foreground"
                AndroidVpnFrameworkForegroundAcknowledgement.Acknowledged
            },
            onAcknowledgementFailure = { "rejected" },
            afterAcknowledgement = { received ->
                assertEquals(validatedStart, received)
                events += "async-submit"
                "accepted"
            },
        )

        assertEquals("accepted", result)
        assertEquals(
            listOf("complete-validation", "framework-foreground", "async-submit"),
            events,
        )
    }

    @Test
    fun `failed complete validation never reaches framework acknowledgement`() {
        var acknowledged = false
        val invalid = AndroidPlatformNativeServiceIntentContract.encodeRecovery(1).copy(
            extras = mapOf("forged" to "ticket"),
        )

        val failure = runCatching {
            val validatedStart = AndroidPlatformNativeServiceIntentContract.decodeStart(invalid)
            withAndroidVpnFrameworkForegroundAcknowledged(
                validatedStart = validatedStart,
                acknowledge = {
                    acknowledged = true
                    AndroidVpnFrameworkForegroundAcknowledgement.Acknowledged
                },
                onAcknowledgementFailure = { Unit },
                afterAcknowledgement = { Unit },
            )
        }.exceptionOrNull()

        assertTrue(failure is AndroidPlatformNativeServiceDispatchException)
        assertFalse(acknowledged)
    }

    @Test
    fun `failed framework acknowledgement prevents every durable action`() {
        var durableActionRan = false

        val result = withAndroidVpnFrameworkForegroundAcknowledged(
            validatedStart = AndroidPlatformNativeServiceValidatedStartEnvelope.DurableRecovery(1),
            acknowledge = {
                AndroidVpnFrameworkForegroundAcknowledgement.Rejected(
                    preservedDurableOwner = true,
                )
            },
            onAcknowledgementFailure = { "rejected" },
            afterAcknowledgement = {
                durableActionRan = true
                "accepted"
            },
        )

        assertEquals("rejected", result)
        assertFalse(durableActionRan)
    }

    @Test
    fun `framework acknowledgement failure carries exact owner preservation evidence`() {
        val rejection = AndroidVpnFrameworkForegroundAcknowledgement.Rejected(
            preservedDurableOwner = true,
        )

        val observed = withAndroidVpnFrameworkForegroundAcknowledged(
            validatedStart =
                AndroidPlatformNativeServiceValidatedStartEnvelope.FrameworkStickyRecovery,
            acknowledge = { rejection },
            onAcknowledgementFailure = { it },
            afterAcknowledgement = { error("rejected start must not enter durable handling") },
        )

        assertEquals(rejection, observed)
    }
}
