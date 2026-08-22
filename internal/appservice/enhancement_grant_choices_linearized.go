package appservice

import (
	"context"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

type EnhancementGrantChoiceKind string

const (
	EnhancementGrantChoiceGroup  EnhancementGrantChoiceKind = "group"
	EnhancementGrantChoiceRule   EnhancementGrantChoiceKind = "rule"
	EnhancementGrantChoiceTarget EnhancementGrantChoiceKind = "target"
)

// A retained read has one Core linearization, not two independently versioned
// reads. This does not admit a source, issue consent, or rebase caller CAS.
type EnhancementGrantChoiceProjectionRequest struct {
	Source                  RuntimeCatalogAdmissionRequest
	Kind                    EnhancementGrantChoiceKind
	Offset, Limit           uint32
	Target                  *routing.TargetIdentity
	ExpectedChoicesRevision *string
}

type EnhancementGrantChoiceProjection struct {
	Catalog RuntimeCatalogAdmissionResult
	Group   *EnhancementGroupChoicesResult
	Rule    *EnhancementRuleChoicesResult
	Target  *EnhancementTargetChoicesResult
}

// found=false is only genuine catalog absence. Cold admission, including its
// original preflush version check, remains the caller's existing separate path.
func (s *Service) ReadEnhancementGrantChoiceProjection(ctx context.Context, req EnhancementGrantChoiceProjectionRequest) (EnhancementGrantChoiceProjection, bool, error) {
	var zero EnhancementGrantChoiceProjection
	if ctx == nil {
		return zero, false, context.Canceled
	}
	if err := ctx.Err(); err != nil {
		return zero, false, err
	}
	q := req.Source
	if q.ExpectedStateVersion.ValidateCommitted() != nil || !runtimeCatalogBoundedText(q.ProfileID, 256) ||
		!validConfigurationRevision(q.ExpectedConfigurationRevision) || !validConfigurationRevision(q.ExpectedArtifactSHA256) || q.ExpectedOwnerEpoch == "" ||
		req.Limit < 1 || req.Limit > 128 ||
		req.Kind != EnhancementGrantChoiceGroup && req.Kind != EnhancementGrantChoiceRule && req.Kind != EnhancementGrantChoiceTarget ||
		req.Kind == EnhancementGrantChoiceGroup && req.Offset > 8192 ||
		req.Kind == EnhancementGrantChoiceRule && req.Offset > routing.MaxRouteCatalogBindings ||
		req.Kind == EnhancementGrantChoiceTarget && req.Offset > MaxRuntimeEnhancementTargetChoices ||
		req.Kind != EnhancementGrantChoiceTarget && (req.Target != nil || req.ExpectedChoicesRevision != nil) ||
		req.Target != nil && routing.ValidateTargetIdentity(*req.Target) != nil ||
		req.ExpectedChoicesRevision != nil && !validConfigurationRevision(*req.ExpectedChoicesRevision) ||
		req.Kind == EnhancementGrantChoiceTarget && req.Offset != 0 && req.ExpectedChoicesRevision == nil {
		return zero, false, ErrEnhancementGrantReview
	}
	if req.Target != nil {
		frozen := *req.Target
		req.Target = &frozen
	}
	if req.ExpectedChoicesRevision != nil {
		frozen := *req.ExpectedChoicesRevision
		req.ExpectedChoicesRevision = &frozen
	}
	store := s.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	admitted, found, err := readEnhancementGrantCatalogReferenceLocked(ctx, store, q)
	if err != nil || !found {
		return zero, false, err
	}
	page := EnhancementRuleChoicesRequest{ProfileID: q.ProfileID, ExpectedStateVersion: admitted.SourceStateVersion,
		ExpectedConfigurationRevision: q.ExpectedConfigurationRevision, CatalogIdentitySHA256: admitted.Catalog.IdentitySHA256,
		Offset: req.Offset, Limit: req.Limit}
	result := EnhancementGrantChoiceProjection{Catalog: admitted}
	switch req.Kind {
	case EnhancementGrantChoiceGroup:
		// Preserve the original projection budget; reference validation above
		// still uses the original caller context and does not renew metadata.
		projectionCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		value, err := readEnhancementGroupChoicesLocked(projectionCtx, store, page)
		if err != nil {
			return zero, false, err
		}
		result.Group = &value
	case EnhancementGrantChoiceRule:
		value, err := readEnhancementRuleChoicesLocked(ctx, store, page)
		if err != nil {
			return zero, false, err
		}
		result.Rule = &value
	case EnhancementGrantChoiceTarget:
		projectionCtx, cancel := context.WithTimeout(ctx, runtimeEnhancementCollectionBudget)
		defer cancel()
		value, err := readEnhancementTargetChoicesLocked(projectionCtx, store, EnhancementTargetChoicesRequest{
			ProfileID: page.ProfileID, ExpectedStateVersion: page.ExpectedStateVersion, ExpectedConfigurationRevision: page.ExpectedConfigurationRevision,
			CatalogIdentitySHA256: page.CatalogIdentitySHA256, Offset: page.Offset, Limit: page.Limit,
			Target: req.Target, ExpectedChoicesRevision: req.ExpectedChoicesRevision}, time.Now)
		if err != nil {
			return zero, false, err
		}
		result.Target = &value
	}
	return result, true, nil
}
