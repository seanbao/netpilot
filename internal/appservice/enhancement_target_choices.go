package appservice

import (
	"context"
	"encoding/json"
	"reflect"
	"sort"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

const MaxRuntimeEnhancementTargetChoices = 256

type EnhancementTargetChoicesRequest struct {
	ProfileID                     string
	ExpectedStateVersion          model.StateVersion
	ExpectedConfigurationRevision string
	CatalogIdentitySHA256         string
	Offset, Limit                 uint32
	Target                        *routing.TargetIdentity
	ExpectedChoicesRevision       *string
}

type EnhancementTargetChoice struct {
	ObservationReference             string
	Target                           routing.TargetIdentity
	Rule                             model.EnhancementGrantRuleBinding
	NativeRule                       RuntimeCatalogNativeRule
	IssuedAtUnixMS, ValidUntilUnixMS int64
}

type EnhancementTargetChoicesResult struct {
	ProfileID                                    string
	SourceStateVersion                           model.StateVersion
	ConfigurationRevision, CatalogIdentitySHA256 string
	ChoicesRevision                              string
	TotalChoices, NextOffset                     uint32
	Choices                                      []EnhancementTargetChoice
}

type RuntimeEnhancementTargetChoicesCaptureRequest struct {
	CatalogCaptureID, EnhancementCaptureID string
	Publication                            RuntimeCatalogPublication
	Target                                 *routing.TargetIdentity
}

// The reader enumerates bounded, private actual observed-match handles. It
// must not match a user-supplied endpoint or silently choose the latest UID/
// occurrence. Equal endpoints with different actual matches remain distinct.
// Returned capture issuance/deadlines are stable original facts, not read time.
type RuntimeEnhancementTargetChoicesReader interface {
	ReadRuntimeEnhancementTargetChoices(context.Context, RuntimeEnhancementTargetChoicesCaptureRequest) ([]RuntimeEnhancementTargetCapture, error)
}

func (s *Service) ReadEnhancementTargetChoices(ctx context.Context, req EnhancementTargetChoicesRequest) (EnhancementTargetChoicesResult, error) {
	return s.readEnhancementTargetChoices(ctx, req, time.Now)
}

func (s *Service) readEnhancementTargetChoices(ctx context.Context, req EnhancementTargetChoicesRequest, clock func() time.Time) (EnhancementTargetChoicesResult, error) {
	var zero EnhancementTargetChoicesResult
	if ctx == nil || ctx.Err() != nil {
		return zero, context.Canceled
	}
	if !runtimeCatalogBoundedText(req.ProfileID, 256) || req.ExpectedStateVersion.ValidateCommitted() != nil ||
		!validConfigurationRevision(req.ExpectedConfigurationRevision) || !validConfigurationRevision(req.CatalogIdentitySHA256) ||
		req.Limit < 1 || req.Limit > 128 || req.Offset > MaxRuntimeEnhancementTargetChoices ||
		req.Target != nil && routing.ValidateTargetIdentity(*req.Target) != nil ||
		req.Offset > 0 && req.ExpectedChoicesRevision == nil || req.ExpectedChoicesRevision != nil && !validConfigurationRevision(*req.ExpectedChoicesRevision) {
		return zero, ErrEnhancementGrantReview
	}
	if req.Target != nil {
		copy := *req.Target
		req.Target = &copy
	}
	ctx, cancel := context.WithTimeout(ctx, runtimeEnhancementCollectionBudget)
	defer cancel()
	store := s.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	return readEnhancementTargetChoicesLocked(ctx, store, req, clock)
}

func readEnhancementTargetChoicesLocked(ctx context.Context, store *stateStore, req EnhancementTargetChoicesRequest, clock func() time.Time) (EnhancementTargetChoicesResult, error) {
	var zero EnhancementTargetChoicesResult
	if store.versionLocked() != req.ExpectedStateVersion {
		return zero, ErrRuntimeCatalogFence
	}
	now := clock()
	config, err := runtimeBindingConfigLocked(store, req.ProfileID, now.UnixMilli())
	if err != nil || config.ConfigurationRevision != req.ExpectedConfigurationRevision {
		return zero, ErrRuntimeCatalogFence
	}
	accepted, err := runtimeCatalogCurrentLocked(ctx, store, config, req.CatalogIdentitySHA256)
	if err != nil {
		return zero, err
	}
	reader, ok := accepted.Reader.(RuntimeEnhancementCaptureReader)
	choicesReader, choicesOK := accepted.Reader.(RuntimeEnhancementTargetChoicesReader)
	targetReader, targetOK := accepted.Reader.(RuntimeEnhancementTargetCaptureReader)
	if !ok || !choicesOK || !targetOK {
		return zero, ErrRuntimeCatalogSource
	}
	parent, err := readRuntimeEnhancementChoicesCapture(ctx, reader, accepted, req.Offset == 0 && req.ExpectedChoicesRevision == nil)
	if err != nil {
		return zero, err
	}
	if parent.SchemaVersion != 1 || !parent.Complete || parent.CatalogCaptureID != accepted.CaptureID || parent.Publication != accepted.Publication ||
		!runtimeCatalogBoundedText(parent.CaptureID, 256) || parent.IssuedAtUnixMS <= 0 || parent.ValidUntilUnixMS <= parent.IssuedAtUnixMS ||
		parent.ValidUntilUnixMS-parent.IssuedAtUnixMS > 30_000 {
		return zero, ErrRuntimeCatalogSource
	}
	observed, err := choicesReader.ReadRuntimeEnhancementTargetChoices(ctx, RuntimeEnhancementTargetChoicesCaptureRequest{
		CatalogCaptureID: accepted.CaptureID, EnhancementCaptureID: parent.CaptureID, Publication: accepted.Publication, Target: req.Target})
	if err != nil {
		return zero, err
	}
	if len(observed) > MaxRuntimeEnhancementTargetChoices {
		return zero, ErrRuntimeCatalogCapacity
	}
	afterRead := clock()
	if afterRead.Before(now) || afterRead.UnixMilli() < parent.IssuedAtUnixMS || afterRead.UnixMilli() >= parent.ValidUntilUnixMS {
		return zero, ErrRuntimeCatalogSource
	}
	choices := []EnhancementTargetChoice{}
	seen := map[string]bool{}
	retained := []RuntimeEnhancementTargetCapture{}
	for _, item := range observed {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		// Original expiry changes the visible projection and therefore the
		// continuation CAS; it never renews an observation or permission.
		if afterRead.UnixMilli() >= item.ValidUntilUnixMS {
			continue
		}
		if !runtimeCatalogBoundedText(item.ObservationReference, 256) || seen[item.ObservationReference] ||
			!enhancementTargetCaptureCurrent(item, item.Target.Identity, item.ObservationReference, parent, afterRead.UnixMilli()) ||
			req.Target != nil && *req.Target != item.Target.Identity {
			return zero, ErrRuntimeCatalogSource
		}
		seen[item.ObservationReference] = true
		rule, native, err := enhancementReviewRule(store.state, req.ProfileID, accepted, parent, item.Rule.BindingOrdinal)
		if err != nil {
			continue // REJECT/local/non-executable rows never offer consent.
		}
		if !reflect.DeepEqual(native, item.Rule) {
			return zero, ErrRuntimeCatalogSource
		}
		if err := targetReader.ValidateRuntimeEnhancementTargetCapture(ctx, *cloneEnhancementTargetCapture(&item)); err != nil {
			return zero, err
		}
		retained = append(retained, *cloneEnhancementTargetCapture(&item))
		choices = append(choices, EnhancementTargetChoice{ObservationReference: item.ObservationReference, Target: item.Target.Identity,
			Rule: rule, NativeRule: *cloneEnhancementReviewNativeRule(&native), IssuedAtUnixMS: item.IssuedAtUnixMS, ValidUntilUnixMS: item.ValidUntilUnixMS})
	}
	sort.Slice(choices, func(i, j int) bool { return choices[i].ObservationReference < choices[j].ObservationReference })
	encoded, err := json.Marshal(struct {
		Domain, ProfileID, ConfigurationRevision, CatalogIdentitySHA256, CatalogCaptureID, EnhancementCaptureID string
		Publication                                                                                             RuntimeCatalogPublication
		Target                                                                                                  *routing.TargetIdentity
		Choices                                                                                                 []EnhancementTargetChoice
	}{"netpilot-enhancement-target-choices-v1", req.ProfileID, config.ConfigurationRevision, req.CatalogIdentitySHA256,
		accepted.CaptureID, parent.CaptureID, accepted.Publication, req.Target, choices})
	if err != nil {
		return zero, err
	}
	revision := "sha256:" + sha256Hex(encoded)
	if req.ExpectedChoicesRevision != nil && revision != *req.ExpectedChoicesRevision || int(req.Offset) > len(choices) {
		return zero, ErrRuntimeCatalogFence
	}
	if err := validateRuntimeEnhancementBindingCapture(ctx, accepted.Reader, reader, parent); err != nil {
		return zero, err
	}
	if err := accepted.Reader.ValidateRuntimeRouteCatalog(ctx, accepted.CaptureID, accepted.Publication); err != nil {
		return zero, err
	}
	completed := clock()
	if completed.Before(afterRead) || completed.UnixMilli() >= parent.ValidUntilUnixMS || ctx.Err() != nil {
		return zero, ErrRuntimeCatalogSource
	}
	for _, item := range retained {
		if completed.UnixMilli() >= item.ValidUntilUnixMS {
			return zero, ErrRuntimeCatalogFence
		}
	}
	end := min(int(req.Offset)+int(req.Limit), len(choices))
	return EnhancementTargetChoicesResult{ProfileID: req.ProfileID, SourceStateVersion: store.versionLocked(), ConfigurationRevision: config.ConfigurationRevision,
		CatalogIdentitySHA256: req.CatalogIdentitySHA256, ChoicesRevision: revision, TotalChoices: uint32(len(choices)), NextOffset: uint32(end),
		Choices: append([]EnhancementTargetChoice{}, choices[int(req.Offset):end]...)}, nil
}
