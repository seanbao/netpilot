package controlv1

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

// The source is the trusted executor reader. Caller fields fence the intended
// publication; they never supply native metadata or a verifier implementation.
func (e *Executor) executeReadEnhancementGrantChoices(ctx context.Context, q *pb.ReadEnhancementGrantChoicesRequest, now time.Time) (*pb.ExecuteResponse, error) {
	const field = "read_enhancement_grant_choices"
	if q == nil || !enhancementGrantProfileReference(q.ProfileId) || !contentSHA256Pattern.MatchString(q.ExpectedConfigurationRevision) ||
		!contentSHA256Pattern.MatchString(q.ExpectedArtifactSha256) || q.ExpectedOwnerEpoch == "" || len(q.ExpectedOwnerEpoch) > 256 ||
		q.Limit < 1 || q.Limit > 128 || q.Offset > routing.MaxRouteCatalogBindings ||
		q.Kind == pb.EnhancementGrantChoiceKind_ENHANCEMENT_GRANT_CHOICE_KIND_GROUP && q.Offset > 8192 ||
		q.Kind == pb.EnhancementGrantChoiceKind_ENHANCEMENT_GRANT_CHOICE_KIND_TARGET && q.Offset > appservice.MaxRuntimeEnhancementTargetChoices ||
		q.Kind != pb.EnhancementGrantChoiceKind_ENHANCEMENT_GRANT_CHOICE_KIND_GROUP && q.Kind != pb.EnhancementGrantChoiceKind_ENHANCEMENT_GRANT_CHOICE_KIND_RULE && q.Kind != pb.EnhancementGrantChoiceKind_ENHANCEMENT_GRANT_CHOICE_KIND_TARGET {
		return nil, invalidRuntimeHostArgument("current source references and a bounded choices page are required", field)
	}
	if q.Kind != pb.EnhancementGrantChoiceKind_ENHANCEMENT_GRANT_CHOICE_KIND_TARGET && (q.Target != nil || q.ExpectedChoicesRevision != nil) ||
		q.ExpectedChoicesRevision != nil && !contentSHA256Pattern.MatchString(*q.ExpectedChoicesRevision) ||
		q.Kind == pb.EnhancementGrantChoiceKind_ENHANCEMENT_GRANT_CHOICE_KIND_TARGET && q.Offset != 0 && q.ExpectedChoicesRevision == nil {
		return nil, invalidRuntimeHostArgument("target filters and exact continuation revisions apply only to TARGET choices", field)
	}
	var targetFilter *routing.TargetIdentity
	if q.Target != nil {
		target, err := modelRuntimeTargetIdentity(q.Target)
		if err != nil {
			return nil, invalidRuntimeHostArgument("canonical exact target is required", field+".target")
		}
		targetFilter = &target
	}
	version, err := modelStateVersion(q.ExpectedStateVersion)
	if err != nil {
		return nil, invalidRuntimeHostArgument("committed state version is required", field+".expected_state_version")
	}
	config, err := e.Service.RuntimeConfig(ctx, model.ListRuntimeConfigRequest{ProfileID: q.ProfileId})
	if err != nil {
		return nil, enhancementGrantExecutionError(err, field)
	}
	if config.StateVersion != version {
		return nil, enhancementGrantExecutionError(appservice.ErrRuntimeCatalogFence, field+".expected_state_version")
	}
	if config.ConfigurationRevision != q.ExpectedConfigurationRevision {
		return nil, enhancementGrantExecutionError(appservice.ErrRuntimeCatalogFence, field+".expected_configuration_revision")
	}
	if e.RuntimeCatalogReader == nil {
		return nil, enhancementGrantExecutionError(appservice.ErrRuntimeCatalogSource, field)
	}
	admissionRequest := appservice.RuntimeCatalogAdmissionRequest{ProfileID: q.ProfileId,
		ExpectedStateVersion: version, ExpectedConfigurationRevision: q.ExpectedConfigurationRevision,
		ExpectedArtifactSHA256: q.ExpectedArtifactSha256, ExpectedOwnerEpoch: q.ExpectedOwnerEpoch, NowUnixMS: now.UnixMilli()}
	projectionKind := appservice.EnhancementGrantChoiceRule
	if q.Kind == pb.EnhancementGrantChoiceKind_ENHANCEMENT_GRANT_CHOICE_KIND_GROUP {
		projectionKind = appservice.EnhancementGrantChoiceGroup
	} else if q.Kind == pb.EnhancementGrantChoiceKind_ENHANCEMENT_GRANT_CHOICE_KIND_TARGET {
		projectionKind = appservice.EnhancementGrantChoiceTarget
	}
	linearized, found, err := e.Service.ReadEnhancementGrantChoiceProjection(ctx, appservice.EnhancementGrantChoiceProjectionRequest{
		Source: admissionRequest, Kind: projectionKind, Offset: q.Offset, Limit: q.Limit, Target: targetFilter, ExpectedChoicesRevision: q.ExpectedChoicesRevision,
	})
	admitted := linearized.Catalog
	if err == nil && !found {
		if e.BeforeScopedEnhancementCatalogAdmission != nil {
			if err := e.BeforeScopedEnhancementCatalogAdmission(ctx, e.Service); err != nil {
				return nil, err
			}
			current, readErr := e.Service.RuntimeConfig(ctx, model.ListRuntimeConfigRequest{ProfileID: q.ProfileId})
			if readErr != nil {
				return nil, readErr
			}
			if current.StateVersion != version {
				return nil, enhancementGrantExecutionError(appservice.ErrRuntimeCatalogFence, field+".catalog_admission.state_version")
			}
			if current.ConfigurationRevision != q.ExpectedConfigurationRevision {
				return nil, enhancementGrantExecutionError(appservice.ErrRuntimeCatalogFence, field+".catalog_admission.configuration")
			}
		}
		admitted, err = e.Service.AdmitRuntimeRouteCatalog(ctx, admissionRequest, e.RuntimeCatalogReader)
	}
	if err != nil {
		return nil, enhancementGrantExecutionError(err, field)
	}
	req := appservice.EnhancementRuleChoicesRequest{ProfileID: q.ProfileId, ExpectedStateVersion: admitted.SourceStateVersion,
		ExpectedConfigurationRevision: q.ExpectedConfigurationRevision, CatalogIdentitySHA256: admitted.Catalog.IdentitySHA256, Offset: q.Offset, Limit: q.Limit}
	out := &pb.ReadEnhancementGrantChoicesResponse{ProfileId: q.ProfileId, ConfigurationRevision: q.ExpectedConfigurationRevision,
		CatalogIdentitySha256: admitted.Catalog.IdentitySHA256, Kind: q.Kind, TargetReviewSupported: false}
	if capability, ok := e.RuntimeCatalogReader.(interface{ RuntimeEnhancementTargetReviewSupported() bool }); ok {
		out.TargetReviewSupported = capability.RuntimeEnhancementTargetReviewSupported()
	}
	if q.Kind == pb.EnhancementGrantChoiceKind_ENHANCEMENT_GRANT_CHOICE_KIND_TARGET {
		var result appservice.EnhancementTargetChoicesResult
		if found {
			if linearized.Target == nil {
				return nil, fmt.Errorf("retained target choices projection is missing")
			}
			result = *linearized.Target
		} else {
			result, err = e.Service.ReadEnhancementTargetChoices(ctx, appservice.EnhancementTargetChoicesRequest{ProfileID: q.ProfileId,
				ExpectedStateVersion: admitted.SourceStateVersion, ExpectedConfigurationRevision: q.ExpectedConfigurationRevision,
				CatalogIdentitySHA256: admitted.Catalog.IdentitySHA256, Offset: q.Offset, Limit: q.Limit, Target: targetFilter, ExpectedChoicesRevision: q.ExpectedChoicesRevision})
		}
		if err != nil {
			return nil, enhancementGrantExecutionError(err, field)
		}
		out.SourceStateVersion, err = stateVersionMessage(result.SourceStateVersion)
		if err != nil {
			return nil, err
		}
		out.TotalChoices, out.NextOffset, out.ChoicesRevision, out.TargetReviewSupported = result.TotalChoices, result.NextOffset, result.ChoicesRevision, true
		for _, choice := range result.Choices {
			r := choice.NativeRule
			out.Targets = append(out.Targets, &pb.EnhancementGrantTargetChoice{ObservationRef: choice.ObservationReference, Target: runtimeTargetIdentityMessage(choice.Target),
				IssuedAtUnixMs: choice.IssuedAtUnixMS, ValidUntilUnixMs: choice.ValidUntilUnixMS,
				Rule: &pb.EnhancementGrantRuleChoice{BindingOrdinal: r.BindingOrdinal, RuleSpace: r.RuleSpace, RuleIndex: r.RuleIndex,
					RuleFingerprint: r.RuleFingerprint, Kind: r.RuleKind, Value: r.RuleValue, DescriptorKnown: r.RuleDescriptorKnown,
					OriginalAdapter: r.OriginalAdapter, AdapterKind: r.AdapterKind, AdapterIsGroup: r.AdapterIsGroup, Disposition: string(r.Disposition), Disabled: r.Disabled}})
		}
	} else if q.Kind == pb.EnhancementGrantChoiceKind_ENHANCEMENT_GRANT_CHOICE_KIND_GROUP {
		var result appservice.EnhancementGroupChoicesResult
		if found {
			if linearized.Group == nil {
				return nil, fmt.Errorf("retained group choices projection is missing")
			}
			result = *linearized.Group
		} else {
			result, err = e.Service.ReadEnhancementGroupChoices(ctx, req)
		}
		if err != nil {
			return nil, enhancementGrantExecutionError(err, field)
		}
		out.SourceStateVersion, err = stateVersionMessage(result.SourceStateVersion)
		if err != nil {
			return nil, err
		}
		out.TotalChoices, out.NextOffset = result.TotalGroups, result.NextOffset
		for _, group := range result.Choices {
			out.Groups = append(out.Groups, enhancementGrantGroupChoiceMessage(group))
		}
	} else {
		var result appservice.EnhancementRuleChoicesResult
		if found {
			if linearized.Rule == nil {
				return nil, fmt.Errorf("retained rule choices projection is missing")
			}
			result = *linearized.Rule
		} else {
			result, err = e.Service.ReadEnhancementRuleChoices(ctx, req)
		}
		if err != nil {
			return nil, enhancementGrantExecutionError(err, field)
		}
		out.SourceStateVersion, err = stateVersionMessage(result.SourceStateVersion)
		if err != nil {
			return nil, err
		}
		out.TotalChoices, out.NextOffset = result.TotalBindings, result.NextOffset
		for _, rule := range result.Choices {
			out.Rules = append(out.Rules, &pb.EnhancementGrantRuleChoice{BindingOrdinal: rule.BindingOrdinal, RuleSpace: rule.RuleSpace,
				RuleIndex: rule.RuleIndex, RuleFingerprint: rule.RuleFingerprint, Kind: rule.Kind, Value: rule.Value,
				DescriptorKnown: rule.DescriptorKnown, OriginalAdapter: rule.OriginalAdapter, AdapterKind: rule.AdapterKind,
				AdapterIsGroup: rule.AdapterIsGroup, Disposition: string(rule.Disposition), Disabled: rule.Disabled})
		}
	}
	return &pb.ExecuteResponse{Result: &pb.ExecuteResponse_ReadEnhancementGrantChoices{ReadEnhancementGrantChoices: out}}, nil
}

func (e *Executor) executePreviewEnhancementGrant(ctx context.Context, q *pb.PreviewEnhancementGrantRequest) (*pb.ExecuteResponse, error) {
	const field = "preview_enhancement_grant"
	if q == nil || !enhancementGrantProfileReference(q.ProfileId) || !contentSHA256Pattern.MatchString(q.ExpectedConfigurationRevision) ||
		!contentSHA256Pattern.MatchString(q.CatalogIdentitySha256) || q.Permissions == nil || q.Permissions.WithinOriginalGroup == nil ||
		q.Permissions.DirectToProxy == nil || q.Permissions.ProxyToDirect == nil || q.Permissions.ActiveProbe == nil || q.Permissions.Hedge == nil {
		return nil, invalidRuntimeHostArgument("current references and every independent permission choice must be explicit", field)
	}
	version, err := modelStateVersion(q.ExpectedStateVersion)
	if err != nil {
		return nil, invalidRuntimeHostArgument("committed state version is required", field+".expected_state_version")
	}
	p := q.Permissions
	intent := appservice.EnhancementGrantPermissionIntent{WithinOriginalGroup: cloneEnhancementOptionalBool(p.WithinOriginalGroup),
		OtherGroupNames: append([]string{}, p.OtherGroupNames...), DirectToProxy: cloneEnhancementOptionalBool(p.DirectToProxy),
		ProxyToDirect: cloneEnhancementOptionalBool(p.ProxyToDirect), ActiveProbe: cloneEnhancementOptionalBool(p.ActiveProbe),
		Hedge: cloneEnhancementOptionalBool(p.Hedge), BackgroundHandshake: p.BackgroundHandshake}
	var review appservice.EnhancementGrantReview
	switch scope := q.Scope.(type) {
	case *pb.PreviewEnhancementGrantRequest_Group:
		if scope.Group == nil || !enhancementGrantProfileReference(scope.Group.GroupName) {
			return nil, invalidRuntimeHostArgument("group display reference is required", field+".group")
		}
		review, err = e.Service.PreviewEnhancementGroupGrant(ctx, appservice.EnhancementGroupGrantReviewRequest{ProfileID: q.ProfileId,
			ExpectedStateVersion: version, ExpectedConfigurationRevision: q.ExpectedConfigurationRevision,
			CatalogIdentitySHA256: q.CatalogIdentitySha256, GroupName: scope.Group.GroupName, Permissions: intent})
	case *pb.PreviewEnhancementGrantRequest_Rule:
		if scope.Rule == nil || scope.Rule.BindingOrdinal == nil {
			return nil, invalidRuntimeHostArgument("actual rule occurrence ordinal must be explicit", field+".rule.binding_ordinal")
		}
		review, err = e.Service.PreviewEnhancementRuleGrant(ctx, appservice.EnhancementRuleGrantReviewRequest{ProfileID: q.ProfileId,
			ExpectedStateVersion: version, ExpectedConfigurationRevision: q.ExpectedConfigurationRevision,
			CatalogIdentitySHA256: q.CatalogIdentitySha256, BindingOrdinal: *scope.Rule.BindingOrdinal, Permissions: intent})
	case *pb.PreviewEnhancementGrantRequest_Target:
		if scope.Target == nil || !enhancementGrantProfileReference(scope.Target.ObservationRef) {
			return nil, invalidRuntimeHostArgument("actual native match reference is required", field+".target.observation_ref")
		}
		target, targetErr := modelRuntimeTargetIdentity(scope.Target.Target)
		if targetErr != nil {
			return nil, invalidRuntimeHostArgument("canonical exact target is required", field+".target.target")
		}
		review, err = e.Service.PreviewEnhancementTargetGrant(ctx, appservice.EnhancementTargetGrantReviewRequest{ProfileID: q.ProfileId,
			ExpectedStateVersion: version, ExpectedConfigurationRevision: q.ExpectedConfigurationRevision, CatalogIdentitySHA256: q.CatalogIdentitySha256,
			ObservationReference: scope.Target.ObservationRef, Target: target, Permissions: intent})
	default:
		return nil, invalidRuntimeHostArgument("one group, actual rule or actual-match target reference is required", field+".scope")
	}
	if err != nil {
		return nil, enhancementGrantExecutionError(err, field)
	}
	out := &pb.EnhancementGrantReview{ProfileId: review.ProfileID, ReviewId: review.ReviewID, ReviewSha256: review.ReviewSHA256,
		ConfigurationRevision: review.ConfigurationRevision, CollectionRevision: review.CollectionRevision, SlotRevision: review.SlotRevision,
		ScopeSha256: review.ScopeSHA256, ValidUntilUnixMs: review.ValidUntilUnixMS, Scope: enhancementGrantScopeMessage(review.Scope),
		Permissions: enhancementGrantPermissionsMessage(review.Permissions), OriginalGroup: enhancementGrantGroupChoiceMessage(review.OriginalGroup),
		ReplacesRecordId: review.ReplacesRecordID, ReplacesRecordRevision: review.ReplacesRecordRevision, ReplacesState: review.ReplacesState}
	return &pb.ExecuteResponse{Result: &pb.ExecuteResponse_PreviewEnhancementGrant{PreviewEnhancementGrant: &pb.PreviewEnhancementGrantResponse{Review: out}}}, nil
}

func (e *Executor) executeReadEnhancementGrants(ctx context.Context, q *pb.ReadEnhancementGrantsRequest) (*pb.ExecuteResponse, error) {
	if q == nil || !enhancementGrantProfileReference(q.ProfileId) {
		return nil, invalidRuntimeHostArgument("profile is required", "read_enhancement_grants.profile_id")
	}
	result, err := e.Service.ReadEnhancementGrants(ctx, q.ProfileId)
	if err != nil {
		return nil, enhancementGrantExecutionError(err, "read_enhancement_grants")
	}
	version, err := stateVersionMessage(result.SourceStateVersion)
	if err != nil {
		return nil, err
	}
	out := &pb.ReadEnhancementGrantsResponse{ProfileId: result.ProfileID, SourceStateVersion: version,
		ConfigurationRevision: result.ConfigurationRevision, CollectionRevision: result.CollectionRevision}
	for _, slot := range result.Slots {
		out.Slots = append(out.Slots, &pb.EnhancementGrantSlot{ProfileId: slot.ProfileID, ScopeSha256: slot.ScopeSHA256,
			Revision: slot.Revision, DesiredState: slot.State, Reason: slot.Reason, ChangedAtUnixMs: slot.ChangedAtUnixMS,
			Record: enhancementGrantRecordMessage(slot.Record), SlotRevision: result.SlotRevisions[slot.ScopeSHA256]})
	}
	return &pb.ExecuteResponse{Result: &pb.ExecuteResponse_ReadEnhancementGrants{ReadEnhancementGrants: out}}, nil
}

func enhancementGrantMutationResponse(ref *pb.MutationRef, outcome *appservice.CoreMutationOutcome, profileID string) (*pb.ExecuteResponse, error) {
	r := outcome.EnhancementGrant
	if r == nil || r.ProfileID != profileID {
		return nil, fmt.Errorf("Core enhancement grant receipt is missing or mismatched")
	}
	receipt, err := mutationReceipt(ref, outcome)
	if err != nil {
		return nil, err
	}
	out := &pb.EnhancementGrantMutationResponse{Mutation: receipt, Result: enhancementGrantMutationMessage(r)}
	if ref.GetOperation() == pb.Operation_OPERATION_CONFIRM_ENHANCEMENT_GRANT {
		return &pb.ExecuteResponse{Result: &pb.ExecuteResponse_ConfirmEnhancementGrant{ConfirmEnhancementGrant: out}}, nil
	}
	return &pb.ExecuteResponse{Result: &pb.ExecuteResponse_RevokeEnhancementGrant{RevokeEnhancementGrant: out}}, nil
}

func enhancementGrantMutationMessage(r *appservice.EnhancementGrantMutationResult) *pb.EnhancementGrantMutationResult {
	if r == nil {
		return nil
	}
	return &pb.EnhancementGrantMutationResult{ProfileId: r.ProfileID, RecordId: r.RecordID, Revision: r.Revision,
		RecordSha256: r.RecordSHA256, SlotRevision: r.SlotRevision, CollectionEpoch: r.Epoch, DesiredState: r.State}
}

func enhancementGrantExecutionError(err error, field string) error {
	if suffix := appservice.EnhancementGrantReadRejectionFieldSuffix(err); suffix != "" {
		field += "." + suffix
	}
	switch {
	case errors.Is(err, appservice.ErrEnhancementGrantReview), errors.Is(err, appservice.ErrEnhancementGrantState), errors.Is(err, appservice.ErrRuntimeCatalogFence):
		return executionError{code: pb.ErrorCode_ERROR_CODE_CONFLICT, message: "enhancement grant references changed or review expired; read and review again", field: field}
	case errors.Is(err, appservice.ErrRuntimeCatalogSource):
		return executionError{code: pb.ErrorCode_ERROR_CODE_FAILED_PRECONDITION, message: "enhancement grant needs a current trusted native source", field: field}
	case errors.Is(err, appservice.ErrRuntimeCatalogCapacity):
		return executionError{code: pb.ErrorCode_ERROR_CODE_UNAVAILABLE, message: "enhancement source capacity exceeded", field: field}
	default:
		return err
	}
}

func enhancementGrantProfileReference(value string) bool {
	return value != "" && len(value) <= 256 && strings.TrimSpace(value) == value && !strings.ContainsAny(value, "\x00\r\n")
}

func cloneEnhancementOptionalBool(p *bool) *bool {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func enhancementGrantGroupChoiceMessage(g appservice.EnhancementGrantOriginalGroup) *pb.EnhancementGrantGroupChoice {
	return &pb.EnhancementGrantGroupChoice{Name: g.Name, Kind: g.Kind, Strategy: g.Strategy, SelectionMode: g.SelectionMode,
		RawSelected: g.RawSelected, EffectiveMemberCount: g.EffectiveMemberCount}
}
func enhancementGrantGroupMessage(g model.EnhancementGrantGroupBinding) *pb.EnhancementGrantGroupBinding {
	return &pb.EnhancementGrantGroupBinding{Name: g.Name, SemanticSha256: g.SemanticSHA256, MemberSetSha256: g.MemberSetSHA256}
}
func enhancementGrantRuleMessage(r model.EnhancementGrantRuleBinding) *pb.EnhancementGrantRuleBinding {
	out := &pb.EnhancementGrantRuleBinding{RuleSpace: r.RuleSpace, BindingOrdinal: r.BindingOrdinal, RuleFingerprint: r.RuleFingerprint,
		Kind: r.Kind, Value: r.Value, OriginalAdapterType: r.OriginalAdapterType, OriginalAdapter: r.OriginalAdapter,
		OriginalAdapterSha256: r.OriginalAdapterSHA256, RuleProviderSemanticSha256: r.RuleProviderSemanticSHA256}
	if r.OriginalGroup != nil {
		out.OriginalGroup = enhancementGrantGroupMessage(*r.OriginalGroup)
	}
	return out
}
func enhancementGrantScopeMessage(s model.EnhancementGrantScope) *pb.EnhancementGrantScope {
	out := &pb.EnhancementGrantScope{}
	switch s.Kind {
	case "group":
		if s.Group != nil {
			out.Scope = &pb.EnhancementGrantScope_Group{Group: enhancementGrantGroupMessage(*s.Group)}
		}
	case "rule":
		if s.Rule != nil {
			out.Scope = &pb.EnhancementGrantScope_Rule{Rule: enhancementGrantRuleMessage(*s.Rule)}
		}
	case "target":
		if t := s.Target; t != nil {
			out.Scope = &pb.EnhancementGrantScope_Target{Target: &pb.EnhancementGrantTargetBinding{Kind: t.Kind, Value: t.Value,
				Port: uint32(t.Port), Protocol: t.Protocol, Family: t.Family, Rule: enhancementGrantRuleMessage(t.Rule)}}
		}
	}
	return out
}
func enhancementGrantPermissionsMessage(p model.EnhancementGrantPermissions) *pb.EnhancementGrantPermissions {
	out := &pb.EnhancementGrantPermissions{WithinOriginalGroup: cloneEnhancementOptionalBool(p.WithinOriginalGroup),
		DirectToProxy: cloneEnhancementOptionalBool(p.DirectToProxy), ProxyToDirect: cloneEnhancementOptionalBool(p.ProxyToDirect),
		ActiveProbe: cloneEnhancementOptionalBool(p.ActiveProbe), Hedge: cloneEnhancementOptionalBool(p.Hedge), BackgroundHandshake: p.BackgroundHandshake}
	for _, g := range p.OtherGroups {
		out.OtherGroups = append(out.OtherGroups, enhancementGrantGroupMessage(g))
	}
	return out
}
func enhancementGrantRecordMessage(r *model.EnhancementGrantRecord) *pb.EnhancementGrantRecord {
	if r == nil {
		return nil
	}
	return &pb.EnhancementGrantRecord{SchemaVersion: r.SchemaVersion, RecordId: r.ID, Revision: r.Revision, IdentitySha256: r.IdentitySHA256,
		Source: &pb.EnhancementGrantSource{ProfileId: r.Source.ProfileID, ContentSha256: r.Source.ContentSHA256, ConfigurationRevision: r.Source.ConfigurationRevision},
		Scope:  enhancementGrantScopeMessage(r.Scope), Permissions: enhancementGrantPermissionsMessage(r.Permissions), Origin: r.Origin,
		ReviewSha256: r.ReviewSHA256, CreatedAtUnixMs: r.CreatedAtUnixMS, ExpiresAtUnixMs: r.ExpiresAtUnixMS}
}
