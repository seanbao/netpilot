package controlv1

import (
	"math"
	"strings"
	"testing"

	"github.com/seanbao/netpilot/internal/appservice"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
	"google.golang.org/protobuf/proto"
)

func TestOrdinaryTargetWireProjectionIsRawAndDetached(t *testing.T) {
	uid := uint32(0) // Explicit presence must survive, unlike unknown Native UID.
	meta := &appservice.RuntimeOrdinaryTargetObservationMetadata{UID: &uid, InboundID: "actual-inbound",
		ConfigurationSourceKind: "subscription", SubscriptionURLSHA256: "sha256:" + strings.Repeat("5", 64),
		PeerIP: "::1", PeerPort: 54321, SentBytes: math.MaxUint64, ReceivedBytes: math.MaxUint64 - 1, MatchedDatagram: true, DiagnosticUntilUnixMS: 301000,
		Source: appservice.RuntimeOrdinaryTargetObservationSource{Profile: routing.ProfileIdentity{ID: "profile-test", ContentSHA256: "sha256:" + strings.Repeat("1", 64)},
			ConfigurationRevision: "sha256:" + strings.Repeat("2", 64), DNSContextID: "original-dns", IssuedAtUnixMS: 1000, ValidUntilUnixMS: 31000,
			NetworkContext: model.RuntimeNetworkContextObservation{AndroidNetworkGeneration: 7, Revision: 3, DNSEpoch: 2, RouteEpoch: 1, Transport: "wifi", IPv6Available: true},
			Publication:    appservice.RuntimeCatalogPublication{OwnerEpoch: "original-owner", NativeEpoch: 9, ArtifactSHA256: "sha256:" + strings.Repeat("3", 64)}}}
	event := &appservice.RuntimeTargetEvent{SchemaVersion: 1, AttemptID: "actual:1", Transport: "udp", Stage: "settled", OriginalAdapter: "DIRECT", AdapterChain: []string{"DIRECT"}, OrdinaryObservation: meta,
		RuleType: "RuleSet", RuleProviderName: "Original Provider", RuleProviderRevision: "sha256:" + strings.Repeat("6", 64)}
	target := routing.TargetIdentity{Kind: routing.TargetDomain, Value: "ordinary.example", Port: 54321, Protocol: routing.TargetUDP, Family: routing.TargetFamilyAny}
	page := &appservice.RuntimeTargetEvidencePage{ObservationOnly: true, ScopeStatus: "native_observation", ProfileID: "profile-test",
		SourceStateVersion: model.StateVersion{Lineage: "s1:" + strings.Repeat("a", 32), Generation: 5}, Items: []appservice.RuntimeTargetPageItem{{ObservationOnly: true,
			ObservationSourceSHA256: "sha256:" + strings.Repeat("4", 64), Lease: routing.TargetEvidenceLease{Target: target}, RawEvent: event}}}
	result, err := runtimeTargetPageMessage(page)
	if err != nil {
		t.Fatal(err)
	}
	data, err := proto.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	decoded := new(pb.ReadRuntimeTargetEvidenceResponse)
	if err := proto.Unmarshal(data, decoded); err != nil {
		t.Fatal(err)
	}
	item := decoded.Items[0]
	facts := item.Detail.RawEvent.OrdinaryObservation
	if !decoded.ObservationOnly || decoded.Scope != nil || decoded.CurrentNetworkVerified || !item.ObservationOnly || item.Target.Epoch != 0 || item.Transfer != nil ||
		item.Target.RecentResult != nil || item.Detail.Path != nil || item.Detail.Summary != nil || item.Detail.Observation != nil || item.Detail.Level != "" ||
		facts.Uid == nil || *facts.Uid != 0 || facts.SentBytes != math.MaxUint64 || facts.ReceivedBytes != math.MaxUint64-1 || facts.Source.ValidUntilUnixMs != 31000 || facts.DiagnosticUntilUnixMs != 301000 ||
		facts.ConfigurationSourceKind != "subscription" || facts.ConfigurationSourceName != "" || facts.SubscriptionUrlSha256 != meta.SubscriptionURLSHA256 ||
		item.Detail.RawEvent.RuleType != "RuleSet" || item.Detail.RawEvent.RuleProviderName != "Original Provider" || item.Detail.RawEvent.RuleProviderRevision != event.RuleProviderRevision {
		t.Fatal("raw branch invented execution/evidence or lost exact uint64/UID/time", decoded)
	}
	result.Items[0].Detail.RawEvent.AdapterChain[0] = "caller-mutated"
	*result.Items[0].Detail.RawEvent.OrdinaryObservation.Uid = 99
	result.Items[0].Detail.RawEvent.OrdinaryObservation.SubscriptionUrlSha256 = "caller-mutated"
	result.Items[0].Detail.RawEvent.RuleProviderName = "caller-mutated"
	if event.AdapterChain[0] != "DIRECT" || *meta.UID != 0 || meta.SubscriptionURLSHA256 != "sha256:"+strings.Repeat("5", 64) || event.RuleProviderName != "Original Provider" {
		t.Fatal("wire projection aliases original history")
	}
	page.ObservationOnly = false // Mixed page keeps individual raw-only row.
	mixed, err := runtimeTargetPageMessage(page)
	if err != nil || mixed.ObservationOnly || !mixed.Items[0].ObservationOnly {
		t.Fatal("mixed flag collapsed ordinary rows", mixed, err)
	}
}

func TestPublicTargetReportRejectsOrdinaryMetadataBeforeLegacyMapper(t *testing.T) {
	service, profileID, now, executor := runtimeHostExecutorForTest(t)
	provenance := runtimeEvidenceProvenanceForTest(t, service, profileID, pb.RuntimeEvidenceProducerKind_RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR)
	network := &pb.RuntimeNetworkContextSnapshot{AndroidNetworkGeneration: 7, Revision: 3, Transport: pb.RuntimeNetworkTransport_RUNTIME_NETWORK_TRANSPORT_WIFI, Ipv4Available: true, DnsEpoch: 3, RouteEpoch: 3}
	request := &pb.ReportRuntimeTargetEvidenceRequest{ProfileId: profileID, EvidenceBatchId: "ordinary-forged:1", Provenance: provenance, NetworkContext: network,
		Events: []*pb.RuntimeTargetEvent{{SchemaVersion: 1, AttemptId: "forged:1", DestinationPort: 443,
			RuleType: "RuleSet", RuleProviderName: "Caller Label", OrdinaryObservation: &pb.RuntimeOrdinaryTargetObservationMetadata{ConfigurationSourceKind: "file", ConfigurationSourceName: "caller.yaml"}}}}
	response := executeEnvelopeForTest(t, executor, coreReadEnvelopeForTest(now, "ordinary-report-denied", &pb.ExecuteRequest{
		Operation: &pb.ExecuteRequest_ReportRuntimeTargetEvidence{ReportRuntimeTargetEvidence: request}}))
	if response.GetError().GetCode() != pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT || response.GetExecute() != nil {
		t.Fatal("ordinary serialized metadata entered old evidence API", response)
	}
}

func TestOrdinaryClearConsequenceIsNotNewConnectionAction(t *testing.T) {
	result := runtimeTargetClearResultMessage(&appservice.RuntimeTargetClearMutationResult{ObservationOnly: true, ObservationSourceSHA256: "sha256:" + strings.Repeat("a", 64),
		Target: routing.TargetIdentity{Kind: routing.TargetDomain, Value: "ordinary.example", Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny}})
	if !result.ObservationOnly || result.ObservationSourceSha256 == "" || result.ScopeEpoch != 0 || result.TargetEpoch != 0 || result.AppliesToNewConnections {
		t.Fatal(result)
	}
}
