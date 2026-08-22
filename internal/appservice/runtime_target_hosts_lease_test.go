package appservice

import "testing"

func TestRuntimeCatalogNativeHostsLeaseLearnsDomainAndBoundsHotPlan(t *testing.T) {
	currentScopedHostsDomainAndRank(t)
}

func TestRuntimeCatalogExpiredHostsMappingCanLearnOnlyCurrentRealIP(t *testing.T) {
	currentScopedHostsExpiredRealIP(t)
}

func TestRuntimeCatalogHostsLeaseCannotRescueUntrustedFakeIPOrPrivatePath(t *testing.T) {
	for _, kind := range []string{"expired-fake", "conflicted-fake", "hosts-cannot-claim-fake", "private-v4", "loopback", "private-v6", "link-local-v6"} {
		t.Run(kind, func(t *testing.T) {
			svc, req, _, _ := runtimeCatalogTestFixture(t)
			cold := runtimeCatalogTestBuild(t, svc, req)
			event := runtimeCatalogTestEvent(t, cold, 0, "a.example", "AUTO", kind, "returned_connection", 1_000_010)
			event.HostSource, event.HostConfidence, event.DNSValidUntilUnixMS = "hosts", "corroborated", 1_010_000
			event.OriginalIP, event.DestinationIP = "183.2.172.177", "183.2.172.177"
			wantReason := "unverified_target"
			switch kind {
			case "expired-fake", "conflicted-fake":
				event.HostSource, event.DNSValidUntilUnixMS, event.OriginalIP, event.DestinationIsFakeIP = "fake_ip", 0, "198.18.0.4", true
				if kind == "expired-fake" {
					event.HostConfidence = "expired"
				} else {
					event.HostConfidence = "conflicted"
				}
			case "hosts-cannot-claim-fake":
				event.OriginalIP, event.DestinationIsFakeIP = "198.18.0.4", true
			default:
				wantReason = "unrecognized_source_plan"
				address := map[string]string{"private-v4": "192.168.1.7", "loopback": "127.0.0.1", "private-v6": "fd00::7", "link-local-v6": "fe80::7"}[kind]
				event.DestinationIP, event.OriginalIP = address, address
			}
			got := runtimeCatalogTestReport(t, svc, req, 1_000_030, event)
			if got.AcceptedCount != 0 || got.RejectedCount != 1 || got.Receipts[0].ReasonCode != wantReason {
				t.Fatalf("hosts lease bypassed identity/local constraint: %+v", got)
			}
			if len(svc.stateStore().state.RuntimeTargetLearning.Snapshot.Records) != 0 {
				t.Fatal("forbidden mapping acquired target learning")
			}
		})
	}
}

func TestRuntimeCatalogHostsLeaseMustStillBeValidWhenDialFactSettles(t *testing.T) {
	currentScopedHostsInvalidFacts(t)
}
