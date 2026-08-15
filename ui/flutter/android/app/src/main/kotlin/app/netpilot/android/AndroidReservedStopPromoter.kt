package app.netpilot.android

/** Observable result of one bounded durable Stop-waiter promotion scan. */
internal sealed interface AndroidReservedStopPromotionResult {
    data object NoWaiter : AndroidReservedStopPromotionResult

    data class Waiting(
        val commandRef: AndroidHostCommandRef,
        val blockingEffectID: String,
    ) : AndroidReservedStopPromotionResult

    data class Promoted(
        val commandRef: AndroidHostCommandRef,
        val committedHostStateVersion: AndroidHostStateVersion,
        val readyEffectID: String?,
    ) : AndroidReservedStopPromotionResult
}

/**
 * Repository-backed completion loop for a Stop that was durably reserved behind native work.
 *
 * The blocker proof commits first. This scanner then re-reads the complete Authority, performs the
 * Stop takeover in a second exact CAS, and only after commit releases its Ready cleanup ticket.
 * Running it after every handler and before every process-start Ready scan closes both the ordinary
 * continuation path and the crash-after-blocker-commit window.
 */
internal class AndroidReservedStopPromoter(
    private val repository: AndroidPlatformStateRepository,
    private val outboxScheduler: AndroidPlatformOutboxScheduler,
    private val clock: () -> Long = System::currentTimeMillis,
) {
    fun promote(scheduleWake: Boolean = true): AndroidReservedStopPromotionResult {
        val now = positiveClock()
        repeat(MAX_CAS_ATTEMPTS) {
            var plannedWaiter: WaiterIdentity? = null
            val applied = try {
                repository.applyAuthorityTransition { current ->
                    val waiter = current.host.lifecycleOwnership.reservedStop
                        ?: return@applyAuthorityTransition AndroidPlatformStateAuthorityTransition.Replay(current)
                    plannedWaiter = WaiterIdentity(waiter.command.ref, waiter.blockingEffectID)
                    AndroidPlatformStopAuthorityTransitionPolicy.promoteReservedStop(
                        current = current,
                        nowUnixMs = now,
                    )
                }
            } catch (_: AndroidPlatformStateConflictException) {
                // Re-read the winner and deterministically re-plan against its exact owner fence.
                return@repeat
            }
            if (!applied.committed) {
                val waiter = applied.authority.host.lifecycleOwnership.reservedStop
                    ?: return AndroidReservedStopPromotionResult.NoWaiter
                return AndroidReservedStopPromotionResult.Waiting(
                    commandRef = waiter.command.ref,
                    blockingEffectID = waiter.blockingEffectID,
                )
            }
            val waiter = requireNotNull(plannedWaiter) {
                "Reserved Stop promotion commit lost its exact waiter identity"
            }
            val ticket = applied.postCommitWork
            if (scheduleWake && ticket != null) {
                outboxScheduler.schedule(
                    ticket.copy(committedHostStateVersion = applied.authority.host.version),
                )
            }
            return AndroidReservedStopPromotionResult.Promoted(
                commandRef = waiter.commandRef,
                committedHostStateVersion = applied.authority.host.version,
                readyEffectID = ticket?.effectID,
            )
        }
        throw IllegalStateException("Reserved Stop promotion lost repeated Host CAS races")
    }

    private fun positiveClock(): Long {
        val value = try {
            clock()
        } catch (failure: Throwable) {
            throw IllegalStateException("Reserved Stop promotion clock failed", failure)
        }
        return value.takeIf { it > 0 }
            ?: throw IllegalStateException("Reserved Stop promotion clock is not positive")
    }

    private data class WaiterIdentity(
        val commandRef: AndroidHostCommandRef,
        val blockingEffectID: String,
    )

    private companion object {
        const val MAX_CAS_ATTEMPTS = 8
    }
}
