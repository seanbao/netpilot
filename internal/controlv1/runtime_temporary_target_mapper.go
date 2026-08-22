package controlv1

import (
	"fmt"

	"github.com/seanbao/netpilot/internal/appservice"
	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

func runtimeTemporaryTargetPathMessage(value routing.BoundPathRef) (*contractv1.RuntimeTemporaryTargetBoundPath, error) {
	path, err := runtimePathMessage(model.PathRef{Type: string(value.Type), Name: value.Name})
	if err != nil {
		return nil, err
	}
	return &contractv1.RuntimeTemporaryTargetBoundPath{Path: path, ProfileId: value.ProfileID, ProfileContentSha256: value.ProfileContentSHA256, GraphGeneration: value.GraphGeneration}, nil
}

func runtimeTemporaryTargetAuthorityMessage(value routing.TemporaryTargetRouteAuthority) (*contractv1.RuntimeTemporaryTargetRouteAuthority, error) {
	original, err := runtimeTemporaryTargetPathMessage(value.Rule.OriginalPath)
	if err != nil {
		return nil, err
	}
	if !value.Rule.RuleIndexKnown {
		return nil, fmt.Errorf("temporary route original rule index is missing")
	}
	index := value.Rule.RuleIndex
	transport := map[routing.NetworkTransport]contractv1.RuntimeNetworkTransport{
		routing.NetworkTransportWiFi:     contractv1.RuntimeNetworkTransport_RUNTIME_NETWORK_TRANSPORT_WIFI,
		routing.NetworkTransportEthernet: contractv1.RuntimeNetworkTransport_RUNTIME_NETWORK_TRANSPORT_ETHERNET,
		routing.NetworkTransportCellular: contractv1.RuntimeNetworkTransport_RUNTIME_NETWORK_TRANSPORT_CELLULAR,
		routing.NetworkTransportOther:    contractv1.RuntimeNetworkTransport_RUNTIME_NETWORK_TRANSPORT_OTHER,
	}[value.Network.Transport]
	if transport == contractv1.RuntimeNetworkTransport_RUNTIME_NETWORK_TRANSPORT_UNSPECIFIED {
		return nil, fmt.Errorf("temporary route network transport is invalid")
	}
	return &contractv1.RuntimeTemporaryTargetRouteAuthority{ProfileId: value.Source.Profile.ID, ProfileContentSha256: value.Source.Profile.ContentSHA256,
		ConfigurationRevision: value.Source.ConfigurationRevision, OwnerEpoch: value.Source.OwnerEpoch, ArtifactSha256: value.Source.ArtifactSHA256,
		CatalogIdentitySha256: value.CatalogIdentitySHA256, NativeEpoch: value.Source.NativeEpoch, RuleRevision: value.Source.RuleRevision, ProxyRevision: value.Source.ProxyRevision,
		PolicySha256: value.PolicySHA256, GraphSha256: value.GraphSHA256, GraphGeneration: value.GraphGeneration,
		NetworkContextId: value.Network.OpaqueID, AndroidNetworkGeneration: value.Network.AndroidNetworkGeneration, NetworkGeneration: value.Network.Generation,
		DnsEpoch: value.Network.DNSEpoch, RouteEpoch: value.Network.RouteEpoch, Transport: transport, Metered: value.Network.Metered,
		Ipv4Available: value.Network.IPv4Available, Ipv6Available: value.Network.IPv6Available,
		Rule: &contractv1.RuntimeTemporaryTargetRuleBinding{RuleSpace: value.Rule.RuleSpace, RuleIndex: &index, RuleFingerprint: value.Rule.RuleFingerprint,
			ResolutionKind: string(value.Rule.ResolutionKind), OriginalPath: original, ConstraintSha256: value.ConstraintSHA256}}, nil
}

func runtimeTemporaryTargetScopeMessage(value routing.TemporaryTargetMatchScope) *contractv1.RuntimeTemporaryTargetMatchScope {
	if value.ExactTarget != nil {
		return &contractv1.RuntimeTemporaryTargetMatchScope{Scope: &contractv1.RuntimeTemporaryTargetMatchScope_ExactTarget{ExactTarget: runtimeTargetIdentityMessage(*value.ExactTarget)}}
	}
	if value.DomainAndVerifiedAddresses != nil {
		group := &contractv1.RuntimeTemporaryTargetDomainAddresses{Target: runtimeTargetIdentityMessage(value.DomainAndVerifiedAddresses.Target)}
		for _, address := range value.DomainAndVerifiedAddresses.Addresses {
			group.Addresses = append(group.Addresses, &contractv1.RuntimeTemporaryTargetVerifiedAddress{Address: address.Address,
				VerificationIdentitySha256: address.VerificationIdentitySHA256, VerifiedAtUnixMs: address.VerifiedAtUnixMS, ValidUntilUnixMs: address.ValidUntilUnixMS})
		}
		return &contractv1.RuntimeTemporaryTargetMatchScope{Scope: &contractv1.RuntimeTemporaryTargetMatchScope_DomainAndVerifiedAddresses{DomainAndVerifiedAddresses: group}}
	}
	return nil
}

func runtimeTemporaryTargetStateMessage(state string) contractv1.RuntimeTemporaryTargetRouteState {
	return map[string]contractv1.RuntimeTemporaryTargetRouteState{
		appservice.RuntimeTemporaryTargetActive:      contractv1.RuntimeTemporaryTargetRouteState_RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_ACTIVE,
		appservice.RuntimeTemporaryTargetRevoked:     contractv1.RuntimeTemporaryTargetRouteState_RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_REVOKED,
		appservice.RuntimeTemporaryTargetExpired:     contractv1.RuntimeTemporaryTargetRouteState_RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_EXPIRED,
		appservice.RuntimeTemporaryTargetInvalidated: contractv1.RuntimeTemporaryTargetRouteState_RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_INVALIDATED,
	}[state]
}

func temporaryTargetExecutionUnavailable(at int64) *contractv1.RuntimeTemporaryTargetRouteExecutionStatus {
	return &contractv1.RuntimeTemporaryTargetRouteExecutionStatus{State: contractv1.RuntimeTemporaryTargetExecutionState_RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_UNAVAILABLE,
		ReasonCode: "native_execution_not_observed", ObservedAtUnixMs: at}
}

func runtimeTemporaryTargetExecutionMessage(value appservice.RuntimeTemporaryTargetExecutionStatus) *contractv1.RuntimeTemporaryTargetRouteExecutionStatus {
	state := map[string]contractv1.RuntimeTemporaryTargetExecutionState{
		"unavailable":        contractv1.RuntimeTemporaryTargetExecutionState_RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_UNAVAILABLE,
		"pending_install":    contractv1.RuntimeTemporaryTargetExecutionState_RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_PENDING_INSTALL,
		"confirmed_active":   contractv1.RuntimeTemporaryTargetExecutionState_RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_ACTIVE,
		"confirmed_inactive": contractv1.RuntimeTemporaryTargetExecutionState_RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_INACTIVE,
	}[value.State]
	return &contractv1.RuntimeTemporaryTargetRouteExecutionStatus{State: state, ReasonCode: value.ReasonCode, ObservedAtUnixMs: value.ObservedAtUnixMS,
		SnapshotSha256: value.SnapshotSHA256, SnapshotGeneration: value.SnapshotGeneration, TemporaryRoutesEpoch: value.CollectionEpoch, CollectionIdentitySha256: value.CollectionSHA256,
		RecordId: value.RecordID, RecordRevision: value.RecordRevision, RecordIdentitySha256: value.RecordSHA256, ExecutionIdentitySha256: value.ExecutionSHA256, OwnerEpoch: value.OwnerEpoch,
		InstallationReference: value.InstallationReference}
}

func runtimeTemporaryTargetRecordMessage(stored appservice.RuntimeTemporaryTargetRouteStoredRecord, slot string, observed int64) (*contractv1.RuntimeTemporaryTargetRouteRecord, error) {
	if stored.Scoped != nil {
		return runtimeTemporaryTargetScopedRecordMessage(stored, slot, observed)
	}
	r := stored.Record
	authority, err := runtimeTemporaryTargetAuthorityMessage(r.Authority)
	if err != nil {
		return nil, err
	}
	path, err := runtimeTemporaryTargetPathMessage(r.SelectedPath)
	if err != nil {
		return nil, err
	}
	ref := stored.SourceObservation
	result := &contractv1.RuntimeTemporaryTargetRouteRecord{RecordId: r.RecordID, RecordRevision: stored.Revision, RecordSha256: r.IdentitySHA256,
		SlotRevision: slot, State: runtimeTemporaryTargetStateMessage(stored.State), ReasonCode: "temporary_" + stored.State,
		Authority: authority, MatchScope: runtimeTemporaryTargetScopeMessage(r.MatchScope), SelectedPath: path, Mode: string(r.Mode), CreatedAtUnixMs: r.CreatedAtUnixMS, ExpiresAtUnixMs: r.ExpiresAtUnixMS,
		SourceObservation: &contractv1.RuntimeTemporaryTargetObservationRef{ScopeIdentitySha256: ref.ScopeIdentitySHA256, ScopeEpoch: ref.ScopeEpoch, Target: runtimeTargetIdentityMessage(ref.Target),
			TargetEpoch: ref.TargetEpoch, AttemptId: ref.AttemptID, Stage: ref.Stage}, ExecutionStatus: temporaryTargetExecutionUnavailable(observed)}
	for _, event := range stored.RecentUses {
		result.RecentUses = append(result.RecentUses, runtimeTargetEventMessage(event))
	}
	return result, nil
}

func runtimeTemporaryTargetMutationMessage(value *appservice.RuntimeTemporaryTargetRouteMutationResult) *contractv1.RuntimeTemporaryTargetRouteMutationResult {
	if value == nil {
		return nil
	}
	return &contractv1.RuntimeTemporaryTargetRouteMutationResult{ProfileId: value.ProfileID, RecordId: value.RecordID, RecordRevision: value.RecordRevision,
		RecordSha256: value.RecordSHA256, SlotRevision: value.SlotRevision, ExpiresAtUnixMs: value.ExpiresAtUnixMS, TemporaryRoutesEpoch: value.Epoch,
		State: runtimeTemporaryTargetStateMessage(value.State), AppliesToNewConnections: value.AppliesToNewConnections}
}
