package app.netpilot.android

/** Process-local Core issuance must be rebuilt before replaying persisted native inputs. */
internal fun interface AndroidPlatformNativeArtifactReissuer {
    fun reissue(materialization: AndroidPlatformTunnelSessionMaterialization)

    fun reissueWithSource(
        materialization: AndroidPlatformTunnelSessionMaterialization,
    ): AndroidAppliedArtifactSourceReceipt? {
        reissue(materialization)
        return null
    }

    fun reissueWithSource(
        materialization: AndroidPlatformTunnelSessionMaterialization,
        expectedRoutingPolicySHA256: String?,
    ): AndroidAppliedArtifactSourceReceipt? {
        if (expectedRoutingPolicySHA256 != null) {
            throw AndroidPlatformNativeArtifactReissueException(
                "native artifact reissuer cannot prove the original Start routing-policy expectation",
            )
        }
        return reissueWithSource(materialization)
    }
}

internal class AndroidPlatformNativeArtifactReissueException(
    message: String,
    cause: Throwable? = null,
) : AndroidPlatformNativeOutboxException(message, cause)

/**
 * The production port calls the real Core compiler, including its artifact-ticket registration.
 * The materialization has already verified its exact durable bytes against the content hash;
 * the Core response validator independently verifies the newly compiled bytes against its hash.
 * A newer learning generation is compatible, but another lineage or executable artifact is not.
 * Nothing here changes the persisted artifact or grants authority from its claimed hash alone.
 */
internal class AndroidPreparedNativeArtifactReissuer(
    private val coreArtifactSnapshot: AndroidCoreExecutableArtifactSnapshotPort,
) : AndroidPlatformNativeArtifactReissuer {
    override fun reissue(materialization: AndroidPlatformTunnelSessionMaterialization) {
        reissueWithSource(materialization)
    }

    override fun reissueWithSource(
        materialization: AndroidPlatformTunnelSessionMaterialization,
    ): AndroidAppliedArtifactSourceReceipt? = reissueWithSource(materialization, null)

    override fun reissueWithSource(
        materialization: AndroidPlatformTunnelSessionMaterialization,
        expectedRoutingPolicySHA256: String?,
    ): AndroidAppliedArtifactSourceReceipt? {
        val candidate = try {
            coreArtifactSnapshot.prepare(materialization, expectedRoutingPolicySHA256)
        } catch (failure: Exception) {
            throw AndroidPlatformNativeArtifactReissueException(
                "Core artifact reissue is unavailable; native dispatch was not attempted",
                failure,
            )
        }
        if (
            candidate.profileID != materialization.profileID ||
            !candidate.sourceStateVersion.covers(materialization.descriptor.sourceStateVersion) ||
            candidate.configHash != materialization.descriptor.sha256 ||
            candidate.effectiveSmartRouting != materialization.descriptor.smartRouting ||
            (expectedRoutingPolicySHA256 != null && candidate.routingPolicySHA256 != expectedRoutingPolicySHA256)
        ) {
            throw AndroidPlatformNativeArtifactReissueException(
                "current Core artifact differs from durable native inputs; recovery requires a matching artifact",
            )
        }
        return try {
            AndroidAppliedArtifactSourceReceipt.fromCompilation(candidate, materialization)
        } catch (failure: IllegalArgumentException) {
            throw AndroidPlatformNativeArtifactReissueException(
                "Core artifact reissue source differs from the exact native inputs",
                failure,
            )
        }
    }
}
