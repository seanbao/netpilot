package app.netpilot.android

/**
 * Bounded fail-closed recovery after durable VpnService retirement becomes outcome-unknown.
 *
 * Replaying native cleanup in the same process is unsafe once its owner has been poisoned. The
 * process may be replaced only after Android has durably accepted the successor JobScheduler
 * baton. The successor process activates a new native proof epoch and converges any deferred Stop
 * from the exact Detached checkpoint.
 */
internal class AndroidVpnServiceRetirementProcessReplacementOwner(
    private val armSuccessorBaton: () -> Unit,
    private val schedule: (delayMs: Long, action: () -> Unit) -> Boolean,
    private val replaceCurrentProcess: () -> Unit,
    private val reportFailure: (message: String, failure: Throwable?) -> Unit = { _, _ -> },
    private val maxArmAttempts: Int = DEFAULT_MAX_ARM_ATTEMPTS,
    private val armRetryDelayMs: Long = DEFAULT_ARM_RETRY_DELAY_MS,
    private val replacementDelayMs: Long = DEFAULT_REPLACEMENT_DELAY_MS,
) {
    init {
        require(maxArmAttempts > 0) { "retirement replacement arm attempts must be positive" }
        require(armRetryDelayMs > 0L) {
            "retirement replacement retry delay must be positive"
        }
        require(replacementDelayMs >= 0L) {
            "retirement replacement delay must not be negative"
        }
    }

    private enum class State {
        Idle,
        Arming,
        WaitingToRetry,
        BatonArmed,
        ReplacementDispatched,
        ArmExhausted,
    }

    private val lock = Any()
    private var state = State.Idle
    private var reason = ""
    private var armAttempts = 0

    /** Returns true only for the first accepted replacement request. */
    fun request(reason: String): Boolean {
        val canonicalReason = reason.trim()
        require(canonicalReason.isNotEmpty()) {
            "retirement replacement reason must not be blank"
        }
        synchronized(lock) {
            if (state != State.Idle) return false
            state = State.Arming
            this.reason = canonicalReason
        }
        attemptArm()
        return true
    }

    private fun attemptArm() {
        val attempt = synchronized(lock) {
            check(state == State.Arming) {
                "retirement replacement arm ran outside its exact owner state"
            }
            armAttempts += 1
            armAttempts
        }
        val failure = runCatching(armSuccessorBaton).exceptionOrNull()
        if (failure == null) {
            synchronized(lock) {
                check(state == State.Arming) {
                    "retirement replacement baton completed outside its exact owner state"
                }
                state = State.BatonArmed
            }
            val posted = runCatching {
                schedule(replacementDelayMs, ::replaceAfterBaton)
            }.getOrElse { schedulingFailure ->
                reportFailure(
                    "durable retirement replacement dispatch failed after successor baton",
                    schedulingFailure,
                )
                false
            }
            if (!posted) {
                // Killing inline is safe only here: the durable successor baton is already proven.
                replaceAfterBaton()
            }
            return
        }

        reportFailure(
            "durable retirement successor baton arm failed (attempt $attempt/$maxArmAttempts)",
            failure,
        )
        val shouldRetry = synchronized(lock) {
            check(state == State.Arming) {
                "retirement replacement arm failure crossed its exact owner state"
            }
            if (armAttempts >= maxArmAttempts) {
                state = State.ArmExhausted
                false
            } else {
                state = State.WaitingToRetry
                true
            }
        }
        if (!shouldRetry) return

        val posted = runCatching {
            schedule(armRetryDelayMs) {
                val admitted = synchronized(lock) {
                    if (state != State.WaitingToRetry) {
                        false
                    } else {
                        state = State.Arming
                        true
                    }
                }
                if (admitted) attemptArm()
            }
        }.getOrElse { schedulingFailure ->
            reportFailure(
                "durable retirement successor baton retry dispatch failed",
                schedulingFailure,
            )
            false
        }
        if (!posted) {
            synchronized(lock) {
                if (state == State.WaitingToRetry) state = State.ArmExhausted
            }
            reportFailure(
                "durable retirement successor baton retry was rejected; current process retained",
                null,
            )
        }
    }

    private fun replaceAfterBaton() {
        val replacementReason = synchronized(lock) {
            if (state != State.BatonArmed) return
            state = State.ReplacementDispatched
            reason
        }
        reportFailure(
            "durable retirement is replacing the poisoned process after successor baton: " +
                replacementReason,
            null,
        )
        replaceCurrentProcess()
    }

    private companion object {
        const val DEFAULT_MAX_ARM_ATTEMPTS = 3
        const val DEFAULT_ARM_RETRY_DELAY_MS = 1_000L
        const val DEFAULT_REPLACEMENT_DELAY_MS = 250L
    }
}
