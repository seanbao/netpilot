package appservice

import (
	"bytes"
	"context"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/importer/clash"
	"github.com/seanbao/netpilot/internal/model"
	"gopkg.in/yaml.v3"
)

const testRuntimeEvaluationUnixSeconds int64 = 1_700_000_000

func TestCompileProfileFile(t *testing.T) {
	result, err := New().CompileProfileFile(context.Background(), "../../fixtures/mihomo/basic.yaml", "mihomo")
	if err != nil {
		t.Fatalf("compile profile: %v", err)
	}
	if result.Target != "mihomo" {
		t.Fatalf("target = %q, want mihomo", result.Target)
	}
	if !strings.Contains(result.ConfigYAML, "proxies:") {
		t.Fatalf("compiled config missing proxies")
	}
	if !strings.Contains(result.ConfigYAML, "fake-password") {
		t.Fatalf("compiled config should preserve secrets for export")
	}
}

func TestCompileProfileFileForMihomoTunnel(t *testing.T) {
	result, err := New().CompileProfileFileAt(
		context.Background(),
		"../../fixtures/mihomo/basic.yaml",
		"mihomo",
		testRuntimeEvaluationUnixSeconds,
		testTunnelArtifactHostExecutionCapability(),
	)
	if err != nil {
		t.Fatalf("compile profile: %v", err)
	}
	if result.Target != "mihomo" {
		t.Fatalf("target = %q, want mihomo", result.Target)
	}
	if result.ConfigFormat != "yaml" {
		t.Fatalf("config format = %q, want yaml", result.ConfigFormat)
	}
	for _, want := range []string{
		"tun:",
		"auto-route: false",
		"type: ss",
		"type: vmess",
		"type: url-test",
		"type: select",
		"- MATCH,SELECT",
	} {
		if !strings.Contains(result.ConfigYAML, want) {
			t.Fatalf("compiled Mihomo config missing %s\n%s", want, result.ConfigYAML)
		}
	}
	if !strings.Contains(result.ConfigYAML, "fake-password") {
		t.Fatalf("compiled config should preserve secrets for execution")
	}
}

func TestCompileProfileRequiresExplicitTunnelEvaluationTime(t *testing.T) {
	result, err := New().CompileProfile(context.Background(), model.CompileProfileRequest{
		SourceName:              "explicit-cutoff.yaml",
		Content:                 "rules:\n  - MATCH,DIRECT\n",
		Target:                  "mihomo",
		HostExecutionCapability: testTunnelArtifactHostExecutionCapability(),
	})
	if result != nil || err == nil || !strings.Contains(err.Error(), "runtime evaluation time is required") {
		t.Fatalf("Mihomo tunnel compile without cutoff = (%#v, %v)", result, err)
	}
}

func TestCompileProfileForMihomoPreservesHTTPAndSocksProxies(t *testing.T) {
	content := `
mixed-port: 7890
proxies:
  - name: local-socks
    type: socks5
    server: 127.0.0.1
    port: 1080
    username: socks-user
    password: socks-pass
    udp: false
  - name: local-http
    type: http
    server: proxy.example.invalid
    port: 8443
    username: http-user
    password: http-pass
    tls: true
    path: /connect
    headers:
      X-NetPilot: compat
      X-Mode:
        - one
        - two
proxy-groups:
  - name: SELECT
    type: select
    proxies:
      - local-socks
      - local-http
      - DIRECT
rules:
  - MATCH,SELECT
`
	result, err := New().CompileProfile(context.Background(), model.CompileProfileRequest{
		SourceName:                   "compat.yaml",
		Content:                      content,
		Target:                       "mihomo",
		RuntimeEvaluationUnixSeconds: testRuntimeEvaluationUnixSeconds,
		HostExecutionCapability:      testTunnelArtifactHostExecutionCapability(),
	})
	if err != nil {
		t.Fatalf("compile profile: %v", err)
	}
	for _, warning := range result.Warnings {
		if strings.Contains(warning, "unsupported type") {
			t.Fatalf("compiled config has unsupported proxy warning: %s", warning)
		}
	}
	for _, want := range []string{
		"type: socks5",
		"udp: false",
		"type: http",
		"path: /connect",
		"X-NetPilot: compat",
		"tls: true",
		"- MATCH,SELECT",
	} {
		if !strings.Contains(result.ConfigYAML, want) {
			t.Fatalf("compiled Mihomo config missing %s\n%s", want, result.ConfigYAML)
		}
	}
	var compiled map[string]any
	if err := yaml.Unmarshal([]byte(result.ConfigYAML), &compiled); err != nil {
		t.Fatalf("parse generated Mihomo YAML: %v\n%s", err, result.ConfigYAML)
	}
}

func TestCompileProfilePrefersRequestContentOverStoredProfile(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	svc := New()
	profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "stored.yaml",
		Content:    string(content),
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	edited := strings.ReplaceAll(string(content), "demo-ss-1", "edited-ss-node")
	result, err := svc.CompileProfile(context.Background(), model.CompileProfileRequest{
		ProfileID:                    profile.ID,
		SourceName:                   "edited.yaml",
		Content:                      edited,
		Target:                       "mihomo",
		RuntimeEvaluationUnixSeconds: testRuntimeEvaluationUnixSeconds,
		HostExecutionCapability:      testTunnelArtifactHostExecutionCapability(),
	})
	if err != nil {
		t.Fatalf("compile profile: %v", err)
	}
	if !strings.Contains(result.ConfigYAML, "edited-ss-node") {
		t.Fatalf("compiled config did not use request content:\n%s", result.ConfigYAML)
	}
	if strings.Contains(result.ConfigYAML, "demo-ss-1") {
		t.Fatalf("compiled config used stale stored profile:\n%s", result.ConfigYAML)
	}
}

func TestCompileProfileDoesNotPersistDeprecatedSummary(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatalf("new file store: %v", err)
	}
	svc := newServiceWithStore(store)
	profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "stored.yaml",
		Content:    string(content),
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	store.mu.Lock()
	beforeVersion := store.versionLocked()
	beforeSnapshot := append([]byte(nil), store.committedSnapshot...)
	store.mu.Unlock()
	result, err := svc.CompileProfile(context.Background(), model.CompileProfileRequest{
		ProfileID:                    profile.ID,
		Target:                       "mihomo",
		RuntimeEvaluationUnixSeconds: testRuntimeEvaluationUnixSeconds,
		HostExecutionCapability:      testTunnelArtifactHostExecutionCapability(),
	})
	if err != nil {
		t.Fatalf("compile profile: %v", err)
	}
	list, err := svc.ListProfiles(context.Background())
	if err != nil {
		t.Fatalf("list profiles: %v", err)
	}
	if len(list.Profiles) != 1 {
		t.Fatalf("profile count = %d, want 1", len(list.Profiles))
	}
	if result.ConfigHash == "" {
		t.Fatal("compile result omitted config hash")
	}
	store.mu.Lock()
	afterSuccessVersion := store.versionLocked()
	afterSuccessSnapshot := append([]byte(nil), store.committedSnapshot...)
	store.mu.Unlock()
	if afterSuccessVersion != beforeVersion || !bytes.Equal(afterSuccessSnapshot, beforeSnapshot) {
		t.Fatalf(
			"successful compile mutated durable state: version %#v -> %#v snapshot_changed=%t",
			beforeVersion,
			afterSuccessVersion,
			!bytes.Equal(afterSuccessSnapshot, beforeSnapshot),
		)
	}

	_, err = svc.CompileProfile(context.Background(), model.CompileProfileRequest{
		ProfileID: profile.ID,
		Target:    "unsupported-target",
	})
	if err == nil {
		t.Fatalf("compile profile should fail")
	}
	list, err = svc.ListProfiles(context.Background())
	if err != nil {
		t.Fatalf("list profiles after failed compile: %v", err)
	}
	store.mu.Lock()
	afterFailureVersion := store.versionLocked()
	afterFailureSnapshot := append([]byte(nil), store.committedSnapshot...)
	store.mu.Unlock()
	if afterFailureVersion != beforeVersion || !bytes.Equal(afterFailureSnapshot, beforeSnapshot) {
		t.Fatalf(
			"failed compile mutated durable state: version %#v -> %#v snapshot_changed=%t",
			beforeVersion,
			afterFailureVersion,
			!bytes.Equal(afterFailureSnapshot, beforeSnapshot),
		)
	}
}

func TestCompileProfileRebuildsStaleDecisionCacheBeforeInjectingRuntimeRules(t *testing.T) {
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
	store := svc.stateStore()
	store.mu.Lock()
	store.state.DecisionCache[profile.ID] = []model.DecisionCache{
		{
			ID:           cacheID(profile.ID, "DOMAIN", "stale-compile.example"),
			ProfileID:    profile.ID,
			MatchKind:    "DOMAIN",
			MatchValue:   "stale-compile.example",
			SelectedPath: model.PathRef{Type: "direct"},
			Source:       "runtime",
			ExpiresAt:    time.Now().Unix() + 3600,
		},
	}
	store.state.MetricSamples[profile.ID] = nil
	store.mu.Unlock()

	result, err := svc.CompileProfile(context.Background(), model.CompileProfileRequest{
		ProfileID:                    profile.ID,
		Target:                       "mihomo",
		RuntimeEvaluationUnixSeconds: testRuntimeEvaluationUnixSeconds,
		HostExecutionCapability:      testTunnelArtifactHostExecutionCapability(),
	})
	if err != nil {
		t.Fatalf("compile profile: %v", err)
	}
	if strings.Contains(result.ConfigYAML, "stale-compile.example") {
		t.Fatalf("stale decision cache was injected into compiled config:\n%s", result.ConfigYAML)
	}
	for _, rule := range result.RuntimeRulesApplied {
		if rule.MatchValue == "stale-compile.example" {
			t.Fatalf("stale decision cache applied: %#v", rule)
		}
	}
}

func TestCompileProfileIgnoresExpiredStoredLearningCache(t *testing.T) {
	svc := New()
	profile := saveTransactionProfileForTest(t, svc, transactionProfileContent(t))
	cutoff := time.Unix(testRuntimeEvaluationUnixSeconds, 0)
	store := svc.stateStore()
	seedExpiryStateForTest(t, store, profile.ID, cutoff.Unix())
	before := stateSnapshotForTest(store)
	beforeVersion := stateVersionForExpiryTest(store)

	result, err := svc.compileProfile(context.Background(), model.CompileProfileRequest{
		ProfileID:                    profile.ID,
		Target:                       "mihomo",
		RuntimeEvaluationUnixSeconds: cutoff.Unix(),
		HostExecutionCapability:      testTunnelArtifactHostExecutionCapability(),
	})
	if err != nil || result == nil {
		t.Fatalf("compile with expired stored learning cache = result %#v error %v", result, err)
	}
	if strings.Contains(result.ConfigYAML, "expired.example") ||
		strings.Contains(result.ConfigYAML, "future.example") {
		t.Fatalf("stored learning cache leaked into executable config:\n%s", result.ConfigYAML)
	}
	assertStoreStateForTest(t, store, before)
	if got := stateVersionForExpiryTest(store); got != beforeVersion {
		t.Fatalf("compile version = %#v, want %#v", got, beforeVersion)
	}
}

func TestCompileOutputCanBeWritten(t *testing.T) {
	result, err := New().CompileProfileFile(context.Background(), "../../fixtures/mihomo/basic.yaml", "mihomo")
	if err != nil {
		t.Fatalf("compile profile: %v", err)
	}
	path := t.TempDir() + "/compiled.yaml"
	if err := os.WriteFile(path, []byte(result.ConfigYAML), 0o600); err != nil {
		t.Fatalf("write compiled config: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat compiled config: %v", err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("mode = %v, want 0600", got)
	}
}

func TestCompileMihomoKeepsFixedControlsSeparateFromNativeRules(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	fixedPath := model.PathRef{Type: "proxy_group", Name: "AUTO"}
	result, err := New().CompileProfile(context.Background(), model.CompileProfileRequest{
		SourceName:                   "basic.yaml",
		Content:                      string(content),
		Target:                       "mihomo",
		RuntimeEvaluationUnixSeconds: testRuntimeEvaluationUnixSeconds,
		HostExecutionCapability:      testTunnelArtifactHostExecutionCapability(),
		RuleOverlays: []model.RuleOverlay{
			{
				ID:        "fixed_rule",
				Enabled:   true,
				Kind:      "DOMAIN-SUFFIX",
				Value:     "fixed.example",
				FixedPath: &fixedPath,
			},
		},
		DecisionCache: []model.DecisionCache{
			{
				ID:           "cache_rule",
				MatchKind:    "DOMAIN",
				MatchValue:   "cached.example",
				SelectedPath: model.PathRef{Type: "direct"},
				Reason:       "test cache",
			},
		},
		ClashAPI: &model.ClashAPI{
			Enabled:            true,
			ExternalController: "127.0.0.1:39100",
		},
	})
	if err != nil {
		t.Fatalf("compile profile: %v", err)
	}
	for _, want := range []string{
		"external-controller: 127.0.0.1:39100",
	} {
		if !strings.Contains(result.ConfigYAML, want) {
			t.Fatalf("compiled config missing %s\n%s", want, result.ConfigYAML)
		}
	}
	if len(result.RuntimeRulesApplied) != 0 {
		t.Fatalf("runtime rules applied = %d, want none prepended", len(result.RuntimeRulesApplied))
	}
	if strings.Contains(result.ConfigYAML, "cached.example") || strings.Contains(result.ConfigYAML, "fixed.example") {
		t.Fatalf("compiled YAML fabricated non-native cache or fixed predicate\n%s", result.ConfigYAML)
	}
}

func TestCompileMihomoDecisionCacheDoesNotOverrideImportedRules(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	result, err := New().CompileProfile(context.Background(), model.CompileProfileRequest{
		SourceName:                   "basic.yaml",
		Content:                      string(content),
		Target:                       "mihomo",
		RuntimeEvaluationUnixSeconds: testRuntimeEvaluationUnixSeconds,
		HostExecutionCapability:      testTunnelArtifactHostExecutionCapability(),
		DecisionCache: []model.DecisionCache{
			{
				ID:           "override_static_rule",
				MatchKind:    "DOMAIN-SUFFIX",
				MatchValue:   "example.invalid",
				SelectedPath: model.PathRef{Type: "direct"},
				Reason:       "runtime override",
			},
		},
	})
	if err != nil {
		t.Fatalf("compile profile: %v", err)
	}
	var compiled map[string]any
	if err := yaml.Unmarshal([]byte(result.ConfigYAML), &compiled); err != nil {
		t.Fatalf("parse compiled config: %v\n%s", err, result.ConfigYAML)
	}
	rules, ok := compiled["rules"].([]any)
	if !ok {
		t.Fatalf("compiled route rules missing\n%s", result.ConfigYAML)
	}
	runtimeIndex := routeRuleIndex(rules, "domain_suffix", ".example.invalid", "direct")
	importedIndex := routeRuleIndex(rules, "domain_suffix", ".example.invalid", "SELECT")
	if runtimeIndex >= 0 {
		t.Fatalf("retired decision-cache override remained at %d\n%s", runtimeIndex, result.ConfigYAML)
	}
	if importedIndex < 0 {
		t.Fatalf("imported static rule not found\n%s", result.ConfigYAML)
	}
}

func TestCompileMihomoRuntimeMatchCandidatesPreserveImportedRules(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	service := New()
	t.Cleanup(func() { _ = service.Close() })
	request := model.CompileProfileRequest{
		SourceName:                   "basic.yaml",
		Content:                      string(content),
		Target:                       "mihomo",
		RuntimeEvaluationUnixSeconds: testRuntimeEvaluationUnixSeconds,
		HostExecutionCapability:      testTunnelArtifactHostExecutionCapability(),
		RuleOverlays: []model.RuleOverlay{
			{
				ID:             "match_direct",
				Enabled:        true,
				Kind:           "MATCH",
				CandidatePaths: []model.PathRef{{Type: "direct"}},
			},
			{
				ID:        "explicit_fixed_direct",
				Enabled:   true,
				Kind:      "DOMAIN",
				Value:     "manual-fixed.example",
				FixedPath: &model.PathRef{Type: "direct"},
			},
		},
	}
	before := cloneRuleOverlays(request.RuleOverlays)
	result, err := service.CompileProfile(context.Background(), request)
	if err != nil {
		t.Fatalf("compile profile: %v", err)
	}
	var compiled map[string]any
	if err := yaml.Unmarshal([]byte(result.ConfigYAML), &compiled); err != nil {
		t.Fatalf("parse compiled config: %v\n%s", err, result.ConfigYAML)
	}
	rules, ok := compiled["rules"].([]any)
	if !ok {
		t.Fatalf("compiled route rules missing\n%s", result.ConfigYAML)
	}
	runtimeIndex := routeNetworkRuleIndex(rules, "direct")
	importedIndex := routeRuleIndex(rules, "domain_suffix", ".example.invalid", "SELECT")
	if runtimeIndex >= 0 {
		t.Fatalf("ungranted candidate MATCH rule was applied at %d\n%s", runtimeIndex, result.ConfigYAML)
	}
	if importedIndex < 0 {
		t.Fatalf("imported static rule not found\n%s", result.ConfigYAML)
	}
	wantRules := []any{"DOMAIN-SUFFIX,example.invalid,SELECT", "IP-CIDR,192.0.2.0/24,DIRECT,no-resolve", "MATCH,SELECT"}
	if !reflect.DeepEqual(rules, wantRules) || len(result.RuntimeRulesApplied) != 0 || !reflect.DeepEqual(before, request.RuleOverlays) {
		t.Fatalf("original imported rules, explicit fixed control or retained candidates changed: rules=%#v applied=%#v", rules, result.RuntimeRulesApplied)
	}
}

func TestCompileProfileNormalizesRequestRuleOverlayPaths(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	service := New()
	t.Cleanup(func() { _ = service.Close() })
	request := model.CompileProfileRequest{
		SourceName:                   "basic.yaml",
		Content:                      string(content),
		Target:                       "mihomo",
		RuntimeEvaluationUnixSeconds: testRuntimeEvaluationUnixSeconds,
		HostExecutionCapability:      testTunnelArtifactHostExecutionCapability(),
		RuleOverlays: []model.RuleOverlay{
			{
				ID:      "request-overlay",
				Enabled: true,
				Kind:    "DOMAIN",
				Value:   "request-normalized.example",
				FixedPath: &model.PathRef{
					Type: "proxy_group",
					Name: "MISSING",
				},
				CandidatePaths: []model.PathRef{
					{Type: "group", Name: "AUTO"},
					{Type: "direct", Name: "ignored"},
				},
				Strategy: "manual_order",
			},
			{
				ID:        "explicit-known-fixed",
				Enabled:   true,
				Kind:      "DOMAIN",
				Value:     "explicit-fixed.example",
				FixedPath: &model.PathRef{Type: "group", Name: "AUTO"},
			},
		},
	}
	before := cloneRuleOverlays(request.RuleOverlays)
	profile, _, err := clash.ImportProfile(request.SourceName, []byte(request.Content))
	if err != nil {
		t.Fatal(err)
	}
	options, err := service.runtimeOptions(profile, request)
	if err != nil {
		t.Fatal(err)
	}
	wantCandidates := []model.PathRef{{Type: "proxy_group", Name: "AUTO"}, {Type: "direct"}}
	if len(options.RuleOverlays) != 2 || options.RuleOverlays[0].ID != "request-overlay" || options.RuleOverlays[0].FixedPath != nil || !reflect.DeepEqual(options.RuleOverlays[0].CandidatePaths, wantCandidates) ||
		options.RuleOverlays[1].FixedPath == nil || *options.RuleOverlays[1].FixedPath != (model.PathRef{Type: "proxy_group", Name: "AUTO"}) || !reflect.DeepEqual(before, request.RuleOverlays) {
		t.Fatalf("candidate normalization, explicit fixed path or retained request changed: %#v", options.RuleOverlays)
	}
	result, err := service.CompileProfile(context.Background(), request)
	if err != nil {
		t.Fatalf("compile profile: %v", err)
	}
	for _, warning := range result.Warnings {
		if strings.Contains(warning, "MISSING") {
			t.Fatalf("request overlay leaked unknown path warning: %s", warning)
		}
	}
	for _, rule := range result.RuntimeRulesApplied {
		if rule.Source == "overlay_primary" {
			t.Fatalf("normalized candidates became implicit execution authority: %#v", rule)
		}
		if rule.Source == "fixed_overlay" && rule.MatchValue == "request-normalized.example" {
			t.Fatalf("unknown request fixed path was applied: %#v", rule)
		}
	}
	if len(result.RuntimeRulesApplied) != 0 || !reflect.DeepEqual(before, request.RuleOverlays) {
		t.Fatalf("explicit known fixed control or retained request changed: %#v", result.RuntimeRulesApplied)
	}
	var compiled map[string]any
	if err := yaml.Unmarshal([]byte(result.ConfigYAML), &compiled); err != nil {
		t.Fatalf("parse compiled config: %v\n%s", err, result.ConfigYAML)
	}
	rules, ok := compiled["rules"].([]any)
	if !ok {
		t.Fatalf("compiled route rules missing\n%s", result.ConfigYAML)
	}
	if routeRuleIndex(rules, "domain", "request-normalized.example", "AUTO") >= 0 {
		t.Fatalf("compiled route applied ungranted normalized candidates\n%s", result.ConfigYAML)
	}
	wantRules := []any{"DOMAIN-SUFFIX,example.invalid,SELECT", "IP-CIDR,192.0.2.0/24,DIRECT,no-resolve", "MATCH,SELECT"}
	if !reflect.DeepEqual(rules, wantRules) {
		t.Fatalf("explicit fixed rule or native imported rules changed\n%s", result.ConfigYAML)
	}
}

func TestCompileProfileTreatsRequestDecisionCacheAsNonExecutableState(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	result, err := New().CompileProfile(context.Background(), model.CompileProfileRequest{
		SourceName:                   "basic.yaml",
		Content:                      string(content),
		Target:                       "mihomo",
		RuntimeEvaluationUnixSeconds: testRuntimeEvaluationUnixSeconds,
		HostExecutionCapability:      testTunnelArtifactHostExecutionCapability(),
		DecisionCache: []model.DecisionCache{
			{
				ID:           "missing-cache",
				MatchKind:    "DOMAIN",
				MatchValue:   "missing-cache.example",
				SelectedPath: model.PathRef{Type: "proxy_group", Name: "MISSING"},
				Reason:       "invalid request cache",
			},
			{
				ID:           "empty-cache",
				MatchKind:    "DOMAIN",
				SelectedPath: model.PathRef{Type: "direct"},
				Reason:       "empty match value",
			},
			{
				ID:           "valid-cache",
				MatchKind:    "domain",
				MatchValue:   "valid-cache.example",
				SelectedPath: model.PathRef{Type: "group", Name: "AUTO"},
				Reason:       "valid request cache",
			},
		},
	})
	if err != nil {
		t.Fatalf("compile profile: %v", err)
	}
	for _, warning := range result.Warnings {
		if strings.Contains(warning, "MISSING") || strings.Contains(warning, "missing-cache.example") {
			t.Fatalf("request cache leaked invalid path warning: %s", warning)
		}
	}
	for _, rule := range result.RuntimeRulesApplied {
		if rule.MatchValue == "missing-cache.example" {
			t.Fatalf("invalid request cache was applied: %#v", rule)
		}
	}
	for _, rule := range result.RuntimeRulesApplied {
		if rule.Source == "decision_cache" {
			t.Fatalf("decision cache remained executable: %#v", rule)
		}
	}
	var compiled map[string]any
	if err := yaml.Unmarshal([]byte(result.ConfigYAML), &compiled); err != nil {
		t.Fatalf("parse compiled config: %v\n%s", err, result.ConfigYAML)
	}
	rules, ok := compiled["rules"].([]any)
	if !ok {
		t.Fatalf("compiled route rules missing\n%s", result.ConfigYAML)
	}
	if routeRuleIndex(rules, "domain", "valid-cache.example", "AUTO") >= 0 {
		t.Fatalf("compiled route retained decision-cache rule\n%s", result.ConfigYAML)
	}
	if strings.Contains(result.ConfigYAML, "missing-cache.example") {
		t.Fatalf("invalid request cache leaked into config\n%s", result.ConfigYAML)
	}
}

func TestCompileRealisticProfilePreservesMihomoNodeAndProviderSemantics(t *testing.T) {
	result, err := New().CompileProfileFileAt(
		context.Background(),
		"../../fixtures/mihomo/realistic.yaml",
		"mihomo",
		testRuntimeEvaluationUnixSeconds,
		testTunnelArtifactHostExecutionCapability(),
	)
	if err != nil {
		t.Fatalf("compile profile: %v", err)
	}
	for _, warning := range result.Warnings {
		if strings.Contains(warning, "unsupported type") ||
			strings.Contains(warning, "unsupported kind") {
			t.Fatalf("realistic profile has unsupported proxy warning: %s", warning)
		}
	}
	for _, want := range []string{
		"type: vless",
		"packet-encoding: xudp",
		"reality-opts:",
		"public-key: jNXHt1yRo0vDuchQlIP6Z0ZvjT3KtzVI-T4E7RoLJS0",
		"type: anytls",
		"idle-session-check-interval: 30",
		"type: hysteria2",
		"up: 200 Mbps",
		"format: mrs",
		"raw.githubusercontent.com/MetaCubeX/meta-rules-dat",
		"- MATCH,Final",
	} {
		if !strings.Contains(result.ConfigYAML, want) {
			t.Fatalf("compiled realistic config missing %s\n%s", want, result.ConfigYAML)
		}
	}
}

func TestCompileProfileWithoutSmartRoutingPreservesImportedStaticRules(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/realistic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	smartRouting := false
	result, err := New().CompileProfile(context.Background(), model.CompileProfileRequest{
		SourceName:                   "realistic.yaml",
		Content:                      string(content),
		Target:                       "mihomo",
		SmartRouting:                 &smartRouting,
		RuntimeEvaluationUnixSeconds: testRuntimeEvaluationUnixSeconds,
		HostExecutionCapability:      testTunnelArtifactHostExecutionCapability(),
		RuleOverlays: []model.RuleOverlay{
			{
				ID:      "should-not-apply",
				Enabled: true,
				Kind:    "DOMAIN",
				Value:   "runtime-only.example",
				FixedPath: &model.PathRef{
					Type: "direct",
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("compile profile: %v", err)
	}
	if !strings.Contains(result.ConfigYAML, "- MATCH,Final") {
		t.Fatalf("compiled config should preserve imported MATCH fallback with smart routing disabled:\n%s", result.ConfigYAML)
	}
	if !strings.Contains(result.ConfigYAML, "- DOMAIN-SUFFIX,chatgpt.com,OpenAI") {
		t.Fatalf("compiled config should preserve imported static domain rules with smart routing disabled:\n%s", result.ConfigYAML)
	}
	if strings.Contains(result.ConfigYAML, "runtime-only.example") {
		t.Fatalf("compiled config should not apply NetPilot runtime overlays with smart routing disabled:\n%s", result.ConfigYAML)
	}
}

func TestCompileRealisticProfileUsesImportedDNSForAndroidTun(t *testing.T) {
	result, err := New().CompileProfileFileAt(
		context.Background(),
		"../../fixtures/mihomo/realistic.yaml",
		"mihomo",
		testRuntimeEvaluationUnixSeconds,
		testTunnelArtifactHostExecutionCapability(),
	)
	if err != nil {
		t.Fatalf("compile profile: %v", err)
	}
	var config map[string]any
	if err := yaml.Unmarshal([]byte(result.ConfigYAML), &config); err != nil {
		t.Fatalf("parse generated YAML: %v\n%s", err, result.ConfigYAML)
	}
	dnsConfig, ok := config["dns"].(map[string]any)
	if !ok {
		t.Fatalf("compiled config missing dns object:\n%s", result.ConfigYAML)
	}
	if dnsConfig["enable"] != true || dnsConfig["respect-rules"] != true || dnsConfig["enhanced-mode"] != "fake-ip" {
		t.Fatalf("imported Mihomo DNS semantics changed: %#v", dnsConfig)
	}
	for _, want := range []string{
		"https://dns.alidns.com/dns-query",
		"https://doh.pub/dns-query",
		"https://dns.google/dns-query",
		"https://cloudflare-dns.com/dns-query",
	} {
		if !strings.Contains(result.ConfigYAML, want) {
			t.Fatalf("compiled config lost imported DNS server %q\n%s", want, result.ConfigYAML)
		}
	}
	tun, ok := config["tun"].(map[string]any)
	if !ok || tun["enable"] != false || tun["auto-route"] != false ||
		tun["auto-detect-interface"] != false || tun["stack"] != "system" {
		t.Fatalf("external-TUN Mihomo overlay is inconsistent: %#v", config["tun"])
	}
}

func TestCompileRealisticProfileParsesAsMihomoYAML(t *testing.T) {
	result, err := New().CompileProfileFileAt(
		context.Background(),
		"../../fixtures/mihomo/realistic.yaml",
		"mihomo",
		testRuntimeEvaluationUnixSeconds,
		testTunnelArtifactHostExecutionCapability(),
	)
	if err != nil {
		t.Fatalf("compile profile: %v", err)
	}
	var compiled map[string]any
	if err := yaml.Unmarshal([]byte(result.ConfigYAML), &compiled); err != nil {
		t.Fatalf("parse generated Mihomo YAML: %v\n%s", err, result.ConfigYAML)
	}
}
