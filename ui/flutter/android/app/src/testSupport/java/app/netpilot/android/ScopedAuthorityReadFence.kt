package app.netpilot.android

/** Test-only readiness classification; this never renews or authorizes execution. */
internal object ScopedAuthorityReadFence {
    const val READ_PHASE_MS = 8_000L
    const val HELD_RELEASE_RESERVE_MS = 5_000L

    data class ResourceBudget(val timeoutMS: Int, val absoluteDeadline: Long)
    data class IsolationWindow(val absoluteDeadline: Long, val trialValidUntilUnixMS: Long?)

    fun operationDeadline(globalDeadline: Long, liveHeldDeadline: Long?): Long {
        check(globalDeadline > 0 && (liveHeldDeadline == null || liveHeldDeadline > HELD_RELEASE_RESERVE_MS)) {
            "scope_operation_deadline_unknown global_deadline_ms=$globalDeadline held_deadline_ms=$liveHeldDeadline"
        }
        return if (liveHeldDeadline == null) globalDeadline else minOf(globalDeadline, liveHeldDeadline - HELD_RELEASE_RESERVE_MS)
    }

    fun childDeadline(nowElapsedMS: Long, timeoutMS: Int, absoluteDeadline: Long): Long {
        check(nowElapsedMS >= 0 && timeoutMS > 0 && absoluteDeadline > nowElapsedMS) {
            "scope_child_deadline_exhausted now_elapsed_ms=$nowElapsedMS timeout_ms=$timeoutMS absolute_deadline_ms=$absoluteDeadline"
        }
        return nowElapsedMS + minOf(timeoutMS.toLong(), absoluteDeadline - nowElapsedMS)
    }

    fun readDeadline(nowElapsedMS: Long, operationDeadline: Long): Long =
        childDeadline(nowElapsedMS, READ_PHASE_MS.toInt(), operationDeadline)

    fun resourceBudget(nowElapsedMS: Long, operationDeadline: Long, maxTimeoutMS: Int,
        readReserveMS: Long = READ_PHASE_MS): ResourceBudget {
        check(readReserveMS >= 0 && operationDeadline > readReserveMS && maxTimeoutMS > 0) {
            "scope_resource_budget_unknown operation_deadline_ms=$operationDeadline read_reserve_ms=$readReserveMS max_timeout_ms=$maxTimeoutMS"
        }
        val until = childDeadline(nowElapsedMS, maxTimeoutMS, operationDeadline - readReserveMS)
        return ResourceBudget((until - nowElapsedMS).toInt(), until)
    }

    fun isolationWindow(nowElapsedMS: Long, nowUnixMS: Long, globalDeadline: Long,
        trialValidUntilUnixMS: Long?): IsolationWindow {
        check(nowElapsedMS >= 0 && globalDeadline > nowElapsedMS) {
            "scope_isolation_deadline_exhausted now_elapsed_ms=$nowElapsedMS global_deadline_ms=$globalDeadline"
        }
        if (trialValidUntilUnixMS == null) return IsolationWindow(globalDeadline, null)
        check(nowUnixMS > 0 && trialValidUntilUnixMS > nowUnixMS) {
            "scope_isolation_trial_expired_or_unknown now_unix_ms=$nowUnixMS trial_valid_until_unix_ms=$trialValidUntilUnixMS"
        }
        return IsolationWindow(nowElapsedMS + minOf(globalDeadline - nowElapsedMS, trialValidUntilUnixMS - nowUnixMS),
            trialValidUntilUnixMS)
    }

    fun checkIsolationWindow(window: IsolationWindow, nowElapsedMS: Long, nowUnixMS: Long) {
        check(nowElapsedMS >= 0 && nowElapsedMS < window.absoluteDeadline &&
            (window.trialValidUntilUnixMS == null || nowUnixMS > 0 && nowUnixMS < window.trialValidUntilUnixMS)) {
            "scope_isolation_window_expired now_elapsed_ms=$nowElapsedMS absolute_deadline_ms=${window.absoluteDeadline}" +
                " now_unix_ms=$nowUnixMS trial_valid_until_unix_ms=${window.trialValidUntilUnixMS}"
        }
    }

    data class Identity(
        val ownerEpoch: String,
        val artifactSHA256: String,
        val networkContextID: String,
        val androidNetworkGeneration: Long,
        val networkGeneration: Long,
        val dnsEpoch: Long,
        val routeEpoch: Long,
        val nativeEpoch: Long,
        val ruleRevision: String,
        val proxyRevision: String,
    ) {
        fun known(): Boolean = ownerEpoch.isNotBlank() && artifactSHA256.isNotBlank() && networkContextID.isNotBlank() &&
            androidNetworkGeneration > 0 && networkGeneration > 0 && dnsEpoch > 0 && routeEpoch > 0 && nativeEpoch > 0 &&
            ruleRevision.isNotBlank() && proxyRevision.isNotBlank()
    }

    data class Observation(
        val installed: Boolean,
        val current: Boolean,
        val scopeCount: Long,
        val identity: Identity,
        val validUntilUnixMS: Long,
    )

    enum class Readiness { READY, AWAIT_SAME_SOURCE_REFRESH }
    data class Result(val readiness: Readiness, val diagnostic: String)

    fun assess(observed: Observation, expected: Identity, grantSlotSame: Boolean, grantExpiresAtUnixMS: Long,
        nowUnixMS: Long): Result {
        val same = observed.identity
        val facts = linkedMapOf(
            "expected_identity_known" to expected.known(),
            "observed_identity_known" to same.known(),
            "installed" to observed.installed,
            "scope_count_one" to (observed.scopeCount == 1L),
            "owner_same" to (same.ownerEpoch == expected.ownerEpoch),
            "artifact_same" to (same.artifactSHA256 == expected.artifactSHA256),
            "network_context_same" to (same.networkContextID == expected.networkContextID),
            "android_network_generation_same" to (same.androidNetworkGeneration == expected.androidNetworkGeneration),
            "network_generation_same" to (same.networkGeneration == expected.networkGeneration),
            "dns_epoch_same" to (same.dnsEpoch == expected.dnsEpoch),
            "route_epoch_same" to (same.routeEpoch == expected.routeEpoch),
            "native_epoch_same" to (same.nativeEpoch == expected.nativeEpoch),
            "rule_revision_same" to (same.ruleRevision == expected.ruleRevision),
            "proxy_revision_same" to (same.proxyRevision == expected.proxyRevision),
            "grant_slot_same" to grantSlotSame,
            "grant_expiry_known" to (grantExpiresAtUnixMS >= 0),
            "grant_unexpired" to (grantExpiresAtUnixMS == 0L || grantExpiresAtUnixMS > nowUnixMS),
            "now_known" to (nowUnixMS > 0),
            "scope_expiry_known" to (observed.validUntilUnixMS > 0),
        )
        // Only safe field names, booleans and times; no owner, grant, token or other opaque value.
        val diagnostic = facts.entries.joinToString(" ") { "${it.key}=${it.value}" } +
            " current=${observed.current} now_unix_ms=$nowUnixMS scope_valid_until_unix_ms=${observed.validUntilUnixMS}" +
            " grant_expires_at_unix_ms=$grantExpiresAtUnixMS"
        check(facts.values.all { it }) { "scope_authority_read_fence $diagnostic" }
        // Neither expiry nor a detached noncurrent Host observation permits
        // progress. The caller may only reread within its original absolute
        // deadline; a later independent current observation must pass every
        // identity/grant fence again. This does not classify why Current=false.
        if (observed.validUntilUnixMS <= nowUnixMS || !observed.current) {
            return Result(Readiness.AWAIT_SAME_SOURCE_REFRESH, diagnostic)
        }
        return Result(Readiness.READY, diagnostic)
    }
}
