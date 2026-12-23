package app.netpilot.android

import app.netpilot.contract.v1.AdoptLegacyRoutingPolicyAuthorityResponse
import app.netpilot.contract.v1.ExecuteRequest
import app.netpilot.contract.v1.ExecuteResponse
import app.netpilot.contract.v1.ListProfilesResponse
import app.netpilot.contract.v1.MutationReceipt
import app.netpilot.contract.v1.MutationState
import app.netpilot.contract.v1.RequestEnvelope
import app.netpilot.contract.v1.StateVersion
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidRoutingPolicyAuthorityMigrationCoordinatorTest {
    @Test
    fun `cold start failure leaves no reservation and a retry uses the original handoff`() {
        val store = FakeHandoffStore(legacyHandoff())
        var first = true
        val core = FakeRoutingPolicyCore(onPrepare = {
            if (first) {
                first = false
                error("startup interrupted")
            }
        })
        val coordinator = AndroidRoutingPolicyAuthorityMigrationCoordinator(
            store, core, clock = { NOW }, nonce = { "d".repeat(32) },
        )
        val failure = runCatching { coordinator.converge() }.exceptionOrNull()
        assertEquals("startup interrupted", failure?.message)
        assertTrue(store.transitions.isEmpty())
        assertTrue(core.requests.isEmpty())
        assertEquals(AndroidRoutingPolicyHandoffState.Complete, coordinator.converge().state)
        assertEquals(listOf("reserve", "core_commit", "complete"), store.transitions)
    }

    @Test
    fun `an existing reservation expiring during startup cannot be resubmitted or renewed`() {
        val reserved = legacyHandoff().copy(
            coreMutationLogicalID = "m1:$NOW:${NOW + RECOVERY}:${"b".repeat(32)}",
            coreStateVersion = AndroidCoreStateVersion(CORE_LINEAGE, 7),
        )
        val store = FakeHandoffStore(reserved)
        var now = NOW + RECOVERY - 1
        val core = FakeRoutingPolicyCore(onPrepare = { now++ })
        val coordinator = AndroidRoutingPolicyAuthorityMigrationCoordinator(store, core, clock = { now })
        val failure = runCatching { coordinator.converge() }.exceptionOrNull()
        assertTrue(failure is AndroidControlV1OperationException)
        assertTrue(store.transitions.isEmpty())
        assertTrue(core.requests.isEmpty())
        assertEquals(reserved, store.loadRoutingPolicyHandoff())
    }

    @Test
    fun `slow first initialization must not spend either request deadline or repeat after completion`() {
        var now = NOW
        var preparations = 0
        val store = FakeHandoffStore(legacyHandoff())
        val core = FakeRoutingPolicyCore(onPrepare = {
            now += 15_000
            preparations++
        })
        val coordinator = AndroidRoutingPolicyAuthorityMigrationCoordinator(
            handoffStore = store,
            core = core,
            clock = { now },
            nonce = { "c".repeat(32) },
        )
        repeat(2) { assertEquals(AndroidRoutingPolicyHandoffState.Complete, coordinator.converge().state) }
        assertEquals(1, preparations)
        assertEquals(2, core.requests.size)
        for (request in core.requests) assertEquals(now + 5_000, request.deadlineUnixMs)
        assertEquals(now, core.requests.last().mutationRef.createdUnixMs)
    }

    @Test
    fun `legacy handoff reserves one intent commits Core and completes Host`() {
        val store = FakeHandoffStore(legacyHandoff())
        val core = FakeRoutingPolicyCore()
        val coordinator = AndroidRoutingPolicyAuthorityMigrationCoordinator(
            handoffStore = store,
            core = core,
            clock = { NOW },
            nonce = { "a".repeat(32) },
        )

        val completed = coordinator.converge()

        assertEquals(AndroidRoutingPolicyHandoffState.Complete, completed.state)
        assertEquals(
            listOf("reserve", "core_commit", "complete"),
            store.transitions,
        )
        assertEquals(
            listOf(
                ExecuteRequest.OperationCase.LIST_PROFILES,
                ExecuteRequest.OperationCase.ADOPT_LEGACY_ROUTING_POLICY_AUTHORITY,
            ),
            core.requests.map { it.execute.operationCase },
        )
        val adoption = core.requests.last()
        assertTrue(adoption.hasMutationRef())
        assertEquals(
            "m1:$NOW:${NOW + RECOVERY}:${"a".repeat(32)}",
            adoption.mutationRef.logicalId,
        )
        assertEquals(7, adoption.execute.adoptLegacyRoutingPolicyAuthority
            .expectedCatalogStateVersion.generation)
        assertEquals(WITNESS, completed.adoptionWitnessSHA256)
    }

    @Test
    fun `reserved handoff replays exact logical intent and pending handoff needs no Core call`() {
        val reserved = legacyHandoff().copy(
            coreMutationLogicalID = "m1:$NOW:${NOW + RECOVERY}:${"b".repeat(32)}",
            coreStateVersion = AndroidCoreStateVersion(CORE_LINEAGE, 7),
        )
        val replayStore = FakeHandoffStore(reserved)
        val replayCore = FakeRoutingPolicyCore()
        val replayed = AndroidRoutingPolicyAuthorityMigrationCoordinator(
            replayStore,
            replayCore,
            clock = { NOW + 1 },
            nonce = { error("reserved intent must not allocate another nonce") },
        ).converge()
        assertEquals(AndroidRoutingPolicyHandoffState.Complete, replayed.state)
        assertEquals(listOf("core_commit", "complete"), replayStore.transitions)
        assertEquals(1, replayCore.requests.count {
            it.execute.operationCase ==
                ExecuteRequest.OperationCase.ADOPT_LEGACY_ROUTING_POLICY_AUTHORITY
        })

        val pending = reserved.copy(
            state = AndroidRoutingPolicyHandoffState.CoreCommittedHostPending,
            coreStateVersion = AndroidCoreStateVersion(CORE_LINEAGE, 9),
            adoptionWitnessSHA256 = WITNESS,
        )
        val pendingStore = FakeHandoffStore(pending)
        val noCore = FakeRoutingPolicyCore(failOnCall = true)
        val completed = AndroidRoutingPolicyAuthorityMigrationCoordinator(
            pendingStore,
            noCore,
            clock = { NOW + 2 },
        ).converge()
        assertEquals(AndroidRoutingPolicyHandoffState.Complete, completed.state)
        assertEquals(listOf("complete"), pendingStore.transitions)
    }

    private class FakeRoutingPolicyCore(
        private val failOnCall: Boolean = false,
        private val onPrepare: () -> Unit = {},
    ) : AndroidControlV1CoreRuntimeOperations {
        val requests = mutableListOf<RequestEnvelope>()

        override fun prepareCore() {
            if (failOnCall) error("Core must not be initialized")
            onPrepare()
        }

        override fun execute(request: RequestEnvelope): ExecuteResponse {
            if (failOnCall) error("Core must not be called")
            requests += request
            return when (request.execute.operationCase) {
                ExecuteRequest.OperationCase.LIST_PROFILES -> ExecuteResponse.newBuilder()
                    .setListProfiles(
                        ListProfilesResponse.newBuilder()
                            .setStateVersion(coreVersion(7)),
                    )
                    .build()
                ExecuteRequest.OperationCase.ADOPT_LEGACY_ROUTING_POLICY_AUTHORITY ->
                    ExecuteResponse.newBuilder()
                        .setAdoptLegacyRoutingPolicyAuthority(
                            AdoptLegacyRoutingPolicyAuthorityResponse.newBuilder()
                                .setAdoptionWitnessSha256(WITNESS)
                                .setMutation(
                                    MutationReceipt.newBuilder()
                                        .setRef(request.mutationRef)
                                        .setState(MutationState.MUTATION_STATE_COMMITTED)
                                        .setStateVersion(coreVersion(9))
                                        .setTerminalUnixMs(NOW + 10),
                                ),
                        )
                        .build()
                else -> error("unexpected Core operation ${request.execute.operationCase}")
            }
        }
    }

    private class FakeHandoffStore(
        private var value: AndroidRoutingPolicyAuthorityHandoff,
    ) : AndroidRoutingPolicyAuthorityHandoffStore {
        val transitions = mutableListOf<String>()

        override fun loadRoutingPolicyHandoff(): AndroidRoutingPolicyAuthorityHandoff = value

        override fun reserveRoutingPolicyAdoption(
            expected: AndroidRoutingPolicyAuthorityHandoff,
            logicalID: String,
            expectedCoreStateVersion: AndroidCoreStateVersion,
        ): AndroidRoutingPolicyAuthorityHandoff {
            assertEquals(expected, value)
            transitions += "reserve"
            value = value.copy(
                coreMutationLogicalID = logicalID,
                coreStateVersion = expectedCoreStateVersion,
            )
            return value
        }

        override fun recordRoutingPolicyCoreCommit(
            expected: AndroidRoutingPolicyAuthorityHandoff,
            committedCoreStateVersion: AndroidCoreStateVersion,
            adoptionWitnessSHA256: String,
        ): AndroidRoutingPolicyAuthorityHandoff {
            assertEquals(expected, value)
            transitions += "core_commit"
            value = value.copy(
                state = AndroidRoutingPolicyHandoffState.CoreCommittedHostPending,
                coreStateVersion = committedCoreStateVersion,
                adoptionWitnessSHA256 = adoptionWitnessSHA256,
            )
            return value
        }

        override fun completeRoutingPolicyHandoff(
            expected: AndroidRoutingPolicyAuthorityHandoff,
        ): AndroidRoutingPolicyAuthorityHandoff {
            assertEquals(expected, value)
            transitions += "complete"
            value = value.copy(state = AndroidRoutingPolicyHandoffState.Complete)
            return value
        }
    }

    private companion object {
        const val NOW = 1_800_000_000_000L
        const val RECOVERY = 30L * 24 * 60 * 60 * 1_000
        const val CORE_LINEAGE = "s1:11111111111111111111111111111111"
        const val HOST_LINEAGE = "h1:22222222222222222222222222222222"
        const val WITNESS =
            "sha256:3333333333333333333333333333333333333333333333333333333333333333"

        fun legacyHandoff() = AndroidRoutingPolicyAuthorityHandoff(
            state = AndroidRoutingPolicyHandoffState.Legacy,
            legacySmartRouting = true,
            legacyPreferencesGeneration = 4,
            legacyHostStateVersion = AndroidHostStateVersion(HOST_LINEAGE, 5),
        )

        fun coreVersion(generation: Long): StateVersion = StateVersion.newBuilder()
            .setLineage(CORE_LINEAGE)
            .setGeneration(generation)
            .build()
    }
}
