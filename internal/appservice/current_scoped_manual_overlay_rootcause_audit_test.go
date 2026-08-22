package appservice

import (
	"database/sql"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

// Diagnostic harness only, not additional business acceptance coverage.
// Root approved this isolated temporary-SQLite/count-only audit. Frozen
// fixtures, expected choices and production are not modified by this file.
func TestDiagnosticManualMetricSQLiteBeforeAfterCounts(t *testing.T) {
	for _, preflush := range []bool{false, true} {
		t.Run(fmt.Sprintf("preflush=%t", preflush), func(t *testing.T) {
			content, err := os.ReadFile("../../fixtures/mihomo/realistic.yaml")
			if err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			store, err := newFileStore(dir)
			if err != nil {
				t.Fatal(err)
			}
			paths := []model.PathRef{{Type: "direct"}, {Type: "proxy_group", Name: "Proxy"}}
			f := currentManual(t, store, string(content), model.RuntimePolicy{Enabled: true, CandidatePaths: paths, Strategy: "manual_order", CacheTTLSeconds: 600}, []model.RuleOverlay{{Enabled: true, Kind: "DOMAIN", Value: "audit.example", CandidatePaths: paths, Strategy: "manual_order"}}, "target", routing.TargetIdentity{Kind: routing.TargetDomain, Value: "audit.example", Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny}, paths)
			r, err := reportMetricSamplesWithEvidenceAtForTest(f.svc, t.Context(), model.ReportMetricSampleRequest{ProfileID: f.profile, Samples: []model.MetricSample{{ID: "audit-manual:0", MatchKind: "DOMAIN", MatchValue: "audit.example", Path: paths[0], Success: false, FailureReason: "fixture diagnostic failure"}, {ID: "audit-manual:1", MatchKind: "DOMAIN", MatchValue: "audit.example", Path: paths[1], Success: true, LatencyMS: 86}}}, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			owner := model.RuntimeEvidenceOwner{ProfileID: r.Provenance.ProfileID, TunnelSession: r.Provenance.TunnelSession, TunnelArtifact: r.Provenance.TunnelArtifact}
			counts := func(stage string, s *Service, db *sql.DB) {
				t.Helper()
				var tableRows, payloadRows int
				if err := db.QueryRow("SELECT count(*) FROM runtime_history_metric_samples WHERE profile_id=?", f.profile).Scan(&tableRows); err != nil {
					t.Fatal(err)
				}
				if err := db.QueryRow("SELECT count(*) FROM core_business_state WHERE instr(payload, 'audit-manual:') > 0").Scan(&payloadRows); err != nil {
					t.Fatal(err)
				}
				page, err := s.ListRuntimeMetricSamplePage(t.Context(), model.RuntimeMetricSamplePageRequest{Owner: &owner, PageSize: 32}, time.Now())
				if err != nil {
					t.Fatal(err)
				}
				cfg, err := s.RuntimeConfig(t.Context(), model.ListRuntimeConfigRequest{ProfileID: f.profile, IncludeHealthEvidence: true})
				if err != nil {
					t.Fatal(err)
				}
				t.Logf("COUNTS %s sqlite_metric_rows=%d business_payload_contains_sample_rows=%d RAM_metrics=%d public_raw_source_total=%d public_raw_matched=%d runtimeconfig_metrics=%d lineage_unchanged=%t runtime_save_pending=%t", stage, tableRows, payloadRows, len(s.stateStore().state.MetricSamples[f.profile]), page.SourceTotal, page.MatchedTotal, len(cfg.MetricSamples), s.stateStore().version.Lineage == store.version.Lineage, s.stateStore().runtimeSavePending)
			}
			counts("after_manual_report", f.svc, store.coreState.history.db)
			if preflush {
				if err := f.svc.Flush(t.Context()); err != nil {
					t.Fatal(err)
				}
			}
			counts("after_report_flush", f.svc, store.coreState.history.db)
			f.sample(t, 0, "audit-native-refused-1", "adapter_error", 5)
			f.sample(t, 0, "audit-native-refused-2", "adapter_error", 5)
			f.sample(t, 1, "audit-native-two-way", "transport_closed", 86)
			counts("after_scoped_learning", f.svc, store.coreState.history.db)
			if err := f.svc.Flush(t.Context()); err != nil {
				t.Fatal(err)
			}
			counts("after_scoped_flush", f.svc, store.coreState.history.db)
			if err := f.svc.Close(); err != nil {
				t.Fatal(err)
			}
			reopened, err := newFileStore(dir)
			if err != nil {
				t.Fatal(err)
			}
			s := newServiceWithStore(reopened)
			defer s.Close()
			counts("after_open", s, reopened.coreState.history.db)
		})
	}
}

func TestDiagnosticThreeActorBandwidthTrialQualification(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/realistic.yaml")
	if err != nil {
		t.Fatal(err)
	}
	paths := []model.PathRef{{Type: "proxy_group", Name: "Auto"}, {Type: "node", Name: "香港 VPS Hysteria2"}, {Type: "node", Name: "tokyo-hysteria2"}}
	f := currentManual(t, nil, string(content), model.RuntimePolicy{Enabled: true, CandidatePaths: paths, Strategy: "bandwidth_first", CacheTTLSeconds: 600}, []model.RuleOverlay{{Enabled: true, Kind: "DOMAIN-SUFFIX", Value: "download.example", CandidatePaths: paths, Strategy: "bandwidth_first"}}, "target", routing.TargetIdentity{Kind: routing.TargetDomain, Value: "download.example", Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny}, paths)
	f.sample(t, 2, "audit-tokyo-adapter-return", "adapter_return", 90)
	f.sample(t, 2, "audit-tokyo-body", "transport_closed", 90)
	f.sample(t, 1, "audit-hk-adapter-return", "adapter_return", 110)
	f.sample(t, 1, "audit-hk-body", "transport_closed", 110)
	scopedChainThreeForTest(t, f.learner, f.lease, f.query, f.clock, "audit-baseline-", f.query.Candidates[0].Identity, nil, f.chains[f.query.Candidates[0].Identity], 64<<10)
	h, ok := f.learner.Read(f.lease, f.query, f.clock.Load())
	if !ok || h.Trial == nil {
		t.Fatal("no actual issued trial")
	}
	m := h.Trial.Metadata()
	rank, _ := f.prepare(t)
	t.Logf("TRIAL baseline=%s candidate=%s wanted=%s full_single_rank_order=%v comparison_present=%t", m.BaselineIdentity, m.CandidateIdentity, f.query.Candidates[1].Identity, rank.OrderedCandidateIdentities, h.TransferComparison != nil)
	for _, row := range h.Health {
		t.Logf("HEALTH identity=%s state=%s availability=%d evidence=%d p50=%d p95=%d throughput=%d metered=%d", row.Identity, row.Health.State, row.Health.AvailabilityConfidenceBPS, row.Health.EvidenceCount, row.Health.ConnectLatencyP50MS, row.Health.ConnectLatencyP95MS, row.Health.ThroughputEWMABPS, row.Health.MeteredCostBPS)
	}
	key, valid := f.learner.private.key(f.lease, f.query, f.clock.Load())
	if !valid {
		t.Fatal("same private query key invalid")
	}
	entry := f.learner.private.cache.view.Load().entries[key]
	if entry.transfer == nil {
		t.Fatal("no retained transfer state")
	}
	for i, path := range entry.paths {
		n := 0
		for _, sample := range entry.transfer.Decision.Samples {
			if sample.Path == path {
				n++
			}
		}
		t.Logf("QUALIFIED candidate=%d identity=%s sealed_samples=%d", i, entry.candidates[i].Identity, n)
	}
	for _, c := range f.query.Candidates {
		p, err := routing.ScopedNativeCandidatePath(f.learner.private.profile, f.learner.private.generation, c)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("PATH identity=%s opaque_key=%s direction=%s", c.Identity, p.Name, c.Direction)
	}
	t.Log("POLICY", fmt.Sprint(f.learner.private.collection.Planning().Behavior.Weights))
}
