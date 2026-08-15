package app.netpilot.android

import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.ExecuteRequest
import app.netpilot.contract.v1.PrepareTunnelArtifactRequest
import app.netpilot.contract.v1.RequestEnvelope
import app.netpilot.contract.v1.RuntimeConfigRequest
import app.netpilot.contract.v1.SchemaMetadata
import app.netpilot.contract.v1.TunnelArtifactClashAPI
import app.netpilot.contract.v1.TunnelArtifactTarget
import java.util.UUID

internal data class AndroidTunnelArtifactRequest(
    val profileID: String,
    val minimumStateVersion: AndroidCoreStateVersion? = null,
    val smartRouting: Boolean,
    val clashPort: Int,
    val controllerSecret: String = "",
) {
    override fun toString(): String =
        "AndroidTunnelArtifactRequest(profileID=$profileID, minimumStateVersion=$minimumStateVersion, " +
            "smartRouting=$smartRouting, clashPort=$clashPort, controllerSecret=[redacted])"
}

internal data class AndroidPreparedTunnelArtifact(
    val profileID: String,
    val sourceStateVersion: AndroidCoreStateVersion,
    val config: String,
    val configHash: String,
    val validUntilUnixSeconds: Long = 0,
	val effectiveSmartRouting: Boolean? = null,
	val routingPolicySHA256: String? = null,
) {
    init {
        require(validUntilUnixSeconds >= 0) {
            "prepared artifact decision-cache deadline must be non-negative"
        }
    }

    override fun toString(): String =
        "AndroidPreparedTunnelArtifact(profileID=$profileID, sourceStateVersion=$sourceStateVersion, " +
            "config=[redacted], configHash=$configHash, " +
            "validUntilUnixSeconds=$validUntilUnixSeconds)"
}

internal open class AndroidTunnelArtifactRejectedException(message: String) :
    IllegalStateException(message)

internal class AndroidTunnelArtifactLineageMismatchException(
    message: String,
    val minimumStateVersion: AndroidCoreStateVersion? = null,
) :
    AndroidTunnelArtifactRejectedException(message)

internal class AndroidTunnelArtifactProofException(
    message: String,
    val minimumStateVersion: AndroidCoreStateVersion? = null,
) :
    AndroidTunnelArtifactRejectedException(message)

internal class AndroidTunnelArtifactRetryableException(message: String, cause: Throwable? = null) :
    IllegalStateException(message, cause)

/** Typed OP110 + OP109 client shared by initial start, durable recovery, and runtime reload. */
internal class AndroidTunnelArtifactPreparer(
    private val core: AndroidControlV1CoreRuntimeOperations,
    private val expiryCore: AndroidDecisionCacheExpiryCorePort =
        AndroidControlV1DecisionCacheExpiryCorePort(core),
    private val nowMs: () -> Long = System::currentTimeMillis,
    private val requestID: () -> String = {
        "tunnel-artifact-${UUID.randomUUID().toString().replace("-", "")}".take(64)
    },
	private val routingPolicyAuthorityAdopted: () -> Boolean = { false },
) {
    fun currentStateVersion(profileID: String): AndroidCoreStateVersion {
        val response = execute(
            ExecuteRequest.newBuilder()
                .setGetRuntimeConfig(RuntimeConfigRequest.newBuilder().setProfileId(profileID))
                .build(),
        ).getRuntimeConfig
        if (!response.hasStateVersion()) {
            throw AndroidTunnelArtifactProofException("Core runtime snapshot omitted StateVersion")
        }
        return try {
            AndroidCoreStateVersion.fromProto(
                response.stateVersion,
                "get_runtime_config.state_version",
            )
        } catch (error: AndroidControlV1ProviderDataException) {
            throw AndroidTunnelArtifactProofException(error.message ?: "Core StateVersion is invalid")
        }
    }

    fun prepare(request: AndroidTunnelArtifactRequest): AndroidPreparedTunnelArtifact {
        require(request.profileID.isNotBlank()) { "artifact profile ID is required" }
        require(request.clashPort in 0..65535) { "artifact Clash API port is invalid" }
        if (request.clashPort > 0) {
            require(CONTROLLER_SECRET_PATTERN.matches(request.controllerSecret)) {
                "artifact Clash API controller secret is invalid"
            }
        } else {
            require(request.controllerSecret.isEmpty()) {
                "disabled artifact Clash API cannot carry a controller secret"
            }
        }
        val minimum = request.minimumStateVersion ?: try {
            currentStateVersion(request.profileID)
        } catch (error: AndroidControlV1OperationException) {
            if (error.retryable) {
                throw AndroidTunnelArtifactRetryableException(error.message, error)
            }
            throw AndroidTunnelArtifactRejectedException(error.message)
        } catch (error: AndroidControlV1ProviderDataException) {
            throw AndroidTunnelArtifactRetryableException(
                error.message ?: "Core runtime StateVersion is unavailable",
                error,
            )
        }
        return prepare(
            request = request,
            minimum = minimum,
            allowExpiryReconciliation = true,
        )
    }

    private fun prepare(
        request: AndroidTunnelArtifactRequest,
        minimum: AndroidCoreStateVersion,
        allowExpiryReconciliation: Boolean,
    ): AndroidPreparedTunnelArtifact {
		val policyHash = if (routingPolicyAuthorityAdopted()) {
			val runtime = execute(
				ExecuteRequest.newBuilder()
					.setGetRuntimeConfig(RuntimeConfigRequest.newBuilder().setProfileId(request.profileID))
					.build(),
			).getRuntimeConfig
			if (!runtime.hasStateVersion()) {
				throw AndroidTunnelArtifactProofException("Core runtime snapshot omitted StateVersion", minimum)
			}
			val runtimeVersion = AndroidCoreStateVersion.fromProto(
				runtime.stateVersion,
				"get_runtime_config.state_version",
			)
			if (!runtimeVersion.covers(minimum)) {
				throw AndroidTunnelArtifactRetryableException(
					"Core runtime snapshot does not cover the requested StateVersion",
				)
			}
			val routingPolicy = runtime.takeIf { it.hasRoutingPolicy() }?.routingPolicy
			routingPolicy
				?.takeIf {
					POLICY_SHA256.matches(it.policySha256) && it.hasDynamicRulesEnabled()
				}
				?.policySha256
				?: throw AndroidTunnelArtifactProofException(
					"adopted Core runtime snapshot omitted routing-policy authority",
					minimum,
				)
		} else {
			null
		}
		val artifactBuilder = PrepareTunnelArtifactRequest.newBuilder()
            .setProfileId(request.profileID)
            .setMinimumStateVersion(minimum.toProto())
            .setTarget(TunnelArtifactTarget.TUNNEL_ARTIFACT_TARGET_MIHOMO)
            .setHostExecutionCapability(
                AndroidTunnelArtifactHostExecutionCapabilityProvider.capability,
            )
            .setClashApi(
                TunnelArtifactClashAPI.newBuilder()
                    .setEnabled(request.clashPort > 0)
                    .setExternalController(
                        if (request.clashPort > 0) "127.0.0.1:${request.clashPort}" else "",
                    )
                    .setSecret(request.controllerSecret),
            )
		if (policyHash == null) {
			artifactBuilder.setSmartRouting(request.smartRouting)
		} else {
			artifactBuilder.setExpectedPolicySha256(policyHash)
		}
		val artifactRequest = artifactBuilder.build()
        val response = try {
            execute(
                ExecuteRequest.newBuilder()
                    .setPrepareTunnelArtifact(artifactRequest)
                    .build(),
            ).prepareTunnelArtifact
        } catch (error: AndroidControlV1OperationException) {
            val lineageMismatch =
                error.code == ErrorCode.ERROR_CODE_FAILED_PRECONDITION &&
                    error.violations.any {
                        it.field == "prepare_tunnel_artifact.minimum_state_version"
                    }
            val expiryReconciliationRequired =
                error.code == ErrorCode.ERROR_CODE_FAILED_PRECONDITION &&
                    error.retryable &&
                    error.violations.any {
                        it.field == "prepare_tunnel_artifact.profile_id"
                    }
            when {
                expiryReconciliationRequired && allowExpiryReconciliation -> {
                    val evidence = try {
                        expiryCore.reconcile(request.profileID)
                    } catch (failure: Throwable) {
                        throw AndroidTunnelArtifactRetryableException(
                            "Core decision-cache expiry reconciliation is unavailable",
                            failure,
                        )
                    }
                    return prepare(
                        request = request,
                        minimum = evidence.stateVersion,
                        allowExpiryReconciliation = false,
                    )
                }
                expiryReconciliationRequired -> throw AndroidTunnelArtifactRetryableException(
                    "Core decision-cache expiry did not converge before artifact preparation",
                    error,
                )
                lineageMismatch -> throw AndroidTunnelArtifactLineageMismatchException(
                    error.message,
                    minimum,
                )
                error.retryable -> throw AndroidTunnelArtifactRetryableException(error.message, error)
                else -> throw AndroidTunnelArtifactRejectedException(error.message)
            }
        } catch (error: AndroidControlV1ProviderDataException) {
            if (
                error.field.startsWith("prepare_tunnel_artifact.") ||
                error.field == "execute.result"
            ) {
                throw AndroidTunnelArtifactProofException(
                    error.message ?: "Core artifact proof is invalid",
                    minimum,
                )
            }
            throw AndroidTunnelArtifactRetryableException(
                error.message ?: "Core artifact response is unavailable",
                error,
            )
        }
        if (
            !response.hasHostExecutionCapability() ||
            !AndroidTunnelArtifactHostExecutionCapabilityProvider.isExact(
                response.hostExecutionCapability,
            )
        ) {
            throw AndroidTunnelArtifactProofException(
                "Core artifact did not exactly echo the Android Host execution capability",
                minimum,
            )
        }
        val source = try {
            AndroidCoreStateVersion.fromProto(
                response.sourceStateVersion,
                "prepare_tunnel_artifact.source_state_version",
            )
        } catch (error: AndroidControlV1ProviderDataException) {
            throw AndroidTunnelArtifactProofException(
                error.message ?: "Core artifact source is invalid",
                minimum,
            )
        }
        if (!source.covers(minimum)) {
            throw AndroidTunnelArtifactProofException(
                "Core artifact source does not cover the requested StateVersion",
                minimum,
            )
        }
		val effectiveSmartRouting = if (policyHash == null) {
			if (response.hasRoutingPolicyEvidence()) {
				throw AndroidTunnelArtifactProofException(
					"legacy Core artifact unexpectedly returned routing-policy evidence",
					minimum,
				)
			}
			request.smartRouting
		} else {
			if (!response.hasRoutingPolicyEvidence() ||
				response.routingPolicyEvidence.policySha256 != policyHash ||
				!response.routingPolicyEvidence.hasDynamicRulesEnabled()
			) {
				throw AndroidTunnelArtifactProofException(
					"Core artifact routing-policy evidence differs from OP110",
					minimum,
				)
			}
			response.routingPolicyEvidence.dynamicRulesEnabled
		}
        return AndroidPreparedTunnelArtifact(
            profileID = response.profileId,
            sourceStateVersion = source,
            config = response.configYaml,
            configHash = response.configHash,
            validUntilUnixSeconds = response.validUntilUnixSeconds,
			effectiveSmartRouting = effectiveSmartRouting,
			routingPolicySHA256 = policyHash,
        )
    }

    private fun execute(execute: ExecuteRequest): app.netpilot.contract.v1.ExecuteResponse {
        val now = nowMs()
        val envelope = RequestEnvelope.newBuilder()
            .setProtocolVersion(AndroidControlV1Dispatcher.PROTOCOL_VERSION)
            .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
            .setRequestId(requestID())
            .setDeadlineUnixMs(now + REQUEST_DEADLINE_MS)
            .setExecute(execute)
            .build()
        return try {
            core.execute(envelope)
        } catch (error: AndroidControlV1OperationException) {
            throw error
        } catch (error: AndroidControlV1ProviderDataException) {
            throw error
        } catch (error: AndroidTunnelArtifactRejectedException) {
            throw error
        } catch (error: Throwable) {
            throw AndroidTunnelArtifactRetryableException(
                error.message ?: "Core artifact request failed",
                error,
            )
        }
    }

    private companion object {
        const val REQUEST_DEADLINE_MS = 30_000L
        val CONTROLLER_SECRET_PATTERN = Regex("[0-9a-f]{64}")
		val POLICY_SHA256 = Regex("sha256:[0-9a-f]{64}")
    }
}
