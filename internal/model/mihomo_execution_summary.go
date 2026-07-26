package model

import (
	"fmt"
	"strings"
)

// TunnelArtifactTunExecutionMode describes who owns the platform TUN and how
// the selected engine consumes it. It is execution evidence, not a request-time
// capability.
type TunnelArtifactTunExecutionMode string

const (
	// TunnelArtifactTunExecutionModeHostExternalFD means the platform Host owns
	// the OS TUN while Mihomo attaches to a duplicated copy of the borrowed file
	// descriptor. The tun.enable field loaded by hub.ApplyConfig remains false so
	// Mihomo does not allocate a second interface.
	TunnelArtifactTunExecutionModeHostExternalFD TunnelArtifactTunExecutionMode = "host-external-fd"
)

// MihomoExecutionSummary is a typed projection of the exact compiled Mihomo
// artifact. It intentionally distinguishes Host-owned routing from Mihomo YAML
// tun settings; a false ConfigTunEnabled value does not mean the external-FD
// Mihomo listener is disabled.
type MihomoExecutionSummary struct {
	TunExecutionMode                      TunnelArtifactTunExecutionMode `json:"tun_execution_mode"`
	HostAutoRouteEnabled                  bool                           `json:"host_auto_route_enabled"`
	HostStrictRouteEnabled                bool                           `json:"host_strict_route_enabled"`
	ConfigTunEnabled                      bool                           `json:"config_tun_enabled"`
	ConfigAutoRouteEnabled                bool                           `json:"config_auto_route_enabled"`
	ConfigStrictRouteEnabled              bool                           `json:"config_strict_route_enabled"`
	ConfigRouteAutoDetectInterfaceEnabled bool                           `json:"config_route_auto_detect_interface_enabled"`
	DNSHijackEnabled                      bool                           `json:"dns_hijack_enabled"`
	TunStack                              string                         `json:"tun_stack"`
	TunMTU                                uint32                         `json:"tun_mtu"`
	RouteRuleCount                        uint32                         `json:"route_rule_count"`
	ProxyCount                            uint32                         `json:"proxy_count"`
	ProxyGroupCount                       uint32                         `json:"proxy_group_count"`
	FirstMatchRuleTarget                  string                         `json:"first_match_rule_target,omitempty"`
}

func (s *MihomoExecutionSummary) Validate() error {
	if s == nil {
		return fmt.Errorf("Mihomo execution summary is required")
	}
	if s.TunExecutionMode != TunnelArtifactTunExecutionModeHostExternalFD {
		return fmt.Errorf("Mihomo execution summary TUN execution mode is unsupported")
	}
	if s.ConfigTunEnabled {
		return fmt.Errorf("Mihomo external-FD artifact must disable config-owned TUN")
	}
	if s.ConfigAutoRouteEnabled || s.ConfigStrictRouteEnabled ||
		s.ConfigRouteAutoDetectInterfaceEnabled {
		return fmt.Errorf("Mihomo external-FD artifact must disable config-owned routing")
	}
	if s.HostStrictRouteEnabled && !s.HostAutoRouteEnabled {
		return fmt.Errorf("Mihomo execution summary Host strict route requires Host auto route")
	}
	if !s.DNSHijackEnabled {
		return fmt.Errorf("Mihomo external-FD artifact must enable DNS hijack")
	}
	switch s.TunStack {
	case "system", "gvisor", "mixed":
	default:
		return fmt.Errorf("Mihomo execution summary TUN stack is unsupported")
	}
	if s.TunMTU < 576 || s.TunMTU > 65535 {
		return fmt.Errorf("Mihomo execution summary TUN MTU is outside the supported range")
	}
	if target := s.FirstMatchRuleTarget; target != "" {
		if target != strings.TrimSpace(target) || len(target) > 1024 {
			return fmt.Errorf("Mihomo execution summary first MATCH target is invalid")
		}
	}
	return nil
}

func (s *MihomoExecutionSummary) Clone() *MihomoExecutionSummary {
	if s == nil {
		return nil
	}
	clone := *s
	return &clone
}
