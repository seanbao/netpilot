package appservice

import (
	"context"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

// This read supplies the actual current occurrence reference for a rule
// review. Displayed facts are not a first-match receipt or execution permission.
type EnhancementRuleChoicesRequest struct {
	ProfileID                     string
	ExpectedStateVersion          model.StateVersion
	ExpectedConfigurationRevision string
	CatalogIdentitySHA256         string
	Offset                        uint32
	Limit                         uint32
}

type EnhancementRuleChoice struct {
	BindingOrdinal  uint32
	RuleSpace       string
	RuleIndex       uint32
	RuleFingerprint string
	Kind            string
	Value           string
	DescriptorKnown bool
	OriginalAdapter string
	AdapterKind     string
	AdapterIsGroup  bool
	Disposition     routing.RouteCatalogDisposition
	Disabled        bool
}

type EnhancementRuleChoicesResult struct {
	ProfileID             string
	SourceStateVersion    model.StateVersion
	ConfigurationRevision string
	CatalogIdentitySHA256 string
	TotalBindings         uint32
	NextOffset            uint32
	Choices               []EnhancementRuleChoice
}

func (s *Service) ReadEnhancementRuleChoices(ctx context.Context, req EnhancementRuleChoicesRequest) (EnhancementRuleChoicesResult, error) {
	var zero EnhancementRuleChoicesResult
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	if !runtimeCatalogBoundedText(req.ProfileID, 256) || req.ExpectedStateVersion.ValidateCommitted() != nil ||
		!validConfigurationRevision(req.ExpectedConfigurationRevision) || !validConfigurationRevision(req.CatalogIdentitySHA256) ||
		req.Limit < 1 || req.Limit > 128 || req.Offset > routing.MaxRouteCatalogBindings {
		return zero, ErrEnhancementGrantReview
	}
	store := s.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	return readEnhancementRuleChoicesLocked(ctx, store, req)
}

func readEnhancementRuleChoicesLocked(ctx context.Context, store *stateStore, req EnhancementRuleChoicesRequest) (EnhancementRuleChoicesResult, error) {
	var zero EnhancementRuleChoicesResult
	if store.versionLocked() != req.ExpectedStateVersion {
		return zero, ErrEnhancementGrantReview
	}
	config, err := runtimeBindingConfigLocked(store, req.ProfileID, time.Now().UnixMilli())
	if err != nil || config.ConfigurationRevision != req.ExpectedConfigurationRevision {
		return zero, ErrEnhancementGrantReview
	}
	accepted, err := runtimeCatalogCurrentLocked(ctx, store, config, req.CatalogIdentitySHA256)
	if err != nil {
		return zero, err
	}
	if len(accepted.NativeRules) != len(accepted.Catalog.Rules) || len(accepted.NativeRules) > routing.MaxRouteCatalogBindings || int(req.Offset) > len(accepted.NativeRules) {
		return zero, ErrEnhancementGrantReview
	}
	end := min(int(req.Offset)+int(req.Limit), len(accepted.NativeRules))
	result := EnhancementRuleChoicesResult{ProfileID: req.ProfileID, SourceStateVersion: store.versionLocked(),
		ConfigurationRevision: config.ConfigurationRevision, CatalogIdentitySHA256: req.CatalogIdentitySHA256,
		TotalBindings: uint32(len(accepted.NativeRules)), NextOffset: uint32(end), Choices: []EnhancementRuleChoice{}}
	for i := int(req.Offset); i < end; i++ {
		r := accepted.NativeRules[i]
		if r.BindingOrdinal != uint32(i) {
			return zero, ErrEnhancementGrantReview
		}
		result.Choices = append(result.Choices, EnhancementRuleChoice{BindingOrdinal: r.BindingOrdinal, RuleSpace: r.RuleSpace, RuleIndex: r.RuleIndex,
			RuleFingerprint: r.RuleFingerprint, Kind: r.RuleKind, Value: r.RuleValue, DescriptorKnown: r.RuleDescriptorKnown,
			OriginalAdapter: r.OriginalAdapter, AdapterKind: r.AdapterKind, AdapterIsGroup: r.AdapterIsGroup, Disposition: r.Disposition, Disabled: r.Disabled})
	}
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	if err := accepted.Reader.ValidateRuntimeRouteCatalog(ctx, accepted.CaptureID, accepted.Publication); err != nil {
		return zero, err
	}
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	return result, nil
}
