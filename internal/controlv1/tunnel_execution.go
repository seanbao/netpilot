package controlv1

import (
	"errors"
	"fmt"

	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
)

const tunnelArtifactHostExecutionCapabilityField = "prepare_tunnel_artifact.host_execution_capability"

func modelTunnelArtifactHostExecutionCapability(
	capability *contractv1.TunnelArtifactHostExecutionCapability,
) (*model.TunnelArtifactHostExecutionCapability, error) {
	if capability == nil {
		return nil, invalidTunnelArtifactHostExecutionCapability("", "is required")
	}

	platform, ok := modelTunnelArtifactHostPlatform(capability.GetPlatform())
	if !ok {
		return nil, invalidTunnelArtifactHostExecutionCapability("platform", "must be specified")
	}
	ingressMode, ok := modelTunnelArtifactIngressMode(capability.GetIngressMode())
	if !ok {
		return nil, invalidTunnelArtifactHostExecutionCapability("ingress_mode", "is unsupported")
	}
	ruleSetPolicy, ok := modelTunnelArtifactRuleSetPolicy(capability.GetRuleSetPolicy())
	if !ok {
		return nil, invalidTunnelArtifactHostExecutionCapability("rule_set_policy", "is unsupported")
	}
	ownerRuleResolution, ok := modelTunnelArtifactOwnerRuleResolution(
		capability.GetOwnerRuleResolution(),
	)
	if !ok {
		return nil, invalidTunnelArtifactHostExecutionCapability(
			"owner_rule_resolution",
			"must be specified",
		)
	}

	tunMessage := capability.GetTun()
	if tunMessage == nil {
		return nil, invalidTunnelArtifactHostExecutionCapability("tun", "is required for TUN ingress")
	}
	dnsCaptureMode, ok := modelTunnelArtifactDNSCaptureMode(tunMessage.GetDnsCaptureMode())
	if !ok {
		return nil, invalidTunnelArtifactHostExecutionCapability("tun.dns_capture_mode", "is unsupported")
	}

	mapped := &model.TunnelArtifactHostExecutionCapability{
		CapabilityID: capability.GetCapabilityId(),
		Revision:     capability.GetRevision(),
		Platform:     platform,
		IngressMode:  ingressMode,
		Tun: &model.TunnelArtifactTunExecutionCapability{
			Addresses:      append([]string(nil), tunMessage.GetAddresses()...),
			MTU:            tunMessage.GetMtu(),
			DNSCaptureMode: dnsCaptureMode,
			DNSAddresses:   append([]string(nil), tunMessage.GetDnsAddresses()...),
			AutoRoute:      copyOptionalBool(tunMessage.AutoRoute),
			StrictRoute:    copyOptionalBool(tunMessage.StrictRoute),
			Stack:          tunMessage.GetStack(),
		},
		RouteAutoDetectInterface: copyOptionalBool(capability.RouteAutoDetectInterface),
		RuleSetPolicy:            ruleSetPolicy,
		OwnerRuleResolution:      ownerRuleResolution,
	}
	if err := mapped.Validate(); err != nil {
		var validation *model.TunnelArtifactHostExecutionCapabilityError
		if errors.As(err, &validation) {
			return nil, invalidTunnelArtifactHostExecutionCapability(validation.Field, validation.Message)
		}
		return nil, invalidTunnelArtifactHostExecutionCapability("", "is invalid")
	}
	return mapped, nil
}

func tunnelArtifactHostExecutionCapabilityMessage(
	capability *model.TunnelArtifactHostExecutionCapability,
) (*contractv1.TunnelArtifactHostExecutionCapability, error) {
	if err := capability.Validate(); err != nil {
		return nil, fmt.Errorf("map tunnel artifact host execution capability: %w", err)
	}

	platform, ok := tunnelArtifactHostPlatformMessage(capability.Platform)
	if !ok {
		return nil, fmt.Errorf("map tunnel artifact host execution capability: unsupported platform %q", capability.Platform)
	}
	ingressMode, ok := tunnelArtifactIngressModeMessage(capability.IngressMode)
	if !ok {
		return nil, fmt.Errorf("map tunnel artifact host execution capability: unsupported ingress mode %q", capability.IngressMode)
	}
	dnsCaptureMode, ok := tunnelArtifactDNSCaptureModeMessage(capability.Tun.DNSCaptureMode)
	if !ok {
		return nil, fmt.Errorf("map tunnel artifact host execution capability: unsupported DNS capture mode %q", capability.Tun.DNSCaptureMode)
	}
	ruleSetPolicy, ok := tunnelArtifactRuleSetPolicyMessage(capability.RuleSetPolicy)
	if !ok {
		return nil, fmt.Errorf("map tunnel artifact host execution capability: unsupported rule-set policy %q", capability.RuleSetPolicy)
	}
	ownerRuleResolution, ok := tunnelArtifactOwnerRuleResolutionMessage(
		capability.OwnerRuleResolution,
	)
	if !ok {
		return nil, fmt.Errorf(
			"map tunnel artifact host execution capability: unsupported owner-rule resolution %q",
			capability.OwnerRuleResolution,
		)
	}

	return &contractv1.TunnelArtifactHostExecutionCapability{
		CapabilityId: capability.CapabilityID,
		Revision:     capability.Revision,
		Platform:     platform,
		IngressMode:  ingressMode,
		Tun: &contractv1.TunnelArtifactTunExecutionCapability{
			Addresses:      append([]string(nil), capability.Tun.Addresses...),
			Mtu:            capability.Tun.MTU,
			DnsCaptureMode: dnsCaptureMode,
			DnsAddresses:   append([]string(nil), capability.Tun.DNSAddresses...),
			AutoRoute:      copyOptionalBool(capability.Tun.AutoRoute),
			StrictRoute:    copyOptionalBool(capability.Tun.StrictRoute),
			Stack:          capability.Tun.Stack,
		},
		RouteAutoDetectInterface: copyOptionalBool(capability.RouteAutoDetectInterface),
		RuleSetPolicy:            ruleSetPolicy,
		OwnerRuleResolution:      ownerRuleResolution,
	}, nil
}

func invalidTunnelArtifactHostExecutionCapability(field, message string) executionError {
	path := tunnelArtifactHostExecutionCapabilityField
	if field != "" {
		path += "." + field
	}
	return executionError{
		code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
		message: "tunnel artifact host execution capability " + message,
		field:   path,
	}
}

func modelTunnelArtifactHostPlatform(value contractv1.Platform) (model.HostPlatform, bool) {
	switch value {
	case contractv1.Platform_PLATFORM_ANDROID:
		return model.HostPlatformAndroid, true
	case contractv1.Platform_PLATFORM_LINUX:
		return model.HostPlatformLinux, true
	case contractv1.Platform_PLATFORM_MACOS:
		return model.HostPlatformMacOS, true
	case contractv1.Platform_PLATFORM_WINDOWS:
		return model.HostPlatformWindows, true
	default:
		return "", false
	}
}

func tunnelArtifactHostPlatformMessage(value model.HostPlatform) (contractv1.Platform, bool) {
	switch value {
	case model.HostPlatformAndroid:
		return contractv1.Platform_PLATFORM_ANDROID, true
	case model.HostPlatformLinux:
		return contractv1.Platform_PLATFORM_LINUX, true
	case model.HostPlatformMacOS:
		return contractv1.Platform_PLATFORM_MACOS, true
	case model.HostPlatformWindows:
		return contractv1.Platform_PLATFORM_WINDOWS, true
	default:
		return contractv1.Platform_PLATFORM_UNSPECIFIED, false
	}
}

func modelTunnelArtifactIngressMode(value contractv1.TunnelArtifactIngressMode) (model.TunnelArtifactIngressMode, bool) {
	if value == contractv1.TunnelArtifactIngressMode_TUNNEL_ARTIFACT_INGRESS_MODE_TUN {
		return model.TunnelArtifactIngressModeTun, true
	}
	return "", false
}

func tunnelArtifactIngressModeMessage(value model.TunnelArtifactIngressMode) (contractv1.TunnelArtifactIngressMode, bool) {
	if value == model.TunnelArtifactIngressModeTun {
		return contractv1.TunnelArtifactIngressMode_TUNNEL_ARTIFACT_INGRESS_MODE_TUN, true
	}
	return contractv1.TunnelArtifactIngressMode_TUNNEL_ARTIFACT_INGRESS_MODE_UNSPECIFIED, false
}

func modelTunnelArtifactDNSCaptureMode(value contractv1.TunnelArtifactDNSCaptureMode) (model.TunnelArtifactDNSCaptureMode, bool) {
	if value == contractv1.TunnelArtifactDNSCaptureMode_TUNNEL_ARTIFACT_DNS_CAPTURE_MODE_HIJACK {
		return model.TunnelArtifactDNSCaptureModeHijack, true
	}
	return "", false
}

func tunnelArtifactDNSCaptureModeMessage(value model.TunnelArtifactDNSCaptureMode) (contractv1.TunnelArtifactDNSCaptureMode, bool) {
	if value == model.TunnelArtifactDNSCaptureModeHijack {
		return contractv1.TunnelArtifactDNSCaptureMode_TUNNEL_ARTIFACT_DNS_CAPTURE_MODE_HIJACK, true
	}
	return contractv1.TunnelArtifactDNSCaptureMode_TUNNEL_ARTIFACT_DNS_CAPTURE_MODE_UNSPECIFIED, false
}

func modelTunnelArtifactRuleSetPolicy(value contractv1.TunnelArtifactRuleSetPolicy) (model.TunnelArtifactRuleSetPolicy, bool) {
	switch value {
	case contractv1.TunnelArtifactRuleSetPolicy_TUNNEL_ARTIFACT_RULE_SET_POLICY_SELF_CONTAINED:
		return model.TunnelArtifactRuleSetPolicySelfContained, true
	case contractv1.TunnelArtifactRuleSetPolicy_TUNNEL_ARTIFACT_RULE_SET_POLICY_ENGINE_MANAGED_REMOTE:
		return model.TunnelArtifactRuleSetPolicyEngineManagedRemote, true
	default:
		return "", false
	}
}

func tunnelArtifactRuleSetPolicyMessage(value model.TunnelArtifactRuleSetPolicy) (contractv1.TunnelArtifactRuleSetPolicy, bool) {
	switch value {
	case model.TunnelArtifactRuleSetPolicySelfContained:
		return contractv1.TunnelArtifactRuleSetPolicy_TUNNEL_ARTIFACT_RULE_SET_POLICY_SELF_CONTAINED, true
	case model.TunnelArtifactRuleSetPolicyEngineManagedRemote:
		return contractv1.TunnelArtifactRuleSetPolicy_TUNNEL_ARTIFACT_RULE_SET_POLICY_ENGINE_MANAGED_REMOTE, true
	default:
		return contractv1.TunnelArtifactRuleSetPolicy_TUNNEL_ARTIFACT_RULE_SET_POLICY_UNSPECIFIED, false
	}
}

func modelTunnelArtifactOwnerRuleResolution(
	value contractv1.TunnelArtifactOwnerRuleResolution,
) (model.TunnelArtifactOwnerRuleResolution, bool) {
	switch value {
	case contractv1.TunnelArtifactOwnerRuleResolution_TUNNEL_ARTIFACT_OWNER_RULE_RESOLUTION_UNAVAILABLE:
		return model.TunnelArtifactOwnerRuleResolutionUnavailable, true
	case contractv1.TunnelArtifactOwnerRuleResolution_TUNNEL_ARTIFACT_OWNER_RULE_RESOLUTION_PROCESS_AND_UID:
		return model.TunnelArtifactOwnerRuleResolutionProcessAndUID, true
	default:
		return "", false
	}
}

func tunnelArtifactOwnerRuleResolutionMessage(
	value model.TunnelArtifactOwnerRuleResolution,
) (contractv1.TunnelArtifactOwnerRuleResolution, bool) {
	switch value {
	case model.TunnelArtifactOwnerRuleResolutionUnavailable:
		return contractv1.TunnelArtifactOwnerRuleResolution_TUNNEL_ARTIFACT_OWNER_RULE_RESOLUTION_UNAVAILABLE, true
	case model.TunnelArtifactOwnerRuleResolutionProcessAndUID:
		return contractv1.TunnelArtifactOwnerRuleResolution_TUNNEL_ARTIFACT_OWNER_RULE_RESOLUTION_PROCESS_AND_UID, true
	default:
		return contractv1.TunnelArtifactOwnerRuleResolution_TUNNEL_ARTIFACT_OWNER_RULE_RESOLUTION_UNSPECIFIED, false
	}
}

func copyOptionalBool(value *bool) *bool {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}
