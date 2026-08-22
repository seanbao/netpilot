package app.netpilot.android

import java.util.concurrent.atomic.AtomicReference

/** Process-reference release only. It neither claims nor changes physical cleanup evidence. */
internal sealed interface AndroidVpnServiceDestroyRelease {
    data object Pending : AndroidVpnServiceDestroyRelease
    data object InProgress : AndroidVpnServiceDestroyRelease
    data object Released : AndroidVpnServiceDestroyRelease
    data object NotCurrentOwner : AndroidVpnServiceDestroyRelease
    data class Failed(val failure: Throwable) : AndroidVpnServiceDestroyRelease
}

/**
 * Joins framework destruction to the exact process-owner release after the Service has already
 * closed admission and started its existing local retirement. Rejection and accepted-task failure
 * must not leave that destroyed instance published merely because its actor action never ran.
 *
 * releaseExactOwner must use the production exact-instance fence and bounded, idempotent logical
 * cleanup. It must not wait for native work, start a successor or erase physical retirement facts.
 * One release attempt is shared by normal action, rejection and failure, including an outcome-
 * unknown callback racing an action already inside release. A failed release remains Failed and
 * observable; it is never rewritten as Released, and later callbacks do not silently retry it.
 */
internal class AndroidVpnServiceDestroyCoordinator(
    private val releaseExactOwner: () -> Boolean,
    private val reportReleaseFailure: (Throwable) -> Unit,
) {
    private val releaseState = AtomicReference<AndroidVpnServiceDestroyRelease>(AndroidVpnServiceDestroyRelease.Pending)

    fun releaseSnapshot(): AndroidVpnServiceDestroyRelease = releaseState.get()

    /** Returns actor admission only, not proof of process release or physical cleanup success. */
    fun dispatch(
        dispatcher: AndroidTunnelTransitionDispatcher,
        reportAcceptedFailure: (AndroidTunnelTransitionTerminal) -> Unit,
    ): Boolean {
        val accepted = try {
            dispatcher.dispatch(
                name = "service-destroyed",
                onAcceptedFailure = { terminal ->
                    // Also covers an accepted action that timed out before its first instruction.
                    releaseOnce()
                    reportAcceptedFailure(terminal)
                },
                action = {
                    val result = releaseOnce()
                    // Keep a real logical-cleanup exception visible to the actor as ActionFailed.
                    if (result is AndroidVpnServiceDestroyRelease.Failed) throw result.failure
                },
            )
        } catch (failure: Throwable) {
            releaseOnce()
            throw failure
        }
        if (!accepted) releaseOnce()
        return accepted
    }

    private fun releaseOnce(): AndroidVpnServiceDestroyRelease {
        if (!releaseState.compareAndSet(AndroidVpnServiceDestroyRelease.Pending, AndroidVpnServiceDestroyRelease.InProgress)) {
            return releaseState.get()
        }
        val result = try {
            if (releaseExactOwner()) AndroidVpnServiceDestroyRelease.Released
            else AndroidVpnServiceDestroyRelease.NotCurrentOwner
        } catch (failure: Throwable) {
            AndroidVpnServiceDestroyRelease.Failed(failure)
        }
        releaseState.set(result)
        if (result is AndroidVpnServiceDestroyRelease.Failed) {
            try {
                reportReleaseFailure(result.failure)
            } catch (reportFailure: Throwable) {
                if (reportFailure !== result.failure) result.failure.addSuppressed(reportFailure)
            }
        }
        return result
    }
}
