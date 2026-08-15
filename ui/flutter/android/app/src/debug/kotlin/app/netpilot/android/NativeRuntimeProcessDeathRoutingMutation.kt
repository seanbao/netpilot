package app.netpilot.android

import android.content.Context
import app.netpilot.contract.v1.ExecuteRequest
import app.netpilot.contract.v1.MutationRef
import app.netpilot.contract.v1.MutationState
import app.netpilot.contract.v1.Operation
import app.netpilot.contract.v1.RequestEnvelope
import app.netpilot.contract.v1.RuntimeConfigRequest
import app.netpilot.contract.v1.RuntimePolicyCommand
import app.netpilot.contract.v1.SchemaMetadata
import app.netpilot.contract.v1.UpsertCustomRoutingPolicyCommand
import app.netpilot.contract.v1.UpsertRuntimePolicyRequest
import io.nekohasekai.netpilot.Netpilot
import java.util.UUID
import java.util.concurrent.atomic.AtomicReference

/** Creates one real structural Core mutation and returns its unified Host reload command. */
internal object NativeRuntimeProcessDeathRoutingMutation {
    fun stageStructuralReload(
        context: Context,
        profileID: String,
    ): AndroidHostCommandRef {
        val applicationContext = context.applicationContext
        val composition = AndroidNetpilotPlatformStateProcessRuntime.acquire(applicationContext)
        val artifactReload = AndroidCoreRuntimeCommitStager(
            repository = composition.repository,
            outboxScheduler = composition.outboxScheduler,
        )
        val router = AndroidAdaptiveRoutingEffectRouter(
            repository = composition.repository,
            coreArtifactSnapshot = checkNotNull(composition.coreExecutableArtifactSnapshot),
            artifactReload = artifactReload,
            routePlanRefresh = AndroidProductionRoutePlanSnapshotRefreshPort,
        )
        val routed = AtomicReference<AndroidRuntimeMutationEffectResult?>(null)
        val core = AndroidCoreControlV1RuntimeOperations(
            ensureCoreInitialized = {
                AndroidNetpilotCoreRuntime.ensureInitialized(applicationContext)
            },
            executeCoreControlV1 = Netpilot::executeCoreControlV1,
            onCommittedRuntimeMutation = { commit ->
                check(routed.compareAndSet(null, router.route(commit))) {
                    "native process-death mutation produced multiple Host consequences"
                }
            },
        )

        val snapshot = core.execute(
            envelope("native-death-policy-read").setExecute(
                ExecuteRequest.newBuilder().setGetRuntimeConfig(
                    RuntimeConfigRequest.newBuilder().setProfileId(profileID),
                ),
            ).build(),
        ).getRuntimeConfig
        check(snapshot.profileId == profileID && snapshot.hasRoutingPolicy()) {
            "native process-death mutation omitted its routing-policy snapshot"
        }
        val policy = snapshot.routingPolicy
        check(
            policy.profileId == profileID &&
                policy.hasRuntimePolicy() &&
                policy.hasDynamicRulesEnabled() &&
                policy.policySha256.matches(SHA256) &&
                policy.resolvedProfileContentSha256.matches(SHA256),
        ) {
            "native process-death routing-policy snapshot is not canonical"
        }
        val runtime = policy.runtimePolicy
        check(runtime.profileId == profileID && runtime.hasEnabled()) {
            "native process-death runtime policy is incomplete"
        }
        val command = RuntimePolicyCommand.newBuilder()
            .setEnabled(runtime.enabled)
            .addAllCandidatePaths(runtime.candidatePathsList)
            .setStrategy(runtime.strategy)
            .setLogLevel(runtime.logLevel)
            .setCacheTtlSeconds(runtime.cacheTtlSeconds)
            .setSuspectThreshold(runtime.suspectThreshold)
            .setProbeTimeoutMs(runtime.probeTimeoutMs)
            .setProbeExpected(runtime.probeExpected)
            .setBandwidthBytes(runtime.bandwidthBytes)
            .build()
        val custom = UpsertCustomRoutingPolicyCommand.newBuilder()
            .setRuntimePolicy(command)
            .setDynamicRulesEnabled(!policy.dynamicRulesEnabled)
            .setExpectedProfileContentSha256(policy.resolvedProfileContentSha256)
            .setExpectedCurrentPolicySha256(policy.policySha256)
            .build()
        val execute = ExecuteRequest.newBuilder()
            .setUpsertRuntimePolicy(
                UpsertRuntimePolicyRequest.newBuilder()
                    .setProfileId(profileID)
                    .setCustom(custom),
            )
            .build()
        val request = mutationEnvelope(execute)
        val response = core.execute(request)
        check(response.hasUpsertRuntimePolicy()) {
            "native process-death Core mutation returned the wrong response"
        }
        val mutation = response.upsertRuntimePolicy
        check(
            mutation.profileId == profileID &&
                mutation.hasMutation() &&
                mutation.mutation.ref == request.mutationRef &&
                mutation.mutation.state == MutationState.MUTATION_STATE_COMMITTED &&
                mutation.mutation.hasStateVersion() &&
                mutation.mutation.terminalUnixMs > 0L,
        ) {
            "native process-death Core mutation omitted its committed receipt"
        }
        val consequence = routed.get()
            as? AndroidRuntimeMutationEffectResult.ArtifactConsequence
            ?: error("structural routing mutation did not select the artifact consequence")
        val durable = consequence.result as? AndroidCoreRuntimeCommitStageResult.Durable
            ?: error("structural routing mutation did not reserve a durable Host command")
        check(
            !durable.replayed &&
                durable.commandRef.operation ==
                AndroidHostCommandOperation.ReconcileCoreRuntimeMutation,
        ) {
            "structural routing mutation returned an invalid Host reload identity"
        }
        return durable.commandRef
    }

    private fun mutationEnvelope(execute: ExecuteRequest): RequestEnvelope {
        val created = System.currentTimeMillis().coerceAtLeast(1L)
        val expires = Math.addExact(created, RECOVERY_HORIZON_MS)
        val nonce = UUID.randomUUID().toString().replace("-", "").lowercase()
        val canonical = AndroidControlV1MutationCanonicalizer.canonicalize(execute)
        val ref = MutationRef.newBuilder()
            .setLogicalId("m1:$created:$expires:$nonce")
            .setOperation(Operation.OPERATION_UPSERT_RUNTIME_POLICY)
            .setPayloadFingerprint(canonical.fingerprint)
            .setCreatedUnixMs(created)
            .setExpiresUnixMs(expires)
            .build()
        return envelope("native-death-policy-mutation")
            .setMutationRef(ref)
            .setExecute(execute)
            .build()
    }

    private fun envelope(label: String): RequestEnvelope.Builder = RequestEnvelope.newBuilder()
        .setProtocolVersion(AndroidControlV1Dispatcher.PROTOCOL_VERSION)
        .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
        .setRequestId("$label-${UUID.randomUUID()}".take(64))
        .setDeadlineUnixMs(System.currentTimeMillis() + REQUEST_TIMEOUT_MS)

    private const val REQUEST_TIMEOUT_MS = 5_000L
    private const val RECOVERY_HORIZON_MS = 24L * 60L * 60L * 1_000L
    private val SHA256 = Regex("sha256:[0-9a-f]{64}")
}
