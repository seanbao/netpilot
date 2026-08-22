package app.netpilot.android

import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import org.junit.Assert.*
import org.junit.Test

/** Exercises the same destruction coordinator wired into VpnService.onDestroy. */
class AndroidVpnServiceDestroyCoordinatorTest {
    @Test
    fun acceptedActorReleasesExactDestroyedOwnerOnce() {
        val fixture = Fixture()
        assertTrue(fixture.coordinator.dispatch(fixture.dispatcher, fixture.actorFailures::add))
        assertSame(fixture.owner, fixture.process.activeOwner)
        assertSame(AndroidVpnServiceDestroyRelease.Pending, fixture.coordinator.releaseSnapshot())
        fixture.dispatcher.runAction()
        fixture.assertReleased()
        assertTrue(fixture.actorFailures.isEmpty())
    }

    @Test
    fun rejectedActorReleasesWithoutRunningOrWaitingForActor() {
        val fixture = Fixture(accepted = false)
        assertFalse(fixture.coordinator.dispatch(fixture.dispatcher, fixture.actorFailures::add))
        fixture.assertReleased()
        assertEquals(0, fixture.dispatcher.actionRuns)
    }

    @Test
    fun acceptedBeforeActionFailureReleasesAndRetainsTerminalEvidence() {
        val fixture = Fixture()
        fixture.coordinator.dispatch(fixture.dispatcher, fixture.actorFailures::add)
        val terminal = terminal(AndroidTunnelTransitionTerminalKind.StartTimedOut)
        fixture.dispatcher.fail(terminal)
        fixture.assertReleased()
        assertSame(terminal, fixture.actorFailures.single())
        // A stale runnable becoming observable later cannot clean a second time.
        fixture.dispatcher.runAction()
        fixture.assertReleased()
    }

    @Test
    fun replacementBeforeRejectedOrFailedReleaseNeverCleansNewOwner() {
        listOf(false, true).forEach { accepted ->
            val fixture = Fixture(accepted)
            if (accepted) fixture.coordinator.dispatch(fixture.dispatcher, fixture.actorFailures::add)
            val replacement = Any()
            fixture.process.replaceOwner(replacement)
            if (accepted) fixture.dispatcher.fail(terminal(AndroidTunnelTransitionTerminalKind.OwnerPoisonedBeforeStart))
            else assertFalse(fixture.coordinator.dispatch(fixture.dispatcher, fixture.actorFailures::add))
            assertSame(replacement, fixture.process.activeOwner)
            assertSame(AndroidVpnServiceDestroyRelease.NotCurrentOwner, fixture.coordinator.releaseSnapshot())
            assertEquals(0, fixture.cleanups.get())
            fixture.dispatcher.runAction()
            assertSame(replacement, fixture.process.activeOwner)
        }
    }

    @Test
    fun duplicateActionAndFailureCallbacksDoNotRepeatSuccessfulCleanup() {
        val fixture = Fixture()
        fixture.coordinator.dispatch(fixture.dispatcher, fixture.actorFailures::add)
        fixture.dispatcher.runAction()
        fixture.dispatcher.fail(terminal(AndroidTunnelTransitionTerminalKind.ClosedOutcomeUnknown))
        fixture.dispatcher.runAction()
        fixture.coordinator.dispatch(fixture.dispatcher, fixture.actorFailures::add)
        fixture.dispatcher.runAction()
        fixture.assertReleased()
    }

    @Test
    fun unknownFailureRacingActiveReleaseNeitherWaitsNorDuplicatesCleanup() {
        val entered = CountDownLatch(1)
        val finish = CountDownLatch(1)
        val fixture = Fixture(cleanup = {
            entered.countDown()
            check(finish.await(2, TimeUnit.SECONDS))
        })
        fixture.coordinator.dispatch(fixture.dispatcher, fixture.actorFailures::add)
        val executor = Executors.newSingleThreadExecutor()
        try {
            val action = executor.submit { fixture.dispatcher.runAction() }
            assertTrue(entered.await(2, TimeUnit.SECONDS))
            val terminal = terminal(AndroidTunnelTransitionTerminalKind.TotalTimedOutOutcomeUnknown)
            fixture.dispatcher.fail(terminal)
            assertSame(AndroidVpnServiceDestroyRelease.InProgress, fixture.coordinator.releaseSnapshot())
            assertSame(terminal, fixture.actorFailures.single())
            assertEquals(1, fixture.cleanups.get())
            finish.countDown()
            action.get(2, TimeUnit.SECONDS)
            fixture.assertReleased()
        } finally {
            finish.countDown()
            executor.shutdownNow()
        }
    }

    @Test
    fun logicalCleanupExceptionRetainsOwnerAndReportsFailureWithoutSuccessOrRetry() {
        val failure = IllegalStateException("injected logical cleanup failure")
        val fixture = Fixture(cleanup = { throw failure })
        fixture.coordinator.dispatch(fixture.dispatcher, fixture.actorFailures::add)
        assertSame(failure, assertThrows(IllegalStateException::class.java) { fixture.dispatcher.runAction() })
        fixture.dispatcher.fail(terminal(AndroidTunnelTransitionTerminalKind.ActionFailed, failure))
        assertSame(fixture.owner, fixture.process.activeOwner)
        val outcome = fixture.coordinator.releaseSnapshot() as AndroidVpnServiceDestroyRelease.Failed
        assertSame(failure, outcome.failure)
        assertSame(failure, fixture.releaseFailures.single())
        assertEquals(1, fixture.cleanups.get())
    }

    @Test
    fun rejectedLogicalCleanupFailureCannotMasqueradeAsSuccessfulFallback() {
        val failure = IllegalStateException("injected rejected cleanup failure")
        val fixture = Fixture(accepted = false, cleanup = { throw failure })
        assertFalse(fixture.coordinator.dispatch(fixture.dispatcher, fixture.actorFailures::add))
        assertSame(fixture.owner, fixture.process.activeOwner)
        assertSame(failure, (fixture.coordinator.releaseSnapshot() as AndroidVpnServiceDestroyRelease.Failed).failure)
        assertSame(failure, fixture.releaseFailures.single())
    }

    @Test
    fun throwingDispatcherReleasesExactOwnerAndPreservesOriginalException() {
        val fixture = Fixture()
        val failure = IllegalStateException("injected dispatch failure")
        fixture.dispatcher.throwOnDispatch = failure
        assertSame(failure, assertThrows(IllegalStateException::class.java) {
            fixture.coordinator.dispatch(fixture.dispatcher, fixture.actorFailures::add)
        })
        fixture.assertReleased()
    }

    private class Fixture(accepted: Boolean = true, cleanup: () -> Unit = {}) {
        val process = AndroidVpnProcessState<Any>()
        val owner = Any()
        val cleanups = AtomicInteger()
        val actorFailures = mutableListOf<AndroidTunnelTransitionTerminal>()
        val releaseFailures = mutableListOf<Throwable>()
        val dispatcher = Dispatcher(accepted)
        val coordinator = AndroidVpnServiceDestroyCoordinator(
            releaseExactOwner = {
                process.releaseOwner(owner) {
                    cleanups.incrementAndGet()
                    cleanup()
                }
            },
            reportReleaseFailure = releaseFailures::add,
        )

        init { process.replaceOwner(owner) }

        fun assertReleased() {
            assertNull(process.activeOwner)
            assertSame(AndroidVpnServiceDestroyRelease.Released, coordinator.releaseSnapshot())
            assertEquals(1, cleanups.get())
            assertTrue(releaseFailures.isEmpty())
        }
    }

    private class Dispatcher(private val accepted: Boolean) : AndroidTunnelTransitionDispatcher {
        var throwOnDispatch: Throwable? = null
        var actionRuns = 0
        private var action: (() -> Unit)? = null
        private var failure: ((AndroidTunnelTransitionTerminal) -> Unit)? = null

        override fun dispatch(name: String, onAcceptedFailure: (AndroidTunnelTransitionTerminal) -> Unit, action: () -> Unit): Boolean {
            check(name == "service-destroyed")
            throwOnDispatch?.let { throw it }
            this.action = action
            failure = onAcceptedFailure
            return accepted
        }

        fun runAction() { actionRuns += 1; checkNotNull(action).invoke() }
        fun fail(terminal: AndroidTunnelTransitionTerminal) { checkNotNull(failure).invoke(terminal) }
        override fun snapshot(): AndroidTunnelTransitionOwnerSnapshot = error("destroy coordinator must not inspect or rewrite actor state")
    }

    private companion object {
        fun terminal(kind: AndroidTunnelTransitionTerminalKind, cause: Throwable? = null) = AndroidTunnelTransitionTerminal(
            AndroidTunnelTransitionTicket(1, 1), "service-destroyed", kind, 1, 2, "injected deterministic actor terminal", cause,
        )
    }
}
