package app.netpilot.android

import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** Host-only custody join; the fake install inputs do not prove Go/JNI canonical validation. */
class RuntimeFlowNetworkCustodyTest {
    @Test
    fun `actual client parses immutable native receipt and malformed optional custody stays diagnostic`() {
        val parsed = custodyFlow()
        assertEquals(custodyRef(), parsed.nativePlanCustody)
        val mutations: List<(JSONObject) -> Unit> = listOf(
            { it.remove("routeTargetScopeIdentity") },
            { it.put("routeTargetScopeIdentity", JSONObject.NULL) },
            { it.put("routeTargetScopeEpoch", "1") },
            { it.put("routePlanGeneration", 0) },
            { it.put("routePlanGeneration", 1.5) },
            { it.put("routePlanIdentity", "bad") },
            { it.put("routePlanIdentity", CUSTODY_ROOT_HASH) },
            { it.put("routePlanSourceBound", false) },
            { it.put("routePlanValidUntilUnixMs", "11000") },
            { it.put("routeOwnerEpoch", "rm1:${"f".repeat(32)}:1") },
            { it.remove("routeAttemptOwnerEpoch") },
        )
        for ((index, mutate) in mutations.withIndex()) {
            val value = custodyConnectionJSON()
            mutate(value.getJSONObject("metadata"))
            val flow = custodyParse(value)
            assertEquals("diagnostics $index", "custody-flow", flow.id)
            assertEquals(1_024L, flow.upload)
            // A syntactically valid, but uninstalled root hash is rejected at the registry join.
            if (index == 6) {
                val registry = registry()
                assertTrue(registry.registerInstalled(custodyBuilt(), CUSTODY_OWNER, 11_000L, 1_000L))
                assertNull(registry.capture(flow.copy(state = "new"), 1_000L).flowNetworkCustody)
            } else assertNull("optional invalid capture $index", flow.nativePlanCustody)
        }
    }

    @Test
    fun `firstseen after network change can claim only its actually installed original native plan`() {
        val registry = registry()
        assertTrue(registry.registerInstalled(custodyBuilt(), CUSTODY_OWNER, 11_000L, 1_000L))
        assertTrue(registry.registerInstalled(custodyBuilt(network = CUSTODY_CELL, contextID = "network:cell", planID = custodyHash('5')),
            CUSTODY_OWNER, 11_000L, 2_000L))
        val old = registry.capture(custodyFlow(), 2_000L)
        assertEquals(CUSTODY_WIFI, old.flowNetworkCustody?.network)
        assertEquals("network:wifi", old.flowNetworkCustody?.networkContextID)
        assertNull(registry.capture(custodyFlow(id = "unknown", ref = custodyRef(planID = custodyHash('6'))), 2_000L).flowNetworkCustody)
    }

    @Test
    fun `same scope fresh plan renewal accepts new flow but cannot revive old expired flow`() {
        val registry = registry()
        assertTrue(registry.registerInstalled(custodyBuilt(deadline = 2_000L), CUSTODY_OWNER, 2_000L, 1_000L))
        val old = registry.capture(custodyFlow(ref = custodyRef(deadline = 2_000L)), 1_000L)
        assertNotNull(old.flowNetworkCustody)
        assertFalse(registry.live(old.flowNetworkCustody, 2_000L))
        assertTrue(registry.registerInstalled(custodyBuilt(planID = custodyHash('5'), deadline = 4_000L), CUSTODY_OWNER, 4_000L, 2_000L))
        val fresh = registry.capture(custodyFlow(id = "fresh", ref = custodyRef(planID = custodyHash('5'), deadline = 4_000L)), 2_000L)
        assertTrue(registry.live(fresh.flowNetworkCustody, 2_000L))
        assertFalse(registry.live(old.flowNetworkCustody, 1_500L))
        assertFalse(registry.registerInstalled(custodyBuilt(deadline = 2_000L), CUSTODY_OWNER, 2_000L, 1_500L))
    }

    @Test
    fun `repeated daily refresh expiry beyond capacity does not permanently disable learning`() {
        val registry = RuntimeFlowNetworkCustodyRegistry(maximumPlans = 2, elapsedNowNS = { 0L })
        repeat(300) { index ->
            val now = 1_000L + index * 1_000L
            val planID = "sha256:" + (index + 1).toString(16).padStart(64, '0')
            assertTrue("refresh $index", registry.registerInstalled(custodyBuilt(planID = planID, deadline = now + 900L),
                CUSTODY_OWNER, now + 900L, now))
            val flow = registry.capture(custodyFlow(id = "flow-$index", ref = custodyRef(planID = planID, deadline = now + 900L)), now)
            assertTrue("current flow $index", registry.live(flow.flowNetworkCustody, now))
            registry.settleClosed(listOf(flow.copy(closed = true)))
        }
    }

    @Test
    fun `duplicate exact native identity cannot rebind network or extend deadline`() {
        val registry = registry()
        val built = custodyBuilt()
        assertTrue(registry.registerInstalled(built, CUSTODY_OWNER, 11_000L, 1_000L))
        val flow = registry.capture(custodyFlow(), 1_000L)
        assertTrue(registry.registerInstalled(built, CUSTODY_OWNER, 11_000L, 2_000L))
        assertTrue(registry.live(flow.flowNetworkCustody, 2_000L))
        assertFalse(registry.registerInstalled(custodyBuilt(network = CUSTODY_CELL, contextID = "network:cell"),
            CUSTODY_OWNER, 11_000L, 2_000L))
        assertFalse(registry.live(flow.flowNetworkCustody, 2_000L))
        assertNull(registry.capture(custodyFlow(id = "conflict"), 2_000L).flowNetworkCustody)
        val other = registry()
        assertTrue(other.registerInstalled(built, CUSTODY_OWNER, 11_000L, 1_000L))
        assertFalse(other.registerInstalled(custodyBuilt(deadline = 12_000L), CUSTODY_OWNER, 12_000L, 2_000L))
    }

    @Test
    fun `unknown flow and flow overflow cannot be upgraded by later registration or capacity recovery`() {
        val registry = RuntimeFlowNetworkCustodyRegistry(maximumPlans = 2, maximumFlows = 1, elapsedNowNS = { 0L })
        val unknown = custodyFlow(id = "unknown")
        assertNull(registry.capture(unknown, 1_000L).flowNetworkCustody)
        assertTrue(registry.registerInstalled(custodyBuilt(), CUSTODY_OWNER, 11_000L, 1_000L))
        assertNull(registry.capture(unknown.copy(state = "active"), 1_000L).flowNetworkCustody)
        val overflow = custodyFlow(id = "overflow")
        assertNull(registry.capture(overflow, 1_000L).flowNetworkCustody)
        registry.settleClosed(listOf(unknown.copy(closed = true)))
        assertNull(registry.capture(overflow.copy(state = "active"), 1_000L).flowNetworkCustody)
        registry.settleClosed(listOf(overflow.copy(closed = true)))
        assertNotNull(registry.capture(custodyFlow(id = "genuinely-new"), 1_000L).flowNetworkCustody)
    }

    @Test
    fun `live table capacity recovers after expiry and steady clock blocks wall rollback resurrection`() {
        var elapsed = 0L
        val registry = RuntimeFlowNetworkCustodyRegistry(maximumPlans = 1, elapsedNowNS = { elapsed })
        assertTrue(registry.registerInstalled(custodyBuilt(deadline = 2_000L), CUSTODY_OWNER, 2_000L, 1_000L))
        val old = registry.capture(custodyFlow(ref = custodyRef(deadline = 2_000L)), 1_000L)
        assertFalse(registry.registerInstalled(custodyBuilt(planID = custodyHash('5'), deadline = 3_000L), CUSTODY_OWNER, 3_000L, 1_000L))
        elapsed = 1_000_000_000L
        assertFalse(registry.live(old.flowNetworkCustody, 500L))
        assertFalse(registry.registerInstalled(custodyBuilt(deadline = 2_000L), CUSTODY_OWNER, 2_000L, 1_000L))
        assertTrue(registry.registerInstalled(custodyBuilt(planID = custodyHash('5'), deadline = 3_000L), CUSTODY_OWNER, 3_000L, 2_000L))
        assertNotNull(registry.capture(custodyFlow(id = "new", ref = custodyRef(planID = custodyHash('5'), deadline = 3_000L)), 2_000L).flowNetworkCustody)
    }

    @Test
    fun `installed exact hot plan is recognized but wrong plan generation scope and deadline are unclaimed`() {
        val registry = registry()
        val built = custodyBuilt(hotPlanID = custodyHash('5'))
        assertTrue(registry.registerInstalled(built, CUSTODY_OWNER, 11_000L, 1_000L))
        assertNotNull(registry.capture(custodyFlow(ref = custodyRef(planID = custodyHash('5'), deadline = 10_000L)), 1_000L).flowNetworkCustody)
        val refs = listOf(custodyRef(planID = custodyHash('6')), custodyRef(generation = 2),
            custodyRef(scope = custodyHash('6')), custodyRef(deadline = 10_000L), custodyRef(epoch = 2))
        refs.forEachIndexed { index, ref ->
            assertNull(registry.capture(custodyFlow(id = "bad-$index", ref = ref), 1_000L).flowNetworkCustody)
        }
        val mismatchedOwner = registry()
        assertFalse(mismatchedOwner.registerInstalled(built, "rm1:${"f".repeat(32)}:1", 11_000L, 1_000L))
        val noNetwork = registry()
        assertFalse(noNetwork.registerInstalled(built.copy(planningNetworkContext = null), CUSTODY_OWNER, 11_000L, 1_000L))
    }

    @Test
    fun `unrelated manual expiry scheduling does not shorten actual cold plan custody`() {
        val registry = registry()
        assertTrue(registry.registerInstalled(custodyBuilt(), CUSTODY_OWNER, 2_000L, 1_000L))
        val current = registry.capture(custodyFlow(), 1_000L)
        assertTrue(registry.live(current.flowNetworkCustody, 3_000L))
    }

    private fun registry() = RuntimeFlowNetworkCustodyRegistry(elapsedNowNS = { 0L })
}

internal const val CUSTODY_OWNER = "rm1:11111111111111111111111111111111:1"
internal const val CUSTODY_PROFILE = "profile-custody"
internal val CUSTODY_ROOT_HASH = custodyHash('a')
internal val CUSTODY_WIFI = AndroidRoutingNetworkContext(1, 1, AndroidRoutingNetworkTransport.WIFI, false, true, false, 1, 1)
internal val CUSTODY_CELL = AndroidRoutingNetworkContext(2, 2, AndroidRoutingNetworkTransport.CELLULAR, true, true, false, 2, 2)
internal fun custodyHash(value: Char) = "sha256:" + value.toString().repeat(64)

internal fun custodyRef(
    owner: String = CUSTODY_OWNER,
    planID: String = custodyHash('3'),
    generation: Long = 1,
    scope: String = custodyHash('4'),
    epoch: Long = 1,
    deadline: Long = 11_000L,
) = RuntimeNativePlanCustodyRef(owner, planID, generation, scope, epoch, deadline)

internal fun custodyBuilt(
    owner: String = CUSTODY_OWNER,
    network: AndroidRoutingNetworkContext = CUSTODY_WIFI,
    contextID: String = "network:wifi",
    planID: String = custodyHash('3'),
    deadline: Long = 11_000L,
    hotPlanID: String? = null,
): AndroidCoreRoutePlanSnapshot {
    val original = JSONObject().put("type", "proxy_group").put("name", "Proxy")
    val learning = JSONObject().put("identity_sha256", custodyHash('4')).put("epoch", 1).put("scope",
        JSONObject().put("network_context_id", contextID).put("profile", JSONObject().put("id", CUSTODY_PROFILE))
            .put("policy_sha256", custodyHash('c')).put("path_graph_sha256", custodyHash('b')))
    val template = JSONObject().put("identity_sha256", planID).put("generation", 1).put("valid_until_unix_ms", deadline)
        .put("scope_identity_sha256", custodyHash('4')).put("scope_epoch", 1).put("network_context_id", contextID)
        .put("original_path", original)
    val hot = JSONArray()
    if (hotPlanID != null) hot.put(JSONObject().put("plan_identity_sha256", hotPlanID)
        .put("binding", JSONObject().put("scope_identity_sha256", custodyHash('4')).put("scope_epoch", 1).put("original_path", original))
        .put("plan", JSONObject().put("generation", 1).put("network_context_id", contextID).put("valid_until_unix_ms", deadline - 1_000L)))
    val root = JSONObject().put("content_sha256", CUSTODY_ROOT_HASH).put("generation", 1)
        .put("dns_epoch", network.dnsEpoch).put("network_context_id", contextID).put("learning_scope", learning)
        .put("catalog_execution", JSONObject().put("source", JSONObject().put("owner_epoch", owner))
            .put("valid_until_unix_ms", deadline).put("templates", JSONArray().put(template)).put("target_plans", hot))
    return AndroidCoreRoutePlanSnapshot(root.toString(), AndroidRoutePlanSnapshotExpectation(
        network.androidNetworkGeneration, network.revision, 1, CUSTODY_ROOT_HASH, CUSTODY_PROFILE,
        custodyHash('b'), custodyHash('c'), contextID, if (hotPlanID == null) 1 else 2, 0),
        testCoreStateVersion(1), network, custodyHash('c'))
}

internal fun custodyConnectionJSON(id: String = "custody-flow", ref: RuntimeNativePlanCustodyRef? = custodyRef()): JSONObject {
    val metadata = JSONObject().put("host", "cdn.example.com").put("destinationIP", "203.0.113.8").put("destinationPort", "443")
        .put("network", "tcp").put("routeResolutionKind", "profile_fallback").put("routeResolutionMode", "rule")
        .put("routeOriginalAdapter", "Proxy").put("routeRuleFingerprint", custodyHash('d')).put("routePlanRecommendedAdapter", "Proxy")
        .put("routePlanWinnerAdapter", "Proxy")
    if (ref != null) metadata.put("routePlanSourceBound", true).put("routeOwnerEpoch", ref.ownerEpoch)
        .put("routeAttemptOwnerEpoch", ref.ownerEpoch).put("routeAttemptId", "${"2".repeat(32)}:1")
        .put("routePlanIdentity", ref.planIdentitySHA256).put("routePlanGeneration", ref.planGeneration)
        .put("routeTargetScopeIdentity", ref.scopeIdentitySHA256).put("routeTargetScopeEpoch", ref.scopeEpoch)
        .put("routePlanValidUntilUnixMs", ref.validUntilUnixMS)
    return JSONObject().put("id", id).put("metadata", metadata).put("chains", JSONArray().put("Proxy"))
        .put("upload", 1_024).put("download", 0).put("start", "1970-01-01T00:00:01Z").put("rule", "MATCH")
}

internal fun custodyParse(value: JSONObject): RuntimeConnectionSnapshot =
    parseMihomoConnections(JSONObject().put("connections", JSONArray().put(value)).toString(), 1_000L).single()

internal fun custodyFlow(id: String = "custody-flow", ref: RuntimeNativePlanCustodyRef? = custodyRef()) =
    custodyParse(custodyConnectionJSON(id, ref)).copy(state = "new")
