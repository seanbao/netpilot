package app.netpilot.android

import app.netpilot.contract.v1.ExecuteRequest
import app.netpilot.contract.v1.StopTunnelRequest
import app.netpilot.contract.v1.TunnelStatusResponse
import app.netpilot.contract.v1.TunnelStopReason

/** Test-only cleanup request. The caller supplies one already-audited immutable owner snapshot. */
internal fun ownedTunnelStopRequest(
    expectedProfileID: String,
    expectedStatus: TunnelStatusResponse,
): ExecuteRequest {
    require(expectedProfileID.isNotBlank() && expectedProfileID == expectedProfileID.trim())
    check(expectedStatus.hasLifecycle() && expectedStatus.lifecycle.profileId == expectedProfileID) {
        "owned Stop status belongs to another profile"
    }
    check(expectedStatus.lifecycle.hasHostStateVersion() && expectedStatus.lifecycle.session.hasSession()) {
        "owned Stop omitted its exact Host/session fence"
    }
    return ExecuteRequest.newBuilder().setStopTunnel(
        StopTunnelRequest.newBuilder()
            .setExpectedTunnel(expectedStatus.lifecycle.session.session)
            .setReason(TunnelStopReason.TUNNEL_STOP_REASON_USER)
            .setExpectedHostStateVersion(expectedStatus.lifecycle.hostStateVersion),
    ).build()
}
