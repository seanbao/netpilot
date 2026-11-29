package mihomo

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/seanbao/netpilot/internal/importer/clash"
	"github.com/seanbao/netpilot/internal/model"
	"gopkg.in/yaml.v3"
)

type Options struct {
	AppVpnScopeOverride     *model.AppVpnScope
	SmartRouting            bool
	Runtime                 RuntimeOptions
	EvaluationUnixSeconds   int64
	HostExecutionCapability *model.TunnelArtifactHostExecutionCapability
}

type RuntimeOptions struct {
	RuntimePolicy *model.RuntimePolicy
	RuleOverlays  []model.RuleOverlay
	ClashAPI      *model.ClashAPI
}

var ErrOwnerRuleResolutionUnavailable = errors.New("mihomo owner-rule resolution is unavailable")

// OwnerRuleResolutionError is safe to surface across the typed control
// boundary. It reports only rule kinds, counts, and structural locations;
// payloads, provider names, URLs, and paths are deliberately excluded.
type OwnerRuleResolutionError struct {
	Count     int
	Kinds     []string
	Locations []string
}

func (e *OwnerRuleResolutionError) Error() string {
	if e == nil {
		return ErrOwnerRuleResolutionUnavailable.Error()
	}
	return fmt.Sprintf(
		"%v: %d reachable requirement(s), kinds=%s, locations=%s",
		ErrOwnerRuleResolutionUnavailable,
		e.Count,
		strings.Join(e.Kinds, "|"),
		strings.Join(e.Locations, "|"),
	)
}

func (e *OwnerRuleResolutionError) Is(target error) bool {
	return target == ErrOwnerRuleResolutionUnavailable
}

func Compile(profile *model.Profile, cfg *clash.Config) (*model.CompileResult, error) {
	return compile(profile, cfg, nil)
}

// CompileTunnel produces the exact Mihomo configuration consumed by a Host
// tunnel runtime. Imported Mihomo semantics remain intact; only fields owned by
// the negotiated Host execution capability and NetPilot runtime projection are
// overlaid.
func CompileTunnel(profile *model.Profile, cfg *clash.Config, options Options) (*model.CompileResult, error) {
	return compile(profile, cfg, &options)
}

func compile(profile *model.Profile, cfg *clash.Config, options *Options) (*model.CompileResult, error) {
	if profile == nil {
		return nil, fmt.Errorf("compile mihomo: profile is nil")
	}
	if cfg == nil || cfg.Raw == nil {
		return nil, fmt.Errorf("compile mihomo: source config is nil")
	}
	var ownerRules bool
	if options != nil {
		if options.EvaluationUnixSeconds <= 0 {
			return nil, fmt.Errorf("compile mihomo: evaluation time must be positive")
		}
		if err := options.HostExecutionCapability.Validate(); err != nil {
			return nil, fmt.Errorf("compile mihomo: %w", err)
		}
		if options.HostExecutionCapability.RuleSetPolicy != model.TunnelArtifactRuleSetPolicyEngineManagedRemote {
			return nil, fmt.Errorf("compile mihomo: Host rule-set policy must be engine-managed-remote")
		}
		requirements := clash.OwnerRuleRequirements(cfg)
		if unsupported := unsupportedOwnerRules(cfg, requirements, options.HostExecutionCapability.OwnerRuleResolution); len(unsupported) > 0 {
			return nil, ownerRuleResolutionError(unsupported)
		}
		ownerRules = len(requirements) > 0
	}

	out := copyMap(cfg.Raw)
	profileOptions, err := mapValue(out["profile"], "profile")
	if err != nil {
		return nil, fmt.Errorf("compile mihomo: %w", err)
	}
	if profileOptions == nil {
		profileOptions = make(map[string]any)
	}
	// Core owns selections per profile. Mihomo's cache is shared by group name.
	profileOptions["store-selected"] = false
	out["profile"] = profileOptions
	// This flag is owned by the compiler, never by imported YAML. It keeps
	// owner-aware UDP associations separate without touching ordinary profiles.
	delete(out, "netpilot-android-owner-rules")
	if ownerRules {
		out["netpilot-android-owner-rules"] = true
	}
	if cfg.LocalDirectDefault {
		out["rules"] = cfg.Rules
		groups := make([]any, len(cfg.ProxyGroups))
		for i, group := range cfg.ProxyGroups {
			groups[i] = copyMap(group)
		}
		out["proxy-groups"] = groups
	}
	// Mihomo indexes the literal string "name" before decoding group options.
	groups, _ := out["proxy-groups"].([]any)
	for _, raw := range groups {
		group, _ := raw.(map[string]any)
		if _, canonical := group["name"].(string); !canonical {
			if name := clash.OutboundName(group); name != "" {
				group["name"] = name
			}
		}
	}
	if _, ok := out["mode"]; !ok {
		out["mode"] = "rule"
	}
	if _, ok := out["log-level"]; !ok {
		out["log-level"] = "info"
	}
	if _, hasMixed := out["mixed-port"]; !hasMixed {
		if _, hasHTTP := out["port"]; !hasHTTP {
			if _, hasSOCKS := out["socks-port"]; !hasSOCKS {
				out["mixed-port"] = 7890
			}
		}
	}
	if _, ok := out["allow-lan"]; !ok {
		out["allow-lan"] = false
	}

	appliedRuntimeRules := make([]model.CompiledRuntimeRule, 0)
	var executionSummary *model.MihomoExecutionSummary
	var scope model.AppVpnScope
	generatedAt := time.Now().Unix()
	if options != nil {
		generatedAt = options.EvaluationUnixSeconds
		if err := validateManagedProviders(out); err != nil {
			return nil, fmt.Errorf("compile mihomo: %w", err)
		}
		if err := applyHostTunnelOverlay(out, options.HostExecutionCapability); err != nil {
			return nil, fmt.Errorf("compile mihomo: %w", err)
		}
		scope, err = applyAppVpnScope(out, options.AppVpnScopeOverride)
		if err != nil {
			return nil, err
		}
		if err := applyClashAPIOverlay(out, options.Runtime.ClashAPI); err != nil {
			return nil, fmt.Errorf("compile mihomo: %w", err)
		}
		if options.SmartRouting {
			appliedRuntimeRules, err = prependRuntimeRules(
				out,
				cfg,
				options.Runtime,
				options.EvaluationUnixSeconds,
			)
			if err != nil {
				return nil, fmt.Errorf("compile mihomo: %w", err)
			}
		}
		executionSummary, err = mihomoExecutionSummary(
			out,
			cfg,
			options.HostExecutionCapability,
		)
		if err != nil {
			return nil, fmt.Errorf("compile mihomo execution summary: %w", err)
		}
	} else if err := visitProviderMaps(out, false, normalizeProviderPath); err != nil {
		return nil, fmt.Errorf("compile mihomo: %w", err)
	}

	encoded, err := yaml.Marshal(out)
	if err != nil {
		return nil, fmt.Errorf("compile mihomo: marshal yaml: %w", err)
	}

	return &model.CompileResult{
		ProfileID:    profile.ID,
		Target:       "mihomo",
		ConfigYAML:   string(encoded),
		ConfigFormat: "yaml",
		ConfigHash:   shortHash(encoded),
		GeneratedAt:  generatedAt,
		Warnings:     append([]string{}, profile.Warnings...),
		RuntimeRulesApplied: append(
			[]model.CompiledRuntimeRule{},
			appliedRuntimeRules...,
		),
		ExecutionSummary: executionSummary,
		AppVpnScope:      scope,
	}, nil
}

func unsupportedOwnerRules(cfg *clash.Config, requirements []clash.OwnerRuleRequirement, resolution model.TunnelArtifactOwnerRuleResolution) []clash.OwnerRuleRequirement {
	if resolution == model.TunnelArtifactOwnerRuleResolutionUnavailable ||
		strings.EqualFold(strings.TrimSpace(fmt.Sprint(cfg.Raw["find-process-mode"])), "off") {
		return requirements
	}
	// The embedded connection-owner capability provides an application name
	// and UID, not a filesystem path. External classical content cannot prove
	// at compile time that it avoids unsupported owner lookups.
	unsupported := requirements[:0]
	for _, requirement := range requirements {
		if requirement.Unverified || strings.HasPrefix(requirement.Kind, "PROCESS-PATH") {
			unsupported = append(unsupported, requirement)
		}
	}
	return unsupported
}

func ownerRuleResolutionError(
	requirements []clash.OwnerRuleRequirement,
) *OwnerRuleResolutionError {
	kinds := make(map[string]struct{})
	locations := make(map[string]struct{})
	for _, requirement := range requirements {
		kinds[requirement.Kind] = struct{}{}
		locations[requirement.Location] = struct{}{}
	}
	sortedKinds := make([]string, 0, len(kinds))
	for kind := range kinds {
		sortedKinds = append(sortedKinds, kind)
	}
	sort.Strings(sortedKinds)
	sortedLocations := make([]string, 0, len(locations))
	for location := range locations {
		sortedLocations = append(sortedLocations, location)
	}
	sort.Strings(sortedLocations)
	return &OwnerRuleResolutionError{
		Count:     len(requirements),
		Kinds:     sortedKinds,
		Locations: sortedLocations,
	}
}

func applyHostTunnelOverlay(out map[string]any, capability *model.TunnelArtifactHostExecutionCapability) error {
	if capability == nil || capability.Tun == nil {
		return fmt.Errorf("Host TUN execution capability is required")
	}
	tun, err := mapValue(out["tun"], "tun")
	if err != nil {
		return err
	}
	if tun == nil {
		tun = make(map[string]any)
	}
	// Android owns the external TUN file descriptor. The configuration loaded by
	// hub.ApplyConfig must not create a second engine-owned interface.
	tun["enable"] = false
	tun["stack"] = capability.Tun.Stack
	tun["mtu"] = capability.Tun.MTU
	// DNSAddresses are the virtual resolvers Android advertises through VpnService.Builder.
	// HIJACK means the embedded engine must also catch applications that bypass those advertised
	// resolvers and send UDP or TCP DNS directly to a hard-coded server.
	tun["dns-hijack"] = []any{"any:53", "tcp://any:53"}
	tun["auto-route"] = false
	tun["strict-route"] = false
	tun["auto-detect-interface"] = false
	delete(tun, "file-descriptor")
	out["tun"] = tun

	dns, err := mapValue(out["dns"], "dns")
	if err != nil {
		return err
	}
	if dns == nil {
		dns = make(map[string]any)
	}
	dns["enable"] = true
	out["dns"] = dns
	// Android owns the only reachable ingress and controller. Never carry an
	// imported LAN listener into a tunnel artifact.
	out["allow-lan"] = false
	// A Host can explicitly exclude a transparent redirect listener from its
	// advertised TUN contract. Platform alone does not change artifact bytes.
	if strings.HasSuffix(capability.CapabilityID, ".no-redir") {
		delete(out, "redir-port")
	}
	return nil
}

func applyClashAPIOverlay(out map[string]any, clashAPI *model.ClashAPI) error {
	delete(out, "external-controller")
	delete(out, "external-controller-tls")
	delete(out, "secret")
	if clashAPI == nil || !clashAPI.Enabled {
		return nil
	}
	controller := strings.TrimSpace(clashAPI.ExternalController)
	if controller == "" {
		return fmt.Errorf("Clash API external controller is required when enabled")
	}
	host, _, err := net.SplitHostPort(controller)
	if err != nil {
		return fmt.Errorf("Clash API external controller must be a host:port")
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	if host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return fmt.Errorf("Clash API external controller must be loopback-only")
	}
	out["external-controller"] = controller
	out["secret"] = clashAPI.Secret
	return nil
}

func mihomoExecutionSummary(
	out map[string]any,
	cfg *clash.Config,
	capability *model.TunnelArtifactHostExecutionCapability,
) (*model.MihomoExecutionSummary, error) {
	if cfg == nil || capability == nil || capability.Tun == nil ||
		capability.Tun.AutoRoute == nil || capability.Tun.StrictRoute == nil {
		return nil, fmt.Errorf("complete Host TUN execution capability is required")
	}
	tun, err := mapValue(out["tun"], "tun")
	if err != nil || tun == nil {
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("compiled tun mapping is required")
	}
	configTunEnabled, err := requiredBoolValue(tun, "enable")
	if err != nil {
		return nil, err
	}
	configAutoRouteEnabled, err := requiredBoolValue(tun, "auto-route")
	if err != nil {
		return nil, err
	}
	configStrictRouteEnabled, err := requiredBoolValue(tun, "strict-route")
	if err != nil {
		return nil, err
	}
	configRouteAutoDetectInterfaceEnabled, err := requiredBoolValue(
		tun,
		"auto-detect-interface",
	)
	if err != nil {
		return nil, err
	}
	dnsHijack, ok := tun["dns-hijack"].([]any)
	if !ok || len(dnsHijack) == 0 {
		return nil, fmt.Errorf("compiled tun.dns-hijack must be a non-empty sequence")
	}
	rules, err := sequenceValue(out["rules"], "rules")
	if err != nil {
		return nil, err
	}
	summary := &model.MihomoExecutionSummary{
		TunExecutionMode:                      model.TunnelArtifactTunExecutionModeHostExternalFD,
		HostAutoRouteEnabled:                  *capability.Tun.AutoRoute,
		HostStrictRouteEnabled:                *capability.Tun.StrictRoute,
		ConfigTunEnabled:                      configTunEnabled,
		ConfigAutoRouteEnabled:                configAutoRouteEnabled,
		ConfigStrictRouteEnabled:              configStrictRouteEnabled,
		ConfigRouteAutoDetectInterfaceEnabled: configRouteAutoDetectInterfaceEnabled,
		DNSHijackEnabled:                      true,
		TunStack:                              capability.Tun.Stack,
		TunMTU:                                capability.Tun.MTU,
		RouteRuleCount:                        uint32(len(rules)),
		ProxyCount:                            uint32(len(cfg.Proxies)),
		ProxyGroupCount:                       uint32(len(cfg.ProxyGroups)),
		FirstMatchRuleTarget:                  firstMihomoMatchRuleTarget(rules),
	}
	if err := summary.Validate(); err != nil {
		return nil, err
	}
	return summary, nil
}

func requiredBoolValue(values map[string]any, field string) (bool, error) {
	value, ok := values[field].(bool)
	if !ok {
		return false, fmt.Errorf("compiled tun.%s must be a boolean", field)
	}
	return value, nil
}

func sequenceValue(value any, field string) ([]any, error) {
	if value == nil {
		return nil, nil
	}
	sequence, ok := value.([]any)
	if !ok {
		return nil, fmt.Errorf("compiled %s must be a sequence", field)
	}
	return sequence, nil
}

func firstMihomoMatchRuleTarget(rules []any) string {
	for _, raw := range rules {
		rule, ok := raw.(string)
		if !ok {
			continue
		}
		parts := strings.Split(rule, ",")
		if len(parts) < 2 || !strings.EqualFold(strings.TrimSpace(parts[0]), "MATCH") {
			continue
		}
		return strings.TrimSpace(parts[1])
	}
	return ""
}

func prependRuntimeRules(
	out map[string]any,
	cfg *clash.Config,
	runtime RuntimeOptions,
	_ int64,
) ([]model.CompiledRuntimeRule, error) {
	knownPaths, err := knownMihomoPaths(cfg)
	if err != nil {
		return nil, err
	}
	validate := func(source, sourceID, kind, value string, path model.PathRef) error {
		target, err := mihomoPathTarget(path, knownPaths)
		if err != nil {
			return fmt.Errorf("runtime rule %s %q: %w", source, sourceID, err)
		}
		_, _, _, err = mihomoRuntimeRule(kind, value, target)
		if err != nil {
			return fmt.Errorf("runtime rule %s %q: %w", source, sourceID, err)
		}
		return nil
	}

	for _, overlay := range runtime.RuleOverlays {
		if !overlay.Enabled || overlay.FixedPath == nil {
			continue
		}
		if err := validate("fixed_overlay", overlay.ID, overlay.Kind, overlay.Value, *overlay.FixedPath); err != nil {
			return nil, err
		}
	}
	// Do not prepend even explicit fixed controls to the native rules. That
	// would erase original REJECT/local first-match authority before the single
	// post-match selector can see it. Core publishes fixed controls separately
	// in a source-bound collection, and Mihomo evaluates them only after its
	// genuine original resolution. Candidate/legacy records are not grants.
	if imported, exists := out["rules"]; exists && imported != nil {
		if _, ok := imported.([]any); !ok {
			return nil, fmt.Errorf("source rules must be a sequence")
		}
	}
	return nil, nil
}

func knownMihomoPaths(cfg *clash.Config) (map[string]struct{}, error) {
	known := map[string]struct{}{"DIRECT": {}}
	for _, collection := range [][]map[string]any{cfg.Proxies, cfg.ProxyGroups} {
		for _, item := range collection {
			name := strings.TrimSpace(clash.OutboundName(item))
			if name == "" || name == "<nil>" {
				return nil, fmt.Errorf("proxy or group has an empty name")
			}
			known[name] = struct{}{}
		}
	}
	return known, nil
}

func mihomoPathTarget(path model.PathRef, known map[string]struct{}) (string, error) {
	var target string
	switch strings.ToLower(strings.TrimSpace(path.Type)) {
	case "direct":
		target = "DIRECT"
	case "proxy_group", "group", "node", "proxy":
		target = strings.TrimSpace(path.Name)
	default:
		return "", fmt.Errorf("unsupported path type %q", path.Type)
	}
	if target == "" || strings.ContainsAny(target, ",\r\n") {
		return "", fmt.Errorf("path target is invalid")
	}
	if _, ok := known[target]; !ok {
		return "", fmt.Errorf("unknown path %q", target)
	}
	return target, nil
}

func mihomoRuntimeRule(kind, value, target string) (string, string, string, error) {
	kind = strings.ToUpper(strings.TrimSpace(kind))
	value = strings.TrimSpace(value)
	if strings.ContainsAny(value, ",\r\n") {
		return "", "", "", fmt.Errorf("match value is invalid")
	}
	switch kind {
	case "MATCH":
		if value != "" {
			return "", "", "", fmt.Errorf("MATCH value must be empty")
		}
		return "MATCH," + target, kind, "", nil
	case "DOMAIN", "DOMAIN-SUFFIX", "DOMAIN-KEYWORD":
		if value == "" {
			return "", "", "", fmt.Errorf("match value is required")
		}
	case "IP-CIDR", "IP-CIDR6":
		prefix, err := netip.ParsePrefix(value)
		if err != nil || kind == "IP-CIDR" && !prefix.Addr().Is4() || kind == "IP-CIDR6" && !prefix.Addr().Is6() {
			return "", "", "", fmt.Errorf("match CIDR is invalid")
		}
		value = prefix.Masked().String()
	default:
		return "", "", "", fmt.Errorf("match kind %q is unsupported", kind)
	}
	return kind + "," + value + "," + target, kind, value, nil
}

func validateManagedProviders(out map[string]any) error {
	return visitProviderMaps(out, true, validateManagedProvider)
}

func visitProviderMaps(out map[string]any, requireMappings bool, visit func(string, string, map[string]any) error) error {
	for _, field := range []string{"rule-providers", "proxy-providers"} {
		value, exists := out[field]
		if !exists || value == nil {
			continue
		}
		providers, ok := value.(map[string]any)
		if !ok {
			if !requireMappings {
				continue
			}
			return fmt.Errorf("%s must be a mapping", field)
		}
		for name, raw := range providers {
			provider, ok := raw.(map[string]any)
			if !ok {
				if !requireMappings {
					continue
				}
				return fmt.Errorf("%s %q must be a mapping", field, name)
			}
			if err := visit(field, name, provider); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateManagedProvider(field, name string, provider map[string]any) error {
	providerType := strings.ToLower(strings.TrimSpace(fmt.Sprint(provider["type"])))
	if providerType == "<nil>" {
		providerType = ""
	}
	switch providerType {
	case "http":
		rawURL := strings.TrimSpace(fmt.Sprint(provider["url"]))
		parsed, err := url.Parse(rawURL)
		if err != nil || parsed.Host == "" || parsed.Scheme != "http" && parsed.Scheme != "https" {
			return fmt.Errorf("%s %q has an invalid remote URL", field, name)
		}
	case "file", "inline":
	default:
		return fmt.Errorf("%s %q has unsupported type %q", field, name, providerType)
	}
	return normalizeProviderPath(field, name, provider)
}

func normalizeProviderPath(field, name string, provider map[string]any) error {
	rawType, _ := provider["type"].(string)
	providerType := strings.ToLower(strings.TrimSpace(rawType))
	if providerType != "http" && providerType != "file" && providerType != "inline" {
		return nil
	}
	// The native decoder also accepts case variants of "path".
	pathKey := ""
	for key := range provider {
		if strings.EqualFold(key, "path") {
			if pathKey != "" {
				return fmt.Errorf("%s %q has ambiguous path fields", field, name)
			}
			pathKey = key
		}
	}
	rawPath := ""
	if value := provider[pathKey]; pathKey != "" && value != nil {
		s, ok := value.(string)
		if !ok {
			return fmt.Errorf("%s %q path must be a string", field, name)
		}
		rawPath = strings.TrimSpace(s)
	}
	if rawPath == "" {
		if providerType == "file" {
			return fmt.Errorf("%s %q file provider requires a path", field, name)
		}
		if pathKey != "" {
			delete(provider, pathKey)
		}
		return nil
	}
	cleaned := path.Clean(strings.ReplaceAll(rawPath, "\\", "/"))
	if strings.ContainsRune(rawPath, '\x00') || hasWindowsDrivePrefix(rawPath) || hasWindowsDrivePrefix(cleaned) ||
		cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || path.IsAbs(cleaned) {
		return fmt.Errorf("%s %q path must stay inside the Mihomo home directory", field, name)
	}
	if pathKey != "path" {
		delete(provider, pathKey)
	}
	provider["path"] = cleaned
	return nil
}

func hasWindowsDrivePrefix(s string) bool {
	return len(s) >= 2 && s[1] == ':' && ('A' <= s[0] && s[0] <= 'Z' || 'a' <= s[0] && s[0] <= 'z')
}

func mapValue(value any, field string) (map[string]any, error) {
	if value == nil {
		return nil, nil
	}
	mapped, ok := value.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("source %s must be a mapping", field)
	}
	return mapped, nil
}

func copyMap(input map[string]any) map[string]any {
	output := make(map[string]any, len(input))
	for key, value := range input {
		output[key] = copyValue(value)
	}
	return output
}

func copyValue(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		return copyMap(typed)
	case []any:
		out := make([]any, 0, len(typed))
		for _, item := range typed {
			out = append(out, copyValue(item))
		}
		return out
	default:
		return typed
	}
}

func shortHash(input []byte) string {
	sum := sha256.Sum256(input)
	return hex.EncodeToString(sum[:])[:16]
}
