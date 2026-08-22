package controlv1

import (
	"github.com/seanbao/netpilot/internal/appservice"
	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/dnsevidence"
)

func modelRuntimeDNSCapture(v *contractv1.RuntimeDNSCaptureSource) dnsevidence.Capture {
	return dnsevidence.Capture{
		CaptureID:                v.GetCaptureId(),
		OwnerEpoch:               v.GetOwnerEpoch(),
		ArtifactSHA256:           v.GetArtifactSha256(),
		AndroidNetworkGeneration: v.GetAndroidNetworkGeneration(),
		NetworkGeneration:        v.GetNetworkGeneration(),
		DNSEpoch:                 v.GetDnsEpoch(),
		NetworkContextID:         v.GetNetworkContextId(),
		DNSContextID:             v.GetDnsContextId(),
	}
}
func runtimeDNSCaptureMessage(v dnsevidence.Capture) *contractv1.RuntimeDNSCaptureSource {
	return &contractv1.RuntimeDNSCaptureSource{
		CaptureId:                v.CaptureID,
		OwnerEpoch:               v.OwnerEpoch,
		ArtifactSha256:           v.ArtifactSHA256,
		AndroidNetworkGeneration: v.AndroidNetworkGeneration,
		NetworkGeneration:        v.NetworkGeneration,
		DnsEpoch:                 v.DNSEpoch,
		NetworkContextId:         v.NetworkContextID,
		DnsContextId:             v.DNSContextID,
	}
}
func modelRuntimeDNSEvent(v *contractv1.RuntimeDNSEvent) dnsevidence.Event {
	return dnsevidence.Event{
		Capture:                    modelRuntimeDNSCapture(v.GetSource()),
		Host:                       v.GetHost(),
		HostSource:                 v.GetHostSource(),
		HostConfidence:             v.GetHostConfidence(),
		DNSValidUntilUnixMS:        v.GetDnsValidUntilUnixMs(),
		OriginalIP:                 v.GetOriginalIp(),
		DestinationIP:              v.GetDestinationIp(),
		DestinationIsFakeIP:        v.GetDestinationIsFakeIp(),
		DestinationPort:            uint16(v.GetDestinationPort()),
		Transport:                  v.GetTransport(),
		RecoveryID:                 v.GetRecoveryId(),
		RecoveryTriggerOperationID: v.GetRecoveryTriggerOperationId(),
		RecoveryCandidateID:        v.GetRecoveryCandidateId(),
		SchemaVersion:              v.GetSchemaVersion(),
		OperationID:                v.GetOperationId(),
		ParentOperationID:          v.GetParentOperationId(),
		CorrelationKind:            v.GetCorrelationKind(),
		CorrelationKey:             v.GetCorrelationKey(),
		Stage:                      v.GetStage(),
		Phase:                      v.GetPhase(),
		QueryType:                  uint16(v.GetQueryType()),
		QueryClass:                 uint16(v.GetQueryClass()),
		ResolverKind:               v.GetResolverKind(),
		CacheState:                 v.GetCacheState(),
		CacheValidUntilUnixMS:      v.GetCacheValidUntilUnixMs(),
		StartedUnixNS:              v.GetStartedUnixNs(),
		ObservedUnixNS:             v.GetObservedUnixNs(),
		EndedUnixNS:                v.GetEndedUnixNs(),
		ElapsedNS:                  v.GetElapsedNs(),
		Outcome:                    v.GetOutcome(),
		FailureKind:                v.GetFailureKind(),
		ContextState:               v.GetContextState(),
		ResponseCode:               int(v.GetResponseCode()),
		AnswerCount:                int(v.GetAnswerCount()),
		Addresses:                  append([]string(nil), v.GetAddresses()...),
		AddressesOmitted:           v.GetAddressesOmitted(),
		ResponseTTLKnown:           v.GetResponseTtlKnown(),
		ResponseMinTTLSeconds:      v.GetResponseMinTtlSeconds(),
		IdentityOmitted:            v.GetIdentityOmitted(),
	}
}
func runtimeDNSEventMessage(v dnsevidence.Event) *contractv1.RuntimeDNSEvent {
	return &contractv1.RuntimeDNSEvent{
		Source:                     runtimeDNSCaptureMessage(v.Capture),
		Host:                       v.Host,
		HostSource:                 v.HostSource,
		HostConfidence:             v.HostConfidence,
		DnsValidUntilUnixMs:        v.DNSValidUntilUnixMS,
		OriginalIp:                 v.OriginalIP,
		DestinationIp:              v.DestinationIP,
		DestinationIsFakeIp:        v.DestinationIsFakeIP,
		DestinationPort:            uint32(v.DestinationPort),
		Transport:                  v.Transport,
		RecoveryId:                 v.RecoveryID,
		RecoveryTriggerOperationId: v.RecoveryTriggerOperationID,
		RecoveryCandidateId:        v.RecoveryCandidateID,
		SchemaVersion:              v.SchemaVersion,
		OperationId:                v.OperationID,
		ParentOperationId:          v.ParentOperationID,
		CorrelationKind:            v.CorrelationKind,
		CorrelationKey:             v.CorrelationKey,
		Stage:                      v.Stage,
		Phase:                      v.Phase,
		QueryType:                  uint32(v.QueryType),
		QueryClass:                 uint32(v.QueryClass),
		ResolverKind:               v.ResolverKind,
		CacheState:                 v.CacheState,
		CacheValidUntilUnixMs:      v.CacheValidUntilUnixMS,
		StartedUnixNs:              v.StartedUnixNS,
		ObservedUnixNs:             v.ObservedUnixNS,
		EndedUnixNs:                v.EndedUnixNS,
		ElapsedNs:                  v.ElapsedNS,
		Outcome:                    v.Outcome,
		FailureKind:                v.FailureKind,
		ContextState:               v.ContextState,
		ResponseCode:               int32(v.ResponseCode),
		AnswerCount:                int32(v.AnswerCount),
		Addresses:                  append([]string(nil), v.Addresses...),
		AddressesOmitted:           v.AddressesOmitted,
		ResponseTtlKnown:           v.ResponseTTLKnown,
		ResponseMinTtlSeconds:      v.ResponseMinTTLSeconds,
		IdentityOmitted:            v.IdentityOmitted,
	}
}
func modelRuntimeDNSBuffer(v *contractv1.RuntimeDNSBufferSnapshot) appservice.RuntimeDNSBufferSnapshot {
	return appservice.RuntimeDNSBufferSnapshot{
		BufferEpoch:              v.GetBufferEpoch(),
		BatchToken:               v.GetBatchToken(),
		FirstSequence:            v.GetFirstSequence(),
		LastSequence:             v.GetLastSequence(),
		Offered:                  v.GetOffered(),
		DroppedCapacity:          v.GetDroppedCapacity(),
		DroppedContended:         v.GetDroppedContended(),
		DroppedInvalid:           v.GetDroppedInvalid(),
		DroppedSequenceExhausted: v.GetDroppedSequenceExhausted(),
		AcknowledgedThrough:      v.GetAcknowledgedThrough(),
		BufferLastSequence:       v.GetBufferLastSequence(),
		Retained:                 v.GetRetained(),
		Capacity:                 v.GetCapacity(),
		MaxBatchBytes:            v.GetMaxBatchBytes(),
		PendingBatch:             v.GetPendingBatch(),
		EvidenceKind:             v.GetEvidenceKind(),
	}
}
func runtimeDNSBufferMessage(v appservice.RuntimeDNSBufferSnapshot) *contractv1.RuntimeDNSBufferSnapshot {
	return &contractv1.RuntimeDNSBufferSnapshot{
		BufferEpoch:              v.BufferEpoch,
		BatchToken:               v.BatchToken,
		FirstSequence:            v.FirstSequence,
		LastSequence:             v.LastSequence,
		Offered:                  v.Offered,
		DroppedCapacity:          v.DroppedCapacity,
		DroppedContended:         v.DroppedContended,
		DroppedInvalid:           v.DroppedInvalid,
		DroppedSequenceExhausted: v.DroppedSequenceExhausted,
		AcknowledgedThrough:      v.AcknowledgedThrough,
		BufferLastSequence:       v.BufferLastSequence,
		Retained:                 v.Retained,
		Capacity:                 v.Capacity,
		MaxBatchBytes:            v.MaxBatchBytes,
		PendingBatch:             v.PendingBatch,
		EvidenceKind:             v.EvidenceKind,
	}
}
func modelRuntimeDNSScope(v *contractv1.RuntimeDNSReportScope) dnsevidence.Scope {
	return dnsevidence.Scope{ProfileID: v.GetProfileId(), ConfigurationRevision: v.GetConfigurationRevision(), Capture: modelRuntimeDNSCapture(v.GetCurrentCaptureSource())}
}
func runtimeDNSScopeMessage(v dnsevidence.Scope) *contractv1.RuntimeDNSReportScope {
	return &contractv1.RuntimeDNSReportScope{ProfileId: v.ProfileID, ConfigurationRevision: v.ConfigurationRevision, CurrentCaptureSource: runtimeDNSCaptureMessage(v.Capture)}
}
