package appservice

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

func diagnosticHistoryFixture(t *testing.T, count int) (*Service, RuntimeCatalogPlanRequest, []RuntimeTargetEvent, int64) {
	return diagnosticHistoryFixtureForPath(t, count, "AUTO", "returned_connection")
}

func diagnosticHistoryFixtureForPath(t *testing.T, count int, path, outcome string) (*Service, RuntimeCatalogPlanRequest, []RuntimeTargetEvent, int64) {
	t.Helper()
	svc, req, _, _ := runtimeCatalogTestFixture(t)
	base := mutationTestNow.UnixMilli()
	req.NowUnixMS = base
	cold := runtimeCatalogTestBuild(t, svc, req)
	var events []RuntimeTargetEvent
	for i := 0; i < count; i++ {
		event := runtimeCatalogTestEvent(t, cold, 0, "a.example", path, fmt.Sprintf("diagnostic:%d", i), outcome, base+10+int64(i))
		event.HostSource, event.HostConfidence = "hosts", "corroborated"
		event.DNSValidUntilUnixMS = base + 100
		event.OriginalIP, event.DestinationIP = "183.2.172.177", "183.2.172.177"
		events = append(events, event)
	}
	if result := runtimeCatalogTestReport(t, svc, req, base+50, events...); result.AcceptedCount != uint32(count) {
		t.Fatalf("actual admission failed: %+v", result)
	}
	req.NowUnixMS = base + 110
	runtimeCatalogTestBuild(t, svc, req)
	return svc, req, events, base
}

func TestRuntimeTargetDNSExpiryRetainsAlternativeAttemptDiagnostics(t *testing.T) {
	currentAlternativeHistoryExpiry(t)
}

func diagnosticHistoryPage(t *testing.T, svc *Service, req RuntimeCatalogPlanRequest, now int64) *RuntimeTargetEvidencePage {
	t.Helper()
	target := routing.TargetIdentity{Kind: routing.TargetDomain, Value: "a.example", Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny}
	return targetPageForTest(t, svc, RuntimeTargetPageRequest{First: &RuntimeTargetPageFirst{
		ProfileID: req.ProfileID, Target: &target, NetworkContext: req.NetworkContext}}, now)
}

func TestRuntimeTargetDNSExpiryRetainsDiagnosticReceiptWithoutRenewingLearning(t *testing.T) {
	svc, req, events, base := diagnosticHistoryFixture(t, 1)
	before := cloneRuntimeTargetLearning(runtimeTargetCommittedLearning(svc.stateStore()))
	page := diagnosticHistoryPage(t, svc, req, base+111)
	if !page.CurrentNetworkVerified || len(page.Items) != 1 || page.Items[0].RawEvent == nil || page.Items[0].Observation != nil {
		t.Fatalf("expired reachability lost its distinct raw diagnostic receipt: %+v", page)
	}
	item := page.Items[0]
	if !reflect.DeepEqual(*item.RawEvent, events[0]) || item.RetainedEventCount != 0 ||
		item.Record.Summary.SuccessCount != 0 || item.Record.Summary.ValidUntilUnixMS != 0 {
		t.Fatal("history changed producer bytes or re-created current learning")
	}
	if !reflect.DeepEqual(before, runtimeTargetCommittedLearning(svc.stateStore())) {
		t.Fatal("read modified learning or extended DNS validity")
	}
	late := diagnosticHistoryPage(t, svc, req, events[0].ObservedUnixNS/1_000_000+before.Snapshot.Limits.TTLMS)
	for _, row := range late.Items {
		if row.RawEvent != nil {
			t.Fatal("diagnostic receipt outlived its independent retention window")
		}
	}
}

func TestRuntimeTargetHistoricalDiagnosticReceiptCannotSurviveClearOrSourceMismatch(t *testing.T) {
	for _, scenario := range []string{"clear", "scope", "target_epoch", "rule"} {
		t.Run(scenario, func(t *testing.T) {
			svc, req, _, base := diagnosticHistoryFixture(t, 1)
			page := diagnosticHistoryPage(t, svc, req, base+111)
			if page.Items[0].RawEvent == nil {
				t.Fatal("missing baseline diagnostic receipt")
			}
			if scenario == "clear" {
				command := mutationRequestForTest(t, mutationTestNow, 9909, CoreMutationClearRuntimeTargetEvidence, targetClearPayloadForTest(page, page.Items[0]))
				result := executeMutationForTest(t, svc, command, mutationTestNow.Add(120*time.Millisecond))
				if result.TargetClear == nil {
					t.Fatal("clear did not commit")
				}
			} else {
				raw := &svc.stateStore().state.RuntimeTargetLearning.RecentEvents[0]
				switch scenario {
				case "scope":
					raw.TargetScopeEpoch++
				case "target_epoch":
					raw.TargetEpoch = 999
				case "rule":
					raw.RuleFingerprint = "sha256:" + strings.Repeat("f", 64)
				}
			}
			for _, row := range diagnosticHistoryPage(t, svc, req, base+121).Items {
				if row.RawEvent != nil {
					t.Fatal("historical repair reference crossed its cleared epoch or source")
				}
			}
		})
	}
}

func TestRuntimeTargetHistoricalDiagnosticRowsShareThePairAndFrozenPageBounds(t *testing.T) {
	svc, req, _, base := diagnosticHistoryFixture(t, 20)
	page := diagnosticHistoryPage(t, svc, req, base+111)
	if page.TotalRetainedItems != 16 || len(page.Items) != 2 || page.Complete {
		t.Fatalf("history exceeded bounds: %+v", page)
	}
	seen := map[string]bool{}
	for {
		for _, row := range page.Items {
			if row.Observation != nil || row.RawEvent == nil || seen[row.RawEvent.AttemptID] {
				t.Fatal("duplicated history or invented observation")
			}
			seen[row.RawEvent.AttemptID] = true
		}
		if page.Complete {
			break
		}
		page = targetPageForTest(t, svc, RuntimeTargetPageRequest{PageToken: page.NextPageToken}, base+112)
	}
	if len(seen) != 16 {
		t.Fatal("incomplete frozen bounded history")
	}
	if seen["diagnostic:0"] || !seen["diagnostic:19"] {
		t.Fatal("history dropped the newest original connection before older receipts")
	}
}

func TestRuntimeTargetAlternativeHistoryHonorsClearAndSourceFences(t *testing.T) {
	currentAlternativeHistoryFences(t)
}

func TestRuntimeTargetAlternativeHistorySharesPairAndFrozenPageBounds(t *testing.T) {
	currentAlternativeHistoryFrozenBounds(t)
}
