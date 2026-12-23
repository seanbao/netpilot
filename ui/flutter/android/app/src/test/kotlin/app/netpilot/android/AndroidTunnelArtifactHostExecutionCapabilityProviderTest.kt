package app.netpilot.android

import app.netpilot.contract.v1.Platform
import app.netpilot.contract.v1.TunnelArtifactDNSCaptureMode
import app.netpilot.contract.v1.TunnelArtifactHostExecutionCapability
import app.netpilot.contract.v1.TunnelArtifactIngressMode
import app.netpilot.contract.v1.TunnelArtifactOwnerRuleResolution
import app.netpilot.contract.v1.TunnelArtifactRuleSetPolicy
import app.netpilot.contract.v1.TunnelArtifactTunExecutionCapability
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidTunnelArtifactHostExecutionCapabilityProviderTest {
    @Test
    fun `Android execution capability suppresses redirect and captures both address families`() {
        val expected = TunnelArtifactHostExecutionCapability.newBuilder()
            .setCapabilityId("netpilot.android.mihomo.no-redir")
            .setRevision(9)
            .setPlatform(Platform.PLATFORM_ANDROID)
            .setIngressMode(TunnelArtifactIngressMode.TUNNEL_ARTIFACT_INGRESS_MODE_TUN)
            .setTun(
                TunnelArtifactTunExecutionCapability.newBuilder()
                    .addAddresses("172.19.0.1/30")
                    .addAddresses("fdfe:dcba:9876::1/126")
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

        val actual = AndroidTunnelArtifactHostExecutionCapabilityProvider.capability
        assertEquals(expected, actual)
        assertTrue(actual.hasTun())
        assertTrue(actual.tun.hasAutoRoute())
        assertTrue(actual.tun.hasStrictRoute())
        assertTrue(actual.hasRouteAutoDetectInterface())
        assertTrue(AndroidTunnelArtifactHostExecutionCapabilityProvider.isExact(actual))
    }

    @Test
    fun `Android and native TUN materialization agree on both captured address families`() {
        val parameters = AndroidMihomoTunSpec.parameters()
        val plan = AndroidMihomoTunSpec.plan(
            sdkInt = 34,
            ownPackageName = "app.netpilot",
        )

        assertEquals("172.19.0.1/30,fdfe:dcba:9876::1/126", parameters.gateway)
        assertEquals("0.0.0.0", parameters.dnsHijack)
        assertEquals(
            listOf(
                AndroidTunRoutePrefixSpec("172.19.0.1", 30),
                AndroidTunRoutePrefixSpec("fdfe:dcba:9876::1", 126),
            ),
            plan.addresses,
        )
        assertEquals(listOf("172.19.0.2"), plan.dnsServers)
        assertEquals(
            listOf(AndroidTunRoutePrefixSpec("0.0.0.0", 0), AndroidTunRoutePrefixSpec("::", 0)),
            plan.routes,
        )
    }

    @Test
    fun `a saved two-resolver plan must be reissued even if its revision is relabeled`() {
        val current = AndroidTunnelArtifactHostExecutionCapabilityProvider.capability
        val legacy = current.toBuilder()
            .setRevision(8)
            .setTun(current.tun.toBuilder().addDnsAddresses("fdfe:dcba:9876::2"))
            .build()
        assertFalse(AndroidTunnelArtifactHostExecutionCapabilityProvider.isExact(legacy))
        assertFalse(
            AndroidTunnelArtifactHostExecutionCapabilityProvider.isExact(
                legacy.toBuilder().setRevision(current.revision).build(),
            ),
        )
    }

    @Test
    fun `previous dual-stack revision cannot authorize the current artifact`() {
        val current = AndroidTunnelArtifactHostExecutionCapabilityProvider.capability
        val previous = current.toBuilder().setCapabilityId("netpilot.android.mihomo").setRevision(7).build()
        assertFalse(AndroidTunnelArtifactHostExecutionCapabilityProvider.isExact(previous))
    }

    @Test
    fun `previous IPv4-only capability cannot authorize a dual-stack artifact`() {
        val current = AndroidTunnelArtifactHostExecutionCapabilityProvider.capability
        val previous = current.toBuilder().setRevision(5).setTun(
            current.tun.toBuilder()
                .clearAddresses().addAddresses("172.19.0.1/30")
                .clearDnsAddresses().addDnsAddresses("172.19.0.2"),
        ).build()
        assertFalse(AndroidTunnelArtifactHostExecutionCapabilityProvider.isExact(previous))
        assertFalse(AndroidTunnelArtifactHostExecutionCapabilityProvider.isExact(
            previous.toBuilder().setRevision(current.revision).build(),
        ))
    }
}
