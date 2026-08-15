package app.netpilot.android

import app.netpilot.contract.v1.Platform
import app.netpilot.contract.v1.TunnelArtifactDNSCaptureMode
import app.netpilot.contract.v1.TunnelArtifactHostExecutionCapability
import app.netpilot.contract.v1.TunnelArtifactIngressMode
import app.netpilot.contract.v1.TunnelArtifactOwnerRuleResolution
import app.netpilot.contract.v1.TunnelArtifactRuleSetPolicy
import app.netpilot.contract.v1.TunnelArtifactTunExecutionCapability

/**
 * The one execution capability Android can truthfully materialize for OP109.
 *
 * Keep this value at the Android Host boundary. Core receives every byte-shaping
 * choice explicitly and must never reconstruct this profile from [Platform].
 */
internal object AndroidTunnelArtifactHostExecutionCapabilityProvider {
    const val CAPABILITY_ID = "netpilot.android.mihomo"
    const val REVISION = 5

    val capability: TunnelArtifactHostExecutionCapability =
        TunnelArtifactHostExecutionCapability.newBuilder()
            .setCapabilityId(CAPABILITY_ID)
            .setRevision(REVISION)
            .setPlatform(Platform.PLATFORM_ANDROID)
            .setIngressMode(TunnelArtifactIngressMode.TUNNEL_ARTIFACT_INGRESS_MODE_TUN)
            .setTun(
                TunnelArtifactTunExecutionCapability.newBuilder()
                    .addAddresses("172.19.0.1/30")
                    .setMtu(9_000)
                    .setStack("system")
                    .setDnsCaptureMode(
                        TunnelArtifactDNSCaptureMode.TUNNEL_ARTIFACT_DNS_CAPTURE_MODE_HIJACK,
                    )
                    .addDnsAddresses("172.19.0.2")
                    .setAutoRoute(true)
                    .setStrictRoute(true),
            )
            .setRouteAutoDetectInterface(true)
            .setRuleSetPolicy(
                TunnelArtifactRuleSetPolicy.TUNNEL_ARTIFACT_RULE_SET_POLICY_ENGINE_MANAGED_REMOTE,
            )
            .setOwnerRuleResolution(
                TunnelArtifactOwnerRuleResolution
                    .TUNNEL_ARTIFACT_OWNER_RULE_RESOLUTION_UNAVAILABLE,
            )
            .build()

    fun isExact(value: TunnelArtifactHostExecutionCapability): Boolean = value == capability
}
