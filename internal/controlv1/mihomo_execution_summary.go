package controlv1

import (
	"fmt"

	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
)

func tunnelArtifactExecutionSummaryMessage(
	summary *model.MihomoExecutionSummary,
) (*contractv1.TunnelArtifactExecutionSummary, error) {
	if err := summary.Validate(); err != nil {
		return nil, fmt.Errorf("invalid Mihomo execution summary: %w", err)
	}
	var mode contractv1.TunnelArtifactTunExecutionMode
	switch summary.TunExecutionMode {
	case model.TunnelArtifactTunExecutionModeHostExternalFD:
		mode = contractv1.TunnelArtifactTunExecutionMode_TUNNEL_ARTIFACT_TUN_EXECUTION_MODE_HOST_EXTERNAL_FD
	default:
		return nil, fmt.Errorf(
			"unsupported Mihomo TUN execution mode %q",
			summary.TunExecutionMode,
		)
	}
	mihomo := &contractv1.MihomoExecutionSummary{
		TunExecutionMode:                      mode,
		HostAutoRouteEnabled:                  summary.HostAutoRouteEnabled,
		HostStrictRouteEnabled:                summary.HostStrictRouteEnabled,
		ConfigTunEnabled:                      summary.ConfigTunEnabled,
		ConfigAutoRouteEnabled:                summary.ConfigAutoRouteEnabled,
		ConfigStrictRouteEnabled:              summary.ConfigStrictRouteEnabled,
		ConfigRouteAutoDetectInterfaceEnabled: summary.ConfigRouteAutoDetectInterfaceEnabled,
		DnsHijackEnabled:                      summary.DNSHijackEnabled,
		TunStack:                              summary.TunStack,
		TunMtu:                                summary.TunMTU,
		RouteRuleCount:                        summary.RouteRuleCount,
		ProxyCount:                            summary.ProxyCount,
		ProxyGroupCount:                       summary.ProxyGroupCount,
	}
	if summary.FirstMatchRuleTarget != "" {
		target := summary.FirstMatchRuleTarget
		mihomo.FirstMatchRuleTarget = &target
	}
	return &contractv1.TunnelArtifactExecutionSummary{
		Engine: &contractv1.TunnelArtifactExecutionSummary_Mihomo{
			Mihomo: mihomo,
		},
	}, nil
}
