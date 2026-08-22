package mihomo

import (
	"encoding/json"
	"fmt"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/routing"
	"github.com/seanbao/netpilot/internal/rulerepair"
)

// These retained positive cases now use the real scoped grant, original
// observation and prepared actors. Global planning candidates grant no probe.
func TestScopedManualComparisonRuleExplanationFromCompletedNativeLedger(t *testing.T) {
	for _, layer := range []string{"adapter", "tls"} {
		t.Run(layer, func(t *testing.T) { scopedComparisonRuleExplanationCase(t, layer, "domain_address") })
	}
}

func TestScopedManualComparisonRuleExplanationBoundaries(t *testing.T) {
	for _, ruleCase := range []string{"shared_ip_other_domain", "unknown_before_direct", "duplicate_rule", "row_budget"} {
		t.Run(ruleCase, func(t *testing.T) { scopedComparisonRuleExplanationCase(t, "adapter", ruleCase) })
	}
}

func TestManualComparisonCannotUsePlanningCandidatesWithoutScopedCapture(t *testing.T) {
	for index, candidates := range [][]string{{"AUTO", "DIRECT"}, {"AUTO", "test-node"}, {"DIRECT"}} {
		t.Run(fmt.Sprint(index), func(t *testing.T) {
			request := manualCatalogVerificationFixture(t, nil)
			request.Target = routing.TargetIdentity{Kind: routing.TargetDomain, Value: "a.example", Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny}
			request.CandidateTags = candidates
			before, _ := RouteAttemptObservationStatusJSON()
			beginManualVerification(t, request)
			result := awaitManualVerification(t, request.Ticket, func(r targetVerificationReceipt) bool { return r.Disposition != "running" })
			if result.Disposition != "rejected" || result.ReasonCode != "candidate_not_authorized" || len(result.Results) != 0 || result.DNSExchanges != 0 ||
				result.ComparisonIdentitySHA256 != "" || result.RuleExplanation != nil || result.NativeCallsPending {
				t.Fatalf("plain candidate bypass acquired diagnostic or comparison authority: %+v", result)
			}
			operations.Lock()
			job := targetVerifications.jobs[request.Ticket.VerificationID]
			minted := job.comparison != nil || job.scopedComparison != nil
			operations.Unlock()
			if minted {
				t.Fatal("rejected plain request retained a comparison")
			}
			if after, _ := RouteAttemptObservationStatusJSON(); after != before {
				t.Fatal("rejected plain check became passive learning")
			}
		})
	}
}

func scopedComparisonRuleExplanationCase(t *testing.T, failedLayer, ruleCase string) {
	t.Helper()
	later := "  - AND,((DOMAIN,{{HOST}}),(IP-CIDR,8.8.8.8/32)),DIRECT\n"
	switch ruleCase {
	case "shared_ip_other_domain":
		later = "  - AND,((DOMAIN,sibling.{{HOST}}),(IP-CIDR,8.8.8.8/32)),DIRECT\n"
	case "unknown_before_direct":
		later = "  - SRC-IP-CIDR,192.0.2.0/24,DIRECT\n" + later
	case "duplicate_rule":
		later = "  - DOMAIN,{{HOST}},Review\n" + later
	case "row_budget":
		prefix := ""
		for i := 0; i < 17; i++ {
			prefix += fmt.Sprintf("  - DOMAIN,other%d.invalid,DIRECT\n", i)
		}
		later = prefix + later
	}
	// MATCH,REJECT is a known matching predicate. Supply an actual unsupported
	// source predicate to retain the original first-unknown explanation gate.
	rules := "rules:\n  - DOMAIN,{{HOST}},Review\n" + later + "  - DOMAIN,b.example,DIRECT\n  - DOMAIN,blocked.example,REJECT\n  - SRC-IP-CIDR,192.0.2.0/24,DIRECT\n  - MATCH,REJECT\n"
	f := scopedComparisonNativeFixture(t, failedLayer, nil, netip.MustParseAddr("8.8.8.8"), rules)
	before, _ := RouteAttemptObservationStatusJSON()
	if begin := beginManualVerification(t, f.r); begin.Disposition != "running" || begin.ComparisonIdentitySHA256 != "" {
		t.Fatal("scoped diagnostic not admitted", begin)
	}
	result := awaitManualVerification(t, f.r.Ticket, func(r targetVerificationReceipt) bool { return r.Disposition != "running" })
	if result.Disposition != "completed" || result.ComparisonIdentitySHA256 == "" || result.NativeCallsPending || len(result.Results) != 2 ||
		f.good.Load() != 1 || f.bad.Load() != f.originalCalls+1 || f.originCalls.Load() != 1 {
		t.Fatal("actual completed scoped comparison missing", result)
	}
	explanation := result.RuleExplanation
	if explanation == nil || explanation.Status != "available" || explanation.MatchedIndex != 0 || explanation.OriginalPath != "Review" ||
		explanation.MatchedFingerprint != result.RuleFingerprint || explanation.ValidUntilUnixMS <= explanation.CapturedAtUnixMS || len(explanation.Later) == 0 {
		t.Fatalf("scoped original match did not retain its read-only rule explanation: %+v", explanation)
	}
	switch ruleCase {
	case "domain_address", "shared_ip_other_domain":
		want := "matches"
		if ruleCase == "shared_ip_other_domain" {
			want = "does_not_match"
		}
		if len(explanation.Later) != 4 || explanation.Later[0].Index != 1 || explanation.Later[0].Path != "DIRECT" ||
			explanation.Later[0].PredicateResult != want || explanation.Complete || explanation.RowsTruncated || explanation.Later[3].PredicateResult != "unknown" {
			t.Fatalf("domain/address identity or unknown barrier changed: %+v", explanation)
		}
	case "unknown_before_direct":
		if len(explanation.Later) != 1 || explanation.Later[0].PredicateResult != "unknown" || explanation.Complete || explanation.RowsTruncated {
			t.Fatalf("jumped over unsupported source predicate: %+v", explanation)
		}
	case "duplicate_rule":
		if explanation.Later[0].Index != 1 || explanation.Later[0].Fingerprint != explanation.MatchedFingerprint || explanation.Later[1].Index != 2 {
			t.Fatalf("duplicate rule positions collapsed: %+v", explanation)
		}
	case "row_budget":
		if len(explanation.Later) != 16 || !explanation.RowsTruncated {
			t.Fatalf("rule explanation exceeded display budget: %+v", explanation)
		}
		for _, row := range explanation.Later {
			if row.PredicateResult != "does_not_match" {
				t.Fatal("truncation exposed an unretained later conclusion")
			}
		}
	}
	witness, err := ReadRuntimeTemporaryTargetScopedComparison(t.Context(), f.r.Ticket.VerificationID)
	if err != nil || witness == nil || !witness.NativeCurrent() {
		t.Fatal("actual completed ledger witness missing", err)
	}
	facts := witness.Facts()
	if facts.IdentitySHA256 != result.ComparisonIdentitySHA256 || facts.DestinationIP != "8.8.8.8" || facts.Original.Layers[len(facts.Original.Layers)-1].Name != failedLayer ||
		explanation.ValidUntilUnixMS != facts.ValidUntilUnixMS || facts.Selected.BodySHA256 != f.r.HTTP.BodySHA256 || !facts.Selected.BodyComplete {
		t.Fatal("explanation lost scoped fixed-address provenance", facts)
	}
	operations.Lock()
	legacy := targetVerifications.jobs[f.r.Ticket.VerificationID].comparison
	operations.Unlock()
	if legacy != nil {
		t.Fatal("scoped explanation manufactured a legacy comparison")
	}
	source, err := ReadRuntimePersistentRepairScopedSource(t.Context(), appservice.RuntimePersistentRepairScopedSourceRequest{Preparation: f.p, Comparison: witness, SelectedCandidateReference: f.r.ScopedSelectedCandidateReference})
	if err != nil || source == nil || !source.NativeCurrent() {
		t.Fatal("same scoped proof cannot supply independent persistent review", err)
	}
	frozen, err := rulerepair.FreezeSnapshot(source.Facts().ScopeSnapshot)
	if err != nil || frozen.Identity() != explanation.SnapshotSHA256 {
		t.Fatal("explanation and persistent review borrowed different native snapshots", err)
	}
	if ruleCase == "domain_address" && failedLayer == "adapter" {
		operations.Lock()
		stored := targetVerifications.jobs[f.r.Ticket.VerificationID].receipt.RuleExplanation
		captured := stored.CapturedAtUnixMS
		stored.CapturedAtUnixMS = time.Now().Add(time.Second).UnixMilli()
		operations.Unlock()
		read := awaitManualVerification(t, f.r.Ticket, func(r targetVerificationReceipt) bool { return r.Disposition == "completed" })
		operations.Lock()
		stored.CapturedAtUnixMS = captured
		operations.Unlock()
		if read.RuleExplanation == nil || read.RuleExplanation.Status != "unavailable" || read.RuleExplanation.ReasonCode != "source_changed_or_expired" {
			t.Fatal("clock before retained explanation capture was accepted", read)
		}
	}
	encoded, _ := json.Marshal(explanation)
	replay := beginManualVerification(t, f.r)
	again, _ := json.Marshal(replay.RuleExplanation)
	if string(encoded) != string(again) || replay.ComparisonIdentitySHA256 != result.ComparisonIdentitySHA256 || f.good.Load() != 1 || f.bad.Load() != f.originalCalls+1 {
		t.Fatal("replay recaptured explanation or sent new diagnostic work")
	}
	if after, _ := RouteAttemptObservationStatusJSON(); after != before {
		t.Fatal("scoped explanation became passive learning")
	}
	operations.Lock()
	old := dnsRuntimeToken
	dnsRuntimeToken = strings.Repeat("9", 32)
	operations.Unlock()
	defer func() { operations.Lock(); dnsRuntimeToken = old; operations.Unlock() }()
	historical := awaitManualVerification(t, f.r.Ticket, func(r targetVerificationReceipt) bool { return r.Disposition == "completed" })
	if historical.ComparisonIdentitySHA256 != result.ComparisonIdentitySHA256 || historical.RuleExplanation == nil || historical.RuleExplanation.Status != "unavailable" ||
		historical.RuleExplanation.ReasonCode != "source_changed_or_expired" || len(historical.RuleExplanation.Later) != 0 {
		t.Fatal("source change revived current explanation or changed historical comparison", historical)
	}
	if _, err := ReadRuntimeTemporaryTargetScopedComparison(t.Context(), f.r.Ticket.VerificationID); err == nil {
		t.Fatal("source change kept scoped proof currently usable")
	}
}
