package mihomo

import (
	"context"
	"crypto/sha256"
	"sync"
	"testing"
	"time"

	"github.com/metacubex/mihomo/tunnel"
)

func TestTerminalDiagnosticActualMobileAdmissionClaimAndOriginalExpiry(t *testing.T) {
	for _, scenario := range []string{"claimed_then_settled", "original_expiry", "observer_panic"} {
		t.Run(scenario, func(t *testing.T) {
			drainScopedTCPQueueForTest()
			f, socks, planning := scopedSocketFixture(t)
			_ = scopedEnhancementIssue(t, f, scopedSocketReview(t, f, false, true), 49008)
			_, learner := scopedMigrationRefresh(t, f, planning, nil)
			var mu sync.Mutex
			var observations []tunnel.RouteSelectionDiagnosticResult
			restore := tunnel.SetRouteSelectionDiagnosticObserver(func(value tunnel.RouteSelectionDiagnosticResult) {
				if value.EventKind != "scoped_observation_return" {
					return
				}
				if scenario == "observer_panic" {
					panic("diagnostic failure, not business failure")
				}
				mu.Lock()
				observations = append(observations, value)
				mu.Unlock()
			})
			defer restore()
			body, _, err := scopedTCPExchange(t, "scope.example")
			if err != nil || sha256.Sum256(body) != sha256.Sum256(socks.body) {
				t.Fatal("diagnostic changed original complete request", err)
			}
			session := installedScopedEnhancements.Load().sessions[0]
			session.flowMu.Lock()
			var original *tunnel.RouteScopedTCPFlow
			for native := range session.flows {
				original = native
			}
			session.flowMu.Unlock()
			if original == nil || original.ClosedAtUnixMS() <= 0 || original.TerminalOutcome() == nil {
				t.Fatal("actual closed socket lost original terminal")
			}
			closed := original.ClosedAtUnixMS()
			if scenario == "original_expiry" {
				// A delayed TEST consumer reaches the original Close-anchored
				// terminal fence. There is no production wait or renewed close.
				if wait := time.Until(time.UnixMilli(closed + ScopedEnhancementClosedTerminalRetention.Milliseconds() + 2)); wait > 0 {
					time.Sleep(wait)
				}
			}
			rows := DrainScopedEnhancementTCPOutcomes(64)
			terminalCount := 0
			var actualTerminal *ScopedEnhancementTCPOutcome
			for _, row := range rows {
				if row.Facts().Kind == "transport_closed" {
					terminalCount++
					actualTerminal = row.(*ScopedEnhancementTCPOutcome)
					if row.Facts().Flow.TerminalSettled() {
						t.Fatal("diagnostic/claim invented Core ACK")
					}
				}
			}
			if scenario == "original_expiry" {
				if terminalCount != 0 {
					t.Fatal("expired original terminal was claimed")
				}
			} else {
				if terminalCount != 1 {
					t.Fatal("actual original terminal claim lost", terminalCount)
				}
				result, err := learner.Ingest(context.Background(), rows)
				if err != nil || result.Accepted != len(rows) {
					t.Fatal("original Core ingestion changed", err, result)
				}
				if actualTerminal == nil || !actualTerminal.facts.Flow.TerminalSettled() {
					t.Fatal("actual accepted Core terminal did not settle")
				}
				actualTerminal.AcknowledgeSettledTargetOutcome()
				if len(DrainScopedEnhancementTCPOutcomes(64)) != 0 {
					t.Fatal("actual Core acknowledgement did not release the original slot")
				}
			}
			_ = DrainScopedEnhancementTCPOutcomes(64)
			if original.ClosedAtUnixMS() != closed || socks.tcpConnects.Load() != 1 || socks.httpRequests.Load() != 1 {
				t.Fatal("diagnostics renewed deadline or replayed business")
			}
			if scenario == "observer_panic" {
				return
			}
			mu.Lock()
			defer mu.Unlock()
			counts := make(map[string]int)
			for _, value := range observations {
				counts[value.OutcomeStage]++
				if value.RuleFingerprint == "" || value.CandidateSHA256 == "" || value.GuardCurrentKnown || value.AdapterErrorKnown {
					t.Fatal("observation diagnostic inferred validation/error", value)
				}
				if value.OutcomeStage == "mobile_terminal_claimed" && (!value.ConnectionClosedKnown || !value.ConnectionClosed ||
					!value.TerminalCapturedKnown || !value.TerminalCaptured || !value.TerminalClaimedKnown || !value.TerminalClaimed || !value.StageAcceptedKnown || !value.StageAccepted) {
					t.Fatal("original terminal claim facts missing", value)
				}
				if value.OutcomeStage == "mobile_core_flow_admitted" && (!value.ObservationAdmittedKnown || !value.ObservationAdmitted ||
					value.TerminalCapturedKnown || value.TerminalClaimedKnown || value.ConnectionClosedKnown) {
					t.Fatal("Core admission became terminal/adoption attestation", value)
				}
			}
			if counts["mobile_core_flow_admitted"] != 1 || counts["native_terminal_dispatched"] != 1 {
				t.Fatal("actual native/Core once stages missing", counts)
			}
			if scenario == "original_expiry" {
				if counts["mobile_terminal_expired"] != 1 || counts["mobile_terminal_claimed"] != 0 {
					t.Fatal("terminal expiry diagnostic renewed claim", counts)
				}
			} else if counts["mobile_terminal_claimed"] != 1 {
				t.Fatal("terminal claim diagnostic repeated/missing", counts)
			}
		})
	}
}
