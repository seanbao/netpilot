package controlv1

import (
	"github.com/seanbao/netpilot/internal/appservice"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/routing"
	"github.com/seanbao/netpilot/internal/rulerepair"
)

func scopedPersistentRoleMessage(v rulerepair.ScopedPersistentRouteRole) *pb.RuntimeScopedPersistentRouteRole {
	return &pb.RuntimeScopedPersistentRouteRole{SourceKind: v.SourceKind, Name: v.Name, Kind: v.Kind, ConfigurationSha256: v.ConfigurationSHA256,
		SemanticSha256: v.SemanticSHA256, MemberSetSha256: v.MemberSetSHA256, ProviderName: v.ProviderName}
}
func scopedPersistentRecipeMessage(v rulerepair.ScopedPersistentPathRecipe) *pb.RuntimeScopedPersistentPathRecipe {
	r := &pb.RuntimeScopedPersistentPathRecipe{SchemaVersion: v.SchemaVersion, Kind: v.Kind, OriginalRoot: scopedPersistentRoleMessage(v.OriginalRoot), SelectedRoot: scopedPersistentRoleMessage(v.SelectedRoot),
		NestedBehavior: v.NestedBehavior, OriginalDirection: v.OriginalDirection, SelectedDirection: v.SelectedDirection, IdentitySha256: v.IdentitySHA256}
	if v.FirstMember != nil {
		r.FirstMember = scopedPersistentRoleMessage(*v.FirstMember)
	}
	return r
}
func scopedPersistentAnchorMessage(v rulerepair.ScopedPersistentRuleAnchor) *pb.RuntimeScopedPersistentRuleAnchor {
	return &pb.RuntimeScopedPersistentRuleAnchor{BindingOrdinal: v.BindingOrdinal, RuleSpace: v.RuleSpace, RuleIndex: v.RuleIndex, RuleFingerprint: v.RuleFingerprint,
		ResolutionKind: string(v.ResolutionKind), OriginalAdapter: v.OriginalAdapter, Disposition: v.Disposition}
}
func scopedPersistentVerificationMessage(v routing.TargetVerificationResult) *pb.RuntimeTargetVerificationResult {
	r := &pb.RuntimeTargetVerificationResult{Path: v.Path, Target: runtimeTargetIdentityMessage(v.Target), ContextValid: v.ContextValid, ElapsedMs: v.ElapsedMS,
		ReadBytes: uint32(v.ReadBytes), WrittenBytes: uint32(v.WrittenBytes), CertificateSha256: v.CertificateSHA256, BodyComplete: v.BodyComplete,
		HttpContractId: v.HTTPContractID, HttpStatus: uint32(v.HTTPStatus), BodyBytes: uint32(v.BodyBytes), BodySha256: v.BodySHA256}
	for _, l := range v.Layers {
		r.Layers = append(r.Layers, &pb.RuntimeTargetVerificationLayer{Name: l.Name, Outcome: l.Outcome, Failure: l.Failure})
	}
	if v.NegotiatedALPN != "" {
		r.NegotiatedAlpn = &v.NegotiatedALPN
	}
	if v.QUICHandshakeMS != 0 {
		r.QuicHandshakeMs = &v.QUICHandshakeMS
	}
	return r
}
func scopedPersistentReviewMessage(v *rulerepair.ScopedPersistentRepairPreview) *pb.RuntimeScopedPersistentRepairReview {
	if v == nil {
		return nil
	}
	e := v.Evidence
	evidence := &pb.RuntimeScopedPersistentEvidence{IdentitySha256: e.IdentitySHA256, ComparisonReference: e.ComparisonReference, ManualAuthorizationReference: e.ManualAuthorizationReference,
		ObservationReference: e.ObservationReference, AttemptReference: e.AttemptReference, OriginalCandidateReference: e.OriginalCandidateReference, SelectedCandidateReference: e.SelectedCandidateReference,
		Target: runtimeTargetIdentityMessage(e.Target.Identity), DestinationIp: e.Target.Address, Original: scopedPersistentVerificationMessage(e.Original), Selected: scopedPersistentVerificationMessage(e.Selected),
		VerifiedAtUnixMs: e.VerifiedAtUnixMS, ValidUntilUnixMs: e.ValidUntilUnixMS}
	if e.HTTP != nil {
		evidence.HttpContract = &pb.RuntimeTargetVerificationHTTPContract{Path: e.HTTP.Path, StatusCode: uint32(e.HTTP.StatusCode), BodySha256: e.HTTP.BodySHA256, BodyLimit: uint32(e.HTTP.BodyLimit)}
	}
	r := &pb.RuntimeScopedPersistentRepairReview{SchemaVersion: v.SchemaVersion, ProfileId: v.ProfileID, ProfileContentSha256: v.ProfileContentSHA256, ConfigurationRevision: v.ConfigurationRevision,
		SourceBindingSha256: v.SourceBindingSHA256, Rule: scopedPersistentAnchorMessage(v.Rule), Recipe: scopedPersistentRecipeMessage(v.Recipe), Scope: persistentRepairScopeMessage(v.Scope),
		Permissions: &pb.RuntimeScopedPersistentPermissions{WithinOriginalGroup: v.Permissions.WithinOriginalGroup, AllowSelectedOtherRoot: v.Permissions.AllowSelectedOtherRoot, DirectToProxy: v.Permissions.DirectToProxy, ProxyToDirect: v.Permissions.ProxyToDirect},
		Evidence:    evidence, ScopeExpanded: v.ScopeExpanded, NewConnectionsOnly: v.NewConnectionsOnly, BusinessCompletion: v.BusinessCompletion, CreatedAtUnixMs: v.CreatedAtUnixMS, ReviewUntilUnixMs: v.ReviewUntilUnixMS, IdentitySha256: v.IdentitySHA256}
	for _, b := range v.ProviderBindings {
		r.ProviderBindings = append(r.ProviderBindings, &pb.RuntimeScopedPersistentProviderBinding{Name: b.Name, ContentRevision: b.ContentRevision})
	}
	return r
}
func scopedPersistentRecordMessage(v *rulerepair.ScopedPersistentRepairRecord) *pb.RuntimeScopedPersistentRepairRecord {
	if v == nil {
		return nil
	}
	return &pb.RuntimeScopedPersistentRepairRecord{SchemaVersion: v.SchemaVersion, RecordId: v.ID, SavedRevision: v.Revision, SavedAtUnixMs: v.SavedAtUnixMS, Origin: v.Origin,
		Reviewed: scopedPersistentReviewMessage(&v.Reviewed), IdentitySha256: v.IdentitySHA256}
}
func scopedPersistentUseMessage(v appservice.RuntimePersistentRepairScopedUseFacts) *pb.RuntimeScopedPersistentRepairUse {
	return &pb.RuntimeScopedPersistentRepairUse{AttemptReference: v.AttemptReference, RecordId: v.RecordID, SavedRecordRevision: v.RecordRevision, ActivationRevision: v.ActivationRevision,
		CollectionEpoch: v.CollectionEpoch, RecordSha256: v.RecordSHA256, Rule: scopedPersistentAnchorMessage(v.Rule), Target: runtimeTargetIdentityMessage(v.Target), DestinationIp: v.DestinationIP,
		DestinationIsFakeIp: v.DestinationIsFakeIP, AdapterChain: append([]string(nil), v.AdapterChain...), StartedAtUnixMs: v.StartedAtUnixMS, EndedAtUnixMs: v.EndedAtUnixMS,
		UploadBytes: v.UploadBytes, DownloadBytes: v.DownloadBytes, Outcome: v.Outcome}
}
