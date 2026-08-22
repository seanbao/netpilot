package app.netpilot.android

import app.netpilot.contract.v1.*

/** Read-only proof of this exact Stop's replacement cursor, never a fresh-owner adoption. */
internal object OwnedStopAuthorityProof {
    fun confirm(
        expectedStatus: TunnelStatusResponse,
        expectedAppliedOwner: AndroidTunnelArtifactOwner,
        stopTerminal: HostCommandReceipt,
        authority: AndroidPlatformStateAuthority,
    ): TunnelSessionCursor {
        check(expectedStatus.hasLifecycle() && expectedStatus.hasRuntime() &&
            expectedStatus.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING &&
            expectedStatus.lifecycle.hasHostStateVersion() && expectedStatus.lifecycle.profileId.isNotBlank() &&
            expectedStatus.lifecycle.session.hasSession()) { "exact pre-Stop running status required" }
        val predecessor = expectedStatus.lifecycle.session.session
        check(proto(expectedAppliedOwner.sessionCursor) == predecessor) { "frozen applied owner uses another complete cursor" }
        val artifact = expectedStatus.lifecycle.artifactApply
        check(artifact.state == TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_APPLIED && artifact.hasAppliedArtifact() &&
            artifact.appliedArtifact.configSha256 == expectedAppliedOwner.artifact.sha256 &&
            artifact.appliedArtifact.sourceStateVersion.lineage == expectedAppliedOwner.artifact.sourceStateVersion.lineage &&
            artifact.appliedArtifact.sourceStateVersion.generation == expectedAppliedOwner.artifact.sourceStateVersion.generation &&
            artifact.appliedArtifact.hasSmartRouting() && artifact.appliedArtifact.smartRouting == expectedAppliedOwner.artifact.smartRouting) {
            "frozen applied artifact differs from the pre-Stop status"
        }
        check(stopTerminal.hasRef() && stopTerminal.ref.operation == Operation.OPERATION_STOP_TUNNEL &&
            stopTerminal.state == MutationState.MUTATION_STATE_COMMITTED && stopTerminal.phase == HostCommandPhase.HOST_COMMAND_PHASE_SETTLED &&
            !stopTerminal.hasTerminalError() && stopTerminal.terminalUnixMs > 0 && stopTerminal.hasTunnelSession() &&
            stopTerminal.tunnelSession == predecessor && stopTerminal.hasHostStateVersion()) { "original committed Stop target receipt required" }
        val lineage = expectedStatus.lifecycle.hostStateVersion.lineage
        check(lineage.isNotBlank() && stopTerminal.hostStateVersion.lineage == lineage && authority.host.version.lineage == lineage &&
            authority.host.version.generation >= stopTerminal.hostStateVersion.generation) { "Stop Host lineage/version changed" }
        val record = checkNotNull(authority.host.commands[stopTerminal.ref.logicalId]) { "original Stop journal row missing" }
        check(record.ref == AndroidControlV1HostCommandProtoMapper.ref(stopTerminal.ref, "owned_stop.ref") &&
            record.ref.operation == AndroidHostCommandOperation.StopTunnel && record.state == AndroidHostCommandState.Committed &&
            record.phase == AndroidHostCommandPhase.Settled && record.terminalUnixMs == stopTerminal.terminalUnixMs &&
            record.updatedUnixMs == stopTerminal.updatedUnixMs && record.error == null &&
            record.targetSession == expectedAppliedOwner.sessionCursor) { "Stop journal does not bind the original command and target" }
        val requestVersion = stopRequestVersion(record.canonicalPayload)
        check(requestVersion.lineage == lineage && java.lang.Long.compareUnsigned(requestVersion.generation,
            expectedStatus.lifecycle.hostStateVersion.generation) >= 0) { "actual Stop request has another or older Host fence" }
        val expectedRequest = ExecuteRequest.newBuilder().setStopTunnel(StopTunnelRequest.newBuilder()
            .setExpectedTunnel(predecessor).setExpectedHostStateVersion(requestVersion)
            .setReason(TunnelStopReason.TUNNEL_STOP_REASON_USER)).build()
        val canonical = AndroidControlV1HostCommandCanonicalizer.canonicalize(expectedRequest)
        check(record.canonicalPayload == canonical.canonicalJSON && record.ref.payloadFingerprint == canonical.fingerprint) {
            "actual Stop canonical bytes/fingerprint differ from the frozen target"
        }
        val session = checkNotNull(authority.tunnelSession) { "Stop has no durable stopped session" }
        check(session.phase == AndroidTunnelSessionPhase.Stopped && session.config == null && session.configHash == null &&
            session.profileID == null && session.smartRouting == null && session.configCoreStateVersion == null &&
            authority.corruptTunnelSnapshot == null && authority.permissionRequests.isEmpty()) { "Stop projection is not an exact tombstone" }
        val successor = AndroidTunnelSessionCursor(session.ref, session.revision, session.updatedAt)
        val lifecycle = authority.host.artifactLifecycle
        check(lifecycle.phase == AndroidTunnelArtifactLifecyclePhase.Stopped && lifecycle.durableCursor == successor &&
            lifecycle.cleanupOwners.isEmpty() && lifecycle.applied == null && lifecycle.desired == null && lifecycle.rollback == null &&
            authority.host.lifecycleOwnership.executionOwner == null && authority.host.lifecycleOwnership.reservedStop == null) {
            "Stop artifact or lifecycle owner remains unresolved"
        }
        val effects = checkNotNull(authority.host.effectHistories[record.ref.logicalID]) { "Stop effect history missing" }
        val native = effects.filter { it.kind == AndroidHostCommandEffectKind.StopNativeTunnel }
        // These fixtures admit one exact applied native owner and no unreviewed Reload/rollback.
        check(native.size == 1) { "Stop cleanup source is missing or ambiguous" }
        val effect = native.single()
        val proof = checkNotNull(effect.lastProof) { "original native cleanup proof missing" }
        check(effect.commandRef == record.ref && effect.state == AndroidHostCommandEffectState.Succeeded &&
            effect.ordinal > 0 && effect.effectID == AndroidPlatformHostCommandIdentityPolicy.effectID(record.ref, effect.ordinal) &&
            effect.targetSession == expectedAppliedOwner.sessionCursor && effect.cleanupTarget == expectedAppliedOwner.sessionCursor &&
            effect.appliedArtifact == expectedAppliedOwner.artifact && effect.desiredArtifact == null &&
            effect.desiredSession == successor && proof.outcome == AndroidHostCommandEffectProofOutcome.Succeeded &&
            proof.cleanupTarget == expectedAppliedOwner.sessionCursor && effect.terminalUnixMs != null) {
            "native effect does not prove this original Stop's owner and desired successor"
        }
        check(AndroidPlatformHostCommandIdentityPolicy.stoppedSuccessorCursor(record.ref,
            expectedAppliedOwner.sessionCursor, effect.createdUnixMs) == successor) {
            "stopped cursor is not the production deterministic successor of the original Stop"
        }
        return proto(successor)
    }

    private fun stopRequestVersion(raw: String): HostStateVersion {
        val versions = Regex("\\\"expected_host_state_version\\\":\\{\\\"generation\\\":([0-9]+),\\\"lineage\\\":\\\"([^\\\"\\\\]+)\\\"\\}").findAll(raw).toList()
        check(versions.size == 1) { "actual Stop omitted its canonical Host version" }
        val match = versions.single()
        return HostStateVersion.newBuilder().setLineage(match.groupValues[2])
            .setGeneration(java.lang.Long.parseUnsignedLong(match.groupValues[1])).build()
    }

    private fun proto(cursor: AndroidTunnelSessionCursor): TunnelSessionCursor = TunnelSessionCursor.newBuilder()
        .setRef(TunnelSessionRef.newBuilder().setOpaqueId(cursor.ref.token).setGeneration(cursor.ref.generation))
        .setRevision(cursor.revision).setUpdatedUnixMs(cursor.updatedUnixMs).build()
}
