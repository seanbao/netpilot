package controlv1

import (
	"github.com/seanbao/netpilot/internal/appservice"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
)

// All fields below are detached read-only facts. This mapper never selects a
// path, resolves a node name, issues a trial or reconstructs private custody.
func enhancementTargetCacheSourceMessage(v appservice.RuntimeEnhancementTargetCacheSource) *pb.RuntimeEnhancementTargetCacheSource {
	return &pb.RuntimeEnhancementTargetCacheSource{ConfigurationRevision: v.ConfigurationRevision,
		CatalogIdentitySha256: v.CatalogIdentitySHA256, RecordSha256: v.RecordSHA256, ScopeSha256: v.ScopeSHA256,
		RuleSpace: v.RuleSpace, BindingOrdinal: v.BindingOrdinal, RuleFingerprint: v.RuleFingerprint,
		OriginalAdapter: v.OriginalAdapter, NetworkContextId: v.NetworkContextID, DnsContextId: v.DNSContextID,
		Publication: &pb.RuntimeEnhancementTargetCachePublication{OwnerEpoch: v.Publication.OwnerEpoch,
			ArtifactSha256: v.Publication.ArtifactSHA256, NativeEpoch: v.Publication.NativeEpoch,
			RuleRevision: v.Publication.RuleRevision, ProxyRevision: v.Publication.ProxyRevision}}
}

func enhancementTransferPathMessage(v appservice.RuntimeEnhancementTargetTransferPathSummary) *pb.RuntimeEnhancementTargetTransferPathSummary {
	return &pb.RuntimeEnhancementTargetTransferPathSummary{IdentityKind: v.IdentityKind, CandidateIdentity: v.CandidateIdentity,
		Direction: v.Direction, SampleCount: v.SampleCount, TrialSampleCount: v.TrialSampleCount,
		LowerBytesPerSecond: v.LowerBytesPerSecond, UpperBytesPerSecond: v.UpperBytesPerSecond,
		FirstObservedUnixMs: v.FirstObservedUnixMS, LastObservedUnixMs: v.LastObservedUnixMS,
		MinSampleDurationMs: v.MinSampleDurationMS, MaxSampleDurationMs: v.MaxSampleDurationMS,
		ConsistentIdentity: v.ConsistentIdentity, AdapterChain: append([]string(nil), v.AdapterChain...),
		RequestedAddress: v.RequestedAddress, DestinationIsFakeIp: v.DestinationIsFakeIP}
}

func copyEnhancementTransferScalar[T any](v *T) *T {
	if v == nil {
		return nil
	}
	copy := *v
	return &copy
}

func enhancementTransferCurrentMessage(v *appservice.RuntimeEnhancementTargetTransferCurrent) *pb.RuntimeEnhancementTargetTransferCurrent {
	if v == nil {
		return nil
	}
	out := &pb.RuntimeEnhancementTargetTransferCurrent{SourceCurrent: copyEnhancementTransferScalar(v.SourceCurrent),
		PermissionCurrent: copyEnhancementTransferScalar(v.PermissionCurrent), ReceiptCustodyCurrent: copyEnhancementTransferScalar(v.ReceiptCustodyCurrent),
		ObservedAtUnixMs: v.ObservedAtUnixMS}
	if b := v.Trial; b != nil {
		out.Trial = &pb.RuntimeEnhancementTrialBudgetObservation{IdentitySha256: b.IdentitySHA256, ObservedAtUnixMs: b.ObservedAtUnixMS,
			UsedConnections: copyEnhancementTransferScalar(b.UsedConnections), ActiveConnections: copyEnhancementTransferScalar(b.ActiveConnections),
			RemainingConnections: copyEnhancementTransferScalar(b.RemainingConnections), Retired: copyEnhancementTransferScalar(b.Retired)}
	}
	return out
}

func enhancementTransferContinuationMessage(v *appservice.RuntimeEnhancementTargetTransferContinuation) *pb.RuntimeEnhancementTargetTransferContinuation {
	if v == nil {
		return nil
	}
	out := &pb.RuntimeEnhancementTargetTransferContinuation{Generation: v.Generation, Phase: v.Phase,
		CurrentComparisonIdentitySha256: v.CurrentComparisonIdentitySHA256, RequestedDestinationRelation: v.RequestedDestinationRelation,
		FirstRetiredAtUnixMs: v.FirstRetiredAtUnixMS, ValidUntilUnixMs: v.ValidUntilUnixMS, ComparisonValidUntilUnixMs: v.ComparisonValidUntilUnixMS,
		LastWithdrawalIdentitySha256: v.LastWithdrawalIdentitySHA256, LastWithdrawalGeneration: v.LastWithdrawalGeneration, LastWithdrawalAtUnixMs: v.LastWithdrawalAtUnixMS}
	for _, c := range v.Latest {
		out.Latest = append(out.Latest, &pb.RuntimeEnhancementTargetTransferContinuationCohort{Source: c.Source, SealedGeneration: c.SealedGeneration, Path: enhancementTransferPathMessage(c.Path)})
	}
	for _, p := range v.Pending {
		out.Pending = append(out.Pending, enhancementTransferPathMessage(p))
	}
	return out
}

func enhancementTargetTransferMessage(v *appservice.RuntimeEnhancementTargetTransferEvidence) *pb.RuntimeEnhancementTargetTransferEvidence {
	if v == nil {
		return nil
	}
	out := &pb.RuntimeEnhancementTargetTransferEvidence{State: v.State, CreatedAtUnixMs: v.CreatedAtUnixMS,
		ValidUntilUnixMs: v.ValidUntilUnixMS, ComparisonIdentitySha256: v.ComparisonIdentitySHA256, HistoricalOnly: v.HistoricalOnly,
		RequestedDestinationRelation: v.RequestedDestinationRelation, Current: enhancementTransferCurrentMessage(v.Current), ReviewContinuation: enhancementTransferContinuationMessage(v.ReviewContinuation)}
	for _, p := range v.Paths {
		out.Paths = append(out.Paths, enhancementTransferPathMessage(p))
	}
	for _, p := range v.ReviewPaths {
		out.ReviewPaths = append(out.ReviewPaths, enhancementTransferPathMessage(p))
	}
	if t := v.Trial; t != nil {
		out.Trial = &pb.RuntimeEnhancementTargetTransferTrialSummary{IdentitySha256: t.IdentitySHA256, DecisionTrialIdentitySha256: t.DecisionTrialIdentitySHA256,
			BaselineIdentity: t.BaselineIdentity, CandidateIdentity: t.CandidateIdentity, IssuedAtUnixMs: t.IssuedAtUnixMS,
			ValidUntilUnixMs: t.ValidUntilUnixMS, MaxNewConnections: t.MaxNewConnections, MaxConcurrentConnections: t.MaxConcurrentConnections, DialTimeoutMs: t.DialTimeoutMS}
	}
	if w := v.Withdrawal; w != nil {
		out.Withdrawal = &pb.RuntimeEnhancementTargetTransferWithdrawal{ReasonCode: w.ReasonCode, AttemptId: w.AttemptID,
			ComparisonIdentitySha256: w.ComparisonIdentitySHA256, ObservedAtUnixMs: w.ObservedAtUnixMS}
	}
	for _, a := range v.Adoptions {
		out.Adoptions = append(out.Adoptions, &pb.RuntimeEnhancementTargetTransferAdoption{AttemptId: a.AttemptID, Stage: a.Stage,
			CandidateIdentity: a.CandidateIdentity, ObservedAtUnixMs: a.ObservedAtUnixMS, AdapterChain: append([]string(nil), a.AdapterChain...),
			UploadBytes: a.UploadBytes, DownloadBytes: a.DownloadBytes, Selection: &pb.RuntimeEnhancementTargetSelectionFacts{
				RankBasis: a.Selection.RankBasis, ActualAttemptLane: a.Selection.ActualAttemptLane,
				SelectedCandidateIdentity: a.Selection.SelectedCandidateIdentity, ComparisonIdentitySha256: a.Selection.ComparisonIdentitySHA256,
				TrialIdentitySha256: a.Selection.TrialIdentitySHA256}})
	}
	return out
}

// Observation timestamps tell the user when current status was read. They do
// not change any visible state, source, quota or actual-use fact and therefore
// do not make an otherwise unchanged page fence churn with wall-clock time.
func stripEnhancementTransferReadTimestamps(entry *pb.RuntimeEnhancementTargetCacheEntry) {
	if entry.GetTransfer().GetCurrent() == nil {
		return
	}
	c := entry.Transfer.Current
	c.ObservedAtUnixMs = 0
	if c.Trial != nil {
		c.Trial.ObservedAtUnixMs = 0
	}
}
