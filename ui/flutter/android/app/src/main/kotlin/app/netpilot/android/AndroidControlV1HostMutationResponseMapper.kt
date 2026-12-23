package app.netpilot.android

import app.netpilot.contract.v1.ApplyTunnelPreferencesResponse
import app.netpilot.contract.v1.ExecuteRequest
import app.netpilot.contract.v1.ExecuteResponse
import app.netpilot.contract.v1.HostCommandReceipt
import app.netpilot.contract.v1.RecoverTunnelSessionResponse
import app.netpilot.contract.v1.StartTunnelResponse
import app.netpilot.contract.v1.StopTunnelResponse
import app.netpilot.contract.v1.TunnelSessionRecoveryEvidence
import app.netpilot.contract.v1.UiPreferences
import app.netpilot.contract.v1.UpdateUiPreferencesResponse

/** Stable typed response projection from one authoritative durable + volatile status input. */
internal object AndroidControlV1HostMutationResponseMapper {
    fun response(
        execute: ExecuteRequest,
        status: AndroidTunnelStatusSnapshot,
        command: HostCommandReceipt,
        evidenceID: String?,
    ): ExecuteResponse {
        val tunnel = AndroidTunnelStatusProjector.project(status)
        val builder = ExecuteResponse.newBuilder()
        when (execute.operationCase) {
            ExecuteRequest.OperationCase.UPDATE_UI_PREFERENCES -> builder.updateUiPreferences =
                UpdateUiPreferencesResponse.newBuilder()
                    .setPreferences(preferences(status.durable))
                    .setCommand(command)
                    .build()
            ExecuteRequest.OperationCase.APPLY_TUNNEL_PREFERENCES -> builder.applyTunnelPreferences =
                ApplyTunnelPreferencesResponse.newBuilder()
                    .setPreferences(preferences(status.durable))
                    .setCommand(command)
                    .setTunnel(tunnel)
                    .build()
            ExecuteRequest.OperationCase.START_TUNNEL -> builder.startTunnel =
                StartTunnelResponse.newBuilder()
                    .setCommand(command)
                    .setTunnel(tunnel)
                    .build()
            ExecuteRequest.OperationCase.STOP_TUNNEL -> builder.stopTunnel =
                StopTunnelResponse.newBuilder()
                    .setCommand(command)
                    .setTunnel(tunnel)
                    .build()
            ExecuteRequest.OperationCase.RECOVER_TUNNEL_SESSION -> {
                val snapshot = execute.recoverTunnelSession.expectedCorruptSnapshot
                val recovery = RecoverTunnelSessionResponse.newBuilder()
                    .setCommand(command)
                    .setTunnel(tunnel)
                evidenceID?.let { identifier ->
                    recovery.evidence = TunnelSessionRecoveryEvidence.newBuilder()
                        .setEvidenceId(identifier)
                        .setSnapshot(snapshot)
                        .build()
                }
                builder.recoverTunnelSession = recovery.build()
            }
            else -> error("host mutation response mapper received a non-host operation")
        }
        return builder.build()
    }

    private fun preferences(snapshot: AndroidPlatformControlStateSnapshot): UiPreferences {
        val value = requireNotNull(snapshot.preferences) {
            "platform preferences are not initialized"
        }
        return UiPreferences.newBuilder()
            .setLanguageTag(value.languageTag)
            .setSmartRouting(value.smartRouting)
            .setGeneration(value.generation)
            .setQuickSettingsHintAcknowledged(value.quickSettingsHintAcknowledged)
            .setStartupSelfTestDisabled(value.startupSelfTestDisabled)
            .apply {
                if (value.profileIntroductionSha256.isNotEmpty()) {
                    setProfileIntroductionSha256(value.profileIntroductionSha256)
                }
            }
            .build()
    }
}
