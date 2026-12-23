package app.netpilot.android

import app.netpilot.contract.v1.AdoptLegacyRoutingPolicyAuthorityRequest
import app.netpilot.contract.v1.ExecuteRequest
import app.netpilot.contract.v1.HostStateVersion
import app.netpilot.contract.v1.ListProfilesRequest
import app.netpilot.contract.v1.MutationRef
import app.netpilot.contract.v1.Operation
import app.netpilot.contract.v1.RequestEnvelope
import app.netpilot.contract.v1.SchemaMetadata
import java.security.SecureRandom

/**
 * Cold-bootstrap owner for the one-way Host smart-routing -> Core policy handoff.
 * Flutter never observes an intermediate state and never constructs OP132.
 */
internal class AndroidRoutingPolicyAuthorityMigrationCoordinator(
    private val handoffStore: AndroidRoutingPolicyAuthorityHandoffStore,
    private val core: AndroidControlV1CoreRuntimeOperations,
    private val clock: () -> Long = System::currentTimeMillis,
    private val nonce: () -> String = ::newRoutingPolicyMigrationNonce,
) {
    fun converge(): AndroidRoutingPolicyAuthorityHandoff {
        repeat(MAX_TRANSITIONS) {
            val current = handoffStore.loadRoutingPolicyHandoff()
            when (current.state) {
                AndroidRoutingPolicyHandoffState.Complete -> return current
                AndroidRoutingPolicyHandoffState.CoreCommittedHostPending -> {
                    val completed = handoffStore.completeRoutingPolicyHandoff(current)
                    if (completed.state == AndroidRoutingPolicyHandoffState.Complete) return completed
                }
                AndroidRoutingPolicyHandoffState.Legacy -> convergeLegacy(current)
            }
        }
        throw AndroidControlV1OperationException(
            code = app.netpilot.contract.v1.ErrorCode.ERROR_CODE_UNAVAILABLE,
            origin = app.netpilot.contract.v1.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
            message = "routing-policy authority migration did not converge",
            retryable = true,
        )
    }

    private fun convergeLegacy(
        current: AndroidRoutingPolicyAuthorityHandoff,
    ) {
        // Opening the database and loading native code can exceed the
        // catalog request's deadline on first install. Do that work before
        // stamping either envelope. A reserved mutation keeps its original
        // logical ID, creation time and recovery horizon.
        core.prepareCore()
        val reserved = if (current.reserved) {
            current
        } else {
            val catalogVersion = listExactCatalogVersion()
            val now = checkedNow()
            val expires = Math.addExact(now, RECOVERY_HORIZON_MS)
            val logicalID = "m1:$now:$expires:${nonce()}"
            handoffStore.reserveRoutingPolicyAdoption(current, logicalID, catalogVersion)
        }
        if (reserved.state != AndroidRoutingPolicyHandoffState.Legacy || !reserved.reserved) return
        val logicalID = requireNotNull(reserved.coreMutationLogicalID)
        val expectedCore = requireNotNull(reserved.coreStateVersion)
        val timing = parseLogicalID(logicalID)
        if (checkedNow() >= timing.expiresUnixMs) {
            throw AndroidControlV1OperationException(
                code = app.netpilot.contract.v1.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
                origin = app.netpilot.contract.v1.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
                message = "routing-policy authority migration recovery handle expired",
                retryable = false,
            )
        }
        val command = AdoptLegacyRoutingPolicyAuthorityRequest.newBuilder()
            .setExpectedCatalogStateVersion(expectedCore.toProto())
            .setLegacySmartRouting(reserved.legacySmartRouting)
            .setLegacyPreferencesGeneration(reserved.legacyPreferencesGeneration)
            .setLegacyHostStateVersion(
                HostStateVersion.newBuilder()
                    .setLineage(reserved.legacyHostStateVersion.lineage)
                    .setGeneration(reserved.legacyHostStateVersion.generation),
            )
            .build()
        val execute = ExecuteRequest.newBuilder()
            .setAdoptLegacyRoutingPolicyAuthority(command)
            .build()
        val canonical = AndroidControlV1MutationCanonicalizer.canonicalize(execute)
        val ref = MutationRef.newBuilder()
            .setLogicalId(logicalID)
            .setOperation(Operation.OPERATION_ADOPT_LEGACY_ROUTING_POLICY_AUTHORITY)
            .setPayloadFingerprint(canonical.fingerprint)
            .setCreatedUnixMs(timing.createdUnixMs)
            .setExpiresUnixMs(timing.expiresUnixMs)
            .build()
        val response = core.execute(envelope("routing-policy-adopt", execute, ref))
            .adoptLegacyRoutingPolicyAuthority
        if (!response.hasMutation() || !response.mutation.hasStateVersion()) {
            throw AndroidControlV1ProviderDataException(
                "adopt_legacy_routing_policy_authority",
                "Core adoption response omitted its committed witness",
            )
        }
        val committed = AndroidCoreStateVersion.fromProto(
            response.mutation.stateVersion,
            "adopt_legacy_routing_policy_authority.mutation.state_version",
        )
        handoffStore.recordRoutingPolicyCoreCommit(
            reserved,
            committed,
            response.adoptionWitnessSha256,
        )
    }

    private fun listExactCatalogVersion(): AndroidCoreStateVersion {
        val execute = ExecuteRequest.newBuilder()
            .setListProfiles(ListProfilesRequest.newBuilder().setPageSize(MAX_PROFILES))
            .build()
        val response = core.execute(envelope("routing-policy-catalog", execute)).listProfiles
        if (response.nextPageToken.isNotEmpty() || !response.hasStateVersion()) {
            throw AndroidControlV1ProviderDataException(
                "list_profiles",
                "Core profile catalog was not captured as one exact bounded snapshot",
            )
        }
        return AndroidCoreStateVersion.fromProto(
            response.stateVersion,
            "list_profiles.state_version",
        )
    }

    private fun envelope(
        label: String,
        execute: ExecuteRequest,
        mutationRef: MutationRef? = null,
    ): RequestEnvelope {
        val now = checkedNow()
        return RequestEnvelope.newBuilder()
            .setProtocolVersion(PROTOCOL_VERSION)
            .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
            .setRequestId("$label-$now")
            .setDeadlineUnixMs(Math.addExact(now, REQUEST_TIMEOUT_MS))
            .setExecute(execute)
            .also { builder -> mutationRef?.let(builder::setMutationRef) }
            .build()
    }

    private fun checkedNow(): Long = clock().also { now ->
        require(now > 0) { "routing-policy migration clock must be positive" }
    }

    private fun parseLogicalID(value: String): MutationTiming {
        val match = LOGICAL_ID.matchEntire(value)
            ?: throw AndroidPlatformStateStoreCorruptException(
                "routing-policy handoff logical ID is malformed",
            )
        val created = match.groupValues[1].toLongOrNull()
        val expires = match.groupValues[2].toLongOrNull()
        if (created == null || expires == null || expires <= created ||
            expires - created > RECOVERY_HORIZON_MS
        ) {
            throw AndroidPlatformStateStoreCorruptException(
                "routing-policy handoff logical ID timestamps are invalid",
            )
        }
        return MutationTiming(created, expires)
    }

    private data class MutationTiming(
        val createdUnixMs: Long,
        val expiresUnixMs: Long,
    )

    companion object {
        private const val PROTOCOL_VERSION = 1
        private const val MAX_PROFILES = 256
        private const val MAX_TRANSITIONS = 6
        private const val REQUEST_TIMEOUT_MS = 5_000L
        private const val RECOVERY_HORIZON_MS = 30L * 24 * 60 * 60 * 1_000
        private val LOGICAL_ID = Regex("m1:([1-9][0-9]*):([1-9][0-9]*):([0-9a-f]{32})")
    }
}

private val routingPolicyMigrationRandom = SecureRandom()

private fun newRoutingPolicyMigrationNonce(): String = ByteArray(16)
    .also(routingPolicyMigrationRandom::nextBytes)
    .toLowercaseHex()
