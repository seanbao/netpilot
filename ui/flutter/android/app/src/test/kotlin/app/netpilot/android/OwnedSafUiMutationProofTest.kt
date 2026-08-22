package app.netpilot.android

import app.netpilot.contract.v1.*
import org.junit.Assert.*
import org.junit.Test

/** Pure custody tests. Journal/query values are synthetic; no device acceptance is implied. */
class OwnedSafUiMutationProofTest {
    @Test fun actualCommittedRefAndItsQuerySupplyTheCreatedProfile() {
        val proof = OwnedSafUiMutationProof()
        val prior = committed(save("original"), "1")
        val actual = committed(save("owned"), "2")
        proof.begin(save("owned"), listOf(prior))
        assertTrue(proof.outcomeUnknown)
        assertNull(proof.committedCandidate(listOf(prior)))
        assertEquals(actual, proof.committedCandidate(listOf(prior, actual)))
        assertEquals("core-created-owned-profile", proof.acknowledge(query(actual)))
        assertFalse(proof.outcomeUnknown)
    }

    @Test fun restoreUsesTheExactBackupCommandAndOriginalReceipt() {
        val expected = ExecuteRequest.newBuilder().setApplyProfileUpdate(ApplyProfileUpdateRequest.newBuilder()
            .setCommand(ProfileUpdateCommand.newBuilder().setKind(ProfileUpdateKind.PROFILE_UPDATE_KIND_BACKUP)
                .setContentDescriptor(descriptor))).build()
        val proof = OwnedSafUiMutationProof()
        val actual = committed(expected, "2")
        proof.begin(expected, emptyList())
        assertEquals(actual, proof.committedCandidate(listOf(actual)))
        assertEquals("core-created-owned-profile", proof.acknowledge(query(actual)))
    }

    @Test fun runningOrLostReplyCannotAuthorizeCleanupOrAnotherMutation() {
        val expected = save("owned")
        val proof = OwnedSafUiMutationProof()
        val actual = committed(expected, "2")
        proof.begin(expected, emptyList())
        assertNull(proof.committedCandidate(listOf(actual.toBuilder().clearTerminalUnixMs()
            .clearStateVersion().setState(MutationState.MUTATION_STATE_RUNNING).build())))
        rejects { proof.begin(save("later input"), emptyList()) }
        rejects { proof.acknowledge(query(actual)) }
        assertTrue(proof.outcomeUnknown)
        assertEquals(actual, proof.committedCandidate(listOf(actual)))
        assertEquals("core-created-owned-profile", proof.acknowledge(query(actual)))
    }

    @Test fun matchingNameOrAfterProfileIdCannotReplaceExactPayloadAdmission() {
        val expected = save("owned")
        val actual = committed(expected, "2")
        val changes = listOf(
            committed(save("other name"), "2"),
            actual.toBuilder().setRef(actual.ref.toBuilder().setOperation(Operation.OPERATION_ACTIVATE_PROFILE)).build(),
            actual.toBuilder().setRef(actual.ref.toBuilder().setPayloadFingerprint("sha256:" + "f".repeat(64))).build(),
            actual.toBuilder().setRef(actual.ref.toBuilder().setLogicalId("")).build(),
        )
        for (changed in changes) {
            val proof = OwnedSafUiMutationProof(); proof.begin(expected, emptyList())
            rejects { proof.committedCandidate(listOf(changed)) }
            assertTrue(proof.outcomeUnknown)
        }
    }

    @Test fun secondAdmissionIsNeverAdoptedEvenWithSameTypedPayload() {
        val proof = OwnedSafUiMutationProof(); val expected = save("owned")
        proof.begin(expected, emptyList())
        rejects { proof.committedCandidate(listOf(committed(expected, "2"), committed(expected, "3"))) }
        assertTrue(proof.outcomeUnknown)
    }

    @Test fun originalHistoryMustKeepFullRowsAndNotOnlyIds() {
        val prior = committed(save("original"), "1")
        val expected = save("owned"); val actual = committed(expected, "2")
        for (rows in listOf(listOf(actual), listOf(prior.toBuilder().setTerminalUnixMs(1234).build(), actual))) {
            val proof = OwnedSafUiMutationProof(); proof.begin(expected, listOf(prior))
            rejects { proof.committedCandidate(rows) }
            assertTrue(proof.outcomeUnknown)
        }
    }

    @Test fun unknownOrRejectedTerminalDoesNotPermitCleanup() {
        for (state in listOf(MutationState.MUTATION_STATE_REJECTED_TERMINAL, MutationState.MUTATION_STATE_EXPIRED,
                MutationState.MUTATION_STATE_OUTCOME_EVICTED)) {
            val proof = OwnedSafUiMutationProof(); val expected = save("owned")
            proof.begin(expected, emptyList())
            rejects { proof.committedCandidate(listOf(committed(expected, "2").toBuilder().setState(state).build())) }
            assertTrue(proof.outcomeUnknown)
        }
    }

    @Test fun queryMustBeForTheFrozenOriginalCommittedReceipt() {
        val actual = committed(save("owned"), "2")
        val other = committed(save("owned"), "3")
        for (response in listOf(query(other), query(actual).toBuilder().clearCommittedProfileId().build(),
                query(actual).toBuilder().setCommittedProfileId("").build(),
                query(actual).toBuilder().setReceipt(actual.toBuilder().setTerminalUnixMs(1234)).build(),
                query(actual).toBuilder().setTerminalError(StructuredError.getDefaultInstance()).build())) {
            val proof = OwnedSafUiMutationProof(); proof.begin(save("owned"), emptyList())
            proof.committedCandidate(listOf(actual))
            rejects { proof.acknowledge(response) }
            assertTrue(proof.outcomeUnknown)
        }
    }

    @Test fun terminalHistoryAndOneOriginalRowPerRefAreRequiredBeforeAnyClick() {
        val prior = committed(save("original"), "1")
        for (rows in listOf(listOf(prior, prior), listOf(prior.toBuilder().setState(MutationState.MUTATION_STATE_RUNNING).build()))) {
            val proof = OwnedSafUiMutationProof()
            rejects { proof.begin(save("owned"), rows) }
            assertFalse(proof.outcomeUnknown)
        }
    }

    private val descriptor = ProfileContentDescriptor.newBuilder().setContentSizeBytes(60)
        .setContentSha256("sha256:" + "a".repeat(64)).build()
    private fun save(name: String) = ExecuteRequest.newBuilder().setSaveProfile(SaveProfileRequest.newBuilder()
        .setSourceName(name).setContentDescriptor(descriptor)
        .setInitialRoutingPolicy(InitialRoutingPolicySelection.newBuilder().setBuiltIn(SelectBuiltInPolicyCommand.newBuilder()
            .setRef(BuiltInPolicyRef.newBuilder().setId("smart-balanced-v1").setVersion(2))
            .setExpectedProfileContentSha256(descriptor.contentSha256)))).build()
    private fun committed(input: ExecuteRequest, nonce: String): MutationReceipt {
        val ref = MutationRef.newBuilder().setLogicalId("m1:1000:61000:${nonce.repeat(32)}")
            .setCreatedUnixMs(1000).setExpiresUnixMs(61000)
            .setOperation(checkNotNull(input.operationCase.coreMutationOperation()))
            .setPayloadFingerprint(AndroidControlV1MutationCanonicalizer.canonicalize(input).fingerprint).build()
        return MutationReceipt.newBuilder().setRef(ref).setState(MutationState.MUTATION_STATE_COMMITTED)
            .setStateVersion(StateVersion.newBuilder().setLineage("source-one").setGeneration(2))
            .setTerminalUnixMs(1100).build()
    }
    private fun query(receipt: MutationReceipt) = QueryMutationResponse.newBuilder().setReceipt(receipt)
        .setCommittedProfileId("core-created-owned-profile").build()
    private fun rejects(body: () -> Unit) {
        try { body(); fail("must reject ownership uncertainty") } catch (_: IllegalStateException) { }
    }
}
