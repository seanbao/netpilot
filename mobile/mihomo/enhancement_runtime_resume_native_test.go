package mihomo

import (
	"crypto/sha256"
	"fmt"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

// The retained SQLite bytes and real Native parser are both replaced at their
// actual lifecycle boundaries. No synthetic outcomes or candidate name joins
// can make the first resumed request skip the original broken SOCKS leaf.
func TestScopedConsentResumeAcrossActualStopAndSQLiteReopenUsesPassiveHealthForFirstNewBody(t *testing.T) {
	drainScopedTCPQueueForTest()
	dir := t.TempDir()
	svc, err := appservice.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	socks := newScopedSOCKSFixture(t)
	yaml := scopedSOCKSYAML(t, socks) // Retain the exact broken and healthy ports.
	yaml = "rule-providers:\n  resumed-domains:\n    type: inline\n    behavior: domain\n    payload: [scope.example]\n" + strings.Replace(yaml, "  - MATCH,Review", "  - RULE-SET,resumed-domains,Review\n  - MATCH,REJECT", 1)
	f := newEnhancementGrantNativeFixtureWithYAMLStrategyOwnerAndService(t, yaml, "RUNTIME_STRATEGY_LATENCY_FIRST", model.TunnelArtifactOwnerRuleResolutionUnavailable, svc)
	scopedMigrationIngress(t)
	planning := scopedEnhancementDNSPlanning(t, f)
	// The Host fixture attests its one isolated loopback namespace. This is a
	// typed Host-port proof, not evidence of Android underlay continuity.
	underlay := "sha256:" + strings.Repeat("4", 64)
	planning.Network.StableUnderlaySHA256 = underlay
	ordinal := uint32(2) // The actual RULE-SET occurrence, after the two original domain rules.
	first, learner := scopedMigrationInstall(t, f, planning, &ordinal, 47801)
	if first.Len() != 1 {
		t.Fatal("initial exact confirmed cohort", first.Len())
	}
	cold, _ := scopedMigrationBody(t, socks, "scope.example", 80, 3)
	settle := func(l *appservice.RuntimeEnhancementTargetLearner, rows []appservice.RuntimeEnhancementTargetOutcomeWitness) {
		t.Helper()
		result, err := l.Ingest(t.Context(), rows)
		if err != nil || result.Accepted != len(rows) || result.Ignored != 0 {
			t.Fatal("original real outcomes not committed", result, err)
		}
		for _, row := range rows {
			facts := row.Facts()
			if facts.Kind == "transport_closed" && (facts.Flow == nil || !facts.Flow.TerminalSettled()) {
				t.Fatal("real EOF did not receive its exact Core settlement")
			}
			if actual, ok := row.(*ScopedEnhancementTCPOutcome); ok && facts.Kind == "adapter_error" && actual.TargetObservationPending() {
				t.Fatal("original failed candidate did not receive its exact durable ACK")
			}
		}
	}
	settle(learner, cold)
	query := cold[0].Facts().Query
	priorWinner := ""
	for _, row := range cold {
		if row.Facts().Kind == "transport_closed" {
			priorWinner = row.Facts().CandidateIdentity
		}
	}
	hasOriginalHealthyFact := func(rows []routing.ScopedNativeRankHealth, winner string) bool {
		for _, row := range rows {
			if row.Identity == winner && row.Health.State == routing.PathHealthHealthy && row.Health.EvidenceCount == 1 {
				return true
			}
		}
		return false
	}
	if query.RuleProviderSemanticSHA256 == "" {
		t.Fatal("actual matched RULE-SET proof did not enter the original authenticated query")
	}
	health, ok := learner.Read(cold[0].Lease(), query, time.Now().UnixMilli())
	if !ok || priorWinner == "" || !hasOriginalHealthyFact(health.Health, priorWinner) || len(health.Health) > len(query.Candidates) || socks.tcpConnects.Load() != 1 || socks.httpRequests.Load() != 1 {
		t.Fatal("actual cold failure/alternate full-body learning missing", health, ok)
	}
	grants, err := svc.ReadEnhancementGrants(t.Context(), f.profile.ID)
	if err != nil || len(grants.Slots) != 1 || grants.Slots[0].Record == nil || grants.Slots[0].Record.Scope.Rule == nil || grants.Slots[0].Record.Scope.Rule.RuleProviderSemanticSHA256 != query.RuleProviderSemanticSHA256 {
		t.Fatal("one explicit original RULE-SET consent with complete provider semantics", grants, err)
	}
	readCache := func(s *appservice.Service) []appservice.RuntimeEnhancementTargetCacheEntry {
		t.Helper()
		read, err := s.ReadRuntimeEnhancementTargetCache(t.Context(), appservice.RuntimeEnhancementTargetCacheRequest{
			ProfileID: f.profile.ID, Target: &query.Target.Identity, NowUnixMS: time.Now().UnixMilli()})
		if err != nil || len(read.Entries) == 0 {
			t.Fatal("retained original passive cache", err)
		}
		return read.Entries
	}
	parent := t
	prior := first
	priorLease := cold[0].Lease()
	for index, phase := range []string{"same_service_stop_start", "sqlite_close_reopen"} {
		t.Run(phase, func(t *testing.T) {
			before := readCache(svc)
			var factObserved, factUntil int64
			for _, entry := range before {
				for _, record := range entry.Evidence.Records {
					for _, event := range record.Events {
						factObserved = max(factObserved, event.ObservedAtUnixMS)
						factUntil = max(factUntil, event.ValidUntilUnixMS)
					}
				}
			}
			beforeIO, beforeHTTP := socks.tcpConnects.Load(), socks.httpRequests.Load()
			ClearScopedEnhancementExecution(f.catalog.Catalog.Source.OwnerEpoch)
			ClearRouteAuthorityOwner(f.catalog.Catalog.Source.OwnerEpoch)
			if index == 1 {
				if err := svc.Close(); err != nil {
					t.Fatal(err)
				}
				svc, err = appservice.Open(dir)
				if err != nil {
					t.Fatal(err)
				}
			}
			owner := fmt.Sprintf("rm1:%032x:%d", 47802+index, index+2)
			f = retainedEnhancementGrantNativeFixture(parent, yaml, "RUNTIME_STRATEGY_LATENCY_FIRST", model.TunnelArtifactOwnerRuleResolutionUnavailable,
				svc, true, f.profile, owner)
			planning = scopedEnhancementDNSPlanning(parent, f)
			planning.Network.StableUnderlaySHA256 = underlay
			native, resumed := scopedMigrationRefresh(t, f, planning, nil)
			if !native.Current() || native == prior || native.Len() != 1 || priorLease.Current() {
				t.Fatal("fresh actual actor did not replace the stopped original lease")
			}
			afterGrants, err := svc.ReadEnhancementGrants(t.Context(), f.profile.ID)
			if err != nil || grants.CollectionRevision != afterGrants.CollectionRevision || !reflect.DeepEqual(grants.Slots, afterGrants.Slots) || !reflect.DeepEqual(grants.SlotRevisions, afterGrants.SlotRevisions) {
				t.Fatal("source revalidation rewrote consent or replayed Confirm", err)
			}
			after := readCache(svc)
			if len(before) != len(after) {
				t.Fatal("prepare/read created or deleted a passive fact")
			}
			for _, old := range before {
				found := false
				for _, current := range after {
					if current.ID == old.ID {
						// ReduceTargetEvidence stamps a detached read snapshot at
						// NowUnixMS. Raw entry/event time and all summary counts,
						// sources and original deadlines must remain unchanged.
						readAdvanced := current.Evidence.ObservedAtUnixMS >= old.Evidence.ObservedAtUnixMS
						current.Evidence.ObservedAtUnixMS = old.Evidence.ObservedAtUnixMS
						found = readAdvanced && reflect.DeepEqual(old.Evidence, current.Evidence) && old.Source == current.Source && old.ObservedAtUnixMS == current.ObservedAtUnixMS && old.ValidUntilUnixMS == current.ValidUntilUnixMS
					}
				}
				if !found {
					t.Fatal("read/reissue changed the original source, fact time, deadline or counts", old.ID)
				}
			}
			session := native.private.set.sessions[0]
			lane := session.networks["tcp"]
			fresh := query
			fresh.DNSContextID, fresh.OriginalCandidateIdentity = session.dns.source.DNSContextID, lane.original
			rules, err := session.native.catalog.catalog.Page(int(query.BindingOrdinal), 1)
			if err != nil || len(rules) != 1 || rules[0].BindingOrdinal != query.BindingOrdinal || rules[0].RuleSpace != query.RuleSpace || rules[0].RuleFingerprint != query.RuleFingerprint {
				t.Fatal("fresh actual Native matched rule is unavailable", err)
			}
			fresh.RuleProviderSemanticSHA256 = rules[0].RuleProviderSemanticSHA256
			if fresh.RuleProviderSemanticSHA256 != query.RuleProviderSemanticSHA256 {
				t.Fatal("fresh actual catalog changed the retained RULE-SET content semantics")
			}
			fresh.Candidates = nil
			winnerSemantic := ""
			for _, candidate := range query.Candidates {
				if candidate.Identity == priorWinner {
					winnerSemantic = candidate.SemanticSHA256
				}
			}
			wantWinner := ""
			for _, branch := range lane.branches {
				fresh.Candidates = append(fresh.Candidates, routing.ScopedNativeRankCandidate{Identity: branch.info.Identity, Direction: branch.info.Direction, SemanticSHA256: branch.info.SemanticSHA256})
				if winnerSemantic != "" && branch.info.SemanticSHA256 == winnerSemantic {
					if wantWinner != "" {
						t.Fatal("original successful branch has an ambiguous fresh semantic mapping")
					}
					wantWinner = branch.info.Identity
				}
			}
			if reflect.DeepEqual(fresh.Candidates, query.Candidates) || fresh.OriginalCandidateIdentity == query.OriginalCandidateIdentity {
				t.Fatal("actual parser restart did not replace capture-local candidate identities")
			}
			projected, ok := resumed.Read(session.lease, fresh, time.Now().UnixMilli())
			if !ok || wantWinner == "" || wantWinner == lane.original || !hasOriginalHealthyFact(projected.Health, wantWinner) || len(projected.Health) > len(fresh.Candidates) || projected.ObservedAtUnixMS != factObserved || projected.ValidUntilUnixMS > factUntil ||
				projected.TransferComparison != nil || projected.TransferTrialPreference != nil || projected.TransferCollectionPreference != nil || projected.Trial != nil || projected.ChainGuard != nil || projected.ComparisonIdentitySHA256 != "" {
				t.Fatal("fresh branch mapping lost passive facts or restored old private custody", projected, ok)
			}
			if socks.tcpConnects.Load() != beforeIO || socks.httpRequests.Load() != beforeHTTP {
				t.Fatal("metadata revalidation emitted business or probes")
			}
			var diagnostic atomic.Pointer[tunnel.RouteSelectionDiagnosticResult]
			restore := tunnel.SetRouteSelectionDiagnosticObserver(func(row tunnel.RouteSelectionDiagnosticResult) {
				if row.EventKind == "selection_return" {
					diagnostic.Store(&row)
				}
			})
			defer restore()
			rows, _ := scopedMigrationBody(t, socks, "scope.example", 80, 2)
			winner := rows[0].Facts().CandidateIdentity
			wantHash := fmt.Sprintf("sha256:%x", sha256.Sum256([]byte("route-selection-diagnostic-candidate-v1\x00"+winner)))
			seen := diagnostic.Load()
			if seen == nil || seen.PlanStage != "scoped_learning_read_resumed_passive_health" || !seen.SelectorScoped || !seen.MetadataScoped || seen.RankCandidateSHA256 != wantHash || winner != wantWinner ||
				socks.tcpConnects.Load() != beforeIO+1 || socks.httpRequests.Load() != beforeHTTP+1 {
				t.Fatal("first new actual full body did not consume original passive health through fresh Native Rank", seen)
			}
			settle(resumed, rows)
			priorWinner = winner
			prior, priorLease, query, learner = native, session.lease, fresh, resumed
		})
		if t.Failed() {
			return
		}
	}
	ClearScopedEnhancementExecution(f.catalog.Catalog.Source.OwnerEpoch)
}
