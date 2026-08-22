package appservice

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/seanbao/netpilot/internal/compiler/mihomo"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/policycatalog"
)

var (
	ErrPrepareTunnelArtifactLineageMismatch = errors.New("prepare tunnel artifact: state lineage mismatch")
	ErrPrepareTunnelArtifactMinimumTooNew   = errors.New("prepare tunnel artifact: minimum state version is newer than current state")
	ErrPrepareTunnelArtifactCacheExpired    = errors.New("prepare tunnel artifact: decision cache expiry requires reconciliation")
	ErrPrepareTunnelArtifactCompile         = errors.New("prepare tunnel artifact: compile failed")
	ErrPreviewProfileArtifactCompile        = errors.New("preview profile artifact: compile failed")
	ErrTunnelArtifactOwnerRuleUnsupported   = errors.New("tunnel artifact: Host owner-rule resolution is unavailable")
	ErrTunnelArtifactPolicyFenceInvalid     = errors.New("tunnel artifact: routing-policy fence is invalid")
	ErrTunnelArtifactPolicyConflict         = errors.New("tunnel artifact: routing-policy hash changed")
	ErrTunnelArtifactPolicyNotApplicable    = errors.New("tunnel artifact: routing policy is not applicable")
)

// PrepareTunnelArtifactLineageMismatchError means the caller's minimum and
// the current Core state cannot be ordered. Re-reading state is required; a
// retry with the same minimum can never succeed.
type PrepareTunnelArtifactLineageMismatchError struct {
	Minimum model.StateVersion
	Current model.StateVersion
}

func (e *PrepareTunnelArtifactLineageMismatchError) Error() string {
	return fmt.Sprintf(
		"%v: minimum lineage %q, current lineage %q",
		ErrPrepareTunnelArtifactLineageMismatch,
		e.Minimum.Lineage,
		e.Current.Lineage,
	)
}

func (e *PrepareTunnelArtifactLineageMismatchError) Unwrap() error {
	return ErrPrepareTunnelArtifactLineageMismatch
}

func (e *PrepareTunnelArtifactLineageMismatchError) Retryable() bool {
	return false
}

// PrepareTunnelArtifactMinimumTooNewError means Core has not observed the
// caller's committed generation yet. The error is retryable because the same
// request becomes valid once this lineage reaches Minimum.Generation.
type PrepareTunnelArtifactMinimumTooNewError struct {
	Minimum model.StateVersion
	Current model.StateVersion
}

func (e *PrepareTunnelArtifactMinimumTooNewError) Error() string {
	return fmt.Sprintf(
		"%v: minimum generation %d, current generation %d",
		ErrPrepareTunnelArtifactMinimumTooNew,
		e.Minimum.Generation,
		e.Current.Generation,
	)
}

func (e *PrepareTunnelArtifactMinimumTooNewError) Unwrap() error {
	return ErrPrepareTunnelArtifactMinimumTooNew
}

func (e *PrepareTunnelArtifactMinimumTooNewError) Retryable() bool {
	return true
}

// PrepareTunnelArtifactCacheExpiredError prevents a pure artifact query from
// silently compiling time-dependent bytes under an unchanged StateVersion.
type PrepareTunnelArtifactCacheExpiredError struct {
	ProfileID             string
	EvaluationUnixSeconds int64
	ExpiredCount          int
}

func (e *PrepareTunnelArtifactCacheExpiredError) Error() string {
	return fmt.Sprintf(
		"%v: profile %q has %d expired entries at %d; reconcile expiry first",
		ErrPrepareTunnelArtifactCacheExpired,
		e.ProfileID,
		e.ExpiredCount,
		e.EvaluationUnixSeconds,
	)
}

func (e *PrepareTunnelArtifactCacheExpiredError) Unwrap() error {
	return ErrPrepareTunnelArtifactCacheExpired
}

func (e *PrepareTunnelArtifactCacheExpiredError) Is(target error) bool {
	return target == ErrPrepareTunnelArtifactCacheExpired ||
		target == ErrDecisionCacheExpiryReconciliationRequired
}

func (e *PrepareTunnelArtifactCacheExpiredError) Retryable() bool {
	return true
}

// PrepareTunnelArtifactCompileError is a deterministic failure to compile the
// captured snapshot. Retrying the same snapshot cannot change the outcome.
type PrepareTunnelArtifactCompileError struct {
	Cause error
}

func (e *PrepareTunnelArtifactCompileError) Error() string {
	if e == nil || e.Cause == nil {
		return ErrPrepareTunnelArtifactCompile.Error()
	}
	return fmt.Sprintf("%v: %v", ErrPrepareTunnelArtifactCompile, e.Cause)
}

func (e *PrepareTunnelArtifactCompileError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}

func (e *PrepareTunnelArtifactCompileError) Is(target error) bool {
	return target == ErrPrepareTunnelArtifactCompile
}

func (e *PrepareTunnelArtifactCompileError) Retryable() bool {
	return false
}

// PreviewProfileArtifactCompileError is a deterministic failure to compile a
// captured staged draft. Retrying the same content and snapshot cannot change
// the outcome.
type PreviewProfileArtifactCompileError struct {
	Cause error
}

func (e *PreviewProfileArtifactCompileError) Error() string {
	if e == nil || e.Cause == nil {
		return ErrPreviewProfileArtifactCompile.Error()
	}
	return fmt.Sprintf("%v: %v", ErrPreviewProfileArtifactCompile, e.Cause)
}

func (e *PreviewProfileArtifactCompileError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}

func (e *PreviewProfileArtifactCompileError) Is(target error) bool {
	return target == ErrPreviewProfileArtifactCompile
}

func (e *PreviewProfileArtifactCompileError) Retryable() bool {
	return false
}

type tunnelArtifactSnapshot struct {
	profileID                string
	configurationRevision    string
	sourceVersion            model.StateVersion
	runtimeEvaluationUnixSec int64
	state                    stateFile
}

// PrepareTunnelArtifact compiles a stored profile from one immutable Core
// snapshot. It never writes a compile summary, normalizes live state, or
// advances the live StateVersion.
func (s *Service) PrepareTunnelArtifact(
	ctx context.Context,
	req model.PrepareTunnelArtifactRequest,
) (*model.PrepareTunnelArtifactResult, error) {
	return s.prepareTunnelArtifactAt(ctx, req, time.Now())
}

func (s *Service) prepareTunnelArtifactAt(
	ctx context.Context,
	req model.PrepareTunnelArtifactRequest,
	evaluation time.Time,
) (*model.PrepareTunnelArtifactResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	evaluationUnixSeconds := evaluation.Unix()
	if evaluationUnixSeconds <= 0 {
		return nil, fmt.Errorf("prepare tunnel artifact: evaluation time is invalid")
	}
	profileID := strings.TrimSpace(req.ProfileID)
	if profileID == "" {
		return nil, fmt.Errorf("prepare tunnel artifact: profile_id is required")
	}
	if err := req.MinimumStateVersion.Validate(); err != nil {
		return nil, fmt.Errorf("prepare tunnel artifact: minimum_state_version: %w", err)
	}
	if req.Target != model.TunnelArtifactTargetMihomo {
		return nil, fmt.Errorf("prepare tunnel artifact: unsupported target %q", req.Target)
	}
	if err := req.HostExecutionCapability.Validate(); err != nil {
		return nil, fmt.Errorf("prepare tunnel artifact: %w", err)
	}

	snapshot, err := s.captureTunnelArtifactSnapshot(
		profileID,
		req.MinimumStateVersion,
		evaluationUnixSeconds,
	)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	result, err := compileTunnelArtifactSnapshot(ctx, snapshot, req)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// This process-local issuance receipt binds the actual compiler bytes to
	// the frozen editable configuration; it is never reconstructed from an OP
	// caller's hash or from a native runtime's claim about its source Profile.
	store := s.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	store.rememberRuntimeArtifactLocked(runtimeArtifactTicket{ProfileID: result.ProfileID,
		ProfileContentSHA256:  result.ProfileContentSHA256,
		ConfigurationRevision: snapshot.configurationRevision, SourceStateVersion: result.SourceStateVersion,
		ArtifactSHA256: "sha256:" + result.ConfigHash})
	return result, nil
}

func (s *Service) captureTunnelArtifactSnapshot(
	profileID string,
	minimum model.StateVersion,
	evaluationUnixSeconds int64,
) (tunnelArtifactSnapshot, error) {
	store := s.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()

	current := store.versionLocked()
	if err := current.Validate(); err != nil {
		return tunnelArtifactSnapshot{}, fmt.Errorf("prepare tunnel artifact: current state version: %w", err)
	}
	if !current.SameLineage(minimum) {
		return tunnelArtifactSnapshot{}, &PrepareTunnelArtifactLineageMismatchError{
			Minimum: minimum,
			Current: current,
		}
	}
	if current.Generation < minimum.Generation {
		return tunnelArtifactSnapshot{}, &PrepareTunnelArtifactMinimumTooNewError{
			Minimum: minimum,
			Current: current,
		}
	}

	// A file-backed runtime batch mutates the live working state before its
	// deferred commit advances StateVersion. Until that commit, the baseline is
	// the only state that may truthfully be labeled with current.
	sourceState := store.state
	if store.runtimeSavePending {
		if store.runtimeSaveBaseline == nil {
			return tunnelArtifactSnapshot{}, fmt.Errorf("prepare tunnel artifact: pending runtime baseline is missing")
		}
		sourceState = *store.runtimeSaveBaseline
	}
	stored, ok := sourceState.Profiles[profileID]
	if !ok {
		return tunnelArtifactSnapshot{}, fmt.Errorf("%w: profile %q", ErrProfileNotFound, profileID)
	}
	configurationRevision, err := profileConfigurationRevision(sourceState, profileID, current.Lineage)
	if err != nil {
		return tunnelArtifactSnapshot{}, err
	}
	return tunnelArtifactSnapshot{
		profileID:                profileID,
		configurationRevision:    configurationRevision,
		sourceVersion:            current,
		runtimeEvaluationUnixSec: evaluationUnixSeconds,
		state:                    tunnelArtifactStateSnapshotLocked(sourceState, profileID, stored),
	}, nil
}

func compileTunnelArtifactSnapshot(
	ctx context.Context,
	snapshot tunnelArtifactSnapshot,
	req model.PrepareTunnelArtifactRequest,
) (*model.PrepareTunnelArtifactResult, error) {
	detached := newServiceWithStore(&stateStore{
		state:   snapshot.state,
		version: snapshot.sourceVersion,
	})
	stored := snapshot.state.Profiles[snapshot.profileID]
	paths := availablePaths(stored.Profile)
	policy, ok := snapshot.state.RuntimePolicy[snapshot.profileID]
	if !ok {
		policy = defaultRuntimePolicy(snapshot.profileID, paths)
	}
	smartRouting, policyEvidence, err := tunnelArtifactRoutingPolicy(
		snapshot.state,
		snapshot.profileID,
		req.SmartRouting,
		req.ExpectedPolicySHA256,
	)
	if err != nil {
		return nil, err
	}
	clashAPI := cloneClashAPI(req.ClashAPI)
	compiled, err := detached.compileProfile(ctx, model.CompileProfileRequest{
		ProfileID:               snapshot.profileID,
		Target:                  model.TunnelArtifactTargetMihomo,
		SmartRouting:            smartRouting,
		ClashAPI:                clashAPI,
		HostExecutionCapability: req.HostExecutionCapability.Clone(),
		RuntimePolicy:           &policy,
		RuleOverlays: cloneStateRuleOverlays(
			snapshot.state.RuleOverlays[snapshot.profileID],
		),
		RuntimeEvaluationUnixSeconds: snapshot.runtimeEvaluationUnixSec,
		RuntimeStateAuthoritative:    true,
	})
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return nil, err
		}
		return nil, &PrepareTunnelArtifactCompileError{
			Cause: classifyTunnelArtifactCompileCause(err),
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := compiled.ExecutionSummary.Validate(); err != nil {
		return nil, &PrepareTunnelArtifactCompileError{
			Cause: fmt.Errorf("compiled execution summary: %w", err),
		}
	}
	scope, err := effectiveAppVpnScope(snapshot.state, snapshot.profileID)
	if err != nil {
		return nil, &PrepareTunnelArtifactCompileError{Cause: err}
	}
	// Preserve byte stability for default/imported scopes; only an explicit
	// product override changes the original artifact's package selection.
	if _, overridden := snapshot.state.AppVpnScopes[snapshot.profileID]; overridden {
		compiled.ConfigYAML, err = mihomo.WithAppVpnScope(compiled.ConfigYAML, scope)
		if err != nil {
			return nil, &PrepareTunnelArtifactCompileError{Cause: err}
		}
	}
	return &model.PrepareTunnelArtifactResult{
		AppScope:                scope,
		ProfileID:               snapshot.profileID,
		SourceStateVersion:      snapshot.sourceVersion,
		ProfileContentSHA256:    stored.Profile.ContentSHA256,
		ConfigurationRevision:   snapshot.configurationRevision,
		Target:                  model.TunnelArtifactTargetMihomo,
		ConfigYAML:              compiled.ConfigYAML,
		ConfigHash:              tunnelArtifactConfigHash(compiled.ConfigYAML),
		Warnings:                append([]string{}, compiled.Warnings...),
		RuntimeRulesApplied:     append([]model.CompiledRuntimeRule{}, compiled.RuntimeRulesApplied...),
		ExecutionSummary:        compiled.ExecutionSummary.Clone(),
		HostExecutionCapability: req.HostExecutionCapability.Clone(),
		ValidUntilUnixSeconds:   0,
		RoutingPolicyEvidence:   model.CloneRoutingPolicyEvidence(policyEvidence),
	}, nil
}

type profileArtifactPreviewSnapshot struct {
	appScope                 *model.AppVpnScope
	sourceVersion            model.StateVersion
	runtimeEvaluationUnixSec int64
	baseProfileID            *string
	runtimePolicy            *model.RuntimePolicy
	ruleOverlays             []model.RuleOverlay
	baseProfile              *model.Profile
	routingPolicy            *model.RoutingPolicyBundle
	routingPolicyAuthority   model.RoutingPolicyAuthority
}

// PreviewProfileArtifact compiles staged draft content against one immutable
// Core snapshot. It never stores the draft, records a compile summary,
// normalizes live runtime state, or advances StateVersion.
func (s *Service) PreviewProfileArtifact(
	ctx context.Context,
	req model.PreviewProfileArtifactRequest,
) (*model.PreviewProfileArtifactResult, error) {
	return s.previewProfileArtifactAt(ctx, req, time.Now())
}

func (s *Service) previewProfileArtifactAt(
	ctx context.Context,
	req model.PreviewProfileArtifactRequest,
	evaluation time.Time,
) (*model.PreviewProfileArtifactResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	evaluationUnixSeconds := evaluation.Unix()
	if evaluationUnixSeconds <= 0 {
		return nil, fmt.Errorf("preview profile artifact: evaluation time is invalid")
	}
	sourceName := strings.TrimSpace(req.SourceName)
	if sourceName == "" || sourceName != req.SourceName {
		return nil, fmt.Errorf("preview profile artifact: source_name is required and must be trimmed")
	}
	if err := validateProfileContentBody([]byte(req.Content), req.ContentDescriptor); err != nil {
		return nil, fmt.Errorf("preview profile artifact: content_descriptor: %w", err)
	}
	if err := req.MinimumStateVersion.Validate(); err != nil {
		return nil, fmt.Errorf("preview profile artifact: minimum_state_version: %w", err)
	}
	if req.Target != model.TunnelArtifactTargetMihomo {
		return nil, fmt.Errorf("preview profile artifact: unsupported target %q", req.Target)
	}
	if req.ExpectedPolicySHA256 != "" && !validPayloadFingerprint(req.ExpectedPolicySHA256) {
		return nil, fmt.Errorf("preview profile artifact: expected_policy_sha256 is invalid")
	}
	if req.SmartRouting != nil && req.ExpectedPolicySHA256 != "" {
		return nil, fmt.Errorf("preview profile artifact: legacy and authoritative policy fences conflict")
	}
	if err := req.HostExecutionCapability.Validate(); err != nil {
		return nil, fmt.Errorf("preview profile artifact: %w", err)
	}

	baseProfileID, expectedContentSHA256, err := validatePreviewProfileArtifactBase(req)
	if err != nil {
		return nil, err
	}
	snapshot, err := s.captureProfileArtifactPreviewSnapshot(
		baseProfileID,
		expectedContentSHA256,
		req.MinimumStateVersion,
		evaluationUnixSeconds,
	)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return compileProfileArtifactPreviewSnapshot(ctx, snapshot, req)
}

func validatePreviewProfileArtifactBase(
	req model.PreviewProfileArtifactRequest,
) (string, string, error) {
	if (req.BaseProfileID == nil) != (req.ExpectedBaseProfileContentSHA256 == nil) {
		return "", "", fmt.Errorf(
			"preview profile artifact: base_profile_id and expected_base_profile_content_sha256 must be supplied together",
		)
	}
	if req.BaseProfileID == nil {
		return "", "", nil
	}
	profileID := strings.TrimSpace(*req.BaseProfileID)
	if profileID == "" || profileID != *req.BaseProfileID || len(profileID) > 256 {
		return "", "", fmt.Errorf("preview profile artifact: base_profile_id is invalid")
	}
	expected := *req.ExpectedBaseProfileContentSHA256
	if !canonicalSHA256String(expected) {
		return "", "", fmt.Errorf("preview profile artifact: expected_base_profile_content_sha256 is invalid")
	}
	return profileID, expected, nil
}

func (s *Service) captureProfileArtifactPreviewSnapshot(
	baseProfileID string,
	expectedContentSHA256 string,
	minimum model.StateVersion,
	evaluationUnixSeconds int64,
) (profileArtifactPreviewSnapshot, error) {
	store := s.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()

	current := store.versionLocked()
	if err := current.Validate(); err != nil {
		return profileArtifactPreviewSnapshot{}, fmt.Errorf(
			"preview profile artifact: current state version: %w",
			err,
		)
	}
	if !current.SameLineage(minimum) {
		return profileArtifactPreviewSnapshot{}, &PrepareTunnelArtifactLineageMismatchError{
			Minimum: minimum,
			Current: current,
		}
	}
	if current.Generation < minimum.Generation {
		return profileArtifactPreviewSnapshot{}, &PrepareTunnelArtifactMinimumTooNewError{
			Minimum: minimum,
			Current: current,
		}
	}

	sourceState := store.state
	if store.runtimeSavePending {
		if store.runtimeSaveBaseline == nil {
			return profileArtifactPreviewSnapshot{}, fmt.Errorf(
				"preview profile artifact: pending runtime baseline is missing",
			)
		}
		sourceState = *store.runtimeSaveBaseline
	}
	snapshot := profileArtifactPreviewSnapshot{
		sourceVersion:            current,
		runtimeEvaluationUnixSec: evaluationUnixSeconds,
		routingPolicyAuthority:   sourceState.RoutingPolicyAuthority,
	}
	if baseProfileID == "" {
		return snapshot, nil
	}
	stored, ok := sourceState.Profiles[baseProfileID]
	if !ok || stored.Profile == nil {
		return profileArtifactPreviewSnapshot{}, fmt.Errorf(
			"%w: profile %q",
			ErrProfileNotFound,
			baseProfileID,
		)
	}
	if scope, exists := sourceState.AppVpnScopes[baseProfileID]; exists {
		copy := scope.Clone()
		snapshot.appScope = &copy
	}
	if stored.ContentRef.ContentSHA256 != expectedContentSHA256 {
		return profileArtifactPreviewSnapshot{}, fmt.Errorf(
			"%w: expected %q",
			ErrProfileContentHashMismatch,
			expectedContentSHA256,
		)
	}
	if err := validateProfileContentBody([]byte(stored.Content), stored.ContentRef); err != nil {
		return profileArtifactPreviewSnapshot{}, fmt.Errorf(
			"%w: profile %q content blob: %v",
			ErrProfileContentHashMismatch,
			baseProfileID,
			err,
		)
	}
	snapshot.baseProfileID = cloneStringPointer(&baseProfileID)
	snapshot.baseProfile = cloneProfile(stored.Profile)
	if policy, ok := sourceState.RuntimePolicy[baseProfileID]; ok {
		cloned := cloneRuntimePolicy(policy)
		snapshot.runtimePolicy = &cloned
	}
	if bundle, ok := sourceState.RoutingPolicy[baseProfileID]; ok {
		cloned := model.CloneRoutingPolicyBundle(bundle)
		snapshot.routingPolicy = &cloned
	}
	snapshot.ruleOverlays = cloneStateRuleOverlays(sourceState.RuleOverlays[baseProfileID])
	return snapshot, nil
}

func compileProfileArtifactPreviewSnapshot(
	ctx context.Context,
	snapshot profileArtifactPreviewSnapshot,
	req model.PreviewProfileArtifactRequest,
) (*model.PreviewProfileArtifactResult, error) {
	detached := newServiceWithStore(&stateStore{
		state:   emptyState(),
		version: snapshot.sourceVersion,
	})
	profileID := ""
	if snapshot.baseProfileID != nil {
		profileID = *snapshot.baseProfileID
	}
	smartRouting, policyEvidence, err := previewRoutingPolicyFence(snapshot, req)
	if err != nil {
		return nil, err
	}
	compiled, err := detached.compileProfile(ctx, model.CompileProfileRequest{
		ProfileID:                    profileID,
		SourceName:                   req.SourceName,
		Content:                      req.Content,
		Target:                       model.TunnelArtifactTargetMihomo,
		SmartRouting:                 smartRouting,
		ClashAPI:                     cloneClashAPI(req.ClashAPI),
		HostExecutionCapability:      req.HostExecutionCapability.Clone(),
		RuntimePolicy:                cloneRuntimePolicyPointer(snapshot.runtimePolicy),
		RuleOverlays:                 cloneStateRuleOverlays(snapshot.ruleOverlays),
		RuntimeEvaluationUnixSeconds: snapshot.runtimeEvaluationUnixSec,
		RuntimeStateAuthoritative:    true,
	})
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return nil, err
		}
		return nil, &PreviewProfileArtifactCompileError{
			Cause: classifyTunnelArtifactCompileCause(err),
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := compiled.ExecutionSummary.Validate(); err != nil {
		return nil, &PreviewProfileArtifactCompileError{
			Cause: fmt.Errorf("compiled execution summary: %w", err),
		}
	}
	var policyImpact *model.RoutingPolicyImpact
	if snapshot.routingPolicy != nil && policyEvidence != nil {
		draftProfile, importErr := detached.ImportProfile(ctx, model.ImportProfileRequest{
			SourceName: req.SourceName,
			Content:    req.Content,
		})
		if importErr != nil {
			return nil, &PreviewProfileArtifactCompileError{Cause: importErr}
		}
		draftProfile.ID = profileID
		impact, impactErr := routingPolicyImpactForDraft(
			*snapshot.routingPolicy,
			draftProfile,
		)
		if impactErr != nil {
			return nil, &PreviewProfileArtifactCompileError{Cause: impactErr}
		}
		policyImpact = impact
	}
	if snapshot.appScope != nil {
		compiled.ConfigYAML, err = mihomo.WithAppVpnScope(compiled.ConfigYAML, *snapshot.appScope)
		if err != nil {
			return nil, &PreviewProfileArtifactCompileError{Cause: err}
		}
	} else if _, err := mihomo.AppVpnScopeFromConfig(compiled.ConfigYAML); err != nil {
		return nil, &PreviewProfileArtifactCompileError{Cause: err}
	}
	return &model.PreviewProfileArtifactResult{
		ContentDescriptor:       req.ContentDescriptor,
		BaseProfileID:           cloneStringPointer(snapshot.baseProfileID),
		SourceStateVersion:      snapshot.sourceVersion,
		Target:                  model.TunnelArtifactTargetMihomo,
		ConfigYAML:              compiled.ConfigYAML,
		ConfigHash:              tunnelArtifactConfigHash(compiled.ConfigYAML),
		Warnings:                append([]string{}, compiled.Warnings...),
		RuntimeRulesApplied:     append([]model.CompiledRuntimeRule{}, compiled.RuntimeRulesApplied...),
		ExecutionSummary:        compiled.ExecutionSummary.Clone(),
		HostExecutionCapability: req.HostExecutionCapability.Clone(),
		ValidUntilUnixSeconds:   0,
		RoutingPolicyEvidence:   model.CloneRoutingPolicyEvidence(policyEvidence),
		RoutingPolicyImpact:     policyImpact,
	}, nil
}

func previewRoutingPolicyFence(
	snapshot profileArtifactPreviewSnapshot,
	req model.PreviewProfileArtifactRequest,
) (*bool, *model.RoutingPolicyEvidence, error) {
	if snapshot.baseProfileID == nil {
		if req.SmartRouting == nil || req.ExpectedPolicySHA256 != "" {
			return nil, nil, ErrTunnelArtifactPolicyFenceInvalid
		}
		return cloneBool(req.SmartRouting), nil, nil
	}
	state := emptyState()
	state.RoutingPolicyAuthority = snapshot.routingPolicyAuthority
	if snapshot.routingPolicy != nil {
		state.RoutingPolicy[*snapshot.baseProfileID] = model.CloneRoutingPolicyBundle(*snapshot.routingPolicy)
	}
	return tunnelArtifactRoutingPolicy(
		state,
		*snapshot.baseProfileID,
		req.SmartRouting,
		req.ExpectedPolicySHA256,
	)
}

func routingPolicyImpactForDraft(
	current model.RoutingPolicyBundle,
	draft *model.Profile,
) (*model.RoutingPolicyImpact, error) {
	_, impact, err := routingPolicyOutcomeForDraft(current, draft)
	return impact, err
}

func routingPolicyOutcomeForDraft(
	current model.RoutingPolicyBundle,
	draft *model.Profile,
) (*model.RoutingPolicyBundle, *model.RoutingPolicyImpact, error) {
	if draft == nil || draft.ID != current.ProfileID ||
		!validCanonicalProfileContentSHA256(draft.ContentSHA256) ||
		!validPayloadFingerprint(current.PolicySHA256) {
		return nil, nil, errors.New("routing-policy impact owner is invalid")
	}
	impact := &model.RoutingPolicyImpact{
		OldProfileContentSHA256: current.ResolvedProfileContentSHA256,
		NewProfileContentSHA256: draft.ContentSHA256,
		OldPolicySHA256:         current.PolicySHA256,
		Compatibility:           model.RoutingPolicyCompatibilityApplicable,
	}
	var next model.RoutingPolicyBundle
	switch current.Mode {
	case model.RoutingPolicyModeBuiltIn:
		if current.BuiltIn == nil {
			return nil, nil, errors.New("routing-policy impact built-in ref is missing")
		}
		options := policycatalog.ResolveOptions{}
		if current.RuntimePolicy.Strategy == "manual_order" {
			for _, path := range current.RuntimePolicy.CandidatePaths {
				if path.Type != "direct" {
					selected := path
					options.SelectedProxyPath = &selected
					break
				}
			}
		}
		resolution, err := policycatalog.Resolve(draft, *current.BuiltIn, options)
		if err != nil {
			impact.Compatibility = model.RoutingPolicyCompatibilityTemplateUnavailable
			impact.Issues = []model.RoutingPolicyIssue{{
				Code:       "routing_policy.template_unavailable",
				MessageKey: "policy.issue.template_unavailable",
				Field:      "built_in",
			}}
			impact.RequiresUserDecision = true
			return nil, impact, nil
		}
		if resolution.Bundle == nil {
			impact.Compatibility = resolution.Compatibility
			impact.Issues = cloneRoutingPolicyIssues(resolution.Issues)
			impact.RequiresUserDecision = true
			return nil, impact, nil
		}
		next = model.CloneRoutingPolicyBundle(*resolution.Bundle)
		next.MigrationState = model.RoutingPolicyMigrationAdopted
		impact.RequiresUserDecision = !equalRuntimePolicyExact(
			current.RuntimePolicy,
			next.RuntimePolicy,
		)
	case model.RoutingPolicyModeCustom:
		next = model.CloneRoutingPolicyBundle(current)
		next.ResolvedProfileContentSHA256 = draft.ContentSHA256
		next.Issues = nil
		known := knownPathMap(availablePaths(draft))
		for _, path := range next.RuntimePolicy.CandidatePaths {
			if _, exists := known[pathKey(path)]; exists {
				continue
			}
			missing := path
			next.Issues = append(next.Issues, model.RoutingPolicyIssue{
				Code:       "routing_policy.path_unavailable",
				MessageKey: "policy.issue.path_unavailable",
				Field:      "runtime_policy.candidate_paths",
				Path:       &missing,
			})
			if len(next.Issues) == maxRoutingPolicyIssues {
				break
			}
		}
		if len(next.Issues) > 0 {
			next.Compatibility = model.RoutingPolicyCompatibilityProfileChanged
			impact.RequiresUserDecision = true
		} else {
			next.Compatibility = model.RoutingPolicyCompatibilityApplicable
		}
		hash, err := policycatalog.CanonicalPolicySHA256(next)
		if err != nil {
			return nil, nil, err
		}
		next.PolicySHA256 = hash
	default:
		return nil, nil, errors.New("routing-policy impact mode is invalid")
	}
	impact.NewPolicySHA256 = next.PolicySHA256
	impact.Compatibility = next.Compatibility
	impact.Issues = cloneRoutingPolicyIssues(next.Issues)
	return &next, impact, nil
}

func classifyTunnelArtifactCompileCause(err error) error {
	if errors.Is(err, mihomo.ErrOwnerRuleResolutionUnavailable) {
		return fmt.Errorf("%w: %w", ErrTunnelArtifactOwnerRuleUnsupported, err)
	}
	return err
}

func cloneRuntimePolicyPointer(value *model.RuntimePolicy) *model.RuntimePolicy {
	if value == nil {
		return nil
	}
	cloned := cloneRuntimePolicy(*value)
	return &cloned
}

func cloneStringPointer(value *string) *string {
	if value == nil {
		return nil
	}
	cloned := *value
	return &cloned
}

func tunnelArtifactConfigHash(configYAML string) string {
	digest := sha256.Sum256([]byte(configYAML))
	return hex.EncodeToString(digest[:])
}

func tunnelArtifactStateSnapshotLocked(
	state stateFile,
	profileID string,
	stored storedProfile,
) stateFile {
	snapshot := emptyState()
	snapshot.LastProfileID = profileID
	snapshot.Profiles[profileID] = cloneStoredProfile(stored)
	if policy, ok := state.RuntimePolicy[profileID]; ok {
		snapshot.RuntimePolicy[profileID] = cloneRuntimePolicy(policy)
	}
	if bundle, ok := state.RoutingPolicy[profileID]; ok {
		snapshot.RoutingPolicy[profileID] = model.CloneRoutingPolicyBundle(bundle)
	}
	snapshot.RoutingPolicyAuthority = state.RoutingPolicyAuthority
	snapshot.RuleOverlays[profileID] = cloneStateRuleOverlays(state.RuleOverlays[profileID])
	if scope, exists := state.AppVpnScopes[profileID]; exists {
		snapshot.AppVpnScopes[profileID] = scope.Clone()
	}
	snapshot.DecisionCache[profileID] = cloneStateSlice(state.DecisionCache[profileID])
	snapshot.MetricSamples[profileID] = cloneStateSlice(state.MetricSamples[profileID])
	return snapshot
}

func tunnelArtifactRoutingPolicy(
	state stateFile,
	profileID string,
	legacySmartRouting *bool,
	expectedPolicySHA256 string,
) (*bool, *model.RoutingPolicyEvidence, error) {
	bundle, exists := state.RoutingPolicy[profileID]
	if !exists || state.RoutingPolicyAuthority.MigrationState != model.RoutingPolicyMigrationAdopted {
		if legacySmartRouting == nil || expectedPolicySHA256 != "" {
			return nil, nil, ErrTunnelArtifactPolicyFenceInvalid
		}
		return cloneBool(legacySmartRouting), nil, nil
	}
	if legacySmartRouting != nil || !validPayloadFingerprint(expectedPolicySHA256) {
		return nil, nil, ErrTunnelArtifactPolicyFenceInvalid
	}
	if bundle.PolicySHA256 != expectedPolicySHA256 {
		return nil, nil, ErrTunnelArtifactPolicyConflict
	}
	if bundle.Compatibility != model.RoutingPolicyCompatibilityApplicable ||
		bundle.DynamicRulesEnabled == nil || bundle.PolicySHA256 == "" {
		return nil, nil, ErrTunnelArtifactPolicyNotApplicable
	}
	dynamicRulesEnabled := *bundle.DynamicRulesEnabled
	evidence := &model.RoutingPolicyEvidence{
		PolicySHA256:         bundle.PolicySHA256,
		Mode:                 bundle.Mode,
		DynamicRulesEnabled:  &dynamicRulesEnabled,
		ProfileContentSHA256: bundle.ResolvedProfileContentSHA256,
	}
	if bundle.BuiltIn != nil {
		ref := *bundle.BuiltIn
		evidence.BuiltIn = &ref
	}
	return &dynamicRulesEnabled, evidence, nil
}

func cloneBool(value *bool) *bool {
	if value == nil {
		return nil
	}
	clone := *value
	return &clone
}

func cloneClashAPI(value *model.ClashAPI) *model.ClashAPI {
	if value == nil {
		return nil
	}
	clone := *value
	return &clone
}
