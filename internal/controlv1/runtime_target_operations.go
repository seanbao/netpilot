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
)

func (e *Executor) executeReportRuntimeTargetEvidence(ctx context.Context, request *contractv1.ReportRuntimeTargetEvidenceRequest, now time.Time) (*contractv1.ExecuteResponse, error) {
	const prefix = "report_runtime_target_evidence"
	profileID, batchID, _, _, err := runtimeEvidenceRequestMetadata(request.GetProfileId(), request.GetEvidenceBatchId(), 0, 0, prefix)
	if err != nil {
		return nil, err
	}
	if len(request.GetEvents()) == 0 || len(request.GetEvents()) > routing.MaxTargetEvidenceBatch {
		return nil, invalidRuntimeHostArgument("target event count is outside bounds", prefix+".events")
	}
	provenance, err := modelRuntimeEvidenceProvenance(request.GetProvenance(), profileID, prefix+".provenance", model.RuntimeEvidenceProducerConnectionMonitor)
	if err != nil {
		return nil, err
	}
	if !provenance.TunnelArtifact.SmartRouting {
		return nil, invalidRuntimeHostArgument("target evidence reporter requires an adaptive runtime owner", prefix+".provenance.tunnel_artifact.smart_routing")
	}
	network, err := modelRuntimeNetworkContext(request.GetNetworkContext())
	if err != nil || network == nil {
		return nil, invalidRuntimeHostArgument("target evidence network context is invalid", prefix+".network_context")
	}
	events := make([]appservice.RuntimeTargetEvent, len(request.GetEvents()))
	for i, event := range request.GetEvents() {
		if event == nil || event.GetDestinationPort() > math.MaxUint16 {
			return nil, invalidRuntimeHostArgument("target event port is outside bounds", fmt.Sprintf("%s.events[%d].destination_port", prefix, i))
		}
		if event.OrdinaryObservation != nil {
			return nil, invalidRuntimeHostArgument("ordinary observations require private original Native custody", fmt.Sprintf("%s.events[%d].ordinary_observation", prefix, i))
		}
		events[i] = modelRuntimeTargetEvent(event)
	}
	result, err := e.Service.ReportRuntimeTargetEvidence(ctx, appservice.RuntimeTargetReportRequest{
		ProfileID: profileID, NetworkContext: network, ArtifactSHA256: "sha256:" + provenance.TunnelArtifact.ConfigSHA256,
		ExpectedOwnerEpoch: fmt.Sprintf("%s:%d", provenance.Producer.OpaqueID, provenance.Producer.Generation),
		NowUnixMS:          now.UnixMilli(), Events: events,
	})
	if err != nil {
		return nil, runtimeTargetExecutionError(err, prefix)
	}
	if uint64(result.AcceptedCount)+uint64(result.DuplicateCount)+uint64(result.IgnoredCount)+uint64(result.RejectedCount) != uint64(len(events)) || len(result.Receipts) != len(events) {
		return nil, fmt.Errorf("Core returned inconsistent target evidence counts")
	}
	version, err := stateVersionMessage(result.SourceStateVersion)
	if err != nil {
		return nil, fmt.Errorf("map target evidence state version: %w", err)
	}
	response := &contractv1.ReportRuntimeTargetEvidenceResponse{
		EvidenceBatchId: batchID, AcceptedCount: result.AcceptedCount, DuplicateCount: result.DuplicateCount,
		IgnoredCount: result.IgnoredCount, RejectedCount: result.RejectedCount, SourceStateVersion: version,
		ConfigurationRevision: result.ConfigurationRevision, ScopeIdentitySha256: result.ScopeIdentitySHA256, ScopeEpoch: result.ScopeEpoch,
	}
	response.Provenance, err = runtimeEvidenceProvenanceMessage(provenance)
	if err != nil {
		return nil, err
	}
	for i, receipt := range result.Receipts {
		if receipt.AttemptID != events[i].AttemptID || receipt.Stage != events[i].Stage || receipt.ProducerTargetEpoch != events[i].TargetEpoch {
			return nil, fmt.Errorf("Core target receipt differs from producer identity")
		}
		mapped := &contractv1.RuntimeTargetEventReceipt{AttemptId: receipt.AttemptID, Stage: receipt.Stage, Disposition: receipt.Disposition,
			ReasonCode: receipt.ReasonCode, ProducerTargetEpoch: receipt.ProducerTargetEpoch, AcceptedTargetEpoch: receipt.AcceptedTargetEpoch}
		if receipt.Target != nil {
			if err := routing.ValidateTargetIdentity(*receipt.Target); err != nil {
				return nil, fmt.Errorf("Core target receipt identity invalid: %w", err)
			}
			mapped.Target = &contractv1.RuntimeTargetIdentity{Kind: string(receipt.Target.Kind), Value: receipt.Target.Value,
				Port: uint32(receipt.Target.Port), Protocol: string(receipt.Target.Protocol), Family: string(receipt.Target.Family)}
		}
		response.Receipts = append(response.Receipts, mapped)
	}
	return &contractv1.ExecuteResponse{Result: &contractv1.ExecuteResponse_ReportRuntimeTargetEvidence{ReportRuntimeTargetEvidence: response}}, nil
}

func runtimeTargetExecutionError(err error, prefix string) error {
	switch {
	case errors.Is(err, routing.ErrTargetEvidenceFence), errors.Is(err, routing.ErrTargetEvidenceClock):
		return executionError{code: contractv1.ErrorCode_ERROR_CODE_CONFLICT, message: "target learning context changed; refresh authoritative state", retryable: true, field: prefix + ".context"}
	case errors.Is(err, routing.ErrInvalidTargetEvidence), errors.Is(err, routing.ErrInvalidTarget):
		return invalidRuntimeHostArgument("target evidence is invalid", prefix+".events")
	default:
		return runtimeEvidenceExecutionError(err, prefix+".profile_id")
	}
}

func modelRuntimeTargetEvent(value *contractv1.RuntimeTargetEvent) appservice.RuntimeTargetEvent {
	return appservice.RuntimeTargetEvent{
		TransferTrialIdentitySHA256: value.GetTransferTrialIdentitySha256(),
		PersistentRecordID:          value.GetPersistentRecordId(), PersistentRecordRevision: value.GetPersistentRecordRevision(), PersistentExecutionIdentitySHA256: value.GetPersistentExecutionIdentitySha256(), PersistentRoutesEpoch: value.GetPersistentRoutesEpoch(),
		RouteSelectionKind: value.GetRouteSelectionKind(), TemporaryRecordID: value.GetTemporaryRecordId(), TemporaryRecordRevision: value.GetTemporaryRecordRevision(),
		TemporaryExecutionIdentitySHA256: value.GetTemporaryExecutionIdentitySha256(), TemporaryRoutesEpoch: value.GetTemporaryRoutesEpoch(),
		SchemaVersion: value.GetSchemaVersion(), AttemptID: value.GetAttemptId(), Stage: value.GetStage(), OwnerEpoch: value.GetOwnerEpoch(),
		CatalogIdentitySHA256: value.GetCatalogIdentitySha256(), TemplateIdentitySHA256: value.GetTemplateIdentitySha256(),
		RuleSpace: value.GetRuleSpace(), RuleIndex: value.GetRuleIndex(), RuleIndexKnown: value.GetRuleIndexKnown(),
		RuleType: value.GetRuleType(), RuleProviderName: value.GetRuleProviderName(), RuleProviderRevision: value.GetRuleProviderRevision(),
		NativeEpoch: value.GetNativeEpoch(), RuleRevision: value.GetRuleRevision(), ProxyRevision: value.GetProxyRevision(),
		Host: value.GetHost(), HostSource: value.GetHostSource(), HostConfidence: value.GetHostConfidence(),
		DNSValidUntilUnixMS: value.GetDnsValidUntilUnixMs(), OriginalIP: value.GetOriginalIp(), DestinationIsFakeIP: value.GetDestinationIsFakeIp(),
		DestinationIP: value.GetDestinationIp(), DestinationPort: uint16(value.GetDestinationPort()), Transport: value.GetTransport(), InboundType: value.GetInboundType(),
		ResolutionKind: value.GetResolutionKind(), ResolutionMode: value.GetResolutionMode(), RuleFingerprint: value.GetRuleFingerprint(), OriginalAdapter: value.GetOriginalAdapter(),
		PlanIdentity: value.GetPlanIdentity(), PlanGeneration: value.GetPlanGeneration(), TargetScopeIdentity: value.GetTargetScopeIdentity(),
		TargetScopeEpoch: value.GetTargetScopeEpoch(), TargetEpoch: value.GetTargetEpoch(), CandidateAdapter: value.GetCandidateAdapter(), ActualAdapter: value.GetActualAdapter(),
		AdapterChain: append([]string(nil), value.GetAdapterChain()...), StartedUnixNS: value.GetStartedUnixNs(), ObservedUnixNS: value.GetObservedUnixNs(),
		EndedUnixNS: value.GetEndedUnixNs(), ElapsedNS: value.GetElapsedNs(), DialOutcome: value.GetDialOutcome(), FailureKind: value.GetFailureKind(),
		ContextState: value.GetContextState(), Disposition: value.GetDisposition(), CancellationReason: value.GetCancellationReason(),
		ConnectionCloseRequested: value.GetConnectionCloseRequested(), CloseFailureKind: value.GetCloseFailureKind(), IdentityOmitted: value.GetIdentityOmitted(),
	}
}
