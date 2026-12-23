package routing

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	RouteCatalogSchemaVersion   uint32 = 1
	MaxRouteCatalogRules               = 9_216 // Includes compiled rules in addition to the user profile.
	MaxRouteCatalogBindings            = 32_768
	MaxRouteCatalogDependencies        = 64
	MaxRouteCatalogBytes               = 8 * 1024 * 1024
)

var (
	ErrInvalidRouteCatalog  = errors.New("adaptive routing: route catalog is invalid")
	ErrRouteCatalogFence    = errors.New("adaptive routing: route catalog fence mismatch")
	ErrRouteCatalogCapacity = errors.New("adaptive routing: route catalog capacity exceeded")
)

// RouteCatalogSource identifies a publication, not an offline copy of every
// predicate. RuleRevision and ProxyRevision include native publication versions
// (including providers). Their hashes alone do not attest a trusted source.
// Host/Core must independently accept the actual owner and loaded artifact.
type RouteCatalogSource struct {
	Profile               ProfileIdentity `json:"profile"`
	ConfigurationRevision string          `json:"configuration_revision"`
	OwnerEpoch            string          `json:"owner_epoch"`
	ArtifactSHA256        string          `json:"artifact_sha256"`
	RuleRevision          string          `json:"rule_revision"`
	ProxyRevision         string          `json:"proxy_revision"`
	NativeEpoch           uint64          `json:"native_epoch"`
}

type RouteCatalogDependencyKind string

const (
	RouteDependencyRuleProvider  RouteCatalogDependencyKind = "rule_provider"
	RouteDependencyProxyProvider RouteCatalogDependencyKind = "proxy_provider"
	RouteDependencyProxyGroup    RouteCatalogDependencyKind = "proxy_group"
)

type RouteCatalogDependency struct {
	Kind      RouteCatalogDependencyKind `json:"kind"`
	Name      string                     `json:"name"`
	Available bool                       `json:"available"`
	Revision  string                     `json:"revision"`
}

type RouteCatalogDisposition string

const (
	RouteCatalogRoute       RouteCatalogDisposition = "route"
	RouteCatalogReject      RouteCatalogDisposition = "reject"
	RouteCatalogManaged     RouteCatalogDisposition = "managed"
	RouteCatalogUnavailable RouteCatalogDisposition = "unavailable"
	RouteCatalogUnknown     RouteCatalogDisposition = "unknown"
)

// RouteCatalogRule describes an actual native rule binding. For SUB-RULE this
// is the outer rule plus each reachable actual adapter, not a fabricated leaf
// fingerprint. A group is a route root; this grants no access to its members.
// The executor must still preserve a selected REJECT/control adapter at match.
type RouteCatalogRule struct {
	RuleSpace       string                   `json:"rule_space"`
	RuleIndex       uint32                   `json:"rule_index"`
	RuleFingerprint string                   `json:"rule_fingerprint"`
	ResolutionKind  RuleResolutionKind       `json:"resolution_kind"`
	ActualAdapter   string                   `json:"actual_adapter"`
	OriginalPath    *BoundPathRef            `json:"original_path,omitempty"`
	Disposition     RouteCatalogDisposition  `json:"disposition"`
	Disabled        bool                     `json:"disabled"`
	Dependencies    []RouteCatalogDependency `json:"dependencies"`
}

type RouteCatalog struct {
	SchemaVersion  uint32             `json:"schema_version"`
	Source         RouteCatalogSource `json:"source"`
	IdentitySHA256 string             `json:"identity_sha256"`
	Rules          []RouteCatalogRule `json:"rules"`
	// A native rule object may have no output binding (for example an empty
	// SUB-RULE). This count comes from capture, not a count of exported rows.
	RuleObjectCount  uint32 `json:"rule_object_count"`
	Complete         bool   `json:"complete"`
	OmittedRuleCount uint32 `json:"omitted_rule_count"`
}

type RouteCatalogBuildInput struct {
	Graph            PathGraph
	Source           RouteCatalogSource
	Rules            []RouteCatalogRule
	RuleObjectCount  uint32
	Complete         bool
	OmittedRuleCount uint32
}

func RouteCatalogSourceSHA256(source RouteCatalogSource) (string, error) {
	if err := ValidateRouteCatalogSource(source); err != nil {
		return "", err
	}
	return routeCatalogDigest("netpilot/route-catalog-source/v1", source)
}

func ValidateRouteCatalogSource(source RouteCatalogSource) error {
	if !validProfileIdentity(source.Profile.ID, source.Profile.ContentSHA256) ||
		!validRouteCatalogText(source.Profile.ID) || !validSHA256(source.ConfigurationRevision) ||
		!validSHA256(source.ArtifactSHA256) || !validSHA256(source.RuleRevision) ||
		!validSHA256(source.ProxyRevision) || source.NativeEpoch == 0 || !validRouteCatalogOwner(source.OwnerEpoch) {
		return fmt.Errorf("%w: source identity or publication is invalid", ErrInvalidRouteCatalog)
	}
	return nil
}

func BuildRouteCatalog(input RouteCatalogBuildInput) (RouteCatalog, error) {
	if len(input.Rules) > MaxRouteCatalogBindings {
		return RouteCatalog{}, ErrRouteCatalogCapacity
	}
	for _, rule := range input.Rules {
		if len(rule.Dependencies) > MaxRouteCatalogDependencies {
			return RouteCatalog{}, ErrRouteCatalogCapacity
		}
	}
	catalog := RouteCatalog{SchemaVersion: RouteCatalogSchemaVersion, Source: input.Source,
		IdentitySHA256: "sha256:" + strings.Repeat("0", 64), Rules: cloneRouteCatalogRules(input.Rules),
		RuleObjectCount: input.RuleObjectCount, Complete: input.Complete, OmittedRuleCount: input.OmittedRuleCount}
	for i := range catalog.Rules {
		sort.Slice(catalog.Rules[i].Dependencies, func(a, b int) bool {
			return routeCatalogDependencyKey(catalog.Rules[i].Dependencies[a]) < routeCatalogDependencyKey(catalog.Rules[i].Dependencies[b])
		})
	}
	sort.Slice(catalog.Rules, func(i, j int) bool { return routeCatalogRuleLess(catalog.Rules[i], catalog.Rules[j]) })
	if err := validateRouteCatalogShape(catalog); err != nil {
		return RouteCatalog{}, err
	}
	var err error
	catalog.IdentitySHA256, err = routeCatalogContentSHA256(catalog)
	if err != nil {
		return RouteCatalog{}, err
	}
	if err = ValidateRouteCatalog(input.Graph, catalog); err != nil {
		return RouteCatalog{}, err
	}
	return catalog, nil
}

func ValidateRouteCatalog(graph PathGraph, catalog RouteCatalog) error {
	if err := validatePathGraph(graph); err != nil {
		return err
	}
	if _, err := CanonicalRouteCatalogBytes(catalog); err != nil {
		return err
	}
	if graph.ProfileIdentity != catalog.Source.Profile {
		return ErrRouteCatalogFence
	}
	for _, rule := range catalog.Rules {
		if rule.OriginalPath != nil {
			if err := validateBoundPath(graph, *rule.OriginalPath); err != nil {
				return err
			}
			if !graphContainsPath(graph, *rule.OriginalPath) {
				return fmt.Errorf("%w: original path is outside graph", ErrRouteCatalogFence)
			}
		}
	}
	return nil
}

func CanonicalRouteCatalogBytes(catalog RouteCatalog) ([]byte, error) {
	if err := validateRouteCatalogShape(catalog); err != nil {
		return nil, err
	}
	expected, err := routeCatalogContentSHA256(catalog)
	if err != nil {
		return nil, err
	}
	if expected != catalog.IdentitySHA256 {
		return nil, fmt.Errorf("%w: content differs", ErrRouteCatalogFence)
	}
	encoded, err := json.Marshal(catalog)
	if err != nil {
		return nil, fmt.Errorf("%w: encode: %v", ErrInvalidRouteCatalog, err)
	}
	if len(encoded) > MaxRouteCatalogBytes {
		return nil, ErrRouteCatalogCapacity
	}
	return encoded, nil
}

// ParseCanonicalRouteCatalog checks structure and canonical bytes only. The
// caller must validate against its accepted graph and native/Host source.
func ParseCanonicalRouteCatalog(encoded []byte) (RouteCatalog, error) {
	var catalog RouteCatalog
	if err := decodeRouteCatalogJSON(encoded, MaxRouteCatalogBytes, &catalog); err != nil {
		return RouteCatalog{}, err
	}
	canonical, err := CanonicalRouteCatalogBytes(catalog)
	if err != nil {
		return RouteCatalog{}, err
	}
	if !bytes.Equal(encoded, canonical) {
		return RouteCatalog{}, fmt.Errorf("%w: noncanonical JSON", ErrInvalidRouteCatalog)
	}
	return catalog, nil
}

func validateRouteCatalogShape(catalog RouteCatalog) error {
	if catalog.SchemaVersion != RouteCatalogSchemaVersion || !validSHA256(catalog.IdentitySHA256) {
		return ErrInvalidRouteCatalog
	}
	if err := ValidateRouteCatalogSource(catalog.Source); err != nil {
		return err
	}
	if catalog.Rules == nil || len(catalog.Rules) > MaxRouteCatalogBindings || catalog.RuleObjectCount > MaxRouteCatalogRules {
		return ErrRouteCatalogCapacity
	}
	if catalog.Complete && catalog.OmittedRuleCount != 0 || !catalog.Complete && catalog.OmittedRuleCount == 0 {
		return fmt.Errorf("%w: coverage must explicitly account for omitted bindings", ErrInvalidRouteCatalog)
	}
	bindings := make(map[string]RouteCatalogRule, len(catalog.Rules))
	ruleObjects := 0
	for i, rule := range catalog.Rules {
		if i > 0 && !routeCatalogRuleLess(catalog.Rules[i-1], rule) {
			return fmt.Errorf("%w: duplicate or unordered rule binding", ErrInvalidRouteCatalog)
		}
		if i == 0 || catalog.Rules[i-1].RuleSpace != rule.RuleSpace || catalog.Rules[i-1].RuleIndex != rule.RuleIndex {
			ruleObjects++
			if ruleObjects > MaxRouteCatalogRules {
				return ErrRouteCatalogCapacity
			}
		}
		if !validRouteCatalogSpace(rule.RuleSpace) || !validSHA256(rule.RuleFingerprint) || !validRouteCatalogText(rule.ActualAdapter) ||
			(rule.ResolutionKind != RuleResolutionConcreteRule && rule.ResolutionKind != RuleResolutionProfileFallback) {
			return fmt.Errorf("%w: actual rule identity is invalid", ErrInvalidRouteCatalog)
		}
		switch rule.Disposition {
		case RouteCatalogRoute:
			path := rule.OriginalPath
			if path == nil || !validRouteCatalogPath(*path, catalog.Source.Profile, path.GraphGeneration) ||
				routeCatalogAdapter(*path) != rule.ActualAdapter || routeCatalogControlAdapter(rule.ActualAdapter) {
				return fmt.Errorf("%w: routable binding requires an exact original path", ErrRouteCatalogFence)
			}
		case RouteCatalogReject, RouteCatalogManaged, RouteCatalogUnavailable, RouteCatalogUnknown:
			if rule.OriginalPath != nil {
				return fmt.Errorf("%w: non-routable adapter cannot grant a graph path", ErrRouteCatalogFence)
			}
		default:
			return ErrInvalidRouteCatalog
		}
		if rule.Dependencies == nil || len(rule.Dependencies) > MaxRouteCatalogDependencies {
			return ErrRouteCatalogCapacity
		}
		key := rule.RuleSpace + "\x00" + rule.RuleFingerprint
		if previous, exists := bindings[key]; exists {
			samePath := previous.OriginalPath == nil && rule.OriginalPath == nil || previous.OriginalPath != nil && rule.OriginalPath != nil && *previous.OriginalPath == *rule.OriginalPath
			if !samePath || previous.ActualAdapter != rule.ActualAdapter || previous.ResolutionKind != rule.ResolutionKind ||
				previous.Disposition != rule.Disposition || !slices.Equal(previous.Dependencies, rule.Dependencies) {
				return fmt.Errorf("%w: repeated fingerprint has conflicting binding facts", ErrRouteCatalogFence)
			}
		} else {
			bindings[key] = rule
		}
		for j, dep := range rule.Dependencies {
			if (dep.Kind != RouteDependencyRuleProvider && dep.Kind != RouteDependencyProxyProvider && dep.Kind != RouteDependencyProxyGroup) ||
				!validRouteCatalogText(dep.Name) || (dep.Available && !validSHA256(dep.Revision)) || (!dep.Available && dep.Revision != "") ||
				(j > 0 && routeCatalogDependencyKey(rule.Dependencies[j-1]) >= routeCatalogDependencyKey(dep)) {
				return fmt.Errorf("%w: dependency identity, availability or order is invalid", ErrInvalidRouteCatalog)
			}
		}
	}
	if uint32(ruleObjects) > catalog.RuleObjectCount {
		return fmt.Errorf("%w: binding rows exceed native rule object count", ErrInvalidRouteCatalog)
	}
	return nil
}

func validRouteCatalogOwner(value string) bool {
	parts := strings.Split(value, ":")
	if len(parts) != 3 || parts[0] != "rm1" || len(parts[1]) != 32 || parts[1] != strings.ToLower(parts[1]) || parts[1] == strings.Repeat("0", 32) {
		return false
	}
	if _, err := hex.DecodeString(parts[1]); err != nil {
		return false
	}
	epoch, err := strconv.ParseUint(parts[2], 10, 63)
	return err == nil && epoch > 0 && strconv.FormatUint(epoch, 10) == parts[2]
}

func validRouteCatalogText(value string) bool {
	return value != "" && len(value) <= MaxPathNameBytes && value == strings.TrimSpace(value) && utf8.ValidString(value) &&
		strings.IndexFunc(value, unicode.IsControl) < 0
}

func validRouteCatalogSpace(value string) bool {
	return value == "main" || strings.HasPrefix(value, "sub:") && validRouteCatalogText(value) && validRouteCatalogText(strings.TrimPrefix(value, "sub:"))
}

func validRouteCatalogPath(path BoundPathRef, profile ProfileIdentity, generation uint64) bool {
	return generation > 0 && path.GraphGeneration == generation && path.ProfileID == profile.ID &&
		path.ProfileContentSHA256 == profile.ContentSHA256 && validPathTypeAndName(path.Type, path.Name) &&
		(path.Type == PathTypeDirect || path.Name != "DIRECT" && validRouteCatalogText(path.Name) && !routeCatalogControlAdapter(path.Name))
}

func routeCatalogControlAdapter(name string) bool {
	switch name {
	case "REJECT", "REJECT-DROP", "PASS", "COMPATIBLE":
		return true
	default:
		return false
	}
}

func routeCatalogAdapter(path BoundPathRef) string {
	if path.Type == PathTypeDirect {
		return "DIRECT"
	}
	return path.Name
}

func routeCatalogDependencyKey(value RouteCatalogDependency) string {
	return string(value.Kind) + "\x00" + value.Name
}

func routeCatalogRuleLess(a, b RouteCatalogRule) bool {
	if a.RuleSpace != b.RuleSpace {
		return a.RuleSpace < b.RuleSpace
	}
	if a.RuleIndex != b.RuleIndex {
		return a.RuleIndex < b.RuleIndex
	}
	if a.RuleFingerprint != b.RuleFingerprint {
		return a.RuleFingerprint < b.RuleFingerprint
	}
	return a.ActualAdapter < b.ActualAdapter
}

// CloneRouteCatalog detaches the retained rule and dependency graph without
// decoding the complete catalog on every plan read.
func CloneRouteCatalog(value RouteCatalog) RouteCatalog {
	value.Rules = cloneRouteCatalogRules(value.Rules)
	return value
}

func cloneRouteCatalogRules(rules []RouteCatalogRule) []RouteCatalogRule {
	result := cloneSlicePreservingNil(rules)
	for i := range result {
		result[i].Dependencies = cloneSlicePreservingNil(result[i].Dependencies)
		if result[i].OriginalPath != nil {
			path := *result[i].OriginalPath
			result[i].OriginalPath = &path
		}
	}
	return result
}

func routeCatalogContentSHA256(catalog RouteCatalog) (string, error) {
	catalog.IdentitySHA256 = ""
	return routeCatalogDigest("netpilot/route-catalog/v1", catalog)
}

func routeCatalogDigest(namespace string, value any) (string, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	digest := sha256.New()
	_, _ = digest.Write([]byte(namespace + "\x00"))
	_, _ = digest.Write(encoded)
	return "sha256:" + hex.EncodeToString(digest.Sum(nil)), nil
}

func decodeRouteCatalogJSON(encoded []byte, limit int, value any) error {
	if len(encoded) == 0 || len(encoded) > limit {
		return ErrRouteCatalogCapacity
	}
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(value); err != nil {
		return fmt.Errorf("%w: decode: %v", ErrInvalidRouteCatalog, err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		return fmt.Errorf("%w: trailing JSON", ErrInvalidRouteCatalog)
	}
	return nil
}
