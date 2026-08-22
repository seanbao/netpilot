package app.netpilot.android

import org.json.JSONObject

/** Immutable match-time fields already emitted by native Mihomo, not an inferred network. */
internal data class RuntimeNativePlanCustodyRef(
    val ownerEpoch: String,
    val planIdentitySHA256: String,
    val planGeneration: Long,
    val scopeIdentitySHA256: String,
    val scopeEpoch: Long,
    val validUntilUnixMS: Long,
)

internal data class RuntimeFlowNetworkCustody(
    val native: RuntimeNativePlanCustodyRef,
    val networkContextID: String,
    val network: AndroidRoutingNetworkContext,
    val validUntilUnixMS: Long,
)

/** Missing/invalid optional native custody must not hide lifecycle or transfer diagnostics. */
internal fun parseRuntimeNativePlanCustody(
    metadata: JSONObject,
    attempt: RuntimeRouteAttemptBinding?,
): RuntimeNativePlanCustodyRef? = try {
    if (metadata.opt("routePlanSourceBound") != true || attempt == null) null else {
        val owner = metadata.get("routeOwnerEpoch") as? String ?: error("owner")
        val plan = metadata.get("routePlanIdentity") as? String ?: error("plan")
        val scope = metadata.get("routeTargetScopeIdentity") as? String ?: error("scope")
        val generation = metadata.exactCustodyPositiveLong("routePlanGeneration")
        val epoch = metadata.exactCustodyPositiveLong("routeTargetScopeEpoch")
        val deadline = metadata.exactCustodyPositiveLong("routePlanValidUntilUnixMs")
        require(owner == attempt.nativeOwnerEpoch)
        requireValidRuntimeRouteAttemptBinding(attempt.attemptID, owner)
        require(CUSTODY_SHA256.matches(plan) && CUSTODY_SHA256.matches(scope))
        RuntimeNativePlanCustodyRef(owner, plan, generation, scope, epoch, deadline)
    }
} catch (_: Exception) {
    null
}

/**
 * Joins captured native plan identities to successfully installed Core snapshots. First observation is
 * not establishment proof: only the immutable native scope can select a registered network.
 * Unknown flows stay unknown; renewals cannot extend an older mapping, conflicts poison it,
 * and capacity is diagnostic-only rather than evicting a source to manufacture new authority.
 */
internal class RuntimeFlowNetworkCustodyRegistry(
    private val maximumPlans: Int = 8_192,
    private val maximumFlows: Int = 512,
    private val elapsedNowNS: () -> Long = System::nanoTime,
) {
    private data class PlanKey(val owner: String, val identity: String, val generation: Long)
    private data class PlanMapping(val custody: RuntimeFlowNetworkCustody?, val retireUnixMS: Long)
    private data class TrackedFlow(
        val native: RuntimeNativePlanCustodyRef?,
        val custody: RuntimeFlowNetworkCustody?,
    )

    private val lock = Any()
    // A conflict is retained only until both source deadlines expire, never as permanent capacity.
    private val plans = linkedMapOf<PlanKey, PlanMapping>()
    private val flows = linkedMapOf<Pair<String, Long>, TrackedFlow>()
    private var logicalUnixMS = 0L
    private var logicalElapsedNS = elapsedNowNS()

    init {
        require(maximumPlans > 0 && maximumFlows > 0)
    }

    /** Caller must have verified both the native install receipt and exact-owner status. */
    fun registerInstalled(
        built: AndroidCoreRoutePlanSnapshot,
        ownerEpoch: String,
        installedValidUntilUnixMS: Long,
        nowUnixMS: Long,
    ): Boolean {
        val network = built.planningNetworkContext ?: return false
        val parsed = try {
            val root = JSONObject(built.canonicalPayload)
            val learning = root.getJSONObject("learning_scope")
            val scope = learning.getJSONObject("scope")
            val catalog = root.getJSONObject("catalog_execution")
            val catalogSource = catalog.getJSONObject("source")
            val identity = learning.get("identity_sha256") as? String ?: error("identity")
            val epoch = learning.exactCustodyPositiveLong("epoch")
            val context = scope.get("network_context_id") as? String ?: error("network")
            require(CUSTODY_SHA256.matches(identity))
            require(catalogSource.get("owner_epoch") == ownerEpoch)
            require(root.get("content_sha256") == built.expectation.contentSHA256)
            require(root.exactCustodyPositiveLong("generation") == built.expectation.generation)
            require(root.get("network_context_id") == context && context == built.expectation.networkContextID)
            require(scope.getJSONObject("profile").get("id") == built.expectation.profileID)
            require(scope.get("policy_sha256") == built.expectation.policySHA256)
            require(scope.get("path_graph_sha256") == built.expectation.graphSHA256)
            require(network.androidNetworkGeneration == built.expectation.androidNetworkGeneration)
            require(network.revision == built.expectation.networkGeneration)
            require(root.exactCustodyPositiveLong("dns_epoch") == network.dnsEpoch)
            require(nowUnixMS > 0L && installedValidUntilUnixMS > nowUnixMS)
            val executionDeadline = catalog.exactCustodyPositiveLong("valid_until_unix_ms")
            // Native cold and hot selections use snapshot generation, not the plan's own field.
            val generation = built.expectation.generation
            fun custody(planID: String, deadline: Long): RuntimeFlowNetworkCustody {
                require(CUSTODY_SHA256.matches(planID))
                // Status deadline also schedules removal of unrelated manual records. Native
                // cold/hot metadata uses its own execution/template/plan minimum instead.
                require(deadline > nowUnixMS)
                require(deadline - nowUnixMS <= MAX_CUSTODY_LIFETIME_MS)
                return RuntimeFlowNetworkCustody(
                    RuntimeNativePlanCustodyRef(ownerEpoch, planID, generation, identity, epoch, deadline),
                    context, network, deadline,
                )
            }
            val result = mutableListOf<RuntimeFlowNetworkCustody>()
            val templateDeadlines = mutableMapOf<Pair<String, String>, Long>()
            val templates = catalog.getJSONArray("templates")
            for (index in 0 until templates.length()) {
                val template = templates.getJSONObject(index)
                require(template.get("scope_identity_sha256") == identity && template.exactCustodyPositiveLong("scope_epoch") == epoch)
                require(template.get("network_context_id") == context && template.exactCustodyPositiveLong("generation") == generation)
                val deadline = minOf(executionDeadline, template.exactCustodyPositiveLong("valid_until_unix_ms"))
                val original = template.getJSONObject("original_path").custodyPathKey()
                require(templateDeadlines.put(original, deadline) == null)
                result += custody(template.get("identity_sha256") as? String ?: error("template identity"), deadline)
            }
            val hotPlans = catalog.getJSONArray("target_plans")
            for (index in 0 until hotPlans.length()) {
                val hot = hotPlans.getJSONObject(index)
                val binding = hot.getJSONObject("binding")
                val plan = hot.getJSONObject("plan")
                require(binding.get("scope_identity_sha256") == identity && binding.exactCustodyPositiveLong("scope_epoch") == epoch)
                require(plan.get("network_context_id") == context && plan.exactCustodyPositiveLong("generation") == generation)
                val templateDeadline = templateDeadlines[binding.getJSONObject("original_path").custodyPathKey()] ?: error("missing template")
                result += custody(hot.get("plan_identity_sha256") as? String ?: error("hot identity"),
                    minOf(templateDeadline, plan.exactCustodyPositiveLong("valid_until_unix_ms")))
            }
            // Temporary/persistent native selections have no learning scope. Their own channels
            // remain intact, but cannot manufacture a scope/network claim in this passive join.
            require(result.size <= 4_096 && result.map { it.native.planIdentitySHA256 }.distinct().size == result.size)
            result
        } catch (_: Exception) {
            return false
        }
        return synchronized(lock) {
            val now = advanceTime(nowUnixMS)
            pruneExpired(now)
            if (parsed.any { it.validUntilUnixMS <= now }) return@synchronized false
            val additions = parsed.count { !plans.containsKey(it.native.key()) }
            if (plans.size + additions > maximumPlans) return@synchronized false
            var accepted = true
            for (next in parsed) {
                val key = next.native.key()
                val previous = plans[key]
                if (previous == null) {
                    plans[key] = PlanMapping(next, next.validUntilUnixMS)
                } else if (previous.custody != next) {
                    plans[key] = PlanMapping(null, maxOf(previous.retireUnixMS, next.validUntilUnixMS))
                    accepted = false
                }
            }
            accepted
        }
    }

    fun capture(snapshot: RuntimeConnectionSnapshot, nowUnixMS: Long): RuntimeConnectionSnapshot = synchronized(lock) {
        val now = advanceTime(nowUnixMS)
        pruneExpired(now)
        val key = snapshot.id to snapshot.createdAt
        val previous = flows[key]
        val native = snapshot.nativePlanCustody
        val tracked = if (previous != null) {
            if (previous.native == native) previous else TrackedFlow(null, null).also { flows[key] = it }
        } else {
            val mapping = native?.let { plans[it.key()]?.custody }
            // `new` is differ bookkeeping, NOT network proof. The exact native receipt remains
            // the proof; restricting admission to new prevents an overflow retry from upgrading
            // a previously untracked active/closed flow after capacity becomes available.
            val custody = mapping?.takeIf { snapshot.state == "new" && it.native == native }
            TrackedFlow(native, custody).also {
                if (flows.size < maximumFlows) flows[key] = it
            }
        }
        // A full tracking table must not produce an unretained first-seen claim.
        snapshot.copy(flowNetworkCustody = tracked.custody?.takeIf { flows[key] === tracked && liveLocked(it, now) })
    }

    fun live(custody: RuntimeFlowNetworkCustody?, nowUnixMS: Long): Boolean = synchronized(lock) {
        val now = advanceTime(nowUnixMS)
        pruneExpired(now)
        custody != null && liveLocked(custody, now)
    }

    private fun liveLocked(custody: RuntimeFlowNetworkCustody, nowUnixMS: Long): Boolean {
        // Referential identity latches the actual first install, not an equal later replacement.
        return plans[custody.native.key()]?.custody === custody && nowUnixMS > 0L && nowUnixMS < custody.validUntilUnixMS
    }

    private fun RuntimeNativePlanCustodyRef.key() = PlanKey(ownerEpoch, planIdentitySHA256, planGeneration)

    private fun advanceTime(nowUnixMS: Long): Long {
        val elapsed = elapsedNowNS()
        val deltaMS = ((elapsed - logicalElapsedNS).coerceAtLeast(0L) / 1_000_000L)
        logicalUnixMS = maxOf(nowUnixMS, logicalUnixMS + deltaMS)
        // Preserve fractional elapsed time so rapid polls cannot stop the steady clock.
        logicalElapsedNS += deltaMS * 1_000_000L
        return logicalUnixMS
    }

    private fun pruneExpired(nowUnixMS: Long) {
        plans.entries.removeAll { it.value.retireUnixMS <= nowUnixMS }
    }

    fun settleClosed(snapshots: List<RuntimeConnectionSnapshot>) = synchronized(lock) {
        snapshots.filter(RuntimeConnectionSnapshot::closed).forEach { flows.remove(it.id to it.createdAt) }
    }

    fun clear() = synchronized(lock) {
        plans.clear()
        flows.clear()
    }
}

private fun JSONObject.exactCustodyPositiveLong(key: String): Long = when (val value = get(key)) {
    is Long -> value
    is Int -> value.toLong()
    else -> error("not an exact signed integer")
}.also { require(it > 0L) }

private fun JSONObject.custodyPathKey(): Pair<String, String> =
    (get("type") as? String ?: error("path type")) to
        (if (has("name")) get("name") as? String ?: error("path name") else "")

private val CUSTODY_SHA256 = Regex("sha256:[0-9a-f]{64}")
private const val MAX_CUSTODY_LIFETIME_MS = 7L * 24L * 60L * 60L * 1_000L
