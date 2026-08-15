package app.netpilot.android

internal enum class AndroidRoutingPolicyHandoffState {
    Legacy,
    CoreCommittedHostPending,
    Complete,
}

internal data class AndroidRoutingPolicyAuthorityHandoff(
    val state: AndroidRoutingPolicyHandoffState,
    val legacySmartRouting: Boolean,
    val legacyPreferencesGeneration: Long,
    val legacyHostStateVersion: AndroidHostStateVersion,
    val coreMutationLogicalID: String? = null,
    val coreStateVersion: AndroidCoreStateVersion? = null,
    val adoptionWitnessSHA256: String? = null,
) {
    init {
        require(legacyPreferencesGeneration > 0) {
            "routing-policy handoff preference generation must be positive"
        }
        val reserved = coreMutationLogicalID != null
        require(reserved == (coreStateVersion != null)) {
            "routing-policy handoff Core mutation/version presence differs"
        }
        require(
            coreMutationLogicalID == null || MUTATION_LOGICAL_ID.matches(coreMutationLogicalID)
        ) {
            "routing-policy handoff mutation logical ID is invalid"
        }
        when (state) {
            AndroidRoutingPolicyHandoffState.Legacy -> require(adoptionWitnessSHA256 == null) {
                "legacy routing-policy handoff carries an adoption witness"
            }
            AndroidRoutingPolicyHandoffState.CoreCommittedHostPending,
            AndroidRoutingPolicyHandoffState.Complete,
            -> require(reserved && ADOPTION_WITNESS.matches(adoptionWitnessSHA256.orEmpty())) {
                "committed routing-policy handoff is incomplete"
            }
        }
    }

    val reserved: Boolean
        get() = coreMutationLogicalID != null

    companion object {
        private val MUTATION_LOGICAL_ID =
            Regex("m1:[1-9][0-9]*:[1-9][0-9]*:[0-9a-f]{32}")
        private val ADOPTION_WITNESS = Regex("sha256:[0-9a-f]{64}")
    }
}

internal interface AndroidRoutingPolicyAuthorityHandoffStore {
    fun loadRoutingPolicyHandoff(): AndroidRoutingPolicyAuthorityHandoff

    fun reserveRoutingPolicyAdoption(
        expected: AndroidRoutingPolicyAuthorityHandoff,
        logicalID: String,
        expectedCoreStateVersion: AndroidCoreStateVersion,
    ): AndroidRoutingPolicyAuthorityHandoff

    fun recordRoutingPolicyCoreCommit(
        expected: AndroidRoutingPolicyAuthorityHandoff,
        committedCoreStateVersion: AndroidCoreStateVersion,
        adoptionWitnessSHA256: String,
    ): AndroidRoutingPolicyAuthorityHandoff

    fun completeRoutingPolicyHandoff(
        expected: AndroidRoutingPolicyAuthorityHandoff,
    ): AndroidRoutingPolicyAuthorityHandoff
}
