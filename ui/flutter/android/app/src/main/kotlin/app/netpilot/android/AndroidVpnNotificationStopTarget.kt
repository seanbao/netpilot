package app.netpilot.android

import java.nio.charset.StandardCharsets
import java.security.MessageDigest

/**
 * Opaque, immutable locator for the logical tunnel generation named by one notification action.
 *
 * The locator is deliberately not a command capability. It contains no HostVersion, claim, or
 * session bytes and must always be revalidated against the current SQLite Authority before a Stop
 * may be staged. Binding the Host lineage and tunnel ref keeps the action valid across reload
 * revisions while making it impossible for a later Start or recovered lineage to inherit it.
 */
internal data class AndroidVpnNotificationStopTarget(
    val value: String,
) {
    init {
        require(PATTERN.matches(value)) { "notification Stop target is invalid" }
    }

    companion object {
        private const val DOMAIN = "netpilot-notification-stop-target-v1"
        private val PATTERN = Regex("nst1:[0-9a-f]{64}")

        fun derive(
            hostLineage: String,
            tunnelRef: AndroidTunnelSessionRef,
        ): AndroidVpnNotificationStopTarget {
            require(AndroidHostStateVersion.isCanonical(hostLineage, 1L)) {
                "notification Stop target Host lineage is invalid"
            }
            require(TUNNEL_TOKEN.matches(tunnelRef.token) && tunnelRef.token != ZERO_TOKEN) {
                "notification Stop target tunnel token is invalid"
            }
            require(tunnelRef.generation > 0) {
                "notification Stop target tunnel generation is invalid"
            }
            val canonical = buildString {
                field(DOMAIN)
                field(hostLineage)
                field(tunnelRef.token)
                field(tunnelRef.generation.toString())
            }
            val digest = MessageDigest.getInstance("SHA-256")
                .digest(canonical.toByteArray(StandardCharsets.UTF_8))
                .toLowercaseHex()
            return AndroidVpnNotificationStopTarget("nst1:$digest")
        }

        fun active(authority: AndroidPlatformStateAuthority): AndroidVpnNotificationStopTarget? {
            val session = authority.tunnelSession ?: return null
            if (
                session.phase != AndroidTunnelSessionPhase.Active ||
                authority.corruptTunnelSnapshot != null
            ) {
                return null
            }
            return derive(authority.host.version.lineage, session.ref)
        }

        private fun StringBuilder.field(value: String) {
            append(value.length).append(':').append(value)
        }

        private val TUNNEL_TOKEN = Regex("[0-9a-f]{64}")
        private const val ZERO_TOKEN =
            "0000000000000000000000000000000000000000000000000000000000000000"
    }
}
