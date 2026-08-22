package routing

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

const (
	RouteColdTemplateSchemaVersion uint32 = 1
	MaxRouteColdTemplates                 = 256
	MaxRouteColdTemplateBytes             = 256 * 1024
)

var (
	ErrInvalidRouteColdTemplate = errors.New("adaptive routing: cold template is invalid")
	ErrRouteColdTemplateFence   = errors.New("adaptive routing: cold template fence mismatch")
)

type RouteColdTemplateReason string

const (
	RouteColdOriginalPreferred   RouteColdTemplateReason = "original_rule_preferred"
	RouteColdOriginalUnavailable RouteColdTemplateReason = "original_path_unavailable"
)

// RouteColdTemplate is a Core-issued cold decision shared by compatible actual
// rule bindings. It has no rule fingerprint, MATCH identity or target lease.
// Ordering is an output of the unified ranker, not recomputed by this model.
type RouteColdTemplate struct {
	SchemaVersion         uint32                  `json:"schema_version"`
	IdentitySHA256        string                  `json:"identity_sha256"`
	CatalogIdentitySHA256 string                  `json:"catalog_identity_sha256"`
	Profile               ProfileIdentity         `json:"profile"`
	GraphSHA256           string                  `json:"graph_sha256"`
	GraphGeneration       uint64                  `json:"graph_generation"`
	PolicySHA256          string                  `json:"policy_sha256"`
	NetworkContextID      string                  `json:"network_context_id"`
	NetworkGeneration     uint64                  `json:"network_generation"`
	DNSEpoch              uint64                  `json:"dns_epoch"`
	ScopeIdentitySHA256   string                  `json:"scope_identity_sha256"`
	ScopeEpoch            uint64                  `json:"scope_epoch"`
	OriginalPath          BoundPathRef            `json:"original_path"`
	OriginalEligible      bool                    `json:"original_eligible"`
	Candidates            []BoundPathRef          `json:"candidates"`
	ForbiddenPaths        []BoundPathRef          `json:"forbidden_paths"`
	OrderedCandidates     []BoundPathRef          `json:"ordered_candidates"`
	Secondary             *BoundPathRef           `json:"secondary,omitempty"`
	HedgeDelayMS          uint32                  `json:"hedge_delay_ms"`
	Generation            uint64                  `json:"generation"`
	ValidUntilUnixMS      int64                   `json:"valid_until_unix_ms"`
	ReasonCode            RouteColdTemplateReason `json:"reason_code"`
}

// RouteColdTemplateContext is supplied by Core's accepted current state. Shape
// validation does not establish that the catalog or a template was issued by
// that owner; trusted source acceptance and the issued registry remain gates.
type RouteColdTemplateContext struct {
	Graph         PathGraph
	Policy        CanonicalPolicySpec
	Catalog       RouteCatalog
	Network       NetworkContext
	LearningScope RoutePlanLearningScope
	NowUnixMS     int64
}

type RouteColdTemplateBuildInput struct {
	Context           RouteColdTemplateContext
	OriginalPath      BoundPathRef
	OriginalEligible  bool
	OrderedCandidates []BoundPathRef
	Secondary         *BoundPathRef
	HedgeDelayMS      uint32
	Generation        uint64
	ValidUntilUnixMS  int64
	ReasonCode        RouteColdTemplateReason
}

func BuildRouteColdTemplate(input RouteColdTemplateBuildInput) (RouteColdTemplate, error) {
	if len(input.OrderedCandidates) == 0 || len(input.OrderedCandidates) > MaxRoutePlanCandidates {
		return RouteColdTemplate{}, ErrInvalidRouteColdTemplate
	}
	ctx := input.Context
	graphHash, err := PathGraphSHA256(ctx.Graph)
	if err != nil {
		return RouteColdTemplate{}, err
	}
	policyHash, err := CanonicalPolicySHA256(ctx.Policy)
	if err != nil {
		return RouteColdTemplate{}, err
	}
	template := RouteColdTemplate{
		SchemaVersion: RouteColdTemplateSchemaVersion, CatalogIdentitySHA256: ctx.Catalog.IdentitySHA256,
		IdentitySHA256: "sha256:" + strings.Repeat("0", 64),
		Profile:        ctx.Graph.ProfileIdentity, GraphSHA256: graphHash, GraphGeneration: ctx.Graph.Generation,
		PolicySHA256: policyHash, NetworkContextID: ctx.Network.OpaqueID, NetworkGeneration: ctx.Network.Generation,
		DNSEpoch: ctx.Network.DNSEpoch, ScopeIdentitySHA256: ctx.LearningScope.IdentitySHA256, ScopeEpoch: ctx.LearningScope.Epoch,
		OriginalPath: input.OriginalPath, OriginalEligible: input.OriginalEligible,
		Candidates: cloneSlicePreservingNil(ctx.Policy.AllowedPaths), ForbiddenPaths: cloneSlicePreservingNil(ctx.Policy.ForbiddenPaths),
		OrderedCandidates: cloneSlicePreservingNil(input.OrderedCandidates), HedgeDelayMS: input.HedgeDelayMS,
		Generation: input.Generation, ValidUntilUnixMS: input.ValidUntilUnixMS, ReasonCode: input.ReasonCode,
	}
	if input.Secondary != nil {
		path := *input.Secondary
		template.Secondary = &path
	}
	if err := validateRouteColdTemplateShape(template); err != nil {
		return RouteColdTemplate{}, err
	}
	template.IdentitySHA256, err = routeColdTemplateContentSHA256(template)
	if err != nil {
		return RouteColdTemplate{}, err
	}
	if err := ValidateRouteColdTemplate(ctx, template); err != nil {
		return RouteColdTemplate{}, err
	}
	return template, nil
}

func ValidateRouteColdTemplate(ctx RouteColdTemplateContext, template RouteColdTemplate) error {
	if err := ValidateRouteCatalog(ctx.Graph, ctx.Catalog); err != nil {
		return err
	}
	if err := ValidateCanonicalPolicySpec(ctx.Graph, ctx.Policy); err != nil {
		return err
	}
	if _, err := CanonicalRouteColdTemplateBytes(template); err != nil {
		return err
	}
	graphHash, err := PathGraphSHA256(ctx.Graph)
	if err != nil {
		return err
	}
	policyHash, err := CanonicalPolicySHA256(ctx.Policy)
	if err != nil {
		return err
	}
	scopeHash, err := TargetEvidenceScopeSHA256(ctx.LearningScope.Scope)
	if err != nil {
		return err
	}
	if ctx.Policy.AdaptiveScope != AdaptiveScopeAllRules || !validNetworkContext(ctx.Network) ||
		ctx.Network.PolicySHA256 != policyHash || ctx.Network.ProfileContentSHA256 != ctx.Graph.ProfileIdentity.ContentSHA256 ||
		template.Profile != ctx.Graph.ProfileIdentity || template.GraphSHA256 != graphHash || template.GraphGeneration != ctx.Graph.Generation ||
		template.PolicySHA256 != policyHash || template.CatalogIdentitySHA256 != ctx.Catalog.IdentitySHA256 ||
		template.NetworkContextID != ctx.Network.OpaqueID || template.NetworkGeneration != ctx.Network.Generation ||
		template.DNSEpoch != ctx.Network.DNSEpoch || template.ScopeIdentitySHA256 != scopeHash ||
		ctx.LearningScope.IdentitySHA256 != scopeHash || template.ScopeEpoch != ctx.LearningScope.Epoch ||
		ctx.LearningScope.Scope.Profile != template.Profile || ctx.LearningScope.Scope.PathGraphSHA256 != graphHash ||
		ctx.LearningScope.Scope.PolicySHA256 != policyHash || ctx.LearningScope.Scope.ConfigurationRevision != ctx.Catalog.Source.ConfigurationRevision ||
		ctx.LearningScope.Scope.NetworkContextID != template.NetworkContextID ||
		ctx.LearningScope.Scope.DNSContextID != RoutePlanDNSContextID(template.NetworkContextID, template.DNSEpoch) {
		return fmt.Errorf("%w: accepted context differs", ErrRouteColdTemplateFence)
	}
	if ctx.NowUnixMS <= 0 || template.ValidUntilUnixMS <= ctx.NowUnixMS ||
		template.ValidUntilUnixMS > saturatedAddInt64(ctx.NowUnixMS, int64(ctx.Policy.PlanTTLSeconds)*1000) {
		return fmt.Errorf("%w: validity is outside the policy window", ErrRouteColdTemplateFence)
	}
	// A cold template cannot turn an imported preference into new permission or
	// bypass explicit policy exclusions. Flow-level locks are checked at binding.
	if !slices.Equal(template.Candidates, ctx.Policy.AllowedPaths) || !slices.Equal(template.ForbiddenPaths, ctx.Policy.ForbiddenPaths) ||
		!graphContainsPath(ctx.Graph, template.OriginalPath) {
		return fmt.Errorf("%w: candidate or original path differs", ErrRouteColdTemplateFence)
	}
	// Rank may calibrate delay from the eligible primary's latency. Core must
	// issue that exact Rank output; this model bounds it without assuming the
	// calibrated result always equals the policy's baseline delay.
	if template.Secondary != nil && (!ctx.Policy.FallbackPermissions.AllowHedge || ctx.Policy.MaxParallelAttempts < 2) {
		return fmt.Errorf("%w: hedge is outside policy", ErrRouteColdTemplateFence)
	}
	foundOriginal := false
	for _, rule := range ctx.Catalog.Rules {
		if routeCatalogRuleBindable(rule) && *rule.OriginalPath == template.OriginalPath {
			foundOriginal = true
			break
		}
	}
	if !foundOriginal {
		return fmt.Errorf("%w: original has no usable catalog binding", ErrRouteColdTemplateFence)
	}
	return nil
}

func CanonicalRouteColdTemplateBytes(template RouteColdTemplate) ([]byte, error) {
	if err := validateRouteColdTemplateShape(template); err != nil {
		return nil, err
	}
	expected, err := routeColdTemplateContentSHA256(template)
	if err != nil {
		return nil, err
	}
	if template.IdentitySHA256 != expected {
		return nil, fmt.Errorf("%w: template content differs", ErrRouteColdTemplateFence)
	}
	encoded, err := json.Marshal(template)
	if err != nil {
		return nil, err
	}
	if len(encoded) > MaxRouteColdTemplateBytes {
		return nil, fmt.Errorf("%w: encoded size exceeds limit", ErrInvalidRouteColdTemplate)
	}
	return encoded, nil
}

func ParseCanonicalRouteColdTemplate(encoded []byte) (RouteColdTemplate, error) {
	var template RouteColdTemplate
	if err := decodeRouteCatalogJSON(encoded, MaxRouteColdTemplateBytes, &template); err != nil {
		return RouteColdTemplate{}, fmt.Errorf("%w: %v", ErrInvalidRouteColdTemplate, err)
	}
	canonical, err := CanonicalRouteColdTemplateBytes(template)
	if err != nil {
		return RouteColdTemplate{}, err
	}
	if !bytes.Equal(encoded, canonical) {
		return RouteColdTemplate{}, fmt.Errorf("%w: noncanonical JSON", ErrInvalidRouteColdTemplate)
	}
	return template, nil
}

func validateRouteColdTemplateShape(template RouteColdTemplate) error {
	if template.SchemaVersion != RouteColdTemplateSchemaVersion || !validSHA256(template.IdentitySHA256) ||
		!validSHA256(template.CatalogIdentitySHA256) || !validProfileIdentity(template.Profile.ID, template.Profile.ContentSHA256) ||
		!validRouteCatalogText(template.Profile.ID) || !validSHA256(template.GraphSHA256) || !validSHA256(template.PolicySHA256) ||
		!validOpaqueContextID(template.NetworkContextID) || template.NetworkGeneration == 0 ||
		!validSHA256(template.ScopeIdentitySHA256) || template.ScopeEpoch == 0 || template.Generation == 0 ||
		template.ValidUntilUnixMS <= 0 || !validRouteCatalogPath(template.OriginalPath, template.Profile, template.GraphGeneration) {
		return ErrInvalidRouteColdTemplate
	}
	if template.Candidates == nil || len(template.Candidates) == 0 || len(template.Candidates) > MaxPolicyPaths ||
		template.ForbiddenPaths == nil || len(template.ForbiddenPaths) > MaxPolicyPaths ||
		len(template.OrderedCandidates) == 0 || len(template.OrderedCandidates) > MaxRoutePlanCandidates {
		return fmt.Errorf("%w: candidate capacity is outside bounds", ErrInvalidRouteColdTemplate)
	}
	allowed := make(map[BoundPathRef]bool, len(template.Candidates))
	for _, paths := range [][]BoundPathRef{template.Candidates, template.ForbiddenPaths} {
		for i, path := range paths {
			if !validRouteCatalogPath(path, template.Profile, template.GraphGeneration) ||
				(i > 0 && boundPathKey(paths[i-1]) >= boundPathKey(path)) {
				return fmt.Errorf("%w: candidate fence or order is invalid", ErrInvalidRouteColdTemplate)
			}
		}
	}
	for _, path := range template.Candidates {
		allowed[path] = true
	}
	for _, path := range template.ForbiddenPaths {
		if allowed[path] {
			return fmt.Errorf("%w: candidate is forbidden", ErrRouteColdTemplateFence)
		}
	}
	seen := make(map[BoundPathRef]bool, len(template.OrderedCandidates))
	for _, path := range template.OrderedCandidates {
		if !allowed[path] || seen[path] {
			return fmt.Errorf("%w: ordered candidate is duplicate or unapproved", ErrRouteColdTemplateFence)
		}
		seen[path] = true
	}
	if template.OriginalEligible {
		if template.OrderedCandidates[0] != template.OriginalPath || template.ReasonCode != RouteColdOriginalPreferred {
			return fmt.Errorf("%w: eligible original must be preferred", ErrRouteColdTemplateFence)
		}
	} else if seen[template.OriginalPath] || template.ReasonCode != RouteColdOriginalUnavailable {
		return fmt.Errorf("%w: ineligible original cannot be attempted", ErrRouteColdTemplateFence)
	}
	if template.Secondary == nil {
		if template.HedgeDelayMS != 0 {
			return fmt.Errorf("%w: missing hedge candidate", ErrInvalidRouteColdTemplate)
		}
	} else if len(template.OrderedCandidates) < 2 || *template.Secondary != template.OrderedCandidates[1] || template.HedgeDelayMS > MaxPolicyProbeTimeoutMS {
		return fmt.Errorf("%w: secondary differs from ordered decision", ErrRouteColdTemplateFence)
	}
	return nil
}

func routeColdTemplateContentSHA256(template RouteColdTemplate) (string, error) {
	template.IdentitySHA256 = ""
	return routeCatalogDigest("netpilot/route-cold-template/v1", template)
}

func routeCatalogRuleBindable(rule RouteCatalogRule) bool {
	if rule.Disposition != RouteCatalogRoute || rule.Disabled || rule.OriginalPath == nil {
		return false
	}
	for _, dep := range rule.Dependencies {
		if !dep.Available {
			return false
		}
	}
	return true
}
