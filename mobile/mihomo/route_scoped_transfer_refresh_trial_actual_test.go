package mihomo

import (
	"context"
	"crypto/sha256"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
)

// The original opaque trial outlives a normally replaced 30s allocation
// capture. This host uses real Core consent, SOCKS/HTTP streams and native
// admission/terminal custody; it does not model Android TLS/DNS/CONNECT.
// Every business resource runs once. Only the original deadline is awaited;
// neither execution nor trial clocks, identities or budgets are edited.
func TestScopedTransferActualTrialAfterNaturalCaptureReplacement(t *testing.T) {
	l := newScopedTransferNativeLab(t)
	old := installedScopedEnhancements.Load().sessions[0]
	grantsBefore, err := l.f.service.ReadEnhancementGrants(context.Background(), l.f.profile.ID)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		rows := l.download(t)
		terminals := 0
		for _, row := range rows {
			facts := row.Facts()
			if facts.Kind == "transport_closed" {
				terminals++
				if facts.Flow == nil || !facts.Flow.TerminalSettled() {
					t.Fatal("baseline lacks its original durable terminal ACK", i)
				}
			}
		}
		if terminals != 1 || l.slow.tcpConnects.Load() != int64(i+1) || l.fast.tcpConnects.Load() != 0 {
			t.Fatal("three independent complete baselines required", i, terminals)
		}
	}
	health := l.health(t)
	trial := health.Trial
	if trial == nil || !trial.Current() || health.TransferTrialPreference == nil {
		t.Fatal("three genuine baselines did not issue a current trial")
	}
	originalTrial := trial.Metadata()
	if originalTrial.ValidUntilUnixMS <= old.deadline.UnixMilli()+12_000 {
		t.Fatal("fixture cannot exercise original capture expiry within the unmodified trial lifetime")
	}
	if wait := time.Until(old.deadline); wait > 0 {
		timer := time.NewTimer(wait + time.Millisecond)
		<-timer.C
	}
	if time.Now().Before(old.deadline) || old.Current() {
		t.Fatal("original allocation capture did not naturally expire")
	}
	publication, owner, dns := old.facts.Source, old.owner, old.dns
	oldCore := l.collection
	scopedMigrationReadmit(t, &l.f)
	l.collection, l.learner = scopedMigrationRefresh(t, l.f, l.planning, oldCore)
	fresh := installedScopedEnhancements.Load().sessions[0]
	if fresh == old || fresh.owner != owner || fresh.dns != dns || fresh.facts.Source != publication ||
		!ruleauthority.IsCurrent(publication) || !fresh.Current() || !l.collection.Current() || !l.learner.Current() || old.Current() ||
		fresh.binding.CaptureID == old.binding.CaptureID || fresh.binding.CatalogCaptureID == old.binding.CatalogCaptureID ||
		fresh.binding.ValidUntilUnixMS <= time.Now().UnixMilli()+12_000 {
		t.Fatal("normal exact replacement did not retain parent authority and a genuinely fresh allocation capture")
	}
	health = l.health(t)
	if health.Trial != trial || health.Trial.Metadata() != originalTrial || !trial.Current() || health.TransferTrialPreference == nil {
		t.Fatalf("fresh cohort lost or renewed the original unexpired trial: same_pointer=%t metadata_equal=%t preference=%t current=%t",
			health.Trial == trial, health.Trial != nil && health.Trial.Metadata() == originalTrial, health.TransferTrialPreference != nil, trial.Current())
	}

	// Detached observation only. Observe the single original trial exchange;
	// no callback reads Current or changes selection/admission authority.
	diagnostics := make(chan tunnel.RouteSelectionDiagnosticResult, 64)
	var dropped atomic.Uint32
	restore := tunnel.SetRouteSelectionDiagnosticObserver(func(row tunnel.RouteSelectionDiagnosticResult) {
		select {
		case diagnostics <- row:
		default:
			dropped.Add(1)
		}
	})
	defer restore()
	const sourcePort = 33401
	body, metadata, exchangeErr := scopedRepeatDownloadExchange(t, "scope.example", sourcePort)
	var observed []tunnel.RouteSelectionDiagnosticResult
	for len(diagnostics) != 0 {
		observed = append(observed, <-diagnostics)
	}
	for _, row := range observed {
		t.Logf("original post-refresh trial diagnostic: %+v", row)
	}
	if exchangeErr != nil || sha256.Sum256(body) != sha256.Sum256(l.fast.body) || metadata.RouteScopedExecution == nil || dropped.Load() != 0 {
		t.Fatalf("one post-refresh trial lacked its actual scoped body: error=%v bytes=%d scoped=%t dropped=%d", exchangeErr, len(body), metadata.RouteScopedExecution != nil, dropped.Load())
	}
	selections, nativeAdmissions, coreAdmissions := 0, 0, 0
	for _, row := range observed {
		if row.SourcePort != sourcePort || row.DestinationPort != 80 || row.RuleIndex != 0 || row.Source != fresh.facts.Source {
			t.Fatal("diagnostic is not causally bound to the original post-refresh exchange", row)
		}
		switch {
		case row.EventKind == "selection_return":
			selections++
			if !row.SelectorScoped || !row.MetadataScoped || row.OriginalRetained || row.ApplyStage != "scoped_apply_applied" {
				t.Fatal("fresh cohort trial selection fell back", row)
			}
		case row.OutcomeStage == "native_flow_admitted":
			nativeAdmissions++
		case row.OutcomeStage == "mobile_core_flow_admitted":
			coreAdmissions++
		}
	}
	if selections != 1 || nativeAdmissions != 1 || coreAdmissions != 1 || l.fast.tcpConnects.Load() != 1 || l.slow.tcpConnects.Load() != 3 {
		t.Fatalf("fresh cohort did not admit exactly its one candidate trial: selection=%d native=%d core=%d candidate=%d baseline=%d", selections, nativeAdmissions, coreAdmissions, l.fast.tcpConnects.Load(), l.slow.tcpConnects.Load())
	}
	rows := DrainScopedEnhancementTCPOutcomes(MaxScopedEnhancementTCPOutcomeDrain)
	terminals := 0
	var terminal appservice.RuntimeEnhancementTargetOutcome
	for _, row := range rows {
		facts := row.Facts()
		if facts.Selection == nil || facts.Selection.ActualAttemptLane != "trial_candidate" || facts.Selection.TrialIdentitySHA256 != originalTrial.IdentitySHA256 ||
			facts.Selection.SelectedCandidateIdentity != originalTrial.BaselineIdentity || facts.CandidateIdentity != originalTrial.CandidateIdentity || facts.Trial != trial {
			t.Fatal("post-refresh native outcome lost the original opaque trial/actual candidate lane", facts.Selection)
		}
		if facts.Kind == "transport_closed" {
			terminal, terminals = facts, terminals+1
		}
	}
	if terminals != 1 || terminal.Flow == nil || terminal.AttemptID == "" || terminal.UploadBytes == 0 || terminal.DownloadBytes < uint64(len(body)) {
		t.Fatal("post-refresh actual candidate body lacks one distinct native terminal", terminals)
	}
	result, ingestErr := l.learner.Ingest(context.Background(), rows)
	if ingestErr != nil || result.Accepted != len(rows) || result.Ignored != 0 || !terminal.Flow.TerminalSettled() {
		t.Fatal("fresh learner did not durably ACK the original candidate terminal", result, ingestErr)
	}
	l.assertActualBudgetRead(t, trial, 1, 0, 2)
	grantsAfter, err := l.f.service.ReadEnhancementGrants(context.Background(), l.f.profile.ID)
	if err != nil || grantsBefore.ProfileID != grantsAfter.ProfileID || grantsBefore.ConfigurationRevision != grantsAfter.ConfigurationRevision ||
		grantsBefore.CollectionRevision != grantsAfter.CollectionRevision || !reflect.DeepEqual(grantsBefore.Slots, grantsAfter.Slots) ||
		!reflect.DeepEqual(grantsBefore.SlotRevisions, grantsAfter.SlotRevisions) || l.slow.httpRequests.Load() != 3 || l.fast.httpRequests.Load() != 1 ||
		trial.Metadata() != originalTrial || !fresh.Current() {
		t.Fatal("normal replacement changed consent, renewed trial authority or replayed a resource", err)
	}
}
