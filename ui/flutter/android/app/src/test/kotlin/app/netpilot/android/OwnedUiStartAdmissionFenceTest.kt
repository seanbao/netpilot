package app.netpilot.android

import app.netpilot.contract.v1.*
import org.junit.Assert.*
import org.junit.Test

/** Host-only pure DTO cases. They do not establish an Android/UI execution. */
class OwnedUiStartAdmissionFenceTest {
    private val profile = "owned-ui-fixture"
    private val created = 1_700_000_000_000L
    private val old = cursor("a", 4, 2, created - 100)
    private val next = cursor("b", 5, 1, created + 1)

    private fun version(generation: Long, lineage: String = "h1:${"1".repeat(32)}") =
        HostStateVersion.newBuilder().setLineage(lineage).setGeneration(generation).build()

    private fun cursor(char: String, generation: Long, revision: Long, updated: Long) =
        TunnelSessionCursor.newBuilder().setRef(TunnelSessionRef.newBuilder()
            .setOpaqueId(char.repeat(64)).setGeneration(generation))
            .setRevision(revision).setUpdatedUnixMs(updated).build()

    private fun stopped() = TunnelStatusResponse.newBuilder()
        .setLifecycle(TunnelLifecycleSnapshot.newBuilder()
            .setState(TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED)
            .setProfileId("original-user-profile")
            .setSession(TunnelSessionExpectation.newBuilder().setSession(old)).setHostStateVersion(version(10)))
        .setRuntime(TunnelRuntimeSnapshot.newBuilder().setHostRuntimeActive(false)
            .setIngressActive(false).setControlEndpointActive(false)).build()

    private fun candidate(name: String = profile, nonce: String = "a", host: HostStateVersion = version(11),
                          expected: TunnelSessionCursor = old, policy: String? = null): ObservedUiStartAdmission {
        val execute = ExecuteRequest.newBuilder().setStartTunnel(StartTunnelRequest.newBuilder()
            .setProfileId(name).setSmartRouting(true).setExpectedHostStateVersion(host)
            .setExpectedTunnel(TunnelSessionExpectation.newBuilder().setSession(expected))
            .also { request -> policy?.let { request.setExpectedRoutingPolicySha256(it) } }).build()
        val canonical = AndroidControlV1HostCommandCanonicalizer.canonicalize(execute)
        val ref = MutationRef.newBuilder().setLogicalId("m1:$created:${created + 600_000}:${nonce.repeat(32)}")
            .setCreatedUnixMs(created).setExpiresUnixMs(created + 600_000)
            .setOperation(Operation.OPERATION_START_TUNNEL).setPayloadFingerprint(canonical.fingerprint).build()
        return ObservedUiStartAdmission(ref, canonical.canonicalJSON, host, true, policy)
    }

    private fun receipt(ref: MutationRef, cursor: TunnelSessionCursor = next,
                        state: MutationState = MutationState.MUTATION_STATE_COMMITTED) =
        HostCommandReceipt.newBuilder().setRef(ref).setState(state)
            .setPhase(if (state == MutationState.MUTATION_STATE_COMMITTED)
                HostCommandPhase.HOST_COMMAND_PHASE_SETTLED else HostCommandPhase.HOST_COMMAND_PHASE_WAITING_EXTERNAL)
            .setTunnelSession(cursor).setHostStateVersion(version(12))
            .setUpdatedUnixMs(created + 100)
            .also { if (state == MutationState.MUTATION_STATE_COMMITTED) it.terminalUnixMs = created + 100 }
            .build()

    private fun active(cursor: TunnelSessionCursor = next, artifact: String = "c".repeat(64),
                       owner: String = "rm1:${"a".repeat(32)}:5", host: HostStateVersion = version(13)) =
        TunnelStatusResponse.newBuilder().setLifecycle(TunnelLifecycleSnapshot.newBuilder()
            .setState(TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING).setProfileId(profile)
            .setSession(TunnelSessionExpectation.newBuilder().setSession(cursor)).setHostStateVersion(host)
            .setArtifactApply(TunnelArtifactApplySnapshot.newBuilder()
                .setState(TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_APPLIED)
                .setAppliedArtifact(TunnelArtifactIdentity.newBuilder().setConfigSha256(artifact))))
            .setRuntime(TunnelRuntimeSnapshot.newBuilder().setHostRuntimeActive(true).setIngressActive(true)
                .setControlEndpointActive(true).setNativeOwnerConfirmed(true)
                .setMonitor(RuntimeMonitorStatus.newBuilder().setRouteAuthoritySource(RouteAuthoritySource.newBuilder()
                    .setProfileId(profile).setOwnerEpoch(owner).setArtifactSha256("sha256:$artifact")))).build()

    private fun admitted(): Pair<OwnedUiStartAdmissionFence, ObservedUiStartAdmission> {
        val fence = OwnedUiStartAdmissionFence(profile, stopped(), setOf("previous-command"))
        val actual = candidate()
        assertEquals(actual.reference, fence.observe(listOf(actual), version(12)))
        return fence to actual
    }

    @Test fun noNewAdmissionMeansWaitAndNoReferenceIsManufactured() {
        val fence = OwnedUiStartAdmissionFence(profile, stopped(), emptySet())
        assertNull(fence.observe(emptyList(), version(10)))
    }

    @Test fun actualPayloadAndStoppedBaselineAllowOnlyTheUniqueRealReference() {
        val (fence, actual) = admitted()
        assertTrue(fence.requireReceipt(receipt(actual.reference), active(), true))
        fence.requireOwned(active(host = version(20)))
    }

    @Test fun actualUiPolicyFenceRoundTripsWithoutChangingTheOriginalProfileOrStoppedCursor() {
        // The current UI includes this optional field for an authoritative policy.
        // The real-device failure had the correct new profile and old tombstone;
        // dropping only this field caused the canonical-payload comparison to fail.
        val actual = candidate(policy = "sha256:${"e".repeat(64)}")
        val fence = OwnedUiStartAdmissionFence(profile, stopped(), emptySet())
        assertEquals(actual.reference, fence.observe(listOf(actual), version(12)))
        assertTrue(fence.requireReceipt(receipt(actual.reference), active(), true))
    }

    @Test fun policyPresenceValueAndCanonicalBytesRemainExact() {
        val actual = candidate(policy = "sha256:${"e".repeat(64)}")
        for (changed in listOf(
                actual.copy(expectedRoutingPolicySha256 = null),
                actual.copy(expectedRoutingPolicySha256 = "sha256:${"f".repeat(64)}"),
                candidate().copy(expectedRoutingPolicySha256 = actual.expectedRoutingPolicySha256),
                actual.copy(canonicalPayload = actual.canonicalPayload.dropLast(1) + ",\"unknown\":true}"))) {
            val fence = OwnedUiStartAdmissionFence(profile, stopped(), emptySet())
            assertThrows(RuntimeException::class.java) { fence.observe(listOf(changed), version(12)) }
        }
    }

    @Test fun malformedActualPolicyStillFailsTypedAdmissionValidation() {
        val actual = candidate(policy = "sha256:invalid")
        val fence = OwnedUiStartAdmissionFence(profile, stopped(), emptySet())
        assertThrows(AndroidHostCommandValidationException::class.java) {
            fence.observe(listOf(actual), version(12))
        }
    }

    @Test fun multipleNewStartsCannotSelectTheOneThatEventuallyLooksCurrent() {
        val fence = OwnedUiStartAdmissionFence(profile, stopped(), emptySet())
        assertThrows(IllegalStateException::class.java) {
            fence.observe(listOf(candidate(), candidate(nonce = "b")), version(12))
        }
    }

    @Test fun changedProfileCursorFingerprintAndTypedPayloadAreRejected() {
        for (record in listOf(candidate(name = "foreign-profile"), candidate(expected = next),
                candidate().copy(smartRouting = false), candidate().let {
                    it.copy(reference = it.reference.toBuilder().setPayloadFingerprint("sha256:${"0".repeat(64)}").build()) })) {
            val fence = OwnedUiStartAdmissionFence(profile, stopped(), emptySet())
            assertThrows(RuntimeException::class.java) { fence.observe(listOf(record), version(12)) }
        }
    }

    @Test fun admissionHostWitnessMustNotRegressOrChangeLineage() {
        val fence = OwnedUiStartAdmissionFence(profile, stopped(), emptySet())
        assertThrows(IllegalStateException::class.java) { fence.observe(listOf(candidate(host = version(9))), version(12)) }
        assertThrows(IllegalStateException::class.java) {
            fence.observe(listOf(candidate()), version(12, "h1:${"2".repeat(32)}"))
        }
    }

    @Test fun baselineReceiptNeverAuthorizesConsentAndAllocatedPendingCursorDoes() {
        val (fence, actual) = admitted()
        assertFalse(fence.requireReceipt(receipt(actual.reference, old, MutationState.MUTATION_STATE_RESERVED),
            stopped().toBuilder().setLifecycle(stopped().lifecycle.toBuilder().setHostStateVersion(version(12))).build(), false))
        val waiting = active().toBuilder().setLifecycle(active().lifecycle.toBuilder()
            .setState(TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_AWAITING_AUTHORIZATION)).build()
        assertTrue(fence.requireReceipt(receipt(actual.reference, next, MutationState.MUTATION_STATE_RUNNING), waiting, false))
        assertThrows(IllegalStateException::class.java) { fence.requireOwned(waiting) }
    }

    @Test fun aDifferentQueryReferenceCannotBeUsedEvenForTheSameProfile() {
        val (fence, _) = admitted()
        assertThrows(IllegalStateException::class.java) {
            fence.requireReceipt(receipt(candidate(nonce = "b").reference), active(), true)
        }
    }

    @Test fun sameProfileDifferentRefRevisionOrUpdateTimeCannotBecomeAnOwner() {
        for (foreign in listOf(cursor("d", 6, 1, created + 2),
                next.toBuilder().setRevision(2).build(), next.toBuilder().setUpdatedUnixMs(created + 2).build())) {
            val (fence, actual) = admitted()
            assertThrows(IllegalStateException::class.java) {
                fence.requireReceipt(receipt(actual.reference), active(cursor = foreign), true)
            }
        }
    }

    @Test fun unknownExpiredAndRejectedOutcomesDoNotAuthorizeStopOrDelete() {
        for (state in listOf(MutationState.MUTATION_STATE_UNKNOWN, MutationState.MUTATION_STATE_EXPIRED,
                MutationState.MUTATION_STATE_OUTCOME_EVICTED, MutationState.MUTATION_STATE_REJECTED_TERMINAL)) {
            val (fence, actual) = admitted()
            assertThrows(IllegalStateException::class.java) { fence.requireReceipt(receipt(actual.reference, state = state), active(), true) }
        }
    }

    @Test fun ownedActiveArtifactOwnerAndHostLineageStayExact() {
        val (fence, actual) = admitted(); val terminal = receipt(actual.reference); val running = active()
        assertTrue(fence.requireReceipt(terminal, running, true))
        for (current in listOf(active(artifact = "d".repeat(64)), active(owner = "rm1:${"b".repeat(32)}:5"),
                active(host = version(14, "h1:${"2".repeat(32)}")),
                running.toBuilder().setLifecycle(running.lifecycle.toBuilder()
                    .setSession(TunnelSessionExpectation.newBuilder().setSession(next.toBuilder().setRevision(2)))).build())) {
            assertThrows(IllegalStateException::class.java) { OwnedUiStartAdmissionFence.requireOwned(terminal, running, current) }
        }
    }

    @Test fun stoppedSuccessorRequiresTheSeparateStopCommandProof() {
        val (fence, actual) = admitted(); val terminal = receipt(actual.reference); val running = active()
        fence.requireReceipt(terminal, running, true)
        assertThrows(IllegalStateException::class.java) {
            OwnedUiStartAdmissionFence.requireOwned(terminal, running,
                running.toBuilder().setLifecycle(running.lifecycle.toBuilder()
                    .setState(TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED)).build())
        }
    }

    @Test fun negativeDomainGenerationsAndCursorOverflowAreNotProtocolOwners() {
        val negativeBaseline = stopped().toBuilder().setLifecycle(stopped().lifecycle.toBuilder()
            .setHostStateVersion(version(-1))).build()
        assertThrows(IllegalStateException::class.java) {
            OwnedUiStartAdmissionFence(profile, negativeBaseline, emptySet())
        }
        val (fence, actual) = admitted()
        assertThrows(IllegalStateException::class.java) {
            fence.requireReceipt(receipt(actual.reference,
                next.toBuilder().setRef(next.ref.toBuilder().setGeneration(-1)).build()), active(), true)
        }
        val maxCursor = old.toBuilder().setRef(old.ref.toBuilder().setGeneration(Long.MAX_VALUE)).build()
        val baseline = stopped().toBuilder().setLifecycle(stopped().lifecycle.toBuilder()
            .setSession(TunnelSessionExpectation.newBuilder().setSession(maxCursor))).build()
        val overflowFence = OwnedUiStartAdmissionFence(profile, baseline, emptySet())
        val observed = candidate(expected = maxCursor)
        assertThrows(IllegalStateException::class.java) {
            overflowFence.observe(listOf(observed), version(12))
            overflowFence.requireReceipt(receipt(observed.reference,
                next.toBuilder().setRef(next.ref.toBuilder().setGeneration(Long.MIN_VALUE)).build()), active(), true)
        }
    }

    @Test fun nativeArtifactPrefixIsNotInterchangeableWithTheBareAppliedHash() {
        val (fence, actual) = admitted()
        val malformed = active().toBuilder().setRuntime(active().runtime.toBuilder()
            .setMonitor(active().runtime.monitor.toBuilder().setRouteAuthoritySource(
                active().runtime.monitor.routeAuthoritySource.toBuilder().setArtifactSha256("c".repeat(64))))).build()
        assertThrows(IllegalStateException::class.java) {
            fence.requireReceipt(receipt(actual.reference), malformed, true)
        }
    }
}
