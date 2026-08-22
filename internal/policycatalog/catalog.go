package policycatalog

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/seanbao/netpilot/internal/model"
)

const (
	maxProfileIDBytes                       = 256
	LegacyBuiltInPolicyModelVersion  uint32 = 1
	CurrentBuiltInPolicyModelVersion uint32 = 2
)

var (
	ErrInvalidProfile   = errors.New("policy catalog: profile is invalid")
	ErrInvalidPath      = errors.New("policy catalog: selected path is invalid")
	ErrTemplateNotFound = errors.New("policy catalog: template was not found")

	canonicalContentSHA256 = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
)

type Template struct {
	Ref            model.BuiltInPolicyRef
	DisplayNameKey string
	DescriptionKey string
	IconKey        string
	DisplayOrder   uint32
	policy         templatePolicy
}

type ResolveOptions struct {
	SelectedProxyPath *model.PathRef
}

type Resolution struct {
	Template                   Template
	Compatibility              model.RoutingPolicyCompatibility
	Bundle                     *model.RoutingPolicyBundle
	Issues                     []model.RoutingPolicyIssue
	RequiresProxyPathSelection bool
	SelectedProxyPath          *model.PathRef
}

type templatePolicy struct {
	strategy         string
	cacheTTLSeconds  int64
	suspectThreshold int
	probeTimeoutMS   int
	bandwidthBytes   int64
	pathMode         templatePathMode
}

type templatePathMode uint8

const (
	templatePathAll templatePathMode = iota + 1
	templatePathDirectFirst
	templatePathProxyFirst
)

func (mode templatePathMode) String() string {
	switch mode {
	case templatePathAll:
		return "all"
	case templatePathDirectFirst:
		return "direct_first"
	case templatePathProxyFirst:
		return "proxy_first"
	default:
		return "unspecified"
	}
}

var catalog = [...]Template{
	{
		Ref:            model.BuiltInPolicyRef{ID: "smart-balanced-v1", Version: CurrentBuiltInPolicyModelVersion},
		DisplayNameKey: "policy.smart_balanced.name",
		DescriptionKey: "policy.smart_balanced.description",
		IconKey:        "sparkles",
		DisplayOrder:   1,
		policy: templatePolicy{
			strategy: "balanced", cacheTTLSeconds: 604800, suspectThreshold: 2,
			probeTimeoutMS: 5000, bandwidthBytes: 524288, pathMode: templatePathAll,
		},
	},
	{
		Ref:            model.BuiltInPolicyRef{ID: "low-latency-v1", Version: CurrentBuiltInPolicyModelVersion},
		DisplayNameKey: "policy.low_latency.name",
		DescriptionKey: "policy.low_latency.description",
		IconKey:        "bolt",
		DisplayOrder:   2,
		policy: templatePolicy{
			strategy: "latency_first", cacheTTLSeconds: 86400, suspectThreshold: 2,
			probeTimeoutMS: 3000, bandwidthBytes: 131072, pathMode: templatePathAll,
		},
	},
	{
		Ref:            model.BuiltInPolicyRef{ID: "stable-v1", Version: CurrentBuiltInPolicyModelVersion},
		DisplayNameKey: "policy.stable.name",
		DescriptionKey: "policy.stable.description",
		IconKey:        "stable",
		DisplayOrder:   3,
		policy: templatePolicy{
			strategy: "sticky", cacheTTLSeconds: 604800, suspectThreshold: 3,
			probeTimeoutMS: 10000, bandwidthBytes: 524288, pathMode: templatePathAll,
		},
	},
	{
		Ref:            model.BuiltInPolicyRef{ID: "large-transfer-v1", Version: CurrentBuiltInPolicyModelVersion},
		DisplayNameKey: "policy.large_transfer.name",
		DescriptionKey: "policy.large_transfer.description",
		IconKey:        "download",
		DisplayOrder:   4,
		policy: templatePolicy{
			strategy: "bandwidth_first", cacheTTLSeconds: 86400, suspectThreshold: 2,
			probeTimeoutMS: 10000, bandwidthBytes: 2097152, pathMode: templatePathAll,
		},
	},
	{
		Ref:            model.BuiltInPolicyRef{ID: "direct-first-v1", Version: CurrentBuiltInPolicyModelVersion},
		DisplayNameKey: "policy.direct_first.name",
		DescriptionKey: "policy.direct_first.description",
		IconKey:        "direct_first",
		DisplayOrder:   5,
		policy: templatePolicy{
			strategy: "manual_order", cacheTTLSeconds: 86400, suspectThreshold: 2,
			probeTimeoutMS: 5000, bandwidthBytes: 524288, pathMode: templatePathDirectFirst,
		},
	},
	{
		Ref:            model.BuiltInPolicyRef{ID: "proxy-first-v1", Version: CurrentBuiltInPolicyModelVersion},
		DisplayNameKey: "policy.proxy_first.name",
		DescriptionKey: "policy.proxy_first.description",
		IconKey:        "proxy_first",
		DisplayOrder:   6,
		policy: templatePolicy{
			strategy: "manual_order", cacheTTLSeconds: 86400, suspectThreshold: 2,
			probeTimeoutMS: 5000, bandwidthBytes: 524288, pathMode: templatePathProxyFirst,
		},
	},
}

var legacyCatalog = func() []Template {
	legacy := make([]Template, len(catalog))
	copy(legacy, catalog[:])
	for index := range legacy {
		legacy[index].Ref.Version = LegacyBuiltInPolicyModelVersion
	}
	return legacy
}()

func Templates() []Template {
	result := make([]Template, len(catalog))
	copy(result, catalog[:])
	return result
}

// MigrationTarget returns the current model ref for an exact legacy built-in
// family. The display ID stays stable; the version is the durable, reviewable
// model-generation marker.
func MigrationTarget(ref model.BuiltInPolicyRef) (model.BuiltInPolicyRef, bool) {
	if ref.Version != LegacyBuiltInPolicyModelVersion {
		return model.BuiltInPolicyRef{}, false
	}
	for _, template := range catalog {
		if template.Ref.ID == ref.ID {
			return template.Ref, true
		}
	}
	return model.BuiltInPolicyRef{}, false
}

// ResolveMigrationTarget builds the exact current-model bundle that would be
// committed for a legacy built-in. Preference templates retain the already
// selected non-direct path, so previewing never silently changes behavior.
func ResolveMigrationTarget(
	profile *model.Profile,
	current model.RoutingPolicyBundle,
) (Resolution, bool, error) {
	if current.BuiltIn == nil || current.Mode != model.RoutingPolicyModeBuiltIn {
		return Resolution{}, false, nil
	}
	target, ok := MigrationTarget(*current.BuiltIn)
	if !ok {
		return Resolution{}, false, nil
	}
	template, ok := templateByRef(target)
	if !ok {
		return Resolution{}, false, fmt.Errorf("%w: %s@%d", ErrTemplateNotFound, target.ID, target.Version)
	}
	var selected *model.PathRef
	if template.policy.pathMode != templatePathAll {
		for _, candidate := range current.RuntimePolicy.CandidatePaths {
			if candidate.Type != "direct" {
				value := candidate
				selected = &value
				break
			}
		}
	}
	resolved, err := Resolve(profile, target, ResolveOptions{SelectedProxyPath: selected})
	if err != nil {
		return Resolution{}, true, err
	}
	return resolved, true, nil
}

type canonicalCatalogEntry struct {
	BandwidthBytes   int64               `json:"bandwidth_bytes"`
	CacheTTLSeconds  int64               `json:"cache_ttl_seconds"`
	DescriptionKey   string              `json:"description_key"`
	DisplayNameKey   string              `json:"display_name_key"`
	DisplayOrder     uint32              `json:"display_order"`
	IconKey          string              `json:"icon_key"`
	PathMode         string              `json:"path_mode"`
	ProbeTimeoutMS   int                 `json:"probe_timeout_ms"`
	Ref              canonicalBuiltInRef `json:"ref"`
	Strategy         string              `json:"strategy"`
	SuspectThreshold int                 `json:"suspect_threshold"`
}

// CatalogSHA256 binds the public metadata and every execution parameter of
// the ordered catalog. It contains no Profile or user data.
func CatalogSHA256() string {
	entries := make([]canonicalCatalogEntry, len(catalog))
	for index, template := range catalog {
		entries[index] = canonicalCatalogEntry{
			BandwidthBytes:  template.policy.bandwidthBytes,
			CacheTTLSeconds: template.policy.cacheTTLSeconds,
			DescriptionKey:  template.DescriptionKey,
			DisplayNameKey:  template.DisplayNameKey,
			DisplayOrder:    template.DisplayOrder,
			IconKey:         template.IconKey,
			PathMode:        template.policy.pathMode.String(),
			ProbeTimeoutMS:  template.policy.probeTimeoutMS,
			Ref: canonicalBuiltInRef{
				ID:      template.Ref.ID,
				Version: template.Ref.Version,
			},
			Strategy:         canonicalRuntimeStrategy(template.policy.strategy),
			SuspectThreshold: template.policy.suspectThreshold,
		}
	}
	encoded, err := json.Marshal(entries)
	if err != nil {
		panic("policy catalog: canonical catalog encoding failed: " + err.Error())
	}
	digest := sha256.Sum256(encoded)
	return "sha256:" + hex.EncodeToString(digest[:])
}

func AvailablePaths(profile *model.Profile) []model.PathRef {
	paths := []model.PathRef{{Type: "direct"}}
	if profile == nil {
		return paths
	}
	groups := make(map[string]struct{}, len(profile.ProxyGroups))
	for _, group := range profile.ProxyGroups {
		groups[group.Name] = struct{}{}
	}
	groupNames := make([]string, 0, len(groups))
	for name := range groups {
		groupNames = append(groupNames, name)
	}
	sort.Strings(groupNames)
	for _, name := range groupNames {
		paths = append(paths, model.PathRef{Type: "proxy_group", Name: name})
	}
	nodes := make(map[string]struct{}, len(profile.Nodes))
	for _, node := range profile.Nodes {
		nodes[node.DisplayName] = struct{}{}
	}
	nodeNames := make([]string, 0, len(nodes))
	for name := range nodes {
		nodeNames = append(nodeNames, name)
	}
	sort.Strings(nodeNames)
	for _, name := range nodeNames {
		paths = append(paths, model.PathRef{Type: "node", Name: name})
	}
	return paths
}

func Resolve(
	profile *model.Profile,
	ref model.BuiltInPolicyRef,
	options ResolveOptions,
) (Resolution, error) {
	template, ok := templateByRef(ref)
	if !ok {
		return Resolution{}, fmt.Errorf("%w: %s@%d", ErrTemplateNotFound, ref.ID, ref.Version)
	}
	if err := validateProfile(profile); err != nil {
		return Resolution{}, err
	}
	paths := AvailablePaths(profile)
	selectedPaths, requiresSelection, issue, err := resolveTemplatePaths(
		paths,
		template.policy.pathMode,
		options.SelectedProxyPath,
	)
	if err != nil {
		return Resolution{}, err
	}
	if issue != nil {
		return Resolution{
			Template:                   template,
			Compatibility:              model.RoutingPolicyCompatibilityNeedsPathSelection,
			Issues:                     []model.RoutingPolicyIssue{*issue},
			RequiresProxyPathSelection: requiresSelection,
		}, nil
	}

	dynamicRulesEnabled := true
	builtIn := template.Ref
	bundle := model.RoutingPolicyBundle{
		ProfileID:           profile.ID,
		Mode:                model.RoutingPolicyModeBuiltIn,
		BuiltIn:             &builtIn,
		DynamicRulesEnabled: &dynamicRulesEnabled,
		RuntimePolicy: model.RuntimePolicy{
			ProfileID:        profile.ID,
			Enabled:          true,
			CandidatePaths:   append([]model.PathRef(nil), selectedPaths...),
			Strategy:         template.policy.strategy,
			LogLevel:         "error",
			CacheTTLSeconds:  template.policy.cacheTTLSeconds,
			SuspectThreshold: template.policy.suspectThreshold,
			ProbeTimeoutMS:   template.policy.probeTimeoutMS,
			ProbeExpected:    "auto",
			BandwidthBytes:   template.policy.bandwidthBytes,
		},
		ResolvedProfileContentSHA256: profile.ContentSHA256,
		Compatibility:                model.RoutingPolicyCompatibilityApplicable,
		MigrationState:               model.RoutingPolicyMigrationNotRequired,
	}
	hash, err := CanonicalPolicySHA256(bundle)
	if err != nil {
		return Resolution{}, err
	}
	bundle.PolicySHA256 = hash
	return Resolution{
		Template:      template,
		Compatibility: model.RoutingPolicyCompatibilityApplicable,
		Bundle:        &bundle,
		SelectedProxyPath: func() *model.PathRef {
			if options.SelectedProxyPath == nil {
				return nil
			}
			value := *options.SelectedProxyPath
			return &value
		}(),
	}, nil
}

func templateByRef(ref model.BuiltInPolicyRef) (Template, bool) {
	for _, template := range catalog {
		if template.Ref == ref {
			return template, true
		}
	}
	for _, template := range legacyCatalog {
		if template.Ref == ref {
			return template, true
		}
	}
	return Template{}, false
}

func validateProfile(profile *model.Profile) error {
	if profile == nil || strings.TrimSpace(profile.ID) != profile.ID || profile.ID == "" ||
		len(profile.ID) > maxProfileIDBytes ||
		!canonicalContentSHA256.MatchString(profile.ContentSHA256) {
		return ErrInvalidProfile
	}
	for _, path := range AvailablePaths(profile) {
		if !validPath(path) {
			return fmt.Errorf("%w: profile contains %#v", ErrInvalidPath, path)
		}
	}
	return nil
}

func resolveTemplatePaths(
	paths []model.PathRef,
	mode templatePathMode,
	selected *model.PathRef,
) ([]model.PathRef, bool, *model.RoutingPolicyIssue, error) {
	if mode == templatePathAll {
		if selected != nil {
			return nil, false, nil, fmt.Errorf("%w: template does not accept a proxy selection", ErrInvalidPath)
		}
		return append([]model.PathRef(nil), model.DefaultPolicyPaths(paths)...), false, nil, nil
	}
	nonDirect := make([]model.PathRef, 0, len(paths)-1)
	for _, path := range paths {
		if path.Type != "direct" {
			nonDirect = append(nonDirect, path)
		}
	}
	var proxy model.PathRef
	switch {
	case selected != nil:
		if selected.Type == "direct" || !containsPath(nonDirect, *selected) {
			return nil, false, nil, fmt.Errorf("%w: selected proxy %#v is unavailable", ErrInvalidPath, *selected)
		}
		proxy = *selected
	case len(nonDirect) == 1:
		proxy = nonDirect[0]
	case len(nonDirect) == 0:
		return nil, false, &model.RoutingPolicyIssue{
			Code:       "routing_policy.proxy_path_unavailable",
			MessageKey: "policy.issue.proxy_path_unavailable",
			Field:      "selected_proxy_path",
		}, nil
	default:
		return nil, true, &model.RoutingPolicyIssue{
			Code:       "routing_policy.proxy_path_required",
			MessageKey: "policy.issue.proxy_path_required",
			Field:      "selected_proxy_path",
		}, nil
	}
	direct := model.PathRef{Type: "direct"}
	if mode == templatePathProxyFirst {
		return []model.PathRef{proxy, direct}, false, nil, nil
	}
	return []model.PathRef{direct, proxy}, false, nil, nil
}

func containsPath(paths []model.PathRef, target model.PathRef) bool {
	for _, path := range paths {
		if path == target {
			return true
		}
	}
	return false
}

func validPath(path model.PathRef) bool {
	if strings.TrimSpace(path.Type) != path.Type || strings.TrimSpace(path.Name) != path.Name {
		return false
	}
	switch path.Type {
	case "direct":
		return path.Name == ""
	case "proxy_group", "node":
		return path.Name != "" && len(path.Name) <= 512
	default:
		return false
	}
}

type canonicalBuiltInRef struct {
	ID      string `json:"id"`
	Version uint32 `json:"version"`
}

type canonicalPath struct {
	Name string `json:"name,omitempty"`
	Type string `json:"type"`
}

type canonicalRuntimePolicy struct {
	BandwidthBytes   int64           `json:"bandwidth_bytes"`
	CacheTTLSeconds  int64           `json:"cache_ttl_seconds"`
	CandidatePaths   []canonicalPath `json:"candidate_paths"`
	Enabled          bool            `json:"enabled"`
	LogLevel         string          `json:"log_level"`
	ProbeExpected    string          `json:"probe_expected"`
	ProbeTimeoutMS   int             `json:"probe_timeout_ms"`
	Strategy         string          `json:"strategy"`
	SuspectThreshold int             `json:"suspect_threshold"`
}

type canonicalRoutingPolicy struct {
	BuiltIn             *canonicalBuiltInRef   `json:"built_in,omitempty"`
	DynamicRulesEnabled bool                   `json:"dynamic_rules_enabled"`
	Mode                string                 `json:"mode"`
	ProfileContentHash  string                 `json:"profile_content_sha256"`
	ProfileID           string                 `json:"profile_id"`
	RuntimePolicy       canonicalRuntimePolicy `json:"runtime_policy"`
}

// CanonicalPolicySHA256 is the only production writer for routing-policy
// hashes. It follows the protobuf mutation canonicalization vocabulary so
// Dart and Kotlin can independently verify fixtures without becoming writers.
func CanonicalPolicySHA256(bundle model.RoutingPolicyBundle) (string, error) {
	if bundle.DynamicRulesEnabled == nil {
		return "", errors.New("policy catalog: dynamic-rules presence is missing")
	}
	paths := make([]canonicalPath, len(bundle.RuntimePolicy.CandidatePaths))
	for index, path := range bundle.RuntimePolicy.CandidatePaths {
		pathType, err := canonicalPathType(path.Type)
		if err != nil {
			return "", err
		}
		paths[index] = canonicalPath{Name: path.Name, Type: pathType}
	}
	var builtIn *canonicalBuiltInRef
	if bundle.BuiltIn != nil {
		builtIn = &canonicalBuiltInRef{ID: bundle.BuiltIn.ID, Version: bundle.BuiltIn.Version}
	}
	canonical := canonicalRoutingPolicy{
		BuiltIn:             builtIn,
		DynamicRulesEnabled: *bundle.DynamicRulesEnabled,
		Mode:                canonicalRoutingPolicyMode(bundle.Mode),
		ProfileContentHash:  bundle.ResolvedProfileContentSHA256,
		ProfileID:           bundle.ProfileID,
		RuntimePolicy: canonicalRuntimePolicy{
			BandwidthBytes:   bundle.RuntimePolicy.BandwidthBytes,
			CacheTTLSeconds:  bundle.RuntimePolicy.CacheTTLSeconds,
			CandidatePaths:   paths,
			Enabled:          bundle.RuntimePolicy.Enabled,
			LogLevel:         canonicalRuntimeLogLevel(bundle.RuntimePolicy.LogLevel),
			ProbeExpected:    bundle.RuntimePolicy.ProbeExpected,
			ProbeTimeoutMS:   bundle.RuntimePolicy.ProbeTimeoutMS,
			Strategy:         canonicalRuntimeStrategy(bundle.RuntimePolicy.Strategy),
			SuspectThreshold: bundle.RuntimePolicy.SuspectThreshold,
		},
	}
	encoded, err := json.Marshal(canonical)
	if err != nil {
		return "", fmt.Errorf("policy catalog: encode canonical policy: %w", err)
	}
	digest := sha256.Sum256(encoded)
	return "sha256:" + hex.EncodeToString(digest[:]), nil
}

func canonicalRoutingPolicyMode(value model.RoutingPolicyMode) string {
	switch value {
	case model.RoutingPolicyModeBuiltIn:
		return "ROUTING_POLICY_MODE_BUILT_IN"
	case model.RoutingPolicyModeCustom:
		return "ROUTING_POLICY_MODE_CUSTOM"
	default:
		return "ROUTING_POLICY_MODE_UNSPECIFIED"
	}
}

func canonicalPathType(value string) (string, error) {
	switch value {
	case "direct":
		return "PATH_TYPE_DIRECT", nil
	case "proxy_group":
		return "PATH_TYPE_PROXY_GROUP", nil
	case "node":
		return "PATH_TYPE_NODE", nil
	default:
		return "", fmt.Errorf("%w: unsupported path type %q", ErrInvalidPath, value)
	}
}

func canonicalRuntimeStrategy(value string) string {
	switch value {
	case "balanced":
		return "RUNTIME_STRATEGY_BALANCED"
	case "manual_order":
		return "RUNTIME_STRATEGY_MANUAL_ORDER"
	case "latency_first":
		return "RUNTIME_STRATEGY_LATENCY_FIRST"
	case "bandwidth_first":
		return "RUNTIME_STRATEGY_BANDWIDTH_FIRST"
	case "sticky":
		return "RUNTIME_STRATEGY_STICKY"
	default:
		return "RUNTIME_STRATEGY_UNSPECIFIED"
	}
}

func canonicalRuntimeLogLevel(value string) string {
	switch value {
	case "error":
		return "RUNTIME_LOG_LEVEL_ERROR"
	case "info":
		return "RUNTIME_LOG_LEVEL_INFO"
	case "debug":
		return "RUNTIME_LOG_LEVEL_DEBUG"
	default:
		return "RUNTIME_LOG_LEVEL_UNSPECIFIED"
	}
}
