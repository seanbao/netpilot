package routing

import (
	"bytes"
	"encoding/json"
	"fmt"
)

const (
	MaxRouteObservedBindings     = 1_024
	MaxRouteObservedBindingBytes = 8 * 1024
)

// RouteTemplateBinding carries the actual match alongside an independently
// issued cold template. RuleIndex, when provided by the native match loop,
// disambiguates repeated rows without making their positions stable identities.
type RouteTemplateBinding struct {
	TemplateIdentitySHA256 string       `json:"template_identity_sha256"`
	CatalogIdentitySHA256  string       `json:"catalog_identity_sha256"`
	RuleSpace              string       `json:"rule_space"`
	RuleIndex              *uint32      `json:"rule_index,omitempty"`
	RuleFingerprint        string       `json:"rule_fingerprint"`
	OriginalPath           BoundPathRef `json:"original_path"`
}

// ValidateRouteTemplateBinding joins a catalog match to the Core's resolved
// constraint. It cannot replace source acceptance, issuance, selected-adapter
// checks or local-service/flow capability checks at execution time.
func ValidateRouteTemplateBinding(ctx RouteColdTemplateContext, template RouteColdTemplate,
	constraint RuleConstraint, binding RouteTemplateBinding) error {
	if err := ValidateRouteColdTemplate(ctx, template); err != nil {
		return err
	}
	if err := ValidateRuleConstraint(ctx.Graph, ctx.Policy, constraint); err != nil {
		return err
	}
	if binding.TemplateIdentitySHA256 != template.IdentitySHA256 || binding.CatalogIdentitySHA256 != ctx.Catalog.IdentitySHA256 ||
		!validRouteCatalogSpace(binding.RuleSpace) || !validSHA256(binding.RuleFingerprint) || binding.OriginalPath != template.OriginalPath ||
		constraint.MatchedRuleFingerprint != binding.RuleFingerprint || constraint.OriginalPath != binding.OriginalPath ||
		constraint.Class == RuleConstraintFixed ||
		(constraint.Source != RuleConstraintSourceImportedRule && constraint.Source != RuleConstraintSourceProfileFallback) {
		return fmt.Errorf("%w: rule identity or Core constraint differs", ErrRouteColdTemplateFence)
	}
	// Selected-rule subsets use their own scoped decisions. They cannot borrow
	// an ordinary template even when one particular attempt happens to overlap.
	if !sameBoundPathCollection(constraint.AllowedPaths, template.Candidates) || len(constraint.ForbiddenPaths) != 0 {
		return fmt.Errorf("%w: rule candidates differ from ordinary template", ErrRouteColdTemplateFence)
	}
	if binding.RuleIndex == nil {
		seen, disabled := false, false
		for _, rule := range ctx.Catalog.Rules {
			if rule.RuleSpace != binding.RuleSpace || rule.RuleFingerprint != binding.RuleFingerprint {
				continue
			}
			if seen && disabled != rule.Disabled {
				return fmt.Errorf("%w: repeated rule needs its actual position", ErrRouteCatalogFence)
			}
			seen, disabled = true, rule.Disabled
		}
	}
	for _, rule := range ctx.Catalog.Rules {
		if rule.RuleSpace != binding.RuleSpace || rule.RuleFingerprint != binding.RuleFingerprint ||
			(binding.RuleIndex != nil && rule.RuleIndex != *binding.RuleIndex) || !routeCatalogRuleBindable(rule) ||
			*rule.OriginalPath != binding.OriginalPath {
			continue
		}
		if rule.ResolutionKind == RuleResolutionConcreteRule && constraint.Source == RuleConstraintSourceImportedRule ||
			rule.ResolutionKind == RuleResolutionProfileFallback && constraint.Source == RuleConstraintSourceProfileFallback {
			return nil
		}
	}
	return fmt.Errorf("%w: actual rule binding is absent or unavailable", ErrRouteCatalogFence)
}

// RouteObservedBinding is retained only after Core admission of an actually
// observed rule/target pair. Scope and lease epochs prevent a clear, network
// change or re-admission from reviving an earlier pair. It is not a producer
// receipt: an original cold receipt must retain target_epoch=0.
type RouteObservedBinding struct {
	CatalogIdentitySHA256 string         `json:"catalog_identity_sha256"`
	RuleSpace             string         `json:"rule_space"`
	RuleIndex             *uint32        `json:"rule_index,omitempty"`
	RuleFingerprint       string         `json:"rule_fingerprint"`
	OriginalPath          BoundPathRef   `json:"original_path"`
	ScopeIdentitySHA256   string         `json:"scope_identity_sha256"`
	ScopeEpoch            uint64         `json:"scope_epoch"`
	TargetIdentity        TargetIdentity `json:"target_identity"`
	TargetEpoch           uint64         `json:"target_epoch"`
}

type RouteObservedBindingValidationInput struct {
	Context     RouteColdTemplateContext
	Template    RouteColdTemplate
	Constraint  RuleConstraint
	Binding     RouteObservedBinding
	TargetLease RoutePlanTargetBinding
}

func ValidateRouteObservedBinding(input RouteObservedBindingValidationInput) error {
	binding := input.Binding
	if err := validateRouteObservedBindingShape(binding); err != nil {
		return err
	}
	if binding.ScopeIdentitySHA256 != input.Context.LearningScope.IdentitySHA256 || binding.ScopeEpoch != input.Context.LearningScope.Epoch ||
		binding.TargetIdentity != input.TargetLease.Identity || binding.TargetEpoch != input.TargetLease.Epoch {
		return fmt.Errorf("%w: observed scope or current target lease differs", ErrRouteColdTemplateFence)
	}
	return ValidateRouteTemplateBinding(input.Context, input.Template, input.Constraint, RouteTemplateBinding{
		TemplateIdentitySHA256: input.Template.IdentitySHA256, CatalogIdentitySHA256: binding.CatalogIdentitySHA256,
		RuleSpace: binding.RuleSpace, RuleIndex: binding.RuleIndex, RuleFingerprint: binding.RuleFingerprint, OriginalPath: binding.OriginalPath,
	})
}

// RouteObservedBindingSHA256 is a sparse registry key, never a route-plan or
// template identity. No API here expands catalogs across all target leases.
func RouteObservedBindingSHA256(binding RouteObservedBinding) (string, error) {
	if err := validateRouteObservedBindingShape(binding); err != nil {
		return "", err
	}
	return routeCatalogDigest("netpilot/route-observed-binding/v1", binding)
}

func CanonicalRouteObservedBindingBytes(binding RouteObservedBinding) ([]byte, error) {
	if err := validateRouteObservedBindingShape(binding); err != nil {
		return nil, err
	}
	return json.Marshal(binding)
}

func ParseCanonicalRouteObservedBinding(encoded []byte) (RouteObservedBinding, error) {
	var binding RouteObservedBinding
	if err := decodeRouteCatalogJSON(encoded, MaxRouteObservedBindingBytes, &binding); err != nil {
		return RouteObservedBinding{}, err
	}
	canonical, err := CanonicalRouteObservedBindingBytes(binding)
	if err != nil {
		return RouteObservedBinding{}, err
	}
	if !bytes.Equal(encoded, canonical) {
		return RouteObservedBinding{}, fmt.Errorf("%w: noncanonical observed binding", ErrInvalidRouteCatalog)
	}
	return binding, nil
}

func validateRouteObservedBindingShape(binding RouteObservedBinding) error {
	profile := ProfileIdentity{ID: binding.OriginalPath.ProfileID, ContentSHA256: binding.OriginalPath.ProfileContentSHA256}
	if !validSHA256(binding.CatalogIdentitySHA256) || !validRouteCatalogSpace(binding.RuleSpace) ||
		!validSHA256(binding.RuleFingerprint) || !validSHA256(binding.ScopeIdentitySHA256) || binding.ScopeEpoch == 0 ||
		binding.TargetEpoch == 0 || !validProfileIdentity(profile.ID, profile.ContentSHA256) || !validRouteCatalogText(profile.ID) ||
		!validRouteCatalogPath(binding.OriginalPath, profile, binding.OriginalPath.GraphGeneration) {
		return fmt.Errorf("%w: observed binding identity is invalid", ErrInvalidRouteCatalog)
	}
	return ValidateTargetIdentity(binding.TargetIdentity)
}
