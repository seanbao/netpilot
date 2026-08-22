package appservice

import (
	"testing"
)

func runtimeCatalogDatagramEvent(t *testing.T, plan RuntimeCatalogPlanResult) RuntimeTargetEvent {
	event := runtimeCatalogTestEvent(t, plan, 0, "a.example", "AUTO", "udp:1", "returned_packet_connection", 1_000_010)
	event.Transport, event.Disposition = "udp", "bidirectional_datagram"
	event.DestinationIP, event.AdapterChain = "2001:db8::10", []string{"AUTO"}
	return event
}

func TestRuntimeDatagramCatalogLearningKeepsProtocolAndEvidenceLayer(t *testing.T) {
	currentScopedDatagramCatalogPositive(t)
}

func TestRuntimeDatagramSilenceAndAssociationErrorsDoNotCreateLearning(t *testing.T) {
	for _, disposition := range []string{"association_created", "association_closed", "failed", "cancelled", "winner"} {
		t.Run(disposition, func(t *testing.T) {
			svc, req, _, _ := runtimeCatalogTestFixture(t)
			plan := runtimeCatalogTestBuild(t, svc, req)
			event := runtimeCatalogDatagramEvent(t, plan)
			event.Disposition = disposition
			if disposition == "failed" {
				event.DialOutcome, event.FailureKind = "failed", "timeout"
			}
			result := runtimeCatalogTestReport(t, svc, req, 1_000_020, event)
			if result.IgnoredCount != 1 || result.Receipts[0].ReasonCode != "udp_association_only" {
				t.Fatalf("association turned into evidence: %+v", result)
			}
			view := svc.stateStore().state.RuntimeTargetLearning.Snapshot
			if len(view.Records) != 0 || len(view.Leases) != 0 {
				t.Fatal("no-response socket allocated learning state")
			}
		})
	}
}

func TestRuntimeDatagramInvalidOrStaleResponseCannotLearn(t *testing.T) {
	for _, mode := range []string{"missing_peer", "unspecified_peer", "multicast_peer", "missing_chain", "wrong_chain", "closed", "context", "failure", "owner", "scope", "plan", "catalog", "tcp_result"} {
		t.Run(mode, func(t *testing.T) {
			svc, req, _, _ := runtimeCatalogTestFixture(t)
			plan := runtimeCatalogTestBuild(t, svc, req)
			event := runtimeCatalogDatagramEvent(t, plan)
			switch mode {
			case "missing_peer":
				event.DestinationIP = ""
			case "unspecified_peer":
				event.DestinationIP = "::"
			case "multicast_peer":
				event.DestinationIP = "ff02::1"
			case "missing_chain":
				event.AdapterChain = nil
			case "wrong_chain":
				event.AdapterChain = []string{"OTHER"}
			case "closed":
				event.ConnectionCloseRequested = true
			case "context":
				event.ContextState = "cancelled"
			case "failure":
				event.FailureKind = "timeout"
			case "owner":
				event.OwnerEpoch += "old"
			case "scope":
				event.TargetScopeEpoch++
			case "plan":
				event.PlanGeneration++
			case "catalog":
				event.CatalogIdentitySHA256 = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
			case "tcp_result":
				event.DialOutcome = "returned_connection"
			}
			result := runtimeCatalogTestReport(t, svc, req, 1_000_020, event)
			if result.RejectedCount != 1 {
				t.Fatalf("invalid response accepted: %+v", result)
			}
			view := svc.stateStore().state.RuntimeTargetLearning.Snapshot
			if len(view.Records) != 0 || len(view.Leases) != 0 {
				t.Fatal("invalid response changed learning")
			}
		})
	}
}
