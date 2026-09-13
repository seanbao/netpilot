package controlv1

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
	"google.golang.org/protobuf/proto"
)

func runtimeTargetIdentityMessage(value routing.TargetIdentity) *contractv1.RuntimeTargetIdentity {
	return &contractv1.RuntimeTargetIdentity{Kind: string(value.Kind), Value: value.Value, Port: uint32(value.Port), Protocol: string(value.Protocol), Family: string(value.Family)}
}
func modelRuntimeTargetIdentity(value *contractv1.RuntimeTargetIdentity) (routing.TargetIdentity, error) {
	if value == nil || value.GetPort() > math.MaxUint16 {
		return routing.TargetIdentity{}, routing.ErrInvalidTarget
	}
	result := routing.TargetIdentity{Kind: routing.TargetKind(value.GetKind()), Value: value.GetValue(), Port: uint16(value.GetPort()), Protocol: routing.TargetProtocol(value.GetProtocol()), Family: routing.TargetAddressFamily(value.GetFamily())}
	return result, routing.ValidateTargetIdentity(result)
}

func runtimeTargetAddressFilterMessage(value *routing.TargetAddressFilter) *contractv1.RuntimeTargetAddressFilter {
	if value == nil {
		return nil
	}
	return &contractv1.RuntimeTargetAddressFilter{Kind: string(value.Kind), Value: value.Value, Port: uint32(value.Port)}
}

func modelRuntimeTargetAddressFilter(value *contractv1.RuntimeTargetAddressFilter) (*routing.TargetAddressFilter, error) {
	if value == nil {
		return nil, nil
	}
	if value.Port > math.MaxUint16 {
		return nil, routing.ErrInvalidTarget
	}
	filter := &routing.TargetAddressFilter{Kind: routing.TargetKind(value.Kind), Value: value.Value, Port: uint16(value.Port)}
	return filter, filter.Validate()
}

func (e *Executor) executeReadRuntimeTargetEvidence(ctx context.Context, request *contractv1.ReadRuntimeTargetEvidenceRequest, now time.Time) (*contractv1.ExecuteResponse, error) {
	const prefix = "read_runtime_target_evidence"
	req := appservice.RuntimeTargetPageRequest{}
	switch selector := request.GetSelector().(type) {
	case *contractv1.ReadRuntimeTargetEvidenceRequest_FirstPage:
		if selector.FirstPage == nil {
			return nil, invalidRuntimeHostArgument("first-page selector is missing", prefix+".first_page")
		}
		value := selector.FirstPage
		address, err := modelRuntimeTargetAddressFilter(value.Address)
		if err != nil || address != nil && value.Target != nil {
			return nil, invalidRuntimeHostArgument("address filter is invalid or combined with a target", prefix+".first_page.address")
		}
		req.First = &appservice.RuntimeTargetPageFirst{ProfileID: value.GetProfileId(), PageSize: value.GetPageSize(), Address: address}
		if value.Target != nil {
			target, err := modelRuntimeTargetIdentity(value.Target)
			if err != nil {
				return nil, invalidRuntimeHostArgument("target identity is invalid", prefix+".first_page.target")
			}
			req.First.Target = &target
		}
		if value.MinimumStateVersion != nil {
			version, err := modelStateVersion(value.MinimumStateVersion)
			if err != nil {
				return nil, invalidRuntimeHostArgument("minimum state version is invalid", prefix+".first_page.minimum_state_version")
			}
			req.First.MinimumStateVersion = &version
		}
		if value.NetworkContext != nil {
			network, err := modelRuntimeNetworkContext(value.NetworkContext)
			if err != nil {
				return nil, invalidRuntimeHostArgument("network observation is invalid", prefix+".first_page.network_context")
			}
			req.First.NetworkContext = network
		}
	case *contractv1.ReadRuntimeTargetEvidenceRequest_PageToken:
		req.PageToken = selector.PageToken
	default:
		return nil, invalidRuntimeHostArgument("one page selector is required", prefix)
	}
	page, err := e.Service.ListRuntimeTargetEvidencePage(ctx, req, now)
	if err != nil {
		switch {
		case errors.Is(err, appservice.ErrRuntimeTargetPageRequest):
			return nil, invalidRuntimeHostArgument("target page selector or size is invalid", prefix)
		case errors.Is(err, appservice.ErrRuntimeTargetPageToken):
			return nil, executionError{code: contractv1.ErrorCode_ERROR_CODE_FAILED_PRECONDITION, message: "target evidence page expired; restart from the first page", field: prefix + ".page_token"}
		case errors.Is(err, appservice.ErrRuntimeTargetPageCapacity):
			return nil, executionError{code: contractv1.ErrorCode_ERROR_CODE_UNAVAILABLE, message: "target evidence snapshot capacity is exhausted", retryable: true, field: prefix}
		case errors.Is(err, appservice.ErrRuntimeTargetPageMinimumVersion):
			return nil, executionError{code: contractv1.ErrorCode_ERROR_CODE_CONFLICT, message: "target evidence snapshot is older than the required state", retryable: true, field: prefix + ".first_page.minimum_state_version"}
		default:
			return nil, runtimeTargetExecutionError(err, prefix)
		}
	}
	response, err := runtimeTargetPageMessage(page)
	if err != nil {
		return nil, err
	}
	return &contractv1.ExecuteResponse{Result: &contractv1.ExecuteResponse_ReadRuntimeTargetEvidence{ReadRuntimeTargetEvidence: response}}, nil
}

func runtimeTargetPageMessage(page *appservice.RuntimeTargetEvidencePage) (*contractv1.ReadRuntimeTargetEvidenceResponse, error) {
	if page == nil {
		return nil, fmt.Errorf("Core target page is missing")
	}
	version, err := stateVersionMessage(page.SourceStateVersion)
	if err != nil {
		return nil, err
	}
	response := &contractv1.ReadRuntimeTargetEvidenceResponse{ProfileId: page.ProfileID, SourceStateVersion: version, ConfigurationRevision: page.ConfigurationRevision,
		ScopeStatus: page.ScopeStatus, CurrentNetworkVerified: page.CurrentNetworkVerified, TargetFound: page.TargetFound, SnapshotId: page.SnapshotID,
		SnapshotUnixMs: page.SnapshotUnixMS, Offset: page.Offset, TotalRetainedItems: page.TotalRetainedItems, NextPageToken: page.NextPageToken, Complete: page.Complete,
		ObservationOnly: page.ObservationOnly, SelectedAddress: runtimeTargetAddressFilterMessage(page.SelectedAddress),
		Retention: &contractv1.RuntimeTargetRetention{TargetLimit: page.Retention.TargetLimit, TargetPathLimit: page.Retention.TargetPathLimit,
			EventsPerTargetPathLimit: page.Retention.EventsPerTargetPathLimit, RawEventLimit: page.Retention.RawEventLimit,
			CapacitySaturated: page.Retention.CapacitySaturated, HistoryTrimmed: page.Retention.HistoryTrimmed, RawRetentionSaturated: page.Retention.RawRetentionSaturated, RetainedScopeOnly: page.Retention.RetainedScopeOnly}}
	if page.SelectedTarget != nil {
		response.SelectedTarget = runtimeTargetIdentityMessage(*page.SelectedTarget)
		if page.SelectedTarget.Protocol == routing.TargetTCP || page.SelectedTarget.Protocol == routing.TargetUDP {
			if page.TransferControl == nil {
				return nil, fmt.Errorf("Core exact target page omitted transfer control")
			}
			paused := page.TransferControl.Paused
			response.TransferControl = &contractv1.RuntimeTargetTransferControl{Revision: page.TransferControl.Revision, Paused: &paused}
		}
	}
	if page.Scope != nil {
		value := page.Scope
		response.Scope = &contractv1.RuntimeTargetLearningScope{ProfileId: value.Scope.Profile.ID, ProfileContentSha256: value.Scope.Profile.ContentSHA256,
			ConfigurationRevision: value.Scope.ConfigurationRevision, PolicySha256: value.Scope.PolicySHA256, PathGraphSha256: value.Scope.PathGraphSHA256,
			NetworkContextId: value.Scope.NetworkContextID, DnsContextId: value.Scope.DNSContextID, IdentitySha256: value.IdentitySHA256, Epoch: value.Epoch, ObservedAtUnixMs: page.ScopeObservedAtUnixMS}
	}
	for _, item := range page.Items {
		mapped := &contractv1.RuntimeTargetEvidenceItem{ObservationOnly: item.ObservationOnly, ObservationSourceSha256: item.ObservationSourceSHA256, Target: &contractv1.RuntimeTargetSummary{Target: runtimeTargetIdentityMessage(item.Lease.Target), Epoch: item.Lease.Epoch,
			IssuedAtUnixMs: item.Lease.IssuedAtUnixMS, LastUsedUnixMs: item.Lease.LastUsedUnixMS, RetainedRecordCount: item.RetainedRecordCount, RetainedEventCount: item.RetainedEventCount}}
		if value := item.RecentResult; value != nil {
			mapped.Target.RecentResult = &contractv1.RuntimeTargetRecentResult{
				Path:  &contractv1.RuntimeTargetPath{Type: string(value.Path.Type), Name: value.Path.Name, GraphGeneration: value.Path.GraphGeneration},
				Level: string(value.Level), VerificationId: value.VerificationID, Source: string(value.Source), Outcome: string(value.Outcome),
				FailureCode: value.FailureCode, ObservedAtUnixMs: value.ObservedAtUnixMS, ValidUntilUnixMs: value.ValidUntilUnixMS, SameTimeCount: value.SameTimeCount}
		}
		if item.Transfer != nil {
			mapped.Transfer = runtimeTargetTransferMessage(item.Transfer)
		}
		if item.Record != nil {
			record := item.Record
			summary := record.Summary
			mapped.Detail = &contractv1.RuntimeTargetEvidenceDetail{Path: &contractv1.RuntimeTargetPath{Type: string(record.Key.Path.Type), Name: record.Key.Path.Name, GraphGeneration: record.Key.Path.GraphGeneration},
				Level: string(record.Key.Level), VerificationId: record.Key.VerificationID, DiscardedThroughUnixMs: record.DiscardThroughUnixMS,
				Summary: &contractv1.RuntimeTargetLayerSummary{State: string(summary.State), SuccessCount: uint32(summary.SuccessCount), FailureCount: uint32(summary.FailureCount),
					UnknownCount: uint32(summary.UnknownCount), CancelledCount: uint32(summary.CancelledCount), ConsecutiveFailures: uint32(summary.ConsecutiveFailures),
					ConfidenceBps: uint32(summary.ConfidenceBPS), LatencyP50Ms: summary.LatencyP50MS, LastObservedUnixMs: summary.LastObservedUnixMS,
					CooldownUntilUnixMs: summary.CooldownUntilUnixMS, ValidUntilUnixMs: summary.ValidUntilUnixMS}}
			if item.Observation != nil {
				value := item.Observation
				mapped.Detail.Observation = &contractv1.RuntimeTargetObservationFact{
					HostSource: string(value.Target.Source), HostConfidence: string(value.Target.Confidence), DnsValidUntilUnixMs: value.Target.DNSValidUntilUnixMS,
					ProducerTargetEpoch: value.TargetEpoch, PlanGeneration: value.PlanGeneration, PlanIdentitySha256: value.PlanIdentitySHA256, RequestId: value.RequestID, AttemptId: value.AttemptID,
					ArtifactSha256: value.ArtifactSHA256, Source: string(value.Source), Outcome: string(value.Outcome), FailureCode: value.FailureCode, ConfidenceBps: uint32(value.ConfidenceBPS),
					StartedAtUnixMs: value.StartedAtUnixMS, ObservedAtUnixMs: value.ObservedAtUnixMS, ValidUntilUnixMs: value.ValidUntilUnixMS, LatencyMs: value.LatencyMS,
					CoreAdmittedTargetEpoch: value.CoreAdmission.TargetEpoch, CoreAdmittedAtUnixMs: value.CoreAdmission.AdmittedAtUnixMS}
			}
			if item.RawEvent != nil {
				mapped.Detail.RawEvent = runtimeTargetEventMessage(*item.RawEvent)
			}
		}
		if item.ObservationOnly && item.RawEvent != nil {
			mapped.Detail = &contractv1.RuntimeTargetEvidenceDetail{RawEvent: runtimeTargetEventMessage(*item.RawEvent)}
		}
		response.Items = append(response.Items, mapped)
	}
	// Leave room for the negotiated envelope, errors, receipt and protocol metadata.
	if proto.Size(response) > 60*1024 {
		return nil, executionError{code: contractv1.ErrorCode_ERROR_CODE_UNAVAILABLE, message: "target evidence page exceeds the response bound"}
	}
	return response, nil
}

func runtimeTargetTransferMessage(v *appservice.RuntimeTargetTransferEvidence) *contractv1.RuntimeTargetTransferEvidence {
	path := func(p routing.BoundPathRef) *contractv1.RuntimeTargetPath {
		return &contractv1.RuntimeTargetPath{Type: string(p.Type), Name: p.Name, GraphGeneration: p.GraphGeneration}
	}
	r := &contractv1.RuntimeTargetTransferEvidence{RuleFingerprint: v.RuleFingerprint, RuleSpace: v.RuleSpace, RuleIndex: v.RuleIndex,
		OriginalPath: path(v.OriginalPath), CreatedAtUnixMs: v.CreatedAtUnixMS, ValidUntilUnixMs: v.ValidUntilUnixMS,
		State: v.State, RequestedDestinationRelation: v.RequestedDestinationRelation}
	if t := v.Trial; t != nil {
		r.Trial = &contractv1.RuntimeTargetTransferTrialSummary{Baseline: path(t.Baseline), Candidate: path(t.Candidate),
			IdentitySha256: t.IdentitySHA256, IssuedAtUnixMs: t.IssuedAtUnixMS, ValidUntilUnixMs: t.ValidUntilUnixMS, MaxNewConnections: t.MaxNewConnections}
	}
	summary := func(p appservice.RuntimeTargetTransferPathSummary) *contractv1.RuntimeTargetTransferPathSummary {
		return &contractv1.RuntimeTargetTransferPathSummary{Path: path(p.Path), SampleCount: p.SampleCount, TrialSampleCount: p.TrialSampleCount,
			LowerBytesPerSecond: p.LowerBytesPerSecond, UpperBytesPerSecond: p.UpperBytesPerSecond, FirstObservedUnixMs: p.FirstObservedUnixMS, LastObservedUnixMs: p.LastObservedUnixMS,
			MinSampleDurationMs: p.MinSampleDurationMS, MaxSampleDurationMs: p.MaxSampleDurationMS,
			ConsistentIdentity: p.ConsistentIdentity, AdapterChain: append([]string(nil), p.AdapterChain...), RequestedAddress: p.RequestedAddress, DestinationIsFakeIp: p.DestinationIsFakeIP}
	}
	for _, p := range v.Paths {
		r.Paths = append(r.Paths, summary(p))
	}
	for _, p := range v.ReviewPaths {
		r.ReviewPaths = append(r.ReviewPaths, summary(p))
	}
	if c := v.ReviewContinuation; c != nil {
		x := &contractv1.RuntimeTargetTransferContinuationSummary{Generation: c.Generation, Phase: c.Phase,
			CurrentComparisonIdentitySha256: c.CurrentComparisonIdentitySHA256, RequestedDestinationRelation: c.RequestedDestinationRelation,
			FirstRetiredAtUnixMs: c.FirstRetiredAtUnixMS, ValidUntilUnixMs: c.ValidUntilUnixMS, ComparisonValidUntilUnixMs: c.ComparisonValidUntilUnixMS,
			LastWithdrawalIdentitySha256: c.LastWithdrawalIdentitySHA256, LastWithdrawalGeneration: c.LastWithdrawalGeneration, LastWithdrawalAtUnixMs: c.LastWithdrawalAtUnixMS}
		for _, g := range c.Latest {
			x.Latest = append(x.Latest, &contractv1.RuntimeTargetTransferContinuationCohort{Source: g.Source, SealedGeneration: g.SealedGeneration, Path: summary(g.Path)})
		}
		for _, p := range c.Pending {
			x.Pending = append(x.Pending, summary(p))
		}
		r.ReviewContinuation = x
	}
	return r
}

func runtimeTargetClearResultMessage(value *appservice.RuntimeTargetClearMutationResult) *contractv1.RuntimeTargetClearResult {
	if value == nil {
		return nil
	}
	return &contractv1.RuntimeTargetClearResult{ConfigurationRevision: value.ConfigurationRevision, ScopeIdentitySha256: value.ScopeIdentitySHA256,
		ScopeEpoch: value.ScopeEpoch, Target: runtimeTargetIdentityMessage(value.Target), PreviousTargetEpoch: value.PreviousTargetEpoch, TargetEpoch: value.TargetEpoch, AppliesToNewConnections: value.AppliesToNewConnections,
		ObservationOnly: value.ObservationOnly, ObservationSourceSha256: value.ObservationSourceSHA256}
}

func runtimeTargetEventMessage(value appservice.RuntimeTargetEvent) *contractv1.RuntimeTargetEvent {
	return &contractv1.RuntimeTargetEvent{SchemaVersion: value.SchemaVersion, AttemptId: value.AttemptID, Stage: value.Stage, OwnerEpoch: value.OwnerEpoch,
		OrdinaryObservation:         runtimeOrdinaryObservationMessage(value.OrdinaryObservation),
		TransferTrialIdentitySha256: value.TransferTrialIdentitySHA256,
		PersistentRecordId:          value.PersistentRecordID, PersistentRecordRevision: value.PersistentRecordRevision, PersistentExecutionIdentitySha256: value.PersistentExecutionIdentitySHA256, PersistentRoutesEpoch: value.PersistentRoutesEpoch,
		RouteSelectionKind: value.RouteSelectionKind, TemporaryRecordId: value.TemporaryRecordID, TemporaryRecordRevision: value.TemporaryRecordRevision,
		TemporaryExecutionIdentitySha256: value.TemporaryExecutionIdentitySHA256, TemporaryRoutesEpoch: value.TemporaryRoutesEpoch,
		CatalogIdentitySha256: value.CatalogIdentitySHA256, TemplateIdentitySha256: value.TemplateIdentitySHA256,
		RuleSpace: value.RuleSpace, RuleIndex: value.RuleIndex, RuleIndexKnown: value.RuleIndexKnown,
		RuleType: value.RuleType, RuleProviderName: value.RuleProviderName, RuleProviderRevision: value.RuleProviderRevision,
		NativeEpoch: value.NativeEpoch, RuleRevision: value.RuleRevision, ProxyRevision: value.ProxyRevision,
		Host: value.Host, HostSource: value.HostSource, HostConfidence: value.HostConfidence, DnsValidUntilUnixMs: value.DNSValidUntilUnixMS,
		OriginalIp: value.OriginalIP, DestinationIsFakeIp: value.DestinationIsFakeIP, DestinationIp: value.DestinationIP, DestinationPort: uint32(value.DestinationPort),
		Transport: value.Transport, InboundType: value.InboundType, ResolutionKind: value.ResolutionKind, ResolutionMode: value.ResolutionMode, RuleFingerprint: value.RuleFingerprint,
		OriginalAdapter: value.OriginalAdapter, PlanIdentity: value.PlanIdentity, PlanGeneration: value.PlanGeneration, TargetScopeIdentity: value.TargetScopeIdentity,
		TargetScopeEpoch: value.TargetScopeEpoch, TargetEpoch: value.TargetEpoch, CandidateAdapter: value.CandidateAdapter, ActualAdapter: value.ActualAdapter,
		AdapterChain: append([]string(nil), value.AdapterChain...), StartedUnixNs: value.StartedUnixNS, ObservedUnixNs: value.ObservedUnixNS, EndedUnixNs: value.EndedUnixNS,
		ElapsedNs: value.ElapsedNS, DialOutcome: value.DialOutcome, FailureKind: value.FailureKind, ContextState: value.ContextState, Disposition: value.Disposition,
		CancellationReason: value.CancellationReason, ConnectionCloseRequested: value.ConnectionCloseRequested, CloseFailureKind: value.CloseFailureKind, IdentityOmitted: value.IdentityOmitted}
}

func runtimeOrdinaryObservationMessage(value *appservice.RuntimeOrdinaryTargetObservationMetadata) *contractv1.RuntimeOrdinaryTargetObservationMetadata {
	if value == nil {
		return nil
	}
	s := value.Source
	p := s.Publication
	result := &contractv1.RuntimeOrdinaryTargetObservationMetadata{
		Source: &contractv1.RuntimeOrdinaryTargetObservationSource{ProfileId: s.Profile.ID, ProfileContentSha256: s.Profile.ContentSHA256,
			ConfigurationRevision: s.ConfigurationRevision, Publication: &contractv1.RuntimeEnhancementTargetCachePublication{
				OwnerEpoch: p.OwnerEpoch, ArtifactSha256: p.ArtifactSHA256, NativeEpoch: p.NativeEpoch, RuleRevision: p.RuleRevision, ProxyRevision: p.ProxyRevision},
			NetworkContext: runtimeOrdinaryNetworkMessage(s.NetworkContext), DnsContextId: s.DNSContextID,
			IssuedAtUnixMs: s.IssuedAtUnixMS, ValidUntilUnixMs: s.ValidUntilUnixMS, IdentitySha256: s.IdentitySHA256},
		InboundId: value.InboundID, PeerIp: value.PeerIP, PeerPort: uint32(value.PeerPort), SentBytes: value.SentBytes, ReceivedBytes: value.ReceivedBytes,
		DiagnosticUntilUnixMs: value.DiagnosticUntilUnixMS, MatchedDatagram: value.MatchedDatagram,
		ConfigurationSourceKind: value.ConfigurationSourceKind, ConfigurationSourceName: value.ConfigurationSourceName, SubscriptionUrlSha256: value.SubscriptionURLSHA256}
	if value.UID != nil {
		uid := *value.UID
		result.Uid = &uid
	}
	return result
}

func runtimeOrdinaryNetworkMessage(value model.RuntimeNetworkContextObservation) *contractv1.RuntimeNetworkContextSnapshot {
	transport := contractv1.RuntimeNetworkTransport_RUNTIME_NETWORK_TRANSPORT_UNSPECIFIED
	switch value.Transport {
	case "wifi":
		transport = contractv1.RuntimeNetworkTransport_RUNTIME_NETWORK_TRANSPORT_WIFI
	case "ethernet":
		transport = contractv1.RuntimeNetworkTransport_RUNTIME_NETWORK_TRANSPORT_ETHERNET
	case "cellular":
		transport = contractv1.RuntimeNetworkTransport_RUNTIME_NETWORK_TRANSPORT_CELLULAR
	case "other":
		transport = contractv1.RuntimeNetworkTransport_RUNTIME_NETWORK_TRANSPORT_OTHER
	}
	return &contractv1.RuntimeNetworkContextSnapshot{StableUnderlaySha256: value.StableUnderlaySHA256, AndroidNetworkGeneration: value.AndroidNetworkGeneration, Revision: value.Revision,
		Transport: transport, Metered: value.Metered, Ipv4Available: value.IPv4Available, Ipv6Available: value.IPv6Available, DnsEpoch: value.DNSEpoch, RouteEpoch: value.RouteEpoch}
}
