package controlv1

import (
	"fmt"

	"github.com/seanbao/netpilot/internal/appservice"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
)

// Projection only: none of these detached fields reconstructs a grant, a
// prepared adapter or an installation receipt. In particular no scoped field
// is put into a legacy graph, PathRef or global learning epoch.
func temporaryScopedPublicationMessage(v appservice.RuntimeCatalogPublication) *pb.RuntimeEnhancementTargetCachePublication {
	return &pb.RuntimeEnhancementTargetCachePublication{OwnerEpoch: v.OwnerEpoch, ArtifactSha256: v.ArtifactSHA256,
		NativeEpoch: v.NativeEpoch, RuleRevision: v.RuleRevision, ProxyRevision: v.ProxyRevision}
}

func temporaryScopedCandidateMessage(v appservice.RuntimeTemporaryTargetScopedCandidate) *pb.RuntimeTemporaryTargetScopedCandidate {
	r := &pb.RuntimeTemporaryTargetScopedCandidate{CandidateReference: v.CandidateReference, Direction: v.Direction,
		RootName: v.RootName, RootRuntimeIdentity: v.RootRuntimeIdentity, LeafName: v.LeafName,
		AdapterChain: append([]string(nil), v.NativeChain.AdapterChain...)}
	for _, edge := range v.NativeChain.Generations {
		r.Generations = append(r.Generations, &pb.RuntimeTemporaryTargetScopedChainGeneration{
			ObjectIdentity: edge.ObjectIdentity, ChildIdentity: edge.ChildIdentity, Generation: edge.Generation})
	}
	return r
}

func runtimeTemporaryTargetScopedContextMessage(v *appservice.RuntimeTemporaryTargetScopedContext) *pb.RuntimeTemporaryTargetScopedContext {
	if v == nil {
		return nil
	}
	g, source := v.Grant, v.Source
	index := source.Rule.RuleIndex // Actual native index, never BindingOrdinal.
	r := &pb.RuntimeTemporaryTargetScopedContext{SchemaVersion: source.SchemaVersion,
		Grant: &pb.RuntimeTemporaryTargetScopedGrant{ProfileId: g.ProfileID, ProfileContentSha256: g.ProfileContentSHA256,
			ConfigurationRevision: g.ConfigurationRevision, RecordId: g.RecordID, RecordRevision: g.RecordRevision,
			RecordSha256: g.RecordSHA256, CollectionRevision: g.CollectionRevision, SlotRevision: g.SlotRevision,
			ScopeSha256: g.ScopeSHA256, CatalogIdentitySha256: g.CatalogIdentitySHA256,
			Publication: temporaryScopedPublicationMessage(g.Publication), IssuedAtUnixMs: g.IssuedAtUnixMS, ValidUntilUnixMs: g.ValidUntilUnixMS},
		CaptureReference: source.CaptureReference, ObservationReference: source.ObservationReference,
		Target: runtimeTargetIdentityMessage(source.Target.Identity), RuleSpace: source.Rule.RuleSpace,
		BindingOrdinal: source.Rule.BindingOrdinal, ActualRuleIndex: &index, RuleFingerprint: source.Rule.RuleFingerprint,
		OriginalAdapter: source.Rule.OriginalAdapter, NetworkContextId: source.NetworkContextID, DnsContextId: source.DNSContextID,
		Publication: temporaryScopedPublicationMessage(source.Publication), IssuedAtUnixMs: source.IssuedAtUnixMS,
		ValidUntilUnixMs: source.ValidUntilUnixMS, HostSource: string(source.Target.Source), HostConfidence: string(source.Target.Confidence),
		DnsValidUntilUnixMs: source.Target.DNSValidUntilUnixMS, OriginalCandidateReference: source.OriginalCandidateReference,
		OriginalDirection: source.OriginalDirection, CatalogCaptureId: source.CatalogCaptureID, EnhancementCaptureId: source.EnhancementCaptureID,
		OriginalObservedAtUnixMs: source.OriginalObservedAtUnixMS, ObservationValidUntilUnixMs: source.ObservationValidUntilUnixMS,
		Observation: &pb.RuntimeTemporaryTargetScopedObservation{AttemptReference: source.Observation.AttemptReference,
			StartedAtUnixMs: source.Observation.StartedAtUnixMS, SettledAtUnixMs: source.Observation.SettledAtUnixMS,
			DialOutcome: source.Observation.DialOutcome, OriginalDestinationIp: source.Observation.OriginalDestinationIP,
			DestinationIp: source.Observation.DestinationIP, DestinationIsFakeIp: source.Observation.DestinationIsFakeIP}}
	for _, candidate := range v.Candidates {
		r.Candidates = append(r.Candidates, temporaryScopedCandidateMessage(candidate))
	}
	if v.SelectedCandidate != nil {
		r.SelectedCandidate = temporaryScopedCandidateMessage(*v.SelectedCandidate)
	}
	for _, address := range v.VerifiedAddresses {
		r.VerifiedAddresses = append(r.VerifiedAddresses, &pb.RuntimeTemporaryTargetVerifiedAddress{Address: address.Address,
			VerificationIdentitySha256: address.VerificationIdentitySHA256, VerifiedAtUnixMs: address.VerifiedAtUnixMS, ValidUntilUnixMs: address.ValidUntilUnixMS})
	}
	return r
}

func runtimeTemporaryTargetScopedRecordMessage(stored appservice.RuntimeTemporaryTargetRouteStoredRecord, slot string, observed int64) (*pb.RuntimeTemporaryTargetRouteRecord, error) {
	r := stored.Scoped
	if r == nil || r.Source.SelectedCandidate == nil {
		return nil, fmt.Errorf("scoped temporary route is missing its reviewed candidate")
	}
	result := &pb.RuntimeTemporaryTargetRouteRecord{RecordId: r.RecordID, RecordRevision: stored.Revision,
		RecordSha256: r.IdentitySHA256, SlotRevision: slot, State: runtimeTemporaryTargetStateMessage(stored.State),
		ReasonCode: "temporary_" + stored.State, Mode: "exclusive_path", CreatedAtUnixMs: r.CreatedAtUnixMS,
		ExpiresAtUnixMs: r.ExpiresAtUnixMS, ExecutionStatus: temporaryTargetExecutionUnavailable(observed),
		Scoped: &pb.RuntimeTemporaryTargetScopedRecord{SchemaVersion: r.SchemaVersion, RecordId: r.RecordID,
			Revision: r.Revision, IdentitySha256: r.IdentitySHA256, ProfileId: r.ProfileID,
			CreatedAtUnixMs: r.CreatedAtUnixMS, ExpiresAtUnixMs: r.ExpiresAtUnixMS, Source: runtimeTemporaryTargetScopedContextMessage(&r.Source)}}
	for _, use := range stored.ScopedRecentUses {
		result.ScopedRecentUses = append(result.ScopedRecentUses, &pb.RuntimeTemporaryTargetScopedUse{SchemaVersion: use.SchemaVersion,
			AttemptReference: use.AttemptReference, RecordId: use.RecordID, RecordRevision: use.RecordRevision, RecordSha256: use.RecordSHA256,
			StartedAtUnixMs: use.StartedAtUnixMS, SettledAtUnixMs: use.SettledAtUnixMS, DialOutcome: use.DialOutcome,
			CandidateReference: use.CandidateReference, AdapterChain: append([]string(nil), use.AdapterChain...),
			OriginalDestinationIp: use.OriginalDestinationIP, DestinationIp: use.DestinationIP, DestinationIsFakeIp: use.DestinationIsFakeIP,
			UploadBytes: use.UploadBytes, DownloadBytes: use.DownloadBytes})
	}
	return result, nil
}

func temporaryStoredRecordIdentity(stored appservice.RuntimeTemporaryTargetRouteStoredRecord) string {
	if stored.Scoped != nil {
		return stored.Scoped.RecordID
	}
	return stored.Record.RecordID
}
