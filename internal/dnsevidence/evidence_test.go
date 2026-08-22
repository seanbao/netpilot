package dnsevidence

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func testScope() Scope {
	return Scope{ProfileID: "profile-1", ConfigurationRevision: "sha256:" + strings.Repeat("a", 64), Capture: Capture{CaptureID: strings.Repeat("b", 32), OwnerEpoch: "rm1:" + strings.Repeat("c", 32) + ":1", ArtifactSHA256: "sha256:" + strings.Repeat("d", 64), AndroidNetworkGeneration: 1, NetworkGeneration: 2, DNSEpoch: 3, NetworkContextID: "dns-network-v1:1:2", DNSContextID: "dns-network-v1:1:2:dns:3"}}
}
func testEvent(scope Scope, id, phase, outcome string) Event {
	return Event{Capture: scope.Capture, SchemaVersion: 1, OperationID: id, Host: "controlled.test", HostSource: "dns_question", HostConfidence: "observed", Stage: "completed", Phase: phase, QueryType: 1, QueryClass: 1, StartedUnixNS: 1_000_000_000, ObservedUnixNS: 1_001_000_000, EndedUnixNS: 1_001_000_000, ElapsedNS: 1_000_000, Outcome: outcome, ResponseCode: -1}
}

func TestDNSFactsSeparateFailedUpstreamSuccessfulQueryAndCancellation(t *testing.T) {
	scope := testScope()
	upstream := testEvent(scope, "op:1", "dns_upstream", "failed")
	upstream.FailureKind = "timeout"
	query := testEvent(scope, "op:2", "dns_exchange", "response")
	query.ResponseCode = 0
	query.Addresses = []string{"192.0.2.1"}
	query.ResponseTTLKnown = true
	query.ResponseMinTTLSeconds = 60
	cancelled := testEvent(scope, "op:3", "pre_match_resolve", "cancelled")
	cancelled.FailureKind = "cancelled"
	cancelled.ContextState = "cancelled"
	result, err := Apply(Snapshot{}, scope, []Event{upstream, query, cancelled}, 1010)
	if err != nil || result.Accepted != 3 || !result.Changed {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	if result.Snapshot.Records[0].EvidenceClass != "upstream_api_call" || result.Snapshot.Records[1].EvidenceClass != "configured_resolver_result" || result.Snapshot.Records[2].Event.Outcome != "cancelled" {
		t.Fatal("raw stages/outcomes merged into an overall failure")
	}
	encoded, _ := json.Marshal(result.Snapshot)
	for _, forbidden := range []string{"bound_path", "adapter", "node_failure", "overall_success"} {
		if strings.Contains(string(encoded), forbidden) {
			t.Fatal("DNS facts invented a routing or business result")
		}
	}
	duplicate, err := Apply(result.Snapshot, scope, []Event{upstream, query, cancelled}, 1020)
	if err != nil || duplicate.Duplicate != 3 || duplicate.Changed || !reflect.DeepEqual(duplicate.Snapshot, result.Snapshot) {
		t.Fatalf("duplicate changed durable facts: %+v %v", duplicate, err)
	}
	query.Addresses[0] = "192.0.2.2"
	changed, _ := Apply(result.Snapshot, scope, []Event{query}, 1020)
	if changed.Rejected != 1 || changed.Receipts[0].Reason != "event_content_conflict" {
		t.Fatal("same event identity accepted altered bytes")
	}
}

func TestDNSFactsCaptureFencePrecedesIntermediateAndRecoveryFacts(t *testing.T) {
	scope := testScope()
	for _, stage := range []string{"started", "completed"} {
		for _, change := range []string{"unbound", "owner", "capture", "artifact", "dns_epoch", "network"} {
			event := testEvent(scope, "op:stale", "dns_recovery", "applied")
			event.Stage = stage
			if stage == "started" {
				event.Outcome = "pending"
				event.EndedUnixNS = 0
				event.ElapsedNS = 0
			}
			switch change {
			case "unbound":
				event.Capture = Capture{}
			case "owner":
				event.OwnerEpoch = "rm1:" + strings.Repeat("e", 32) + ":2"
			case "capture":
				event.CaptureID = strings.Repeat("f", 32)
			case "artifact":
				event.ArtifactSHA256 = "sha256:" + strings.Repeat("0", 64)
			case "dns_epoch":
				event.DNSEpoch++
				event.NetworkContextID, event.DNSContextID, _ = ContextIDs(event.AndroidNetworkGeneration, event.NetworkGeneration, event.DNSEpoch)
			case "network":
				event.AndroidNetworkGeneration++
				event.NetworkContextID, event.DNSContextID, _ = ContextIDs(event.AndroidNetworkGeneration, event.NetworkGeneration, event.DNSEpoch)
			}
			result, err := Apply(Snapshot{}, scope, []Event{event}, 1010)
			if err != nil || result.Rejected != 1 || result.Changed || len(result.Snapshot.Records) != 0 {
				t.Fatalf("%s/%s acquired reader's source: %+v %v", stage, change, result, err)
			}
		}
	}
	started := testEvent(scope, "op:started", "dns_exchange", "pending")
	started.Stage = "started"
	started.EndedUnixNS = 0
	started.ElapsedNS = 0
	result, err := Apply(Snapshot{}, scope, []Event{started}, 1010)
	if err != nil || result.Ignored != 1 || result.Changed {
		t.Fatal("intermediate observation became failure or durable learned result")
	}
}

func TestDNSFactsCapacityExpiryAndDetachedProspectiveSnapshot(t *testing.T) {
	scope := testScope()
	snapshot := Snapshot{}
	for block := 0; block < 2; block++ {
		events := make([]Event, 128)
		for i := range events {
			events[i] = testEvent(scope, fmt.Sprintf("op:%d", block*128+i), "dns_exchange", "unknown")
		}
		result, err := Apply(snapshot, scope, events, 1010)
		if err != nil || result.Accepted != 128 {
			t.Fatalf("bounded batch=%+v %v", result, err)
		}
		snapshot = result.Snapshot
	}
	extra := testEvent(scope, "op:overflow", "dns_exchange", "failed")
	full, err := Apply(snapshot, scope, []Event{extra}, 1020)
	if err != nil || full.Rejected != 1 || full.Receipts[0].Reason != "evidence_capacity" || full.Changed || !reflect.DeepEqual(full.Snapshot, snapshot) {
		t.Fatal("full capacity overwrote unexpired evidence or hid disposition")
	}
	extra.OperationID = "op:new"
	extra.StartedUnixNS = 400_000_000_000
	extra.ObservedUnixNS = 400_001_000_000
	extra.EndedUnixNS = extra.ObservedUnixNS
	newer, err := Apply(snapshot, scope, []Event{extra}, 400_010)
	if err != nil || newer.Accepted != 1 || len(newer.Snapshot.Records) != 1 || len(snapshot.Records) != 256 {
		t.Fatal("expiry changed caller state or prevented bounded recovery")
	}
	invalid := snapshot
	invalid.Records = append([]Record(nil), snapshot.Records...)
	invalid.Records[0].ContentSHA256 = "forged"
	if _, err := Apply(invalid, scope, nil, 1020); err == nil {
		t.Fatal("corrupt persisted native fact accepted")
	}
}

func TestDNSFactsSourceTTLAndMalformedBatchFailWithoutPartialCommit(t *testing.T) {
	scope := testScope()
	good := testEvent(scope, "op:good", "dns_exchange", "response")
	good.ResponseCode = 0
	good.Addresses = []string{"192.0.2.4"}
	good.ResponseTTLKnown = true
	good.ResponseMinTTLSeconds = 0
	result, err := Apply(Snapshot{}, scope, []Event{good}, 1010)
	if err != nil || result.Accepted != 1 || result.Snapshot.Records[0].Event.ResponseMinTTLSeconds != 0 {
		t.Fatal("current fact invented a positive DNS lease")
	}
	bad := good
	bad.OperationID = "op:bad"
	bad.Host = "https://user:secret@resolver/private"
	if _, err := Apply(Snapshot{}, scope, []Event{good, bad}, 1010); err == nil {
		t.Fatal("malformed batch partially accepted or leaked URL")
	}
	stale, err := Apply(result.Snapshot, scope, []Event{good}, 400_010)
	if err != nil || stale.Rejected != 1 || stale.Receipts[0].Reason != "expired_observation" {
		t.Fatal("expired duplicate renewed DNS evidence")
	}
}

func TestDNSFactsKeepHistoricalSourceAndNeverReactivateItsRecovery(t *testing.T) {
	old := testScope()
	oldEvent := testEvent(old, "op:old", "dns_exchange", "failed")
	first, err := Apply(Snapshot{}, old, []Event{oldEvent}, 1010)
	if err != nil {
		t.Fatal(err)
	}
	current := old
	current.Capture.CaptureID = strings.Repeat("f", 32)
	current.Capture.DNSEpoch = 4
	current.Capture.NetworkContextID, current.Capture.DNSContextID, _ = ContextIDs(current.Capture.AndroidNetworkGeneration, current.Capture.NetworkGeneration, current.Capture.DNSEpoch)
	currentEvent := testEvent(current, "op:current", "dns_exchange", "response")
	second, err := Apply(first.Snapshot, current, []Event{currentEvent}, 1020)
	if err != nil || second.Accepted != 1 || len(second.Snapshot.Records) != 2 || second.Snapshot.Records[0].ReportScope != old || second.Snapshot.Records[1].ReportScope != current {
		t.Fatal("historical capture was discarded or rewritten as current")
	}
	late, err := Apply(second.Snapshot, old, []Event{oldEvent}, 1030)
	if err != nil || late.Duplicate != 1 || late.Changed {
		t.Fatal("frozen pending report reactivated or changed a capture")
	}
	retagged := old
	retagged.ConfigurationRevision = "sha256:" + strings.Repeat("9", 64)
	conflict, err := Apply(second.Snapshot, retagged, []Event{oldEvent}, 1030)
	if err != nil || conflict.Rejected != 1 || conflict.Receipts[0].Reason != "event_scope_conflict" {
		t.Fatal("historical event acquired a new configuration identity")
	}
}
