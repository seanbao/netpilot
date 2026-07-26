package model

import (
	"fmt"
	"net/netip"
	"regexp"
	"slices"
	"strings"
)

type HostPlatform string

const (
	HostPlatformAndroid HostPlatform = "android"
	HostPlatformLinux   HostPlatform = "linux"
	HostPlatformMacOS   HostPlatform = "macos"
	HostPlatformWindows HostPlatform = "windows"
)

type TunnelArtifactIngressMode string

const TunnelArtifactIngressModeTun TunnelArtifactIngressMode = "tun"

type TunnelArtifactDNSCaptureMode string

const TunnelArtifactDNSCaptureModeHijack TunnelArtifactDNSCaptureMode = "hijack"

type TunnelArtifactRuleSetPolicy string

const (
	TunnelArtifactRuleSetPolicySelfContained       TunnelArtifactRuleSetPolicy = "self-contained"
	TunnelArtifactRuleSetPolicyEngineManagedRemote TunnelArtifactRuleSetPolicy = "engine-managed-remote"
)

type TunnelArtifactOwnerRuleResolution string

const (
	TunnelArtifactOwnerRuleResolutionUnavailable   TunnelArtifactOwnerRuleResolution = "unavailable"
	TunnelArtifactOwnerRuleResolutionProcessAndUID TunnelArtifactOwnerRuleResolution = "process-and-uid"
)

// TunnelArtifactTunExecutionCapability contains only Host-authored values that
// shape the execution-engine TUN configuration. Boolean pointers preserve the
// distinction between an explicit false value and an omitted capability.
type TunnelArtifactTunExecutionCapability struct {
	Addresses      []string                     `json:"addresses"`
	MTU            uint32                       `json:"mtu"`
	DNSCaptureMode TunnelArtifactDNSCaptureMode `json:"dns_capture_mode"`
	DNSAddresses   []string                     `json:"dns_addresses"`
	AutoRoute      *bool                        `json:"auto_route"`
	StrictRoute    *bool                        `json:"strict_route"`
	Stack          string                       `json:"stack"`
}

// TunnelArtifactHostExecutionCapability is immutable input to artifact
// compilation. Platform is provenance only: compilation is driven exclusively
// by the remaining typed fields and must never synthesize OS defaults.
type TunnelArtifactHostExecutionCapability struct {
	CapabilityID             string                                `json:"capability_id"`
	Revision                 uint32                                `json:"revision"`
	Platform                 HostPlatform                          `json:"platform"`
	IngressMode              TunnelArtifactIngressMode             `json:"ingress_mode"`
	Tun                      *TunnelArtifactTunExecutionCapability `json:"tun"`
	RouteAutoDetectInterface *bool                                 `json:"route_auto_detect_interface"`
	RuleSetPolicy            TunnelArtifactRuleSetPolicy           `json:"rule_set_policy"`
	OwnerRuleResolution      TunnelArtifactOwnerRuleResolution     `json:"owner_rule_resolution"`
}

type TunnelArtifactHostExecutionCapabilityError struct {
	Field   string
	Message string
}

func (e *TunnelArtifactHostExecutionCapabilityError) Error() string {
	if e == nil {
		return "tunnel artifact host execution capability is invalid"
	}
	if e.Field == "" {
		return "tunnel artifact host execution capability: " + e.Message
	}
	return fmt.Sprintf("tunnel artifact host execution capability %s: %s", e.Field, e.Message)
}

var tunnelArtifactCapabilityIDPattern = regexp.MustCompile(`^[a-z0-9]+(?:[._-][a-z0-9]+)*$`)

func (c *TunnelArtifactHostExecutionCapability) Validate() error {
	fail := func(field, message string) error {
		return &TunnelArtifactHostExecutionCapabilityError{Field: field, Message: message}
	}
	if c == nil {
		return fail("", "is required")
	}
	if c.CapabilityID == "" || len(c.CapabilityID) > 128 ||
		!tunnelArtifactCapabilityIDPattern.MatchString(c.CapabilityID) {
		return fail("capability_id", "must be a canonical lowercase identifier")
	}
	if c.Revision == 0 {
		return fail("revision", "must be positive")
	}
	switch c.Platform {
	case HostPlatformAndroid, HostPlatformLinux, HostPlatformMacOS, HostPlatformWindows:
	default:
		return fail("platform", "must be specified")
	}
	if c.IngressMode != TunnelArtifactIngressModeTun {
		return fail("ingress_mode", "is unsupported")
	}
	if c.Tun == nil {
		return fail("tun", "is required for TUN ingress")
	}
	if len(c.Tun.Addresses) == 0 || len(c.Tun.Addresses) > 8 {
		return fail("tun.addresses", "must contain between one and eight prefixes")
	}
	prefixes := make([]netip.Prefix, 0, len(c.Tun.Addresses))
	seenPrefixes := make(map[string]struct{}, len(c.Tun.Addresses))
	containsIPv6 := false
	for index, raw := range c.Tun.Addresses {
		if raw == "" || raw != strings.TrimSpace(raw) {
			return fail(fmt.Sprintf("tun.addresses[%d]", index), "must be a canonical IP prefix")
		}
		prefix, err := netip.ParsePrefix(raw)
		if err != nil || prefix.Addr().Zone() != "" {
			return fail(fmt.Sprintf("tun.addresses[%d]", index), "must be a valid IP prefix")
		}
		key := prefix.String()
		if _, duplicate := seenPrefixes[key]; duplicate {
			return fail("tun.addresses", "must not contain duplicates")
		}
		seenPrefixes[key] = struct{}{}
		prefixes = append(prefixes, prefix.Masked())
		containsIPv6 = containsIPv6 || prefix.Addr().Is6()
	}
	if c.Tun.MTU < 576 || c.Tun.MTU > 65535 || containsIPv6 && c.Tun.MTU < 1280 {
		return fail("tun.mtu", "is outside the supported IP range")
	}
	if c.Tun.DNSCaptureMode != TunnelArtifactDNSCaptureModeHijack {
		return fail("tun.dns_capture_mode", "is unsupported")
	}
	if len(c.Tun.DNSAddresses) == 0 || len(c.Tun.DNSAddresses) > 8 {
		return fail("tun.dns_addresses", "must contain between one and eight addresses")
	}
	seenDNS := make(map[netip.Addr]struct{}, len(c.Tun.DNSAddresses))
	for index, raw := range c.Tun.DNSAddresses {
		if raw == "" || raw != strings.TrimSpace(raw) {
			return fail(fmt.Sprintf("tun.dns_addresses[%d]", index), "must be a canonical IP address")
		}
		address, err := netip.ParseAddr(raw)
		if err != nil || address.Zone() != "" || address.String() != raw {
			return fail(fmt.Sprintf("tun.dns_addresses[%d]", index), "must be a canonical IP address")
		}
		if _, duplicate := seenDNS[address]; duplicate {
			return fail("tun.dns_addresses", "must not contain duplicates")
		}
		seenDNS[address] = struct{}{}
		contained := false
		for _, prefix := range prefixes {
			if prefix.Addr().BitLen() == address.BitLen() && prefix.Contains(address) {
				contained = true
				break
			}
		}
		if !contained {
			return fail(fmt.Sprintf("tun.dns_addresses[%d]", index), "must belong to a configured TUN prefix")
		}
	}
	if c.Tun.AutoRoute == nil {
		return fail("tun.auto_route", "must be specified")
	}
	if c.Tun.StrictRoute == nil {
		return fail("tun.strict_route", "must be specified")
	}
	switch c.Tun.Stack {
	case "system", "gvisor", "mixed":
	default:
		return fail("tun.stack", "is unsupported")
	}
	if *c.Tun.StrictRoute && !*c.Tun.AutoRoute {
		return fail("tun.strict_route", "requires auto_route")
	}
	if c.RouteAutoDetectInterface == nil {
		return fail("route_auto_detect_interface", "must be specified")
	}
	if c.RuleSetPolicy != TunnelArtifactRuleSetPolicySelfContained &&
		c.RuleSetPolicy != TunnelArtifactRuleSetPolicyEngineManagedRemote {
		return fail("rule_set_policy", "is unsupported")
	}
	if c.OwnerRuleResolution != TunnelArtifactOwnerRuleResolutionUnavailable &&
		c.OwnerRuleResolution != TunnelArtifactOwnerRuleResolutionProcessAndUID {
		return fail("owner_rule_resolution", "must be specified")
	}
	return nil
}

func (c *TunnelArtifactHostExecutionCapability) Clone() *TunnelArtifactHostExecutionCapability {
	if c == nil {
		return nil
	}
	clone := *c
	if c.Tun != nil {
		tun := *c.Tun
		tun.Addresses = slices.Clone(c.Tun.Addresses)
		tun.DNSAddresses = slices.Clone(c.Tun.DNSAddresses)
		tun.AutoRoute = cloneBoolPointer(c.Tun.AutoRoute)
		tun.StrictRoute = cloneBoolPointer(c.Tun.StrictRoute)
		clone.Tun = &tun
	}
	clone.RouteAutoDetectInterface = cloneBoolPointer(c.RouteAutoDetectInterface)
	return &clone
}

func (c *TunnelArtifactHostExecutionCapability) Equal(other *TunnelArtifactHostExecutionCapability) bool {
	if c == nil || other == nil {
		return c == other
	}
	if c.CapabilityID != other.CapabilityID || c.Revision != other.Revision ||
		c.Platform != other.Platform || c.IngressMode != other.IngressMode ||
		c.RuleSetPolicy != other.RuleSetPolicy ||
		c.OwnerRuleResolution != other.OwnerRuleResolution ||
		!equalOptionalBool(c.RouteAutoDetectInterface, other.RouteAutoDetectInterface) {
		return false
	}
	if c.Tun == nil || other.Tun == nil {
		return c.Tun == other.Tun
	}
	return c.Tun.MTU == other.Tun.MTU && c.Tun.DNSCaptureMode == other.Tun.DNSCaptureMode &&
		c.Tun.Stack == other.Tun.Stack &&
		slices.Equal(c.Tun.Addresses, other.Tun.Addresses) &&
		slices.Equal(c.Tun.DNSAddresses, other.Tun.DNSAddresses) &&
		equalOptionalBool(c.Tun.AutoRoute, other.Tun.AutoRoute) &&
		equalOptionalBool(c.Tun.StrictRoute, other.Tun.StrictRoute)
}

func cloneBoolPointer(value *bool) *bool {
	if value == nil {
		return nil
	}
	clone := *value
	return &clone
}

func equalOptionalBool(left, right *bool) bool {
	return left == nil && right == nil || left != nil && right != nil && *left == *right
}
