package appservice

import (
	"context"
	"os"
	"testing"

	"github.com/seanbao/netpilot/internal/model"
)

func TestRuntimeChangeHistoryRecordsMutationsAndCapsExport(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	svc := New()
	profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "basic.yaml",
		Content:    string(content),
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	upsertRuntimePolicyForTest(t, svc, profile.ID, model.RuntimePolicy{
		Enabled:        true,
		Strategy:       "latency_first",
		LogLevel:       "info",
		CandidatePaths: []model.PathRef{{Type: "direct"}},
	})
	_, ruleID := createRuleOverlayForTest(t, svc, profile.ID, model.RuleOverlay{
		Enabled:        true,
		Kind:           "DOMAIN",
		Value:          "history.example",
		CandidatePaths: []model.PathRef{{Type: "direct"}},
		Strategy:       "manual_order",
	})
	_, err = reportMetricSamplesForTest(svc, context.Background(), model.ReportMetricSampleRequest{
		ProfileID: profile.ID,
		Samples: []model.MetricSample{
			{ID: "test-metric-runtime-history-40", MatchKind: "DOMAIN",
				MatchValue: "history.example",
				Path:       model.PathRef{Type: "direct"},
				Success:    true,
				LatencyMS:  42,
			},
		},
	})
	if err != nil {
		t.Fatalf("report metric sample: %v", err)
	}
	historical := seedHistoricalDecisionCachesForLifecycleTest(t, svc, profile.ID,
		model.DecisionCache{MatchKind: "DOMAIN", MatchValue: "history.example", SelectedPath: model.PathRef{Type: "direct"}},
	)
	// The exported learn entry is an explicit historical receipt fixture, not
	// evidence that today's ManualProbe report is authorized to learn a route.
	store := svc.stateStore()
	store.mu.Lock()
	err = store.mutateAndSaveLocked(func() {
		appendRuntimeChangeLocked(store, profile.ID, model.RuntimeChange{
			Kind: "decision_cache", Action: "learn", TargetID: historical.DecisionCache[0].ID,
			MatchKind: "DOMAIN", MatchValue: "history.example", SelectedPath: "DIRECT",
			Summary: "historical cache history fixture", RollbackAction: "clear_cache",
		})
	})
	store.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	clearDecisionCacheMatchForTest(t, svc, profile.ID, "DOMAIN", "history.example")
	config := deleteRuleOverlayForTest(t, svc, profile.ID, ruleID)
	for _, want := range []struct {
		kind   string
		action string
		target string
	}{
		{kind: "runtime_policy", action: "update"},
		{kind: "rule_overlay", action: "create", target: ruleID},
		{kind: "decision_cache", action: "learn"},
		{kind: "decision_cache", action: "clear_match"},
		{kind: "rule_overlay", action: "delete", target: ruleID},
	} {
		if !hasRuntimeChange(config.ChangeHistory, want.kind, want.action) {
			t.Fatalf("missing runtime change %s/%s in %#v", want.kind, want.action, config.ChangeHistory)
		}
		if want.target != "" {
			change := findRuntimeChange(config.ChangeHistory, want.kind, want.action)
			if change.TargetID != want.target {
				t.Fatalf("runtime change %s/%s target = %q, want %q", want.kind, want.action, change.TargetID, want.target)
			}
		}
	}
	learnChange := findRuntimeChange(config.ChangeHistory, "decision_cache", "learn")
	if learnChange.TargetID == "" {
		t.Fatalf("learn change target id is empty: %#v", learnChange)
	}
	if learnChange.MatchKind != "DOMAIN" || learnChange.MatchValue != "history.example" {
		t.Fatalf("learn change match = %s %s, want DOMAIN history.example", learnChange.MatchKind, learnChange.MatchValue)
	}
	if learnChange.SelectedPath != "DIRECT" {
		t.Fatalf("learn change selected path = %q, want DIRECT", learnChange.SelectedPath)
	}

	store.mu.Lock()
	for index := 0; index < maxRuntimeChanges+10; index++ {
		appendRuntimeChangeLocked(store, profile.ID, model.RuntimeChange{
			Kind:    "test",
			Action:  "append",
			Summary: "bounded history",
		})
	}
	storedCount := len(store.state.RuntimeChanges[profile.ID])
	store.mu.Unlock()
	if storedCount != maxRuntimeChanges {
		t.Fatalf("stored runtime changes = %d, want %d", storedCount, maxRuntimeChanges)
	}

	config, err = svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{
		ProfileID:        profile.ID,
		MaxChangeHistory: 250,
	})
	if err != nil {
		t.Fatalf("runtime config: %v", err)
	}
	if len(config.ChangeHistory) != 50 {
		t.Fatalf("exported runtime changes = %d, want default cap 50", len(config.ChangeHistory))
	}
	for _, change := range config.ChangeHistory {
		if change.Kind != "test" || change.Action != "append" {
			t.Fatalf("latest exported changes should be newest bounded entries: %#v", config.ChangeHistory[:3])
		}
	}
}

func TestRuntimeChangeHistoryKeepsRollbackSnapshots(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	svc := New()
	profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "basic.yaml",
		Content:    string(content),
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	upsertRuntimePolicyForTest(t, svc, profile.ID, model.RuntimePolicy{
		Enabled:        true,
		Strategy:       "latency_first",
		LogLevel:       "error",
		CandidatePaths: []model.PathRef{{Type: "direct"}},
	})
	config := upsertRuntimePolicyForTest(t, svc, profile.ID, model.RuntimePolicy{
		Enabled:        true,
		Strategy:       "manual_order",
		LogLevel:       "error",
		CandidatePaths: []model.PathRef{{Type: "direct"}},
	})
	policyChange := findRuntimeChange(config.ChangeHistory, "runtime_policy", "update")
	if policyChange.RollbackAction != "restore_policy" || policyChange.PreviousRuntimePolicy == nil {
		t.Fatalf("policy change missing restore snapshot: %#v", policyChange)
	}
	if policyChange.PreviousRuntimePolicy.Strategy != "latency_first" {
		t.Fatalf("previous policy strategy = %q, want latency_first", policyChange.PreviousRuntimePolicy.Strategy)
	}

	config, ruleID := createRuleOverlayForTest(t, svc, profile.ID, model.RuleOverlay{
		Enabled:        true,
		Kind:           "DOMAIN",
		Value:          "rollback.example",
		CandidatePaths: []model.PathRef{{Type: "direct"}},
		Strategy:       "manual_order",
	})
	createChange := findRuntimeChange(config.ChangeHistory, "rule_overlay", "create")
	if createChange.TargetID != ruleID || createChange.RollbackAction != "delete_rule" || createChange.PreviousRuleOverlay != nil {
		t.Fatalf("rule create change mismatch: %#v", createChange)
	}
	config = updateRuleOverlayForTest(t, svc, profile.ID, ruleID, model.RuleOverlay{
		Enabled:        true,
		Kind:           "DOMAIN",
		Value:          "rollback.example",
		CandidatePaths: []model.PathRef{{Type: "direct"}},
		Strategy:       "latency_first",
	})
	updateChange := findRuntimeChange(config.ChangeHistory, "rule_overlay", "update")
	if updateChange.TargetID != ruleID || updateChange.RollbackAction != "restore_rule" || updateChange.PreviousRuleOverlay == nil {
		t.Fatalf("rule update change missing restore snapshot: %#v", updateChange)
	}
	if updateChange.PreviousRuleOverlay.Strategy != "manual_order" {
		t.Fatalf("previous rule strategy = %q, want manual_order", updateChange.PreviousRuleOverlay.Strategy)
	}
	config = deleteRuleOverlayForTest(t, svc, profile.ID, ruleID)
	deleteChange := findRuntimeChange(config.ChangeHistory, "rule_overlay", "delete")
	if deleteChange.TargetID != ruleID || deleteChange.RollbackAction != "restore_rule" || deleteChange.PreviousRuleOverlay == nil {
		t.Fatalf("rule delete change missing restore snapshot: %#v", deleteChange)
	}
	if deleteChange.PreviousRuleOverlay.Strategy != "latency_first" {
		t.Fatalf("deleted rule strategy = %q, want latency_first", deleteChange.PreviousRuleOverlay.Strategy)
	}
}
